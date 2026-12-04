package employees

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

var exportHeaders = []string{
	"NIP", "NAMA LENGKAP", "L/P", "NIK KTP", "TEMPAT LAHIR", "TANGGAL LAHIR (YYYY-MM-DD)",
	"AGAMA", "GOL DARAH", "ALAMAT LENGKAP", "PEKERJAAN/POSISI", "GAJI POKOK", "PREMI",
	"TUNJANGAN", "TANGGAL MASUK (YYYY-MM-DD)", "STATUS (PERMANENT/CONTRACT)",
	"TIPE GAJI (MONTHLY/DAILY)", "NAMA BANK", "NOMOR REKENING", "NAMA DI REKENING",
	"NOMOR KONTRAK", "MULAI KONTRAK", "DURASI", "HUBUNGAN KELUARGA",
	"NAMA KONTAK DARURAT", "L/P KONTAK", "NO TELP DARURAT", "SHIFT", "BPJS TK",
	"BPJS KS", "PTKP",
}

type salaryInfo struct {
	GajiPokok float64
	Premi     float64
	Tunjangan float64
	Exists    bool
}

func (h *handler) export(w http.ResponseWriter, r *http.Request) {
	f, ok := h.placementFilters(r, w)
	if !ok {
		return
	}
	q, _ := h.applyFilters(f)

	var rows []employeeRow
	err := h.deps.DB.Raw(`SELECT employees.id, employees.uuid, employees.user_id,
		employees.employee_code, employees.nip, employees.nik, employees.name,
		employees.photo, employees.no_urut, employees.is_active
		FROM employees WHERE `+q.sql()+` ORDER BY employees.no_urut ASC, employees.name ASC`,
		q.args...).Scan(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun ekspor.")
		return
	}

	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	latest, active := h.historiesFor(ids)
	profiles := h.profilesFor(ids)
	contracts := h.latestContracts(ids)
	salaries := h.latestSalaries(ids)
	emergency := h.emergencyContacts(ids)

	file := excelize.NewFile()
	sheet := "Data Karyawan"
	defaultSheet := file.GetSheetName(0)
	file.SetSheetName(defaultSheet, sheet)
	_ = file.SetSheetRow(sheet, "A1", &exportHeaders)

	textColumns := map[int]bool{0: true, 3: true, 17: true, 27: true, 28: true} // A, D, R, AB, AC (0-based)
	positionNames := h.positionNames()
	for index, row := range rows {
		history := active[row.ID]
		if history.ID == 0 {
			history = latest[row.ID]
		}
		profile := profiles[row.ID]
		contract, hasContract := contracts[row.ID]
		salary := salaries[row.ID]
		contact := emergency[row.ID]

		values := make([]any, 30)
		if row.Nip.Valid {
			values[0] = row.Nip.String
		}
		values[1] = row.Name
		if v := profileString(profile, "gender"); v != "" {
			values[2] = v
		}
		if row.Nik.Valid {
			values[3] = row.Nik.String
		}
		values[4] = strOrNil(profileString(profile, "place_of_birth"))
		values[5] = strOrNil(profileString(profile, "date_of_birth"))
		values[6] = strOrNil(profileString(profile, "religion"))
		values[7] = strOrNil(profileString(profile, "blood_type"))
		values[8] = strOrNil(profileString(profile, "address"))
		values[9] = positionName(history.PositionID, positionNames)
		if salary.Exists {
			values[10] = salary.GajiPokok
			values[11] = salary.Premi
			values[12] = salary.Tunjangan
		}
		values[13] = strOrNil(history.StartDate)
		values[14] = strOrNil(strings.ToUpper(history.EmploymentStatus))
		values[15] = strOrNil(strings.ToUpper(history.PayrollCycle))
		values[16] = strOrNil(profileString(profile, "bank_name"))
		values[17] = strOrNil(profileString(profile, "bank_account_number"))
		values[18] = strOrNil(profileString(profile, "bank_account_name"))
		if hasContract {
			values[19] = contract["contract_number"]
			values[20] = contract["start_date"]
			values[21] = contract["duration_months"]
		}
		if contact != nil {
			values[22] = contact["relation_label"]
			values[23] = contact["name"]
			values[24] = contact["gender"]
			values[25] = contact["emergency_phone"]
		}
		values[27] = strOrNil(profileString(profile, "bpjs_ketenagakerjaan"))
		values[28] = strOrNil(profileString(profile, "bpjs_kesehatan"))
		values[29] = strOrNil(profileString(profile, "ptkp"))

		cell, _ := excelize.CoordinatesToCellName(1, index+2)
		_ = file.SetSheetRow(sheet, cell, &values)
		for column := range textColumns {
			colName, _ := excelize.ColumnNumberToName(column + 1)
			text := ""
			if values[column] != nil {
				text = fmt.Sprint(values[column])
			}
			_ = file.SetCellStr(sheet, fmt.Sprintf("%s%d", colName, index+2), text)
		}
	}

	h.applyExportLayout(file, sheet, len(rows)+1)

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=\"data-karyawan-%s.xlsx\"", time.Now().Format("20060102-150405")))
	_ = file.Write(w)
}

var exportColumnWidths = map[string]float64{
	"A": 14, "B": 28, "C": 5, "D": 20, "E": 16, "F": 14, "G": 12, "H": 8,
	"I": 40, "J": 24, "K": 14, "L": 14, "M": 14, "N": 16, "O": 18, "P": 16,
	"Q": 18, "R": 20, "S": 24, "T": 18, "U": 16, "V": 10, "W": 18, "X": 24,
	"Y": 10, "Z": 16, "AA": 14, "AB": 18, "AC": 18, "AD": 10,
}

var exportMoneyColumns = []string{"K", "L", "M"}

// applyExportLayout merapikan sheet sekaligus menyiapkan cetak tanpa mengubah
// nilai sel, supaya berkasnya tetap bisa diimpor ulang.
func (h *handler) applyExportLayout(file *excelize.File, sheet string, lastRow int) {
	thin := []excelize.Border{
		{Type: "left", Color: "D9D9D9", Style: 1},
		{Type: "right", Color: "D9D9D9", Style: 1},
		{Type: "top", Color: "D9D9D9", Style: 1},
		{Type: "bottom", Color: "D9D9D9", Style: 1},
	}

	headerStyle, _ := file.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F4E79"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border:    thin,
	})
	bodyStyle, _ := file.NewStyle(&excelize.Style{
		Border:    thin,
		Alignment: &excelize.Alignment{Vertical: "top"},
	})
	numFmt := "#,##0"
	moneyStyle, _ := file.NewStyle(&excelize.Style{
		Border:       thin,
		Alignment:    &excelize.Alignment{Vertical: "top", Horizontal: "right"},
		CustomNumFmt: &numFmt,
	})

	_ = file.SetCellStyle(sheet, "A1", "AD1", headerStyle)
	_ = file.SetRowHeight(sheet, 1, 32)
	if lastRow >= 2 {
		_ = file.SetCellStyle(sheet, "A2", fmt.Sprintf("AD%d", lastRow), bodyStyle)
		for _, col := range exportMoneyColumns {
			_ = file.SetCellStyle(sheet, fmt.Sprintf("%s2", col), fmt.Sprintf("%s%d", col, lastRow), moneyStyle)
		}
	}

	for col, width := range exportColumnWidths {
		_ = file.SetColWidth(sheet, col, col, width)
	}

	_ = file.SetPanes(sheet, &excelize.Panes{
		Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
		Selection: []excelize.Selection{{Pane: "bottomLeft", ActiveCell: "A2", SQRef: "A2"}},
	})
	_ = file.AutoFilter(sheet, fmt.Sprintf("A1:AD%d", lastRow), nil)

	landscape := "landscape"
	fitWidth, fitHeight, a4 := 1, 0, 9
	_ = file.SetPageLayout(sheet, &excelize.PageLayoutOptions{
		Size: &a4, Orientation: &landscape, FitToWidth: &fitWidth, FitToHeight: &fitHeight,
	})
	// fitToWidth hanya dipakai Excel bila fit-to-page diaktifkan di sheetPr.
	fitToPage := true
	_ = file.SetSheetProps(sheet, &excelize.SheetPropsOptions{FitToPage: &fitToPage})
	left, right, top, bottom := 0.4, 0.4, 0.6, 0.6
	_ = file.SetPageMargins(sheet, &excelize.PageLayoutMarginsOptions{
		Left: &left, Right: &right, Top: &top, Bottom: &bottom,
	})
	_ = file.SetHeaderFooter(sheet, &excelize.HeaderFooterOptions{
		OddFooter: "&L&D&R Halaman &P dari &N",
	})
	_ = file.SetDefinedName(&excelize.DefinedName{
		Name: "_xlnm.Print_Titles", Scope: sheet, RefersTo: fmt.Sprintf("'%s'!$1:$1", sheet),
	})
	_ = file.SetDefinedName(&excelize.DefinedName{
		Name: "_xlnm.Print_Area", Scope: sheet, RefersTo: fmt.Sprintf("'%s'!$A$1:$AD$%d", sheet, lastRow),
	})
}

func (h *handler) latestSalaries(ids []int64) map[int64]salaryInfo {
	out := map[int64]salaryInfo{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		GajiPokok  float64 `gorm:"column:gaji_pokok"`
		Premi      float64 `gorm:"column:premi"`
		Tunjangan  float64 `gorm:"column:tunjangan"`
	}
	h.deps.DB.Raw(`SELECT employee_id, gaji_pokok, premi, tunjangan FROM employee_salaries
		WHERE employee_id IN (`+inPlaceholders(len(ids))+`) AND deleted_at IS NULL
		ORDER BY employee_id, effective_date DESC, id DESC`, toAny(ids)...).Scan(&rows)
	for _, row := range rows {
		if _, seen := out[row.EmployeeID]; seen {
			continue
		}
		out[row.EmployeeID] = salaryInfo{
			GajiPokok: row.GajiPokok, Premi: row.Premi, Tunjangan: row.Tunjangan, Exists: true,
		}
	}
	return out
}

func (h *handler) emergencyContacts(ids []int64) map[int64]map[string]any {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID     int64          `gorm:"column:employee_id"`
		Name           string         `gorm:"column:name"`
		Relation       string         `gorm:"column:relation"`
		Gender         string         `gorm:"column:gender"`
		EmergencyPhone sql.NullString `gorm:"column:emergency_phone"`
	}
	h.deps.DB.Raw(`SELECT employee_id, name, relation, gender, emergency_phone
		FROM employee_families WHERE employee_id IN (`+inPlaceholders(len(ids))+`)
		  AND deleted_at IS NULL AND is_emergency_contact = 1
		ORDER BY employee_id, is_emergency_contact DESC, name ASC`, toAny(ids)...).Scan(&rows)
	for _, row := range rows {
		if _, seen := out[row.EmployeeID]; seen {
			continue
		}
		out[row.EmployeeID] = map[string]any{
			"name":            row.Name,
			"relation_label":  exportRelationLabel(row.Relation),
			"gender":          row.Gender,
			"emergency_phone": row.EmergencyPhone.String,
		}
	}
	return out
}

func exportRelationLabel(relation string) string {
	return strings.ToUpper(map[string]string{
		"spouse": "Suami/Istri", "child": "Anak", "parent": "Orang Tua",
		"sibling": "Saudara", "other": "Lainnya",
	}[relation])
}
