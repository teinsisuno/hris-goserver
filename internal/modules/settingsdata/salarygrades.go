package settingsdata

import (
	"database/sql"
	"net/http"
	"strings"

	"hris/internal/httpx"
)

type salaryGradeRow struct {
	ID            int64          `gorm:"column:id"`
	UUID          string         `gorm:"column:uuid"`
	ScopeType     string         `gorm:"column:scope_type"`
	ScopeID       sql.NullInt64  `gorm:"column:scope_id"`
	EffectiveDate sql.NullTime   `gorm:"column:effective_date"`
	EndDate       sql.NullTime   `gorm:"column:end_date"`
	Version       int            `gorm:"column:version"`
	Name          string         `gorm:"column:name"`
	Code          string         `gorm:"column:code"`
	MinSalary     sql.NullString `gorm:"column:min_salary"`
	MaxSalary     sql.NullString `gorm:"column:max_salary"`
	Description   sql.NullString `gorm:"column:description"`
	IsActive      bool           `gorm:"column:is_active"`
	CreatedBy     sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy     sql.NullInt64  `gorm:"column:updated_by"`
	SyncedAt      sql.NullTime   `gorm:"column:synced_at"`
	CreatedAt     sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt     sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt     sql.NullTime   `gorm:"column:deleted_at"`
}

func (r salaryGradeRow) mapValue() httpx.H {
	m := httpx.H{
		"id":             r.ID,
		"uuid":           r.UUID,
		"scope_type":     r.ScopeType,
		"scope_id":       ni(r.ScopeID),
		"effective_date": ndate(r.EffectiveDate),
		"end_date":       ndate(r.EndDate),
		"version":        r.Version,
		"name":           r.Name,
		"code":           r.Code,
		"min_salary":     ns(r.MinSalary),
		"max_salary":     ns(r.MaxSalary),
		"description":    ns(r.Description),
		"is_active":      r.IsActive,
		"created_by":     ni(r.CreatedBy),
		"updated_by":     ni(r.UpdatedBy),
		"synced_at":      nts(r.SyncedAt),
		"created_at":     nts(r.CreatedAt),
		"updated_at":     nts(r.UpdatedAt),
		"deleted_at":     nts(r.DeletedAt),
		"employee_count": 0,
	}
	return m
}

func (h *handler) salaryGradesIndex(w http.ResponseWriter, _ *http.Request) {
	var rows []salaryGradeRow
	if err := h.deps.DB.Table("salary_grades").Where("deleted_at IS NULL").Order("id").Find(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat grade gaji.")
		return
	}
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) salaryGradesShow(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Grade gaji tidak ditemukan.")
		return
	}
	var row salaryGradeRow
	if err := h.deps.DB.Table("salary_grades").Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Grade gaji tidak ditemukan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row.mapValue()})
}

func (h *handler) salaryGradesStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v := newValidation()
	name, hasName := strVal(body, "name")
	if !hasName || strings.TrimSpace(name) == "" {
		v.add("name", "Nama grade wajib diisi.")
	}
	min, hasMin := floatVal(body, "min_salary")
	if !hasMin {
		v.add("min_salary", "Gaji minimum wajib diisi.")
	}
	max, hasMax := floatVal(body, "max_salary")
	if !hasMax {
		v.add("max_salary", "Gaji maksimum wajib diisi.")
	}
	if !v.empty() {
		v.respond(w)
		return
	}
	description, _ := strVal(body, "description")
	data := map[string]any{
		"uuid":       newUUID(),
		"name":       name,
		"code":       slugCode(name),
		"min_salary": min,
		"max_salary": max,
		"is_active":  true,
		"created_at": now(),
		"updated_at": now(),
	}
	if description != "" {
		data["description"] = description
	}
	if uid := currentUserID(r); uid != nil {
		data["created_by"] = *uid
	} else {
		data["created_by"] = 1
	}
	if err := h.deps.DB.Table("salary_grades").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan grade gaji.")
		return
	}
	var row salaryGradeRow
	h.deps.DB.Table("salary_grades").Where("uuid = ?", data["uuid"]).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row.mapValue()})
}

func (h *handler) salaryGradesUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Grade gaji tidak ditemukan.")
		return
	}
	var current salaryGradeRow
	if err := h.deps.DB.Table("salary_grades").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Grade gaji tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v := newValidation()
	name, hasName := strVal(body, "name")
	if !hasName || strings.TrimSpace(name) == "" {
		v.add("name", "Nama grade wajib diisi.")
	}
	min, hasMin := floatVal(body, "min_salary")
	if !hasMin {
		v.add("min_salary", "Gaji minimum wajib diisi.")
	}
	max, hasMax := floatVal(body, "max_salary")
	if !hasMax {
		v.add("max_salary", "Gaji maksimum wajib diisi.")
	}
	if !v.empty() {
		v.respond(w)
		return
	}
	updates := map[string]any{
		"name":       name,
		"min_salary": min,
		"max_salary": max,
		"updated_at": now(),
	}
	if val, has := strVal(body, "description"); has {
		updates["description"] = val
	} else if hasKey(body, "description") {
		updates["description"] = nil
	}
	if uid := currentUserID(r); uid != nil {
		updates["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("salary_grades").Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan grade gaji.")
		return
	}
	var row salaryGradeRow
	h.deps.DB.Table("salary_grades").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row.mapValue()})
}

func (h *handler) salaryGradesDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Grade gaji tidak ditemukan.")
		return
	}
	var current salaryGradeRow
	if err := h.deps.DB.Table("salary_grades").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Grade gaji tidak ditemukan.")
		return
	}
	h.deps.DB.Table("salary_grades").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": now(),
		"updated_at": now(),
	})
	httpx.OK(w, "Deleted successfully")
}

func slugCode(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.ToUpper(strings.ReplaceAll(strings.Trim(b.String(), "-"), "-", ""))
}
