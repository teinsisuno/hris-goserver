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
// outranks Saturday. scan is the full check_out − check_in duration in minutes.
func overtimeMinutes(rule string, raw, workHour, late, scan int, day worktimeDayKind) int {
	switch rule {
	case "rule_1", "rule_2":
		return maxInt(0, raw-workHour)
	case "rule_longshift":
		switch day {
		case worktimeHoliday:
			return maxInt(0, 480-late)
		case worktimeSunday:
			// Hari Minggu tanpa batas 480-late: seluruh jam scan dihitung lembur.
			return maxInt(0, scan)
		case worktimeSaturday:
			return maxInt(0, 300-late)
		default:
			return maxInt(0, 180-late)
		}
	case "rule_longshift_nolate":
		switch day {
		case worktimeHoliday:
			return 480
		case worktimeSunday:
			// Hari Minggu tanpa batas 480: seluruh jam scan dihitung lembur.
			return maxInt(0, scan)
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

// hariKerjaForHadir maps a hadir row's work minutes to its day fraction:
// below half the work day is 0, within two hours of the work day is 0.5, and
// the rest is 1. The worktime_half_day/worktime_tolerance_minutes settings no
// longer affect HK.
func hariKerjaForHadir(raw, workHour int) float64 {
	if workHour <= 0 {
		workHour = defaultWorkHourMinutes
	}
	if raw < workHour/2 {
		return 0
	}
	if raw < workHour-120 {
		return 0.5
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

// worktimeScanResult computes raw work minutes, overtime, effective work
// hours, and review status for a row with both scans present.
func worktimeScanResult(in worktimeInput, cfg worktimeConfig, day worktimeDayKind) (raw, overtime, workHour int, review string) {
	workHour = in.WorkHourMinutes
	if workHour <= 0 {
		workHour = defaultWorkHourMinutes
	}
	late := lateMinutes(in.CheckIn, in.ScheduleIn, cfg.LateTolerance)
	rule := selectWorktimeRule(cfg, in.EmployeeType, in.Family)
	raw = rawWorkMinutes(rule, in.CheckIn, in.CheckOut, in.ScheduleIn, late)
	scan := 0
	if in.CheckIn != nil && in.CheckOut != nil {
		scan = maxInt(0, int(in.CheckOut.Sub(*in.CheckIn).Minutes()))
	}
	overtime = overtimeMinutes(rule, raw, workHour, late, scan, day)
	if cfg.RoundingTolerance > 0 {
		overtime = roundUpInterval(overtime, 30, cfg.RoundingTolerance-1)
	}
	review = reviewStatusForComplete(raw, workHour)
	return raw, overtime, workHour, review
}

// computeWorktime applies the day-type, leave, scan, hari_kerja,
// waktu_kerja, overtime, and review rules from the design. It is pure: the
// caller supplies every derived value.
func computeWorktime(in worktimeInput, cfg worktimeConfig) worktimeResult {
	res := worktimeResult{}

	shift := strings.EqualFold(strings.TrimSpace(in.EmployeeType), "SHIFT")
	hasIn, hasOut := in.CheckIn != nil, in.CheckOut != nil
	day := worktimeDayKindFor(in.Date, in.IsSunday, in.IsHoliday)

	// 1. Hari off / dayoff.
	if in.IsDayoff {
		res.Status, res.HariKerja = "off", 0
		res.ReviewStatus = "lengkap"
		if hasIn || hasOut {
			res.ReviewStatus = "perhatian"
		}
		return res
	}

	// 2. Minggu / hari libur.
	lemburDay := (shift && in.IsHoliday) || (!shift && (in.IsHoliday || in.IsSunday))
	if lemburDay {
		if hasIn && hasOut {
			raw, overtime, _, _ := worktimeScanResult(in, cfg, day)
			// rule_1/rule_2: seluruh jam di Minggu/libur dihitung lembur (LM)
			// dari check_in sampai check_out, bukan hanya kelebihan jam kerja.
			rule := selectWorktimeRule(cfg, in.EmployeeType, in.Family)
			if rule == "rule_1" || rule == "rule_2" {
				overtime = int(in.CheckOut.Sub(*in.CheckIn).Minutes())
				if overtime < 0 {
					overtime = 0
				}
				if cfg.RoundingTolerance > 0 {
					overtime = roundUpInterval(overtime, 30, cfg.RoundingTolerance-1)
				}
			}
			res.Status, res.HariKerja = "lembur", 0
			res.WaktuKerja, res.Overtime = raw, overtime
			// Semua jam di hari Minggu/libur dihitung lembur, sehingga tidak
			// ada review under_hour/over_hour terhadap jam kerja standar.
			res.ReviewStatus = "lengkap"
			return res
		}
		if !shift {
			res.Status, res.HariKerja = "off", 0
			res.ReviewStatus = "lengkap"
			if hasIn || hasOut {
				res.ReviewStatus = "perhatian"
			}
			return res
		}
		if hasIn || hasOut {
			res.Status, res.HariKerja, res.ReviewStatus = "off", 0, "perhatian"
			return res
		}
		res.Status, res.HariKerja, res.ReviewStatus = "absent", -1, "perhatian"
		return res
	}

	// 3. Status cuti / izin / sakit (pengajuan cuti approved).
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

	// 4. Jam scan.
	if hasIn && hasOut {
		raw, overtime, workHour, review := worktimeScanResult(in, cfg, day)
		res.Status = "hadir"
		res.HariKerja = hariKerjaForHadir(raw, workHour)
		res.WaktuKerja, res.Overtime, res.ReviewStatus = raw, overtime, review
		return res
	}
	if hasIn || hasOut {
		res.Status, res.HariKerja, res.ReviewStatus = "off", 0, "perhatian"
		return res
	}
	res.Status, res.HariKerja, res.ReviewStatus = "absent", -1, "perhatian"
	return res
}
