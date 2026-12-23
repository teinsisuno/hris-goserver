package payroll

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestPayrollRouteMatrix(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, &core.Deps{Auth: auth.NewManager(nil)})
	routes := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"GET /api/v1/payroll/periods",
		"POST /api/v1/payroll/periods",
		"POST /api/v1/payroll/periods/generate",
		"GET /api/v1/payroll/periods/{id}",
		"PUT /api/v1/payroll/periods/{id}",
		"PATCH /api/v1/payroll/periods/{id}",
		"DELETE /api/v1/payroll/periods/{id}",
		"GET /api/v1/payroll/gaji-karyawan",
		"POST /api/v1/payroll/gaji-karyawan/simpan",
		"POST /api/v1/payroll/gaji-karyawan/finalisasi",
		"POST /api/v1/payroll/gaji-karyawan/lock",
		"POST /api/v1/payroll/gaji-karyawan/unlock",
		"POST /api/v1/payroll/gaji-karyawan/sync-missing",
		"PUT /api/v1/payroll/gaji-karyawan/bulk-update-cabang",
		"PUT /api/v1/payroll/gaji-karyawan/{id}/upah-lembur",
		"PUT /api/v1/payroll/gaji-karyawan/{id}/transfer-info",
		"GET /api/v1/payroll/gaji-karyawan/export",
		"GET /api/v1/payroll/configs/{type}",
		"PUT /api/v1/payroll/configs/{type}",
		"GET /api/v1/payroll/salary-components",
		"POST /api/v1/payroll/salary-components",
		"PUT /api/v1/payroll/salary-components/{id}",
		"DELETE /api/v1/payroll/salary-components/{id}",
		"GET /api/v1/payroll/thr-configs",
		"POST /api/v1/payroll/thr-configs",
		"PUT /api/v1/payroll/thr-configs/{id}",
		"DELETE /api/v1/payroll/thr-configs/{id}",
		"GET /api/v1/payroll/settings",
		"POST /api/v1/payroll/settings",
		"GET /api/v1/payroll/lock-password",
		"PUT /api/v1/payroll/lock-password",
		"GET /api/v1/payroll/payslips",
		"GET /api/v1/payroll/thr",
		"POST /api/v1/payroll/thr/generate",
		"GET /api/v1/payroll/thr/export",
		"PUT /api/v1/payroll/thr/{id}",
		"POST /api/v1/payroll/thr/{id}/status",
		"DELETE /api/v1/payroll/thr/{id}",
	}
	if len(routes) != len(want) {
		t.Errorf("route terdaftar = %d, want %d", len(routes), len(want))
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route hilang: %s", route)
		}
	}
	for _, route := range []string{
		"GET /api/v1/payroll/configs/versions",
		"GET /api/v1/settings/payroll-configs/components",
		"GET /api/v1/settings/payroll",
	} {
		if routes[route] {
			t.Errorf("route lama masih terdaftar: %s", route)
		}
	}
}
