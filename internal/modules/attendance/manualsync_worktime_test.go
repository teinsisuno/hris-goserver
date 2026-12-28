package attendance

import (
	"testing"
	"time"
)

func wtTime(t *testing.T, s string) *time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		t.Fatalf("parse %s: %v", s, err)
	}
	return &v
}

func TestSelectWorktimeRule(t *testing.T) {
	cfg := worktimeConfig{Templates: map[string]map[string]string{
		"FIXED": {"P": "rule_1", "S": "rule_longshift", "M": "rule_x"},
	}}
	cases := []struct{ empType, family, want string }{
		{"FIXED", "P", "rule_1"},         // sel terisi
		{"FIXED", "S", "rule_longshift"}, // sel terisi
		{"FIXED", "M", "rule_2"},         // nilai tak dikenal
		{"FIXED", "L", "rule_2"},         // sel kosong
		{"FIXED", "", "rule_2"},          // keluarga kosong
		{"SHIFT", "P", "rule_2"},         // tipe tak ada
		{"fixed", "p", "rule_1"},         // case-insensitive
	}
	for _, tc := range cases {
		if got := selectWorktimeRule(cfg, tc.empType, tc.family); got != tc.want {
			t.Fatalf("selectWorktimeRule(%q,%q) = %q, want %q", tc.empType, tc.family, got, tc.want)
		}
	}
}

func TestComputeWorktime(t *testing.T) {
	const date = "2099-04-07" // Selasa (weekday)
	day := func(extra func(*worktimeInput)) worktimeInput {
		in := worktimeInput{
			Date:            date,
			CheckIn:         wtTime(t, date+" 08:00:00"),
			CheckOut:        wtTime(t, date+" 17:00:00"),
			ScheduleIn:      wtTime(t, date+" 08:00:00"),
			WorkHourMinutes: 480,
			EmployeeType:    "FIXED",
		}
		if extra != nil {
			extra(&in)
		}
		return in
	}

	tests := []struct {
		name         string
		in           worktimeInput
		cfg          worktimeConfig
		wantStatus   string
		wantHari     float64
		wantReview   string
		wantWaktu    int
		wantOvertime int
	}{
		{
			name: "leave ITM", in: worktimeInput{Date: date, LeaveCode: "itm"},
			wantStatus: "izin", wantHari: -1, wantReview: "lengkap",
		},
		{
			name: "leave IMT", in: worktimeInput{Date: date, LeaveCode: "IMT"},
			wantStatus: "izin", wantHari: 0, wantReview: "lengkap",
		},
		{
			name: "leave IPA", in: worktimeInput{Date: date, LeaveCode: "ipa"},
			wantStatus: "izin", wantHari: 0, wantReview: "lengkap",
		},
		{
			name: "leave SKT", in: worktimeInput{Date: date, LeaveCode: "skt"},
			wantStatus: "sakit", wantHari: 1, wantReview: "lengkap",
		},
		{
			name: "leave CT", in: worktimeInput{Date: date, LeaveCode: "ct"},
			wantStatus: "cuti", wantHari: 1, wantReview: "lengkap",
		},
		{
			name:       "non-SHIFT Minggu lengkap",
			in:         day(func(i *worktimeInput) { i.IsSunday = true }),
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 540, wantOvertime: 540,
		},
		{
			name:       "SHIFT Minggu non-holiday",
			in:         day(func(i *worktimeInput) { i.EmployeeType = "SHIFT"; i.IsSunday = true }),
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 540, wantOvertime: 60,
		},
		{
			name:       "SHIFT holiday",
			in:         day(func(i *worktimeInput) { i.EmployeeType = "SHIFT"; i.IsHoliday = true }),
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 540, wantOvertime: 540,
		},
		{
			name:       "hanya IN",
			in:         day(func(i *worktimeInput) { i.CheckOut = nil }),
			wantStatus: "off", wantHari: 0, wantReview: "perhatian",
		},
		{
			name:       "kosong hari kerja",
			in:         worktimeInput{Date: date},
			wantStatus: "absent", wantHari: -1, wantReview: "perhatian",
		},
		{
			name:       "kosong hari off",
			in:         worktimeInput{Date: date, IsDayoff: true},
			wantStatus: "off", wantHari: 0, wantReview: "lengkap",
		},
		{
			name:       "non-SHIFT Minggu kosong",
			in:         worktimeInput{Date: date, IsSunday: true},
			wantStatus: "off", wantHari: 0, wantReview: "lengkap",
		},
		{
			name:       "half day batas 240",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 12:00:00") }),
			cfg:        worktimeConfig{HalfDay: true},
			wantStatus: "hadir", wantHari: 0.5, wantReview: "under_hour", wantWaktu: 240, wantOvertime: 0,
		},
		{
			name:       "half day 239",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 11:59:00") }),
			cfg:        worktimeConfig{HalfDay: true},
			wantStatus: "hadir", wantHari: 0, wantReview: "under_hour", wantWaktu: 239, wantOvertime: 0,
		},
		{
			name:       "half day 480",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 16:00:00") }),
			cfg:        worktimeConfig{HalfDay: true},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 480, wantOvertime: 0,
		},
		{
			name:       "non half day 479",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 15:59:00") }),
			wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 479, wantOvertime: 0,
		},
		{
			name:       "over hour",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 23:01:00") }),
			wantStatus: "hadir", wantHari: 1, wantReview: "over_hour", wantWaktu: 901, wantOvertime: 421,
		},
		{
			name:       "under hour",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 15:50:00") }),
			wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 470, wantOvertime: 0,
		},
		{
			name: "toleransi under",
			in:   day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 15:50:00") }),
			cfg:  worktimeConfig{WorktimeTolerance: 15},
			// tolerance 15 lifts 470 to 485 for hari_kerja, but review still
			// compares the real 470 against 480.
			wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 470, wantOvertime: 0,
		},
		{
			name: "toleransi penuh",
			in:   day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 15:10:00") }),
			cfg:  worktimeConfig{WorktimeTolerance: 60, HalfDay: true},
			// 430 + 60 = 490 >= 480: full day, while review stays under_hour.
			wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 430, wantOvertime: 0,
		},
		{
			name: "toleransi setengah hari",
			in:   day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 11:50:00") }),
			cfg:  worktimeConfig{WorktimeTolerance: 20, HalfDay: true},
			// 230 < work_hour/2 (240): HK 0; toleransi lama tidak dipakai lagi.
			wantStatus: "hadir", wantHari: 0, wantReview: "under_hour", wantWaktu: 230, wantOvertime: 0,
		},
		{
			// NIP 3139, 2026-11-04: shift 08:00-17:00, pattern 9 jam (540),
			// scan masuk 07:51 (lebih awal), pulang manual 17:00.
			// Toleransi 10 menit tidak boleh membuat masuk lebih awal dihitung
			// terlambat, sehingga waktu_kerja harus tetap 540 (lengkap).
			name: "rule_1 masuk lebih awal dalam toleransi",
			in: day(func(i *worktimeInput) {
				i.CheckIn = wtTime(t, date+" 07:51:00")
				i.WorkHourMinutes = 540
				i.Family = "P"
			}),
			cfg: worktimeConfig{
				LateTolerance: 10,
				Templates:     map[string]map[string]string{"FIXED": {"P": "rule_1"}},
			},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 540, wantOvertime: 0,
		},
		{
			// Late beyond tolerance: only the excess (15 - 10 = 5) is deducted.
			name: "rule_1 terlambat melebihi toleransi",
			in: day(func(i *worktimeInput) {
				i.CheckIn = wtTime(t, date+" 08:15:00")
				i.WorkHourMinutes = 540
				i.Family = "P"
			}),
			cfg: worktimeConfig{
				LateTolerance: 10,
				Templates:     map[string]map[string]string{"FIXED": {"P": "rule_1"}},
			},
			wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 535, wantOvertime: 0,
		},
		{
			// Exactly at the tolerance boundary: no deduction.
			name: "rule_1 tepat di batas toleransi",
			in: day(func(i *worktimeInput) {
				i.CheckIn = wtTime(t, date+" 08:10:00")
				i.WorkHourMinutes = 540
				i.Family = "P"
			}),
			cfg: worktimeConfig{
				LateTolerance: 10,
				Templates:     map[string]map[string]string{"FIXED": {"P": "rule_1"}},
			},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 540, wantOvertime: 0,
		},
		{
			// rule_longshift: early arrival gives late 0, so overtime is not reduced.
			name: "rule_longshift masuk lebih awal",
			in: day(func(i *worktimeInput) {
				i.CheckIn = wtTime(t, date+" 07:51:00")
				i.EmployeeType = "LONGSHIFT"
				i.Family = "S"
			}),
			cfg: worktimeConfig{
				LateTolerance: 10,
				Templates:     map[string]map[string]string{"LONGSHIFT": {"S": "rule_longshift"}},
			},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 540, wantOvertime: 180,
		},
		{
			// rule_shift holiday: early arrival gives late 0, so overtime is not reduced.
			name: "rule_shift libur masuk lebih awal",
			in: day(func(i *worktimeInput) {
				i.CheckIn = wtTime(t, date+" 07:51:00")
				i.EmployeeType = "SHIFT"
				i.Family = "S"
				i.IsHoliday = true
			}),
			cfg: worktimeConfig{
				LateTolerance: 10,
				Templates:     map[string]map[string]string{"SHIFT": {"S": "rule_shift"}},
			},
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 540, wantOvertime: 480,
		},
		{
			// _nolate rules ignore late entirely; raw is check_out - check_in.
			name: "rule_longshift_nolate tidak memakai late",
			in: day(func(i *worktimeInput) {
				i.CheckIn = wtTime(t, date+" 07:51:00")
				i.EmployeeType = "LONGSHIFT"
				i.Family = "S"
			}),
			cfg: worktimeConfig{
				LateTolerance: 10,
				Templates:     map[string]map[string]string{"LONGSHIFT": {"S": "rule_longshift_nolate"}},
			},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 549, wantOvertime: 180,
		},
		{
			name: "rule_shift_nolate tidak memakai late",
			in: day(func(i *worktimeInput) {
				i.CheckIn = wtTime(t, date+" 07:51:00")
				i.EmployeeType = "SHIFT"
				i.Family = "S"
				i.IsHoliday = true
			}),
			cfg: worktimeConfig{
				LateTolerance: 10,
				Templates:     map[string]map[string]string{"SHIFT": {"S": "rule_shift_nolate"}},
			},
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 549, wantOvertime: 480,
		},
		{
			// rule_2 ignores late and uses check_out - check_in.
			name: "rule_2 tidak memakai late",
			in: day(func(i *worktimeInput) {
				i.CheckIn = wtTime(t, date+" 08:15:00")
				i.WorkHourMinutes = 540
				i.Family = "P"
			}),
			cfg: worktimeConfig{
				LateTolerance: 10,
				Templates:     map[string]map[string]string{"FIXED": {"P": "rule_2"}},
			},
			wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 525, wantOvertime: 0,
		},
		{
			// Overtime is rounded to 30-minute multiples with T=6:
			// 57 sits within 3 minutes of 60, so it rounds up.
			name:       "pembulatan overtime 57 ke 60",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 16:57:00") }),
			cfg:        worktimeConfig{RoundingTolerance: 6},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 537, wantOvertime: 60,
		},
		{
			// 54 is exactly 6 minutes below 60; the tolerance is exclusive,
			// so it rounds down to 30.
			name:       "pembulatan overtime 54 ke 30",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 16:54:00") }),
			cfg:        worktimeConfig{RoundingTolerance: 6},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 534, wantOvertime: 30,
		},
		{
			name:       "pembulatan overtime 55 ke 60",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 16:55:00") }),
			cfg:        worktimeConfig{RoundingTolerance: 6},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 535, wantOvertime: 60,
		},
		{
			name:       "pembulatan overtime 25 ke 30",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 16:25:00") }),
			cfg:        worktimeConfig{RoundingTolerance: 6},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 505, wantOvertime: 30,
		},
		{
			name:       "pembulatan overtime 24 ke 0",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 16:24:00") }),
			cfg:        worktimeConfig{RoundingTolerance: 6},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 504, wantOvertime: 0,
		},
		{
			name:       "toleransi pembulatan 0 tidak membulatkan",
			in:         day(func(i *worktimeInput) { i.CheckOut = wtTime(t, date+" 16:57:00") }),
			cfg:        worktimeConfig{},
			wantStatus: "hadir", wantHari: 1, wantReview: "lengkap", wantWaktu: 537, wantOvertime: 57,
		},
		{
			name:       "hadir 537 dari 540 tetap HK 1",
			in:         day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 16:57:00") }),
			wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 537, wantOvertime: 0,
		},
		{
			name:       "ambang bawah 269 dari 540 HK 0",
			in:         day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 12:29:00") }),
			wantStatus: "hadir", wantHari: 0, wantReview: "under_hour", wantWaktu: 269, wantOvertime: 0,
		},
		{
			name:       "ambang setengah 270 dari 540 HK 0.5",
			in:         day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 12:30:00") }),
			wantStatus: "hadir", wantHari: 0.5, wantReview: "under_hour", wantWaktu: 270, wantOvertime: 0,
		},
		{
			name:       "ambang atas 419 dari 540 HK 0.5",
			in:         day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 14:59:00") }),
			wantStatus: "hadir", wantHari: 0.5, wantReview: "under_hour", wantWaktu: 419, wantOvertime: 0,
		},
		{
			name:       "ambang atas 420 dari 540 HK 1",
			in:         day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 15:00:00") }),
			wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 420, wantOvertime: 0,
		},
		{
			name:       "Sabtu 179 dari 360 HK 0",
			in:         day(func(i *worktimeInput) { i.WorkHourMinutes = 360; i.CheckOut = wtTime(t, date+" 10:59:00") }),
			wantStatus: "hadir", wantHari: 0, wantReview: "under_hour", wantWaktu: 179, wantOvertime: 0,
		},
		{
			name:       "Sabtu 180 dari 360 HK 0.5",
			in:         day(func(i *worktimeInput) { i.WorkHourMinutes = 360; i.CheckOut = wtTime(t, date+" 11:00:00") }),
			wantStatus: "hadir", wantHari: 0.5, wantReview: "under_hour", wantWaktu: 180, wantOvertime: 0,
		},
		{
			name:       "Sabtu 240 dari 360 HK 1",
			in:         day(func(i *worktimeInput) { i.WorkHourMinutes = 360; i.CheckOut = wtTime(t, date+" 12:00:00") }),
			wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 240, wantOvertime: 0,
		},
		{
			name:       "dayoff dengan scan",
			in:         day(func(i *worktimeInput) { i.IsDayoff = true }),
			wantStatus: "off", wantHari: 0, wantReview: "perhatian", wantWaktu: 0, wantOvertime: 0,
		},
		{
			name:       "non-SHIFT Minggu hanya satu scan",
			in:         day(func(i *worktimeInput) { i.IsSunday = true; i.CheckOut = nil }),
			wantStatus: "off", wantHari: 0, wantReview: "perhatian",
		},
		{
			name:       "SHIFT holiday tanpa scan",
			in:         worktimeInput{Date: date, EmployeeType: "SHIFT", IsHoliday: true},
			wantStatus: "absent", wantHari: -1, wantReview: "perhatian",
		},
		{
			name:       "leave ITM ada scan",
			in:         day(func(i *worktimeInput) { i.LeaveCode = "ITM" }),
			wantStatus: "izin", wantHari: -1, wantReview: "lengkap",
		},
		{
			name:       "non-SHIFT Minggu ada scan lembur",
			in:         day(func(i *worktimeInput) { i.IsSunday = true }),
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 540, wantOvertime: 540,
		},
		{
			// Semua jam hari Minggu/libur dihitung lembur: durasi di bawah jam
			// kerja standar tetap lengkap, bukan under_hour, dan seluruh jamnya
			// menjadi overtime/LM.
			name: "Minggu scan kurang jam tetap lengkap",
			in: day(func(i *worktimeInput) {
				i.IsSunday = true
				i.CheckOut = wtTime(t, date+" 10:00:00")
			}),
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 120, wantOvertime: 120,
		},
		{
			name: "Minggu scan lebih dari 15 jam tetap lengkap",
			in: day(func(i *worktimeInput) {
				i.IsSunday = true
				i.CheckIn = wtTime(t, date+" 06:00:00")
				i.CheckOut = wtTime(t, date+" 22:30:00")
			}),
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 990, wantOvertime: 990,
		},
		{
			// rule_longshift di hari Minggu tanpa batas 480-late: seluruh jam
			// scan (check_out − check_in) dihitung lembur.
			name: "rule_longshift Minggu tanpa batas 480",
			in: day(func(i *worktimeInput) {
				i.IsSunday = true
				i.EmployeeType = "LONGSHIFT"
				i.Family = "S"
				i.CheckIn = wtTime(t, date+" 06:00:00")
				i.CheckOut = wtTime(t, date+" 22:30:00")
				i.ScheduleIn = wtTime(t, date+" 06:00:00")
			}),
			cfg: worktimeConfig{
				Templates: map[string]map[string]string{"LONGSHIFT": {"S": "rule_longshift"}},
			},
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 990, wantOvertime: 990,
		},
		{
			name: "rule_longshift_nolate Minggu tanpa batas 480 + pembulatan",
			in: day(func(i *worktimeInput) {
				i.IsSunday = true
				i.EmployeeType = "LONGSHIFT"
				i.Family = "S"
				i.CheckIn = wtTime(t, date+" 06:28:00")
				i.CheckOut = wtTime(t, date+" 22:30:00")
			}),
			cfg: worktimeConfig{
				RoundingTolerance: 6,
				Templates:         map[string]map[string]string{"LONGSHIFT": {"S": "rule_longshift_nolate"}},
			},
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 962, wantOvertime: 960,
		},
		{
			name: "rule_longshift holiday tetap dibatasi 480",
			in: day(func(i *worktimeInput) {
				i.IsHoliday = true
				i.EmployeeType = "LONGSHIFT"
				i.Family = "S"
				i.CheckIn = wtTime(t, date+" 06:00:00")
				i.CheckOut = wtTime(t, date+" 22:30:00")
				i.ScheduleIn = wtTime(t, date+" 06:00:00")
			}),
			cfg: worktimeConfig{
				Templates: map[string]map[string]string{"LONGSHIFT": {"S": "rule_longshift"}},
			},
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 990, wantOvertime: 480,
		},
		{
			name: "SHIFT holiday scan kurang jam tetap lengkap",
			in: day(func(i *worktimeInput) {
				i.EmployeeType = "SHIFT"
				i.IsHoliday = true
				i.CheckOut = wtTime(t, date+" 10:00:00")
			}),
			wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 120, wantOvertime: 120,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := computeWorktime(tc.in, tc.cfg)
			if got.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got.Status, tc.wantStatus)
			}
			if got.HariKerja != tc.wantHari {
				t.Fatalf("hari_kerja = %v, want %v", got.HariKerja, tc.wantHari)
			}
			if got.ReviewStatus != tc.wantReview {
				t.Fatalf("review = %q, want %q", got.ReviewStatus, tc.wantReview)
			}
			if got.WaktuKerja != tc.wantWaktu {
				t.Fatalf("waktu_kerja = %d, want %d", got.WaktuKerja, tc.wantWaktu)
			}
			if got.Overtime != tc.wantOvertime {
				t.Fatalf("overtime = %d, want %d", got.Overtime, tc.wantOvertime)
			}
		})
	}
}

func TestWorktimeConfigRounding(t *testing.T) {
	if got := worktimeConfigFromPage(map[string]any{"rounding_tolerance_minutes": 6}).RoundingTolerance; got != 6 {
		t.Fatalf("rounding = %d, want 6", got)
	}
	if got := toInt(defaultsFor("manual-sync")["rounding_tolerance_minutes"]); got != 6 {
		t.Fatalf("default rounding = %d, want 6", got)
	}
}

func TestWorktimeRules(t *testing.T) {
	const date = "2099-04-07"
	schedule := wtTime(t, date+" 08:00:00")

	t.Run("lateMinutes", func(t *testing.T) {
		if got := lateMinutes(wtTime(t, date+" 08:10:00"), schedule, 0); got != 10 {
			t.Fatalf("late = %d, want 10", got)
		}
		if got := lateMinutes(wtTime(t, date+" 07:55:00"), schedule, 0); got != 0 {
			t.Fatalf("early late = %d, want 0", got)
		}
		if got := lateMinutes(wtTime(t, date+" 08:10:00"), nil, 0); got != 0 {
			t.Fatalf("nil schedule late = %d, want 0", got)
		}
		if got := lateMinutes(wtTime(t, date+" 08:10:00"), schedule, 15); got != 0 {
			// Tolerance is a grace period after schedule_in.
			t.Fatalf("tolerant late = %d, want 0", got)
		}
		if got := lateMinutes(wtTime(t, date+" 08:25:00"), schedule, 15); got != 10 {
			// Only the excess beyond the grace period counts.
			t.Fatalf("late beyond tolerance = %d, want 10", got)
		}
		if got := lateMinutes(wtTime(t, date+" 07:51:00"), schedule, 10); got != 0 {
			// Early arrival is never late.
			t.Fatalf("early within tolerance = %d, want 0", got)
		}
		if got := lateMinutes(wtTime(t, date+" 08:10:00"), schedule, 10); got != 0 {
			// Exactly at the tolerance boundary still deducts nothing.
			t.Fatalf("boundary late = %d, want 0", got)
		}
		if got := lateMinutes(wtTime(t, date+" 08:15:00"), schedule, 10); got != 5 {
			// Beyond tolerance only the excess is deducted.
			t.Fatalf("excess late = %d, want 5", got)
		}
	})

	t.Run("rawWorkMinutes", func(t *testing.T) {
		in := wtTime(t, date+" 08:10:00")
		out := wtTime(t, date+" 17:00:00")
		if got := rawWorkMinutes("rule_1", in, out, schedule, 10); got != 530 {
			t.Fatalf("rule_1 raw = %d, want 530", got)
		}
		if got := rawWorkMinutes("rule_2", in, out, schedule, 10); got != 530 {
			t.Fatalf("rule_2 raw = %d, want 530", got)
		}
		eight := wtTime(t, date+" 08:00:00")
		if got := rawWorkMinutes("rule_1", eight, out, nil, 0); got != 540 {
			t.Fatalf("rule_1 no schedule raw = %d, want 540", got)
		}
		if got := rawWorkMinutes("rule_1", nil, out, schedule, 0); got != 0 {
			t.Fatalf("missing in raw = %d, want 0", got)
		}
		if got := rawWorkMinutes("rule_2", out, in, schedule, 0); got != 0 {
			t.Fatalf("out before in raw = %d, want 0", got)
		}
	})

	t.Run("overtimeMinutes", func(t *testing.T) {
		cases := []struct {
			rule string
			raw  int
			work int
			late int
			scan int
			day  worktimeDayKind
			want int
		}{
			{"rule_1", 530, 480, 0, 0, worktimeWeekday, 50},
			{"rule_1", 530, 480, 0, 0, worktimeSaturday, 50},
			{"rule_1", 530, 480, 0, 0, worktimeSunday, 50},
			{"rule_1", 530, 480, 0, 0, worktimeHoliday, 50},
			{"rule_2", 530, 480, 0, 0, worktimeWeekday, 50},
			{"rule_longshift", 0, 480, 0, 600, worktimeWeekday, 180},
			{"rule_longshift", 0, 480, 0, 600, worktimeSaturday, 300},
			{"rule_longshift", 0, 480, 0, 600, worktimeSunday, 600},
			{"rule_longshift", 0, 480, 0, 600, worktimeHoliday, 480},
			{"rule_longshift", 0, 480, 20, 600, worktimeWeekday, 160},
			{"rule_longshift", 0, 480, 20, 600, worktimeSaturday, 280},
			{"rule_longshift", 0, 480, 20, 600, worktimeSunday, 600},
			{"rule_longshift", 0, 480, 20, 600, worktimeHoliday, 460},
			{"rule_longshift_nolate", 0, 480, 20, 600, worktimeWeekday, 180},
			{"rule_longshift_nolate", 0, 480, 20, 600, worktimeSaturday, 300},
			{"rule_longshift_nolate", 0, 480, 20, 600, worktimeSunday, 600},
			{"rule_shift", 0, 480, 0, 600, worktimeWeekday, 0},
			{"rule_shift", 0, 480, 0, 600, worktimeSaturday, 120},
			{"rule_shift", 0, 480, 0, 600, worktimeSunday, 0},
			{"rule_shift", 0, 480, 0, 600, worktimeHoliday, 480},
			{"rule_shift", 0, 480, 20, 600, worktimeHoliday, 460},
			{"rule_shift_nolate", 0, 480, 20, 600, worktimeWeekday, 0},
			{"rule_shift_nolate", 0, 480, 20, 600, worktimeSaturday, 120},
			{"rule_shift_nolate", 0, 480, 20, 600, worktimeSunday, 0},
			{"rule_shift_nolate", 0, 480, 20, 600, worktimeHoliday, 480},
		}
		for _, tc := range cases {
			if got := overtimeMinutes(tc.rule, tc.raw, tc.work, tc.late, tc.scan, tc.day); got != tc.want {
				t.Fatalf("%s raw=%d late=%d day=%d = %d, want %d",
					tc.rule, tc.raw, tc.late, tc.day, got, tc.want)
			}
		}
	})
}
