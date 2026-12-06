package attendance

import "strings"

var fixedAttendanceStatuses = map[string]bool{
	"hadir":  true,
	"lembur": true,
	"absent": true,
	"off":    true,
	"libur":  true,
}

// legacyAttendanceStatuses are present in historical data. Their business
// meaning must be confirmed before any normalization; until then writes that
// keep these values are accepted.
var legacyAttendanceStatuses = map[string]bool{
	"skt":   true,
	"ct":    true,
	"izn":   true,
	"cmd":   true,
	"ctn":   true,
	"ctm":   true,
	"cuti":  true,
	"izin":  true,
	"sakit": true,
}

var validReviewStatuses = map[string]bool{
	"lengkap":       true,
	"perhatian":     true,
	"tidak_lengkap": true,
	"under_hour":    true,
	"over_hour":     true,
	"cek":           true,
}

// allowedStatus validates a prepare status against the fixed set, the active
// leave type codes, and the approved legacy aliases.
func (h *handler) allowedStatus(status string) bool {
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "" {
		return false
	}
	if fixedAttendanceStatuses[status] || legacyAttendanceStatuses[status] {
		return true
	}
	types, err := h.leave.Types()
	if err != nil {
		return false
	}
	for _, t := range types {
		if strings.EqualFold(strings.TrimSpace(t.Code), status) {
			return true
		}
	}
	return false
}

func validReviewStatus(review string) bool {
	return validReviewStatuses[strings.ToLower(strings.TrimSpace(review))]
}
