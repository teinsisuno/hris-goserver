package employees

import (
	"time"

	"gorm.io/gorm"
)

// Service is the Employee module's write contract for other packages. Other
// modules must call these helpers instead of writing employee tables directly.
type Service struct {
	DB *gorm.DB
}

func NewService(db *gorm.DB) *Service { return &Service{DB: db} }

// RecordMovement exposes the single work-history movement engine.
func (s *Service) RecordMovement(employeeID int64, data map[string]any, actor int64) (int64, error) {
	return RecordMovement(s.DB, employeeID, data, actor)
}

// UpdateBankCabang writes the bank branch field on employee_profiles. Payroll
// used to write this table directly from its bulk-update screen.
func (s *Service) UpdateBankCabang(employeeID int64, value string, actor *int64) error {
	var profileID int64
	if err := s.DB.Table("employee_profiles").Select("id").
		Where("employee_id = ? AND deleted_at IS NULL", employeeID).
		Limit(1).Scan(&profileID).Error; err != nil {
		return err
	}

	now := time.Now()
	if profileID == 0 {
		row := map[string]any{
			"uuid":        uuid4(),
			"employee_id": employeeID,
			"bank_cabang": value,
			"created_at":  now,
			"updated_at":  now,
		}
		if actor != nil {
			row["created_by"] = *actor
			row["updated_by"] = *actor
		}
		return s.DB.Table("employee_profiles").Create(row).Error
	}

	updates := map[string]any{"bank_cabang": value, "updated_at": now}
	if actor != nil {
		updates["updated_by"] = *actor
	}
	return s.DB.Table("employee_profiles").Where("id = ?", profileID).Updates(updates).Error
}
