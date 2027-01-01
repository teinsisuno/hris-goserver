package supervisor

import "testing"

func TestParseGroupComponentCodes(t *testing.T) {
	raw := `[{"code":"G1","name":"Grup 1","master_id":7},{"code":"G2","label":"POLA"}]`
	codes := parseGroupComponentCodes(raw)
	if len(codes) != 2 || codes[0] != "G1" || codes[1] != "G2" {
		t.Fatalf("codes = %v", codes)
	}
	if empty := parseGroupComponentCodes(""); len(empty) != 0 {
		t.Fatalf("empty = %v", empty)
	}
}

func TestValidateGroupCodes(t *testing.T) {
	allowed := map[string]bool{"G1": true, "G2": true}
	if err := validateGroupCodes([]string{"G1", "G2"}, allowed); err != nil {
		t.Fatalf("kode valid ditolak: %v", err)
	}
	if err := validateGroupCodes([]string{"G1", "NOPE"}, allowed); err == nil {
		t.Fatal("kode tidak dikenal harus ditolak")
	}
	if err := validateGroupCodes(nil, allowed); err == nil {
		t.Fatal("daftar kosong harus ditolak")
	}
}
