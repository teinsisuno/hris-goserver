package leave

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type recapTransaction struct {
	Nip           *string  `gorm:"column:nip"`
	Name          string   `gorm:"column:name"`
	Department    string   `gorm:"column:department"`
	StartDate     string   `gorm:"column:start_date"`
	EndDate       string   `gorm:"column:end_date"`
	SubmittedDate string   `gorm:"column:submitted_date"`
	SubmittedAt   string   `gorm:"column:submitted_at"`
	TanggalMasuk  *string  `gorm:"column:tanggal_masuk"`
	Days          float64  `gorm:"column:days_requested"`
	Code          string   `gorm:"column:code"`
	TypeName      string   `gorm:"column:type_name"`
	Sisa          *float64 `gorm:"column:sisa_cuti"`
}

func (h *handler) recapTransactions(report *RecapReport) []recapTransaction {
	out := []recapTransaction{}
	if len(report.Employees) == 0 {
		return out
	}
	ids := make([]int64, 0, len(report.Employees))
	for _, e := range report.Employees {
		ids = append(ids, e.EmployeeID)
	}
	q := h.db().Table("leave_requests r").
		Select(`e.nip, e.name, COALESCE(d.name,'-') AS department,
			DATE_FORMAT(r.start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(r.end_date,'%Y-%m-%d') AS end_date,
			COALESCE(DATE_FORMAT(r.submitted_at,'%Y-%m-%d'), DATE_FORMAT(r.created_at,'%Y-%m-%d')) AS submitted_date,
			COALESCE(DATE_FORMAT(r.submitted_at,'%Y-%m-%d %H:%i'), DATE_FORMAT(r.created_at,'%Y-%m-%d %H:%i')) AS submitted_at,
			JSON_UNQUOTE(JSON_EXTRACT(r.note,'$.tanggal_masuk')) AS tanggal_masuk,
			r.days_requested, lt.code, lt.name AS type_name, r.sisa_cuti`).
		Joins("JOIN employees e ON e.id = r.employee_id").
		Joins("JOIN leave_types lt ON lt.id = r.leave_type_id").
		Joins(`LEFT JOIN employee_work_histories wh ON wh.id = (
			SELECT wh2.id FROM employee_work_histories wh2
			WHERE wh2.employee_id = r.employee_id AND wh2.deleted_at IS NULL
			  AND wh2.start_date <= r.start_date
			ORDER BY wh2.start_date DESC, wh2.id DESC LIMIT 1)`).
		Joins("LEFT JOIN departments d ON d.id = wh.department_id").
		Where("r.deleted_at IS NULL AND r.status = 'approved' AND r.employee_id IN ?", ids).
		Where("r.start_date <= ? AND r.end_date >= ?", report.EndDate, report.StartDate)
	if report.Category == "leave" {
		q = q.Where("lt.category IN ?", []string{"leave", "sick", "special"})
	} else if report.Category != "" {
		q = q.Where("lt.category = ?", report.Category)
	}
	q.Order("e.name, r.start_date, r.id").Scan(&out)
	return out
}

func recapHeaderColumns(report *RecapReport) (months []string, codes []RecapCodeTotal) {
	months = report.Months
	for _, code := range report.Codes {
		if code.Code != "CT" {
			codes = append(codes, code)
		}
	}
	return months, codes
}

func writeRecapCSV(w interface{ Write([]byte) (int, error) }, report *RecapReport) error {
	buf := &bytes.Buffer{}
	buf.WriteString("\xEF\xBB\xBF") // Excel-friendly UTF-8 BOM.
	cw := csv.NewWriter(buf)
	months, codes := recapHeaderColumns(report)
	header := []string{"No", "NIP", "Nama", "Departemen", "Tgl Masuk", "Masa Kerja (bulan)", "Hak Cuti", "Sisa Cuti", "Terpakai", "Menunggu"}
	header = append(header, months...)
	for _, code := range codes {
		header = append(header, code.Name)
	}
	header = append(header, "Paid", "Unpaid", "Total Hari")
	if err := cw.Write(header); err != nil {
		return err
	}
	for i, row := range report.Employees {
		nip := ""
		if row.Nip != nil {
			nip = *row.Nip
		}
		values := []string{
			strconv.Itoa(i + 1), nip, row.Name, row.DepartmentName, row.JoinDate,
			strconv.Itoa(row.ServiceMonths), formatCSVNumber(row.Entitlement), formatCSVNumber(row.Balance),
			formatCSVNumber(row.Used), formatCSVNumber(row.Pending),
		}
		for _, month := range months {
			values = append(values, formatCSVNumber(row.Monthly[month]))
		}
		for _, code := range codes {
			values = append(values, formatCSVNumber(row.ByCode[code.Code].Days))
		}
		values = append(values, formatCSVNumber(row.PaidDays), formatCSVNumber(row.UnpaidDays), formatCSVNumber(row.TotalDays))
		if err := cw.Write(values); err != nil {
			return err
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}

func formatCSVNumber(v float64) string {
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func recPeriodSubtitle(companyName, workBaseName string, report *RecapReport) string {
	parts := []string{}
	if companyName != "" {
		parts = append(parts, companyName)
	}
	if workBaseName != "" {
		parts = append(parts, "Work base: "+workBaseName)
	}
	parts = append(parts, fmt.Sprintf("Periode: %s s/d %s", report.Period.StartDate, report.Period.EndDate))
	return strings.Join(parts, " — ")
}

func buildRecapWorkbook(report *RecapReport, companyName, workBaseName string, transactions []recapTransaction) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "REKAP CUTI"
	_ = f.SetSheetName("Sheet1", sheet)

	months, codes := recapHeaderColumns(report)
	fixed := 8
	lastCol := fixed + len(months) + len(codes)
	lastColName, _ := excelize.ColumnNumberToName(lastCol)
	monthStart, _ := excelize.ColumnNumberToName(fixed + 1)
	monthEnd, _ := excelize.ColumnNumberToName(fixed + len(months))
	ppStart, _ := excelize.ColumnNumberToName(fixed + len(months) + 1)
	ppEnd, _ := excelize.ColumnNumberToName(lastCol)

	title := fmt.Sprintf("REKAPAN CUTI %s BERLAKU SAMPAI %s", report.Period.StartDate[:4], report.Period.EndDate[:4])
	_ = f.SetCellValue(sheet, "A1", companyName)
	_ = f.MergeCell(sheet, "A1", lastColName+"1")
	_ = f.SetCellValue(sheet, "A2", title)
	_ = f.MergeCell(sheet, "A2", lastColName+"2")
	_ = f.SetCellValue(sheet, "A3", recPeriodSubtitle(companyName, workBaseName, report))
	_ = f.MergeCell(sheet, "A3", lastColName+"3")

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border: []excelize.Border{
			{Type: "left", Color: "999999", Style: 1}, {Type: "right", Color: "999999", Style: 1},
			{Type: "top", Color: "999999", Style: 1}, {Type: "bottom", Color: "999999", Style: 1},
		},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"E7E6E6"}, Pattern: 1},
	})
	sectionStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 10},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F2F2F2"}, Pattern: 1},
	})
	bodyStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10},
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "CCCCCC", Style: 1}, {Type: "right", Color: "CCCCCC", Style: 1},
			{Type: "top", Color: "CCCCCC", Style: 1}, {Type: "bottom", Color: "CCCCCC", Style: 1},
		},
	})
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 10},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"DDEBF7"}, Pattern: 1},
	})

	headers := []string{"No", "ID", "Nama", "Divisi", "Tgl masuk", "Masa Kerja", "Hak Cuti", "Sisa Cuti"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 5)
		_ = f.SetCellValue(sheet, cell, h)
	}
	_ = f.MergeCell(sheet, "A5", "A6")
	_ = f.MergeCell(sheet, "B5", "B6")
	_ = f.MergeCell(sheet, "C5", "C6")
	_ = f.MergeCell(sheet, "D5", "D6")
	_ = f.MergeCell(sheet, "E5", "E6")
	_ = f.MergeCell(sheet, "F5", "F6")
	_ = f.MergeCell(sheet, "G5", "G6")
	_ = f.MergeCell(sheet, "H5", "H6")
	if len(months) > 0 {
		_ = f.SetCellValue(sheet, monthStart+"5", "Rekap Penggunaan Cuti Tahunan (12)")
		_ = f.MergeCell(sheet, monthStart+"5", monthEnd+"5")
		for i, m := range months {
			cell, _ := excelize.CoordinatesToCellName(fixed+1+i, 6)
			_ = f.SetCellValue(sheet, cell, monthLabelID(m))
		}
	}
	if len(codes) > 0 {
		_ = f.SetCellValue(sheet, ppStart+"5", "PERATURAN PERUSAHAAN (PP)")
		_ = f.MergeCell(sheet, ppStart+"5", ppEnd+"5")
		for i, code := range codes {
			cell, _ := excelize.CoordinatesToCellName(fixed+len(months)+1+i, 6)
			_ = f.SetCellValue(sheet, cell, code.Name)
		}
	}
	rng := "A5:" + lastColName + "6"
	_ = f.SetCellStyle(sheet, "A5", lastColName+"6", headerStyle)
	_ = rng

	row := 7
	lastDept := ""
	no := 0
	for _, emp := range report.Employees {
		if emp.DepartmentName != "" && emp.DepartmentName != lastDept {
			lastDept = emp.DepartmentName
			_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), lastDept)
			_ = f.MergeCell(sheet, fmt.Sprintf("A%d", row), lastColName+strconv.Itoa(row))
			_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), lastColName+strconv.Itoa(row), sectionStyle)
			row++
		}
		no++
		nip := ""
		if emp.Nip != nil {
			nip = *emp.Nip
		}
		values := []any{no, nip, emp.Name, emp.DepartmentName, emp.JoinDate, emp.ServiceMonths, emp.Entitlement, emp.Balance}
		for i, v := range values {
			cell, _ := excelize.CoordinatesToCellName(i+1, row)
			_ = f.SetCellValue(sheet, cell, v)
		}
		for i, m := range months {
			if v := emp.Monthly[m]; v != 0 {
				cell, _ := excelize.CoordinatesToCellName(fixed+1+i, row)
				_ = f.SetCellValue(sheet, cell, v)
			}
		}
		for i, code := range codes {
			if v := emp.ByCode[code.Code].Days; v != 0 {
				cell, _ := excelize.CoordinatesToCellName(fixed+len(months)+1+i, row)
				_ = f.SetCellValue(sheet, cell, v)
			}
		}
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), lastColName+strconv.Itoa(row), bodyStyle)
		row++
	}

	// Total row.
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "TOTAL")
	_ = f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("F%d", row))
	_ = f.SetCellValue(sheet, fmt.Sprintf("G%d", row), report.Totals.Entitlement)
	_ = f.SetCellValue(sheet, fmt.Sprintf("H%d", row), report.Totals.Balance)
	for i, m := range months {
		sum := 0.0
		for _, emp := range report.Employees {
			sum += emp.Monthly[m]
		}
		if sum != 0 {
			cell, _ := excelize.CoordinatesToCellName(fixed+1+i, row)
			_ = f.SetCellValue(sheet, cell, round2(sum))
		}
	}
	for i, code := range codes {
		sum := 0.0
		for _, emp := range report.Employees {
			sum += emp.ByCode[code.Code].Days
		}
		if sum != 0 {
			cell, _ := excelize.CoordinatesToCellName(fixed+len(months)+1+i, row)
			_ = f.SetCellValue(sheet, cell, round2(sum))
		}
	}
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), lastColName+strconv.Itoa(row), totalStyle)

	_ = f.SetColWidth(sheet, "A", "A", 6)
	_ = f.SetColWidth(sheet, "B", "B", 9)
	_ = f.SetColWidth(sheet, "C", "C", 32)
	_ = f.SetColWidth(sheet, "D", "D", 18)
	_ = f.SetColWidth(sheet, "E", "E", 13)
	_ = f.SetColWidth(sheet, "F", "F", 10)
	_ = f.SetColWidth(sheet, "G", "H", 10)
	if len(months)+len(codes) > 0 {
		_ = f.SetColWidth(sheet, monthStart, ppEnd, 9)
	}
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, Split: false, XSplit: fixed, YSplit: 6, TopLeftCell: "I7", ActivePane: "bottomRight"})

	// Detail sheet.
	detail := "REKAP CUTI TAHUNAN&TIDAK MASUK"
	_, _ = f.NewSheet(detail)
	_ = f.SetCellValue(detail, "A1", companyName)
	_ = f.MergeCell(detail, "A1", "K1")
	_ = f.SetCellValue(detail, "A2", "REKAP IZIN TIDAK MASUK DAN CUTI")
	_ = f.MergeCell(detail, "A2", "K2")
	_ = f.SetCellValue(detail, "A3", recPeriodSubtitle(companyName, workBaseName, report))
	_ = f.MergeCell(detail, "A3", "K3")
	detailHeaders := []string{"No", "NIK", "Nama", "Divisi", "Tgl Pengajuan", "Tanggal CUTI/TIDAK MASUK", "Tanggal Masuk", "Σ Hari", "REMARK", "SISA", "JAM PENGAJUAN"}
	for i, h := range detailHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 4)
		_ = f.SetCellValue(detail, cell, h)
	}
	_ = f.SetCellStyle(detail, "A4", "K4", headerStyle)
	for i, tx := range transactions {
		nip := ""
		if tx.Nip != nil {
			nip = *tx.Nip
		}
		tanggalMasuk := ""
		if tx.TanggalMasuk != nil {
			tanggalMasuk = *tx.TanggalMasuk
		}
		sisa := any(nil)
		if tx.Code == "CT" && tx.Sisa != nil {
			sisa = *tx.Sisa
		}
		values := []any{i + 1, nip, tx.Name, tx.Department, tx.SubmittedDate, tx.StartDate + " s/d " + tx.EndDate,
			tanggalMasuk, tx.Days, tx.TypeName, sisa, tx.SubmittedAt}
		for c, v := range values {
			cell, _ := excelize.CoordinatesToCellName(c+1, 5+i)
			_ = f.SetCellValue(detail, cell, v)
		}
	}
	if len(transactions) > 0 {
		_ = f.SetCellStyle(detail, "A5", fmt.Sprintf("K%d", 4+len(transactions)), bodyStyle)
	}
	_ = f.SetColWidth(detail, "A", "A", 6)
	_ = f.SetColWidth(detail, "B", "B", 9)
	_ = f.SetColWidth(detail, "C", "C", 30)
	_ = f.SetColWidth(detail, "D", "D", 18)
	_ = f.SetColWidth(detail, "E", "K", 16)
	_ = f.SetPanes(detail, &excelize.Panes{Freeze: true, Split: false, XSplit: 0, YSplit: 4, TopLeftCell: "A5", ActivePane: "bottomLeft"})

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func monthLabelID(ym string) string {
	months := map[string]string{
		"01": "JANUARI", "02": "FEBRUARI", "03": "MARET", "04": "APRIL",
		"05": "MEI", "06": "JUNI", "07": "JULI", "08": "AGUSTUS",
		"09": "SEPTEMBER", "10": "OKTOBER", "11": "NOVEMBER", "12": "DESEMBER",
	}
	if len(ym) < 7 {
		return ym
	}
	return months[ym[5:7]]
}
