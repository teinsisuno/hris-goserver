package employeedata

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

// Ekspor gaji karyawan mengikuti bentuk dan gaya berkas acuan template_gaji:
//
//	baris 1  judul "Gaji Karyawan" (A1:H1 digabung)
//	baris 2  header NIP, NAMA, GAJI POKOK, TUNJANGAN, PREMI, INSENTIF,
//	         TANGGAL EFEKTIF, END_DATE
//	baris 3+ satu baris per record gaji, urut NIP menaik lalu tanggal efektif
//
// Dengan begitu berkas hasil ekspor bisa langsung dipakai ulang sebagai berkas
// impor di halaman Import Gaji.

const (
	salaryExportSheet   = "Gaji Karyawan"
	salaryExportDateFmt = `dd\-mm\-yyyy`
)

var salaryExportHeaders = []string{
	"NIP", "NAMA", "GAJI POKOK", "TUNJANGAN", "PREMI", "INSENTIF",
	"TANGGAL EFEKTIF", "END_DATE",
}

var salaryExportWidths = []float64{12, 34, 14, 16, 14, 14, 16, 14}

type salaryExportRow struct {
	RecordID      int64   `gorm:"column:record_id"`
	EmployeeID    int64   `gorm:"column:employee_id"`
	Nip           string  `gorm:"column:nip"`
	Name          string  `gorm:"column:name"`
	GajiPokok     float64 `gorm:"column:gaji_pokok"`
	Tunjangan     float64 `gorm:"column:tunjangan"`
	Premi         float64 `gorm:"column:premi"`
	Insentif      float64 `gorm:"column:insentif"`
	EffectiveDate string  `gorm:"column:effective_date"`
	EndDate       string  `gorm:"column:end_date"`
}

func (h *handler) salaryRecExport(w http.ResponseWriter, _ *http.Request) {
	var rows []salaryExportRow
	err := h.db().Raw(`SELECT s.id AS record_id, s.employee_id,
		COALESCE(e.nip, '') AS nip, e.name,
		s.gaji_pokok, s.tunjangan, s.premi, s.insentif,
		DATE_FORMAT(s.effective_date, '%Y-%m-%d') AS effective_date,
		COALESCE(DATE_FORMAT(s.end_date, '%Y-%m-%d'), '') AS end_date
		FROM employee_salaries s
		JOIN employees e ON e.id = s.employee_id AND e.deleted_at IS NULL
		WHERE s.deleted_at IS NULL`).Scan(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data gaji untuk ekspor.")
		return
	}
	sortSalaryExportRows(rows)

	file, err := buildSalaryWorkbook(rows)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat berkas.")
		return
	}
	defer file.Close()

	filename := "gaji-karyawan-" + time.Now().Format("20060102-150405") + ".xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	if err := file.Write(w); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat berkas.")
	}
}

func isNumericNIP(nip string) (int64, bool) {
	if nip == "" {
		return 0, false
	}
	for _, r := range nip {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(nip, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// sortSalaryExportRows mirrors template_gaji: employees with numeric NIP come
// first (numeric ascending), then non-numeric NIP (lexicographic); within one
// employee records are oldest effective date first.
func sortSalaryExportRows(rows []salaryExportRow) {
	type key struct {
		group int
		num   int64
		nip   string
		empID int64
	}
	keys := make(map[int]key, len(rows))
	for i, row := range rows {
		nip := strings.TrimSpace(row.Nip)
		if n, ok := isNumericNIP(nip); ok {
			keys[i] = key{group: 0, num: n, nip: nip, empID: row.EmployeeID}
		} else {
			keys[i] = key{group: 1, nip: nip, empID: row.EmployeeID}
		}
	}
	idx := make([]int, len(rows))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		ka, kb := keys[idx[a]], keys[idx[b]]
		if ka.group != kb.group {
			return ka.group < kb.group
		}
		if ka.num != kb.num {
			return ka.num < kb.num
		}
		if ka.nip != kb.nip {
			return ka.nip < kb.nip
		}
		if ka.empID != kb.empID {
			return ka.empID < kb.empID
		}
		ra, rb := rows[idx[a]], rows[idx[b]]
		if ra.EffectiveDate != rb.EffectiveDate {
			return ra.EffectiveDate < rb.EffectiveDate
		}
		return ra.RecordID < rb.RecordID
	})
	sorted := make([]salaryExportRow, len(rows))
	for i, n := range idx {
		sorted[i] = rows[n]
	}
	copy(rows, sorted)
}

func salaryExcelDate(v string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(v))
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
}

func buildSalaryWorkbook(rows []salaryExportRow) (*excelize.File, error) {
	f := excelize.NewFile()
	const sheet = salaryExportSheet
	_ = f.SetSheetName("Sheet1", sheet)
	_ = f.SetSheetProps(sheet, &excelize.SheetPropsOptions{
		DefaultRowHeight: compPtrFloat(15),
	})

	bodyFont := compFont("Calibri", 11, false, "000000")
	border := compBorders("BFBFBF")
	newStyle := func(style *excelize.Style) int {
		id, _ := f.NewStyle(style)
		return id
	}
	titleStyle := newStyle(&excelize.Style{
		Font:      compFont("Calibri", 14, true, "000000"),
		Alignment: compAlign("center", "center"),
	})
	headerStyle := newStyle(&excelize.Style{
		Font:      compFont("Calibri", 11, true, "000000"),
		Fill:      compFill("D9E1F2"),
		Border:    border,
		Alignment: compAlign("center", "center"),
	})
	nipStyle := newStyle(&excelize.Style{
		Font:      bodyFont,
		NumFmt:    49,
		Border:    border,
		Alignment: compAlign("left", "center"),
	})
	nameStyle := newStyle(&excelize.Style{
		Font:      bodyFont,
		Border:    border,
		Alignment: compAlign("left", "center"),
	})
	moneyStyle := newStyle(&excelize.Style{
		Font:      bodyFont,
		NumFmt:    3,
		Border:    border,
		Alignment: compAlign("right", "center"),
	})
	dateStyle := newStyle(&excelize.Style{
		Font:         bodyFont,
		CustomNumFmt: compPtrStr(salaryExportDateFmt),
		Border:       border,
		Alignment:    compAlign("center", "center"),
	})

	for i, width := range salaryExportWidths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheet, col, col, width)
	}

	_ = f.SetCellStr(sheet, "A1", "Gaji Karyawan")
	_ = f.MergeCell(sheet, "A1", "H1")
	_ = f.SetCellStyle(sheet, "A1", "H1", titleStyle)
	_ = f.SetRowHeight(sheet, 1, 24)

	for i, header := range salaryExportHeaders {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetCellStr(sheet, compCell(col, 2), header)
	}
	_ = f.SetCellStyle(sheet, "A2", "H2", headerStyle)

	for i, row := range rows {
		line := i + 3
		_ = f.SetCellStr(sheet, compCell("A", line), strings.TrimSpace(row.Nip))
		_ = f.SetCellStr(sheet, compCell("B", line), row.Name)
		_ = f.SetCellValue(sheet, compCell("C", line), row.GajiPokok)
		_ = f.SetCellValue(sheet, compCell("D", line), row.Tunjangan)
		_ = f.SetCellValue(sheet, compCell("E", line), row.Premi)
		_ = f.SetCellValue(sheet, compCell("F", line), row.Insentif)
		if d, ok := salaryExcelDate(row.EffectiveDate); ok {
			_ = f.SetCellValue(sheet, compCell("G", line), d)
		}
		if d, ok := salaryExcelDate(row.EndDate); ok {
			_ = f.SetCellValue(sheet, compCell("H", line), d)
		}
		_ = f.SetCellStyle(sheet, compCell("A", line), compCell("A", line), nipStyle)
		_ = f.SetCellStyle(sheet, compCell("B", line), compCell("B", line), nameStyle)
		_ = f.SetCellStyle(sheet, compCell("C", line), compCell("F", line), moneyStyle)
		_ = f.SetCellStyle(sheet, compCell("G", line), compCell("H", line), dateStyle)
	}

	if err := f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      2,
		TopLeftCell: "A3",
		ActivePane:  "bottomLeft",
	}); err != nil {
		return nil, err
	}

	lastRow := len(rows) + 2
	if lastRow < 2 {
		lastRow = 2
	}
	_ = f.AutoFilter(sheet, "A2:H"+strconv.Itoa(lastRow), []excelize.AutoFilterOptions{})
	_ = f.SetDefinedName(&excelize.DefinedName{
		Name:     "_xlnm.Print_Titles",
		RefersTo: "'" + sheet + "'!$1:$2",
		Scope:    sheet,
	})
	_ = f.SetPageMargins(sheet, &excelize.PageLayoutMarginsOptions{
		Left:   compPtrFloat(0.75),
		Right:  compPtrFloat(0.75),
		Top:    compPtrFloat(1),
		Bottom: compPtrFloat(1),
		Header: compPtrFloat(0.5),
		Footer: compPtrFloat(0.5),
	})
	return f, nil
}
