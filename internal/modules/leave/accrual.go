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
			already = a.ledger.Balance(employees[i].ID, typ.ID, period.ID) != 0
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

	return map[string]any{
		"scope": a.scopeSummary(period, workBaseID),
		"rows":  rows,
		"total": len(rows),
		"days":  round2(totalDays),
	}
}

func (a *AccrualService) Seed(period *LeavePeriod, policy *LeavePolicy, workBaseID *int64, userID int64) map[string]any {
	employees := a.eligibleEmployees(period, policy, workBaseID)
	seeded, skipped := 0, 0
	days := 0.0

	err := a.db.Transaction(func(tx *gorm.DB) error {
		ledger := NewLedger(tx)
		for i := range employees {
			ok, d := seedFor(tx, ledger, &employees[i], period, policy, userID)
			if ok {
				seeded++
				days += d
			} else {
				skipped++
			}
		}
		if seeded > 0 {
			tx.Table("leave_periods").Where("id = ?", period.ID).Update("is_generated", true)
		}
		return nil
	})
	_ = err

	return map[string]any{
		"seeded":  seeded,
		"skipped": skipped,
		"days":    round2(days),
		"scope":   a.scopeSummary(period, workBaseID),
	}
}

func (a *AccrualService) SeedForEmployee(emp *Employee, period *LeavePeriod, policy *LeavePolicy, userID int64) (bool, float64) {
	return seedFor(a.db, a.ledger, emp, period, policy, userID)
}

func seedFor(db *gorm.DB, ledger *Ledger, emp *Employee, period *LeavePeriod, policy *LeavePolicy, userID int64) (bool, float64) {
	var typ struct {
		ID int64 `gorm:"column:id"`
	}
	if err := db.Table("leave_types").Select("id").Where("id = ? AND deleted_at IS NULL", policy.LeaveTypeID).Take(&typ).Error; err != nil {
		return false, 0
	}
	svc := &AccrualService{db: db}
	days := svc.entitlementFor(emp, period, policy)
	if days <= 0 {
		return false, 0
	}
	effective := period.StartDate.Str()
	desc := "Jatah " + policy.Name + " — " + period.Name
	posted := ledger.Credit(emp.ID, typ.ID, period.ID, "accrual", days,
		accrualKey(emp.ID, typ.ID, period.ID, "generate"),
		EntryOptions{EffectiveDate: &effective, Description: &desc}, userID)
	if posted == nil {
		return false, 0
	}
	return true, days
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
		Where("employee_id = ? AND deleted_at IS NULL", employeeID).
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
	start := period.StartDate.Str()
	end := period.EndDate.Str()
	typ := a.typeFor(policy.LeaveTypeID)

	q := a.db.Table("employees").
		Select("id, employee_code, nip, name").
		Where("employees.deleted_at IS NULL").
		Where(`EXISTS (SELECT 1 FROM employee_period_members m JOIN pay_periods pp ON pp.id = m.pay_period_id
			WHERE m.employee_id = employees.id AND pp.deleted_at IS NULL AND pp.start_date <= ? AND pp.end_date >= ?)`,
			end, start)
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

	out := make([]Employee, 0, len(employees))
	for _, emp := range employees {
		if a.rules.ServiceMonths(emp.ID, nil) < policy.MinServiceMonths {
			continue
		}
		if typ != nil {
			gender := a.rules.GenderOf(emp.ID)
			if typ.ApplicableGender != "all" && gender != nil && typ.ApplicableGender != *gender {
				continue
			}
		}
		out = append(out, emp)
	}
	return out
}

func (a *AccrualService) scopeSummary(period *LeavePeriod, workBaseID *int64) map[string]any {
	start := period.StartDate.Str()
	end := period.EndDate.Str()

	q := a.db.Table("employees").Where("employees.deleted_at IS NULL").
		Where(`EXISTS (SELECT 1 FROM employee_period_members m JOIN pay_periods pp ON pp.id = m.pay_period_id
			WHERE m.employee_id = employees.id AND pp.deleted_at IS NULL AND pp.start_date <= ? AND pp.end_date >= ?)`,
			end, start)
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
		"note":             "Cakupan = work base + daftar Karyawan Periode, bukan seluruh tabel karyawan.",
	}
}

func (a *AccrualService) typeFor(id int64) *LeaveType {
	var typ LeaveType
	if err := a.db.Table("leave_types").Where("id = ? AND deleted_at IS NULL", id).Take(&typ).Error; err != nil {
		return nil
	}
	return &typ
}
