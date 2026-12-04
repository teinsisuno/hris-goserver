# Manual Sync Push Prepare Scoping Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make Push Prepare write only the chosen employees/groups for the selected pay period, and overwrite their prepared rows with the correct off/leave status and zeroed LM/overtime fields.

**Architecture:** The existing endpoint gains `employee_ids[]` / `group_codes[]`, always intersects them with `employee_period_members` for the selected period + work base, then applies the scope to the `att_manual_detect` query before the existing per-employee upsert. A new Vue modal replaces the `confirm()`-and-push flow.

**Tech Stack:** Go (chi, GORM, MySQL), Vue 3 (`<script setup>`), Tailwind/vite.

**Spec:** `docs/superpowers/specs/2026-12-04-manual-sync-push-prepare-scope-design.md`

## Global Constraints

- `work_base_id` becomes required for push.
- `start_date`/`end_date` must fall inside the selected pay period.
- At least one of `employee_ids[]` / `group_codes[]` is required; both → intersection.
- `att_prepares.is_locked = 1` rows are never overwritten.
- On overwrite: `lm`, `lm_count`, `overtime`, `overtime_count` become 0; `late_minutes` is untouched.
- Off rows → `status = "off"`, times kept. Leave rows → leave type code (lowercase), `check_in`/`check_out` NULL.
- Do not commit or push unless the user explicitly approves it.

## Review Focus

- A non-member employee id in `employee_ids` → 422 naming the employee, not silently filtered.
- A group with no members in the selected period/work base → 422, not 200 with `pushed: 0`.
- A locked existing row → unchanged (`is_locked`, status, times, LM) and counted as skipped.
- A leave row whose `leave_id` no longer resolves to a leave type → does not erase times; falls back to off/scan logic.
- `late_minutes` keeps its previous value after a push.
- Existing prepared rows for employees outside the scope are untouched.
- Date range outside the period → 422.
- Empty selection (no employee ids, no group codes) → 422.

---

### Task 1: Backend — scope push to employees/group + period membership

**Files:**
- Modify: `internal/modules/attendance/manualsync.go` (`manualSyncPushPrepare` ~1189-1340)
- Modify: `internal/modules/attendance/util.go` (new group helper near `intersectIDs` ~541)
- Test: `internal/modules/attendance/manualsync_push_prepare_integration_test.go` (create)

**Interfaces:**
- Consumes: `employeeIDsInPeriodMembership(periodID, workBaseID int64) []int64`, `intersectIDs(a, b []int64) []int64`, `manualSyncMissingMembers(periodID int64, employeeIDs []int64, workBaseID int64) string`, `toIntSlice`, `toStringSlice`.
- Produces: `func (h *handler) employeeIDsInGroupCodes(codes []string) []int64`; request body keys `employee_ids`, `group_codes`.

- [ ] **Step 1: Write the failing scope test**

Create `internal/modules/attendance/manualsync_push_prepare_integration_test.go` with:

```go
package attendance

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/gorm"
)

type pushPrepareFixture struct {
	periodID, workBaseID       int64
	selected, other, outsider  int64
	groupMember, locked        int64
	groupCode                  string
	date                       string
}

func seedPushPrepareFixture(t *testing.T, gdb *gorm.DB) pushPrepareFixture {
	t.Helper()
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	wbCode := "ITPP" + suffix
	periodName := "IT Push Period " + suffix

	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Push WB', 'plant', 1, NOW(), NOW())`, wbCode).Error; err != nil {
		t.Fatalf("work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID) })

	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 4, 'active', '2099-04-01', '2099-04-30', 0, NOW(), NOW())`, periodName).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE name = ?`, periodName).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	employee := func(tag string) int64 {
		return seedManualSyncEmployee(t, gdb, "ITPP-"+tag+"-"+suffix)
	}
	selected := employee("SEL")
	other := employee("OTH")
	outsider := employee("OUT")
	groupMember := employee("GRP")
	locked := employee("LCK")

	addMember := func(id int64) {
		gdb.Exec(`INSERT INTO employee_period_members
			(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, id, periodID, wbID)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, id) })
	}
	for _, id := range []int64{selected, other, groupMember, locked} {
		addMember(id)
	}

	groupCode := "ITPG" + suffix
	gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT', 'IT Push Group', ?, 1, NOW(), NOW())`, wbID, groupCode)
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, groupCode).Scan(&masterID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_group_masters WHERE id = ?`, masterID) })
	gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, groupMember, masterID, wbID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ?`, masterID)
	})

	date := "2099-04-10"
	for _, id := range []int64{selected, other, outsider, groupMember, locked} {
		gdb.Exec(`INSERT INTO att_manual_detect
			(uuid, employee_id, date, status, check_in, check_out, time_scan_result, created_at, updated_at)
			VALUES (UUID(), ?, ?, 'lengkap', '2099-04-10 08:00:00', '2099-04-10 17:00:00', '{}', NOW(), NOW())`, id, date)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id IN ?`,
			[]int64{selected, other, outsider, groupMember, locked})
	})

	insertPrepare := func(id int64, isLocked bool) {
		gdb.Exec(`INSERT INTO att_prepares
			(uuid, employee_id, date, check_in, check_out, status, review_status,
			 lm, lm_count, overtime, overtime_count, late_minutes, is_locked, created_at, updated_at)
			VALUES (UUID(), ?, ?, '2099-04-10 01:00:00', '2099-04-10 02:00:00', 'hadir', 'lengkap',
			 5, 4, 3, 2, 7, ?, NOW(), NOW())`, id, date, isLocked)
	}
	insertPrepare(selected, false)
	insertPrepare(other, false)
	insertPrepare(locked, true)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_prepares WHERE employee_id IN ?`,
			[]int64{selected, other, outsider, groupMember, locked})
	})

	return pushPrepareFixture{
		periodID: periodID, workBaseID: wbID,
		selected: selected, other: other, outsider: outsider,
		groupMember: groupMember, locked: locked,
		groupCode: groupCode, date: date,
	}
}

func postPushPrepare(t *testing.T, h *handler, body map[string]any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/manual-sync/push-prepare", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.manualSyncPushPrepare(w, req)
	var parsed map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	return w.Code, parsed
}

func pushBody(f pushPrepareFixture) map[string]any {
	return map[string]any{
		"period_id": f.periodID, "work_base_id": f.workBaseID,
		"start_date": "2099-04-01", "end_date": "2099-04-30",
	}
}

func preparedRow(t *testing.T, gdb *gorm.DB, empID int64, date string) (checkIn sql.NullTime, status string, lm, late int) {
	t.Helper()
	_ = gdb.Raw(`SELECT check_in, status, lm, late_minutes FROM att_prepares
		WHERE employee_id = ? AND date = ? AND deleted_at IS NULL LIMIT 1`, empID, date).
		Row().Scan(&checkIn, &status, &lm, &late)
	return
}

func TestManualSyncPushPrepareScopesSelection(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Selected employee only.
	body := pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	code, res := postPushPrepare(t, h, body)
	if code != http.StatusOK || res["success"] != true {
		t.Fatalf("selected push -> %d %v", code, res)
	}
	_, selectedStatus, _, _ := preparedRow(t, gdb, f.selected, f.date)
	if selectedStatus != "hadir" {
		t.Fatalf("selected status = %q, want hadir", selectedStatus)
	}
	_, otherStatus, otherLM, _ := preparedRow(t, gdb, f.other, f.date)	if otherStatus != "hadir" || otherLM != 5 {
		t.Errorf("other employee changed: status=%q lm=%d", otherStatus, otherLM)
	}
	var outsiderCount int
	gdb.Raw(`SELECT COUNT(*) FROM att_prepares WHERE employee_id = ? AND date = ?`, f.outsider, f.date).Scan(&outsiderCount)
	if outsiderCount != 0 {
		t.Errorf("outsider prepared rows = %d, want 0", outsiderCount)
	}

	// Non-member selected explicitly -> 422.
	body = pushBody(f)
	body["employee_ids"] = []int64{f.outsider}
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("non-member push -> %d, want 422", code)
	}

	// Group scope pushes only the group member.
	body = pushBody(f)
	body["group_codes"] = []string{f.groupCode}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("group push -> %d %v", code, res)
	}
	var groupCount int
	gdb.Raw(`SELECT COUNT(*) FROM att_prepares WHERE employee_id = ? AND date = ?`, f.groupMember, f.date).Scan(&groupCount)
	if groupCount != 1 {
		t.Errorf("group member prepared rows = %d, want 1", groupCount)
	}

	// A group with no members in this period/work base -> 422.
	body = pushBody(f)
	body["group_codes"] = []string{"NO-SUCH-GROUP"}
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("empty group push -> %d, want 422", code)
	}

	// No scope at all -> 422.
	if code, _ := postPushPrepare(t, h, pushBody(f)); code != http.StatusUnprocessableEntity {
		t.Errorf("empty scope push -> %d, want 422", code)
	}

	// Dates outside the period -> 422.
	body = pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	body["start_date"] = "2099-03-01"
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("out-of-period push -> %d, want 422", code)
	}

	// Missing work base -> 422.
	body = pushBody(f)
	delete(body, "work_base_id")
	body["employee_ids"] = []int64{f.selected}
	if code, _ := postPushPrepare(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("missing work base -> %d, want 422", code)
	}
}
```

- [ ] **Step 2: Run the test and confirm it fails**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestManualSyncPushPrepareScopesSelection -v`
Expected: FAIL — the handler ignores `employee_ids`/`group_codes`, so the non-member is accepted or the other employee is overwritten.

- [ ] **Step 3: Implement the scope**

In `internal/modules/attendance/util.go`, next to `intersectIDs`:

```go
// employeeIDsInGroupCodes returns the employees belonging to any of the group
// master codes.
func (h *handler) employeeIDsInGroupCodes(codes []string) []int64 {
	if len(codes) == 0 {
		return []int64{}
	}
	var ids []int64
	h.deps.DB.Raw(`SELECT DISTINCT gm.employee_id FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE gm.deleted_at IS NULL AND g.code IN ?`, codes).Scan(&ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}
```

In `manualSyncPushPrepare`, after the period/date parsing and before building `where`:

```go
if workBaseID == 0 {
    httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
    return
}
if startDate < pb.Start || endDate > pb.End {
    httpx.Err(w, http.StatusUnprocessableEntity,
        sprintf("Rentang tanggal harus di dalam periode %s.", h.periodName(periodID)))
    return
}
employeeIDs := toIntSlice(body["employee_ids"])
groupCodes := toStringSlice(body["group_codes"])
if len(employeeIDs) == 0 && len(groupCodes) == 0 {
    httpx.Validation(w, map[string][]string{
        "employee_ids": {"Pilih karyawan atau group terlebih dahulu."},
    })
    return
}
if len(employeeIDs) > 0 {
    if msg := h.manualSyncMissingMembers(periodID, employeeIDs, workBaseID); msg != "" {
        httpx.Err(w, http.StatusUnprocessableEntity, msg)
        return
    }
}
scope := h.employeeIDsInPeriodMembership(periodID, workBaseID)
if len(employeeIDs) > 0 {
    scope = intersectIDs(scope, employeeIDs)
}
if len(groupCodes) > 0 {
    scope = intersectIDs(scope, h.employeeIDsInGroupCodes(groupCodes))
}
if len(scope) == 0 {
    httpx.Err(w, http.StatusUnprocessableEntity,
        "Tidak ada karyawan anggota periode yang cocok dengan pilihan.")
    return
}
```

Then replace the `where`/`args` construction with:

```go
where := []string{"d.date >= ?", "d.date <= ?", "d.employee_id IN ?"}
args := []any{startDate, endDate, scope}
```

Remove the old work-base `EXISTS` block (membership already scopes it).

- [ ] **Step 4: Run the test and the build**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestManualSyncPushPrepareScopesSelection -v`
Expected: PASS.

Run: `go build ./...`
Expected: no output, exit 0.

---

### Task 2: Backend — off/leave status and clean overwrite

**Files:**
- Modify: `internal/modules/attendance/manualsync.go` (`manualSyncPushPrepare` record loop ~1239-1330)
- Test: `internal/modules/attendance/manualsync_push_prepare_integration_test.go` (extend)

**Interfaces:**
- Consumes: Task 1 scope; `leave_requests` / `leave_types` schema (see `seedJKTLeave`).
- Produces: no external interface; push writes statuses and zeroes fields.

- [ ] **Step 1: Write the failing status test**

Append to the test file:

```go
func seedPushPrepareLeave(t *testing.T, gdb *gorm.DB, empID int64, date, code string) int64 {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO leave_types
		(uuid, code, name, category, balance_type, day_count_basis, is_active, sort_order, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Izin', 'leave', 'none', 'calendar', 1, 0, NOW(), NOW())`, code).Error; err != nil {
		t.Fatalf("leave type: %v", err)
	}
	var typeID int64
	gdb.Raw(`SELECT id FROM leave_types WHERE code = ? ORDER BY id DESC LIMIT 1`, code).Scan(&typeID)
	reqUUID := randomUUID()
	gdb.Exec(`INSERT INTO leave_requests
		(uuid, employee_id, leave_type_id, start_date, end_date, tanggal_transaksi,
		 days_requested, days_calendar, days_working, day_count_basis, reason, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, 1, 1, 'calendar', 'IT', 'approved', NOW(), NOW())`,
		reqUUID, empID, typeID, date, date, date)
	var reqID int64
	gdb.Raw(`SELECT id FROM leave_requests WHERE uuid = ?`, reqUUID).Scan(&reqID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM leave_requests WHERE id = ?`, reqID)
		gdb.Exec(`DELETE FROM leave_types WHERE id = ?`, typeID)
	})
	return reqID
}

func TestManualSyncPushPrepareStatusAndOverwrite(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	// Off row: status off, detected times survive.
	gdb.Exec(`UPDATE att_manual_detect SET work_pattern_type = 'OFF'
		WHERE employee_id = ? AND date = ?`, f.selected, f.date)
	body := pushBody(f)
	body["employee_ids"] = []int64{f.selected}
	code, res := postPushPrepare(t, h, body)
	if code != http.StatusOK || res["success"] != true {
		t.Fatalf("off push -> %d %v", code, res)
	}
	checkIn, status, lm, late := preparedRow(t, gdb, f.selected, f.date)
	if status != "off" || !checkIn.Valid || lm != 0 || late != 7 {
		t.Errorf("off row: status=%q checkIn=%v lm=%d late=%d; want off, set, 0, 7",
			status, checkIn, lm, late)
	}

	// Leave row: status = leave code, times cleared.
	leaveCode := "iz" + fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	reqID := seedPushPrepareLeave(t, gdb, f.other, f.date, leaveCode)
	gdb.Exec(`UPDATE att_manual_detect SET leave_id = ? WHERE employee_id = ? AND date = ?`,
		reqID, f.other, f.date)
	body = pushBody(f)
	body["employee_ids"] = []int64{f.other}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("leave push -> %d %v", code, res)
	}
	checkIn, status, lm, _ = preparedRow(t, gdb, f.other, f.date)
	if status != leaveCode || checkIn.Valid || lm != 0 {
		t.Errorf("leave row: status=%q checkIn=%v lm=%d; want %q, NULL, 0",
			status, checkIn, lm, leaveCode)
	}

	// Locked row stays exactly as it was and is counted as skipped.
	body = pushBody(f)
	body["employee_ids"] = []int64{f.locked}
	code, res = postPushPrepare(t, h, body)
	if code != http.StatusOK || res["skipped"] != float64(1) {
		t.Fatalf("locked push -> %d %v", code, res)
	}
	lockedIn, lockedStatus, lockedLM, lockedLate := preparedRow(t, gdb, f.locked, f.date)
	if !lockedIn.Valid || lockedStatus != "hadir" || lockedLM != 5 || lockedLate != 7 {
		t.Errorf("locked row changed: in=%v status=%q lm=%d late=%d",
			lockedIn, lockedStatus, lockedLM, lockedLate)
	}

	// An unknown leave id falls back to scan logic instead of erasing times.
	gdb.Exec(`UPDATE att_manual_detect SET leave_id = 999999999 WHERE employee_id = ? AND date = ?`,
		f.groupMember, f.date)
	body = pushBody(f)
	body["employee_ids"] = []int64{f.groupMember}
	if code, res := postPushPrepare(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("unknown leave push -> %d %v", code, res)
	}
	fallbackIn, fallbackStatus, _, _ := preparedRow(t, gdb, f.groupMember, f.date)
	if fallbackStatus != "hadir" || !fallbackIn.Valid {
		t.Errorf("unknown leave row: status=%q in=%v; want hadir and set", fallbackStatus, fallbackIn)
	}
}
```

- [ ] **Step 2: Run the test and confirm it fails**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestManualSyncPushPrepareStatusAndOverwrite -v`
Expected: FAIL — off/leave rows use hadir/absent, and LM fields keep their old values.

- [ ] **Step 3: Implement status and overwrite**

In the handler:

1. Remove `leaveCodes := h.leaveCodeSet()` and the block that skips existing off/cuti rows.
2. Extend the shift struct with `IsDayoff bool` and select `s.is_dayoff`.
3. Build the leave-code map for the records' leave ids:
   ```go
   leaveIDs := []int64{}
   for _, rec := range records {
       if rec.LeaveID.Valid {
           leaveIDs = append(leaveIDs, rec.LeaveID.Int64)
       }
   }
   leaveCodeByID := map[int64]string{}
   if len(leaveIDs) > 0 {
       var rows []struct {
           ID   int64  `gorm:"column:id"`
           Code string `gorm:"column:code"`
       }
       h.deps.DB.Raw(`SELECT r.id, LOWER(lt.code) AS code FROM leave_requests r
           JOIN leave_types lt ON lt.id = r.leave_type_id
           WHERE r.id IN ? AND r.deleted_at IS NULL`, uniqueInt64(leaveIDs)).Scan(&rows)
       for _, row := range rows {
           leaveCodeByID[row.ID] = row.Code
       }
   }
   ```
4. In the record loop, before building the update/insert payload:
   ```go
   leaveCode := ""
   if rec.LeaveID.Valid {
       leaveCode = leaveCodeByID[rec.LeaveID.Int64]
   }
   pattern := strings.ToUpper(strings.TrimSpace(rec.WorkPatternType.String))
   offDay := pattern == "OFF" || pattern == "LIBUR"
   if rec.ShiftID.Valid {
       if s, ok := shifts[rec.ShiftID.Int64]; ok && s.IsDayoff {
           offDay = true
       }
   }

   review := "cek"
   switch rec.Status {
   case "lengkap":
       review = "lengkap"
   case "perhatian":
       review = "perhatian"
   }
   attStatus := "absent"
   if rec.CheckIn.Valid || rec.CheckOut.Valid {
       attStatus = "hadir"
   }

   var ci, co any
   if leaveCode == "" {
       if rec.CheckIn.Valid {
           ci = rec.CheckIn.Time.Format("2006-01-02 15:04:05")
       }
       if rec.CheckOut.Valid {
           co = rec.CheckOut.Time.Format("2006-01-02 15:04:05")
       }
   }
   if leaveCode != "" {
       attStatus = leaveCode
       review = "lengkap"
   } else if offDay {
       attStatus = "off"
       review = "lengkap"
   }
   ```
5. Use `ci`/`co` in both the update map and the insert values.
6. Add to the update map:
   ```go
   "lm": 0, "lm_count": 0, "overtime": 0, "overtime_count": 0,
   ```
   Do not add `late_minutes`.

- [ ] **Step 4: Run the test and the build**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestManualSyncPushPrepare -v`
Expected: both tests PASS.

Run: `go build ./...`
Expected: no output, exit 0.

---

### Task 3: Frontend — Push Prepare modal

**Files:**
- Create: `web/src/Pages/Admin/Attendance/Components/PushPrepareModal.vue`
- Reference: `web/src/Pages/Admin/Attendance/Components/FetchEmployeesModal.vue` (same patterns)

**Interfaces:**
- Consumes: `GET /api/v1/attendance/manual-sync/employees?period_id…&work_base_id…&start_date…&end_date…&search…&group_codes[]…`, `GET /api/v1/attendance/manual-sync/groups`, `POST /api/v1/attendance/manual-sync/push-prepare`.
- Produces: emits `close` and `processed` with `{ message, pushed, skipped }`.

- [ ] **Step 1: Create the modal**

Props: `show`, `periodId`, `startDate`, `endDate`, `workBaseId`.

State:
- `mode` (`'employees' | 'groups'`, default `'employees'`).
- `rows`, `selected` (map id→bool), `search`, `isLoading`.
- `groups` (from `{ labels, masters }`), `selectedGroups` (array of codes).
- `isPushing`, `errorMessage`, request sequence counter.

Behaviour:
- On `show`, reset state; load groups; load employees.
- Employees mode: `GET …/employees` with period/work base/dates/search; checkbox list; "Pilih semua" toggles visible rows; footer disabled when none checked.
- Groups mode: checkbox list grouped by `group_label` (code + name); load employees with `group_codes[]` for the preview count; footer disabled when none checked. If no groups are configured, show an empty state and keep submit disabled in that mode.
- Submit:
  - employees mode → `{ ...base, employee_ids: selectedIds }`
  - groups mode → `{ ...base, group_codes: selectedGroups }`
  - On `success === false`, show `errorMessage`; on 422, show the error inside the modal.
  - On success, `emit('processed', { message: res.message, pushed: res.pushed, skipped: res.skipped })` and `emit('close')`.
- Header/help text: "Push ini akan menimpa baris `att_prepares` karyawan terpilih pada rentang tanggal. Baris terkunci dilewati. LM/lembur dinolkan; late tidak diubah."

- [ ] **Step 2: Build the frontend**

Run: `cd web && npm run build`
Expected: build succeeds.

---

### Task 4: Frontend — wire the modal into ManualSync

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/ManualSync.vue` (button ~134, push function ~922, imports ~400, modal block ~355)

**Interfaces:**
- Consumes: `PushPrepareModal` from Task 3.
- Produces: no external interface.

- [ ] **Step 1: Replace the direct push**

- Import `PushPrepareModal`.
- Replace `isPushing` with `isPushModalOpen` (a `ref(false)`).
- Replace `pushPrepare()` with `openPushModal()` that sets `isPushModalOpen = true`.
- Change the button: `@click="openPushModal"`, and add `!activeWorkBaseId` to `:disabled`.

- [ ] **Step 2: Render and handle the modal**

```html
<PushPrepareModal
  :show="isPushModalOpen"
  :period-id="selectedPeriod"
  :start-date="startDate"
  :end-date="endDate"
  :work-base-id="activeWorkBaseId"
  @close="isPushModalOpen = false"
  @processed="onPushProcessed"
/>
```

```js
async function onPushProcessed(result) {
  isPushModalOpen.value = false
  await showBanner({ success: true, message: result.message || 'Push Prepare selesai.' })
}
```

Remove the old `pushPrepare` body and the `isPushing` ref/usage.

- [ ] **Step 3: Build the frontend**

Run: `cd web && npm run build`
Expected: build succeeds.

---

### Task 5: Verification

**Files:** none.

- [ ] **Step 1: Run the backend push tests**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestManualSyncPushPrepare -v`
Expected: PASS.

- [ ] **Step 2: Build both sides**

Run: `go build ./... && cd web && npm run build`
Expected: both succeed.

- [ ] **Step 3: Manual smoke (if a browser is available)**

1. Open Manual Sync, pick a period and work base.
2. Push Prepare → modal opens; Pilih Karyawan shows only period members; search narrows the list.
3. Switch to Per Group; groups list appears; selecting one and pushing affects only its members.
4. Pushing an employee with an off day yields status Off; a leave day yields the leave code with empty times.
5. LM/lembur columns of the pushed rows reset to 0; locked rows are unchanged and reported as skipped.
