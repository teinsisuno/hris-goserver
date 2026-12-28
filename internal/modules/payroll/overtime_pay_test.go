package payroll

import "testing"

func TestOvertimeRowIsLembur(t *testing.T) {
	cases := []struct {
		name string
		komp string
		want bool
	}{
		{"ulembur_general", `{"template":"ulembur_general","status":"hadir"}`, true},
		{"ulembur_spesifik", `{"template":"ulembur_spesifik"}`, true},
		{"umakan_general", `{"template":"umakan_general"}`, false},
		{"umakan_teknisi", `{"template":"umakan_teknisi"}`, false},
		{"tidak_dihitung", `{"template":"tidak_dihitung"}`, false},
		{"legacy overtime helper", `{"helper":"overtime_minutes"}`, true},
		{"legacy sd helper", `{"helper":"overtime_sunday_only"}`, true},
		{"legacy meal helper", `{"helper":"meal_position_allin"}`, false},
		{"no template no helper", `{"status":"hadir"}`, false},
		{"empty", ``, false},
		{"malformed", `{bad`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := overtimeRowIsLembur([]byte(tc.komp)); got != tc.want {
				t.Errorf("overtimeRowIsLembur(%s) = %v, want %v", tc.komp, got, tc.want)
			}
		})
	}
}
