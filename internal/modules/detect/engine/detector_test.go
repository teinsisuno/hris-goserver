package engine

import (
	"reflect"
	"testing"
	"time"
)

func taps(times ...time.Time) []RawTap {
	out := make([]RawTap, 0, len(times))
	for i, at := range times {
		out = append(out, RawTap{LogID: int64(i + 1), EmpID: 1, EmpCode: "E1", ScanAt: at})
	}
	return out
}

func TestDetectEmployeeScenarios(t *testing.T) {
	d := New(DefaultConfig())
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	at := func(h, m int, addDays int) time.Time {
		return day.AddDate(0, 0, addDays).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	cases := []struct {
		name       string
		taps       []RawTap
		wantStatus []SessionStatus
	}{
		{"normal", taps(at(8, 0, 0), at(17, 0, 0)), []SessionStatus{StatusNormalPair}},
		{"overnight", taps(at(22, 0, 0), at(6, 0, 1)), []SessionStatus{StatusNormalPair}},
		{"double", taps(at(7, 0, 0), at(15, 0, 0), at(23, 0, 0), at(7, 0, 1)), []SessionStatus{StatusNormalPair, StatusNormalPair}},
		{"early", taps(at(6, 0, 0), at(14, 0, 0)), []SessionStatus{StatusNormalPair}},
		{"late", taps(at(9, 0, 0), at(18, 0, 0)), []SessionStatus{StatusNormalPair}},
		{"overnight plus single", taps(at(23, 0, 0), at(7, 0, 1), at(15, 0, 2)), []SessionStatus{StatusNormalPair, StatusSingleUnknown}},
		{"single in", taps(at(8, 0, 0)), []SessionStatus{StatusSingleUnknown}},
		{"single out", taps(at(17, 0, 0)), []SessionStatus{StatusSingleUnknown}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := d.DetectEmployee(EmployeeTaps{EmpID: 1, EmpCode: "E1", Taps: c.taps}, Profile{}, day, day.AddDate(0, 0, 2))
			if len(got.Sessions) != len(c.wantStatus) {
				t.Fatalf("sessions = %+v", got.Sessions)
			}
			for i := range c.wantStatus {
				if got.Sessions[i].Status != c.wantStatus[i] {
					t.Fatalf("session %d = %s, want %s", i, got.Sessions[i].Status, c.wantStatus[i])
				}
			}
		})
	}
}

func TestDetectEmployeeIsDeterministic(t *testing.T) {
	d := New(DefaultConfig())
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	emp := EmployeeTaps{EmpID: 1, EmpCode: "E1", Taps: taps(day.Add(8*time.Hour), day.Add(17*time.Hour))}
	a := d.DetectEmployee(emp, Profile{}, day, day.AddDate(0, 0, 1))
	b := d.DetectEmployee(emp, Profile{}, day, day.AddDate(0, 0, 1))
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("not deterministic")
	}
}

// Setiap Session harus membawa identitas karyawannya: store memakai
// Session.EmpID sebagai kolom employee_id pada unique key
// (run_id, employee_id, work_date, seq). Bila kosong, semua sesi masuk
// sebagai employee_id 0 dan run gagal dengan duplicate entry.
func TestDetectEmployeeStampsEmployeeIdentity(t *testing.T) {
	d := New(DefaultConfig())
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	emp := EmployeeTaps{EmpID: 42, EmpCode: "E42", Taps: []RawTap{
		{LogID: 1, EmpID: 42, EmpCode: "E42", ScanAt: day.Add(8 * time.Hour)},
		{LogID: 2, EmpID: 42, EmpCode: "E42", ScanAt: day.Add(17 * time.Hour)},
	}}
	got := d.DetectEmployee(emp, Profile{}, day, day)
	if len(got.Sessions) != 1 {
		t.Fatalf("sessions = %+v", got.Sessions)
	}
	if got.Sessions[0].EmpID != 42 || got.Sessions[0].EmpCode != "E42" {
		t.Fatalf("session identity = (%d, %q), want (42, \"E42\")",
			got.Sessions[0].EmpID, got.Sessions[0].EmpCode)
	}
}

func TestDetectEmployeeDropsBufferSessions(t *testing.T) {
	d := New(DefaultConfig())
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	emp := EmployeeTaps{EmpID: 1, EmpCode: "E1", Taps: taps(day.AddDate(0, 0, 1).Add(8*time.Hour), day.AddDate(0, 0, 1).Add(17*time.Hour))}
	got := d.DetectEmployee(emp, Profile{}, day, day)
	if len(got.Sessions) != 0 || got.BufferDropped != 1 {
		t.Fatalf("sessions=%d buffer=%d", len(got.Sessions), got.BufferDropped)
	}
}

// Kasus lapangan NIP 3009 (WAHYUDDIN), 28–30 Sep 2026: setiap hari tap pagi
// ~08:00 dan tap pulang 17:00–21:00. Pada 29 Sep ada tap susulan 20:56, hanya
// 16 menit setelah tap 20:40. Engine memasangkan tap susulan itu dengan tap
// pagi berikutnya sehingga muncul sesi "20:56–08:00" dan 29 Sep punya dua sesi
// beruntun dengan jeda 16 menit — mustahil dalam satu hari kerja.
func TestDetectDoesNotPairRescanWithNextMorning(t *testing.T) {
	d := New(DefaultConfig())
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, 9, day, hour, minute, 0, 0, time.Local)
	}
	raw := []RawTap{
		{LogID: 1, EmpID: 4, EmpCode: "E4", ScanAt: at(28, 8, 10)},
		{LogID: 2, EmpID: 4, EmpCode: "E4", ScanAt: at(28, 19, 46)},
		{LogID: 3, EmpID: 4, EmpCode: "E4", ScanAt: at(28, 19, 52)},
		{LogID: 4, EmpID: 4, EmpCode: "E4", ScanAt: at(29, 8, 9)},
		{LogID: 5, EmpID: 4, EmpCode: "E4", ScanAt: at(29, 20, 40)},
		{LogID: 6, EmpID: 4, EmpCode: "E4", ScanAt: at(29, 20, 56)},
		{LogID: 7, EmpID: 4, EmpCode: "E4", ScanAt: at(30, 8, 0)},
		{LogID: 8, EmpID: 4, EmpCode: "E4", ScanAt: at(30, 20, 26)},
	}
	// Profil populasi seperti yang tersimpan pada run 31 (tiga shift).
	profile := Profile{
		Samples: 1095, FromPopulation: true,
		InModes: []Mode{
			{CenterMinutes: 410, SpreadMinutes: 60, Samples: 672},
			{CenterMinutes: 860, SpreadMinutes: 60, Samples: 317},
			{CenterMinutes: 1200, SpreadMinutes: 60, Samples: 102},
		},
		OutModes: []Mode{
			{CenterMinutes: 260, SpreadMinutes: 60, Samples: 97},
			{CenterMinutes: 900, SpreadMinutes: 60, Samples: 622},
			{CenterMinutes: 1360, SpreadMinutes: 60, Samples: 316},
		},
		DurationMedian: 485, DurationStdDev: 29, DurationSamples: 1095,
	}
	got := d.DetectEmployee(EmployeeTaps{EmpID: 4, EmpCode: "E4", Taps: raw}, profile,
		time.Date(2026, 9, 25, 0, 0, 0, 0, time.Local),
		time.Date(2026, 10, 25, 0, 0, 0, 0, time.Local))

	sep29 := time.Date(2026, 9, 29, 0, 0, 0, 0, time.Local)
	var count int
	for _, s := range got.Sessions {
		if s.InTime != nil && s.OutTime != nil && s.InTime.Hour() >= 19 && s.OutTime.Hour() < 12 {
			t.Fatalf("sesi mustahil %s: in %s out %s",
				s.WorkDate.Format("2006-01-02"),
				s.InTime.Format("15:04"), s.OutTime.Format("15:04"))
		}
		if s.WorkDate.Equal(sep29) {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("sesi 29 Sep = %d, want 1 (sesi pagi)", count)
	}
}

// Shift pabrik 12 jam (08:00–20:00) harus bisa menjadi sampel profil. Sebelum
// diperbaiki, skor geometri menilai durasi terhadap asumsi 8 jam sehingga
// pasangan 12 jam selalu ditolak dan karyawan jatuh ke profil populasi.
func TestBootstrapLearnsTwelveHourShift(t *testing.T) {
	d := New(DefaultConfig())
	start := time.Date(2026, 8, 20, 0, 0, 0, 0, time.Local)
	var raw []RawTap
	for i := 0; i < 10; i++ {
		day := start.AddDate(0, 0, i)
		raw = append(raw,
			RawTap{LogID: int64(i*2 + 1), EmpID: 7, EmpCode: "E7", ScanAt: day.Add(8 * time.Hour)},
			RawTap{LogID: int64(i*2 + 2), EmpID: 7, EmpCode: "E7", ScanAt: day.Add(20 * time.Hour)})
	}
	p, ok := d.BootstrapProfile(EmployeeTaps{EmpID: 7, EmpCode: "E7", Taps: raw},
		time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local))
	if !ok || p.Samples == 0 {
		t.Fatalf("profil 12 jam tidak terbentuk: ok=%v samples=%d", ok, p.Samples)
	}
	if p.DurationMedian < 660 || p.DurationMedian > 780 {
		t.Fatalf("durasi median = %.0f menit, want ~720", p.DurationMedian)
	}
}

func TestHintFromShifts(t *testing.T) {
	day := HintFromShifts([]ShiftWindow{{StartMinutes: 480, EndMinutes: 1260}})
	if !day.DayOnly || day.NightOnly {
		t.Fatalf("shift siang = %+v", day)
	}
	night := HintFromShifts([]ShiftWindow{{StartMinutes: 1140, EndMinutes: 330, Overnight: true}})
	if !night.NightOnly || night.DayOnly {
		t.Fatalf("shift malam = %+v", night)
	}
	mixed := HintFromShifts([]ShiftWindow{
		{StartMinutes: 480, EndMinutes: 1260},
		{StartMinutes: 1140, EndMinutes: 330, Overnight: true},
	})
	if mixed.DayOnly || mixed.NightOnly {
		t.Fatalf("pola campuran = %+v", mixed)
	}
	off := HintFromShifts([]ShiftWindow{{StartMinutes: 0, EndMinutes: 0}})
	if off.DayOnly || off.NightOnly || len(off.Shifts) != 0 {
		t.Fatalf("shift libur = %+v", off)
	}
}

// Pola kerja siang (mis. OFFICE STAFF 08:00–21:00) harus mencegah pasangan
// sore→pagi. Tanpa hint ini, rentang 13–23 Okt menghasilkan rantai OVERNIGHT
// yang bertentangan dengan pola karyawan.
func TestDayOnlyShiftHintKeepsDayPairing(t *testing.T) {
	d := New(DefaultConfig())
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, 10, day, hour, minute, 0, 0, time.Local)
	}
	raw := []RawTap{
		{LogID: 1, EmpID: 4, EmpCode: "E4", ScanAt: at(13, 8, 7)},
		{LogID: 2, EmpID: 4, EmpCode: "E4", ScanAt: at(13, 21, 13)},
		{LogID: 3, EmpID: 4, EmpCode: "E4", ScanAt: at(14, 8, 1)},
		{LogID: 4, EmpID: 4, EmpCode: "E4", ScanAt: at(15, 8, 16)},
		{LogID: 5, EmpID: 4, EmpCode: "E4", ScanAt: at(15, 17, 2)},
		{LogID: 6, EmpID: 4, EmpCode: "E4", ScanAt: at(16, 20, 8)},
		{LogID: 7, EmpID: 4, EmpCode: "E4", ScanAt: at(17, 8, 8)},
		{LogID: 8, EmpID: 4, EmpCode: "E4", ScanAt: at(17, 20, 39)},
		{LogID: 9, EmpID: 4, EmpCode: "E4", ScanAt: at(18, 8, 30)},
		{LogID: 10, EmpID: 4, EmpCode: "E4", ScanAt: at(18, 14, 48)},
		{LogID: 11, EmpID: 4, EmpCode: "E4", ScanAt: at(19, 8, 4)},
		{LogID: 12, EmpID: 4, EmpCode: "E4", ScanAt: at(19, 19, 22)},
		{LogID: 13, EmpID: 4, EmpCode: "E4", ScanAt: at(20, 8, 3)},
		{LogID: 14, EmpID: 4, EmpCode: "E4", ScanAt: at(20, 20, 49)},
		{LogID: 15, EmpID: 4, EmpCode: "E4", ScanAt: at(21, 8, 3)},
		{LogID: 16, EmpID: 4, EmpCode: "E4", ScanAt: at(21, 19, 49)},
		{LogID: 17, EmpID: 4, EmpCode: "E4", ScanAt: at(22, 8, 8)},
		{LogID: 18, EmpID: 4, EmpCode: "E4", ScanAt: at(23, 8, 2)},
		{LogID: 19, EmpID: 4, EmpCode: "E4", ScanAt: at(23, 20, 40)},
	}
	profile := Profile{
		Samples: 1095, FromPopulation: true,
		InModes:        []Mode{{CenterMinutes: 410, SpreadMinutes: 60, Samples: 672}},
		OutModes:       []Mode{{CenterMinutes: 900, SpreadMinutes: 60, Samples: 622}},
		DurationMedian: 485, DurationStdDev: 29, DurationSamples: 1095,
	}
	emp := EmployeeTaps{EmpID: 4, EmpCode: "E4", Taps: raw,
		ShiftHint: ShiftHint{DayOnly: true, Shifts: []ShiftWindow{{StartMinutes: 480, EndMinutes: 1260}}}}
	got := d.DetectEmployee(emp, profile,
		time.Date(2026, 10, 12, 0, 0, 0, 0, time.Local),
		time.Date(2026, 10, 25, 0, 0, 0, 0, time.Local))

	for _, s := range got.Sessions {
		if s.InTime != nil && s.OutTime != nil && s.OutTime.After(*s.InTime) &&
			!dateOnly(*s.OutTime).Equal(dateOnly(*s.InTime)) {
			t.Fatalf("sesi overnight %s: %s -> %s",
				s.WorkDate.Format("2006-01-02"), s.InTime.Format("15:04"), s.OutTime.Format("15:04"))
		}
	}
	want := time.Date(2026, 10, 19, 0, 0, 0, 0, time.Local)
	found := false
	for _, s := range got.Sessions {
		if s.WorkDate.Equal(want) && s.InTime != nil && s.OutTime != nil &&
			s.InTime.Format("15:04") == "08:04" && s.OutTime.Format("15:04") == "19:22" {
			found = true
		}
	}
	if !found {
		t.Fatalf("sesi 19 Okt 08:04–19:22 tidak terbentuk: %+v", got.Sessions)
	}
}

func TestBootstrapProfileFromHistory(t *testing.T) {
	d := New(DefaultConfig())
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local)
	var raw []RawTap
	for i := 0; i < 10; i++ {
		day := start.AddDate(0, 0, i)
		raw = append(raw, RawTap{LogID: int64(i*2 + 1), EmpID: 1, ScanAt: day.Add(8 * time.Hour)}, RawTap{LogID: int64(i*2 + 2), EmpID: 1, ScanAt: day.Add(17 * time.Hour)})
	}
	p, ok := d.BootstrapProfile(EmployeeTaps{EmpID: 1, EmpCode: "E1", Taps: raw}, time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local))
	if !ok || p.Samples != 10 {
		t.Fatalf("ok=%v profile=%+v", ok, p)
	}
}
