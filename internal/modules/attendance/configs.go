package attendance

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

var allowedConfigPages = map[string]bool{
	"manual-sync":                true,
	"auto-sync":                  true,
	"sync-kehadiran":             true,
	"import":                     true,
	"recap":                      true,
	"consecutive":                true,
	"hitung-lembur-general":      true,
	"hitung-lembur-group":        true,
	"hitung-lembur-kalkulasi-ov": true,
	"hitung-lembur-rate-um":      true,
	"hitung-lembur-um-ov":        true,
	"hitung-lembur-engine":       true,
}

func (h *handler) configIndex(w http.ResponseWriter, _ *http.Request) {
	var rows []struct {
		ID        int64        `gorm:"column:id"`
		Page      string       `gorm:"column:page"`
		Config    []byte       `gorm:"column:config"`
		UpdatedAt sql.NullTime `gorm:"column:updated_at"`
	}
	h.deps.DB.Raw(`SELECT id, page, config, updated_at FROM attendance_configs ORDER BY page`).Scan(&rows)
	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		cfg := jsonBytesToMap(row.Config)
		if len(cfg) == 0 {
			cfg = map[string]any{}
		}
		var updated any
		if row.UpdatedAt.Valid {
			updated = row.UpdatedAt.Time.Format("2006-01-02 15:04:05")
		}
		data = append(data, map[string]any{
			"id": row.ID, "page": row.Page, "config": cfg, "updated_at": updated,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

var hitungLemburCapKeys = []string{"workday", "saturday", "sunday_holiday"}

// validateHitungLemburGeneral rejects overtime caps that are not multiples of
// the 30-minute rounding interval. Capping runs after rounding, so a cap of 8
// would otherwise leave a final result that is not a rounded value. Zero or a
// missing key means no cap and is always valid.
func validateHitungLemburGeneral(cfg map[string]any) map[string][]string {
	if cfg == nil {
		return nil
	}
	raw, ok := cfg["max_overtime_minutes"]
	if !ok || raw == nil {
		return nil
	}
	caps, ok := raw.(map[string]any)
	if !ok {
		return map[string][]string{"config.max_overtime_minutes": {"Format maks lembur tidak valid."}}
	}
	errs := map[string][]string{}
	for _, key := range hitungLemburCapKeys {
		v, ok := caps[key]
		if !ok || v == nil {
			continue
		}
		n, okInt := asInt(v)
		if !okInt {
			errs["config.max_overtime_minutes."+key] = []string{"Maks lembur harus berupa bilangan bulat."}
			continue
		}
		if n < 0 {
			errs["config.max_overtime_minutes."+key] = []string{"Maks lembur tidak boleh negatif."}
			continue
		}
		if n%30 != 0 {
			errs["config.max_overtime_minutes."+key] = []string{"Maks lembur harus kelipatan 30 menit."}
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return errs
}

func (h *handler) configShow(w http.ResponseWriter, r *http.Request) {
	page := chi.URLParam(r, "page")
	if !allowedConfigPages[page] {
		httpx.Validation(w, map[string][]string{"page": {"Halaman konfigurasi tidak dikenal."}})
		return
	}
	cfg := h.pageConfig(page)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{"page": page, "config": cfg}})
}

func (h *handler) configUpdate(w http.ResponseWriter, r *http.Request) {
	page := chi.URLParam(r, "page")
	if !allowedConfigPages[page] {
		httpx.Validation(w, map[string][]string{"page": {"Halaman konfigurasi tidak dikenal."}})
		return
	}
	var body struct {
		Config map[string]any `json:"config"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Config == nil {
		httpx.Validation(w, map[string][]string{"config": {"The config field is required."}})
		return
	}
	if page == "hitung-lembur-general" {
		if errs := validateHitungLemburGeneral(body.Config); len(errs) > 0 {
			httpx.Validation(w, errs)
			return
		}
	}
	uid := currentUserID(r)
	payload := jsonObjectBytes(body.Config)

	var id int64
	h.deps.DB.Raw(`SELECT id FROM attendance_configs WHERE page = ? ORDER BY id LIMIT 1`, page).Scan(&id)
	if id > 0 {
		if uid > 0 {
			h.deps.DB.Exec(`UPDATE attendance_configs SET config = ?, updated_by = ?, updated_at = NOW() WHERE id = ?`,
				payload, uid, id)
		} else {
			h.deps.DB.Exec(`UPDATE attendance_configs SET config = ?, updated_at = NOW() WHERE id = ?`, payload, id)
		}
	} else {
		h.deps.DB.Exec(`INSERT INTO attendance_configs
			(uuid, scope_type, version, page, config, updated_by, created_at, updated_at)
			VALUES (?, 'instance', 1, ?, ?, ?, NOW(), NOW())`,
			randomUUID(), page, payload, nullableID(uid))
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Config saved.",
		"data":    httpx.H{"page": page, "config": body.Config},
	})
}
