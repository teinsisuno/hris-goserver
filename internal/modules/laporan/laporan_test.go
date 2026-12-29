package laporan

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestLaporanRouteMatrix(t *testing.T) {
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
		"GET /api/v1/laporan/options",
		"GET /api/v1/laporan/gaji",
		"GET /api/v1/laporan/gaji/export",
		"GET /api/v1/laporan/uang-makan",
		"GET /api/v1/laporan/uang-makan/export",
		"GET /api/v1/laporan/kompensasi",
		"GET /api/v1/laporan/kompensasi/export",
		"GET /api/v1/laporan/resume-gaji",
		"GET /api/v1/laporan/resume-gaji/export",
		"GET /api/v1/laporan/rekap-gaji",
		"GET /api/v1/laporan/rekap-gaji/export",
		"GET /api/v1/laporan/absensi-staff",
		"GET /api/v1/laporan/absensi-staff/export",
		"GET /api/v1/laporan/absensi-staff/export-group",
		"GET /api/v1/laporan/lembur-staff",
		"GET /api/v1/laporan/lembur-staff/export",
		"GET /api/v1/laporan/resume-um-staff",
		"GET /api/v1/laporan/resume-um-staff/export",
		"GET /api/v1/laporan/rekap-absensi-staff",
		"GET /api/v1/laporan/rekap-absensi-staff/export",
		"GET /api/v1/laporan/rincian-bpjs",
		"GET /api/v1/laporan/rincian-bpjs/export",
		"GET /api/v1/laporan/pph-kompensasi",
		"GET /api/v1/laporan/pph-kompensasi/export-pph",
		"GET /api/v1/laporan/pph-kompensasi/export-kompensasi",
		"GET /api/v1/laporan/export-group/options",
		"GET /api/v1/laporan/export-group",
		"GET /api/v1/laporan/configs/{page}",
		"PUT /api/v1/laporan/configs/{page}",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route hilang: %s", route)
		}
	}
}

func TestValidateSectionsRejectsDuplicateGroup(t *testing.T) {
	sections := []section{
		{Key: "A", Label: "A. ALL IN", Groups: []string{"ALL IN"}},
		{Key: "B", Label: "B. TETAP", Groups: []string{"ALL IN"}},
	}
	if err := validateSections(sections); err == nil {
		t.Fatal("grup ganda seharusnya ditolak")
	}
}

func TestValidateSectionsAllowsEmptySection(t *testing.T) {
	sections := []section{
		{Key: "A", Label: "A. ALL IN", Groups: []string{"ALL IN"}},
		{Key: "B", Label: "B. TETAP", Groups: nil},
	}
	if err := validateSections(sections); err != nil {
		t.Fatalf("section kosong seharusnya boleh: %v", err)
	}
}

func TestNormalizeSectionsAssignsMissingKey(t *testing.T) {
	got := normalizeSections([]section{{Label: "TANPA KODE"}})
	if len(got) != 1 || got[0].Key != "A" {
		t.Fatalf("normalize = %+v, want key A", got)
	}
}

func TestEffectiveExtraSection(t *testing.T) {
	sections := []section{
		{Key: "A", Label: "A. ALL IN", Groups: []string{"ALL IN"}},
		{Key: "B", Label: "B. TETAP", Groups: []string{"JAKARTA"}},
	}
	cases := []struct {
		name   string
		stored savedConfig
		want   string
	}{
		{"fallback ke section ALL IN", savedConfig{}, "A"},
		{"pilihan HR dipakai", savedConfig{ExtraSection: "B"}, "B"},
		{"pilihan HR hilang kembali ke ALL IN", savedConfig{ExtraSection: "Z"}, "A"},
	}
	for _, tc := range cases {
		if got := effectiveExtraSection(sections, tc.stored); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestEffectiveExtraPosition(t *testing.T) {
	if got := effectiveExtraPosition(savedConfig{}); got != extraEmployeeResumeLabel {
		t.Errorf("default position = %q, want %q", got, extraEmployeeResumeLabel)
	}
	if got := effectiveExtraPosition(savedConfig{ExtraPosition: " SATPAM "}); got != "SATPAM" {
		t.Errorf("configured position = %q, want SATPAM", got)
	}
}
