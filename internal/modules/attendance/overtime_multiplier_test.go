package attendance

import "testing"

func TestCalculateManualWithEngineSundayLM(t *testing.T) {
	got := calculateManualWithEngine(nil, 480, nil, false, true, false, "FIXED")
	if got.LM != 480 || got.LMCount != 840 || got.Overtime != 0 || got.OvertimeCount != 0 {
		t.Fatalf("calculateManualWithEngine(480 Sunday FIXED) = %+v, want LM=480 LMCount=840", got)
	}
}

func TestSundayMultiplier(t *testing.T) {
	cases := []struct {
		name      string
		lmMinutes int
		want      int
	}{
		{"480 minutes", 480, 840},
		{"zero minutes", 0, 0},
		{"30 minutes", 30, 0},
		{"60 minutes", 60, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sundayMultiplier(tc.lmMinutes); got != tc.want {
				t.Fatalf("sundayMultiplier(%d) = %d, want %d", tc.lmMinutes, got, tc.want)
			}
		})
	}
}
