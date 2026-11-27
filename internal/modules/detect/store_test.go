package detect

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

func TestEnsureSchemaCreatesDetectTables(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	if err := NewStore(gdb).EnsureSchema(); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	for _, table := range []string{"att_detect_runs", "att_detect_sessions", "att_detect_profiles", "att_detect_anomalies"} {
		var n int64
		gdb.Raw(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?`, table).Scan(&n)
		if n != 1 {
			t.Fatalf("table %s missing", table)
		}
	}
}

// FinishRun tanpa ringkasan (mis. saat gagal) tidak boleh menulis string
// kosong ke kolom JSON `summary` — MySQL menolaknya dan run akan tertahan
// selamanya di status running.
func TestFinishRunWithoutSummaryStoresNull(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	s := NewStore(gdb)
	_ = s.EnsureSchema()
	uuid := randomUUID()
	gdb.Exec(`INSERT INTO att_detect_runs (uuid, work_base_id, pay_period_id, start_date, end_date, status)
		VALUES (?, 0, 0, '2026-01-01', '2026-01-31', 'running')`, uuid)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_detect_runs WHERE uuid = ?`, uuid) })

	if err := s.FinishRun(uuid, "failed", "boom", nil); err != nil {
		t.Fatalf("finish: %v", err)
	}
	var status string
	var summaryNull bool
	gdb.Raw(`SELECT status, summary IS NULL FROM att_detect_runs WHERE uuid = ?`, uuid).Row().Scan(&status, &summaryNull)
	if status != "failed" {
		t.Fatalf("status = %s, want failed", status)
	}
	if !summaryNull {
		t.Fatalf("summary bukan NULL")
	}
}

func TestRecoverStaleRunsMarksFailed(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	s := NewStore(gdb)
	_ = s.EnsureSchema()
	uuid := randomUUID()
	gdb.Exec(`INSERT INTO att_detect_runs (uuid, work_base_id, pay_period_id, start_date, end_date, status)
		VALUES (?, 0, 0, '2026-01-01', '2026-01-31', 'running')`, uuid)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_detect_runs WHERE uuid = ?`, uuid) })
	if err := s.RecoverStaleRuns(); err != nil {
		t.Fatalf("recover: %v", err)
	}
	var status string
	gdb.Raw(`SELECT status FROM att_detect_runs WHERE uuid = ?`, uuid).Scan(&status)
	if status != "failed" {
		t.Fatalf("status = %s, want failed", status)
	}
}
