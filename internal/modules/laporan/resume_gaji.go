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
	employeedata "hris/internal/modules/employeedata"
)

const resumeReportType = "laporan_resume_gaji"

// extraEmployeeResumeLabel is the default row label for extra employees in
// Resume Gaji (mirrors the legacy report; HR can override it in settings).
const extraEmployeeResumeLabel = "UMUM 2"

type resumePayRow struct {
	EmployeeID     int64
	Gaji           float64 // pay_records.gaji (gaji pokok prorata hari kerja)
	TMasaKerja     float64
	Revisi         float64
	Tunjangan      float64
	PremiHadir     float64
	ManualInsentif float64
	Pblt           float64
	Lembur         float64
	BpjsTk         float64
	BpjsKs         float64
	BpjsPen        float64
	PotBank        float64
	Cashbon        float64
	Pph            float64
	GajiBersih     float64
}

type resumeRow struct {
	Bagian      string  `json:"bagian"`
	L           int     `json:"jml_karyawan_l"`
	P           int     `json:"jml_karyawan_p"`
	GajiPokok   float64 `json:"gaji_pokok"`
	TJMK        float64 `json:"tj_masa_kerja"`
	Revisi      float64 `json:"revisi"`
	Tunjangan   float64 `json:"tunjangan"`
	PremiHadir  float64 `json:"premi_hadir"`
	Insentive   float64 `json:"insentive"`
	Pblt        float64 `json:"pblt"`
	Total       float64 `json:"total"`
	Lembur      float64 `json:"lembur"`
	TotalPlus   float64 `json:"total_plus_lembur"`
	BpjsTk      float64 `json:"bpjs_tk"`
	BpjsKs      float64 `json:"bpjs_ks"`
	BpjsPen     float64 `json:"bpjs_pen"`
	PotBank     float64 `json:"pot_bank"`
	Cashbon     float64 `json:"cashbon"`
	Pph         float64 `json:"pph"`
	TotalTerima float64 `json:"total_terima"`
}

type resumeSection struct {
	Key    string      `json:"key"`
	Label  string      `json:"label"`
	Rows   []resumeRow `json:"rows"`
	Totals resumeRow   `json:"totals"`
}

type umBlockRow struct {
	Bagian string  `json:"bagian"`
	L      int     `json:"jml_karyawan_l"`
	P      int     `json:"jml_karyawan_p"`
	Biasa  float64 `json:"uang_makan_biasa"`
	Sabtu  float64 `json:"uang_makan_sabtu"`
	Minggu float64 `json:"uang_makan_minggu"`
	Total  float64 `json:"total"`
}

type umBlock struct {
	Groups []string     `json:"groups"`
	Rows   []umBlockRow `json:"rows"`
	Totals umBlockRow   `json:"totals"`
}

type kompBlockRow struct {
	Bagian      string  `json:"bagian"`
	L           int     `json:"jml_karyawan_l"`
	P           int     `json:"jml_karyawan_p"`
	Kompensasi  float64 `json:"kompensasi"`
	Total       float64 `json:"total"`
	TotalTerima float64 `json:"total_terima"`
}

type kompBlock struct {
	Groups   []employeedata.CompensationReportGroup `json:"groups"`
	Selected []string                               `json:"selected"`
	Rows     []kompBlockRow                         `json:"rows"`
	Totals   kompBlockRow                           `json:"totals"`
}

type resumeResult struct {
	WorkBase   *workBase
	Period     *period
	Sections   []resumeSection
	UM         umBlock
	Komp       kompBlock
	GrandTotal float64
}

func roundResumeRow(r resumeRow) resumeRow {
	r.GajiPokok = round2(r.GajiPokok)
	r.TJMK = round2(r.TJMK)
	r.Revisi = round2(r.Revisi)
	r.Tunjangan = round2(r.Tunjangan)
	r.PremiHadir = round2(r.PremiHadir)
	r.Insentive = round2(r.Insentive)
	r.Pblt = round2(r.Pblt)
	r.Total = round2(r.Total)
	r.Lembur = round2(r.Lembur)
	r.TotalPlus = round2(r.TotalPlus)
	r.BpjsTk = round2(r.BpjsTk)
	r.BpjsKs = round2(r.BpjsKs)
	r.BpjsPen = round2(r.BpjsPen)
	r.PotBank = round2(r.PotBank)
	r.Cashbon = round2(r.Cashbon)
	r.Pph = round2(r.Pph)
	r.TotalTerima = round2(r.TotalTerima)
	return r
}

func sumResumeRows(rows []resumeRow) resumeRow {
	var t resumeRow
	for _, r := range rows {
		t.L += r.L
		t.P += r.P
		t.GajiPokok += r.GajiPokok
		t.TJMK += r.TJMK
		t.Revisi += r.Revisi
		t.Tunjangan += r.Tunjangan
		t.PremiHadir += r.PremiHadir
		t.Insentive += r.Insentive
		t.Pblt += r.Pblt
		t.Total += r.Total
		t.Lembur += r.Lembur
		t.TotalPlus += r.TotalPlus
		t.BpjsTk += r.BpjsTk
		t.BpjsKs += r.BpjsKs
		t.BpjsPen += r.BpjsPen
		t.PotBank += r.PotBank
		t.Cashbon += r.Cashbon
		t.Pph += r.Pph
		t.TotalTerima += r.TotalTerima
	}
	return roundResumeRow(t)
}

func roundUMRow(r umBlockRow) umBlockRow {
	r.Biasa = round2(r.Biasa)
	r.Sabtu = round2(r.Sabtu)
	r.Minggu = round2(r.Minggu)
	r.Total = round2(r.Total)
	return r
}

func (h *handler) loadResumePayRows(f *filters, segment string) map[int64]resumePayRow {
	out := map[int64]resumePayRow{}
	if f.Period.IsSplit && segment == "" {
		segment = "A"
	}
	seg := ""
	if f.Period.IsSplit {
		seg = segment
	}
	var rows []struct {
		EmployeeID     int64   `gorm:"column:employee_id"`
		Gaji           float64 `gorm:"column:gaji"`
		TMasaKerja     float64 `gorm:"column:tj_masa_kerja"`
		Revisi         float64 `gorm:"column:revisi"`
		Tunjangan      float64 `gorm:"column:tunjangan"`
		PremiHadir     float64 `gorm:"column:premi_hadir"`
		ManualInsentif float64 `gorm:"column:manual_insentif"`
		Pblt           float64 `gorm:"column:pblt"`
		Lembur         float64 `gorm:"column:upah_lembur"`
		BpjsTk         float64 `gorm:"column:bpjs_tk"`
		BpjsKs         float64 `gorm:"column:bpjs_ks"`
		BpjsPen        float64 `gorm:"column:bpjs_pen"`
		PotBank        float64 `gorm:"column:potongan_lain"`
		Cashbon        float64 `gorm:"column:cashbon"`
		Pph            float64 `gorm:"column:pph"`
		GajiBersih     float64 `gorm:"column:gaji_bersih"`
	}
	q := `SELECT pr.employee_id, pr.gaji, pr.tj_masa_kerja, pr.revisi, pr.tunjangan,
			pr.premi_hadir, pr.pblt, pr.upah_lembur, pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen,
			pr.potongan_lain, pr.cashbon, pr.pph, pr.gaji_bersih,
			COALESCE(pr.insentif, 0) AS manual_insentif
		FROM pay_records pr
		WHERE pr.deleted_at IS NULL AND pr.pay_period_id = ?`
	args := []any{f.PeriodID}
	if seg != "" {
		q += " AND pr.segment = ?"
		args = append(args, seg)
	}
	if err := h.d.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.EmployeeID] = resumePayRow{
			EmployeeID: r.EmployeeID, Gaji: r.Gaji, TMasaKerja: r.TMasaKerja,
			Revisi: r.Revisi, Tunjangan: r.Tunjangan, PremiHadir: r.PremiHadir,
			ManualInsentif: r.ManualInsentif, Pblt: r.Pblt, Lembur: r.Lembur,
			BpjsTk: r.BpjsTk, BpjsKs: r.BpjsKs, BpjsPen: r.BpjsPen, PotBank: r.PotBank,
			Cashbon: r.Cashbon, Pph: r.Pph, GajiBersih: r.GajiBersih,
		}
	}
	return out
}

func compGroupsFromQuery(r *http.Request) []string {
	q := r.URL.Query()
	raw := append([]string{}, q["comp_groups[]"]...)
	for _, part := range q["comp_groups"] {
		raw = append(raw, strings.Split(part, ",")...)
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// allInSectionKey returns the section holding the ALL IN group: either the
// literal legacy code "ALL IN" or a group master whose code/name denotes ALL IN
// (e.g. M_ALL_IN / "GROUP ALL IN").
func (h *handler) allInSectionKey(sections []section) string {
	masters := h.groupMasters()
	isAllIn := func(code string) bool {
		norm := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(code)), "_", "")
		if strings.Contains(norm, "ALLIN") {
			return true
		}
		if m, ok := masters[code]; ok {
			return strings.Contains(strings.ToUpper(m.Name), "ALL IN")
		}
		return false
	}
	for _, sec := range sections {
		for _, code := range sec.Groups {
			if isAllIn(code) {
				return sec.Key
			}
		}
	}
	return ""
}

// resumeExtraSectionKey returns the section where extra employees are merged
// on Resume Gaji: the configured extra section, otherwise the section holding
// ALL IN; primary work base only, and on split periods only the segment
// matching that section.
func (h *handler) resumeExtraSectionKey(f *filters, segment string, sections []section, stored savedConfig) (string, bool) {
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

func (h *handler) buildResumeGaji(f *filters, segment string, compGroupSelection []string) resumeResult {
	employees := h.loadEmployees(f.Period, f.WorkBaseID)
	empByID := make(map[int64]*employeeInfo, len(employees))
	for i := range employees {
		empByID[employees[i].ID] = &employees[i]
	}

	sections, stored := h.effectiveSections("resume-gaji", resumeReportType)
	payRows := h.loadResumePayRows(f, segment)

	type bucket struct{ row resumeRow }
	bySection := map[string]map[string]*bucket{}
	for _, sec := range sections {
		bySection[sec.Key] = map[string]*bucket{}
	}
	for id, pay := range payRows {
		emp := empByID[id]
		if emp == nil {
			continue
		}
		match := sectionForGroups(groupCodesOf(emp), sections)
		if match == nil {
			continue
		}
		position := strings.TrimSpace(emp.Position)
		if position == "" {
			position = "-"
		}
		secBucket := bySection[match.Key]
		b := secBucket[position]
		if b == nil {
			b = &bucket{row: resumeRow{Bagian: position}}
			secBucket[position] = b
		}
		if emp.Gender == "L" {
			b.row.L++
		} else if emp.Gender == "P" {
			b.row.P++
		}
		b.row.GajiPokok += pay.Gaji
		b.row.TJMK += pay.TMasaKerja
		b.row.Revisi += pay.Revisi
		b.row.Tunjangan += pay.Tunjangan
		b.row.PremiHadir += pay.PremiHadir
		b.row.Insentive += pay.ManualInsentif
		b.row.Pblt += pay.Pblt
		base := pay.Gaji + pay.TMasaKerja + pay.Revisi + pay.Tunjangan + pay.PremiHadir + pay.ManualInsentif
		b.row.Total += base
		b.row.Lembur += pay.Lembur
		b.row.TotalPlus += base + pay.Lembur
		b.row.BpjsTk += pay.BpjsTk
		b.row.BpjsKs += pay.BpjsKs
		b.row.BpjsPen += pay.BpjsPen
		b.row.PotBank += pay.PotBank
		b.row.Cashbon += pay.Cashbon
		b.row.Pph += pay.Pph
		b.row.TotalTerima += pay.GajiBersih
	}

	// Karyawan extra digabung ke kelompok posisi/pekerjaan yang dipilih HR.
	if extraKey, ok := h.resumeExtraSectionKey(f, segment, sections, stored); ok {
		if extras := h.loadExtraEmployees(f); len(extras) > 0 {
			label := effectiveExtraPosition(stored)
			secBucket := bySection[extraKey]
			if secBucket == nil {
				secBucket = map[string]*bucket{}
				bySection[extraKey] = secBucket
			}
			acc := secBucket[label]
			if acc == nil {
				acc = &bucket{row: resumeRow{Bagian: label}}
				secBucket[label] = acc
			}
			for _, extra := range extras {
				var g map[string]any
				_ = json.Unmarshal([]byte(extra.KomponenGaji), &g)
				if g == nil {
					g = map[string]any{}
				}
				gender := strings.ToLower(strings.TrimSpace(extra.Gender))
				if gender == "male" || gender == "l" || gender == "laki-laki" {
					acc.row.L++
				} else {
					acc.row.P++
				}
				acc.row.TJMK += num(g["tj_mk"])
				acc.row.Tunjangan += num(g["tunjangan"])
				acc.row.Total += num(g["total_gaji"])
				acc.row.TotalPlus += num(g["total_gaji"])
				acc.row.Cashbon += num(g["cashbon"])
				acc.row.Pph += num(g["ttl_pph"])
				acc.row.TotalTerima += num(g["total_terima"])
			}
		}
	}

	outSections := make([]resumeSection, 0, len(sections))
	for _, sec := range sections {
		rows := make([]resumeRow, 0, len(bySection[sec.Key]))
		for _, b := range bySection[sec.Key] {
			rows = append(rows, roundResumeRow(b.row))
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Bagian < rows[j].Bagian })
		outSections = append(outSections, resumeSection{
			Key: sec.Key, Label: sec.Label, Rows: rows, Totals: sumResumeRows(rows),
		})
	}

	// D. UANG MAKAN — hardcoded, sumber employee_overtime, grup dipilih di pengaturan.
	umGroups := stored.UMGroups
	if umGroups == nil {
		umGroups = []string{}
	}
	umSet := map[string]bool{}
	for _, g := range umGroups {
		umSet[g] = true
	}
	umByPos := map[string]*umBlockRow{}
	var umEmpIDs []int64
	for i := range employees {
		emp := &employees[i]
		if !umSet[emp.GroupCode] {
			continue
		}
		position := strings.TrimSpace(emp.Position)
		if position == "" {
			position = "-"
		}
		row := umByPos[position]
		if row == nil {
			row = &umBlockRow{Bagian: position}
			umByPos[position] = row
		}
		if emp.Gender == "L" {
			row.L++
		} else if emp.Gender == "P" {
			row.P++
		}
		umEmpIDs = append(umEmpIDs, emp.ID)
	}
	overtimes := h.loadOvertimeRows(f.Period, umEmpIDs)
	for id, records := range overtimes {
		emp := empByID[id]
		if emp == nil {
			continue
		}
		position := strings.TrimSpace(emp.Position)
		if position == "" {
			position = "-"
		}
		row := umByPos[position]
		if row == nil {
			continue
		}
		for _, rec := range records {
			switch parseDate(rec.Date).Weekday() {
			case time.Sunday:
				row.Minggu += rec.Nominal
			case time.Saturday:
				row.Sabtu += rec.Nominal
			default:
				row.Biasa += rec.Nominal
			}
		}
	}
	umRows := make([]umBlockRow, 0, len(umByPos))
	for _, row := range umByPos {
		row.Total = row.Biasa + row.Sabtu + row.Minggu
		umRows = append(umRows, roundUMRow(*row))
	}
	sort.SliceStable(umRows, func(i, j int) bool { return umRows[i].Bagian < umRows[j].Bagian })
	var umTotals umBlockRow
	for _, row := range umRows {
		umTotals.L += row.L
		umTotals.P += row.P
		umTotals.Biasa += row.Biasa
		umTotals.Sabtu += row.Sabtu
		umTotals.Minggu += row.Minggu
		umTotals.Total += row.Total
	}
	umTotals = roundUMRow(umTotals)
	umData := umBlock{Groups: umGroups, Rows: umRows, Totals: umTotals}

	// F. KOMPENSASI PERKONTAK — hardcoded, sumber employee_compensations.
	compGroups, _ := employeedata.CompensationReportGroups(h.d, f.WorkBaseID, f.PeriodID)
	compRows, _ := employeedata.CompensationReportRows(h.d, f.WorkBaseID, f.PeriodID, compGroupSelection)
	kompByPos := map[string]*kompBlockRow{}
	for _, r := range compRows {
		position := strings.TrimSpace(r.Position)
		if position == "" {
			position = "-"
		}
		b := kompByPos[position]
		if b == nil {
			b = &kompBlockRow{Bagian: position}
			kompByPos[position] = b
		}
		if r.Gender == "L" {
			b.L++
		} else if r.Gender == "P" {
			b.P++
		}
		b.Kompensasi += r.Terima
		b.Total += r.Terima
		b.TotalTerima += r.Terima
	}
	kompRows := make([]kompBlockRow, 0, len(kompByPos))
	for _, b := range kompByPos {
		b.Kompensasi = round2(b.Kompensasi)
		b.Total = round2(b.Total)
		b.TotalTerima = round2(b.TotalTerima)
		kompRows = append(kompRows, *b)
	}
	sort.SliceStable(kompRows, func(i, j int) bool { return kompRows[i].Bagian < kompRows[j].Bagian })
	var kompTotals kompBlockRow
	for _, b := range kompRows {
		kompTotals.L += b.L
		kompTotals.P += b.P
		kompTotals.Kompensasi += b.Kompensasi
		kompTotals.Total += b.Total
		kompTotals.TotalTerima += b.TotalTerima
	}
	kompTotals.Kompensasi = round2(kompTotals.Kompensasi)
	kompTotals.Total = round2(kompTotals.Total)
	kompTotals.TotalTerima = round2(kompTotals.TotalTerima)
	kompData := kompBlock{Groups: compGroups, Selected: compGroupSelection, Rows: kompRows, Totals: kompTotals}

	grand := 0.0
	for _, sec := range outSections {
		grand += sec.Totals.TotalTerima
	}
	grand += umTotals.Total + kompTotals.TotalTerima

	return resumeResult{
		WorkBase: f.WorkBase, Period: f.Period, Sections: outSections,
		UM: umData, Komp: kompData, GrandTotal: round2(grand),
	}
}

func (h *handler) resumeGajiData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "resume gaji")
	if !ok {
		return
	}
	res := h.buildResumeGaji(f, r.URL.Query().Get("segment"), compGroupsFromQuery(r))
	httpx.JSON(w, http.StatusOK, httpx.H{
		"period":      h.payrollPeriodPayload(f.Period, r.URL.Query().Get("segment")),
		"work_base":   httpx.H{"id": f.WorkBase.ID, "code": f.WorkBase.Code, "name": f.WorkBase.Name},
		"sections":    res.Sections,
		"um":          res.UM,
		"kompensasi":  res.Komp,
		"grand_total": res.GrandTotal,
	})
}

func (h *handler) resumeGajiExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "resume gaji")
	if !ok {
		return
	}
	res := h.buildResumeGaji(f, r.URL.Query().Get("segment"), compGroupsFromQuery(r))
	filename := "Resume_Gaji_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeResumeGajiWorkbook(w, res, filename)
}

// ───────────────────────── export ─────────────────────────

func resumeMonthLabel(t time.Time) string {
	months := []string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}
	return fmt.Sprintf("%02d %s", t.Day(), months[int(t.Month())-1])
}

func (h *handler) writeResumeGajiWorkbook(w http.ResponseWriter, res resumeResult, filename string) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	h.buildResumeGajiSheet(f, "Sheet1", res)
	h.sendWorkbook(w, f, filename)
}

func (h *handler) buildResumeGajiSheet(f *excelize.File, sheet string, res resumeResult) {
	prepareSheetName(f, sheet)

	border := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 13},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	sectionStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 11},
	})
	headStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D9E2F3"}, Pattern: 1},
		Border:    border,
	})
	cellLeft, _ := f.NewStyle(&excelize.Style{Border: border, Alignment: &excelize.Alignment{Vertical: "center"}})
	cellCenter, _ := f.NewStyle(&excelize.Style{Border: border, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}})
	cellMoney, _ := f.NewStyle(&excelize.Style{Border: border, NumFmt: 4, Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"}})
	totalLeft, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Border: border, Fill: excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1}})
	totalCenter, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Border: border, Fill: excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}})
	totalMoney, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Border: border, NumFmt: 4, Fill: excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"}})

	row := 1
	// Judul
	company := ""
	var compRow struct{ Name string }
	if err := h.d.DB.Table("companies").Select("name").Order("id").Take(&compRow).Error; err == nil {
		company = compRow.Name
	}
	title := company
	if res.WorkBase != nil && res.WorkBase.Name != "" {
		title = strings.TrimSpace(title + " " + strings.ToUpper(res.WorkBase.Name))
	}
	_ = f.SetCellValue(sheet, "B1", title)
	_ = f.MergeCell(sheet, "B1", "V1")
	_ = f.SetCellStyle(sheet, "B1", "V1", titleStyle)
	row++
	periodLabel := strings.ToUpper(res.Period.Name)
	if t1, err := time.Parse("2006-01-02", res.Period.StartDate); err == nil {
		if t2, err := time.Parse("2006-01-02", res.Period.EndDate); err == nil {
			periodLabel = "RESUME GAJI BULAN " + resumeMonthLabel(t1) + " - " + resumeMonthLabel(t2) + fmt.Sprintf(" %d", t2.Year())
		}
	}
	_ = f.SetCellValue(sheet, "B2", periodLabel)
	_ = f.MergeCell(sheet, "B2", "V2")
	row = 4
	_ = f.SetCellValue(sheet, "A4", "I. KARYAWAN BULANAN")
	_ = f.SetCellStyle(sheet, "A4", "A4", sectionStyle)
	row = 5

	writePayrollHead := func(r int) {
		headers := map[string]string{
			"A": "No", "B": "BAGIAN", "C": "JML KARYAWAN", "E": "GAJI 26", "F": "TJ. MASA KERJA",
			"H": "REVISI", "I": "TUNJANGAN", "J": "PREMI HADIR", "K": "INSENTIVE", "L": "PBLT",
			"M": "TOTAL", "N": "LEMBUR'26", "O": "TOTAL", "P": "BPJS TENAGA KERJA",
			"Q": "BPJS KESEHATAN", "R": "BPJS PENSIUN", "S": "POT BANK", "T": "POT",
			"U": "PPH 21", "V": "TOTAL TERIMA",
		}
		for col, text := range headers {
			_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", col, r), text)
		}
		_ = f.MergeCell(sheet, fmt.Sprintf("C%d", r), fmt.Sprintf("D%d", r))
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("V%d", r+1), headStyle)
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", r+1), "L")
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", r+1), "P")
		_ = f.SetCellValue(sheet, fmt.Sprintf("O%d", r+1), "LEMBUR")
		_ = f.SetCellValue(sheet, fmt.Sprintf("T%d", r+1), "CASHBON")
	}
	writePayrollRow := func(r int, no int, v resumeRow, isTotal bool) {
		styleLeft, styleCenter, styleMoney := cellLeft, cellCenter, cellMoney
		if isTotal {
			styleLeft, styleCenter, styleMoney = totalLeft, totalCenter, totalMoney
		}
		values := map[string]any{
			"A": no, "B": v.Bagian, "C": v.L, "D": v.P,
			"E": v.GajiPokok, "F": v.TJMK, "H": v.Revisi, "I": v.Tunjangan,
			"J": v.PremiHadir, "K": v.Insentive, "L": v.Pblt, "M": v.Total,
			"N": v.Lembur, "O": v.TotalPlus, "P": v.BpjsTk, "Q": v.BpjsKs,
			"R": v.BpjsPen, "S": v.PotBank, "T": v.Cashbon, "U": v.Pph, "V": v.TotalTerima,
		}
		for col, val := range values {
			_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", col, r), val)
		}
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), styleCenter)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), styleLeft)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", r), fmt.Sprintf("D%d", r), styleCenter)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("E%d", r), fmt.Sprintf("E%d", r), styleMoney)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", r), fmt.Sprintf("G%d", r), styleMoney)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("H%d", r), fmt.Sprintf("H%d", r), styleMoney)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("I%d", r), fmt.Sprintf("V%d", r), styleMoney)
	}

	for idx, sec := range res.Sections {
		if idx > 0 {
			row++
		}
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), sec.Label)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), sectionStyle)
		row++
		writePayrollHead(row)
		row += 2
		for i, v := range sec.Rows {
			writePayrollRow(row, i+1, v, false)
			row++
		}
		tot := sec.Totals
		tot.Bagian = "TOTAL BULANAN"
		writePayrollRow(row, 0, tot, true)
		// hapus nomor pada baris total
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "")
		row++
	}

	// D. UANG MAKAN
	if len(res.UM.Rows) > 0 {
		row++
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "D. UANG MAKAN")
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), sectionStyle)
		row++
		headRow := row
		headers := map[string]string{
			"A": "No", "B": "BAGIAN", "C": "JML KARYAWAN", "E": "25 SEPT - 24 OKT 2026",
			"H": "REVISI", "I": "TUNJUNGAN JABATAN", "J": "PREMI HADIR", "K": "INSENTIVE",
			"L": "PBLT", "M": "TOTAL", "N": "LEMBUR'26", "O": "TOTAL", "P": "BPJS TENAGA KERJA",
			"Q": "BPJS KESEHATAN", "R": "BPJS PENSIUN", "S": "POT BANK", "T": "POT",
			"U": "PPH 21", "V": "TOTAL TERIMA",
		}
		for col, text := range headers {
			_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", col, headRow), text)
		}
		_ = f.MergeCell(sheet, fmt.Sprintf("C%d", headRow), fmt.Sprintf("D%d", headRow))
		_ = f.MergeCell(sheet, fmt.Sprintf("E%d", headRow), fmt.Sprintf("G%d", headRow))
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", headRow), fmt.Sprintf("V%d", headRow+1), headStyle)
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", headRow+1), "L")
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", headRow+1), "P")
		_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", headRow+1), "UANG MAKAN HARI BIASA")
		_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", headRow+1), "UANG MAKAN HARI SABTU")
		_ = f.SetCellValue(sheet, fmt.Sprintf("G%d", headRow+1), "UANG MAKAN MINGGU")
		_ = f.SetCellValue(sheet, fmt.Sprintf("O%d", headRow+1), "LEMBUR")
		_ = f.SetCellValue(sheet, fmt.Sprintf("T%d", headRow+1), "CASHBON")
		row = headRow + 2
		writeUMRow := func(r int, no any, v umBlockRow, total bool) {
			_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", r), no)
			_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", r), v.Bagian)
			_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", r), v.L)
			_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", r), v.P)
			_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", r), v.Biasa)
			_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", r), v.Sabtu)
			_ = f.SetCellValue(sheet, fmt.Sprintf("G%d", r), v.Minggu)
			_ = f.SetCellValue(sheet, fmt.Sprintf("M%d", r), v.Total)
			_ = f.SetCellValue(sheet, fmt.Sprintf("V%d", r), v.Total)
			styleLeft, styleCenter, styleMoney := cellLeft, cellCenter, cellMoney
			if total {
				styleLeft, styleCenter, styleMoney = totalLeft, totalCenter, totalMoney
			}
			_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), styleCenter)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), styleLeft)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", r), fmt.Sprintf("D%d", r), styleCenter)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("E%d", r), fmt.Sprintf("G%d", r), styleMoney)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("M%d", r), fmt.Sprintf("M%d", r), styleMoney)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("V%d", r), fmt.Sprintf("V%d", r), styleMoney)
		}
		for i, v := range res.UM.Rows {
			writeUMRow(row, i+1, v, false)
			row++
		}
		umTot := res.UM.Totals
		umTot.Bagian = "TOTAL BULANAN"
		writeUMRow(row, "", umTot, true)
		row++
	}

	// F. KOMPENSASI PERKONTAK
	if len(res.Komp.Rows) > 0 {
		row++
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "F. KOMPENSASI PERKONTAK")
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), sectionStyle)
		row++
		headRow := row
		headers := map[string]string{
			"A": "No", "B": "BAGIAN", "C": "JML KARYAWAN", "E": "GAJI 26",
			"H": "REVISI", "I": "TUNJUNGAN JABATAN", "J": "PREMI HADIR", "K": "KOMPENSASI",
			"L": "PBLT", "M": "TOTAL", "N": "LEMBUR", "O": "THR",
			"P": "BPJS TENAGA KERJA", "Q": "BPJS KESEHATAN", "R": "BPJS PENSIUN",
			"S": "POT BANK", "T": "REVISI", "U": "PPH 21", "V": "TOTAL TERIMA",
		}
		for col, text := range headers {
			_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", col, headRow), text)
		}
		_ = f.MergeCell(sheet, fmt.Sprintf("C%d", headRow), fmt.Sprintf("D%d", headRow))
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", headRow), fmt.Sprintf("V%d", headRow+1), headStyle)
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", headRow+1), "L")
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", headRow+1), "P")
		row = headRow + 2
		writeKompRow := func(r int, no any, v kompBlockRow, total bool) {
			_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", r), no)
			_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", r), v.Bagian)
			_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", r), v.L)
			_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", r), v.P)
			_ = f.SetCellValue(sheet, fmt.Sprintf("K%d", r), v.Kompensasi)
			_ = f.SetCellValue(sheet, fmt.Sprintf("M%d", r), v.Total)
			_ = f.SetCellValue(sheet, fmt.Sprintf("V%d", r), v.TotalTerima)
			styleLeft, styleCenter, styleMoney := cellLeft, cellCenter, cellMoney
			if total {
				styleLeft, styleCenter, styleMoney = totalLeft, totalCenter, totalMoney
			}
			_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), styleCenter)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), styleLeft)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", r), fmt.Sprintf("D%d", r), styleCenter)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("K%d", r), fmt.Sprintf("K%d", r), styleMoney)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("M%d", r), fmt.Sprintf("M%d", r), styleMoney)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("V%d", r), fmt.Sprintf("V%d", r), styleMoney)
		}
		for i, v := range res.Komp.Rows {
			writeKompRow(row, i+1, v, false)
			row++
		}
		kompTot := res.Komp.Totals
		kompTot.Bagian = "TOTAL BULANAN"
		writeKompRow(row, "", kompTot, true)
		row++
	}

	// Ringkasan total
	row += 2
	_ = f.SetCellValue(sheet, fmt.Sprintf("S%d", row), "GRAND TOTAL ALL")
	_ = f.SetCellValue(sheet, fmt.Sprintf("V%d", row), res.GrandTotal)
	row++
	_ = f.SetCellValue(sheet, fmt.Sprintf("M%d", row), "UM =")
	_ = f.SetCellValue(sheet, fmt.Sprintf("V%d", row), res.UM.Totals.Total)
	row++
	_ = f.SetCellValue(sheet, fmt.Sprintf("M%d", row), "KOMP")
	_ = f.SetCellValue(sheet, fmt.Sprintf("V%d", row), res.Komp.Totals.TotalTerima)

	widths := map[string]float64{
		"A": 4.7, "B": 39.8, "C": 11.4, "D": 11, "E": 13.6, "F": 13, "G": 14.7, "H": 12.4,
		"I": 14.6, "J": 18, "K": 19.3, "L": 11.1, "M": 16, "N": 15.1, "O": 16, "P": 13.9,
		"Q": 14.6, "R": 14.3, "S": 13.9, "T": 12.3, "U": 13, "V": 18.6,
	}
	for col, width := range widths {
		_ = f.SetColWidth(sheet, col, col, width)
	}
	_ = f.SetColVisible(sheet, "U", false)
}
