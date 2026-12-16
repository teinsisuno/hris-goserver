package schedule

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

// rosterExportNeighborCode mencari kode shift dari hari terdekat sebelum atau
// sesudahnya yang barisnya bukan cuti/izin, kodenya tidak kosong, dan bukan M/L.
// Jarak sama: hari sebelum dipilih lebih dulu.
func rosterExportNeighborCode(picks map[string]*rosterRow, dates []string, idx int) string {
	for dist := 1; dist < len(dates); dist++ {
		for _, j := range []int{idx - dist, idx + dist} {
			if j < 0 || j >= len(dates) {
				continue
			}
			row := picks[dates[j]]
			if row == nil || row.IsLeave || row.IsPermit || row.ExternalCode == nil {
				continue
			}
			code := strings.TrimSpace(*row.ExternalCode)
			if code == "" {
				continue
			}
			up := strings.ToUpper(code)
			if up == "M" || up == "L" {
				continue
			}
			return *row.ExternalCode
		}
	}
	return ""
}

func rosterExportCell(picks map[string]*rosterRow, dates []string, idx int) string {
	row := picks[dates[idx]]
	if row == nil {
		return ""
	}
	if row.IsLeave || row.IsPermit {
		return rosterExportNeighborCode(picks, dates, idx)
	}
	if row.ExternalCode == nil {
		return ""
	}
	return strings.TrimSpace(*row.ExternalCode)
}

func latestRosterPatternCode(picks map[string]*rosterRow, patternCodes map[int64]string) string {
	var bestWP *int64
	var bestDate string
	var bestID int64
	for _, row := range picks {
		if row.WorkPatternID == nil {
			continue
		}
		if bestWP == nil || row.Date > bestDate || (row.Date == bestDate && row.ID > bestID) {
			bestWP = row.WorkPatternID
			bestDate = row.Date
			bestID = row.ID
		}
	}
	if bestWP == nil {
		return ""
	}
	return patternCodes[*bestWP]
}

// rosterExportMatrix menyusun matriks sesuai format file contoh:
// baris 1 judul, baris 2 header NIP/NAMA LENGKAP/WP + nomor tanggal, data mulai baris 3.
func rosterExportMatrix(periodName string, dates []string, employees []employeeLite, picksByEmp map[int64]map[string]*rosterRow, patternCodes map[int64]string) [][]string {
	header := make([]string, 0, 3+len(dates))
	header = append(header, "NIP", "NAMA LENGKAP", "WP")
	for _, d := range dates {
		day := d
		if t, err := time.Parse("2006-01-02", d); err == nil {
			day = strconv.Itoa(t.Day())
		}
		header = append(header, day)
	}

	rows := make([][]string, 0, len(employees)+2)
	rows = append(rows, []string{strings.ToUpper(strings.TrimSpace(periodName))})
	rows = append(rows, header)
	for _, emp := range employees {
		picks := picksByEmp[emp.ID]
		nip := strings.TrimSpace(emp.EmployeeCode)
		if emp.Nip != nil && strings.TrimSpace(*emp.Nip) != "" {
			nip = strings.TrimSpace(*emp.Nip)
		}
		line := make([]string, 0, 3+len(dates))
		line = append(line, nip, emp.Name, latestRosterPatternCode(picks, patternCodes))
		for i := range dates {
			line = append(line, rosterExportCell(picks, dates, i))
		}
		rows = append(rows, line)
	}
	return rows
}

func writeRosterExportXLSX(w http.ResponseWriter, filename string, matrix [][]string) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Jadwal"
	_ = f.SetSheetName("Sheet1", sheet)

	lastCol := 1
	for r, row := range matrix {
		if len(row) > lastCol {
			lastCol = len(row)
		}
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	if len(matrix) > 0 && lastCol > 1 {
		last, _ := excelize.CoordinatesToCellName(lastCol, 1)
		_ = f.MergeCell(sheet, "A1", last)
	}
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 12},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	if len(matrix) > 0 {
		last, _ := excelize.CoordinatesToCellName(lastCol, 1)
		_ = f.SetCellStyle(sheet, "A1", last, titleStyle)
	}
	if len(matrix) > 1 {
		last, _ := excelize.CoordinatesToCellName(lastCol, 2)
		_ = f.SetCellStyle(sheet, "A2", last, headerStyle)
	}
	_ = f.SetColWidth(sheet, "A", "A", 14)
	_ = f.SetColWidth(sheet, "B", "B", 30)
	_ = f.SetColWidth(sheet, "C", "C", 8)
	if lastCol > 3 {
		lastName, _ := excelize.ColumnNumberToName(lastCol)
		_ = f.SetColWidth(sheet, "D", lastName, 5)
	}

	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(filename, `"`, "")+`"`)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Cache-Control", "no-store")
	if err := f.Write(w); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menulis berkas Excel.")
	}
}

func (h *handler) exportRoster(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	year := httpx.QueryInt(r, "year", now.Year())
	month := httpx.QueryInt(r, "month", int(now.Month()))
	workBaseID, ok := h.bindWorkBase(w, r)
	if !ok {
		return
	}
	p, ok := h.periodFor(w, int64(year), int64(month))
	if !ok {
		return
	}

	ids := h.periodEmployeeIDs(p, workBaseID)
	employees := h.rosterEmployees(ids)
	allRows := h.loadRosterRows(p.Start, p.End, ids)

	perEmp := map[int64][]rosterRow{}
	for _, row := range allRows {
		perEmp[row.EmployeeID] = append(perEmp[row.EmployeeID], row)
	}
	picksByEmp := map[int64]map[string]*rosterRow{}
	for empID, rows := range perEmp {
		picksByEmp[empID] = groupRosterPicks(rows)
	}

	patternCodes := map[int64]string{}
	var pats []struct {
		ID   int64  `gorm:"column:id"`
		Code string `gorm:"column:code"`
	}
	h.deps.DB.Table("sch_work_patterns").Select("id, code").Where("deleted_at IS NULL").Scan(&pats)
	for _, pat := range pats {
		patternCodes[pat.ID] = pat.Code
	}

	startDate, _ := time.Parse("2006-01-02", p.Start)
	endDate, _ := time.Parse("2006-01-02", p.End)
	dates := dateStrings(startDate, endDate)

	matrix := rosterExportMatrix(p.Name, dates, employees, picksByEmp, patternCodes)
	filename := "Jadwal " + strings.TrimSpace(p.Name) + ".xlsx"
	writeRosterExportXLSX(w, filename, matrix)
}
