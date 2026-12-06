package domain

import (
	"errors"

	"gorm.io/gorm"
)

// PeriodLocked reports whether any payroll record for the period (optionally
// restricted to a work base and employee set) is locked. Attendance uses it as
// a mutation guard without importing the Payroll module.
func PeriodLocked(db *gorm.DB, periodID, workBaseID int64, employeeIDs []int64) (bool, error) {
	if periodID <= 0 {
		return false, nil
	}
	q := db.Table("pay_records").
		Where("pay_period_id = ? AND deleted_at IS NULL AND status = ?", periodID, "locked")
	if workBaseID > 0 {
		q = q.Where("employee_id IN (?)",
			db.Table("employee_period_members").
				Select("employee_id").
				Where("pay_period_id = ? AND work_base_id = ?", periodID, workBaseID))
	}
	if len(employeeIDs) > 0 {
		q = q.Where("employee_id IN ?", employeeIDs)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// FixedWorkingDay returns the payroll fixed working-day setting and whether a
// row exists. Callers keep their own fallback when ok is false.
func FixedWorkingDay(db *gorm.DB) (int, bool, error) {
	var row struct {
		Value *int64 `gorm:"column:fixed_working_day"`
	}
	err := db.Table("system_settings").
		Select("fixed_working_day").
		Where("`key` = ? AND deleted_at IS NULL", "payroll_config").
		Order("id").Limit(1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if row.Value == nil {
		return 0, false, nil
	}
	return int(*row.Value), true, nil
}
