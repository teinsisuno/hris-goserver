package schedule

// JSONText is a JSON column that serialises raw (never base64) and NULL as null.
type JSONText []byte

func (j *JSONText) Scan(v any) error {
	switch t := v.(type) {
	case nil:
		*j = nil
	case []byte:
		*j = append((*j)[:0], t...)
	case string:
		*j = append((*j)[:0], t...)
	}
	return nil
}

func (j JSONText) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return j, nil
}

const isoFmt = `'%Y-%m-%dT%H:%i:%s.000000Z'`

const workPatternCols = `id, uuid, code, name, description, employee_type, cut_off_date,
	sun_overtime, work_day, sat_type, is_half_day_all, work_day_hours, half_day_hours,
	wd_rest_hours, hd_rest_hours, is_active, created_by, updated_by,
	DATE_FORMAT(synced_at,'%Y-%m-%d %H:%i:%s') AS synced_at,
	DATE_FORMAT(created_at,` + isoFmt + `) AS created_at,
	DATE_FORMAT(updated_at,` + isoFmt + `) AS updated_at,
	DATE_FORMAT(deleted_at,` + isoFmt + `) AS deleted_at`

type workPattern struct {
	ID              int64               `gorm:"column:id" json:"id"`
	UUID            string              `gorm:"column:uuid" json:"uuid"`
	Code            string              `gorm:"column:code" json:"code"`
	Name            string              `gorm:"column:name" json:"name"`
	Description     *string             `gorm:"column:description" json:"description"`
	EmployeeType    *string             `gorm:"column:employee_type" json:"employee_type"`
	CutOffDate      *int64              `gorm:"column:cut_off_date" json:"cut_off_date"`
	SunOvertime     bool                `gorm:"column:sun_overtime" json:"sun_overtime"`
	WorkDay         int64               `gorm:"column:work_day" json:"work_day"`
	SatType         string              `gorm:"column:sat_type" json:"sat_type"`
	IsHalfDayAll    bool                `gorm:"column:is_half_day_all" json:"is_half_day_all"`
	WorkDayHours    int64               `gorm:"column:work_day_hours" json:"work_day_hours"`
	HalfDayHours    int64               `gorm:"column:half_day_hours" json:"half_day_hours"`
	WdRestHours     int64               `gorm:"column:wd_rest_hours" json:"wd_rest_hours"`
	HdRestHours     int64               `gorm:"column:hd_rest_hours" json:"hd_rest_hours"`
	IsActive        bool                `gorm:"column:is_active" json:"is_active"`
	CreatedBy       *int64              `gorm:"column:created_by" json:"created_by"`
	UpdatedBy       *int64              `gorm:"column:updated_by" json:"updated_by"`
	SyncedAt        *string             `gorm:"column:synced_at" json:"synced_at"`
	CreatedAt       *string             `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       *string             `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt       *string             `gorm:"column:deleted_at" json:"deleted_at"`
	Details         []workPatternDetail `gorm:"-" json:"details"`
	WorkPatternType *workPatternType    `gorm:"-" json:"work_pattern_type"`
}

const workPatternDetailCols = `id, uuid, work_pattern_id, shift_id, name, cycle_day,
	day_number, day_type, is_workday, is_half_day, date_label,
	DATE_FORMAT(created_at,` + isoFmt + `) AS created_at,
	DATE_FORMAT(updated_at,` + isoFmt + `) AS updated_at`

type workPatternDetail struct {
	ID            int64   `gorm:"column:id" json:"id"`
	UUID          string  `gorm:"column:uuid" json:"uuid"`
	WorkPatternID int64   `gorm:"column:work_pattern_id" json:"work_pattern_id"`
	ShiftID       *int64  `gorm:"column:shift_id" json:"shift_id"`
	Name          *string `gorm:"column:name" json:"name"`
	CycleDay      int64   `gorm:"column:cycle_day" json:"cycle_day"`
	DayNumber     int64   `gorm:"column:day_number" json:"day_number"`
	DayType       string  `gorm:"column:day_type" json:"day_type"`
	IsWorkday     bool    `gorm:"column:is_workday" json:"is_workday"`
	IsHalfDay     bool    `gorm:"column:is_half_day" json:"is_half_day"`
	DateLabel     *string `gorm:"column:date_label" json:"date_label"`
	DayName       *string `gorm:"column:day_name" json:"day_name"`
	CreatedAt     *string `gorm:"column:created_at" json:"created_at"`
	UpdatedAt     *string `gorm:"column:updated_at" json:"updated_at"`
}

type workPatternType struct {
	ID         int64   `gorm:"column:id" json:"id"`
	UUID       string  `gorm:"column:uuid" json:"uuid"`
	Code       string  `gorm:"column:code" json:"code"`
	Name       string  `gorm:"column:name" json:"name"`
	Label      *string `gorm:"column:label" json:"label"`
	Keterangan *string `gorm:"column:keterangan" json:"keterangan"`
	CreatedBy  *int64  `gorm:"column:created_by" json:"created_by"`
	UpdatedBy  *int64  `gorm:"column:updated_by" json:"updated_by"`
	SyncedAt   *string `gorm:"column:synced_at" json:"synced_at"`
	CreatedAt  *string `gorm:"column:created_at" json:"created_at"`
	UpdatedAt  *string `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt  *string `gorm:"column:deleted_at" json:"deleted_at"`
}

const shiftCols = `id, uuid, work_pattern_id, code, name, external_code,
	work_hour_start, work_hour_end, shift_checkin_options,
	check_in_start, check_in_end, check_out_start, check_out_end,
	is_overnight, check_out_overnight_start, check_out_overnight_end,
	tolerance_minutes, min_work_hours, has_overtime, has_modifier,
	is_weekend, is_dayoff, is_active, metadata, created_by, updated_by,
	DATE_FORMAT(synced_at,'%Y-%m-%d %H:%i:%s') AS synced_at,
	DATE_FORMAT(created_at,` + isoFmt + `) AS created_at,
	DATE_FORMAT(updated_at,` + isoFmt + `) AS updated_at,
	DATE_FORMAT(deleted_at,` + isoFmt + `) AS deleted_at`

type shift struct {
	ID                     int64     `gorm:"column:id" json:"id"`
	UUID                   string    `gorm:"column:uuid" json:"uuid"`
	WorkPatternID          *int64    `gorm:"column:work_pattern_id" json:"work_pattern_id"`
	Code                   string    `gorm:"column:code" json:"code"`
	Name                   string    `gorm:"column:name" json:"name"`
	ExternalCode           *string   `gorm:"column:external_code" json:"external_code"`
	WorkHourStart          *string   `gorm:"column:work_hour_start" json:"work_hour_start"`
	WorkHourEnd            *string   `gorm:"column:work_hour_end" json:"work_hour_end"`
	ShiftCheckinOptions    *string   `gorm:"column:shift_checkin_options" json:"shift_checkin_options"`
	CheckInStart           *string   `gorm:"column:check_in_start" json:"check_in_start"`
	CheckInEnd             *string   `gorm:"column:check_in_end" json:"check_in_end"`
	CheckOutStart          *string   `gorm:"column:check_out_start" json:"check_out_start"`
	CheckOutEnd            *string   `gorm:"column:check_out_end" json:"check_out_end"`
	IsOvernight            bool      `gorm:"column:is_overnight" json:"is_overnight"`
	CheckOutOvernightStart *string   `gorm:"column:check_out_overnight_start" json:"check_out_overnight_start"`
	CheckOutOvernightEnd   *string   `gorm:"column:check_out_overnight_end" json:"check_out_overnight_end"`
	ToleranceMinutes       int64     `gorm:"column:tolerance_minutes" json:"tolerance_minutes"`
	MinWorkHours           *int64    `gorm:"column:min_work_hours" json:"min_work_hours"`
	HasOvertime            bool      `gorm:"column:has_overtime" json:"has_overtime"`
	HasModifier            bool      `gorm:"column:has_modifier" json:"has_modifier"`
	IsWeekend              bool      `gorm:"column:is_weekend" json:"is_weekend"`
	IsDayoff               bool      `gorm:"column:is_dayoff" json:"is_dayoff"`
	IsActive               bool      `gorm:"column:is_active" json:"is_active"`
	Metadata               JSONText  `gorm:"column:metadata" json:"metadata"`
	CreatedBy              *int64    `gorm:"column:created_by" json:"created_by"`
	UpdatedBy              *int64    `gorm:"column:updated_by" json:"updated_by"`
	SyncedAt               *string   `gorm:"column:synced_at" json:"synced_at"`
	CreatedAt              *string   `gorm:"column:created_at" json:"created_at"`
	UpdatedAt              *string   `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt              *string   `gorm:"column:deleted_at" json:"deleted_at"`
	FamilyWarnings         []warning `gorm:"-" json:"family_warnings"`
}

type warning struct {
	Kode  string `json:"kode"`
	Pesan string `json:"pesan"`
}

const calendarCols = `id, uuid, name, year, description, weekend_days, is_active,
	created_by, updated_by,
	DATE_FORMAT(synced_at,'%Y-%m-%d %H:%i:%s') AS synced_at,
	DATE_FORMAT(created_at,` + isoFmt + `) AS created_at,
	DATE_FORMAT(updated_at,` + isoFmt + `) AS updated_at,
	DATE_FORMAT(deleted_at,` + isoFmt + `) AS deleted_at`

type workingCalendar struct {
	ID          int64     `gorm:"column:id" json:"id"`
	UUID        string    `gorm:"column:uuid" json:"uuid"`
	Name        string    `gorm:"column:name" json:"name"`
	Year        int64     `gorm:"column:year" json:"year"`
	Description *string   `gorm:"column:description" json:"description"`
	WeekendDays JSONText  `gorm:"column:weekend_days" json:"weekend_days"`
	IsActive    bool      `gorm:"column:is_active" json:"is_active"`
	CreatedBy   *int64    `gorm:"column:created_by" json:"created_by"`
	UpdatedBy   *int64    `gorm:"column:updated_by" json:"updated_by"`
	SyncedAt    *string   `gorm:"column:synced_at" json:"synced_at"`
	CreatedAt   *string   `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   *string   `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt   *string   `gorm:"column:deleted_at" json:"deleted_at"`
	Holidays    []holiday `gorm:"-" json:"holidays"`
}

const holidayCols = `id, uuid, working_calendar_id,
	DATE_FORMAT(date,'%Y-%m-%d') AS date, name, description, type,
	is_national_holiday, is_company_holiday, created_by, updated_by,
	DATE_FORMAT(synced_at,'%Y-%m-%d %H:%i:%s') AS synced_at,
	DATE_FORMAT(created_at,` + isoFmt + `) AS created_at,
	DATE_FORMAT(updated_at,` + isoFmt + `) AS updated_at,
	DATE_FORMAT(deleted_at,` + isoFmt + `) AS deleted_at`

type holiday struct {
	ID                int64   `gorm:"column:id" json:"id"`
	UUID              string  `gorm:"column:uuid" json:"uuid"`
	WorkingCalendarID *int64  `gorm:"column:working_calendar_id" json:"working_calendar_id"`
	Date              string  `gorm:"column:date" json:"date"`
	Name              *string `gorm:"column:name" json:"name"`
	Description       *string `gorm:"column:description" json:"description"`
	Type              string  `gorm:"column:type" json:"type"`
	IsNationalHoliday bool    `gorm:"column:is_national_holiday" json:"is_national_holiday"`
	IsCompanyHoliday  bool    `gorm:"column:is_company_holiday" json:"is_company_holiday"`
	CreatedBy         *int64  `gorm:"column:created_by" json:"created_by"`
	UpdatedBy         *int64  `gorm:"column:updated_by" json:"updated_by"`
	SyncedAt          *string `gorm:"column:synced_at" json:"synced_at"`
	CreatedAt         *string `gorm:"column:created_at" json:"created_at"`
	UpdatedAt         *string `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt         *string `gorm:"column:deleted_at" json:"deleted_at"`
}

// rosterRow is the internal projection used by the read grid and the picker.
type rosterRow struct {
	ID              int64   `gorm:"column:id"`
	EmployeeID      int64   `gorm:"column:employee_id"`
	ShiftID         *int64  `gorm:"column:shift_id"`
	WorkPatternID   *int64  `gorm:"column:work_pattern_id"`
	Date            string  `gorm:"column:date"`
	ShiftCode       *string `gorm:"column:shift_code"`
	WorkPatternType *string `gorm:"column:work_pattern_type"`
	ExternalCode    *string `gorm:"column:external_code"`
	IsHoliday       bool    `gorm:"column:is_holiday"`
	IsLeave         bool    `gorm:"column:is_leave"`
	IsPermit        bool    `gorm:"column:is_permit"`
	LeaveID         *int64  `gorm:"column:leave_id"`
	Status          string  `gorm:"column:status"`
	Source          *string `gorm:"column:source"`
	// joined shift
	ShiftJoinCode     *string `gorm:"column:shift_join_code"`
	ShiftJoinName     *string `gorm:"column:shift_join_name"`
	ShiftJoinExternal *string `gorm:"column:shift_join_external"`
	ShiftJoinIsDayoff *bool   `gorm:"column:shift_join_is_dayoff"`
}

const rosterLiteCols = `r.id, r.employee_id, r.shift_id, r.work_pattern_id,
	DATE_FORMAT(r.date,'%Y-%m-%d') AS date, r.shift_code, r.work_pattern_type,
	r.external_code, r.is_holiday, r.is_leave, r.is_permit, r.leave_id, r.status, r.source,
	s.code AS shift_join_code, s.name AS shift_join_name,
	s.external_code AS shift_join_external, s.is_dayoff AS shift_join_is_dayoff`

const rosterGridCols = `r.id, r.employee_id, r.shift_id, r.work_pattern_id,
	DATE_FORMAT(r.date,'%Y-%m-%d') AS date, r.shift_code, r.work_pattern_type,
	r.external_code, r.is_holiday, r.is_leave, r.is_permit, r.leave_id, r.status, r.source,
	s.code AS shift_join_code, s.name AS shift_join_name,
	s.external_code AS shift_join_external, s.is_dayoff AS shift_join_is_dayoff`

// pickRoster resolves duplicate (employee_id, date) rows deterministically:
// prefer a row with a non-null shift_id, then the lowest id.
func pickRoster(rows []rosterRow) *rosterRow {
	var best *rosterRow
	for i := range rows {
		row := &rows[i]
		if best == nil {
			best = row
			continue
		}
		if (row.ShiftID != nil) != (best.ShiftID != nil) {
			if row.ShiftID != nil {
				best = row
			}
			continue
		}
		if row.ID < best.ID {
			best = row
		}
	}
	return best
}

// groupRosterPicks collapses a slice of rows into per-date picks.
func groupRosterPicks(rows []rosterRow) map[string]*rosterRow {
	byDate := map[string][]rosterRow{}
	for _, row := range rows {
		byDate[row.Date] = append(byDate[row.Date], row)
	}
	out := map[string]*rosterRow{}
	for date, group := range byDate {
		out[date] = pickRoster(group)
	}
	return out
}
