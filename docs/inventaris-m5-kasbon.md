# Inventaris Baseline M5 — Kasbon

**Tanggal:** 5 Desember 2026
**Paket kerja:** M5-01 (baseline inventory)
**Status:** baseline M5-01 — dieksekusi 6 Desember 2026 pada branch `m5-kasbon`; hasil implementasi ada di `docs/rencana-modul-m5-kasbon.md` §16. Angka di bawah adalah baseline sebelum perubahan; catatan hasil ada di bagian terkait.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A (M5 Kasbon), `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m4-schedule.md` §5–§6 dan §16, `docs/inventaris-m4-schedule.md`, `docs/rencana-modul-m2-org.md`, serta pola `docs/inventaris-m2-org.md`.
**Cakupan:** `internal/modules/kasbon/**`, route Kasbon di `internal/router/router.go`, frontend `web/src/Pages/Admin/Kasbon/**`, menu/route Kasbon, tabel `employee_kasbon`, dan pemakaian lintas modul (payroll, dashboard, reports).
**Metode:** pembacaan route registrasi Go, handler, query tabel, `grep` frontend, serta verifikasi **read-only** pada salinan DB lokal `hris_go` (skema, permission, role grant, isi tabel) pada 5 Desember 2026. Verifikasi runtime (`cmd/routedump`, log akses) tetap dijalankan saat verifikasi akhir G-CORE.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Route backend Kasbon | **4 registrasi (3 path unik)** baseline; M5 menghapus duplikat → **3 route** |
| Halaman/route frontend | **1 halaman + 4 redirect lama** baseline; M5 menghapus redirect → **1 halaman** |
| Permission lama di DB | **8** (2 dipakai route) |
| Tabel milik M5 | **1** (`employee_kasbon`) |
| Tabel dibaca M5 | **5** (`pay_periods`, `pay_records`, `work_bases`, `employees`, `employee_period_members`) |
| Penulis tabel `employee_kasbon` dari luar modul | **0** |
| Pembaca langsung `employee_kasbon` dari luar modul | **1 file** (`payroll/util.go`), 2 call site |
| Baris `employee_kasbon` di salinan DB lokal | **0** |
| Baris `permission_scopes` resource `kasbon` | **0** dari 43 baris |
| Kandidat dead/duplikat/orphan/gap | **14 kelompok** |

---

## 2. Route Backend M5

Mount: `internal/router/router.go:65` → `kasbon.Mount(r, d)`.
Sumber: `internal/modules/kasbon/module.go:56-67`. Base path **`/api/v1/kasbon`** (bukan `/api/schedule`).

| # | Method | Path | Permission lama | Handler | Status |
|---|--------|------|-----------------|---------|--------|
| 1 | GET | `/api/v1/kasbon/periods` | `view kasbon` | `periods` | Aktif |
| 2 | POST | `/api/v1/kasbon/save` | `edit kasbon` | `save` | Aktif |
| 3 | GET | `/api/v1/kasbon` | `view kasbon` | `index` | Aktif |
| 4 | GET | `/api/v1/kasbon/` | `view kasbon` | `index` | **Duplikat** — dihapus M5 |

**Catatan route:**

- Semua guard masih `auth.RequirePermission(...)`; belum ada V/C/U/D dan belum ada `RequireManagementReadOnly`.
- Tidak ada route create/delete/approve/disburse tersendiri. `save` adalah upsert: nominal > 0 menyimpan/mengubah, nominal 0 menghapus baris (soft-delete).
- `periods` hanya membaca `pay_periods`; tidak memerlukan work base.
- `index` dan `save` mewajibkan `pay_period_id` + `work_base_id`; `work_base_id` hanya dipakai sebagai lensa daftar dan gate membership, tidak disimpan di `employee_kasbon`.
- `save` menolak perubahan bila ada `pay_records` berstatus `locked` untuk anggota periode.

---

## 3. Tabel MySQL

Skema `employee_kasbon` **sudah ada di DB produksi** (tidak ada DDL di repo). Hasil verifikasi read-only `hris_go`:

```sql
CREATE TABLE employee_kasbon (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  uuid char(36) DEFAULT NULL,
  employee_id bigint unsigned NOT NULL,
  pay_period_id bigint unsigned NOT NULL,
  amount decimal(15,2) NOT NULL DEFAULT '0.00',
  notes text,
  created_by bigint unsigned DEFAULT NULL,
  updated_by bigint unsigned DEFAULT NULL,
  created_at timestamp NULL DEFAULT NULL,
  updated_at timestamp NULL DEFAULT NULL,
  deleted_at timestamp NULL DEFAULT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY employee_kasbon_period_unique (employee_id, pay_period_id),
  UNIQUE KEY employee_kasbon_uuid_unique (uuid),
  KEY employee_kasbon_created_by_foreign (created_by),
  KEY employee_kasbon_updated_by_foreign (updated_by),
  KEY employee_kasbon_pay_period_id_index (pay_period_id),
  CONSTRAINT ... FOREIGN KEY (employee_id) REFERENCES employees (id) ON DELETE CASCADE,
  CONSTRAINT ... FOREIGN KEY (pay_period_id) REFERENCES pay_periods (id) ON DELETE CASCADE,
  CONSTRAINT ... FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL,
  CONSTRAINT ... FOREIGN KEY (updated_by) REFERENCES users (id) ON DELETE SET NULL
);
```

| Tabel | Pemilik wajar | Bukti tulis | Catatan |
|-------|---------------|-------------|---------|
| `employee_kasbon` | M5/Kasbon | `module.go:301,309,314` | **Unique `(employee_id, pay_period_id)` sudah ada**; satu baris per karyawan per periode |
| `pay_periods` | Payroll (M11) | — | Read-only: daftar periode + validasi periode |
| `pay_records` | Payroll (M11) | — | Read-only: cek status `locked` |
| `work_bases` | Org (M2) | — | Read-only: validasi work base |
| `employees`, `employee_period_members` | Employee (M3) | — | Read-only: gate Karyawan Periode |
| `users` | Org (M2) | — | FK `created_by`/`updated_by` |

**Temuan penting:**

- Unique key `employee_kasbon_period_unique` **sudah menjamin tidak ada duplikat** `(employee_id, pay_period_id)`. Tidak diperlukan dedupe atau unique index baru.
- Salinan DB lokal berisi **0 baris** `employee_kasbon`; tidak ada data lama yang perlu dibersihkan.
- Belum ada rule `employee_kasbon` di `internal/platform/dbpolicy/policy.go:140-207`; `OwnerKasbon` belum ada di enum owner.
- Belum ada page key `admin.kasbon` di `internal/platform/pagesettings/registry.go:71-84` (M4 mendaftarkan `admin.schedule`).

---

## 4. Permission Lama dan Role

Hasil `SELECT id, name FROM permissions WHERE name LIKE '%kasbon%'` pada `hris_go`:

| ID | Permission | Dipakai route? | Pemetaan generik saat ini | Catatan |
|----|------------|----------------|---------------------------|---------|
| 94 | `view kasbon` | Ya (`periods`, `index`) | `kasbon` V | |
| 95 | `create kasbon` | Tidak | `kasbon` C | `save` membuat baris baru |
| 96 | `edit kasbon` | Ya (`save`) | `kasbon` U | |
| 97 | `delete kasbon` | Tidak | `kasbon` D | Tidak ada route delete; `save` nominal 0 memakai U |
| 98 | `approve kasbon` | Tidak | `kasbon` U | Fitur approval tidak ada di Go |
| 99 | `disburse kasbon` | Tidak | `kasbon` U (`explicitScopes`) | Fitur pencairan tidak ada di Go |
| 100 | `pay kasbon installments` | Tidak | `kasbon` U (`explicitScopes`) | Fitur cicilan tidak ada di Go |
| 101 | `push kasbon to payroll` | Tidak | `kasbon` U (`explicitScopes`) | Payroll membaca otomatis; tidak ada aksi push |

**Role grant (role_has_permissions):**

| Role | Permission kasbon |
|------|-------------------|
| `hrmanager` | `view`, `create`, `edit`, `delete`, `approve`, `disburse`, `pay installments`, `push to payroll` |
| `hr_ast` | `view` |
| `manajemen` | `view` |
| `superadmin` | semua |
| Role lain | tidak ada |

**Temuan:**

- Tidak ada permission `manage kasbon`.
- `permission_scopes` resource `kasbon` **kosong**; permission kasbon selama ini masuk kategori `deferred` karena resource belum ada di katalog. Migrasi M5 akan menambahkan baris role yang belum ada.
- Role `management` (English, role baru M2) tidak punya permission kasbon lama; tanpa grant eksplisit lewat User Management, menu Kasbon tidak akan tampil untuk role itu. Ini konsekuensi model tanpa fallback.
- `model_has_permissions` tidak punya grant kasbon langsung; seluruh akses berasal dari role.

---

## 5. Halaman Frontend

### 5.1 Route

Sumber: `web/src/router/index.js:72-74,218-223,389`.

| Halaman | Route | Komponen | Permission route lama | Catatan |
|---------|-------|----------|-----------------------|---------|
| Kasbon | `/admin/kasbon` | `Pages/Admin/Kasbon/Index.vue` | `view kasbon` (peta `kasbon.index`) | Satu-satunya halaman fungsional |
| Redirect lama | `/admin/kasbon/requests` | — | — | Dihapus M5 |
| Redirect lama | `/admin/kasbon/approvals` | — | — | Dihapus M5 |
| Redirect lama | `/admin/kasbon/repayments` | — | — | Dihapus M5 |
| Redirect lama | `/admin/kasbon/history` | — | — | Dihapus M5 |

### 5.2 Menu

Sumber: `web/src/Layouts/Admin/Sidebar.vue:73-80`.

| Grup | Item | Route | Permission | Catatan |
|------|------|-------|------------|---------|
| — | Kasbon | `/admin/kasbon` | `view kasbon` | Top-level, tanpa submenu; belum memakai `resource` |

### 5.3 Endpoint yang Dipakai Halaman

Sumber: `web/src/Pages/Admin/Kasbon/Index.vue` dan `scripts/api-paths.json`.

| Fungsi | Endpoint |
|--------|----------|
| Daftar periode | `GET /api/v1/kasbon/periods` |
| Daftar kasbon per periode + work base | `GET /api/v1/kasbon?pay_period_id=&work_base_id=&page=&per_page=&search=` |
| Simpan/ubah/hapus nominal | `POST /api/v1/kasbon/save` |

**Perilaku halaman saat ini:**

- `canEdit` memakai permission lama `permission.can('edit kasbon')` (`Index.vue:53`), bukan `canProcess('kasbon')`.
- Work base diambil dari `useWorkBaseStore` (hanya work base aktif) dan dipilih lewat `?tab=CODE`.
- Nominal 0 dianggap tidak punya kasbon; isian disimpan di state `edits` sampai tombol Simpan.
- Halaman tidak mengetahui status payroll terkunci sampai `save` mengembalikan 403.
- Tautan "Buka Kasbon" dari Gaji Karyawan (`web/src/Pages/Admin/Payroll/GajiKaryawan/Index.vue:591`) tidak dijaga permission.

### 5.4 User Management

- `RolePermissionsTab.vue:180-196` — `GROUP_CONFIG` belum punya grup Kasbon; resource baru akan jatuh ke grup "Lainnya".
- `PermissionMatrixModal.vue` membaca `/api/rbac/resources`; resource baru otomatis tampil.

### 5.5 Script inventaris

- `scripts/pages.json:35-39` memuat 4 route redirect lama; bila route dihapus, daftar ini harus diperbarui agar page sweep tidak 404.
- `scripts/api-paths.json` hanya mencatat 3 endpoint aktif; route trailing slash tidak dipakai.
- `scripts/compare.mjs:25` memakai `GET /api/v1/kasbon?work_base_id=1&pay_period_id=11` (tanpa slash).

---

## 6. Pemakaian Lintas Modul

### 6.1 Pembacaan langsung `employee_kasbon`

| Modul | File | Fungsi | Operasi |
|-------|------|--------|---------|
| Payroll | `internal/modules/payroll/util.go:889-901` | `kasbonForPeriod(db, periodID)` | SELECT `employee_id, amount` per periode, `deleted_at IS NULL` |
| Payroll | `internal/modules/payroll/gaji.go:154` | perhitungan grid gaji | memakai `kasbonForPeriod` |
| Payroll | `internal/modules/payroll/gaji.go:903` | perhitungan preview/simpan | memakai `kasbonForPeriod` |

Tidak ada modul lain yang membaca `employee_kasbon` langsung.

### 6.2 Pembacaan `pay_records.cashbon` (bukan tabel Kasbon)

| Modul | File | Catatan |
|-------|------|---------|
| Dashboard | `internal/modules/dashboard/statistik.go:352-429` | Breakdown "Kasbon" dari `pay_records.cashbon` |
| Reports | `internal/modules/reports/handlers_payroll.go:160-640`; `exports.go:590,652` | Kolom "Kasbon" dari `pay_records.cashbon` |
| Payroll | `gaji.go`, `payslip.go` | Slip dan rekap memakai `pay_records.cashbon` |

Modul-modul ini **tidak perlu diubah di M5**; kontraknya adalah `pay_records.cashbon`, bukan tabel Kasbon.

### 6.3 Penulisan lintas modul

**Tidak ditemukan.** Satu-satunya penulis `employee_kasbon` adalah modul Kasbon sendiri (`module.go:295-324`).

### 6.4 Frontend lintas modul

| File | Penggunaan | Catatan |
|------|------------|---------|
| `Payroll/GajiKaryawan/Index.vue:581-597` | Tautan ke `/admin/kasbon` | Perlu digating `canView('kasbon')` |
| `Employees/PengelolaanKaryawan/Components/ModalPengakhiran.vue:220` | Teks checkbox "Keuangan bersih (kasbon, pinjaman)" | Bukan API; tidak diubah |
| `Statistik/Index.vue:237` | Teks "BPJS+PPh+Kasbon" | Bukan API; tidak diubah |
| `Index.vue`, `Login.vue` | Teks pemasaran/onboarding | Tidak diubah |

---

## 7. Kandidat Dead/Duplicate/Orphan/Gap

| ID | Temuan | Bukti | Status / tindakan |
|----|--------|-------|-------------------|
| M5-C1 | Route duplikat `GET /api/v1/kasbon/` | `module.go:65`; `api-paths.json` hanya memakai tanpa slash | Hapus route; route test mengunci 3 route |
| M5-C2 | 4 redirect frontend lama tanpa tanggal sunset | `router/index.js:219-223`; `scripts/pages.json:35-39` | Putuskan: hapus + update `pages.json`, atau pertahankan dengan sunset |
| M5-C3 | 4 permission proses tanpa route (approve/disburse/installments/push) | DB permission 98-101; `scope.go:60-63` | Usul: retired; mapping edit/create/view/delete tetap |
| M5-C4 | Payroll query langsung `employee_kasbon` | `payroll/util.go:889-901` | Pindah ke service Kasbon; payroll hanya baca |
| M5-C5 | Tidak ada route test Kasbon | `internal/modules/kasbon` hanya `module.go` | Tambah `module_route_test.go` |
| M5-C6 | `employee_kasbon` belum punya owner `dbpolicy` / page key | `policy.go:140-207`; `pagesettings/registry.go:71-84` | Tambah `OwnerKasbon`, rule, `admin.kasbon` |
| M5-C7 | `save` tidak memvalidasi work base aktif | `module.go:203,95`; `exists()` hanya cek `deleted_at` | Validasi `is_active=1` untuk `save` |
| M5-C8 | Gate membership diduplikasi (raw JOIN vs `domain.PeriodMembers`) | `module.go:113,130,351-360` | Pusatkan ke `domain.PeriodMembers` + filter karyawan hidup |
| M5-C9 | `index` tidak mengirim status payroll terkunci | `module.go:180-191`; UI baru tahu saat save 403 | Tambah `locked` di respons; UI disable |
| M5-C10 | `save` memakai INSERT buta meski unique key ada | `module.go:313-320` | Upsert atomik `ON DUPLICATE KEY UPDATE` |
| M5-C11 | Nominal 0 + catatan tetap menyimpan baris | `module.go:298` (`isEmpty` butuh notes nil) | Putuskan: 0 selalu menghapus baris |
| M5-C12 | Frontend memakai permission lama | `Index.vue:53`; `Sidebar.vue:79`; `router/index.js:389` | Ganti ke resource/scope `kasbon` |
| M5-C13 | Tautan Gaji Karyawan tidak dijaga | `GajiKaryawan/Index.vue:591` | Sembunyikan bila tanpa `canView('kasbon')` |
| M5-C14 | Resource Kasbon tidak punya grup di matriks | `RolePermissionsTab.vue:180-196` | Tambah grup Kasbon |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, konfirmasi tidak ada klien mobile/desktop, tambah route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

**Status eksekusi 6 Desember 2026:** seluruh kandidat M5-C1–M5-C14 ditutup atau diputuskan sesuai rencana §15–§16. Route duplikat, 4 redirect, 4 permission proses, route map lama, dan query langsung payroll sudah dihapus/diganti. Detail verifikasi ada di `docs/rencana-modul-m5-kasbon.md` §16.

---

## 8. Verifikasi yang Harus Dijalankan

```bash
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

Route matrix Kasbon belum ada; M5 harus menambah `internal/modules/kasbon/module_route_test.go` mengikuti pola `internal/modules/schedule/module_route_test.go:13-26`.

**Status:** baseline M5-01. Rencana teknis ada di `docs/rencana-modul-m5-kasbon.md`; eksekusi menunggu review user.
