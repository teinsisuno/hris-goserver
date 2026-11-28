package leave

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hris/internal/httpx"
)

func (h *handler) importPreview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10*1024*1024 + 4*1024*1024); err != nil {
		fieldError(w, "file", "Berkas gagal dibaca.")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		fieldError(w, "file", "Berkas wajib diunggah.")
		return
	}
	defer file.Close()

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(header.Filename), "."))
	if ext != "xlsx" && ext != "xls" && ext != "csv" {
		fieldError(w, "file", "Berkas harus berformat .xlsx, .xls, atau .csv.")
		return
	}
	if header.Size > 10*1024*1024 {
		fieldError(w, "file", "Ukuran berkas maksimal 10 MB.")
		return
	}
	if ext == "xls" {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": "Format .xls belum didukung. Simpan berkas sebagai .xlsx atau .csv."})
		return
	}

	dir := tempImportDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas sementara.")
		return
	}
	userID := h.userID(r)
	path := filepath.Join(dir, fmt.Sprintf("user-%d.%s", userID, ext))
	_ = os.Remove(path)
	dst, err := os.Create(path)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas sementara.")
		return
	}
	if _, err := io.Copy(dst, file); err != nil {
		dst.Close()
		_ = os.Remove(path)
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas sementara.")
		return
	}
	dst.Close()

	parser := newImportParser(h.db(), h.resolver())
	parser.analyze(path, ext)
	if parser.headerErr != "" {
		_ = os.Remove(path)
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": parser.headerErr})
		return
	}
	sha, err := sha1File(path)
	if err != nil {
		_ = os.Remove(path)
		httpx.Err(w, http.StatusInternalServerError, "Gagal membaca berkas.")
		return
	}

	token := randomString(48)
	importCacheMu.Lock()
	importCache[token] = importRecord{
		UserID: userID, Path: path, Name: header.Filename, SHA1: sha,
		Expires: time.Now().Add(60 * time.Minute),
	}
	importCacheMu.Unlock()

	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{
		"token": token,
		"file": map[string]any{
			"name": header.Filename,
			"size": header.Size,
		},
		"summary": parser.summaryMap(),
		"rows":    parser.rows,
	}})
}

func (h *handler) importStore(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	token, _ := bodyString(body, "token")
	if len(token) != 48 {
		fieldError(w, "token", "Token pratinjau tidak valid.")
		return
	}

	importCacheMu.Lock()
	record, found := importCache[token]
	importCacheMu.Unlock()

	if !found || record.UserID != h.userID(r) || time.Now().After(record.Expires) {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	if _, err := os.Stat(record.Path); err != nil {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	sha, err := sha1File(record.Path)
	if err != nil || sha != record.SHA1 {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(record.Path), "."))
	parser := newImportParser(h.db(), h.resolver())
	parser.analyze(record.Path, ext)
	if parser.headerErr != "" {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": parser.headerErr})
		return
	}

	saved, skipped, failed := parser.commit(h.service(), h.userID(r))

	_ = os.Remove(record.Path)
	importCacheMu.Lock()
	delete(importCache, token)
	importCacheMu.Unlock()

	message := fmt.Sprintf("%d record cuti berhasil diimpor.", saved)
	if skipped != 0 {
		message += fmt.Sprintf(" %d dilewati karena tanggalnya sudah dipakai atau hari libur.", skipped)
	}
	if len(failed) != 0 {
		message += fmt.Sprintf(" %d baris gagal.", len(failed))
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data": map[string]any{
			"saved":   saved,
			"skipped": skipped,
			"failed":  failed,
			"summary": parser.summaryMap(),
		},
	})
}
