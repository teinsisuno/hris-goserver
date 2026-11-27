package employees

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestImport2026Commit runs against the development database. Run with:
// HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestImport2026Commit -v
func TestImport2026Commit(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	deptName := "ZZ Import Dept " + suffix
	nikA := fmt.Sprintf("97%014d", time.Now().UnixNano()%100000000000000)
	nikB := fmt.Sprintf("96%014d", (time.Now().UnixNano()+1)%100000000000000)
	path := writeXLSX2026(t, []map[string]string{
		{"name": "ZZ 2026 Aktif", "nik": nikA, "join_date": "2026-01-05",
			"employment_status": "CONTRACT", "department": deptName, "position": "ZZ POS"},
		{"name": "ZZ 2026 Resign", "nik": nikB, "join_date": "2025-01-05",
			"employment_status": "Resign", "department": deptName, "position": "ZZ POS",
			"end_date": "2026-02-01", "resign_date": "2026-02-01"},
	})
	defer os.Remove(path)
	defer func() {
		var ids []int64
		gdb.Raw("SELECT id FROM employees WHERE nik IN ?", []string{nikA, nikB}).Scan(&ids)
		if len(ids) > 0 {
			gdb.Exec("DELETE FROM employee_families WHERE employee_id IN ?", ids)
			gdb.Exec("DELETE FROM employee_profiles WHERE employee_id IN ?", ids)
			gdb.Exec("DELETE FROM employee_work_histories WHERE employee_id IN ?", ids)
			gdb.Exec("DELETE FROM employees WHERE id IN ?", ids)
		}
		gdb.Exec("DELETE p FROM positions p JOIN departments d ON d.id = p.department_id WHERE d.name = ?", deptName)
		gdb.Exec("DELETE FROM departments WHERE name = ?", deptName)
	}()

	analysis, err := h.analyseImport2026(path)
	if err != nil {
		t.Fatalf("analyse: %v", err)
	}
	if analysis.Summary["total"] != 2 || analysis.Summary["ok"]+analysis.Summary["peringatan"] != 2 {
		t.Fatalf("summary = %+v", analysis.Summary)
	}
	res, err := h.commitImport2026(analysis, "test-2026.xlsx")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if res["saved"] != 2 {
		t.Fatalf("saved = %v", res["saved"])
	}

	type hist struct {
		Status   sql.NullString `gorm:"column:employment_status"`
		EndDate  sql.NullString `gorm:"column:end_date"`
		Actual   sql.NullString `gorm:"column:actual_end"`
		Tenure   sql.NullString `gorm:"column:tenure_start_date"`
		DeptName sql.NullString `gorm:"column:department_name"`
	}
	var rows []hist
	gdb.Raw(`SELECT wh.employment_status,
		DATE_FORMAT(wh.end_date,'%Y-%m-%d') AS end_date,
		DATE_FORMAT(wh.actual_end,'%Y-%m-%d') AS actual_end,
		DATE_FORMAT(wh.tenure_start_date,'%Y-%m-%d') AS tenure_start_date,
		d.name AS department_name
		FROM employee_work_histories wh
		JOIN employees e ON e.id = wh.employee_id
		LEFT JOIN departments d ON d.id = wh.department_id
		WHERE e.nik IN ? ORDER BY e.nik`, []string{nikA, nikB}).Scan(&rows)
	if len(rows) != 2 {
		t.Fatalf("riwayat = %d", len(rows))
	}
	closed := 0
	for _, row := range rows {
		if row.EndDate.Valid && row.EndDate.String != "" {
			closed++
		}
		if !row.Tenure.Valid || row.Tenure.String == "" {
			t.Errorf("tenure_start_date kosong untuk %v", row.Status)
		}
		if row.DeptName.String != deptName {
			t.Errorf("department = %q", row.DeptName.String)
		}
	}
	if closed != 1 {
		t.Errorf("riwayat tertutup = %d, want 1", closed)
	}

	var isActive []int
	gdb.Raw("SELECT is_active FROM employees WHERE nik IN ? ORDER BY nik", []string{nikA, nikB}).Scan(&isActive)
	if len(isActive) != 2 || isActive[0] != 0 || isActive[1] == 0 {
		t.Errorf("is_active = %v (nik urut: %s=%d, %s=%d)", isActive, nikA, 0, nikB, 0)
	}

	// Impor ulang berkas yang sama: semua dilewati, tidak ada duplikat.
	again, err := h.analyseImport2026(path)
	if err != nil {
		t.Fatalf("analyse ulang: %v", err)
	}
	if again.Summary["dilewati"] != 2 {
		t.Errorf("impor ulang: %+v", again.Summary)
	}
	var count int64
	gdb.Raw(`SELECT COUNT(*) FROM employee_work_histories wh
		JOIN employees e ON e.id = wh.employee_id WHERE e.nik IN ?`,
		[]string{nikA, nikB}).Scan(&count)
	if count != 2 {
		t.Errorf("riwayat bertambah: %d", count)
	}
}

func writeXLSX2026(t *testing.T, rows []map[string]string) string {
	t.Helper()
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	cols := defaultColumns2026()

	header := make([]any, 30)
	for _, field := range importFieldOrder2026 {
		def := importFields2026[field]
		n, err := excelize.ColumnNameToNumber(def.Column)
		if err != nil {
			t.Fatalf("kolom %s: %v", def.Column, err)
		}
		header[n-1] = def.Label
	}
	if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
		t.Fatalf("header: %v", err)
	}
	for i, row := range rows {
		line := make([]any, 30)
		for field, value := range row {
			line[cols.index(field)] = value
		}
		cell := fmt.Sprintf("A%d", i+2)
		if err := f.SetSheetRow(sheet, cell, &line); err != nil {
			t.Fatalf("baris %s: %v", cell, err)
		}
	}
	path := filepath.Join(t.TempDir(), "import-2026-test.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("xlsx: %v", err)
	}
	return path
}
