package employeedata

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// readSpreadsheet returns raw cell values of the first sheet. Dates therefore
// arrive as Excel serial numbers, matching PhpSpreadsheet's toArray(..., false).
func readSpreadsheet(path string) ([][]string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".csv" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		reader := csv.NewReader(f)
		reader.FieldsPerRecord = -1
		rows, err := reader.ReadAll()
		if err != nil {
			return nil, err
		}
		return rows, nil
	}

	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("berkas tidak memiliki sheet")
	}
	rows, err := f.GetRows(sheets[0], excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func parseDateValue(v any) *string {
	s := strings.TrimSpace(inputStr(v))
	if s == "" {
		return nil
	}

	// Excel serial (dates read with RawCellValue).
	if serial, err := strconv.ParseFloat(s, 64); err == nil {
		if serial <= 0 {
			return nil
		}
		t := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(serial))
		out := t.Format("2006-01-02")
		return &out
	}

	// Day-first numeric dates; only switch to US order when the second part
	// cannot be a month (dd > 12) — same rule as EmployeeImportNormalizer.
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '-' || r == '.' })
	if len(parts) == 3 {
		a, e1 := strconv.Atoi(parts[0])
		b, e2 := strconv.Atoi(parts[1])
		c, e3 := strconv.Atoi(parts[2])
		if e1 == nil && e2 == nil && e3 == nil {
			if len(parts[0]) == 4 { // Y-m-d
				if validDate(c, b, a) {
					out := fmt.Sprintf("%04d-%02d-%02d", a, b, c)
					return &out
				}
			} else {
				day, month := a, b
				if b > 12 {
					day, month = b, a
				}
				if validDate(day, month, c) {
					out := fmt.Sprintf("%04d-%02d-%02d", c, month, day)
					return &out
				}
			}
		}
	}

	for _, layout := range []string{"2006-01-02", "02 Jan 2006", "2 Jan 2006", "02 January 2006", "2 January 2006", "2006/01/02"} {
		if t, err := time.Parse(layout, s); err == nil {
			out := t.Format("2006-01-02")
			return &out
		}
	}
	return nil
}

func validDate(day, month, year int) bool {
	if month < 1 || month > 12 || day < 1 || year < 1900 {
		return false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return t.Day() == day && int(t.Month()) == month
}

// writeXLSX streams a one-sheet workbook as a download.
func writeXLSX(w http.ResponseWriter, filename, sheet string, header []string, rows [][]any) error {
	f := excelize.NewFile()
	defer f.Close()
	if sheet == "" {
		sheet = "Sheet1"
	}
	if sheet != "Sheet1" {
		_ = f.SetSheetName("Sheet1", sheet)
	}
	style, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	head := toAnySlice(header)
	if err := f.SetSheetRow(sheet, "A1", &head); err != nil {
		return err
	}
	for i := range header {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellStyle(sheet, cell, cell, style)
	}
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		if err := f.SetSheetRow(sheet, cell, &row); err != nil {
			return err
		}
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	return f.Write(w)
}

func toAnySlice(in []string) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = v
	}
	return out
}
