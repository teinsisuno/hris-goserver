package payroll

import (
	"database/sql"
	"math"
	"net/http"
	"sort"
	"strings"

	"hris/internal/httpx"
	leavemodule "hris/internal/modules/leave"
)

type payslipRecord struct {
	ID           int64   `gorm:"column:id"`
	EmployeeID   int64   `gorm:"column:employee_id"`
	Segment      string  `gorm:"column:segment"`
	GajiPokok    float64 `gorm:"column:gaji_pokok"`
	Premi        float64 `gorm:"column:premi"`
	Insentif     float64 `gorm:"column:insentif"`
	TJMasaKerja  float64 `gorm:"column:tj_masa_kerja"`
	Tunjangan    float64 `gorm:"column:tunjangan"`
	HariKerja    int     `gorm:"column:hari_kerja"`
	DeductDay    float64 `gorm:"column:deduct_day"`
	Lm           int     `gorm:"column:lm"`
	LmCount      int     `gorm:"column:lm_count"`
	LemburCount  int     `gorm:"column:lembur_count"`
	Gaji         float64 `gorm:"column:gaji"`
	UpahLembur   float64 `gorm:"column:upah_lembur"`
	PremiHadir   float64 `gorm:"column:premi_hadir"`
	Revisi       float64 `gorm:"column:revisi"`
	GajiKotor    float64 `gorm:"column:gaji_kotor"`
	BpjsTk       float64 `gorm:"column:bpjs_tk"`
	BpjsKs       float64 `gorm:"column:bpjs_ks"`
	BpjsPen      float64 `gorm:"column:bpjs_pen"`
	Pph          float64 `gorm:"column:pph"`
	Cashbon      float64 `gorm:"column:cashbon"`
	PotKehadiran float64 `gorm:"column:pot_kehadiran"`
	PotonganLain float64 `gorm:"column:potongan_lain"`
	Pblt         float64 `gorm:"column:pblt"`
	GajiBersih   float64 `gorm:"column:gaji_bersih"`
}

func (h *handler) payslipIndex(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "period_id")
	workBaseID := queryInt64(r, "work_base_id")
	segment := strings.TrimSpace(r.URL.Query().Get("segment"))
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	errors := map[string][]string{}
	if periodID == 0 {
		errors["period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID == 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — slip selalu diambil per buku."}
	}
	if segment != "" && segment != "A" && segment != "B" {
		errors["segment"] = []string{"Segment hanya boleh A atau B."}
	}
	if len(search) > 100 {
		errors["search"] = []string{"Pencarian maksimal 100 karakter."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	p, ok := LoadPeriod(h.deps.DB, periodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	if !workBaseExists(h.deps.DB, workBaseID) {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}

	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)
	fixedWorkDay := FixedWorkingDay(h.deps.DB) // payroll_config, not SystemSetting::first()
	potPremiDays, err := h.attendancePotPremiDays(memberIDs, p.StartDate, p.EndDate)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data potongan premi: "+err.Error())
		return
	}
	var potPremiDaysA, potPremiDaysB map[int64]float64
	if p.IsSplit {
		potPremiDaysA, err = h.attendancePotPremiDays(memberIDs, p.StartDate, endOfMonth(p.StartDate))
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data potongan premi: "+err.Error())
			return
		}
		potPremiDaysB, err = h.attendancePotPremiDays(memberIDs, startOfMonth(p.EndDate), p.EndDate)
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data potongan premi: "+err.Error())
			return
		}
	}
	records := []payslipRecord{}
	if len(memberIDs) > 0 {
		q := h.deps.DB.Table("pay_records pr").
			Select(`pr.id, pr.employee_id, COALESCE(pr.segment,'') AS segment,
				pr.gaji_pokok, pr.premi, pr.insentif, pr.tj_masa_kerja, pr.tunjangan, pr.hari_kerja,
				pr.deduct_day, pr.lm, pr.lm_count, pr.lembur_count, pr.gaji, pr.upah_lembur,
				pr.premi_hadir, pr.revisi, pr.gaji_kotor, pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen,
				pr.pph, pr.cashbon, pr.pot_kehadiran, pr.potongan_lain, pr.pblt, pr.gaji_bersih`).
			Joins("JOIN employees e ON e.id = pr.employee_id").
			Where("pr.pay_period_id = ? AND pr.deleted_at IS NULL AND pr.employee_id IN ?", p.ID, memberIDs).
			Where("pr.status IN ?", []string{"generated", "locked"})
		if p.IsSplit {
			if segment == "" {
				segment = "A"
			}
			q = q.Where("pr.segment = ?", segment)
		}
		if search != "" {
			like := "%" + search + "%"
			q = q.Where("(e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ?)", like, like, like)
		}
		q.Order("pr.id").Scan(&records)
	}

	infos := loadEmployees(h.deps.DB, memberIDs)
	sort.SliceStable(records, func(i, j int) bool {
		ni, nj := "", ""
		if infos[records[i].EmployeeID] != nil {
			ni = infos[records[i].EmployeeID].Name
		}
		if infos[records[j].EmployeeID] != nil {
			nj = infos[records[j].EmployeeID].Name
		}
		return strings.ToLower(ni) < strings.ToLower(nj)
	})

	empIDs := []int64{}
	for _, rec := range records {
		empIDs = append(empIDs, rec.EmployeeID)
	}
	leaveBalances := h.leaveBalances(p, empIDs)

	otherSegment := map[int64]*payslipRecord{}
	if p.IsSplit {
		other := "B"
		if segment == "B" {
			other = "A"
		}
		others := []payslipRecord{}
		if len(memberIDs) > 0 {
			h.deps.DB.Table("pay_records pr").
				Select(`pr.id, pr.employee_id, COALESCE(pr.segment,'') AS segment,
					pr.gaji_pokok, pr.premi, pr.insentif, pr.tj_masa_kerja, pr.tunjangan, pr.hari_kerja,
					pr.deduct_day, pr.lm, pr.lm_count, pr.lembur_count, pr.gaji, pr.upah_lembur,
					pr.premi_hadir, pr.revisi, pr.gaji_kotor, pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen,
					pr.pph, pr.cashbon, pr.pot_kehadiran, pr.potongan_lain, pr.pblt, pr.gaji_bersih`).
				Where("pr.pay_period_id = ? AND pr.deleted_at IS NULL AND pr.employee_id IN ?", p.ID, memberIDs).
				Where("pr.status IN ?", []string{"generated", "locked"}).
				Where("pr.segment = ?", other).
				Order("pr.id").Scan(&others)
		}
		for i := range others {
			otherSegment[others[i].EmployeeID] = &others[i]
		}
	}

	data := make([]map[string]any, 0, len(records))
	totalKotor, totalPotongan, totalBersih := 0.0, 0.0, 0.0
	for _, rec := range records {
		info := infos[rec.EmployeeID]
		hk := fixedWorkDay
		if p.IsSplit && rec.Segment != "" {
			hk = rec.HariKerja + int(math.Round(rec.DeductDay))
		}
		ratePerHari := 0.0
		if hk > 0 {
			ratePerHari = rec.GajiPokok / float64(fixedWorkDay)
		}
		potKehadiran := math.Round(rec.DeductDay * ratePerHari)

		groups := []string{}
		if gc := h.employeeGroupCode(rec.EmployeeID); gc != "" {
			groups = append(groups, gc)
		}
		joinYear := "-"
		if info != nil && info.JoinDate != "" {
			if t, ok := parseDate(info.JoinDate); ok {
				joinYear = t.Format("2006")
			}
		}
		premiDays := potPremiDays
		if p.IsSplit {
			if rec.Segment == "B" {
				premiDays = potPremiDaysB
			} else {
				premiDays = potPremiDaysA
			}
		}
		potPremi := potPremiAmount(premiOnly(rec.Premi, rec.Insentif), fixedWorkDay, premiDays[rec.EmployeeID])

		item := map[string]any{
			"id":                  rec.ID,
			"employee_id":         rec.EmployeeID,
			"employee_code":       employeeCodeOf(info),
			"bank_account_number": strOrDash(infoBankAccountNo(info)),
			"employee_name":       strOrDash(infoName(info)),
			"group_codes":         groups,
			"department":          strOrDash(infoDepartment(info)),
			"position":            strOrDash(infoPosition(info)),
			"gender":              strOrDash(infoGender(info)),
			"join_year":           joinYear,
			"remaining_leave":     leaveBalances[rec.EmployeeID],
			"segment":             nullIfEmpty(rec.Segment),
			"gaji_pokok":          rec.GajiPokok,
			"premi":               rec.Premi,
			"insentif":            rec.Insentif,
			"tj_masa_kerja":       rec.TJMasaKerja,
			"tunjangan":           rec.Tunjangan,
			"hk":                  hk,
			"hari_kerja":          rec.HariKerja,
			"deduct_day":          rec.DeductDay,
			"rate_per_hari":       math.Round(ratePerHari),
			"lm":                  rec.Lm,
			"lm_count":            rec.LmCount,
			"lembur_count":        rec.LemburCount,
			"gaji":                rec.Gaji,
			"upah_lembur":         rec.UpahLembur,
			"premi_hadir":         rec.PremiHadir,
			"revisi":              rec.Revisi,
			"gaji_kotor":          rec.GajiKotor,
			"bpjs_tk":             rec.BpjsTk,
			"bpjs_ks":             rec.BpjsKs,
			"bpjs_pen":            rec.BpjsPen,
			"pph":                 rec.Pph,
			"cashbon":             rec.Cashbon,
			"pot_kehadiran":       potKehadiran,
			"potongan_lain":       rec.PotonganLain,
			"pot_bank":            rec.PotonganLain,
			"pot_premi":           potPremi,
			"pblt":                rec.Pblt,
			"gaji_bersih":         rec.GajiBersih,
		}
		if other := otherSegment[rec.EmployeeID]; other != nil {
			otherHk := other.HariKerja + int(math.Round(other.DeductDay))
			otherRate := 0.0
			if fixedWorkDay > 0 {
				otherRate = other.GajiPokok / float64(fixedWorkDay)
			}
			otherPremiDays := potPremiDaysA
			if other.Segment == "B" {
				otherPremiDays = potPremiDaysB
			}
			otherPotPremi := potPremiAmount(premiOnly(other.Premi, other.Insentif), fixedWorkDay, otherPremiDays[other.EmployeeID])
			item["other_segment"] = map[string]any{
				"segment":       other.Segment,
				"gaji_pokok":    other.GajiPokok,
				"premi":         other.Premi,
				"insentif":      other.Insentif,
				"tj_masa_kerja": other.TJMasaKerja,
				"tunjangan":     other.Tunjangan,
				"hk":            otherHk,
				"hari_kerja":    other.HariKerja,
				"deduct_day":    other.DeductDay,
				"rate_per_hari": math.Round(otherRate),
				"lm":            other.Lm,
				"lm_count":      other.LmCount,
				"lembur_count":  other.LemburCount,
				"gaji":          other.Gaji,
				"upah_lembur":   other.UpahLembur,
				"premi_hadir":   other.PremiHadir,
				"revisi":        other.Revisi,
				"gaji_kotor":    other.GajiKotor,
				"bpjs_tk":       other.BpjsTk,
				"bpjs_ks":       other.BpjsKs,
				"bpjs_pen":      other.BpjsPen,
				"pph":           other.Pph,
				"cashbon":       other.Cashbon,
				"pot_kehadiran": math.Round(other.DeductDay * otherRate),
				"potongan_lain": other.PotonganLain,
				"pot_bank":      other.PotonganLain,
				"pot_premi":     otherPotPremi,
				"pblt":          other.Pblt,
				"gaji_bersih":   other.GajiBersih,
			}
		}
		data = append(data, item)
		totalKotor += rec.GajiKotor
		totalPotongan += rec.BpjsTk + rec.BpjsKs + rec.BpjsPen + rec.Pph + rec.Cashbon + rec.PotonganLain
		totalBersih += rec.GajiBersih
	}

	company, branch := h.documentProfile()
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": data,
		"stats": httpx.H{
			"total_karyawan":   len(data),
			"total_gaji_kotor": round2(totalKotor),
			"total_potongan":   round2(totalPotongan),
			"total_bersih":     round2(totalBersih),
		},
		"period": httpx.H{
			"id":         p.ID,
			"name":       p.Name,
			"is_split":   p.IsSplit,
			"segment":    nullIfEmpty(segment),
			"start_date": nullIfEmpty(p.StartDate),
			"end_date":   nullIfEmpty(p.EndDate),
		},
		"fixed_work_day": fixedWorkDay,
		"company":        company,
		"branch":         branch,
	})
}

func infoBankAccountNo(i *EmployeeInfo) string {
	if i == nil {
		return "-"
	}
	return i.BankAccountNo
}
func infoName(i *EmployeeInfo) string {
	if i == nil {
		return "-"
	}
	return i.Name
}
func infoDepartment(i *EmployeeInfo) string {
	if i == nil {
		return "-"
	}
	return i.Department
}
func infoPosition(i *EmployeeInfo) string {
	if i == nil {
		return "-"
	}
	return i.Position
}
func infoGender(i *EmployeeInfo) string {
	if i == nil {
		return "-"
	}
	return i.Gender
}

func (h *handler) leaveBalances(p *PeriodData, empIDs []int64) map[int64]int {
	out := map[int64]int{}
	if len(empIDs) == 0 {
		return out
	}
	svc := leavemodule.NewReadService(h.deps.DB)
	lp, err := svc.PeriodForRange(p.StartDate, p.EndDate)
	if err != nil || lp == nil {
		lp, err = svc.ActivePeriod()
	}
	if err != nil || lp == nil {
		return out
	}
	ct, err := svc.TypeByCode("CT")
	if err != nil || ct == nil {
		return out
	}
	balances, err := svc.BalancesForType(lp.ID, ct.ID, empIDs)
	if err != nil {
		return out
	}
	for id, value := range balances {
		out[id] = int(value)
	}
	return out
}

func (h *handler) documentProfile() (any, any) {
	var company struct {
		ID      int64          `gorm:"column:id"`
		Name    string         `gorm:"column:name"`
		Address sql.NullString `gorm:"column:address"`
		Phone   sql.NullString `gorm:"column:phone"`
		Logo    sql.NullString `gorm:"column:logo_path"`
	}
	var companyPayload any
	var branchPayload any
	if err := h.deps.DB.Table("companies").
		Select("id, name, address, phone, logo_path").
		Where("deleted_at IS NULL").Order("id").Limit(1).Take(&company).Error; err == nil {
		var logoURL any
		if company.Logo.Valid && company.Logo.String != "" {
			logoURL = "/storage/" + strings.TrimLeft(company.Logo.String, "/")
		}
		companyPayload = map[string]any{
			"name":     company.Name,
			"address":  nullableStr(company.Address),
			"phone":    nullableStr(company.Phone),
			"logo_url": logoURL,
		}
		var branch struct {
			Name    string         `gorm:"column:name"`
			Address sql.NullString `gorm:"column:address"`
			Phone   sql.NullString `gorm:"column:phone"`
			HRName  sql.NullString `gorm:"column:hr_name"`
		}
		if err := h.deps.DB.Table("branches").
			Select("name, address, phone, hr_name").
			Where("company_id = ? AND deleted_at IS NULL", company.ID).
			Order("id").Limit(1).Take(&branch).Error; err == nil {
			branchPayload = map[string]any{
				"name":    branch.Name,
				"address": nullableStr(branch.Address),
				"phone":   nullableStr(branch.Phone),
				"hr_name": nullableStr(branch.HRName),
			}
		}
	}
	if branchPayload == nil {
		var branch struct {
			Name    string         `gorm:"column:name"`
			Address sql.NullString `gorm:"column:address"`
			Phone   sql.NullString `gorm:"column:phone"`
			HRName  sql.NullString `gorm:"column:hr_name"`
		}
		if err := h.deps.DB.Table("branches").
			Select("name, address, phone, hr_name").
			Where("deleted_at IS NULL").Order("id").Limit(1).Take(&branch).Error; err == nil {
			branchPayload = map[string]any{
				"name":    branch.Name,
				"address": nullableStr(branch.Address),
				"phone":   nullableStr(branch.Phone),
				"hr_name": nullableStr(branch.HRName),
			}
		}
	}
	return companyPayload, branchPayload
}

// premiOnly removes the insentif portion from pay_records.premi, which
// stores PREMI + INSENTIF combined.
func premiOnly(premi, insentif float64) float64 {
	out := premi - insentif
	if out < 0 {
		return 0
	}
	return out
}

// potPremiAmount returns the premi deduction for the attendance anomalies in
// one period/segment: half days count 0.5 and day rows with hari_kerja -1
// count 1 full day. The rate is based on premi only (excluding insentif).
func potPremiAmount(premiOnlyValue float64, fixedWorkDay int, deductionDays float64) float64 {
	if fixedWorkDay <= 0 || premiOnlyValue <= 0 || deductionDays <= 0 {
		return 0
	}
	return round2(deductionDays * (premiOnlyValue / float64(fixedWorkDay)))
}

// attendancePotPremiDays sums attendance hari_kerja anomalies per employee:
// 0.5 for rows with hari_kerja 0.5 and 1 for rows with hari_kerja -1.
func (h *handler) attendancePotPremiDays(employeeIDs []int64, start, end string) (map[int64]float64, error) {
	out := map[int64]float64{}
	if len(employeeIDs) == 0 || start == "" || end == "" || end < start {
		return out, nil
	}
	var rows []struct {
		EmployeeID    int64   `gorm:"column:employee_id"`
		DeductionDays float64 `gorm:"column:deduction_days"`
	}
	err := h.deps.DB.Raw(`SELECT employee_id,
			COALESCE(SUM(CASE WHEN hari_kerja = 0.5 THEN 0.5 WHEN hari_kerja = -1 THEN 1 ELSE 0 END), 0) AS deduction_days
		FROM att_prepares
		WHERE employee_id IN ? AND deleted_at IS NULL AND date BETWEEN ? AND ?
		GROUP BY employee_id`, employeeIDs, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.EmployeeID] = row.DeductionDays
	}
	return out, nil
}

func nullableStr(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	return v.String
}
