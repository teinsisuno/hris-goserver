# Sync Kehadiran — Scope Karyawan Periode Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Di `/admin/attendance/sync`, daftar karyawan dan kartu statistik hanya memuat anggota `employee_period_members` untuk periode × work base terpilih.

**Architecture:** Dua endpoint mendapat parameter opsional `period_id`. Bila dikirim, `/api/v1/employees` dan `/api/v1/attendance/prepare/{list,stats}` menyaring lewat `employee_period_members` (periode + work base) dan melewati filter riwayat penempatan. Frontend `SyncKehadiran.vue` menambahkan `period_id` ke panggilan yang sudah ada. Tanpa `period_id`, perilaku lama tidak berubah.

**Tech Stack:** Go (chi, GORM raw SQL), Vue 3, Vite.

**Spec:** `docs/superpowers/specs/2026-12-04-sync-kehadiran-karyawan-periode-scope-design.md`

## Global Constraints

- "Karyawan Periode" berarti baris `employee_period_members`, **bukan** `employee_work_histories.periode_aktif`. Jangan memakai parameter `pay_period_id`/`is_active` yang sudah ada.
- Tanpa parameter `period_id`, respons ketiga endpoint harus identik dengan perilaku sekarang.
- Work base: bila `work_base_id > 0`, tambahkan `AND m.work_base_id = ?`; bila `all_work_bases`, jangan tambahkan term work base.
- `period_id` yang tidak valid (non-numerik, ≤ 0, atau bukan id `pay_periods` aktif) → HTTP 422 dengan field error `period_id`.
- Kerjakan di branch/worktree bersih (mis. `feature/sync-kehadiran-karyawan-periode-scope`). Branch aktif `feature/manual-sync-push-prepare-scope` berisi perubahan lain yang belum di-commit — jangan mencampur commit ke sana.
- Test integrasi gated: `HRIS_EMP_IT=1` (paket employees) dan `HRIS_ATT_IT=1` (paket attendance). Setiap baris seed memakai suffix unik dan di-`t.Cleanup`.

## Review Focus

1. `period_id` tidak dikirim (halaman lain, atau fallback bulan berjalan) → hasil persis seperti sekarang.
2. `all_work_bases=1` + `period_id` → anggota periode dari semua buku kerja, tanpa term work base, dan tetap lolos validasi.
3. `period_id` tidak valid/hilang dari DB → 422, bukan daftar kosong diam-diam atau 500.
4. Anggota periode yang riwayat penempatannya tidak beririsan dengan periode (atau latest-nya di buku lain) → tetap tampil karena filter penempatan dilewati.
5. Group berisi karyawan non-anggota → hilang dari daftar dan dari hitungan stats.

---

### Task 1: Scope keanggotaan periode di `/api/v1/employees`

**Files:**
- Modify: `internal/modules/employees/employees.go` (struct `listFilters` ~19-30, `placementFilters` ~42-87, `applyFilters` ~241-306)
- Test: `internal/modules/employees/period_member_scope_integration_test.go` (create)

**Interfaces:**
- Consumes: tidak ada dari task lain.
- Produces: query param HTTP `period_id` (int64) pada `GET /api/v1/employees`; field `listFilters.memberPeriodID int64`.

- [ ] **Step 1: Write the failing test**

Buat `internal/modules/employees/period_member_scope_integration_test.go`:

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

type periodScopeFixture struct {
	workBaseID, otherWorkBaseID, periodID             int64
	member, memberNoPlacement, nonMember, otherBase   int64
}

func TestPeriodMemberScope(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	f := seedPeriodMemberScope(t, gdb)

	// Anggota periode di buku terpilih, termasuk yang penempatannya tidak
	// beririsan dengan periode (memberNoPlacement).
	got := getEmployeeIDs(t, h, fmt.Sprintf("work_base_id=%d&period_id=%d", f.workBaseID, f.periodID))
	if !sameIDSet(got, []int64{f.member, f.memberNoPlacement}) {
		t.Errorf("work-base scope ids = %v; want %v", got, []int64{f.member, f.memberNoPlacement})
	}

	// all_work_bases: keanggotaan lintas buku, non-anggota tetap hilang.
	got = getEmployeeIDs(t, h, fmt.Sprintf("all_work_bases=1&period_id=%d", f.periodID))
	if !sameIDSet(got, []int64{f.member, f.memberNoPlacement, f.otherBase}) {
		t.Errorf("all-work-bases scope ids = %v; want %v", got, []int64{f.member, f.memberNoPlacement, f.otherBase})
	}

	// Tanpa period_id perilaku lama: non-anggota yang ditempatkan di buku muncul.
	legacy := getEmployeeIDs(t, h, fmt.Sprintf("work_base_id=%d", f.workBaseID))
	if !legacy[f.nonMember] {
		t.Errorf("tanpa period_id, non-anggota hilang: %v", legacy)
	}

	// period_id tidak valid -> 422.
	for _, raw := range []string{"999999999", "abc", "0"} {
		req := httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("/api/v1/employees?work_base_id=%d&period_id=%s", f.workBaseID, raw), nil)
		rec := httptest.NewRecorder()
		h.index(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("period_id=%s -> %d; want 422", raw, rec.Code)
		}
	}
}

func getEmployeeIDs(t *testing.T, h *handler, query string) map[int64]bool {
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

func sameIDSet(got map[int64]bool, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for _, id := range want {
		if !got[id] {
			return false
		}
	}
	return true
}

func seedPeriodMemberScope(t *testing.T, gdb *gorm.DB) periodScopeFixture {
	t.Helper()
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)

	newWorkBase := func(code string) int64 {
		if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
			VALUES (UUID(), ?, 'IT Scope WB', 'plant', 1, NOW(), NOW())`, code).Error; err != nil {
			t.Fatalf("work base %s: %v", code, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, code).Scan(&id)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, id) })
		return id
	}
	wbA := newWorkBase("ITPS-A-" + suffix)
	wbB := newWorkBase("ITPS-B-" + suffix)

	periodName := "IT Period Scope " + suffix
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 3, 'active', '2099-03-01', '2099-03-31', 0, NOW(), NOW())`, periodName).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE name = ?`, periodName).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	newEmployee := func(tag string) int64 {
		code := "ITPS-" + tag + "-" + suffix
		if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
			VALUES (UUID(), ?, 'IT Scope Employee', 1, NOW(), NOW())`, code).Error; err != nil {
			t.Fatalf("employee %s: %v", code, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&id)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employees WHERE id = ?`, id) })
		return id
	}
	addHistory := func(empID, wbID int64, start, end string) {
		endSQL := "NULL"
		if end != "" {
			endSQL = "'" + end + "'"
		}
		gdb.Exec(fmt.Sprintf(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, start_date, end_date, periode_aktif, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, %s, 0, NOW(), NOW())`, endSQL), empID, wbID, start)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, empID) })
	}
	addMember := func(empID, wbID int64) {
		gdb.Exec(`INSERT INTO employee_period_members
			(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, empID, periodID, wbID)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID) })
	}

	f := periodScopeFixture{workBaseID: wbA, otherWorkBaseID: wbB, periodID: periodID}
	f.member = newEmployee("MEM")
	addHistory(f.member, wbA, "2098-01-01", "")
	addMember(f.member, wbA)

	// Penempatan mulai setelah periode berakhir, tetapi tetap anggota periode.
	f.memberNoPlacement = newEmployee("NPL")
	addHistory(f.memberNoPlacement, wbA, "2099-05-01", "")
	addMember(f.memberNoPlacement, wbA)

	// Punya penempatan di wbA, bukan anggota periode.
	f.nonMember = newEmployee("NON")
	addHistory(f.nonMember, wbA, "2098-01-01", "")

	// Anggota periode di buku lain.
	f.otherBase = newEmployee("OTB")
	addHistory(f.otherBase, wbB, "2098-01-01", "")
	addMember(f.otherBase, wbB)
	return f
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `$env:HRIS_EMP_IT='1'; go test ./internal/modules/employees -run TestPeriodMemberScope -v` (PowerShell)
Expected: FAIL — query `period_id` diabaikan, himpunan id berisi `nonMember` / tidak cocok, dan kasus invalid mengembalikan 200.

- [ ] **Step 3: Implement `period_id` di `employees.go`**

1. Tambah field di `listFilters`:
   `memberPeriodID int64`
2. Di `placementFilters`, isi dari query dan validasi:
   ```go
   memberPeriodID: parseInt(r.URL.Query().Get("period_id")),
   ```
   ```go
   if raw := strings.TrimSpace(r.URL.Query().Get("period_id")); raw != "" {
       if f.memberPeriodID <= 0 {
           errs.add("period_id", "The selected period id is invalid.")
       } else if _, _, ok := h.payPeriodRange(f.memberPeriodID); !ok {
           errs.add("period_id", "The selected period id is invalid.")
       }
   }
   ```
3. Di `applyFilters`, ganti blok pemanggilan `scopeByPlacement` menjadi:
   ```go
   func (h *handler) applyFilters(f listFilters) (*gormQuery, error) {
       q := &gormQuery{table: "employees", where: []string{"employees.deleted_at IS NULL"}}

       if f.memberPeriodID > 0 {
           // Keanggotaan Karyawan Periode menggantikan filter penempatan.
           pred := `EXISTS (SELECT 1 FROM employee_period_members m
               WHERE m.employee_id = employees.id AND m.pay_period_id = ?`
           q.args = append(q.args, f.memberPeriodID)
           if f.workBaseID > 0 {
               pred += " AND m.work_base_id = ?"
               q.args = append(q.args, f.workBaseID)
           }
           q.where = append(q.where, pred+")")
       } else {
           placement, args := h.scopeByPlacement(f)
           if placement != "" {
               q.where = append(q.where, placement)
               q.args = append(q.args, args...)
           }
       }
       // ... sisa filter (account_active, is_active, search) tidak berubah
   }
   ```

- [ ] **Step 4: Run test to verify it passes**

Run: `$env:HRIS_EMP_IT='1'; go test ./internal/modules/employees -run TestPeriodMemberScope -v`
Expected: PASS. Lalu `go test ./internal/modules/employees` (unit, tanpa DB) juga PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/employees/employees.go internal/modules/employees/period_member_scope_integration_test.go
git commit -m "feat(employees): scope list by period membership when period_id is sent"
```

---

### Task 2: Scope keanggotaan periode di `/attendance/prepare/list` dan `/stats`

**Files:**
- Modify: `internal/modules/attendance/prepare.go` (helper setelah `intQuery` ~396-406; `prepareList` ~262-378; `prepareStats` ~410-469)
- Test: `internal/modules/attendance/prepare_period_scope_integration_test.go` (create)

**Interfaces:**
- Consumes: `seedPushPrepareFixture(t, gdb)` dan `manualSyncTestHandler(t)` dari `manualsync_push_prepare_integration_test.go` / `manualsync_integration_test.go` (paket yang sama).
- Produces: helper `preparePeriodScope(periodID, workBaseID int64) (string, []any)`; query param HTTP `period_id` pada list & stats.

- [ ] **Step 1: Write the failing test**

Buat `internal/modules/attendance/prepare_period_scope_integration_test.go`:

```go
package attendance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPreparePeriodMemberScope(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Baris prepare milik non-anggota periode.
	gdb.Exec(`INSERT INTO att_prepares
		(uuid, employee_id, date, periode_start, periode_end, status, review_status,
		 lm, lm_count, overtime, overtime_count, late_minutes, is_locked, created_at, updated_at)
		VALUES (UUID(), ?, ?, '2099-04-01', '2099-04-30', 'hadir', 'lengkap',
		 0, 0, 0, 0, 0, 0, NOW(), NOW())`, f.outsider, f.date)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_prepares WHERE employee_id = ?`, f.outsider) })

	// Group berisi anggota (other) dan non-anggota (outsider).
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, f.groupCode).Scan(&masterID)
	for _, id := range []int64{f.other, f.outsider} {
		gdb.Exec(`INSERT INTO employee_group_members
			(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, id, masterID, f.workBaseID)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ? AND employee_id IN ?`,
			masterID, []int64{f.other, f.outsider})
	})

	base := fmt.Sprintf("start_date=2099-04-01&end_date=2099-04-30&work_base_id=%d", f.workBaseID)

	scoped := prepareStatsFor(t, h, base+fmt.Sprintf("&period_id=%d", f.periodID))
	if scoped["total"] != 3 || scoped["hadir"] != 3 {
		t.Errorf("stats ber-period_id = %v; want total=3 hadir=3", scoped)
	}

	legacy := prepareStatsFor(t, h, base)
	if legacy["total"] != 4 {
		t.Errorf("stats tanpa period_id = %v; want total=4", legacy)
	}

	grouped := prepareStatsFor(t, h,
		base+fmt.Sprintf("&period_id=%d&group_codes[]=%s", f.periodID, f.groupCode))
	if grouped["total"] != 1 {
		t.Errorf("stats group x period = %v; want total=1", grouped)
	}

	list := prepareListFor(t, h, base+fmt.Sprintf("&period_id=%d", f.periodID))
	if list.Total != 3 {
		t.Errorf("list total = %d; want 3", list.Total)
	}
	for _, row := range list.IDs {
		if row == f.outsider {
			t.Errorf("list memuat non-anggota %d", f.outsider)
		}
	}

	for _, raw := range []string{"999999999", "abc", "0"} {
		req := httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("/api/v1/attendance/prepare/stats?%s&period_id=%s", base, raw), nil)
		rec := httptest.NewRecorder()
		h.prepareStats(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("period_id=%s -> %d; want 422", raw, rec.Code)
		}
	}
}

func prepareStatsFor(t *testing.T, h *handler, query string) map[string]float64 {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/prepare/stats?"+query, nil)
	rec := httptest.NewRecorder()
	h.prepareStats(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("stats %s -> %d %s", query, rec.Code, rec.Body.String())
	}
	var body struct {
		Data map[string]float64 `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	return body.Data
}

type prepareListResult struct {
	Total int
	IDs   []int64
}

func prepareListFor(t *testing.T, h *handler, query string) prepareListResult {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/prepare/list?"+query, nil)
	rec := httptest.NewRecorder()
	h.prepareList(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %s -> %d %s", query, rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			Total int `json:"total"`
			Data  []struct {
				EmployeeID int64 `json:"employee_id"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	out := prepareListResult{Total: body.Data.Total}
	for _, row := range body.Data.Data {
		out.IDs = append(out.IDs, row.EmployeeID)
	}
	return out
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `$env:HRIS_ATT_IT='1'; go test ./internal/modules/attendance -run TestPreparePeriodMemberScope -v`
Expected: FAIL — `period_id` diabaikan sehingga stats/list masih berisi 4 baris, dan kasus invalid mengembalikan 200.

- [ ] **Step 3: Implement helper dan scope di `prepare.go`**

Tambah setelah `intQuery`:

```go
// preparePeriodScope returns the membership predicate for a payroll period.
// When it returns a non-empty predicate the caller must skip the
// work-history work-base predicate; membership already carries the work base.
func preparePeriodScope(periodID, workBaseID int64) (string, []any) {
	if periodID <= 0 {
		return "", nil
	}
	pred := `EXISTS (SELECT 1 FROM employee_period_members m
		WHERE m.employee_id = p.employee_id AND m.pay_period_id = ?`
	args := []any{periodID}
	if workBaseID > 0 {
		pred += " AND m.work_base_id = ?"
		args = append(args, workBaseID)
	}
	return pred + ")", args
}

// queryPeriodID parses and validates the optional period_id query parameter.
// ok=false means the caller already wrote a 422 response.
func (h *handler) queryPeriodID(w http.ResponseWriter, raw string) (periodID int64, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 || h.periodBounds(n) == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return 0, false
	}
	return n, true
}
```

Di `prepareList`, setelah argumen tanggal disiapkan:

```go
periodID, ok := h.queryPeriodID(w, q.Get("period_id"))
if !ok {
	return
}
```
Lalu ganti blok `if v := q.Get("work_base_id"); ...` dengan:
```go
var workBaseID int64
if v := q.Get("work_base_id"); v != "" {
	if wb, err := strconv.ParseInt(v, 10, 64); err == nil && wb > 0 {
		workBaseID = wb
	}
}
if pred, pargs := preparePeriodScope(periodID, workBaseID); pred != "" {
	where = append(where, pred)
	args = append(args, pargs...)
} else if workBaseID > 0 {
	where = append(where, `EXISTS (SELECT 1 FROM employee_work_histories wh
		WHERE wh.employee_id = p.employee_id AND wh.deleted_at IS NULL
		  AND wh.work_base_id = ? AND wh.start_date <= ?
		  AND (wh.end_date IS NULL OR wh.end_date >= ?))`)
	args = append(args, workBaseID, endDate, startDate)
}
```

Terapkan perubahan yang sama di `prepareStats` (termasuk `endDate`/`startDate` yang sudah ada). `httpx` dan `strconv`/`strings` sudah diimpor di `prepare.go`.

- [ ] **Step 4: Run test to verify it passes**

Run: `$env:HRIS_ATT_IT='1'; go test ./internal/modules/attendance -run TestPreparePeriodMemberScope -v`
Expected: PASS. Lalu `go test ./internal/modules/attendance` (unit) juga PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/prepare.go internal/modules/attendance/prepare_period_scope_integration_test.go
git commit -m "feat(attendance): scope prepare list and stats by period membership"
```

---

### Task 3: Kirim `period_id` dari halaman Sync Kehadiran

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/SyncKehadiran.vue` (`fetchEmployees` ~850-867, `fetchEmployeesForRange` ~871-909, `scopedParams` ~937-946)

**Interfaces:**
- Consumes: query param `period_id` dari Task 1 dan Task 2.
- Produces: tidak ada API baru.

- [ ] **Step 1: Tambahkan `period_id` ke fetch karyawan**

`fetchEmployees`:
```js
const { start, end, id: periodId } = getPeriodDates()
employees.value = await fetchEmployeesForRange(start, end, periodId)
```

`fetchEmployeesForRange(start, end, periodId = null)` — setelah `params` dibuat, sebelum loop:
```js
if (periodId) params.set('period_id', String(periodId))
```

- [ ] **Step 2: Tambahkan `period_id` ke scopedParams**

```js
function scopedParams(start, end) {
  const params = new URLSearchParams({ start_date: start, end_date: end })
  // S15: batasi ke anggota Karyawan Periode untuk periode yang dipilih.
  const { id: periodId } = getPeriodDates()
  if (periodId) params.set('period_id', String(periodId))
  if (activeWorkBaseId.value) {
    params.set('work_base_id', String(activeWorkBaseId.value))
  }
  const codes = activeViewTab.value?.codes || []
  codes.forEach((c) => params.append('group_codes[]', c))
  return params
}
```

- [ ] **Step 3: Verifikasi build frontend**

Run: `cd web; npm run build`
Expected: build selesai tanpa error.

- [ ] **Step 4: Verifikasi build Go penuh**

Run: `go build ./...`
Expected: sukses tanpa output.

- [ ] **Step 5: Commit**

```bash
git add web/src/Pages/Admin/Attendance/SyncKehadiran.vue
git commit -m "feat(web): scope sync kehadiran employees and stats to period members"
```

---

## Verifikasi Akhir

- `go build ./...`
- `go test ./internal/modules/employees ./internal/modules/attendance` (unit)
- Dengan DB dev: `$env:HRIS_EMP_IT='1'; go test ./internal/modules/employees -run TestPeriodMemberScope -v`
- Dengan DB dev: `$env:HRIS_ATT_IT='1'; go test ./internal/modules/attendance -run TestPreparePeriodMemberScope -v`
- `cd web; npm run build`
- Smoke manual `/admin/attendance/sync`: pilih periode + work base; karyawan di group yang bukan anggota periode tidak tampil; angka Total sama dengan jumlah baris karyawan-hari anggota periode.
