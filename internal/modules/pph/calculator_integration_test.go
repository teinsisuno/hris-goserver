package pph

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	payrollread "hris/internal/modules/payroll/readservice"
)

func pphTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("HRIS_PPH_IT") != "1" {
		t.Skip("set HRIS_PPH_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	return gdb
}

func TestMonthlyTaxForIntegration(t *testing.T) {
	gdb := pphTestDB(t)
	cfg, err := configForDate(gdb, "2026-12-31")
	if err != nil || cfg == nil {
		t.Fatalf("config: %v %#v", err, cfg)
	}
	tax, err := monthlyTaxFor(gdb, cfg, 10_000_000, 9_000_000, "TK/0", true)
	if err != nil {
		t.Fatalf("monthlyTaxFor: %v", err)
	}
	if tax.PphAmount <= 0 {
		t.Fatalf("PPh amount = %v, want > 0", tax.PphAmount)
	}
	if !tax.IsDtp || tax.PphDeducted != 0 {
		t.Fatalf("config DTP global harus deducted 0: %#v", tax)
	}
}

func TestAnnualCalcIntegration(t *testing.T) {
	gdb := pphTestDB(t)
	cfg, err := configForDate(gdb, "2026-12-31")
	if err != nil || cfg == nil {
		t.Fatalf("config: %v %#v", err, cfg)
	}
	records := make([]pphRecord, 0, 12)
	for month := 1; month <= 12; month++ {
		records = append(records, pphRecord{
			PeriodMonth: month, PeriodYear: 2026,
			GrossIncome: 10_000_000, BiayaJabatan: 500_000,
			Jht: 200_000, Jp: 100_000, PphAmount: 100_000,
		})
	}
	annual, err := annualCalc(gdb, cfg, records, "TK/0", true)
	if err != nil {
		t.Fatalf("annualCalc: %v", err)
	}
	if annual.PphSetahun <= 0 {
		t.Fatalf("PPh setahun = %v, want > 0", annual.PphSetahun)
	}
	if annual.PphJanNov != 1_100_000 {
		t.Fatalf("PPh Jan-Nov = %v, want 1.100.000", annual.PphJanNov)
	}
	if annual.PphDesember < 0 {
		t.Fatalf("PPh Desember = %v, want >= 0", annual.PphDesember)
	}
}

func TestConfigUsedIntegration(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	used, err := configUsed(tx, 1)
	if err != nil {
		t.Fatalf("configUsed: %v", err)
	}
	if used {
		t.Fatal("config 1 seharusnya belum dipakai employee_pph")
	}
}

func TestStorePphRecordIntegration(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	period, ok := payrollread.LoadPeriod(tx, 11)
	if !ok {
		t.Fatal("periode 11 tidak ditemukan")
	}
	wb, ok, err := loadActiveWorkBase(tx, 1)
	if err != nil || !ok {
		t.Fatalf("work base: %v %v", err, ok)
	}
	cfg, err := configForDate(tx, period.EndDate)
	if err != nil || cfg == nil {
		t.Fatalf("config: %v %#v", err, cfg)
	}
	employees := (&handler{deps: &core.Deps{DB: tx}}).pphCandidates(period.ID, wb.ID, "EMP260001")
	if len(employees) != 1 {
		t.Fatalf("kandidat = %d, want 1", len(employees))
	}
	if err := (&handler{deps: &core.Deps{DB: tx}}).storePphRecord(tx, period, wb, cfg, employees[0], nil); err != nil {
		t.Fatalf("storePphRecord: %v", err)
	}

	var row struct {
		PPhConfigID int64   `gorm:"column:pph_config_id"`
		WorkBaseID  int64   `gorm:"column:work_base_id"`
		Gross       float64 `gorm:"column:gross_income"`
		Method      string  `gorm:"column:calculation_method"`
		Deducted    float64 `gorm:"column:pph_deducted"`
		Amount      float64 `gorm:"column:pph_amount"`
	}
	if err := tx.Table("employee_pph").
		Select("pph_config_id, work_base_id, gross_income, calculation_method, pph_deducted, pph_amount").
		Where("employee_id = ? AND pay_period_id = ?", employees[0].ID, period.ID).
		Take(&row).Error; err != nil {
		t.Fatalf("baca employee_pph: %v", err)
	}
	if row.PPhConfigID != cfg.ID || row.WorkBaseID != wb.ID {
		t.Fatalf("snapshot config/work base = %d/%d, want %d/%d", row.PPhConfigID, row.WorkBaseID, cfg.ID, wb.ID)
	}
	if row.Gross <= 0 {
		t.Fatalf("gross = %v, want > 0", row.Gross)
	}
	if row.Amount < 0 {
		t.Fatalf("amount = %v, want >= 0", row.Amount)
	}
	if row.Method != cfg.CalculationMethod {
		t.Fatalf("method = %q, want %q", row.Method, cfg.CalculationMethod)
	}
	if cfg.IsDtp != 0 && row.Deducted != 0 {
		t.Fatalf("DTP deducted = %v, want 0", row.Deducted)
	}
}

func TestRosterGenerateRollbackIntegration(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	h := &handler{deps: &core.Deps{DB: tx}}
	body, _ := json.Marshal(map[string]any{
		"period_id": 11, "work_base_id": 1, "force": true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pph/roster/generate", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.rosterGenerate(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("generate = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Generated int      `json:"generated"`
		Errors    []string `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Generated == 0 {
		t.Fatalf("generated = 0, errors = %v", resp.Errors)
	}
	var count int64
	if err := tx.Table("employee_pph").Where("pay_period_id = ? AND work_base_id = ?", 11, 1).Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count == 0 {
		t.Fatal("tidak ada baris employee_pph di transaksi")
	}
}

func TestConfigForDateTemporalIntegration(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	if err := tx.Table("pph_configs").Where("id = ?", 1).
		Updates(map[string]any{"end_date": "2026-06-30"}).Error; err != nil {
		t.Fatalf("tutup config 1: %v", err)
	}
	if err := tx.Table("pph_configs").Create(map[string]any{
		"uuid": uuid(), "version": 2, "effective_date": "2026-07-01",
		"is_active": true, "calculation_method": "ter", "pph_method": "gross",
		"non_npwp_penalty": true, "non_npwp_multiplier": 1.20,
		"nik_as_npwp": true, "is_dtp": false,
		"created_at": time.Now(), "updated_at": time.Now(),
	}).Error; err != nil {
		t.Fatalf("config 2: %v", err)
	}

	before, err := configForDate(tx, "2026-05-31")
	if err != nil || before == nil {
		t.Fatalf("config Mei: %v %#v", err, before)
	}
	if before.ID != 1 {
		t.Fatalf("config Mei ID = %d, want 1", before.ID)
	}
	after, err := configForDate(tx, "2026-07-31")
	if err != nil || after == nil {
		t.Fatalf("config Juli: %v %#v", err, after)
	}
	if after.ID == 1 || after.Version != 2 {
		t.Fatalf("config Juli = %#v, want versi 2", after)
	}
}

func TestFillDecemberSummaryUsesPassedTransaction(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	period, ok := payrollread.LoadPeriod(tx, 12)
	if !ok {
		t.Fatal("periode 12 tidak ditemukan")
	}
	cfg, err := configForDate(tx, period.EndDate)
	if err != nil || cfg == nil {
		t.Fatalf("config: %v %#v", err, cfg)
	}

	for month := 1; month <= 12; month++ {
		if err := tx.Table("employee_pph").Create(map[string]any{
			"uuid": uuid(), "employee_id": 1, "pay_period_id": month,
			"work_base_id": 1, "pph_config_id": cfg.ID,
			"has_npwp": true, "ptkp_status": "TK/0",
			"gaji_pokok": 10_000_000.0, "gross_income": 10_000_000.0,
			"biaya_jabatan": 500_000.0, "bpjs_jht_karyawan": 200_000.0,
			"bpjs_jp_karyawan": 100_000.0, "total_pengurang": 800_000.0,
			"netto_income": 9_200_000.0, "annualized_income": 110_400_000.0,
			"pph_rate": 1.0, "pph_amount": 100_000.0, "pph_deducted": 0.0,
			"is_dtp": true, "is_december_calc": false,
		}).Error; err != nil {
			t.Fatalf("seed month %d: %v", month, err)
		}
	}

	// The handler's root handle deliberately differs from the transaction.
	h := &handler{deps: &core.Deps{DB: gdb}}
	if err := h.fillDecemberSummary(tx, 1, period, cfg, "TK/0", true, nil); err != nil {
		t.Fatalf("fillDecemberSummary: %v", err)
	}
	var row struct {
		IsDecember bool    `gorm:"column:is_december_calc"`
		PaidJanNov float64 `gorm:"column:pph_paid_until_nov"`
	}
	if err := tx.Table("employee_pph").
		Select("is_december_calc, pph_paid_until_nov").
		Where("employee_id = 1 AND pay_period_id = 12").Take(&row).Error; err != nil {
		t.Fatalf("baca Desember di tx: %v", err)
	}
	if !row.IsDecember || row.PaidJanNov != 1_100_000 {
		t.Fatalf("ringkasan Desember tidak ditulis ke transaksi: %#v", row)
	}
}

func TestDecemberCorrectionKeepsExplicitAmount(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	cfg, err := configForDate(tx, "2026-12-31")
	if err != nil || cfg == nil {
		t.Fatalf("config: %v %#v", err, cfg)
	}
	row := map[string]any{
		"uuid": uuid(), "employee_id": 1, "pay_period_id": 12,
		"work_base_id": 1, "pph_config_id": cfg.ID,
		"has_npwp": true, "ptkp_status": "TK/0",
		"gaji_pokok": 10_000_000.0, "gross_income": 10_000_000.0,
		"biaya_jabatan": 500_000.0, "bpjs_jht_karyawan": 200_000.0,
		"bpjs_jp_karyawan": 100_000.0, "total_pengurang": 800_000.0,
		"netto_income": 9_200_000.0, "annualized_income": 110_400_000.0,
		"pph_rate": 1.0, "pph_amount": 100_000.0, "pph_deducted": 0.0,
		"is_dtp": true, "is_december_calc": true,
	}
	if err := tx.Table("employee_pph").Create(row).Error; err != nil {
		t.Fatalf("seed Desember: %v", err)
	}
	var id int64
	if err := tx.Table("employee_pph").Select("id").
		Where("employee_id = 1 AND pay_period_id = 12").Scan(&id).Error; err != nil {
		t.Fatalf("id: %v", err)
	}

	h := &handler{deps: &core.Deps{DB: tx}}
	body, _ := json.Marshal(map[string]any{"pph_amount": 500_000})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/pph/roster/"+strconv.FormatInt(id, 10), bytes.NewReader(body))
	rec := httptest.NewRecorder()
	router := chi.NewRouter()
	router.Put("/api/v1/pph/roster/{id}", h.rosterUpdate)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update = %d, body = %s", rec.Code, rec.Body.String())
	}
	var stored float64
	if err := tx.Table("employee_pph").Select("pph_amount").Where("id = ?", id).Scan(&stored).Error; err != nil {
		t.Fatalf("baca amount: %v", err)
	}
	if stored != 500_000 {
		t.Fatalf("pph_amount tersimpan = %v, want 500000", stored)
	}
}

func TestProgressiveNonNpwpPenaltyAppliesBeforeMonthlyRate(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	cfgRow := map[string]any{
		"uuid": uuid(), "version": 99, "effective_date": "2026-01-01",
		"is_active": false, "calculation_method": "progressive", "pph_method": "gross",
		"non_npwp_penalty": true, "non_npwp_multiplier": 1.20,
		"nik_as_npwp": false, "is_dtp": false,
		"created_at": time.Now(), "updated_at": time.Now(),
	}
	if err := tx.Table("pph_configs").Create(cfgRow).Error; err != nil {
		t.Fatalf("config: %v", err)
	}
	var configID int64
	if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&configID).Error; err != nil {
		t.Fatalf("config id: %v", err)
	}
	if err := tx.Table("ptkp_rates").Create(map[string]any{
		"pph_config_id": configID, "status_code": "TK/0", "status_name": "TK/0",
		"value": 54_000_000.0, "sort_order": 1, "is_active": true,
	}).Error; err != nil {
		t.Fatalf("ptkp: %v", err)
	}
	if err := tx.Table("progressive_rates").Create(map[string]any{
		"pph_config_id": configID, "min_income": 0.0, "max_income": 60_000_000.0,
		"rate": 5.0, "sort_order": 1,
	}).Error; err != nil {
		t.Fatalf("progressive: %v", err)
	}
	cfg := &configData{
		ID: configID, CalculationMethod: "progressive", PphMethod: "gross",
		NonNpwpPenalty: 1, NonNpwpMultiplier: 1.20,
	}
	tax, err := monthlyTaxFor(tx, cfg, 10_000_000, 9_000_000, "TK/0", false)
	if err != nil {
		t.Fatalf("monthlyTaxFor: %v", err)
	}
	// annual = 5% x (108jt - 54jt) = 2.7jt; penalty 20% = 3.24jt; /12 = 270rb.
	if tax.PphAmount != 270_000 {
		t.Fatalf("PPh bulanan = %v, want 270000", tax.PphAmount)
	}
	if tax.PphRate != 2.7 {
		t.Fatalf("rate efektif = %v, want 2.7", tax.PphRate)
	}
}

func TestMissingTerRatesReturnsSentinel(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	cfgRow := map[string]any{
		"uuid": uuid(), "version": 98, "effective_date": "2026-01-01",
		"is_active": false, "calculation_method": "ter", "pph_method": "gross",
		"non_npwp_penalty": true, "non_npwp_multiplier": 1.20,
		"nik_as_npwp": true, "is_dtp": false,
		"created_at": time.Now(), "updated_at": time.Now(),
	}
	if err := tx.Table("pph_configs").Create(cfgRow).Error; err != nil {
		t.Fatalf("config: %v", err)
	}
	var configID int64
	if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&configID).Error; err != nil {
		t.Fatalf("config id: %v", err)
	}
	cfg := &configData{ID: configID, CalculationMethod: "ter", PphMethod: "gross", NikAsNpwp: 1}
	_, err := monthlyTaxFor(tx, cfg, 10_000_000, 9_000_000, "TK/0", true)
	if !errors.Is(err, ErrTerRatesMissing) {
		t.Fatalf("error = %v, want ErrTerRatesMissing", err)
	}
}

func TestConfigPublishInheritsGeneralIntegration(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	h := &handler{deps: &core.Deps{DB: tx}}
	body, _ := json.Marshal(map[string]any{"effective_date": "2026-08-01", "description": "versi uji"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pph/config/publish", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.configPublish(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("publish = %d, body = %s", rec.Code, rec.Body.String())
	}

	cfg, err := configForDate(tx, "2026-08-31")
	if err != nil || cfg == nil || cfg.Version != 2 {
		t.Fatalf("config baru: %v %#v", err, cfg)
	}
	var current struct {
		IsDTP      int     `gorm:"column:is_dtp"`
		Multiplier float64 `gorm:"column:non_npwp_multiplier"`
		NikAsNpwp  int     `gorm:"column:nik_as_npwp"`
	}
	if err := tx.Table("pph_configs").Select("is_dtp, non_npwp_multiplier, nik_as_npwp").
		Where("id = ?", cfg.ID).Take(&current).Error; err != nil {
		t.Fatalf("baca config baru: %v", err)
	}
	if current.IsDTP != 1 || current.Multiplier != 1.20 || current.NikAsNpwp != 1 {
		t.Fatalf("config baru tidak mewarisi setting umum: %#v", current)
	}
}

func TestDecemberTrueUpIntegration(t *testing.T) {
	gdb := pphTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	period, ok := payrollread.LoadPeriod(tx, 12)
	if !ok {
		t.Fatal("periode 12 tidak ditemukan")
	}
	wb, ok, err := loadActiveWorkBase(tx, 1)
	if err != nil || !ok {
		t.Fatalf("work base: %v %v", err, ok)
	}
	cfg, err := configForDate(tx, period.EndDate)
	if err != nil || cfg == nil {
		t.Fatalf("config: %v %#v", err, cfg)
	}
	h := &handler{deps: &core.Deps{DB: tx}}
	employees := h.pphCandidates(period.ID, wb.ID, "EMP260001")
	if len(employees) != 1 {
		t.Fatalf("kandidat = %d, want 1", len(employees))
	}
	emp := employees[0]

	for month := 1; month <= 11; month++ {
		periodID := int64(month)
		if err := tx.Table("employee_pph").Create(map[string]any{
			"uuid": uuid(), "employee_id": emp.ID, "pay_period_id": periodID,
			"work_base_id": wb.ID, "pph_config_id": cfg.ID,
			"npwp": emp.Npwp, "nik": emp.Nik, "has_npwp": true, "ptkp_status": "TK/0",
			"gaji_pokok": 10_000_000.0, "gross_income": 10_000_000.0,
			"biaya_jabatan": 500_000.0, "bpjs_jht_karyawan": 200_000.0,
			"bpjs_jp_karyawan": 100_000.0, "total_pengurang": 800_000.0,
			"netto_income": 9_200_000.0, "annualized_income": 110_400_000.0,
			"pph_rate": 1.0, "pph_amount": 100_000.0, "pph_deducted": 0.0,
			"is_dtp": true, "is_december_calc": false,
		}).Error; err != nil {
			t.Fatalf("seed month %d: %v", month, err)
		}
	}

	if err := h.storePphRecord(tx, period, wb, cfg, emp, nil); err != nil {
		t.Fatalf("storePphRecord Desember: %v", err)
	}
	var row struct {
		IsDecember bool    `gorm:"column:is_december_calc"`
		Annualized float64 `gorm:"column:annualized_income"`
		PKP        float64 `gorm:"column:pkp"`
		PaidJanNov float64 `gorm:"column:pph_paid_until_nov"`
		Amount     float64 `gorm:"column:pph_amount"`
		Deducted   float64 `gorm:"column:pph_deducted"`
	}
	if err := tx.Table("employee_pph").
		Select("is_december_calc, annualized_income, pkp, pph_paid_until_nov, pph_amount, pph_deducted").
		Where("employee_id = ? AND pay_period_id = ?", emp.ID, period.ID).Take(&row).Error; err != nil {
		t.Fatalf("baca Desember: %v", err)
	}
	if !row.IsDecember || row.Annualized <= 0 || row.PKP <= 0 {
		t.Fatalf("ringkasan Desember = %#v", row)
	}
	if row.PaidJanNov != 1_100_000 {
		t.Fatalf("paid until Nov = %v, want 1.100.000", row.PaidJanNov)
	}
	if row.Amount < 0 {
		t.Fatalf("PPh Desember = %v, want >= 0", row.Amount)
	}
	if cfg.IsDtp != 0 && row.Deducted != 0 {
		t.Fatalf("DTP deducted = %v, want 0", row.Deducted)
	}
}

func TestMonthlyTaxGrossUpIntegration(t *testing.T) {
	gdb := pphTestDB(t)
	cfg, err := configForDate(gdb, "2026-12-31")
	if err != nil || cfg == nil {
		t.Fatalf("config: %v %#v", err, cfg)
	}
	grossCfg := *cfg
	grossCfg.PphMethod = "gross"
	grossCfg.IsDtp = 0
	grossTax, err := monthlyTaxFor(gdb, &grossCfg, 10_000_000, 9_000_000, "TK/0", true)
	if err != nil {
		t.Fatalf("gross: %v", err)
	}
	upCfg := *cfg
	upCfg.PphMethod = "gross_up"
	upCfg.IsDtp = 0
	upTax, err := monthlyTaxFor(gdb, &upCfg, 10_000_000, 9_000_000, "TK/0", true)
	if err != nil {
		t.Fatalf("gross_up: %v", err)
	}
	if upTax.PphAmount <= grossTax.PphAmount {
		t.Fatalf("gross_up amount %v harus lebih besar dari gross %v", upTax.PphAmount, grossTax.PphAmount)
	}
	if upTax.PphDeducted != upTax.PphAmount {
		t.Fatalf("gross_up deducted %v != amount %v", upTax.PphDeducted, upTax.PphAmount)
	}
}
