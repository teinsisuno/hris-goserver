package attendance

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"gorm.io/gorm"
)

// hitungUangScratch tracks the rows created by the money job tests so cleanup
// removes exactly what they created and never touches real work bases.
type hitungUangScratch struct {
	workBaseID  int64
	employeeIDs []int64
	seq         int
}

// seedHitungUangBase inserts a scratch work base. Every scratch row hangs off
// this id, so employeeIDsInPeriodMembership never returns real members.
func seedHitungUangBase(t *testing.T, gdb *gorm.DB) *hitungUangScratch {
	t.Helper()
	nano := time.Now().UnixNano()
	s := &hitungUangScratch{}
	uuid := randomUUID()
	code := fmt.Sprintf("ITUM-%012d", nano%1_000_000_000_000)
	if err := gdb.Exec(`INSERT INTO work_bases
		(uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT Uang Lembur Scratch', 'plant', 1, NOW(), NOW())`,
		uuid, code).Error; err != nil {
		t.Fatalf("insert scratch work base: %v", err)
	}
	if err := gdb.Raw(`SELECT id FROM work_bases WHERE uuid = ?`, uuid).Scan(&s.workBaseID).Error; err != nil || s.workBaseID == 0 {
		t.Fatalf("scratch work base id: %v (id=%d)", err, s.workBaseID)
	}
	return s
}

// addHitungUangEmployee creates an employee, work history, period membership,
// salary and PERHITUNGAN group row, all scoped to the scratch work base.
func addHitungUangEmployee(t *testing.T, gdb *gorm.DB, s *hitungUangScratch, periodID int64) (int64, string) {
	t.Helper()
	s.seq++
	nano := time.Now().UnixNano()
	empCode := fmt.Sprintf("IT-UM-EMP-%d-%d", nano, s.seq)
	groupCode := fmt.Sprintf("IT-UM-G-%d-%d", nano, s.seq)

	empUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO employees
		(uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT Uang Lembur Scratch', 1, NOW(), NOW())`,
		empUUID, empCode).Error; err != nil {
		t.Fatalf("insert scratch employee: %v", err)
	}
	var empID int64
	if err := gdb.Raw(`SELECT id FROM employees WHERE uuid = ?`, empUUID).Scan(&empID).Error; err != nil || empID == 0 {
		t.Fatalf("scratch employee id: %v (id=%d)", err, empID)
	}
	s.employeeIDs = append(s.employeeIDs, empID)

	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, work_base_id, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, '2026-01-01', NULL, NOW(), NOW())`,
		randomUUID(), empID, s.workBaseID).Error; err != nil {
		t.Fatalf("insert scratch work history: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`,
		randomUUID(), empID, periodID, s.workBaseID).Error; err != nil {
		t.Fatalf("insert scratch period member: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, insentif,
		 effective_date, end_date, is_latest, created_at, updated_at)
		VALUES (?, ?, 3460000, 100000, 50000, 250000, '2026-01-01', NULL, 1, NOW(), NOW())`,
		randomUUID(), empID).Error; err != nil {
		t.Fatalf("insert scratch salary: %v", err)
	}

	masterUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (?, ?, 'PERHITUNGAN', 'IT UM Scratch', ?, 1, NOW(), NOW())`,
		masterUUID, s.workBaseID, groupCode).Error; err != nil {
		t.Fatalf("insert scratch group master: %v", err)
	}
	var masterID int64
	if err := gdb.Raw(`SELECT id FROM employee_group_masters WHERE uuid = ?`, masterUUID).Scan(&masterID).Error; err != nil || masterID == 0 {
		t.Fatalf("scratch group master id: %v (id=%d)", err, masterID)
	}
	if err := gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`,
		randomUUID(), empID, masterID, s.workBaseID).Error; err != nil {
		t.Fatalf("insert scratch group member: %v", err)
	}
	return empID, groupCode
}

// insertHitungUangPrepare inserts one hadir prepare row with the stored
// overtime/count values the money job reads.
func insertHitungUangPrepare(t *testing.T, gdb *gorm.DB, employeeID int64, date string, overtime, overtimeCount int) {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO att_prepares
		(uuid, employee_id, date, periode_start, periode_end, check_in, check_out,
		 schedule_in, schedule_out, overtime, lm, overtime_count, lm_count, late_minutes,
		 hari_kerja, status, review_status, is_locked, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '08:00:00', '17:00:00', ?, 0, ?, 0, 0,
		        1.00, 'hadir', 'cek', 0, NOW(), NOW())`,
		randomUUID(), employeeID, date, date, date,
		date+" 08:00:00", date+" 17:00:00", overtime, overtimeCount).Error; err != nil {
		t.Fatalf("insert scratch prepare: %v", err)
	}
}

// replaceHitungUangConfigs removes the three money pages and inserts the test
// payloads. Callers must back the pages up first.
func replaceHitungUangConfigs(t *testing.T, gdb *gorm.DB, payloads map[string]string) {
	t.Helper()
	pages := make([]string, 0, len(payloads))
	for page := range payloads {
		pages = append(pages, page)
	}
	if err := gdb.Exec(`DELETE FROM attendance_configs WHERE page IN ?`, pages).Error; err != nil {
		t.Fatalf("delete scratch configs: %v", err)
	}
	for page, payload := range payloads {
		if err := gdb.Exec(`INSERT INTO attendance_configs
			(uuid, scope_type, version, page, config, created_at, updated_at)
			VALUES (?, 'instance', 1, ?, ?, NOW(), NOW())`,
			randomUUID(), page, payload).Error; err != nil {
			t.Fatalf("insert scratch config %s: %v", page, err)
		}
	}
}

// cleanHitungUangScratch deletes every scratch row in dependency order and then
// verifies nothing is left behind.
func cleanHitungUangScratch(t *testing.T, gdb *gorm.DB, s *hitungUangScratch) {
	t.Helper()
	if s == nil {
		return
	}
	type check struct {
		label string
		query string
		arg   any
	}
	checks := []check{}

	if len(s.employeeIDs) > 0 {
		deletes := []struct {
			label string
			query string
		}{
			{"employee_overtime", `DELETE FROM employee_overtime WHERE employee_id IN ?`},
			{"att_prepares", `DELETE FROM att_prepares WHERE employee_id IN ?`},
			{"rosters", `DELETE FROM sch_employee_shift_rosters WHERE employee_id IN ?`},
			{"group_members", `DELETE FROM employee_group_members WHERE employee_id IN ?`},
			{"period_members", `DELETE FROM employee_period_members WHERE employee_id IN ?`},
			{"salaries", `DELETE FROM employee_salaries WHERE employee_id IN ?`},
			{"work_histories", `DELETE FROM employee_work_histories WHERE employee_id IN ?`},
			{"employees", `DELETE FROM employees WHERE id IN ?`},
		}
		for _, d := range deletes {
			if err := gdb.Exec(d.query, s.employeeIDs).Error; err != nil {
				t.Logf("cleanup %s: %v", d.label, err)
			}
		}
		checks = append(checks,
			check{"employee_overtime", `SELECT COUNT(*) FROM employee_overtime WHERE employee_id IN ?`, s.employeeIDs},
			check{"att_prepares", `SELECT COUNT(*) FROM att_prepares WHERE employee_id IN ?`, s.employeeIDs},
			check{"employee_period_members", `SELECT COUNT(*) FROM employee_period_members WHERE employee_id IN ?`, s.employeeIDs},
			check{"employee_salaries", `SELECT COUNT(*) FROM employee_salaries WHERE employee_id IN ?`, s.employeeIDs},
			check{"employee_group_members", `SELECT COUNT(*) FROM employee_group_members WHERE employee_id IN ?`, s.employeeIDs},
			check{"employee_work_histories", `SELECT COUNT(*) FROM employee_work_histories WHERE employee_id IN ?`, s.employeeIDs},
			check{"employees", `SELECT COUNT(*) FROM employees WHERE id IN ?`, s.employeeIDs},
		)
	}
	if s.workBaseID > 0 {
		if err := gdb.Exec(`DELETE FROM employee_group_masters WHERE work_base_id = ?`, s.workBaseID).Error; err != nil {
			t.Logf("cleanup group masters: %v", err)
		}
		if err := gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, s.workBaseID).Error; err != nil {
			t.Logf("cleanup jobs: %v", err)
		}
		if err := gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, s.workBaseID).Error; err != nil {
			t.Logf("cleanup work base: %v", err)
		}
		checks = append(checks,
			check{"employee_group_masters", `SELECT COUNT(*) FROM employee_group_masters WHERE work_base_id = ?`, s.workBaseID},
			check{"attendance_jobs", `SELECT COUNT(*) FROM attendance_jobs WHERE work_base_id = ?`, s.workBaseID},
			check{"work_bases", `SELECT COUNT(*) FROM work_bases WHERE id = ?`, s.workBaseID},
		)
	}

	for _, c := range checks {
		var n int64
		if err := gdb.Raw(c.query, c.arg).Scan(&n).Error; err != nil {
			t.Logf("verify %s: %v", c.label, err)
			continue
		}
		if n != 0 {
			t.Errorf("cleanup left %d row(s) in %s", n, c.label)
		}
	}
	t.Logf("scratch cleanup verified: work_base=%d employees=%v", s.workBaseID, s.employeeIDs)
}

// hitungUangRowSnapshot is one employee_overtime row asserted by the tests.
type hitungUangRowSnapshot struct {
	EmployeeID   int64          `gorm:"column:employee_id"`
	Date         string         `gorm:"column:date"`
	Lembur       float64        `gorm:"column:lembur"`
	LemburHitung float64        `gorm:"column:lembur_hitung"`
	UMCode       sql.NullString `gorm:"column:um_code"`
	Nominal      float64        `gorm:"column:nominal"`
	Insentif     float64        `gorm:"column:insentif"`
	Komponen     []byte         `gorm:"column:komponen"`
}

func readHitungUangRows(t *testing.T, gdb *gorm.DB, employeeIDs []int64, periodID int64) map[string]hitungUangRowSnapshot {
	t.Helper()
	var rows []hitungUangRowSnapshot
	if err := gdb.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
			lembur, lembur_hitung, um_code, nominal, insentif, komponen
		FROM employee_overtime WHERE employee_id IN ? AND pay_periode_id = ?
		ORDER BY employee_id, date`, employeeIDs, periodID).Scan(&rows).Error; err != nil {
		t.Fatalf("read employee_overtime: %v", err)
	}
	out := map[string]hitungUangRowSnapshot{}
	for _, row := range rows {
		out[fmt.Sprintf("%d|%s", row.EmployeeID, row.Date)] = row
	}
	return out
}

func moneyClose(got, want float64) bool { return math.Abs(got-want) < 0.01 }

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungUangJobAtomic -v
func TestHitungUangJobAtomic(t *testing.T) {
	gdb, h := jobTestDB(t)

	const (
		periodID    = 11
		pageUmOv    = "hitung-lembur-um-ov"
		pageGeneral = "hitung-lembur-general"
		pageRate    = "hitung-lembur-rate-um"
	)
	pages := []string{pageUmOv, pageGeneral, pageRate}
	backup := backupAttendanceConfigs(t, gdb, pages...)
	t.Cleanup(func() { restoreAttendanceConfigs(t, gdb, pages, backup) })

	s := seedHitungUangBase(t, gdb)
	t.Cleanup(func() { cleanHitungUangScratch(t, gdb, s) })

	pb := h.periodBounds(periodID)
	if pb == nil {
		t.Fatalf("period %d bounds missing", periodID)
	}
	effectiveEnd := pb.End
	if todayStr := today(); todayStr < effectiveEnd {
		effectiveEnd = todayStr
	}

	empA, codeA := addHitungUangEmployee(t, gdb, s, periodID)
	empB, codeB := addHitungUangEmployee(t, gdb, s, periodID)

	// A Monday inside the period, avoiding national holidays.
	holidays := h.holidaySet(pb.Start, effectiveEnd)
	startT, _ := parseDate(pb.Start)
	endT, _ := parseDate(effectiveEnd)
	workDate := ""
	for d := startT; !d.After(endT); d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Monday {
			continue
		}
		if candidate := d.Format(dateLayout); !holidays[candidate] {
			workDate = candidate
			break
		}
	}
	if workDate == "" {
		t.Fatalf("no non-holiday Monday in %s..%s", pb.Start, effectiveEnd)
	}
	t.Logf("money job test work date %s, period end %s", workDate, effectiveEnd)

	insertHitungUangPrepare(t, gdb, empA, workDate, 60, 90)
	insertHitungUangPrepare(t, gdb, empB, workDate, 125, 90)

	umOvJSON := fmt.Sprintf(`{"source_group_label":"PERHITUNGAN","by_label":{"PERHITUNGAN":[
		{"code":%q,"template":"ulembur_general","days":{"workday":true,"saturday":true,"sunday_holiday":true}},
		{"code":%q,"template":"umakan_general","days":{"workday":true,"saturday":true,"sunday_holiday":true}}
	]}}`, codeA, codeB)
	generalJSON := `{"late_tolerance_minutes":0,
		"max_overtime_minutes":{"workday":0,"saturday":0,"sunday_holiday":0},
		"incentive_group_label":"PERHITUNGAN","incentive_by_label":{}}`
	rateJSON := `{"rates":{"ALLIN":{"weekday":15000,"sabtu_dua":50000,"sabtu_full":100000,
		"minggu_half":100000,"minggu_full":200000}},
		"technician_rates":{"work_day":15000,"sabtu":100000,"minggu":200000},
		"bucket_members":{"KABAG":[],"KASHIFT":[]}}`
	replaceHitungUangConfigs(t, gdb, map[string]string{
		pageUmOv: umOvJSON, pageGeneral: generalJSON, pageRate: rateJSON,
	})

	// Capture real (non-scratch) rows so we can prove they are untouched.
	var realBefore int64
	gdb.Raw(`SELECT COUNT(*) FROM employee_overtime WHERE pay_periode_id = ? AND employee_id NOT IN ?`,
		periodID, s.employeeIDs).Scan(&realBefore)

	if err := gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, s.workBaseID).Error; err != nil {
		t.Fatalf("clean scratch jobs: %v", err)
	}

	members := h.employeeIDsInPeriodMembership(periodID, s.workBaseID)
	if len(members) != 2 {
		t.Fatalf("scratch members = %d, want 2 (%v)", len(members), members)
	}
	jobID, err := h.startJob(jobTypeHitungUang, s.workBaseID, periodID, pb.Start, pb.End, len(members))
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}
	h.runHitungUangJob(jobID, periodID, s.workBaseID, 0, pb.Start, effectiveEnd, pb.End)

	job := readHitungJob(t, gdb, jobID)
	if job.Status != "done" {
		t.Fatalf("job status = %q, want done (message %q)", job.Status, job.Message.String)
	}
	if job.Processed != 2 || job.Total != 2 {
		t.Fatalf("job processed/total = %d/%d, want 2/2", job.Processed, job.Total)
	}

	rows := readHitungUangRows(t, gdb, s.employeeIDs, periodID)
	if len(rows) != 4 {
		t.Fatalf("employee_overtime rows = %d, want 4 (%v)", len(rows), rows)
	}

	rate := (3460000.0 + 100000 + 50000) / 173
	rowA, ok := rows[fmt.Sprintf("%d|%s", empA, workDate)]
	if !ok {
		t.Fatalf("employee A daily row on %s missing", workDate)
	}
	if !moneyClose(rowA.Lembur, 60.0/60) {
		t.Errorf("A lembur = %v, want 1", rowA.Lembur)
	}
	if !moneyClose(rowA.LemburHitung, 1.5) {
		t.Errorf("A lembur_hitung = %v, want 1.5", rowA.LemburHitung)
	}
	wantNominalA := math.Ceil(1.5*rate/100) * 100 // upah lembur dibulatkan ke atas ke 100
	if !moneyClose(rowA.Nominal, wantNominalA) {
		t.Errorf("A nominal = %v, want %v", rowA.Nominal, wantNominalA)
	}
	if rowA.UMCode.Valid {
		t.Errorf("A um_code = %q, want NULL", rowA.UMCode.String)
	}

	rowB, ok := rows[fmt.Sprintf("%d|%s", empB, workDate)]
	if !ok {
		t.Fatalf("employee B daily row on %s missing", workDate)
	}
	if rowB.UMCode.String != "DUA" {
		t.Errorf("B um_code = %q, want DUA", rowB.UMCode.String)
	}
	if !moneyClose(rowB.Nominal, 15000) {
		t.Errorf("B nominal = %v, want 15000", rowB.Nominal)
	}
	if !moneyClose(rowB.Lembur, 125.0/60) {
		t.Errorf("B lembur = %v, want %v", rowB.Lembur, 125.0/60)
	}

	for _, empID := range []int64{empA, empB} {
		ins, ok := rows[fmt.Sprintf("%d|%s", empID, effectiveEnd)]
		if !ok {
			t.Fatalf("insentif row for employee %d on %s missing", empID, effectiveEnd)
		}
		if !moneyClose(ins.Insentif, 250000) {
			t.Errorf("employee %d insentif = %v, want 250000", empID, ins.Insentif)
		}
		if !moneyClose(ins.Nominal, 0) || !moneyClose(ins.Lembur, 0) || !moneyClose(ins.LemburHitung, 0) {
			t.Errorf("employee %d insentif row should have zero daily values, got %+v", empID, ins)
		}
		if ins.UMCode.Valid {
			t.Errorf("employee %d insentif um_code = %q, want NULL", empID, ins.UMCode.String)
		}
		// The standalone insentif row must carry a neutral status, not
		// "insentif", so reports never render it as an absent/izin day.
		komp := jsonStringToMap(string(ins.Komponen))
		if got := toString(komp["status"]); got != "-" {
			t.Errorf("employee %d insentif komponen.status = %q, want %q", empID, got, "-")
		}
		if got := toString(komp["kind"]); got != "insentif" {
			t.Errorf("employee %d insentif komponen.kind = %q, want %q", empID, got, "insentif")
		}
	}

	var realAfter int64
	gdb.Raw(`SELECT COUNT(*) FROM employee_overtime WHERE pay_periode_id = ? AND employee_id NOT IN ?`,
		periodID, s.employeeIDs).Scan(&realAfter)
	if realBefore != realAfter {
		t.Errorf("real employee_overtime rows changed: before=%d after=%d", realBefore, realAfter)
	}
	t.Logf("real employee_overtime rows for period %d stayed at %d", periodID, realAfter)
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungUangJobExcludedEmployee -v
func TestHitungUangJobExcludedEmployee(t *testing.T) {
	gdb, h := jobTestDB(t)
	h = newHandler(h.deps)

	const (
		periodID    = 11
		pageUmOv    = "hitung-lembur-um-ov"
		pageGeneral = "hitung-lembur-general"
		pageRate    = "hitung-lembur-rate-um"
	)
	pages := []string{pageUmOv, pageGeneral, pageRate}
	backup := backupAttendanceConfigs(t, gdb, pages...)
	t.Cleanup(func() { restoreAttendanceConfigs(t, gdb, pages, backup) })

	s := seedHitungUangBase(t, gdb)
	t.Cleanup(func() { cleanHitungUangScratch(t, gdb, s) })

	pb := h.periodBounds(periodID)
	if pb == nil {
		t.Fatalf("period %d bounds missing", periodID)
	}
	effectiveEnd := pb.End
	if todayStr := today(); todayStr < effectiveEnd {
		effectiveEnd = todayStr
	}

	empID, code := addHitungUangEmployee(t, gdb, s, periodID)

	holidays := h.holidaySet(pb.Start, effectiveEnd)
	startT, _ := parseDate(pb.Start)
	endT, _ := parseDate(effectiveEnd)
	workDate := ""
	for d := startT; !d.After(endT); d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Monday {
			continue
		}
		if candidate := d.Format(dateLayout); !holidays[candidate] {
			workDate = candidate
			break
		}
	}
	if workDate == "" {
		t.Fatalf("no non-holiday Monday in %s..%s", pb.Start, effectiveEnd)
	}
	insertHitungUangPrepare(t, gdb, empID, workDate, 125, 90)

	umOvJSON := fmt.Sprintf(`{"source_group_label":"PERHITUNGAN","excluded_employee_ids":[%d],
		"by_label":{"PERHITUNGAN":[
		{"code":%q,"template":"umakan_general","days":{"workday":true,"saturday":true,"sunday_holiday":true}}
	]}}`, empID, code)
	generalJSON := `{"late_tolerance_minutes":0,
		"max_overtime_minutes":{"workday":0,"saturday":0,"sunday_holiday":0},
		"incentive_group_label":"PERHITUNGAN","incentive_by_label":{}}`
	rateJSON := `{"rates":{"ALLIN":{"weekday":15000,"sabtu_dua":50000,"sabtu_full":100000,
		"minggu_half":100000,"minggu_full":200000}},
		"technician_rates":{"work_day":15000,"sabtu":100000,"minggu":200000},
		"bucket_members":{"KABAG":[],"KASHIFT":[]}}`
	replaceHitungUangConfigs(t, gdb, map[string]string{
		pageUmOv: umOvJSON, pageGeneral: generalJSON, pageRate: rateJSON,
	})

	if err := gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, s.workBaseID).Error; err != nil {
		t.Fatalf("clean scratch jobs: %v", err)
	}
	members := h.employeeIDsInPeriodMembership(periodID, s.workBaseID)
	if len(members) != 1 {
		t.Fatalf("scratch members = %d, want 1 (%v)", len(members), members)
	}
	jobID, err := h.startJob(jobTypeHitungUang, s.workBaseID, periodID, pb.Start, pb.End, len(members))
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}
	h.runHitungUangJob(jobID, periodID, s.workBaseID, 0, pb.Start, effectiveEnd, pb.End)
	if job := readHitungJob(t, gdb, jobID); job.Status != "done" {
		t.Fatalf("job status = %q, want done (message %q)", job.Status, job.Message.String)
	}

	rows := readHitungUangRows(t, gdb, s.employeeIDs, periodID)
	daily, ok := rows[fmt.Sprintf("%d|%s", empID, workDate)]
	if !ok {
		t.Fatalf("daily row on %s missing; rows=%v", workDate, rows)
	}
	if !moneyClose(daily.Nominal, 0) || !moneyClose(daily.Lembur, 0) || !moneyClose(daily.LemburHitung, 0) {
		t.Errorf("excluded daily row = %+v, want zero nominal/lembur", daily)
	}
	if daily.UMCode.Valid {
		t.Errorf("excluded um_code = %q, want NULL", daily.UMCode.String)
	}
	// Insentif remains on its own period-end row.
	if workDate != pb.End {
		if ins, ok := rows[fmt.Sprintf("%d|%s", empID, pb.End)]; !ok {
			t.Errorf("insentif row on %s missing", pb.End)
		} else if !moneyClose(ins.Nominal, 0) || !moneyClose(ins.Lembur, 0) {
			t.Errorf("insentif row = %+v, want zero daily values", ins)
		}
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungUangJobWeekendMealExcludedEmployee -v
func TestHitungUangJobWeekendMealExcludedEmployee(t *testing.T) {
	gdb, h := jobTestDB(t)
	h = newHandler(h.deps)

	const (
		periodID    = 11
		pageUmOv    = "hitung-lembur-um-ov"
		pageGeneral = "hitung-lembur-general"
		pageRate    = "hitung-lembur-rate-um"
	)
	pages := []string{pageUmOv, pageGeneral, pageRate}
	backup := backupAttendanceConfigs(t, gdb, pages...)
	t.Cleanup(func() { restoreAttendanceConfigs(t, gdb, pages, backup) })

	s := seedHitungUangBase(t, gdb)
	t.Cleanup(func() { cleanHitungUangScratch(t, gdb, s) })

	pb := h.periodBounds(periodID)
	if pb == nil {
		t.Fatalf("period %d bounds missing", periodID)
	}
	effectiveEnd := pb.End
	if todayStr := today(); todayStr < effectiveEnd {
		effectiveEnd = todayStr
	}

	empID, code := addHitungUangEmployee(t, gdb, s, periodID)
	holidays := h.holidaySet(pb.Start, effectiveEnd)
	startT, _ := parseDate(pb.Start)
	endT, _ := parseDate(effectiveEnd)
	monday, saturday := "", ""
	for d := startT; !d.After(endT); d = d.AddDate(0, 0, 1) {
		candidate := d.Format(dateLayout)
		if holidays[candidate] {
			continue
		}
		if monday == "" && d.Weekday() == time.Monday {
			monday = candidate
		}
		if saturday == "" && d.Weekday() == time.Saturday {
			saturday = candidate
		}
		if monday != "" && saturday != "" {
			break
		}
	}
	if monday == "" || saturday == "" {
		t.Fatalf("no workday/weekend in %s..%s", pb.Start, effectiveEnd)
	}
	insertHitungUangPrepare(t, gdb, empID, monday, 125, 90)
	insertHitungUangPrepare(t, gdb, empID, saturday, 125, 90)

	umOvJSON := fmt.Sprintf(`{"source_group_label":"PERHITUNGAN",
		"excluded_weekend_meal_employee_ids":[%d],
		"by_label":{"PERHITUNGAN":[
		{"code":%q,"template":"umakan_general","days":{"workday":true,"saturday":true,"sunday_holiday":true}}
	]}}`, empID, code)
	generalJSON := `{"late_tolerance_minutes":0,
		"max_overtime_minutes":{"workday":0,"saturday":0,"sunday_holiday":0},
		"incentive_group_label":"PERHITUNGAN","incentive_by_label":{}}`
	rateJSON := `{"rates":{"ALLIN":{"weekday":15000,"sabtu_dua":50000,"sabtu_full":100000,
		"minggu_half":100000,"minggu_full":200000}},
		"technician_rates":{"work_day":15000,"sabtu":100000,"minggu":200000},
		"bucket_members":{"KABAG":[],"KASHIFT":[]}}`
	replaceHitungUangConfigs(t, gdb, map[string]string{
		pageUmOv: umOvJSON, pageGeneral: generalJSON, pageRate: rateJSON,
	})

	if err := gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, s.workBaseID).Error; err != nil {
		t.Fatalf("clean scratch jobs: %v", err)
	}
	members := h.employeeIDsInPeriodMembership(periodID, s.workBaseID)
	if len(members) != 1 {
		t.Fatalf("scratch members = %d, want 1 (%v)", len(members), members)
	}
	jobID, err := h.startJob(jobTypeHitungUang, s.workBaseID, periodID, pb.Start, pb.End, len(members))
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}
	h.runHitungUangJob(jobID, periodID, s.workBaseID, 0, pb.Start, effectiveEnd, pb.End)
	if job := readHitungJob(t, gdb, jobID); job.Status != "done" {
		t.Fatalf("job status = %q, want done (message %q)", job.Status, job.Message.String)
	}

	rows := readHitungUangRows(t, gdb, s.employeeIDs, periodID)
	sat, ok := rows[fmt.Sprintf("%d|%s", empID, saturday)]
	if !ok {
		t.Fatalf("Saturday row %s missing; rows=%v", saturday, rows)
	}
	if !moneyClose(sat.Nominal, 0) {
		t.Errorf("Saturday nominal = %v, want 0", sat.Nominal)
	}
	if sat.UMCode.Valid {
		t.Errorf("Saturday um_code = %q, want NULL", sat.UMCode.String)
	}
	if sat.Lembur <= 0 || sat.LemburHitung <= 0 {
		t.Errorf("Saturday hours should stay: lembur=%v hitung=%v", sat.Lembur, sat.LemburHitung)
	}
	mon, ok := rows[fmt.Sprintf("%d|%s", empID, monday)]
	if !ok {
		t.Fatalf("Monday row %s missing; rows=%v", monday, rows)
	}
	if mon.UMCode.String != "DUA" || !moneyClose(mon.Nominal, 15000) {
		t.Errorf("Monday meal = %q/%v, want DUA/15000", mon.UMCode.String, mon.Nominal)
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungUangJobRollback -v
func TestHitungUangJobRollback(t *testing.T) {
	gdb, h := jobTestDB(t)

	const periodID = 10
	s := seedHitungUangBase(t, gdb)
	t.Cleanup(func() { cleanHitungUangScratch(t, gdb, s) })

	empID, _ := addHitungUangEmployee(t, gdb, s, periodID)

	pb := h.periodBounds(periodID)
	if pb == nil {
		t.Fatalf("period %d bounds missing", periodID)
	}
	effectiveEnd := pb.End
	if todayStr := today(); todayStr < effectiveEnd {
		effectiveEnd = todayStr
	}

	const seedDate = "2026-09-28" // Monday inside period 10
	if err := gdb.Exec(`INSERT INTO employee_overtime
		(uuid, employee_id, pay_periode_id, date, lembur, lembur_hitung, um_code,
		 nominal, insentif, komponen, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, 0, NULL, 777, 0, '{}', NOW(), NOW())`,
		randomUUID(), empID, periodID, seedDate).Error; err != nil {
		t.Fatalf("seed old employee_overtime: %v", err)
	}

	if err := gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, s.workBaseID).Error; err != nil {
		t.Fatalf("clean scratch jobs: %v", err)
	}

	members := h.employeeIDsInPeriodMembership(periodID, s.workBaseID)
	if len(members) != 1 {
		t.Fatalf("scratch members = %d, want 1", len(members))
	}
	jobID, err := h.startJob(jobTypeHitungUang, s.workBaseID, periodID, pb.Start, pb.End, len(members))
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}

	hitungUangBeforeCommit = func() error { return errors.New("forced rollback") }
	defer func() { hitungUangBeforeCommit = nil }()

	h.runHitungUangJob(jobID, periodID, s.workBaseID, 0, pb.Start, effectiveEnd, pb.End)

	job := readHitungJob(t, gdb, jobID)
	if job.Status != "failed" {
		t.Fatalf("job status = %q, want failed (message %q)", job.Status, job.Message.String)
	}

	var nominal float64
	if err := gdb.Raw(`SELECT nominal FROM employee_overtime
		WHERE employee_id = ? AND pay_periode_id = ? AND date = ?`,
		empID, periodID, seedDate).Scan(&nominal).Error; err != nil {
		t.Fatalf("read old row: %v", err)
	}
	if !moneyClose(nominal, 777) {
		t.Fatalf("old row nominal = %v, want 777 (rollback did not preserve it)", nominal)
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungUangJobReadFailure -v
func TestHitungUangJobReadFailure(t *testing.T) {
	gdb, h := jobTestDB(t)

	const periodID = 10
	s := seedHitungUangBase(t, gdb)
	t.Cleanup(func() { cleanHitungUangScratch(t, gdb, s) })

	empID, _ := addHitungUangEmployee(t, gdb, s, periodID)

	pb := h.periodBounds(periodID)
	if pb == nil {
		t.Fatalf("period %d bounds missing", periodID)
	}
	effectiveEnd := pb.End
	if todayStr := today(); todayStr < effectiveEnd {
		effectiveEnd = todayStr
	}

	const seedDate = "2026-09-28" // Monday inside period 10
	if err := gdb.Exec(`INSERT INTO employee_overtime
		(uuid, employee_id, pay_periode_id, date, lembur, lembur_hitung, um_code,
		 nominal, insentif, komponen, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, 0, NULL, 777, 0, '{}', NOW(), NOW())`,
		randomUUID(), empID, periodID, seedDate).Error; err != nil {
		t.Fatalf("seed old employee_overtime: %v", err)
	}

	if err := gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, s.workBaseID).Error; err != nil {
		t.Fatalf("clean scratch jobs: %v", err)
	}

	members := h.employeeIDsInPeriodMembership(periodID, s.workBaseID)
	if len(members) != 1 {
		t.Fatalf("scratch members = %d, want 1", len(members))
	}
	jobID, err := h.startJob(jobTypeHitungUang, s.workBaseID, periodID, pb.Start, pb.End, len(members))
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}

	hitungUangAfterRead = func() error { return errors.New("forced read failure") }
	t.Cleanup(func() { hitungUangAfterRead = nil })

	h.runHitungUangJob(jobID, periodID, s.workBaseID, 0, pb.Start, effectiveEnd, pb.End)

	job := readHitungJob(t, gdb, jobID)
	if job.Status != "failed" {
		t.Fatalf("job status = %q, want failed (message %q)", job.Status, job.Message.String)
	}
	if job.Message.String != "forced read failure" {
		t.Errorf("job message = %q, want %q (seam not reached)", job.Message.String, "forced read failure")
	}

	var nominal float64
	if err := gdb.Raw(`SELECT nominal FROM employee_overtime
		WHERE employee_id = ? AND pay_periode_id = ? AND date = ?`,
		empID, periodID, seedDate).Scan(&nominal).Error; err != nil {
		t.Fatalf("read old row: %v", err)
	}
	if !moneyClose(nominal, 777) {
		t.Fatalf("old row nominal = %v, want 777 (read failure deleted the period)", nominal)
	}
}

// TestMoneyClass runs without a database. New rows classify by template,
// old rows fall back to the legacy helper key.
func TestMoneyClass(t *testing.T) {
	cases := []struct {
		name string
		komp map[string]any
		want string
	}{
		{"umakan general", map[string]any{"template": "umakan_general"}, "uang_makan"},
		{"umakan teknisi", map[string]any{"template": "umakan_teknisi"}, "uang_makan"},
		{"ulembur general", map[string]any{"template": "ulembur_general"}, "lembur"},
		{"ulembur spesifik", map[string]any{"template": "ulembur_spesifik"}, "lembur"},
		{"tidak dihitung", map[string]any{"template": "tidak_dihitung"}, "none"},
		{"template wins over helper", map[string]any{"template": "ulembur_general", "helper": "meal_position_allin"}, "lembur"},
		{"legacy meal helper", map[string]any{"helper": "meal_position_jakarta"}, "uang_makan"},
		{"legacy overtime helper", map[string]any{"helper": "overtime_minutes"}, "lembur"},
		{"legacy none", map[string]any{"helper": "none"}, "none"},
		{"empty", map[string]any{}, "none"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := moneyClass(tc.komp); got != tc.want {
				t.Fatalf("moneyClass(%v) = %q, want %q", tc.komp, got, tc.want)
			}
		})
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungUangJobPeriodEndInsentif -v
func TestHitungUangJobPeriodEndInsentif(t *testing.T) {
	gdb, h := jobTestDB(t)

	const (
		periodID    = 12
		pageUmOv    = "hitung-lembur-um-ov"
		pageGeneral = "hitung-lembur-general"
		pageRate    = "hitung-lembur-rate-um"
	)
	pages := []string{pageUmOv, pageGeneral, pageRate}
	backup := backupAttendanceConfigs(t, gdb, pages...)
	t.Cleanup(func() { restoreAttendanceConfigs(t, gdb, pages, backup) })

	s := seedHitungUangBase(t, gdb)
	t.Cleanup(func() { cleanHitungUangScratch(t, gdb, s) })

	pb := h.periodBounds(periodID)
	if pb == nil {
		t.Fatalf("period %d bounds missing", periodID)
	}
	effectiveEnd := pb.End
	if todayStr := today(); todayStr < effectiveEnd {
		effectiveEnd = todayStr
	}
	// The bug is only reachable while the period is still open.
	if effectiveEnd >= pb.End {
		t.Skipf("period %d already closed (effectiveEnd %s >= periodEnd %s); needs an open period",
			periodID, effectiveEnd, pb.End)
	}

	empID, code := addHitungUangEmployee(t, gdb, s, periodID)

	// A later salary effective between today and the real period end. The job
	// must use it because the salary cutoff is the period end, not today.
	const laterInsentif = 777000
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, insentif,
		 effective_date, end_date, is_latest, created_at, updated_at)
		VALUES (?, ?, 4000000, 200000, 60000, ?, '2026-12-01', NULL, 1, NOW(), NOW())`,
		randomUUID(), empID, laterInsentif).Error; err != nil {
		t.Fatalf("insert later salary: %v", err)
	}

	// One prepare on the effective end proves the daily range still stops there.
	insertHitungUangPrepare(t, gdb, empID, effectiveEnd, 60, 60)

	umOvJSON := fmt.Sprintf(`{"source_group_label":"PERHITUNGAN","by_label":{"PERHITUNGAN":[
		{"code":%q,"template":"ulembur_general","days":{"workday":true,"saturday":true,"sunday_holiday":true}}
	]}}`, code)
	generalJSON := `{"late_tolerance_minutes":0,
		"max_overtime_minutes":{"workday":0,"saturday":0,"sunday_holiday":0},
		"incentive_group_label":"PERHITUNGAN","incentive_by_label":{}}`
	rateJSON := `{"rates":{"ALLIN":{"weekday":15000,"sabtu_dua":50000,"sabtu_full":100000,
		"minggu_half":100000,"minggu_full":200000}},
		"technician_rates":{"work_day":15000,"sabtu":100000,"minggu":200000},
		"bucket_members":{"KABAG":[],"KASHIFT":[]}}`
	replaceHitungUangConfigs(t, gdb, map[string]string{
		pageUmOv: umOvJSON, pageGeneral: generalJSON, pageRate: rateJSON,
	})

	var realBefore int64
	gdb.Raw(`SELECT COUNT(*) FROM employee_overtime WHERE pay_periode_id = ? AND employee_id NOT IN ?`,
		periodID, s.employeeIDs).Scan(&realBefore)

	if err := gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, s.workBaseID).Error; err != nil {
		t.Fatalf("clean scratch jobs: %v", err)
	}

	members := h.employeeIDsInPeriodMembership(periodID, s.workBaseID)
	if len(members) != 1 {
		t.Fatalf("scratch members = %d, want 1", len(members))
	}
	jobID, err := h.startJob(jobTypeHitungUang, s.workBaseID, periodID, pb.Start, pb.End, len(members))
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}
	h.runHitungUangJob(jobID, periodID, s.workBaseID, 0, pb.Start, effectiveEnd, pb.End)

	job := readHitungJob(t, gdb, jobID)
	if job.Status != "done" {
		t.Fatalf("job status = %q, want done (message %q)", job.Status, job.Message.String)
	}

	rows := readHitungUangRows(t, gdb, s.employeeIDs, periodID)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2 (daily + insentif): %v", len(rows), rows)
	}

	// The insentif row must be dated the real period end, not the effective end.
	ins, ok := rows[fmt.Sprintf("%d|%s", empID, pb.End)]
	if !ok {
		t.Fatalf("insentif row on period end %s missing; rows=%v", pb.End, rows)
	}
	if !moneyClose(ins.Insentif, laterInsentif) {
		t.Errorf("insentif = %v, want %v (salary effective at period end)", ins.Insentif, float64(laterInsentif))
	}
	if !moneyClose(ins.Nominal, 0) {
		t.Errorf("insentif row nominal = %v, want 0", ins.Nominal)
	}

	daily, ok := rows[fmt.Sprintf("%d|%s", empID, effectiveEnd)]
	if !ok {
		t.Fatalf("daily row on effective end %s missing", effectiveEnd)
	}
	// If the bug wrote the insentif on the effective end, the daily row carries it.
	if moneyClose(daily.Insentif, laterInsentif) {
		t.Errorf("insentif written on effective end %s instead of period end %s", effectiveEnd, pb.End)
	}

	// The daily nominal proves the salary cutoff is the period end: the later
	// salary row is only in effect at periodEnd, not at effectiveEnd.
	rate := (4000000.0 + 200000 + 60000) / 173
	wantDaily := math.Ceil(1.0*rate/100) * 100 // upah lembur dibulatkan ke atas ke 100
	if !moneyClose(daily.Nominal, wantDaily) {
		t.Errorf("daily nominal = %v, want %v (later salary effective at period end)", daily.Nominal, wantDaily)
	}

	var realAfter int64
	gdb.Raw(`SELECT COUNT(*) FROM employee_overtime WHERE pay_periode_id = ? AND employee_id NOT IN ?`,
		periodID, s.employeeIDs).Scan(&realAfter)
	if realBefore != realAfter {
		t.Errorf("real employee_overtime rows changed: before=%d after=%d", realBefore, realAfter)
	}
	t.Logf("period %d effectiveEnd=%s periodEnd=%s daily nominal=%v insentif=%v; real rows stayed at %d",
		periodID, effectiveEnd, pb.End, daily.Nominal, ins.Insentif, realAfter)
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestLoadHitungUangSalariesUsesSalaryComponents -v
func TestLoadHitungUangSalariesUsesSalaryComponents(t *testing.T) {
	gdb, h := jobTestDB(t)
	now := time.Now().Format("2006-01-02 15:04:05")
	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	year := 2031 + int(suffix%40)
	month := int(suffix%12) + 1
	startDate := fmt.Sprintf("%04d-%02d-01", year, month)
	endDate := fmt.Sprintf("%04d-%02d-28", year, month)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		randomUUID(), fmt.Sprintf("ZZ UM SC %d-%d", year, month), year, month, startDate, endDate, now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)

	empCode := "ZUMSC" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ UM Salary Component', 1, ?, ?)`, randomUUID(), empCode, now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)

	// Stored salary has tunjangan_masa_kerja = 0; the component should supply it.
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 2595368, 0, 0, 0, ?, ?, ?)`,
		randomUUID(), empID, startDate, now, now).Error; err != nil {
		t.Fatalf("insert salary: %v", err)
	}
	tenureStart := fmt.Sprintf("%04d-%02d-01", year-1, month)
	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, start_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`, randomUUID(), empID, tenureStart, now, now).Error; err != nil {
		t.Fatalf("insert work history: %v", err)
	}
	var gajiComp, tmkComp int64
	gdb.Raw(`SELECT id FROM salary_components WHERE code = ? AND deleted_at IS NULL LIMIT 1`, "GAJI_POKOK").Scan(&gajiComp)
	gdb.Raw(`SELECT id FROM salary_components WHERE code = ? AND deleted_at IS NULL LIMIT 1`, "TUNJANGAN_MASA_KERJA").Scan(&tmkComp)
	if gajiComp == 0 || tmkComp == 0 {
		t.Skip("salary_components GAJI_POKOK/TUNJANGAN_MASA_KERJA missing")
	}
	for _, compID := range []int64{gajiComp, tmkComp} {
		if err := gdb.Exec(`INSERT INTO employee_salary_components
			(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, randomUUID(), empID, compID, periodID, now, now).Error; err != nil {
			t.Fatalf("insert salary component %d: %v", compID, err)
		}
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
	})

	salaries, err := h.loadHitungUangSalaries([]int64{empID}, periodID, endDate)
	if err != nil {
		t.Fatalf("loadHitungUangSalaries: %v", err)
	}
	sal := salaries[empID]
	if !moneyClose(sal.GajiPokok, 2595368) {
		t.Errorf("gaji_pokok = %v, want 2595368", sal.GajiPokok)
	}
	if sal.TJMasaKerja <= 0 {
		t.Errorf("tunjangan_masa_kerja = %v, want resolved component (> 0)", sal.TJMasaKerja)
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestLoadHitungUangSalariesManualInsentif -v
func TestLoadHitungUangSalariesManualInsentif(t *testing.T) {
	gdb, h := jobTestDB(t)
	now := time.Now().Format("2006-01-02 15:04:05")
	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	year := 2000 + int(suffix%4000)
	month := int(suffix%12) + 1
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		randomUUID(), fmt.Sprintf("ZZ UM MI %d-%d", year, month), year, month,
		fmt.Sprintf("%04d-%02d-01", year, month), fmt.Sprintf("%04d-%02d-28", year, month), now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)
	empCode := "ZUMI" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ UM Insentif', 1, ?, ?)`, randomUUID(), empCode, now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
	periodEnd := fmt.Sprintf("%04d-%02d-28", year, month)
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 4000000, 200000, 60000, 777000, ?, ?, ?)`,
		randomUUID(), empID, fmt.Sprintf("%04d-%02d-01", year, month), now, now).Error; err != nil {
		t.Fatalf("insert salary: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, manual_insentif, created_at, updated_at)
		VALUES (?, ?, ?, NULL, 555000, ?, ?)`, randomUUID(), empID, periodID, now, now).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
	})
	salaries, err := h.loadHitungUangSalaries([]int64{empID}, periodID, periodEnd)
	if err != nil {
		t.Fatalf("loadHitungUangSalaries: %v", err)
	}
	if salaries[empID].Insentif != 555000 {
		t.Fatalf("insentif = %v, want 555000 (manual_insentif)", salaries[empID].Insentif)
	}

	// manual_insentif = 0 falls back to the salary record's non-manual insentif.
	zeroCode := "ZUMZ" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ UM Insentif Nol', 1, ?, ?)`, randomUUID(), zeroCode, now, now).Error; err != nil {
		t.Fatalf("insert employee zero: %v", err)
	}
	var zeroID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, zeroCode).Scan(&zeroID)
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 4000000, 200000, 60000, 777000, ?, ?, ?)`,
		randomUUID(), zeroID, fmt.Sprintf("%04d-%02d-01", year, month), now, now).Error; err != nil {
		t.Fatalf("insert salary zero: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, manual_insentif, created_at, updated_at)
		VALUES (?, ?, ?, NULL, 0, ?, ?)`, randomUUID(), zeroID, periodID, now, now).Error; err != nil {
		t.Fatalf("insert member zero: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, zeroID)
		gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, zeroID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, zeroID)
	})
	salaries, err = h.loadHitungUangSalaries([]int64{zeroID}, periodID, periodEnd)
	if err != nil {
		t.Fatalf("loadHitungUangSalaries fallback: %v", err)
	}
	if salaries[zeroID].Insentif != 777000 {
		t.Fatalf("insentif fallback = %v, want 777000 (salary)", salaries[zeroID].Insentif)
	}
}
