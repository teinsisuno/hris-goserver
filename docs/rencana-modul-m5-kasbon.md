# Rencana Teknis M5 — Kasbon

**Tanggal:** 5 Desember 2026
**Induk:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A
**Status:** **rencana — menunggu review user sebelum eksekusi.**
**Prasyarat:** M2 Org (work base) dan M3 Employee (`employees`, `employee_period_members`) selesai; RBAC V/C/U/D, `dbpolicy`, dan pola service kontrak sudah ada. M4 tidak menjadi prasyarat fungsional Kasbon, tetapi sudah selesai dan pola kerjanya dipakai.
**Dasar:** `docs/inventaris-m5-kasbon.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m4-schedule.md` §5–§6 dan §16, `docs/inventaris-m4-schedule.md`, `docs/rencana-modul-m2-org.md` §5–§7.
**Prinsip:** Core sudah ada. M5 adalah perbaikan kepemilikan tabel, penerapan RBAC, penutupan query langsung payroll, penegakan work base/Karyawan Periode, perbaikan integritas simpan, dan pembersihan — bukan pembangunan ulang UI.
**Gate:** verifikasi gate M2/M3/M4/M5 tetap **ditunda dan digabung ke G-CORE** (keputusan 5 Desember 2026). Implementasi M5 tetap diselesaikan dan di-commit; checklist G-M5 dijalankan pada verifikasi akhir Core.
**Larangan:** tidak menyentuh engine/tabel/route Supervisor; tidak mengubah definisi karyawan aktif (SCH-01); tidak menambah DSN/pool kedua; tidak mengubah skema `employee_kasbon`; tidak mengubah desain UI di luar RBAC dan perbaikan yang disebut dokumen ini.

---

## 0. Ringkasan Keputusan (usulan)

1. **Resource RBAC M5 (1):** `kasbon` dengan V+C+U; D tidak diekspos karena tidak ada route hapus. `save` dijaga `RequireAnyScope("kasbon", Create, Update)`.
2. **Empat permission proses lama di-retire:** `approve kasbon`, `disburse kasbon`, `pay kasbon installments`, `push kasbon to payroll`; fiturnya tidak ada di aplikasi Go. `view/create/edit/delete kasbon` tetap dipetakan; D dari `delete kasbon` dimask katalog.
3. **Satu baris per karyawan per periode.** Unique key `employee_kasbon_period_unique (employee_id, pay_period_id)` sudah ada di DB dan dipertahankan. `work_base_id` **tidak** ditambahkan ke tabel; work base adalah lensa daftar dan gate membership.
4. **Payroll membaca lewat service.** `payroll/util.go` tidak lagi query `employee_kasbon` langsung; memakai `kasbon.Service.AmountsForPeriod`.
5. **Kepemilikan tabel:** tambah `OwnerKasbon` di `dbpolicy`, daftarkan `employee_kasbon` dengan `ReadAll: true`, dan daftarkan page key `admin.kasbon`.
6. **Gate tunggal Karyawan Periode:** `domain.PeriodMembers(db, periodID, workBaseID)` + filter karyawan non-deleted. Work base wajib; `save` menolak work base nonaktif.
7. **Simpan atomik:** upsert `ON DUPLICATE KEY UPDATE` (restore soft-deleted), nominal 0 selalu menghapus baris, validasi nominal/catatan, dan seluruh perubahan dalam satu transaksi.
8. **Status kunci payroll terlihat:** `GET /api/v1/kasbon` mengembalikan `locked`; frontend menonaktifkan input/tombol dan menampilkan pesan. `save` tetap menolak 403 sebagai lapisan kedua.
9. **Frontend memakai resource/scope:** route `meta.resource`, sidebar `resource`, `canProcess('kasbon')`; tautan dari Gaji Karyawan digating; route/permission lama dibersihkan.
10. **Tidak ada perubahan skema.** Skrip M5 hanya laporan integritas read-only. Migrasi yang dijalankan hanya `migrate-scopes` untuk resource `kasbon`.
11. **Gate M5 digabung ke G-CORE.** M5 tidak menunggu gate M2/M3/M4 dijalankan lebih dulu.

---

## 1. Tujuan M5

1. Menetapkan **kepemilikan tabel Kasbon**: `employee_kasbon` milik M5, tabel Employee/Payroll/Org hanya dibaca.
2. Menerapkan **RBAC V/C/U/D** pada seluruh route Kasbon dan menghapus guard `RequirePermission` di modul ini.
3. Menegakkan **management view-only** pada route Kasbon.
4. Menegakkan **work base** dan **Karyawan Periode** pada baca dan tulis; user tidak bisa menyimpan kasbon untuk karyawan di luar buku/periode.
5. Menutup **query langsung lintas modul**: Payroll membaca kasbon lewat service, bukan tabel.
6. Menjadikan **simpan kasbon atomik dan idempoten**: upsert, restore baris soft-deleted, satu transaksi, unique key sebagai penjaga terakhir.
7. Menyelaraskan **aturan bisnis**: nominal 0 menghapus, nominal negatif/terlalu besar ditolak, catatan dibatasi, item non-anggota dilaporkan.
8. Menampilkan **status kunci payroll** di halaman Kasbon agar user tidak menulis lalu ditolak.
9. Merapikan **frontend Kasbon**: resource/scope, menu, tombol disabled, tautan Gaji Karyawan, dan matriks User Management.
10. Menghapus **dead code/dead route/dead permission** M5 dan mencatat setiap pengecualian.
11. Menyediakan **service kontrak Kasbon** untuk Payroll dan modul lain di masa depan.
12. Menyelesaikan **tes, dokumentasi, dan checklist G-M5**.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Isi |
|------|-----|
| Baca kasbon | Daftar periode, daftar karyawan per periode/work base, pencarian, pagination, ringkasan, status kunci |
| Tulis kasbon | Simpan/ubah/hapus nominal per karyawan, restore baris soft-deleted, validasi, transaksi |
| RBAC & ownership | Resource `kasbon`, guard V/C/U/D, management read-only, `dbpolicy`, migrasi scope |
| Work base | Validasi work base, gate Karyawan Periode, work base aktif untuk tulis |
| Kontrak modul | `kasbon.Service`; Payroll berhenti query langsung |
| Integritas | Upsert, unique key, validasi nominal/catatan, laporan orphan |
| Frontend | `meta.resource`, sidebar, `canProcess`, status locked, tautan Gaji Karyawan, grup matriks |
| Pembersihan | Route trailing slash, redirect lama, permission proses lama, route map lama, `scripts/pages.json` |
| Dokumentasi | Inventaris, rencana, hasil implementasi, catatan operasional |

### 2.2 Out of scope

| Area | Pemilik / jadwal |
|------|------------------|
| Engine Supervisor, route/tabel Supervisor | Setelah G-CORE |
| Payroll (M11) selain pemakaian service baca | M11; M5 hanya mengganti query langsung dan mempertahankan perilaku |
| Dashboard/Reports yang membaca `pay_records.cashbon` | M12/M11; tidak diubah |
| Skema/tabel `employee_kasbon` (kolom, index, FK) | Tidak diubah; unique key sudah ada |
| Penambahan `work_base_id` ke `employee_kasbon` | Tidak dilakukan; keputusan §14 D3 |
| `user_work_bases` dan pembatasan akses user per work base | Fase 1 WP-08 (belum ada di kode) |
| Alur pengajuan/approval/pencairan/cicilan kasbon | Tidak ada di aplikasi Go; permission-nya di-retire |
| Definisi karyawan aktif (SCH-01) | Setelah Core stabil |
| Redesign UI di luar RBAC/lock | Tidak dilakukan |
| Multi-cabang | Tidak didukung (satu instance = satu cabang) |

---

## 3. Inventaris dan Koreksi

Acuan angka: `docs/inventaris-m5-kasbon.md` — **4 route backend** (3 unik), **1 halaman + 4 redirect frontend**, **8 permission lama**, **1 tabel milik M5**, **1 pembaca langsung lintas modul**, **14 kandidat dead/gap**.

**Koreksi/temuan yang mengubah rencana:**

| Temuan | Verifikasi | Dampak |
|--------|------------|--------|
| Unique `(employee_id, pay_period_id)` sudah ada | `SHOW CREATE TABLE employee_kasbon` di `hris_go` | Tidak perlu dedupe/unique index baru; fokus ke upsert |
| Tabel kasbon kosong di salinan DB | `COUNT(*) = 0` | Tidak ada data lama yang perlu dimigrasikan |
| Permission kasbon ada 8, bukan 2 | `permissions` ID 94–101 | Perlu keputusan mapping/retire (§14 D2) |
| `permission_scopes` resource `kasbon` kosong | 43 baris total, 0 kasbon | Migrasi M5 menambah baris role yang belum ada |
| Role `management` tidak punya permission kasbon lama | `role_has_permissions` | Menu Kasbon tidak tampil sampai superadmin memberi V |
| Payroll query langsung `employee_kasbon` | `payroll/util.go:889-901` | M5-03 mengganti dengan service |
| `save` memakai INSERT buta | `module.go:313-320` | M5-04 upsert atomik |
| Work base hanya dicek keberadaan | `module.go:95,203`; `exists()` | M5-04 validasi aktif untuk tulis |
| Gate membership diduplikasi | `module.go:130,351-360` | M5-04 `domain.PeriodMembers` |
| Frontend masih permission lama | `Index.vue:53`; `Sidebar.vue:79`; `router/index.js:389` | M5-05 resource/scope |
| Tidak ada route test | package hanya `module.go` | M5-07 route test |

---

## 4. Prinsip Data dan Aturan Bisnis

### 4.1 Periode dan Karyawan Periode

- Kasbon selalu terikat pada satu **pay period** (`pay_periods`). Periode wajib ada dan `deleted_at IS NULL`; periode lama tetap boleh dibaca.
- Karyawan yang boleh ditampilkan/ditulis adalah anggota **Karyawan Periode** (`employee_period_members`) untuk `pay_period_id` dan `work_base_id` terpilih.
- Gate tunggal: `domain.PeriodMembers(db, periodID, workBaseID)` ditambah filter `employees.deleted_at IS NULL`. Tidak ada syarat work-history overlap tambahan.
- Bila tidak ada anggota sama sekali, `save` mengembalikan 422 dengan pesan yang mengarahkan ke Pengelolaan Gaji → tab Karyawan Periode (perilaku sekarang dipertahankan).
- Item untuk karyawan yang valid tetapi bukan anggota buku/periode **dilewati** dan dihitung `ignored`; bukan error seluruh request (perilaku sekarang).
- Karyawan yang tidak ada/soft-deleted pada item → 422 (perilaku sekarang).

### 4.2 Work base

- `work_base_id` wajib untuk `GET /api/v1/kasbon` dan `POST /api/v1/kasbon/save`.
- **Baca:** work base harus ada dan `deleted_at IS NULL`; work base nonaktif boleh dibaca untuk histori.
- **Tulis:** work base harus ada, `deleted_at IS NULL`, dan `is_active = 1`. Work base nonaktif → 422 dengan pesan yang jelas.
- Frontend hanya menampilkan work base aktif (`useWorkBaseStore.activeItems`), sehingga validasi aktif adalah lapisan pertahanan backend.
- Tidak ada `user_work_bases` di kode saat ini. M5 **tidak** menjadikan work base sebagai batas akses user; itu tetap WP-08. Yang ditegakkan adalah validitas work base dan membership.

### 4.3 Model data kasbon

- **Satu baris per karyawan per periode.** Unique key `employee_kasbon_period_unique (employee_id, pay_period_id)` sudah ada dan dipertahankan.
- **Tidak ada `work_base_id` di `employee_kasbon`.** Work base adalah lensa pengelolaan: halaman menampilkan karyawan yang menjadi anggota buku itu, tetapi potongan tetap satu per karyawan/periode agar payroll tidak memotong dua kali.
- Bila seorang karyawan tercatat sebagai anggota dua work base pada periode yang sama (data tidak normal), baris kasbon yang sama tampil di kedua buku; menyimpan dari salah satu buku mengubah baris yang sama, dan payroll tetap memotong sekali. Skrip integritas melaporkan kondisi ini sebagai informasi.
- `amount` adalah `decimal(15,2)`. API membulatkan 2 desimal; nominal negatif ditolak; nominal di atas `999.999.999.999,99` ditolak agar tidak overflow.
- `notes` maksimal 500 karakter setelah trim; string kosong disimpan sebagai `NULL`.
- Baris dihapus secara **soft-delete** (`deleted_at`). Menyimpan nominal > 0 pada baris yang pernah dihapus akan **restore** baris yang sama.
- `uuid` unik diisi saat insert; tidak diubah saat update.

### 4.4 Baca daftar (`GET /api/v1/kasbon`)

- Parameter: `pay_period_id` dan `work_base_id` wajib; `search` maksimal 100 karakter; `page` minimal 1; `per_page` 1–200 (default 25).
- Urutan tetap `employees.name`; pencarian nama/kode/NIP/NIK dipertahankan.
- `memberIDs` dihitung sekali dari gate Karyawan Periode; dipakai untuk daftar, ringkasan, dan status kunci.
- Ringkasan tetap: `members`, `with_kasbon`, `without_kasbon`, `total`, `average`. Hanya baris aktif dengan `amount > 0` yang dihitung `with_kasbon`.
- Respons menambah **`locked`** (boolean) dan **`locked_count`** (jumlah record payroll terkunci) tanpa mengubah field lama.
- Bentuk respons lama (`data`, `meta`, `summary`, `period`, `work_base`) dipertahankan.
- `GET /api/v1/kasbon/periods` tidak berubah.

### 4.5 Simpan/ubah/hapus (`POST /api/v1/kasbon/save`)

- Validasi request:
  - `items` wajib berisi minimal satu baris.
  - `pay_period_id` valid; `work_base_id` valid dan aktif.
  - Bila tidak ada anggota Karyawan Periode → 422.
  - Bila ada `pay_records` berstatus `locked` untuk anggota periode → 403 (perilaku sekarang).
- Untuk setiap item:
  - `employee_id` wajib; karyawan harus ada dan non-deleted.
  - Bukan anggota `(period, work_base)` → `ignored++`, tidak ditulis.
  - `amount` **wajib ada**; bila tidak dikirim → 422. Nilai di-parse, dibulatkan 2 desimal; negatif atau melebihi batas → 422.
  - `notes` > 500 karakter → 422; string kosong menjadi `NULL`.
  - `employee_id` duplikat dalam payload: nilai terakhir yang dipakai (didokumentasikan).
- **Nominal 0 selalu menghapus baris**, termasuk bila `notes` diisi. Catatan pada nominal 0 tidak disimpan. Ini mengganti perilaku sekarang yang menyimpan baris 0 + catatan.
- **Nominal > 0** ditulis dengan upsert atomik:
  - `INSERT ... ON DUPLICATE KEY UPDATE amount, notes, deleted_at = NULL, updated_by, updated_at`.
  - Baris soft-deleted otomatis restore.
  - `created_by`/`created_at` hanya diisi saat insert; `uuid` hanya saat insert.
- Seluruh item diproses dalam **satu transaksi**. Error satu baris membatalkan seluruh perubahan.
- Respons lama dipertahankan: `message`, `saved`, `cleared`, `ignored`, `total`. `total` dihitung ulang untuk seluruh anggota periode.
- Tidak ada penulisan ke tabel lain.

### 4.6 Kunci payroll

- Status kunci dibaca dari `pay_records.status = 'locked'` untuk `pay_period_id` dan anggota periode; tidak ada tabel/kolom baru.
- Bila **salah satu** anggota terkunci, seluruh `save` ditolak 403 (perilaku sekarang).
- `index` mengembalikan `locked`/`locked_count`; frontend menonaktifkan input dan tombol Simpan serta menampilkan pesan.
- Membuka kunci tetap dilakukan di halaman Gaji Karyawan (M11); M5 tidak menulis `pay_records`.

### 4.7 Kontrak Payroll

- `internal/modules/kasbon/service.go` menyediakan `Service.AmountsForPeriod(periodID) map[int64]float64`.
- `payroll/util.go` mempertahankan fungsi `kasbonForPeriod` sebagai pembungkus tipis yang memanggil service; call site `gaji.go:154,903` tidak berubah.
- Perilaku payroll identik: semua baris aktif untuk periode, termasuk nominal 0, dipetakan per `employee_id`.
- Arah import: Payroll → Kasbon. Kasbon tidak mengimpor Payroll, sehingga tidak ada siklus.

---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Hak M5 | Hak modul lain |
|-------|---------|--------|----------------|
| `employee_kasbon` | Kasbon | CRUD | Read-only; Payroll membaca via service |
| `pay_periods` | Payroll (M11) | Read-only | Pemilik menulis |
| `pay_records` | Payroll (M11) | Read-only | Pemilik menulis |
| `employees`, `employee_period_members` | Employee (M3) | Read-only | Pemilik menulis |
| `work_bases` | Org (M2) | Read-only | Pemilik menulis |
| `users` | Org (M2) | Read-only (FK audit) | Pemilik menulis |

**Aturan `dbpolicy`:**

- Tambah `OwnerKasbon Owner = "kasbon"` pada `internal/platform/dbpolicy/policy.go`.
- Daftarkan `employee_kasbon` dengan `OwnerKasbon` + `ReadAll: true`.
- Tes memastikan:
  - Kasbon boleh menulis `employee_kasbon`.
  - Payroll/Employee/Org tidak boleh menulis `employee_kasbon`.
  - Kasbon tidak boleh menulis `employees`, `employee_period_members`, `pay_periods`, `pay_records`, `work_bases`.
  - Payroll boleh membaca `employee_kasbon`.

### 5.2 Penulis lintas modul

**Tidak ada.** Satu-satunya penulis `employee_kasbon` adalah modul Kasbon. M5 tidak menambah penulis baru.

### 5.3 Service kontrak Kasbon

File baru `internal/modules/kasbon/service.go`:

| Method | Dipakai oleh | Tujuan |
|--------|--------------|--------|
| `AmountsForPeriod(periodID)` | Payroll (M11) | peta `employee_id → amount` untuk satu periode |
| `AmountFor(employeeID, periodID)` | modul lain (opsional) | satu nilai + status ada/tidak |
| `SumForPeriod(periodID)` | dashboard/report (opsional) | total kasbon periode, bila nanti dibutuhkan |

**Aturan:**

- Service hanya membaca `employee_kasbon`; penulisan tetap di handler modul.
- Payroll memakai `AmountsForPeriod`; query langsung `employee_kasbon` di `payroll/util.go` dihapus.
- Pembaca lain yang sekarang memakai `pay_records.cashbon` tidak diubah.

### 5.4 Page settings

- Tambah `admin.kasbon` → `OwnerKasbon` di `internal/platform/pagesettings/registry.go`.
- Tes `TestDefaultRegistryOwnerOf` menambah kasus `admin.kasbon` (mis. `admin.kasbon.index`).
- Halaman Kasbon belum memakai page settings; pendaftaran ini menyiapkan kontrak platform dan menjaga konsistensi dengan `admin.schedule` M4.

---

## 6. RBAC M5

### 6.1 Katalog resource

Tambahan pada `internal/auth/catalog.go` (setelah 23 resource M1–M4):

| Resource | Label UI | Modul | V | C | U | D |
|----------|----------|-------|---|---|---|---|
| `kasbon` | Kasbon | kasbon | ✓ | ✓ | ✓ | — |

**Alasan V+C+U:**

- V: halaman daftar dan periode.
- C: `save` dapat membuat baris baru untuk karyawan yang belum punya kasbon.
- U: `save` mengubah/menghapus (nominal 0) baris.
- D tidak diekspos karena tidak ada route hapus tersendiri; `delete kasbon` lama dimask oleh `SanitizeScope`.

**Tes katalog:** `TestResourceCatalogCount` berubah dari 23 menjadi 24; tambah `TestM5ResourceCatalog` yang mengunci `kasbon` = V+C+U, module `kasbon`, label tidak kosong.

### 6.2 Pemetaan permission lama

| Permission lama | Pemetaan baru | Status |
|-----------------|---------------|--------|
| `view kasbon` | `kasbon` V | Dipakai route |
| `create kasbon` | `kasbon` C | Dipakai `save` (create) |
| `edit kasbon` | `kasbon` U | Dipakai `save` (update) |
| `delete kasbon` | `kasbon` D | Dimask katalog → efektif V |
| `approve kasbon` | — | **Retired** |
| `disburse kasbon` | — | **Retired** |
| `pay kasbon installments` | — | **Retired** |
| `push kasbon to payroll` | — | **Retired** |

**Perubahan kode:**

- Hapus tiga entri eksplisit `disburse kasbon`, `pay kasbon installments`, `push kasbon to payroll` dari `explicitScopes` (`internal/auth/scope.go:60-63`).
- Tambah empat permission proses ke `retiredPermissions` (`approve kasbon`, `disburse kasbon`, `pay kasbon installments`, `push kasbon to payroll`).
- Update `internal/auth/rbac_v2_test.go` yang sekarang mengharapkan ketiga permission eksplisit; ganti dengan asersi retired (`PermissionScopes` kosong, `IsRetiredPermission` true).

**Dampak role setelah migrasi:**

| Role | Efektif `kasbon` | Catatan |
|------|------------------|---------|
| `hrmanager` | V+C+U | Punya view/create/edit/delete; D dimask |
| `hr_ast` | V | |
| `manajemen` | V | |
| `superadmin` | V+C+U | Katalog penuh |
| `management` (English) | — | Tidak punya permission lama; grant V manual bila diperlukan |
| Role lain | — | Tidak ada akses sampai diberi lewat User Management |

Tidak ada user dengan grant langsung kasbon di `model_has_permissions`, sehingga retire empat permission proses tidak menghilangkan akses user.

### 6.3 Guard per route

| Route | Guard |
|-------|-------|
| `GET /api/v1/kasbon/periods` | `RequireView("kasbon")` |
| `GET /api/v1/kasbon` | `RequireView("kasbon")` |
| `POST /api/v1/kasbon/save` | `RequireAnyScope("kasbon", ScopeCreate, ScopeUpdate)` |

**Middleware group:**

- `d.Auth.RequireAuth`
- `auth.RequireManagementReadOnly`
- Tidak ada lagi `RequirePermission` di modul Kasbon.

**Route yang dihapus:** `GET /api/v1/kasbon/` (duplikat trailing slash).

### 6.4 Migrasi scope

1. Tambah resource `kasbon` ke `catalog.go`; update tes jumlah katalog.
2. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
   - Pastikan `unknown=0`.
   - `retired_permissions` memuat empat permission proses.
   - Resource `kasbon` muncul sebagai baris baru untuk role yang punya permission lama (`hrmanager`, `hr_ast`, `manajemen`).
3. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
4. Periksa `permission_scopes` resource `kasbon`:
   - `hrmanager` = V+C+U (D dimask).
   - `hr_ast` = V.
   - `manajemen` = V.
5. Uji login superadmin, HR, management, V-only, no-V.

**Catatan:** migrasi M3/M4/M5 bersifat kumulatif. Bila langkah M3/M4 belum dijalankan, `migrate-scopes` yang sama akan mengisi resource M3/M4/M5 sekaligus. Tidak ada perubahan skema.

### 6.5 Perilaku UI

| Kondisi | Perilaku |
|---------|----------|
| `V = false` | Menu dan route Kasbon tidak tampil; akses langsung diarahkan ke home |
| `V = true`, `C = false`, `U = false` | Halaman tampil; input nominal/catatan dan tombol Simpan **disabled** dengan tooltip |
| `C = true` atau `U = true` | Input dan Simpan aktif (selama payroll tidak terkunci) |
| Management | GET 200; `save` 403; tombol disabled |
| Payroll terkunci | Input dan Simpan disabled; banner "Payroll periode ini sudah dikunci" |
| Superadmin | V+C+U; dapat menyimpan |

---

## 7. Frontend dan Gap

### 7.1 Route dan resource

| Route | `meta.resource` | `meta.scope` | Catatan |
|-------|-----------------|--------------|---------|
| `/admin/kasbon` | `kasbon` | view (default) | Halaman fungsional |
| `/admin/kasbon/requests` | — | — | Redirect lama; hapus atau beri sunset |
| `/admin/kasbon/approvals` | — | — | Redirect lama; hapus atau beri sunset |
| `/admin/kasbon/repayments` | — | — | Redirect lama; hapus atau beri sunset |
| `/admin/kasbon/history` | — | — | Redirect lama; hapus atau beri sunset |

- Hapus entri `'kasbon.index': { permission: 'view kasbon' }` dari peta permission route (`router/index.js:389`); route memakai `meta.resource`.
- Guard router yang sudah ada (`router/index.js:533-547`) akan memakai `canView('kasbon')`.

### 7.2 Menu

- Sidebar Kasbon (`Sidebar.vue:73-80`) mengganti `permission: 'view kasbon'` menjadi `resource: 'kasbon'`.
- `canOpen` yang sudah ada memakai `canView('kasbon')`; tidak perlu logika baru.

### 7.3 Halaman Kasbon: scope dan kunci

- Ganti `canEdit = permission.can('edit kasbon')` menjadi:
  - `canEdit = permission.canProcess('kasbon') && !locked`.
- Tambah state `locked` dari respons `GET /api/v1/kasbon`:
  - `locked = Boolean(response.locked)`.
  - Disable input nominal/catatan dan tombol Simpan saat locked.
  - Tampilkan banner/notice di atas tabel: "Payroll periode ini sudah dikunci. Buka kunci di Gaji Karyawan untuk mengubah kasbon."
- `saveKasbon` berhenti lebih awal bila `locked` atau `!canEdit`.
- Tombol "Batalkan Perubahan" tetap tampil bila ada draft (tidak menulis server).
- Tidak ada perubahan layout/desain lain.

### 7.4 Tautan Gaji Karyawan

- `Payroll/GajiKaryawan/Index.vue:591` — tautan "Buka Kasbon" hanya dirender bila `permission.canView('kasbon')`.
- Tambah import `usePermissionStore` dan instance `permission`; tidak ada perubahan lain di halaman payroll.
- Bila user tidak punya akses Kasbon, teks "Diubah di halaman Kasbon..." tetap tampil sebagai informasi, tetapi tautan tidak ada.

### 7.5 Matriks User Management

- `RolePermissionsTab.vue:180-196` — tambah grup:
  ```js
  { key: 'kasbon', label: 'Kasbon', resources: ['kasbon'] },
  ```
- Resource `kasbon` tampil dengan checkbox V/C/U aktif dan D disabled (sesuai `allow_delete=false` dari API).
- Superadmin dapat memberi V/C/U per role dan override per user.

### 7.6 Redirect lama dan script

- **Opsi yang diusulkan (D5):** hapus 4 redirect lama karena tidak ada menu/tautan yang memakainya dan halaman sumbernya tidak pernah ada di aplikasi Go.
  - Hapus `router/index.js:219-223`.
  - Hapus 4 path dari `scripts/pages.json:35-39`.
  - Jalankan ulang page sweep untuk memastikan tidak ada 404.
- **Alternatif:** pertahankan redirect dengan komentar tanggal sunset (mis. 31 Januari 2027) dan catat di §8. Bila dipilih, `scripts/pages.json` tidak berubah.
- `scripts/api-paths.json` tidak perlu diubah (hanya 3 endpoint aktif).

---

## 8. Dead Code / Dead Route M5

| ID | Temuan | Bukti | Tindakan | Risiko |
|----|--------|-------|----------|--------|
| M5-C1 | `GET /api/v1/kasbon/` duplikat | `module.go:65` | Hapus route; route test 3 route | Rendah |
| M5-C2 | 4 redirect frontend lama | `router/index.js:219-223`; `pages.json:35-39` | Hapus (usul) atau sunset | Rendah |
| M5-C3 | 4 permission proses tanpa route | DB 98–101; `scope.go:60-63` | Retire; update tes | Rendah–sedang (akses role) |
| M5-C4 | Payroll query langsung | `payroll/util.go:889-901` | Service Kasbon | Sedang (regresi payroll) |
| M5-C5 | Tidak ada route test | package Kasbon | Tambah `module_route_test.go` | Rendah |
| M5-C6 | `employee_kasbon` tanpa owner/page key | `dbpolicy`; `pagesettings` | Tambah `OwnerKasbon`, rule, `admin.kasbon` | Rendah |
| M5-C7 | Work base tidak dicek aktif saat tulis | `module.go:95,203` | Validasi `is_active=1` | Rendah |
| M5-C8 | Gate membership duplikat | `module.go:130,351-360` | `domain.PeriodMembers` | Rendah |
| M5-C9 | `index` tanpa status locked | `module.go:180-191` | Tambah `locked`; UI disable | Rendah |
| M5-C10 | INSERT buta pada `save` | `module.go:313-320` | Upsert atomik | Sedang (konkurensi) |
| M5-C11 | Nominal 0 + catatan menyimpan baris | `module.go:298` | 0 selalu clear | Rendah |
| M5-C12 | Frontend permission lama | `Index.vue:53`; `Sidebar.vue:79`; `router/index.js:389` | Resource/scope | Rendah |
| M5-C13 | Tautan Gaji Karyawan tanpa guard | `GajiKaryawan/Index.vue:591` | `canView('kasbon')` | Rendah |
| M5-C14 | Grup matriks Kasbon tidak ada | `RolePermissionsTab.vue:180-196` | Tambah grup | Rendah |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, konfirmasi tidak ada klien mobile/desktop, tambah route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 9. Paket Kerja M5

| ID | Pekerjaan | Output | Acceptance |
|----|-----------|--------|------------|
| M5-01 | Baseline & verifikasi inventaris | `docs/inventaris-m5-kasbon.md`: route, tabel, permission, pemakai lintas modul, kandidat dead/gap | Semua route punya resource/guard; tabel punya pemilik; kandidat terverifikasi |
| M5-02 | RBAC catalog, guard, migrasi | Resource `kasbon` V+C+U; 4 permission retired; guard V/C/U/D + management RO; update tes; `migrate-scopes` dry-run/apply | V-only GET 200/mutasi 403; no-V 403; management GET 200/mutasi 403; dry-run 0 unknown |
| M5-03 | Ownership, service, page key | `OwnerKasbon`; rule `employee_kasbon`; `admin.kasbon`; `kasbon.Service.AmountsForPeriod`; payroll memakai service | Tes dbpolicy/pagesettings lulus; tidak ada query langsung `employee_kasbon` di payroll |
| M5-04 | Aturan backend & integritas | Work base aktif; `domain.PeriodMembers`; upsert; validasi nominal/catatan; `locked` di respons; nominal 0 clear; hapus route trailing slash | Simpan/ubah/hapus/restore lulus; non-member ignored; locked 403; tidak ada duplikat |
| M5-05 | Frontend RBAC & UX | `meta.resource`; sidebar resource; `canProcess`; status locked; tautan Gaji Karyawan; grup matriks; redirect/pages.json | Build lulus; V-only disabled; no-V menu hilang; locked banner; link tersembunyi |
| M5-06 | Cleanup & dokumentasi | Hapus route/permission/route map mati; update inventaris + hasil; catat sunset bila ada | Tidak ada dead route/permission dalam lingkup; docs diperbarui |
| M5-07 | Tes & gate G-M5 | Unit, route, dbpolicy, pagesettings, regresi, checklist gate | `go test`, `go vet`, `gofmt`, `npm run build`, permission test lulus; route matrix 100% |

### 9.1 Urutan dan dependency

```
M5-01 (selesai — baseline)
  ├── M5-02 RBAC ───────────────┐
  ├── M5-03 Ownership/service ──┤
  │        └── M5-04 Backend rules
  └─────────────────────────────┤
                                M5-05 Frontend
                                  └── M5-06 Cleanup/Docs
                                        └── M5-07 Tests/Gate
```

- M5-02 dan M5-03 boleh paralel setelah M5-01.
- M5-04 bergantung pada M5-02 (guard) dan M5-03 (service/ownership).
- M5-05 baru mengaktifkan resource frontend setelah katalog dan migrasi scope siap.
- M5-06 terakhir setelah route stabil.
- M5-07 setelah semua paket selesai.

---

## 10. Migrasi dan Skrip

### 10.1 Skema dan integritas

**Tidak ada perubahan skema.** Unique key `employee_kasbon_period_unique` dan index pendukung sudah ada. Skrip baru bersifat **read-only**:

`scripts/2026-12-05-m5-kasbon-integrity.sql`:

1. **Duplikat** `(employee_id, pay_period_id)` — harus kosong; membuktikan unique key.
2. **Orphan membership:** baris kasbon aktif yang karyawannya tidak ada di `employee_period_members` untuk periode tersebut.
3. **Nominal negatif** pada baris aktif.
4. **`uuid` NULL** pada baris aktif.
5. **Karyawan/periode soft-deleted** yang masih punya baris kasbon aktif (FK cascade tidak berlaku untuk soft-delete).
6. **Informasi multi-work-base:** karyawan yang punya lebih dari satu membership work base pada periode yang sama (menjelaskan perilaku satu baris per karyawan/periode).

Tidak ada `ALTER TABLE`, `DELETE`, atau `DROP`. Bila laporan menemukan orphan, pembersihan dilakukan manual setelah persetujuan; M5 tidak menghapus data otomatis.

### 10.2 Migrasi scope

1. Tambah resource `kasbon` di `catalog.go`; update `TestResourceCatalogCount` 23 → 24.
2. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
3. Periksa:
   - `unknown_permissions=0`.
   - `retired_permissions` memuat 4 permission proses kasbon.
   - Resource `kasbon` muncul di laporan baris baru.
4. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
5. Verifikasi `permission_scopes`:
   - `hrmanager` V+C+U.
   - `hr_ast` V.
   - `manajemen` V.
   - Baris manual yang sudah ada tidak tertimpa.
6. Uji role: superadmin, HR, management, V-only, no-V.

**Catatan:** bila langkah migrasi M3/M4 belum dijalankan, jalankan sekali untuk M2–M5 secara kumulatif. `-preserve-existing` menjaga pengaturan manual.

### 10.3 Urutan operasional

1. Backup DB.
2. Jalankan skrip integritas M3/M4 yang masih tertunda (bila belum) dan `scripts/2026-12-05-m5-kasbon-integrity.sql`; periksa laporan.
3. Bangun binary baru, lalu jalankan `migrate-scopes -dry-run -report -preserve-existing` → `-apply -preserve-existing` **sebelum** binary baru melayani trafik.
4. Deploy/start backend + frontend M5.
5. Uji login superadmin, HR (`hrmanager`), `hr_ast`, `manajemen`, `management`, V-only, no-V.
6. Buka Kasbon: pilih periode/work base, cari karyawan, simpan nominal, ubah, nolkan.
7. Uji payroll terkunci: kunci periode di Gaji Karyawan → halaman Kasbon menampilkan banner dan menolak simpan; buka kunci → simpan berhasil.
8. Uji payroll membaca nominal yang sama setelah perubahan kasbon.
9. Verifikasi gate M5 penuh tetap digabung ke G-CORE.

**Peringatan urutan:** RBAC baru **tanpa fallback**. Bila binary baru sudah melayani trafik sebelum `migrate-scopes -apply`, role tanpa baris `kasbon` (semua non-superadmin) akan mendapat 403 dan menu Kasbon hilang sampai migrasi dijalankan. Jalankan migrasi lebih dulu, atau minta superadmin memberi V/C/U manual lewat User Management sebelum cutover.

### 10.4 Rollback

| Skenario | Tindakan |
|----------|----------|
| Scope `kasbon` salah | Perbaiki lewat User Management atau restore `permission_scopes` dari backup; superadmin bypass |
| Migrasi menimpa baris manual | `-preserve-existing` mencegah; restore dari backup |
| Service payroll bermasalah | Kembalikan sementara `kasbonForPeriod` ke query langsung, catat sunset; data tidak berubah |
| Guard baru memblokir role sah | Beri scope V/C/U lewat User Management; tidak perlu rollback kode |
| Route redirect dihapus memutus bookmark | Kembalikan redirect satu baris; catat sunset |
| Upsert bermasalah | Rollback kode handler; unique key dan data tidak berubah |

---

## 11. Rencana Tes

### 11.1 Unit

- `auth.PermissionScopes`: `view/create/edit/delete kasbon`; empat permission proses = retired.
- `auth.IsRetiredPermission`: empat permission proses kasbon.
- `SanitizeScope("kasbon", ScopeAll)` = V+C+U; `ScopeDelete` saja = 0.
- `ApplyScopePolicy`: management V-only, superadmin katalog, user override.
- Katalog: jumlah 24, `kasbon` V+C+U, module `kasbon`.
- Route test: 3 route terdaftar; `GET /api/v1/kasbon/` tidak terdaftar.
- Helper murni: `round2`, `saveMessage`, `floatOf`/`asInt64`, validasi nominal (bila diekstrak).
- `dbpolicy`: `employee_kasbon` owner Kasbon; batas baca/tulis.
- `pagesettings`: `admin.kasbon` owner Kasbon.

### 11.2 Matriks route × role

| Resource | V-only GET | V-only POST | C-only POST | U-only POST | Tanpa V | Management | Superadmin |
|----------|------------|-------------|-------------|-------------|---------|------------|------------|
| `kasbon` | 200 | 403 | 200 | 200 | 403 | GET 200; POST 403 | 200 |

- C-only/U-only adalah skenario teoretis; diuji lewat `RequireAnyScope` di unit middleware.
- `GET /api/v1/kasbon/periods` dan `GET /api/v1/kasbon` memakai V.
- `POST /api/v1/kasbon/save` memakai C atau U.

### 11.3 Integrasi (manual/DB, opsional `HRIS_M5_IT=1`)

- Daftar: anggota periode/work base tampil; non-member tidak tampil; search/pagination/summary benar.
- Simpan: insert baru; update baris; nominal 0 soft-delete; simpan lagi > 0 restore baris yang sama.
- Validasi: nominal negatif 422; nominal melebihi batas 422; catatan > 500 422; `items` kosong 422.
- Non-member pada payload: `ignored` bertambah, baris lain tetap tersimpan.
- Work base nonaktif: `save` 422; `index` tetap bisa membaca histori.
- Payroll terkunci: `index.locked=true`; `save` 403; buka kunci → simpan 200.
- Upsert: dua request bersamaan tidak membuat duplikat; unique key menolak.
- Service: `AmountsForPeriod` menghasilkan peta yang sama dengan query lama untuk periode uji.
- RBAC: V-only, no-V, management, superadmin pada kedua endpoint.
- Table guard: Kasbon tidak menulis tabel Employee/Payroll/Org; Payroll tidak menulis `employee_kasbon`.

### 11.4 Frontend

- `npm run build` lulus.
- `node --test src/utils/permissionScopes.test.js` lulus.
- V-only: halaman tampil, input dan Simpan disabled, tooltip tersedia.
- No-V: menu Kasbon hilang; akses langsung diarahkan ke home.
- Management: halaman tampil, input/Simpan disabled; API 403.
- Payroll terkunci: banner tampil; input/Simpan disabled.
- Tautan "Buka Kasbon" di Gaji Karyawan hanya tampil bila `canView('kasbon')`.
- Matriks User Management menampilkan grup Kasbon dengan V/C/U aktif dan D disabled.
- Redirect lama: dihapus (atau tetap berfungsi bila opsi sunset dipilih).
- Page sweep tidak menemukan 404 baru setelah `scripts/pages.json` diperbarui.

### 11.5 Regresi

```bash
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

- Tes Payroll yang memakai `kasbonForPeriod` tetap lulus.
- Smoke test Core lama tetap lulus.
- `cmd/routedump` dibandingkan dengan matriks route M5.
- Tidak ada query `employee_kasbon` langsung di luar modul Kasbon (grep).

---

## 12. Risiko dan Mitigasi

| Risiko | Mitigasi |
|--------|----------|
| Retire permission proses menghilangkan akses role | Verifikasi role grant: `hrmanager` tetap punya `view/create/edit`; tidak ada grant user langsung; dry-run sebelum apply |
| Rollback akses role tidak langsung terlihat | Backup `permission_scopes`; superadmin bypass; perbaikan lewat User Management |
| Service payroll mengubah angka | Service mengembalikan query yang sama (`pay_period_id`, `deleted_at IS NULL`); bandingkan peta lama vs baru pada periode uji |
| Upsert restore baris salah | Unique key `(employee_id, pay_period_id)`; tes insert/update/clear/restore; transaksi |
| Nominal 0 + catatan berubah perilaku | Keputusan D7; pesan UI "nol berarti tidak punya kasbon"; tes eksplisit |
| Work base nonaktif diblokir saat tulis | Frontend hanya menampilkan work base aktif; pesan 422 jelas; baca histori tetap boleh |
| `locked` membaca `pay_records` | Read-only; tidak menulis; query memakai index periode |
| Redirect dihapus memutus bookmark | Keputusan D5; alternatif sunset; `pages.json` diperbarui |
| Role `management` tidak melihat menu | Grant V manual lewat User Management; catat di operasional |
| Scope creep ke Payroll/Attendance | Non-goal §2.2; M5 hanya kontrak baca dan perbaikan Kasbon |
| `migrate-scopes` menimpa pengaturan manual | `-preserve-existing` default; dry-run; backup |

---

## 13. Definition of Done M5 (G-M5)

**Catatan 5 Desember 2026:** verifikasi gate M5 ditunda dan digabung ke G-CORE. Checklist ini menjadi verifikasi akhir Core, bukan blocker untuk lanjut M6.

- `go build ./...`, `go test ./...`, `go vet ./...`, `gofmt` bersih.
- Route matrix M5 100% terisi: 3 route, resource, V/C/U/D, status.
- V-only: GET 200; POST 403.
- Tanpa V: semua endpoint Kasbon 403.
- Management: GET 200; POST 403.
- C-only atau U-only: POST 200 (sesuai `RequireAnyScope`).
- `employee_kasbon` terdaftar `OwnerKasbon` + `ReadAll`; tidak ada penulisan dari modul lain; Kasbon tidak menulis tabel Employee/Payroll/Org.
- Payroll membaca kasbon lewat `kasbon.Service`; tidak ada query langsung `employee_kasbon` di luar modul.
- Work base dan Karyawan Periode ditegakkan; non-member tidak ditulis; work base nonaktif ditolak saat simpan.
- Upsert atomik; baris soft-deleted restore; tidak ada duplikat; validasi nominal/catatan.
- `index` mengembalikan `locked`; UI menonaktifkan input/tombol saat terkunci.
- Frontend memakai `resource`/`scope`; menu, route, tombol, tautan Gaji Karyawan, dan matriks User Management sesuai.
- Route trailing slash dan redirect lama (atau sunset terdokumentasi) beres; route test mengunci jumlah route.
- Tidak ada dead code/dead route/dead permission dalam lingkup M5; pengecualian punya catatan sunset.
- Dokumentasi M5 diperbarui (`inventaris`, `rencana` §15, catatan operasional).

---

## 14. Keputusan yang Diminta

| # | Keputusan | Usulan | Dampak bila disetujui |
|---|-----------|--------|-----------------------|
| D1 | Bentuk scope resource `kasbon` | V+C+U; `save` dijaga `RequireAnyScope(C,U)`; D tidak diekspos | Matriks User Management menambah 1 baris; `create kasbon` tetap bermakna |
| D2 | Permission proses lama | Retire `approve kasbon`, `disburse kasbon`, `pay kasbon installments`, `push kasbon to payroll`; pertahankan `view/create/edit/delete` | Laporan migrasi memisahkan 4 retired; role yang ada tidak kehilangan akses halaman |
| D3 | Model satu baris per karyawan/periode | Tidak menambah `work_base_id`; work base hanya lensa daftar/gate; unique key dipertahankan | Tidak ada perubahan skema; payroll memotong sekali; perilaku multi-base didokumentasikan |
| D4 | Kontrak Payroll | `payroll/util.go` memakai `kasbon.Service.AmountsForPeriod` | Payroll tidak query langsung; perilaku angka tetap |
| D5 | Dead route/redirect | Hapus `GET /api/v1/kasbon/` dan 4 redirect frontend lama; update `scripts/pages.json` | Bookmark lama `requests`, `approvals`, `repayments`, dan `history` di bawah `/admin/kasbon` tidak berfungsi |
| D6 | Status kunci payroll | `index` mengembalikan `locked`/`locked_count`; UI disable + banner; `save` tetap 403 | Respons API bertambah field; UI lebih jelas |
| D7 | Nominal 0 + catatan | Nominal 0 selalu menghapus baris; catatan tidak disimpan | Perilaku edge berubah; pesan UI konsisten "nol = tidak punya kasbon" |
| D8 | Ownership & page key | Tambah `OwnerKasbon`; daftarkan `employee_kasbon` + `admin.kasbon` | Kontrak dbpolicy/pagesettings bertambah; tes diperbarui |
| D9 | Gate M5 | Verifikasi G-M5 digabung ke G-CORE, seperti M2–M4 | Implementasi M5 selesai dan di-commit tanpa menunggu verifikasi gate penuh |

**Catatan:** bila user tidak berkeberatan, usulan D1–D9 dipakai sebagai keputusan final di §15 dan eksekusi dimulai. Jika ada keberatan, diskusikan dulu; jangan mengubah kode sebelum keputusan dicatat.

---

## 15. Keputusan Final (6 Desember 2026)

User menyetujui D1–D9 pada 6 Desember 2026. Keputusan final:

| # | Keputusan | Status |
|---|-----------|--------|
| D1 | Resource `kasbon` V+C+U; `save` dijaga `RequireAnyScope(C,U)`; D tidak diekspos | Disetujui & dieksekusi |
| D2 | Retire `approve kasbon`, `disburse kasbon`, `pay kasbon installments`, `push kasbon to payroll`; `view/create/edit/delete` tetap dipetakan | Disetujui & dieksekusi |
| D3 | Satu baris per karyawan/periode; tidak menambah `work_base_id`; unique key dipertahankan | Disetujui & dieksekusi |
| D4 | Payroll memakai `kasbon.Service.AmountsForPeriod` | Disetujui & dieksekusi |
| D5 | Hapus `GET /api/v1/kasbon/` dan 4 redirect frontend lama; update `scripts/pages.json` | Disetujui & dieksekusi |
| D6 | `index` mengembalikan `locked`/`locked_count`; UI disable + banner; `save` tetap 403 | Disetujui & dieksekusi |
| D7 | Nominal 0 selalu menghapus baris; catatan tidak disimpan | Disetujui & dieksekusi |
| D8 | Tambah `OwnerKasbon`; daftarkan `employee_kasbon` dan `admin.kasbon` | Disetujui & dieksekusi |
| D9 | Verifikasi G-M5 digabung ke G-CORE | Disetujui & dieksekusi |

---

## 16. Hasil Implementasi M5

**Branch:** `m5-kasbon` (dibuat dari `master` cc1cb09, 6 Desember 2026).

### 16.1 RBAC dan route

- `internal/auth/catalog.go` — resource `kasbon` (V+C+U, tanpa D); jumlah katalog menjadi 24.
- `internal/auth/scope.go` — empat permission proses kasbon masuk `retiredPermissions`; entri eksplisit `disburse`/`installments`/`push` dihapus.
- `internal/auth/rbac_v2_test.go` — jumlah katalog 24; kasus permission proses lama dihapus dari pemetaan aktif.
- `internal/auth/m5_scopes_test.go` — katalog, pemetaan `view/create/edit/delete`, retired, dan sanitasi D.
- `internal/modules/kasbon/module.go` — group memakai `RequireManagementReadOnly`; GET memakai `RequireView("kasbon")`; `save` memakai `RequireAnyScope("kasbon", Create, Update)`; route trailing slash dihapus.
- `internal/modules/kasbon/module_route_test.go` — mengunci 3 route dan memastikan `/api/v1/kasbon/` tidak terdaftar.

### 16.2 Kepemilikan, service, dan page key

- `internal/platform/dbpolicy/policy.go` — `OwnerKasbon`; `employee_kasbon` terdaftar `OwnerKasbon` + `ReadAll: true`.
- `internal/platform/dbpolicy/policy_test.go` — tes tulis/baca `employee_kasbon` dan larangan tulis ke tabel Employee/Payroll/Org.
- `internal/platform/pagesettings/registry.go` — page key `admin.kasbon` → `OwnerKasbon`; tes ditambahkan.
- `internal/modules/kasbon/service.go` — `Service.AmountsForPeriod` mengembalikan `(map, error)` + helper `amountMap`; error DB tidak lagi dianggap "tanpa kasbon".
- `internal/modules/payroll/util.go` — `kasbonForPeriod` menjadi pembungkus `kasbon.NewService(db).AmountsForPeriod`; tidak ada query langsung `employee_kasbon` dari Payroll.

### 16.3 Aturan backend

- `internal/modules/kasbon/module.go` — gate `domain.PeriodMembers` + filter karyawan non-deleted; work base wajib dan `is_active = 1` untuk `save`.
- `save` memakai upsert `ON DUPLICATE KEY UPDATE` (restore soft-deleted), nominal 0 selalu menghapus baris, catatan pada nominal 0 tidak disimpan, dan seluruh item dalam satu transaksi.
- `index` mengembalikan `locked` dan `locked_count`; `save` tetap menolak 403 bila payroll terkunci.
- `internal/modules/kasbon/validate.go` — `normalizeAmount` (negatif, non-angka, NaN/Inf, batas atas, pembulatan 2 desimal) dan `normalizeNotes` (trim, maksimal 500).
- `internal/modules/kasbon/service_test.go`, `module_test.go`, `validate_test.go`, dan `kasbon_integration_test.go` — tes helper, service (termasuk error koneksi DB), parsing item (member/non-member, amount wajib), serta alur save/index/clear/restore/locked/inactive (integration digerbangi `HRIS_M5_IT=1`).

### 16.4 Frontend

- `web/src/router/index.js` — route `/admin/kasbon` memakai `meta.resource = 'kasbon'`; 4 redirect lama dihapus; entri peta permission `kasbon.index` dihapus.
- `web/src/Layouts/Admin/Sidebar.vue` — item Kasbon memakai `resource: 'kasbon'`.
- `web/src/Pages/Admin/Kasbon/Index.vue` — `canProcess('kasbon')`, status `locked` dari API, banner payroll terkunci, input/tombol disabled dengan tooltip; tombol Simpan tetap dirender untuk V-only (disabled), bukan disembunyikan.
- `web/src/Pages/Admin/Payroll/GajiKaryawan/Index.vue` — tautan "Buka Kasbon" hanya tampil bila `canView('kasbon')`.
- `web/src/Pages/Admin/Organization/Admins/Partials/RolePermissionsTab.vue` — grup "Kasbon" di matriks User Management.
- `scripts/pages.json` — 4 path redirect Kasbon dihapus; page sweep tidak lagi menargetkan route mati.

### 16.5 Pembersihan

- Route `GET /api/v1/kasbon/` dihapus.
- Empat redirect frontend lama dihapus.
- Empat permission proses di-retire; tidak ada lagi pemetaan ke resource `kasbon`.
- `requirePermission` lama di modul Kasbon sudah tidak ada.
- `floatOf`/`keysOf` dan parameter `withTrashed` di `recordsFor` dihapus.
- `scripts/2026-12-05-m5-kasbon-integrity.sql` dibuat sebagai laporan read-only; dijalankan pada salinan DB lokal dan tidak menemukan temuan.
- Tidak ada perubahan skema `employee_kasbon`.

### 16.6 Verifikasi yang sudah dijalankan

- `go build ./...` — lulus.
- `go test ./...` — lulus (termasuk tes error `AmountsForPeriod`, parsing item, dan helper baru).
- `go vet ./...` — lulus.
- `gofmt` pada file yang diubah — bersih.
- `npm run build` di `web/` — lulus.
- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- `HRIS_M5_IT=1 go test ./internal/modules/kasbon -run TestKasbonSave -v` — `TestKasbonSaveIndexIntegration` lulus; tes locked/inactive **skip** karena salinan DB tidak punya fixture terkunci/work base nonaktif.
- `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` — `unknown_permissions=0`; `retired_permissions=5` (4 kasbon + `manage employee reserves`); `role:kasbon (3)` untuk `hrmanager`, `hr_ast`, `manajemen`; `new_scope_rows=56`, `existing_rows=43`; tidak ada baris ditulis.
- `mysql hris_go < scripts/2026-12-05-m5-kasbon-integrity.sql` — tidak ada baris temuan.
- Grep verifikasi: tidak ada `view/edit kasbon` di frontend/script, tidak ada query `employee_kasbon` di luar modul Kasbon (kecuali rule `dbpolicy`), tidak ada redirect lama.

### 16.7 Langkah operasional yang belum dijalankan (butuh DB)

1. Backup DB.
2. Jalankan skrip integritas M3/M4 yang masih tertunda (bila belum).
3. Jalankan `scripts/2026-12-05-m5-kasbon-integrity.sql` pada DB target.
4. Jalankan `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`; pastikan `unknown=0` dan empat permission proses muncul sebagai retired.
5. Jalankan `go run ./cmd/migrate-scopes -apply -preserve-existing` **sebelum** binary baru melayani trafik (RBAC tanpa fallback).
6. Uji login superadmin, `hrmanager`, `hr_ast`, `manajemen`, `management`, V-only, no-V; buka Kasbon dan simpan nominal.
7. Uji payroll terkunci: kunci periode di Gaji Karyawan → banner Kasbon tampil dan simpan 403; buka kunci → simpan 200.
8. Uji payroll membaca nominal yang sama setelah perubahan kasbon.
9. Verifikasi gate M5 penuh tetap digabung ke G-CORE.

**Catatan:** M5 tidak menyentuh engine/tabel/route Supervisor, tidak mengubah definisi karyawan aktif (SCH-01), tidak menambah DSN/pool kedua, dan tidak mengubah skema `employee_kasbon`.

### 16.8 Temuan review independen dan perbaikan

| ID | Temuan | Tindakan |
|----|--------|----------|
| I-1 | Integration test bisa menghapus baris kasbon nyata karena `DELETE` per karyawan/periode | Fixture kini mensyaratkan pasangan belum punya baris kasbon; cleanup hanya menghapus `id` yang dibuat test (fallback ke pasangan hanya karena fixture dijamin kosong) |
| I-2 | Urutan deploy sebelum migrasi membuat non-superadmin 403 | Urutan operasional diubah: `migrate-scopes -apply` **sebelum** binary baru melayani trafik; ditambah peringatan tanpa fallback |
| I-3 | `AmountsForPeriod` menelan error DB sehingga payroll bisa jalan tanpa potongan | Signature menjadi `(map, error)`; Payroll mempropagasi error ke respons 500; tes koneksi tertutup ditambahkan |
| I-4 | Jalur tulis baca hanya tertutup tes integrasi bergerbang | `parseKasbonItems` diekstrak dan diuji tanpa DB; tes `saveMessage`/`round2` ditambahkan; tes integrasi tetap ada |
| I-5 | `amount` yang tidak dikirim dianggap 0 dan menghapus baris | `parseKasbonItems` mewajibkan `amount` ada; tes missing-amount ditambahkan |

**Minor yang ditunda (dicatat, tidak diperbaiki di M5):**

- M-1: `domain.PeriodMembers` belum `DISTINCT`; duplikasi membership hanya mungkin bila unique key M3 tidak dipasang (di DB lokal sudah ada).
- M-2: cek lock di luar transaksi (TOCTOU) dengan penguncian payroll.
- M-3: `page` hanya dibatasi bawah; offset sangat besar dapat overflow.
- M-4: beberapa error DB lain di `index`/`memberIDs`/`recordsFor` masih diabaikan mengikuti kode lama.
- M-5: `uuid()` mengabaikan error `crypto/rand`.
- M-6: `employee_kasbon` memakai `ReadAll: true`; dbpolicy belum ditegakkan di jalur query.
