package leave

import (
	"gorm.io/gorm"
)

type placement struct {
	EmployeeID     int64   `gorm:"column:employee_id"`
	WorkBaseID     *int64  `gorm:"column:work_base_id"`
	DepartmentID   *int64  `gorm:"column:department_id"`
	DepartmentName *string `gorm:"column:department_name"`
	PositionID     *int64  `gorm:"column:position_id"`
	PositionName   *string `gorm:"column:position_name"`
	EmploymentSt   *string `gorm:"column:employment_status"`
	StartDate      Date    `gorm:"column:start_date"`
	TenureStart    NDate   `gorm:"column:tenure_start_date"`
	EndDate        NDate   `gorm:"column:end_date"`
	ActualEnd      NDate   `gorm:"column:actual_end"`
}

// placementsFor returns the effective ("worked on") placement per employee on date.
func placementsFor(db *gorm.DB, employeeIDs []int64, on string) map[int64]placement {
	out := map[int64]placement{}
	if len(employeeIDs) == 0 {
		return out
	}
	if on == "" {
		on = today()
	}
	var rows []placement
	db.Table("employee_work_histories AS wh").
		Select(`wh.employee_id, wh.work_base_id, wh.department_id, d.name AS department_name,
			wh.position_id, p.name AS position_name, wh.employment_status,
			wh.start_date, wh.tenure_start_date, wh.end_date, wh.actual_end`).
		Joins("LEFT JOIN departments d ON d.id = wh.department_id").
		Joins("LEFT JOIN positions p ON p.id = wh.position_id").
		Where(`wh.employee_id IN ? AND wh.deleted_at IS NULL AND wh.start_date <= ?
			AND ((wh.actual_end IS NOT NULL AND wh.actual_end >= ?)
				OR (wh.actual_end IS NULL AND (wh.end_date IS NULL OR wh.end_date >= ?)))`,
			employeeIDs, on, on, on).
		Order("wh.start_date DESC").Scan(&rows)
	for _, row := range rows {
		if _, seen := out[row.EmployeeID]; !seen {
			out[row.EmployeeID] = row
		}
	}
	return out
}

func applyPlacement(employees []Employee, placements map[int64]placement) {
	for i := range employees {
		p, ok := placements[employees[i].ID]
		if !ok {
			continue
		}
		if p.DepartmentID != nil {
			name := ""
			if p.DepartmentName != nil {
				name = *p.DepartmentName
			}
			employees[i].Department = &Named{ID: *p.DepartmentID, Name: name}
		}
		if p.PositionID != nil {
			name := ""
			if p.PositionName != nil {
				name = *p.PositionName
			}
			employees[i].Position = &Named{ID: *p.PositionID, Name: name}
		}
		if p.TenureStart.Valid {
			employees[i].JoinDate = p.TenureStart
		} else if !p.StartDate.Time.IsZero() {
			employees[i].JoinDate = NDate{Time: p.StartDate.Time, Valid: true}
		}
	}
}

func loadEmployee(db *gorm.DB, id int64, on string) *Employee {
	var emp Employee
	if err := db.Table("employees").Where("id = ? AND deleted_at IS NULL", id).Take(&emp).Error; err != nil {
		return nil
	}
	people := []Employee{emp}
	applyPlacement(people, placementsFor(db, []int64{id}, on))
	return &people[0]
}

// employeeInWorkBase reports whether the employee has a placement in the work
// base that overlaps the given date. Handlers use it to keep writes inside the
// work base the page is holding.
func employeeInWorkBase(db *gorm.DB, employeeID, workBaseID int64, on string) bool {
	var count int64
	db.Table("employee_work_histories").
		Where(`employee_id = ? AND work_base_id = ? AND deleted_at IS NULL AND start_date <= ?
			AND ((actual_end IS NOT NULL AND actual_end >= ?)
				OR (actual_end IS NULL AND (end_date IS NULL OR end_date >= ?)))`,
			employeeID, workBaseID, on, on, on).
		Count(&count)
	return count > 0
}

// joinDateFor returns tenure_start_date ?? placement start_date.
func joinDateFor(p placement) NDate {
	if p.TenureStart.Valid {
		return p.TenureStart
	}
	if !p.StartDate.Time.IsZero() {
		return NDate{Time: p.StartDate.Time, Valid: true}
	}
	return NDate{}
}
