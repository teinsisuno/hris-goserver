package nonemployee

import (
	"database/sql"
	"errors"
	"math"

	"gorm.io/gorm"
)

// loadTaxConfig membaca konfigurasi PPh aktif. Modul ini tidak pernah menulis
// ke tabel konfigurasi; kalau belum ada konfigurasi, pemanggil memakai
// fallback (Pasal 17 bawaan) dan metode TER akan ditolak.
func loadTaxConfig(db *gorm.DB) (*taxConfig, error) {
	var row struct {
		ID                int64   `gorm:"column:id"`
		NonNpwpPenalty    int     `gorm:"column:non_npwp_penalty"`
		NonNpwpMultiplier float64 `gorm:"column:non_npwp_multiplier"`
		NikAsNpwp         int     `gorm:"column:nik_as_npwp"`
		CalculationMethod string  `gorm:"column:calculation_method"`
		PphMethod         string  `gorm:"column:pph_method"`
	}
	err := db.Table("pph_configs").
		Select("id, non_npwp_penalty, non_npwp_multiplier, nik_as_npwp, calculation_method, pph_method").
		Where("is_active = 1 AND deleted_at IS NULL").
		Order("effective_date DESC, version DESC, id DESC").
		Limit(1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, nil
	}
	return &taxConfig{
		ID:                row.ID,
		NonNpwpPenalty:    row.NonNpwpPenalty != 0,
		NonNpwpMultiplier: row.NonNpwpMultiplier,
		NikAsNpwp:         row.NikAsNpwp != 0,
		CalculationMethod: row.CalculationMethod,
		PphMethod:         row.PphMethod,
	}, nil
}

type terRow struct {
	MinIncome float64         `gorm:"column:min_income"`
	MaxIncome sql.NullFloat64 `gorm:"column:max_income"`
	Rate      float64         `gorm:"column:rate"`
}

// dbTerLookup memuat tabel TER satu kali lalu mengembalikan pencarinya.
// Tarif tersimpan dalam persen (0,25 = 0,25%).
func dbTerLookup(db *gorm.DB, cfg *taxConfig) (terLookup, error) {
	if cfg == nil {
		return nil, nil
	}
	var rows []struct {
		Category  string          `gorm:"column:category"`
		MinIncome float64         `gorm:"column:min_income"`
		MaxIncome sql.NullFloat64 `gorm:"column:max_income"`
		Rate      float64         `gorm:"column:rate"`
	}
	err := db.Table("ter_rates").
		Select("category, min_income, max_income, rate").
		Where("pph_config_id = ?", cfg.ID).
		Order("category, sort_order").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	byCategory := map[string][]terRow{}
	for _, r := range rows {
		byCategory[r.Category] = append(byCategory[r.Category], terRow{
			MinIncome: r.MinIncome, MaxIncome: r.MaxIncome, Rate: r.Rate,
		})
	}
	return func(category string, gross float64) float64 {
		list := byCategory[category]
		for _, r := range list {
			if r.MinIncome <= gross && (!r.MaxIncome.Valid || r.MaxIncome.Float64 >= gross) {
				return r.Rate
			}
		}
		// Celah satu rupiah pada tabel PP 58/2023: pakai lapisan terdekat di
		// bawah, jangan jatuh ke 0%.
		best, bestMin := 0.0, math.Inf(-1)
		for _, r := range list {
			if r.MinIncome <= gross && r.MinIncome > bestMin {
				bestMin = r.MinIncome
				best = r.Rate
			}
		}
		if math.IsInf(bestMin, -1) {
			return 0
		}
		return best
	}, nil
}

// dbProgressiveLookup memakai progressive_rates bila tersedia; nil berarti
// pemanggil memakai pasal17Fallback.
func dbProgressiveLookup(db *gorm.DB, cfg *taxConfig) (progressiveLookup, error) {
	if cfg == nil {
		return nil, nil
	}
	var rows []struct {
		MinIncome float64         `gorm:"column:min_income"`
		MaxIncome sql.NullFloat64 `gorm:"column:max_income"`
		Rate      float64         `gorm:"column:rate"`
	}
	err := db.Table("progressive_rates").
		Select("min_income, max_income, rate").
		Where("pph_config_id = ?", cfg.ID).
		Order("sort_order").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return func(pkp float64) float64 {
		if pkp <= 0 {
			return 0
		}
		tax, cursor := 0.0, 0.0
		for _, r := range rows {
			upper := math.Inf(1)
			if r.MaxIncome.Valid {
				upper = r.MaxIncome.Float64
			}
			if pkp <= cursor {
				break
			}
			slice := math.Min(pkp, upper) - cursor
			if slice > 0 {
				tax += slice * r.Rate / 100
			}
			if pkp <= upper {
				break
			}
			cursor = upper
		}
		return round2(tax)
	}, nil
}
