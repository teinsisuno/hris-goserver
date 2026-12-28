package attendance

import (
	"fmt"
	"math"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ─── Export laporan Hitung Lembur dan UM ─────────────────────────────
//
// Bentuk laporan: judul + periode di atas, lalu per section sesuai tab Group
// (Pengaturan → Group, config `hitung-lembur-group`). Tiap section berisi
// header NIP | NAMA | TOTAL LEMBUR | UM | OV, baris karyawan, dan baris TOTAL.

const (
	overtimeSummaryUngroupedName = "Lainnya"
	overtimeSummaryAllName       = "Semua Karyawan"
)

// overtimeGroupTab is one display tab configured under Pengaturan → Group.
type overtimeGroupTab struct {
	ID    string
	Name  string
	Codes []string
}

// parseOvertimeGroupTabs reads the source group label and ordered tabs from
// the `hitung-lembur-group` config. Stored config comes from JSON, so nested
// values are map[string]any / []any.
func parseOvertimeGroupTabs(cfg map[string]any) (string, []overtimeGroupTab) {
	label := strings.TrimSpace(toString(cfg["source_group_label"]))
	byLabel, _ := cfg["by_label"].(map[string]any)
	if label == "" || byLabel == nil {
		return label, nil
	}
	rawTabs, _ := byLabel[label].([]any)
	tabs := make([]overtimeGroupTab, 0, len(rawTabs))
	for _, raw := range rawTabs {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		tab := overtimeGroupTab{
			ID:    strings.TrimSpace(toString(row["id"])),
			Name:  strings.TrimSpace(toString(row["name"])),
			Codes: normalizeGroupCodes(toStringSlice(row["codes"])),
		}
		if tab.ID == "" || tab.Name == "" {
			continue
		}
		tabs = append(tabs, tab)
	}
	return label, tabs
}

func normalizeGroupCodes(codes []string) []string {
	out := make([]string, 0, len(codes))
	seen := map[string]bool{}
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}

// overtimeSummaryExportRow is one employee row in the report export.
type overtimeSummaryExportRow struct {
	NIP         string
	Name        string
	TotalLembur float64
	UM          float64
	OV          float64
}

// overtimeSummarySection is one group block in the report export.
type overtimeSummarySection struct {
	Name string
	Rows []overtimeSummaryExportRow
}

func roundTwo(v float64) float64 {
	return math.Round(v*100) / 100
}

// overtimeMinutesToHours converts counted overtime minutes to hours for the
// TOTAL LEMBUR column (same 2-decimal rounding as the page).
func overtimeMinutesToHours(minutes int) float64 {
	if minutes == 0 {
		return 0
	}
	return roundTwo(float64(minutes) / 60)
}

// groupCodesForLabel flattens period snapshot entries to employee → codes for
// one label.
func groupCodesForLabel(entries map[int64][]periodGroupSnapshotEntry, label string) map[int64][]string {
	out := map[int64][]string{}
	label = strings.TrimSpace(label)
	if label == "" {
		return out
	}
	for empID, list := range entries {
		for _, entry := range list {
			if strings.TrimSpace(entry.Label) != label {
				continue
			}
			code := strings.TrimSpace(entry.Code)
			if code == "" || containsString(out[empID], code) {
				continue
			}
			out[empID] = append(out[empID], code)
		}
	}
	return out
}

// liveGroupCodesByEmployee reads current employee group memberships for one
// label (legacy path when no payroll period is selected).
func (h *handler) liveGroupCodesByEmployee(employeeIDs []int64, label string) map[int64][]string {
	out := map[int64][]string{}
	label = strings.TrimSpace(label)
	if label == "" || len(employeeIDs) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
	}
	h.deps.DB.Raw(`SELECT gm.employee_id, g.code FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE gm.deleted_at IS NULL AND g.deleted_at IS NULL AND g.is_active = 1
		  AND g.group_label = ? AND gm.employee_id IN ?`, label, employeeIDs).Scan(&rows)
	for _, row := range rows {
		code := strings.TrimSpace(row.Code)
		if code == "" || containsString(out[row.EmployeeID], code) {
			continue
		}
		out[row.EmployeeID] = append(out[row.EmployeeID], code)
	}
	return out
}

// buildOvertimeSummarySections assigns employees to their group tabs. An
// employee whose codes hit several tabs appears in each of them; employees in
// no tab form the trailing "Lainnya" section. Without configured tabs every
// employee sits in "Semua Karyawan". A selectedTabID (active tab on the page)
// narrows the output to that single tab. Empty sections are omitted.
func buildOvertimeSummarySections(employees []employeeRow, rows map[int64]overtimeSummaryExportRow, codesByEmp map[int64][]string, tabs []overtimeGroupTab, selectedTabID string) []overtimeSummarySection {
	selected := strings.TrimSpace(selectedTabID)
	var selectedTab *overtimeGroupTab
	if selected != "" {
		for i := range tabs {
			if tabs[i].ID == selected {
				selectedTab = &tabs[i]
				break
			}
		}
	}

	if len(tabs) == 0 {
		section := overtimeSummarySection{Name: overtimeSummaryAllName}
		for _, e := range employees {
			section.Rows = append(section.Rows, rows[e.ID])
		}
		if len(section.Rows) == 0 {
			return nil
		}
		return []overtimeSummarySection{section}
	}

	considered := tabs
	if selectedTab != nil {
		considered = []overtimeGroupTab{*selectedTab}
	}

	sections := make([]overtimeSummarySection, len(considered))
	matched := map[int64]bool{}
	for i, tab := range considered {
		sections[i].Name = tab.Name
		if len(tab.Codes) == 0 {
			continue
		}
		for _, e := range employees {
			if !codesContainAny(codesByEmp[e.ID], tab.Codes) {
				continue
			}
			sections[i].Rows = append(sections[i].Rows, rows[e.ID])
			matched[e.ID] = true
		}
	}

	if selectedTab == nil {
		other := overtimeSummarySection{Name: overtimeSummaryUngroupedName}
		for _, e := range employees {
			if !matched[e.ID] {
				other.Rows = append(other.Rows, rows[e.ID])
			}
		}
		if len(other.Rows) > 0 {
			sections = append(sections, other)
		}
	}

	out := make([]overtimeSummarySection, 0, len(sections))
	for _, section := range sections {
		if len(section.Rows) > 0 {
			out = append(out, section)
		}
	}
	return out
}

func codesContainAny(codes, want []string) bool {
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		for _, target := range want {
			if code == strings.TrimSpace(target) {
				return true
			}
		}
	}
	return false
}

func summaryReportBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "D0D0D0", Style: 1},
		{Type: "right", Color: "D0D0D0", Style: 1},
		{Type: "top", Color: "D0D0D0", Style: 1},
		{Type: "bottom", Color: "D0D0D0", Style: 1},
	}
}

// buildOvertimeSummaryWorkbook lays out the report: title, period line, then
// one block per section (section name, column header, rows, TOTAL row).
func buildOvertimeSummaryWorkbook(title, subtitle string, sections []overtimeSummarySection) *excelize.File {
	f := excelize.NewFile()
	sheet := "Hitung Lembur & UM"
	_ = f.SetSheetName("Sheet1", sheet)

	titleS, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	subtitleS, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	sectionS, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 11},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D6EAF8"}},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:    summaryReportBorders(),
	})
	headerS := headerStyle(f)
	hoursFmt := "0.##"
	textS, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    summaryReportBorders(),
	})
	hoursS, _ := f.NewStyle(&excelize.Style{
		CustomNumFmt: &hoursFmt,
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:       summaryReportBorders(),
	})
	moneyS, _ := f.NewStyle(&excelize.Style{
		NumFmt:    3, // #,##0
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:    summaryReportBorders(),
	})
	totalTextS, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E8E8E8"}},
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    summaryReportBorders(),
	})
	totalHoursS, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true},
		Fill:         excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E8E8E8"}},
		CustomNumFmt: &hoursFmt,
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:       summaryReportBorders(),
	})
	totalMoneyS, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		NumFmt:    3, // #,##0
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E8E8E8"}},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:    summaryReportBorders(),
	})

	row := 1
	f.SetCellValue(sheet, "A1", title)
	f.MergeCell(sheet, "A1", "E1")
	f.SetCellStyle(sheet, "A1", "A1", titleS)
	row++
	if subtitle != "" {
		cell := fmt.Sprintf("A%d", row)
		f.SetCellValue(sheet, cell, subtitle)
		f.MergeCell(sheet, cell, fmt.Sprintf("E%d", row))
		f.SetCellStyle(sheet, cell, cell, subtitleS)
		row++
	}
	row++ // blank line before the first section

	for _, section := range sections {
		if len(section.Rows) == 0 {
			continue
		}

		start := fmt.Sprintf("A%d", row)
		end := fmt.Sprintf("E%d", row)
		f.SetCellValue(sheet, start, section.Name)
		f.MergeCell(sheet, start, end)
		f.SetCellStyle(sheet, start, end, sectionS)
		row++

		setRow(f, sheet, row, []any{"NIP", "NAMA", "TOTAL LEMBUR", "UM", "OV"})
		f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("E%d", row), headerS)
		row++

		var sumHours, sumUM, sumOV float64
		for _, r := range section.Rows {
			f.SetCellValue(sheet, fmt.Sprintf("A%d", row), r.NIP)
			f.SetCellValue(sheet, fmt.Sprintf("B%d", row), r.Name)
			f.SetCellValue(sheet, fmt.Sprintf("C%d", row), r.TotalLembur)
			f.SetCellValue(sheet, fmt.Sprintf("D%d", row), r.UM)
			f.SetCellValue(sheet, fmt.Sprintf("E%d", row), r.OV)
			f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("B%d", row), textS)
			f.SetCellStyle(sheet, fmt.Sprintf("C%d", row), fmt.Sprintf("C%d", row), hoursS)
			f.SetCellStyle(sheet, fmt.Sprintf("D%d", row), fmt.Sprintf("E%d", row), moneyS)
			sumHours += r.TotalLembur
			sumUM += r.UM
			sumOV += r.OV
			row++
		}

		f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "TOTAL")
		f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("B%d", row))
		f.SetCellValue(sheet, fmt.Sprintf("C%d", row), roundTwo(sumHours))
		f.SetCellValue(sheet, fmt.Sprintf("D%d", row), roundTwo(sumUM))
		f.SetCellValue(sheet, fmt.Sprintf("E%d", row), roundTwo(sumOV))
		f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("B%d", row), totalTextS)
		f.SetCellStyle(sheet, fmt.Sprintf("C%d", row), fmt.Sprintf("C%d", row), totalHoursS)
		f.SetCellStyle(sheet, fmt.Sprintf("D%d", row), fmt.Sprintf("E%d", row), totalMoneyS)
		row += 2 // blank line between sections
	}

	_ = f.SetColWidth(sheet, "A", "A", 18)
	_ = f.SetColWidth(sheet, "B", "B", 32)
	_ = f.SetColWidth(sheet, "C", "C", 14)
	_ = f.SetColWidth(sheet, "D", "D", 16)
	_ = f.SetColWidth(sheet, "E", "E", 16)
	return f
}
