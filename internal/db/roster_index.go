package db

import "gorm.io/gorm"

// RosterUniqueIndexPresent melaporkan apakah unique index
// sch_employee_shift_rosters_unique (employee_id, date) sudah terpasang.
func RosterUniqueIndexPresent(gdb *gorm.DB) (bool, error) {
	var n int64
	err := gdb.Raw(`SELECT COUNT(*) FROM information_schema.statistics
		WHERE table_schema = DATABASE()
		  AND table_name = 'sch_employee_shift_rosters'
		  AND index_name = 'sch_employee_shift_rosters_unique'`).Scan(&n).Error
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
