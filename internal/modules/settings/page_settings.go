package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
	"hris/internal/platform/pagesettings"
)

func pageSettingsValue(b []byte) any {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return httpx.H{}
	}
	return json.RawMessage(trimmed)
}

func pageSettingUpdatedBy(name string) any {
	if name == "" {
		return nil
	}
	return name
}

func (h *handler) pageSettingShow(w http.ResponseWriter, r *http.Request) {
	pageKey := chi.URLParam(r, "pageKey")
	user := auth.UserFrom(r.Context())

	record, found, err := h.pageSettings.Get(pageKey)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	data := any(httpx.H{})
	updatedBy := any(nil)
	updatedAt := any(nil)
	if found {
		data = pageSettingsValue(record.Settings)
		updatedBy = pageSettingUpdatedBy(record.UpdatedByName)
		updatedAt = fmtTime(&record.UpdatedAt)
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
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}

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

	record, err := h.pageSettings.Save(pageKey, trimmed, user.ID, user.Name)
	if err != nil {
		if errors.Is(err, pagesettings.ErrPageKeyRequired) || errors.Is(err, pagesettings.ErrUnregisteredPageKey) {
			v := newV()
			v.add("page_key", err.Error())
			v.send(w)
			return
		}
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":    "Pengaturan halaman berhasil disimpan",
		"data":       json.RawMessage(trimmed),
		"page_key":   record.PageKey,
		"updated_by": user.Name,
		"updated_at": fmtTime(&record.UpdatedAt),
	})
}

func (h *handler) pageSettingDestroy(w http.ResponseWriter, r *http.Request) {
	pageKey := chi.URLParam(r, "pageKey")

	if err := h.pageSettings.Reset(pageKey); err != nil {
		if errors.Is(err, pagesettings.ErrPageKeyRequired) || errors.Is(err, pagesettings.ErrUnregisteredPageKey) {
			v := newV()
			v.add("page_key", err.Error())
			v.send(w)
			return
		}
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":  "Pengaturan halaman berhasil direset ke default",
		"page_key": pageKey,
	})
}
