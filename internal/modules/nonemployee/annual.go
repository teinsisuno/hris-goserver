package nonemployee

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

var monthNames = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
	"Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

// ReportRow adalah satu baris penghasilan yang sudah pipih — dipakai laporan
// tahunan modul ini dan ditarik oleh modul PPh (impor satu arah, baca saja).
type ReportRow struct {
	NonEmployeeID int64
	Code          string
	Name          string
	Nik           string
	Npwp          string
	Ptkp          string
	Category      string
	HasNpwp       bool
	Month         int
	Gross         float64
	PPh           float64
	Deducted      float64
	IsDTP         bool
}

// ReportTotals merangkum baris-baris laporan.
func ReportTotals(rows []ReportRow) (count int, gross, pph, deducted float64) {
	seen := map[int64]bool{}
	for _, r := range rows {
		seen[r.NonEmployeeID] = true
		gross += r.Gross
		pph += r.PPh
		deducted += r.Deducted
	}
	return len(seen), round2(gross), round2(pph), round2(deducted)
}

type categoryTotal struct {
	Label    string
	Count    int
	Gross    float64
	PPh      float64
	Deducted float64
}

// annualMatrix adalah bentuk laporan tahunan yang dipakai layar dan ekspor.
type annualMatrix struct {
	Rows          []httpx.H
	Grouped       map[int64][]ReportRow
	MonthTotals   []float64
	TotalBruto    float64
	TotalPPh      float64
	TotalDeducted float64
	ByCategory    []httpx.H
}

func buildAnnualMatrix(records []ReportRow) annualMatrix {
	grouped := map[int64][]ReportRow{}
	order := []int64{}
	for _, rec := range records {
		if _, seen := grouped[rec.NonEmployeeID]; !seen {
			order = append(order, rec.NonEmployeeID)
		}
		grouped[rec.NonEmployeeID] = append(grouped[rec.NonEmployeeID], rec)
	}

	matrix := annualMatrix{
		Grouped:     grouped,
		MonthTotals: make([]float64, 13),
		Rows:        make([]httpx.H, 0, len(order)),
	}
	categoryTotals := map[string]*categoryTotal{}
	categoryOrder := []string{}

	for _, id := range order {
		recs := grouped[id]
		first := recs[0]
		byMonth := map[int]ReportRow{}
		for _, rec := range recs {
			byMonth[rec.Month] = rec
		}
		monthly := map[string]any{}
		rowPPh, rowGross, rowDeducted := 0.0, 0.0, 0.0
		for month := 1; month <= 12; month++ {
			rec, ok := byMonth[month]
			if !ok {
				monthly[strconv.Itoa(month)] = httpx.H{
					"has_data": false, "report": 0, "pph_amount": 0,
					"gross_income": 0, "is_dtp": false,
				}
				continue
			}
			monthly[strconv.Itoa(month)] = httpx.H{
				"has_data": true, "report": rec.PPh, "pph_amount": rec.PPh,
				"gross_income": rec.Gross, "is_dtp": rec.IsDTP,
			}
			rowPPh += rec.PPh
			rowGross += rec.Gross
			rowDeducted += rec.Deducted
			matrix.MonthTotals[month] += rec.PPh
		}

		if _, seen := categoryTotals[first.Category]; !seen {
			categoryTotals[first.Category] = &categoryTotal{Label: categoryLabel(first.Category)}
			categoryOrder = append(categoryOrder, first.Category)
		}
		cat := categoryTotals[first.Category]
		cat.Count++
		cat.Gross += rowGross
		cat.PPh += rowPPh
		cat.Deducted += rowDeducted

		matrix.TotalBruto += rowGross
		matrix.TotalPPh += rowPPh
		matrix.TotalDeducted += rowDeducted

		matrix.Rows = append(matrix.Rows, httpx.H{
			"non_employee_id":  first.NonEmployeeID,
			"code":             first.Code,
			"name":             first.Name,
			"nik":              nullIfEmpty(first.Nik),
			"npwp":             nullIfEmpty(first.Npwp),
			"has_npwp":         first.HasNpwp,
			"ptkp_status":      defaultPtkp(first.Ptkp),
			"category":         first.Category,
			"category_label":   categoryLabel(first.Category),
			"monthly_pph":      monthly,
			"total_pph_report": round2(rowPPh),
			"total_bruto":      round2(rowGross),
			"total_dipotong":   round2(rowDeducted),
		})
	}

	sort.SliceStable(matrix.Rows, func(i, j int) bool {
		return matrix.Rows[i]["name"].(string) < matrix.Rows[j]["name"].(string)
	})

	matrix.ByCategory = make([]httpx.H, 0, len(categoryOrder))
	for _, key := range categoryOrder {
		cat := categoryTotals[key]
		matrix.ByCategory = append(matrix.ByCategory, httpx.H{
			"category": key, "label": cat.Label, "count": cat.Count,
			"gross_income": round2(cat.Gross), "pph_amount": round2(cat.PPh),
			"pph_deducted": round2(cat.Deducted),
		})
	}
	return matrix
}

func (h *handler) pphAnnual(w http.ResponseWriter, r *http.Request) {
	year := int(queryInt64(r, "year"))
	workBaseID := queryInt64(r, "work_base_id")
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	nonEmployeeID := queryInt64(r, "non_employee_id")

	fields := map[string][]string{}
	if year < 2000 || year > 2100 {
		fields["year"] = []string{"Tahun wajib diisi antara 2000 dan 2100."}
	}
	if workBaseID <= 0 {
		fields["work_base_id"] = []string{"Work base wajib dipilih."}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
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

	records, err := NewReadService(h.deps.DB).ReportRows(workBaseID, year)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat laporan tahunan.")
		return
	}
	records = filterRecords(records, search)
	matrix := buildAnnualMatrix(records)

	var years []int
	if err := h.deps.DB.Table("non_employee_incomes").
		Select("DISTINCT period_year").
		Where("deleted_at IS NULL AND work_base_id = ?", workBaseID).
		Order("period_year DESC").Pluck("period_year", &years).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat daftar tahun.")
		return
	}
	if years == nil {
		years = []int{}
	}

	monthlyTotals := make([]float64, 0, 12)
	for month := 1; month <= 12; month++ {
		monthlyTotals = append(monthlyTotals, round2(matrix.MonthTotals[month]))
	}

	var detail any
	var monthlyDetail any = []httpx.H{}
	if nonEmployeeID > 0 {
		if recs, ok := matrix.Grouped[nonEmployeeID]; ok && len(recs) > 0 {
			first := recs[0]
			detail = httpx.H{
				"non_employee_id": first.NonEmployeeID, "code": first.Code,
				"name": first.Name, "nik": nullIfEmpty(first.Nik),
				"npwp": nullIfEmpty(first.Npwp), "has_npwp": first.HasNpwp,
				"ptkp_status": defaultPtkp(first.Ptkp),
				"category":    first.Category, "category_label": categoryLabel(first.Category),
			}
			byMonth := map[int]ReportRow{}
			for _, rec := range recs {
				byMonth[rec.Month] = rec
			}
			list := make([]httpx.H, 0, 12)
			for month := 1; month <= 12; month++ {
				rec, ok := byMonth[month]
				if !ok {
					list = append(list, httpx.H{"month": month, "has_data": false})
					continue
				}
				list = append(list, httpx.H{
					"month": month, "has_data": true, "gross_income": rec.Gross,
					"pph_amount": rec.PPh, "pph_deducted": rec.Deducted, "is_dtp": rec.IsDTP,
				})
			}
			monthlyDetail = list
		}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"rows": matrix.Rows,
		"stats": httpx.H{
			"total_penerima": len(matrix.Rows),
			"total_bruto":    round2(matrix.TotalBruto),
			"total_pph":      round2(matrix.TotalPPh),
			"total_dipotong": round2(matrix.TotalDeducted),
		},
		"by_category":    matrix.ByCategory,
		"monthly_totals": monthlyTotals,
		"monthNames":     monthNames,
		"availableYears": years,
		"detail":         detail,
		"monthly_detail": monthlyDetail,
		"work_base":      httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name},
		"filters": httpx.H{
			"year": year, "work_base_id": workBaseID, "search": search,
			"non_employee_id": nullableID(nonEmployeeID),
		},
	})
}

func filterRecords(records []ReportRow, search string) []ReportRow {
	if strings.TrimSpace(search) == "" {
		return records
	}
	lower := strings.ToLower(search)
	out := make([]ReportRow, 0, len(records))
	for _, rec := range records {
		if strings.Contains(strings.ToLower(rec.Name), lower) ||
			strings.Contains(strings.ToLower(rec.Code), lower) ||
			strings.Contains(rec.Nik, search) || strings.Contains(rec.Npwp, search) {
			out = append(out, rec)
		}
	}
	return out
}

func defaultPtkp(v string) string {
	if strings.TrimSpace(v) == "" {
		return "TK/0"
	}
	return v
}
