package nonemployee

import (
	"database/sql"
	"net/http"
	"strings"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

// recapRow adalah gabungan master + (opsional) baris penghasilan satu masa.
type recapRow struct {
	NonEmployeeID int64  `gorm:"column:non_employee_id"`
	Code          string `gorm:"column:code"`
	Name          string `gorm:"column:name"`
	Category      string `gorm:"column:category"`
	DefaultMethod string `gorm:"column:default_method"`
	Nik           string `gorm:"column:nik"`
	Npwp          string `gorm:"column:npwp"`
	HasNpwp       int    `gorm:"column:has_npwp"`
	PtkpStatus    string `gorm:"column:ptkp_status"`
	IsActive      int    `gorm:"column:is_active"`

	IncomeID     sql.NullInt64   `gorm:"column:income_id"`
	IncomeMethod sql.NullString  `gorm:"column:income_method"`
	Honorarium   sql.NullFloat64 `gorm:"column:honorarium"`
	Tunjangan    sql.NullFloat64 `gorm:"column:tunjangan"`
	LainLain     sql.NullFloat64 `gorm:"column:lain_lain"`
	GrossIncome  sql.NullFloat64 `gorm:"column:gross_income"`
	HariKerja    sql.NullInt64   `gorm:"column:hari_kerja"`
	DPPercent    sql.NullFloat64 `gorm:"column:dpp_percent"`
	DPP          sql.NullFloat64 `gorm:"column:dpp"`
	TERCategory  sql.NullString  `gorm:"column:ter_category"`
	TaxRate      sql.NullFloat64 `gorm:"column:tax_rate"`
	PPhAmount    sql.NullFloat64 `gorm:"column:pph_amount"`
	IsDTP        sql.NullInt64   `gorm:"column:is_dtp"`
	PPhDeducted  sql.NullFloat64 `gorm:"column:pph_deducted"`
	NetIncome    sql.NullFloat64 `gorm:"column:net_income"`
	PaymentDate  sql.NullString  `gorm:"column:payment_date"`
	ReferenceNo  sql.NullString  `gorm:"column:reference_no"`
	Notes        sql.NullString  `gorm:"column:notes"`
}

func ns(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	return v.String
}

func nf(v sql.NullFloat64) float64 {
	if !v.Valid {
		return 0
	}
	return v.Float64
}

func ni(v sql.NullInt64) int {
	if !v.Valid {
		return 0
	}
	return int(v.Int64)
}

func (r recapRow) mapValue() httpx.H {
	hasRecord := r.IncomeID.Valid
	method := r.DefaultMethod
	if r.IncomeMethod.Valid && r.IncomeMethod.String != "" {
		method = r.IncomeMethod.String
	}
	ptkp := r.PtkpStatus
	if ptkp == "" {
		ptkp = "TK/0"
	}
	var incomeID any
	if hasRecord {
		incomeID = r.IncomeID.Int64
	}
	var terCategory any
	if r.TERCategory.Valid && r.TERCategory.String != "" {
		terCategory = r.TERCategory.String
	}
	return httpx.H{
		"id":                incomeID,
		"non_employee_id":   r.NonEmployeeID,
		"code":              r.Code,
		"name":              r.Name,
		"category":          r.Category,
		"category_label":    categoryLabel(r.Category),
		"calc_method":       method,
		"calc_method_label": calcMethodLabel(method),
		"nik":               nullIfEmpty(r.Nik),
		"npwp":              nullIfEmpty(r.Npwp),
		"has_npwp":          r.HasNpwp != 0,
		"ptkp_status":       ptkp,
		"is_active":         r.IsActive != 0,
		"has_record":        hasRecord,
		"honorarium":        round2(nf(r.Honorarium)),
		"tunjangan":         round2(nf(r.Tunjangan)),
		"lain_lain":         round2(nf(r.LainLain)),
		"gross_income":      round2(nf(r.GrossIncome)),
		"hari_kerja":        ni(r.HariKerja),
		"dpp_percent":       nf(r.DPPercent),
		"dpp":               round2(nf(r.DPP)),
		"ter_category":      terCategory,
		"tax_rate":          nf(r.TaxRate),
		"pph_amount":        round2(nf(r.PPhAmount)),
		"is_dtp":            ni(r.IsDTP) != 0,
		"pph_deducted":      round2(nf(r.PPhDeducted)),
		"net_income":        round2(nf(r.NetIncome)),
		"payment_date":      ns(r.PaymentDate),
		"reference_no":      ns(r.ReferenceNo),
		"notes":             ns(r.Notes),
	}
}

type recapFilters struct {
	PeriodID   int64
	WorkBaseID int64
	Category   string
	Search     string
}

func (h *handler) recapRows(f recapFilters) ([]recapRow, error) {
	q := h.deps.DB.Table("non_employees ne").
		Select(`ne.id AS non_employee_id, ne.code, ne.name, ne.category,
			ne.calc_method AS default_method, COALESCE(ne.nik,'') AS nik,
			COALESCE(ne.npwp,'') AS npwp, ne.has_npwp,
			COALESCE(ne.ptkp_status,'') AS ptkp_status, ne.is_active,
			i.id AS income_id, i.calc_method AS income_method,
			i.honorarium, i.tunjangan, i.lain_lain, i.gross_income, i.hari_kerja,
			i.dpp_percent, i.dpp, i.ter_category, i.tax_rate, i.pph_amount,
			i.is_dtp, i.pph_deducted, i.net_income,
			DATE_FORMAT(i.payment_date,'%Y-%m-%d') AS payment_date,
			i.reference_no, i.notes`).
		Joins(`LEFT JOIN non_employee_incomes i
			ON i.non_employee_id = ne.id AND i.pay_period_id = ? AND i.work_base_id = ? AND i.deleted_at IS NULL`,
			f.PeriodID, f.WorkBaseID).
		Where("ne.deleted_at IS NULL").
		Where("((ne.is_active = 1 AND ne.work_base_id = ?) OR i.id IS NOT NULL)", f.WorkBaseID)

	if f.Category != "" {
		q = q.Where("ne.category = ?", f.Category)
	}
	if f.Search != "" {
		like := "%" + f.Search + "%"
		q = q.Where("(ne.name LIKE ? OR ne.code LIKE ? OR ne.nik LIKE ? OR ne.npwp LIKE ?)",
			like, like, like, like)
	}

	var rows []recapRow
	if err := q.Order("ne.name").Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (h *handler) configPayloadValue() (any, error) {
	cfg, err := loadTaxConfig(h.deps.DB)
	if err != nil || cfg == nil {
		return nil, err
	}
	return httpx.H{
		"id":                  cfg.ID,
		"calculation_method":  cfg.CalculationMethod,
		"pph_method":          cfg.PphMethod,
		"non_npwp_penalty":    cfg.NonNpwpPenalty,
		"non_npwp_multiplier": cfg.NonNpwpMultiplier,
		"nik_as_npwp":         cfg.NikAsNpwp,
	}, nil
}

func (h *handler) pphRecap(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "period_id")
	workBaseID := queryInt64(r, "work_base_id")
	if periodID <= 0 || workBaseID <= 0 {
		fields := map[string][]string{}
		if periodID <= 0 {
			fields["period_id"] = []string{"Masa payroll wajib dipilih."}
		}
		if workBaseID <= 0 {
			fields["work_base_id"] = []string{"Work base wajib dipilih."}
		}
		httpx.Validation(w, fields)
		return
	}
	period, ok := payrollread.LoadPeriod(h.deps.DB, periodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok := payrollread.LoadWorkBase(h.deps.DB, workBaseID)
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	active, err := workBaseActive(h.deps.DB, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa work base.")
		return
	}
	if !active {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}

	f := recapFilters{
		PeriodID:   periodID,
		WorkBaseID: workBaseID,
		Category:   strings.TrimSpace(r.URL.Query().Get("category")),
		Search:     strings.TrimSpace(r.URL.Query().Get("search")),
	}
	rows, err := h.recapRows(f)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat rekap PPh.")
		return
	}

	data := make([]httpx.H, 0, len(rows))
	type bucket struct {
		Category string
		Label    string
		Count    int
		Gross    float64
		PPh      float64
		Deducted float64
	}
	buckets := map[string]*bucket{}
	order := []string{}

	recorded, totalGross, totalDPP, totalPPh, totalDTP, totalDeducted := 0, 0.0, 0.0, 0.0, 0.0, 0.0
	for _, row := range rows {
		value := row.mapValue()
		data = append(data, value)
		if _, seen := buckets[row.Category]; !seen {
			buckets[row.Category] = &bucket{Category: row.Category, Label: categoryLabel(row.Category)}
			order = append(order, row.Category)
		}
		if !row.IncomeID.Valid {
			continue
		}
		recorded++
		gross := nf(row.GrossIncome)
		pph := nf(row.PPhAmount)
		deducted := nf(row.PPhDeducted)
		totalGross += gross
		totalDPP += nf(row.DPP)
		totalPPh += pph
		totalDeducted += deducted
		if ni(row.IsDTP) != 0 {
			totalDTP += pph
		}
		b := buckets[row.Category]
		b.Count++
		b.Gross += gross
		b.PPh += pph
		b.Deducted += deducted
	}

	byCategory := make([]httpx.H, 0, len(order))
	for _, key := range order {
		b := buckets[key]
		byCategory = append(byCategory, httpx.H{
			"category": b.Category, "label": b.Label, "count": b.Count,
			"gross_income": round2(b.Gross), "pph_amount": round2(b.PPh),
			"pph_deducted": round2(b.Deducted),
		})
	}

	configPayload, err := h.configPayloadValue()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"period": httpx.H{
			"id": period.ID, "name": period.Name,
			"period_month": period.Month, "period_year": period.Year,
			"start_date": nullIfEmpty(period.StartDate), "end_date": nullIfEmpty(period.EndDate),
		},
		"work_base":   httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name},
		"rows":        data,
		"by_category": byCategory,
		"stats": httpx.H{
			"total_penerima":  len(data),
			"total_terdaftar": len(data),
			"total_dicatat":   recorded,
			"total_bruto":     round2(totalGross),
			"total_dpp":       round2(totalDPP),
			"total_pph":       round2(totalPPh),
			"total_dtp":       round2(totalDTP),
			"total_dipotong":  round2(totalDeducted),
		},
		"config": configPayload,
		"filters": httpx.H{
			"period_id":    f.PeriodID,
			"work_base_id": f.WorkBaseID,
			"category":     nullIfEmpty(f.Category),
			"search":       f.Search,
		},
	})
}
