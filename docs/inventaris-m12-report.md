# Inventaris Baseline M12 — Report

**Tanggal:** 8 Desember 2026
**Paket kerja:** M12-01 (baseline inventory)
**Status:** baseline M12-01 — disusun 8 Desember 2026. Angka di bawah adalah baseline sebelum perubahan.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A (M12 Report), `docs/catatanku.md`, `docs/rencana-modul-m11-payroll.md` §5–§6 dan §16–§17, `docs/inventaris-m11-payroll.md`, `docs/rencana-modul-m10-pph.md` §5–§6, `docs/rencana-modul-m9-non-employee.md`, `docs/rencana-modul-m8-bpjs.md`, `docs/rencana-modul-m7-attendance.md`, `docs/rencana-modul-m6-leave.md`, `docs/rencana-modul-m5-kasbon.md`, `docs/rencana-modul-m3-employee.md`, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, dan `docs/inventaris-m1-data-master.md`.
**Cakupan:** `internal/modules/reports/**`, `internal/modules/dashboard/**`, route `/api/v1/reports/**`, `/api/v1/laporan/**`, `/api/v1/dashboard`, `/api/v1/statistik/**`, tabel `report_configs`, permission lama laporan/dashboard, halaman Admin Reports + Statistik, menu, pemakaian lintas modul (Payroll, PPh, BPJS, Attendance, Schedule, Leave, Kasbon, Employee, Org, Platform, Supervisor), serta kandidat dead code.
**Metode:** pembacaan kode Go/Vue, pencocokan route dengan `chi.Walk`, grep pemakaian lintas modul, verifikasi **read-only** pada DB lokal `hris_go` (skema, isi tabel, permission, role grant, `permission_scopes`), dan uji **read-only** API live `http://127.0.0.1:8090` (health `200`). Tidak ada `ALTER`, `INSERT`, `UPDATE`, atau `DELETE` ke DB.

> **Temuan kritis baseline:**
> 1. Paket `reports` dan `dashboard` **tidak menulis tabel sumber** (tidak ada `INSERT/UPDATE/DELETE`), tetapi **halaman Report menulis data Payroll**: `TabKirimAll.vue` mengubah `transfer-info`, `bulk-update-cabang`, dan `tanggal_penggajian`; `TabPayroll.vue` menyimpan `payroll_configs`. Jadi Report **belum read-only di tingkat UI**.
> 2. Semua route Report masih memakai `auth.RequirePermission("<string lama>")`, **belum V/C/U/D**, dan **belum** `RequireManagementReadOnly`.
> 3. `permission_scopes` **belum punya satu baris pun** untuk resource `reports`, `payroll_reports`, atau `report_configs`. Mengganti guard ke V/C/U/D tanpa migrasi akan mengunci semua non-superadmin.
> 4. `report_configs` masih **dimiliki dan ditulis** oleh paket `settingsdata`, padahal §10A.8 menetapkan pemiliknya **Report (M12)**; belum ada rule `dbpolicy`.
> 5. Hampir semua halaman Report memanggil endpoint modul lain untuk dropdown (`/api/v1/payroll/periods`, `/api/v1/leave/periods`, `/api/organization/work-bases`, `/api/v1/settings/employee-data/groups`), sehingga user dengan izin Report saja tetap bisa gagal memuat halaman.
> 6. **Kirim Audit** membaca `supervisor_breakdowns` (tabel engine Supervisor, **0 baris**) dari paket Core Report; UI-nya sudah menyembunyikan tab tersebut, tetapi route backend masih hidup.
> 7. Halaman `Reports/Index.vue` memakai data mock dan tidak ada di menu. `Reports/KaryawanTitipan/Index.vue` **bukan orphan**: halaman itu diimpor oleh `Employees/KaryawanTitipan/Index.vue` dan dipakai route Employee.
> 8. **Section berbasis grup rusak di hampir semua laporan.** `reports/shared.go:279` dan `:488` masih memakai `group_label = 'MANAJEMEN GAJI'`, padahal label aktif payroll sekarang `base_group_karyawan` (M11). Akibatnya `GroupCode` semua karyawan kosong, semua baris masuk `TANPA GROUP KARYAWAN`, filter grup tidak bekerja, dan label section jatuh ke kode grup. Hanya Laporan Payroll yang memakai config section sendiri (`payroll_configs.gaji_karyawan`).
> 9. **Section belum bisa diatur per halaman.** Kehadiran, Rekap Kerja, Rekap Gaji, BPJS, PPh/Kompensasi, dan Lembur & Uang Makan selalu membuat satu section otomatis per grup (`A. NAMA GRUP`); HR tidak bisa membuat nama section, menggabungkan beberapa grup, atau mengurutkan section dari halaman laporan. Editor yang ada (`GajiKaryawanSettings.vue`) hanya untuk Laporan Payroll, dan backend menolak section kosong sehingga alur “buat nama section dulu, link grup kemudian” gagal `422`.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Route backend Report | **60** (`/api/v1/reports/*` 42, `/api/v1/laporan/*` 18) |
| Route backend Dashboard/Statistik | **4** (`/api/v1/dashboard` 1, `/api/v1/statistik/*` 3) |
| Total route yang dicakup M12 | **64** |
| Paket backend | **2** (`internal/modules/reports`, `internal/modules/dashboard`) |
| Berkas Go Report + Dashboard | **18** (16 reports + 2 dashboard), **8.072 baris** |
| Halaman Vue di `Pages/Admin/Reports` | **26** berkas, **7.961 baris** |
| Halaman Vue Statistik | **1** |
| Halaman Vue Supervisor Reports (deferred) | **1** (backend belum ada) |
| Route frontend Admin Report + Statistik | **15** (13 halaman + 2 redirect) |
| Menu Admin grup Laporan | **9 item** |
| Permission lama yang dipakai route M12 | **8 string** |
| Resource RBAC Report di katalog | **0** |
| Baris `permission_scopes` resource Report/Payroll Reports/Report Configs | **0** dari **164 baris / 47 resource** |
| Tabel milik Report | **1** (`report_configs`) |
| Rule `dbpolicy` untuk `report_configs` | **0** |
| Baris `report_configs` | **1** (`lembur_uang_makan`) |
| Tabel sumber yang dibaca langsung | **27 tabel** dari 8 modul sumber + 1 tabel Supervisor |
| Tabel yang ditulis paket Report/Dashboard | **0** |
| Tabel yang ditulis halaman Report lewat endpoint modul lain | **3** (`pay_records` transfer info, `pay_periods` tanggal penggajian, `payroll_configs`) |
| Berkas uji Report | **1** (`service_umcode_test.go`) |
| Berkas uji Dashboard | **0** |
| Cakupan smoke Report | **2 endpoint** (`rekap-gaji`, `kehadiran`) + dashboard |
| Kandidat dead/duplikat/orphan/gap | **27 kelompok** (lihat §7) |
| Laporan dengan section grup | **8** (Laporan Payroll, Lembur & UM, Rekap UM, Kehadiran, Rekap Kerja, Rekap Gaji, BPJS, PPh/Kompensasi) |
| Laporan yang punya editor section | **1** (Laporan Payroll, hanya untuk `payroll_configs` U) |

---

## 2. Route Backend M12

Mount: `internal/router/router.go:57` (`dashboard.Mount`) dan `:66` (`reports.Mount`). Kedua paket hanya di-mount untuk engine Core; **tidak ada** mount `/api/v1/supervisor/**` di router.

### 2.1 Route Report — `/api/v1/reports` (42)

Sumber: `internal/modules/reports/module.go:15-73`.

| # | Method | Path | Permission lama | Handler | Kelompok | Status |
|---|--------|------|-----------------|---------|----------|--------|
| 1 | GET | `/lembur/harian` | `view reports` | `legacyLemburHarian` | Legacy lembur | legacy |
| 2 | GET | `/lembur/harian/export` | `export reports` | `exportLegacyLemburHarian` | Legacy lembur | legacy |
| 3 | GET | `/lembur/harian/print` | `print reports` | `printLegacyLemburHarian` | Legacy lembur | legacy |
| 4 | GET | `/lembur/bulanan` | `view reports` | `legacyLemburBulanan` | Legacy lembur | legacy |
| 5 | GET | `/lembur/bulanan/export` | `export reports` | `exportLegacyLemburBulanan` | Legacy lembur | legacy |
| 6 | GET | `/lembur/bulanan/print` | `print reports` | `printLegacyLemburBulanan` | Legacy lembur | legacy |
| 7 | GET | `/lembur/resume` | `view reports` | `legacyLemburResume` | Legacy lembur | legacy |
| 8 | GET | `/lembur/resume/export` | `export reports` | `exportLegacyLemburResume` | Legacy lembur | legacy |
| 9 | GET | `/lembur/resume/print` | `print reports` | `printLegacyLemburResume` | Legacy lembur | legacy |
| 10 | GET | `/lembur-uang-makan/options` | `view reports` | `lemburUangMakanOptions` | Lembur & UM | kanonik |
| 11 | GET | `/lembur-uang-makan/detail` | `view reports` | `lemburUangMakanDetail` | Lembur & UM | kanonik |
| 12 | GET | `/lembur-uang-makan/detail/export` | `export reports` | `exportLemburUangMakanDetail` | Lembur & UM | kanonik |
| 13 | GET | `/lembur-uang-makan/resume` | `view reports` | `lemburUangMakanResume` | Lembur & UM | kanonik |
| 14 | GET | `/lembur-uang-makan/resume/export` | `export reports` | `exportLemburUangMakanResume` | Lembur & UM | kanonik |
| 15 | GET | `/uang-makan/harian` | `view reports` | `legacyUangMakanHarian` | Legacy UM | legacy |
| 16 | GET | `/uang-makan/harian/export` | `export reports` | `exportLegacyUangMakanHarian` | Legacy UM | legacy |
| 17 | GET | `/uang-makan/harian/print` | `print reports` | `printLegacyUangMakanHarian` | Legacy UM | legacy |
| 18 | GET | `/uang-makan/bulanan` | `view reports` | `legacyUangMakanBulanan` | Legacy UM | legacy |
| 19 | GET | `/uang-makan/bulanan/export` | `export reports` | `exportLegacyUangMakanBulanan` | Legacy UM | legacy |
| 20 | GET | `/uang-makan/bulanan/print` | `print reports` | `printLegacyUangMakanBulanan` | Legacy UM | legacy |
| 21 | GET | `/uang-makan/resume` | `view reports` | `legacyUangMakanResume` | Legacy UM | legacy |
| 22 | GET | `/uang-makan/resume/export` | `export reports` | `exportLegacyUangMakanResume` | Legacy UM | legacy |
| 23 | GET | `/uang-makan/resume/print` | `print reports` | `printLegacyUangMakanResume` | Legacy UM | legacy |
| 24 | GET | `/uang-makan/rekap` | `view reports` | `uangMakanRekap` | Rekap UM | kanonik |
| 25 | GET | `/uang-makan/rekap/export` | `export reports` | `exportUangMakanRekap` | Rekap UM | kanonik |
| 26 | GET | `/uang-makan/rekap/print` | `print reports` | `printUangMakanRekap` | Rekap UM | kanonik |
| 27 | GET | `/uang-makan/rekap-resume` | `view reports` | `uangMakanRekapResume` | Rekap UM | kanonik |
| 28 | GET | `/uang-makan/rekap-resume/export` | `export reports` | `exportUangMakanRekapResume` | Rekap UM | kanonik |
| 29 | GET | `/uang-makan/rekap-resume/print` | `print reports` | `printUangMakanRekapResume` | Rekap UM | kanonik |
| 30 | GET | `/bpjs/bpjs` | `view payroll reports` | `bpjsReport` | BPJS | kanonik |
| 31 | GET | `/bpjs/bpjs/export` | `bpjs_export` (scope V) | `exportBpjsReport` | BPJS | kanonik |
| 32 | GET | `/rekap-gaji` | `view payroll reports` | `rekapGaji` | Rekap Gaji | kanonik |
| 33 | GET | `/rekap-gaji/export` | `view payroll reports` | `exportRekapGaji` | Rekap Gaji | kanonik |
| 34 | GET | `/rekap-gaji/groups` | `view payroll reports` | `rekapGajiGroups` | Rekap Gaji | kanonik |
| 35 | GET | `/rekap-kerja` | `view reports` | `rekapKerja` | Rekap Kerja | kanonik |
| 36 | GET | `/rekap-kerja/export` | `export reports` | `exportRekapKerja` | Rekap Kerja | kanonik |
| 37 | GET | `/rekap-kerja/export-combined` | `export reports` | `exportRekapKerja` | Rekap Kerja | duplikat |
| 38 | GET | `/rekap-kerja/groups` | `view reports` | `rekapKerjaGroups` | Rekap Kerja | kanonik |
| 39 | GET | `/rekap-pph-kompensasi` | `view payroll reports` | `rekapPphKompensasi` | PPh & Kompensasi | kanonik |
| 40 | GET | `/rekap-pph-kompensasi/groups` | `view payroll reports` | `rekapPphKompensasiGroups` | PPh & Kompensasi | kanonik |
| 41 | GET | `/rekap-pph-kompensasi/export-pph` | `view payroll reports` | `exportRekapPph` | PPh & Kompensasi | kanonik |
| 42 | GET | `/rekap-pph-kompensasi/export-kompensasi` | `view payroll reports` | `exportRekapKompensasi` | PPh & Kompensasi | kanonik |

### 2.2 Route Report — `/api/v1/laporan` (18)

Sumber: `internal/modules/reports/module.go:75-101`.

| # | Method | Path | Permission lama | Handler | Kelompok | Status |
|---|--------|------|-----------------|---------|----------|--------|
| 43 | GET | `/kehadiran` | `view reports` | `kehadiranReport` | Kehadiran | kanonik |
| 44 | GET | `/kehadiran/export` | `export reports` | `exportKehadiranReport` | Kehadiran | kanonik |
| 45 | GET | `/payroll/laporan-payroll` | `view payroll reports` | `laporanPayroll` | Payroll | kanonik |
| 46 | GET | `/payroll/laporan-payroll/export` | `view payroll reports` | `exportLaporanPayroll` | Payroll | kanonik |
| 47 | GET | `/payroll/kirim-audit` | `view payroll reports` | `kirimAudit` | Payroll | **dead** |
| 48 | GET | `/payroll/kirim-audit/export` | `view payroll reports` | `exportKirimAudit` | Payroll | **dead** |
| 49 | GET | `/payroll/kirim-all` | `view payroll reports` | `kirimAll` | Payroll | kanonik |
| 50 | GET | `/payroll/kirim-all/export` | `view payroll reports` | `exportKirimAll` | Payroll | kanonik |
| 51 | GET | `/payroll/detail` | `view payroll reports` | `payrollDetail` | Payroll | kanonik |
| 52 | GET | `/payroll/detail/export` | `view payroll reports` | `exportPayrollDetail` | Payroll | kanonik |
| 53 | GET | `/payroll/resume` | `view payroll reports` | `payrollResume` | Payroll | kanonik |
| 54 | GET | `/payroll/resume/export` | `view payroll reports` | `exportPayrollResume` | Payroll | kanonik |
| 55 | GET | `/cuti/rekap` | `view leave` | `leaveRekap` | Cuti | kanonik |
| 56 | GET | `/cuti/rekap/export` | `view leave` + `export leave` | `exportLeaveRekap` | Cuti | kanonik |
| 57 | GET | `/cuti/saldo` | `view leave` | `leaveSaldo` | Cuti | kanonik |
| 58 | GET | `/cuti/saldo/export` | `view leave` + `export leave` | `exportLeaveSaldo` | Cuti | kanonik |
| 59 | GET | `/cuti/tren` | `view leave` | `leaveTren` | Cuti | kanonik |
| 60 | GET | `/cuti/tren/export` | `view leave` + `export leave` | `exportLeaveTren` | Cuti | kanonik |

### 2.3 Route Dashboard dan Statistik (4)

Sumber: `internal/modules/dashboard/module.go:21-35`.

| # | Method | Path | Permission | Handler | Catatan |
|---|--------|------|------------|---------|---------|
| 61 | GET | `/api/v1/dashboard` | `admin.dashboard` (scope V) | `index` | Guard sudah scope, tetapi query langsung ke 13 tabel |
| 62 | GET | `/api/v1/statistik/kehadiran` | `view reports` | `statistikKehadiran` | Query langsung `att_prepares` |
| 63 | GET | `/api/v1/statistik/payroll` | `view payroll reports` | `statistikPayroll` | Query langsung `pay_periods`/`pay_records` |
| 64 | GET | `/api/v1/statistik/payroll/komposisi` | `view payroll reports` | `statistikKomposisi` | Query langsung `pay_records`/`employee_group_*` |

### 2.4 Ringkasan guard

| Permission lama | Jumlah route | Resource generik saat ini | Resource yang seharusnya |
|-----------------|--------------|---------------------------|--------------------------|
| `view reports` | 14 | `reports` V | `reports` V |
| `export reports` | 13 | `reports` V (generik) | `report_export` V |
| `print reports` | 8 | `reports` V (generik) | `report_export` V (atau retired) |
| `view payroll reports` | 18 | `payroll_reports` V | `payroll_reports` V |
| `view leave` | 6 | `leave` V | `reports` V (lihat D-3) |
| `export leave` | 3 | `leave` V (generik) | `report_export` V (lihat D-3) |
| `manage report configs` | 1 (settingsdata) | `report_configs` All | `report_configs` C/U |
| `bpjs_export` | 1 | `bpjs_export` V | tetap `bpjs_export` V (milik M8) |

**Catatan guard:**

- Tidak ada `RequireManagementReadOnly` di paket Report/Dashboard. Semua route Report kebetulan GET, tetapi route konfigurasi laporan (`PUT /api/v1/settings/report-configs/{type}`) juga tanpa guard management.
- `view payroll reports` dipakai untuk ekspor Rekap Gaji, PPh/Kompensasi, dan seluruh ekspor Laporan Payroll, sehingga tidak ada pemisahan izin ekspor di modul ini. Hanya ekspor BPJS yang memakai resource ekspor.
- `rekap-kerja/export-combined` memakai handler yang sama dengan `rekap-kerja/export` (tidak ada parameter pembeda yang dipakai untuk menggabungkan); kandidat duplikat.

---

## 3. Tabel dan Kepemilikan

### 3.1 `report_configs` — milik Report (menurut §10A.8), saat ini ditulis Settings

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid`, `report_type` |
| FK | `updated_by` → `users` |
| JSON check | `employee_groups`, `config` (`json_valid`) |
| Baris | **1** (`report_type = lembur_uang_makan`, `config` `{}`/default, `updated_at` 20 Nov 2026) |
| Kolom scope | `scope_type`, `scope_id`, `effective_date`, `end_date`, `version` — **tidak dipakai kode** |
| Penulis saat ini | `settingsdata/reportconfigs.go:121-146` (upsert) |
| Pembaca saat ini | `reports/shared.go:297` (`group_rules`), `ReportSettingsModal.vue` via API settings |
| `dbpolicy` | **tidak terdaftar** |

`report_type` yang dikenal kode: `lembur_uang_makan` (dipakai `groupRules`), `rekap-kerja`, `attendance_overtime_setting` (default lama), dan tipe bebas lain yang dikirim klien. `attendance_overtime_setting` sudah tidak dipakai karena kebijakan lembur M7 pindah ke `page_settings` (`admin.attendance.overtime-calculation`).

### 3.2 Tabel sumber yang dibaca langsung oleh Report/Dashboard

| Modul pemilik | Tabel | Pemakai | Kontrak yang tersedia |
|---------------|-------|---------|------------------------|
| Attendance (M7) | `att_prepares` | Kehadiran, legacy lembur/UM, dashboard, statistik | `attendance.ReadService.PreparesBetween` (per karyawan, bukan bulk) |
| Attendance (M7) | `employee_overtime` | Lembur & UM, Rekap Gaji, legacy, Payroll report | belum ada |
| Schedule (M4) | `sch_holidays` | Kehadiran, Cuti, dashboard | belum ada |
| Schedule (M4) | `sch_employee_shift_rosters` | legacy Uang Makan | belum ada |
| Leave (M6) | `leave_requests` | Cuti, Lembur & UM (paid leave), dashboard | `leave.ReadService.ApprovedDaysInRange` (sebagian) |
| Leave (M6) | `leave_types` | Cuti, dashboard | `leave.ReadService.Types` |
| Leave (M6) | `leave_periods` | Cuti | `leave.ReadService.PeriodByID/ActivePeriod/PeriodForDate` |
| Leave (M6) | `leave_policies`, `leave_request_days`, `employee_leaves` | Cuti | belum ada / sebagian |
| Employee (M3) | `employees` | semua laporan, dashboard | `domain.PeriodMembers`, `domain.InWorkBasePeriod` (ID saja) |
| Employee (M3) | `employee_work_histories` | semua laporan, dashboard | `domain.ActivePlacements` (sebagian) |
| Employee (M3) | `employee_profiles` | laporan, dashboard | `domain.Profiles` (sebagian) |
| Employee (M3) | `employee_contracts` | dashboard | belum ada |
| Employee (M3) | `employee_salaries` | Lembur & UM, dashboard | `payroll.ReadService.SalaryValuesBatch` (per periode) |
| Employee (M3) | `employee_group_masters` | semua laporan | `payroll.ReadService.PayrollGroupLabel` (sebagian) |
| Employee (M3) | `employee_group_members` | dashboard | `payroll.ReadService.GroupCodes` (sebagian) |
| Employee (M3) | `employee_period_members` | dashboard | `domain.PeriodMembers` |
| Employee (M3) | `employee_compensations` | Rekap PPh & Kompensasi | belum ada |
| Payroll (M11) | `pay_periods` | semua laporan, dashboard | `payroll.ReadService.Period/Periods/PeriodByMonth/PeriodByDate` |
| Payroll (M11) | `pay_records` | Rekap Gaji, Laporan Payroll, dashboard, statistik | `payroll.ReadService.Records/Summary` |
| Org (M2) | `departments`, `positions` | laporan, dashboard | belum ada read service |
| Org (M2) | `work_bases` | semua laporan | belum ada read service (hanya endpoint `/api/organization/work-bases`) |
| Platform/Master (M1) | `konstanta` | dashboard (label kontrak) | `platform/konstanta` |
| Org (M2) | `users` | report_configs, dashboard audit | belum ada read service |
| Supervisor | `supervisor_breakdowns` | Kirim Audit (dead) | **tidak boleh** dibaca Core |
| Report (M12) | `report_configs` | Lembur & UM, modal pengaturan | milik sendiri |

### 3.3 `dbpolicy` saat ini

`internal/platform/dbpolicy/policy.go` sudah mendaftarkan tabel M1–M11, tetapi **belum** `report_configs`. `audit_logs`, `supervisor_breakdowns`, dan `supervisor_*` juga belum terdaftar. M12 perlu menambah `report_configs` → `OwnerReport`; tabel audit dan tabel Supervisor ditangani di fase masing-masing.

### 3.4 Penulisan data

| Lokasi | Tabel | Operasi | Status |
|--------|-------|---------|--------|
| `internal/modules/reports/**` | — | — | **tidak ada write** |
| `internal/modules/dashboard/**` | — | — | **tidak ada write** |
| `internal/modules/settingsdata/reportconfigs.go` | `report_configs` | upsert | milik Report, salah tempat |
| `web/.../Reports/Payroll/TabKirimAll.vue` | `pay_records.transfer-info`, `pay_records.bulk-update-cabang`, `pay_periods.tanggal_penggajian` | PUT via endpoint Payroll | **melanggar read-only UI** |
| `web/.../Reports/Payroll/TabPayroll.vue` | `payroll_configs` | PUT via endpoint Payroll | **melanggar read-only UI** |
| `web/.../Reports/KaryawanTitipan/Index.vue` (orphan) | `karyawan_titipan` | CRUD via endpoint Employee | halaman tidak dipakai |

---

## 4. Permission Lama dan Role

### 4.1 Permission yang dipakai route M12

| Permission | Route | Pemetaan generik `auth.PermissionScopes` | Role pemegang (DB) |
|------------|-------|------------------------------------------|--------------------|
| `view reports` | 14 | `reports` V | superadmin, hrmanager, hr_ast, hrb_ast, hrbranch, manajemen |
| `export reports` | 13 | `reports` V | superadmin, hrmanager, hr_ast |
| `print reports` | 8 | `reports` V | superadmin, hrmanager, hr_ast |
| `view payroll reports` | 18 | `payroll_reports` V | superadmin, hrmanager, hr_ast, hrb_ast, hrbranch, manajemen |
| `view leave` | 6 | `leave` V | superadmin, hrmanager, hr_ast, hrb_ast, hrbranch, manajemen |
| `export leave` | 3 | `leave` V | superadmin, hrmanager, hr_ast |
| `manage report configs` | 1 | `report_configs` All | superadmin, hrmanager, hr_ast |
| `bpjs_export` | 1 | `bpjs_export` V | superadmin, hrmanager, hr_ast |

### 4.2 `permission_scopes` di DB lokal

| Ukuran | Nilai |
|--------|-------|
| Total baris | **164** |
| Resource unik | **47** |
| Resource `reports` | **0 baris** |
| Resource `payroll_reports` | **0 baris** |
| Resource `report_configs` | **0 baris** |
| Resource `admin.dashboard` | **4 baris** (role 2, 3, 6, 8) |
| Resource `dashboard.switch` | **3 baris** (role 2, 6, 8) |
| Resource `supervisor.dashboard` | **4 baris** (role 4, 5, 6, 8) |

Artinya: route yang sekarang memakai `RequirePermission` lolos lewat `User.Permissions` (string Spatie), bukan lewat `Scopes`. Jika guard diubah ke `RequireView("reports")` sebelum migrasi, `CanScope("reports", V)` bernilai **false** untuk semua non-superadmin.

### 4.3 Katalog resource

`internal/auth/catalog.go` belum memuat `reports`, `payroll_reports`, `report_export`, atau `report_configs`. Katalog saat ini berakhir di resource Payroll + dashboard (`admin.dashboard`, `supervisor.dashboard`, `dashboard.switch`). M12 harus menambah resource tersebut agar muncul di User Management dan ikut migrasi.

---

## 5. Halaman Frontend

### 5.1 Route frontend

Sumber: `web/src/router/index.js:240-255`, permission map di `:363-374`.

| # | Path | Name | Permission map | Halaman | Menu | Status |
|---|------|------|----------------|---------|------|--------|
| 1 | `/admin/statistik` | `statistik` | `view reports` | `Statistik/Index.vue` | tidak (link dari Dashboard) | kanonik |
| 2 | `/admin/reports` | `reports` | `view reports` | `Reports/Index.vue` | tidak | **dead (mock)** |
| 3 | `/admin/reports/uang-makan` | `reports.uang-makan` | `view reports` | `Reports/UangMakan/Index.vue` + 3 tab | tidak | legacy |
| 4 | `/admin/reports/lembur` | `reports.lembur` | `view reports` | `Reports/Lembur/Index.vue` + 3 tab | tidak | legacy |
| 5 | `/admin/reports/lembur-uang-makan` | `reports.lembur-uang-makan` | `view reports` | `Reports/LemburUangMakan/Index.vue` + 2 tab | ya | kanonik |
| 6 | `/admin/reports/kehadiran` | `reports.kehadiran` | `view reports` | `Reports/Kehadiran/Index.vue` | ya | kanonik |
| 7 | `/admin/reports/payroll` | `reports.payroll` | `view payroll reports` | `Reports/Payroll/Index.vue` + 3 tab | ya | kanonik |
| 8 | `/admin/reports/bpjs` | `reports.bpjs` | `view payroll reports` | `Reports/Bpjs/Index.vue` | ya | kanonik |
| 9 | `/admin/reports/pph` | — | redirect | → `/admin/pph/laporan-tahunan` | tidak | redirect |
| 10 | `/admin/reports/rekap-uang-makan` | `reports.rekap-uang-makan` | `view reports` | `Reports/RekapUangMakan/Index.vue` + 2 tab | ya | kanonik |
| 11 | `/admin/reports/rekap-gaji` | `reports.rekap-gaji` | `view payroll reports` | `Reports/RekapGaji/Index.vue` | ya | kanonik |
| 12 | `/admin/reports/rekap-kerja` | `reports.rekap-kerja` | `view reports` | `Reports/RekapKerja/Index.vue` | ya | kanonik |
| 13 | `/admin/reports/rekap-pph-kompensasi` | `reports.rekap-pph-kompensasi` | `view payroll reports` | `Reports/RekapPphKompensasi/Index.vue` | ya | kanonik |
| 14 | `/admin/reports/karyawan-titipan` | — | redirect | → `/admin/employees/karyawan-titipan` | tidak | redirect |
| 15 | `/admin/reports/cuti` | `reports.cuti` | `view leave` | `Reports/Cuti/Index.vue` | ya | kanonik |

**Halaman Supervisor:** `web/src/Pages/Supervisor/Reports/Index.vue` memanggil `/api/v1/supervisor/reports/absensi`, tetapi backend `/api/v1/supervisor/**` **belum ada**. Tetap deferred sampai fase Supervisor.

### 5.2 Menu Admin

Sumber: `web/src/Layouts/Admin/Sidebar.vue:146-159`.

| # | Item | Route | Permission |
|---|------|-------|------------|
| 1 | Lembur & Uang Makan | `/admin/reports/lembur-uang-makan` | `view reports` |
| 2 | Laporan Kehadiran | `/admin/reports/kehadiran` | `view reports` |
| 3 | Laporan Payroll | `/admin/reports/payroll` | `view payroll reports` |
| 4 | Laporan BPJS | `/admin/reports/bpjs` | `view payroll reports` |
| 5 | Rekap Uang Makan | `/admin/reports/rekap-uang-makan` | `view reports` |
| 6 | Rekap Gaji | `/admin/reports/rekap-gaji` | `view payroll reports` |
| 7 | Rekap Kerja | `/admin/reports/rekap-kerja` | `view reports` |
| 8 | Laporan Cuti | `/admin/reports/cuti` | `view leave` |
| 9 | Rekap PPH & Kompensasi | `/admin/reports/rekap-pph-kompensasi` | `view payroll reports` |

Menu tidak memuat `Statistik`, `Reports/Index`, `UangMakan`, dan `Lembur`. `Statistik` hanya dapat dibuka dari tautan di `Dashboard.vue:82`.

### 5.3 Endpoint modul lain yang dipanggil halaman Report

| Endpoint | Dipanggil oleh | Guard endpoint | Risiko |
|----------|----------------|----------------|--------|
| `GET /api/v1/payroll/periods` | hampir semua halaman report | `payroll_periods`/`payroll_records`/`payroll_payslips`/`payroll_thr`/`payroll_configs`/`payroll_export` V | user Report tanpa izin Payroll gagal memuat periode |
| `GET /api/organization/work-bases?active_only=1` | `useWorkBaseStore` di semua halaman | `work_bases` V | user Report tanpa izin Org gagal memuat tab work base |
| `GET /api/v1/leave/periods` | Laporan Cuti | `leave` V | user Report tanpa izin Leave gagal memuat periode cuti |
| `GET /api/v1/settings/employee-data/groups` | halaman legacy Lembur/UangMakan | `employees` V | legacy; hilang bila legacy dihapus |
| `GET /api/v1/payroll/configs/gaji_karyawan` | TabPayroll, TabKirimAll | `payroll_configs` V | user Report tanpa izin Payroll gagal memuat config |
| `GET /api/v1/employees/karyawan-extra` | TabPayroll | `karyawan_extra` V | user Report tanpa izin Employee gagal memuat Extra |
| `PUT /api/v1/payroll/gaji-karyawan/{id}/transfer-info` | TabKirimAll | `payroll_records` U | **write dari halaman Report** |
| `PUT /api/v1/payroll/gaji-karyawan/bulk-update-cabang` | TabKirimAll | `payroll_records` U | **write dari halaman Report** |
| `PUT /api/v1/payroll/periods/{id}` | TabKirimAll | `payroll_periods` U | **write dari halaman Report** |
| `PUT /api/v1/payroll/configs/gaji_karyawan` | TabPayroll | `payroll_configs` U | **write dari halaman Report** |

### 5.4 Tombol ekspor/print

- Hampir semua tombol ekspor/print **tidak** digantungkan pada izin ekspor; hanya `TabKirimAll`/`TabPayroll` yang memakai `canUpdate` untuk aksi Payroll.
- Backend tetap menolak dengan `403` bila permission tidak ada, sehingga tombol yang terlihat bisa gagal tanpa umpan balik.
- `ReportSettingsModal.vue` (dipakai `LemburUangMakan/Index.vue`) membaca/menulis `/api/v1/settings/report-configs/{type}` tanpa guard UI `manage report configs`.

### 5.5 Pengaturan section per laporan

**Kondisi saat ini:**

| Laporan | Section saat ini | Sumber label/urutan | HR bisa atur dari halaman? |
|---------|------------------|---------------------|----------------------------|
| Laporan Payroll | Custom, dinamis dari config | `payroll_configs.gaji_karyawan.sections` + `section_labels` | **Ya**, lewat tombol Setting di `TabPayroll` (`GajiKaryawanSettings.vue`), tetapi hanya jika `payroll_configs` U |
| Lembur & Uang Makan | Satu section per grup | `employee_group_masters` label legacy + `sectionLetter` | **Tidak**; modal hanya memilih grup & rule |
| Rekap Uang Makan | Satu section per grup (turunan Lembur/UM) | sama | **Tidak** |
| Kehadiran | Satu section per grup | sama | **Tidak** |
| Rekap Kerja | Satu section per grup | sama | **Tidak** |
| Rekap Gaji | Satu section per grup | sama | **Tidak** |
| BPJS | Satu section per grup | sama | **Tidak** |
| Rekap PPh & Kompensasi | Satu section per grup | sama | **Tidak** |
| Cuti | Per departemen / work base / jenis cuti / karyawan | pilihan `group_by` | Bukan section grup |

**Bukti bug label grup:**

- `reports/shared.go:279` — `SELECT ... FROM employee_group_masters WHERE group_label = 'MANAJEMEN GAJI'`.
- `reports/shared.go:488` — `JOIN employee_group_masters g ... WHERE g.group_label = 'MANAJEMEN GAJI'`.
- `reports/handlers_rekap_gaji.go:246` — query grup aktif dengan label `MANAJEMEN GAJI`.
- DB: label aktif payroll adalah `base_group_karyawan` (7 grup aktif); `MANAJEMEN GAJI` hanya tersisa sebagai `employee_group_settings` yang sudah `deleted_at` 20 Okt 2026 dan tidak punya `employee_group_masters` aktif.
- Akibat: `groupMasters()` kosong, `GroupCode` kosong, semua karyawan masuk `__none`/`TANPA GROUP KARYAWAN`, filter `group_codes` tidak pernah cocok.

**Bentuk config section yang sudah ada:**

```json
{
  "sections": { "A": ["ALL IN", "DRIVER", "AUTO SPV"], "B": ["SECURITY"], "C": ["PRODUKSI"] },
  "section_labels": {
    "A": "A. KARYAWAN ALL IN (TETAP)",
    "B": "B. KARYAWAN (TETAP)",
    "C": "C. KARYAWAN (KONTRAK)"
  }
}
```

**Gap yang harus ditutup M12:**

1. Ganti label grup legacy dengan resolver payroll aktif (`payroll.ReadService.PayrollGroupLabel`/`GroupCodes`) atau `employees.ReadService`.
2. Sediakan editor section yang sama untuk **setiap laporan yang punya section grup**, dibuka dari **halaman laporan masing-masing**.
3. Model config section harus mendukung: nama section bebas, daftar grup per section, urutan section, satu grup hanya di satu section, dan section kosong sementara (buat nama dulu, link grup kemudian).
4. Laporan Payroll tetap memakai `payroll_configs.gaji_karyawan` karena section-nya juga menentukan keikutsertaan payroll dan berkas transfer. Laporan lain memakai `report_configs` milik Report.
5. Backend harus menerima section kosong (minimal satu section total) dan memberi pesan validasi yang spesifik; saat ini `validPayrollSections` menolak semua section tanpa grup.


---

## 6. Pemakaian Lintas Modul

### 6.1 Aliran data

```
Employee (identitas, penempatan, gaji, grup)
  ├── Attendance (att_prepares, employee_overtime, sch_holidays)
  ├── Leave (leave_requests, leave_types, leave_periods)
  ├── Payroll (pay_periods, pay_records)
  ├── BPJS (iuran)  ── lewat bpjs.ReadService
  ├── PPh (employee_pph) ── lewat pph/readservice
  └── Kasbon (potongan) ── tidak dibaca langsung; snapshot di pay_records.cashbon
        ↓
Report (agregasi, ekspor, print)
        ↓
Dashboard + Statistik (ringkasan lintas buku)
```

### 6.2 Kontrak yang sudah dipakai Report

| Modul | Kontrak | Dipakai di |
|-------|---------|------------|
| Payroll | `payroll/readservice` (`Records`, `Config`, `GroupCodes`, `SalaryValues`) | `service.go`, `handlers_payroll.go`, `handlers_rekap_gaji.go`, `dashboard/module.go` |
| PPh | `pph/readservice.ForPeriod` | `handlers_pph.go` |
| BPJS | `bpjs.ReadService.ForPeriod` | `handlers_bpjs.go`, `handlers_rekap_gaji.go` |
| Employee/domain | `domain.PeriodMembers`, `domain.InWorkBasePeriod` | `shared.go`, `handlers_leave.go` |

### 6.3 Kontrak yang belum ada / kurang

| Kebutuhan Report | Kondisi sekarang | Dampak |
|------------------|------------------|--------|
| Bulk `att_prepares` per periode/work base | `attendance.ReadService.PreparesBetween` hanya per karyawan | N+1 atau query langsung |
| `employee_overtime` per periode/employee | tidak ada | query langsung di 3 berkas |
| Hari libur (`sch_holidays`) | tidak ada | query langsung di 3 berkas |
| Roster shift | tidak ada | query langsung (legacy) |
| Daftar & detail pengajuan cuti per leave period | hanya `ApprovedDaysInRange` | query langsung |
| Saldo cuti massal | `BalancesForPeriod` ada | sudah bisa dipakai |
| Identitas karyawan massal (nama, NIP, rekening, KPJ, PTKP) | `domain.Profiles` sebagian | `loadEmployeeDetails` query besar |
| Penempatan massal (departemen, jabatan, work base, tanggal masuk) | `domain.ActivePlacements` sebagian | query langsung |
| Gaji efektif per tanggal | `payroll.SalaryValuesBatch` per periode | query langsung di `service.go`/dashboard |
| Grup karyawan & label | `payroll.ReadService.GroupCodes` sebagian | `groupMasters` query langsung |
| Kompensasi karyawan | tidak ada | query langsung |
| Kontrak karyawan | tidak ada | query langsung di dashboard |
| Daftar work base aktif | endpoint Org | butuh izin `work_bases` |
| `report_configs` | ditulis `settingsdata` | pemilik tidak sesuai |

### 6.4 Ketergantungan paket

- `reports` mengimpor `bpjs`, `payroll/readservice`, `pph/readservice`, `internal/domain` — arah impor sudah benar (tidak ada siklus).
- `dashboard` mengimpor `payroll/readservice` — benar.
- Tidak ada impor `reports` dari modul lain; Report adalah konsumen terakhir.
- Jangan menambah impor `reports` ke modul sumber (akan menciptakan siklus).

---

## 7. Kandidat Dead/Duplicate/Orphan/Gap

| # | Temuan | Bukti | Klasifikasi | Usulan |
|---|--------|-------|-------------|--------|
| 1 | Halaman `/admin/reports` memakai data mock (`PAY-2026-05`, departemen hardcoded) | `Reports/Index.vue:112+`; tidak ada di menu | dead page | hapus route + file |
| 2 | Halaman `/admin/reports/lembur` + 3 tab | tidak ada di menu; hanya router | legacy page | hapus setelah legacy route dihapus |
| 3 | Halaman `/admin/reports/uang-makan` + 3 tab | tidak ada di menu; hanya router | legacy page | hapus setelah legacy route dihapus |
| 4 | 9 route legacy lembur (`/lembur/*`) + 15 route legacy uang makan (`/uang-makan/*`) | `module.go:18-51` | dead/legacy route | hapus; kanonik `lembur-uang-makan` + `rekap-uang-makan` |
| 5 | Route print legacy (8) | `module.go` | legacy route | hapus; print browser di halaman kanonik |
| 6 | `print reports` permission | hanya dipakai route legacy print | permission mati setelah cleanup | retire atau petakan ke `report_export` |
| 7 | `rekap-kerja/export-combined` | handler sama, tanpa parameter pembeda | duplicate route | hapus atau beri perilaku berbeda |
| 8 | `kirim-audit` + `kirim-audit/export` | UI menyembunyikan tab; `supervisor_breakdowns` 0 baris | dead route | hapus handler + route |
| 9 | `supervisor_breakdowns` dibaca Core Report | `handlers_payroll.go:570` | cross-engine leak | hapus; laporan berbasis Supervisor ditunda |
| 10 | `Reports/KaryawanTitipan/Index.vue` | diimpor oleh `Employees/KaryawanTitipan/Index.vue`; route Employee memakainya | **bukan orphan** | pertahankan; jangan hapus |
| 11 | Redirect `reports/karyawan-titipan` | `index.js:254` | dead redirect | hapus |
| 12 | Redirect `reports/pph` | `index.js:249` | redundant redirect | hapus (menu PPh sudah ada) |
| 13 | `attendance_overtime_setting` default di `settingsdata/reportconfigs.go` | M7 memakai `page_settings` | dead config branch | hapus |
| 14 | `GET /api/v1/settings/report-configs` (index) | tidak dipanggil frontend | unused route | hapus atau pertahankan untuk admin |
| 15 | `report_configs.scope_type/scope_id/effective_date/end_date/version` | tidak dipakai kode | dead columns | dokumentasikan; jangan dipakai |
| 16 | `TabPayroll` editor `payroll_configs` | `TabPayroll.vue:565-574` | write di Report | pindah ke halaman konfigurasi Payroll |
| 17 | `TabKirimAll` edit transfer/tanggal penggajian | `TabKirimAll.vue:382-427` | write di Report | pindah ke Payroll (aksi transfer) |
| 18 | Dropdown periode via `/api/v1/payroll/periods` | 12 halaman | cross-permission gap | tambah endpoint opsi Report |
| 19 | Work base via `/api/organization/work-bases` | `Stores/workBase.js` | cross-permission gap | endpoint opsi Report |
| 20 | Periode cuti via `/api/v1/leave/periods` | `Cuti/Index.vue:390` | cross-permission gap | endpoint opsi Report |
| 21 | Grup via `/api/v1/settings/employee-data/groups` | legacy Lembur/UM | cross-permission gap | hilang bersama legacy |
| 22 | `Karyawan Extra` via `/api/v1/employees/karyawan-extra` | `TabPayroll.vue:650` | cross-permission gap | sertakan di respons Report atau endpoint opsi |
| 23 | Tidak ada route matrix/RBAC test Report/Dashboard | hanya `service_umcode_test.go` | test gap | tambah route + RBAC + integrasi |
| 24 | Dashboard/Statistik query langsung 13+ tabel | `dashboard/module.go`, `statistik.go` | contract gap | migrasi ke readservice |
| 25 | Label grup laporan hardcode `MANAJEMEN GAJI` | `reports/shared.go:279,488`, `handlers_rekap_gaji.go:246`; label aktif `base_group_karyawan` | **bug fungsional** | pakai resolver payroll/Employee |
| 26 | Kehadiran/Rekap Kerja/Rekap Gaji/BPJS/PPh/Lembur-UM tidak punya editor section | hanya satu section per grup otomatis | fitur kurang | section config per `report_type` + editor per halaman |
| 27 | Section payroll tidak bisa dibuat kosong | `validPayrollSections` menolak section tanpa grup; UI hanya pesan generik | UX/validation gap | izinkan section kosong sementara + pesan spesifik |
| 28 | Section belum bisa digabung/diurutkan dari halaman laporan | label `sectionLetter` otomatis per grup | fitur kurang | nama section bebas, gabung grup, urutan array |

---

## 8. Temuan Data pada DB Lokal (Read-Only)

| Pemeriksaan | Hasil |
|-------------|-------|
| `report_configs` | 1 baris (`lembur_uang_makan`), `employee_groups` kosong |
| `supervisor_breakdowns` | **0 baris** (seluruh tabel kosong) |
| `supervisor_att_snapshot`, `supervisor_attendances`, `supervisor_employee_groups`, `supervisor_payrolls` | ada, tidak dibaca Report |
| `permission_scopes` | 164 baris / 47 resource; 0 resource Report |
| Role | 8 role: superadmin, hrmanager, hr_ast, hrbranch, hrb_ast, manajemen, adm_manager, management |
| Grant `view reports` | 6 role (superadmin, hrmanager, hr_ast, hrb_ast, hrbranch, manajemen) |
| Grant `view payroll reports` | 6 role (sama) |
| Grant `view leave` | 6 role (sama) |
| Grant `export reports` / `print reports` / `export leave` | 3 role (superadmin, hrmanager, hr_ast) |
| Grant `manage report configs` | 3 role (superadmin, hrmanager, hr_ast) |
| `admin.dashboard` scope | role 2, 3, 6, 8 |
| `management` (role 8) | punya `admin.dashboard`, `dashboard.switch`, `supervisor.dashboard`; **tidak** punya `view reports` |
| `employees` | 212 baris |
| `pay_periods` | 13 baris |
| `pay_records` | 407 baris |
| `att_prepares` | 24.488 baris |
| `employee_overtime` | 6.386 baris |
| `leave_requests` | 1.580 baris |
| `employee_salaries` | 212 baris |
| `employee_compensations` | 124 baris |
| API live `/api/health` | **200** |

---

## 9. Verifikasi Baseline

Dijalankan 8 Desember 2026 pada `master` `9282e8e`:

| Perintah | Hasil |
|----------|-------|
| `go build ./...` | **lulus** |
| `go vet ./...` | **lulus** |
| `go test ./internal/modules/reports/... ./internal/modules/dashboard/... ./internal/auth/... ./internal/platform/dbpolicy/...` | **lulus** (reports/auth/dbpolicy ok; dashboard tanpa test) |
| `curl /api/health` | **200** |
| `chi.Walk` / pencocokan route | 60 route Report + 4 route Dashboard/Statistik |
| Smoke Report | hanya `rekap-gaji` dan `laporan-kehadiran` (`scripts/smoke.mjs:59-60`) |
| Frontend | `node_modules` tersedia; build belum dijalankan pada baseline ini |

**Utang verifikasi yang harus ditutup M12:**

1. Route matrix Report + Dashboard (64 route).
2. RBAC matrix: V-only GET `200`, mutasi/konfigurasi `403`; tanpa V semua `403`; management GET `200`, tulis `403`.
3. Integrasi rekonsiliasi angka Report vs sumber (payroll, BPJS, PPh, attendance, leave).
4. Smoke ekspor/print semua laporan kanonik.
5. Pemeriksaan tidak ada write ke tabel sumber (grep + SQL read-only).
6. Build frontend + sweep route.
