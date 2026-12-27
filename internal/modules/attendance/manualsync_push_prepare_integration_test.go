package attendance

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

type pushPrepareFixture struct {
	periodID, workBaseID      int64
	selected, other, outsider int64
	groupMember, locked       int64
	groupCode                 string
	date                      string
}

func seedPushPrepareFixture(t *testing.T, gdb *gorm.DB) pushPrepareFixture {
	t.Helper()
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	wbCode := "ITPP" + suffix
	periodName := "IT Push Period " + suffix

	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Push WB', 'plant', 1, NOW(), NOW())`, wbCode).Error; err != nil {
		t.Fatalf("work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID) })

	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 4, 'active', '2099-04-01', '2099-04-30', 0, NOW(), NOW())`, periodName).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE name = ?`, periodName).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	employee := func(tag string) int64 {
		return seedManualSyncEmployee(t, gdb, "ITPP-"+tag+"-"+suffix)
	}
	selected := employee("SEL")
	other := employee("OTH")
	outsider := employee("OUT")
	groupMember := employee("GRP")
	locked := employee("LCK")

	addMember := func(id int64) {
		gdb.Exec(`INSERT INTO employee_period_members
			(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, id, periodID, wbID)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, id) })
	}
	for _, id := range []int64{selected, other, groupMember, locked} {
		addMember(id)
	}

	groupCode := "ITPG" + suffix
	gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT', 'IT Push Group', ?, 1, NOW(), NOW())`, wbID, groupCode)
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, groupCode).Scan(&masterID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_group_masters WHERE id = ?`, masterID) })
	gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, groupMember, masterID, wbID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ?`, masterID)
	})
	groupsJSON := fmt.Sprintf(`[{"label":"IT","master_id":%d,"code":%q,"name":"IT Push Group"}]`, masterID, groupCode)
	gdb.Exec("UPDATE employee_period_members SET `groups` = ? WHERE employee_id = ? AND pay_period_id = ?",
		groupsJSON, groupMember, periodID)

	date := "2099-04-10"
	for _, id := range []int64{selected, other, outsider, groupMember, locked} {
		gdb.Exec(`INSERT INTO att_manual_detect
			(uuid, employee_id, date, review_status, check_in, check_out, time_scan_result, created_at, updated_at)
			VALUES (UUID(), ?, ?, 'lengkap', '2099-04-10 08:00:00', '2099-04-10 17:00:00', '{}', NOW(), NOW())`, id, date)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id IN ?`,
			[]int64{selected, other, outsider, groupMember, locked})
	})

	insertPrepare := func(id int64, isLocked bool) {
		gdb.Exec(`INSERT INTO att_prepares
			(uuid, employee_id, date, periode_start, periode_end, check_in, check_out, status, review_status,
			 lm, lm_count, overtime, overtime_count, late_minutes, is_locked, created_at, updated_at)
			VALUES (UUID(), ?, ?, '2099-04-01', '2099-04-30', '2099-04-10 01:00:00', '2099-04-10 02:00:00', 'hadir', 'lengkap',
			 5, 4, 3, 2, 7, ?, NOW(), NOW())`, id, date, isLocked)
	}
	insertPrepare(selected, false)
	insertPrepare(other, false)
	insertPrepare(locked, true)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_prepares WHERE employee_id IN ?`,
			[]int64{selected, other, outsider, groupMember, locked})
	})

	return pushPrepareFixture{
		periodID: periodID, workBaseID: wbID,
		selected: selected, other: other, outsider: outsider,
		groupMember: groupMember, locked: locked,
		groupCode: groupCode, date: date,
	}
}

func postPushPrepare(t *testing.T, h *handler, body map[string]any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/manual-sync/push-prepare", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.manualSyncPushPrepare(w, req)
	var parsed map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	return w.Code, parsed
}

func pushBody(f pushPrepareFixture) map[string]any {
	return map[string]any{
		"period_id": f.periodID, "work_base_id": f.workBaseID,
		"start_date": "2099-04-01", "end_date": "2099-04-30",
	}
}

func preparedRow(t *testing.T, gdb *gorm.DB, empID int64, date string) (checkIn sql.NullTime, status string, lm, late int) {
	t.Helper()
	_ = gdb.Raw(`SELECT check_in, status, lm, late_minutes FROM att_prepares
		WHERE employee_id = ? AND date = ? AND deleted_at IS NULL LIMIT 1`, empID, date).
		Row().Scan(&checkIn, &status, &lm, &late)
	return
}

func TestManualSyncPushPrepareScopesSelection(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Selected employee only.
	body := pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	code, res := postPushPrepare(t, h, body)
	if code != http.StatusOK || res["success"] != true {
		t.Fatalf("selected push -> %d %v", code, res)
	}
	_, selectedStatus, _, _ := preparedRow(t, gdb, f.selected, f.date)
	if selectedStatus != "hadir" {
		t.Fatalf("selected status = %q, want hadir", selectedStatus)
	}
	_, otherStatus, otherLM, _ := preparedRow(t, gdb, f.other, f.date)
	if otherStatus != "hadir" || otherLM != 5 {
		t.Errorf("other employee changed: status=%q lm=%d", otherStatus, otherLM)
	}
	var outsiderCount int
	gdb.Raw(`SELECT COUNT(*) FROM att_prepares WHERE employee_id = ? AND date = ?`, f.outsider, f.date).Scan(&outsiderCount)
	if outsiderCount != 0 {
		t.Errorf("outsider prepared rows = %d, want 0", outsiderCount)
	}

	// Non-member selected explicitly -> 422.
	body = pushBody(f)
	body["employee_ids"] = []int64{f.outsider}
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("non-member push -> %d, want 422", code)
	}

	// Group scope pushes only the group member.
	body = pushBody(f)
	body["group_codes"] = []string{f.groupCode}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("group push -> %d %v", code, res)
	}
	var groupCount int
	gdb.Raw(`SELECT COUNT(*) FROM att_prepares WHERE employee_id = ? AND date = ?`, f.groupMember, f.date).Scan(&groupCount)
	if groupCount != 1 {
		t.Errorf("group member prepared rows = %d, want 1", groupCount)
	}

	// A group with no members in this period/work base -> 422.
	body = pushBody(f)
	body["group_codes"] = []string{"NO-SUCH-GROUP"}
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("empty group push -> %d, want 422", code)
	}

	// No scope at all -> 422.
	if code, _ := postPushPrepare(t, h, pushBody(f)); code != http.StatusUnprocessableEntity {
		t.Errorf("empty scope push -> %d, want 422", code)
	}

	// Dates outside the period -> 422.
	body = pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	body["start_date"] = "2099-03-01"
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("out-of-period push -> %d, want 422", code)
	}

	// End before the period -> 422.
	body = pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	body["end_date"] = "2099-03-31"
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("end-before-period push -> %d, want 422", code)
	}

	// Start after the period end (end omitted -> defaults to period end) -> 422.
	body = pushBody(f)
	delete(body, "end_date")
	body["employee_ids"] = []int64{f.selected}
	body["start_date"] = "2099-05-01"
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("start-after-period push -> %d, want 422", code)
	}

	// Reversed range inside the period -> 422.
	body = pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	body["start_date"] = "2099-04-20"
	body["end_date"] = "2099-04-10"
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("reversed-range push -> %d, want 422", code)
	}

	// Missing work base -> 422.
	body = pushBody(f)
	delete(body, "work_base_id")
	body["employee_ids"] = []int64{f.selected}
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("missing work base -> %d, want 422", code)
	}
}

func seedPushPrepareLeave(t *testing.T, gdb *gorm.DB, empID int64, date, code string) int64 {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO leave_types
		(uuid, code, name, category, balance_type, day_count_basis, is_active, sort_order, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Izin', 'leave', 'none', 'calendar', 1, 0, NOW(), NOW())`, code).Error; err != nil {
		t.Fatalf("leave type: %v", err)
	}
	var typeID int64
	gdb.Raw(`SELECT id FROM leave_types WHERE code = ? ORDER BY id DESC LIMIT 1`, code).Scan(&typeID)
	reqUUID := randomUUID()
	gdb.Exec(`INSERT INTO leave_requests
		(uuid, employee_id, leave_type_id, start_date, end_date, tanggal_transaksi,
		 days_requested, days_calendar, days_working, day_count_basis, reason, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, 1, 1, 'calendar', 'IT', 'approved', NOW(), NOW())`,
		reqUUID, empID, typeID, date, date, date)
	var reqID int64
	gdb.Raw(`SELECT id FROM leave_requests WHERE uuid = ?`, reqUUID).Scan(&reqID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM leave_requests WHERE id = ?`, reqID)
		gdb.Exec(`DELETE FROM leave_types WHERE id = ?`, typeID)
	})
	return reqID
}

func TestManualSyncPushPrepareStatusAndOverwrite(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Off row: status off, detected times survive.
	gdb.Exec(`UPDATE att_manual_detect SET work_pattern_type = 'OFF'
		WHERE employee_id = ? AND date = ?`, f.selected, f.date)
	body := pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	code, res := postPushPrepare(t, h, body)
	if code != http.StatusOK || res["success"] != true {
		t.Fatalf("off push -> %d %v", code, res)
	}
	checkIn, status, lm, late := preparedRow(t, gdb, f.selected, f.date)
	if status != "off" || !checkIn.Valid || lm != 0 || late != 7 {
		t.Errorf("off row: status=%q checkIn=%v lm=%d late=%d; want off, set, 0, 7",
			status, checkIn, lm, late)
	}

	// Leave row: status = leave code, times cleared.
	leaveCode := "iz" + fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	reqID := seedPushPrepareLeave(t, gdb, f.other, f.date, leaveCode)
	gdb.Exec(`UPDATE att_manual_detect SET leave_id = ? WHERE employee_id = ? AND date = ?`,
		reqID, f.other, f.date)
	body = pushBody(f)
	body["employee_ids"] = []int64{f.other}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("leave push -> %d %v", code, res)
	}
	checkIn, status, lm, _ = preparedRow(t, gdb, f.other, f.date)
	if status != leaveCode || checkIn.Valid || lm != 0 {
		t.Errorf("leave row: status=%q checkIn=%v lm=%d; want %q, NULL, 0",
			status, checkIn, lm, leaveCode)
	}

	// Locked row stays exactly as it was and is counted as skipped.
	body = pushBody(f)
	body["employee_ids"] = []int64{f.locked}
	code, res = postPushPrepare(t, h, body)
	if code != http.StatusOK || res["skipped"] != float64(1) {
		t.Fatalf("locked push -> %d %v", code, res)
	}
	lockedIn, lockedStatus, lockedLM, lockedLate := preparedRow(t, gdb, f.locked, f.date)
	if !lockedIn.Valid || lockedStatus != "hadir" || lockedLM != 5 || lockedLate != 7 {
		t.Errorf("locked row changed: in=%v status=%q lm=%d late=%d",
			lockedIn, lockedStatus, lockedLM, lockedLate)
	}

	// An unknown leave id falls back to scan logic instead of erasing times.
	gdb.Exec(`UPDATE att_manual_detect SET leave_id = 999999999 WHERE employee_id = ? AND date = ?`,
		f.groupMember, f.date)
	body = pushBody(f)
	body["employee_ids"] = []int64{f.groupMember}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("unknown leave push -> %d %v", code, res)
	}
	fallbackIn, fallbackStatus, _, _ := preparedRow(t, gdb, f.groupMember, f.date)
	if fallbackStatus != "hadir" || !fallbackIn.Valid {
		t.Errorf("unknown leave row: status=%q in=%v; want hadir and set", fallbackStatus, fallbackIn)
	}
}

func preparedAnalysis(t *testing.T, gdb *gorm.DB, empID int64, date string) (status, review string, lm, lmCount, overtime, overtimeCount int) {
	t.Helper()
	_ = gdb.Raw(`SELECT status, review_status, lm, lm_count, overtime, overtime_count
		FROM att_prepares WHERE employee_id = ? AND date = ? AND deleted_at IS NULL LIMIT 1`, empID, date).
		Row().Scan(&status, &review, &lm, &lmCount, &overtime, &overtimeCount)
	return
}

func preparedHariKerja(t *testing.T, gdb *gorm.DB, empID int64, date string) float64 {
	t.Helper()
	var hari sql.NullFloat64
	_ = gdb.Raw(`SELECT hari_kerja FROM att_prepares
		WHERE employee_id = ? AND date = ? AND deleted_at IS NULL LIMIT 1`, empID, date).
		Row().Scan(&hari)
	if !hari.Valid {
		t.Fatalf("hari_kerja prepare %d/%s NULL", empID, date)
	}
	return hari.Float64
}

// Push Prepare menyalin hari_kerja hasil analisis manual apa adanya, termasuk
// 0 (off/lembur) dan -1 (absen/izin), ke baris yang sudah ada maupun baris baru.
func TestManualSyncPushPrepareKeepsHariKerja(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Update baris lama: -1 dan 0 tidak boleh jatuh ke 1.
	gdb.Exec(`UPDATE att_manual_detect SET hari_kerja = -1 WHERE employee_id = ? AND date = ?`, f.selected, f.date)
	gdb.Exec(`UPDATE att_manual_detect SET hari_kerja = 0 WHERE employee_id = ? AND date = ?`, f.other, f.date)
	// Insert baris baru: nilai 0 dipakai, bukan default tabel 1.00.
	gdb.Exec(`UPDATE att_manual_detect SET hari_kerja = 0 WHERE employee_id = ? AND date = ?`, f.groupMember, f.date)
	body := pushBody(f)
	body["employee_ids"] = []int64{f.selected, f.other}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("update push -> %d %v", code, res)
	}
	if got := preparedHariKerja(t, gdb, f.selected, f.date); got != -1 {
		t.Errorf("update hari_kerja = %v, want -1", got)
	}
	if got := preparedHariKerja(t, gdb, f.other, f.date); got != 0 {
		t.Errorf("update hari_kerja = %v, want 0", got)
	}

	body = pushBody(f)
	body["employee_ids"] = []int64{f.groupMember}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("insert push -> %d %v", code, res)
	}
	if got := preparedHariKerja(t, gdb, f.groupMember, f.date); got != 0 {
		t.Errorf("insert hari_kerja = %v, want 0", got)
	}

	// Baris baru kedua dengan -1.
	if err := gdb.Exec(`INSERT INTO att_manual_detect
		(uuid, employee_id, date, review_status, hari_kerja, time_scan_result, created_at, updated_at)
		VALUES (UUID(), ?, ?, 'perhatian', -1, '{}', NOW(), NOW())`,
		f.groupMember, "2099-04-11").Error; err != nil {
		t.Fatalf("insert manual row: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ? AND date = ?`, f.groupMember, "2099-04-11")
		gdb.Exec(`DELETE FROM att_prepares WHERE employee_id = ? AND date = ?`, f.groupMember, "2099-04-11")
	})
	body = pushBody(f)
	body["employee_ids"] = []int64{f.groupMember}
	body["start_date"] = "2099-04-11"
	body["end_date"] = "2099-04-11"
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("insert -1 push -> %d %v", code, res)
	}
	if got := preparedHariKerja(t, gdb, f.groupMember, "2099-04-11"); got != -1 {
		t.Errorf("insert hari_kerja = %v, want -1", got)
	}
}

func TestManualSyncPushPrepareMapsAnalysis(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Weekday row: analysis overtime goes to att_prepares.overtime.
	gdb.Exec(`UPDATE att_manual_detect SET status = 'lembur', review_status = 'over_hour', overtime = 90
		WHERE employee_id = ? AND date = ?`, f.selected, f.date)
	body := pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("weekday push -> %d %v", code, res)
	}
	status, review, lm, lmCount, overtime, overtimeCount := preparedAnalysis(t, gdb, f.selected, f.date)
	wantWeekday := h.calculateManual(90, nil, false, false, false, "")
	if status != "lembur" || review != "over_hour" {
		t.Errorf("weekday status/review = %q/%q, want lembur/over_hour", status, review)
	}
	if overtime != 90 || overtimeCount != wantWeekday.OvertimeCount || overtimeCount == 0 || lm != 0 || lmCount != 0 {
		t.Errorf("weekday overtime=%d count=%d lm=%d lmCount=%d, want 90/%d/0/0",
			overtime, overtimeCount, lm, lmCount, wantWeekday.OvertimeCount)
	}

	// Sunday row: analysis overtime goes to att_prepares.lm.
	// LM 8 jam = 480 menit → lm_count (480−60)×2 = 840 menit (14 jam).
	sunday := "2099-04-05"
	if err := gdb.Exec(`INSERT INTO att_manual_detect
		(uuid, employee_id, date, status, review_status, overtime, check_in, check_out, time_scan_result, created_at, updated_at)
		VALUES (UUID(), ?, ?, 'lembur', 'lengkap', 480, '2099-04-05 08:00:00', '2099-04-05 16:00:00', '{}', NOW(), NOW())`,
		f.other, sunday).Error; err != nil {
		t.Fatalf("insert sunday row: %v", err)
	}
	body = pushBody(f)
	body["employee_ids"] = []int64{f.other}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("sunday push -> %d %v", code, res)
	}
	status, _, lm, lmCount, overtime, overtimeCount = preparedAnalysis(t, gdb, f.other, sunday)
	if status != "lembur" {
		t.Errorf("sunday status = %q, want lembur", status)
	}
	if lm != 480 || lmCount != 840 || overtime != 0 || overtimeCount != 0 {
		t.Errorf("sunday lm=%d count=%d overtime=%d count=%d, want 480/840/0/0",
			lm, lmCount, overtime, overtimeCount)
	}
}

func TestManualSyncPushPrepareWarnsWhenNotComputed(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	body := pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	code, res := postPushPrepare(t, h, body)
	if code != http.StatusOK || res["success"] != true {
		t.Fatalf("push -> %d %v", code, res)
	}
	msg, _ := res["message"].(string)
	if !strings.Contains(msg, "belum dihitung") {
		t.Fatalf("message = %q, want warning 'belum dihitung'", msg)
	}
	_, status, _, _ := preparedRow(t, gdb, f.selected, f.date)
	if status != "hadir" {
		t.Fatalf("fallback status = %q, want hadir", status)
	}
}
