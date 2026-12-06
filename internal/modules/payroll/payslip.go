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

	memberIDs := periodMemberIDs(h.deps.DB, p.ID, workBaseID)
	fixedWorkDay := FixedWorkingDay(h.deps.DB) // payroll_config, not SystemSetting::first()
	records := []payslipRecord{}
	if len(memberIDs) > 0 {
		q := h.deps.DB.Table("pay_records pr").
			Select(`pr.id, pr.employee_id, COALESCE(pr.segment,'') AS segment,
				pr.gaji_pokok, pr.premi, pr.tj_masa_kerja, pr.tunjangan, pr.hari_kerja,
				pr.deduct_day, pr.lm, pr.lm_count, pr.lembur_count, pr.gaji, pr.upah_lembur,
				pr.premi_hadir, pr.revisi, pr.gaji_kotor, pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen,
				pr.pph, pr.cashbon, pr.pot_kehadiran, pr.pblt, pr.gaji_bersih`).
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
					pr.gaji_pokok, pr.premi, pr.tj_masa_kerja, pr.tunjangan, pr.hari_kerja,
					pr.deduct_day, pr.lm, pr.lm_count, pr.lembur_count, pr.gaji, pr.upah_lembur,
					pr.premi_hadir, pr.revisi, pr.gaji_kotor, pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen,
					pr.pph, pr.cashbon, pr.pot_kehadiran, pr.pblt, pr.gaji_bersih`).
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
		item := map[string]any{
			"id":              rec.ID,
			"employee_id":     rec.EmployeeID,
			"employee_code":   employeeCodeOf(info),
			"employee_name":   strOrDash(infoName(info)),
			"group_codes":     groups,
			"department":      strOrDash(infoDepartment(info)),
			"position":        strOrDash(infoPosition(info)),
			"gender":          strOrDash(infoGender(info)),
			"join_year":       joinYear,
			"remaining_leave": leaveBalances[rec.EmployeeID],
			"segment":         nullIfEmpty(rec.Segment),
			"gaji_pokok":      rec.GajiPokok,
			"premi":           rec.Premi,
			"tj_masa_kerja":   rec.TJMasaKerja,
			"tunjangan":       rec.Tunjangan,
			"hk":              hk,
			"hari_kerja":      rec.HariKerja,
			"deduct_day":      rec.DeductDay,
			"rate_per_hari":   math.Round(ratePerHari),
			"lm":              rec.Lm,
			"lm_count":        rec.LmCount,
			"lembur_count":    rec.LemburCount,
			"gaji":            rec.Gaji,
			"upah_lembur":     rec.UpahLembur,
			"premi_hadir":     rec.PremiHadir,
			"revisi":          rec.Revisi,
			"gaji_kotor":      rec.GajiKotor,
			"bpjs_tk":         rec.BpjsTk,
			"bpjs_ks":         rec.BpjsKs,
			"bpjs_pen":        rec.BpjsPen,
			"pph":             rec.Pph,
			"cashbon":         rec.Cashbon,
			"pot_kehadiran":   potKehadiran,
			"pblt":            rec.Pblt,
			"gaji_bersih":     rec.GajiBersih,
		}
		if other := otherSegment[rec.EmployeeID]; other != nil {
			otherHk := other.HariKerja + int(math.Round(other.DeductDay))
			otherRate := 0.0
			if fixedWorkDay > 0 {
				otherRate = other.GajiPokok / float64(fixedWorkDay)
			}
			item["other_segment"] = map[string]any{
				"segment":       other.Segment,
				"gaji_pokok":    other.GajiPokok,
				"premi":         other.Premi,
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
				"pblt":          other.Pblt,
				"gaji_bersih":   other.GajiBersih,
			}
		}
		data = append(data, item)
		totalKotor += rec.GajiKotor
		totalPotongan += rec.BpjsTk + rec.BpjsKs + rec.BpjsPen + rec.Pph + rec.Cashbon + potKehadiran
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
	// Preserve the old slip semantics: the active leave period overlapping the
	// pay period first, then the latest active period. The ledger fallback is
	// now restricted to the CT decrement type through ReadService.
	var lpID int64
	if p.StartDate != "" && p.EndDate != "" {
		_ = h.deps.DB.Table("leave_periods").Select("id").
			Where("status = 'active' AND DATE(start_date) <= ? AND DATE(end_date) >= ?", p.EndDate, p.StartDate).
			Order("start_date DESC").Limit(1).Scan(&lpID).Error
	}
	if lpID == 0 {
		_ = h.deps.DB.Table("leave_periods").Select("id").
			Where("status = 'active'").Order("start_date DESC").Limit(1).Scan(&lpID).Error
	}
	if lpID == 0 {
		return out
	}
	var ctID int64
	_ = h.deps.DB.Table("leave_types").Select("id").Where("code = ?", "CT").Limit(1).Scan(&ctID).Error
	if ctID == 0 {
		return out
	}

	var latest []struct {
		EmployeeID int64           `gorm:"column:employee_id"`
		Sisa       sql.NullFloat64 `gorm:"column:sisa_cuti"`
	}
	h.deps.DB.Raw(`SELECT employee_id, sisa_cuti FROM leave_requests WHERE id IN (
			SELECT MAX(id) FROM leave_requests
			WHERE leave_period_id = ? AND leave_type_id = ? AND sisa_cuti IS NOT NULL
				AND deleted_at IS NULL AND employee_id IN ?
			GROUP BY employee_id)
		AND deleted_at IS NULL`, lpID, ctID, empIDs).Scan(&latest)
	for _, row := range latest {
		if row.Sisa.Valid {
			out[row.EmployeeID] = int(row.Sisa.Float64)
		}
	}

	missing := []int64{}
	for _, id := range empIDs {
		if _, ok := out[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return out
	}
	balances, err := leavemodule.NewReadService(h.deps.DB).BalancesForType(lpID, ctID, missing)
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

func nullableStr(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	return v.String
}
