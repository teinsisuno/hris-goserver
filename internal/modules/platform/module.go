package platform

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
	"hris/internal/httpx"
)

type handler struct{ deps *core.Deps }

func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Get("/api/company", h.company)

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Get("/api/notifications", h.notifications)
		r.Post("/api/notifications/mark-all-read", h.markAllRead)
		r.Post("/api/notifications/{id}/mark-read", h.markRead)
	})
}

func (h *handler) company(w http.ResponseWriter, _ *http.Request) {
	var row struct {
		Name     sql.NullString `gorm:"column:name"`
		LogoPath sql.NullString `gorm:"column:logo_path"`
	}
	_ = h.deps.DB.Table("companies").Select("name, logo_path").Take(&row).Error
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"name":      row.Name.String,
		"logo_path": nullable(row.LogoPath),
	}})
}

func (h *handler) notifications(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	page, perPage := httpx.PageParams(r, 10)
	offset := (page - 1) * perPage

	var total int64
	_ = h.deps.DB.Table("notifications").
		Where("notifiable_type = ? AND notifiable_id = ?", auth.UserModelType, user.ID).
		Count(&total).Error

	var rows []map[string]any
	_ = h.deps.DB.Table("notifications").
		Where("notifiable_type = ? AND notifiable_id = ?", auth.UserModelType, user.ID).
		Order("created_at DESC").Offset(offset).Limit(perPage).Find(&rows).Error
	if rows == nil {
		rows = []map[string]any{}
	}
	for _, row := range rows {
		normalizeNotification(row)
	}

	var unread int64
	_ = h.deps.DB.Table("notifications").
		Where("notifiable_type = ? AND notifiable_id = ? AND read_at IS NULL", auth.UserModelType, user.ID).
		Count(&unread).Error

	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	paginator := httpx.H{
		"current_page": page,
		"data":         rows,
		"from":         nil,
		"last_page":    lastPage,
		"per_page":     perPage,
		"to":           nil,
		"total":        total,
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"notifications": paginator,
		"unread_count":  unread,
	}})
}

func (h *handler) markRead(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	id := chi.URLParam(r, "id")
	_ = h.deps.DB.Exec(`UPDATE notifications SET read_at = ?
		WHERE id = ? AND notifiable_type = ? AND notifiable_id = ? AND read_at IS NULL`,
		time.Now(), id, auth.UserModelType, user.ID).Error
	httpx.OK(w, "Notifikasi berhasil ditandai telah dibaca")
}

func (h *handler) markAllRead(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	_ = h.deps.DB.Exec(`UPDATE notifications SET read_at = ?
		WHERE notifiable_type = ? AND notifiable_id = ? AND read_at IS NULL`,
		time.Now(), auth.UserModelType, user.ID).Error
	httpx.OK(w, "Semua notifikasi berhasil ditandai telah dibaca")
}

func normalizeNotification(row map[string]any) {
	// Laravel casts the payload column to an array. GORM returns the raw JSON
	// string, so the bell and the desktop client would see `data` as text.
	switch raw := row["data"].(type) {
	case string:
		var parsed map[string]any
		if json.Unmarshal([]byte(raw), &parsed) == nil {
			row["data"] = parsed
		}
	case []byte:
		var parsed map[string]any
		if json.Unmarshal(raw, &parsed) == nil {
			row["data"] = parsed
		}
	}
	if v, ok := row["read_at"]; ok && v == nil {
		row["read"] = false
	} else if v, ok := row["read_at"]; ok && v != nil {
		row["read"] = true
	}
}

func nullable(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}
