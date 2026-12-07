// Package readservice is the cross-module read contract for PPh 21.
//
// It must stay free of imports from business modules (payroll, bpjs,
// nonemployee, pph) so Payroll, Reports, and Non-Employee can consume it
// without import cycles.
package readservice

import (
	"database/sql"
	"errors"
	"strings"

	"gorm.io/gorm"
)

// Config is one PPh configuration row. Versions are rows, not a separate table.
type Config struct {
	ID                int64   `gorm:"column:id"`
	Version           int     `gorm:"column:version"`
	EffectiveDate     string  `gorm:"column:effective_date"`
	EndDate           string  `gorm:"column:end_date"`
	IsActive          bool    `gorm:"column:is_active"`
	CalculationMethod string  `gorm:"column:calculation_method"`
	PPhMethod         string  `gorm:"column:pph_method"`
	NonNpwpPenalty    bool    `gorm:"column:non_npwp_penalty"`
	NonNpwpMultiplier float64 `gorm:"column:non_npwp_multiplier"`
	NikAsNpwp         bool    `gorm:"column:nik_as_npwp"`
	IsDTP             bool    `gorm:"column:is_dtp"`
	Description       string  `gorm:"column:description"`
}

type PtkpRate struct {
	StatusCode string  `gorm:"column:status_code"`
	StatusName string  `gorm:"column:status_name"`
	Value      float64 `gorm:"column:value"`
	SortOrder  int     `gorm:"column:sort_order"`
	IsActive   bool    `gorm:"column:is_active"`
}

type TerRate struct {
	Category  string          `gorm:"column:category"`
	MinIncome float64         `gorm:"column:min_income"`
	MaxIncome sql.NullFloat64 `gorm:"column:max_income"`
	Rate      float64         `gorm:"column:rate"`
	SortOrder int             `gorm:"column:sort_order"`
}

type ProgressiveRate struct {
	MinIncome float64         `gorm:"column:min_income"`
	MaxIncome sql.NullFloat64 `gorm:"column:max_income"`
	Rate      float64         `gorm:"column:rate"`
	SortOrder int             `gorm:"column:sort_order"`
}

// EmployeePPh is one stored PPh result row.
type EmployeePPh struct {
	ID             int64         `gorm:"column:id"`
	EmployeeID     int64         `gorm:"column:employee_id"`
	PayPeriodID    int64         `gorm:"column:pay_period_id"`
	WorkBaseID     sql.NullInt64 `gorm:"column:work_base_id"`
	PPhConfigID    sql.NullInt64 `gorm:"column:pph_config_id"`
	PeriodYear     int           `gorm:"column:period_year"`
	PeriodMonth    int           `gorm:"column:period_month"`
	GrossIncome    float64       `gorm:"column:gross_income"`
	NettoIncome    float64       `gorm:"column:netto_income"`
	PKP            float64       `gorm:"column:pkp"`
	PPhAmount      float64       `gorm:"column:pph_amount"`
	PPhDeducted    float64       `gorm:"column:pph_deducted"`
	PPhRate        float64       `gorm:"column:pph_rate"`
	IsDTP          bool          `gorm:"column:is_dtp"`
	IsDecemberCalc bool          `gorm:"column:is_december_calc"`
	PtkpStatus     string        `gorm:"column:ptkp_status"`
	HasNPWP        bool          `gorm:"column:has_npwp"`
}

type ReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *ReadService { return &ReadService{db: db} }

const configColumns = `id, version,
	COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
	COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date,
	is_active, calculation_method, pph_method, non_npwp_penalty, non_npwp_multiplier,
	nik_as_npwp, is_dtp, COALESCE(description,'') AS description`

func (s *ReadService) scanConfig(query *gorm.DB) (*Config, error) {
	var row Config
	err := query.Select(configColumns).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ActiveConfig returns the latest published configuration (is_active = 1).
func (s *ReadService) ActiveConfig() (*Config, error) {
	return s.scanConfig(s.db.Table("pph_configs").
		Where("is_active = 1 AND deleted_at IS NULL").
		Order("effective_date DESC, version DESC, id DESC").Limit(1))
}

// ConfigByID returns one configuration regardless of active state.
func (s *ReadService) ConfigByID(id int64) (*Config, error) {
	return s.scanConfig(s.db.Table("pph_configs").
		Where("id = ? AND deleted_at IS NULL", id).Limit(1))
}

// ConfigForDate returns the configuration effective on date (YYYY-MM-DD).
// It deliberately does not filter is_active: publishing a new version
// deactivates the old row, but historical periods must still read it.
func (s *ReadService) ConfigForDate(date string) (*Config, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		return nil, nil
	}
	return s.scanConfig(s.db.Table("pph_configs").
		Where("deleted_at IS NULL AND effective_date <= ? AND (end_date IS NULL OR end_date >= ?)", date, date).
		Order("effective_date DESC, version DESC, id DESC").Limit(1))
}

func (s *ReadService) PtkpRates(configID int64) ([]PtkpRate, error) {
	rows := []PtkpRate{}
	err := s.db.Table("ptkp_rates").
		Select("status_code, status_name, value, sort_order, is_active").
		Where("pph_config_id = ?", configID).Order("sort_order").Scan(&rows).Error
	return rows, err
}

func (s *ReadService) TerRates(configID int64, category string) ([]TerRate, error) {
	rows := []TerRate{}
	q := s.db.Table("ter_rates").
		Select("category, min_income, max_income, rate, sort_order").
		Where("pph_config_id = ?", configID)
	if category != "" {
		q = q.Where("category = ?", category)
	}
	err := q.Order("category, sort_order").Scan(&rows).Error
	return rows, err
}

func (s *ReadService) ProgressiveRates(configID int64) ([]ProgressiveRate, error) {
	rows := []ProgressiveRate{}
	err := s.db.Table("progressive_rates").
		Select("min_income, max_income, rate, sort_order").
		Where("pph_config_id = ?", configID).Order("sort_order").Scan(&rows).Error
	return rows, err
}

const employeePPhColumns = `ep.id, ep.employee_id, ep.pay_period_id, ep.work_base_id,
	ep.pph_config_id, p.period_year, p.period_month,
	ep.gross_income, ep.netto_income, ep.pkp, ep.pph_amount, ep.pph_deducted,
	ep.pph_rate, ep.is_dtp, ep.is_december_calc,
	COALESCE(ep.ptkp_status,'') AS ptkp_status, ep.has_npwp`

// ForPeriod returns stored PPh rows for one period and work base.
func (s *ReadService) ForPeriod(periodID, workBaseID int64, employeeIDs []int64) (map[int64]EmployeePPh, error) {
	out := map[int64]EmployeePPh{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []EmployeePPh
	err := s.db.Table("employee_pph ep").
		Select(employeePPhColumns).
		Joins("JOIN pay_periods p ON p.id = ep.pay_period_id AND p.deleted_at IS NULL").
		Where("ep.pay_period_id = ? AND ep.work_base_id = ? AND ep.employee_id IN ?",
			periodID, workBaseID, employeeIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		out[rows[i].EmployeeID] = rows[i]
	}
	return out, nil
}

// ForYear returns stored PPh rows for one work base and calendar year.
func (s *ReadService) ForYear(workBaseID int64, year int) ([]EmployeePPh, error) {
	var rows []EmployeePPh
	err := s.db.Table("employee_pph ep").
		Select(employeePPhColumns).
		Joins("JOIN pay_periods p ON p.id = ep.pay_period_id AND p.deleted_at IS NULL").
		Where("ep.work_base_id = ? AND p.period_year = ?", workBaseID, year).
		Order("ep.employee_id, p.period_month").Scan(&rows).Error
	return rows, err
}
