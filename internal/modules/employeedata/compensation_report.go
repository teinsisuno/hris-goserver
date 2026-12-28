package employeedata

import (
	"fmt"
	"sort"
	"strings"

	"hris/internal/core"
)

// CompensationReportGroup describes one payment group (comp_group) for the
// new Laporan Kompensasi page.
type CompensationReportGroup struct {
	Name        string  `json:"name"`
	MemberCount int     `json:"member_count"`
	TotalAmount float64 `json:"total_amount"`
	PaymentDate string  `json:"payment_date"`
}

// CompensationReportRow is one employee compensation row in the report.
type CompensationReportRow struct {
	ContractID int64   `json:"contract_id"`
	Name       string  `json:"name"`
	Norek      string  `json:"norek"`
	Bank       string  `json:"bank"`
	Cabang     string  `json:"cabang"`
	StartDate  string  `json:"start_date"`
	EndDate    string  `json:"end_date"`
	GajiPokok  float64 `json:"gaji_pokok"`
	Duration   int     `json:"duration_months"`
	TotalRaw   float64 `json:"total_raw"`
	Pembulatan float64 `json:"pembulatan"`
	Potongan   float64 `json:"potongan"`
	Terima     float64 `json:"terima"`
	Group      string  `json:"comp_group"`
	PaidAt     string  `json:"paid_at"`
	Position   string  `json:"position"`
	Gender     string  `json:"gender"`
}

func compensationReportContext(d *core.Deps, workBaseID, periodID int64) (*handler, []contractRow, map[int64]compensationRow, *compSalaryContext, error) {
	h := &handler{deps: d}
	p := h.periodByID(periodID)
	if p == nil {
		return nil, nil, nil, nil, fmt.Errorf("periode tidak ditemukan")
	}
	contracts := h.compContracts(workBaseID, p, nil)
	sort.SliceStable(contracts, func(i, j int) bool {
		if contracts[i].EndDate.String != contracts[j].EndDate.String {
			return contracts[i].EndDate.String < contracts[j].EndDate.String
		}
		if contracts[i].StartDate != contracts[j].StartDate {
			return contracts[i].StartDate < contracts[j].StartDate
		}
		return contracts[i].ID < contracts[j].ID
	})
	comps := h.compensationsFor(contractIDsOf(contracts))
	ctx := h.compSalaryContext(p, workBaseID, contractEmployeeIDs(contracts))
	return h, contracts, comps, ctx, nil
}

// CompensationReportGroups lists comp_group values that exist in
// employee_compensations for the selected work base & period.
func CompensationReportGroups(d *core.Deps, workBaseID, periodID int64) ([]CompensationReportGroup, error) {
	h, contracts, comps, ctx, err := compensationReportContext(d, workBaseID, periodID)
	if err != nil {
		return nil, err
	}
	type agg struct {
		name        string
		count       int
		total       float64
		paymentDate string
	}
	byName := map[string]*agg{}
	order := []string{}
	for _, c := range contracts {
		comp, ok := comps[c.ID]
		if !ok || !comp.CompGroup.Valid || strings.TrimSpace(comp.CompGroup.String) == "" {
			continue
		}
		name := comp.CompGroup.String
		if byName[name] == nil {
			byName[name] = &agg{name: name}
			order = append(order, name)
		}
		a := byName[name]
		a.count++
		if comp.PaidAt.Valid && comp.PaidAt.String > a.paymentDate {
			a.paymentDate = comp.PaidAt.String
		}
		if comp.Amount.Valid {
			a.total += comp.Amount.Float64
		} else {
			a.total += toFloat(h.compNominal(c, ctx)["total_rounded"])
		}
	}
	out := make([]CompensationReportGroup, 0, len(order))
	for _, name := range order {
		a := byName[name]
		out = append(out, CompensationReportGroup{
			Name: a.name, MemberCount: a.count, TotalAmount: a.total, PaymentDate: a.paymentDate,
		})
	}
	return out, nil
}

// CompensationReportRows returns employee_compensations rows belonging to the
// selected comp_group names.
func CompensationReportRows(d *core.Deps, workBaseID, periodID int64, groups []string) ([]CompensationReportRow, error) {
	if len(groups) == 0 {
		return []CompensationReportRow{}, nil
	}
	h, contracts, comps, ctx, err := compensationReportContext(d, workBaseID, periodID)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, group := range groups {
		if trimmed := strings.TrimSpace(group); trimmed != "" {
			wanted[trimmed] = true
		}
	}
	employees := h.compExportEmployees(contractEmployeeIDs(contracts))
	p := h.periodByID(periodID)
	histories := h.historiesFor(contractEmployeeIDs(contracts))
	out := make([]CompensationReportRow, 0)
	for _, c := range contracts {
		comp, ok := comps[c.ID]
		if !ok || !comp.CompGroup.Valid {
			continue
		}
		group := strings.TrimSpace(comp.CompGroup.String)
		if group == "" || !wanted[group] {
			continue
		}
		nominal := h.compNominal(c, ctx)
		amount := toFloat(nominal["total_rounded"])
		potongan := 0.0
		paidAt := ""
		if comp.Amount.Valid {
			amount = comp.Amount.Float64
		}
		if comp.Potongan.Valid {
			potongan = comp.Potongan.Float64
		}
		if comp.PaidAt.Valid {
			paidAt = comp.PaidAt.String
		}
		endDate := ""
		if c.EndDate.Valid {
			endDate = c.EndDate.String
		}
		info := employees[c.EmployeeID]
		name := info.Name
		if name == "" {
			if emp := h.employeeByID(c.EmployeeID); emp != nil {
				name = emp.Name
			}
		}
		position := ""
		if hist := histories[c.EmployeeID].effective(c.StartDate); hist != nil && hist.PositionName.Valid {
			position = hist.PositionName.String
		} else if p != nil {
			if hist := histories[c.EmployeeID].effective(p.StartDate); hist != nil && hist.PositionName.Valid {
				position = hist.PositionName.String
			}
		}
		if position == "" {
			if hist := histories[c.EmployeeID].current(); hist != nil && hist.PositionName.Valid {
				position = hist.PositionName.String
			}
		}
		out = append(out, CompensationReportRow{
			ContractID: c.ID,
			Name:       name,
			Norek:      strings.TrimSpace(info.Norek.String),
			Bank:       strings.TrimSpace(info.Bank.String),
			Cabang:     strings.TrimSpace(info.Cabang.String),
			StartDate:  c.StartDate,
			EndDate:    endDate,
			GajiPokok:  toFloat(nominal["gaji_pokok"]),
			Duration:   int(toFloat(nominal["duration_months"])),
			TotalRaw:   round2Comp(toFloat(nominal["total_raw"])),
			Pembulatan: toFloat(nominal["pembulatan"]),
			Potongan:   potongan,
			Terima:     amount - potongan,
			Group:      group,
			PaidAt:     paidAt,
			Position:   position,
			Gender:     strings.TrimSpace(info.Gender.String),
		})
	}
	return out, nil
}

func round2Comp(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}
