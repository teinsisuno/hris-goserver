package pph

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

func (h *handler) userID(r *http.Request) *int64 {
	if u := auth.UserFrom(r.Context()); u != nil {
		return &u.ID
	}
	return nil
}

// ─── JSON helpers ─────────────────────────────────────────────────────────

func decodeBody(r *http.Request) map[string]any {
	m := map[string]any{}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return map[string]any{}
	}
	if m == nil {
		m = map[string]any{}
	}
	return m
}

func asString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	}
	return "", false
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		if err == nil {
			return f, true
		}
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err == nil {
			return f, true
		}
	}
	return 0, false
}

func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return int(n), true
		}
		if f, err := x.Float64(); err == nil {
			return int(f), true
		}
	case float64:
		return int(x), true
	case int:
		return x, true
	case int64:
		return int(x), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		if err == nil {
			return n, true
		}
	}
	return 0, false
}

func asBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case json.Number:
		n, _ := x.Int64()
		return n != 0, true
	case float64:
		return x != 0, true
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true", "on", "yes":
			return true, true
		case "0", "false", "off", "no", "":
			return false, true
		}
	}
	return false, false
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	return m
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func invalid(w http.ResponseWriter, field, msg string) {
	httpx.Validation(w, map[string][]string{field: {msg}})
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func formatDate(t time.Time) string { return t.Format("2006-01-02") }

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func uuid() string {
	const hexDigits = "0123456789abcdef"
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	out := make([]byte, 36)
	pos := 0
	for i, v := range b {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out[pos] = '-'
			pos++
		}
		out[pos] = hexDigits[v>>4]
		out[pos+1] = hexDigits[v&0x0f]
		pos += 2
	}
	return string(out)
}

// ─── Config ───────────────────────────────────────────────────────────────

type configData struct {
	ID                int64          `gorm:"column:id"`
	Version           int            `gorm:"column:version"`
	EffectiveDate     string         `gorm:"column:effective_date"`
	EndDate           string         `gorm:"column:end_date"`
	IsActive          int            `gorm:"column:is_active"`
	CalculationMethod string         `gorm:"column:calculation_method"`
	PphMethod         string         `gorm:"column:pph_method"`
	NonNpwpPenalty    int            `gorm:"column:non_npwp_penalty"`
	NonNpwpMultiplier float64        `gorm:"column:non_npwp_multiplier"`
	NikAsNpwp         int            `gorm:"column:nik_as_npwp"`
	IsDtp             int            `gorm:"column:is_dtp"`
	Description       sql.NullString `gorm:"column:description"`
}

func loadActiveConfig(db *gorm.DB) (*configData, error) {
	var row configData
	err := db.Table("pph_configs").
		Select(`id, version, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date, is_active,
			calculation_method, pph_method, non_npwp_penalty, non_npwp_multiplier,
			nik_as_npwp, is_dtp, description`).
		Where("is_active = 1 AND deleted_at IS NULL").
		Order("effective_date DESC, version DESC, id DESC").Limit(1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// configForDate returns the configuration effective on date. An empty date
// falls back to the active configuration (used by the settings screen).
func configForDate(db *gorm.DB, date string) (*configData, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		return loadActiveConfig(db)
	}
	var row configData
	err := db.Table("pph_configs").
		Select(`id, version, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date, is_active,
			calculation_method, pph_method, non_npwp_penalty, non_npwp_multiplier,
			nik_as_npwp, is_dtp, description`).
		Where("deleted_at IS NULL AND effective_date <= ? AND (end_date IS NULL OR end_date >= ?)", date, date).
		Order("effective_date DESC, version DESC, id DESC").Limit(1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func configByID(db *gorm.DB, id int64) (*configData, error) {
	var row configData
	err := db.Table("pph_configs").
		Select(`id, version, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date, is_active,
			calculation_method, pph_method, non_npwp_penalty, non_npwp_multiplier,
			nik_as_npwp, is_dtp, description`).
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func configPayload(c *configData) map[string]any {
	return map[string]any{
		"id":                  c.ID,
		"version":             c.Version,
		"effective_date":      nullIfEmpty(c.EffectiveDate),
		"end_date":            nullIfEmpty(c.EndDate),
		"is_active":           c.IsActive != 0,
		"calculation_method":  c.CalculationMethod,
		"pph_method":          c.PphMethod,
		"non_npwp_penalty":    c.NonNpwpPenalty != 0,
		"non_npwp_multiplier": c.NonNpwpMultiplier,
		"nik_as_npwp":         c.NikAsNpwp != 0,
		"is_dtp":              c.IsDtp != 0,
		"description":         nullableStr(c.Description),
	}
}

func nullableStr(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	return v.String
}

type ptkpRate struct {
	ID         int64   `gorm:"column:id"`
	StatusCode string  `gorm:"column:status_code"`
	StatusName string  `gorm:"column:status_name"`
	Value      float64 `gorm:"column:value"`
	SortOrder  int     `gorm:"column:sort_order"`
}

type terRate struct {
	ID        int64           `gorm:"column:id"`
	Category  string          `gorm:"column:category"`
	MinIncome float64         `gorm:"column:min_income"`
	MaxIncome sql.NullFloat64 `gorm:"column:max_income"`
	Rate      float64         `gorm:"column:rate"`
	SortOrder int             `gorm:"column:sort_order"`
}

type progressiveRate struct {
	ID          int64           `gorm:"column:id"`
	MinIncome   float64         `gorm:"column:min_income"`
	MaxIncome   sql.NullFloat64 `gorm:"column:max_income"`
	Rate        float64         `gorm:"column:rate"`
	Description sql.NullString  `gorm:"column:description"`
	SortOrder   int             `gorm:"column:sort_order"`
}

func loadPtkpRates(db *gorm.DB, configID int64) ([]ptkpRate, error) {
	rows := []ptkpRate{}
	err := db.Table("ptkp_rates").
		Select("id, status_code, status_name, value, sort_order").
		Where("pph_config_id = ?", configID).Order("sort_order").Scan(&rows).Error
	return rows, err
}

func loadTerRates(db *gorm.DB, configID int64) ([]terRate, error) {
	rows := []terRate{}
	err := db.Table("ter_rates").
		Select("id, category, min_income, max_income, rate, sort_order").
		Where("pph_config_id = ?", configID).Order("category, sort_order").Scan(&rows).Error
	return rows, err
}

func loadProgressiveRates(db *gorm.DB, configID int64) ([]progressiveRate, error) {
	rows := []progressiveRate{}
	err := db.Table("progressive_rates").
		Select("id, min_income, max_income, rate, description, sort_order").
		Where("pph_config_id = ?", configID).Order("sort_order").Scan(&rows).Error
	return rows, err
}

func ptkpPayload(rows []ptkpRate) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		out = append(out, map[string]any{
			"id": r.ID, "status_code": r.StatusCode, "status_name": r.StatusName,
			"value": r.Value, "sort_order": r.SortOrder,
		})
	}
	return out
}

func terPayload(rows []terRate) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		var max any
		if r.MaxIncome.Valid {
			max = r.MaxIncome.Float64
		}
		out = append(out, map[string]any{
			"id": r.ID, "category": r.Category, "min_income": r.MinIncome,
			"max_income": max, "rate": r.Rate, "sort_order": r.SortOrder,
		})
	}
	return out
}

func progressivePayload(rows []progressiveRate) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		var max any
		if r.MaxIncome.Valid {
			max = r.MaxIncome.Float64
		}
		out = append(out, map[string]any{
			"id": r.ID, "min_income": r.MinIncome, "max_income": max,
			"rate": r.Rate, "description": nullableStr(r.Description), "sort_order": r.SortOrder,
		})
	}
	return out
}

func versions(db *gorm.DB) ([]map[string]any, error) {
	var rows []configData
	err := db.Table("pph_configs").
		Select(`id, version, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date, is_active,
			calculation_method, pph_method, non_npwp_penalty, non_npwp_multiplier,
			nik_as_npwp, is_dtp, description`).
		Where("deleted_at IS NULL").
		Order("effective_date DESC, version DESC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		out = append(out, configPayload(&rows[i]))
	}
	return out, nil
}

// ─── Calculation (tariffs always from the active config tables) ───────────

const (
	biayaJabatanRate       = 0.05
	biayaJabatanMonthlyCap = 500000.0
	biayaJabatanAnnualCap  = 6000000.0
)

var (
	ErrTerRatesMissing         = errors.New("tabel TER belum tersedia")
	ErrProgressiveRatesMissing = errors.New("tabel progresif belum tersedia")
	ErrPtkpMissing             = errors.New("tarif PTKP tidak ditemukan")
	ErrGrossUpUnsupported      = errors.New("metode PPh gross_up belum didukung")
)

func terCategory(ptkp string) string {
	switch ptkp {
	case "TK/2", "TK/3", "K/1", "K/2":
		return "B"
	case "K/3":
		return "C"
	default:
		return "A"
	}
}

func terRateFor(db *gorm.DB, config *configData, ptkp string, gross float64) (float64, error) {
	category := terCategory(ptkp)
	rows, err := loadTerRates(db, config.ID)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, ErrTerRatesMissing
	}
	for _, r := range rows {
		if r.Category != category {
			continue
		}
		if r.MinIncome <= gross && (!r.MaxIncome.Valid || r.MaxIncome.Float64 >= gross) {
			return r.Rate, nil
		}
	}
	// Decimal gross can fall in the one-rupiah gap of the PP 58/2023 table;
	// use the nearest lower layer instead of 0%.
	best := -1.0
	bestMin := math.Inf(-1)
	for _, r := range rows {
		if r.Category != category {
			continue
		}
		if r.MinIncome <= gross && r.MinIncome > bestMin {
			bestMin = r.MinIncome
			best = r.Rate
		}
	}
	if math.IsInf(bestMin, -1) {
		return 0, fmt.Errorf("%w untuk kategori %s", ErrTerRatesMissing, category)
	}
	return best, nil
}

func ptkpValue(db *gorm.DB, config *configData, status string) (float64, error) {
	var v sql.NullFloat64
	err := db.Table("ptkp_rates").Select("value").
		Where("pph_config_id = ? AND status_code = ? AND is_active = 1", config.ID, status).
		Limit(1).Scan(&v).Error
	if err != nil {
		return 0, err
	}
	if !v.Valid {
		return 0, fmt.Errorf("%w: %s", ErrPtkpMissing, status)
	}
	return v.Float64, nil
}

func biayaJabatan(gross float64) float64 {
	return round2(math.Min(biayaJabatanMonthlyCap, gross*biayaJabatanRate))
}

func nonNpwpMultiplier(config *configData) float64 {
	if config.NonNpwpMultiplier > 0 {
		return config.NonNpwpMultiplier
	}
	return 1.2
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

type monthlyTax struct {
	TerCategory string
	PphRate     float64
	PphAmount   float64
	PphDeducted float64
	IsDtp       bool
}

// monthlyTaxFor menghitung PPh bulanan. gross dipakai untuk TER; netto
// dipakai untuk metode progressive yang disetahunkan.
func monthlyTaxFor(db *gorm.DB, config *configData, gross, netto float64, ptkp string, hasNpwp bool) (monthlyTax, error) {
	if config.NikAsNpwp != 0 {
		hasNpwp = true
	}
	var amount, rate float64
	switch config.CalculationMethod {
	case "progressive":
		ptkpVal, err := ptkpValue(db, config, ptkp)
		if err != nil {
			return monthlyTax{}, err
		}
		pkp := math.Floor(math.Max(0, netto*12-ptkpVal)/1000) * 1000
		annual, err := progressiveTax(db, config, pkp)
		if err != nil {
			return monthlyTax{}, err
		}
		if !hasNpwp && config.NonNpwpPenalty != 0 {
			annual = round2(annual * nonNpwpMultiplier(config))
		}
		amount = round2(annual / 12)
		if gross > 0 {
			rate = round4(amount / gross * 100)
		}
	default:
		terRate, err := terRateFor(db, config, ptkp, gross)
		if err != nil {
			return monthlyTax{}, err
		}
		rate = terRate
		amount = round2(gross * (rate / 100))
		if !hasNpwp && config.NonNpwpPenalty != 0 {
			amount = round2(amount * nonNpwpMultiplier(config))
		}
	}
	if config.PphMethod == "gross_up" {
		var err error
		amount, rate, err = grossUpMonthlyTax(db, config, gross, netto, ptkp, hasNpwp, config.CalculationMethod)
		if err != nil {
			return monthlyTax{}, err
		}
	}
	isDtp := config.IsDtp != 0
	deducted := amount
	switch config.PphMethod {
	case "net":
		deducted = 0
	}
	if isDtp {
		deducted = 0
	}
	return monthlyTax{
		TerCategory: terCategory(ptkp),
		PphRate:     rate,
		PphAmount:   amount,
		PphDeducted: deducted,
		IsDtp:       isDtp,
	}, nil
}

func progressiveTax(db *gorm.DB, config *configData, pkp float64) (float64, error) {
	if pkp <= 0 {
		return 0, nil
	}
	rows, err := loadProgressiveRates(db, config.ID)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, ErrProgressiveRatesMissing
	}
	tax := 0.0
	cursor := 0.0
	for _, r := range rows {
		upper := math.Inf(1)
		if r.MaxIncome.Valid {
			upper = r.MaxIncome.Float64
		}
		if pkp <= cursor {
			break
		}
		slice := math.Min(pkp, upper) - cursor
		if slice > 0 {
			tax += slice * (r.Rate / 100)
		}
		if pkp <= upper {
			break
		}
		cursor = upper
	}
	return round2(tax), nil
}

type pphRecord struct {
	ID              int64         `gorm:"column:id"`
	EmployeeID      int64         `gorm:"column:employee_id"`
	PayPeriodID     int64         `gorm:"column:pay_period_id"`
	PphConfigID     sql.NullInt64 `gorm:"column:pph_config_id"`
	WorkBaseID      sql.NullInt64 `gorm:"column:work_base_id"`
	Npwp            string        `gorm:"column:npwp"`
	Nik             string        `gorm:"column:nik"`
	HasNpwp         int           `gorm:"column:has_npwp"`
	PtkpStatus      string        `gorm:"column:ptkp_status"`
	GajiPokok       float64       `gorm:"column:gaji_pokok"`
	Premi           float64       `gorm:"column:premi"`
	Tunjangan       float64       `gorm:"column:tunjangan"`
	LemburBonusThr  float64       `gorm:"column:lembur_bonus_thr"`
	Jkk             float64       `gorm:"column:bpjs_jkk_perusahaan"`
	Jkm             float64       `gorm:"column:bpjs_jkm_perusahaan"`
	KesPerusahaan   float64       `gorm:"column:bpjs_kes_perusahaan"`
	GrossIncome     float64       `gorm:"column:gross_income"`
	BiayaJabatan    float64       `gorm:"column:biaya_jabatan"`
	Jht             float64       `gorm:"column:bpjs_jht_karyawan"`
	Jp              float64       `gorm:"column:bpjs_jp_karyawan"`
	KesKaryawan     float64       `gorm:"column:bpjs_kes_karyawan"`
	TotalPengurang  float64       `gorm:"column:total_pengurang"`
	NettoIncome     float64       `gorm:"column:netto_income"`
	Annualized      float64       `gorm:"column:annualized_income"`
	Pkp             float64       `gorm:"column:pkp"`
	PphRate         float64       `gorm:"column:pph_rate"`
	PphAmount       float64       `gorm:"column:pph_amount"`
	PphDeducted     float64       `gorm:"column:pph_deducted"`
	PphPaidUntilNov float64       `gorm:"column:pph_paid_until_nov"`
	IsDtp           int           `gorm:"column:is_dtp"`
	IsDecemberCalc  int           `gorm:"column:is_december_calc"`
	PeriodMonth     int           `gorm:"column:period_month"`
	PeriodYear      int           `gorm:"column:period_year"`
	EmployeeName    string        `gorm:"column:employee_name"`
	EmployeeCode    string        `gorm:"column:employee_code"`
}

func pphRecordSelect() string {
	return `ep.id, ep.employee_id, ep.pay_period_id, ep.pph_config_id, ep.work_base_id,
		COALESCE(ep.npwp,'') AS npwp, COALESCE(ep.nik,'') AS nik, ep.has_npwp,
		COALESCE(ep.ptkp_status,'') AS ptkp_status, ep.gaji_pokok, ep.premi, ep.tunjangan,
		ep.lembur_bonus_thr, ep.bpjs_jkk_perusahaan, ep.bpjs_jkm_perusahaan, ep.bpjs_kes_perusahaan,
		ep.gross_income, ep.biaya_jabatan, ep.bpjs_jht_karyawan, ep.bpjs_jp_karyawan,
		ep.bpjs_kes_karyawan, ep.total_pengurang, ep.netto_income, ep.annualized_income,
		ep.pkp, ep.pph_rate, ep.pph_amount, ep.pph_deducted, ep.pph_paid_until_nov,
		ep.is_dtp, ep.is_december_calc, p.period_month, p.period_year,
		e.name AS employee_name, e.employee_code`
}

type annualResult struct {
	MonthsWithData int     `json:"months_with_data"`
	IsComplete     bool    `json:"is_complete"`
	BrutoSetahun   float64 `json:"bruto_setahun"`
	BiayaJabatan   float64 `json:"biaya_jabatan"`
	JhtTahunan     float64 `json:"jht_tahunan"`
	JpTahunan      float64 `json:"jp_tahunan"`
	NettoSetahun   float64 `json:"netto_setahun"`
	PtkpValue      float64 `json:"ptkp_value"`
	Pkp            float64 `json:"pkp"`
	PphSetahun     float64 `json:"pph_setahun"`
	PphJanNov      float64 `json:"pph_jan_nov"`
	PphDesember    float64 `json:"pph_desember"`
}

// grossUpMonthlyTax solves the fixed point where the tax allowance is part of
// the taxable income: tax = f(base + tax). It converges monotonically for the
// TER and progressive brackets used by this application.
func grossUpMonthlyTax(db *gorm.DB, config *configData, gross, netto float64, ptkp string, hasNpwp bool, method string) (float64, float64, error) {
	tax := 0.0
	rate := 0.0
	for i := 0; i < 20; i++ {
		var next, nextRate float64
		if method == "progressive" {
			ptkpVal, err := ptkpValue(db, config, ptkp)
			if err != nil {
				return 0, 0, err
			}
			taxableMonthly := netto + tax
			pkp := math.Floor(math.Max(0, taxableMonthly*12-ptkpVal)/1000) * 1000
			annual, err := progressiveTax(db, config, pkp)
			if err != nil {
				return 0, 0, err
			}
			if !hasNpwp && config.NonNpwpPenalty != 0 {
				annual = round2(annual * nonNpwpMultiplier(config))
			}
			next = round2(annual / 12)
			if taxableMonthly > 0 {
				nextRate = round4(next / taxableMonthly * 100)
			}
		} else {
			taxable := gross + tax
			terRate, err := terRateFor(db, config, ptkp, taxable)
			if err != nil {
				return 0, 0, err
			}
			next = round2(taxable * (terRate / 100))
			if !hasNpwp && config.NonNpwpPenalty != 0 {
				next = round2(next * nonNpwpMultiplier(config))
			}
			nextRate = terRate
		}
		rate = nextRate
		if math.Abs(next-tax) < 1 {
			tax = next
			break
		}
		tax = next
	}
	if tax < 0 || math.IsInf(tax, 0) || math.IsNaN(tax) {
		return 0, 0, ErrGrossUpUnsupported
	}
	return tax, rate, nil
}

func annualCalc(db *gorm.DB, config *configData, records []pphRecord, ptkp string, hasNpwp bool) (annualResult, error) {
	if config.NikAsNpwp != 0 {
		hasNpwp = true
	}
	bruto, biaya, jht, jp := 0.0, 0.0, 0.0, 0.0
	janNov := 0.0
	for _, rec := range records {
		bruto += rec.GrossIncome
		biaya += rec.BiayaJabatan
		jht += rec.Jht
		jp += rec.Jp
		if rec.PeriodMonth <= 11 {
			janNov += rec.PphAmount
		}
	}
	biaya = math.Min(biayaJabatanAnnualCap, biaya)
	netto := math.Max(0, bruto-biaya-jht-jp)
	ptkpVal, err := ptkpValue(db, config, ptkp)
	if err != nil {
		return annualResult{}, err
	}
	pkp := math.Max(0, netto-ptkpVal)
	pkp = math.Floor(pkp/1000) * 1000
	pphSetahun, err := progressiveTax(db, config, pkp)
	if err != nil {
		return annualResult{}, err
	}
	if !hasNpwp && config.NonNpwpPenalty != 0 {
		pphSetahun = round2(pphSetahun * nonNpwpMultiplier(config))
	}
	return annualResult{
		MonthsWithData: len(records),
		IsComplete:     len(records) >= 11,
		BrutoSetahun:   round2(bruto),
		BiayaJabatan:   round2(biaya),
		JhtTahunan:     round2(jht),
		JpTahunan:      round2(jp),
		NettoSetahun:   round2(netto),
		PtkpValue:      ptkpVal,
		Pkp:            pkp,
		PphSetahun:     pphSetahun,
		PphJanNov:      round2(janNov),
		PphDesember:    math.Max(0, round2(pphSetahun-janNov)),
	}, nil
}

// ─── Employee + salary helpers ────────────────────────────────────────────

type pphEmployee struct {
	ID         int64  `gorm:"column:id"`
	Code       string `gorm:"column:employee_code"`
	Name       string `gorm:"column:name"`
	Nik        string `gorm:"column:nik"`
	Npwp       string `gorm:"column:npwp"`
	HasNpwp    int    `gorm:"column:has_npwp"`
	Ptkp       string `gorm:"column:ptkp"`
	HasProfile int    `gorm:"column:has_profile"`
}

func (h *handler) pphCandidates(periodID, workBaseID int64, search string) []pphEmployee {
	rows := []pphEmployee{}
	q := h.deps.DB.Table("employees e").
		Select(`e.id, e.employee_code, e.name, COALESCE(e.nik,'') AS nik,
			COALESCE(p.npwp,'') AS npwp, COALESCE(p.has_npwp,0) AS has_npwp, COALESCE(p.ptkp,'') AS ptkp,
			CASE WHEN p.id IS NULL THEN 0 ELSE 1 END AS has_profile`).
		Joins("JOIN employee_period_members m ON m.employee_id = e.id AND m.pay_period_id = ? AND m.work_base_id = ?", periodID, workBaseID).
		Joins("LEFT JOIN employee_profiles p ON p.employee_id = e.id AND p.deleted_at IS NULL").
		Where("e.deleted_at IS NULL")
	if strings.TrimSpace(search) != "" {
		like := "%" + strings.TrimSpace(search) + "%"
		q = q.Where("(e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ? OR e.nik LIKE ?)", like, like, like, like)
	}
	q.Order("e.name").Scan(&rows)
	return rows
}

type salaryComponents struct {
	GajiPokok float64
	Tunjangan float64
	Premi     float64
	SourceID  int64
}

func (h *handler) salaryForPeriod(employeeID, periodID int64) (salaryComponents, error) {
	values, err := payrollread.SalaryValues(h.deps.DB, employeeID, periodID)
	if err != nil {
		return salaryComponents{}, err
	}
	sourceID, err := payrollread.SalaryRecordID(h.deps.DB, employeeID, periodID)
	if err != nil {
		return salaryComponents{}, err
	}
	meta, err := payrollread.NewReadService(h.deps.DB).ComponentMeta([]int64{employeeID}, periodID)
	if err != nil {
		return salaryComponents{}, err
	}
	componentMeta := meta[employeeID]
	taxableAllowance := func(code string) bool {
		m, ok := componentMeta[code]
		if !ok {
			return true // legacy entitlement without metadata stays included
		}
		return m.IsTaxable && m.Type != "deduction"
	}
	out := salaryComponents{SourceID: sourceID}
	if taxableAllowance("GAJI_POKOK") {
		out.GajiPokok = values["GAJI_POKOK"]
	}
	for _, code := range []string{"TUNJANGAN", "TUNJANGAN_MASA_KERJA", "TUNJANGAN_LAIN", "EXTRA_1", "EXTRA_2"} {
		if taxableAllowance(code) {
			out.Tunjangan += values[code]
		}
	}
	for _, code := range []string{"PREMI", "INSENTIF"} {
		if taxableAllowance(code) {
			out.Premi += values[code]
		}
	}
	return out, nil
}

func loadActiveWorkBase(db *gorm.DB, id int64) (*payrollread.WorkBaseData, bool, error) {
	var row struct {
		ID        int64  `gorm:"column:id"`
		Code      string `gorm:"column:code"`
		Name      string `gorm:"column:name"`
		IsPrimary int    `gorm:"column:is_primary"`
	}
	err := db.Table("work_bases").Select("id, code, name, is_primary").
		Where("id = ? AND deleted_at IS NULL AND is_active = 1", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &payrollread.WorkBaseData{ID: row.ID, Code: row.Code, Name: row.Name, IsPrimary: row.IsPrimary != 0}, true, nil
}

func (h *handler) payrollLocked(periodID int64, employeeIDs []int64) (int64, error) {
	status, err := payrollread.NewReadService(h.deps.DB).LockStatus(periodID, 0, employeeIDs)
	if err != nil {
		return 0, err
	}
	return int64(status.Locked), nil
}

func (h *handler) payrollGenerated(periodID int64, employeeIDs []int64) (int64, error) {
	status, err := payrollread.NewReadService(h.deps.DB).LockStatus(periodID, 0, employeeIDs)
	if err != nil {
		return 0, err
	}
	return int64(status.Generated), nil
}

// multiWorkBaseEmployees returns employees registered in more than one work
// base for the same period. PPh stores one row per employee × period, so
// generating for two books would silently collide.
func (h *handler) multiWorkBaseEmployees(periodID int64, employeeIDs []int64) ([]int64, error) {
	if len(employeeIDs) == 0 {
		return nil, nil
	}
	var ids []int64
	err := h.deps.DB.Table("employee_period_members").
		Select("employee_id").
		Where("pay_period_id = ? AND employee_id IN ?", periodID, employeeIDs).
		Group("employee_id").Having("COUNT(*) > 1").Pluck("employee_id", &ids).Error
	return ids, err
}

type overtimeSum struct {
	EmployeeID int64   `gorm:"column:employee_id"`
	Nominal    float64 `gorm:"column:nominal"`
	Insentif   float64 `gorm:"column:insentif"`
}

func (h *handler) overtimeSums(periodID int64, employeeIDs []int64) map[int64]overtimeSum {
	out := map[int64]overtimeSum{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []overtimeSum
	h.deps.DB.Table("employee_overtime").
		Select("employee_id, COALESCE(SUM(nominal),0) AS nominal, COALESCE(SUM(insentif),0) AS insentif").
		Where("pay_periode_id = ? AND deleted_at IS NULL AND employee_id IN ?", periodID, employeeIDs).
		Group("employee_id").Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = r
	}
	return out
}

func (h *handler) duplicateWarnings(periodID int64, employees []pphEmployee) []string {
	warnings := []string{}
	if len(employees) == 0 {
		return warnings
	}
	ids := make([]int64, 0, len(employees))
	for _, e := range employees {
		ids = append(ids, e.ID)
	}
	var dups []int64
	h.deps.DB.Table("employee_period_members").
		Select("employee_id").
		Where("pay_period_id = ? AND employee_id IN ?", periodID, ids).
		Group("employee_id").Having("COUNT(*) > 1").Pluck("employee_id", &dups)
	if len(dups) == 0 {
		return warnings
	}
	dupSet := map[int64]bool{}
	for _, id := range dups {
		dupSet[id] = true
	}
	for _, e := range employees {
		if dupSet[e.ID] {
			warnings = append(warnings, e.Code+" — "+e.Name+": ditandai di lebih dari satu work base pada periode ini; hanya satu buku yang dipakai.")
		}
	}
	return warnings
}
