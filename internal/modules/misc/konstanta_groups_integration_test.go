package misc

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestKonstantaUsageAndGuards(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	contracts := findKonstantaGroup("contract_type")
	_, total, err := h.konstantaUsageBy(contracts, "pkwt")
	if err != nil {
		t.Fatalf("usage pkwt: %v", err)
	}
	if total == 0 {
		t.Errorf("usage pkwt = 0, want > 0")
	}
	if _, total, err = h.konstantaUsageBy(contracts, "zz_tidak_ada"); err != nil || total != 0 {
		t.Errorf("usage kode tak dikenal = %d, %v", total, err)
	}

	var statusID int64
	gdb.Raw("SELECT id FROM konstanta WHERE grup = 'employment_status' AND kode = 'permanent'").Scan(&statusID)
	if statusID == 0 {
		t.Fatal("permanent tidak ada di DB uji")
	}
	if _, herr := h.findKonstantaInGroup(contracts, statusID); herr == nil || herr.status != http.StatusNotFound {
		t.Errorf("baris dari grup lain harus 404, got %+v", herr)
	}

	// Kode tidak bisa diubah.
	updateRouter := chi.NewRouter()
	updateRouter.Put("/api/v1/konstanta/groups/{grup}/{id}", h.konstantaGroupUpdate)
	req := httptest.NewRequest(http.MethodPut,
		fmt.Sprintf("/api/v1/konstanta/groups/employment_status/%d", statusID),
		strings.NewReader(`{"kode":"zz_lain","label":"Tetap"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	updateRouter.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("ubah kode = %d, want 422 (%s)", rec.Code, rec.Body.String())
	}

	// Store mengembalikan baris yang benar (lookup lewat uuid, bukan LAST_INSERT_ID).
	code := fmt.Sprintf("zz_uji_%d", time.Now().UnixNano())
	createRouter := chi.NewRouter()
	createRouter.Post("/api/v1/konstanta/groups/{grup}", h.konstantaGroupStore)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/konstanta/groups/employment_status",
		strings.NewReader(fmt.Sprintf(`{"kode":%q,"label":"ZZ Uji","warna":"neutral"}`, code)))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(auth.WithUser(req.Context(), &auth.User{ID: 1}))
	rec = httptest.NewRecorder()
	createRouter.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"kode":"`+code+`"`) {
		t.Errorf("respons create tidak memuat kode yang dibuat: %s", rec.Body.String())
	}
	gdb.Exec("DELETE FROM konstanta WHERE grup = 'employment_status' AND kode = ?", code)
}
