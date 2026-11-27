package detect

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	"hris/internal/modules/detect/engine"
)

// seedDetectRun creates an isolated work base, period, employee, membership,
// work history, two raw scans, and a queued run for the given date.
func seedDetectRun(t *testing.T, gdb *gorm.DB, date, in, out string) string {
	t.Helper()
	suffix := fmt.Sprintf("%010d", time.Now().UnixNano()%10000000000)
	wbCode := "DT" + suffix
	periodUUID := randomUUID()
	empCode := "DTE" + suffix

	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT Detect WB', 'plant', 1, NOW(), NOW())`, randomUUID(), wbCode).Error; err != nil {
		t.Fatalf("work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)

	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (?, 'IT Detect Period', 2099, 1, 'active', ?, ?, 0, NOW(), NOW())`,
		periodUUID, date, date).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE uuid = ?`, periodUUID).Scan(&periodID)

	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT Detect', 1, NOW(), NOW())`, randomUUID(), empCode).Error; err != nil {
		t.Fatalf("employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)

	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, work_base_id, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, '2000-01-01', NULL, NOW(), NOW())`, randomUUID(), empID, wbID).Error; err != nil {
		t.Fatalf("work history: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), empID, periodID, wbID).Error; err != nil {
		t.Fatalf("membership: %v", err)
	}
	for _, clock := range []string{in, out} {
		if err := gdb.Exec(`INSERT INTO att_raw_logs
			(uuid, pin, employee_code, scan_datetime, is_processed, created_at, updated_at)
			VALUES (?, ?, ?, ?, 0, NOW(), NOW())`, randomUUID(), empCode, empCode, date+" "+clock).Error; err != nil {
			t.Fatalf("raw log: %v", err)
		}
	}

	runUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO att_detect_runs
		(uuid, work_base_id, pay_period_id, start_date, end_date, status)
		VALUES (?, ?, ?, ?, ?, 'queued')`, runUUID, wbID, periodID, date, date).Error; err != nil {
		t.Fatalf("run: %v", err)
	}

	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_detect_anomalies WHERE run_id = (SELECT id FROM att_detect_runs WHERE uuid = ?)`, runUUID)
		gdb.Exec(`DELETE FROM att_detect_sessions WHERE run_id = (SELECT id FROM att_detect_runs WHERE uuid = ?)`, runUUID)
		gdb.Exec(`DELETE FROM att_detect_profiles WHERE run_id = (SELECT id FROM att_detect_runs WHERE uuid = ?)`, runUUID)
		gdb.Exec(`DELETE FROM att_detect_runs WHERE uuid = ?`, runUUID)
		gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code = ?`, empCode)
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})
	return runUUID
}

func TestExecuteRunWritesSessions(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}, store: NewStore(gdb), cfg: engine.DefaultConfig()}
	_ = h.store.EnsureSchema()

	uuid := seedDetectRun(t, gdb, "2026-10-01", "08:00:00", "17:00:00")
	h.executeRun(uuid)

	run, err := h.store.GetRun(uuid)
	if err != nil || run.Status != "done" {
		t.Fatalf("run = %+v err=%v", run, err)
	}
	sessions, _ := h.store.LoadStoredSessions(uuid)
	if len(sessions) != 1 {
		t.Fatalf("sessions = %d", len(sessions))
	}
}

func TestNormalizeRunMode(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "pattern", true},
		{"pattern", "pattern", true},
		{"roster", "roster", true},
		{"ROSTER", "", false},
		{"lain", "", false},
	} {
		got, ok := normalizeRunMode(c.in)
		if got != c.want || ok != c.ok {
			t.Fatalf("normalizeRunMode(%q) = (%q,%v), want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestMergeRosterHints(t *testing.T) {
	pattern := map[int64]engine.ShiftHint{
		1: {DayOnly: true},
		2: {NightOnly: true},
	}
	roster := map[int64]engine.ShiftHint{
		1: {ByDate: map[string]engine.ShiftHint{"2026-09-29": {NightOnly: true}}},
	}
	got := mergeRosterHints(pattern, roster)
	if !got[1].DayOnly || !got[1].ByDate["2026-09-29"].NightOnly {
		t.Fatalf("hint 1 = %+v", got[1])
	}
	if !got[2].NightOnly || len(got[2].ByDate) != 0 {
		t.Fatalf("hint 2 = %+v", got[2])
	}
	if _, ok := pattern[1].ByDate["2026-09-29"]; ok {
		t.Fatalf("merge mengubah peta pola")
	}
}

func TestPeriodHintsFor(t *testing.T) {
	pattern := map[int64]engine.ShiftHint{1: {DayOnly: true}}
	roster := map[int64]engine.ShiftHint{
		1: {ByDate: map[string]engine.ShiftHint{"2026-09-29": {NightOnly: true}}},
	}
	boom := func() (map[int64]engine.ShiftHint, error) { return nil, errors.New("boom") }

	got, err := periodHintsFor("pattern", pattern, boom)
	if err != nil || !got[1].DayOnly {
		t.Fatalf("mode pattern tidak boleh memanggil roster: got=%+v err=%v", got, err)
	}
	if _, err := periodHintsFor("roster", pattern, boom); err == nil {
		t.Fatal("kegagalan memuat roster harus diteruskan")
	}
	got, err = periodHintsFor("roster", pattern, func() (map[int64]engine.ShiftHint, error) {
		return roster, nil
	})
	if err != nil || !got[1].DayOnly || !got[1].ByDate["2026-09-29"].NightOnly {
		t.Fatalf("hasil merge = %+v, err %v", got, err)
	}
}
