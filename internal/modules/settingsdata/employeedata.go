package settingsdata

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"hris/internal/httpx"
)

// ── Employee group masters ──────────────────────────────────────────────────

type groupMasterRow struct {
	ID            int64          `gorm:"column:id"`
	UUID          string         `gorm:"column:uuid"`
	WorkBaseID    sql.NullInt64  `gorm:"column:work_base_id"`
	GroupLabel    string         `gorm:"column:group_label"`
	Name          string         `gorm:"column:name"`
	Code          string         `gorm:"column:code"`
	Description   sql.NullString `gorm:"column:description"`
	WorkPatternID sql.NullInt64  `gorm:"column:work_pattern_id"`
	IsActive      bool           `gorm:"column:is_active"`
	CreatedBy     sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy     sql.NullInt64  `gorm:"column:updated_by"`
	SyncedAt      sql.NullTime   `gorm:"column:synced_at"`
	CreatedAt     sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt     sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt     sql.NullTime   `gorm:"column:deleted_at"`
}

func (r groupMasterRow) mapValue() httpx.H {
	return httpx.H{
		"id":              r.ID,
		"uuid":            r.UUID,
		"work_base_id":    ni(r.WorkBaseID),
		"group_label":     r.GroupLabel,
		"name":            r.Name,
		"code":            r.Code,
		"description":     ns(r.Description),
		"work_pattern_id": ni(r.WorkPatternID),
		"is_active":       r.IsActive,
		"created_by":      ni(r.CreatedBy),
		"updated_by":      ni(r.UpdatedBy),
		"synced_at":       nts(r.SyncedAt),
		"created_at":      nts(r.CreatedAt),
		"updated_at":      nts(r.UpdatedAt),
		"deleted_at":      nts(r.DeletedAt),
	}
}

const groupLabelPolaKerja = "POLA KERJA"

func (h *handler) groupsIndex(w http.ResponseWriter, _ *http.Request) {
	var rows []groupMasterRow
	h.deps.DB.Table("employee_group_masters").
		Where("deleted_at IS NULL AND work_pattern_id IS NULL").
		Order("created_at DESC").Find(&rows)
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) groupsStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := h.validateGroup(body, nil)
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
	if err := h.deps.DB.Table("employee_group_masters").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan group master.")
		return
	}
	var row groupMasterRow
	h.deps.DB.Table("employee_group_masters").Where("uuid = ?", data["uuid"]).Take(&row)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Group master created successfully",
		"data":    row.mapValue(),
	})
}

func (h *handler) groupsUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Group master tidak ditemukan.")
		return
	}
	var current groupMasterRow
	if err := h.deps.DB.Table("employee_group_masters").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Group master tidak ditemukan.")
		return
	}
	if current.WorkPatternID.Valid {
		httpx.Err(w, http.StatusUnprocessableEntity, "Grup ini milik Group Pola Kerja (modul Jadwal) — ubah dari halaman Group Pola Kerja.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := h.validateGroup(body, &current)
	if !v.empty() {
		v.respond(w)
		return
	}
	if len(data) > 0 {
		data["updated_at"] = now()
		if uid := currentUserID(r); uid != nil {
			data["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("employee_group_masters").Where("id = ?", id).Updates(data).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan group master.")
			return
		}
	}
	var row groupMasterRow
	h.deps.DB.Table("employee_group_masters").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Group master updated successfully",
		"data":    row.mapValue(),
	})
}

func (h *handler) groupsDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Group master tidak ditemukan.")
		return
	}
	var current groupMasterRow
	if err := h.deps.DB.Table("employee_group_masters").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Group master tidak ditemukan.")
		return
	}
	if current.WorkPatternID.Valid {
		httpx.Err(w, http.StatusUnprocessableEntity, "Grup ini milik Group Pola Kerja (modul Jadwal) — ubah dari halaman Group Pola Kerja.")
		return
	}
	h.deps.DB.Table("employee_group_masters").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": now(),
		"updated_at": now(),
	})
	httpx.OK(w, "Group master deleted successfully")
}

func (h *handler) validateGroup(body map[string]any, current *groupMasterRow) (*validation, map[string]any) {
	v := newValidation()
	data := map[string]any{}

	label, hasLabel := strVal(body, "group_label")
	if !hasLabel || strings.TrimSpace(label) == "" {
		v.add("group_label", "Label group wajib diisi.")
	} else if len(label) > 100 {
		v.add("group_label", "Label group terlalu panjang.")
	} else if label == groupLabelPolaKerja {
		v.add("group_label", "Label group tidak boleh \"POLA KERJA\".")
	}
	data["group_label"] = label

	name, hasName := strVal(body, "name")
	if !hasName || strings.TrimSpace(name) == "" {
		v.add("name", "Nama master wajib diisi.")
	} else if len(name) > 100 {
		v.add("name", "Nama master terlalu panjang.")
	}
	data["name"] = name

	code, hasCode := strVal(body, "code")
	if !hasCode || strings.TrimSpace(code) == "" {
		v.add("code", "Kode wajib diisi.")
	} else if len(code) > 50 {
		v.add("code", "Kode terlalu panjang.")
	} else {
		var n int64
		q := "SELECT COUNT(*) FROM employee_group_masters WHERE code = ?"
		args := []any{code}
		if current != nil {
			q += " AND id <> ?"
			args = append(args, current.ID)
		}
		h.deps.DB.Raw(q, args...).Scan(&n)
		if n > 0 {
			v.add("code", "Kode sudah dipakai.")
		}
	}
	data["code"] = code

	if val, has := strVal(body, "description"); has {
		data["description"] = val
	} else if hasKey(body, "description") {
		data["description"] = nil
	}
	if val, has := boolVal(body, "is_active"); has {
		data["is_active"] = val
	}
	return v, data
}

// ── Employee group settings (tabs) ──────────────────────────────────────────

type groupSettingRow struct {
	ID            int64          `gorm:"column:id"`
	UUID          string         `gorm:"column:uuid"`
	ScopeType     string         `gorm:"column:scope_type"`
	ScopeID       sql.NullInt64  `gorm:"column:scope_id"`
	EffectiveDate sql.NullTime   `gorm:"column:effective_date"`
	EndDate       sql.NullTime   `gorm:"column:end_date"`
	Version       int            `gorm:"column:version"`
	TabID         string         `gorm:"column:tab_id"`
	TabName       string         `gorm:"column:tab_name"`
	GroupLabel    sql.NullString `gorm:"column:group_label"`
	Icon          string         `gorm:"column:icon"`
	Filters       sql.NullString `gorm:"column:filters"`
	SortOrder     int            `gorm:"column:sort_order"`
	IsActive      bool           `gorm:"column:is_active"`
	CreatedAt     sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt     sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt     sql.NullTime   `gorm:"column:deleted_at"`
}

func (r groupSettingRow) mapValue() httpx.H {
	return httpx.H{
		"id":             r.ID,
		"uuid":           r.UUID,
		"scope_type":     r.ScopeType,
		"scope_id":       ni(r.ScopeID),
		"effective_date": ndate(r.EffectiveDate),
		"end_date":       ndate(r.EndDate),
		"version":        r.Version,
		"tab_id":         r.TabID,
		"tab_name":       r.TabName,
		"group_label":    ns(r.GroupLabel),
		"icon":           r.Icon,
		"filters":        decodeJSON(r.Filters),
		"sort_order":     r.SortOrder,
		"is_active":      r.IsActive,
		"created_at":     nts(r.CreatedAt),
		"updated_at":     nts(r.UpdatedAt),
		"deleted_at":     nts(r.DeletedAt),
	}
}

func (h *handler) groupSettingsIndex(w http.ResponseWriter, _ *http.Request) {
	var rows []groupSettingRow
	h.deps.DB.Table("employee_group_settings").Where("deleted_at IS NULL").
		Order("sort_order").Find(&rows)
	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) groupSettingsStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := h.validateGroupSetting(body, nil)
	if !v.empty() {
		v.respond(w)
		return
	}
	data["uuid"] = newUUID()
	data["created_at"] = now()
	data["updated_at"] = now()
	if err := h.deps.DB.Table("employee_group_settings").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan group.")
		return
	}
	var row groupSettingRow
	h.deps.DB.Table("employee_group_settings").Where("uuid = ?", data["uuid"]).Take(&row)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Group setting created successfully",
		"data":    row.mapValue(),
	})
}

func (h *handler) groupSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Pengaturan group tidak ditemukan.")
		return
	}
	var current groupSettingRow
	if err := h.deps.DB.Table("employee_group_settings").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Pengaturan group tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := h.validateGroupSetting(body, &current)
	if !v.empty() {
		v.respond(w)
		return
	}
	if len(data) > 0 {
		data["updated_at"] = now()
		if err := h.deps.DB.Table("employee_group_settings").Where("id = ?", id).Updates(data).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan group.")
			return
		}
	}
	var row groupSettingRow
	h.deps.DB.Table("employee_group_settings").Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Group setting updated successfully",
		"data":    row.mapValue(),
	})
}

func (h *handler) groupSettingsDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Pengaturan group tidak ditemukan.")
		return
	}
	var current groupSettingRow
	if err := h.deps.DB.Table("employee_group_settings").Where("id = ? AND deleted_at IS NULL", id).Take(&current).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Pengaturan group tidak ditemukan.")
		return
	}
	h.deps.DB.Table("employee_group_settings").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": now(),
		"updated_at": now(),
	})
	httpx.OK(w, "Group setting deleted successfully")
}

func (h *handler) validateGroupSetting(body map[string]any, current *groupSettingRow) (*validation, map[string]any) {
	v := newValidation()
	data := map[string]any{}

	tabID, hasTab := strVal(body, "tab_id")
	if !hasTab || strings.TrimSpace(tabID) == "" {
		v.add("tab_id", "Tab ID wajib diisi.")
	} else if len(tabID) > 100 {
		v.add("tab_id", "Tab ID terlalu panjang.")
	} else {
		var n int64
		q := "SELECT COUNT(*) FROM employee_group_settings WHERE tab_id = ?"
		args := []any{tabID}
		if current != nil {
			q += " AND id <> ?"
			args = append(args, current.ID)
		}
		h.deps.DB.Raw(q, args...).Scan(&n)
		if n > 0 {
			v.add("tab_id", "Tab ID sudah dipakai.")
		}
	}
	data["tab_id"] = tabID

	tabName, hasName := strVal(body, "tab_name")
	if !hasName || strings.TrimSpace(tabName) == "" {
		v.add("tab_name", "Nama tab wajib diisi.")
	} else if len(tabName) > 100 {
		v.add("tab_name", "Nama tab terlalu panjang.")
	}
	data["tab_name"] = tabName

	if val, has := strVal(body, "group_label"); has {
		if len(val) > 100 {
			v.add("group_label", "Label group terlalu panjang.")
		}
		data["group_label"] = val
	} else if hasKey(body, "group_label") {
		data["group_label"] = nil
	}
	if val, has := strVal(body, "icon"); has {
		if len(val) > 100 {
			v.add("icon", "Icon terlalu panjang.")
		}
		data["icon"] = val
	} else if hasKey(body, "icon") {
		data["icon"] = nil
	}
	if hasKey(body, "filters") {
		if val := body["filters"]; val == nil {
			data["filters"] = nil
		} else if arr, ok := val.([]any); ok {
			b, _ := json.Marshal(arr)
			data["filters"] = string(b)
		} else if m, ok := val.(map[string]any); ok {
			b, _ := json.Marshal(m)
			data["filters"] = string(b)
		} else {
			v.add("filters", "Filter harus berupa array atau objek.")
		}
	}
	if hasKey(body, "sort_order") {
		val, ok := intVal(body, "sort_order")
		if !ok {
			v.add("sort_order", "Urutan harus berupa angka.")
		}
		data["sort_order"] = val
	}
	if val, has := boolVal(body, "is_active"); has {
		data["is_active"] = val
	}
	return v, data
}

// ── Categories ──────────────────────────────────────────────────────────────

func (h *handler) categoriesIndex(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{"data": []any{}})
}

func (h *handler) categoriesUnavailable(w http.ResponseWriter, _ *http.Request) {
	httpx.Err(w, http.StatusNotImplemented, "Belum diimplementasikan")
}

// ── Employees by group ──────────────────────────────────────────────────────

func (h *handler) employeesByGroup(w http.ResponseWriter, r *http.Request) {
	code := chiParam(r, "code")
	type row struct {
		ID      int64          `gorm:"column:id"`
		NIP     sql.NullString `gorm:"column:nip"`
		Name    string         `gorm:"column:name"`
		Jabatan sql.NullString `gorm:"column:jabatan"`
		Gender  sql.NullString `gorm:"column:gender"`
	}
	var rows []row
	h.deps.DB.Raw(`SELECT e.id,
			COALESCE(e.nip, '-') AS nip,
			e.name,
			(SELECT p.name FROM employee_work_histories w
				JOIN positions p ON p.id = w.position_id
				WHERE w.employee_id = e.id AND w.deleted_at IS NULL
				ORDER BY (w.end_date IS NULL) DESC, w.start_date DESC LIMIT 1) AS jabatan,
			pr.gender
		FROM employees e
		JOIN employee_groups eg ON eg.employee_id = e.id AND eg.reference_code = ?
		LEFT JOIN employee_profiles pr ON pr.employee_id = e.id AND pr.deleted_at IS NULL
		WHERE e.deleted_at IS NULL
		ORDER BY e.name`, code).Scan(&rows)

	data := make([]any, 0, len(rows))
	for _, x := range rows {
		nip := "-"
		if x.NIP.Valid && x.NIP.String != "" {
			nip = x.NIP.String
		}
		jabatan := "-"
		if x.Jabatan.Valid && x.Jabatan.String != "" {
			jabatan = x.Jabatan.String
		}
		gender := ""
		if x.Gender.Valid {
			gender = x.Gender.String
		}
		data = append(data, httpx.H{
			"id":      x.ID,
			"nip":     nip,
			"name":    x.Name,
			"jabatan": jabatan,
			"gender":  gender,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

// ── Pay periods ─────────────────────────────────────────────────────────────

func (h *handler) payPeriods(w http.ResponseWriter, _ *http.Request) {
	type row struct {
		ID        int64        `gorm:"column:id"`
		Name      string       `gorm:"column:name"`
		StartDate sql.NullTime `gorm:"column:start_date"`
		EndDate   sql.NullTime `gorm:"column:end_date"`
	}
	var rows []row
	h.deps.DB.Table("pay_periods").Where("deleted_at IS NULL").
		Order("start_date DESC").Find(&rows)
	data := make([]any, 0, len(rows))
	for _, x := range rows {
		data = append(data, httpx.H{
			"id":         x.ID,
			"name":       x.Name,
			"start_date": ndate(x.StartDate),
			"end_date":   ndate(x.EndDate),
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}
