package employeedata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// Aturan simpan berbasis start_date:
//   - pindah grup di periode P membuat record baru start_date = P.start_date;
//   - pindah lagi di period.start_date yang sama meng-update record itu, bukan
//     membuat record baru;
//   - melepas ke "Belum Ada Grup" menghapus semua record karyawan di label itu.
func TestGroupingBulkUpdateCreatesEventRecord(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	now := time.Now().Format("2006-01-02 15:04:05")
	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	year := 2100 + int(suffix%90)
	month := int(suffix%12) + 1
	periodCode := fmt.Sprintf("%04d-%02d", year, month)
	periodStart := fmt.Sprintf("%04d-%02d-01", year, month)
	periodEnd := fmt.Sprintf("%04d-%02d-28", year, month)
	wbCode := "ZM" + tag
	label := "ZZLABEL" + tag
	tabID := "zztab" + tag

	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Move WB', 'branch', 1, ?, ?)`, uuid4(), wbCode, now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)

	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ Move %s", periodCode), year, month, periodStart, periodEnd, now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)

	if err := gdb.Exec(`INSERT INTO employee_group_settings
		(uuid, scope_type, tab_id, tab_name, group_label, icon, sort_order, is_active, version, created_at, updated_at)
		VALUES (?, 'instance', ?, 'ZZ Tab', ?, 'bx-folder', 0, 1, 1, ?, ?)`,
		uuid4(), tabID, label, now, now).Error; err != nil {
		t.Fatalf("insert tab setting: %v", err)
	}
	var settingID int64
	gdb.Raw(`SELECT id FROM employee_group_settings WHERE tab_id = ?`, tabID).Scan(&settingID)

	masterID := func(code string) int64 {
		if err := gdb.Exec(`INSERT INTO employee_group_masters
			(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 1, ?, ?)`,
			uuid4(), wbID, label, code, code, now, now).Error; err != nil {
			t.Fatalf("insert master %s: %v", code, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, code).Scan(&id)
		return id
	}
	from := masterID("ZMG1" + tag)
	to := masterID("ZMG2" + tag)

	empCode := "ZME" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, 'ZZ Move Employee', 1, ?, ?)`,
		uuid4(), empCode, fmt.Sprintf("97%d", suffix%10000000), now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, work_base_id, start_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		uuid4(), empID, wbID, periodStart, now, now).Error; err != nil {
		t.Fatalf("insert work history: %v", err)
	}

	oldStart := fmt.Sprintf("%04d-%02d-25", year-1, month)
	if err := gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, NULL, ?, ?)`,
		uuid4(), empID, from, wbID, oldStart, now, now).Error; err != nil {
		t.Fatalf("insert membership: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_group_settings WHERE id = ?`, settingID)
		gdb.Exec(`DELETE FROM employee_group_masters WHERE id IN ?`, []int64{from, to})
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})

	call := func(groupID any) httpxResult {
		payload := map[string]any{
			"tab":          tabID,
			"work_base_id": wbID,
			"period":       periodCode,
			"changes": []map[string]any{
				{"employee_id": empID, "group_id": groupID},
			},
		}
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/employees/grouping/bulk-update", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.groupingBulkUpdate(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
		}
		var out struct {
			Data struct {
				Results []map[string]any `json:"results"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(out.Data.Results) != 1 {
			t.Fatalf("results = %+v", out.Data.Results)
		}
		return httpxResult{status: fmt.Sprint(out.Data.Results[0]["status"])}
	}

	type memberRow struct {
		MasterID  int64   `gorm:"column:employee_group_master_id"`
		StartDate *string `gorm:"column:start_date"`
		EndDate   *string `gorm:"column:end_date"`
	}
	rowsOf := func() []memberRow {
		var rows []memberRow
		gdb.Raw(`SELECT employee_group_master_id,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date
			FROM employee_group_members
			WHERE employee_id = ? AND deleted_at IS NULL ORDER BY id`, empID).Scan(&rows)
		return rows
	}

	// 1) Pindah di periode P -> record baru dengan start_date = P.start_date.
	if res := call(to); res.status != "updated" {
		t.Fatalf("first move status = %s, want updated", res.status)
	}
	rows := rowsOf()
	if len(rows) != 2 {
		t.Fatalf("rows after move = %d, want 2: %+v", len(rows), rows)
	}
	if rows[0].MasterID != from || rows[0].EndDate != nil {
		t.Fatalf("old record = %+v, want master %d with end_date NULL", rows[0], from)
	}
	if rows[1].MasterID != to || rows[1].EndDate != nil || rows[1].StartDate == nil || *rows[1].StartDate != periodStart {
		t.Fatalf("new record = %+v, want master %d open from %s", rows[1], to, periodStart)
	}

	// 2) Papan periode P membaca record terdekat (start_date <= P.start_date).
	req := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/api/v1/employees/grouping?work_base_id=%d&period=%s", wbID, periodCode), nil)
	rec := httptest.NewRecorder()
	h.groupingIndex(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d body %s", rec.Code, rec.Body.String())
	}
	var board struct {
		Data struct {
			Employees []struct {
				ID            int64          `json:"id"`
				DynamicGroups map[string]any `json:"dynamic_groups"`
			} `json:"employees"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &board); err != nil {
		t.Fatalf("decode board: %v", err)
	}
	found := false
	for _, e := range board.Data.Employees {
		if e.ID == empID {
			found = true
			if fmt.Sprint(e.DynamicGroups[tabID]) != fmt.Sprint(to) {
				t.Fatalf("dynamic_groups[%s] = %v, want master %d", tabID, e.DynamicGroups[tabID], to)
			}
		}
	}
	if !found {
		t.Fatalf("employee %d not found on board", empID)
	}

	// 3) Pindah lagi di start_date periode yang sama -> update record, tetap 2 baris.
	if res := call(from); res.status != "updated" {
		t.Fatalf("same-period move status = %s, want updated", res.status)
	}
	rows = rowsOf()
	if len(rows) != 2 {
		t.Fatalf("rows after same-period move = %d, want 2: %+v", len(rows), rows)
	}
	if rows[1].MasterID != from || rows[1].StartDate == nil || *rows[1].StartDate != periodStart {
		t.Fatalf("same-period record = %+v, want master %d start %s", rows[1], from, periodStart)
	}

	// 4) Lepas ke "Belum Ada Grup" -> semua record karyawan di label terhapus.
	if res := call(nil); res.status != "removed" {
		t.Fatalf("remove status = %s, want removed", res.status)
	}
	if rows = rowsOf(); len(rows) != 0 {
		t.Fatalf("rows after remove = %d, want 0: %+v", len(rows), rows)
	}
}

type httpxResult struct {
	status string
}
