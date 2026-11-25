package reports

import (
	"net/http"
	"sort"
	"strings"

	"hris/internal/httpx"
)

// ───────────────────────── Rekap Uang Makan (canonical) ─────────────────────────

func (h *handler) uangMakanRekap(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap uang makan")
	if !ok {
		return
	}
	out := h.svc.rekap(f.Period, f.WorkBaseID, f.GroupCodes)
	out["work_base"] = h.workBasePayload(f.WorkBase)
	httpx.JSON(w, http.StatusOK, out)
}

func (h *handler) uangMakanRekapResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap uang makan")
	if !ok {
		return
	}
	rekap := h.svc.rekap(f.Period, f.WorkBaseID, f.GroupCodes)
	sectionsIn, _ := rekap["sections"].([]httpx.H)
	sections := make([]httpx.H, 0, len(sectionsIn))
	for _, section := range sectionsIn {
		rows, _ := section["data"].([]httpx.H)
		grouped := resumeRowsByPosition(rows)
		sections = append(sections, httpx.H{
			"key":    section["key"],
			"label":  section["label"],
			"data":   grouped,
			"totals": resumeTotals(grouped),
		})
	}
	flatRows, _ := rekap["data"].([]httpx.H)
	flat := resumeRowsByPosition(flatRows)

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":        flat,
		"sections":    sections,
		"groups":      rekap["groups"],
		"month_label": rekap["month_label"],
		"totals":      resumeTotals(flat),
		"work_base":   h.workBasePayload(f.WorkBase),
	})
}

func resumeRowsByPosition(rows []httpx.H) []httpx.H {
	grouped := map[string]httpx.H{}
	order := []string{}
	for _, row := range rows {
		bagian, _ := row["jabatan"].(string)
		if bagian == "" {
			bagian = "-"
		}
		target, ok := grouped[bagian]
		if !ok {
			target = httpx.H{
				"bagian":        bagian,
				"uang_makan":    0.0,
				"lembur_sabtu":  0.0,
				"lembur_minggu": 0.0,
				"insentif":      0.0,
				"pblt":          0.0,
				"revisi":        0.0,
				"total":         0.0,
			}
			grouped[bagian] = target
			order = append(order, bagian)
		}
		nom, _ := row["nominals"].(map[string]float64)
		target["uang_makan"] = target["uang_makan"].(float64) + nom["uang_makan"]
		target["lembur_sabtu"] = target["lembur_sabtu"].(float64) + nom["lembur_sabtu"]
		target["lembur_minggu"] = target["lembur_minggu"].(float64) + nom["lembur_minggu"]
		target["insentif"] = target["insentif"].(float64) + nom["insentif"]
		target["pblt"] = target["pblt"].(float64) + nom["pblt"]
		target["revisi"] = target["revisi"].(float64) + nom["revisi"]
		target["total"] = target["total"].(float64) + num(row["total"])
	}
	sort.Strings(order)
	out := make([]httpx.H, 0, len(order))
	for _, bagian := range order {
		row := grouped[bagian]
		for _, key := range []string{"uang_makan", "lembur_sabtu", "lembur_minggu", "insentif", "pblt", "revisi", "total"} {
			row[key] = round2(row[key].(float64))
		}
		out = append(out, row)
	}
	return out
}

func resumeTotals(rows []httpx.H) httpx.H {
	keys := []string{"uang_makan", "lembur_sabtu", "lembur_minggu", "insentif", "pblt", "revisi", "total"}
	out := httpx.H{}
	for _, key := range keys {
		sum := 0.0
		for _, row := range rows {
			sum += num(row[key])
		}
		out[key] = round2(sum)
	}
	return out
}

// ───────────────────────── legacy uang makan tabs ─────────────────────────

func (h *handler) legacyUangMakanHarian(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, false)
	httpx.JSON(w, http.StatusOK, h.buildLegacyUangMakan(in, true))
}

func (h *handler) legacyUangMakanBulanan(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	httpx.JSON(w, http.StatusOK, h.buildLegacyUangMakan(in, false))
}

func (h *handler) legacyUangMakanResume(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	httpx.JSON(w, http.StatusOK, h.buildLegacyUangMakanResume(in))
}

func (h *handler) buildLegacyUangMakan(in legacyInput, daily bool) httpx.H {
	dates := legacyDates(in.StartDate, in.EndDate)
	emps := h.legacyEmployees(in.StartDate, in.EndDate, in.Groups)
	ids := employeeIDs(emps)

	var p *period
	if in.Period != nil {
		p = in.Period
	} else {
		p = h.periodContaining(in.StartDate)
	}
	var payRecords map[int64]payRecord
	overtimes := map[int64][]overtimeRecord{}
	if p != nil {
		payRecords = h.svc.loadPayRecords(p.ID, ids)
		overtimes = h.svc.loadOvertime(p.ID, ids, in.StartDate, in.EndDate)
	}
	salaries := h.svc.loadSalaryFallback(ids, in.EndDate)
	prepares := h.legacyPrepares(ids, dates)
	rosters := h.legacyRosters(ids, dates)

	data := make([]httpx.H, 0, len(emps))
	for i := range emps {
		emp := &emps[i]
		pr, hasPay := payRecords[emp.ID]
		sal := salaries[emp.ID]
		gaji, tjMk, tunjangan := 0.0, 0.0, 0.0
		if hasPay {
			gaji, tjMk, tunjangan = pr.GajiPokok, pr.TJMK, pr.Tunjangan
		} else {
			gaji, tjMk, tunjangan = sal.GajiPokok, sal.TJMK, sal.Tunjangan
		}
		hourly := 0.0
		if gaji > 0 {
			hourly = round2((gaji + tjMk + tunjangan) / 173)
		}
		upahPerHari := 0.0
		if gaji+tjMk > 0 {
			upahPerHari = round2((gaji + tjMk) / 25)
		}

		recordsByDate := map[string]overtimeRecord{}
		for _, rec := range overtimes[emp.ID] {
			recordsByDate[rec.Date] = rec
		}

		groupName := strings.ToUpper(emp.GroupName)
		if groupName == "" {
			groupName = emp.GroupCode
		}

		days := map[string]httpx.H{}
		for _, date := range dates {
			t := parseDate(date)
			isHoliday := t.Weekday() == 0 || rosters[emp.ID][date]
			status := "-"
			if prep, ok := prepares[emp.ID][date]; ok {
				status = prep.Status
			}
			ha := legacyHA(status)
			upah := 0.0
			if ha != "I" && ha != "A" && ha != "OFF" && !isHoliday {
				upah = upahPerHari
			}

			lm, lembur := "", ""
			nominal := 0.0
			if rec, ok := recordsByDate[date]; ok {
				nominal = rec.Nominal
				switch rec.UMCode {
				case "DUA":
					lembur = "DUA"
				case "Half":
					if t.Weekday() == 6 {
						lembur = "Half"
					} else {
						lm = "Half"
					}
				case "FULL":
					if t.Weekday() == 6 {
						lembur = "FULL"
					} else {
						lm = "FULL"
					}
				}
			}

			kode := ""
			if lembur != "" || nominal > 0 {
				kode = "L"
			}
			days[date] = httpx.H{
				"kode":          kode,
				"ha":            ha,
				"upah_per_hari": upah,
				"lm":            lm,
				"lembur":        lembur,
				"nominal":       nominal,
			}
		}

		row := httpx.H{
			"id":                  emp.ID,
			"name":                emp.Name,
			"jabatan":             firstNonEmpty(emp.Position, "-"),
			"gender":              emp.Gender,
			"tj_mk":               tjMk,
			"tunjangan":           tunjangan,
			"upah_lembur_per_jam": hourly,
			"days":                days,
			"group_name":          groupName,
		}
		if !daily {
			row["employment_status"] = emp.EmploymentStatus
			row["group_codes"] = groupCodesOf(emp)
		}
		data = append(data, row)
	}

	out := httpx.H{"data": data, "dates": dates}
	if daily {
		out["date_label"] = legacyDateLabel(in.StartDate, in.EndDate)
	} else {
		out["month_label"] = legacyDateLabel(in.StartDate, in.EndDate)
	}
	return out
}

func (h *handler) buildLegacyUangMakanResume(in legacyInput) httpx.H {
	daily := h.buildLegacyUangMakan(legacyInput{
		StartDate: in.StartDate, EndDate: in.EndDate,
		Groups: in.Groups, Period: in.Period,
	}, false)
	data, _ := daily["data"].([]httpx.H)
	dates, _ := daily["dates"].([]string)

	type agg struct {
		Position string
		L, P     int
		Hari     map[string]float64
		OT       map[string]float64
	}
	groups := map[string]*agg{}
	order := []string{}
	for _, row := range data {
		position, _ := row["jabatan"].(string)
		a := groups[position]
		if a == nil {
			a = &agg{Position: position, Hari: map[string]float64{}, OT: map[string]float64{}}
			groups[position] = a
			order = append(order, position)
		}
		if row["gender"] == "L" {
			a.L++
		} else if row["gender"] == "P" {
			a.P++
		}
		days, _ := row["days"].(map[string]httpx.H)
		for _, date := range dates {
			day := days[date]
			a.Hari[date] += num(day["upah_per_hari"])
			a.OT[date] += num(day["nominal"])
		}
	}
	sort.Strings(order)
	out := make([]httpx.H, 0, len(order))
	for _, position := range order {
		a := groups[position]
		days := map[string]httpx.H{}
		totalHari, totalOT := 0.0, 0.0
		for _, date := range dates {
			days[date] = httpx.H{"hari_kerja": round2(a.Hari[date]), "overtime": round2(a.OT[date])}
			totalHari += a.Hari[date]
			totalOT += a.OT[date]
		}
		out = append(out, httpx.H{
			"bagian":           position,
			"l":                a.L,
			"p":                a.P,
			"days":             days,
			"total_hari_kerja": round2(totalHari),
			"total_overtime":   round2(totalOT),
			"total_terima":     round2(totalHari + totalOT),
		})
	}
	return httpx.H{
		"data":         out,
		"dates":        dates,
		"period_label": legacyDateLabel(in.StartDate, in.EndDate),
	}
}

func (h *handler) legacyPrepares(ids []int64, dates []string) map[int64]map[string]prepareRow {
	out := map[int64]map[string]prepareRow{}
	if len(ids) == 0 || len(dates) == 0 {
		return out
	}
	type row struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Date       string `gorm:"column:date"`
		Status     string `gorm:"column:status"`
		LM         int    `gorm:"column:lm"`
		Overtime   int    `gorm:"column:overtime"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date, status, lm, overtime
		FROM att_prepares WHERE deleted_at IS NULL AND employee_id IN ?
		  AND date >= ? AND date <= ?`, ids, dates[0], dates[len(dates)-1]).Scan(&rows)
	for _, r := range rows {
		if out[r.EmployeeID] == nil {
			out[r.EmployeeID] = map[string]prepareRow{}
		}
		out[r.EmployeeID][r.Date] = prepareRow{Status: r.Status, LM: r.LM, Overtime: r.Overtime}
	}
	return out
}

func (h *handler) legacyRosters(ids []int64, dates []string) map[int64]map[string]bool {
	out := map[int64]map[string]bool{}
	if len(ids) == 0 || len(dates) == 0 {
		return out
	}
	type row struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Date       string `gorm:"column:date"`
		IsHoliday  bool   `gorm:"column:is_holiday"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date, is_holiday
		FROM sch_employee_shift_rosters WHERE deleted_at IS NULL AND employee_id IN ?
		  AND date >= ? AND date <= ?`, ids, dates[0], dates[len(dates)-1]).Scan(&rows)
	for _, r := range rows {
		if out[r.EmployeeID] == nil {
			out[r.EmployeeID] = map[string]bool{}
		}
		out[r.EmployeeID][r.Date] = r.IsHoliday
	}
	return out
}
