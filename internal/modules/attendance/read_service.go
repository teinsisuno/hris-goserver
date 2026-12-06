package attendance

import (
	"gorm.io/gorm"

	"hris/internal/domain"
)

// ReadService is the Attendance module's read contract for other packages.
// Other modules must use it instead of querying attendance tables directly.
type ReadService struct {
	db *gorm.DB
}

func NewReadService(db *gorm.DB) *ReadService { return &ReadService{db: db} }

// PrepareRef is the per-day attendance projection Payroll needs for the
// on-the-fly salary calculation.
type PrepareRef struct {
	EmployeeID    int64
	Date          string
	Status        string
	LM            int
	LMCount       int
	Overtime      int
	OvertimeCount int
}

// PreparesBetween returns one prepare row per employee/date in the range.
func (s *ReadService) PreparesBetween(employeeID int64, start, end string) ([]PrepareRef, error) {
	out := []PrepareRef{}
	if employeeID <= 0 || start == "" || end == "" || end < start {
		return out, nil
	}
	var rows []struct {
		Date          string `gorm:"column:date"`
		Status        string `gorm:"column:status"`
		LM            int    `gorm:"column:lm"`
		LMCount       int    `gorm:"column:lm_count"`
		Overtime      int    `gorm:"column:overtime"`
		OvertimeCount int    `gorm:"column:overtime_count"`
	}
	err := s.db.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') AS date, status,
			COALESCE(lm,0) AS lm, COALESCE(lm_count,0) AS lm_count,
			COALESCE(overtime,0) AS overtime, COALESCE(overtime_count,0) AS overtime_count
		FROM att_prepares
		WHERE employee_id = ? AND deleted_at IS NULL AND date BETWEEN ? AND ?
		ORDER BY date`, employeeID, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out = append(out, PrepareRef{
			EmployeeID:    employeeID,
			Date:          row.Date,
			Status:        row.Status,
			LM:            row.LM,
			LMCount:       row.LMCount,
			Overtime:      row.Overtime,
			OvertimeCount: row.OvertimeCount,
		})
	}
	return out, nil
}

// HasRecords reports whether an employee has any attendance-derived row in the
// range. Employees uses it as a guard before movements/termination.
func (s *ReadService) HasRecords(employeeID int64, start, end string) (bool, error) {
	return domain.HasAttendanceRecords(s.db, employeeID, start, end)
}
