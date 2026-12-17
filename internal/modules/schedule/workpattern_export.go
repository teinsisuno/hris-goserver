package schedule

import (
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

var wpMasterHeaders = []string{
	"KODE POLA", "NAMA POLA", "TIPE KARYAWAN", "HARI KERJA/MINGGU", "TIPE SABTU",
	"TANGGAL CUT-OFF", "JAM KERJA/HARI", "JAM 1/2 HARI", "ISTIRAHAT KERJA",
	"ISTIRAHAT 1/2 HARI", "LEMBUR MINGGU", "SETENGAH HARI SEMUA", "STATUS", "DESKRIPSI",
}

var wpDetailHeaders = []string{
	"KODE POLA", "NAMA POLA", "NAMA SIKLUS", "HARI KE", "NAMA HARI", "TIPE HARI",
	"KODE SHIFT", "NAMA SHIFT",
}

type workPatternExportRow struct {
	ID            int64
	Code          string
	Name          string
	Description   *string
	EmployeeType  *string
	CutOffDate    *int64
	SunOvertime   bool
	WorkDay       int64
	SatType       string
	IsHalfDayAll  bool
	WorkDayHours  int64
	HalfDayHours  int64
	WdRestHours   int64
	HdRestHours   int64
	IsActive      bool
}

type workPatternDetailExportRow struct {
	PatternID   int64
	PatternCode string
	PatternName string
	CycleName   *string
	DayNumber   int64
	DayType     string
	DateLabel   *string
	ShiftCode   *string
	ShiftName   *string
}

type wpMasterQuery struct {
	ID            int64          `gorm:"column:id"`
	Code          string         `gorm:"column:code"`
	Name          string         `gorm:"column:name"`
	Description   sql.NullString `gorm:"column:description"`
	EmployeeType  sql.NullString `gorm:"column:employee_type"`
	CutOffDate    sql.NullInt64  `gorm:"column:cut_off_date"`
	SunOvertime   bool           `gorm:"column:sun_overtime"`
	WorkDay       int64          `gorm:"column:work_day"`
	SatType       string         `gorm:"column:sat_type"`
	IsHalfDayAll  bool           `gorm:"column:is_half_day_all"`
	WorkDayHours  int64          `gorm:"column:work_day_hours"`
	HalfDayHours  int64          `gorm:"column:half_day_hours"`
	WdRestHours   int64          `gorm:"column:wd_rest_hours"`
	HdRestHours   int64          `gorm:"column:hd_rest_hours"`
	IsActive      bool           `gorm:"column:is_active"`
}

type wpDetailQuery struct {
	PatternID   int64          `gorm:"column:work_pattern_id"`
	PatternCode string         `gorm:"column:pattern_code"`
	PatternName string         `gorm:"column:pattern_name"`
	CycleName   sql.NullString `gorm:"column:cycle_name"`
	DayNumber   int64          `gorm:"column:day_number"`
	DayType     string         `gorm:"column:day_type"`
	DateLabel   sql.NullString `gorm:"column:date_label"`
	ShiftCode   sql.NullString `gorm:"column:shift_code"`
	ShiftName   sql.NullString `gorm:"column:shift_name"`
}

func nullStr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func nullI64(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

func stringOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func int64OrEmpty(v *int64) any {
	if v == nil {
		return ""
	}
	return *v
}

func loadWorkPatternExportData(db *gorm.DB) ([]workPatternExportRow, []workPatternDetailExportRow, error) {
	var rawPatterns []wpMasterQuery
	if err := db.Raw(`SELECT id, code, name, description, employee_type, cut_off_date,
		sun_overtime, work_day, sat_type, is_half_day_all, work_day_hours, half_day_hours,
		wd_rest_hours, hd_rest_hours, is_active
		FROM sch_work_patterns WHERE deleted_at IS NULL ORDER BY id`).Scan(&rawPatterns).Error; err != nil {
		return nil, nil, err
	}
	patterns := make([]workPatternExportRow, 0, len(rawPatterns))
	for _, r := range rawPatterns {
		patterns = append(patterns, workPatternExportRow{
			ID: r.ID, Code: r.Code, Name: r.Name,
			Description: nullStr(r.Description), EmployeeType: nullStr(r.EmployeeType),
			CutOffDate: nullI64(r.CutOffDate), SunOvertime: r.SunOvertime, WorkDay: r.WorkDay,
			SatType: r.SatType, IsHalfDayAll: r.IsHalfDayAll,
			WorkDayHours: r.WorkDayHours, HalfDayHours: r.HalfDayHours,
			WdRestHours: r.WdRestHours, HdRestHours: r.HdRestHours, IsActive: r.IsActive,
		})
	}

	var rawDetails []wpDetailQuery
	if err := db.Raw(`SELECT d.work_pattern_id, p.code AS pattern_code, p.name AS pattern_name,
		d.name AS cycle_name, d.day_number, d.day_type, d.date_label,
		s.code AS shift_code, s.name AS shift_name
		FROM sch_work_pattern_details d
		JOIN sch_work_patterns p ON p.id = d.work_pattern_id AND p.deleted_at IS NULL
		LEFT JOIN sch_shifts s ON s.id = d.shift_id
		ORDER BY d.work_pattern_id, d.id`).Scan(&rawDetails).Error; err != nil {
		return nil, nil, err
	}
	details := make([]workPatternDetailExportRow, 0, len(rawDetails))
	for _, r := range rawDetails {
		details = append(details, workPatternDetailExportRow{
			PatternID: r.PatternID, PatternCode: r.PatternCode, PatternName: r.PatternName,
			CycleName: nullStr(r.CycleName), DayNumber: r.DayNumber, DayType: r.DayType,
			DateLabel: nullStr(r.DateLabel), ShiftCode: nullStr(r.ShiftCode), ShiftName: nullStr(r.ShiftName),
		})
	}
	return patterns, details, nil
}

func buildWorkPatternReportSheets(patterns []workPatternExportRow, details []workPatternDetailExportRow, template bool) []reportSheet {
	titleMaster := "LAPORAN POLA KERJA"
	titleDetail := "LAPORAN DETAIL SIKLUS POLA KERJA"
	subtitle := fmt.Sprintf("Diekspor: %s · %d pola · %d hari siklus",
		formatReportTimestamp(time.Now()), len(patterns), len(details))
	if template {
		titleMaster = "TEMPLATE IMPORT POLA KERJA"
		titleDetail = "TEMPLATE IMPORT DETAIL SIKLUS"
		subtitle = "Isi data mulai baris 5. Jangan ubah baris header. Simpan sebagai .xlsx."
	}

	masterRows := make([][]any, 0, len(patterns))
	for _, p := range patterns {
		masterRows = append(masterRows, []any{
			p.Code, p.Name, stringOrEmpty(p.EmployeeType), p.WorkDay, satTypeLabel(p.SatType),
			int64OrEmpty(p.CutOffDate), p.WorkDayHours, p.HalfDayHours, p.WdRestHours, p.HdRestHours,
			boolYaTidak(p.SunOvertime), boolYaTidak(p.IsHalfDayAll), statusLabel(p.IsActive),
			stringOrEmpty(p.Description),
		})
	}

	type detailGroup struct {
		key  string
		rows []workPatternDetailExportRow
	}
	groupOrder := []string{}
	groups := map[string]*detailGroup{}
	for _, d := range details {
		key := fmt.Sprintf("%d\x00%s", d.PatternID, stringOrEmpty(d.CycleName))
		g, ok := groups[key]
		if !ok {
			g = &detailGroup{key: key}
			groups[key] = g
			groupOrder = append(groupOrder, key)
		}
		g.rows = append(g.rows, d)
	}
	detailRows := make([][]any, 0, len(details))
	for _, key := range groupOrder {
		rows := groups[key].rows
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].DayNumber < rows[j].DayNumber })
		for _, d := range rows {
			detailRows = append(detailRows, []any{
				d.PatternCode, d.PatternName, stringOrEmpty(d.CycleName), d.DayNumber,
				stringOrEmpty(d.DateLabel), dayTypeLabel(d.DayType),
				stringOrEmpty(d.ShiftCode), stringOrEmpty(d.ShiftName),
			})
		}
	}

	return []reportSheet{
		{
			Name: "Pola Kerja", Title: titleMaster, Subtitle: subtitle,
			Columns: wpMasterHeaders, Rows: masterRows,
		},
		{
			Name: "Detail Siklus", Title: titleDetail, Subtitle: subtitle,
			Columns: wpDetailHeaders, Rows: detailRows,
		},
	}
}

func (h *handler) exportWorkPatterns(w http.ResponseWriter, _ *http.Request) {
	patterns, details, err := loadWorkPatternExportData(h.deps.DB)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun ekspor.")
		return
	}
	sheets := buildWorkPatternReportSheets(patterns, details, false)
	filename := "pola-kerja-" + time.Now().Format("20060102-150405") + ".xlsx"
	if err := writeReportXLSX(w, filename, sheets); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun ekspor.")
	}
}

func (h *handler) workPatternImportTemplate(w http.ResponseWriter, _ *http.Request) {
	sheets := buildWorkPatternReportSheets(nil, nil, true)
	if err := writeReportXLSX(w, "template-import-pola-kerja.xlsx", sheets); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun template.")
	}
}
