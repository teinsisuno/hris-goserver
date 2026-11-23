package settingsdata

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"hris/internal/httpx"
)

type extraEmployeeRow struct {
	ID           int64          `gorm:"column:id"`
	UUID         string         `gorm:"column:uuid"`
	Nama         string         `gorm:"column:nama"`
	Kode         sql.NullString `gorm:"column:kode"`
	Nik          sql.NullString `gorm:"column:nik"`
	NikTku       sql.NullString `gorm:"column:nik_tku"`
	Account      sql.NullString `gorm:"column:account"`
	StatusPtkp   sql.NullString `gorm:"column:status_ptkp"`
	Gender       sql.NullString `gorm:"column:gender"`
	KomponenGaji sql.NullString `gorm:"column:komponen_gaji"`
	CreatedBy    sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy    sql.NullInt64  `gorm:"column:updated_by"`
	CreatedAt    sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt    sql.NullTime   `gorm:"column:updated_at"`
}

func (r extraEmployeeRow) mapValue() httpx.H {
	komponen := decodeJSON(r.KomponenGaji)
	if komponen == nil {
		komponen = map[string]any{}
	}
	return httpx.H{
		"id":            r.ID,
		"uuid":          r.UUID,
		"nama":          r.Nama,
		"kode":          ns(r.Kode),
		"nik":           ns(r.Nik),
		"nik_tku":       ns(r.NikTku),
		"account":       ns(r.Account),
		"status_ptkp":   ns(r.StatusPtkp),
		"gender":        ns(r.Gender),
		"komponen_gaji": komponen,
		"created_by":    ni(r.CreatedBy),
		"updated_by":    ni(r.UpdatedBy),
		"created_at":    nts(r.CreatedAt),
		"updated_at":    nts(r.UpdatedAt),
	}
}

func defaultKomponenGaji() map[string]any {
	return map[string]any{
		"gaji_pokok": 0, "premi": 0, "tj_mk": 0, "tunjangan": 0,
		"ttl_bpjs": 0, "ttl_pph": 0, "total_gaji": 0, "cashbon": 0, "total_terima": 0,
	}
}

func (h *handler) extraEmployeesIndex(w http.ResponseWriter, _ *http.Request) {
	var rows []extraEmployeeRow
	h.deps.DB.Table("extra_employees").Order("nama").Find(&rows)
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) extraEmployeesShow(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Karyawan titipan tidak ditemukan.")
		return
	}
	var row extraEmployeeRow
	if err := h.deps.DB.Table("extra_employees").Where("id = ?", id).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Karyawan titipan tidak ditemukan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row.mapValue()})
}

func (h *handler) extraEmployeesStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := h.validateExtraEmployee(body, nil)
	if !v.empty() {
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
	if err := h.deps.DB.Table("extra_employees").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan karyawan titipan.")
		return
	}
	var row extraEmployeeRow
	h.deps.DB.Table("extra_employees").Where("uuid = ?", data["uuid"]).Take(&row)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Karyawan titipan berhasil ditambahkan",
		"data":    row.mapValue(),
	})
}

func (h *handler) extraEmployeesUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Karyawan titipan tidak ditemukan.")
		return
	}
	var current extraEmployeeRow
	if err := h.deps.DB.Table("extra_employees").Where("id = ?", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Karyawan titipan tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := h.validateExtraEmployee(body, &current)
	if !v.empty() {
		v.respond(w)
		return
	}
	if len(data) > 0 {
		data["updated_at"] = now()
		if uid := currentUserID(r); uid != nil {
			data["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("extra_employees").Where("id = ?", id).Updates(data).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan karyawan titipan.")
			return
		}
	}
	var row extraEmployeeRow
	h.deps.DB.Table("extra_employees").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Karyawan titipan berhasil diupdate",
		"data":    row.mapValue(),
	})
}

func (h *handler) extraEmployeesDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Karyawan titipan tidak ditemukan.")
		return
	}
	var current extraEmployeeRow
	if err := h.deps.DB.Table("extra_employees").Where("id = ?", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Karyawan titipan tidak ditemukan.")
		return
	}
	h.deps.DB.Exec("DELETE FROM extra_employees WHERE id = ?", id)
	httpx.OK(w, "Karyawan titipan berhasil dihapus")
}

func (h *handler) validateExtraEmployee(body map[string]any, current *extraEmployeeRow) (*validation, map[string]any) {
	v := newValidation()
	data := map[string]any{}

	nama, hasNama := strVal(body, "nama")
	if !hasNama || strings.TrimSpace(nama) == "" {
		v.add("nama", "Nama wajib diisi.")
	} else if len(nama) > 200 {
		v.add("nama", "Nama terlalu panjang.")
	}
	data["nama"] = nama

	if hasKey(body, "kode") {
		if kode, has := strVal(body, "kode"); has && kode != "" {
			if len(kode) > 50 {
				v.add("kode", "Kode terlalu panjang.")
			}
			var n int64
			q := "SELECT COUNT(*) FROM extra_employees WHERE kode = ?"
			args := []any{kode}
			if current != nil {
				q += " AND id <> ?"
				args = append(args, current.ID)
			}
			h.deps.DB.Raw(q, args...).Scan(&n)
			if n > 0 {
				v.add("kode", "Kode sudah dipakai.")
			}
			data["kode"] = kode
		} else {
			data["kode"] = nil
		}
	}
	for _, field := range []string{"nik", "nik_tku", "account", "status_ptkp"} {
		if hasKey(body, field) {
			if val, has := strVal(body, field); has {
				data[field] = val
			} else {
				data[field] = nil
			}
		}
	}
	if hasKey(body, "gender") {
		if val, has := strVal(body, "gender"); has && val != "" {
			if val != "L" && val != "P" {
				v.add("gender", "Jenis kelamin harus L atau P.")
			}
			data["gender"] = val
		} else {
			data["gender"] = nil
		}
	}
	if hasKey(body, "komponen_gaji") {
		if val := body["komponen_gaji"]; val == nil {
			data["komponen_gaji"] = nil
		} else if m, ok := val.(map[string]any); ok && len(m) > 0 {
			b, _ := json.Marshal(m)
			data["komponen_gaji"] = string(b)
		} else {
			b, _ := json.Marshal(defaultKomponenGaji())
			data["komponen_gaji"] = string(b)
		}
	} else if current == nil {
		b, _ := json.Marshal(defaultKomponenGaji())
		data["komponen_gaji"] = string(b)
	}
	return v, data
}
