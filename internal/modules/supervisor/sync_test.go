package supervisor

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestMergeDecisionPreservesHRModifiedRows(t *testing.T) {
	cases := []struct {
		hrModified bool
		exists     bool
		want       string
	}{
		{true, true, "skip"},
		{false, true, "update"},
		{false, false, "insert"},
		{true, false, "insert"},
	}
	for _, c := range cases {
		if got := mergeDecision(c.hrModified, c.exists); got != c.want {
			t.Errorf("mergeDecision(%v,%v) = %q, want %q", c.hrModified, c.exists, got, c.want)
		}
	}
}

func TestWriteGuardRejectsUserWithoutPermission(t *testing.T) {
	h := write("manage supervisor data")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/supervisor/update-data", nil)
	req = req.WithContext(auth.WithUser(req.Context(), &auth.User{
		ID: 5, Name: "Rina", Permissions: []string{"view supervisor employees"},
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}

	ok := write("manage supervisor data")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/supervisor/update-data", nil)
	req2 = req2.WithContext(auth.WithUser(req2.Context(), &auth.User{
		ID: 6, Name: "HR", Permissions: []string{"manage supervisor data"},
	}))
	rec2 := httptest.NewRecorder()
	ok.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec2.Code)
	}
}

// Pastikan handler punya deps tanpa DB tidak dipanggil di test unit murni.
var _ = &handler{deps: &core.Deps{}}
