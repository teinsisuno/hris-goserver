# Inventaris Baseline M8 — BPJS

**Tanggal:** 7 Desember 2026
**Paket kerja:** M8-01 (baseline inventory)
**Status:** baseline M8-01 — dieksekusi 7 Desember 2026. Hasil implementasi ada di `docs/rencana-modul-m8-bpjs.md` §16. Angka di bawah adalah baseline sebelum perubahan.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A (M8 BPJS), `docs/catatanku.md`, `docs/rencana-modul-m7-attendance.md` §5–§6 dan §16–§17, `docs/inventaris-m7-attendance.md`, `docs/rencana-modul-m6-leave.md` §5–§6 dan §16, `docs/inventaris-m6-leave.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`.
**Cakupan:** `internal/modules/payroll/bpjs.go`, `internal/modules/settingsdata/bpjs.go`, route `/api/v1/bpjs/*`, `/api/v1/settings/bpjs-configs*`, `/api/v1/settings/payroll-configs/bpjs`, `/api/v1/reports/bpjs/*`, tabel `employee_bpjs` dan `bpjs_configs`, permission lama, halaman Admin/Supervisor BPJS, menu/route, serta pemakaian lintas modul (Employee, Payroll, PPh, Reports, Dashboard, Settings).
**Metode:** pembacaan kode Go/Vue, `cmd/routedump`, grep pemakaian lintas modul, serta verifikasi **read-only** pada DB lokal `hris_go` (skema, index, permission, role grant, isi tabel) pada 7 Desember 2026. Tidak ada `ALTER`, `DELETE`, atau penulisan lain ke DB.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Registrasi route BPJS di router | **19** |
| Route milik BPJS (setelah pemisahan modul) | **14** = 6 membership/iuran + 8 konfigurasi (baseline 9 konfigurasi dikurangi `bpjs-configs-active`) |
| Route Reports BPJS (milik M12) | **2** |
| Route legacy Settings yang mati | **2** (`GET/POST /settings/payroll-configs/bpjs`) |
| Halaman frontend Admin | **3 halaman BPJS** + **1 halaman Laporan BPJS** |
| Halaman frontend Supervisor (deferred) | **2** |
| Permission lama terkait BPJS | **10** (7 Core + 3 Supervisor) |
| Permission Core tanpa route | **1** (`manage bpjs membership`) |
| Tabel milik M8 | **2** (`employee_bpjs`, `bpjs_configs`) |
| Rule `dbpolicy` untuk tabel BPJS | **0** |
| Baris `permission_scopes` resource BPJS | **0** dari 122 baris / 33 resource |
| Grant langsung user (`model_has_permissions`) | **0** |
| Baris `employee_bpjs` | **406** |
| Baris `bpjs_configs` | **1** |
| Karyawan dengan nomor BPJS di `employee_profiles` | **203** |
| Kandidat dead/duplikat/orphan/gap | **24 kelompok** (lihat §7) |

---

## 2. Route Backend M8

Sumber: `cmd/routedump` 7 Desember 2026; `internal/modules/payroll/module.go:55-63`, `internal/modules/settingsdata/module.go:23-41`, `internal/modules/settings/module.go:76-79`, `internal/modules/reports/module.go:53-55`.

Semua route BPJS masih memakai `auth.RequirePermission(...)` / `RequireAnyPermission(...)`, belum V/C/U/D, dan **belum** ada `RequireManagementReadOnly`. Route Reports masih memakai permission laporan lama.

### 2.1 Keanggotaan, iuran, dan ekspor BPJS (6)

Mount: `payroll.Mount` → `r.Route("/api/v1/bpjs", ...)`. Handler ada di paket `payroll` (`bpjs.go`), bukan paket BPJS tersendiri.

| # | Method | Path | Permission lama | Handler |
|---|--------|------|-----------------|---------|
| 1 | GET | `/api/v1/bpjs/periods` | `view bpjs` **atau** `view employee bpjs` | `bpjsPeriods` |
| 2 | GET | `/api/v1/bpjs/keanggotaan` | `view employee bpjs` | `bpjsMembershipIndex` |
| 3 | PUT | `/api/v1/bpjs/keanggotaan/{employee}` | `edit employee bpjs` | `bpjsMembershipUpdate` |
| 4 | GET | `/api/v1/bpjs/iuran` | `view bpjs` | `bpjsIuranIndex` |
| 5 | GET | `/api/v1/bpjs/iuran/export` | `export bpjs` | `bpjsIuranExport` |
| 6 | POST | `/api/v1/bpjs/generate-iuran` | `generate bpjs contributions` | `bpjsGenerateIuran` |

Catatan:
- Tidak ada route create/delete keanggotaan. `PUT /keanggotaan/{employee}` adalah **upsert** (membuat baris bila belum ada).
- Generate iuran menulis ulang baris `employee_bpjs` per karyawan × periode dalam satu transaksi.
- Ekspor iuran hanya mengeluarkan baris dengan `bpjs_base_salary > 0`.

### 2.2 Konfigurasi BPJS (9)

Mount: `settingsdata.Mount` → `/api/v1/settings`.

| # | Method | Path | Permission lama | Handler |
|---|--------|------|-----------------|---------|
| 7 | GET | `/api/v1/settings/bpjs-configs` | `view bpjs` | `bpjsIndex` |
| 8 | GET | `/api/v1/settings/bpjs-configs-active` | `view bpjs` | `bpjsActive` |
| 9 | GET | `/api/v1/settings/bpjs-configs/{id}` | `view bpjs` | `bpjsShow` |
| 10 | POST | `/api/v1/settings/bpjs-configs` | `manage bpjs configs` | `bpjsStore` |
| 11 | PUT | `/api/v1/settings/bpjs-configs/{id}` | `manage bpjs configs` | `bpjsUpdate` |
| 12 | PATCH | `/api/v1/settings/bpjs-configs/{id}` | `manage bpjs configs` | `bpjsUpdate` |
| 13 | DELETE | `/api/v1/settings/bpjs-configs/{id}` | `manage bpjs configs` | `bpjsDestroy` |
| 14 | POST | `/api/v1/settings/bpjs-configs/{id}/activate` | `manage bpjs configs` | `bpjsActivate` |
| 15 | POST | `/api/v1/settings/bpjs-configs/{id}/deactivate` | `manage bpjs configs` | `bpjsDeactivate` |

Catatan:
- Baseline 9 route konfigurasi; M8 menghapus `GET /bpjs-configs-active` sehingga final **8**.
- `GET /bpjs-configs-active` tidak punya pemanggil frontend; dihapus di M8.
- `GET /bpjs-configs/{id}` tidak dipanggil halaman Admin; dipertahankan sebagai permukaan API.
- `POST /bpjs-configs` menonaktifkan seluruh konfigurasi lain dengan `effective_date <=` tanggal baru. Ini membuat konfigurasi lama tidak lagi terbaca saat menghitung periode lama (lihat M8-C7).

### 2.3 Route legacy Settings yang mati (2)

| # | Method | Path | Permission lama | Handler | Status |
|---|--------|------|-----------------|---------|--------|
| 16 | GET | `/api/v1/settings/payroll-configs/bpjs` | `manage payroll configs` | `settings.getBpjs` | Tidak dipanggil frontend |
| 17 | POST | `/api/v1/settings/payroll-configs/bpjs` | `manage payroll configs` | `settings.updateBpjs` | Selalu **501 Not Implemented** |

### 2.4 Reports BPJS (2, milik M12)

| # | Method | Path | Permission lama | Handler |
|---|--------|------|-----------------|---------|
| 18 | GET | `/api/v1/reports/bpjs/bpjs` | `view payroll reports` | `reports.bpjsReport` |
| 19 | GET | `/api/v1/reports/bpjs/bpjs/export` | `export bpjs` | `reports.exportBpjsReport` |

Catatan: route ini tetap milik modul Reports (M12). M8 hanya menyediakan kontrak baca agar Reports tidak menduplikasi query `employee_bpjs`/`bpjs_configs` bila diputuskan dimigrasikan.

---

## 3. Tabel MySQL

Skema sudah ada di DB produksi; tidak ada DDL di repo. Hasil verifikasi read-only `hris_go`:

### 3.1 `employee_bpjs`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `(employee_id, pay_period_id)`, `uuid` |
| FK | `employee_id` → `employees` ON DELETE CASCADE; `pay_period_id` → `pay_periods` ON DELETE SET NULL; `created_by`/`updated_by` → `users` |
| Index | `pay_period_id`, `bpjs_ketenagakerjaan_no`, `bpjs_kesehatan_no`, `status_ketenagakerjaan`, `status_kesehatan` |
| Baris | **406** |

Kolom yang **dipakai kode**:

| Kolom | Dipakai |
|-------|---------|
| `employee_id`, `pay_period_id` | Kunci baris |
| `has_bpjs_tk`, `has_bpjs_ks`, `has_bpjs_pen` | Keanggotaan |
| `bpjs_base_type` | Ditulis `gaji_pokok` saat generate; tidak pernah dibaca |
| `bpjs_base_salary`, `tj_masa_kerja`, `tunjangan` | Dasar upah dan rincian |
| `employer_jht/jkk/jkm/kesehatan/jp` | Iuran perusahaan |
| `employee_jht/kesehatan/jp` | Iuran karyawan |
| `kesehatan_dependents` | Dibaca saat generate; **tidak pernah ditulis** oleh API |
| `last_generated_at` | Waktu generate terakhir |
| `created_by/updated_by/created_at/updated_at/deleted_at` | Audit/soft delete |

Kolom yang **tidak dipakai kode** (dead state saat ini):

`bpjs_ketenagakerjaan_no`, `bpjs_kesehatan_no`, `status_ketenagakerjaan`, `status_kesehatan`, `date_joined_ketenagakerjaan`, `date_joined_kesehatan`, `date_left_ketenagakerjaan`, `date_left_kesehatan`, `bpjs_kesehatan_class`, `faskes_tingkat_1`, `faskes_tingkat_1_code`, `notes`.

Nomor BPJS yang ditampilkan halaman Keanggotaan berasal dari `employee_profiles.bpjs_ketenagakerjaan` / `bpjs_kesehatan`, bukan dari kolom nomor di `employee_bpjs`.

### 3.2 `bpjs_configs`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid` |
| Index | `(effective_date, is_active)` |
| Baris | **1** |

Kolom: `scope_type` (default `instance`), `scope_id`, `end_date`, `version`, `effective_date`, `is_active`, delapan persentase (`jht_employer/employee`, `jkk`, `jkm`, `jp_employer/employee`, `kesehatan_employer/employee`), `max_wage_cap`, `description`, audit, soft delete.

Kolom `scope_type`, `scope_id`, `end_date`, dan `version` **tidak dipakai kode**; model satu instance = satu cabang membuat `scope_*` tidak relevan. `description` divalidasi sampai 500 karakter, sedangkan kolom DB `varchar(255)`.

### 3.3 Tabel/group bersama

| Tabel/group | Pemilik | Pemakaian BPJS | Catatan |
|-------------|---------|----------------|---------|
| `employees` | Employee (M3) | Read-only | Nama, kode, NIP, NIK, status |
| `employee_profiles` | Employee (M3) | Read-only | Nomor BPJS TK/KES |
| `employee_period_members` | Employee (M3) | Read-only | Daftar karyawan per periode × work base |
| `employee_salaries`, `employee_salary_components`, `salary_components` | Employee/Payroll | Read-only | Dasar upah lewat `SalaryValues` |
| `pay_periods` | Payroll (M11) | Read-only | Periode, tanggal |
| `pay_records` | Payroll (M11) | Read-only | Guard lock; peringatan payroll sudah generated |
| `work_bases` | Org (M2) | Read-only | Validasi/nama |
| `users` | Org (M2) | Read-only (FK audit) | `created_by`/`updated_by` |

**Temuan skema:**

- `employee_bpjs` unique `(employee_id, pay_period_id)` sudah ada; duplikat 0. Namun `pay_period_id` nullable + `ON DELETE SET NULL` dapat menghasilkan banyak baris `NULL` untuk karyawan yang sama karena NULL tidak saling bentrok di unique index. Saat ini 0 baris `NULL`.
- `employee_bpjs` tidak punya kolom `work_base_id`; work base adalah lensa `employee_period_members`, bukan atribut baris.
- `employee_bpjs` menyimpan nomor BPJS, status, tanggal masuk/keluar, kelas, faskes, dan catatan yang tidak dipakai aplikasi. Nomor BPJS yang dipakai adalah milik `employee_profiles`.
- `bpjs_configs` tidak punya unique `effective_date`; beberapa konfigurasi dengan tanggal efektif sama dapat dibuat lewat update/activate.
- `bpjs_configs` default `max_wage_cap = 12.000.000`; nilai 0 berarti tanpa batas pada kode.
- `employee_bpjs.created_by` NOT NULL dan FK ke `users`; kode mengisi 0 bila aktor tidak ada (praktis selalu ada karena route terautentikasi).

---

## 4. Permission Lama dan Role

Hasil `SELECT` pada `hris_go`:

| ID | Permission | Dipakai route | Pemetaan generik saat ini | Catatan |
|----|------------|---------------|---------------------------|---------|
| 58 | `view employee bpjs` | Ya | `employee_bpjs` V | Keanggotaan |
| 59 | `edit employee bpjs` | Ya | `employee_bpjs` U | Upsert keanggotaan |
| 113 | `view bpjs` | Ya | `bpjs` V | Iuran + daftar konfigurasi |
| 114 | `manage bpjs membership` | **Tidak** | `bpjs_membership` All | **Tidak punya route**; hanya grant role |
| 115 | `generate bpjs contributions` | Ya | `bpjs_contributions` C | Generate iuran |
| 116 | `export bpjs` | Ya | `bpjs` V | Ekspor iuran + laporan |
| 117 | `manage bpjs configs` | Ya | `bpjs_configs` All | CRUD konfigurasi |
| 146 | `manage supervisor bpjs configs` | Ya (Supervisor) | `supervisor_bpjs_configs` All | Deferred Supervisor |
| 163 | `view supervisor bpjs` | Ya (Supervisor) | `supervisor_bpjs` V | Deferred Supervisor |
| 164 | `manage supervisor bpjs` | Ya (Supervisor) | `supervisor_bpjs` All | Deferred Supervisor |

**Role grant (`role_has_permissions`):**

| Role | Permission BPJS |
|------|-----------------|
| `superadmin` (1) | 10 (semua) |
| `hrmanager` (2) | 58, 59, 113, 114, 115, 116, 117 |
| `hr_ast` (3) | 58, 113, 116 |
| `hrbranch` (4) | 58 + tiga permission Supervisor (146, 163, 164) |
| `hrb_ast` (5) | 58, 163 |
| `manajemen` (6) | 58, 113, 163 |
| `adm_manager` (7) | **tidak ada** |
| `management` (8) | **tidak ada** |

**Temuan permission:**

- `permission_scopes` **belum punya satu pun baris resource BPJS**; 0 dari 122 baris / 33 resource.
- Tidak ada grant langsung di `model_has_permissions`.
- `manage bpjs membership` (114) tidak dipakai route mana pun; kandidat retire.
- `hr_ast` dan `manajemen` memegang `view bpjs`, sehingga saat ini bisa membaca daftar konfigurasi lewat API meskipun halaman Konfigurasi dijaga `manage bpjs configs` di frontend.
- Tiga permission Supervisor BPJS tetap deferred sampai fase Supervisor.
- `management` tidak akan melihat menu BPJS sampai superadmin memberi V lewat User Management (konsekuensi model tanpa fallback).
- `view bpjs` dan `export bpjs` sama-sama memetakan generik ke resource `bpjs`; M8 perlu memisahkan `bpjs_contributions` dan `bpjs_export`.

---

## 5. Halaman Frontend

### 5.1 Route Admin

Sumber: `web/src/router/index.js:220-222, 255, 370-372, 395`.

| Halaman | Route | Komponen | Permission route lama | Status |
|---------|-------|----------|-----------------------|--------|
| Keanggotaan BPJS | `/admin/payroll/bpjs/keanggotaan` | `Pages/Admin/Payroll/Bpjs/Keanggotaan/Index.vue` | `view employee bpjs` | Aktif |
| Iuran BPJS | `/admin/payroll/bpjs/iuran` | `Pages/Admin/Payroll/Bpjs/Iuran/Index.vue` | `view bpjs` | Aktif |
| Konfigurasi BPJS | `/admin/payroll/bpjs/konfigurasi` | `Pages/Admin/Payroll/Bpjs/Konfigurasi/Index.vue` | `manage bpjs configs` | Aktif |
| Laporan BPJS | `/admin/reports/bpjs` | `Pages/Admin/Reports/Bpjs/Index.vue` | `view payroll reports` | Aktif; milik M12 |

Tidak ada halaman mock/deprecated di modul BPJS.

### 5.2 Menu Admin

Sumber: `web/src/Layouts/Admin/Sidebar.vue:108-116, 152`.

Grup **Pengelolaan BPJS** berisi tiga item:

- Keanggotaan (`view employee bpjs`)
- Iuran BPJS (`view bpjs`)
- Konfigurasi BPJS (`manage bpjs configs`)

Item **Laporan BPJS** ada di grup Reports dan memakai `view payroll reports`.

Catatan UX: `web/src/Pages/Admin/Settings/Partials/PayrollSettings.vue:203-207` menampilkan kartu “Konfigurasi BPJS” tetapi tombol “Ke Menu” mengarah ke `/admin/payroll/configs`, yang **tidak punya tab BPJS**. Tautan yang benar adalah `/admin/payroll/bpjs/konfigurasi`.

### 5.3 Route Supervisor (deferred, out of scope M8)

Sumber: `web/src/router/index.js:295, 317`, `web/src/Layouts/Supervisor/Sidebar.vue:38`.

| Halaman | Route | Endpoint yang dipanggil |
|---------|-------|-------------------------|
| Konfigurasi BPJS | `/supervisor/master/bpjs` | `/api/v1/supervisor/master/bpjs-configs*` |
| BPJS Karyawan | `/supervisor/employee-data/bpjs-karyawan` | `/api/v1/supervisor/employee-data/bpjs-karyawan/*` |

Backend Supervisor belum ada. Halaman ini tetap deferred; M8 tidak membangun atau mengubahnya.

### 5.4 Endpoint yang Dipakai Halaman Admin

| Halaman | Endpoint utama |
|---------|----------------|
| Keanggotaan | `GET /api/v1/bpjs/periods`, `GET /api/v1/bpjs/keanggotaan`, `PUT /api/v1/bpjs/keanggotaan/{id}` |
| Iuran | `GET /api/v1/bpjs/periods`, `GET /api/v1/bpjs/iuran`, `POST /api/v1/bpjs/generate-iuran`, `GET /api/v1/bpjs/iuran/export` |
| Konfigurasi | `GET/POST/PUT/DELETE /api/v1/settings/bpjs-configs`, `POST /api/v1/settings/bpjs-configs/{id}/activate|deactivate` |
| Laporan BPJS | `GET /api/v1/reports/bpjs/bpjs`, `GET /api/v1/reports/bpjs/bpjs/export` |

### 5.5 Gap Permission Frontend

| Lokasi | Masalah |
|--------|---------|
| `web/src/router/index.js:220-222` | Route BPJS belum memakai `meta.resource`/`meta.scope`; masih lewat `ROUTE_PERMISSIONS` (`370-372`). |
| `web/src/Layouts/Admin/Sidebar.vue:112-114` | Item menu memakai `permission`, bukan `resource`/`scope`. |
| `Bpjs/Konfigurasi/Index.vue:172` | Hanya memakai `useAuth().isReadOnly` (diturunkan dari daftar permission lama), bukan `canCreate/canUpdate/canDelete('bpjs_configs')`; user V-only tetap bisa menekan tombol. |
| `Bpjs/Iuran/Index.vue:51-53` | `canGenerate/canExport/canManageConfig` memakai `permission.can('…')` string lama. |
| `Bpjs/Keanggotaan/Index.vue:52` | `canEdit` memakai `permission.can('edit employee bpjs')`; checkbox tidak memakai scope. |
| `Bpjs/Keanggotaan/Index.vue` | Tidak ada UI untuk `kesehatan_dependents` (iuran KES karyawan +1% per tanggungan), status, tanggal masuk/keluar, kelas, atau faskes. |
| `Bpjs/Iuran/Index.vue` | Baris tanpa baris `employee_bpjs` diperlakukan sebagai peserta penuh oleh backend; UI tidak membedakan “belum dikonfigurasi”. |
| `Settings/Partials/PayrollSettings.vue:203-207` | Kartu Konfigurasi BPJS menaut ke halaman yang salah. |
| `RolePermissionsTab.vue:184-191` | Belum ada grup **BPJS**; resource BPJS akan masuk ke grup “Lainnya”. |
| `Bpjs/Konfigurasi/Index.vue` | Tidak ada konfirmasi/peringatan saat menghapus konfigurasi aktif atau konfigurasi terakhir. |

---

## 6. Pemakaian Lintas Modul

### 6.1 Penulis tabel BPJS

| Lokasi | Tabel | Operasi |
|--------|-------|---------|
| `internal/modules/payroll/bpjs.go:241-357` | `employee_bpjs` | Upsert keanggotaan |
| `internal/modules/payroll/bpjs.go:578-770` | `employee_bpjs` | Generate iuran (transaksi) |
| `internal/modules/settingsdata/bpjs.go:110-235` | `bpjs_configs` | Create/update/delete/activate/deactivate |
| `internal/modules/settings/payroll_configs.go:504-562` | `bpjs_configs` | GET (legacy) dan POST stub 501 |

Tidak ada modul lain yang menulis tabel BPJS.

### 6.2 Pembaca tabel BPJS dari luar modul

| Modul | Berkas | Tabel | Operasi |
|-------|--------|-------|---------|
| Payroll | `internal/modules/payroll/util.go:905-930` | `employee_bpjs` | `bpjsForPeriod`; dipanggil `gaji.go:167,928` |
| PPh | `internal/modules/pph/util.go:666-701` | `employee_bpjs` | `bpjsSourcesFor`: baris periode, fallback ke baris terbaru |
| Reports | `internal/modules/reports/handlers_rekap_gaji.go:25-61` | `employee_bpjs` | `loadBpjs`; dipakai laporan BPJS, PPh, rekap gaji, rekap kerja |
| Reports | `internal/modules/reports/handlers_bpjs.go:164-203` | `bpjs_configs` | Payload konfigurasi untuk laporan BPJS |
| Payroll | `internal/modules/payroll/bpjs.go:376-391` | `bpjs_configs` | `activeBpjsConfig` per periode |
| Settings | `internal/modules/settings/payroll_configs.go:504-516` | `bpjs_configs` | Legacy GET (dead) |

Catatan:
- Dashboard **tidak** membaca `employee_bpjs`; `dashboard/statistik.go:351-360` menjumlahkan `pay_records.bpjs_tk/bpjs_ks/bpjs_pen`.
- Employee **menulis** nomor BPJS di `employee_profiles` (`employees/crud.go`, import, export) dan BPJS hanya membacanya.
- Reports/PPh/Payroll membaca langsung; M8 perlu menyediakan service baca agar pembacaan baru tidak menambah query langsung dan agar PPh/Payroll memakai semantik yang sama.

### 6.3 Pembacaan tabel modul lain oleh BPJS

| Tabel | Berkas | Tindakan M8 |
|-------|--------|-------------|
| `employees`, `employee_profiles` | `payroll/bpjs.go:58-73` | Tetap read-only; pertimbangkan `domain.Profiles` yang ditambah field BPJS |
| `employee_period_members` | `payroll/bpjs.go:58-73`, `:296-304` | Tetap read-only; validasi membership |
| `employee_salaries`, `employee_salary_components`, `salary_components` | `payroll/bpjs.go:670` → `payroll.SalaryValues` | Tetap read-only lewat Payroll; gunakan resolver yang diinjeksi agar tidak ada impor melingkar |
| `pay_periods` | `LoadPeriod` | Read-only |
| `pay_records` | `payroll/bpjs.go:619-627` | Read-only untuk guard lock; tambah peringatan payroll sudah generated |
| `work_bases` | `LoadWorkBase` | Read-only; tambah validasi `is_active` |

---

## 7. Kandidat Dead/Duplicate/Orphan/Gap

| ID | Temuan | Bukti | Status usulan |
|----|--------|-------|---------------|
| M8-C1 | Resource BPJS belum ada di katalog RBAC | `internal/auth/catalog.go` berisi 34 resource, tanpa BPJS | Tambah 4 resource M8 |
| M8-C2 | Guard masih `RequirePermission`, belum V/C/U/D + management RO | `payroll/module.go:55-63`; `settingsdata/module.go:23-41` | Ganti seluruh guard |
| M8-C3 | Tabel BPJS belum terdaftar `dbpolicy` | `internal/platform/dbpolicy/policy.go` tidak memuat `employee_bpjs`/`bpjs_configs` | Tambah 2 rule `OwnerBPJS` + `ReadAll` |
| M8-C4 | Handler BPJS tersebar di tiga paket | `payroll/bpjs.go`, `settingsdata/bpjs.go`, `settings/payroll_configs.go` | Pindah ke `internal/modules/bpjs` |
| M8-C5 | Route legacy Settings mati | `settings/module.go:76-79`; `updateBpjs` 501 | Hapus route, handler, model `bpjsConfig` |
| M8-C6 | Permission `manage bpjs membership` tanpa route | DB permission 114; grep route kosong | Retire |
| M8-C7 | Aktivasi konfigurasi merusak periode historis | `settingsdata/bpjs.go:133-138` menonaktifkan config lama; `payroll/bpjs.go:376-391` hanya memilih `is_active=1` | Ubah model menjadi temporal: banyak config aktif, pilih `effective_date` terbaru ≤ tanggal periode; jangan nonaktifkan otomatis |
| M8-C8 | Bisa ada beberapa config aktif sekaligus | `bpjsUpdate` menerima `is_active`; `bpjsActivate` tidak menonaktifkan yang lain | Tegakkan satu config per tanggal efektif; validasi di store/update |
| M8-C9 | Validasi deskripsi melebihi kolom | `settingsdata/bpjs.go:294-298` batas 500; DB `varchar(255)` | Batas 255 |
| M8-C10 | Kolom config tidak dipakai | `scope_type`, `scope_id`, `end_date`, `version` | Dokumentasikan reserved; jangan diekspos di UI |
| M8-C11 | Kolom `employee_bpjs` banyak yang mati | Nomor BPJS, status, tanggal, kelas, faskes, notes | Dokumentasikan; nomor BPJS tetap di Employee; jangan drop di M8 |
| M8-C12 | Karyawan tanpa baris BPJS ditampilkan sebagai peserta penuh | `payroll/bpjs.go:125-141` defaults `true`; `configured=false` | Materialisasi baris saat generate; tampilkan label “belum dikonfigurasi” |
| M8-C13 | Update keanggotaan tidak memvalidasi work base aktif, lock payroll, dan tidak membersihkan angka lama | `payroll/bpjs.go:241-357` | Validasi + kosongkan `last_generated_at`/nominal saat flag berubah |
| M8-C14 | Generate melewati karyawan dasar upah 0 tanpa membersihkan angka lama | `payroll/bpjs.go:674-678` | Upsert baris dengan nominal 0 dan laporkan |
| M8-C15 | `kesehatan_dependents` tidak pernah ditulis | DB 0 baris non-zero; tidak ada field di handler/UI | Tambah field update + validasi; pakai pada iuran KES |
| M8-C16 | Ringkasan `computed` menghitung baris lama yang sudah non-peserta | `payroll/bpjs.go:413-421,558-576` hanya melihat `BaseSalary > 0` | Hitung status generated/stale eksplisit |
| M8-C17 | Payload config duplikat di Payroll, Settings, Reports | `payroll/bpjs.go:393-402`; `reports/handlers_bpjs.go:164-203` | Satu `ReadService.ConfigForDate` |
| M8-C18 | Belum ada route test BPJS | `payroll`/`settingsdata` tidak punya test route BPJS | Tambah test 14 route + route legacy hilang |
| M8-C19 | Belum ada skrip integritas BPJS | `scripts/` belum ada BPJS | Tambah `scripts/2026-12-07-m8-bpjs-integrity.sql` read-only |
| M8-C20 | `bpjs-configs-active` memakai waktu sekarang, bukan akhir periode | `settingsdata/bpjs.go:237-247` vs `payroll/bpjs.go:376-391` | Satukan pemilihan config; hapus route bila tidak dipakai |
| M8-C21 | Laporan BPJS mengulang query dan aturan config | `reports/handlers_bpjs.go:23,164-203` | Migrasikan ke `bpjs.ReadService` (read-only) |
| M8-C22 | Ekspor laporan memakai permission lama | `reports/module.go:55` `export bpjs` | Keputusan: ubah ke `bpjs_export` V atau biarkan sampai M12 |
| M8-C23 | Halaman/permission Supervisor BPJS belum ada backend | 4 endpoint `/api/v1/supervisor/*bpjs*`; permission 146/163/164 | Deferred; jangan diubah |
| M8-C24 | Nomor BPJS di Employee tidak divalidasi/unique | `employees/crud.go:152,270`; DB 203 profil berisi | Catat sebagai utang Employee; M8 tidak mengubah |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, konfirmasi tidak ada klien mobile/desktop, tambahkan route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 8. Temuan Data pada DB Lokal (Read-Only)

Diambil dari `hris_go` pada 7 Desember 2026. Angka ini adalah **baseline**, bukan data produksi.

| Pemeriksaan | Hasil |
|-------------|-------|
| Baris `employee_bpjs` | **406** |
| Distribusi per periode | periode 10: **201**; periode 11: **203**; periode 12: **2** |
| Baris dengan `pay_period_id IS NULL` | **0** |
| Baris soft-deleted | **0** |
| Baris terhitung (`bpjs_base_salary > 0`) | **403** |
| Baris dasar upah 0 | **3** (id 406/608/609; `last_generated_at` NULL) |
| Baris bukan peserta (ketiga flag 0) | **8** |
| Baris dengan `has_bpjs_tk=0` / `has_bpjs_ks=0` / `has_bpjs_pen=0` | **8 / 19 / 12** |
| Baris dengan `kesehatan_dependents <> 0` | **0** |
| Baris dengan nomor BPJS di `employee_bpjs` | **0** |
| Baris dengan status non-`active` | **0** |
| Duplikat `(employee_id, pay_period_id)` | **0** |
| Baris `employee_bpjs` tanpa karyawan | **0** |
| Baris `employee_bpjs` tanpa membership periode | **1** (id 298; employee 158; periode 11; dasar 2.595.368) |
| Membership periode 11 tanpa baris BPJS | **3** |
| Profil karyawan dengan nomor BPJS | **203** |
| Konfigurasi BPJS | **1** (id 1; `effective_date` 2024-01-01; `is_active=1`; `scope_type=instance`; `scope_id`/`end_date` NULL; `version=1`; tarif standar 3,70/2,00/0,24/0,30/2,00/1,00/4,00/1,00; cap 12.000.000) |
| Baris `permission_scopes` resource BPJS | **0** |
| Total `permission_scopes` | **122 baris / 33 resource** |
| Periode payroll | 1–12 + 90; periode 12 `active`, lainnya `inactive` |
| Status `pay_records` | `generated` 396; `draft` 11; tidak ada `locked` |

**Interpretasi:**

1. **Data BPJS kecil dan bersih dari duplikat/orphan.** Risiko utama bukan volume, melainkan semantik keanggotaan, pemilihan konfigurasi per periode, dan staleness setelah generate.
2. **Satu baris BPJS tanpa membership periode** (employee 158, periode 11) menandakan membership pernah berubah setelah generate. Baris ini tidak akan muncul di daftar Keanggotaan/Iuran karena daftar diambil dari `employee_period_members`, tetapi masih terbaca Payroll/PPh. Perlu keputusan: pertahankan, tandai, atau bersihkan secara eksplisit.
3. **Tiga membership periode 11 tanpa baris BPJS** akan ditampilkan sebagai peserta penuh (default `true`) dan ikut dihitung saat generate. Ini perilaku lama; M8 harus membuatnya eksplisit agar laporan tidak menyesatkan.
4. **Delapan baris bukan peserta** sudah ada, tetapi `bpjsMembershipIndex` tetap menghitungnya sebagai tidak peserta hanya jika barisnya ada. Karyawan bukan peserta tanpa baris tidak dapat dibedakan dari “belum dikonfigurasi”.
5. **`kesehatan_dependents` selalu 0** karena tidak ada jalur tulis; fitur tambahan 1% per tanggungan tidak pernah aktif.
6. **Hanya satu konfigurasi** sehingga bug pemilihan config historis belum terlihat. Begitu konfigurasi baru dibuat, konfigurasi lama dinonaktifkan dan generate untuk periode lama akan gagal.
7. **Tidak ada `pay_records` berstatus `locked`** di DB lokal; guard lock belum teruji dengan data nyata.
8. **Role/scope belum siap**: belum ada satu pun baris `permission_scopes` BPJS; migrasi M8 bersifat kumulatif di atas 122 baris / 33 resource.

---

## 9. Verifikasi Baseline

Yang sudah dijalankan pada 7 Desember 2026:

```bash
go run ./cmd/routedump | grep -i bpjs     # 19 registrasi route
```

Query read-only DB untuk skema, baris, permission, role grant, dan integritas.

Yang belum dijalankan pada baseline ini:

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

Perbandingan route matriks dan gate penuh dilakukan saat verifikasi G-M8/G-CORE. Inventaris ini tidak mengubah kode.

**Status:** baseline M8-01 selesai. Rencana teknis dan hasil eksekusi ada di `docs/rencana-modul-m8-bpjs.md` §16.
