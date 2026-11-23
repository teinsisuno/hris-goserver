package employees

import (
	"strings"

	"gorm.io/gorm"
)

// gormQuery is a small SQL fragment builder shared by list/stats/export.
type gormQuery struct {
	table string
	where []string
	args  []any
}

func (q *gormQuery) sql() string { return strings.Join(q.where, " AND ") }

func (q *gormQuery) count(db *gorm.DB) int {
	var total int64
	db.Table(q.table).Where(q.sql(), q.args...).Count(&total)
	return int(total)
}
