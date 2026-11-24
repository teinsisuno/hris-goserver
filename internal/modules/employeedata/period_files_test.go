package employeedata

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"hris/internal/core"
)

// Regression: "Update dari file" on the salary period board must list the same
// folder the File Manager writes to. It used to derive its root from StorageDir,
// so a file uploaded (or deleted) in File Manager was invisible here while stale
// copies elsewhere kept being listed and imported.
func TestGroupingPeriodFilesReadsFileManagerDir(t *testing.T) {
	fmDir := t.TempDir()
	storageDir := filepath.Join(t.TempDir(), "app", "public")
	if err := os.WriteFile(filepath.Join(fmDir, "rekap.xlsx"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FILE_MANAGER_DIR", fmDir)
	t.Setenv("STORAGE_DIR", storageDir)

	h := &handler{deps: &core.Deps{}}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/employees/grouping/period/files?search=rekap", nil)
	rec := httptest.NewRecorder()
	h.groupingPeriodFiles(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Data struct {
			Files []struct {
				Name string `json:"name"`
				Path string `json:"path"`
			} `json:"files"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (body = %s)", err, rec.Body.String())
	}
	if len(body.Data.Files) != 1 || body.Data.Files[0].Name != "rekap.xlsx" {
		t.Fatalf("files = %+v, want rekap.xlsx from FILE_MANAGER_DIR", body.Data.Files)
	}
}
