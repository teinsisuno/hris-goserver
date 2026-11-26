package nonemployee

import (
	"fmt"
	"net/http"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type xlStyles struct {
	title      int
	sub        int
	header     int
	money      int
	text       int
	center     int
	totalText  int
	totalMoney int
	percent    int
}

func newXL() (*excelize.File, *xlStyles) {
	f := excelize.NewFile()
	s := &xlStyles{}

	s.title, _ = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 13},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	s.sub, _ = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	s.header, _ = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D6EAF8"}, Pattern: 1},
		Border:    xlBorders(),
	})
	s.money, _ = f.NewStyle(&excelize.Style{
		NumFmt:    4, // #,##0
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:    xlBorders(),
	})
	s.percent, _ = f.NewStyle(&excelize.Style{
		NumFmt:    2, // 0.00 — tarif disimpan dalam persen (5 berarti 5%)
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:    xlBorders(),
	})
	s.text, _ = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9},
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    xlBorders(),
	})
	s.center, _ = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    xlBorders(),
	})
	s.totalText, _ = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9},
		Alignment: &excelize.Alignment{Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E8E8E8"}, Pattern: 1},
		Border:    xlBorders(),
	})
	s.totalMoney, _ = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9},
		NumFmt:    4,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E8E8E8"}, Pattern: 1},
		Border:    xlBorders(),
	})
	return f, s
}

func xlBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "D0D0D0", Style: 1},
		{Type: "right", Color: "D0D0D0", Style: 1},
		{Type: "top", Color: "D0D0D0", Style: 1},
		{Type: "bottom", Color: "D0D0D0", Style: 1},
	}
}

func sendXLSX(w http.ResponseWriter, f *excelize.File, filename string) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	if err := f.Write(w); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat berkas Excel.")
	}
}

func freezeXL(f *excelize.File, sheet, cell string) {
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

// setCell menulis satu nilai apa adanya (string/float/int).
func setCell(f *excelize.File, sheet, cell string, value any, style int) {
	_ = f.SetCellValue(sheet, cell, value)
	if style > 0 {
		_ = f.SetCellStyle(sheet, cell, cell, style)
	}
}

// mergeTitle menggabungkan judul selebar kolom laporan.
func mergeTitle(f *excelize.File, sheet string, row, lastCol int, text string, style int) {
	last, _ := excelize.ColumnNumberToName(lastCol)
	_ = f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", last, row))
	setCell(f, sheet, fmt.Sprintf("A%d", row), text, style)
	_ = f.SetRowHeight(sheet, row, 22)
}

func safeFile(name string) string {
	out := []rune{}
	for _, r := range name {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			out = append(out, '-')
		default:
			out = append(out, r)
		}
	}
	return string(out)
}
