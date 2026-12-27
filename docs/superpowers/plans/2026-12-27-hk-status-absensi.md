# Penentuan HK dari Jenis Hari, Status, dan Absensi — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** HK (hari_kerja) ditentukan berurutan dari jenis hari → Minggu/holiday → status cuti/izin/sakit → ada/tidaknya jam scan; untuk `hadir`, HK memakai ambang `0` / `0.5` / `1` terhadap `work_hour` efektif hari itu.

**Architecture:** Ubah fungsi murni `computeWorktime` di `internal/modules/attendance/manualsync_worktime.go`. `waktu_kerja`, `overtime`, dan `review_status` tetap dihitung dari jam. UI/config tidak diubah. Auto Sync ikut memakai fungsi yang sama.

**Tech Stack:** Go (chi + GORM/MySQL), Vue 3 (tidak berubah), Go unit + integration test.

**Spec:** `docs/superpowers/specs/2026-12-27-hk-status-absensi-design.md`

## Global Constraints

- Tidak ada perubahan skema database.
- Opsi `worktime_half_day` dan `worktime_tolerance_minutes` tetap ada di UI/config, tetapi tidak lagi memengaruhi HK.
- Format respons API dan konvensi lama tidak berubah.
- Test unit memakai fungsi murni; test integrasi butuh `HRIS_ATT_IT=1` dan database dev.
- Jangan commit `.env`, `dist/`, atau `update-staging/`. Commit hanya jika user meminta.

## Review Focus

- Baris `hadir` dengan `< work_hour / 2` → HK 0; `[work_hour/2, work_hour−120)` → 0.5; `≥ work_hour−120` → 1.
- Baris `hadir` 537 vs 540 menit (work_hour 540) → HK 1, `review_status=under_hour`.
- Hari off/dayoff yang punya scan → `status=off`, HK 0, `perhatian`.
- non-SHIFT Minggu/holiday tanpa scan → `off`, HK 0, `lengkap`; dua scan → `lembur`, HK 0.
- SHIFT holiday tanpa scan → `absent`, HK -1, `perhatian`.
- Leave ITM pada hari kerja yang punya scan → `izin`, HK -1, `lengkap`, waktu/overtime 0.
- Satu scan saja pada hari kerja → `off`, HK 0, `perhatian`.

---

### Task 1: Urutan aturan HK dan ambang 0/0.5/1 di `computeWorktime`

**Files:**
- Modify: `internal/modules/attendance/manualsync_worktime.go`
- Test: `internal/modules/attendance/manualsync_worktime_test.go`

**Interfaces:**
- Consumes: `computeWorktime(in worktimeInput, cfg worktimeConfig) worktimeResult`
- Produces: `computeWorktime` dengan urutan keputusan baru; `hariKerjaForHadir(raw, workHour int) float64`; helper `worktimeScanResult(in worktimeInput, cfg worktimeConfig, day worktimeDayKind) (raw, overtime, workHour int, review string)`.

- [ ] **Step 1: Update test unit untuk aturan baru (failing)**

Di `manualsync_worktime_test.go`:
- Kasus `half day 239` → `wantHari: 0`.
- Kasus `toleransi setengah hari` (raw 230, workHour 480) → `wantHari: 0`.
- Kasus `non half day 479`, `under hour`, `rule_1 terlambat melebihi toleransi`, `rule_2 tidak memakai late` → `wantHari: 1`.
- Kasus `half day batas 240` tetap `0.5`; `half day 480` tetap `1`; `toleransi under`, `toleransi penuh` tetap `1`.

Tambah kasus tabel:

```go
{
    name: "hadir 537 dari 540 tetap HK 1",
    in:   day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 16:57:00") }),
    wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 537, wantOvertime: 0,
},
{
    name: "ambang bawah 269 dari 540 HK 0",
    in:   day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 12:29:00") }),
    wantStatus: "hadir", wantHari: 0, wantReview: "under_hour", wantWaktu: 269, wantOvertime: 0,
},
{
    name: "ambang setengah 270 dari 540 HK 0.5",
    in:   day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 12:30:00") }),
    wantStatus: "hadir", wantHari: 0.5, wantReview: "under_hour", wantWaktu: 270, wantOvertime: 0,
},
{
    name: "ambang atas 419 dari 540 HK 0.5",
    in:   day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 14:59:00") }),
    wantStatus: "hadir", wantHari: 0.5, wantReview: "under_hour", wantWaktu: 419, wantOvertime: 0,
},
{
    name: "ambang atas 420 dari 540 HK 1",
    in:   day(func(i *worktimeInput) { i.WorkHourMinutes = 540; i.CheckOut = wtTime(t, date+" 15:00:00") }),
    wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 420, wantOvertime: 0,
},
{
    name: "Sabtu 179 dari 360 HK 0",
    in:   day(func(i *worktimeInput) { i.WorkHourMinutes = 360; i.CheckOut = wtTime(t, date+" 10:59:00") }),
    wantStatus: "hadir", wantHari: 0, wantReview: "under_hour", wantWaktu: 179, wantOvertime: 0,
},
{
    name: "Sabtu 180 dari 360 HK 0.5",
    in:   day(func(i *worktimeInput) { i.WorkHourMinutes = 360; i.CheckOut = wtTime(t, date+" 11:00:00") }),
    wantStatus: "hadir", wantHari: 0.5, wantReview: "under_hour", wantWaktu: 180, wantOvertime: 0,
},
{
    name: "Sabtu 240 dari 360 HK 1",
    in:   day(func(i *worktimeInput) { i.WorkHourMinutes = 360; i.CheckOut = wtTime(t, date+" 12:00:00") }),
    wantStatus: "hadir", wantHari: 1, wantReview: "under_hour", wantWaktu: 240, wantOvertime: 0,
},
{
    name: "dayoff dengan scan",
    in:   day(func(i *worktimeInput) { i.IsDayoff = true }),
    wantStatus: "off", wantHari: 0, wantReview: "perhatian", wantWaktu: 0, wantOvertime: 0,
},
{
    name: "non-SHIFT Minggu hanya satu scan",
    in:   day(func(i *worktimeInput) { i.IsSunday = true; i.CheckOut = nil }),
    wantStatus: "off", wantHari: 0, wantReview: "perhatian",
},
{
    name: "SHIFT holiday tanpa scan",
    in:   worktimeInput{Date: date, EmployeeType: "SHIFT", IsHoliday: true},
    wantStatus: "absent", wantHari: -1, wantReview: "perhatian",
},
{
    name: "leave ITM ada scan",
    in:   day(func(i *worktimeInput) { i.LeaveCode = "ITM" }),
    wantStatus: "izin", wantHari: -1, wantReview: "lengkap",
},
{
    name: "non-SHIFT Minggu ada scan lembur",
    in:   day(func(i *worktimeInput) { i.IsSunday = true }),
    wantStatus: "lembur", wantHari: 0, wantReview: "lengkap", wantWaktu: 540, wantOvertime: 60,
},
```

- [ ] **Step 2: Jalankan test unit, pastikan gagal**

Run: `go test ./internal/modules/attendance/ -run 'TestComputeWorktime' -v`
Expected: FAIL (baris hadir kurang menit masih `-1`, ambang baru belum diterapkan).

- [ ] **Step 3: Implementasi urutan keputusan dan ambang baru**

Di `manualsync_worktime.go`:
1. Ganti `hariKerjaForHadir` dengan:

```go
// hariKerjaForHadir: < work_hour/2 → 0; < work_hour−120 → 0.5; selain itu 1.
func hariKerjaForHadir(raw, workHour int) float64 {
    if workHour <= 0 {
        workHour = defaultWorkHourMinutes
    }
    if raw < workHour/2 {
        return 0
    }
    if raw < workHour-120 {
        return 0.5
    }
    return 1
}
```

2. Tambah helper perhitungan jam untuk baris yang punya dua scan:

```go
func worktimeScanResult(in worktimeInput, cfg worktimeConfig, day worktimeDayKind) (raw, overtime, workHour int, review string) {
    workHour = in.WorkHourMinutes
    if workHour <= 0 {
        workHour = defaultWorkHourMinutes
    }
    late := lateMinutes(in.CheckIn, in.ScheduleIn, cfg.LateTolerance)
    rule := selectWorktimeRule(cfg, in.EmployeeType, in.Family)
    raw = rawWorkMinutes(rule, in.CheckIn, in.CheckOut, in.ScheduleIn, late)
    overtime = overtimeMinutes(rule, raw, workHour, late, day)
    if cfg.RoundingTolerance > 0 {
        overtime = roundUpInterval(overtime, 30, cfg.RoundingTolerance-1)
    }
    review = reviewStatusForComplete(raw, workHour)
    return raw, overtime, workHour, review
}
```

3. Susun ulang `computeWorktime` berurutan:
   - `shift := strings.EqualFold(strings.TrimSpace(in.EmployeeType), "SHIFT")`
   - `hasIn, hasOut := in.CheckIn != nil, in.CheckOut != nil`
   - `day := worktimeDayKindFor(in.Date, in.IsSunday, in.IsHoliday)`
   - **Langkah 1 (dayoff)**: `in.IsDayoff` → `Status="off"`, `HariKerja=0`, `ReviewStatus="lengkap"`; bila `hasIn || hasOut` → `"perhatian"`; `WaktuKerja`/`Overtime` tetap 0; return.
   - **Langkah 2 (Minggu/holiday)**: `lemburDay := (shift && in.IsHoliday) || (!shift && (in.IsHoliday || in.IsSunday))`.
     - Bila `lemburDay` dan `hasIn && hasOut`: `raw, overtime, _, review := worktimeScanResult(...)`; `Status="lembur"`, `HariKerja=0`, `WaktuKerja=raw`, `Overtime=overtime`, `ReviewStatus=review`; return.
     - Bila `lemburDay` dan `!shift`: `off`/0/`lengkap`, atau `perhatian` bila `hasIn || hasOut`; return.
     - Bila `lemburDay` dan `shift`: `hasIn || hasOut` → `off`/0/`perhatian`; selain itu → `absent`/-1/`perhatian`; return.
     - SHIFT pada Minggu non-holiday lanjut ke langkah 3.
   - **Langkah 3 (leave)**: logika kode `ITM`/`IMT`/`IPA`/`SKT`/default persis seperti sekarang; `ReviewStatus="lengkap"`; `WaktuKerja`/`Overtime` 0; return.
   - **Langkah 4 (scan)**:
     - `hasIn && hasOut`: `raw, overtime, workHour, review := worktimeScanResult(...)`; `Status="hadir"`, `HariKerja=hariKerjaForHadir(raw, workHour)`, `WaktuKerja=raw`, `Overtime=overtime`, `ReviewStatus=review`; return.
     - `hasIn || hasOut`: `off`/0/`perhatian`; return.
     - selain itu: `absent`/-1/`perhatian`; return.

Biarkan `worktimeConfig.HalfDay` dan `WorktimeTolerance` tetap ada (tidak dipakai) dan `worktimeConfigFromPage` tidak diubah.

- [ ] **Step 4: Jalankan test unit, pastikan lulus**

Run: `go test ./internal/modules/attendance/ -run 'TestSelectWorktimeRule|TestComputeWorktime|TestWorktimeRules|TestWorktimeConfigRounding' -v`
Expected: PASS semua.

- [ ] **Step 5: Verifikasi build**

Run: `go build ./...`
Expected: sukses tanpa error.

---

### Task 2: Test integrasi hadir kurang menit + verifikasi penuh

**Files:**
- Test: `internal/modules/attendance/manualsync_worktime_integration_test.go`

**Interfaces:**
- Consumes: `seedWorktimeFixture`, `postWorktime`, `worktimeBody`, `worktimeRow`.
- Produces: `TestManualSyncWorktimeHadirShortStaysHK1`.

- [ ] **Step 1: Tulis test integrasi**

Tambah test baru (fixture memakai pola 8 jam / 480 menit; scan 08:00–16:50 = 470 menit, masuk ambang `≥ work_hour−120`):

```go
func TestManualSyncWorktimeHadirShortStaysHK1(t *testing.T) {
    gdb, h := manualSyncTestHandler(t)
    f := seedWorktimeFixture(t, gdb)

    gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, check_out = ?
        WHERE employee_id = ? AND date = ?`,
        f.date+" 08:00:00", f.date+" 16:50:00", f.selected, f.date)

    body := worktimeBody(f)
    body["employee_ids"] = []int64{f.selected}
    if code, res := postWorktime(t, h, body); code != http.StatusOK || res["success"] != true {
        t.Fatalf("worktime -> %d %v", code, res)
    }

    status, review, hari, waktu, overtime := worktimeRow(t, gdb, f.selected, f.date)
    if !status.Valid || status.String != "hadir" || !review.Valid || review.String != "under_hour" {
        t.Fatalf("status/review = %v/%v, want hadir/under_hour", status, review)
    }
    if !hari.Valid || hari.Float64 != 1 {
        t.Fatalf("hari_kerja = %v, want 1", hari)
    }
    if !waktu.Valid || waktu.Int64 != 470 {
        t.Fatalf("waktu_kerja = %v, want 470", waktu)
    }
    if !overtime.Valid || overtime.Int64 != 0 {
        t.Fatalf("overtime = %v, want 0", overtime)
    }
}
```

- [ ] **Step 2: Jalankan test integrasi terkait**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestManualSyncWorktime|TestAutoSyncWorktime' -v`
Expected: PASS. Bila DB dev tidak siap untuk test tertentu, catat skip-nya.

- [ ] **Step 3: Verifikasi penuh**

Run:
```powershell
go build ./...
go test ./internal/updater/ ./internal/modules/system/ ./internal/config/ ./internal/provision/
go test ./internal/modules/attendance/ -run 'TestSelectWorktimeRule|TestComputeWorktime|TestWorktimeRules'
```
Expected: semua PASS.
