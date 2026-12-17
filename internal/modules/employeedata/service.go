package employeedata

import (
	"strconv"

	"gorm.io/gorm"
)

// Service is the Employee Data module's write contract for other packages.
// Schedule used to write employee_group_* directly; it now calls these helpers.
type Service struct {
	DB *gorm.DB
}

func NewService(db *gorm.DB) *Service { return &Service{DB: db} }

// EnsureWorkPatternGroup creates or restores the system group for one work
// pattern in a work base. The pattern name/code come from the Schedule module;
// this service owns the employee_group_masters row.
func (s *Service) EnsureWorkPatternGroup(workBaseID, patternID int64, patternCode, patternName string, actor any) (int64, error) {
	var existing struct {
		ID        int64   `gorm:"column:id"`
		DeletedAt *string `gorm:"column:deleted_at"`
	}
	if err := s.DB.Raw(`SELECT id, deleted_at FROM employee_group_masters
		WHERE work_base_id = ? AND work_pattern_id = ? LIMIT 1`, workBaseID, patternID).Scan(&existing).Error; err != nil {
		return 0, err
	}
	if existing.ID != 0 {
		if existing.DeletedAt != nil {
			if err := s.DB.Table("employee_group_masters").Where("id = ?", existing.ID).
				Updates(map[string]any{"deleted_at": nil, "updated_at": gorm.Expr("NOW()"), "updated_by": actor}).Error; err != nil {
				return 0, err
			}
		}
		return existing.ID, nil
	}

	base := limitGroupCode("POLA-"+patternCode, 40)
	var taken int64
	if err := s.DB.Table("employee_group_masters").
		Where("work_base_id = ? AND code = ?", workBaseID, base).Count(&taken).Error; err != nil {
		return 0, err
	}
	if taken > 0 {
		base = base + "-" + strconv.FormatInt(patternID, 10)
	}

	uid := uuid4()
	row := map[string]any{
		"uuid":            uid,
		"work_base_id":    workBaseID,
		"work_pattern_id": patternID,
		"group_label":     "POLA KERJA",
		"name":            patternName,
		"code":            base,
		"description":     "Grup sistem modul Jadwal — dibuat otomatis dari pola kerja.",
		"is_active":       true,
		"created_by":      actor,
		"updated_by":      actor,
		"created_at":      gorm.Expr("NOW()"),
		"updated_at":      gorm.Expr("NOW()"),
	}
	if err := s.DB.Table("employee_group_masters").Create(row).Error; err != nil {
		return 0, err
	}
	var id int64
	if err := s.DB.Raw("SELECT id FROM employee_group_masters WHERE uuid = ?", uid).Scan(&id).Error; err != nil {
		return 0, err
	}
	return id, nil
}

// EnsureGroupMember creates or restores one employee's membership in a group.
// Invariant: an employee has at most one active membership per group label, so
// other active memberships in the same label (and duplicate rows for the target
// group) are closed first.
func (s *Service) EnsureGroupMember(employeeID, groupID, workBaseID int64, actor any) error {
	var label string
	if err := s.DB.Raw(`SELECT group_label FROM employee_group_masters
		WHERE id = ? AND deleted_at IS NULL`, groupID).Scan(&label).Error; err != nil {
		return err
	}
	if label != "" {
		if err := s.DB.Exec(`UPDATE employee_group_members
			SET deleted_at = NOW(), updated_by = ?, updated_at = NOW()
			WHERE employee_id = ? AND deleted_at IS NULL AND employee_group_master_id <> ?
			  AND employee_group_master_id IN (
				SELECT id FROM employee_group_masters WHERE group_label = ?
			  )`, actor, employeeID, groupID, label).Error; err != nil {
			return err
		}
	}

	var existing []struct {
		ID        int64   `gorm:"column:id"`
		DeletedAt *string `gorm:"column:deleted_at"`
	}
	if err := s.DB.Raw(`SELECT id, deleted_at FROM employee_group_members
		WHERE employee_id = ? AND employee_group_master_id = ?
		ORDER BY (deleted_at IS NULL) DESC, id DESC`,
		employeeID, groupID).Scan(&existing).Error; err != nil {
		return err
	}
	if len(existing) > 0 {
		keep := existing[0].ID
		for _, row := range existing[1:] {
			if row.DeletedAt != nil {
				continue
			}
			if err := s.DB.Exec(`UPDATE employee_group_members
				SET deleted_at = NOW(), updated_by = ?, updated_at = NOW()
				WHERE id = ?`, actor, row.ID).Error; err != nil {
				return err
			}
		}
		return s.DB.Table("employee_group_members").Where("id = ?", keep).
			Updates(map[string]any{
				"deleted_at":   nil,
				"work_base_id": workBaseID,
				"updated_by":   actor,
				"updated_at":   gorm.Expr("NOW()"),
			}).Error
	}
	return s.DB.Table("employee_group_members").Create(map[string]any{
		"uuid":                     uuid4(),
		"employee_id":              employeeID,
		"employee_group_master_id": groupID,
		"work_base_id":             workBaseID,
		"created_by":               actor,
		"created_at":               gorm.Expr("NOW()"),
		"updated_at":               gorm.Expr("NOW()"),
	}).Error
}

// RemoveGroupMembers soft-deletes an employee's membership in the given
// system groups. Schedule owns the pattern/group decision but never writes the
// Employee table directly.
func (s *Service) RemoveGroupMembers(employeeID int64, groupIDs []int64, actor any) error {
	if len(groupIDs) == 0 {
		return nil
	}
	return s.DB.Table("employee_group_members").
		Where("employee_id = ? AND deleted_at IS NULL AND employee_group_master_id IN ?", employeeID, groupIDs).
		Updates(map[string]any{
			"deleted_at": gorm.Expr("NOW()"),
			"updated_by": actor,
			"updated_at": gorm.Expr("NOW()"),
		}).Error
}

func limitGroupCode(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}
