package commissioning

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"hris/internal/httpx"
)

type reopenBody struct {
	Reason string `json:"reason"`
}

func (h *handler) cancelSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.cancelRecord(id); err != nil {
		h.lifecycleError(w, err)
		return
	}
	h.writeAudit(r, "session.cancel", "commissioning_session", id, nil, map[string]any{"status": StatusCancelled})
	detail, _ := h.loadSessionDetail(id)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": detail})
}

func (h *handler) reopenSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body reopenBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Validation(w, map[string][]string{"body": {"Body tidak valid."}})
		return
	}
	if strings.TrimSpace(body.Reason) == "" {
		httpx.Validation(w, map[string][]string{"reason": {"Alasan reopen wajib diisi."}})
		return
	}
	if err := h.reopenRecord(id, body.Reason, currentUserID(r)); err != nil {
		h.lifecycleError(w, err)
		return
	}
	h.writeAudit(r, "session.reopen", "commissioning_session", id, nil, map[string]any{"reason": body.Reason})
	detail, _ := h.loadSessionDetail(id)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": detail})
}

func (h *handler) lifecycleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Err(w, http.StatusNotFound, "Sesi commissioning tidak ditemukan.")
	case errors.Is(err, ErrConflict):
		httpx.Err(w, http.StatusConflict, "Status sesi tidak mengizinkan aksi ini.")
	case errors.Is(err, ErrLocked):
		httpx.Err(w, http.StatusConflict, "Sesi sudah dikunci.")
	default:
		httpx.Validation(w, map[string][]string{"session": {err.Error()}})
	}
}

func (h *handler) cancelRecord(sessionID int64) error {
	session, err := h.loadSession(sessionID)
	if err != nil {
		return err
	}
	if session.Status != StatusInProgress && session.Status != StatusReadyToSign {
		return ErrConflict
	}
	return h.deps.DB.Exec(`UPDATE commissioning_sessions
		SET status = ?, cancelled_at = NOW(), updated_at = NOW()
		WHERE id = ?`, StatusCancelled, sessionID).Error
}

func (h *handler) reopenRecord(sessionID int64, reason string, userID int64) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("alasan reopen wajib diisi")
	}
	session, err := h.loadSession(sessionID)
	if err != nil {
		return err
	}
	if session.Status != StatusPartiallySigned && session.Status != StatusCompleted {
		return ErrConflict
	}
	tx := h.deps.DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	now := time.Now()
	if err := tx.Exec(`UPDATE commissioning_signatures
		SET revoked_at = ?, revoked_by = ?, revoke_reason = ?, updated_at = ?
		WHERE session_id = ? AND revoked_at IS NULL`, now, userID, reason, now, sessionID).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Exec(`UPDATE commissioning_sessions
		SET status = ?, reopen_count = reopen_count + 1, last_reopened_by = ?,
		    last_reopened_at = ?, reopen_reason = ?, completed_at = NULL, ready_at = NULL,
		    snapshot_hash = '', updated_at = ?
		WHERE id = ?`, StatusInProgress, userID, now, reason, now, sessionID).Error; err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}
