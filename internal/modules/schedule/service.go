package schedule

import (
	"encoding/json"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"hris/internal/domain"
)

// Service is the Schedule module's read/write contract for other packages.
// Other modules may read sch_* tables directly until their own module is
// migrated, but writes must go through this service.
type Service struct {
	DB *gorm.DB
}

func NewService(db *gorm.DB) *Service { return &Service{DB: db} }

// RosterDay is one resolved roster cell.
type RosterDay struct {
	Date            string  `json:"date"`
	ShiftID         *int64  `json:"shift_id"`
	WorkPatternID   *int64  `json:"work_pattern_id"`
	ShiftCode       *string `json:"shift_code"`
	ExternalCode    *string `json:"external_code"`
	WorkPatternType *string `json:"work_pattern_type"`
	IsHoliday       bool    `json:"is_holiday"`
	IsLeave         bool    `json:"is_leave"`
	IsPermit        bool    `json:"is_permit"`
	LeaveID         *int64  `json:"leave_id"`
	Status          string  `json:"status"`
	Source          *string `json:"source"`
}

// PeriodEmployees returns the Karyawan Periode members for a pay period,
// optionally restricted to one work base.
func (s *Service) PeriodEmployees(periodID int64, workBaseID *int64) []int64 {
	var wb int64
	if workBaseID != nil {
		wb = *workBaseID
	}
	ids := domain.PeriodMembers(s.DB, periodID, wb)
	if len(ids) == 0 {
		return ids
	}
	var alive []int64
	s.DB.Table("employees").Where("id IN ? AND deleted_at IS NULL", ids).Pluck("id", &alive)
	if alive == nil {
		alive = []int64{}
	}
	return alive
}

// RosterDetail is the full roster/shift projection used by Attendance. It
// carries the check-in/out windows and work-pattern metadata that the prepare,
// audit, and overtime engines need.
type RosterDetail struct {
	ID              int64   `json:"id"`
	EmployeeID      int64   `json:"employee_id"`
	ShiftID         *int64  `json:"shift_id"`
	WorkPatternID   *int64  `json:"work_pattern_id"`
	Date            string  `json:"date"`
	ShiftCode       *string `json:"shift_code"`
	WorkPatternType *string `json:"work_pattern_type"`
	ExternalCode    *string `json:"external_code"`
	IsHoliday       bool    `json:"is_holiday"`
	IsSat           bool    `json:"is_sat"`
	IsSun           bool    `json:"is_sun"`

	ShiftExternal   *string `json:"shift_external"`
	ShiftWorkStart  *string `json:"shift_work_start"`
	ShiftWorkEnd    *string `json:"shift_work_end"`
	CheckInStart    *string `json:"check_in_start"`
	CheckInEnd      *string `json:"check_in_end"`
	CheckOutStart   *string `json:"check_out_start"`
	CheckOutEnd     *string `json:"check_out_end"`
	CheckOutOvStart *string `json:"check_out_ov_start"`
	CheckOutOvEnd   *string `json:"check_out_ov_end"`
	IsOvernight     bool    `json:"is_overnight"`
	Tolerance       int     `json:"tolerance_minutes"`
	HasModifier     bool    `json:"has_modifier"`
	ShiftMetadata   *string `json:"shift_metadata"`
	IsDayoff        bool    `json:"is_dayoff"`

	WPEmployeeType *string `json:"wp_employee_type"`
	WPCode         *string `json:"wp_code"`
	WPWorkDayHours *int64  `json:"wp_work_day_hours"`
	WPHalfDayHours *int64  `json:"wp_half_day_hours"`
	WPSatType      *string `json:"wp_sat_type"`
}

// RosterDetails returns one resolved roster row per employee/date with the full
// shift and work-pattern projection. Duplicates are resolved with the same
// deterministic rule as RosterRange.
func (s *Service) RosterDetails(employeeIDs []int64, start, end string) (map[int64]map[string]RosterDetail, error) {
	out := map[int64]map[string]RosterDetail{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []RosterDetail
	if err := s.DB.Raw(`SELECT r.id, r.employee_id, r.shift_id, r.work_pattern_id,
		DATE_FORMAT(r.date,'%Y-%m-%d') AS date, r.shift_code, r.work_pattern_type, r.external_code,
		r.is_holiday, r.is_sat, r.is_sun,
		s.external_code AS shift_external,
		TIME_FORMAT(s.work_hour_start,'%H:%i:%s') AS shift_work_start,
		TIME_FORMAT(s.work_hour_end,'%H:%i:%s') AS shift_work_end,
		TIME_FORMAT(s.check_in_start,'%H:%i:%s') AS check_in_start,
		TIME_FORMAT(s.check_in_end,'%H:%i:%s') AS check_in_end,
		TIME_FORMAT(s.check_out_start,'%H:%i:%s') AS check_out_start,
		TIME_FORMAT(s.check_out_end,'%H:%i:%s') AS check_out_end,
		TIME_FORMAT(s.check_out_overnight_start,'%H:%i:%s') AS check_out_ov_start,
		TIME_FORMAT(s.check_out_overnight_end,'%H:%i:%s') AS check_out_ov_end,
		s.is_overnight, s.tolerance_minutes, s.has_modifier,
		s.metadata AS shift_metadata, s.is_dayoff,
		w.employee_type AS wp_employee_type, w.code AS wp_code,
		w.work_day_hours AS wp_work_day_hours, w.half_day_hours AS wp_half_day_hours,
		w.sat_type AS wp_sat_type
		FROM sch_employee_shift_rosters r
		LEFT JOIN sch_shifts s ON s.id = r.shift_id AND s.deleted_at IS NULL
		LEFT JOIN sch_work_patterns w ON w.id = r.work_pattern_id AND w.deleted_at IS NULL
		WHERE r.deleted_at IS NULL AND r.date BETWEEN ? AND ? AND r.employee_id IN ?
		ORDER BY r.employee_id, r.date, r.id`, start, end, employeeIDs).Scan(&rows).Error; err != nil {
		return nil, err
	}
	perEmp := map[int64][]RosterDetail{}
	for _, row := range rows {
		perEmp[row.EmployeeID] = append(perEmp[row.EmployeeID], row)
	}
	for empID, list := range perEmp {
		byDate := map[string][]RosterDetail{}
		for _, row := range list {
			byDate[row.Date] = append(byDate[row.Date], row)
		}
		days := map[string]RosterDetail{}
		for date, group := range byDate {
			days[date] = pickRosterDetail(group)
		}
		out[empID] = days
	}
	return out, nil
}

func pickRosterDetail(rows []RosterDetail) RosterDetail {
	best := 0
	for i := 1; i < len(rows); i++ {
		a, b := rows[i], rows[best]
		ak, bk := 1, 1
		if a.ShiftID != nil {
			ak = 0
		}
		if b.ShiftID != nil {
			bk = 0
		}
		if ak < bk || (ak == bk && a.ID < b.ID) {
			best = i
		}
	}
	return rows[best]
}

// WorkPatternRef is the work-pattern projection used by Attendance.
type WorkPatternRef struct {
	ID           int64   `json:"id"`
	Code         *string `json:"code"`
	EmployeeType *string `json:"employee_type"`
	WorkDayHours *int64  `json:"work_day_hours"`
	HalfDayHours *int64  `json:"half_day_hours"`
	SatType      *string `json:"sat_type"`
}

func (s *Service) WorkPatterns(ids []int64) (map[int64]WorkPatternRef, error) {
	out := map[int64]WorkPatternRef{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []WorkPatternRef
	if err := s.DB.Raw(`SELECT id, code, employee_type, work_day_hours, half_day_hours, sat_type
		FROM sch_work_patterns WHERE id IN ? AND deleted_at IS NULL`, ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}

// RosterRange returns one resolved roster row per employee/date. Duplicates are
// resolved deterministically by preferring a row with a shift, then lowest id.
func (s *Service) RosterRange(employeeIDs []int64, start, end string) map[int64]map[string]RosterDay {
	out := map[int64]map[string]RosterDay{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []rosterRow
	s.DB.Raw(`SELECT `+rosterGridCols+`
		FROM sch_employee_shift_rosters r
		LEFT JOIN sch_shifts s ON s.id = r.shift_id AND s.deleted_at IS NULL
		WHERE r.deleted_at IS NULL AND r.date BETWEEN ? AND ? AND r.employee_id IN ?
		ORDER BY r.employee_id, r.date, r.id`, start, end, employeeIDs).Scan(&rows)
	perEmp := map[int64][]rosterRow{}
	for _, row := range rows {
		perEmp[row.EmployeeID] = append(perEmp[row.EmployeeID], row)
	}
	for empID, list := range perEmp {
		picks := groupRosterPicks(list)
		days := map[string]RosterDay{}
		for date, row := range picks {
			days[date] = RosterDay{
				Date:            date,
				ShiftID:         row.ShiftID,
				WorkPatternID:   row.WorkPatternID,
				ShiftCode:       row.ShiftCode,
				ExternalCode:    row.ExternalCode,
				WorkPatternType: row.WorkPatternType,
				IsHoliday:       row.IsHoliday,
				IsLeave:         row.IsLeave,
				IsPermit:        row.IsPermit,
				LeaveID:         row.LeaveID,
				Status:          row.Status,
				Source:          row.Source,
			}
		}
		out[empID] = days
	}
	return out
}

// WeekendDays returns the canonical weekend days for a year. Empty/missing
// calendars default to Sunday, matching the leave resolver.
func (s *Service) WeekendDays(year int) []int {
	var row struct {
		WeekendDays JSONText `gorm:"column:weekend_days"`
	}
	err := s.DB.Table("sch_working_calendars").
		Select("weekend_days").
		Where("year = ? AND deleted_at IS NULL", year).
		Order("is_active DESC, id DESC").
		Limit(1).
		Take(&row).Error
	if err != nil || len(row.WeekendDays) == 0 {
		return []int{0}
	}
	var days []int
	if err := json.Unmarshal(row.WeekendDays, &days); err != nil || len(days) == 0 {
		return []int{0}
	}
	return days
}

// HolidaysInRange returns holidays from the canonical (active) calendar for
// each date's year. When no active calendar exists, the latest calendar for
// that year is used.
func (s *Service) HolidaysInRange(start, end string) map[string]bool {
	var rows []struct {
		Date string `gorm:"column:date"`
	}
	s.DB.Raw(`SELECT DISTINCT DATE_FORMAT(h.date,'%Y-%m-%d') AS date
		FROM sch_holidays h
		JOIN sch_working_calendars c ON c.id = h.working_calendar_id AND c.deleted_at IS NULL
		WHERE h.deleted_at IS NULL AND h.date BETWEEN ? AND ?
		  AND c.id = (
			SELECT c2.id FROM sch_working_calendars c2
			WHERE c2.year = YEAR(h.date) AND c2.deleted_at IS NULL
			ORDER BY c2.is_active DESC, c2.id DESC LIMIT 1
		  )`, start, end).Scan(&rows)
	out := map[string]bool{}
	for _, row := range rows {
		out[row.Date] = true
	}
	return out
}

// LeaveRosterInput is one approved/cancelled leave applied to the roster.
type LeaveRosterInput struct {
	EmployeeID int64
	LeaveID    int64
	Code       string
	Category   string
	StartDate  string
	EndDate    string
	Actor      any
}

// ApplyLeave updates existing roster cells and creates missing ones using the
// employee's latest known work pattern. Rows without a resolvable pattern are
// skipped; the caller may report that to the user.
func (s *Service) ApplyLeave(tx *gorm.DB, in LeaveRosterInput) error {
	isLeave, isPermit := leaveFlags(in.Category)
	patternID, patternType := latestPattern(tx, in.EmployeeID)
	dates := dateRange(in.StartDate, in.EndDate)
	for _, date := range dates {
		var existing []rosterRow
		tx.Raw(`SELECT `+rosterLiteCols+`
			FROM sch_employee_shift_rosters r
			LEFT JOIN sch_shifts s ON s.id = r.shift_id AND s.deleted_at IS NULL
			WHERE r.deleted_at IS NULL AND r.employee_id = ? AND r.date = ?
			ORDER BY r.id`, in.EmployeeID, date).Scan(&existing)
		row := pickRoster(existing)
		data := map[string]any{
			"external_code": in.Code,
			"is_leave":      isLeave,
			"is_permit":     isPermit,
			"leave_id":      in.LeaveID,
			"updated_by":    in.Actor,
			"updated_at":    gorm.Expr("NOW()"),
		}
		if row != nil {
			if err := tx.Table("sch_employee_shift_rosters").Where("id = ?", row.ID).Updates(data).Error; err != nil {
				return err
			}
			continue
		}
		if patternType == nil || strings.TrimSpace(*patternType) == "" {
			continue
		}
		// Only create a cell for a date that belongs to a pay period where the
		// employee is a Karyawan Periode member. Existing cells above are still
		// updated so a cancelled/re-approved leave keeps its markers.
		p, inPeriod := periodForDateDB(tx, date)
		if !inPeriod {
			continue
		}
		var member int64
		tx.Table("employee_period_members").
			Where("employee_id = ? AND pay_period_id = ?", in.EmployeeID, p.ID).Count(&member)
		if member == 0 {
			continue
		}
		data["employee_id"] = in.EmployeeID
		data["date"] = date
		data["work_pattern_id"] = patternID
		data["work_pattern_type"] = *patternType
		data["shift_id"] = nil
		data["is_holiday"] = false
		data["is_half_day"] = false
		data["status"] = "scheduled"
		data["source"] = "leave"
		data["created_by"] = in.Actor
		if d, err := time.Parse("2006-01-02", date); err == nil {
			data["is_sat"] = d.Weekday() == time.Saturday
			data["is_sun"] = d.Weekday() == time.Sunday
		}
		if err := upsertRosterRow(tx, in.EmployeeID, date, data); err != nil {
			return err
		}
	}
	return nil
}

// ClearLeave clears the leave markers previously written for one request.
func (s *Service) ClearLeave(tx *gorm.DB, employeeID, leaveID int64, actor any) error {
	return tx.Table("sch_employee_shift_rosters").
		Where("employee_id = ? AND leave_id = ?", employeeID, leaveID).
		Updates(map[string]any{
			"external_code": nil,
			"is_leave":      false,
			"is_permit":     false,
			"leave_id":      nil,
			"updated_by":    actor,
			"updated_at":    gorm.Expr("NOW()"),
		}).Error
}

// UpdateRosterPattern applies the Settings "Cek Jadwal" work-pattern change.
func (s *Service) UpdateRosterPattern(tx *gorm.DB, rosterID, patternID int64, actor any) error {
	var first shiftLite
	err := tx.Table("sch_shifts").
		Select("id, code, name, external_code, is_dayoff, work_pattern_id").
		Where("work_pattern_id = ? AND is_active = 1 AND deleted_at IS NULL", patternID).
		Order("id").Take(&first).Error
	var shiftID any
	var shiftCode, extCode any
	if err == nil && first.ID != 0 {
		shiftID = first.ID
		shiftCode = first.Code
		if first.ExternalCode != nil && *first.ExternalCode != "" {
			extCode = *first.ExternalCode
		}
	}
	return tx.Table("sch_employee_shift_rosters").
		Where("id = ?", rosterID).
		Updates(map[string]any{
			"work_pattern_id": patternID,
			"shift_id":        shiftID,
			"shift_code":      shiftCode,
			"external_code":   extCode,
			"updated_by":      actor,
			"updated_at":      gorm.Expr("NOW()"),
		}).Error
}

// UpdateRosterExternalCode applies the Settings "Cek Jadwal" external-code
// change. A nil/empty code clears the external code.
func (s *Service) UpdateRosterExternalCode(tx *gorm.DB, rosterID int64, code *string, actor any) error {
	var roster struct {
		ShiftID       *int64  `gorm:"column:shift_id"`
		ShiftCode     *string `gorm:"column:shift_code"`
		WorkPatternID *int64  `gorm:"column:work_pattern_id"`
	}
	if err := tx.Table("sch_employee_shift_rosters").
		Select("shift_id, shift_code, work_pattern_id").
		Where("id = ?", rosterID).Take(&roster).Error; err != nil {
		return err
	}

	if code == nil || strings.TrimSpace(*code) == "" {
		return tx.Table("sch_employee_shift_rosters").Where("id = ?", rosterID).
			Updates(map[string]any{
				"external_code": nil,
				"updated_by":    actor,
				"updated_at":    gorm.Expr("NOW()"),
			}).Error
	}

	var shiftID any = roster.ShiftID
	var shiftCode any = roster.ShiftCode
	if roster.WorkPatternID != nil {
		var shift shiftLite
		err := tx.Table("sch_shifts").
			Select("id, code, name, external_code, is_dayoff, work_pattern_id").
			Where("work_pattern_id = ? AND external_code = ? AND is_active = 1 AND deleted_at IS NULL",
				*roster.WorkPatternID, *code).
			Take(&shift).Error
		if err == nil && shift.ID != 0 {
			shiftID = shift.ID
			shiftCode = shift.Code
		} else if roster.ShiftID != nil {
			// Match the legacy accessor: prefer the currently linked shift's code.
			var cur shiftLite
			tx.Table("sch_shifts").
				Select("id, code, name, external_code, is_dayoff, work_pattern_id").
				Where("id = ?", *roster.ShiftID).Take(&cur)
			if cur.ID != 0 {
				shiftCode = cur.Code
			}
		}
	}
	return tx.Table("sch_employee_shift_rosters").Where("id = ?", rosterID).
		Updates(map[string]any{
			"external_code": *code,
			"shift_code":    shiftCode,
			"shift_id":      shiftID,
			"updated_by":    actor,
			"updated_at":    gorm.Expr("NOW()"),
		}).Error
}

// UpdateWorkPatternType applies the Settings label/description edit while
// keeping the Schedule table ownership rule intact.
func (s *Service) UpdateWorkPatternType(tx *gorm.DB, id int64, label, description *string, actor any) error {
	return tx.Table("sch_work_pattern_types").Where("id = ?", id).
		Updates(map[string]any{
			"label":      label,
			"keterangan": description,
			"updated_by": actor,
			"updated_at": gorm.Expr("NOW()"),
		}).Error
}

// ---------- shared helpers ----------

func leaveFlags(category string) (bool, bool) {
	switch strings.TrimSpace(category) {
	case "leave":
		return true, false
	case "permit":
		return false, true
	// Legacy values remain readable for historical rows until migration.
	case "sick", "special":
		return true, false
	default:
		return false, false
	}
}

func dateRange(start, end string) []string {
	s, sok := parseDate(start)
	e, eok := parseDate(end)
	if !sok || !eok || e.Before(s) {
		return nil
	}
	return dateStrings(s, e)
}

// periodForDateDB mirrors handler.periodForDate for service callers.
func periodForDateDB(db *gorm.DB, date string) (*periodRow, bool) {
	var p periodRow
	err := db.Table("pay_periods").
		Select(`id, name, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, period_year, period_month, status`).
		Where("deleted_at IS NULL AND start_date <= ? AND end_date >= ?", date, date).
		Take(&p).Error
	if err != nil {
		return nil, false
	}
	return &p, true
}

// latestPattern returns the employee's most recent roster pattern and its
// employee type.
func latestPattern(db *gorm.DB, employeeID int64) (*int64, *string) {
	var row struct {
		WorkPatternID *int64  `gorm:"column:work_pattern_id"`
		EmployeeType  *string `gorm:"column:employee_type"`
	}
	db.Raw(`SELECT r.work_pattern_id, p.employee_type
		FROM sch_employee_shift_rosters r
		LEFT JOIN sch_work_patterns p ON p.id = r.work_pattern_id AND p.deleted_at IS NULL
		WHERE r.deleted_at IS NULL AND r.employee_id = ? AND r.work_pattern_id IS NOT NULL
		ORDER BY r.date DESC, r.id DESC LIMIT 1`, employeeID).Scan(&row)
	if row.WorkPatternID == nil {
		return nil, nil
	}
	return row.WorkPatternID, row.EmployeeType
}

// upsertRosterRow writes one employee/day cell atomically. ON DUPLICATE KEY
// UPDATE also restores a soft-deleted row, so the unique (employee_id, date)
// index is safe under concurrent generate/import/override.
func upsertRosterRow(db *gorm.DB, employeeID int64, date string, data map[string]any) error {
	data["employee_id"] = employeeID
	data["date"] = date
	if _, ok := data["uuid"]; !ok {
		data["uuid"] = uuidV4()
	}
	data["created_at"] = gorm.Expr("NOW()")
	data["updated_at"] = gorm.Expr("NOW()")
	data["deleted_at"] = nil

	cols := make([]string, 0, len(data))
	for key := range data {
		switch key {
		case "uuid", "employee_id", "date", "created_at", "created_by":
			continue
		default:
			cols = append(cols, key)
		}
	}
	return db.Table("sch_employee_shift_rosters").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "employee_id"}, {Name: "date"}},
		DoUpdates: clause.AssignmentColumns(cols),
	}).Create(data).Error
}
