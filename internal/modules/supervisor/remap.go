package supervisor

import (
	"strings"
	"time"
)

var remapFamilyS = map[string]bool{
	"S": true, "MK": true, "S1": true, "S2": true,
	"S3": true, "MS": true, "MSS": true,
}

// remapShift menerapkan aturan shift keluarga S: Senin–Jumat 14:50–22:50,
// Sabtu 12:50–18:50. Kode di luar keluarga S memakai jam aslinya.
func remapShift(externalCode string, date time.Time, start, end string) (string, string, bool) {
	code := strings.ToUpper(strings.TrimSpace(externalCode))
	if !remapFamilyS[code] {
		return start, end, false
	}
	if date.Weekday() == time.Saturday {
		return "12:50", "18:50", true
	}
	return "14:50", "22:50", true
}
