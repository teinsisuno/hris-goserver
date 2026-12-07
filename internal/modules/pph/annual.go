package pph

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"hris/internal/httpx"
	"hris/internal/modules/nonemployee"
)

var monthNames = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func (h *handler) annualRecords(year int, workBaseID int64, search string) []pphRecord {
	rows := []pphRecord{}
	q := h.deps.DB.Table("employee_pph ep").
		Select(pphRecordSelect()).
		Joins("JOIN pay_periods p ON p.id = ep.pay_period_id AND p.deleted_at IS NULL").
		Joins("JOIN employees e ON e.id = ep.employee_id AND e.deleted_at IS NULL").
		Where("ep.work_base_id = ? AND p.period_year = ?", workBaseID, year)
	if strings.TrimSpace(search) != "" {
		like := "%" + strings.TrimSpace(search) + "%"
		q = q.Where("(e.name LIKE ? OR e.employee_code LIKE ?)", like, like)
	}
	q.Order("e.name, p.period_month").Scan(&rows)
	return rows
}

func (h *handler) annualMatrix(records []pphRecord) ([]map[string]any, map[int64][]pphRecord) {
	grouped := map[int64][]pphRecord{}
	order := []int64{}
	for _, rec := range records {
		if _, seen := grouped[rec.EmployeeID]; !seen {
			order = append(order, rec.EmployeeID)
		}
		grouped[rec.EmployeeID] = append(grouped[rec.EmployeeID], rec)
	}

	rows := make([]map[string]any, 0, len(order))
	for _, empID := range order {
		recs := grouped[empID]
		first := recs[0]
		byMonth := map[int]pphRecord{}
		for _, rec := range recs {
			byMonth[rec.PeriodMonth] = rec
		}
		monthly := map[string]any{}
		totalReport := 0.0
		totalDeducted := 0.0
		for month := 1; month <= 12; month++ {
			rec, ok := byMonth[month]
			if ok {
				monthly[strconv.Itoa(month)] = map[string]any{
					"has_data": true, "report": rec.PphAmount,
					"is_dtp": rec.IsDtp != 0, "pph_amount": rec.PphAmount,
				}
				totalReport += rec.PphAmount
			} else {
				monthly[strconv.Itoa(month)] = map[string]any{
					"has_data": false, "report": 0, "is_dtp": false, "pph_amount": 0,
				}
			}
			totalDeducted += rec.PphDeducted
		}
		nik := first.Nik
		if nik == "" {
			nik = first.Npwp
		}
		rows = append(rows, map[string]any{
			"employee_id":        empID,
			"employee_name":      first.EmployeeName,
			"employee_code":      first.EmployeeCode,
			"ptkp_status":        first.PtkpStatus,
			"has_npwp":           first.HasNpwp != 0,
			"nik":                nik,
			"monthly_pph":        monthly,
			"total_pph_report":   round2(totalReport),
			"total_pph_deducted": round2(totalDeducted),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i]["employee_name"].(string) < rows[j]["employee_name"].(string)
	})
	return rows, grouped
}

func (h *handler) annualFilters(w http.ResponseWriter, r *http.Request) (int, int64, string, int64, bool) {
	year := int(queryInt64(r, "year"))
	workBaseID := queryInt64(r, "work_base_id")
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	employeeID := queryInt64(r, "employee_id")
	errors := map[string][]string{}
	if year < 2000 || year > 2100 {
		errors["year"] = []string{"Tahun wajib diisi antara 2000 dan 2100."}
	}
	if workBaseID <= 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih."}
	}
	if len(search) > 100 {
		errors["search"] = []string{"Pencarian maksimal 100 karakter."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return 0, 0, "", 0, false
	}
	if _, ok, err := loadActiveWorkBase(h.deps.DB, workBaseID); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat work base.")
		return 0, 0, "", 0, false
	} else if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return 0, 0, "", 0, false
	}
	return year, workBaseID, search, employeeID, true
}

func (h *handler) annualIndex(w http.ResponseWriter, r *http.Request) {
	year, workBaseID, search, employeeID, ok := h.annualFilters(w, r)
	if !ok {
		return
	}
	records := h.annualRecords(year, workBaseID, search)
	rows, grouped := h.annualMatrix(records)

	totalPayroll, totalReport := 0.0, 0.0
	for _, rec := range records {
		totalPayroll += rec.PphDeducted
		totalReport += rec.PphAmount
	}

	var years []int
	if err := h.deps.DB.Table("employee_pph ep").
		Select("DISTINCT p.period_year").
		Joins("JOIN pay_periods p ON p.id = ep.pay_period_id AND p.deleted_at IS NULL").
		Where("ep.work_base_id = ?", workBaseID).
		Order("p.period_year DESC").Pluck("p.period_year", &years).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat daftar tahun.")
		return
	}
	if years == nil {
		years = []int{}
	}

	var detailEmployee any
	var monthlyDetail any = []any{}
	var decemberBreakdown any
	if employeeID > 0 {
		if recs, present := grouped[employeeID]; present && len(recs) > 0 {
			var monthly map[string]any
			var err error
			detailEmployee, monthly, decemberBreakdown, err = h.employeeDetail(recs)
			if err != nil {
				httpx.Err(w, http.StatusInternalServerError, "Gagal memuat rincian PPh karyawan.")
				return
			}
			monthlyDetail = monthly
		}
	}

	nonEmployee, err := h.nonEmployeeSummary(r, year, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat ringkasan PPh non karyawan.")
		return
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"rows": rows,
		"stats": httpx.H{
			"total_karyawan":    len(rows),
			"total_pph_payroll": round2(totalPayroll),
			"total_pph_report":  round2(totalReport),
		},
		"monthNames":     monthNames,
		"availableYears": years,
		"filters": httpx.H{
			"year": year, "work_base_id": workBaseID, "search": search,
			"employee_id": nullableID(employeeID),
		},
		"detailEmployee":     detailEmployee,
		"monthlyDetail":      monthlyDetail,
		"december_breakdown": decemberBreakdown,
		"non_employee":       nonEmployee,
	})
}

// nonEmployeeSummary menarik (read-only) total PPh non karyawan dari modul Non
// Karyawan. Modul ini tidak pernah menulis ke sana; angka karyawan tidak
// berubah oleh kehadiran blok ini.
func (h *handler) nonEmployeeSummary(r *http.Request, year int, workBaseID int64) (httpx.H, error) {
	empty := httpx.H{
		"source": "modul non karyawan",
		"stats":  httpx.H{"count": 0, "total_bruto": 0.0, "total_pph": 0.0, "total_dipotong": 0.0},
		"rows":   []httpx.H{},
	}
	if r.URL.Query().Get("include_non_employee") == "0" {
		return empty, nil
	}

	records, err := nonemployee.NewReadService(h.deps.DB).ReportRows(workBaseID, year)
	if err != nil {
		return empty, err
	}
	if len(records) == 0 {
		return empty, nil
	}

	type agg struct {
		code     string
		name     string
		category string
		gross    float64
		pph      float64
		deducted float64
	}
	byEmployee := map[int64]*agg{}
	order := []int64{}
	for _, rec := range records {
		entry, seen := byEmployee[rec.NonEmployeeID]
		if !seen {
			entry = &agg{code: rec.Code, name: rec.Name, category: rec.Category}
			byEmployee[rec.NonEmployeeID] = entry
			order = append(order, rec.NonEmployeeID)
		}
		entry.gross += rec.Gross
		entry.pph += rec.PPh
		entry.deducted += rec.Deducted
	}

	list := make([]httpx.H, 0, len(order))
	totalGross, totalPph, totalDeducted := 0.0, 0.0, 0.0
	for _, id := range order {
		entry := byEmployee[id]
		totalGross += entry.gross
		totalPph += entry.pph
		totalDeducted += entry.deducted
		list = append(list, httpx.H{
			"non_employee_id": id, "code": entry.code, "name": entry.name,
			"category": entry.category, "category_label": nonEmployeeCategoryLabel(entry.category),
			"gross_income": round2(entry.gross), "pph_amount": round2(entry.pph),
			"pph_deducted": round2(entry.deducted),
		})
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i]["name"].(string) < list[j]["name"].(string)
	})

	return httpx.H{
		"source": "modul non karyawan",
		"stats": httpx.H{
			"count": len(list), "total_bruto": round2(totalGross),
			"total_pph": round2(totalPph), "total_dipotong": round2(totalDeducted),
		},
		"rows": list,
	}, nil
}

func nonEmployeeCategoryLabel(category string) string {
	switch category {
	case "freelance":
		return "Freelance / Tenaga Ahli"
	case "intern":
		return "Intern / Magang"
	case "komisaris":
		return "Komisaris"
	}
	return category
}

func (h *handler) employeeDetail(records []pphRecord) (any, map[string]any, any, error) {
	first := records[0]
	latest := records[len(records)-1]
	nik := latest.Nik
	if nik == "" {
		nik = latest.Npwp
	}
	detail := map[string]any{
		"employee_id": first.EmployeeID, "employee_name": first.EmployeeName,
		"employee_code": first.EmployeeCode, "ptkp_status": latest.PtkpStatus,
		"has_npwp": latest.HasNpwp != 0, "nik": nik,
	}
	byMonth := map[int]pphRecord{}
	for _, rec := range records {
		byMonth[rec.PeriodMonth] = rec
	}
	monthly := map[string]any{}
	for month := 1; month <= 12; month++ {
		rec, ok := byMonth[month]
		if !ok {
			monthly[strconv.Itoa(month)] = map[string]any{"has_data": false}
			continue
		}
		monthly[strconv.Itoa(month)] = map[string]any{
			"has_data":            true,
			"is_dtp":              rec.IsDtp != 0,
			"gaji_pokok":          rec.GajiPokok,
			"tunjangan":           rec.Tunjangan,
			"lembur_bonus_thr":    rec.LemburBonusThr,
			"jkk":                 rec.Jkk,
			"jkm":                 rec.Jkm,
			"bpjs_kes_perusahaan": rec.KesPerusahaan,
			"gross_income":        rec.GrossIncome,
			"pph_rate":            rec.PphRate,
			"pph_report":          rec.PphAmount,
			"jht_karyawan":        rec.Jht,
			"jp_karyawan":         rec.Jp,
			"bpjs_kes_karyawan":   mathMax(0, rec.TotalPengurang-rec.BiayaJabatan-rec.Jht-rec.Jp),
			"biaya_jabatan":       rec.BiayaJabatan,
			"net_salary":          rec.NettoIncome,
			"total_pengurang":     rec.TotalPengurang,
			"pkp":                 rec.Pkp,
		}
	}

	config, err := annualConfigForRecords(h.deps.DB, records)
	if err != nil {
		return nil, nil, nil, err
	}
	var breakdown any
	if config != nil {
		annual, err := annualCalc(h.deps.DB, config, records, latest.PtkpStatus, latest.HasNpwp != 0)
		if err != nil {
			return nil, nil, nil, err
		}
		gajiSetahun, tunjanganSetahun, lemburSetahun := 0.0, 0.0, 0.0
		for _, rec := range records {
			gajiSetahun += rec.GajiPokok
			tunjanganSetahun += rec.Tunjangan
			lemburSetahun += rec.LemburBonusThr
		}
		breakdown = map[string]any{
			"months_with_data":   annual.MonthsWithData,
			"is_complete":        annual.IsComplete,
			"bruto_setahun":      annual.BrutoSetahun,
			"biaya_jabatan":      annual.BiayaJabatan,
			"jht_tahunan":        annual.JhtTahunan,
			"jp_tahunan":         annual.JpTahunan,
			"netto_setahun":      annual.NettoSetahun,
			"ptkp_value":         annual.PtkpValue,
			"pkp":                annual.Pkp,
			"pph_setahun":        annual.PphSetahun,
			"pph_jan_nov":        annual.PphJanNov,
			"pph_desember":       annual.PphDesember,
			"gaji_pokok_setahun": round2(gajiSetahun),
			"tunjangan_setahun":  round2(tunjanganSetahun),
			"lembur_bonus_thr":   round2(lemburSetahun),
		}
	}
	return detail, monthly, breakdown, nil
}

// annualConfigForRecords prefers the configuration snapshot of the last
// stored row (usually December), then falls back to the December of that year.
func annualConfigForRecords(db *gorm.DB, records []pphRecord) (*configData, error) {
	for i := len(records) - 1; i >= 0; i-- {
		if !records[i].PphConfigID.Valid {
			continue
		}
		config, err := configByID(db, records[i].PphConfigID.Int64)
		if err != nil {
			return nil, err
		}
		if config != nil {
			return config, nil
		}
	}
	if len(records) == 0 {
		return nil, nil
	}
	return configForDate(db, strconv.Itoa(records[0].PeriodYear)+"-12-31")
}

// ─── Export ───────────────────────────────────────────────────────────────

func (h *handler) annualExport(w http.ResponseWriter, r *http.Request) {
	year, workBaseID, search, _, ok := h.annualFilters(w, r)
	if !ok {
		return
	}
	records := h.annualRecords(year, workBaseID, search)
	rows, _ := h.annualMatrix(records)

	sheet := [][]xlsxCell{
		{"LAPORAN PPh 21"},
		{"Tahun " + strconv.Itoa(year)},
		{""},
		{"Nama", "NIP", "PTKP", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des", "Total"},
	}
	monthTotals := make([]float64, 12)
	grandTotal := 0.0
	for _, row := range rows {
		line := []xlsxCell{row["employee_name"], row["employee_code"], row["ptkp_status"]}
		monthly := row["monthly_pph"].(map[string]any)
		for month := 1; month <= 12; month++ {
			cell := monthly[strconv.Itoa(month)].(map[string]any)
			value := 0.0
			if has, _ := cell["has_data"].(bool); has {
				value, _ = cell["report"].(float64)
			}
			monthTotals[month-1] += value
			line = append(line, value)
		}
		total, _ := row["total_pph_report"].(float64)
		grandTotal += total
		line = append(line, total)
		sheet = append(sheet, line)
	}
	totalLine := []xlsxCell{"TOTAL", "", ""}
	for _, v := range monthTotals {
		totalLine = append(totalLine, round2(v))
	}
	totalLine = append(totalLine, round2(grandTotal))
	sheet = append(sheet, totalLine)

	sheets := []xlsxSheet{{Name: "PPh 21", Rows: sheet}}
	if r.URL.Query().Get("include_non_employee") != "0" {
		extra, ok, sheetErr := h.nonEmployeeSheet(year, workBaseID, search)
		if sheetErr != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sheet PPh non karyawan.")
			return
		}
		if ok {
			sheets = append(sheets, extra)
		}
	}
	writeXLSXMulti(w, fmt.Sprintf("Laporan_PPh21_%d.xlsx", year), sheets)
}

// nonEmployeeSheet menyiapkan sheet kedua berisi ringkasan non karyawan.
func (h *handler) nonEmployeeSheet(year int, workBaseID int64, search string) (xlsxSheet, bool, error) {
	records, err := nonemployee.NewReadService(h.deps.DB).ReportRows(workBaseID, year)
	if err != nil {
		return xlsxSheet{}, false, err
	}
	if len(records) == 0 {
		return xlsxSheet{}, false, nil
	}
	type agg struct {
		code, name, category string
		gross, pph, deducted float64
	}
	byEmployee := map[int64]*agg{}
	order := []int64{}
	for _, rec := range records {
		if search != "" && !strings.Contains(strings.ToLower(rec.Name), strings.ToLower(search)) {
			continue
		}
		entry, seen := byEmployee[rec.NonEmployeeID]
		if !seen {
			entry = &agg{code: rec.Code, name: rec.Name, category: rec.Category}
			byEmployee[rec.NonEmployeeID] = entry
			order = append(order, rec.NonEmployeeID)
		}
		entry.gross += rec.Gross
		entry.pph += rec.PPh
		entry.deducted += rec.Deducted
	}
	if len(order) == 0 {
		return xlsxSheet{}, false, nil
	}

	rows := [][]xlsxCell{
		{"LAPORAN PPh 21 NON KARYAWAN"},
		{"Tahun " + strconv.Itoa(year)},
		{""},
		{"Nama", "Kode", "Kategori", "Bruto", "PPh", "Dipotong"},
	}
	totalGross, totalPph, totalDeducted := 0.0, 0.0, 0.0
	for _, id := range order {
		entry := byEmployee[id]
		totalGross += entry.gross
		totalPph += entry.pph
		totalDeducted += entry.deducted
		rows = append(rows, []xlsxCell{
			entry.name, entry.code, nonEmployeeCategoryLabel(entry.category),
			round2(entry.gross), round2(entry.pph), round2(entry.deducted),
		})
	}
	rows = append(rows, []xlsxCell{
		"TOTAL", "", "", round2(totalGross), round2(totalPph), round2(totalDeducted),
	})
	return xlsxSheet{Name: "PPh Non Karyawan", Rows: rows}, true, nil
}
