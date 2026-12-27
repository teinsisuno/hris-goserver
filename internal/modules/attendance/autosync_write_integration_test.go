package attendance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/gorm"
)

type autoSyncFixture struct {
	periodID, wbID                   int64
	empID, emp2, empGroup, outsider  int64
	code1, code2, codeGroup, codeOut string
	patID, shiftID                   int64
	groupCode                        string
	date, sunday, tuesday, wednesday string
	periodStart, periodEnd           string
}

// seedAutoSyncFixture builds a past-dated period (2020-03) so fetch/worktime
// are not cut off by the future-date guard. Every row is namespaced and
// removed on cleanup.
func seedAutoSyncFixture(t *testing.T, gdb *gorm.DB) autoSyncFixture {
	t.Helper()
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)

	// Unique (period_year, period_month): remove a leftover from an interrupted
	// run of this fixture only.
	gdb.Exec(`DELETE FROM pay_periods WHERE period_year = 2020 AND period_month = 3 AND name LIKE 'IT AutoSync%'`)

	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT AutoSync WB', 'plant', 1, NOW(), NOW())`, "WB"+suffix).Error; err != nil {
		t.Fatalf("work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, "WB"+suffix).Scan(&wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID) })

	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2020, 3, 'active', '2020-03-01', '2020-03-31', 0, NOW(), NOW())`,
		"IT AutoSync "+suffix).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE name = ?`, "IT AutoSync "+suffix).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	code1 := "ITASA-" + suffix
	code2 := "ITASB-" + suffix
	codeGroup := "ITASC-" + suffix
	codeOut := "ITASD-" + suffix
	empID := seedManualSyncEmployee(t, gdb, code1)
	emp2 := seedManualSyncEmployee(t, gdb, code2)
	empGroup := seedManualSyncEmployee(t, gdb, codeGroup)
	outsider := seedManualSyncEmployee(t, gdb, codeOut)

	addMember := func(id int64) {
		gdb.Exec(`INSERT INTO employee_period_members
			(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, id, periodID, wbID)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, id) })
	}
	addMember(empID)
	addMember(emp2)
	addMember(empGroup)

	patID := seedManualSyncPattern(t, gdb, "ITASP-"+suffix, "FIXED")
	shiftID := seedManualSyncShift(t, gdb, "ITASS-"+suffix, false, "08:00:00", "17:00:00")

	groupCode := "ITASG-" + suffix
	if err := gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT', 'IT AutoSync Group', ?, 1, NOW(), NOW())`, wbID, groupCode).Error; err != nil {
		t.Fatalf("group master: %v", err)
	}
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, groupCode).Scan(&masterID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_group_masters WHERE id = ?`, masterID) })
	gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, empGroup, masterID, wbID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ?`, masterID)
	})
	groupsJSON := fmt.Sprintf(`[{"label":"IT","master_id":%d,"code":%q,"name":"IT AutoSync Group"}]`, masterID, groupCode)
	gdb.Exec("UPDATE employee_period_members SET `groups` = ? WHERE employee_id = ? AND pay_period_id = ?",
		groupsJSON, empGroup, periodID)

	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_prepares WHERE employee_id IN ?`, []int64{empID, emp2, empGroup, outsider})
		gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code IN ?`, []string{code1, code2, codeGroup, codeOut})
	})

	return autoSyncFixture{
		periodID: periodID, wbID: wbID,
		empID: empID, emp2: emp2, empGroup: empGroup, outsider: outsider,
		code1: code1, code2: code2, codeGroup: codeGroup, codeOut: codeOut,
		patID: patID, shiftID: shiftID, groupCode: groupCode,
		date: "2020-03-09", sunday: "2020-03-08", tuesday: "2020-03-10", wednesday: "2020-03-11",
		periodStart: "2020-03-01", periodEnd: "2020-03-31",
	}
}

func (f autoSyncFixture) deployRoster(t *testing.T, gdb *gorm.DB, empID int64, date string) {
	t.Helper()
	seedManualSyncRoster(t, gdb, empID, &f.shiftID, &f.patID, date, "ITASS", "FIXED", "P", "scheduled")
}

func addAutoSyncRawLog(t *testing.T, gdb *gorm.DB, code, datetime string) {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO att_raw_logs
		(employee_code, scan_datetime, machine_name, created_at, updated_at)
		VALUES (?, ?, 'IT', NOW(), NOW())`, code, datetime).Error; err != nil {
		t.Fatalf("insert raw log: %v", err)
	}
}

func insertAutoSyncPrepare(t *testing.T, gdb *gorm.DB, empID int64, date string, sets map[string]any) int64 {
	t.Helper()
	cols := []string{"uuid", "employee_id", "date", "periode_start", "periode_end"}
	vals := []any{randomUUID(), empID, date, "2020-03-01", "2020-03-31"}
	for k, v := range sets {
		cols = append(cols, k)
		vals = append(vals, v)
	}
	placeholders := ""
	for range cols {
		if placeholders != "" {
			placeholders += ","
		}
		placeholders += "?"
	}
	if err := gdb.Exec("INSERT INTO att_prepares ("+joinStrings(cols)+", created_at, updated_at) VALUES ("+placeholders+", NOW(), NOW())", vals...).Error; err != nil {
		t.Fatalf("insert prepare: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM att_prepares WHERE employee_id = ? AND date = ? ORDER BY id DESC LIMIT 1`, empID, date).Scan(&id)
	return id
}

func joinStrings(in []string) string {
	out := ""
	for i, s := range in {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}

func postAutoSync(t *testing.T, h *handler, handlerFn http.HandlerFunc, path string, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handlerFn(w, req)
	var parsed map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("decode %s: %v (body %s)", path, err, w.Body.String())
	}
	return w.Code, parsed
}

func checkedInt(v any) int {
	f, _ := v.(float64)
	return int(f)
}

// ─── Fetch ───────────────────────────────────────────────────────────

func TestAutoSyncFetchInsertsFromDetection(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	f.deployRoster(t, gdb, f.empID, f.date)
	addAutoSyncRawLog(t, gdb, f.code1, f.date+" 07:52:00")
	addAutoSyncRawLog(t, gdb, f.code1, f.date+" 17:05:00")

	code, body := postAutoSync(t, h, h.autoSyncFetch, "/api/v1/attendance/auto-sync/fetch", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.date, "end_date": f.date,
		"employee_ids": []int64{f.empID}, "overwrite": false,
	})
	if code != http.StatusOK {
		t.Fatalf("fetch -> %d %v", code, body)
	}
	stats, _ := body["stats"].(map[string]any)
	if checkedInt(stats["inserted"]) != 1 || checkedInt(stats["failed"]) != 0 {
		t.Fatalf("stats = %v, want inserted=1 failed=0", stats)
	}

	row, err := h.prepareByEmployeeDate(f.empID, f.date)
	if err != nil {
		t.Fatalf("prepare row tidak dibuat: %v", err)
	}
	if row.CheckIn.Time.Format("15:04") != "07:52" || row.CheckOut.Time.Format("15:04") != "17:05" {
		t.Errorf("jam = %v/%v, want 07:52/17:05", row.CheckIn.Time, row.CheckOut.Time)
	}
	if row.Status != "hadir" {
		t.Errorf("status = %q, want hadir", row.Status)
	}
	if row.ReviewStatus != "cek" {
		t.Errorf("review_status = %q, want cek", row.ReviewStatus)
	}
	if row.PeriodeStart.String != f.periodStart || row.PeriodeEnd.String != f.periodEnd {
		t.Errorf("periode = %s..%s, want %s..%s", row.PeriodeStart.String, row.PeriodeEnd.String, f.periodStart, f.periodEnd)
	}
	if row.HariKerja != 1 {
		t.Errorf("hari_kerja = %v, want 1", row.HariKerja)
	}
}

func TestAutoSyncFetchFillsEmptySideAndSkipsLocked(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	f.deployRoster(t, gdb, f.empID, f.date)
	f.deployRoster(t, gdb, f.emp2, f.date)
	addAutoSyncRawLog(t, gdb, f.code1, f.date+" 07:52:00")
	addAutoSyncRawLog(t, gdb, f.code1, f.date+" 17:05:00")
	addAutoSyncRawLog(t, gdb, f.code2, f.date+" 07:52:00")
	addAutoSyncRawLog(t, gdb, f.code2, f.date+" 17:05:00")

	insertAutoSyncPrepare(t, gdb, f.empID, f.date, map[string]any{
		"check_in": f.date + " 07:45:00", "status": "hadir", "review_status": "perhatian",
		"lm": 30, "lm_count": 45, "overtime": 20, "overtime_count": 30, "late_minutes": 5,
	})
	insertAutoSyncPrepare(t, gdb, f.emp2, f.date, map[string]any{
		"check_in": f.date + " 07:00:00", "status": "hadir", "review_status": "lengkap",
		"is_locked": 1,
	})

	code, body := postAutoSync(t, h, h.autoSyncFetch, "/api/v1/attendance/auto-sync/fetch", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.date, "end_date": f.date,
		"employee_ids": []int64{f.empID, f.emp2}, "overwrite": false,
	})
	if code != http.StatusOK {
		t.Fatalf("fetch -> %d %v", code, body)
	}
	stats, _ := body["stats"].(map[string]any)
	if checkedInt(stats["updated"]) != 1 || checkedInt(stats["skipped_locked"]) != 1 {
		t.Fatalf("stats = %v, want updated=1 skipped_locked=1", stats)
	}

	row, _ := h.prepareByEmployeeDate(f.empID, f.date)
	if row.CheckIn.Time.Format("15:04") != "07:45" {
		t.Errorf("check_in = %v, want tetap 07:45", row.CheckIn.Time)
	}
	if row.CheckOut.Time.Format("15:04") != "17:05" {
		t.Errorf("check_out = %v, want 17:05", row.CheckOut.Time)
	}
	if row.LM != 0 || row.LMCount != 0 || row.Overtime != 0 || row.OvertimeCount != 0 || row.LateMinutes != 0 {
		t.Errorf("analisis lama tidak direset: lm=%d/%d ot=%d/%d late=%d",
			row.LM, row.LMCount, row.Overtime, row.OvertimeCount, row.LateMinutes)
	}

	locked, _ := h.prepareByEmployeeDate(f.emp2, f.date)
	if locked.CheckIn.Time.Format("15:04") != "07:00" || locked.CheckOut.Valid {
		t.Errorf("baris terkunci berubah: in=%v out=%v", locked.CheckIn, locked.CheckOut)
	}
}

func TestAutoSyncFetchOverwriteReplacesTimesAndClearsAnalysis(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	f.deployRoster(t, gdb, f.empID, f.date)
	addAutoSyncRawLog(t, gdb, f.code1, f.date+" 07:52:00")
	addAutoSyncRawLog(t, gdb, f.code1, f.date+" 17:05:00")

	insertAutoSyncPrepare(t, gdb, f.empID, f.date, map[string]any{
		"check_in": f.date + " 07:00:00", "check_out": f.date + " 16:00:00",
		"status": "hadir", "review_status": "perhatian", "hari_kerja": 0.75,
		"lm": 10, "lm_count": 20, "overtime": 45, "overtime_count": 60, "late_minutes": 3,
	})

	code, body := postAutoSync(t, h, h.autoSyncFetch, "/api/v1/attendance/auto-sync/fetch", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.date, "end_date": f.date,
		"employee_ids": []int64{f.empID}, "overwrite": true,
	})
	if code != http.StatusOK {
		t.Fatalf("fetch -> %d %v", code, body)
	}
	row, _ := h.prepareByEmployeeDate(f.empID, f.date)
	if row.CheckIn.Time.Format("15:04") != "07:52" || row.CheckOut.Time.Format("15:04") != "17:05" {
		t.Errorf("jam = %v/%v, want 07:52/17:05", row.CheckIn.Time, row.CheckOut.Time)
	}
	if row.LM != 0 || row.LMCount != 0 || row.Overtime != 0 || row.OvertimeCount != 0 || row.LateMinutes != 0 {
		t.Errorf("analisis tidak direset: lm=%d/%d ot=%d/%d late=%d",
			row.LM, row.LMCount, row.Overtime, row.OvertimeCount, row.LateMinutes)
	}
	if row.ReviewStatus != "cek" {
		t.Errorf("review_status = %q, want cek setelah overwrite", row.ReviewStatus)
	}
	if row.HariKerja != 0.75 {
		t.Errorf("hari_kerja = %v, want tetap 0.75", row.HariKerja)
	}
}

func TestAutoSyncFetchRejectsNonMember(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)

	code, body := postAutoSync(t, h, h.autoSyncFetch, "/api/v1/attendance/auto-sync/fetch", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.date, "end_date": f.date,
		"employee_ids": []int64{f.outsider},
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("fetch outsider -> %d %v, want 422", code, body)
	}
}

// ─── Lengkapi ────────────────────────────────────────────────────────

func TestAutoSyncLengkapiFillsFromScheduleAndScope(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	f.deployRoster(t, gdb, f.empID, f.date)
	f.deployRoster(t, gdb, f.empGroup, f.date)

	insertAutoSyncPrepare(t, gdb, f.empID, f.date, map[string]any{
		"check_in": f.date + " 07:55:00", "status": "hadir", "review_status": "perhatian",
	})
	insertAutoSyncPrepare(t, gdb, f.empGroup, f.date, map[string]any{
		"check_in": f.date + " 07:55:00", "status": "hadir", "review_status": "perhatian",
	})

	code, body := postAutoSync(t, h, h.autoSyncLengkapi, "/api/v1/attendance/auto-sync/lengkapi", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.date, "end_date": f.date,
		"group_codes": []string{f.groupCode}, "fill_absen": true,
	})
	if code != http.StatusOK {
		t.Fatalf("lengkapi -> %d %v", code, body)
	}
	stats, _ := body["stats"].(map[string]any)
	if checkedInt(stats["processed"]) != 1 || checkedInt(stats["diisi"]) != 1 || checkedInt(stats["lengkap"]) != 1 {
		t.Fatalf("stats = %v, want processed=1 diisi=1 lengkap=1", stats)
	}

	grp, _ := h.prepareByEmployeeDate(f.empGroup, f.date)
	if !grp.CheckOut.Valid || grp.CheckOut.Time.Format("2006-01-02 15:04") != f.date+" 17:00" {
		t.Errorf("group check_out = %v, want %s 17:00", grp.CheckOut, f.date)
	}
	if grp.ReviewStatus != "lengkap" || grp.Status != "hadir" {
		t.Errorf("group status/review = %s/%s, want hadir/lengkap", grp.Status, grp.ReviewStatus)
	}
	untouched, _ := h.prepareByEmployeeDate(f.empID, f.date)
	if untouched.CheckOut.Valid {
		t.Errorf("karyawan di luar group ikut terisi: %v", untouched.CheckOut)
	}

	// Baris terkunci tidak disentuh.
	gdb.Exec(`UPDATE att_prepares SET is_locked = 1 WHERE employee_id = ? AND date = ?`, f.empID, f.date)
	code, body = postAutoSync(t, h, h.autoSyncLengkapi, "/api/v1/attendance/auto-sync/lengkapi", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.date, "end_date": f.date,
		"employee_ids": []int64{f.empID}, "fill_absen": true,
	})
	if code != http.StatusOK {
		t.Fatalf("lengkapi locked -> %d %v", code, body)
	}
	locked, _ := h.prepareByEmployeeDate(f.empID, f.date)
	if locked.CheckOut.Valid {
		t.Errorf("baris terkunci terisi: %v", locked.CheckOut)
	}
}

// ─── Worktime ────────────────────────────────────────────────────────

func TestAutoSyncWorktimeRecalculatesPrepare(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	f.deployRoster(t, gdb, f.empID, f.date)
	f.deployRoster(t, gdb, f.emp2, f.date)

	insertAutoSyncPrepare(t, gdb, f.empID, f.date, map[string]any{
		"check_in": f.date + " 07:52:00", "check_out": f.date + " 17:05:00",
		"status": "hadir", "review_status": "cek", "hari_kerja": 0.75,
		"lm": 5, "lm_count": 10, "overtime": 3, "overtime_count": 4, "late_minutes": 7,
	})
	insertAutoSyncPrepare(t, gdb, f.emp2, f.date, map[string]any{
		"check_in": f.date + " 07:52:00", "check_out": f.date + " 17:05:00",
		"status": "hadir", "review_status": "cek", "is_locked": 1, "overtime": 3,
	})

	code, body := postAutoSync(t, h, h.autoSyncWorktime, "/api/v1/attendance/auto-sync/worktime", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.date, "end_date": f.date,
		"employee_ids": []int64{f.empID, f.emp2},
	})
	if code != http.StatusOK {
		t.Fatalf("worktime -> %d %v", code, body)
	}
	stats, _ := body["stats"].(map[string]any)
	if checkedInt(stats["processed"]) != 2 || checkedInt(stats["updated"]) != 1 || checkedInt(stats["skipped_locked"]) != 1 {
		t.Fatalf("stats = %v, want processed=2 updated=1 skipped_locked=1", stats)
	}

	wantCalc := h.calculateManual(60, &f.patID, false, false, false, "FIXED")
	row, _ := h.prepareByEmployeeDate(f.empID, f.date)
	if row.Status != "hadir" || row.ReviewStatus != "lengkap" {
		t.Errorf("status/review = %s/%s, want hadir/lengkap", row.Status, row.ReviewStatus)
	}
	if row.LateMinutes != 0 {
		t.Errorf("late_minutes = %d, want 0", row.LateMinutes)
	}
	if row.Overtime != 60 || row.OvertimeCount != wantCalc.OvertimeCount {
		t.Errorf("overtime = %d/%d, want 60/%d", row.Overtime, row.OvertimeCount, wantCalc.OvertimeCount)
	}
	if row.LM != 0 || row.LMCount != 0 {
		t.Errorf("lm = %d/%d, want 0/0", row.LM, row.LMCount)
	}
	if row.HariKerja != 1 {
		t.Errorf("hari_kerja = %v, want 1", row.HariKerja)
	}

	locked, _ := h.prepareByEmployeeDate(f.emp2, f.date)
	if locked.Overtime != 3 || locked.HariKerja != 1 {
		t.Errorf("baris terkunci berubah: overtime=%d hari_kerja=%v", locked.Overtime, locked.HariKerja)
	}
}

func TestAutoSyncWorktimeSundayBecomesLM(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	f.deployRoster(t, gdb, f.empGroup, f.sunday)
	insertAutoSyncPrepare(t, gdb, f.empGroup, f.sunday, map[string]any{
		"check_in": f.sunday + " 08:00:00", "check_out": f.sunday + " 17:00:00",
		"status": "hadir", "review_status": "cek", "hari_kerja": 1,
	})

	code, body := postAutoSync(t, h, h.autoSyncWorktime, "/api/v1/attendance/auto-sync/worktime", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.sunday, "end_date": f.sunday,
		"employee_ids": []int64{f.empGroup},
	})
	if code != http.StatusOK {
		t.Fatalf("worktime -> %d %v", code, body)
	}
	wantCalc := h.calculateManual(540, &f.patID, false, true, false, "FIXED")
	row, _ := h.prepareByEmployeeDate(f.empGroup, f.sunday)
	if row.Status != "lembur" || row.ReviewStatus != "lengkap" {
		t.Errorf("status/review = %s/%s, want lembur/lengkap", row.Status, row.ReviewStatus)
	}
	if row.LM != 540 || row.LMCount != wantCalc.LMCount || row.Overtime != 0 || row.OvertimeCount != 0 {
		t.Errorf("lm = %d/%d ot = %d/%d, want lm=540/%d ot=0/0",
			row.LM, row.LMCount, row.Overtime, row.OvertimeCount, wantCalc.LMCount)
	}
}

func TestAutoSyncWorktimeLeaveStatusIsNormalized(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	insertAutoSyncPrepare(t, gdb, f.empID, f.tuesday, map[string]any{
		"status": "skt", "review_status": "perhatian", "hari_kerja": 0.5,
	})

	code, body := postAutoSync(t, h, h.autoSyncWorktime, "/api/v1/attendance/auto-sync/worktime", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.tuesday, "end_date": f.tuesday,
		"employee_ids": []int64{f.empID},
	})
	if code != http.StatusOK {
		t.Fatalf("worktime -> %d %v", code, body)
	}
	row, _ := h.prepareByEmployeeDate(f.empID, f.tuesday)
	if row.Status != "sakit" || row.ReviewStatus != "lengkap" || row.HariKerja != 1 {
		t.Errorf("leave row = %s/%s/%v, want sakit/lengkap/1", row.Status, row.ReviewStatus, row.HariKerja)
	}
}

// ─── Preview & Save ──────────────────────────────────────────────────

func TestAutoSyncPreviewComputesWithoutWriting(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	f.deployRoster(t, gdb, f.empID, f.date)
	f.deployRoster(t, gdb, f.empGroup, f.sunday)

	code, body := postAutoSync(t, h, h.autoSyncPreview, "/api/v1/attendance/auto-sync/preview", map[string]any{
		"employee_id": f.empID, "date": f.date,
		"check_in": "07:52", "check_out": "17:05", "hari_kerja": 0.75,
	})
	if code != http.StatusOK {
		t.Fatalf("preview -> %d %v", code, body)
	}
	wantCalc := h.calculateManual(60, &f.patID, false, false, false, "FIXED")
	if body["is_lm_day"] != false {
		t.Errorf("is_lm_day = %v, want false untuk Senin", body["is_lm_day"])
	}
	if body["status"] != "hadir" || body["review_status"] != "lengkap" {
		t.Errorf("status/review = %v/%v, want hadir/lengkap", body["status"], body["review_status"])
	}
	if checkedInt(body["overtime"]) != 60 || checkedInt(body["overtime_count"]) != wantCalc.OvertimeCount {
		t.Errorf("overtime = %v/%v, want 60/%d", body["overtime"], body["overtime_count"], wantCalc.OvertimeCount)
	}
	if checkedInt(body["lm"]) != 0 || checkedInt(body["lm_count"]) != 0 {
		t.Errorf("lm = %v/%v, want 0/0", body["lm"], body["lm_count"])
	}
	if body["check_in"] != "07:52" || body["check_out"] != "17:05" {
		t.Errorf("jam = %v/%v, want 07:52/17:05", body["check_in"], body["check_out"])
	}
	if body["hari_kerja"].(float64) != 0.75 {
		t.Errorf("hari_kerja = %v, want 0.75", body["hari_kerja"])
	}
	if _, err := h.prepareByEmployeeDate(f.empID, f.date); err == nil {
		t.Errorf("preview tidak boleh menulis att_prepares")
	}

	// Override overtime manual.
	code, body = postAutoSync(t, h, h.autoSyncPreview, "/api/v1/attendance/auto-sync/preview", map[string]any{
		"employee_id": f.empID, "date": f.date,
		"check_in": "07:52", "check_out": "17:05", "hari_kerja": 1,
		"overtime": 90,
	})
	if code != http.StatusOK {
		t.Fatalf("preview override -> %d %v", code, body)
	}
	wantOverride := h.calculateManual(90, &f.patID, false, false, false, "FIXED")
	if checkedInt(body["overtime"]) != 90 || checkedInt(body["overtime_count"]) != wantOverride.OvertimeCount {
		t.Errorf("override overtime = %v/%v, want 90/%d", body["overtime"], body["overtime_count"], wantOverride.OvertimeCount)
	}

	// Hari Minggu -> LM.
	code, body = postAutoSync(t, h, h.autoSyncPreview, "/api/v1/attendance/auto-sync/preview", map[string]any{
		"employee_id": f.empGroup, "date": f.sunday,
		"check_in": "08:00", "check_out": "17:00", "hari_kerja": 1,
	})
	if code != http.StatusOK {
		t.Fatalf("preview sunday -> %d %v", code, body)
	}
	wantSunday := h.calculateManual(540, &f.patID, false, true, false, "FIXED")
	if body["is_lm_day"] != true {
		t.Errorf("is_lm_day = %v, want true untuk Minggu", body["is_lm_day"])
	}
	if body["status"] != "lembur" {
		t.Errorf("sunday status = %v, want lembur", body["status"])
	}
	if checkedInt(body["lm"]) != 540 || checkedInt(body["lm_count"]) != wantSunday.LMCount || checkedInt(body["overtime"]) != 0 {
		t.Errorf("sunday lm = %v/%v ot=%v, want 540/%d ot=0", body["lm"], body["lm_count"], body["overtime"], wantSunday.LMCount)
	}
}

func TestAutoSyncSaveUpdatesRowAndCreatesNew(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	f.deployRoster(t, gdb, f.empID, f.date)
	f.deployRoster(t, gdb, f.empGroup, f.wednesday)

	rowID := insertAutoSyncPrepare(t, gdb, f.empID, f.date, map[string]any{
		"check_in": f.date + " 07:00:00", "check_out": f.date + " 16:00:00",
		"status": "hadir", "review_status": "cek", "hari_kerja": 1,
	})

	code, body := postAutoSync(t, h, h.autoSyncSave, "/api/v1/attendance/auto-sync/save", map[string]any{
		"id": rowID, "check_in": "07:52", "check_out": "17:05", "hari_kerja": 0.75,
	})
	if code != http.StatusOK {
		t.Fatalf("save -> %d %v", code, body)
	}
	wantCalc := h.calculateManual(60, &f.patID, false, false, false, "FIXED")
	row, _ := h.loadPrepare(rowID)
	if row.CheckIn.Time.Format("15:04") != "07:52" || row.CheckOut.Time.Format("15:04") != "17:05" {
		t.Errorf("jam = %v/%v, want 07:52/17:05", row.CheckIn.Time, row.CheckOut.Time)
	}
	if row.HariKerja != 0.75 {
		t.Errorf("hari_kerja = %v, want 0.75", row.HariKerja)
	}
	if row.Status != "hadir" || row.ReviewStatus != "lengkap" {
		t.Errorf("status/review = %s/%s, want hadir/lengkap", row.Status, row.ReviewStatus)
	}
	if row.Overtime != 60 || row.OvertimeCount != wantCalc.OvertimeCount || row.LM != 0 || row.LMCount != 0 {
		t.Errorf("ot=%d/%d lm=%d/%d, want ot=60/%d lm=0/0",
			row.Overtime, row.OvertimeCount, row.LM, row.LMCount, wantCalc.OvertimeCount)
	}

	// Buat baris baru untuk anggota periode.
	code, body = postAutoSync(t, h, h.autoSyncSave, "/api/v1/attendance/auto-sync/save", map[string]any{
		"employee_id": f.empGroup, "date": f.wednesday,
		"check_in": "08:00", "check_out": "17:00", "hari_kerja": 1,
	})
	if code != http.StatusOK {
		t.Fatalf("save new -> %d %v", code, body)
	}
	created, err := h.prepareByEmployeeDate(f.empGroup, f.wednesday)
	if err != nil {
		t.Fatalf("baris baru tidak dibuat: %v", err)
	}
	if created.Status != "hadir" || created.ReviewStatus != "lengkap" {
		t.Errorf("baris baru status/review = %s/%s, want hadir/lengkap", created.Status, created.ReviewStatus)
	}
	if created.PeriodeStart.String != f.periodStart || created.PeriodeEnd.String != f.periodEnd {
		t.Errorf("periode baris baru = %s..%s", created.PeriodeStart.String, created.PeriodeEnd.String)
	}
	if !created.ScheduleIn.Valid || created.ScheduleIn.String != "08:00:00" {
		t.Errorf("schedule_in = %v, want 08:00:00", created.ScheduleIn)
	}
}

func TestAutoSyncSaveValidation(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	f.deployRoster(t, gdb, f.empID, f.date)

	rowID := insertAutoSyncPrepare(t, gdb, f.empID, f.date, map[string]any{
		"check_in": f.date + " 07:00:00", "check_out": f.date + " 16:00:00",
		"status": "hadir", "review_status": "cek", "hari_kerja": 1,
	})

	cases := []struct {
		name string
		body map[string]any
	}{
		{"hari_kerja tidak sah", map[string]any{"id": rowID, "check_in": "07:52", "check_out": "17:05", "hari_kerja": 0.4}},
		{"jam tidak valid", map[string]any{"id": rowID, "check_in": "abc", "check_out": "17:05", "hari_kerja": 1}},
		{"non-anggota baru", map[string]any{"employee_id": f.outsider, "date": f.date, "check_in": "08:00", "check_out": "17:00", "hari_kerja": 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, body := postAutoSync(t, h, h.autoSyncSave, "/api/v1/attendance/auto-sync/save", tc.body)
			if code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d %v, want 422", code, body)
			}
		})
	}

	gdb.Exec(`UPDATE att_prepares SET is_locked = 1 WHERE id = ?`, rowID)
	code, body := postAutoSync(t, h, h.autoSyncSave, "/api/v1/attendance/auto-sync/save", map[string]any{
		"id": rowID, "check_in": "07:52", "check_out": "17:05", "hari_kerja": 1,
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("save locked -> %d %v, want 422", code, body)
	}
	row, _ := h.loadPrepare(rowID)
	if row.CheckIn.Time.Format("15:04") != "07:00" {
		t.Errorf("baris terkunci berubah: %v", row.CheckIn.Time)
	}
}

func TestAutoSyncSaveOvernightCheckOut(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	shiftCode := fmt.Sprintf("ITASOV-%06d", time.Now().UnixNano()%1000000)
	ovShiftID := seedManualSyncOvernightShift(t, gdb, shiftCode)
	seedManualSyncRoster(t, gdb, f.emp2, &ovShiftID, &f.patID, f.date, shiftCode, "FIXED", "ML", "scheduled")

	code, body := postAutoSync(t, h, h.autoSyncSave, "/api/v1/attendance/auto-sync/save", map[string]any{
		"employee_id": f.emp2, "date": f.date,
		"check_in": "22:05", "check_out": "06:10", "hari_kerja": 1,
	})
	if code != http.StatusOK {
		t.Fatalf("save overnight -> %d %v", code, body)
	}
	row, err := h.prepareByEmployeeDate(f.emp2, f.date)
	if err != nil {
		t.Fatalf("row tidak dibuat: %v", err)
	}
	if row.CheckOut.Time.Format("2006-01-02 15:04") != "2020-03-10 06:10" {
		t.Errorf("check_out = %v, want 2020-03-10 06:10", row.CheckOut.Time)
	}
}

// ─── Lock ────────────────────────────────────────────────────────────

func TestAutoSyncLockScopesRows(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	insertAutoSyncPrepare(t, gdb, f.empID, f.date, map[string]any{"status": "hadir", "review_status": "lengkap"})
	insertAutoSyncPrepare(t, gdb, f.emp2, f.date, map[string]any{"status": "hadir", "review_status": "lengkap"})
	insertAutoSyncPrepare(t, gdb, f.empGroup, f.date, map[string]any{"status": "hadir", "review_status": "lengkap"})

	code, body := postAutoSync(t, h, h.autoSyncLock, "/api/v1/attendance/auto-sync/lock", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
	})
	if code != http.StatusOK {
		t.Fatalf("lock -> %d %v", code, body)
	}
	data, _ := body["data"].(map[string]any)
	if checkedInt(data["updated"]) != 3 {
		t.Errorf("updated = %v, want 3", data["updated"])
	}
	var lockedCount int
	gdb.Raw(`SELECT COUNT(*) FROM att_prepares WHERE employee_id IN ? AND date = ? AND is_locked = 1 AND locked_at IS NOT NULL`,
		[]int64{f.empID, f.emp2, f.empGroup}, f.date).Scan(&lockedCount)
	if lockedCount != 3 {
		t.Errorf("baris terkunci = %d, want 3", lockedCount)
	}

	// Buka kunci lalu kunci khusus group.
	gdb.Exec(`UPDATE att_prepares SET is_locked = 0, locked_at = NULL, locked_by = NULL WHERE employee_id IN ?`,
		[]int64{f.empID, f.emp2, f.empGroup})
	code, body = postAutoSync(t, h, h.autoSyncLock, "/api/v1/attendance/auto-sync/lock", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID, "group_codes": []string{f.groupCode},
	})
	if code != http.StatusOK {
		t.Fatalf("lock group -> %d %v", code, body)
	}
	data, _ = body["data"].(map[string]any)
	if checkedInt(data["updated"]) != 1 {
		t.Errorf("updated group = %v, want 1", data["updated"])
	}
	var groupLocked, otherLocked int
	gdb.Raw(`SELECT COUNT(*) FROM att_prepares WHERE employee_id = ? AND is_locked = 1`, f.empGroup).Scan(&groupLocked)
	gdb.Raw(`SELECT COUNT(*) FROM att_prepares WHERE employee_id IN ? AND is_locked = 1`, []int64{f.empID, f.emp2}).Scan(&otherLocked)
	if groupLocked != 1 || otherLocked != 0 {
		t.Errorf("group locked=%d other locked=%d, want 1/0", groupLocked, otherLocked)
	}
}

func TestAutoSyncWorktimeNormalizedSakitStaysSakit(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)
	insertAutoSyncPrepare(t, gdb, f.empGroup, f.tuesday, map[string]any{
		"status": "sakit", "review_status": "perekatian", "hari_kerja": 0.5,
	})

	code, body := postAutoSync(t, h, h.autoSyncWorktime, "/api/v1/attendance/auto-sync/worktime", map[string]any{
		"period_id": f.periodID, "work_base_id": f.wbID,
		"start_date": f.tuesday, "end_date": f.tuesday,
		"employee_ids": []int64{f.empGroup},
	})
	if code != http.StatusOK {
		t.Fatalf("worktime -> %d %v", code, body)
	}
	row, _ := h.prepareByEmployeeDate(f.empGroup, f.tuesday)
	if row.Status != "sakit" || row.ReviewStatus != "lengkap" || row.HariKerja != 1 {
		t.Errorf("normalized sakit = %s/%s/%v, want sakit/lengkap/1", row.Status, row.ReviewStatus, row.HariKerja)
	}
}

func TestAutoSyncFetchSkipsFutureDates(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedAutoSyncFixture(t, gdb)

	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	periodName := "IT AutoSync Future " + suffix
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 2, 'active', '2099-02-01', '2099-02-28', 0, NOW(), NOW())`, periodName).Error; err != nil {
		t.Fatalf("future period: %v", err)
	}
	var futurePeriodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE name = ?`, periodName).Scan(&futurePeriodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, futurePeriodID) })

	gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, f.empID, futurePeriodID, f.wbID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ? AND pay_period_id = ?`, f.empID, futurePeriodID)
	})
	seedManualSyncRoster(t, gdb, f.empID, &f.shiftID, &f.patID, "2099-02-02", "ITASS", "FIXED", "P", "scheduled")
	addAutoSyncRawLog(t, gdb, f.code1, "2099-02-02 07:52:00")
	addAutoSyncRawLog(t, gdb, f.code1, "2099-02-02 17:05:00")

	code, body := postAutoSync(t, h, h.autoSyncFetch, "/api/v1/attendance/auto-sync/fetch", map[string]any{
		"period_id": futurePeriodID, "work_base_id": f.wbID,
		"start_date": "2099-02-02", "end_date": "2099-02-02",
		"employee_ids": []int64{f.empID},
	})
	if code != http.StatusOK {
		t.Fatalf("fetch future -> %d %v", code, body)
	}
	stats, _ := body["stats"].(map[string]any)
	if checkedInt(stats["skipped_future"]) == 0 || checkedInt(stats["inserted"]) != 0 {
		t.Errorf("stats = %v, want skipped_future>0 inserted=0", stats)
	}
	if _, err := h.prepareByEmployeeDate(f.empID, "2099-02-02"); err == nil {
		t.Errorf("tanggal masa depan tidak boleh menulis att_prepares")
	}
}
