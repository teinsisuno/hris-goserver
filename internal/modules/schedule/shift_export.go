package schedule

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

var shiftHeaders = []string{
	"KODE SHIFT", "NAMA SHIFT", "KODE POLA", "KODE EKSTERNAL", "JAM MULAI", "JAM SELESAI",
	"OPSI CHECK-IN", "CHECK-IN MULAI", "CHECK-IN SELESAI", "CHECK-OUT MULAI", "CHECK-OUT SELESAI",
	"LEWAT TENGAH MALAM", "CHECK-OUT OVERNIGHT MULAI", "CHECK-OUT OVERNIGHT SELESAI",
	"TOLERANSI (MENIT)", "MIN JAM KERJA", "BISA LEMBUR", "PUNYA MODIFIER", "SHIFT SABTU",
	"SHIFT LIBUR", "STATUS", "WARNA", "SLOT SPESIAL", "JAM SPESIAL MULAI", "JAM SPESIAL SELESAI",
}

type shiftExportRow struct {
	ID                     int64          `gorm:"column:id"`
	Code                   string         `gorm:"column:code"`
	Name                   string         `gorm:"column:name"`
	PatternCode            sql.NullString `gorm:"column:pattern_code"`
	ExternalCode           sql.NullString `gorm:"column:external_code"`
	WorkHourStart          sql.NullString `gorm:"column:work_hour_start"`
	WorkHourEnd            sql.NullString `gorm:"column:work_hour_end"`
	ShiftCheckinOptions    sql.NullString `gorm:"column:shift_checkin_options"`
	CheckInStart           sql.NullString `gorm:"column:check_in_start"`
	CheckInEnd             sql.NullString `gorm:"column:check_in_end"`
	CheckOutStart          sql.NullString `gorm:"column:check_out_start"`
	CheckOutEnd            sql.NullString `gorm:"column:check_out_end"`
	IsOvernight            bool           `gorm:"column:is_overnight"`
	CheckOutOvernightStart sql.NullString `gorm:"column:check_out_overnight_start"`
	CheckOutOvernightEnd   sql.NullString `gorm:"column:check_out_overnight_end"`
	ToleranceMinutes       int64          `gorm:"column:tolerance_minutes"`
	MinWorkHours           sql.NullInt64  `gorm:"column:min_work_hours"`
	HasOvertime            bool           `gorm:"column:has_overtime"`
	HasModifier            bool           `gorm:"column:has_modifier"`
	IsWeekend              bool           `gorm:"column:is_weekend"`
	IsDayoff               bool           `gorm:"column:is_dayoff"`
	IsActive               bool           `gorm:"column:is_active"`
	Metadata               sql.NullString `gorm:"column:metadata"`
}

type shiftExportMeta struct {
	Color        string
	IsSpecial    bool
	SpecialStart string
	SpecialEnd   string
}

func metaString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func metaBool(v any) (bool, bool) {
	switch t := v.(type) {
	case bool:
		return t, true
	case string:
		b, ok := parseImportBool(t, false)
		return b, ok
	case float64:
		return t != 0, true
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n != 0, true
		}
	}
	return false, false
}

func parseShiftExportMeta(raw sql.NullString) shiftExportMeta {
	if !raw.Valid {
		return shiftExportMeta{}
	}
	s := strings.TrimSpace(raw.String)
	if s == "" {
		return shiftExportMeta{}
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil || m == nil {
		return shiftExportMeta{}
	}
	meta := shiftExportMeta{
		Color:        metaString(m["color"]),
		SpecialStart: metaString(m["special_hour_start"]),
		SpecialEnd:   metaString(m["special_hour_end"]),
	}
	if b, ok := metaBool(m["is_special"]); ok {
		meta.IsSpecial = b
	}
	return meta
}

func loadShiftExportData(db *gorm.DB) ([]shiftExportRow, error) {
	var rows []shiftExportRow
	err := db.Raw(`SELECT s.id, s.code, s.name, p.code AS pattern_code,
		s.external_code, s.work_hour_start, s.work_hour_end, s.shift_checkin_options,
		s.check_in_start, s.check_in_end, s.check_out_start, s.check_out_end,
		s.is_overnight, s.check_out_overnight_start, s.check_out_overnight_end,
		s.tolerance_minutes, s.min_work_hours, s.has_overtime, s.has_modifier,
		s.is_weekend, s.is_dayoff, s.is_active, s.metadata
		FROM sch_shifts s
		LEFT JOIN sch_work_patterns p ON p.id = s.work_pattern_id AND p.deleted_at IS NULL
		WHERE s.deleted_at IS NULL ORDER BY s.id`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func sqlStr(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

func buildShiftReportSheets(rows []shiftExportRow, template bool) []reportSheet {
	title := "LAPORAN SHIFT KERJA"
	subtitle := fmt.Sprintf("Diekspor: %s · %d shift", formatReportTimestamp(time.Now()), len(rows))
	if template {
		title = "TEMPLATE IMPORT SHIFT KERJA"
		subtitle = "Isi data mulai baris 5. Jangan ubah baris header. Simpan sebagai .xlsx."
	}
	out := make([][]any, 0, len(rows))
	for _, r := range rows {
		meta := parseShiftExportMeta(r.Metadata)
		var minWork any = ""
		if r.MinWorkHours.Valid {
			minWork = r.MinWorkHours.Int64
		}
		out = append(out, []any{
			r.Code, r.Name, sqlStr(r.PatternCode), sqlStr(r.ExternalCode),
			formatDBTime(r.WorkHourStart), formatDBTime(r.WorkHourEnd),
			sqlStr(r.ShiftCheckinOptions), formatDBTime(r.CheckInStart), formatDBTime(r.CheckInEnd),
			formatDBTime(r.CheckOutStart), formatDBTime(r.CheckOutEnd),
			boolYaTidak(r.IsOvernight),
			formatDBTime(r.CheckOutOvernightStart), formatDBTime(r.CheckOutOvernightEnd),
			r.ToleranceMinutes, minWork,
			boolYaTidak(r.HasOvertime), boolYaTidak(r.HasModifier),
			boolYaTidak(r.IsWeekend), boolYaTidak(r.IsDayoff), statusLabel(r.IsActive),
			meta.Color, boolYaTidak(meta.IsSpecial), meta.SpecialStart, meta.SpecialEnd,
		})
	}
	return []reportSheet{{
		Name: "Shift", Title: title, Subtitle: subtitle,
		Columns: shiftHeaders, Rows: out,
	}}
}

func (h *handler) exportShifts(w http.ResponseWriter, _ *http.Request) {
	rows, err := loadShiftExportData(h.deps.DB)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun ekspor.")
		return
	}
	sheets := buildShiftReportSheets(rows, false)
	filename := "shift-" + time.Now().Format("20060102-150405") + ".xlsx"
	if err := writeReportXLSX(w, filename, sheets); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun ekspor.")
	}
}

func (h *handler) shiftImportTemplate(w http.ResponseWriter, _ *http.Request) {
	sheets := buildShiftReportSheets(nil, true)
	if err := writeReportXLSX(w, "template-import-shift.xlsx", sheets); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun template.")
	}
}
