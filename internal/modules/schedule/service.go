package schedule

import (
	"encoding/json"
	"strings"

	"gorm.io/gorm"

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
	case "leave", "sick", "special":
		return true, false
	case "permit":
		return false, true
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

// insertRosterRow inserts a new roster row with the standard audit columns.
func insertRosterRow(db *gorm.DB, data map[string]any) error {
	data["uuid"] = uuidV4()
	data["created_at"] = gorm.Expr("NOW()")
	data["updated_at"] = gorm.Expr("NOW()")
	return db.Table("sch_employee_shift_rosters").Create(data).Error
}

// upsertRosterRow updates the chosen row for employee/date, restoring it if it
// was soft-deleted, or inserts a new row. It relies on the unique
// (employee_id, date) index added by the M4 migration.
func upsertRosterRow(db *gorm.DB, employeeID int64, date string, data map[string]any) error {
	var existing struct {
		ID        int64   `gorm:"column:id"`
		DeletedAt *string `gorm:"column:deleted_at"`
	}
	db.Raw(`SELECT id, deleted_at FROM sch_employee_shift_rosters
		WHERE employee_id = ? AND date = ?
		ORDER BY (shift_id IS NOT NULL) DESC, id ASC LIMIT 1`, employeeID, date).Scan(&existing)
	if existing.ID != 0 {
		delete(data, "created_by")
		data["deleted_at"] = nil
		data["updated_at"] = gorm.Expr("NOW()")
		return db.Table("sch_employee_shift_rosters").Where("id = ?", existing.ID).Updates(data).Error
	}
	data["employee_id"] = employeeID
	data["date"] = date
	return insertRosterRow(db, data)
}
