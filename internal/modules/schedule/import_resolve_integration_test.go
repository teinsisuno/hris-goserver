package schedule

import (
	"fmt"
	"os"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run TestResolveImportShiftSaturday -v
func TestResolveImportShiftSaturday(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb}}

	nano := time.Now().UnixNano()
	patCode := fmt.Sprintf("IT-RSV-P-%d", nano)
	if err := gdb.Exec(`INSERT INTO sch_work_patterns
		(uuid, code, name, employee_type, sat_type, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Resolve', 'FLEX-SHIFT', 'half', NOW(), NOW())`, patCode).Error; err != nil {
		t.Fatalf("insert pattern: %v", err)
	}
	var patID int64
	gdb.Raw(`SELECT id FROM sch_work_patterns WHERE code = ?`, patCode).Scan(&patID)
	if patID == 0 {
		t.Fatal("pattern id not found")
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM sch_shifts WHERE work_pattern_id = ?`, patID)
		gdb.Exec(`DELETE FROM sch_work_patterns WHERE id = ?`, patID)
	})

	insertShift := func(suffix, external string, weekend bool) int64 {
		code := fmt.Sprintf("IT-RSV-%s-%d", suffix, nano)
		wk := 0
		if weekend {
			wk = 1
		}
		if err := gdb.Exec(`INSERT INTO sch_shifts
			(uuid, work_pattern_id, code, name, external_code, is_weekend, is_active, created_at, updated_at)
			VALUES (UUID(), ?, ?, 'IT Shift', ?, ?, 1, NOW(), NOW())`,
			patID, code, external, wk).Error; err != nil {
			t.Fatalf("insert shift %s: %v", suffix, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM sch_shifts WHERE code = ?`, code).Scan(&id)
		return id
	}

	et := "FLEX-SHIFT"
	pat := &patternLite{ID: patID, Code: patCode, SatType: "half", EmployeeType: &et}

	aID := insertShift("A", "P1", false)
	bID := insertShift("B", "ML4", true)

	// 1. Sabtu: shift cocok (P1) belum weekend, ada weekend shift lain (ML4).
	// Harus memilih A, bukan fallback ke B.
	if got := resolveImportShift(h, "P1", pat, 6); got == nil || got.ID != aID {
		t.Fatalf("Sabtu P1 = %+v, want A id=%d (bukan fallback B id=%d)", got, aID, bID)
	}

	// 2. Setelah ada weekend shift P1 (C), Sabtu memprioritaskan C.
	cID := insertShift("C", "P1", true)
	if got := resolveImportShift(h, "P1", pat, 6); got == nil || got.ID != cID {
		t.Fatalf("Sabtu P1 dengan weekend P1 = %+v, want C id=%d", got, cID)
	}

	// 3. Kode tidak dikenal -> nil (bukan fallback).
	if got := resolveImportShift(h, "NOPE", pat, 6); got != nil {
		t.Fatalf("Sabtu NOPE = %+v, want nil", got)
	}

	// 4. Jumat: exact shift dalam pola (tanpa filter weekend) -> A (id terkecil).
	if got := resolveImportShift(h, "P1", pat, 5); got == nil || got.ID != aID {
		t.Fatalf("Jumat P1 = %+v, want A id=%d", got, aID)
	}

	// 5. Sabtu ML4 -> B.
	if got := resolveImportShift(h, "ML4", pat, 6); got == nil || got.ID != bID {
		t.Fatalf("Sabtu ML4 = %+v, want B id=%d", got, bID)
	}
}
