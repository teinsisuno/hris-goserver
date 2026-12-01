package attendance

import (
	"strings"
	"time"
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
