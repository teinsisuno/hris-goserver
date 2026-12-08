package reports

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestReportRouteMatrix(t *testing.T) {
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
		"GET /api/v1/reports/options",
		"GET /api/v1/reports/configs/{report_type}",
		"PUT /api/v1/reports/configs/{report_type}",
		"GET /api/v1/reports/lembur-uang-makan/detail",
		"GET /api/v1/reports/rekap-gaji",
		"GET /api/v1/reports/rekap-kerja",
		"GET /api/v1/reports/rekap-pph-kompensasi",
		"GET /api/v1/laporan/kehadiran",
		"GET /api/v1/laporan/payroll/laporan-payroll",
		"GET /api/v1/laporan/cuti/rekap",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route hilang: %s", route)
		}
	}

	notWant := []string{
		"GET /api/v1/reports/lembur/harian",
		"GET /api/v1/reports/lembur/bulanan",
		"GET /api/v1/reports/lembur/resume",
		"GET /api/v1/reports/uang-makan/harian",
		"GET /api/v1/reports/uang-makan/bulanan",
		"GET /api/v1/reports/uang-makan/resume",
		"GET /api/v1/reports/rekap-kerja/export-combined",
	}
	for _, route := range notWant {
		if routes[route] {
			t.Errorf("route legacy masih terdaftar: %s", route)
		}
	}
	if len(routes) != 42 {
		t.Errorf("route terdaftar = %d, want 42", len(routes))
	}
}
