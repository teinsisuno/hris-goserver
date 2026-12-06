package kasbon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// Run with HRIS_M5_IT=1 against a reachable development database. The test
// picks an unlocked Karyawan Periode member, writes one kasbon row, and removes
// it again. It does not use the HTTP auth middleware; the handler is called
// directly with an authenticated user in the context.
func TestKasbonSaveIndexIntegration(t *testing.T) {
	if os.Getenv("HRIS_M5_IT") != "1" {
		t.Skip("set HRIS_M5_IT=1 to run the MySQL integration test")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	var f struct {
		PayPeriodID int64 `gorm:"column:pay_period_id"`
		WorkBaseID  int64 `gorm:"column:work_base_id"`
		EmployeeID  int64 `gorm:"column:employee_id"`
	}
	err = gdb.Raw(`SELECT m.pay_period_id, m.work_base_id, m.employee_id
		FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		JOIN pay_periods p ON p.id = m.pay_period_id AND p.deleted_at IS NULL
		JOIN work_bases wb ON wb.id = m.work_base_id AND wb.deleted_at IS NULL AND wb.is_active = 1
		WHERE NOT EXISTS (
			SELECT 1 FROM pay_records pr
			WHERE pr.pay_period_id = m.pay_period_id AND pr.employee_id = m.employee_id
			  AND pr.status = 'locked' AND pr.deleted_at IS NULL
		)
		AND NOT EXISTS (
			SELECT 1 FROM employee_kasbon k
			WHERE k.employee_id = m.employee_id AND k.pay_period_id = m.pay_period_id
		)
		ORDER BY m.id DESC LIMIT 1`).Scan(&f).Error
	if err != nil || f.EmployeeID == 0 {
		t.Skip("tidak ada fixture Karyawan Periode yang terbuka dan belum punya kasbon")
	}

	// The fixture starts without a kasbon row, so any row for this pair is
	// created by this test. Delete only the row we created, never pre-existing
	// production data.
	var createdID int64
	wrote := false
	t.Cleanup(func() {
		if !wrote {
			return
		}
		if createdID != 0 {
			gdb.Exec("DELETE FROM employee_kasbon WHERE id = ?", createdID)
			return
		}
		gdb.Exec("DELETE FROM employee_kasbon WHERE employee_id = ? AND pay_period_id = ?", f.EmployeeID, f.PayPeriodID)
	})

	h := &handler{deps: &core.Deps{DB: gdb, Auth: auth.NewManager(gdb)}}
	ctx := auth.WithUser(context.Background(), &auth.User{ID: 1})

	save := func(amount float64, notes any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]any{
			"pay_period_id": f.PayPeriodID,
			"work_base_id":  f.WorkBaseID,
			"items": []any{map[string]any{
				"employee_id": f.EmployeeID,
				"amount":      amount,
				"notes":       notes,
			}},
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/kasbon/save", bytes.NewReader(raw)).WithContext(ctx)
		rec := httptest.NewRecorder()
		h.save(rec, req)
		return rec
	}

	if rec := save(12345.675, "  m5 it  "); rec.Code != http.StatusOK {
		t.Fatalf("save status = %d, body = %s", rec.Code, rec.Body.String())
	}
	wrote = true
	var row struct {
		ID        int64   `gorm:"column:id"`
		Amount    float64 `gorm:"column:amount"`
		Notes     *string `gorm:"column:notes"`
		DeletedAt *string `gorm:"column:deleted_at"`
	}
	if err := gdb.Table("employee_kasbon").
		Select("id, amount, notes, deleted_at").
		Where("employee_id = ? AND pay_period_id = ?", f.EmployeeID, f.PayPeriodID).
		Take(&row).Error; err != nil {
		t.Fatalf("read row: %v", err)
	}
	createdID = row.ID
	if row.Amount != 12345.68 {
		t.Fatalf("amount = %v, want 12345.68", row.Amount)
	}
	if row.Notes == nil || *row.Notes != "m5 it" {
		t.Fatalf("notes = %v, want m5 it", row.Notes)
	}
	if row.DeletedAt != nil {
		t.Fatal("baris baru tidak boleh soft-deleted")
	}
	amounts, err := NewService(gdb).AmountsForPeriod(f.PayPeriodID)
	if err != nil {
		t.Fatalf("service amount: %v", err)
	}
	if got := amounts[f.EmployeeID]; got != 12345.68 {
		t.Fatalf("service amount = %v, want 12345.68", got)
	}

	req := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/api/v1/kasbon?pay_period_id=%d&work_base_id=%d&per_page=200", f.PayPeriodID, f.WorkBaseID), nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.index(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var indexResp struct {
		Locked  bool `json:"locked"`
		Summary struct {
			Members int `json:"members"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &indexResp); err != nil {
		t.Fatalf("decode index: %v", err)
	}
	if indexResp.Locked {
		t.Fatal("fixture harus periode terbuka, locked = true")
	}
	if indexResp.Summary.Members == 0 {
		t.Fatal("summary.members = 0, want > 0")
	}

	if rec := save(0, "diabaikan"); rec.Code != http.StatusOK {
		t.Fatalf("clear status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := gdb.Table("employee_kasbon").
		Select("amount, notes, deleted_at").
		Where("employee_id = ? AND pay_period_id = ?", f.EmployeeID, f.PayPeriodID).
		Take(&row).Error; err != nil {
		t.Fatalf("read cleared row: %v", err)
	}
	if row.DeletedAt == nil {
		t.Fatal("nominal 0 harus soft-delete baris")
	}

	if rec := save(500, nil); rec.Code != http.StatusOK {
		t.Fatalf("restore status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := gdb.Table("employee_kasbon").
		Select("amount, notes, deleted_at").
		Where("employee_id = ? AND pay_period_id = ?", f.EmployeeID, f.PayPeriodID).
		Take(&row).Error; err != nil {
		t.Fatalf("read restored row: %v", err)
	}
	if row.DeletedAt != nil || row.Amount != 500 {
		t.Fatalf("restore = amount %v, deleted_at %v; want 500, NULL", row.Amount, row.DeletedAt)
	}
}

func TestKasbonSaveRejectsLockedPeriodIntegration(t *testing.T) {
	if os.Getenv("HRIS_M5_IT") != "1" {
		t.Skip("set HRIS_M5_IT=1 to run the MySQL integration test")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	var f struct {
		PayPeriodID int64 `gorm:"column:pay_period_id"`
		WorkBaseID  int64 `gorm:"column:work_base_id"`
		EmployeeID  int64 `gorm:"column:employee_id"`
	}
	err = gdb.Raw(`SELECT m.pay_period_id, m.work_base_id, m.employee_id
		FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		JOIN pay_periods p ON p.id = m.pay_period_id AND p.deleted_at IS NULL
		JOIN work_bases wb ON wb.id = m.work_base_id AND wb.deleted_at IS NULL AND wb.is_active = 1
		JOIN pay_records pr ON pr.pay_period_id = m.pay_period_id AND pr.employee_id = m.employee_id
		  AND pr.status = 'locked' AND pr.deleted_at IS NULL
		LIMIT 1`).Scan(&f).Error
	if err != nil || f.EmployeeID == 0 {
		t.Skip("tidak ada fixture payroll terkunci")
	}

	h := &handler{deps: &core.Deps{DB: gdb, Auth: auth.NewManager(gdb)}}
	ctx := auth.WithUser(context.Background(), &auth.User{ID: 1})
	raw, _ := json.Marshal(map[string]any{
		"pay_period_id": f.PayPeriodID,
		"work_base_id":  f.WorkBaseID,
		"items": []any{map[string]any{
			"employee_id": f.EmployeeID,
			"amount":      100,
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kasbon/save", bytes.NewReader(raw)).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.save(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("locked save status = %d, want 403; body = %s", rec.Code, rec.Body.String())
	}
}

func TestKasbonSaveRejectsInactiveWorkBaseIntegration(t *testing.T) {
	if os.Getenv("HRIS_M5_IT") != "1" {
		t.Skip("set HRIS_M5_IT=1 to run the MySQL integration test")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	var f struct {
		PayPeriodID int64 `gorm:"column:pay_period_id"`
		WorkBaseID  int64 `gorm:"column:work_base_id"`
		EmployeeID  int64 `gorm:"column:employee_id"`
	}
	err = gdb.Raw(`SELECT m.pay_period_id, m.work_base_id, m.employee_id
		FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		JOIN pay_periods p ON p.id = m.pay_period_id AND p.deleted_at IS NULL
		JOIN work_bases wb ON wb.id = m.work_base_id AND wb.deleted_at IS NULL AND wb.is_active = 0
		LIMIT 1`).Scan(&f).Error
	if err != nil || f.EmployeeID == 0 {
		t.Skip("tidak ada fixture work base nonaktif")
	}

	h := &handler{deps: &core.Deps{DB: gdb, Auth: auth.NewManager(gdb)}}
	ctx := auth.WithUser(context.Background(), &auth.User{ID: 1})
	raw, _ := json.Marshal(map[string]any{
		"pay_period_id": f.PayPeriodID,
		"work_base_id":  f.WorkBaseID,
		"items": []any{map[string]any{
			"employee_id": f.EmployeeID,
			"amount":      100,
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kasbon/save", bytes.NewReader(raw)).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.save(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("inactive work base status = %d, want 422; body = %s", rec.Code, rec.Body.String())
	}
}
