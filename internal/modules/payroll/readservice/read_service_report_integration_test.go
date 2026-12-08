package readservice

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/payroll/readservice -run TestReportRecordsIntegration -v
func TestReportRecordsIntegration(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	var periodID int64
	if err := gdb.Raw(`SELECT pay_period_id FROM pay_records WHERE deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&periodID).Error; err != nil {
		t.Fatalf("pick period: %v", err)
	}
	if periodID == 0 {
		t.Skip("no pay_records to test against")
	}
	var employeeID int64
	if err := gdb.Raw(`SELECT employee_id FROM pay_records WHERE deleted_at IS NULL AND pay_period_id = ? ORDER BY id LIMIT 1`, periodID).Scan(&employeeID).Error; err != nil {
		t.Fatalf("pick employee: %v", err)
	}
	svc := NewReadService(gdb)
	rows, err := svc.ReportRecords(periodID, []int64{employeeID}, "")
	if err != nil {
		t.Fatalf("report records: %v", err)
	}
	if len(rows) == 0 {
		t.Fatalf("expected records for employee %d in period %d", employeeID, periodID)
	}
	if rows[0].EmployeeID != employeeID || rows[0].ID == 0 {
		t.Fatalf("row = %+v", rows[0])
	}
	if _, err := svc.TotalsByPeriods([]int64{periodID}); err != nil {
		t.Fatalf("totals by periods: %v", err)
	}
	if _, err := svc.EmployeeTotals([]int64{periodID}); err != nil {
		t.Fatalf("employee totals: %v", err)
	}
	if _, err := svc.RecordMonths(); err != nil {
		t.Fatalf("record months: %v", err)
	}
}
