package attendance

import "testing"

func TestOvertimeRoundingFromPageTolerance(t *testing.T) {
	general := map[string]any{"rounding_tolerance_minutes": 6}
	interval, threshold := overtimeRounding(general, nil, calculatorConfig{})
	if interval != 30 || threshold != 5 {
		t.Fatalf("interval/threshold = %d/%d, want 30/5", interval, threshold)
	}

	// The page tolerance must beat both the engine setting and Calculator.
	setting := map[string]any{"rounding_interval": 15, "rounding_threshold": 9}
	calc := calculatorConfig{RoundingInterval: 60, RoundingThreshold: 10}
	if i, th := overtimeRounding(general, setting, calc); i != 30 || th != 5 {
		t.Fatalf("precedence interval/threshold = %d/%d, want 30/5", i, th)
	}

	cases := []struct{ minutes, want int }{
		{0, 0}, {24, 0}, {25, 30}, {30, 30},
		{54, 30}, {55, 60}, {84, 60}, {85, 90},
		{114, 90}, {115, 120},
	}
	for _, tc := range cases {
		if got := roundUpInterval(tc.minutes, interval, threshold); got != tc.want {
			t.Errorf("round(%d) = %d, want %d", tc.minutes, got, tc.want)
		}
	}
}

func TestOvertimeRoundingToleranceOne(t *testing.T) {
	interval, threshold := overtimeRounding(
		map[string]any{"rounding_tolerance_minutes": 1}, nil, calculatorConfig{})
	if got := roundUpInterval(29, interval, threshold); got != 0 {
		t.Errorf("round(29) = %d, want 0", got)
	}
	if got := roundUpInterval(30, interval, threshold); got != 30 {
		t.Errorf("round(30) = %d, want 30", got)
	}
}

func TestOvertimeRoundingFallsBackWhenToleranceZero(t *testing.T) {
	setting := map[string]any{"rounding_interval": 15, "rounding_threshold": 7}
	interval, threshold := overtimeRounding(
		map[string]any{"rounding_tolerance_minutes": 0}, setting, calculatorConfig{})
	if interval != 15 || threshold != 7 {
		t.Fatalf("interval/threshold = %d/%d, want 15/7", interval, threshold)
	}
}

func TestOvertimeRoundingFallsBackToCalculator(t *testing.T) {
	interval, threshold := overtimeRounding(nil, nil, calculatorConfig{RoundingInterval: 30, RoundingThreshold: 5})
	if interval != 30 || threshold != 5 {
		t.Fatalf("interval/threshold = %d/%d, want 30/5", interval, threshold)
	}
}
