package laporan

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

const gajiReportType = "laporan_gaji"

func (h *handler) gajiConfig() ([]section, savedConfig) {
	return h.effectiveSections("gaji", gajiReportType)
}

func (h *handler) gajiSections() []section {
	sections, _ := h.gajiConfig()
	return sections
}

func (h *handler) includedGroups(sections []section) map[string]bool {
	out := map[string]bool{}
	for _, s := range sections {
		for _, group := range s.Groups {
			out[group] = true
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

func sectionForGroups(groups []string, sections []section) *section {
	for i := range sections {
		for _, g := range groups {
			if containsString(sections[i].Groups, g) {
				return &sections[i]
			}
		}
	}
	return nil
}

func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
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
	employeeIDs := employeeIDsOf(h.loadEmployees(f.Period, f.WorkBaseID))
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

func employeeIDsOf(employees []employeeInfo) []int64 {
	out := make([]int64, 0, len(employees))
	for _, emp := range employees {
		out = append(out, emp.ID)
	}
	return out
}

func (h *handler) payrollEmployeeMap(f *filters) map[int64]*employeeInfo {
	employees := h.loadEmployees(f.Period, f.WorkBaseID)
	out := make(map[int64]*employeeInfo, len(employees))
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

// ───────────────────────── gaji report builder ─────────────────────────

func (h *handler) buildGajiReport(f *filters, segment string) httpx.H {
	rows := h.loadPayrollRows(f, segment)
	emps := h.payrollEmployeeMap(f)
	sections, stored := h.gajiConfig()
	included := h.includedGroups(sections)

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
		data = h.appendGajiExtras(data, f, segment, sections, stored)
	}

	return httpx.H{
		"data":   data,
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

// ───────────────────────── extra employees ─────────────────────────

type extraEmployee struct {
	ID           int64  `gorm:"column:id"`
	Nama         string `gorm:"column:nama"`
	Kode         string `gorm:"column:kode"`
	Nik          string `gorm:"column:nik"`
	NikTku       string `gorm:"column:nik_tku"`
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

// extraSectionKey returns the section that holds extra employees: the
// HR-configured section when set, otherwise the section holding ALL IN.
func (h *handler) extraSectionKey(f *filters, segment string, sections []section, stored savedConfig) (string, bool) {
	if primary := h.primaryWorkBaseID(); primary > 0 && f.WorkBaseID != primary {
		return "", false
	}
	key := effectiveExtraSection(sections, stored)
	if key == "" {
		key = h.allInSectionKey(sections)
	}
	if key == "" {
		return "", false
	}
	if f.Period.IsSplit {
		seg := segment
		if seg == "" {
			seg = "A"
		}
		if key != seg {
			return "", false
		}
	}
	return key, true
}

func (h *handler) loadExtraEmployees(f *filters) []extraEmployee {
	var rows []extraEmployee
	if err := h.d.DB.Table("extra_employees").
		Select(`id, nama, COALESCE(kode,'') AS kode, COALESCE(nik,'') AS nik,
			COALESCE(nik_tku,'') AS nik_tku, COALESCE(gender,'') AS gender,
			COALESCE(status_ptkp,'') AS status_ptkp, COALESCE(komponen_gaji,'{}') AS komponen_gaji,
			COALESCE(DATE_FORMAT(created_at,'%Y-%m-%d'),'') AS created_date`).
		Order("id").Scan(&rows).Error; err != nil {
		return nil
	}
	out := make([]extraEmployee, 0, len(rows))
	for _, row := range rows {
		if f.Period.EndDate != "" && row.CreatedDate != "" && row.CreatedDate > f.Period.EndDate {
			continue
		}
		out = append(out, row)
	}
	return out
}

func (h *handler) appendGajiExtras(data []httpx.H, f *filters, segment string, sections []section, stored savedConfig) []httpx.H {
	sectionKey, ok := h.extraSectionKey(f, segment, sections, stored)
	if !ok {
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
			"section_key":         strings.TrimSpace(sectionKey),
			"is_extra":            true,
			"bank_name":           "-",
			"bank_account_number": "-",
			"bank_account_name":   row.Nama,
			"bank_cabang":         "",
			"notes":               "",
			"gaji_pokok":          num(g["gaji_pokok"]),
			"premi":               num(g["premi"]),
			"insentif":            0,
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

// ───────────────────────── endpoints ─────────────────────────

func (h *handler) gajiData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan gaji")
	if !ok {
		return
	}
	out := h.buildGajiReport(f, r.URL.Query().Get("segment"))
	out["sections"] = h.gajiSections()
	httpx.JSON(w, http.StatusOK, out)
}

func (h *handler) gajiExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan gaji")
	if !ok {
		return
	}
	out := h.buildGajiReport(f, r.URL.Query().Get("segment"))
	rows, _ := out["data"].([]httpx.H)
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data payroll untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Laporan_Gaji_Karyawan_" + safeFile(f.Period.Name) + ".xlsx"
	h.writePayrollDetailWorkbook(w, rows, h.gajiSections(), filename)
}
