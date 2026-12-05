// Package konstanta is the read-only contract for the M1 Data Master
// `konstanta` table. Modules outside M1 must not query the table directly.
package konstanta

import "gorm.io/gorm"

// Row is one konstanta entry in a group.
type Row struct {
	ID         int64   `gorm:"column:id"`
	Kode       string  `gorm:"column:kode"`
	ParentKode *string `gorm:"column:parent_kode"`
	Label      string  `gorm:"column:label"`
	Warna      *string `gorm:"column:warna"`
	Urutan     int64   `gorm:"column:urutan"`
	IsActive   bool    `gorm:"column:is_active"`
}

// Rows returns one konstanta group ordered by urutan then id.
func Rows(db *gorm.DB, group string, activeOnly bool) []Row {
	var rows []Row
	q := db.Table("konstanta").
		Select("id, kode, parent_kode, label, warna, urutan, is_active").
		Where("grup = ?", group)
	if activeOnly {
		q = q.Where("is_active = ?", true)
	}
	q.Order("urutan").Order("id").Scan(&rows)
	if rows == nil {
		rows = []Row{}
	}
	return rows
}
