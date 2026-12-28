package attendance

import (
	"math"
	"testing"
)

func checkMoneyResult(t *testing.T, name string, got, want moneyResult) {
	t.Helper()
	if got.UMCode != want.UMCode {
		t.Errorf("%s: UMCode = %q, want %q", name, got.UMCode, want.UMCode)
	}
	if math.Abs(got.Nominal-want.Nominal) > 1e-9 {
		t.Errorf("%s: Nominal = %v, want %v", name, got.Nominal, want.Nominal)
	}
	if math.Abs(got.LemburHours-want.LemburHours) > 1e-9 {
		t.Errorf("%s: LemburHours = %v, want %v", name, got.LemburHours, want.LemburHours)
	}
}

// TestComputeDayMoney covers the template dispatch and the core money formulas
// from the brief. Ulebur templates use the raw count/hours, not multiplied minutes.
func TestComputeDayMoney(t *testing.T) {
	const (
		gajiPokok   = 3_460_000
		tunjangan   = 100_000
		tjMasaKerja = 50_000
		generalRate = float64(gajiPokok+tunjangan+tjMasaKerja) / 173
	)

	cases := []struct {
		name string
		in   moneyInput
		want moneyResult
	}{
		{
			name: "ulembur_general overtime column 120 minutes",
			in: moneyInput{
				Template:      "ulembur_general",
				OvertimeCount: 120,
				GajiPokok:     gajiPokok,
				Tunjangan:     tunjangan,
				TJMasakerja:   tjMasaKerja,
				Day:           dayWorkday,
			},
			want: moneyResult{Nominal: 2 * generalRate, LemburHours: 2},
		},
		{
			name: "ulembur_general falls back to LM count on Sunday",
			in: moneyInput{
				Template:    "ulembur_general",
				LMCount:     120,
				GajiPokok:   gajiPokok,
				Tunjangan:   tunjangan,
				TJMasakerja: tjMasaKerja,
				Day:         daySunday,
			},
			want: moneyResult{Nominal: 2 * generalRate, LemburHours: 2},
		},
		{
			name: "ulembur_general overtime count wins when both present",
			in: moneyInput{
				Template:      "ulembur_general",
				OvertimeCount: 120,
				LMCount:       60,
				GajiPokok:     gajiPokok,
				Tunjangan:     tunjangan,
				TJMasakerja:   tjMasaKerja,
				Day:           daySunday,
			},
			want: moneyResult{Nominal: 2 * generalRate, LemburHours: 2},
		},
		{
			name: "ulembur_general short shift keeps fractional rupiah",
			in: moneyInput{
				Template:      "ulembur_general",
				OvertimeCount: 60,
				GajiPokok:     gajiPokok,
				Tunjangan:     tunjangan,
				TJMasakerja:   tjMasaKerja,
				Day:           daySaturday,
			},
			want: moneyResult{Nominal: generalRate, LemburHours: 1},
		},
		{
			name: "ulembur_spesifik uses gaji pokok only",
			in: moneyInput{
				Template:      "ulembur_spesifik",
				OvertimeCount: 120,
				GajiPokok:     gajiPokok,
				Tunjangan:     tunjangan,
				TJMasakerja:   tjMasaKerja,
				Day:           dayWorkday,
			},
			want: moneyResult{Nominal: 40_000, LemburHours: 2},
		},
		{
			name: "ulembur_spesifik LM count on holiday",
			in: moneyInput{
				Template:  "ulembur_spesifik",
				LMCount:   90,
				GajiPokok: gajiPokok,
				Day:       dayHoliday,
			},
			want: moneyResult{Nominal: 30_000, LemburHours: 1.5},
		},
		{
			name: "ulembur_general zero count is zero",
			in: moneyInput{
				Template:  "ulembur_general",
				GajiPokok: gajiPokok,
				Day:       dayWorkday,
			},
			want: moneyResult{},
		},
		{
			name: "tidak_dihitung always zero",
			in: moneyInput{
				Template:      "tidak_dihitung",
				OvertimeCount: 120,
				LMCount:       120,
				GajiPokok:     gajiPokok,
				Rates:         ratesFixture(),
				Day:           dayWorkday,
			},
			want: moneyResult{},
		},
		{
			name: "unknown template is zero",
			in: moneyInput{
				Template:      "something_else",
				OvertimeCount: 120,
				GajiPokok:     gajiPokok,
				Day:           dayWorkday,
			},
			want: moneyResult{},
		},
		{
			name: "empty template is zero",
			in: moneyInput{
				Template:      "",
				OvertimeCount: 120,
				GajiPokok:     gajiPokok,
				Day:           dayWorkday,
			},
			want: moneyResult{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkMoneyResult(t, tc.name, computeDayMoney(tc.in), tc.want)
		})
	}
}

// TestUlemburTemplatesUseHours pins the hours/count semantics: ulembur money is
// based on raw count minutes / 60, independent of the multiplied engine result.
func TestUlemburTemplatesUseHours(t *testing.T) {
	base := moneyInput{
		GajiPokok:   1_730_000,
		Tunjangan:   173_000,
		TJMasakerja: 17_300,
	}

	cases := []struct {
		name string
		in   moneyInput
		want moneyResult
	}{
		{
			name: "general workday overtime count",
			in: func() moneyInput {
				in := base
				in.Template = "ulembur_general"
				in.OvertimeCount = 90
				in.Day = dayWorkday
				return in
			}(),
			want: moneyResult{Nominal: 16_650, LemburHours: 1.5},
		},
		{
			name: "general Sunday uses LM count",
			in: func() moneyInput {
				in := base
				in.Template = "ulembur_general"
				in.OvertimeCount = 0
				in.LMCount = 180
				in.Day = daySunday
				return in
			}(),
			want: moneyResult{Nominal: 33_300, LemburHours: 3},
		},
		{
			name: "specific uses gaji/173 only",
			in: func() moneyInput {
				in := base
				in.Template = "ulembur_spesifik"
				in.OvertimeCount = 30
				in.Tunjangan = 9_999_999
				in.TJMasakerja = 9_999_999
				in.Day = daySaturday
				return in
			}(),
			want: moneyResult{Nominal: 5_000, LemburHours: 0.5},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkMoneyResult(t, tc.name, computeDayMoney(tc.in), tc.want)
		})
	}
}

// TestApplyLemburCeil100 pins the employee-level upah lembur rounding: the
// total is rounded up to the next 100 rupiah like Payroll, and the adjustment
// is carried by the last day.
func TestApplyLemburCeil100(t *testing.T) {
	rate := 2_596_368.0 / 173 // gaji pokok + tunjangan masa kerja
	mk := func(hours float64) *hitungUangRow {
		return &hitungUangRow{Nominal: hours * rate}
	}
	rows := make([]*hitungUangRow, 0, 20)
	for i := 0; i < 19; i++ {
		rows = append(rows, mk(3.5))
	}
	rows = append(rows, mk(14))
	applyLemburCeil100(rows)

	total := 0.0
	for _, row := range rows {
		total += row.Nominal
	}
	if !moneyClose(total, 1_208_200) {
		t.Errorf("total = %v, want 1,208,200", total)
	}
	// The delta lands on the last positive day only.
	if !moneyClose(rows[19].Nominal, 210_110.71+(1_208_200-1_208_136.63)) {
		t.Errorf("last row = %v, want adjusted last day", rows[19].Nominal)
	}
	if !moneyClose(rows[0].Nominal, 52_527.68) {
		t.Errorf("first row = %v, want 52527.68", rows[0].Nominal)
	}

	single := []*hitungUangRow{{Nominal: 31_300.58}}
	applyLemburCeil100(single)
	if !moneyClose(single[0].Nominal, 31_400) {
		t.Errorf("single row = %v, want 31400", single[0].Nominal)
	}

	empty := []*hitungUangRow{}
	applyLemburCeil100(empty) // must not panic
}

func ratesFixture() map[string]float64 {
	return map[string]float64{
		"weekday":     25_000,
		"sabtu_dua":   50_000,
		"sabtu_full":  100_000,
		"minggu_half": 120_000,
		"minggu_full": 240_000,
	}
}

// TestUmakanGeneralThresholds covers every threshold boundary; an off-by-one in
// any comparison shows up here.
func TestUmakanGeneralThresholds(t *testing.T) {
	cases := []struct {
		name    string
		minutes int
		lm      int
		day     timeDayKind
		want    moneyResult
	}{
		// Workday: < 120 zero, >= 120 DUA/weekday.
		{"workday 119", 119, 0, dayWorkday, moneyResult{LemburHours: 119.0 / 60}},
		{"workday 120", 120, 0, dayWorkday, moneyResult{UMCode: "DUA", Nominal: 25_000, LemburHours: 2}},
		{"workday 121", 121, 0, dayWorkday, moneyResult{UMCode: "DUA", Nominal: 25_000, LemburHours: 121.0 / 60}},

		// Saturday: < 120 zero; 120-239 Half/sabtu_dua; >= 240 FULL/sabtu_full.
		{"saturday 119", 119, 0, daySaturday, moneyResult{LemburHours: 119.0 / 60}},
		{"saturday 120", 120, 0, daySaturday, moneyResult{UMCode: "Half", Nominal: 50_000, LemburHours: 2}},
		{"saturday 239", 239, 0, daySaturday, moneyResult{UMCode: "Half", Nominal: 50_000, LemburHours: 239.0 / 60}},
		{"saturday 240", 240, 0, daySaturday, moneyResult{UMCode: "FULL", Nominal: 100_000, LemburHours: 4}},
		{"saturday 241", 241, 0, daySaturday, moneyResult{UMCode: "FULL", Nominal: 100_000, LemburHours: 241.0 / 60}},

		// Sunday: < 240 zero; 240-479 Half/minggu_half; >= 480 FULL/minggu_full.
		{"sunday 239", 0, 239, daySunday, moneyResult{LemburHours: 239.0 / 60}},
		{"sunday 240", 0, 240, daySunday, moneyResult{UMCode: "Half", Nominal: 120_000, LemburHours: 4}},
		{"sunday 479", 0, 479, daySunday, moneyResult{UMCode: "Half", Nominal: 120_000, LemburHours: 479.0 / 60}},
		{"sunday 480", 0, 480, daySunday, moneyResult{UMCode: "FULL", Nominal: 240_000, LemburHours: 8}},

		// Holiday behaves like Sunday and uses the LM column, not overtime.
		{"holiday 479 ignores overtime", 999, 479, dayHoliday, moneyResult{UMCode: "Half", Nominal: 120_000, LemburHours: 479.0 / 60}},
		{"holiday 480", 0, 480, dayHoliday, moneyResult{UMCode: "FULL", Nominal: 240_000, LemburHours: 8}},

		// Saturday ignores the LM column; workday ignores it too.
		{"saturday ignores lm", 120, 999, daySaturday, moneyResult{UMCode: "Half", Nominal: 50_000, LemburHours: 2}},
		{"workday ignores lm", 120, 999, dayWorkday, moneyResult{UMCode: "DUA", Nominal: 25_000, LemburHours: 2}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := computeDayMoney(moneyInput{
				Template:        "umakan_general",
				OvertimeMinutes: tc.minutes,
				LMMinutes:       tc.lm,
				Rates:           ratesFixture(),
				Day:             tc.day,
			})
			checkMoneyResult(t, tc.name, got, tc.want)
		})
	}

	t.Run("missing rate key yields zero nominal", func(t *testing.T) {
		got := computeDayMoney(moneyInput{
			Template:        "umakan_general",
			OvertimeMinutes: 120,
			Rates:           map[string]float64{},
			Day:             dayWorkday,
		})
		checkMoneyResult(t, "missing rate", got, moneyResult{UMCode: "DUA", Nominal: 0, LemburHours: 2})
	})
}

// TestUmakanTeknisi covers technician rates, including rounding and the
// zero-minute guards for the per-day formulas.
func TestUmakanTeknisi(t *testing.T) {
	technicianRates := map[string]float64{
		"work_day": 50_000,
		"sabtu":    100_000,
		"minggu":   200_000,
	}

	cases := []struct {
		name    string
		minutes int
		lm      int
		day     timeDayKind
		want    moneyResult
	}{
		{"workday 60 nominal zero but hours reported", 60, 0, dayWorkday, moneyResult{LemburHours: 1}},
		{"workday 119 zero nominal", 119, 0, dayWorkday, moneyResult{LemburHours: 119.0 / 60}},
		{"workday 120 DUA", 120, 0, dayWorkday, moneyResult{UMCode: "DUA", Nominal: 50_000, LemburHours: 2}},
		{"workday 121 DUA", 121, 0, dayWorkday, moneyResult{UMCode: "DUA", Nominal: 50_000, LemburHours: 121.0 / 60}},

		{"saturday zero", 0, 0, daySaturday, moneyResult{}},
		{"saturday 420", 420, 0, daySaturday, moneyResult{Nominal: 100_000, LemburHours: 7}},
		{"saturday 210", 210, 0, daySaturday, moneyResult{Nominal: 50_000, LemburHours: 3.5}},
		{"saturday 200 rounds", 200, 0, daySaturday, moneyResult{Nominal: 47_619, LemburHours: 200.0 / 60}},

		{"sunday zero", 0, 0, daySunday, moneyResult{}},
		{"sunday 840", 0, 840, daySunday, moneyResult{Nominal: 400_000, LemburHours: 14}},
		{"sunday ignores overtime", 999, 840, daySunday, moneyResult{Nominal: 400_000, LemburHours: 14}},
		{"holiday 420", 0, 420, dayHoliday, moneyResult{Nominal: 200_000, LemburHours: 7}},
		{"sunday ignores overtime when lm zero", 420, 0, daySunday, moneyResult{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := computeDayMoney(moneyInput{
				Template:        "umakan_teknisi",
				OvertimeMinutes: tc.minutes,
				LMMinutes:       tc.lm,
				TechnicianRates: technicianRates,
				Day:             tc.day,
			})
			checkMoneyResult(t, tc.name, got, tc.want)
		})
	}
}
