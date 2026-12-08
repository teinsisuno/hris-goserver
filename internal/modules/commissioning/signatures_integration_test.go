package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestSignCompletesSessionAndLocksItems(t *testing.T) {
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
	item, err = h.updateItemRecord(session.ID, item.ID, "hr", ItemPass, "", item.LockVersion, 8)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "dev", "Dev Satu", "draw", testPNG(t), 7, "127.0.0.1", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.updateItemRecord(session.ID, item.ID, "dev", ItemFail, "", item.LockVersion, 7); err == nil {
		t.Fatal("item harus terkunci setelah tanda tangan pertama")
	}
	if err := h.signRecord(session.ID, "hr", "HR Satu", "upload", testPNG(t), 8, "127.0.0.1", "test"); err != nil {
		t.Fatal(err)
	}
	s, err := h.loadSession(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != StatusCompleted {
		t.Fatalf("status = %s, want completed", s.Status)
	}
	var active int64
	gdb.Table("commissioning_signatures").Where("session_id = ? AND revoked_at IS NULL", session.ID).Count(&active)
	if active != 2 {
		t.Fatalf("signature aktif = %d, want 2", active)
	}
}

func TestConcurrentSignaturesDifferentParties(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, _ := seedOneItemSession(t, gdb)
	t.Cleanup(func() { cleanupSession(t, gdb, session.ID) })
	if err := gdb.Exec(`UPDATE commissioning_session_items
		SET dev_status = 'pass', hr_status = 'pass' WHERE session_id = ?`, session.ID).Error; err != nil {
		t.Fatal(err)
	}
	h.refreshSessionGate(session.ID)

	errs := make(chan error, 2)
	go func() { errs <- h.signRecord(session.ID, "dev", "Dev", "draw", testPNG(t), 7, "", "") }()
	go func() { errs <- h.signRecord(session.ID, "hr", "HR", "draw", testPNG(t), 8, "", "") }()
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("sign concurrent: %v", err)
		}
	}
	s, err := h.loadSession(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != StatusCompleted {
		t.Fatalf("status = %s, want completed", s.Status)
	}
}

func TestConcurrentSignaturesSameParty(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, _ := seedOneItemSession(t, gdb)
	t.Cleanup(func() { cleanupSession(t, gdb, session.ID) })
	if err := gdb.Exec(`UPDATE commissioning_session_items
		SET dev_status = 'pass', hr_status = 'pass' WHERE session_id = ?`, session.ID).Error; err != nil {
		t.Fatal(err)
	}
	h.refreshSessionGate(session.ID)

	errs := make(chan error, 2)
	go func() { errs <- h.signRecord(session.ID, "dev", "Dev A", "draw", testPNG(t), 7, "", "") }()
	go func() { errs <- h.signRecord(session.ID, "dev", "Dev B", "draw", testPNG(t), 7, "", "") }()
	succeeded, conflicted := 0, 0
	for i := 0; i < 2; i++ {
		if err := <-errs; err == nil {
			succeeded++
		} else {
			conflicted++
		}
	}
	if succeeded != 1 || conflicted != 1 {
		t.Fatalf("succeeded=%d conflicted=%d, want 1/1", succeeded, conflicted)
	}
	var active int64
	gdb.Table("commissioning_signatures").
		Where("session_id = ? AND party = 'dev' AND revoked_at IS NULL", session.ID).Count(&active)
	if active != 1 {
		t.Fatalf("signature dev aktif = %d, want 1", active)
	}
}
