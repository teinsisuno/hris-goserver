package reports

import (
	"net/http"
	"strings"

	"hris/internal/httpx"
	attendancemodule "hris/internal/modules/attendance"
	schedulemodule "hris/internal/modules/schedule"
)

func (h *handler) kehadiranReport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan kehadiran")
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"data":    h.buildKehadiran(f),
	})
}

type prepareRow struct {
	Status        string
	LM            int
	Overtime      int
	LMCount       int
	OvertimeCount int
}

type holidayRow struct {
	Name string
}

func (h *handler) buildKehadiran(f *filters) httpx.H {
	p := f.Period
	dates := h.dateRange(p)
	dateStrings := make([]string, 0, len(dates))
	datePayload := make([]httpx.H, 0, len(dates))
	for _, d := range dates {
		t := parseDate(d)
		dateStrings = append(dateStrings, d)
		datePayload = append(datePayload, httpx.H{
			"date":       d,
			"day":        t.Format("02"),
			"day_name":   dayNameID(t),
			"is_weekend": t.Weekday() == 0,
		})
	}

	employees := h.loadEmployees(p, f.WorkBaseID)
	// The Group Karyawan filter, section placement, and group buckets follow
	// the snapshot saved on Karyawan Periode, not the live group membership.
	h.applyPeriodGroupSnapshot(employees, p.ID, f.WorkBaseID, h.payrollGroupLabel())
	ids := employeeIDs(employees)

	prepares := map[int64]map[string]prepareRow{}
	if len(ids) > 0 && len(dateStrings) > 0 {
		rows, _ := attendancemodule.NewReadService(h.d.DB).PreparesRange(ids, dateStrings[0], dateStrings[len(dateStrings)-1])
		for _, r := range rows {
			if prepares[r.EmployeeID] == nil {
				prepares[r.EmployeeID] = map[string]prepareRow{}
			}
			prepares[r.EmployeeID][r.Date] = prepareRow{Status: r.Status, LM: r.LM, Overtime: r.Overtime}
		}
	}

	overtimes := map[int64]map[string]overtimeRecord{}
	if len(ids) > 0 {
		for empID, list := range h.svc.loadOvertime(f.PeriodID, ids, firstOr(dateStrings, p.StartDate), lastOr(dateStrings, p.EndDate)) {
			overtimes[empID] = map[string]overtimeRecord{}
			for _, rec := range list {
				overtimes[empID][rec.Date] = rec
			}
		}
	}

	holidays := map[string]holidayRow{}
	if len(dateStrings) > 0 {
		rows, _ := schedulemodule.NewReadService(h.d.DB).HolidaysBetween(dateStrings[0], dateStrings[len(dateStrings)-1])
		for _, r := range rows {
			holidays[r.Date] = holidayRow{Name: r.Name}
		}
	}

	revisi := map[int64]float64{}
	if f.WithRevisi {
		revisi = h.loadPeriodMemberRevisi(p.ID, f.WorkBaseID)
	}

	masters := h.groupMasters()
	byGroup := map[string][]httpx.H{}
	catalog := map[string]*groupBucket{}
	summary := httpx.H{"members": 0, "with_data": 0, "without_data": 0}

	for i := range employees {
		emp := &employees[i]
		code := groupItemCode(emp)
		if !selectedFilter(f.GroupCodes, code) {
			continue
		}
		empPrepares := prepares[emp.ID]
		empOvertimes := overtimes[emp.ID]
		attendance := map[string]httpx.H{}
		totalUang, totalInsentif, totalJam := 0.0, 0.0, 0.0

		for _, date := range dateStrings {
			prep, hasPrep := empPrepares[date]
			ovt, hasOvt := empOvertimes[date]
			holiday, hasHoliday := holidays[date]
			t := parseDate(date)
			isWeekend := t.Weekday() == 0
			isHoliday := isWeekend || hasHoliday

			status := "-"
			if hasPrep {
				status = mapAttendanceStatus(prep.Status, isHoliday)
			} else if isHoliday {
				status = "Off"
			}
			minutes := 0
			if isHoliday {
				if hasPrep {
					minutes = prep.LM
				}
			} else if hasPrep {
				minutes = prep.Overtime
			}

			uangMakan, insentif := 0.0, 0.0
			if hasOvt {
				uangMakan = ovt.Nominal
				insentif = ovt.Insentif
			}
			totalUang += uangMakan
			totalInsentif += insentif
			totalJam += float64(minutes) / 60

			var holidayName any
			if hasHoliday {
				holidayName = holiday.Name
			}
			var lmVal, overtimeVal, jamVal any
			if hasPrep {
				lmVal = prep.LM
				overtimeVal = prep.Overtime
				if minutes > 0 {
					jamVal = round1(float64(minutes) / 60)
				}
			}

			attendance[date] = httpx.H{
				"status":       status,
				"is_holiday":   isHoliday,
				"holiday_name": holidayName,
				"lm":           lmVal,
				"overtime":     overtimeVal,
				"jam":          jamVal,
				"uang_makan":   uangMakan,
				"insentif":     insentif,
			}
		}

		var groupCode any
		if emp.GroupCode != "" {
			groupCode = emp.GroupCode
		}

		row := httpx.H{
			"id":               emp.ID,
			"employee_code":    emp.EmployeeCode,
			"name":             emp.Name,
			"group_code":       groupCode,
			"attendance":       attendance,
			"total_jam":        round1(totalJam),
			"total_uang_makan": round2(totalUang),
			"total_insentif":   round2(totalInsentif),
		}
		byGroup[code] = append(byGroup[code], row)
		ensureCatalog(catalog, masters, code)
		catalog[code].Count++

		summary["members"] = summary["members"].(int) + 1
		if len(empPrepares) > 0 {
			summary["with_data"] = summary["with_data"].(int) + 1
		} else {
			summary["without_data"] = summary["without_data"].(int) + 1
		}
	}

	buckets := orderedCatalog(catalog)
	plans := buildSectionPlans(h.reportSections("kehadiran"), buckets)
	sections := make([]httpx.H, 0, len(plans))
	groups := make([]httpx.H, 0, len(buckets))
	for _, g := range buckets {
		groups = append(groups, httpx.H{"code": g.Code, "name": g.Name, "label": g.Label, "count": g.Count})
	}
	for _, plan := range plans {
		rows := make([]httpx.H, 0)
		for _, bucket := range plan.Buckets {
			rows = append(rows, byGroup[bucket.Code]...)
		}
		if len(rows) == 0 {
			continue
		}
		applyKehadiranRevisi(plan, rows, revisi)
		showInsentif := false
		jam, uang, insentif := 0.0, 0.0, 0.0
		for _, row := range rows {
			if num(row["total_insentif"]) > 0 {
				showInsentif = true
			}
			jam += num(row["total_jam"])
			uang += num(row["total_uang_makan"])
			insentif += num(row["total_insentif"])
		}
		sections = append(sections, httpx.H{
			"key":              plan.Key,
			"label":            plan.Label,
			"data":             rows,
			"show_status_only": false,
			"show_jam":         !sectionHidesJam(plan),
			"show_uang_makan":  true,
			"show_insentif":    showInsentif,
			"totals": httpx.H{
				"count":            len(rows),
				"total_jam":        round1(jam),
				"total_uang_makan": round2(uang),
				"total_insentif":   round2(insentif),
			},
		})
	}

	return httpx.H{
		"period":    h.periodPayload(p),
		"work_base": h.workBasePayload(f.WorkBase),
		"dates":     datePayload,
		"groups":    groups,
		"sections":  sections,
		"summary":   summary,
	}
}

// sectionHidesJam reports whether a kehadiran section should omit the per-day
// OT/LM and Total Jam columns. The Jakarta section tracks attendance status and
// uang makan only, so its jam columns are hidden in both UI and Excel export.
func sectionHidesJam(plan sectionPlan) bool {
	return sectionIsJakarta(plan)
}

func sectionIsJakarta(plan sectionPlan) bool {
	if strings.Contains(strings.ToUpper(plan.Label), "JAKARTA") {
		return true
	}
	if len(plan.Buckets) == 0 {
		return false
	}
	for _, bucket := range plan.Buckets {
		if !strings.Contains(strings.ToUpper(bucket.Code), "JAKARTA") {
			return false
		}
	}
	return true
}

// applyKehadiranRevisi adds the manual period revisi to Total Uang Makan rows
// of the Jakarta section only (and therefore to its section total).
func applyKehadiranRevisi(plan sectionPlan, rows []httpx.H, revisi map[int64]float64) {
	if !sectionIsJakarta(plan) {
		return
	}
	for _, row := range rows {
		empID := int64(num(row["id"]))
		value, ok := revisi[empID]
		if !ok || value == 0 {
			continue
		}
		row["total_uang_makan"] = round2(num(row["total_uang_makan"]) + value)
	}
}

func (h *handler) loadPeriodMemberRevisi(periodID, workBaseID int64) map[int64]float64 {
	out := map[int64]float64{}
	if periodID <= 0 || workBaseID <= 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Revisi     float64 `gorm:"column:revisi"`
	}
	h.d.DB.Raw(`SELECT employee_id, revisi FROM employee_period_members
		WHERE pay_period_id = ? AND work_base_id = ?`, periodID, workBaseID).Scan(&rows)
	for _, row := range rows {
		out[row.EmployeeID] = row.Revisi
	}
	return out
}

func mapAttendanceStatus(status string, isHoliday bool) string {
	status = strings.ToLower(strings.TrimSpace(status))
	switch {
	case (status == "hadir" || status == "lembur") && isHoliday:
		return "L"
	case status == "hadir" || status == "lembur":
		return "H"
	case status == "absent":
		return "A"
	case status == "libur" || status == "off":
		return "Off"
	case status == "skt" || status == "sakit":
		return "S"
	case strings.HasPrefix(status, "c"):
		return "C"
	case status == "imt" || status == "ipa":
		if isHoliday {
			return "L"
		}
		return "H"
	case strings.HasPrefix(status, "i"):
		return "I"
	default:
		return "-"
	}
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

func (h *handler) exportKehadiranReport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan kehadiran")
	if !ok {
		return
	}
	out := h.buildKehadiran(f)
	sections, _ := out["sections"].([]httpx.H)
	if len(sections) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data kehadiran untuk diekspor pada periode & buku ini.")
		return
	}
	dates, _ := out["dates"].([]httpx.H)
	filename := "Laporan_Kehadiran_" + f.WorkBase.Code + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeKehadiranWorkbook(w, sections, dates, f.Period.Name, filename)
}
