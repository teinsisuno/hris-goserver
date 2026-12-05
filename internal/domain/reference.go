package domain

import (
	"strings"

	"gorm.io/gorm"
)

// EmployeeRef is the minimal identity returned by EmployeeByReference.
type EmployeeRef struct {
	ID           int64  `gorm:"column:id"`
	NIP          string `gorm:"column:nip"`
	EmployeeCode string `gorm:"column:employee_code"`
	Name         string `gorm:"column:name"`
}

// EmployeeByReference resolves an external employee reference: NIP first, then
// employee_code when NIP is empty or does not match. This is the single rule
// used by contract/salary imports and other single-value lookups.
func EmployeeByReference(db *gorm.DB, value string) (*EmployeeRef, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	var row EmployeeRef
	if err := db.Table("employees").
		Select("id, COALESCE(nip,'') AS nip, employee_code, name").
		Where("nip = ? AND deleted_at IS NULL", value).
		Limit(1).Scan(&row).Error; err != nil {
		return nil, err
	}
	if row.ID != 0 {
		return &row, nil
	}
	if err := db.Table("employees").
		Select("id, COALESCE(nip,'') AS nip, employee_code, name").
		Where("employee_code = ? AND deleted_at IS NULL", value).
		Limit(1).Scan(&row).Error; err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, nil
	}
	return &row, nil
}
