package org

import (
	"database/sql"
	"net/http"
	"strings"

	"hris/internal/httpx"
)

type positionRow struct {
	ID                  int64          `gorm:"column:id"`
	UUID                string         `gorm:"column:uuid"`
	DepartmentID        int64          `gorm:"column:department_id"`
	Code                string         `gorm:"column:code"`
	Name                string         `gorm:"column:name"`
	Description         sql.NullString `gorm:"column:description"`
	JobGrade            sql.NullString `gorm:"column:job_grade"`
	SalaryGradeID       sql.NullInt64  `gorm:"column:salary_grade_id"`
	ReportsToPositionID sql.NullInt64  `gorm:"column:reports_to_position_id"`
	IsManagerial        bool           `gorm:"column:is_managerial"`
	IsActive            bool           `gorm:"column:is_active"`
	MaxIncumbents       int            `gorm:"column:max_incumbents"`
	Requirements        sql.NullString `gorm:"column:requirements"`
	CreatedBy           sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy           sql.NullInt64  `gorm:"column:updated_by"`
	CreatedAt           sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt           sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt           sql.NullTime   `gorm:"column:deleted_at"`
}

func (h *handler) positionMap(row positionRow) httpx.H {
	var deptName, reportsName any
	if row.DepartmentID != 0 {
		var name sql.NullString
		h.deps.DB.Raw("SELECT name FROM departments WHERE id = ?", row.DepartmentID).Scan(&name)
		deptName = ns(name)
	}
	if row.ReportsToPositionID.Valid {
		var name sql.NullString
		h.deps.DB.Raw("SELECT name FROM positions WHERE id = ?", row.ReportsToPositionID.Int64).Scan(&name)
		reportsName = ns(name)
	}
	return httpx.H{
		"id":                     row.ID,
		"uuid":                   row.UUID,
		"department_id":          row.DepartmentID,
		"department_name":        deptName,
		"code":                   row.Code,
		"name":                   row.Name,
		"description":            ns(row.Description),
		"job_grade":              ns(row.JobGrade),
		"salary_grade_id":        ni(row.SalaryGradeID),
		"reports_to_position_id": ni(row.ReportsToPositionID),
		"reports_to_name":        reportsName,
		"is_managerial":          row.IsManagerial,
		"is_active":              row.IsActive,
		"max_incumbents":         row.MaxIncumbents,
		"requirements":           ns(row.Requirements),
		"created_at":             nts(row.CreatedAt),
		"updated_at":             nts(row.UpdatedAt),
	}
}

func (h *handler) positionsIndex(w http.ResponseWriter, r *http.Request) {
	q := h.deps.DB.Table("positions").Where("positions.deleted_at IS NULL")
	if search := httpx.Query(r, "search"); search != "" {
		like := "%" + search + "%"
		q = q.Where("(positions.name LIKE ? OR positions.code LIKE ?)", like, like)
	}
	if raw := httpx.Query(r, "department_id"); raw != "" {
		if dept, ok := parseID(raw); ok {
			q = q.Where("positions.department_id = ?", dept)
		}
	}
	var total int64
	q.Count(&total)

	page, perPage := httpx.PageParams(r, 15)
	var rows []positionRow
	if err := q.Order("positions.id").Offset((page - 1) * perPage).Limit(perPage).Find(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat jabatan.")
		return
	}
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, h.positionMap(row))
	}
	httpx.JSON(w, http.StatusOK, resourceCollection(r, data, total, page, perPage))
}

func (h *handler) positionsOptions(w http.ResponseWriter, r *http.Request) {
	q := h.deps.DB.Table("positions").Where("deleted_at IS NULL AND is_active = ?", true)
	if raw := httpx.Query(r, "department_id"); raw != "" {
		if dept, ok := parseID(raw); ok {
			q = q.Where("department_id = ?", dept)
		}
	}
	var rows []positionRow
	q.Order("name").Find(&rows)
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, httpx.H{
			"id":            row.ID,
			"name":          row.Name,
			"code":          row.Code,
			"department_id": row.DepartmentID,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) positionsStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data, ok := h.validatePosition(body, nil)
	if !ok {
		v.respond(w)
		return
	}
	data["uuid"] = newUUID()
	data["created_at"] = now()
	data["updated_at"] = now()
	if uid := currentUserID(r); uid != nil {
		data["created_by"] = *uid
		data["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("positions").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan jabatan.")
		return
	}
	var row positionRow
	h.deps.DB.Table("positions").Where("uuid = ?", data["uuid"]).Take(&row)
	httpx.JSON(w, http.StatusCreated, httpx.H{"data": h.positionMap(row)})
}

func (h *handler) positionsUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Jabatan tidak ditemukan.")
		return
	}
	var current positionRow
	if err := h.deps.DB.Table("positions").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Jabatan tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data, ok := h.validatePosition(body, &current)
	if !ok {
		v.respond(w)
		return
	}
	if len(data) > 0 {
		data["updated_at"] = now()
		if uid := currentUserID(r); uid != nil {
			data["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("positions").Where("id = ?", id).Updates(data).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan jabatan.")
			return
		}
	}
	var row positionRow
	h.deps.DB.Table("positions").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.positionMap(row)})
}

func (h *handler) positionsDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Jabatan tidak ditemukan.")
		return
	}
	var current positionRow
	if err := h.deps.DB.Table("positions").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Jabatan tidak ditemukan.")
		return
	}
	var incumbents, reports int64
	h.deps.DB.Raw(`SELECT COUNT(*) FROM employee_work_histories
		WHERE position_id = ? AND deleted_at IS NULL AND end_date IS NULL`, id).Scan(&incumbents)
	h.deps.DB.Raw(`SELECT COUNT(*) FROM positions
		WHERE reports_to_position_id = ? AND deleted_at IS NULL`, id).Scan(&reports)
	fields := map[string][]string{}
	if incumbents > 0 {
		fields["position"] = append(fields["position"], "Jabatan masih ditempati karyawan aktif. Pindahkan karyawan terlebih dulu.")
	}
	if reports > 0 {
		fields["position"] = append(fields["position"], "Jabatan masih menjadi atasan jabatan lain. Ubah relasi atasan terlebih dulu.")
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}

	h.deps.DB.Table("positions").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": now(),
		"updated_at": now(),
	})
	httpx.OK(w, "Position deleted successfully")
}

func (h *handler) positionParentMap() map[int64]int64 {
	rows := []struct {
		ID       int64         `gorm:"column:id"`
		ParentID sql.NullInt64 `gorm:"column:reports_to_position_id"`
	}{}
	h.deps.DB.Raw("SELECT id, reports_to_position_id FROM positions WHERE deleted_at IS NULL").Scan(&rows)
	out := make(map[int64]int64, len(rows))
	for _, row := range rows {
		if row.ParentID.Valid {
			out[row.ID] = row.ParentID.Int64
		}
	}
	return out
}

func (h *handler) validatePosition(body map[string]any, current *positionRow) (*validation, map[string]any, bool) {
	v := newValidation()
	data := map[string]any{}

	if hasKey(body, "department_id") {
		dept, has := intVal(body, "department_id")
		if !has {
			v.add("department_id", "Bagian wajib diisi.")
		} else {
			var n int64
			h.deps.DB.Raw("SELECT COUNT(*) FROM departments WHERE id = ? AND deleted_at IS NULL", dept).Scan(&n)
			if n == 0 {
				v.add("department_id", "Bagian tidak ditemukan.")
			}
			data["department_id"] = dept
		}
	} else if current == nil {
		v.add("department_id", "Bagian wajib diisi.")
	}

	if code, has := strVal(body, "code"); has {
		code = strings.TrimSpace(code)
		if code == "" {
			v.add("code", "Kode jabatan wajib diisi.")
		} else if len(code) > 50 {
			v.add("code", "Kode jabatan terlalu panjang.")
		} else {
			var n int64
			q := "SELECT COUNT(*) FROM positions WHERE code = ? AND deleted_at IS NULL"
			args := []any{code}
			if current != nil {
				q += " AND id <> ?"
				args = append(args, current.ID)
			}
			h.deps.DB.Raw(q, args...).Scan(&n)
			if n > 0 {
				v.add("code", "Kode jabatan sudah dipakai.")
			}
		}
		data["code"] = code
	} else if current == nil || hasKey(body, "code") {
		v.add("code", "Kode jabatan wajib diisi.")
	}

	if name, has := strVal(body, "name"); has {
		if strings.TrimSpace(name) == "" {
			v.add("name", "Nama jabatan wajib diisi.")
		} else if len(name) > 200 {
			v.add("name", "Nama jabatan terlalu panjang.")
		}
		data["name"] = name
	} else if current == nil || hasKey(body, "name") {
		v.add("name", "Nama jabatan wajib diisi.")
	}

	if hasKey(body, "description") {
		if val, has := strVal(body, "description"); has {
			data["description"] = val
		} else {
			data["description"] = nil
		}
	}
	if hasKey(body, "job_grade") {
		if val, has := strVal(body, "job_grade"); has {
			if len(val) > 20 {
				v.add("job_grade", "Job grade terlalu panjang.")
			}
			data["job_grade"] = val
		} else {
			data["job_grade"] = nil
		}
	}
	if hasKey(body, "reports_to_position_id") {
		if val, has := intVal(body, "reports_to_position_id"); has {
			if current != nil && val == current.ID {
				v.add("reports_to_position_id", "Jabatan tidak boleh melapor ke dirinya sendiri.")
			} else {
				var n int64
				h.deps.DB.Raw("SELECT COUNT(*) FROM positions WHERE id = ? AND deleted_at IS NULL", val).Scan(&n)
				if n == 0 {
					v.add("reports_to_position_id", "Jabatan atasan tidak ditemukan.")
				} else if current != nil && cycleInParentChain(current.ID, val, h.positionParentMap()) {
					v.add("reports_to_position_id", "Jabatan atasan tidak boleh turunan dari jabatan ini.")
				}
			}
			data["reports_to_position_id"] = val
		} else {
			data["reports_to_position_id"] = nil
		}
	}
	if hasKey(body, "salary_grade_id") {
		if val, has := intVal(body, "salary_grade_id"); has {
			data["salary_grade_id"] = val
		} else {
			data["salary_grade_id"] = nil
		}
	}
	if val, has := boolVal(body, "is_managerial"); has {
		data["is_managerial"] = val
	}
	if val, has := boolVal(body, "is_active"); has {
		data["is_active"] = val
	}
	if hasKey(body, "max_incumbents") {
		if val, has := intVal(body, "max_incumbents"); has {
			if val < 1 {
				v.add("max_incumbents", "Jumlah maksimal pemegang jabatan minimal 1.")
			}
			data["max_incumbents"] = val
		}
	}
	if hasKey(body, "requirements") {
		if val, has := strVal(body, "requirements"); has {
			data["requirements"] = val
		} else {
			data["requirements"] = nil
		}
	}
	return v, data, v.empty()
}
