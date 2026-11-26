package nonemployee

import (
	"testing"

	"hris/internal/core"
)

func testHandler() *handler { return &handler{deps: &core.Deps{}} }

func TestValidateMasterRequiresNameAndCategory(t *testing.T) {
	h := testHandler()
	v, _ := h.validateMaster(map[string]any{}, nil)
	if len(v["name"]) == 0 {
		t.Fatal("name wajib menghasilkan error")
	}
	if len(v["category"]) == 0 {
		t.Fatal("category wajib menghasilkan error")
	}
}

func TestValidateMasterRejectsUnknownCategory(t *testing.T) {
	h := testHandler()
	v, _ := h.validateMaster(map[string]any{"name": "X", "category": "vendor"}, nil)
	if len(v["category"]) == 0 {
		t.Fatal("kategori tak dikenal harus ditolak")
	}
}

func TestValidateMasterDefaultsInternToTerBulanan(t *testing.T) {
	h := testHandler()
	v, data := h.validateMaster(map[string]any{"name": "Ani", "category": "intern"}, nil)
	if !v.empty() {
		t.Fatalf("tidak boleh ada error: %v", v)
	}
	if data["calc_method"] != methodTerBulanan {
		t.Fatalf("calc_method = %v, ingin %s", data["calc_method"], methodTerBulanan)
	}
}

func TestValidateMasterRejectsMethodNotAllowedForCategory(t *testing.T) {
	h := testHandler()
	v, _ := h.validateMaster(map[string]any{
		"name": "Ani", "category": "intern", "calc_method": "bukan_pegawai",
	}, nil)
	if len(v["calc_method"]) == 0 {
		t.Fatal("intern + bukan_pegawai harus ditolak")
	}
}

func TestValidateMasterAllowsFreelanceBukanPegawai(t *testing.T) {
	h := testHandler()
	v, data := h.validateMaster(map[string]any{
		"name": "Budi", "category": "freelance", "calc_method": "bukan_pegawai",
	}, nil)
	if !v.empty() {
		t.Fatalf("tidak boleh ada error: %v", v)
	}
	if data["calc_method"] != methodBukanPegawai {
		t.Fatalf("calc_method = %v", data["calc_method"])
	}
}

func TestValidateMasterNikLength(t *testing.T) {
	h := testHandler()
	v, _ := h.validateMaster(map[string]any{
		"name": "Budi", "category": "freelance", "nik": "321016101179010",
	}, nil)
	if len(v["nik"]) == 0 {
		t.Fatal("NIK 15 digit harus ditolak")
	}
}

func TestValidateMasterNpwpRequiredWhenFlagged(t *testing.T) {
	h := testHandler()
	v, _ := h.validateMaster(map[string]any{
		"name": "Budi", "category": "freelance", "has_npwp": true,
	}, nil)
	if len(v["npwp"]) == 0 {
		t.Fatal("has_npwp true tanpa npwp harus ditolak")
	}
}

func TestValidateMasterNpwpImpliesHasNpwp(t *testing.T) {
	h := testHandler()
	v, data := h.validateMaster(map[string]any{
		"name": "Budi", "category": "freelance", "npwp": "0123456789012345",
	}, nil)
	if !v.empty() {
		t.Fatalf("tidak boleh ada error: %v", v)
	}
	if data["has_npwp"] != true {
		t.Fatalf("has_npwp = %v, ingin true", data["has_npwp"])
	}
}

func TestValidateMasterRejectsUnknownPtkp(t *testing.T) {
	h := testHandler()
	v, _ := h.validateMaster(map[string]any{
		"name": "Budi", "category": "komisaris", "ptkp_status": "K/9",
	}, nil)
	if len(v["ptkp_status"]) == 0 {
		t.Fatal("PTKP K/9 harus ditolak")
	}
}

func TestValidateMasterContractEndBeforeStart(t *testing.T) {
	h := testHandler()
	v, _ := h.validateMaster(map[string]any{
		"name": "Ani", "category": "intern",
		"contract_start": "2026-06-01", "contract_end": "2026-05-01",
	}, nil)
	if len(v["contract_end"]) == 0 {
		t.Fatal("tanggal selesai sebelum mulai harus ditolak")
	}
}

func TestValidateMasterRejectsBadEmail(t *testing.T) {
	h := testHandler()
	v, _ := h.validateMaster(map[string]any{
		"name": "Budi", "category": "freelance", "email": "budi",
	}, nil)
	if len(v["email"]) == 0 {
		t.Fatal("email tanpa @ harus ditolak")
	}
}

func TestMethodAllowedMatrix(t *testing.T) {
	cases := []struct {
		category, method string
		want             bool
	}{
		{"freelance", "bukan_pegawai", true},
		{"freelance", "ter_bulanan", false},
		{"intern", "ter_bulanan", true},
		{"intern", "ter_harian", true},
		{"intern", "bebas", true},
		{"intern", "bukan_pegawai", false},
		{"komisaris", "ter_bulanan", true},
		{"komisaris", "bebas", false},
	}
	for _, c := range cases {
		if got := methodAllowed(c.category, c.method); got != c.want {
			t.Fatalf("methodAllowed(%s,%s) = %v, ingin %v", c.category, c.method, got, c.want)
		}
	}
}
