package attendance

import "time"

// overtimeRule mirrors overtime_rules. The Laravel model does not use
// SoftDeletes, so deleted rows are still returned and delete is a hard delete.
type overtimeRule struct {
	ID            int64      `gorm:"column:id"`
	UUID          string     `gorm:"column:uuid"`
	Code          string     `gorm:"column:code"`
	Name          string     `gorm:"column:name"`
	IsActive      bool       `gorm:"column:is_active"`
	IsHoliday     bool       `gorm:"column:is_holiday"`
	IsSaturday    bool       `gorm:"column:is_saturday"`
	WorkPatternID *int64     `gorm:"column:work_pattern_id"`
	Description   *string    `gorm:"column:description"`
	CreatedBy     *int64     `gorm:"column:created_by"`
	UpdatedBy     *int64     `gorm:"column:updated_by"`
	SyncedAt      *time.Time `gorm:"column:synced_at"`
	CreatedAt     *time.Time `gorm:"column:created_at"`
	UpdatedAt     *time.Time `gorm:"column:updated_at"`
	DeletedAt     *time.Time `gorm:"column:deleted_at"`
}

func (o *overtimeRule) toMap() map[string]any {
	return map[string]any{
		"id":              o.ID,
		"uuid":            o.UUID,
		"code":            o.Code,
		"name":            o.Name,
		"is_active":       o.IsActive,
		"is_holiday":      o.IsHoliday,
		"is_saturday":     o.IsSaturday,
		"work_pattern_id": nilInt(o.WorkPatternID),
		"description":     nilStr(o.Description),
		"created_by":      nilInt(o.CreatedBy),
		"updated_by":      nilInt(o.UpdatedBy),
		"synced_at":       fmtTime(o.SyncedAt),
		"created_at":      fmtTime(o.CreatedAt),
		"updated_at":      fmtTime(o.UpdatedAt),
		"deleted_at":      fmtTime(o.DeletedAt),
	}
}

type overtimeDetail struct {
	ID             int64      `gorm:"column:id"`
	UUID           string     `gorm:"column:uuid"`
	OvertimeRuleID int64      `gorm:"column:overtime_rule_id"`
	Hour           int64      `gorm:"column:hour"`
	Multiplier     string     `gorm:"column:multiplier"`
	CreatedBy      *int64     `gorm:"column:created_by"`
	UpdatedBy      *int64     `gorm:"column:updated_by"`
	SyncedAt       *time.Time `gorm:"column:synced_at"`
	CreatedAt      *time.Time `gorm:"column:created_at"`
	UpdatedAt      *time.Time `gorm:"column:updated_at"`
}

func (d *overtimeDetail) toMap() map[string]any {
	return map[string]any{
		"id":               d.ID,
		"uuid":             d.UUID,
		"overtime_rule_id": d.OvertimeRuleID,
		"hour":             d.Hour,
		"multiplier":       d.Multiplier,
		"created_by":       nilInt(d.CreatedBy),
		"updated_by":       nilInt(d.UpdatedBy),
		"synced_at":        fmtTime(d.SyncedAt),
		"created_at":       fmtTime(d.CreatedAt),
		"updated_at":       fmtTime(d.UpdatedAt),
	}
}

// overtimeCalculator mirrors attendance_calculator_configs.
type overtimeCalculator struct {
	ID                  int64      `gorm:"column:id"`
	UUID                string     `gorm:"column:uuid"`
	ScopeType           string     `gorm:"column:scope_type"`
	ScopeID             *int64     `gorm:"column:scope_id"`
	EffectiveDate       *time.Time `gorm:"column:effective_date"`
	EndDate             *time.Time `gorm:"column:end_date"`
	Version             int64      `gorm:"column:version"`
	Name                string     `gorm:"column:name"`
	WorkPatternID       *int64     `gorm:"column:work_pattern_id"`
	NormalWorkMinutes   int64      `gorm:"column:normal_work_minutes"`
	SaturdayWorkMinutes int64      `gorm:"column:saturday_work_minutes"`
	HolidayMaxMinutes   int64      `gorm:"column:holiday_max_minutes"`
	ShiftSaturdayFlat   int64      `gorm:"column:shift_saturday_flat"`
	LateDeductsOvertime bool       `gorm:"column:late_deducts_overtime"`
	LateTolerance       int64      `gorm:"column:late_tolerance"`
	LmRestDeduction     int64      `gorm:"column:lm_rest_deduction"`
	RoundingInterval    int64      `gorm:"column:rounding_interval"`
	RoundingThreshold   int64      `gorm:"column:rounding_threshold"`
	HourlyDivisor       int64      `gorm:"column:hourly_divisor"`
	IsActive            bool       `gorm:"column:is_active"`
	Description         *string    `gorm:"column:description"`
	CreatedBy           *int64     `gorm:"column:created_by"`
	UpdatedBy           *int64     `gorm:"column:updated_by"`
	CreatedAt           *time.Time `gorm:"column:created_at"`
	UpdatedAt           *time.Time `gorm:"column:updated_at"`
}

func (c *overtimeCalculator) toMap() map[string]any {
	return map[string]any{
		"id":                    c.ID,
		"uuid":                  c.UUID,
		"scope_type":            c.ScopeType,
		"scope_id":              nilInt(c.ScopeID),
		"effective_date":        fmtDate(c.EffectiveDate),
		"end_date":              fmtDate(c.EndDate),
		"version":               c.Version,
		"name":                  c.Name,
		"work_pattern_id":       nilInt(c.WorkPatternID),
		"normal_work_minutes":   c.NormalWorkMinutes,
		"saturday_work_minutes": c.SaturdayWorkMinutes,
		"holiday_max_minutes":   c.HolidayMaxMinutes,
		"shift_saturday_flat":   c.ShiftSaturdayFlat,
		"late_deducts_overtime": c.LateDeductsOvertime,
		"late_tolerance":        c.LateTolerance,
		"lm_rest_deduction":     c.LmRestDeduction,
		"rounding_interval":     c.RoundingInterval,
		"rounding_threshold":    c.RoundingThreshold,
		"hourly_divisor":        c.HourlyDivisor,
		"is_active":             c.IsActive,
		"description":           nilStr(c.Description),
		"created_by":            nilInt(c.CreatedBy),
		"updated_by":            nilInt(c.UpdatedBy),
		"created_at":            fmtTime(c.CreatedAt),
		"updated_at":            fmtTime(c.UpdatedAt),
	}
}

// workPattern mirrors sch_work_patterns (used by payroll-configs/work-patterns
// and nested in overtime/calculator responses).
type workPattern struct {
	ID           int64      `gorm:"column:id"`
	UUID         string     `gorm:"column:uuid"`
	Code         string     `gorm:"column:code"`
	Name         string     `gorm:"column:name"`
	Description  *string    `gorm:"column:description"`
	EmployeeType *string    `gorm:"column:employee_type"`
	CutOffDate   *int64     `gorm:"column:cut_off_date"`
	SunOvertime  *bool      `gorm:"column:sun_overtime"`
	WorkDay      *int64     `gorm:"column:work_day"`
	SatType      *string    `gorm:"column:sat_type"`
	IsHalfDayAll *bool      `gorm:"column:is_half_day_all"`
	WorkDayHours *int64     `gorm:"column:work_day_hours"`
	HalfDayHours *int64     `gorm:"column:half_day_hours"`
	WdRestHours  *int64     `gorm:"column:wd_rest_hours"`
	HdRestHours  *int64     `gorm:"column:hd_rest_hours"`
	IsActive     bool       `gorm:"column:is_active"`
	CreatedBy    *int64     `gorm:"column:created_by"`
	UpdatedBy    *int64     `gorm:"column:updated_by"`
	SyncedAt     *time.Time `gorm:"column:synced_at"`
	CreatedAt    *time.Time `gorm:"column:created_at"`
	UpdatedAt    *time.Time `gorm:"column:updated_at"`
	DeletedAt    *time.Time `gorm:"column:deleted_at"`
}

func (w *workPattern) toMap() map[string]any {
	return map[string]any{
		"id":              w.ID,
		"uuid":            w.UUID,
		"code":            w.Code,
		"name":            w.Name,
		"description":     nilStr(w.Description),
		"employee_type":   nilStr(w.EmployeeType),
		"cut_off_date":    nilInt(w.CutOffDate),
		"sun_overtime":    nilBool(w.SunOvertime),
		"work_day":        nilInt(w.WorkDay),
		"sat_type":        nilStr(w.SatType),
		"is_half_day_all": nilBool(w.IsHalfDayAll),
		"work_day_hours":  nilInt(w.WorkDayHours),
		"half_day_hours":  nilInt(w.HalfDayHours),
		"wd_rest_hours":   nilInt(w.WdRestHours),
		"hd_rest_hours":   nilInt(w.HdRestHours),
		"is_active":       w.IsActive,
		"created_by":      nilInt(w.CreatedBy),
		"updated_by":      nilInt(w.UpdatedBy),
		"synced_at":       fmtTime(w.SyncedAt),
		"created_at":      fmtTime(w.CreatedAt),
		"updated_at":      fmtTime(w.UpdatedAt),
		"deleted_at":      fmtTime(w.DeletedAt),
	}
}

func nilBool(b *bool) any {
	if b == nil {
		return nil
	}
	return *b
}
