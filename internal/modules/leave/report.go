package leave

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

// RecapFilter narrows the leave recap report.
type RecapFilter struct {
	PeriodID     int64
	WorkBaseID   *int64
	DepartmentID *int64
	Search       string
	Category     string
	StartDate    string
	EndDate      string
}

type RecapCodeTotal struct {
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	IsPaid   bool    `json:"is_paid"`
	Days     float64 `json:"days"`
	Requests int     `json:"requests"`
}

type RecapEmployee struct {
	EmployeeID     int64                     `json:"employee_id"`
	Nip            *string                   `json:"nip"`
	Name           string                    `json:"name"`
	DepartmentName string                    `json:"department_name"`
	JoinDate       string                    `json:"join_date"`
	ServiceMonths  int                       `json:"service_months"`
	Entitlement    float64                   `json:"entitlement"`
	Used           float64                   `json:"used"`
	Pending        float64                   `json:"pending"`
	Balance        float64                   `json:"balance"`
	Monthly        map[string]float64        `json:"monthly"`
	ByCode         map[string]RecapCodeTotal `json:"by_code"`
	PaidDays       float64                   `json:"paid_days"`
	UnpaidDays     float64                   `json:"unpaid_days"`
	TotalDays      float64                   `json:"total_days"`
	TotalRequests  int                       `json:"total_requests"`
}

type RecapTotals struct {
	Employees     int     `json:"employees"`
	Entitlement   float64 `json:"entitlement"`
	Used          float64 `json:"used"`
	Pending       float64 `json:"pending"`
	Balance       float64 `json:"balance"`
	PaidDays      float64 `json:"paid_days"`
	UnpaidDays    float64 `json:"unpaid_days"`
	TotalDays     float64 `json:"total_days"`
	TotalRequests int     `json:"total_requests"`
}

type RecapReport struct {
	Period     recapPeriod      `json:"period"`
	WorkBaseID *int64           `json:"work_base_id"`
	Category   string           `json:"category"`
	StartDate  string           `json:"start_date"`
	EndDate    string           `json:"end_date"`
	Months     []string         `json:"months"`
	Codes      []RecapCodeTotal `json:"codes"`
	Employees  []RecapEmployee  `json:"employees"`
	Totals     RecapTotals      `json:"totals"`
}

type recapPeriod struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Status    string `json:"status"`
}

type recapEmployeeRow struct {
	ID   int64   `gorm:"column:id"`
	Nip  *string `gorm:"column:nip"`
	Name string  `gorm:"column:name"`
}

type recapDayRow struct {
	EmployeeID  int64   `gorm:"column:employee_id"`
	LeaveTypeID int64   `gorm:"column:leave_type_id"`
	Code        string  `gorm:"column:code"`
	Name        string  `gorm:"column:name"`
	Category    string  `gorm:"column:category"`
	IsPaid      bool    `gorm:"column:is_paid"`
	RequestID   int64   `gorm:"column:request_id"`
	Date        string  `gorm:"column:date"`
	Portion     float64 `gorm:"column:portion"`
}

// BuildRecapReport aggregates approved leave days per employee, type and month.
func BuildRecapReport(db *gorm.DB, period *LeavePeriod, filter RecapFilter) (*RecapReport, error) {
	if period == nil {
		return nil, fmt.Errorf("Periode cuti tidak ditemukan.")
	}
	start, end := period.StartDate.Str(), period.EndDate.Str()
	if strings.TrimSpace(filter.StartDate) != "" {
		if _, ok := parseDate(filter.StartDate); !ok {
			return nil, fmt.Errorf("Tanggal mulai laporan tidak valid.")
		}
		if filter.StartDate > start {
			start = filter.StartDate
		}
	}
	if strings.TrimSpace(filter.EndDate) != "" {
		if _, ok := parseDate(filter.EndDate); !ok {
			return nil, fmt.Errorf("Tanggal selesai laporan tidak valid.")
		}
		if filter.EndDate < end {
			end = filter.EndDate
		}
	}
	if start > end {
		return nil, fmt.Errorf("Rentang laporan tidak valid.")
	}
	if filter.Category != "" && !IsConformanceCategory(filter.Category) {
		return nil, fmt.Errorf("Kategori laporan harus \"leave\" atau \"permit\".")
	}

	report := &RecapReport{
		Period: recapPeriod{
			ID: period.ID, Name: period.Name, StartDate: period.StartDate.Str(),
			EndDate: period.EndDate.Str(), Status: period.Status,
		},
		WorkBaseID: filter.WorkBaseID,
		Category:   filter.Category,
		StartDate:  start,
		EndDate:    end,
		Months:     monthRange(start, end),
	}

	q := db.Table("employees").Where("deleted_at IS NULL")
	if filter.WorkBaseID != nil {
		q = q.Where(`EXISTS (SELECT 1 FROM employee_work_histories wh WHERE wh.employee_id = employees.id
			AND wh.deleted_at IS NULL AND wh.work_base_id = ? AND wh.start_date <= ?
			AND ((wh.actual_end IS NOT NULL AND wh.actual_end >= ?)
				OR (wh.actual_end IS NULL AND (wh.end_date IS NULL OR wh.end_date >= ?))))`,
			*filter.WorkBaseID, period.EndDate.Str(), period.StartDate.Str(), period.StartDate.Str())
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		q = q.Where("(employees.name LIKE ? OR employees.nip LIKE ?)", "%"+search+"%", "%"+search+"%")
	}
	var employees []recapEmployeeRow
	if err := q.Select("employees.id, employees.nip, employees.name").Order("employees.name").Scan(&employees).Error; err != nil {
		return nil, err
	}

	// The report is an annual-leave recap: only employees who are entitled to
	// CT (active, in Karyawan Periode, tenure >= policy minimum) belong in it.
	// Without this, the Excel export showed employees with no entitlement yet.
	var ct LeaveType
	_ = db.Table("leave_types").Where("code = 'CT' AND deleted_at IS NULL").Take(&ct).Error
	if ct.ID != 0 {
		var ctPolicy LeavePolicy
		if err := db.Table("leave_policies").
			Where("leave_type_id = ? AND deleted_at IS NULL", ct.ID).
			Order("id").Take(&ctPolicy).Error; err == nil {
			settings := NewLeaveSettings(db)
			ledger := NewLedger(db)
			rules := NewRuleService(db, settings, ledger)
			acc := NewAccrualService(db, settings, ledger, rules)
			eligible := map[int64]bool{}
			for _, emp := range acc.eligibleEmployees(period, &ctPolicy, filter.WorkBaseID) {
				eligible[emp.ID] = true
			}
			filtered := employees[:0]
			for _, e := range employees {
				if eligible[e.ID] {
					filtered = append(filtered, e)
				}
			}
			employees = filtered
		}
	}
	if len(employees) == 0 {
		report.Codes = recapCodes(db, filter.Category)
		return report, nil
	}

	ids := make([]int64, 0, len(employees))
	for _, e := range employees {
		ids = append(ids, e.ID)
	}
	placements := placementsForRange(db, ids, period.StartDate.Str(), period.EndDate.Str(), period.EndDate.Str())

	// Department filter is applied on the effective placement.
	if filter.DepartmentID != nil {
		filtered := employees[:0]
		for _, e := range employees {
			p, ok := placements[e.ID]
			if ok && p.DepartmentID != nil && *p.DepartmentID == *filter.DepartmentID {
				filtered = append(filtered, e)
			}
		}
		employees = filtered
		ids = ids[:0]
		for _, e := range employees {
			ids = append(ids, e.ID)
		}
		if len(ids) == 0 {
			report.Codes = recapCodes(db, filter.Category)
			return report, nil
		}
	}

	entitlements := map[int64]float64{}
	balances := map[int64]float64{}
	pending := map[int64]float64{}
	if ct.ID != 0 {
		entitlements = accruedEntitlements(db, ids, ct.ID, period.ID)
		balances = NewLedger(db).BalancesFor(ids, ct.ID, period.ID)
		pending = sumRequestsByEmployee(db, ids, ct.ID, period.ID, "pending")
	}

	var days []recapDayRow
	if err := db.Table("leave_request_days d").
		Select(`d.employee_id, r.leave_type_id, lt.code, lt.name, lt.category, lt.is_paid,
			r.id AS request_id, DATE_FORMAT(d.date,'%Y-%m-%d') AS date, d.portion`).
		Joins("JOIN leave_requests r ON r.id = d.leave_request_id AND r.deleted_at IS NULL").
		Joins("JOIN leave_types lt ON lt.id = r.leave_type_id").
		Where("r.status = 'approved' AND d.date BETWEEN ? AND ? AND d.employee_id IN ?", start, end, ids).
		Scan(&days).Error; err != nil {
		return nil, err
	}

	type codeAcc struct {
		days float64
		reqs map[int64]bool
	}
	byEmployee := map[int64]map[string]*codeAcc{}
	monthly := map[int64]map[string]float64{}
	totalReqSets := map[int64]map[int64]bool{}
	paid := map[int64]float64{}
	unpaid := map[int64]float64{}
	for _, row := range days {
		if !categoryMatches(filter.Category, row.Category) {
			continue
		}
		if byEmployee[row.EmployeeID] == nil {
			byEmployee[row.EmployeeID] = map[string]*codeAcc{}
		}
		acc := byEmployee[row.EmployeeID][row.Code]
		if acc == nil {
			acc = &codeAcc{reqs: map[int64]bool{}}
			byEmployee[row.EmployeeID][row.Code] = acc
		}
		acc.days += row.Portion
		acc.reqs[row.RequestID] = true
		if monthly[row.EmployeeID] == nil {
			monthly[row.EmployeeID] = map[string]float64{}
		}
		if row.Code == "CT" {
			monthly[row.EmployeeID][row.Date[:7]] += row.Portion
		}
		if totalReqSets[row.EmployeeID] == nil {
			totalReqSets[row.EmployeeID] = map[int64]bool{}
		}
		totalReqSets[row.EmployeeID][row.RequestID] = true
		if row.IsPaid {
			paid[row.EmployeeID] += row.Portion
		} else {
			unpaid[row.EmployeeID] += row.Portion
		}
	}

	codes := recapCodes(db, filter.Category)
	report.Codes = codes
	report.Employees = make([]RecapEmployee, 0, len(employees))
	for _, e := range employees {
		row := RecapEmployee{
			EmployeeID: e.ID, Nip: e.Nip, Name: e.Name,
			Entitlement: round2(entitlements[e.ID]),
			Pending:     round2(pending[e.ID]),
			Balance:     round2(balances[e.ID]),
			Monthly:     map[string]float64{},
			ByCode:      map[string]RecapCodeTotal{},
			PaidDays:    round2(paid[e.ID]),
			UnpaidDays:  round2(unpaid[e.ID]),
		}
		for month, value := range monthly[e.ID] {
			row.Monthly[month] = round2(value)
		}
		for _, code := range codes {
			acc := byEmployee[e.ID][code.Code]
			if acc == nil {
				row.ByCode[code.Code] = RecapCodeTotal{Code: code.Code, Name: code.Name, Category: code.Category, IsPaid: code.IsPaid}
				continue
			}
			row.ByCode[code.Code] = RecapCodeTotal{
				Code: code.Code, Name: code.Name, Category: code.Category, IsPaid: code.IsPaid,
				Days: round2(acc.days), Requests: len(acc.reqs),
			}
		}
		if ctAcc := byEmployee[e.ID]["CT"]; ctAcc != nil {
			row.Used = round2(ctAcc.days)
		}
		row.TotalDays = round2(row.PaidDays + row.UnpaidDays)
		row.TotalRequests = len(totalReqSets[e.ID])
		if p, ok := placements[e.ID]; ok {
			if p.DepartmentName != nil {
				row.DepartmentName = *p.DepartmentName
			}
			if jd := joinDateFor(p); jd.Valid {
				row.JoinDate = jd.Str()
				if t, err := time.Parse("2006-01-02", row.JoinDate); err == nil {
					row.ServiceMonths = monthsBetween(t, period.EndDate.Time)
				}
			}
		}
		report.Employees = append(report.Employees, row)
	}

	sort.SliceStable(report.Employees, func(i, j int) bool {
		a, b := report.Employees[i], report.Employees[j]
		if a.DepartmentName != b.DepartmentName {
			return a.DepartmentName < b.DepartmentName
		}
		return a.Name < b.Name
	})

	for _, row := range report.Employees {
		report.Totals.Employees++
		report.Totals.Entitlement += row.Entitlement
		report.Totals.Used += row.Used
		report.Totals.Pending += row.Pending
		report.Totals.Balance += row.Balance
		report.Totals.PaidDays += row.PaidDays
		report.Totals.UnpaidDays += row.UnpaidDays
		report.Totals.TotalDays += row.TotalDays
		report.Totals.TotalRequests += row.TotalRequests
	}
	report.Totals.Entitlement = round2(report.Totals.Entitlement)
	report.Totals.Used = round2(report.Totals.Used)
	report.Totals.Pending = round2(report.Totals.Pending)
	report.Totals.Balance = round2(report.Totals.Balance)
	report.Totals.PaidDays = round2(report.Totals.PaidDays)
	report.Totals.UnpaidDays = round2(report.Totals.UnpaidDays)
	report.Totals.TotalDays = round2(report.Totals.TotalDays)
	return report, nil
}

func recapCodes(db *gorm.DB, category string) []RecapCodeTotal {
	q := db.Table("leave_types").Where("deleted_at IS NULL AND is_active = 1")
	if category == "leave" {
		q = q.Where("category IN ('leave','sick','special')")
	} else if category != "" {
		q = q.Where("category = ?", category)
	}
	var rows []LeaveType
	q.Order("sort_order, name").Scan(&rows)
	out := make([]RecapCodeTotal, 0, len(rows))
	for _, t := range rows {
		out = append(out, RecapCodeTotal{Code: t.Code, Name: t.Name, Category: t.Category, IsPaid: t.IsPaid})
	}
	return out
}

// placementsForRange picks the latest placement that overlaps [start, end].
func placementsForRange(db *gorm.DB, employeeIDs []int64, start, end, fallback string) map[int64]placement {
	out := map[int64]placement{}
	if len(employeeIDs) == 0 {
		return out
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
			employeeIDs, end, start, start).
		Order("wh.start_date DESC").Scan(&rows)
	for _, row := range rows {
		if _, seen := out[row.EmployeeID]; !seen {
			out[row.EmployeeID] = row
		}
	}
	if fallback != "" {
		missing := make([]int64, 0)
		for _, id := range employeeIDs {
			if _, ok := out[id]; !ok {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			for id, p := range placementsFor(db, missing, fallback) {
				out[id] = p
			}
		}
	}
	return out
}

func monthsBetween(start, end time.Time) int {
	if end.Before(start) {
		return 0
	}
	months := (end.Year()-start.Year())*12 + int(end.Month()) - int(start.Month())
	if end.Day() < start.Day() {
		months--
	}
	if months < 0 {
		return 0
	}
	return months
}

func monthRange(start, end string) []string {
	s, err := time.Parse("2006-01-02", start)
	if err != nil {
		return []string{}
	}
	e, err := time.Parse("2006-01-02", end)
	if err != nil {
		return []string{}
	}
	if e.Before(s) {
		return []string{}
	}
	cur := time.Date(s.Year(), s.Month(), 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(e.Year(), e.Month(), 1, 0, 0, 0, 0, time.UTC)
	out := []string{}
	for !cur.After(last) {
		out = append(out, cur.Format("2006-01"))
		cur = cur.AddDate(0, 1, 0)
	}
	return out
}
