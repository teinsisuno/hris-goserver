package laporan

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
	attendancemodule "hris/internal/modules/attendance"
)

const umReportType = "laporan_uang_makan"

func (h *handler) umSections() []section {
	sections, _ := h.effectiveSections("uang-makan", umReportType)
	return sections
}

func sectionKeysFromQuery(r *http.Request) []string {
	raw := strings.TrimSpace(r.URL.Query().Get("sections"))
	if raw == "" {
		return nil
	}
	out := make([]string, 0)
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		key := strings.TrimSpace(part)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return out
}

func allowedGroupsForSections(sections []section, keys []string) map[string]bool {
	if len(keys) == 0 {
		return nil
	}
	wanted := map[string]bool{}
	for _, key := range keys {
		wanted[key] = true
	}
	allowed := map[string]bool{}
	for _, sec := range sections {
		if !wanted[sec.Key] {
			continue
		}
		for _, group := range sec.Groups {
			allowed[group] = true
		}
	}
	return allowed
}

const (
	ruleJKT      = "jkt"
	ruleALLIN    = "allin"
	ruleTKN      = "tkn"
	rulePrinting = "printing"
	ruleSPC      = "spc"
	ruleSPR      = "spr"
)

var uangMakanRules = map[string]bool{ruleJKT: true, ruleALLIN: true, ruleTKN: true, ruleSPC: true}

var defaultGroupRules = map[string]string{
	"JAKARTA":  ruleJKT,
	"ALL IN":   ruleALLIN,
	"AUTO SPV": ruleALLIN,
	"PRODUKSI": rulePrinting,
	"SECURITY": rulePrinting,
	"DRIVER":   ruleSPR,
}

type overtimeRec struct {
	EmployeeID int64
	Date       string
	Lembur     float64
	UMCode     string
	Nominal    float64
	Insentif   float64
	Status     string
}

// loadUMGroupRules reads report_configs lembur_uang_makan group_rules with
// built-in defaults (same mapping as the old Lembur & Uang Makan report).
func (h *handler) loadUMGroupRules() map[string]string {
	rules := map[string]string{}
	for k, v := range defaultGroupRules {
		rules[k] = v
	}
	var cfg string
	h.d.DB.Raw(`SELECT COALESCE(config,'') FROM report_configs
		WHERE report_type = 'lembur_uang_makan' AND deleted_at IS NULL
		ORDER BY id DESC LIMIT 1`).Scan(&cfg)
	if strings.TrimSpace(cfg) == "" {
		return rules
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(cfg), &parsed); err != nil {
		return rules
	}
	if raw, ok := parsed["group_rules"].(map[string]any); ok {
		for code, value := range raw {
			rule, _ := value.(string)
			if code == "" || rule == "" {
				continue
			}
			// Accept only known rule codes.
			if _, known := map[string]bool{
				ruleJKT: true, ruleALLIN: true, ruleTKN: true,
				rulePrinting: true, ruleSPC: true, ruleSPR: true,
			}[rule]; known {
				rules[code] = rule
			}
		}
	}
	return rules
}

func ruleForGroup(code string, rules map[string]string) string {
	if code == "" {
		return ruleALLIN
	}
	if rule, ok := rules[code]; ok {
		return rule
	}
	return ruleALLIN
}

func (h *handler) periodDateRange(p *period) (string, string) {
	end := p.EndDate
	loc, err := time.LoadLocation(h.d.Cfg.Timezone)
	if err != nil {
		loc = time.Local
	}
	today := time.Now().In(loc).Format("2006-01-02")
	if end == "" || end > today {
		end = today
	}
	return p.StartDate, end
}

func (h *handler) loadOvertimeRows(p *period, employeeIDs []int64) map[int64][]overtimeRec {
	out := map[int64][]overtimeRec{}
	if len(employeeIDs) == 0 {
		return out
	}
	start, end := h.periodDateRange(p)
	rows, err := attendancemodule.NewReadService(h.d.DB).OvertimeRange(p.ID, employeeIDs, start, end)
	if err != nil {
		return out
	}
	for _, r := range rows {
		out[r.EmployeeID] = append(out[r.EmployeeID], overtimeRec{
			EmployeeID: r.EmployeeID, Date: r.Date, Lembur: r.Lembur,
			UMCode: r.UMCode, Nominal: r.Nominal, Insentif: r.Insentif, Status: r.Status,
		})
	}
	return out
}

// rekapUmBucket maps the overtime engine's um_code to the count bucket and
// nominal column used by the Rekap Uang Makan layout.
func rekapUmBucket(code string, isSaturday bool) (bucket, column string) {
	switch code {
	case "DUA":
		if isSaturday {
			return "2", "lembur_sabtu"
		}
		return "UM", "uang_makan"
	case "Half":
		if isSaturday {
			return "2", "lembur_sabtu"
		}
		return "HALF", "lembur_minggu"
	case "FULL":
		if isSaturday {
			return "FULL", "lembur_sabtu"
		}
		return "FULL_D", "lembur_minggu"
	}
	return "", ""
}

type umRow struct {
	ID        int64              `json:"id"`
	Name      string             `json:"name"`
	GroupCode string             `json:"group_code"`
	GroupName string             `json:"group_name"`
	Jabatan   string             `json:"jabatan"`
	Gender    string             `json:"gender"`
	Counts    map[string]int     `json:"counts"`
	Nominals  map[string]float64 `json:"nominals"`
	Total     float64            `json:"total"`
}

func (h *handler) buildUangMakan(f *filters, sectionKeys []string) ([]umRow, httpx.H, []section) {
	employees := h.loadEmployees(f.Period, f.WorkBaseID)
	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}
	overtimes := h.loadOvertimeRows(f.Period, ids)
	rules := h.loadUMGroupRules()
	masters := h.groupMasters()
	sections := h.umSections()
	allowed := allowedGroupsForSections(sections, sectionKeys)

	rows := make([]umRow, 0, len(employees))
	for i := range employees {
		emp := &employees[i]
		if allowed != nil && !allowed[emp.GroupCode] {
			continue
		}
		records := overtimes[emp.ID]
		rule := ruleForGroup(emp.GroupCode, rules)
		isUangMakan := uangMakanRules[rule]
		nominalJadiInsentif := rule == ruleSPC || rule == ruleTKN

		counts := map[string]int{"UM": 0, "2": 0, "FULL": 0, "HALF": 0, "FULL_D": 0}
		nominals := map[string]float64{
			"uang_makan": 0, "lembur_sabtu": 0, "lembur_minggu": 0,
			"insentif": 0, "pblt": 0, "revisi": 0,
		}

		endInsentif := 0.0
		for idx, rec := range records {
			isSaturday := parseDate(rec.Date).Weekday() == time.Saturday
			bucket, column := rekapUmBucket(rec.UMCode, isSaturday)
			if bucket != "" {
				counts[bucket]++
				if column != "uang_makan" || isUangMakan {
					nominals[column] += rec.Nominal
				}
			}
			if nominalJadiInsentif && rec.Nominal > 0 {
				nominals["insentif"] += rec.Nominal
			}
			if rec.Date == f.Period.EndDate || idx == len(records)-1 {
				endInsentif = rec.Insentif
			}
		}
		if !nominalJadiInsentif {
			nominals["insentif"] = endInsentif
		}

		total := 0.0
		for k, v := range nominals {
			nominals[k] = round2(v)
			total += nominals[k]
		}

		jabatan := emp.Position
		if jabatan == "" {
			jabatan = "-"
		}
		gender := emp.Gender
		if gender == "" {
			gender = "P"
		}
		groupName := ""
		if emp.GroupCode != "" {
			groupName = emp.GroupCode
			if m, ok := masters[emp.GroupCode]; ok && m.Name != "" {
				groupName = m.Name
			}
		}

		rows = append(rows, umRow{
			ID: emp.ID, Name: emp.Name, GroupCode: emp.GroupCode, GroupName: groupName,
			Jabatan: jabatan, Gender: gender,
			Counts: counts, Nominals: nominals, Total: round2(total),
		})
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].GroupName != rows[j].GroupName {
			return rows[i].GroupName < rows[j].GroupName
		}
		return rows[i].Name < rows[j].Name
	})

	totals := umTotals(rows)
	return rows, totals, sections
}

func umTotals(rows []umRow) httpx.H {
	counts := map[string]int{"UM": 0, "2": 0, "FULL": 0, "HALF": 0, "FULL_D": 0}
	nominals := map[string]float64{
		"uang_makan": 0, "lembur_sabtu": 0, "lembur_minggu": 0,
		"insentif": 0, "pblt": 0, "revisi": 0,
	}
	total := 0.0
	for _, row := range rows {
		for k, v := range row.Counts {
			counts[k] += v
		}
		for k, v := range row.Nominals {
			nominals[k] += v
		}
		total += row.Total
	}
	for k, v := range nominals {
		nominals[k] = round2(v)
	}
	return httpx.H{
		"counts":    counts,
		"nominals":  nominals,
		"total":     round2(total),
		"employees": len(rows),
	}
}

func (h *handler) uangMakanData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan uang makan")
	if !ok {
		return
	}
	rows, totals, sections := h.buildUangMakan(f, sectionKeysFromQuery(r))
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":     rows,
		"totals":   totals,
		"sections": sections,
		"period":   h.payrollPeriodPayload(f.Period, ""),
	})
}

// ───────────────────────── export ─────────────────────────

func umTitle(p *period) string {
	months := []string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}
	fmtDate := func(s string) string {
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			return s
		}
		return fmt.Sprintf("%d %s", t.Day(), months[int(t.Month())-1])
	}
	start := fmtDate(p.StartDate)
	endDate := fmtDate(p.EndDate)
	if t, err := time.Parse("2006-01-02", p.EndDate); err == nil {
		endDate = fmt.Sprintf("%s %d", endDate, t.Year())
	}
	return fmt.Sprintf("REKAP UANG MAKAN — %s (%s - %s)", strings.ToUpper(p.Name), start, endDate)
}

func (h *handler) uangMakanExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan uang makan")
	if !ok {
		return
	}
	rows, totals, _ := h.buildUangMakan(f, sectionKeysFromQuery(r))
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data uang makan untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Rekap_Uang_Makan_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeUangMakanWorkbook(w, f.Period, rows, totals, filename)
}

func (h *handler) writeUangMakanWorkbook(w http.ResponseWriter, p *period, rows []umRow, totals httpx.H, filename string) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	h.buildUangMakanSheet(f, "Sheet1", p, rows, totals)
	h.sendWorkbook(w, f, filename)
}

func (h *handler) buildUangMakanSheet(f *excelize.File, sheet string, p *period, rows []umRow, totals httpx.H) {
	prepareSheetName(f, sheet)

	border := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 12},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	headStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Border:    border,
	})
	cellStyle, _ := f.NewStyle(&excelize.Style{
		Border: border,
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	centerStyle, _ := f.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	moneyStyle, _ := f.NewStyle(&excelize.Style{
		Border:    border,
		NumFmt:    3,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	totalMoney, _ := f.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Bold: true},
		Border: border,
		NumFmt: 3,
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})

	_ = f.SetCellValue(sheet, "A1", umTitle(p))
	_ = f.MergeCell(sheet, "A1", "P1")
	_ = f.SetCellStyle(sheet, "A1", "P1", titleStyle)
	_ = f.SetRowHeight(sheet, 1, 24)

	headers := map[string]string{
		"A3": "No", "B3": "Nama", "C3": "Group", "D3": "Jabatan",
		"E3": "LEMBUR", "J3": "UANG MAKAN", "K3": "LEMBUR SABTU",
		"L3": "LEMBUR MINGGU", "M3": "INSENTIF", "N3": "PBLT", "O3": "REVISI", "P3": "TOTAL",
	}
	for cell, text := range headers {
		_ = f.SetCellValue(sheet, cell, text)
	}
	_ = f.MergeCell(sheet, "E3", "I3")
	_ = f.SetCellStyle(sheet, "A3", "P3", headStyle)
	_ = f.SetCellStyle(sheet, "E3", "I3", headStyle)
	_ = f.SetRowHeight(sheet, 3, 22)

	subHeaders := []string{"UM", "2", "FULL", "1/2 HK", "FULL D"}
	for i, text := range subHeaders {
		cell := fmt.Sprintf("%s4", colName(5+i))
		_ = f.SetCellValue(sheet, cell, text)
	}
	_ = f.SetCellStyle(sheet, "A4", "P4", headStyle)

	firstData := 5
	rowNum := firstData
	for i, row := range rows {
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), i+1)
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", rowNum), row.Name)
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", rowNum), row.GroupName)
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", rowNum), row.Jabatan)
		countCols := []struct {
			col string
			key string
		}{{"E", "UM"}, {"F", "2"}, {"G", "FULL"}, {"H", "HALF"}, {"I", "FULL_D"}}
		for _, cc := range countCols {
			if row.Counts[cc.key] > 0 {
				_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", cc.col, rowNum), row.Counts[cc.key])
			}
		}
		moneyCols := []struct {
			col string
			key string
		}{
			{"J", "uang_makan"}, {"K", "lembur_sabtu"}, {"L", "lembur_minggu"},
			{"M", "insentif"}, {"N", "pblt"}, {"O", "revisi"},
		}
		for _, mc := range moneyCols {
			if row.Nominals[mc.key] > 0 {
				_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", mc.col, rowNum), row.Nominals[mc.key])
			}
		}
		if row.Total > 0 {
			_ = f.SetCellValue(sheet, fmt.Sprintf("P%d", rowNum), row.Total)
		}

		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("A%d", rowNum), centerStyle)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", rowNum), fmt.Sprintf("D%d", rowNum), cellStyle)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("E%d", rowNum), fmt.Sprintf("I%d", rowNum), centerStyle)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("J%d", rowNum), fmt.Sprintf("P%d", rowNum), moneyStyle)
		rowNum++
	}

	lastData := rowNum - 1
	totalRow := rowNum
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", totalRow), "TOTAL")
	_ = f.MergeCell(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("D%d", totalRow))
	countCols := []struct {
		col string
		key string
	}{{"E", "UM"}, {"F", "2"}, {"G", "FULL"}, {"H", "HALF"}, {"I", "FULL_D"}}
	_ = totals
	for _, cc := range countCols {
		_ = f.SetCellFormula(sheet, fmt.Sprintf("%s%d", cc.col, totalRow),
			fmt.Sprintf("SUM(%s%d:%s%d)", cc.col, firstData, cc.col, lastData))
	}
	moneyCols := []struct {
		col string
		key string
	}{
		{"J", "uang_makan"}, {"K", "lembur_sabtu"}, {"L", "lembur_minggu"},
		{"M", "insentif"}, {"N", "pblt"}, {"O", "revisi"},
	}
	for _, mc := range moneyCols {
		_ = f.SetCellFormula(sheet, fmt.Sprintf("%s%d", mc.col, totalRow),
			fmt.Sprintf("SUM(%s%d:%s%d)", mc.col, firstData, mc.col, lastData))
	}
	_ = f.SetCellFormula(sheet, fmt.Sprintf("P%d", totalRow),
		fmt.Sprintf("SUM(P%d:P%d)", firstData, lastData))

	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("I%d", totalRow), totalStyle)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("J%d", totalRow), fmt.Sprintf("P%d", totalRow), totalMoney)

	widths := map[string]float64{"A": 5, "B": 30, "C": 14, "D": 22, "E": 8, "F": 8, "G": 8, "H": 8, "I": 8, "J": 16, "K": 14, "L": 14, "M": 14, "N": 12, "O": 12, "P": 16}
	for col, width := range widths {
		_ = f.SetColWidth(sheet, col, col, width)
	}

}

func parseDate(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}
