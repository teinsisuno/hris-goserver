package laporan

import "testing"

func TestAbsensiStaffKet(t *testing.T) {
	holidays := map[string]bool{"2026-10-14": true}
	cases := []struct {
		name, code, date string
		want             string
	}{
		{"workday DUA jadi UM", "DUA", "2026-10-12", "UM"},
		{"sabtu Half jadi DUA", "Half", "2026-10-10", "DUA"},
		{"sabtu FULL jadi FULL", "FULL", "2026-10-10", "FULL"},
		{"minggu Half jadi 1/2 HK", "Half", "2026-10-11", "1/2 HK"},
		{"minggu FULL jadi L", "FULL", "2026-10-11", "L"},
		{"hari libur kerja Half jadi 1/2 HK", "Half", "2026-10-14", "1/2 HK"},
		{"hari libur kerja FULL jadi L", "FULL", "2026-10-14", "L"},
		{"kode kosong", "", "2026-10-12", ""},
	}
	for _, tc := range cases {
		if got := absensiStaffKet(tc.code, tc.date, holidays); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAbsensiStaffKeterangan(t *testing.T) {
	cases := map[string]string{
		"skt":   "SAKIT",
		"sakit": "SAKIT",
		"ct":    "CUTI",
		"cuti":  "CUTI",
		"itm":   "IZIN",
		"izin":  "IZIN",
		"hadir": "",
		"off":   "",
		"":      "",
	}
	for status, want := range cases {
		if got := absensiStaffKeterangan(status); got != want {
			t.Errorf("status %q: got %q, want %q", status, got, want)
		}
	}
}

func TestAbsensiStaffDateRange(t *testing.T) {
	got := absensiStaffDateRange("2026-09-25", "2026-10-24")
	if len(got) != 30 {
		t.Fatalf("jumlah tanggal = %d, want 30", len(got))
	}
	if got[0] != "2026-09-25" || got[len(got)-1] != "2026-10-24" {
		t.Errorf("rentang = %s..%s", got[0], got[len(got)-1])
	}
	if len(absensiStaffDateRange("2026-10-24", "2026-09-25")) != 0 {
		t.Error("rentang terbalik seharusnya kosong")
	}
}

func TestAbsensiStaffDurationHM(t *testing.T) {
	cases := map[int]string{0: "00:00", 60: "01:00", 677: "11:17", 491: "08:11", -5: "00:00"}
	for minutes, want := range cases {
		if got := absensiStaffDurationHM(minutes); got != want {
			t.Errorf("%d menit: got %q, want %q", minutes, got, want)
		}
	}
}

func TestNormalizeStaffGroupCodes(t *testing.T) {
	got := normalizeStaffGroupCodes([]string{" POLA-OS ", "", "POLA-OSP", "POLA-OS"})
	if len(got) != 2 || got[0] != "POLA-OS" || got[1] != "POLA-OSP" {
		t.Fatalf("normalize = %#v, want [POLA-OS POLA-OSP]", got)
	}
	if got := normalizeStaffGroupCodes(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil input = %#v, want empty non-nil", got)
	}
}

func TestRekapAbsensiStaffUangMakan(t *testing.T) {
	cases := []struct {
		name         string
		base, revisi float64
		want         float64
	}{
		{"tanpa revisi", 150000, 0, 150000},
		{"ditambah revisi", 150000, 25000, 175000},
		{"revisi negatif", 150000, -10000, 140000},
		{"dibulatkan 2 desimal", 1000.005, 0, 1000.01},
	}
	for _, tc := range cases {
		if got := rekapAbsensiStaffUangMakan(tc.base, tc.revisi); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAbsensiStaffBucketLabel(t *testing.T) {
	cases := map[string]string{
		"ALLIN":    "ALL IN",
		"KASHIFT":  "KEPALA SHIFT",
		"KABAG":    "KABAG",
		"PIMPINAN": "PIMPINAN",
	}
	for bucket, want := range cases {
		if got := absensiStaffBucketLabel(bucket); got != want {
			t.Errorf("bucket %q: got %q, want %q", bucket, got, want)
		}
	}
}
