package employees

import (
	"database/sql"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

// Konstanta groups used by this module.
const (
	grupEmploymentStatus = "employment_status"
	grupChangeReason     = "change_reason"
	grupContractType     = "contract_type"
	grupTerminationType  = "termination_type"
	grupPayrollCycle     = "payroll_cycle"
	grupContractStatus   = "contract_status"
)

var activeEmploymentStatuses = []string{"permanent", "contract", "utusan", "magang", "freelance"}

type konstantaRow struct {
	Kode  string
	Label string
	Warna sql.NullString
}

type konstantaSet struct {
	label map[string]string
	warna map[string]string
	order []konstantaRow
}

func loadKonstanta(db *gorm.DB, grup string) konstantaSet {
	var rows []struct {
		Kode     string         `gorm:"column:kode"`
		Label    string         `gorm:"column:label"`
		Warna    sql.NullString `gorm:"column:warna"`
		IsActive bool           `gorm:"column:is_active"`
	}
	db.Table("konstanta").
		Select("kode, label, warna, is_active").
		Where("grup = ?", grup).
		Order("urutan ASC, id ASC").
		Scan(&rows)

	set := konstantaSet{label: map[string]string{}, warna: map[string]string{}}
	for _, row := range rows {
		// Inactive rows keep resolving labels for historical records; only
		// the dropdown options are limited to active rows.
		set.label[row.Kode] = row.Label
		if row.Warna.Valid {
			set.warna[row.Kode] = row.Warna.String
		}
		if row.IsActive {
			set.order = append(set.order, konstantaRow{Kode: row.Kode, Label: row.Label, Warna: row.Warna})
		}
	}
	return set
}

func (s konstantaSet) labelFor(kode string) any {
	if kode == "" {
		return nil
	}
	if v, ok := s.label[kode]; ok {
		return v
	}
	return kode
}

func (s konstantaSet) warnaFor(kode string) any {
	if kode == "" {
		return nil
	}
	if v, ok := s.warna[kode]; ok {
		return v
	}
	return nil
}

func (s konstantaSet) options(only ...string) []httpx.H {
	allowed := map[string]bool{}
	for _, v := range only {
		allowed[v] = true
	}
	out := make([]httpx.H, 0, len(s.order))
	for _, row := range s.order {
		if len(allowed) > 0 && !allowed[row.Kode] {
			continue
		}
		out = append(out, httpx.H{
			"value": row.Kode,
			"label": row.Label,
			"warna": nullString(row.Warna),
		})
	}
	return out
}

func (s konstantaSet) has(kode string) bool {
	_, ok := s.label[kode]
	return ok
}

// statusLabelFor falls back to the termination_type group: the termination
// flow writes the termination code into employment_status, so a resigned
// period must still display its human label.
func (k allKonstanta) statusLabelFor(code string) any {
	if code == "" {
		return nil
	}
	if label, ok := k.employment.label[code]; ok {
		return label
	}
	if label, ok := k.termination.label[code]; ok {
		return label
	}
	return code
}

func (k allKonstanta) statusWarnaFor(code string) any {
	if warna, ok := k.employment.warna[code]; ok {
		return warna
	}
	if warna, ok := k.termination.warna[code]; ok {
		return warna
	}
	return nil
}

// allKonstanta loads the groups used by most endpoints in one place.
type allKonstanta struct {
	employment     konstantaSet
	change         konstantaSet
	contract       konstantaSet
	termination    konstantaSet
	payroll        konstantaSet
	contractStatus konstantaSet
}

func loadAllKonstanta(db *gorm.DB) allKonstanta {
	return allKonstanta{
		employment:     loadKonstanta(db, grupEmploymentStatus),
		change:         loadKonstanta(db, grupChangeReason),
		contract:       loadKonstanta(db, grupContractType),
		termination:    loadKonstanta(db, grupTerminationType),
		payroll:        loadKonstanta(db, grupPayrollCycle),
		contractStatus: loadKonstanta(db, grupContractStatus),
	}
}
