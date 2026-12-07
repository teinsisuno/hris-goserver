package bpjs

import "testing"

func TestCalculateAllPrograms(t *testing.T) {
	rates := Rates{
		JHTEmployer: 3.70, JHTEmployee: 2.00,
		JKK: 0.24, JKM: 0.30,
		JPEmployer: 2.00, JPEmployee: 1.00,
		KesehatanEmployer: 4.00, KesehatanEmployee: 1.00,
		MaxWageCap: 12_000_000,
	}
	got := Calculate(rates, Base{GajiPokok: 10_000_000, TJMasaKerja: 500_000, Tunjangan: 1_000_000},
		Flags{TK: true, KS: true, Pen: true, Dependents: 2})

	if got.BaseSalary != 11_500_000 {
		t.Fatalf("base = %v, want 11500000", got.BaseSalary)
	}
	if got.EmployerJHT != 425_500 {
		t.Errorf("employer JHT = %v, want 425500", got.EmployerJHT)
	}
	if got.EmployeeJHT != 230_000 {
		t.Errorf("employee JHT = %v, want 230000", got.EmployeeJHT)
	}
	if got.EmployerJKK != 27_600 {
		t.Errorf("JKK = %v, want 27600", got.EmployerJKK)
	}
	if got.EmployerJKM != 34_500 {
		t.Errorf("JKM = %v, want 34500", got.EmployerJKM)
	}
	if got.EmployerJP != 230_000 {
		t.Errorf("employer JP = %v, want 230000", got.EmployerJP)
	}
	if got.EmployeeJP != 115_000 {
		t.Errorf("employee JP = %v, want 115000", got.EmployeeJP)
	}
	if got.EmployerKesehatan != 460_000 {
		t.Errorf("employer KES = %v, want 460000", got.EmployerKesehatan)
	}
	if got.EmployeeKesehatan != 345_000 {
		t.Errorf("employee KES = %v, want 345000 (1%% + 2 dependents)", got.EmployeeKesehatan)
	}
}

func TestCalculateCapAndFlags(t *testing.T) {
	rates := Rates{
		JHTEmployer: 3.70, JHTEmployee: 2.00,
		JKK: 0.24, JKM: 0.30,
		JPEmployer: 2.00, JPEmployee: 1.00,
		KesehatanEmployer: 4.00, KesehatanEmployee: 1.00,
		MaxWageCap: 5_000_000,
	}
	got := Calculate(rates, Base{GajiPokok: 10_000_000}, Flags{TK: true, KS: false, Pen: false})
	if got.EmployerJHT != 185_000 {
		t.Errorf("capped JHT = %v, want 185000", got.EmployerJHT)
	}
	if got.EmployerJKK != 24_000 {
		t.Errorf("JKK uses full base = %v, want 24000", got.EmployerJKK)
	}
	if got.EmployerKesehatan != 0 || got.EmployeeKesehatan != 0 {
		t.Errorf("KES should be zero when flag is off")
	}
	if got.EmployerJP != 0 || got.EmployeeJP != 0 {
		t.Errorf("JP should be zero when flag is off")
	}
}

func TestCalculateZeroBaseAndNoCap(t *testing.T) {
	rates := Rates{JHTEmployer: 3.70, JHTEmployee: 2.00, JKK: 0.24, JKM: 0.30,
		JPEmployer: 2.00, JPEmployee: 1.00, KesehatanEmployer: 4.00, KesehatanEmployee: 1.00}
	got := Calculate(rates, Base{}, Flags{TK: true, KS: true, Pen: true})
	if got.BaseSalary != 0 {
		t.Fatalf("base = %v, want 0", got.BaseSalary)
	}
	if got.EmployerJHT != 0 || got.EmployeeKesehatan != 0 || got.EmployerJP != 0 {
		t.Fatalf("zero base should produce zero contributions: %#v", got)
	}
}

func TestValidateConfigRejectsLongDescription(t *testing.T) {
	body := map[string]any{
		"effective_date": "2026-01-01",
		"description":    string(make([]byte, 256)),
	}
	validation, _ := validateConfig(body, true)
	if len(validation["description"]) == 0 {
		t.Fatal("description 256 karakter harus ditolak")
	}
}
