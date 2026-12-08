package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestCommissioningEndToEnd(t *testing.T) {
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
	session, err := h.createSessionRecord(seed.TemplateID, tpl, "E2E", "test", "", 7)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupSession(t, gdb, session.ID) })

	if err := gdb.Exec(`UPDATE commissioning_session_items
		SET dev_status = 'pass', hr_status = 'pass', dev_checked_by = 7, hr_checked_by = 8
		WHERE session_id = ?`, session.ID).Error; err != nil {
		t.Fatal(err)
	}
	h.refreshSessionGate(session.ID)
	detail, err := h.loadSessionDetail(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !detail.Progress.Ready || detail.Session.Status != StatusReadyToSign {
		t.Fatalf("gate belum siap: %+v status=%s", detail.Progress, detail.Session.Status)
	}

	if err := h.signRecord(session.ID, "dev", "Dev E2E", "draw", testPNG(t), 7, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "hr", "HR E2E", "upload", testPNG(t), 8, "", ""); err != nil {
		t.Fatal(err)
	}
	detail, err = h.loadSessionDetail(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Session.Status != StatusCompleted || len(detail.Signatures) != 2 {
		t.Fatalf("sesi = %s, signatures=%d", detail.Session.Status, len(detail.Signatures))
	}

	h.loadSignatureImages(&detail)
	xlsx, err := BuildSessionXLSX(detail)
	if err != nil {
		t.Fatal(err)
	}
	if xlsx == nil {
		t.Fatal("workbook nil")
	}
	pdf, err := BuildSessionPDF(detail)
	if err != nil {
		t.Fatal(err)
	}
	if len(pdf) == 0 {
		t.Fatal("pdf kosong")
	}

	if err := h.reopenRecord(session.ID, "uji reopen", 99); err != nil {
		t.Fatal(err)
	}
	reopened, err := h.loadSessionDetail(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Session.Status != StatusInProgress {
		t.Fatalf("status setelah reopen = %s", reopened.Session.Status)
	}
	if reopened.Session.SnapshotHash != "" {
		t.Fatalf("snapshot hash harus kosong setelah reopen, got %q", reopened.Session.SnapshotHash)
	}
	if len(reopened.Signatures) != 0 {
		t.Fatalf("signature aktif setelah reopen = %d", len(reopened.Signatures))
	}
	if err := h.signRecord(session.ID, "dev", "Dev E2E", "draw", testPNG(t), 7, "", ""); err != nil {
		t.Fatalf("tanda tangan ulang setelah reopen: %v", err)
	}
}
