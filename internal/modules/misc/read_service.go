package misc

import "gorm.io/gorm"

// AuditLog is one audit row for dashboards. ModelType is the raw class name.
type AuditLog struct {
	ID        int64
	UserName  string
	Action    string
	Module    string
	ModelType string
	CreatedAt string
}

// ReadAuditLogs returns the latest audit entries with the actor name.
func ReadAuditLogs(db *gorm.DB, limit int) ([]AuditLog, error) {
	if limit <= 0 {
		limit = 15
	}
	var rows []struct {
		ID        int64   `gorm:"column:id"`
		UserName  string  `gorm:"column:user_name"`
		Action    string  `gorm:"column:action"`
		Module    *string `gorm:"column:module"`
		ModelType *string `gorm:"column:model_type"`
		CreatedAt *string `gorm:"column:created_at"`
	}
	err := db.Raw(`SELECT a.id, COALESCE(u.name,'System') AS user_name, a.action,
			a.module, a.model_type,
			DATE_FORMAT(a.created_at,'%Y-%m-%d %H:%i:%s') AS created_at
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.user_id
		ORDER BY a.created_at DESC, a.id DESC LIMIT ?`, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]AuditLog, 0, len(rows))
	for _, r := range rows {
		out = append(out, AuditLog{
			ID: r.ID, UserName: r.UserName, Action: r.Action,
			Module: deref(r.Module), ModelType: deref(r.ModelType), CreatedAt: deref(r.CreatedAt),
		})
	}
	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
