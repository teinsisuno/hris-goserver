package settings

import (
	"bytes"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type pageSettingRow struct {
	ID            int64      `gorm:"column:id"`
	PageKey       string     `gorm:"column:page_key"`
	Settings      []byte     `gorm:"column:settings"`
	UpdatedByName *string    `gorm:"column:updated_by_name"`
	UpdatedAt     *time.Time `gorm:"column:updated_at"`
}

func pageSettingsValue(b []byte, fallbackEmptyObject bool) any {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		if fallbackEmptyObject {
			return httpx.H{}
		}
		return []any{}
	}
	return json.RawMessage(trimmed)
}

func (h *handler) pageSettingsIndex(w http.ResponseWriter, r *http.Request) {
	rows := []pageSettingRow{}
	err := h.deps.DB.Table("page_settings ps").
		Select("ps.id, ps.page_key, ps.settings, ps.updated_at, u.name AS updated_by_name").
		Joins("LEFT JOIN users u ON u.id = ps.updated_by").
		Where("ps.deleted_at IS NULL").
		Order("ps.page_key").
		Find(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	out := make([]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, httpx.H{
			"page_key":   row.PageKey,
			"settings":   pageSettingsValue(row.Settings, false),
			"updated_by": nilStr(row.UpdatedByName),
			"updated_at": fmtTime(row.UpdatedAt),
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) pageSettingShow(w http.ResponseWriter, r *http.Request) {
	pageKey := chi.URLParam(r, "pageKey")
	user := auth.UserFrom(r.Context())

	var row pageSettingRow
	found := true
	err := h.deps.DB.Table("page_settings ps").
		Select("ps.id, ps.page_key, ps.settings, ps.updated_at, u.name AS updated_by_name").
		Joins("LEFT JOIN users u ON u.id = ps.updated_by").
		Where("ps.page_key = ? AND ps.deleted_at IS NULL", pageKey).
		Take(&row).Error
	if err != nil {
		found = false
	} else {
		found = row.ID != 0
	}

	data := any(httpx.H{})
	updatedBy := any(nil)
	updatedAt := any(nil)
	if found {
		data = pageSettingsValue(row.Settings, true)
		updatedBy = nilStr(row.UpdatedByName)
		updatedAt = fmtTime(row.UpdatedAt)
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":       data,
		"page_key":   pageKey,
		"exists":     found,
		"can_manage": user != nil && user.Can("manage page settings"),
		"updated_by": updatedBy,
		"updated_at": updatedAt,
	})
}

func (h *handler) pageSettingUpdate(w http.ResponseWriter, r *http.Request) {
	pageKey := chi.URLParam(r, "pageKey")
	user := auth.UserFrom(r.Context())

	var body struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&body); err != nil {
		v := newV()
		v.add("settings", "The settings field is required.")
		v.send(w)
		return
	}

	v := newV()
	trimmed := bytes.TrimSpace(body.Settings)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		v.add("settings", "The settings field is required.")
	} else if trimmed[0] != '{' && trimmed[0] != '[' {
		v.add("settings", "The settings field must be an array.")
	}
	if !v.ok() {
		v.send(w)
		return
	}
	if !json.Valid(trimmed) {
		v.add("settings", "The settings field must be an array.")
		v.send(w)
		return
	}
	// Laravel's `required` treats an empty array (including a JSON object with
	// no keys) as empty.
	var decoded any
	if json.Unmarshal(trimmed, &decoded) == nil {
		empty := false
		switch x := decoded.(type) {
		case map[string]any:
			empty = len(x) == 0
		case []any:
			empty = len(x) == 0
		}
		if empty {
			v.add("settings", "The settings field is required.")
			v.send(w)
			return
		}
	}

	var existing struct {
		ID   int64  `gorm:"column:id"`
		UUID string `gorm:"column:uuid"`
	}
	_ = h.deps.DB.Table("page_settings").
		Select("id, uuid").
		Where("page_key = ?", pageKey).
		Take(&existing).Error

	now := dbNow()
	if existing.ID > 0 {
		if err := h.deps.DB.Exec(`UPDATE page_settings
			SET settings = ?, updated_by = ?, deleted_at = NULL, updated_at = ?
			WHERE id = ?`, string(trimmed), user.ID, now, existing.ID).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else {
		if err := h.deps.DB.Exec(`INSERT INTO page_settings
			(uuid, scope_type, version, page_key, settings, updated_by, created_at, updated_at)
			VALUES (?, 'instance', 1, ?, ?, ?, ?, ?)`,
			newUUID(), pageKey, string(trimmed), user.ID, now, now).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	var saved struct {
		UpdatedAt *time.Time `gorm:"column:updated_at"`
	}
	_ = h.deps.DB.Table("page_settings").
		Select("updated_at").
		Where("page_key = ?", pageKey).
		Take(&saved).Error

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":    "Pengaturan halaman berhasil disimpan",
		"data":       json.RawMessage(trimmed),
		"page_key":   pageKey,
		"updated_by": user.Name,
		"updated_at": fmtTime(saved.UpdatedAt),
	})
}

func (h *handler) pageSettingDestroy(w http.ResponseWriter, r *http.Request) {
	pageKey := chi.URLParam(r, "pageKey")

	_ = h.deps.DB.Exec(`UPDATE page_settings SET deleted_at = ?
		WHERE page_key = ? AND deleted_at IS NULL`, dbNow(), pageKey).Error

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":  "Pengaturan halaman berhasil direset ke default",
		"page_key": pageKey,
	})
}
