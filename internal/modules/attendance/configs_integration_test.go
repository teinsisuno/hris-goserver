package attendance

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestPageConfigReadsStoredConfig guards the config read path used by the
// Hitung Lembur dan UM offcanvas. Run against the development database:
// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestPageConfigReadsStoredConfig -v
func TestPageConfigReadsStoredConfig(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1 to run against the development database")
	}

	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	page := "it-page-config-scratch"
	gdb.Exec(`DELETE FROM attendance_configs WHERE page = ?`, page)
	defer gdb.Exec(`DELETE FROM attendance_configs WHERE page = ?`, page)

	if err := gdb.Exec(`INSERT INTO attendance_configs
		(uuid, scope_type, version, page, config, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, NOW(), NOW())`,
		"it-"+page, page, `{"late_tolerance_minutes":15}`).Error; err != nil {
		t.Fatalf("insert: %v", err)
	}

	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	got := h.pageConfig(page)
	if value, ok := got["late_tolerance_minutes"]; !ok || value != float64(15) {
		t.Fatalf("pageConfig stored key = %v (present %v), want 15", value, ok)
	}
}
