package reports

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"hris/internal/httpx"
)

type payrollSection struct {
	Key   string
	Label string
	Codes []string
}

func (h *handler) payrollSections() []payrollSection {
	var cfg string
	h.d.DB.Raw(`SELECT COALESCE(config,'') FROM payroll_configs
		WHERE config_type = 'gaji_karyawan' ORDER BY id DESC LIMIT 1`).Scan(&cfg)
	if cfg == "" {
		return []payrollSection{
			{Key: "A", Label: "A. KARYAWAN ALL IN", Codes: []string{"ALL IN", "AUTO SPV"}},
			{Key: "B", Label: "B. KARYAWAN BULANAN PRINT", Codes: []string{"JAKARTA", "PRODUKSI", "SECURITY", "DRIVER"}},
		}
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(cfg), &parsed); err != nil {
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

	query := `SELECT pr.id, pr.employee_id, COALESCE(pr.segment,'') AS segment,
			pr.gaji_pokok, pr.premi, pr.tj_masa_kerja, pr.tunjangan, pr.hari_kerja,
			pr.lm, pr.lm_count, pr.lembur_count, pr.gaji, pr.upah_lembur, pr.revisi,
			pr.premi_hadir, pr.gaji_kotor, pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen,
			pr.pph, pr.cashbon, pr.pblt, pr.gaji_bersih, COALESCE(pr.notes,'') AS notes,
			e.no_urut, COALESCE(e.nip,'') AS nip, e.employee_code
		FROM pay_records pr
		JOIN employees e ON e.id = pr.employee_id
		WHERE pr.deleted_at IS NULL AND pr.pay_period_id = ? AND pr.employee_id IN ?`
	args := []any{f.PeriodID, employeeIDs}
	if f.Period.IsSplit {
		if segment == "" {
			segment = "A"
		}
		query += " AND pr.segment = ?"
		args = append(args, segment)
	}
	query += " ORDER BY (e.no_urut IS NULL) ASC, e.no_urut ASC, e.nip ASC, pr.id ASC"

	var rows []payRow
	h.d.DB.Raw(query, args...).Scan(&rows)
	return rows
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
		data = append(data, httpx.H{
			"id":                  row.ID,
			"employee_id":         emp.ID,
			"employee_code":       firstNonEmpty(emp.EmployeeCode, emp.NIP, "-"),
			"name":                emp.Name,
			"department":          firstNonEmpty(emp.Department, "-"),
			"position":            firstNonEmpty(emp.Position, "-"),
			"gender":              gender,
			"join_year":           formatJoinDate(joinDate),
			"groups":              groups,
			"bank_name":           firstNonEmpty(emp.BankName, "-"),
			"bank_account_number": firstNonEmpty(emp.BankAccount, "-"),
			"bank_account_name":   firstNonEmpty(emp.BankAccountName, "-"),
			"bank_cabang":         emp.BankCabang,
			"notes":               row.Notes,
			"gaji_pokok":          row.GajiPokok,
			"premi":               row.Premi,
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
			"gaji_bersih":         row.GajiBersih,
		})
	}
	_ = sections

	return httpx.H{
		"data": data,
		"period": h.payrollPeriodPayload(f.Period, segment),
	}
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
	section := r.URL.Query().Get("segment")
	filename := "Laporan_Gaji_Karyawan_" + safeFile(f.Period.Name) + ".xlsx"
	h.writePayrollDetailWorkbook(w, rows, f.Period.Name, section, filename)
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

func (h *handler) payrollResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, h.buildPayrollResume(f, r.URL.Query().Get("section"), r.URL.Query().Get("segment")))
}

func (h *handler) buildPayrollResume(f *filters, wantedSection, segment string) httpx.H {
	rows := h.loadPayrollRows(f, segment)
	emps := h.payrollEmployeeMap(f)
	sections := h.payrollSections()
	wantedSection = strings.ToUpper(strings.TrimSpace(wantedSection))

	type agg struct {
		Position  string
		L, P      int
		Gaji      float64
		Lembur    float64
		Revisi    float64
		TJMK      float64
		Tunjangan float64
		PremiHadir float64
		Pblt      float64
		Total     float64
		BpjsTk    float64
		BpjsKs    float64
		BpjsPen   float64
		Cashbon   float64
		Pph       float64
		Terima    float64
	}
	aggs := map[string]*agg{}
	for _, row := range rows {
		emp := emps[row.EmployeeID]
		if emp == nil {
			continue
		}
		groups := groupCodesOf(emp)
		match := sectionForGroups(groups, sections)
		if match == nil {
			continue // group not placed in any section => not payroll
		}
		reportSection := "B"
		if match.Key == "A" {
			reportSection = "A"
		}
		if wantedSection == "A" || wantedSection == "B" {
			if reportSection != wantedSection {
				continue
			}
		}
		position := emp.Position
		if position == "" {
			position = "TANPA BAGIAN"
		}
		a := aggs[position]
		if a == nil {
			a = &agg{Position: position}
			aggs[position] = a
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
		a.Total += row.GajiKotor
		a.BpjsTk += row.BpjsTk
		a.BpjsKs += row.BpjsKs
		a.BpjsPen += row.BpjsPen
		a.Cashbon += row.Cashbon
		a.Pph += row.Pph
		a.Terima += row.GajiBersih
	}

	data := make([]httpx.H, 0, len(aggs))
	for _, a := range aggs {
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

	periodName := f.Period.Name
	if f.Period.IsSplit && segment != "" {
		periodName += " (Segmen " + segment + ")"
	}
	var section any
	if wantedSection == "A" || wantedSection == "B" {
		section = wantedSection
	}
	return httpx.H{
		"data":        data,
		"period_name": periodName,
		"section":     section,
	}
}

func (h *handler) exportPayrollResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	segment := r.URL.Query().Get("segment")
	a := h.buildPayrollResume(f, "A", segment)
	b := h.buildPayrollResume(f, "B", segment)
	rowsA, _ := a["data"].([]httpx.H)
	rowsB, _ := b["data"].([]httpx.H)
	if len(rowsA) == 0 && len(rowsB) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data resume payroll untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Laporan_Resume_" + safeFile(f.Period.Name) + ".xlsx"
	h.writePayrollResumeWorkbook(w, rowsA, rowsB, f.Period.Name, filename)
}

// ───────────────────────── kirim audit ─────────────────────────

func (h *handler) kirimAudit(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	data, segment := h.buildKirimAudit(f, r.URL.Query().Get("segment"))
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": data,
		"period": httpx.H{
			"id":                 f.Period.ID,
			"name":               f.Period.Name,
			"is_split":           f.Period.IsSplit,
			"segment":            segment,
			"tanggal_penggajian": f.Period.TanggalPenggajian,
		},
	})
}

func (h *handler) buildKirimAudit(f *filters, segment string) ([]httpx.H, string) {
	if f.Period.IsSplit && segment == "" {
		segment = "A"
	}
	type row struct {
		ID                int64    `gorm:"column:id"`
		EmployeeID        int64    `gorm:"column:employee_id"`
		Segment           *string  `gorm:"column:segment"`
		Section           *string  `gorm:"column:section"`
		EmployeeCode      *string  `gorm:"column:employee_code"`
		EmployeeName      *string  `gorm:"column:employee_name"`
		Gender            *string  `gorm:"column:gender"`
		DepartmentName    *string  `gorm:"column:department_name"`
		PositionName      *string  `gorm:"column:position_name"`
		JoinDate          *string  `gorm:"column:join_date"`
		BankName          *string  `gorm:"column:bank_name"`
		BankAccountNumber *string  `gorm:"column:bank_account_number"`
		BankAccountName   *string  `gorm:"column:bank_account_name"`
		GajiPokok         float64  `gorm:"column:gaji_pokok"`
		Premi             float64  `gorm:"column:premi"`
		TJMK              float64  `gorm:"column:tj_masa_kerja"`
		Tunjangan         float64  `gorm:"column:tunjangan"`
		HariKerja         int      `gorm:"column:hari_kerja"`
		LM                float64  `gorm:"column:lm"`
		LMCount           float64  `gorm:"column:lm_count"`
		LemburCount       float64  `gorm:"column:lembur_count"`
		Gaji              float64  `gorm:"column:gaji"`
		UpahLembur        float64  `gorm:"column:upah_lembur"`
		Revisi            float64  `gorm:"column:revisi"`
		PremiHadir        float64  `gorm:"column:premi_hadir"`
		GajiKotor         float64  `gorm:"column:gaji_kotor"`
		BpjsTk            float64  `gorm:"column:bpjs_tk"`
		BpjsKs            float64  `gorm:"column:bpjs_ks"`
		BpjsPen           float64  `gorm:"column:bpjs_pen"`
		Cashbon           float64  `gorm:"column:cashbon"`
		Pph               float64  `gorm:"column:pph"`
		GajiBersih        float64  `gorm:"column:gaji_bersih"`
		GroupCodes        *string  `gorm:"column:group_codes"`
	}

	query := `SELECT sb.id, sb.employee_id, sb.segment, sb.section,
			sb.employee_code, sb.employee_name, sb.gender,
			sb.department_name, sb.position_name,
			DATE_FORMAT(sb.join_date,'%Y-%m-%d') AS join_date,
			sb.bank_name, sb.bank_account_number, sb.bank_account_name,
			sb.gaji_pokok, sb.premi, sb.tj_masa_kerja, sb.tunjangan, sb.hari_kerja,
			sb.lm, sb.lm_count, sb.lembur_count, sb.gaji, sb.upah_lembur, sb.revisi,
			sb.premi_hadir, sb.gaji_kotor, sb.bpjs_tk, sb.bpjs_ks, sb.bpjs_pen,
			sb.cashbon, sb.pph, sb.gaji_bersih, sb.group_codes
		FROM supervisor_breakdowns sb
		JOIN employees e ON e.id = sb.employee_id
		WHERE sb.pay_period_id = ?`
	args := []any{f.PeriodID}
	if f.Period.IsSplit {
		query += " AND sb.segment = ?"
		args = append(args, segment)
	}
	query += " ORDER BY (e.no_urut IS NULL) ASC, e.no_urut ASC, e.nip ASC"
	var rows []row
	h.d.DB.Raw(query, args...).Scan(&rows)

	// Uang makan/insentif per employee
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.EmployeeID)
	}
	overtime := h.loadOvertimeSums(f.PeriodID, ids)
	payRecords := h.svc.loadPayRecords(f.PeriodID, ids)

	data := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		gajiKus := 0.0
		if pr, ok := payRecords[r.EmployeeID]; ok {
			gajiKus = pr.GajiBersih
		}
		ov := overtime[r.EmployeeID]
		insentif := ov.Insentif
		uangMakan := 0.0
		section := deref(r.Section)
		groups := decodeGroupCodes(deref(r.GroupCodes))
		if section == "A" && !contains(groups, "GRP-SPR") {
			uangMakan = ov.Nominal
		}
		nominal := (gajiKus - r.GajiBersih) + uangMakan + insentif

		data = append(data, httpx.H{
			"id":                  r.ID,
			"employee_id":         r.EmployeeID,
			"employee_code":       firstNonEmpty(deref(r.EmployeeCode), "-"),
			"name":                firstNonEmpty(deref(r.EmployeeName), "-"),
			"department":          firstNonEmpty(deref(r.DepartmentName), "-"),
			"position":            firstNonEmpty(deref(r.PositionName), "-"),
			"gender":              firstNonEmpty(deref(r.Gender), "-"),
			"join_year":           formatJoinDate(deref(r.JoinDate)),
			"groups":              groups,
			"bank_name":           firstNonEmpty(deref(r.BankName), "-"),
			"bank_account_number": firstNonEmpty(deref(r.BankAccountNumber), "-"),
			"bank_account_name":   firstNonEmpty(deref(r.BankAccountName), "-"),
			"bank_cabang":         "-",
			"notes":               "",
			"section":             section,
			"gaji_pokok":          r.GajiPokok,
			"premi":               r.Premi,
			"tj_masa_kerja":       r.TJMK,
			"tunjangan":           r.Tunjangan,
			"hari_kerja":          r.HariKerja,
			"lm":                  round1(r.LM / 8),
			"lm_count":            r.LMCount,
			"lembur_count":        r.LemburCount,
			"gaji":                r.Gaji,
			"upah_lembur":         r.UpahLembur,
			"revisi":              r.Revisi,
			"premi_hadir":         r.PremiHadir,
			"pblt":                0.0,
			"total":               r.GajiKotor,
			"bpjs_tk":             r.BpjsTk,
			"bpjs_ks":             r.BpjsKs,
			"bpjs_pen":            r.BpjsPen,
			"cashbon":             r.Cashbon,
			"pph":                 r.Pph,
			"gaji_bersih":         round2(nominal),
		})
	}
	return data, segment
}

func decodeGroupCodes(raw string) []string {
	if raw == "" || raw == "null" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

func (h *handler) exportKirimAudit(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan payroll")
	if !ok {
		return
	}
	data, _ := h.buildKirimAudit(f, r.URL.Query().Get("segment"))
	if len(data) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data Kirim Audit untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Kirim_Bank_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeTransferWorkbook(w, data, filename, f.Period.TanggalPenggajian)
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
