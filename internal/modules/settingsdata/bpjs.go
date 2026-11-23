package settingsdata

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"hris/internal/httpx"
)

type bpjsConfigRow struct {
	ID                int64          `gorm:"column:id"`
	UUID              string         `gorm:"column:uuid"`
	ScopeType         string         `gorm:"column:scope_type"`
	ScopeID           sql.NullInt64  `gorm:"column:scope_id"`
	EndDate           sql.NullTime   `gorm:"column:end_date"`
	Version           int            `gorm:"column:version"`
	EffectiveDate     sql.NullTime   `gorm:"column:effective_date"`
	IsActive          bool           `gorm:"column:is_active"`
	JhtEmployer       sql.NullString `gorm:"column:jht_employer"`
	JhtEmployee       sql.NullString `gorm:"column:jht_employee"`
	Jkk               sql.NullString `gorm:"column:jkk"`
	Jkm               sql.NullString `gorm:"column:jkm"`
	JpEmployer        sql.NullString `gorm:"column:jp_employer"`
	JpEmployee        sql.NullString `gorm:"column:jp_employee"`
	KesehatanEmployer sql.NullString `gorm:"column:kesehatan_employer"`
	KesehatanEmployee sql.NullString `gorm:"column:kesehatan_employee"`
	MaxWageCap        sql.NullString `gorm:"column:max_wage_cap"`
	Description       sql.NullString `gorm:"column:description"`
	CreatedBy         sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy         sql.NullInt64  `gorm:"column:updated_by"`
	CreatedAt         sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt         sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt         sql.NullTime   `gorm:"column:deleted_at"`
}

func (r bpjsConfigRow) mapValue() httpx.H {
	return httpx.H{
		"id":                 r.ID,
		"uuid":               r.UUID,
		"scope_type":         r.ScopeType,
		"scope_id":           ni(r.ScopeID),
		"end_date":           ndate(r.EndDate),
		"version":            r.Version,
		"effective_date":     ndatetime(r.EffectiveDate),
		"is_active":          r.IsActive,
		"jht_employer":       ns(r.JhtEmployer),
		"jht_employee":       ns(r.JhtEmployee),
		"jkk":                ns(r.Jkk),
		"jkm":                ns(r.Jkm),
		"jp_employer":        ns(r.JpEmployer),
		"jp_employee":        ns(r.JpEmployee),
		"kesehatan_employer": ns(r.KesehatanEmployer),
		"kesehatan_employee": ns(r.KesehatanEmployee),
		"max_wage_cap":       ns(r.MaxWageCap),
		"description":        ns(r.Description),
		"created_by":         ni(r.CreatedBy),
		"updated_by":         ni(r.UpdatedBy),
		"created_at":         nts(r.CreatedAt),
		"updated_at":         nts(r.UpdatedAt),
		"deleted_at":         nts(r.DeletedAt),
	}
}

var pctFields = []string{
	"jht_employer", "jht_employee", "jkk", "jkm",
	"jp_employer", "jp_employee", "kesehatan_employer", "kesehatan_employee",
}

func (h *handler) bpjsIndex(w http.ResponseWriter, r *http.Request) {
	q := h.deps.DB.Table("bpjs_configs").Where("deleted_at IS NULL")
	if raw, present := r.URL.Query()["is_active"]; present {
		active := len(raw) > 0 && (raw[0] == "1" || strings.EqualFold(raw[0], "true") || raw[0] == "on")
		q = q.Where("is_active = ?", active)
	}
	var total int64
	q.Count(&total)
	page := httpx.QueryInt(r, "page", 1)
	perPage := httpx.QueryInt(r, "per_page", 10)
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 10
	}
	var rows []bpjsConfigRow
	q.Order("effective_date DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&rows)
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	httpx.JSON(w, http.StatusOK, laravelPaginator(r, data, total, page, perPage))
}

func (h *handler) bpjsShow(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	var row bpjsConfigRow
	if err := h.deps.DB.Table("bpjs_configs").Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row.mapValue()})
}

func (h *handler) bpjsStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := validateBpjs(body, true)
	if !v.empty() {
		v.respond(w)
		return
	}
	isActive := true
	if val, has := boolVal(body, "is_active"); has {
		isActive = val
	}
	data["is_active"] = isActive
	data["uuid"] = newUUID()
	data["created_at"] = now()
	data["updated_at"] = now()
	if uid := currentUserID(r); uid != nil {
		data["created_by"] = *uid
	}

	if isActive {
		eff := data["effective_date"]
		h.deps.DB.Table("bpjs_configs").
			Where("effective_date <= ? AND deleted_at IS NULL", eff).
			Update("is_active", false)
	}
	if err := h.deps.DB.Table("bpjs_configs").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan konfigurasi BPJS.")
		return
	}
	var row bpjsConfigRow
	h.deps.DB.Table("bpjs_configs").Where("uuid = ?", data["uuid"]).Take(&row)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Konfigurasi BPJS berhasil dibuat.",
		"data":    row.mapValue(),
	})
}

func (h *handler) bpjsUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	var current bpjsConfigRow
	if err := h.deps.DB.Table("bpjs_configs").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := validateBpjs(body, false)
	if !v.empty() {
		v.respond(w)
		return
	}
	if len(data) > 0 {
		data["updated_at"] = now()
		if uid := currentUserID(r); uid != nil {
			data["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("bpjs_configs").Where("id = ?", id).Updates(data).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan konfigurasi BPJS.")
			return
		}
	}
	var row bpjsConfigRow
	h.deps.DB.Table("bpjs_configs").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Konfigurasi BPJS berhasil diperbarui.",
		"data":    row.mapValue(),
	})
}

func (h *handler) bpjsDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	var current bpjsConfigRow
	if err := h.deps.DB.Table("bpjs_configs").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	h.deps.DB.Table("bpjs_configs").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": now(),
		"updated_at": now(),
	})
	httpx.OK(w, "Konfigurasi BPJS berhasil dihapus.")
}

func (h *handler) bpjsActivate(w http.ResponseWriter, r *http.Request) {
	h.bpjsSetActive(w, r, true, "Konfigurasi berhasil diaktifkan.")
}

func (h *handler) bpjsDeactivate(w http.ResponseWriter, r *http.Request) {
	h.bpjsSetActive(w, r, false, "Konfigurasi berhasil dinonaktifkan.")
}

func (h *handler) bpjsSetActive(w http.ResponseWriter, r *http.Request, active bool, message string) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	var current bpjsConfigRow
	if err := h.deps.DB.Table("bpjs_configs").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	updates := map[string]any{"is_active": active, "updated_at": now()}
	if uid := currentUserID(r); uid != nil {
		updates["updated_by"] = *uid
	}
	h.deps.DB.Table("bpjs_configs").Where("id = ?", id).Updates(updates)
	var row bpjsConfigRow
	h.deps.DB.Table("bpjs_configs").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": message, "data": row.mapValue()})
}

func (h *handler) bpjsActive(w http.ResponseWriter, _ *http.Request) {
	var row bpjsConfigRow
	err := h.deps.DB.Table("bpjs_configs").
		Where("is_active = 1 AND deleted_at IS NULL AND effective_date <= ?", now()).
		Order("effective_date DESC").Take(&row).Error
	if err != nil {
		httpx.JSON(w, http.StatusOK, httpx.H{"data": nil})
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row.mapValue()})
}

func validateBpjs(body map[string]any, create bool) (*validation, map[string]any) {
	v := newValidation()
	data := map[string]any{}

	if create {
		if raw, has := strVal(body, "effective_date"); has {
			if t, ok := parseDate(raw); ok {
				data["effective_date"] = t
			} else {
				v.add("effective_date", "Tanggal berlaku tidak valid.")
			}
		} else {
			v.add("effective_date", "Tanggal berlaku wajib diisi.")
		}
	} else if raw, has := strVal(body, "effective_date"); has {
		if t, ok := parseDate(raw); ok {
			data["effective_date"] = t
		} else {
			v.add("effective_date", "Tanggal berlaku tidak valid.")
		}
	}

	if val, has := boolVal(body, "is_active"); has {
		data["is_active"] = val
	}

	for _, field := range pctFields {
		if val, has := floatVal(body, field); has {
			if val < 0 || val > 100 {
				v.add(field, "Persentase harus di antara 0 dan 100.")
			}
			data[field] = val
		}
	}

	if hasKey(body, "max_wage_cap") {
		if val, has := floatVal(body, "max_wage_cap"); has {
			if val < 0 {
				v.add("max_wage_cap", "Batas upah tidak boleh negatif.")
			}
			data["max_wage_cap"] = val
		} else {
			data["max_wage_cap"] = nil
		}
	}
	if val, has := strVal(body, "description"); has {
		if len(val) > 500 {
			v.add("description", "Deskripsi terlalu panjang.")
		}
		data["description"] = val
	} else if hasKey(body, "description") {
		data["description"] = nil
	}
	return v, data
}

func parseDate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"2006-01-02", time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
