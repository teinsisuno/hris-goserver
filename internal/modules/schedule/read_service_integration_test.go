package schedule

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run TestReadServiceIntegration -v
func TestReadServiceIntegration(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	svc := NewReadService(gdb)
	holidays, err := svc.HolidaysBetween("2000-01-01", "2100-12-31")
	if err != nil {
		t.Fatalf("holidays: %v", err)
	}
	for _, h := range holidays {
		if h.Date < "2000-01-01" || h.Date > "2100-12-31" {
			t.Fatalf("holiday out of range: %+v", h)
		}
	}
}
