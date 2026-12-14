package domain

import (
	"database/sql"
	"strings"

	"gorm.io/gorm"
)

// PeriodEmployeeRow is one employee active in a pay period, carrying the work
// history row that is selected for display.
type PeriodEmployeeRow struct {
	EmployeeID      int64          `gorm:"column:employee_id"`
	EmployeeCode    string         `gorm:"column:employee_code"`
	NIP             sql.NullString `gorm:"column:nip"`
	Name            string         `gorm:"column:name"`
	ContractType    sql.NullString `gorm:"column:contract_type"`
	StartDate       sql.NullString `gorm:"column:start_date"`
	EndDate         sql.NullString `gorm:"column:end_date"`
	TenureStartDate sql.NullString `gorm:"column:tenure_start_date"`
	WorkBaseID      sql.NullInt64  `gorm:"column:work_base_id"`
}

// PeriodMemberRow is one "Karyawan Periode" member.
type PeriodMemberRow struct {
	EmployeeID   int64          `gorm:"column:employee_id"`
	EmployeeCode string         `gorm:"column:employee_code"`
	NIP          sql.NullString `gorm:"column:nip"`
	Name         string         `gorm:"column:name"`
}

// ActiveInPeriodPredicate returns the canonical EXISTS predicate over
// employee_work_histories for "active in period". employeeColumn is the
// caller's employee id column (for example "employees.id"). workBaseID may be
// zero to ignore the work base.
func ActiveInPeriodPredicate(employeeColumn, start, end string, workBaseID int64) (string, []any) {
	sub := []string{
		"wh.employee_id = " + employeeColumn,
		"wh.deleted_at IS NULL",
		"wh.start_date <= ?",
		"(COALESCE(wh.actual_end, wh.end_date) IS NULL OR COALESCE(wh.actual_end, wh.end_date) >= DATE_ADD(?, INTERVAL 1 DAY))",
	}
	args := []any{end, start}
	if workBaseID > 0 {
		sub = append(sub, "wh.work_base_id = ?")
		args = append(args, workBaseID)
	}
	return "EXISTS (SELECT 1 FROM employee_work_histories wh WHERE " + strings.Join(sub, " AND ") + ")", args
}

// ActiveEmployeesInPeriod is the canonical "active in period" formula.
//
// An employee is active when at least one work history row overlaps the
// period: start_date <= period end and (actual_end/end_date is NULL or
// >= period start + 1 day). The +1 day means an employee who leaves on the
// period start date is not counted, while one who leaves the next day is.
//
// The row displayed is the latest overlapping row in the selected work base.
//
// Tenure is empty for contract_type 'harian_lepas'; otherwise it falls back
// from tenure_start_date to start_date. The formula never looks at
// employee_work_histories.periode_aktif.
func ActiveEmployeesInPeriod(db *gorm.DB, start, end string, workBaseID int64) ([]PeriodEmployeeRow, error) {
	rows := []PeriodEmployeeRow{}
	err := db.Raw(`
		SELECT e.id AS employee_id, e.employee_code, e.nip, e.name,
		       wh.contract_type,
		       DATE_FORMAT(wh.start_date,'%Y-%m-%d') AS start_date,
		       DATE_FORMAT(COALESCE(wh.actual_end, wh.end_date),'%Y-%m-%d') AS end_date,
		       CASE WHEN wh.contract_type = 'harian_lepas' THEN NULL
		            ELSE DATE_FORMAT(COALESCE(wh.tenure_start_date, wh.start_date),'%Y-%m-%d') END
		         AS tenure_start_date,
		       wh.work_base_id
		FROM employees e
		JOIN employee_work_histories wh
		  ON wh.employee_id = e.id
		 AND wh.deleted_at IS NULL
		 AND wh.work_base_id = ?
		 AND wh.start_date <= ?
		 AND (COALESCE(wh.actual_end, wh.end_date) IS NULL
		      OR COALESCE(wh.actual_end, wh.end_date) >= DATE_ADD(?, INTERVAL 1 DAY))
		WHERE e.deleted_at IS NULL
		  AND NOT EXISTS (
		    SELECT 1 FROM employee_work_histories later
		    WHERE later.employee_id = wh.employee_id
		      AND later.deleted_at IS NULL
		      AND later.work_base_id = wh.work_base_id
		      AND later.start_date <= ?
		      AND (COALESCE(later.actual_end, later.end_date) IS NULL
		           OR COALESCE(later.actual_end, later.end_date) >= DATE_ADD(?, INTERVAL 1 DAY))
		      AND (later.start_date > wh.start_date
		           OR (later.start_date = wh.start_date AND later.id > wh.id))
		  )
		ORDER BY e.no_urut, e.name`, workBaseID, end, start, end, start).Scan(&rows).Error
	return rows, err
}

// PeriodMembersForWorkBase returns the "Karyawan Periode" members of one pay
// period and work base. Membership rows with work_base_id NULL are excluded:
// the page is always scoped to a concrete work base.
func PeriodMembersForWorkBase(db *gorm.DB, periodID, workBaseID int64) ([]PeriodMemberRow, error) {
	rows := []PeriodMemberRow{}
	err := db.Raw(`
		SELECT e.id AS employee_id, e.employee_code, e.nip, e.name
		FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		WHERE m.pay_period_id = ? AND m.work_base_id = ?
		ORDER BY e.no_urut, e.name`, periodID, workBaseID).Scan(&rows).Error
	return rows, err
}
