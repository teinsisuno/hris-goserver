package detect

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	"hris/internal/modules/detect/engine"
)

func TestSessionsMatrixShape(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}, store: NewStore(gdb), cfg: engine.DefaultConfig()}
	_ = h.store.EnsureSchema()
	uuid := seedDetectRun(t, gdb, "2026-10-01", "08:00:00", "17:00:00")
	h.executeRun(uuid)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/detect/sessions?run_id="+uuid, nil)
	rr := httptest.NewRecorder()
	h.detectSessions(rr, req)
	if rr.Code != 200 {
		t.Fatalf("code = %d body=%s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if _, ok := body["dates"]; !ok {
		t.Fatalf("no dates: %v", body)
	}
	if _, ok := body["data"]; !ok {
		t.Fatalf("no data: %v", body)
	}
}
