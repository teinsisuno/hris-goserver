package laporan

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
	attendancemodule "hris/internal/modules/attendance"
	bpjsmodule "hris/internal/modules/bpjs"
	employeesmodule "hris/internal/modules/employees"
	payrollread "hris/internal/modules/payroll/readservice"
	pphread "hris/internal/modules/pph/readservice"
)

const pphKompensasiReportType = "laporan_pph_kompensasi"

type pphRow struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	NIK         string  `json:"nik"`
	NIKTku      string  `json:"nik_tku"`
	Gender      string  `json:"gender"`
	StatusLabel string  `json:"status_label"`
	GroupCode   *string `json:"group_code"`
	TotalGaji   float64 `json:"total_gaji"`
	UM          float64 `json:"um"`
	BpjsTk      float64 `json:"bpjs_tk"`
	BpjsKs      float64 `json:"bpjs_ks"`
	Pph         float64 `json:"pph"`
}

type pphTotals struct {
	Count     int     `json:"count"`
	TotalGaji float64 `json:"total_gaji"`
	UM        float64 `json:"um"`
	BpjsTk    float64 `json:"bpjs_tk"`
	BpjsKs    float64 `json:"bpjs_ks"`
	Pph       float64 `json:"pph"`
}

type pphSection struct {
	Key    string    `json:"key"`
	Label  string    `json:"label"`
	Data   []pphRow  `json:"data"`
	Totals pphTotals `json:"totals"`
}

type pphKompensasiItem struct {
	ID              string  `json:"id"`
	EmployeeID      int64   `json:"employee_id"`
	Name            string  `json:"name"`
	NIK             string  `json:"nik"`
	NIKTku          string  `json:"nik_tku"`
	Gender          string  `json:"gender"`
	StatusLabel     string  `json:"status_label"`
	GroupCode       *string `json:"group_code"`
	CompGroup       string  `json:"comp_group"`
	PaidAt          string  `json:"paid_at"`
	TotalKompensasi float64 `json:"total_kompensasi"`
}

type pphKompensasiGroup struct {
	Name  string  `json:"name"`
	Label string  `json:"label"`
	Count int     `json:"count"`
	Total float64 `json:"total"`
}

type pphKompensasiResult struct {
	Sections         []pphSection
	Groups           []rincianBpjsGroup
	Pph              []pphRow
	Kompensasi       []pphKompensasiItem
	KompensasiGroups []pphKompensasiGroup
	Totals           pphTotals
}

func pphGroupCode(emp *employeeInfo) string {
	if emp.GroupCode == "" {
		return rincianBpjsUngrouped
	}
	return emp.GroupCode
}

func pphGroupCatalog(employees []employeeInfo, masters map[string]groupMaster) []rincianBpjsGroup {
	catalog := map[string]*rincianBpjsGroup{}
	order := make([]string, 0)
	ensure := func(code string) *rincianBpjsGroup {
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
		order = append(order, code)
		return bucket
	}
	for i := range employees {
		ensure(pphGroupCode(&employees[i])).Count++
	}
	out := make([]rincianBpjsGroup, 0, len(order))
	for _, code := range order {
		out = append(out, *catalog[code])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].order != out[j].order {
			return out[i].order < out[j].order
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func compGroupsFromRequest(r *http.Request) []string {
	q := r.URL.Query()
	raw := append([]string{}, q["comp_groups[]"]...)
	for _, part := range q["comp_groups"] {
		raw = append(raw, strings.Split(part, ",")...)
	}
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, name := range raw {
		name = strings.TrimSpace(name)
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func pphCompGroupSelected(names []string, group string) bool {
	for _, name := range names {
		if name == group {
			return true
		}
	}
	return false
}

func (h *handler) pphKompensasiSections() []section {
	sections, _ := h.effectiveSections("pph-kompensasi", pphKompensasiReportType)
	return sections
}

func (h *handler) loadPphValues(f *filters, ids []int64) (map[int64]float64, error) {
	out := map[int64]float64{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pphread.NewReadService(h.d.DB).ForPeriod(f.PeriodID, f.WorkBaseID, ids)
	if err != nil {
		return nil, err
	}
	for id, row := range rows {
		out[id] = row.PPhAmount
	}
	return out, nil
}

func (h *handler) buildPphKompensasi(f *filters, groupCodes, compGroups []string) (pphKompensasiResult, error) {
	employees := h.loadEmployees(f.Period, f.WorkBaseID)
	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}

	payRecords := map[int64]float64{}
	if rows, err := payrollread.NewReadService(h.d.DB).Records(f.PeriodID, 0, ids); err == nil {
		for id, r := range rows {
			payRecords[id] = r.GajiKotor
		}
	}
	bpjs := map[int64]bpjsmodule.Contribution{}
	if rows, err := bpjsmodule.NewReadService(h.d.DB).ForPeriod(f.PeriodID, ids); err == nil {
		bpjs = rows
	}
	type overtimeSum struct{ Nominal, Insentif float64 }
	overtimeSums := map[int64]overtimeSum{}
	if rows, err := attendancemodule.NewReadService(h.d.DB).OvertimeSums(f.PeriodID, ids); err == nil {
		for id, r := range rows {
			overtimeSums[id] = overtimeSum{Nominal: r.Nominal, Insentif: r.Insentif}
		}
	}
	pphByEmployee, err := h.loadPphValues(f, ids)
	if err != nil {
		return pphKompensasiResult{}, err
	}
	rules := h.loadUMGroupRules()
	masters := h.groupMasters()
	groups := pphGroupCatalog(employees, masters)

	byGroup := map[string][]pphRow{}
	groupOfEmployee := map[int64]string{}
	pphData := make([]pphRow, 0, len(employees))
	totals := pphTotals{}

	for i := range employees {
		emp := &employees[i]
		code := pphGroupCode(emp)
		if len(groupCodes) > 0 && !containsStringValue(groupCodes, code) {
			continue
		}
		rule := ruleForGroup(code, rules)
		pr, hasPay := payRecords[emp.ID]
		totalGaji := 0.0
		if hasPay {
			totalGaji = pr
		}

		bp := bpjs[emp.ID]
		bpjsTk, bpjsKs := 0.0, 0.0
		if bp.Found {
			bpjsTk = bp.EmployerJKK + bp.EmployerJKM
			bpjsKs = bp.EmployerKesehatan
		}

		ov := overtimeSums[emp.ID]
		um := 0.0
		switch rule {
		case ruleJKT, ruleALLIN, ruleTKN:
			um = ov.Nominal
		case ruleSPR:
			um = ov.Insentif
		}

		nik := emp.NIK
		if nik == "" {
			nik = "-"
		}
		nikTku := "-"
		if nik != "-" {
			nikTku = nik + "000000"
		}
		gender := "-"
		if emp.Gender == "L" || emp.Gender == "P" {
			gender = emp.Gender
		}
		status := emp.PTKP
		if status == "" {
			status = "-"
		}
		var groupCode *string
		if emp.GroupCode != "" {
			g := emp.GroupCode
			groupCode = &g
		}

		row := pphRow{
			ID: emp.ID, Name: emp.Name, NIK: nik, NIKTku: nikTku, Gender: gender,
			StatusLabel: status, GroupCode: groupCode,
			TotalGaji: round2(totalGaji), UM: round2(um),
			BpjsTk: round2(bpjsTk), BpjsKs: round2(bpjsKs),
			Pph: round2(pphByEmployee[emp.ID]),
		}
		pphData = append(pphData, row)
		byGroup[code] = append(byGroup[code], row)
		groupOfEmployee[emp.ID] = code

		totals.Count++
		totals.TotalGaji += row.TotalGaji
		totals.UM += row.UM
		totals.BpjsTk += row.BpjsTk
		totals.BpjsKs += row.BpjsKs
		totals.Pph += row.Pph
	}
	totals.TotalGaji = round2(totals.TotalGaji)
	totals.UM = round2(totals.UM)
	totals.BpjsTk = round2(totals.BpjsTk)
	totals.BpjsKs = round2(totals.BpjsKs)
	totals.Pph = round2(totals.Pph)

	buckets := make([]rincianBpjsGroup, 0, len(groups))
	for _, group := range groups {
		if len(byGroup[group.Code]) > 0 {
			buckets = append(buckets, group)
		}
	}
	plans := planRincianBpjsSections(h.pphKompensasiSections(), buckets)
	sections := make([]pphSection, 0, len(plans))
	for _, plan := range plans {
		rows := make([]pphRow, 0)
		for _, group := range plan.Groups {
			rows = append(rows, byGroup[group.Code]...)
		}
		if len(rows) == 0 {
			continue
		}
		sort.SliceStable(rows, func(a, b int) bool { return rows[a].Name < rows[b].Name })
		sectionTotals := pphTotals{Count: len(rows)}
		for _, row := range rows {
			sectionTotals.TotalGaji += row.TotalGaji
			sectionTotals.UM += row.UM
			sectionTotals.BpjsTk += row.BpjsTk
			sectionTotals.BpjsKs += row.BpjsKs
			sectionTotals.Pph += row.Pph
		}
		sectionTotals.TotalGaji = round2(sectionTotals.TotalGaji)
		sectionTotals.UM = round2(sectionTotals.UM)
		sectionTotals.BpjsTk = round2(sectionTotals.BpjsTk)
		sectionTotals.BpjsKs = round2(sectionTotals.BpjsKs)
		sectionTotals.Pph = round2(sectionTotals.Pph)
		sections = append(sections, pphSection{
			Key: plan.Key, Label: plan.Label, Data: rows, Totals: sectionTotals,
		})
	}

	sort.SliceStable(pphData, func(a, b int) bool { return pphData[a].Name < pphData[b].Name })

	kompensasi, kompensasiGroups := h.loadPphKompensasiRows(f.Period, groupOfEmployee, employees)
	if len(compGroups) > 0 {
		filtered := make([]pphKompensasiItem, 0, len(kompensasi))
		for _, row := range kompensasi {
			if pphCompGroupSelected(compGroups, row.CompGroup) {
				filtered = append(filtered, row)
			}
		}
		kompensasi = filtered
	}

	return pphKompensasiResult{
		Sections: sections, Groups: groups, Pph: pphData,
		Kompensasi: kompensasi, KompensasiGroups: kompensasiGroups, Totals: totals,
	}, nil
}

func (h *handler) loadPphKompensasiRows(p *period, groupOf map[int64]string, employees []employeeInfo) ([]pphKompensasiItem, []pphKompensasiGroup) {
	end, err := time.Parse("2006-01-02", p.EndDate)
	if err != nil {
		return []pphKompensasiItem{}, []pphKompensasiGroup{}
	}
	windowEnd := time.Date(end.Year(), end.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")

	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}
	rows, err := employeesmodule.NewReadService(h.d.DB).Compensations(ids, p.StartDate, windowEnd)
	if err != nil {
		return []pphKompensasiItem{}, []pphKompensasiGroup{}
	}

	infoByID := map[int64]*employeeInfo{}
	for i := range employees {
		infoByID[employees[i].ID] = &employees[i]
	}

	out := []pphKompensasiItem{}
	for _, r := range rows {
		code, member := groupOf[r.EmployeeID]
		if !member {
			continue
		}
		emp := infoByID[r.EmployeeID]
		if emp == nil {
			continue
		}
		nik := emp.NIK
		if nik == "" {
			nik = "-"
		}
		nikTku := "-"
		if nik != "-" {
			nikTku = nik + "000000"
		}
		gender := "-"
		if emp.Gender == "L" || emp.Gender == "P" {
			gender = emp.Gender
		}
		status := emp.PTKP
		if status == "" {
			status = "-"
		}
		var groupCode *string
		if code != "" && code != rincianBpjsUngrouped {
			g := code
			groupCode = &g
		}
		out = append(out, pphKompensasiItem{
			ID: fmt.Sprintf("%d-%s-%s", emp.ID, r.PaidAt, r.CompGroup), EmployeeID: emp.ID,
			Name: emp.Name, NIK: nik, NIKTku: nikTku, Gender: gender, StatusLabel: status,
			GroupCode: groupCode, CompGroup: r.CompGroup, PaidAt: r.PaidAt,
			TotalKompensasi: round2(r.Total),
		})
	}

	sort.SliceStable(out, func(a, b int) bool {
		if out[a].PaidAt != out[b].PaidAt {
			return out[a].PaidAt < out[b].PaidAt
		}
		if out[a].CompGroup != out[b].CompGroup {
			return out[a].CompGroup < out[b].CompGroup
		}
		return out[a].Name < out[b].Name
	})

	type groupAgg struct {
		count int
		total float64
	}
	byGroup := map[string]*groupAgg{}
	for _, row := range out {
		agg := byGroup[row.CompGroup]
		if agg == nil {
			agg = &groupAgg{}
			byGroup[row.CompGroup] = agg
		}
		agg.count++
		agg.total += row.TotalKompensasi
	}
	names := make([]string, 0, len(byGroup))
	for name := range byGroup {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i] == "" {
			return false
		}
		if names[j] == "" {
			return true
		}
		return names[i] < names[j]
	})
	groups := make([]pphKompensasiGroup, 0, len(names))
	for _, name := range names {
		agg := byGroup[name]
		label := name
		if label == "" {
			label = "Tanpa Kelompok"
		}
		groups = append(groups, pphKompensasiGroup{
			Name: name, Label: label, Count: agg.count, Total: round2(agg.total),
		})
	}
	return out, groups
}

// ───────────────────────── endpoints ─────────────────────────

func (h *handler) pphKompensasiData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap PPh & kompensasi")
	if !ok {
		return
	}
	res, err := h.buildPphKompensasi(f, rincianBpjsGroupCodes(r), compGroupsFromRequest(r))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data PPh.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"period":            h.payrollPeriodPayload(f.Period, ""),
		"work_base":         httpx.H{"id": f.WorkBase.ID, "code": f.WorkBase.Code, "name": f.WorkBase.Name},
		"groups":            res.Groups,
		"sections":          res.Sections,
		"pph":               res.Pph,
		"kompensasi":        res.Kompensasi,
		"kompensasi_groups": res.KompensasiGroups,
		"totals":            res.Totals,
		"period_name":       f.Period.Name,
		"date_start":        f.Period.StartDate,
		"date_end":          f.Period.EndDate,
	})
}

func (h *handler) pphKompensasiExportPph(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap PPh & kompensasi")
	if !ok {
		return
	}
	res, err := h.buildPphKompensasi(f, rincianBpjsGroupCodes(r), compGroupsFromRequest(r))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data PPh.")
		return
	}
	if len(res.Pph) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data PPh untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Rekap_PPH_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeRekapPphWorkbook(w, res.Pph, f.Period.Name, f.Period.StartDate, f.Period.EndDate, filename)
}

func (h *handler) pphKompensasiExportKompensasi(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap PPh & kompensasi")
	if !ok {
		return
	}
	res, err := h.buildPphKompensasi(f, rincianBpjsGroupCodes(r), compGroupsFromRequest(r))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data PPh.")
		return
	}
	rows := res.Kompensasi
	if paidDates := r.URL.Query().Get("paid_dates"); paidDates != "" {
		allowed := map[string]bool{}
		for _, part := range strings.Split(paidDates, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				allowed[part] = true
			}
		}
		if len(allowed) > 0 {
			filtered := make([]pphKompensasiItem, 0, len(rows))
			for _, row := range rows {
				if allowed[row.PaidAt] {
					filtered = append(filtered, row)
				}
			}
			rows = filtered
		}
	}
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data kompensasi untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Rekap_Kompensasi_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeRekapKompensasiWorkbook(w, rows, f.Period.Name, f.Period.StartDate, f.Period.EndDate, filename)
}

// ───────────────────────── export workbook ─────────────────────────

type pphSheetStyles struct {
	title  int
	sub    int
	header int
	money  int
	total  int
	center int
}

func pphThinBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "D1D5DB", Style: 1},
		{Type: "right", Color: "D1D5DB", Style: 1},
		{Type: "top", Color: "D1D5DB", Style: 1},
		{Type: "bottom", Color: "D1D5DB", Style: 1},
	}
}

func newPphWorkbook() (*excelize.File, *pphSheetStyles) {
	f := excelize.NewFile()
	s := &pphSheetStyles{}
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 13},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	subStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 11},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D6EAF8"}, Pattern: 1},
		Border:    pphThinBorders(),
	})
	moneyStyle, _ := f.NewStyle(&excelize.Style{
		NumFmt:    4,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:    pphThinBorders(),
	})
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Bold: true},
		NumFmt: 4,
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"E8E8E8"}, Pattern: 1},
		Border: pphThinBorders(),
	})
	centerStyle, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    pphThinBorders(),
	})
	s.title = titleStyle
	s.sub = subStyle
	s.header = headerStyle
	s.money = moneyStyle
	s.total = totalStyle
	s.center = centerStyle
	return f, s
}

func preparePphSheet(f *excelize.File, s *pphSheetStyles, name string, titles []string, lastCol int) int {
	prepareSheetName(f, name)
	_ = f.SetPageLayout(name, &excelize.PageLayoutOptions{Orientation: strPtr("landscape"), FitToWidth: intPtr(1)})

	row := 1
	for _, title := range titles {
		cell := fmt.Sprintf("A%d", row)
		_ = f.SetCellValue(name, cell, title)
		if lastCol > 1 {
			_ = f.MergeCell(name, cell, fmt.Sprintf("%s%d", colName(lastCol), row))
		}
		style := s.title
		if row > 1 {
			style = s.sub
		}
		_ = f.SetCellStyle(name, cell, fmt.Sprintf("%s%d", colName(lastCol), row), style)
		row++
	}
	return row
}

func writePphHeader(f *excelize.File, s *pphSheetStyles, sheet string, row int, headers []string) {
	for i, h := range headers {
		cell := fmt.Sprintf("%s%d", colName(i+1), row)
		_ = f.SetCellValue(sheet, cell, h)
	}
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", colName(len(headers)), row), s.header)
	_ = f.SetRowHeight(sheet, row, 32)
}

func writePphRow(f *excelize.File, s *pphSheetStyles, sheet string, row int, values []any, moneyCols map[int]bool) {
	for i, v := range values {
		cell := fmt.Sprintf("%s%d", colName(i+1), row)
		_ = f.SetCellValue(sheet, cell, v)
		if moneyCols != nil && moneyCols[i+1] {
			_ = f.SetCellStyle(sheet, cell, cell, s.money)
		}
	}
}

func addPphTotalRow(f *excelize.File, s *pphSheetStyles, sheet string, row, dataStart, dataEnd, labelSpan int, sumCols []int) {
	if labelSpan > 0 {
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "TOTAL")
		if labelSpan > 1 {
			_ = f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", colName(labelSpan), row))
		}
	}
	for _, col := range sumCols {
		letter := colName(col)
		_ = f.SetCellFormula(sheet, fmt.Sprintf("%s%d", letter, row),
			fmt.Sprintf("SUM(%s%d:%s%d)", letter, dataStart, letter, dataEnd))
	}
	last := labelSpan
	if last < 1 {
		last = 1
	}
	for _, col := range sumCols {
		if col > last {
			last = col
		}
	}
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", colName(last), row), s.total)
}

func (h *handler) writeRekapPphWorkbook(w http.ResponseWriter, rows []pphRow, periodName, start, end, filename string) {
	f, s := newPphWorkbook()
	row := preparePphSheet(f, s, "Rekap PPh", []string{
		"REKAP PPh 21", periodName + " (" + start + " s/d " + end + ")",
	}, 11)
	headers := []string{"No", "Nama", "NIK", "NIK TKU", "L/P", "Status", "Total Gaji", "UM", "BPJS TK", "BPJS KS", "PPh"}
	writePphHeader(f, s, "Rekap PPh", row, headers)
	dataStart := row + 1
	money := map[int]bool{7: true, 8: true, 9: true, 10: true, 11: true}
	for i, r := range rows {
		writePphRow(f, s, "Rekap PPh", dataStart+i, []any{
			i + 1, r.Name, r.NIK, r.NIKTku, r.Gender, r.StatusLabel,
			r.TotalGaji, r.UM, r.BpjsTk, r.BpjsKs, r.Pph,
		}, money)
	}
	if len(rows) > 0 {
		addPphTotalRow(f, s, "Rekap PPh", dataStart+len(rows), dataStart, dataStart+len(rows)-1, 6, []int{7, 8, 9, 10, 11})
	}
	writeWidths(f, "Rekap PPh", []float64{5, 28, 16, 20, 5, 8, 15, 14, 14, 14, 14})
	freezeAt(f, "Rekap PPh", fmt.Sprintf("B%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

func (h *handler) writeRekapKompensasiWorkbook(w http.ResponseWriter, rows []pphKompensasiItem, periodName, start, end, filename string) {
	f, s := newPphWorkbook()
	row := preparePphSheet(f, s, "Kompensasi", []string{
		"REKAP KOMPENSASI", periodName + " (" + start + " s/d " + end + ")",
	}, 8)
	headers := []string{"No", "Nama", "NIK", "NIK TKU", "L/P", "Status", "Tanggal Bayar", "Total Kompensasi"}
	writePphHeader(f, s, "Kompensasi", row, headers)
	dataStart := row + 1
	money := map[int]bool{8: true}
	for i, r := range rows {
		writePphRow(f, s, "Kompensasi", dataStart+i, []any{
			i + 1, r.Name, r.NIK, r.NIKTku, r.Gender, r.StatusLabel,
			r.PaidAt, r.TotalKompensasi,
		}, money)
	}
	if len(rows) > 0 {
		addPphTotalRow(f, s, "Kompensasi", dataStart+len(rows), dataStart, dataStart+len(rows)-1, 7, []int{8})
	}
	writeWidths(f, "Kompensasi", []float64{5, 28, 16, 20, 5, 8, 14, 18})
	freezeAt(f, "Kompensasi", fmt.Sprintf("B%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}
