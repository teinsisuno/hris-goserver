package leave

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"hris/internal/httpx"
)

func humanSize(size int64) string {
	if size >= 1048576 {
		return fmt.Sprintf("%.1f MB", float64(size)/1048576)
	}
	if size >= 1024 {
		return fmt.Sprintf("%.0f KB", float64(size)/1024)
	}
	return fmt.Sprintf("%d B", size)
}

func documentURL(path string) string {
	return "/storage/" + strings.TrimPrefix(path, "/")
}

func (h *handler) indexDocuments(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok || h.service().findRequest(id) == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var docs []LeaveDocument
	h.db().Table("leave_documents").Where("leave_request_id = ? AND deleted_at IS NULL", id).Order("id DESC").Scan(&docs)
	out := make([]map[string]any, 0, len(docs))
	for _, doc := range docs {
		size, _ := strconv.ParseInt(deref(doc.FileSize), 10, 64)
		var uploaded any
		if doc.CreatedAt.Valid {
			uploaded = doc.CreatedAt.Time.Format("2006-01-02 15:04:05")
		}
		out = append(out, map[string]any{
			"id":          doc.ID,
			"title":       doc.Title,
			"file_name":   doc.FileName,
			"file_size":   size,
			"human_size":  humanSize(size),
			"mime_type":   doc.MimeType,
			"url":         documentURL(doc.FilePath),
			"notes":       doc.Notes,
			"uploaded_at": uploaded,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) storeDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok || h.service().findRequest(id) == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var typeCode string
	if err := h.db().Table("leave_requests lr").
		Select("lt.code").
		Joins("JOIN leave_types lt ON lt.id = lr.leave_type_id").
		Where("lr.id = ? AND lr.deleted_at IS NULL", id).
		Scan(&typeCode).Error; err != nil || typeCode == "" {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if !isAttachmentType(typeCode) {
		fieldError(w, "file", "Lampiran hanya tersedia untuk Cuti Sakit (SKT).")
		return
	}
	settings := h.settings()
	maxKb := settings.Int("attachment_max_size_kb")
	if maxKb <= 0 {
		maxKb = 5120
	}
	maxBytes := int64(maxKb) * 1024

	if err := r.ParseMultipartForm(maxBytes + 4*1024*1024); err != nil {
		fieldError(w, "file", "Berkas gagal dibaca.")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		fieldError(w, "file", "Berkas wajib diunggah.")
		return
	}
	defer file.Close()

	// Spec §3: lampiran SKT hanya gambar jpg/png.
	allowed := "jpg,jpeg,png"
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(header.Filename), "."))
	if ext == "" || !mimeAllowed(allowed, ext) {
		fieldError(w, "file", "Jenis berkas harus salah satu dari: "+allowed+".")
		return
	}
	if header.Size > maxBytes {
		fieldError(w, "file", fmt.Sprintf("Ukuran berkas maksimal %d KB.", maxKb))
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = header.Filename
	}
	if len(title) > 200 {
		title = title[:200]
	}
	notes := strings.TrimSpace(r.FormValue("notes"))
	if len(notes) > 500 {
		notes = notes[:500]
	}

	storageDir := h.storageDir()
	relDir := filepath.Join("leaves", strconv.FormatInt(id, 10))
	if err := os.MkdirAll(filepath.Join(storageDir, relDir), 0o755); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas.")
		return
	}
	storedName := randomHex(24) + "." + ext
	relPath := filepath.Join(relDir, storedName)
	dstPath := filepath.Join(storageDir, relPath)
	dst, err := os.Create(dstPath)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas.")
		return
	}
	written, err := io.Copy(dst, file)
	dst.Close()
	if err != nil {
		_ = os.Remove(dstPath)
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas.")
		return
	}

	userID := h.userID(r)
	var titlePtr, notesPtr *string
	if title != "" {
		titlePtr = &title
	}
	if notes != "" {
		notesPtr = &notes
	}
	fileName := header.Filename
	sizeStr := strconv.FormatInt(written, 10)
	mime := header.Header.Get("Content-Type")
	if mime == "" {
		mime = "application/octet-stream"
	}
	res := h.db().Exec(`INSERT INTO leave_documents
		(uuid, leave_request_id, title, file_path, file_name, file_size, mime_type, notes,
		 created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuid(), id, titlePtr, relPath, fileName, sizeStr, mime, notesPtr, userID, userID)
	if res.Error != nil {
		_ = os.Remove(dstPath)
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan dokumen.")
		return
	}
	var doc LeaveDocument
	h.db().Table("leave_documents").Order("id DESC").Limit(1).Take(&doc)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Dokumen berhasil diunggah.",
		"data": map[string]any{
			"id":         doc.ID,
			"title":      doc.Title,
			"file_name":  doc.FileName,
			"human_size": humanSize(written),
			"url":        documentURL(doc.FilePath),
		},
	})
}

func (h *handler) destroyDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var doc LeaveDocument
	if err := h.db().Table("leave_documents").Where("id = ? AND deleted_at IS NULL", id).Take(&doc).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	_ = os.Remove(filepath.Join(h.storageDir(), doc.FilePath))
	h.db().Table("leave_documents").Where("id = ?", id).Update("deleted_at", sqlNow())
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Dokumen dihapus."})
}

func (h *handler) storageDir() string {
	dir := h.deps.Cfg.StorageDir
	if dir == "" {
		dir = "./storage/app/public"
	}
	return dir
}

func mimeAllowed(allowed, ext string) bool {
	for _, part := range strings.Split(allowed, ",") {
		if strings.EqualFold(strings.TrimSpace(part), ext) {
			return true
		}
	}
	return false
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
