package supervisor

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseEmployeeFilter(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/?work_base_id=3&pay_period_id=9&search=%20budi%20", nil)
	f := parseEmployeeFilter(r)
	if f.WorkBaseID != 3 || f.PayPeriodID != 9 || f.Search != "budi" || f.Page != 1 || f.PerPage != 25 {
		t.Fatalf("filter = %+v", f)
	}
	r2 := httptest.NewRequest(http.MethodGet, "/?page=0&per_page=999", nil)
	f2 := parseEmployeeFilter(r2)
	if f2.Page != 1 || f2.PerPage != 200 {
		t.Fatalf("default = %+v", f2)
	}
}

func TestApplyEmployeeUpdateOnlyAllowedFields(t *testing.T) {
	got := applyEmployeeUpdate(map[string]any{
		"name":           "Budi",
		"gaji_pokok":     float64(5000000),
		"id":             float64(1),
		"is_hr_modified": true,
		"random":         "x",
	})
	if len(got) != 2 || got["name"] != "Budi" || got["gaji_pokok"] != 5000000.0 {
		t.Fatalf("update = %v", got)
	}
	if _, ok := got["id"]; ok {
		t.Fatal("id tidak boleh diubah lewat update")
	}
}

func TestEmployeeListWithoutWorkBaseIs422(t *testing.T) {
	h := &handler{}
	rec := httptest.NewRecorder()
	h.listEmployees(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
}
