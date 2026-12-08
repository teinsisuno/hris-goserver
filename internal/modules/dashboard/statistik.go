package dashboard

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
	attendancemodule "hris/internal/modules/attendance"
	employeesmodule "hris/internal/modules/employees"
	payrollread "hris/internal/modules/payroll/readservice"
)

// ───────────────────────── kehadiran ─────────────────────────

func monthNameID(m time.Month) string {
	names := []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	if m < 1 || m > 12 {
		return ""
	}
	return names[m-1]
}

type statSummary struct {
	Total  int
	Hadir  int
	Absent int
	Libur  int
	Off    int
	Cuti   int
}

func (h *handler) statistikKehadiran(w http.ResponseWriter, r *http.Request) {
	rangeType := r.URL.Query().Get("range")
	if rangeType != "harian" && rangeType != "bulanan" && rangeType != "semester" {
		rangeType = "harian"
	}
	switch rangeType {
	case "bulanan":
		h.kehadiranBulanan(w, r)
	case "semester":
		h.kehadiranSemester(w, r)
	default:
		h.kehadiranHarian(w, r)
	}
}

func (h *handler) kehadiranHarian(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	if date == "" {
		date = h.now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		date = h.now().Format("2006-01-02")
	}

	summary, _ := attendancemodule.NewReadService(h.d.DB).SummaryRange(date, date)
	totals, _ := attendancemodule.NewReadService(h.d.DB).TotalsRange(date, date)
	cutiRecords, _ := attendancemodule.NewReadService(h.d.DB).StatusBreakdown(date, date)
	cuti := make([]httpx.H, 0, len(cutiRecords))
	for _, c := range cutiRecords {
		cuti = append(cuti, httpx.H{"status": c.Status, "label": statusLabel(c.Status), "count": c.Count})
	}

	tops, _ := attendancemodule.NewReadService(h.d.DB).TopOvertime(date, 5)
	topIDs := make([]int64, 0, len(tops))
	for _, t := range tops {
		topIDs = append(topIDs, t.EmployeeID)
	}
	names := map[int64]string{}
	if refs, err := employeesmodule.NewReadService(h.d.DB).EmployeesByIDs(topIDs); err == nil {
		for _, r := range refs {
			names[r.ID] = r.Name
		}
	}
	topOvertime := make([]httpx.H, 0, len(tops))
	for _, t := range tops {
		name := names[t.EmployeeID]
		if name == "" {
			name = "-"
		}
		topOvertime = append(topOvertime, httpx.H{
			"employee": name, "status": t.Status, "overtime": t.Overtime, "late": t.Late,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"range":          "harian",
		"date":           date,
		"summary":        toStatSummary(summary),
		"totals":         toTotalsPayload(totals),
		"cuti_breakdown": cuti,
		"top_overtime":   topOvertime,
		"chart":          attendanceChart(toStatSummary(summary)),
	})
}

func (h *handler) kehadiranBulanan(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("month")
	if raw == "" {
		raw = r.URL.Query().Get("date")
	}
	now := h.now()
	year, month := now.Year(), int(now.Month())
	if t, err := time.Parse("2006-01", raw); err == nil {
		year, month = t.Year(), int(t.Month())
	} else if t, err := time.Parse("2006-01-02", raw); err == nil {
		year, month = t.Year(), int(t.Month())
	}

	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	startStr, endStr := start.Format("2006-01-02"), end.Format("2006-01-02")

	summary, _ := attendancemodule.NewReadService(h.d.DB).SummaryRange(startStr, endStr)
	cutiRecords, _ := attendancemodule.NewReadService(h.d.DB).StatusBreakdown(startStr, endStr)
	cuti := make([]httpx.H, 0, len(cutiRecords))
	for _, c := range cutiRecords {
		cuti = append(cuti, httpx.H{"status": c.Status, "label": statusLabel(c.Status), "count": c.Count})
	}

	dayRows, _ := attendancemodule.NewReadService(h.d.DB).DailyTrend(startStr, endStr)
	dayMap := map[string]attendancemodule.DayTrend{}
	for _, d := range dayRows {
		dayMap[d.Date] = d
	}

	daily := make([]httpx.H, 0, end.Day())
	for d := 1; d <= end.Day(); d++ {
		dt := time.Date(year, time.Month(month), d, 0, 0, 0, 0, time.UTC)
		key := dt.Format("2006-01-02")
		row := dayMap[key]
		daily = append(daily, httpx.H{
			"date": key, "label": dt.Format("02"),
			"total": row.Total, "hadir": row.Hadir, "absent": row.Absent, "cuti": row.Cuti,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"range":          "bulanan",
		"month":          start.Format("2006-01"),
		"month_label":    monthNameID(start.Month()) + " " + strconv.Itoa(year),
		"summary":        toStatSummary(summary),
		"daily_trend":    daily,
		"cuti_breakdown": cuti,
		"chart":          attendanceChart(toStatSummary(summary)),
	})
}

func (h *handler) kehadiranSemester(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("month")
	if raw == "" {
		raw = r.URL.Query().Get("date")
	}
	now := h.now()
	anchor := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if t, err := time.Parse("2006-01", raw); err == nil {
		anchor = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	} else if t, err := time.Parse("2006-01-02", raw); err == nil {
		anchor = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	start := anchor.AddDate(0, -5, 0)
	end := anchor.AddDate(0, 1, -1)
	startStr, endStr := start.Format("2006-01-02"), end.Format("2006-01-02")

	summary, _ := attendancemodule.NewReadService(h.d.DB).SummaryRange(startStr, endStr)
	cutiRecords, _ := attendancemodule.NewReadService(h.d.DB).StatusBreakdown(startStr, endStr)
	cuti := make([]httpx.H, 0, len(cutiRecords))
	for _, c := range cutiRecords {
		cuti = append(cuti, httpx.H{"status": c.Status, "label": statusLabel(c.Status), "count": c.Count})
	}

	monthRows, _ := attendancemodule.NewReadService(h.d.DB).MonthlyTrend(startStr, endStr)
	monthMap := map[string]attendancemodule.MonthTrend{}
	for _, m := range monthRows {
		monthMap[m.YM] = m
	}

	trend := []httpx.H{}
	for cursor := start; !cursor.After(end); cursor = cursor.AddDate(0, 1, 0) {
		key := cursor.Format("2006-01")
		row := monthMap[key]
		trend = append(trend, httpx.H{
			"ym": key, "label": monthShortID(int(cursor.Month())) + " " + twoDigit(cursor.Year()%100),
			"total": row.Total, "hadir": row.Hadir, "absent": row.Absent, "cuti": row.Cuti,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"range": "semester",
		"start": startStr,
		"end":   endStr,
		"label": monthShortID(int(start.Month())) + " " + strconv.Itoa(start.Year()) + " – " +
			monthShortID(int(end.Month())) + " " + strconv.Itoa(end.Year()) + " (6 bln)",
		"summary":        toStatSummary(summary),
		"monthly_trend":  trend,
		"cuti_breakdown": cuti,
		"chart":          attendanceChart(toStatSummary(summary)),
	})
}

func toStatSummary(s attendancemodule.Summary) statSummary {
	return statSummary{Total: s.Total, Hadir: s.Hadir, Absent: s.Absent, Libur: s.Libur, Off: s.Off, Cuti: s.Cuti}
}

func toTotalsPayload(t attendancemodule.Totals) httpx.H {
	return httpx.H{
		"overtime_minutes": t.Overtime,
		"overtime_count":   t.OvertimeCount,
		"lm_minutes":       t.LM,
		"lm_count":         t.LMCount,
		"late_minutes":     t.LateMinutes,
	}
}

func statusLabel(status string) string {
	switch status {
	case "hadir":
		return "Hadir"
	case "absent":
		return "Absen"
	case "libur":
		return "Libur"
	case "off":
		return "Off"
	default:
		return strings.ToUpper(status)
	}
}

func attendanceChart(s statSummary) []httpx.H {
	return []httpx.H{
		{"label": "Hadir", "value": s.Hadir, "color": "#10b981"},
		{"label": "Absent", "value": s.Absent, "color": "#ef4444"},
		{"label": "Cuti", "value": s.Cuti, "color": "#3b82f6"},
		{"label": "Libur", "value": s.Libur, "color": "#9ca3af"},
		{"label": "Off", "value": s.Off, "color": "#6b7280"},
	}
}

// ───────────────────────── payroll ─────────────────────────

func (h *handler) statistikPayroll(w http.ResponseWriter, r *http.Request) {
	rangeType := r.URL.Query().Get("range")
	if rangeType != "bulanan" && rangeType != "semester" {
		rangeType = "bulanan"
	}

	today := h.now().Format("2006-01-02")
	allPeriods, _ := payrollread.NewReadService(h.d.DB).Periods()
	periods := make([]payrollread.Period, 0, 12)
	for _, p := range allPeriods {
		if p.StartDate != "" && p.StartDate > today {
			continue
		}
		periods = append(periods, p)
		if len(periods) == 12 {
			break
		}
	}

	if len(periods) == 0 {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"range":     rangeType,
			"periods":   []httpx.H{},
			"summary":   httpx.H{"total_kotor": 0, "total_bersih": 0, "avg_kotor": 0, "avg_bersih": 0, "count": 0},
			"chart":     []httpx.H{},
			"breakdown": []httpx.H{},
		})
		return
	}

	// keep the newest 6, chronological ascending
	if len(periods) > 6 {
		periods = periods[:6]
	}
	for i, j := 0, len(periods)-1; i < j; i, j = i+1, j-1 {
		periods[i], periods[j] = periods[j], periods[i]
	}
	ids := make([]int64, 0, len(periods))
	for _, p := range periods {
		ids = append(ids, p.ID)
	}

	sumMap, _ := payrollread.NewReadService(h.d.DB).TotalsByPeriods(ids)

	chart := make([]httpx.H, 0, len(periods))
	totalKotor, totalBersih, totalCount := 0.0, 0.0, 0
	for _, p := range periods {
		s := sumMap[p.ID]
		label := p.Name
		if p.Year != 0 && p.Month != 0 {
			label = monthShortID(p.Month) + " " + twoDigit(p.Year%100)
		} else if p.StartDate != "" {
			if t, err := time.Parse("2006-01-02", p.StartDate); err == nil {
				label = monthShortID(int(t.Month())) + " " + twoDigit(t.Year()%100)
			}
		}
		totalKotor += s.Kotor
		totalBersih += s.Bersih
		totalCount += s.Count
		chart = append(chart, httpx.H{
			"period_id":     p.ID,
			"period_name":   p.Name,
			"label":         label,
			"start_date":    p.StartDate,
			"end_date":      p.EndDate,
			"count":         s.Count,
			"total_kotor":   s.Kotor,
			"total_bersih":  s.Bersih,
			"total_lembur":  s.Lembur,
			"total_pph":     s.PPh,
			"total_bpjs":    s.Bpjs,
			"total_cashbon": s.Cashbon,
		})
	}

	avgKotor, avgBersih := 0.0, 0.0
	if len(chart) > 0 {
		avgKotor = totalKotor / float64(len(chart))
		avgBersih = totalBersih / float64(len(chart))
	}

	bpjsTotal, pphTotal, cashbonTotal := 0.0, 0.0, 0.0
	for _, s := range sumMap {
		bpjsTotal += s.Bpjs
		pphTotal += s.PPh
		cashbonTotal += s.Cashbon
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"range":   rangeType,
		"periods": chart,
		"summary": httpx.H{
			"total_kotor":  totalKotor,
			"total_bersih": totalBersih,
			"avg_kotor":    avgKotor,
			"avg_bersih":   avgBersih,
			"count":        totalCount,
			"period_count": len(chart),
		},
		"chart": chart,
		"breakdown": []httpx.H{
			{"label": "Gaji Bersih", "value": totalBersih, "color": "#10b981"},
			{"label": "BPJS", "value": bpjsTotal, "color": "#3b82f6"},
			{"label": "PPh 21", "value": pphTotal, "color": "#f59e0b"},
			{"label": "Kasbon", "value": cashbonTotal, "color": "#ef4444"},
		},
	})
}

// ───────────────────────── komposisi ─────────────────────────

func (h *handler) statistikKomposisi(w http.ResponseWriter, r *http.Request) {
	monthsRaw, _ := payrollread.NewReadService(h.d.DB).RecordMonths()

	months := make([]httpx.H, 0, len(monthsRaw))
	for _, m := range monthsRaw {
		months = append(months, httpx.H{
			"ym":    strconv.Itoa(m.Year) + "-" + twoDigit(m.Month),
			"label": monthNameID(time.Month(m.Month)) + " " + strconv.Itoa(m.Year),
			"count": m.Count,
		})
	}

	defaultMonth := h.now().Format("2006-01")
	if len(months) > 0 {
		defaultMonth, _ = months[0]["ym"].(string)
	}
	monthStr := r.URL.Query().Get("month")
	if monthStr == "" {
		monthStr = defaultMonth
	}
	year, month := h.now().Year(), int(h.now().Month())
	if parts := strings.Split(monthStr, "-"); len(parts) == 2 {
		if y, err := strconv.Atoi(parts[0]); err == nil {
			year = y
		}
		if m, err := strconv.Atoi(parts[1]); err == nil && m >= 1 && m <= 12 {
			month = m
		}
	}

	periodIDs := []int64{}
	if allPeriods, err := payrollread.NewReadService(h.d.DB).Periods(); err == nil {
		for _, p := range allPeriods {
			if p.Year == year && p.Month == month {
				periodIDs = append(periodIDs, p.ID)
			}
		}
	}

	monthLabel := monthNameID(time.Month(month)) + " " + strconv.Itoa(year)
	if len(periodIDs) == 0 {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"months": months, "month": monthStr, "month_label": monthLabel,
			"total": 0, "data": []httpx.H{},
		})
		return
	}

	totals, _ := payrollread.NewReadService(h.d.DB).EmployeeTotals(periodIDs)
	ids := make([]int64, 0, len(totals))
	for _, t := range totals {
		ids = append(ids, t.EmployeeID)
	}
	positions, _ := employeesmodule.NewReadService(h.d.DB).LatestPositions(ids)

	type positionAgg struct {
		PositionID *int64
		Position   string
		Jml        int
		Gaji       float64
	}
	aggByPosition := map[string]*positionAgg{}
	order := []string{}
	for _, t := range totals {
		ref := positions[t.EmployeeID]
		key := ref.Position
		if key == "" {
			key = "Tanpa Jabatan"
		}
		agg := aggByPosition[key]
		if agg == nil {
			agg = &positionAgg{PositionID: ref.PositionID, Position: key}
			aggByPosition[key] = agg
			order = append(order, key)
		}
		agg.Jml++
		agg.Gaji += t.Kotor
	}
	sort.SliceStable(order, func(i, j int) bool {
		return aggByPosition[order[i]].Gaji > aggByPosition[order[j]].Gaji
	})

	data := make([]httpx.H, 0, len(order))
	total := 0.0
	for _, key := range order {
		row := aggByPosition[key]
		var positionID any
		if row.PositionID != nil {
			positionID = *row.PositionID
		}
		data = append(data, httpx.H{
			"position_id": positionID,
			"position":    row.Position,
			"gaji":        row.Gaji,
			"count":       row.Jml,
		})
		total += row.Gaji
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"months":      months,
		"month":       monthStr,
		"month_label": monthLabel,
		"total":       total,
		"data":        data,
	})
}
