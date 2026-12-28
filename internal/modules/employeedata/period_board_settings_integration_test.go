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

func TestPeriodBoardSettings(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	gdb.Exec("DELETE FROM system_settings WHERE `key` = 'period_member_board'")
	t.Cleanup(func() {
		gdb.Exec("DELETE FROM system_settings WHERE `key` = 'period_member_board'")
	})

	get := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/employees/grouping/period/settings", nil)
		rec := httptest.NewRecorder()
		h.periodBoardSettingsGet(rec, req)
		return rec
	}
	put := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/employees/grouping/period/settings",
			strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.periodBoardSettingsPut(rec, req)
		return rec
	}

	rec := get()
	if rec.Code != http.StatusOK {
		t.Fatalf("GET default status = %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			DisplayGroupLabel string           `json:"display_group_label"`
			DisplayTabs       []map[string]any `json:"display_tabs"`
			DefaultBankName   string           `json:"default_bank_name"`
			Labels            []string         `json:"labels"`
			Masters           []map[string]any `json:"masters"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if resp.Data.DisplayGroupLabel != "MANAJEMEN GAJI" || resp.Data.DisplayTabs == nil || len(resp.Data.DisplayTabs) != 0 {
		t.Fatalf("default settings = %+v", resp.Data)
	}
	if resp.Data.DefaultBankName != "UOB" {
		t.Fatalf("default bank = %q, want UOB", resp.Data.DefaultBankName)
	}

	rec = put(`{"display_group_label":"MANAJEMEN GAJI","default_bank_name":"BCA","display_tabs":[{"id":"v1","name":"Harian","codes":["A"]}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d body %s", rec.Code, rec.Body.String())
	}
	rec = get()
	resp.Data.DisplayTabs = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode GET after PUT: %v", err)
	}
	if len(resp.Data.DisplayTabs) != 1 || resp.Data.DisplayTabs[0]["name"] != "Harian" {
		t.Fatalf("saved tabs = %+v, want 1 tab Harian", resp.Data.DisplayTabs)
	}
	if resp.Data.DefaultBankName != "BCA" {
		t.Fatalf("saved default bank = %q, want BCA", resp.Data.DefaultBankName)
	}

	rec = put(`{"display_group_label":"MANAJEMEN GAJI","display_tabs":"bukan-array"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PUT invalid display_tabs status = %d, want 422 body %s", rec.Code, rec.Body.String())
	}
}
