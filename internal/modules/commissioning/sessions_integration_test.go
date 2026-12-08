package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestCreateSessionSnapshotsTemplate(t *testing.T) {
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
	seed, err := SeedTemplate(gdb, tpl, false)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, err := h.createSessionRecord(seed.TemplateID, tpl, "Uji", "test", "", 7)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM commissioning_session_items WHERE session_id = ?`, session.ID)
		gdb.Exec(`DELETE FROM commissioning_session_sections WHERE session_id = ?`, session.ID)
		gdb.Exec(`DELETE FROM commissioning_sessions WHERE id = ?`, session.ID)
	})
	if seed.Items != 338 {
		t.Fatalf("seed items = %d", seed.Items)
	}
	var itemCount int64
	if err := gdb.Table("commissioning_session_items").Where("session_id = ?", session.ID).Count(&itemCount).Error; err != nil {
		t.Fatal(err)
	}
	if itemCount != 338 {
		t.Fatalf("session items = %d, want 338", itemCount)
	}
	detail, err := h.loadSessionDetail(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Sections) != 16 {
		t.Fatalf("sections = %d, want 16", len(detail.Sections))
	}
	if len(detail.Sections[0].Pages) == 0 || len(detail.Sections[0].Pages[0].Items) == 0 {
		t.Fatal("detail tidak mengelompokkan item ke halaman")
	}
}

func TestLoadSessionProgressAggregates(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	readySession, readyItem := seedOneItemSession(t, gdb)
	failSession, failItem := seedOneItemSession(t, gdb)
	t.Cleanup(func() {
		cleanupSession(t, gdb, readySession.ID)
		cleanupSession(t, gdb, failSession.ID)
	})
	if err := gdb.Exec(`UPDATE commissioning_session_items
		SET dev_status = 'pass', hr_status = 'pass' WHERE id IN (?, ?)`, readyItem.ID, failItem.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Exec(`UPDATE commissioning_session_items SET dev_status = 'fail' WHERE id = ?`, failItem.ID).Error; err != nil {
		t.Fatal(err)
	}

	progress := h.loadSessionProgress([]int64{readySession.ID, failSession.ID})
	if !progress[readySession.ID].Ready {
		t.Fatalf("sesi lulus harus ready: %+v", progress[readySession.ID])
	}
	if progress[failSession.ID].Ready {
		t.Fatalf("sesi fail tidak boleh ready: %+v", progress[failSession.ID])
	}
	if len(progress[readySession.ID].Problems) != 0 {
		t.Fatalf("list progress tidak boleh membawa problems: %+v", progress[readySession.ID].Problems)
	}
}
