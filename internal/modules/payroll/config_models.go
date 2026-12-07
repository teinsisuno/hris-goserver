package payroll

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

// workPattern mirrors sch_work_patterns for the component-slot picker.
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
