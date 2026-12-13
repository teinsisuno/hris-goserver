package leave

import (
	"time"

	"gorm.io/gorm"
)

type AccrualService struct {
	db       *gorm.DB
	settings *LeaveSettings
	ledger   *Ledger
	rules    *RuleService
}

func NewAccrualService(db *gorm.DB, settings *LeaveSettings, ledger *Ledger, rules *RuleService) *AccrualService {
	return &AccrualService{db: db, settings: settings, ledger: ledger, rules: rules}
}

func (a *AccrualService) Preview(period *LeavePeriod, policy *LeavePolicy, workBaseID *int64) map[string]any {
	typ := a.typeFor(policy.LeaveTypeID)
	employees := a.eligibleEmployees(period, policy, workBaseID)
	rows := make([]map[string]any, 0, len(employees))
	totalDays := 0.0

	for i := range employees {
		days := a.entitlementFor(&employees[i], period, policy)
		if days <= 0 {
			continue
		}
		already := false
		if typ != nil {
			already = a.hasAccrual(employees[i].ID, typ.ID, period.ID)
		}
		rows = append(rows, map[string]any{
			"employee_id":    employees[i].ID,
			"name":           employees[i].Name,
			"nip":            employees[i].Nip,
			"days":           days,
			"already_seeded": already,
		})
		totalDays += days
	}

	anniversaries := a.Anniversaries(period, policy, workBaseID)
	anniversaryRows := make([]map[string]any, 0, len(anniversaries))
	due := 0
	for _, an := range anniversaries {
		if an.Due {
			due++
		}
		anniversaryRows = append(anniversaryRows, map[string]any{
			"employee_id":       an.EmployeeID,
			"name":              an.Name,
			"nip":               an.Nip,
			"tenure_start_date": an.TenureStart,
			"eligible_date":     an.EligibleDate,
			"days":              an.Days,
			"due":               an.Due,
			"status":            an.Status(),
		})
	}

	return map[string]any{
		"scope":               a.scopeSummary(period, workBaseID),
		"rows":                rows,
		"total":               len(rows),
		"days":                round2(totalDays),
		"anniversaries":       anniversaryRows,
		"anniversary_pending": len(anniversaryRows),
		"anniversary_due":     due,
	}
}

func (a *AccrualService) Seed(period *LeavePeriod, policy *LeavePolicy, workBaseID *int64, userID int64) (map[string]any, error) {
	employees := a.eligibleEmployees(period, policy, workBaseID)
	seeded, skipped := 0, 0
	days := 0.0

	err := a.db.Transaction(func(tx *gorm.DB) error {
		ledger := NewLedger(tx)
		for i := range employees {
			ok, d, err := seedFor(tx, ledger, &employees[i], period, policy, userID)
			if err != nil {
				return err
			}
			if ok {
				seeded++
				days += d
			} else {
				skipped++
			}
		}
		if seeded > 0 {
			if err := tx.Table("leave_periods").Where("id = ?", period.ID).Update("is_generated", true).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"seeded":  seeded,
		"skipped": skipped,
		"days":    round2(days),
		"scope":   a.scopeSummary(period, workBaseID),
	}, nil
}

func (a *AccrualService) SeedForEmployee(emp *Employee, period *LeavePeriod, policy *LeavePolicy, userID int64) (bool, float64, error) {
	return seedFor(a.db, a.ledger, emp, period, policy, userID)
}

func seedFor(db *gorm.DB, ledger *Ledger, emp *Employee, period *LeavePeriod, policy *LeavePolicy, userID int64) (bool, float64, error) {
	var typ struct {
		ID int64 `gorm:"column:id"`
	}
	if err := db.Table("leave_types").Select("id").Where("id = ? AND deleted_at IS NULL", policy.LeaveTypeID).Take(&typ).Error; err != nil {
		return false, 0, nil
	}
	// "Generate ulang" hanya boleh memberi kuota kepada karyawan yang belum
	// pernah menerima jatah untuk jenis & periode ini, bukan hanya yang
	// saldonya masih bukan nol.
	if hasAccrualFor(db, emp.ID, typ.ID, period.ID) {
		return false, 0, nil
	}
	svc := &AccrualService{db: db}
	days := svc.entitlementFor(emp, period, policy)
	if days <= 0 {
		return false, 0, nil
	}
	effective := period.StartDate.Str()
	desc := "Jatah " + policy.Name + " — " + period.Name
	posted, err := ledger.Credit(emp.ID, typ.ID, period.ID, "accrual", days,
		accrualKey(emp.ID, typ.ID, period.ID, "generate"),
		EntryOptions{EffectiveDate: &effective, Description: &desc}, userID)
	if err != nil {
		return false, 0, err
	}
	if posted == nil {
		return false, 0, nil
	}
	return true, days, nil
}

func (a *AccrualService) entitlementFor(emp *Employee, period *LeavePeriod, policy *LeavePolicy) float64 {
	base := policy.EntitlementDays
	switch policy.AccrualMethod {
	case "prorata":
		return a.proratedDays(emp, period, policy)
	case "monthly":
		perMonth := 0.0
		if policy.AccrualDaysPerMonth != nil {
			perMonth = *policy.AccrualDaysPerMonth
		}
		return round2(perMonth * a.eligibleMonths(emp, period, policy))
	default:
		return base
	}
}

func (a *AccrualService) proratedDays(emp *Employee, period *LeavePeriod, policy *LeavePolicy) float64 {
	months := a.eligibleMonths(emp, period, policy)
	monthsInPeriod := wholeMonths(period.StartDate.Time, period.EndDate.Time)
	if monthsInPeriod < 1 {
		monthsInPeriod = 1
	}
	ratio := months / float64(monthsInPeriod)
	if ratio > 1 {
		ratio = 1
	}
	return round2(policy.EntitlementDays * ratio)
}

func (a *AccrualService) eligibleMonths(emp *Employee, period *LeavePeriod, policy *LeavePolicy) float64 {
	start := a.tenureStart(emp.ID)
	if start == nil {
		return 0
	}
	eligibleFrom := addMonths(*start, policy.MinServiceMonths)
	from := eligibleFrom
	if period.StartDate.Time.After(eligibleFrom) {
		from = period.StartDate.Time
	}
	to := period.EndDate.Time
	if from.After(to) {
		return 0
	}
	whole := wholeMonths(from, to)
	remainderStart := addMonths(from, whole)
	remainderDays := int(to.Sub(remainderStart).Hours() / 24)
	if remainderDays < 0 {
		remainderDays = 0
	}
	frac := float64(remainderDays) / 30
	if frac > 1 {
		frac = 1
	}
	return round2(float64(whole) + frac)
}

func (a *AccrualService) tenureStart(employeeID int64) *time.Time {
	var row struct {
		StartDate       Date  `gorm:"column:start_date"`
		TenureStartDate NDate `gorm:"column:tenure_start_date"`
	}
	if err := a.db.Table("employee_work_histories").
		Select("start_date, tenure_start_date").
		Where("employee_id = ? AND deleted_at IS NULL AND periode_aktif = 1", employeeID).
		Order("start_date DESC").Limit(1).Take(&row).Error; err != nil {
		return nil
	}
	if row.TenureStartDate.Valid {
		t := row.TenureStartDate.Time
		return &t
	}
	if row.StartDate.Time.IsZero() {
		return nil
	}
	t := row.StartDate.Time
	return &t
}

func (a *AccrualService) eligibleEmployees(period *LeavePeriod, policy *LeavePolicy, workBaseID *int64) []Employee {
	typ := a.typeFor(policy.LeaveTypeID)
	on := a.eligibilityDate(period)

	out := make([]Employee, 0)
	for _, emp := range a.scopedEmployees(period, workBaseID) {
		if a.rules.ServiceMonths(emp.ID, &on) < policy.MinServiceMonths {
			continue
		}
		if !a.appliesToEmployee(typ, emp.ID) {
			continue
		}
		out = append(out, emp)
	}
	return out
}

// eligibilityDate is the date tenure is measured on. Generating a period that
// already ended must not count tenure gained after that period finished.
func (a *AccrualService) eligibilityDate(period *LeavePeriod) time.Time {
	on := time.Now()
	if end := period.EndDate.Time; !end.IsZero() && end.Before(on) {
		on = end
	}
	return time.Date(on.Year(), on.Month(), on.Day(), 0, 0, 0, 0, time.Local)
}

// scopedEmployees applies the standard order: work base → Karyawan Periode.
// Policy conditions (tenure, gender, status) are applied by the caller.
func (a *AccrualService) scopedEmployees(period *LeavePeriod, workBaseID *int64) []Employee {
	start := period.StartDate.Str()
	end := period.EndDate.Str()

	on := a.eligibilityDate(period).Format("2006-01-02")
	q := a.db.Table("employees").
		Select("id, employee_code, nip, name").
		Where("employees.deleted_at IS NULL").
		Where(`EXISTS (SELECT 1 FROM employee_period_members m JOIN pay_periods pp ON pp.id = m.pay_period_id
			WHERE m.employee_id = employees.id AND pp.deleted_at IS NULL AND pp.start_date <= ? AND pp.end_date >= ?)`,
			end, start).
		// Only currently active employees: the active work-history row must
		// have a non-terminal status and must not have ended before the
		// eligibility date.
		Where(`EXISTS (SELECT 1 FROM employee_work_histories wh_active
			WHERE wh_active.employee_id = employees.id AND wh_active.deleted_at IS NULL
			  AND wh_active.periode_aktif = 1 AND wh_active.start_date <= ?
			  AND wh_active.employment_status IN ('permanent','contract','utusan','magang','freelance')
			  AND (wh_active.actual_end IS NULL OR wh_active.actual_end >= ?)
			  AND (wh_active.end_date IS NULL OR wh_active.end_date >= ?))`,
			on, on, on)
	if workBaseID != nil {
		q = q.Where(`EXISTS (SELECT 1 FROM employee_work_histories wh WHERE wh.employee_id = employees.id
			AND wh.deleted_at IS NULL AND wh.work_base_id = ? AND wh.start_date <= ? AND (wh.end_date IS NULL OR wh.end_date >= ?))`,
			*workBaseID, end, start)
		q = q.Where(`EXISTS (SELECT 1 FROM employee_period_members m2 WHERE m2.employee_id = employees.id
			AND m2.pay_period_id IN (SELECT pp2.id FROM pay_periods pp2 WHERE pp2.deleted_at IS NULL AND pp2.start_date <= ? AND pp2.end_date >= ?)
			AND m2.work_base_id = ?)`, end, start, *workBaseID)
	}

	var employees []Employee
	q.Order("name").Scan(&employees)
	return employees
}

func (a *AccrualService) appliesToEmployee(typ *LeaveType, employeeID int64) bool {
	if typ == nil {
		return true
	}
	if typ.ApplicableGender == "all" {
		return true
	}
	gender := a.rules.GenderOf(employeeID)
	return gender == nil || typ.ApplicableGender == *gender
}

// Anniversary is one employee whose minimum-service anniversary falls inside
// the period and who has not received an accrual entry yet.
type Anniversary struct {
	EmployeeID   int64
	Name         string
	Nip          *string
	TenureStart  string
	EligibleDate string
	Days         float64
	Due          bool
}

func (a Anniversary) Status() string {
	if a.Due {
		return "due"
	}
	return "upcoming"
}

// Anniversaries lists employees who reach the policy's minimum service inside
// the period without an accrual entry. "Due" rows can be generated now;
// "upcoming" rows are the notification HR waits for.
func (a *AccrualService) Anniversaries(period *LeavePeriod, policy *LeavePolicy, workBaseID *int64) []Anniversary {
	typ := a.typeFor(policy.LeaveTypeID)
	if typ == nil || policy.MinServiceMonths <= 0 {
		return []Anniversary{}
	}

	todayStr := today()
	periodStart, periodEnd := period.StartDate.Str(), period.EndDate.Str()

	out := make([]Anniversary, 0)
	for _, emp := range a.scopedEmployees(period, workBaseID) {
		if !a.appliesToEmployee(typ, emp.ID) {
			continue
		}
		tenure := a.tenureStart(emp.ID)
		if tenure == nil {
			continue
		}
		eligible := addMonths(*tenure, policy.MinServiceMonths)
		eligibleStr := eligible.Format("2006-01-02")
		if eligibleStr < periodStart || eligibleStr > periodEnd {
			continue
		}
		if a.hasAccrual(emp.ID, typ.ID, period.ID) {
			continue
		}
		e := emp
		out = append(out, Anniversary{
			EmployeeID:   e.ID,
			Name:         e.Name,
			Nip:          e.Nip,
			TenureStart:  tenure.Format("2006-01-02"),
			EligibleDate: eligibleStr,
			Days:         a.entitlementFor(&e, period, policy),
			Due:          eligibleStr <= todayStr,
		})
	}
	return out
}

func (a *AccrualService) hasAccrual(employeeID, typeID, periodID int64) bool {
	return hasAccrualFor(a.db, employeeID, typeID, periodID)
}

// hasAccrualFor answers "has this employee already received a quota entry for
// this type and period?" regardless of the source key. Regeneration must not
// credit twice, even when the earlier entry came from a different flow.
func hasAccrualFor(db *gorm.DB, employeeID, typeID, periodID int64) bool {
	var found int64
	db.Table("employee_leaves").Select("id").
		Where("employee_id = ? AND leave_type_id = ? AND leave_period_id = ? AND transaction_type = ? AND deleted_at IS NULL",
			employeeID, typeID, periodID, "accrual").
		Limit(1).Scan(&found)
	return found != 0
}

func (a *AccrualService) scopeSummary(period *LeavePeriod, workBaseID *int64) map[string]any {
	start := period.StartDate.Str()
	end := period.EndDate.Str()

	on := a.eligibilityDate(period).Format("2006-01-02")
	q := a.db.Table("employees").Where("employees.deleted_at IS NULL").
		Where(`EXISTS (SELECT 1 FROM employee_period_members m JOIN pay_periods pp ON pp.id = m.pay_period_id
			WHERE m.employee_id = employees.id AND pp.deleted_at IS NULL AND pp.start_date <= ? AND pp.end_date >= ?)`,
			end, start).
		Where(`EXISTS (SELECT 1 FROM employee_work_histories wh_active
			WHERE wh_active.employee_id = employees.id AND wh_active.deleted_at IS NULL
			  AND wh_active.periode_aktif = 1 AND wh_active.start_date <= ?
			  AND wh_active.employment_status IN ('permanent','contract','utusan','magang','freelance')
			  AND (wh_active.actual_end IS NULL OR wh_active.actual_end >= ?)
			  AND (wh_active.end_date IS NULL OR wh_active.end_date >= ?))`,
			on, on, on)
	if workBaseID != nil {
		q = q.Where(`EXISTS (SELECT 1 FROM employee_period_members m2 WHERE m2.employee_id = employees.id
			AND m2.pay_period_id IN (SELECT pp2.id FROM pay_periods pp2 WHERE pp2.deleted_at IS NULL AND pp2.start_date <= ? AND pp2.end_date >= ?)
			AND m2.work_base_id = ?)`, end, start, *workBaseID)
	}
	var count int64
	q.Count(&count)

	var wb any
	if workBaseID != nil {
		wb = *workBaseID
	}
	return map[string]any{
		"period_id":        period.ID,
		"period_name":      period.Name,
		"work_base_id":     wb,
		"members_in_scope": count,
		"note":             "Cakupan = work base + Karyawan Periode yang masih aktif, bukan seluruh tabel karyawan.",
	}
}

func (a *AccrualService) typeFor(id int64) *LeaveType {
	var typ LeaveType
	if err := a.db.Table("leave_types").Where("id = ? AND deleted_at IS NULL", id).Take(&typ).Error; err != nil {
		return nil
	}
	return &typ
}
