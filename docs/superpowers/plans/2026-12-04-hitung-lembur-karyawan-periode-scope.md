# Hitung Lembur dan UM — Scope Karyawan Periode Implementation Plan

> **For agentic workers:** kerjakan berurutan; setiap task diakhiri `go build ./...`
> dan test paket yang disebut. Gunakan checkbox untuk progres.

**Goal:** Di `/admin/attendance/hitung-lembur-dan-um`, daftar, ekspor, navigasi,
dan job Hitung Lembur hanya memuat anggota `employee_period_members` untuk
periode × work base terpilih; rentang tanggal tetap dipakai untuk agregasi.

**Architecture:** Dua helper menjadi satu-satunya sumber scope —
`overtimeEmployeeIDs` untuk daftar/navigasi/ekspor dan `hitungLemburEmployeeIDs`
untuk job tahap 1 (jalur tanpa periode mempertahankan scope job lama).
Endpoint GET memakai `queryPeriodID` yang sudah ada; `POST hitung-lembur`
memvalidasi `period_id` di body dan meneruskannya ke job. Tanpa `period_id`,
jalur lama dipertahankan.

**Tech Stack:** Go (chi, GORM raw SQL), Vue 3, Vite.

**Spec:** `docs/superpowers/specs/2026-12-04-hitung-lembur-karyawan-periode-scope-design.md`

## Global Constraints

- "Karyawan Periode" = baris `employee_period_members`, bukan
  `employee_work_histories.periode_aktif`.
- `period_id` kosong/absen → perilaku lama tidak berubah.
- `period_id` tidak valid → `422` dengan field `period_id`.
- Group filter tetap irisan, jangan dipindah ke server untuk endpoint ini.
- Test integrasi di-gate `HRIS_ATT_IT=1`; setiap baris seed dibersihkan
  `t.Cleanup` (fixture `seedPushPrepareFixture` sudah begitu).

---

### Task 1: Helper scope + summary & navigation

**Files:**
- Modify: `internal/modules/attendance/util.go` (setelah `employeeIDsInPeriodMembershipRange`)
- Modify: `internal/modules/attendance/overtime.go` (`prepareOvertimeSummary` ~798,
  `prepareOvertimeNavigation` ~972)
- Test: `internal/modules/attendance/overtime_period_scope_integration_test.go` (create)

- [ ] Step 1: Tulis helper `overtimeEmployeeIDs` dengan dua jalur (membership vs legacy).
- [ ] Step 2: `prepareOvertimeSummary` — baca `period_id` lewat `h.queryPeriodID`;
  ganti dua baris `baseIDs` dengan helper.
- [ ] Step 3: `prepareOvertimeNavigation` — sama; validasi 422.
- [ ] Step 4: Test integrasi: summary + navigation dengan/tanpa `period_id`,
  group × periode, dan 422 untuk id tidak valid.

### Task 2: Export rekap & roster

**Files:**
- Modify: `internal/modules/attendance/exports.go` (`prepareOvertimeSummaryExport` ~122,
  `prepareRosterExport` ~318)
- Test: perluas file test Task 1 (status 200 + jumlah baris tidak diverifikasi
  isi xlsx; cukup 422 untuk `period_id` invalid dan 200 untuk valid).

- [ ] Step 1: Baca & validasi `period_id` di kedua export.
- [ ] Step 2: Ganti `ids := employeeIDsInWorkBasePeriod(...)` +
  `intersectIDs(...)` dengan `overtimeEmployeeIDs`.

### Task 3: Job Hitung Lembur

**Files:**
- Modify: `internal/modules/attendance/overtime.go` (`prepareHitungLembur` ~608)
- Modify: `internal/modules/attendance/overtime_engine_job.go` (`runHitungLemburJob` ~112)
- Modify: `internal/modules/attendance/overtime_engine_job_test.go` (3 pemanggilan)

- [ ] Step 1: Body `period_id` divalidasi; `ids` dari helper; `startJob(...periodID...)`.
- [ ] Step 2: `runHitungLemburJob(jobID, start, end, wb, periodID)` memakai helper
  yang sama di dalam job.
- [ ] Step 3: Sesuaikan 3 pemanggilan test lama (kirim `0` = jalur lama).
- [ ] Step 4: Test baru: job dengan `period_id` tidak menyentuh baris non-anggota
  (cek `total` job = baris anggota unlocked saja); `hitungLemburEmployeeIDs`
  mengembalikan anggota saja.

### Task 4: Frontend

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Index.vue`
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Detail.vue`

- [ ] Step 1: `handleCalculate` kirim `period_id`.
- [ ] Step 2: Kedua export kirim `period_id` bila ada.
- [ ] Step 3: `:min`/`:max` input tanggal dari periode terpilih.
- [ ] Step 4: Link Detail + query `period_id`; Detail meneruskan ke navigation
  dan link kembali.
- [ ] Step 5: `npm run build` (atau `npx vite build`) sukses.

### Task 5: Verifikasi

- [ ] `go build ./...`
- [ ] `go vet ./internal/modules/attendance`
- [ ] `go test ./internal/modules/attendance` (non-gated)
- [ ] `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run 'OvertimePeriodScope|HitungLembur' -v`
- [ ] `npm run build` di `web/`
