package leave

import (
	"encoding/json"
	"time"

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

var defaultWeekend = []int{0, 6}

type DayResolver struct {
	db       *gorm.DB
	settings *LeaveSettings
}

func NewDayResolver(db *gorm.DB, settings *LeaveSettings) *DayResolver {
	return &DayResolver{db: db, settings: settings}
}

func (r *DayResolver) sources() []string {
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
		return []string{sourceRoster, sourceWorkPattern, sourceCalendar}
	}
	return ordered
}

func (r *DayResolver) Resolve(employeeID int64, startDate, endDate string, typ *LeaveType) []dayPlan {
	dates := dateRange(startDate, endDate)
	if len(dates) == 0 {
		return []dayPlan{}
	}
	calendarDays := !typ.countsWorkingDays()

	sources := r.sources()
	enabled := map[string]bool{}
	for _, s := range sources {
		enabled[s] = true
	}

	// Roster coverage (per employee) — only used for dates it actually covers.
	var rosterKeyed map[string]rosterDay
	var rosterMin, rosterMax string
	if enabled[sourceRoster] {
		var cov struct {
			MinDate NDate `gorm:"column:min_date"`
			MaxDate NDate `gorm:"column:max_date"`
		}
		r.db.Table("sch_employee_shift_rosters").
			Select("MIN(date) AS min_date, MAX(date) AS max_date").
			Where("employee_id = ? AND deleted_at IS NULL", employeeID).Take(&cov)
		if cov.MinDate.Valid && cov.MaxDate.Valid {
			rosterMin = cov.MinDate.Str()
			rosterMax = cov.MaxDate.Str()
			var rows []rosterDay
			r.db.Table("sch_employee_shift_rosters").
				Select("date, is_sat, is_sun, is_holiday, is_half_day, status").
				Where("employee_id = ? AND deleted_at IS NULL AND date BETWEEN ? AND ?", employeeID, rosterMin, rosterMax).
				Scan(&rows)
			rosterKeyed = map[string]rosterDay{}
			for _, row := range rows {
				rosterKeyed[row.Date.Str()] = row
			}
		}
	}

	// Work pattern details (from the employee's latest roster row).
	var patternDetails []patternDetail
	if enabled[sourceWorkPattern] {
		var pr struct {
			WorkPatternID *int64 `gorm:"column:work_pattern_id"`
		}
		r.db.Table("sch_employee_shift_rosters").
			Select("work_pattern_id").
			Where("employee_id = ? AND deleted_at IS NULL AND work_pattern_id IS NOT NULL", employeeID).
			Order("date DESC").Limit(1).Take(&pr)
		patternID := pr.WorkPatternID
		if patternID != nil {
			r.db.Table("sch_work_pattern_details").
				Select("day_number, is_workday, is_half_day").
				Where("work_pattern_id = ?", *patternID).
				Order("day_number").Scan(&patternDetails)
		}
	}

	// Calendar fallback pieces are always cheap to preload.
	holidays := r.holidayDates(dates)
	weekend := r.weekendDays(dates)

	out := make([]dayPlan, 0, len(dates))
	for _, date := range dates {
		plan := dayPlan{Date: date}
		answered := false

		// Walk the configured priority per date: the first source that can
		// answer wins, so a roster covering only part of the range falls back
		// for the uncovered dates instead of dropping them.
		for _, src := range sources {
			switch src {
			case sourceRoster:
				if rosterKeyed == nil || date < rosterMin || date > rosterMax {
					continue
				}
				row, ok := rosterKeyed[date]
				working := ok && !row.IsSat && !row.IsSun && !row.IsHoliday
				plan.IsWorking = working
				plan.Source = sourceRoster
				if working {
					if row.IsHalfDay {
						plan.Portion = 0.5
					} else {
						plan.Portion = 1
					}
				}
				answered = true

			case sourceWorkPattern:
				if len(patternDetails) == 0 {
					continue
				}
				dow := weekdayOf(date)
				detail := patternDetails[0]
				for _, d := range patternDetails {
					if d.DayNumber == dow {
						detail = d
						break
					}
				}
				working := detail.IsWorkday && !holidays[date]
				plan.IsWorking = working
				plan.Source = sourceWorkPattern
				if working {
					if detail.IsHalfDay {
						plan.Portion = 0.5
					} else {
						plan.Portion = 1
					}
				}
				answered = true

			case sourceCalendar:
				dow := weekdayOf(date)
				working := !containsInt(weekend, dow) && !holidays[date]
				plan.IsWorking = working
				plan.Source = sourceCalendar
				if working {
					plan.Portion = 1
				}
				answered = true
			}
			if answered {
				break
			}
		}

		if !answered {
			dow := weekdayOf(date)
			working := !containsInt(weekend, dow) && !holidays[date]
			plan.IsWorking = working
			plan.Source = sourceCalendar
			if working {
				plan.Portion = 1
			}
		}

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

func (r *DayResolver) holidayDates(dates []string) map[string]bool {
	out := map[string]bool{}
	if len(dates) == 0 {
		return out
	}
	var rows []struct {
		Date Date `gorm:"column:date"`
	}
	r.db.Table("sch_holidays").Select("date").
		Where("date BETWEEN ? AND ? AND deleted_at IS NULL", dates[0], dates[len(dates)-1]).Scan(&rows)
	for _, row := range rows {
		out[row.Date.Str()] = true
	}
	return out
}

func (r *DayResolver) weekendDays(dates []string) []int {
	if len(dates) == 0 {
		return defaultWeekend
	}
	year := 0
	if t, ok := parseDate(dates[0]); ok {
		year = t.Year()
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
	raw := rawRow.WeekendDays
	if raw == nil || *raw == "" || *raw == "null" {
		return defaultWeekend
	}
	var nums []int
	if json.Unmarshal([]byte(*raw), &nums) == nil && len(nums) > 0 {
		return nums
	}
	var strs []string
	if json.Unmarshal([]byte(*raw), &strs) == nil && len(strs) > 0 {
		out := make([]int, 0, len(strs))
		for _, s := range strs {
			out = append(out, atoiOr(s, 0))
		}
		return out
	}
	return defaultWeekend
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

var _ = time.Now
