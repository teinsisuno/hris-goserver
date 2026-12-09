package payroll

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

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
