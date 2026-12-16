package attendance

import (
	"database/sql"
	"strconv"
	"strings"
	"time"
)

// autoSyncKey is the employee|date map key shared by the auto-sync engines.
func autoSyncKey(empID int64, date string) string {
	return strconv.FormatInt(empID, 10) + "|" + date
}

// autoSyncScheduleFor mirrors the schedule/out derivation in sync.go's
// processPreparedRow: roster shift hours, adjusted for a special shift hour
// when the first scan is closer to it.
func autoSyncScheduleFor(roster *rosterRow, dateStr string, checkIn *time.Time) (*string, *string) {
	if roster == nil {
		return nil, nil
	}
	scheduleIn := roster.workStart()
	scheduleOut := roster.workEnd()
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
	return scheduleIn, scheduleOut
}

// ─── Fetch (Auto Sync) ───────────────────────────────────────────────

// autoSyncFetchRows detects scans with the manual-sync rules and writes the
// results straight into att_prepares. Locked rows are skipped; rows past today
// are not processed.
func (h *handler) autoSyncFetchRows(periodStart, periodEnd, startDate, endDate string, employeeIDs []int64, overwrite bool) map[string]int {
	stats := map[string]int{
		"processed": 0, "inserted": 0, "updated": 0, "unchanged": 0,
		"skipped_locked": 0, "skipped_future": 0, "failed": 0,
	}

	capDate := endDate
	if t := today(); t < capDate {
		capDate = t
	}
	if capDate < startDate {
		stats["skipped_future"] = daysInclusive(startDate, endDate)
		return stats
	}
	if endDate > capDate {
		stats["skipped_future"] = daysInclusive(addDays(capDate, 1), endDate)
	}

	rosters := collapseRostersByEmployeeDate(h.rostersInRange(employeeIDs, startDate, capDate))
	emps := h.employeesByIDs(employeeIDs)

	// Next day's scans are needed for overnight detection windows.
	logs := h.rawLogsBetween(startDate+" 00:00:00", addDays(capDate, 1)+" 23:59:59")
	index := map[string]map[string][]rawLog{}
	for _, log := range logs {
		code := strings.TrimSpace(log.EmployeeCode.String)
		if code == "" {
			continue
		}
		scanDate := log.ScanDatetime.Format(dateLayout)
		if index[code] == nil {
			index[code] = map[string][]rawLog{}
		}
		index[code][scanDate] = append(index[code][scanDate], log)
	}

	leaveMap := map[string]leaveDay{}
	for _, d := range h.leaveDaysInRange(employeeIDs, startDate, capDate) {
		leaveMap[autoSyncKey(d.EmployeeID, d.Date)] = d
	}
	holidays := h.holidaySet(startDate, capDate)

	existing := map[string]*prepareRow{}
	if len(employeeIDs) > 0 {
		var rows []prepareRow
		h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
			WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL`,
			employeeIDs, startDate, capDate).Scan(&rows)
		for i := range rows {
			existing[autoSyncKey(rows[i].EmployeeID, rows[i].Date)] = &rows[i]
		}
	}

	config := h.pageConfig("auto-sync")

	for i := range rosters {
		roster := &rosters[i]
		emp, ok := emps[roster.EmployeeID]
		if !ok {
			continue
		}
		dateStr := roster.Date
		stats["processed"]++

		key := autoSyncKey(emp.ID, dateStr)
		old := existing[key]
		if old != nil && old.IsLocked {
			stats["skipped_locked"]++
			continue
		}
		hasOld := old != nil

		rawLogs := rawLogsForDate(index, emp, dateStr)
		pattern := roster.pattern()
		ext := rosterShiftExternal(*roster)
		rangeWin := h.detectionWindow(config, strOr(roster.WPEmployeeType.String, pattern), ext)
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
			Shift:      roster,
			IsHoliday:  roster.IsHoliday,
			IsSunday:   roster.IsSun,
		})

		var oldIn, oldOut sql.NullTime
		oldReview := ""
		if hasOld {
			oldIn, oldOut, oldReview = old.CheckIn, old.CheckOut, old.ReviewStatus
		}
		resolved := resolveFetchedTimes(hasOld, overwrite, oldReview, oldIn, oldOut, detected.In, detected.Out)
		checkIn, checkOut := resolved.CheckIn, resolved.CheckOut

		leave, hasLeave := leaveMap[key]
		isHoliday := holidays[dateStr] || roster.IsHoliday
		isSunday := isSundayStr(dateStr) || roster.IsSun
		leaveStatus := ""
		halfDay := false
		if !isHoliday && !isSunday && hasLeave && leave.Portion > 0 {
			if leave.Portion >= 1 {
				leaveStatus = leave.Code
			} else {
				halfDay = true
			}
		}

		status := "absent"
		review := ""
		leaveFinal := false
		if leaveStatus != "" {
			status = leaveStatus
			review = "lengkap"
			leaveFinal = true
		} else {
			hasTimes := checkIn != nil || checkOut != nil
			if halfDay {
				if hasTimes {
					status = "hadir"
				} else {
					status = leave.Code
					leaveFinal = true
				}
			} else {
				status = h.statusFor(pattern, hasTimes, isHoliday, isSunday, roster.external())
			}
			if hasOld && old.Status == "lembur" && status == "hadir" {
				status = "lembur"
			}
			valuesChanged := !hasOld || overwrite ||
				!sameTime(oldIn, checkIn) || !sameTime(oldOut, checkOut) ||
				(hasOld && old.Status != status)
			var current *prepareRow
			if hasOld && !overwrite {
				current = old
			}
			review = h.syncReview(current, status, checkIn, checkOut, len(windowLogs),
				leaveFinal || (halfDay && checkIn == nil && checkOut == nil), valuesChanged)
		}

		scheduleIn, scheduleOut := autoSyncScheduleFor(roster, dateStr, checkIn)
		var current *prepareRow
		if hasOld {
			current = old
		}
		notes := h.notesFor(halfDay, checkIn, checkOut, current)

		if !hasOld {
			cols := []string{
				"uuid", "employee_id", "date", "periode_start", "periode_end",
				"check_in", "check_out", "schedule_in", "schedule_out", "status",
				"late_minutes", "lm", "lm_count", "overtime", "overtime_count",
				"review_status", "notes", "created_at", "updated_at",
			}
			vals := []any{
				randomUUID(), emp.ID, dateStr, periodStart, periodEnd,
				nullableTimeValue(checkIn), nullableTimeValue(checkOut),
				nullableTimePtr(scheduleIn), nullableTimePtr(scheduleOut), status,
				0, 0, 0, 0, 0, review, sqlNullableString(notes), nowString(), nowString(),
			}
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")
			if err := h.deps.DB.Exec("INSERT INTO att_prepares ("+strings.Join(cols, ",")+") VALUES ("+placeholders+")", vals...).Error; err != nil {
				stats["failed"]++
				continue
			}
			stats["inserted"]++
			continue
		}

		timesChanged := !sameTime(old.CheckIn, checkIn) || !sameTime(old.CheckOut, checkOut)
		statusChanged := old.Status != status
		scheduleChanged := timePtrString(old.ScheduleIn) != timeStrValue(scheduleIn) ||
			timePtrString(old.ScheduleOut) != timeStrValue(scheduleOut)
		notesChanged := notes != old.Notes.String
		periodChanged := old.PeriodeStart.String != periodStart || old.PeriodeEnd.String != periodEnd
		valuesChanged := timesChanged || statusChanged || overwrite

		if !valuesChanged && !scheduleChanged && !notesChanged && !periodChanged {
			stats["unchanged"]++
			continue
		}

		sets := map[string]any{}
		if valuesChanged {
			sets["check_in"] = nullableTimeValue(checkIn)
			sets["check_out"] = nullableTimeValue(checkOut)
			sets["status"] = status
			sets["review_status"] = review
			sets["late_minutes"] = 0
			sets["lm"] = 0
			sets["lm_count"] = 0
			sets["overtime"] = 0
			sets["overtime_count"] = 0
		}
		if valuesChanged || scheduleChanged {
			sets["schedule_in"] = nullableTimePtr(scheduleIn)
			sets["schedule_out"] = nullableTimePtr(scheduleOut)
		}
		if periodChanged {
			sets["periode_start"] = periodStart
			sets["periode_end"] = periodEnd
		}
		if notesChanged {
			sets["notes"] = sqlNullableString(notes)
		}
		if err := updatePreparedRow(h.deps.DB, old.ID, sets); err != nil {
			stats["failed"]++
			continue
		}
		stats["updated"]++
	}
	return stats
}

// ─── Lengkapi on att_prepares ────────────────────────────────────────

// autoSyncLengkapiRows runs the manual-sync lengkapi rules on prepare rows
// that are not yet lengkap and not locked.
func (h *handler) autoSyncLengkapiRows(start, end string, scope []int64, fillAbsen bool) map[string]int {
	stats := map[string]int{"processed": 0, "lengkap": 0, "diisi": 0, "dilewati": 0, "gagal": 0}
	if len(scope) == 0 {
		return stats
	}

	rosterByKey := map[string]*rosterRow{}
	rosters := collapseRostersByEmployeeDate(h.rostersInRange(scope, start, end))
	for i := range rosters {
		rosterByKey[autoSyncKey(rosters[i].EmployeeID, rosters[i].Date)] = &rosters[i]
	}

	var rows []prepareRow
	h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
		WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL
		  AND review_status <> 'lengkap' ORDER BY employee_id, date`, scope, start, end).Scan(&rows)
	stats["processed"] = len(rows)

	for _, rec := range rows {
		if rec.IsLocked {
			stats["dilewati"]++
			continue
		}
		roster := rosterByKey[autoSyncKey(rec.EmployeeID, rec.Date)]
		pattern := ""
		external := ""
		if roster != nil {
			pattern = roster.pattern()
			external = roster.external()
		}
		plan := evaluateManualLengkapi(rec.Date, pattern, external,
			timeOrNil(rec.CheckIn), timeOrNil(rec.CheckOut), false, roster, fillAbsen)

		filled := plan.FilledIn || plan.FilledOut
		if plan.ReviewStatus == "" && !filled {
			stats["dilewati"]++
			continue
		}

		sets := map[string]any{}
		if !sameOptionalTime(plan.CheckIn, rec.CheckIn) {
			sets["check_in"] = nullableTimeValue(plan.CheckIn)
		}
		if !sameOptionalTime(plan.CheckOut, rec.CheckOut) {
			sets["check_out"] = nullableTimeValue(plan.CheckOut)
		}
		if plan.ReviewStatus != "" {
			sets["review_status"] = plan.ReviewStatus
		}
		if len(sets) == 0 {
			stats["dilewati"]++
			continue
		}
		if err := updatePreparedRow(h.deps.DB, rec.ID, sets); err != nil {
			stats["gagal"]++
			continue
		}
		if plan.ReviewStatus == "lengkap" {
			stats["lengkap"]++
		}
		if filled {
			stats["diisi"]++
		}
	}
	return stats
}

// ─── Hitung Waktu Kerja on att_prepares ──────────────────────────────

func (h *handler) autoSyncWorktimeRows(start, end string, scope []int64) map[string]int {
	stats := map[string]int{"processed": 0, "updated": 0, "skipped_locked": 0, "failed": 0}
	if len(scope) == 0 {
		return stats
	}

	var records []prepareRow
	h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
		WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL
		ORDER BY employee_id, date`, scope, start, end).Scan(&records)
	stats["processed"] = len(records)

	rosters := collapseRostersByEmployeeDate(h.rostersInRange(scope, start, end))
	rosterByKey := map[string]*rosterRow{}
	patternIDs := []int64{}
	for i := range rosters {
		r := &rosters[i]
		rosterByKey[autoSyncKey(r.EmployeeID, r.Date)] = r
		if r.WorkPatternID.Valid {
			patternIDs = append(patternIDs, r.WorkPatternID.Int64)
		}
	}

	patterns := map[int64]worktimePatternInfo{}
	if len(patternIDs) > 0 {
		var rows []struct {
			ID           int64          `gorm:"column:id"`
			Hours        sql.NullInt64  `gorm:"column:work_day_hours"`
			HalfDayHours sql.NullInt64  `gorm:"column:half_day_hours"`
			SatType      sql.NullString `gorm:"column:sat_type"`
			Type         sql.NullString `gorm:"column:employee_type"`
		}
		h.deps.DB.Raw(`SELECT id, work_day_hours, half_day_hours, sat_type, employee_type
			FROM sch_work_patterns WHERE id IN ?`, uniqueInt64(patternIDs)).Scan(&rows)
		for _, row := range rows {
			patterns[row.ID] = worktimePatternInfo{
				Hours: row.Hours, HalfDayHours: row.HalfDayHours, SatType: row.SatType, Type: row.Type,
			}
		}
	}

	holidays := h.holidaySet(start, end)
	cfg := worktimeConfigFromPage(h.pageConfig("auto-sync"))
	familyCache := map[string]string{}

	for _, rec := range records {
		if rec.IsLocked {
			stats["skipped_locked"]++
			continue
		}
		roster := rosterByKey[autoSyncKey(rec.EmployeeID, rec.Date)]

		employeeType := "FIXED"
		patternType := ""
		external := ""
		var pattern worktimePatternInfo
		var wpID *int64
		var scheduleIn *time.Time
		if roster != nil {
			employeeType = roster.pattern()
			patternType = roster.pattern()
			external = rosterShiftExternal(*roster)
			if roster.WorkPatternID.Valid {
				id := roster.WorkPatternID.Int64
				wpID = &id
				pattern = patterns[id]
			}
			if start := roster.workStart(); start != nil {
				scheduleIn = parseShiftTime(rec.Date, *start)
			}
		}
		if employeeType == "" && pattern.Type.Valid {
			employeeType = strings.ToUpper(strings.TrimSpace(pattern.Type.String))
		}
		if employeeType == "" {
			employeeType = "FIXED"
		}
		if scheduleIn == nil && rec.ScheduleIn.Valid && strings.TrimSpace(rec.ScheduleIn.String) != "" {
			scheduleIn = parseShiftTime(rec.Date, rec.ScheduleIn.String)
		}

		workHour := defaultWorkHourMinutes
		if pattern.Hours.Valid && pattern.Hours.Int64 > 0 {
			workHour = int(pattern.Hours.Int64) * 60
		}
		if isSaturdayStr(rec.Date) && strings.EqualFold(strings.TrimSpace(pattern.SatType.String), "half") &&
			pattern.HalfDayHours.Valid && pattern.HalfDayHours.Int64 > 0 {
			workHour = int(pattern.HalfDayHours.Int64) * 60
		}

		isDayoff := patternType == "OFF" || patternType == "LIBUR"
		if roster != nil && roster.IsDayoff {
			isDayoff = true
		}
		isSunday := isSundayStr(rec.Date) || (roster != nil && roster.IsSun)
		isHoliday := holidays[rec.Date] || (roster != nil && roster.IsHoliday)

		leaveCode := ""
		st := strings.ToLower(strings.TrimSpace(rec.Status))
		if st != "" && !fixedAttendanceStatuses[st] {
			switch st {
			case "sakit":
				leaveCode = "SKT"
			case "izin", "izn":
				leaveCode = "ITM"
			default:
				leaveCode = strings.ToUpper(st)
			}
		}

		family, ok := familyCache[external]
		if !ok {
			family = h.shiftFamily(external)
			familyCache[external] = family
		}

		res := computeWorktime(worktimeInput{
			Date:            rec.Date,
			CheckIn:         timeOrNil(rec.CheckIn),
			CheckOut:        timeOrNil(rec.CheckOut),
			ScheduleIn:      scheduleIn,
			WorkHourMinutes: workHour,
			EmployeeType:    employeeType,
			Family:          family,
			LeaveCode:       leaveCode,
			IsDayoff:        isDayoff,
			IsSunday:        isSunday,
			IsHoliday:       isHoliday,
		}, cfg)

		calc := h.calculateManual(res.Overtime, wpID, isHoliday, isSunday, isSaturdayStr(rec.Date), patternType)
		sets := map[string]any{
			"status":         res.Status,
			"review_status":  res.ReviewStatus,
			"late_minutes":   lateMinutes(timeOrNil(rec.CheckIn), scheduleIn, cfg.LateTolerance),
			"lm":             calc.LM,
			"lm_count":       calc.LMCount,
			"overtime":       calc.Overtime,
			"overtime_count": calc.OvertimeCount,
		}
		if allowedHariKerja(res.HariKerja) {
			sets["hari_kerja"] = res.HariKerja
		}
		if err := updatePreparedRow(h.deps.DB, rec.ID, sets); err != nil {
			stats["failed"]++
			continue
		}
		stats["updated"]++
	}
	return stats
}

// ─── Inline preview / save calculation ───────────────────────────────

type autoSyncDayInfo struct {
	roster       *rosterRow
	patternType  string
	employeeType string
	external     string
	scheduleIn   *time.Time
	workHour     int
	wpID         *int64
	isSunday     bool
	isHoliday    bool
	isSaturday   bool
	isDayoff     bool
	shiftStart   *time.Time
}

func (h *handler) autoSyncDayInfoFor(employeeID int64, date string, fallbackSchedule sql.NullString) autoSyncDayInfo {
	info := autoSyncDayInfo{
		employeeType: "FIXED",
		workHour:     defaultWorkHourMinutes,
		isSunday:     isSundayStr(date),
		isHoliday:    h.holidaySet(date, date)[date],
		isSaturday:   isSaturdayStr(date),
	}

	var rosterRows []rosterRow
	if employeeID > 0 {
		rosterRows = h.rostersInRange([]int64{employeeID}, date, date)
	}
	roster := pickRoster(rosterRows)
	if roster != nil {
		info.roster = roster
		info.patternType = roster.pattern()
		info.employeeType = info.patternType
		info.external = rosterShiftExternal(*roster)
		info.isDayoff = info.patternType == "OFF" || info.patternType == "LIBUR" || roster.IsDayoff
		info.isSunday = info.isSunday || roster.IsSun
		info.isHoliday = info.isHoliday || roster.IsHoliday

		var pattern struct {
			Hours        sql.NullInt64  `gorm:"column:work_day_hours"`
			HalfDayHours sql.NullInt64  `gorm:"column:half_day_hours"`
			SatType      sql.NullString `gorm:"column:sat_type"`
			Type         sql.NullString `gorm:"column:employee_type"`
		}
		if roster.WorkPatternID.Valid {
			id := roster.WorkPatternID.Int64
			info.wpID = &id
			h.deps.DB.Raw(`SELECT work_day_hours, half_day_hours, sat_type, employee_type
				FROM sch_work_patterns WHERE id = ?`, id).Scan(&pattern)
		}
		if info.employeeType == "" && pattern.Type.Valid {
			info.employeeType = strings.ToUpper(strings.TrimSpace(pattern.Type.String))
		}
		if pattern.Hours.Valid && pattern.Hours.Int64 > 0 {
			info.workHour = int(pattern.Hours.Int64) * 60
		}
		if info.isSaturday && strings.EqualFold(strings.TrimSpace(pattern.SatType.String), "half") &&
			pattern.HalfDayHours.Valid && pattern.HalfDayHours.Int64 > 0 {
			info.workHour = int(pattern.HalfDayHours.Int64) * 60
		}
		if start := roster.workStart(); start != nil {
			info.scheduleIn = parseShiftTime(date, *start)
			if roster.IsOvernight {
				info.shiftStart = parseShiftTime(date, *start)
			}
		}
	}
	if info.scheduleIn == nil && fallbackSchedule.Valid && strings.TrimSpace(fallbackSchedule.String) != "" {
		info.scheduleIn = parseShiftTime(date, fallbackSchedule.String)
	}
	return info
}

type autoSyncCalcInput struct {
	EmployeeID       int64
	Date             string
	CheckIn          *time.Time
	CheckOut         *time.Time
	HariKerja        float64
	OvertimeOverride *int
	LMOverride       *int
	ScheduleFallback sql.NullString
}

type autoSyncCalcResult struct {
	CheckIn       *time.Time
	CheckOut      *time.Time
	HariKerja     float64
	Status        string
	ReviewStatus  string
	LateMinutes   int
	LM            int
	LMCount       int
	Overtime      int
	OvertimeCount int
	ScheduleIn    *string
	ScheduleOut   *string
	IsLMDay       bool
}

func (h *handler) autoSyncCompute(in autoSyncCalcInput) autoSyncCalcResult {
	info := h.autoSyncDayInfoFor(in.EmployeeID, in.Date, in.ScheduleFallback)
	checkIn, checkOut := in.CheckIn, in.CheckOut
	if info.roster != nil && info.roster.IsOvernight {
		checkOut = adjustOvernightManualCheckOut(checkOut, checkIn, info.shiftStart, true)
	}

	cfg := worktimeConfigFromPage(h.pageConfig("auto-sync"))
	family := ""
	if info.external != "" {
		family = h.shiftFamily(info.external)
	}
	res := computeWorktime(worktimeInput{
		Date:            in.Date,
		CheckIn:         checkIn,
		CheckOut:        checkOut,
		ScheduleIn:      info.scheduleIn,
		WorkHourMinutes: info.workHour,
		EmployeeType:    info.employeeType,
		Family:          family,
		LeaveCode:       "",
		IsDayoff:        info.isDayoff,
		IsSunday:        info.isSunday,
		IsHoliday:       info.isHoliday,
	}, cfg)

	isLmDay := false
	if info.patternType == "SHIFT" {
		isLmDay = info.isHoliday
	} else {
		isLmDay = info.isHoliday || info.isSunday
	}
	minutes := res.Overtime
	if isLmDay && in.LMOverride != nil {
		minutes = *in.LMOverride
	}
	if !isLmDay && in.OvertimeOverride != nil {
		minutes = *in.OvertimeOverride
	}
	calc := h.calculateManual(minutes, info.wpID, info.isHoliday, info.isSunday, info.isSaturday, info.patternType)
	scheduleIn, scheduleOut := autoSyncScheduleFor(info.roster, in.Date, checkIn)

	return autoSyncCalcResult{
		CheckIn:       checkIn,
		CheckOut:      checkOut,
		HariKerja:     in.HariKerja,
		Status:        res.Status,
		ReviewStatus:  res.ReviewStatus,
		LateMinutes:   lateMinutes(checkIn, info.scheduleIn, cfg.LateTolerance),
		LM:            calc.LM,
		LMCount:       calc.LMCount,
		Overtime:      calc.Overtime,
		OvertimeCount: calc.OvertimeCount,
		ScheduleIn:    scheduleIn,
		ScheduleOut:   scheduleOut,
		IsLMDay:       isLmDay,
	}
}

func autoSyncParseTime(date string, v any) (*time.Time, bool) {
	if v == nil {
		return nil, true
	}
	s := strings.TrimSpace(toString(v))
	if s == "" || s == "null" {
		return nil, true
	}
	combined := combineDateTime(date, s)
	if combined == nil {
		return nil, false
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", *combined, time.Local)
	if err != nil {
		return nil, false
	}
	return &t, true
}

func autoSyncOptionalMinutes(body map[string]any, key string) (*int, bool) {
	raw, exists := body[key]
	if !exists || raw == nil {
		return nil, true
	}
	if s, ok := raw.(string); ok && strings.TrimSpace(s) == "" {
		return nil, true
	}
	n := toInt(raw)
	if n < 0 || n > 24*60 {
		return nil, false
	}
	return &n, true
}

func autoSyncHM(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("15:04")
}
