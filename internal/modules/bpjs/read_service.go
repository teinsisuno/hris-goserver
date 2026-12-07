package bpjs

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Contribution is the read model used by Payroll, PPh and Reports.
type Contribution struct {
	ID                int64      `gorm:"column:id"`
	EmployeeID        int64      `gorm:"column:employee_id"`
	Found             bool       `gorm:"-"`
	BaseSalary        float64    `gorm:"column:bpjs_base_salary"`
	TJMasaKerja       float64    `gorm:"column:tj_masa_kerja"`
	Tunjangan         float64    `gorm:"column:tunjangan"`
	EmployerJHT       float64    `gorm:"column:employer_jht"`
	EmployerJKK       float64    `gorm:"column:employer_jkk"`
	EmployerJKM       float64    `gorm:"column:employer_jkm"`
	EmployerKesehatan float64    `gorm:"column:employer_kesehatan"`
	EmployerJP        float64    `gorm:"column:employer_jp"`
	EmployeeJHT       float64    `gorm:"column:employee_jht"`
	EmployeeKesehatan float64    `gorm:"column:employee_kesehatan"`
	EmployeeJP        float64    `gorm:"column:employee_jp"`
	LastGeneratedAt   *time.Time `gorm:"column:last_generated_at"`
}

// Membership is the membership read model.
type Membership struct {
	EmployeeID      int64      `gorm:"column:employee_id"`
	Found           bool       `gorm:"-"`
	HasTK           bool       `gorm:"column:has_bpjs_tk"`
	HasKS           bool       `gorm:"column:has_bpjs_ks"`
	HasPen          bool       `gorm:"column:has_bpjs_pen"`
	Dependents      int        `gorm:"column:kesehatan_dependents"`
	LastGeneratedAt *time.Time `gorm:"column:last_generated_at"`
}

// Config is the effective BPJS configuration.
type Config struct {
	ID                int64   `gorm:"column:id"`
	EffectiveDate     string  `gorm:"column:effective_date"`
	JHTEmployer       float64 `gorm:"column:jht_employer"`
	JHTEmployee       float64 `gorm:"column:jht_employee"`
	JKK               float64 `gorm:"column:jkk"`
	JKM               float64 `gorm:"column:jkm"`
	JPEmployer        float64 `gorm:"column:jp_employer"`
	JPEmployee        float64 `gorm:"column:jp_employee"`
	KesehatanEmployer float64 `gorm:"column:kesehatan_employer"`
	KesehatanEmployee float64 `gorm:"column:kesehatan_employee"`
	MaxWageCap        float64 `gorm:"column:max_wage_cap"`
	Description       string  `gorm:"column:description"`
}

func (c *Config) Rates() Rates {
	return Rates{
		JHTEmployer:       c.JHTEmployer,
		JHTEmployee:       c.JHTEmployee,
		JKK:               c.JKK,
		JKM:               c.JKM,
		JPEmployer:        c.JPEmployer,
		JPEmployee:        c.JPEmployee,
		KesehatanEmployer: c.KesehatanEmployer,
		KesehatanEmployee: c.KesehatanEmployee,
		MaxWageCap:        c.MaxWageCap,
	}
}

// ReadService is the only contract other modules use to read BPJS data.
type ReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *ReadService { return &ReadService{db: db} }

const contributionColumns = `id, employee_id, bpjs_base_salary, tj_masa_kerja, tunjangan,
	employer_jht, employer_jkk, employer_jkm, employer_kesehatan, employer_jp,
	employee_jht, employee_kesehatan, employee_jp, last_generated_at`

func scanContributions(rows []Contribution) map[int64]Contribution {
	out := make(map[int64]Contribution, len(rows))
	for _, row := range rows {
		row.Found = true
		out[row.EmployeeID] = row
	}
	return out
}

// ForPeriod returns the contribution rows of exactly one pay period.
func (s *ReadService) ForPeriod(periodID int64, employeeIDs []int64) (map[int64]Contribution, error) {
	out := map[int64]Contribution{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []Contribution
	err := s.db.Table("employee_bpjs").
		Select(contributionColumns).
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", periodID, employeeIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return scanContributions(rows), nil
}

// ForPeriodWithFallback reproduces the legacy PPh lookup: prefer the requested
// period, then fall back to the employee's latest recorded row.
func (s *ReadService) ForPeriodWithFallback(periodID int64, employeeIDs []int64) (map[int64]Contribution, error) {
	out, err := s.ForPeriod(periodID, employeeIDs)
	if err != nil {
		return nil, err
	}
	missing := make([]int64, 0, len(employeeIDs))
	for _, id := range employeeIDs {
		if _, ok := out[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	var rows []Contribution
	err = s.db.Table("employee_bpjs").
		Select(contributionColumns).
		Where("deleted_at IS NULL AND employee_id IN ?", missing).
		Order("employee_id, pay_period_id DESC, id DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if _, ok := out[row.EmployeeID]; ok {
			continue
		}
		row.Found = true
		out[row.EmployeeID] = row
	}
	return out, nil
}

// MembershipForPeriod returns membership flags for one pay period.
func (s *ReadService) MembershipForPeriod(periodID int64, employeeIDs []int64) (map[int64]Membership, error) {
	out := map[int64]Membership{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []Membership
	err := s.db.Table("employee_bpjs").
		Select(`employee_id, has_bpjs_tk, has_bpjs_ks, has_bpjs_pen,
			kesehatan_dependents, last_generated_at`).
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", periodID, employeeIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		row.Found = true
		out[row.EmployeeID] = row
	}
	return out, nil
}

// ConfigForDate returns the latest enabled configuration effective on or
// before the given date (normally the pay period end date).
func (s *ReadService) ConfigForDate(date string) (*Config, error) {
	if date == "" {
		return nil, nil
	}
	var row Config
	err := s.db.Table("bpjs_configs").
		Select(`id, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			jht_employer, jht_employee, jkk, jkm, jp_employer, jp_employee,
			kesehatan_employer, kesehatan_employee, max_wage_cap,
			COALESCE(description,'') AS description`).
		Where("is_active = 1 AND deleted_at IS NULL AND DATE(effective_date) <= ?", date).
		Order("effective_date DESC, id DESC").Limit(1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}
