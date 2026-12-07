# Inventaris Baseline M10 — PPh 21

**Tanggal:** 7 Desember 2026
**Paket kerja:** M10-01 (baseline inventory)
**Status:** baseline M10-01 — disusun 7 Desember 2026. Angka di bawah adalah baseline sebelum perubahan.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A (M10 PPh), `docs/catatanku.md`, `docs/rencana-modul-m9-non-employee.md` §5–§6 dan §16–§17, `docs/inventaris-m9-non-employee.md`, `docs/rencana-modul-m8-bpjs.md` §5–§6 dan §16–§17, `docs/inventaris-m8-bpjs.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, dan `docs/inventaris-m1-data-master.md`.
**Cakupan:** `internal/modules/pph/**`, route `/api/v1/pph/*`, tabel `pph_configs`, `ptkp_rates`, `ter_rates`, `progressive_rates`, `employee_pph`, permission lama, halaman Admin PPh 21, menu/route, serta pemakaian lintas modul (Payroll, BPJS, Non-Employee, Reports, Dashboard, Settings).
**Metode:** pembacaan kode Go/Vue, `cmd/routedump`, grep pemakaian lintas modul, serta verifikasi **read-only** pada DB lokal `hris_go` (skema, index, permission, role grant, isi tabel) pada 7 Desember 2026. Tidak ada `ALTER`, `DELETE`, atau penulisan lain ke DB.

> **Koreksi terhadap catatan awal:** tidak ada tabel `pph_config_versions` di database. Versi konfigurasi disimpan sebagai **baris** `pph_configs` (`version`, `effective_date`, `end_date`, `is_active`). Tabel yang benar-benar ada dan dipakai: `pph_configs`, `ptkp_rates`, `ter_rates`, `progressive_rates`, `employee_pph`.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Registrasi route backend PPh (Core) | **14** |
| Route Reports terkait PPh (milik M12) | **4** |
| Route PPh Non-Karyawan (milik M9) | **9** + 2 route referensi (`periods`, `options`) |
| Halaman frontend Admin PPh | **3** (Pajak Karyawan, Laporan Tahunan, Konfigurasi) |
| Halaman frontend Reports terkait PPh | **1** (Rekap PPH & Kompensasi, milik M12) |
| Halaman frontend Supervisor (deferred) | **2** |
| Menu Admin PPh | **3** item + 1 item Reports |
| Permission lama Core PPh | **5** |
| Permission lama Supervisor PPh | **3** (deferred) |
| Permission Non-Employee terkait PPh | **2** (milik M9) |
| Tabel milik M10 | **5** |
| Rule `dbpolicy` untuk tabel PPh | **0** |
| Baris `permission_scopes` resource PPh | **0** dari 135 baris / 37 resource |
| Grant langsung user (`model_has_permissions`) | **0** |
| Baris `employee_pph` | **0** |
| Baris `pph_configs` | **1** |
| Baris `ptkp_rates` / `ter_rates` / `progressive_rates` | **8 / 125 / 5** |
| Baris `pay_records` dengan `pph <> 0` | **0** |
| Kandidat dead/duplikat/orphan/gap | **26 kelompok** (lihat §7) |

---

## 2. Route Backend M10

Mount: `internal/router/router.go:64` → `pph.Mount(r, d)`.
Sumber: `internal/modules/pph/module.go:21-38`. Base path **`/api/v1/pph`**.

Semua route masih memakai `auth.RequirePermission(...)`, belum V/C/U/D, dan **belum** ada `RequireManagementReadOnly`.

### 2.1 Route PPh Core (14)

| # | Method | Path | Permission lama | Handler | Kelompok |
|---|--------|------|-----------------|---------|----------|
| 1 | GET | `/periods` | `view pph` | `periods` | Referensi |
| 2 | GET | `/roster` | `view pph` | `rosterIndex` | Pajak karyawan |
| 3 | POST | `/roster/generate` | `generate pph` | `rosterGenerate` | Pajak karyawan |
| 4 | PUT | `/roster/{id}` | `manage pph data` | `rosterUpdate` | Koreksi |
| 5 | DELETE | `/roster/{id}` | `manage pph data` | `rosterDestroy` | Koreksi |
| 6 | GET | `/annual` | `view pph` | `annualIndex` | Laporan |
| 7 | GET | `/annual/export` | `export pph` | `annualExport` | Ekspor |
| 8 | GET | `/config` | `view pph` | `configShow` | Konfigurasi |
| 9 | GET | `/config/versions` | `view pph` | `configVersions` | Konfigurasi |
| 10 | PUT | `/config/general` | `manage pph configs` | `configSaveGeneral` | Konfigurasi |
| 11 | PUT | `/config/ptkp` | `manage pph configs` | `configSavePtkp` | Konfigurasi |
| 12 | PUT | `/config/ter` | `manage pph configs` | `configSaveTer` | Konfigurasi |
| 13 | PUT | `/config/progressive` | `manage pph configs` | `configSaveProgressive` | Konfigurasi |
| 14 | POST | `/config/publish` | `manage pph configs` | `configPublish` | Konfigurasi |

**Catatan route:**

- Tidak ada route `PATCH`, tidak ada create/delete konfigurasi. Versi baru dibuat lewat `POST /config/publish`.
- `GET /config` sudah mengembalikan `config`, `ptkp`, `ter`, `progressive`, dan `versions`; `GET /config/versions` **tidak dipanggil frontend** dan isinya duplikat sebagian payload `GET /config`.
- `POST /roster/generate` adalah aksi hitung/proses; saat ini dipetakan ke `generate pph`.
- `PUT /roster/{id}` adalah koreksi manual: dapat mengubah komponen, PTKP, NPWP, tarif, PPh, dan DTP; server tidak selalu menghitung ulang PPh.
- `DELETE /roster/{id}` menghapus fisik baris `employee_pph` (tabel tidak punya `deleted_at`).

### 2.2 Route Reports terkait PPh (4, milik M12)

Sumber: `internal/modules/reports/module.go:69-72`. Semua memakai `view payroll reports`.

| # | Method | Path | Handler |
|---|--------|------|---------|
| 1 | GET | `/api/v1/reports/rekap-pph-kompensasi` | `rekapPphKompensasi` |
| 2 | GET | `/api/v1/reports/rekap-pph-kompensasi/groups` | `rekapPphKompensasiGroups` |
| 3 | GET | `/api/v1/reports/rekap-pph-kompensasi/export-pph` | `exportRekapPph` |
| 4 | GET | `/api/v1/reports/rekap-pph-kompensasi/export-kompensasi` | `exportRekapKompensasi` |

Route ini tetap milik M12. M10 hanya menyediakan kontrak baca `employee_pph` agar Reports tidak query langsung.

### 2.3 Route PPh Non-Karyawan (milik M9, 9 route PPh)

Sumber: `internal/modules/nonemployee/module.go`. Tidak berubah di M10.

`POST /pph/preview`, `POST/PUT/DELETE /pph/incomes[/{id}]`, `POST /pph/recalculate`, `GET /pph/recap`, `GET /pph/annual`, `GET /pph/recap/export`, `GET /pph/annual/export`.

Non-Employee adalah pemilik data non-karyawan dan PPh-nya. M10 hanya menyediakan konfigurasi/tarif PPh lewat kontrak baca; M10 tidak menulis tabel M9.

### 2.4 Route Supervisor (deferred)

Frontend memiliki `/supervisor/master/pph` dan `/supervisor/employee-data/pph-karyawan`, tetapi backend `/api/v1/supervisor/**pph**` belum ada. Permission `manage supervisor pph configs`, `view supervisor pph`, dan `edit supervisor pph` tetap deferred sampai fase Supervisor.

---

## 3. Tabel MySQL

Skema sudah ada di DB produksi; tidak ada DDL di repo. Hasil verifikasi read-only `hris_go`:

### 3.1 `pph_configs`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid` |
| Index | `created_by`, `updated_by` (FK) |
| Baris | **1** (`AUTO_INCREMENT=2`) |
| Tidak ada unique | `effective_date`, `version` |

Kolom: `uuid`, `scope_type` (default `instance`), `scope_id`, `version`, `effective_date` (NOT NULL), `end_date`, `is_active`, `calculation_method` (`ter`/`progressive`), `pph_method` (`gross`/`gross_up`/`net`), `non_npwp_penalty`, `non_npwp_multiplier`, `nik_as_npwp`, `is_dtp`, `description`, audit (`created_by`, `updated_by`, `synced_at`, `created_at`, `updated_at`, `deleted_at`).

**Temuan skema:**

- **Versi adalah baris**; tidak ada tabel versi terpisah.
- `scope_type`, `scope_id`, dan `synced_at` tidak dipakai kode; sesuai model satu instance = satu cabang.
- Tidak ada unique `effective_date`; `configPublish` menangani tanggal yang sama dengan update baris yang sudah ada, tetapi dua request bersamaan masih bisa beradu.
- `is_active` hanya boleh satu baris aktif secara praktik; ditegakkan aplikasi (`configPublish` menonaktifkan baris lain), bukan constraint DB.
- `end_date` diisi otomatis oleh `configPublish` pada versi sebelumnya = tanggal efektif baru − 1 hari.

### 3.2 `ptkp_rates`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `(pph_config_id, status_code)` |
| FK | `pph_config_id` → `pph_configs` ON DELETE CASCADE; `created_by` → `users` |
| Baris | **8** (`AUTO_INCREMENT=9`) |

Kolom: `pph_config_id`, `status_code`, `status_name`, `value`, `sort_order`, `is_active`, audit terbatas (`created_by`, `created_at`, `updated_at`).

Data saat ini: TK/0 54.000.000; TK/1 dan K/0 58.500.000; TK/2 dan K/1 63.000.000; TK/3 dan K/2 67.500.000; K/3 72.000.000.

**Temuan:** `is_active` dibaca `ptkpValue` tetapi tidak pernah ditulis API; `created_by` ada, `updated_by` tidak ada.

### 3.3 `ter_rates`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Index | `(pph_config_id, category)`, `(pph_config_id, min_income, max_income)` |
| FK | `pph_config_id` → `pph_configs` ON DELETE CASCADE; `created_by` → `users` |
| Baris | **125** = kategori A **44**, B **40**, C **41** |

Kolom: `pph_config_id`, `category` (`A`/`B`/`C`), `min_income`, `max_income` (nullable = tanpa batas), `rate` (persen, decimal 5,2), `description`, `sort_order`, `created_by`, audit.

**Temuan:**

- Tidak ada unique rentang; celah/tumpang tindih dijaga aplikasi dan saat ini tidak divalidasi.
- `description` tidak dipakai kode.
- `terRateFor` memilih baris pertama yang cocok; bila gross berada di celah 1 rupiah, memakai lapisan bawah terdekat. Bila tidak ada baris sama sekali, mengembalikan **0% diam-diam**.

### 3.4 `progressive_rates`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Index | `(pph_config_id, min_income)` |
| FK | `pph_config_id` → `pph_configs` ON DELETE CASCADE; `created_by` → `users` |
| Baris | **5** |

Data saat ini: 0–60 jt 5%; 60 jt–250 jt 15%; 250 jt–500 jt 25%; 500 jt–5 M 30%; >5 M 35%.

**Temuan:** tidak ada unique rentang; `progressiveTax` memakai batas atas kumulatif dan tidak memvalidasi celah/tumpang tindih.

### 3.5 `employee_pph`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `(employee_id, pay_period_id)`, `uuid` |
| FK | `employee_id` → `employees` ON DELETE CASCADE; `pay_period_id` → `pay_periods` ON DELETE CASCADE; `work_base_id`, `pph_config_id`, `pay_record_id`, `source_salary_id`, `source_bpjs_id` → ON DELETE SET NULL; audit → `users` |
| Index | `pay_period_id`, `is_december_calc`, `(pay_period_id, is_december_calc)`, `(pay_period_id, work_base_id)`, `source_salary_id`, `source_bpjs_id`, `work_base_id`, `pph_config_id` |
| Baris | **0** (`AUTO_INCREMENT=405`) |
| Soft delete | **tidak ada** kolom `deleted_at` |

Kolom utama: `employee_id`, `pay_period_id`, `pph_config_id`, `work_base_id`, `pay_record_id`, `source_salary_id`, `source_bpjs_id`, `npwp`, `nik`, `has_npwp`, `ptkp_status`, komponen bruto (`gaji_pokok`, `tunjangan`, `premi`, `lembur_bonus_thr`, `bpjs_jkk_perusahaan`, `bpjs_jkm_perusahaan`, `bpjs_kes_perusahaan`), `gross_income`, `biaya_jabatan`, potongan karyawan (`bpjs_jht_karyawan`, `bpjs_jp_karyawan`, `bpjs_kes_karyawan`), `total_pengurang`, `calculation_method`, `pph_method`, `netto_income`, `annualized_income`, `pkp`, `pph_rate`, `pph_amount`, `pph_deducted`, `is_dtp`, `is_december_calc`, `pph_paid_until_nov`, audit.

**Temuan skema:**

- **Unique hanya `(employee_id, pay_period_id)`**, tidak memuat `work_base_id`. Satu karyawan tidak bisa punya dua baris PPh pada periode yang sama untuk dua work base. Ini disengaja/bukan, perlu keputusan M10.
- `work_base_id` nullable dan `ON DELETE SET NULL`; baris bisa kehilangan buku bila work base dihapus.
- Tidak ada `deleted_at`; `rosterDestroy` menghapus permanen.
- `pay_record_id` tidak pernah diisi PPh saat ini; integrasi payroll diserahkan ke M11.
- `annualized_income`, `pkp`, `pph_paid_until_nov` hanya diisi untuk baris Desember (`fillDecemberSummary`).

### 3.6 Tabel/group bersama

| Tabel/group | Pemilik | Pemakaian M10 | Catatan |
|-------------|---------|---------------|---------|
| `employees`, `employee_profiles` | Employee (M3) | Read-only | NPWP, `has_npwp`, PTKP, nama/kode |
| `employee_period_members` | Employee (M3) | Read-only | Daftar karyawan periode × work base |
| `employee_salaries`, `employee_salary_components`, `salary_components` | Employee/Payroll | Read-only via `payroll.SalaryValues` | Komponen bruto |
| `employee_overtime` | Attendance (M7) | Read-only | Lembur/bonus/THR |
| `employee_bpjs` | BPJS (M8) | Read-only via `bpjs.ReadService` | Iuran perusahaan/karyawan |
| `non_employees`, `non_employee_incomes` | Non-Employee (M9) | Read-only via `nonemployee.ReadService` | Ringkasan PPh non-karyawan |
| `pay_periods` | Payroll (M11) | Read-only | Periode, tanggal |
| `pay_records` | Payroll (M11) | Read-only (setelah M10) | Guard lock/peringatan generated; saat ini belum dibaca PPh |
| `work_bases` | Org (M2) | Read-only | Validasi aktif dan nama buku |
| `users` | Org (M2) | Read-only (FK audit) | `created_by`/`updated_by` |

**Catatan:** `pph_configs`, `ptkp_rates`, `ter_rates`, `progressive_rates`, dan `employee_pph` belum punya rule `dbpolicy`; `OwnerPPh` sudah dideklarasikan tetapi belum dipakai.

---

## 4. Permission Lama dan Role

Hasil `SELECT` pada `hris_go`:

| ID | Permission | Dipakai route | Pemetaan generik saat ini | Catatan |
|----|------------|---------------|---------------------------|---------|
| 118 | `view pph` | Ya (5 route) | `pph` V → **deferred** (resource `pph` tidak ada) | Roster, tahunan, config |
| 119 | `manage pph data` | Ya (2 route) | `pph_data` All → **deferred** | Koreksi/hapus baris |
| 120 | `generate pph` | Ya (1 route) | `pph` C → **deferred** | Generate roster |
| 121 | `export pph` | Ya (1 route) | `pph` V → **deferred** | Ekspor tahunan |
| 122 | `manage pph configs` | Ya (5 route) | `pph_configs` All | Resource akan ada setelah M10 |
| 147 | `manage supervisor pph configs` | Frontend Supervisor | `supervisor_pph_configs` All → deferred | Deferred |
| 165 | `view supervisor pph` | Frontend Supervisor | `supervisor_pph` V → deferred | Deferred |
| 166 | `edit supervisor pph` | Frontend Supervisor | `supervisor_pph` U → deferred | Deferred |

**Role grant (`role_has_permissions`):**

| Role | Permission PPh Core | Permission Supervisor PPh |
|------|---------------------|---------------------------|
| `superadmin` (1) | 118, 119, 120, 121, 122 | 147, 165, 166 |
| `hrmanager` (2) | 118, 119, 120, 121, 122 | — |
| `hr_ast` (3) | 118, 121 | — |
| `hrbranch` (4) | — | 147, 165, 166 |
| `hrb_ast` (5) | — | 165 |
| `manajemen` (6) | 118 | 165 |
| `adm_manager` (7) | — | — |
| `management` (8) | — | — |

**Temuan permission:**

- **Lima permission Core** sudah dipakai; empat di antaranya (`view pph`, `manage pph data`, `generate pph`, `export pph`) akan menjadi **unknown/deferred** bila resource PPh tidak ditambahkan dan dipetakan eksplisit.
- `permission_scopes` **belum punya satu pun baris resource PPh**; 0 dari 135 baris / 37 resource.
- Tidak ada grant langsung di `model_has_permissions`.
- `hrmanager` memegang seluruh permission Core; `hr_ast` hanya view+export; `manajemen` hanya view. `management` tidak punya akses.
- `view pph` lama juga membuka halaman/route **Konfigurasi** (`router/index.js:372`), meskipun sidebar memakai `manage pph configs`. Ini gap V/C/U/D yang harus diputuskan M10.
- Tiga permission Supervisor tetap deferred; klasifikasi migrasi akan menandainya `deferred`, bukan `unknown`.

---

## 5. Halaman Frontend

### 5.1 Route Admin

Sumber: `web/src/router/index.js:223-232, 370-372`.

| Halaman | Route | Komponen | Permission route lama | Status |
|---------|-------|----------|-----------------------|--------|
| Pajak Karyawan | `/admin/pph/pajak-karyawan` | `Pages/Admin/Pph/PajakKaryawan/Index.vue` | `view pph` | Aktif |
| Laporan Pajak Tahunan | `/admin/pph/laporan-tahunan` | `Pages/Admin/Pph/LaporanTahunan/Index.vue` | `view pph` | Aktif |
| Konfigurasi Pajak Karyawan | `/admin/pph/konfigurasi` | `Pages/Admin/Pph/Konfigurasi/Index.vue` | `view pph` | Aktif |
| Rekap PPH & Kompensasi | `/admin/reports/rekap-pph-kompensasi` | `Pages/Admin/Reports/RekapPphKompensasi/Index.vue` | `view payroll reports` | Milik M12 |

**Redirect legacy (5):** `/admin/pph` → pajak-karyawan; `/admin/pph/ter` → konfigurasi; `/admin/pph/tahunan` → konfigurasi; `/admin/pph/employees` → pajak-karyawan; `/admin/pph/bulanan` → pajak-karyawan. Komentar router menyebut “route lama dibiarkan”.

### 5.2 Menu Admin

Sumber: `web/src/Layouts/Admin/Sidebar.vue:119-124`.

Grup **PPh 21** berisi tiga item:

- Pajak Karyawan (`view pph`)
- Laporan Pajak Tahunan (`view pph`)
- Konfigurasi Pajak Karyawan (`manage pph configs`)

Item **Rekap PPH & Kompensasi** ada di grup Reports dan memakai `view payroll reports`.

### 5.3 Endpoint yang Dipakai Halaman

| Halaman | Endpoint utama |
|---------|----------------|
| Pajak Karyawan | `GET /api/v1/pph/periods`, `GET /api/v1/pph/roster?period_id=&work_base_id=`, `POST /api/v1/pph/roster/generate`, `PUT/DELETE /api/v1/pph/roster/{id}` |
| Laporan Tahunan | `GET /api/v1/pph/annual?year=&work_base_id=`, `GET /api/v1/pph/annual/export` |
| Konfigurasi | `GET /api/v1/pph/config`, `PUT /config/general`, `PUT /config/ptkp`, `PUT /config/ter`, `PUT /config/progressive`, `POST /config/publish` |
| Rekap PPH & Kompensasi | `/api/v1/reports/rekap-pph-kompensasi*` |

`GET /api/v1/pph/config/versions` tidak dipanggil halaman mana pun.

### 5.4 Gap Permission dan Work Base Frontend

| Lokasi | Masalah |
|--------|---------|
| `router/index.js:230-232` | Route PPh belum memakai `meta.resource`/`meta.scope`; masih lewat `ROUTE_PERMISSIONS` (`370-372`). |
| `Layouts/Admin/Sidebar.vue:122-124` | Item menu memakai `permission`, bukan `resource`/`scope`. |
| `PajakKaryawan/Index.vue:49-50` | `canGenerate`/`canEdit` memakai string lama; tidak ada `canDelete`. |
| `PajakKaryawan/Index.vue:275,285` | Tombol Hitung/Rehit **disembunyikan** (`v-if`), bukan disabled untuk V-only. |
| `PajakKaryawan/Index.vue:470` | Tombol **Hapus baris** selalu tampil di modal koreksi; user dengan U tanpa D tetap bisa menghapus. |
| `PajakKaryawan/Index.vue:457-460` | Tarif dan PPh Amount bisa diisi manual tanpa validasi konsistensi/rekomputasi. |
| `LaporanTahunan/Index.vue:170-203,243` | Tombol Export tidak memakai permission; siapa pun yang bisa membuka halaman bisa mengekspor. |
| `Konfigurasi/Index.vue:38,216,222` | `canManage` memakai string lama; tombol disembunyikan, bukan disabled untuk V-only. |
| `Konfigurasi/Index.vue:238` | Pesan kosong menyuruh menjalankan `php artisan db:seed --class=PphConfigSeeder` — instruksi Laravel yang tidak berlaku di aplikasi Go. |
| `Konfigurasi/Index.vue` | Tidak ada penanda “versi ini sudah dipakai perhitungan” atau peringatan sebelum mengubah tarif versi terbit. |
| `RolePermissionsTab.vue:184-192` | Belum ada grup **PPh 21**; resource baru akan masuk “Lainnya”. |
| `PajakKaryawan/Index.vue` | Tidak ada peringatan global `is_dtp=1`, PTKP kosong, NPWP kosong, atau karyawan di beberapa work base. |
| `LaporanTahunan/Index.vue` | Tidak menampilkan versi konfigurasi yang dipakai per baris/bulan. |

### 5.5 Halaman Supervisor (deferred, out of scope M10)

| Halaman | Route | Permission route | Endpoint |
|---------|-------|------------------|----------|
| Konfigurasi PPh | `/supervisor/master/pph` | `manage supervisor pph configs` | `/api/v1/supervisor/master/pph-configs` (belum ada) |
| PPh Karyawan | `/supervisor/employee-data/pph-karyawan` | `view supervisor pph` | `/api/v1/supervisor/employee-data/pph/employees*` (belum ada) |

M10 tidak membangun backend Supervisor.

---

## 6. Pemakaian Lintas Modul

### 6.1 Penulis tabel PPh

| Lokasi | Tabel | Operasi |
|--------|-------|---------|
| `internal/modules/pph/config.go:100,178-184,199-209,224-234,358-399,437-469` | `pph_configs`, `ptkp_rates`, `ter_rates`, `progressive_rates` | Update config/rates, publish, clone |
| `internal/modules/pph/roster.go:290,396,439,545,574` | `employee_pph` | Insert/delete/update |
| `internal/modules/pph/config.go:385` | `pph_configs` | Baca `MAX(version)` lalu insert |

Tidak ada modul lain yang menulis tabel PPh.

### 6.2 Pembaca tabel PPh dari luar modul

| Modul | Berkas | Tabel | Operasi |
|-------|--------|-------|---------|
| Non-Employee | `internal/modules/nonemployee/taxdb.go:23,65,116` | `pph_configs`, `ter_rates`, `progressive_rates` | Baca langsung config aktif dan tarif |
| Reports | `internal/modules/reports/handlers_pph.go:163-179` | `employee_pph` | `loadPph` per periode; tidak memfilter work base |
| Payroll | — | — | Belum membaca `employee_pph`; `gaji.go:260,1058` menulis `pph=0` |

`nonemployee/taxdb.go` adalah pembaca langsung yang harus dimigrasikan ke kontrak baca M10. `reports/handlers_pph.go` juga.

### 6.3 Pembacaan tabel modul lain oleh PPh

| Tabel | Berkas | Tindakan M10 |
|-------|--------|--------------|
| `employees`, `employee_profiles` | `util.go:593-608` | Read-only; validasi PTKP/NPWP |
| `employee_period_members` | `util.go:599` | Read-only; validasi membership |
| `pay_periods` | `util.go:167`, `roster.go:255` | Read-only; pakai `period_id` terpilih |
| `employee_salaries`, `employee_salary_components`, `salary_components` | `util.go:617-629` via `payroll.SalaryValues` | Read-only; ganti `PeriodByMonth` ke period terpilih |
| `employee_overtime` | `util.go:637-651` | Read-only |
| `employee_bpjs` | `roster.go:339` via `bpjs.ReadService.ForPeriodWithFallback` | Tetap lewat kontrak BPJS |
| `non_employees`, `non_employee_incomes` | `annual.go:187,388` via `nonemployee.ReadService` | Tetap lewat kontrak M9 |
| `work_bases` | `roster.go:172,260` via `payroll.LoadWorkBase` | Tambah validasi `is_active` |
| `pay_records` | — | **Belum dibaca**; M10 harus menambah guard lock/peringatan |

### 6.4 Ketergantungan paket dan implikasi kontrak

`internal/modules/pph` saat ini mengimpor:

- `internal/modules/payroll` (periode, work base, `SalaryValues`, `SalaryRecordID`)
- `internal/modules/bpjs` (`ReadService`)
- `internal/modules/nonemployee` (`ReadService`)

Konsekuensi:

- Payroll (M11) **tidak boleh** mengimpor `internal/modules/pph` langsung, karena `pph` sudah mengimpor `payroll` → impor melingkar.
- Non-Employee **tidak boleh** mengimpor `internal/modules/pph` langsung, karena `pph` mengimpor `nonemployee` → impor melingkar.
- Karena itu kontrak baca PPh harus berada di **subpackage** yang hanya bergantung pada `gorm`, misalnya `internal/modules/pph/readservice`. Paket `pph`, `nonemployee`, `reports`, dan nanti `payroll` boleh mengimpornya.

---

## 7. Kandidat Dead/Duplicate/Orphan/Gap

| ID | Temuan | Bukti | Status usulan |
|----|--------|-------|---------------|
| M10-C1 | Resource PPh belum ada di katalog RBAC | `internal/auth/catalog.go` 42 resource, tanpa PPh | Tambah 4 resource |
| M10-C2 | Guard masih `RequirePermission`, belum V/C/U/D + management RO | `pph/module.go:16-39` | Ganti seluruh guard |
| M10-C3 | Lima tabel PPh belum terdaftar `dbpolicy` | `policy.go` punya `OwnerPPh` tetapi 0 rule | Tambah `OwnerPPh` + 5 rule |
| M10-C4 | Tidak ada tes PPh sama sekali | `internal/modules/pph/*_test.go` tidak ada | Tambah unit/route/integrasi |
| M10-C5 | Config dipilih dari `is_active` terbaru, bukan tanggal periode | `util.go:193-206`; dipakai `roster.go:265,350`, `annual.go:301` | `ConfigForDate(periode)` |
| M10-C6 | Edit config/rates mengubah versi yang sudah terbit | `config.go:100,183,206,231` | Kunci versi terbit; publish versi baru |
| M10-C7 | Error DB ditelan di load/save/clone | `util.go:274-294,339-345,376-379,403-405`; `config.go:183,206,231,385,447,458,469` | Propagasikan error |
| M10-C8 | `calculation_method=progressive` diabaikan bulanan | `util.go:431-449` selalu TER | Implementasi progresif bulanan atau tolak |
| M10-C9 | `pph_method` gross/gross_up/net tidak dipakai | `util.go:185`; `roster.go:378-379` hanya disimpan | Implementasi/tolak eksplisit |
| M10-C10 | Desember tidak menulis PPh final | `roster.go:420-441` hanya update annualized/pkp/paid_until_nov | Tulis `pph_amount` = true-up Desember |
| M10-C11 | Laporan tahunan memakai config aktif, bukan snapshot baris | `annual.go:301-328`; `util.go:543` | Pakai `pph_config_id` per baris |
| M10-C12 | PTKP tak dikenal fallback 54 jt; status bebas diterima | `util.go:401-410`; `roster.go:479-485` | Validasi 422; kosong → TK/0 warning |
| M10-C13 | TER kosong menghasilkan PPh 0 diam-diam | `util.go:373-399`; `431-436` | Tolak 422 |
| M10-C14 | Generate delete-lalu-insert tanpa transaksi | `roster.go:283-301,396-403` | Transaksi penuh |
| M10-C15 | Tidak ada guard payroll `locked` / peringatan `generated` | `roster.go:239-318` | Guard + peringatan |
| M10-C16 | Update/delete baris tidak menghitung ulang PPh dan tidak lock | `roster.go:445-579` | Validasi ulang + lock |
| M10-C17 | Roster tidak memfilter work base; unique hanya `(employee,period)` | `roster.go:46-67`; schema `employee_pph` | Filter buku + tolak duplikat lintas buku |
| M10-C18 | Gaji diambil `PeriodByMonth`, bukan `period_id` terpilih | `roster.go:336`; `util.go:315-324,617-629` | Pakai period terpilih |
| M10-C19 | BPJS fallback bisa memakai baris periode lain | `roster.go:339`; `bpjs.ReadService.ForPeriodWithFallback` | Dokumentasikan/pilih eksplisit |
| M10-C20 | `availableYears` tidak difilter buku; ekspor non-karyawan mengabaikan `include_non_employee=0` | `annual.go:130-135,375-383` | Filter + hormati flag |
| M10-C21 | Reports membaca `employee_pph` langsung tanpa work base | `reports/handlers_pph.go:163-179` | Migrasi ke `ReadService` |
| M10-C22 | Non-Employee membaca config PPh langsung | `nonemployee/taxdb.go:23,65,116` | Migrasi ke `ReadService` |
| M10-C23 | Tidak ada kontrak baca untuk Payroll/Reports; payroll `pph=0` | `payroll/gaji.go:260,1058` | `pph/readservice`; integrasi penuh di M11 |
| M10-C24 | Frontend memakai permission lama; tombol disembunyikan; hapus tanpa D; teks Laravel seeder | `PajakKaryawan/Index.vue:49-50,275,285,470`; `LaporanTahunan/Index.vue:243`; `Konfigurasi/Index.vue:38,238` | Ganti resource/scope + UI disabled |
| M10-C25 | `GET /config/versions` tanpa pemanggil; 5 redirect `/admin/pph/*` legacy | `module.go:33`; `router/index.js:225-229` | Hapus setelah grep/verifikasi |
| M10-C26 | Halaman/permission Supervisor PPh tanpa backend | `router/index.js:296,319,419,434`; tidak ada route Go | Deferred |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, konfirmasi tidak ada klien mobile/desktop, tambahkan route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 8. Temuan Data pada DB Lokal (Read-Only)

Diambil dari `hris_go` pada 7 Desember 2026. Angka ini adalah **baseline**, bukan data produksi.

| Pemeriksaan | Hasil |
|-------------|-------|
| Baris `employee_pph` | **0** (`AUTO_INCREMENT=405`) |
| Baris `pph_configs` | **1** (id 1; versi 1; `effective_date` 2024-01-01; `end_date` NULL; `is_active=1`) |
| Metode config aktif | `calculation_method=ter`; `pph_method=gross` |
| Penalti Non-NPWP | aktif; pengali **1,20**; `nik_as_npwp=1` |
| DTP global | **`is_dtp=1`** — PPh dihitung/dilaporkan tetapi tidak dipotong |
| `ptkp_rates` | **8** status lengkap |
| `ter_rates` | **125** (A 44, B 40, C 41) |
| `progressive_rates` | **5** lapis |
| Baris `pay_records` | **407** (generated 396, draft 11, locked 0) |
| `pay_records.pph <> 0` | **0** |
| Baris `non_employee_incomes` | **2**, keduanya menyimpan `pph_config_id = 1` |
| Karyawan aktif | **244** |
| Profil dengan NPWP | **229** |
| Profil dengan PTKP | **227**; **19** kosong (default TK/0) |
| Karyawan tanpa NPWP | **15** |
| Membership periode | **2.363** baris; **1** work base; **192–205** karyawan per bulan |
| Periode payroll | 2026 Jan–Des (id 1–12) + 2027 Jan (id 90) |
| Duplikat periode tahun/bulan | **0** |
| `permission_scopes` | **135** baris / **37** resource; resource PPh **0** |
| Grant langsung user | **0** |

**Interpretasi:**

1. **Tidak ada riwayat PPh karyawan.** `employee_pph` kosong dan seluruh `pay_records.pph = 0`. Perubahan formula/Desember tidak akan merusak angka historis, tetapi juga berarti belum ada paritas yang bisa dibandingkan; M10 harus membuat data uji.
2. **DTP global menyala.** Config aktif `is_dtp=1`; bila di-generate, `pph_amount` terisi tetapi `pph_deducted=0`. UI dan laporan harus menjelaskan ini agar tidak dikira bug.
3. **Hanya satu versi config.** Bug pemilihan config historis belum terlihat. Begitu versi kedua diterbitkan, generate periode lama harus tetap memakai versi pertama.
4. **Dua income non-karyawan menunjuk config 1.** Edit config aktif memengaruhi hitung ulang non-karyawan, tetapi nominal lama tersimpan sebagai snapshot. M10 tidak boleh mengubah data M9.
5. **19 karyawan tanpa PTKP dan 15 tanpa NPWP.** Default TK/0 dan `nik_as_npwp=1` menutupi gap; M10 harus membuat perilaku ini eksplisit, bukan fallback diam-diam.
6. **Payroll belum memakai PPh.** `pay_records.pph` selalu 0; M10 hanya menghasilkan `employee_pph`, integrasi ke slip/payroll adalah M11.
7. **Tidak ada `pay_records` locked.** Guard lock belum teruji dengan data nyata.
8. **Hanya satu work base.** Masalah karyawan di beberapa work base pada periode yang sama belum terlihat, tetapi unique index `(employee_id, pay_period_id)` akan membentur bila terjadi.
9. **Role belum siap.** `hrmanager` punya seluruh permission Core, `hr_ast` view+export, `manajemen` view; `management` tidak punya akses. Migrasi scope M10 akan menambah baris untuk tiga role tersebut.

---

## 9. Verifikasi Baseline

Yang sudah dijalankan pada 7 Desember 2026:

```bash
go run ./cmd/routedump | grep -i pph
# 14 route /api/v1/pph/*
# 9 route /api/v1/non-employees/pph/*
# 4 route /api/v1/reports/rekap-pph-kompensasi*
```

Query read-only DB untuk skema, index, baris, permission, role grant, dan isi tabel.

Yang belum dijalankan pada baseline ini:

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

Perbandingan route matriks dan gate penuh dilakukan saat verifikasi G-M10/G-CORE. Inventaris ini tidak mengubah kode.

**Status:** baseline M10-01 selesai. Rencana teknis dan hasil eksekusi ada di `docs/rencana-modul-m10-pph.md` §16. Eksekusi 7 Desember 2026: commit `9ae16da` di branch `m10-pph`; katalog 46 resource; 13 route final; `permission_scopes` 146/41.
