package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestM12HTTPGuardMatrix exercises the M12 guard combinations without a DB:
// report viewer, payroll report viewer, config editor, management read-only,
// and a user without report scopes.
func TestM12HTTPGuardMatrix(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	reportsViewer := &User{IsActive: true, Scopes: map[string]Scope{"reports": ScopeView}}
	payrollViewer := &User{IsActive: true, Scopes: map[string]Scope{"payroll_reports": ScopeView}}
	configEditor := &User{IsActive: true, Scopes: map[string]Scope{"report_configs": ScopeView | ScopeCreate | ScopeUpdate}}
	management := &User{IsActive: true, Roles: []string{"management"}, Scopes: map[string]Scope{
		"reports": ScopeView, "payroll_reports": ScopeView, "report_configs": ScopeUpdate,
	}}
	noReport := &User{IsActive: true, Scopes: map[string]Scope{"leave": ScopeView}}

	cases := []struct {
		name string
		user *User
		get  []func(http.Handler) http.Handler
		put  []func(http.Handler) http.Handler
		want int
	}{
		{"reports viewer GET reports", reportsViewer, []func(http.Handler) http.Handler{RequireView("reports")}, nil, http.StatusOK},
		{"reports viewer GET payroll reports", reportsViewer, []func(http.Handler) http.Handler{RequireView("payroll_reports")}, nil, http.StatusForbidden},
		{"reports viewer PUT config", reportsViewer, nil, []func(http.Handler) http.Handler{RequireUpdate("report_configs")}, http.StatusForbidden},
		{"payroll viewer GET payroll reports", payrollViewer, []func(http.Handler) http.Handler{RequireView("payroll_reports")}, nil, http.StatusOK},
		{"payroll viewer GET reports", payrollViewer, []func(http.Handler) http.Handler{RequireView("reports")}, nil, http.StatusForbidden},
		{"config editor PUT config", configEditor, nil, []func(http.Handler) http.Handler{RequireUpdate("report_configs")}, http.StatusOK},
		{"config editor GET reports", configEditor, []func(http.Handler) http.Handler{RequireView("reports")}, nil, http.StatusForbidden},
		{"management GET reports", management, []func(http.Handler) http.Handler{RequireView("reports")}, nil, http.StatusOK},
		{"management PUT config", management, nil, []func(http.Handler) http.Handler{RequireUpdate("report_configs"), RequireManagementReadOnly}, http.StatusForbidden},
		{"no report scope GET reports", noReport, []func(http.Handler) http.Handler{RequireView("reports")}, nil, http.StatusForbidden},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			guards := c.get
			method := http.MethodGet
			if c.put != nil {
				guards = c.put
				method = http.MethodPut
			}
			var chain http.Handler = ok
			for i := len(guards) - 1; i >= 0; i-- {
				chain = guards[i](chain)
			}
			req := httptest.NewRequest(method, "/", nil)
			req = req.WithContext(WithUser(req.Context(), c.user))
			rec := httptest.NewRecorder()
			chain.ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d", rec.Code, c.want)
			}
		})
	}
}
