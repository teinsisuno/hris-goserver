package dbpolicy

import (
	"errors"
	"testing"
)

func TestDefaultRegistryPPhTables(t *testing.T) {
	r := DefaultRegistry()
	tables := []string{
		"pph_configs", "ptkp_rates", "ter_rates", "progressive_rates", "employee_pph",
	}
	for _, table := range tables {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerPPh {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerPPh)
		}
		if err := r.CheckWrite(OwnerPPh, table, nil); err != nil {
			t.Errorf("pph harus boleh menulis %s: %v", table, err)
		}
		if err := r.CheckRead(OwnerPayroll, table, nil); err != nil {
			t.Errorf("payroll harus boleh membaca %s: %v", table, err)
		}
		for _, other := range []Owner{OwnerPayroll, OwnerBPJS, OwnerNonEmployee, OwnerEmployee, OwnerOrg, OwnerReport} {
			if err := r.CheckWrite(other, table, nil); !errors.Is(err, ErrForbidden) {
				t.Errorf("%s tidak boleh menulis %s, err = %v", other, table, err)
			}
		}
	}
}

func TestPPhCannotWriteOtherModules(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{
		"employee_bpjs", "bpjs_configs",
		"non_employees", "non_employee_incomes",
		"pay_periods", "pay_records", "salary_components",
		"employees", "employee_profiles", "employee_period_members",
		"work_bases", "users",
	} {
		if err := r.CheckWrite(OwnerPPh, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("pph tidak boleh menulis %s, err = %v", table, err)
		}
	}
}
