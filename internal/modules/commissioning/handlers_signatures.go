package commissioning

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"hris/internal/auth"
	"hris/internal/httpx"
)

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (h *handler) signSession(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		httpx.Validation(w, map[string][]string{"image": {"Form tanda tangan tidak valid atau terlalu besar."}})
		return
	}
	party := strings.TrimSpace(r.FormValue("party"))
	if !canUpdateParty(auth.UserFrom(r.Context()), party) {
		httpx.Err(w, http.StatusForbidden, "Anda tidak boleh menandatangani pihak ini.")
		return
	}
	method := strings.TrimSpace(r.FormValue("method"))
	signerName := strings.TrimSpace(r.FormValue("signer_name"))
	if signerName == "" {
		httpx.Validation(w, map[string][]string{"signer_name": {"Nama penandatangan wajib diisi."}})
		return
	}

	var raw []byte
	if file, _, err := r.FormFile("image"); err == nil {
		defer file.Close()
		raw, err = io.ReadAll(io.LimitReader(file, maxSignatureBytes+1))
		if err != nil {
			httpx.Validation(w, map[string][]string{"image": {"Gagal membaca gambar tanda tangan."}})
			return
		}
	} else if data := r.FormValue("image_data"); data != "" {
		if idx := strings.Index(data, ","); idx >= 0 {
			data = data[idx+1:]
		}
		decoded, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			httpx.Validation(w, map[string][]string{"image": {"Data gambar tanda tangan tidak valid."}})
			return
		}
		raw = decoded
	}
	if len(raw) == 0 {
		httpx.Validation(w, map[string][]string{"image": {"Gambar tanda tangan wajib diisi."}})
		return
	}
	if err := h.signRecord(sessionID, party, signerName, method, raw, currentUserID(r),
		auth.ClientIP(r), strings.TrimSpace(r.UserAgent())); err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.Err(w, http.StatusNotFound, "Sesi commissioning tidak ditemukan.")
		case errors.Is(err, ErrConflict):
			httpx.Err(w, http.StatusConflict, "Sesi belum siap ditandatangani atau pihak ini sudah menandatangani.")
		case errors.Is(err, ErrLocked):
			httpx.Err(w, http.StatusConflict, "Sesi sudah selesai atau dibatalkan.")
		default:
			httpx.Validation(w, map[string][]string{"signature": {err.Error()}})
		}
		return
	}
	h.writeAudit(r, "session.sign", "commissioning_signature", sessionID, nil, map[string]any{
		"party": party, "method": method, "signer_name": signerName,
	})
	detail, err := h.loadSessionDetail(sessionID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Tanda tangan tersimpan tetapi gagal memuat sesi.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": detail})
}

func (h *handler) signatureImage(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	party := strings.TrimSpace(chi.URLParam(r, "party"))
	if party != "dev" && party != "hr" {
		httpx.Err(w, http.StatusNotFound, "Tanda tangan tidak ditemukan.")
		return
	}
	var row struct {
		Image     []byte `gorm:"column:image_blob"`
		ImageMime string `gorm:"column:image_mime"`
	}
	err := h.deps.DB.Table("commissioning_signatures").
		Select("image_blob, image_mime").
		Where("session_id = ? AND party = ? AND revoked_at IS NULL", sessionID, party).
		Take(&row).Error
	if err != nil || len(row.Image) == 0 {
		httpx.Err(w, http.StatusNotFound, "Tanda tangan tidak ditemukan.")
		return
	}
	mime := row.ImageMime
	if mime == "" {
		mime = "image/png"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(row.Image)
}

func (h *handler) signRecord(sessionID int64, party, signerName, method string, image []byte, userID int64, ip, ua string) error {
	if party != "dev" && party != "hr" {
		return errors.New("party harus dev atau hr")
	}
	if method != "draw" && method != "upload" {
		return errors.New("metode tanda tangan harus draw atau upload")
	}
	if strings.TrimSpace(signerName) == "" {
		return errors.New("nama penandatangan wajib diisi")
	}
	normalized, err := normalizeSignatureImage(image)
	if err != nil {
		return err
	}
	tx := h.deps.DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	var session Session
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Table("commissioning_sessions").Where("id = ?", sessionID).Take(&session).Error; err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	if session.Status == StatusCompleted || session.Status == StatusCancelled {
		tx.Rollback()
		return ErrLocked
	}
	var existing int64
	if err := tx.Table("commissioning_signatures").
		Where("session_id = ? AND party = ? AND revoked_at IS NULL", sessionID, party).
		Count(&existing).Error; err != nil {
		tx.Rollback()
		return err
	}
	if existing > 0 {
		tx.Rollback()
		return ErrConflict
	}

	var sections []SessionSection
	var items []SessionItem
	var findings []Finding
	if err := tx.Table("commissioning_session_sections").Where("session_id = ?", sessionID).Find(&sections).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Table("commissioning_session_items").Where("session_id = ?", sessionID).Find(&items).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Table("commissioning_findings").Where("session_id = ?", sessionID).Find(&findings).Error; err != nil {
		tx.Rollback()
		return err
	}
	if gate := EvaluateGate(items, findings); !gate.Ready {
		tx.Rollback()
		return ErrConflict
	}
	hash, err := SnapshotHash(session, sections, items, findings)
	if err != nil {
		tx.Rollback()
		return err
	}

	now := time.Now()
	signature := Signature{
		UUID:         newUUID(),
		SessionID:    sessionID,
		Party:        party,
		SignerUserID: userID,
		SignerName:   signerName,
		SignerRole:   party,
		Method:       method,
		Image:        normalized,
		ImageMime:    "image/png",
		ImageSHA256:  sha256Hex(normalized),
		SnapshotHash: hash,
		SignedAt:     now,
		IPAddress:    trimLen(ip, 45),
		UserAgent:    trimLen(ua, 255),
	}
	if err := tx.Table("commissioning_signatures").Create(&signature).Error; err != nil {
		tx.Rollback()
		return err
	}

	var active int64
	if err := tx.Table("commissioning_signatures").
		Where("session_id = ? AND revoked_at IS NULL", sessionID).Count(&active).Error; err != nil {
		tx.Rollback()
		return err
	}
	status := StatusPartiallySigned
	completed := "NULL"
	if active >= 2 {
		status = StatusCompleted
		completed = "NOW()"
	}
	if err := tx.Exec("UPDATE commissioning_sessions SET status = ?, snapshot_hash = ?, completed_at = "+completed+", updated_at = NOW() WHERE id = ?",
		status, hash, sessionID).Error; err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}

func trimLen(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}
