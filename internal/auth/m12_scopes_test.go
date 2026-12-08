package auth

import "testing"

func TestM12ResourceCatalog(t *testing.T) {
	cases := []struct {
		key  string
		mask Scope
	}{
		{"reports", ScopeView},
		{"payroll_reports", ScopeView},
		{"report_export", ScopeView},
		{"report_configs", ScopeView | ScopeCreate | ScopeUpdate},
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

func TestM12PermissionMapping(t *testing.T) {
	cases := []struct {
		permission string
		want       map[string]Scope
	}{
		{"view reports", map[string]Scope{"reports": ScopeView}},
		{"export reports", map[string]Scope{"report_export": ScopeView}},
		{"print reports", map[string]Scope{"report_export": ScopeView}},
		{"view payroll reports", map[string]Scope{"payroll_reports": ScopeView}},
		{"manage report configs", map[string]Scope{"report_configs": ScopeView | ScopeCreate | ScopeUpdate}},
		{"view leave", map[string]Scope{"leave": ScopeView}},
		{"export leave", map[string]Scope{"leave": ScopeView}},
		{"export bpjs", map[string]Scope{"bpjs_export": ScopeView}},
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
