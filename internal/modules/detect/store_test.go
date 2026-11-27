package detect

import (
	"os"
	"testing"
	"time"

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

func TestEnsureSchemaAddsRunMode(t *testing.T) {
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
	var n int64
	gdb.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = 'att_detect_runs'
		  AND column_name = 'mode'`).Scan(&n)
	if n != 1 {
		t.Fatalf("kolom mode tidak ada")
	}
}

func TestRunModeScoping(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	s := NewStore(gdb)
	if err := s.EnsureSchema(); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	wb := int64(990000) + time.Now().UnixNano()%100000
	params := func(mode string) RunParams {
		return RunParams{WorkBaseID: wb, PayPeriodID: 1,
			StartDate: "2026-01-01", EndDate: "2026-01-31", Mode: mode}
	}
	patUUID, err := s.InsertQueuedRun(params("pattern"))
	if err != nil {
		t.Fatalf("insert pattern: %v", err)
	}
	rosUUID, err := s.InsertQueuedRun(params("roster"))
	if err != nil {
		t.Fatalf("insert roster: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_detect_runs WHERE uuid IN (?, ?)`, patUUID, rosUUID)
	})

	pat, err := s.ActiveRun(wb, 1, "pattern")
	if err != nil || pat == nil || pat.UUID != patUUID || pat.Mode != "pattern" {
		t.Fatalf("active pattern = %+v, err %v", pat, err)
	}
	ros, err := s.ActiveRun(wb, 1, "roster")
	if err != nil || ros == nil || ros.UUID != rosUUID {
		t.Fatalf("active roster = %+v, err %v", ros, err)
	}

	gdb.Exec(`UPDATE att_detect_runs SET status = 'done' WHERE uuid IN (?, ?)`, patUUID, rosUUID)
	if err := s.MarkSuperseded(wb, 1, patUUID, "pattern"); err != nil {
		t.Fatalf("supersede: %v", err)
	}
	var rosterStatus string
	gdb.Raw(`SELECT status FROM att_detect_runs WHERE uuid = ?`, rosUUID).Scan(&rosterStatus)
	if rosterStatus != "done" {
		t.Fatalf("roster ikut tersuperseded: %s", rosterStatus)
	}
	latest, err := s.LatestDoneRun(wb, 1, "roster")
	if err != nil || latest == nil || latest.UUID != rosUUID || latest.Mode != "roster" {
		t.Fatalf("latest roster = %+v, err %v", latest, err)
	}
}

func TestEmployeeRosterShiftHints(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Date       string `gorm:"column:day"`
		Overnight  bool   `gorm:"column:is_overnight"`
	}
	gdb.Raw(`SELECT r.employee_id, DATE_FORMAT(r.date,'%Y-%m-%d') AS day, s.is_overnight
		FROM sch_employee_shift_rosters r JOIN sch_shifts s ON s.id = r.shift_id
		WHERE r.date BETWEEN '2026-09-25' AND '2026-10-24'
		  AND s.work_hour_start IS NOT NULL AND s.work_hour_end IS NOT NULL
		  AND NOT (s.work_hour_start = '00:00:00' AND s.work_hour_end = '00:00:00')
		ORDER BY r.date, r.id LIMIT 1`).Scan(&probe)
	if probe.EmployeeID == 0 {
		t.Skip("tidak ada roster contoh")
	}
	start := time.Date(2026, 9, 25, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 10, 24, 0, 0, 0, 0, time.Local)
	hints, err := NewStore(gdb).EmployeeRosterShiftHints([]int64{probe.EmployeeID}, start, end)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := hints[probe.EmployeeID].ByDate[probe.Date]
	if !ok {
		t.Fatalf("tanggal %s tidak ada di ByDate", probe.Date)
	}
	if got.DayOnly == got.NightOnly {
		t.Fatalf("hint harus tepat satu arah: %+v (is_overnight=%v)", got, probe.Overnight)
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
