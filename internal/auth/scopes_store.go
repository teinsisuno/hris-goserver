package auth

import (
	"fmt"

	"gorm.io/gorm"
)

// ScopeRow is one row of the permission_scopes table.
type ScopeRow struct {
	Resource string `gorm:"column:resource"`
	Scope    uint8  `gorm:"column:scope"`
}

func (m *Manager) roleScopeRows(userID int64) ([]ScopeRow, error) {
	var rows []ScopeRow
	err := m.DB.Raw(`SELECT ps.resource, ps.scope
		FROM permission_scopes ps
		JOIN model_has_roles mr ON mr.role_id = ps.subject_id
		WHERE ps.subject_type = ? AND mr.model_type = ? AND mr.model_id = ?`,
		"role", UserModelType, userID).Scan(&rows).Error
	return rows, err
}

func (m *Manager) userScopeRows(userID int64) ([]ScopeRow, error) {
	var rows []ScopeRow
	err := m.DB.Raw(`SELECT resource, scope FROM permission_scopes
		WHERE subject_type = ? AND subject_id = ?`, "user", userID).Scan(&rows).Error
	return rows, err
}

// loadEffectiveScopes reads role defaults and user overrides from
// permission_scopes. It deliberately does not fall back to legacy permission
// strings: the migration command is the only bridge between the old model and
// this one.
func (m *Manager) loadEffectiveScopes(userID int64, roles []string) (map[string]Scope, error) {
	if hasRole(roles, "superadmin") {
		return CatalogAllScopes(), nil
	}
	roleRows, err := m.roleScopeRows(userID)
	if err != nil {
		return map[string]Scope{}, err
	}
	userRows, err := m.userScopeRows(userID)
	if err != nil {
		return map[string]Scope{}, err
	}
	roleScopes := map[string]Scope{}
	for _, row := range roleRows {
		roleScopes[row.Resource] |= Scope(row.Scope)
	}
	userScopes := map[string]Scope{}
	for _, row := range userRows {
		userScopes[row.Resource] = Scope(row.Scope)
	}
	return ApplyScopePolicy(roles, roleScopes, userScopes), nil
}

// RoleScopes returns the explicit role rows (default template).
func (m *Manager) RoleScopes(roleID int64) (map[string]Scope, error) {
	var rows []ScopeRow
	if err := m.DB.Raw(`SELECT resource, scope FROM permission_scopes
		WHERE subject_type = ? AND subject_id = ?`, "role", roleID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := map[string]Scope{}
	for _, row := range rows {
		out[row.Resource] = Scope(row.Scope)
	}
	return out, nil
}

// UserScopeDetail returns role defaults, user overrides, and the effective map.
func (m *Manager) UserScopeDetail(userID int64, roles []string) (defaults, overrides, effective map[string]Scope, err error) {
	defaults = map[string]Scope{}
	overrides = map[string]Scope{}
	effective = map[string]Scope{}
	if hasRole(roles, "superadmin") {
		return CatalogAllScopes(), overrides, CatalogAllScopes(), nil
	}
	roleRows, err := m.roleScopeRows(userID)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, row := range roleRows {
		defaults[row.Resource] |= Scope(row.Scope)
	}
	userRows, err := m.userScopeRows(userID)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, row := range userRows {
		overrides[row.Resource] = Scope(row.Scope)
	}
	effective = ApplyScopePolicy(roles, defaults, overrides)
	if hasRole(roles, "management") {
		for resource, scope := range defaults {
			defaults[resource] = scope & ScopeView
		}
		for resource, scope := range overrides {
			overrides[resource] = scope & ScopeView
		}
	}
	return defaults, overrides, effective, nil
}

// SetRoleScopes replaces all explicit role rows.
func (m *Manager) SetRoleScopes(roleID int64, scopes map[string]Scope) error {
	return m.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`DELETE FROM permission_scopes WHERE subject_type = ? AND subject_id = ?`, "role", roleID).Error; err != nil {
			return err
		}
		for resource, scope := range scopes {
			clean, err := SanitizeScope(resource, scope)
			if err != nil {
				return err
			}
			if clean == 0 {
				continue
			}
			if err := tx.Exec(`INSERT INTO permission_scopes
				(subject_type, subject_id, resource, scope, created_at, updated_at)
				VALUES (?, ?, ?, ?, NOW(), NOW())`, "role", roleID, resource, uint8(clean)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// SetUserScopes replaces all explicit user overrides. A zero value is stored
// on purpose: it revokes a resource that the user's role would otherwise grant.
func (m *Manager) SetUserScopes(userID int64, scopes map[string]Scope) error {
	return m.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`DELETE FROM permission_scopes WHERE subject_type = ? AND subject_id = ?`, "user", userID).Error; err != nil {
			return err
		}
		for resource, scope := range scopes {
			clean, err := SanitizeScope(resource, scope)
			if err != nil {
				return err
			}
			if err := tx.Exec(`INSERT INTO permission_scopes
				(subject_type, subject_id, resource, scope, created_at, updated_at)
				VALUES (?, ?, ?, ?, NOW(), NOW())`, "user", userID, resource, uint8(clean)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// UpsertRoleScopes writes migration rows without deleting existing rows, so
// re-running the migration is idempotent and does not wipe later manual edits.
func (m *Manager) UpsertRoleScopes(roleID int64, scopes map[string]Scope) error {
	return m.upsertScopes("role", roleID, scopes, false)
}

// UpsertUserScopes writes migration overrides for one user.
func (m *Manager) UpsertUserScopes(userID int64, scopes map[string]Scope) error {
	return m.upsertScopes("user", userID, scopes, false)
}

// InsertMissingRoleScopes writes only resources that do not yet have a row for
// the role. Re-running the migration after a new module is added must not
// overwrite manual User Management edits.
func (m *Manager) InsertMissingRoleScopes(roleID int64, scopes map[string]Scope) error {
	return m.upsertScopes("role", roleID, scopes, true)
}

// InsertMissingUserScopes is the preserve-existing variant for user overrides.
func (m *Manager) InsertMissingUserScopes(userID int64, scopes map[string]Scope) error {
	return m.upsertScopes("user", userID, scopes, true)
}

func (m *Manager) upsertScopes(subjectType string, subjectID int64, scopes map[string]Scope, preserve bool) error {
	stmt := `INSERT INTO permission_scopes
		(subject_type, subject_id, resource, scope, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())
		ON DUPLICATE KEY UPDATE scope = VALUES(scope), updated_at = NOW()`
	if preserve {
		stmt = `INSERT IGNORE INTO permission_scopes
			(subject_type, subject_id, resource, scope, created_at, updated_at)
			VALUES (?, ?, ?, ?, NOW(), NOW())`
	}
	return m.DB.Transaction(func(tx *gorm.DB) error {
		for resource, scope := range scopes {
			clean, err := SanitizeScope(resource, scope)
			if err != nil {
				return err
			}
			if clean == 0 {
				continue
			}
			if err := tx.Exec(stmt, subjectType, subjectID, resource, uint8(clean)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// SanitizeScope validates a resource and removes unsupported action bits.
// A scope without View becomes zero, enforcing the V rule.
func SanitizeScope(resource string, scope Scope) (Scope, error) {
	entry, ok := LookupResource(resource)
	if !ok {
		return 0, fmt.Errorf("unknown resource %q", resource)
	}
	scope &= entry.ScopeMask()
	if !scope.Has(ScopeView) {
		return 0, nil
	}
	return scope, nil
}
