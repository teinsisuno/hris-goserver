package detect

import (
	"os"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/db"
	"hris/internal/modules/detect/engine"
)

func TestInsertResultsRoundTrip(t *testing.T) {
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
	run := randomUUID()
	gdb.Exec(`INSERT INTO att_detect_runs (uuid, work_base_id, pay_period_id, start_date, end_date, status)
		VALUES (?, 1, 1, '2026-10-01', '2026-10-31', 'running')`, run)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_detect_sessions WHERE run_id = (SELECT id FROM att_detect_runs WHERE uuid = ?)`, run)
		gdb.Exec(`DELETE FROM att_detect_runs WHERE uuid = ?`, run)
	})
	in := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	out := time.Date(2026, 10, 1, 17, 0, 0, 0, time.Local)
	results := []engine.Result{{EmpID: 7, EmpCode: "E7", Sessions: []engine.Session{{
		EmpID: 7, EmpCode: "E7", WorkDate: time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local), Seq: 1,
		InTime: &in, OutTime: &out, Duration: 9 * time.Hour, Status: engine.StatusNormalPair,
		Type: engine.TypeMorning, Confidence: 0.91, InLogIDs: []int64{1}, OutLogIDs: []int64{2}, TapCount: 2,
	}}}}
	if err := s.InsertResults(run, results, nil); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, err := s.LoadStoredSessions(run)
	if err != nil || len(got) != 1 {
		t.Fatalf("load: %v %d", err, len(got))
	}
	if got[0].Session.Status != engine.StatusNormalPair || got[0].Session.Confidence != 0.91 {
		t.Fatalf("session = %+v", got[0].Session)
	}
}
