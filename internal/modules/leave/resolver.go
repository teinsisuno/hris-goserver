package leave

import (
	"encoding/json"

	"gorm.io/gorm"
)

type dayPlan struct {
	Date      string
	IsWorking bool
	Portion   float64
	Source    string
}

type DaySummary struct {
	DaysCalendar int
	DaysWorking  int
	DaysCharged  float64
	Days         []dayPlan
}

const (
	sourceRoster      = "roster"
	sourceWorkPattern = "work_pattern"
	sourceCalendar    = "calendar"
)

// Only Sunday is off by default. Saturday is a working (half) day in this
// company; the schedule UI already treats a calendar without weekend_days as
// Sunday-only, so the resolver must do the same.
var defaultWeekend = []int{0}

type rosterSnapshot struct {
	has  bool
	min  string
	max  string
	rows map[string]rosterDay
}

type DayResolver struct {
	db       *gorm.DB
	settings *LeaveSettings

	sourcesCache []string
	rosters      map[int64]*rosterSnapshot
	patterns     map[int64][]patternDetail
	patternDone  map[int64]bool
	holidays     map[string]bool
	holidaysDone bool
	weekends     map[int][]int
}

func NewDayResolver(db *gorm.DB, settings *LeaveSettings) *DayResolver {
	return &DayResolver{
		db:          db,
		settings:    settings,
		rosters:     map[int64]*rosterSnapshot{},
		patterns:    map[int64][]patternDetail{},
		patternDone: map[int64]bool{},
		holidays:    map[string]bool{},
		weekends:    map[int][]int{},
	}
}

func (r *DayResolver) sources() []string {
	if r.sourcesCache != nil {
		return r.sourcesCache
	}
	configured := r.settings.Array("working_day_source_priority")
	known := map[string]bool{sourceRoster: true, sourceWorkPattern: true, sourceCalendar: true}
	var ordered []string
	for _, s := range configured {
		if known[s] {
			ordered = append(ordered, s)
		}
	}
	foundCalendar := false
	for _, s := range ordered {
		if s == sourceCalendar {
			foundCalendar = true
		}
	}
	if !foundCalendar {
		ordered = append(ordered, sourceCalendar)
	}
	if len(ordered) == 0 {
		ordered = []string{sourceRoster, sourceWorkPattern, sourceCalendar}
	}
	r.sourcesCache = ordered
	return ordered
}

func (r *DayResolver) Resolve(employeeID int64, startDate, endDate string, typ *LeaveType) []dayPlan {
	dates := dateRange(startDate, endDate)
	if len(dates) == 0 {
		return []dayPlan{}
	}
	calendarDays := !typ.countsWorkingDays()

	out := make([]dayPlan, 0, len(dates))
	for _, date := range dates {
		plan := r.resolveDate(employeeID, date)
		if calendarDays {
			plan.Portion = 1
		}
		out = append(out, plan)
	}
	return out
}

func (r *DayResolver) Summarise(employeeID int64, startDate, endDate string, typ *LeaveType) DaySummary {
	days := r.Resolve(employeeID, startDate, endDate, typ)
	working := 0
	charged := 0.0
	for _, d := range days {
		if d.IsWorking {
			working++
		}
		charged += d.Portion
	}
	return DaySummary{
		DaysCalendar: len(days),
		DaysWorking:  working,
		DaysCharged:  round2(charged),
		Days:         days,
	}
}

// WorkingDay classifies one date using the configured source priority and
// ignores the leave type's day-count basis. Import uses this so Saturdays,
// Sundays and public holidays are always skipped, even for calendar-basis types.
func (r *DayResolver) WorkingDay(employeeID int64, date string) dayPlan {
	return r.resolveDate(employeeID, date)
}

func (r *DayResolver) resolveDate(employeeID int64, date string) dayPlan {
	plan := dayPlan{Date: date}

	for _, src := range r.sources() {
		switch src {
		case sourceRoster:
			snap := r.rosterFor(employeeID)
			if !snap.has || date < snap.min || date > snap.max {
				continue
			}
			row, ok := snap.rows[date]
			// is_sat only marks the weekday; Saturday is still a working
			// (usually half) day. Only Sunday, scheduled day-offs and public
			// holidays are non-working.
			working := ok && !row.IsSun && !row.IsHoliday && !r.isHoliday(date)
			plan.IsWorking = working
			plan.Source = sourceRoster
			if working {
				// A leave day is one day regardless of scheduled hours;
				// is_half_day describes working hours, not leave entitlement.
				plan.Portion = 1
			}
			return plan

		case sourceWorkPattern:
			details := r.patternFor(employeeID)
			if len(details) == 0 {
				continue
			}
			// Work-pattern days use ISO numbering (1=Mon … 7=Sun); Go's
			// Weekday() returns 0 for Sunday, so map it before matching.
			isoDow := weekdayOf(date)
			if isoDow == 0 {
				isoDow = 7
			}
			detail := details[0]
			for _, d := range details {
				if d.DayNumber == isoDow {
					detail = d
					break
				}
			}
			// A half_day pattern row is still a working day (Saturday half
			// shift) and counts as one leave day.
			working := (detail.IsWorkday || detail.IsHalfDay) && !r.isHoliday(date)
			plan.IsWorking = working
			plan.Source = sourceWorkPattern
			if working {
				plan.Portion = 1
			}
			return plan

		case sourceCalendar:
			dow := weekdayOf(date)
			working := !containsInt(r.weekendFor(date), dow) && !r.isHoliday(date)
			plan.IsWorking = working
			plan.Source = sourceCalendar
			if working {
				plan.Portion = 1
			}
			return plan
		}
	}

	// sources() always appends calendar, so this is only a defensive fallback.
	dow := weekdayOf(date)
	working := !containsInt(defaultWeekend, dow) && !r.isHoliday(date)
	plan.IsWorking = working
	plan.Source = sourceCalendar
	if working {
		plan.Portion = 1
	}
	return plan
}

func (r *DayResolver) rosterFor(employeeID int64) *rosterSnapshot {
	if snap, ok := r.rosters[employeeID]; ok {
		return snap
	}
	snap := &rosterSnapshot{rows: map[string]rosterDay{}}
	var cov struct {
		MinDate NDate `gorm:"column:min_date"`
		MaxDate NDate `gorm:"column:max_date"`
	}
	r.db.Table("sch_employee_shift_rosters").
		Select("MIN(date) AS min_date, MAX(date) AS max_date").
		Where("employee_id = ? AND deleted_at IS NULL", employeeID).Take(&cov)
	if cov.MinDate.Valid && cov.MaxDate.Valid {
		snap.has = true
		snap.min, snap.max = cov.MinDate.Str(), cov.MaxDate.Str()
		var rows []rosterDay
		r.db.Table("sch_employee_shift_rosters").
			Select("date, is_sat, is_sun, is_holiday, is_half_day, status").
			Where("employee_id = ? AND deleted_at IS NULL", employeeID).Scan(&rows)
		for _, row := range rows {
			snap.rows[row.Date.Str()] = row
		}
	}
	r.rosters[employeeID] = snap
	return snap
}

func (r *DayResolver) patternFor(employeeID int64) []patternDetail {
	if r.patternDone[employeeID] {
		return r.patterns[employeeID]
	}
	r.patternDone[employeeID] = true
	var pr struct {
		WorkPatternID *int64 `gorm:"column:work_pattern_id"`
	}
	r.db.Table("sch_employee_shift_rosters").
		Select("work_pattern_id").
		Where("employee_id = ? AND deleted_at IS NULL AND work_pattern_id IS NOT NULL", employeeID).
		Order("date DESC").Limit(1).Take(&pr)
	if pr.WorkPatternID == nil {
		return nil
	}
	var details []patternDetail
	r.db.Table("sch_work_pattern_details").
		Select("day_number, is_workday, is_half_day").
		Where("work_pattern_id = ?", *pr.WorkPatternID).
		Order("day_number").Scan(&details)
	r.patterns[employeeID] = details
	return details
}

func (r *DayResolver) isHoliday(date string) bool {
	if !r.holidaysDone {
		var rows []struct {
			Date Date `gorm:"column:date"`
		}
		r.db.Table("sch_holidays").Select("date").Where("deleted_at IS NULL").Scan(&rows)
		for _, row := range rows {
			r.holidays[row.Date.Str()] = true
		}
		r.holidaysDone = true
	}
	return r.holidays[date]
}

func (r *DayResolver) weekendFor(date string) []int {
	year := 0
	if t, ok := parseDate(date); ok {
		year = t.Year()
	}
	if v, ok := r.weekends[year]; ok {
		return v
	}

	var rawRow struct {
		WeekendDays *string `gorm:"column:weekend_days"`
	}
	r.db.Table("sch_working_calendars").Select("weekend_days").
		Where("year = ? AND is_active = 1 AND deleted_at IS NULL", year).Order("id").Limit(1).Scan(&rawRow)
	if rawRow.WeekendDays == nil {
		r.db.Table("sch_working_calendars").Select("weekend_days").
			Where("is_active = 1 AND deleted_at IS NULL").Order("year DESC").Limit(1).Scan(&rawRow)
	}

	result := defaultWeekend
	raw := rawRow.WeekendDays
	if raw != nil && *raw != "" && *raw != "null" {
		var nums []int
		if json.Unmarshal([]byte(*raw), &nums) == nil && len(nums) > 0 {
			result = nums
		} else {
			var strs []string
			if json.Unmarshal([]byte(*raw), &strs) == nil && len(strs) > 0 {
				out := make([]int, 0, len(strs))
				for _, s := range strs {
					out = append(out, atoiOr(s, 0))
				}
				result = out
			}
		}
	}
	r.weekends[year] = result
	return result
}

// ── Sumber ───────────────────────────────────────────────────────────────

type rosterDay struct {
	Date      Date    `gorm:"column:date"`
	IsSat     bool    `gorm:"column:is_sat"`
	IsSun     bool    `gorm:"column:is_sun"`
	IsHoliday bool    `gorm:"column:is_holiday"`
	IsHalfDay bool    `gorm:"column:is_half_day"`
	Status    *string `gorm:"column:status"`
}

type patternDetail struct {
	DayNumber int  `gorm:"column:day_number"`
	IsWorkday bool `gorm:"column:is_workday"`
	IsHalfDay bool `gorm:"column:is_half_day"`
}

func weekdayOf(date string) int {
	t, ok := parseDate(date)
	if !ok {
		return 0
	}
	return int(t.Weekday())
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func normalizeDateString(s string) string {
	if t, ok := parseAnyTime(s); ok {
		return t.Format("2006-01-02")
	}
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}
