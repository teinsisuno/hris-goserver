# Tambah Periode Lampau Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** HR can insert an older placement period into `employee_work_histories` without touching the current period, with tenure entered by HR.

**Architecture:** A new service `recordHistorical` inserts one non-overlapping past period with `change_reason = historical`; a new HTTP endpoint and Vue modal expose it. `deletePeriod` is relaxed only for historical rows. Existing Rekrutmen/Pergerakan/Koreksi behavior is untouched.

**Tech Stack:** Go 1.27.1, chi v5, GORM/MySQL, Vue 3 + Vite, existing `useApi`/selection components.

**Spec:** `docs/superpowers/specs/2026-11-28-tambah-periode-lampau-design.md`

## Global Constraints

- Permission for the new endpoint: `manage employee movements`.
- `change_reason` code is exactly `historical`; label **"Periode Historis"**.
- `end_date` is required for a historical period; `end_date >= start_date`.
- Overlapping periods are rejected; gaps are allowed.
- Tenure is manual: if `tenure_start_date` is empty it becomes `start_date`; it must not be after `start_date`.
- Server never inherits or rewrites another period's tenure.
- Historical delete is allowed even with a successor and skips data blockers; non-historical delete rules stay unchanged.
- Historical insert is allowed for inactive employees.
- Do not touch `employee_contracts`, `sch_employee_shift_rosters`, payroll, or attendance.
- Frontend form has no `change_reason` field; tenure starts empty.

## Review Focus

- A period whose `end_date` equals the successor's `start_date` must be rejected as an overlap.
- An empty `end_date` must be rejected, never treated as an open-ended period.
- `tenure_start_date` after `start_date` must be rejected; empty tenure must become `start_date`.
- Deleting a historical period with a successor must succeed; deleting a non-historical middle period must still fail.
- An inactive employee must still accept a historical period.
- HL and gap > 2 months are UI warnings only; the server must not enforce them.

---

### Task 1: Seed the `historical` change reason

**Files:**
- Modify: `internal/db/konstanta_seed.go` (the `change_reason` block, around lines 44-55)
- Test: `internal/db/konstanta_seed_test.go`

**Interfaces:**
- Produces: seed row `{"change_reason", "historical", "Periode Historis", 5, "neutral"}` available to `loadAllKonstanta` / `labelFor`.

- [ ] **Step 1: Update the seed test (failing)**

In `internal/db/konstanta_seed_test.go`, change `"change_reason": 12` to `"change_reason": 13`, change total `39` to `40`, and after the `for _, s := range konstantaSeeds` loop add:

```go
if !seen["change_reason\x00historical"] {
    t.Error("change_reason/historical tidak ada di seed")
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/db -run TestKonstantaSeedsValid -v`
Expected: FAIL with `change_reason = 12, want 13` / `total = 39, want 40` / missing historical.

- [ ] **Step 3: Add the seed row**

In `internal/db/konstanta_seed.go`, inside the `change_reason` rows add:

```go
{"change_reason", "historical", "Periode Historis", 5, "neutral"},
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/db -run TestKonstantaSeedsValid -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/db/konstanta_seed.go internal/db/konstanta_seed_test.go
git commit -m "feat(konstanta): alasan perubahan historical untuk periode lampau"
```

---

### Task 2: Backend insert historical period

**Files:**
- Create: `internal/modules/employees/workhistory_historical.go`
- Modify: `internal/modules/employees/module.go` (inside the `manage employee movements` group, around lines 108-115)
- Test: `internal/modules/employees/workhistory_historical_integration_test.go`

**Interfaces:**
- Consumes: `lockEmployee(tx, id)`, `assertNoOverlap(tx, employeeID, start, end, ignoreID, field)`, `insertWorkHistory(tx, employeeID, values, actor)`, `workHistoryData(p)`, `validateWorkFields(data)`, `validateRefIDs(data)`, `employeeOr404`, `historyOne(row)`, `loadPeriod(id)`.
- Produces:
  - `func (h *handler) recordHistorical(employeeID int64, data map[string]any, actor int64) (int64, error)`
  - `func (h *handler) workHistoryHistoricalStore(w http.ResponseWriter, r *http.Request)`
  - Route `POST /api/v1/employees/{employee}/work-histories/historical`.

- [ ] **Step 1: Write the failing integration test**

Create `internal/modules/employees/workhistory_historical_integration_test.go`:

```go
package employees

import (
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// Task 3 adds `database/sql` to this import block for sql.NullTime.

type historicalFixture struct {
	id      int64
	cleanup func()
}

func newHistoricalFixture(t *testing.T, gdb *gorm.DB) historicalFixture {
	t.Helper()
	code := fmt.Sprintf("ZZHIST%d", time.Now().UnixNano())
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (UUID(), ?, ?, 1, NOW(), NOW())`, code, "ZZ Historical Test").Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&id)
	if id == 0 {
		t.Fatal("test employee not found")
	}
	return historicalFixture{id: id, cleanup: func() {
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, id)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, id)
	}}
}

func TestRecordHistoricalPeriod(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	if _, err := db.SeedKonstanta(gdb); err != nil {
		t.Fatalf("seed konstanta: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newHistoricalFixture(t, gdb)
	defer fx.cleanup()

	if _, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-25", "employment_status": "contract", "contract_type": "pkwt",
	}, 1); err != nil {
		t.Fatalf("initial period: %v", err)
	}

	rejected := []struct {
		name string
		data map[string]any
	}{
		{"end date required", map[string]any{
			"start_date": "2026-04-08", "employment_status": "contract",
		}},
		{"overlap at successor start", map[string]any{
			"start_date": "2026-04-08", "end_date": "2026-06-25", "employment_status": "contract",
		}},
		{"tenure after start", map[string]any{
			"start_date": "2026-04-08", "end_date": "2026-06-24",
			"employment_status": "contract", "tenure_start_date": "2026-05-01",
		}},
	}
	for _, tc := range rejected {
		if _, err := h.recordHistorical(fx.id, tc.data, 1); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}

	id, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2026-04-08", "end_date": "2026-06-24",
		"employment_status": "contract", "contract_type": "harian_lepas",
	}, 1)
	if err != nil {
		t.Fatalf("blank-tenure historical insert: %v", err)
	}
	row := h.loadPeriod(id)
	if row.TenureStartDate != "2026-04-08" {
		t.Errorf("tenure = %q, want start_date 2026-04-08", row.TenureStartDate)
	}
	if row.ChangeReason != "historical" {
		t.Errorf("change_reason = %q, want historical", row.ChangeReason)
	}

	manualID, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2021-06-24", "end_date": "2026-04-07",
		"employment_status": "contract", "contract_type": "pkwt",
		"tenure_start_date": "2021-06-24",
	}, 1)
	if err != nil {
		t.Fatalf("manual-tenure historical insert: %v", err)
	}
	if got := h.loadPeriod(manualID).TenureStartDate; got != "2021-06-24" {
		t.Errorf("manual tenure = %q, want 2021-06-24", got)
	}
}

func TestHistoricalPeriodAllowsInactiveAndHL(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newHistoricalFixture(t, gdb)
	defer fx.cleanup()

	if _, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-25", "employment_status": "contract", "contract_type": "pkwt",
	}, 1); err != nil {
		t.Fatalf("initial period: %v", err)
	}
	if err := gdb.Exec(`UPDATE employees SET is_active = 0 WHERE id = ?`, fx.id).Error; err != nil {
		t.Fatalf("deactivate test employee: %v", err)
	}

	// HL and an earlier tenure are guidance for HR, not a server rule: both are accepted.
	if _, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2026-04-08", "end_date": "2026-06-24",
		"employment_status": "contract", "contract_type": "harian_lepas",
		"tenure_start_date": "2021-06-24",
	}, 1); err != nil {
		t.Fatalf("inactive/HL historical insert: %v", err)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestRecordHistoricalPeriod -v`
Expected: FAIL to compile with `h.recordHistorical undefined`.

- [ ] **Step 3: Implement `recordHistorical` and the handler**

Create `internal/modules/employees/workhistory_historical.go` with:

`recordHistorical` must, inside one transaction:
1. `lockEmployee(tx, employeeID)`.
2. Require valid `start_date`; `end_date` required and `>= start_date`.
3. Call `assertNoOverlap(tx, employee.ID, start, end, 0, "start_date")`.
4. Require `employment_status` in `activeEmploymentStatuses`.
5. Tenure: empty → `start`; invalid → reject; `> start` → reject with `"Acuan masa kerja tidak boleh setelah tanggal mulai periode."`.
6. Insert via `insertWorkHistory` with keys: `company_id`, `work_base_id`, `department_id`, `position_id`, `salary_grade_id` (each `nilIfZero(intValue(...))`), `employment_status`, `contract_type` and `payroll_cycle` (`nilIfEmpty`), `start_date`, `end_date`, `actual_end: nil`, `tenure_start_date`, `change_reason: "historical"`, `notes` (`nilIfEmpty`).
7. Return the `LAST_INSERT_ID()`.

`workHistoryHistoricalStore` must mirror `doWorkHistoryStore`: `employeeOr404`, `readPayload`, `workHistoryData`, `validateWorkFields`, `validateRefIDs`, `respondErrors`, then call `recordHistorical` and respond `201` with:

```go
httpx.JSON(w, http.StatusCreated, httpx.H{
    "data":    h.historyOne(h.loadPeriod(id)),
    "message": "Periode lampau berhasil ditambahkan.",
})
```

- [ ] **Step 4: Register the route**

In `internal/modules/employees/module.go`, inside the `manage employee movements` group add:

```go
r.Post("/api/v1/employees/{employee}/work-histories/historical", h.workHistoryHistoricalStore)
```

- [ ] **Step 5: Run the test to verify it passes**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run 'TestRecordHistoricalPeriod|TestHistoricalPeriodAllowsInactiveAndHL' -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/employees/workhistory_historical.go \
  internal/modules/employees/workhistory_historical_integration_test.go \
  internal/modules/employees/module.go
git commit -m "feat(employees): endpoint tambah periode kerja lampau"
```

---

### Task 3: Allow deleting a historical period with a successor

**Files:**
- Modify: `internal/modules/employees/workhistory_service.go` (`deletePeriod`, around line 763)
- Test: `internal/modules/employees/workhistory_historical_integration_test.go` (append)

**Interfaces:**
- Consumes: `period.ChangeReason == "historical"`, `successorOf`, `deleteBlockers`.
- Produces: unchanged `deletePeriod(employeeID, periodID, actor) error`; historical rows bypass the successor and blocker checks.

- [ ] **Step 1: Append the failing test**

Append to `workhistory_historical_integration_test.go`:

```go
func TestDeleteHistoricalPeriodWithSuccessor(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newHistoricalFixture(t, gdb)
	defer fx.cleanup()

	if _, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-25", "employment_status": "contract", "contract_type": "pkwt",
	}, 1); err != nil {
		t.Fatalf("initial period: %v", err)
	}
	histID, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2026-04-08", "end_date": "2026-06-24", "employment_status": "contract",
	}, 1)
	if err != nil {
		t.Fatalf("historical insert: %v", err)
	}

	if err := h.deletePeriod(fx.id, histID, 1); err != nil {
		t.Fatalf("historical delete with successor should succeed: %v", err)
	}
	var deletedAt sql.NullTime
	gdb.Raw(`SELECT deleted_at FROM employee_work_histories WHERE id = ?`, histID).Scan(&deletedAt)
	if !deletedAt.Valid {
		t.Fatal("historical period was not soft-deleted")
	}

	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, start_date, end_date, change_reason, employment_status, created_at, updated_at)
		VALUES (UUID(), ?, '2026-01-01', '2026-02-01', 'promotion', 'contract', NOW(), NOW())`, fx.id).Error; err != nil {
		t.Fatalf("insert non-historical middle period: %v", err)
	}
	var promoID int64
	gdb.Raw(`SELECT id FROM employee_work_histories WHERE employee_id = ? AND change_reason = 'promotion' ORDER BY id DESC LIMIT 1`, fx.id).Scan(&promoID)
	if err := h.deletePeriod(fx.id, promoID, 1); err == nil {
		t.Fatal("non-historical middle period must still be rejected")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestDeleteHistoricalPeriodWithSuccessor -v`
Expected: FAIL with `Periode ini bukan periode terakhir`.

- [ ] **Step 3: Relax `deletePeriod` for historical rows**

In `deletePeriod`, compute `historical := period.ChangeReason == "historical"`, guard the successor rejection with `if successor.ID != 0 && !historical`, and wrap the `deleteBlockers` lookup in `if !historical { ... }`. Keep the `period.EndDate == ""` and `total <= 1` checks unchanged.

- [ ] **Step 4: Run the test to verify it passes**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestDeleteHistoricalPeriodWithSuccessor -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/employees/workhistory_service.go \
  internal/modules/employees/workhistory_historical_integration_test.go
git commit -m "feat(employees): izinkan hapus periode historis walau ada periode sesudahnya"
```

---

### Task 4: Vue modal + button

**Files:**
- Create: `web/src/Pages/Admin/Employees/Karyawan/Components/ModalPeriodeLampau.vue`
- Modify: `web/src/Pages/Admin/Employees/Karyawan/Components/TabRiwayatKerja.vue`

**Interfaces:**
- Consumes: `POST /api/v1/employees/{id}/work-histories/historical`; the same option endpoints used by `ModalKoreksiPeriode.vue` (`/api/v1/employees/options`, `/api/v1/konstanta/options`, `/api/organization/positions/options`, `/api/v1/settings/salary-grades`).
- Produces: modal props `{ show: Boolean, employeeId: [Number,String], periods: Array }`, emits `close` and `success`.

- [ ] **Step 1: Create `ModalPeriodeLampau.vue`**

Start from `ModalKoreksiPeriode.vue` (copy its option loaders and field components). Changes:
- Title: **"Tambah Periode Lampau"**.
- Use `const { get, post } = useApi()`; submit with `post('/api/v1/employees/{id}/work-histories/historical', payload)`.
- Form fields: `start_date`, `end_date`, `tenure_start_date`, `work_base_id`, `department_id`, `position_id`, `employment_status`, `contract_type`, `payroll_cycle`, `salary_grade_id`, `notes`. No `change_reason`.
- On open: reset form; copy placement fields from `props.periods[0]` (newest period); leave `start_date`, `end_date`, and `tenure_start_date` empty.
- Emit `success` with the response data; on 422 set `errors` from `e.response.data.errors` like the correction modal.

Add two soft warnings computed in the script:
- `hlTenureWarning`: true when `form.contract_type === 'harian_lepas' && form.tenure_start_date && form.tenure_start_date < form.start_date`. Text: **"HL tidak berhak cuti — sebaiknya Acuan Masa Kerja = tanggal mulai."**
- `gapTenureWarning`: find the nearest period in `props.periods` whose `start_date > form.start_date`; when `form.end_date` exists and the gap to that successor is more than 2 calendar months and `form.tenure_start_date < form.start_date`, text: **"Jeda ke kontrak berikutnya lebih dari 2 bulan — sebaiknya Acuan Masa Kerja = tanggal mulai."**

Render both warnings as a `p` block with `bg-(--warning)/10 border border-(--warning)/20` before the action buttons, matching the style used by `ModalKoreksiPeriode.vue`.

- [ ] **Step 2: Wire the button and modal**

In `TabRiwayatKerja.vue`:
- Import `ModalPeriodeLampau`.
- Add a button before the movement buttons, rendered when `canMove && items.length > 0`:

```vue
<BaseButton variant="primary" size="sm" @click="modal = { kind: 'historical', action: null, period: null }">
  <template #icon-left><i class="bx bx-time-back text-base"></i></template>
  Tambah Periode Lampau
</BaseButton>
```

- Render the modal next to the others:

```vue
<ModalPeriodeLampau
  :show="modal.kind === 'historical'"
  :employee-id="employeeId"
  :periods="items"
  @close="closeModal"
  @success="onSaved"
/>
```

- [ ] **Step 3: Build the frontend**

Run: `cd web && npm run build`
Expected: build succeeds with no Vue compile errors.

- [ ] **Step 4: Manual verification**

Open `/admin/employees/33?tab=riwayat-kerja`, click **Tambah Periode Lampau**, and add:
- `2026-04-08` – `2026-06-24`, status Kontrak, tipe Harian Lepas, Acuan Masa Kerja kosong.
- `2021-06-24` – `2026-04-07`, status Kontrak, tipe PKWT, Acuan Masa Kerja `2021-06-24`.

Expected: the tab now shows 3 periods; the HL row has `Acuan Masa Kerja = 2026-04-08`; the current PKWT row still shows 2021. Then delete the second historical row and confirm it disappears.

Also check the two soft warnings: with type **Harian Lepas** and Acuan Masa Kerja `2021-06-24`, the HL warning appears; with a gap of more than 2 months to the next period and an earlier tenure, the gap warning appears. Neither blocks saving.

- [ ] **Step 5: Commit**

```bash
git add web/src/Pages/Admin/Employees/Karyawan/Components/ModalPeriodeLampau.vue \
  web/src/Pages/Admin/Employees/Karyawan/Components/TabRiwayatKerja.vue
git commit -m "feat(employees): tombol dan form tambah periode lampau"
```
