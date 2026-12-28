package attendance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	payrollread "hris/internal/modules/payroll/readservice"
)

// TestOvertimePeriodMemberScope memastikan halaman Hitung Lembur dan UM memakai
// keanggotaan Karyawan Periode (periode × work base) sebagai penentu karyawan,
// bukan riwayat penempatan. Fixture sengaja tidak membuat
// employee_work_histories: tanpa period_id jalur lama mengembalikan nol baris,
// dengan period_id keempat anggota harus tetap tampil.
func TestOvertimePeriodMemberScope(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Non-anggota dengan baris kehadiran: tidak boleh tampil/dihitung, baik di
	// daftar maupun di job.
	gdb.Exec(`INSERT INTO att_prepares
		(uuid, employee_id, date, periode_start, periode_end, check_in, check_out, status, review_status,
		 lm, lm_count, overtime, overtime_count, late_minutes, is_locked, created_at, updated_at)
		VALUES (UUID(), ?, ?, '2099-04-01', '2099-04-30', '2099-04-10 01:00:00', '2099-04-10 02:00:00',
		 'hadir', 'lengkap', 5, 4, 3, 2, 7, 0, NOW(), NOW())`, f.outsider, f.date)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_prepares WHERE employee_id = ?`, f.outsider) })
	// Job dari percobaan sebelumnya (scope sama) akan memicu 409 anti-duplikat.
	t.Cleanup(func() { gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, f.workBaseID) })

	base := fmt.Sprintf("work_base_id=%d&start_date=2099-04-01&end_date=2099-04-30", f.workBaseID)
	members := map[int64]bool{f.selected: true, f.other: true, f.groupMember: true, f.locked: true}

	scoped := overtimeSummaryFor(t, h, base+fmt.Sprintf("&period_id=%d", f.periodID))
	if scoped.Total != len(members) {
		t.Fatalf("summary ber-period_id total = %d; want %d (%v)", scoped.Total, len(members), scoped.IDs)
	}
	for _, id := range scoped.IDs {
		if !members[id] {
			t.Errorf("summary memuat non-anggota %d", id)
		}
	}
	if len(scoped.IDs) != len(members) {
		t.Errorf("summary ids = %v; want tepat 4 anggota", scoped.IDs)
	}

	// Tanpa period_id, perilaku lama tetap: penempatan ∩ keanggotaan menurut
	// rentang tanggal. Fixture tidak punya penempatan → kosong.
	legacy := overtimeSummaryFor(t, h, base)
	if legacy.Total != 0 {
		t.Errorf("summary tanpa period_id total = %d; want 0 (jalur lama)", legacy.Total)
	}

	// Group hanya irisan: group berisi satu anggota periode.
	grouped := overtimeSummaryFor(t, h, base+fmt.Sprintf("&period_id=%d&group_label=IT&group_codes[]=%s", f.periodID, f.groupCode))
	if grouped.Total != 1 || len(grouped.IDs) != 1 || grouped.IDs[0] != f.groupMember {
		t.Errorf("summary group x periode = %+v; want [%d]", grouped, f.groupMember)
	}

	// Navigasi memakai scope yang sama: tetangga di dalam anggota periode,
	// bukan seluruh karyawan buku.
	nav := overtimeNavigationFor(t, h, base+fmt.Sprintf("&period_id=%d&employee_id=%d", f.periodID, f.groupMember))
	if nav.Prev == nil && nav.Next == nil {
		t.Fatalf("navigasi ber-period_id tanpa tetangga: %+v", nav)
	}
	if nav.Prev != nil && !members[*nav.Prev] {
		t.Errorf("prev %d bukan anggota periode", *nav.Prev)
	}
	if nav.Next != nil && !members[*nav.Next] {
		t.Errorf("next %d bukan anggota periode", *nav.Next)
	}

	// Helper yang dipakai job Hitung Lembur mengembalikan himpunan yang sama.
	jobIDs, err := h.overtimeEmployeeIDs(f.periodID, f.workBaseID, "2099-04-01", "2099-04-30")
	if err != nil {
		t.Fatalf("overtimeEmployeeIDs: %v", err)
	}
	if len(jobIDs) != len(members) {
		t.Errorf("overtimeEmployeeIDs = %v; want 4 anggota", jobIDs)
	}
	for _, id := range jobIDs {
		if !members[id] {
			t.Errorf("overtimeEmployeeIDs memuat non-anggota %d", id)
		}
	}
	legacyIDs, err := h.overtimeEmployeeIDs(0, f.workBaseID, "2099-04-01", "2099-04-30")
	if err != nil {
		t.Fatalf("overtimeEmployeeIDs legacy: %v", err)
	}
	if len(legacyIDs) != 0 {
		t.Errorf("overtimeEmployeeIDs tanpa periode = %v; want kosong", legacyIDs)
	}

	// period_id tidak valid → 422 di semua endpoint.
	for _, path := range []string{"overtime-summary", "overtime-navigation",
		"overtime-summary/export", "overtime-roster/export"} {
		req := httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("/api/v1/attendance/prepare/%s?%s&period_id=abc", path, base), nil)
		rec := httptest.NewRecorder()
		handlerForPath(t, h, path)(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s period_id=abc -> %d; want 422 (%s)", path, rec.Code, rec.Body.String())
		}
	}

	// Export valid memakai scope yang sama (200, tidak perlu mem-parse xlsx).
	for _, path := range []string{"overtime-summary/export", "overtime-roster/export"} {
		req := httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("/api/v1/attendance/prepare/%s?%s&period_id=%d", path, base, f.periodID), nil)
		rec := httptest.NewRecorder()
		handlerForPath(t, h, path)(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s ber-period_id -> %d; want 200 (%s)", path, rec.Code, rec.Body.String())
		}
	}

	// Job Hitung Lembur: hanya baris anggota yang dihitung — selected & other
	// (2 baris, keduanya unlocked). Baris `locked` tetap anggota tetapi
	// dilewati karena is_locked=1; baris non-anggota tidak ikut sama sekali
	// (kalau ikut, totalnya 3).
	body := map[string]any{
		"work_base_id": f.workBaseID, "start_date": "2099-04-01",
		"end_date": "2099-04-30", "period_id": f.periodID,
	}
	code, res := postJSON(t, h.prepareHitungLembur, body)
	if code != http.StatusAccepted {
		t.Fatalf("hitung-lembur -> %d %v", code, res)
	}
	jobID := toString(res["job_id"])
	if jobID == "" {
		t.Fatalf("hitung-lembur tanpa job_id: %v", res)
	}
	var total, storedPeriod int64
	gdb.Raw(`SELECT total, COALESCE(period_id, 0) FROM attendance_jobs WHERE uuid = ?`, jobID).
		Row().Scan(&total, &storedPeriod)
	if total != 2 {
		t.Errorf("job total = %d; want 2 (anggota unlocked saja)", total)
	}
	if storedPeriod != f.periodID {
		t.Errorf("job period_id = %d; want %d", storedPeriod, f.periodID)
	}
	waitJobTerminal(t, gdb, jobID)

	// period_id tidak valid di body → 422 dan tidak ada job baru.
	badBody := map[string]any{
		"work_base_id": f.workBaseID, "start_date": "2099-04-01",
		"end_date": "2099-04-30", "period_id": "abc",
	}
	code, _ = postJSON(t, h.prepareHitungLembur, badBody)
	if code != http.StatusUnprocessableEntity {
		t.Errorf("hitung-lembur period_id=abc -> %d; want 422", code)
	}
}

// TestOvertimeTotalHadirUsesHariKerja memastikan kolom Total Hadir memakai
// SUM(hari_kerja) selama periode belum lewat end_date dan rumus
// base - Σ(hari_kerja=0,5) + Σ(hari_kerja=-1) setelah periode berakhir.
func TestOvertimeTotalHadirUsesHariKerja(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)
	base := fmt.Sprintf("work_base_id=%d&start_date=2099-04-01&end_date=2099-04-30&period_id=%d",
		f.workBaseID, f.periodID)

	// Periode 2099 belum lewat end_date → Total Hadir = sum hari_kerja.
	gdb.Exec(`UPDATE att_prepares SET hari_kerja = 0.75 WHERE employee_id = ? AND date = ?`,
		f.selected, f.date)
	if got := overtimeSummaryHadirFor(t, h, base)[f.selected]; got != 0.75 {
		t.Fatalf("active period total_hadir = %v, want 0.75", got)
	}

	// Periode selesai (end_date 2020-04-20), non-split: base fixed_working_day
	// - sum(0.5) + sum(-1); baris di luar periode diabaikan.
	gdb.Exec(`UPDATE pay_periods SET start_date = '2020-04-01', end_date = '2020-04-20', is_split = 0 WHERE id = ?`,
		f.periodID)
	gdb.Exec(`UPDATE att_prepares SET date = '2020-04-10', hari_kerja = 1 WHERE employee_id = ? AND date = ?`,
		f.selected, f.date)
	for _, row := range []struct {
		date string
		hk   float64
	}{
		{"2020-04-11", 0.5},
		{"2020-04-12", -1},
		{"2020-04-25", -1}, // setelah end_date → tidak dihitung
	} {
		gdb.Exec(`INSERT INTO att_prepares
			(uuid, employee_id, date, periode_start, periode_end, status, review_status, hari_kerja, created_at, updated_at)
			VALUES (UUID(), ?, ?, '2020-04-01', '2020-04-20', 'hadir', 'lengkap', ?, NOW(), NOW())`,
			f.selected, row.date, row.hk)
	}
	fixed := h.fixedWorkingDay()
	endedQuery := fmt.Sprintf("work_base_id=%d&start_date=2020-04-01&end_date=2020-04-25&period_id=%d",
		f.workBaseID, f.periodID)
	want := float64(fixed) - 0.5 - 1
	if got := overtimeSummaryHadirFor(t, h, endedQuery)[f.selected]; got != want {
		t.Fatalf("ended non-split total_hadir = %v, want %v", got, want)
	}

	// Split: range hanya segmen A (Apr 25–30) memakai hari kerja segmen A;
	// seluruh range memakai A+B (hari kerja tetap). Baris Mei hanya masuk full.
	gdb.Exec(`UPDATE pay_periods SET start_date = '2020-04-25', end_date = '2020-05-24', is_split = 1 WHERE id = ?`,
		f.periodID)
	gdb.Exec(`UPDATE att_prepares SET date = '2020-04-26', hari_kerja = 1 WHERE employee_id = ? AND date = '2020-04-10'`,
		f.selected)
	gdb.Exec(`UPDATE att_prepares SET date = '2020-04-27', hari_kerja = 0.5 WHERE employee_id = ? AND date = '2020-04-11'`,
		f.selected)
	gdb.Exec(`UPDATE att_prepares SET date = '2020-04-28', hari_kerja = -1 WHERE employee_id = ? AND date = '2020-04-12'`,
		f.selected)
	gdb.Exec(`UPDATE att_prepares SET date = '2020-05-02', hari_kerja = -1 WHERE employee_id = ? AND date = '2020-04-25'`,
		f.selected)
	splitA := overtimeSummaryHadirFor(t, h, fmt.Sprintf(
		"work_base_id=%d&start_date=2020-04-25&end_date=2020-04-30&period_id=%d",
		f.workBaseID, f.periodID))[f.selected]
	hkA := float64(payrollread.SplitDays(gdb)["A"])
	if hkA == 0 {
		hkA = 5
	}
	wantSplitA := hkA - 0.5 - 1
	if splitA != wantSplitA {
		t.Fatalf("split segmen A total_hadir = %v, want %v", splitA, wantSplitA)
	}
	fullSplit := overtimeSummaryHadirFor(t, h, fmt.Sprintf(
		"work_base_id=%d&start_date=2020-04-25&end_date=2020-05-24&period_id=%d",
		f.workBaseID, f.periodID))[f.selected]
	wantFull := float64(fixed) - 0.5 - 1 - 1
	if fullSplit != wantFull {
		t.Fatalf("split full total_hadir = %v, want %v", fullSplit, wantFull)
	}
}

func overtimeSummaryHadirFor(t *testing.T, h *handler, query string) map[int64]float64 {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/prepare/overtime-summary?"+query, nil)
	rec := httptest.NewRecorder()
	h.prepareOvertimeSummary(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("summary %s -> %d %s", query, rec.Code, rec.Body.String())
	}
	var body struct {
		Data []struct {
			ID         int64   `json:"id"`
			TotalHadir float64 `json:"total_hadir"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	out := map[int64]float64{}
	for _, row := range body.Data {
		out[row.ID] = row.TotalHadir
	}
	return out
}

// TestOvertimeGroupFilterUsesPeriodSnapshot memastikan tab group di halaman
// Hitung Lembur dan UM membaca snapshot employee_period_members.groups, bukan
// keanggotaan live employee_group_members.
func TestOvertimeGroupFilterUsesPeriodSnapshot(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, f.groupCode).Scan(&masterID)
	// groupMember hanya cocok lewat snapshot: hapus keanggotaan live-nya.
	gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ? AND employee_id = ?`,
		masterID, f.groupMember)
	// selected punya keanggotaan live tetapi snapshot-nya kosong: tidak boleh cocok.
	gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, f.selected, masterID, f.workBaseID)
	gdb.Exec("UPDATE employee_period_members SET `groups` = NULL WHERE employee_id = ? AND pay_period_id = ?",
		f.selected, f.periodID)

	base := fmt.Sprintf("work_base_id=%d&start_date=2099-04-01&end_date=2099-04-30&period_id=%d",
		f.workBaseID, f.periodID)
	matched := overtimeSummaryFor(t, h, base+fmt.Sprintf("&group_label=IT&group_codes[]=%s", f.groupCode))
	if matched.Total != 1 || len(matched.IDs) != 1 || matched.IDs[0] != f.groupMember {
		t.Errorf("summary snapshot group = %+v; want [%d]", matched, f.groupMember)
	}
	wrongLabel := overtimeSummaryFor(t, h, base+fmt.Sprintf("&group_label=LAIN&group_codes[]=%s", f.groupCode))
	if wrongLabel.Total != 0 {
		t.Errorf("summary label beda total = %d; want 0", wrongLabel.Total)
	}

	// Kedua export memakai snapshot yang sama.
	// Summary kini berbentuk laporan: judul 1-2, kosong 3, section 4,
	// header 5, data 6, TOTAL 7. Roster: judul 1-2, kosong 3, header 4, data 5.
	for _, tc := range []struct {
		path     string
		wantRows int
	}{
		{"overtime-summary/export", 7},
		{"overtime-roster/export", 5},
	} {
		req := httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("/api/v1/attendance/prepare/%s?%s&group_label=IT&group_codes[]=%s", tc.path, base, f.groupCode), nil)
		rec := httptest.NewRecorder()
		handlerForPath(t, h, tc.path)(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s -> %d %s", tc.path, rec.Code, rec.Body.String())
			continue
		}
		fx, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Errorf("%s buka xlsx: %v", tc.path, err)
			continue
		}
		rows, err := fx.GetRows(fx.GetSheetName(0))
		fx.Close()
		if err != nil {
			t.Errorf("%s baca xlsx: %v", tc.path, err)
			continue
		}
		if len(rows) != tc.wantRows {
			t.Errorf("%s rows = %d; want %d (header + 1 karyawan)", tc.path, len(rows), tc.wantRows)
		}
		if tc.path == "overtime-summary/export" && len(rows) == 7 {
			header := rows[4]
			want := []string{"NIP", "NAMA", "TOTAL LEMBUR", "UM", "OV"}
			for i, label := range want {
				if i >= len(header) || header[i] != label {
					t.Errorf("header kolom %d = %v; want %q (header=%v)", i, header, label, header)
				}
			}
		}
	}
}

type overtimeSummaryResult struct {
	IDs   []int64
	Total int
}

func overtimeSummaryFor(t *testing.T, h *handler, query string) overtimeSummaryResult {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/prepare/overtime-summary?"+query, nil)
	rec := httptest.NewRecorder()
	h.prepareOvertimeSummary(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("summary %s -> %d %s", query, rec.Code, rec.Body.String())
	}
	var body struct {
		Data []struct {
			ID int64 `json:"id"`
		} `json:"data"`
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	out := overtimeSummaryResult{Total: body.Meta.Total}
	for _, row := range body.Data {
		out.IDs = append(out.IDs, row.ID)
	}
	return out
}

type overtimeNavResult struct {
	Prev *int64
	Next *int64
}

func overtimeNavigationFor(t *testing.T, h *handler, query string) overtimeNavResult {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/prepare/overtime-navigation?"+query, nil)
	rec := httptest.NewRecorder()
	h.prepareOvertimeNavigation(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("navigation %s -> %d %s", query, rec.Code, rec.Body.String())
	}
	var body struct {
		PrevID *int64 `json:"prev_id"`
		NextID *int64 `json:"next_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode navigation: %v", err)
	}
	return overtimeNavResult{Prev: body.PrevID, Next: body.NextID}
}

func handlerForPath(t *testing.T, h *handler, path string) http.HandlerFunc {
	t.Helper()
	switch path {
	case "overtime-summary":
		return h.prepareOvertimeSummary
	case "overtime-navigation":
		return h.prepareOvertimeNavigation
	case "overtime-summary/export":
		return h.prepareOvertimeSummaryExport
	case "overtime-roster/export":
		return h.prepareRosterExport
	}
	t.Fatalf("unknown path %q", path)
	return nil
}

func postJSON(t *testing.T, fn http.HandlerFunc, body map[string]any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/prepare/hitung-lembur", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	fn(rec, req)
	var parsed map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
	return rec.Code, parsed
}

// waitJobTerminal menunggu job goroutine selesai supaya cleanup test tidak
// berlomba dengan penulisan job.
func waitJobTerminal(t *testing.T, gdb *gorm.DB, jobID string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		var status string
		gdb.Raw(`SELECT status FROM attendance_jobs WHERE uuid = ?`, jobID).Scan(&status)
		switch status {
		case "done", "failed", "interrupted":
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("job %s tidak selesai dalam 20s", jobID)
}
