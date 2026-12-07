package bpjs

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestConfigCRUDRollback exercises config create/duplicate/activate/delete
// against the development database inside a transaction and rolls it back.
//
// HRIS_BPJS_IT=1 go test ./internal/modules/bpjs -run TestConfigCRUDRollback -v
func TestConfigCRUDRollback(t *testing.T) {
	if os.Getenv("HRIS_BPJS_IT") != "1" {
		t.Skip("set HRIS_BPJS_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	h := &handler{deps: &core.Deps{DB: tx}, read: NewReadService(tx)}

	post := func(path string, body map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		rec := httptest.NewRecorder()
		h.configStore(rec, req)
		return rec
	}

	const effective = "2030-01-01"
	created := post("/api/v1/settings/bpjs-configs", map[string]any{
		"effective_date": effective,
		"jht_employer":   3.7, "jht_employee": 2.0,
		"jkk": 0.24, "jkm": 0.30,
		"jp_employer": 2.0, "jp_employee": 1.0,
		"kesehatan_employer": 4.0, "kesehatan_employee": 1.0,
		"max_wage_cap": 12_000_000,
		"description":  "M8 integration test",
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", created.Code, created.Body.String())
	}
	var createdBody struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	id := createdBody.Data.ID
	if id == 0 {
		t.Fatal("create tidak mengembalikan id")
	}

	duplicate := post("/api/v1/settings/bpjs-configs", map[string]any{
		"effective_date": effective,
	})
	if duplicate.Code != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate date status = %d, want 422", duplicate.Code)
	}

	// Active configs cannot be deleted.
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/settings/bpjs-configs/"+itoa(id), nil)
	req = withRouteParams(req, map[string]string{"id": itoa(id)})
	rec := httptest.NewRecorder()
	h.configDestroy(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("delete active status = %d, want 422", rec.Code)
	}

	// Deactivate, then delete.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/settings/bpjs-configs/"+itoa(id)+"/deactivate", nil)
	req = withRouteParams(req, map[string]string{"id": itoa(id)})
	rec = httptest.NewRecorder()
	h.configDeactivate(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("deactivate status = %d, body = %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/settings/bpjs-configs/"+itoa(id), nil)
	req = withRouteParams(req, map[string]string{"id": itoa(id)})
	rec = httptest.NewRecorder()
	h.configDestroy(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

func withRouteParams(r *http.Request, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	for key, value := range params {
		rctx.URLParams.Add(key, value)
	}
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}
