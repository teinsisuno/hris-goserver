package readservice

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll/readservice -run TestPayrollGroupLabelIntegration -v
func TestPayrollGroupLabelIntegration(t *testing.T) {
	if os.Getenv("HRIS_PAYROLL_IT") != "1" {
		t.Skip("set HRIS_PAYROLL_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	rs := NewReadService(gdb)
	label, err := rs.PayrollGroupLabel()
	if err != nil {
		t.Fatalf("label: %v", err)
	}
	if label != "base_group_karyawan" {
		t.Fatalf("label = %q, want base_group_karyawan", label)
	}

	var memberIDs []int64
	if err := gdb.Table("employee_period_members").
		Where("pay_period_id = ? AND work_base_id = ?", 11, 1).
		Pluck("employee_id", &memberIDs).Error; err != nil {
		t.Fatalf("members: %v", err)
	}
	codes, err := rs.GroupCodes(memberIDs)
	if err != nil {
		t.Fatalf("codes: %v", err)
	}
	included := map[string]bool{"ALL IN": true, "DRIVER": true, "AUTO SPV": true, "SECURITY": true, "PRODUKSI": true}
	count := 0
	for _, code := range codes {
		if included[code] {
			count++
		}
	}
	if count != 149 {
		t.Fatalf("included = %d, want 149 (members=%d)", count, len(memberIDs))
	}
}
