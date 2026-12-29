package reports

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type sheetStyles struct {
	title  int
	sub    int
	header int
	money  int
	total  int
	center int
}

func newWorkbook() (*excelize.File, *sheetStyles) {
	f := excelize.NewFile()
	s := &sheetStyles{}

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
		Border:    thinBorders(),
	})
	moneyStyle, _ := f.NewStyle(&excelize.Style{
		NumFmt:    4, // #,##0
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:    thinBorders(),
	})
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Bold: true},
		NumFmt: 4,
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"E8E8E8"}, Pattern: 1},
		Border: thinBorders(),
	})
	centerStyle, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorders(),
	})

	s.title = titleStyle
	s.sub = subStyle
	s.header = headerStyle
	s.money = moneyStyle
	s.total = totalStyle
	s.center = centerStyle
	return f, s
}

func thinBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "D1D5DB", Style: 1},
		{Type: "right", Color: "D1D5DB", Style: 1},
		{Type: "top", Color: "D1D5DB", Style: 1},
		{Type: "bottom", Color: "D1D5DB", Style: 1},
	}
}

func colName(i int) string {
	name, _ := excelize.ColumnNumberToName(i)
	return name
}

// prepareSheet creates (or renames the default) sheet and writes the title block.
// Returns the row number where the header should be written.
func prepareSheet(f *excelize.File, s *sheetStyles, name string, titles []string, lastCol int) int {
	if name != "Sheet1" {
		if idx, _ := f.GetSheetIndex(name); idx == -1 {
			_, _ = f.NewSheet(name)
		}
	} else {
		_ = f.SetSheetName("Sheet1", name)
	}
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

func writeHeader(f *excelize.File, s *sheetStyles, sheet string, row int, headers []string) {
	for i, h := range headers {
		cell := fmt.Sprintf("%s%d", colName(i+1), row)
		_ = f.SetCellValue(sheet, cell, h)
	}
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", colName(len(headers)), row), s.header)
	_ = f.SetRowHeight(sheet, row, 32)
}

func writeRow(f *excelize.File, s *sheetStyles, sheet string, row int, values []any, moneyCols map[int]bool) {
	for i, v := range values {
		cell := fmt.Sprintf("%s%d", colName(i+1), row)
		_ = f.SetCellValue(sheet, cell, v)
		if moneyCols != nil && moneyCols[i+1] {
			_ = f.SetCellStyle(sheet, cell, cell, s.money)
		}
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

func addTotalRow(f *excelize.File, s *sheetStyles, sheet string, row, dataStart, dataEnd int, labelSpan int, sumCols []int) {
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
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", colName(maxInt(append(sumCols, labelSpan, 1))), row), s.total)
}

func maxInt(vals []int) int {
	max := 0
	for _, v := range vals {
		if v > max {
			max = v
		}
	}
	return max
}

func (h *handler) sendWorkbook(w http.ResponseWriter, f *excelize.File, filename string) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	if err := f.Write(w); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat berkas Excel.")
	}
}

func strPtr(v string) *string     { return &v }
func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }

// freezeAt freezes rows/columns above and to the left of cell.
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

// ───────────────────────── lembur & uang makan ─────────────────────────

func (h *handler) writeDetailWorkbook(w http.ResponseWriter, sections []httpx.H, dates []string, periodLabel, workBaseName, filename string) {
	f, s := newWorkbook()
	for idx, section := range sections {
		label, _ := section["label"].(string)
		sheet := "Rincian " + sectionLetter(idx)
		lastCol := 7 + len(dates)*6
		row := prepareSheet(f, s, sheet,
			[]string{"RINCIAN GAJI & LEMBUR", label, periodLabel + " — " + workBaseName}, lastCol)

		// date group headers
		headers := []string{"No", "Nama", "Jabatan", "L/P", "Tj. MK", "Tunjangan", "Upah Lbr/Jam"}
		for _, d := range dates {
			t := parseDate(d)
			for _, h := range []string{dayNameID(t) + " " + t.Format("02/01"), "", "", "", "", ""} {
				headers = append(headers, h)
			}
		}
		writeHeader(f, s, sheet, row, headers)
		for i := range dates {
			start := 8 + i*6
			_ = f.MergeCell(sheet, fmt.Sprintf("%s%d", colName(start), row), fmt.Sprintf("%s%d", colName(start+5), row))
		}
		sub := make([]string, 7)
		for range dates {
			sub = append(sub, "Kode", "H/A", "Upah/Hari", "L/M", "Lbr", "Nominal")
		}
		writeHeader(f, s, sheet, row+1, sub)

		data, _ := section["data"].([]httpx.H)
		money := map[int]bool{5: true, 6: true, 7: true}
		for i := range dates {
			money[8+i*6+2] = true
			money[8+i*6+5] = true
		}
		dataStart := row + 2
		for i, emp := range data {
			values := []any{
				i + 1, emp["name"], emp["jabatan"], emp["gender"],
				emp["tj_mk"], emp["tunjangan"], emp["upah_lembur_per_jam"],
			}
			days, _ := emp["days"].(map[string]httpx.H)
			for _, d := range dates {
				day, ok := days[d]
				if !ok {
					values = append(values, "", "", "", "", "", "")
					continue
				}
				values = append(values,
					day["kode"], day["ha"], day["upah_per_hari"],
					day["lm"], day["lembur"], day["nominal"])
			}
			writeRow(f, s, sheet, dataStart+i, values, money)
		}
		if len(data) > 0 {
			addTotalRow(f, s, sheet, dataStart+len(data), dataStart, dataStart+len(data)-1, 3, []int{5, 6, 7})
		}
		widths := []float64{5, 26, 20, 5, 12, 12, 14}
		for range dates {
			widths = append(widths, 5, 5, 12, 6, 6, 12)
		}
		writeWidths(f, sheet, widths)
		freezeAt(f, sheet, fmt.Sprintf("B%d", dataStart))
	}
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

func (h *handler) writeResumeWorkbook(w http.ResponseWriter, sections []httpx.H, dates []string, periodLabel, workBaseName, filename string) {
	f, s := newWorkbook()
	for idx, section := range sections {
		label, _ := section["label"].(string)
		sheet := "Resume " + sectionLetter(idx)
		lastCol := 4 + len(dates)*3 + 3
		row := prepareSheet(f, s, sheet, []string{"RESUME LEMBUR & UANG MAKAN", label, periodLabel + " — " + workBaseName}, lastCol)

		headers := []string{"No", "Bagian", "L", "P"}
		for _, d := range dates {
			t := parseDate(d)
			headers = append(headers, dayNameID(t)+" "+t.Format("02/01"), "", "")
		}
		headers = append(headers, "Total Hari Kerja", "Total Overtime", "Total Terima")
		writeHeader(f, s, sheet, row, headers)
		for i := range dates {
			start := 5 + i*3
			_ = f.MergeCell(sheet, fmt.Sprintf("%s%d", colName(start), row), fmt.Sprintf("%s%d", colName(start+2), row))
		}
		sub := []string{"", "", "", ""}
		for range dates {
			sub = append(sub, "Hari Kerja", "Overtime", "Uang Makan")
		}
		sub = append(sub, "", "", "")
		writeHeader(f, s, sheet, row+1, sub)

		data, _ := section["data"].([]httpx.H)
		money := map[int]bool{}
		for i := range dates {
			money[5+i*3] = true
			money[5+i*3+1] = true
			money[5+i*3+2] = true
		}
		last := lastCol
		money[last-2] = true
		money[last-1] = true
		money[last] = true
		dataStart := row + 2
		for i, item := range data {
			values := []any{i + 1, item["bagian"], item["l"], item["p"]}
			days, _ := item["days"].(map[string]httpx.H)
			for _, d := range dates {
				day := days[d]
				values = append(values, day["hari_kerja"], day["overtime"], day["uang_makan"])
			}
			values = append(values, item["total_hari_kerja"], item["total_overtime"], item["total_terima"])
			writeRow(f, s, sheet, dataStart+i, values, money)
		}
		if len(data) > 0 {
			sumCols := []int{}
			for i := range dates {
				sumCols = append(sumCols, 5+i*3, 5+i*3+1, 5+i*3+2)
			}
			sumCols = append(sumCols, last-2, last-1, last)
			addTotalRow(f, s, sheet, dataStart+len(data), dataStart, dataStart+len(data)-1, 2, sumCols)
		}
		widths := []float64{5, 26, 5, 5}
		for range dates {
			widths = append(widths, 11, 11, 11)
		}
		widths = append(widths, 14, 14, 15)
		writeWidths(f, sheet, widths)
		freezeAt(f, sheet, fmt.Sprintf("C%d", dataStart))
	}
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

// ───────────────────────── rekap gaji ─────────────────────────

func (h *handler) writeRekapGajiWorkbook(w http.ResponseWriter, rows []httpx.H, periodName, dateStart, filename string) {
	f, s := newWorkbook()
	year := ""
	if len(dateStart) >= 4 {
		year = dateStart[:4]
	}
	row := prepareSheet(f, s, "Rekap Gaji",
		[]string{"REKAPAN GAJI", "KARANGJATI-PRODUKSI", "TAHUN " + year}, 10)
	headers := []string{"No", "NAMA", "ACCOUNT NO", "STATUS", "L/P",
		"GAJI\n" + strings.ToUpper(periodName), "TOTAL GAJI", "BPJS TK\n(JKK,JKM)", "BPJS KESEHATAN", "UM"}
	writeHeader(f, s, "Rekap Gaji", row, headers)
	dataStart := row + 1
	money := map[int]bool{6: true, 7: true, 8: true, 9: true, 10: true}
	for i, r := range rows {
		writeRow(f, s, "Rekap Gaji", dataStart+i, []any{
			i + 1, r["name"], r["account_no"], r["status_label"], r["gender"],
			r["gaji"], r["total_gaji"], r["bpjs_tk"], r["bpjs_ks"], r["uang_makan"],
		}, money)
	}
	if len(rows) > 0 {
		addTotalRow(f, s, "Rekap Gaji", dataStart+len(rows)+1, dataStart, dataStart+len(rows)-1, 5, []int{6, 7, 8, 9, 10})
	}
	writeWidths(f, "Rekap Gaji", []float64{5, 26, 18, 10, 6, 16, 16, 20, 16, 14})
	freezeAt(f, "Rekap Gaji", fmt.Sprintf("B%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

// ───────────────────────── rekap kerja ─────────────────────────

func (h *handler) writeRekapKerjaWorkbook(w http.ResponseWriter, sections, umSections []httpx.H, periodName, start, end, filename string) {
	f, s := newWorkbook()
	row := prepareSheet(f, s, "Gaji & Lembur",
		[]string{"REKAP KERJA — GAJI, LEMBUR & BPJS", periodName + " (" + start + " s/d " + end + ")"}, 9)
	headers := []string{"No", "Bagian", "Jml", "Gaji", "Lembur", "Total", "BPJS TK", "BPJS KS", "BPJS"}
	writeHeader(f, s, "Gaji & Lembur", row, headers)
	dataStart := row + 1
	money := map[int]bool{4: true, 5: true, 6: true, 7: true, 8: true, 9: true}
	n := 0
	for _, section := range sections {
		label, _ := section["label"].(string)
		_ = f.SetCellValue("Gaji & Lembur", fmt.Sprintf("A%d", dataStart+n), label)
		_ = f.MergeCell("Gaji & Lembur", fmt.Sprintf("A%d", dataStart+n), fmt.Sprintf("I%d", dataStart+n))
		_ = f.SetCellStyle("Gaji & Lembur", fmt.Sprintf("A%d", dataStart+n), fmt.Sprintf("I%d", dataStart+n), s.sub)
		n++
		data, _ := section["data"].([]httpx.H)
		for _, r := range data {
			writeRow(f, s, "Gaji & Lembur", dataStart+n, []any{
				n, r["bagian"], r["jml"], r["gaji"], r["lembur"], r["total"],
				r["bpjs_tk"], r["bpjs_ks"], r["bpjs"],
			}, money)
			n++
		}
	}
	if n > 0 {
		addTotalRow(f, s, "Gaji & Lembur", dataStart+n, dataStart, dataStart+n-1, 3, []int{4, 5, 6, 7, 8, 9})
	}
	writeWidths(f, "Gaji & Lembur", []float64{5, 30, 6, 15, 15, 16, 14, 14, 14})
	freezeAt(f, "Gaji & Lembur", fmt.Sprintf("B%d", dataStart))

	// Only create the uang-makan sheet when it has rows (old export wrote an
	// empty sheet — that was the "empty sheet" bug).
	if len(umSections) > 0 {
		row = prepareSheet(f, s, "Uang Makan",
			[]string{"REKAP KERJA — UANG MAKAN", periodName + " (" + start + " s/d " + end + ")"}, 8)
		headers = []string{"No", "Bagian", "Jml", "Uang Makan", "Lembur Sabtu", "Lembur Minggu", "Insentif", "Total"}
		writeHeader(f, s, "Uang Makan", row, headers)
		dataStart = row + 1
		money = map[int]bool{4: true, 5: true, 6: true, 7: true, 8: true}
		n = 0
		for _, section := range umSections {
			label, _ := section["label"].(string)
			_ = f.SetCellValue("Uang Makan", fmt.Sprintf("A%d", dataStart+n), label)
			_ = f.MergeCell("Uang Makan", fmt.Sprintf("A%d", dataStart+n), fmt.Sprintf("H%d", dataStart+n))
			_ = f.SetCellStyle("Uang Makan", fmt.Sprintf("A%d", dataStart+n), fmt.Sprintf("H%d", dataStart+n), s.sub)
			n++
			data, _ := section["data"].([]httpx.H)
			for _, r := range data {
				writeRow(f, s, "Uang Makan", dataStart+n, []any{
					n, r["bagian"], r["jml"], r["uang_makan"], r["lembur_sabtu"],
					r["lembur_minggu"], r["insentif"], r["total"],
				}, money)
				n++
			}
		}
		if n > 0 {
			addTotalRow(f, s, "Uang Makan", dataStart+n, dataStart, dataStart+n-1, 3, []int{4, 5, 6, 7, 8})
		}
		writeWidths(f, "Uang Makan", []float64{5, 30, 6, 15, 15, 15, 15, 16})
		freezeAt(f, "Uang Makan", fmt.Sprintf("B%d", dataStart))
	}
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

// ───────────────────────── PPh & kompensasi ─────────────────────────

func (h *handler) writeRekapPphWorkbook(w http.ResponseWriter, rows []httpx.H, periodName, start, end, filename string) {
	f, s := newWorkbook()
	row := prepareSheet(f, s, "Rekap PPh", []string{"REKAP PPh 21", periodName + " (" + start + " s/d " + end + ")"}, 11)
	headers := []string{"No", "Nama", "NIK", "NIK TKU", "L/P", "Status", "Total Gaji", "UM", "BPJS TK", "BPJS KS", "PPh"}
	writeHeader(f, s, "Rekap PPh", row, headers)
	dataStart := row + 1
	money := map[int]bool{7: true, 8: true, 9: true, 10: true, 11: true}
	for i, r := range rows {
		writeRow(f, s, "Rekap PPh", dataStart+i, []any{
			i + 1, r["name"], r["nik"], r["nik_tku"], r["gender"], r["status_label"],
			r["total_gaji"], r["um"], r["bpjs_tk"], r["bpjs_ks"], r["pph"],
		}, money)
	}
	if len(rows) > 0 {
		addTotalRow(f, s, "Rekap PPh", dataStart+len(rows), dataStart, dataStart+len(rows)-1, 6, []int{7, 8, 9, 10, 11})
	}
	writeWidths(f, "Rekap PPh", []float64{5, 28, 16, 20, 5, 8, 15, 14, 14, 14, 14})
	freezeAt(f, "Rekap PPh", fmt.Sprintf("B%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

func (h *handler) writeRekapKompensasiWorkbook(w http.ResponseWriter, rows []httpx.H, periodName, start, end, filename string) {
	f, s := newWorkbook()
	row := prepareSheet(f, s, "Kompensasi", []string{"REKAP KOMPENSASI", periodName + " (" + start + " s/d " + end + ")"}, 8)
	headers := []string{"No", "Nama", "NIK", "NIK TKU", "L/P", "Status", "Tanggal Bayar", "Total Kompensasi"}
	writeHeader(f, s, "Kompensasi", row, headers)
	dataStart := row + 1
	money := map[int]bool{8: true}
	for i, r := range rows {
		writeRow(f, s, "Kompensasi", dataStart+i, []any{
			i + 1, r["name"], r["nik"], r["nik_tku"], r["gender"], r["status_label"],
			r["paid_at"], r["total_kompensasi"],
		}, money)
	}
	if len(rows) > 0 {
		addTotalRow(f, s, "Kompensasi", dataStart+len(rows), dataStart, dataStart+len(rows)-1, 7, []int{8})
	}
	writeWidths(f, "Kompensasi", []float64{5, 28, 16, 20, 5, 8, 14, 18})
	freezeAt(f, "Kompensasi", fmt.Sprintf("B%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

// ───────────────────────── kehadiran ─────────────────────────

func (h *handler) writeKehadiranWorkbook(w http.ResponseWriter, sections []httpx.H, dates []httpx.H, periodName, filename string) {
	f, s := newWorkbook()
	for idx, section := range sections {
		label, _ := section["label"].(string)
		sheet := "Kehadiran " + sectionLetter(idx)
		showInsentif, _ := section["show_insentif"].(bool)
		showJam := true
		if value, ok := section["show_jam"].(bool); ok {
			showJam = value
		}
		perDay := 1
		if showJam {
			perDay++
		}
		if showInsentif {
			perDay++
		}
		tailCount := 2
		if showJam {
			tailCount++
		}
		lastCol := 3 + len(dates)*perDay + tailCount
		row := prepareSheet(f, s, sheet, []string{"LAPORAN KEHADIRAN", label, periodName}, lastCol)

		headers := []string{"No", "Kode", "Nama"}
		for _, d := range dates {
			dayName, _ := d["day_name"].(string)
			dayNum, _ := d["day"].(string)
			headers = append(headers, dayName+" "+dayNum)
			for col := 1; col < perDay; col++ {
				headers = append(headers, "")
			}
		}
		if showJam {
			headers = append(headers, "Total Jam")
		}
		headers = append(headers, "Total UM", "Total Insentif")
		writeHeader(f, s, sheet, row, headers)
		for i := range dates {
			start := 4 + i*perDay
			_ = f.MergeCell(sheet, fmt.Sprintf("%s%d", colName(start), row), fmt.Sprintf("%s%d", colName(start+perDay-1), row))
		}
		sub := []string{"", "", ""}
		for range dates {
			sub = append(sub, "Status")
			if showJam {
				sub = append(sub, "Jam")
			}
			if showInsentif {
				sub = append(sub, "Uang Makan")
			}
		}
		for col := 0; col < tailCount; col++ {
			sub = append(sub, "")
		}
		writeHeader(f, s, sheet, row+1, sub)

		data, _ := section["data"].([]httpx.H)
		dataStart := row + 2
		money := map[int]bool{}
		for col := lastCol - tailCount + 1; col <= lastCol; col++ {
			money[col] = true
		}
		for i, emp := range data {
			values := []any{i + 1, emp["employee_code"], emp["name"]}
			attendance, _ := emp["attendance"].(map[string]httpx.H)
			for _, d := range dates {
				date, _ := d["date"].(string)
				cell := attendance[date]
				values = append(values, cell["status"])
				if showJam {
					values = append(values, cell["jam"])
				}
				if showInsentif {
					values = append(values, cell["uang_makan"])
				}
			}
			if showJam {
				values = append(values, emp["total_jam"])
			}
			values = append(values, emp["total_uang_makan"], emp["total_insentif"])
			writeRow(f, s, sheet, dataStart+i, values, money)
		}
		if len(data) > 0 {
			sumCols := []int{}
			for col := lastCol - tailCount + 1; col <= lastCol; col++ {
				sumCols = append(sumCols, col)
			}
			addTotalRow(f, s, sheet, dataStart+len(data), dataStart, dataStart+len(data)-1, 2, sumCols)
		}
		widths := []float64{5, 12, 26}
		for range dates {
			widths = append(widths, 7)
			if showJam {
				widths = append(widths, 6)
			}
			if showInsentif {
				widths = append(widths, 10)
			}
		}
		if showJam {
			widths = append(widths, 10)
		}
		widths = append(widths, 12, 12)
		writeWidths(f, sheet, widths)
		freezeAt(f, sheet, fmt.Sprintf("D%d", dataStart))
	}
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

// ───────────────────────── BPJS ─────────────────────────

func (h *handler) writeBpjsWorkbook(w http.ResponseWriter, rows []httpx.H, periodName, filename string) {
	f, s := newWorkbook()
	row := prepareSheet(f, s, "Laporan BPJS", []string{"LAPORAN BPJS", periodName}, 23)
	headers := []string{
		"No", "NIP", "Nama", "Group", "Tahun Masuk", "Masa Kerja",
		"Gaji Pokok", "Tj. MK", "Tunjangan", "Dasar Upah",
		"KPJ TK", "KPJ KS",
		"JHT (Prsh)", "JKK", "JKM", "JP (Prsh)", "KES (Prsh)",
		"JHT (Kry)", "JP (Kry)", "KES (Kry)",
		"Total TK", "Total KES", "Grand Total",
	}
	writeHeader(f, s, "Laporan BPJS", row, headers)
	dataStart := row + 1
	money := map[int]bool{}
	for i := 7; i <= 23; i++ {
		money[i] = true
	}
	for i, r := range rows {
		writeRow(f, s, "Laporan BPJS", dataStart+i, []any{
			i + 1, r["nip"], r["name"], r["section"], r["join_year"], r["masa_kerja"],
			r["gaji_pokok"], r["tj_masa_kerja"], r["tunjangan"], r["bpjs_base_salary"],
			r["kpj_tk"], r["kpj_ks"],
			r["employer_jht"], r["employer_jkk"], r["employer_jkm"], r["employer_jp"], r["employer_kesehatan"],
			r["employee_jht"], r["employee_jp"], r["employee_kesehatan"],
			r["total_bpjs_tk"], r["total_bpjs_kes"], r["grand_total"],
		}, money)
	}
	if len(rows) > 0 {
		addTotalRow(f, s, "Laporan BPJS", dataStart+len(rows), dataStart, dataStart+len(rows)-1, 6, []int{7, 8, 9, 10, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23})
	}
	widths := []float64{5, 12, 26, 20, 8, 8, 14, 12, 12, 14, 14, 14, 12, 12, 12, 12, 12, 12, 12, 12, 14, 14, 15}
	writeWidths(f, "Laporan BPJS", widths)
	freezeAt(f, "Laporan BPJS", fmt.Sprintf("D%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

// ───────────────────────── payroll ─────────────────────────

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
		NumFmt:    3, // #,##0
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
	// pay_records stores LM as minutes (480 menit = 1 hari) and overtime as
	// minutes; both are shown in days/hours like the Gaji Karyawan sheet.
	switch col {
	case 14:
		return num(r["lm"]) / 480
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
		if v := payrollColumnValue(r, col); v != 0 {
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
		if totals[col] != 0 {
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

func (h *handler) writePayrollDetailWorkbook(w http.ResponseWriter, rows []httpx.H, sections []payrollSection, filename string) {
	f, _ := newWorkbook()
	s := newPayrollSheetStyles(f)
	const sheet = "Gaji Karyawan"
	_ = f.SetSheetName("Sheet1", sheet)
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
	for _, section := range sections {
		byKey[section.Key] = []httpx.H{}
	}
	for _, row := range rows {
		groups, _ := row["groups"].([]string)
		match := sectionForGroups(groups, sections)
		if match == nil {
			continue
		}
		byKey[match.Key] = append(byKey[match.Key], row)
	}

	rowNum := 3
	grand := make([]float64, lastCol+1)
	created := 0
	for _, section := range sections {
		data := byKey[section.Key]
		if len(data) == 0 {
			continue
		}
		sectionCell := fmt.Sprintf("A%d", rowNum)
		_ = f.SetCellValue(sheet, sectionCell, fmt.Sprintf("%s (%d Karyawan)", section.Label, len(data)))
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
		writePayrollTotalRow(f, sheet, s, rowNum, "TOTAL "+section.Label, totals, lastCol)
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
	rowNum++ // baris kosong sebelum total keseluruhan
	_ = f.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), "TOTAL KESELURUHAN")
	for col := 10; col <= lastCol; col++ {
		if grand[col] != 0 {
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
	h.sendWorkbook(w, f, filename)
}

// PayrollExportSection describes one section of the professional payroll
// workbook so other modules can reuse the same layout.
type PayrollExportSection struct {
	Key   string
	Label string
	Codes []string
}

// WritePayrollDetailWorkbookReport writes the professional payroll report
// workbook (same layout as the Laporan Payroll export).
func WritePayrollDetailWorkbookReport(w http.ResponseWriter, rows []httpx.H, sections []PayrollExportSection, filename string) {
	secs := make([]payrollSection, 0, len(sections))
	for _, sec := range sections {
		secs = append(secs, payrollSection{Key: sec.Key, Label: sec.Label, Codes: sec.Codes})
	}
	(&handler{}).writePayrollDetailWorkbook(w, rows, secs, filename)
}

var resumeHeaders = []string{
	"No", "Bagian", "L", "P", "Total", "Gaji", "Lembur", "Revisi", "Tj. MK",
	"Tunjangan", "Premi Hadir", "PBLT", "Total", "Lembur", "Total + Lembur",
	"BPJS TK", "BPJS KS", "BPJS PEN", "Kasbon", "PPh", "Total Terima",
}

// writePayrollResumeWorkbook writes one sheet per configured payroll section,
// matching the Resume tab layout (including the reference's Total + Lembur).
func (h *handler) writePayrollResumeWorkbook(w http.ResponseWriter, sections []httpx.H, periodName, filename string) {
	f, s := newWorkbook()
	money := map[int]bool{}
	for i := 6; i <= 21; i++ {
		money[i] = true
	}
	for _, section := range sections {
		rows, _ := section["data"].([]httpx.H)
		if len(rows) == 0 {
			continue
		}
		key, _ := section["key"].(string)
		label, _ := section["label"].(string)
		sheet := "Resume " + key
		row := prepareSheet(f, s, sheet, []string{"RESUME PAYROLL", label, periodName}, len(resumeHeaders))
		writeHeader(f, s, sheet, row, resumeHeaders)
		dataStart := row + 1
		for i, r := range rows {
			writeRow(f, s, sheet, dataStart+i, []any{
				i + 1, r["bagian"], r["jml_karyawan_l"], r["jml_karyawan_p"], r["jml_karyawan_total"],
				r["gaji"], r["lembur"], r["revisi"], r["tj_masa_kerja"], r["tunjangan"],
				r["premi_hadir"], r["pblt"], r["total"], r["lembur"], r["total_plus_lembur"],
				r["bpjs_tk"], r["bpjs_ks"], r["bpjs_pen"], r["cashbon"], r["revisi_pph"], r["total_terima"],
			}, money)
		}
		addTotalRow(f, s, sheet, dataStart+len(rows), dataStart, dataStart+len(rows)-1, 5,
			[]int{6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21})
		writeWidths(f, sheet, []float64{5, 28, 5, 5, 6, 14, 14, 12, 12, 12, 12, 12, 14, 14, 15, 12, 12, 12, 12, 12, 15})
		freezeAt(f, sheet, fmt.Sprintf("C%d", dataStart))
	}
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

func (h *handler) writeKirimAllWorkbook(w http.ResponseWriter, sections []payrollSection, byKey map[string][]httpx.H, filename string, payDate *string) {
	f, s := newWorkbook()
	sub := "Tanggal Penggajian: -"
	if payDate != nil {
		sub = "Tanggal Penggajian: " + *payDate
	}
	for _, section := range sections {
		data := byKey[section.Key]
		if len(data) == 0 {
			continue
		}
		sheet := "Kirim " + section.Key
		row := prepareSheet(f, s, sheet, []string{"DAFTAR TRANSFER GAJI — " + section.Label, sub}, 6)
		headers := []string{"No", "Nama", "Bank", "No Rekening", "Nama Rekening", "Nominal"}
		writeHeader(f, s, sheet, row, headers)
		dataStart := row + 1
		for i, r := range data {
			writeRow(f, s, sheet, dataStart+i, []any{
				i + 1, r["name"], r["bank_name"], r["bank_account_number"], r["bank_account_name"], r["gaji_bersih"],
			}, map[int]bool{6: true})
		}
		if len(data) > 0 {
			addTotalRow(f, s, sheet, dataStart+len(data), dataStart, dataStart+len(data)-1, 5, []int{6})
		}
		writeWidths(f, sheet, []float64{5, 28, 18, 20, 24, 16})
		freezeAt(f, sheet, fmt.Sprintf("B%d", dataStart))
	}
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

// ───────────────────────── uang makan rekap ─────────────────────────

func (h *handler) writeUangMakanRekapWorkbook(w http.ResponseWriter, data []httpx.H, label, filename string) {
	f, s := newWorkbook()
	row := prepareSheet(f, s, "Rekap Uang Makan", []string{"REKAP UANG MAKAN", label}, 16)
	headers := []string{
		"No", "Nama", "Group", "Jabatan", "UM", "DUA", "FULL", "HALF", "FULL_D",
		"Uang Makan", "Lembur Sabtu", "Lembur Minggu", "Insentif", "PBLT", "Revisi", "Total",
	}
	writeHeader(f, s, "Rekap Uang Makan", row, headers)
	dataStart := row + 1
	money := map[int]bool{10: true, 11: true, 12: true, 13: true, 14: true, 15: true, 16: true}
	for i, r := range data {
		counts, _ := r["counts"].(map[string]int)
		nom, _ := r["nominals"].(map[string]float64)
		writeRow(f, s, "Rekap Uang Makan", dataStart+i, []any{
			i + 1, r["name"], r["group_name"], r["jabatan"],
			counts["UM"], counts["2"], counts["FULL"], counts["HALF"], counts["FULL_D"],
			nom["uang_makan"], nom["lembur_sabtu"], nom["lembur_minggu"],
			nom["insentif"], nom["pblt"], nom["revisi"], r["total"],
		}, money)
	}
	if len(data) > 0 {
		addTotalRow(f, s, "Rekap Uang Makan", dataStart+len(data), dataStart, dataStart+len(data)-1, 4,
			[]int{10, 11, 12, 13, 14, 15, 16})
	}
	writeWidths(f, "Rekap Uang Makan", []float64{5, 28, 22, 22, 6, 6, 6, 6, 6, 14, 14, 14, 14, 12, 12, 16})
	freezeAt(f, "Rekap Uang Makan", fmt.Sprintf("B%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

func (h *handler) writeUangMakanRekapResumeWorkbook(w http.ResponseWriter, data []httpx.H, label, filename string) {
	f, s := newWorkbook()
	row := prepareSheet(f, s, "Resume Uang Makan", []string{"RESUME UANG MAKAN & LEMBUR", label}, 9)
	headers := []string{"No", "Bagian", "Uang Makan", "Lembur Sabtu", "Lembur Minggu", "Insentif", "PBLT", "Revisi", "Total"}
	writeHeader(f, s, "Resume Uang Makan", row, headers)
	dataStart := row + 1
	money := map[int]bool{3: true, 4: true, 5: true, 6: true, 7: true, 8: true, 9: true}
	for i, r := range data {
		writeRow(f, s, "Resume Uang Makan", dataStart+i, []any{
			i + 1, r["bagian"], r["uang_makan"], r["lembur_sabtu"], r["lembur_minggu"],
			r["insentif"], r["pblt"], r["revisi"], r["total"],
		}, money)
	}
	if len(data) > 0 {
		addTotalRow(f, s, "Resume Uang Makan", dataStart+len(data), dataStart, dataStart+len(data)-1, 2,
			[]int{3, 4, 5, 6, 7, 8, 9})
	}
	writeWidths(f, "Resume Uang Makan", []float64{5, 30, 15, 15, 15, 15, 12, 12, 16})
	freezeAt(f, "Resume Uang Makan", fmt.Sprintf("B%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

// ───────────────────────── simple ─────────────────────────

func (h *handler) writeSimpleWorkbook(w http.ResponseWriter, title string, headers []string, rows [][]any, sheetName, filename string) {
	f, s := newWorkbook()
	row := prepareSheet(f, s, sheetName, []string{title}, len(headers))
	writeHeader(f, s, sheetName, row, headers)
	dataStart := row + 1
	for i, values := range rows {
		writeRow(f, s, sheetName, dataStart+i, values, nil)
	}
	widths := make([]float64, len(headers))
	for i := range widths {
		widths[i] = 16
	}
	writeWidths(f, sheetName, widths)
	freezeAt(f, sheetName, fmt.Sprintf("A%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

func (h *handler) exportUangMakanRekap(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap uang makan")
	if !ok {
		return
	}
	out := h.svc.rekap(f.Period, f.WorkBaseID, f.GroupCodes)
	data, _ := out["data"].([]httpx.H)
	filename := "Rekap_Uang_Makan_" + f.WorkBase.Code + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeUangMakanRekapWorkbook(w, data, f.Period.Name, filename)
}

func (h *handler) exportUangMakanRekapResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap uang makan")
	if !ok {
		return
	}
	rekap := h.svc.rekap(f.Period, f.WorkBaseID, f.GroupCodes)
	flatRows, _ := rekap["data"].([]httpx.H)
	data := resumeRowsByPosition(flatRows)
	filename := "Resume_Uang_Makan_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeUangMakanRekapResumeWorkbook(w, data, f.Period.Name, filename)
}
