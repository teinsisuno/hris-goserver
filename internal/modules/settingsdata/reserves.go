package settingsdata

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"hris/internal/httpx"
)

type reserveRow struct {
	ID           int64          `gorm:"column:id"`
	UUID         string         `gorm:"column:uuid"`
	PayPeriodeID int64          `gorm:"column:pay_periode_id"`
	EmployeeID   int64          `gorm:"column:employee_id"`
	Komponen     sql.NullString `gorm:"column:komponen"`
	CreatedBy    sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy    sql.NullInt64  `gorm:"column:updated_by"`
	CreatedAt    sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt    sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt    sql.NullTime   `gorm:"column:deleted_at"`
}

func (h *handler) reserveMap(r reserveRow) httpx.H {
	komponen := decodeJSON(r.Komponen)
	if komponen == nil {
		komponen = []any{}
	}

	var employee any
	var name sql.NullString
	var nip sql.NullString
	err := h.deps.DB.Raw("SELECT name, nip FROM employees WHERE id = ?", r.EmployeeID).Row().Scan(&name, &nip)
	if err == nil {
		employee = httpx.H{"id": r.EmployeeID, "name": name.String, "nip": ns(nip)}
	}

	var payPeriod any
	var periodName sql.NullString
	if err := h.deps.DB.Raw("SELECT name FROM pay_periods WHERE id = ?", r.PayPeriodeID).Scan(&periodName).Error; err == nil && periodName.Valid {
		payPeriod = httpx.H{"id": r.PayPeriodeID, "name": periodName.String}
	}

	return httpx.H{
		"id":             r.ID,
		"uuid":           r.UUID,
		"pay_periode_id": r.PayPeriodeID,
		"employee_id":    r.EmployeeID,
		"komponen":       komponen,
		"created_by":     ni(r.CreatedBy),
		"updated_by":     ni(r.UpdatedBy),
		"created_at":     nts(r.CreatedAt),
		"updated_at":     nts(r.UpdatedAt),
		"deleted_at":     nts(r.DeletedAt),
		"employee":       employee,
		"payPeriod":      payPeriod,
	}
}

func (h *handler) reservesIndex(w http.ResponseWriter, r *http.Request) {
	q := h.deps.DB.Table("employee_reserves").Where("deleted_at IS NULL")
	if raw := httpx.Query(r, "pay_periode_id"); raw != "" {
		id, ok := parseID(raw)
		if !ok {
			httpx.Validation(w, map[string][]string{"pay_periode_id": {"Periode tidak valid."}})
			return
		}
		var n int64
		h.deps.DB.Raw("SELECT COUNT(*) FROM pay_periods WHERE id = ?", id).Scan(&n)
		if n == 0 {
			httpx.Validation(w, map[string][]string{"pay_periode_id": {"Periode tidak ditemukan."}})
			return
		}
		q = q.Where("pay_periode_id = ?", id)
	}
	var rows []reserveRow
	q.Order("created_at DESC").Find(&rows)
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, h.reserveMap(row))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) reservesShow(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data insentif tidak ditemukan.")
		return
	}
	var row reserveRow
	if err := h.deps.DB.Table("employee_reserves").Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Data insentif tidak ditemukan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.reserveMap(row)})
}

func (h *handler) reservesStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := validateReserve(body, true)
	if !v.empty() {
		v.respond(w)
		return
	}
	periode, _ := intVal(body, "pay_periode_id")
	employee, _ := intVal(body, "employee_id")

	var n int64
	h.deps.DB.Raw("SELECT COUNT(*) FROM pay_periods WHERE id = ?", periode).Scan(&n)
	if n == 0 {
		httpx.Validation(w, map[string][]string{"pay_periode_id": {"Periode tidak ditemukan."}})
		return
	}
	h.deps.DB.Raw("SELECT COUNT(*) FROM employees WHERE id = ? AND deleted_at IS NULL", employee).Scan(&n)
	if n == 0 {
		httpx.Validation(w, map[string][]string{"employee_id": {"Karyawan tidak ditemukan."}})
		return
	}
	h.deps.DB.Raw("SELECT COUNT(*) FROM employee_reserves WHERE pay_periode_id = ? AND employee_id = ? AND deleted_at IS NULL", periode, employee).Scan(&n)
	if n > 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Karyawan ini sudah memiliki data insentif di periode yang dipilih. Silakan edit data yang ada.")
		return
	}

	data["uuid"] = newUUID()
	data["created_at"] = now()
	data["updated_at"] = now()
	if uid := currentUserID(r); uid != nil {
		data["created_by"] = *uid
		data["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("employee_reserves").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan data insentif.")
		return
	}
	var row reserveRow
	h.deps.DB.Table("employee_reserves").Where("uuid = ?", data["uuid"]).Take(&row)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Data insentif berhasil ditambahkan",
		"data":    h.reserveMap(row),
	})
}

func (h *handler) reservesUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data insentif tidak ditemukan.")
		return
	}
	var current reserveRow
	if err := h.deps.DB.Table("employee_reserves").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Data insentif tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := validateReserve(body, false)
	if !v.empty() {
		v.respond(w)
		return
	}
	if len(data) > 0 {
		data["updated_at"] = now()
		if uid := currentUserID(r); uid != nil {
			data["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("employee_reserves").Where("id = ?", id).Updates(data).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan data insentif.")
			return
		}
	}
	var row reserveRow
	h.deps.DB.Table("employee_reserves").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Data insentif berhasil diupdate",
		"data":    h.reserveMap(row),
	})
}

func (h *handler) reservesDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data insentif tidak ditemukan.")
		return
	}
	var current reserveRow
	if err := h.deps.DB.Table("employee_reserves").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Data insentif tidak ditemukan.")
		return
	}
	h.deps.DB.Table("employee_reserves").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": now(),
		"updated_at": now(),
	})
	httpx.OK(w, "Data insentif berhasil dihapus")
}

func validateReserve(body map[string]any, create bool) (*validation, map[string]any) {
	v := newValidation()
	data := map[string]any{}

	if create {
		if _, has := intVal(body, "pay_periode_id"); !has {
			v.add("pay_periode_id", "Periode wajib diisi.")
		} else {
			val, _ := intVal(body, "pay_periode_id")
			data["pay_periode_id"] = val
		}
		if _, has := intVal(body, "employee_id"); !has {
			v.add("employee_id", "Karyawan wajib diisi.")
		} else {
			val, _ := intVal(body, "employee_id")
			data["employee_id"] = val
		}
	} else {
		if val, has := intVal(body, "pay_periode_id"); has {
			data["pay_periode_id"] = val
		}
		if val, has := intVal(body, "employee_id"); has {
			data["employee_id"] = val
		}
	}

	if create || hasKey(body, "komponen") {
		arr, ok := body["komponen"].([]any)
		if !ok || len(arr) == 0 {
			v.add("komponen", "Rincian insentif wajib diisi.")
		} else {
			for i, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					v.add("komponen."+itoa(i), "Rincian insentif tidak valid.")
					continue
				}
				nama, _ := strVal(m, "nama")
				if nama == "" {
					v.add("komponen."+itoa(i)+".nama", "Nama komponen wajib diisi.")
				}
				if _, has := floatVal(m, "nilai"); !has {
					v.add("komponen."+itoa(i)+".nilai", "Nilai komponen wajib diisi.")
				} else if nilai, _ := floatVal(m, "nilai"); nilai < 0 {
					v.add("komponen."+itoa(i)+".nilai", "Nilai komponen tidak boleh negatif.")
				}
			}
			b, _ := json.Marshal(arr)
			data["komponen"] = string(b)
		}
	}
	return v, data
}
