package attendance

import (
	"testing"
	"time"
)

// clockPtr returns a pointer to a fixed-date time at h:m.
func clockPtr(h, m int) *time.Time {
	t := time.Date(2026, time.November, 25, h, m, 0, 0, time.UTC)
	return &t
}

func TestComputeDayTimeLateAndEarly(t *testing.T) {
	cases := []struct {
		name string
		in   timeInput
		want timeResult
	}{
		{
			name: "rule_1 on time",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 60},
		},
		{
			name: "rule_2 on time",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule2, Day: dayWorkday,
			},
			want: timeResult{Overtime: 60},
		},
		{
			name: "rule_1 early arrival not late",
			in: timeInput{
				CheckIn: clockPtr(7, 45), CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 60},
		},
		{
			name: "rule_2 early arrival counts from check_in",
			in: timeInput{
				CheckIn: clockPtr(7, 45), CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule2, Day: dayWorkday,
			},
			want: timeResult{Overtime: 75},
		},
		{
			name: "rule_1 late subtracts lateness",
			in: timeInput{
				CheckIn: clockPtr(8, 15), CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{LateMinutes: 15, Overtime: 45},
		},
		{
			name: "rule_2 late never subtracts",
			in: timeInput{
				CheckIn: clockPtr(8, 15), CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule2, Day: dayWorkday,
			},
			want: timeResult{Overtime: 45},
		},
		{
			name: "rule_1 lateness within tolerance is zero",
			in: timeInput{
				CheckIn: clockPtr(8, 10), CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360, LateTolerance: 10,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 60},
		},
		{
			name: "rule_1 lateness above tolerance subtracts only the excess",
			in: timeInput{
				CheckIn: clockPtr(8, 20), CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360, LateTolerance: 10,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{LateMinutes: 10, Overtime: 50},
		},
		{
			name: "saturday rule_1 at half day exactly is zero",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(14, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: daySaturday,
			},
			want: timeResult{},
		},
		{
			name: "saturday rule_1 beyond half day",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(16, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: daySaturday,
			},
			want: timeResult{Overtime: 120},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeDayTime(tc.in); got != tc.want {
				t.Errorf("computeDayTime() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestComputeDayTimeSunday(t *testing.T) {
	cases := []struct {
		name string
		in   timeInput
		want timeResult
	}{
		{
			name: "sunday rule_1 goes to LM",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(16, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: daySunday,
			},
			want: timeResult{LM: 480},
		},
		{
			name: "sunday rule_2 goes to LM",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(16, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule2, Day: daySunday,
			},
			want: timeResult{LM: 480},
		},
		{
			name: "sunday rule_shift treated as workday",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(16, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleShift, Day: daySunday,
			},
			want: timeResult{},
		},
		{
			name: "sunday rule_shift over workday goes to Overtime",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(20, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleShift, Day: daySunday,
			},
			want: timeResult{Overtime: 180},
		},
		{
			name: "sunday rule_logshift fixed 480 ignores longer hours",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(20, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleLogshift, Day: daySunday,
			},
			want: timeResult{LM: 480},
		},
		{
			name: "holiday rule_shift goes to LM from check_in to check_out",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(16, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleShift, Day: dayHoliday,
			},
			want: timeResult{LM: 480},
		},
		{
			name: "holiday rule_logshift fixed 480",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(12, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleLogshift, Day: dayHoliday,
			},
			want: timeResult{LM: 480},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeDayTime(tc.in); got != tc.want {
				t.Errorf("computeDayTime() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestComputeDayTimeNegativeIsZero(t *testing.T) {
	cases := []struct {
		name string
		in   timeInput
		want timeResult
	}{
		{
			name: "workday shorter than work day minutes",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(9, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{},
		},
		{
			name: "saturday shorter than half day minutes",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(10, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: daySaturday,
			},
			want: timeResult{},
		},
		{
			name: "sunday rule_shift shorter than work day minutes",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(10, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleShift, Day: daySunday,
			},
			want: timeResult{},
		},
		{
			name: "negative late clamps to zero",
			in: timeInput{
				CheckIn: clockPtr(7, 0), CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 60},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeDayTime(tc.in); got != tc.want {
				t.Errorf("computeDayTime() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestComputeDayTimeNilInputs(t *testing.T) {
	cases := []struct {
		name string
		in   timeInput
		want timeResult
	}{
		{
			name: "nil check_in",
			in: timeInput{
				CheckOut: clockPtr(18, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{},
		},
		{
			name: "nil check_out",
			in: timeInput{
				CheckIn: clockPtr(8, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{},
		},
		{
			name: "nil schedule_in rule_1 workday returns zero",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(18, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{},
		},
		{
			name: "nil schedule_in rule_1 sunday uses check_in to check_out",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(16, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: daySunday,
			},
			want: timeResult{LM: 480},
		},
		{
			name: "nil schedule_in rule_shift sunday returns zero",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(20, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleShift, Day: daySunday,
			},
			want: timeResult{},
		},
		{
			name: "nil schedule_in rule_shift holiday uses check_in to check_out",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(16, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleShift, Day: dayHoliday,
			},
			want: timeResult{LM: 480},
		},
		{
			name: "nil schedule_in rule_logshift workday returns zero",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(18, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleLogshift, Day: dayWorkday,
			},
			want: timeResult{},
		},
		{
			name: "nil schedule_in rule_logshift sunday is fixed 480",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(12, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleLogshift, Day: daySunday,
			},
			want: timeResult{LM: 480},
		},
		{
			name: "nil schedule_in rule_logshift holiday is fixed 480",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(12, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: ruleLogshift, Day: dayHoliday,
			},
			want: timeResult{LM: 480},
		},
		{
			name: "nil schedule_in rule_2 is allowed",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(18, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule2, Day: dayWorkday,
			},
			want: timeResult{Overtime: 60},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeDayTime(tc.in); got != tc.want {
				t.Errorf("computeDayTime() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestComputeDayTimeMaxCap(t *testing.T) {
	cases := []struct {
		name string
		in   timeInput
		want timeResult
	}{
		{
			name: "LM result capped at 180",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(13, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360, MaxMinutes: 180,
				Rule: rule1, Day: daySunday,
			},
			want: timeResult{LM: 180},
		},
		{
			name: "Overtime result capped at 180",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(13, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 0, HalfDayMinutes: 360, MaxMinutes: 180,
				Rule: rule2, Day: dayWorkday,
			},
			want: timeResult{Overtime: 180},
		},
		{
			name: "zero max means no cap",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(13, 0), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360, MaxMinutes: 0,
				Rule: rule1, Day: daySunday,
			},
			want: timeResult{LM: 300},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeDayTime(tc.in); got != tc.want {
				t.Errorf("computeDayTime() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestComputeDayTimeRounding(t *testing.T) {
	cases := []struct {
		name string
		in   timeInput
		want timeResult
	}{
		{
			name: "24 minutes rounds down to zero",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(17, 24), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				RoundingInterval: 30, RoundingThreshold: 5,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{},
		},
		{
			name: "25 minutes rounds up to 30",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(17, 25), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				RoundingInterval: 30, RoundingThreshold: 5,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 30},
		},
		{
			name: "54 minutes stays at 30",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(17, 54), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				RoundingInterval: 30, RoundingThreshold: 5,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 30},
		},
		{
			name: "55 minutes rounds up to 60",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(17, 55), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				RoundingInterval: 30, RoundingThreshold: 5,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 60},
		},
		{
			name: "84 minutes stays at 60",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(18, 24), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				RoundingInterval: 30, RoundingThreshold: 5,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 60},
		},
		{
			name: "85 minutes rounds up to 90",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(18, 25), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				RoundingInterval: 30, RoundingThreshold: 5,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 90},
		},
		{
			name: "sunday LM 24 minutes rounds down to zero",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(8, 24), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				RoundingInterval: 30, RoundingThreshold: 5,
				Rule: rule1, Day: daySunday,
			},
			want: timeResult{},
		},
		{
			name: "sunday LM 25 minutes rounds up to 30",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(8, 25), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				RoundingInterval: 30, RoundingThreshold: 5,
				Rule: rule1, Day: daySunday,
			},
			want: timeResult{LM: 30},
		},
		{
			name: "zero interval leaves minutes raw",
			in: timeInput{
				CheckIn: clockPtr(8, 0), CheckOut: clockPtr(17, 25), ScheduleIn: clockPtr(8, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 25},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeDayTime(tc.in); got != tc.want {
				t.Errorf("computeDayTime() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestComputeDayTimeRoundingBeforeCap(t *testing.T) {
	in := timeInput{
		CheckIn: clockPtr(8, 0), CheckOut: clockPtr(12, 5), ScheduleIn: clockPtr(8, 0),
		WorkDayMinutes: 540, HalfDayMinutes: 360, MaxMinutes: 180,
		RoundingInterval: 30, RoundingThreshold: 5,
		Rule: rule1, Day: daySunday,
	}
	// Raw LM is 245 -> rounded 240 -> capped 180.
	if got := computeDayTime(in); got.LM != 180 {
		t.Errorf("LM = %d, want 180 (rounded then capped)", got.LM)
	}
}

func TestComputeDayTimeOvernight(t *testing.T) {
	cases := []struct {
		name string
		in   timeInput
		want timeResult
	}{
		{
			name: "sunday rule_1 overnight is 720 minutes",
			in: timeInput{
				CheckIn: clockPtr(20, 0), CheckOut: clockPtr(8, 0), ScheduleIn: clockPtr(20, 0),
				WorkDayMinutes: 540, HalfDayMinutes: 360,
				Rule: rule1, Day: daySunday,
			},
			want: timeResult{LM: 720},
		},
		{
			name: "workday rule_1 overnight total is 720 minutes",
			in: timeInput{
				CheckIn: clockPtr(20, 0), CheckOut: clockPtr(8, 0), ScheduleIn: clockPtr(20, 0),
				WorkDayMinutes: 0, HalfDayMinutes: 360,
				Rule: rule1, Day: dayWorkday,
			},
			want: timeResult{Overtime: 720},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeDayTime(tc.in); got != tc.want {
				t.Errorf("computeDayTime() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
