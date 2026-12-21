package settings

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
	"hris/internal/modules/schedule"
)

const sidebarHiddenMenusKey = "sidebar_hidden_menus"

// Submenu sidebar admin yang dapat disembunyikan lewat Pengaturan > Umum.
var sidebarHideableRoutes = []string{
	// Data Karyawan
	"/admin/employees/daftar-karyawan",
	"/admin/employees/uji-periode",
	"/admin/employees/pengelolaan-karyawan",
	"/admin/employees/grouping",
	"/admin/employees/kelompok-kerja",
	"/admin/employees/contracts",
	"/admin/employees/kompensasi",
	"/admin/employees/salaries",
	"/admin/employees/gaji-karyawan",
	"/admin/employees/karyawan-titipan",
	"/admin/employees/karyawan-extra",
	// Kehadiran
	"/admin/attendance/import",
	"/admin/attendance/manual-sync",
	"/admin/attendance/auto-sync",
	"/admin/attendance/hitung-lebur-dan-um",
	"/admin/attendance/recap",
	"/admin/attendance/consecutive",
	"/admin/attendance/raw-finger",
	"/admin/attendance/deteksi",
	"/admin/attendance/configs",
}

// parseSidebarHiddenRoutes membaca nilai tersimpan (JSON string) atau array
// request, lalu mengembalikan slice unik & urut sesuai sidebarHideableRoutes.
func parseSidebarHiddenRoutes(raw any) []string {
	var candidates []string
	switch x := raw.(type) {
	case string:
		if x != "" {
			_ = json.Unmarshal([]byte(x), &candidates)
		}
	case []any:
		for _, item := range x {
			if s, ok := item.(string); ok {
				candidates = append(candidates, s)
			}
		}
	case []string:
		candidates = x
	}
	picked := map[string]bool{}
	for _, r := range candidates {
		picked[r] = true
	}
	out := make([]string, 0, len(picked))
	for _, r := range sidebarHideableRoutes {
		if picked[r] {
			out = append(out, r)
		}
	}
	return out
}

// validateSidebarHiddenRoutes memvalidasi field request. Pesan kosong = valid.
func validateSidebarHiddenRoutes(raw any) ([]string, string) {
	if raw == nil {
		return []string{}, ""
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, "The sidebar hidden menus field must be an array."
	}
	candidates := make([]string, 0, len(items))
	for _, item := range items {
		s, okStr := item.(string)
		if !okStr {
			return nil, "The sidebar hidden menus field must be an array of strings."
		}
		candidates = append(candidates, s)
	}
	allowed := map[string]bool{}
	for _, r := range sidebarHideableRoutes {
		allowed[r] = true
	}
	for _, r := range candidates {
		if !allowed[r] {
			return nil, "The sidebar hidden menus field contains an unknown route."
		}
	}
	return parseSidebarHiddenRoutes(candidates), ""
}

func (h *handler) getSidebarHiddenMenus(w http.ResponseWriter, _ *http.Request) {
	values := h.groupValues("general")
	routes := parseSidebarHiddenRoutes(values[sidebarHiddenMenusKey])
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{"hidden_routes": routes}})
}

type systemSettingRow struct {
	ID              int64   `gorm:"column:id"`
	Group           string  `gorm:"column:group"`
	Key             string  `gorm:"column:key"`
	Value           *string `gorm:"column:value"`
	CutOffDate      *int64  `gorm:"column:cut_off_date"`
	WorkingDayType  string  `gorm:"column:working_day_type"`
	FixedWorkingDay *int64  `gorm:"column:fixed_working_day"`
	Type            string  `gorm:"column:type"`
}

func (h *handler) groupValues(group string) map[string]any {
	rows := []systemSettingRow{}
	_ = h.deps.DB.Table("system_settings").
		Select("id, `group`, `key`, value, cut_off_date, working_day_type, fixed_working_day, type").
		Where("`group` = ?", group).
		Find(&rows).Error

	out := map[string]any{}
	for _, row := range rows {
		if row.Value == nil {
			continue
		}
		out[row.Key] = *row.Value
	}
	return out
}

func (h *handler) getGeneral(w http.ResponseWriter, _ *http.Request) {
	values := h.groupValues("general")
	delete(values, sidebarHiddenMenusKey)
	defaults := map[string]any{
		"timezone":    "Asia/Jakarta",
		"date_format": "DD/MM/YYYY",
		"language":    "id",
		"currency":    "IDR",
	}
	for k, v := range defaults {
		if _, ok := values[k]; !ok {
			values[k] = v
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": values})
}

func (h *handler) updateGeneral(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	fields := []string{"timezone", "date_format", "language", "currency"}
	vals := map[string]string{}
	for _, f := range fields {
		if s, ok := requiredString(v, body, f); ok {
			vals[f] = s
		}
	}
	var sidebarRoutes []string
	hasSidebar := false
	if raw, exists := body[sidebarHiddenMenusKey]; exists {
		routes, errMsg := validateSidebarHiddenRoutes(raw)
		if errMsg != "" {
			v.add(sidebarHiddenMenusKey, errMsg)
		} else {
			sidebarRoutes, hasSidebar = routes, true
		}
	}
	if !v.ok() {
		v.send(w)
		return
	}

	user := auth.UserFrom(r.Context())
	now := dbNow()
	for _, f := range fields {
		h.upsertSystemSetting("general", f, vals[f], "string", user.ID, now)
	}
	if hasSidebar {
		b, _ := json.Marshal(sidebarRoutes)
		h.upsertSystemSetting("general", sidebarHiddenMenusKey, string(b), "string", user.ID, now)
	}
	httpx.OK(w, "Settings updated successfully")
}

func (h *handler) getEmployeeDefaults(w http.ResponseWriter, _ *http.Request) {
	values := h.groupValues("employee")
	defaults := map[string]any{
		"contract_type":    "permanent",
		"probation_period": 3,
		"notice_period":    30,
	}
	for k, v := range defaults {
		if _, ok := values[k]; !ok {
			values[k] = v
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": values})
}

func (h *handler) updateEmployeeDefaults(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()

	contractType, okContract := requiredString(v, body, "contract_type")
	if okContract {
		maxString(v, "contract_type", contractType, 255)
	}

	probation, okProbation := 0.0, false
	if raw, ok := required(v, body, "probation_period"); ok {
		if n, okNum := asFloat(raw); okNum {
			probation, okProbation = n, true
		} else {
			v.add("probation_period", "The probation period field must be a number.")
		}
	}

	notice, okNotice := 0.0, false
	if raw, ok := required(v, body, "notice_period"); ok {
		if n, okNum := asFloat(raw); okNum {
			notice, okNotice = n, true
		} else {
			v.add("notice_period", "The notice period field must be a number.")
		}
	}

	if !v.ok() {
		v.send(w)
		return
	}

	user := auth.UserFrom(r.Context())
	now := dbNow()
	h.upsertSystemSetting("employee", "contract_type", contractType, "string", user.ID, now)
	if okProbation {
		h.upsertSystemSetting("employee", "probation_period", numericString(probation), "integer", user.ID, now)
	}
	if okNotice {
		h.upsertSystemSetting("employee", "notice_period", numericString(notice), "integer", user.ID, now)
	}
	httpx.OK(w, "Employee settings updated successfully")
}

func (h *handler) upsertSystemSetting(group, key, value, typ string, userID int64, now string) {
	var existing struct {
		ID int64 `gorm:"column:id"`
	}
	_ = h.deps.DB.Table("system_settings").
		Select("id").
		Where("`key` = ?", key).
		Take(&existing).Error

	if existing.ID > 0 {
		_ = h.deps.DB.Exec("UPDATE system_settings SET `group` = ?, value = ?, type = ?, deleted_at = NULL, updated_by = ?, updated_at = ? WHERE id = ?",
			group, value, typ, userID, now, existing.ID).Error
		return
	}
	_ = h.deps.DB.Exec(`INSERT INTO system_settings
		(uuid, scope_type, version, `+"`group`"+`, `+"`key`"+`, value, type, created_by, updated_by, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, ?, ?, ?, ?, ?, ?)`,
		newUUID(), group, key, value, typ, userID, userID, now, now).Error
}

func numericString(f float64) string {
	if math.Trunc(f) == f {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// ---------- Work pattern types ----------

func (h *handler) getWorkPatternTypes(w http.ResponseWriter, _ *http.Request) {
	rows := []workPatternType{}
	err := h.deps.DB.Table("sch_work_pattern_types").
		Where("deleted_at IS NULL").
		Order("id").
		Find(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]any, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toMap())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) updateWorkPatternType(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	var label, keterangan *string
	if raw, exists := body["label"]; exists && raw != nil {
		s, okStr := asString(raw)
		if !okStr {
			v.add("label", "The label field must be a string.")
		} else {
			maxString(v, "label", s, 255)
			label = &s
		}
	}
	if raw, exists := body["keterangan"]; exists && raw != nil {
		s, okStr := asString(raw)
		if !okStr {
			v.add("keterangan", "The keterangan field must be a string.")
		} else {
			maxString(v, "keterangan", s, 255)
			keterangan = &s
		}
	}
	if !v.ok() {
		v.send(w)
		return
	}

	var row workPatternType
	err = h.deps.DB.Table("sch_work_pattern_types").Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil || row.ID == 0 {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	user := auth.UserFrom(r.Context())
	_ = schedule.NewService(h.deps.DB).UpdateWorkPatternType(h.deps.DB, id, label, keterangan, user.ID)

	var updated workPatternType
	_ = h.deps.DB.Table("sch_work_pattern_types").Where("id = ?", id).Take(&updated).Error

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Tipe pola kerja berhasil diupdate",
		"data":    updated.toMap(),
	})
}

func parseID(s string) (int64, bool) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
