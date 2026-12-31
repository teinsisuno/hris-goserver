package supervisor

import "testing"

func TestDetectScanColumns(t *testing.T) {
	pin, date, scans, err := detectScanColumns([]string{"PIN", "NIP", "Nama", "Tanggal", "Scan 1", "Scan 2", "Scan 3", "Scan 4"})
	if err != nil {
		t.Fatal(err)
	}
	if pin != 0 || date != 3 || len(scans) != 4 || scans[0] != 4 {
		t.Fatalf("pin=%d date=%d scans=%v", pin, date, scans)
	}
	if _, _, _, err := detectScanColumns([]string{"Foo", "Bar"}); err == nil {
		t.Fatal("header tanpa PIN/TANGGAL harus error")
	}
}

func TestNormalizeScanFormatAggregatesScans(t *testing.T) {
	rows := [][]string{
		{"PIN", "NIP", "Nama", "Tanggal", "Scan 1", "Scan 2", "Scan 3", "Scan 4"},
		{"1001", "1001", "Budi", "01-02-2027", "07:55:10", "16:05:00", "", ""},
		{"1001", "1001", "Budi", "02-02-2027", "08:00:00", "", "", ""},
		{"", "", "", "", "", "", "", ""},
	}
	punches := normalizeScanFormat(rows)
	if len(punches) != 3 {
		t.Fatalf("punches = %d, want 3 (%+v)", len(punches), punches)
	}
	if punches[0].Pin != "1001" || punches[0].Date != "2027-02-01" || punches[0].Time != "07:55" {
		t.Fatalf("punch[0] = %+v", punches[0])
	}
}
