package system

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hris/internal/core"
	"hris/internal/updater"
)

func do(t *testing.T, fn http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/system/update", nil)
	rec := httptest.NewRecorder()
	fn(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return m
}

func TestStatusDisabled(t *testing.T) {
	h := &handler{deps: &core.Deps{Updater: updater.New(updater.Options{Enabled: false, CurrentVersion: "1.0.0"})}}
	rec := do(t, h.status)
	if rec.Code != 200 {
		t.Fatalf("status code = %d", rec.Code)
	}
	data := decode(t, rec)["data"].(map[string]any)
	if data["enabled"] != false || data["current_version"] != "1.0.0" {
		t.Fatalf("unexpected data: %v", data)
	}
	if _, ok := data["sql_files"].([]any); !ok {
		t.Fatalf("sql_files should be an array, got %T", data["sql_files"])
	}
}

func TestStatusNilUpdater(t *testing.T) {
	h := &handler{deps: &core.Deps{}}
	rec := do(t, h.status)
	if rec.Code != 200 {
		t.Fatalf("status code = %d", rec.Code)
	}
	if decode(t, rec)["data"].(map[string]any)["enabled"] != false {
		t.Fatalf("nil updater should report disabled: %s", rec.Body.String())
	}
}

func TestApplyDisabledAndNotReady(t *testing.T) {
	disabled := &handler{deps: &core.Deps{Updater: updater.New(updater.Options{Enabled: false})}}
	if rec := do(t, disabled.apply); rec.Code != http.StatusBadRequest {
		t.Fatalf("disabled apply status = %d, want 400", rec.Code)
	}
	if rec := do(t, disabled.apply); decode(t, rec)["message"] == nil {
		t.Fatalf("apply error should have message: %s", rec.Body.String())
	}

	notReady := &handler{deps: &core.Deps{Updater: updater.New(updater.Options{
		Enabled: true, ServerURL: "http://127.0.0.1:1", CurrentVersion: "1.0.0",
	})}}
	if rec := do(t, notReady.apply); rec.Code != http.StatusConflict {
		t.Fatalf("not-ready apply status = %d, want 409", rec.Code)
	}
}

func TestCheckReturnsStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"app":"hris","platform":"windows","current":"1.0.0","latest":"","has_update":false,"release":null}`))
	}))
	defer srv.Close()
	svc := updater.New(updater.Options{
		Enabled: true, ServerURL: srv.URL, AppSlug: "hris", Platform: "windows", CurrentVersion: "1.0.0",
	})
	h := &handler{deps: &core.Deps{Updater: svc}}
	rec := do(t, h.check)
	if rec.Code != 200 {
		t.Fatalf("check status = %d body=%s", rec.Code, rec.Body.String())
	}
	data := decode(t, rec)["data"].(map[string]any)
	if data["has_update"] != false || data["phase"] != "idle" {
		t.Fatalf("unexpected check data: %v", data)
	}
}
