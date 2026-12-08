package employeedata

import (
	"net/http"

	"github.com/xuri/excelize/v2"
)

// Ekspor kontrak sengaja memakai bentuk template import (tanpa baris judul):
// baris 1 adalah header, kolom A..F = NIP, Nama, Tipe Kontrak, Start Data,
// End Date, Durasi. Dengan begitu berkas hasil ekspor bisa langsung diedit dan
// diunggah kembali lewat halaman Import Kontrak.
//
// Style tetap mengikuti laporan: header berwarna, border tipis, zebra, freeze,
// auto-filter, dan lebar kolom yang sudah ditentukan.

type contractExportRow struct {
	nip    string
	nama   string
	tipe   string
	start  string
	end    string
	durasi int
}

var contractExportHeaders = []string{"NIP", "Nama", "Tipe Kontrak", "Start Data", "End Date", "Durasi"}

func writeContractWorkbook(w http.ResponseWriter, filename string, rows []contractExportRow) error {
	f := excelize.NewFile()
	defer f.Close()

	const sheet = "KONTRAK KERJA"
	_ = f.SetSheetName("Sheet1", sheet)
	_ = f.SetSheetProps(sheet, &excelize.SheetPropsOptions{
		DefaultRowHeight: compPtrFloat(14.4),
	})

	newStyle := func(style *excelize.Style) int {
		id, _ := f.NewStyle(style)
		return id
	}
	headerStyle := newStyle(&excelize.Style{
		Font:      compFont("Calibri", 10, true, "FFFFFF"),
		Fill:      compFill("4472C4"),
		Border:    compBorders("B0B0B0"),
		Alignment: compAlign("center", "center"),
	})

	cellStyle := func(font *excelize.Font, fillColor, format, horizontal string) int {
		style := &excelize.Style{
			Font:      font,
			Border:    compBorders("B0B0B0"),
			Alignment: compAlign(horizontal, "center"),
		}
		if fillColor != "" {
			style.Fill = compFill(fillColor)
		}
		if format != "" {
			style.CustomNumFmt = compPtrStr(format)
		}
		return newStyle(style)
	}

	bodyFont := compFont("Calibri", 10, false, "333333")
	nipFont := compFont("Consolas", 10, false, "333333")
	styles := struct {
		nip, name, center, number             int
		nipAlt, nameAlt, centerAlt, numberAlt int
	}{
		nip:       cellStyle(nipFont, "", "@", "left"),
		name:      cellStyle(bodyFont, "", "", "left"),
		center:    cellStyle(bodyFont, "", "", "center"),
		number:    cellStyle(bodyFont, "", "0", "right"),
		nipAlt:    cellStyle(nipFont, "F2F7FB", "@", "left"),
		nameAlt:   cellStyle(bodyFont, "F2F7FB", "", "left"),
		centerAlt: cellStyle(bodyFont, "F2F7FB", "", "center"),
		numberAlt: cellStyle(bodyFont, "F2F7FB", "0", "right"),
	}

	widths := []float64{12, 26, 18, 14, 14, 10}
	for i, width := range widths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheet, col, col, width)
	}

	for i, header := range contractExportHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellStr(sheet, cell, header)
	}
	_ = f.SetCellStyle(sheet, "A1", "F1", headerStyle)
	_ = f.SetRowHeight(sheet, 1, 24)

	for i, row := range rows {
		line := i + 2
		_ = f.SetCellStr(sheet, compCell("A", line), row.nip)
		_ = f.SetCellStr(sheet, compCell("B", line), row.nama)
		_ = f.SetCellStr(sheet, compCell("C", line), row.tipe)
		_ = f.SetCellStr(sheet, compCell("D", line), row.start)
		_ = f.SetCellStr(sheet, compCell("E", line), row.end)
		_ = f.SetCellValue(sheet, compCell("F", line), row.durasi)

		nipStyle, nameStyle, centerStyle, numberStyle := styles.nip, styles.name, styles.center, styles.number
		if i%2 == 1 {
			nipStyle, nameStyle, centerStyle, numberStyle = styles.nipAlt, styles.nameAlt, styles.centerAlt, styles.numberAlt
		}
		_ = f.SetCellStyle(sheet, compCell("A", line), compCell("A", line), nipStyle)
		_ = f.SetCellStyle(sheet, compCell("B", line), compCell("B", line), nameStyle)
		_ = f.SetCellStyle(sheet, compCell("C", line), compCell("E", line), centerStyle)
		_ = f.SetCellStyle(sheet, compCell("F", line), compCell("F", line), numberStyle)
		_ = f.SetRowHeight(sheet, line, 20)
	}

	_ = f.AutoFilter(sheet, compCell("A", 1)+":"+compCell("F", len(rows)+1), []excelize.AutoFilterOptions{})
	_ = f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})
	_ = f.SetPageLayout(sheet, &excelize.PageLayoutOptions{
		Size:        compPtrInt(9),
		Orientation: compPtrStr("landscape"),
		FitToWidth:  compPtrInt(1),
	})
	_ = f.SetPageMargins(sheet, &excelize.PageLayoutMarginsOptions{
		Left:   compPtrFloat(0.3),
		Right:  compPtrFloat(0.3),
		Top:    compPtrFloat(0.5),
		Bottom: compPtrFloat(0.5),
		Header: compPtrFloat(0.3),
		Footer: compPtrFloat(0.3),
	})

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	return f.Write(w)
}
