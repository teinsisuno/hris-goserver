package attendance

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"
)

// hitungScratch holds the ids of the rows created by seedHitungLemburScratch so
// the test can clean up exactly what it created.
type hitungScratch struct {
	workBaseID   int64
	employeeID   int64
	historyID    int64
	patternID    int64
	rosterID     int64
	prepareID    int64
	employeeCode string
	patternCode  string
}

// cleanHitungLemburJobs deletes only the jobs created for one test scope.
func cleanHitungLemburJobs(t *testing.T, gdb *gorm.DB, wb int64, start, end string) {
	t.Helper()
	if err := gdb.Exec(`DELETE FROM attendance_jobs
		WHERE type = ? AND work_base_id = ? AND start_date = ? AND end_date = ?`,
		jobTypeHitungLembur, wb, start, end).Error; err != nil {
		t.Logf("cleanup jobs %s..%s (wb %d): %v", start, end, wb, err)
	}
}

// seedHitungLemburScratch creates the scratch rows with the default 08:00
// check-in used by the atomic and rollback tests.
func seedHitungLemburScratch(t *testing.T, gdb *gorm.DB, date string) hitungScratch {
	t.Helper()
	return seedHitungLemburScratchWith(t, gdb, date, "08:00:00")
}

// seedHitungLemburScratchWith creates a scratch employee, work history, work
// pattern, roster and prepare row for one date. checkIn is the HH:MM:SS time
// stored on the prepare row (check-out is always 18:00:00). Every row is
// removed on t.Cleanup in reverse dependency order.
func seedHitungLemburScratchWith(t *testing.T, gdb *gorm.DB, date, checkIn string) hitungScratch {
	t.Helper()
	nano := time.Now().UnixNano()
	s := hitungScratch{
		employeeCode: fmt.Sprintf("IT-LEMBUR-%d", nano),
		patternCode:  fmt.Sprintf("IT-LEMBUR-P-%d", nano),
	}

	if err := gdb.Raw(`SELECT id FROM work_bases ORDER BY id LIMIT 1`).Scan(&s.workBaseID).Error; err != nil {
		t.Fatalf("work base: %v", err)
	}
	if s.workBaseID == 0 {
		t.Fatal("dev database has no work base")
	}

	empUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO employees
		(uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT Lembur Scratch', 1, NOW(), NOW())`,
		empUUID, s.employeeCode).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	if err := gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, s.employeeCode).
		Scan(&s.employeeID).Error; err != nil || s.employeeID == 0 {
		t.Fatalf("employee id: %v (id=%d)", err, s.employeeID)
	}
	t.Cleanup(func() {
		if err := gdb.Exec(`DELETE FROM employees WHERE id = ?`, s.employeeID).Error; err != nil {
			t.Logf("cleanup employee %d: %v", s.employeeID, err)
		}
	})

	histUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, work_base_id, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, '2098-01-01', NULL, NOW(), NOW())`,
		histUUID, s.employeeID, s.workBaseID).Error; err != nil {
		t.Fatalf("insert work history: %v", err)
	}
	if err := gdb.Raw(`SELECT id FROM employee_work_histories WHERE uuid = ?`, histUUID).
		Scan(&s.historyID).Error; err != nil || s.historyID == 0 {
		t.Fatalf("work history id: %v (id=%d)", err, s.historyID)
	}
	t.Cleanup(func() {
		if err := gdb.Exec(`DELETE FROM employee_work_histories WHERE id = ?`, s.historyID).Error; err != nil {
			t.Logf("cleanup work history %d: %v", s.historyID, err)
		}
	})

	wpUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO sch_work_patterns
		(uuid, code, name, employee_type, work_day, sat_type, work_day_hours, half_day_hours,
		 is_active, created_at, updated_at)
		VALUES (?, ?, 'IT Lembur Scratch', 'FIXED', 5, 'half', 9, 6, 1, NOW(), NOW())`,
		wpUUID, s.patternCode).Error; err != nil {
		t.Fatalf("insert work pattern: %v", err)
	}
	if err := gdb.Raw(`SELECT id FROM sch_work_patterns WHERE code = ?`, s.patternCode).
		Scan(&s.patternID).Error; err != nil || s.patternID == 0 {
		t.Fatalf("work pattern id: %v (id=%d)", err, s.patternID)
	}
	t.Cleanup(func() {
		if err := gdb.Exec(`DELETE FROM sch_work_patterns WHERE id = ?`, s.patternID).Error; err != nil {
			t.Logf("cleanup work pattern %d: %v", s.patternID, err)
		}
	})

	var shiftID int64
	if err := gdb.Raw(`SELECT id FROM sch_shifts
		WHERE deleted_at IS NULL AND work_hour_start IS NOT NULL ORDER BY id LIMIT 1`).
		Scan(&shiftID).Error; err != nil || shiftID == 0 {
		t.Fatalf("pick shift: %v (id=%d)", err, shiftID)
	}

	rosterUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO sch_employee_shift_rosters
		(uuid, employee_id, shift_id, work_pattern_id, date, shift_code, work_pattern_type,
		 external_code, is_holiday, is_sat, is_sun, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 'P', 'FIXED', 'P', 0, 0, 0, 'scheduled', NOW(), NOW())`,
		rosterUUID, s.employeeID, shiftID, s.patternID, date).Error; err != nil {
		t.Fatalf("insert roster: %v", err)
	}
	if err := gdb.Raw(`SELECT id FROM sch_employee_shift_rosters WHERE uuid = ?`, rosterUUID).
		Scan(&s.rosterID).Error; err != nil || s.rosterID == 0 {
		t.Fatalf("roster id: %v (id=%d)", err, s.rosterID)
	}
	t.Cleanup(func() {
		if err := gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE id = ?`, s.rosterID).Error; err != nil {
			t.Logf("cleanup roster %d: %v", s.rosterID, err)
		}
	})

	prepUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO att_prepares
		(uuid, employee_id, date, periode_start, periode_end, check_in, check_out,
		 schedule_in, schedule_out, overtime, lm, overtime_count, lm_count, late_minutes,
		 hari_kerja, status, review_status, is_locked, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '08:00:00', '21:00:00', 0, 0, 0, 0, 0,
		        1.00, 'hadir', 'cek', 0, NOW(), NOW())`,
		prepUUID, s.employeeID, date, date, date, date+" "+checkIn, date+" 18:00:00").Error; err != nil {
		t.Fatalf("insert prepare: %v", err)
	}
	if err := gdb.Raw(`SELECT id FROM att_prepares WHERE uuid = ?`, prepUUID).
		Scan(&s.prepareID).Error; err != nil || s.prepareID == 0 {
		t.Fatalf("prepare id: %v (id=%d)", err, s.prepareID)
	}
	t.Cleanup(func() {
		if err := gdb.Exec(`DELETE FROM att_prepares WHERE id = ?`, s.prepareID).Error; err != nil {
			t.Logf("cleanup prepare %d: %v", s.prepareID, err)
		}
	})

	return s
}

type hitungJobSnapshot struct {
	Status    string         `gorm:"column:status"`
	Processed int            `gorm:"column:processed"`
	Total     int            `gorm:"column:total"`
	Message   sql.NullString `gorm:"column:message"`
}

type hitungPrepareSnapshot struct {
	LateMinutes   int `gorm:"column:late_minutes"`
	LM            int `gorm:"column:lm"`
	LMCount       int `gorm:"column:lm_count"`
	Overtime      int `gorm:"column:overtime"`
	OvertimeCount int `gorm:"column:overtime_count"`
}

func readHitungJob(t *testing.T, gdb *gorm.DB, jobID string) hitungJobSnapshot {
	t.Helper()
	var job hitungJobSnapshot
	if err := gdb.Raw(`SELECT status, processed, total, message FROM attendance_jobs
		WHERE uuid = ?`, jobID).Scan(&job).Error; err != nil {
		t.Fatalf("read job %s: %v", jobID, err)
	}
	return job
}

func readHitungPrepare(t *testing.T, gdb *gorm.DB, prepareID int64) hitungPrepareSnapshot {
	t.Helper()
	var p hitungPrepareSnapshot
	if err := gdb.Raw(`SELECT late_minutes, lm, lm_count, overtime, overtime_count
		FROM att_prepares WHERE id = ?`, prepareID).Scan(&p).Error; err != nil {
		t.Fatalf("read prepare %d: %v", prepareID, err)
	}
	return p
}

func TestHitungLemburEffectiveMax(t *testing.T) {
	maxByDay := map[string]any{"workday": 120, "saturday": 90, "sunday_holiday": 60}

	cases := []struct {
		name   string
		day    timeDayKind
		exempt bool
		want   int
	}{
		{name: "workday keeps cap even when exempt", day: dayWorkday, exempt: true, want: 120},
		{name: "saturday keeps cap even when exempt", day: daySaturday, exempt: true, want: 90},
		{name: "sunday exempt gets no cap", day: daySunday, exempt: true, want: 0},
		{name: "holiday exempt gets no cap", day: dayHoliday, exempt: true, want: 0},
		{name: "sunday non-exempt gets cap", day: daySunday, exempt: false, want: 60},
		{name: "holiday non-exempt gets cap", day: dayHoliday, exempt: false, want: 60},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hitungLemburEffectiveMax(maxByDay, tc.day, tc.exempt); got != tc.want {
				t.Errorf("hitungLemburEffectiveMax(%v, exempt=%v) = %d, want %d",
					tc.day, tc.exempt, got, tc.want)
			}
		})
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungLemburJobAtomic -v
func TestHitungLemburJobAtomic(t *testing.T) {
	gdb, h := jobTestDB(t)
	const date = "2099-01-05" // Monday

	s := seedHitungLemburScratch(t, gdb, date)
	cleanHitungLemburJobs(t, gdb, s.workBaseID, date, date)
	t.Cleanup(func() { cleanHitungLemburJobs(t, gdb, s.workBaseID, date, date) })

	ids := h.employeeIDsInWorkBasePeriod(s.workBaseID, date, date)
	total := h.countHitungLemburPrepares(ids, date, date)
	if total != 1 {
		t.Fatalf("count in scope = %d, want 1", total)
	}

	jobID, err := h.startJob(jobTypeHitungLembur, s.workBaseID, 0, date, date, total)
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}

	h.runHitungLemburJob(jobID, date, date, s.workBaseID, 0)

	job := readHitungJob(t, gdb, jobID)
	if job.Status != "done" {
		t.Fatalf("job status = %q, want done (message %q)", job.Status, job.Message.String)
	}
	if job.Processed != 1 || job.Total != 1 {
		t.Fatalf("job processed/total = %d/%d, want 1/1", job.Processed, job.Total)
	}

	// rule_2 on a workday: 08:00 -> 18:00 = 600 minutes, 9h work day = 540.
	p := readHitungPrepare(t, gdb, s.prepareID)
	if p.Overtime != 60 {
		t.Errorf("overtime = %d, want 60", p.Overtime)
	}
	if p.LM != 0 {
		t.Errorf("lm = %d, want 0", p.LM)
	}
	if p.LateMinutes != 0 {
		t.Errorf("late_minutes = %d, want 0", p.LateMinutes)
	}
	if p.LMCount != 0 {
		t.Errorf("lm_count = %d, want 0", p.LMCount)
	}
	if p.OvertimeCount <= 0 {
		t.Errorf("overtime_count = %d, want > 0 (global workday overtime rule)", p.OvertimeCount)
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungLemburJobExcludedEmployee -v
func TestHitungLemburJobExcludedEmployee(t *testing.T) {
	gdb, h := jobTestDB(t)
	h = newHandler(h.deps)
	const (
		date     = "2099-01-26" // Monday
		pageUmOv = "hitung-lembur-um-ov"
	)

	s := seedHitungLemburScratch(t, gdb, date)
	cleanHitungLemburJobs(t, gdb, s.workBaseID, date, date)
	t.Cleanup(func() { cleanHitungLemburJobs(t, gdb, s.workBaseID, date, date) })

	backup := backupAttendanceConfigs(t, gdb, pageUmOv)
	t.Cleanup(func() { restoreAttendanceConfigs(t, gdb, []string{pageUmOv}, backup) })
	payload := fmt.Sprintf(`{"source_group_label":"PERHITUNGAN","excluded_employee_ids":[%d],"by_label":{}}`, s.employeeID)
	if err := gdb.Exec(`DELETE FROM attendance_configs WHERE page = ?`, pageUmOv).Error; err != nil {
		t.Fatalf("delete um-ov config: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO attendance_configs
		(uuid, scope_type, version, page, config, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, NOW(), NOW())`, randomUUID(), pageUmOv, payload).Error; err != nil {
		t.Fatalf("insert um-ov config: %v", err)
	}

	ids := h.employeeIDsInWorkBasePeriod(s.workBaseID, date, date)
	total := h.countHitungLemburPrepares(ids, date, date)
	if total != 1 {
		t.Fatalf("count in scope = %d, want 1", total)
	}
	jobID, err := h.startJob(jobTypeHitungLembur, s.workBaseID, 0, date, date, total)
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}
	h.runHitungLemburJob(jobID, date, date, s.workBaseID, 0)

	if job := readHitungJob(t, gdb, jobID); job.Status != "done" {
		t.Fatalf("job status = %q, want done (message %q)", job.Status, job.Message.String)
	}
	p := readHitungPrepare(t, gdb, s.prepareID)
	if p.Overtime != 0 || p.LM != 0 || p.OvertimeCount != 0 || p.LMCount != 0 || p.LateMinutes != 0 {
		t.Fatalf("excluded prepare = %+v, want all zeros", p)
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungLemburJobRollback -v
func TestHitungLemburJobRollback(t *testing.T) {
	gdb, h := jobTestDB(t)
	const date = "2099-01-12" // Monday, separate range from the atomic test

	s := seedHitungLemburScratch(t, gdb, date)
	cleanHitungLemburJobs(t, gdb, s.workBaseID, date, date)
	t.Cleanup(func() { cleanHitungLemburJobs(t, gdb, s.workBaseID, date, date) })

	if err := gdb.Exec(`UPDATE att_prepares
		SET overtime = 999, lm = 888, overtime_count = 111, lm_count = 222, late_minutes = 333
		WHERE id = ?`, s.prepareID).Error; err != nil {
		t.Fatalf("seed rollback values: %v", err)
	}

	ids := h.employeeIDsInWorkBasePeriod(s.workBaseID, date, date)
	total := h.countHitungLemburPrepares(ids, date, date)
	if total != 1 {
		t.Fatalf("count in scope = %d, want 1", total)
	}

	jobID, err := h.startJob(jobTypeHitungLembur, s.workBaseID, 0, date, date, total)
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}

	hitungLemburBeforeCommit = func() error { return errors.New("forced rollback") }
	defer func() { hitungLemburBeforeCommit = nil }()

	h.runHitungLemburJob(jobID, date, date, s.workBaseID, 0)

	job := readHitungJob(t, gdb, jobID)
	if job.Status != "failed" {
		t.Fatalf("job status = %q, want failed (message %q)", job.Status, job.Message.String)
	}

	p := readHitungPrepare(t, gdb, s.prepareID)
	if p.Overtime != 999 || p.LM != 888 || p.OvertimeCount != 111 || p.LMCount != 222 || p.LateMinutes != 333 {
		t.Fatalf("prepare changed after rollback: %+v, want overtime=999 lm=888 overtime_count=111 lm_count=222 late_minutes=333", p)
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestShiftFamily -v
func TestShiftFamily(t *testing.T) {
	_, h := jobTestDB(t)

	cases := []struct {
		code string
		want string
	}{
		{"P1", "P"},
		{"S4", "S"},
		{"ML3", "ML"},
		{"M", "M"}, // root family
		{"UNKNOWN", ""},
	}
	for _, tc := range cases {
		if got := h.shiftFamily(tc.code); got != tc.want {
			t.Errorf("shiftFamily(%q) = %q, want %q", tc.code, got, tc.want)
		}
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungLemburJobRuleSelection -v
func TestHitungLemburJobRuleSelection(t *testing.T) {
	gdb, h := jobTestDB(t)
	const (
		date          = "2099-01-19" // Monday, distinct from the other job tests
		pageKalkulasi = "hitung-lembur-kalkulasi-ov"
		pageGeneral   = "hitung-lembur-general"
	)

	// Never leave the development configs altered.
	backup := backupAttendanceConfigs(t, gdb, pageKalkulasi, pageGeneral)
	t.Cleanup(func() {
		restoreAttendanceConfigs(t, gdb, []string{pageKalkulasi, pageGeneral}, backup)
	})

	// 08:15 check-in vs 08:00 schedule: rule_1 lateness depends on the shift
	// tolerance, while rule_2 would ignore it entirely.
	s := seedHitungLemburScratchWith(t, gdb, date, "08:15:00")
	cleanHitungLemburJobs(t, gdb, s.workBaseID, date, date)
	t.Cleanup(func() { cleanHitungLemburJobs(t, gdb, s.workBaseID, date, date) })

	kalkulasiJSON := fmt.Sprintf(`{"rules": {"%s": {"P": "rule_1"}}}`, s.patternCode)
	generalJSON := `{"late_tolerance_minutes": 0,
		"max_overtime_minutes": {"workday": 0, "saturday": 0, "sunday_holiday": 0},
		"incentive_group_label": "MANAJEMEN GAJI", "incentive_by_label": {}}`
	if err := gdb.Exec(`DELETE FROM attendance_configs WHERE page IN (?, ?)`,
		pageKalkulasi, pageGeneral).Error; err != nil {
		t.Fatalf("delete existing configs: %v", err)
	}
	for page, payload := range map[string]string{pageKalkulasi: kalkulasiJSON, pageGeneral: generalJSON} {
		if err := gdb.Exec(`INSERT INTO attendance_configs
			(uuid, scope_type, version, page, config, created_at, updated_at)
			VALUES (?, 'instance', 1, ?, ?, NOW(), NOW())`,
			randomUUID(), page, payload).Error; err != nil {
			t.Fatalf("insert scratch config %s: %v", page, err)
		}
	}

	var shiftTolerance int
	if err := gdb.Raw(`SELECT s.tolerance_minutes FROM sch_employee_shift_rosters r
		JOIN sch_shifts s ON s.id = r.shift_id WHERE r.id = ?`, s.rosterID).
		Scan(&shiftTolerance).Error; err != nil {
		t.Fatalf("read shift tolerance: %v", err)
	}

	late := 15 - shiftTolerance
	if late < 0 {
		late = 0
	}
	wpID := s.patternID
	calcCfg := h.calculatorConfig(&wpID)
	overtimeSetting := h.settingConfig("attendance_overtime_setting")
	interval := roundingValue(overtimeSetting, calcCfg, "rounding_interval", 30)
	threshold := roundingValue(overtimeSetting, calcCfg, "rounding_threshold", 5)
	// rule_1: total = (schedule_in -> check_out) - late = 600 - late.
	wantOvertime := roundUpInterval((600-late)-540, interval, threshold)
	// rule_2 would ignore lateness and use check_in -> check_out = 585.
	rule2Overtime := roundUpInterval(585-540, interval, threshold)

	ids := h.employeeIDsInWorkBasePeriod(s.workBaseID, date, date)
	total := h.countHitungLemburPrepares(ids, date, date)
	if total != 1 {
		t.Fatalf("count in scope = %d, want 1", total)
	}

	jobID, err := h.startJob(jobTypeHitungLembur, s.workBaseID, 0, date, date, total)
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}

	h.runHitungLemburJob(jobID, date, date, s.workBaseID, 0)

	job := readHitungJob(t, gdb, jobID)
	if job.Status != "done" {
		t.Fatalf("job status = %q, want done (message %q)", job.Status, job.Message.String)
	}

	p := readHitungPrepare(t, gdb, s.prepareID)
	if p.LateMinutes != late {
		t.Errorf("late_minutes = %d, want %d (rule_1, shift tolerance %d)", p.LateMinutes, late, shiftTolerance)
	}
	if p.Overtime != wantOvertime {
		t.Errorf("overtime = %d, want %d (rule_1: 600 - %d lateness - 540)", p.Overtime, wantOvertime, late)
	}
	// The default rule_2 result is late=0, overtime=45. If the runner produced
	// exactly that, the configured rule_1 was not selected.
	if p.LateMinutes == 0 && p.Overtime == rule2Overtime {
		t.Errorf("result equals rule_2 (late=0, overtime=%d); rule_1 was not selected", rule2Overtime)
	}
}
