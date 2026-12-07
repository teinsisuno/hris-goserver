package settings

import "time"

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
