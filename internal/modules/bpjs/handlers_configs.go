package bpjs

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/httpx"
)

type configRow struct {
	ID                int64   `gorm:"column:id"`
	UUID              string  `gorm:"column:uuid"`
	EffectiveDate     string  `gorm:"column:effective_date"`
	IsActive          bool    `gorm:"column:is_active"`
	JHTEmployer       float64 `gorm:"column:jht_employer"`
	JHTEmployee       float64 `gorm:"column:jht_employee"`
	JKK               float64 `gorm:"column:jkk"`
	JKM               float64 `gorm:"column:jkm"`
	JPEmployer        float64 `gorm:"column:jp_employer"`
	JPEmployee        float64 `gorm:"column:jp_employee"`
	KesehatanEmployer float64 `gorm:"column:kesehatan_employer"`
	KesehatanEmployee float64 `gorm:"column:kesehatan_employee"`
	MaxWageCap        float64 `gorm:"column:max_wage_cap"`
	Description       string  `gorm:"column:description"`
}

func (c configRow) mapValue() map[string]any {
	return map[string]any{
		"id": c.ID, "uuid": c.UUID,
		"effective_date":     nullIfEmpty(c.EffectiveDate),
		"is_active":          c.IsActive,
		"jht_employer":       c.JHTEmployer,
		"jht_employee":       c.JHTEmployee,
		"jkk":                c.JKK,
		"jkm":                c.JKM,
		"jp_employer":        c.JPEmployer,
		"jp_employee":        c.JPEmployee,
		"kesehatan_employer": c.KesehatanEmployer,
		"kesehatan_employee": c.KesehatanEmployee,
		"max_wage_cap":       c.MaxWageCap,
		"description":        nullIfEmpty(c.Description),
	}
}

func (h *handler) configIndex(w http.ResponseWriter, r *http.Request) {
	q := h.deps.DB.Table("bpjs_configs").Where("deleted_at IS NULL")
	if raw, present := r.URL.Query()["is_active"]; present {
		active := len(raw) > 0 && (raw[0] == "1" || strings.EqualFold(raw[0], "true") || raw[0] == "on")
		q = q.Where("is_active = ?", active)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi BPJS.")
		return
	}
	page := httpx.QueryInt(r, "page", 1)
	perPage := httpx.QueryInt(r, "per_page", 10)
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 10
	}
	var rows []configRow
	err := q.Select(`id, uuid, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			is_active, jht_employer, jht_employee, jkk, jkm, jp_employer, jp_employee,
			kesehatan_employer, kesehatan_employee, max_wage_cap,
			COALESCE(description,'') AS description`).
		Order("effective_date DESC").Offset((page - 1) * perPage).Limit(perPage).Scan(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi BPJS.")
		return
	}
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	httpx.JSON(w, http.StatusOK, paginate(data, total, page, perPage))
}

func (h *handler) configShow(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	var row configRow
	err := h.deps.DB.Table("bpjs_configs").
		Select(`id, uuid, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			is_active, jht_employer, jht_employee, jkk, jkm, jp_employer, jp_employee,
			kesehatan_employer, kesehatan_employee, max_wage_cap,
			COALESCE(description,'') AS description`).
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi BPJS.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row.mapValue()})
}

func idParam(r *http.Request, key string) (int64, bool) {
	id, err := parseInt64Param(chi.URLParam(r, key))
	return id, err == nil && id > 0
}

func validateConfig(body map[string]any, create bool) (map[string][]string, map[string]any) {
	validation := map[string][]string{}
	data := map[string]any{}

	if raw, has := strVal(body, "effective_date"); has {
		if t, ok := parseDate(raw); ok {
			data["effective_date"] = t
		} else {
			validation["effective_date"] = []string{"Tanggal berlaku tidak valid."}
		}
	} else if create {
		validation["effective_date"] = []string{"Tanggal berlaku wajib diisi."}
	}

	for _, field := range []string{
		"jht_employer", "jht_employee", "jkk", "jkm",
		"jp_employer", "jp_employee", "kesehatan_employer", "kesehatan_employee",
	} {
		if val, has := floatVal(body, field); has {
			if val < 0 || val > 100 {
				validation[field] = []string{"Persentase harus di antara 0 dan 100."}
			}
			data[field] = val
		}
	}

	if hasKey(body, "max_wage_cap") {
		if val, has := floatVal(body, "max_wage_cap"); has {
			if val < 0 {
				validation["max_wage_cap"] = []string{"Batas upah tidak boleh negatif."}
			}
			data["max_wage_cap"] = val
		} else {
			data["max_wage_cap"] = 0
		}
	}

	if val, has := strVal(body, "description"); has {
		if len(val) > 255 {
			validation["description"] = []string{"Deskripsi maksimum 255 karakter."}
		}
		data["description"] = val
	} else if hasKey(body, "description") {
		data["description"] = nil
	}

	if val, has := boolVal(body, "is_active"); has {
		data["is_active"] = val
	}

	return validation, data
}

func (h *handler) configDateTaken(date time.Time, excludeID int64) (bool, error) {
	q := h.deps.DB.Table("bpjs_configs").
		Where("deleted_at IS NULL AND DATE(effective_date) = DATE(?)", date)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var count int64
	err := q.Count(&count).Error
	return count > 0, err
}

func (h *handler) configStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	validation, data := validateConfig(body, true)
	if len(validation) > 0 {
		httpx.Validation(w, validation)
		return
	}
	isActive := true
	if val, has := boolVal(body, "is_active"); has {
		isActive = val
	}
	data["is_active"] = isActive
	effective := data["effective_date"].(time.Time)
	taken, err := h.configDateTaken(effective, 0)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa tanggal efektif.")
		return
	}
	if taken {
		httpx.Validation(w, map[string][]string{"effective_date": {"Sudah ada konfigurasi dengan tanggal efektif ini."}})
		return
	}

	uid := actorID(r)
	data["uuid"] = uuid()
	data["created_at"] = time.Now()
	data["updated_at"] = time.Now()
	if uid != nil {
		data["created_by"] = *uid
		data["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("bpjs_configs").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan konfigurasi BPJS.")
		return
	}
	var row configRow
	if err := h.deps.DB.Table("bpjs_configs").
		Select(`id, uuid, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			is_active, jht_employer, jht_employee, jkk, jkm, jp_employer, jp_employee,
			kesehatan_employer, kesehatan_employee, max_wage_cap,
			COALESCE(description,'') AS description`).
		Where("uuid = ?", data["uuid"]).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konfigurasi tersimpan, tetapi gagal dimuat ulang.")
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Konfigurasi BPJS berhasil dibuat.",
		"data":    row.mapValue(),
	})
}

func (h *handler) configUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	var current configRow
	if err := h.deps.DB.Table("bpjs_configs").
		Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	validation, data := validateConfig(body, false)
	if len(validation) > 0 {
		httpx.Validation(w, validation)
		return
	}
	if raw, has := data["effective_date"]; has {
		effective := raw.(time.Time)
		taken, err := h.configDateTaken(effective, id)
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa tanggal efektif.")
			return
		}
		if taken {
			httpx.Validation(w, map[string][]string{"effective_date": {"Sudah ada konfigurasi dengan tanggal efektif ini."}})
			return
		}
	}
	if len(data) > 0 {
		data["updated_at"] = time.Now()
		if uid := actorID(r); uid != nil {
			data["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("bpjs_configs").Where("id = ?", id).Updates(data).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan konfigurasi BPJS.")
			return
		}
	}
	var row configRow
	if err := h.deps.DB.Table("bpjs_configs").
		Select(`id, uuid, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			is_active, jht_employer, jht_employee, jkk, jkm, jp_employer, jp_employee,
			kesehatan_employer, kesehatan_employee, max_wage_cap,
			COALESCE(description,'') AS description`).
		Where("id = ?", id).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konfigurasi tersimpan, tetapi gagal dimuat ulang.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Konfigurasi BPJS berhasil diperbarui.",
		"data":    row.mapValue(),
	})
}

func (h *handler) configDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	var current configRow
	if err := h.deps.DB.Table("bpjs_configs").
		Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	if current.IsActive {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Konfigurasi aktif tidak dapat dihapus. Nonaktifkan dulu.")
		return
	}
	if err := h.deps.DB.Table("bpjs_configs").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": time.Now(),
		"updated_at": time.Now(),
	}).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus konfigurasi BPJS.")
		return
	}
	httpx.OK(w, "Konfigurasi BPJS berhasil dihapus.")
}

func (h *handler) configActivate(w http.ResponseWriter, r *http.Request) {
	h.setConfigActive(w, r, true, "Konfigurasi berhasil diaktifkan.")
}

func (h *handler) configDeactivate(w http.ResponseWriter, r *http.Request) {
	h.setConfigActive(w, r, false, "Konfigurasi berhasil dinonaktifkan.")
}

func (h *handler) setConfigActive(w http.ResponseWriter, r *http.Request, active bool, message string) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	var current configRow
	if err := h.deps.DB.Table("bpjs_configs").
		Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Konfigurasi BPJS tidak ditemukan.")
		return
	}
	updates := map[string]any{"is_active": active, "updated_at": time.Now()}
	if uid := actorID(r); uid != nil {
		updates["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("bpjs_configs").Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal mengubah status konfigurasi BPJS.")
		return
	}
	var row configRow
	if err := h.deps.DB.Table("bpjs_configs").
		Select(`id, uuid, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			is_active, jht_employer, jht_employee, jkk, jkm, jp_employer, jp_employee,
			kesehatan_employer, kesehatan_employee, max_wage_cap,
			COALESCE(description,'') AS description`).
		Where("id = ?", id).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Status tersimpan, tetapi gagal dimuat ulang.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": message, "data": row.mapValue()})
}
