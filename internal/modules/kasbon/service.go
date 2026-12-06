package kasbon

import "gorm.io/gorm"

// Service is the Kasbon module's read contract for other packages. Other
// modules may read employee_kasbon through this service, but writes stay in
// the Kasbon handler.
type Service struct {
	DB *gorm.DB
}

func NewService(db *gorm.DB) *Service { return &Service{DB: db} }

type kasbonAmount struct {
	EmployeeID int64   `gorm:"column:employee_id"`
	Amount     float64 `gorm:"column:amount"`
}

// AmountsForPeriod returns the active kasbon amount per employee for one pay
// period. A zero amount is included, matching the payroll calculation. A read
// error must reach the caller: treating a failed read as "no kasbon" would let
// payroll run without deductions.
func (s *Service) AmountsForPeriod(periodID int64) (map[int64]float64, error) {
	var rows []kasbonAmount
	if err := s.DB.Table("employee_kasbon").
		Select("employee_id, amount").
		Where("pay_period_id = ? AND deleted_at IS NULL", periodID).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	return amountMap(rows), nil
}

func amountMap(rows []kasbonAmount) map[int64]float64 {
	out := make(map[int64]float64, len(rows))
	for _, row := range rows {
		out[row.EmployeeID] = row.Amount
	}
	return out
}
