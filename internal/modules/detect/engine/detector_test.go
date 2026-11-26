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

func TestDetectEmployeeDropsBufferSessions(t *testing.T) {
	d := New(DefaultConfig())
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	emp := EmployeeTaps{EmpID: 1, EmpCode: "E1", Taps: taps(day.AddDate(0, 0, 1).Add(8*time.Hour), day.AddDate(0, 0, 1).Add(17*time.Hour))}
	got := d.DetectEmployee(emp, Profile{}, day, day)
	if len(got.Sessions) != 0 || got.BufferDropped != 1 {
		t.Fatalf("sessions=%d buffer=%d", len(got.Sessions), got.BufferDropped)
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
