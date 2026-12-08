package reports

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/reports -run TestReportConfigStoreIntegration -v
func TestReportConfigStoreRevivesSoftDeleted(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	const reportType = "__test_m12_revive"
	t.Cleanup(func() {
		gdb.Exec("DELETE FROM report_configs WHERE report_type = ?", reportType)
	})
	gdb.Exec("DELETE FROM report_configs WHERE report_type = ?", reportType)
	if err := gdb.Exec(`INSERT INTO report_configs
		(uuid, report_type, employee_groups, config, created_at, updated_at, deleted_at)
		VALUES (?, ?, '[]', '{}', NOW(), NOW(), NOW())`, "test-revive-uuid", reportType).Error; err != nil {
		t.Fatalf("seed soft-deleted: %v", err)
	}

	h := newHandler(&core.Deps{DB: gdb, Cfg: cfg})
	config := map[string]any{
		"sections": []any{
			map[string]any{"key": "A", "label": "A. REVIVE", "groups": []any{"ALL IN"}},
		},
	}
	if err := h.saveReportConfig(reportType, nil, config, nil); err != nil {
		t.Fatalf("save after soft delete: %v", err)
	}
	loaded, err := h.loadReportConfig(reportType)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.Sections) != 1 || loaded.Sections[0].Label != "A. REVIVE" {
		t.Fatalf("sections = %+v", loaded.Sections)
	}
}

func TestReportConfigStoreIntegration(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	const reportType = "__test_m12_sections"
	t.Cleanup(func() {
		gdb.Exec("DELETE FROM report_configs WHERE report_type = ?", reportType)
	})

	h := newHandler(&core.Deps{DB: gdb, Cfg: cfg})
	config := map[string]any{
		"sections": []any{
			map[string]any{"key": "A", "label": "A. TETAP", "groups": []any{"ALL IN", "AUTO SPV"}},
			map[string]any{"key": "B", "label": "B. KOSONG", "groups": []any{}},
		},
	}
	if err := h.saveReportConfig(reportType, []string{"ALL IN"}, config, nil); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := h.loadReportConfig(reportType)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.Sections) != 2 {
		t.Fatalf("sections = %d, want 2: %+v", len(loaded.Sections), loaded.Sections)
	}
	if loaded.Sections[0].Key != "A" || loaded.Sections[0].Label != "A. TETAP" || len(loaded.Sections[0].Groups) != 2 {
		t.Fatalf("section A = %+v", loaded.Sections[0])
	}
	if len(loaded.Sections[1].Groups) != 0 {
		t.Fatalf("section B should stay empty: %+v", loaded.Sections[1])
	}
}
