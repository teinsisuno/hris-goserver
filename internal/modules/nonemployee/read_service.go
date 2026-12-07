package nonemployee

import "gorm.io/gorm"

// MasterRef is the read-only master shape exposed to other modules.
type MasterRef struct {
	ID         int64
	Code       string
	Name       string
	Category   string
	CalcMethod string
	WorkBaseID *int64
	IsActive   bool
}

// IncomeRef is the read-only income shape exposed to other modules.
type IncomeRef struct {
	ID            int64
	NonEmployeeID int64
	PayPeriodID   int64
	WorkBaseID    *int64
	PeriodYear    int
	PeriodMonth   int
	Gross         float64
	PPh           float64
	Deducted      float64
	IsDTP         bool
}

// ReadService is the contract PPh (M10) and other read-only consumers use.
// It never writes.
type ReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *ReadService { return &ReadService{db: db} }

func (s *ReadService) Master(id int64) (*MasterRef, error) {
	var row struct {
		ID         int64  `gorm:"column:id"`
		Code       string `gorm:"column:code"`
		Name       string `gorm:"column:name"`
		Category   string `gorm:"column:category"`
		CalcMethod string `gorm:"column:calc_method"`
		WorkBaseID *int64 `gorm:"column:work_base_id"`
		IsActive   int    `gorm:"column:is_active"`
	}
	err := s.db.Table("non_employees").
		Select("id, code, name, category, calc_method, work_base_id, is_active").
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil {
		return nil, err
	}
	return &MasterRef{
		ID: row.ID, Code: row.Code, Name: row.Name, Category: row.Category,
		CalcMethod: row.CalcMethod, WorkBaseID: row.WorkBaseID, IsActive: row.IsActive != 0,
	}, nil
}

func (s *ReadService) IncomesForPeriod(periodID, workBaseID int64) ([]IncomeRef, error) {
	rows := []IncomeRef{}
	err := s.db.Table("non_employee_incomes").
		Select(`id, non_employee_id, pay_period_id, work_base_id,
			period_year, period_month, gross_income, pph_amount, pph_deducted, is_dtp`).
		Where("pay_period_id = ? AND work_base_id = ? AND deleted_at IS NULL", periodID, workBaseID).
		Order("id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ReportRows returns the annual report rows for one work base and year.
func (s *ReadService) ReportRows(workBaseID int64, year int) ([]ReportRow, error) {
	out := []ReportRow{}
	if workBaseID <= 0 || year <= 0 {
		return out, nil
	}
	var rows []struct {
		NonEmployeeID int64   `gorm:"column:non_employee_id"`
		Code          string  `gorm:"column:code"`
		Name          string  `gorm:"column:name"`
		Nik           string  `gorm:"column:nik"`
		Npwp          string  `gorm:"column:npwp"`
		Ptkp          string  `gorm:"column:ptkp_status"`
		Category      string  `gorm:"column:category"`
		HasNpwp       int     `gorm:"column:has_npwp"`
		Month         int     `gorm:"column:period_month"`
		Gross         float64 `gorm:"column:gross_income"`
		PPh           float64 `gorm:"column:pph_amount"`
		Deducted      float64 `gorm:"column:pph_deducted"`
		IsDTP         int     `gorm:"column:is_dtp"`
	}
	err := s.db.Table("non_employee_incomes i").
		Select(`i.non_employee_id, ne.code, ne.name,
			COALESCE(ne.nik,'') AS nik, COALESCE(i.npwp,'') AS npwp,
			COALESCE(i.ptkp_status,'') AS ptkp_status, i.category, i.has_npwp,
			i.period_month, i.gross_income, i.pph_amount, i.pph_deducted, i.is_dtp`).
		Joins("JOIN non_employees ne ON ne.id = i.non_employee_id AND ne.deleted_at IS NULL").
		Where("i.deleted_at IS NULL AND i.work_base_id = ? AND i.period_year = ?", workBaseID, year).
		Order("ne.name, i.period_month").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, ReportRow{
			NonEmployeeID: r.NonEmployeeID,
			Code:          r.Code, Name: r.Name, Nik: r.Nik, Npwp: r.Npwp,
			Ptkp: r.Ptkp, Category: r.Category, HasNpwp: r.HasNpwp != 0,
			Month: r.Month, Gross: round2(r.Gross), PPh: round2(r.PPh),
			Deducted: round2(r.Deducted), IsDTP: r.IsDTP != 0,
		})
	}
	return out, nil
}

func (s *ReadService) ReportTotals(rows []ReportRow) (count int, gross, pph, deducted float64) {
	return ReportTotals(rows)
}
