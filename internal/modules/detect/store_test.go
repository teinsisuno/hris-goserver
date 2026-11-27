package detect

import (
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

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

type rosterSlot struct {
	employeeID int64
	day        string
}

func freeRosterSlots(t *testing.T, gdb *gorm.DB, start, end time.Time, need int) []rosterSlot {
	t.Helper()
	var employees []int64
	gdb.Raw(`SELECT DISTINCT employee_id FROM sch_employee_shift_rosters
		WHERE date BETWEEN ? AND ? LIMIT 500`,
		start.Format("2006-01-02"), end.Format("2006-01-02")).Scan(&employees)
	if len(employees) == 0 {
		t.Skip("tidak ada roster contoh")
	}
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Day        string `gorm:"column:day"`
	}
	gdb.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS day
		FROM sch_employee_shift_rosters WHERE employee_id IN ? AND date BETWEEN ? AND ?`,
		employees, start.Format("2006-01-02"), end.Format("2006-01-02")).Scan(&rows)
	used := make(map[string]bool, len(rows))
	for _, r := range rows {
		used[fmt.Sprintf("%d|%s", r.EmployeeID, r.Day)] = true
	}
	slots := make([]rosterSlot, 0, need)
	for _, emp := range employees {
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			day := d.Format("2006-01-02")
			if used[fmt.Sprintf("%d|%s", emp, day)] {
				continue
			}
			slots = append(slots, rosterSlot{employeeID: emp, day: day})
			if len(slots) >= need {
				return slots
			}
		}
	}
	t.Skipf("butuh %d tanggal kosong, hanya %d tersedia", need, len(slots))
	return slots
}

func TestEnsureRunModeColumnOnLegacyTable(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	table := "att_detect_runs_legacy_test"
	gdb.Exec("DROP TABLE IF EXISTS " + table)
	if err := gdb.Exec("CREATE TABLE " + table + ` (
		id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
		status VARCHAR(20) NOT NULL DEFAULT 'queued'
	)`).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() { gdb.Exec("DROP TABLE IF EXISTS " + table) })
	if err := gdb.Exec("INSERT INTO " + table + " (status) VALUES ('done')").Error; err != nil {
		t.Fatalf("seed: %v", err)
	}

	s := NewStore(gdb)
	if err := s.ensureRunModeColumnOn(table); err != nil {
		t.Fatalf("migrasi: %v", err)
	}
	if err := s.ensureRunModeColumnOn(table); err != nil {
		t.Fatalf("migrasi kedua: %v", err)
	}

	var mode, status string
	gdb.Raw("SELECT mode, status FROM " + table + " WHERE id = 1").Row().Scan(&mode, &status)
	if mode != "pattern" || status != "done" {
		t.Fatalf("data lama berubah: mode=%q status=%q", mode, status)
	}
}

func TestEmployeeRosterShiftHintsEdgeCases(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	s := NewStore(gdb)
	start := time.Date(2026, 9, 25, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 10, 24, 0, 0, 0, 0, time.Local)
	slots := freeRosterSlots(t, gdb, start, end, 4)

	var shiftIDs []int64
	var rosterUUIDs []string
	t.Cleanup(func() {
		if len(rosterUUIDs) > 0 {
			gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE uuid IN ?`, rosterUUIDs)
		}
		if len(shiftIDs) > 0 {
			gdb.Exec(`DELETE FROM sch_shifts WHERE id IN ?`, shiftIDs)
		}
	})

	insertShift := func(from, to string, overnight, deleted bool) int64 {
		var deletedAt any
		if deleted {
			deletedAt = time.Now()
		}
		code := "TMP" + randomUUID()
		if err := gdb.Exec(`INSERT INTO sch_shifts
			(uuid, code, name, work_hour_start, work_hour_end, is_overnight, deleted_at)
			VALUES (?, ?, 'TMP HINT', ?, ?, ?, ?)`,
			randomUUID(), code, from, to, overnight, deletedAt).Error; err != nil {
			t.Fatalf("insert shift: %v", err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM sch_shifts WHERE code = ?`, code).Scan(&id)
		shiftIDs = append(shiftIDs, id)
		return id
	}
	insertRoster := func(empID int64, day string, shiftID *int64, deleted bool) {
		var deletedAt any
		if deleted {
			deletedAt = time.Now()
		}
		uuid := randomUUID()
		if err := gdb.Exec(`INSERT INTO sch_employee_shift_rosters
			(uuid, employee_id, shift_id, date, deleted_at) VALUES (?, ?, ?, ?, ?)`,
			uuid, empID, shiftID, day, deletedAt).Error; err != nil {
			t.Fatalf("insert roster: %v", err)
		}
		rosterUUIDs = append(rosterUUIDs, uuid)
	}
	hintFor := func(empID int64, day string) (bool, bool) {
		hints, err := s.EmployeeRosterShiftHints([]int64{empID}, start, end)
		if err != nil {
			t.Fatalf("hints: %v", err)
		}
		h, ok := hints[empID].ByDate[day]
		return ok, h.DayOnly
	}

	// 1. Shift yang sudah dihapus tidak dipakai.
	id := insertShift("08:00:00", "17:00:00", false, true)
	insertRoster(slots[0].employeeID, slots[0].day, &id, false)
	if ok, _ := hintFor(slots[0].employeeID, slots[0].day); ok {
		t.Fatalf("shift terhapus dipakai sebagai hint")
	}

	// 2. Baris roster yang sudah dihapus tidak dipakai.
	id = insertShift("08:00:00", "17:00:00", false, false)
	insertRoster(slots[1].employeeID, slots[1].day, &id, true)
	if ok, _ := hintFor(slots[1].employeeID, slots[1].day); ok {
		t.Fatalf("baris roster terhapus dipakai sebagai hint")
	}

	// 3. Baris cuti (shift_id NULL) diabaikan; baris kerja dipakai.
	id = insertShift("08:00:00", "17:00:00", false, false)
	insertRoster(slots[2].employeeID, slots[2].day, nil, false)
	insertRoster(slots[2].employeeID, slots[2].day, &id, false)
	if ok, dayOnly := hintFor(slots[2].employeeID, slots[2].day); !ok || !dayOnly {
		t.Fatalf("baris kerja tidak terpilih: ok=%v dayOnly=%v", ok, dayOnly)
	}

	// 4. Shift 00:00–00:00 dilewati.
	id = insertShift("00:00:00", "00:00:00", false, false)
	insertRoster(slots[3].employeeID, slots[3].day, &id, false)
	if ok, _ := hintFor(slots[3].employeeID, slots[3].day); ok {
		t.Fatalf("shift 00:00 dipakai sebagai hint")
	}
}
