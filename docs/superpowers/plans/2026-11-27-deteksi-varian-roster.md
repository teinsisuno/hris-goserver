# Deteksi Varian Roster + Selisih Varian — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambahkan varian deteksi kedua yang memakai `roster → shift` per tanggal dan tab pembanding sesi antara varian pola dan roster.

**Architecture:** Engine yang sama, dua sumber hint arah. Hint pola tetap global per karyawan; hint roster berbentuk peta tanggal. Hasil dibedakan oleh kolom `mode` pada `att_detect_runs`, dan endpoint diff membandingkan run `done` terbaru tiap mode.

**Tech Stack:** Go 1.x (chi, gorm, MySQL 8), Vue 3 + Tailwind.

**Spec:** `docs/superpowers/specs/2026-11-27-deteksi-varian-roster-design.md`

## Global Constraints

- Engine tidak boleh membaca `att_prepares` atau tabel HR lain; hint hanya arah, bukan bukti.
- Profil histori (90 hari) selalu memakai hint pola untuk kedua varian.
- Hari tanpa shift roster / tanggal buffer memakai hint pola.
- Baris roster ganda: utamakan `shift_id` tidak null, lalu id terkecil; shift 00:00–00:00 dilewati.
- `mode` hanya `"pattern"` atau `"roster"`; run lama tanpa kolom menjadi `pattern`.
- Format file Go memakai CRLF (jangan `gofmt -w` massal); `go vet` harus bersih.
- Pesan/istilah UI berbahasa Indonesia seperti halaman Deteksi yang ada.

## Review Focus

- **Kunci tanggal**: `ByDate` memakai `YYYY-MM-DD` dari tanggal cluster lokal; salah zona/layout membuat hint tidak pernah cocok. Test di Task 1.
- **Baris roster ganda / cuti / shift 00:00**: pilihan baris menentukan hint. Test di Task 3.
- **Database lama tanpa kolom `mode`**: migrasi harus idempoten dan tidak menghapus data. Test di Task 2.
- **Satu sisi tidak punya sesi pada (karyawan, tanggal)**: diff harus tetap menampilkan baris. Test di Task 5.
- **Superseded lintas varian**: run pola selesai tidak boleh menandai run roster `superseded`, dan sebaliknya. Test di Task 2.
- **Hint roster kosong**: varian roster jatuh ke hint pola, bukan crash/perubahan perilaku. Test di Task 4.

---

### Task 1: Hint shift per tanggal di engine

**Files:**
- Modify: `internal/modules/detect/engine/types.go`
- Modify: `internal/modules/detect/engine/candidate.go`
- Test: `internal/modules/detect/engine/types_test.go` (create)
- Test: `internal/modules/detect/engine/candidate_test.go`

**Interfaces:**
- Consumes: `ShiftHint{DayOnly, NightOnly bool; Shifts []ShiftWindow}` yang sudah ada.
- Produces: `ShiftHint.ByDate map[string]ShiftHint`; method `(ShiftHint) HintForDate(day time.Time) ShiftHint`.

- [ ] **Step 1: Tulis test yang gagal**

`internal/modules/detect/engine/types_test.go`:

```go
package engine

import (
	"testing"
	"time"
)

func TestShiftHintForDate(t *testing.T) {
	day := func(month, day int) time.Time {
		return time.Date(2026, time.Month(month), day, 8, 0, 0, 0, time.Local)
	}
	h := ShiftHint{DayOnly: true, ByDate: map[string]ShiftHint{
		"2026-09-29": {NightOnly: true},
	}}
	if got := h.HintForDate(day(9, 26)); !got.DayOnly || got.NightOnly {
		t.Fatalf("fallback = %+v, want DayOnly", got)
	}
	if got := h.HintForDate(day(9, 29)); !got.NightOnly || got.DayOnly {
		t.Fatalf("tanggal 29 = %+v, want NightOnly", got)
	}
}
```

Tambahkan di `candidate_test.go`:

```go
func TestCandidateUsesDateSpecificHint(t *testing.T) {
	cfg := DefaultConfig()
	clusters := []Cluster{
		{FirstTS: time.Date(2026, 9, 29, 20, 0, 0, 0, time.Local)},
		{FirstTS: time.Date(2026, 9, 30, 8, 0, 0, 0, time.Local)},
	}
	plain := GenerateCandidates(clusters, Profile{}, ShiftHint{}, cfg)[0][0].Cost
	day := GenerateCandidates(clusters, Profile{}, ShiftHint{ByDate: map[string]ShiftHint{
		"2026-09-29": {DayOnly: true},
	}}, cfg)[0][0].Cost
	night := GenerateCandidates(clusters, Profile{}, ShiftHint{ByDate: map[string]ShiftHint{
		"2026-09-29": {NightOnly: true},
	}}, cfg)[0][0].Cost
	if math.Abs(day-plain-cfg.MisalignedShiftPenalty) > 1e-9 {
		t.Fatalf("day hint cost = %v, ingin plain %v + penalti %v", day, plain, cfg.MisalignedShiftPenalty)
	}
	if math.Abs(night-plain) > 1e-9 {
		t.Fatalf("night hint untuk pasangan overnight = %v, ingin %v", night, plain)
	}
}
```

- [ ] **Step 2: Jalankan test, pastikan gagal**

Run: `go test ./internal/modules/detect/engine/ -run 'TestShiftHintForDate|TestCandidateUsesDateSpecificHint' -v`
Expected: FAIL — `hint.HintForDate undefined` / `unknown field ByDate`.

- [ ] **Step 3: Implementasi**

Di `types.go`, tambahkan field `ByDate map[string]ShiftHint` pada `ShiftHint` dan method:

```go
// HintForDate memakai hint khusus tanggal bila ada, selain itu arah cadangan.
func (h ShiftHint) HintForDate(day time.Time) ShiftHint {
	if h.ByDate != nil {
		if specific, ok := h.ByDate[day.Format("2006-01-02")]; ok {
			return specific
		}
	}
	return ShiftHint{DayOnly: h.DayOnly, NightOnly: h.NightOnly}
}
```

Di `candidate.go`, ganti pemakaian `hint` di penalti arah:

```go
local := hint.HintForDate(clusters[i].FirstTS)
overnight := !dateOnly(clusters[i].FirstTS).Equal(dateOnly(clusters[i+1].LastTS))
if (local.DayOnly && overnight) || (local.NightOnly && !overnight) {
	cost += cfg.MisalignedShiftPenalty
}
```

- [ ] **Step 4: Jalankan seluruh test engine**

Run: `go test ./internal/modules/detect/engine/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/types.go internal/modules/detect/engine/candidate.go internal/modules/detect/engine/types_test.go internal/modules/detect/engine/candidate_test.go
git commit -m "feat(detect): hint shift per tanggal di engine"
```

---

### Task 2: Kolom `mode` dan siklus run per mode

**Files:**
- Modify: `internal/modules/detect/store.go`
- Test: `internal/modules/detect/store_test.go`

**Interfaces:**
- Consumes: `Run`, `RunParams`, `ActiveRun`, `LatestDoneOther`, `MarkSuperseded`, `IsActive` yang ada.
- Produces: `Run.Mode string`; `RunParams.Mode string`; `ActiveRun(workBaseID, periodID int64, mode string)`; `LatestDoneOther(workBaseID, periodID int64, keepUUID, mode string)`; `MarkSuperseded(workBaseID, periodID int64, keepUUID, mode string)`; `LatestDoneRun(workBaseID, periodID int64, mode string) (*Run, error)`; `EnsureSchema` menjamin kolom `mode` ada.

- [ ] **Step 1: Tulis test integrasi yang gagal** (gated `HRIS_ATT_IT=1`, pola sama dengan test store yang ada)

```go
func TestRunModeScoping(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(gdb)
	if err := s.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	base := RunParams{WorkBaseID: 0, PayPeriodID: 0, StartDate: "2026-01-01", EndDate: "2026-01-31"}
	pPat, err := s.InsertQueuedRun(RunParams{WorkBaseID: base.WorkBaseID, PayPeriodID: base.PayPeriodID, StartDate: base.StartDate, EndDate: base.EndDate, Mode: "pattern"})
	if err != nil {
		t.Fatal(err)
	}
	pRos, err := s.InsertQueuedRun(RunParams{WorkBaseID: base.WorkBaseID, PayPeriodID: base.PayPeriodID, StartDate: base.StartDate, EndDate: base.EndDate, Mode: "roster"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_detect_runs WHERE uuid IN (?, ?)`, pPat, pRos) })

	pat, err := s.ActiveRun(0, 0, "pattern")
	if err != nil || pat == nil || pat.UUID != pPat {
		t.Fatalf("active pattern = %+v, err %v", pat, err)
	}
	ros, err := s.ActiveRun(0, 0, "roster")
	if err != nil || ros == nil || ros.UUID != pRos {
		t.Fatalf("active roster = %+v, err %v", ros, err)
	}

	gdb.Exec(`UPDATE att_detect_runs SET status='done' WHERE uuid IN (?, ?)`, pPat, pRos)
	if err := s.MarkSuperseded(0, 0, pPat, "pattern"); err != nil {
		t.Fatal(err)
	}
	var rosterStatus string
	gdb.Raw(`SELECT status FROM att_detect_runs WHERE uuid = ?`, pRos).Scan(&rosterStatus)
	if rosterStatus != "done" {
		t.Fatalf("roster ikut tersuperseded: %s", rosterStatus)
	}
	latest, err := s.LatestDoneRun(0, 0, "roster")
	if err != nil || latest == nil || latest.UUID != pRos || latest.Mode != "roster" {
		t.Fatalf("latest roster = %+v, err %v", latest, err)
	}
}

func TestEnsureSchemaAddsRunMode(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := NewStore(gdb).EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	var n int64
	gdb.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name='att_detect_runs' AND column_name='mode'`).Scan(&n)
	if n != 1 {
		t.Fatalf("kolom mode tidak ada")
	}
}
```

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/detect/ -run 'TestRunModeScoping|TestEnsureSchemaAddsRunMode' -v`
Expected: FAIL — `unknown field Mode` / kolom `mode` tidak ada.

- [ ] **Step 3: Implementasi di `store.go`**

- Tambah `Mode string \`json:"mode"\`` pada `Run` dan `Mode string` pada `RunParams`.
- Tambah ke DDL `att_detect_runs`: `mode VARCHAR(20) NOT NULL DEFAULT 'pattern',` setelah `status`.
- `EnsureSchema`: setelah loop DDL, panggil `ensureRunModeColumn()`:

```go
func (s *Store) ensureRunModeColumn() error {
	var n int64
	if err := s.db.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = 'att_detect_runs'
		  AND column_name = 'mode'`).Scan(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return s.db.Exec(`ALTER TABLE att_detect_runs
			ADD COLUMN mode VARCHAR(20) NOT NULL DEFAULT 'pattern' AFTER status`).Error
	}
	return nil
}
```

- `InsertQueuedRun`: kolom `mode` masuk INSERT; kosong → `"pattern"`.
- `GetRun`: tambah `mode` di struct baris, SELECT, dan pemetaan ke `Run.Mode`.
- `ActiveRun`, `LatestDoneOther`, `MarkSuperseded`, `IsActive`: tambah `AND mode = ?` (untuk `IsActive` pakai `run.Mode`), dan parameter `mode` pada tiga yang pertama.
- Tambah:

```go
// LatestDoneRun returns the newest done run for a scope and mode.
func (s *Store) LatestDoneRun(workBaseID, periodID int64, mode string) (*Run, error) {
	var uuid string
	if err := s.db.Raw(`SELECT uuid FROM att_detect_runs
		WHERE work_base_id = ? AND pay_period_id = ? AND status = 'done' AND mode = ?
		ORDER BY id DESC LIMIT 1`, workBaseID, periodID, mode).Scan(&uuid).Error; err != nil {
		return nil, err
	}
	if uuid == "" {
		return nil, nil
	}
	return s.GetRun(uuid)
}
```

- [ ] **Step 4: Perbarui pemanggil agar kompilasi** (`internal/modules/detect/runs.go`): `ActiveRun(..., mode)` dan `MarkSuperseded(..., run.Mode)`, `LatestDoneOther(..., run.Mode)`. Untuk sementara `mode := "pattern"` di `startRun` (Task 4 menggantinya dengan input body). `sessions.go` `runView` tambahkan `"mode": run.Mode`.

- [ ] **Step 5: Jalankan test**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/detect/ -run 'TestRunModeScoping|TestEnsureSchemaAddsRunMode' -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/detect/store.go internal/modules/detect/store_test.go internal/modules/detect/runs.go internal/modules/detect/sessions.go
git commit -m "feat(detect): kolom mode dan siklus run per varian"
```

---

### Task 3: Loader hint roster per tanggal

**Files:**
- Modify: `internal/modules/detect/store.go`
- Test: `internal/modules/detect/store_test.go`

**Interfaces:**
- Consumes: `engine.ShiftHint`, `engine.ShiftWindow`, `engine.HintFromShifts([]ShiftWindow) ShiftHint`.
- Produces: `(s *Store) EmployeeRosterShiftHints(empIDs []int64, start, end time.Time) (map[int64]engine.ShiftHint, error)` — `ByDate` berisi `YYYY-MM-DD` untuk tanggal kerja.

- [ ] **Step 1: Tulis test yang gagal**

```go
func TestEmployeeRosterShiftHints(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Date       string `gorm:"column:day"`
		Overnight  bool   `gorm:"column:is_overnight"`
	}
	gdb.Raw(`SELECT r.employee_id, DATE_FORMAT(r.date,'%Y-%m-%d') AS day, s.is_overnight
		FROM sch_employee_shift_rosters r JOIN sch_shifts s ON s.id = r.shift_id
		WHERE r.date BETWEEN '2026-09-25' AND '2026-10-24'
		  AND s.work_hour_start IS NOT NULL AND s.work_hour_end IS NOT NULL
		  AND NOT (s.work_hour_start = '00:00:00' AND s.work_hour_end = '00:00:00')
		ORDER BY r.date, r.id LIMIT 1`).Scan(&probe)
	if probe.EmployeeID == 0 {
		t.Skip("tidak ada roster contoh")
	}
	start := time.Date(2026, 9, 25, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 10, 24, 0, 0, 0, 0, time.Local)
	hints, err := NewStore(gdb).EmployeeRosterShiftHints([]int64{probe.EmployeeID}, start, end)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := hints[probe.EmployeeID].ByDate[probe.Date]
	if !ok {
		t.Fatalf("tanggal %s tidak ada di ByDate", probe.Date)
	}
	if got.DayOnly == got.NightOnly {
		t.Fatalf("hint harus tepat satu arah: %+v (is_overnight=%v)", got, probe.Overnight)
	}
}
```

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/detect/ -run 'TestEmployeeRosterShiftHints' -v`
Expected: FAIL — `EmployeeRosterShiftHints undefined`.

- [ ] **Step 3: Implementasi**

Query baris roster untuk `empIDs` pada `[start,end]` dengan `shift_id IS NOT NULL`, urut `employee_id, date, id`; ambil baris pertama per `(employee,date)`. Kumpulkan `shift_id`, lalu query `sch_shifts` (`id IN ?`, `work_hour_start`/`work_hour_end` tidak null) dengan `TIME_TO_SEC(...)/60`. Lewati shift 00:00–00:00 (start dan end = 0). Bangun `ByDate[tanggal] = engine.HintFromShifts([]engine.ShiftWindow{w})`. Kembalikan `map[int64]engine.ShiftHint` hanya untuk karyawan yang punya tanggal.

- [ ] **Step 4: Jalankan test**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/detect/ -run 'TestEmployeeRosterShiftHints' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/store.go internal/modules/detect/store_test.go
git commit -m "feat(detect): hint shift dari roster per tanggal"
```

---

### Task 4: Mode pada API run dan perakitan hint

**Files:**
- Modify: `internal/modules/detect/runs.go`
- Test: `internal/modules/detect/runs_test.go`

**Interfaces:**
- Consumes: `EmployeeShiftHints`, `EmployeeRosterShiftHints`, `ShiftHint.HintForDate`.
- Produces: `normalizeRunMode(raw string) (string, bool)`; `startRunBody.Mode string \`json:"mode"\``; perilaku `executeRun`: histori memakai hint pola, periode memakai hint mode.

- [ ] **Step 1: Tulis test unit yang gagal**

```go
func TestNormalizeRunMode(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "pattern", true},
		{"pattern", "pattern", true},
		{"roster", "roster", true},
		{"ROSTER", "", false},
		{"lain", "", false},
	} {
		got, ok := normalizeRunMode(c.in)
		if got != c.want || ok != c.ok {
			t.Fatalf("normalizeRunMode(%q) = (%q,%v), want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}
```

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `go test ./internal/modules/detect/ -run 'TestNormalizeRunMode' -v`
Expected: FAIL — `normalizeRunMode undefined`.

- [ ] **Step 3: Implementasi**

```go
func normalizeRunMode(raw string) (string, bool) {
	switch raw {
	case "", "pattern":
		return "pattern", true
	case "roster":
		return "roster", true
	}
	return "", false
}
```

Di `startRun`: baca `body.Mode`, normalisasi; tidak valid → `httpx.Validation(w, map[string][]string{"mode": {"The mode field is invalid."}})`. Gunakan `mode` untuk `ActiveRun`, `InsertQueuedRun(RunParams{..., Mode: mode})`.

Di `executeRun`:

```go
patternHints, _ := h.store.EmployeeShiftHints(empIDs, start, end)
periodHints := patternHints
if run.Mode == "roster" {
	if rosterHints, err := h.store.EmployeeRosterShiftHints(empIDs, start, end); err == nil {
		periodHints = make(map[int64]engine.ShiftHint, len(patternHints))
		for empID, base := range patternHints {
			merged := base
			if rh, ok := rosterHints[empID]; ok {
				merged.ByDate = rh.ByDate
			}
			periodHints[empID] = merged
		}
	}
}
```

- `EmployeeTaps` histori memakai `patternHints[empID]`.
- `EmployeeTaps` periode memakai `periodHints[empID]`.
- `MarkSuperseded(..., run.Mode)`, `LatestDoneOther(..., run.Mode)`.

- [ ] **Step 4: Tambahkan test perilaku hint (tanpa DB)**

Ekstrak perakitan ke fungsi murni berikut dan pakai di `executeRun`:

```go
func mergeRosterHints(pattern map[int64]engine.ShiftHint, roster map[int64]engine.ShiftHint) map[int64]engine.ShiftHint
```

Test: hint pola `DayOnly=true` untuk emp 1; roster memberi `ByDate{"2026-09-29": {NightOnly:true}}`; hasil memuat `DayOnly` cadangan dan `ByDate` tersebut; emp tanpa roster tetap memakai hint pola.

- [ ] **Step 5: Jalankan test**

Run: `go test ./internal/modules/detect/ -run 'TestNormalizeRunMode|TestMergeRosterHints' -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/detect/runs.go internal/modules/detect/runs_test.go
git commit -m "feat(detect): jalankan varian roster dengan hint per tanggal"
```

---

### Task 5: API selisih varian

**Files:**
- Create: `internal/modules/detect/variantdiff.go`
- Create: `internal/modules/detect/variantdiff_test.go`
- Modify: `internal/modules/detect/module.go`

**Interfaces:**
- Consumes: `LoadStoredSessions`, `LatestDoneRun`, `StoredSession`, `intQuery`.
- Produces: `func buildVariantDiff(pattern, roster []StoredSession) []VariantDiffRow`; handler `(h *handler) variantDiff`; route `GET /api/v1/attendance/detect/variant-diff`.

- [ ] **Step 1: Tulis test murni yang gagal**

```go
func TestBuildVariantDiff(t *testing.T) {
	in := func(h, m int) *time.Time { v := time.Date(2026, 9, 29, h, m, 0, 0, time.Local); return &v }
	day := time.Date(2026, 9, 29, 0, 0, 0, 0, time.Local)
	pattern := []StoredSession{
		{Session: engine.Session{EmpID: 1, WorkDate: day, Seq: 1, InTime: in(8, 9), OutTime: in(20, 56)}},
		{Session: engine.Session{EmpID: 2, WorkDate: day, Seq: 1, InTime: in(8, 0), OutTime: in(17, 0)}},
		{Session: engine.Session{EmpID: 3, WorkDate: day, Seq: 1, InTime: in(8, 0), OutTime: in(20, 0)}},
	}
	roster := []StoredSession{
		{Session: engine.Session{EmpID: 1, WorkDate: day, Seq: 1, InTime: in(8, 9), OutTime: in(20, 40)}},
		{Session: engine.Session{EmpID: 2, WorkDate: day, Seq: 1, InTime: in(8, 0), OutTime: in(17, 0)}},
	}
	rows := buildVariantDiff(pattern, roster)
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want 2", rows)
	}
	if rows[0].EmployeeID != 1 || rows[1].EmployeeID != 3 {
		t.Fatalf("urutan/karyawan = %+v", rows)
	}
	if rows[0].Pattern[0].Out == rows[0].Roster[0].Out {
		t.Fatalf("selisih OUT tidak terdeteksi")
	}
	if len(rows[1].Roster) != 0 {
		t.Fatalf("sisi roster harus kosong")
	}
}
```

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `go test ./internal/modules/detect/ -run 'TestBuildVariantDiff' -v`
Expected: FAIL — `buildVariantDiff undefined`.

- [ ] **Step 3: Implementasi `variantdiff.go`**

- `VariantDiffSession{Seq int \`json:"seq"\`; In string \`json:"in"\`; Out string \`json:"out"\`; Status string \`json:"status"\`}`
- `VariantDiffRow{EmployeeID int64; WorkDate string; Pattern []VariantDiffSession; Roster []VariantDiffSession}` dengan JSON `employee_id, work_date, pattern, roster` (nama/kode/nip diisi handler).
- `buildVariantDiff`: kelompokkan per `(EmpID, WorkDate)` dengan `seq`; format waktu `2006-01-02 15:04:05` (kosong bila nil); dua kelompok sama bila panjang dan setiap `Seq/In/Out` identik; kembalikan hanya yang berbeda, urut `EmployeeID, WorkDate`.
- Handler: validasi `work_base_id`, `pay_period_id`; `LatestDoneRun(..., "pattern")` dan `"roster"`; `missing []string` bila salah satu nil; bila ada yang missing → `{data: [], missing: [...]}`. Lainnya: muat sesi kedua run, `rows := buildVariantDiff`, ambil nama/kode/nip dari `employees` untuk ID di halaman, paginasi `page/per_page` (maks 100), `watermark_mismatch` bila `string(patternRun.InputWatermark) != string(rosterRun.InputWatermark)` atau salah satu kosong. Respons: `{data, meta{current_page,last_page,per_page,total,employees_affected,cells_differ}, missing, watermark_mismatch, pattern_run{uuid,finished_at}, roster_run{uuid,finished_at}}`.
- `module.go`: daftarkan route dengan `auth.RequirePermission("view attendance logs")`.

- [ ] **Step 4: Jalankan test**

Run: `go test ./internal/modules/detect/ -run 'TestBuildVariantDiff' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/variantdiff.go internal/modules/detect/variantdiff_test.go internal/modules/detect/module.go
git commit -m "feat(detect): API selisih varian pola vs roster"
```

---

### Task 6: UI — dua tombol run, pemilih varian, badge mode

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/Deteksi/Index.vue`

**Interfaces:**
- Consumes: `runs` item kini punya `mode`; POST body menerima `mode`.
- Produces: state `variant` (`pattern`/`roster`), fungsi `startRun(mode)`, `latestDone(mode)`; `CompareTable` selalu memakai run pola.

- [ ] **Step 1: Tambah state dan fungsi**

- `const variant = ref('pattern')`
- `function latestDone(mode) { return runs.value.find((r) => r.mode === mode && r.status === 'done') ?? null }`
- `function selectVariant(mode) { variant.value = mode; const item = latestDone(mode); run.value = item; page.value = 1; if (item) fetchSessions(); else { rows.value = []; dates.value = [] } }`
- `startRun(mode)`: body `{work_base_id, pay_period_id, mode}`; setelah selesai poll, `await fetchRuns(); selectVariant(mode)`.
- `watch(variant, (mode) => selectVariant(mode))`.

- [ ] **Step 2: Ubah template**

- Toolbar: `<button ... @click="startRun('pattern')">Jalankan Deteksi</button>` dan `<button ... @click="startRun('roster')">Jalankan Deteksi 2</button>` (label kecil "Roster").
- Segmented sebelum matriks: tombol `Pola` / `Roster` memanggil `selectVariant`.
- Riwayat run: tambah `<span class="ui-badge">{{ item.mode }}</span>`.
- Tab Selisih dengan HR: `<CompareTable :run-id="latestDone('pattern')?.uuid ?? ''" />` — jangan memakai `run?.uuid`.

- [ ] **Step 3: Verifikasi build**

Run: `cd web && npm run build`
Expected: build sukses tanpa error.

- [ ] **Step 4: Commit**

```bash
git add web/src/Pages/Admin/Attendance/Deteksi/Index.vue
git commit -m "feat(detect): tombol varian roster dan pemilih varian di UI"
```

(`web/dist` di-gitignore; hasil build tidak ikut commit.)

---

### Task 7: UI — tab Selisih Varian

**Files:**
- Create: `web/src/Pages/Admin/Attendance/Deteksi/VariantDiffTable.vue`
- Modify: `web/src/Pages/Admin/Attendance/Deteksi/Index.vue`

**Interfaces:**
- Consumes: endpoint `GET /api/v1/attendance/detect/variant-diff?work_base_id&pay_period_id&page&per_page`.
- Produces: komponen `<VariantDiffTable :work-base-id="..." :pay-period-id="..." @run-roster="startRun('roster')" />`.

- [ ] **Step 1: Buat komponen**

`VariantDiffTable.vue`:

- Props: `workBaseId` (Number, default null), `payPeriodId` (Number, default null).
- State: `rows`, `meta`, `missing`, `watermarkMismatch`, `loading`, `page`, `perPage` (50).
- `load()`: `get('/api/v1/attendance/detect/variant-diff?...')`; simpan `response.data`, `response.meta`, `response.missing`, `response.watermark_mismatch`.
- `watch([() => props.workBaseId, () => props.payPeriodId], load, { immediate: true })`.
- Render:
  - `missing.length` → `ui-empty`: "Jalankan Deteksi 2 (Roster) untuk membandingkan" + tombol emit `run-roster`.
  - `watermarkMismatch` → badge peringatan: "Data mentah berubah antara kedua run; selisih bisa berasal dari koreksi data."
  - Tabel: Karyawan (nama + nip), Tanggal, Pola, Roster. Sesi diformat `in–out` (format `HH:MM`), atau `IN x`/`OUT x`, atau `status`.
  - `Pagination` memakai komponen yang sudah ada.
- Gaya: kelas `ui-table`, `ui-badge`, `ui-empty` seperti `SessionMatrix.vue`.

- [ ] **Step 2: Sambungkan di `Index.vue`**

- Import `VariantDiffTable`.
- Tombol view: `Selisih Varian` mengisi `view = 'varian'`.
- `<BaseCard v-else-if="view === 'varian'" padding="p-0"><VariantDiffTable :work-base-id="activeWorkBase?.id" :pay-period-id="periodId" @run-roster="startRun('roster')" /></BaseCard>`.
- Setelah run `done`, panggil juga muat ulang tab varian (gunakan `:key` atau `v-if` agar `VariantDiffTable` dimuat ulang saat `run` berubah).

- [ ] **Step 3: Verifikasi build**

Run: `cd web && npm run build`
Expected: sukses.

- [ ] **Step 4: Commit**

```bash
git add web/src/Pages/Admin/Attendance/Deteksi/VariantDiffTable.vue web/src/Pages/Admin/Attendance/Deteksi/Index.vue
git commit -m "feat(detect): tab selisih varian pola vs roster"
```

---

### Task 8: Verifikasi end-to-end dan dokumentasi

**Files:**
- Modify: `docs/superpowers/specs/2026-11-27-deteksi-varian-roster-design.md` (hanya bila ada penyimpangan saat implementasi)

- [ ] **Step 1: Build server dan jalankan**

Run: `go build -o hris.exe ./cmd/hris`
Expected: sukses. Restart server lokal.

- [ ] **Step 2: Jalankan kedua varian (manual, butuh login)**

- Klik **Jalankan Deteksi** untuk periode 25 Sep–24 Okt.
- Klik **Jalankan Deteksi 2**, tunggu `done`.
- Buka **Selisih Varian**: pastikan tabel hanya berisi selisih; cek WAHYUDDIN 2026-09-29 (pola vs roster bisa sama atau berbeda sesuai data).
- Buka **Selisih dengan HR**: pastikan masih memakai run pola.

- [ ] **Step 3: Cek data di DB**

```sql
SELECT mode, status, COUNT(*) FROM att_detect_runs
WHERE work_base_id=? AND pay_period_id=? GROUP BY mode, status;
```

Expected: satu `done` per mode; run sebelumnya pada mode yang sama `superseded`.

- [ ] **Step 4: Commit dokumentasi bila ada perubahan**

```bash
git add docs/superpowers/specs/2026-11-27-deteksi-varian-roster-design.md
git commit -m "docs(detect): perbarui desain varian roster"
```
