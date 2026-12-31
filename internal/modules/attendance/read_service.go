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
	HariKerja     float64
}

// PreparesBetween returns one prepare row per employee/date in the range.
func (s *ReadService) PreparesBetween(employeeID int64, start, end string) ([]PrepareRef, error) {
	out := []PrepareRef{}
	if employeeID <= 0 || start == "" || end == "" || end < start {
		return out, nil
	}
	var rows []struct {
		Date          string  `gorm:"column:date"`
		Status        string  `gorm:"column:status"`
		LM            int     `gorm:"column:lm"`
		LMCount       int     `gorm:"column:lm_count"`
		Overtime      int     `gorm:"column:overtime"`
		OvertimeCount int     `gorm:"column:overtime_count"`
		HariKerja     float64 `gorm:"column:hari_kerja"`
	}
	err := s.db.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') AS date, status,
			COALESCE(lm,0) AS lm, COALESCE(lm_count,0) AS lm_count,
			COALESCE(overtime,0) AS overtime, COALESCE(overtime_count,0) AS overtime_count,
			COALESCE(hari_kerja,0) AS hari_kerja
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
			HariKerja:     row.HariKerja,
		})
	}
	return out, nil
}

// HasRecords reports whether an employee has any attendance-derived row in the
// range. Employees uses it as a guard before movements/termination.
func (s *ReadService) HasRecords(employeeID int64, start, end string) (bool, error) {
	return domain.HasAttendanceRecords(s.db, employeeID, start, end)
}

// PrepareRow is the bulk attendance projection used by reports.
type PrepareRow struct {
	EmployeeID    int64
	Date          string
	Status        string
	LM            int
	LMCount       int
	Overtime      int
	OvertimeCount int
	LateMinutes   int
}

// PreparesRange returns attendance rows for a set of employees in a date range.
func (s *ReadService) PreparesRange(employeeIDs []int64, start, end string) ([]PrepareRow, error) {
	out := []PrepareRow{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID    int64  `gorm:"column:employee_id"`
		Date          string `gorm:"column:date"`
		Status        string `gorm:"column:status"`
		LM            int    `gorm:"column:lm"`
		LMCount       int    `gorm:"column:lm_count"`
		Overtime      int    `gorm:"column:overtime"`
		OvertimeCount int    `gorm:"column:overtime_count"`
		LateMinutes   int    `gorm:"column:late_minutes"`
	}
	err := s.db.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
			status, COALESCE(lm,0) AS lm, COALESCE(lm_count,0) AS lm_count,
			COALESCE(overtime,0) AS overtime, COALESCE(overtime_count,0) AS overtime_count,
			COALESCE(late_minutes,0) AS late_minutes
		FROM att_prepares
		WHERE deleted_at IS NULL AND employee_id IN ? AND date >= ? AND date <= ?`,
		employeeIDs, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, PrepareRow{
			EmployeeID: r.EmployeeID, Date: r.Date, Status: r.Status,
			LM: r.LM, LMCount: r.LMCount, Overtime: r.Overtime,
			OvertimeCount: r.OvertimeCount, LateMinutes: r.LateMinutes,
		})
	}
	return out, nil
}

// OvertimeRow is one employee_overtime row for reports.
type OvertimeRow struct {
	EmployeeID int64
	Date       string
	Lembur     float64
	UMCode     string
	Nominal    float64
	Insentif   float64
	Status     string
}

// OvertimeRange returns employee overtime inside a payroll period and date range.
func (s *ReadService) OvertimeRange(periodID int64, employeeIDs []int64, start, end string) ([]OvertimeRow, error) {
	out := []OvertimeRow{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Date       string  `gorm:"column:date"`
		Lembur     float64 `gorm:"column:lembur"`
		UMCode     *string `gorm:"column:um_code"`
		Nominal    float64 `gorm:"column:nominal"`
		Insentif   float64 `gorm:"column:insentif"`
		Status     *string `gorm:"column:status"`
	}
	err := s.db.Raw(`SELECT employee_id,
			DATE_FORMAT(date,'%Y-%m-%d') AS date,
			lembur, um_code, nominal, insentif,
			JSON_UNQUOTE(JSON_EXTRACT(komponen, '$.status')) AS status
		FROM employee_overtime
		WHERE deleted_at IS NULL AND pay_periode_id = ? AND employee_id IN ?
		  AND date >= ? AND date <= ?
		ORDER BY date ASC, id ASC`, periodID, employeeIDs, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, OvertimeRow{
			EmployeeID: r.EmployeeID, Date: r.Date, Lembur: r.Lembur,
			UMCode: derefStr(r.UMCode), Nominal: r.Nominal, Insentif: r.Insentif,
			Status: derefStr(r.Status),
		})
	}
	return out, nil
}

// OvertimeSum is the per-employee overtime total used by rekap gaji.
type OvertimeSum struct {
	Nominal  float64
	Insentif float64
}

// OvertimeSums aggregates overtime per employee for one payroll period.
func (s *ReadService) OvertimeSums(periodID int64, employeeIDs []int64) (map[int64]OvertimeSum, error) {
	out := map[int64]OvertimeSum{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Nominal    float64 `gorm:"column:total_nominal"`
		Insentif   float64 `gorm:"column:total_insentif"`
	}
	err := s.db.Raw(`SELECT employee_id,
			COALESCE(SUM(nominal),0) AS total_nominal,
			COALESCE(SUM(insentif),0) AS total_insentif
		FROM employee_overtime
		WHERE deleted_at IS NULL AND pay_periode_id = ? AND employee_id IN ?
		GROUP BY employee_id`, periodID, employeeIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.EmployeeID] = OvertimeSum{Nominal: r.Nominal, Insentif: r.Insentif}
	}
	return out, nil
}

// Summary is the attendance status summary for a range.
type Summary struct {
	Total  int
	Hadir  int
	Absent int
	Libur  int
	Off    int
	Cuti   int
}

func (s *ReadService) SummaryRange(start, end string) (Summary, error) {
	var row Summary
	err := s.db.Raw(`SELECT COUNT(*) AS total,
			COALESCE(SUM(CASE WHEN status IN ('hadir','lembur') THEN 1 ELSE 0 END),0) AS hadir,
			COALESCE(SUM(CASE WHEN status = 'absent' THEN 1 ELSE 0 END),0) AS absent,
			COALESCE(SUM(CASE WHEN status = 'libur' THEN 1 ELSE 0 END),0) AS libur,
			COALESCE(SUM(CASE WHEN status = 'off' THEN 1 ELSE 0 END),0) AS off,
			COALESCE(SUM(CASE WHEN status NOT IN ('hadir','lembur','absent','libur','off') THEN 1 ELSE 0 END),0) AS cuti
		FROM att_prepares WHERE deleted_at IS NULL AND date BETWEEN ? AND ?`, start, end).Scan(&row).Error
	return row, err
}

// Totals is the minute/count totals for a range.
type Totals struct {
	Overtime      int64
	OvertimeCount int64
	LM            int64
	LMCount       int64
	LateMinutes   int64
}

func (s *ReadService) TotalsRange(start, end string) (Totals, error) {
	var row Totals
	err := s.db.Raw(`SELECT COALESCE(SUM(overtime),0) AS overtime,
			COALESCE(SUM(overtime_count),0) AS overtime_count,
			COALESCE(SUM(lm),0) AS lm,
			COALESCE(SUM(lm_count),0) AS lm_count,
			COALESCE(SUM(late_minutes),0) AS late_minutes
		FROM att_prepares WHERE deleted_at IS NULL AND date BETWEEN ? AND ?`, start, end).Scan(&row).Error
	return row, err
}

type StatusCount struct {
	Status string
	Count  int
}

// StatusBreakdown returns non-core statuses (leave/permit codes) for a range.
func (s *ReadService) StatusBreakdown(start, end string) ([]StatusCount, error) {
	var rows []StatusCount
	err := s.db.Raw(`SELECT status, COUNT(*) AS count FROM att_prepares
		WHERE deleted_at IS NULL AND date BETWEEN ? AND ?
		  AND status NOT IN ('hadir','lembur','absent','libur','off')
		GROUP BY status ORDER BY count DESC LIMIT 10`, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

type TopOvertimeRow struct {
	EmployeeID int64
	Status     string
	Overtime   int
	Late       int
}

func (s *ReadService) TopOvertime(date string, limit int) ([]TopOvertimeRow, error) {
	if limit <= 0 {
		limit = 5
	}
	var rows []TopOvertimeRow
	err := s.db.Raw(`SELECT employee_id, status, overtime, COALESCE(late_minutes,0) AS late
		FROM att_prepares
		WHERE deleted_at IS NULL AND date = ? AND overtime > 0
		ORDER BY overtime DESC LIMIT ?`, date, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

type DayTrend struct {
	Date   string
	Total  int
	Hadir  int
	Absent int
	Cuti   int
}

func (s *ReadService) DailyTrend(start, end string) ([]DayTrend, error) {
	var rows []DayTrend
	err := s.db.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') AS date, COUNT(*) AS total,
			COALESCE(SUM(CASE WHEN status IN ('hadir','lembur') THEN 1 ELSE 0 END),0) AS hadir,
			COALESCE(SUM(CASE WHEN status = 'absent' THEN 1 ELSE 0 END),0) AS absent,
			COALESCE(SUM(CASE WHEN status NOT IN ('hadir','lembur','absent','libur','off') THEN 1 ELSE 0 END),0) AS cuti
		FROM att_prepares WHERE deleted_at IS NULL AND date BETWEEN ? AND ?
		GROUP BY date ORDER BY date ASC`, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

type MonthTrend struct {
	YM     string
	Total  int
	Hadir  int
	Absent int
	Cuti   int
}

func (s *ReadService) MonthlyTrend(start, end string) ([]MonthTrend, error) {
	var rows []MonthTrend
	err := s.db.Raw(`SELECT DATE_FORMAT(date,'%Y-%m') AS ym, COUNT(*) AS total,
			COALESCE(SUM(CASE WHEN status IN ('hadir','lembur') THEN 1 ELSE 0 END),0) AS hadir,
			COALESCE(SUM(CASE WHEN status = 'absent' THEN 1 ELSE 0 END),0) AS absent,
			COALESCE(SUM(CASE WHEN status NOT IN ('hadir','lembur','absent','libur','off') THEN 1 ELSE 0 END),0) AS cuti
		FROM att_prepares WHERE deleted_at IS NULL AND date BETWEEN ? AND ?
		GROUP BY ym ORDER BY ym ASC`, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
