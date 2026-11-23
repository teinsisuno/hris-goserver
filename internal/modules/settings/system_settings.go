package settings

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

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
	if !v.ok() {
		v.send(w)
		return
	}

	user := auth.UserFrom(r.Context())
	now := dbNow()
	for _, f := range fields {
		h.upsertSystemSetting("general", f, vals[f], "string", user.ID, now)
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

func (h *handler) getPayrollSettings(w http.ResponseWriter, _ *http.Request) {
	var row systemSettingRow
	err := h.deps.DB.Table("system_settings").
		Select("id, `group`, `key`, value, cut_off_date, working_day_type, fixed_working_day, type").
		Where("`group` = 'payroll' AND `key` = 'payroll_config'").
		Take(&row).Error
	if err != nil {
		httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
			"cut_off_date":      nil,
			"working_day_type":  "fixed",
			"fixed_working_day": 21,
			"split_days_a":      nil,
		}})
		return
	}

	var splitDaysA any
	if row.Value != nil && *row.Value != "" {
		var decoded map[string]any
		if json.Unmarshal([]byte(*row.Value), &decoded) == nil {
			if a, ok := decoded["A"]; ok {
				if f, okNum := asFloat(a); okNum && math.Trunc(f) == f {
					splitDaysA = int64(f)
				} else {
					splitDaysA = a
				}
			}
		}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"cut_off_date":      nilInt(row.CutOffDate),
		"working_day_type":  row.WorkingDayType,
		"fixed_working_day": nilInt(row.FixedWorkingDay),
		"split_days_a":      splitDaysA,
	}})
}

func (h *handler) updatePayrollSettings(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()

	cutOff, cutOffOK := nullableInt(v, body, "cut_off_date")
	if cutOff != nil && cutOffOK {
		min, max := int64(1), int64(31)
		checkMinMax(v, "cut_off_date", *cutOff, &min, &max)
	}

	workingDayType, okType := requiredString(v, body, "working_day_type")
	if okType && workingDayType != "fixed" && workingDayType != "calendar" && workingDayType != "flexible" {
		v.add("working_day_type", "The selected working day type is invalid.")
		okType = false
	}

	fixedDay, fixedOK := nullableInt(v, body, "fixed_working_day")
	if fixedDay != nil && fixedOK {
		min, max := int64(1), int64(31)
		checkMinMax(v, "fixed_working_day", *fixedDay, &min, &max)
	}

	splitA, splitOK := nullableInt(v, body, "split_days_a")
	if splitA != nil && splitOK {
		min, max := int64(1), int64(31)
		checkMinMax(v, "split_days_a", *splitA, &min, &max)
	}

	if !v.ok() {
		v.send(w)
		return
	}

	user := auth.UserFrom(r.Context())
	now := dbNow()

	var existing struct {
		ID int64 `gorm:"column:id"`
	}
	_ = h.deps.DB.Table("system_settings").
		Select("id").
		Where("`group` = 'payroll' AND `key` = 'payroll_config'").
		Take(&existing).Error

	var cutoff any
	if cutOff != nil {
		cutoff = *cutOff
	}
	var fixed any
	if fixedDay != nil {
		fixed = *fixedDay
	}
	var value any
	if splitA != nil && fixedDay != nil && *splitA != 0 {
		split := map[string]int64{
			"A": *splitA,
			"B": *fixedDay - *splitA,
		}
		encoded, _ := json.Marshal(split)
		value = string(encoded)
	}

	if existing.ID > 0 {
		_ = h.deps.DB.Exec("UPDATE system_settings SET cut_off_date = ?, working_day_type = ?, fixed_working_day = ?, value = ?, updated_by = ?, updated_at = ? WHERE id = ?",
			cutoff, workingDayType, fixed, value, user.ID, now, existing.ID).Error
	} else {
		_ = h.deps.DB.Exec(`INSERT INTO system_settings
			(uuid, scope_type, version, `+"`group`"+`, `+"`key`"+`, value, cut_off_date, working_day_type, fixed_working_day, type, created_by, updated_by, created_at, updated_at)
			VALUES (?, 'instance', 1, 'payroll', 'payroll_config', ?, ?, ?, ?, 'string', ?, ?, ?, ?)`,
			newUUID(), value, cutoff, workingDayType, fixed, user.ID, user.ID, now, now).Error
	}

	httpx.OK(w, "Payroll settings updated successfully")
}

func (h *handler) getPayrollLockPassword(w http.ResponseWriter, _ *http.Request) {
	var row systemSettingRow
	_ = h.deps.DB.Table("system_settings").
		Select("id, `key`, value").
		Where("`key` = 'payroll_lock_password' ").
		Take(&row).Error

	has := row.ID > 0 && row.Value != nil && *row.Value != ""
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{"has_password": has}})
}

func (h *handler) updatePayrollLockPassword(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	password, ok := requiredString(v, body, "password")
	if ok {
		if len([]rune(password)) < 4 {
			v.add("password", "The password field must be at least 4 characters.")
		}
		if len([]rune(password)) > 100 {
			v.add("password", "The password field may not be greater than 100 characters.")
		}
	}
	if !v.ok() {
		v.send(w)
		return
	}

	user := auth.UserFrom(r.Context())
	h.upsertSystemSetting("payroll", "payroll_lock_password", password, "string", user.ID, dbNow())
	httpx.OK(w, "Password unlock payroll berhasil disimpan.")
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
	_ = h.deps.DB.Exec("UPDATE sch_work_pattern_types SET label = ?, keterangan = ?, updated_by = ?, updated_at = ? WHERE id = ?",
		label, keterangan, user.ID, dbNow(), id).Error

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
