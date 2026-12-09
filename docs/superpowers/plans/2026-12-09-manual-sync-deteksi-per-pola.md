# Deteksi Manual Sync per Pola Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Memecah deteksi IN/OUT Fetch Data Manual Sync menjadi registry per pola kerja, dengan pemilihan scan berbasis range check-in/check-out shift di dalam `window_logs`.

**Architecture:** `detectManual(detectInput)` menjadi satu pintu. Registry memetakan `work_pattern_type` ke file detektor per pola; detektor memakai `window_logs` (sudah disaring jendela Pengaturan) lalu memilih scan di range shift terdekat ke jam kerja. Fetch tetap menghitung `raw_logs`, `window_logs`, dan menyimpan hasilnya.

**Tech Stack:** Go, paket `internal/modules/attendance`, GORM/raw SQL hanya di Fetch (detektor murni).

**Spec:** `docs/superpowers/specs/2026-12-09-manual-sync-deteksi-per-pola-design.md`

## Global Constraints

- Semua perubahan di `internal/modules/attendance`; tidak ada perubahan DB, API, atau UI.
- `window_logs` tetap ditentukan jendela Pengaturan → Deteksi; detektor hanya memilih di dalamnya.
- `att_manual_detect.check_in`/`check_out` = hasil akhir deteksi; `time_scan_result` tetap menyimpan `raw_logs`, `window_logs`, `auto_detect`, `detection_window`, dan `manual_in`/`manual_out`.
- Tanpa shift atau `ShiftID` tidak valid → IN/OUT kosong.
- Range diisi tetapi tanpa scan → sisi itu kosong (jangan fallback ke seluruh window).
- Range kosong → fallback perilaku lama (terdekat di seluruh `window_logs`).
- IN dan OUT tidak boleh memakai scan yang sama.
- Stage hanya file yang disebut di task; perubahan `internal/modules/payroll/*` dan `web/*` yang sudah ada di working tree tidak boleh ikut ter-commit.
- Commit message diakhiri `Co-Authored-By: Claude Code <noreply@anthropic.com>`.

## Review Focus

- Range shift terisi tetapi tidak ada scan di dalamnya: IN/OUT harus `NULL`, bukan scan terdekat di seluruh window. Dites di Task 2.
- Shift overnight: OUT memakai range `check_out_overnight_*` dan target tanggal +1. Dites di Task 2.
- Hanya satu scan di range yang tumpang tindih: scan itu tidak boleh menjadi IN dan OUT sekaligus. Dites di Task 2.
- `window_logs` tidak memuat scan dini hari (jendela Pengaturan bukan overnight): OUT overnight harus `NULL`. Dites di Task 2.
- Pola tak dikenal / pola tanpa aturan: harus memakai fallback lama, bukan aturan range shift. Dites di Task 2.

---

### Task 1: Pindahkan primitif deteksi ke `manualsync_detect.go`

**Files:**
- Create: `internal/modules/attendance/manualsync_detect.go`
- Modify: `internal/modules/attendance/manualsync.go` (hapus fungsi yang dipindah, ubah pemanggilan)
- Create: `internal/modules/attendance/manualsync_detect_test.go`
- Modify: `internal/modules/attendance/manualsync_helpers_test.go` (hapus `TestDetectWithinWindow`)

**Interfaces:**
- Consumes: `rawLog`, `rosterRow`, `detectWindow`, `normalizeHour`, `absDuration` yang sudah ada.
- Produces:
  - `type detectWindow struct{ Start, End string }`
  - `func detectionIsOvernight(start, end string) bool`
  - `func detectionRangeForDate(date, start, end string) (time.Time, time.Time)`
  - `func logsWithinWindow(logs []rawLog, date string, win detectWindow) []rawLog`
  - `func nearestWithinWindow(logs []rawLog, shift *rosterRow, date string, win detectWindow) (*time.Time, *time.Time)`

- [ ] **Step 1: Tulis test yang gagal**

Buat `internal/modules/attendance/manualsync_detect_test.go`:

```go
package attendance

import (
	"database/sql"
	"testing"
	"time"
)

func detectTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		t.Fatalf("parse %s: %v", s, err)
	}
	return v
}

func detectNS(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func detectShiftID() sql.NullInt64 { return sql.NullInt64{Int64: 1, Valid: true} }

func TestNearestWithinWindow(t *testing.T) {
	day := &rosterRow{ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00")}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 04:00:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")},
		{ID: 3, ScanDatetime: detectTime(t, "2099-03-01 12:00:00")},
		{ID: 4, ScanDatetime: detectTime(t, "2099-03-01 17:05:00")},
	}
	in, out := nearestWithinWindow(logs, day, "2099-03-01", detectWindow{Start: "05:00:00", End: "23:00:00"})
	if in == nil || in.Format("15:04") != "07:52" {
		t.Fatalf("day shift IN = %v, want 07:52", in)
	}
	if out == nil || out.Format("15:04") != "17:05" {
		t.Fatalf("day shift OUT = %v, want 17:05", out)
	}

	night := &rosterRow{
		ShiftWorkStart: detectNS("22:00:00"), ShiftWorkEnd: detectNS("06:00:00"), IsOvernight: true,
	}
	nightLogs := []rawLog{
		{ID: 5, ScanDatetime: detectTime(t, "2099-03-01 22:05:00")},
		{ID: 6, ScanDatetime: detectTime(t, "2099-03-02 02:00:00")},
	}
	in, out = nearestWithinWindow(nightLogs, night, "2099-03-01", detectWindow{Start: "21:30:00", End: "06:30:00"})
	if in == nil || in.Format("2006-01-02 15:04") != "2099-03-01 22:05" {
		t.Fatalf("night shift IN = %v, want 2099-03-01 22:05", in)
	}
	if out == nil || out.Format("2006-01-02 15:04") != "2099-03-02 02:00" {
		t.Fatalf("night shift OUT = %v, want 2099-03-02 02:00", out)
	}

	in, out = nearestWithinWindow(logs, nil, "2099-03-01", detectWindow{Start: "05:00:00", End: "23:00:00"})
	if in != nil || out != nil {
		t.Fatalf("no shift = %v / %v, want nil / nil", in, out)
	}
}
```

- [ ] **Step 2: Jalankan test untuk memastikan gagal**

Run: `go test ./internal/modules/attendance/ -run TestNearestWithinWindow -count=1`
Expected: FAIL — `undefined: nearestWithinWindow`.

- [ ] **Step 3: Pindahkan primitif dan ganti nama**

Pindahkan fungsi `detectWindow`, `detectionIsOvernight`, `detectionRangeForDate`, `logsWithinWindow`, dan `detectWithinWindow` dari `manualsync.go` ke `manualsync_detect.go`. Ganti nama `detectWithinWindow` menjadi `nearestWithinWindow`; isi fungsi tidak berubah.

Di `manualsync.go`:
- hapus definisi yang sudah dipindah,
- ganti pemanggilan `detectWithinWindow(windowLogs, &roster, dateStr, rangeWin)` menjadi `nearestWithinWindow(windowLogs, &roster, dateStr, rangeWin)`.

Di `manualsync_helpers_test.go`, hapus fungsi `TestDetectWithinWindow` (sudah digantikan `TestNearestWithinWindow`).

- [ ] **Step 4: Jalankan test dan build**

Run: `go test ./internal/modules/attendance/ -run 'TestNearestWithinWindow|TestCollapseRostersByEmployeeDate|TestAdjustOvernightManualCheckOut' -count=1`
Expected: PASS.

Run: `go build ./...`
Expected: sukses tanpa error.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/manualsync_detect.go internal/modules/attendance/manualsync_detect_test.go internal/modules/attendance/manualsync.go internal/modules/attendance/manualsync_helpers_test.go
git commit -m "refactor(attendance): pindahkan primitif deteksi manual sync" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 2: Registry per pola dan aturan range shift

**Files:**
- Modify: `internal/modules/attendance/manualsync_detect.go`
- Create: `internal/modules/attendance/manualsync_detect_fixed.go`
- Create: `internal/modules/attendance/manualsync_detect_shift.go`
- Create: `internal/modules/attendance/manualsync_detect_flex_shift.go`
- Modify: `internal/modules/attendance/manualsync_detect_test.go`

**Interfaces:**
- Consumes: `nearestWithinWindow`, `detectWindow`, `detectionIsOvernight`, `normalizeHour`, `absDuration`, `rosterRow.workStart()`, `rosterRow.workEnd()`.
- Produces:
  - `type detectInput struct { Date string; Pattern string; RawLogs []rawLog; WindowLogs []rawLog; Window detectWindow; Shift *rosterRow; IsHoliday bool; IsSunday bool }`
  - `type detectResult struct { In, Out *time.Time }`
  - `func detectManual(in detectInput) detectResult`
  - `func detectByShiftRange(in detectInput) detectResult`
  - `func nearestInShiftRange(logs []rawLog, date string, startS, endS sql.NullString, targetS string, nextDay bool) (*rawLog, bool)`
  - `func nearestToTarget(logs []rawLog, target time.Time) *rawLog`
  - `func nearestAfterTarget(logs []rawLog, after, target time.Time) *rawLog`
  - `func detectFixed(in detectInput) detectResult`
  - `func detectShift(in detectInput) detectResult`
  - `func detectFlexShift(in detectInput) detectResult`

- [ ] **Step 1: Tulis test yang gagal**

Tambahkan ke `internal/modules/attendance/manualsync_detect_test.go`:

```go
func TestDetectManualDayShiftUsesShiftRanges(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("09:00:00"),
		CheckOutStart: detectNS("16:00:00"), CheckOutEnd: detectNS("20:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 05:10:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 07:55:00")},
		{ID: 3, ScanDatetime: detectTime(t, "2099-03-01 12:00:00")},
		{ID: 4, ScanDatetime: detectTime(t, "2099-03-01 17:10:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "07:55" {
		t.Fatalf("IN = %v, want 07:55", got.In)
	}
	if got.Out == nil || got.Out.Format("15:04") != "17:10" {
		t.Fatalf("OUT = %v, want 17:10", got.Out)
	}
}

func TestDetectManualOvernightUsesOvernightRange(t *testing.T) {
	shift := &rosterRow{
		ShiftID: detectShiftID(), IsOvernight: true,
		ShiftWorkStart: detectNS("22:00:00"), ShiftWorkEnd: detectNS("06:00:00"),
		CheckInStart: detectNS("20:00:00"), CheckInEnd: detectNS("23:59:00"),
		CheckOutStart: detectNS("22:00:00"), CheckOutEnd: detectNS("23:59:00"),
		CheckOutOvStart: detectNS("00:00:00"), CheckOutOvEnd: detectNS("08:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 22:05:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-02 02:00:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FLEX-SHIFT", WindowLogs: logs,
		Window: detectWindow{Start: "21:30:00", End: "06:30:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("2006-01-02 15:04") != "2099-03-01 22:05" {
		t.Fatalf("IN = %v, want 2099-03-01 22:05", got.In)
	}
	if got.Out == nil || got.Out.Format("2006-01-02 15:04") != "2099-03-02 02:00" {
		t.Fatalf("OUT = %v, want 2099-03-02 02:00", got.Out)
	}
}

func TestDetectManualFallsBackWhenRangeMissing(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 17:05:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "07:52" {
		t.Fatalf("IN = %v, want 07:52", got.In)
	}
	if got.Out == nil || got.Out.Format("15:04") != "17:05" {
		t.Fatalf("OUT = %v, want 17:05", got.Out)
	}
}

func TestDetectManualEmptyWhenRangeHasNoScan(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("07:00:00"),
		CheckOutStart: detectNS("18:00:00"), CheckOutEnd: detectNS("19:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 17:05:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In != nil || got.Out != nil {
		t.Fatalf("got %v / %v, want nil / nil", got.In, got.Out)
	}
}

func TestDetectManualNoShift(t *testing.T) {
	logs := []rawLog{{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")}}
	if got := detectManual(detectInput{Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs}); got.In != nil || got.Out != nil {
		t.Fatalf("nil shift = %v / %v, want nil / nil", got.In, got.Out)
	}
	noID := &rosterRow{
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("10:00:00"),
	}
	if got := detectManual(detectInput{Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs, Shift: noID}); got.In != nil || got.Out != nil {
		t.Fatalf("invalid shift id = %v / %v, want nil / nil", got.In, got.Out)
	}
}

func TestDetectManualSameScanNotBoth(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("10:00:00"),
		CheckOutStart: detectNS("07:00:00"), CheckOutEnd: detectNS("09:00:00"),
	}
	logs := []rawLog{{ID: 7, ScanDatetime: detectTime(t, "2099-03-01 07:55:00")}}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "SHIFT", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "07:55" {
		t.Fatalf("IN = %v, want 07:55", got.In)
	}
	if got.Out != nil {
		t.Fatalf("OUT = %v, want nil (same scan as IN)", got.Out)
	}
}

func TestDetectManualUnknownPatternUsesDefault(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("07:00:00"),
		CheckOutStart: detectNS("18:00:00"), CheckOutEnd: detectNS("19:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 17:05:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "UNKNOWN", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "07:52" {
		t.Fatalf("IN = %v, want 07:52 from default", got.In)
	}
	if got.Out == nil || got.Out.Format("15:04") != "17:05" {
		t.Fatalf("OUT = %v, want 17:05 from default", got.Out)
	}
}

func TestDetectManualOvernightOutAbsentWhenWindowLacksNextDay(t *testing.T) {
	shift := &rosterRow{
		ShiftID: detectShiftID(), IsOvernight: true,
		ShiftWorkStart: detectNS("22:00:00"), ShiftWorkEnd: detectNS("06:00:00"),
		CheckInStart: detectNS("20:00:00"), CheckInEnd: detectNS("23:59:00"),
		CheckOutOvStart: detectNS("00:00:00"), CheckOutOvEnd: detectNS("08:00:00"),
	}
	logs := []rawLog{{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 22:05:00")}}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FLEX-SHIFT", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "22:05" {
		t.Fatalf("IN = %v, want 22:05", got.In)
	}
	if got.Out != nil {
		t.Fatalf("OUT = %v, want nil without next-day window log", got.Out)
	}
}
```

- [ ] **Step 2: Jalankan test untuk memastikan gagal**

Run: `go test ./internal/modules/attendance/ -run 'TestDetectManual' -count=1`
Expected: FAIL — `undefined: detectManual` / `undefined: detectInput`.

- [ ] **Step 3: Implementasikan registry dan aturan range**

Tambahkan ke `manualsync_detect.go` (tambahkan import `database/sql`):

```go
type detectInput struct {
	Date       string
	Pattern    string
	RawLogs    []rawLog
	WindowLogs []rawLog
	Window     detectWindow
	Shift      *rosterRow
	IsHoliday  bool
	IsSunday   bool
}

type detectResult struct {
	In, Out *time.Time
}

type patternDetector func(detectInput) detectResult

var patternDetectors = map[string]patternDetector{
	"FIXED":      detectFixed,
	"SHIFT":      detectShift,
	"LONGSHIFT":  detectShift,
	"FLEX-SHIFT": detectFlexShift,
}

func detectManual(in detectInput) detectResult {
	if in.Shift == nil || !in.Shift.ShiftID.Valid {
		return detectResult{}
	}
	if fn, ok := patternDetectors[in.Pattern]; ok {
		return fn(in)
	}
	return detectDefault(in)
}

func detectDefault(in detectInput) detectResult {
	ci, co := nearestWithinWindow(in.WindowLogs, in.Shift, in.Date, in.Window)
	return detectResult{In: ci, Out: co}
}

func detectByShiftRange(in detectInput) detectResult {
	shift := in.Shift
	if shift == nil {
		return detectResult{}
	}
	workStart, workEnd := shift.workStart(), shift.workEnd()
	if workStart == nil || workEnd == nil {
		return detectResult{}
	}

	var inLog *rawLog
	if log, configured := nearestInShiftRange(in.WindowLogs, in.Date, shift.CheckInStart, shift.CheckInEnd, *workStart, false); configured {
		inLog = log
	} else if target, err := time.ParseInLocation("2006-01-02 15:04:05", in.Date+" "+*workStart, time.Local); err == nil {
		inLog = nearestToTarget(in.WindowLogs, target)
	}

	outStart, outEnd := shift.CheckOutStart, shift.CheckOutEnd
	if shift.IsOvernight && shift.CheckOutOvStart.Valid && shift.CheckOutOvEnd.Valid {
		outStart, outEnd = shift.CheckOutOvStart, shift.CheckOutOvEnd
	}
	nextDayOut := shift.IsOvernight
	var outLog *rawLog
	if log, configured := nearestInShiftRange(in.WindowLogs, in.Date, outStart, outEnd, *workEnd, nextDayOut); configured {
		outLog = log
	} else if target, err := time.ParseInLocation("2006-01-02 15:04:05", in.Date+" "+*workEnd, time.Local); err == nil {
		targetIn, errIn := time.ParseInLocation("2006-01-02 15:04:05", in.Date+" "+*workStart, time.Local)
		if shift.IsOvernight || (errIn == nil && target.Before(targetIn)) {
			target = target.AddDate(0, 0, 1)
		}
		if inLog != nil {
			outLog = nearestAfterTarget(in.WindowLogs, inLog.ScanDatetime, target)
		}
	}

	if outLog != nil && inLog != nil && outLog.ID == inLog.ID {
		outLog = nil
	}

	var result detectResult
	if inLog != nil {
		v := inLog.ScanDatetime
		result.In = &v
	}
	if outLog != nil {
		v := outLog.ScanDatetime
		result.Out = &v
	}
	return result
}

func nearestInShiftRange(logs []rawLog, date string, startS, endS sql.NullString, targetS string, nextDay bool) (*rawLog, bool) {
	if !startS.Valid || !endS.Valid || len(logs) == 0 {
		return nil, false
	}
	st, en := normalizeHour(startS.String), normalizeHour(endS.String)
	if st == nil || en == nil {
		return nil, false
	}
	start, err1 := time.ParseInLocation("2006-01-02 15:04:05", date+" "+*st, time.Local)
	end, err2 := time.ParseInLocation("2006-01-02 15:04:05", date+" "+*en, time.Local)
	target, err3 := time.ParseInLocation("2006-01-02 15:04:05", date+" "+targetS, time.Local)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil, false
	}
	if !end.After(start) {
		end = end.AddDate(0, 0, 1)
	}
	if nextDay && start.Hour() < 12 {
		start = start.AddDate(0, 0, 1)
		end = end.AddDate(0, 0, 1)
	}
	if nextDay && target.Hour() < 12 {
		target = target.AddDate(0, 0, 1)
	}

	candidates := []rawLog{}
	for _, log := range logs {
		if !log.ScanDatetime.Before(start) && !log.ScanDatetime.After(end) {
			candidates = append(candidates, log)
		}
	}
	if len(candidates) == 0 {
		return nil, true
	}
	best := &candidates[0]
	bestDiff := absDuration(best.ScanDatetime.Sub(target))
	for i := 1; i < len(candidates); i++ {
		if d := absDuration(candidates[i].ScanDatetime.Sub(target)); d < bestDiff {
			best, bestDiff = &candidates[i], d
		}
	}
	return best, true
}

func nearestToTarget(logs []rawLog, target time.Time) *rawLog {
	var best *rawLog
	var bestDiff time.Duration
	for i := range logs {
		d := absDuration(logs[i].ScanDatetime.Sub(target))
		if best == nil || d < bestDiff {
			best, bestDiff = &logs[i], d
		}
	}
	return best
}

func nearestAfterTarget(logs []rawLog, after, target time.Time) *rawLog {
	var best *rawLog
	var bestDiff time.Duration
	for i := range logs {
		if !logs[i].ScanDatetime.After(after) {
			continue
		}
		d := absDuration(logs[i].ScanDatetime.Sub(target))
		if best == nil || d < bestDiff {
			best, bestDiff = &logs[i], d
		}
	}
	return best
}
```

Buat tiga file pola berikut.

`manualsync_detect_fixed.go`:

```go
package attendance

// detectFixed memakai aturan dua lapis: scan di window_logs yang masuk range
// check-in/check-out shift, lalu terdekat ke jam kerja.
func detectFixed(in detectInput) detectResult { return detectByShiftRange(in) }
```

`manualsync_detect_shift.go`:

```go
package attendance

// detectShift berlaku untuk SHIFT dan LONGSHIFT.
func detectShift(in detectInput) detectResult { return detectByShiftRange(in) }
```

`manualsync_detect_flex_shift.go`:

```go
package attendance

// detectFlexShift titik sambung aturan khusus FLEX-SHIFT hari libur/Minggu.
func detectFlexShift(in detectInput) detectResult { return detectByShiftRange(in) }
```

- [ ] **Step 4: Jalankan test sampai lolos**

Run: `go test ./internal/modules/attendance/ -run 'TestDetectManual|TestNearestWithinWindow' -count=1`
Expected: PASS.

Run: `go vet ./internal/modules/attendance/`
Expected: tanpa output.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/manualsync_detect.go internal/modules/attendance/manualsync_detect_fixed.go internal/modules/attendance/manualsync_detect_shift.go internal/modules/attendance/manualsync_detect_flex_shift.go internal/modules/attendance/manualsync_detect_test.go
git commit -m "feat(attendance): deteksi manual sync per pola dengan range shift" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 3: Sambungkan Fetch ke `detectManual` dan verifikasi penuh

**Files:**
- Modify: `internal/modules/attendance/manualsync.go` (blok deteksi di `fetchManualSync`, sekitar baris 882-885)

**Interfaces:**
- Consumes: `detectManual(detectInput) detectResult`, `detectInput`, `detectResult` dari Task 2.
- Produces: Fetch memakai detektor per pola; `auto_detect` tetap berisi `check_in_log_id`, `check_in_time`, `check_out_log_id`, `check_out_time`, `method` = pola.

- [ ] **Step 1: Ganti blok deteksi di Fetch**

Di `fetchManualSync`, ganti:

```go
var detectIn, detectOut *time.Time
if roster.ShiftID.Valid {
	detectIn, detectOut = nearestWithinWindow(windowLogs, &roster, dateStr, rangeWin)
}
```

menjadi:

```go
detected := detectManual(detectInput{
	Date:       dateStr,
	Pattern:    pattern,
	RawLogs:    rawLogs,
	WindowLogs: windowLogs,
	Window:     rangeWin,
	Shift:      &roster,
	IsHoliday:  roster.IsHoliday,
	IsSunday:   roster.IsSun,
})
detectIn, detectOut := detected.In, detected.Out
```

Biarkan penyusunan `auto_detect`, `tsr`, status, dan aturan simpan/timpa seperti sekarang.

- [ ] **Step 2: Jalankan unit test**

Run: `go test ./internal/modules/attendance/ -run 'TestDetectManual|TestNearestWithinWindow|TestCollapseRostersByEmployeeDate|TestAdjustOvernightManualCheckOut' -count=1`
Expected: PASS.

- [ ] **Step 3: Jalankan test integration ManualSync**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run 'ManualSync|LengkapiManualSync' -count=1 -v`
Expected: PASS, termasuk `TestFetchManualSyncCollapsesDuplicateRosters` dan `TestFetchManualSyncKeepsNextDayLogForOvernightShift`.

- [ ] **Step 4: Verifikasi penuh**

Run: `go build ./...`
Expected: sukses.

Run: `go vet ./internal/modules/attendance/`
Expected: tanpa output.

Run: `go test ./internal/modules/attendance/ -count=1`
Expected: PASS (test integration di-skip tanpa `HRIS_ATT_IT=1`).

- [ ] **Step 5: Periksa diff dan commit**

Run: `git status --short` lalu `git diff --stat`
Pastikan hanya `internal/modules/attendance/manualsync.go` (dan file Task 1-2 bila belum di-commit) yang berubah; perubahan payroll/web tidak ikut.

```bash
git add internal/modules/attendance/manualsync.go
git commit -m "feat(attendance): fetch manual sync memakai detektor per pola" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```
