package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

func TestCommissioningSchema(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	tables := []string{
		"commissioning_templates",
		"commissioning_template_sections",
		"commissioning_template_items",
		"commissioning_sessions",
		"commissioning_session_sections",
		"commissioning_session_items",
		"commissioning_findings",
		"commissioning_signatures",
	}
	for _, table := range tables {
		var count int
		if err := gdb.Raw(`SELECT COUNT(*) FROM information_schema.tables
			WHERE table_schema = DATABASE() AND table_name = ?`, table).Scan(&count).Error; err != nil {
			t.Fatalf("lookup %s: %v", table, err)
		}
		if count != 1 {
			t.Errorf("table %s tidak ada", table)
		}
	}

	columns := map[string][]string{
		"commissioning_template_items": {"page_no", "page_title", "process_text", "is_backfill", "sort_order"},
		"commissioning_session_items":  {"page_no", "page_title", "dev_status", "hr_status", "lock_version"},
		"commissioning_signatures":     {"party", "image_blob", "image_sha256", "snapshot_hash", "revoked_at"},
	}
	for table, names := range columns {
		for _, column := range names {
			var count int
			if err := gdb.Raw(`SELECT COUNT(*) FROM information_schema.columns
				WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
				table, column).Scan(&count).Error; err != nil {
				t.Fatalf("lookup %s.%s: %v", table, column, err)
			}
			if count != 1 {
				t.Errorf("column %s.%s tidak ada", table, column)
			}
		}
	}
}
