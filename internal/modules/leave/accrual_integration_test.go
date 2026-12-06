package leave

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// TestSeedOnlyGrantsEmployeesWithoutAccrual proves the "generate ulang" rule:
// a second seed must not credit an employee who already has an accrual entry.
// It runs inside an outer transaction and rolls back, so the development
// database is left untouched. Set HRIS_LEAVE_IT=1 to run it.
func TestSeedOnlyGrantsEmployeesWithoutAccrual(t *testing.T) {
	if os.Getenv("HRIS_LEAVE_IT") != "1" {
		t.Skip("set HRIS_LEAVE_IT=1 to run against the development database")
	}

	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	var period LeavePeriod
	if err := gdb.Table("leave_periods").
		Where("status = ? AND deleted_at IS NULL", "active").
		Order("start_date DESC").Limit(1).Take(&period).Error; err != nil {
		t.Skipf("no active leave period: %v", err)
	}

	var policy LeavePolicy
	if err := gdb.Table("leave_policies").
		Where("is_active = 1 AND deleted_at IS NULL AND min_service_months > 0 AND entitlement_days > 0").
		Order("id").Limit(1).Take(&policy).Error; err != nil {
		t.Skipf("no tenure policy: %v", err)
	}

	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	settings := NewLeaveSettings(tx)
	ledger := NewLedger(tx)
	svc := NewAccrualService(tx, settings, ledger, NewRuleService(tx, settings, ledger))

	preview := svc.Preview(&period, &policy, nil)
	rows, ok := preview["rows"].([]map[string]any)
	if !ok {
		t.Fatalf("preview rows has type %T", preview["rows"])
	}

	wantSeeded, wantDays := 0, 0.0
	for _, row := range rows {
		if row["already_seeded"].(bool) {
			continue
		}
		wantSeeded++
		wantDays += row["days"].(float64)
	}

	first, err := svc.Seed(&period, &policy, nil, 1)
	if err != nil {
		t.Fatalf("first seed: %v", err)
	}
	if got := first["seeded"].(int); got != wantSeeded {
		t.Fatalf("first seed = %d employees, want %d (ungranted rows)", got, wantSeeded)
	}
	if got, want := first["days"].(float64), round2(wantDays); got != want {
		t.Fatalf("first seed days = %v, want %v", got, want)
	}

	second, err := svc.Seed(&period, &policy, nil, 1)
	if err != nil {
		t.Fatalf("second seed: %v", err)
	}
	if got := second["seeded"].(int); got != 0 {
		t.Fatalf("second seed granted %d employees again, want 0", got)
	}
}
