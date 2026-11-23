package reports

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"hris/internal/httpx"
)

// Legacy lembur/uang-makan tabs are driven by dates + legacy group codes.
// They never 500: the old implementation referenced Employee::position,
// employees.gender and employee_groups (all gone). Identity now comes from
// profiles/work histories, and the money figures from employee_overtime.

func (h *handler) legacyEmployeeIDs(start, end string) []int64 {
	var ids []int64
	h.d.DB.Raw(`SELECT DISTINCT employee_id FROM sch_employee_shift_rosters
		WHERE deleted_at IS NULL AND date >= ? AND date <= ?`, start, end).Scan(&ids)
	if len(ids) == 0 {
		h.d.DB.Raw(`SELECT DISTINCT employee_id FROM att_prepares
			WHERE deleted_at IS NULL AND date >= ? AND date <= ?`, start, end).Scan(&ids)
	}
	return ids
}

func (h *handler) legacyEmployees(start, end string, groups []string) []employeeInfo {
	ids := h.legacyEmployeeIDs(start, end)
	emps := h.loadEmployeeDetails(ids, start, end)
	if len(groups) == 0 {
		return emps
	}
	// Only apply the filter when the requested codes are actual Group Karyawan
	// codes; legacy GRP-* codes no longer exist and would otherwise blank the page.
	known := h.groupMasters()
	hasKnown := false
	for _, g := range groups {
		if _, ok := known[g]; ok {
			hasKnown = true
			break
		}
	}
	if !hasKnown {
		return emps
	}
	out := make([]employeeInfo, 0, len(emps))
	for i := range emps {
		if contains(groups, emps[i].GroupCode) {
			out = append(out, emps[i])
		}
	}
	return out
}

func legacyDates(start, end string) []string {
	var dates []string
	s, e := parseDate(start), parseDate(end)
	if s.IsZero() || e.IsZero() || e.Before(s) {
		return dates
	}
	for d := s; !d.After(e); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d.Format("2006-01-02"))
	}
	return dates
}

func legacyDateLabel(start, end string) string {
	s, e := parseDate(start), parseDate(end)
	short := func(t time.Time) string {
		return fmt.Sprintf("%02d %s %d", t.Day(), monthShortID(int(t.Month())), t.Year())
	}
	if s.Equal(e) {
		return short(s)
	}
	return fmt.Sprintf("%02d %s - %s", s.Day(), monthShortID(int(s.Month())), short(e))
}

func (h *handler) periodContaining(date string) *period {
	var p period
	err := h.d.DB.Raw(`SELECT id, name,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
			COALESCE(period_year,0) AS period_year, COALESCE(period_month,0) AS period_month,
			COALESCE(is_split,0) AS is_split, COALESCE(status,'') AS status
		FROM pay_periods WHERE deleted_at IS NULL AND start_date <= ? AND end_date >= ?
		ORDER BY start_date DESC LIMIT 1`, date, date).Take(&p).Error
	if err != nil {
		return nil
	}
	return &p
}

type legacyInput struct {
	StartDate string
	EndDate   string
	Groups    []string
	Period    *period
}

func (h *handler) parseLegacyInput(r *http.Request, needPeriod bool) legacyInput {
	q := r.URL.Query()
	start := q.Get("start_date")
	end := q.Get("end_date")
	if start == "" {
		start = h.today()
	}
	if end == "" {
		end = h.today()
	}
	in := legacyInput{StartDate: start, EndDate: end}
	in.Groups = groupCodesFromQuery(r)
	if pid := q.Get("period_id"); pid != "" {
		if id, err := parseInt64(pid); err == nil {
			if p, err := h.loadPeriod(id); err == nil {
				in.Period = p
			}
		}
	}
	if in.Period == nil && needPeriod {
		in.Period = h.periodContaining(start)
	}
	return in
}

func (h *handler) legacyLemburHarian(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, false)
	httpx.JSON(w, http.StatusOK, h.buildLegacyLemburDaily(in, true))
}

func (h *handler) legacyLemburBulanan(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	httpx.JSON(w, http.StatusOK, h.buildLegacyLemburDaily(in, false))
}

func (h *handler) buildLegacyLemburDaily(in legacyInput, withDateLabel bool) httpx.H {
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
	if p != nil {
		payRecords = h.svc.loadPayRecords(p.ID, ids)
	}
	salaries := h.svc.loadSalaryFallback(ids, in.EndDate)

	prepares := map[int64]map[string]prepareRow{}
	if len(ids) > 0 && len(dates) > 0 {
		type row struct {
			EmployeeID int64  `gorm:"column:employee_id"`
			Date       string `gorm:"column:date"`
			Status     string `gorm:"column:status"`
			LM         int    `gorm:"column:lm"`
			Overtime   int    `gorm:"column:overtime"`
			LMCount    int    `gorm:"column:lm_count"`
			OTCount    int    `gorm:"column:overtime_count"`
		}
		var rows []row
		h.d.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
				status, lm, overtime, lm_count, overtime_count
			FROM att_prepares
			WHERE deleted_at IS NULL AND employee_id IN ? AND date >= ? AND date <= ?`,
			ids, dates[0], dates[len(dates)-1]).Scan(&rows)
		for _, r := range rows {
			if prepares[r.EmployeeID] == nil {
				prepares[r.EmployeeID] = map[string]prepareRow{}
			}
			prepares[r.EmployeeID][r.Date] = prepareRow{
				Status: r.Status, LM: r.LM, Overtime: r.Overtime,
				LMCount: r.LMCount, OvertimeCount: r.OTCount,
			}
		}
	}

	rosters := map[int64]map[string]bool{}
	if len(ids) > 0 && len(dates) > 0 {
		type row struct {
			EmployeeID int64  `gorm:"column:employee_id"`
			Date       string `gorm:"column:date"`
			IsHoliday  bool   `gorm:"column:is_holiday"`
		}
		var rows []row
		h.d.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date, is_holiday
			FROM sch_employee_shift_rosters
			WHERE deleted_at IS NULL AND employee_id IN ? AND date >= ? AND date <= ?`,
			ids, dates[0], dates[len(dates)-1]).Scan(&rows)
		for _, r := range rows {
			if rosters[r.EmployeeID] == nil {
				rosters[r.EmployeeID] = map[string]bool{}
			}
			rosters[r.EmployeeID][r.Date] = r.IsHoliday
		}
	}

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
		upahPerHari := 0.0
		hourly := 0.0
		if gaji > 0 {
			upahPerHari = round2((gaji + tjMk + tunjangan) / 25)
			hourly = round2((gaji + tjMk + tunjangan) / 173)
		}

		days := map[string]httpx.H{}
		empPrepares := prepares[emp.ID]
		empRosters := rosters[emp.ID]
		for _, date := range dates {
			prep, hasPrep := empPrepares[date]
			lmRaw, otRaw := 0, 0
			lmCount, otCount := 0, 0
			if hasPrep {
				lmRaw, otRaw = prep.LM, prep.Overtime
				lmCount, otCount = prep.LMCount, prep.OvertimeCount
			}
			lmNominal := 0.0
			if lmCount > 0 {
				lmNominal = round2(float64(lmCount) / 60 * hourly)
			}
			otNominal := 0.0
			if otCount > 0 {
				otNominal = round2(float64(otCount) / 60 * hourly)
			}
			status := "-"
			if hasPrep {
				status = prep.Status
			}
			kode := "L"
			switch status {
			case "absent", "libur", "off", "itm", "izn", "-":
				kode = ""
			}
			ha := legacyHA(status)
			dapatUpah := ha == "H" || ha == "C" || ha == "S"
			isHoliday := empRosters[date]
			upahHarian := 0.0
			if isHoliday && ha == "H" {
				upahHarian = 0
			} else if dapatUpah {
				upahHarian = upahPerHari
			}
			lmDisplay := 0.0
			if lmRaw > 0 {
				lmDisplay = round2(float64(lmRaw) / 60)
			}
			otDisplay := 0.0
			if otRaw > 0 {
				otDisplay = round2(float64(otRaw) / 60)
			}
			days[date] = httpx.H{
				"kode":          kode,
				"ha":            ha,
				"upah_per_hari": upahHarian,
				"lm":            lmDisplay,
				"lembur":        otDisplay,
				"nominal":       round2(lmNominal + otNominal),
			}
		}

		gender := emp.Gender
		data = append(data, httpx.H{
			"id":                  emp.ID,
			"name":                emp.Name,
			"jabatan":             firstNonEmpty(emp.Position, "-"),
			"gender":              gender,
			"tj_mk":               tjMk,
			"tunjangan":           tunjangan,
			"upah_lembur_per_jam": hourly,
			"days":                days,
			"group_name":          emp.GroupCode,
		})
	}

	out := httpx.H{"data": data, "dates": dates}
	if withDateLabel {
		out["date_label"] = legacyDateLabel(in.StartDate, in.EndDate)
	} else {
		out["month_label"] = legacyDateLabel(in.StartDate, in.EndDate)
	}
	return out
}

func legacyHA(status string) string {
	switch {
	case status == "hadir" || status == "lembur":
		return "H"
	case status == "absent":
		return "A"
	case status == "libur" || status == "off":
		return "OFF"
	case status == "skt":
		return "S"
	case strings.HasPrefix(status, "c"):
		return "C"
	case status == "imt" || status == "ipa":
		return "H"
	case strings.HasPrefix(status, "i"):
		return "I"
	case status == "-":
		return "-"
	default:
		return "I"
	}
}

// ───────────────────────── legacy resume ─────────────────────────

func (h *handler) legacyLemburResume(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	httpx.JSON(w, http.StatusOK, h.buildLegacyResume(in))
}

func (h *handler) buildLegacyResume(in legacyInput) httpx.H {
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
	if p != nil {
		payRecords = h.svc.loadPayRecords(p.ID, ids)
	}
	salaries := h.svc.loadSalaryFallback(ids, in.EndDate)

	prepares := map[int64]map[string]prepareRow{}
	if len(ids) > 0 && len(dates) > 0 {
		type row struct {
			EmployeeID int64  `gorm:"column:employee_id"`
			Date       string `gorm:"column:date"`
			LM         int    `gorm:"column:lm"`
			Overtime   int    `gorm:"column:overtime"`
			LMCount    int    `gorm:"column:lm_count"`
			OTCount    int    `gorm:"column:overtime_count"`
		}
		var rows []row
		h.d.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
				lm, overtime, lm_count, overtime_count
			FROM att_prepares
			WHERE deleted_at IS NULL AND employee_id IN ? AND date >= ? AND date <= ?`,
			ids, dates[0], dates[len(dates)-1]).Scan(&rows)
		for _, r := range rows {
			if prepares[r.EmployeeID] == nil {
				prepares[r.EmployeeID] = map[string]prepareRow{}
			}
			prepares[r.EmployeeID][r.Date] = prepareRow{
				LM: r.LM, Overtime: r.Overtime,
				LMCount: r.LMCount, OvertimeCount: r.OTCount,
			}
		}
	}

	rosters := map[int64]map[string]bool{}
	if len(ids) > 0 && len(dates) > 0 {
		type row struct {
			EmployeeID int64  `gorm:"column:employee_id"`
			Date       string `gorm:"column:date"`
			IsHoliday  bool   `gorm:"column:is_holiday"`
		}
		var rows []row
		h.d.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date, is_holiday
			FROM sch_employee_shift_rosters
			WHERE deleted_at IS NULL AND employee_id IN ? AND date >= ? AND date <= ?`,
			ids, dates[0], dates[len(dates)-1]).Scan(&rows)
		for _, r := range rows {
			if rosters[r.EmployeeID] == nil {
				rosters[r.EmployeeID] = map[string]bool{}
			}
			rosters[r.EmployeeID][r.Date] = r.IsHoliday
		}
	}

	type empDay struct {
		Position string
		Gender   string
		Hari     map[string]float64
		Overtime map[string]float64
	}
	empDays := []empDay{}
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
		upahPerHari := 0.0
		hourly := 0.0
		if gaji > 0 {
			upahPerHari = round2((gaji + tjMk + tunjangan) / 25)
			hourly = round2((gaji + tjMk + tunjangan) / 173)
		}
		hari := map[string]float64{}
		ot := map[string]float64{}
		for _, date := range dates {
			prep := prepares[emp.ID][date]
			ha := legacyHA(prep.Status)
			dapat := ha == "H" || ha == "C" || ha == "S"
			isHoliday := rosters[emp.ID][date]
			if isHoliday && ha == "H" {
				hari[date] = 0
			} else if dapat {
				hari[date] = upahPerHari
			} else {
				hari[date] = 0
			}
			ot[date] = round2(float64(prep.LMCount+prep.OvertimeCount) / 60 * hourly)
		}
		empDays = append(empDays, empDay{
			Position: firstNonEmpty(emp.Position, "-"),
			Gender:   emp.Gender,
			Hari:     hari,
			Overtime: ot,
		})
	}

	byPosition := map[string][]empDay{}
	for _, e := range empDays {
		byPosition[e.Position] = append(byPosition[e.Position], e)
	}
	data := make([]httpx.H, 0, len(byPosition))
	for position, list := range byPosition {
		l, pc := 0, 0
		for _, e := range list {
			if e.Gender == "L" {
				l++
			} else if e.Gender == "P" {
				pc++
			}
		}
		days := map[string]httpx.H{}
		totalHari, totalOT := 0.0, 0.0
		for _, date := range dates {
			hk, ov := 0.0, 0.0
			for _, e := range list {
				hk += e.Hari[date]
				ov += e.Overtime[date]
			}
			days[date] = httpx.H{"hari_kerja": round2(hk), "overtime": round2(ov)}
			totalHari += hk
			totalOT += ov
		}
		data = append(data, httpx.H{
			"bagian":           position,
			"l":                l,
			"p":                pc,
			"days":             days,
			"total_hari_kerja": round2(totalHari),
			"total_overtime":   round2(totalOT),
			"total_terima":     round2(totalHari + totalOT),
		})
	}
	sort.SliceStable(data, func(i, j int) bool {
		return data[i]["bagian"].(string) < data[j]["bagian"].(string)
	})
	return httpx.H{
		"data":         data,
		"dates":        dates,
		"period_label": legacyDateLabel(in.StartDate, in.EndDate),
	}
}
