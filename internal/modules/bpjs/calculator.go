package bpjs

// Rates is the effective BPJS configuration for a period.
type Rates struct {
	JHTEmployer       float64
	JHTEmployee       float64
	JKK               float64
	JKM               float64
	JPEmployer        float64
	JPEmployee        float64
	KesehatanEmployer float64
	KesehatanEmployee float64
	MaxWageCap        float64
}

// Base is the wage base resolved from the employee's salary components.
type Base struct {
	GajiPokok   float64
	TJMasaKerja float64
	Tunjangan   float64
}

// Flags describes which programs the employee participates in.
type Flags struct {
	TK         bool
	KS         bool
	Pen        bool
	Dependents int
}

// Result is the computed contribution row.
type Result struct {
	BaseSalary        float64
	TJMasaKerja       float64
	Tunjangan         float64
	GajiPokok         float64
	EmployerJHT       float64
	EmployerJKK       float64
	EmployerJKM       float64
	EmployerKesehatan float64
	EmployerJP        float64
	EmployeeJHT       float64
	EmployeeKesehatan float64
	EmployeeJP        float64
}

// Calculate applies the configured rates to one employee. It is pure so the
// money rules can be tested without a database.
func Calculate(rates Rates, base Base, flags Flags) Result {
	baseSalary := round2(base.GajiPokok + base.TJMasaKerja + base.Tunjangan)
	capped := baseSalary
	if rates.MaxWageCap > 0 && capped > rates.MaxWageCap {
		capped = rates.MaxWageCap
	}

	out := Result{
		BaseSalary:  baseSalary,
		TJMasaKerja: round2(base.TJMasaKerja),
		Tunjangan:   round2(base.Tunjangan),
	}
	gajiPokok := baseSalary - out.TJMasaKerja - out.Tunjangan
	if gajiPokok < 0 {
		gajiPokok = 0
	}
	out.GajiPokok = round2(gajiPokok)

	if flags.TK {
		out.EmployerJHT = round2(capped * rates.JHTEmployer / 100)
		out.EmployeeJHT = round2(capped * rates.JHTEmployee / 100)
		out.EmployerJKK = round2(baseSalary * rates.JKK / 100)
		out.EmployerJKM = round2(baseSalary * rates.JKM / 100)
	}
	if flags.KS {
		out.EmployerKesehatan = round2(capped * rates.KesehatanEmployer / 100)
		employeeRate := rates.KesehatanEmployee + float64(flags.Dependents)
		out.EmployeeKesehatan = round2(capped * employeeRate / 100)
	}
	if flags.Pen {
		out.EmployerJP = round2(capped * rates.JPEmployer / 100)
		out.EmployeeJP = round2(capped * rates.JPEmployee / 100)
	}
	return out
}
