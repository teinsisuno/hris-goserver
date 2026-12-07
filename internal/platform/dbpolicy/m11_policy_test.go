package dbpolicy

import (
	"errors"
	"testing"
)

func TestDefaultRegistryPayrollTables(t *testing.T) {
	r := DefaultRegistry()
	tables := []string{
		"pay_periods", "pay_records", "payroll_configs",
		"salary_components", "thr_configs", "employee_thr",
	}
	for _, table := range tables {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerPayroll {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerPayroll)
		}
		if err := r.CheckWrite(OwnerPayroll, table, nil); err != nil {
			t.Errorf("payroll harus boleh menulis %s: %v", table, err)
		}
		for _, other := range []Owner{
			OwnerAttendance, OwnerBPJS, OwnerPPh, OwnerEmployee,
			OwnerOrg, OwnerReport, OwnerMasterData, OwnerPlatform,
		} {
			if err := r.CheckWrite(other, table, nil); !errors.Is(err, ErrForbidden) {
				t.Errorf("%s tidak boleh menulis %s, err = %v", other, table, err)
			}
		}
	}
}

func TestPayrollUnableToWriteOtherModules(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{
		"employees", "employee_profiles", "employee_work_histories",
		"employee_salaries", "employee_salary_components",
		"employee_period_members", "extra_employees",
		"work_bases",
		"sch_holidays", "sch_employee_shift_rosters",
		"leave_requests", "employee_kasbon", "employee_bpjs",
		"att_prepares", "employee_pph",
		"overtime_rules", "attendance_calculator_configs",
	} {
		if err := r.CheckWrite(OwnerPayroll, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("payroll tidak boleh menulis %s, err = %v", table, err)
		}
	}
}

func TestPayrollOwnsSystemSettingsPayrollRow(t *testing.T) {
	r := DefaultRegistry()
	row := map[string]any{"group": "payroll"}
	if err := r.CheckWrite(OwnerPayroll, "system_settings", row); err != nil {
		t.Fatalf("payroll harus boleh menulis row payroll: %v", err)
	}
	general := map[string]any{"group": "general"}
	if err := r.CheckWrite(OwnerPayroll, "system_settings", general); !errors.Is(err, ErrForbidden) {
		t.Fatalf("payroll tidak boleh menulis row general, err = %v", err)
	}
}
