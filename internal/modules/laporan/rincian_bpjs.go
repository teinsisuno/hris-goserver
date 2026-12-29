package laporan

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
	bpjsmodule "hris/internal/modules/bpjs"
)

const rincianBpjsReportType = "laporan_rincian_bpjs"

const rincianBpjsUngrouped = "__none"

type rincianBpjsRow struct {
	EmployeeID          int64   `json:"employee_id"`
	EmployeeCode        string  `json:"employee_code"`
	Name                string  `json:"name"`
	Gender              string  `json:"gender"`
	JoinDate            string  `json:"join_date"`
	MasaKerja           int     `json:"masa_kerja"`
	GajiPokok           float64 `json:"gaji_pokok"`
	TJMasaKerja         float64 `json:"tj_masa_kerja"`
	Tunjangan           float64 `json:"tunjangan"`
	NIK                 string  `json:"nik"`
	KPJTK               string  `json:"kpj_tk"`
	KPJKS               string  `json:"kpj_ks"`
	TotalGaji           float64 `json:"total_gaji"`
	EmployerJHT         float64 `json:"employer_jht"`
	EmployerJKK         float64 `json:"employer_jkk"`
	EmployerJKM         float64 `json:"employer_jkm"`
	EmployerJKKJKM      float64 `json:"employer_jkk_jkm"`
	EmployerJP          float64 `json:"employer_jp"`
	EmployerKesehatan   float64 `json:"employer_kesehatan"`
	EmployeeJHT         float64 `json:"employee_jht"`
	EmployeeJP          float64 `json:"employee_jp"`
	EmployeeKesehatan   float64 `json:"employee_kesehatan"`
	TotalBPJSTKEmployer float64 `json:"total_bpjs_tk_employer"`
	TotalBPJSTKEmployee float64 `json:"total_bpjs_tk_employee"`
	TotalBPJSTK         float64 `json:"total_bpjs_tk"`
	TotalBPJSKesehatan  float64 `json:"total_bpjs_kesehatan"`
	Computed            bool    `json:"computed"`
}

type rincianBpjsTotals struct {
	Count               int     `json:"count"`
	GajiPokok           float64 `json:"gaji_pokok"`
	TJMasaKerja         float64 `json:"tj_masa_kerja"`
	Tunjangan           float64 `json:"tunjangan"`
	TotalGaji           float64 `json:"total_gaji"`
	EmployerJHT         float64 `json:"employer_jht"`
	EmployerJKK         float64 `json:"employer_jkk"`
	EmployerJKM         float64 `json:"employer_jkm"`
	EmployerJKKJKM      float64 `json:"employer_jkk_jkm"`
	EmployerJP          float64 `json:"employer_jp"`
	EmployerKesehatan   float64 `json:"employer_kesehatan"`
	EmployeeJHT         float64 `json:"employee_jht"`
	EmployeeJP          float64 `json:"employee_jp"`
	EmployeeKesehatan   float64 `json:"employee_kesehatan"`
	TotalBPJSTKEmployer float64 `json:"total_bpjs_tk_employer"`
	TotalBPJSTKEmployee float64 `json:"total_bpjs_tk_employee"`
	TotalBPJSTK         float64 `json:"total_bpjs_tk"`
	TotalBPJSKesehatan  float64 `json:"total_bpjs_kesehatan"`
	GrandTotal          float64 `json:"grand_total"`
}

type rincianBpjsSection struct {
	Key    string            `json:"key"`
	Label  string            `json:"label"`
	Data   []rincianBpjsRow  `json:"data"`
	Totals rincianBpjsTotals `json:"totals"`
}

type rincianBpjsGroup struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Label string `json:"label"`
	Count int    `json:"count"`
	order int64
}

type rincianBpjsSummary struct {
	Members       int     `json:"members"`
	Computed      int     `json:"computed"`
	NotComputed   int     `json:"not_computed"`
	EmployerTotal float64 `json:"employer_total"`
	EmployeeTotal float64 `json:"employee_total"`
	GrandTotal    float64 `json:"grand_total"`
}

type rincianBpjsResult struct {
	Sections []rincianBpjsSection
	Groups   []rincianBpjsGroup
	Summary  rincianBpjsSummary
	Config   *bpjsmodule.Config
}

type rincianBpjsPlan struct {
	Key    string
	Label  string
	Groups []rincianBpjsGroup
}

// buildRincianBpjsRow menghitung satu baris rincian BPJS dari data iuran yang
// sudah tersimpan (employee_bpjs) — sama seperti Laporan BPJS lama.
func buildRincianBpjsRow(emp *employeeInfo, bp bpjsmodule.Contribution, periodEnd string) rincianBpjsRow {
	gajiPokok := bp.BaseSalary - bp.TJMasaKerja - bp.Tunjangan
	if gajiPokok < 0 {
		gajiPokok = 0
	}

	joinDate := emp.TenureStart
	if joinDate == "" {
		joinDate = emp.WHStart
	}
	masaKerja := 0
	if joinDate != "" {
		if t, err := time.Parse("2006-01-02", joinDate); err == nil {
			if end, err := time.Parse("2006-01-02", periodEnd); err == nil {
				masaKerja = diffMonths(t, end)
			}
		}
	}

	employerJKKJKM := bp.EmployerJKK + bp.EmployerJKM
	totalEmployerTK := bp.EmployerJHT + bp.EmployerJKK + bp.EmployerJKM + bp.EmployerJP
	totalEmployeeTK := bp.EmployeeJHT + bp.EmployeeJP
	totalTK := totalEmployerTK + totalEmployeeTK
	totalKes := bp.EmployerKesehatan + bp.EmployeeKesehatan

	gender := emp.Gender
	if gender == "" {
		gender = "-"
	}

	return rincianBpjsRow{
		EmployeeID:          emp.ID,
		EmployeeCode:        emp.EmployeeCode,
		Name:                emp.Name,
		Gender:              gender,
		JoinDate:            joinDate,
		MasaKerja:           masaKerja,
		GajiPokok:           round2(gajiPokok),
		TJMasaKerja:         round2(bp.TJMasaKerja),
		Tunjangan:           round2(bp.Tunjangan),
		NIK:                 emp.NIK,
		KPJTK:               emp.KPJtk,
		KPJKS:               emp.KPJks,
		TotalGaji:           round2(bp.BaseSalary),
		EmployerJHT:         round2(bp.EmployerJHT),
		EmployerJKK:         round2(bp.EmployerJKK),
		EmployerJKM:         round2(bp.EmployerJKM),
		EmployerJKKJKM:      round2(employerJKKJKM),
		EmployerJP:          round2(bp.EmployerJP),
		EmployerKesehatan:   round2(bp.EmployerKesehatan),
		EmployeeJHT:         round2(bp.EmployeeJHT),
		EmployeeJP:          round2(bp.EmployeeJP),
		EmployeeKesehatan:   round2(bp.EmployeeKesehatan),
		TotalBPJSTKEmployer: round2(totalEmployerTK),
		TotalBPJSTKEmployee: round2(totalEmployeeTK),
		TotalBPJSTK:         round2(totalTK),
		TotalBPJSKesehatan:  round2(totalKes),
		Computed:            bp.Found && bp.BaseSalary > 0,
	}
}

func rincianBpjsTotalsOf(rows []rincianBpjsRow) rincianBpjsTotals {
	t := rincianBpjsTotals{Count: len(rows)}
	for _, r := range rows {
		t.GajiPokok += r.GajiPokok
		t.TJMasaKerja += r.TJMasaKerja
		t.Tunjangan += r.Tunjangan
		t.TotalGaji += r.TotalGaji
		t.EmployerJHT += r.EmployerJHT
		t.EmployerJKK += r.EmployerJKK
		t.EmployerJKM += r.EmployerJKM
		t.EmployerJKKJKM += r.EmployerJKKJKM
		t.EmployerJP += r.EmployerJP
		t.EmployerKesehatan += r.EmployerKesehatan
		t.EmployeeJHT += r.EmployeeJHT
		t.EmployeeJP += r.EmployeeJP
		t.EmployeeKesehatan += r.EmployeeKesehatan
		t.TotalBPJSTKEmployer += r.TotalBPJSTKEmployer
		t.TotalBPJSTKEmployee += r.TotalBPJSTKEmployee
		t.TotalBPJSTK += r.TotalBPJSTK
		t.TotalBPJSKesehatan += r.TotalBPJSKesehatan
	}
	t.GajiPokok = round2(t.GajiPokok)
	t.TJMasaKerja = round2(t.TJMasaKerja)
	t.Tunjangan = round2(t.Tunjangan)
	t.TotalGaji = round2(t.TotalGaji)
	t.EmployerJHT = round2(t.EmployerJHT)
	t.EmployerJKK = round2(t.EmployerJKK)
	t.EmployerJKM = round2(t.EmployerJKM)
	t.EmployerJKKJKM = round2(t.EmployerJKKJKM)
	t.EmployerJP = round2(t.EmployerJP)
	t.EmployerKesehatan = round2(t.EmployerKesehatan)
	t.EmployeeJHT = round2(t.EmployeeJHT)
	t.EmployeeJP = round2(t.EmployeeJP)
	t.EmployeeKesehatan = round2(t.EmployeeKesehatan)
	t.TotalBPJSTKEmployer = round2(t.TotalBPJSTKEmployer)
	t.TotalBPJSTKEmployee = round2(t.TotalBPJSTKEmployee)
	t.TotalBPJSTK = round2(t.TotalBPJSTK)
	t.TotalBPJSKesehatan = round2(t.TotalBPJSKesehatan)
	t.GrandTotal = round2(t.TotalBPJSTK + t.TotalBPJSKesehatan)
	return t
}

func rincianBpjsGroupCodes(r *http.Request) []string {
	q := r.URL.Query()
	out := make([]string, 0)
	seen := map[string]bool{}
	add := func(raw string) {
		code := strings.TrimSpace(raw)
		if code == "" || seen[code] {
			return
		}
		seen[code] = true
		out = append(out, code)
	}
	for _, raw := range q["group_codes[]"] {
		add(raw)
	}
	for _, raw := range q["group_codes"] {
		add(raw)
	}
	return out
}

func rincianBpjsGroupCode(emp *employeeInfo) string {
	if emp.GroupCode == "" {
		return rincianBpjsUngrouped
	}
	return emp.GroupCode
}

func containsStringValue(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func planRincianBpjsSections(configSections []section, buckets []rincianBpjsGroup) []rincianBpjsPlan {
	byCode := make(map[string]rincianBpjsGroup, len(buckets))
	for _, bucket := range buckets {
		byCode[bucket.Code] = bucket
	}

	plans := make([]rincianBpjsPlan, 0, len(configSections)+1)
	used := map[string]bool{}
	for _, sec := range configSections {
		plan := rincianBpjsPlan{Key: sec.Key, Label: sec.Label}
		if plan.Label == "" {
			plan.Label = sec.Key
		}
		for _, code := range sec.Groups {
			bucket, ok := byCode[code]
			if !ok || used[code] {
				continue
			}
			plan.Groups = append(plan.Groups, bucket)
			used[code] = true
		}
		if len(plan.Groups) > 0 {
			plans = append(plans, plan)
		}
	}

	unplaced := make([]rincianBpjsGroup, 0)
	for _, bucket := range buckets {
		if !used[bucket.Code] {
			unplaced = append(unplaced, bucket)
		}
	}
	if len(unplaced) > 0 {
		plans = append(plans, rincianBpjsPlan{
			Key:    "__unplaced",
			Label:  "BELUM DITEMPATKAN",
			Groups: unplaced,
		})
	}
	return plans
}

func (h *handler) rincianBpjsSections() []section {
	sections, _ := h.effectiveSections("rincian-bpjs", rincianBpjsReportType)
	return sections
}

func (h *handler) rincianBpjsConfigPayload(periodEnd string) *bpjsmodule.Config {
	cfg, err := bpjsmodule.NewReadService(h.d.DB).ConfigForDate(periodEnd)
	if err != nil {
		return nil
	}
	return cfg
}

func (h *handler) buildRincianBpjs(f *filters, selectedCodes []string) rincianBpjsResult {
	employees := h.loadEmployees(f.Period, f.WorkBaseID)
	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}
	bpjs := map[int64]bpjsmodule.Contribution{}
	if rows, err := bpjsmodule.NewReadService(h.d.DB).ForPeriod(f.PeriodID, ids); err == nil {
		bpjs = rows
	}

	masters := h.groupMasters()
	catalog := map[string]*rincianBpjsGroup{}
	groupsOrder := make([]string, 0)
	ensureGroup := func(code string) *rincianBpjsGroup {
		if existing, ok := catalog[code]; ok {
			return existing
		}
		bucket := &rincianBpjsGroup{Code: code, Name: code, Label: code, order: 1<<62 - 2}
		if code == rincianBpjsUngrouped {
			bucket.Name = "TANPA GROUP KARYAWAN"
			bucket.Label = "Tanpa Group Karyawan"
			bucket.order = 1<<62 - 1
		} else if m, ok := masters[code]; ok {
			if m.Name != "" {
				bucket.Name = m.Name
				bucket.Label = m.Name
			}
			bucket.order = m.Order
		}
		catalog[code] = bucket
		groupsOrder = append(groupsOrder, code)
		return bucket
	}

	for i := range employees {
		code := rincianBpjsGroupCode(&employees[i])
		ensureGroup(code).Count++
	}

	byGroup := map[string][]rincianBpjsRow{}
	summary := rincianBpjsSummary{}
	for i := range employees {
		emp := &employees[i]
		code := rincianBpjsGroupCode(emp)
		if len(selectedCodes) > 0 && !containsStringValue(selectedCodes, code) {
			continue
		}
		bp := bpjs[emp.ID]
		row := buildRincianBpjsRow(emp, bp, f.Period.EndDate)
		byGroup[code] = append(byGroup[code], row)
		summary.Members++
		if row.Computed {
			summary.Computed++
		} else {
			summary.NotComputed++
		}
		summary.EmployerTotal += row.EmployerJHT + row.EmployerJKK + row.EmployerJKM + row.EmployerJP + row.EmployerKesehatan
		summary.EmployeeTotal += row.EmployeeJHT + row.EmployeeJP + row.EmployeeKesehatan
		summary.GrandTotal += row.TotalBPJSTK + row.TotalBPJSKesehatan
	}
	summary.EmployerTotal = round2(summary.EmployerTotal)
	summary.EmployeeTotal = round2(summary.EmployeeTotal)
	summary.GrandTotal = round2(summary.GrandTotal)

	groups := make([]rincianBpjsGroup, 0, len(groupsOrder))
	for _, code := range groupsOrder {
		groups = append(groups, *catalog[code])
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].order != groups[j].order {
			return groups[i].order < groups[j].order
		}
		return groups[i].Code < groups[j].Code
	})

	buckets := make([]rincianBpjsGroup, 0, len(groups))
	for _, group := range groups {
		if len(byGroup[group.Code]) == 0 {
			continue
		}
		buckets = append(buckets, group)
	}

	plans := planRincianBpjsSections(h.rincianBpjsSections(), buckets)
	sections := make([]rincianBpjsSection, 0, len(plans))
	for _, plan := range plans {
		rows := make([]rincianBpjsRow, 0)
		for _, group := range plan.Groups {
			rows = append(rows, byGroup[group.Code]...)
		}
		if len(rows) == 0 {
			continue
		}
		sections = append(sections, rincianBpjsSection{
			Key:    plan.Key,
			Label:  plan.Label,
			Data:   rows,
			Totals: rincianBpjsTotalsOf(rows),
		})
	}

	return rincianBpjsResult{
		Sections: sections,
		Groups:   groups,
		Summary:  summary,
		Config:   h.rincianBpjsConfigPayload(f.Period.EndDate),
	}
}

func (h *handler) rincianBpjsData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rincian BPJS")
	if !ok {
		return
	}
	res := h.buildRincianBpjs(f, rincianBpjsGroupCodes(r))
	var config any
	if res.Config != nil {
		config = rincianBpjsConfigJSON(res.Config)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"period":    h.payrollPeriodPayload(f.Period, ""),
		"work_base": httpx.H{"id": f.WorkBase.ID, "code": f.WorkBase.Code, "name": f.WorkBase.Name},
		"groups":    res.Groups,
		"sections":  res.Sections,
		"summary":   res.Summary,
		"config":    config,
	})
}

func rincianBpjsConfigJSON(cfg *bpjsmodule.Config) httpx.H {
	var description any
	if cfg.Description != "" {
		description = cfg.Description
	}
	return httpx.H{
		"id":                 cfg.ID,
		"effective_date":     cfg.EffectiveDate,
		"jht_employer":       cfg.JHTEmployer,
		"jht_employee":       cfg.JHTEmployee,
		"jkk":                cfg.JKK,
		"jkm":                cfg.JKM,
		"jp_employer":        cfg.JPEmployer,
		"jp_employee":        cfg.JPEmployee,
		"kesehatan_employer": cfg.KesehatanEmployer,
		"kesehatan_employee": cfg.KesehatanEmployee,
		"max_wage_cap":       cfg.MaxWageCap,
		"description":        description,
	}
}

func (h *handler) rincianBpjsExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rincian BPJS")
	if !ok {
		return
	}
	res := h.buildRincianBpjs(f, rincianBpjsGroupCodes(r))
	totalRows := 0
	for _, sec := range res.Sections {
		totalRows += len(sec.Data)
	}
	if totalRows == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data rincian BPJS untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Rincian_BPJS_" + safeFile(f.WorkBase.Name) + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeRincianBpjsWorkbook(w, f, res, filename)
}

// parseLegacyReportSections membaca config report_configs milik modul laporan
// lama (mis. report_type "bpjs") agar section yang sudah diatur HR terbawa ke
// halaman Rincian BPJS baru.
func parseLegacyReportSections(raw string) []section {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil
	}
	labels := map[string]string{}
	if rawLabels, ok := parsed["section_labels"].(map[string]any); ok {
		for k, v := range rawLabels {
			if s, ok := v.(string); ok {
				labels[k] = s
			}
		}
	}
	out := make([]section, 0)
	switch sections := parsed["sections"].(type) {
	case []any:
		for i, item := range sections {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			key := strings.TrimSpace(anyToString(m["key"]))
			if key == "" {
				key = sectionKeyLetter(i)
			}
			label := strings.TrimSpace(anyToString(m["label"]))
			if label == "" {
				label = labels[key]
			}
			if label == "" {
				label = key
			}
			groups := toStringSlice(m["groups"])
			if len(groups) == 0 {
				groups = toStringSlice(m["codes"])
			}
			out = append(out, section{Key: key, Label: label, Groups: groups})
		}
	case map[string]any:
		keys := make([]string, 0, len(sections))
		for key := range sections {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			label := labels[key]
			if label == "" {
				label = key
			}
			out = append(out, section{Key: key, Label: label, Groups: toStringSlice(sections[key])})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return normalizeSections(out)
}

func anyToString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func sectionKeyLetter(index int) string {
	if index < 26 {
		return string(rune('A' + index))
	}
	first := index / 26
	second := index % 26
	return string(rune('A'+first-1)) + string(rune('A'+second))
}

// ───────────────────────── export workbook ─────────────────────────

type rincianBpjsRates struct {
	JHTEmployer       float64
	JKK               float64
	JKM               float64
	JPEmployer        float64
	KesehatanEmployer float64
	JHTEmployee       float64
	JPEmployee        float64
	KesehatanEmployee float64
}

func (rt rincianBpjsRates) totalEmployerTK() float64 {
	return rt.JHTEmployer + rt.JKK + rt.JKM + rt.JPEmployer
}

func (rt rincianBpjsRates) totalEmployeeTK() float64 {
	return rt.JHTEmployee + rt.JPEmployee
}

func (rt rincianBpjsRates) totalKesehatan() float64 {
	return rt.KesehatanEmployer + rt.KesehatanEmployee
}

func (h *handler) writeRincianBpjsWorkbook(w http.ResponseWriter, f *filters, res rincianBpjsResult, filename string) {
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	sheet := "Rincian BPJS"
	prepareSheetName(x, sheet)

	border := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
	sectionStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 12},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	headStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Border:    border,
	})
	rateStyle, _ := x.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 9},
		CustomNumFmt: strPtr("0.00%"),
		Alignment:    &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:       border,
	})
	cellCenter, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	cellLeft, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	cellMoney, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		NumFmt:    3,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	totalLabel, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Border:    border,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	totalMoney, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Border:    border,
		NumFmt:    3,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})

	// Baris 2: tarif BPJS yang berlaku pada periode (sama seperti template).
	rates := rincianBpjsRates{}
	if res.Config != nil {
		rates = rincianBpjsRates{
			JHTEmployer:       res.Config.JHTEmployer,
			JKK:               res.Config.JKK,
			JKM:               res.Config.JKM,
			JPEmployer:        res.Config.JPEmployer,
			KesehatanEmployer: res.Config.KesehatanEmployer,
			JHTEmployee:       res.Config.JHTEmployee,
			JPEmployee:        res.Config.JPEmployee,
			KesehatanEmployee: res.Config.KesehatanEmployee,
		}
		_ = x.SetCellValue(sheet, "N2", rates.JHTEmployer)
		_ = x.SetCellValue(sheet, "O2", rates.JKK)
		_ = x.SetCellValue(sheet, "P2", rates.JKM)
		_ = x.SetCellValue(sheet, "R2", rates.JPEmployer)
		_ = x.SetCellValue(sheet, "S2", rates.KesehatanEmployer)
		_ = x.SetCellValue(sheet, "U2", rates.JHTEmployee)
		_ = x.SetCellValue(sheet, "V2", rates.JPEmployee)
		_ = x.SetCellValue(sheet, "W2", rates.KesehatanEmployee)
		_ = x.SetCellValue(sheet, "Z2", rates.totalEmployerTK())
		_ = x.SetCellValue(sheet, "AA2", rates.totalEmployeeTK())
		_ = x.SetCellValue(sheet, "AC2", rates.totalKesehatan())
		for _, cell := range []string{"N2", "O2", "P2", "R2", "S2", "U2", "V2", "W2", "Z2", "AA2", "AC2"} {
			_ = x.SetCellStyle(sheet, cell, cell, rateStyle)
		}
	}

	rowNum := 3
	grand := rincianBpjsTotals{}
	for _, sec := range res.Sections {
		// Judul section + tanggal akhir periode (kolom I).
		_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), sec.Label)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("A%d", rowNum), sectionStyle)
		if f.Period.EndDate != "" {
			_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", rowNum), f.Period.EndDate)
		}
		_ = x.SetRowHeight(sheet, rowNum, 20)
		rowNum++

		headerTop := rowNum
		headerBottom := rowNum + 1
		for col := 1; col <= 29; col++ {
			// Kolom T, X, Y sengaja dikosongkan sebagai pemisah kolom grup
			// (sama seperti template docs/detail_bpjs.xlsx).
			if col == 20 || col == 24 || col == 25 {
				continue
			}
			cellTop := fmt.Sprintf("%s%d", colName(col), headerTop)
			cellBottom := fmt.Sprintf("%s%d", colName(col), headerBottom)
			_ = x.SetCellStyle(sheet, cellTop, cellTop, headStyle)
			_ = x.SetCellStyle(sheet, cellBottom, cellBottom, headStyle)
		}
		merged := map[string]string{
			"A": "No", "B": "ID No", "C": "NAMA", "D": "L/P",
			"E": "THN KONTRAK KARYAWAN", "F": "MASA KERJA", "G": "GAJI POKOK",
			"H": "TUNJ MASA KERJA", "I": "TUNJANGAN ", "J": "KTP",
			"K": "NOMOR KPJ BPJS TENAGAKERJA", "L": "NOMOR KARTU BPJS KESEHATAN",
			"M": "TOTAL GAJI",
		}
		for col, label := range merged {
			_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", col, headerTop), label)
			_ = x.MergeCell(sheet, fmt.Sprintf("%s%d", col, headerTop), fmt.Sprintf("%s%d", col, headerBottom))
		}
		_ = x.SetCellValue(sheet, fmt.Sprintf("N%d", headerTop), "BPJS DIBAYAR PERUSAHAAN")
		_ = x.MergeCell(sheet, fmt.Sprintf("N%d", headerTop), fmt.Sprintf("S%d", headerTop))
		_ = x.SetCellValue(sheet, fmt.Sprintf("U%d", headerTop), "BPJS DIBAYAR KARYAWAN")
		_ = x.MergeCell(sheet, fmt.Sprintf("U%d", headerTop), fmt.Sprintf("W%d", headerTop))
		_ = x.SetCellValue(sheet, fmt.Sprintf("Z%d", headerTop), "TOTAL BPJS")
		_ = x.MergeCell(sheet, fmt.Sprintf("Z%d", headerTop), fmt.Sprintf("AC%d", headerTop))

		subHeaders := map[string]string{
			"N": "BPJS TK (JHT)", "O": "BPJS TK (JKK)", "P": "BPJS TK (JKM)",
			"Q": "TOTAL (JKK JKM)", "R": "BPJS TK PENSIUN", "S": "BPJS KESEHATAN",
			"U": "BPJS TK", "V": "BPJS TK PENSIUN", "W": "BPJS KESEHATAN",
			"Z": "BPJS TK", "AA": "BPJS TK PENSIUN", "AB": "TOTAL BPJS TK",
			"AC": "BPJS KESEHATAN",
		}
		for col, label := range subHeaders {
			_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", col, headerBottom), label)
		}
		_ = x.SetRowHeight(sheet, headerTop, 22)
		_ = x.SetRowHeight(sheet, headerBottom, 32)
		rowNum += 2

		for idx, row := range sec.Data {
			writeRincianBpjsDataRow(x, sheet, rowNum, idx+1, row, cellCenter, cellLeft, cellMoney)
			rowNum++
		}

		totals := sec.Totals
		writeRincianBpjsTotalRow(x, sheet, rowNum, "TOTAL", totals, totalLabel, totalMoney)
		rowNum++

		grand.GajiPokok += totals.GajiPokok
		grand.TJMasaKerja += totals.TJMasaKerja
		grand.Tunjangan += totals.Tunjangan
		grand.TotalGaji += totals.TotalGaji
		grand.EmployerJHT += totals.EmployerJHT
		grand.EmployerJKK += totals.EmployerJKK
		grand.EmployerJKM += totals.EmployerJKM
		grand.EmployerJKKJKM += totals.EmployerJKKJKM
		grand.EmployerJP += totals.EmployerJP
		grand.EmployerKesehatan += totals.EmployerKesehatan
		grand.EmployeeJHT += totals.EmployeeJHT
		grand.EmployeeJP += totals.EmployeeJP
		grand.EmployeeKesehatan += totals.EmployeeKesehatan
		grand.TotalBPJSTKEmployer += totals.TotalBPJSTKEmployer
		grand.TotalBPJSTKEmployee += totals.TotalBPJSTKEmployee
		grand.TotalBPJSTK += totals.TotalBPJSTK
		grand.TotalBPJSKesehatan += totals.TotalBPJSKesehatan
		rowNum++ // baris kosong pemisah antar section
	}

	if len(res.Sections) > 1 {
		for _, key := range []*float64{
			&grand.GajiPokok, &grand.TJMasaKerja, &grand.Tunjangan, &grand.TotalGaji,
			&grand.EmployerJHT, &grand.EmployerJKK, &grand.EmployerJKM, &grand.EmployerJKKJKM,
			&grand.EmployerJP, &grand.EmployerKesehatan, &grand.EmployeeJHT, &grand.EmployeeJP,
			&grand.EmployeeKesehatan, &grand.TotalBPJSTKEmployer, &grand.TotalBPJSTKEmployee,
			&grand.TotalBPJSTK, &grand.TotalBPJSKesehatan,
		} {
			*key = round2(*key)
		}
		writeRincianBpjsTotalRow(x, sheet, rowNum, "TOTAL KESELURUHAN", grand, totalLabel, totalMoney)
	}

	widths := map[string]float64{
		"A": 6.14, "B": 8.29, "C": 44, "D": 5, "E": 15.57, "F": 10.71,
		"G": 15.71, "H": 15.43, "I": 14.86, "J": 19.14, "K": 18.57,
		"L": 17.71, "M": 17.43, "N": 13.57, "O": 12.5, "P": 12.5,
		"Q": 13, "R": 13.14, "S": 12.29, "T": 9, "U": 14, "V": 12.57,
		"W": 15, "X": 6, "Y": 8.14, "Z": 13.14, "AA": 13.14, "AB": 16.29,
		"AC": 14.43,
	}
	for col, width := range widths {
		_ = x.SetColWidth(sheet, col, col, width)
	}

	h.sendWorkbook(w, x, filename)
}

func writeRincianBpjsDataRow(x *excelize.File, sheet string, rowNum, no int, row rincianBpjsRow, center, left, money int) {
	setText := func(col string, value string) {
		if value != "" {
			_ = x.SetCellStr(sheet, fmt.Sprintf("%s%d", col, rowNum), value)
		}
	}
	_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), no)
	setText("B", row.EmployeeCode)
	_ = x.SetCellValue(sheet, fmt.Sprintf("C%d", rowNum), row.Name)
	_ = x.SetCellValue(sheet, fmt.Sprintf("D%d", rowNum), row.Gender)
	setText("E", row.JoinDate)
	_ = x.SetCellValue(sheet, fmt.Sprintf("F%d", rowNum), row.MasaKerja)
	_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), row.GajiPokok)
	_ = x.SetCellValue(sheet, fmt.Sprintf("H%d", rowNum), row.TJMasaKerja)
	_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", rowNum), row.Tunjangan)
	setText("J", row.NIK)
	setText("K", row.KPJTK)
	setText("L", row.KPJKS)
	_ = x.SetCellValue(sheet, fmt.Sprintf("M%d", rowNum), row.TotalGaji)
	_ = x.SetCellValue(sheet, fmt.Sprintf("N%d", rowNum), row.EmployerJHT)
	_ = x.SetCellValue(sheet, fmt.Sprintf("O%d", rowNum), row.EmployerJKK)
	_ = x.SetCellValue(sheet, fmt.Sprintf("P%d", rowNum), row.EmployerJKM)
	_ = x.SetCellValue(sheet, fmt.Sprintf("Q%d", rowNum), row.EmployerJKKJKM)
	_ = x.SetCellValue(sheet, fmt.Sprintf("R%d", rowNum), row.EmployerJP)
	_ = x.SetCellValue(sheet, fmt.Sprintf("S%d", rowNum), row.EmployerKesehatan)
	_ = x.SetCellValue(sheet, fmt.Sprintf("U%d", rowNum), row.EmployeeJHT)
	_ = x.SetCellValue(sheet, fmt.Sprintf("V%d", rowNum), row.EmployeeJP)
	_ = x.SetCellValue(sheet, fmt.Sprintf("W%d", rowNum), row.EmployeeKesehatan)
	_ = x.SetCellValue(sheet, fmt.Sprintf("Z%d", rowNum), row.TotalBPJSTKEmployer)
	_ = x.SetCellValue(sheet, fmt.Sprintf("AA%d", rowNum), row.TotalBPJSTKEmployee)
	_ = x.SetCellValue(sheet, fmt.Sprintf("AB%d", rowNum), row.TotalBPJSTK)
	_ = x.SetCellValue(sheet, fmt.Sprintf("AC%d", rowNum), row.TotalBPJSKesehatan)

	_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("B%d", rowNum), center)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("C%d", rowNum), fmt.Sprintf("C%d", rowNum), left)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("D%d", rowNum), fmt.Sprintf("F%d", rowNum), center)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("G%d", rowNum), fmt.Sprintf("I%d", rowNum), money)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("J%d", rowNum), fmt.Sprintf("L%d", rowNum), center)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("M%d", rowNum), fmt.Sprintf("S%d", rowNum), money)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("U%d", rowNum), fmt.Sprintf("W%d", rowNum), money)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("Z%d", rowNum), fmt.Sprintf("AC%d", rowNum), money)
}

func writeRincianBpjsTotalRow(x *excelize.File, sheet string, rowNum int, label string, t rincianBpjsTotals, labelStyle, moneyStyle int) {
	_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), label)
	_ = x.MergeCell(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("F%d", rowNum))
	_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("F%d", rowNum), labelStyle)

	setMoney := func(col string, value float64) {
		_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", col, rowNum), value)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("%s%d", col, rowNum), fmt.Sprintf("%s%d", col, rowNum), moneyStyle)
	}
	setMoney("G", t.GajiPokok)
	setMoney("H", t.TJMasaKerja)
	setMoney("I", t.Tunjangan)
	for _, col := range []string{"J", "K", "L"} {
		_ = x.SetCellStyle(sheet, fmt.Sprintf("%s%d", col, rowNum), fmt.Sprintf("%s%d", col, rowNum), moneyStyle)
	}
	setMoney("M", t.TotalGaji)
	setMoney("N", t.EmployerJHT)
	setMoney("O", t.EmployerJKK)
	setMoney("P", t.EmployerJKM)
	setMoney("Q", t.EmployerJKKJKM)
	setMoney("R", t.EmployerJP)
	setMoney("S", t.EmployerKesehatan)
	setMoney("U", t.EmployeeJHT)
	setMoney("V", t.EmployeeJP)
	setMoney("W", t.EmployeeKesehatan)
	setMoney("Z", t.TotalBPJSTKEmployer)
	setMoney("AA", t.TotalBPJSTKEmployee)
	setMoney("AB", t.TotalBPJSTK)
	setMoney("AC", t.TotalBPJSKesehatan)
}
