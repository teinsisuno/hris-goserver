package attendance

import "math"

// Money templates from spec §15.2.
const (
	moneyTemplateUlemburGeneral  = "ulembur_general"
	moneyTemplateUlemburSpesifik = "ulembur_spesifik"
	moneyTemplateUmakanGeneral   = "umakan_general"
	moneyTemplateUmakanTeknisi   = "umakan_teknisi"
	moneyTemplateTidakDihitung   = "tidak_dihitung"
)

// moneyInput is the DB-free input for computeDayMoney. Minutes are the raw
// overtime/lm values (before multipliers); counts are the multiplied columns.
type moneyInput struct {
	Template                                           string
	OvertimeMinutes, LMMinutes, OvertimeCount, LMCount int
	GajiPokok, Tunjangan, TJMasakerja                  float64
	Rates                                              map[string]float64
	TechnicianRates                                    map[string]float64
	Day                                                timeDayKind
}

// moneyResult is the money and hours produced for a single day.
type moneyResult struct {
	UMCode      string
	Nominal     float64
	LemburHours float64
}

// computeDayMoney applies the money templates from spec §15.2. It is pure: no
// database, no globals, no clock access. An unknown or empty template is
// treated as tidak_dihitung.
func computeDayMoney(in moneyInput) moneyResult {
	switch in.Template {
	case moneyTemplateUlemburGeneral:
		rate := (in.GajiPokok + in.Tunjangan + in.TJMasakerja) / 173
		return computeUlemburMoney(in, rate)
	case moneyTemplateUlemburSpesifik:
		return computeUlemburMoney(in, in.GajiPokok/173)
	case moneyTemplateUmakanGeneral:
		return computeUmakanGeneral(in)
	case moneyTemplateUmakanTeknisi:
		return computeUmakanTeknisi(in)
	default: // tidak_dihitung and unknown templates
		return moneyResult{}
	}
}

// moneyCount picks the multiplied column matching the day: the overtime column
// for workday/Saturday/rule_shift Sunday and the LM column otherwise. The
// caller has already zeroed the columns for unchecked days.
func moneyCount(in moneyInput) int {
	if in.OvertimeCount > 0 {
		return in.OvertimeCount
	}
	return in.LMCount
}

// computeUlemburMoney charges raw count minutes at the given hourly rate.
// Nominal harian sengaja tidak dibulatkan ke rupiah penuh: pembulatan per
// hari membuat jumlah sebulan selisih beberapa rupiah dari total jam × rate.
func computeUlemburMoney(in moneyInput, rate float64) moneyResult {
	count := moneyCount(in)
	if count <= 0 {
		return moneyResult{}
	}
	hours := float64(count) / 60
	return moneyResult{
		Nominal:     hours * rate,
		LemburHours: hours,
	}
}

// applyLemburCeil100 rounds an employee's total overtime pay up to the next
// 100 rupiah, matching Payroll's upah lembur rounding. Daily nominal keeps 2
// decimals; the difference is carried by the last positive day so the stored
// sum equals the rounded total.
func applyLemburCeil100(rows []*hitungUangRow) {
	if len(rows) == 0 {
		return
	}
	rawTotal := 0.0
	for _, row := range rows {
		rawTotal += row.Nominal
		row.Nominal = math.Round(row.Nominal*100) / 100
	}
	target := math.Ceil(rawTotal/100) * 100
	sum := 0.0
	for _, row := range rows {
		sum += row.Nominal
	}
	delta := math.Round((target-sum)*100) / 100
	if delta != 0 {
		last := rows[len(rows)-1]
		last.Nominal = math.Round((last.Nominal+delta)*100) / 100
	}
}

// computeUmakanGeneral applies the umakan_general thresholds. Workday and
// Saturday use OvertimeMinutes; Sunday and holiday use LMMinutes.
func computeUmakanGeneral(in moneyInput) moneyResult {
	minutes := in.OvertimeMinutes
	if in.Day == daySunday || in.Day == dayHoliday {
		minutes = in.LMMinutes
	}
	res := moneyResult{LemburHours: float64(minutes) / 60}

	switch in.Day {
	case dayWorkday:
		if minutes >= 120 {
			res.UMCode = "DUA"
			res.Nominal = in.Rates["weekday"]
		}
	case daySaturday:
		switch {
		case minutes >= 240:
			res.UMCode = "FULL"
			res.Nominal = in.Rates["sabtu_full"]
		case minutes >= 120:
			res.UMCode = "Half"
			res.Nominal = in.Rates["sabtu_dua"]
		}
	case daySunday, dayHoliday:
		switch {
		case minutes >= 480:
			res.UMCode = "FULL"
			res.Nominal = in.Rates["minggu_full"]
		case minutes >= 240:
			res.UMCode = "Half"
			res.Nominal = in.Rates["minggu_half"]
		}
	}

	return res
}

// computeUmakanTeknisi applies the technician meal formulas. Saturday and
// Sunday/holiday pay per hour worked divided by seven days. LemburHours always
// reflects the relevant raw minutes, even when no meal entitlement is reached.
func computeUmakanTeknisi(in moneyInput) moneyResult {
	switch in.Day {
	case dayWorkday:
		res := moneyResult{LemburHours: float64(in.OvertimeMinutes) / 60}
		if in.OvertimeMinutes >= 120 {
			res.UMCode = "DUA"
			res.Nominal = in.TechnicianRates["work_day"]
		}
		return res
	case daySaturday:
		res := moneyResult{LemburHours: float64(in.OvertimeMinutes) / 60}
		if in.OvertimeMinutes > 0 {
			res.Nominal = math.Round((float64(in.OvertimeMinutes) / 60 / 7) * in.TechnicianRates["sabtu"])
		}
		return res
	case daySunday, dayHoliday:
		res := moneyResult{LemburHours: float64(in.LMMinutes) / 60}
		if in.LMMinutes > 0 {
			res.Nominal = math.Round((float64(in.LMMinutes) / 60 / 7) * in.TechnicianRates["minggu"])
		}
		return res
	default:
		return moneyResult{}
	}
}
