package reports

import (
	"net/http"
	"sort"
	"strconv"

	"hris/internal/domain"
	"hris/internal/httpx"
	employeesmodule "hris/internal/modules/employees"
	leavemodule "hris/internal/modules/leave"
	schedulemodule "hris/internal/modules/schedule"
)

type leavePeriod struct {
	ID        int64
	Name      string
	StartDate string
	EndDate   string
	Status    string
}

func (h *handler) resolveLeavePeriod(r *http.Request) *leavePeriod {
	id, _ := strconv.ParseInt(r.URL.Query().Get("leave_period_id"), 10, 64)
	svc := leavemodule.NewReadService(h.d.DB)
	var period *leavemodule.LeavePeriod
	var err error
	if id > 0 {
		period, err = svc.PeriodByID(id)
	} else {
		period, err = svc.ActivePeriod()
	}
	if err != nil || period == nil {
		return nil
	}
	return &leavePeriod{
		ID:        period.ID,
		Name:      period.Name,
		StartDate: period.StartDate.Str(),
		EndDate:   period.EndDate.Str(),
		Status:    period.Status,
	}
}

func (h *handler) leavePeriodPayload(lp *leavePeriod) httpx.H {
	return httpx.H{
		"id":         lp.ID,
		"name":       lp.Name,
		"start_date": lp.StartDate,
		"end_date":   lp.EndDate,
		"status":     lp.Status,
	}
}

func (h *handler) emptyLeavePeriodResponse() httpx.H {
	return httpx.H{"data": httpx.H{"rows": []httpx.H{}, "totals": nil, "period": nil}}
}

type placement struct {
	DepartmentID int64
	Department   string
	WorkBaseID   int64
	WorkBase     string
}

func (h *handler) placementsOn(date string) map[int64]placement {
	rows, err := employeesmodule.NewReadService(h.d.DB).PlacementsOn(date)
	if err != nil {
		return map[int64]placement{}
	}
	out := map[int64]placement{}
	for id, r := range rows {
		out[id] = placement{
			DepartmentID: r.DepartmentID,
			Department:   r.Department,
			WorkBaseID:   r.WorkBaseID,
			WorkBase:     r.WorkBase,
		}
	}
	return out
}

type leaveRequestRow struct {
	ID            int64
	EmployeeID    int64
	EmployeeName  string
	NIP           string
	LeaveTypeID   int64
	TypeName      string
	Status        string
	StartDate     string
	EndDate       string
	DaysRequested float64
	DaysCalendar  float64
}

func (h *handler) loadLeaveRequests(lp *leavePeriod, r *http.Request, includeStatus bool) []leaveRequestRow {
	q := r.URL.Query()
	filter := leavemodule.RequestFilter{LeaveTypeID: parseInt(r.URL.Query().Get("leave_type_id"))}
	if includeStatus {
		filter.Status = q.Get("status")
	}
	if wbID, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64); wbID > 0 {
		ids := domain.InWorkBasePeriod(h.d.DB, wbID, lp.StartDate, lp.EndDate)
		if len(ids) == 0 {
			return []leaveRequestRow{}
		}
		filter.EmployeeIDs = ids
	}
	rows, err := leavemodule.NewReadService(h.d.DB).RequestsForPeriod(lp.ID, filter)
	if err != nil {
		return []leaveRequestRow{}
	}
	out := make([]leaveRequestRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, leaveRequestRow{
			ID: r.ID, EmployeeID: r.EmployeeID, EmployeeName: r.EmployeeName, NIP: r.NIP,
			LeaveTypeID: r.LeaveTypeID, TypeName: r.TypeName, Status: r.Status,
			StartDate: r.StartDate, EndDate: r.EndDate,
			DaysRequested: r.DaysRequested, DaysCalendar: r.DaysCalendar,
		})
	}
	return out
}

func parseInt(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}

func isLive(status string) bool { return status == "pending" || status == "approved" }

// ───────────────────────── rekap ─────────────────────────

func (h *handler) leaveRekap(w http.ResponseWriter, r *http.Request) {
	lp := h.resolveLeavePeriod(r)
	if lp == nil {
		httpx.JSON(w, http.StatusOK, h.emptyLeavePeriodResponse())
		return
	}
	rows, totals, groupBy := h.buildLeaveRekap(lp, r)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": httpx.H{
			"rows":     rows,
			"totals":   totals,
			"group_by": groupBy,
			"period":   h.leavePeriodPayload(lp),
		},
	})
}

func (h *handler) buildLeaveRekap(lp *leavePeriod, r *http.Request) ([]httpx.H, httpx.H, string) {
	groupBy := r.URL.Query().Get("group_by")
	if groupBy == "" {
		groupBy = "department"
	}
	requests := h.loadLeaveRequests(lp, r, true)
	places := h.placementsOn(lp.EndDate)

	type bucket struct {
		Key          string
		Label        string
		Total        int
		Approved     int
		Pending      int
		Rejected     int
		Cancelled    int
		DaysCharged  float64
		DaysCalendar float64
		Employees    map[int64]bool
		ByType       map[string]float64
	}
	groups := map[string]*bucket{}
	order := []string{}

	for _, req := range requests {
		pl := places[req.EmployeeID]
		var key, label string
		switch groupBy {
		case "work_base":
			if pl.WorkBase == "" {
				key, label = "0", "Belum ditempatkan"
			} else {
				key, label = strconv.FormatInt(pl.WorkBaseID, 10), pl.WorkBase
			}
		case "leave_type":
			key, label = strconv.FormatInt(req.LeaveTypeID, 10), req.TypeName
			if label == "" {
				label = "-"
			}
		case "employee":
			key, label = strconv.FormatInt(req.EmployeeID, 10), req.EmployeeName
		default:
			if pl.Department == "" {
				key, label = "0", "Tanpa bagian"
			} else {
				key, label = strconv.FormatInt(pl.DepartmentID, 10), pl.Department
			}
		}
		b := groups[key]
		if b == nil {
			b = &bucket{Key: key, Label: label, Employees: map[int64]bool{}, ByType: map[string]float64{}}
			groups[key] = b
			order = append(order, key)
		}
		b.Total++
		switch req.Status {
		case "approved":
			b.Approved++
		case "pending":
			b.Pending++
		case "rejected":
			b.Rejected++
		case "cancelled":
			b.Cancelled++
		}
		if isLive(req.Status) {
			b.DaysCharged += req.DaysRequested
			b.DaysCalendar += req.DaysCalendar
		}
		b.Employees[req.EmployeeID] = true
		b.ByType[req.TypeName] = round2(b.ByType[req.TypeName] + req.DaysRequested)
	}

	rows := make([]httpx.H, 0, len(groups))
	for _, key := range order {
		b := groups[key]
		avg := 0.0
		if b.Approved > 0 {
			avg = round2(b.DaysCharged / float64(b.Approved))
		}
		byType := httpx.H{}
		for k, v := range b.ByType {
			byType[k] = v
		}
		rows = append(rows, httpx.H{
			"key":            b.Key,
			"label":          b.Label,
			"total_requests": b.Total,
			"approved":       b.Approved,
			"pending":        b.Pending,
			"rejected":       b.Rejected,
			"cancelled":      b.Cancelled,
			"days_charged":   round2(b.DaysCharged),
			"days_calendar":  round2(b.DaysCalendar),
			"employees":      len(b.Employees),
			"by_type":        byType,
			"average_days":   avg,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return num(rows[i]["days_charged"]) > num(rows[j]["days_charged"])
	})

	totals := httpx.H{
		"total_requests": 0,
		"approved":       0,
		"pending":        0,
		"rejected":       0,
		"cancelled":      0,
		"days_charged":   0.0,
		"days_calendar":  0.0,
		"employees":      0,
		"groups":         len(rows),
	}
	uniqueEmployees := map[int64]bool{}
	for _, req := range requests {
		uniqueEmployees[req.EmployeeID] = true
	}
	for _, row := range rows {
		for _, key := range []string{"total_requests", "approved", "pending", "rejected", "cancelled"} {
			totals[key] = totals[key].(int) + int(num(row[key]))
		}
		totals["days_charged"] = totals["days_charged"].(float64) + num(row["days_charged"])
		totals["days_calendar"] = totals["days_calendar"].(float64) + num(row["days_calendar"])
	}
	totals["days_charged"] = round2(totals["days_charged"].(float64))
	totals["days_calendar"] = round2(totals["days_calendar"].(float64))
	totals["employees"] = len(uniqueEmployees)
	return rows, totals, groupBy
}

// ───────────────────────── saldo ─────────────────────────

func (h *handler) leaveSaldo(w http.ResponseWriter, r *http.Request) {
	lp := h.resolveLeavePeriod(r)
	if lp == nil {
		httpx.JSON(w, http.StatusOK, h.emptyLeavePeriodResponse())
		return
	}
	rows, totals := h.buildLeaveSaldo(lp, r)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": httpx.H{
			"rows":   rows,
			"totals": totals,
			"period": h.leavePeriodPayload(lp),
		},
	})
}

func (h *handler) buildLeaveSaldo(lp *leavePeriod, r *http.Request) ([]httpx.H, httpx.H) {
	leaveSvc := leavemodule.NewReadService(h.d.DB)
	employeeIDs, err := leaveSvc.EmployeeLeaveHolders(lp.ID)
	if err != nil {
		employeeIDs = nil
	}

	empty := httpx.H{"employees": 0, "total_used": 0, "total_balance": 0, "zero_balance": 0}
	if len(employeeIDs) == 0 {
		return []httpx.H{}, empty
	}

	wbFilter, _ := strconv.ParseInt(r.URL.Query().Get("work_base_id"), 10, 64)
	if wbFilter > 0 {
		allowed := domain.InWorkBasePeriod(h.d.DB, wbFilter, lp.StartDate, lp.EndDate)
		set := map[int64]bool{}
		for _, id := range allowed {
			set[id] = true
		}
		filtered := make([]int64, 0, len(employeeIDs))
		for _, id := range employeeIDs {
			if set[id] {
				filtered = append(filtered, id)
			}
		}
		employeeIDs = filtered
		if len(employeeIDs) == 0 {
			return []httpx.H{}, empty
		}
	}

	emps, err := employeesmodule.NewReadService(h.d.DB).EmployeesByIDs(employeeIDs)
	if err != nil {
		return []httpx.H{}, empty
	}

	places := h.placementsOn(lp.EndDate)

	types, _ := leaveSvc.TypeEntitlements(parseInt(r.URL.Query().Get("leave_type_id")))

	deptFilter, _ := strconv.ParseInt(r.URL.Query().Get("department_id"), 10, 64)

	// Bulk aggregates: one query per metric instead of employee × type.
	balanceMap := map[int64]map[int64]float64{}
	balances, _ := leaveSvc.LeaveBalances(lp.ID)
	for _, b := range balances {
		if balanceMap[b.EmployeeID] == nil {
			balanceMap[b.EmployeeID] = map[int64]float64{}
		}
		balanceMap[b.EmployeeID][b.LeaveTypeID] = b.Total
	}

	requestMap := map[string]map[int64]map[int64]float64{}
	for _, status := range []string{"pending", "approved"} {
		requestMap[status] = map[int64]map[int64]float64{}
		reqs, _ := leaveSvc.RequestSums(lp.ID, status)
		for _, rr := range reqs {
			if requestMap[status][rr.EmployeeID] == nil {
				requestMap[status][rr.EmployeeID] = map[int64]float64{}
			}
			requestMap[status][rr.EmployeeID][rr.LeaveTypeID] = rr.Total
		}
	}

	rows := []httpx.H{}
	totalUsed, totalBalance := 0.0, 0.0
	zeroBalance := 0
	for _, emp := range emps {
		pl := places[emp.ID]
		if deptFilter > 0 && pl.DepartmentID != deptFilter {
			continue
		}
		perType := []httpx.H{}
		empBalance, empUsed := 0.0, 0.0

		for _, t := range types {
			balance := balanceMap[emp.ID][t.ID]
			pending := requestMap["pending"][emp.ID][t.ID]
			used := requestMap["approved"][emp.ID][t.ID]

			if balance == 0 && pending == 0 && used == 0 {
				continue
			}
			perType = append(perType, httpx.H{
				"leave_type_id":   t.ID,
				"leave_type_name": t.Name,
				"leave_type_code": t.Code,
				"entitlement":     t.EntitlementDays,
				"used":            round2(used),
				"pending":         round2(pending),
				"balance":         round2(balance),
				"available":       round2(balance - pending),
			})
			empBalance += balance
			empUsed += used
		}

		if len(perType) == 0 {
			continue
		}
		nip := emp.NIP
		rows = append(rows, httpx.H{
			"employee_id":     emp.ID,
			"employee_name":   emp.Name,
			"nip":             nip,
			"department_name": firstNonEmpty(pl.Department, "-"),
			"work_base_name":  firstNonEmpty(pl.WorkBase, "-"),
			"total_used":      round2(empUsed),
			"total_balance":   round2(empBalance),
			"types":           perType,
		})
		totalUsed += empUsed
		totalBalance += empBalance
		if empBalance <= 0 {
			zeroBalance++
		}
	}

	return rows, httpx.H{
		"employees":     len(rows),
		"total_used":    round2(totalUsed),
		"total_balance": round2(totalBalance),
		"zero_balance":  zeroBalance,
	}
}

// ───────────────────────── tren ─────────────────────────

func (h *handler) leaveTren(w http.ResponseWriter, r *http.Request) {
	lp := h.resolveLeavePeriod(r)
	if lp == nil {
		httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{"months": []httpx.H{}, "insights": []httpx.H{}, "period": nil}})
		return
	}
	requests := h.loadLeaveRequests(lp, r, false)

	type monthBucket struct {
		Month     string
		Label     string
		Requests  int
		Days      float64
		Employees map[int64]bool
	}
	months := map[string]*monthBucket{}
	for _, req := range requests {
		start := parseDate(req.StartDate)
		key := start.Format("2006-01")
		b := months[key]
		if b == nil {
			b = &monthBucket{Month: key, Label: monthShortID(int(start.Month())) + " " + strconv.Itoa(start.Year()), Employees: map[int64]bool{}}
			months[key] = b
		}
		b.Requests++
		if isLive(req.Status) {
			b.Days += req.DaysRequested
		}
		b.Employees[req.EmployeeID] = true
	}
	monthRows := []httpx.H{}
	for _, b := range months {
		avg := 0.0
		if b.Requests > 0 {
			avg = round2(b.Days / float64(b.Requests))
		}
		monthRows = append(monthRows, httpx.H{
			"month":        b.Month,
			"label":        b.Label,
			"requests":     b.Requests,
			"days_charged": round2(b.Days),
			"employees":    len(b.Employees),
			"average_days": avg,
		})
	}
	sort.SliceStable(monthRows, func(i, j int) bool {
		return monthRows[i]["month"].(string) < monthRows[j]["month"].(string)
	})

	// holidays in the leave period
	holidays, _ := schedulemodule.NewReadService(h.d.DB).HolidaysBetween(lp.StartDate, lp.EndDate)
	holidaySet := map[string]bool{}
	holidayDates := make([]string, 0, len(holidays))
	for _, h := range holidays {
		holidaySet[h.Date] = true
		holidayDates = append(holidayDates, h.Date)
	}

	dayDates := map[int64][]string{}
	if len(requests) > 0 {
		rows, _ := leavemodule.NewReadService(h.d.DB).RequestDays(requestIDs(requests))
		for _, r := range rows {
			dayDates[r.RequestID] = append(dayDates[r.RequestID], r.Date)
		}
	}

	adjacent := []httpx.H{}
	fridayMonday, weekendAdjacent, liveCount := 0, 0, 0
	for _, req := range requests {
		if !isLive(req.Status) {
			continue
		}
		liveCount++

		hitsHoliday := false
		for _, date := range dayDates[req.ID] {
			t := parseDate(date)
			before := t.AddDate(0, 0, -1).Format("2006-01-02")
			after := t.AddDate(0, 0, 1).Format("2006-01-02")
			if holidaySet[before] || holidaySet[after] {
				hitsHoliday = true
			}
		}
		if hitsHoliday {
			adjacent = append(adjacent, httpx.H{
				"leave_request_id": req.ID,
				"employee_id":      req.EmployeeID,
				"employee_name":    req.EmployeeName,
				"leave_type":       req.TypeName,
				"start_date":       req.StartDate,
				"end_date":         req.EndDate,
				"days_charged":     req.DaysRequested,
			})
		}

		startDow := int(parseDate(req.StartDate).Weekday())
		endDow := int(parseDate(req.EndDate).Weekday())
		if startDow == 1 || startDow == 5 || endDow == 1 || endDow == 5 {
			fridayMonday++
		}
		if startDow == 1 || startDow == 5 || startDow == 6 || startDow == 0 ||
			endDow == 1 || endDow == 5 || endDow == 6 || endDow == 0 {
			weekendAdjacent++
		}
	}
	sort.SliceStable(adjacent, func(i, j int) bool {
		return adjacent[i]["start_date"].(string) > adjacent[j]["start_date"].(string)
	})
	if len(adjacent) > 50 {
		adjacent = adjacent[:50]
	}

	rate := 0.0
	if liveCount > 0 {
		rate = round1(float64(len(adjacent)) / float64(liveCount) * 100)
	}
	var busiest any
	best := -1.0
	for _, m := range monthRows {
		if v := num(m["days_charged"]); v > best {
			best = v
			busiest = m
		}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": httpx.H{
			"months": monthRows,
			"insights": httpx.H{
				"holiday_adjacent_count": len(adjacent),
				"holiday_adjacent_rate":  rate,
				"friday_monday_count":    fridayMonday,
				"weekend_adjacent_count": weekendAdjacent,
				"holiday_list":           holidayDates,
				"live_requests":          liveCount,
				"busiest_month":          busiest,
			},
			"adjacent_requests": adjacent,
			"period":            h.leavePeriodPayload(lp),
		},
	})
}

func requestIDs(requests []leaveRequestRow) []int64 {
	out := make([]int64, 0, len(requests))
	for _, r := range requests {
		out = append(out, r.ID)
	}
	if len(out) == 0 {
		out = []int64{0}
	}
	return out
}

// ───────────────────────── exports ─────────────────────────

func (h *handler) exportLeaveRekap(w http.ResponseWriter, r *http.Request) {
	lp := h.resolveLeavePeriod(r)
	if lp == nil {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data untuk diekspor.")
		return
	}
	rows, _, _ := h.buildLeaveRekap(lp, r)
	if len(rows) == 0 {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data untuk diekspor.")
		return
	}
	data := make([][]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, []any{
			row["label"], row["total_requests"], row["approved"], row["pending"],
			row["rejected"], row["cancelled"], row["days_charged"], row["days_calendar"], row["employees"],
		})
	}
	h.writeSimpleWorkbook(w, "Rekap Pemakaian Cuti — "+lp.Name,
		[]string{"Kelompok", "Pengajuan", "Disetujui", "Pending", "Ditolak", "Dibatalkan", "Hari Dipotong", "Hari Kalender", "Karyawan"},
		data, "Rekap Cuti", "Rekap_Pemakaian_Cuti.xlsx")
}

func (h *handler) exportLeaveSaldo(w http.ResponseWriter, r *http.Request) {
	lp := h.resolveLeavePeriod(r)
	if lp == nil {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data untuk diekspor.")
		return
	}
	rows, _ := h.buildLeaveSaldo(lp, r)
	if len(rows) == 0 {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data untuk diekspor.")
		return
	}
	data := [][]any{}
	for _, row := range rows {
		types, _ := row["types"].([]httpx.H)
		for _, t := range types {
			data = append(data, []any{
				row["nip"], row["employee_name"], row["department_name"], row["work_base_name"],
				t["leave_type_name"], t["entitlement"], t["used"], t["pending"], t["balance"], t["available"],
			})
		}
	}
	h.writeSimpleWorkbook(w, "Sisa Saldo Cuti — "+lp.Name,
		[]string{"NIP", "Nama", "Bagian", "Buku Kerja", "Jenis Cuti", "Jatah", "Terpakai", "Menunggu", "Sisa", "Tersedia"},
		data, "Saldo Cuti", "Sisa_Saldo_Cuti.xlsx")
}

func (h *handler) exportLeaveTren(w http.ResponseWriter, r *http.Request) {
	lp := h.resolveLeavePeriod(r)
	if lp == nil {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data untuk diekspor.")
		return
	}
	// re-run the tren builder logic through the same queries
	tmp := r.Clone(r.Context())
	_ = tmp
	requests := h.loadLeaveRequests(lp, r, false)
	months := map[string]*monthBucketExp{}
	for _, req := range requests {
		start := parseDate(req.StartDate)
		key := start.Format("2006-01")
		b := months[key]
		if b == nil {
			b = &monthBucketExp{
				Label:     monthShortID(int(start.Month())) + " " + strconv.Itoa(start.Year()),
				Employees: map[int64]bool{},
			}
			months[key] = b
		}
		b.Requests++
		if isLive(req.Status) {
			b.Days += req.DaysRequested
		}
		b.Employees[req.EmployeeID] = true
	}
	data := [][]any{}
	for key, b := range months {
		_ = key
		avg := 0.0
		if b.Requests > 0 {
			avg = round2(b.Days / float64(b.Requests))
		}
		data = append(data, []any{b.Label, b.Requests, round2(b.Days), len(b.Employees), avg})
	}
	if len(data) == 0 {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data untuk diekspor.")
		return
	}
	sort.SliceStable(data, func(i, j int) bool { return data[i][0].(string) < data[j][0].(string) })
	h.writeSimpleWorkbook(w, "Tren Pemakaian Cuti — "+lp.Name,
		[]string{"Bulan", "Pengajuan", "Hari Dipotong", "Karyawan", "Rata-rata Hari"},
		data, "Tren Cuti", "Tren_Pemakaian_Cuti.xlsx")
}

type monthBucketExp struct {
	Label     string
	Requests  int
	Days      float64
	Employees map[int64]bool
}
