package payroll

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func payrollTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("HRIS_PAYROLL_IT") != "1" {
		t.Skip("set HRIS_PAYROLL_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	return gdb
}

func TestPayrollMembersPeriod11(t *testing.T) {
	gdb := payrollTestDB(t)
	ids := payrollMemberIDs(gdb, 11, 1)
	if len(ids) != 149 {
		t.Fatalf("payroll members = %d, want 149", len(ids))
	}
}

func TestSelectThrConfigBracket(t *testing.T) {
	gdb := payrollTestDB(t)
	cfg, err := selectThrConfig(gdb, 6)
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if cfg == nil || cfg.MinMonths > 6 {
		t.Fatalf("config tidak cocok: %#v", cfg)
	}
}

func TestThrGenerateRollback(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()
	h := &handler{deps: &core.Deps{DB: tx}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/thr/generate",
		strings.NewReader(`{"thr_year":2026,"reference_date":"2026-05-20","work_base_id":1}`))
	rec := httptest.NewRecorder()
	h.thrGenerate(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var n int64
	if err := tx.Table("employee_thr").Where("thr_year = ? AND deleted_at IS NULL", 2026).Count(&n).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if n == 0 {
		t.Fatal("tidak ada baris THR yang dihasilkan")
	}
}

func TestGajiSimpanRollback(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()
	h := &handler{deps: &core.Deps{DB: tx}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/gaji-karyawan/simpan",
		strings.NewReader(`{"period_id":12,"work_base_id":1}`))
	rec := httptest.NewRecorder()
	h.gajiSimpan(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var n, snap int64
	if err := tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL", 12).Count(&n).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if n == 0 {
		t.Fatal("tidak ada snapshot payroll yang dihasilkan")
	}
	if err := tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL AND config_snapshot IS NOT NULL", 12).Count(&snap).Error; err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap != n {
		t.Fatalf("snapshot = %d, rows = %d", snap, n)
	}
}

func TestGajiFinalisasiUsesPPhRollback(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()
	if err := tx.Exec("DELETE FROM pay_records WHERE pay_period_id = 11").Error; err != nil {
		t.Fatalf("delete records: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: tx}}
	simpan := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/gaji-karyawan/simpan",
		strings.NewReader(`{"period_id":11,"work_base_id":1}`))
	sr := httptest.NewRecorder()
	h.gajiSimpan(sr, simpan)
	if sr.Code != http.StatusOK {
		t.Fatalf("simpan status = %d body=%s", sr.Code, sr.Body.String())
	}
	ids := payrollMemberIDs(tx, 11, 1)
	if err := tx.Exec("DELETE FROM employee_pph WHERE pay_period_id = 11").Error; err != nil {
		t.Fatalf("delete pph: %v", err)
	}
	for _, id := range ids {
		if err := tx.Exec(`INSERT INTO employee_pph
			(uuid, employee_id, pay_period_id, pph_config_id, work_base_id, pph_amount, pph_deducted, is_dtp, created_at, updated_at)
			VALUES (?, ?, 11, 1, 1, 1000, 1000, 0, NOW(), NOW())`,
			fmt.Sprintf("m11-test-%d", id), id).Error; err != nil {
			t.Fatalf("insert pph %d: %v", id, err)
		}
	}
	final := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/gaji-karyawan/finalisasi",
		strings.NewReader(`{"period_id":11,"work_base_id":1}`))
	fr := httptest.NewRecorder()
	h.gajiFinalisasi(fr, final)
	if fr.Code != http.StatusOK {
		t.Fatalf("finalisasi status = %d body=%s", fr.Code, fr.Body.String())
	}
	var n, generated int64
	var pph float64
	tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL", 11).Count(&n)
	tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL AND status = 'generated'", 11).Count(&generated)
	tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL", 11).Select("COALESCE(SUM(pph),0)").Scan(&pph)
	if n == 0 || generated != n {
		t.Fatalf("rows=%d generated=%d", n, generated)
	}
	if pph != float64(n)*1000 {
		t.Fatalf("pph sum=%v, want %v", pph, float64(n)*1000)
	}
}

// Finalisasi tidak menolak saat data PPh periode belum di-generate: pph
// dianggap 0 untuk karyawan yang belum punya baris employee_pph.
func TestGajiFinalisasiTanpaPPhDefaultNolRollback(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()
	if err := tx.Exec("DELETE FROM pay_records WHERE pay_period_id = 11").Error; err != nil {
		t.Fatalf("delete records: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: tx}}
	simpan := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/gaji-karyawan/simpan",
		strings.NewReader(`{"period_id":11,"work_base_id":1}`))
	sr := httptest.NewRecorder()
	h.gajiSimpan(sr, simpan)
	if sr.Code != http.StatusOK {
		t.Fatalf("simpan status = %d body=%s", sr.Code, sr.Body.String())
	}
	if err := tx.Exec("DELETE FROM employee_pph WHERE pay_period_id = 11").Error; err != nil {
		t.Fatalf("delete pph: %v", err)
	}
	final := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/gaji-karyawan/finalisasi",
		strings.NewReader(`{"period_id":11,"work_base_id":1}`))
	fr := httptest.NewRecorder()
	h.gajiFinalisasi(fr, final)
	if fr.Code != http.StatusOK {
		t.Fatalf("finalisasi tanpa PPh = %d body=%s", fr.Code, fr.Body.String())
	}
	var pph float64
	tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL", 11).
		Select("COALESCE(SUM(pph),0)").Scan(&pph)
	if pph != 0 {
		t.Fatalf("pph sum = %v, want 0 saat data PPh belum ada", pph)
	}
}

// Finalisasi ulang dari status generated harus tetap boleh selama payroll
// belum locked: koreksi attendance/BPJS/PPh setelah finalisasi tetapi sebelum
// lock harus bisa masuk ke snapshot final.
func TestGajiFinalisasiUlangDariGeneratedRollback(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()
	if err := tx.Exec("DELETE FROM pay_records WHERE pay_period_id = 11").Error; err != nil {
		t.Fatalf("delete records: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: tx}}
	simpan := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/gaji-karyawan/simpan",
		strings.NewReader(`{"period_id":11,"work_base_id":1}`))
	sr := httptest.NewRecorder()
	h.gajiSimpan(sr, simpan)
	if sr.Code != http.StatusOK {
		t.Fatalf("simpan status = %d body=%s", sr.Code, sr.Body.String())
	}
	if err := tx.Exec("DELETE FROM employee_pph WHERE pay_period_id = 11").Error; err != nil {
		t.Fatalf("delete pph: %v", err)
	}
	for _, id := range payrollMemberIDs(tx, 11, 1) {
		if err := tx.Exec(`INSERT INTO employee_pph
			(uuid, employee_id, pay_period_id, pph_config_id, work_base_id, pph_amount, pph_deducted, is_dtp, created_at, updated_at)
			VALUES (?, ?, 11, 1, 1, 1000, 1000, 0, NOW(), NOW())`,
			fmt.Sprintf("m11-refinal-%d", id), id).Error; err != nil {
			t.Fatalf("insert pph %d: %v", id, err)
		}
	}
	finalize := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/gaji-karyawan/finalisasi",
			strings.NewReader(`{"period_id":11,"work_base_id":1}`))
		rec := httptest.NewRecorder()
		h.gajiFinalisasi(rec, req)
		return rec
	}
	if rec := finalize(); rec.Code != http.StatusOK {
		t.Fatalf("finalisasi pertama = %d body=%s", rec.Code, rec.Body.String())
	}
	var sumGajiPokok, sumSetelahUlang float64
	tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL", 11).
		Select("COALESCE(SUM(gaji_pokok),0)").Scan(&sumGajiPokok)
	if sumGajiPokok <= 0 {
		t.Fatalf("gaji pokok nol setelah finalisasi pertama — salary record tidak terbaca")
	}
	if rec := finalize(); rec.Code != http.StatusOK {
		t.Fatalf("finalisasi ulang = %d body=%s", rec.Code, rec.Body.String())
	}
	tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL", 11).
		Select("COALESCE(SUM(gaji_pokok),0)").Scan(&sumSetelahUlang)
	if sumSetelahUlang != sumGajiPokok {
		t.Fatalf("gaji pokok berubah saat finalisasi ulang: %v -> %v", sumGajiPokok, sumSetelahUlang)
	}
	var locked, generated int64
	tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL AND status = 'locked'", 11).Count(&locked)
	tx.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL AND status = 'generated'", 11).Count(&generated)
	if locked != 0 || generated == 0 {
		t.Fatalf("status akhir locked=%d generated=%d", locked, generated)
	}
}

// Payroll yang sudah locked tidak boleh difinalisasi (ulang) sampai di-unlock.
func TestGajiFinalisasiDitolakSaatLockedRollback(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()
	if err := tx.Exec("DELETE FROM pay_records WHERE pay_period_id = 11").Error; err != nil {
		t.Fatalf("delete records: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: tx}}
	simpan := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/gaji-karyawan/simpan",
		strings.NewReader(`{"period_id":11,"work_base_id":1}`))
	sr := httptest.NewRecorder()
	h.gajiSimpan(sr, simpan)
	if sr.Code != http.StatusOK {
		t.Fatalf("simpan status = %d body=%s", sr.Code, sr.Body.String())
	}
	if err := tx.Exec(`UPDATE pay_records SET status = 'locked', locked_at = NOW()
		WHERE pay_period_id = 11 AND deleted_at IS NULL`).Error; err != nil {
		t.Fatalf("lock records: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/gaji-karyawan/finalisasi",
		strings.NewReader(`{"period_id":11,"work_base_id":1}`))
	rec := httptest.NewRecorder()
	h.gajiFinalisasi(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("finalisasi saat locked = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "dikunci") {
		t.Fatalf("pesan tidak menyebut kunci: %s", rec.Body.String())
	}
}

func TestThrGenerateDoesNotResetPaidRow(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()
	if err := tx.Exec(`INSERT INTO employee_thr
		(uuid, employee_id, thr_year, status, total_thr, created_at, updated_at)
		VALUES ('m11-paid-test', 71, 2026, 'paid', 123456, NOW(), NOW())`).Error; err != nil {
		t.Fatalf("insert paid: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: tx}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/thr/generate",
		strings.NewReader(`{"thr_year":2026,"reference_date":"2026-05-20","work_base_id":1}`))
	rec := httptest.NewRecorder()
	h.thrGenerate(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var status string
	var total float64
	if err := tx.Table("employee_thr").Select("status, total_thr").
		Where("employee_id = ? AND thr_year = ?", 71, 2026).Row().Scan(&status, &total); err != nil {
		t.Fatalf("read: %v", err)
	}
	if status != "paid" || total != 123456 {
		t.Fatalf("paid row berubah: status=%s total=%v", status, total)
	}
}

func TestPayrollRevisiSegmentA(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	uidN := 0
	uid := func() string {
		uidN++
		return fmt.Sprintf("m11r%07d-%015d-%02d", suffix%10000000, suffix%1000000000000000, uidN)
	}
	year := 2000 + int(suffix%4000)
	startDate := fmt.Sprintf("%04d-11-01", year)
	endDate := fmt.Sprintf("%04d-12-31", year)
	label := "ZZREV" + tag
	groupCode := "ZZRG" + tag

	if err := tx.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Revisi WB', 'branch', 1, NOW(), NOW())`,
		uid(), "ZRW"+tag).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	tx.Raw(`SELECT id FROM work_bases WHERE code = ?`, "ZRW"+tag).Scan(&wbID)

	if err := tx.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (?, ?, ?, 12, 'active', ?, ?, 1, NOW(), NOW())`,
		uid(), fmt.Sprintf("Revisi %d", year), year, startDate, endDate).Error; err != nil {
		t.Fatalf("insert split period: %v", err)
	}
	var periodID int64
	tx.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = 12`, year).Scan(&periodID)
	// Periode bulan awal segmen A: target salary segmen A != periode split yang diedit.
	if err := tx.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, 11, 'active', ?, ?, NOW(), NOW())`,
		uid(), fmt.Sprintf("Revisi Nov %d", year), year, startDate, fmt.Sprintf("%04d-11-30", year)).Error; err != nil {
		t.Fatalf("insert start month period: %v", err)
	}

	// Config payroll: satu section berisi kode group kita.
	cfgJSON := fmt.Sprintf(`{"sections":[{"key":"A","label":"A","codes":[%q]},{"key":"B","label":"B","codes":[%q]}]}`, groupCode, groupCode)
	var cfgID int64
	tx.Table("payroll_configs").Select("id").Where("config_type = ?", "gaji_karyawan").Scan(&cfgID)
	if cfgID > 0 {
		tx.Exec(`UPDATE payroll_configs SET config = ? WHERE id = ?`, cfgJSON, cfgID)
	} else {
		tx.Exec(`INSERT INTO payroll_configs (uuid, scope_type, version, config_type, config, created_at, updated_at)
			VALUES (?, 'instance', 1, 'gaji_karyawan', ?, NOW(), NOW())`, uid(), cfgJSON)
	}
	// Label group payroll harus menunjuk label master group kita.
	res := tx.Exec(`UPDATE employee_group_settings SET group_label = ? WHERE deleted_at IS NULL AND is_active = 1`, label)
	if res.RowsAffected == 0 {
		tx.Exec(`INSERT INTO employee_group_settings
			(uuid, scope_type, version, tab_id, tab_name, group_label, icon, sort_order, is_active, created_at, updated_at)
			VALUES (?, 'instance', 1, ?, 'Payroll Revisi', ?, 'bx-folder', 0, 1, NOW(), NOW())`,
			uid(), "payroll_gaji", label)
	}
	if err := tx.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 1, NOW(), NOW())`,
		uid(), wbID, label, groupCode, groupCode).Error; err != nil {
		t.Fatalf("insert group master: %v", err)
	}
	var masterID int64
	tx.Raw(`SELECT id FROM employee_group_masters WHERE code = ? AND work_base_id = ?`, groupCode, wbID).Scan(&masterID)

	var compID int64
	tx.Raw(`SELECT id FROM salary_components WHERE code = 'TUNJANGAN_MASA_KERJA' AND deleted_at IS NULL LIMIT 1`).Scan(&compID)
	if compID == 0 {
		if err := tx.Exec(`INSERT INTO salary_components
			(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
			VALUES (?, 'TUNJANGAN_MASA_KERJA', 'Tunjangan Masa Kerja', 'allowance', 1, 1, 0, 'konektor', '{"kolom":"tunjangan_masa_kerja"}', 1, NOW(), NOW())`,
			uid()).Error; err != nil {
			t.Fatalf("insert component: %v", err)
		}
		tx.Raw(`SELECT id FROM salary_components WHERE code = 'TUNJANGAN_MASA_KERJA'`).Scan(&compID)
	}

	empIDs := []int64{}
	for i, revisi := range []float64{150000, 0} {
		empCode := fmt.Sprintf("ZRE%d%s", i, tag)
		if err := tx.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
			VALUES (?, ?, ?, 'ZZ Revisi Karyawan', 1, NOW(), NOW())`,
			uid(), empCode, fmt.Sprintf("99%d%d", suffix%1000000, i)).Error; err != nil {
			t.Fatalf("insert employee %d: %v", i, err)
		}
		var empID int64
		tx.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
		empIDs = append(empIDs, empID)
		if err := tx.Exec(`INSERT INTO employee_group_members
			(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, NOW(), NOW())`,
			uid(), empID, masterID, wbID).Error; err != nil {
			t.Fatalf("insert group member %d: %v", i, err)
		}
		if err := tx.Exec(`INSERT INTO employee_period_members
			(uuid, employee_id, pay_period_id, work_base_id, revisi, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, NOW(), NOW())`,
			uid(), empID, periodID, wbID, revisi).Error; err != nil {
			t.Fatalf("insert member %d: %v", i, err)
		}
		if err := tx.Exec(`INSERT INTO employee_salaries
			(uuid, employee_id, gaji_pokok, tunjangan_masa_kerja, effective_date, created_at, updated_at)
			VALUES (?, ?, 4000000, 500000, ?, NOW(), NOW())`,
			uid(), empID, startDate).Error; err != nil {
			t.Fatalf("insert salary %d: %v", i, err)
		}
		if err := tx.Exec(`INSERT INTO employee_salary_components
			(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, NOW(), NOW())`,
			uid(), empID, compID, periodID).Error; err != nil {
			t.Fatalf("insert entitlement %d: %v", i, err)
		}
	}
	empA, empB := empIDs[0], empIDs[1]

	p := PeriodByMonth(tx, year, 12)
	if p == nil {
		t.Fatalf("split period not found")
	}
	h := &handler{deps: &core.Deps{DB: tx}}
	rows, err := h.computeOnTheFly(p, nil, wbID)
	if err != nil {
		t.Fatalf("computeOnTheFly: %v", err)
	}
	gotA, gotB := false, false
	for _, row := range rows {
		if row.Segment == nil {
			continue
		}
		if *row.Segment == "A" && row.EmpID == empA {
			gotA = true
			if row.Revisi != 150000 {
				t.Errorf("segment A revisi = %v, want 150000 (manual)", row.Revisi)
			}
		}
		if *row.Segment == "A" && row.EmpID == empB {
			gotB = true
			if row.Revisi != 0 {
				t.Errorf("segment A revisi default = %v, want 0", row.Revisi)
			}
		}
	}
	if !gotA || !gotB {
		t.Fatalf("segment A rows tidak ditemukan (gotA=%v gotB=%v, rows=%d)", gotA, gotB, len(rows))
	}
}

func TestSplitPeriodSalaryPerSegment(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	uidN := 0
	uid := func() string {
		uidN++
		return fmt.Sprintf("m11s%07d-%015d-%02d", suffix%10000000, suffix%1000000000000000, uidN)
	}
	year := 5000 + int(suffix%4000)
	groupCode := "ZZSG" + tag
	label := "ZZSL" + tag

	if err := tx.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Split WB', 'branch', 1, NOW(), NOW())`,
		uid(), "ZSW"+tag).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	tx.Raw(`SELECT id FROM work_bases WHERE code = ?`, "ZSW"+tag).Scan(&wbID)

	decStart := fmt.Sprintf("%04d-11-25", year-1)
	decEnd := fmt.Sprintf("%04d-12-24", year-1)
	janStart := fmt.Sprintf("%04d-12-25", year-1)
	janEnd := fmt.Sprintf("%04d-01-24", year)
	if err := tx.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (?, ?, ?, 12, 'inactive', ?, ?, 0, NOW(), NOW())`,
		uid(), fmt.Sprintf("ZZ Des %d", year-1), year-1, decStart, decEnd).Error; err != nil {
		t.Fatalf("insert dec period: %v", err)
	}
	var decPeriodID int64
	tx.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = 12`, year-1).Scan(&decPeriodID)
	if err := tx.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (?, ?, ?, 1, 'active', ?, ?, 1, NOW(), NOW())`,
		uid(), fmt.Sprintf("ZZ Jan %d", year), year, janStart, janEnd).Error; err != nil {
		t.Fatalf("insert jan period: %v", err)
	}
	var janPeriodID int64
	tx.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = 1`, year).Scan(&janPeriodID)

	cfgJSON := fmt.Sprintf(`{"sections":[{"key":"A","label":"A","codes":[%q]},{"key":"B","label":"B","codes":[%q]}]}`, groupCode, groupCode)
	var cfgID int64
	tx.Table("payroll_configs").Select("id").Where("config_type = ?", "gaji_karyawan").Scan(&cfgID)
	if cfgID > 0 {
		tx.Exec(`UPDATE payroll_configs SET config = ? WHERE id = ?`, cfgJSON, cfgID)
	} else if err := tx.Exec(`INSERT INTO payroll_configs (uuid, scope_type, version, config_type, config, created_at, updated_at)
		VALUES (?, 'instance', 1, 'gaji_karyawan', ?, NOW(), NOW())`, uid(), cfgJSON).Error; err != nil {
		t.Fatalf("insert payroll config: %v", err)
	}
	res := tx.Exec(`UPDATE employee_group_settings SET group_label = ? WHERE deleted_at IS NULL AND is_active = 1`, label)
	if res.RowsAffected == 0 {
		tx.Exec(`INSERT INTO employee_group_settings
			(uuid, scope_type, version, tab_id, tab_name, group_label, icon, sort_order, is_active, created_at, updated_at)
			VALUES (?, 'instance', 1, ?, 'Payroll Split', ?, 'bx-folder', 0, 1, NOW(), NOW())`,
			uid(), "payroll_gaji", label)
	}
	if err := tx.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 1, NOW(), NOW())`,
		uid(), wbID, label, groupCode, groupCode).Error; err != nil {
		t.Fatalf("insert group master: %v", err)
	}
	var masterID int64
	tx.Raw(`SELECT id FROM employee_group_masters WHERE code = ? AND work_base_id = ?`, groupCode, wbID).Scan(&masterID)

	empCode := "ZZS" + tag
	if err := tx.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Split Karyawan', 1, NOW(), NOW())`, uid(), empCode).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	tx.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
	if err := tx.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, uid(), empID, masterID, wbID).Error; err != nil {
		t.Fatalf("insert group member: %v", err)
	}
	if err := tx.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, manual_insentif, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, NOW(), NOW())`, uid(), empID, janPeriodID, wbID).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}

	compIDByCode := map[string]int64{}
	for _, code := range []string{"GAJI_POKOK", "INSENTIF"} {
		var id int64
		tx.Raw(`SELECT id FROM salary_components WHERE code = ? AND deleted_at IS NULL LIMIT 1`, code).Scan(&id)
		if id == 0 {
			kolom := "gaji_pokok"
			if code == "INSENTIF" {
				kolom = "insentif"
			}
			if err := tx.Exec(`INSERT INTO salary_components
				(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
				VALUES (?, ?, ?, 'allowance', 1, 1, 0, 'konektor', ?, 1, NOW(), NOW())`,
				uid(), code, code, `{"kolom":"`+kolom+`"}`).Error; err != nil {
				t.Fatalf("insert component %s: %v", code, err)
			}
			tx.Raw(`SELECT id FROM salary_components WHERE code = ?`, code).Scan(&id)
		}
		compIDByCode[code] = id
	}
	for _, periodID := range []int64{decPeriodID, janPeriodID} {
		for _, compID := range compIDByCode {
			if err := tx.Exec(`INSERT INTO employee_salary_components
				(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
				VALUES (?, ?, ?, ?, NOW(), NOW())`, uid(), empID, compID, periodID).Error; err != nil {
				t.Fatalf("insert entitlement: %v", err)
			}
		}
	}
	if err := tx.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 2595368, 0, ?, NOW(), NOW())`,
		uid(), empID, fmt.Sprintf("%04d-01-01", year-1)).Error; err != nil {
		t.Fatalf("insert old salary: %v", err)
	}
	if err := tx.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 3254225, 381058, ?, NOW(), NOW())`,
		uid(), empID, fmt.Sprintf("%04d-01-01", year)).Error; err != nil {
		t.Fatalf("insert new salary: %v", err)
	}

	p := PeriodByMonth(tx, year, 1)
	if p == nil {
		t.Fatal("split period not found")
	}
	h := &handler{deps: &core.Deps{DB: tx}}
	rows, err := h.computeOnTheFly(p, nil, wbID)
	if err != nil {
		t.Fatalf("computeOnTheFly: %v", err)
	}
	gotA, gotB := false, false
	for _, row := range rows {
		if row.Segment == nil {
			continue
		}
		switch *row.Segment {
		case "A":
			gotA = true
			if row.GajiPokok != 2595368 {
				t.Errorf("segment A gaji pokok = %v, want 2595368 (record 2026)", row.GajiPokok)
			}
			if row.Insentif != 0 {
				t.Errorf("segment A insentif = %v, want 0", row.Insentif)
			}
			if row.Premi != 0 {
				t.Errorf("segment A premi = %v, want 0 (premi tanpa insentif)", row.Premi)
			}
		case "B":
			gotB = true
			if row.GajiPokok != 3254225 {
				t.Errorf("segment B gaji pokok = %v, want 3254225 (record 2027)", row.GajiPokok)
			}
			if row.Insentif != 381058 {
				t.Errorf("segment B insentif = %v, want 381058", row.Insentif)
			}
			if row.Premi != 0 {
				t.Errorf("segment B premi = %v, want 0 (insentif tidak masuk premi)", row.Premi)
			}
			if row.GajiKotor != 381058 {
				t.Errorf("segment B gaji kotor = %v, want 381058 (insentif tetap masuk total)", row.GajiKotor)
			}
		}
	}
	if !gotA || !gotB {
		t.Fatalf("baris segmen A/B tidak ditemukan (gotA=%v gotB=%v, rows=%d)", gotA, gotB, len(rows))
	}
}

func TestMemberRevisiQueryError(t *testing.T) {
	gdb := payrollTestDB(t)
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	_ = sqlDB.Close()
	if _, err := memberRevisiByPeriod(gdb, 1, []int64{1}); err == nil {
		t.Fatal("memberRevisiByPeriod harus mengembalikan error saat query gagal")
	}
}
