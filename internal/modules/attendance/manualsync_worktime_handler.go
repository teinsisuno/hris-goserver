package attendance

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"hris/internal/httpx"
)

// manualSyncWorktime recomputes the analysis columns for every
// att_manual_detect row in the selected scope.
func (h *handler) manualSyncWorktime(w http.ResponseWriter, r *http.Request) {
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
	groupCodes := toStringSlice(body["group_codes"])

	errors := map[string][]string{}
	if periodID == 0 {
		errors["period_id"] = []string{"The period id field is required."}
	}
	if wb == 0 {
		errors["work_base_id"] = []string{"The work base id field is required."}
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
	if startDate == "" {
		startDate = pb.Start
	}
	if endDate == "" {
		endDate = pb.End
	}
	if startDate > endDate || startDate < pb.Start || startDate > pb.End ||
		endDate < pb.Start || endDate > pb.End {
		httpx.Err(w, http.StatusUnprocessableEntity,
			sprintf("Rentang tanggal harus di dalam periode %s.", h.periodName(periodID)))
		return
	}
	if len(employeeIDs) == 0 && len(groupCodes) == 0 {
		httpx.Validation(w, map[string][]string{
			"employee_ids": {"Pilih karyawan atau group terlebih dahulu."},
		})
		return
	}
	if len(employeeIDs) > 0 {
		if msg := h.manualSyncMissingMembers(periodID, employeeIDs, wb); msg != "" {
			httpx.Err(w, http.StatusUnprocessableEntity, msg)
			return
		}
	}
	if h.rejectPayrollLocked(w, periodID, wb, employeeIDs) {
		return
	}
	h.syncLeaveIDs(startDate, endDate, wb)

	scope := h.employeeIDsInPeriodMembership(periodID, wb)
	if len(employeeIDs) > 0 {
		scope = intersectIDs(scope, employeeIDs)
	}
	if len(groupCodes) > 0 {
		scope = filterEmployeeIDsByGroupCodes(scope, h.periodGroupCodesByEmployee(periodID, wb), groupCodes)
	}
	if len(scope) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Tidak ada karyawan anggota periode yang cocok dengan pilihan.")
		return
	}

	stats := h.applyWorktime(startDate, endDate, scope, currentUserID(r))
	msg := sprintf("%d baris diproses, %d diperbarui.", stats["processed"], stats["updated"])
	if stats["failed"] > 0 {
		msg += sprintf(" %d gagal.", stats["failed"])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": stats["failed"] == 0, "message": msg, "stats": stats,
	})
}

// worktimeConfigFromPage reads the manual-sync settings. Missing keys yield
// zero values, which are the documented defaults.
func worktimeConfigFromPage(cfg map[string]any) worktimeConfig {
	out := worktimeConfig{
		HalfDay:           toBool(cfg["worktime_half_day"]),
		WorktimeTolerance: toInt(cfg["worktime_tolerance_minutes"]),
		LateTolerance:     toInt(cfg["late_tolerance_minutes"]),
		RoundingTolerance: toInt(cfg["rounding_tolerance_minutes"]),
		Templates:         map[string]map[string]string{},
	}
	raw, ok := cfg["worktime_templates"].(map[string]any)
	if !ok {
		return out
	}
	for employeeType, value := range raw {
		fams, ok := value.(map[string]any)
		if !ok {
			continue
		}
		rules := map[string]string{}
		for family, ruleValue := range fams {
			rule := strings.TrimSpace(toString(ruleValue))
			if rule == "" {
				continue
			}
			rules[strings.ToUpper(strings.TrimSpace(family))] = rule
		}
		if len(rules) > 0 {
			out.Templates[strings.ToUpper(strings.TrimSpace(employeeType))] = rules
		}
	}
	return out
}

type worktimeShiftInfo struct {
	Start    sql.NullString
	External sql.NullString
	IsDayoff bool
}

type worktimePatternInfo struct {
	Hours        sql.NullInt64
	HalfDayHours sql.NullInt64
	SatType      sql.NullString
	Type         sql.NullString
}

// applyWorktime computes and stores the five analysis columns for every
// record in scope. All values are overwritten on every run.
func (h *handler) applyWorktime(start, end string, scope []int64, uid int64) map[string]int {
	stats := map[string]int{"processed": 0, "updated": 0, "failed": 0}
	if len(scope) == 0 {
		return stats
	}

	rosters := collapseRostersByEmployeeDate(h.rostersInRange(scope, start, end))
	rosterByKey := map[string]*rosterRow{}
	for i := range rosters {
		rosterByKey[sprintf("%d|%s", rosters[i].EmployeeID, rosters[i].Date)] = &rosters[i]
	}

	var records []manualDetectRow
	h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		roster_id, work_pattern_id, work_pattern_type, shift_id, leave_id, check_in, check_out,
		time_scan_result, status, review_status, hari_kerja, waktu_kerja, overtime,
		created_by, updated_by FROM att_manual_detect
		WHERE employee_id IN ? AND date >= ? AND date <= ?
		ORDER BY employee_id, date`, scope, start, end).Scan(&records)
	stats["processed"] = len(records)

	shiftIDs := []int64{}
	patternIDs := []int64{}
	addRefs := func(shiftID, patternID sql.NullInt64) {
		if shiftID.Valid {
			shiftIDs = append(shiftIDs, shiftID.Int64)
		}
		if patternID.Valid {
			patternIDs = append(patternIDs, patternID.Int64)
		}
	}
	for _, rec := range records {
		addRefs(rec.ShiftID, rec.WorkPatternID)
	}
	for i := range rosters {
		addRefs(rosters[i].ShiftID, rosters[i].WorkPatternID)
	}

	shifts := map[int64]worktimeShiftInfo{}
	if len(shiftIDs) > 0 {
		var rows []struct {
			ID       int64          `gorm:"column:id"`
			Start    sql.NullString `gorm:"column:start_time"`
			External sql.NullString `gorm:"column:external_code"`
			IsDayoff bool           `gorm:"column:is_dayoff"`
		}
		h.deps.DB.Raw(`SELECT id, TIME_FORMAT(work_hour_start,'%H:%i:%s') AS start_time,
			external_code, is_dayoff FROM sch_shifts WHERE id IN ?`, uniqueInt64(shiftIDs)).Scan(&rows)
		for _, row := range rows {
			shifts[row.ID] = worktimeShiftInfo{Start: row.Start, External: row.External, IsDayoff: row.IsDayoff}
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

	holidays := h.holidaySet(start, end)
	cfg := worktimeConfigFromPage(h.pageConfig("manual-sync"))
	// shiftFamily reads the konstanta table on every call; cache it per
	// external code so one Hitung request does not run one query per row.
	familyCache := map[string]string{}

	for _, rec := range records {
		roster := rosterByKey[sprintf("%d|%s", rec.EmployeeID, rec.Date)]

		employeeType := ""
		if roster != nil {
			employeeType = roster.pattern()
		} else if rec.WorkPatternType.Valid {
			employeeType = strings.ToUpper(strings.TrimSpace(rec.WorkPatternType.String))
		}

		patternID := rec.WorkPatternID
		if roster != nil && roster.WorkPatternID.Valid {
			patternID = roster.WorkPatternID
		}
		pattern := patterns[patternID.Int64]
		if employeeType == "" && pattern.Type.Valid {
			employeeType = strings.ToUpper(strings.TrimSpace(pattern.Type.String))
		}
		if employeeType == "" {
			employeeType = "FIXED"
		}

		external := ""
		if roster != nil {
			external = rosterShiftExternal(*roster)
		} else if rec.ShiftID.Valid {
			external = strings.ToUpper(strings.TrimSpace(shifts[rec.ShiftID.Int64].External.String))
		}

		var scheduleIn *time.Time
		if roster != nil {
			if start := roster.workStart(); start != nil {
				scheduleIn = parseShiftTime(rec.Date, *start)
			}
		} else if rec.ShiftID.Valid {
			if s := shifts[rec.ShiftID.Int64].Start; s.Valid && strings.TrimSpace(s.String) != "" {
				scheduleIn = parseShiftTime(rec.Date, s.String)
			}
		}

		workHour := defaultWorkHourMinutes
		if pattern.Hours.Valid && pattern.Hours.Int64 > 0 {
			workHour = int(pattern.Hours.Int64) * 60
		}
		// Saturday follows the pattern's sat_type: "half" uses half_day_hours,
		// matching the overtime engine. A "full" Saturday keeps work_day_hours.
		if isSaturdayStr(rec.Date) && strings.EqualFold(strings.TrimSpace(pattern.SatType.String), "half") &&
			pattern.HalfDayHours.Valid && pattern.HalfDayHours.Int64 > 0 {
			workHour = int(pattern.HalfDayHours.Int64) * 60
		}

		patternType := ""
		if roster != nil {
			patternType = roster.pattern()
		} else {
			patternType = strings.ToUpper(strings.TrimSpace(rec.WorkPatternType.String))
		}
		isDayoff := patternType == "OFF" || patternType == "LIBUR"
		if roster != nil && roster.IsDayoff {
			isDayoff = true
		}
		if rec.ShiftID.Valid && shifts[rec.ShiftID.Int64].IsDayoff {
			isDayoff = true
		}

		leaveCode := ""
		if rec.LeaveID.Valid {
			leaveCode = leaveCodeByID[rec.LeaveID.Int64]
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
			IsSunday:        isSundayStr(rec.Date) || (roster != nil && roster.IsSun),
			IsHoliday:       holidays[rec.Date] || (roster != nil && roster.IsHoliday),
		}, cfg)

		if err := h.updateManualDetect(rec.ID, map[string]any{
			"hari_kerja":    res.HariKerja,
			"waktu_kerja":   res.WaktuKerja,
			"overtime":      res.Overtime,
			"status":        res.Status,
			"review_status": res.ReviewStatus,
			"updated_by":    nullableID(uid),
		}); err != nil {
			stats["failed"]++
			continue
		}
		stats["updated"]++
	}
	return stats
}
