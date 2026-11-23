package dashboard

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
	"hris/internal/httpx"
)

// Mount registers the admin dashboard. The Supervisor dashboard lives in a
// separate engine (permission "view supervisor dashboard") and is not owned by
// this package.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{d: d}

	r.Route("/api/v1/dashboard", func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.With(auth.RequirePermission("view admin dashboard")).Get("/", h.index)
	})

	r.Route("/api/v1/statistik", func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.With(auth.RequirePermission("view reports")).Get("/kehadiran", h.statistikKehadiran)
		r.With(auth.RequirePermission("view payroll reports")).Get("/payroll", h.statistikPayroll)
		r.With(auth.RequirePermission("view payroll reports")).Get("/payroll/komposisi", h.statistikKomposisi)
	})
}

type handler struct {
	d *core.Deps
}

func (h *handler) now() time.Time {
	loc, err := time.LoadLocation(h.d.Cfg.Timezone)
	if err != nil {
		loc = time.Local
	}
	return time.Now().In(loc)
}

func (h *handler) index(w http.ResponseWriter, r *http.Request) {
	now := h.now()
	today := now.Format("2006-01-02")

	stats := httpx.H{
		"totalKaryawan":    h.count("SELECT COUNT(*) FROM employees WHERE is_active = 1 AND deleted_at IS NULL"),
		"cutiPeriodeIni":   h.leaveCountThisMonth("CT", now),
		"izinPeriodeIni":   h.leaveCountThisMonth("IZN", now),
		"totalPayroll":     "",
		"totalPayrollMode": "on_record",
	}

	total, mode := h.totalPayroll(today, now)
	stats["totalPayroll"] = formatRupiah(total)
	stats["totalPayrollMode"] = mode

	httpx.JSON(w, http.StatusOK, httpx.H{
		"stats":             stats,
		"pendingLeaves":     h.pendingLeaves(),
		"contractsExpiring": h.contractsExpiring(today, now),
		"recentAuditLogs":   h.recentAuditLogs(),
		"birthdays":         h.birthdays(now),
		"payrollChart":      h.payrollChart(today),
	})
}

func (h *handler) count(query string, args ...any) int {
	var n int
	h.d.DB.Raw(query, args...).Scan(&n)
	return n
}

func (h *handler) leaveCountThisMonth(code string, now time.Time) int {
	var n int
	h.d.DB.Raw(`SELECT COUNT(*) FROM leave_requests lr
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lt.code = ? AND lr.deleted_at IS NULL
		  AND YEAR(lr.end_date) = ? AND MONTH(lr.end_date) = ?`,
		code, now.Year(), int(now.Month())).Scan(&n)
	return n
}

func (h *handler) pendingLeaves() []httpx.H {
	type row struct {
		ID           int64   `gorm:"column:id"`
		EmployeeName string  `gorm:"column:employee_name"`
		Department   string  `gorm:"column:department"`
		LeaveType    string  `gorm:"column:leave_type"`
		StartDate    *string `gorm:"column:start_date"`
		EndDate      *string `gorm:"column:end_date"`
		Days         float64 `gorm:"column:days"`
		Status       string  `gorm:"column:status"`
		CreatedAt    *string `gorm:"column:created_at"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT lr.id, COALESCE(e.name,'-') AS employee_name,
			COALESCE(d.name,'-') AS department, COALESCE(lt.name,'-') AS leave_type,
			DATE_FORMAT(lr.start_date,'%d %b %Y') AS start_date,
			DATE_FORMAT(lr.end_date,'%d %b %Y') AS end_date,
			lr.days_requested AS days, lr.status,
			DATE_FORMAT(lr.created_at,'%d %b %Y %H:%i') AS created_at
		FROM leave_requests lr
		JOIN employees e ON e.id = lr.employee_id
		LEFT JOIN employee_work_histories wh ON wh.id = (
			SELECT wh2.id FROM employee_work_histories wh2
			WHERE wh2.employee_id = e.id AND wh2.deleted_at IS NULL
			ORDER BY wh2.start_date DESC, wh2.id DESC LIMIT 1)
		LEFT JOIN departments d ON d.id = wh.department_id
		LEFT JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.status = 'pending' AND lr.deleted_at IS NULL
		ORDER BY lr.created_at DESC, lr.id DESC LIMIT 10`).Scan(&rows)

	out := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		out = append(out, httpx.H{
			"id":            r.ID,
			"employee_name": r.EmployeeName,
			"department":    r.Department,
			"leave_type":    r.LeaveType,
			"start_date":    r.StartDate,
			"end_date":      r.EndDate,
			"days":          r.Days,
			"status":        r.Status,
			"created_at":    r.CreatedAt,
		})
	}
	return out
}

func (h *handler) contractsExpiring(today string, now time.Time) []httpx.H {
	limit := now.AddDate(0, 0, 30).Format("2006-01-02")

	labels := map[string]string{}
	var cons []struct {
		Code  string `gorm:"column:kode"`
		Label string `gorm:"column:label"`
	}
	h.d.DB.Raw("SELECT kode, label FROM konstanta WHERE grup = 'contract_type'").Scan(&cons)
	for _, c := range cons {
		labels[c.Code] = c.Label
	}

	type row struct {
		ID           int64  `gorm:"column:id"`
		EmployeeName string `gorm:"column:employee_name"`
		Department   string `gorm:"column:department"`
		ContractType string `gorm:"column:contract_type"`
		EndDate      string `gorm:"column:end_date"`
		EndDateRaw   string `gorm:"column:end_date_raw"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT c.id, COALESCE(e.name,'-') AS employee_name,
			COALESCE(d.name,'-') AS department, c.contract_type,
			DATE_FORMAT(c.end_date,'%d %b %Y') AS end_date,
			DATE_FORMAT(c.end_date,'%Y-%m-%d') AS end_date_raw
		FROM employee_contracts c
		JOIN employees e ON e.id = c.employee_id
		LEFT JOIN employee_work_histories wh ON wh.id = c.work_history_id
		LEFT JOIN departments d ON d.id = wh.department_id
		WHERE c.deleted_at IS NULL AND c.is_latest = 1 AND c.end_date IS NOT NULL
		  AND c.end_date >= ? AND c.end_date <= ?
		ORDER BY c.end_date ASC, c.id ASC LIMIT 10`, today, limit).Scan(&rows)

	out := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		label := labels[r.ContractType]
		if label == "" {
			label = r.ContractType
		}
		daysLeft := 0
		if d, err := time.Parse("2006-01-02", r.EndDateRaw); err == nil {
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			daysLeft = int(math.Round(d.Sub(today).Hours() / 24))
		}
		out = append(out, httpx.H{
			"id":            r.ID,
			"employee_name": r.EmployeeName,
			"department":    r.Department,
			"contract_type": label,
			"end_date":      r.EndDate,
			"days_left":     daysLeft,
		})
	}
	return out
}

func (h *handler) recentAuditLogs() []httpx.H {
	type row struct {
		ID        int64   `gorm:"column:id"`
		UserName  string  `gorm:"column:user_name"`
		Action    string  `gorm:"column:action"`
		Module    *string `gorm:"column:module"`
		ModelType *string `gorm:"column:model_type"`
		CreatedAt *string `gorm:"column:created_at"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT a.id, COALESCE(u.name,'System') AS user_name, a.action,
			a.module, a.model_type,
			DATE_FORMAT(a.created_at,'%d %b %Y %H:%i') AS created_at
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.user_id
		ORDER BY a.created_at DESC, a.id DESC LIMIT 15`).Scan(&rows)

	out := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		var model any
		if r.ModelType != nil && *r.ModelType != "" {
			parts := strings.Split(*r.ModelType, `\`)
			model = parts[len(parts)-1]
		}
		out = append(out, httpx.H{
			"id":         r.ID,
			"user_name":  r.UserName,
			"action":     r.Action,
			"module":     r.Module,
			"model_type": model,
			"created_at": r.CreatedAt,
		})
	}
	return out
}

func (h *handler) birthdays(now time.Time) []httpx.H {
	type row struct {
		ID         int64   `gorm:"column:id"`
		Name       string  `gorm:"column:name"`
		Department string  `gorm:"column:department"`
		DOB        *string `gorm:"column:dob"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT e.id, e.name, COALESCE(d.name,'-') AS department,
			DATE_FORMAT(p.date_of_birth,'%d %b') AS dob
		FROM employees e
		JOIN employee_profiles p ON p.employee_id = e.id AND p.deleted_at IS NULL
		LEFT JOIN employee_work_histories wh ON wh.id = (
			SELECT wh2.id FROM employee_work_histories wh2
			WHERE wh2.employee_id = e.id AND wh2.deleted_at IS NULL
			ORDER BY wh2.start_date DESC, wh2.id DESC LIMIT 1)
		LEFT JOIN departments d ON d.id = wh.department_id
		WHERE e.is_active = 1 AND e.deleted_at IS NULL AND MONTH(p.date_of_birth) = ?
		ORDER BY DAY(p.date_of_birth) ASC, e.name ASC`, int(now.Month())).Scan(&rows)

	out := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		out = append(out, httpx.H{
			"id":         r.ID,
			"name":       r.Name,
			"department": r.Department,
			"dob":        r.DOB,
		})
	}
	return out
}

func (h *handler) payrollChart(today string) []httpx.H {
	type period struct {
		ID          int64  `gorm:"column:id"`
		Name        string `gorm:"column:name"`
		PeriodYear  *int   `gorm:"column:period_year"`
		PeriodMonth *int   `gorm:"column:period_month"`
		StartDate   string `gorm:"column:start_date"`
	}
	var periods []period
	h.d.DB.Raw(`SELECT id, name, period_year, period_month,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date
		FROM pay_periods
		WHERE deleted_at IS NULL AND start_date <= ?
		ORDER BY start_date DESC, id DESC LIMIT 6`, today).Scan(&periods)

	ids := make([]int64, 0, len(periods))
	for _, p := range periods {
		ids = append(ids, p.ID)
	}

	type sum struct {
		PayPeriodID int64   `gorm:"column:pay_period_id"`
		Jml         int     `gorm:"column:jml"`
		TotalKotor  float64 `gorm:"column:total_kotor"`
		TotalBersih float64 `gorm:"column:total_bersih"`
	}
	sums := map[int64]sum{}
	if len(ids) > 0 {
		var rows []sum
		h.d.DB.Raw(`SELECT pay_period_id, COUNT(*) AS jml,
				COALESCE(SUM(gaji_kotor),0) AS total_kotor,
				COALESCE(SUM(gaji_bersih),0) AS total_bersih
			FROM pay_records
			WHERE deleted_at IS NULL AND pay_period_id IN ?
			GROUP BY pay_period_id`, ids).Scan(&rows)
		for _, s := range rows {
			sums[s.PayPeriodID] = s
		}
	}

	// chronological ascending, like the old controller
	for i, j := 0, len(periods)-1; i < j; i, j = i+1, j-1 {
		periods[i], periods[j] = periods[j], periods[i]
	}

	out := make([]httpx.H, 0, len(periods))
	for _, p := range periods {
		s := sums[p.ID]
		label := p.Name
		if p.PeriodYear != nil && p.PeriodMonth != nil {
			label = monthShortID(*p.PeriodMonth) + " " + twoDigit((*p.PeriodYear)%100)
		} else if p.StartDate != "" {
			if t, err := time.Parse("2006-01-02", p.StartDate); err == nil {
				label = monthShortID(int(t.Month())) + " " + twoDigit(t.Year()%100)
			}
		}
		out = append(out, httpx.H{
			"period_id":    p.ID,
			"period_name":  p.Name,
			"label":        label,
			"total_kotor":  s.TotalKotor,
			"total_bersih": s.TotalBersih,
			"count":        s.Jml,
		})
	}
	return out
}

func monthShortID(m int) string {
	names := []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	if m < 1 || m > 12 {
		return ""
	}
	return names[m-1]
}

func twoDigit(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// totalPayroll mirrors the Gaji Karyawan dashboard figure:
// running period that has not ended => on-the-fly estimate; otherwise the saved
// pay_records. When a period has been finalized early we prefer its saved
// records so the card never contradicts the payroll page.
func (h *handler) totalPayroll(today string, now time.Time) (int64, string) {
	type period struct {
		ID        int64  `gorm:"column:id"`
		StartDate string `gorm:"column:start_date"`
		EndDate   string `gorm:"column:end_date"`
		Year      *int   `gorm:"column:period_year"`
		Month     *int   `gorm:"column:period_month"`
	}
	var p period
	err := h.d.DB.Raw(`SELECT id,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
			period_year, period_month
		FROM pay_periods WHERE deleted_at IS NULL AND start_date <= ? AND end_date >= ?
		ORDER BY start_date DESC LIMIT 1`, today, today).Take(&p).Error

	if err != nil {
		// fallback: active period
		err = h.d.DB.Raw(`SELECT id,
				DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
				DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
				period_year, period_month
			FROM pay_periods WHERE deleted_at IS NULL AND status = 'active'
			ORDER BY start_date DESC LIMIT 1`).Take(&p).Error
	}
	if err != nil {
		return 0, "on_record"
	}

	var saved float64
	h.d.DB.Raw(`SELECT COALESCE(SUM(gaji_kotor),0) FROM pay_records
		WHERE deleted_at IS NULL AND pay_period_id = ?`, p.ID).Scan(&saved)

	// Mirrors the old controller: a running period is an on-the-fly estimate;
	// only a period whose end_date has passed reads pay_records.
	if p.EndDate < today {
		return int64(math.Round(saved)), "on_record"
	}

	return h.estimatePayroll(p.ID, p.StartDate, today, p.Year, p.Month), "on_the_fly"
}

func (h *handler) estimatePayroll(periodID int64, start, today string, year, month *int) int64 {
	var memberIDs []int64
	h.d.DB.Raw(`SELECT employee_id FROM employee_period_members WHERE pay_period_id = ?`, periodID).Scan(&memberIDs)
	if len(memberIDs) == 0 {
		return 0
	}

	// Groups placed in a payroll section participate; unplaced groups do not.
	included := h.includedGroupCodes()
	groupByEmployee := h.groupCodesByEmployee(memberIDs)
	participants := make([]int64, 0, len(memberIDs))
	for _, id := range memberIDs {
		if len(included) == 0 {
			participants = append(participants, id)
			continue
		}
		for _, code := range groupByEmployee[id] {
			if included[code] {
				participants = append(participants, id)
				break
			}
		}
	}
	if len(participants) == 0 {
		return 0
	}

	type sal struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		GajiPokok  float64 `gorm:"column:gaji_pokok"`
		Tunjangan  float64 `gorm:"column:tunjangan"`
		TJMK       float64 `gorm:"column:tunjangan_masa_kerja"`
		Premi      float64 `gorm:"column:premi"`
	}
	salaries := map[int64]sal{}
	var salRows []sal
	h.d.DB.Raw(`SELECT employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, premi
		FROM employee_salaries s
		WHERE s.deleted_at IS NULL AND s.employee_id IN ?
		  AND s.effective_date = (
			SELECT MAX(s2.effective_date) FROM employee_salaries s2
			WHERE s2.employee_id = s.employee_id AND s2.deleted_at IS NULL
			  AND s2.effective_date <= ?)`, participants, today).Scan(&salRows)
	for _, s := range salRows {
		salaries[s.EmployeeID] = s
	}

	type att struct {
		EmployeeID  int64 `gorm:"column:employee_id"`
		HariKerja   int   `gorm:"column:hari_kerja"`
		LMCount     int   `gorm:"column:lm_count"`
		OvertimeCnt int   `gorm:"column:overtime_count"`
	}
	var attRows []att
	h.d.DB.Raw(`SELECT p.employee_id,
			SUM(CASE WHEN DAYOFWEEK(p.date) <> 1 AND p.status <> 'absent'
				AND NOT EXISTS (SELECT 1 FROM sch_holidays hh WHERE hh.date = p.date AND hh.deleted_at IS NULL)
				THEN 1 ELSE 0 END) AS hari_kerja,
			COALESCE(SUM(p.lm_count),0) AS lm_count,
			COALESCE(SUM(p.overtime_count),0) AS overtime_count
		FROM att_prepares p
		WHERE p.deleted_at IS NULL AND p.employee_id IN ?
		  AND p.date BETWEEN ? AND ?
		GROUP BY p.employee_id`, participants, start, today).Scan(&attRows)
	attMap := map[int64]att{}
	for _, a := range attRows {
		attMap[a.EmployeeID] = a
	}

	zeroGroups := map[string]bool{"ALL IN": true, "AUTO SPV": true}
	lmOnly := map[string]bool{"DRIVER": true}
	const fixedDays = 25.0

	var total float64
	for _, id := range participants {
		s := salaries[id]
		if s.GajiPokok <= 0 {
			continue
		}
		a := attMap[id]
		gaji := s.GajiPokok / fixedDays * float64(a.HariKerja)
		premiHadir := s.Premi / fixedDays * float64(a.HariKerja)

		minutes := a.LMCount + a.OvertimeCnt
		isZero := false
		isLM := false
		for _, code := range groupByEmployee[id] {
			if zeroGroups[code] {
				isZero = true
			}
			if lmOnly[code] {
				isLM = true
			}
		}
		if isZero {
			minutes = 0
		} else if isLM {
			minutes = a.LMCount
		}
		upahLembur := 0.0
		if minutes > 0 {
			rate := (s.GajiPokok + s.TJMK + s.Tunjangan) / 173
			upahLembur = math.Ceil(rate*float64(minutes)/60/100) * 100
		}

		total += gaji + s.Tunjangan + upahLembur + premiHadir + s.TJMK
	}
	return int64(math.Round(total))
}

func (h *handler) includedGroupCodes() map[string]bool {
	var cfg string
	h.d.DB.Raw(`SELECT COALESCE(config,'') FROM payroll_configs
		WHERE config_type = 'gaji_karyawan' ORDER BY id DESC LIMIT 1`).Scan(&cfg)

	out := map[string]bool{}
	// Lightweight extraction: every quoted code inside the config's "sections".
	// Config shape: {"sections":{"A":["ALL IN","AUTO SPV"],...}}
	sections := extractSectionCodes(cfg)
	for _, code := range sections {
		out[code] = true
	}
	return out
}

func (h *handler) groupCodesByEmployee(ids []int64) map[int64][]string {
	if len(ids) == 0 {
		return map[int64][]string{}
	}
	type row struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
		MemberID   int64  `gorm:"column:member_id"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT m.employee_id, g.code, m.id AS member_id
		FROM employee_group_members m
		JOIN employee_group_masters g ON g.id = m.employee_group_master_id
		WHERE m.deleted_at IS NULL AND g.group_label = 'MANAJEMEN GAJI'
		  AND m.employee_id IN ?
		ORDER BY m.id ASC`, ids).Scan(&rows)
	out := map[int64][]string{}
	last := map[int64]int64{}
	for _, r := range rows {
		// latest membership row wins (payrollGroupCodes uses the last by id)
		if prev, ok := last[r.EmployeeID]; ok && prev == r.MemberID {
			continue
		}
		out[r.EmployeeID] = []string{r.Code}
		last[r.EmployeeID] = r.MemberID
	}
	return out
}

// extractSectionCodes pulls the group codes out of the payroll config JSON
// without committing to a schema (sections may be map or list).
func extractSectionCodes(cfg string) []string {
	if cfg == "" {
		return nil
	}
	// Find "sections" then take all quoted strings until the matching brace.
	idx := strings.Index(cfg, `"sections"`)
	if idx < 0 {
		return nil
	}
	rest := cfg[idx:]
	start := strings.Index(rest, "{")
	if start < 0 {
		return nil
	}
	depth := 0
	end := -1
	for i := start; i < len(rest); i++ {
		switch rest[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return nil
	}
	block := rest[start : end+1]

	// Known section keys are single letters; the remaining strings are codes.
	var out []string
	for _, part := range strings.Split(block, `"`) {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" || strings.ContainsAny(trimmed, "{}[],:") {
			continue
		}
		if len(trimmed) == 1 && trimmed >= "A" && trimmed <= "Z" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func formatRupiah(nominal int64) string {
	if nominal >= 1_000_000_000 {
		return "Rp " + formatDecimal(float64(nominal)/1_000_000_000, 1) + " M"
	}
	if nominal >= 1_000_000 {
		return "Rp " + thousands(nominal/1_000_000) + " Jt"
	}
	return "Rp " + thousands(nominal)
}

func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ".")
	if neg {
		return "-" + out
	}
	return out
}

func formatDecimal(v float64, digits int) string {
	s := strconv.FormatFloat(v, 'f', digits, 64)
	return strings.Replace(s, ".", ",", 1)
}
