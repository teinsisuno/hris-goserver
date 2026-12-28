package attendance

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

func writeXLSX(w http.ResponseWriter, f *excelize.File, filename string) {
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(filename, `"`, "")+`"`)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Cache-Control", "no-store")
	if err := f.Write(w); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menulis berkas Excel.")
	}
}

func setRow(f *excelize.File, sheet string, row int, values []any) {
	for i, v := range values {
		cell, _ := excelize.CoordinatesToCellName(i+1, row)
		_ = f.SetCellValue(sheet, cell, v)
	}
}

func headerStyle(f *excelize.File) int {
	style, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E8EAED"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border: []excelize.Border{{Type: "left", Color: "D0D0D0", Style: 1},
			{Type: "right", Color: "D0D0D0", Style: 1},
			{Type: "top", Color: "D0D0D0", Style: 1},
			{Type: "bottom", Color: "D0D0D0", Style: 1}},
	})
	return style
}

func titleStyle(f *excelize.File) int {
	style, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 12},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	return style
}

// ─── GET /attendance/recap/export ───────────────────────────────────

func (h *handler) recapExport(w http.ResponseWriter, r *http.Request) {
	periodID, workBaseID, ok := h.validateRecapRequest(w, r)
	if !ok {
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	q := r.URL.Query()
	var departmentID int64
	if v := q.Get("department_id"); v != "" {
		departmentID, _ = strconv.ParseInt(v, 10, 64)
	}
	rows := h.recapRows(periodID, pb.Start, pb.End, workBaseID, q.Get("search"), departmentID, q["group_codes[]"])

	f := excelize.NewFile()
	defer f.Close()
	sheet := "Sheet1"
	_ = f.SetSheetName(sheet, "Resume Kehadiran")
	sheet = "Resume Kehadiran"
	title := "RESUME KEHADIRAN — " + strings.ToUpper(h.periodName(periodID)+" ("+pb.Start+" s/d "+pb.End+")")
	setRow(f, sheet, 1, []any{title})
	f.MergeCell(sheet, "A1", "O1")
	titleS := titleStyle(f)
	f.SetCellStyle(sheet, "A1", "A1", titleS)

	headers := []any{"No", "NIK", "Nama", "Departemen", "Hari Kerja", "Deduct", "Cuti", "Izin",
		"Sakit", "Absen", "Terlambat (mnt)", "LM", "LM Count", "Lembur", "OT Count"}
	setRow(f, sheet, 3, headers)
	hs := headerStyle(f)
	f.SetCellStyle(sheet, "A3", "O3", hs)

	for i, row := range rows {
		emp := row.Employee
		dept := ""
		if d, ok := emp["department"].(map[string]any); ok {
			dept = toString(d["name"])
		}
		late := row.Late
		if late < 0 {
			late = 0
		}
		setRow(f, sheet, i+4, []any{
			i + 1, toString(emp["employee_code"]), toString(emp["name"]), dept,
			row.HariKerja, row.DeductDay, row.Cuti, row.Izin, row.Sakit, row.Absen,
			late, row.LM, row.LMCount, row.Lembur, row.LemburCnt,
		})
	}
	for i := 1; i <= 15; i++ {
		col, _ := excelize.ColumnNumberToName(i)
		width := 10.0
		switch i {
		case 3:
			width = 26
		case 4:
			width = 20
		}
		f.SetColWidth(sheet, col, col, width)
	}
	filename := "Resume_Kehadiran_" + strings.ReplaceAll(h.periodName(periodID), " ", "_") + ".xlsx"
	writeXLSX(w, f, filename)
}

// ─── GET /attendance/prepare/overtime-summary/export ────────────────

func (h *handler) prepareOvertimeSummaryExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	wb, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	if wb == 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	startDate := q.Get("start_date")
	if startDate == "" {
		startDate = monthStart()
	}
	endDate := q.Get("end_date")
	if endDate == "" {
		endDate = monthEnd()
	}
	search := strings.TrimSpace(q.Get("search"))

	periodID, ok := h.queryPeriodID(w, q.Get("period_id"))
	if !ok {
		return
	}
	ids, err := h.overtimeEmployeeIDs(periodID, wb, startDate, endDate)
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{
			"success": false,
			"message": "Gagal memuat karyawan periode.",
		})
		return
	}
	label, groupCodes := overtimeGroupParams(r)
	listIDs, groupClause, groupArgs := h.applyOvertimeGroupFilter(ids, periodID, wb, label, groupCodes)
	where := []string{"e.deleted_at IS NULL"}
	args := []any{}
	if len(listIDs) == 0 {
		where = append(where, "1=0")
	} else {
		where = append(where, "e.id IN ?")
		args = append(args, listIDs)
	}
	if search != "" {
		where = append(where, "(e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ? OR e.nik LIKE ?)")
		s := "%" + search + "%"
		args = append(args, s, s, s, s)
	}
	if groupClause != "" {
		where = append(where, groupClause)
		args = append(args, groupArgs...)
	}
	var employees []employeeRow
	h.deps.DB.Raw(`SELECT e.id, e.name, e.nip, e.employee_code, e.no_urut FROM employees e
		WHERE `+strings.Join(where, " AND ")+` ORDER BY e.employee_code`, args...).Scan(&employees)

	empIDs := []int64{}
	for _, e := range employees {
		empIDs = append(empIDs, e.ID)
	}

	// TOTAL LEMBUR = total LM + total lembur HB dalam jam (sama dengan kolom
	// Total Lembur di tabel: (lm_count + overtime_count) / 60).
	agg := map[int64]int{}
	if len(empIDs) > 0 {
		var rows []struct {
			EmployeeID    int64 `gorm:"column:employee_id"`
			LMCount       int   `gorm:"column:lm_count"`
			OvertimeCount int   `gorm:"column:overtime_count"`
		}
		h.deps.DB.Raw(`SELECT employee_id, lm_count, overtime_count
			FROM att_prepares WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL`,
			empIDs, startDate, endDate).Scan(&rows)
		for _, row := range rows {
			agg[row.EmployeeID] += row.LMCount + row.OvertimeCount
		}
	}

	uangMakanTotals := map[int64]float64{}
	lemburNominalTotals := map[int64]float64{}
	if periodID > 0 && len(empIDs) > 0 {
		var rows []struct {
			EmployeeID int64   `gorm:"column:employee_id"`
			Nominal    float64 `gorm:"column:nominal"`
			Komponen   []byte  `gorm:"column:komponen"`
		}
		h.deps.DB.Raw(`SELECT employee_id, nominal, komponen FROM employee_overtime
			WHERE pay_periode_id = ? AND employee_id IN ? AND deleted_at IS NULL`,
			periodID, empIDs).Scan(&rows)
		for _, row := range rows {
			komp := jsonBytesToMap(row.Komponen)
			switch moneyClass(komp) {
			case "uang_makan":
				uangMakanTotals[row.EmployeeID] += row.Nominal
			case "lembur":
				lemburNominalTotals[row.EmployeeID] += row.Nominal
			}
		}
	}

	exportRows := make(map[int64]overtimeSummaryExportRow, len(employees))
	for _, e := range employees {
		exportRows[e.ID] = overtimeSummaryExportRow{
			NIP:         e.nipOrCode(),
			Name:        e.Name,
			TotalLembur: overtimeMinutesToHours(agg[e.ID]),
			UM:          roundTwo(uangMakanTotals[e.ID]),
			OV:          roundTwo(lemburNominalTotals[e.ID]),
		}
	}

	// Section laporan mengikuti tab Group di Pengaturan (hitung-lembur-group).
	// Snapshot periode dipakai bila ada; tanpa periode jatuh ke keanggotaan live.
	groupLabel, tabs := parseOvertimeGroupTabs(h.pageConfig("hitung-lembur-group"))
	var codesByEmp map[int64][]string
	if periodID > 0 {
		codesByEmp = groupCodesForLabel(h.periodGroupEntriesByEmployee(periodID, wb), groupLabel)
	} else {
		codesByEmp = h.liveGroupCodesByEmployee(empIDs, groupLabel)
	}
	sections := buildOvertimeSummarySections(employees, exportRows, codesByEmp, tabs,
		strings.TrimSpace(q.Get("group_tab_id")))

	periodLabel := formatDateLabel(startDate) + " - " + formatDateLabel(endDate)
	subtitle := "PERIODE: " + strings.ToUpper(periodLabel)
	var workBase struct {
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	h.deps.DB.Raw(`SELECT code, name FROM work_bases WHERE id = ?`, wb).Scan(&workBase)
	if wbLabel := strings.TrimSpace(strings.TrimSpace(workBase.Code+" — "+workBase.Name)); wbLabel != "" {
		subtitle += " · " + wbLabel
	}

	f := buildOvertimeSummaryWorkbook("HITUNG LEMBUR & UANG MAKAN", subtitle, sections)
	defer f.Close()
	filename := "Rekap_Hitung_Lembur_" + strings.ReplaceAll(startDate, "-", "") + "_" +
		strings.ReplaceAll(endDate, "-", "") + ".xlsx"
	writeXLSX(w, f, filename)
}

func formatDateLabel(d string) string {
	t, ok := parseDate(d)
	if !ok {
		return d
	}
	return t.Format("02 Jan 2006")
}

// ─── GET /attendance/prepare/overtime-detail/export ─────────────────

func (h *handler) prepareOvertimeDetailExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	employeeID, _ := strconv.ParseInt(q.Get("employee_id"), 10, 64)
	if employeeID == 0 {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": "Employee ID required"})
		return
	}
	startDate := q.Get("start_date")
	if startDate == "" {
		startDate = monthStart()
	}
	endDate := q.Get("end_date")
	if endDate == "" {
		endDate = monthEnd()
	}
	emp, ok := h.employeesByIDs([]int64{employeeID})[employeeID]
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Employee not found")
		return
	}
	var days []prepareRow
	h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
		WHERE employee_id = ? AND date >= ? AND date <= ? AND deleted_at IS NULL ORDER BY date`,
		employeeID, startDate, endDate).Scan(&days)

	periodLabel := formatDateLabel(startDate) + " - " + formatDateLabel(endDate)
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Sheet1"
	_ = f.SetSheetName(sheet, "Detail Lembur")
	sheet = "Detail Lembur"
	setRow(f, sheet, 1, []any{"DETAIL LEMBUR — " + strings.ToUpper(emp.Name)})
	setRow(f, sheet, 2, []any{"PERIODE: " + strings.ToUpper(periodLabel)})
	f.MergeCell(sheet, "A1", "H1")
	f.MergeCell(sheet, "A2", "H2")
	ts := titleStyle(f)
	f.SetCellStyle(sheet, "A1", "A1", ts)
	f.SetCellStyle(sheet, "A2", "A2", ts)
	setRow(f, sheet, 4, []any{"Tanggal", "In", "Out", "LM (Menit)", "Total L/M (Menit)",
		"Lembur HB (Menit)", "Total LHB (Menit)", "Total Lembur (Menit)"})
	f.SetCellStyle(sheet, "A4", "H4", headerStyle(f))

	for i, day := range days {
		t, _ := parseDate(day.Date)
		dayName := []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}[t.Weekday()]
		isHoliday := day.Status == "libur" || day.Status == "off" || t.Weekday() == time.Sunday
		label := t.Format("02 Jan 2006") + " (" + dayName + ")"
		if isHoliday {
			label += " [Libur/Off]"
		}
		checkIn, checkOut := "--:--", "--:--"
		if day.CheckIn.Valid {
			checkIn = day.CheckIn.Time.Format("15:04")
		}
		if day.CheckOut.Valid {
			checkOut = day.CheckOut.Time.Format("15:04")
		}
		setRow(f, sheet, i+5, []any{
			label, checkIn, checkOut, day.LM, day.LMCount, day.Overtime, day.OvertimeCount,
			day.LMCount + day.OvertimeCount,
		})
	}
	filename := "Detail_Lembur_" + sanitizeExcelName(emp.Name) + "_" +
		strings.ReplaceAll(startDate, "-", "") + "_" + strings.ReplaceAll(endDate, "-", "") + ".xlsx"
	writeXLSX(w, f, filename)
}

func sanitizeExcelName(s string) string {
	out := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, s)
	return out
}

// ─── GET /attendance/prepare/overtime-roster/export ─────────────────

func (h *handler) prepareRosterExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	wb, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	if wb == 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	startDate := q.Get("start_date")
	if startDate == "" {
		startDate = monthStart()
	}
	endDate := q.Get("end_date")
	if endDate == "" {
		endDate = monthEnd()
	}
	search := strings.TrimSpace(q.Get("search"))
	dates := datesBetween(startDate, endDate)

	periodID, ok := h.queryPeriodID(w, q.Get("period_id"))
	if !ok {
		return
	}
	ids, err := h.overtimeEmployeeIDs(periodID, wb, startDate, endDate)
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{
			"success": false,
			"message": "Gagal memuat karyawan periode.",
		})
		return
	}
	label, groupCodes := overtimeGroupParams(r)
	listIDs, groupClause, groupArgs := h.applyOvertimeGroupFilter(ids, periodID, wb, label, groupCodes)
	where := []string{"e.deleted_at IS NULL"}
	args := []any{}
	if len(listIDs) == 0 {
		where = append(where, "1=0")
	} else {
		where = append(where, "e.id IN ?")
		args = append(args, listIDs)
	}
	if search != "" {
		where = append(where, "(e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ? OR e.nik LIKE ?)")
		s := "%" + search + "%"
		args = append(args, s, s, s, s)
	}
	if groupClause != "" {
		where = append(where, groupClause)
		args = append(args, groupArgs...)
	}
	var employees []employeeRow
	h.deps.DB.Raw(`SELECT e.id, e.name, e.nip, e.employee_code, e.no_urut FROM employees e
		WHERE `+strings.Join(where, " AND ")+` ORDER BY e.employee_code`, args...).Scan(&employees)

	empIDs := []int64{}
	for _, e := range employees {
		empIDs = append(empIDs, e.ID)
	}
	prepares := map[string]prepareRow{}
	if len(empIDs) > 0 {
		var rows []prepareRow
		h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
			WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL`,
			empIDs, startDate, endDate).Scan(&rows)
		for _, p := range rows {
			prepares[strconv.FormatInt(p.EmployeeID, 10)+"|"+p.Date] = p
		}
	}

	periodLabel := formatDateLabel(startDate) + " - " + formatDateLabel(endDate)
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Sheet1"
	_ = f.SetSheetName(sheet, "Roster")
	sheet = "Roster"
	setRow(f, sheet, 1, []any{"ROSTER ABSENSI & LEMBUR"})
	setRow(f, sheet, 2, []any{"PERIODE: " + strings.ToUpper(periodLabel)})
	headerRow := []any{"Nama Karyawan", "NIP"}
	dayNames := []string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}
	for _, d := range dates {
		t, _ := parseDate(d)
		label := t.Format("02/01") + " " + dayNames[t.Weekday()]
		headerRow = append(headerRow, label, label+" OT")
	}
	setRow(f, sheet, 4, headerRow)
	lastCol, _ := excelize.ColumnNumberToName(len(headerRow))
	f.SetCellStyle(sheet, "A4", lastCol+"4", headerStyle(f))

	for i, e := range employees {
		row := []any{e.Name, e.NIP.String}
		for _, d := range dates {
			p, ok := prepares[strconv.FormatInt(e.ID, 10)+"|"+d]
			if !ok {
				row = append(row, "A", 0)
				continue
			}
			status := shortRosterStatus(p.Status)
			isSunday := isSundayStr(d)
			isHoliday := p.Status == "libur" || p.Status == "off"
			minutes := p.Overtime
			if isSunday || isHoliday {
				minutes = p.LM
			}
			row = append(row, status, math.Round(float64(minutes)/6)/10)
		}
		setRow(f, sheet, i+5, row)
	}
	filename := "Roster_Absensi_Lembur_" + strings.ReplaceAll(startDate, "-", "") + "_" +
		strings.ReplaceAll(endDate, "-", "") + ".xlsx"
	writeXLSX(w, f, filename)
}

func shortRosterStatus(status string) string {
	switch status {
	case "hadir":
		return "H"
	case "absent":
		return "A"
	case "libur":
		return "L"
	case "off":
		return "OFF"
	case "ct", "cth", "cti", "ctm":
		return "CT"
	case "ckm":
		return "CKM"
	case "imt":
		return "IMT"
	case "ipa":
		return "IPA"
	case "itm":
		return "ITM"
	case "skt":
		return "SKT"
	}
	if status == "" {
		return "A"
	}
	s := strings.ToUpper(status)
	if len(s) > 3 {
		s = s[:3]
	}
	return s
}

// ─── GET /attendance/consecutive/export ────────────────────────────

func (h *handler) consecutiveExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	where := []string{"c.deleted_at IS NULL"}
	args := []any{}
	periodName := ""
	if v := q.Get("leave_period_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			if period, err := h.leave.PeriodByID(id); err == nil && period != nil {
				start := period.StartDate.Format("2006-01-02")
				end := period.EndDate.Format("2006-01-02")
				if start != "" && end != "" {
					where = append(where, `(c.start_date BETWEEN ? AND ? OR c.end_date BETWEEN ? AND ? OR (c.start_date <= ? AND c.end_date >= ?))`)
					args = append(args, start, end, start, end, start, end)
					periodName = period.Name
				}
			}
		}
	} else if v := q.Get("pay_period_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			if pb := h.periodBounds(id); pb != nil {
				where = append(where, `(c.start_date BETWEEN ? AND ? OR c.end_date BETWEEN ? AND ? OR (c.start_date <= ? AND c.end_date >= ?))`)
				args = append(args, pb.Start, pb.End, pb.Start, pb.End, pb.Start, pb.End)
				periodName = h.periodName(id)
			}
		}
	}
	if v := q.Get("employee_id"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			where = append(where, "c.employee_id = ?")
			args = append(args, n)
		}
	}
	if v := q.Get("type"); v != "" {
		where = append(where, "c.type = ?")
		args = append(args, v)
	}
	var rows []consecutiveRow
	h.deps.DB.Raw(`SELECT c.id, c.uuid, c.employee_id, DATE_FORMAT(c.start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(c.end_date,'%Y-%m-%d') AS end_date, c.total_days, c.type, c.status,
		c.notes, c.created_at, c.updated_at FROM att_consecutive_days c WHERE `+
		strings.Join(where, " AND ")+` ORDER BY c.start_date DESC, c.employee_id`, args...).Scan(&rows)

	empIDs := []int64{}
	for _, row := range rows {
		empIDs = append(empIDs, row.EmployeeID)
	}
	emps := h.employeesByIDs(empIDs)

	f := excelize.NewFile()
	defer f.Close()
	sheet := "Sheet1"
	_ = f.SetSheetName(sheet, "Consecutive Day")
	sheet = "Consecutive Day"
	setRow(f, sheet, 1, []any{"REKAP CONSECUTIVE DAY"})
	f.MergeCell(sheet, "A1", "H1")
	f.SetCellStyle(sheet, "A1", "A1", titleStyle(f))
	if periodName != "" {
		setRow(f, sheet, 2, []any{"Periode: " + periodName})
		f.MergeCell(sheet, "A2", "H2")
	}
	headerRow := 4
	setRow(f, sheet, headerRow, []any{"No", "NIP", "Nama Karyawan", "Tipe", "Dari", "Sampai", "Hari", "Catatan"})
	f.SetCellStyle(sheet, "A4", "H4", headerStyle(f))
	for i, row := range rows {
		emp := emps[row.EmployeeID]
		nip := emp.nipOrCode()
		if nip == "" {
			nip = "-"
		}
		name := emp.Name
		if name == "" {
			name = "-"
		}
		typ := "Hadir"
		if row.Type == "absent" {
			typ = "Absen"
		}
		notes := ""
		if row.Notes.Valid {
			notes = row.Notes.String
		}
		setRow(f, sheet, i+5, []any{i + 1, nip, name, typ, row.StartDate, row.EndDate, row.TotalDays, notes})
	}
	filename := "Consecutive_Day"
	if periodName != "" {
		filename += "_" + strings.ReplaceAll(periodName, " ", "_")
	}
	writeXLSX(w, f, filename+".xlsx")
}
