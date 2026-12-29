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
	payrollread "hris/internal/modules/payroll/readservice"
)

type rekapGajiRow struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	AccountNo  string  `json:"account_no"`
	Status     string  `json:"status"`
	Gender     string  `json:"gender"`
	Gaji       float64 `json:"gaji"`
	TotalGaji  float64 `json:"total_gaji"`
	BpjsTk     float64 `json:"bpjs_tk"`
	BpjsKs     float64 `json:"bpjs_ks"`
	UangMakan  float64 `json:"uang_makan"`
	GroupCode  string  `json:"group_code"`
	HasPayRow  bool    `json:"has_pay_record"`
}

type rekapGajiTotals struct {
	Gaji       float64 `json:"gaji"`
	TotalGaji  float64 `json:"total_gaji"`
	BpjsTk     float64 `json:"bpjs_tk"`
	BpjsKs     float64 `json:"bpjs_ks"`
	UangMakan  float64 `json:"uang_makan"`
	Employees  int     `json:"employees"`
}

func (h *handler) buildRekapGaji(f *filters) ([]rekapGajiRow, rekapGajiTotals) {
	employees := h.loadEmployees(f.Period, f.WorkBaseID)
	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}

	bpjs := map[int64]struct {
		EmployerJKK, EmployerJKM, EmployerKesehatan float64
		Found                                       bool
	}{}
	if rows, err := bpjsmodule.NewReadService(h.d.DB).ForPeriod(f.PeriodID, ids); err == nil {
		for id, r := range rows {
			bpjs[id] = struct {
				EmployerJKK, EmployerJKM, EmployerKesehatan float64
				Found                                       bool
			}{r.EmployerJKK, r.EmployerJKM, r.EmployerKesehatan, r.Found}
		}
	}

	payRecords := map[int64]float64{}
	if len(ids) > 0 {
		if rows, err := payrollread.NewReadService(h.d.DB).Records(f.PeriodID, 0, ids); err == nil {
			for id, r := range rows {
				payRecords[id] = r.GajiKotor
			}
		}
	}

	type overtimeSum struct{ Nominal, Insentif float64 }
	overtimeSums := map[int64]overtimeSum{}
	if len(ids) > 0 {
		if rows, err := attendancemodule.NewReadService(h.d.DB).OvertimeSums(f.PeriodID, ids); err == nil {
			for id, r := range rows {
				overtimeSums[id] = overtimeSum{r.Nominal, r.Insentif}
			}
		}
	}

	rules := h.loadUMGroupRules()
	stored := h.loadStoredConfig("laporan_rekap_gaji")
	var groupFilter map[string]bool
	if stored.Exists && stored.Groups != nil {
		groupFilter = map[string]bool{}
		for _, g := range stored.Groups {
			groupFilter[g] = true
		}
	}

	rows := make([]rekapGajiRow, 0, len(employees))
	totals := rekapGajiTotals{}
	for i := range employees {
		emp := &employees[i]
		if groupFilter != nil && !groupFilter[emp.GroupCode] {
			continue
		}
		gaji, hasPay := payRecords[emp.ID]
		rule := ruleForGroup(emp.GroupCode, rules)
		ov := overtimeSums[emp.ID]
		uangMakan := 0.0
		switch rule {
		case ruleJKT, ruleALLIN, ruleTKN:
			uangMakan = ov.Nominal
		case ruleSPR:
			uangMakan = ov.Insentif
		}
		bp := bpjs[emp.ID]
		bpjsTk, bpjsKs := 0.0, 0.0
		if bp.Found {
			bpjsTk = bp.EmployerJKK + bp.EmployerJKM
			bpjsKs = bp.EmployerKesehatan
		}
		gender := emp.Gender
		if gender == "" {
			gender = "-"
		}
		accountNo := emp.BankAccount
		if accountNo == "" {
			accountNo = "-"
		}
		status := emp.PTKP
		if status == "" {
			status = "-"
		}
		row := rekapGajiRow{
			ID: emp.ID, Name: emp.Name, AccountNo: accountNo, Status: status, Gender: gender,
			Gaji: round2(gaji), TotalGaji: round2(gaji + uangMakan),
			BpjsTk: round2(bpjsTk), BpjsKs: round2(bpjsKs), UangMakan: round2(uangMakan),
			GroupCode: emp.GroupCode, HasPayRow: hasPay,
		}
		rows = append(rows, row)
		totals.Gaji += row.Gaji
		totals.TotalGaji += row.TotalGaji
		totals.BpjsTk += row.BpjsTk
		totals.BpjsKs += row.BpjsKs
		totals.UangMakan += row.UangMakan
	}
	sort.SliceStable(rows, func(i, j int) bool {
		left := strings.ToUpper(rows[i].Name)
		right := strings.ToUpper(rows[j].Name)
		if left == right {
			return rows[i].ID < rows[j].ID
		}
		return left < right
	})
	totals.Gaji = round2(totals.Gaji)
	totals.TotalGaji = round2(totals.TotalGaji)
	totals.BpjsTk = round2(totals.BpjsTk)
	totals.BpjsKs = round2(totals.BpjsKs)
	totals.UangMakan = round2(totals.UangMakan)
	totals.Employees = len(rows)
	return rows, totals
}

func rekapGajiYear(p *period) int {
	if p.Year > 0 {
		return p.Year
	}
	if t, err := time.Parse("2006-01-02", p.EndDate); err == nil {
		return t.Year()
	}
	return 0
}

func (h *handler) companyName() string {
	var row struct{ Name string }
	if err := h.d.DB.Table("companies").Select("name").Order("id").Take(&row).Error; err == nil {
		return row.Name
	}
	return ""
}

func (h *handler) rekapGajiData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap gaji")
	if !ok {
		return
	}
	rows, totals := h.buildRekapGaji(f)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":        rows,
		"totals":      totals,
		"period":      h.payrollPeriodPayload(f.Period, ""),
		"work_base":   httpx.H{"id": f.WorkBase.ID, "code": f.WorkBase.Code, "name": f.WorkBase.Name},
		"company":     h.companyName(),
		"year":        rekapGajiYear(f.Period),
		"period_name": f.Period.Name,
	})
}

func (h *handler) rekapGajiExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap gaji")
	if !ok {
		return
	}
	rows, totals := h.buildRekapGaji(f)
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data rekap gaji untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Rekap_Gaji_" + safeFile(f.WorkBase.Name) + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeRekapGajiWorkbook(w, f, rows, totals, filename)
}

func (h *handler) writeRekapGajiWorkbook(w http.ResponseWriter, f *filters, rows []rekapGajiRow, totals rekapGajiTotals, filename string) {
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	h.buildRekapGajiSheet(x, "Sheet1", f, rows, totals)
	h.sendWorkbook(w, x, filename)
}

func (h *handler) buildRekapGajiSheet(x *excelize.File, sheet string, f *filters, rows []rekapGajiRow, totals rekapGajiTotals) {
	prepareSheetName(x, sheet)

	border := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
	titleStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 13},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	headStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Border:    border,
	})
	cellLeft, _ := x.NewStyle(&excelize.Style{Border: border, Alignment: &excelize.Alignment{Vertical: "center"}})
	cellCenter, _ := x.NewStyle(&excelize.Style{Border: border, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}})
	cellMoney, _ := x.NewStyle(&excelize.Style{Border: border, NumFmt: 4, Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"}})
	totalLabel, _ := x.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Border: border, Fill: excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}})
	totalMoney, _ := x.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Border: border, NumFmt: 4, Fill: excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"}})

	company := strings.ToUpper(h.companyName())
	_ = x.SetCellValue(sheet, "A1", "REKAPAN GAJI "+company)
	_ = x.MergeCell(sheet, "A1", "J1")
	_ = x.SetCellStyle(sheet, "A1", "J1", titleStyle)
	_ = x.SetCellValue(sheet, "A2", strings.ToUpper(f.WorkBase.Name))
	_ = x.MergeCell(sheet, "A2", "J2")
	_ = x.SetCellStyle(sheet, "A2", "J2", titleStyle)
	_ = x.SetCellValue(sheet, "A3", fmt.Sprintf("TAHUN %d", rekapGajiYear(f.Period)))
	_ = x.MergeCell(sheet, "A3", "J3")
	_ = x.SetCellStyle(sheet, "A3", "J3", titleStyle)

	headers := []string{
		"No", "NAMA", "ACCOUNT NO", "STATUS", "L/P",
		"GAJI\n" + strings.ToUpper(f.Period.Name), "TOTAL GAJI",
		"BPJS TK\n(JKK,JKM)", "BPJS KESEHATAN", "UM",
	}
	for i, text := range headers {
		cell := fmt.Sprintf("%s5", colName(i+1))
		_ = x.SetCellValue(sheet, cell, text)
	}
	_ = x.SetCellStyle(sheet, "A5", "J5", headStyle)
	_ = x.SetRowHeight(sheet, 5, 30)

	rowNum := 6
	for i, r := range rows {
		_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), i+1)
		_ = x.SetCellValue(sheet, fmt.Sprintf("B%d", rowNum), r.Name)
		_ = x.SetCellStr(sheet, fmt.Sprintf("C%d", rowNum), r.AccountNo)
		_ = x.SetCellValue(sheet, fmt.Sprintf("D%d", rowNum), r.Status)
		_ = x.SetCellValue(sheet, fmt.Sprintf("E%d", rowNum), r.Gender)
		_ = x.SetCellValue(sheet, fmt.Sprintf("F%d", rowNum), r.Gaji)
		_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), r.TotalGaji)
		if r.BpjsTk != 0 {
			_ = x.SetCellValue(sheet, fmt.Sprintf("H%d", rowNum), r.BpjsTk)
		}
		if r.BpjsKs != 0 {
			_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", rowNum), r.BpjsKs)
		}
		if r.UangMakan != 0 {
			_ = x.SetCellValue(sheet, fmt.Sprintf("J%d", rowNum), r.UangMakan)
		}
		_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("A%d", rowNum), cellCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("B%d", rowNum), fmt.Sprintf("B%d", rowNum), cellLeft)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("C%d", rowNum), fmt.Sprintf("C%d", rowNum), cellCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("D%d", rowNum), fmt.Sprintf("E%d", rowNum), cellCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("F%d", rowNum), fmt.Sprintf("J%d", rowNum), cellMoney)
		rowNum++
	}

	totalRow := rowNum
	_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", totalRow), "TOTAL")
	_ = x.MergeCell(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("E%d", totalRow))
	_ = x.SetCellValue(sheet, fmt.Sprintf("F%d", totalRow), totals.Gaji)
	_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", totalRow), totals.TotalGaji)
	_ = x.SetCellValue(sheet, fmt.Sprintf("H%d", totalRow), totals.BpjsTk)
	_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", totalRow), totals.BpjsKs)
	_ = x.SetCellValue(sheet, fmt.Sprintf("J%d", totalRow), totals.UangMakan)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("E%d", totalRow), totalLabel)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("F%d", totalRow), fmt.Sprintf("J%d", totalRow), totalMoney)

	widths := map[string]float64{"A": 5, "B": 25, "C": 16, "D": 10, "E": 6, "F": 16, "G": 16, "H": 20, "I": 16, "J": 14}
	for col, width := range widths {
		_ = x.SetColWidth(sheet, col, col, width)
	}
}
