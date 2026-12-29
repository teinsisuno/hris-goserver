package laporan

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type resumeUmStaffRow struct {
	No           int     `json:"no"`
	Bagian       string  `json:"bagian"`
	UangMakan    float64 `json:"uang_makan"`
	LemburSabtu  float64 `json:"lembur_sabtu"`
	LemburMinggu float64 `json:"lembur_minggu"`
	Revisi       float64 `json:"revisi"`
	Total        float64 `json:"total"`
}

type resumeUmStaffTotals struct {
	UangMakan    float64 `json:"uang_makan"`
	LemburSabtu  float64 `json:"lembur_sabtu"`
	LemburMinggu float64 `json:"lembur_minggu"`
	Revisi       float64 `json:"revisi"`
	Total        float64 `json:"total"`
}

type resumeUmStaffResult struct {
	Rows        []resumeUmStaffRow  `json:"rows"`
	Totals      resumeUmStaffTotals `json:"totals"`
	Company     string              `json:"company"`
	PeriodLabel string              `json:"period_label"`
	Section     string              `json:"section"`
	StaffTotal  float64             `json:"staff_total"`
	Difference  float64             `json:"difference"`
}

func indonesianMonthName(m time.Month) string {
	months := []string{
		"JANUARI", "FEBRUARI", "MARET", "APRIL", "MEI", "JUNI",
		"JULI", "AGUSTUS", "SEPTEMBER", "OKTOBER", "NOVEMBER", "DESEMBER",
	}
	if int(m) < 1 || int(m) > 12 {
		return ""
	}
	return months[int(m)-1]
}

func resumeUmStaffPeriodLabel(p *period) string {
	start, errStart := time.Parse("2006-01-02", p.StartDate)
	end, errEnd := time.Parse("2006-01-02", p.EndDate)
	if errStart != nil || errEnd != nil {
		return "RESUME UANG MAKAN & LEMBUR " + strings.ToUpper(p.Name)
	}
	startLabel := fmt.Sprintf("%d %s", start.Day(), indonesianMonthName(start.Month()))
	if start.Year() != end.Year() {
		startLabel = fmt.Sprintf("%d %s %d", start.Day(), indonesianMonthName(start.Month()), start.Year())
	}
	endLabel := fmt.Sprintf("%d %s %d", end.Day(), indonesianMonthName(end.Month()), end.Year())
	return fmt.Sprintf("RESUME UANG MAKAN & LEMBUR %s - %s", startLabel, endLabel)
}

func (h *handler) resumeUmStaffCompany() string {
	var name string
	if err := h.d.DB.Raw(`SELECT name FROM companies ORDER BY id LIMIT 1`).Scan(&name).Error; err == nil {
		return strings.TrimSpace(name)
	}
	return ""
}

func (h *handler) buildResumeUmStaff(f *filters) resumeUmStaffResult {
	res := resumeUmStaffResult{
		Rows:        []resumeUmStaffRow{},
		Company:     h.resumeUmStaffCompany(),
		PeriodLabel: resumeUmStaffPeriodLabel(f.Period),
		Section:     "A.  ALL IN",
	}

	staff := h.buildLemburStaff(f)
	byBagian := map[string]*resumeUmStaffRow{}
	order := make([]string, 0)
	for _, row := range staff.Rows {
		bagian := strings.TrimSpace(row.Bagian)
		if bagian == "" {
			bagian = "-"
		}
		item, ok := byBagian[bagian]
		if !ok {
			item = &resumeUmStaffRow{Bagian: bagian}
			byBagian[bagian] = item
			order = append(order, bagian)
		}
		item.UangMakan += row.UangMakan
		item.LemburSabtu += row.LemburSabtu
		item.LemburMinggu += row.LemburMinggu
		item.Revisi += row.Revisi
	}
	sort.SliceStable(order, func(i, j int) bool {
		return strings.ToUpper(order[i]) < strings.ToUpper(order[j])
	})

	for _, bagian := range order {
		item := byBagian[bagian]
		item.UangMakan = round2(item.UangMakan)
		item.LemburSabtu = round2(item.LemburSabtu)
		item.LemburMinggu = round2(item.LemburMinggu)
		item.Revisi = round2(item.Revisi)
		item.Total = round2(item.UangMakan + item.LemburSabtu + item.LemburMinggu + item.Revisi)
		item.No = len(res.Rows) + 1

		res.Totals.UangMakan += item.UangMakan
		res.Totals.LemburSabtu += item.LemburSabtu
		res.Totals.LemburMinggu += item.LemburMinggu
		res.Totals.Revisi += item.Revisi
		res.Totals.Total += item.Total
		res.Rows = append(res.Rows, *item)
	}
	res.Totals.UangMakan = round2(res.Totals.UangMakan)
	res.Totals.LemburSabtu = round2(res.Totals.LemburSabtu)
	res.Totals.LemburMinggu = round2(res.Totals.LemburMinggu)
	res.Totals.Revisi = round2(res.Totals.Revisi)
	res.Totals.Total = round2(res.Totals.Total)
	res.StaffTotal = staff.Totals.Total
	res.Difference = round2(res.StaffTotal - res.Totals.Total)
	return res
}

func (h *handler) resumeUmStaffData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "resume UM staff")
	if !ok {
		return
	}
	res := h.buildResumeUmStaff(f)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":         res.Rows,
		"totals":       res.Totals,
		"company":      res.Company,
		"period_label": res.PeriodLabel,
		"section":      res.Section,
		"staff_total":  res.StaffTotal,
		"difference":   res.Difference,
		"period":       h.payrollPeriodPayload(f.Period, ""),
	})
}

func (h *handler) resumeUmStaffExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "resume UM staff")
	if !ok {
		return
	}
	res := h.buildResumeUmStaff(f)
	if len(res.Rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data resume UM staff untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Resume_UM_Staff_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeResumeUmStaffWorkbook(w, res, filename)
}

func (h *handler) writeResumeUmStaffWorkbook(w http.ResponseWriter, res resumeUmStaffResult, filename string) {
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	h.buildResumeUmStaffSheet(x, "Sheet1", res)
	h.sendWorkbook(w, x, filename)
}

func (h *handler) buildResumeUmStaffSheet(x *excelize.File, sheet string, res resumeUmStaffResult) {
	prepareSheetName(x, sheet)

	border := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
	titleStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 14},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	periodStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	sectionStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Bold: true},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	headStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10},
		Border:    border,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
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
		Border:       border,
		CustomNumFmt: strPtr("#,##0"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	totalLabel, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10},
		Border:    border,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	totalMoney, _ := x.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Size: 10},
		Border:       border,
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		CustomNumFmt: strPtr("#,##0"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	checkMoney, _ := x.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Size: 10},
		Border:       border,
		CustomNumFmt: strPtr("#,##0"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})

	if res.Company != "" {
		_ = x.SetCellValue(sheet, "A1", res.Company)
		_ = x.MergeCell(sheet, "A1", "G1")
		_ = x.SetCellStyle(sheet, "A1", "G1", titleStyle)
	}
	_ = x.SetCellValue(sheet, "A3", res.PeriodLabel)
	_ = x.MergeCell(sheet, "A3", "G3")
	_ = x.SetCellStyle(sheet, "A3", "G3", periodStyle)
	_ = x.SetCellValue(sheet, "A6", res.Section)
	_ = x.MergeCell(sheet, "A6", "G6")
	_ = x.SetCellStyle(sheet, "A6", "G6", sectionStyle)

	_ = x.SetCellValue(sheet, "A7", "No")
	_ = x.SetCellValue(sheet, "B7", "BAGIAN")
	_ = x.SetCellValue(sheet, "C7", "UANG MAKAN")
	_ = x.SetCellValue(sheet, "D7", "LEMBUR SABTU/TANGGAL MERAH")
	_ = x.SetCellValue(sheet, "E7", "LEMBUR MINGGU")
	_ = x.SetCellValue(sheet, "F7", "REVISI")
	_ = x.SetCellValue(sheet, "G7", "TOTAL")
	for _, col := range []string{"A", "B", "C", "D", "E", "F", "G"} {
		_ = x.MergeCell(sheet, col+"7", col+"8")
	}
	_ = x.SetCellStyle(sheet, "A7", "G8", headStyle)

	rowNum := 9
	for _, row := range res.Rows {
		_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), row.No)
		_ = x.SetCellValue(sheet, fmt.Sprintf("B%d", rowNum), row.Bagian)
		_ = x.SetCellValue(sheet, fmt.Sprintf("C%d", rowNum), row.UangMakan)
		_ = x.SetCellValue(sheet, fmt.Sprintf("D%d", rowNum), row.LemburSabtu)
		_ = x.SetCellValue(sheet, fmt.Sprintf("E%d", rowNum), row.LemburMinggu)
		_ = x.SetCellValue(sheet, fmt.Sprintf("F%d", rowNum), row.Revisi)
		_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), row.Total)

		_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("A%d", rowNum), cellCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("B%d", rowNum), fmt.Sprintf("B%d", rowNum), cellLeft)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("C%d", rowNum), fmt.Sprintf("G%d", rowNum), cellMoney)
		rowNum++
	}

	totals := res.Totals
	totalRow := rowNum
	_ = x.SetCellValue(sheet, fmt.Sprintf("B%d", totalRow), "TOTAL BULANAN")
	_ = x.MergeCell(sheet, fmt.Sprintf("B%d", totalRow), fmt.Sprintf("B%d", totalRow+1))
	_ = x.SetCellValue(sheet, fmt.Sprintf("C%d", totalRow), totals.UangMakan)
	_ = x.SetCellValue(sheet, fmt.Sprintf("D%d", totalRow), totals.LemburSabtu)
	_ = x.SetCellValue(sheet, fmt.Sprintf("E%d", totalRow), totals.LemburMinggu)
	_ = x.SetCellValue(sheet, fmt.Sprintf("F%d", totalRow), totals.Revisi)
	_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", totalRow), totals.Total)

	_ = x.SetCellStyle(sheet, fmt.Sprintf("B%d", totalRow), fmt.Sprintf("B%d", totalRow+1), totalLabel)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("C%d", totalRow), fmt.Sprintf("G%d", totalRow), totalMoney)

	_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", totalRow+1), res.StaffTotal)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("G%d", totalRow+1), fmt.Sprintf("G%d", totalRow+1), checkMoney)
	_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", totalRow+2), res.Difference)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("G%d", totalRow+2), fmt.Sprintf("G%d", totalRow+2), checkMoney)

	_ = x.SetColWidth(sheet, "A", "A", 5.6)
	_ = x.SetColWidth(sheet, "B", "B", 36.4)
	_ = x.SetColWidth(sheet, "C", "C", 16.3)
	_ = x.SetColWidth(sheet, "D", "D", 19.1)
	_ = x.SetColWidth(sheet, "E", "E", 18.1)
	_ = x.SetColWidth(sheet, "F", "F", 16.4)
	_ = x.SetColWidth(sheet, "G", "G", 18.1)
}
