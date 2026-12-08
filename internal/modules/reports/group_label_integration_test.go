package reports

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/reports -run TestReportGroupLabelIntegration -v
func TestReportGroupLabelIntegration(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := newHandler(&core.Deps{DB: gdb, Cfg: cfg})
	masters := h.groupMasters()
	if len(masters) == 0 {
		t.Fatal("groupMasters kosong; label grup laporan tidak cocok dengan master aktif")
	}
	if _, ok := masters["ALL IN"]; !ok {
		t.Fatalf("groupMasters tidak memuat ALL IN: %+v", masters)
	}
}
