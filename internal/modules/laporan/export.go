package laporan

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

var payrollHeaders = []string{
	"No", "ID No", "NAMA KARYAWAN", "L/P", "MASA KERJA", "BAGIAN", "JABATAN", "THN MSK", "STATUS",
	"PREMI", "GAJI POKOK", "TJ. MK", "HK", "L/M", "LBR JAM", "GAJI", "LEMBUR", "REVISI",
	"TUNJANGAN", "PR. HADIR", "INSENTIF", "PBLT", "TOTAL", "BPJS TK", "BPJS KES", "BPJS PEN",
	"CASH BON", "PPH", "POT BANK", "TRIMA",
}

type payrollSheetStyles struct {
	title          int
	header         int
	section        int
	sectionLeft    int
	center         int
	left           int
	money          int
	moneyCenter    int
	decimalCenter  int
	totalLabel     int
	totalMoney     int
	totalCenter    int
	totalDecimal   int
	sepCenter      int
	sepVertical    int
	sepMoney       int
	sepMoneyCenter int
	sepDecimal     int
	grand          int
}

func colName(i int) string {
	name, _ := excelize.ColumnNumberToName(i)
	return name
}

// prepareSheetName memastikan sheet dengan nama tertentu ada di workbook.
func prepareSheetName(f *excelize.File, sheet string) {
	if idx, _ := f.GetSheetIndex(sheet); idx != -1 {
		return
	}
	if idx, _ := f.GetSheetIndex("Sheet1"); idx != -1 {
		_ = f.SetSheetName("Sheet1", sheet)
		return
	}
	_, _ = f.NewSheet(sheet)
}

func strPtr(v string) *string     { return &v }
func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	default:
		return 0
	}
}

func writeWidths(f *excelize.File, sheet string, widths []float64) {
	for i, w := range widths {
		if w <= 0 {
			continue
		}
		_ = f.SetColWidth(sheet, colName(i+1), colName(i+1), w)
	}
}

func freezeAt(f *excelize.File, sheet, cell string) {
	col, row, err := excelize.CellNameToCoordinates(cell)
	if err != nil {
		return
	}
	_ = f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      col - 1,
		YSplit:      row - 1,
		TopLeftCell: cell,
		ActivePane:  "bottomRight",
	})
}

func (h *handler) sendWorkbook(w http.ResponseWriter, f *excelize.File, filename string) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	if err := f.Write(w); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat berkas Excel.")
	}
}

func payrollBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
}

func newPayrollSheetStyles(f *excelize.File) *payrollSheetStyles {
	s := &payrollSheetStyles{}
	font := func(size float64, bold bool) *excelize.Font {
		return &excelize.Font{Family: "Calibri", Size: size, Bold: bold, Color: "000000"}
	}
	baseFont := font(10, false)
	makeStyle := func(style *excelize.Style) int {
		id, _ := f.NewStyle(style)
		return id
	}
	s.title = makeStyle(&excelize.Style{
		Font:      font(14, true),
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	s.header = makeStyle(&excelize.Style{
		Font:      font(9, true),
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Border:    payrollBorders(),
	})
	s.section = makeStyle(&excelize.Style{
		Font:      font(10, true),
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Border:    payrollBorders(),
	})
	s.sectionLeft = makeStyle(&excelize.Style{
		Font:      font(10, true),
		Alignment: &excelize.Alignment{Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Border:    payrollBorders(),
	})
	s.center = makeStyle(&excelize.Style{
		Font:      baseFont,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    payrollBorders(),
	})
	s.left = makeStyle(&excelize.Style{
		Font:      baseFont,
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    payrollBorders(),
	})
	s.money = makeStyle(&excelize.Style{
		Font:      baseFont,
		NumFmt:    3,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:    payrollBorders(),
	})
	s.moneyCenter = makeStyle(&excelize.Style{
		Font:      baseFont,
		NumFmt:    3,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    payrollBorders(),
	})
	s.decimalCenter = makeStyle(&excelize.Style{
		Font:         baseFont,
		CustomNumFmt: strPtr("#,##0.0"),
		Alignment:    &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:       payrollBorders(),
	})
	totalBase := excelize.Style{
		Font:   font(10, true),
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Border: payrollBorders(),
	}
	totalLabel := totalBase
	totalLabel.Alignment = &excelize.Alignment{Horizontal: "right", Vertical: "center"}
	s.totalLabel = makeStyle(&totalLabel)
	totalMoney := totalBase
	totalMoney.NumFmt = 3
	totalMoney.Alignment = &excelize.Alignment{Horizontal: "right", Vertical: "center"}
	s.totalMoney = makeStyle(&totalMoney)
	totalCenter := totalBase
	totalCenter.NumFmt = 3
	totalCenter.Alignment = &excelize.Alignment{Horizontal: "center", Vertical: "center"}
	s.totalCenter = makeStyle(&totalCenter)
	totalDecimal := totalBase
	totalDecimal.CustomNumFmt = strPtr("#,##0.0")
	totalDecimal.Alignment = &excelize.Alignment{Horizontal: "center", Vertical: "center"}
	s.totalDecimal = makeStyle(&totalDecimal)

	sepBase := excelize.Style{
		Font:   font(11, true),
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"B4C6E7"}, Pattern: 1},
		Border: payrollBorders(),
	}
	sepCenter := sepBase
	sepCenter.Alignment = &excelize.Alignment{Horizontal: "center", Vertical: "center"}
	s.sepCenter = makeStyle(&sepCenter)
	sepVertical := sepBase
	sepVertical.Alignment = &excelize.Alignment{Vertical: "center"}
	s.sepVertical = makeStyle(&sepVertical)
	sepMoney := sepBase
	sepMoney.NumFmt = 3
	sepMoney.Alignment = &excelize.Alignment{Horizontal: "right", Vertical: "center"}
	s.sepMoney = makeStyle(&sepMoney)
	sepMoneyCenter := sepBase
	sepMoneyCenter.NumFmt = 3
	sepMoneyCenter.Alignment = &excelize.Alignment{Horizontal: "center", Vertical: "center"}
	s.sepMoneyCenter = makeStyle(&sepMoneyCenter)
	sepDecimal := sepBase
	sepDecimal.CustomNumFmt = strPtr("#,##0.0")
	sepDecimal.Alignment = &excelize.Alignment{Horizontal: "center", Vertical: "center"}
	s.sepDecimal = makeStyle(&sepDecimal)
	s.grand = makeStyle(&excelize.Style{Font: baseFont})
	return s
}

func payrollColumnStyle(col int, s *payrollSheetStyles) int {
	switch {
	case col == 3 || col == 6 || col == 7:
		return s.left
	case col == 13 || col == 22:
		return s.moneyCenter
	case col == 14 || col == 15:
		return s.decimalCenter
	case col >= 10:
		return s.money
	default:
		return s.center
	}
}

func payrollTotalColumnStyle(col int, s *payrollSheetStyles) int {
	switch {
	case col == 7:
		return s.totalLabel
	case col == 3 || col == 6:
		return s.sectionLeft
	case col < 7 || col == 8 || col == 9:
		return s.section
	case col == 13 || col == 22:
		return s.totalCenter
	case col == 14 || col == 15:
		return s.totalDecimal
	default:
		return s.totalMoney
	}
}

func payrollSeparatorColumnStyle(col int, s *payrollSheetStyles) int {
	switch {
	case col == 3 || col == 6 || col == 7:
		return s.sepVertical
	case col == 13 || col == 22:
		return s.sepMoneyCenter
	case col == 14 || col == 15:
		return s.sepDecimal
	case col >= 10:
		return s.sepMoney
	default:
		return s.sepCenter
	}
}

func payrollColumnValue(r httpx.H, col int) float64 {
	switch col {
	case 14:
		return num(r["lm_count"]) / 480
	case 15:
		return num(r["lembur_count"]) / 60
	}
	key := map[int]string{
		10: "premi", 11: "gaji_pokok", 12: "tj_masa_kerja", 13: "hari_kerja",
		16: "gaji", 17: "upah_lembur", 18: "revisi",
		19: "tunjangan", 20: "premi_hadir", 21: "insentif", 22: "pblt", 23: "total",
		24: "bpjs_tk", 25: "bpjs_ks", 26: "bpjs_pen", 27: "cashbon", 28: "pph",
		29: "pot_bank", 30: "gaji_bersih",
	}[col]
	if key == "" {
		return 0
	}
	return num(r[key])
}

func payrollCodeValue(v any) any {
	code, ok := v.(string)
	if !ok {
		return v
	}
	trimmed := strings.TrimSpace(code)
	if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return n
	}
	return code
}

func payrollMasaKerjaValue(r httpx.H) any {
	if extra, _ := r["is_extra"].(bool); extra {
		return 0
	}
	join, _ := r["join_year"].(string)
	if join == "" || join == "-" {
		return 0
	}
	return fmt.Sprintf("%d bln", int(num(r["masa_kerja"])))
}

func writePayrollDataRow(f *excelize.File, sheet string, s *payrollSheetStyles, rowNum, no int, r httpx.H, lastCol int) {
	values := make([]any, lastCol+1)
	values[1] = no
	values[2] = payrollCodeValue(r["employee_code"])
	values[3] = r["name"]
	values[4] = r["gender"]
	values[5] = payrollMasaKerjaValue(r)
	values[6] = r["department"]
	values[7] = r["position"]
	values[8] = r["join_year"]
	values[9] = r["status_ptkp"]
	for col := 10; col <= lastCol; col++ {
		v := payrollColumnValue(r, col)
		// Kolom HK (col 13) tetap ditulis 0 agar sama dengan tabel UI yang
		// menampilkan 0 untuk hari kerja kosong (mis. karyawan extra).
		if v != 0 || col == 13 {
			values[col] = round2(v)
		}
	}
	for col := 1; col <= lastCol; col++ {
		cell := fmt.Sprintf("%s%d", colName(col), rowNum)
		if values[col] != nil {
			_ = f.SetCellValue(sheet, cell, values[col])
		}
		_ = f.SetCellStyle(sheet, cell, cell, payrollColumnStyle(col, s))
	}
}

func writePayrollTotalRow(f *excelize.File, sheet string, s *payrollSheetStyles, rowNum int, label string, totals []float64, lastCol int) {
	_ = f.MergeCell(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("F%d", rowNum))
	_ = f.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), label)
	for col := 10; col <= lastCol; col++ {
		if totals[col] != 0 || col == 13 {
			_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(col), rowNum), round2(totals[col]))
		}
	}
	for col := 1; col <= lastCol; col++ {
		cell := fmt.Sprintf("%s%d", colName(col), rowNum)
		_ = f.SetCellStyle(sheet, cell, cell, payrollTotalColumnStyle(col, s))
	}
	_ = f.SetRowHeight(sheet, rowNum, 22)
}

func writePayrollSeparatorRow(f *excelize.File, sheet string, s *payrollSheetStyles, rowNum, lastCol int) {
	for col := 1; col <= lastCol; col++ {
		cell := fmt.Sprintf("%s%d", colName(col), rowNum)
		_ = f.SetCellStyle(sheet, cell, cell, payrollSeparatorColumnStyle(col, s))
	}
	_ = f.SetRowHeight(sheet, rowNum, 26)
}

func (h *handler) writePayrollDetailWorkbook(w http.ResponseWriter, rows []httpx.H, sections []section, filename string) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	h.buildPayrollDetailSheet(f, "Gaji Karyawan", rows, sections)
	h.sendWorkbook(w, f, filename)
}

func (h *handler) buildPayrollDetailSheet(f *excelize.File, sheet string, rows []httpx.H, sections []section) {
	s := newPayrollSheetStyles(f)
	prepareSheetName(f, sheet)
	_ = f.SetPageLayout(sheet, &excelize.PageLayoutOptions{
		Orientation: strPtr("landscape"),
		FitToWidth:  intPtr(1),
		FitToHeight: intPtr(1),
	})
	_ = f.SetPageMargins(sheet, &excelize.PageLayoutMarginsOptions{
		Left: floatPtr(0.7), Right: floatPtr(0.7), Top: floatPtr(0.75),
		Bottom: floatPtr(0.75), Header: floatPtr(0.3), Footer: floatPtr(0.3),
	})
	lastCol := len(payrollHeaders)

	_ = f.SetCellValue(sheet, "A1", "LAPORAN GAJI KARYAWAN")
	_ = f.MergeCell(sheet, "A1", fmt.Sprintf("%s1", colName(lastCol)))
	_ = f.SetCellStyle(sheet, "A1", fmt.Sprintf("%s1", colName(lastCol)), s.title)
	_ = f.SetRowHeight(sheet, 1, 32)

	for i, label := range payrollHeaders {
		_ = f.SetCellValue(sheet, fmt.Sprintf("%s2", colName(i+1)), label)
	}
	_ = f.SetCellStyle(sheet, "A2", fmt.Sprintf("%s2", colName(lastCol)), s.header)
	_ = f.SetRowHeight(sheet, 2, 28)

	byKey := map[string][]httpx.H{}
	for _, sec := range sections {
		byKey[sec.Key] = []httpx.H{}
	}
	for _, row := range rows {
		key := ""
		if sectionKey, ok := row["section_key"].(string); ok && sectionKey != "" {
			if _, exists := byKey[sectionKey]; exists {
				key = sectionKey
			}
		}
		if key == "" {
			groups, _ := row["groups"].([]string)
			if match := sectionForGroups(groups, sections); match != nil {
				key = match.Key
			}
		}
		if key == "" {
			continue
		}
		byKey[key] = append(byKey[key], row)
	}

	rowNum := 3
	grand := make([]float64, lastCol+1)
	created := 0
	for _, sec := range sections {
		data := byKey[sec.Key]
		if len(data) == 0 {
			continue
		}
		sectionCell := fmt.Sprintf("A%d", rowNum)
		_ = f.SetCellValue(sheet, sectionCell, fmt.Sprintf("%s (%d Karyawan)", sec.Label, len(data)))
		_ = f.MergeCell(sheet, sectionCell, fmt.Sprintf("%s%d", colName(lastCol), rowNum))
		_ = f.SetCellStyle(sheet, sectionCell, fmt.Sprintf("%s%d", colName(lastCol), rowNum), s.section)
		_ = f.SetRowHeight(sheet, rowNum, 22)
		rowNum++

		totals := make([]float64, lastCol+1)
		for i, r := range data {
			writePayrollDataRow(f, sheet, s, rowNum, i+1, r, lastCol)
			for col := 10; col <= lastCol; col++ {
				totals[col] += payrollColumnValue(r, col)
			}
			rowNum++
		}
		writePayrollTotalRow(f, sheet, s, rowNum, "TOTAL "+sec.Label, totals, lastCol)
		for col := 10; col <= lastCol; col++ {
			grand[col] += totals[col]
		}
		rowNum++
		created++
	}
	if created == 0 {
		_ = f.SetCellValue(sheet, "A3", "Tidak ada data karyawan pada section payroll.")
	}
	writePayrollSeparatorRow(f, sheet, s, rowNum, lastCol)
	rowNum++
	_ = f.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), "TOTAL KESELURUHAN")
	for col := 10; col <= lastCol; col++ {
		if grand[col] != 0 || col == 13 {
			_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(col), rowNum), round2(grand[col]))
		}
	}
	for col := 1; col <= lastCol; col++ {
		cell := fmt.Sprintf("%s%d", colName(col), rowNum)
		_ = f.SetCellStyle(sheet, cell, cell, s.grand)
	}

	widths := []float64{5, 8, 28, 5, 9, 18, 18, 14, 9, 14, 14, 10, 6, 6, 8, 14, 12, 10, 14, 12, 12, 8, 14, 12, 12, 12, 12, 10, 12, 14}
	writeWidths(f, sheet, widths)
	freezeAt(f, sheet, "C3")
}
