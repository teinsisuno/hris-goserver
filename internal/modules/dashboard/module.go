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
	"hris/internal/domain"
	"hris/internal/httpx"
	attendancemodule "hris/internal/modules/attendance"
	employeesmodule "hris/internal/modules/employees"
	leavemodule "hris/internal/modules/leave"
	miscmodule "hris/internal/modules/misc"
	payrollread "hris/internal/modules/payroll/readservice"
	schedulemodule "hris/internal/modules/schedule"
	"hris/internal/platform/konstanta"
)

// Mount registers the admin dashboard. The Supervisor dashboard lives in a
// separate engine (permission "view supervisor dashboard") and is not owned by
// this package.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{d: d}

	r.Route("/api/v1/dashboard", func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)
		r.With(auth.RequireView("admin.dashboard")).Get("/", h.index)
	})

	r.Route("/api/v1/statistik", func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)
		r.With(auth.RequireView("reports")).Get("/kehadiran", h.statistikKehadiran)
		r.With(auth.RequireView("payroll_reports")).Get("/payroll", h.statistikPayroll)
		r.With(auth.RequireView("payroll_reports")).Get("/payroll/komposisi", h.statistikKomposisi)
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

	empSvc := employeesmodule.NewReadService(h.d.DB)
	leaveSvc := leavemodule.NewReadService(h.d.DB)

	totalEmployees, _ := empSvc.CountActive()
	cutiThisMonth, _ := leaveSvc.CountByTypeCodeThisMonth("CT", now.Year(), int(now.Month()))
	izinThisMonth, _ := leaveSvc.CountByTypeCodeThisMonth("ITM", now.Year(), int(now.Month()))

	stats := httpx.H{
		"totalKaryawan":    totalEmployees,
		"cutiPeriodeIni":   cutiThisMonth,
		"izinPeriodeIni":   izinThisMonth,
		"totalPayroll":     "",
		"totalPayrollMode": "on_record",
	}

	total, mode := h.totalPayroll(today)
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

func (h *handler) pendingLeaves() []httpx.H {
	rows, err := leavemodule.NewReadService(h.d.DB).PendingRequests(10)
	if err != nil {
		return []httpx.H{}
	}
	out := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		out = append(out, httpx.H{
			"id":            r.ID,
			"employee_name": r.EmployeeName,
			"department":    r.Department,
			"leave_type":    r.LeaveType,
			"start_date":    formatDayMonthYear(r.StartDate),
			"end_date":      formatDayMonthYear(r.EndDate),
			"days":          r.Days,
			"status":        r.Status,
			"created_at":    formatDayMonthYearTime(r.CreatedAt),
		})
	}
	return out
}

func (h *handler) contractsExpiring(today string, now time.Time) []httpx.H {
	limit := now.AddDate(0, 0, 30).Format("2006-01-02")

	labels := map[string]string{}
	for _, c := range konstanta.Rows(h.d.DB, "contract_type", false) {
		labels[c.Kode] = c.Label
	}

	rows, err := employeesmodule.NewReadService(h.d.DB).ContractsExpiring(today, limit)
	if err != nil {
		return []httpx.H{}
	}
	out := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		label := labels[r.ContractType]
		if label == "" {
			label = r.ContractType
		}
		daysLeft := 0
		if d, err := time.Parse("2006-01-02", r.EndDate); err == nil {
			todayDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			daysLeft = int(math.Round(d.Sub(todayDate).Hours() / 24))
		}
		out = append(out, httpx.H{
			"id":            r.ID,
			"employee_name": r.EmployeeName,
			"department":    r.Department,
			"contract_type": label,
			"end_date":      formatDayMonthYear(r.EndDate),
			"days_left":     daysLeft,
		})
	}
	return out
}

func (h *handler) recentAuditLogs() []httpx.H {
	rows, err := miscmodule.ReadAuditLogs(h.d.DB, 15)
	if err != nil {
		return []httpx.H{}
	}
	out := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		var model any
		if r.ModelType != "" {
			parts := strings.Split(r.ModelType, `\`)
			model = parts[len(parts)-1]
		}
		out = append(out, httpx.H{
			"id":         r.ID,
			"user_name":  r.UserName,
			"action":     r.Action,
			"module":     r.Module,
			"model_type": model,
			"created_at": formatDayMonthYearTime(r.CreatedAt),
		})
	}
	return out
}

func (h *handler) birthdays(now time.Time) []httpx.H {
	rows, err := employeesmodule.NewReadService(h.d.DB).Birthdays(int(now.Month()))
	if err != nil {
		return []httpx.H{}
	}
	out := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		dob := r.DOB
		if t, err := time.Parse("2006-01-02", r.DOB); err == nil {
			dob = t.Format("02 Jan")
		}
		out = append(out, httpx.H{
			"id":         r.ID,
			"name":       r.Name,
			"department": r.Department,
			"dob":        dob,
		})
	}
	return out
}

func (h *handler) payrollChart(today string) []httpx.H {
	all, err := payrollread.NewReadService(h.d.DB).Periods()
	if err != nil {
		return []httpx.H{}
	}
	periods := make([]payrollread.Period, 0, 6)
	for _, p := range all {
		if p.StartDate == "" || p.StartDate > today {
			continue
		}
		periods = append(periods, p)
		if len(periods) == 6 {
			break
		}
	}

	ids := make([]int64, 0, len(periods))
	for _, p := range periods {
		ids = append(ids, p.ID)
	}
	sums, _ := payrollread.NewReadService(h.d.DB).TotalsByPeriods(ids)

	// chronological ascending, like the old controller
	for i, j := 0, len(periods)-1; i < j; i, j = i+1, j-1 {
		periods[i], periods[j] = periods[j], periods[i]
	}

	out := make([]httpx.H, 0, len(periods))
	for _, p := range periods {
		s := sums[p.ID]
		label := p.Name
		if p.Year != 0 && p.Month != 0 {
			label = monthShortID(p.Month) + " " + twoDigit(p.Year%100)
		} else if p.StartDate != "" {
			if t, err := time.Parse("2006-01-02", p.StartDate); err == nil {
				label = monthShortID(int(t.Month())) + " " + twoDigit(t.Year()%100)
			}
		}
		out = append(out, httpx.H{
			"period_id":    p.ID,
			"period_name":  p.Name,
			"label":        label,
			"total_kotor":  s.Kotor,
			"total_bersih": s.Bersih,
			"count":        s.Count,
		})
	}
	return out
}

func formatDayMonthYear(date string) string {
	if t, err := time.Parse("2006-01-02", date); err == nil {
		return t.Format("02 Jan 2006")
	}
	return date
}

func formatDayMonthYearTime(dateTime string) string {
	if t, err := time.Parse("2006-01-02 15:04:05", dateTime); err == nil {
		return t.Format("02 Jan 2006 15:04")
	}
	return dateTime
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
func (h *handler) totalPayroll(today string) (int64, string) {
	svc := payrollread.NewReadService(h.d.DB)
	periods, err := svc.Periods()
	if err != nil {
		return 0, "on_record"
	}

	var current *payrollread.Period
	var active *payrollread.Period
	for i := range periods {
		p := &periods[i]
		if p.StartDate <= today && p.EndDate >= today {
			current = p
			break
		}
		if p.Status == "active" && active == nil {
			active = p
		}
	}
	if current == nil {
		current = active
	}
	if current == nil {
		return 0, "on_record"
	}

	totals, _ := svc.TotalsByPeriods([]int64{current.ID})
	saved := totals[current.ID].Kotor

	// Mirrors the old controller: a running period is an on-the-fly estimate;
	// only a period whose end_date has passed reads pay_records.
	if current.EndDate < today {
		return int64(math.Round(saved)), "on_record"
	}

	return h.estimatePayroll(current.ID, current.StartDate, today), "on_the_fly"
}

func (h *handler) estimatePayroll(periodID int64, start, today string) int64 {
	memberIDs := domain.PeriodMembers(h.d.DB, periodID, 0)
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

	salaries, _ := employeesmodule.NewReadService(h.d.DB).EffectiveSalaries(participants, today)

	type att struct {
		HariKerja   int
		LMCount     int
		OvertimeCnt int
	}
	attMap := map[int64]*att{}
	holidays, _ := schedulemodule.NewReadService(h.d.DB).HolidaysBetween(start, today)
	holidaySet := map[string]bool{}
	for _, hd := range holidays {
		holidaySet[hd.Date] = true
	}
	prepares, _ := attendancemodule.NewReadService(h.d.DB).PreparesRange(participants, start, today)
	for _, row := range prepares {
		a := attMap[row.EmployeeID]
		if a == nil {
			a = &att{}
			attMap[row.EmployeeID] = a
		}
		t, err := time.Parse("2006-01-02", row.Date)
		if err == nil && t.Weekday() != time.Sunday && row.Status != "absent" && !holidaySet[row.Date] {
			a.HariKerja++
		}
		a.LMCount += row.LMCount
		a.OvertimeCnt += row.OvertimeCount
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
		hariKerja, lmCount, overtimeCnt := 0, 0, 0
		if a != nil {
			hariKerja, lmCount, overtimeCnt = a.HariKerja, a.LMCount, a.OvertimeCnt
		}
		gaji := s.GajiPokok / fixedDays * float64(hariKerja)
		premiHadir := s.Premi / fixedDays * float64(hariKerja)

		minutes := lmCount + overtimeCnt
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
			minutes = lmCount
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
	cfg := ""
	if row, err := payrollread.NewReadService(h.d.DB).Config("gaji_karyawan"); err == nil && row != nil {
		cfg = string(row.Raw)
	}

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
	codes, err := payrollread.NewReadService(h.d.DB).GroupCodes(ids)
	if err != nil {
		return map[int64][]string{}
	}
	out := map[int64][]string{}
	for id, code := range codes {
		out[id] = []string{code}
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
