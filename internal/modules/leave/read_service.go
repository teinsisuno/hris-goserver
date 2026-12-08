package leave

import (
	"strings"

	"gorm.io/gorm"
)

// ReadService is the Leave module's read contract for other packages.
// Other modules must use it instead of querying the leave tables directly.
type ReadService struct {
	db *gorm.DB
}

func NewReadService(db *gorm.DB) *ReadService { return &ReadService{db: db} }

type ApprovedDay struct {
	EmployeeID     int64
	Date           string
	Code           string
	Category       string
	Portion        float64
	LeaveRequestID int64
}

type TypeRef struct {
	ID          int64
	Code        string
	Name        string
	Category    string
	BalanceType string
	IsPaid      bool
}

// ApprovedDaysInRange returns the approved leave days (one row per employee
// and date) inside a range.
func (s *ReadService) ApprovedDaysInRange(employeeIDs []int64, start, end string) ([]ApprovedDay, error) {
	if len(employeeIDs) == 0 {
		return []ApprovedDay{}, nil
	}
	return s.approvedDays(employeeIDs, start, end)
}

// ApprovedDaysInRangeAll returns approved leave days for every employee in the
// range. It is used by attendance manual sync, which scopes employees later.
func (s *ReadService) ApprovedDaysInRangeAll(start, end string) ([]ApprovedDay, error) {
	return s.approvedDays(nil, start, end)
}

func (s *ReadService) approvedDays(employeeIDs []int64, start, end string) ([]ApprovedDay, error) {
	out := []ApprovedDay{}
	var rows []struct {
		EmployeeID     int64   `gorm:"column:employee_id"`
		Date           string  `gorm:"column:date"`
		Code           string  `gorm:"column:code"`
		Category       string  `gorm:"column:category"`
		Portion        float64 `gorm:"column:portion"`
		LeaveRequestID int64   `gorm:"column:leave_request_id"`
	}
	q := `SELECT d.employee_id, DATE_FORMAT(d.date,'%Y-%m-%d') AS date,
			LOWER(lt.code) AS code, lt.category, d.portion, d.leave_request_id
		FROM leave_request_days d
		JOIN leave_requests r ON r.id = d.leave_request_id AND r.deleted_at IS NULL
		JOIN leave_types lt ON lt.id = r.leave_type_id
		WHERE d.date >= ? AND d.date <= ?
		  AND r.status = 'approved' AND r.deleted_at IS NULL`
	args := []any{start, end}
	if len(employeeIDs) > 0 {
		q += " AND d.employee_id IN ?"
		args = append(args, employeeIDs)
	}
	q += " ORDER BY d.employee_id, d.date"
	err := s.db.Raw(q, args...).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out = append(out, ApprovedDay{
			EmployeeID:     row.EmployeeID,
			Date:           row.Date,
			Code:           row.Code,
			Category:       row.Category,
			Portion:        round2(row.Portion),
			LeaveRequestID: row.LeaveRequestID,
		})
	}
	return out, nil
}

// ApprovedPermit answers whether an employee has an approved request of the
// given code covering the date.
func (s *ReadService) ApprovedPermit(employeeID int64, date, code string) (bool, error) {
	var count int64
	err := s.db.Raw(`SELECT COUNT(*) FROM leave_requests r
		JOIN leave_types lt ON lt.id = r.leave_type_id
		WHERE r.employee_id = ? AND r.status = 'approved' AND r.deleted_at IS NULL
		  AND r.start_date <= ? AND r.end_date >= ? AND UPPER(lt.code) = ?`,
		employeeID, date, date, strings.ToUpper(code)).Scan(&count).Error
	return count > 0, err
}

// Types returns the leave type reference list used by attendance imports.
func (s *ReadService) Types() ([]TypeRef, error) {
	var rows []TypeRef
	err := s.db.Table("leave_types").
		Select("id, code, name, category, balance_type, is_paid").
		Where("deleted_at IS NULL").Order("sort_order, name").Scan(&rows).Error
	return rows, err
}

func (s *ReadService) TypeByCode(code string) (*TypeRef, error) {
	var row TypeRef
	err := s.db.Table("leave_types").
		Select("id, code, name, category, balance_type, is_paid").
		Where("UPPER(code) = ? AND deleted_at IS NULL", strings.ToUpper(code)).Take(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// PeriodByID returns one leave period by primary key.
func (s *ReadService) PeriodByID(id int64) (*LeavePeriod, error) {
	var period LeavePeriod
	err := s.db.Table("leave_periods").
		Where("id = ? AND deleted_at IS NULL", id).Take(&period).Error
	if err != nil {
		return nil, err
	}
	return &period, nil
}

func (s *ReadService) ActivePeriod() (*LeavePeriod, error) {
	var period LeavePeriod
	err := s.db.Table("leave_periods").
		Where("status = ? AND deleted_at IS NULL", "active").
		Order("start_date DESC").Limit(1).Take(&period).Error
	if err != nil {
		return nil, err
	}
	return &period, nil
}

// Periods returns every leave period newest first. Report/options uses it
// instead of querying leave_periods directly.
func (s *ReadService) Periods() ([]LeavePeriod, error) {
	var periods []LeavePeriod
	err := s.db.Table("leave_periods").
		Where("deleted_at IS NULL").
		Order("start_date DESC, id DESC").
		Find(&periods).Error
	if err != nil {
		return nil, err
	}
	if periods == nil {
		periods = []LeavePeriod{}
	}
	return periods, nil
}

func (s *ReadService) PeriodForDate(date string) (*LeavePeriod, error) {
	var period LeavePeriod
	err := s.db.Table("leave_periods").
		Where("deleted_at IS NULL AND start_date <= ? AND end_date >= ?", date, date).
		Order("start_date DESC").Limit(1).Take(&period).Error
	if err != nil {
		return nil, err
	}
	return &period, nil
}

// PeriodForRange returns the newest leave period overlapping a range.
func (s *ReadService) PeriodForRange(start, end string) (*LeavePeriod, error) {
	var period LeavePeriod
	err := s.db.Table("leave_periods").
		Where("deleted_at IS NULL AND start_date <= ? AND end_date >= ?", end, start).
		Order("start_date DESC").Limit(1).Take(&period).Error
	if err != nil {
		return nil, err
	}
	return &period, nil
}

// Balance returns the quota balance. Only decrement types have a balance.
func (s *ReadService) Balance(employeeID, typeID, periodID int64) (float64, error) {
	var row struct {
		Total *float64 `gorm:"column:total"`
	}
	err := s.db.Table("employee_leaves el").
		Select("SUM(el.amount) AS total").
		Joins(balanceScope).
		Where("el.employee_id = ? AND el.leave_type_id = ? AND el.leave_period_id = ? AND el.deleted_at IS NULL",
			employeeID, typeID, periodID).Take(&row).Error
	if err != nil {
		return 0, err
	}
	if row.Total == nil {
		return 0, nil
	}
	return round2(*row.Total), nil
}

func (s *ReadService) BalancesForPeriod(periodID int64, employeeIDs []int64) (map[int64]float64, error) {
	out := map[int64]float64{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Total      float64 `gorm:"column:total"`
	}
	err := s.db.Table("employee_leaves el").
		Select("el.employee_id, SUM(el.amount) AS total").
		Joins(balanceScope).
		Where("el.leave_period_id = ? AND el.employee_id IN ? AND el.deleted_at IS NULL",
			periodID, employeeIDs).
		Group("el.employee_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.EmployeeID] = round2(row.Total)
	}
	return out, nil
}

// BalancesForType returns one type's quota balance per employee.
func (s *ReadService) BalancesForType(periodID, typeID int64, employeeIDs []int64) (map[int64]float64, error) {
	out := map[int64]float64{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Total      float64 `gorm:"column:total"`
	}
	err := s.db.Table("employee_leaves el").
		Select("el.employee_id, SUM(el.amount) AS total").
		Joins(balanceScope).
		Where("el.leave_period_id = ? AND el.leave_type_id = ? AND el.employee_id IN ? AND el.deleted_at IS NULL",
			periodID, typeID, employeeIDs).
		Group("el.employee_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.EmployeeID] = round2(row.Total)
	}
	return out, nil
}

// UnpaidLeaveDays counts approved unpaid-leave days inside a segment. Days
// outside the segment are clamped, and each calendar day counts once.
func (s *ReadService) UnpaidLeaveDays(employeeID int64, start, end string) (int, error) {
	var rows []struct {
		Start string `gorm:"column:start_date"`
		End   string `gorm:"column:end_date"`
	}
	err := s.db.Raw(`SELECT DATE_FORMAT(r.start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(r.end_date,'%Y-%m-%d') AS end_date
		FROM leave_requests r
		JOIN leave_types lt ON lt.id = r.leave_type_id
		WHERE r.employee_id = ? AND r.deleted_at IS NULL AND r.status = 'approved' AND lt.is_paid = 0
		  AND r.start_date <= ? AND r.end_date >= ?`, employeeID, end, start).Scan(&rows).Error
	if err != nil {
		return 0, err
	}
	total := 0
	for _, row := range rows {
		from, to := row.Start, row.End
		if from < start {
			from = start
		}
		if to > end {
			to = end
		}
		if to < from {
			continue
		}
		total += daysInclusive(from, to)
	}
	return total, nil
}

func daysInclusive(start, end string) int {
	s, sok := parseDate(start)
	e, eok := parseDate(end)
	if !sok || !eok || e.Before(s) {
		return 0
	}
	return int(e.Sub(s).Hours()/24) + 1
}
