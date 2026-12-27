package attendance

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestLengkapiManualSyncManualOutPreservedUnlessOverwrite(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LK-%d", nano)
	date := "2099-03-02"

	empID := seedManualSyncEmployee(t, gdb, code)
	patID := seedManualSyncPattern(t, gdb, fmt.Sprintf("IT-MS-LKP-%d", nano), "FIXED")
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-MS-LKS-%d", nano), false, "08:00:00", "17:00:00")
	seedManualSyncRoster(t, gdb, empID, &shiftID, &patID, date, "P", "FIXED", "P", "scheduled")

	if err := gdb.Exec(`INSERT INTO att_raw_logs
		(employee_code, scan_datetime, machine_name, created_at, updated_at)
		VALUES (?, ?, 'IT', NOW(), NOW())`, code, date+" 07:55:00").Error; err != nil {
		t.Fatalf("insert raw log: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code = ?`, code) })

	recID := seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	if err := gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, review_status = 'perhatian' WHERE id = ?`,
		date+" 07:55:00", recID).Error; err != nil {
		t.Fatalf("update detect: %v", err)
	}

	stats := h.lengkapiManualSync(date, date, []int64{empID}, true, 0)
	if stats["lengkap"] != 1 || stats["diisi"] != 1 || stats["gagal"] != 0 {
		t.Fatalf("stats = %+v, want lengkap=1 diisi=1 gagal=0", stats)
	}

	var got struct {
		CheckOut     sql.NullTime `gorm:"column:check_out"`
		ReviewStatus string       `gorm:"column:review_status"`
		TSR          string       `gorm:"column:time_scan_result"`
	}
	gdb.Raw(`SELECT check_out, review_status, time_scan_result FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckOut.Valid || got.CheckOut.Time.Format("15:04") != "17:00" || got.ReviewStatus != "lengkap" {
		t.Fatalf("after lengkapi = %+v, want 17:00/lengkap", got)
	}
	if !containsManualMarker(got.TSR, "manual_out", "17:00") {
		t.Fatalf("time_scan_result missing manual_out: %s", got.TSR)
	}

	// Without overwrite, the filled manual check-out is kept.
	h.fetchManualSync(date, date, []int64{empID}, false, 0)
	gdb.Raw(`SELECT check_out, review_status, time_scan_result FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckOut.Valid || got.CheckOut.Time.Format("15:04") != "17:00" || got.ReviewStatus != "lengkap" {
		t.Fatalf("after non-overwrite = %+v, want manual 17:00/lengkap preserved", got)
	}
	if !containsManualMarker(got.TSR, "manual_out", "17:00") {
		t.Fatalf("time_scan_result missing manual_out after non-overwrite: %s", got.TSR)
	}

	// With overwrite, the whole row is replaced by detection: no scan for
	// check-out exists, so it becomes empty and the manual marker is dropped.
	h.fetchManualSync(date, date, []int64{empID}, true, 0)
	gdb.Raw(`SELECT check_out, review_status, time_scan_result FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if got.CheckOut.Valid || got.ReviewStatus != "perhatian" {
		t.Fatalf("after overwrite = %+v, want empty check_out/perhatian", got)
	}
	if containsManualMarker(got.TSR, "manual_out", "17:00") {
		t.Fatalf("time_scan_result still has manual_out after overwrite: %s", got.TSR)
	}
}

func TestLengkapiManualSyncSkipsLengkapRows(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LSKIP-%d", nano)
	date := "2099-03-03"

	empID := seedManualSyncEmployee(t, gdb, code)
	recID := seedManualDetect(t, gdb, empID, date, nil)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, check_out = ?, review_status = 'lengkap' WHERE id = ?`,
		date+" 08:00:00", date+" 17:00:00", recID)

	stats := h.lengkapiManualSync(date, date, []int64{empID}, false, 0)
	if stats["lengkap"] != 0 || stats["diisi"] != 0 {
		t.Fatalf("stats = %+v, want no changes", stats)
	}
	var row struct {
		ReviewStatus string       `gorm:"column:review_status"`
		CheckOut     sql.NullTime `gorm:"column:check_out"`
	}
	gdb.Raw(`SELECT review_status, check_out FROM att_manual_detect WHERE id = ?`, recID).Scan(&row)
	if row.ReviewStatus != "lengkap" || !row.CheckOut.Valid || row.CheckOut.Time.Format("15:04") != "17:00" {
		t.Fatalf("row changed: review=%s out=%v", row.ReviewStatus, row.CheckOut)
	}
}

func TestLengkapiManualSyncStatusOnlySurvivesNonOverwrite(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LKSO-%d", nano)
	date := "2099-03-06"

	empID := seedManualSyncEmployee(t, gdb, code)
	patID := seedManualSyncPattern(t, gdb, fmt.Sprintf("IT-MS-LKSOP-%d", nano), "FIXED")
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-MS-LKSOS-%d", nano), false, "08:00:00", "17:00:00")
	seedManualSyncRoster(t, gdb, empID, &shiftID, &patID, date, "L", "FIXED", "L", "holiday")

	recID := seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET work_pattern_type = 'FIXED' WHERE id = ?`, recID)

	// Hari libur (L) tanpa scan menjadi lengkap tanpa jam dan tanpa marker
	// manual di time_scan_result.
	stats := h.lengkapiManualSync(date, date, []int64{empID}, false, 0)
	if stats["lengkap"] != 1 {
		t.Fatalf("stats = %+v, want lengkap=1", stats)
	}

	// Tanpa Timpa, penyelesaian status-only dipertahankan.
	h.fetchManualSync(date, date, []int64{empID}, false, 0)
	var reviewStatus string
	gdb.Raw(`SELECT review_status FROM att_manual_detect WHERE id = ?`, recID).Scan(&reviewStatus)
	if reviewStatus != "lengkap" {
		t.Fatalf("after non-overwrite review = %q, want lengkap", reviewStatus)
	}

	// Dengan Timpa, baris dihitung ulang dari deteksi: tidak ada scan dan
	// tidak ada jam, sehingga kembali ke perhatian.
	h.fetchManualSync(date, date, []int64{empID}, true, 0)
	gdb.Raw(`SELECT review_status FROM att_manual_detect WHERE id = ?`, recID).Scan(&reviewStatus)
	if reviewStatus != "perhatian" {
		t.Fatalf("after overwrite review = %q, want perhatian", reviewStatus)
	}
}

func TestLengkapiManualSyncUsesShiftExternalWhenRosterMissing(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LFB-%d", nano)
	date := "2099-03-04"

	empID := seedManualSyncEmployee(t, gdb, code)
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-MS-LFBS-%d", nano), false, "08:00:00", "17:00:00")
	gdb.Exec(`UPDATE sch_shifts SET external_code = 'L' WHERE id = ?`, shiftID)
	seedManualSyncRoster(t, gdb, empID, &shiftID, nil, date, "L", "FIXED", "L", "holiday")
	gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE employee_id = ? AND date = ?`, empID, date)

	seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET work_pattern_type = 'FIXED' WHERE employee_id = ? AND date = ?`, empID, date)

	stats := h.lengkapiManualSync(date, date, []int64{empID}, false, 0)
	if stats["lengkap"] != 1 {
		t.Fatalf("stats = %+v, want lengkap=1 from shift external L", stats)
	}
}

func containsManualMarker(tsr, key, value string) bool {
	m := jsonBytesToMap([]byte(tsr))
	v, _ := m[key].(string)
	return v == value
}

func TestManualSyncLengkapiRejectsNonMember(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	periodID, wbID, memberID := seedManualSyncScope(t, gdb, nano)
	outsiderID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-OUT-%d", nano))

	body := map[string]any{
		"period_id": periodID, "work_base_id": wbID,
		"start_date": "2099-03-05", "end_date": "2099-03-05",
		"employee_ids":   []any{float64(memberID), float64(outsiderID)},
		"lengkapi_absen": false,
	}
	code, _ := postManualSyncLengkapi(t, h, body)
	if code != 422 {
		t.Fatalf("http = %d, want 422", code)
	}
}

func TestManualSyncEmployeesGroupFilter(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	periodID, wbID, memberID := seedManualSyncScope(t, gdb, nano)
	// Anggota kedua di periode/buku yang sama, tetapi bukan anggota group:
	// tanpa filter group endpoint akan mengembalikan dua baris.
	otherID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-GRP-O-%d", nano))
	gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), otherID, periodID, wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, otherID) })

	code := fmt.Sprintf("IT-MS-GRP-%d", nano)
	gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (?, ?, 'PERHITUNGAN', 'IT Group', ?, 1, NOW(), NOW())`,
		randomUUID(), wbID, code)
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, code).Scan(&masterID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_group_masters WHERE id = ?`, masterID) })

	// Snapshot murni: memberID cocok lewat groups JSON di Karyawan Periode;
	// otherID punya keanggotaan live tanpa snapshot sehingga harus diabaikan.
	groupsJSON := fmt.Sprintf(`[{"label":"PERHITUNGAN","master_id":%d,"code":%q,"name":"IT Group"}]`, masterID, code)
	gdb.Exec("UPDATE employee_period_members SET `groups` = ? WHERE employee_id = ? AND pay_period_id = ?",
		groupsJSON, memberID, periodID)
	gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), otherID, masterID, wbID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ?`, masterID)
	})

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf(
		"/api/v1/attendance/manual-sync/employees?period_id=%d&work_base_id=%d&start_date=2099-03-05&end_date=2099-03-05&group_codes[]=%s",
		periodID, wbID, code), nil)
	w := httptest.NewRecorder()
	h.manualSyncEmployees(w, req)
	var resp struct {
		Data []struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if len(resp.Data) != 1 || resp.Data[0].ID != memberID {
		t.Fatalf("group filter rows = %+v, want only %d", resp.Data, memberID)
	}
}

func postManualSyncLengkapi(t *testing.T, h *handler, body map[string]any) (int, string) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/manual-sync/lengkapi", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.manualSyncLengkapi(w, req)
	return w.Code, w.Body.String()
}

// seedManualSyncScope creates a pay period, work base, and one member employee.
func seedManualSyncScope(t *testing.T, gdb *gorm.DB, nano int64) (int64, int64, int64) {
	t.Helper()
	wbCode := fmt.Sprintf("ITWB-%012d", nano%1_000_000_000_000)
	gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT WB', 'plant', 1, NOW(), NOW())`, randomUUID(), wbCode)
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID) })

	periodUUID := randomUUID()
	gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (?, 'IT Period', 2099, 3, 'active', '2099-03-01', '2099-03-31', 0, NOW(), NOW())`, periodUUID)
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE uuid = ?`, periodUUID).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	empID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-MEM-%d", nano))
	gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), empID, periodID, wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID) })
	return periodID, wbID, empID
}
