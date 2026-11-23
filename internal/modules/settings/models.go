package settings

import "time"

// salaryComponent mirrors salary_components.
type salaryComponent struct {
	ID            int64      `gorm:"column:id"`
	UUID          string     `gorm:"column:uuid"`
	ScopeType     string     `gorm:"column:scope_type"`
	ScopeID       *int64     `gorm:"column:scope_id"`
	EffectiveDate *time.Time `gorm:"column:effective_date"`
	EndDate       *time.Time `gorm:"column:end_date"`
	Version       int64      `gorm:"column:version"`
	Code          string     `gorm:"column:code"`
	Name          string     `gorm:"column:name"`
	Type          string     `gorm:"column:type"`
	IsTaxable     bool       `gorm:"column:is_taxable"`
	IsActive      bool       `gorm:"column:is_active"`
	IsDefault     bool       `gorm:"column:is_default"`
	Template      string     `gorm:"column:template"`
	Konfigurasi   []byte     `gorm:"column:konfigurasi"`
	Urutan        int64      `gorm:"column:urutan"`
	Description   *string    `gorm:"column:description"`
	CreatedBy     *int64     `gorm:"column:created_by"`
	UpdatedBy     *int64     `gorm:"column:updated_by"`
	SyncedAt      *time.Time `gorm:"column:synced_at"`
	CreatedAt     *time.Time `gorm:"column:created_at"`
	UpdatedAt     *time.Time `gorm:"column:updated_at"`
	DeletedAt     *time.Time `gorm:"column:deleted_at"`
}

func (c *salaryComponent) toMap() map[string]any {
	return map[string]any{
		"id":             c.ID,
		"uuid":           c.UUID,
		"scope_type":     c.ScopeType,
		"scope_id":       nilInt(c.ScopeID),
		"effective_date": fmtDate(c.EffectiveDate),
		"end_date":       fmtDate(c.EndDate),
		"version":        c.Version,
		"code":           c.Code,
		"name":           c.Name,
		"type":           c.Type,
		"is_taxable":     c.IsTaxable,
		"is_active":      c.IsActive,
		"is_default":     c.IsDefault,
		"template":       c.Template,
		"konfigurasi":    rawJSON(c.Konfigurasi),
		"urutan":         c.Urutan,
		"description":    nilStr(c.Description),
		"created_by":     nilInt(c.CreatedBy),
		"updated_by":     nilInt(c.UpdatedBy),
		"synced_at":      fmtTime(c.SyncedAt),
		"created_at":     fmtTime(c.CreatedAt),
		"updated_at":     fmtTime(c.UpdatedAt),
		"deleted_at":     fmtTime(c.DeletedAt),
	}
}

// bpjsConfig mirrors bpjs_configs. Decimals are serialized as strings, the
// way Laravel's `decimal:2` cast does.
type bpjsConfig struct {
	ID                int64      `gorm:"column:id"`
	UUID              string     `gorm:"column:uuid"`
	ScopeType         string     `gorm:"column:scope_type"`
	ScopeID           *int64     `gorm:"column:scope_id"`
	EndDate           *time.Time `gorm:"column:end_date"`
	Version           int64      `gorm:"column:version"`
	EffectiveDate     *time.Time `gorm:"column:effective_date"`
	IsActive          bool       `gorm:"column:is_active"`
	JhtEmployer       string     `gorm:"column:jht_employer"`
	JhtEmployee       string     `gorm:"column:jht_employee"`
	Jkk               string     `gorm:"column:jkk"`
	Jkm               string     `gorm:"column:jkm"`
	JpEmployer        string     `gorm:"column:jp_employer"`
	JpEmployee        string     `gorm:"column:jp_employee"`
	KesehatanEmployer string     `gorm:"column:kesehatan_employer"`
	KesehatanEmployee string     `gorm:"column:kesehatan_employee"`
	MaxWageCap        *string    `gorm:"column:max_wage_cap"`
	Description       *string    `gorm:"column:description"`
	CreatedBy         *int64     `gorm:"column:created_by"`
	UpdatedBy         *int64     `gorm:"column:updated_by"`
	CreatedAt         *time.Time `gorm:"column:created_at"`
	UpdatedAt         *time.Time `gorm:"column:updated_at"`
	DeletedAt         *time.Time `gorm:"column:deleted_at"`
}

func (b *bpjsConfig) toMap() map[string]any {
	return map[string]any{
		"id":                 b.ID,
		"uuid":               b.UUID,
		"scope_type":         b.ScopeType,
		"scope_id":           nilInt(b.ScopeID),
		"end_date":           fmtDate(b.EndDate),
		"version":            b.Version,
		"effective_date":     fmtDate(b.EffectiveDate),
		"is_active":          b.IsActive,
		"jht_employer":       b.JhtEmployer,
		"jht_employee":       b.JhtEmployee,
		"jkk":                b.Jkk,
		"jkm":                b.Jkm,
		"jp_employer":        b.JpEmployer,
		"jp_employee":        b.JpEmployee,
		"kesehatan_employer": b.KesehatanEmployer,
		"kesehatan_employee": b.KesehatanEmployee,
		"max_wage_cap":       nilStr(b.MaxWageCap),
		"description":        nilStr(b.Description),
		"created_by":         nilInt(b.CreatedBy),
		"updated_by":         nilInt(b.UpdatedBy),
		"created_at":         fmtTime(b.CreatedAt),
		"updated_at":         fmtTime(b.UpdatedAt),
		"deleted_at":         fmtTime(b.DeletedAt),
	}
}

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

// thrConfig mirrors thr_configs; percentage is a decimal:2 cast → string.
type thrConfig struct {
	ID            int64      `gorm:"column:id"`
	UUID          string     `gorm:"column:uuid"`
	ScopeType     string     `gorm:"column:scope_type"`
	ScopeID       *int64     `gorm:"column:scope_id"`
	EffectiveDate *time.Time `gorm:"column:effective_date"`
	EndDate       *time.Time `gorm:"column:end_date"`
	Version       int64      `gorm:"column:version"`
	MinMonths     int64      `gorm:"column:min_months"`
	MaxMonths     *int64     `gorm:"column:max_months"`
	IsProrated    bool       `gorm:"column:is_prorated"`
	Percentage    string     `gorm:"column:percentage"`
	IsActive      bool       `gorm:"column:is_active"`
	CreatedBy     *int64     `gorm:"column:created_by"`
	UpdatedBy     *int64     `gorm:"column:updated_by"`
	SyncedAt      *time.Time `gorm:"column:synced_at"`
	CreatedAt     *time.Time `gorm:"column:created_at"`
	UpdatedAt     *time.Time `gorm:"column:updated_at"`
	DeletedAt     *time.Time `gorm:"column:deleted_at"`
}

func (t *thrConfig) toMap() map[string]any {
	return map[string]any{
		"id":             t.ID,
		"uuid":           t.UUID,
		"scope_type":     t.ScopeType,
		"scope_id":       nilInt(t.ScopeID),
		"effective_date": fmtDate(t.EffectiveDate),
		"end_date":       fmtDate(t.EndDate),
		"version":        t.Version,
		"min_months":     t.MinMonths,
		"max_months":     nilInt(t.MaxMonths),
		"is_prorated":    t.IsProrated,
		"percentage":     t.Percentage,
		"is_active":      t.IsActive,
		"created_by":     nilInt(t.CreatedBy),
		"updated_by":     nilInt(t.UpdatedBy),
		"synced_at":      fmtTime(t.SyncedAt),
		"created_at":     fmtTime(t.CreatedAt),
		"updated_at":     fmtTime(t.UpdatedAt),
		"deleted_at":     fmtTime(t.DeletedAt),
	}
}

// workPatternType mirrors sch_work_pattern_types.
type workPatternType struct {
	ID         int64      `gorm:"column:id"`
	UUID       string     `gorm:"column:uuid"`
	Code       string     `gorm:"column:code"`
	Name       string     `gorm:"column:name"`
	Label      *string    `gorm:"column:label"`
	Keterangan *string    `gorm:"column:keterangan"`
	CreatedBy  *int64     `gorm:"column:created_by"`
	UpdatedBy  *int64     `gorm:"column:updated_by"`
	SyncedAt   *time.Time `gorm:"column:synced_at"`
	CreatedAt  *time.Time `gorm:"column:created_at"`
	UpdatedAt  *time.Time `gorm:"column:updated_at"`
	DeletedAt  *time.Time `gorm:"column:deleted_at"`
}

func (t *workPatternType) toMap() map[string]any {
	return map[string]any{
		"id":         t.ID,
		"uuid":       t.UUID,
		"code":       t.Code,
		"name":       t.Name,
		"label":      nilStr(t.Label),
		"keterangan": nilStr(t.Keterangan),
		"created_by": nilInt(t.CreatedBy),
		"updated_by": nilInt(t.UpdatedBy),
		"synced_at":  fmtTime(t.SyncedAt),
		"created_at": fmtTime(t.CreatedAt),
		"updated_at": fmtTime(t.UpdatedAt),
		"deleted_at": fmtTime(t.DeletedAt),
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

// shift mirrors sch_shifts.
type shift struct {
	ID            int64   `gorm:"column:id"`
	WorkPatternID *int64  `gorm:"column:work_pattern_id"`
	Code          string  `gorm:"column:code"`
	Name          string  `gorm:"column:name"`
	ExternalCode  *string `gorm:"column:external_code"`
	WorkHourStart *string `gorm:"column:work_hour_start"`
	WorkHourEnd   *string `gorm:"column:work_hour_end"`
	CheckInStart  *string `gorm:"column:check_in_start"`
	CheckInEnd    *string `gorm:"column:check_in_end"`
	IsActive      bool    `gorm:"column:is_active"`
}

// payPeriod mirrors pay_periods.
type payPeriod struct {
	ID                int64      `gorm:"column:id"`
	UUID              string     `gorm:"column:uuid"`
	Name              string     `gorm:"column:name"`
	PeriodYear        int64      `gorm:"column:period_year"`
	PeriodMonth       int64      `gorm:"column:period_month"`
	Status            string     `gorm:"column:status"`
	StartDate         *time.Time `gorm:"column:start_date"`
	EndDate           *time.Time `gorm:"column:end_date"`
	TanggalPenggajian *time.Time `gorm:"column:tanggal_penggajian"`
	IsSplit           bool       `gorm:"column:is_split"`
	SystemSettingID   *int64     `gorm:"column:system_setting_id"`
	CreatedBy         *int64     `gorm:"column:created_by"`
	UpdatedBy         *int64     `gorm:"column:updated_by"`
	CreatedAt         *time.Time `gorm:"column:created_at"`
	UpdatedAt         *time.Time `gorm:"column:updated_at"`
	DeletedAt         *time.Time `gorm:"column:deleted_at"`
}

func (p *payPeriod) toMap() map[string]any {
	return map[string]any{
		"id":                 p.ID,
		"uuid":               p.UUID,
		"name":               p.Name,
		"period_year":        p.PeriodYear,
		"period_month":       p.PeriodMonth,
		"status":             p.Status,
		"start_date":         fmtDate(p.StartDate),
		"end_date":           fmtDate(p.EndDate),
		"tanggal_penggajian": fmtDate(p.TanggalPenggajian),
		"is_split":           p.IsSplit,
		"system_setting_id":  nilInt(p.SystemSettingID),
		"created_by":         nilInt(p.CreatedBy),
		"updated_by":         nilInt(p.UpdatedBy),
		"created_at":         fmtTime(p.CreatedAt),
		"updated_at":         fmtTime(p.UpdatedAt),
		"deleted_at":         fmtTime(p.DeletedAt),
	}
}
