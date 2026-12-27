package attendance

import (
	"math"
	"time"

	payrollread "hris/internal/modules/payroll/readservice"
)

// overtimeHadirSums accumulates the att_prepares.hari_kerja values used by
// the "Total Hadir" column of Hitung Lembur dan UM.
type overtimeHadirSums struct {
	hariKerjaSum float64
	halfDaySum   float64
	absentSum    float64
}

func (s *overtimeHadirSums) add(hariKerja float64) {
	s.hariKerjaSum += hariKerja
	if hariKerja == 0.5 {
		s.halfDaySum += hariKerja
	}
	if hariKerja == -1 {
		s.absentSum += hariKerja
	}
}

// overtimeHadirCalc holds the period context once per request.
type overtimeHadirCalc struct {
	period   *periodBound
	todayStr string
	fixed    int
	split    map[string]int
	start    string // selected range clamped to the period bounds
	end      string
}

func (h *handler) newOvertimeHadirCalc(periodID int64, startDate, endDate string) *overtimeHadirCalc {
	if periodID <= 0 {
		return nil
	}
	period := h.periodBounds(periodID)
	if period == nil {
		return nil
	}
	start, end := clampDateRange(startDate, endDate, period.Start, period.End)
	return &overtimeHadirCalc{
		period:   period,
		todayStr: today(),
		fixed:    h.fixedWorkingDay(),
		split:    payrollread.SplitDays(h.deps.DB),
		start:    start,
		end:      end,
	}
}

func (c *overtimeHadirCalc) inRange(date string) bool {
	return c != nil && c.start != "" && date >= c.start && date <= c.end
}

func (c *overtimeHadirCalc) total(sums overtimeHadirSums, legacyHadir int) float64 {
	if c == nil {
		return float64(legacyHadir)
	}
	return computeOvertimeTotalHadir(c.period, c.todayStr, c.fixed, c.split, c.start, c.end, sums, legacyHadir)
}

// computeOvertimeTotalHadir implements the Total Hadir rule:
//   - before/on the selected period's end_date (today <= end_date): sum of
//     every hari_kerja in the counted range;
//   - after the period ended: base working days (fixed_working_day, or the
//     split segment days when pay_periods.is_split) minus the sum of 0.5
//     rows plus the sum of -1 rows.
func computeOvertimeTotalHadir(period *periodBound, todayStr string, fixedWorkingDay int, splitDays map[string]int, startDate, endDate string, sums overtimeHadirSums, legacyHadir int) float64 {
	return computeTotalHariKerja(period, todayStr, fixedWorkingDay, splitDays, startDate, endDate, nil, sums, legacyHadir)
}

// computeTotalHariKerja is the shared rule for Total Hadir (Hitung Lembur) and
// H. Kerja (Resume Kehadiran). While the period has not ended (today <=
// end_date) it sums every hari_kerja in range. Once it ended, it starts from
// the working-day base (baseOverride when supplied, otherwise split segment
// days for split periods or fixed_working_day) and subtracts half days /
// absent (-1) rows.
func computeTotalHariKerja(period *periodBound, todayStr string, fixedWorkingDay int, splitDays map[string]int, startDate, endDate string, baseOverride *int, sums overtimeHadirSums, legacyHadir int) float64 {
	if period == nil {
		return float64(legacyHadir)
	}
	start, end := clampDateRange(startDate, endDate, period.Start, period.End)
	if start == "" {
		return 0
	}
	if todayStr <= period.End {
		return roundHadir(sums.hariKerjaSum)
	}
	base := hariKerjaBase(period, fixedWorkingDay, splitDays, start, end, baseOverride)
	return roundHadir(base - sums.halfDaySum + sums.absentSum)
}

// hariKerjaBase returns the working-day base used once a period has ended:
// an explicit override (employee joined/resigned near the period edge), the
// split segment days for split periods, or fixed_working_day.
func hariKerjaBase(period *periodBound, fixedWorkingDay int, splitDays map[string]int, startDate, endDate string, baseOverride *int) float64 {
	if baseOverride != nil {
		return float64(*baseOverride)
	}
	if period.IsSplit {
		return splitWorkingDaysForRange(period, fixedWorkingDay, splitDays, startDate, endDate)
	}
	return float64(fixedWorkingDay)
}

func roundHadir(v float64) float64 {
	return math.Round(v*100) / 100
}

func splitWorkingDaysForRange(period *periodBound, fixedWorkingDay int, splitDays map[string]int, startDate, endDate string) float64 {
	hkA := splitDays["A"]
	if hkA == 0 {
		hkA = 5
	}
	hkB := splitDays["B"]
	if hkB == 0 {
		hkB = fixedWorkingDay - hkA
		if hkB < 0 {
			hkB = 0
		}
	}
	segAStart, segAEnd := period.Start, endOfMonthDate(period.Start)
	segBStart, segBEnd := startOfMonthDate(period.End), period.End
	total := 0
	if rangesOverlap(startDate, endDate, segAStart, segAEnd) {
		total += hkA
	}
	if rangesOverlap(startDate, endDate, segBStart, segBEnd) {
		total += hkB
	}
	return float64(total)
}

// clampDateRange restricts start..end to pStart..pEnd. An empty result means
// the range does not intersect the period.
func clampDateRange(start, end, pStart, pEnd string) (string, string) {
	if start < pStart {
		start = pStart
	}
	if end > pEnd {
		end = pEnd
	}
	if start == "" || end == "" || end < start {
		return "", ""
	}
	return start, end
}

func rangesOverlap(aStart, aEnd, bStart, bEnd string) bool {
	if aStart == "" || aEnd == "" || bStart == "" || bEnd == "" {
		return false
	}
	return aStart <= bEnd && bStart <= aEnd
}

func startOfMonthDate(date string) string {
	t, ok := parseDate(date)
	if !ok {
		return ""
	}
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).Format(dateLayout)
}

func endOfMonthDate(date string) string {
	t, ok := parseDate(date)
	if !ok {
		return ""
	}
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Format(dateLayout)
}
