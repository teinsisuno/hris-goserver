package dashboard

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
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

	summary := h.attendanceSummary("p.date = ?", date)
	totals := h.attendanceTotals("p.date = ?", date)
	cuti := h.attendanceCutiBreakdown("p.date = ?", date)

	type topRow struct {
		Name     string `gorm:"column:name"`
		Status   string `gorm:"column:status"`
		Overtime int    `gorm:"column:overtime"`
		Late     int    `gorm:"column:late_minutes"`
	}
	var tops []topRow
	h.d.DB.Raw(`SELECT COALESCE(e.name,'-') AS name, p.status, p.overtime, p.late_minutes
		FROM att_prepares p
		LEFT JOIN employees e ON e.id = p.employee_id
		WHERE p.deleted_at IS NULL AND p.date = ? AND p.overtime > 0
		ORDER BY p.overtime DESC LIMIT 5`, date).Scan(&tops)
	topOvertime := make([]httpx.H, 0, len(tops))
	for _, t := range tops {
		topOvertime = append(topOvertime, httpx.H{
			"employee": t.Name, "status": t.Status, "overtime": t.Overtime, "late": t.Late,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"range":          "harian",
		"date":           date,
		"summary":        summary,
		"totals":         totals,
		"cuti_breakdown": cuti,
		"top_overtime":   topOvertime,
		"chart":          attendanceChart(summary),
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

	summary := h.attendanceSummary("p.date BETWEEN ? AND ?", startStr, endStr)
	cuti := h.attendanceCutiBreakdown("p.date BETWEEN ? AND ?", startStr, endStr)

	type dayRow struct {
		Date   string `gorm:"column:date"`
		Total  int    `gorm:"column:total"`
		Hadir  int    `gorm:"column:hadir"`
		Absent int    `gorm:"column:absent"`
		Cuti   int    `gorm:"column:cuti"`
	}
	var days []dayRow
	h.d.DB.Raw(`SELECT DATE_FORMAT(p.date,'%Y-%m-%d') AS date, COUNT(*) AS total,
			SUM(CASE WHEN p.status IN ('hadir','lembur') THEN 1 ELSE 0 END) AS hadir,
			SUM(CASE WHEN p.status = 'absent' THEN 1 ELSE 0 END) AS absent,
			SUM(CASE WHEN p.status NOT IN ('hadir','lembur','absent','libur','off') THEN 1 ELSE 0 END) AS cuti
		FROM att_prepares p
		WHERE p.deleted_at IS NULL AND p.date BETWEEN ? AND ?
		GROUP BY p.date ORDER BY p.date ASC`, startStr, endStr).Scan(&days)
	dayMap := map[string]dayRow{}
	for _, d := range days {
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
		"summary":        summary,
		"daily_trend":    daily,
		"cuti_breakdown": cuti,
		"chart":          attendanceChart(summary),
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

	summary := h.attendanceSummary("p.date BETWEEN ? AND ?", startStr, endStr)
	cuti := h.attendanceCutiBreakdown("p.date BETWEEN ? AND ?", startStr, endStr)

	type monthRow struct {
		YM     string `gorm:"column:ym"`
		Total  int    `gorm:"column:total"`
		Hadir  int    `gorm:"column:hadir"`
		Absent int    `gorm:"column:absent"`
		Cuti   int    `gorm:"column:cuti"`
	}
	var monthly []monthRow
	h.d.DB.Raw(`SELECT DATE_FORMAT(p.date,'%Y-%m') AS ym, COUNT(*) AS total,
			SUM(CASE WHEN p.status IN ('hadir','lembur') THEN 1 ELSE 0 END) AS hadir,
			SUM(CASE WHEN p.status = 'absent' THEN 1 ELSE 0 END) AS absent,
			SUM(CASE WHEN p.status NOT IN ('hadir','lembur','absent','libur','off') THEN 1 ELSE 0 END) AS cuti
		FROM att_prepares p
		WHERE p.deleted_at IS NULL AND p.date BETWEEN ? AND ?
		GROUP BY ym ORDER BY ym ASC`, startStr, endStr).Scan(&monthly)
	monthMap := map[string]monthRow{}
	for _, m := range monthly {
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
		"range":          "semester",
		"start":          startStr,
		"end":            endStr,
		"label":          monthShortID(int(start.Month())) + " " + strconv.Itoa(start.Year()) + " – " +
			monthShortID(int(end.Month())) + " " + strconv.Itoa(end.Year()) + " (6 bln)",
		"summary":        summary,
		"monthly_trend":  trend,
		"cuti_breakdown": cuti,
		"chart":          attendanceChart(summary),
	})
}

func (h *handler) attendanceSummary(condition string, args ...any) statSummary {
	var row struct {
		Total  int `gorm:"column:total"`
		Hadir  int `gorm:"column:hadir"`
		Absent int `gorm:"column:absent"`
		Libur  int `gorm:"column:libur"`
		Off    int `gorm:"column:off"`
		Cuti   int `gorm:"column:cuti"`
	}
	h.d.DB.Raw(`SELECT COUNT(*) AS total,
			SUM(CASE WHEN p.status IN ('hadir','lembur') THEN 1 ELSE 0 END) AS hadir,
			SUM(CASE WHEN p.status = 'absent' THEN 1 ELSE 0 END) AS absent,
			SUM(CASE WHEN p.status = 'libur' THEN 1 ELSE 0 END) AS libur,
			SUM(CASE WHEN p.status = 'off' THEN 1 ELSE 0 END) AS off,
			SUM(CASE WHEN p.status NOT IN ('hadir','lembur','absent','libur','off') THEN 1 ELSE 0 END) AS cuti
		FROM att_prepares p WHERE p.deleted_at IS NULL AND `+condition, args...).Scan(&row)
	return statSummary{Total: row.Total, Hadir: row.Hadir, Absent: row.Absent, Libur: row.Libur, Off: row.Off, Cuti: row.Cuti}
}

func (h *handler) attendanceTotals(condition string, args ...any) httpx.H {
	var row struct {
		Overtime      int64 `gorm:"column:overtime"`
		OvertimeCount int64 `gorm:"column:overtime_count"`
		LM            int64 `gorm:"column:lm"`
		LMCount       int64 `gorm:"column:lm_count"`
		Late          int64 `gorm:"column:late_minutes"`
	}
	h.d.DB.Raw(`SELECT COALESCE(SUM(p.overtime),0) AS overtime,
			COALESCE(SUM(p.overtime_count),0) AS overtime_count,
			COALESCE(SUM(p.lm),0) AS lm,
			COALESCE(SUM(p.lm_count),0) AS lm_count,
			COALESCE(SUM(p.late_minutes),0) AS late_minutes
		FROM att_prepares p WHERE p.deleted_at IS NULL AND `+condition, args...).Scan(&row)
	return httpx.H{
		"overtime_minutes": row.Overtime,
		"overtime_count":   row.OvertimeCount,
		"lm_minutes":       row.LM,
		"lm_count":         row.LMCount,
		"late_minutes":     row.Late,
	}
}

func (h *handler) attendanceCutiBreakdown(condition string, args ...any) []httpx.H {
	type row struct {
		Status string `gorm:"column:status"`
		Jml    int    `gorm:"column:jml"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT p.status, COUNT(*) AS jml FROM att_prepares p
		WHERE p.deleted_at IS NULL AND `+condition+`
		  AND p.status NOT IN ('hadir','lembur','absent','libur','off')
		GROUP BY p.status ORDER BY jml DESC LIMIT 10`, args...).Scan(&rows)
	out := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		out = append(out, httpx.H{"status": r.Status, "label": statusLabel(r.Status), "count": r.Jml})
	}
	return out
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

	type periodRow struct {
		ID          int64  `gorm:"column:id"`
		Name        string `gorm:"column:name"`
		PeriodYear  *int   `gorm:"column:period_year"`
		PeriodMonth *int   `gorm:"column:period_month"`
		StartDate   string `gorm:"column:start_date"`
		EndDate     string `gorm:"column:end_date"`
	}
	var periods []periodRow
	h.d.DB.Raw(`SELECT id, name, period_year, period_month,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date
		FROM pay_periods WHERE deleted_at IS NULL AND start_date <= ?
		ORDER BY start_date DESC, id DESC LIMIT 12`, h.now().Format("2006-01-02")).Scan(&periods)

	if len(periods) == 0 {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"range":   rangeType,
			"periods": []httpx.H{},
			"summary": httpx.H{"total_kotor": 0, "total_bersih": 0, "avg_kotor": 0, "avg_bersih": 0, "count": 0},
			"chart":   []httpx.H{},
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

	type sumRow struct {
		PayPeriodID  int64   `gorm:"column:pay_period_id"`
		Jml          int     `gorm:"column:jml"`
		TotalKotor   float64 `gorm:"column:total_kotor"`
		TotalBersih  float64 `gorm:"column:total_bersih"`
		TotalLembur  float64 `gorm:"column:total_lembur"`
		TotalPph     float64 `gorm:"column:total_pph"`
		TotalBpjs    float64 `gorm:"column:total_bpjs"`
		TotalCashbon float64 `gorm:"column:total_cashbon"`
	}
	var sums []sumRow
	h.d.DB.Raw(`SELECT pay_period_id, COUNT(*) AS jml,
			COALESCE(SUM(gaji_kotor),0) AS total_kotor,
			COALESCE(SUM(gaji_bersih),0) AS total_bersih,
			COALESCE(SUM(upah_lembur),0) AS total_lembur,
			COALESCE(SUM(pph),0) AS total_pph,
			COALESCE(SUM(bpjs_tk+bpjs_ks+bpjs_pen),0) AS total_bpjs,
			COALESCE(SUM(cashbon),0) AS total_cashbon
		FROM pay_records WHERE deleted_at IS NULL AND pay_period_id IN ?
		GROUP BY pay_period_id`, ids).Scan(&sums)
	sumMap := map[int64]sumRow{}
	for _, s := range sums {
		sumMap[s.PayPeriodID] = s
	}

	chart := make([]httpx.H, 0, len(periods))
	totalKotor, totalBersih, totalCount := 0.0, 0.0, 0
	for _, p := range periods {
		s := sumMap[p.ID]
		label := p.Name
		if p.PeriodYear != nil && p.PeriodMonth != nil {
			label = monthShortID(*p.PeriodMonth) + " " + twoDigit((*p.PeriodYear)%100)
		} else if p.StartDate != "" {
			if t, err := time.Parse("2006-01-02", p.StartDate); err == nil {
				label = monthShortID(int(t.Month())) + " " + twoDigit(t.Year()%100)
			}
		}
		totalKotor += s.TotalKotor
		totalBersih += s.TotalBersih
		totalCount += s.Jml
		chart = append(chart, httpx.H{
			"period_id":     p.ID,
			"period_name":   p.Name,
			"label":         label,
			"start_date":    p.StartDate,
			"end_date":      p.EndDate,
			"count":         s.Jml,
			"total_kotor":   s.TotalKotor,
			"total_bersih":  s.TotalBersih,
			"total_lembur":  s.TotalLembur,
			"total_pph":     s.TotalPph,
			"total_bpjs":    s.TotalBpjs,
			"total_cashbon": s.TotalCashbon,
		})
	}

	avgKotor, avgBersih := 0.0, 0.0
	if len(chart) > 0 {
		avgKotor = totalKotor / float64(len(chart))
		avgBersih = totalBersih / float64(len(chart))
	}

	bpjsTotal, pphTotal, cashbonTotal := 0.0, 0.0, 0.0
	for _, s := range sumMap {
		bpjsTotal += s.TotalBpjs
		pphTotal += s.TotalPph
		cashbonTotal += s.TotalCashbon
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
	type monthRow struct {
		Year  int `gorm:"column:y"`
		Month int `gorm:"column:m"`
		Jml   int `gorm:"column:jml"`
	}
	var monthsRaw []monthRow
	h.d.DB.Raw(`SELECT pp.period_year AS y, pp.period_month AS m, COUNT(*) AS jml
		FROM pay_records pr
		JOIN pay_periods pp ON pp.id = pr.pay_period_id
		WHERE pr.deleted_at IS NULL AND pp.deleted_at IS NULL
		  AND pp.period_year IS NOT NULL AND pp.period_month IS NOT NULL
		GROUP BY pp.period_year, pp.period_month
		ORDER BY pp.period_year DESC, pp.period_month DESC`).Scan(&monthsRaw)

	months := make([]httpx.H, 0, len(monthsRaw))
	for _, m := range monthsRaw {
		months = append(months, httpx.H{
			"ym":    strconv.Itoa(m.Year) + "-" + twoDigit(m.Month),
			"label": monthNameID(time.Month(m.Month)) + " " + strconv.Itoa(m.Year),
			"count": m.Jml,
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

	var periodIDs []int64
	h.d.DB.Raw(`SELECT id FROM pay_periods WHERE deleted_at IS NULL
		AND period_year = ? AND period_month = ?`, year, month).Scan(&periodIDs)

	monthLabel := monthNameID(time.Month(month)) + " " + strconv.Itoa(year)
	if len(periodIDs) == 0 {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"months": months, "month": monthStr, "month_label": monthLabel,
			"total": 0, "data": []httpx.H{},
		})
		return
	}

	type positionRow struct {
		PositionID *int64  `gorm:"column:position_id"`
		Position   string  `gorm:"column:position"`
		Jml        int     `gorm:"column:jml"`
		Gaji       float64 `gorm:"column:gaji"`
	}
	var rows []positionRow
	h.d.DB.Raw(`SELECT p.id AS position_id, COALESCE(p.name,'Tanpa Jabatan') AS position,
			COUNT(*) AS jml, COALESCE(SUM(pr.gaji_kotor),0) AS gaji
		FROM pay_records pr
		LEFT JOIN employee_work_histories wh ON wh.id = (
			SELECT wh2.id FROM employee_work_histories wh2
			WHERE wh2.employee_id = pr.employee_id AND wh2.deleted_at IS NULL
			ORDER BY wh2.start_date DESC, wh2.id DESC LIMIT 1)
		LEFT JOIN positions p ON p.id = wh.position_id
		WHERE pr.deleted_at IS NULL AND pr.pay_period_id IN ?
		GROUP BY p.id, position
		ORDER BY gaji DESC`, periodIDs).Scan(&rows)

	data := make([]httpx.H, 0, len(rows))
	total := 0.0
	for _, row := range rows {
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
