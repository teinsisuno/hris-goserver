# Inventaris Baseline M7 — Attendance (Kehadiran)

**Tanggal:** 6 Desember 2026
**Paket kerja:** M7-01 (baseline inventory)
**Status:** baseline M7-01 — dieksekusi 6 Desember 2026 pada branch `m7-attendance`; hasil implementasi ada di `docs/rencana-modul-m7-attendance.md` §16. Angka di bawah adalah baseline sebelum perubahan (`master` `b29a977`).
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A (M7 Attendance), `docs/catatanku.md`, `docs/rencana-modul-m6-leave.md` §5–§6 dan §16–§17, `docs/inventaris-m6-leave.md`, `docs/rencana-modul-m4-schedule.md` §5–§6 dan §16, `docs/inventaris-m4-schedule.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, `docs/laporan_konflik_upgrade_v2.md`.
**Cakupan:** `internal/modules/attendance/**`, `internal/modules/detect/**`, route `/api/v1/attendance/*`, tabel kehadiran, permission lama, halaman Admin/Supervisor Attendance, menu/route, serta pemakaian lintas modul (Schedule, Leave, Employee, Payroll, Reports, Dashboard, Settings, Misc).
**Metode:** pembacaan kode Go/Vue, pencocokan route dengan `cmd/routedump` (registrasi route), grep pemakaian lintas modul, serta verifikasi **read-only** pada salinan DB lokal `hris_go` (skema, index, permission, role grant, isi tabel) pada 6 Desember 2026. Tidak ada `ALTER`, `DELETE`, atau penulisan lain ke DB.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Registrasi route backend kehadiran | **61** (54 `attendance` + 7 `detect`; 57 path unik) |
| Halaman frontend Admin | **15 route** (1 redirect, 2 halaman deprecated/duplikat, 1 halaman mock, 2 detail) + 1 partial Settings mock |
| Halaman frontend Supervisor | **8 route** (backend Supervisor belum ada; out of scope M7) |
| Permission lama di DB | **14** (11 dipakai route, **3 tidak punya route**: `manage overtime`, `approve overtime`, `unlock attendances`) |
| Tabel milik M7 (aktif) | **15** |
| Tabel deferred/asing | **1** (`attendance_autologs`, tabel Supervisor yang belum dipakai) |
| Baris `permission_scopes` resource kehadiran | **0** dari 108 baris (27 resource) |
| Grant role untuk permission kehadiran | **36 baris** (tanpa grant langsung user) |
| Baris `att_prepares` | **24.488** |
| Baris `att_raw_logs` | **39.932** |
| Baris `att_manual_detect` | **30.407** |
| Baris `employee_overtime` | **6.386** |
| Baris `att_records` | **206** |
| Baris `att_consecutive_days` | **0** |
| Baris `att_detect_*` | **0** (runs/sessions/profiles/anomalies) |
| Baris `attendance_jobs` | **2** (keduanya `done`) |
| Baris `attendance_configs` | **7** page |
| Baris `overtime_rules` / `overtime_rule_details` / `attendance_calculator_configs` | **3 / 14 / 1** |
| Baris `attendance_autologs` | **0** |
| Kandidat dead/duplikat/orphan/gap | **29 kelompok** (lihat §7) |

---

## 2. Route Backend M7

Mount: `internal/router/router.go:58-59` → `attendance.Mount(r, d)` dan `detect.Mount(r, d)`.
Sumber: `internal/modules/attendance/module.go:27-97` dan `internal/modules/detect/module.go:31-44`. Base path **`/api/v1/attendance`**.

Semua route masih memakai `auth.RequirePermission(...)` (permission string lama), belum V/C/U/D, dan **belum** ada `RequireManagementReadOnly`.

### 2.1 Log, import, dan raw finger (10)

| # | Method | Path | Permission lama | Handler | Kelompok |
|---|--------|------|-----------------|---------|----------|
| 1 | GET | `/logs/cek` | `view attendance logs` | `logsCek` | Cek log |
| 2 | GET | `/logs/raw-finger/periods` | `view attendance logs` | `rawFingerPeriods` | Raw finger |
| 3 | GET | `/logs/raw-finger` | `view attendance logs` | `rawFinger` | Raw finger |
| 4 | GET | `/logs/import/template` | `import attendances` | `importTemplate` | Import |
| 5 | POST | `/logs/import` | `import attendances` | `importStore` | Import |
| 6 | GET | `/logs/import/status/{batch}` | `import attendances` | `importStatus` | Import |
| 7 | GET | `/logs/stats` | `view attendance logs` | `logsStats` | Log |
| 8 | POST | `/logs/import-bin` | `import attendances` | `importBin` | Import legacy `.bin` |
| 9 | GET | `/logs` | `view attendance logs` | `logsIndex` | Log |
| 10 | DELETE | `/logs/batch/{batch}` | `delete attendance logs` | `logsDeleteBatch` | Log |

### 2.2 Prepare, sync, dan manual sync (24)

| # | Method | Path | Permission lama | Handler | Kelompok |
|---|--------|------|-----------------|---------|----------|
| 11 | POST | `/prepare/sync` | `sync attendances` | `prepareSync` | Sync |
| 12 | GET | `/prepare/list` | `view attendances` | `prepareList` | Prepare |
| 13 | GET | `/prepare/stats` | `view attendances` | `prepareStats` | Prepare |
| 14 | GET | `/prepare/overtime-summary` | `view attendances` | `prepareOvertimeSummary` | Lembur |
| 15 | GET | `/prepare/overtime-summary/export` | `export attendances` | `prepareOvertimeSummaryExport` | Lembur |
| 16 | GET | `/prepare/overtime-navigation` | `view attendances` | `prepareOvertimeNavigation` | Lembur |
| 17 | GET | `/prepare/overtime-detail/export` | `export attendances` | `prepareOvertimeDetailExport` | Lembur |
| 18 | GET | `/prepare/overtime-roster/export` | `export attendances` | `prepareRosterExport` | Lembur |
| 19 | POST | `/prepare/lengkapi` | `edit attendances` | `prepareLengkapi` | Lengkapi |
| 20 | POST | `/prepare/lengkapi-jkt` | `edit attendances` | `prepareLengkapiJKT` | Lengkapi |
| 21 | POST | `/prepare/hitung-lembur` | `calculate overtime` | `prepareHitungLembur` | Lembur |
| 22 | POST | `/prepare/hitung-uang-lembur` | `calculate overtime` | `prepareHitungUangLembur` | Lembur |
| 23 | POST | `/prepare/manual-overtime` | `calculate overtime` | `prepareManualOvertime` | Lembur |
| 24 | POST | `/prepare/lock` | `lock attendances` | `prepareLock` | Lock |
| 25 | GET | `/prepare/employee-groups` | `view attendances` | `prepareEmployeeGroups` | Prepare |
| 26 | GET | `/prepare/jobs` | `view attendances` | `jobHistory` | Job |
| 27 | GET | `/prepare/jobs/{id}` | `view attendances` | `jobStatus` | Job |
| 28 | GET | `/manual-sync/data` | `view attendances` | `manualSyncData` | Manual sync |
| 29 | GET | `/manual-sync/employees` | `view attendances` | `manualSyncEmployees` | Manual sync |
| 30 | POST | `/manual-sync/fetch` | `sync attendances` | `manualSyncFetch` | Manual sync |
| 31 | GET | `/manual-sync/groups` | `view attendances` | `manualSyncGroups` | Manual sync |
| 32 | POST | `/manual-sync/save` | `sync attendances` | `manualSyncSave` | Manual sync |
| 33 | POST | `/manual-sync/push-prepare` | `sync attendances` | `manualSyncPushPrepare` | Manual sync |
| 34 | POST | `/manual-sync/lengkapi` | `sync attendances` | `manualSyncLengkapi` | Manual sync |

### 2.3 Audit (7)

| # | Method | Path | Permission lama | Handler |
|---|--------|------|-----------------|---------|
| 35 | POST | `/audit` | `edit attendances` | `auditStart` |
| 36 | GET | `/audit/employees` | `view attendances` | `auditEmployees` |
| 37 | GET | `/audit/{auditId}` | `view attendances` | `auditStatus` |
| 38 | GET | `/audit/{auditId}/results` | `view attendances` | `auditResults` |
| 39 | GET | `/audit/{auditId}/bulk/preview` | `view attendances` | `auditBulkPreview` |
| 40 | POST | `/audit/{auditId}/bulk` | `edit attendances` | `auditBulkApply` |
| 41 | POST | `/audit/row` | `edit attendances` | `auditRow` |

### 2.4 Consecutive, recap, dan configs (13)

| # | Method | Path | Permission lama | Handler | Kelompok |
|---|--------|------|-----------------|---------|----------|
| 42 | GET | `/consecutive` | `view attendances` | `consecutiveList` | Consecutive |
| 43 | GET | `/consecutive/export` | `export attendances` | `consecutiveExport` | Consecutive |
| 44 | GET | `/consecutive/import/status/{batch}` | `manage consecutive days` | `consecutiveImportStatus` | Consecutive |
| 45 | POST | `/consecutive/import` | `manage consecutive days` | `consecutiveImportStore` | Consecutive |
| 46 | POST | `/consecutive` | `manage consecutive days` | `consecutiveStore` | Consecutive |
| 47 | PUT | `/consecutive/{id}` | `manage consecutive days` | `consecutiveUpdate` | Consecutive |
| 48 | DELETE | `/consecutive/{id}` | `manage consecutive days` | `consecutiveDestroy` | Consecutive |
| 49 | GET | `/recap` | `view attendances` | `recapList` | Recap |
| 50 | GET | `/recap/export` | `export attendances` | `recapExport` | Recap |
| 51 | POST | `/recap/save` | `edit attendances` | `recapSave` | Recap |
| 52 | GET | `/configs` | `view attendances` | `configIndex` | Config |
| 53 | GET | `/configs/{page}` | `view attendances` | `configShow` | Config |
| 54 | PUT | `/configs/{page}` | `manage attendance configs` | `configUpdate` | Config |

### 2.5 Detect (7)

Mount: `internal/modules/detect/module.go:31-44`.

| # | Method | Path | Permission lama | Handler |
|---|--------|------|-----------------|---------|
| 55 | GET | `/detect/runs` | `view attendance logs` | `listRuns` |
| 56 | GET | `/detect/runs/{uuid}` | `view attendance logs` | `runStatus` |
| 57 | POST | `/detect/runs` | `edit attendances` | `startRun` |
| 58 | GET | `/detect/sessions` | `view attendance logs` | `detectSessions` |
| 59 | GET | `/detect/sessions/{id}` | `view attendance logs` | `detectSessionDetail` |
| 60 | GET | `/detect/compare` | `view attendances` | `detectCompare` |
| 61 | GET | `/detect/variant-diff` | `view attendance logs` | `variantDiff` |

**Catatan route:**

- Tiga permission tidak punya route: `manage overtime`, `approve overtime`, `unlock attendances`. `lock attendances` dipakai untuk lock dan unlock pada endpoint yang sama (`prepareLock` menerima `lock: true|false`).
- Tidak ada route hapus `att_prepares`; koreksi dilakukan lewat `lengkapi`/audit. `att_raw_logs` dapat dihapus per batch.
- `GET /manual-sync/data` melakukan penulisan (`syncLeaveIDs`) di dalam handler GET.
- `POST /detect/runs` memakai `edit attendances`, bukan permission log.
- Tidak ada route khusus untuk membaca `att_records`, `attendance_jobs` (selain status job), atau `employee_overtime`; modul lain membacanya langsung.

---

## 3. Tabel MySQL

Skema **sudah ada di DB produksi**; ada dua pengecualian yang dibuat aplikasi saat start: `attendance_jobs` (`jobs.go:27-46`) dan `att_detect_*` (`detect/store.go:58-135`). Hasil verifikasi read-only `hris_go`:

| Tabel | Pemilik wajar | Kunci/index penting | Baris |
|-------|---------------|---------------------|------:|
| `att_prepares` | Attendance | PK `id`; UNIQUE `(employee_id,date)`, `uuid`; index `date`, `status`, `review_status`, `is_locked`, `periode_start`, `periode_end` | 24.488 |
| `att_raw_logs` | Attendance | PK `id`; UNIQUE `uuid`; index `employee_code`, `scan_datetime`, `import_batch`, `is_processed` | 39.932 |
| `att_records` | Attendance | PK `id`; UNIQUE `(employee_id,pay_period_id,segment)`, `uuid`; index `tanggal_transaksi` | 206 |
| `att_manual_detect` | Attendance | PK `id`; UNIQUE `(employee_id,date)`, `uuid`; index `status`, `roster_id`, `leave_id` | 30.407 |
| `att_consecutive_days` | Attendance | PK `id`; UNIQUE `uuid`; index `(employee_id,start_date)`, `(type,start_date)` | 0 |
| `att_detect_runs` | Attendance (detect) | PK `id`; UNIQUE `uuid`; index `(work_base_id,pay_period_id,status)`, `created_at` | 0 |
| `att_detect_sessions` | Attendance (detect) | PK `id`; UNIQUE `(run_id,employee_id,work_date,seq)`, `uuid`; index `(run_id,work_date)`, `(run_id,employee_id)` | 0 |
| `att_detect_profiles` | Attendance (detect) | PK `id`; UNIQUE `(run_id,employee_id)` | 0 |
| `att_detect_anomalies` | Attendance (detect) | PK `id`; index `(run_id,code)`, `session_id` | 0 |
| `attendance_jobs` | Attendance | PK `id`; UNIQUE `uuid`; index `(type,status,work_base_id,start_date,end_date)` | 2 |
| `attendance_configs` | Attendance | PK `id`; UNIQUE `page`, `uuid`; FK `updated_by` | 7 |
| `overtime_rules` | Attendance | PK `id`; UNIQUE `code`, `uuid`; FK `created_by/updated_by` | 3 |
| `overtime_rule_details` | Attendance | PK `id`; UNIQUE `uuid`; FK `overtime_rule_id`, `created_by/updated_by` | 14 |
| `attendance_calculator_configs` | Attendance | PK `id`; UNIQUE `uuid`; index `is_active`; FK `work_pattern_id` | 1 |
| `employee_overtime` | Attendance | PK `id`; UNIQUE `(employee_id,pay_periode_id,date)`, `uuid`; index `autolog_id`, `(pay_periode_id,employee_id)` | 6.386 |
| `attendance_autologs` | Supervisor (deferred) | Tidak ada kode Go/Vue yang menulis/membaca; 0 baris | 0 |

**Tabel/group bersama:**

| Tabel/group | Pemilik | Pemakaian Attendance | Catatan |
|-------------|---------|----------------------|---------|
| `employees`, `employee_work_histories`, `employee_period_members`, `employee_salaries`, `employee_contracts` | Employee (M3) | Read-only | Karyawan, penempatan, Karyawan Periode, gaji untuk uang lembur |
| `employee_group_masters`, `employee_group_members` | Employee (M3) | Read-only | Group filter, audit exclusion, overtime bucket |
| `employee_groups` | Employee (legacy) | Read-only | Masih dibaca `prepareEmployeeGroups`; wajib dipensiunkan di M7 |
| `pay_periods` | Payroll (M11) | Read-only | Rentang periode, validasi |
| `pay_records` | Payroll (M11) | **Belum dibaca** | Lock payroll belum dicek oleh modul kehadiran |
| `sch_employee_shift_rosters`, `sch_shifts`, `sch_work_patterns`, `sch_holidays`, `sch_working_calendars` | Schedule (M4) | Read-only langsung | Kandidat dipindah ke `schedule.Service` |
| `leave_requests`, `leave_request_days`, `leave_types`, `leave_periods` | Leave (M6) | Read-only langsung | Kandidat dipindah ke `leave.ReadService` |
| `konstanta` | MasterData (M1) | Read-only langsung | `shiftFamily` membaca grup `shift_external_code` |
| `page_settings` | Platform | Read-only langsung | Policy lembur `admin.attendance.overtime-calculation` |
| `payroll_configs` | Payroll (M11) | Read-only langsung | `attendance_overtime_setting` (tidak ada baris di DB lokal) |
| `system_settings` | MasterData/Payroll | Read-only langsung | `fixed_working_day` dari `key='payroll_config'` |
| `work_bases`, `departments`, `positions` | Org (M2) | Read-only | Validasi/nama |
| `users` | Org (M2) | Read-only (FK audit) | `created_by`/`updated_by` |

**Temuan skema:**

- `att_prepares` sudah punya unique `(employee_id,date)`; duplikat 0.
- `att_manual_detect` sudah punya unique `(employee_id,date)`; duplikat 0.
- `employee_overtime` sudah punya unique `(employee_id,pay_periode_id,date)`; duplikat 0.
- `att_records` punya unique `(employee_id,pay_period_id,segment)`, tetapi **semua 206 baris ber-`segment` NULL**; di MySQL, NULL tidak saling bentrok sehingga unique itu tidak efektif untuk baris NULL. `recapSave` mengandalkan SELECT sebelum INSERT, bukan constraint.
- `att_raw_logs` tidak punya unique `(employee_code,scan_datetime)`; dedupe dilakukan di aplikasi (`insertImportRecords`). Duplikat saat ini 0.
- `att_raw_logs.is_processed` **selalu 0** pada 39.932 baris; tidak ada kode yang men-set ke 1. Kolom ini praktis dead state.
- `attendance_autologs` 0 baris dan tidak direferensikan kode Go/Vue; kemungkinan tabel Supervisor yang belum dibangun.
- `attendance_jobs` dan `att_detect_*` dibuat oleh aplikasi (`CREATE TABLE IF NOT EXISTS`), bukan skrip migrasi. Tidak ada DDL runner otomatis.
- Tidak ada kolom `work_base_id` pada tabel kehadiran; work base adalah lensa Karyawan Periode/penempatan, bukan atribut baris.
- `att_prepares` tidak punya kolom `updated_by`; jejak perubahan hanya `locked_by` dan `notes`. Audit perubahan status tidak tersimpan.

---

## 4. Permission Lama dan Role

Hasil `SELECT` pada `hris_go` untuk permission inti kehadiran (ID 72–85):

| ID | Permission | Dipakai route | Pemetaan generik saat ini | Catatan |
|----|------------|---------------|---------------------------|---------|
| 72 | `view attendances` | Ya | `attendances` V | |
| 73 | `import attendances` | Ya | `attendances` C | Akan dipetakan ke `attendance_logs` C di M7 |
| 74 | `edit attendances` | Ya | `attendances` U | Prepare, audit, detect run |
| 75 | `export attendances` | Ya | `attendances` V | Ekspor |
| 76 | `view attendance logs` | Ya | `attendance_logs` V | |
| 77 | `delete attendance logs` | Ya | `attendance_logs` D | Hapus batch raw log |
| 78 | `sync attendances` | Ya | `attendances` C | Sync dan manual sync |
| 79 | `lock attendances` | Ya | `attendances` U | Lock **dan** unlock |
| 80 | `unlock attendances` | **Tidak** | `attendances` U | Tidak ada route yang membedakan unlock |
| 81 | `manage overtime` | **Tidak** | `overtime` All | Hanya dipakai route frontend mock `/admin/attendance/overtime` |
| 82 | `approve overtime` | **Tidak** | `overtime` U | Tidak ada route approval |
| 83 | `calculate overtime` | Ya | `overtime` C | Hitung lembur, hitung uang, manual overtime |
| 84 | `manage consecutive days` | Ya | `consecutive_days` All | CRUD + import |
| 85 | `manage attendance configs` | Ya | `attendance_configs` All | Config page |

**Role grant (`role_has_permissions`):**

| Role | Permission kehadiran inti |
|------|---------------------------|
| `superadmin` (id 1) | 14 (semua) |
| `hrmanager` (id 2) | 14 (semua) |
| `hr_ast` (id 3) | `view attendance logs`, `view attendances`, `export attendances`, `calculate overtime` |
| `hrbranch` (id 4) | `view attendances` + permission Supervisor |
| `hrb_ast` (id 5) | `view attendances` + permission Supervisor |
| `manajemen` (id 6) | `view attendance logs`, `view attendances` + permission Supervisor |
| `adm_manager` (id 7) | **tidak ada** |
| `management` (id 8, role M2) | **tidak ada** |

**Temuan permission:**

- `permission_scopes` **belum punya satu pun baris resource kehadiran**; hanya `rosters` (M4) yang ada. Permission kehadiran masih masuk kategori `deferred` karena resource belum ada di katalog.
- Tidak ada grant langsung di `model_has_permissions`; seluruh akses berasal dari role.
- `management` (English) tidak akan melihat menu Kehadiran sampai superadmin memberi V lewat User Management (konsekuensi model tanpa fallback).
- `manage overtime`, `approve overtime`, dan `unlock attendances` tidak punya route. Dua yang pertama hanya punya jejak di halaman mock/rencana approval.
- `import attendances` secara generik memetakan ke `attendances` C, bukan `attendance_logs` C. M7 perlu pemetaan eksplisit agar import log tidak memberi hak sync prepare.
- `export attendances` memetakan ke V. Dengan model M6 (ekspor = View), role yang hanya punya V (mis. `manajemen`) akan ikut bisa mengekspor. Perlu keputusan apakah M7 mempertahankan paritas lama dengan resource `attendance_export` atau mengikuti precedent Leave.

---

## 5. Halaman Frontend

### 5.1 Route Admin

Sumber: `web/src/router/index.js:194-208`. Semua route memakai nama `attendance.*` dan permission lama di `ROUTE_PERMISSIONS` (`web/src/router/index.js:361-375`).

| Halaman | Route | Komponen | Permission route lama | Status |
|---------|-------|----------|-----------------------|--------|
| Resume Kehadiran | `/admin/attendance/recap` | `Pages/Admin/Attendance/Recap/Index.vue` | `view attendances` | Aktif |
| Import Log | `/admin/attendance/import` | `Pages/Admin/Attendance/LogImport.vue` | `import attendances` | Aktif |
| Cek Log Kehadiran | `/admin/attendance/cek-log` | `Pages/Admin/Attendance/CekLog.vue` | `view attendance logs` | Aktif; tanpa menu, dibuka dari Import |
| Preview Raw Finger | `/admin/attendance/raw-finger` | `Pages/Admin/Attendance/RawFinger/Index.vue` | `view attendance logs` | Aktif |
| Deteksi Kehadiran | `/admin/attendance/deteksi` | `Pages/Admin/Attendance/Deteksi/Index.vue` | `view attendance logs` | Aktif |
| Roster | `/admin/attendance/roster` | redirect `/admin/schedule/roster` | `view rosters` | Redirect M4 |
| Sync Kehadiran | `/admin/attendance/sync` | `Pages/Admin/Attendance/SyncKehadiran.vue` | `sync attendances` | Aktif |
| Hasil Audit Kehadiran | `/admin/attendance/audit` | `Pages/Admin/Attendance/Audit/Index.vue` | `edit attendances` | Aktif; dibuka dari Sync |
| Manual Sync | `/admin/attendance/manual-sync` | `Pages/Admin/Attendance/ManualSync.vue` | `sync attendances` | Aktif |
| Lembur | `/admin/attendance/overtime` | `Pages/Admin/Attendance/Overtime/Index.vue` | `manage overtime` | **Mock penuh** (data hardcoded) |
| Perhitungan Lembur | `/admin/attendance/overtime-calculation` | `Pages/Admin/Attendance/OvertimeCalculation/Index.vue` | `calculate overtime` | **DEPRECATED** (komentar file) |
| Detail Perhitungan Lembur | `/admin/attendance/overtime-calculation/:id` | `Pages/Admin/Attendance/OvertimeCalculation/Detail.vue` | `calculate overtime` | **DEPRECATED** |
| Hitung Lembur dan UM | `/admin/attendance/hitung-lembur-dan-um` | `Pages/Admin/Attendance/HitungLemburDanUm/Index.vue` | `calculate overtime` | Aktif (pengganti) |
| Detail Hitung Lembur dan UM | `/admin/attendance/hitung-lembur-dan-um/:id` | `Pages/Admin/Attendance/HitungLemburDanUm/Detail.vue` | `calculate overtime` | Aktif |
| Consecutive Day | `/admin/attendance/consecutive` | `Pages/Admin/Attendance/Consecutive/Index.vue` | `manage consecutive days` | Aktif |

### 5.2 Menu Admin

Sumber: `web/src/Layouts/Admin/Sidebar.vue:94-107`. Grup **Kehadiran** hanya menampilkan 8 item:

- Import Kehadiran (`import attendances`)
- Manual Sync (`sync attendances`)
- Sync Kehadiran (`sync attendances`)
- Hitung Lembur dan UM (`calculate overtime`)
- Resume Kehadiran (`view attendances`)
- Consecutive Day (`manage consecutive days`)
- Raw Finger (`view attendance logs`)
- Deteksi Kehadiran (`view attendance logs`)

Item **tidak ada di menu** tetapi route tetap aktif: Cek Log, Audit, Lembur (mock), Perhitungan Lembur (deprecated), Detail. Audit/Cek Log memang dibuka dari halaman lain; Lembur/Perhitungan Lembur hanya bisa diakses lewat URL atau tautan mock.

Tab **Pengaturan → Absensi & Lembur** (`web/src/Pages/Admin/Settings/Index.vue:18`) memakai `Pages/Admin/Settings/Partials/AttendanceSettings.vue`. Komponen ini **mock penuh**: nilai `08:00/17:00/30/4` hardcoded, `save()` hanya mengubah state lokal (`AttendanceSettings.vue:13-46`). Tombol “Ke Menu” mengarah ke halaman Lembur mock.

### 5.3 Route Supervisor (out of scope M7)

Sumber: `web/src/router/index.js:284-291`, `web/src/Layouts/Supervisor/Sidebar.vue:65-74`. Delapan route memanggil endpoint `/api/v1/supervisor/attendance/*` yang **belum ada di backend**:

| Halaman | Route | Endpoint yang dipanggil |
|---------|-------|-------------------------|
| Data Absensi | `/supervisor/attendance` | `/api/v1/supervisor/attendance/absensi*` |
| Detail Autolog | `/supervisor/attendance/autolog/:id` | `/api/v1/supervisor/attendance/absensi/*` |
| Import | `/supervisor/attendance/import` | `/api/v1/supervisor/attendance/import` |
| Sync Kehadiran | `/supervisor/attendance/sync` | tidak ada panggilan API (stub) |
| Lembur Staf | `/supervisor/attendance/overtime` | `/api/v1/supervisor/attendance/lembur-staf*` |
| Rekap Absensi | `/supervisor/attendance/recap` | `/api/v1/supervisor/attendance/rekap-absensi*` |
| Snapshot | `/supervisor/attendance/snapshot` | `/api/v1/supervisor/attendance/snapshoot*` |
| Roster Autolog | `/supervisor/attendance/roster` | `/api/v1/supervisor/attendance/roster*` |

M7 **tidak** membangun backend Supervisor. Halaman ini tetap deferred sampai fase Supervisor; jangan mengubah arsitekturnya.

### 5.4 Endpoint yang Dipakai Halaman Admin

Sumber: grep `web/src/Pages/Admin/Attendance/**` dan `web/src/Pages/Admin/Settings/Partials/AttendanceSettings.vue`.

| Halaman | Endpoint utama |
|---------|----------------|
| LogImport | `POST /logs/import`, `GET /logs/import/status/{batch}`, `GET /logs/import/template` |
| CekLog | `GET /logs/cek?date=` |
| RawFinger | `GET /logs/raw-finger/periods`, `GET /logs/raw-finger` |
| SyncKehadiran | `GET /prepare/list`, `/prepare/stats`, `/prepare/employee-groups`, `/prepare/jobs/{id}`, `POST /prepare/sync`, `/prepare/lengkapi`, `/prepare/lengkapi-jkt`, `/prepare/lock`, `POST /audit`, `GET /audit/employees`, `GET /audit/{id}`, `POST /audit/row`, `GET/PUT /configs/sync-kehadiran` |
| Audit | `GET /audit/{id}`, `/audit/{id}/results`, `/audit/{id}/bulk/preview`, `POST /audit/{id}/bulk`, `POST /prepare/lengkapi`, `GET /leave/types?active_only=1` |
| ManualSync | `GET /manual-sync/data`, `/manual-sync/employees`, `/manual-sync/groups`, `POST /manual-sync/fetch`, `/manual-sync/save`, `/manual-sync/push-prepare`, `/manual-sync/lengkapi`, `GET/PUT /configs/manual-sync` |
| Deteksi | `GET /logs/raw-finger/periods`, `GET/POST /detect/runs`, `GET /detect/runs/{uuid}`, `GET /detect/sessions`, `/detect/sessions/{id}`, `GET /detect/compare`, `GET /detect/variant-diff` |
| Recap | `GET /recap`, `/recap/export`, `POST /recap/save`, `GET/PUT /configs/recap` |
| Consecutive | `GET/POST /consecutive`, `PUT/DELETE /consecutive/{id}`, `GET /consecutive/export`, `POST /consecutive/import`, `GET /consecutive/import/status/{batch}`, `GET /payroll/periods`, `GET /leave/periods`, `GET /employees/options` |
| HitungLemburDanUm | `GET /payroll/periods`, `GET /prepare/overtime-summary`, `/prepare/overtime-navigation`, `POST /prepare/hitung-lembur`, `/prepare/hitung-uang-lembur`, `GET /prepare/overtime-summary/export`, `/prepare/overtime-roster/export`, `/prepare/overtime-detail/export`, `POST /prepare/manual-overtime`, `GET /prepare/list`, `/prepare/jobs/{id}`, `GET /settings/employee-data/groups`, `GET /employees` |
| OvertimeCalculation (deprecated) | Sama dengan HitungLemburDanUm + `GET/PUT /payroll/configs/attendance_overtime_setting` |
| Overtime (mock) | **Tidak ada**; seluruh data hardcoded |
| AttendanceSettings (mock) | **Tidak ada**; seluruh data hardcoded |

### 5.5 Gap Permission Frontend

| Lokasi | Masalah |
|--------|---------|
| `router/index.js:361-375` | Semua route kehadiran memakai permission string lama; belum `meta.resource`/`meta.scope`. |
| `router/index.js:368` | Route Audit memakai `edit attendances`; user V-only tidak bisa melihat hasil audit. |
| `router/index.js:367,369` | Route Sync/Manual Sync memakai `sync attendances` (C); user V-only tidak bisa melihat halaman. |
| `Sidebar.vue:98-105` | Item menu memakai `permission`, bukan `resource`/`scope`. |
| `SyncKehadiran.vue:667` | `canLengkapiJkt = permission.can('edit attendances')`; tombol lain tidak digating. |
| `ManualSync.vue:428` | Hanya `canSync`; tombol per aksi lain tidak dibedakan. |
| `Deteksi/Index.vue:320` | Memakai `permission.can('view attendances')` untuk tombol, bukan scope. |
| `Consecutive/Index.vue` | Tidak ada pengecekan permission; tombol create/edit/delete/import selalu tampil. |
| `HitungLemburDanUm/Components/SettingsOffcanvas.vue:62-63` | `canView`/`canEdit` memakai string lama; `canEdit` harus `attendance_configs` U. |
| `HitungLemburDanUm/Detail.vue:247` | `canEdit` memakai `calculate overtime` string lama. |
| `AttendanceSettings.vue:13-46` | Tidak ada permission; mock state. |

### 5.6 Halaman Mock/Deprecated yang Terverifikasi

| ID | Lokasi | Temuan |
|----|--------|--------|
| M7-U1 | `Pages/Admin/Attendance/Overtime/Index.vue:164-291` | Halaman Lembur mock: `overtimeRecords` hardcoded 15 baris, `employeeOptions` hardcoded, approve/reject hanya mengubah state lokal, tidak ada API. |
| M7-U2 | `Pages/Admin/Attendance/OvertimeCalculation/Index.vue:1-2` | Komentar “DEPRECATED — digantikan HitungLemburDanUm”. Route masih terdaftar dan dapat diakses. |
| M7-U3 | `Pages/Admin/Settings/Partials/AttendanceSettings.vue:12-46` | Pengaturan Absensi & Lembur mock; `save()` tidak memanggil API. |
| M7-U4 | `Pages/Admin/Attendance/Consecutive/Index.vue:12-28` | Tombol mutasi tidak memakai `canCreate/canUpdate/canDelete`; melanggar aturan V-only disabled. |
| M7-U5 | `Pages/Admin/Attendance/SyncKehadiran.vue` | Tombol sync/audit/lock/lengkapi tidak semuanya disabled saat V-only; halaman juga dapat memulai job tulis. |

---

## 6. Pemakaian Lintas Modul

### 6.1 Pembaca tabel kehadiran dari luar modul

| Modul | Berkas | Tabel | Operasi |
|-------|--------|-------|---------|
| Payroll | `internal/modules/payroll/gaji.go:120-131` | `att_prepares` | LM/lembur per karyawan untuk gaji on-the-fly |
| Reports | `internal/modules/reports/handlers_kehadiran.go:64` | `att_prepares` | Laporan kehadiran |
| Reports | `internal/modules/reports/handlers_uang_makan.go:346` | `att_prepares` | Uang makan |
| Reports | `internal/modules/reports/legacy.go:23,174,370` | `att_prepares` | Laporan lembur legacy |
| Reports | `internal/modules/reports/handlers_rekap_gaji.go:216`, `service.go:80` | `employee_overtime` | Rekap gaji/lembur |
| Dashboard | `internal/modules/dashboard/module.go:451`, `statistik.go:68,122,183,229,246,262` | `att_prepares` | Statistik kehadiran |
| Misc | `internal/modules/misc/mobile.go:193` | `att_prepares` | Mobile attendance |
| Employees | `internal/modules/employees/workhistory_service.go:925-928` | `att_prepares`, `att_manual_detect`, `att_records`, `att_consecutive_days` | Guard pergerakan/pengakhiran: cek apakah karyawan punya data kehadiran |
| Settings | `internal/modules/settings/cekJadwal.go:224` | `att_raw_logs` | Cek jadwal |

Modul di atas **tetap boleh membaca langsung** sampai modulnya masing-masing dimigrasikan (M11/M12), mengikuti aturan M4/M6. Yang disediakan M7 adalah **service baca** agar pemakaian baru tidak menambah query langsung. Payroll dan Employees sebaiknya dipindah ke service M7 dalam paket ini karena keduanya sudah menjadi konsumen produksi.

### 6.2 Penulis lintas modul

| Lokasi | Tabel | Status |
|--------|-------|--------|
| `internal/modules/settings/payroll_configs2.go:199-280` | `overtime_rules`, `overtime_rule_details` | **Pelanggaran kepemilikan**: Settings menulis tabel milik Attendance |
| `internal/modules/settings/payroll_configs2.go:441-506` | `attendance_calculator_configs` | **Pelanggaran kepemilikan**: Settings menulis tabel milik Attendance |
| Selain itu | — | **Tidak ada** modul lain yang menulis tabel kehadiran |

### 6.3 Pembacaan tabel modul lain oleh Attendance

| Tabel | Berkas | Tindakan M7 |
|-------|--------|-------------|
| `sch_employee_shift_rosters`, `sch_shifts`, `sch_work_patterns` | `util.go:733-773`, `audit.go:235-242`, `overtime.go:508-535` | Pindah ke `schedule.Service` (perlu method detail roster/pola) |
| `sch_holidays` | `util.go:871-888` | Pindah ke `schedule.Service.HolidaysInRange` |
| `leave_request_days`, `leave_requests`, `leave_types` | `util.go:898-965`, `manualsync.go:621-668` | Pindah ke `leave.ReadService`; tambah `LeaveRequestID` pada `ApprovedDay` |
| `leave_periods` | `exports.go:478` | Pindah ke `leave.ReadService.PeriodForRange` |
| `konstanta` | `util.go:838-867` | Pindah ke `platform/konstanta.Rows` |
| `page_settings` | `overtime.go:52-57` | Pindah ke `pagesettings.Service.Get` |
| `payroll_configs` | `util.go:445-469` | Migrasi/hentikan; tidak ada baris `attendance_overtime_setting` di DB lokal |
| `system_settings` | `recap.go:62-70` | Pindah ke service Payroll/domain (fixed working day) |
| `employee_groups` (legacy) | `prepare.go:886-896` | Hapus; ganti grouping M3 (`employee_group_masters/members`) |
| `employees`, `employee_work_histories`, `employee_period_members`, `pay_periods` | `util.go:473-698`, `sync.go:173-231`, `recap.go:80-334` | Tetap read-only; gunakan `domain` helper untuk scope baru |

### 6.4 Pemakaian frontend lintas modul

| Berkas | Penggunaan | Catatan |
|--------|------------|---------|
| `Admin/Settings/Partials/AttendanceSettings.vue` | Mock; tautan ke `/admin/attendance/overtime` | Harus diganti/dihapus |
| `Admin/Reports/Kehadiran`, `Admin/Reports/Lembur`, `Admin/Reports/LemburUangMakan` | permission `view reports` | Milik M12; tidak diubah M7 |
| `Admin/Payroll/Configs/Tabs/OvertimeRulesTab.vue`, `CalculatorConfigsTab.vue` | `settings/payroll-configs/overtime|calculator` | Menulis tabel Attendance; pindah ke service M7 |
| `Pages/Supervisor/Attendance/**` | `/api/v1/supervisor/attendance/*` | Backend belum ada; out of scope |

---

## 7. Kandidat Dead/Duplicate/Orphan/Gap

| ID | Temuan | Bukti | Status usulan |
|----|--------|-------|---------------|
| M7-C1 | Resource kehadiran belum ada di katalog RBAC | `internal/auth/catalog.go` (27 resource, tanpa attendance) | Tambah resource M7 |
| M7-C2 | Guard masih `RequirePermission`, belum V/C/U/D + management RO | `attendance/module.go:31-96`, `detect/module.go:34-43` | Ganti seluruh guard |
| M7-C3 | Tiga permission tanpa route | `manage overtime`, `approve overtime`, `unlock attendances` | Retire atau implementasikan |
| M7-C4 | Halaman Lembur mock penuh | `Overtime/Index.vue:164-291` | Hapus route/page/mock |
| M7-C5 | Halaman Perhitungan Lembur deprecated dan duplikat | `OvertimeCalculation/Index.vue:1-2`; route 204-205 | Hapus route/page/detail |
| M7-C6 | Pengaturan Absensi & Lembur mock | `AttendanceSettings.vue:12-46` | Hapus tab atau ganti tautan nyata |
| M7-C7 | Settings menulis `overtime_rules`, `overtime_rule_details`, `attendance_calculator_configs` | `settings/payroll_configs2.go:199-506` | Pindah ke service Attendance |
| M7-C8 | Attendance membaca `payroll_configs` yang tidak punya baris | `util.go:445-469`; DB 0 baris `attendance_overtime_setting` | Hentikan/migrasi ke `attendance_configs` |
| M7-C9 | Attendance membaca `page_settings` langsung | `overtime.go:52-57` | Pakai `pagesettings.Service` |
| M7-C10 | Attendance membaca `konstanta` langsung | `util.go:838-867` | Pakai `platform/konstanta` |
| M7-C11 | Attendance membaca `sch_*` langsung | `util.go:733-888`; `audit.go:235-242` | Pakai `schedule.Service` (perlu method detail) |
| M7-C12 | Attendance membaca `leave_*` langsung | `util.go:898-965`; `manualsync.go:621-668` | Pakai `leave.ReadService`; tambah `LeaveRequestID` |
| M7-C13 | Masih membaca `employee_groups` legacy | `prepare.go:886-896` | Hapus pembacaan legacy |
| M7-C14 | `GET /manual-sync/data` menulis | `manualsync.go:132` → `syncLeaveIDs` | Pindahkan penulisan ke POST atau hitung saat baca |
| M7-C15 | Import status disimpan in-memory | `imports.go:28,30-58,95-99,150-160` | Simpan di `attendance_jobs` |
| M7-C16 | Audit job disimpan in-memory | `audit.go:543-548` | Simpan scope/progress di `attendance_jobs` |
| M7-C17 | `prepareLengkapi` menerima status/employee tanpa validasi periode/membership | `prepare.go:589-723` | Validasi scope + status enum |
| M7-C18 | `recapSave` menelan error `Exec` | `recap.go:509-532` | Transaksi + propagasi error |
| M7-C19 | `syncPeriod` menulis baris per baris tanpa transaksi | `sync.go:325-357` | Transaksi per batch/per hari |
| M7-C20 | `is_processed` raw log selalu 0 | `rawlogs.go`; DB 39.932 baris `0` | Hapus state atau set saat dikonsumsi |
| M7-C21 | `att_records` unique tidak efektif untuk `segment NULL` | skema; 206 baris `NULL` | Normalisasi `segment` + unique |
| M7-C22 | Config update menerima page bebas | `configs.go:43-69` | Allowlist page |
| M7-C23 | Consecutive tidak memvalidasi karyawan/periode/work base | `consecutive.go:41-159` | Validasi scope + overlap |
| M7-C24 | Detect start tidak memvalidasi work base | `detect/runs.go:77-118` | Validasi work base aktif/periode |
| M7-C25 | Belum ada guard lock payroll | `pay_records` tidak dibaca Attendance | Tambah read service Payroll |
| M7-C26 | Route dead/unreferenced | `GET /logs`, `GET /logs/stats`, `POST /logs/import-bin`, `DELETE /logs/batch/{batch}`, `GET /prepare/jobs` | Verifikasi klien lalu expose/hapus |
| M7-C27 | Helper mati | `util.go`: `dateOf`, `approvedPermit`, `periodExists`, `scopedEmployeeIDs`, `idsToAny`, `nullStr`, `nullableDBTime`; `overtime.go`: `groupCodesForLabel` | Hapus setelah grep |
| M7-C28 | DDL di aplikasi | `jobs.go:27-46`; `detect/store.go:58-135` | Pindah ke skrip migrasi/bootstrap |
| M7-C29 | `attendance_autologs` 0 baris, tanpa kode | tabel; tidak ada referensi Go/Vue | Deferred Supervisor; jangan dipakai M7 |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/`scripts/pages.json`, konfirmasi tidak ada klien mobile/desktop, tambahkan route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 8. Temuan Data pada Salinan DB Lokal (Read-Only)

Diambil dari `hris_go` pada 6 Desember 2026. Angka ini adalah **baseline**, bukan data produksi.

| Pemeriksaan | Hasil |
|-------------|-------|
| Duplikat `att_prepares (employee_id,date)` | 0 |
| Duplikat `att_manual_detect (employee_id,date)` | 0 |
| Duplikat `employee_overtime (employee_id,pay_periode_id,date)` | 0 |
| Duplikat `att_records (employee_id,pay_period_id,segment)` | 0 |
| Duplikat `att_raw_logs (pin,scan_datetime)` | 0 |
| `att_prepares` di luar rentang `pay_periods` | 0 |
| `att_prepares` dengan `periode_start/periode_end` tidak sama dengan periode yang memuat tanggal | **690** |
| `att_prepares` terkunci (`is_locked=1`) | 0 |
| Distribusi status `att_prepares` | `hadir` 15.068; `absent` 6.179; `off` 2.007; `lembur` 830; `skt` 155; `ct` 137; `libur` 53; `izn` 44; `cmd` 7; `ctn` 6; `ctm` 2 |
| Distribusi review `att_prepares` | `lengkap` 16.797; `perhatian` 5.886; `cek` 1.394; `under_hour` 408; `tidak_lengkap` 3 |
| `att_raw_logs` `is_processed` | **0 processed / 39.932 unprocessed** |
| Batch import `att_raw_logs` | 6 batch, 4 Nov–2 Des 2026 |
| Distribusi status `att_manual_detect` | `perhatian` 15.064; `draft` 10.094; `lengkap` 5.249 |
| Rentang `employee_overtime` | 25 Okt–24 Nov 2026 (periode 11) |
| `att_records.segment` | 206 baris, semuanya `NULL` |
| `attendance_configs` page | 7: `hitung-lembur-general`, `-group`, `-kalkulasi-ov`, `-rate-um`, `-um-ov`, `manual-sync`, `sync-kehadiran` |
| Baris `page_settings` page key `admin.attendance*` | **0** (memakai default) |
| Baris `system_settings` | **0** (fixed working day memakai fallback 25) |
| Baris `permission_scopes` resource kehadiran | **0** |
| Tabel `attendance_autologs` | 0 |

**Interpretasi:**

1. **Data kehadiran bersih dari duplikat** pada unique key yang sudah ada. Risiko utama bukan duplikat, melainkan validasi scope dan transaksi tulis.
2. **690 baris `att_prepares`** memiliki `periode_start/periode_end` yang tidak cocok dengan periode gaji yang memuat tanggalnya. Ini bisa berasal dari periode yang pernah diubah. Data historis tidak boleh diubah otomatis; cukup dilaporkan.
3. **39.932 raw log berstatus unprocessed** karena tidak ada kode yang men-set `is_processed=1`. UI “processed/unprocessed” saat ini menyesatkan; M7 harus memperbaiki state atau menghapus kolom dari UI.
4. **Status legacy** (`skt`, `ct`, `izn`, `cmd`, `ctn`, `ctm`) masih ada. Normalisasi status harus disetujui pemilik bisnis; jangan menebak arti kode.
5. **`att_records` dengan `segment NULL`** membuat unique index tidak efektif. `recapSave` harus dibuat idempotent secara eksplisit atau skema dinormalisasi.
6. **Tidak ada konfigurasi page_settings/system_settings** di DB lokal; seluruh nilai memakai default kode. Migrasi harus mempertahankan default yang sama.
7. **Deteksi dan consecutive belum pernah dipakai** di DB ini (0 baris); fitur tetap harus diuji dengan data sintetis.

---

## 9. Verifikasi Baseline

Baseline yang sudah dijalankan pada 6 Desember 2026:

```bash
go build ./...                     # lulus
go test ./internal/modules/attendance ./internal/modules/detect ./internal/auth \
  ./internal/platform/dbpolicy ./internal/platform/pagesettings   # lulus
```

Belum dijalankan pada baseline ini:

```bash
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
go run ./cmd/routedump
```

Perbandingan route matriks dan gate penuh dilakukan saat verifikasi G-M7/G-CORE. Inventaris ini belum menjalankan `cmd/routedump`.

**Status:** baseline M7-01 selesai. Rencana teknis ada di `docs/rencana-modul-m7-attendance.md`; eksekusi menunggu review user.
