// Package domain holds read helpers shared by more than one module.
// Keep queries here limited to stable, cross-module concepts (period,
// period membership, employee placement). Module-specific logic stays in
// its own package.
package domain

import (
	"gorm.io/gorm"
)

type Period struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	PeriodYear  int    `json:"period_year"`
	PeriodMonth int    `json:"period_month"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	Status      string `json:"status"`
}

func GetPeriod(db *gorm.DB, id int64) (*Period, error) {
	var p Period
	err := db.Table("pay_periods").
		Select("id, name, period_year, period_month, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, status").
		Where("id = ? AND deleted_at IS NULL", id).Take(&p).Error
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// PeriodMembers returns employee ids marked as "Karyawan Periode" for a pay
// period, optionally restricted to one work base. It is the S15 gate used by
// payroll, attendance and reports.
func PeriodMembers(db *gorm.DB, periodID, workBaseID int64) []int64 {
	var ids []int64
	q := db.Table("employee_period_members").Where("pay_period_id = ?", periodID)
	if workBaseID > 0 {
		q = q.Where("work_base_id = ?", workBaseID)
	}
	q.Pluck("employee_id", &ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

// LatestInWorkBase returns employees whose most recent work-history row is in
// the given work base, including resigned employees (S15: the latest placement
// wins when no date range is supplied).
func LatestInWorkBase(db *gorm.DB, workBaseID int64) []int64 {
	var ids []int64
	db.Raw(`SELECT wh.employee_id FROM employee_work_histories wh
		JOIN (
			SELECT employee_id, MAX(start_date) AS max_start
			FROM employee_work_histories
			WHERE deleted_at IS NULL
			GROUP BY employee_id
		) latest ON latest.employee_id = wh.employee_id AND latest.max_start = wh.start_date
		WHERE wh.deleted_at IS NULL AND wh.work_base_id = ?`, workBaseID).Scan(&ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

// InWorkBasePeriod returns employees placed in a work base during the given
// period range (overlapping placement).
func InWorkBasePeriod(db *gorm.DB, workBaseID int64, start, end string) []int64 {
	var ids []int64
	db.Raw(`SELECT DISTINCT employee_id FROM employee_work_histories
		WHERE deleted_at IS NULL AND work_base_id = ?
		  AND start_date <= ?
		  AND (end_date IS NULL OR end_date >= ?)`, workBaseID, end, start).Scan(&ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

// SyncActivePeriod marks exactly the newest work period of an employee
// (greatest start_date/id) as active and every other period as inactive,
// regardless of end_date. It is the default applied when a period is created;
// manual switches go through the employees handler instead.
func SyncActivePeriod(tx *gorm.DB, employeeID int64) error {
	if err := tx.Exec(`UPDATE employee_work_histories SET periode_aktif = 0
		WHERE employee_id = ? AND deleted_at IS NULL AND periode_aktif <> 0`, employeeID).Error; err != nil {
		return err
	}
	return tx.Exec(`UPDATE employee_work_histories SET periode_aktif = 1
		WHERE employee_id = ? AND deleted_at IS NULL
		ORDER BY start_date DESC, id DESC LIMIT 1`, employeeID).Error
}

// ActivePlacement is the employee's current placement projection used by
// list views: department/position come from the latest work history row.
type ActivePlacement struct {
	EmployeeID     int64  `gorm:"column:employee_id" json:"employee_id"`
	WorkBaseID     *int64 `gorm:"column:work_base_id" json:"work_base_id"`
	DepartmentID   *int64 `gorm:"column:department_id" json:"department_id"`
	DepartmentName string `gorm:"column:department_name" json:"department_name"`
	PositionID     *int64 `gorm:"column:position_id" json:"position_id"`
	PositionName   string `gorm:"column:position_name" json:"position_name"`
	EmploymentSt   string `gorm:"column:employment_status" json:"employment_status"`
	StartDate      string `gorm:"column:start_date" json:"start_date"`
	EndDate        string `gorm:"column:end_date" json:"end_date"`
	ActualEnd      string `gorm:"column:actual_end" json:"actual_end"`
}

func ActivePlacements(db *gorm.DB, employeeIDs []int64) map[int64]ActivePlacement {
	out := map[int64]ActivePlacement{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []ActivePlacement
	db.Table("employee_work_histories wh").
		Select(`wh.employee_id, wh.work_base_id, wh.department_id, COALESCE(d.name,'') AS department_name,
			wh.position_id, COALESCE(p.name,'') AS position_name, wh.employment_status,
			DATE_FORMAT(wh.start_date,'%Y-%m-%d') AS start_date,
			COALESCE(DATE_FORMAT(wh.end_date,'%Y-%m-%d'),'') AS end_date,
			COALESCE(DATE_FORMAT(wh.actual_end,'%Y-%m-%d'),'') AS actual_end`).
		Joins("LEFT JOIN departments d ON d.id = wh.department_id").
		Joins("LEFT JOIN positions p ON p.id = wh.position_id").
		Where("wh.employee_id IN ? AND wh.deleted_at IS NULL", employeeIDs).
		Order("wh.start_date DESC").
		Scan(&rows)
	for _, row := range rows {
		if _, seen := out[row.EmployeeID]; !seen {
			out[row.EmployeeID] = row
		}
	}
	return out
}

// Profile holds identity fields that moved out of `employees`.
type Profile struct {
	EmployeeID      int64  `gorm:"column:employee_id" json:"employee_id"`
	Gender          string `gorm:"column:gender" json:"gender"`
	NPWP            string `gorm:"column:npwp" json:"npwp"`
	HasNPWP         bool   `gorm:"column:has_npwp" json:"has_npwp"`
	PTKP            string `gorm:"column:ptkp" json:"ptkp"`
	BankName        string `gorm:"column:bank_name" json:"bank_name"`
	BankAccountNo   string `gorm:"column:bank_account_number" json:"bank_account_number"`
	BankAccountName string `gorm:"column:bank_account_name" json:"bank_account_name"`
	Email           string `gorm:"column:email" json:"email"`
	Phone           string `gorm:"column:phone" json:"phone"`
	Address         string `gorm:"column:address" json:"address"`
}

func Profiles(db *gorm.DB, employeeIDs []int64) map[int64]Profile {
	out := map[int64]Profile{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []Profile
	db.Table("employee_profiles").
		Select(`employee_id, COALESCE(gender,'') AS gender, COALESCE(npwp,'') AS npwp,
			COALESCE(has_npwp,0) AS has_npwp, COALESCE(ptkp,'') AS ptkp,
			COALESCE(bank_name,'') AS bank_name, COALESCE(bank_account_number,'') AS bank_account_number,
			COALESCE(bank_account_name,'') AS bank_account_name, COALESCE(email,'') AS email,
			COALESCE(phone,'') AS phone, COALESCE(address,'') AS address`).
		Where("employee_id IN ? AND deleted_at IS NULL", employeeIDs).
		Scan(&rows)
	for _, row := range rows {
		out[row.EmployeeID] = row
	}
	return out
}
