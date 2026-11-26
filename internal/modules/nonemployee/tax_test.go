package nonemployee

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func stubTer(category string, gross float64) float64 {
	if category == "B" {
		return 5
	}
	return 1
}

func TestComputeTaxBukanPegawai50PersenPasal17(t *testing.T) {
	res := computeTax(nil, taxInput{Gross: 10_000_000, Method: methodBukanPegawai}, nil, nil)
	if !near(res.DPP, 5_000_000) {
		t.Fatalf("DPP = %v, ingin 5000000", res.DPP)
	}
	if !near(res.PPh, 250_000) {
		t.Fatalf("PPh = %v, ingin 250000", res.PPh)
	}
	if !near(res.TaxRate, 5) {
		t.Fatalf("TaxRate = %v, ingin 5", res.TaxRate)
	}
	if !near(res.Deducted, 250_000) {
		t.Fatalf("Deducted = %v, ingin 250000", res.Deducted)
	}
}

func TestComputeTaxBukanPegawaiLapisanPasal17(t *testing.T) {
	// DPP 100 juta: 60 juta × 5% + 40 juta × 15% = 3 juta + 6 juta.
	res := computeTax(nil, taxInput{Gross: 200_000_000, Method: methodBukanPegawai}, nil, nil)
	if !near(res.DPP, 100_000_000) {
		t.Fatalf("DPP = %v", res.DPP)
	}
	if !near(res.PPh, 9_000_000) {
		t.Fatalf("PPh = %v, ingin 9000000", res.PPh)
	}
}

func TestComputeTaxTerBulananPakaiKategoriPtkp(t *testing.T) {
	res := computeTax(nil, taxInput{Gross: 10_000_000, Method: methodTerBulanan, Ptkp: "K/1"}, stubTer, nil)
	if res.TERCategory != "B" {
		t.Fatalf("kategori = %q, ingin B", res.TERCategory)
	}
	if !near(res.PPh, 500_000) {
		t.Fatalf("PPh = %v, ingin 500000", res.PPh)
	}
	if !near(res.DPP, 10_000_000) {
		t.Fatalf("DPP = %v, ingin 100 persen bruto", res.DPP)
	}
}

func TestComputeTaxTerBulananPtkpKosongKategoriA(t *testing.T) {
	res := computeTax(nil, taxInput{Gross: 10_000_000, Method: methodTerBulanan}, stubTer, nil)
	if res.TERCategory != "A" {
		t.Fatalf("kategori = %q, ingin A", res.TERCategory)
	}
	if !near(res.PPh, 100_000) {
		t.Fatalf("PPh = %v, ingin 100000 (tarif stub 1%%)", res.PPh)
	}
}

func TestComputeTaxTerHarianDiBawahBatas(t *testing.T) {
	res := computeTax(nil, taxInput{Gross: 3_000_000, Method: methodTerHarian, HariKerja: 10}, nil, nil)
	if !near(res.PPh, 0) {
		t.Fatalf("PPh = %v, ingin 0", res.PPh)
	}
	if !near(res.TaxRate, 0) {
		t.Fatalf("TaxRate = %v, ingin 0", res.TaxRate)
	}
}

func TestComputeTaxTerHarianKenaLapisan(t *testing.T) {
	// 10 juta / 10 hari = 1 juta/hari → 0,5% → 5.000/hari → 50.000.
	res := computeTax(nil, taxInput{Gross: 10_000_000, Method: methodTerHarian, HariKerja: 10}, nil, nil)
	if !near(res.PPh, 50_000) {
		t.Fatalf("PPh = %v, ingin 50000", res.PPh)
	}
	if !near(res.TaxRate, 0.5) {
		t.Fatalf("TaxRate = %v, ingin 0.5", res.TaxRate)
	}
}

func TestComputeTaxNonNpwpDikalikan(t *testing.T) {
	cfg := &taxConfig{NonNpwpPenalty: true, NonNpwpMultiplier: 1.2}
	res := computeTax(cfg, taxInput{Gross: 20_000_000, Method: methodBukanPegawai}, nil, nil)
	if !near(res.PPh, 600_000) {
		t.Fatalf("PPh = %v, ingin 600000", res.PPh)
	}
}

func TestComputeTaxNonNpwpDilewatiBilaPunyaNpwp(t *testing.T) {
	cfg := &taxConfig{NonNpwpPenalty: true, NonNpwpMultiplier: 1.2}
	res := computeTax(cfg, taxInput{Gross: 20_000_000, Method: methodBukanPegawai, HasNpwp: true}, nil, nil)
	if !near(res.PPh, 500_000) {
		t.Fatalf("PPh = %v, ingin 500000", res.PPh)
	}
}

func TestComputeTaxNonNpwpPakaiMultiplierDefault(t *testing.T) {
	cfg := &taxConfig{NonNpwpPenalty: true}
	res := computeTax(cfg, taxInput{Gross: 20_000_000, Method: methodBukanPegawai}, nil, nil)
	if !near(res.PPh, 600_000) {
		t.Fatalf("PPh = %v, ingin 600000 (multiplier default 1,2)", res.PPh)
	}
}

func TestComputeTaxBebasPajak(t *testing.T) {
	res := computeTax(nil, taxInput{Gross: 2_000_000, Method: methodBebas}, stubTer, nil)
	if !near(res.PPh, 0) || !near(res.Deducted, 0) {
		t.Fatalf("PPh/Deducted = %v/%v, ingin 0/0", res.PPh, res.Deducted)
	}
	if !near(res.DPP, 2_000_000) {
		t.Fatalf("DPP = %v, ingin 2000000", res.DPP)
	}
}

func TestComputeTaxDTPTidakDipotong(t *testing.T) {
	res := computeTax(nil, taxInput{Gross: 15_000_000, Method: methodTerBulanan, Ptkp: "K/1", IsDTP: true}, stubTer, nil)
	if !near(res.PPh, 750_000) {
		t.Fatalf("PPh = %v, ingin 750000", res.PPh)
	}
	if !near(res.Deducted, 0) {
		t.Fatalf("Deducted = %v, ingin 0", res.Deducted)
	}
	if !res.IsDTP {
		t.Fatal("IsDTP harus true")
	}
}

func TestComputeTaxBrutoNolTidakBagiNol(t *testing.T) {
	res := computeTax(nil, taxInput{Gross: 0, Method: methodBukanPegawai}, nil, nil)
	if !near(res.PPh, 0) || !near(res.TaxRate, 0) || math.IsNaN(res.TaxRate) {
		t.Fatalf("PPh/TaxRate = %v/%v, ingin 0/0", res.PPh, res.TaxRate)
	}
}

func TestComputeTaxTerHarianTanpaHariKerja(t *testing.T) {
	res := computeTax(nil, taxInput{Gross: 10_000_000, Method: methodTerHarian}, nil, nil)
	if !near(res.PPh, 0) || !near(res.DPP, 10_000_000) {
		t.Fatalf("PPh/DPP = %v/%v, ingin 0/10000000", res.PPh, res.DPP)
	}
}

func TestPasal17Brackets(t *testing.T) {
	cases := []struct {
		pkp  float64
		want float64
	}{
		{0, 0},
		{60_000_000, 3_000_000},
		{250_000_000, 31_500_000},      // 3 jt + 190 jt × 15%
		{500_000_000, 94_000_000},      // + 250 jt × 25%
		{5_000_000_000, 1_444_000_000}, // + 4,5 M × 30%
	}
	for _, c := range cases {
		if got := pasal17Fallback(c.pkp); !near(got, c.want) {
			t.Fatalf("pasal17Fallback(%v) = %v, ingin %v", c.pkp, got, c.want)
		}
	}
}

func TestTerHarianRate(t *testing.T) {
	cases := map[float64]float64{
		450_000: 0, 450_001: 0.5, 2_500_000: 0.5, 2_500_001: 1, 10_000: 0,
	}
	for daily, want := range cases {
		if got := terHarianRate(daily); got != want {
			t.Fatalf("terHarianRate(%v) = %v, ingin %v", daily, got, want)
		}
	}
}

func TestTerCategoryFor(t *testing.T) {
	cases := map[string]string{
		"TK/0": "A", "TK/1": "A", "K/0": "A", "": "A",
		"TK/2": "B", "TK/3": "B", "K/1": "B", "K/2": "B",
		"K/3": "C",
	}
	for ptkp, want := range cases {
		if got := terCategoryFor(ptkp); got != want {
			t.Fatalf("terCategoryFor(%q) = %q, ingin %q", ptkp, got, want)
		}
	}
}
