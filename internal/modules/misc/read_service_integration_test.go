package misc

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/misc -run TestReadAuditLogsIntegration -v
func TestReadAuditLogsIntegration(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	if _, err := ReadAuditLogs(gdb, 15); err != nil {
		t.Fatalf("audit logs: %v", err)
	}
}
