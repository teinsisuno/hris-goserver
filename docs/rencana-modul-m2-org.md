# Rencana Teknis M2 — Org

**Tanggal:** 4 Desember 2026
**Induk:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A
**Status:** revisi 3 — **dieksekusi 4 Des 2026**; lihat §15 untuk hasil dan langkah operasional yang tersisa.
**Prasyarat:** M1 Data Master selesai (`docs/rencana-modul-m1-data-master.md`); fondasi scope/guard M1 sudah ada. Fase 1 penuh (engine context, runtime table guard, dashboard switch backend) belum dikerjakan.
**Prinsip:** Core sudah ada; M2 adalah perbaikan, konsolidasi, penegakan aturan, dan pembersihan — bukan pembangunan dari nol.
**Model organisasi (koreksi pemilik produk, 4 Des 2026):**

- **Satu instance = satu cabang = satu kebijakan.** Tidak ada `BRANCH_ID`, tidak ada `branch_id` pada work base, dan tidak ada fallback pemilihan cabang.
- **`companies` dan `branches` hanya tempat profil perusahaan/cabang**, bukan penentu filter atau otorisasi.
- **Work base adalah lokasi kerja di bawah cabang** dan berfungsi sebagai buku pengelolaan karyawan. Satu cabang boleh punya banyak work base; kebijakan tetap milik cabang, bukan work base.
- **Tidak ada fallback pada RBAC.** `User.Scopes` hanya berasal dari `permission_scopes`; tidak pernah diturunkan dari permission string lama. `User.Permissions` tetap dimuat sementara untuk guard modul M3–M12 yang belum dimigrasikan, dan akan dihapus setelah modul terakhir pindah ke scope. Ini bukan fallback scope, melainkan modul yang belum dikerjakan.
- **Pengaturan per user adalah yang primer.** Role adalah **template default** hasil seeder/migrasi aplikasi lama. Jika user punya pengaturan khusus, pengaturan user yang dipakai; jika tidak ada, user mengikuti default role. Superadmin memegang kontrol penuh atas keduanya.

---

## 1. Tujuan M2

1. Menetapkan **kepemilikan tabel Org**: `companies`, `branches`, `work_bases`, `work_base_points`, `departments`, `positions`, serta tabel admin (`users`, `roles`, `permissions`, pivot Spatie, dan `permission_scopes`).
2. Menerapkan **RBAC V/C/U/D** pada resource Org, admin, dan dashboard.
3. Menyediakan **User Management**: superadmin mengelola user, role, permission, dan **hak akses per user** — termasuk akses dashboard dan tombol pindah dashboard.
4. Menegakkan **management view-only** pada route Org/admin di M2.
5. Memindahkan **Departemen dan Jabatan** ke menu Perusahaan/Org.
6. Menutup **celah otorisasi** dan **bug integritas** organisasi (siklus departemen, path turunan, hapus yang aman, proteksi superadmin).
7. Menyediakan **kontrak service Org**; modul lain tidak menulis tabel Org secara langsung.
8. Menghapus **dead route/dead code** M2 dan mencatat setiap pengecualian.
9. Menyiapkan Org sebagai **sumber data M3 Employee** dan acuan work base untuk modul berikutnya.

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Isi |
|------|-----|
| Profil perusahaan/cabang | Profil tunggal per instance; logo, TTD PIC; `branches[]` mati dibersihkan |
| Work base | `work_bases`, `work_base_points`, kode `BASE-NN`, status aktif, titik lokasi; **tanpa branch_id** |
| Departments | CRUD, hierarki parent/child, `path`/`level`, manajer, cost center; pindah menu ke Perusahaan |
| Positions | CRUD, relasi department, atasan jabatan, salary grade, incumbent; pindah menu ke Perusahaan |
| User Management | User, role, permission catalog, assign role, **matriks per role dan per user** |
| Dashboard access | Resource `admin.dashboard`, `supervisor.dashboard`, `dashboard.switch`; dikelola superadmin |
| RBAC | Scope engine `permission_scopes` tanpa fallback; guard V/C/U/D; management view-only |
| Service contract | Service Org untuk pembaca/penulis lintas modul |
| Integritas | Anti-siklus departemen/jabatan; recalculation path; guard hapus; proteksi superadmin |
| Cleanup | Dead route/handler/komponen/payload Org; pemindahan menu |

### 2.2 Out of scope

| Area | Pemilik / jadwal |
|------|------------------|
| `BRANCH_ID`, `work_bases.branch_id`, filter/validasi cabang | **Tidak dikerjakan** — model satu instance = satu cabang |
| Pemetaan user → work_base (`user_work_bases`, Q-09) | Fase 1 WP-08 |
| Engine context, runtime table guard, router split, backend dashboard isolation | Fase 1 WP-01..WP-11 |
| Employee, kontrak, gaji, mutasi, terminasi | M3 Employee |
| Definisi karyawan aktif | SCH-01 (D-5) |
| Supervisor tables/API | Setelah G-CORE |
| Salary grades | M1 Data Master |
| Tab Settings milik modul lain | Modul pemiliknya |
| Rename URL halaman/API Org | Tidak dilakukan, kecuali route User Management (dengan redirect) |
| Multi-cabang dalam satu instance | Tidak didukung |

**Catatan Admin/Role UI:** sesuai §10A.6, Admin/role UI RBAC dipilih masuk **M2**, bukan Fase 1. Fase 1 nanti hanya memperluas resource/guard ke modul lain dan memasang middleware global; tidak membangun UI matriks lagi.

---

## 3. Inventaris Backend M2

### 3.1 Route Org

Sumber: `internal/modules/org/module.go:17-71`.

| # | Method | Path | Permission lama | Handler | Status |
|---|--------|------|-----------------|---------|--------|
| 1 | GET | `/api/organization/work-bases/options` | `view work bases` | `workBasesOptions` | Aktif — dipakai form karyawan/mutasi |
| 2 | GET | `/api/organization/work-bases` | `view work bases` | `workBasesIndex` | Aktif |
| 3 | POST | `/api/organization/work-bases` | `manage work bases` | `workBasesStore` | Aktif |
| 4 | PUT | `/api/organization/work-bases/{id}` | `manage work bases` | `workBasesUpdate` | Aktif |
| 5 | DELETE | `/api/organization/work-bases/{id}` | `manage work bases` | `workBasesDestroy` | **Kandidat dead** — selalu 422; tidak dipanggil frontend |
| 6 | GET | `/api/organization/work-bases/{id}/points` | `view work bases` | `workBasePointsIndex` | **Kandidat dead** — list work base sudah membawa points |
| 7 | POST | `/api/organization/work-bases/{id}/points` | `manage work bases` | `workBasePointsStore` | Aktif |
| 8 | PUT | `/api/organization/work-bases/{id}/points/{point_id}` | `manage work bases` | `workBasePointsUpdate` | Aktif |
| 9 | DELETE | `/api/organization/work-bases/{id}/points/{point_id}` | `manage work bases` | `workBasePointsDestroy` | Aktif |
| 10 | GET | `/api/organization/departments/options` | `view departments` | `departmentsOptions` | Aktif — banyak form |
| 11 | GET | `/api/organization/departments` | `view departments` | `departmentsIndex` | Aktif |
| 12 | POST | `/api/organization/departments` | `create departments` | `departmentsStore` | Aktif |
| 13 | GET | `/api/organization/departments/{id}` | `view departments` | `departmentsShow` | **Kandidat dead** — frontend hanya list/options |
| 14 | PUT | `/api/organization/departments/{id}` | `edit departments` | `departmentsUpdate` | Aktif |
| 15 | DELETE | `/api/organization/departments/{id}` | `delete departments` | `departmentsDestroy` | Aktif — belum menjaga anak/usage |
| 16 | GET | `/api/organization/positions/options` | `view positions` | `positionsOptions` | Aktif |
| 17 | GET | `/api/organization/positions` | `view positions` | `positionsIndex` | Aktif |
| 18 | POST | `/api/organization/positions` | `create positions` | `positionsStore` | Aktif |
| 19 | GET | `/api/organization/positions/{id}` | `view positions` | `positionsShow` | **Kandidat dead** — frontend hanya list/options |
| 20 | PUT | `/api/organization/positions/{id}` | `edit positions` | `positionsUpdate` | Aktif |
| 21 | DELETE | `/api/organization/positions/{id}` | `delete positions` | `positionsDestroy` | Aktif — belum menjaga incumbent |
| 22 | GET | `/api/organization/company-profile` | `view companies` | `companyProfileShow` | Aktif — profil tunggal |
| 23 | POST | `/api/organization/company-profile` | `manage company profile` | `companyProfileUpdate` | Aktif — upsert profil |

### 3.2 Route admin/role/permission

Sumber: `internal/modules/misc/module.go:115-135`.

| # | Method | Path | Permission lama | Handler | Status |
|---|--------|------|-----------------|---------|--------|
| 1 | GET | `/api/admins` | `manage admins` | `adminsIndex` | Aktif — tab User |
| 2 | POST | `/api/admins` | `manage admins` | `adminsStore` | Aktif |
| 3 | GET | `/api/admins/{id}` | `manage admins` | `adminsShow` | **Kandidat dead** — UI memakai item list |
| 4 | PUT | `/api/admins/{id}` | `manage admins` | `adminsUpdate` | Aktif |
| 5 | PATCH | `/api/admins/{id}` | `manage admins` | `adminsUpdate` | **Duplikat PUT** — frontend memakai PUT |
| 6 | DELETE | `/api/admins/{id}` | `manage admins` | `adminsDestroy` | Aktif — proteksi superadmin belum lengkap |
| 7 | POST | `/api/admins/{id}/sync-roles` | `manage admins` | `adminsSyncRoles` | Aktif — bisa mencabut superadmin terakhir |
| 8 | GET | `/api/roles` | `manage admins` | `rolesIndex` | Aktif |
| 9 | POST | `/api/roles` | `manage admins` | `rolesStore` | Aktif |
| 10 | PUT | `/api/roles/{id}` | `manage admins` | `rolesUpdate` | Aktif |
| 11 | DELETE | `/api/roles/{id}` | `manage admins` | `rolesDestroy` | Aktif — menghapus assignment tanpa guard pemakaian |
| 12 | GET | `/api/permissions` | `manage admins` | `permissionsIndex` | Aktif — katalog read-only |
| 13 | POST | `/api/permissions` | `manage admins` | `permissionsStore` | **Kandidat dihapus** — string permission bebas |
| 14 | PUT | `/api/permissions/{id}` | `manage admins` | `permissionsUpdate` | **Kandidat dihapus** — mengubah string |
| 15 | DELETE | `/api/permissions/{id}` | `manage admins` | `permissionsDestroy` | **Kandidat dihapus** |

### 3.3 Ringkasan angka

| Ukuran | Nilai |
|--------|-------|
| Route backend Org | **23** |
| Route backend admin/role/permission | **15** (14 unik; PATCH duplikat PUT) |
| Total route M2 raw | **38** |
| Kandidat dead/duplikat | **9** (termasuk 3 route mutasi permission) |
| Permission string lama yang dipakai | **16** (termasuk 3 dashboard) |
| Tabel Org | **6** (`companies`, `branches`, `work_bases`, `work_base_points`, `departments`, `positions`) |
| Tabel admin | **3 inti + 3 pivot** + **1 baru** (`permission_scopes`) |
| Penulis lintas modul ke tabel Org | **2 modul, 3 file** |

### 3.4 Temuan otorisasi

1. Semua route memakai `RequirePermission` string; belum ada `RequireView/Create/Update/Delete` resource (kecuali M1).
2. `manage admins` menggabungkan user, role, dan permission. Tidak ada V/C/U/D per role/user.
3. Belum ada middleware **management view-only**; role management bisa menulis bila punya permission string.
4. `GET /api/organization/company-profile` memakai `view companies`, tetapi route halaman/sidebar memakai `manage company profile`; V-only tidak bisa membuka halaman.
5. Belum ada matriks **per user**. AssignTab hanya memberi role/direct permission string; tidak ada scope per user.
6. Akses dashboard dan tombol pindah dashboard masih memakai permission string (`view admin dashboard`, `view supervisor dashboard`, `switch application`) dan tidak dapat diatur per user dengan UI.
7. Belum ada proteksi **superadmin terakhir** saat menghapus user atau mencabut role.

### 3.5 Temuan data dan integritas

| ID | Temuan | Bukti | Dampak |
|----|--------|-------|--------|
| M2-D1 | `work_bases.branch_id` ada di skema tetapi tidak pernah diisi | `org/workbases.go:204-253` | **Legacy**: model satu instance = satu cabang; kolom tidak dipakai, tidak di-backfill |
| M2-D2 | `departmentsUpdate` hanya memperbarui `path`/`level` node itu, bukan turunannya | `org/departments.go:306-334` | Path anak salah setelah parent dipindah |
| M2-D3 | Validasi parent hanya menolak diri sendiri, bukan turunan | `org/departments.go:271-286` | Siklus hierarki dapat dibuat |
| M2-D4 | Hapus department/position tidak memeriksa anak/incumbent | `org/departments.go:192-208`, `org/positions.go:190-206` | Data yatim/relasi rusak |
| M2-D5 | Work base code `BASE-NN` dihitung SELECT lalu INSERT tanpa transaksi/retry | `org/workbases.go:204-213` | Duplikat kode saat request bersamaan |
| M2-D6 | `employees/import*.go` menulis `departments`/`positions` langsung | `employees/import.go:1037-1120`, `import_2026.go:207-287` | Melanggar kepemilikan tabel M2 |
| M2-D7 | `employeedata/workinggroups.go` mengganti nama department/position langsung | `employeedata/workinggroups.go:355-373` | Melanggar kontrak modul |
| M2-D8 | `workBasesDestroy` selalu gagal; route tetap terdaftar | `org/workbases.go:388-402` | Dead route |
| M2-D9 | `GET points`, `GET department/position by id`, `GET admins/{id}` tidak dipanggil frontend | grep `web/src` | Kandidat dead route |
| M2-D10 | Response company profile mengirim `branches[]` yang tidak dipakai frontend | `org/company.go:90-101`; `Company/Profile.vue` | Payload mati |
| M2-D11 | `work_bases.branch_id` diekspos di response meski tidak dipakai | `org/workbases.go:55` | Field legacy; bersihkan setelah verifikasi |

### 3.6 Pembaca dan penulis lintas modul

| Tabel | Pembaca langsung (contoh) | Penulis di luar Org |
|-------|---------------------------|---------------------|
| `departments` | `employees/rows.go`, `employees/employees.go`, `employees/import*.go`, `employeedata/workinggroups.go`, `misc/mobile.go`, `attendance/recap` (via API) | `employees/import.go`, `employees/import_2026.go`, `employeedata/workinggroups.go` |
| `positions` | `employees/rows.go`, `employees/employees.go`, `employees/import*.go`, `employeedata/workinggroups.go`, `misc/mobile.go` | `employees/import.go`, `employees/import_2026.go`, `employeedata/workinggroups.go` |
| `work_bases` | `employees/crud.go`, `employees/employees.go`, `employees/rows.go`, `employeedata/compensation.go`, `employeedata/workinggroups.go`, `kasbon/module.go`, `attendance/manualsync.go`, `attendance/util.go` | Tidak ada |
| `companies`/`branches` | `employeedata/compensation.go`, `employeedata/contracts.go`, `leave/print.go`, `leave/handlers_export.go`, `platform/module.go` (`/api/company`) | `org/company.go` |
| `users` | `misc/admins.go`, `misc/auditlog.go`, `org/departments.go` (manager name), `misc/mobile.go` | `misc/admins.go` |
| `roles`/`permissions` | `auth/auth.go`, `misc/admins.go` | `misc/admins.go`, matriks M2 (baru) |

**Aturan:** mulai M2, modul lain **boleh membaca** tabel Org, tetapi **tidak boleh menulis**. Dua jalur tulis di atas dipindahkan ke service Org di M2-06.

---

## 4. Inventaris Frontend M2

### 4.1 Halaman, route, API, permission

| Halaman | Route | File | API utama | Permission route saat ini |
|---------|-------|------|-----------|---------------------------|
| Profil Perusahaan | `/admin/organization/company-profile` | `Pages/Admin/Company/Profile.vue` | `GET/POST /api/organization/company-profile` | `manage company profile` |
| **User Management** (baru) | `/admin/user-management` | pindah dari `Pages/Admin/Organization/Admins/` | `/api/admins`, `/api/roles`, `/api/permissions`, scope API | `manage admins` |
| Departemen | `/admin/organization/departments` | `Pages/Admin/Organization/Departments/Index.vue` | `/api/organization/departments` | `view departments` |
| Jabatan | `/admin/organization/positions` | `Pages/Admin/Organization/Positions/Index.vue` | `/api/organization/positions`, departments list | `view positions` |
| Work Base & Lokasi | `/admin/organization/work-bases` | `Pages/Admin/Organization/WorkBases/Index.vue` | `/api/organization/work-bases` + points | `view work bases` |

Bukti route: `web/src/router/index.js:155-160,363-370`; sidebar: `web/src/Layouts/Admin/Sidebar.vue:29-30,43-45`.

### 4.2 Perubahan menu

| Menu sekarang | Perubahan M2 |
|---------------|--------------|
| Data Master → Bagian | Pindah ke **Perusahaan → Departemen** |
| Data Master → Pekerjaan | Pindah ke **Perusahaan → Jabatan** |
| Perusahaan → Admin | Pindah menjadi menu baru **User Management** |
| Perusahaan → Profil Perusahaan | Tetap |
| Perusahaan → Work Base | Tetap |

- Route halaman Departments/Positions **tidak berubah** (`/admin/organization/...`).
- Route User Management baru: `/admin/user-management`; route lama `/admin/organization/admins` menjadi redirect dengan tanggal sunset.
- File halaman Admin dipindah ke `web/src/Pages/Admin/UserManagement/`.

### 4.3 Gap perilaku UI

| ID | Temuan | Bukti | Tindakan M2 |
|----|--------|-------|-------------|
| M2-U1 | Departemen/Jabatan tidak memeriksa scope; tombol selalu aktif | `Departments/Index.vue`, `Positions/Index.vue` | `usePermission` + tombol disabled |
| M2-U2 | Work Base memakai `permission.can('manage work bases')` dan **menyembunyikan** tombol | `WorkBases/Index.vue:338-355` | Ganti ke scope `canCreate/canUpdate/canDelete`; V-only melihat tombol disabled |
| M2-U3 | Profil Perusahaan: tombol simpan selalu aktif; route/sidebar memakai `manage company profile` | `Company/Profile.vue:140`; `Sidebar.vue:43`; `router/index.js:365` | Route/sidebar V `company_profile`; simpan disabled tanpa U |
| M2-U4 | Admin: semua tab mutasi tanpa cek scope | `Admins/Partials/*.vue` | Cek `admins` V/C/U/D per tab/tombol |
| M2-U5 | Sidebar memakai permission string, bukan resource | `Sidebar.vue:29-30,43-45` | Tambah `resource` pada item Org |
| M2-U6 | Belum ada UI matriks V/C/U/D per role dan per user | `RolesTab.vue`, `AssignTab.vue` | Tambah modal matriks role + user |
| M2-U7 | Tombol pindah dashboard memakai `switch application` string | `Topbar.vue`; `Stores/auth.js:82` | Ganti ke scope `dashboard.switch` V |
| M2-U8 | Akses dashboard memakai string `view admin/supervisor dashboard` | `Stores/auth.js:78-80`; `router/index.js:555-561` | Ganti ke scope `admin.dashboard`/`supervisor.dashboard` V |
| M2-U9 | Komentar `workBase.js` menyatakan work_base bukan pembatas akses | `Stores/workBase.js:5-13` | Perbarui: work base adalah lokasi kerja di bawah cabang; batas per user menyusul Fase 1 |

### 4.4 Helper yang sudah tersedia

- `web/src/utils/permissionScopes.js` — konstanta dan `hasScope`.
- `web/src/composables/usePermission.js` — `canView/canCreate/canUpdate/canDelete/canProcess`.
- `web/src/Stores/auth.js` — `scopes`, `canScope`, helper V/C/U/D.
- `web/src/router/index.js` — guard `meta.resource` (M1) dan `ROUTE_PERMISSIONS`.

M2 memakai helper ini; tidak membuat mekanisme permission baru di frontend.

---

## 5. Kepemilikan Tabel

| Tabel | Pemilik | Hak M2 | Hak modul lain |
|-------|---------|--------|----------------|
| `companies` | Org | CRUD (profil) | Read-only |
| `branches` | Org | CRUD (profil) | Read-only |
| `work_bases` | Org | CRUD | Read-only; write lewat service |
| `work_base_points` | Org | CRUD | Read-only |
| `departments` | Org | CRUD | Read-only; write lewat service |
| `positions` | Org | CRUD | Read-only; write lewat service |
| `users` | Org (User Management) | CRUD | Read-only (nama/relasi) |
| `roles` | Org (User Management) | CRUD | Read-only |
| `permissions` | Org (User Management) | Read-only (katalog) | Read-only |
| `model_has_roles` | Org | CRUD | — |
| `role_has_permissions` | Org | Read-only (legacy) | — |
| `model_has_permissions` | Org | CRUD (assign) | — |
| `permission_scopes` | Org (RBAC) | CRUD | Read lewat auth |
| `personal_access_tokens` | Platform/Auth | Tidak diubah | — |

**Aturan table guard (unit-test M2):**

- Org tidak menulis tabel M1/M3–M12.
- Modul lain tidak menulis tabel Org; dua jalur tulis existing (`employees/import*`, `employeedata/workinggroups`) ditutup di M2-06.
- `permission_scopes` hanya ditulis service RBAC.
- `dbpolicy.DefaultRegistry()` ditambah rule untuk seluruh tabel Org di atas.
- `work_bases.branch_id` tetap ada di skema sebagai kolom legacy yang tidak dipakai; tidak diisi, tidak difilter, tidak di-backfill.

**Kontrak service Org (M2-06):**

| Method | Dipakai oleh | Tujuan |
|--------|--------------|--------|
| `DepartmentByID`, `DepartmentByCode`, `DepartmentOptions` | Employee/import, employeedata | baca |
| `EnsureDepartment(code, name, parentCode)` | `employees/import*.go` | buat/restore department |
| `RenameDepartment(id, name)` | `employeedata/workinggroups.go` | ubah nama |
| `PositionByID`, `PositionOptions`, `EnsurePosition(...)` | Employee/import, employeedata | baca/tulis |
| `RenamePosition(id, name)` | `employeedata/workinggroups.go` | ubah nama |
| `WorkBaseByID`, `ActiveWorkBases` | Employee/attendance/kasbon | baca |

Service ini tipis (membungkus query yang sudah ada) agar M2 tidak mengubah perilaku bisnis modul lain.

---

## 6. RBAC M2

### 6.0 Istilah dan jumlah permission

**Permission lama** adalah string di tabel Spatie, misalnya `view departments`, `edit departments`, `manage work bases`, `generate payroll`, `switch application`. Jumlahnya sekitar **112 string unik di backend** dan **113 di frontend** (angka final perlu dicek dari DB produksi).

**Permission baru** adalah bitmask V/C/U/D per **resource**. Untuk M1+M2+dashboard ada **11 baris resource**:

| Resource | V | C | U | D |
|----------|---|---|---|---|
| `konstanta` | ✓ | ✓ | ✓ | ✓ |
| `salary_grades` | ✓ | ✓ | ✓ | ✓ |
| `settings` | ✓ | ✓ | ✓ | ✓ |
| `company_profile` | ✓ | ✓ | ✓ | — |
| `work_bases` | ✓ | ✓ | ✓ | ✓ |
| `departments` | ✓ | ✓ | ✓ | ✓ |
| `positions` | ✓ | ✓ | ✓ | ✓ |
| `admins` | ✓ | ✓ | ✓ | ✓ |
| `admin.dashboard` | ✓ | — | — | — |
| `supervisor.dashboard` | ✓ | — | — | — |
| `dashboard.switch` | ✓ | — | — | — |

Modul M3–M12 menambah baris resource masing-masing saat dikerjakan. Jadi UI tidak menampilkan 112 checkbox; UI menampilkan 11 baris × 4 checkbox (dashboard hanya V).

**Arti tiap aksi:**

| Aksi | Arti | Permission lama yang setara |
|------|------|-----------------------------|
| V | Lihat halaman/data | `view`, `export`, `print` |
| C | Tambah data | `create`, `import`, `generate`, `sync`, `process` |
| U | Ubah data / setujui / kunci | `edit`, `update`, `approve`, `lock`, `unlock`, `close` |
| D | Hapus data | `delete` |
| V+C+U+D | Kelola penuh | `manage` |

**Beda `edit` dan `manage`:**

- `edit departments` = hanya boleh **mengubah** departemen yang sudah ada (U).
- `manage work bases` = boleh **melihat, menambah, mengubah, dan menghapus** work base (V+C+U+D).
- Di UI baru tidak ada checkbox `manage`; role lama yang punya `manage X` akan dimigrasikan menjadi V+C+U+D tercentang. Superadmin dapat mencabut sebagian, misalnya hanya V+C.

### 6.1 Resource dan scope

| Resource | Label UI | Legacy permission | Scope turunan |
|----------|----------|-------------------|---------------|
| `company_profile` | Profil Perusahaan & Cabang | `view companies` | V |
| `company_profile` | | `manage company profile` | V+C+U |
| `work_bases` | Work Base & Lokasi | `view work bases` | V |
| `work_bases` | | `manage work bases` | V+C+U+D |
| `departments` | Departemen | `view departments` | V |
| `departments` | | `create departments` | C |
| `departments` | | `edit departments` | U |
| `departments` | | `delete departments` | D |
| `positions` | Jabatan | `view positions` | V |
| `positions` | | `create positions` | C |
| `positions` | | `edit positions` | U |
| `positions` | | `delete positions` | D |
| `admins` | User Management | `manage admins` | V+C+U+D |
| `admin.dashboard` | Dashboard Core | `view admin dashboard` | V |
| `supervisor.dashboard` | Dashboard Supervisor | `view supervisor dashboard` | V |
| `dashboard.switch` | Pindah Dashboard | `switch application` | V |

**Keputusan:** Admin/user/role/permission memakai **satu resource `admins`** (satu kemampuan administratif). Dashboard dipisah menjadi tiga resource agar superadmin dapat memberi akses dashboard dan tombol pindah dashboard secara terpisah per user/role.

### 6.2 Guard per endpoint

| Route | Guard |
|-------|-------|
| `GET company-profile` | `RequireView("company_profile")` |
| `POST company-profile` | `RequireUpdate("company_profile")` |
| `GET work-bases`, `/options`, `/points` | `RequireView("work_bases")` |
| `POST work-bases`, `POST points` | `RequireCreate("work_bases")` |
| `PUT work-bases`, `PUT points` | `RequireUpdate("work_bases")` |
| `DELETE work-bases`, `DELETE points` | `RequireDelete("work_bases")` |
| `GET departments`, `/options` | `RequireView("departments")` |
| `POST departments` | `RequireCreate("departments")` |
| `PUT departments` | `RequireUpdate("departments")` |
| `DELETE departments` | `RequireDelete("departments")` |
| `GET positions`, `/options` | `RequireView("positions")` |
| `POST positions` | `RequireCreate("positions")` |
| `PUT positions` | `RequireUpdate("positions")` |
| `DELETE positions` | `RequireDelete("positions")` |
| `GET /api/admins`, roles, permissions | `RequireView("admins")` |
| `POST /api/admins`, roles | `RequireCreate("admins")` |
| `PUT/PATCH /api/admins`, roles, sync-roles | `RequireUpdate("admins")` |
| `DELETE /api/admins`, roles | `RequireDelete("admins")` |
| `GET /api/roles/{id}/scopes`, `GET /api/users/{id}/scopes` | `RequireRole("superadmin")` |
| `PUT /api/roles/{id}/scopes`, `PUT /api/users/{id}/scopes` | `RequireRole("superadmin")` |
| `GET /api/v1/dashboard` | `RequireView("admin.dashboard")` |
| Route Supervisor (bila ada) | `RequireView("supervisor.dashboard")` — baru berlaku saat route Supervisor dibangun |

**Middleware baru:**

- `RequireRole(name)` — untuk matriks superadmin.
- `RequireManagementReadOnly` — menolak POST/PUT/PATCH/DELETE bila user punya role `management`. Dipasang pada group Org dan group admin/role/permission di M2; penerapan global menyusul di Fase 1.

### 6.3 Model scope tanpa fallback

**Sumber otorisasi baru:** tabel `permission_scopes` untuk role dan user. Tidak ada fallback ke permission string lama pada pengecekan scope.

```sql
CREATE TABLE IF NOT EXISTS permission_scopes (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  subject_type VARCHAR(16) NOT NULL,       -- 'role' | 'user'
  subject_id BIGINT UNSIGNED NOT NULL,
  resource VARCHAR(100) NOT NULL,
  scope TINYINT UNSIGNED NOT NULL DEFAULT 0,
  created_at DATETIME NULL,
  updated_at DATETIME NULL,
  PRIMARY KEY (id),
  UNIQUE KEY permission_scopes_subject_resource_unique (subject_type, subject_id, resource)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

**Semantik efektif:**

1. **Superadmin** → `ScopeAll` untuk seluruh resource di katalog. Tidak memakai baris `permission_scopes`.
2. **Management** → seluruh scope dimask menjadi V-only, apa pun isi baris.
3. **User biasa — pengaturan user primer, role adalah default:**
   - Untuk setiap resource: jika ada baris `subject_type='user'`, **pakai baris user** (termasuk nilai 0 = mencabut).
   - Jika tidak ada baris user, pakai **default role**: union scope seluruh role yang dimiliki user.
   - Baris user adalah pengaturan khusus yang menggantikan default role, bukan tambahan.
   - Resource tanpa baris role/user → **tidak ada akses** (tanpa fallback ke permission string lama).
4. **Role tanpa baris** → resource tersebut tidak diberikan ke anggota role (tanpa fallback).
5. C/U/D tanpa V tidak valid: ditolak saat tulis, dinormalisasi ke 0 saat load.

**Migrasi sekali jalan:**

- Perintah baru `cmd/migrate-scopes` (Go) membaca permission Spatie lama dan menulis baris role/user ke `permission_scopes` menggunakan `auth.PermissionScope`.
- Mode: `-dry-run` (default), `-apply`, `-report`.
- Laporan: permission tak dikenal, jumlah role/user per resource, baris yang akan ditulis.
- Idempotent: upsert; tidak menghapus baris yang tidak berubah.
- **`LoadUser` tidak lagi memanggil `NormalizeScopes(u.Permissions)`.** Scope hanya dibaca dari `permission_scopes` (role + user) ditambah kebijakan superadmin/management.
- **Tidak ada fallback:** user yang punya permission lama tetapi tidak punya baris scope untuk resource tersebut **tidak mendapat akses** ke resource itu. Ini disengaja; migrasi harus selesai sebelum guard baru diaktifkan.
- **Legacy `Permissions` tetap dimuat** ke `User.Permissions` hanya untuk guard `RequirePermission` modul yang belum dimigrasikan (M3–M12) dan kompatibilitas frontend lama. Daftar ini tidak pernah menjadi fallback scope.
- `NormalizeScopes` dipertahankan **hanya** sebagai helper `cmd/migrate-scopes` dan tes migrasi, bukan jalur request.
- Setiap modul M3–M12 yang dikerjakan mengganti guard `RequirePermission`-nya ke `RequireView/Create/Update/Delete`; setelah modul terakhir selesai, `User.Permissions` dan `RequirePermission` dihapus pada Fase 6.
- Tambah tes regresi: user dengan `edit departments` lama tetapi tanpa baris scope → `CanScope("departments", U)` false dan `PUT /api/organization/departments/{id}` 403. Setelah `migrate-scopes -apply` → 200.

**Katalog resource:** `internal/auth/catalog.go` berisi resource M1+M2+dashboard: `konstanta`, `salary_grades`, `settings`, `company_profile`, `work_bases`, `departments`, `positions`, `admins`, `admin.dashboard`, `supervisor.dashboard`, `dashboard.switch`; label, modul, dan legacy mapping.

### 6.4 User Management dan matriks akses

**Menu:** top-level **User Management** (`/admin/user-management`) dengan tab:

| Tab | Isi | Guard |
|-----|-----|-------|
| Users | CRUD user, assign role, tombol **Hak Akses** per user | `admins` V/C/U/D |
| Roles | CRUD role, tombol **Hak Akses** per role | `admins` V/C/U/D |
| Permissions | Katalog permission **read-only** | `admins` V |
| — | Matriks role/user (modal) | superadmin |

**API:**

| Method | Path | Isi |
|--------|------|-----|
| GET | `/api/rbac/resources` | katalog resource + label |
| GET | `/api/roles/{id}/scopes` | role + effective scope bitmask per resource |
| PUT | `/api/roles/{id}/scopes` | `{ "scopes": { "departments": 15, ... } }` — mengganti seluruh baris role |
| GET | `/api/users/{id}/scopes` | user + effective scope, inherited dari role, dan override user |
| PUT | `/api/users/{id}/scopes` | `{ "scopes": { "departments": 3, ... } }` — mengganti seluruh override user; `{}` mengembalikan ke role |

**Aturan UI matriks:**

- V dicentang → C/U/D boleh dicentang; V dilepas → C/U/D otomatis dilepas dan disabled.
- `superadmin`: semua resource V+C+U+D, terkunci.
- `management`: V-only, C/U/D terkunci.
- User matrix menampilkan **inherited** (dari role) dan **override**. Tombol **Ikuti role** menghapus override resource tersebut.
- `dashboard.switch` hanya menampilkan checkbox V (tanpa C/U/D).
- `admin.dashboard` dan `supervisor.dashboard` hanya V.
- Hanya superadmin yang dapat membuka matriks; user lain tidak melihat tombolnya.

**Dashboard toggle:**

Tidak ada mekanisme terpisah. Tiga baris dashboard (`admin.dashboard`, `supervisor.dashboard`, `dashboard.switch`) adalah **item permission biasa di matriks user yang sama**. Siapa yang boleh memakai tombol pindah dashboard ditentukan oleh checkbox V pada `dashboard.switch` untuk user tersebut.

- `Stores/auth.js`:
  - `canAccessAdmin` = `canView('admin.dashboard')`
  - `canAccessSupervisor` = `canView('supervisor.dashboard')`
  - `canSwitchApplication` = `canView('dashboard.switch')`
- Topbar Admin/Supervisor menampilkan tombol pindah dashboard hanya bila `canSwitchApplication` **dan** punya akses ke dashboard tujuan.
- `GET /api/user` mengembalikan `home_dashboard` berdasarkan scope dashboard; `switch_application` berdasarkan `dashboard.switch`.
- Backend `GET /api/v1/dashboard` memakai `RequireView("admin.dashboard")`.
- Isolasi route/API Supervisor dan dashboard switch backend penuh tetap Fase 1 WP-03; M2 menyiapkan permission dan UI-nya.

**Audit:** setiap perubahan scope role/user menulis `audit_logs` (`context = "rbac"`, `action = "role.scopes.update"` / `"user.scopes.update"`, `module = "org"`, `model_type`, `model_id`, `old_values`, `new_values`, `user_id`, `ip_address`).

### 6.5 Admin org hardening

1. Superadmin tidak bisa dihapus, dinonaktifkan, atau dicabut role superadmin-nya bila ia superadmin terakhir.
2. Role `superadmin` tidak bisa diubah namanya (sudah ada) dan scope-nya tidak bisa diubah (baru).
3. Role `management` dibuat oleh migrasi bila belum ada; scope-nya dipaksa V-only.
4. Menghapus role yang masih dipakai user → 422 (rekomendasi; mencegah kehilangan akses tak sengaja).
5. Tab **Permissions** read-only; `POST/PUT/DELETE /api/permissions` dihapus setelah verifikasi klien. Katalog permission adalah kontrak kode/migrasi.
6. Semua perubahan user/role/permission/scope ditulis ke `audit_logs`.

---

## 7. Satu Instance = Satu Cabang

### 7.1 Model yang berlaku

```
Satu instance aplikasi
  └── Satu cabang (kebijakan, payroll, cuti, absensi, BPJS, PPh)
        ├── Work base A (lokasi kerja / buku pengelolaan karyawan)
        ├── Work base B
        └── Work base C
```

- **Tidak ada `BRANCH_ID`** di `.env` dan tidak ada resolver cabang.
- **Tidak ada `branch_id`** yang diisi/difilter pada work base. Kolom `work_bases.branch_id` adalah legacy dan dibiarkan apa adanya.
- **Tidak ada fallback** pemilihan cabang.
- `companies`/`branches` hanya **profil**: nama, NPWP, alamat, telepon, email, website, logo, PIC, TTD.
- Departments/positions adalah milik instance/cabang; tidak memiliki `branch_id`.
- Work base adalah dimensi **lokasi/penempatan**, bukan pemilik kebijakan. Satu cabang boleh punya banyak work base.
- Kebijakan (payroll, BPJS, cuti, absensi, PPh) berlaku per cabang/instance, bukan per work base.

### 7.2 Konsekuensi teknis

- `companyProfileShow`/`Update` tetap memakai satu baris company dan satu baris branch (profil tunggal); `branches[]` dihapus dari response.
- `workBasesIndex`/`Options`/points tidak memfilter cabang.
- Tidak ada backfill `branch_id`, tidak ada startup validation cabang.
- `workBasesStore` tidak mengisi `branch_id`; field `branch_id` tidak lagi diekspos di response (setelah verifikasi klien).
- `platform.company` (`GET /api/company`) tetap membaca profil company; tidak perlu filter cabang.
- `Stores/workBase.js` tetap memuat semua work base aktif; komentar diperbarui agar tidak menyatakan work_base sebagai pembatas akses.

### 7.3 Ditunda

- `user_work_bases` dan pembatasan user per work_base (Q-09) tetap Fase 1 WP-08.
- WorkBaseSelect global dan konteks work_base di frontend tetap Fase 1 WP-08.
- M2 tidak menjadikan work_base sebagai access boundary; ia adalah dimensi pengelompokan karyawan di dalam satu cabang.

---

## 8. Dead Code / Dead Route M2

| ID | Temuan | Bukti | Tindakan | Risiko |
|----|--------|-------|----------|--------|
| M2-C1 | `DELETE /api/organization/work-bases/{id}` selalu gagal | `org/workbases.go:388-402`; tidak ada pemanggil frontend | Hapus route + handler | Rendah |
| M2-C2 | `GET /api/organization/work-bases/{id}/points` tidak dipakai | list work base membawa `points`; grep frontend | Hapus route + handler | Rendah |
| M2-C3 | `GET /api/organization/departments/{id}` tidak dipakai | grep frontend | Hapus route + handler | Rendah |
| M2-C4 | `GET /api/organization/positions/{id}` tidak dipakai | grep frontend | Hapus route + handler | Rendah |
| M2-C5 | `GET /api/admins/{id}` tidak dipakai | UI memakai item list | Hapus route + handler | Rendah |
| M2-C6 | `PATCH /api/admins/{id}` duplikat PUT | frontend memakai PUT | Hapus setelah verifikasi klien | Sedang — klien luar |
| M2-C7 | `branches[]` pada response company profile | `Company/Profile.vue` tidak membacanya | Hapus dari response | Rendah |
| M2-C8 | `branch_id` pada response work base tidak dipakai | `WorkBases/Index.vue` | Hapus dari response; kolom DB tetap | Rendah |
| M2-C9 | Helper `nb`, `pathID` tidak terpakai di paket org | grep paket org | Hapus saat sweep | Rendah |
| M2-C10 | `refreshDepartmentPath` menerima `data` yang tidak dipakai | `org/departments.go:306-334` | Bersihkan parameter | Rendah |
| M2-C11 | `POST/PUT/DELETE /api/permissions` membuat string permission bebas | `misc/admins.go`; K-23 | Katalog read-only; hapus route setelah verifikasi | Sedang — klien/admin |
| M2-C12 | Route lama `/admin/organization/admins` setelah pindah menu | `router/index.js:156` | Redirect ke `/admin/user-management` dengan tanggal sunset | Rendah |

**Aturan penghapusan:** (a) grep seluruh repo, (b) log akses, (c) konfirmasi tidak ada klien mobile/desktop, (d) route test memastikan route tidak terdaftar. Setiap penghapusan dicatat di hasil paket kerja.

---

## 9. Paket Kerja M2

| ID | Pekerjaan | Output | Acceptance |
|----|-----------|--------|------------|
| M2-01 | Baseline inventory | `docs/inventaris-m2-org.md`: 38 route, kandidat dead/duplikat, permission, tabel, penulis lintas | Semua route punya status; semua tabel punya pemilik; semua permission punya mapping |
| M2-02 | Profil Org & work base | Profil tunggal, `branches[]`/`branch_id` response dibersihkan, work base CRUD/points, kode `BASE-NN` aman | Profil dapat dibaca/diubah; work base CRUD lulus; tidak ada field legacy di response |
| M2-03 | Scope engine & migrasi | Tabel `permission_scopes`, `cmd/migrate-scopes` (dry-run/apply), loader tanpa fallback (`LoadUser` tidak memanggil `NormalizeScopes(Permissions)`), katalog resource, guard Org/admin/dashboard, `RequireRole`, `RequireManagementReadOnly` | Scope hanya dari tabel; tidak ada `NormalizeScopes` di jalur request; user tanpa baris scope 403 meski punya permission lama; migrasi dry-run 0 unknown; V-only GET 200/mutasi 403; management mutasi 403; superadmin bypass |
| M2-04 | User Management & matriks | Menu/page User Management, API scope role+user, modal matriks, dashboard toggle, audit log, proteksi superadmin | Superadmin dapat mengatur role/user; user override menggantikan role; management/superadmin terkunci; audit tertulis |
| M2-05 | Admin org hardening | Proteksi superadmin terakhir, guard hapus role, katalog permission read-only, hapus route permission mutation | Tidak bisa menghapus/menonaktifkan superadmin terakhir; role terpakai tidak bisa dihapus; permission read-only |
| M2-06 | Kontrak service Org | `org.Service` + migrasi `employees/import*.go` dan `employeedata/workinggroups.go`; rule `dbpolicy` | Tidak ada write ke tabel Org dari luar paket org; tes import/working group lulus |
| M2-07 | Perbaikan integritas Org | Anti-siklus department/position, recalculate path/level turunan, guard hapus department/position, transaksi kode work base | Tes siklus/path/hapus lulus; data lama tidak berubah tanpa aksi |
| M2-08 | Frontend menu & RBAC | Sidebar baru (User Management; Departments/Positions di Perusahaan), route meta `resource`, tombol disabled V-only, dashboard switch, build | V-only tombol disabled; no-V menu hilang; management disabled; switch hanya bila `dashboard.switch`; build lulus |
| M2-09 | Cleanup dead route/code | Hapus M2-C1..C10 (dan C11 bila disetujui), redirect C12, route tests | Route test memastikan route mati tidak terdaftar; `go test`, `go vet`, `gofmt`, `npm run build` lulus |
| M2-10 | Dokumentasi + gate G-M2 | Update rencana/inventaris, hasil tiap paket, dokumentasi User Management | Definition of Done §13 terpenuhi; gate G-M2 lulus |

### 9.1 Urutan dan dependency

```
M2-01
  ├── M2-02 Profil & work base
  ├── M2-03 Scope engine & migrasi ── M2-04 User Management/matriks ── M2-08 Frontend
  ├── M2-05 Admin hardening
  └── M2-06 Service contract ── M2-07 Integrity
                                   └── M2-09 Cleanup ── M2-10 Docs/Gate
```

M2-02 dan M2-03 boleh paralel setelah M2-01. **M2-03 harus selesai dan migrasi scope dijalankan sebelum M2-08 mengaktifkan guard baru**, karena tidak ada fallback. M2-06 sebelum M2-07. M2-09 terakhir setelah route stabil.

---

## 10. Migrasi dan Skrip

### 10.1 `scripts/2026-12-04-rbac-m2-scopes.sql`

Isi:

1. `CREATE TABLE IF NOT EXISTS permission_scopes ...` (idempotent).
2. Indeks unik `(subject_type, subject_id, resource)`.
3. Tidak mengubah/menghapus tabel Spatie lama.
4. Tidak membuat role superadmin (sudah ada); membuat role `management` bila belum ada (boleh di skrip terpisah).

### 10.2 `cmd/migrate-scopes`

Perintah Go baru:

```bash
go run ./cmd/migrate-scopes -dry-run -report
go run ./cmd/migrate-scopes -apply
```

- Membaca `roles`, `permissions`, `role_has_permissions`, `users`, `model_has_permissions`.
- Menggunakan `auth.PermissionScope` + `NormalizeScopes`.
- Menulis `permission_scopes` untuk role dan user.
- Role `management`: V-only untuk resource yang dimiliki (dashboard tetap V).
- Role `superadmin`: tidak menulis baris; bypass di runtime.
- Resource dashboard: `view admin dashboard`, `view supervisor dashboard`, `switch application` dipetakan eksplisit.
- Laporan permission tak dikenal; `-apply` ditolak bila ada unknown yang belum dipetakan (kecuali `-allow-unknown` untuk investigasi).
- Idempotent: upsert berdasarkan `(subject_type, subject_id, resource)`.

### 10.3 Urutan operasional

1. Backup DB.
2. Jalankan `scripts/2026-12-04-rbac-m2-scopes.sql`.
3. Jalankan `cmd/migrate-scopes -dry-run -report`; periksa laporan.
4. Jalankan `cmd/migrate-scopes -apply`.
5. Deploy binary + frontend.
6. Uji login superadmin, User Management, dashboard switch, dan satu user per role.
7. Jika gagal: perbaiki baris `permission_scopes` (additive); tidak ada rollback skema Core.

### 10.4 Rollback

| Skenario | Tindakan |
|----------|----------|
| Scope role/user salah | Perbaiki lewat User Management atau `permission_scopes`; superadmin bypass tetap bisa masuk |
| `permission_scopes` kosong | Jalankan ulang `migrate-scopes -apply`; superadmin tetap bisa masuk |
| Management tidak bisa menulis | Memang target; jika darurat, hapus role management dari user atau ubah scope |
| Migrasi salah | Restore tabel `permission_scopes` dari backup; permission lama tidak berubah |
| Service Org bermasalah | Kembalikan pemanggil ke query lama (sementara) dengan catatan; data tidak berubah |

---

## 11. Rencana Tes

### 11.1 Unit

- `auth.PermissionScope` untuk 16 permission Org+dashboard + M1.
- `NormalizeScopes`: V rule; C/U/D tanpa V hilang (helper migrasi).
- Katalog resource: 11 resource, tidak ada duplikat, label terisi.
- Loader scope: hanya `permission_scopes`; **tidak ada fallback** ke permission lama. User dengan `edit departments` lama tetapi tanpa baris scope → `CanScope` false dan endpoint mutasi 403.
- `LoadUser` tidak memanggil `NormalizeScopes(Permissions)`; helper itu hanya dipakai `cmd/migrate-scopes` dan tes.
- Effective scope: role union; user override menggantikan; override 0 mencabut; management mask; superadmin bypass.
- `RequireManagementReadOnly`: GET lolos, POST/PUT/PATCH/DELETE 403.
- `RequireRole("superadmin")`: role lain 403.
- Work base: CRUD; kode `BASE-NN` unik.
- Department: anti-siklus; path turunan; guard hapus.
- Position: anti-siklus reports_to; guard incumbent.
- Admin: superadmin terakhir tidak bisa dihapus/dinonaktifkan/dicabut.
- Dashboard: `home_dashboard`, `switch_application` dari scope.

### 11.2 Matriks route × role

| Resource | V-only GET | V-only POST/PUT/PATCH/DELETE | Tanpa V | Management | Superadmin |
|----------|------------|------------------------------|---------|------------|------------|
| `company_profile` | 200 | 403 | 403 | GET 200; POST 403 | 200 |
| `work_bases` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `departments` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `positions` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `admins` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `admin.dashboard` | 200 | — | 403 | 200 | 200 |
| `dashboard.switch` | V-only | — | 403 | V | 200 |
| role/user scopes | 200 (superadmin) | 403 (non-superadmin) | 403 | 403 | 200 |

### 11.3 Integrasi (gate `HRIS_M2_IT=1`)

- Profil perusahaan: GET/POST; `branches[]` tidak ada; company/branch tunggal.
- Work base: create/list/update/points; `branch_id` tidak diekspos.
- Departments: create parent/child, pindah parent, path/level turunan benar; hapus dengan anak → 422.
- Positions: reports_to cycle → 422; hapus dengan incumbent → 422.
- User Management: create user, assign role, sync roles, proteksi superadmin.
- Matriks role: set V-only, load user, cek scopes; set override 0; audit log.
- Matriks user: override menggantikan role; reset ke role; dashboard switch.
- Migrasi: dry-run 0 unknown; apply; jalankan ulang tidak mengubah hasil.
- Cross-module: import karyawan membuat department/position lewat service; working group rename lewat service; tidak ada write langsung.

### 11.4 Frontend

- `node --test web/src/utils/permissionScopes.test.js` — lulus.
- Build `npm run build` — lulus.
- V-only: tombol Tambah/Edit/Hapus disabled (bukan hilang) di Departments/Positions/WorkBases/Company Profile/User Management.
- No-V: menu Org/User Management tidak tampil; route guard mengarahkan ke home.
- Management: semua tombol mutasi disabled.
- Superadmin: modal matriks role/user tampil; role lain tidak melihatnya.
- Dashboard switch: hanya tampil bila `dashboard.switch` V dan dashboard tujuan V.
- Menu: Departments/Positions di Perusahaan; User Management top-level; Data Master tidak lagi memuat keduanya.

### 11.5 Regresi

```bash
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

- Route test Org: route aktif terdaftar; route mati tidak terdaftar.
- Route test admin: route yang dihapus tidak terdaftar.
- Smoke manual: profil perusahaan, work base, departments, positions, User Management, dashboard switch, form karyawan yang memakai options.

---

## 12. Risiko dan Mitigasi

| Risiko | Mitigasi |
|--------|----------|
| Tanpa fallback, user kehilangan akses bila migrasi scope tidak lengkap | `migrate-scopes -dry-run` wajib 0 unknown; backup; superadmin bypass; uji per role sebelum deploy |
| Override user tidak sengaja mencabut akses | UI menampilkan inherited vs override; tombol "Ikuti role"; audit log |
| Management masih punya permission lama | Mask V-only saat load + middleware; migrasi tidak menghapus permission lama |
| Penghapusan route dipakai klien luar | Log akses + grep + konfirmasi; alias/sunset bila perlu |
| Service Org mengubah perilaku import | Service hanya membungkus query existing; tes import 2026 dan import lama |
| Dua model permission (Spatie vs `permission_scopes`) membingungkan | Dokumentasi: Spatie untuk modul belum migrasi + katalog; scope untuk otorisasi resource migrasi; UI User Management menampilkan effective scope |
| Perbaikan path department mengubah data lama | Recalculate hanya saat update parent; backfill path terpisah bila perlu; tes fixture |
| Kode work base duplikat | Transaksi/retry + unique index bila belum ada |
| Scope creep ke engine/Fase 1 | Non-goal §2.2; gate G-M2 hanya lingkup Org |

---

## 13. Definition of Done M2 (G-M2)

**Keputusan 5 Des 2026:** verifikasi gate M2 (matriks role V-only/no-V/management, Hak Akses per user, dashboard switch, halaman Org lain, integration test) **ditunda dan digabung ke gate G-CORE** di akhir pengerjaan Core. Implementasi M2 tetap selesai dan sudah dipakai; daftar gate di bawah menjadi checklist verifikasi akhir, bukan blocker untuk lanjut M3.

- `go build ./...`, `go vet ./...`, `gofmt` bersih.
- Route matrix Org 100% terisi: resource, V/C/U/D, status.
- V-only: GET 200; semua mutasi 403.
- Tanpa V: semua endpoint Org 403.
- Management: GET 200; semua mutasi 403.
- Superadmin: semua akses; matriks role/user terkunci.
- `permission_scopes` menjadi satu-satunya sumber scope; migrasi dry-run 0 unknown.
- User Management berfungsi: user, role, permission read-only, matriks role/user, dashboard switch.
- Departments/Positions tampil di menu Perusahaan; User Management menjadi menu top-level.
- Tidak ada write ke tabel Org dari luar paket org (dibuktikan tes).
- Anti-siklus/path/hapus department & position lulus.
- Superadmin terakhir tidak bisa dihapus/dinonaktifkan/dicabut.
- Dead route/handler/komponen/payload M2 tidak tersisa; pengecualian punya tanggal sunset.
- Frontend build + tes helper permission lulus.
- Dokumentasi M2 diperbarui.

---

## 14. Keputusan yang Sudah Dikoreksi & Sisa Konfirmasi

**Sudah dikoreksi sesuai arahan pemilik produk:**

1. **Tidak ada `BRANCH_ID`/`branch_id`.** Satu instance = satu cabang; `companies`/`branches` hanya profil; work base otomatis di bawah cabang; kebijakan per cabang, bukan per work base.
2. **Tidak ada fallback RBAC.** `LoadUser` tidak menurunkan scope dari permission lama; `User.Scopes` hanya dari `permission_scopes`. Permission lama hanya untuk guard modul M3–M12 yang belum dimigrasikan dan bahan migrasi sekali jalan. Kode lama (`auth.LoadUser` dan turunannya) ditulis ulang untuk mematuhi ini.
3. **Menu User Management** menggantikan menu Admin.
4. **Superadmin mengelola permission per user**, termasuk akses dan tombol pindah dashboard.
5. **Departemen dan Jabatan pindah ke menu Perusahaan/Org.**
6. **Service Org dan pembersihan dead route** tetap dikerjakan.

**Keputusan final (sudah disetujui dan dieksekusi):**

1. **Route User Management:** route baru `/admin/user-management`; route lama `/admin/organization/admins` menjadi redirect.
2. **Pengaturan user vs role:** **pengaturan user primer**, role hanya **template default** dari seeder/migrasi. User tanpa pengaturan khusus mengikuti default role.
3. **Dashboard:** tiga baris dashboard adalah item permission biasa di matriks user yang sama; tidak ada mekanisme terpisah. Penegakan backend Supervisor penuh menyusul saat engine Supervisor dibangun.
4. **Migrasi scope:** memakai `cmd/migrate-scopes` (Go, `-dry-run` / `-apply`); SQL hanya membuat tabel dan role management.
5. **Katalog permission:** tab Permissions berisi **daftar nama permission read-only**; route mutasi permission dihapus.
6. **Superadmin:** akses penuh tanpa baris scope/checkbox; `CanScope` bypass dan UI matriks terkunci.

---

## 15. Hasil Implementasi M2

**Backend**

- `internal/auth/catalog.go` — katalog 11 resource (M1 + Org + dashboard), `LegacyScopes`, `ApplyScopePolicy`, `CatalogOnlyScopes`, `UserMigrationOverrides`.
- `internal/auth/scopes_store.go` — loader `permission_scopes` **tanpa fallback**, role/user detail, set/upsert scope.
- `internal/auth/auth.go` — `IsSuperadmin`; superadmin selalu `ScopeAll` tanpa baris/checkbox dan juga bypass `Can()` untuk guard lama; `LoadUser` tidak lagi memanggil `NormalizeScopes(Permissions)`.
- `internal/auth/middleware.go` — `RequireRole`, `RequireManagementReadOnly`.
- `internal/auth/handlers.go` — `home_dashboard`, `switch_application`, `is_superadmin` dari scope.
- `internal/modules/org/module.go` — seluruh route Org memakai `RequireView/Create/Update/Delete` + management read-only; route mati dihapus.
- `internal/modules/org/service.go` — kontrak tulis `departments`/`positions` untuk modul lain.
- `internal/modules/org/departments.go` — anti-siklus, recalculation path seluruh turunan, guard hapus.
- `internal/modules/org/positions.go` — anti-siklus `reports_to`, guard incumbent/atasan.
- `internal/modules/org/workbases.go` — kode `BASE-NN` diserialisasi dengan `GET_LOCK`; `branch_id` tidak lagi diekspos.
- `internal/modules/org/company.go` — payload `branches[]` mati dihapus.
- `internal/modules/misc/module.go` + `rbac.go` — guard resource admin, katalog permission read-only, endpoint matriks role/user, audit log.
- `internal/modules/misc/admins.go` — proteksi superadmin, guard hapus role yang dipakai.
- `internal/platform/dbpolicy/policy.go` — seluruh tabel Org terdaftar.
- `cmd/migrate-scopes` — migrasi permission lama → `permission_scopes` (`-dry-run`, `-apply`, `-report`).
- `scripts/2026-12-04-rbac-m2-scopes.sql` — tabel `permission_scopes` + role `management`.

**Frontend**

- `web/src/Stores/auth.js` — akses dashboard dan switch memakai scope; superadmin bypass.
- `web/src/router/index.js` — `/admin/user-management`; route lama redirect; meta resource Org.
- `web/src/Layouts/Admin/Sidebar.vue` — Departemen/Jabatan pindah ke Perusahaan; menu User Management baru.
- `web/src/Components/PermissionMatrixModal.vue` — matriks V/C/U/D role dan user, termasuk dashboard.
- `web/src/Pages/Admin/Organization/Admins/Partials/*` — tombol mengikuti scope; Permissions read-only; tombol Hak Akses superadmin; Assign Role hanya mengatur role (permission lewat matriks).
- Halaman Work Base, Departemen, Jabatan, Profil Perusahaan — tombol disabled untuk V-only.

**Review akhir:** 1 Critical dan 6 Important ditemukan dan diperbaiki — eskalasi `admins` U ke akun superadmin, lockout superadmin+management, audit user/role CRUD, `old_values` scope user, state modal matriks saat load gagal, rename department oleh import 2026, dan race `LAST_INSERT_ID()` pada `CreatePosition`.

**Verifikasi yang sudah dijalankan**

- `go test ./...` — lulus.
- `go vet ./...` — lulus.
- `gofmt` pada file yang diubah — bersih.
- `npm run build` di `web/` — lulus.
- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- Route test: route Org mati tidak terdaftar; route mutasi permission tidak terdaftar; route RBAC baru terdaftar.

**Langkah operasional yang belum dijalankan (butuh DB)**

1. Backup DB.
2. Jalankan `scripts/2026-12-04-rbac-m2-scopes.sql`.
3. Jalankan `go run ./cmd/migrate-scopes -dry-run -report`; pastikan tidak ada permission tak dikenal.
4. Jalankan `go run ./cmd/migrate-scopes -apply`.
5. Uji login superadmin, User Management, dan satu user per role.
6. Jika `permission_scopes` kosong, user non-superadmin tidak punya akses sampai migrasi dijalankan — ini konsekuensi **tanpa fallback** yang disetujui.

**Catatan penutup:** M2 tidak mengubah skema tabel Core yang sudah dipakai produksi. Perubahan DB hanya **aditif** (`permission_scopes`). Tidak ada DSN/pool kedua, tidak ada `BRANCH_ID`, tidak ada engine Supervisor, dan tidak ada perubahan definisi karyawan aktif.
