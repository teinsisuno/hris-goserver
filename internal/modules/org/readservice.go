package org

import "gorm.io/gorm"

// ReadService is Org's read contract for other modules. Reports and dashboard
// use it for work base options instead of querying work_bases directly.
type ReadService struct {
	db *gorm.DB
}

func NewReadService(db *gorm.DB) *ReadService { return &ReadService{db: db} }

type WorkBaseRef struct {
	ID   int64
	Code string
	Name string
}

func (s *ReadService) ActiveWorkBases() ([]WorkBaseRef, error) {
	var rows []WorkBaseRef
	err := s.db.Table("work_bases").
		Select("id, code, name").
		Where("is_active = 1 AND deleted_at IS NULL").
		Order("sort_order ASC, id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []WorkBaseRef{}
	}
	return rows, nil
}
