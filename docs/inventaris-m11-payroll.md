# Inventaris Baseline M11 — Payroll

**Tanggal:** 7 Desember 2026
**Paket kerja:** M11-01 (baseline inventory)
**Status:** baseline M11-01 — disusun 7 Desember 2026. Angka di bawah adalah baseline sebelum perubahan.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A (M11 Payroll), `docs/catatanku.md`, `docs/rencana-modul-m10-pph.md` §5–§6 dan §16–§17, `docs/inventaris-m10-pph.md`, `docs/rencana-modul-m9-non-employee.md` §5–§6, `docs/rencana-modul-m8-bpjs.md` §5–§6, `docs/rencana-modul-m7-attendance.md` §5–§6, `docs/rencana-modul-m6-leave.md`, `docs/rencana-modul-m5-kasbon.md`, `docs/rencana-modul-m3-employee.md` §5–§6, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, dan `docs/inventaris-m1-data-master.md`.
**Cakupan:** `internal/modules/payroll/**`, `internal/modules/settings` (payroll-configs, payroll umum, lock password), tabel `pay_periods`, `pay_records`, `payroll_configs`, `salary_components`, `thr_configs`, `employee_thr`, permission lama, halaman Admin Payroll, menu/route, serta pemakaian lintas modul (Employee, Attendance, Leave, Kasbon, BPJS, PPh, Non-Employee, Reports, Dashboard, Settings).
**Metode:** pembacaan kode Go/Vue, `cmd/routedump`, grep pemakaian lintas modul, verifikasi **read-only** pada DB lokal `hris_go` (skema, index, permission, role grant, isi tabel), dan uji **read-only** API live `http://127.0.0.1:8090` pada 7 Desember 2026. Tidak ada `ALTER`, `INSERT`, `UPDATE`, atau `DELETE` ke DB.

> **Temuan kritis baseline:** Payroll saat ini **tidak menampilkan karyawan**. API `GET /api/v1/payroll/gaji-karyawan?period_id=11&work_base_id=1` mengembalikan `200` dengan `data: []`, `excluded: { count: 205, groups: ["TANPA GROUP"] }`, dan `GET /api/v1/payroll/configs/gaji_karyawan` mengembalikan `group_options: []`. Penyebabnya: `groupCodesFor` masih memakai `group_label = 'MANAJEMEN GAJI'` (`internal/modules/payroll/util.go:562-567`), sedangkan data M3 sekarang memakai tab `employee_group_settings` dengan `group_label = 'base_group_karyawan'`. Perbaikan label grup adalah paket inti M11.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Route backend Payroll Core | **22** |
| Route Settings terkait payroll | **21** (2 pengaturan payroll, 2 lock password, 17 payroll-configs) |
| Route Reports terkait payroll | **13** (10 `/api/v1/laporan/payroll/*`, 3 `/api/v1/reports/rekap-gaji*`) |
| Route Dashboard terkait payroll | **2** (`/api/v1/statistik/payroll`, `/api/v1/statistik/payroll/komposisi`) |
| Halaman frontend Admin milik Payroll | **7 route** (12 file Vue) |
| Halaman frontend BPJS di bawah path Payroll | **3** (milik M8) |
| Halaman frontend Supervisor (deferred) | **3** payroll + 1 master THR |
| Menu Admin | **5 item** payroll (2 salah tempat di Data Master, 3 di grup Payroll) |
| Permission lama Core Payroll | **15** (ID 102–112 dan 123–126) |
| Permission lama Supervisor Payroll | **13** (deferred, out of scope) |
| Permission Reports terkait payroll | **1** (`view payroll reports`) |
| Tabel milik M11 | **6** (`pay_periods`, `pay_records`, `payroll_configs`, `salary_components`, `thr_configs`, `employee_thr`) |
| Rule `dbpolicy` untuk tabel M11 | **3 dari 6** (`pay_periods`, `pay_records`, `salary_components`) |
| Baris `permission_scopes` resource Payroll | **0** dari **146 baris / 41 resource** |
| Grant langsung user (`model_has_permissions`) | **0** |
| Baris `pay_periods` | **13** (12 periode 2026 + 1 Januari 2027) |
| Baris `pay_records` | **407** (396 `generated`, 11 `draft`, 0 `locked`) |
| Baris `pay_records` dengan `pph <> 0` | **0** |
| Baris `payroll_configs` | **1** (`gaji_karyawan`) |
| Baris `salary_components` | **6** |
| Baris `thr_configs` | **3** (semuanya `is_active = 1`, tumpang tindih) |
| Baris `employee_thr` | **0** |
| Baris `employee_salary_components` | **11.727** |
| Baris `employee_period_members` | **2.363** |
| API live periode 11 (baseline) | **0 baris**, **205** karyawan dikecualikan `TANPA GROUP`, `group_options` **0** |
| Kandidat dead/duplikat/orphan/gap | **40 kelompok** (lihat §7) |

---

## 2. Route Backend M11

Mount: `internal/router/router.go:62-63` → `payroll.Mount(r, d)` dan `bpjs.Mount(r, d, payroll.SalaryValues)`.

### 2.1 Route Payroll Core (22)

Sumber: `internal/modules/payroll/module.go:21-53`. Base path **`/api/v1/payroll`**. Semua masih memakai `auth.RequirePermission(...)`, belum V/C/U/D, dan **belum** ada `RequireManagementReadOnly`.

| # | Method | Path | Permission lama | Handler | Kelompok |
|---|--------|------|-----------------|---------|----------|
| 1 | GET | `/periods` | `view payroll` | `periodsIndex` | Periode |
| 2 | POST | `/periods` | `manage payroll periods` | `periodStore` | Periode |
| 3 | GET | `/periods/{id}` | `view payroll` | `periodShow` | Periode |
| 4 | PUT | `/periods/{id}` | `manage payroll periods` | `periodUpdate` | Periode |
| 5 | PATCH | `/periods/{id}` | `manage payroll periods` | `periodUpdate` | Periode |
| 6 | DELETE | `/periods/{id}` | `manage payroll periods` | `periodDestroy` | Periode |
| 7 | GET | `/gaji-karyawan` | `view payroll` | `gajiIndex` | Gaji |
| 8 | POST | `/gaji-karyawan/simpan` | `generate payroll` | `gajiSimpan` | Siklus |
| 9 | POST | `/gaji-karyawan/finalisasi` | `close payroll` | `gajiFinalisasi` | Siklus |
| 10 | POST | `/gaji-karyawan/lock` | `lock payroll` | `gajiLock` | Siklus |
| 11 | POST | `/gaji-karyawan/unlock` | `unlock payroll` | `gajiUnlock` | Siklus |
| 12 | POST | `/gaji-karyawan/sync-missing` | `generate payroll` | `gajiSyncMissing` | Siklus |
| 13 | PUT | `/gaji-karyawan/bulk-update-cabang` | `edit payroll` | `gajiBulkUpdateCabang` | Transfer |
| 14 | PUT | `/gaji-karyawan/{id}/upah-lembur` | `edit payroll` | `gajiUpahLembur` | Koreksi |
| 15 | PUT | `/gaji-karyawan/{id}/transfer-info` | `edit payroll` | `gajiTransferInfo` | Transfer |
| 16 | GET | `/configs/{type}` | `view payroll` | `configShow` | Konfigurasi |
| 17 | PUT | `/configs/{type}` | `manage payroll configs` | `configUpdate` | Konfigurasi |
| 18 | GET | `/payslips` | `print payslip` | `payslipIndex` | Slip |
| 19 | GET | `/thr` | `view thr` | `thrIndex` | THR |
| 20 | POST | `/thr/generate` | `generate thr` | `thrGenerate` | THR |
| 21 | PUT | `/thr/{id}` | `generate thr` | `thrUpdate` | THR |
| 22 | DELETE | `/thr/{id}` | `generate thr` | `thrDestroy` | THR |

**Catatan route:**

- Tidak ada route ekspor di modul Payroll. `payroll/xlsx.go` (125 baris) tidak direferensikan fungsi lain.
- `POST /periods` dan update periode boleh mengubah tanggal walau `pay_records` sudah `generated`.
- `bulk-update-cabang` menerima `work_base_id = 0` (semua buku).
- `unlock` membandingkan password plaintext dari `system_settings` (`gaji.go:1194-1199`).
- `lock`/`unlock` menelan error update (`_ = updates.Updates(...)`, `gaji.go:1146,1206`).
- `sync-missing` membuat baris `draft` walau periode sudah lewat; tidak ada delete baris payroll.
- `GET /gaji-karyawan` memilih mode `on_the_fly` bila `today() <= end_date` (`gaji.go:412-416`), sehingga snapshot `draft` yang baru disimpan tidak tampil sampai periode berakhir.
- `finalisasi` tidak memeriksa anggota yang belum punya baris; anggota yang tidak punya record dilewati diam-diam.

### 2.2 Route Settings terkait payroll (21)

Sumber: `internal/modules/settings/module.go:45-104`. Semua berada di paket `settings`, bukan `payroll`.

| # | Method | Path | Permission lama | Handler | Tabel |
|---|--------|------|-----------------|---------|-------|
| 1 | GET | `/api/v1/settings/payroll` | `manage page settings` | `getPayrollSettings` | `system_settings` |
| 2 | POST | `/api/v1/settings/payroll` | `manage page settings` | `updatePayrollSettings` | `system_settings` |
| 3 | GET | `/api/v1/settings/payroll-lock-password` | `manage payroll lock password` | `getPayrollLockPassword` | `system_settings` |
| 4 | PUT | `/api/v1/settings/payroll-lock-password` | `manage payroll lock password` | `updatePayrollLockPassword` | `system_settings` |
| 5 | GET | `/api/v1/settings/payroll-configs/components` | `manage payroll configs` | `getComponents` | `salary_components` |
| 6 | POST | `/api/v1/settings/payroll-configs/components` | `manage payroll configs` | `storeComponent` | `salary_components` |
| 7 | PUT | `/api/v1/settings/payroll-configs/components/{id}` | `manage payroll configs` | `updateComponent` | `salary_components` |
| 8 | DELETE | `/api/v1/settings/payroll-configs/components/{id}` | `manage payroll configs` | `destroyComponent` | `salary_components` |
| 9 | GET | `/api/v1/settings/payroll-configs/work-patterns` | `view work patterns` | `getWorkPatterns` | `sch_work_patterns` |
| 10 | GET | `/api/v1/settings/payroll-configs/overtime` | `manage payroll configs` | `getOvertime` | `overtime_rules` |
| 11 | POST | `/api/v1/settings/payroll-configs/overtime` | `manage payroll configs` | `storeOvertime` | `overtime_rules` |
| 12 | PUT | `/api/v1/settings/payroll-configs/overtime/{id}` | `manage payroll configs` | `updateOvertime` | `overtime_rules` |
| 13 | DELETE | `/api/v1/settings/payroll-configs/overtime/{id}` | `manage payroll configs` | `destroyOvertime` | `overtime_rules` |
| 14 | GET | `/api/v1/settings/payroll-configs/calculator` | `manage payroll configs` | `getCalculator` | `attendance_calculator_configs` |
| 15 | POST | `/api/v1/settings/payroll-configs/calculator` | `manage payroll configs` | `storeCalculator` | `attendance_calculator_configs` |
| 16 | PUT | `/api/v1/settings/payroll-configs/calculator/{id}` | `manage payroll configs` | `updateCalculator` | `attendance_calculator_configs` |
| 17 | DELETE | `/api/v1/settings/payroll-configs/calculator/{id}` | `manage payroll configs` | `destroyCalculator` | `attendance_calculator_configs` |
| 18 | GET | `/api/v1/settings/payroll-configs/thr` | `manage payroll configs` | `getThr` | `thr_configs` |
| 19 | POST | `/api/v1/settings/payroll-configs/thr` | `manage payroll configs` | `storeThr` | `thr_configs` |
| 20 | PUT | `/api/v1/settings/payroll-configs/thr/{id}` | `manage payroll configs` | `updateThr` | `thr_configs` |
| 21 | DELETE | `/api/v1/settings/payroll-configs/thr/{id}` | `manage payroll configs` | `destroyThr` | `thr_configs` |

**Catatan route:**

- Route 5–8 dan 18–21 menulis tabel milik Payroll dari paket `settings`.
- Route 10–17 menulis tabel milik Attendance (M7) dari paket `settings`; handler overtime memakai `attendance.ConfigService`, tetapi calculator menulis `attendance_calculator_configs` langsung (`settings/payroll_configs2.go:279-319`).
- Route 9 menduplikasi `GET /api/schedule/work-patterns` (`internal/modules/schedule/module.go:23`).
- Route 1–4 memakai permission `manage page settings` / `manage payroll lock password`, bukan resource payroll.
- `configShow/configUpdate` menerima `{type}` bebas; tipe selain `gaji_karyawan` ditulis apa adanya.

### 2.3 Route Reports dan Dashboard terkait Payroll (milik M12/Dashboard)

Sumber: `internal/modules/reports/module.go:58-92`, `internal/modules/dashboard/module.go:31-32`.

| # | Method | Path | Permission | Pemilik |
|---|--------|------|------------|---------|
| 1 | GET | `/api/v1/reports/rekap-gaji` | `view payroll reports` | M12 |
| 2 | GET | `/api/v1/reports/rekap-gaji/export` | `view payroll reports` | M12 |
| 3 | GET | `/api/v1/reports/rekap-gaji/groups` | `view payroll reports` | M12 |
| 4 | GET | `/api/v1/laporan/payroll/laporan-payroll` | `view payroll reports` | M12 |
| 5 | GET | `/api/v1/laporan/payroll/laporan-payroll/export` | `view payroll reports` | M12 |
| 6 | GET | `/api/v1/laporan/payroll/kirim-audit` | `view payroll reports` | M12 |
| 7 | GET | `/api/v1/laporan/payroll/kirim-audit/export` | `view payroll reports` | M12 |
| 8 | GET | `/api/v1/laporan/payroll/kirim-all` | `view payroll reports` | M12 |
| 9 | GET | `/api/v1/laporan/payroll/kirim-all/export` | `view payroll reports` | M12 |
| 10 | GET | `/api/v1/laporan/payroll/detail` | `view payroll reports` | M12 |
| 11 | GET | `/api/v1/laporan/payroll/detail/export` | `view payroll reports` | M12 |
| 12 | GET | `/api/v1/laporan/payroll/resume` | `view payroll reports` | M12 |
| 13 | GET | `/api/v1/laporan/payroll/resume/export` | `view payroll reports` | M12 |
| 14 | GET | `/api/v1/statistik/payroll` | `view payroll reports` | Dashboard |
| 15 | GET | `/api/v1/statistik/payroll/komposisi` | `view payroll reports` | Dashboard |

Route ini tetap milik M12/Dashboard. M11 hanya menyediakan kontrak baca `payroll/readservice` agar tidak query langsung ke tabel Payroll.

### 2.4 Route Supervisor (deferred)

Frontend memiliki `/supervisor/payroll`, `/supervisor/payroll/slip`, `/supervisor/payroll/thr`, dan `/supervisor/master/thr`, tetapi backend `/api/v1/supervisor/**payroll**` belum ada. Permission `view supervisor payroll`, `view supervisor payslips`, `view supervisor thr`, `manage supervisor thr configs`, dan permission breakdown/export Supervisor tetap deferred sampai fase Supervisor.

---

## 3. Tabel MySQL

Skema sudah ada di DB produksi; tidak ada DDL di repo. Hasil verifikasi read-only `hris_go`:

### 3.1 `pay_periods`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid`, `(period_year, period_month)` |
| FK | `system_setting_id` → `system_settings`, `created_by/updated_by` → `users` |
| Baris | **13** (`AUTO_INCREMENT=91`) |

Kolom: `uuid`, `name`, `period_year`, `period_month`, `status` (`active`/`inactive`), `start_date`, `end_date`, `tanggal_penggajian`, `is_split`, `system_setting_id`, audit (`created_by`, `updated_by`, `created_at`, `updated_at`, `deleted_at`).

**Temuan skema:**

- Unique `(period_year, period_month)` **tidak menyertakan `deleted_at`**; periode yang di-soft-delete memblokir pembuatan periode baru dengan tahun/bulan sama (`periods.go:310-327`).
- `status` tidak dipakai untuk validasi endpoint; periode `inactive` tetap bisa diproses.
- `system_setting_id` tidak dipakai kode.
- `periodsIndex` mengembalikan `total_employees: 0` dan `total_amount: 0` hardcoded (`periods.go:105-107`).
- Delete periode hanya soft-delete; `pay_records` lama tetap ada dan menjadi orphan secara logis.
- Update periode mengizinkan perubahan `start_date`/`end_date`/`is_split` walau sudah ada `pay_records` generated (`periods.go:239-297`).

### 3.2 `pay_records`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid`, `(employee_id, pay_period_id, segment)` |
| FK | `pay_period_id` → `pay_periods` (CASCADE), `employee_id` → `employees` (CASCADE), `att_record_id` → `att_records` (SET NULL), audit → `users` |
| Check | `config_snapshot` JSON valid |
| Baris | **407** (`AUTO_INCREMENT=408`) |

Kolom: `uuid`, `pay_period_id`, `employee_id`, `att_record_id`, `segment` (A/B/null), `gaji_pokok`, `premi`, `tj_masa_kerja`, `tunjangan`, `hari_kerja`, `deduct_day`, `lm`, `lm_count`, `lembur_count`, `gaji`, `upah_lembur`, `premi_hadir`, `revisi`, `gaji_kotor`, `bpjs_tk`, `bpjs_ks`, `bpjs_pen`, `pph`, `cashbon`, `pot_kehadiran`, `pblt`, `gaji_bersih`, `status`, `notes`, `config_snapshot`, `locked_at`, `paid_at`, `created_by`, `updated_by`, `synced_at`, audit.

**Temuan skema dan data:**

- Status: **396 generated**, **11 draft**, **0 locked**.
- `config_snapshot`: **0 dari 407** terisi.
- `paid_at`: **0**; `synced_at`: **0**; `locked_at`: **0**.
- Unique `(employee, period, segment)` tidak efektif untuk `segment = NULL` di MySQL; saat ini 0 duplikat, tetapi constraint tidak mencegah duplikat NULL.
- 1 baris `pay_records` (id 376, periode 11, employee 158) tidak punya `employee_period_members`.
- 0 baris dengan `pph <> 0`.
- Formula `gaji_bersih` saat ini konsisten: `0` baris mismatch dari uji baseline.
- `pot_kehadiran` dicatat tetapi tidak dikurangkan langsung dari `gaji_bersih` (hari kerja sudah diprorata); konsisten dengan formula berjalan.
- Tidak ada kolom untuk potongan komponen non-slot; komponen gaji `type=deduction` tidak punya tempat di `pay_records`.

### 3.3 `payroll_configs`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid`, `config_type` |
| Check | `config` JSON valid |
| Baris | **1** (`gaji_karyawan`) |

Kolom: `uuid`, `scope_type`, `scope_id`, `effective_date`, `end_date`, `version`, `config_type`, `config`, `updated_by`, audit.

**Temuan:**

- Hanya `config_type = 'gaji_karyawan'` yang punya arti; berisi `sections` dan `section_labels` (A/B/C).
- `scope_type`, `scope_id`, `effective_date`, `end_date`, `version` tidak dipakai kode; tidak ada versi/temporal.
- `configShow`/`configUpdate` tidak membatasi `config_type`; tipe lain akan dibuat dengan `config` bebas.
- `configUpdate` menelan error baca user dan error update; respons tetap 200.
- `config_snapshot` tidak pernah diisi dari config ini.
- Dibaca langsung oleh Reports (`reports/handlers_payroll.go:21`) dan Dashboard (`dashboard/module.go:503`).

### 3.4 `salary_components`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid`, `code` |
| Index | `(is_active, urutan)`, `template` |
| Check | `konfigurasi` JSON valid |
| Baris | **6** |

Kolom: `uuid`, `scope_type`, `scope_id`, `effective_date`, `end_date`, `version`, `code`, `name`, `type` (`allowance`/`deduction`), `is_taxable`, `is_active`, `is_default`, `template`, `konfigurasi`, `urutan`, `description`, audit, `synced_at`, `deleted_at`.

Isi baseline:

| Code | Template | Konfigurasi | Entitlement |
|------|----------|-------------|-------------|
| `GAJI_POKOK` | `konektor` | `{"kolom":"gaji_pokok"}` | 2.363 |
| `PREMI` | `konektor` | `{"kolom":"premi"}` | 2.341 |
| `TUNJANGAN_MASA_KERJA` | `hitungan` | `masa_kerja_bertingkat` | 2.341 |
| `TUNJANGAN` | `konektor` | `{"kolom":"tunjangan"}` | 2.341 |
| `TUNJANGAN_LAIN` | `konektor` | `{"kolom":"tunjangan_lain"}` | 0 |
| `INSENTIF` | `konektor` | `{"kolom":"insentif"}` | 2.341 |

**Temuan:**

- `scope_type/scope_id/effective_date/end_date/version/synced_at` tidak dipakai.
- `is_taxable` tidak dibaca payroll maupun PPh.
- `type=deduction` tidak punya pengurangan di engine payroll.
- Template yang diterima validasi: `nominal`, `persentase`, `hitungan`, `konektor`; child `hitungan`: `tangga_tarif`, `tarif_per_jam`, `upah_per_jam`, `tarif_per_hari`, `masa_kerja_bertingkat` (`settings/payroll_configs.go:14-16`).
- Resolver payroll hanya mengimplementasikan `konektor`, `nominal`, dan `hitungan/masa_kerja_bertingkat` (`payroll/util.go:769-802,993-1018`). `persentase` dan empat child hitungan lain menghasilkan **0 tanpa error**.
- Slot konektor yang dibaca payroll hanya `GAJI_POKOK`, `PREMI`, `TUNJANGAN_MASA_KERJA`, `TUNJANGAN`. `TUNJANGAN_LAIN`, `INSENTIF`, `EXTRA_1`, `EXTRA_2` tidak masuk `gaji_kotor` payroll. PPh sudah menjumlahkan `TUNJANGAN_LAIN` dan `INSENTIF` (`pph/util.go:726-727`), sehingga gross PPh dan gross payroll berbeda.
- `employee_salaries` baseline: `tunjangan` 73 baris bukan nol, `premi` 200 baris bukan nol; `tunjangan_lain`, `insentif`, `extra_1`, `extra_2` semuanya **0**.
- Delete memakai soft-delete; `code` unik tidak menyertakan `deleted_at`, sehingga kode lama tidak bisa dipakai ulang (disengaja oleh handler `componentCodeTaken`).

### 3.5 `thr_configs`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid` |
| Baris | **3** (semua `is_active = 1`) |

Kolom: `uuid`, `scope_type`, `scope_id`, `effective_date`, `end_date`, `version`, `min_months`, `max_months`, `is_prorated`, `percentage`, `is_active`, audit, `synced_at`, `deleted_at`.

Baseline: `(1,60)`, `(1,NULL)`, `(1,1000)`, semuanya `percentage = 100`, `is_prorated = 1`.

**Temuan:**

- `thrGenerate` hanya memeriksa **ada** config aktif (`thr.go:269-274`); `min_months`, `max_months`, `is_prorated`, `percentage` tidak dipakai sama sekali.
- Tiga config aktif tumpang tindih; tidak ada aturan pemilihan bracket.
- Form THR dihitung dari `fullMonths`/`daysBetween`, bukan config.
- `scope_type/version/effective_date` tidak dipakai.

### 3.6 `employee_thr`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid`, `(employee_id, thr_year)` |
| FK | `employee_id` → `employees` (CASCADE), audit → `users` |
| Baris | **0** |

Kolom: `uuid`, `employee_id`, `thr_year`, `thr_month`, `gaji_pokok`, `premi`, `tunjangan_masa_kerja`, `join_date`, `reference_date`, `total_bulan`, `sisa_hari`, `lama_bekerja`, `thr_amount`, `pembulatan`, `total_thr`, `total_terima`, `no_account`, `status` (`draft`/`approved`/`paid`), `catatan`, audit, `deleted_at`.

**Temuan:**

- Tidak ada `work_base_id`; THR disimpan per karyawan per tahun, bukan per buku kerja. Karyawan yang muncul di dua buku akan bertabrakan pada unique `(employee_id, thr_year)`.
- `thrDestroy` soft-delete, tetapi `thrGenerate` mencari existing dengan `deleted_at IS NULL` lalu `INSERT`. Setelah hapus, generate ulang untuk tahun yang sama akan melanggar unique `(employee_id, thr_year)`.
- `status = approved/paid` tidak pernah ditulis oleh handler mana pun; statistik `sudah_approved`/`sudah_paid` selalu 0.
- `thrUpdate` hanya mengubah tunjangan, tunjangan masa kerja, THR, dan catatan; tidak ada transisi status.
- `thrDestroy` menelan error update.

### 3.7 Tabel bersama yang dibaca Payroll

| Tabel | Pemilik | Hak Payroll | Catatan |
|-------|---------|-------------|---------|
| `employees`, `employee_profiles`, `employee_work_histories`, `employee_salaries`, `employee_salary_components`, `employee_period_members`, `employee_group_masters`, `employee_group_members`, `employee_group_settings`, `extra_employees` | Employee (M3) | Read-only | Payroll menulis `employee_profiles.bank_cabang` lewat `employees.Service.UpdateBankCabang` |
| `work_bases`, `branches`, `companies`, `departments`, `positions`, `users` | Org (M2) | Read-only | Validasi/nama/audit |
| `system_settings` (`group='payroll'`) | MasterData dengan row owner Payroll | Read/write lewat `settings` saat ini | `fixed_working_day`, `split_days`, `payroll_lock_password` |
| `sch_holidays`, `sch_employee_shift_rosters` | Schedule (M4) | Read-only langsung | `holidaysFor`, `rosterMap` |
| `leave_periods`, `leave_types`, `leave_requests` | Leave (M6) | Read-only langsung | Saldo cuti slip; sebagian sudah lewat `leave.ReadService` |
| `employee_kasbon` | Kasbon (M5) | Read-only via `kasbon.NewService` | `AmountsForPeriod` |
| `employee_bpjs` | BPJS (M8) | Read-only via `bpjs.ReadService` | Iuran karyawan |
| `att_prepares` | Attendance (M7) | Read-only via `attendance.ReadService` | Hari kerja, lembur |
| `employee_pph` | PPh (M10) | **Belum dibaca** | `pph = 0` di payroll |
| `employee_overtime` | Attendance (M7) | Tidak dibaca payroll | Lembur sudah masuk `att_prepares` |

### 3.8 Penulis tabel payroll dari luar

| Lokasi | Tabel | Operasi |
|--------|-------|---------|
| `settings/payroll_configs.go:194,281,308` | `salary_components` | Insert/update/soft-delete |
| `settings/payroll_configs2.go:586,641,658` | `thr_configs` | Insert/update/soft-delete |
| `settings/payroll_configs2.go:281-319` | `attendance_calculator_configs` | Baca/tulis langsung (tabel M7) |
| `settings/payroll_configs2.go:185-275` + `attendance.ConfigService` | `overtime_rules`, `overtime_rule_details` | Insert/update/delete lewat service M7 |
| `settings/system_settings.go:150-321` | `system_settings` group payroll | Baca/upsert `payroll_config` dan `payroll_lock_password` |

Tidak ada modul lain yang menulis `pay_periods`, `pay_records`, `payroll_configs`, atau `employee_thr`.

### 3.9 Tabel yang membaca `pay_records`/`pay_periods` langsung

| Modul | Berkas | Tabel |
|-------|--------|-------|
| Attendance | `attendance/scope.go:77` via `domain.PeriodLocked`; `attendance/audit.go`, `prepare.go`, `rawlogs.go`, `sync.go`, `util.go` | `pay_records`, `pay_periods` |
| BPJS | `bpjs/handlers_contributions.go:34-56`, `handlers_membership.go:62,380` | `pay_records`, `pay_periods` |
| PPh | `pph/util.go:755-767`, `roster.go` | `pay_records`, `pay_periods` |
| Kasbon | `kasbon/module.go:343` | `pay_records` |
| Employee/employeedata | `employeedata/period.go:429-454`, `employees/workhistory_service.go:927`, `employees/employees.go:159-179` | `pay_records`, `pay_periods` |
| Reports | `reports/service.go:98-127`, `reports/handlers_payroll.go:181`, `reports/handlers_rekap_gaji.go` | `pay_records`, `pay_periods`, `payroll_configs` |
| Dashboard | `dashboard/module.go:273-379,503-531`, `dashboard/statistik.go:318-500` | `pay_records`, `pay_periods`, `payroll_configs`, `employee_group_*` |

---

## 4. Permission Lama dan Role

Hasil `SELECT` pada `hris_go`:

| ID | Permission | Dipakai route | Pemetaan generik saat ini | Catatan |
|----|------------|---------------|---------------------------|---------|
| 102 | `view payroll` | Ya (4 route + banyak halaman lain untuk dropdown periode) | `payroll` V → **deferred** (resource `payroll` tidak ada) | Periode, gaji, config GET |
| 103 | `generate payroll` | Ya (2 route) | `payroll` C → **deferred** | Simpan, sync-missing |
| 104 | `edit payroll` | Ya (3 route) | `payroll` U → **deferred** | Bulk cabang, upah lembur, transfer info |
| 105 | `lock payroll` | Ya (1 route) | `payroll` U → **deferred** | Lock |
| 106 | `unlock payroll` | Ya (1 route) | `payroll` U → **deferred** | Unlock |
| 107 | `close payroll` | Ya (1 route) | `payroll` U → **deferred** | Finalisasi |
| 108 | `export payroll` | **Tidak** | `payroll` V → deferred | Tidak ada route ekspor payroll |
| 109 | `print payslip` | Ya (1 route) | `payslip` V → deferred | Slip |
| 110 | `manage payroll periods` | Ya (4 route) | `payroll_periods` All → deferred | Periode CRUD |
| 111 | `manage payroll configs` | Ya (17 route settings + 1 payroll) | `payroll_configs` All | Komponen, THR config, overtime, calculator, config gaji |
| 112 | `manage payroll lock password` | Ya (2 route) | `payroll_lock_password` All → deferred | Hanya superadmin |
| 123 | `view thr` | Ya (1 route) | `thr` V → deferred | Daftar THR |
| 124 | `generate thr` | Ya (3 route) | `thr` C/U → deferred | Generate/update/delete THR |
| 125 | `manage thr configs` | **Tidak** | `thr_configs` All → deferred | THR config memakai `manage payroll configs` |
| 126 | `export thr` | **Tidak** | `thr` V → deferred | Tidak ada route ekspor THR |
| 131 | `view payroll reports` | Ya (13 route reports/dashboard) | `payroll_reports` V → deferred | Milik M12/Dashboard |

**Role grant (`role_has_permissions`) Core Payroll:**

| Role | Permission Core Payroll |
|------|-------------------------|
| `superadmin` (1) | 102–112, 123–126 |
| `hrmanager` (2) | 102–111, 123–126 (tanpa 112 lock password) |
| `hr_ast` (3) | 102, 108, 109, 123, 126 |
| `hrbranch` (4) | 102 |
| `hrb_ast` (5) | 102 |
| `manajemen` (6) | 102, 123 |
| `adm_manager` (7) | — |
| `management` (8) | — |

**Temuan permission:**

- **Lima belas permission Core** sudah dipakai kecuali `export payroll` dan `manage thr configs`.
- `permission_scopes` **belum punya satu pun baris resource Payroll**; 0 dari 146 baris / 41 resource.
- Tidak ada grant langsung di `model_has_permissions`.
- `view payroll` adalah permission paling luas (6 role) dan juga dipakai halaman Attendance/Leave/Reports untuk dropdown `GET /api/v1/payroll/periods`; mapping M11 harus mempertahankan akses ini.
- `manage payroll configs` menaungi tabel Payroll dan tabel Attendance sekaligus; pemisahan route wajib.
- `manage payroll lock password` hanya superadmin; jangan otomatis diberikan ke hrmanager.
- `view payroll reports` tetap milik M12; M11 tidak mengubah mapping-nya.

---

## 5. Halaman Frontend

Sumber: `web/src/router/index.js:45-55,213-222,357-363`, `web/src/Layouts/Admin/Sidebar.vue`.

### 5.1 Route Admin Payroll

| Halaman | Route | Komponen | Permission route lama | Status |
|---------|-------|----------|-----------------------|--------|
| Gaji Karyawan (Legacy) | `/admin/payroll/periods` | `Pages/Admin/Payroll/Periods/Index.vue` | `view payroll` | **Tidak ditautkan menu**; tombol Generate disabled |
| Penggajian | `/admin/payroll/periods/crud` | `Pages/Admin/Payroll/Periods/Crud.vue` | `manage payroll periods` | Aktif |
| Detail Periode | `/admin/payroll/periods/:id` | `Pages/Admin/Payroll/Periods/Detail.vue` | `view payroll` | **Tidak ditautkan/ tidak dipakai** |
| Gaji Karyawan | `/admin/payroll/gaji-karyawan` | `Pages/Admin/Payroll/GajiKaryawan/Index.vue` | `view payroll` | Aktif tetapi **0 baris** karena bug grup |
| Slip Gaji | `/admin/payroll/slip` | `Pages/Admin/Payroll/Slip/Index.vue` | `print payslip` | Aktif |
| Perhitungan THR | `/admin/payroll/thr` | `Pages/Admin/Payroll/Thr.vue` | `view thr` | Aktif |
| Konfigurasi Payroll | `/admin/payroll/configs` | `Pages/Admin/Payroll/Configs/Index.vue` | `manage payroll configs` | Aktif; 4 tab |

File pendukung: `Configs/Tabs/SalaryComponentsTab.vue`, `OvertimeRulesTab.vue`, `CalculatorConfigsTab.vue`, `ThrConfigsTab.vue`, `GajiKaryawan/Components/GajiKaryawanSettingsOffcanvas.vue`.

### 5.2 Route BPJS di bawah path Payroll (milik M8)

| Halaman | Route | Resource |
|---------|-------|----------|
| Keanggotaan BPJS | `/admin/payroll/bpjs/keanggotaan` | `bpjs_membership` V |
| Iuran BPJS | `/admin/payroll/bpjs/iuran` | `bpjs_contributions` V |
| Konfigurasi BPJS | `/admin/payroll/bpjs/konfigurasi` | `bpjs_configs` V |

### 5.3 Halaman terkait milik modul lain

| Halaman | Route | Pemilik | Catatan |
|---------|-------|---------|---------|
| Pengelolaan Gaji | `/admin/employees/salaries` | M3 | `employee_salaries` |
| Gaji Karyawan (nilai) | `/admin/employees/gaji-karyawan` | M3 | `employee_salaries` |
| Komponen Gaji | `/admin/employees/salaries/komponen` | M11 (katalog) | Route masih memakai `ROUTE_PERMISSIONS` `manage payroll configs` |
| Laporan Payroll | `/admin/reports/payroll` | M12 | `view payroll reports` |
| Rekap Gaji | `/admin/reports/rekap-gaji` | M12 | `view payroll reports` |
| Pengaturan Payroll | tab Settings | M11 (seharusnya) | `PayrollSettings.vue` memanggil `/settings/payroll*` |

### 5.4 Menu Admin

Sumber: `web/src/Layouts/Admin/Sidebar.vue:29-30,140-142`.

- **Data Master** (salah tempat):
  - Gaji & LTHR → `/admin/payroll/configs` (`manage payroll configs`)
  - Penggajian → `/admin/payroll/periods/crud` (`manage payroll periods`)
- **Payroll**:
  - Gaji Karyawan → `/admin/payroll/gaji-karyawan` (`view payroll`)
  - Slip Gaji → `/admin/payroll/slip` (`print payslip`)
  - Perhitungan THR → `/admin/payroll/thr` (`view thr`)
- **Laporan**:
  - Laporan Payroll, Rekap Gaji (`view payroll reports`, M12)

### 5.5 Endpoint yang Dipakai Halaman

| Halaman | Endpoint utama |
|---------|----------------|
| Gaji Karyawan | `GET /api/v1/payroll/periods`, `GET /configs/gaji_karyawan`, `GET /gaji-karyawan`, `POST /simpan`, `POST /finalisasi`, `POST /lock`, `POST /unlock`, `POST /sync-missing`, `PUT /{id}/upah-lembur`, `PUT /configs/gaji_karyawan` |
| Penggajian | `GET/POST/PUT/DELETE /periods`, `GET /gaji-karyawan` |
| Slip Gaji | `GET /periods`, `GET /payslips` |
| THR | `GET /periods`, `GET /thr`, `POST /thr/generate`, `PUT/DELETE /thr/{id}` |
| Konfigurasi Payroll | `GET/PUT /configs/gaji_karyawan`, `/settings/payroll-configs/components`, `/overtime`, `/calculator`, `/thr`, `/work-patterns` |
| Komponen Gaji (Employee) | `/settings/payroll-configs/components` |
| Pengaturan Payroll (Settings) | `/settings/payroll`, `/settings/payroll-lock-password` |
| Laporan Payroll | `GET /api/v1/payroll/periods`, `GET/PUT /configs/gaji_karyawan`, `PUT /gaji-karyawan/{id}/transfer-info`, `PUT /gaji-karyawan/bulk-update-cabang`, `PUT /periods/{id}`, `/laporan/payroll/*` |

`GET /api/v1/payroll/periods` dipanggil oleh **26 file frontend** lintas modul (Attendance, Leave, Employees, Reports, Schedule, Supervisor), sehingga path/permission-nya harus tetap stabil.

### 5.6 Gap Permission dan Work Base Frontend

| Lokasi | Masalah |
|--------|---------|
| `router/index.js:213-219,357-363` | Route Payroll belum memakai `meta.resource`/`meta.scope`; masih lewat `ROUTE_PERMISSIONS`. |
| `Layouts/Admin/Sidebar.vue:29-30,140-142` | Menu memakai `permission`, bukan `resource`/`scope`; dua item payroll salah tempat di Data Master. |
| `GajiKaryawan/Index.vue` | Tidak memakai `canView/canCreate/canUpdate/canDelete('payroll_records')`; tombol hanya bergantung state periode/status, bukan scope. |
| `Periods/Crud.vue` | Tombol CRUD tidak mengikuti `payroll_periods` V/C/U/D. |
| `Thr.vue` | Tombol Generate/Ubah/Hapus tidak mengikuti `payroll_thr`; tidak ada tombol status approved/paid. |
| `Slip/Index.vue` | Halaman mengikuti `print payslip`, belum resource `payroll_payslips`. |
| `Configs/Index.vue` + 4 tab | Tidak ada scope; semua tab dianggap satu permission `manage payroll configs`. |
| `Configs/Tabs/OvertimeRulesTab.vue`, `CalculatorConfigsTab.vue` | Milik Attendance tetapi tampil di halaman Payroll dan memakai `manage payroll configs`. |
| `GajiKaryawanSettingsOffcanvas.vue:48` | Memakai `permission.can('manage payroll configs')`, bukan `canUpdate('payroll_configs')`. |
| `Employees/SalaryComponents/Index.vue:32` | Endpoint settings; route guard `manage payroll configs`; harus pindah ke resource payroll. |
| `Settings/Partials/PayrollSettings.vue` | Mengubah pengaturan payroll dan lock password dengan `manage page settings`/`manage payroll lock password`. |
| `Reports/Payroll/TabPayroll.vue:565` | Menyimpan config Payroll dari halaman Reports yang hanya punya `view payroll reports`; backend menolak `403`. |
| `Reports/Payroll/TabKirimAll.vue:377-419` | Mengubah `transfer-info`, `bulk-update-cabang`, dan `tanggal_penggajian` dari halaman Reports dengan `view payroll reports`; backend butuh `edit payroll`/`manage payroll periods`. |
| `RolePermissionsTab.vue:191-193` | Belum ada grup **Payroll**; resource baru akan masuk “Lainnya”. |

### 5.7 Halaman Supervisor (deferred, out of scope M11)

| Halaman | Route | Permission route | Endpoint |
|---------|-------|------------------|----------|
| Gaji Karyawan | `/supervisor/payroll` | `view supervisor payroll` | belum ada |
| Slip Gaji | `/supervisor/payroll/slip` | `view supervisor payslips` | belum ada |
| Perhitungan THR | `/supervisor/payroll/thr` | `view supervisor thr` | belum ada |
| Konfigurasi THR | `/supervisor/master/thr` | `manage supervisor thr configs` | belum ada |

---

## 6. Pemakaian Lintas Modul

### 6.1 Penulis tabel Payroll dari luar

| Lokasi | Tabel | Operasi |
|--------|-------|---------|
| `settings/payroll_configs.go:194,281,308` | `salary_components` | Insert/update/soft-delete |
| `settings/payroll_configs2.go:586,641,658` | `thr_configs` | Insert/update/soft-delete |
| `settings/payroll_configs2.go:281-319` | `attendance_calculator_configs` | Insert/update/delete (tabel M7) |
| `settings/system_settings.go:150-321` | `system_settings` group payroll | Upsert `payroll_config`, `payroll_lock_password` |

Tidak ada penulis `pay_periods`, `pay_records`, `payroll_configs`, atau `employee_thr` dari luar paket `payroll`.

### 6.2 Pembaca tabel Payroll dari luar

| Modul | Berkas | Tabel | Operasi |
|-------|--------|-------|---------|
| Attendance | `attendance/scope.go:77`; `audit.go:631`, `prepare.go:827`, `rawlogs.go:319`, `sync.go:99,191,215`, `util.go:437-519` | `pay_records`, `pay_periods`, `employee_period_members` | Lock guard, periode |
| BPJS | `handlers_contributions.go:34-56`; `handlers_membership.go:62,120,380` | `pay_records`, `pay_periods`, `employee_period_members` | Lock/generated guard, periode |
| PPh | `util.go:755-767`, `roster.go:32,452` | `pay_records`, `pay_periods` | Lock guard, periode |
| Kasbon | `module.go:343` | `pay_records` | Lock guard |
| Employee/employeedata | `period.go:429-454`, `workhistory_service.go:927`, `employees.go:159-179` | `pay_records`, `pay_periods` | Lock guard, periode |
| Reports | `service.go:98-127`, `handlers_payroll.go:21,181` | `pay_records`, `payroll_configs`, `pay_periods` | Laporan |
| Dashboard | `module.go:273-379,503-531`, `statistik.go:318-500` | `pay_records`, `pay_periods`, `payroll_configs`, `employee_group_*` | Statistik |

### 6.3 Pembacaan tabel modul lain oleh Payroll

| Kebutuhan | Sumber | Berkas |
|-----------|--------|--------|
| Karyawan, profil, bank, NIP, departemen/jabatan | Employee/Org | `util.go:659-720` |
| Riwayat kerja, masa kerja, penempatan | Employee | `util.go:857-886`, `thr.go:280-312` |
| Gaji & komponen karyawan | Employee | `util.go:737-1021` |
| Anggota periode | Employee | `util.go:543-551` |
| Grup karyawan | Employee | `util.go:553-572` |
| Karyawan Extra | Employee | `gaji.go:611-700` |
| Hari kerja/lembur | Attendance | `gaji.go:122-141` |
| Kasbon | Kasbon | `util.go:890-892` |
| Iuran BPJS | BPJS | `gaji.go:168,932` |
| Saldo cuti | Leave | `payslip.go:291-351` |
| Libur/roster | Schedule | `gaji.go:101-112,1092-1106` |
| Organisasi/perusahaan | Org | `payslip.go:353-415` |
| Work base | Org | `util.go:345-378` |
| Konfigurasi payroll | `system_settings`/`payroll_configs` | `util.go:382-434` |
| Hasil PPh | PPh | **belum** |

### 6.4 Ketergantungan paket dan implikasi kontrak

`internal/modules/payroll` mengimpor:

- `internal/modules/attendance` (`NewReadService`)
- `internal/modules/bpjs` (`NewReadService`)
- `internal/modules/employees` (`NewService` untuk bank cabang)
- `internal/modules/leave` (`NewReadService`)
- `internal/modules/kasbon` (`NewService`)
- `internal/domain` belum dipakai; helper periode masih lokal.

`internal/modules/pph` mengimpor `internal/modules/payroll` untuk `LoadPeriod`, `LoadWorkBase`, `SalaryValues`, `SalaryRecordID`. Karena itu:

- Payroll **tidak boleh** mengimpor paket `pph` langsung (siklus).
- Payroll harus memakai `internal/modules/pph/readservice` untuk `employee_pph`.
- Reports/Dashboard/BPJS/Kasbon/Attendance dapat memakai subpackage `payroll/readservice` tanpa siklus, selama subpackage hanya bergantung pada `gorm`.
- `nonemployee` juga mengimpor `payroll.LoadPeriod`/`LoadWorkBase`; migrasi ke `payroll/readservice` menghapus ketergantungan ke paket handler payroll.

### 6.5 Bukti API live (read-only)

Diambil 7 Desember 2026 dari server lokal `127.0.0.1:8090` sebagai `superadmin`:

| Pemeriksaan | Hasil |
|-------------|-------|
| `GET /api/v1/payroll/periods` | `200`, 13 periode |
| `GET /api/v1/payroll/gaji-karyawan?period_id=11&work_base_id=1` | `200`, `mode=on_record`, **data 0 baris**, `excluded={count:205, groups:["TANPA GROUP"]}` |
| `GET /api/v1/payroll/configs/gaji_karyawan` | `200`, `group_options: []` |

Artinya baseline payroll tidak bisa dipakai untuk menghitung/menampilkan gaji sampai resolusi label grup diperbaiki.

---

## 7. Kandidat Dead/Duplicate/Orphan/Gap

| ID | Temuan | Bukti | Status usulan |
|----|--------|-------|---------------|
| M11-C1 | **Payroll menampilkan 0 karyawan** karena label grup hardcoded `MANAJEMEN GAJI` | `payroll/util.go:562-567`; live API periode 11 | Ganti dengan label dari `employee_group_settings` |
| M11-C2 | Tidak ada resource Payroll di katalog RBAC | `auth/catalog.go` 46 resource, tanpa payroll | Tambah 6–7 resource |
| M11-C3 | Guard masih `RequirePermission`, tanpa management read-only | `payroll/module.go:16-39`; `settings/module.go:45-104` | Ganti V/C/U/D + `RequireManagementReadOnly` |
| M11-C4 | Tiga tabel Payroll belum punya rule `dbpolicy` | `policy.go:197-200` hanya periods/records/salary_components | Tambah `payroll_configs`, `thr_configs`, `employee_thr` |
| M11-C5 | `settings` menulis `salary_components`/`thr_configs` | `settings/payroll_configs.go`, `payroll_configs2.go` | Pindahkan handler ke Payroll |
| M11-C6 | `settings` menulis tabel Attendance (overtime/calculator) | `settings/module.go:79-104`; `payroll_configs2.go:279-319` | Pindahkan ke Attendance + `ConfigService` |
| M11-C7 | PPh tidak dipakai payroll; `pph=0` | `payroll/gaji.go:260,1058` | Integrasi `pph/readservice` |
| M11-C8 | Tidak ada kontrak baca Payroll | Reports/Dashboard/BPJS/PPh/Kasbon query langsung | `payroll/readservice` |
| M11-C9 | Work base tidak divalidasi aktif | `payroll/util.go:345-349` | Tambah `is_active = 1` |
| M11-C10 | Bulk update cabang menerima `work_base_id=0` | `gaji.go:1474-1498` | Wajib work base |
| M11-C11 | Update periode bisa mengubah tanggal setelah record ada | `periods.go:239-297` | Guard bila ada `pay_records` |
| M11-C12 | Unique periode tidak menyertakan `deleted_at` | schema `pay_periods`; `periods.go:310-327` | Tangani konflik/restore eksplisit |
| M11-C13 | Delete periode meninggalkan `pay_records` | `periods.go:310-327` | Laporkan; jangan hapus otomatis |
| M11-C14 | Sebelum periode berakhir, GET memakai on-the-fly dan mengabaikan draft tersimpan | `gaji.go:412-416` | Tampilkan snapshot bila ada |
| M11-C15 | Finalisasi melewati anggota tanpa record | `gaji.go:899-913` | Validasi kelengkapan |
| M11-C16 | Lock/unlock menelan error; unlock password plaintext | `gaji.go:1146,1194-1206` | Propagasi error; hash/guard |
| M11-C17 | `gajiUpahLembur` mengabaikan grup ALL IN dan tidak menghitung ulang potongan | `gaji.go:1342-1354` | Samakan dengan resolver |
| M11-C18 | `TUNJANGAN_LAIN`, `INSENTIF`, `EXTRA_1/2` tidak masuk gross payroll | `gaji.go:222-225`; PPh sudah memakai dua di antaranya | Mapping komponen eksplisit |
| M11-C19 | Template `persentase` dan 4 child `hitungan` divalidasi tetapi dihitung 0 | `settings/payroll_configs.go:14-16`; `payroll/util.go:769-802,993-1018` | Implementasi atau tolak eksplisit |
| M11-C20 | `type=deduction` tidak punya tempat di `pay_records` | schema kolom | Tambah `potongan_lain` atau tolak komponen deduction |
| M11-C21 | `is_taxable` tidak dipakai PPh/payroll | grep 0 pembaca | Implementasi di gross PPh atau hapus dari UI |
| M11-C22 | THR config diabaikan | `thr.go:269-274` | Pakai min/max/prorated/percentage |
| M11-C23 | Tiga THR config aktif tumpang tindih | DB `thr_configs` | Aturan bracket + peringatan UI |
| M11-C24 | Generate THR setelah soft-delete gagal unique | `thr.go:352-385`; unique `(employee,year)` | Restore atau hard-delete |
| M11-C25 | Status THR approved/paid tidak pernah ditulis | `thr.go`; UI `Thr.vue:512-517` | Implementasi transisi atau hapus |
| M11-C26 | `employee_thr` tanpa `work_base_id` | schema | Tolak multi-buku atau tambah kolom |
| M11-C27 | Karyawan Extra hanya tampil, tidak disimpan | `gaji.go:611-700`; tidak masuk `pay_records` | Putuskan: display-only atau persist |
| M11-C28 | `config_snapshot`, `paid_at`, `synced_at`, `locked_at` tidak dipakai | schema; 0 terisi | Isi snapshot saat finalisasi; kolom lain dokumentasikan |
| M11-C29 | `payroll/xlsx.go` dead | tidak ada pemanggil | Pakai untuk ekspor atau hapus |
| M11-C30 | Halaman `/admin/payroll/periods` dan `/periods/:id` tidak ditautkan | `router/index.js:213-216`; tidak ada link | Hapus setelah grep |
| M11-C31 | `export payroll` dan `manage thr configs` tidak punya route | DB permission; grep | Implementasi ekspor atau retire |
| M11-C32 | Endpoint work-patterns duplikat | `settings/module.go:76-77` vs `schedule/module.go:23` | Hapus duplikat |
| M11-C33 | Halaman Reports menyimpan config/transfer dengan permission reports | `TabPayroll.vue:565`; `TabKirimAll.vue:377-419` | Pindahkan aksi ke halaman Payroll atau gate resource payroll |
| M11-C34 | Tidak ada tes Payroll; smoke hanya cek bentuk respons | `internal/modules/payroll/*_test.go` tidak ada; `scripts/smoke.mjs:41,53` | Tambah unit/route/integrasi + smoke jumlah baris |
| M11-C35 | Halaman Payroll tidak memakai scope; menu salah tempat | frontend grep | Rewire UI |
| M11-C36 | `permission_scopes` Payroll 0 baris | DB | Migrasi kumulatif |
| M11-C37 | `scripts/api-paths.json` memuat path mati `attendance_overtime_setting` | `api-paths.json:1509`; komponen `Attendance/OvertimeCalculation` tidak ada | Regenerasi/bersihkan |
| M11-C38 | `periodsIndex` total hardcoded 0 | `periods.go:105-107` | Hitung dari `pay_records` |
| M11-C39 | `thrDestroy` dan `gajiBulkUpdateCabang` menelan error | `thr.go:499`; `gaji.go:1496-1506` | Propagasi error |
| M11-C40 | `domain.FixedWorkingDay` duplikat dengan `payroll.FixedWorkingDay` | `domain/payroll.go:36-54`; `payroll/util.go:382-390` | Satukan di readservice/domain |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, konfirmasi tidak ada klien mobile/desktop, tambahkan route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 8. Temuan Data pada DB Lokal (Read-Only)

Diambil dari `hris_go` pada 7 Desember 2026. Angka ini baseline, bukan data produksi.

| Pemeriksaan | Hasil |
|-------------|-------|
| `pay_periods` | 13 baris; periode 1 dan 90 `is_split=1`; status `active` hanya periode 12 |
| `pay_records` | 407 baris; 396 generated, 11 draft, 0 locked |
| `pay_records` periode 10 / 11 | 201 / 206 baris; semuanya `segment=NULL` |
| `pay_records` dengan `config_snapshot` | 0 |
| `pay_records` dengan `paid_at`/`synced_at`/`locked_at` | 0 / 0 / 0 |
| `pay_records` dengan `pph <> 0` | 0 |
| `pay_records.nonmember` | 1 (id 376, periode 11, employee 158) |
| `pay_records` orphan period/employee | 0 / 0 |
| Duplikat `(employee, period, segment)` | 0 |
| Status `pay_records` tidak valid | 0 |
| Mismatch formula `gaji_bersih` | 0 |
| Periode tumpang tindih | 0 |
| Periode tanpa tanggal | 0 |
| `payroll_configs` | 1 baris `gaji_karyawan`, sections A/B/C |
| `salary_components` | 6 baris (4 konektor, 1 hitungan, 1 konektor `INSENTIF`) |
| Entitlement `employee_salary_components` | 11.727 baris; `GAJI_POKOK` 2.363; `INSENTIF` 2.341 |
| `employee_salaries` nonzero | `tunjangan` 73; `premi` 200; `tunjangan_lain`/`insentif`/`extra_1`/`extra_2` 0 |
| `thr_configs` | 3 aktif: `(1,60)`, `(1,NULL)`, `(1,1000)`; semua 100%, prorated |
| Duplikat config aktif THR | 1 kelompok (3 baris) |
| `employee_thr` | 0 baris |
| `employee_period_members` periode 11 / work base 1 | 205 |
| Karyawan periode 11 yang masuk grup section payroll (`ALL IN`, `DRIVER`, `AUTO SPV`, `SECURITY`, `PRODUKSI`) | **149** |
| Grup dengan label `MANAJEMEN GAJI` | **0** |
| `employee_group_settings` aktif | tab `payroll_gaji` / `PAYROLL GAJI` / `group_label = base_group_karyawan`; tab `perhitungan_gaji`; tab payroll lama soft-deleted |
| `permission_scopes` total | 146 baris / 41 resource |
| `permission_scopes` resource Payroll | 0 |
| Grant langsung user Payroll | 0 |
| `model_has_permissions` Payroll | 0 |

**Implikasi:** setelah label grup diperbaiki ke `base_group_karyawan`, payroll periode 11 akan menampilkan **149** karyawan, bukan 206. Sebanyak 57 baris `pay_records` lama berasal dari grup yang tidak masuk section payroll (`JAKARTA`, `NON_ALLIN`, dan grup non-payroll). Angka ini harus direkonsiliasi, bukan dihapus otomatis.

---

## 9. Verifikasi Baseline

Perintah yang dijalankan (read-only):

```bash
go run ./cmd/routedump | grep -E "api/v1/payroll|api/v1/settings/payroll|api/v1/laporan/payroll|rekap-gaji|statistik/payroll"
mysql -h127.0.0.1 -uroot hris_go -e "SHOW CREATE TABLE pay_periods\G"   # dan 5 tabel payroll lain
mysql -h127.0.0.1 -uroot hris_go -e "SELECT ... FROM pay_records ..."    # hitungan dan integritas
curl /api/v1/payroll/gaji-karyawan?period_id=11&work_base_id=1           # sebagai superadmin, read-only
grep -rn "payroll\|thr\|payslip\|gaji" internal web/src scripts docs
```

Hasil: 22 route `/api/v1/payroll/*`, 21 route `/api/v1/settings/payroll*`, 13 route laporan payroll, 2 route statistik payroll; 15 permission Core Payroll; 0 resource Payroll di `permission_scopes`; API payroll periode 11 **0 baris** dan 205 `TANPA GROUP`.
