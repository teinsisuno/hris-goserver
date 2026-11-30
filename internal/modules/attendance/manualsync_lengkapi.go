package attendance

import (
	"strings"
	"time"
)

type manualLengkapiPlan struct {
	CheckIn   *time.Time
	CheckOut  *time.Time
	Status    string
	FilledIn  bool
	FilledOut bool
}

// manualRawScans reports whether a stored time_scan_result still carries any
// raw scan. Legacy rows only have all_logs.
func manualRawScans(tsr map[string]any) bool {
	for _, key := range []string{"raw_logs", "window_logs", "all_logs"} {
		if arr, ok := tsr[key].([]any); ok && len(arr) > 0 {
			return true
		}
	}
	return false
}

// evaluateManualLengkapi decides the target status and any schedule-filled
// times for one att_manual_detect row. It is pure: no DB access.
func evaluateManualLengkapi(date, pattern, external string, checkIn, checkOut *time.Time, rawScans bool, roster *rosterRow, fillAbsen bool) manualLengkapiPlan {
	plan := manualLengkapiPlan{CheckIn: checkIn, CheckOut: checkOut}
	p := strings.ToUpper(strings.TrimSpace(pattern))
	ext := strings.ToUpper(strings.TrimSpace(external))

	switch {
	case checkIn != nil && checkOut != nil:
		plan.Status = "lengkap"
	case checkIn == nil && checkOut == nil:
		if rawScans {
			return plan
		}
		if p != "SHIFT" && (ext == "M" || ext == "L") {
			plan.Status = "lengkap"
		}
		if p == "SHIFT" && ext == "L" {
			plan.Status = "lengkap"
		}
	case fillAbsen && roster != nil && checkIn != nil:
		if end := roster.workEnd(); end != nil && *end != "00:00:00" {
			out := parseShiftTime(date, *end)
			if out != nil {
				if roster.IsOvernight || (roster.workStart() != nil && *end <= *roster.workStart()) {
					next := out.AddDate(0, 0, 1)
					out = &next
				}
				if out.After(*checkIn) {
					plan.CheckOut = out
					plan.FilledOut = true
					plan.Status = "lengkap"
				}
			}
		}
	case fillAbsen && roster != nil && checkOut != nil:
		if start := roster.workStart(); start != nil && *start != "00:00:00" {
			in := parseShiftTime(date, *start)
			if in != nil && in.Before(*checkOut) {
				plan.CheckIn = in
				plan.FilledIn = true
				plan.Status = "lengkap"
			}
		}
	}
	return plan
}

func parseShiftTime(date, hour string) *time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+hour, time.Local)
	if err != nil {
		return nil
	}
	return &t
}
