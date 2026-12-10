package attendance

import (
	"strings"
	"time"
)

const defaultWorkHourMinutes = 480

// worktimeConfig holds the manual-sync settings that drive the analysis.
type worktimeConfig struct {
	HalfDay           bool
	WorktimeTolerance int
	LateTolerance     int
	RoundingTolerance int
	Templates         map[string]map[string]string
}

type worktimeInput struct {
	Date            string
	CheckIn         *time.Time
	CheckOut        *time.Time
	ScheduleIn      *time.Time
	WorkHourMinutes int
	EmployeeType    string
	Family          string
	LeaveCode       string
	IsDayoff        bool
	IsSunday        bool
	IsHoliday       bool
}

type worktimeResult struct {
	Status       string
	HariKerja    float64
	WaktuKerja   int
	Overtime     int
	ReviewStatus string
}

type worktimeDayKind int

const (
	worktimeWeekday worktimeDayKind = iota
	worktimeSaturday
	worktimeSunday
	worktimeHoliday
)

var worktimeRules = map[string]bool{
	"rule_1":                true,
	"rule_2":                true,
	"rule_longshift":        true,
	"rule_longshift_nolate": true,
	"rule_shift":            true,
	"rule_shift_nolate":     true,
}

// selectWorktimeRule resolves the template rule for an employee type and
// shift family. An empty or unknown cell always falls back to rule_2.
func selectWorktimeRule(cfg worktimeConfig, employeeType, family string) string {
	employeeType = strings.ToUpper(strings.TrimSpace(employeeType))
	family = strings.ToUpper(strings.TrimSpace(family))
	if fams, ok := cfg.Templates[employeeType]; ok {
		if rule, ok := fams[family]; ok {
			rule = strings.TrimSpace(rule)
			if worktimeRules[rule] {
				return rule
			}
		}
	}
	return "rule_2"
}

func worktimeDayKindFor(date string, isSunday, isHoliday bool) worktimeDayKind {
	if isHoliday {
		return worktimeHoliday
	}
	if isSunday {
		return worktimeSunday
	}
	if t, err := time.ParseInLocation("2006-01-02", date, time.Local); err == nil && t.Weekday() == time.Saturday {
		return worktimeSaturday
	}
	return worktimeWeekday
}

func lateMinutes(checkIn, scheduleIn *time.Time, tolerance int) int {
	if checkIn == nil || scheduleIn == nil {
		return 0
	}
	threshold := scheduleIn.Add(time.Duration(tolerance) * time.Minute)
	mins := int(checkIn.Sub(threshold).Minutes())
	if mins < 0 {
		return 0
	}
	return mins
}

// rawWorkMinutes implements the §9.2 rules. Rules that use schedule_in fall
// back to check_in when the shift has no start time.
func rawWorkMinutes(rule string, checkIn, checkOut, scheduleIn *time.Time, late int) int {
	if checkIn == nil || checkOut == nil {
		return 0
	}
	switch rule {
	case "rule_2", "rule_longshift_nolate", "rule_shift_nolate":
		mins := int(checkOut.Sub(*checkIn).Minutes())
		if mins < 0 {
			return 0
		}
		return mins
	default:
		start := checkIn
		if scheduleIn != nil {
			start = scheduleIn
		}
		mins := int(checkOut.Sub(*start).Minutes()) - late
		if mins < 0 {
			return 0
		}
		return mins
	}
}

// overtimeMinutes implements the §9.3 table. Holiday outranks Sunday, Sunday
// outranks Saturday.
func overtimeMinutes(rule string, raw, workHour, late int, day worktimeDayKind) int {
	switch rule {
	case "rule_1", "rule_2":
		return maxInt(0, raw-workHour)
	case "rule_longshift":
		switch day {
		case worktimeHoliday, worktimeSunday:
			return maxInt(0, 480-late)
		case worktimeSaturday:
			return maxInt(0, 300-late)
		default:
			return maxInt(0, 180-late)
		}
	case "rule_longshift_nolate":
		switch day {
		case worktimeHoliday, worktimeSunday:
			return 480
		case worktimeSaturday:
			return 300
		default:
			return 180
		}
	case "rule_shift":
		switch day {
		case worktimeHoliday:
			return maxInt(0, 480-late)
		case worktimeSaturday:
			return maxInt(0, 120-late)
		default:
			// Sunday that is not a holiday and weekdays have no overtime.
			return 0
		}
	case "rule_shift_nolate":
		switch day {
		case worktimeHoliday:
			return 480
		case worktimeSaturday:
			return 120
		default:
			return 0
		}
	}
	return 0
}

// hariKerjaForHadir applies worktime_tolerance_minutes to the day-fraction
// thresholds: a shortfall within tolerance still counts as that fraction.
func hariKerjaForHadir(raw, workHour int, halfDay bool, tolerance int) float64 {
	if workHour <= 0 {
		workHour = defaultWorkHourMinutes
	}
	effective := raw + tolerance
	if halfDay {
		if effective < workHour/2 {
			return -1
		}
		if effective < workHour {
			return 0.5
		}
		return 1
	}
	if effective < workHour {
		return -1
	}
	return 1
}

// reviewStatusForComplete compares the real work minutes; the tolerance is a
// hari_kerja grace and does not hide an under_hour review.
func reviewStatusForComplete(raw, workHour int) string {
	if raw > 900 {
		return "over_hour"
	}
	if raw < workHour {
		return "under_hour"
	}
	return "lengkap"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// computeWorktime applies the leave, status, hari_kerja, waktu_kerja,
// overtime, and review rules from the design. It is pure: the caller supplies
// every derived value.
func computeWorktime(in worktimeInput, cfg worktimeConfig) worktimeResult {
	res := worktimeResult{}

	leave := strings.ToUpper(strings.TrimSpace(in.LeaveCode))
	if leave != "" {
		switch leave {
		case "ITM":
			res.Status, res.HariKerja = "izin", -1
		case "IMT", "IPA":
			res.Status, res.HariKerja = "izin", 0
		case "SKT":
			res.Status, res.HariKerja = "sakit", 1
		default:
			res.Status, res.HariKerja = "cuti", 1
		}
		res.ReviewStatus = "lengkap"
		return res
	}

	shift := strings.EqualFold(strings.TrimSpace(in.EmployeeType), "SHIFT")
	hasIn, hasOut := in.CheckIn != nil, in.CheckOut != nil
	day := worktimeDayKindFor(in.Date, in.IsSunday, in.IsHoliday)

	switch {
	case hasIn && hasOut:
		lembur := (shift && in.IsHoliday) || (!shift && (in.IsHoliday || in.IsSunday))
		workHour := in.WorkHourMinutes
		if workHour <= 0 {
			workHour = defaultWorkHourMinutes
		}
		late := lateMinutes(in.CheckIn, in.ScheduleIn, cfg.LateTolerance)
		rule := selectWorktimeRule(cfg, in.EmployeeType, in.Family)
		raw := rawWorkMinutes(rule, in.CheckIn, in.CheckOut, in.ScheduleIn, late)
		res.WaktuKerja = raw
		res.Overtime = overtimeMinutes(rule, raw, workHour, late, day)
		if cfg.RoundingTolerance > 0 {
			res.Overtime = roundUpInterval(res.Overtime, 30, cfg.RoundingTolerance-1)
		}
		res.ReviewStatus = reviewStatusForComplete(raw, workHour)
		if lembur {
			res.Status, res.HariKerja = "lembur", 0
		} else {
			res.Status, res.HariKerja = "hadir", hariKerjaForHadir(raw, workHour, cfg.HalfDay, cfg.WorktimeTolerance)
		}
	case hasIn || hasOut:
		res.Status, res.HariKerja, res.ReviewStatus = "off", 0, "perhatian"
	default:
		if in.IsDayoff || (!shift && (in.IsSunday || in.IsHoliday)) {
			res.Status, res.HariKerja, res.ReviewStatus = "off", 0, "lengkap"
		} else {
			res.Status, res.HariKerja, res.ReviewStatus = "absent", -1, "perhatian"
		}
	}
	return res
}
