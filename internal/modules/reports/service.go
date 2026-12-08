package reports

import (
	"sort"
	"strconv"
	"strings"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

const workDays = 25

type service struct {
	h *handler
}

// ───────────────────────── source rows ─────────────────────────

type overtimeRecord struct {
	EmployeeID int64
	Date       string
	Lembur     float64
	UMCode     string
	Nominal    float64
	Insentif   float64
	Status     string
}

type payRecord struct {
	GajiPokok  float64
	TJMK       float64
	Tunjangan  float64
	PremiHadir float64
	GajiKotor  float64
	UpahLembur float64
	GajiBersih float64
}

type salaryFallback struct {
	GajiPokok float64
	TJMK      float64
	Tunjangan float64
}

type reportRows struct {
	Dates        []string
	ByGroup      map[string][]httpx.H
	Catalog      []groupBucket
	Summary      httpx.H
	TotalRecords int
}

type groupBucket struct {
	Code  string
	Name  string
	Label string
	Count int
	Order int64
}

func (s *service) loadOvertime(periodID int64, employeeIDs []int64, start, end string) map[int64][]overtimeRecord {
	out := map[int64][]overtimeRecord{}
	if len(employeeIDs) == 0 {
		return out
	}
	type row struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Date       string  `gorm:"column:date"`
		Lembur     float64 `gorm:"column:lembur"`
		UMCode     *string `gorm:"column:um_code"`
		Nominal    float64 `gorm:"column:nominal"`
		Insentif   float64 `gorm:"column:insentif"`
		Status     *string `gorm:"column:status"`
	}
	var rows []row
	s.h.d.DB.Raw(`SELECT employee_id,
			DATE_FORMAT(date,'%Y-%m-%d') AS date,
			lembur, um_code, nominal, insentif,
			JSON_UNQUOTE(JSON_EXTRACT(komponen, '$.status')) AS status
		FROM employee_overtime
		WHERE deleted_at IS NULL AND pay_periode_id = ? AND employee_id IN ?
		  AND date >= ? AND date <= ?
		ORDER BY date ASC, id ASC`, periodID, employeeIDs, start, end).Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = append(out[r.EmployeeID], overtimeRecord{
			EmployeeID: r.EmployeeID,
			Date:       r.Date,
			Lembur:     r.Lembur,
			UMCode:     deref(r.UMCode),
			Nominal:    r.Nominal,
			Insentif:   r.Insentif,
			Status:     deref(r.Status),
		})
	}
	return out
}

func (s *service) loadPayRecords(periodID int64, employeeIDs []int64) map[int64]payRecord {
	out := map[int64]payRecord{}
	if len(employeeIDs) == 0 {
		return out
	}
	rows, err := payrollread.NewReadService(s.h.d.DB).Records(periodID, 0, employeeIDs)
	if err != nil {
		return out
	}
	for id, r := range rows {
		out[id] = payRecord{
			GajiPokok: r.GajiPokok, TJMK: r.TJMasaKerja,
			Tunjangan: r.Tunjangan, PremiHadir: r.PremiHadir,
			GajiKotor: r.GajiKotor, UpahLembur: r.UpahLembur,
			GajiBersih: r.GajiBersih,
		}
	}
	return out
}

func (s *service) loadSalaryFallback(employeeIDs []int64, monthEnd string) map[int64]salaryFallback {
	out := map[int64]salaryFallback{}
	if len(employeeIDs) == 0 {
		return out
	}
	type row struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		GajiPokok  float64 `gorm:"column:gaji_pokok"`
		TJMK       float64 `gorm:"column:tunjangan_masa_kerja"`
		Tunjangan  float64 `gorm:"column:tunjangan"`
	}
	var rows []row
	s.h.d.DB.Raw(`SELECT s.employee_id, s.gaji_pokok, s.tunjangan_masa_kerja, s.tunjangan
		FROM employee_salaries s
		WHERE s.deleted_at IS NULL AND s.employee_id IN ?
		  AND s.effective_date = (
			SELECT MAX(s2.effective_date) FROM employee_salaries s2
			WHERE s2.employee_id = s.employee_id AND s2.deleted_at IS NULL
			  AND s2.effective_date <= ?)`, employeeIDs, monthEnd).Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = salaryFallback{GajiPokok: r.GajiPokok, TJMK: r.TJMK, Tunjangan: r.Tunjangan}
	}
	return out
}

// paidLeaveMap reports whether an approved leave day is paid.
func (s *service) paidLeaveMap(p *period) map[int64]map[string]bool {
	type row struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		StartDate  string `gorm:"column:start_date"`
		EndDate    string `gorm:"column:end_date"`
		IsPaid     bool   `gorm:"column:is_paid"`
	}
	var rows []row
	s.h.d.DB.Raw(`SELECT lr.employee_id,
			DATE_FORMAT(lr.start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(lr.end_date,'%Y-%m-%d') AS end_date,
			COALESCE(lt.is_paid,0) AS is_paid
		FROM leave_requests lr
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.deleted_at IS NULL AND lr.leave_period_id = ? AND lr.status = 'approved'`,
		p.ID).Scan(&rows)

	out := map[int64]map[string]bool{}
	for _, r := range rows {
		start, end := parseDate(r.StartDate), parseDate(r.EndDate)
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			if out[r.EmployeeID] == nil {
				out[r.EmployeeID] = map[string]bool{}
			}
			out[r.EmployeeID][d.Format("2006-01-02")] = r.IsPaid
		}
	}
	return out
}

// ───────────────────────── rows builder ─────────────────────────

func (s *service) rows(p *period, workBaseID int64, selectedCodes []string, onlyWithData bool) reportRows {
	dates := s.h.dateRange(p)
	employees := s.h.loadEmployees(p, workBaseID)
	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}

	overtimes := s.loadOvertime(p.ID, ids, firstOr(dates, p.StartDate), lastOr(dates, p.EndDate))
	payRecords := s.loadPayRecords(p.ID, ids)
	salaries := s.loadSalaryFallback(ids, p.EndDate)
	paid := s.paidLeaveMap(p)
	rules := s.h.groupRules()
	masters := s.h.groupMasters()

	byGroup := map[string][]httpx.H{}
	catalog := map[string]*groupBucket{}
	summary := httpx.H{
		"members":          0,
		"with_records":     0,
		"without_records":  0,
		"total_overtime":   0.0,
		"total_uang_makan": 0.0,
		"total_terima":     0.0,
	}
	totalRecords := 0

	for i := range employees {
		emp := &employees[i]
		code := groupItemCode(emp)
		if !selectedFilter(selectedCodes, code) {
			continue
		}
		records := overtimes[emp.ID]
		if onlyWithData && len(records) == 0 {
			continue
		}

		rule := ruleForCode(code, rules)
		item, totals := s.buildItem(emp, records, payRecords[emp.ID], hasPayRecord(payRecords, emp.ID),
			salaries[emp.ID], dates, p, rule, paid[emp.ID])

		byGroup[code] = append(byGroup[code], item)
		totalRecords += len(records)

		if _, ok := catalog[code]; !ok {
			bucket := &groupBucket{
				Code:  code,
				Name:  code,
				Label: code,
				Order: 1<<62 - 2,
			}
			if code == ungrouped {
				bucket.Name = "TANPA GROUP KARYAWAN"
				bucket.Label = "Tanpa Group Karyawan"
				bucket.Order = 1<<62 - 1
			} else if m, ok := masters[code]; ok {
				bucket.Name = code
				bucket.Label = m.Name
				bucket.Order = m.Order
			}
			catalog[code] = bucket
		}
		catalog[code].Count++

		if len(records) > 0 {
			summary["with_records"] = summary["with_records"].(int) + 1
		} else {
			summary["without_records"] = summary["without_records"].(int) + 1
		}
		summary["members"] = summary["members"].(int) + 1
		summary["total_overtime"] = summary["total_overtime"].(float64) + totals[0]
		summary["total_uang_makan"] = summary["total_uang_makan"].(float64) + totals[1]
		summary["total_terima"] = summary["total_terima"].(float64) + totals[2]
	}

	buckets := make([]groupBucket, 0, len(catalog))
	for _, b := range catalog {
		buckets = append(buckets, *b)
	}
	sort.SliceStable(buckets, func(i, j int) bool { return buckets[i].Order < buckets[j].Order })

	summary["total_overtime"] = round2(summary["total_overtime"].(float64))
	summary["total_uang_makan"] = round2(summary["total_uang_makan"].(float64))
	summary["total_terima"] = round2(summary["total_terima"].(float64))

	return reportRows{
		Dates:        dates,
		ByGroup:      byGroup,
		Catalog:      buckets,
		Summary:      summary,
		TotalRecords: totalRecords,
	}
}

func selectedFilter(codes []string, code string) bool {
	if len(codes) == 0 {
		return true
	}
	return contains(codes, code)
}

func hasPayRecord(m map[int64]payRecord, id int64) bool {
	_, ok := m[id]
	return ok
}

func firstOr(list []string, fallback string) string {
	if len(list) == 0 {
		return fallback
	}
	return list[0]
}

func lastOr(list []string, fallback string) string {
	if len(list) == 0 {
		return fallback
	}
	return list[len(list)-1]
}

// buildItem mirrors LemburUangMakanReportService::buildItem. It returns the
// employee item plus [total_overtime, total_uang_makan, total_terima].
func (s *service) buildItem(
	emp *employeeInfo,
	records []overtimeRecord,
	pay payRecord,
	hasPay bool,
	sal salaryFallback,
	dates []string,
	p *period,
	rule string,
	paidDays map[string]bool,
) (httpx.H, [3]float64) {
	month := p.StartDate[:7]

	gaji := 0.0
	tjMk := 0.0
	tunjangan := 0.0
	premiHadir := 0.0
	if hasPay {
		gaji, tjMk, tunjangan, premiHadir = pay.GajiPokok, pay.TJMK, pay.Tunjangan, pay.PremiHadir
	} else {
		gaji, tjMk, tunjangan = sal.GajiPokok, sal.TJMK, sal.Tunjangan
	}
	_ = month

	upahPerHari := 0.0
	if gaji+tjMk > 0 {
		upahPerHari = (gaji + tjMk) / workDays
	}
	upahLemburPerJam := 0.0
	if gaji+tjMk+tunjangan > 0 {
		upahLemburPerJam = (gaji + tjMk + tunjangan) / 173
	}

	byDate := map[string]overtimeRecord{}
	for _, r := range records {
		byDate[r.Date] = r
	}

	isUangMakan := uangMakanRules[rule]
	isSpr := rule == ruleSPR

	days := map[string]httpx.H{}
	hadirCount := 0
	activeDayCount := 0
	totalUangMakan := 0.0
	totalOvertime := 0.0
	totalInsentif := 0.0

	for _, date := range dates {
		rec, ok := byDate[date]
		if !ok {
			continue
		}
		status := rec.Status
		if status == "" {
			status = "-"
		}
		if status == "hadir" || status == "lembur" {
			hadirCount++
		}

		paid, paidKnown := paidDays[date]
		ha := "I"
		switch {
		case status == "hadir" || status == "lembur":
			ha = "H"
		case status == "absent":
			ha = "A"
		case status == "libur" || status == "off":
			ha = "OFF"
		case status == "skt":
			ha = "S"
		case strings.HasPrefix(status, "c"):
			ha = "C"
		case status == "imt" || status == "ipa":
			ha = "H"
		case paidKnown && !paid:
			ha = "I"
		case paidKnown && paid:
			ha = "H"
		default:
			if status == "-" {
				ha = "-"
			} else {
				ha = "I"
			}
		}

		hours := rec.Lembur
		nominal := rec.Nominal
		hasUM := rec.UMCode != ""

		lmDisplay := ""
		lemburDisplay := ""
		if hasUM {
			lemburDisplay = rec.UMCode
		} else if hours > 0 {
			lmDisplay = formatTrim(hours)
		}

		uangMakanDay := 0.0
		overtimeDay := 0.0
		if isUangMakan {
			uangMakanDay = nominal
		} else {
			overtimeDay = nominal
		}
		if isSpr {
			uangMakanDay = 0
		}

		kode := "L"
		switch status {
		case "absent", "libur", "off", "itm", "izn", "-":
			kode = ""
		}

		dayUpah := upahPerHari
		if ha == "A" || ha == "I" || ha == "OFF" {
			dayUpah = 0
		}

		days[date] = httpx.H{
			"kode":             kode,
			"ha":               ha,
			"upah_per_hari":    dayUpah,
			"lm":               lmDisplay,
			"lembur":           lemburDisplay,
			"nominal":          nominal,
			"uang_makan":       uangMakanDay,
			"overtime_nominal": overtimeDay,
		}

		totalUangMakan += uangMakanDay
		totalOvertime += overtimeDay
		if status != "izn" && status != "absent" && status != "off" {
			activeDayCount++
		}
		totalInsentif += rec.Insentif
	}

	dailyRate := gaji / workDays
	isAfterEndDate := s.h.today() >= p.EndDate
	totalHariKerja := 0.0
	if isAfterEndDate {
		absentCount, izinCount := 0, 0
		for _, day := range days {
			if day["ha"] == "A" {
				absentCount++
			}
			if day["ha"] == "I" {
				izinCount++
			}
		}
		effective := workDays - absentCount - izinCount
		if effective < 0 {
			effective = 0
		}
		totalHariKerja = float64(effective) * dailyRate
	} else {
		effective := intMin(activeDayCount, workDays)
		totalHariKerja = float64(effective) * dailyRate
	}

	endInsentif := 0.0
	if rec, ok := byDate[p.EndDate]; ok {
		endInsentif = rec.Insentif
	} else if len(records) > 0 {
		endInsentif = records[len(records)-1].Insentif
	}

	totalTerima := 0.0
	if isAfterEndDate {
		totalTerima = totalHariKerja + totalOvertime + totalUangMakan + totalInsentif + premiHadir
	} else {
		totalTerima = totalOvertime + totalUangMakan + totalInsentif
	}

	if rule == ruleJKT {
		totalHariKerja = 0
		if isAfterEndDate {
			totalTerima = totalOvertime + totalUangMakan + totalInsentif + premiHadir
		} else {
			totalTerima = totalOvertime + totalUangMakan + totalInsentif
		}
	}

	if isSpr {
		totalUangMakan = totalInsentif
	} else {
		totalUangMakan += totalInsentif
	}

	gender := "P"
	if emp.Gender == "L" {
		gender = "L"
	}

	var groupCode any
	if emp.GroupCode != "" {
		groupCode = emp.GroupCode
	}

	item := httpx.H{
		"id":                  emp.ID,
		"name":                emp.Name,
		"jabatan":             emp.Position,
		"gender":              gender,
		"nip":                 emp.NIP,
		"group_code":          groupCode,
		"gaji":                gaji,
		"tj_mk":               tjMk,
		"tunjangan":           tunjangan,
		"premi_hadir":         premiHadir,
		"upah_per_hari":       upahPerHari,
		"upah_lembur_per_jam": upahLemburPerJam,
		"days":                days,
		"insentif":            endInsentif,
		"total_hari_kerja":    totalHariKerja,
		"total_overtime":      totalOvertime,
		"total_uang_makan":    totalUangMakan,
		"total_insentif":      totalInsentif,
		"total_terima":        totalTerima,
		"_is_spr":             isSpr,
		"_is_after_end_date":  isAfterEndDate,
		"_rule":               rule,
	}
	return item, [3]float64{totalOvertime, totalUangMakan, totalTerima}
}

func formatTrim(v float64) string {
	return strings.TrimRight(strings.TrimRight(formatFloat(v, 2), "0"), ".")
}

// ───────────────────────── detail / options / resume / rekap ─────────────────────────

func (s *service) options(p *period, workBaseID int64) httpx.H {
	rows := s.rows(p, workBaseID, nil, false)
	rules := s.h.groupRules()

	groups := make([]httpx.H, 0, len(rows.Catalog))
	for _, g := range rows.Catalog {
		code := g.Code
		rule := ruleForCode(code, rules)
		groups = append(groups, httpx.H{
			"code":  code,
			"name":  g.Name,
			"label": g.Label,
			"rule":  rule,
			"type":  typeForRule(rule),
			"count": g.Count,
		})
	}

	return httpx.H{
		"period":  s.h.periodPayload(p),
		"dates":   rows.Dates,
		"groups":  groups,
		"summary": rows.Summary,
		"rules":   ruleLabels,
	}
}

func (s *service) detail(p *period, workBaseID int64, selectedCodes []string, onlyWithData bool) httpx.H {
	rows := s.rows(p, workBaseID, selectedCodes, onlyWithData)
	rules := s.h.groupRules()

	plans := buildSectionPlans(s.h.reportSections("lembur_uang_makan"), rows.Catalog)
	sections := make([]httpx.H, 0, len(plans))
	all := []httpx.H{}

	for _, plan := range plans {
		employees := make([]httpx.H, 0)
		for _, bucket := range plan.Buckets {
			employees = append(employees, rows.ByGroup[bucket.Code]...)
		}
		if len(employees) == 0 {
			continue
		}
		rule := ruleALLIN
		if len(plan.Buckets) > 0 {
			rule = ruleForCode(plan.Buckets[0].Code, rules)
		}
		sections = append(sections, httpx.H{
			"key":    plan.Key,
			"label":  plan.Label,
			"type":   typeForRule(rule),
			"rule":   rule,
			"data":   employees,
			"totals": totalsOf(employees),
		})
		all = append(all, employees...)
	}

	var grand any
	if len(all) > 0 {
		grand = totalsOf(all)
	}

	groups := make([]httpx.H, 0, len(rows.Catalog))
	for _, g := range rows.Catalog {
		groups = append(groups, httpx.H{
			"code":  g.Code,
			"name":  g.Name,
			"label": g.Label,
			"count": g.Count,
		})
	}

	return httpx.H{
		"period":       s.h.periodPayload(p),
		"dates":        rows.Dates,
		"month_label":  p.Name,
		"groups":       groups,
		"sections":     sections,
		"grand_totals": grand,
		"summary":      rows.Summary,
		"has_rows":     rows.TotalRecords > 0,
	}
}

func totalsOf(employees []httpx.H) httpx.H {
	hari := 0.0
	overtime := 0.0
	uangMakan := 0.0
	terima := 0.0
	for _, e := range employees {
		hari += num(e["total_hari_kerja"])
		overtime += num(e["total_overtime"])
		uangMakan += num(e["total_uang_makan"])
		terima += num(e["total_terima"])
	}
	return httpx.H{
		"total_hari_kerja": round2(hari),
		"total_overtime":   round2(overtime),
		"total_uang_makan": round2(uangMakan),
		"total_terima":     round2(terima),
		"count":            len(employees),
	}
}

// employeeRule returns the rule that was actually used to calculate an
// employee's amounts. Sections may merge groups with different rules, so
// section-wide math must not reuse the first bucket's rule.
func employeeRule(emp httpx.H, fallback string) string {
	if rule, ok := emp["_rule"].(string); ok && rule != "" {
		return rule
	}
	return fallback
}

func (s *service) resume(p *period, workBaseID int64, selectedCodes []string, onlyWithData bool) httpx.H {
	detail := s.detail(p, workBaseID, selectedCodes, onlyWithData)
	sectionsIn, _ := detail["sections"].([]httpx.H)
	dates, _ := detail["dates"].([]string)

	sections := make([]httpx.H, 0, len(sectionsIn))
	for _, section := range sectionsIn {
		employees, _ := section["data"].([]httpx.H)
		rule, _ := section["rule"].(string)

		byPosition := map[string][]httpx.H{}
		for _, emp := range employees {
			position, _ := emp["jabatan"].(string)
			if position == "" {
				position = "TANPA JABATAN"
			}
			byPosition[position] = append(byPosition[position], emp)
		}

		data := make([]httpx.H, 0, len(byPosition))
		for position, group := range byPosition {
			days := map[string]httpx.H{}
			for _, date := range dates {
				hk := 0.0
				ot := 0.0
				um := 0.0
				for _, emp := range group {
					dayMap, _ := emp["days"].(map[string]httpx.H)
					day, ok := dayMap[date]
					if !ok {
						continue
					}
					if employeeRule(emp, rule) != ruleJKT {
						hk += num(day["upah_per_hari"])
					}
					ot += num(day["overtime_nominal"])
					um += num(day["uang_makan"])
				}
				days[date] = httpx.H{
					"hari_kerja": round2(hk),
					"overtime":   round2(ot),
					"uang_makan": round2(um),
				}
			}

			l, pCount := 0, 0
			thk, tot, tum, tter := 0.0, 0.0, 0.0, 0.0
			for _, emp := range group {
				if emp["gender"] == "L" {
					l++
				} else {
					pCount++
				}
				thk += num(emp["total_hari_kerja"])
				tot += num(emp["total_overtime"])
				tum += num(emp["total_uang_makan"])
				tter += num(emp["total_terima"])
			}

			data = append(data, httpx.H{
				"bagian":           position,
				"l":                l,
				"p":                pCount,
				"days":             days,
				"total_hari_kerja": round2(thk),
				"total_overtime":   round2(tot),
				"total_uang_makan": round2(tum),
				"total_terima":     round2(tter),
			})
		}
		sort.SliceStable(data, func(i, j int) bool {
			return data[i]["bagian"].(string) < data[j]["bagian"].(string)
		})

		sections = append(sections, httpx.H{
			"key":    section["key"],
			"label":  section["label"],
			"type":   section["type"],
			"rule":   section["rule"],
			"data":   data,
			"totals": section["totals"],
		})
	}

	return httpx.H{
		"period":       detail["period"],
		"dates":        detail["dates"],
		"period_label": p.Name,
		"sections":     sections,
		"grand_totals": detail["grand_totals"],
		"summary":      detail["summary"],
	}
}

// ───────────────────────── rekap uang makan ─────────────────────────

func (s *service) rekap(p *period, workBaseID int64, selectedCodes []string) httpx.H {
	detail := s.detail(p, workBaseID, selectedCodes, false)
	sectionsIn, _ := detail["sections"].([]httpx.H)

	groupsIn, _ := detail["groups"].([]httpx.H)
	labels := map[string]string{}
	for _, g := range groupsIn {
		code, _ := g["code"].(string)
		label, _ := g["label"].(string)
		labels[code] = label
	}

	sections := make([]httpx.H, 0, len(sectionsIn))
	flat := []httpx.H{}
	for _, section := range sectionsIn {
		employees, _ := section["data"].([]httpx.H)
		rule, _ := section["rule"].(string)
		rowCode, _ := section["key"].(string)

		rows := make([]httpx.H, 0, len(employees))
		for _, emp := range employees {
			groupName := labels[rowCode]
			if groupName == "" {
				if gc, ok := emp["group_code"].(string); ok && gc != "" {
					groupName = gc
				} else {
					groupName = "TANPA GROUP"
				}
			}
			rows = append(rows, rekapRow(emp, employeeRule(emp, rule), groupName))
		}

		sections = append(sections, httpx.H{
			"key":    section["key"],
			"label":  section["label"],
			"rule":   section["rule"],
			"data":   rows,
			"totals": rekapTotals(rows),
		})
		flat = append(flat, rows...)
	}

	return httpx.H{
		"period":      detail["period"],
		"dates":       detail["dates"],
		"month_label": p.Name,
		"groups":      detail["groups"],
		"sections":    sections,
		"data":        flat,
		"totals":      rekapTotals(flat),
	}
}

func rekapRow(emp httpx.H, rule, groupName string) httpx.H {
	counts := map[string]int{"UM": 0, "2": 0, "FULL": 0, "HALF": 0, "FULL_D": 0}
	nominals := map[string]float64{
		"uang_makan": 0, "lembur_sabtu": 0, "lembur_minggu": 0,
		"insentif": 0, "pblt": 0, "revisi": 0,
	}

	uangMakanRule := uangMakanRules[rule]
	nominalJadiInsentif := rule == ruleSPC || rule == ruleTKN

	days, _ := emp["days"].(map[string]httpx.H)
	for date, day := range days {
		code, _ := day["lembur"].(string)
		nominal := num(day["nominal"])
		isSaturday := parseDate(date).Weekday() == 6

		bucket, column := rekapUmBucket(code, isSaturday)
		if bucket != "" {
			counts[bucket]++
			if column != "uang_makan" || uangMakanRule {
				nominals[column] += nominal
			}
		}

		if nominalJadiInsentif && nominal > 0 {
			nominals["insentif"] += nominal
		}
	}

	if !nominalJadiInsentif {
		nominals["insentif"] = num(emp["insentif"])
	}

	total := 0.0
	for _, v := range nominals {
		total += v
	}

	jabatan, _ := emp["jabatan"].(string)
	if jabatan == "" {
		jabatan = "-"
	}

	return httpx.H{
		"id":         emp["id"],
		"name":       emp["name"],
		"jabatan":    jabatan,
		"gender":     emp["gender"],
		"group_name": groupName,
		"counts":     counts,
		"nominals":   nominals,
		"total":      round2(total),
	}
}

// rekapUmBucket maps the engine's um_code (DUA/Half/FULL) to the rekap count
// bucket and nominal column. Unknown codes return empty strings and are ignored.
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

func rekapTotals(rows []httpx.H) httpx.H {
	counts := map[string]int{"UM": 0, "2": 0, "FULL": 0, "HALF": 0, "FULL_D": 0}
	nominals := map[string]float64{
		"uang_makan": 0, "lembur_sabtu": 0, "lembur_minggu": 0,
		"insentif": 0, "pblt": 0, "revisi": 0,
	}

	for _, row := range rows {
		if c, ok := row["counts"].(map[string]int); ok {
			for k, v := range c {
				counts[k] += v
			}
		}
		if n, ok := row["nominals"].(map[string]float64); ok {
			for k, v := range n {
				nominals[k] += v
			}
		}
	}

	total := 0.0
	for k, v := range nominals {
		nominals[k] = round2(v)
		total += v
	}

	return httpx.H{
		"counts":    counts,
		"nominals":  nominals,
		"total":     round2(total),
		"employees": len(rows),
	}
}

// ───────────────────────── numeric helpers ─────────────────────────

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case jsonNumber:
		f, _ := n.Float64()
		return f
	default:
		return 0
	}
}

// jsonNumber is satisfied by encoding/json.Number; declared as an interface to
// keep callers free of the import when data comes from mysql DECIMAL scans.
type jsonNumber interface{ Float64() (float64, error) }

func formatFloat(v float64, digits int) string {
	return strconv.FormatFloat(v, 'f', digits, 64)
}
