package reports

import (
	"fmt"
	"net/http"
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

func strPtr(v string) *string { return &v }
func intPtr(v int) *int       { return &v }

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
		perDay := 2
		if showInsentif {
			perDay = 3
		}
		lastCol := 3 + len(dates)*perDay + 3
		row := prepareSheet(f, s, sheet, []string{"LAPORAN KEHADIRAN", label, periodName}, lastCol)

		headers := []string{"No", "Kode", "Nama"}
		for _, d := range dates {
			dayName, _ := d["day_name"].(string)
			dayNum, _ := d["day"].(string)
			headers = append(headers, dayName+" "+dayNum, "", "")
			if !showInsentif {
				headers = headers[:len(headers)-1]
			}
		}
		headers = append(headers, "Total Jam", "Total UM", "Total Insentif")
		writeHeader(f, s, sheet, row, headers)
		for i := range dates {
			start := 4 + i*perDay
			_ = f.MergeCell(sheet, fmt.Sprintf("%s%d", colName(start), row), fmt.Sprintf("%s%d", colName(start+perDay-1), row))
		}
		sub := []string{"", "", ""}
		for range dates {
			sub = append(sub, "Status", "Jam")
			if showInsentif {
				sub = append(sub, "Uang Makan")
			}
		}
		sub = append(sub, "", "", "")
		writeHeader(f, s, sheet, row+1, sub)

		data, _ := section["data"].([]httpx.H)
		dataStart := row + 2
		money := map[int]bool{lastCol - 2: true, lastCol - 1: true, lastCol: true}
		for i, emp := range data {
			values := []any{i + 1, emp["employee_code"], emp["name"]}
			attendance, _ := emp["attendance"].(map[string]httpx.H)
			for _, d := range dates {
				date, _ := d["date"].(string)
				cell := attendance[date]
				values = append(values, cell["status"], cell["jam"])
				if showInsentif {
					values = append(values, cell["uang_makan"])
				}
			}
			values = append(values, emp["total_jam"], emp["total_uang_makan"], emp["total_insentif"])
			writeRow(f, s, sheet, dataStart+i, values, money)
		}
		if len(data) > 0 {
			sumCols := []int{lastCol - 2, lastCol - 1, lastCol}
			addTotalRow(f, s, sheet, dataStart+len(data), dataStart, dataStart+len(data)-1, 2, sumCols)
		}
		widths := []float64{5, 12, 26}
		for range dates {
			widths = append(widths, 7, 6)
			if showInsentif {
				widths = append(widths, 10)
			}
		}
		widths = append(widths, 10, 12, 12)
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
	"No", "Kode", "Nama", "Bagian", "L/P", "Tgl Masuk", "Bank", "No Rekening", "Nama Rekening",
	"Gaji Pokok", "Premi", "Tj. MK", "Tunjangan", "Hari Kerja", "LM", "Lbr Jam",
	"Gaji", "Upah Lembur", "Revisi", "Premi Hadir", "PBLT", "Total",
	"BPJS TK", "BPJS KS", "BPJS PEN", "Kasbon", "PPh", "Gaji Bersih",
}

func (h *handler) writePayrollDetailWorkbook(w http.ResponseWriter, rows []httpx.H, periodName, segment, filename string) {
	f, s := newWorkbook()
	sections := h.payrollSections()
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

	created := 0
	for _, section := range sections {
		data := byKey[section.Key]
		if len(data) == 0 {
			continue
		}
		sheet := "Section " + section.Key
		row := prepareSheet(f, s, sheet, []string{"LAPORAN GAJI KARYAWAN", section.Label, periodName}, len(payrollHeaders))
		writeHeader(f, s, sheet, row, payrollHeaders)
		dataStart := row + 1
		money := map[int]bool{}
		for _, col := range []int{10, 11, 12, 13, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28} {
			money[col] = true
		}
		for i, r := range data {
			writeRow(f, s, sheet, dataStart+i, []any{
				i + 1, r["employee_code"], r["name"], r["position"], r["gender"], r["join_year"],
				r["bank_name"], r["bank_account_number"], r["bank_account_name"],
				r["gaji_pokok"], r["premi"], r["tj_masa_kerja"], r["tunjangan"],
				r["hari_kerja"], r["lm"], r["lembur_count"],
				r["gaji"], r["upah_lembur"], r["revisi"], r["premi_hadir"], r["pblt"], r["total"],
				r["bpjs_tk"], r["bpjs_ks"], r["bpjs_pen"], r["cashbon"], r["pph"], r["gaji_bersih"],
			}, money)
		}
		if len(data) > 0 {
			addTotalRow(f, s, sheet, dataStart+len(data), dataStart, dataStart+len(data)-1, 9,
				[]int{10, 11, 12, 13, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28})
		}
		widths := []float64{5, 12, 26, 22, 5, 12, 14, 16, 22, 14, 12, 12, 12, 8, 8, 8, 14, 14, 12, 12, 12, 14, 12, 12, 12, 12, 12, 15}
		writeWidths(f, sheet, widths)
		freezeAt(f, sheet, fmt.Sprintf("D%d", dataStart))
		created++
	}
	if created == 0 {
		_ = f.DeleteSheet("Sheet1")
	}
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

var resumeHeaders = []string{
	"No", "Bagian", "L", "P", "Total", "Gaji", "Lembur", "Revisi", "Tj. MK",
	"Tunjangan", "Premi Hadir", "PBLT", "Total Kotor", "BPJS TK", "BPJS KS",
	"BPJS PEN", "Kasbon", "PPh", "Total Terima",
}

func (h *handler) writePayrollResumeWorkbook(w http.ResponseWriter, rowsA, rowsB []httpx.H, periodName, filename string) {
	f, s := newWorkbook()
	write := func(sheet, label string, rows []httpx.H) {
		if len(rows) == 0 {
			return
		}
		row := prepareSheet(f, s, sheet, []string{"RESUME PAYROLL", label, periodName}, len(resumeHeaders))
		writeHeader(f, s, sheet, row, resumeHeaders)
		dataStart := row + 1
		money := map[int]bool{}
		for i := 6; i <= 19; i++ {
			money[i] = true
		}
		for i, r := range rows {
			writeRow(f, s, sheet, dataStart+i, []any{
				i + 1, r["bagian"], r["jml_karyawan_l"], r["jml_karyawan_p"], r["jml_karyawan_total"],
				r["gaji"], r["lembur"], r["revisi"], r["tj_masa_kerja"], r["tunjangan"],
				r["premi_hadir"], r["pblt"], r["total"], r["bpjs_tk"], r["bpjs_ks"],
				r["bpjs_pen"], r["cashbon"], r["revisi_pph"], r["total_terima"],
			}, money)
		}
		if len(rows) > 0 {
			addTotalRow(f, s, sheet, dataStart+len(rows), dataStart, dataStart+len(rows)-1, 5,
				[]int{6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19})
		}
		writeWidths(f, sheet, []float64{5, 28, 5, 5, 6, 14, 14, 12, 12, 12, 12, 12, 15, 12, 12, 12, 12, 12, 15})
		freezeAt(f, sheet, fmt.Sprintf("C%d", dataStart))
	}
	write("Resume A", "A. KARYAWAN ALL IN", rowsA)
	write("Resume B", "B. KARYAWAN BULANAN PRINT", rowsB)
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

func (h *handler) writeTransferWorkbook(w http.ResponseWriter, data []httpx.H, filename string, payDate *string) {
	f, s := newWorkbook()
	sub := "Tanggal Penggajian: -"
	if payDate != nil {
		sub = "Tanggal Penggajian: " + *payDate
	}
	row := prepareSheet(f, s, "Transfer", []string{"DAFTAR TRANSFER GAJI", sub}, 6)
	headers := []string{"No", "Nama", "Bank", "No Rekening", "Nama Rekening", "Nominal"}
	writeHeader(f, s, "Transfer", row, headers)
	dataStart := row + 1
	for i, r := range data {
		writeRow(f, s, "Transfer", dataStart+i, []any{
			i + 1, r["name"], r["bank_name"], r["bank_account_number"], r["bank_account_name"], r["gaji_bersih"],
		}, map[int]bool{6: true})
	}
	if len(data) > 0 {
		addTotalRow(f, s, "Transfer", dataStart+len(data), dataStart, dataStart+len(data)-1, 5, []int{6})
	}
	writeWidths(f, "Transfer", []float64{5, 28, 18, 20, 24, 16})
	freezeAt(f, "Transfer", fmt.Sprintf("B%d", dataStart))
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

// ───────────────────────── legacy exports ─────────────────────────

func (h *handler) writeLegacyDailyWorkbook(w http.ResponseWriter, result httpx.H, label, filename string) {
	f, s := newWorkbook()
	dates, _ := result["dates"].([]string)
	data, _ := result["data"].([]httpx.H)
	lastCol := 7 + len(dates)*6
	row := prepareSheet(f, s, "Laporan", []string{label}, lastCol)
	headers := []string{"No", "Nama", "Jabatan", "L/P", "Tj. MK", "Tunjangan", "Upah Lbr/Jam"}
	for _, d := range dates {
		t := parseDate(d)
		headers = append(headers, dayNameID(t)+" "+t.Format("02/01"), "", "", "", "", "")
	}
	writeHeader(f, s, "Laporan", row, headers)
	for i := range dates {
		start := 8 + i*6
		_ = f.MergeCell("Laporan", fmt.Sprintf("%s%d", colName(start), row), fmt.Sprintf("%s%d", colName(start+5), row))
	}
	sub := make([]string, 7)
	for range dates {
		sub = append(sub, "Kode", "H/A", "Upah/Hari", "L/M", "Lbr", "Nominal")
	}
	writeHeader(f, s, "Laporan", row+1, sub)
	dataStart := row + 2
	money := map[int]bool{5: true, 6: true, 7: true}
	for i := range dates {
		money[8+i*6+2] = true
		money[8+i*6+5] = true
	}
	for i, emp := range data {
		values := []any{i + 1, emp["name"], emp["jabatan"], emp["gender"], emp["tj_mk"], emp["tunjangan"], emp["upah_lembur_per_jam"]}
		days, _ := emp["days"].(map[string]httpx.H)
		for _, d := range dates {
			day := days[d]
			values = append(values, day["kode"], day["ha"], day["upah_per_hari"], day["lm"], day["lembur"], day["nominal"])
		}
		writeRow(f, s, "Laporan", dataStart+i, values, money)
	}
	if len(data) > 0 {
		addTotalRow(f, s, "Laporan", dataStart+len(data), dataStart, dataStart+len(data)-1, 3, []int{5, 6, 7})
	}
	widths := []float64{5, 26, 20, 5, 12, 12, 14}
	for range dates {
		widths = append(widths, 5, 5, 12, 6, 6, 12)
	}
	writeWidths(f, "Laporan", widths)
	freezeAt(f, "Laporan", fmt.Sprintf("B%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

func (h *handler) writeLegacyResumeWorkbook(w http.ResponseWriter, result httpx.H, label, filename string) {
	f, s := newWorkbook()
	dates, _ := result["dates"].([]string)
	data, _ := result["data"].([]httpx.H)
	lastCol := 4 + len(dates)*3 + 3
	row := prepareSheet(f, s, "Resume", []string{label}, lastCol)
	headers := []string{"No", "Bagian", "L", "P"}
	for _, d := range dates {
		t := parseDate(d)
		headers = append(headers, dayNameID(t)+" "+t.Format("02/01"), "", "")
	}
	headers = append(headers, "Total Hari Kerja", "Total Overtime", "Total Terima")
	writeHeader(f, s, "Resume", row, headers)
	for i := range dates {
		start := 5 + i*3
		_ = f.MergeCell("Resume", fmt.Sprintf("%s%d", colName(start), row), fmt.Sprintf("%s%d", colName(start+2), row))
	}
	sub := []string{"", "", "", ""}
	for range dates {
		sub = append(sub, "Hari Kerja", "Overtime", "Uang Makan")
	}
	sub = append(sub, "", "", "")
	writeHeader(f, s, "Resume", row+1, sub)
	dataStart := row + 2
	money := map[int]bool{}
	for i := range dates {
		money[5+i*3] = true
		money[5+i*3+1] = true
		money[5+i*3+2] = true
	}
	money[lastCol-2] = true
	money[lastCol-1] = true
	money[lastCol] = true
	for i, item := range data {
		values := []any{i + 1, item["bagian"], item["l"], item["p"]}
		days, _ := item["days"].(map[string]httpx.H)
		for _, d := range dates {
			day := days[d]
			values = append(values, day["hari_kerja"], day["overtime"], day["uang_makan"])
		}
		values = append(values, item["total_hari_kerja"], item["total_overtime"], item["total_terima"])
		writeRow(f, s, "Resume", dataStart+i, values, money)
	}
	if len(data) > 0 {
		sumCols := []int{}
		for i := range dates {
			sumCols = append(sumCols, 5+i*3, 5+i*3+1, 5+i*3+2)
		}
		sumCols = append(sumCols, lastCol-2, lastCol-1, lastCol)
		addTotalRow(f, s, "Resume", dataStart+len(data), dataStart, dataStart+len(data)-1, 2, sumCols)
	}
	widths := []float64{5, 26, 5, 5}
	for range dates {
		widths = append(widths, 11, 11, 11)
	}
	widths = append(widths, 14, 14, 15)
	writeWidths(f, "Resume", widths)
	freezeAt(f, "Resume", fmt.Sprintf("C%d", dataStart))
	_ = f.DeleteSheet("Sheet1")
	h.sendWorkbook(w, f, filename)
}

// ───────────────────────── legacy export handlers ─────────────────────────

func (h *handler) exportLegacyLemburHarian(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, false)
	result := h.buildLegacyLemburDaily(in, true)
	label := "LAPORAN LEMBUR HARIAN — " + strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))
	h.writeLegacyDailyWorkbook(w, result, label, "Laporan_Lembur_Harian_"+safeFile(in.StartDate)+".xlsx")
}

func (h *handler) exportLegacyLemburBulanan(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	result := h.buildLegacyLemburDaily(in, false)
	label := "LAPORAN LEMBUR BULANAN — " + strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))
	h.writeLegacyDailyWorkbook(w, result, label, "Laporan_Lembur_"+safeFile(in.StartDate)+".xlsx")
}

func (h *handler) exportLegacyLemburResume(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	result := h.buildLegacyResume(in)
	label := "RESUME OVERTIME — " + strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))
	h.writeLegacyResumeWorkbook(w, result, label, "Resume_Overtime_"+safeFile(in.StartDate)+".xlsx")
}

func (h *handler) exportLegacyUangMakanHarian(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, false)
	result := h.buildLegacyUangMakan(in, true)
	label := "LAPORAN UANG MAKAN HARIAN — " + strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))
	h.writeLegacyDailyWorkbook(w, result, label, "Uang_Makan_Harian_"+safeFile(in.StartDate)+".xlsx")
}

func (h *handler) exportLegacyUangMakanBulanan(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	result := h.buildLegacyUangMakan(in, false)
	label := "LAPORAN UANG MAKAN BULANAN — " + strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))
	h.writeLegacyDailyWorkbook(w, result, label, "Uang_Makan_"+safeFile(in.StartDate)+".xlsx")
}

func (h *handler) exportLegacyUangMakanResume(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	result := h.buildLegacyUangMakanResume(in)
	label := "RESUME UANG MAKAN — " + strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))
	h.writeLegacyResumeWorkbook(w, result, label, "Resume_Uang_Makan_"+safeFile(in.StartDate)+".xlsx")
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
