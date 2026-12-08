package attendance

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/attendance -run TestReadServiceIntegration -v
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
	if err := gdb.Raw(`SELECT employee_id FROM att_prepares WHERE deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&employeeID).Error; err != nil {
		t.Fatalf("pick prepare: %v", err)
	}
	svc := NewReadService(gdb)

	rows, err := svc.PreparesRange([]int64{employeeID}, "2000-01-01", "2100-12-31")
	if err != nil {
		t.Fatalf("prepares range: %v", err)
	}
	if employeeID > 0 && len(rows) == 0 {
		t.Fatalf("expected prepares for employee %d", employeeID)
	}
	for _, r := range rows {
		if r.EmployeeID != employeeID {
			t.Fatalf("row employee = %d, want %d", r.EmployeeID, employeeID)
		}
	}

	var periodID int64
	if err := gdb.Raw(`SELECT pay_periode_id FROM employee_overtime WHERE deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&periodID).Error; err != nil {
		t.Fatalf("pick overtime period: %v", err)
	}
	overtimes, err := svc.OvertimeRange(periodID, []int64{employeeID}, "2000-01-01", "2100-12-31")
	if err != nil {
		t.Fatalf("overtime range: %v", err)
	}
	for _, r := range overtimes {
		if r.EmployeeID != employeeID {
			t.Fatalf("overtime employee = %d, want %d", r.EmployeeID, employeeID)
		}
	}
	if _, err := svc.OvertimeSums(periodID, []int64{employeeID}); err != nil {
		t.Fatalf("overtime sums: %v", err)
	}

	summary, err := svc.SummaryRange("2000-01-01", "2100-12-31")
	if err != nil {
		t.Fatalf("summary range: %v", err)
	}
	var totalRows int
	if err := gdb.Raw(`SELECT COUNT(*) FROM att_prepares WHERE deleted_at IS NULL`).Scan(&totalRows).Error; err != nil {
		t.Fatalf("count prepares: %v", err)
	}
	if summary.Total != totalRows {
		t.Fatalf("summary total = %d, want %d", summary.Total, totalRows)
	}
	if _, err := svc.TotalsRange("2000-01-01", "2100-12-31"); err != nil {
		t.Fatalf("totals range: %v", err)
	}
	if _, err := svc.StatusBreakdown("2000-01-01", "2100-12-31"); err != nil {
		t.Fatalf("status breakdown: %v", err)
	}
	if _, err := svc.TopOvertime("2100-12-31", 5); err != nil {
		t.Fatalf("top overtime: %v", err)
	}
	if _, err := svc.DailyTrend("2000-01-01", "2100-12-31"); err != nil {
		t.Fatalf("daily trend: %v", err)
	}
	if _, err := svc.MonthlyTrend("2000-01-01", "2100-12-31"); err != nil {
		t.Fatalf("monthly trend: %v", err)
	}
}
