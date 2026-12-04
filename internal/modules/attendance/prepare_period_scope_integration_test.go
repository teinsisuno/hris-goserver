package attendance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPreparePeriodMemberScope(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Fixture tidak membuat riwayat penempatan; jalur lama (tanpa period_id)
	// menyaring lewat employee_work_histories, jadi tambahkan agar kedua jalur
	// punya data yang sama.
	for _, id := range []int64{f.selected, f.other, f.locked, f.outsider} {
		empID := id
		gdb.Exec(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, start_date, end_date, periode_aktif, created_at, updated_at)
			VALUES (UUID(), ?, ?, '2099-04-01', NULL, 0, NOW(), NOW())`, empID, f.workBaseID)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, empID) })
	}

	// Baris prepare milik non-anggota periode.
	gdb.Exec(`INSERT INTO att_prepares
		(uuid, employee_id, date, periode_start, periode_end, status, review_status,
		 lm, lm_count, overtime, overtime_count, late_minutes, is_locked, created_at, updated_at)
		VALUES (UUID(), ?, ?, '2099-04-01', '2099-04-30', 'hadir', 'lengkap',
		 0, 0, 0, 0, 0, 0, NOW(), NOW())`, f.outsider, f.date)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_prepares WHERE employee_id = ?`, f.outsider) })

	// Group berisi anggota (other) dan non-anggota (outsider).
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, f.groupCode).Scan(&masterID)
	for _, id := range []int64{f.other, f.outsider} {
		gdb.Exec(`INSERT INTO employee_group_members
			(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, id, masterID, f.workBaseID)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ? AND employee_id IN ?`,
			masterID, []int64{f.other, f.outsider})
	})

	base := fmt.Sprintf("start_date=2099-04-01&end_date=2099-04-30&work_base_id=%d", f.workBaseID)

	scoped := prepareStatsFor(t, h, base+fmt.Sprintf("&period_id=%d", f.periodID))
	if scoped["total"] != 3 || scoped["hadir"] != 3 {
		t.Errorf("stats ber-period_id = %v; want total=3 hadir=3", scoped)
	}

	legacy := prepareStatsFor(t, h, base)
	if legacy["total"] != 4 {
		t.Errorf("stats tanpa period_id = %v; want total=4", legacy)
	}

	grouped := prepareStatsFor(t, h,
		base+fmt.Sprintf("&period_id=%d&group_codes[]=%s", f.periodID, f.groupCode))
	if grouped["total"] != 1 {
		t.Errorf("stats group x period = %v; want total=1", grouped)
	}

	list := prepareListFor(t, h, base+fmt.Sprintf("&period_id=%d", f.periodID))
	if list.Total != 3 {
		t.Errorf("list total = %d; want 3", list.Total)
	}
	for _, row := range list.IDs {
		if row == f.outsider {
			t.Errorf("list memuat non-anggota %d", f.outsider)
		}
	}

	for _, raw := range []string{"999999999", "abc", "0"} {
		req := httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("/api/v1/attendance/prepare/stats?%s&period_id=%s", base, raw), nil)
		rec := httptest.NewRecorder()
		h.prepareStats(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("period_id=%s -> %d; want 422", raw, rec.Code)
		}
	}
}

func prepareStatsFor(t *testing.T, h *handler, query string) map[string]float64 {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/prepare/stats?"+query, nil)
	rec := httptest.NewRecorder()
	h.prepareStats(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("stats %s -> %d %s", query, rec.Code, rec.Body.String())
	}
	var body struct {
		Data map[string]float64 `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	return body.Data
}

type prepareListResult struct {
	Total int
	IDs   []int64
}

func prepareListFor(t *testing.T, h *handler, query string) prepareListResult {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/prepare/list?"+query, nil)
	rec := httptest.NewRecorder()
	h.prepareList(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %s -> %d %s", query, rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			Total int `json:"total"`
			Data  []struct {
				EmployeeID int64 `json:"employee_id"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	out := prepareListResult{Total: body.Data.Total}
	for _, row := range body.Data.Data {
		out.IDs = append(out.IDs, row.EmployeeID)
	}
	return out
}
