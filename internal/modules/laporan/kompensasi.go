package laporan

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
	employeedata "hris/internal/modules/employeedata"
)

func groupsFromRequest(r *http.Request) []string {
	q := r.URL.Query()
	raw := append([]string{}, q["groups[]"]...)
	for _, part := range q["groups"] {
		raw = append(raw, strings.Split(part, ",")...)
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func kompensasiTotals(rows []employeedata.CompensationReportRow) httpx.H {
	var gaji, raw, pembulatan, potongan, terima float64
	for _, row := range rows {
		gaji += row.GajiPokok
		raw += row.TotalRaw
		pembulatan += row.Pembulatan
		potongan += row.Potongan
		terima += row.Terima
	}
	return httpx.H{
		"gaji_pokok":  round2(gaji),
		"total_raw":   round2(raw),
		"pembulatan":  round2(pembulatan),
		"potongan":    round2(potongan),
		"terima":      round2(terima),
		"employees":   len(rows),
	}
}

func (h *handler) kompensasiData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan kompensasi")
	if !ok {
		return
	}
	groups, err := employeedata.CompensationReportGroups(h.d, f.WorkBaseID, f.PeriodID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat kelompok kompensasi.")
		return
	}
	selected := groupsFromRequest(r)
	rows, err := employeedata.CompensationReportRows(h.d, f.WorkBaseID, f.PeriodID, selected)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data kompensasi.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"groups":    groups,
		"data":      rows,
		"totals":    kompensasiTotals(rows),
		"period":    h.payrollPeriodPayload(f.Period, ""),
		"work_base": httpx.H{"id": f.WorkBase.ID, "code": f.WorkBase.Code, "name": f.WorkBase.Name},
	})
}

func (h *handler) kompensasiExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan kompensasi")
	if !ok {
		return
	}
	selected := groupsFromRequest(r)
	if len(selected) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Pilih minimal satu kelompok kompensasi untuk diekspor.")
		return
	}
	rows, err := employeedata.CompensationReportRows(h.d, f.WorkBaseID, f.PeriodID, selected)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data kompensasi.")
		return
	}
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data kompensasi untuk kelompok terpilih.")
		return
	}
	filename := "Kompensasi_" + safeFile(f.WorkBase.Name) + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeKompensasiWorkbook(w, f, rows, filename)
}

func kompDMY(v string) string {
	if strings.TrimSpace(v) == "" {
		return ""
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.Format("02-01-2006")
	}
	return v
}

func (h *handler) writeKompensasiWorkbook(w http.ResponseWriter, f *filters, rows []employeedata.CompensationReportRow, filename string) {
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	h.buildKompensasiSheet(x, "Sheet1", f, rows)
	h.sendWorkbook(w, x, filename)
}

func (h *handler) buildKompensasiSheet(x *excelize.File, sheet string, f *filters, rows []employeedata.CompensationReportRow) {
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
	cellStyle, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	centerStyle, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	moneyStyle, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		NumFmt:    3,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	totalStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	totalMoney, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Border:    border,
		NumFmt:    3,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})

	title := "KOMPENSASI " + strings.ToUpper(strings.TrimSpace(f.WorkBase.Name)) + " " + f.Period.Name
	_ = x.SetCellValue(sheet, "A1", title)
	_ = x.MergeCell(sheet, "A1", "M1")
	_ = x.SetCellStyle(sheet, "A1", "M1", titleStyle)
	_ = x.SetRowHeight(sheet, 1, 24)

	// Kelompokkan baris per comp_group dengan urutan kemunculan.
	groupOrder := []string{}
	byGroup := map[string][]employeedata.CompensationReportRow{}
	for _, row := range rows {
		if _, ok := byGroup[row.Group]; !ok {
			groupOrder = append(groupOrder, row.Group)
		}
		byGroup[row.Group] = append(byGroup[row.Group], row)
	}

	rowNum := 3
	var totalGaji, totalRaw, totalPembulatan, totalPotongan, totalTerima float64
	for _, group := range groupOrder {
		list := byGroup[group]
		headers := map[string]string{
			"A": "NO", "B": "NAMA", "C": "REKENING", "D": "BANK", "E": "CABANG",
			"F": group, "K": "PEMBULATAN", "L": "POTONGAN", "M": "TOTAL TERIMA",
		}
		for col, text := range headers {
			_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", col, rowNum), text)
		}
		_ = x.MergeCell(sheet, fmt.Sprintf("F%d", rowNum), fmt.Sprintf("J%d", rowNum))
		_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("M%d", rowNum), headStyle)
		_ = x.SetRowHeight(sheet, rowNum, 22)
		rowNum++

		for i, row := range list {
			_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), i+1)
			_ = x.SetCellValue(sheet, fmt.Sprintf("B%d", rowNum), row.Name)
			rek := row.Norek
			if rek == "" {
				rek = "-"
			}
			_ = x.SetCellStr(sheet, fmt.Sprintf("C%d", rowNum), rek)
			bank := row.Bank
			if bank == "" {
				bank = "-"
			}
			_ = x.SetCellStr(sheet, fmt.Sprintf("D%d", rowNum), bank)
			cabang := row.Cabang
			if cabang == "" {
				cabang = "-"
			}
			_ = x.SetCellStr(sheet, fmt.Sprintf("E%d", rowNum), cabang)
			_ = x.SetCellStr(sheet, fmt.Sprintf("F%d", rowNum), kompDMY(row.StartDate))
			_ = x.SetCellStr(sheet, fmt.Sprintf("G%d", rowNum), kompDMY(row.EndDate))
			_ = x.SetCellValue(sheet, fmt.Sprintf("H%d", rowNum), row.GajiPokok)
			_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", rowNum), row.Duration)
			_ = x.SetCellValue(sheet, fmt.Sprintf("J%d", rowNum), row.TotalRaw)
			_ = x.SetCellValue(sheet, fmt.Sprintf("K%d", rowNum), row.Pembulatan)
			if row.Potongan > 0 {
				_ = x.SetCellValue(sheet, fmt.Sprintf("L%d", rowNum), row.Potongan)
			}
			_ = x.SetCellValue(sheet, fmt.Sprintf("M%d", rowNum), row.Terima)

			_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("A%d", rowNum), centerStyle)
			_ = x.SetCellStyle(sheet, fmt.Sprintf("B%d", rowNum), fmt.Sprintf("B%d", rowNum), cellStyle)
			_ = x.SetCellStyle(sheet, fmt.Sprintf("C%d", rowNum), fmt.Sprintf("E%d", rowNum), centerStyle)
			_ = x.SetCellStyle(sheet, fmt.Sprintf("F%d", rowNum), fmt.Sprintf("G%d", rowNum), centerStyle)
			_ = x.SetCellStyle(sheet, fmt.Sprintf("H%d", rowNum), fmt.Sprintf("I%d", rowNum), moneyStyle)
			_ = x.SetCellStyle(sheet, fmt.Sprintf("J%d", rowNum), fmt.Sprintf("M%d", rowNum), moneyStyle)

			totalGaji += row.GajiPokok
			totalRaw += row.TotalRaw
			totalPembulatan += row.Pembulatan
			totalPotongan += row.Potongan
			totalTerima += row.Terima
			rowNum++
		}
		rowNum++ // baris kosong pemisah antar kelompok
	}

	_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), "TOTAL")
	_ = x.MergeCell(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("E%d", rowNum))
	_ = x.SetCellValue(sheet, fmt.Sprintf("H%d", rowNum), round2(totalGaji))
	_ = x.SetCellValue(sheet, fmt.Sprintf("J%d", rowNum), round2(totalRaw))
	_ = x.SetCellValue(sheet, fmt.Sprintf("K%d", rowNum), round2(totalPembulatan))
	if totalPotongan > 0 {
		_ = x.SetCellValue(sheet, fmt.Sprintf("L%d", rowNum), round2(totalPotongan))
	}
	_ = x.SetCellValue(sheet, fmt.Sprintf("M%d", rowNum), round2(totalTerima))
	_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("E%d", rowNum), totalStyle)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("F%d", rowNum), fmt.Sprintf("G%d", rowNum), totalStyle)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("H%d", rowNum), fmt.Sprintf("M%d", rowNum), totalMoney)

	widths := map[string]float64{
		"A": 5, "B": 28, "C": 16, "D": 10, "E": 14, "F": 12, "G": 12,
		"H": 14, "I": 8, "J": 14, "K": 12, "L": 12, "M": 14,
	}
	for col, width := range widths {
		_ = x.SetColWidth(sheet, col, col, width)
	}
}
