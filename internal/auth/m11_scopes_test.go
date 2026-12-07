package auth

import "testing"

func TestM11ResourceCatalog(t *testing.T) {
	cases := []struct {
		key  string
		mask Scope
	}{
		{"payroll_periods", ScopeAll},
		{"payroll_records", ScopeAll},
		{"payroll_configs", ScopeAll},
		{"payroll_payslips", ScopeView},
		{"payroll_thr", ScopeAll},
		{"payroll_export", ScopeView},
		{"payroll_lock", ScopeView | ScopeUpdate},
	}
	for _, c := range cases {
		res, ok := LookupResource(c.key)
		if !ok {
			t.Fatalf("resource %s tidak ada", c.key)
		}
		if got := res.ScopeMask(); got != c.mask {
			t.Errorf("%s mask = %d, want %d", c.key, got, c.mask)
		}
	}
}

func TestM11PermissionMapping(t *testing.T) {
	cases := []struct {
		permission string
		want       map[string]Scope
	}{
		{"view payroll", map[string]Scope{"payroll_periods": ScopeView, "payroll_records": ScopeView}},
		{"manage payroll periods", map[string]Scope{"payroll_periods": ScopeAll}},
		{"generate payroll", map[string]Scope{"payroll_records": ScopeCreate | ScopeUpdate}},
		{"edit payroll", map[string]Scope{"payroll_records": ScopeUpdate}},
		{"close payroll", map[string]Scope{"payroll_records": ScopeUpdate}},
		{"lock payroll", map[string]Scope{"payroll_records": ScopeUpdate}},
		{"unlock payroll", map[string]Scope{"payroll_records": ScopeUpdate}},
		{"print payslip", map[string]Scope{"payroll_payslips": ScopeView}},
		{"export payroll", map[string]Scope{"payroll_export": ScopeView}},
		{"manage payroll configs", map[string]Scope{"payroll_configs": ScopeAll}},
		{"manage payroll lock password", map[string]Scope{"payroll_lock": ScopeView | ScopeUpdate}},
		{"view thr", map[string]Scope{"payroll_thr": ScopeView}},
		{"generate thr", map[string]Scope{"payroll_thr": ScopeCreate | ScopeUpdate}},
		{"manage thr configs", map[string]Scope{"payroll_configs": ScopeAll}},
		{"export thr", map[string]Scope{"payroll_export": ScopeView}},
	}
	for _, c := range cases {
		got := map[string]Scope{}
		for _, entry := range PermissionScopes(c.permission) {
			got[entry.Resource] |= entry.Scope
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: got %v, want %v", c.permission, got, c.want)
			continue
		}
		for resource, scope := range c.want {
			if got[resource] != scope {
				t.Errorf("%s: %s = %d, want %d", c.permission, resource, got[resource], scope)
			}
		}
	}
}
