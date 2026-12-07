package payroll

import (
	"encoding/json"
	"math"
	"net/http"

	"golang.org/x/crypto/bcrypt"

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

func (h *handler) getPayrollSettings(w http.ResponseWriter, _ *http.Request) {
	var row systemSettingRow
	err := h.deps.DB.Table("system_settings").
		Select("id, `group`, `key`, value, cut_off_date, working_day_type, fixed_working_day, type").
		Where("`group` = 'payroll' AND `key` = 'payroll_config' AND deleted_at IS NULL").
		Take(&row).Error
	if err != nil {
		httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
			"cut_off_date":      nil,
			"working_day_type":  "fixed",
			"fixed_working_day": 25,
			"split_days_a":      nil,
		}})
		return
	}

	var splitDaysA any
	if row.Value != nil && *row.Value != "" {
		var decoded map[string]any
		if json.Unmarshal([]byte(*row.Value), &decoded) == nil {
			if a, ok := decoded["A"]; ok {
				if f, okNum := cfgFloat(a); okNum && math.Trunc(f) == f {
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
	body, err := decodeConfigBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()

	cutOff, cutOffOK := nullableCfgInt(v, body, "cut_off_date")
	if cutOff != nil && cutOffOK {
		min, max := int64(1), int64(31)
		checkMinMax(v, "cut_off_date", *cutOff, &min, &max)
	}

	workingDayType, okType := requiredString(v, body, "working_day_type")
	if okType && workingDayType != "fixed" && workingDayType != "calendar" && workingDayType != "flexible" {
		v.add("working_day_type", "The selected working day type is invalid.")
		okType = false
	}

	fixedDay, fixedOK := nullableCfgInt(v, body, "fixed_working_day")
	if fixedDay != nil && fixedOK {
		min, max := int64(1), int64(31)
		checkMinMax(v, "fixed_working_day", *fixedDay, &min, &max)
	}

	splitA, splitOK := nullableCfgInt(v, body, "split_days_a")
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
		if err := h.deps.DB.Exec("UPDATE system_settings SET cut_off_date = ?, working_day_type = ?, fixed_working_day = ?, value = ?, updated_by = ?, updated_at = ? WHERE id = ?",
			cutoff, workingDayType, fixed, value, user.ID, now, existing.ID).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan payroll.")
			return
		}
	} else {
		if err := h.deps.DB.Exec(`INSERT INTO system_settings
			(uuid, scope_type, version, `+"`group`"+`, `+"`key`"+`, value, cut_off_date, working_day_type, fixed_working_day, type, created_by, updated_by, created_at, updated_at)
			VALUES (?, 'instance', 1, 'payroll', 'payroll_config', ?, ?, ?, ?, 'string', ?, ?, ?, ?)`,
			newConfigUUID(), value, cutoff, workingDayType, fixed, user.ID, user.ID, now, now).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan payroll.")
			return
		}
	}

	httpx.OK(w, "Payroll settings updated successfully")
}

func (h *handler) getPayrollLockPassword(w http.ResponseWriter, _ *http.Request) {
	var row systemSettingRow
	_ = h.deps.DB.Table("system_settings").
		Select("id, `key`, value").
		Where("`key` = 'payroll_lock_password' AND deleted_at IS NULL").
		Take(&row).Error

	has := row.ID > 0 && row.Value != nil && *row.Value != ""
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{"has_password": has}})
}

func (h *handler) updatePayrollLockPassword(w http.ResponseWriter, r *http.Request) {
	body, err := decodeConfigBody(r)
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

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan password.")
		return
	}
	user := auth.UserFrom(r.Context())
	if err := h.upsertSystemSetting("payroll", "payroll_lock_password", string(hash), "string", user.ID, dbNow()); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan password.")
		return
	}
	httpx.OK(w, "Password unlock payroll berhasil disimpan.")
}

func (h *handler) upsertSystemSetting(group, key, value, typ string, userID int64, now string) error {
	var existing struct {
		ID int64 `gorm:"column:id"`
	}
	_ = h.deps.DB.Table("system_settings").
		Select("id").
		Where("`key` = ?", key).
		Take(&existing).Error

	if existing.ID > 0 {
		return h.deps.DB.Exec("UPDATE system_settings SET `group` = ?, value = ?, type = ?, deleted_at = NULL, updated_by = ?, updated_at = ? WHERE id = ?",
			group, value, typ, userID, now, existing.ID).Error
	}
	return h.deps.DB.Exec(`INSERT INTO system_settings
		(uuid, scope_type, version, `+"`group`"+`, `+"`key`"+`, value, type, created_by, updated_by, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, ?, ?, ?, ?, ?, ?)`,
		newConfigUUID(), group, key, value, typ, userID, userID, now, now).Error
}
