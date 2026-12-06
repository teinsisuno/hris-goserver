package domain

import "gorm.io/gorm"

// HasAttendanceRecords reports whether an employee has any attendance-derived
// row in the range. It lives in domain so Employee can use it without
// importing the Attendance module (which would create a cycle through
// Schedule/Employeedata/Employee).
func HasAttendanceRecords(db *gorm.DB, employeeID int64, start, end string) (bool, error) {
	if employeeID <= 0 || start == "" || end == "" {
		return false, nil
	}
	var count int64
	err := db.Raw(`SELECT
			(SELECT COUNT(*) FROM att_prepares WHERE employee_id = ? AND deleted_at IS NULL AND date BETWEEN ? AND ?)
		  + (SELECT COUNT(*) FROM att_manual_detect WHERE employee_id = ? AND date BETWEEN ? AND ?)
		  + (SELECT COUNT(*) FROM att_records WHERE employee_id = ? AND deleted_at IS NULL AND tanggal_transaksi BETWEEN ? AND ?)
		  + (SELECT COUNT(*) FROM att_consecutive_days WHERE employee_id = ? AND deleted_at IS NULL AND start_date <= ? AND end_date >= ?)`,
		employeeID, start, end,
		employeeID, start, end,
		employeeID, start, end,
		employeeID, end, start).Scan(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}
