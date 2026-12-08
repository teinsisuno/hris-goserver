package leave

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/leave -run TestReadServiceReportIntegration -v
func TestReadServiceReportIntegration(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	svc := NewReadService(gdb)

	periods, err := svc.Periods()
	if err != nil {
		t.Fatalf("periods: %v", err)
	}
	if len(periods) == 0 {
		t.Skip("no leave periods to test against")
	}
	period := periods[0]

	requests, err := svc.RequestsForPeriod(period.ID, RequestFilter{})
	if err != nil {
		t.Fatalf("requests: %v", err)
	}
	if len(requests) > 0 {
		ids := make([]int64, 0, len(requests))
		for _, r := range requests {
			if r.ID == 0 || r.EmployeeID == 0 {
				t.Fatalf("request row incomplete: %+v", r)
			}
			ids = append(ids, r.ID)
		}
		days, err := svc.RequestDays(ids)
		if err != nil {
			t.Fatalf("request days: %v", err)
		}
		_ = days
	}

	if _, err := svc.PaidLeaveDays(period.ID); err != nil {
		t.Fatalf("paid leave days: %v", err)
	}
	if _, err := svc.EmployeeLeaveHolders(period.ID); err != nil {
		t.Fatalf("holders: %v", err)
	}
	if _, err := svc.LeaveBalances(period.ID); err != nil {
		t.Fatalf("balances: %v", err)
	}
	if _, err := svc.RequestSums(period.ID, "approved"); err != nil {
		t.Fatalf("request sums: %v", err)
	}
	if _, err := svc.TypeEntitlements(0); err != nil {
		t.Fatalf("type entitlements: %v", err)
	}
	if _, err := svc.PendingRequests(10); err != nil {
		t.Fatalf("pending requests: %v", err)
	}
	if _, err := svc.CountByTypeCodeThisMonth("CT", 2026, 1); err != nil {
		t.Fatalf("count by type: %v", err)
	}
}
