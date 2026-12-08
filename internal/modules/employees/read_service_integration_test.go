package employees

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/employees -run TestReadServiceIntegration -v
func TestReadServiceIntegration(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	var employeeID int64
	if err := gdb.Raw(`SELECT id FROM employees WHERE deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&employeeID).Error; err != nil {
		t.Fatalf("pick employee: %v", err)
	}
	if employeeID == 0 {
		t.Skip("no employee rows to test against")
	}

	svc := NewReadService(gdb)
	details, err := svc.Details([]int64{employeeID}, "2000-01-01", "2100-12-31", "base_group_karyawan")
	if err != nil {
		t.Fatalf("details: %v", err)
	}
	if len(details) != 1 || details[0].ID != employeeID || details[0].Name == "" {
		t.Fatalf("details = %+v", details)
	}

	if _, err := svc.PlacementsOn("2100-12-31"); err != nil {
		t.Fatalf("placements: %v", err)
	}
	if _, err := svc.EffectiveSalaries([]int64{employeeID}, "2100-12-31"); err != nil {
		t.Fatalf("salaries: %v", err)
	}
	if _, err := svc.GroupMasters("base_group_karyawan"); err != nil {
		t.Fatalf("group masters: %v", err)
	}
	if _, err := svc.Compensations([]int64{employeeID}, "2000-01-01", "2100-12-31"); err != nil {
		t.Fatalf("compensations: %v", err)
	}
	if _, err := svc.ContractsExpiring("2000-01-01", "2100-12-31"); err != nil {
		t.Fatalf("contracts: %v", err)
	}
	if _, err := svc.Birthdays(1); err != nil {
		t.Fatalf("birthdays: %v", err)
	}
	if n, err := svc.CountActive(); err != nil || n < 1 {
		t.Fatalf("count active = %d, err %v", n, err)
	}
	if _, err := svc.LatestPositions([]int64{employeeID}); err != nil {
		t.Fatalf("latest positions: %v", err)
	}
}
