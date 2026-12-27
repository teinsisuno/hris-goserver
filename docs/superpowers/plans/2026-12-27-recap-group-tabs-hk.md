# Recap Group Tabs & HK Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tambahkan tab group (config `recap`) yang menyaring tabel/export Resume Kehadiran, dan selaraskan H. Kerja dengan aturan Total Hadir (`att_prepares.hari_kerja` + split period).

**Architecture:** Config tab group disimpan di `attendance_configs` page `recap` dan disunting lewat offcanvas baru. Backend memfilter karyawan memakai snapshot group periode (`employee_period_members.groups`). HK dihitung lewat fungsi inti bersama `overtime_hadir.go`.

**Tech Stack:** Go (chi, GORM/MySQL), Vue 3 (Vite), Excelize.

**Spec:** `docs/superpowers/specs/2026-12-27-recap-group-tabs-hk-design.md`

## Global Constraints

- Migrasi DB manual: `scripts/2026-12-27-att-records-hari-kerja-decimal.sql` + update `internal/provision/sql/schema.sql`.
- Perubahan perilaku tidak menyentuh tab Auto Sync, Hitung Lembur, atau payroll.
- Build frontend wajib `cd web && npm run build` setelah ubah `web/src`.
- Semua test terkait harus lulus.

## Review Focus

- Periode aktif vs selesai (`today <= end_date` = sum; setelahnya = dasar − Σ0,5 + Σ−1).
- Split period memakai hari kerja segmen split (A/B), bukan fixed.
- Nilai −1 tetap mengurangi HK saat mode sum.
- Filter tab memakai snapshot periode, bukan membership live.
- HK pecahan tersimpan tanpa terpotong di Save Resume.

---

### Task 1: Config default `recap` & fungsi HK bersama

**Files:**
- Modify: `internal/modules/attendance/util.go`
- Modify: `internal/modules/attendance/overtime_hadir.go`
- Test: `internal/modules/attendance/overtime_hadir_test.go`

**Interfaces:**
- Produces: `computeTotalHariKerja(period *periodBound, todayStr string, fixedWorkingDay int, splitDays map[string]int, startDate, endDate string, baseOverride *int, sums overtimeHadirSums, legacyHadir int) float64`
- Produces: defaults `recap` memuat `display_group_label` dan `display_tabs`.

- [ ] Tambah test baru di `overtime_hadir_test.go` untuk `computeTotalHariKerja` dengan `baseOverride` (mode selesai memakai override, mode aktif tetap sum).
- [ ] Jalankan test → gagal (fungsi belum ada).
- [ ] Ekstrak inti `computeOvertimeTotalHadir` ke `computeTotalHariKerja`; `computeOvertimeTotalHadir` memanggilnya dengan `nil`. Jika `baseOverride != nil`, basis mode selesai memakai `*baseOverride`.
- [ ] Update `defaultsFor("recap")` di `util.go`: tambah `display_group_label: "MANAJEMEN GAJI"`, `display_tabs: []any{}` (tetap `auto_generate_on_approve: false`).
- [ ] Jalankan `go test ./internal/modules/attendance/ -run TestComputeOvertimeTotalHadir -v` → PASS.

### Task 2: HK di recap & filter group backend

**Files:**
- Modify: `internal/modules/attendance/recap.go`
- Modify: `internal/modules/attendance/exports.go`
- Test: `internal/modules/attendance/recap_hk_test.go` (baru)

**Interfaces:**
- `recapRows(periodID int64, periodStart, periodEnd string, workBaseID int64, search string, departmentID int64, groupCodes []string) []recapRow`
- JSON recap menambah `hk_mode` (`"sum"`/`"base"`) dan `hk_base`; `hari_kerja` pecahan (2 desimal).

- [ ] Test unit `computeRecapHariKerja` (fungsi murni pembungkus `computeTotalHariKerja`) untuk: mode sum dengan −1 dan 0,75; mode base non-split; split; override tepi; `hari_kerja` dibulatkan 2 desimal.
- [ ] Jalankan test → gagal.
- [ ] Di `recap.go`: ubah `HariKerja` jadi `float64`; akumulasi `overtimeHadirSums` dari `prepares` per karyawan dalam window (`windowStartStr..windowEndStr`); tentukan `baseOverride` untuk `joinTail || resignHead` = `countRecapWorkingDays`; hitung HK via `computeRecapHariKerja` (memakai `newOvertimeHadirCalc`-style: periodBounds, today, fixedWorkingDay, `payrollread.SplitDays`). Clamp negatif ke 0, bulatkan 2 desimal.
- [ ] Tambah field `HKMode`/`HKBase` di `recapRow` dan serialisasi `hk_mode`/`hk_base`.
- [ ] Filter `groupCodes`: setelah query employees, bila `len(groupCodes) > 0`, saring dengan `filterEmployeeIDsByGroupCodes(empIDs, h.periodGroupCodesByEmployee(periodID, workBaseID), groupCodes)` sebelum search/dept.
- [ ] `recapList` & `recapExport` baca `q["group_codes[]"]`; `recapSave` kirim `nil`.
- [ ] Jalankan `go test ./internal/modules/attendance/ -run "TestComputeRecapHariKerja" -v` → PASS; `go build ./...`.

### Task 3: Migrasi kolom `att_records.hari_kerja`

**Files:**
- Create: `scripts/2026-12-27-att-records-hari-kerja-decimal.sql`
- Modify: `internal/provision/sql/schema.sql` (baris `att_records.hari_kerja`)
- Modify: `internal/modules/attendance/recap.go` (SQL update `recapSave` tetap jalan dengan float)

**Interfaces:**
- Kolom `att_records.hari_kerja` menjadi `DECIMAL(5,2) NOT NULL DEFAULT '0.00'`.

- [ ] Tulis script `ALTER TABLE att_records MODIFY COLUMN hari_kerja DECIMAL(5,2) NOT NULL DEFAULT '0.00';`
- [ ] Ubah definisi di `schema.sql`.
- [ ] `go test ./internal/modules/attendance/ ./internal/modules/payroll/readservice/` → PASS.

### Task 4: Frontend tab group & pengaturan Recap

**Files:**
- Create: `web/src/Pages/Admin/Attendance/Components/RecapSettingsOffcanvas.vue`
- Modify: `web/src/Pages/Admin/Attendance/Recap/Index.vue`

**Interfaces:**
- Config page `recap`: `{ display_group_label, display_tabs, ...passthrough }`.
- API list/export menerima `group_codes[]`.

- [ ] Buat `RecapSettingsOffcanvas.vue` (pola bagian Group `AutoSyncSettingsOffcanvas.vue`: muat config `recap` + `/api/v1/attendance/manual-sync/groups`, CRUD tab, tempel/lepas kode, simpan PUT dengan passthrough key + `canUpdate('attendance_configs')`).
- [ ] Di `Recap/Index.vue`: tombol Pengaturan, muat config saat mount, `PageTabs` tab group di atas tabel, `activeViewTab` default tab pertama, kirim `group_codes[]` ke fetchList & export, reload saat tab/ganti config.
- [ ] Perbarui teks subtitle/tooltip H. Kerja untuk rumus baru; tampilkan pecahan hingga 2 desimal; tampilkan tooltip beragam untuk `hk_mode`.
- [ ] `cd web && npm run build` → sukses.
- [ ] Verifikasi build Go + test ulang: `go build ./...` dan `go test ./internal/modules/attendance/ ./internal/modules/payroll/readservice/`.
