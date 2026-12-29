package reports

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

type payrollSection struct {
	Key   string
	Label string
	Codes []string
}

func (h *handler) payrollSections() []payrollSection {
	cfg, err := payrollread.NewReadService(h.d.DB).Config("gaji_karyawan")
	if err != nil || cfg == nil || len(cfg.Raw) == 0 {
		return []payrollSection{
			{Key: "A", Label: "A. KARYAWAN ALL IN", Codes: []string{"ALL IN", "AUTO SPV"}},
			{Key: "B", Label: "B. KARYAWAN BULANAN PRINT", Codes: []string{"JAKARTA", "PRODUKSI", "SECURITY", "DRIVER"}},
		}
	}

	var parsed map[string]any
	if err := json.Unmarshal(cfg.Raw, &parsed); err != nil {
		return nil
	}
	labels := map[string]string{}
	if rawLabels, ok := parsed["section_labels"].(map[string]any); ok {
		for k, v := range rawLabels {
			if s, ok := v.(string); ok {
				labels[k] = s
			}
		}
	}

	out := []payrollSection{}
	switch sections := parsed["sections"].(type) {
	case map[string]any:
		keys := make([]string, 0, len(sections))
		for k := range sections {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			codes := toStringSlice(sections[key])
			out = append(out, payrollSection{Key: key, Label: sectionLabel(key, labels[key]), Codes: codes})
		}
	case []any:
		for i, item := range sections {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			key, _ := m["key"].(string)
			if key == "" {
				key = string(rune('A' + i))
			}
			label, _ := m["label"].(string)
			codes := toStringSlice(m["codes"])
			if label == "" {
				label = labels[key]
			}
			out = append(out, payrollSection{Key: key, Label: sectionLabel(key, label), Codes: codes})
		}
	}
	return out
}

func sectionLabel(key, label string) string {
	if label != "" {
		return label
	}
	switch key {
	case "A":
		return "A. KARYAWAN ALL IN"
	case "B":
		return "B. KARYAWAN BULANAN PRINT"
	default:
		return key
	}
}

func toStringSlice(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (h *handler) payrollIncluded() map[string]bool {
	out := map[string]bool{}
	for _, section := range h.payrollSections() {
		for _, code := range section.Codes {
			out[code] = true
		}
	}
	return out
}

func includesGroups(groups []string, included map[string]bool) bool {
	if len(groups) == 0 {
		return false
	}
	for _, g := range groups {
		if included[g] {
			return true
		}
	}
	return false
}

func sectionForGroups(groups []string, sections []payrollSection) *payrollSection {
	for i := range sections {
		for _, g := range groups {
			if contains(sections[i].Codes, g) {
				return &sections[i]
			}
		}
	}
	return nil
}

// ───────────────────────── pay record source ─────────────────────────

type payRow struct {
	ID           int64
	EmployeeID   int64
	Segment      string
	GajiPokok    float64
	Premi        float64
	Insentif     float64
	TJMK         float64
	Tunjangan    float64
	HariKerja    int
	LM           float64
	LMCount      float64
	LemburCount  float64
	Gaji         float64
	UpahLembur   float64
	Revisi       float64
	PremiHadir   float64
	GajiKotor    float64
	BpjsTk       float64
	BpjsKs       float64
	BpjsPen      float64
	Pph          float64
	Cashbon      float64
	PotonganLain float64
	Pblt         float64
	GajiBersih   float64
	Notes        string
	NoUrut       *int
	NIP          string
	EmployeeCode string
}

func (h *handler) loadPayrollRows(f *filters, segment string) []payRow {
	employeeIDs := employeeIDs(h.loadEmployees(f.Period, f.WorkBaseID))
	if len(employeeIDs) == 0 {
		return []payRow{}
	}

	if f.Period.IsSplit && segment == "" {
		segment = "A"
	}
	reportSegment := ""
	if f.Period.IsSplit {
		reportSegment = segment
	}
	rows, err := payrollread.NewReadService(h.d.DB).ReportRecords(f.PeriodID, employeeIDs, reportSegment)
	if err != nil {
		return []payRow{}
	}
	out := make([]payRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, payRow{
			ID: r.ID, EmployeeID: r.EmployeeID, Segment: r.Segment,
			GajiPokok: r.GajiPokok, Premi: r.Premi, Insentif: r.Insentif, TJMK: r.TJMasaKerja,
			Tunjangan: r.Tunjangan, HariKerja: r.HariKerja, LM: r.Lm,
			LMCount: r.LmCount, LemburCount: r.LemburCount, Gaji: r.Gaji,
			UpahLembur: r.UpahLembur, Revisi: r.Revisi, PremiHadir: r.PremiHadir,
			GajiKotor: r.GajiKotor, BpjsTk: r.BpjsTk, BpjsKs: r.BpjsKs,
			BpjsPen: r.BpjsPen, Pph: r.Pph, Cashbon: r.Cashbon, PotonganLain: r.PotonganLain,
			Pblt: r.Pblt, GajiBersih: r.GajiBersih, Notes: r.Notes, NoUrut: r.NoUrut,
			NIP: r.NIP, EmployeeCode: r.EmployeeCode,
		})
	}
	return out
}

func (h *handler) payrollEmployeeMap(f *filters) map[int64]*employeeInfo {
	employees := h.loadEmployees(f.Period, f.WorkBaseID)
	out := map[int64]*employeeInfo{}
	for i := range employees {
		out[employees[i].ID] = &employees[i]
	}
	return out
}

func formatJoinDate(s string) string {
	if s == "" {
		return "-"
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "-"
	}
	return t.Format("02-Jan-2006")
}

// ───────────────────────── laporan payroll ─────────────────────────

func (h *handler) laporanPayroll(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	out := h.buildLaporanPayroll(f, r.URL.Query().Get("segment"))
	httpx.JSON(w, http.StatusOK, out)
}

func (h *handler) buildLaporanPayroll(f *filters, segment string) httpx.H {
	rows := h.loadPayrollRows(f, segment)
	emps := h.payrollEmployeeMap(f)
	included := h.payrollIncluded()
	sections := h.payrollSections()

	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		emp := emps[row.EmployeeID]
		if emp == nil {
			continue
		}
		groups := groupCodesOf(emp)
		if !includesGroups(groups, included) {
			continue
		}
		joinDate := emp.TenureStart
		if joinDate == "" {
			joinDate = emp.WHStart
		}
		gender := emp.Gender
		if gender == "" {
			gender = "-"
		}
		masaKerja := 0
		if t, err := time.Parse("2006-01-02", joinDate); err == nil {
			if end, err := time.Parse("2006-01-02", f.Period.EndDate); err == nil {
				masaKerja = diffMonths(t, end)
			}
		}
		data = append(data, httpx.H{
			"id":                  row.ID,
			"employee_id":         emp.ID,
			"employee_code":       firstNonEmpty(emp.EmployeeCode, emp.NIP, "-"),
			"name":                emp.Name,
			"department":          firstNonEmpty(emp.Department, "-"),
			"position":            firstNonEmpty(emp.Position, "-"),
			"gender":              gender,
			"join_year":           formatJoinDate(joinDate),
			"masa_kerja":          masaKerja,
			"status_ptkp":         firstNonEmpty(emp.PTKP, "-"),
			"groups":              groups,
			"is_extra":            false,
			"bank_name":           firstNonEmpty(emp.BankName, "-"),
			"bank_account_number": firstNonEmpty(emp.BankAccount, "-"),
			"bank_account_name":   firstNonEmpty(emp.BankAccountName, "-"),
			"bank_cabang":         emp.BankCabang,
			"notes":               row.Notes,
			"gaji_pokok":          row.GajiPokok,
			"premi":               row.Premi,
			"insentif":            row.Insentif,
			"tj_masa_kerja":       row.TJMK,
			"tunjangan":           row.Tunjangan,
			"hari_kerja":          row.HariKerja,
			"lm":                  int(row.LM),
			"lm_count":            int(row.LMCount),
			"lembur_count":        int(row.LemburCount),
			"gaji":                row.Gaji,
			"upah_lembur":         row.UpahLembur,
			"revisi":              row.Revisi,
			"premi_hadir":         row.PremiHadir,
			"pblt":                row.Pblt,
			"total":               row.GajiKotor,
			"bpjs_tk":             row.BpjsTk,
			"bpjs_ks":             row.BpjsKs,
			"bpjs_pen":            row.BpjsPen,
			"cashbon":             row.Cashbon,
			"pph":                 row.Pph,
			"pot_bank":            row.PotonganLain,
			"gaji_bersih":         row.GajiBersih,
		})
	}
	if len(emps) > 0 {
		data = h.appendLaporanPayrollExtras(data, f, segment, sections, included)
	}

	return httpx.H{
		"data":   data,
		"period": h.payrollPeriodPayload(f.Period, segment),
	}
}

// ───────────────────────── extra employees (laporan payroll) ─────────────────────────

type laporanExtraEmployee struct {
	ID           int64  `gorm:"column:id"`
	Nama         string `gorm:"column:nama"`
	Kode         string `gorm:"column:kode"`
	Gender       string `gorm:"column:gender"`
	StatusPtkp   string `gorm:"column:status_ptkp"`
	KomponenGaji string `gorm:"column:komponen_gaji"`
	CreatedDate  string `gorm:"column:created_date"`
}

func (h *handler) primaryWorkBaseID() int64 {
	var id int64
	_ = h.d.DB.Table("work_bases").Select("id").
		Where("is_primary = 1 AND deleted_at IS NULL AND is_active = 1").
		Order("id").Scan(&id).Error
	return id
}

// extraSectionKey returns the section that holds extra employees (the section
// containing ALL IN) and whether they belong to this report run: primary work
// base only, and on split periods only the segment whose section holds ALL IN.
func (h *handler) extraSectionKey(f *filters, segment string, sections []payrollSection, included map[string]bool) (string, bool) {
	if !included["ALL IN"] {
		return "", false
	}
	if primary := h.primaryWorkBaseID(); primary > 0 && f.WorkBaseID != primary {
		return "", false
	}
	seg := segment
	if f.Period.IsSplit && seg == "" {
		seg = "A"
	}
	for _, section := range sections {
		if !contains(section.Codes, "ALL IN") {
			continue
		}
		if f.Period.IsSplit && section.Key != seg {
			continue
		}
		return section.Key, true
	}
	return "", false
}

// loadExtraEmployees reads extra employees that already existed at the end of
// the period (same created_date filter as the Payroll tab).
func (h *handler) loadExtraEmployees(f *filters) []laporanExtraEmployee {
	var rows []laporanExtraEmployee
	if err := h.d.DB.Table("extra_employees").
		Select(`id, nama, COALESCE(kode,'') AS kode, COALESCE(gender,'') AS gender,
			COALESCE(status_ptkp,'') AS status_ptkp, COALESCE(komponen_gaji,'{}') AS komponen_gaji,
			COALESCE(DATE_FORMAT(created_at,'%Y-%m-%d'),'') AS created_date`).
		Order("id").Scan(&rows).Error; err != nil {
		return nil
	}
	out := make([]laporanExtraEmployee, 0, len(rows))
	for _, row := range rows {
		if f.Period.EndDate != "" && row.CreatedDate != "" && row.CreatedDate > f.Period.EndDate {
			continue
		}
		out = append(out, row)
	}
	return out
}

// appendLaporanPayrollExtras mirrors the extra-employee rules on the Gaji
// Karyawan page: they belong to the primary work base, to the section that
// holds ALL IN, and only to periods that have already started for them.
func (h *handler) appendLaporanPayrollExtras(data []httpx.H, f *filters, segment string, sections []payrollSection, included map[string]bool) []httpx.H {
	if _, ok := h.extraSectionKey(f, segment, sections, included); !ok {
		return data
	}
	rows := h.loadExtraEmployees(f)
	for _, row := range rows {
		var g map[string]any
		_ = json.Unmarshal([]byte(row.KomponenGaji), &g)
		if g == nil {
			g = map[string]any{}
		}
		data = append(data, httpx.H{
			"id":                  -(90000000 + row.ID),
			"employee_id":         row.ID,
			"employee_code":       firstNonEmpty(row.Kode, "-"),
			"name":                row.Nama,
			"department":          "-",
			"position":            "-",
			"gender":              firstNonEmpty(row.Gender, "-"),
			"join_year":           "-",
			"masa_kerja":          0,
			"status_ptkp":         firstNonEmpty(row.StatusPtkp, "-"),
			"groups":              []string{"ALL IN"},
			"is_extra":            true,
			"bank_name":           "-",
			"bank_account_number": "-",
			"bank_account_name":   row.Nama,
			"bank_cabang":         "",
			"notes":               "",
			"gaji_pokok":          num(g["gaji_pokok"]),
			"premi":               num(g["premi"]),
			"tj_masa_kerja":       num(g["tj_mk"]),
			"tunjangan":           num(g["tunjangan"]),
			"hari_kerja":          0,
			"lm":                  0,
			"lm_count":            0,
			"lembur_count":        0,
			"gaji":                0,
			"upah_lembur":         0,
			"revisi":              0,
			"premi_hadir":         0,
			"pblt":                0,
			"total":               num(g["total_gaji"]),
			"bpjs_tk":             0,
			"bpjs_ks":             0,
			"bpjs_pen":            0,
			"cashbon":             num(g["cashbon"]),
			"pph":                 0,
			"pot_bank":            0,
			"gaji_bersih":         num(g["total_terima"]),
		})
	}
	return data
}

func (h *handler) payrollPeriodPayload(p *period, segment string) httpx.H {
	return httpx.H{
		"id":                 p.ID,
		"name":               p.Name,
		"is_split":           p.IsSplit,
		"segment":            segment,
		"end_date":           p.EndDate,
		"tanggal_penggajian": p.TanggalPenggajian,
	}
}

func groupCodesOf(emp *employeeInfo) []string {
	if emp.GroupCode == "" {
		return []string{}
	}
	return []string{emp.GroupCode}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (h *handler) exportLaporanPayroll(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	out := h.buildLaporanPayroll(f, r.URL.Query().Get("segment"))
	rows, _ := out["data"].([]httpx.H)
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data payroll untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Laporan_Gaji_Karyawan_" + safeFile(f.Period.Name) + ".xlsx"
	h.writePayrollDetailWorkbook(w, rows, h.payrollSections(), filename)
}

// detail is the legacy tab endpoint; the current Vue page uses
// laporan-payroll, so this is a shaped alias and never 500s.
func (h *handler) payrollDetail(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	out := h.buildLaporanPayroll(f, r.URL.Query().Get("segment"))
	data := out["data"]
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data, "period_name": f.Period.Name})
}

func (h *handler) exportPayrollDetail(w http.ResponseWriter, r *http.Request) {
	h.exportLaporanPayroll(w, r)
}

// ───────────────────────── resume ─────────────────────────

// extraEmployeeResumeLabel is the row label for extra employees in the resume
// table (mirrors ExtraEmployee::RESUME_LABEL in the reference app).
const extraEmployeeResumeLabel = "UMUM 2"

func (h *handler) payrollResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, h.buildPayrollResume(f, r.URL.Query().Get("segment")))
}

// buildPayrollResume aggregates saved pay_records by position inside each
// configured payroll section (the same section/group layout as the Payroll
// tab). Extra employees are added to the section holding ALL IN as row "UMUM 2".
func (h *handler) buildPayrollResume(f *filters, segment string) httpx.H {
	rows := h.loadPayrollRows(f, segment)
	emps := h.payrollEmployeeMap(f)
	sections := h.payrollSections()
	included := h.payrollIncluded()

	type agg struct {
		Position   string
		L, P       int
		Gaji       float64
		Lembur     float64
		Revisi     float64
		TJMK       float64
		Tunjangan  float64
		PremiHadir float64
		Pblt       float64
		Total      float64 // gaji kotor di luar lembur
		TotalPlus  float64 // gaji kotor termasuk lembur
		BpjsTk     float64
		BpjsKs     float64
		BpjsPen    float64
		Cashbon    float64
		Pph        float64
		Terima     float64
	}

	bySection := make(map[string]map[string]*agg, len(sections))
	for _, section := range sections {
		bySection[section.Key] = map[string]*agg{}
	}

	for _, row := range rows {
		emp := emps[row.EmployeeID]
		if emp == nil {
			continue
		}
		match := sectionForGroups(groupCodesOf(emp), sections)
		if match == nil {
			continue // group not placed in any section => not payroll
		}
		position := emp.Position
		if position == "" {
			position = "TANPA BAGIAN"
		}
		bucket := bySection[match.Key]
		if bucket == nil {
			bucket = map[string]*agg{}
			bySection[match.Key] = bucket
		}
		a := bucket[position]
		if a == nil {
			a = &agg{Position: position}
			bucket[position] = a
		}
		if emp.Gender == "L" {
			a.L++
		} else if emp.Gender == "P" {
			a.P++
		}
		a.Gaji += row.Gaji
		a.Lembur += row.UpahLembur
		a.Revisi += row.Revisi
		a.TJMK += row.TJMK
		a.Tunjangan += row.Tunjangan
		a.PremiHadir += row.PremiHadir
		a.Pblt += row.Pblt
		a.Total += row.GajiKotor - row.UpahLembur
		a.TotalPlus += row.GajiKotor
		a.BpjsTk += row.BpjsTk
		a.BpjsKs += row.BpjsKs
		a.BpjsPen += row.BpjsPen
		a.Cashbon += row.Cashbon
		a.Pph += row.Pph
		a.Terima += row.GajiBersih
	}

	if key, ok := h.extraSectionKey(f, segment, sections, included); ok {
		extras := h.loadExtraEmployees(f)
		if len(extras) > 0 {
			bucket := bySection[key]
			if bucket == nil {
				bucket = map[string]*agg{}
				bySection[key] = bucket
			}
			a := &agg{Position: extraEmployeeResumeLabel}
			for _, row := range extras {
				var g map[string]any
				_ = json.Unmarshal([]byte(row.KomponenGaji), &g)
				if g == nil {
					g = map[string]any{}
				}
				gender := strings.ToLower(strings.TrimSpace(row.Gender))
				if gender == "male" || gender == "l" {
					a.L++
				} else {
					a.P++
				}
				a.TJMK += num(g["tj_mk"])
				a.Tunjangan += num(g["tunjangan"])
				a.Total += num(g["total_gaji"])
				a.TotalPlus += num(g["total_gaji"])
				a.Cashbon += num(g["cashbon"])
				a.Pph += num(g["ttl_pph"])
				a.Terima += num(g["total_terima"])
			}
			bucket[a.Position] = a
		}
	}

	outSections := make([]httpx.H, 0, len(sections))
	for _, section := range sections {
		bucket := bySection[section.Key]
		data := make([]httpx.H, 0, len(bucket))
		for _, a := range bucket {
			data = append(data, httpx.H{
				"bagian":             a.Position,
				"jml_karyawan_l":     a.L,
				"jml_karyawan_p":     a.P,
				"jml_karyawan_total": a.L + a.P,
				"gaji":               round2(a.Gaji),
				"lembur":             round2(a.Lembur),
				"revisi":             round2(a.Revisi),
				"tj_masa_kerja":      round2(a.TJMK),
				"tunjangan":          round2(a.Tunjangan),
				"premi_hadir":        round2(a.PremiHadir),
				"pblt":               round2(a.Pblt),
				"total":              round2(a.Total),
				"total_plus_lembur":  round2(a.TotalPlus),
				"bpjs_tk":            round2(a.BpjsTk),
				"bpjs_ks":            round2(a.BpjsKs),
				"bpjs_pen":           round2(a.BpjsPen),
				"cashbon":            round2(a.Cashbon),
				"revisi_pph":         round2(a.Pph),
				"total_terima":       round2(a.Terima),
			})
		}
		sort.SliceStable(data, func(i, j int) bool {
			return data[i]["bagian"].(string) < data[j]["bagian"].(string)
		})
		outSections = append(outSections, httpx.H{
			"key":   section.Key,
			"label": section.Label,
			"data":  data,
		})
	}

	periodName := f.Period.Name
	if f.Period.IsSplit && segment != "" {
		periodName += " (Segmen " + segment + ")"
	}
	return httpx.H{
		"period":      h.payrollPeriodPayload(f.Period, segment),
		"period_name": periodName,
		"sections":    outSections,
	}
}

func (h *handler) exportPayrollResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	out := h.buildPayrollResume(f, r.URL.Query().Get("segment"))
	sections, _ := out["sections"].([]httpx.H)
	hasData := false
	for _, section := range sections {
		if rows, _ := section["data"].([]httpx.H); len(rows) > 0 {
			hasData = true
			break
		}
	}
	if !hasData {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data resume payroll untuk diekspor pada periode & buku ini.")
		return
	}
	periodName, _ := out["period_name"].(string)
	filename := "Laporan_Resume_" + safeFile(periodName) + ".xlsx"
	h.writePayrollResumeWorkbook(w, sections, periodName, filename)
}

// ───────────────────────── kirim all ─────────────────────────

func (h *handler) kirimAll(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	data, segment := h.buildKirimAll(f, r.URL.Query().Get("segment"))
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": data,
		"period": httpx.H{
			"id":                 f.Period.ID,
			"name":               f.Period.Name,
			"is_split":           f.Period.IsSplit,
			"segment":            segment,
			"end_date":           f.Period.EndDate,
			"tanggal_penggajian": f.Period.TanggalPenggajian,
		},
	})
}

func (h *handler) buildKirimAll(f *filters, segment string) ([]httpx.H, string) {
	if f.Period.IsSplit && segment == "" {
		segment = "A"
	}
	rows := h.loadPayrollRows(f, segment)
	emps := h.payrollEmployeeMap(f)
	included := h.payrollIncluded()

	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		emp := emps[row.EmployeeID]
		if emp == nil {
			continue
		}
		groups := groupCodesOf(emp)
		if !includesGroups(groups, included) {
			continue
		}
		data = append(data, httpx.H{
			"id":                  row.ID,
			"employee_id":         emp.ID,
			"employee_code":       firstNonEmpty(emp.EmployeeCode, emp.NIP, "-"),
			"name":                emp.Name,
			"bank_name":           firstNonEmpty(emp.BankName, "-"),
			"bank_account_number": firstNonEmpty(emp.BankAccount, "-"),
			"bank_account_name":   firstNonEmpty(emp.BankAccountName, "-"),
			"bank_cabang":         emp.BankCabang,
			"gaji_bersih":         row.GajiBersih,
			"notes":               row.Notes,
			"groups":              groups,
		})
	}
	return data, segment
}

func (h *handler) exportKirimAll(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	data, segment := h.buildKirimAll(f, r.URL.Query().Get("segment"))
	if len(data) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data Kirim ALL untuk diekspor pada periode & buku ini.")
		return
	}
	sections := h.payrollSections()
	// build sheet buckets without dropping groups
	byKey := map[string][]httpx.H{}
	order := []payrollSection{}
	for _, section := range sections {
		byKey[section.Key] = []httpx.H{}
		order = append(order, section)
	}
	for _, row := range data {
		groups, _ := row["groups"].([]string)
		match := sectionForGroups(groups, sections)
		if match == nil {
			continue
		}
		byKey[match.Key] = append(byKey[match.Key], row)
	}
	sheets := make([]payrollSection, 0, len(order))
	for _, s := range order {
		if len(byKey[s.Key]) > 0 {
			sheets = append(sheets, s)
		}
	}
	if len(sheets) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada grup yang ditempatkan di section payroll.")
		return
	}
	periodName := f.Period.Name
	if f.Period.IsSplit && segment != "" {
		periodName += " (Segmen " + segment + ")"
	}
	filename := "Kirim_ALL_" + safeFile(periodName) + ".xlsx"
	h.writeKirimAllWorkbook(w, sheets, byKey, filename, f.Period.TanggalPenggajian)
}
