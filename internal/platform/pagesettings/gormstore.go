package pagesettings

import (
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
)

// GormStore is the MySQL implementation of Store.
type GormStore struct {
	db *gorm.DB
}

func NewGormStore(db *gorm.DB) *GormStore {
	return &GormStore{db: db}
}

type gormRow struct {
	ID            int64          `gorm:"column:id"`
	PageKey       string         `gorm:"column:page_key"`
	Settings      []byte         `gorm:"column:settings"`
	UpdatedByName sql.NullString `gorm:"column:updated_by_name"`
	UpdatedAt     sql.NullTime   `gorm:"column:updated_at"`
}

func (r gormRow) record() Record {
	return Record{
		PageKey:       r.PageKey,
		Settings:      r.Settings,
		UpdatedByName: r.UpdatedByName.String,
		UpdatedAt:     r.UpdatedAt.Time,
	}
}

func (s *GormStore) Get(pageKey string) (Record, bool, error) {
	var row gormRow
	err := s.db.Table("page_settings ps").
		Select("ps.id, ps.page_key, ps.settings, ps.updated_at, u.name AS updated_by_name").
		Joins("LEFT JOIN users u ON u.id = ps.updated_by").
		Where("ps.page_key = ? AND ps.deleted_at IS NULL", pageKey).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	return row.record(), true, nil
}

func (s *GormStore) Upsert(record Record) error {
	var existing struct {
		ID int64 `gorm:"column:id"`
	}
	err := s.db.Table("page_settings").
		Select("id").
		Where("page_key = ?", record.PageKey).
		Take(&existing).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if existing.ID > 0 {
		return s.db.Exec(`UPDATE page_settings
			SET settings = ?, updated_by = ?, deleted_at = NULL, updated_at = ?
			WHERE id = ?`,
			string(record.Settings), record.UpdatedBy, record.UpdatedAt, existing.ID).Error
	}
	return s.db.Exec(`INSERT INTO page_settings
		(uuid, scope_type, version, page_key, settings, updated_by, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, ?, ?, ?)`,
		record.UUID, record.PageKey, string(record.Settings), record.UpdatedBy, record.UpdatedAt, record.UpdatedAt).Error
}

func (s *GormStore) SoftDelete(pageKey string, at time.Time) error {
	return s.db.Exec(`UPDATE page_settings SET deleted_at = ?
		WHERE page_key = ? AND deleted_at IS NULL`, at, pageKey).Error
}
