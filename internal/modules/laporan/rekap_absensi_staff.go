package laporan

import (
	"fmt"
	"net/http"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
	attendancemodule "hris/internal/modules/attendance"
	schedulemodule "hris/internal/modules/schedule"
)

type rekapAbsensiStaffDate struct {
	Date      string `json:"date"`
	Day       string `json:"day"`
	DayName   string `json:"day_name"`
	IsWeekend bool   `json:"is_weekend"`
}

type rekapAbsensiStaffCell struct {
	Status      string   `json:"status"`
	IsHoliday   bool     `json:"is_holiday"`
	HolidayName string   `json:"holiday_name"`
	Jam         *float64 `json:"jam"`
	UangMakan   float64  `json:"uang_makan"`
	Insentif    float64  `json:"insentif"`
}

type rekapAbsensiStaffRow struct {
	ID             int64                            `json:"id"`
	EmployeeCode   string                           `json:"employee_code"`
	Name           string                           `json:"name"`
	Attendance     map[string]rekapAbsensiStaffCell `json:"attendance"`
	TotalJam       float64                          `json:"total_jam"`
	TotalUangMakan float64                          `json:"total_uang_makan"`
	TotalInsentif  float64                          `json:"total_insentif"`
}

type rekapAbsensiStaffTotals struct {
	Count          int     `json:"count"`
	TotalJam       float64 `json:"total_jam"`
	TotalUangMakan float64 `json:"total_uang_makan"`
	TotalInsentif  float64 `json:"total_insentif"`
}

type rekapAbsensiStaffSummary struct {
	Members     int `json:"members"`
	WithData    int `json:"with_data"`
	WithoutData int `json:"without_data"`
}

type rekapAbsensiStaffResult struct {
	Dates        []rekapAbsensiStaffDate
	Rows         []rekapAbsensiStaffRow
	Totals       rekapAbsensiStaffTotals
	Summary      rekapAbsensiStaffSummary
	ShowInsentif bool
	StartDate    string
	EndDate      string
}

func rekapAbsensiStaffDayNameID(t time.Time) string {
	names := []string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}
	return names[int(t.Weekday())]
}

// mapRekapAbsensiStatus mengikuti mapAttendanceStatus laporan kehadiran lama.
func mapRekapAbsensiStatus(status string, isHoliday bool) string {
	status = lowerTrim(status)
	switch {
	case (status == "hadir" || status == "lembur") && isHoliday:
		return "L"
	case status == "hadir" || status == "lembur":
		return "H"
	case status == "absent":
		return "A"
	case status == "libur" || status == "off":
		return "Off"
	case status == "skt" || status == "sakit":
		return "S"
	case hasPrefix(status, "c"):
		return "C"
	case status == "imt" || status == "ipa":
		if isHoliday {
			return "L"
		}
		return "H"
	case hasPrefix(status, "i"):
		return "I"
	default:
		return "-"
	}
}

// small string helpers kept local to avoid importing strings for two calls.
func lowerTrim(v string) string {
	start, end := 0, len(v)
	for start < end && (v[start] == ' ' || v[start] == '\t' || v[start] == '\n' || v[start] == '\r') {
		start++
	}
	for end > start && (v[end-1] == ' ' || v[end-1] == '\t' || v[end-1] == '\n' || v[end-1] == '\r') {
		end--
	}
	out := []byte(v[start:end])
	for i, b := range out {
		if b >= 'A' && b <= 'Z' {
			out[i] = b + ('a' - 'A')
		}
	}
	return string(out)
}

func hasPrefix(v, prefix string) bool {
	return len(v) >= len(prefix) && v[:len(prefix)] == prefix
}

func absensiStaffRound1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

// rekapAbsensiStaffUangMakan menambahkan revisi manual karyawan periode
// (employee_period_members.revisi) ke total uang makan per karyawan.
func rekapAbsensiStaffUangMakan(base, revisi float64) float64 {
	return round2(base + revisi)
}

func (h *handler) buildRekapAbsensiStaff(f *filters) rekapAbsensiStaffResult {
	res := rekapAbsensiStaffResult{
		Dates: []rekapAbsensiStaffDate{},
		Rows:  []rekapAbsensiStaffRow{},
	}

	start, end := h.periodDateRange(f.Period)
	if start == "" || end == "" || end < start {
		return res
	}
	res.StartDate, res.EndDate = start, end

	dateRange := absensiStaffDateRange(start, end)
	for _, d := range dateRange {
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			continue
		}
		res.Dates = append(res.Dates, rekapAbsensiStaffDate{
			Date:      d,
			Day:       t.Format("02"),
			DayName:   rekapAbsensiStaffDayNameID(t),
			IsWeekend: t.Weekday() == time.Sunday,
		})
	}

	employees := h.loadAbsensiStaffEmployees(f)
	if len(employees) == 0 || len(dateRange) == 0 {
		return res
	}

	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}

	type prepRow struct {
		Status   string
		LM       int
		Overtime int
	}
	prepares := map[int64]map[string]prepRow{}
	if rows, err := attendancemodule.NewReadService(h.d.DB).PreparesRange(ids, start, end); err == nil {
		for _, r := range rows {
			if prepares[r.EmployeeID] == nil {
				prepares[r.EmployeeID] = map[string]prepRow{}
			}
			prepares[r.EmployeeID][r.Date] = prepRow{Status: r.Status, LM: r.LM, Overtime: r.Overtime}
		}
	}

	type overtimeCell struct {
		Nominal  float64
		Insentif float64
	}
	overtimes := map[int64]map[string]overtimeCell{}
	if rows, err := attendancemodule.NewReadService(h.d.DB).OvertimeRange(f.PeriodID, ids, start, end); err == nil {
		for _, r := range rows {
			if overtimes[r.EmployeeID] == nil {
				overtimes[r.EmployeeID] = map[string]overtimeCell{}
			}
			cell := overtimes[r.EmployeeID][r.Date]
			cell.Nominal += r.Nominal
			cell.Insentif += r.Insentif
			overtimes[r.EmployeeID][r.Date] = cell
		}
	}

	holidays := map[string]string{}
	if rows, err := schedulemodule.NewReadService(h.d.DB).HolidaysBetween(start, end); err == nil {
		for _, r := range rows {
			holidays[r.Date] = r.Name
		}
	}

	revisi := map[int64]float64{}
	if f.PeriodID > 0 && f.WorkBaseID > 0 {
		var rows []struct {
			EmployeeID int64   `gorm:"column:employee_id"`
			Revisi     float64 `gorm:"column:revisi"`
		}
		if err := h.d.DB.Raw(`SELECT employee_id, COALESCE(revisi, 0) AS revisi
			FROM employee_period_members
			WHERE pay_period_id = ? AND work_base_id = ?`, f.PeriodID, f.WorkBaseID).Scan(&rows).Error; err == nil {
			for _, r := range rows {
				revisi[r.EmployeeID] = r.Revisi
			}
		}
	}

	for i := range employees {
		emp := &employees[i]
		empPrepares := prepares[emp.ID]
		empOvertimes := overtimes[emp.ID]
		row := rekapAbsensiStaffRow{
			ID: emp.ID, EmployeeCode: emp.EmployeeCode, Name: emp.Name,
			Attendance: make(map[string]rekapAbsensiStaffCell, len(dateRange)),
		}
		totalJam := 0.0
		totalUang := 0.0
		totalInsentif := 0.0

		for _, date := range dateRange {
			t, _ := time.Parse("2006-01-02", date)
			isWeekend := t.Weekday() == time.Sunday
			holidayName, hasHoliday := holidays[date]
			isHoliday := isWeekend || hasHoliday

			prep, hasPrep := empPrepares[date]
			ovt, hasOvt := empOvertimes[date]

			status := "-"
			if hasPrep {
				status = mapRekapAbsensiStatus(prep.Status, isHoliday)
			} else if isHoliday {
				status = "Off"
			}

			minutes := 0
			if isHoliday {
				if hasPrep {
					minutes = prep.LM
				}
			} else if hasPrep {
				minutes = prep.Overtime
			}

			var jam *float64
			if hasPrep && minutes > 0 {
				value := absensiStaffRound1(float64(minutes) / 60)
				jam = &value
			}

			uangMakan, insentif := 0.0, 0.0
			if hasOvt {
				uangMakan = ovt.Nominal
				insentif = ovt.Insentif
			}
			totalJam += float64(minutes) / 60
			totalUang += uangMakan
			totalInsentif += insentif

			row.Attendance[date] = rekapAbsensiStaffCell{
				Status:      status,
				IsHoliday:   isHoliday,
				HolidayName: holidayName,
				Jam:         jam,
				UangMakan:   round2(uangMakan),
				Insentif:    round2(insentif),
			}
		}

		row.TotalJam = absensiStaffRound1(totalJam)
		row.TotalUangMakan = rekapAbsensiStaffUangMakan(totalUang, revisi[emp.ID])
		row.TotalInsentif = round2(totalInsentif)
		if row.TotalInsentif > 0 {
			res.ShowInsentif = true
		}
		res.Totals.Count++
		res.Totals.TotalJam += row.TotalJam
		res.Totals.TotalUangMakan += row.TotalUangMakan
		res.Totals.TotalInsentif += row.TotalInsentif

		res.Summary.Members++
		if len(empPrepares) > 0 {
			res.Summary.WithData++
		} else {
			res.Summary.WithoutData++
		}
		res.Rows = append(res.Rows, row)
	}
	res.Totals.TotalJam = absensiStaffRound1(res.Totals.TotalJam)
	res.Totals.TotalUangMakan = round2(res.Totals.TotalUangMakan)
	res.Totals.TotalInsentif = round2(res.Totals.TotalInsentif)
	return res
}

func (h *handler) rekapAbsensiStaffData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap absensi staff")
	if !ok {
		return
	}
	res := h.buildRekapAbsensiStaff(f)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success":       true,
		"dates":         res.Dates,
		"data":          res.Rows,
		"totals":        res.Totals,
		"summary":       res.Summary,
		"show_insentif": res.ShowInsentif,
		"period":        h.payrollPeriodPayload(f.Period, ""),
	})
}

func (h *handler) rekapAbsensiStaffExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap absensi staff")
	if !ok {
		return
	}
	res := h.buildRekapAbsensiStaff(f)
	if len(res.Rows) == 0 || len(res.Dates) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data rekap absensi staff untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Rekap_Absensi_Staff_" + f.WorkBase.Code + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeRekapAbsensiStaffWorkbook(w, f.Period, res, filename)
}

func (h *handler) writeRekapAbsensiStaffWorkbook(w http.ResponseWriter, p *period, res rekapAbsensiStaffResult, filename string) {
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	h.buildRekapAbsensiStaffSheet(x, "Rekap Absensi Staff", p, res)
	h.sendWorkbook(w, x, filename)
}

func (h *handler) buildRekapAbsensiStaffSheet(x *excelize.File, sheet string, p *period, res rekapAbsensiStaffResult) {
	prepareSheetName(x, sheet)

	border := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
	titleStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	subTitleStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 11},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	headStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9},
		Border:    border,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	cellCenter, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	cellLeft, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	cellMoney, _ := x.NewStyle(&excelize.Style{
		Border:       border,
		CustomNumFmt: strPtr("#,##0"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	cellDecimal, _ := x.NewStyle(&excelize.Style{
		Border:       border,
		CustomNumFmt: strPtr("#,##0.0"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	totalLabel, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Border:    border,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	totalDecimal, _ := x.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true},
		Border:       border,
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		CustomNumFmt: strPtr("#,##0.0"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	totalMoney, _ := x.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true},
		Border:       border,
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		CustomNumFmt: strPtr("#,##0"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})

	perDay := 1 // Status (kolom OT/LM per hari disembunyikan)
	if res.ShowInsentif {
		perDay = 2 // Status + Uang Makan (mengikuti laporan kehadiran lama)
	}
	tailCount := 3 // Total Jam, Total UM, Total Insentif
	lastCol := 3 + len(res.Dates)*perDay + tailCount

	// Judul (3 baris seperti laporan kehadiran lama)
	titles := []string{"LAPORAN KEHADIRAN", "REKAP ABSENSI STAFF", p.Name}
	for i, title := range titles {
		row := i + 1
		_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", row), title)
		_ = x.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", colName(lastCol), row))
		style := titleStyle
		if i > 0 {
			style = subTitleStyle
		}
		_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", colName(lastCol), row), style)
	}

	// Header baris 4-5
	headerRow := 4
	_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", headerRow), "No")
	_ = x.SetCellValue(sheet, fmt.Sprintf("B%d", headerRow), "Kode")
	_ = x.SetCellValue(sheet, fmt.Sprintf("C%d", headerRow), "Nama")
	_ = x.MergeCell(sheet, fmt.Sprintf("A%d", headerRow), fmt.Sprintf("A%d", headerRow+1))
	_ = x.MergeCell(sheet, fmt.Sprintf("B%d", headerRow), fmt.Sprintf("B%d", headerRow+1))
	_ = x.MergeCell(sheet, fmt.Sprintf("C%d", headerRow), fmt.Sprintf("C%d", headerRow+1))

	for i, d := range res.Dates {
		startCol := 4 + i*perDay
		endCol := startCol + perDay - 1
		_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(startCol), headerRow), fmt.Sprintf("%s %s", d.DayName, d.Day))
		_ = x.MergeCell(sheet, fmt.Sprintf("%s%d", colName(startCol), headerRow), fmt.Sprintf("%s%d", colName(endCol), headerRow))
		_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(startCol), headerRow+1), "Status")
		if res.ShowInsentif {
			_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(startCol+1), headerRow+1), "Uang Makan")
		}
	}

	tailStart := 4 + len(res.Dates)*perDay
	tailHeaders := []string{"Total Jam", "Total UM", "Total Insentif"}
	for i, title := range tailHeaders {
		col := tailStart + i
		_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(col), headerRow), title)
		_ = x.MergeCell(sheet, fmt.Sprintf("%s%d", colName(col), headerRow), fmt.Sprintf("%s%d", colName(col), headerRow+1))
	}
	_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", headerRow), fmt.Sprintf("%s%d", colName(lastCol), headerRow+1), headStyle)
	_ = x.SetRowHeight(sheet, headerRow, 30)
	_ = x.SetRowHeight(sheet, headerRow+1, 24)

	dataStart := headerRow + 2
	rowNum := dataStart
	for i, row := range res.Rows {
		_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), i+1)
		_ = x.SetCellValue(sheet, fmt.Sprintf("B%d", rowNum), row.EmployeeCode)
		_ = x.SetCellValue(sheet, fmt.Sprintf("C%d", rowNum), row.Name)
		for j, d := range res.Dates {
			startCol := 4 + j*perDay
			cell := row.Attendance[d.Date]
			_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(startCol), rowNum), cell.Status)
			if res.ShowInsentif {
				_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(startCol+1), rowNum), cell.UangMakan)
			}
		}
		_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(tailStart), rowNum), row.TotalJam)
		_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(tailStart+1), rowNum), row.TotalUangMakan)
		_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", colName(tailStart+2), rowNum), row.TotalInsentif)

		_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("A%d", rowNum), cellCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("B%d", rowNum), fmt.Sprintf("C%d", rowNum), cellLeft)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("D%d", rowNum), fmt.Sprintf("%s%d", colName(lastCol), rowNum), cellCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("%s%d", colName(tailStart), rowNum), fmt.Sprintf("%s%d", colName(tailStart), rowNum), cellDecimal)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("%s%d", colName(tailStart+1), rowNum), fmt.Sprintf("%s%d", colName(lastCol), rowNum), cellMoney)
		rowNum++
	}

	// Baris TOTAL
	totalRow := rowNum
	_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", totalRow), "TOTAL")
	_ = x.MergeCell(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("C%d", totalRow))
	lastData := dataStart + len(res.Rows) - 1
	for col := tailStart; col <= lastCol; col++ {
		letter := colName(col)
		if len(res.Rows) > 0 {
			_ = x.SetCellFormula(sheet, fmt.Sprintf("%s%d", letter, totalRow),
				fmt.Sprintf("SUM(%s%d:%s%d)", letter, dataStart, letter, lastData))
		} else {
			_ = x.SetCellValue(sheet, fmt.Sprintf("%s%d", letter, totalRow), 0)
		}
	}
	_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("%s%d", colName(lastCol), totalRow), totalLabel)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("%s%d", colName(tailStart), totalRow), fmt.Sprintf("%s%d", colName(tailStart), totalRow), totalDecimal)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("%s%d", colName(tailStart+1), totalRow), fmt.Sprintf("%s%d", colName(lastCol), totalRow), totalMoney)

	// Lebar kolom & freeze
	_ = x.SetColWidth(sheet, "A", "A", 5)
	_ = x.SetColWidth(sheet, "B", "B", 12)
	_ = x.SetColWidth(sheet, "C", "C", 26)
	for i := range res.Dates {
		startCol := 4 + i*perDay
		_ = x.SetColWidth(sheet, colName(startCol), colName(startCol), 7)
		if perDay >= 2 {
			_ = x.SetColWidth(sheet, colName(startCol+1), colName(startCol+1), 10)
		}
	}
	_ = x.SetColWidth(sheet, colName(tailStart), colName(tailStart), 10)
	_ = x.SetColWidth(sheet, colName(tailStart+1), colName(lastCol), 12)
	freezeAt(x, sheet, fmt.Sprintf("D%d", dataStart))
}
