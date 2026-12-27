package reports

import "testing"

func TestPeriodGroupFromSnapshot(t *testing.T) {
	raw := []byte(`[
		{"label":"MANAJEMEN GAJI","code":"ALL IN","name":"ALL IN"},
		{"label":"base_group_karyawan","code":"JAKARTA","name":"GROUP JAKARTA"}
	]`)

	code, name := periodGroupFromSnapshot(raw, "base_group_karyawan")
	if code != "JAKARTA" || name != "GROUP JAKARTA" {
		t.Fatalf("snapshot = (%q, %q), want (JAKARTA, GROUP JAKARTA)", code, name)
	}
	if code, _ := periodGroupFromSnapshot(raw, "label lain"); code != "" {
		t.Errorf("label tak dikenal = %q, want kosong", code)
	}
	if code, _ := periodGroupFromSnapshot(nil, "base_group_karyawan"); code != "" {
		t.Errorf("snapshot kosong = %q, want kosong", code)
	}
	if code, _ := periodGroupFromSnapshot([]byte("bukan json"), "base_group_karyawan"); code != "" {
		t.Errorf("snapshot rusak = %q, want kosong", code)
	}
}
