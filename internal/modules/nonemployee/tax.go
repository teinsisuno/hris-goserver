package nonemployee

import "math"

// taxConfig adalah potongan konfigurasi PPh yang dibutuhkan modul ini.
// Nilainya dibaca dari tabel konfigurasi PPh yang sudah ada (read-only).
type taxConfig struct {
	ID                int64
	NonNpwpPenalty    bool
	NonNpwpMultiplier float64
	NikAsNpwp         bool
	CalculationMethod string
	PphMethod         string
}

// taxInput adalah bahan mentah satu baris penghasilan.
type taxInput struct {
	Gross     float64
	Method    string
	Ptkp      string
	HasNpwp   bool
	HariKerja int
	IsDTP     bool
}

// taxResult adalah hasil hitung yang disimpan apa adanya ke baris penghasilan.
type taxResult struct {
	Method      string
	DPPercent   float64
	DPP         float64
	TERCategory string
	TaxRate     float64
	PPh         float64
	Deducted    float64
	IsDTP       bool
}

// Pembaca tarif disuntikkan supaya mesin pajak bisa diuji tanpa database.
// ter menerima kategori TER (A/B/C) dan bruto bulanan, mengembalikan tarif
// dalam persen (0,5 berarti 0,5%).
type terLookup func(category string, gross float64) float64

// progressive menerima PKP dan mengembalikan PPh setahun dengan lapisan
// Pasal 17.
type progressiveLookup func(pkp float64) float64

// computeTax menjalankan urutan perhitungan yang sama untuk semua pemanggil
// (pratinjau, simpan, hitung ulang). Tidak pernah membaca database.
func computeTax(cfg *taxConfig, in taxInput, ter terLookup, progressive progressiveLookup) taxResult {
	gross := round2(mathMax(0, in.Gross))
	res := taxResult{Method: in.Method, IsDTP: in.IsDTP}

	switch in.Method {
	case methodBebas:
		res.DPPercent = 100
		res.DPP = gross
		res.PPh = 0

	case methodTerHarian:
		res.DPPercent = 100
		res.DPP = gross
		if in.HariKerja > 0 && gross > 0 {
			daily := round2(gross / float64(in.HariKerja))
			rate := terHarianRate(daily)
			perDay := round2(daily * rate / 100)
			res.PPh = round2(perDay * float64(in.HariKerja))
			res.TaxRate = rate
		}

	case methodTerBulanan:
		res.DPPercent = 100
		res.DPP = gross
		res.TERCategory = terCategoryFor(in.Ptkp)
		rate := 0.0
		if ter != nil {
			rate = ter(res.TERCategory, gross)
		}
		res.TaxRate = rate
		res.PPh = round2(gross * rate / 100)

	default: // methodBukanPegawai
		res.Method = methodBukanPegawai
		res.DPPercent = 50
		res.DPP = round2(gross * 0.5)
		tax := 0.0
		if res.DPP > 0 {
			if progressive != nil {
				tax = progressive(res.DPP)
			} else {
				tax = pasal17Fallback(res.DPP)
			}
		}
		res.PPh = round2(tax)
	}

	// Tarif 20% lebih tinggi untuk penerima tanpa NPWP.
	if cfg != nil && cfg.NonNpwpPenalty && !in.HasNpwp && res.PPh > 0 {
		multiplier := cfg.NonNpwpMultiplier
		if multiplier <= 0 {
			multiplier = 1.2
		}
		res.PPh = round2(res.PPh * multiplier)
	}

	// Tarif efektif pada DPP: untuk TER nilainya sudah tarif tabel, untuk
	// metode lain dihitung supaya tampilan selalu pph / dpp.
	if (in.Method == methodBukanPegawai || in.Method == methodBebas) && res.DPP > 0 {
		res.TaxRate = round4(res.PPh / res.DPP * 100)
	}

	if res.IsDTP {
		res.Deducted = 0
	} else {
		res.Deducted = res.PPh
	}
	return res
}

// pasal17Fallback adalah lapisan tarif Pasal 17 UU PPh (post-UU HPP) yang
// dipakai bila tabel progressive_rates tidak tersedia.
func pasal17Fallback(pkp float64) float64 {
	if pkp <= 0 {
		return 0
	}
	brackets := []struct {
		up   float64
		rate float64
	}{
		{60_000_000, 5},
		{250_000_000, 15},
		{500_000_000, 25},
		{5_000_000_000, 30},
		{math.Inf(1), 35},
	}
	tax, lower := 0.0, 0.0
	for _, b := range brackets {
		if pkp <= lower {
			break
		}
		slice := math.Min(pkp, b.up) - lower
		if slice > 0 {
			tax += slice * b.rate / 100
		}
		lower = b.up
	}
	return round2(tax)
}

// terHarianRate mengikuti Lampiran PP 58/2023: rata-rata bruto sehari
// sampai Rp450.000 = 0%, di atasnya sampai Rp2.500.000 = 0,5%, selebihnya 1%.
func terHarianRate(daily float64) float64 {
	switch {
	case daily <= 450_000:
		return 0
	case daily <= 2_500_000:
		return 0.5
	default:
		return 1
	}
}

// terCategoryFor memetakan status PTKP ke kategori TER bulanan.
func terCategoryFor(ptkp string) string {
	switch ptkp {
	case "TK/2", "TK/3", "K/1", "K/2":
		return "B"
	case "K/3":
		return "C"
	default:
		return "A"
	}
}
