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

type rawLog struct {
	ID           int64          `gorm:"column:id"`
	Pin          sql.NullString `gorm:"column:pin"`
	EmployeeCode sql.NullString `gorm:"column:employee_code"`
	ScanDatetime time.Time      `gorm:"column:scan_datetime"`
	MachineName  sql.NullString `gorm:"column:machine_name"`
}

func (h *handler) rawLogsBetween(start, end string) []rawLog {
	var rows []rawLog
	h.deps.DB.Raw(`SELECT id, pin, employee_code, scan_datetime, machine_name
		FROM att_raw_logs WHERE scan_datetime BETWEEN ? AND ? ORDER BY scan_datetime`, start, end).Scan(&rows)
	return rows
}

// ─── AttendanceDayRules ──────────────────────────────────────────────

func workHours(start, end *string) (*string, *string) {
	s := normalizeHour(deref(start))
	e := normalizeHour(deref(end))
	if zeroHour(s) && zeroHour(e) {
		return nil, nil
	}
	return s, e
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (h *handler) statusFor(pattern string, hasTimes, isHoliday, isSunday bool, external string) string {
	if hasTimes {
		return "hadir"
	}
	if pattern == "SHIFT" || pattern == "LONGSHIFT" {
		if external == "L" || external == "M" {
			return "off"
		}
		return "absent"
	}
	if isHoliday {
		return "libur"
	}
	if isSunday {
		return "off"
	}
	if external == "L" || external == "M" {
		return "off"
	}
	return "absent"
}

// ─── POST /attendance/prepare/sync ───────────────────────────────────

func (h *handler) prepareSync(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"start_date": {"The start date field is required."}})
		return
	}
	startDate := toString(body["start_date"])
	endDate := toString(body["end_date"])
	if startDate == "" {
		httpx.Validation(w, map[string][]string{"start_date": {"The start date field is required."}})
		return
	}
	if endDate == "" || endDate < startDate {
		httpx.Validation(w, map[string][]string{"end_date": {"The end date field must be a date after or equal to start date."}})
		return
	}
	var employeeID *int64
	if v := toInt(body["employee_id"]); v > 0 {
		n := int64(v)
		employeeID = &n
	}
	var workBaseID *int64
	if v := toInt(body["work_base_id"]); v > 0 {
		n := int64(v)
		workBaseID = &n
	}

	// R8/R9: the whole range must live inside one pay period.
	var period struct {
		ID int64 `gorm:"column:id"`
	}
	err := h.deps.DB.Raw(`SELECT id FROM pay_periods WHERE start_date <= ? AND end_date >= ?
		AND deleted_at IS NULL ORDER BY start_date LIMIT 1`, startDate, endDate).Scan(&period).Error
	if err != nil || period.ID == 0 {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"success": false,
			"message": "Rentang sync harus berada dalam satu periode gaji yang terdaftar.",
		})
		return
	}

	result := h.syncPeriod(startDate, endDate, employeeID, workBaseID)
	success := result["failed"] == 0 && result["processed"].(int) > 0

	message := ""
	if success {
		message = fmtSprintf("Sync selesai. %d baru, %d diperbarui, %d tetap.",
			result["inserted"], result["updated"], result["unchanged"])
	} else if result["processed"].(int) == 0 {
		message = "Tidak ada baris yang diproses. Periksa keanggotaan Karyawan Periode, roster, dan rentang tanggal."
	} else {
		message = fmtSprintf("Sync selesai dengan %d baris gagal.", result["failed"])
	}

	extra := []string{}
	for _, pair := range [][2]any{
		{"terkunci", result["skipped_locked"]},
		{"masa depan", result["skipped_future"]},
		{"non-anggota", result["skipped_not_member"]},
		{"tanpa periode", result["skipped_no_period"]},
		{"tanpa roster", result["rows_without_roster"]},
		{"roster ganda", result["duplicate_rosters"]},
		{"tanpa NIP", result["employees_without_nip"]},
	} {
		if toInt(pair[1]) > 0 {
			extra = append(extra, fmtSprintf("%s %d", pair[0], pair[1]))
		}
	}
	if len(extra) > 0 {
		message += " Dilewati: " + strings.Join(extra, ", ") + "."
	}
	if errs, ok := result["errors"].([]map[string]any); ok && len(errs) > 0 {
		samples := []string{}
		for i, e := range errs {
			if i >= 3 {
				break
			}
			samples = append(samples, fmtSprintf("karyawan #%d %s: %s", e["employee_id"], e["date"], e["error"]))
		}
		message += " Contoh gagal: " + strings.Join(samples, "; ")
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"success": success, "message": message, "data": result})
}

func fmtSprintf(format string, args ...any) string {
	// small indirection keeps the fmt import local to one helper
	return sprintf(format, args...)
}

// ─── Sync engine ─────────────────────────────────────────────────────

func (h *handler) syncPeriod(startDate, endDate string, employeeID, workBaseID *int64) map[string]any {
	summary := map[string]any{
		"processed": 0, "inserted": 0, "updated": 0, "unchanged": 0,
		"skipped_locked": 0, "skipped_future": 0, "skipped_not_member": 0,
		"skipped_no_period": 0, "rows_without_roster": 0, "duplicate_rosters": 0,
		"employees_without_nip": 0, "failed": 0, "errors": []map[string]any{},
	}
	inc := func(key string, n int) { summary[key] = summary[key].(int) + n }
	errs := []map[string]any{}

	// Pay periods overlapping the range.
	type periodRow struct {
		ID        int64  `gorm:"column:id"`
		StartDate string `gorm:"column:start_date"`
		EndDate   string `gorm:"column:end_date"`
	}
	var periods []periodRow
	h.deps.DB.Raw(`SELECT id, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date
		FROM pay_periods WHERE start_date <= ? AND end_date >= ? AND deleted_at IS NULL
		ORDER BY start_date`, endDate, startDate).Scan(&periods)

	periodByDate := map[string]periodRow{}
	for _, p := range periods {
		cs, ok1 := parseDate(maxStr(p.StartDate, startDate))
		ce, ok2 := parseDate(minStr(p.EndDate, endDate))
		if !ok1 || !ok2 {
			continue
		}
		for d := cs; !d.After(ce); d = d.AddDate(0, 0, 1) {
			periodByDate[d.Format(dateLayout)] = p
		}
	}
	periodEnd := endDate
	if p, ok := periodByDate[startDate]; ok {
		periodEnd = p.EndDate
	}
	capDate := minStr(endDate, periodEnd, today())

	// Period membership (S15).
	membersByPeriod := map[int64][]int64{}
	allMemberIDs := []int64{}
	for _, p := range periods {
		q := `SELECT DISTINCT m.employee_id FROM employee_period_members m
			JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
			WHERE m.pay_period_id = ?`
		args := []any{p.ID}
		if workBaseID != nil {
			q += ` AND m.work_base_id = ?`
			args = append(args, *workBaseID)
		}
		if employeeID != nil {
			q += ` AND m.employee_id = ?`
			args = append(args, *employeeID)
		}
		var ids []int64
		h.deps.DB.Raw(q, args...).Scan(&ids)
		membersByPeriod[p.ID] = ids
		allMemberIDs = append(allMemberIDs, ids...)
	}
	allMemberIDs = uniqueInt64(allMemberIDs)
	emps := h.employeesByIDs(allMemberIDs)
	employeesWithoutNIP := 0
	for _, e := range emps {
		if strings.TrimSpace(e.nipOrCode()) == "" {
			employeesWithoutNIP++
		}
	}
	summary["employees_without_nip"] = employeesWithoutNIP

	startT, _ := parseDate(startDate)
	capT, _ := parseDate(capDate)
	if startT.After(capT) {
		return summary
	}

	// Preload rosters, logs, holidays, leaves, existing prepares.
	rosters := h.rostersInRange(allMemberIDs, startDate, capDate)
	rosterByDateEmp := map[string]map[int64][]rosterRow{}
	for _, r := range rosters {
		if rosterByDateEmp[r.Date] == nil {
			rosterByDateEmp[r.Date] = map[int64][]rosterRow{}
		}
		rosterByDateEmp[r.Date][r.EmployeeID] = append(rosterByDateEmp[r.Date][r.EmployeeID], r)
	}

	// Rosters of non-members (reported only).
	if len(allMemberIDs) > 0 {
		q := `SELECT r.employee_id, DATE_FORMAT(r.date,'%Y-%m-%d') AS date
			FROM sch_employee_shift_rosters r WHERE r.deleted_at IS NULL
			  AND r.date >= ? AND r.date <= ? AND r.employee_id NOT IN ?`
		args := []any{startDate, capDate, allMemberIDs}
		if employeeID != nil {
			q += ` AND r.employee_id = ?`
			args = append(args, *employeeID)
		}
		if workBaseID != nil {
			q += ` AND EXISTS (SELECT 1 FROM employee_work_histories wh
				WHERE wh.employee_id = r.employee_id AND wh.deleted_at IS NULL
				  AND wh.work_base_id = ? AND wh.start_date <= ?
				  AND (wh.end_date IS NULL OR wh.end_date >= ?))`
			args = append(args, *workBaseID, capDate, startDate)
		}
		var rows []struct {
			EmployeeID int64  `gorm:"column:employee_id"`
			Date       string `gorm:"column:date"`
		}
		h.deps.DB.Raw(q, args...).Scan(&rows)
		seen := map[string]bool{}
		for _, r := range rows {
			seen[strconv.FormatInt(r.EmployeeID, 10)+"|"+r.Date] = true
		}
		summary["skipped_not_member"] = len(seen)
	}

	holidays := h.holidaySet(startDate, capDate)
	leaveMap := map[string]leaveDay{}
	for _, d := range h.leaveDaysInRange(allMemberIDs, startDate, capDate) {
		leaveMap[strconv.FormatInt(d.EmployeeID, 10)+"|"+d.Date] = d
	}

	logsByPinDate := map[string]map[string][]rawLog{}
	if len(allMemberIDs) > 0 {
		logs := h.rawLogsBetween(startDate+" 00:00:00", addDays(capDate, 1)+" 23:59:59")
		for _, log := range logs {
			pin := strings.TrimSpace(log.Pin.String)
			if pin == "" {
				continue
			}
			d := log.ScanDatetime.Format(dateLayout)
			if logsByPinDate[pin] == nil {
				logsByPinDate[pin] = map[string][]rawLog{}
			}
			logsByPinDate[pin][d] = append(logsByPinDate[pin][d], log)
		}
	}

	existing := map[string]*prepareRow{}
	if len(allMemberIDs) > 0 {
		var rows []prepareRow
		h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
			WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL`,
			allMemberIDs, startDate, capDate).Scan(&rows)
		for i := range rows {
			existing[strconv.FormatInt(rows[i].EmployeeID, 10)+"|"+rows[i].Date] = &rows[i]
		}
	}

	cursor, _ := parseDate(startDate)
	last, _ := parseDate(endDate)
	for !cursor.After(last) {
		dateStr := cursor.Format(dateLayout)
		if dateStr > capDate {
			inc("skipped_future", int(last.Sub(cursor).Hours()/24)+1)
			break
		}
		p, hasPeriod := periodByDate[dateStr]
		if !hasPeriod {
			inc("skipped_no_period", 1)
			cursor = cursor.AddDate(0, 0, 1)
			continue
		}
		for _, memberID := range membersByPeriod[p.ID] {
			emp, ok := emps[memberID]
			if !ok {
				continue
			}
			rosterRows := rosterByDateEmp[dateStr][memberID]
			if len(rosterRows) > 1 {
				inc("duplicate_rosters", 1)
			}
			roster := pickRoster(rosterRows)
			key := strconv.FormatInt(memberID, 10) + "|" + dateStr
			res, err := h.processPreparedRow(emp, dateStr, roster, p.StartDate, p.EndDate, logsByPinDate, leaveMap, holidays, existing[key])
			if err != nil {
				inc("failed", 1)
				if len(errs) < 10 {
					errs = append(errs, map[string]any{"employee_id": memberID, "date": dateStr, "error": err.Error()})
				}
				continue
			}
			switch res {
			case "locked":
				inc("skipped_locked", 1)
			case "inserted":
				inc("inserted", 1)
			case "updated":
				inc("updated", 1)
			default:
				inc("unchanged", 1)
			}
			if roster == nil && res != "locked" && res != "unchanged" {
				inc("rows_without_roster", 1)
			}
		}
		cursor = cursor.AddDate(0, 0, 1)
	}

	summary["processed"] = toInt(summary["inserted"]) + toInt(summary["updated"]) + toInt(summary["unchanged"])
	summary["errors"] = errs
	return summary
}

func (h *handler) processPreparedRow(
	emp employeeRow,
	dateStr string,
	roster *rosterRow,
	periodStart, periodEnd string,
	logsByPinDate map[string]map[string][]rawLog,
	leaveMap map[string]leaveDay,
	holidays map[string]bool,
	current *prepareRow,
) (string, error) {
	if current != nil && current.IsLocked {
		return "locked", nil
	}

	pattern := roster.pattern()
	external := roster.external()
	isHoliday := holidays[dateStr]
	if roster != nil && roster.IsHoliday {
		isHoliday = true
	}
	isSunday := isSundayStr(dateStr)
	if roster != nil && roster.IsSun {
		isSunday = true
	}

	pin := strings.TrimSpace(emp.nipOrCode())
	dayLogs := []rawLog{}
	if pin != "" {
		dayLogs = append(dayLogs, logsByPinDate[pin][dateStr]...)
	}
	if roster != nil && roster.IsOvernight {
		next := addDays(dateStr, 1)
		dayLogs = append(dayLogs, logsByPinDate[pin][next]...)
		sort.Slice(dayLogs, func(i, j int) bool { return dayLogs[i].ScanDatetime.Before(dayLogs[j].ScanDatetime) })
	}

	leave, hasLeave := leaveMap[strconv.FormatInt(emp.ID, 10)+"|"+dateStr]
	leaveStatus := ""
	halfDay := false
	if !isHoliday && !isSunday && hasLeave && leave.Portion > 0 {
		if leave.Portion >= 1 {
			leaveStatus = leave.Code
		} else {
			halfDay = true
		}
	}

	var checkIn, checkOut *time.Time
	status := "absent"
	review := "cek"
	hasTimes := false
	leaveFinal := false

	if leaveStatus != "" {
		status = leaveStatus
		leaveFinal = true
		review = "lengkap"
	} else {
		ci, co := h.detectForPattern(dayLogs, roster, dateStr, isHoliday, isSunday, pattern, external)
		checkIn, checkOut = ci, co
		hasTimes = checkIn != nil || checkOut != nil
		if halfDay {
			if hasTimes {
				status = "hadir"
			} else {
				status = leave.Code
				leaveFinal = true
			}
		} else {
			status = h.statusFor(pattern, hasTimes, isHoliday, isSunday, external)
		}
		if current != nil && current.Status == "lembur" && status == "hadir" {
			status = "lembur"
		}
		review = h.syncReview(current, status, checkIn, checkOut, len(dayLogs), leaveFinal, false)
	}

	scheduleIn, scheduleOut := (*string)(nil), (*string)(nil)
	if roster != nil {
		scheduleIn = roster.workStart()
		scheduleOut = roster.workEnd()
		if roster.HasModifier && checkIn != nil && roster.ShiftMetadata.Valid {
			meta := jsonStringToMap(roster.ShiftMetadata.String)
			if toBool(meta["is_special"]) && toString(meta["special_hour_start"]) != "" {
				normalStart := toString(meta["work_hour_start"])
				if normalStart == "" {
					normalStart = deref(scheduleIn)
				}
				ns, _ := parseDateTime(dateStr + " " + normalStart)
				ss, errSS := parseDateTime(dateStr + " " + toString(meta["special_hour_start"]))
				if errSS == nil {
					nt, _ := time.ParseInLocation("2006-01-02 15:04:05", ns, time.Local)
					st, _ := time.ParseInLocation("2006-01-02 15:04:05", ss, time.Local)
					if absDuration(checkIn.Sub(st)) < absDuration(checkIn.Sub(nt)) {
						v := toString(meta["special_hour_start"])
						scheduleIn = &v
						if v2 := toString(meta["special_hour_end"]); v2 != "" {
							scheduleOut = &v2
						}
					}
				}
			}
		}
	}

	values := map[string]any{
		"check_in":     nullableTimeValue(checkIn),
		"check_out":    nullableTimeValue(checkOut),
		"schedule_in":  nullableTimePtr(scheduleIn),
		"schedule_out": nullableTimePtr(scheduleOut),
		"status":       status,
	}
	notes := h.notesFor(halfDay, checkIn, checkOut, current)

	if current == nil {
		cols := []string{"uuid", "employee_id", "date", "periode_start", "periode_end",
			"check_in", "check_out", "schedule_in", "schedule_out", "status",
			"late_minutes", "lm", "lm_count", "overtime", "overtime_count",
			"review_status", "notes", "created_at", "updated_at"}
		vals := []any{randomUUID(), emp.ID, dateStr, periodStart, periodEnd,
			values["check_in"], values["check_out"], values["schedule_in"], values["schedule_out"], status,
			0, 0, 0, 0, 0, review, sqlNullableString(notes), nowString(), nowString()}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")
		if err := h.deps.DB.Exec("INSERT INTO att_prepares ("+strings.Join(cols, ",")+") VALUES ("+placeholders+")", vals...).Error; err != nil {
			return "", err
		}
		return "inserted", nil
	}

	changed := current.Status != status ||
		!sameTime(current.CheckIn, checkIn) || !sameTime(current.CheckOut, checkOut) ||
		timePtrString(current.ScheduleIn) != timeStrValue(scheduleIn) ||
		timePtrString(current.ScheduleOut) != timeStrValue(scheduleOut)
	periodChanged := timePtrString(current.PeriodeStart) != periodStart || timePtrString(current.PeriodeEnd) != periodEnd
	currentNotes := ""
	if current != nil {
		currentNotes = current.Notes.String
	}
	notesChanged := notes != currentNotes

	if !changed && !periodChanged && !notesChanged {
		return "unchanged", nil
	}

	sets := map[string]any{}
	if changed {
		sets["check_in"] = values["check_in"]
		sets["check_out"] = values["check_out"]
		sets["schedule_in"] = values["schedule_in"]
		sets["schedule_out"] = values["schedule_out"]
		sets["status"] = status
		sets["late_minutes"] = 0
		sets["lm"] = 0
		sets["lm_count"] = 0
		sets["overtime"] = 0
		sets["overtime_count"] = 0
		sets["review_status"] = h.syncReview(current, status, checkIn, checkOut, len(dayLogs), leaveFinal, true)
	}
	if periodChanged {
		sets["periode_start"] = periodStart
		sets["periode_end"] = periodEnd
	}
	if notesChanged {
		sets["notes"] = sqlNullableString(notes)
	}
	h.updatePreparedRow(current.ID, sets)
	return "updated", nil
}

func (h *handler) syncReview(current *prepareRow, status string, checkIn, checkOut *time.Time, logCount int, isLeave, valuesChanged bool) string {
	if current != nil {
		switch current.ReviewStatus {
		case "perhatian", "tidak_lengkap", "under_hour", "over_hour":
			return current.ReviewStatus
		}
	}
	if logCount > 0 && checkIn == nil && checkOut == nil {
		return "perhatian"
	}
	if isLeave || status == "libur" || status == "off" {
		return "lengkap"
	}
	if status == "hadir" {
		if checkIn != nil && checkOut != nil {
			if valuesChanged {
				return "cek"
			}
			return "lengkap"
		}
	}
	return "cek"
}

func (h *handler) notesFor(halfDay bool, checkIn, checkOut *time.Time, current *prepareRow) string {
	if !halfDay || (checkIn == nil && checkOut == nil) {
		if current != nil {
			return current.Notes.String
		}
		return ""
	}
	existing := ""
	if current != nil {
		existing = current.Notes.String
	}
	if strings.Contains(existing, "Cuti setengah hari") {
		return existing
	}
	if existing != "" {
		return existing + "\nCuti setengah hari"
	}
	return "Cuti setengah hari"
}

// ─── Detectors ───────────────────────────────────────────────────────

func (h *handler) detectForPattern(logs []rawLog, shift *rosterRow, dateStr string, isHoliday, isSunday bool, pattern, external string) (*time.Time, *time.Time) {
	switch pattern {
	case "FLEX-SHIFT":
		if isSunday || isHoliday {
			return h.detectFlexShiftHoliday(logs, shift, dateStr, isHoliday, isSunday)
		}
		return h.detectShiftWorker(logs, shift, dateStr)
	default:
		return h.detectShiftWorker(logs, shift, dateStr)
	}
}

func (h *handler) detectShiftWorker(logs []rawLog, shift *rosterRow, dateStr string) (*time.Time, *time.Time) {
	if shift == nil {
		if len(logs) == 0 {
			return nil, nil
		}
		ci := logs[0].ScanDatetime
		var co *time.Time
		if len(logs) > 1 {
			v := logs[len(logs)-1].ScanDatetime
			co = &v
		}
		return &ci, co
	}
	ciLog := h.findLogInWindow(logs, dateStr, shift.CheckInStart, shift.CheckInEnd, shift.ShiftWorkStart, false)
	var coLog *rawLog
	if shift.IsOvernight {
		coLog = h.findLogInWindow(logs, dateStr, shift.CheckOutOvStart, shift.CheckOutOvEnd, shift.ShiftWorkEnd, true)
	} else {
		coLog = h.findLogInWindow(logs, dateStr, shift.CheckOutStart, shift.CheckOutEnd, shift.ShiftWorkEnd, false)
	}
	var ci, co *time.Time
	if ciLog != nil {
		v := ciLog.ScanDatetime
		ci = &v
	}
	if coLog != nil && (ciLog == nil || coLog.ID != ciLog.ID) {
		v := coLog.ScanDatetime
		co = &v
	}
	return ci, co
}

func (h *handler) findLogInWindow(logs []rawLog, dateStr string, startS, endS, targetS sql.NullString, isOvernight bool) *rawLog {
	if !startS.Valid || !endS.Valid || len(logs) == 0 {
		return nil
	}
	st := combineHHMMSS(startS.String)
	en := combineHHMMSS(endS.String)
	if st == "" || en == "" {
		return nil
	}
	start, err1 := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" "+st, time.Local)
	end, err2 := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" "+en, time.Local)
	if err1 != nil || err2 != nil {
		return nil
	}
	if end.Before(start) {
		end = end.AddDate(0, 0, 1)
	}
	if isOvernight && start.Hour() < 12 {
		start = start.AddDate(0, 0, 1)
		end = end.AddDate(0, 0, 1)
	}
	candidates := []rawLog{}
	for _, log := range logs {
		if !log.ScanDatetime.Before(start) && !log.ScanDatetime.After(end) {
			candidates = append(candidates, log)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) == 1 {
		return &candidates[0]
	}
	if targetS.Valid {
		target, err := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" "+combineHHMMSS(targetS.String), time.Local)
		if err == nil {
			if isOvernight && target.Hour() < 12 {
				target = target.AddDate(0, 0, 1)
			}
			best := candidates[0]
			bestDiff := absDuration(best.ScanDatetime.Sub(target))
			for _, c := range candidates[1:] {
				if d := absDuration(c.ScanDatetime.Sub(target)); d < bestDiff {
					best, bestDiff = c, d
				}
			}
			return &best
		}
	}
	return &candidates[0]
}

func combineHHMMSS(v string) string {
	n := normalizeHour(v)
	if n == nil {
		return ""
	}
	return *n
}

func (h *handler) detectFlexShiftHoliday(logs []rawLog, shift *rosterRow, dateStr string, isHoliday, isSunday bool) (*time.Time, *time.Time) {
	meta := map[string]any{}
	if shift != nil && shift.ShiftMetadata.Valid {
		meta = jsonStringToMap(shift.ShiftMetadata.String)
	}
	holidayInStart := strOr(toString(meta["holiday_check_in_start"]), "05:50:00")
	holidayInTarget := strOr(toString(meta["holiday_check_in_target"]), "10:00:00")
	holidayOutTarget := strOr(toString(meta["holiday_check_out_target"]), "19:00:00")
	maxHours := toInt(meta["holiday_max_work_hours"])
	if maxHours == 0 {
		maxHours = 11
	}

	ciLog := h.findLogAfterTime(logs, dateStr, holidayInStart, holidayInTarget)
	var ci, co *time.Time
	if ciLog != nil {
		v := ciLog.ScanDatetime
		ci = &v
		maxCheckOut := ciLog.ScanDatetime.Add(time.Duration(maxHours) * time.Hour)
		candidates := []rawLog{}
		for _, log := range logs {
			if log.ScanDatetime.After(*ci) && !log.ScanDatetime.After(maxCheckOut) {
				candidates = append(candidates, log)
			}
		}
		if len(candidates) > 0 {
			best := h.findClosestToTarget(candidates, dateStr, holidayOutTarget)
			if best != nil {
				v2 := best.ScanDatetime
				co = &v2
			}
		}
	}
	return ci, co
}

func (h *handler) findLogAfterTime(logs []rawLog, dateStr, afterTime, targetTime string) *rawLog {
	if len(logs) == 0 {
		return nil
	}
	after, err := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" "+combineHHMMSS(afterTime), time.Local)
	if err != nil {
		return nil
	}
	candidates := []rawLog{}
	for _, log := range logs {
		if log.ScanDatetime.After(after) {
			candidates = append(candidates, log)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) == 1 || targetTime == "" {
		return &candidates[0]
	}
	return h.findClosestToTarget(candidates, dateStr, targetTime)
}

func (h *handler) findClosestToTarget(logs []rawLog, dateStr, targetTime string) *rawLog {
	if len(logs) == 0 || targetTime == "" {
		return nil
	}
	target, err := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" "+combineHHMMSS(targetTime), time.Local)
	if err != nil {
		return nil
	}
	best := logs[0]
	bestDiff := absDuration(best.ScanDatetime.Sub(target))
	for _, c := range logs[1:] {
		if d := absDuration(c.ScanDatetime.Sub(target)); d < bestDiff {
			best, bestDiff = c, d
		}
	}
	return &best
}

// detectForManualSync is the public wrapper used by Manual Sync.
func (h *handler) detectForManualSync(logs []rawLog, shift *rosterRow, dateStr string, isHoliday, isSunday bool, pattern, external string) (*time.Time, *time.Time) {
	return h.detectForPattern(logs, shift, dateStr, isHoliday, isSunday, pattern, external)
}

// ─── Small helpers ──────────────────────────────────────────────────

func uniqueInt64(in []int64) []int64 {
	seen := map[int64]bool{}
	out := []int64{}
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func minStr(vals ...string) string {
	out := ""
	for _, v := range vals {
		if out == "" || v < out {
			out = v
		}
	}
	return out
}

func maxStr(vals ...string) string {
	out := ""
	for _, v := range vals {
		if v > out {
			out = v
		}
	}
	return out
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func nullableTimeValue(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02 15:04:05")
}

func nullableTimePtr(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func timeStrValue(s *string) string {
	if s == nil {
		return ""
	}
	n := normalizeHour(*s)
	if n == nil {
		return ""
	}
	return *n
}

func timePtrString(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	n := normalizeHour(v.String)
	if n == nil {
		return ""
	}
	return *n
}

func sameTime(current sql.NullTime, incoming *time.Time) bool {
	if !current.Valid {
		return incoming == nil
	}
	if incoming == nil {
		return false
	}
	return current.Time.Unix() == incoming.Unix()
}

func sqlNullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullStr(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

func strOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
