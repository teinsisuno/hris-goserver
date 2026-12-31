// Package dbpolicy defines table ownership for the single-database,
// two-engine architecture. It is deliberately independent from GORM and
// HTTP so the same policy can be used by tests, repositories, and the
// future engine context.
package dbpolicy

import (
	"errors"
	"fmt"
)

// Owner identifies the module that owns a table or a row.
type Owner string

const (
	OwnerMasterData  Owner = "masterdata"
	OwnerPlatform    Owner = "platform"
	OwnerOrg         Owner = "org"
	OwnerEmployee    Owner = "employee"
	OwnerSchedule    Owner = "schedule"
	OwnerKasbon      Owner = "kasbon"
	OwnerLeave       Owner = "leave"
	OwnerAttendance  Owner = "attendance"
	OwnerPayroll     Owner = "payroll"
	OwnerBPJS        Owner = "bpjs"
	OwnerNonEmployee Owner = "nonemployee"
	OwnerPPh         Owner = "pph"
	OwnerReport      Owner = "report"
	OwnerSupervisor  Owner = "supervisor"
)

var (
	// ErrUnknownTable is returned when a table has no ownership rule.
	ErrUnknownTable = errors.New("dbpolicy: unknown table")
	// ErrForbidden is returned when a module tries to access a table or row
	// it does not own.
	ErrForbidden = errors.New("dbpolicy: access forbidden")
)

// Rule declares ownership for one table. RowKey/RowOwners enable row-level
// ownership for shared tables such as system_settings (keyed by group).
type Rule struct {
	Table           string
	Owner           Owner
	ReadAll         bool
	RowKey          string
	RowOwners       map[string]Owner
	DefaultRowOwner Owner
}

// Registry holds table ownership rules. It is safe to build once at startup
// and reuse; Register is intended for initialization, not concurrent writes.
type Registry struct {
	rules map[string]Rule
}

func NewRegistry() *Registry {
	return &Registry{rules: map[string]Rule{}}
}

func (r *Registry) Register(rule Rule) error {
	if rule.Table == "" {
		return fmt.Errorf("dbpolicy: table is required")
	}
	if rule.Owner == "" {
		return fmt.Errorf("dbpolicy: owner is required for %s", rule.Table)
	}
	if _, exists := r.rules[rule.Table]; exists {
		return fmt.Errorf("dbpolicy: duplicate table %s", rule.Table)
	}
	if rule.RowKey != "" && rule.DefaultRowOwner == "" {
		rule.DefaultRowOwner = rule.Owner
	}
	r.rules[rule.Table] = rule
	return nil
}

func (r *Registry) Rule(table string) (Rule, bool) {
	rule, ok := r.rules[table]
	return rule, ok
}

// CheckWrite returns nil only when module owns the table, or owns the row
// selected by Rule.RowKey.
func (r *Registry) CheckWrite(module Owner, table string, row map[string]any) error {
	rule, ok := r.rules[table]
	if !ok {
		return ErrUnknownTable
	}
	if rule.RowKey != "" {
		if rule.ownerFor(row) == module {
			return nil
		}
		return fmt.Errorf("%w: %s row %v", ErrForbidden, table, row)
	}
	if rule.Owner == module {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrForbidden, table)
}

// CheckRead returns nil for read-all tables, or when module owns the table/row.
func (r *Registry) CheckRead(module Owner, table string, row map[string]any) error {
	rule, ok := r.rules[table]
	if !ok {
		return ErrUnknownTable
	}
	if rule.ReadAll {
		return nil
	}
	if rule.RowKey != "" {
		if rule.ownerFor(row) == module {
			return nil
		}
		return fmt.Errorf("%w: %s row %v", ErrForbidden, table, row)
	}
	if rule.Owner == module {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrForbidden, table)
}

func (rule Rule) ownerFor(row map[string]any) Owner {
	if rule.RowKey == "" {
		return rule.Owner
	}
	if row != nil {
		if value, ok := row[rule.RowKey]; ok {
			if owner, ok := rule.RowOwners[fmt.Sprint(value)]; ok {
				return owner
			}
		}
	}
	if rule.DefaultRowOwner != "" {
		return rule.DefaultRowOwner
	}
	return rule.Owner
}

// DefaultRegistry contains the M1 baseline plus tables shared with M2/M3.
// It grows as each module declares its ownership.
func DefaultRegistry() *Registry {
	r := NewRegistry()
	mustRegister(r, Rule{
		Table:   "konstanta",
		Owner:   OwnerMasterData,
		ReadAll: true,
	})
	mustRegister(r, Rule{
		Table:   "salary_grades",
		Owner:   OwnerMasterData,
		ReadAll: true,
	})
	mustRegister(r, Rule{
		Table:   "system_settings",
		Owner:   OwnerMasterData,
		ReadAll: true,
		RowKey:  "group",
		RowOwners: map[string]Owner{
			"general":  OwnerMasterData,
			"employee": OwnerEmployee,
			"payroll":  OwnerPayroll,
			"leave":    OwnerLeave,
		},
		DefaultRowOwner: OwnerMasterData,
	})
	mustRegister(r, Rule{
		Table:   "page_settings",
		Owner:   OwnerPlatform,
		ReadAll: true,
	})
	mustRegister(r, Rule{
		Table:   "users",
		Owner:   OwnerOrg,
		ReadAll: true,
	})
	for _, table := range []string{
		"companies", "branches", "work_bases", "work_base_points",
		"departments", "positions", "roles", "permissions",
		"model_has_roles", "role_has_permissions", "model_has_permissions",
		"permission_scopes",
	} {
		mustRegister(r, Rule{Table: table, Owner: OwnerOrg, ReadAll: true})
	}
	// M3 Employee: the module owns every employee-domain table. Other modules
	// may read them, but writes must go through the Employee service.
	for _, table := range []string{
		"employees", "employee_profiles", "employee_families", "employee_documents",
		"employee_work_histories", "employee_terminations", "employee_contracts",
		"employee_salaries", "employee_salary_components", "employee_period_members",
		"employee_compensations", "employee_group_masters", "employee_group_members",
		"employee_group_settings", "extra_employees", "karyawan_titipan",
		"karyawan_titipan_rosters", "employee_reserves", "employee_groups",
	} {
		mustRegister(r, Rule{Table: table, Owner: OwnerEmployee, ReadAll: true})
	}
	// Payroll-owned tables Employee reads but never writes.
	for _, table := range []string{
		"pay_periods", "pay_records", "payroll_configs",
		"salary_components", "thr_configs", "employee_thr",
	} {
		mustRegister(r, Rule{Table: table, Owner: OwnerPayroll, ReadAll: true})
	}
	// M4 Schedule: the module owns every schedule-domain table. Other modules
	// may read them through the service contract, but writes stay in Schedule.
	for _, table := range []string{
		"sch_work_patterns", "sch_work_pattern_details", "sch_work_pattern_types",
		"sch_shifts", "sch_working_calendars", "sch_holidays",
		"sch_employee_shift_rosters",
	} {
		mustRegister(r, Rule{Table: table, Owner: OwnerSchedule, ReadAll: true})
	}
	// M5 Kasbon: the module owns employee_kasbon. Payroll reads it through
	// the Kasbon service; writes stay in Kasbon.
	mustRegister(r, Rule{Table: "employee_kasbon", Owner: OwnerKasbon, ReadAll: true})
	// M6 Leave: the module owns every leave-domain table. Other modules may
	// read them (read-all) but writes stay in Leave.
	for _, table := range []string{
		"leave_types", "leave_policies", "leave_periods", "leave_requests",
		"leave_request_days", "leave_documents", "leave_change_requests", "employee_leaves",
	} {
		mustRegister(r, Rule{Table: table, Owner: OwnerLeave, ReadAll: true})
	}
	// M7 Attendance: the module owns every attendance-domain table. Other
	// modules may read them, but writes stay in Attendance. Detect is part of
	// the same module family and writes only att_detect_*.
	for _, table := range []string{
		"att_prepares", "att_raw_logs", "att_records", "att_manual_detect",
		"att_consecutive_days", "att_detect_runs", "att_detect_sessions",
		"att_detect_profiles", "att_detect_anomalies", "attendance_jobs",
		"attendance_configs", "overtime_rules", "overtime_rule_details",
		"attendance_calculator_configs", "employee_overtime",
	} {
		mustRegister(r, Rule{Table: table, Owner: OwnerAttendance, ReadAll: true})
	}
	// M8 BPJS: the module owns membership and configuration. Payroll, PPh and
	// Reports read through bpjs.ReadService; writes stay in BPJS.
	for _, table := range []string{"employee_bpjs", "bpjs_configs"} {
		mustRegister(r, Rule{Table: table, Owner: OwnerBPJS, ReadAll: true})
	}
	// M9 Non-Employee: the module owns the master and income tables. PPh reads
	// them through nonemployee.ReadService; writes stay in Non-Employee.
	for _, table := range []string{"non_employees", "non_employee_incomes"} {
		mustRegister(r, Rule{Table: table, Owner: OwnerNonEmployee, ReadAll: true})
	}
	// M10 PPh: the module owns configuration, rates, and employee PPh rows.
	// Payroll, Reports, and Non-Employee read through pph/readservice.
	for _, table := range []string{
		"pph_configs", "ptkp_rates", "ter_rates", "progressive_rates", "employee_pph",
	} {
		mustRegister(r, Rule{Table: table, Owner: OwnerPPh, ReadAll: true})
	}
	// M12 Report: the module owns report configuration. Reports read source
	// tables through the owning module's read service, never by writing them.
	mustRegister(r, Rule{Table: "report_configs", Owner: OwnerReport, ReadAll: true})
	// Engine Supervisor: tabel spv_* milik Supervisor sendiri di database yang
	// sama. Modul lain tidak boleh membaca/menulisnya; Supervisor membaca tabel
	// Core lewat aturan ReadAll masing-masing pemilik.
	for _, table := range []string{
		"spv_employee", "spv_employee_contract", "spv_wp_shift",
		"spv_schedule_roster", "spv_leave_request", "spv_att_snapshoot",
		"spv_payroll_snapshoot", "spv_audit_logs",
	} {
		mustRegister(r, Rule{Table: table, Owner: OwnerSupervisor})
	}
	return r
}

func mustRegister(r *Registry, rule Rule) {
	if err := r.Register(rule); err != nil {
		panic(err)
	}
}
