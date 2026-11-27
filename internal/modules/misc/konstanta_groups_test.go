package misc

import (
	"strings"
	"testing"
)

func TestKonstantaGroupsRegistry(t *testing.T) {
	want := []string{
		"employment_status", "termination_type", "payroll_cycle",
		"contract_type", "contract_status", "change_reason", "salary_change_type",
	}
	if len(konstantaGroups) != len(want) {
		t.Fatalf("grup = %d", len(konstantaGroups))
	}
	for i, key := range want {
		g := findKonstantaGroup(key)
		if g == nil || g.Key != key {
			t.Errorf("grup %s tidak ditemukan", key)
		}
		if len(konstantaGroups[i].Usage) == 0 {
			t.Errorf("%s tidak punya peta pemakaian", key)
		}
	}
	if findKonstantaGroup("shift_external_code") != nil {
		t.Error("shift_external_code tidak boleh ada di registry")
	}
	if findKonstantaGroup("nope") != nil {
		t.Error("grup tak dikenal harus nil")
	}
}

func TestValidKonstantaKode(t *testing.T) {
	for _, ok := range []string{"permanent", "contract_end", "PKWT-1", "a_b"} {
		if !validKonstantaKode(ok) {
			t.Errorf("%q harus valid", ok)
		}
	}
	for _, bad := range []string{"", "a b", "a.b", "x/y", strings.Repeat("a", 51)} {
		if validKonstantaKode(bad) {
			t.Errorf("%q harus ditolak", bad)
		}
	}
}

func TestValidateKonstantaInput(t *testing.T) {
	urutan := func(v int64) *int64 { return &v }
	str := func(v string) *string { return &v }
	base := func() *konstantaInput {
		return &konstantaInput{Kode: "new_code", Label: "Nama", Urutan: urutan(10)}
	}
	if errs := validateKonstantaInput(base()); len(errs) != 0 {
		t.Errorf("valid = %v", errs)
	}
	bad := base()
	bad.Label = strings.Repeat("x", 101)
	if errs := validateKonstantaInput(bad); errs["label"] == nil {
		t.Error("label 101 harus ditolak")
	}
	bad = base()
	bad.Urutan = urutan(10000)
	if errs := validateKonstantaInput(bad); errs["urutan"] == nil {
		t.Error("urutan 10000 harus ditolak")
	}
	bad = base()
	bad.Warna = str("pink")
	if errs := validateKonstantaInput(bad); errs["warna"] == nil {
		t.Error("warna pink harus ditolak")
	}
}
