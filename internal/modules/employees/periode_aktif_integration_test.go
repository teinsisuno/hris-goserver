package employees

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestPeriodeAktifTracksNewestPeriod verifies the invariant behind
// employee_work_histories.periode_aktif: the newest period by start_date/id is
// always active, regardless of end_date, and every other period is inactive.
func TestPeriodeAktifTracksNewestPeriod(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	if _, err := db.SeedKonstanta(gdb); err != nil {
		t.Fatalf("seed konstanta: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newHistoricalFixture(t, gdb)
	defer func() {
		gdb.Exec(`DELETE FROM employee_terminations WHERE employee_id = ?`, fx.id)
		fx.cleanup()
	}()

	flag := func(id int64) int64 {
		var v int64
		gdb.Raw(`SELECT periode_aktif FROM employee_work_histories WHERE id = ?`, id).Scan(&v)
		return v
	}
	assertFlags := func(want map[int64]int64) {
		t.Helper()
		for id, wantFlag := range want {
			if got := flag(id); got != wantFlag {
				t.Errorf("periode_aktif for period %d = %d, want %d", id, got, wantFlag)
			}
		}
	}

	// A single period is active.
	initialID, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-25", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}
	assertFlags(map[int64]int64{initialID: 1})

	// A movement closes the old period and makes the new one active.
	nextID, err := h.recordMovement(fx.id, map[string]any{
		"change_reason": "promotion", "effective_date": "2026-08-01", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("movement: %v", err)
	}
	assertFlags(map[int64]int64{initialID: 0, nextID: 1})

	// An older historical period stays inactive.
	histID, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2026-05-01", "end_date": "2026-06-24", "employment_status": "contract",
	}, 1)
	if err != nil {
		t.Fatalf("historical period: %v", err)
	}
	assertFlags(map[int64]int64{histID: 0, initialID: 0, nextID: 1})

	// end_date does not matter: the newest period stays active after termination.
	if _, err := h.recordTermination(fx.id, map[string]any{
		"termination_type": "contract_end",
		"termination_date": "2026-12-31",
		"effective_date":   "2026-12-31",
	}, 1, true); err != nil {
		t.Fatalf("termination: %v", err)
	}
	assertFlags(map[int64]int64{histID: 0, initialID: 0, nextID: 1})
}

// TestPeriodeAktifSwitch covers the manual override: at most one active period,
// turning the active one off first, and a new movement taking over again.
func TestPeriodeAktifSwitch(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	if _, err := db.SeedKonstanta(gdb); err != nil {
		t.Fatalf("seed konstanta: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newHistoricalFixture(t, gdb)
	defer func() {
		gdb.Exec(`DELETE FROM employee_terminations WHERE employee_id = ?`, fx.id)
		fx.cleanup()
	}()

	flag := func(id int64) int64 {
		var v int64
		gdb.Raw(`SELECT periode_aktif FROM employee_work_histories WHERE id = ?`, id).Scan(&v)
		return v
	}

	initialID, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-25", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}

	// Turn the only active period off and on again.
	if row, err := h.setActivePeriod(fx.id, initialID, false, 1); err != nil || row.PeriodeAktif != 0 {
		t.Fatalf("turn off: row=%d err=%v", row.PeriodeAktif, err)
	}
	if row, err := h.setActivePeriod(fx.id, initialID, true, 1); err != nil || row.PeriodeAktif != 1 {
		t.Fatalf("turn on: row=%d err=%v", row.PeriodeAktif, err)
	}

	nextID, err := h.recordMovement(fx.id, map[string]any{
		"change_reason": "promotion", "effective_date": "2026-08-01", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("movement: %v", err)
	}

	// A second active period is rejected until the current one is turned off.
	if _, err := h.setActivePeriod(fx.id, initialID, true, 1); err == nil {
		t.Fatal("expected a second active period to be rejected")
	}
	if _, err := h.setActivePeriod(fx.id, nextID, false, 1); err != nil {
		t.Fatalf("turn off newest: %v", err)
	}
	if _, err := h.setActivePeriod(fx.id, initialID, true, 1); err != nil {
		t.Fatalf("activate older: %v", err)
	}
	if flag(initialID) != 1 || flag(nextID) != 0 {
		t.Fatalf("manual choice: initial=%d next=%d, want 1/0", flag(initialID), flag(nextID))
	}

	// A new period still takes over automatically.
	newerID, err := h.recordMovement(fx.id, map[string]any{
		"change_reason": "promotion", "effective_date": "2026-10-01", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("second movement: %v", err)
	}
	if flag(newerID) != 1 || flag(initialID) != 0 || flag(nextID) != 0 {
		t.Fatalf("new period should take over: newer=%d initial=%d next=%d",
			flag(newerID), flag(initialID), flag(nextID))
	}
}
