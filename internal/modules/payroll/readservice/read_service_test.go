package readservice

import (
	"encoding/json"
	"testing"
)

func TestResolveComponentValuesSupportsNominalKonektorPersentaseAndTenure(t *testing.T) {
	defs := []componentDef{
		{ID: 1, Code: "GAJI_POKOK", Template: "konektor", Konfigurasi: json.RawMessage(`{"kolom":"gaji_pokok"}`)},
		{ID: 2, Code: "TUNJANGAN", Template: "nominal", Konfigurasi: json.RawMessage(`{"nominal":500000}`)},
		{ID: 3, Code: "TUNJANGAN_LAIN", Template: "persentase", Konfigurasi: json.RawMessage(`{"persen":10,"dasar":[1]}`)},
		{ID: 4, Code: "TUNJANGAN_MASA_KERJA", Template: "hitungan", Konfigurasi: json.RawMessage(`{"child":"masa_kerja_bertingkat","tingkat":[{"min_tahun":0,"nominal":100000},{"min_tahun":3,"nominal":250000}]}`)},
	}
	record := map[string]float64{"gaji_pokok": 5_000_000}
	values, err := resolveComponentValues(defs, record, 4, true)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if values["GAJI_POKOK"] != 5_000_000 {
		t.Errorf("GAJI_POKOK = %v", values["GAJI_POKOK"])
	}
	if values["TUNJANGAN"] != 500_000 {
		t.Errorf("TUNJANGAN = %v", values["TUNJANGAN"])
	}
	if values["TUNJANGAN_LAIN"] != 500_000 {
		t.Errorf("TUNJANGAN_LAIN = %v", values["TUNJANGAN_LAIN"])
	}
	if values["TUNJANGAN_MASA_KERJA"] != 250_000 {
		t.Errorf("TUNJANGAN_MASA_KERJA = %v", values["TUNJANGAN_MASA_KERJA"])
	}
}

func TestResolveComponentValuesRejectsUnsupportedTemplate(t *testing.T) {
	defs := []componentDef{
		{ID: 1, Code: "TARIF_JAM", Template: "hitungan", Konfigurasi: json.RawMessage(`{"child":"tarif_per_jam"}`)},
	}
	if _, err := resolveComponentValues(defs, map[string]float64{}, 0, false); err == nil {
		t.Fatal("expected unsupported template error")
	}
}

func TestPayrollAmountsMapsComponentsToPayRecordColumns(t *testing.T) {
	values := map[string]float64{
		"GAJI_POKOK":           5_000_000,
		"PREMI":                300_000,
		"INSENTIF":             200_000,
		"TUNJANGAN":            400_000,
		"TUNJANGAN_LAIN":       100_000,
		"EXTRA_1":              50_000,
		"TUNJANGAN_MASA_KERJA": 250_000,
		"POTONGAN_TELAT":       75_000,
	}
	types := map[string]ComponentMeta{"POTONGAN_TELAT": {Type: "deduction"}}
	amounts := PayrollAmounts(values, types)
	if amounts.GajiPokok != 5_000_000 {
		t.Errorf("GajiPokok = %v", amounts.GajiPokok)
	}
	if amounts.Premi != 300_000 {
		t.Errorf("Premi = %v, want 300000 (tanpa insentif)", amounts.Premi)
	}
	if amounts.Insentif != 200_000 {
		t.Errorf("Insentif = %v, want 200000", amounts.Insentif)
	}
	if amounts.Tunjangan != 550_000 {
		t.Errorf("Tunjangan = %v", amounts.Tunjangan)
	}
	if amounts.TJMasaKerja != 250_000 {
		t.Errorf("TJMasaKerja = %v", amounts.TJMasaKerja)
	}
	if amounts.PotonganLain != 75_000 {
		t.Errorf("PotonganLain = %v", amounts.PotonganLain)
	}
}

func TestSalaryCutoffUsesPeriodEnd(t *testing.T) {
	cases := []struct {
		name string
		p    *Period
		want string
	}{
		{"periode normal", &Period{StartDate: "2026-11-25", EndDate: "2026-12-24"}, "2026-12-24"},
		{"periode split januari", &Period{StartDate: "2026-12-25", EndDate: "2027-01-24"}, "2027-01-24"},
		{"end kosong fallback start", &Period{StartDate: "2026-12-25"}, "2026-12-25"},
		{"nil", nil, ""},
	}
	for _, tc := range cases {
		if got := salaryCutoff(tc.p); got != tc.want {
			t.Errorf("%s: salaryCutoff = %q, want %q", tc.name, got, tc.want)
		}
	}
}
