# Lengkapi JKT Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambahkan tombol **Lengkapi JKT** di halaman Sync Kehadiran yang mengisi jam check-in/check-out karyawan group Jakarta dari jadwal shift, hanya pada hari kerja & Sabtu tanpa cuti/holiday.

**Architecture:** Endpoint bulk server-side `POST /api/v1/attendance/prepare/lengkapi-jkt` membaca pointing group JKT dari config `sync-kehadiran`, memuat roster + holiday + leave + baris `att_prepares`, mengevaluasi tiap baris dengan fungsi murni, lalu meng-update baris yang memenuhi kriteria. Frontend menambah sub-tab pointing di offcanvas Pengaturan serta tombol + modal rentang tanggal di halaman Sync.

**Tech Stack:** Go (chi, gorm, MySQL), Vue 3 (`<script setup>`), Tailwind utility classes, Vitest tidak dipakai untuk halaman ini — verifikasi frontend lewat `npm run build`.

**Spec:** `docs/superpowers/specs/2026-12-01-lengkapi-jkt-design.md`

## Global Constraints

- Hanya memperbarui baris `att_prepares` yang **sudah ada**; tidak membuat baris baru.
- Hanya mengisi sisi jam yang kosong; jam yang sudah ada tidak pernah ditimpa.
- Lewati: Minggu, holiday, cuti/izin/sakit approved, hari off roster (`external` persis `M`/`L` atau `IsDayoff`), status baris `libur`/`off`/kode cuti, dan baris `is_locked`.
- `check_in` = `date + shift.work_hour_start`; `check_out` = `date + shift.work_hour_end`; bila `IsOvernight` atau `work_hour_end <= work_hour_start` → `+1 hari`.
- Jam shift `00:00:00` atau kosong → lewati baris.
- Status `absent` (atau kosong) → `hadir`; status lain (`hadir`, `lembur`) dipertahankan. `review_status` → `cek` pada baris yang berubah.
- Nama config persis: `lengkapi_jkt_group_label`, `lengkapi_jkt_group_codes`.
- Izin endpoint: `edit attendances`.
- `end_date` di-clamp ke hari ini; `start_date` setelah hari ini → 422.
- Format tanggal `YYYY-MM-DD`; perhitungan jam memakai `time.Local` (Asia/Jakarta).
- Semua teks UI berbahasa Indonesia.

## Review Focus

1. Pointing menunjuk kode yang tidak ada pada label terpilih → 0 anggota, aksi sukses tanpa menulis apa pun.
2. Karyawan menjadi anggota dua group yang keduanya dicentang di pointing → diproses sekali (`DISTINCT`).
3. Karyawan JKT punya roster tetapi belum punya baris `att_prepares` → tidak membuat baris baru.
4. `end_date` melewati akhir periode/hari ini atau `start_date` setelah hari ini → clamp/422 yang jelas, bukan error 500.
5. Baris `att_prepares` atau roster yang `deleted_at` terisi → diabaikan.

---

### Task 1: Fungsi murni evaluator Lengkapi JKT

**Files:**
- Create: `internal/modules/attendance/prepare_lengkapi_jkt.go`
- Test: `internal/modules/attendance/prepare_lengkapi_jkt_test.go`

**Interfaces:**
- Consumes: `prepareRow` (`prepare.go`), `rosterRow` + `workStart()`/`workEnd()`/`external()` (`util.go`), `timeOrNil()` (`audit.go`), `zeroHour()` (`util.go`), `parseShiftTime()` (`manualsync_lengkapi.go`).
- Produces:
  - `type jktFillInput struct { Date string; Row prepareRow; Roster *rosterRow; IsSunday, IsHoliday, IsLeave, IsLocked bool; LeaveCodes map[string]bool }`
  - `type jktFillPlan struct { CheckIn, CheckOut *time.Time; FilledIn, FilledOut bool; Status, SkipReason string }`
  - `func evaluateLengkapiJKT(in jktFillInput) jktFillPlan`

- [ ] **Step 1: Write the failing unit test**

Create `internal/modules/attendance/prepare_lengkapi_jkt_test.go`:

```go
package attendance

import (
	"database/sql"
	"testing"
	"time"
)

func jktRoster(start, end string, overnight bool) *rosterRow {
	return &rosterRow{
		ShiftWorkStart: sql.NullString{String: start, Valid: true},
		ShiftWorkEnd:   sql.NullString{String: end, Valid: true},
		IsOvernight:    overnight,
	}
}

func jktRow(status string, in, out *time.Time) prepareRow {
	row := prepareRow{Status: status}
	if in != nil {
		row.CheckIn = sql.NullTime{Time: *in, Valid: true}
	}
	if out != nil {
		row.CheckOut = sql.NullTime{Time: *out, Valid: true}
	}
	return row
}

func jktTime(date, hour string) *time.Time { return parseShiftTime(date, hour) }

func TestEvaluateLengkapiJKT(t *testing.T) {
	const date = "2099-03-02" // Monday
	base := jktFillInput{Date: date, Row: jktRow("absent", nil, nil), Roster: jktRoster("08:00:00", "17:00:00", false)}
	with := func(fn func(*jktFillInput)) jktFillInput {
		in := base
		// Salin roster per kasus: beberapa kasus memutasi field roster.
		if base.Roster != nil {
			r := *base.Roster
			in.Roster = &r
		}
		fn(&in)
		return in
	}

	cases := []struct {
		name       string
		in         jktFillInput
		wantSkip   string
		fillIn     bool
		fillOut    bool
		wantStatus string
	}{
		{"sunday", with(func(i *jktFillInput) { i.IsSunday = true }), "sunday", false, false, ""},
		{"holiday", with(func(i *jktFillInput) { i.IsHoliday = true }), "holiday", false, false, ""},
		{"leave", with(func(i *jktFillInput) { i.IsLeave = true }), "leave", false, false, ""},
		{"locked", with(func(i *jktFillInput) { i.IsLocked = true }), "locked", false, false, ""},
		{"no roster", with(func(i *jktFillInput) { i.Roster = nil }), "no_roster", false, false, ""},
		{"no shift hours", with(func(i *jktFillInput) { i.Roster = jktRoster("00:00:00", "17:00:00", false) }), "no_shift_hours", false, false, ""},
		{"off external L", with(func(i *jktFillInput) { i.Roster.ExternalCode = sql.NullString{String: "L", Valid: true} }), "off", false, false, ""},
		{"dayoff flag", with(func(i *jktFillInput) { i.Roster.IsDayoff = true }), "off", false, false, ""},
		{"status libur", with(func(i *jktFillInput) { i.Row.Status = "libur" }), "off", false, false, ""},
		{"status leave code", with(func(i *jktFillInput) { i.Row.Status = "ct"; i.LeaveCodes = map[string]bool{"ct": true} }), "off", false, false, ""},
		{"both complete", with(func(i *jktFillInput) {
			i.Row = jktRow("hadir", jktTime(date, "08:00:00"), jktTime(date, "17:00:00"))
		}), "complete", false, false, ""},
		{"both missing fills both", base, "", true, true, "hadir"},
		{"only check_in missing", with(func(i *jktFillInput) {
			i.Row = jktRow("hadir", nil, jktTime(date, "17:00:00"))
		}), "", true, false, ""},
		{"only check_out missing", with(func(i *jktFillInput) {
			i.Row = jktRow("hadir", jktTime(date, "08:00:00"), nil)
		}), "", false, true, ""},
		{"lembur status kept", with(func(i *jktFillInput) { i.Row.Status = "lembur" }), "", true, true, ""},
		{"overnight check_out next day", with(func(i *jktFillInput) {
			i.Roster = jktRoster("22:00:00", "06:00:00", true)
		}), "", true, true, "hadir"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := evaluateLengkapiJKT(tc.in)
			if got.SkipReason != tc.wantSkip {
				t.Fatalf("SkipReason = %q, want %q", got.SkipReason, tc.wantSkip)
			}
			if got.FilledIn != tc.fillIn || got.FilledOut != tc.fillOut {
				t.Fatalf("filled = in:%v out:%v, want in:%v out:%v", got.FilledIn, got.FilledOut, tc.fillIn, tc.fillOut)
			}
			if got.Status != tc.wantStatus {
				t.Fatalf("Status = %q, want %q", got.Status, tc.wantStatus)
			}
		})
	}
}

func TestEvaluateLengkapiJKTValues(t *testing.T) {
	const date = "2099-03-02"

	got := evaluateLengkapiJKT(jktFillInput{
		Date:   date,
		Row:    jktRow("absent", nil, nil),
		Roster: jktRoster("08:00:00", "17:00:00", false),
	})
	if got.CheckIn == nil || got.CheckIn.Format("2006-01-02 15:04:05") != date+" 08:00:00" {
		t.Fatalf("CheckIn = %v", got.CheckIn)
	}
	if got.CheckOut == nil || got.CheckOut.Format("2006-01-02 15:04:05") != date+" 17:00:00" {
		t.Fatalf("CheckOut = %v", got.CheckOut)
	}

	got = evaluateLengkapiJKT(jktFillInput{
		Date:   date,
		Row:    jktRow("absent", nil, nil),
		Roster: jktRoster("22:00:00", "06:00:00", true),
	})
	if got.CheckOut == nil || got.CheckOut.Format("2006-01-02 15:04:05") != "2099-03-03 06:00:00" {
		t.Fatalf("overnight CheckOut = %v", got.CheckOut)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/modules/attendance -run 'TestEvaluateLengkapiJKT' -v`
Expected: FAIL — `undefined: evaluateLengkapiJKT` / `jktFillInput`.

- [ ] **Step 3: Implement evaluator**

Create `internal/modules/attendance/prepare_lengkapi_jkt.go` with the types and function below. Keep the package-level (not method) so it stays pure.

```go
package attendance

import (
	"strings"
	"time"
)

type jktFillInput struct {
	Date       string
	Row        prepareRow
	Roster     *rosterRow
	IsSunday   bool
	IsHoliday  bool
	IsLeave    bool
	IsLocked   bool
	LeaveCodes map[string]bool
}

type jktFillPlan struct {
	CheckIn    *time.Time
	CheckOut   *time.Time
	FilledIn   bool
	FilledOut  bool
	Status     string
	SkipReason string
}

func evaluateLengkapiJKT(in jktFillInput) jktFillPlan {
	plan := jktFillPlan{CheckIn: timeOrNil(in.Row.CheckIn), CheckOut: timeOrNil(in.Row.CheckOut)}
	status := strings.ToLower(strings.TrimSpace(in.Row.Status))

	switch {
	case in.IsSunday:
		plan.SkipReason = "sunday"
		return plan
	case in.IsHoliday:
		plan.SkipReason = "holiday"
		return plan
	case in.IsLeave:
		plan.SkipReason = "leave"
		return plan
	case in.IsLocked:
		plan.SkipReason = "locked"
		return plan
	case in.Roster == nil:
		plan.SkipReason = "no_roster"
		return plan
	}

	start, end := in.Roster.workStart(), in.Roster.workEnd()
	if zeroHour(start) || zeroHour(end) {
		plan.SkipReason = "no_shift_hours"
		return plan
	}
	external := strings.ToUpper(strings.TrimSpace(in.Roster.external()))
	if external == "M" || external == "L" || in.Roster.IsDayoff ||
		status == "libur" || status == "off" || in.LeaveCodes[status] {
		plan.SkipReason = "off"
		return plan
	}
	if plan.CheckIn != nil && plan.CheckOut != nil {
		plan.SkipReason = "complete"
		return plan
	}

	if plan.CheckIn == nil {
		plan.CheckIn = parseShiftTime(in.Date, *start)
		plan.FilledIn = plan.CheckIn != nil
	}
	if plan.CheckOut == nil {
		out := parseShiftTime(in.Date, *end)
		if out != nil && (in.Roster.IsOvernight || *end <= *start) {
			next := out.AddDate(0, 0, 1)
			out = &next
		}
		plan.CheckOut = out
		plan.FilledOut = out != nil
	}
	if !plan.FilledIn && !plan.FilledOut {
		plan.SkipReason = "no_fill"
		return plan
	}
	if status == "absent" || status == "" {
		plan.Status = "hadir"
	}
	return plan
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/modules/attendance -run 'TestEvaluateLengkapiJKT' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/prepare_lengkapi_jkt.go internal/modules/attendance/prepare_lengkapi_jkt_test.go
git commit -m "feat(attendance): add Lengkapi JKT row evaluator

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 2: Endpoint bulk Lengkapi JKT + config + integration test

**Files:**
- Modify: `internal/modules/attendance/prepare_lengkapi_jkt.go`
- Modify: `internal/modules/attendance/module.go:50-52` (blok ATTENDANCE PREPARE)
- Modify: `internal/modules/attendance/util.go:377-388` (`defaultsFor("sync-kehadiran")`)
- Test: `internal/modules/attendance/prepare_lengkapi_jkt_integration_test.go`

**Interfaces:**
- Consumes: `evaluateLengkapiJKT` (Task 1), `h.pageConfig("sync-kehadiran")`, `h.periodBounds(periodID)`, `h.periodName(periodID)`, `h.rostersInRange`, `collapseRostersByEmployeeDate`, `h.holidaySet`, `h.leaveDaysInRange`, `h.leaveCodeSet`, `h.employeeIDsInPeriodMembership`, `prepareSelectColumns()`, `h.updatePreparedRow`, `httpx.Validation`/`httpx.Err`/`httpx.JSON`, `today()`.
- Produces:
  - `func jktGroupPointing(cfg map[string]any) (label string, codes []string)`
  - `func (h *handler) jktGroupMemberIDs(periodID, workBaseID int64, label string, codes []string) []int64`
  - `func (h *handler) lengkapiJKTPrepare(periodID, workBaseID int64, label string, codes []string, start, end string) map[string]int`
  - `func (h *handler) prepareLengkapiJKT(w http.ResponseWriter, r *http.Request)`

- [ ] **Step 1: Add defaults and pure config parser**

In `internal/modules/attendance/util.go`, inside `defaultsFor` case `"sync-kehadiran"`, add:

```go
			"lengkapi_jkt_group_label":   "",
			"lengkapi_jkt_group_codes":   []any{},
```

In `prepare_lengkapi_jkt.go`, add:

```go
func jktGroupPointing(cfg map[string]any) (label string, codes []string) {
	label = strings.TrimSpace(toString(cfg["lengkapi_jkt_group_label"]))
	seen := map[string]bool{}
	for _, raw := range toStringSlice(cfg["lengkapi_jkt_group_codes"]) {
		code := strings.TrimSpace(raw)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		codes = append(codes, code)
	}
	return label, codes
}
```

Write a unit test `TestJKTGroupPointing` in `prepare_lengkapi_jkt_test.go` covering: empty config → `("", empty)`; whitespace-only label/codes trimmed; duplicate codes deduped; non-string entries ignored. Run it:

`go test ./internal/modules/attendance -run 'TestJKTGroupPointing' -v`
Expected: PASS after the function compiles.

- [ ] **Step 2: Write the failing integration test**

Create `internal/modules/attendance/prepare_lengkapi_jkt_integration_test.go`. Reuse helpers from `manualsync_integration_test.go` (`manualSyncTestHandler`, `seedManualSyncEmployee`, `seedManualSyncShift`, `seedManualSyncRoster`, `seedManualSyncScope`). Use `time.Now().UnixNano()` for unique codes; use dates `2099-03-01` (Sunday) .. `2099-03-06`.

The test must:

1. Create scope + a JKT member and an outsider who is a period member but not in the group.
2. Create two `employee_group_masters` rows under `group_label = 'PERHITUNGAN'` with distinct unique `code`s (`kodeA`, `kodeB`), `is_active = 1`, and the `work_base_id`; add the member to **both** groups. This pins `DISTINCT`: the join returns two rows for one employee, but the service must process them once. Config passed to the service is `[]string{kodeA, kodeB}`.
3. Seed shift `08:00:00`–`17:00:00` and rosters for both employees on `2099-03-02`.
4. Seed rosters for the member on `2099-03-01` (Sunday), `2099-03-03` (holiday), `2099-03-04` (leave), `2099-03-05` (locked), and `2099-03-06` (no prepare row). Also create a **second JKT member** (add to both groups) with an active `att_prepares` row on `2099-03-02` but only a soft-deleted roster (`deleted_at = NOW()`).
5. Insert `sch_holidays` for `2099-03-03`:

```sql
INSERT INTO sch_holidays (uuid, date, name, type, is_national_holiday, is_company_holiday, created_at, updated_at)
VALUES (?, ?, 'IT Holiday', 'national', 1, 0, NOW(), NOW());
```
6. Insert an approved leave type/request/day for the member on `2099-03-04`. Seed SQL (adjust only if the live schema rejects a column):

```sql
INSERT INTO leave_types
  (uuid, code, name, category, balance_type, day_count_basis, is_active, sort_order, created_at, updated_at)
VALUES (?, ?, 'IT Cuti', 'leave', 'none', 'calendar', 1, 0, NOW(), NOW());

INSERT INTO leave_requests
  (uuid, employee_id, leave_type_id, start_date, end_date, tanggal_transaksi,
   days_requested, days_calendar, days_working, day_count_basis, reason, status, created_at, updated_at)
VALUES (?, ?, (SELECT id FROM leave_types WHERE code = ? ORDER BY id DESC LIMIT 1),
  ?, ?, ?, 1, 1, 1, 'calendar', 'IT', 'approved', NOW(), NOW());

INSERT INTO leave_request_days
  (uuid, leave_request_id, employee_id, date, portion, is_working_day, day_source, created_at, updated_at)
VALUES (?, (SELECT id FROM leave_requests WHERE uuid = ?), ?, ?, 1, 1, 'manual', NOW(), NOW());
```
7. Insert `att_prepares` rows (`uuid, employee_id, date, periode_start, periode_end, status, review_status, created_at, updated_at`) for member dates `03-01`..`03-05` and outsider `03-02`, all `status='absent'`, `review_status='cek'`, nullable check times. Set `is_locked=1` on member `03-05`.
8. Insert a soft-deleted prepare row for member on `2099-03-06` (`deleted_at = NOW()`); it must not be re-created.
9. Call `stats := h.lengkapiJKTPrepare(periodID, wbID, "PERHITUNGAN", []string{kodeA, kodeB}, "2099-03-01", "2099-03-06")`.
10. Register `t.Cleanup` for every seeded row that the existing helpers do not manage: group masters/members, `att_prepares`, `sch_holidays`, leave type/request/day, the outsider's `employee_period_members`, and any extra employee. Use `nano`-unique codes so reruns never collide.

Assertions:
- `stats["dilengkapi"] == 1`, `stats["diisi_in"] == 1`, `stats["diisi_out"] == 1`, `stats["terkunci"] == 1`, `stats["gagal"] == 0`.
- Member `2099-03-02`: `check_in = '08:00:00'`, `check_out = '17:00:00'`, `status = 'hadir'`, `review_status = 'cek'`.
- Member `03-01` (Sunday), `03-03` (holiday), `03-04` (leave), `03-05` (locked): both times still `NULL`.
- Outsider `03-02`: times still `NULL`, status still `absent`.
- Second JKT member `03-02` (soft-deleted roster only): times still `NULL`.
- `SELECT COUNT(*) FROM att_prepares WHERE employee_id = ? AND date = '2099-03-06'` counts only the soft-deleted row (no new active row).

Also add `TestPrepareLengkapiJKTRejectsUnconfigured`:
- Use `manualSyncTestHandler`.
- POST `{}` to `h.prepareLengkapiJKT` → 422 (missing fields; no DB config needed).
- Create a pay period covering today plus a work base via a local helper `seedJKTCurrentScope(t, gdb) (periodID, wbID int64)`: first reuse an existing `pay_periods` row covering today (`start_date <= today AND end_date >= today AND deleted_at IS NULL`) if present; only insert a new period when none exists (`start_date = today-15 hari`, `end_date = today+15 hari`, `period_year/period_month = time.Now()`). Insert a `work_bases` row with a `nano`-unique code. Temporarily write `attendance_configs` for page `sync-kehadiran` with `{"lengkapi_jkt_group_label":"","lengkapi_jkt_group_codes":[]}`, preserving the previous row bytes; restore in `t.Cleanup`. POST `start_date = end_date = today` → 422. Restore must run even if the test fails.

Also add `TestLengkapiJKTNoMatchingCodes` (pins Review Focus #1):
- Same scope/seed pattern as the main test, but call the service with a code that has no master/member.
- Call `h.lengkapiJKTPrepare(periodID, wbID, "PERHITUNGAN", []string{"TIDAK-ADA"}, start, end)`.
- Assert every stat is `0` and no `att_prepares` row changed (check one row's `check_in` stays `NULL`).

Also add `TestPrepareLengkapiJKTDateRules` (pins Review Focus #4):
- Use `manualSyncTestHandler` + `seedManualSyncScope` (period `2099-03-01`..`2099-03-31`).
- POST `start_date = "2099-03-05"`, `end_date = "2099-03-10"` (start is after today) → `422`.
- POST `start_date = "2099-02-01"`, `end_date = "2099-02-10"` (outside period) → `422`.
- Neither case needs group config: the handler checks period/date rules before reading config.

Also add `TestPrepareLengkapiJKTClampsFuture` (pins the clamp half of Review Focus #4):
- Reuse the current-period/work-base helper from `TestPrepareLengkapiJKTRejectsUnconfigured`; add one employee to `employee_period_members`, two group masters + memberships, a shift `08:00:00`–`17:00:00`, and a roster + `att_prepares` row dated **tomorrow** (`status='absent'`).
- Write a valid config pointing at the master codes (restore in cleanup). POST `start_date = today`, `end_date = periodEnd` → `200`. If the period has no day after today, `t.Skip` (nothing to clamp).
- Assert tomorrow's row still has `check_in IS NULL` (future date was clamped away).

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run 'TestPrepareLengkapiJKT' -v`
Expected before implementation: FAIL — `undefined: lengkapiJKTPrepare` / `prepareLengkapiJKT`.

- [ ] **Step 3: Implement member resolution + service + handler**

In `prepare_lengkapi_jkt.go` add:

```go
func (h *handler) jktGroupMemberIDs(periodID, workBaseID int64, label string, codes []string) []int64 {
	ids := []int64{}
	if label == "" || len(codes) == 0 {
		return ids
	}
	h.deps.DB.Raw(`SELECT DISTINCT m.employee_id
		FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		JOIN employee_group_members gm ON gm.employee_id = m.employee_id AND gm.deleted_at IS NULL
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE m.pay_period_id = ? AND m.work_base_id = ?
		  AND g.group_label = ? AND g.code IN ?`,
		periodID, workBaseID, label, codes).Scan(&ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}
```

Service `lengkapiJKTPrepare`:

```go
func (h *handler) lengkapiJKTPrepare(periodID, workBaseID int64, label string, codes []string, start, end string) map[string]int {
	stats := map[string]int{"dilengkapi": 0, "diisi_in": 0, "diisi_out": 0, "dilewati": 0, "terkunci": 0, "gagal": 0}
	ids := h.jktGroupMemberIDs(periodID, workBaseID, label, codes)
	if len(ids) == 0 {
		return stats
	}

	rosters := collapseRostersByEmployeeDate(h.rostersInRange(ids, start, end))
	rosterByKey := map[string]*rosterRow{}
	for i := range rosters {
		rosterByKey[strconv.FormatInt(rosters[i].EmployeeID, 10)+"|"+rosters[i].Date] = &rosters[i]
	}

	var rows []prepareRow
	h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
		WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL
		ORDER BY employee_id, date`, ids, start, end).Scan(&rows)

	holidays := h.holidaySet(start, end)
	leaveByKey := map[string]leaveDay{}
	for _, d := range h.leaveDaysInRange(ids, start, end) {
		if d.Portion > 0 {
			leaveByKey[strconv.FormatInt(d.EmployeeID, 10)+"|"+d.Date] = d
		}
	}
	leaveCodes := h.leaveCodeSet()

	for _, row := range rows {
		key := strconv.FormatInt(row.EmployeeID, 10) + "|" + row.Date
		roster := rosterByKey[key]
		_, hasLeave := leaveByKey[key]
		isSunday := isSundayStr(row.Date) || (roster != nil && roster.IsSun)
		isHoliday := holidays[row.Date] || (roster != nil && roster.IsHoliday)

		plan := evaluateLengkapiJKT(jktFillInput{
			Date: row.Date, Row: row, Roster: roster,
			IsSunday: isSunday, IsHoliday: isHoliday, IsLeave: hasLeave,
			IsLocked: row.IsLocked, LeaveCodes: leaveCodes,
		})
		if plan.SkipReason == "locked" {
			stats["terkunci"]++
			continue
		}
		if !plan.FilledIn && !plan.FilledOut {
			stats["dilewati"]++
			continue
		}

		sets := map[string]any{"review_status": "cek"}
		if plan.FilledIn {
			sets["check_in"] = nullableTimeValue(plan.CheckIn)
		}
		if plan.FilledOut {
			sets["check_out"] = nullableTimeValue(plan.CheckOut)
		}
		if plan.Status != "" {
			sets["status"] = plan.Status
		}
		if err := updatePreparedRow(h.deps.DB, row.ID, sets); err != nil {
			stats["gagal"]++
			continue
		}
		stats["dilengkapi"]++
		if plan.FilledIn {
			stats["diisi_in"]++
		}
		if plan.FilledOut {
			stats["diisi_out"]++
		}
	}
	return stats
}
```

Handler:

```go
func (h *handler) prepareLengkapiJKT(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	periodID := int64(toInt(body["period_id"]))
	wb := int64(toInt(body["work_base_id"]))
	startDate := toString(body["start_date"])
	endDate := toString(body["end_date"])

	errors := map[string][]string{}
	if periodID == 0 {
		errors["period_id"] = []string{"The period id field is required."}
	}
	if wb == 0 {
		errors["work_base_id"] = []string{"The work base id field is required."}
	}
	if startDate == "" {
		errors["start_date"] = []string{"The start date field is required."}
	}
	if endDate == "" || endDate < startDate {
		errors["end_date"] = []string{"The end date field must be a date after or equal to start date."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}

	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	if startDate < pb.Start || endDate > pb.End {
		httpx.Err(w, http.StatusUnprocessableEntity, sprintf("Rentang tanggal harus di dalam periode %s.", h.periodName(periodID)))
		return
	}
	todayStr := today()
	if startDate > todayStr {
		httpx.Err(w, http.StatusUnprocessableEntity, "Rentang tanggal belum berjalan.")
		return
	}
	if endDate > todayStr {
		endDate = todayStr
	}

	label, codes := jktGroupPointing(h.pageConfig("sync-kehadiran"))
	if label == "" || len(codes) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Group Jakarta belum diatur di Pengaturan → Lengkapi JKT.")
		return
	}

	stats := h.lengkapiJKTPrepare(periodID, wb, label, codes, startDate, endDate)
	msg := sprintf("%d baris dilengkapi (%d check-in, %d check-out), %d dilewati.",
		stats["dilengkapi"], stats["diisi_in"], stats["diisi_out"], stats["dilewati"])
	if stats["terkunci"] > 0 {
		msg += sprintf(" %d terkunci.", stats["terkunci"])
	}
	if stats["gagal"] > 0 {
		msg += sprintf(" %d gagal.", stats["gagal"])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"success": stats["gagal"] == 0, "message": msg, "stats": stats})
}
```

- [ ] **Step 4: Register the route**

In `internal/modules/attendance/module.go`, after the existing `prepare/lengkapi` line (around line 51), add:

```go
		r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/prepare/lengkapi-jkt", h.prepareLengkapiJKT)
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/modules/attendance -run 'TestEvaluateLengkapiJKT|TestJKTGroupPointing' -v`
Expected: PASS.

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run 'TestPrepareLengkapiJKT' -v`
Expected: PASS (or skip when `HRIS_ATT_IT` is unset).

- [ ] **Step 6: Build and vet**

Run: `go build ./... && go vet ./...`
Expected: no output/errors.

- [ ] **Step 7: Commit**

```bash
git add internal/modules/attendance/prepare_lengkapi_jkt.go internal/modules/attendance/prepare_lengkapi_jkt_integration_test.go internal/modules/attendance/module.go internal/modules/attendance/util.go
git commit -m "feat(attendance): add bulk Lengkapi JKT endpoint

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 3: Sub-tab pointing JKT di Pengaturan Sync Kehadiran

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/Components/SyncKehadiranSettingsOffcanvas.vue`

**Interfaces:**
- Consumes: `groupLabels`/`groupMasters` already loaded, `GET/PUT /api/v1/attendance/configs/sync-kehadiran`.
- Produces: config keys `lengkapi_jkt_group_label` (string) and `lengkapi_jkt_group_codes` (string[]).

- [ ] **Step 1: Wire state, config load, and save**

In the `<script setup>`:

1. Extend `MANAGED_KEYS` with `'lengkapi_jkt_group_label'`, `'lengkapi_jkt_group_codes'`.
2. Add refs:

```js
const jktGroupLabel = ref('PERHITUNGAN')
const jktGroupCodes = ref([])
```

3. In `fetchConfig`, after the audit keys:

```js
jktGroupLabel.value = typeof cfg.lengkapi_jkt_group_label === 'string' && cfg.lengkapi_jkt_group_label.trim()
  ? cfg.lengkapi_jkt_group_label.trim()
  : 'PERHITUNGAN'
jktGroupCodes.value = Array.isArray(cfg.lengkapi_jkt_group_codes)
  ? [...new Set(cfg.lengkapi_jkt_group_codes.map((c) => String(c ?? '')).filter(Boolean))]
  : []
```

4. In `saveConfig` payload:

```js
lengkapi_jkt_group_label: jktGroupLabel.value || 'PERHITUNGAN',
lengkapi_jkt_group_codes: [...new Set(jktGroupCodes.value.map(String).filter(Boolean))],
```

5. Add computeds mirroring the audit pattern:

```js
const jktLabelOptions = computed(() => {
  const labels = [...groupLabels.value]
  if (jktGroupLabel.value && !labels.includes(jktGroupLabel.value)) labels.unshift(jktGroupLabel.value)
  return labels
})

const jktGroupOptions = computed(() =>
  groupMasters.value
    .filter((m) => m.group_label === jktGroupLabel.value)
    .sort((a, b) => String(a.code).localeCompare(String(b.code))),
)

const jktSelectedCount = computed(
  () => jktGroupOptions.value.filter((m) => jktGroupCodes.value.includes(m.code)).length,
)
```

- [ ] **Step 2: Add the third tab button and panel**

Change the tab grid from `grid-cols-2` to `grid-cols-3` and add:

```html
<button type="button" role="tab" :aria-selected="activeTab === 'jkt'"
  class="ui-btn ui-btn-sm"
  :class="activeTab === 'jkt' ? 'ui-btn-primary' : 'ui-btn-ghost'"
  @click="activeTab = 'jkt'">
  Lengkapi JKT
</button>
```

After the audit `<template v-else>`, turn it into `<template v-else-if="activeTab === 'audit'">` and add a new panel:

```html
<template v-else>
  <p class="text-xs text-(--text-muted)">
    Tombol <span class="font-medium text-(--text-main)">Lengkapi JKT</span> di halaman Sync
    mengisi jam check-in/check-out karyawan dari jadwal shift. Hanya hari kerja & Sabtu,
    tanpa cuti/izin/sakit dan bukan holiday. Karyawan di luar kode yang dicentang tidak disentuh.
  </p>

  <div class="ui-field">
    <label class="ui-label" for="sk-jkt-group-label">Label group (sumber kode)</label>
    <select id="sk-jkt-group-label" v-model="jktGroupLabel" class="ui-select" :disabled="!canEdit">
      <option v-for="label in jktLabelOptions" :key="label" :value="label">{{ label }}</option>
    </select>
  </div>

  <div class="space-y-1">
    <p class="text-sm font-medium text-(--text-main)">
      Group Jakarta
      <span class="text-xs font-normal text-(--text-muted)">
        ({{ jktSelectedCount }} group dipilih)
      </span>
    </p>
    <div v-if="jktGroupOptions.length === 0" class="text-xs text-(--text-muted) italic">
      Tidak ada grup pada label ini.
    </div>
    <label v-for="m in jktGroupOptions" :key="m.id"
      class="flex items-center gap-2 text-sm text-(--text-main) cursor-pointer">
      <input v-model="jktGroupCodes" type="checkbox" :value="m.code"
        class="ui-checkbox" :disabled="!canEdit" />
      <span>
        {{ m.code }}
        <span class="text-(--text-muted)">· {{ m.name }}</span>
      </span>
    </label>
  </div>
</template>
```

- [ ] **Step 3: Build the frontend**

Run: `cd web && npm run build`
Expected: build succeeds with no Vue template/compile errors.

- [ ] **Step 4: Commit**

```bash
git add web/src/Pages/Admin/Attendance/Components/SyncKehadiranSettingsOffcanvas.vue
git commit -m "feat(web): add Lengkapi JKT group pointing setting

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 4: Tombol Lengkapi JKT + modal rentang tanggal

**Files:**
- Create: `web/src/Pages/Admin/Attendance/Components/LengkapiJktModal.vue`
- Modify: `web/src/Pages/Admin/Attendance/SyncKehadiran.vue`

**Interfaces:**
- Consumes: `POST /api/v1/attendance/prepare/lengkapi-jkt` (Task 2), config `lengkapi_jkt_group_codes` (Task 3), `useApi`, `BaseModal`, `BaseButton`.
- Produces: `LengkapiJktModal` props `{ show, periodId, workBaseId, periodStart, periodEnd, today }`, emits `close` and `processed`.

- [ ] **Step 1: Create the modal**

`LengkapiJktModal.vue` — `<script setup>`:

```js
import { computed, ref, watch } from 'vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import { useApi } from '../../../../composables/useApi'

const props = defineProps({
  show: { type: Boolean, default: false },
  periodId: { type: [String, Number], default: '' },
  workBaseId: { type: [String, Number, null], default: null },
  periodStart: { type: String, default: '' },
  periodEnd: { type: String, default: '' },
  today: { type: String, default: '' },
})
const emit = defineEmits(['close', 'processed'])
const { post } = useApi()

const startDate = ref('')
const endDate = ref('')
const isProcessing = ref(false)
const errorMessage = ref('')

const maxEnd = computed(() => (props.today && props.periodEnd ? (props.periodEnd < props.today ? props.periodEnd : props.today) : props.periodEnd))

const rangeError = computed(() => {
  if (!startDate.value || !endDate.value) return 'Isi tanggal mulai dan tanggal selesai.'
  if (startDate.value > endDate.value) return 'Tanggal mulai harus sebelum atau sama dengan tanggal selesai.'
  if (props.periodStart && startDate.value < props.periodStart) return 'Tanggal mulai berada di luar periode.'
  if (maxEnd.value && endDate.value > maxEnd.value) return 'Tanggal selesai melewati batas periode/hari ini.'
  return ''
})

function reset() {
  startDate.value = props.periodStart || ''
  endDate.value = maxEnd.value || ''
  errorMessage.value = ''
}

watch(() => props.show, (open) => { if (open) reset() })

async function process() {
  if (rangeError.value) return
  isProcessing.value = true
  errorMessage.value = ''
  try {
    const res = await post('/api/v1/attendance/prepare/lengkapi-jkt', {
      period_id: props.periodId,
      work_base_id: props.workBaseId,
      start_date: startDate.value,
      end_date: endDate.value,
    })
    if (res.success === false) {
      errorMessage.value = res.message || 'Sebagian baris gagal dilengkapi.'
      return
    }
    emit('processed', { message: res.message, stats: res.stats })
    emit('close')
  } catch (e) {
    errorMessage.value = e.message || 'Gagal memproses Lengkapi JKT.'
  } finally {
    isProcessing.value = false
  }
}
</script>
```

Template: `BaseModal` (`size="sm"`, title "Lengkapi JKT"), error box, scope note (buku aktif + semua karyawan group JKT), two date inputs (`type="date"`, `:min="periodStart"`, `:max="maxEnd"`), `rangeError` text, footer Batal + Proses (loading, disabled when `rangeError`). Mirror the Sync modal's markup style in `SyncKehadiran.vue:501-550`.

- [ ] **Step 2: Wire the page state and config**

In `SyncKehadiran.vue`:

1. Import `usePermissionStore` and the modal:

```js
import LengkapiJktModal from './Components/LengkapiJktModal.vue'
import { usePermissionStore } from '@/Stores/permission'
```

2. Add state:

```js
const permission = usePermissionStore()
const canLengkapiJkt = computed(() => permission.can('edit attendances'))
const isLengkapiJktOpen = ref(false)
const jktGroupCodes = ref([])
```

3. In `fetchDisplayConfig`, after reading `display_tabs`:

```js
jktGroupCodes.value = Array.isArray(cfg.lengkapi_jkt_group_codes) ? cfg.lengkapi_jkt_group_codes : []
```

4. In `onSettingsSaved`, also:

```js
if (Array.isArray(cfg?.lengkapi_jkt_group_codes)) {
  jktGroupCodes.value = cfg.lengkapi_jkt_group_codes
}
```

5. Add handlers:

```js
function openLengkapiJkt() {
  if (auth.isReadOnly || !canLengkapiJkt.value) return
  if (!activeWorkBaseId.value || !selectedPeriod.value) return
  if (jktGroupCodes.value.length === 0) {
    syncResult.value = {
      success: false,
      message: 'Group Jakarta belum diatur. Buka Pengaturan → Lengkapi JKT.',
    }
    return
  }
  syncResult.value = null
  isLengkapiJktOpen.value = true
}

async function onLengkapiJktProcessed(payload) {
  isLengkapiJktOpen.value = false
  await fetchData(true)
  syncResult.value = { success: true, message: payload.message }
}
```

6. Add the toolbar button next to Sync:

```html
<BaseButton
  variant="secondary"
  :disabled="auth.isReadOnly || !canLengkapiJkt || !activeWorkBaseId || !selectedPeriod"
  title="Lengkapi jam kehadiran karyawan group Jakarta dari jadwal shift"
  @click="openLengkapiJkt"
>
  <template #icon-left>
    <i class="bx bx-check-double text-base"></i>
  </template>
  Lengkapi JKT
</BaseButton>
```

7. Render the modal near the other modals:

```html
<LengkapiJktModal
  :show="isLengkapiJktOpen"
  :period-id="selectedPeriod"
  :work-base-id="activeWorkBaseId"
  :period-start="getPeriodDates().start"
  :period-end="getPeriodDates().end"
  :today="todayIso"
  @close="isLengkapiJktOpen = false"
  @processed="onLengkapiJktProcessed"
/>
```

- [ ] **Step 3: Build the frontend**

Run: `cd web && npm run build`
Expected: build succeeds.

- [ ] **Step 4: Commit**

```bash
git add web/src/Pages/Admin/Attendance/Components/LengkapiJktModal.vue web/src/Pages/Admin/Attendance/SyncKehadiran.vue
git commit -m "feat(web): add Lengkapi JKT button and date-range modal

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 5: Verifikasi menyeluruh

**Files:** none (verification only).

- [ ] **Step 1: Run the Go suite**

Run: `go build ./... && go vet ./... && go test ./internal/modules/attendance/`
Expected: build/vet clean; unit tests PASS (integration tests skip without `HRIS_ATT_IT=1`).

- [ ] **Step 2: Run the frontend build**

Run: `cd web && npm run build`
Expected: build succeeds.

- [ ] **Step 3: Spot-check the feature manually**

1. Buka `Pengaturan → Lengkapi JKT` di halaman Sync, pilih label + kode group Jakarta, Simpan.
2. Klik **Lengkapi JKT**, isi rentang tanggal, Proses.
3. Pastikan banner hasil muncul dan tabel memuat ulang; baris Minggu/holiday/cuti/terkunci tidak berubah.
4. Kosongkan pointing lalu klik tombol lagi → muncul pesan untuk mengatur group, tanpa request tulis.

- [ ] **Step 4: Commit any final fixes**

If a fix was needed, stage only the files touched by that fix (never `git add -A`) and commit:

```bash
git add <changed files>
git commit -m "fix(attendance): address Lengkapi JKT verification findings

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```
