# Daftar Karyawan — Periode Payroll Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a payroll-period dropdown to the Daftar Karyawan page and derive "Aktif" from work-history overlap with the selected period instead of employee_period_members.

**Architecture:** Backend accepts an optional `pay_period_id` on the existing employees list/stats/export query builder; when present with `is_active`, the filter becomes an `EXISTS` on `employee_work_histories` (`periode_aktif = 1`, selected work base, date overlap). Frontend keeps the selected period in the URL, loads `/api/v1/payroll/periods`, and passes its id to the grid and export modal.

**Tech Stack:** Go (chi, GORM, MySQL), Vue 3 (`<script setup>`), Tailwind/vite.

**Spec:** `docs/superpowers/specs/2026-12-04-daftar-karyawan-periode-payroll-design.md`

## Global Constraints

- Active predicate is **overlap only**: `wh.start_date <= P.end_date AND (wh.end_date IS NULL OR wh.end_date >= P.start_date)`. No 5-day tolerance.
- Only rows with `wh.periode_aktif = 1` are evaluated.
- Without `pay_period_id`, `is_active` keeps its old Karyawan Periode meaning — other consumers must not change.
- Scope is the Daftar Karyawan page and `GET /api/v1/employees`, `/stats`, `/export` only.
- Do not commit or push unless the user explicitly approves it; if not approved, skip every commit step.

## Review Focus

- Invalid or deleted `pay_period_id` → HTTP 422, not 500 or silently ignored.
- `is_active=0` → exact complement of the active set inside the selected work base.
- `all_work_bases=1` with `is_active` → no `work_base_id` term in the predicate; no SQL error.
- A period whose work-history row is flagged `periode_aktif = 0` (older contract) → excluded, as documented.
- No pay periods in the database → dropdown absent, no `pay_period_id` sent, old membership behavior still works.
- Invalid `?period=` code → page falls back to the default period and rewrites the URL.

---

### Task 1: Backend — period-aware active filter

**Files:**
- Modify: `internal/modules/employees/employees.go` (`listFilters` ~23-31, `placementFilters` ~41-79, `applyFilters` ~217-259)
- Test: `internal/modules/employees/pay_period_active_integration_test.go` (create)

**Interfaces:**
- Consumes: existing `handler`, `listFilters`, `applyFilters`, `paginator`.
- Produces: query parameter `pay_period_id` (int64) on `GET /api/v1/employees`, `/stats`, `/export`; helper `func (h *handler) payPeriodRange(id int64) (from, to string, ok bool)`.

- [ ] **Step 1: Write the failing integration test**

Create `internal/modules/employees/pay_period_active_integration_test.go`:

```go
package employees

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestPayPeriodActiveList checks the overlap rule used by the Daftar Karyawan
// page. Run with: HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPayPeriodActiveList -v
func TestPayPeriodActiveList(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	wbID, periodID, inside, after, inactive := seedPayPeriodScope(t, gdb)

	ids := func(query string) map[int64]bool {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/employees?"+query, nil)
		rec := httptest.NewRecorder()
		h.index(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d %s", query, rec.Code, rec.Body.String())
		}
		var body struct {
			Data []struct {
				ID int64 `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s: %v", query, err)
		}
		out := map[int64]bool{}
		for _, row := range body.Data {
			out[row.ID] = true
		}
		return out
	}

	base := fmt.Sprintf("work_base_id=%d&pay_period_id=%d", wbID, periodID)

	active := ids(base + "&is_active=1")
	if !active[inside] || active[after] || active[inactive] {
		t.Errorf("active set = %v; want only %d", active, inside)
	}

	notActive := ids(base + "&is_active=0")
	if notActive[inside] || !notActive[after] || !notActive[inactive] {
		t.Errorf("inactive set = %v; want %d and %d", notActive, after, inactive)
	}

	everyone := ids(base)
	for _, id := range []int64{inside, after, inactive} {
		if !everyone[id] {
			t.Errorf("without is_active, employee %d missing from %v", id, everyone)
		}
	}

	// Across all work bases the predicate must not include a work_base term.
	allBases := ids(fmt.Sprintf("all_work_bases=1&pay_period_id=%d&is_active=1", periodID))
	if !allBases[inside] || allBases[after] {
		t.Errorf("all-work-bases active set = %v; want %d present and %d absent", allBases, inside, after)
	}

	// Without pay_period_id the old membership rule applies; these test
	// employees have no employee_period_members row, so none is active.
	legacy := ids(fmt.Sprintf("work_base_id=%d&is_active=1", wbID))
	if len(legacy) != 0 {
		t.Errorf("legacy active set = %v; want empty", legacy)
	}

	req := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/api/v1/employees?work_base_id=%d&pay_period_id=999999999&is_active=1", wbID), nil)
	rec := httptest.NewRecorder()
	h.index(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("invalid pay_period_id -> %d; want 422", rec.Code)
	}
}

func seedPayPeriodScope(t *testing.T, gdb *gorm.DB) (wbID, periodID, inside, after, inactive int64) {
	t.Helper()
	nano := time.Now().UnixNano()

	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Pay Period WB', 'plant', 1, NOW(), NOW())`,
		fmt.Sprintf("ITPP-%d", nano)).Error; err != nil {
		t.Fatalf("work base: %v", err)
	}
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, fmt.Sprintf("ITPP-%d", nano)).Scan(&wbID)

	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 3, 'active', '2099-03-01', '2099-03-31', 0, NOW(), NOW())`,
		fmt.Sprintf("IT Pay Period %d", nano)).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodUUID string
	gdb.Raw(`SELECT uuid FROM pay_periods WHERE name = ?`, fmt.Sprintf("IT Pay Period %d", nano)).Scan(&periodUUID)
	gdb.Raw(`SELECT id FROM pay_periods WHERE uuid = ?`, periodUUID).Scan(&periodID)

	insert := func(code, start, end string, flag int) int64 {
		if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
			VALUES (UUID(), ?, 'IT Pay Period Employee', 1, NOW(), NOW())`, code).Error; err != nil {
			t.Fatalf("employee %s: %v", code, err)
		}
		var empID int64
		gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&empID)
		endSQL := "NULL"
		if end != "" {
			endSQL = "'" + end + "'"
		}
		if err := gdb.Exec(fmt.Sprintf(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, start_date, end_date, periode_aktif, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, %s, ?, NOW(), NOW())`, endSQL),
			empID, wbID, start, flag).Error; err != nil {
			t.Fatalf("work history %s: %v", code, err)
		}
		return empID
	}

	inside = insert(fmt.Sprintf("ITPP-I-%d", nano), "2098-01-01", "2099-03-10", 1)
	after = insert(fmt.Sprintf("ITPP-A-%d", nano), "2099-04-01", "", 1)
	inactive = insert(fmt.Sprintf("ITPP-N-%d", nano), "2098-01-01", "", 0)

	t.Cleanup(func() {
		ids := []int64{inside, after, inactive}
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id IN ?`, ids)
		gdb.Exec(`DELETE FROM employees WHERE id IN ?`, ids)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})
	return wbID, periodID, inside, after, inactive
}
```

- [ ] **Step 2: Run the test and confirm it fails**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPayPeriodActiveList -v`
Expected: FAIL — the active set contains `after` (and possibly `inactive`) because `pay_period_id` is ignored.

- [ ] **Step 3: Implement the filter**

In `internal/modules/employees/employees.go`:

1. Add `payPeriodID int64` to `listFilters`.
2. In `placementFilters`, parse it:
   ```go
   payPeriodID: parseInt(r.URL.Query().Get("pay_period_id")),
   ```
   and validate it with the new helper:
   ```go
   if f.payPeriodID > 0 {
       if _, _, ok := h.payPeriodRange(f.payPeriodID); !ok {
           errs.add("pay_period_id", "The selected pay period id is invalid.")
       }
   }
   ```
3. Add the helper near `applyFilters`:
   ```go
   func (h *handler) payPeriodRange(id int64) (start, end string, ok bool) {
       var row struct {
           Start string `gorm:"column:start_date"`
           End   string `gorm:"column:end_date"`
       }
       err := h.deps.DB.Raw(`SELECT DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
           DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date
           FROM pay_periods WHERE id = ? AND deleted_at IS NULL`, id).Scan(&row).Error
       if err != nil || row.Start == "" || row.End == "" {
           return "", "", false
       }
       return row.Start, row.End, true
   }
   ```
4. In `applyFilters`, replace the body of the `if f.isActive != nil { ... }` block with a branch:
   ```go
   if f.isActive != nil {
       if f.payPeriodID > 0 {
           start, end, ok := h.payPeriodRange(f.payPeriodID)
           if !ok {
               q.where = append(q.where, "1 = 0")
           } else {
               sub := []string{
                   "wh.employee_id = employees.id",
                   "wh.deleted_at IS NULL",
                   "wh.periode_aktif = 1",
                   "wh.start_date <= ?",
                   "(wh.end_date IS NULL OR wh.end_date >= ?)",
               }
               args := []any{end, start}
               if f.workBaseID > 0 {
                   sub = append(sub, "wh.work_base_id = ?")
                   args = append(args, f.workBaseID)
               }
               pred := "EXISTS (SELECT 1 FROM employee_work_histories wh WHERE " +
                   strings.Join(sub, " AND ") + ")"
               if !*f.isActive {
                   pred = "NOT " + pred
               }
               q.where = append(q.where, pred)
               q.args = append(q.args, args...)
           }
       } else {
           // existing membership branch, unchanged
       }
   }
   ```

- [ ] **Step 4: Run the test and the build**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPayPeriodActiveList -v`
Expected: PASS.

Run: `go build ./...`
Expected: no output, exit 0.

- [ ] **Step 5: Commit (only if the user approved committing)**

```bash
git add internal/modules/employees/employees.go internal/modules/employees/pay_period_active_integration_test.go
git commit -m "feat(employees): filter active employees by selected pay period"
```

---

### Task 2: Frontend — period selector on the page

**Files:**
- Modify: `web/src/Pages/Admin/Employees/Karyawan/Index.vue`

**Interfaces:**
- Consumes: `GET /api/v1/payroll/periods` → `data: [{ id, period_code, name, start_date, end_date, date_range }]`.
- Produces: `selectedPeriod` computed (object or null) used as `:pay-period-id` on the grid and export modal; URL query `period=PAY-YYYY-MM`.

- [ ] **Step 1: Add period state and loading**

At the top of `<script setup>`, add:

```js
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
```

After the existing store declarations:

```js
const { get } = useApi()
const notification = useNotificationStore()
const payPeriods = ref([])

const queriedPeriodCode = computed(() => {
  const raw = route.query.period
  const value = Array.isArray(raw) ? raw[0] : raw
  return typeof value === 'string' && value !== '' ? value : null
})

const selectedPeriod = computed(() => {
  const code = queriedPeriodCode.value
  if (!code) return null
  return payPeriods.value.find((p) => p.period_code === code) ?? null
})

const periodModel = computed({
  get: () => selectedPeriod.value?.id ?? '',
  set: (id) => {
    const period = payPeriods.value.find((p) => p.id === Number(id))
    router.replace({
      query: { ...route.query, period: period?.period_code || undefined },
    })
  },
})

function defaultPeriod() {
  const today = new Date().toISOString().slice(0, 10)
  return payPeriods.value.find((p) => p.start_date <= today && p.end_date >= today)
    ?? payPeriods.value.find((p) => p.start_date <= today)
    ?? payPeriods.value[0]
    ?? null
}

async function loadPeriods() {
  try {
    const res = await get('/api/v1/payroll/periods')
    payPeriods.value = res.data || []
  } catch (e) {
    payPeriods.value = []
    notification.addNotification(e.message || 'Gagal memuat periode payroll.', 'error')
  }

  if (!selectedPeriod.value) {
    const fallback = defaultPeriod()
    if (fallback) {
      router.replace({ query: { ...route.query, period: fallback.period_code } })
    }
  }
}
```

In `onMounted`, load periods together with work bases:

```js
await Promise.all([workBase.fetch(), loadPeriods()])
```

- [ ] **Step 2: Render the dropdown in the page toolbar**

Insert as the first child of `<div class="ui-toolbar">`:

```html
<div v-if="!isPlacement && payPeriods.length" class="mr-auto">
  <select v-model="periodModel" class="ui-select w-56" aria-label="Periode payroll">
    <option v-for="p in payPeriods" :key="p.id" :value="p.id">
      {{ p.name }} · {{ p.date_range }}
    </option>
  </select>
</div>
```

- [ ] **Step 3: Pass the period to the grid and export modal**

```html
<WorkBaseEmployeeGrid
  v-else-if="activeWorkBase?.id"
  :work-base-id="activeWorkBase.id"
  :work-base-label="activeWorkBaseLabel"
  :work-base-code="activeWorkBase.code"
  :pay-period-id="selectedPeriod?.id ?? null"
/>

<ExportModal
  :show="exportOpen"
  :work-base-id="isPlacement ? null : activeWorkBase?.id ?? null"
  :work-base-label="isPlacement ? '' : activeWorkBaseLabel"
  :pay-period-id="isPlacement ? null : selectedPeriod?.id ?? null"
  @close="exportOpen = false"
/>
```

- [ ] **Step 4: Build the frontend**

Run: `cd web && npm run build`
Expected: build succeeds.

- [ ] **Step 5: Commit (only if the user approved committing)**

```bash
git add web/src/Pages/Admin/Employees/Karyawan/Index.vue
git commit -m "feat(employees): add pay period selector to employee list page"
```

---

### Task 3: Frontend — grid uses the period and drops the membership alert

**Files:**
- Modify: `web/src/Pages/Admin/Employees/Karyawan/Components/WorkBaseEmployeeGrid.vue`

**Interfaces:**
- Consumes: prop `payPeriodId` (`Number|String|null`) from Task 2.
- Produces: no external interface; sends `pay_period_id` on list/stats requests.

- [ ] **Step 1: Add the prop and request parameter**

Add to `defineProps`:

```js
payPeriodId: { type: [Number, String], default: null },
```

In `baseParams()`:

```js
if (props.payPeriodId) params.set('pay_period_id', props.payPeriodId)
```

- [ ] **Step 2: Refetch when the period changes**

Add next to the existing `watch(() => props.workBaseId, ...)`:

```js
watch(() => props.payPeriodId, () => {
  currentPage.value = 1
  fetchEmployees()
  fetchStats()
})
```

- [ ] **Step 3: Remove the Karyawan Periode alert and its state**

Delete:
- the `membershipLink` computed,
- `const membership = ref(null)`,
- `membership.value = res.meta?.membership || null` inside `fetchEmployees`,
- the whole `<BaseCard v-if="membership && !membership.determined" ...> ... </BaseCard>` block,
- the now-unused `useRoute` import and `const route = useRoute()`.

Keep `useRouter`/`router` (still used by `viewEmployee`).

- [ ] **Step 4: Update the status filter labels**

In the status `<select>` change the options to:

```html
<option value="1">Aktif di periode ini</option>
<option value="0">Tidak aktif di periode ini</option>
<option value="">Semua (tanpa saringan periode)</option>
```

- [ ] **Step 5: Build the frontend**

Run: `cd web && npm run build`
Expected: build succeeds.

- [ ] **Step 6: Commit (only if the user approved committing)**

```bash
git add web/src/Pages/Admin/Employees/Karyawan/Components/WorkBaseEmployeeGrid.vue
git commit -m "feat(employees): apply selected pay period to employee grid"
```

---

### Task 4: Frontend — export modal follows the period

**Files:**
- Modify: `web/src/Pages/Admin/Employees/Karyawan/Components/ExportModal.vue`

**Interfaces:**
- Consumes: prop `payPeriodId` from Task 2.
- Produces: `pay_period_id` query parameter on `GET /api/v1/employees/export`.

- [ ] **Step 1: Add the prop and parameter**

Add to `defineProps`:

```js
payPeriodId: { type: [Number, String], default: null },
```

In `params()`, after the work-base block:

```js
if (props.payPeriodId) query.set('pay_period_id', props.payPeriodId)
```

- [ ] **Step 2: Update the labels and comment**

Replace the label `Keanggotaan Karyawan Periode` with `Keaktifan di Periode Payroll`.
Rename the checkboxes to `Aktif di periode` and `Tidak aktif di periode`.
Update the component comment: `is_active` in this modal now means active in the
selected pay period (work-history overlap), not membership.

- [ ] **Step 3: Build the frontend**

Run: `cd web && npm run build`
Expected: build succeeds.

- [ ] **Step 4: Commit (only if the user approved committing)**

```bash
git add web/src/Pages/Admin/Employees/Karyawan/Components/ExportModal.vue
git commit -m "feat(employees): scope export modal to selected pay period"
```

---

### Task 5: End-to-end verification

**Files:** none.

- [ ] **Step 1: Run the backend test suite for the module**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPayPeriodActiveList -v`
Expected: PASS.

- [ ] **Step 2: Run the build checks**

Run: `go build ./... && cd web && npm run build`
Expected: both succeed.

- [ ] **Step 3: Manual smoke test**

Start the app, open Daftar Karyawan, and verify:

1. The period dropdown defaults to the period containing today (or the latest one).
2. Switching the period refetches the list and the four stat cards.
3. `Aktif di periode ini` shows only employees whose active work-history row overlaps the period.
4. `Semua` shows employees whose latest placement is in the tab's work base, regardless of period.
5. The export modal with `Aktif di periode` downloads the same set as the screen.
6. Employee Placement tab hides the period dropdown.
7. Reloading a URL with `?period=PAY-YYYY-MM` keeps that period selected; an unknown code falls back to the default period and rewrites the URL.

- [ ] **Step 4: Commit (only if the user approved committing)**

```bash
git add docs/superpowers/specs/2026-12-04-daftar-karyawan-periode-payroll-design.md docs/superpowers/plans/2026-12-04-daftar-karyawan-periode-payroll.md
git commit -m "docs(employees): add pay period employee list design and plan"
```
