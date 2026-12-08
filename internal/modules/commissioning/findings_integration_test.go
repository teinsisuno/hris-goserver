package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestFindingLifecycleBlocksAndUnblocksGate(t *testing.T) {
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

	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemFail, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	finding, err := h.createFindingRecord(session.ID, item.ID, "P0", "gejala", "harapan", "dev", nil, 7)
	if err != nil {
		t.Fatal(err)
	}
	if finding.Code != "K-001" {
		t.Fatalf("code = %s", finding.Code)
	}
	if err := h.updateFindingRecord(session.ID, finding.ID, map[string]any{"status": "fixed"}, 7); err != nil {
		t.Fatal(err)
	}
	detail, _ := h.loadSessionDetail(session.ID)
	if detail.Progress.Ready {
		t.Fatal("P0 fixed belum verified tidak boleh siap")
	}
	if err := h.updateFindingRecord(session.ID, finding.ID, map[string]any{"status": "verified"}, 8); err != nil {
		t.Fatal(err)
	}
	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemPass, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.updateItemRecord(session.ID, item.ID, "hr", ItemPass, "", item.LockVersion, 8); err != nil {
		t.Fatal(err)
	}
	detail, _ = h.loadSessionDetail(session.ID)
	if !detail.Progress.Ready {
		t.Fatalf("setelah verified + pass gate harus siap: %+v", detail.Progress)
	}
}

func TestSignRejectsFailWithP2(t *testing.T) {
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

	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemFail, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.updateItemRecord(session.ID, item.ID, "hr", ItemPass, "", item.LockVersion, 8); err != nil {
		t.Fatal(err)
	}
	if _, err := h.createFindingRecord(session.ID, item.ID, "P2", "gejala", "harapan", "dev", nil, 7); err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "dev", "Dev", "draw", testPNG(t), 7, "", ""); err == nil {
		t.Fatal("tanda tangan harus ditolak saat masih ada item fail")
	}
}

func TestFindingUpdateLockedSession(t *testing.T) {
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

	finding, err := h.createFindingRecord(session.ID, item.ID, "P2", "gejala", "harapan", "dev", nil, 7)
	if err != nil {
		t.Fatal(err)
	}
	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemPass, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	item, err = h.updateItemRecord(session.ID, item.ID, "hr", ItemPass, "", item.LockVersion, 8)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "dev", "Dev", "draw", testPNG(t), 7, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "hr", "HR", "draw", testPNG(t), 8, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.updateFindingRecord(session.ID, finding.ID, map[string]any{"priority": "P1"}, 8); err == nil {
		t.Fatal("temuan tidak boleh diubah setelah sesi selesai")
	}
}
