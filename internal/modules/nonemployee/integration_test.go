package nonemployee

import (
	"bytes"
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

// HRIS_NE_IT=1 go test ./internal/modules/nonemployee -run TestMasterAndIncomeRollback -v
func TestMasterAndIncomeRollback(t *testing.T) {
	if os.Getenv("HRIS_NE_IT") != "1" {
		t.Skip("set HRIS_NE_IT=1 to run against the development database")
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

	h := &handler{deps: &core.Deps{DB: tx}}

	call := func(method, path string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		rec := httptest.NewRecorder()
		switch {
		case method == http.MethodPost && path == "/api/v1/non-employees":
			h.store(rec, req)
		case method == http.MethodPost && path == "/api/v1/non-employees/pph/incomes":
			h.incomeStore(rec, req)
		case method == http.MethodPost && path == "/api/v1/non-employees/pph/recalculate":
			h.pphRecalculate(rec, req)
		default:
			t.Fatalf("call %s %s tidak didukung", method, path)
		}
		return rec
	}

	// Master tanpa work base ditolak.
	missingWB := call(http.MethodPost, "/api/v1/non-employees", map[string]any{
		"name": "M9 Tanpa Buku", "category": "freelance",
	})
	if missingWB.Code != http.StatusUnprocessableEntity {
		t.Fatalf("master tanpa work base = %d, want 422: %s", missingWB.Code, missingWB.Body.String())
	}

	created := call(http.MethodPost, "/api/v1/non-employees", map[string]any{
		"name": "M9 Integration", "category": "freelance", "work_base_id": 1,
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create master = %d, body = %s", created.Code, created.Body.String())
	}
	var masterResp struct {
		Data struct {
			ID   int64  `json:"id"`
			Code string `json:"code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &masterResp); err != nil {
		t.Fatalf("decode master: %v", err)
	}
	if masterResp.Data.ID == 0 || !strings.HasPrefix(masterResp.Data.Code, "NE-") {
		t.Fatalf("master response = %#v", masterResp)
	}

	incomeBody := map[string]any{
		"non_employee_id": masterResp.Data.ID,
		"period_id":       10,
		"work_base_id":    1,
		"honorarium":      1_000_000,
	}
	income := call(http.MethodPost, "/api/v1/non-employees/pph/incomes", incomeBody)
	if income.Code != http.StatusCreated {
		t.Fatalf("create income = %d, body = %s", income.Code, income.Body.String())
	}
	var incomeResp struct {
		Data struct {
			ID         int64 `json:"id"`
			WorkBaseID int64 `json:"work_base_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(income.Body.Bytes(), &incomeResp); err != nil {
		t.Fatalf("decode income: %v", err)
	}
	if incomeResp.Data.WorkBaseID != 1 {
		t.Fatalf("income work_base = %d, want 1", incomeResp.Data.WorkBaseID)
	}

	duplicate := call(http.MethodPost, "/api/v1/non-employees/pph/incomes", incomeBody)
	if duplicate.Code != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate income = %d, want 422: %s", duplicate.Code, duplicate.Body.String())
	}

	recalc := call(http.MethodPost, "/api/v1/non-employees/pph/recalculate", map[string]any{
		"period_id": 10, "work_base_id": 1,
	})
	if recalc.Code != http.StatusOK {
		t.Fatalf("recalculate = %d, body = %s", recalc.Code, recalc.Body.String())
	}

	var workBaseID int64
	if err := tx.Table("non_employee_incomes").Select("work_base_id").
		Where("id = ?", incomeResp.Data.ID).Scan(&workBaseID).Error; err != nil {
		t.Fatalf("read income: %v", err)
	}
	if workBaseID != 1 {
		t.Fatalf("work_base setelah recalculate = %d, want 1", workBaseID)
	}
}
