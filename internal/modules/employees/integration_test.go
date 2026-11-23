package employees

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestManualEndpoints is a development smoke test against the real hris_go
// database. Run with: HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestManualEndpoints -v
func TestManualEndpoints(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	deps := &core.Deps{DB: gdb, Cfg: cfg, Auth: auth.NewManager(gdb)}

	token, err := deps.Auth.CreateToken(1, "manual-test", time.Hour)
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	defer deps.Auth.DeleteToken(token)

	r := chi.NewRouter()
	Mount(r, deps)
	srv := httptest.NewServer(r)
	defer srv.Close()

	do := func(method, path string, body []byte, contentType string) (int, string, http.Header) {
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(raw), res.Header
	}

	check := func(method, path string, body []byte, ct string) map[string]any {
		status, raw, _ := do(method, path, body, ct)
		t.Logf("%s %s -> %d %s", method, path, status, truncate(raw, 700))
		if status >= 500 {
			t.Errorf("%s %s returned %d", method, path, status)
		}
		var parsed map[string]any
		_ = json.Unmarshal([]byte(raw), &parsed)
		return parsed
	}

	check("GET", "/api/v1/employees?work_base_id=1&per_page=3", nil, "")
	check("GET", "/api/v1/employees/stats?work_base_id=1", nil, "")
	check("GET", "/api/v1/employees/options", nil, "")
	check("GET", "/api/v1/employees/options?active_only=1", nil, "")
	check("GET", "/api/v1/employees?all_work_bases=1&per_page=1", nil, "")
	check("GET", "/api/v1/employees", nil, "")
	check("GET", "/api/v1/employees/placement", nil, "")
	check("GET", "/api/v1/employees/ordering", nil, "")
	check("GET", "/api/v1/employees/import/columns", nil, "")
	check("GET", "/api/v1/employees/management?work_base_id=1", nil, "")
	check("GET", "/api/v1/employees/1", nil, "")
	check("GET", "/api/v1/employees/1/work-histories", nil, "")
	check("GET", "/api/v1/employees/1/position-histories", nil, "")
	check("GET", "/api/v1/employees/1/families", nil, "")
	check("GET", "/api/v1/employees/1/documents", nil, "")

	// Pick an employee that already has a termination for the filters/stats check.
	var terminatedID int64
	gdb.Raw("SELECT employee_id FROM employee_terminations WHERE deleted_at IS NULL ORDER BY id LIMIT 1").Scan(&terminatedID)
	if terminatedID > 0 {
		check("GET", fmt.Sprintf("/api/v1/employees/%d/terminations", terminatedID), nil, "")
		check("GET", fmt.Sprintf("/api/v1/employees/%d/terminations?termination_type=resign&approval_status=approved", terminatedID), nil, "")
	}

	// Export must be a real xlsx response.
	status, _, headers := do("GET", "/api/v1/employees/export?work_base_id=1", nil, "")
	t.Logf("GET export -> %d %s", status, headers.Get("Content-Type"))
	if status != 200 {
		t.Errorf("export status %d", status)
	}

	// ── Disposable employee: create, move, correct, terminate, cancel, delete ──
	nik := fmt.Sprintf("99%014d", time.Now().UnixNano()%100000000000000)
	payload := map[string]any{
		"name": "ZZ Test Employees", "nik": nik, "gender": "L",
		"work_base_id": 1, "department_id": 1, "position_id": 1,
		"employment_status": "contract", "join_date": "2026-01-05",
		"families": []map[string]any{{
			"name": "ZZ Child", "relation": "child", "gender": "P",
		}},
	}
	body, _ := json.Marshal(payload)
	created := check("POST", "/api/v1/employees", body, "application/json")
	employeeID := int64(0)
	if data, ok := created["data"].(map[string]any); ok {
		employeeID = asInt64(data["id"])
	}
	if employeeID == 0 {
		t.Fatalf("employee was not created: %v", created)
	}

	check("GET", fmt.Sprintf("/api/v1/employees/%d", employeeID), nil, "")
	check("PATCH", fmt.Sprintf("/api/v1/employees/%d/toggle-status", employeeID), nil, "")
	check("PATCH", fmt.Sprintf("/api/v1/employees/%d/toggle-status", employeeID), nil, "")

	upd, _ := json.Marshal(map[string]any{
		"name": "ZZ Test Employees Updated", "nik": nik, "gender": "L",
		"phone": "081200000000", "bank_name": "BCA",
	})
	check("PUT", fmt.Sprintf("/api/v1/employees/%d", employeeID), upd, "application/json")

	fam, _ := json.Marshal(map[string]any{"name": "ZZ Spouse", "relation": "spouse", "gender": "P"})
	famRes := check("POST", fmt.Sprintf("/api/v1/employees/%d/families", employeeID), fam, "application/json")
	famID := int64(0)
	if d, ok := famRes["data"].(map[string]any); ok {
		famID = asInt64(d["id"])
	}
	if famID > 0 {
		famUpd, _ := json.Marshal(map[string]any{"name": "ZZ Spouse Updated", "relation": "spouse", "gender": "P", "is_dependent": true})
		check("PUT", fmt.Sprintf("/api/v1/employees/%d/families/%d", employeeID, famID), famUpd, "application/json")
		check("DELETE", fmt.Sprintf("/api/v1/employees/%d/families/%d", employeeID, famID), nil, "")
	}

	docPath := writeTestPDF(t)
	defer os.Remove(docPath)
	docCreateStatus, docCreateRaw, _ := postMultipart(t, srv.URL+fmt.Sprintf("/api/v1/employees/%d/documents", employeeID), token,
		map[string]string{"title": "ZZ KTP", "document_type": "ktp"}, docPath)
	t.Logf("POST documents -> %d %s", docCreateStatus, truncate(docCreateRaw, 400))
	var docRes map[string]any
	_ = json.Unmarshal([]byte(docCreateRaw), &docRes)
	if d, ok := docRes["data"].(map[string]any); ok {
		docID := asInt64(d["id"])
		if docID > 0 {
			verify, _ := json.Marshal(map[string]any{"status": "verified"})
			check("POST", fmt.Sprintf("/api/v1/employees/%d/documents/%d/verify", employeeID, docID), verify, "application/json")
			docStatus, _, docHeaders := do("GET", fmt.Sprintf("/api/v1/employees/%d/documents/%d/download", employeeID, docID), nil, "")
			t.Logf("GET document download -> %d %s", docStatus, docHeaders.Get("Content-Disposition"))
			check("DELETE", fmt.Sprintf("/api/v1/employees/%d/documents/%d", employeeID, docID), nil, "")
		}
	}

	place, _ := json.Marshal(map[string]any{"changes": []map[string]any{{"employee_id": employeeID, "work_base_id": nil}}})
	check("POST", "/api/v1/employees/placement", place, "application/json")
	placeBack, _ := json.Marshal(map[string]any{"changes": []map[string]any{{"employee_id": employeeID, "work_base_id": 1}}})
	check("POST", "/api/v1/employees/placement", placeBack, "application/json")

	reorder, _ := json.Marshal(map[string]any{"ordered_ids": []int64{employeeID}})
	check("POST", "/api/v1/employees/ordering/reorder", reorder, "application/json")

	move, _ := json.Marshal(map[string]any{
		"change_reason": "promotion", "effective_date": "2026-03-01", "position_id": 2,
	})
	check("POST", fmt.Sprintf("/api/v1/employees/%d/movements", employeeID), move, "application/json")

	var histID int64
	gdb.Raw("SELECT id FROM employee_work_histories WHERE employee_id = ? AND deleted_at IS NULL ORDER BY id LIMIT 1", employeeID).Scan(&histID)
	correct, _ := json.Marshal(map[string]any{"notes": "koreksi uji"})
	check("PATCH", fmt.Sprintf("/api/v1/employees/%d/work-histories/%d", employeeID, histID), correct, "application/json")

	term, _ := json.Marshal(map[string]any{
		"termination_type": "resign", "termination_date": "2026-06-01", "effective_date": "2026-06-30",
		"reason": "uji", "clearance_asset": true,
	})
	check("POST", fmt.Sprintf("/api/v1/employees/%d/terminations", employeeID), term, "application/json")
	var termID int64
	gdb.Raw("SELECT id FROM employee_terminations WHERE employee_id = ? AND deleted_at IS NULL ORDER BY id DESC LIMIT 1", employeeID).Scan(&termID)
	if termID > 0 {
		check("GET", fmt.Sprintf("/api/v1/employees/%d/terminations", employeeID), nil, "")
		termUpd, _ := json.Marshal(map[string]any{
			"termination_type": "resign", "termination_date": "2026-06-01", "effective_date": "2026-06-30",
			"reason": "uji diubah",
		})
		check("PUT", fmt.Sprintf("/api/v1/employees/%d/terminations/%d", employeeID, termID), termUpd, "application/json")
		gdb.Exec("UPDATE employee_terminations SET approval_status = 'pending' WHERE id = ?", termID)
		check("POST", fmt.Sprintf("/api/v1/employees/%d/terminations/%d/approve", employeeID, termID), []byte("{}"), "application/json")
		gdb.Exec("UPDATE employee_terminations SET approval_status = 'pending' WHERE id = ?", termID)
		reject, _ := json.Marshal(map[string]any{"reason": "uji tolak"})
		check("POST", fmt.Sprintf("/api/v1/employees/%d/terminations/%d/reject", employeeID, termID), reject, "application/json")
		gdb.Exec("UPDATE employee_terminations SET approval_status = 'approved' WHERE id = ?", termID)
		check("DELETE", fmt.Sprintf("/api/v1/employees/%d/terminations/%d", employeeID, termID), nil, "")
	}

	// ── Import preview + commit ──────────────────────────────────────────
	xlsxPath := writeTestXLSX(t, nik)
	defer os.Remove(xlsxPath)
	status, raw, _ := postFile(t, srv.URL+"/api/v1/employees/import/preview", token, xlsxPath)
	t.Logf("POST import/preview -> %d %s", status, truncate(raw, 900))
	var preview map[string]any
	_ = json.Unmarshal([]byte(raw), &preview)
	if status == 200 {
		if data, ok := preview["data"].(map[string]any); ok {
			importToken, _ := data["token"].(string)
			if importToken != "" {
				storeBody, _ := json.Marshal(map[string]any{"token": importToken})
				check("POST", "/api/v1/employees/import", storeBody, "application/json")
			}
		}
	} else {
		t.Errorf("import preview failed: %s", raw)
	}

	check("DELETE", fmt.Sprintf("/api/v1/employees/%d", employeeID), nil, "")
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

func postFile(t *testing.T, url, token, path string) (int, string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "test.xlsx")
	if err != nil {
		return 0, "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	_, _ = io.Copy(part, f)
	_ = writer.Close()

	req, _ := http.NewRequest("POST", url, &buf)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw), nil
}

func writeTestXLSX(t *testing.T, existingNik string) string {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetSheetRow(sheet, "A1", &exportHeaders)
	nik := fmt.Sprintf("98%014d", time.Now().UnixNano()%100000000000000)
	_ = f.SetSheetRow(sheet, "A2", &[]any{
		"", "ZZ Import Satu", "L", nik, "Bandung", "1990-01-02", "Islam", "O",
		"Jl Uji", "OPERATOR AUTOPRINT", "", "", "", "2026-02-01", "PKWT", "MONTHLY",
		"BCA", "123456", "ZZ Import Satu", "", "", "", "ANAK", "ZZ Anak", "P", "0812",
		"", "", "", "TK/0",
	})
	path := os.TempDir() + "/hris-import-test.xlsx"
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("xlsx: %v", err)
	}
	return path
}

func writeTestPDF(t *testing.T) string {
	path := os.TempDir() + "/hris-doc-test.pdf"
	content := "%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("pdf: %v", err)
	}
	return path
}

func postMultipart(t *testing.T, url, token string, fields map[string]string, filePath string) (int, string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = writer.WriteField(k, v)
	}
	part, err := writer.CreateFormFile("file", filepath.Base(filePath))
	if err != nil {
		return 0, "", err
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return 0, "", err
	}
	_, _ = part.Write(data)
	_ = writer.Close()
	req, _ := http.NewRequest("POST", url, &buf)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw), nil
}
