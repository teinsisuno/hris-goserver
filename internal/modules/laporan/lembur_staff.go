package laporan

import (
	"fmt"
	"net/http"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type lemburStaffRow struct {
	ID           int64   `json:"id"`
	No           int     `json:"no"`
	Name         string  `json:"name"`
	Jabatan      string  `json:"jabatan"`
	Bagian       string  `json:"bagian"`
	Bucket       string  `json:"bucket"`
	UM           int     `json:"um"`
	SabtuDua     int     `json:"sabtu_dua"`
	SabtuFull    int     `json:"sabtu_full"`
	MingguHalf   int     `json:"minggu_half"`
	MingguL      int     `json:"minggu_l"`
	UangMakan    float64 `json:"uang_makan"`
	LemburSabtu  float64 `json:"lembur_sabtu"`
	LemburMinggu float64 `json:"lembur_minggu"`
	Revisi       float64 `json:"revisi"`
	Total        float64 `json:"total"`
}

type lemburStaffTotals struct {
	UM           int     `json:"um"`
	SabtuDua     int     `json:"sabtu_dua"`
	SabtuFull    int     `json:"sabtu_full"`
	MingguHalf   int     `json:"minggu_half"`
	MingguL      int     `json:"minggu_l"`
	UangMakan    float64 `json:"uang_makan"`
	LemburSabtu  float64 `json:"lembur_sabtu"`
	LemburMinggu float64 `json:"lembur_minggu"`
	Revisi       float64 `json:"revisi"`
	Total        float64 `json:"total"`
}

type lemburStaffResult struct {
	Rows   []lemburStaffRow
	Totals lemburStaffTotals
}

func (h *handler) buildLemburStaff(f *filters) lemburStaffResult {
	res := lemburStaffResult{Rows: []lemburStaffRow{}}
	employees := h.loadAbsensiStaffEmployees(f)
	if len(employees) == 0 {
		return res
	}

	rates, kabag, kashift := h.loadAbsensiStaffRates()

	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}

	revisiByEmployee := map[int64]float64{}
	if len(ids) > 0 {
		var rows []struct {
			EmployeeID int64   `gorm:"column:employee_id"`
			Revisi     float64 `gorm:"column:revisi"`
		}
		if err := h.d.DB.Raw(`SELECT employee_id, COALESCE(revisi,0) AS revisi
			FROM employee_period_members
			WHERE pay_period_id = ? AND work_base_id = ? AND employee_id IN ?`,
			f.PeriodID, f.WorkBaseID, ids).Scan(&rows).Error; err == nil {
			for _, r := range rows {
				revisiByEmployee[r.EmployeeID] = r.Revisi
			}
		}
	}

	holidays := map[string]bool{}
	var holidayDates []string
	if err := h.d.DB.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d')
		FROM sch_holidays WHERE deleted_at IS NULL AND date BETWEEN ? AND ?`,
		f.Period.StartDate, f.Period.EndDate).Scan(&holidayDates).Error; err == nil {
		for _, d := range holidayDates {
			holidays[d] = true
		}
	}

	type overtimeEntry struct {
		Date    string
		UMCode  string
		Nominal float64
		Bucket  string
	}
	byEmployee := map[int64][]overtimeEntry{}
	if len(ids) > 0 {
		var rows []struct {
			EmployeeID int64   `gorm:"column:employee_id"`
			Date       string  `gorm:"column:date"`
			UMCode     string  `gorm:"column:um_code"`
			Nominal    float64 `gorm:"column:nominal"`
			Bucket     string  `gorm:"column:bucket"`
		}
		if err := h.d.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
				COALESCE(um_code,'') AS um_code,
				COALESCE(nominal,0) AS nominal,
				COALESCE(JSON_UNQUOTE(JSON_EXTRACT(komponen,'$.bucket')),'') AS bucket
			FROM employee_overtime
			WHERE deleted_at IS NULL AND pay_periode_id = ? AND employee_id IN ?
			  AND date BETWEEN ? AND ?
			ORDER BY date ASC, id ASC`,
			f.PeriodID, ids, f.Period.StartDate, f.Period.EndDate).Scan(&rows).Error; err == nil {
			for _, r := range rows {
				byEmployee[r.EmployeeID] = append(byEmployee[r.EmployeeID], overtimeEntry{
					Date: r.Date, UMCode: r.UMCode, Nominal: r.Nominal, Bucket: r.Bucket,
				})
			}
		}
	}

	for i := range employees {
		emp := &employees[i]
		row := lemburStaffRow{
			ID: emp.ID, No: i + 1, Name: emp.Name,
			Bagian: emp.Position,
		}

		storedBucket := ""
		for _, rec := range byEmployee[emp.ID] {
			if storedBucket == "" && rec.Bucket != "" {
				storedBucket = rec.Bucket
			}
			ket := absensiStaffKet(rec.UMCode, rec.Date, holidays)
			switch ket {
			case "UM":
				row.UM++
				row.UangMakan += rec.Nominal
			case "DUA":
				row.SabtuDua++
				row.LemburSabtu += rec.Nominal
			case "FULL":
				row.SabtuFull++
				row.LemburSabtu += rec.Nominal
			case "1/2 HK":
				row.MingguHalf++
				row.LemburMinggu += rec.Nominal
			case "L":
				row.MingguL++
				row.LemburMinggu += rec.Nominal
			}
		}

		bucket := resolveAbsensiStaffBucket(emp.ID, storedBucket, kabag, kashift)
		if _, ok := rates[bucket]; !ok {
			bucket = "ALLIN"
		}
		row.Bucket = bucket
		row.Jabatan = absensiStaffBucketLabel(bucket)
		row.UangMakan = round2(row.UangMakan)
		row.LemburSabtu = round2(row.LemburSabtu)
		row.LemburMinggu = round2(row.LemburMinggu)
		row.Revisi = round2(revisiByEmployee[emp.ID])
		row.Total = round2(row.UangMakan + row.LemburSabtu + row.LemburMinggu + row.Revisi)

		res.Totals.UM += row.UM
		res.Totals.SabtuDua += row.SabtuDua
		res.Totals.SabtuFull += row.SabtuFull
		res.Totals.MingguHalf += row.MingguHalf
		res.Totals.MingguL += row.MingguL
		res.Totals.UangMakan += row.UangMakan
		res.Totals.LemburSabtu += row.LemburSabtu
		res.Totals.LemburMinggu += row.LemburMinggu
		res.Totals.Revisi += row.Revisi
		res.Totals.Total += row.Total
		res.Rows = append(res.Rows, row)
	}
	res.Totals.UangMakan = round2(res.Totals.UangMakan)
	res.Totals.LemburSabtu = round2(res.Totals.LemburSabtu)
	res.Totals.LemburMinggu = round2(res.Totals.LemburMinggu)
	res.Totals.Revisi = round2(res.Totals.Revisi)
	res.Totals.Total = round2(res.Totals.Total)
	return res
}

func (h *handler) lemburStaffData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan UM dan lembur staff")
	if !ok {
		return
	}
	res := h.buildLemburStaff(f)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":   res.Rows,
		"totals": res.Totals,
		"period": h.payrollPeriodPayload(f.Period, ""),
	})
}

func (h *handler) lemburStaffExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan UM dan lembur staff")
	if !ok {
		return
	}
	res := h.buildLemburStaff(f)
	if len(res.Rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data UM dan lembur staff untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Lembur_Staff_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeLemburStaffWorkbook(w, res, filename)
}

func (h *handler) writeLemburStaffWorkbook(w http.ResponseWriter, res lemburStaffResult, filename string) {
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	h.buildLemburStaffSheet(x, "Sheet1", res)
	h.sendWorkbook(w, x, filename)
}

func (h *handler) buildLemburStaffSheet(x *excelize.File, sheet string, res lemburStaffResult) {
	prepareSheetName(x, sheet)

	border := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
	headStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10},
		Border:    border,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	cellLeft, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	cellCenter, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	cellMoney, _ := x.NewStyle(&excelize.Style{
		Border:       border,
		CustomNumFmt: strPtr("#,##0"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	totalLeft, _ := x.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Bold: true},
		Border: border,
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
	})
	totalCenter, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Border:    border,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	totalMoney, _ := x.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true},
		Border:       border,
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		CustomNumFmt: strPtr("#,##0"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})

	// Header dua baris seperti docs/lembur_staff.xlsx.
	_ = x.SetCellValue(sheet, "A1", "No")
	_ = x.SetCellValue(sheet, "B1", "NAMA")
	_ = x.SetCellValue(sheet, "C1", "JABATAN")
	_ = x.SetCellValue(sheet, "D1", "BAGIAN")
	_ = x.SetCellValue(sheet, "E1", "UM")
	_ = x.SetCellValue(sheet, "F1", "LEMBUR SABTU")
	_ = x.SetCellValue(sheet, "G1", "LEMBUR SABTU")
	_ = x.SetCellValue(sheet, "H1", "LEMBUR MINGGU")
	_ = x.SetCellValue(sheet, "I1", "LEMBUR MINGGU")
	_ = x.SetCellValue(sheet, "J1", "UANG MAKAN")
	_ = x.SetCellValue(sheet, "K1", "LEMBUR SABTU")
	_ = x.SetCellValue(sheet, "L1", "LEMBUR MINGGU")
	_ = x.SetCellValue(sheet, "M1", "REVISI")
	_ = x.SetCellValue(sheet, "N1", "TOTAL")
	_ = x.SetCellValue(sheet, "F2", "DUA")
	_ = x.SetCellValue(sheet, "G2", "FULL")
	_ = x.SetCellValue(sheet, "H2", "1/2 HK")
	_ = x.SetCellValue(sheet, "I2", "L")

	for _, col := range []string{"A", "B", "C", "D", "E", "J", "K", "L", "M", "N"} {
		_ = x.MergeCell(sheet, col+"1", col+"2")
	}
	_ = x.MergeCell(sheet, "F1", "G1")
	_ = x.MergeCell(sheet, "H1", "I1")
	_ = x.SetCellStyle(sheet, "A1", "N2", headStyle)

	rowNum := 3
	for _, row := range res.Rows {
		_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), row.No)
		_ = x.SetCellValue(sheet, fmt.Sprintf("B%d", rowNum), row.Name)
		_ = x.SetCellValue(sheet, fmt.Sprintf("C%d", rowNum), row.Jabatan)
		_ = x.SetCellValue(sheet, fmt.Sprintf("D%d", rowNum), row.Bagian)
		_ = x.SetCellValue(sheet, fmt.Sprintf("E%d", rowNum), row.UM)
		_ = x.SetCellValue(sheet, fmt.Sprintf("F%d", rowNum), row.SabtuDua)
		_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), row.SabtuFull)
		_ = x.SetCellValue(sheet, fmt.Sprintf("H%d", rowNum), row.MingguHalf)
		_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", rowNum), row.MingguL)
		_ = x.SetCellValue(sheet, fmt.Sprintf("J%d", rowNum), row.UangMakan)
		_ = x.SetCellValue(sheet, fmt.Sprintf("K%d", rowNum), row.LemburSabtu)
		_ = x.SetCellValue(sheet, fmt.Sprintf("L%d", rowNum), row.LemburMinggu)
		_ = x.SetCellValue(sheet, fmt.Sprintf("M%d", rowNum), row.Revisi)
		_ = x.SetCellValue(sheet, fmt.Sprintf("N%d", rowNum), row.Total)

		_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("A%d", rowNum), cellCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("B%d", rowNum), fmt.Sprintf("D%d", rowNum), cellLeft)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("E%d", rowNum), fmt.Sprintf("I%d", rowNum), cellCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("J%d", rowNum), fmt.Sprintf("N%d", rowNum), cellMoney)
		rowNum++
	}

	tot := res.Totals
	_ = x.SetCellValue(sheet, fmt.Sprintf("B%d", rowNum), "TOTAL")
	_ = x.SetCellValue(sheet, fmt.Sprintf("E%d", rowNum), tot.UM)
	_ = x.SetCellValue(sheet, fmt.Sprintf("F%d", rowNum), tot.SabtuDua)
	_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), tot.SabtuFull)
	_ = x.SetCellValue(sheet, fmt.Sprintf("H%d", rowNum), tot.MingguHalf)
	_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", rowNum), tot.MingguL)
	_ = x.SetCellValue(sheet, fmt.Sprintf("J%d", rowNum), tot.UangMakan)
	_ = x.SetCellValue(sheet, fmt.Sprintf("K%d", rowNum), tot.LemburSabtu)
	_ = x.SetCellValue(sheet, fmt.Sprintf("L%d", rowNum), tot.LemburMinggu)
	_ = x.SetCellValue(sheet, fmt.Sprintf("M%d", rowNum), tot.Revisi)
	_ = x.SetCellValue(sheet, fmt.Sprintf("N%d", rowNum), tot.Total)

	_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("D%d", rowNum), totalLeft)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("E%d", rowNum), fmt.Sprintf("I%d", rowNum), totalCenter)
	_ = x.SetCellStyle(sheet, fmt.Sprintf("J%d", rowNum), fmt.Sprintf("N%d", rowNum), totalMoney)

	_ = x.SetColWidth(sheet, "A", "A", 8)
	_ = x.SetColWidth(sheet, "B", "B", 42)
	_ = x.SetColWidth(sheet, "C", "C", 21)
	_ = x.SetColWidth(sheet, "D", "D", 30)
	_ = x.SetColWidth(sheet, "E", "I", 9)
	_ = x.SetColWidth(sheet, "J", "J", 16)
	_ = x.SetColWidth(sheet, "K", "K", 17)
	_ = x.SetColWidth(sheet, "L", "L", 15)
	_ = x.SetColWidth(sheet, "M", "M", 13)
	_ = x.SetColWidth(sheet, "N", "N", 19)
}
