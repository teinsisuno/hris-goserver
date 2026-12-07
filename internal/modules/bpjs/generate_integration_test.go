package bpjs

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	"hris/internal/domain"
)

// TestGenerateIuranRollback runs the real handler against the development
// database inside a transaction and rolls everything back. It uses period 10,
// where every Karyawan Periode row already has an employee_bpjs row, so the
// test never relies on the users FK for a new created_by.
//
// HRIS_BPJS_IT=1 go test ./internal/modules/bpjs -run TestGenerateIuranRollback -v
func TestGenerateIuranRollback(t *testing.T) {
	if os.Getenv("HRIS_BPJS_IT") != "1" {
		t.Skip("set HRIS_BPJS_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	const periodID int64 = 10
	const workBaseID int64 = 1
	p, err := domain.GetPeriod(tx, periodID)
	if err != nil {
		t.Fatalf("period: %v", err)
	}
	config, err := NewReadService(tx).ConfigForDate(p.EndDate)
	if err != nil || config == nil {
		t.Fatalf("config: %v (%v)", config, err)
	}

	salary := func(_ *gorm.DB, _, _ int64) (map[string]float64, error) {
		return map[string]float64{
			"GAJI_POKOK":           5_000_000,
			"TUNJANGAN_MASA_KERJA": 500_000,
			"TUNJANGAN":            500_000,
		}, nil
	}
	h := &handler{deps: &core.Deps{DB: tx}, salary: salary, read: NewReadService(tx)}

	body, _ := json.Marshal(map[string]any{
		"pay_period_id": periodID,
		"work_base_id":  workBaseID,
	})
	req := httptest.NewRequest("POST", "/api/v1/bpjs/generate-iuran", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.generateIuran(rec, req)
	if rec.Code != 200 {
		t.Fatalf("generate status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Generated  int `json:"generated"`
		NonPeserta int `json:"non_peserta"`
		ZeroBase   int `json:"zero_base"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	var members int64
	if err := tx.Table("employee_period_members").
		Where("pay_period_id = ? AND work_base_id = ?", periodID, workBaseID).
		Count(&members).Error; err != nil {
		t.Fatalf("members: %v", err)
	}
	if int64(resp.Generated) != members {
		t.Fatalf("generated = %d, want %d", resp.Generated, members)
	}

	var row struct {
		EmployeeID        int64   `gorm:"column:employee_id"`
		HasTk             int     `gorm:"column:has_bpjs_tk"`
		HasKs             int     `gorm:"column:has_bpjs_ks"`
		HasPen            int     `gorm:"column:has_bpjs_pen"`
		BaseSalary        float64 `gorm:"column:bpjs_base_salary"`
		EmployerJHT       float64 `gorm:"column:employer_jht"`
		EmployerJKK       float64 `gorm:"column:employer_jkk"`
		EmployerJKM       float64 `gorm:"column:employer_jkm"`
		EmployerKesehatan float64 `gorm:"column:employer_kesehatan"`
		EmployerJP        float64 `gorm:"column:employer_jp"`
		EmployeeJHT       float64 `gorm:"column:employee_jht"`
		EmployeeKesehatan float64 `gorm:"column:employee_kesehatan"`
		EmployeeJP        float64 `gorm:"column:employee_jp"`
	}
	err = tx.Table("employee_bpjs").
		Select(`employee_id, has_bpjs_tk, has_bpjs_ks, has_bpjs_pen, bpjs_base_salary,
			employer_jht, employer_jkk, employer_jkm, employer_kesehatan, employer_jp,
			employee_jht, employee_kesehatan, employee_jp`).
		Where("pay_period_id = ? AND deleted_at IS NULL AND (has_bpjs_tk = 1 OR has_bpjs_ks = 1 OR has_bpjs_pen = 1)", periodID).
		Order("id").Take(&row).Error
	if err != nil {
		t.Fatalf("read generated row: %v", err)
	}

	flags := Flags{TK: row.HasTk != 0, KS: row.HasKs != 0, Pen: row.HasPen != 0}
	want := Calculate(config.Rates(), Base{GajiPokok: 5_000_000, TJMasaKerja: 500_000, Tunjangan: 500_000}, flags)
	if row.BaseSalary != want.BaseSalary {
		t.Fatalf("base = %v, want %v", row.BaseSalary, want.BaseSalary)
	}
	if row.EmployerJHT != want.EmployerJHT || row.EmployeeJHT != want.EmployeeJHT ||
		row.EmployerJKK != want.EmployerJKK || row.EmployerJKM != want.EmployerJKM ||
		row.EmployerKesehatan != want.EmployerKesehatan || row.EmployeeKesehatan != want.EmployeeKesehatan ||
		row.EmployerJP != want.EmployerJP || row.EmployeeJP != want.EmployeeJP {
		t.Fatalf("generated row = %#v, want %#v", row, want)
	}
}
