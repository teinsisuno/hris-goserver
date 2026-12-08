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
		Order("start_date DESC, id DESC").Limit(1).Take(&period).Error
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

type PendingRequest struct {
	ID           int64
	EmployeeName string
	Department   string
	LeaveType    string
	StartDate    string
	EndDate      string
	Days         float64
	Status       string
	CreatedAt    string
}

// PendingRequests is the dashboard "leave menunggu" list.
func (s *ReadService) PendingRequests(limit int) ([]PendingRequest, error) {
	if limit <= 0 {
		limit = 10
	}
	var rows []PendingRequest
	err := s.db.Raw(`SELECT lr.id, COALESCE(e.name,'-') AS employee_name,
			COALESCE(d.name,'-') AS department, COALESCE(lt.name,'-') AS leave_type,
			DATE_FORMAT(lr.start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(lr.end_date,'%Y-%m-%d') AS end_date,
			lr.days_requested AS days, lr.status,
			DATE_FORMAT(lr.created_at,'%Y-%m-%d %H:%i:%s') AS created_at
		FROM leave_requests lr
		JOIN employees e ON e.id = lr.employee_id
		LEFT JOIN employee_work_histories wh ON wh.id = (
			SELECT wh2.id FROM employee_work_histories wh2
			WHERE wh2.employee_id = e.id AND wh2.deleted_at IS NULL
			ORDER BY wh2.start_date DESC, wh2.id DESC LIMIT 1)
		LEFT JOIN departments d ON d.id = wh.department_id
		LEFT JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.status = 'pending' AND lr.deleted_at IS NULL
		ORDER BY lr.created_at DESC, lr.id DESC LIMIT ?`, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// CountByTypeCodeThisMonth counts requests whose end_date falls in the month.
func (s *ReadService) CountByTypeCodeThisMonth(code string, year, month int) (int, error) {
	var n int
	err := s.db.Raw(`SELECT COUNT(*) FROM leave_requests lr
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lt.code = ? AND lr.deleted_at IS NULL
		  AND YEAR(lr.end_date) = ? AND MONTH(lr.end_date) = ?`, code, year, month).Scan(&n).Error
	return n, err
}

// ───────────────────────── report reads ─────────────────────────

type RequestFilter struct {
	LeaveTypeID int64
	Status      string
	EmployeeIDs []int64
}

type RequestRow struct {
	ID            int64
	EmployeeID    int64
	EmployeeName  string
	NIP           string
	LeaveTypeID   int64
	TypeName      string
	Status        string
	StartDate     string
	EndDate       string
	DaysRequested float64
	DaysCalendar  float64
}

// RequestsForPeriod returns leave requests for one period with employee and
// type names, filtered by type/status/employees when given.
func (s *ReadService) RequestsForPeriod(periodID int64, f RequestFilter) ([]RequestRow, error) {
	q := `SELECT lr.id, lr.employee_id, COALESCE(e.name,'-') AS employee_name,
			COALESCE(e.nip,'') AS nip, lr.leave_type_id, COALESCE(lt.name,'-') AS type_name,
			lr.status,
			DATE_FORMAT(lr.start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(lr.end_date,'%Y-%m-%d') AS end_date,
			lr.days_requested, lr.days_calendar
		FROM leave_requests lr
		JOIN employees e ON e.id = lr.employee_id
		LEFT JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.deleted_at IS NULL AND lr.leave_period_id = ?`
	args := []any{periodID}
	if f.LeaveTypeID > 0 {
		q += " AND lr.leave_type_id = ?"
		args = append(args, f.LeaveTypeID)
	}
	if f.Status != "" {
		q += " AND lr.status = ?"
		args = append(args, f.Status)
	}
	if len(f.EmployeeIDs) > 0 {
		q += " AND lr.employee_id IN ?"
		args = append(args, f.EmployeeIDs)
	}
	q += " ORDER BY lr.start_date ASC, lr.id ASC"

	var rows []RequestRow
	if err := s.db.Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []RequestRow{}
	}
	return rows, nil
}

type RequestDay struct {
	RequestID int64
	Date      string
}

func (s *ReadService) RequestDays(requestIDs []int64) ([]RequestDay, error) {
	out := []RequestDay{}
	if len(requestIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		RequestID int64  `gorm:"column:leave_request_id"`
		Date      string `gorm:"column:date"`
	}
	err := s.db.Raw(`SELECT leave_request_id, DATE_FORMAT(date,'%Y-%m-%d') AS date
		FROM leave_request_days WHERE leave_request_id IN ?`, requestIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, RequestDay{RequestID: r.RequestID, Date: r.Date})
	}
	return out, nil
}

type PaidLeaveDay struct {
	EmployeeID int64
	StartDate  string
	EndDate    string
	IsPaid     bool
}

// PaidLeaveDays returns approved leave ranges with their paid flag.
func (s *ReadService) PaidLeaveDays(periodID int64) ([]PaidLeaveDay, error) {
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		StartDate  string `gorm:"column:start_date"`
		EndDate    string `gorm:"column:end_date"`
		IsPaid     bool   `gorm:"column:is_paid"`
	}
	err := s.db.Raw(`SELECT lr.employee_id,
			DATE_FORMAT(lr.start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(lr.end_date,'%Y-%m-%d') AS end_date,
			COALESCE(lt.is_paid,0) AS is_paid
		FROM leave_requests lr
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.deleted_at IS NULL AND lr.leave_period_id = ? AND lr.status = 'approved'`,
		periodID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]PaidLeaveDay, 0, len(rows))
	for _, r := range rows {
		out = append(out, PaidLeaveDay{EmployeeID: r.EmployeeID, StartDate: r.StartDate, EndDate: r.EndDate, IsPaid: r.IsPaid})
	}
	return out, nil
}

// EmployeeLeaveHolders returns employees that have a quota row in the period.
func (s *ReadService) EmployeeLeaveHolders(periodID int64) ([]int64, error) {
	var ids []int64
	err := s.db.Raw(`SELECT DISTINCT employee_id FROM employee_leaves
		WHERE deleted_at IS NULL AND leave_period_id = ?`, periodID).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

type LeaveBalance struct {
	EmployeeID  int64
	LeaveTypeID int64
	Total       float64
}

func (s *ReadService) LeaveBalances(periodID int64) ([]LeaveBalance, error) {
	var rows []LeaveBalance
	err := s.db.Raw(`SELECT employee_id, leave_type_id, COALESCE(SUM(amount),0) AS total
		FROM employee_leaves WHERE deleted_at IS NULL AND leave_period_id = ?
		GROUP BY employee_id, leave_type_id`, periodID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *ReadService) RequestSums(periodID int64, status string) ([]LeaveBalance, error) {
	var rows []LeaveBalance
	err := s.db.Raw(`SELECT employee_id, leave_type_id, COALESCE(SUM(days_requested),0) AS total
		FROM leave_requests WHERE deleted_at IS NULL AND leave_period_id = ? AND status = ?
		GROUP BY employee_id, leave_type_id`, periodID, status).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

type TypeEntitlement struct {
	ID              int64
	Code            string
	Name            string
	EntitlementDays float64
}

// TypeEntitlements returns leave types with their latest active policy days.
func (s *ReadService) TypeEntitlements(leaveTypeID int64) ([]TypeEntitlement, error) {
	q := `SELECT lt.id, lt.code, lt.name,
			COALESCE((SELECT lp2.entitlement_days FROM leave_policies lp2
				WHERE lp2.leave_type_id = lt.id AND lp2.deleted_at IS NULL AND lp2.is_active = 1
				ORDER BY lp2.effective_date DESC, lp2.id DESC LIMIT 1),0) AS entitlement_days
		FROM leave_types lt WHERE lt.deleted_at IS NULL`
	args := []any{}
	if leaveTypeID > 0 {
		q += " AND lt.id = ?"
		args = append(args, leaveTypeID)
	}
	q += " ORDER BY lt.sort_order ASC, lt.id ASC"
	var rows []TypeEntitlement
	if err := s.db.Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
