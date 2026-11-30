package attendance

import (
	"database/sql"
	"strconv"
	"strings"
	"time"
)

type manualLengkapiPlan struct {
	CheckIn   *time.Time
	CheckOut  *time.Time
	Status    string
	FilledIn  bool
	FilledOut bool
}

// manualRawScans reports whether a stored time_scan_result still carries any
// raw scan. Legacy rows only have all_logs.
func manualRawScans(tsr map[string]any) bool {
	for _, key := range []string{"raw_logs", "window_logs", "all_logs"} {
		if arr, ok := tsr[key].([]any); ok && len(arr) > 0 {
			return true
		}
	}
	return false
}

// evaluateManualLengkapi decides the target status and any schedule-filled
// times for one att_manual_detect row. It is pure: no DB access.
func evaluateManualLengkapi(date, pattern, external string, checkIn, checkOut *time.Time, rawScans bool, roster *rosterRow, fillAbsen bool) manualLengkapiPlan {
	plan := manualLengkapiPlan{CheckIn: checkIn, CheckOut: checkOut}
	p := strings.ToUpper(strings.TrimSpace(pattern))
	ext := strings.ToUpper(strings.TrimSpace(external))

	switch {
	case checkIn != nil && checkOut != nil:
		plan.Status = "lengkap"
	case checkIn == nil && checkOut == nil:
		if rawScans {
			return plan
		}
		if p != "SHIFT" && (ext == "M" || ext == "L") {
			plan.Status = "lengkap"
		}
		if p == "SHIFT" && ext == "L" {
			plan.Status = "lengkap"
		}
	case fillAbsen && roster != nil && checkIn != nil:
		if end := roster.workEnd(); end != nil && *end != "00:00:00" {
			out := parseShiftTime(date, *end)
			if out != nil {
				if roster.IsOvernight || (roster.workStart() != nil && *end <= *roster.workStart()) {
					next := out.AddDate(0, 0, 1)
					out = &next
				}
				if out.After(*checkIn) {
					plan.CheckOut = out
					plan.FilledOut = true
					plan.Status = "lengkap"
				}
			}
		}
	case fillAbsen && roster != nil && checkOut != nil:
		if start := roster.workStart(); start != nil && *start != "00:00:00" {
			in := parseShiftTime(date, *start)
			if in != nil && in.Before(*checkOut) {
				plan.CheckIn = in
				plan.FilledIn = true
				plan.Status = "lengkap"
			}
		}
	}
	return plan
}

func parseShiftTime(date, hour string) *time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+hour, time.Local)
	if err != nil {
		return nil
	}
	return &t
}

// lengkapiManualSync completes every not-yet-lengkap row for the employees in
// the date range. Stats keys: lengkap, diisi, dilewati, gagal.
func (h *handler) lengkapiManualSync(start, end string, employeeIDs []int64, fillAbsen bool, uid int64) map[string]int {
	stats := map[string]int{"lengkap": 0, "diisi": 0, "dilewati": 0, "gagal": 0}
	if len(employeeIDs) == 0 {
		return stats
	}

	rosters := collapseRostersByEmployeeDate(h.rostersInRange(employeeIDs, start, end))
	rosterByKey := map[string]*rosterRow{}
	for i := range rosters {
		rosterByKey[strconv.FormatInt(rosters[i].EmployeeID, 10)+"|"+rosters[i].Date] = &rosters[i]
	}

	var records []manualDetectRow
	h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		roster_id, work_pattern_id, work_pattern_type, shift_id, leave_id, check_in, check_out,
		time_scan_result, status, created_by, updated_by
		FROM att_manual_detect WHERE employee_id IN ? AND date >= ? AND date <= ?
		  AND status <> 'lengkap' ORDER BY employee_id, date`, employeeIDs, start, end).Scan(&records)

	shiftExternal := h.shiftExternalCodes(records)
	for _, rec := range records {
		roster := rosterByKey[strconv.FormatInt(rec.EmployeeID, 10)+"|"+rec.Date]
		pattern := strings.ToUpper(strings.TrimSpace(rec.WorkPatternType.String))
		if pattern == "" && roster != nil {
			pattern = roster.pattern()
		}
		external := ""
		if roster != nil {
			external = roster.external()
		}
		if external == "" && rec.ShiftID.Valid {
			external = shiftExternal[rec.ShiftID.Int64]
		}

		tsr := jsonBytesToMap(rec.TimeScanResult)
		plan := evaluateManualLengkapi(rec.Date, pattern, external,
			timeOrNil(rec.CheckIn), timeOrNil(rec.CheckOut), manualRawScans(tsr), roster, fillAbsen)

		sets := map[string]any{"updated_by": nullableID(uid)}
		if !sameOptionalTime(plan.CheckIn, rec.CheckIn) {
			sets["check_in"] = nullableTimeValue(plan.CheckIn)
		}
		if !sameOptionalTime(plan.CheckOut, rec.CheckOut) {
			sets["check_out"] = nullableTimeValue(plan.CheckOut)
		}
		if plan.Status != "" {
			sets["status"] = plan.Status
		}
		if plan.FilledIn {
			tsr["manual_in"] = plan.CheckIn.Format("15:04")
		}
		if plan.FilledOut {
			tsr["manual_out"] = plan.CheckOut.Format("15:04")
		}
		filled := plan.FilledIn || plan.FilledOut
		if filled {
			sets["time_scan_result"] = jsonObjectBytes(tsr)
		}
		if plan.Status == "" && !filled {
			stats["dilewati"]++
			continue
		}
		if err := h.updateManualDetect(rec.ID, sets); err != nil {
			stats["gagal"]++
			continue
		}
		if plan.Status == "lengkap" {
			stats["lengkap"]++
		}
		if filled {
			stats["diisi"]++
		}
	}
	return stats
}

// shiftExternalCodes maps shift_id -> external_code for fallback when the
// roster row is gone.
func (h *handler) shiftExternalCodes(records []manualDetectRow) map[int64]string {
	ids := []int64{}
	for _, rec := range records {
		if rec.ShiftID.Valid {
			ids = append(ids, rec.ShiftID.Int64)
		}
	}
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID           int64          `gorm:"column:id"`
		ExternalCode sql.NullString `gorm:"column:external_code"`
	}
	h.deps.DB.Raw(`SELECT id, external_code FROM sch_shifts WHERE id IN ?`, uniqueInt64(ids)).Scan(&rows)
	for _, row := range rows {
		out[row.ID] = strings.ToUpper(strings.TrimSpace(row.ExternalCode.String))
	}
	return out
}
