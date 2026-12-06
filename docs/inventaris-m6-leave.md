# Inventaris Baseline M6 — Leave (Cuti)

**Tanggal:** 6 Desember 2026
**Paket kerja:** M6-01 (baseline inventory)
**Status:** baseline M6-01 — dieksekusi 6 Desember 2026 pada branch `m6-leave`; hasil implementasi ada di `docs/rencana-modul-m6-leave.md` §16. Angka di bawah adalah baseline sebelum perubahan.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A (M6 Leave), `docs/catatanku.md`, `docs/laporan-bug-modul-cuti.md`, `docs/rencana-modul-m5-kasbon.md` §5–§6 dan §16, `docs/inventaris-m5-kasbon.md`, `docs/rencana-modul-m4-schedule.md` §5–§6 dan §16, `docs/inventaris-m4-schedule.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`.
**Cakupan:** `internal/modules/leave/**`, route `/api/v1/leave/*`, tabel cuti, permission lama, halaman Admin/Supervisor Leave, menu/route cuti, serta pemakaian lintas modul (Schedule, Attendance, Payroll, Dashboard, Reports, Misc).
**Metode:** pembacaan kode Go/Vue, pencocokan route dengan `cmd/routedump` (registrasi route), grep pemakaian lintas modul, serta verifikasi **read-only** pada salinan DB lokal `hris_go` (skema, permission, role grant, isi tabel) pada 6 Desember 2026. Tidak ada `ALTER`, `DELETE`, atau penulisan lain ke DB.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Registrasi route backend cuti | **49** (39 path unik) |
| Halaman frontend | **8 halaman Admin** + **5 halaman Supervisor** + 1 partial pengaturan di Admin Settings |
| Permission lama di DB | **9** (8 cuti Admin + 1 cuti Supervisor) |
| Tabel milik M6 | **8** (`leave_types`, `leave_policies`, `leave_periods`, `leave_requests`, `leave_request_days`, `leave_documents`, `leave_change_requests`, `employee_leaves`) |
| Tabel/group bersama yang dibaca/ditulis | `system_settings` (group `leave`), `notifications`, `employees`, `employee_profiles`, `employee_work_histories`, `employee_period_members`, `pay_periods`, `users`, `sch_*` |
| Baris `permission_scopes` resource cuti | **0** dari 43 baris (10 resource) |
| Grant langsung user untuk permission cuti | **0** |
| Penulis tabel cuti dari luar modul | **0** |
| Pembaca tabel cuti dari luar modul | **12 berkas** (Payroll 2, Attendance 5, Dashboard 1, Reports 2, Misc 1, Schedule 1) |
| Kandidat dead/duplikat/orphan/gap | **18 kelompok** |
| Baris `leave_requests` | **1.580** (1.579 approved, 1 cancelled, 0 pending) |
| Baris `leave_request_days` | **1.579** |
| Baris `employee_leaves` | **1.772** (194 accrual, 1.577 usage, 1 adjustment) |
| Baris `leave_types` / `leave_policies` / `leave_periods` | **14 / 4 / 2** |
| Baris `leave_documents` / `leave_change_requests` | **0 / 0** |

---

## 2. Route Backend M6

Mount: `internal/router/router.go:60` → `leave.Mount(r, d)`.
Sumber: `internal/modules/leave/module.go:11-92`. Base path **`/api/v1/leave`**.

Semua route masih memakai `auth.RequirePermission(...)` (permission string lama), belum V/C/U/D, dan **belum** ada `RequireManagementReadOnly`.

| # | Method | Path | Permission lama | Handler | Kelompok |
|---|--------|------|-----------------|---------|----------|
| 1 | GET | `/api/v1/leave/module-settings` | `view leave` | `getModuleSettings` | Pengaturan |
| 2 | PUT | `/api/v1/leave/module-settings` | `manage leave settings` | `updateModuleSettings` | Pengaturan |
| 3 | GET | `/api/v1/leave/types` | `view leave` | `getTypes` | Jenis cuti |
| 4 | POST | `/api/v1/leave/types` | `manage leave types` | `storeType` | Jenis cuti |
| 5 | PUT | `/api/v1/leave/types/{type}` | `manage leave types` | `updateType` | Jenis cuti |
| 6 | DELETE | `/api/v1/leave/types/{type}` | `manage leave types` | `destroyType` | Jenis cuti |
| 7 | GET | `/api/v1/leave/policies` | `view leave` | `getPolicies` | Kebijakan |
| 8 | POST | `/api/v1/leave/policies` | `manage leave settings` | `storePolicy` | Kebijakan |
| 9 | PUT | `/api/v1/leave/policies/{policy}` | `manage leave settings` | `updatePolicy` | Kebijakan |
| 10 | DELETE | `/api/v1/leave/policies/{policy}` | `manage leave settings` | `destroyPolicy` | Kebijakan |
| 11 | GET | `/api/v1/leave/periods` | `view leave` | `getPeriods` | Periode |
| 12 | POST | `/api/v1/leave/periods` | `manage leave settings` | `storePeriod` | Periode |
| 13 | PUT | `/api/v1/leave/periods/{period}` | `manage leave settings` | `updatePeriod` | Periode |
| 14 | DELETE | `/api/v1/leave/periods/{period}` | `manage leave settings` | `destroyPeriod` | Periode |
| 15 | GET | `/api/v1/leave/requests` | `view leave` | `indexRequests` | Pengajuan |
| 16 | POST | `/api/v1/leave/requests` | `manage leave` | `storeRequest` | Pengajuan |
| 17 | POST | `/api/v1/leave/requests/import/preview` | `manage leave` | `importPreview` | Pengajuan |
| 18 | POST | `/api/v1/leave/requests/import` | `manage leave` | `importStore` | Pengajuan |
| 19 | POST | `/api/v1/leave/requests/bulk-approve` | `approve leave` | `bulkApprove` | Pengajuan |
| 20 | POST | `/api/v1/leave/requests/bulk-reject` | `approve leave` | `bulkReject` | Pengajuan |
| 21 | POST | `/api/v1/leave/requests/bulk-cancel` | `cancel leave` | `bulkCancel` | Pengajuan |
| 22 | POST | `/api/v1/leave/requests/approve-print` | `approve leave` | `approveAndPrint` | Pengajuan |
| 23 | GET | `/api/v1/leave/requests/{id}` | `view leave` | `showRequest` | Pengajuan |
| 24 | PUT | `/api/v1/leave/requests/{id}` | `manage leave` | `updateRequest` | Pengajuan |
| 25 | POST | `/api/v1/leave/requests/{id}/approve` | `approve leave` | `approveRequest` | Pengajuan |
| 26 | POST | `/api/v1/leave/requests/{id}/reject` | `approve leave` | `rejectRequest` | Pengajuan |
| 27 | POST | `/api/v1/leave/requests/{id}/cancel` | `cancel leave` | `cancelRequest` | Pengajuan |
| 28 | GET | `/api/v1/leave/requests/{id}/print` | `view leave` | `printForm` | Pengajuan |
| 29 | PATCH | `/api/v1/leave/requests/{id}/tanggal-masuk` | `manage leave` | `updateTanggalMasuk` | Pengajuan |
| 30 | GET | `/api/v1/leave/requests/{id}/documents` | `view leave` | `indexDocuments` | Dokumen |
| 31 | POST | `/api/v1/leave/requests/{id}/documents` | `manage leave` | `storeDocument` | Dokumen |
| 32 | DELETE | `/api/v1/leave/documents/{id}` | `manage leave` | `destroyDocument` | Dokumen |
| 33 | GET | `/api/v1/leave/change-requests` | `view leave` | `indexChangeRequests` | Perubahan cuti |
| 34 | POST | `/api/v1/leave/requests/{id}/change` | `manage leave` | `storeChangeRequest` | Perubahan cuti |
| 35 | POST | `/api/v1/leave/change-requests/{id}/approve` | `approve leave` | `approveChangeRequest` | Perubahan cuti |
| 36 | POST | `/api/v1/leave/change-requests/{id}/reject` | `approve leave` | `rejectChangeRequest` | Perubahan cuti |
| 37 | GET | `/api/v1/leave/balances` | `view leave` | `balances` | Saldo |
| 38 | GET | `/api/v1/leave/employee-balance` | `view leave` | `employeeBalance` | Saldo |
| 39 | GET | `/api/v1/leave/ledger` | `view leave` | `ledgerHistory` | Saldo |
| 40 | POST | `/api/v1/leave/ledger/adjustment` | `manage leave settings` | `storeAdjustment` | Saldo |
| 41 | GET | `/api/v1/leave/accrual/preview` | `generate leave quota` | `accrualPreview` | Kuota |
| 42 | POST | `/api/v1/leave/generate-quota` | `generate leave quota` | `generateQuota` | Kuota |
| 43 | POST | `/api/v1/leave/recap-period` | `manage leave settings` | `recapPeriod` | Kuota |
| 44 | POST | `/api/v1/leave/calibrate` | `manage leave settings` | `calibrate` | Kuota |
| 45 | POST | `/api/v1/leave/normalize-period` | `manage leave settings` | `normalizePeriod` | Kuota |
| 46 | GET | `/api/v1/leave/calendar` | `view leave` | `calendar` | Kalender |
| 47 | GET | `/api/v1/leave/export/requests` | `export leave` | `exportRequests` | Ekspor |
| 48 | GET | `/api/v1/leave/export/requests-pdf` | `export leave` | `exportRequestsPDF` | Ekspor |
| 49 | GET | `/api/v1/leave/export/balances` | `export leave` | `exportBalances` | Ekspor |

**Catatan route:**

- Tidak ada route hapus pengajuan; pembatalan adalah perubahan status (`cancel leave`).
- `GET /requests/{id}/print` mencetak pengajuan pending dengan nomor dokumen yang **tidak disimpan** (lihat P-08).
- Empat route change-request (#33–#36) tidak dipakai frontend dan tabelnya kosong.
- `recap-period` adalah satu-satunya jalur yang memanggil `PeriodService.Close`; `PUT /periods/{period}` masih menerima `status=closed` (lihat G-03).

---

## 3. Tabel MySQL

Skema **sudah ada di DB produksi**; tidak ada DDL di repo. Hasil verifikasi read-only `hris_go`:

| Tabel | Pemilik wajar | Kunci/index penting | Baris |
|-------|---------------|---------------------|------:|
| `leave_types` | Leave | PK `id`; UNIQUE `code`, `uuid`; FK `created_by/updated_by` | 14 |
| `leave_policies` | Leave | PK `id`; UNIQUE `uuid`; FK `leave_type_id` ON DELETE CASCADE | 4 |
| `leave_periods` | Leave | PK `id`; UNIQUE `uuid`; index `(status,start_date)`; status enum `active/recap/closed` | 2 |
| `leave_requests` | Leave | PK `id`; UNIQUE `uuid`; index `(leave_period_id,status)`, `(employee_id,status)`; FK employee/type/period/users; CHECK `json_valid(note)` | 1.580 |
| `leave_request_days` | Leave | PK `id`; **UNIQUE `(employee_id,date)`**, UNIQUE `uuid`; index `(leave_request_id,date)`; FK request ON DELETE CASCADE | 1.579 |
| `leave_documents` | Leave | PK `id`; UNIQUE `uuid`; FK request ON DELETE CASCADE; soft delete | 0 |
| `leave_change_requests` | Leave (usul retire) | PK `id`; UNIQUE `uuid`; FK request ON DELETE CASCADE; status enum | 0 |
| `employee_leaves` | Leave | PK `id`; UNIQUE `uuid`; **UNIQUE `idempotency_key`**; index `(employee_id,leave_type_id,leave_period_id)`, `(reference_type,reference_id)`, `effective_date`; `amount` bertanda | 1.772 |

**Tabel/group bersama:**

| Tabel/group | Pemilik | Pemakaian Leave | Catatan |
|-------------|---------|-----------------|---------|
| `system_settings` group `leave` | Leave (row owner sudah ada di `dbpolicy`) | Settings modul cuti | Saat ini **0 baris**; seluruh nilai memakai default `settingDefs` |
| `notifications` | Platform | Tulis notifikasi anniversary (`notify.go`) | Ditulis langsung dengan `INSERT IGNORE`; bukan tabel milik Leave |
| `employees`, `employee_profiles`, `employee_work_histories`, `employee_period_members` | Employee (M3) | Read-only | Karyawan, gender, masa kerja, cakupan |
| `pay_periods` | Payroll (M11) | Read-only | Cakupan Karyawan Periode pada accrual |
| `users` | Org (M2) | Read-only (FK audit) | `created_by`/`updated_by` |
| `sch_working_calendars`, `sch_holidays`, `sch_employee_shift_rosters`, `sch_work_pattern_details` | Schedule (M4) | Baca langsung di resolver/calendar; tulis roster via service | Kandidat dipindah ke service M4 |

**Temuan skema:**

- `leave_request_days` sudah menjamin satu hari cuti per karyawan per tanggal (unique `employee_id,date`). Overlap dijaga DB dan `assertNoOverlap`.
- `employee_leaves.idempotency_key` sudah unik. `Ledger.Post` tetap menelan semua error insert, bukan hanya duplicate (X-02).
- `employee_leaves.deleted_at` ada, tetapi `Ledger.Calibrate` dan beberapa query tidak konsisten memakainya.
- Tidak ada kolom `work_base_id` pada tabel cuti; work base adalah lensa daftar, bukan atribut baris.
- `leave_periods` tidak punya unique rentang; dua periode bisa tumpang tindih secara data.

---

## 4. Permission Lama dan Role

Hasil `SELECT id,name FROM permissions WHERE name LIKE '%leave%'` pada `hris_go`:

| ID | Permission | Dipakai route | Pemetaan generik saat ini | Catatan |
|----|------------|---------------|---------------------------|---------|
| 86 | `view leave` | Ya | `leave` V | |
| 87 | `manage leave` | Ya (`requests` tulis) | `leave` All | Termasuk create/update/cancel pengajuan |
| 88 | `approve leave` | Ya | `leave` U | Aksi approve/reject |
| 89 | `cancel leave` | Ya | `leave` U | Aksi cancel |
| 90 | `generate leave quota` | Ya | `leave_quota` C | Preview GET ikut permission ini |
| 91 | `manage leave types` | Ya | `leave_types` All | |
| 92 | `manage leave settings` | Ya | `leave_settings` All | Kebijakan, periode, settings, adjustment, close |
| 93 | `export leave` | Ya | `leave` V | Aksi ekspor dimodelkan sebagai View |
| 149 | `manage supervisor leave settings` | Ya (Supervisor) | `supervisor_leave_settings` All | Di luar engine Core; tetap deferred |

**Role grant (`role_has_permissions`):**

| Role | Permission cuti |
|------|-----------------|
| `superadmin` | semua permission cuti (termasuk supervisor) |
| `hrmanager` | `view`, `manage`, `approve`, `cancel`, `export`, `generate`, `manage types`, `manage settings` |
| `hrbranch` | `view`, `approve`, `cancel`, `manage`, `generate`, `manage supervisor leave settings` |
| `hr_ast` | `view`, `export` |
| `hrb_ast` | `view` |
| `manajemen` | `view` |
| `management` (English, role M2) | **tidak ada** |
| `adm_manager` | **tidak ada** |

**Temuan permission:**

- `permission_scopes` **belum punya satu pun baris resource cuti**. Permission cuti selama ini masuk kategori `deferred` karena resource belum ada di katalog.
- Tidak ada grant langsung di `model_has_permissions`; seluruh akses berasal dari role.
- Role `management` tidak akan melihat menu Cuti sampai superadmin memberi V lewat User Management (konsekuensi model tanpa fallback).
- `manage supervisor leave settings` bukan milik M6; resource `supervisor_leave_settings` tetap deferred sampai fase Supervisor.
- `manage consecutive days` (ID 84) ikut terjaring pencarian `%cuti%` karena kata “consecutive” memuat “cuti”; **bukan** permission cuti.

---

## 5. Halaman Frontend

### 5.1 Route Admin

Sumber: `web/src/router/index.js:209-217`. Route memakai nama `leave.*` dan permission lama di `ROUTE_PERMISSIONS` (`web/src/router/index.js:376-383`).

| Halaman | Route | Komponen | Permission route lama |
|---------|-------|----------|-----------------------|
| Pengaturan Cuti | `/admin/leave/settings` | `Pages/Admin/Leave/Settings.vue` | `manage leave settings` |
| Generate Cuti Tahunan | `/admin/leave/generate` | `Pages/Admin/Leave/Generate.vue` | `generate leave quota` |
| Pengajuan Cuti | `/admin/leave/requests` | `Pages/Admin/Leave/Requests.vue` | `view leave` |
| Pembatalan Cuti | `/admin/leave/cancellations` | `Pages/Admin/Leave/Cancellations.vue` | `cancel leave` |
| Saldo Cuti | `/admin/leave/balances` | `Pages/Admin/Leave/Balances.vue` | `view leave` |
| Rekap Cuti | `/admin/leave/recap` | `Pages/Admin/Leave/Recap.vue` | `view leave` |
| Kalender Cuti | `/admin/leave/calendar` | `Pages/Admin/Leave/Calendar.vue` | `view leave` |
| Riwayat Mutasi Cuti | `/admin/leave/ledger` | `Pages/Admin/Leave/Ledger.vue` | `view leave` |

### 5.2 Route Supervisor

Sumber: `web/src/router/index.js:295-299,439-443`. Memakai **API `/api/v1/leave/*` yang sama**.

| Halaman | Route | Komponen |
|---------|-------|----------|
| Generate Cuti Tahunan | `/supervisor/leave/generate` | `Pages/Supervisor/Leave/Generate.vue` |
| Pengajuan Cuti | `/supervisor/leave/requests` | `Pages/Supervisor/Leave/Requests.vue` |
| Pembatalan Cuti | `/supervisor/leave/cancellations` | `Pages/Supervisor/Leave/Cancellations.vue` |
| Saldo Cuti | `/supervisor/leave/balances` | `Pages/Supervisor/Leave/Balances.vue` |
| Rekap Cuti | `/supervisor/leave/recap` | `Pages/Supervisor/Leave/Recap.vue` |

Pengaturan modul cuti Admin juga dipakai dari `Pages/Admin/Settings/Partials/LeaveSettings.vue:129,158` (`/api/v1/leave/module-settings`).

### 5.3 Menu

Sumber: `web/src/Layouts/Admin/Sidebar.vue:81-93`; `web/src/Layouts/Supervisor/Sidebar.vue:57-61`.

- Admin: grup **Pengelolaan Cuti** dengan 7 submenu (Generate, Pengajuan, Pembatalan, Saldo, Rekap, Kalender, Riwayat). Semua memakai `permission` lama; belum ada `resource`.
- Pengaturan Cuti ada di grup **Data Master** (`Sidebar.vue:31`) dengan `manage leave settings`.
- Supervisor: 5 submenu cuti memakai permission lama yang sama.

### 5.4 Endpoint yang Dipakai Halaman

Sumber: grep `web/src/Pages/Admin/Leave/**`, `web/src/Pages/Supervisor/Leave/**`, `scripts/api-paths.json`.

| Halaman | Endpoint utama |
|---------|----------------|
| Settings | `GET/POST/PUT/DELETE /types`, `/policies`, `/periods`; `GET/PUT /module-settings` |
| Generate | `GET /periods`, `GET /accrual/preview`, `POST /generate-quota`, `POST /recap-period`, CRUD `/periods` |
| Requests | `GET/POST /requests`, `POST /requests/bulk-*`, `POST /requests/{id}/approve|cancel|print|documents`, `POST /requests/import[/preview]`, `POST /requests/approve-print`, `PATCH /requests/{id}/tanggal-masuk`, `GET /employee-balance` |
| Cancellations | `GET /requests`, `POST /requests/bulk-cancel`, `POST /requests/{id}/cancel`, export |
| Balances | `GET /balances`, `GET /employee-balance`, `POST /ledger/adjustment`, `POST /normalize-period`, `POST /calibrate`, export |
| Recap | `GET /periods`, `GET /balances`, `POST /recap-period` |
| Calendar | `GET /calendar`, `GET /periods`, `GET /types` |
| Ledger | `GET /ledger`, `GET /employee-balance`, `GET /types`, `GET /periods`, `POST /ledger/adjustment` |

Tidak ada pemakaian frontend untuk route change-request (#33–#36).

### 5.5 Gap Permission Frontend (X-06)

| Lokasi | Masalah |
|--------|---------|
| `Requests.vue:783-786` | `isHrOrAdmin = auth.can('manage leave')` dipakai untuk tombol Setujui/Tolak, padahal approve = `approve leave` |
| `Requests.vue:118,135,146,157,226,232,439` | Tombol aksi memakai `isHrOrAdmin` yang sama |
| `Recap.vue:66-75` | Tombol tutup periode tidak digating `manage leave settings` |
| `Generate.vue:163-191` | Tombol tambah/edit/hapus periode tidak digating `manage leave settings` |
| `Balances.vue:31,42` | Adjustment/normalize/calibrate memakai `manage leave settings` (sudah benar secara permission, tetapi belum resource/scope) |
| `Ledger.vue:179` | `canAdjust = auth.can('manage leave settings')` |
| `ROUTE_PERMISSIONS` `leave.*` | Masih permission string, belum `meta.resource`/`meta.scope` |

### 5.6 Bug Frontend yang Terverifikasi

| ID | Lokasi | Temuan |
|----|--------|--------|
| X-01 | `DataTable.vue:269-288`; `Requests.vue:1186,1214`; `Cancellations.vue:338` | Bulk mengirim objek baris, bukan ID |
| G-01 | `Generate.vue:509`; `Supervisor/Leave/Generate.vue:330` | `api.delete` tidak ada; harus `api.destroy` |
| T-01 | `Settings.vue:305,375-380` | Form create jenis cuti tidak mengirim `day_count_basis`, `applicable_gender`, `is_active` |
| T-02 | `Settings.vue:306,410-419` | Form create kebijakan tidak mengirim `accrual_method`, `carry_forward_mode` |
| T-03 | `Settings.vue:192-200,306` | Checkbox memakai `requires_one_year_service`/`can_carry_forward`, backend memakai `min_service_months`/`carry_forward_mode` |
| T-04 | `Settings.vue:318-323` | Header `leave_type.name` tidak didukung DataTable (dot-path) |
| C-01 | `Cancellations.vue:261-298` | Filter status dilakukan setelah pagination |
| K-02 | `Calendar.vue:195-200` | `setMonth` pada tanggal 29–31 melompati bulan |
| S-04/C-02 | `Balances.vue:255`; `Cancellations.vue:392-394` | Export PDF stub “akan diimplementasikan” |
| P-09b | `Requests.vue` | Pagination tidak direset saat periode diganti |

---

## 6. Pemakaian Lintas Modul

### 6.1 Pembaca tabel cuti dari luar modul

| Modul | Berkas | Tabel | Operasi |
|-------|--------|-------|---------|
| Payroll | `internal/modules/payroll/gaji.go:1091-1125` | `leave_requests`, `leave_types` | Hitung cuti tidak dibayar (`is_paid=0`) |
| Payroll | `internal/modules/payroll/payslip.go:290-351` | `leave_periods`, `leave_types`, `leave_requests`, `employee_leaves` | Saldo cuti tahunan pada slip |
| Attendance | `internal/modules/attendance/prepare.go:506` | `leave_types` | Kode cuti untuk prepare |
| Attendance | `internal/modules/attendance/util.go:898-965` | `leave_request_days`, `leave_requests`, `leave_types` | Hari cuti disetujui, kode cuti, izin |
| Attendance | `internal/modules/attendance/exports.go:486` | `leave_periods` | Rentang periode ekspor |
| Attendance | `internal/modules/attendance/manualsync.go:393,629,1306` | `leave_requests`, `leave_types`, `leave_request_days` | Sync manual |
| Attendance | `internal/modules/attendance/recap.go:402` | `leave_types` | Rekap |
| Dashboard | `internal/modules/dashboard/module.go:82-116` | `leave_requests`, `leave_types` | Statistik dashboard |
| Reports | `internal/modules/reports/service.go:167-168` | `leave_requests`, `leave_types` | Laporan |
| Reports | `internal/modules/reports/handlers_leave.go:27-544` | `leave_periods`, `leave_requests`, `leave_types`, `employee_leaves`, `leave_policies`, `leave_request_days` | Laporan cuti |
| Misc | `internal/modules/misc/mobile.go:379` | `leave_types` | Data mobile |
| Schedule | `internal/modules/schedule/roster_write.go:540-541` | `leave_requests`, `leave_types` | Sinkronisasi roster dari cuti |

Modul-modul di atas **tetap boleh membaca langsung** sampai modulnya masing-masing dimigrasikan (M7/M11/M12), mengikuti aturan M4. Yang disediakan M6 adalah **service baca** agar pemakaian baru (Attendance M7) tidak menambah query langsung.

### 6.2 Penulis lintas modul

| Lokasi | Tabel | Status |
|--------|-------|--------|
| `requests.go:663-683` | `sch_employee_shift_rosters` | Sudah lewat `schedule.Service.ApplyLeave/ClearLeave` (M4) |
| `notify.go:104-111` | `notifications` | Tulis langsung `INSERT IGNORE`; tabel platform, bukan cuti |
| Selain itu | — | **Tidak ada** modul lain yang menulis tabel cuti |

### 6.3 Pemakaian frontend lintas modul

| Berkas | Penggunaan | Catatan |
|--------|------------|---------|
| `Admin/Settings/Partials/LeaveSettings.vue` | `GET/PUT /leave/module-settings` | Pengaturan cuti di Data Master |
| `Admin/Reports/Cuti` (via route `reports.cuti`) | permission `view leave` | Laporan M12; tidak diubah M6 |
| `Admin/Payroll/GajiKaryawan` | tidak menaut ke cuti | — |
| `Supervisor/Leave/**` | API cuti yang sama | Varian Supervisor; tidak diubah arsitekturnya di M6 |

---

## 7. Kandidat Dead/Duplicate/Orphan/Gap

| ID | Temuan | Bukti | Status usulan |
|----|--------|-------|---------------|
| M6-C1 | Fitur change-request tanpa UI dan 0 baris | `module.go:65-69`; tabel 0 baris; grep frontend kosong | Retire route/handler; tabel diberi sunset |
| M6-C2 | Resource cuti belum ada di katalog RBAC | `internal/auth/catalog.go:29-54` (24 resource) | Tambah `leave`, `leave_types`, `leave_settings`, `leave_quota` |
| M6-C3 | Guard masih `RequirePermission`, belum V/C/U/D + management RO | `module.go:19-90` | Ganti seluruh guard |
| M6-C4 | Tidak ada route test cuti | package leave tanpa `module_route_test.go` | Tambah route test |
| M6-C5 | 8 tabel cuti belum terdaftar `dbpolicy` | `dbpolicy/policy.go:202-212` hanya sch_* dan kasbon | Tambah 8 rule `OwnerLeave` |
| M6-C6 | `getTypes` mengembalikan jenis nonaktif | `handlers_settings.go:41-50` | Filter aktif untuk form; opsi all untuk Settings |
| M6-C7 | Bulk action mengirim objek | `DataTable.vue:273,285`; `Requests.vue:1186`; `Cancellations.vue:338` | Kirim `item.id`; validasi backend |
| M6-C8 | `api.delete` tidak ada | `Generate.vue:509`; `Supervisor/Leave/Generate.vue:330` | Ganti `api.destroy` |
| M6-C9 | Periode `closed` masih bisa diubah | `requests.go` Approve/Cancel/ApproveChange/Import; `handlers_settings.go:518-523` | Guard closed; PUT tidak boleh `closed` |
| M6-C10 | `Ledger.Post` menelan semua error insert | `ledger.go:95-98` | Kembalikan error; hanya duplicate yang idempoten |
| M6-C11 | `AccrualService.Seed` menelan error transaksi | `accrual.go:80-96` | Propagasi error; hitung ulang setelah commit |
| M6-C12 | Jenis non-decrement tetap menulis usage ke ledger | `requests.go:647-650`; data 931 baris | Hanya `decrement` yang menulis/membaca saldo |
| M6-C13 | Saldo negatif ter-debit dua kali saat close | `periods.go:137-144`; `ledger.go:116-121` | Tangani saldo negatif eksplisit |
| M6-C14 | Kalender hardcode Sabtu + query `sch_*` langsung | `handlers_misc.go:402`; `resolver.go:263-315` | Pakai `schedule.Service.WeekendDays/HolidaysInRange` |
| M6-C15 | Form Settings tidak lengkap | `Settings.vue:305-306` | Lengkapi field dan binding |
| M6-C16 | Belum ada service baca untuk Attendance/Payroll | package cuti hanya service internal | Tambah `leave.ReadService` |
| M6-C17 | Filter Pembatalan setelah pagination | `Cancellations.vue:261-298` | Filter status di server |
| M6-C18 | Nomor dokumen cetak pending tidak persisten | `print.go:211-217` | Tampilkan `DRAFT` atau simpan sekali |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/pages.json`/`scripts/api-paths.json`, konfirmasi tidak ada klien mobile/desktop, tambahkan route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 8. Temuan Data pada Salinan DB Lokal (Read-Only)

Diambil dari `hris_go` pada 6 Desember 2026. Angka ini adalah **baseline**, bukan data produksi.

| Pemeriksaan | Hasil |
|-------------|-------|
| Duplikat `leave_request_days (employee_id,date)` | 0 |
| Pengajuan di luar rentang `leave_periods` | 0 |
| Pengajuan tanpa `leave_period_id` | 0 |
| Periode cuti tumpang tindih | 0 |
| `days_requested` ≠ jumlah `portion` hari | 1 (request `1512`, sudah cancelled; hari dihapus saat cancel) |
| Approved tanpa entri usage | 3 (`1624`, `1625`, `1667`) — semuanya 0 hari karena jatuh pada Minggu |
| Usage untuk request non-approved | 1 (`1512`) — sudah diimbangi entri reversal `adjustment` +1 |
| Pending di periode closed | 0 |
| Baris usage jenis **non-decrement** | **931** (542 increment + 389 none), total **-931 hari** |
| Grup saldo negatif (semua jenis) | **321** |
| Grup saldo negatif (hanya `decrement`) | **12** |
| Total saldo `decrement` periode 3 (closed) | **+1.016** |
| Total saldo `decrement` periode 4 (active) | **+667** |
| Total saldo semua jenis periode 4 | **-54** |
| Karyawan punya usage CT periode 4 tanpa accrual | **1** |
| Baris `system_settings` group `leave` | **0** (memakai default) |
| Baris `permission_scopes` resource cuti | **0** |

**Interpretasi:**

1. **Sebagian besar saldo negatif berasal dari bug, bukan kebijakan**: 931 entri usage ditulis untuk jenis `balance_type = none/increment` (sakit, izin, cuti khusus) yang seharusnya tidak punya saldo. Setelah filter `decrement`, hanya 12 grup negatif.
2. **Periode 3 berstatus closed tetapi masih menyimpan +1.016 hari.** Ini menunjukkan periode ditutup tanpa menjalankan `Close` (mis. lewat PUT status), sehingga carry/expiry tidak pernah berjalan. Data historis ini tidak boleh diubah otomatis.
3. **Tiga pengajuan approved 0 hari** (tanggal Minggu) menunjukkan `Approve` tidak memvalidasi ulang jumlah hari. Tidak ada usage karena 0 hari.
4. **Request `1512`** sudah cancelled; usage -1 dan reversal +1 netral. `days_requested` masih 1 karena pembatalan menghapus baris hari, bukan mengubah angka request. Ini perilaku lama yang perlu diputuskan (lihat rencana §4).
5. **Role dan scope belum siap**: migrasi M3/M4/M5 belum dijalankan di DB ini (hanya 10 resource M1/M2), sehingga M6 harus menjalankan migrasi kumulatif.

---

## 9. Verifikasi yang Harus Dijalankan

Baseline:

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

Inventaris ini belum menjalankan `cmd/routedump`; perbandingan route matriks dilakukan saat verifikasi G-M6/G-CORE.

**Status:** baseline M6-01 selesai. Rencana teknis ada di `docs/rencana-modul-m6-leave.md`; eksekusi menunggu review user.
