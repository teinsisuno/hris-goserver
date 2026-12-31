package dbpolicy

import (
	"errors"
	"testing"
)

func TestDefaultRegistryOwners(t *testing.T) {
	r := DefaultRegistry()
	cases := []struct {
		table string
		owner Owner
	}{
		{"konstanta", OwnerMasterData},
		{"salary_grades", OwnerMasterData},
		{"system_settings", OwnerMasterData},
		{"page_settings", OwnerPlatform},
	}
	for _, c := range cases {
		rule, ok := r.Rule(c.table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", c.table)
		}
		if rule.Owner != c.owner {
			t.Errorf("%s owner = %s, want %s", c.table, rule.Owner, c.owner)
		}
	}
}

func TestDefaultRegistryOrgTables(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{
		"companies", "branches", "work_bases", "work_base_points",
		"departments", "positions", "users", "roles", "permissions",
		"model_has_roles", "role_has_permissions", "model_has_permissions",
		"permission_scopes",
	} {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerOrg {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerOrg)
		}
		if err := r.CheckWrite(OwnerEmployee, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("employee tidak boleh menulis %s, err = %v", table, err)
		}
	}
}

func TestDefaultRegistryEmployeeTables(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{
		"employees", "employee_profiles", "employee_families", "employee_documents",
		"employee_work_histories", "employee_terminations", "employee_contracts",
		"employee_salaries", "employee_salary_components", "employee_period_members",
		"employee_compensations", "employee_group_masters", "employee_group_members",
		"employee_group_settings", "extra_employees", "karyawan_titipan",
		"karyawan_titipan_rosters", "employee_reserves", "employee_groups",
	} {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerEmployee {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerEmployee)
		}
		if err := r.CheckWrite(OwnerPayroll, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("payroll tidak boleh menulis %s, err = %v", table, err)
		}
		if err := r.CheckRead(OwnerPayroll, table, nil); err != nil {
			t.Errorf("payroll harus boleh membaca %s: %v", table, err)
		}
	}
}

func TestDefaultRegistryPayrollTablesReadOnlyForEmployee(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{"pay_periods", "pay_records", "salary_components"} {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerPayroll {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerPayroll)
		}
		if err := r.CheckWrite(OwnerEmployee, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("employee tidak boleh menulis %s, err = %v", table, err)
		}
		if err := r.CheckRead(OwnerEmployee, table, nil); err != nil {
			t.Errorf("employee harus boleh membaca %s: %v", table, err)
		}
	}
}

func TestDefaultRegistryScheduleTables(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{
		"sch_work_patterns", "sch_work_pattern_details", "sch_work_pattern_types",
		"sch_shifts", "sch_working_calendars", "sch_holidays",
		"sch_employee_shift_rosters",
	} {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerSchedule {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerSchedule)
		}
		if err := r.CheckWrite(OwnerSchedule, table, nil); err != nil {
			t.Errorf("schedule harus boleh menulis %s: %v", table, err)
		}
		if err := r.CheckWrite(OwnerAttendance, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("attendance tidak boleh menulis %s, err = %v", table, err)
		}
		if err := r.CheckRead(OwnerAttendance, table, nil); err != nil {
			t.Errorf("attendance harus boleh membaca %s: %v", table, err)
		}
		if err := r.CheckWrite(OwnerSchedule, "employees", nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("schedule tidak boleh menulis employees, err = %v", err)
		}
	}
}

func TestDefaultRegistryLeaveTables(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{
		"leave_types", "leave_policies", "leave_periods", "leave_requests",
		"leave_request_days", "leave_documents", "leave_change_requests", "employee_leaves",
	} {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerLeave {
			t.Fatalf("%s owner = %s, want %s", table, rule.Owner, OwnerLeave)
		}
		if err := r.CheckWrite(OwnerLeave, table, nil); err != nil {
			t.Errorf("leave harus boleh menulis %s: %v", table, err)
		}
		if err := r.CheckWrite(OwnerPayroll, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("payroll tidak boleh menulis %s, err = %v", table, err)
		}
		if err := r.CheckRead(OwnerPayroll, table, nil); err != nil {
			t.Errorf("payroll harus boleh membaca %s: %v", table, err)
		}
	}
	for _, table := range []string{"employees", "employee_work_histories", "employee_period_members", "pay_periods", "sch_working_calendars", "sch_holidays", "sch_employee_shift_rosters"} {
		if err := r.CheckWrite(OwnerLeave, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("leave tidak boleh menulis %s, err = %v", table, err)
		}
	}
}

func TestCheckWriteAllowsOwnerOnly(t *testing.T) {
	r := DefaultRegistry()

	if err := r.CheckWrite(OwnerMasterData, "konstanta", nil); err != nil {
		t.Fatalf("masterdata harus boleh menulis konstanta: %v", err)
	}
	if err := r.CheckWrite(OwnerEmployee, "konstanta", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("employee tidak boleh menulis konstanta, err = %v", err)
	}
}

func TestCheckWriteRowOwner(t *testing.T) {
	r := DefaultRegistry()

	if err := r.CheckWrite(OwnerEmployee, "system_settings", map[string]any{"group": "employee"}); err != nil {
		t.Fatalf("employee harus boleh menulis grup employee: %v", err)
	}
	if err := r.CheckWrite(OwnerPayroll, "system_settings", map[string]any{"group": "payroll"}); err != nil {
		t.Fatalf("payroll harus boleh menulis grup payroll: %v", err)
	}
	if err := r.CheckWrite(OwnerEmployee, "system_settings", map[string]any{"group": "general"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("employee tidak boleh menulis grup general, err = %v", err)
	}
}

func TestCheckWriteUnknownRowUsesDefaultOwner(t *testing.T) {
	r := DefaultRegistry()

	if err := r.CheckWrite(OwnerMasterData, "system_settings", map[string]any{"group": "baru"}); err != nil {
		t.Fatalf("default owner masterdata harus boleh: %v", err)
	}
	if err := r.CheckWrite(OwnerEmployee, "system_settings", map[string]any{"group": "baru"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("employee tidak boleh menulis grup default, err = %v", err)
	}
}

func TestCheckReadAll(t *testing.T) {
	r := DefaultRegistry()

	for _, table := range []string{"konstanta", "salary_grades", "system_settings", "page_settings"} {
		if err := r.CheckRead(OwnerEmployee, table, nil); err != nil {
			t.Errorf("%s harus bisa dibaca semua modul: %v", table, err)
		}
	}
}

func TestCheckReadNonReadAll(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(Rule{Table: "secret", Owner: OwnerPayroll}); err != nil {
		t.Fatal(err)
	}
	if err := r.CheckRead(OwnerPayroll, "secret", nil); err != nil {
		t.Fatalf("owner harus boleh membaca: %v", err)
	}
	if err := r.CheckRead(OwnerEmployee, "secret", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-owner tidak boleh membaca, err = %v", err)
	}
}

func TestRegisterRejectsDuplicateTable(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(Rule{Table: "konstanta", Owner: OwnerMasterData}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(Rule{Table: "konstanta", Owner: OwnerPlatform}); err == nil {
		t.Fatal("duplikat tabel harus ditolak")
	}
}

func TestUnknownTable(t *testing.T) {
	r := DefaultRegistry()
	if err := r.CheckWrite(OwnerMasterData, "tidak_ada", nil); !errors.Is(err, ErrUnknownTable) {
		t.Fatalf("err = %v, want ErrUnknownTable", err)
	}
}

func TestDefaultRegistryKasbonTable(t *testing.T) {
	r := DefaultRegistry()
	rule, ok := r.Rule("employee_kasbon")
	if !ok {
		t.Fatal("employee_kasbon tidak terdaftar")
	}
	if rule.Owner != Owner("kasbon") {
		t.Fatalf("employee_kasbon owner = %s, want kasbon", rule.Owner)
	}
	if err := r.CheckWrite(Owner("kasbon"), "employee_kasbon", nil); err != nil {
		t.Fatalf("kasbon harus boleh menulis employee_kasbon: %v", err)
	}
	if err := r.CheckWrite(OwnerPayroll, "employee_kasbon", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("payroll tidak boleh menulis employee_kasbon, err = %v", err)
	}
	if err := r.CheckRead(OwnerPayroll, "employee_kasbon", nil); err != nil {
		t.Fatalf("payroll harus boleh membaca employee_kasbon: %v", err)
	}
	for _, table := range []string{"employees", "employee_period_members", "pay_periods", "pay_records", "work_bases"} {
		if err := r.CheckWrite(Owner("kasbon"), table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("kasbon tidak boleh menulis %s, err = %v", table, err)
		}
	}
}

func TestDefaultRegistryNonEmployeeTables(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{"non_employees", "non_employee_incomes"} {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerNonEmployee {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerNonEmployee)
		}
		if err := r.CheckWrite(OwnerNonEmployee, table, nil); err != nil {
			t.Errorf("nonemployee harus boleh menulis %s: %v", table, err)
		}
		if err := r.CheckWrite(OwnerPPh, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("pph tidak boleh menulis %s, err = %v", table, err)
		}
		if err := r.CheckRead(OwnerPPh, table, nil); err != nil {
			t.Errorf("pph harus boleh membaca %s: %v", table, err)
		}
	}
	for _, table := range []string{
		"pph_configs", "ter_rates", "progressive_rates",
		"employees", "employee_profiles", "pay_periods", "work_bases",
	} {
		if err := r.CheckWrite(OwnerNonEmployee, table, nil); !errors.Is(err, ErrForbidden) && !errors.Is(err, ErrUnknownTable) {
			t.Errorf("nonemployee tidak boleh menulis %s, err = %v", table, err)
		}
	}
}

func TestDefaultRegistryBpjsTables(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{"employee_bpjs", "bpjs_configs"} {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerBPJS {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerBPJS)
		}
		if err := r.CheckWrite(OwnerBPJS, table, nil); err != nil {
			t.Errorf("bpjs harus boleh menulis %s: %v", table, err)
		}
		if err := r.CheckWrite(OwnerPayroll, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("payroll tidak boleh menulis %s, err = %v", table, err)
		}
		if err := r.CheckRead(OwnerPayroll, table, nil); err != nil {
			t.Errorf("payroll harus boleh membaca %s: %v", table, err)
		}
	}
	for _, table := range []string{
		"employees", "employee_profiles", "employee_period_members",
		"employee_salaries", "employee_salary_components", "salary_components",
		"pay_periods", "pay_records", "work_bases",
	} {
		if err := r.CheckWrite(OwnerBPJS, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("bpjs tidak boleh menulis %s, err = %v", table, err)
		}
	}
}

func TestDefaultRegistryAttendanceTables(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{
		"att_prepares", "att_raw_logs", "att_records", "att_manual_detect",
		"att_consecutive_days", "att_detect_runs", "att_detect_sessions",
		"att_detect_profiles", "att_detect_anomalies", "attendance_jobs",
		"attendance_configs", "overtime_rules", "overtime_rule_details",
		"attendance_calculator_configs", "employee_overtime",
	} {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerAttendance {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerAttendance)
		}
		if err := r.CheckWrite(OwnerAttendance, table, nil); err != nil {
			t.Errorf("attendance harus boleh menulis %s: %v", table, err)
		}
		if err := r.CheckWrite(OwnerPayroll, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("payroll tidak boleh menulis %s, err = %v", table, err)
		}
		if err := r.CheckRead(OwnerPayroll, table, nil); err != nil {
			t.Errorf("payroll harus boleh membaca %s: %v", table, err)
		}
	}
	for _, table := range []string{
		"employees", "employee_work_histories", "employee_period_members",
		"pay_periods", "pay_records", "sch_employee_shift_rosters",
		"leave_requests", "leave_request_days", "work_bases", "konstanta",
	} {
		if err := r.CheckWrite(OwnerAttendance, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("attendance tidak boleh menulis %s, err = %v", table, err)
		}
	}
}

func TestDefaultRegistrySupervisorTables(t *testing.T) {
	r := DefaultRegistry()
	for _, table := range []string{
		"spv_employee", "spv_employee_contract", "spv_wp_shift",
		"spv_schedule_roster", "spv_leave_request", "spv_att_snapshoot",
		"spv_payroll_snapshoot", "spv_audit_logs",
	} {
		rule, ok := r.Rule(table)
		if !ok {
			t.Fatalf("table %s tidak terdaftar", table)
		}
		if rule.Owner != OwnerSupervisor {
			t.Errorf("%s owner = %s, want %s", table, rule.Owner, OwnerSupervisor)
		}
		if rule.ReadAll {
			t.Errorf("%s harus ReadAll=false (khusus Supervisor)", table)
		}
		if err := r.CheckWrite(OwnerSupervisor, table, nil); err != nil {
			t.Errorf("supervisor harus boleh menulis %s: %v", table, err)
		}
		if err := r.CheckWrite(OwnerEmployee, table, nil); !errors.Is(err, ErrForbidden) {
			t.Errorf("employee tidak boleh menulis %s, err = %v", table, err)
		}
	}
	if err := r.CheckWrite(OwnerSupervisor, "employees", nil); !errors.Is(err, ErrForbidden) {
		t.Errorf("supervisor tidak boleh menulis employees, err = %v", err)
	}
	if err := r.CheckRead(OwnerSupervisor, "departments", nil); err != nil {
		t.Errorf("supervisor harus boleh membaca departments: %v", err)
	}
}
