package attendance

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
)

type jktFillInput struct {
	Date       string
	Row        prepareRow
	Roster     *rosterRow
	IsSunday   bool
	IsHoliday  bool
	IsLeave    bool
	IsLocked   bool
	LeaveCodes map[string]bool
}

type jktFillPlan struct {
	CheckIn    *time.Time
	CheckOut   *time.Time
	FilledIn   bool
	FilledOut  bool
	Status     string
	SkipReason string
}

func jktGroupPointing(cfg map[string]any) (label string, codes []string) {
	label = strings.TrimSpace(toString(cfg["lengkapi_jkt_group_label"]))
	seen := map[string]bool{}
	for _, raw := range toStringSlice(cfg["lengkapi_jkt_group_codes"]) {
		code := strings.TrimSpace(raw)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		codes = append(codes, code)
	}
	return label, codes
}

func evaluateLengkapiJKT(in jktFillInput) jktFillPlan {
	plan := jktFillPlan{CheckIn: timeOrNil(in.Row.CheckIn), CheckOut: timeOrNil(in.Row.CheckOut)}
	status := strings.ToLower(strings.TrimSpace(in.Row.Status))

	switch {
	case in.IsSunday:
		plan.SkipReason = "sunday"
		return plan
	case in.IsHoliday:
		plan.SkipReason = "holiday"
		return plan
	case in.IsLeave:
		plan.SkipReason = "leave"
		return plan
	case in.IsLocked:
		plan.SkipReason = "locked"
		return plan
	case in.Roster == nil:
		plan.SkipReason = "no_roster"
		return plan
	}

	start, end := in.Roster.workStart(), in.Roster.workEnd()
	if zeroHour(start) || zeroHour(end) {
		plan.SkipReason = "no_shift_hours"
		return plan
	}
	external := strings.ToUpper(strings.TrimSpace(in.Roster.external()))
	if external == "M" || external == "L" || in.Roster.IsDayoff ||
		status == "libur" || status == "off" || in.LeaveCodes[status] {
		plan.SkipReason = "off"
		return plan
	}
	if plan.CheckIn != nil && plan.CheckOut != nil {
		plan.SkipReason = "complete"
		return plan
	}

	if plan.CheckIn == nil {
		plan.CheckIn = parseShiftTime(in.Date, *start)
		plan.FilledIn = plan.CheckIn != nil
	}
	if plan.CheckOut == nil {
		out := parseShiftTime(in.Date, *end)
		if out != nil && (in.Roster.IsOvernight || *end <= *start) {
			next := out.AddDate(0, 0, 1)
			out = &next
		}
		plan.CheckOut = out
		plan.FilledOut = out != nil
	}
	if !plan.FilledIn && !plan.FilledOut {
		plan.SkipReason = "no_fill"
		return plan
	}
	if status == "absent" || status == "" {
		plan.Status = "hadir"
	}
	return plan
}

func (h *handler) jktGroupMemberIDs(periodID, workBaseID int64, label string, codes []string) ([]int64, error) {
	ids := []int64{}
	if label == "" || len(codes) == 0 {
		return ids, nil
	}
	if err := h.deps.DB.Raw(`SELECT DISTINCT m.employee_id
		FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		JOIN employee_group_members gm ON gm.employee_id = m.employee_id AND gm.deleted_at IS NULL
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE m.pay_period_id = ? AND m.work_base_id = ?
		  AND g.group_label = ? AND g.code IN ?`,
		periodID, workBaseID, label, codes).Scan(&ids).Error; err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return ids, nil
}

var jktStatsKeys = []string{"dilengkapi", "diisi_in", "diisi_out", "dilewati", "terkunci", "gagal"}

func (h *handler) lengkapiJKTPrepare(periodID, workBaseID int64, label string, codes []string, start, end string) (map[string]int, error) {
	stats := map[string]int{}
	for _, key := range jktStatsKeys {
		stats[key] = 0
	}
	ids, err := h.jktGroupMemberIDs(periodID, workBaseID, label, codes)
	if err != nil {
		return stats, err
	}
	if len(ids) == 0 {
		return stats, nil
	}

	rosterRows, err := h.rostersInRangeStrict(ids, start, end)
	if err != nil {
		return stats, err
	}
	rosters := collapseRostersByEmployeeDate(rosterRows)
	rosterByKey := map[string]*rosterRow{}
	for i := range rosters {
		rosterByKey[strconv.FormatInt(rosters[i].EmployeeID, 10)+"|"+rosters[i].Date] = &rosters[i]
	}

	var rows []prepareRow
	if err := h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
		WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL
		ORDER BY employee_id, date`, ids, start, end).Scan(&rows).Error; err != nil {
		return stats, err
	}

	holidays, err := h.holidaySetStrict(start, end)
	if err != nil {
		return stats, err
	}
	leaveRows, err := h.leaveDaysInRangeStrict(ids, start, end)
	if err != nil {
		return stats, err
	}
	leaveByKey := map[string]leaveDay{}
	for _, d := range leaveRows {
		if d.Portion > 0 {
			leaveByKey[strconv.FormatInt(d.EmployeeID, 10)+"|"+d.Date] = d
		}
	}
	leaveCodes, err := h.leaveCodeSetStrict()
	if err != nil {
		return stats, err
	}

	for _, row := range rows {
		key := strconv.FormatInt(row.EmployeeID, 10) + "|" + row.Date
		roster := rosterByKey[key]
		_, hasLeave := leaveByKey[key]
		isSunday := isSundayStr(row.Date) || (roster != nil && roster.IsSun)
		isHoliday := holidays[row.Date] || (roster != nil && roster.IsHoliday)

		plan := evaluateLengkapiJKT(jktFillInput{
			Date: row.Date, Row: row, Roster: roster,
			IsSunday: isSunday, IsHoliday: isHoliday, IsLeave: hasLeave,
			IsLocked: row.IsLocked, LeaveCodes: leaveCodes,
		})
		if plan.SkipReason == "locked" {
			stats["terkunci"]++
			continue
		}
		if !plan.FilledIn && !plan.FilledOut {
			stats["dilewati"]++
			continue
		}

		sets := map[string]any{"review_status": "cek"}
		if plan.FilledIn {
			sets["check_in"] = nullableTimeValue(plan.CheckIn)
		}
		if plan.FilledOut {
			sets["check_out"] = nullableTimeValue(plan.CheckOut)
		}
		if plan.Status != "" {
			sets["status"] = plan.Status
		}
		if err := updatePreparedRow(h.deps.DB, row.ID, sets); err != nil {
			stats["gagal"]++
			continue
		}
		stats["dilengkapi"]++
		if plan.FilledIn {
			stats["diisi_in"]++
		}
		if plan.FilledOut {
			stats["diisi_out"]++
		}
	}
	return stats, nil
}

func (h *handler) prepareLengkapiJKT(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	periodID := int64(toInt(body["period_id"]))
	wb := int64(toInt(body["work_base_id"]))
	startDate := toString(body["start_date"])
	endDate := toString(body["end_date"])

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
	todayStr := today()
	if startDate > todayStr {
		httpx.Err(w, http.StatusUnprocessableEntity, "Rentang tanggal belum berjalan.")
		return
	}
	if endDate > todayStr {
		endDate = todayStr
	}

	cfg, err := h.pageConfigStrict("sync-kehadiran")
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat pengaturan Lengkapi JKT.")
		return
	}
	label, codes := jktGroupPointing(cfg)
	if label == "" || len(codes) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Group Jakarta belum diatur di Pengaturan → Lengkapi JKT.")
		return
	}

	stats, err := h.lengkapiJKTPrepare(periodID, wb, label, codes, startDate, endDate)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data kehadiran: "+err.Error())
		return
	}
	msg := sprintf("%d baris dilengkapi (%d check-in, %d check-out), %d dilewati.",
		stats["dilengkapi"], stats["diisi_in"], stats["diisi_out"], stats["dilewati"])
	if stats["terkunci"] > 0 {
		msg += sprintf(" %d terkunci.", stats["terkunci"])
	}
	if stats["gagal"] > 0 {
		msg += sprintf(" %d gagal.", stats["gagal"])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"success": stats["gagal"] == 0, "message": msg, "stats": stats})
}
