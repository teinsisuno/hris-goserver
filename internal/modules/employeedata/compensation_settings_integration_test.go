package employeedata

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestCompensationSalarySettings(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	gdb.Exec("DELETE FROM system_settings WHERE `key` = 'compensation_salary_settings'")
	t.Cleanup(func() {
		gdb.Exec("DELETE FROM system_settings WHERE `key` = 'compensation_salary_settings'")
	})

	get := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/employees/compensation/settings", nil)
		rec := httptest.NewRecorder()
		h.compSettingsGet(rec, req)
		return rec
	}
	put := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/employees/compensation/settings",
			strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.compSettingsPut(rec, req)
		return rec
	}

	rec := get()
	if rec.Code != http.StatusOK {
		t.Fatalf("GET default status = %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			SalaryByYear []compSalaryByYear `json:"salary_by_year"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if len(resp.Data.SalaryByYear) != 0 {
		t.Fatalf("default salary_by_year = %+v, want empty", resp.Data.SalaryByYear)
	}

	rec = put(`{"salary_by_year":[{"year":2030,"nominal":5000000},{"year":2027,"nominal":3000000}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d body %s", rec.Code, rec.Body.String())
	}
	rec = get()
	resp.Data.SalaryByYear = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode GET after PUT: %v", err)
	}
	if len(resp.Data.SalaryByYear) != 2 ||
		resp.Data.SalaryByYear[0].Year != 2027 || resp.Data.SalaryByYear[1].Year != 2030 {
		t.Fatalf("saved salary_by_year = %+v, want 2027 then 2030", resp.Data.SalaryByYear)
	}

	rec = put(`{"salary_by_year":[{"year":2027,"nominal":1},{"year":2027,"nominal":2}]}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PUT duplicate status = %d, want 422 body %s", rec.Code, rec.Body.String())
	}
	rec = get()
	resp.Data.SalaryByYear = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode GET after invalid PUT: %v", err)
	}
	if len(resp.Data.SalaryByYear) != 2 || resp.Data.SalaryByYear[0].Nominal != 3000000 {
		t.Fatalf("invalid PUT overwrote settings: %+v", resp.Data.SalaryByYear)
	}

	rec = put(`{"salary_by_year":"bukan-array"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PUT invalid shape status = %d, want 422 body %s", rec.Code, rec.Body.String())
	}
}
