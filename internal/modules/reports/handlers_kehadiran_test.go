package reports

import "testing"

func TestMapAttendanceStatusSakitDanCuti(t *testing.T) {
	cases := []struct {
		status    string
		isHoliday bool
		want      string
	}{
		{"sakit", false, "S"},
		{"sakit", true, "S"},
		{"skt", false, "S"},
		{"SAKIT", false, "S"},
		{"cuti", false, "C"},
		{"CUTI", false, "C"},
		{"ct", false, "C"},
		{"izin", false, "I"},
		{"hadir", false, "H"},
		{"hadir", true, "L"},
	}
	for _, tc := range cases {
		if got := mapAttendanceStatus(tc.status, tc.isHoliday); got != tc.want {
			t.Errorf("mapAttendanceStatus(%q, %v) = %q, want %q", tc.status, tc.isHoliday, got, tc.want)
		}
	}
}
