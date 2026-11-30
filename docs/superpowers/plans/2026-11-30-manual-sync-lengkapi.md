# Proses Lengkapi Manual Sync — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambah tombol **Lengkapi** di halaman Manual Sync yang memproses sekelompok baris `att_manual_detect` menjadi `lengkap` sesuai aturan hari libur/Minggu dan mengisi jam yang kosong dari jadwal shift.

**Architecture:** Endpoint bulk baru `POST /manual-sync/lengkapi` menerima periode, buku kerja, rentang tanggal, daftar karyawan, dan flag `lengkapi_absen`. Server memuat roster + baris detect, mengevaluasi lewat fungsi murni, lalu menulis update. Frontend menambah modal pemilihan karyawan (mengikuti tab tampilan aktif) dan tombol toolbar.

**Tech Stack:** Go (chi, gorm, MySQL), Vue 3 (`<script setup>`), BaseModal/BaseButton/BaseCard.

**Spec:** `docs/superpowers/specs/2026-11-30-manual-sync-lengkapi-design.md`

## Global Constraints

- Izin endpoint tulis: `sync attendances`.
- Hanya `work_pattern_type` **persis** `"SHIFT"` yang dianggap pola shift. `LONGSHIFT`, `FLEX-SHIFT`, `FIXED`, dll. masuk kelompok "selain SHIFT".
- `M`/`L` dicocokkan **persis** pada `external_code`; kode turunan (`ML`, `ML3`), nilai kosong, dan flag `is_sun`/`is_holiday`/`is_dayoff` tidak dianggap `M`/`L`.
- Baris M/L tanpa jam hanya menjadi `lengkap` bila **tidak ada log mentah** di `time_scan_result` (`raw_logs`, `window_logs`, atau `all_logs`).
- Isian dari jadwal menulis `manual_in`/`manual_out` (`"HH:MM"`) ke `time_scan_result` agar bertahan saat Fetch ulang "Timpa".
- `work_hour_start`/`work_hour_end` bernilai `00:00:00` dianggap kosong saat mengisi.
- Tidak ada migrasi/tabel/kolom baru.
- Baris yang sudah `lengkap` tidak diproses.
- `groupCodes` frontend hanya dikirim bila tab tampilan benar-benar tampil (`hasLoaded && viewTabItems.length > 0`).

## Review Focus

1. **`time_scan_result` lama hanya punya `all_logs`** — `manualRawScans` harus menghitungnya sebagai bukti scan. Test: `TestManualRawScans` (Task 1).
2. **Roster sudah dihapus saat Lengkapi** — kode `L` harus tetap terbaca dari `sch_shifts.external_code` lewat `shift_id`. Test: `TestLengkapiManualSyncUsesShiftExternalWhenRosterMissing` (Task 2).
3. **Jam jadwal `00:00:00`** — jangan menulis jam tengah malam palsu. Test: kasus `00:00:00` di `TestEvaluateManualLengkapiFill` (Task 1).
4. **Baris sudah `lengkap`** — tidak boleh berubah dan tidak dihitung. Test: `TestLengkapiManualSyncSkipsLengkapRows` (Task 2).
5. **Karyawan di luar anggota periode** — harus 422 dan tidak menulis apa pun. Test: `TestManualSyncLengkapiRejectsNonMember` (Task 3).

---

### Task 1: Evaluator status & pengisian jam (fungsi murni)

**Files:**
- Create: `internal/modules/attendance/manualsync_lengkapi.go`
- Test: `internal/modules/attendance/manualsync_lengkapi_test.go`

**Interfaces:**
- Consumes: `rosterRow` dan method `workStart()`, `workEnd()`, field `IsOvernight` dari `internal/modules/attendance/util.go`.
- Produces:
  - `type manualLengkapiPlan struct { CheckIn, CheckOut *time.Time; Status string; FilledIn, FilledOut bool }`
  - `func evaluateManualLengkapi(date, pattern, external string, checkIn, checkOut *time.Time, rawScans bool, roster *rosterRow, fillAbsen bool) manualLengkapiPlan`
  - `func manualRawScans(tsr map[string]any) bool`

- [ ] **Step 1: Write the failing tests**

Create `internal/modules/attendance/manualsync_lengkapi_test.go`:

```go
package attendance

import (
	"database/sql"
	"testing"
	"time"
)

func msTime(t *testing.T, s string) *time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		t.Fatalf("parse %s: %v", s, err)
	}
	return &v
}

func msNS(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func TestEvaluateManualLengkapiStatus(t *testing.T) {
	const date = "2026-11-01"
	day := &rosterRow{ShiftWorkStart: msNS("08:00:00"), ShiftWorkEnd: msNS("17:00:00")}
	tests := []struct {
		name, pattern, external string
		in, out                 *time.Time
		raw, fill               bool
		want                    string
	}{
		{"both times", "FIXED", "P", msTime(t, date+" 08:00:00"), msTime(t, date+" 17:00:00"), false, false, "lengkap"},
		{"non-shift M", "FIXED", "M", nil, nil, false, false, "lengkap"},
		{"non-shift L", "FLEX-SHIFT", "L", nil, nil, false, false, "lengkap"},
		{"child code is not M/L", "FIXED", "ML", nil, nil, false, false, ""},
		{"non-shift workday", "FIXED", "P", nil, nil, false, false, ""},
		{"shift L", "SHIFT", "L", nil, nil, false, false, "lengkap"},
		{"shift M", "SHIFT", "M", nil, nil, false, false, ""},
		{"longshift is non-shift", "LONGSHIFT", "M", nil, nil, false, false, "lengkap"},
		{"raw scan blocks off day", "FIXED", "L", nil, nil, true, false, ""},
		{"one side no fill", "FIXED", "P", msTime(t, date+" 08:00:00"), nil, false, false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := evaluateManualLengkapi(date, tc.pattern, tc.external, tc.in, tc.out, tc.raw, day, tc.fill)
			if got.Status != tc.want {
				t.Fatalf("status = %q, want %q", got.Status, tc.want)
			}
		})
	}
}

func TestEvaluateManualLengkapiFill(t *testing.T) {
	const date = "2026-11-01"
	day := &rosterRow{ShiftWorkStart: msNS("08:00:00"), ShiftWorkEnd: msNS("17:00:00")}

	got := evaluateManualLengkapi(date, "FIXED", "P", msTime(t, date+" 07:55:00"), nil, false, day, true)
	if !got.FilledOut || got.Status != "lengkap" || got.CheckOut == nil ||
		got.CheckOut.Format("2006-01-02 15:04") != date+" 17:00" {
		t.Fatalf("fill out = %+v, want check_out %s 17:00", got, date)
	}

	got = evaluateManualLengkapi(date, "FIXED", "P", nil, msTime(t, date+" 17:05:00"), false, day, true)
	if !got.FilledIn || got.Status != "lengkap" || got.CheckIn == nil ||
		got.CheckIn.Format("2006-01-02 15:04") != date+" 08:00" {
		t.Fatalf("fill in = %+v, want check_in %s 08:00", got, date)
	}

	night := &rosterRow{ShiftWorkStart: msNS("22:00:00"), ShiftWorkEnd: msNS("06:00:00"), IsOvernight: true}
	got = evaluateManualLengkapi(date, "SHIFT", "P", msTime(t, date+" 22:05:00"), nil, false, night, true)
	if got.CheckOut == nil || got.CheckOut.Format("2006-01-02 15:04") != "2026-11-02 06:00" {
		t.Fatalf("overnight fill = %+v, want check_out 2026-11-02 06:00", got)
	}

	zero := &rosterRow{ShiftWorkStart: msNS("08:00:00"), ShiftWorkEnd: msNS("00:00:00")}
	got = evaluateManualLengkapi(date, "FIXED", "P", msTime(t, date+" 08:00:00"), nil, false, zero, true)
	if got.FilledOut || got.Status != "" {
		t.Fatalf("00:00:00 fill = %+v, want no fill", got)
	}

	got = evaluateManualLengkapi(date, "FIXED", "P", msTime(t, date+" 20:00:00"), nil, false, day, true)
	if got.FilledOut || got.Status != "" {
		t.Fatalf("incoherent fill = %+v, want no fill", got)
	}
}

func TestManualRawScans(t *testing.T) {
	if !manualRawScans(map[string]any{"all_logs": []any{map[string]any{"raw_log_id": float64(1)}}}) {
		t.Fatal("all_logs must count as raw scans")
	}
	if !manualRawScans(map[string]any{"raw_logs": []any{map[string]any{}}}) {
		t.Fatal("raw_logs must count as raw scans")
	}
	if manualRawScans(map[string]any{"raw_logs": []any{}, "window_logs": []any{}, "all_logs": []any{}}) {
		t.Fatal("empty arrays must not count as raw scans")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/attendance/ -run 'TestEvaluateManualLengkapi|TestManualRawScans' -v`
Expected: FAIL — `undefined: evaluateManualLengkapi`, `undefined: manualRawScans`.

- [ ] **Step 3: Implement the evaluator**

In `internal/modules/attendance/manualsync_lengkapi.go`:

```go
package attendance

import (
	"strings"
	"time"
)

type manualLengkapiPlan struct {
	CheckIn   *time.Time
	CheckOut  *time.Time
	Status    string
	FilledIn  bool
	FilledOut bool
}

// manualRawScans reports whether a stored time_scan_result still carries any
// raw scan. Legacy rows only have all_logs.
func manualRawScans(tsr map[string]any) bool {
	for _, key := range []string{"raw_logs", "window_logs", "all_logs"} {
		if arr, ok := tsr[key].([]any); ok && len(arr) > 0 {
			return true
		}
	}
	return false
}

// evaluateManualLengkapi decides the target status and any schedule-filled
// times for one att_manual_detect row. It is pure: no DB access.
func evaluateManualLengkapi(date, pattern, external string, checkIn, checkOut *time.Time, rawScans bool, roster *rosterRow, fillAbsen bool) manualLengkapiPlan {
	plan := manualLengkapiPlan{CheckIn: checkIn, CheckOut: checkOut}
	p := strings.ToUpper(strings.TrimSpace(pattern))
	ext := strings.ToUpper(strings.TrimSpace(external))

	switch {
	case checkIn != nil && checkOut != nil:
		plan.Status = "lengkap"
	case checkIn == nil && checkOut == nil:
		if rawScans {
			return plan
		}
		if p != "SHIFT" && (ext == "M" || ext == "L") {
			plan.Status = "lengkap"
		}
		if p == "SHIFT" && ext == "L" {
			plan.Status = "lengkap"
		}
	case fillAbsen && roster != nil && checkIn != nil:
		if end := roster.workEnd(); end != nil && *end != "00:00:00" {
			out := parseShiftTime(date, *end)
			if out != nil {
				if roster.IsOvernight || (roster.workStart() != nil && *end <= *roster.workStart()) {
					next := out.AddDate(0, 0, 1)
					out = &next
				}
				if out.After(*checkIn) {
					plan.CheckOut = out
					plan.FilledOut = true
					plan.Status = "lengkap"
				}
			}
		}
	case fillAbsen && roster != nil && checkOut != nil:
		if start := roster.workStart(); start != nil && *start != "00:00:00" {
			in := parseShiftTime(date, *start)
			if in != nil && in.Before(*checkOut) {
				plan.CheckIn = in
				plan.FilledIn = true
				plan.Status = "lengkap"
			}
		}
	}
	return plan
}

func parseShiftTime(date, hour string) *time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+hour, time.Local)
	if err != nil {
		return nil
	}
	return &t
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/modules/attendance/ -run 'TestEvaluateManualLengkapi|TestManualRawScans' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/manualsync_lengkapi.go internal/modules/attendance/manualsync_lengkapi_test.go
git commit -m "feat(attendance): add manual sync lengkapi evaluator"
```

---

### Task 2: Layanan bulk `lengkapiManualSync`

**Files:**
- Modify: `internal/modules/attendance/manualsync_lengkapi.go`
- Test: `internal/modules/attendance/manualsync_lengkapi_integration_test.go`

**Interfaces:**
- Consumes: `evaluateManualLengkapi`, `manualRawScans`, `rostersInRange`, `collapseRostersByEmployeeDate`, `jsonBytesToMap`, `jsonObjectBytes`, `timeOrNil`, `sameOptionalTime`, `nullableTimeValue`, `nullableID`, `updateManualDetect`.
- Produces: `func (h *handler) lengkapiManualSync(start, end string, employeeIDs []int64, fillAbsen bool, uid int64) map[string]int` dengan kunci `lengkap`, `diisi`, `dilewati`, `gagal`.

- [ ] **Step 1: Write the failing integration tests**

Create `internal/modules/attendance/manualsync_lengkapi_integration_test.go`:

```go
package attendance

import (
	"database/sql"
	"fmt"
	"testing"
	"time"
)

func TestLengkapiManualSyncFillsAndSurvivesOverwrite(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LK-%d", nano)
	date := "2099-03-02"

	empID := seedManualSyncEmployee(t, gdb, code)
	patID := seedManualSyncPattern(t, gdb, fmt.Sprintf("IT-MS-LKP-%d", nano), "FIXED")
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-MS-LKS-%d", nano), false, "08:00:00", "17:00:00")
	seedManualSyncRoster(t, gdb, empID, &shiftID, &patID, date, "P", "FIXED", "P", "scheduled")

	if err := gdb.Exec(`INSERT INTO att_raw_logs
		(employee_code, scan_datetime, machine_name, created_at, updated_at)
		VALUES (?, ?, 'IT', NOW(), NOW())`, code, date+" 07:55:00").Error; err != nil {
		t.Fatalf("insert raw log: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code = ?`, code) })

	recID := seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	if err := gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, status = 'draft' WHERE id = ?`,
		date+" 07:55:00", recID).Error; err != nil {
		t.Fatalf("update detect: %v", err)
	}

	stats := h.lengkapiManualSync(date, date, []int64{empID}, true, 0)
	if stats["lengkap"] != 1 || stats["diisi"] != 1 || stats["gagal"] != 0 {
		t.Fatalf("stats = %+v, want lengkap=1 diisi=1 gagal=0", stats)
	}

	var got struct {
		CheckOut sql.NullTime `gorm:"column:check_out"`
		Status   string       `gorm:"column:status"`
		TSR      string       `gorm:"column:time_scan_result"`
	}
	gdb.Raw(`SELECT check_out, status, time_scan_result FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckOut.Valid || got.CheckOut.Time.Format("15:04") != "17:00" || got.Status != "lengkap" {
		t.Fatalf("after lengkapi = %+v, want 17:00/lengkap", got)
	}
	if !containsManualMarker(got.TSR, "manual_out", "17:00") {
		t.Fatalf("time_scan_result missing manual_out: %s", got.TSR)
	}

	h.fetchManualSync(date, date, []int64{empID}, true, 0)
	gdb.Raw(`SELECT check_out, status FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckOut.Valid || got.CheckOut.Time.Format("15:04") != "17:00" || got.Status != "lengkap" {
		t.Fatalf("after overwrite = %+v, want 17:00/lengkap preserved", got)
	}
}

func TestLengkapiManualSyncSkipsLengkapRows(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LSKIP-%d", nano)
	date := "2099-03-03"

	empID := seedManualSyncEmployee(t, gdb, code)
	recID := seedManualDetect(t, gdb, empID, date, nil)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, check_out = ?, status = 'lengkap' WHERE id = ?`,
		date+" 08:00:00", date+" 17:00:00", recID)

	stats := h.lengkapiManualSync(date, date, []int64{empID}, false, 0)
	if stats["lengkap"] != 0 || stats["diisi"] != 0 {
		t.Fatalf("stats = %+v, want no changes", stats)
	}
	var status string
	var checkOut sql.NullTime
	gdb.Raw(`SELECT status, check_out FROM att_manual_detect WHERE id = ?`, recID).Scan(&status, &checkOut)
	if status != "lengkap" || !checkOut.Valid || checkOut.Time.Format("15:04") != "17:00" {
		t.Fatalf("row changed: status=%s out=%v", status, checkOut)
	}
}

func TestLengkapiManualSyncUsesShiftExternalWhenRosterMissing(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LFB-%d", nano)
	date := "2099-03-04"

	empID := seedManualSyncEmployee(t, gdb, code)
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-MS-LFBS-%d", nano), false, "08:00:00", "17:00:00")
	gdb.Exec(`UPDATE sch_shifts SET external_code = 'L' WHERE id = ?`, shiftID)
	seedManualSyncRoster(t, gdb, empID, &shiftID, nil, date, "L", "FIXED", "L", "holiday")
	gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE employee_id = ? AND date = ?`, empID, date)

	seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET work_pattern_type = 'FIXED' WHERE employee_id = ? AND date = ?`, empID, date)

	stats := h.lengkapiManualSync(date, date, []int64{empID}, false, 0)
	if stats["lengkap"] != 1 {
		t.Fatalf("stats = %+v, want lengkap=1 from shift external L", stats)
	}
}

func containsManualMarker(tsr, key, value string) bool {
	m := jsonBytesToMap([]byte(tsr))
	v, _ := m[key].(string)
	return v == value
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestLengkapiManualSync' -v`
Expected: FAIL — `undefined: h.lengkapiManualSync` (or skip without `HRIS_ATT_IT=1`; run against the dev DB when set).

- [ ] **Step 3: Implement `lengkapiManualSync`**

Add to `internal/modules/attendance/manualsync_lengkapi.go`:

```go
// lengkapiManualSync completes every not-yet-lengkap row for the employees in
// the date range. Stats keys: lengkap, diisi, dilewati, gagal.
func (h *handler) lengkapiManualSync(start, end string, employeeIDs []int64, fillAbsen bool, uid int64) map[string]int {
	stats := map[string]int{"lengkap": 0, "diisi": 0, "dilewati": 0, "gagal": 0}
	if len(employeeIDs) == 0 {
		return stats
	}

	rosters := collapseRostersByEmployeeDate(h.rostersInRange(employeeIDs, start, end))
	rosterByKey := map[string]*rosterRow{}
	for i := range rosters {
		rosterByKey[strconv.FormatInt(rosters[i].EmployeeID, 10)+"|"+rosters[i].Date] = &rosters[i]
	}
```

Then load records and stats:

```go
	var records []manualDetectRow
	h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		roster_id, work_pattern_id, work_pattern_type, shift_id, leave_id, check_in, check_out,
		time_scan_result, status, created_by, updated_by
		FROM att_manual_detect WHERE employee_id IN ? AND date >= ? AND date <= ?
		  AND status <> 'lengkap' ORDER BY employee_id, date`, employeeIDs, start, end).Scan(&records)

	shiftExternal := h.shiftExternalCodes(records)
	for _, rec := range records {
		roster := rosterByKey[strconv.FormatInt(rec.EmployeeID, 10)+"|"+rec.Date]
		pattern := strings.ToUpper(strings.TrimSpace(rec.WorkPatternType.String))
		if pattern == "" && roster != nil {
			pattern = roster.pattern()
		}
		external := ""
		if roster != nil {
			external = roster.external()
		}
		if external == "" && rec.ShiftID.Valid {
			external = shiftExternal[rec.ShiftID.Int64]
		}

		tsr := jsonBytesToMap(rec.TimeScanResult)
		plan := evaluateManualLengkapi(rec.Date, pattern, external,
			timeOrNil(rec.CheckIn), timeOrNil(rec.CheckOut), manualRawScans(tsr), roster, fillAbsen)

		sets := map[string]any{"updated_by": nullableID(uid)}
		if !sameOptionalTime(plan.CheckIn, rec.CheckIn) {
			sets["check_in"] = nullableTimeValue(plan.CheckIn)
		}
		if !sameOptionalTime(plan.CheckOut, rec.CheckOut) {
			sets["check_out"] = nullableTimeValue(plan.CheckOut)
		}
		if plan.Status != "" {
			sets["status"] = plan.Status
		}
		if plan.FilledIn {
			tsr["manual_in"] = plan.CheckIn.Format("15:04")
		}
		if plan.FilledOut {
			tsr["manual_out"] = plan.CheckOut.Format("15:04")
		}
		filled := plan.FilledIn || plan.FilledOut
		if filled {
			sets["time_scan_result"] = jsonObjectBytes(tsr)
		}
		if plan.Status == "" && !filled {
			stats["dilewati"]++
			continue
		}
		if err := h.updateManualDetect(rec.ID, sets); err != nil {
			stats["gagal"]++
			continue
		}
		if plan.Status == "lengkap" {
			stats["lengkap"]++
		}
		if filled {
			stats["diisi"]++
		}
	}
	return stats
}

// shiftExternalCodes maps shift_id -> external_code for fallback when the
// roster row is gone.
func (h *handler) shiftExternalCodes(records []manualDetectRow) map[int64]string {
	ids := []int64{}
	for _, rec := range records {
		if rec.ShiftID.Valid {
			ids = append(ids, rec.ShiftID.Int64)
		}
	}
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID           int64          `gorm:"column:id"`
		ExternalCode sql.NullString `gorm:"column:external_code"`
	}
	h.deps.DB.Raw(`SELECT id, external_code FROM sch_shifts WHERE id IN ?`, uniqueInt64(ids)).Scan(&rows)
	for _, row := range rows {
		out[row.ID] = strings.ToUpper(strings.TrimSpace(row.ExternalCode.String))
	}
	return out
}
```

Add imports `database/sql`, `strconv`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestLengkapiManualSync' -v`
Expected: PASS (three tests). Without `HRIS_ATT_IT=1` they skip.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/manualsync_lengkapi.go internal/modules/attendance/manualsync_lengkapi_integration_test.go
git commit -m "feat(attendance): add bulk lengkapi service"
```

---

### Task 3: Endpoint HTTP, route, dan filter group karyawan

**Files:**
- Modify: `internal/modules/attendance/manualsync_lengkapi.go`
- Modify: `internal/modules/attendance/manualsync.go` (helper keanggotaan + filter `group_codes[]`)
- Modify: `internal/modules/attendance/module.go`
- Test: `internal/modules/attendance/manualsync_lengkapi_integration_test.go`

**Interfaces:**
- Consumes: `lengkapiManualSync`, `employeeIDsInPeriodMembership`, `periodBounds`, `periodName`, `employeesByIDs`, `containsID`, `toIntSlice`, `toBool`, `currentUserID`.
- Produces:
  - `func (h *handler) manualSyncLengkapi(w http.ResponseWriter, r *http.Request)`
  - `func (h *handler) manualSyncMissingMembers(periodID int64, employeeIDs []int64, workBaseID int64) string`
  - `manualSyncEmployees` menerima query opsional `group_codes[]`.

- [ ] **Step 1: Write the failing integration tests**

Append to `internal/modules/attendance/manualsync_lengkapi_integration_test.go`:

```go
func TestManualSyncLengkapiRejectsNonMember(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	periodID, wbID, memberID := seedManualSyncScope(t, gdb, nano)
	outsiderID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-OUT-%d", nano))

	body := map[string]any{
		"period_id": periodID, "work_base_id": wbID,
		"start_date": "2099-03-05", "end_date": "2099-03-05",
		"employee_ids": []any{float64(memberID), float64(outsiderID)},
		"lengkapi_absen": false,
	}
	code, _ := postManualSyncLengkapi(t, h, body)
	if code != 422 {
		t.Fatalf("http = %d, want 422", code)
	}
}

func TestManualSyncEmployeesGroupFilter(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	periodID, wbID, memberID := seedManualSyncScope(t, gdb, nano)
	// Anggota kedua di periode/buku yang sama, tetapi bukan anggota group:
	// tanpa filter group endpoint akan mengembalikan dua baris.
	otherID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-GRP-O-%d", nano))
	gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), otherID, periodID, wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, otherID) })

	code := fmt.Sprintf("IT-MS-GRP-%d", nano)
	gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (?, ?, 'PERHITUNGAN', 'IT Group', ?, 1, NOW(), NOW())`,
		randomUUID(), wbID, code)
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, code).Scan(&masterID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_group_masters WHERE id = ?`, masterID) })
	gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), memberID, masterID, wbID)
	// Hapus keanggotaan lebih dulu (t.Cleanup LIFO), baru master.
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_id = ? AND employee_group_master_id = ?`, memberID, masterID)
	})

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf(
		"/api/v1/attendance/manual-sync/employees?period_id=%d&work_base_id=%d&start_date=2099-03-05&end_date=2099-03-05&group_codes[]=%s",
		periodID, wbID, code), nil)
	w := httptest.NewRecorder()
	h.manualSyncEmployees(w, req)
	var resp struct {
		Data []struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if len(resp.Data) != 1 || resp.Data[0].ID != memberID {
		t.Fatalf("group filter rows = %+v, want only %d", resp.Data, memberID)
	}
}

func postManualSyncLengkapi(t *testing.T, h *handler, body map[string]any) (int, string) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/manual-sync/lengkapi", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.manualSyncLengkapi(w, req)
	return w.Code, w.Body.String()
}

// seedManualSyncScope creates a pay period, work base, and one member employee.
func seedManualSyncScope(t *testing.T, gdb *gorm.DB, nano int64) (int64, int64, int64) {
	t.Helper()
	wbCode := fmt.Sprintf("IT-MS-WB-%d", nano)
	gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT WB', 'plant', 1, NOW(), NOW())`, randomUUID(), wbCode)
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID) })

	periodUUID := randomUUID()
	gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (?, 'IT Period', 2099, 3, 'active', '2099-03-01', '2099-03-31', 0, NOW(), NOW())`, periodUUID)
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE uuid = ?`, periodUUID).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	empID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-MEM-%d", nano))
	gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), empID, periodID, wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID) })
	return periodID, wbID, empID
}
```

Gabungkan import yang diperlukan ke blok import file test yang sudah dibuat di Task 2: `bytes`, `encoding/json`, `net/http`, `net/http/httptest`, `gorm.io/gorm`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestManualSyncLengkapiRejectsNonMember|TestManualSyncEmployeesGroupFilter' -v`
Expected: FAIL — `undefined: postManualSyncLengkapi` / `manualSyncLengkapi` / group filter returns all employees.

- [ ] **Step 3: Implement handler, route, membership helper, and group filter**

In `manualsync_lengkapi.go`, add:

```go
func (h *handler) manualSyncLengkapi(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	periodID := int64(toInt(body["period_id"]))
	wb := int64(toInt(body["work_base_id"]))
	startDate := toString(body["start_date"])
	endDate := toString(body["end_date"])
	employeeIDs := toIntSlice(body["employee_ids"])
	fillAbsen := toBool(body["lengkapi_absen"])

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
	if len(employeeIDs) == 0 {
		errors["employee_ids"] = []string{"The employee ids field is required."}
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
	if msg := h.manualSyncMissingMembers(periodID, employeeIDs, wb); msg != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, msg)
		return
	}

	stats := h.lengkapiManualSync(startDate, endDate, employeeIDs, fillAbsen, currentUserID(r))
	msg := sprintf("%d record dilengkapi, %d absen diisi, %d dilewati.",
		stats["lengkap"], stats["diisi"], stats["dilewati"])
	if stats["gagal"] > 0 {
		msg += sprintf(" %d gagal.", stats["gagal"])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": stats["gagal"] == 0, "message": msg, "stats": stats,
	})
}

// manualSyncMissingMembers returns the 422 message for employees outside the
// period membership, or "" when every id is a member.
func (h *handler) manualSyncMissingMembers(periodID int64, employeeIDs []int64, workBaseID int64) string {
	members := h.employeeIDsInPeriodMembership(periodID, workBaseID)
	missing := []int64{}
	for _, id := range employeeIDs {
		if !containsID(members, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	emps := h.employeesByIDs(missing)
	labels := []string{}
	for _, id := range missing {
		if e, ok := emps[id]; ok {
			labels = append(labels, e.Name)
		} else {
			labels = append(labels, "#"+strconv.FormatInt(id, 10))
		}
	}
	sort.Strings(labels)
	listed := strings.Join(labels[:minInt(len(labels), 10)], ", ")
	if len(labels) > 10 {
		listed += sprintf(" dan %d lainnya", len(labels)-10)
	}
	return sprintf("Karyawan berikut bukan anggota Karyawan Periode %s di buku ini: %s.",
		h.periodName(periodID), listed)
}
```

Refactor `manualSyncFetch` to replace its inline membership block with:

```go
	if msg := h.manualSyncMissingMembers(periodID, employeeIDs, wb); msg != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, msg)
		return
	}
```

Pastikan blok import `manualsync_lengkapi.go` memuat `net/http`, `sort`, dan `hris/internal/httpx` untuk handler ini.

In `module.go`, after the push-prepare route:

```go
		r.With(auth.RequirePermission("sync attendances")).Post("/api/v1/attendance/manual-sync/lengkapi", h.manualSyncLengkapi)
```

In `manualSyncEmployees` (`manualsync.go`), after the `search` filter:

```go
	groupCodes := q["group_codes[]"]
	if len(groupCodes) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(groupCodes)), ",")
		where = append(where, `EXISTS (SELECT 1 FROM employee_group_members gm
			JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
			WHERE gm.employee_id = e.id AND gm.deleted_at IS NULL AND g.code IN (`+placeholders+`))`)
		for _, c := range groupCodes {
			args = append(args, c)
		}
	}
```

- [ ] **Step 4: Run tests and the existing fetch test**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestManualSyncLengkapiRejectsNonMember|TestManualSyncEmployeesGroupFilter|TestFetchManualSync' -v`
Expected: PASS. The fetch tests confirm the extracted membership helper did not change messages.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/manualsync_lengkapi.go internal/modules/attendance/manualsync.go internal/modules/attendance/module.go internal/modules/attendance/manualsync_lengkapi_integration_test.go
git commit -m "feat(attendance): expose manual sync lengkapi endpoint"
```

---

### Task 4: Modal Lengkapi dan tombol di halaman Manual Sync

**Files:**
- Create: `web/src/Pages/Admin/Attendance/Components/LengkapiModal.vue`
- Modify: `web/src/Pages/Admin/Attendance/ManualSync.vue`

**Interfaces:**
- Props modal: `show: Boolean`, `periodId: [String, Number]`, `startDate: String`, `endDate: String`, `workBaseId: [String, Number, null]`, `groupCodes: Array`.
- Emits: `close`, `processed` (payload `{ message, stats }`).
- Consumes endpoint: `GET /api/v1/attendance/manual-sync/employees` (dengan `group_codes[]`) dan `POST /api/v1/attendance/manual-sync/lengkapi`.

- [ ] **Step 1: Create `LengkapiModal.vue`**

Structure (mirror `FetchEmployeesModal.vue`):

- `BaseModal` title `"Lengkapi — Pilih Karyawan"`, size `lg`.
- State: `rows`, `selected` (`{}` — default kosong), `search`, `lengkapiAbsen` (`false`), `isLoading`, `isProcessing`, `errorMessage`, `loadSeq`, `searchTimer`.
- `buildQuery()`: `period_id`, `work_base_id`, `start_date`, `end_date`, `search`, dan `group_codes[]` untuk tiap kode di `props.groupCodes`.
- `load({ resetSelection } = {})`: `GET /api/v1/attendance/manual-sync/employees?…`; abaikan respons lama lewat `loadSeq`; `resetSelection` selalu mengosongkan pilihan (jangan pilih semua).
- `toggle(id)`, `toggleAllVisible()` (hanya baris yang tampil), `selectedCount` computed.
- `process()`: kumpulkan id terpilih; `POST /api/v1/attendance/manual-sync/lengkapi` dengan `{ period_id, work_base_id, start_date, end_date, employee_ids, lengkapi_absen }`; bila `res.success === false` tampilkan `res.message` di dalam modal; selain itu `emit('processed', { message: res.message, stats: res.stats })` lalu `emit('close')`.
- `watch(() => props.show)`: saat buka reset state + `load()`; saat tutup `loadSeq++`.
- `watch(search)`: debounce 300 ms lalu `load()`.
- Footer: **Batal** dan **Proses Lengkapi** (`:loading="isProcessing"`, disabled bila `selectedCount === 0 || isLoading`).
- Checkbox **Lengkapi Absen** dengan `v-model="lengkapiAbsen"`.
- Tampilkan `roster_days` per karyawan seperti Fetch modal.

- [ ] **Step 2: Wire the component into `ManualSync.vue`**

Tambahkan import dan state berikut. Letakkan `lengkapiGroupCodes` setelah
`activeViewTab` (dekat `viewTabItems`), karena ia membaca keduanya:

```js
import LengkapiModal from './Components/LengkapiModal.vue'
...
const isLengkapiOpen = ref(false)

// Tab tampilan hanya men-scope modal bila pitanya memang tampil.
const lengkapiGroupCodes = computed(() =>
  hasLoaded.value && viewTabItems.value.length > 0
    ? (activeViewTab.value?.codes || [])
    : [],
)

async function openLengkapiModal() {
  if (!selectedPeriod.value) return
  if (!startDate.value || !endDate.value) {
    await showBanner({ success: false, message: 'Pilih rentang tanggal terlebih dahulu.' })
    return
  }
  if (!activeWorkBaseId.value) {
    await showBanner({ success: false, message: 'Pilih work base terlebih dahulu.' })
    return
  }
  if (!(await confirmDiscardUnsaved('Lengkapi'))) return
  isLengkapiOpen.value = true
}

async function onLengkapiProcessed(payload) {
  isLengkapiOpen.value = false
  if (hasLoaded.value) {
    const loaded = await loadDataInternal(currentPage.value)
    if (!loaded) return
  }
  await showBanner({ success: true, message: payload.message })
}
```

Add a toolbar button after **Fetch Data**:

```html
<BaseButton variant="secondary" :disabled="!selectedPeriod || !activeWorkBaseId || !canSync" @click="openLengkapiModal">
  <template #icon-left>
    <i class="bx bx-check-double text-base"></i>
  </template>
  Lengkapi
</BaseButton>
```

Add the modal next to `FetchEmployeesModal`:

```html
<LengkapiModal
  :show="isLengkapiOpen"
  :period-id="selectedPeriod"
  :start-date="startDate"
  :end-date="endDate"
  :work-base-id="activeWorkBaseId"
  :group-codes="lengkapiGroupCodes"
  @close="isLengkapiOpen = false"
  @processed="onLengkapiProcessed"
/>
```

- [ ] **Step 3: Build the frontend**

Run: `cd web && npm run build`
Expected: build sukses tanpa error.

- [ ] **Step 4: Commit**

```bash
git add web/src/Pages/Admin/Attendance/Components/LengkapiModal.vue web/src/Pages/Admin/Attendance/ManualSync.vue
git commit -m "feat(web): add manual sync lengkapi modal"
```

---

### Task 5: Verifikasi menyeluruh

**Files:** Tidak ada perubahan kode.

- [ ] **Step 1: Backend build, vet, and unit tests**

Run:
```bash
go build ./...
go vet ./...
go test ./internal/modules/attendance/
```
Expected: semua lolos (integration tests skip tanpa `HRIS_ATT_IT=1`).

- [ ] **Step 2: Integration tests against the dev DB**

Run:
```bash
HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestLengkapiManualSync|TestManualSyncLengkapi|TestManualSyncEmployeesGroupFilter|TestFetchManualSync|TestManualSyncSave' -v
```
Expected: PASS.

- [ ] **Step 3: Frontend build**

Run: `cd web && npm run build`
Expected: sukses.

- [ ] **Step 4: Commit any fixes**

```bash
git add -A
git commit -m "chore: verify manual sync lengkapi"
```
(Hanya bila ada perbaikan; bila tidak ada perubahan, lewati commit ini.)
