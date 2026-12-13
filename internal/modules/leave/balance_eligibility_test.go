package leave

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestShouldIncludeBalanceRow(t *testing.T) {
	cases := []struct {
		name     string
		eligible bool
		ent      float64
		bal      float64
		pending  float64
		used     float64
		policy   float64
		want     bool
	}{
		{"ineligible with data", false, 12, 5, 0, 1, 12, false},
		{"ineligible no data", false, 0, 0, 0, 0, 12, false},
		{"eligible not generated", true, 0, 0, 0, 0, 12, true},
		{"eligible generated", true, 12, 12, 0, 0, 12, true},
		{"eligible no policy no data", true, 0, 0, 0, 0, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := shouldIncludeBalanceRow(c.eligible, c.ent, c.bal, c.pending, c.used, c.policy)
			if got != c.want {
				t.Fatalf("shouldIncludeBalanceRow = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRequiredServiceMonthsTakesTheStricter(t *testing.T) {
	typ := &LeaveType{MinServiceMonths: 6}
	policy := &LeavePolicy{MinServiceMonths: 12}
	if got := requiredServiceMonths(typ, policy); got != 12 {
		t.Fatalf("requiredServiceMonths = %d, want 12", got)
	}
	if got := requiredServiceMonths(typ, nil); got != 6 {
		t.Fatalf("requiredServiceMonths(no policy) = %d, want 6", got)
	}
}

// HRIS_LEAVE_BALANCE_IT=1 go test ./internal/modules/leave -run TestComputeBalancesOnlyEligibleIntegration -v
func TestComputeBalancesOnlyEligibleIntegration(t *testing.T) {
	if os.Getenv("HRIS_LEAVE_BALANCE_IT") != "1" {
		t.Skip("set HRIS_LEAVE_BALANCE_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb}}
	period := h.periods().Active()
	if period == nil {
		t.Skip("no active period")
	}
	rows := h.computeBalances(period, nil)
	if len(rows) == 0 {
		t.Skip("no balance rows")
	}
	on := h.accrual().eligibilityDate(period)
	svc := h.service()
	for _, row := range rows {
		empID, _ := row["employee_id"].(int64)
		typeID, _ := row["leave_type_id"].(int64)
		typ := svc.typeByIDLite(typeID)
		var policy *LeavePolicy
		if typ != nil {
			policy = svc.policyFor(typ.ID)
		}
		if !svc.rules.EligibleForType(typ, policy, empID, on) {
			t.Fatalf("baris tidak berhak ikut saldo: employee=%d type=%d", empID, typeID)
		}
		var member int64
		if err := gdb.Table("employee_period_members m").
			Joins("JOIN pay_periods pp ON pp.id = m.pay_period_id").
			Where("m.employee_id = ? AND pp.deleted_at IS NULL AND pp.start_date <= ? AND pp.end_date >= ?",
				empID, period.EndDate.Str(), period.StartDate.Str()).
			Count(&member).Error; err != nil {
			t.Fatalf("membership query: %v", err)
		}
		if member == 0 {
			t.Fatalf("baris bukan anggota Karyawan Periode: employee=%d", empID)
		}
	}
}
