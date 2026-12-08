package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestReopenRevokesSignaturesAndReturnsToProgress(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, item := seedOneItemSession(t, gdb)
	t.Cleanup(func() { cleanupSession(t, gdb, session.ID) })

	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemPass, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.updateItemRecord(session.ID, item.ID, "hr", ItemPass, "", item.LockVersion, 8); err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "dev", "Dev", "draw", testPNG(t), 7, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "hr", "HR", "draw", testPNG(t), 8, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.reopenRecord(session.ID, "salah tanda tangan", 99); err != nil {
		t.Fatal(err)
	}
	s, err := h.loadSession(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != StatusInProgress || s.ReopenCount != 1 {
		t.Fatalf("session = %+v", s)
	}
	var active int64
	gdb.Table("commissioning_signatures").Where("session_id = ? AND revoked_at IS NULL", session.ID).Count(&active)
	if active != 0 {
		t.Fatalf("signature aktif = %d", active)
	}
}
