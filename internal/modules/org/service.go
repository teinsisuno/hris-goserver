package org

import (
	"database/sql"
	"time"

	"gorm.io/gorm"
)

// Service is the Org module's write contract for other modules. Other packages
// must call these helpers instead of writing departments/positions directly.
type Service struct {
	DB *gorm.DB
}

func NewService(db *gorm.DB) *Service { return &Service{DB: db} }

func (s *Service) RenameDepartment(id int64, name string) error {
	return s.DB.Table("departments").Where("id = ?", id).
		Updates(map[string]any{"name": name, "updated_at": time.Now()}).Error
}

func (s *Service) RenamePosition(id int64, name string) error {
	return s.DB.Table("positions").Where("id = ?", id).
		Updates(map[string]any{"name": name, "updated_at": time.Now()}).Error
}

// CreateDepartment inserts a department and recomputes its path/level from the
// parent. It returns the new ID.
func (s *Service) CreateDepartment(uuid, code, name string, parentID sql.NullInt64) (int64, error) {
	var id int64
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		row := map[string]any{
			"uuid":       uuid,
			"code":       code,
			"name":       name,
			"is_active":  1,
			"created_at": time.Now(),
			"updated_at": time.Now(),
		}
		if parentID.Valid {
			row["parent_id"] = parentID.Int64
		}
		if err := tx.Table("departments").Create(row).Error; err != nil {
			return err
		}
		if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error; err != nil {
			return err
		}
		parentPath := ""
		if parentID.Valid {
			var value sql.NullString
			if err := tx.Raw("SELECT path FROM departments WHERE id = ?", parentID.Int64).Scan(&value).Error; err != nil {
				return err
			}
			parentPath = value.String
		}
		path, level := departmentPathFor(parentPath, id)
		return tx.Table("departments").Where("id = ?", id).
			Updates(map[string]any{"path": path, "level": level}).Error
	})
	return id, err
}

// RestoreDepartment undoes a soft delete and refreshes the name/active flag.
func (s *Service) RestoreDepartment(id int64, name string) error {
	return s.DB.Table("departments").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": nil,
		"name":       name,
		"is_active":  1,
		"updated_at": time.Now(),
	}).Error
}

// RestoreDepartmentOnly undoes a soft delete without renaming, matching the
// 2026 importer's previous behavior.
func (s *Service) RestoreDepartmentOnly(id int64) error {
	return s.DB.Table("departments").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": nil,
		"is_active":  1,
		"updated_at": time.Now(),
	}).Error
}

func (s *Service) TouchDepartment(id int64) error {
	return s.DB.Table("departments").Where("id = ?", id).Updates(map[string]any{
		"is_active":  1,
		"updated_at": time.Now(),
	}).Error
}

func (s *Service) CreatePosition(uuid string, departmentID int64, code, name string) (int64, error) {
	var id int64
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		row := map[string]any{
			"uuid":          uuid,
			"department_id": departmentID,
			"code":          code,
			"name":          name,
			"is_active":     1,
			"created_at":    time.Now(),
			"updated_at":    time.Now(),
		}
		if err := tx.Table("positions").Create(row).Error; err != nil {
			return err
		}
		return tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
	})
	return id, err
}

func (s *Service) RestorePosition(id int64) error {
	return s.DB.Table("positions").Where("id = ?", id).Updates(map[string]any{
		"deleted_at": nil,
		"is_active":  1,
		"updated_at": time.Now(),
	}).Error
}

func (s *Service) RestorePositionInDepartment(id, departmentID int64, name string) error {
	return s.DB.Table("positions").Where("id = ?", id).Updates(map[string]any{
		"deleted_at":    nil,
		"department_id": departmentID,
		"name":          name,
		"is_active":     1,
		"updated_at":    time.Now(),
	}).Error
}

func (s *Service) MovePosition(id, departmentID int64, actorID any) error {
	return s.DB.Table("positions").Where("id = ?", id).Updates(map[string]any{
		"department_id": departmentID,
		"updated_by":    actorID,
		"updated_at":    time.Now(),
	}).Error
}

func (s *Service) TouchPosition(id int64) error {
	return s.DB.Table("positions").Where("id = ?", id).Updates(map[string]any{
		"is_active":  1,
		"updated_at": time.Now(),
	}).Error
}
