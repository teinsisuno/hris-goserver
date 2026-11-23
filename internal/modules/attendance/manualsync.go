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
	ID              int64          `gorm:"column:id"`
	UUID            string         `gorm:"column:uuid"`
	EmployeeID      int64          `gorm:"column:employee_id"`
	Date            string         `gorm:"column:date"`
	RosterID        sql.NullInt64  `gorm:"column:roster_id"`
	WorkPatternID   sql.NullInt64  `gorm:"column:work_pattern_id"`
	WorkPatternType sql.NullString `gorm:"column:work_pattern_type"`
	ShiftID         sql.NullInt64  `gorm:"column:shift_id"`
	LeaveID         sql.NullInt64  `gorm:"column:leave_id"`
	CheckIn         sql.NullTime   `gorm:"column:check_in"`
	CheckOut        sql.NullTime   `gorm:"column:check_out"`
	TimeScanResult  []byte         `gorm:"column:time_scan_result"`
	Status          string         `gorm:"column:status"`
	CreatedBy       sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy       sql.NullInt64  `gorm:"column:updated_by"`
}

func (h *handler) loadManualDetect(id int64) (*manualDetectRow, error) {
	var rows []manualDetectRow
	err := h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		roster_id, work_pattern_id, work_pattern_type, shift_id, leave_id, check_in, check_out,
		time_scan_result, status, created_by, updated_by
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
		time_scan_result, status, created_by, updated_by
		FROM att_manual_detect WHERE date >= ? AND date <= ? ORDER BY employee_id, date`, start, end).Scan(&rows)
	return rows
}

// ─── Detection windows ──────────────────────────────────────────────

type detectWindow struct{ Start, End string }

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

func detectionGlobalBounds(config map[string]any) (string, string) {
	starts := []string{"05:00:00", "06:00:00"}
	ends := []string{"23:00:00", "19:00:00"}
	if raw, ok := config["detection_default"].(map[string]any); ok {
		if v := normalizeHour(toString(raw["start"])); v != nil {
			starts = append(starts, *v)
		}
		if v := normalizeHour(toString(raw["end"])); v != nil {
			ends = append(ends, *v)
		}
	}
	if windows, ok := config["detection_windows"].(map[string]any); ok {
		for _, fams := range windows {
			famMap, _ := fams.(map[string]any)
			for _, rule := range famMap {
				r, _ := rule.(map[string]any)
				if s := normalizeHour(toString(r["start"])); s != nil {
					starts = append(starts, *s)
				}
				if e := normalizeHour(toString(r["end"])); e != nil {
					ends = append(ends, *e)
				}
			}
		}
	}
	sort.Strings(starts)
	sort.Strings(ends)
	return starts[0], ends[len(ends)-1]
}

func detectionIsOvernight(start, end string) bool { return end <= start }

func detectionRangeForDate(date, start, end string) (time.Time, time.Time) {
	from, _ := time.ParseInLocation("2006-01-02 15:04:05", date+" "+start, time.Local)
	to, _ := time.ParseInLocation("2006-01-02 15:04:05", date+" "+end, time.Local)
	if detectionIsOvernight(start, end) {
		to = to.AddDate(0, 0, 1)
	}
	return from, to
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
	mode := q.Get("mode")
	if mode == "" {
		mode = "fetch"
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
	filters := map[string]any{
		"employee_id":  q.Get("employee_id"),
		"search":       q.Get("search"),
		"work_base_id": workBaseID,
		"group_codes":  q["group_codes[]"],
	}

	if mode == "display" {
		h.syncLeaveIDs(startDate, endDate, workBaseID)
		h.returnManualRecords(w, startDate, endDate, page, perPage, filters, nil)
		return
	}

	// Fetch mode: detect + upsert.
	rosterWhere := `r.deleted_at IS NULL AND r.date >= ? AND r.date <= ?`
	rosterArgs := []any{startDate, endDate}
	if workBaseID > 0 {
		rosterWhere += ` AND EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = r.employee_id AND wh.deleted_at IS NULL
			  AND wh.work_base_id = ? AND wh.start_date <= ?
			  AND (wh.end_date IS NULL OR wh.end_date >= ?))`
		rosterArgs = append(rosterArgs, workBaseID, endDate, startDate)
	}
	var rosters []rosterRow
	h.deps.DB.Raw(`SELECT r.id, r.employee_id, r.shift_id, r.work_pattern_id,
		DATE_FORMAT(r.date,'%Y-%m-%d') AS date, r.shift_code, r.work_pattern_type, r.external_code,
		r.is_holiday, r.is_sat, r.is_sun,
		s.external_code AS shift_external,
		TIME_FORMAT(s.work_hour_start,'%H:%i:%s') AS shift_work_start,
		TIME_FORMAT(s.work_hour_end,'%H:%i:%s') AS shift_work_end,
		TIME_FORMAT(s.check_in_start,'%H:%i:%s') AS check_in_start,
		TIME_FORMAT(s.check_in_end,'%H:%i:%s') AS check_in_end,
		TIME_FORMAT(s.check_out_start,'%H:%i:%s') AS check_out_start,
		TIME_FORMAT(s.check_out_end,'%H:%i:%s') AS check_out_end,
		TIME_FORMAT(s.check_out_overnight_start,'%H:%i:%s') AS check_out_ov_start,
		TIME_FORMAT(s.check_out_overnight_end,'%H:%i:%s') AS check_out_ov_end,
		s.is_overnight, s.tolerance_minutes, s.has_modifier, s.metadata AS shift_metadata, s.is_dayoff,
		w.employee_type AS wp_employee_type, w.code AS wp_code
		FROM sch_employee_shift_rosters r
		LEFT JOIN sch_shifts s ON s.id = r.shift_id
		LEFT JOIN sch_work_patterns w ON w.id = r.work_pattern_id
		WHERE `+rosterWhere+` ORDER BY r.date, r.employee_id, r.id`, rosterArgs...).Scan(&rosters)
	if len(rosters) == 0 {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"data":       []any{},
			"pagination": httpx.H{"current_page": 1, "per_page": perPage, "total": 0, "last_page": 0},
			"message":    "Tidak ada data roster untuk rentang ini.",
		})
		return
	}

	existing := map[string]manualDetectRow{}
	for _, row := range h.manualDetectsInRange(startDate, endDate) {
		existing[strconv.FormatInt(row.EmployeeID, 10)+"|"+row.Date] = row
	}

	config := h.pageConfig("manual-sync")
	boundsStart, boundsEnd := detectionGlobalBounds(config)
	windowStart := startDate + " " + boundsStart
	windowEnd := addDays(endDate, 1) + " " + boundsEnd
	logs := h.rawLogsBetween(windowStart, windowEnd)

	spill := boundsEnd
	logsIndex := map[string]map[string][]rawLog{}
	for _, log := range logs {
		code := log.EmployeeCode.String
		scanDate := log.ScanDatetime.Format(dateLayout)
		scanTime := log.ScanDatetime.Format("15:04:05")
		if logsIndex[scanDate] == nil {
			logsIndex[scanDate] = map[string][]rawLog{}
		}
		logsIndex[scanDate][code] = append(logsIndex[scanDate][code], log)
		if scanTime < spill {
			prev := addDays(scanDate, -1)
			if logsIndex[prev] == nil {
				logsIndex[prev] = map[string][]rawLog{}
			}
			logsIndex[prev][code] = append(logsIndex[prev][code], log)
		}
	}

	holidays := h.holidaySet(startDate, endDate)
	emps := h.employeesByIDs(uniqueInt64(employeeIDsFromRosters(rosters)))
	uid := currentUserID(r)
	inserted, updated, skipped := 0, 0, 0

	// Group by date preserving order.
	byDate := map[string][]rosterRow{}
	dateOrder := []string{}
	for _, r := range rosters {
		if _, ok := byDate[r.Date]; !ok {
			dateOrder = append(dateOrder, r.Date)
		}
		byDate[r.Date] = append(byDate[r.Date], r)
	}
	for _, dateStr := range dateOrder {
		isSunday := isSundayStr(dateStr)
		isHoliday := holidays[dateStr]
		dayLogs := logsIndex[dateStr]
		for _, roster := range byDate[dateStr] {
			emp, ok := emps[roster.EmployeeID]
			if !ok {
				continue
			}
			key := strconv.FormatInt(emp.ID, 10) + "|" + dateStr
			old, hasOld := existing[key]
			if hasOld && old.Status == "lengkap" {
				skipped++
				continue
			}
			patternType := roster.pattern()
			empCode := emp.nipOrCode()
			empLogs := dayLogs[empCode]

			wpType := roster.WPEmployeeType.String
			if wpType == "" {
				wpType = patternType
			}
			win := h.detectionWindow(config, wpType, roster.external())
			from, to := detectionRangeForDate(dateStr, win.Start, win.End)
			filteredLogs := []rawLog{}
			for _, log := range empLogs {
				if !log.ScanDatetime.Before(from) && !log.ScanDatetime.After(to) {
					filteredLogs = append(filteredLogs, log)
				}
			}

			allLogs := make([]map[string]any, 0, len(filteredLogs))
			for _, log := range filteredLogs {
				allLogs = append(allLogs, map[string]any{
					"raw_log_id": log.ID, "scan_datetime": log.ScanDatetime.Format("2006-01-02 15:04:05"),
					"scan_time": log.ScanDatetime.Format("15:04:05"), "machine_name": nullableString(log.MachineName),
				})
			}

			var autoDetect any
			var detectIn, detectOut *time.Time
			if len(filteredLogs) > 0 && roster.ShiftID.Valid {
				ci, co := h.detectForManualSync(filteredLogs, &roster, dateStr, isHoliday, isSunday, patternType, roster.external())
				detectIn, detectOut = ci, co
				autoDetect = map[string]any{
					"check_in_log_id":  findLogID(filteredLogs, ci),
					"check_in_time":    nullableTimeValue(ci),
					"check_out_log_id": findLogID(filteredLogs, co),
					"check_out_time":   nullableTimeValue(co),
					"method":           patternType,
				}
			}
			initialStatus := "perhatian"
			if detectIn != nil && detectOut != nil {
				initialStatus = "draft"
			}
			tsr := map[string]any{"all_logs": allLogs, "auto_detect": autoDetect}

			if hasOld {
				update := map[string]any{
					"roster_id": roster.ID, "work_pattern_type": patternType,
					"time_scan_result": jsonObjectBytes(tsr), "updated_by": nullableID(uid),
				}
				if roster.WorkPatternID.Valid {
					update["work_pattern_id"] = roster.WorkPatternID.Int64
				} else {
					update["work_pattern_id"] = nil
				}
				if roster.ShiftID.Valid {
					update["shift_id"] = roster.ShiftID.Int64
				} else {
					update["shift_id"] = nil
				}
				if !old.CheckIn.Valid && detectIn != nil {
					update["check_in"] = detectIn.Format("2006-01-02 15:04:05")
				}
				if !old.CheckOut.Valid && detectOut != nil {
					update["check_out"] = detectOut.Format("2006-01-02 15:04:05")
				}
				if old.Status != "lengkap" {
					update["status"] = initialStatus
				}
				h.updateManualDetect(old.ID, update)
				updated++
			} else {
				var ci, co any
				if detectIn != nil {
					ci = detectIn.Format("2006-01-02 15:04:05")
				}
				if detectOut != nil {
					co = detectOut.Format("2006-01-02 15:04:05")
				}
				h.deps.DB.Exec(`INSERT INTO att_manual_detect
					(uuid, employee_id, date, roster_id, work_pattern_id, work_pattern_type, shift_id,
					 check_in, check_out, time_scan_result, status, created_by, created_at, updated_at)
					VALUES (?,?,?,?,?,?,?,?,?,?,?,?,NOW(),NOW())`,
					randomUUID(), emp.ID, dateStr, roster.ID,
					nullableID(roster.WorkPatternID.Int64), patternType, nullableID(roster.ShiftID.Int64),
					ci, co, jsonObjectBytes(tsr), initialStatus, nullableID(uid))
				inserted++
			}
		}
	}

	h.returnManualRecords(w, startDate, endDate, page, perPage, filters, map[string]int{
		"inserted": inserted, "updated": updated, "skipped": skipped,
	})
}

func employeeIDsFromRosters(rosters []rosterRow) []int64 {
	out := []int64{}
	for _, r := range rosters {
		out = append(out, r.EmployeeID)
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

func (h *handler) updateManualDetect(id int64, sets map[string]any) {
	if len(sets) == 0 {
		return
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
	h.deps.DB.Exec("UPDATE att_manual_detect SET "+strings.Join(clauses, ", ")+", updated_at = NOW() WHERE id = ?", args...)
}

// returnManualRecords builds the paginated display payload.
func (h *handler) returnManualRecords(w http.ResponseWriter, startDate, endDate string, page, perPage int, filters map[string]any, fetchStats map[string]int) {
	var workBaseID int64
	if v, ok := filters["work_base_id"]; ok {
		workBaseID = int64(toInt(v))
	}
	where := []string{"d.date >= ?", "d.date <= ?"}
	args := []any{startDate, endDate}
	if workBaseID > 0 {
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
	groupCodes := toStringSlice(filters["group_codes"])
	if len(groupCodes) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(groupCodes)), ",")
		where = append(where, `EXISTS (SELECT 1 FROM employee_group_members gm
			JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
			WHERE gm.employee_id = d.employee_id AND gm.deleted_at IS NULL AND g.code IN (`+placeholders+`))`)
		for _, c := range groupCodes {
			args = append(args, c)
		}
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
			time_scan_result, status, created_by, updated_by
			FROM att_manual_detect WHERE employee_id IN ? AND date >= ? AND date <= ?
			ORDER BY employee_id, date`, recordArgs...).Scan(&records)
	}

	// Raw log refresh map.
	rawIDs := []int64{}
	for _, rec := range records {
		tsr := jsonBytesToMap(rec.TimeScanResult)
		if logs, ok := tsr["all_logs"].([]any); ok {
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
	empGroups := map[int64][]string{}
	var gmRows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
	}
	h.deps.DB.Raw(`SELECT gm.employee_id, g.code FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE gm.deleted_at IS NULL`).Scan(&gmRows)
	for _, row := range gmRows {
		empGroups[row.EmployeeID] = append(empGroups[row.EmployeeID], row.Code)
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
		win := h.detectionWindow(config, wpType, "")
		showNextDay := detectionIsOvernight(win.Start, win.End)

		logs := []map[string]any{}
		if rawLogs, ok := tsr["all_logs"].([]any); ok {
			for _, item := range rawLogs {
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
				logs = append(logs, m)
			}
		}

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
			rosterInfo = map[string]any{"id": rec.RosterID.Int64, "external_code": nil}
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
			"auto_detect":      autoDetect,
			"check_in":         nullableDateTime(rec.CheckIn),
			"check_out":        nullableDateTime(rec.CheckOut),
			"check_in_log_id":  ciLogID,
			"check_out_log_id": coLogID,
			"status":           rec.Status,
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
	if fetchStats != nil {
		resp["fetch_stats"] = fetchStats
		resp["message"] = sprintf("%d record baru, %d diperbarui, %d dilewati (sudah lengkap).",
			fetchStats["inserted"], fetchStats["updated"], fetchStats["skipped"])
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// syncLeaveIDs refreshes att_manual_detect.leave_id from approved leave days.
func (h *handler) syncLeaveIDs(start, end string, workBaseID int64) {
	leaveByDay := map[string]int64{}
	var rows []struct {
		EmployeeID     int64  `gorm:"column:employee_id"`
		Date           string `gorm:"column:date"`
		LeaveRequestID int64  `gorm:"column:leave_request_id"`
	}
	h.deps.DB.Raw(`SELECT d.employee_id, DATE_FORMAT(d.date,'%Y-%m-%d') AS date, d.leave_request_id
		FROM leave_request_days d JOIN leave_requests r ON r.id = d.leave_request_id
		WHERE d.date >= ? AND d.date <= ? AND r.status = 'approved' AND r.deleted_at IS NULL`,
		start, end).Scan(&rows)
	for _, row := range rows {
		leaveByDay[strconv.FormatInt(row.EmployeeID, 10)+"|"+row.Date] = row.LeaveRequestID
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
		h.deps.DB.Raw(`SELECT employee_id, COUNT(*) AS days FROM sch_employee_shift_rosters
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
	members := h.employeeIDsInPeriodMembership(periodID, wb)
	missing := []int64{}
	for _, id := range employeeIDs {
		if !containsID(members, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		emps := h.employeesByIDs(missing)
		labels := []string{}
		for _, id := range missing {
			if e, ok := emps[id]; ok {
				labels = append(labels, e.Name)
			} else {
				labels = append(labels, "#"+strconv.FormatInt(id, 10))
			}
		}
		sort.Strings(labels)
		listed := strings.Join(labels[:minInt(len(labels), 10)], ", ")
		if len(labels) > 10 {
			listed += sprintf(" dan %d lainnya", len(labels)-10)
		}
		httpx.Err(w, http.StatusUnprocessableEntity,
			sprintf("Karyawan berikut bukan anggota Karyawan Periode %s di buku ini: %s.",
				h.periodName(periodID), listed))
		return
	}

	stats := h.fetchManualSync(pb.Start, pb.End, startDate, endDate, wb, employeeIDs, overwrite, currentUserID(r))
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": sprintf("%d record baru, %d diperbarui, %d dilewati.",
			stats["inserted"], stats["updated"], stats["skipped"]),
		"stats": stats,
	})
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (h *handler) fetchManualSync(periodStart, periodEnd, startDate, endDate string, workBaseID int64, employeeIDs []int64, overwrite bool, uid int64) map[string]int {
	rosters := h.rostersInRange(employeeIDs, startDate, endDate)

	windowEnd := addDays(endDate, 1) + " 12:00:00"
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
		if log.ScanDatetime.Format("15:04:05") <= "12:00:00" {
			prev := addDays(scanDate, -1)
			if index[code][prev] == nil {
				index[code][prev] = []rawLog{}
			}
			index[code][prev] = append(index[code][prev], log)
		}
	}

	existing := map[string]manualDetectRow{}
	for _, row := range h.manualDetectsInRange(startDate, endDate) {
		existing[strconv.FormatInt(row.EmployeeID, 10)+"|"+row.Date] = row
	}
	config := h.pageConfig("manual-sync")
	emps := h.employeesByIDs(employeeIDs)

	inserted, updated, skipped := 0, 0, 0
	for _, roster := range rosters {
		emp, ok := emps[roster.EmployeeID]
		if !ok {
			continue
		}
		dateStr := roster.Date
		key := strconv.FormatInt(emp.ID, 10) + "|" + dateStr
		old, hasOld := existing[key]
		if hasOld && !overwrite && old.Status == "lengkap" {
			skipped++
			continue
		}
		candidates := []rawLog{}
		seen := map[int64]bool{}
		for _, code := range uniqueStrings([]string{emp.NIP.String, emp.EmployeeCode}) {
			for _, log := range index[code][dateStr] {
				if !seen[log.ID] {
					seen[log.ID] = true
					candidates = append(candidates, log)
				}
			}
		}
		sortRawLogs(candidates)

		rangeWin := h.detectionWindow(config, strOr(roster.WPEmployeeType.String, roster.pattern()), roster.external())
		logCandidates := candidates
		if !detectionIsOvernight(rangeWin.Start, rangeWin.End) {
			logCandidates = []rawLog{}
			for _, log := range candidates {
				if log.ScanDatetime.Format(dateLayout) == dateStr {
					logCandidates = append(logCandidates, log)
				}
			}
		}

		var detectIn, detectOut *time.Time
		if roster.ShiftID.Valid {
			detectIn, detectOut = h.detectionServiceDetect(candidates, &roster, dateStr, rangeWin)
		}
		allLogs := make([]map[string]any, 0, len(logCandidates))
		for _, log := range logCandidates {
			allLogs = append(allLogs, map[string]any{
				"raw_log_id": log.ID, "scan_datetime": log.ScanDatetime.Format("2006-01-02 15:04:05"),
				"scan_time": log.ScanDatetime.Format("15:04:05"), "machine_name": nullableString(log.MachineName),
			})
		}
		var autoDetect any
		if len(logCandidates) > 0 {
			autoDetect = map[string]any{
				"check_in_log_id": findLogID(logCandidates, detectIn), "check_in_time": nullableTimeValue(detectIn),
				"check_out_log_id": findLogID(logCandidates, detectOut), "check_out_time": nullableTimeValue(detectOut),
				"method": strOr(roster.WorkPatternType.String, "FIXED"),
			}
		}

		tsr := map[string]any{"all_logs": allLogs, "auto_detect": autoDetect}
		if hasOld {
			oldTSR := jsonBytesToMap(old.TimeScanResult)
			if v, ok := oldTSR["manual_in"]; ok {
				tsr["manual_in"] = v
			}
			if v, ok := oldTSR["manual_out"]; ok {
				tsr["manual_out"] = v
			}
		}

		var checkIn, checkOut *time.Time
		if !hasOld {
			checkIn, checkOut = detectIn, detectOut
		} else if overwrite {
			if manualIn, _ := tsr["manual_in"].(string); manualIn != "" && old.CheckIn.Valid {
				v := old.CheckIn.Time
				checkIn = &v
			} else {
				checkIn = detectIn
			}
			if manualOut, _ := tsr["manual_out"].(string); manualOut != "" && old.CheckOut.Valid {
				v := old.CheckOut.Time
				checkOut = &v
			} else {
				checkOut = detectOut
			}
		} else {
			if old.CheckIn.Valid {
				v := old.CheckIn.Time
				checkIn = &v
			} else {
				checkIn = detectIn
			}
			if old.CheckOut.Valid {
				v := old.CheckOut.Time
				checkOut = &v
			} else {
				checkOut = detectOut
			}
		}

		status := "perhatian"
		if checkIn != nil && checkOut != nil {
			status = "draft"
		}
		if status == "draft" && hasOld && old.Status == "lengkap" &&
			sameOptionalTime(checkIn, old.CheckIn) && sameOptionalTime(checkOut, old.CheckOut) {
			status = "lengkap"
		}

		if hasOld {
			h.updateManualDetect(old.ID, map[string]any{
				"roster_id": roster.ID, "work_pattern_id": nullableID(roster.WorkPatternID.Int64),
				"work_pattern_type": roster.WorkPatternType.String, "shift_id": nullableID(roster.ShiftID.Int64),
				"check_in": nullableTimeValue(checkIn), "check_out": nullableTimeValue(checkOut),
				"time_scan_result": jsonObjectBytes(tsr), "status": status, "updated_by": nullableID(uid),
			})
			updated++
		} else {
			h.deps.DB.Exec(`INSERT INTO att_manual_detect
				(uuid, employee_id, date, roster_id, work_pattern_id, work_pattern_type, shift_id,
				 check_in, check_out, time_scan_result, status, created_by, updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,NULL,NOW())`,
				randomUUID(), emp.ID, dateStr, roster.ID, nullableID(roster.WorkPatternID.Int64),
				roster.WorkPatternType.String, nullableID(roster.ShiftID.Int64),
				nullableTimeValue(checkIn), nullableTimeValue(checkOut), jsonObjectBytes(tsr), status)
			inserted++
		}
	}
	return map[string]int{"inserted": inserted, "updated": updated, "skipped": skipped}
}

func sameOptionalTime(t *time.Time, n sql.NullTime) bool {
	if t == nil {
		return !n.Valid
	}
	return n.Valid && t.Equal(n.Time)
}

// detectionServiceDetect mirrors ManualSync\DetectionService.
func (h *handler) detectionServiceDetect(logs []rawLog, shift *rosterRow, date string, win detectWindow) (*time.Time, *time.Time) {
	workStart := shift.workStart()
	workEnd := shift.workEnd()
	if workStart == nil || workEnd == nil {
		return nil, nil
	}
	from, to := detectionRangeForDate(date, win.Start, win.End)
	candidates := []rawLog{}
	for _, log := range logs {
		if !log.ScanDatetime.Before(from) && !log.ScanDatetime.After(to) {
			candidates = append(candidates, log)
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	targetIn, _ := time.ParseInLocation("2006-01-02 15:04:05", date+" "+*workStart, time.Local)
	targetOut, _ := time.ParseInLocation("2006-01-02 15:04:05", date+" "+*workEnd, time.Local)
	if shift.IsOvernight {
		targetOut = targetOut.AddDate(0, 0, 1)
	}
	bestIn := candidates[0]
	bestDiff := absDuration(bestIn.ScanDatetime.Sub(targetIn))
	for _, c := range candidates[1:] {
		if d := absDuration(c.ScanDatetime.Sub(targetIn)); d < bestDiff {
			bestIn, bestDiff = c, d
		}
	}
	var bestOut *rawLog
	for i := range candidates {
		c := candidates[i]
		if !c.ScanDatetime.After(bestIn.ScanDatetime) {
			continue
		}
		if bestOut == nil {
			bestOut = &candidates[i]
			continue
		}
		if absDuration(c.ScanDatetime.Sub(targetOut)) < absDuration(bestOut.ScanDatetime.Sub(targetOut)) {
			bestOut = &candidates[i]
		}
	}
	in := bestIn.ScanDatetime
	var out *time.Time
	if bestOut != nil {
		v := bestOut.ScanDatetime
		out = &v
	}
	return &in, out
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

		tsr := jsonBytesToMap(rec.TimeScanResult)
		manualIn, isManualIn := manualValue(inRaw)
		manualOut, isManualOut := manualValue(outRaw)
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
		status := "perhatian"
		if checkIn != nil && checkOut != nil {
			status = "lengkap"
		}
		h.updateManualDetect(id, map[string]any{
			"check_in": nullableTimeValue(checkIn), "check_out": nullableTimeValue(checkOut),
			"time_scan_result": jsonObjectBytes(tsr), "status": status, "updated_by": nullableID(uid),
		})
		saved++
	}
	success := len(errs) == 0
	msg := sprintf("%d record disimpan.", saved)
	if len(errs) > 0 {
		msg += sprintf(" %d gagal.", len(errs))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": success, "message": msg, "saved": saved, "errors": errs,
	})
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

	where := []string{"d.date >= ?", "d.date <= ?"}
	args := []any{startDate, endDate}
	if workBaseID > 0 {
		where = append(where, `EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = d.employee_id AND wh.deleted_at IS NULL
			  AND wh.work_base_id = ? AND wh.start_date <= ?
			  AND (wh.end_date IS NULL OR wh.end_date >= ?))`)
		args = append(args, workBaseID, endDate, startDate)
	}
	var records []manualDetectRow
	h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		roster_id, work_pattern_id, work_pattern_type, shift_id, leave_id, check_in, check_out,
		time_scan_result, status, created_by, updated_by FROM att_manual_detect d WHERE `+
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
		ID    int64          `gorm:"column:id"`
		Start sql.NullString `gorm:"column:start_time"`
		End   sql.NullString `gorm:"column:end_time"`
	}
	shifts := map[int64]shiftInfo{}
	if len(shiftIDs) > 0 {
		var rows []shiftInfo
		h.deps.DB.Raw(`SELECT id, TIME_FORMAT(work_hour_start,'%H:%i:%s') AS start_time,
			TIME_FORMAT(work_hour_end,'%H:%i:%s') AS end_time FROM sch_shifts WHERE id IN ?`,
			uniqueInt64(shiftIDs)).Scan(&rows)
		for _, s := range rows {
			shifts[s.ID] = s
		}
	}

	leaveCodes := h.leaveCodeSet()
	pushed, skipped := 0, 0
	errs := []map[string]any{}
	for _, rec := range records {
		var existing struct {
			ID       int64  `gorm:"column:id"`
			Status   string `gorm:"column:status"`
			IsLocked bool   `gorm:"column:is_locked"`
		}
		h.deps.DB.Raw(`SELECT id, status, is_locked FROM att_prepares
			WHERE employee_id = ? AND date = ? AND deleted_at IS NULL LIMIT 1`,
			rec.EmployeeID, rec.Date).Scan(&existing)

		// Locked rows are never overwritten.
		if existing.ID > 0 && existing.IsLocked {
			skipped++
			continue
		}
		// Leave/off rows keep their status; pushing times must not erase them.
		existingStatus := strings.ToLower(strings.TrimSpace(existing.Status))
		if existing.ID > 0 && (existingStatus == "off" || existingStatus == "libur" ||
			leaveCodes[existingStatus]) {
			skipped++
			continue
		}

		review := "cek"
		switch rec.Status {
		case "lengkap":
			review = "lengkap"
		case "perhatian":
			review = "perhatian"
		}
		attStatus := "absent"
		if rec.CheckIn.Valid || rec.CheckOut.Valid {
			attStatus = "hadir"
		}
		var scheduleIn, scheduleOut any
		if rec.ShiftID.Valid {
			if s, ok := shifts[rec.ShiftID.Int64]; ok {
				scheduleIn = nullableString(s.Start)
				scheduleOut = nullableString(s.End)
			}
		}
		periodStart, periodEnd := h.periodBoundsFor(rec.Date)
		if existing.ID > 0 {
			h.updatePreparedRow(existing.ID, map[string]any{
				"check_in": nullableTimeValue(timeOrNil(rec.CheckIn)), "check_out": nullableTimeValue(timeOrNil(rec.CheckOut)),
				"schedule_in": scheduleIn, "schedule_out": scheduleOut,
				"status": attStatus, "review_status": review,
				"periode_start": periodStart, "periode_end": periodEnd,
			})
		} else {
			var ci, co any
			if rec.CheckIn.Valid {
				ci = rec.CheckIn.Time.Format("2006-01-02 15:04:05")
			}
			if rec.CheckOut.Valid {
				co = rec.CheckOut.Time.Format("2006-01-02 15:04:05")
			}
			h.deps.DB.Exec(`INSERT INTO att_prepares
				(uuid, employee_id, date, periode_start, periode_end, check_in, check_out,
				 schedule_in, schedule_out, status, review_status, created_at, updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,NOW(),NOW())`,
				randomUUID(), rec.EmployeeID, rec.Date, periodStart, periodEnd, ci, co,
				scheduleIn, scheduleOut, attStatus, review)
		}
		pushed++
	}
	success := len(errs) == 0
	msg := sprintf("%d record dipush ke att_prepares.", pushed)
	if skipped > 0 {
		msg += sprintf(" %d dilewati (terkunci/cuti/off).", skipped)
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
