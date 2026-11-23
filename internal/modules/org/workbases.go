package org

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type workBaseRow struct {
	ID        int64          `gorm:"column:id"`
	UUID      string         `gorm:"column:uuid"`
	BranchID  sql.NullInt64  `gorm:"column:branch_id"`
	Code      string         `gorm:"column:code"`
	Name      string         `gorm:"column:name"`
	Type      string         `gorm:"column:type"`
	Address   sql.NullString `gorm:"column:address"`
	Timezone  sql.NullString `gorm:"column:timezone"`
	IsPrimary bool           `gorm:"column:is_primary"`
	IsActive  bool           `gorm:"column:is_active"`
	SortOrder int            `gorm:"column:sort_order"`
	CreatedBy sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy sql.NullInt64  `gorm:"column:updated_by"`
	CreatedAt sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt sql.NullTime   `gorm:"column:deleted_at"`
}

type workBasePointRow struct {
	ID           int64          `gorm:"column:id"`
	UUID         string         `gorm:"column:uuid"`
	WorkBaseID   int64          `gorm:"column:work_base_id"`
	Name         string         `gorm:"column:name"`
	Latitude     sql.NullString `gorm:"column:latitude"`
	Longitude    sql.NullString `gorm:"column:longitude"`
	RadiusMeters sql.NullInt64  `gorm:"column:radius_meters"`
	IsPrimary    bool           `gorm:"column:is_primary"`
	IsActive     bool           `gorm:"column:is_active"`
	CreatedBy    sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy    sql.NullInt64  `gorm:"column:updated_by"`
	CreatedAt    sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt    sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt    sql.NullTime   `gorm:"column:deleted_at"`
}

func (r workBaseRow) mapValue() httpx.H {
	return httpx.H{
		"id":         r.ID,
		"uuid":       r.UUID,
		"branch_id":  ni(r.BranchID),
		"code":       r.Code,
		"name":       r.Name,
		"type":       r.Type,
		"address":    ns(r.Address),
		"timezone":   ns(r.Timezone),
		"is_primary": r.IsPrimary,
		"is_active":  r.IsActive,
		"sort_order": r.SortOrder,
		"created_by": ni(r.CreatedBy),
		"updated_by": ni(r.UpdatedBy),
		"created_at": nts(r.CreatedAt),
		"updated_at": nts(r.UpdatedAt),
		"deleted_at": nts(r.DeletedAt),
	}
}

func (r workBasePointRow) mapValue() httpx.H {
	var lat, lng any
	if r.Latitude.Valid {
		f, _ := strconv.ParseFloat(r.Latitude.String, 64)
		lat = f
	}
	if r.Longitude.Valid {
		f, _ := strconv.ParseFloat(r.Longitude.String, 64)
		lng = f
	}
	return httpx.H{
		"id":            r.ID,
		"uuid":          r.UUID,
		"work_base_id":  r.WorkBaseID,
		"name":          r.Name,
		"latitude":      lat,
		"longitude":     lng,
		"radius_meters": ni(r.RadiusMeters),
		"is_primary":    r.IsPrimary,
		"is_active":     r.IsActive,
		"created_by":    ni(r.CreatedBy),
		"updated_by":    ni(r.UpdatedBy),
		"created_at":    nts(r.CreatedAt),
		"updated_at":    nts(r.UpdatedAt),
		"deleted_at":    nts(r.DeletedAt),
	}
}

func (h *handler) workBasesIndex(w http.ResponseWriter, r *http.Request) {
	q := h.deps.DB.Table("work_bases").Where("work_bases.deleted_at IS NULL")
	if httpx.BoolParam(r, "active_only") {
		q = q.Where("work_bases.is_active = ?", true)
	}
	if search := httpx.Query(r, "search"); search != "" {
		like := "%" + search + "%"
		q = q.Where("(work_bases.name LIKE ? OR work_bases.code LIKE ?)", like, like)
	}

	var rows []workBaseRow
	if err := q.Order("work_bases.id").Find(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat work base.")
		return
	}

	points := map[int64][]httpx.H{}
	if len(rows) > 0 {
		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		var prs []workBasePointRow
		h.deps.DB.Table("work_base_points").
			Where("work_base_id IN ? AND deleted_at IS NULL", ids).
			Order("id").Find(&prs)
		for _, p := range prs {
			points[p.WorkBaseID] = append(points[p.WorkBaseID], p.mapValue())
		}
	}

	data := make([]any, 0, len(rows))
	for _, row := range rows {
		m := row.mapValue()
		list := points[row.ID]
		if list == nil {
			list = []httpx.H{}
		}
		m["points"] = list
		data = append(data, m)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) workBasesOptions(w http.ResponseWriter, r *http.Request) {
	var rows []workBaseRow
	h.deps.DB.Table("work_bases").
		Where("deleted_at IS NULL AND is_active = ?", true).
		Order("id").Find(&rows)
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, httpx.H{
			"id":        row.ID,
			"uuid":      row.UUID,
			"code":      row.Code,
			"name":      row.Name,
			"type":      row.Type,
			"is_active": row.IsActive,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) workBasesStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v := newValidation()

	name, hasName := strVal(body, "name")
	if !hasName || strings.TrimSpace(name) == "" {
		v.add("name", "Nama work base wajib diisi.")
	} else if len(name) > 255 {
		v.add("name", "Nama work base terlalu panjang.")
	}
	var typ any
	if val, ok := strVal(body, "type"); ok {
		if len(val) > 20 {
			v.add("type", "Jenis work base terlalu panjang.")
		}
		typ = val
	}
	var address any
	if val, ok := strVal(body, "address"); ok {
		address = val
	}
	var timezone any
	if val, ok := strVal(body, "timezone"); ok {
		if len(val) > 50 {
			v.add("timezone", "Zona waktu terlalu panjang.")
		}
		timezone = val
	}
	isActive := true
	if val, ok := boolVal(body, "is_active"); ok {
		isActive = val
	}
	if !v.empty() {
		v.respond(w)
		return
	}

	// Kode selalu dibuat server (BASE-NN), termasuk nomor yang pernah dihapus.
	var lastCode sql.NullString
	h.deps.DB.Raw("SELECT code FROM work_bases WHERE code LIKE 'BASE-%' ORDER BY id DESC LIMIT 1").Scan(&lastCode)
	next := 1
	if lastCode.Valid {
		if n, err := strconv.Atoi(strings.TrimPrefix(lastCode.String, "BASE-")); err == nil {
			next = n + 1
		}
	}
	code := "BASE-" + leftPad(next, 2)

	var primaryCount int64
	h.deps.DB.Raw("SELECT COUNT(*) FROM work_bases WHERE is_primary = 1 AND deleted_at IS NULL").Scan(&primaryCount)
	isPrimary := primaryCount == 0

	userID := currentUserID(r)
	c := now()
	row := map[string]any{
		"uuid":       newUUID(),
		"code":       code,
		"name":       name,
		"is_primary": isPrimary,
		"is_active":  isActive,
		"created_at": c,
		"updated_at": c,
	}
	if typ != nil {
		row["type"] = typ
	}
	if address != nil {
		row["address"] = address
	}
	if timezone != nil {
		row["timezone"] = timezone
	}
	if userID != nil {
		row["created_by"] = *userID
		row["updated_by"] = *userID
	}
	if err := h.deps.DB.Table("work_bases").Create(row).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan work base.")
		return
	}

	var out workBaseRow
	h.deps.DB.Table("work_bases").Where("uuid = ?", row["uuid"]).Take(&out)
	m := out.mapValue()
	m["points"] = []httpx.H{}
	httpx.JSON(w, http.StatusCreated, httpx.H{"data": m})
}

func (h *handler) workBasesUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Work base tidak ditemukan.")
		return
	}
	var current workBaseRow
	if err := h.deps.DB.Table("work_bases").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Work base tidak ditemukan.")
		return
	}

	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v := newValidation()

	if val, has := strVal(body, "name"); has {
		if strings.TrimSpace(val) == "" {
			v.add("name", "Nama work base wajib diisi.")
		} else if len(val) > 255 {
			v.add("name", "Nama work base terlalu panjang.")
		}
	} else if hasKey(body, "name") {
		v.add("name", "Nama work base wajib diisi.")
	}
	if _, has := strVal(body, "type"); has {
		if len(mustStr(body, "type")) > 20 {
			v.add("type", "Jenis work base terlalu panjang.")
		}
	}
	if _, has := strVal(body, "timezone"); has {
		if len(mustStr(body, "timezone")) > 50 {
			v.add("timezone", "Zona waktu terlalu panjang.")
		}
	}
	if !v.empty() {
		v.respond(w)
		return
	}

	updates := map[string]any{}

	// Kode dikunci setelah dibuat.
	if code, has := strVal(body, "code"); has && code != current.Code {
		v.add("code", "Kode work base tidak bisa diubah setelah dibuat.")
	}

	if desired, has := boolVal(body, "is_primary"); has && desired != current.IsPrimary {
		v.add("is_primary", "Status utama terkunci di work base utama (BASE-01).")
	}

	allowed := map[string]bool{"name": true, "is_active": true, "updated_by": true}
	if current.IsPrimary {
		allowed = map[string]bool{"name": true, "updated_by": true}
	}
	known := map[string]bool{
		"name": true, "type": true, "address": true, "timezone": true,
		"is_active": true, "code": true, "is_primary": true,
	}
	codeUnchanged := false
	if code, has := strVal(body, "code"); has && code == current.Code {
		codeUnchanged = true
	}
	primaryUnchanged := false
	if desired, has := boolVal(body, "is_primary"); has && desired == current.IsPrimary {
		primaryUnchanged = true
	}
	for key := range body {
		if !known[key] {
			continue
		}
		if key == "code" && codeUnchanged {
			continue
		}
		if key == "is_primary" && primaryUnchanged {
			continue
		}
		if !allowed[key] {
			if current.IsPrimary {
				v.add(key, "Work base utama (BASE-01) hanya boleh diganti namanya.")
			} else {
				v.add(key, "Hanya nama dan status aktif yang boleh diubah. Jenis, alamat, dan zona waktu ditetapkan saat dibuat.")
			}
			break
		}
	}

	deactivating := false
	if val, has := boolVal(body, "is_active"); has {
		deactivating = !val && current.IsActive
	}

	if !v.empty() {
		v.respond(w)
		return
	}

	if deactivating {
		var occupied int64
		h.deps.DB.Raw(`SELECT COUNT(*) FROM employee_work_histories
			WHERE work_base_id = ? AND end_date IS NULL AND deleted_at IS NULL`, id).Scan(&occupied)
		if occupied > 0 {
			httpx.Validation(w, map[string][]string{
				"is_active": {"Work base masih ditempati " + strconv.FormatInt(occupied, 10) +
					" karyawan. Pindahkan mereka ke work base lain dulu, baru nonaktifkan."},
			})
			return
		}
	}

	if name, has := strVal(body, "name"); has {
		updates["name"] = name
	}
	if val, has := boolVal(body, "is_active"); has && !current.IsPrimary {
		updates["is_active"] = val
	}
	if len(updates) > 0 {
		updates["updated_at"] = now()
		if uid := currentUserID(r); uid != nil {
			updates["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("work_bases").Where("id = ?", id).Updates(updates).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan work base.")
			return
		}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.loadWorkBase(id)})
}

func (h *handler) workBasesDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Work base tidak ditemukan.")
		return
	}
	var count int64
	h.deps.DB.Raw("SELECT COUNT(*) FROM work_bases WHERE id = ? AND deleted_at IS NULL", id).Scan(&count)
	if count == 0 {
		httpx.Err(w, http.StatusNotFound, "Work base tidak ditemukan.")
		return
	}
	msg := "Work base tidak bisa dihapus. Nonaktifkan saja bila tidak dipakai lagi."
	httpx.Validation(w, map[string][]string{"work_base": {msg}})
}

func (h *handler) workBasePointsIndex(w http.ResponseWriter, r *http.Request) {
	baseID, ok := idParam(r, "id")
	if !ok || !h.workBaseExists(baseID) {
		httpx.Err(w, http.StatusNotFound, "Work base tidak ditemukan.")
		return
	}
	var rows []workBasePointRow
	h.deps.DB.Table("work_base_points").
		Where("work_base_id = ? AND deleted_at IS NULL", baseID).
		Order("is_primary DESC").Order("id").Find(&rows)
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) workBasePointsStore(w http.ResponseWriter, r *http.Request) {
	baseID, ok := idParam(r, "id")
	if !ok || !h.workBaseExists(baseID) {
		httpx.Err(w, http.StatusNotFound, "Work base tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := validatePoint(body, false)
	if !v.empty() {
		v.respond(w)
		return
	}

	var count int64
	h.deps.DB.Raw("SELECT COUNT(*) FROM work_base_points WHERE work_base_id = ? AND deleted_at IS NULL", baseID).Scan(&count)
	makePrimary := count == 0
	if val, has := boolVal(body, "is_primary"); has {
		makePrimary = val || count == 0
	}
	data["uuid"] = newUUID()
	data["work_base_id"] = baseID
	data["is_primary"] = makePrimary
	if _, has := boolVal(body, "is_active"); !has {
		data["is_active"] = true
	}
	data["created_at"] = now()
	data["updated_at"] = now()
	if uid := currentUserID(r); uid != nil {
		data["created_by"] = *uid
		data["updated_by"] = *uid
	}

	if err := h.deps.DB.Table("work_base_points").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan titik lokasi.")
		return
	}
	if makePrimary {
		h.clearOtherPrimaryPoints(baseID, 0)
	}
	var out workBasePointRow
	h.deps.DB.Table("work_base_points").Where("uuid = ?", data["uuid"]).Take(&out)
	if makePrimary {
		h.deps.DB.Table("work_base_points").Where("uuid = ?", data["uuid"]).Update("is_primary", true)
		out.IsPrimary = true
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"data": out.mapValue()})
}

func (h *handler) workBasePointsUpdate(w http.ResponseWriter, r *http.Request) {
	baseID, ok := idParam(r, "id")
	pointID, ok2 := idParam(r, "point_id")
	if !ok || !ok2 || !h.workBaseExists(baseID) {
		httpx.Err(w, http.StatusNotFound, "Titik lokasi tidak ditemukan.")
		return
	}
	var current workBasePointRow
	if err := h.deps.DB.Table("work_base_points").
		Where("id = ? AND work_base_id = ? AND deleted_at IS NULL", pointID, baseID).
		Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Titik lokasi tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := validatePoint(body, true)
	if val, has := boolVal(body, "is_primary"); has && !val && current.IsPrimary {
		v.add("is_primary", "Titik utama tidak bisa dicabut langsung; jadikan titik lain sebagai utama.")
	}
	if !v.empty() {
		v.respond(w)
		return
	}

	if len(data) > 0 {
		data["updated_at"] = now()
		if uid := currentUserID(r); uid != nil {
			data["updated_by"] = *uid
		}
		h.deps.DB.Table("work_base_points").Where("id = ?", pointID).Updates(data)
	}
	if val, has := boolVal(body, "is_primary"); has && val {
		h.clearOtherPrimaryPoints(baseID, pointID)
	}

	var out workBasePointRow
	h.deps.DB.Table("work_base_points").Where("id = ?", pointID).Take(&out)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out.mapValue()})
}

func (h *handler) workBasePointsDestroy(w http.ResponseWriter, r *http.Request) {
	baseID, ok := idParam(r, "id")
	pointID, ok2 := idParam(r, "point_id")
	if !ok || !ok2 || !h.workBaseExists(baseID) {
		httpx.Err(w, http.StatusNotFound, "Titik lokasi tidak ditemukan.")
		return
	}
	var current workBasePointRow
	if err := h.deps.DB.Table("work_base_points").
		Where("id = ? AND work_base_id = ? AND deleted_at IS NULL", pointID, baseID).
		Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Titik lokasi tidak ditemukan.")
		return
	}
	var count int64
	h.deps.DB.Raw("SELECT COUNT(*) FROM work_base_points WHERE work_base_id = ? AND deleted_at IS NULL", baseID).Scan(&count)
	if count <= 1 {
		httpx.Validation(w, map[string][]string{
			"point": {"Minimal satu titik lokasi per work base. Tambah titik lain sebelum menghapus yang ini."},
		})
		return
	}
	h.deps.DB.Table("work_base_points").Where("id = ?", pointID).
		Updates(map[string]any{"deleted_at": now(), "updated_at": now()})
	if current.IsPrimary {
		var nextID sql.NullInt64
		h.deps.DB.Raw(`SELECT id FROM work_base_points WHERE work_base_id = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, baseID).Scan(&nextID)
		if nextID.Valid {
			h.deps.DB.Table("work_base_points").Where("id = ?", nextID.Int64).Update("is_primary", true)
		}
	}
	httpx.OK(w, "Titik lokasi berhasil dihapus.")
}

// ── shared helpers ──────────────────────────────────────────────────────────

func (h *handler) workBaseExists(id int64) bool {
	var n int64
	h.deps.DB.Raw("SELECT COUNT(*) FROM work_bases WHERE id = ? AND deleted_at IS NULL", id).Scan(&n)
	return n > 0
}

func (h *handler) clearOtherPrimaryPoints(baseID, keepID int64) {
	h.deps.DB.Table("work_base_points").
		Where("work_base_id = ? AND is_primary = 1 AND id <> ? AND deleted_at IS NULL", baseID, keepID).
		Update("is_primary", false)
}

func (h *handler) loadWorkBase(id int64) httpx.H {
	var row workBaseRow
	h.deps.DB.Table("work_bases").Where("id = ?", id).Take(&row)
	m := row.mapValue()
	var prs []workBasePointRow
	h.deps.DB.Table("work_base_points").Where("work_base_id = ? AND deleted_at IS NULL", id).Order("id").Find(&prs)
	list := make([]any, 0, len(prs))
	for _, p := range prs {
		list = append(list, p.mapValue())
	}
	m["points"] = list
	return m
}

func validatePoint(body map[string]any, update bool) (*validation, map[string]any) {
	v := newValidation()
	data := map[string]any{}

	if name, has := strVal(body, "name"); has {
		if strings.TrimSpace(name) == "" {
			v.add("name", "Nama titik lokasi wajib diisi.")
		}
		data["name"] = name
	} else if !update || hasKey(body, "name") {
		v.add("name", "Nama titik lokasi wajib diisi.")
	}

	if lat, has := floatVal(body, "latitude"); has {
		if lat < -90 || lat > 90 {
			v.add("latitude", "Latitude harus di antara -90 dan 90.")
		}
		data["latitude"] = lat
	} else if !update {
		v.add("latitude", "Titik lokasi belum ditentukan di peta.")
	}

	if lng, has := floatVal(body, "longitude"); has {
		if lng < -180 || lng > 180 {
			v.add("longitude", "Longitude harus di antara -180 dan 180.")
		}
		data["longitude"] = lng
	} else if !update {
		v.add("longitude", "Titik lokasi belum ditentukan di peta.")
	}

	if rad, has := intVal(body, "radius_meters"); has {
		if rad < 1 {
			v.add("radius_meters", "Radius absensi wajib diisi.")
		} else if rad > 10000 {
			v.add("radius_meters", "Radius maksimal 10.000 meter.")
		}
		data["radius_meters"] = rad
	} else if !update {
		v.add("radius_meters", "Radius absensi wajib diisi.")
	}

	if val, has := boolVal(body, "is_active"); has {
		data["is_active"] = val
	}
	if val, has := boolVal(body, "is_primary"); has {
		data["is_primary"] = val
	}
	return v, data
}

func currentUserID(r *http.Request) *int64 {
	res := int64(0)
	if u := auth.UserFrom(r.Context()); u != nil {
		res = u.ID
		return &res
	}
	return nil
}

func leftPad(n, width int) string {
	s := strconv.Itoa(n)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func mustStr(m map[string]any, key string) string {
	s, _ := strVal(m, key)
	return s
}

// route: helpers referenced by module.go for path params with the Laravel
// model-binding names.
func pathID(r *http.Request, names ...string) (int64, bool) {
	for _, name := range names {
		if v := chi.URLParam(r, name); v != "" {
			return parseID(v)
		}
	}
	return 0, false
}
