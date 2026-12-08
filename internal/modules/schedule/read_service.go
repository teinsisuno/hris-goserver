package schedule

import "gorm.io/gorm"

// ReadService is the Schedule module's read contract for other packages.
type ReadService struct {
	db *gorm.DB
}

func NewReadService(db *gorm.DB) *ReadService { return &ReadService{db: db} }

type Holiday struct {
	Date string
	Name string
}

// HolidaysBetween returns calendar holidays inside a date range.
func (s *ReadService) HolidaysBetween(start, end string) ([]Holiday, error) {
	var rows []struct {
		Date string `gorm:"column:date"`
		Name string `gorm:"column:name"`
	}
	err := s.db.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') AS date, name
		FROM sch_holidays
		WHERE deleted_at IS NULL AND date >= ? AND date <= ?
		ORDER BY date ASC`, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]Holiday, 0, len(rows))
	for _, r := range rows {
		out = append(out, Holiday{Date: r.Date, Name: r.Name})
	}
	return out, nil
}
