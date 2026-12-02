package attendance

import "time"

// timeDayKind classifies the calendar day an attendance row belongs to.
type timeDayKind int

const (
	dayWorkday timeDayKind = iota
	daySaturday
	daySunday
	dayHoliday
)

// timeRule is the overtime time rule selected per work pattern (spec §15.1).
type timeRule string

const (
	rule1        timeRule = "rule_1"
	rule2        timeRule = "rule_2"
	ruleShift    timeRule = "rule_shift"
	ruleLogshift timeRule = "rule_logshift"
)

// logshiftFixedMinutes is the fixed Sunday/holiday duration for rule_logshift.
const logshiftFixedMinutes = 480

// timeInput is the DB-free input for computeDayTime.
type timeInput struct {
	CheckIn, CheckOut, ScheduleIn                             *time.Time
	WorkDayMinutes, HalfDayMinutes, LateTolerance, MaxMinutes int
	RoundingInterval, RoundingThreshold                       int
	Rule                                                      timeRule
	Day                                                       timeDayKind
}

// timeResult is the minutes produced for a single day.
type timeResult struct {
	LateMinutes, Overtime, LM int
}

// elapsedMinutes returns whole minutes from -> to, truncating and clamping
// negative deltas to zero.
func elapsedMinutes(from, to time.Time) int {
	m := int(to.Sub(from).Minutes())
	if m < 0 {
		return 0
	}
	return m
}

func clampNonNegative(v int) int {
	if v < 0 {
		return 0
	}
	return v
}

// computeDayTime applies the final time rules from spec §15.1. It is pure:
// no database, no globals, no clock access.
func computeDayTime(in timeInput) timeResult {
	if in.CheckIn == nil || in.CheckOut == nil {
		return timeResult{}
	}

	// ScheduleIn is required only for branches whose formula uses it.
	usesSchedule := in.Rule != rule2
	needsSchedule := false
	switch in.Day {
	case dayWorkday, daySaturday:
		needsSchedule = usesSchedule
	case daySunday:
		needsSchedule = in.Rule == ruleShift
	case dayHoliday:
		needsSchedule = false
	}
	if needsSchedule && in.ScheduleIn == nil {
		return timeResult{}
	}

	checkIn := *in.CheckIn
	checkOut := *in.CheckOut
	if checkOut.Before(checkIn) {
		checkOut = checkOut.Add(24 * time.Hour)
	}

	var res timeResult
	if usesSchedule && in.ScheduleIn != nil {
		res.LateMinutes = clampNonNegative(elapsedMinutes(*in.ScheduleIn, checkIn) - in.LateTolerance)
	}

	// totalFromSchedule is schedule_in -> check_out minus lateness.
	totalFromSchedule := func(scheduleIn time.Time) int {
		return clampNonNegative(elapsedMinutes(scheduleIn, checkOut) - res.LateMinutes)
	}

	switch in.Day {
	case dayWorkday:
		total := elapsedMinutes(checkIn, checkOut)
		if usesSchedule {
			total = totalFromSchedule(*in.ScheduleIn)
		}
		res.Overtime = clampNonNegative(total - in.WorkDayMinutes)
	case daySaturday:
		total := elapsedMinutes(checkIn, checkOut)
		if usesSchedule {
			total = totalFromSchedule(*in.ScheduleIn)
		}
		res.Overtime = clampNonNegative(total - in.HalfDayMinutes)
	case daySunday:
		switch in.Rule {
		case ruleShift:
			// Sunday is treated as a workday for shift guards.
			res.Overtime = clampNonNegative(totalFromSchedule(*in.ScheduleIn) - in.WorkDayMinutes)
		case ruleLogshift:
			res.LM = logshiftFixedMinutes
		default: // rule_1 and rule_2
			res.LM = elapsedMinutes(checkIn, checkOut)
		}
	case dayHoliday:
		switch in.Rule {
		case ruleLogshift:
			res.LM = logshiftFixedMinutes
		default: // rule_1, rule_2, rule_shift
			res.LM = elapsedMinutes(checkIn, checkOut)
		}
	}

	if in.RoundingInterval > 0 {
		// Rounding happens before the cap so a capped result is always a
		// rounded value and never exceeds maks_lembur.
		res.Overtime = roundUpInterval(res.Overtime, in.RoundingInterval, in.RoundingThreshold)
		res.LM = roundUpInterval(res.LM, in.RoundingInterval, in.RoundingThreshold)
	}

	if in.MaxMinutes > 0 {
		if res.Overtime > in.MaxMinutes {
			res.Overtime = in.MaxMinutes
		}
		if res.LM > in.MaxMinutes {
			res.LM = in.MaxMinutes
		}
	}

	return res
}
