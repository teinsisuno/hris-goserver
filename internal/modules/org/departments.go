package org

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"hris/internal/httpx"
)

type departmentRow struct {
	ID          int64          `gorm:"column:id"`
	UUID        string         `gorm:"column:uuid"`
	ParentID    sql.NullInt64  `gorm:"column:parent_id"`
	Code        string         `gorm:"column:code"`
	Name        string         `gorm:"column:name"`
	Description sql.NullString `gorm:"column:description"`
	ManagerID   sql.NullInt64  `gorm:"column:manager_id"`
	CostCenter  sql.NullString `gorm:"column:cost_center"`
	CreatedBy   sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy   sql.NullInt64  `gorm:"column:updated_by"`
	IsActive    bool           `gorm:"column:is_active"`
	Level       int            `gorm:"column:level"`
	Path        sql.NullString `gorm:"column:path"`
	CreatedAt   sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt   sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt   sql.NullTime   `gorm:"column:deleted_at"`
}

func (h *handler) departmentMap(row departmentRow) httpx.H {
	var parentName, managerName any
	if row.ParentID.Valid {
		var name sql.NullString
		h.deps.DB.Raw("SELECT name FROM departments WHERE id = ?", row.ParentID.Int64).Scan(&name)
		parentName = ns(name)
	}
	if row.ManagerID.Valid {
		var name sql.NullString
		h.deps.DB.Raw("SELECT name FROM users WHERE id = ?", row.ManagerID.Int64).Scan(&name)
		managerName = ns(name)
	}
	return httpx.H{
		"id":           row.ID,
		"uuid":         row.UUID,
		"parent_id":    ni(row.ParentID),
		"parent_name":  parentName,
		"code":         row.Code,
		"name":         row.Name,
		"description":  ns(row.Description),
		"manager_id":   ni(row.ManagerID),
		"manager_name": managerName,
		"cost_center":  ns(row.CostCenter),
		"is_active":    row.IsActive,
		"level":        row.Level,
		"path":         ns(row.Path),
		"created_at":   nts(row.CreatedAt),
		"updated_at":   nts(row.UpdatedAt),
	}
}

func (h *handler) departmentsIndex(w http.ResponseWriter, r *http.Request) {
	q := h.deps.DB.Table("departments").Where("departments.deleted_at IS NULL")
	if search := httpx.Query(r, "search"); search != "" {
		like := "%" + search + "%"
		q = q.Where("(departments.name LIKE ? OR departments.code LIKE ?)", like, like)
	}
	if raw, present := r.URL.Query()["is_active"]; present {
		active := len(raw) > 0 && (raw[0] == "1" || strings.EqualFold(raw[0], "true") || raw[0] == "on")
		q = q.Where("departments.is_active = ?", active)
	}

	var total int64
	q.Count(&total)

	page, perPage := httpx.PageParams(r, 15)
	var rows []departmentRow
	if err := q.Order("departments.id").Offset((page - 1) * perPage).Limit(perPage).Find(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat bagian.")
		return
	}
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, h.departmentMap(row))
	}
	httpx.JSON(w, http.StatusOK, resourceCollection(r, data, total, page, perPage))
}

func (h *handler) departmentsOptions(w http.ResponseWriter, _ *http.Request) {
	var rows []departmentRow
	h.deps.DB.Table("departments").
		Where("deleted_at IS NULL AND is_active = ?", true).
		Order("name").Find(&rows)
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, httpx.H{"id": row.ID, "name": row.Name, "code": row.Code})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) departmentsStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data, ok := h.validateDepartment(body, nil)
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
	if err := h.deps.DB.Table("departments").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan bagian.")
		return
	}
	var id int64
	h.deps.DB.Raw("SELECT id FROM departments WHERE uuid = ?", data["uuid"]).Scan(&id)
	h.refreshDepartmentPath(id, data, body)
	var row departmentRow
	h.deps.DB.Table("departments").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusCreated, httpx.H{"data": h.departmentMap(row)})
}

func (h *handler) departmentsShow(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Bagian tidak ditemukan.")
		return
	}
	var row departmentRow
	if err := h.deps.DB.Table("departments").Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Bagian tidak ditemukan.")
		return
	}
	m := h.departmentMap(row)
	var childRows []departmentRow
	h.deps.DB.Table("departments").Where("parent_id = ? AND deleted_at IS NULL", id).Order("name").Find(&childRows)
	children := make([]any, 0, len(childRows))
	for _, child := range childRows {
		children = append(children, h.departmentMap(child))
	}
	m["children"] = children
	httpx.JSON(w, http.StatusOK, httpx.H{"data": m})
}

func (h *handler) departmentsUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Bagian tidak ditemukan.")
		return
	}
	var current departmentRow
	if err := h.deps.DB.Table("departments").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Bagian tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data, ok := h.validateDepartment(body, &current)
	if !ok {
		v.respond(w)
		return
	}
	if len(data) > 0 {
		data["updated_at"] = now()
		if uid := currentUserID(r); uid != nil {
			data["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("departments").Where("id = ?", id).Updates(data).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan bagian.")
			return
		}
	}
	if hasKey(body, "parent_id") {
		h.refreshDepartmentPath(id, data, body)
	}
	var row departmentRow
	h.deps.DB.Table("departments").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.departmentMap(row)})
}

func (h *handler) departmentsDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Bagian tidak ditemukan.")
		return
	}
	var current departmentRow
	if err := h.deps.DB.Table("departments").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Bagian tidak ditemukan.")
		return
	}
	h.deps.DB.Table("departments").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": now(),
		"updated_at": now(),
	})
	httpx.OK(w, "Department deleted successfully")
}

func (h *handler) validateDepartment(body map[string]any, current *departmentRow) (*validation, map[string]any, bool) {
	v := newValidation()
	data := map[string]any{}

	if code, has := strVal(body, "code"); has {
		code = strings.TrimSpace(code)
		if code == "" {
			v.add("code", "Kode bagian wajib diisi.")
		} else if len(code) > 50 {
			v.add("code", "Kode bagian terlalu panjang.")
		} else {
			var n int64
			q := "SELECT COUNT(*) FROM departments WHERE code = ? AND deleted_at IS NULL"
			args := []any{code}
			if current != nil {
				q += " AND id <> ?"
				args = append(args, current.ID)
			}
			h.deps.DB.Raw(q, args...).Scan(&n)
			if n > 0 {
				v.add("code", "Kode bagian sudah dipakai.")
			}
		}
		data["code"] = code
	} else if current == nil {
		v.add("code", "Kode bagian wajib diisi.")
	} else if hasKey(body, "code") {
		v.add("code", "Kode bagian wajib diisi.")
	}

	if name, has := strVal(body, "name"); has {
		if strings.TrimSpace(name) == "" {
			v.add("name", "Nama bagian wajib diisi.")
		} else if len(name) > 200 {
			v.add("name", "Nama bagian terlalu panjang.")
		}
		data["name"] = name
	} else if current == nil || hasKey(body, "name") {
		v.add("name", "Nama bagian wajib diisi.")
	}

	if val, has := strVal(body, "description"); has {
		data["description"] = val
	}
	if hasKey(body, "description") {
		if _, isStr := strVal(body, "description"); !isStr {
			data["description"] = nil
		}
	}
	if val, has := strVal(body, "cost_center"); has {
		if len(val) > 50 {
			v.add("cost_center", "Cost center terlalu panjang.")
		}
		data["cost_center"] = val
	}
	if hasKey(body, "cost_center") {
		if _, isStr := strVal(body, "cost_center"); !isStr {
			data["cost_center"] = nil
		}
	}

	if hasKey(body, "parent_id") {
		if val, has := intVal(body, "parent_id"); has {
			if current != nil && val == current.ID {
				v.add("parent_id", "Bagian tidak boleh menjadi induk dirinya sendiri.")
			} else {
				var n int64
				h.deps.DB.Raw("SELECT COUNT(*) FROM departments WHERE id = ? AND deleted_at IS NULL", val).Scan(&n)
				if n == 0 {
					v.add("parent_id", "Bagian induk tidak ditemukan.")
				}
			}
			data["parent_id"] = val
		} else {
			data["parent_id"] = nil
		}
	}
	if hasKey(body, "manager_id") {
		if val, has := intVal(body, "manager_id"); has {
			var n int64
			h.deps.DB.Raw("SELECT COUNT(*) FROM users WHERE id = ? AND deleted_at IS NULL", val).Scan(&n)
			if n == 0 {
				v.add("manager_id", "Manajer tidak ditemukan.")
			}
			data["manager_id"] = val
		} else {
			data["manager_id"] = nil
		}
	}
	if val, has := boolVal(body, "is_active"); has {
		data["is_active"] = val
	}

	return v, data, v.empty()
}

func (h *handler) refreshDepartmentPath(id int64, data map[string]any, body map[string]any) {
	var parentID sql.NullInt64
	if hasKey(body, "parent_id") {
		if raw, ok := intVal(body, "parent_id"); ok {
			parentID = sql.NullInt64{Int64: raw, Valid: true}
		}
	} else {
		var cur sql.NullInt64
		h.deps.DB.Raw("SELECT parent_id FROM departments WHERE id = ?", id).Scan(&cur)
		parentID = cur
	}

	path := "/" + strconv.FormatInt(id, 10)
	level := 1
	if parentID.Valid {
		var parentPath sql.NullString
		var parentLevel sql.NullInt64
		h.deps.DB.Raw("SELECT path, level FROM departments WHERE id = ?", parentID.Int64).Scan(&parentPath)
		h.deps.DB.Raw("SELECT level FROM departments WHERE id = ?", parentID.Int64).Scan(&parentLevel)
		base := strings.TrimSuffix(parentPath.String, "/")
		path = base + "/" + strconv.FormatInt(id, 10)
		level = int(parentLevel.Int64) + 1
		if level < 2 {
			level = 2
		}
	}
	_ = data
	h.deps.DB.Table("departments").Where("id = ?", id).Updates(map[string]any{"path": path, "level": level})
}
