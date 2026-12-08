package auth

import "testing"

func TestCommissioningResourceCatalog(t *testing.T) {
	cases := []struct {
		key  string
		mask Scope
	}{
		{"commissioning", ScopeView | ScopeCreate | ScopeUpdate},
		{"commissioning_dev", ScopeView | ScopeUpdate},
		{"commissioning_hr", ScopeView | ScopeUpdate},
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
