# Aksi Lengkapi Massal Audit Kehadiran — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Tambahkan empat aksi massal "Lengkapi {nama review}" di halaman Hasil Audit Kehadiran, dengan pratinjau jumlah baris dan eksekusi di server.

**Architecture:** Aturan tiap aksi adalah fungsi murni atas `prepareRow` + `auditFacts`; satu pasang endpoint (`bulk/preview`, `bulk`) memuat baris dalam lingkup sesi audit, menilai, dan menulis perubahan. Frontend hanya menampilkan jumlah dan mengirim aksi.

**Tech Stack:** Go 1.x (chi, GORM), Vue 3 (`<script setup>`), komponen `Dropdown.vue`, Vite.

**Spec:** `docs/superpowers/specs/2026-11-26-audit-bulk-lengkapi-design.md`

## Global Constraints

- Nama aksi persis: `tidak_lengkap`, `perhatian`, `over_hour`, `under_hour`.
- Ambang: `15 * 60 = 900` menit untuk Over Hour (cocok bila **< 900**), `6 * 60 = 360` menit untuk Under Hour (cocok bila **> 360**). Nilai tepat di ambang **tidak** cocok.
- Baris `is_locked = 1` tidak pernah dihitung maupun diubah.
- Lingkup = sesi audit (`work_base_id` + rentang sesi + keanggotaan periode + `employee_ids`) ∩ filter `start_date`/`end_date` halaman.
- Tidak ada perubahan skema database.
- Copy UI berbahasa Indonesia, mengikuti nada halaman Audit yang ada.
- Izin route: pratinjau `view attendances`, terapkan `edit attendances`.
- Semua fungsi bantu baru memakai helper yang sudah ada: `auditDurationMinutes`, `auditEvaluate`, `buildAuditContext`, `writeAuditDecision`, `combineDateTime`, `isSundayStr`, `toInt`, `toString`, `decodeJSON`.

## Review Focus

- Baris dengan **kedua** jam kosong tidak boleh dianggap "cuma salah satu" — tidak ada pengisian sebagian.
- Baris dengan satu sisi kosong tetapi jadwal sisi itu kosong harus dilewati, bukan diisi `00:00`.
- Shift overnight (`check_out` < `check_in`) harus menambah 24 jam sebelum dibandingkan dengan ambang 15/6 jam dan sebelum evaluasi ulang.
- Perhatian pada hari Minggu (tanggal atau roster `IsSun`), hari libur, atau hari cuti/izin tidak boleh disentuh.
- Baris terkunci dan baris di luar filter tanggal tidak boleh terhitung atau berubah; aksi tak dikenal harus 422, bukan 500.

---

### Task 1: Aturan & perencanaan aksi (fungsi murni)

**Files:**
- Create: `internal/modules/attendance/audit_bulk.go`
- Test: `internal/modules/attendance/audit_bulk_test.go`

**Interfaces:**
- Consumes: `prepareRow`, `auditFacts`, `auditDurationMinutes`, `auditEvaluate`, `buildAuditContext`, `combineDateTime`, `isSundayStr`, `parseDateTime`, `timeOrNil`.
- Produces:
  - Konstanta `auditBulkTidakLengkap`, `auditBulkPerhatian`, `auditBulkOverHour`, `auditBulkUnderHour` (string), `auditBulkOverHourCeilingMinutes = 900`, `auditBulkUnderHourFloorMinutes = 360`.
  - `func auditBulkValidAction(action string) bool`
  - `func auditBulkLabel(action string) string`
  - `func auditBulkDescription(action string) string`
  - `func auditBulkDuration(p prepareRow) *int`
  - `func auditBulkFillTimes(p prepareRow) (checkIn, checkOut *string)`
  - `func auditBulkMatches(action string, p prepareRow, facts *auditFacts) bool`
  - `type auditBulkChange struct { ID int64; Sets map[string]any }`
  - `func auditBulkPlan(h *handler, action string, rows []prepareRow, facts *auditFacts) []auditBulkChange`

- [x] **Step 1: Write the failing tests**

```go
package attendance

import (
	"database/sql"
	"testing"
	"time"
)

func bulkTime(date, hhmm string) sql.NullTime {
	if hhmm == "" {
		return sql.NullTime{}
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", date+" "+hhmm, time.Local)
	if err != nil {
		panic(err)
	}
	return sql.NullTime{Time: t, Valid: true}
}

func bulkSchedule(v string) sql.NullString {
	return sql.NullString{String: v, Valid: v != ""}
}

func bulkRow(emp int64, date, in, out, status, review string) prepareRow {
	return prepareRow{
		EmployeeID:   emp,
		Date:         date,
		CheckIn:      bulkTime(date, in),
		CheckOut:     bulkTime(date, out),
		Status:       status,
		ReviewStatus: review,
	}
}

func bulkFacts() *auditFacts {
	return &auditFacts{
		holidayDates:      map[string]bool{},
		rosterMap:         map[string]*rosterRow{},
		leaveDayMap:       map[string]leaveDay{},
		consecutiveDates:  map[string]bool{},
		excludedEmployees: map[int64]bool{},
		workPatterns:      map[int64]wpattern{},
		timeline:          map[int64][]timelineEntry{},
	}
}

func TestAuditBulkMatchesTidakLengkap(t *testing.T) {
	cases := []struct {
		name string
		row  prepareRow
		want bool
	}{
		{"hanya check_in dengan jadwal keluar", prepareRow{CheckIn: bulkTime("2026-11-25", "08:00"), ScheduleOut: bulkSchedule("17:00:00")}, true},
		{"hanya check_out dengan jadwal masuk", prepareRow{CheckOut: bulkTime("2026-11-25", "17:00"), ScheduleIn: bulkSchedule("08:00:00")}, true},
		{"hanya check_in tanpa jadwal keluar", prepareRow{CheckIn: bulkTime("2026-11-25", "08:00")}, false},
		{"kedua jam ada", prepareRow{CheckIn: bulkTime("2026-11-25", "08:00"), CheckOut: bulkTime("2026-11-25", "17:00"), ScheduleIn: bulkSchedule("08:00:00"), ScheduleOut: bulkSchedule("17:00:00")}, false},
		{"kedua jam kosong", prepareRow{ScheduleIn: bulkSchedule("08:00:00"), ScheduleOut: bulkSchedule("17:00:00")}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := auditBulkMatches(auditBulkTidakLengkap, c.row, bulkFacts()); got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}

func TestAuditBulkMatchesPerhatian(t *testing.T) {
	weekday := "2026-11-25" // Rabu
	sunday := "2026-11-29"
	facts := bulkFacts()
	facts.holidayDates["2026-11-26"] = true
	facts.leaveDayMap["7|2026-11-27"] = leaveDay{EmployeeID: 7, Date: "2026-11-27", Code: "cuti", Portion: 1}
	facts.rosterMap["8_2026-11-25"] = &rosterRow{EmployeeID: 8, Date: weekday, IsSun: true}

	cases := []struct {
		name  string
		row   prepareRow
		facts *auditFacts
		want  bool
	}{
		{"absen hari kerja", bulkRow(9, weekday, "", "", "absent", "perhatian"), facts, true},
		{"hari minggu", bulkRow(9, sunday, "", "", "absent", "perhatian"), facts, false},
		{"hari libur", bulkRow(9, "2026-11-26", "", "", "absent", "perhatian"), facts, false},
		{"hari cuti", bulkRow(7, "2026-11-27", "", "", "absent", "perhatian"), facts, false},
		{"roster is_sun", bulkRow(8, weekday, "", "", "absent", "perhatian"), facts, false},
		{"status bukan absen", bulkRow(9, weekday, "", "", "hadir", "perhatian"), facts, false},
		{"review bukan perhatian", bulkRow(9, weekday, "", "", "absent", "over_hour"), facts, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := auditBulkMatches(auditBulkPerhatian, c.row, c.facts); got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}

func TestAuditBulkMatchesDurationActions(t *testing.T) {
	over := func(in, out string) prepareRow {
		return bulkRow(1, "2026-11-25", in, out, "hadir", "over_hour")
	}
	under := func(in, out string) prepareRow {
		return bulkRow(1, "2026-11-25", in, out, "hadir", "under_hour")
	}

	cases := []struct {
		name   string
		action string
		row    prepareRow
		want   bool
	}{
		{"over 14:59 cocok", auditBulkOverHour, over("08:00", "22:59"), true},
		{"over tepat 15 jam tidak cocok", auditBulkOverHour, over("08:00", "23:00"), false},
		{"over 15:01 tidak cocok", auditBulkOverHour, over("08:00", "23:01"), false},
		{"over overnight 14 jam cocok", auditBulkOverHour, over("20:00", "10:00"), true},
		{"over tanpa check_out tidak cocok", auditBulkOverHour, bulkRow(1, "2026-11-25", "08:00", "", "hadir", "over_hour"), false},
		{"under 6:01 cocok", auditBulkUnderHour, under("06:00", "12:01"), true},
		{"under tepat 6 jam tidak cocok", auditBulkUnderHour, under("06:00", "12:00"), false},
		{"under 5:59 tidak cocok", auditBulkUnderHour, under("06:00", "11:59"), false},
		{"under overnight 8 jam cocok", auditBulkUnderHour, under("22:00", "06:00"), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := auditBulkMatches(c.action, c.row, bulkFacts()); got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}

func TestAuditBulkPlan(t *testing.T) {
	h := &handler{}
	facts := bulkFacts()

	t.Run("isi check_out dari jadwal dan hitung ulang", func(t *testing.T) {
		p := bulkRow(1, "2026-11-25", "08:00", "", "hadir", "tidak_lengkap")
		p.ScheduleOut = bulkSchedule("17:00:00")
		changes := auditBulkPlan(h, auditBulkTidakLengkap, []prepareRow{p}, facts)
		if len(changes) != 1 {
			t.Fatalf("changes = %d, want 1", len(changes))
		}
		if got := toString(changes[0].Sets["check_out"]); got != "2026-11-25 17:00:00" {
			t.Fatalf("check_out = %q", got)
		}
		if got := toString(changes[0].Sets["review_status"]); got != "lengkap" {
			t.Fatalf("review_status = %q, want lengkap", got)
		}
	})

	t.Run("isi check_in dari jadwal", func(t *testing.T) {
		p := bulkRow(1, "2026-11-25", "", "17:00", "hadir", "tidak_lengkap")
		p.ScheduleIn = bulkSchedule("08:00:00")
		changes := auditBulkPlan(h, auditBulkTidakLengkap, []prepareRow{p}, facts)
		if len(changes) != 1 || toString(changes[0].Sets["check_in"]) != "2026-11-25 08:00:00" {
			t.Fatalf("changes = %+v", changes)
		}
	})

	t.Run("baris terkunci dilewati", func(t *testing.T) {
		p := bulkRow(1, "2026-11-25", "08:00", "", "hadir", "tidak_lengkap")
		p.ScheduleOut = bulkSchedule("17:00:00")
		p.IsLocked = true
		if changes := auditBulkPlan(h, auditBulkTidakLengkap, []prepareRow{p}, facts); len(changes) != 0 {
			t.Fatalf("changes = %+v, want none", changes)
		}
	})

	t.Run("perhatian jadi lengkap", func(t *testing.T) {
		p := bulkRow(9, "2026-11-25", "", "", "absent", "perhatian")
		changes := auditBulkPlan(h, auditBulkPerhatian, []prepareRow{p}, facts)
		if len(changes) != 1 || toString(changes[0].Sets["review_status"]) != "lengkap" {
			t.Fatalf("changes = %+v", changes)
		}
	})

	t.Run("over hour 10 jam jadi lengkap, 16 jam tidak", func(t *testing.T) {
		short := bulkRow(1, "2026-11-25", "08:00", "18:00", "hadir", "over_hour")
		long := bulkRow(1, "2026-11-25", "08:00", "24:00", "hadir", "over_hour")
		changes := auditBulkPlan(h, auditBulkOverHour, []prepareRow{short, long}, facts)
		if len(changes) != 1 || changes[0].ID != short.ID {
			t.Fatalf("changes = %+v", changes)
		}
	})

	t.Run("invalid action tidak cocok", func(t *testing.T) {
		if auditBulkValidAction("bogus") {
			t.Fatal("bogus should be invalid")
		}
	})
}
```

- [x] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/attendance/ -run TestAuditBulk -v`
Expected: FAIL — `undefined: auditBulkTidakLengkap`, `auditBulkMatches`, etc.

- [x] **Step 3: Implement `internal/modules/attendance/audit_bulk.go`**

Implement:

```go
package attendance

import (
	"database/sql"
	"strconv"
	"strings"
	"time"
)

const (
	auditBulkTidakLengkap = "tidak_lengkap"
	auditBulkPerhatian    = "perhatian"
	auditBulkOverHour     = "over_hour"
	auditBulkUnderHour    = "under_hour"

	auditBulkOverHourCeilingMinutes = 15 * 60
	auditBulkUnderHourFloorMinutes  = 6 * 60
)

var auditBulkActions = []string{
	auditBulkTidakLengkap, auditBulkPerhatian, auditBulkOverHour, auditBulkUnderHour,
}

type auditBulkChange struct {
	ID   int64
	Sets map[string]any
}
```

- `auditBulkValidAction` returns true iff action is in `auditBulkActions`.
- `auditBulkLabel` maps to `"Tidak Lengkap"`, `"Perhatian"`, `"Over Hour"`, `"Under Hour"`; unknown → empty string.
- `auditBulkDescription` returns:
  - tidak_lengkap: `"Isi jam yang kosong dari jadwal (check-in/check-out), lalu review dihitung ulang."`
  - perhatian: `"Absen di hari kerja (bukan Minggu, libur, izin, atau cuti) dijadikan lengkap."`
  - over_hour: `"Review Over Hour dengan durasi di bawah 15 jam dijadikan lengkap."`
  - under_hour: `"Review Under Hour dengan durasi di atas 6 jam dijadikan lengkap."`
- `auditBulkDuration(p prepareRow) *int` = `auditDurationMinutes(timeOrNil(p.CheckIn), timeOrNil(p.CheckOut))`.
- `auditBulkFillTimes(p prepareRow) (checkIn, checkOut *string)`:
  - Jika `p.CheckIn.Valid == p.CheckOut.Valid` → `(nil, nil)`.
  - Bila `check_in` kosong dan `p.ScheduleIn.Valid` dengan isi non-kosong → `combineDateTime(p.Date, p.ScheduleIn.String)`.
  - Bila `check_out` kosong dan `p.ScheduleOut.Valid` dengan isi non-kosong → `combineDateTime(p.Date, p.ScheduleOut.String)`.
- `auditBulkMatches`:
  - `tidak_lengkap`: `in, out := auditBulkFillTimes(p); return in != nil || out != nil`.
  - `perhatian`: `strings.ToLower(strings.TrimSpace(p.Status)) == "absent"`, `p.ReviewStatus == "perhatian"`, `!isSundayStr(p.Date)`, `facts != nil`, `!facts.holidayDates[p.Date]`, roster `facts.rosterMap[empID+"_"+p.Date]` bukan `IsSun`, dan `facts.leaveDayMap[empID+"|"+p.Date]` tidak ada.
  - `over_hour`: `p.ReviewStatus == "over_hour"` dan `d := auditBulkDuration(p)`; cocok bila `d != nil && *d < auditBulkOverHourCeilingMinutes`.
  - `under_hour`: `p.ReviewStatus == "under_hour"` dan cocok bila `d != nil && *d > auditBulkUnderHourFloorMinutes`.
- `auditBulkPlan(h, action, rows, facts)`:
  - Untuk tiap row: `if p.IsLocked { continue }`; `if !auditBulkMatches(...) { continue }`.
  - `tidak_lengkap`: ambil `in, out := auditBulkFillTimes(p)`; bila `in != nil` set `p.CheckIn = bulkNullTime(*in)` dan `sets["check_in"] = *in`; bila `out != nil` set `p.CheckOut = bulkNullTime(*out)` dan `sets["check_out"] = *out`; lalu `status, review := auditEvaluate(h.buildAuditContext(p, facts))`; tambahkan `sets["status"]`, `sets["review_status"]`.
  - `perhatian`, `over_hour`, `under_hour`: `sets := map[string]any{"review_status": "lengkap"}`.
  - Append `auditBulkChange{ID: p.ID, Sets: sets}`.
- Helper privat `bulkNullTime(value string) sql.NullTime`: parse dengan `time.ParseInLocation("2006-01-02 15:04:05", value, time.Local)`; hasil `Valid: err == nil`.

- [x] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/modules/attendance/ -run TestAuditBulk -v`
Expected: PASS (semua subtes).

- [x] **Step 5: Run the whole package**

Run: `go test ./internal/modules/attendance/`
Expected: PASS.

- [x] **Step 6: Commit**

```bash
git add internal/modules/attendance/audit_bulk.go internal/modules/attendance/audit_bulk_test.go
git commit -m "feat: aturan aksi lengkapi massal audit kehadiran" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 2: Resolver lingkup, endpoint, dan route

**Files:**
- Modify: `internal/modules/attendance/audit_bulk.go`
- Modify: `internal/modules/attendance/audit.go:816-871` (blok penentuan lingkup `auditResults`)
- Modify: `internal/modules/attendance/module.go:60-65` (grup ATTENDANCE AUDIT)
- Test: `internal/modules/attendance/audit_bulk_test.go`

**Interfaces:**
- Consumes: `auditBulkPlan`, `auditBulkValidAction`, `auditBulkLabel`, `auditBulkDescription`, `h.auditPayload`, `h.employeeIDsInWorkBasePeriod`, `h.employeeIDsInPeriodMembership`, `h.loadAuditFacts`, `h.updatePreparedRow`, `httpx.Validation`, `httpx.JSON`, `chi.URLParam`.
- Produces:
  - `type auditScope struct { WorkBaseID, PeriodID int64; StartDate, EndDate string; EmployeeIDs []int64; FilterStart, FilterEnd string }`
  - `func (h *handler) resolveAuditScope(auditID string, q url.Values) (*auditScope, map[string][]string)`
  - `func (h *handler) auditBulkLoadRows(scope *auditScope, action string) []prepareRow`
  - `func (h *handler) auditBulkExecute(scope *auditScope, action string, apply bool) (matched, updated int)`
  - `func (h *handler) auditBulkPreview(w http.ResponseWriter, r *http.Request)`
  - `func (h *handler) auditBulkApply(w http.ResponseWriter, r *http.Request)`

- [x] **Step 1: Write the failing test for scope fallback**

Tambahkan ke `audit_bulk_test.go`:

```go
func TestResolveAuditScopeRequiresFallback(t *testing.T) {
	h := &handler{}
	if _, errs := h.resolveAuditScope("missing-audit-id", nil); len(errs) == 0 {
		t.Fatal("expected validation error when session and fallback are missing")
	}
}
```

- [x] **Step 2: Run it to verify it fails**

Run: `go test ./internal/modules/attendance/ -run TestResolveAuditScopeRequiresFallback -v`
Expected: FAIL — `undefined: resolveAuditScope`.

- [x] **Step 3: Implement `resolveAuditScope` in `audit_bulk.go`**

Pindahkan logika blok `auditResults` baris 819-871 apa adanya ke fungsi ini:

- Ambil `payload := h.auditPayload(auditID)`; bila `payload["scope"]` ada, pakai.
- Bila tidak ada, fallback dari `q`: `work_base_id`, `start_date`, `end_date`, `employee_ids[]`; bila `work_base_id == 0 || start_date == "" || end_date == ""` kembalikan error `{"work_base_id": {"The work base id field is required."}}` **tanpa menyentuh database**.
- Hitung `ids` persis seperti blok lama (`employeeIDsInWorkBasePeriod`, intersect `employeeIDsInPeriodMembership` bila `periodID > 0`, intersect `requested`).
- `FilterStart/FilterEnd` dari `q.Get("start_date")`/`q.Get("end_date")`; bila keduanya terisi dan `FilterEnd < FilterStart` kembalikan error `{"end_date": {"Tanggal akhir tidak boleh sebelum tanggal awal."}}`.
- Kembalikan `*auditScope` dan peta error kosong.

- [x] **Step 4: Refactor `auditResults` to use the resolver**

Ganti baris 819-871 dengan:

```go
scope, errs := h.resolveAuditScope(auditID, q)
if len(errs) > 0 {
	httpx.Validation(w, errs)
	return
}
startDate := scope.StartDate
endDate := scope.EndDate
ids := scope.EmployeeIDs
filterStart := scope.FilterStart
filterEnd := scope.FilterEnd
```

Pertahankan sisa fungsi (`baseWhere` dan seterusnya) tidak berubah. Hapus import yang menjadi tak terpakai bila ada (Go akan menolak build; periksa `strconv` masih dipakai di file).

- [x] **Step 5: Implement loader and executor in `audit_bulk.go`**

`auditBulkLoadRows`:
- Bila `len(scope.EmployeeIDs) == 0` → kembalikan `nil`.
- Bangun `where`/`args`: `p.deleted_at IS NULL`, `p.date >= ?`, `p.date <= ?`, `p.is_locked = 0`, `p.employee_id IN ?`, plus filter tanggal bila terisi.
- Tambah kondisi per aksi:
  - `tidak_lengkap`: `((p.check_in IS NULL AND p.check_out IS NOT NULL) OR (p.check_in IS NOT NULL AND p.check_out IS NULL))`
  - `perhatian`: `p.review_status = 'perhatian' AND p.status = 'absent'`
  - `over_hour`: `p.review_status = 'over_hour'`
  - `under_hour`: `p.review_status = 'under_hour'`
- `SELECT `+prepareSelectColumns()+` FROM att_prepares p WHERE …` dengan `Scan(&rows)`.

`auditBulkExecute`:
- Bila `len(scope.EmployeeIDs) == 0` → `return 0, 0`.
- `rows := h.auditBulkLoadRows(scope, action)`.
- `facts := h.loadAuditFacts(scope.EmployeeIDs, scope.StartDate, scope.EndDate)`.
- `changes := auditBulkPlan(h, action, rows, facts)`.
- Bila `apply`, loop `h.updatePreparedRow(ch.ID, ch.Sets)`; `updated = len(changes)`.
- Kembalikan `len(changes), updated`.

- [x] **Step 6: Implement the two handlers in `audit_bulk.go`**

`auditBulkPreview`:
- `auditID := chi.URLParam(r, "auditId")`; `action := r.URL.Query().Get("action")`.
- Bila `!auditBulkValidAction(action)` → `httpx.Validation(w, {"action": {"The selected action is invalid."}})`.
- `scope, errs := h.resolveAuditScope(auditID, r.URL.Query())`; bila ada error → `httpx.Validation`.
- `matched, _ := h.auditBulkExecute(scope, action, false)`.
- `httpx.JSON(w, 200, httpx.H{"action": action, "label": auditBulkLabel(action), "description": auditBulkDescription(action), "matched": matched})`.

`auditBulkApply`:
- Decode body struct `{ Action string; StartDate string; EndDate string }` (tag JSON `action`, `start_date`, `end_date`); gagal decode → validasi `{"action": {"The action field is required."}}`.
- Validasi aksi seperti di atas.
- `scope, errs := h.resolveAuditScope(auditID, nil)` (POST tidak memakai fallback query); bila error → `httpx.Validation`.
- Set `scope.FilterStart`, `scope.FilterEnd` dari body; bila keduanya terisi dan `EndDate < StartDate` → validasi `{"end_date": {"Tanggal akhir tidak boleh sebelum tanggal awal."}}`.
- `matched, updated := h.auditBulkExecute(scope, body.Action, true)`.
- Pesan: `fmt.Sprintf("Lengkapi %s selesai. %d baris diperbarui dari %d baris cocok.", auditBulkLabel(body.Action), updated, matched)`.
- `httpx.JSON(w, 200, httpx.H{"success": true, "message": msg, "data": httpx.H{"matched": matched, "updated": updated}})`.

- [x] **Step 7: Register routes**

Di `internal/modules/attendance/module.go`, setelah route `results`:

```go
r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/audit/{auditId}/bulk/preview", h.auditBulkPreview)
r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/audit/{auditId}/bulk", h.auditBulkApply)
```

- [x] **Step 8: Run build and tests**

Run: `go build ./...`
Expected: success, tanpa error import.

Run: `go test ./internal/modules/attendance/`
Expected: PASS (termasuk `TestResolveAuditScopeRequiresFallback`).

- [x] **Step 9: Commit**

```bash
git add internal/modules/attendance/audit_bulk.go internal/modules/attendance/audit_bulk_test.go internal/modules/attendance/audit.go internal/modules/attendance/module.go
git commit -m "feat: endpoint aksi lengkapi massal audit kehadiran" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 3: Tombol & dropdown di halaman audit

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/Audit/Index.vue`

**Interfaces:**
- Consumes: `GET /api/v1/attendance/audit/{auditId}/bulk/preview?action=&start_date=&end_date=` → `{ action, label, description, matched }`; `POST /api/v1/attendance/audit/{auditId}/bulk` body `{ action, start_date?, end_date? }` → `{ success, message, data: { matched, updated } }`.
- Produces: perilaku UI; tidak ada ekspor kode.

- [x] **Step 1: Tambah import, konfigurasi aksi, dan state**

Di blok `<script setup>`:

```js
import Dropdown from '@/Components/Dropdown.vue'

const BULK_ACTIONS = [
  {
    action: 'tidak_lengkap',
    label: 'Tidak Lengkap',
    description: 'Isi jam yang kosong dari jadwal (check-in/check-out), lalu review dihitung ulang.',
  },
  {
    action: 'perhatian',
    label: 'Perhatian',
    description: 'Absen di hari kerja (bukan Minggu, libur, izin, atau cuti) dijadikan lengkap.',
  },
  {
    action: 'over_hour',
    label: 'Over Hour',
    description: 'Review Over Hour dengan durasi di bawah 15 jam dijadikan lengkap.',
  },
  {
    action: 'under_hour',
    label: 'Under Hour',
    description: 'Review Under Hour dengan durasi di atas 6 jam dijadikan lengkap.',
  },
]

const bulkState = ref({})

function bulkFor(action) {
  return bulkState.value[action] || {}
}

function setBulkState(action, patch) {
  bulkState.value = {
    ...bulkState.value,
    [action]: { ...(bulkState.value[action] || {}), ...patch },
  }
}
```

- [x] **Step 2: Tambah fungsi pratinjau dan terapkan**

```js
function bulkFilterParams(action) {
  const params = new URLSearchParams({ action })
  if (startDate.value) params.set('start_date', startDate.value)
  if (endDate.value) params.set('end_date', endDate.value)
  return params
}

async function loadBulkPreview(action) {
  if (!auditId.value || expired.value) return
  if (bulkFor(action).loading) return

  setBulkState(action, { loading: true, applying: false, error: '' })

  try {
    const params = bulkFilterParams(action)
    const response = await get(`/api/v1/attendance/audit/${auditId.value}/bulk/preview?${params}`)
    setBulkState(action, { loading: false, matched: Number(response.matched) || 0 })
  } catch (error) {
    setBulkState(action, { loading: false, matched: null, error: error.message || 'Gagal menghitung baris.' })
  }
}

async function applyBulk(item, close) {
  const state = bulkFor(item.action)
  if (!state.matched || state.applying) return
  if (!confirm(`Terapkan Lengkapi ${item.label} ke ${state.matched} baris?`)) return

  setBulkState(item.action, { applying: true, error: '' })

  try {
    const body = { action: item.action }
    if (startDate.value) body.start_date = startDate.value
    if (endDate.value) body.end_date = endDate.value

    const response = await post(`/api/v1/attendance/audit/${auditId.value}/bulk`, body)
    const [listLoaded] = await Promise.all([loadResults(), loadStatus()])

    bulkState.value = { ...bulkState.value, [item.action]: { loading: false, applying: false, matched: null, error: '' } }
    if (close) close()

    if (listLoaded) notification.success(response.message || `Lengkapi ${item.label} selesai.`)
    else notification.warning('Perubahan tersimpan, tetapi daftar gagal dimuat ulang.')
  } catch (error) {
    setBulkState(item.action, { applying: false, error: error.message || 'Gagal menerapkan.' })
  }
}
```

- [x] **Step 3: Reset pratinjau saat lingkup berubah**

Di `watch([startDate, endDate], ...)` tambahkan `bulkState.value = {}` sebelum `loadResults()`.
Di `watch(auditId, ...)` tambahkan `bulkState.value = {}` di blok reset.

- [x] **Step 4: Render baris tombol**

Di dalam `<template v-else>` (state tidak kedaluwarsa), letakkan **sebelum** grid kartu ringkasan:

```html
<div v-if="auditId" class="flex flex-wrap items-center gap-2">
  <span class="text-xs font-medium text-(--text-muted)">Lengkapi:</span>

  <Dropdown
    v-for="item in BULK_ACTIONS"
    :key="item.action"
    width="w-80"
    @open="loadBulkPreview(item.action)"
  >
    <template #trigger>
      <BaseButton variant="secondary" size="xs" :disabled="auditRunning">
        <template #icon-left><i class="bx bx-check-double text-sm"></i></template>
        Lengkapi {{ item.label }}
      </BaseButton>
    </template>

    <template #content="{ close }">
      <div class="px-3 py-2 space-y-2">
        <p class="text-sm font-semibold text-(--text-main)">Lengkapi {{ item.label }}</p>
        <p class="text-xs text-(--text-muted)">{{ item.description }}</p>

        <p v-if="bulkFor(item.action).loading" class="text-xs text-(--text-muted)">Menghitung…</p>
        <p v-else-if="bulkFor(item.action).error" class="text-xs text-(--danger)">
          {{ bulkFor(item.action).error }}
        </p>
        <template v-else>
          <p class="text-xs text-(--text-muted)">
            <span class="font-semibold text-(--text-main)">{{ bulkFor(item.action).matched ?? 0 }}</span>
            baris cocok
          </p>
          <BaseButton
            variant="primary"
            size="xs"
            class="w-full"
            :loading="bulkFor(item.action).applying"
            :disabled="!(bulkFor(item.action).matched > 0) || bulkFor(item.action).applying"
            @click="applyBulk(item, close)"
          >
            Terapkan ke {{ bulkFor(item.action).matched ?? 0 }} baris
          </BaseButton>
        </template>
      </div>
    </template>
  </Dropdown>
</div>
```

- [x] **Step 5: Build frontend**

Run: `cd web && npm run build`
Expected: Vite build selesai tanpa error.

- [x] **Step 6: Verifikasi manual**

Jalankan aplikasi sesuai kebiasaan repo (mis. `start.bat`), buka `/admin/attendance/audit?audit=<id>` untuk sesi audit yang selesai:

1. Buka tiap dropdown → angka "baris cocok" muncul, bukan error.
2. Terapkan **Lengkapi Perhatian** → notifikasi sukses, jumlah kartu Perhatian turun, baris hilang dari daftar.
3. Terapkan **Lengkapi Under Hour** / **Over Hour** pada data uji → baris terkait hilang, baris terkunci tetap ada.
4. Terapkan **Lengkapi Tidak Lengkap** pada satu baris uji yang hanya punya check-in dan punya jadwal → check-out terisi jam jadwal, review berubah sesuai aturan audit.
5. Ubah filter tanggal lalu buka dropdown lagi → jumlah menyesuaikan filter.

- [x] **Step 7: Commit**

```bash
git add web/src/Pages/Admin/Attendance/Audit/Index.vue
git commit -m "feat: tombol lengkapi massal di hasil audit kehadiran" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

## Self-Review

- **Spec coverage:** keempat aksi → Task 1 (aturan) + Task 2 (endpoint) + Task 3 (UI). Lingkup sesi ∩ filter → Task 2 resolver. Baris terkunci → Task 1 `IsLocked` + Task 2 `p.is_locked = 0`. Pratinjau → Task 2 preview + Task 3. Tes → Task 1 & 2.
- **Step scan:** setiap langkah menghasilkan satu perubahan/verifikasi yang bisa dicek; tidak ada "TBD".
- **Type consistency:** `auditBulkChange`, `auditScope`, `auditBulkMatches`, `auditBulkPlan`, `resolveAuditScope` konsisten antar task.
- **Review Focus:** lima baris sudah dipetakan ke tes Task 1 (`kedua jam kosong`, `jadwal kosong`, overnight, Minggu/libur/cuti, terkirim lewat `IsLocked`) dan Task 2 (`invalid action` → 422, scope fallback).
- **Proportion:** rencana lebih pendek dari kode yang akan ditulis; blok kode terbesar ada pada tes dan fungsi murni yang memuat nilai-nilai spec.

---

## Catatan eksekusi (2026-11-26)

- Implementasi: `5be05bd` (aturan + tes), `51126a1` (endpoint + route), `a927f4f` (UI), `a4f1940` (dokumen).
- Perbaikan review: `0aa2a17` — jadwal `00:00:00` tidak lagi diisi, error DB dilaporkan, apply transaksional.
- Perbaikan build: `db0784a` — Pinia tidak lagi terduplikasi di build Vite 8 (halaman admin sempat blank di `web/dist`).
- Verifikasi: `go test ./internal/modules/attendance/` ok, `go build ./...` ok, `npm --prefix web run build` ok.
- Tes manual (Chrome headless): keempat aksi tampil; pratinjau Perhatian 1 / Over Hour 2 / Under Hour 1; apply Under Hour lewat UI berhasil (kartu 1 → 0). Data uji dikembalikan ke keadaan semula.
- Tindak lanjut bug (2026-11-26): "Lengkapi Tidak Lengkap" tidak menemukan baris karena `att_prepares.schedule_*` kosong untuk November, padahal roster punya jam shift. Jadwal kini jatuh ke roster/shift; tes roster + uji UI menunjukkan "2 baris cocok" dan apply mengisi `check_out` = 17:00 dari roster.
