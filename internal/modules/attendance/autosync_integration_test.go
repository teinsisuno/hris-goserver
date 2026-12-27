package attendance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func autoSyncGet(t *testing.T, path string, handler http.HandlerFunc) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	handler(w, req)
	var parsed map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("decode %s: %v (body %s)", path, err, w.Body.String())
	}
	return w.Code, parsed
}

func autoSyncDataURL(f pushPrepareFixture, start, end string, extra string) string {
	return fmt.Sprintf("/api/v1/attendance/auto-sync/data?period_id=%d&work_base_id=%d&start_date=%s&end_date=%s%s",
		f.periodID, f.workBaseID, start, end, extra)
}

func autoSyncStatsURL(f pushPrepareFixture, start, end string, extra string) string {
	return fmt.Sprintf("/api/v1/attendance/auto-sync/stats?period_id=%d&work_base_id=%d&start_date=%s&end_date=%s%s",
		f.periodID, f.workBaseID, start, end, extra)
}

func TestAutoSyncDataReturnsMembersAndWeekRows(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	code, body := autoSyncGet(t, autoSyncDataURL(f, "2099-04-08", "2099-04-14", ""), h.autoSyncData)
	if code != http.StatusOK {
		t.Fatalf("data -> %d %v", code, body)
	}

	employees, ok := body["employees"].([]any)
	if !ok {
		t.Fatalf("employees = %#v, want array", body["employees"])
	}
	if len(employees) != 4 {
		t.Errorf("employees = %d, want 4 anggota periode", len(employees))
	}
	seen := map[int64]map[string]any{}
	for _, raw := range employees {
		emp, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("employee row = %#v", raw)
		}
		seen[int64(emp["id"].(float64))] = emp
	}
	for _, id := range []int64{f.selected, f.other, f.groupMember, f.locked} {
		if _, ok := seen[id]; !ok {
			t.Errorf("employee %d tidak ada di respons", id)
		}
	}
	if _, ok := seen[f.outsider]; ok {
		t.Errorf("outsider %d tidak boleh muncul", f.outsider)
	}

	groupEmp, ok := seen[f.groupMember]
	if !ok {
		t.Fatalf("group member hilang")
	}
	codes, ok := groupEmp["group_codes"].([]any)
	if !ok || len(codes) != 1 || codes[0] != f.groupCode {
		t.Errorf("group_member group_codes = %#v, want [%s]", groupEmp["group_codes"], f.groupCode)
	}
	if sel, ok := seen[f.selected]; !ok {
		t.Fatalf("selected hilang")
	} else if codes, ok := sel["group_codes"].([]any); !ok || len(codes) != 0 {
		t.Errorf("selected group_codes = %#v, want []", sel["group_codes"])
	}

	rows, ok := body["rows"].([]any)
	if !ok {
		t.Fatalf("rows = %#v, want array", body["rows"])
	}
	if len(rows) != 3 {
		t.Errorf("rows = %d, want 3 baris prepare (selected, other, locked)", len(rows))
	}
	rowByEmp := map[int64]map[string]any{}
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("row = %#v", raw)
		}
		if row["date"] != f.date {
			t.Errorf("row date = %v, want %s", row["date"], f.date)
		}
		rowByEmp[int64(row["employee_id"].(float64))] = row
	}
	lockedRow, ok := rowByEmp[f.locked]
	if !ok {
		t.Fatalf("baris locked hilang")
	}
	if lockedRow["is_locked"] != true {
		t.Errorf("locked row is_locked = %v, want true", lockedRow["is_locked"])
	}
	if lockedRow["status"] != "hadir" || lockedRow["review_status"] != "lengkap" {
		t.Errorf("locked row status/review = %v/%v", lockedRow["status"], lockedRow["review_status"])
	}
	if _, ok := lockedRow["hari_kerja"]; !ok {
		t.Errorf("locked row tidak memuat hari_kerja: %#v", lockedRow)
	}
	if _, ok := lockedRow["lm"]; !ok {
		t.Errorf("locked row tidak memuat lm: %#v", lockedRow)
	}

	leaveTypes, ok := body["leave_types"].([]any)
	if !ok {
		t.Errorf("leave_types = %#v, want array", body["leave_types"])
	} else if len(leaveTypes) == 0 {
		t.Errorf("leave_types kosong")
	}
}

func TestAutoSyncDataFiltersByGroupCode(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)
	// Snapshot murni: hapus keanggotaan live; filter tetap memakai groups JSON
	// di employee_period_members.
	gdb.Exec(`DELETE FROM employee_group_members WHERE employee_id = ?`, f.groupMember)

	code, body := autoSyncGet(t,
		autoSyncDataURL(f, "2099-04-08", "2099-04-14", "&group_codes[]="+f.groupCode), h.autoSyncData)
	if code != http.StatusOK {
		t.Fatalf("data by group -> %d %v", code, body)
	}
	employees, _ := body["employees"].([]any)
	if len(employees) != 1 {
		t.Fatalf("employees = %d, want 1 (group member)", len(employees))
	}
	emp := employees[0].(map[string]any)
	if int64(emp["id"].(float64)) != f.groupMember {
		t.Errorf("employee = %v, want group member %d", emp["id"], f.groupMember)
	}
	if rows, _ := body["rows"].([]any); len(rows) != 0 {
		t.Errorf("rows = %d, want 0 (group member belum punya prepare)", len(rows))
	}
}

func TestAutoSyncDataShowsNIPAndBagian(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	suffix := fmt.Sprintf("%d", f.periodID)
	nip := "NIP-" + suffix
	if err := gdb.Exec(`UPDATE employees SET nip = ? WHERE id = ?`, nip, f.selected).Error; err != nil {
		t.Fatalf("update nip: %v", err)
	}
	deptCode := "ITD" + suffix
	if err := gdb.Exec(`INSERT INTO departments (uuid, code, name, is_active, level, created_at, updated_at)
		VALUES (UUID(), ?, 'Ink & Color', 1, 1, NOW(), NOW())`, deptCode).Error; err != nil {
		t.Fatalf("insert department: %v", err)
	}
	var deptID int64
	gdb.Raw(`SELECT id FROM departments WHERE code = ?`, deptCode).Scan(&deptID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM departments WHERE id = ?`, deptID) })

	histUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, work_base_id, department_id, start_date, periode_aktif, created_at, updated_at)
		VALUES (?, ?, ?, ?, '2099-04-01', 0, NOW(), NOW())`,
		histUUID, f.selected, f.workBaseID, deptID).Error; err != nil {
		t.Fatalf("insert work history: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_work_histories WHERE uuid = ?`, histUUID) })

	code, body := autoSyncGet(t, autoSyncDataURL(f, "2099-04-08", "2099-04-14", ""), h.autoSyncData)
	if code != http.StatusOK {
		t.Fatalf("data -> %d %v", code, body)
	}
	found := false
	for _, raw := range body["employees"].([]any) {
		emp := raw.(map[string]any)
		if int64(emp["id"].(float64)) == f.selected {
			found = true
			if emp["nip"] != nip {
				t.Errorf("nip = %v, want %s", emp["nip"], nip)
			}
			if emp["bagian"] != "Ink & Color" {
				t.Errorf("bagian = %v, want Ink & Color", emp["bagian"])
			}
		}
	}
	if !found {
		t.Fatalf("selected employee tidak ada di respons")
	}
}

func TestAutoSyncDataValidation(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	cases := []struct {
		name string
		url  string
		want int
	}{
		{"range lebih dari 7 hari", autoSyncDataURL(f, "2099-04-01", "2099-04-09", ""), http.StatusUnprocessableEntity},
		{"range di luar periode", autoSyncDataURL(f, "2099-05-01", "2099-05-07", ""), http.StatusUnprocessableEntity},
		{"end sebelum start", autoSyncDataURL(f, "2099-04-14", "2099-04-08", ""), http.StatusUnprocessableEntity},
		{"tanpa period_id", fmt.Sprintf("/api/v1/attendance/auto-sync/data?work_base_id=%d&start_date=2099-04-08&end_date=2099-04-14", f.workBaseID), http.StatusUnprocessableEntity},
		{"work base tidak valid", fmt.Sprintf("/api/v1/attendance/auto-sync/data?period_id=%d&work_base_id=999999999&start_date=2099-04-08&end_date=2099-04-14", f.periodID), http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _ := autoSyncGet(t, tc.url, h.autoSyncData)
			if code != tc.want {
				t.Errorf("status = %d, want %d", code, tc.want)
			}
		})
	}
}

func TestAutoSyncStatsCountsCards(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Fixture: selected/other/locked punya prepare hadir pada 2099-04-10
	// (locked terkunci). Tambah baris lain untuk melengkapi status kartu.
	extra := []struct {
		empID  int64
		date   string
		status string
		review string
		locked bool
	}{
		{f.selected, "2099-04-11", "absent", "perhatian", false},
		{f.other, "2099-04-11", "itm", "lengkap", false},
		{f.groupMember, "2099-04-11", "skt", "lengkap", false},
		{f.locked, "2099-04-11", "ct", "lengkap", false},
		{f.selected, "2099-04-12", "hadir", "perhatian", false},
	}
	for _, row := range extra {
		if err := gdb.Exec(`INSERT INTO att_prepares
			(uuid, employee_id, date, periode_start, periode_end, status, review_status,
			 hari_kerja, is_locked, created_at, updated_at)
			VALUES (UUID(), ?, ?, '2099-04-01', '2099-04-30', ?, ?, 1, ?, NOW(), NOW())`,
			row.empID, row.date, row.status, row.review, row.locked).Error; err != nil {
			t.Fatalf("insert prepare %s %s: %v", row.date, row.status, err)
		}
	}

	code, body := autoSyncGet(t, autoSyncStatsURL(f, "2099-04-10", "2099-04-14", ""), h.autoSyncStats)
	if code != http.StatusOK {
		t.Fatalf("stats -> %d %v", code, body)
	}
	want := map[string]float64{
		"total": 8, "hadir": 4, "absen": 1, "cuti": 1, "izin": 1, "sakit": 1,
		"perhatian": 2, "terkunci": 1, "perhatian_terkunci": 3,
	}
	for key, w := range want {
		got, ok := body[key].(float64)
		if !ok {
			t.Errorf("%s = %#v, want %v", key, body[key], w)
			continue
		}
		if got != w {
			t.Errorf("%s = %v, want %v", key, got, w)
		}
	}

	// Filter tab group: hanya baris group member (skt).
	code, body = autoSyncGet(t,
		autoSyncStatsURL(f, "2099-04-10", "2099-04-14", "&group_codes[]="+f.groupCode), h.autoSyncStats)
	if code != http.StatusOK {
		t.Fatalf("stats by group -> %d %v", code, body)
	}
	if body["total"].(float64) != 1 || body["sakit"].(float64) != 1 || body["hadir"].(float64) != 0 {
		t.Errorf("stats group = %v, want total=1 sakit=1 hadir=0", body)
	}
}

func TestAutoSyncStatsDefaultsToPeriodRange(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	url := fmt.Sprintf("/api/v1/attendance/auto-sync/stats?period_id=%d&work_base_id=%d", f.periodID, f.workBaseID)
	code, body := autoSyncGet(t, url, h.autoSyncStats)
	if code != http.StatusOK {
		t.Fatalf("stats -> %d %v", code, body)
	}
	if body["total"].(float64) != 3 || body["hadir"].(float64) != 3 {
		t.Errorf("stats default periode = %v, want total=3 hadir=3", body)
	}
	if body["terkunci"].(float64) != 1 || body["perhatian_terkunci"].(float64) != 1 {
		t.Errorf("stats locked = %v, want terkunci=1 perhatian_terkunci=1", body)
	}
}

func TestAutoSyncEmployeesReturnsPeriodMembers(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	url := fmt.Sprintf("/api/v1/attendance/auto-sync/employees?period_id=%d&work_base_id=%d&start_date=2099-04-01&end_date=2099-04-30",
		f.periodID, f.workBaseID)
	code, body := autoSyncGet(t, url, h.autoSyncEmployees)
	if code != http.StatusOK {
		t.Fatalf("employees -> %d %v", code, body)
	}
	rows, ok := body["data"].([]any)
	if !ok {
		t.Fatalf("data = %#v, want array", body["data"])
	}
	if len(rows) != 4 {
		t.Errorf("employees = %d, want 4 anggota periode", len(rows))
	}
	for _, raw := range rows {
		row := raw.(map[string]any)
		if int64(row["id"].(float64)) == f.outsider {
			t.Errorf("outsider %d tidak boleh muncul", f.outsider)
		}
		if _, ok := row["roster_days"]; !ok {
			t.Errorf("row tanpa roster_days: %#v", row)
		}
	}
}

func TestAutoSyncConfigRoundTrip(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)

	var backup struct {
		ID     int64  `gorm:"column:id"`
		Config string `gorm:"column:config"`
	}
	gdb.Raw(`SELECT id, config FROM attendance_configs WHERE page = 'auto-sync' ORDER BY id LIMIT 1`).Scan(&backup)
	t.Cleanup(func() {
		if backup.ID > 0 {
			gdb.Exec(`UPDATE attendance_configs SET config = ? WHERE id = ?`, backup.Config, backup.ID)
		} else {
			gdb.Exec(`DELETE FROM attendance_configs WHERE page = 'auto-sync'`)
		}
	})

	router := chi.NewRouter()
	router.Get("/api/v1/attendance/configs/{page}", h.configShow)
	router.Put("/api/v1/attendance/configs/{page}", h.configUpdate)

	payload := map[string]any{
		"config": map[string]any{
			"display_tabs":               []any{map[string]any{"id": "t1", "name": "Tab 1", "codes": []any{"X"}}},
			"worktime_tolerance_minutes": 15,
		},
	}
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/attendance/configs/auto-sync", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("save config -> %d %s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/attendance/configs/auto-sync", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("show config -> %d %s", w.Code, w.Body.String())
	}
	var shown struct {
		Data struct {
			Config map[string]any `json:"config"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &shown); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	cfg := shown.Data.Config
	if got, _ := cfg["worktime_tolerance_minutes"].(float64); got != 15 {
		t.Errorf("worktime_tolerance_minutes = %v, want 15", cfg["worktime_tolerance_minutes"])
	}
	if got, _ := cfg["rounding_tolerance_minutes"].(float64); got != 6 {
		t.Errorf("default rounding_tolerance_minutes = %v, want 6", cfg["rounding_tolerance_minutes"])
	}
	tabs, _ := cfg["display_tabs"].([]any)
	if len(tabs) != 1 {
		t.Errorf("display_tabs = %#v, want 1 tab", cfg["display_tabs"])
	}
}
