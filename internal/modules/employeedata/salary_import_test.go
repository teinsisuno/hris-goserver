package employeedata

import (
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

// Regression: satu karyawan boleh punya banyak record gaji — satu per tanggal
// efektif (riwayat kenaikan). Impor dulu menolak baris kedua dan seterusnya untuk
// NIP yang sama dengan pesan "NIP ... muncul lebih dari sekali di berkas ini",
// sehingga riwayat di berkas besar (632 baris / 247 NIP) hilang 385 baris.
// Kunci duplikat yang benar adalah (NIP, tanggal efektif).
//
// Jalankan terhadap database pengembangan:
//
//	HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestSalaryImport -v
func TestSalaryImportKeepsHistoryRows(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	suffix := time.Now().UnixNano()
	nip := fmt.Sprintf("98%d", suffix%10000000000)
	code := fmt.Sprintf("ZZ-SAL-%d", suffix)

	if err := gdb.Exec(`INSERT INTO employees
		(uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, ?, ?)`,
		uuid4(), code, nip, "ZZ KARYAWAN IMPOR GAJI", nowTS(), nowTS()).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw("SELECT id FROM employees WHERE nip = ?", nip).Scan(&empID)
	defer func() {
		gdb.Exec("DELETE FROM employee_salaries WHERE employee_id = ?", empID)
		gdb.Exec("DELETE FROM employees WHERE id = ?", empID)
	}()

	// Urutan berkas sengaja terbaru-dulu (seperti ekspor nyata) supaya terbukti
	// hasilnya tidak bergantung pada urutan baris.
	path := writeSalaryImportXLSX(t, [][]any{
		{nip, 4000000, 0, 0, 0, dateAt(2026, 3, 25), nil, "SK-3", "Kenaikan"},
		{nip, 3500000, 0, 0, 0, dateAt(2026, 1, 25), nil, "SK-2", "Kenaikan"},
		{nip, 3500000, 0, 0, 0, dateAt(2026, 1, 25), nil, "SK-2", "Baris kembar"},
		{nip, 3000000, 0, 0, 0, dateAt(2025, 12, 25), dateAt(2026, 1, 24), "SK-1", "Gaji awal"},
	})

	analysis := h.analyseSalary(path)
	if analysis.HeaderError != "" {
		t.Fatalf("header: %s", analysis.HeaderError)
	}
	summary := analysis.summary()
	if got := summary["siap"]; got != 3 {
		t.Errorf("siap = %v, want 3 (tiga tanggal efektif berbeda)", got)
	}
	if got := summary["gagal"]; got != 1 {
		t.Errorf("gagal = %v, want 1 (hanya pasangan NIP+tanggal yang benar-benar kembar)", got)
	}
	if got := summary["dilewati"]; got != 0 {
		t.Errorf("dilewati = %v, want 0", got)
	}

	changeType := map[string]string{}
	letters := map[string]string{}
	for _, row := range analysis.Rows {
		if row.Status != "ok" {
			continue
		}
		changeType[row.EffectiveDate] = fmt.Sprint(row.Payload["change_type"])
		letters[row.EffectiveDate] = fmt.Sprint(row.Payload["letter_number"])
	}
	wantChange := map[string]string{
		"2025-12-25": "initial",
		"2026-01-25": "increase",
		"2026-03-25": "increase",
	}
	for date, want := range wantChange {
		if changeType[date] != want {
			t.Errorf("change_type %s = %q, want %q", date, changeType[date], want)
		}
	}
	if letters["2026-03-25"] != "SK-3" || letters["2025-12-25"] != "SK-1" {
		t.Errorf("letter_number tidak terbaca dari berkas: %+v", letters)
	}

	saved, failed := h.saveSalaryImportRows(analysis, nil)
	if saved != 3 || len(failed) != 0 {
		t.Fatalf("saved = %d, failed = %+v, want 3 / none", saved, failed)
	}

	type stored struct {
		Effective string  `gorm:"column:effective"`
		Gaji      float64 `gorm:"column:gaji_pokok"`
		Change    string  `gorm:"column:change_type"`
		Latest    bool    `gorm:"column:is_latest"`
		Letter    string  `gorm:"column:letter_number"`
	}
	var rows []stored
	gdb.Raw(`SELECT DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective, gaji_pokok,
			change_type, is_latest, letter_number
		FROM employee_salaries WHERE employee_id = ? AND deleted_at IS NULL
		ORDER BY id`, empID).Scan(&rows)
	if len(rows) != 3 {
		t.Fatalf("record tersimpan = %d, want 3", len(rows))
	}
	// Disimpan dari yang paling lama: pewarisan nilai kosong butuh urutan itu.
	wantOrder := []string{"2025-12-25", "2026-01-25", "2026-03-25"}
	for i, want := range wantOrder {
		if rows[i].Effective != want {
			t.Errorf("record ke-%d = %s, want %s (urutan simpan harus lama → baru)", i+1, rows[i].Effective, want)
		}
	}
	if rows[0].Latest || rows[1].Latest || !rows[2].Latest {
		t.Errorf("is_latest salah: %+v", rows)
	}
	if rows[2].Gaji != 4000000 || rows[1].Change != "increase" || rows[0].Change != "initial" {
		t.Errorf("nilai tersimpan salah: %+v", rows)
	}
	if rows[2].Letter != "SK-3" {
		t.Errorf("letter_number tersimpan = %q, want SK-3", rows[2].Letter)
	}

	// Impor ulang berkas yang sama: tidak ada yang dobel, semuanya dilewati.
	again := h.analyseSalary(path)
	againSummary := again.summary()
	if got := againSummary["siap"]; got != 0 {
		t.Errorf("impor ulang: siap = %v, want 0", got)
	}
	if got := againSummary["dilewati"]; got != 4 {
		t.Errorf("impor ulang: dilewati = %v, want 4", got)
	}
	if savedAgain, _ := h.saveSalaryImportRows(again, nil); savedAgain != 0 {
		t.Errorf("impor ulang menyimpan %d baris, want 0", savedAgain)
	}
	var count int64
	gdb.Table("employee_salaries").Where("employee_id = ? AND deleted_at IS NULL", empID).Count(&count)
	if count != 3 {
		t.Errorf("record setelah impor ulang = %d, want tetap 3", count)
	}
}

func writeSalaryImportXLSX(t *testing.T, rows [][]any) string {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()

	header := []any{"NIP", "Gaji Pokok", "Tunjangan Skill", "Insentive", "Premi", "Tanggal Efektif", "Tanggal Akhir", "Nomer Surat", "Alasan"}
	if err := f.SetSheetRow("Sheet1", "A1", &header); err != nil {
		t.Fatalf("header: %v", err)
	}
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		if err := f.SetSheetRow("Sheet1", cell, &row); err != nil {
			t.Fatalf("row %d: %v", i+2, err)
		}
	}

	path := filepath.Join(t.TempDir(), "gaji-karyawan.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	return path
}

// dateAt returns a time.Time so excelize stores the cell as a date serial, the
// same shape parseDateValue meets in a real spreadsheet.
func dateAt(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
