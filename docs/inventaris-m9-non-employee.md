# Inventaris Baseline M9 — Non-Employee

**Tanggal:** 7 Desember 2026
**Paket kerja:** M9-01 (baseline inventory)
**Status:** baseline M9-01 — dieksekusi 7 Desember 2026. Hasil implementasi ada di `docs/rencana-modul-m9-non-employee.md` §16. Angka di bawah adalah baseline sebelum perubahan.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A (M9 Non-Employee), `docs/catatanku.md`, `docs/rencana-modul-m8-bpjs.md` §5–§6 dan §16–§17, `docs/inventaris-m8-bpjs.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, dan `docs/inventaris-m1-data-master.md`.
**Cakupan:** `internal/modules/nonemployee/**`, route `/api/v1/non-employees/*`, tabel `non_employees` dan `non_employee_incomes`, permission lama, halaman Admin Non Karyawan, menu/route, serta pemakaian lintas modul (PPh, Payroll, Employee, Org, Data Master).
**Metode:** pembacaan kode Go/Vue, `cmd/routedump`, grep pemakaian lintas modul, serta verifikasi **read-only** pada DB lokal `hris_go` (skema, index, permission, role grant, isi tabel) pada 7 Desember 2026. Tidak ada `ALTER`, `DELETE`, atau penulisan lain ke DB.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Registrasi route backend M9 | **18** (16 path unik; 2 alias trailing slash) |
| Halaman frontend Admin | **3** (Data, PPh, Laporan) |
| Menu Admin | **3** item |
| Permission lama | **4** |
| Permission dengan grant role | **4, semuanya hanya `superadmin`** |
| Tabel milik M9 | **2** (`non_employees`, `non_employee_incomes`) |
| Rule `dbpolicy` untuk tabel M9 | **0** |
| Baris `permission_scopes` resource non-employee | **0** dari 135 baris / 37 resource |
| Grant langsung user (`model_has_permissions`) | **0** |
| Baris `non_employees` | **2** |
| Baris `non_employee_incomes` | **2** |
| Baris `pph_configs` aktif | **1** |
| Baris `ter_rates` / `progressive_rates` | **125 / 5** |
| Kandidat dead/duplikat/orphan/gap | **20 kelompok** (lihat §7) |

---

## 2. Route Backend M9

Mount: `internal/router/router.go:65` → `nonemployee.Mount(r, d)`.
Sumber: `internal/modules/nonemployee/module.go:20-52`. Base path **`/api/v1/non-employees`**.

Semua route masih memakai `auth.RequirePermission(...)`, belum V/C/U/D, dan **belum** ada `RequireManagementReadOnly`.

| # | Method | Path | Permission lama | Handler | Kelompok |
|---|--------|------|-----------------|---------|----------|
| 1 | GET | `/periods` | `view non employees` | `periods` | Referensi |
| 2 | GET | `/options` | `view non employees` | `options` | Referensi |
| 3 | POST | `/pph/preview` | `manage non employee pph data` | `pphPreview` | PPh hitung |
| 4 | POST | `/pph/incomes` | `manage non employee pph data` | `incomeStore` | PPh catat |
| 5 | PUT | `/pph/incomes/{id}` | `manage non employee pph data` | `incomeUpdate` | PPh catat |
| 6 | DELETE | `/pph/incomes/{id}` | `manage non employee pph data` | `incomeDestroy` | PPh catat |
| 7 | POST | `/pph/recalculate` | `manage non employee pph data` | `pphRecalculate` | PPh hitung |
| 8 | GET | `/pph/recap` | `view non employees` | `pphRecap` | Laporan |
| 9 | GET | `/pph/annual` | `view non employees` | `pphAnnual` | Laporan |
| 10 | GET | `/pph/recap/export` | `export non employee pph` | `pphRecapExport` | Ekspor |
| 11 | GET | `/pph/annual/export` | `export non employee pph` | `pphAnnualExport` | Ekspor |
| 12 | GET | `/` | `view non employees` | `index` | Master |
| 13 | GET | `/` (trailing slash) | `view non employees` | `index` | Alias |
| 14 | POST | `/` | `manage non employees` | `store` | Master |
| 15 | POST | `/` (trailing slash) | `manage non employees` | `store` | Alias |
| 16 | GET | `/{id}` | `view non employees` | `show` | Master |
| 17 | PUT | `/{id}` | `manage non employees` | `update` | Master |
| 18 | DELETE | `/{id}` | `manage non employees` | `destroy` | Master |

**Catatan route:**

- Dua alias trailing slash (`GET /` dan `POST /`) terdaftar bersama path tanpa slash. Frontend selalu memakai path tanpa slash; alias belum diverifikasi punya klien eksternal.
- Tidak ada route `PATCH`; update hanya `PUT`.
- Tidak ada route hapus massal atau import.
- `POST /pph/preview` adalah aksi hitung (bukan mutasi data), tetapi memakai permission tulis `manage non employee pph data`.
- `POST /pph/recalculate` menghitung ulang seluruh baris satu periode × work base.
- `GET /pph/recap` dan `GET /pph/annual` sama-sama memakai `view non employees`; ekspor memakai `export non employee pph`.
- Tidak ada route khusus untuk membaca `non_employee_incomes` di luar recap/annual.

---

## 3. Tabel MySQL

Skema sudah ada di DB produksi; tidak ada DDL di repo. Hasil verifikasi read-only `hris_go`:

### 3.1 `non_employees`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid`, `code` |
| Index | `work_base_id`, `category`, `nik`, `npwp`, `is_active` |
| Baris | **2** |

Kolom utama:

`uuid`, `code` (`NE-…`), `name`, `category` (`freelance`/`intern`/`komisaris`), `calc_method` (`bukan_pegawai`/`ter_bulanan`/`ter_harian`/`bebas`), `nik`, `npwp`, `has_npwp`, `ptkp_status`, `gender`, `work_base_id` (nullable, tanpa FK), `position_title`, `contract_start`, `contract_end`, `bank_name`, `bank_account_number`, `bank_account_name`, `email`, `phone`, `address`, `is_active`, `notes`, audit, soft delete.

**Temuan skema:**

- `code` unik, tetapi dibuat aplikasi dari `MAX(id)+1` (`NE-%04d`); tidak ada sequence/unique retry yang aman untuk konkurensi.
- `work_base_id` nullable dan tidak punya FK; non-employee boleh tanpa buku.
- `nik`/`npwp` tidak unik; modul hanya memberi peringatan bila NIK/NPWP juga terdaftar sebagai karyawan.
- Tidak ada kolom `branch_id`; sesuai model satu instance = satu cabang.

### 3.2 `non_employee_incomes`

| Atribut | Nilai |
|---------|-------|
| PK | `id` |
| Unique | `uuid` |
| Index | `(period_year, period_month, work_base_id)`, `(pay_period_id, work_base_id)`, `(non_employee_id, period_year)` |
| Baris | **2** |

Kolom utama:

`non_employee_id`, `pay_period_id`, `work_base_id` (nullable, tanpa FK), `period_year`, `period_month`, `category`, `calc_method`, `pph_config_id` (nullable), snapshot `npwp`/`has_npwp`/`ptkp_status`, `honorarium`, `tunjangan`, `lain_lain`, `gross_income`, `hari_kerja`, `dpp_percent`, `dpp`, `ter_category`, `tax_rate`, `pph_amount`, `is_dtp`, `pph_deducted`, `net_income`, `payment_date`, `reference_no`, `notes`, audit, soft delete.

**Temuan skema:**

- **Tidak ada unique `(non_employee_id, pay_period_id)`.** Duplikat dijaga aplikasi (`incomeStore`) dengan `COUNT` sebelum insert; ada race condition.
- `work_base_id` nullable; satu baris historis berisi `NULL`.
- `pay_period_id` NOT NULL, tetapi tidak ada FK; `period_year`/`period_month` denormalisasi dari periode.
- `pph_config_id` menyimpan snapshot konfigurasi yang dipakai saat hitung; nullable bila config belum ada.
- `category`, `calc_method`, `npwp`, `has_npwp`, `ptkp_status` adalah snapshot; perubahan master tidak mengubah baris lama kecuali dihitung ulang.
- Tidak ada kolom `work_base_id` yang dijamin konsisten dengan `non_employees.work_base_id`; `computeIncome` mengambil work base dari master saat hitung/ubah.

### 3.3 Tabel/group bersama

| Tabel/group | Pemilik | Pemakaian M9 | Catatan |
|-------------|---------|--------------|---------|
| `work_bases` | Org (M2) | Read-only | Validasi dan nama buku |
| `pay_periods` | Payroll (M11) | Read-only | Periode, tahun/bulan, tanggal |
| `pph_configs` | PPh (M10) | **Read-only langsung** | Config aktif, penalty, nik-as-npwp |
| `ter_rates` | PPh (M10) | **Read-only langsung** | Tarif TER bulanan/harian |
| `progressive_rates` | PPh (M10) | **Read-only langsung** | Lapisan Pasal 17 |
| `employees`, `employee_profiles` | Employee (M3) | Read-only | Peringatan NIK/NPWP ganda |
| `users` | Org (M2) | Read-only (FK audit) | `created_by`/`updated_by` |

**Catatan:** `pph_configs`, `ter_rates`, dan `progressive_rates` belum terdaftar di `dbpolicy` karena M10 belum dikerjakan. M9 tidak boleh menulisnya; pembacaan langsung dicatat sebagai utang kontrak sampai `pph.ReadService` tersedia.

---

## 4. Permission Lama dan Role

Hasil `SELECT` pada `hris_go`:

| ID | Permission | Dipakai route | Pemetaan generik saat ini | Catatan |
|----|------------|---------------|---------------------------|---------|
| 195 | `view non employees` | Ya (9 route) | `non_employees` V | Master, referensi, rekap, laporan tahunan |
| 196 | `manage non employees` | Ya (5 route) | `non_employees` All | Create/update/delete master |
| 197 | `manage non employee pph data` | Ya (5 route) | `non_employee_pph_data` All | Preview, income CRUD, recalculate |
| 198 | `export non employee pph` | Ya (2 route) | `non_employee_pph` V | Ekspor rekap & tahunan |

**Role grant (`role_has_permissions`):**

| Role | Permission non-employee |
|------|-------------------------|
| `superadmin` (1) | 4 (semua) |
| `hrmanager` (2) | **tidak ada** |
| `hr_ast` (3) | **tidak ada** |
| `hrbranch` (4) | **tidak ada** |
| `hrb_ast` (5) | **tidak ada** |
| `manajemen` (6) | **tidak ada** |
| `adm_manager` (7) | **tidak ada** |
| `management` (8) | **tidak ada** |

**Temuan permission:**

- **Hanya superadmin yang memiliki permission modul ini.** Role HR, manajemen, dan management tidak melihat menu Non Karyawan sama sekali.
- `permission_scopes` **belum punya satu pun baris resource non-employee**; 0 dari 135 baris / 37 resource.
- Tidak ada grant langsung di `model_has_permissions`.
- Migrasi scope tanpa kebijakan baru akan menghasilkan **hanya superadmin** yang punya akses (superadmin juga otomatis mendapat seluruh katalog).
- `manage non employee pph data` memetakan generik ke resource `non_employee_pph_data`; `export non employee pph` ke `non_employee_pph` V. Nama resource ini perlu diganti ke katalog M9 agar konsisten.
- Modul ini belum punya resource `non_employee_report`; route laporan tahunan memakai `view non employees`.

---

## 5. Halaman Frontend

### 5.1 Route Admin

Sumber: `web/src/router/index.js:234-236, 373-375`.

| Halaman | Route | Komponen | Permission route lama |
|---------|-------|----------|-----------------------|
| Data Non Karyawan | `/admin/non-employee` | `Pages/Admin/NonEmployee/Data/Index.vue` | `view non employees` |
| PPh Non Karyawan | `/admin/non-employee/pph` | `Pages/Admin/NonEmployee/Pph/Index.vue` | `view non employees` |
| Laporan PPh Non Karyawan | `/admin/non-employee/laporan` | `Pages/Admin/NonEmployee/Laporan/Index.vue` | `view non employees` |

### 5.2 Menu Admin

Sumber: `web/src/Layouts/Admin/Sidebar.vue:131-133`.

Tiga item langsung di bawah grup **Non Karyawan**:

- Data Non Karyawan (`view non employees`)
- PPh Non Karyawan (`view non employees`)
- Laporan PPh Non Karyawan (`view non employees`)

Tidak ada halaman mock/deprecated.

### 5.3 Endpoint yang Dipakai Halaman

| Halaman | Endpoint utama |
|---------|----------------|
| Data | `GET /api/v1/non-employees?work_base_id=`, `GET /{id}`, `POST /`, `PUT /{id}`, `DELETE /{id}` |
| PPh | `GET /periods`, `GET /options`, `GET /pph/recap`, `POST /pph/preview`, `POST /pph/incomes`, `PUT/DELETE /pph/incomes/{id}`, `POST /pph/recalculate`, `GET /pph/recap/export` |
| Laporan | `GET /pph/annual`, `GET /pph/annual/export` |

### 5.4 Gap Permission dan Work Base Frontend

| Lokasi | Masalah |
|--------|---------|
| `router/index.js:234-236` | Route belum memakai `meta.resource`/`meta.scope`; masih lewat `ROUTE_PERMISSIONS` (`373-375`). |
| `Layouts/Admin/Sidebar.vue:131-133` | Item menu memakai `permission`, bukan `resource`/`scope`. |
| `Data/Index.vue:49` | `canManage = permission.can('manage non employees')`; tombol Create/Edit/Delete disembunyikan, bukan disabled untuk V-only. |
| `Data/Index.vue:310,367,456,464` | Aksi memakai `canManage` yang sama untuk create/edit/delete. |
| `Pph/Index.vue:54-55` | `canManage`/`canExport` memakai string lama; Create/Edit/Delete/Recalculate/Export tidak memakai scope. |
| `Pph/Index.vue:168-175` | `fetchOptions()` tidak mengirim `work_base_id`; daftar non-employee dari buku lain ikut muncul. |
| `Pph/Index.vue:229-243` | `requestBody()` tidak mengirim `work_base_id`; server memakai work base master. |
| `Laporan/Index.vue:46` | `canExport` memakai string lama. |
| `RolePermissionsTab.vue:184-191` | Belum ada grup **Non Karyawan**; resource baru akan masuk “Lainnya”. |
| `Data/Index.vue` | Tidak ada peringatan khusus untuk non-employee tanpa work base (data historis). |

---

## 6. Pemakaian Lintas Modul

### 6.1 Pembaca tabel M9 dari luar modul

| Modul | Berkas | Tabel | Operasi |
|-------|--------|-------|---------|
| PPh | `internal/modules/pph/annual.go:164,171-235` | `non_employee_incomes`, `non_employees` | `nonemployee.ReportRows` untuk ringkasan PPh tahunan; read-only |

Tidak ada modul lain yang membaca `non_employees` atau `non_employee_incomes`.

### 6.2 Penulis tabel M9 dari luar modul

**Tidak ada.** Hanya paket `nonemployee` yang menulis kedua tabel.

### 6.3 Pembacaan tabel modul lain oleh M9

| Tabel | Berkas | Tindakan M9 |
|-------|--------|-------------|
| `pay_periods`, `work_bases` | `master.go:337-361`, `master.go:490-499`, `income.go:350-358`, `income.go:425-429`, `recap.go:186-195`, `annual.go:219-223`, `export.go:31-40,194-198` | Tetap read-only; tambah validasi work base aktif |
| `pph_configs` | `taxdb.go:13-38` | Read-only; config aktif |
| `ter_rates`, `progressive_rates` | `taxdb.go:48-138` | Read-only; tarif TER/progresif |
| `employees`, `employee_profiles` | `master.go:588-609` | Read-only; peringatan NIK/NPWP ganda |
| `users` | FK audit | Read-only |

**Catatan kontrak:**

- `nonemployee.ReportRows` dan `ReportTotals` sudah diekspor dan dipakai PPh; ini adalah kontrak baca yang ada.
- M9 sebaiknya mempertahankan bentuk `ReportRow` agar M10 tidak rusak, atau menyediakan `ReadService` dengan method yang sama.
- `pph_configs`/`ter_rates`/`progressive_rates` adalah milik PPh (M10). M9 membaca langsung karena M10 belum ada; tidak boleh menulis.

---

## 7. Kandidat Dead/Duplicate/Orphan/Gap

| ID | Temuan | Bukti | Status usulan |
|----|--------|-------|---------------|
| M9-C1 | Resource non-employee belum ada di katalog RBAC | `internal/auth/catalog.go` 38 resource, tanpa non-employee | Tambah resource M9 |
| M9-C2 | Guard masih `RequirePermission`, belum V/C/U/D + management RO | `nonemployee/module.go:20-52` | Ganti seluruh guard |
| M9-C3 | Tabel M9 belum terdaftar `dbpolicy` | `internal/platform/dbpolicy/policy.go` tidak memuat `non_employees`/`non_employee_incomes` | Tambah `OwnerNonEmployee` + 2 rule |
| M9-C4 | Hanya superadmin yang punya permission | DB `role_has_permissions`; tidak ada grant role lain | Kebijakan grant default diminta di rencana |
| M9-C5 | Recap bocor lintas work base | `recap.go:125-155`: join income hanya `pay_period_id`, filter `OR i.id IS NOT NULL` | Join dan filter dengan `work_base_id` |
| M9-C6 | Opsi non-employee tidak difilter work base | `master.go:313-335`; `Pph/Index.vue:168-175` | Kirim/filter `work_base_id` |
| M9-C7 | Work base income tidak tervalidasi dengan master | `income.go:257-335` mengambil `emp.WorkBaseID`; request tidak membawa work base | Tambah `work_base_id` pada preview/store; validasi sama |
| M9-C8 | Recalculate dapat memindahkan income ke work base master saat ini | `income.go:528-600` → `computeIncome` menulis `work_base_id` master | Snapshot work base; jangan ubah saat recalculate |
| M9-C9 | Master dengan work base `NULL` masih bisa punya income | `non_employees.work_base_id` nullable; 1 baris historis | Kebijakan: wajib work base untuk income; data lama dilaporkan |
| M9-C10 | Duplikat income dijaga aplikasi, bukan DB | `income.go:430-438`; tidak ada unique `(non_employee_id,pay_period_id)` | Transaksi + integrity report; unique index dipertimbangkan |
| M9-C11 | Recalculate tidak transaksional dan error ditelan per baris | `income.go:528-600` | Transaksi/rollback atau laporkan error eksplisit |
| M9-C12 | TER bulanan tanpa tabel tarif menghasilkan PPh 0 diam-diam | `taxdb.go:48-93`; `tax.go:70-79` | Tolak 422 bila config ada tetapi TER kosong |
| M9-C13 | `loadTaxConfig`/`dbTerLookup`/`dbProgressiveLookup` menelan error DB | `taxdb.go:13-138` | Propagasikan error |
| M9-C14 | Alias route trailing slash | `module.go:40-43`; 2 registrasi tambahan | Verifikasi klien, lalu hapus |
| M9-C15 | `nextCode` memakai `MAX(id)+1` dan retry 3x | `master.go:225-244,579-583` | Ganti ke kode berbasis sequence/retry yang benar |
| M9-C16 | Frontend memakai permission string lama dan menyembunyikan tombol | `Data/Index.vue:49,367,456,464`; `Pph/Index.vue:54-55`; `Laporan/Index.vue:46` | Ganti ke scope + tombol disabled |
| M9-C17 | Tidak ada route test/integrity script M9 | package nonemployee hanya `master_test.go`, `tax_test.go` | Tambah route test + skrip read-only |
| M9-C18 | Work base tidak dicek aktif | `payroll.LoadWorkBase` tidak memfilter `is_active` | Validasi aktif |
| M9-C19 | `availableYears` tidak difilter work base | `annual.go:228-234` | Filter `work_base_id` |
| M9-C20 | `total_penerima` rekap mencampur terdaftar vs tercatat | `recap.go:218-244` | Pisahkan `total_terdaftar`/`total_dicatat` |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, konfirmasi tidak ada klien mobile/desktop, tambahkan route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 8. Temuan Data pada DB Lokal (Read-Only)

Diambil dari `hris_go` pada 7 Desember 2026. Angka ini adalah **baseline**, bukan data produksi.

| Pemeriksaan | Hasil |
|-------------|-------|
| Baris `non_employees` | **2** |
| Baris soft-deleted `non_employees` | **0** |
| Distribusi kategori | `freelance` **2** |
| Distribusi metode | `bukan_pegawai` **2** |
| Master tanpa `work_base_id` | **1** (`NE-0001`, aktif) |
| Master dengan `work_base_id` | **1** (`NE-0002`, work base 1, aktif) |
| Master ber-NPWP | **1** (`NE-0002`); `NE-0001` tanpa NPWP |
| Baris `non_employee_incomes` | **2** |
| Baris soft-deleted incomes | **0** |
| Income periode 10/2026 | **1** (`NE-0001`, work base `NULL`, bruto 2.000.000, PPh 50.000, dipotong 50.000, non-DTP) |
| Income periode 12/2026 | **1** (`NE-0002`, work base 1, bruto 1.600.000, PPh 40.000, dipotong 0, DTP) |
| Duplikat `(non_employee_id, pay_period_id)` | **0** |
| Income tanpa non-employee | **0** |
| Income dengan periode di luar `pay_periods` | **0** |
| Income dengan `period_year/month` tidak cocok periode | **0** |
| Income DTP dengan `pph_deducted > 0` | **0** |
| Income non-DTP dengan `pph_deducted <> pph_amount` | **0** |
| Income dengan work base berbeda dari master | **0** (selain `NULL`) |
| `pph_configs` aktif | **1** (TER/gross; `non_npwp_penalty=1`; multiplier 1,20; `nik_as_npwp=1`) |
| `ter_rates` / `progressive_rates` | **125 / 5** |
| Baris `permission_scopes` non-employee | **0** |
| Total `permission_scopes` | **135 baris / 37 resource** |

**Interpretasi:**

1. Modul Non Karyawan **hampir kosong** di DB lokal; risiko utama bukan volume, melainkan validasi work base, snapshot, dan akses role.
2. **Satu master dan satu income tidak punya work base.** Income tersebut saat ini tidak akan muncul di rekap/laporan tahunan yang selalu meminta work base, tetapi dapat muncul di rekap buku lain karena join rekap tidak memfilter work base.
3. **Hanya superadmin yang dapat membuka modul**, sehingga HR/manajemen tidak pernah memakainya di data ini.
4. **Tidak ada duplikat**, tetapi tidak ada constraint DB; race dua request dapat membuat dua baris.
5. **PPh config dan tarif tersedia lengkap** (1 config, 125 TER, 5 progresif), sehingga perhitungan dapat diuji tanpa membuat config baru.
6. **Tidak ada `pay_records` berstatus `locked`** yang relevan karena non-employee tidak masuk payroll; tidak ada lock khusus modul ini.

---

## 9. Verifikasi Baseline

Yang sudah dijalankan pada 7 Desember 2026:

```bash
go run ./cmd/routedump | grep -i non-employee     # 18 registrasi
```

Query read-only DB untuk skema, baris, permission, role grant, dan isi tabel.

Yang belum dijalankan pada baseline ini:

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

Perbandingan route matriks dan gate penuh dilakukan saat verifikasi G-M9/G-CORE. Inventaris ini tidak mengubah kode.

**Status:** baseline M9-01 selesai. Rencana teknis dan hasil eksekusi ada di `docs/rencana-modul-m9-non-employee.md` §16.
