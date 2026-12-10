package attendance

import "testing"

func TestValidateHitungLemburGeneralCaps(t *testing.T) {
	cases := []struct {
		name string
		cfg  map[string]any
		want int
	}{
		{"nil config", nil, 0},
		{"no max key", map[string]any{"late_tolerance_minutes": 0}, 0},
		{"zero means no cap", map[string]any{"max_overtime_minutes": map[string]any{
			"workday": 0, "saturday": 0, "sunday_holiday": 0,
		}}, 0},
		{"480 is a multiple of 30", map[string]any{"max_overtime_minutes": map[string]any{
			"sunday_holiday": 480,
		}}, 0},
		{"8 is not a multiple of 30", map[string]any{"max_overtime_minutes": map[string]any{
			"sunday_holiday": 8,
		}}, 1},
		{"negative cap", map[string]any{"max_overtime_minutes": map[string]any{
			"workday": -30,
		}}, 1},
		{"non-integer cap", map[string]any{"max_overtime_minutes": map[string]any{
			"workday": "abc",
		}}, 1},
		{"max is not an object", map[string]any{"max_overtime_minutes": "nope"}, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(validateHitungLemburGeneral(tc.cfg)); got != tc.want {
				t.Fatalf("errors = %d, want %d", got, tc.want)
			}
		})
	}
}
