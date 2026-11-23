package reports

import (
	"net/http"
	"sort"
	"strconv"

	"hris/internal/domain"
	"hris/internal/httpx"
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
	var lp leavePeriod
	query := `SELECT id, name,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
			COALESCE(status,'') AS status
		FROM leave_periods WHERE deleted_at IS NULL`
	var err error
	if id > 0 {
		err = h.d.DB.Raw(query+" AND id = ?", id).Take(&lp).Error
	} else {
		err = h.d.DB.Raw(query + " AND status = 'active' ORDER BY start_date DESC, id DESC LIMIT 1").Take(&lp).Error
	}
	if err != nil {
		return nil
	}
	return &lp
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
	type row struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		DeptID     *int64  `gorm:"column:department_id"`
		Department *string `gorm:"column:department"`
		WBID       *int64  `gorm:"column:work_base_id"`
		WorkBase   *string `gorm:"column:work_base"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT wh.employee_id, wh.department_id, d.name AS department,
			wh.work_base_id, wb.name AS work_base
		FROM employee_work_histories wh
		LEFT JOIN departments d ON d.id = wh.department_id
		LEFT JOIN work_bases wb ON wb.id = wh.work_base_id
		WHERE wh.deleted_at IS NULL AND wh.start_date <= ?
		  AND (wh.end_date IS NULL OR wh.end_date >= ?)
		ORDER BY wh.start_date DESC, wh.id DESC`, date, date).Scan(&rows)
	out := map[int64]placement{}
	for _, r := range rows {
		if _, exists := out[r.EmployeeID]; exists {
			continue
		}
		pl := placement{Department: deref(r.Department), WorkBase: deref(r.WorkBase)}
		if r.DeptID != nil {
			pl.DepartmentID = *r.DeptID
		}
		if r.WBID != nil {
			pl.WorkBaseID = *r.WBID
		}
		out[r.EmployeeID] = pl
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
	query := `SELECT lr.id, lr.employee_id, COALESCE(e.name,'-') AS employee_name,
			COALESCE(e.nip,'') AS nip, lr.leave_type_id, COALESCE(lt.name,'-') AS type_name,
			lr.status,
			DATE_FORMAT(lr.start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(lr.end_date,'%Y-%m-%d') AS end_date,
			lr.days_requested, lr.days_calendar
		FROM leave_requests lr
		JOIN employees e ON e.id = lr.employee_id
		LEFT JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.deleted_at IS NULL AND lr.leave_period_id = ?`
	args := []any{lp.ID}

	if id, _ := strconv.ParseInt(q.Get("leave_type_id"), 10, 64); id > 0 {
		query += " AND lr.leave_type_id = ?"
		args = append(args, id)
	}
	if includeStatus {
		if status := q.Get("status"); status != "" {
			query += " AND lr.status = ?"
			args = append(args, status)
		}
	}
	if wbID, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64); wbID > 0 {
		ids := domain.InWorkBasePeriod(h.d.DB, wbID, lp.StartDate, lp.EndDate)
		if len(ids) == 0 {
			return []leaveRequestRow{}
		}
		query += " AND lr.employee_id IN ?"
		args = append(args, ids)
	}
	query += " ORDER BY lr.start_date ASC, lr.id ASC"

	var rows []leaveRequestRow
	h.d.DB.Raw(query, args...).Scan(&rows)
	return rows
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
	var employeeIDs []int64
	h.d.DB.Raw(`SELECT DISTINCT employee_id FROM employee_leaves
		WHERE deleted_at IS NULL AND leave_period_id = ?`, lp.ID).Scan(&employeeIDs)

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

	type empRow struct {
		ID   int64   `gorm:"column:id"`
		Name string  `gorm:"column:name"`
		NIP  *string `gorm:"column:nip"`
	}
	var emps []empRow
	h.d.DB.Raw(`SELECT id, name, nip FROM employees
		WHERE id IN ? AND deleted_at IS NULL ORDER BY name ASC`, employeeIDs).Scan(&emps)

	places := h.placementsOn(lp.EndDate)

	type typeRow struct {
		ID              int64   `gorm:"column:id"`
		Code            string  `gorm:"column:code"`
		Name            string  `gorm:"column:name"`
		EntitlementDays float64 `gorm:"column:entitlement_days"`
	}
	typesQuery := `SELECT lt.id, lt.code, lt.name,
			COALESCE((SELECT lp2.entitlement_days FROM leave_policies lp2
				WHERE lp2.leave_type_id = lt.id AND lp2.deleted_at IS NULL AND lp2.is_active = 1
				ORDER BY lp2.effective_date DESC, lp2.id DESC LIMIT 1),0) AS entitlement_days
		FROM leave_types lt WHERE lt.deleted_at IS NULL`
	typeArgs := []any{}
	if id, _ := strconv.ParseInt(r.URL.Query().Get("leave_type_id"), 10, 64); id > 0 {
		typesQuery += " AND lt.id = ?"
		typeArgs = append(typeArgs, id)
	}
	typesQuery += " ORDER BY lt.sort_order ASC, lt.id ASC"
	var types []typeRow
	h.d.DB.Raw(typesQuery, typeArgs...).Scan(&types)

	deptFilter, _ := strconv.ParseInt(r.URL.Query().Get("department_id"), 10, 64)

	// Bulk aggregates: one query per metric instead of employee × type.
	type balanceRow struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		LeaveType  int64   `gorm:"column:leave_type_id"`
		Total      float64 `gorm:"column:total"`
	}
	balanceMap := map[int64]map[int64]float64{}
	var balances []balanceRow
	h.d.DB.Raw(`SELECT employee_id, leave_type_id, COALESCE(SUM(amount),0) AS total
		FROM employee_leaves WHERE deleted_at IS NULL AND leave_period_id = ?
		GROUP BY employee_id, leave_type_id`, lp.ID).Scan(&balances)
	for _, b := range balances {
		if balanceMap[b.EmployeeID] == nil {
			balanceMap[b.EmployeeID] = map[int64]float64{}
		}
		balanceMap[b.EmployeeID][b.LeaveType] = b.Total
	}

	requestMap := map[string]map[int64]map[int64]float64{}
	for _, status := range []string{"pending", "approved"} {
		requestMap[status] = map[int64]map[int64]float64{}
		var reqs []balanceRow
		h.d.DB.Raw(`SELECT employee_id, leave_type_id, COALESCE(SUM(days_requested),0) AS total
			FROM leave_requests WHERE deleted_at IS NULL AND leave_period_id = ? AND status = ?
			GROUP BY employee_id, leave_type_id`, lp.ID, status).Scan(&reqs)
		for _, rr := range reqs {
			if requestMap[status][rr.EmployeeID] == nil {
				requestMap[status][rr.EmployeeID] = map[int64]float64{}
			}
			requestMap[status][rr.EmployeeID][rr.LeaveType] = rr.Total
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
		nip := deref(emp.NIP)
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
	var holidayDates []string
	h.d.DB.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') FROM sch_holidays
		WHERE deleted_at IS NULL AND date >= ? AND date <= ? ORDER BY date ASC`,
		lp.StartDate, lp.EndDate).Scan(&holidayDates)
	holidaySet := map[string]bool{}
	for _, d := range holidayDates {
		holidaySet[d] = true
	}

	dayDates := map[int64][]string{}
	if len(requests) > 0 {
		type dayRow struct {
			RequestID int64  `gorm:"column:leave_request_id"`
			Date      string `gorm:"column:date"`
		}
		var rows []dayRow
		h.d.DB.Raw(`SELECT leave_request_id, DATE_FORMAT(date,'%Y-%m-%d') AS date
			FROM leave_request_days WHERE leave_request_id IN ?`,
			requestIDs(requests)).Scan(&rows)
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
