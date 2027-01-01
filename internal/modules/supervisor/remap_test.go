package supervisor

import (
	"testing"
	"time"
)

func TestRemapShiftFamilyS(t *testing.T) {
	weekday := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)  // Selasa
	saturday := time.Date(2027, 1, 9, 0, 0, 0, 0, time.UTC) // Sabtu
	sunday := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)  // Minggu

	for _, code := range []string{"S", "mk", "S1", "s2", "S3", "MS", "MSS"} {
		start, end, remapped := remapShift(code, weekday, "22:50", "06:50")
		if !remapped || start != "14:50" || end != "22:50" {
			t.Errorf("%s weekday = %s/%s remapped=%v", code, start, end, remapped)
		}
		start, end, remapped = remapShift(code, saturday, "06:00", "14:00")
		if !remapped || start != "12:50" || end != "18:50" {
			t.Errorf("%s sabtu = %s/%s remapped=%v", code, start, end, remapped)
		}
	}
	start, end, remapped := remapShift("S", sunday, "22:50", "06:50")
	if !remapped || start != "14:50" || end != "22:50" {
		t.Errorf("S minggu = %s/%s remapped=%v, want 14:50/22:50", start, end, remapped)
	}
	start, end, remapped = remapShift("P", weekday, "06:50", "14:50")
	if remapped || start != "06:50" || end != "14:50" {
		t.Errorf("P = %s/%s remapped=%v, want tetap", start, end, remapped)
	}
}
