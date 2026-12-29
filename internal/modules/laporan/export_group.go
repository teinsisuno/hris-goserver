package laporan

import (
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
	employeedata "hris/internal/modules/employeedata"
)

func filterQueryValues(r *http.Request, key string) ([]string, bool) {
	q := r.URL.Query()
	raw, present := q[key+"[]"]
	if !present {
		var parts []string
		raw, present = q[key]
		for _, item := range raw {
			parts = append(parts, strings.Split(item, ",")...)
		}
		raw = parts
	}
	if !present {
		return nil, false
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		value := strings.TrimSpace(item)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out, true
}

// exportGroupOptions returns the dynamic filter choices shown in the
// Export Grup modal.
func (h *handler) exportGroupOptions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	wbID, _ := parsePositiveInt(q.Get("work_base_id"))
	periodID, _ := parsePositiveInt(q.Get("period_id"))
	if wbID <= 0 || periodID <= 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base dan periode wajib dipilih."}})
		return
	}
	if _, err := h.loadPeriod(periodID); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}

	compGroups, _ := employeedata.CompensationReportGroups(h.d, wbID, periodID)
	compItems := make([]httpx.H, 0, len(compGroups))
	for _, group := range compGroups {
		compItems = append(compItems, httpx.H{
			"value": group.Name,
			"label": group.Name,
			"sub":   fmt.Sprintf("%d karyawan", group.MemberCount),
		})
	}

	sections, _ := h.effectiveSections("uang-makan", "laporan_uang_makan")
	umItems := make([]httpx.H, 0, len(sections))
	for _, sec := range sections {
		umItems = append(umItems, httpx.H{
			"value": sec.Key,
			"label": sec.Label,
			"sub":   fmt.Sprintf("%d grup", len(sec.Groups)),
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"filters": []httpx.H{
			{
				"key":   "comp_groups",
				"title": "Kompensasi — Kelompok Kompensasi",
				"hint":  "Setiap kelompok terpilih menjadi satu sheet Kompensasi.",
				"items": compItems,
			},
			{
				"key":   "um_sections",
				"title": "Uang Makan — Section",
				"hint":  "Baris Uang Makan diambil dari section terpilih.",
				"items": umItems,
			},
			{
				"key":   "resume_comp_groups",
				"title": "Resume Gaji — Kelompok Kompensasi",
				"hint":  "Kelompok kompensasi untuk blok F. KOMPENSASI PERKONTAK di sheet Resume.",
				"items": compItems,
			},
		},
	})
}

func parsePositiveInt(s string) (int64, error) {
	var n int64
	for _, r := range strings.TrimSpace(s) {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid")
		}
		n = n*10 + int64(r-'0')
	}
	if n == 0 {
		return 0, fmt.Errorf("invalid")
	}
	return n, nil
}

func kompensasiSheetName(group string) string {
	tokens := strings.Fields(group)
	kept := make([]string, 0, len(tokens))
	for _, token := range tokens {
		upper := strings.ToUpper(token)
		if upper == "INPUT" || upper == "KOMPENSASI" {
			continue
		}
		if len(token) == 4 && strings.Trim(token, "0123456789") == "" {
			continue
		}
		kept = append(kept, titleToken(token))
	}
	name := strings.TrimSpace("Kompensasi " + strings.Join(kept, " "))
	if name == "Kompensasi" {
		name = "Kompensasi"
	}
	for _, bad := range []string{"\\", "/", "*", "[", "]", ":", "?"} {
		name = strings.ReplaceAll(name, bad, " ")
	}
	name = strings.Join(strings.Fields(name), " ")
	runes := []rune(name)
	if len(runes) > 31 {
		name = string(runes[:31])
	}
	return name
}

func titleToken(token string) string {
	lower := strings.ToLower(token)
	runes := []rune(lower)
	if len(runes) > 0 {
		runes[0] = unicode.ToUpper(runes[0])
	}
	return string(runes)
}

func (h *handler) exportGroup(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "export grup laporan")
	if !ok {
		return
	}

	x := excelize.NewFile()
	defer func() { _ = x.Close() }()

	// 1. Gaji Karyawan
	gajiOut := h.buildGajiReport(f, "")
	gajiRows, _ := gajiOut["data"].([]httpx.H)
	h.buildPayrollDetailSheet(x, "Gaji Karyawan", gajiRows, h.gajiSections())

	// 2. Uang Makan (section dinamis; kosong = lewati sheet)
	if umSections, present := filterQueryValues(r, "um_sections"); !present || len(umSections) > 0 {
		rows, totals, _ := h.buildUangMakan(f, umSections)
		h.buildUangMakanSheet(x, "Uang Makan", f.Period, rows, totals)
	}

	// 3. Kompensasi (satu sheet per kelompok terpilih)
	compGroups, _ := employeedata.CompensationReportGroups(h.d, f.WorkBaseID, f.PeriodID)
	selectedComp, compPresent := filterQueryValues(r, "comp_groups")
	if !compPresent {
		selectedComp = make([]string, 0, len(compGroups))
		for _, group := range compGroups {
			selectedComp = append(selectedComp, group.Name)
		}
	}
	usedNames := map[string]int{}
	for _, groupName := range selectedComp {
		rows, _ := employeedata.CompensationReportRows(h.d, f.WorkBaseID, f.PeriodID, []string{groupName})
		if len(rows) == 0 {
			continue
		}
		sheet := kompensasiSheetName(groupName)
		usedNames[sheet]++
		if usedNames[sheet] > 1 {
			sheet = fmt.Sprintf("%s (%d)", sheet, usedNames[sheet])
		}
		h.buildKompensasiSheet(x, sheet, f, rows)
	}

	// 4. Resume Gaji
	selectedResume, resumePresent := filterQueryValues(r, "resume_comp_groups")
	if !resumePresent {
		selectedResume = make([]string, 0, len(compGroups))
		for _, group := range compGroups {
			selectedResume = append(selectedResume, group.Name)
		}
	}
	res := h.buildResumeGaji(f, "", selectedResume)
	h.buildResumeGajiSheet(x, "Resume", res)

	// 5. Rekap Gaji
	rekapRows, rekapTotals := h.buildRekapGaji(f)
	h.buildRekapGajiSheet(x, "Rekap Gaji", f, rekapRows, rekapTotals)

	filename := "GAJI_KUS_" + safeFile(f.Period.Name) + ".xlsx"
	h.sendWorkbook(w, x, filename)
}
