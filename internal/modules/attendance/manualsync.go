package attendance

import (
	"database/sql"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
)

type manualDetectRow struct {
	ID              int64           `gorm:"column:id"`
	UUID            string          `gorm:"column:uuid"`
	EmployeeID      int64           `gorm:"column:employee_id"`
	Date            string          `gorm:"column:date"`
	RosterID        sql.NullInt64   `gorm:"column:roster_id"`
	WorkPatternID   sql.NullInt64   `gorm:"column:work_pattern_id"`
	WorkPatternType sql.NullString  `gorm:"column:work_pattern_type"`
	ShiftID         sql.NullInt64   `gorm:"column:shift_id"`
	LeaveID         sql.NullInt64   `gorm:"column:leave_id"`
	CheckIn         sql.NullTime    `gorm:"column:check_in"`
	CheckOut        sql.NullTime    `gorm:"column:check_out"`
	TimeScanResult  []byte          `gorm:"column:time_scan_result"`
	Status          sql.NullString  `gorm:"column:status"`
	ReviewStatus    string          `gorm:"column:review_status"`
	HariKerja       sql.NullFloat64 `gorm:"column:hari_kerja"`
	WaktuKerja      sql.NullInt64   `gorm:"column:waktu_kerja"`
	Overtime        sql.NullInt64   `gorm:"column:overtime"`
	CreatedBy       sql.NullInt64   `gorm:"column:created_by"`
	UpdatedBy       sql.NullInt64   `gorm:"column:updated_by"`
}

func (h *handler) loadManualDetect(id int64) (*manualDetectRow, error) {
	var rows []manualDetectRow
	err := h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		roster_id, work_pattern_id, work_pattern_type, shift_id, leave_id, check_in, check_out,
		time_scan_result, status, review_status, hari_kerja, waktu_kerja, overtime,
		created_by, updated_by
		FROM att_manual_detect WHERE id = ?`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, sql.ErrNoRows
	}
	return &rows[0], nil
}

func (h *handler) manualDetectsInRange(start, end string) []manualDetectRow {
	var rows []manualDetectRow
	h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		roster_id, work_pattern_id, work_pattern_type, shift_id, leave_id, check_in, check_out,
		time_scan_result, status, review_status, hari_kerja, waktu_kerja, overtime,
		created_by, updated_by
		FROM att_manual_detect WHERE date >= ? AND date <= ? ORDER BY employee_id, date`, start, end).Scan(&rows)
	return rows
}

// ─── Detection windows ──────────────────────────────────────────────

func (h *handler) detectionWindow(config map[string]any, employeeType, externalCode string) detectWindow {
	def := detectWindow{Start: "05:00:00", End: "23:00:00"}
	if raw, ok := config["detection_default"].(map[string]any); ok {
		if v := normalizeHour(toString(raw["start"])); v != nil {
			def.Start = *v
		}
		if v := normalizeHour(toString(raw["end"])); v != nil {
			def.End = *v
		}
	}
	family := h.shiftFamily(externalCode)
	if employeeType != "" && family != "" {
		if windows, ok := config["detection_windows"].(map[string]any); ok {
			if fams, ok := windows[employeeType].(map[string]any); ok {
				if rule, ok := fams[family].(map[string]any); ok {
					s := normalizeHour(toString(rule["start"]))
					e := normalizeHour(toString(rule["end"]))
					if s != nil && e != nil {
						return detectWindow{Start: *s, End: *e}
					}
				}
			}
		}
	}
	if family == "M" || family == "L" {
		return detectWindow{Start: "06:00:00", End: "19:00:00"}
	}
	return def
}

// ─── GET /attendance/manual-sync/data ───────────────────────────────

func (h *handler) manualSyncData(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	periodID, _ := strconv.ParseInt(q.Get("period_id"), 10, 64)
	if periodID == 0 {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	startDate := q.Get("start_date")
	if startDate == "" {
		startDate = pb.Start
	}
	endDate := q.Get("end_date")
	if endDate == "" {
		endDate = pb.End
	}
	page := intQuery(r, "page", 1)
	if page < 1 {
		page = 1
	}
	perPage := intQuery(r, "per_page", 10)
	if perPage < 1 {
		perPage = 10
	}
	var workBaseID int64
	if v := q.Get("work_base_id"); v != "" {
		workBaseID, _ = strconv.ParseInt(v, 10, 64)
	}
	if workBaseID > 0 && !h.workBaseActive(workBaseID) {
		httpx.Validation(w, map[string][]string{
			"work_base_id": {"Work base tidak ditemukan atau tidak aktif."},
		})
		return
	}
	filters := map[string]any{
		"employee_id":  q.Get("employee_id"),
		"search":       q.Get("search"),
		"period_id":    periodID,
		"work_base_id": workBaseID,
		"group_codes":  q["group_codes[]"],
	}

	h.returnManualRecords(w, startDate, endDate, page, perPage, filters)
}

// rosterShiftExternal prefers the shift's external code (employee -> shift)
// over the roster's copy when resolving the Settings → Deteksi window.
func rosterShiftExternal(r rosterRow) string {
	if r.ShiftExternal.Valid && strings.TrimSpace(r.ShiftExternal.String) != "" {
		return strings.ToUpper(strings.TrimSpace(r.ShiftExternal.String))
	}
	return r.external()
}

// rawLogsForDate returns every scan on that calendar date for the employee,
// matched through both NIP and employee_code, deduplicated and sorted.
func rawLogsForDate(index map[string]map[string][]rawLog, emp employeeRow, date string) []rawLog {
	out := []rawLog{}
	seen := map[int64]bool{}
	for _, code := range uniqueStrings([]string{emp.NIP.String, emp.EmployeeCode}) {
		for _, log := range index[code][date] {
			if seen[log.ID] {
				continue
			}
			seen[log.ID] = true
			out = append(out, log)
		}
	}
	sortRawLogs(out)
	return out
}

func rawLogMaps(logs []rawLog) []map[string]any {
	out := make([]map[string]any, 0, len(logs))
	for _, log := range logs {
		out = append(out, map[string]any{
			"raw_log_id": log.ID, "scan_datetime": log.ScanDatetime.Format("2006-01-02 15:04:05"),
			"scan_time": log.ScanDatetime.Format("15:04:05"), "machine_name": nullableString(log.MachineName),
		})
	}
	return out
}

func findLogID(logs []rawLog, t *time.Time) any {
	if t == nil {
		return nil
	}
	for _, log := range logs {
		if log.ScanDatetime.Equal(*t) {
			return log.ID
		}
	}
	return nil
}

func (h *handler) updateManualDetect(id int64, sets map[string]any) error {
	if len(sets) == 0 {
		return nil
	}
	keys := make([]string, 0, len(sets))
	for k := range sets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	clauses := []string{}
	args := []any{}
	for _, k := range keys {
		clauses = append(clauses, k+" = ?")
		args = append(args, sets[k])
	}
	args = append(args, id)
	return h.deps.DB.Exec("UPDATE att_manual_detect SET "+strings.Join(clauses, ", ")+", updated_at = NOW() WHERE id = ?", args...).Error
}

// returnManualRecords builds the paginated display payload.
func (h *handler) returnManualRecords(w http.ResponseWriter, startDate, endDate string, page, perPage int, filters map[string]any) {
	var workBaseID int64
	if v, ok := filters["work_base_id"]; ok {
		workBaseID = int64(toInt(v))
	}
	where := []string{"d.date >= ?", "d.date <= ?"}
	args := []any{startDate, endDate}
	periodID := int64(toInt(filters["period_id"]))
	groupCodes := toStringSlice(filters["group_codes"])
	var groupByEmp map[int64][]string
	if periodID > 0 {
		groupByEmp = h.periodGroupCodesByEmployee(periodID, workBaseID)
		// S15: cakupan karyawan = anggota Karyawan Periode untuk periode ×
		// work base terpilih. Riwayat penempatan bukan gerbang di sini; tab
		// group di bawah mempersempitnya lagi sebagai irisan.
		members := h.employeeIDsInPeriodMembership(periodID, workBaseID)
		if len(groupCodes) > 0 {
			members = filterEmployeeIDsByGroupCodes(members, groupByEmp, groupCodes)
		}
		if len(members) == 0 {
			where = append(where, "1=0")
		} else {
			where = append(where, "d.employee_id IN ?")
			args = append(args, members)
		}
	} else if workBaseID > 0 {
		// Panggilan lama tanpa periode tetap memakai lensa penempatan.
		where = append(where, `EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = d.employee_id AND wh.deleted_at IS NULL
			  AND wh.work_base_id = ? AND wh.start_date <= ?
			  AND (wh.end_date IS NULL OR wh.end_date >= ?))`)
		args = append(args, workBaseID, endDate, startDate)
	}
	if v := toString(filters["employee_id"]); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			where = append(where, "d.employee_id = ?")
			args = append(args, n)
		}
	}
	if search := strings.TrimSpace(toString(filters["search"])); search != "" {
		where = append(where, `EXISTS (SELECT 1 FROM employees e WHERE e.id = d.employee_id
			AND (e.name LIKE ? OR e.nip LIKE ? OR e.employee_code LIKE ?))`)
		s := "%" + search + "%"
		args = append(args, s, s, s)
	}
	if periodID == 0 && len(groupCodes) > 0 {
		// Group filter only exists on the period snapshot; without a period
		// there is nothing to match (pure snapshot).
		where = append(where, "1=0")
	}
	cond := strings.Join(where, " AND ")

	var totalEmployees int64
	h.deps.DB.Raw(`SELECT COUNT(DISTINCT d.employee_id) FROM att_manual_detect d WHERE `+cond, args...).Scan(&totalEmployees)

	var employeeIDs []int64
	listArgs := append(append([]any{}, args...), perPage, (page-1)*perPage)
	h.deps.DB.Raw(`SELECT DISTINCT d.employee_id FROM att_manual_detect d WHERE `+cond+
		` ORDER BY d.employee_id LIMIT ? OFFSET ?`, listArgs...).Scan(&employeeIDs)

	// Consecutive labels.
	consecMap := map[string]string{}
	var consecutives []consecutiveRow
	h.deps.DB.Raw(`SELECT id, employee_id, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, total_days, type
		FROM att_consecutive_days WHERE deleted_at IS NULL
		  AND (start_date BETWEEN ? AND ? OR end_date BETWEEN ? AND ? OR (start_date <= ? AND end_date >= ?))`,
		startDate, endDate, startDate, endDate, startDate, endDate).Scan(&consecutives)
	for _, c := range consecutives {
		short := "A"
		if c.Type == "worked" {
			short = "H"
		}
		for _, d := range datesBetween(c.StartDate, c.EndDate) {
			consecMap[strconv.FormatInt(c.EmployeeID, 10)+"|"+d] = strconv.Itoa(c.TotalDays) + short
		}
	}
	holidays := h.holidaySet(startDate, endDate)

	records := []manualDetectRow{}
	if len(employeeIDs) > 0 {
		recordArgs := append([]any{}, employeeIDs, startDate, endDate)
		h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
			roster_id, work_pattern_id, work_pattern_type, shift_id, leave_id, check_in, check_out,
			time_scan_result, status, review_status, hari_kerja, waktu_kerja, overtime,
		created_by, updated_by
			FROM att_manual_detect WHERE employee_id IN ? AND date >= ? AND date <= ?
			ORDER BY employee_id, date`, recordArgs...).Scan(&records)
	}

	// Raw log refresh map. New records carry raw_logs + window_logs; older
	// records only have all_logs.
	rawIDs := []int64{}
	for _, rec := range records {
		tsr := jsonBytesToMap(rec.TimeScanResult)
		for _, key := range []string{"raw_logs", "window_logs", "all_logs"} {
			logs, ok := tsr[key].([]any)
			if !ok {
				continue
			}
			for _, item := range logs {
				m, _ := item.(map[string]any)
				if id := int64(toInt(m["raw_log_id"])); id > 0 {
					rawIDs = append(rawIDs, id)
				}
			}
		}
	}
	rawMap := map[int64]rawLogRow{}
	if len(rawIDs) > 0 {
		var logs []rawLogRow
		h.deps.DB.Raw(`SELECT id, scan_datetime, machine_name FROM att_raw_logs WHERE id IN ?`,
			uniqueInt64(rawIDs)).Scan(&logs)
		for _, log := range logs {
			rawMap[log.ID] = log
		}
	}

	leaveCodes := map[int64]string{}
	var leaveRows []struct {
		ID   int64  `gorm:"column:id"`
		Code string `gorm:"column:code"`
	}
	h.deps.DB.Raw(`SELECT r.id, LOWER(lt.code) AS code FROM leave_requests r
		JOIN leave_types lt ON lt.id = r.leave_type_id WHERE r.deleted_at IS NULL`).Scan(&leaveRows)
	for _, lr := range leaveRows {
		leaveCodes[lr.ID] = lr.Code
	}

	empIDs := []int64{}
	for _, rec := range records {
		empIDs = append(empIDs, rec.EmployeeID)
	}
	emps := h.employeesByIDs(uniqueInt64(empIDs))
	histories := map[int64][]workHistoryInfo{}
	if len(empIDs) > 0 {
		var wh []workHistoryInfo
		h.deps.DB.Raw(`SELECT wh.employee_id, wh.department_id, d.name AS department_name,
			wh.position_id, p.name AS position_name, DATE_FORMAT(wh.start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(wh.end_date,'%Y-%m-%d') AS end_date, DATE_FORMAT(wh.actual_end,'%Y-%m-%d') AS actual_end,
			wh.work_base_id
			FROM employee_work_histories wh
			LEFT JOIN departments d ON d.id = wh.department_id
			LEFT JOIN positions p ON p.id = wh.position_id
			WHERE wh.employee_id IN ? AND wh.deleted_at IS NULL ORDER BY wh.start_date ASC`,
			uniqueInt64(empIDs)).Scan(&wh)
		for _, row := range wh {
			histories[row.EmployeeID] = append(histories[row.EmployeeID], row)
		}
	}
	workBases := map[int64]struct{ Code, Name string }{}
	var wbs []struct {
		ID   int64  `gorm:"column:id"`
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	h.deps.DB.Raw(`SELECT id, code, name FROM work_bases WHERE deleted_at IS NULL`).Scan(&wbs)
	for _, wb := range wbs {
		workBases[wb.ID] = struct{ Code, Name string }{wb.Code, wb.Name}
	}
	empGroups := groupByEmp
	if empGroups == nil {
		empGroups = map[int64][]string{}
	}

	rosterExternalCodes := map[int64]string{}
	rosterIDs := []int64{}
	for _, rec := range records {
		if rec.RosterID.Valid && rec.RosterID.Int64 > 0 {
			rosterIDs = append(rosterIDs, rec.RosterID.Int64)
		}
	}
	if len(rosterIDs) > 0 {
		var rosterRows []struct {
			ID           int64          `gorm:"column:id"`
			ExternalCode sql.NullString `gorm:"column:external_code"`
		}
		h.deps.DB.Raw(`SELECT id, external_code FROM sch_employee_shift_rosters WHERE id IN ?`,
			uniqueInt64(rosterIDs)).Scan(&rosterRows)
		for _, rr := range rosterRows {
			if rr.ExternalCode.Valid && strings.TrimSpace(rr.ExternalCode.String) != "" {
				rosterExternalCodes[rr.ID] = rr.ExternalCode.String
			}
		}
	}

	config := h.pageConfig("manual-sync")
	data := []map[string]any{}
	for _, rec := range records {
		emp, ok := emps[rec.EmployeeID]
		if !ok {
			continue
		}
		tsr := jsonBytesToMap(rec.TimeScanResult)
		wpType := rec.WorkPatternType.String
		if wpType == "" {
			wpType = "FIXED"
		}
		// Fetch persists the window it used, including whether it crosses
		// midnight. Older rows fall back to the default window.
		showNextDay := false
		if dw, ok := tsr["detection_window"].(map[string]any); ok {
			if v, ok := dw["overnight"].(bool); ok {
				showNextDay = v
			}
		} else {
			win := h.detectionWindow(config, wpType, "")
			showNextDay = detectionIsOvernight(win.Start, win.End) || h.shiftIsOvernight(rec.ShiftID)
		}

		buildLogs := func(items any) []map[string]any {
			out := []map[string]any{}
			arr, _ := items.([]any)
			for _, item := range arr {
				m, _ := item.(map[string]any)
				if m == nil {
					continue
				}
				logID := int64(toInt(m["raw_log_id"]))
				if fresh, ok := rawMap[logID]; ok {
					m["scan_datetime"] = fresh.ScanDatetime.Format("2006-01-02 15:04:05")
					m["scan_time"] = fresh.ScanDatetime.Format("15:04:05")
					m["machine_name"] = nullableString(fresh.MachineName)
				}
				if !showNextDay {
					if dt := toString(m["scan_datetime"]); len(dt) >= 10 && dt[:10] != rec.Date {
						continue
					}
				}
				out = append(out, m)
			}
			return out
		}

		logSource := tsr["window_logs"]
		if _, ok := tsr["window_logs"]; !ok {
			logSource = tsr["all_logs"]
		}
		logs := buildLogs(logSource)
		rawLogs := buildLogs(tsr["raw_logs"])

		excp := ""
		if rec.LeaveID.Valid {
			excp = leaveCodes[rec.LeaveID.Int64]
		}
		if excp == "" {
			excp = consecMap[strconv.FormatInt(rec.EmployeeID, 10)+"|"+rec.Date]
		}

		ciStr, coStr := "", ""
		if rec.CheckIn.Valid {
			ciStr = rec.CheckIn.Time.Format("2006-01-02 15:04:05")
		}
		if rec.CheckOut.Valid {
			coStr = rec.CheckOut.Time.Format("2006-01-02 15:04:05")
		}
		var ciLogID, coLogID any
		for _, log := range logs {
			if toString(log["scan_datetime"]) == ciStr && ciStr != "" {
				ciLogID = log["raw_log_id"]
			}
			if toString(log["scan_datetime"]) == coStr && coStr != "" {
				coLogID = log["raw_log_id"]
			}
		}
		var manualIn, manualOut any
		if v, ok := tsr["manual_in"]; ok {
			manualIn = v
		} else if len(ciStr) >= 16 && ciLogID == nil {
			manualIn = ciStr[11:16]
		}
		if v, ok := tsr["manual_out"]; ok {
			manualOut = v
		} else if len(coStr) >= 16 && coLogID == nil {
			manualOut = coStr[11:16]
		}

		var wbInfo any
		var groupCodesRow []string
		if hs, ok := histories[rec.EmployeeID]; ok {
			var chosen *workHistoryInfo
			for i := range hs {
				row := hs[i]
				if row.StartDate <= rec.Date && (!row.EndDate.Valid || row.EndDate.String >= rec.Date) {
					chosen = &hs[i]
				}
			}
			if chosen != nil && chosen.WorkBaseID.Valid {
				if wb, ok := workBases[chosen.WorkBaseID.Int64]; ok {
					wbInfo = map[string]any{"id": chosen.WorkBaseID.Int64, "code": wb.Code, "name": wb.Name}
				}
			}
		}
		if codes, ok := empGroups[rec.EmployeeID]; ok {
			groupCodesRow = uniqueStrings(codes)
		} else {
			groupCodesRow = []string{}
		}

		var rosterInfo any
		if rec.RosterID.Valid {
			var rosterExternal any
			if v, ok := rosterExternalCodes[rec.RosterID.Int64]; ok && v != "" {
				rosterExternal = v
			}
			rosterInfo = map[string]any{"id": rec.RosterID.Int64, "external_code": rosterExternal}
		}
		shiftInfo := any(nil)
		if rec.ShiftID.Valid {
			var s struct {
				ID           int64          `gorm:"column:id"`
				Code         string         `gorm:"column:code"`
				ExternalCode sql.NullString `gorm:"column:external_code"`
				Name         string         `gorm:"column:name"`
			}
			h.deps.DB.Raw(`SELECT id, code, external_code, name FROM sch_shifts WHERE id = ?`, rec.ShiftID.Int64).Scan(&s)
			if s.ID > 0 {
				shiftInfo = map[string]any{"id": s.ID, "code": s.Code, "external_code": nullableString(s.ExternalCode), "name": s.Name}
			}
		}
		var autoDetect any
		if v, ok := tsr["auto_detect"]; ok {
			autoDetect = v
		}

		data = append(data, map[string]any{
			"id": rec.ID,
			"employee": map[string]any{
				"id": emp.ID, "nip": emp.nipOrCode(), "name": emp.Name,
				"work_base": wbInfo, "group_codes": groupCodesRow,
			},
			"date":       rec.Date,
			"is_sunday":  isSundayStr(rec.Date),
			"is_holiday": holidays[rec.Date],
			"roster":     rosterInfo,
			"wp": map[string]any{
				"id": nullableInt(rec.WorkPatternID), "employee_type": wpType,
			},
			"shift":            shiftInfo,
			"leave_id":         nullableInt(rec.LeaveID),
			"logs":             logs,
			"raw_logs":         rawLogs,
			"auto_detect":      autoDetect,
			"check_in":         nullableDateTime(rec.CheckIn),
			"check_out":        nullableDateTime(rec.CheckOut),
			"check_in_log_id":  ciLogID,
			"check_out_log_id": coLogID,
			"status":           nullableString(rec.Status),
			"review_status":    rec.ReviewStatus,
			"hari_kerja":       nullableFloat(rec.HariKerja),
			"waktu_kerja":      nullableInt(rec.WaktuKerja),
			"overtime":         nullableInt(rec.Overtime),
			"is_manual_in":     manualIn,
			"is_manual_out":    manualOut,
			"excp":             nullableText(excp),
		})
	}

	lastPage := 0
	if perPage > 0 {
		lastPage = int((totalEmployees + int64(perPage) - 1) / int64(perPage))
	}
	resp := httpx.H{
		"data": data,
		"pagination": httpx.H{
			"current_page": page, "per_page": perPage,
			"total": totalEmployees, "last_page": lastPage,
		},
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// syncLeaveIDs refreshes att_manual_detect.leave_id from approved leave days.
func (h *handler) syncLeaveIDs(start, end string, workBaseID int64) {
	leaveByDay := map[string]int64{}
	if rows, err := h.leave.ApprovedDaysInRangeAll(start, end); err == nil {
		for _, row := range rows {
			leaveByDay[strconv.FormatInt(row.EmployeeID, 10)+"|"+row.Date] = row.LeaveRequestID
		}
	}

	q := `SELECT id, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date, leave_id
		FROM att_manual_detect WHERE date >= ? AND date <= ?`
	args := []any{start, end}
	if workBaseID > 0 {
		q += ` AND EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = att_manual_detect.employee_id AND wh.deleted_at IS NULL
			  AND wh.work_base_id = ? AND wh.start_date <= ?
			  AND (wh.end_date IS NULL OR wh.end_date >= ?))`
		args = append(args, workBaseID, end, start)
	}
	var records []struct {
		ID         int64         `gorm:"column:id"`
		EmployeeID int64         `gorm:"column:employee_id"`
		Date       string        `gorm:"column:date"`
		LeaveID    sql.NullInt64 `gorm:"column:leave_id"`
	}
	h.deps.DB.Raw(q, args...).Scan(&records)
	for _, rec := range records {
		target, hasTarget := leaveByDay[strconv.FormatInt(rec.EmployeeID, 10)+"|"+rec.Date]
		current := int64(0)
		if rec.LeaveID.Valid {
			current = rec.LeaveID.Int64
		}
		if hasTarget == (current != 0) && (!hasTarget || target == current) {
			continue
		}
		if hasTarget {
			h.deps.DB.Exec(`UPDATE att_manual_detect SET leave_id = ? WHERE id = ?`, target, rec.ID)
		} else {
			h.deps.DB.Exec(`UPDATE att_manual_detect SET leave_id = NULL WHERE id = ?`, rec.ID)
		}
	}
}

// ─── GET /attendance/manual-sync/employees ──────────────────────────

func (h *handler) manualSyncEmployees(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	periodID, _ := strconv.ParseInt(q.Get("period_id"), 10, 64)
	wb, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	startDate := q.Get("start_date")
	endDate := q.Get("end_date")
	errors := map[string][]string{}
	if periodID == 0 {
		errors["period_id"] = []string{"The period id field is required."}
	}
	if wb == 0 {
		errors["work_base_id"] = []string{"The work base id field is required."}
	}
	if startDate == "" {
		errors["start_date"] = []string{"The start date field is required."}
	}
	if endDate == "" || endDate < startDate {
		errors["end_date"] = []string{"The end date field must be a date after or equal to start date."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	if startDate < pb.Start || endDate > pb.End {
		httpx.Err(w, http.StatusUnprocessableEntity, sprintf("Rentang tanggal harus di dalam periode %s.", h.periodName(periodID)))
		return
	}
	ids := h.employeeIDsInPeriodMembership(periodID, wb)
	if groupCodes := q["group_codes[]"]; len(groupCodes) > 0 {
		ids = filterEmployeeIDsByGroupCodes(ids, h.periodGroupCodesByEmployee(periodID, wb), groupCodes)
	}
	search := strings.TrimSpace(q.Get("search"))
	where := []string{"e.deleted_at IS NULL"}
	args := []any{}
	if len(ids) == 0 {
		where = append(where, "1=0")
	} else {
		where = append(where, "e.id IN ?")
		args = append(args, ids)
	}
	if search != "" {
		where = append(where, "(e.name LIKE ? OR e.nip LIKE ? OR e.employee_code LIKE ?)")
		s := "%" + search + "%"
		args = append(args, s, s, s)
	}
	var employees []employeeRow
	h.deps.DB.Raw(`SELECT e.id, e.name, e.nip, e.employee_code, e.no_urut FROM employees e
		WHERE `+strings.Join(where, " AND ")+` ORDER BY e.name`, args...).Scan(&employees)

	rosterCounts := map[int64]int{}
	if len(ids) > 0 {
		var counts []struct {
			EmployeeID int64 `gorm:"column:employee_id"`
			Days       int   `gorm:"column:days"`
		}
		h.deps.DB.Raw(`SELECT employee_id, COUNT(DISTINCT date) AS days FROM sch_employee_shift_rosters
			WHERE deleted_at IS NULL AND date >= ? AND date <= ? AND employee_id IN ?
			GROUP BY employee_id`, startDate, endDate, ids).Scan(&counts)
		for _, c := range counts {
			rosterCounts[c.EmployeeID] = c.Days
		}
	}
	data := make([]map[string]any, 0, len(employees))
	for _, e := range employees {
		data = append(data, map[string]any{
			"id": e.ID, "nip": e.nipOrCode(), "name": e.Name, "roster_days": rosterCounts[e.ID],
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

// ─── POST /attendance/manual-sync/fetch ─────────────────────────────

func (h *handler) manualSyncFetch(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	periodID := int64(toInt(body["period_id"]))
	wb := int64(toInt(body["work_base_id"]))
	startDate := toString(body["start_date"])
	endDate := toString(body["end_date"])
	employeeIDs := toIntSlice(body["employee_ids"])
	overwrite := toBool(body["overwrite"])
	errors := map[string][]string{}
	if periodID == 0 {
		errors["period_id"] = []string{"The period id field is required."}
	}
	if wb == 0 {
		errors["work_base_id"] = []string{"The work base id field is required."}
	}
	if startDate == "" {
		errors["start_date"] = []string{"The start date field is required."}
	}
	if endDate == "" || endDate < startDate {
		errors["end_date"] = []string{"The end date field must be a date after or equal to start date."}
	}
	if len(employeeIDs) == 0 {
		errors["employee_ids"] = []string{"The employee ids field is required."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	if startDate < pb.Start || endDate > pb.End {
		httpx.Err(w, http.StatusUnprocessableEntity, sprintf("Rentang tanggal harus di dalam periode %s.", h.periodName(periodID)))
		return
	}
	if msg := h.manualSyncMissingMembers(periodID, employeeIDs, wb); msg != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if h.rejectPayrollLocked(w, periodID, wb, employeeIDs) {
		return
	}
	h.syncLeaveIDs(startDate, endDate, wb)

	stats := h.fetchManualSync(startDate, endDate, employeeIDs, overwrite, currentUserID(r))
	msg := sprintf("%d record baru, %d diperbarui, %d dilewati.",
		stats["inserted"], stats["updated"], stats["skipped"])
	if stats["failed"] > 0 {
		msg += sprintf(" %d gagal.", stats["failed"])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": stats["failed"] == 0,
		"message": msg,
		"stats":   stats,
	})
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (h *handler) fetchManualSync(startDate, endDate string, employeeIDs []int64, overwrite bool, uid int64) map[string]int {
	rosters := h.rostersInRange(employeeIDs, startDate, endDate)

	// The next day is needed for overnight detection windows. Raw scans are
	// still stored per calendar date; only the window filter may reach into
	// the next date.
	windowEnd := addDays(endDate, 1) + " 23:59:59"
	logs := h.rawLogsBetween(startDate+" 00:00:00", windowEnd)
	index := map[string]map[string][]rawLog{}
	for _, log := range logs {
		code := log.EmployeeCode.String
		if code == "" {
			continue
		}
		scanDate := log.ScanDatetime.Format(dateLayout)
		if index[code] == nil {
			index[code] = map[string][]rawLog{}
		}
		index[code][scanDate] = append(index[code][scanDate], log)
	}

	existing := map[string]manualDetectRow{}
	for _, row := range h.manualDetectsInRange(startDate, endDate) {
		existing[strconv.FormatInt(row.EmployeeID, 10)+"|"+row.Date] = row
	}
	config := h.pageConfig("manual-sync")
	emps := h.employeesByIDs(employeeIDs)

	inserted, updated, skipped, failed := 0, 0, 0, 0
	for _, roster := range collapseRostersByEmployeeDate(rosters) {
		emp, ok := emps[roster.EmployeeID]
		if !ok {
			continue
		}
		dateStr := roster.Date
		key := strconv.FormatInt(emp.ID, 10) + "|" + dateStr
		old, hasOld := existing[key]
		// Scans exactly as recorded on the roster date, then the subset that
		// falls inside the detection window from Settings → Deteksi.
		rawLogs := rawLogsForDate(index, emp, dateStr)

		pattern := roster.pattern()
		rangeWin := h.detectionWindow(config, strOr(roster.WPEmployeeType.String, pattern), rosterShiftExternal(roster))
		overnightWindow := detectionIsOvernight(rangeWin.Start, rangeWin.End)

		windowCandidates := rawLogs
		if overnightWindow {
			windowCandidates = append([]rawLog{}, rawLogs...)
			windowCandidates = append(windowCandidates, rawLogsForDate(index, emp, addDays(dateStr, 1))...)
			sortRawLogs(windowCandidates)
		}
		windowLogs := logsWithinWindow(windowCandidates, dateStr, rangeWin)

		detected := detectManual(detectInput{
			Date:       dateStr,
			Pattern:    pattern,
			RawLogs:    rawLogs,
			WindowLogs: windowLogs,
			Window:     rangeWin,
			Shift:      &roster,
			IsHoliday:  roster.IsHoliday,
			IsSunday:   roster.IsSun,
		})
		detectIn, detectOut := detected.In, detected.Out
		var autoDetect any
		if len(windowLogs) > 0 {
			autoDetect = map[string]any{
				"check_in_log_id": findLogID(windowLogs, detectIn), "check_in_time": nullableTimeValue(detectIn),
				"check_out_log_id": findLogID(windowLogs, detectOut), "check_out_time": nullableTimeValue(detectOut),
				"method": pattern,
			}
		}

		tsr := map[string]any{
			"raw_logs":    rawLogMaps(rawLogs),
			"window_logs": rawLogMaps(windowLogs),
			"auto_detect": autoDetect,
			"detection_window": map[string]any{
				"start": rangeWin.Start, "end": rangeWin.End,
				"overnight": overnightWindow,
			},
		}
		// Manual markers belong to the old values. Without overwrite those
		// values are kept, so the markers stay. With overwrite the whole row is
		// replaced by the new detection, so the markers are dropped.
		if hasOld && !overwrite {
			oldTSR := jsonBytesToMap(old.TimeScanResult)
			if v, ok := oldTSR["manual_in"]; ok && old.CheckIn.Valid {
				tsr["manual_in"] = v
			}
			if v, ok := oldTSR["manual_out"]; ok && old.CheckOut.Valid {
				tsr["manual_out"] = v
			}
		}

		resolved := resolveFetchedTimes(hasOld, overwrite, old.ReviewStatus, old.CheckIn, old.CheckOut, detectIn, detectOut)
		checkIn, checkOut := resolved.CheckIn, resolved.CheckOut
		reviewStatus := resolved.ReviewStatus

		if hasOld {
			sets := map[string]any{
				"roster_id": roster.ID, "work_pattern_id": nullableID(roster.WorkPatternID.Int64),
				"work_pattern_type": pattern, "shift_id": nullableID(roster.ShiftID.Int64),
				"check_in": nullableTimeValue(checkIn), "check_out": nullableTimeValue(checkOut),
				"time_scan_result": jsonObjectBytes(tsr), "review_status": reviewStatus,
				"updated_by": nullableID(uid),
			}
			// With Timpa the analysis is stale by definition: clear it so the
			// next Hitung Waktu Kerja recomputes from the new scan times.
			if overwrite {
				sets["status"] = nil
				sets["hari_kerja"] = nil
				sets["waktu_kerja"] = nil
				sets["overtime"] = nil
			}
			if err := h.updateManualDetect(old.ID, sets); err != nil {
				failed++
				continue
			}
			old.ReviewStatus = reviewStatus
			old.CheckIn = nullTimeValue(checkIn)
			old.CheckOut = nullTimeValue(checkOut)
			old.TimeScanResult = []byte(jsonObjectBytes(tsr))
			existing[key] = old
			updated++
		} else {
			res := h.deps.DB.Exec(`INSERT INTO att_manual_detect
				(uuid, employee_id, date, roster_id, work_pattern_id, work_pattern_type, shift_id,
				 check_in, check_out, time_scan_result, review_status, created_by, created_at, updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,NOW(),NOW())`,
				randomUUID(), emp.ID, dateStr, roster.ID, nullableID(roster.WorkPatternID.Int64),
				pattern, nullableID(roster.ShiftID.Int64),
				nullableTimeValue(checkIn), nullableTimeValue(checkOut), jsonObjectBytes(tsr), reviewStatus,
				nullableID(uid))
			if res.Error != nil {
				failed++
				continue
			}
			inserted++
		}
	}
	return map[string]int{"inserted": inserted, "updated": updated, "skipped": skipped, "failed": failed}
}

// collapseRostersByEmployeeDate keeps one roster per employee+date. Duplicate
// roster rows are resolved with the same precedence used by the schedule
// module: prefer a row with a shift, then the lowest id.
func collapseRostersByEmployeeDate(rosters []rosterRow) []rosterRow {
	grouped := make(map[string][]rosterRow, len(rosters))
	order := make([]string, 0, len(rosters))
	for _, r := range rosters {
		key := strconv.FormatInt(r.EmployeeID, 10) + "|" + r.Date
		if _, ok := grouped[key]; !ok {
			order = append(order, key)
		}
		grouped[key] = append(grouped[key], r)
	}
	out := make([]rosterRow, 0, len(order))
	for _, key := range order {
		if picked := pickRoster(grouped[key]); picked != nil {
			out = append(out, *picked)
		}
	}
	return out
}

// adjustOvernightManualCheckOut moves a manually typed check-out to the next
// day when the shift crosses midnight and that time sits before the shift
// starts (or before check-in). Log ids already carry their own date.
func adjustOvernightManualCheckOut(checkOut, checkIn, shiftStart *time.Time, overnight bool) *time.Time {
	if checkOut == nil || !overnight {
		return checkOut
	}
	ref := checkIn
	if ref == nil {
		ref = shiftStart
	}
	if ref == nil || !checkOut.Before(*ref) {
		return checkOut
	}
	next := checkOut.AddDate(0, 0, 1)
	return &next
}

func nullTimeValue(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}

func sameOptionalTime(t *time.Time, n sql.NullTime) bool {
	if t == nil {
		return !n.Valid
	}
	return n.Valid && t.Equal(n.Time)
}

// ─── POST /attendance/manual-sync/save ──────────────────────────────

func (h *handler) manualSyncSave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode  string           `json:"mode"`
		Items []map[string]any `json:"items"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.Items) == 0 {
		httpx.Validation(w, map[string][]string{"items": {"The items field is required."}})
		return
	}
	uid := currentUserID(r)
	saved := 0
	errs := []map[string]any{}
	savedIDs := []int64{}
	changedByDate := map[string][]int64{}
	for _, item := range body.Items {
		id := int64(toInt(item["id"]))
		rec, err := h.loadManualDetect(id)
		if err != nil {
			errs = append(errs, map[string]any{"id": id, "error": "record tidak ditemukan"})
			continue
		}
		inRaw := item["check_in_log_id"]
		outRaw := item["check_out_log_id"]
		checkIn := h.resolveManualTime(rec.Date, inRaw)
		checkOut := h.resolveManualTime(rec.Date, outRaw)
		manualIn, isManualIn := manualValue(inRaw)
		manualOut, isManualOut := manualValue(outRaw)

		// A manually typed check-out such as 02:00 on an overnight shift
		// belongs to the next calendar day, not to the morning of the shift.
		if isManualOut && checkOut != nil && h.shiftIsOvernight(rec.ShiftID) {
			var shiftStart *time.Time
			if checkIn == nil {
				shiftStart = h.shiftStartOn(rec.ShiftID, rec.Date)
			}
			checkOut = adjustOvernightManualCheckOut(checkOut, checkIn, shiftStart, true)
		}

		tsr := jsonBytesToMap(rec.TimeScanResult)
		if isManualIn {
			tsr["manual_in"] = manualIn
		} else {
			delete(tsr, "manual_in")
		}
		if isManualOut {
			tsr["manual_out"] = manualOut
		} else {
			delete(tsr, "manual_out")
		}
		timesChanged := !sameOptionalTime(checkIn, rec.CheckIn) || !sameOptionalTime(checkOut, rec.CheckOut)
		sets := map[string]any{
			"check_in": nullableTimeValue(checkIn), "check_out": nullableTimeValue(checkOut),
			"time_scan_result": jsonObjectBytes(tsr),
			"updated_by":       nullableID(uid),
		}
		if timesChanged {
			// Jam berubah → analisis dihitung ulang setelah update (status,
			// review, hari_kerja, waktu_kerja, overtime), sama seperti Hitung
			// Waktu Kerja untuk baris ini.
			changedByDate[rec.Date] = append(changedByDate[rec.Date], rec.EmployeeID)
		} else if v, ok := item["hari_kerja"]; ok {
			// Jam tetap: hanya hari_kerja yang bisa diubah manual; analisis
			// lama (status/review/waktu_kerja/overtime) dipertahankan.
			if v == nil || toString(v) == "" {
				sets["hari_kerja"] = nil
			} else {
				sets["hari_kerja"] = toFloat(v)
			}
		}
		if err := h.updateManualDetect(id, sets); err != nil {
			errs = append(errs, map[string]any{"id": id, "error": "gagal menyimpan"})
			continue
		}
		savedIDs = append(savedIDs, id)
		saved++
	}

	// Satu panggilan per tanggal untuk semua karyawan yang jamnya berubah pada
	// tanggal itu; applyWorktime menimpa seluruh kolom analisis baris tersebut.
	for date, empIDs := range changedByDate {
		h.applyWorktime(date, date, uniqueInt64(empIDs), uid)
	}

	items := make([]map[string]any, 0, len(savedIDs))
	for _, id := range savedIDs {
		fresh, err := h.loadManualDetect(id)
		if err != nil {
			continue
		}
		items = append(items, map[string]any{
			"id":            fresh.ID,
			"check_in":      nullableDateTime(fresh.CheckIn),
			"check_out":     nullableDateTime(fresh.CheckOut),
			"status":        nullableString(fresh.Status),
			"review_status": fresh.ReviewStatus,
			"hari_kerja":    nullableFloat(fresh.HariKerja),
			"waktu_kerja":   nullableInt(fresh.WaktuKerja),
			"overtime":      nullableInt(fresh.Overtime),
		})
	}

	success := len(errs) == 0
	msg := sprintf("%d record disimpan.", saved)
	if len(errs) > 0 {
		msg += sprintf(" %d gagal.", len(errs))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": success, "message": msg, "saved": saved, "errors": errs, "items": items,
	})
}

func (h *handler) shiftIsOvernight(id sql.NullInt64) bool {
	if !id.Valid {
		return false
	}
	var overnight bool
	if err := h.deps.DB.Raw(`SELECT is_overnight FROM sch_shifts WHERE id = ?`, id.Int64).Scan(&overnight).Error; err != nil {
		return false
	}
	return overnight
}

// shiftStartOn resolves a shift's work_hour_start on a given date. It is used
// as the reference when a manual check-out has no check-in to compare against.
func (h *handler) shiftStartOn(id sql.NullInt64, date string) *time.Time {
	if !id.Valid {
		return nil
	}
	var start sql.NullString
	h.deps.DB.Raw(`SELECT TIME_FORMAT(work_hour_start,'%H:%i:%s') FROM sch_shifts WHERE id = ?`, id.Int64).Scan(&start)
	if !start.Valid || start.String == "" {
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+start.String, time.Local)
	if err != nil {
		return nil
	}
	return &t
}

func manualValue(v any) (string, bool) {
	s := toString(v)
	if strings.HasPrefix(s, "manual:") {
		return strings.TrimPrefix(s, "manual:"), true
	}
	return "", false
}

func (h *handler) resolveManualTime(date string, v any) *time.Time {
	if v == nil {
		return nil
	}
	s := toString(v)
	if s == "" || s == "null" {
		return nil
	}
	if strings.HasPrefix(s, "manual:") {
		value := strings.TrimPrefix(s, "manual:")
		if len(value) == 5 {
			value += ":00"
		}
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+value, time.Local); err == nil {
			return &t
		}
		return nil
	}
	id := int64(toInt(v))
	var log rawLog
	if id > 0 {
		h.deps.DB.Raw(`SELECT id, scan_datetime FROM att_raw_logs WHERE id = ?`, id).Scan(&log)
		if !log.ScanDatetime.IsZero() {
			t := log.ScanDatetime
			return &t
		}
	}
	return nil
}

// ─── POST /attendance/manual-sync/push-prepare ──────────────────────

func (h *handler) manualSyncPushPrepare(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	periodID := int64(toInt(body["period_id"]))
	if periodID == 0 {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	startDate := toString(body["start_date"])
	if startDate == "" {
		startDate = pb.Start
	}
	endDate := toString(body["end_date"])
	if endDate == "" {
		endDate = pb.End
	}
	var workBaseID int64
	if v := toInt(body["work_base_id"]); v > 0 {
		workBaseID = int64(v)
	}

	if workBaseID == 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	if startDate > endDate || startDate < pb.Start || startDate > pb.End ||
		endDate < pb.Start || endDate > pb.End {
		httpx.Err(w, http.StatusUnprocessableEntity,
			sprintf("Rentang tanggal harus di dalam periode %s.", h.periodName(periodID)))
		return
	}
	employeeIDs := toIntSlice(body["employee_ids"])
	groupCodes := toStringSlice(body["group_codes"])
	if len(employeeIDs) == 0 && len(groupCodes) == 0 {
		httpx.Validation(w, map[string][]string{
			"employee_ids": {"Pilih karyawan atau group terlebih dahulu."},
		})
		return
	}
	if len(employeeIDs) > 0 {
		if msg := h.manualSyncMissingMembers(periodID, employeeIDs, workBaseID); msg != "" {
			httpx.Err(w, http.StatusUnprocessableEntity, msg)
			return
		}
	}
	if h.rejectPayrollLocked(w, periodID, workBaseID, employeeIDs) {
		return
	}
	h.syncLeaveIDs(startDate, endDate, workBaseID)
	scope := h.employeeIDsInPeriodMembership(periodID, workBaseID)
	if len(employeeIDs) > 0 {
		scope = intersectIDs(scope, employeeIDs)
	}
	if len(groupCodes) > 0 {
		scope = filterEmployeeIDsByGroupCodes(scope, h.periodGroupCodesByEmployee(periodID, workBaseID), groupCodes)
	}
	if len(scope) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Tidak ada karyawan anggota periode yang cocok dengan pilihan.")
		return
	}

	where := []string{"d.date >= ?", "d.date <= ?", "d.employee_id IN ?"}
	args := []any{startDate, endDate, scope}
	var records []manualDetectRow
	h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		roster_id, work_pattern_id, work_pattern_type, shift_id, leave_id, check_in, check_out,
		time_scan_result, status, review_status, hari_kerja, waktu_kerja, overtime,
		created_by, updated_by FROM att_manual_detect d WHERE `+
		strings.Join(where, " AND ")+` ORDER BY d.date, d.employee_id`, args...).Scan(&records)
	if len(records) == 0 {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"success": false, "message": "Tidak ada data manual detect untuk dipush.", "pushed": 0,
		})
		return
	}

	// Shift schedules for the rows.
	shiftIDs := []int64{}
	for _, rec := range records {
		if rec.ShiftID.Valid {
			shiftIDs = append(shiftIDs, rec.ShiftID.Int64)
		}
	}
	type shiftInfo struct {
		ID       int64          `gorm:"column:id"`
		Start    sql.NullString `gorm:"column:start_time"`
		End      sql.NullString `gorm:"column:end_time"`
		IsDayoff bool           `gorm:"column:is_dayoff"`
	}
	shifts := map[int64]shiftInfo{}
	if len(shiftIDs) > 0 {
		var rows []shiftInfo
		h.deps.DB.Raw(`SELECT id, TIME_FORMAT(work_hour_start,'%H:%i:%s') AS start_time,
			TIME_FORMAT(work_hour_end,'%H:%i:%s') AS end_time, is_dayoff FROM sch_shifts WHERE id IN ?`,
			uniqueInt64(shiftIDs)).Scan(&rows)
		for _, s := range rows {
			shifts[s.ID] = s
		}
	}

	// Leave types for the detected leave requests.
	leaveIDs := []int64{}
	for _, rec := range records {
		if rec.LeaveID.Valid {
			leaveIDs = append(leaveIDs, rec.LeaveID.Int64)
		}
	}
	leaveCodeByID := map[int64]string{}
	if len(leaveIDs) > 0 {
		var rows []struct {
			ID   int64  `gorm:"column:id"`
			Code string `gorm:"column:code"`
		}
		h.deps.DB.Raw(`SELECT r.id, LOWER(lt.code) AS code FROM leave_requests r
			JOIN leave_types lt ON lt.id = r.leave_type_id
			WHERE r.id IN ? AND r.deleted_at IS NULL`, uniqueInt64(leaveIDs)).Scan(&rows)
		for _, row := range rows {
			leaveCodeByID[row.ID] = row.Code
		}
	}

	holidays := h.holidaySet(startDate, endDate)
	pushed, skipped, missingAnalysis := 0, 0, 0
	errs := []map[string]any{}
	for _, rec := range records {
		var existing struct {
			ID       int64 `gorm:"column:id"`
			IsLocked bool  `gorm:"column:is_locked"`
		}
		h.deps.DB.Raw(`SELECT id, is_locked FROM att_prepares
			WHERE employee_id = ? AND date = ? AND deleted_at IS NULL LIMIT 1`,
			rec.EmployeeID, rec.Date).Scan(&existing)

		// Locked rows are never overwritten.
		if existing.ID > 0 && existing.IsLocked {
			skipped++
			continue
		}

		leaveCode := ""
		if rec.LeaveID.Valid {
			leaveCode = leaveCodeByID[rec.LeaveID.Int64]
		}
		pattern := strings.ToUpper(strings.TrimSpace(rec.WorkPatternType.String))
		offDay := pattern == "OFF" || pattern == "LIBUR"
		if rec.ShiftID.Valid {
			if s, ok := shifts[rec.ShiftID.Int64]; ok && s.IsDayoff {
				offDay = true
			}
		}

		review := rec.ReviewStatus
		if review == "" {
			review = "perhatian"
		}
		computed := rec.Status.Valid && strings.TrimSpace(rec.Status.String) != ""
		attStatus := ""
		if computed {
			attStatus = rec.Status.String
		} else {
			// The analysis has not run for this row: derive status the old way
			// and warn the user that the result is provisional.
			attStatus = "absent"
			if rec.CheckIn.Valid || rec.CheckOut.Valid {
				attStatus = "hadir"
			}
			missingAnalysis++
		}

		var ci, co any
		if leaveCode == "" {
			if rec.CheckIn.Valid {
				ci = rec.CheckIn.Time.Format("2006-01-02 15:04:05")
			}
			if rec.CheckOut.Valid {
				co = rec.CheckOut.Time.Format("2006-01-02 15:04:05")
			}
		}
		if !computed {
			if leaveCode != "" {
				attStatus = leaveCode
				review = "lengkap"
			} else if offDay {
				attStatus = "off"
				review = "lengkap"
			}
		}

		// Overtime hasil analisis manual diklasifikasikan dengan aturan yang sama
		// seperti Auto Sync: hari Minggu/libur → LM, hari kerja/Sabtu → overtime,
		// termasuk multiplier-nya (lm_count / overtime_count).
		overtimeValue := 0
		if rec.Overtime.Valid {
			overtimeValue = int(rec.Overtime.Int64)
		}
		var wpID *int64
		if rec.WorkPatternID.Valid {
			id := rec.WorkPatternID.Int64
			wpID = &id
		}
		calc := h.calculateManual(overtimeValue, wpID,
			holidays[rec.Date], isSundayStr(rec.Date), isSaturdayStr(rec.Date), pattern)
		lmValue, lmCountValue := calc.LM, calc.LMCount
		overtimeValueFinal, overtimeCountValue := calc.Overtime, calc.OvertimeCount

		var scheduleIn, scheduleOut any
		if rec.ShiftID.Valid {
			if s, ok := shifts[rec.ShiftID.Int64]; ok {
				scheduleIn = nullableString(s.Start)
				scheduleOut = nullableString(s.End)
			}
		}
		periodStart, periodEnd := h.periodBoundsFor(rec.Date)
		if existing.ID > 0 {
			sets := map[string]any{
				"check_in": ci, "check_out": co,
				"schedule_in": scheduleIn, "schedule_out": scheduleOut,
				"status": attStatus, "review_status": review,
				"periode_start": periodStart, "periode_end": periodEnd,
				"lm": lmValue, "lm_count": lmCountValue, "overtime": overtimeValueFinal, "overtime_count": overtimeCountValue,
			}
			// Hari kerja hasil analisis manual disalin apa adanya, termasuk
			// 0 (off/lembur) dan -1 (absen/izin) — jangan sampai tertimpa 1.
			if rec.HariKerja.Valid {
				sets["hari_kerja"] = rec.HariKerja.Float64
			}
			h.updatePreparedRow(existing.ID, sets)
		} else {
			hariKerja := 1.0
			if rec.HariKerja.Valid {
				hariKerja = rec.HariKerja.Float64
			}
			h.deps.DB.Exec(`INSERT INTO att_prepares
				(uuid, employee_id, date, periode_start, periode_end, check_in, check_out,
				 schedule_in, schedule_out, status, review_status, hari_kerja, lm, lm_count, overtime, overtime_count,
				 created_at, updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,NOW(),NOW())`,
				randomUUID(), rec.EmployeeID, rec.Date, periodStart, periodEnd, ci, co,
				scheduleIn, scheduleOut, attStatus, review, hariKerja,
				lmValue, lmCountValue, overtimeValueFinal, overtimeCountValue)
		}
		pushed++
	}
	success := len(errs) == 0
	msg := sprintf("%d record dipush ke att_prepares.", pushed)
	if skipped > 0 {
		msg += sprintf(" %d dilewati (terkunci/cuti/off).", skipped)
	}
	if missingAnalysis > 0 {
		msg += sprintf(" %d baris belum dihitung.", missingAnalysis)
	}
	if len(errs) > 0 {
		msg += sprintf(" %d gagal.", len(errs))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": success, "message": msg, "pushed": pushed, "skipped": skipped, "errors": errs,
	})
}

// ─── GET /attendance/manual-sync/groups ─────────────────────────────

func (h *handler) manualSyncGroups(w http.ResponseWriter, _ *http.Request) {
	var masters []struct {
		ID         int64  `gorm:"column:id"`
		GroupLabel string `gorm:"column:group_label"`
		Code       string `gorm:"column:code"`
		Name       string `gorm:"column:name"`
	}
	h.deps.DB.Raw(`SELECT id, group_label, code, name FROM employee_group_masters
		WHERE is_active = 1 AND deleted_at IS NULL ORDER BY group_label, name`).Scan(&masters)
	labels := []string{}
	seen := map[string]bool{}
	data := make([]map[string]any, 0, len(masters))
	for _, m := range masters {
		if !seen[m.GroupLabel] {
			seen[m.GroupLabel] = true
			labels = append(labels, m.GroupLabel)
		}
		data = append(data, map[string]any{
			"id": m.ID, "group_label": m.GroupLabel, "code": m.Code, "name": m.Name,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"labels": labels, "masters": data})
}
