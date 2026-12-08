package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

func TestSeedTemplateIdempotent(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := LoadEmbeddedTemplate()
	if err != nil {
		t.Fatal(err)
	}
	reset := func() {
		gdb.Exec(`DELETE FROM commissioning_template_items WHERE template_id IN
			(SELECT id FROM commissioning_templates WHERE code = ? AND version = ?)`, tpl.Code, tpl.Version)
		gdb.Exec(`DELETE FROM commissioning_template_sections WHERE template_id IN
			(SELECT id FROM commissioning_templates WHERE code = ? AND version = ?)`, tpl.Code, tpl.Version)
		gdb.Exec(`DELETE FROM commissioning_templates WHERE code = ? AND version = ?`, tpl.Code, tpl.Version)
	}
	reset()
	t.Cleanup(reset)

	first, err := SeedTemplate(gdb, tpl, false)
	if err != nil {
		t.Fatalf("seed pertama: %v", err)
	}
	if first.Action != "created" || first.Items != 338 {
		t.Fatalf("seed pertama = %+v", first)
	}
	second, err := SeedTemplate(gdb, tpl, false)
	if err != nil {
		t.Fatalf("seed kedua: %v", err)
	}
	if second.Action != "unchanged" {
		t.Fatalf("seed kedua = %+v", second)
	}
}
