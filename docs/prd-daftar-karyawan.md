# PRD — Halaman Daftar Karyawan (`/admin/employees/daftar-karyawan`)

**Tanggal:** 23 Desember 2026
**Status:** Spesifikasi implementasi (hasil analisis kode yang berjalan)
**Target pembaca:** AI lokal / developer yang akan mengimplementasikan atau memelihara halaman ini
**Cakupan:** frontend Vue 3 halaman Daftar Karyawan, endpoint backend yang dipanggilnya, aturan data, validasi, error handling, dan kriteria selesai

**Sumber kebenaran kode:**
- Frontend: `web/src/Pages/Admin/Employees/Karyawan/Index.vue`, `Components/WorkBaseEmployeeGrid.vue`, `Components/EmployeePlacementBoard.vue`, `Components/PlacementColumn.vue`, `Components/PlacementCard.vue`, `Components/ExportModal.vue`
- Store/komponen pendukung: `web/src/Stores/workBase.js`, `Stores/auth.js`, `Stores/permission.js`, `Stores/notification.js`, `composables/useApi.js`, `Components/PageTabs.vue`, `Components/Table/Pagination.vue`
- Routing: `web/src/router/index.js`, `web/src/Layouts/Admin/Sidebar.vue`
- Backend: `internal/modules/employees/module.go`, `employees.go`, `rows.go`, `query.go`, `helpers.go`, `crud.go`, `export.go`
- Domain: `internal/domain/period_employees.go`, `internal/domain/helpers.go`
- Dependensi lain: `internal/modules/org/workbases.go`, `internal/modules/payroll/module.go`, `internal/modules/payroll/periods.go`, `internal/auth/*`, `internal/httpx/respond.go`
- Skema: `internal/provision/sql/schema.sql`

> **Penting — jangan mengikuti dokumen lama secara mentah.**
> `docs/superpowers/specs/2026-12-04-daftar-karyawan-periode-payroll-design.md` dan beberapa komentar di `WorkBaseEmployeeGrid.vue` masih menyebut `periode_aktif = 1` dan rumus overlap lama. Implementasi yang berjalan sekarang memakai `domain.ActiveInPeriodPredicate` (lihat §3.3). PRD ini mengikuti kode saat ini.

---

## 1. Ringkasan Eksekutif

Halaman **Daftar Karyawan** adalah halaman Admin HR untuk melihat dan mengelola daftar karyawan per **work base** dalam satu instansi. Halaman ini bukan halaman CRUD penuh: tambah karyawan, import, edit, dan detail karyawan berada di halaman lain yang ditautkan dari halaman ini.

Halaman ini memiliki lima fungsi utama:

1. Menampilkan **tab per work base** (satu tab untuk setiap work base aktif) ditambah satu tab **Employee Placement** (papan penempatan kanban).
2. Menampilkan **daftar karyawan** dalam tab work base terpilih berupa kartu, lengkap dengan empat kartu statistik, pencarian, filter departemen, filter status kepegawaian, filter keaktifan pada periode payroll, dan pagination.
3. Menyediakan **dropdown periode payroll** yang mengubah Arti "Aktif di periode ini" dan baris riwayat kerja yang ditampilkan pada kartu. Periode terpilih disimpan di URL (`?period=PAY-YYYY-MM`).
4. Menyediakan aksi **Import**, **Export** (Excel 30 kolom), **Tambah Karyawan**, dan **PROFILE** (menuju detail karyawan).
5. Menyediakan **papan Employee Placement** untuk menempatkan karyawan yang belum punya penempatan ke work base, baik lewat drag-and-drop maupun pilih banyak lalu pindahkan, dengan penyimpanan hanya setelah konfirmasi.

Semua state navigasi penting hidup di URL:
- `?tab=CODE` — tab work base aktif atau `placement`.
- `?period=PAY-YYYY-MM` — periode payroll aktif.
- `?work_base=CODE` — format query lama yang dimigrasikan ke `?tab=CODE`.

---

## 2. Tujuan, Non-Goal, dan Anti-Goal

### 2.1 Tujuan implementasi

1. Halaman dapat dibuka oleh user yang punya akses `employees` scope `view`.
2. Menampilkan data karyawan yang benar sesuai work base, periode payroll, filter, dan pagination.
3. Menjaga definisi **Aktif di periode ini** sama persis dengan `domain.ActiveInPeriodPredicate` (overlap riwayat kerja dengan periode payroll, dengan aturan `+1 hari` pada tanggal mulai periode).
4. Menyediakan export Excel yang konsisten dengan template impor karyawan (`kolom A–AD`) dan dapat diimpor ulang.
5. Menyediakan papan penempatan yang aman: perubahan hanya tersimpan setelah konfirmasi; papan hanya untuk penempatan pertama; perpindahan work base setelah penempatan tercatat ditolak server.
6. Menghormati izin pengguna di frontend dan backend; user view-only tidak dapat mengubah penempatan atau mengakses aksi tulis.

### 2.2 Non-goal (tidak dikerjakan halaman ini)

- Bukan form tambah/edit karyawan. `Tambah Karyawan` hanya menavigasi ke `/admin/employees/create`; `PROFILE` menavigasi ke `/admin/employees/:id`.
- Bukan halaman Import Karyawan. `Import` hanya menavigasi ke `/admin/employees/import`.
- Tidak mengubah definisi karyawan aktif di modul lain (gaji, absensi, cuti, kasbon, laporan, dashboard).
- Tidak menambah atau mengubah tabel/skema database.
- Tidak mengubah mekanisme update aplikasi/installer.
- Tidak mengubah RBAC, nama permission, atau route guard selain yang sudah ditentukan di dokumen ini.
- Tidak menambahkan fitur baru seperti inline edit, hapus, sorting kolom, atau pemilihan multi-periode.

### 2.3 Anti-goal

- Jangan menampilkan seluruh karyawan lintas work base dalam satu daftar tanpa tab work base.
- Jangan memakai `employee_work_histories.periode_aktif` sebagai filter halaman ini; kode yang berjalan memakai `ActiveInPeriodPredicate` yang mengabaikan kolom tersebut.
- Jangan menambah toleransi 5 hari atau mengubah aturan `+1 hari` tanpa keputusan produk baru.
- Jangan membuka endpoint `/api/v1/employees/placement` atau endpoint tulis lain untuk user tanpa scope yang sesuai.
- Jangan membuat zip update manual atau menyentuh `dist/`, `.env`, `update-staging/` untuk pekerjaan halaman ini.

---

## 3. Istilah dan Aturan Domain

### 3.1 Istilah

| Istilah | Arti di aplikasi |
|---|---|
| **Work Base** | Lokasi/unit kerja di bawah satu cabang (`work_bases`). Menjadi tab dan cakupan daftar karyawan. |
| **Pay Period** | Periode payroll (`pay_periods`) dengan `start_date` dan `end_date`, kode `PAY-YYYY-MM`. |
| **Work History** | Baris riwayat penempatan/kepegawaian karyawan di `employee_work_histories`: work base, departemen, jabatan, status kepegawaian, tipe kontrak, siklus payroll, tanggal mulai/akhir, `tenure_start_date`, `periode_aktif`. |
| **Penempatan terakhir** | Baris work history dengan `start_date` terbesar, lalu `id` terbesar, untuk karyawan tersebut dan `deleted_at IS NULL`. |
| **Penempatan berjalan** | Baris work history terbaru yang `end_date IS NULL` (dipakai untuk fallback kartu/tab). |
| **Karyawan Periode (legacy)** | Keanggotaan di `employee_period_members` untuk `pay_period_id`. Hanya dipakai sebagai fallback bila `pay_period_id` tidak dikirim tetapi `is_active` dikirim. |
| **Aktif di periode ini** | Karyawan punya minimal satu baris `employee_work_histories` yang beririsan dengan periode payroll terpilih (lihat §3.3). |
| **Karyawan berakhir** | Kartu dianggap sudah keluar bila `employment_end_date` terisi ATAU `employment_status` ada di daftar terminal (`resign`, `fired`, `contract_end`, `retirement`, `death`, `other`). |
| **Akun aktif** | Kolom `employees.is_active`; status akun/record, **bukan** status kepegawaian. |

### 3.2 Sumber data utama

- Identitas karyawan: `employees` (`id`, `no_urut`, `employee_code`, `nip`, `nik`, `name`, `photo`, `is_active`).
- Profil: `employee_profiles` (`gender`, `email`, `phone`, `place_of_birth`, `date_of_birth`, `address`, bank, BPJS, PTKP, dsb.).
- Penempatan/riwayat: `employee_work_histories`.
- Master: `work_bases`, `departments`, `positions`.
- Periode: `pay_periods`.
- Konstanta label/warna: `konstanta` (`grup`, `kode`, `label`, `warna`, `urutan`, `is_active`).
- Keanggotaan periode legacy: `employee_period_members`.
- Export juga membaca: `employee_contracts`, `employee_salaries`, `employee_families`, `employee_profiles`.

### 3.3 Aturan "Aktif di periode ini" (kanonik, wajib persis)

Helper kanonik ada di `internal/domain/period_employees.go`:

```go
func ActiveInPeriodPredicate(employeeColumn, start, end string, workBaseID int64) (string, []any) {
    sub := []string{
        "wh.employee_id = " + employeeColumn,
        "wh.deleted_at IS NULL",
        "wh.start_date <= ?", // end
        "(COALESCE(wh.actual_end, wh.end_date) IS NULL OR COALESCE(wh.actual_end, wh.end_date) >= DATE_ADD(?, INTERVAL 1 DAY))", // start
    }
    args := []any{end, start}
    if workBaseID > 0 {
        sub = append(sub, "wh.work_base_id = ?")
        args = append(args, workBaseID)
    }
    return "EXISTS (SELECT 1 FROM employee_work_histories wh WHERE " + strings.Join(sub, " AND ") + ")", args
}
```

Aturan yang harus dipenuhi:

- Karyawan **aktif** jika `EXISTS` baris riwayat kerja yang:
  - `wh.employee_id = employees.id`
  - `wh.deleted_at IS NULL`
  - `wh.start_date <= pay_period.end_date`
  - `COALESCE(wh.actual_end, wh.end_date) IS NULL` **atau** `>= pay_period.start_date + 1 hari`
  - jika filter memakai work base (`workBaseID > 0`), `wh.work_base_id = workBaseID`.
- Karyawan **tidak aktif** adalah `NOT EXISTS (predikat yang sama)`. Karena memakai `NOT EXISTS`, karyawan tanpa baris riwayat yang cocok ikut masuk sebagai tidak aktif dalam cakupan penempatan terakhirnya.
- Kolom `periode_aktif` **tidak dipakai** pada predikat ini.
- Kolom `actual_end` mengalahkan `end_date` bila `actual_end` terisi (`COALESCE`).
- Karyawan yang berakhir tepat pada `pay_period.start_date` **tidak aktif** di periode itu; yang berakhir H+1 atau lebih **aktif**.
- Tanpa `pay_period_id` pada request, `is_active` memakai aturan **Karyawan Periode legacy** (`employee_period_members`), supaya pemanggil lain tidak berubah.

### 3.4 Aturan baris riwayat yang ditampilkan pada kartu daftar

Di `employees.index`:

- Bila `pay_period_id` (atau `period_id` legacy) > 0 dan periodenya valid:
  - cari baris riwayat dengan predikat overlap yang sama (yaitu `start_date <= period.end_date` dan `COALESCE(actual_end, end_date) >= period.start_date + 1 hari`), dibatasi work base aktif bila `workBaseID > 0`;
  - ambil baris terbaru (`start_date DESC, id DESC`) per karyawan;
  - bila tidak ada baris untuk karyawan itu, fallback ke baris **penempatan berjalan** (`end_date IS NULL`, terbaru) lalu ke **penempatan terakhir**.
- Bila tidak ada periode: pakai penempatan berjalan, lalu penempatan terakhir.
- Data yang diambil dari baris terpilih: `employment_status`, `contract_type`, `payroll_cycle`, `work_base_id`, `department_id`, `position_id`, `start_date` (menjadi `join_date`), `end_date`, `actual_end`, `tenure_start_date`.
- `employment_end_date` = `actual_end` bila ada; jika tidak, `end_date`; jika tidak ada keduanya, `null`.

### 3.5 Penempatan terakhir dan penempatan berjalan

- **Penempatan terakhir** (filter cakupan tab work base) di SQL:

```sql
EXISTS (
  SELECT 1 FROM employee_work_histories wh
  WHERE wh.employee_id = employees.id
    AND wh.deleted_at IS NULL
    AND (wh.start_date <= ? AND (wh.end_date IS NULL OR wh.end_date >= ?)) -- hanya jika period_start/period_end legacy dikirim
    AND wh.work_base_id = ? -- work base tab
    AND wh.department_id = ? -- jika filter departemen
    AND wh.employment_status = ? -- jika filter status
    AND NOT EXISTS (
      SELECT 1 FROM employee_work_histories newer
      WHERE newer.employee_id = wh.employee_id AND newer.deleted_at IS NULL
        AND (newer.start_date > wh.start_date
             OR (newer.start_date = wh.start_date AND newer.id > wh.id))
    )
)
```

Tanpa `period_start`/`period_end`, cakupan tab memakai klausa `NOT EXISTS` di atas (penempatan terakhir), sehingga karyawan yang sudah resign tetap muncul di work base tempat penempatan terakhirnya selama lolos filter keaktifan.

### 3.6 Akun aktif vs status kepegawaian

- `employees.is_active` = status akun/record. Dipakai di `GET /placement` untuk badge `Non-aktif` dan di stats `unplaced`.
- `employment_status` = status kepegawaian pada riwayat kerja (`permanent`, `contract`, `resign`, `fired`, dll.).
- `hasEnded(employee)` di frontend memakai `employment_end_date` atau `employment_status` terminal, bukan `employees.is_active`.

---

## 4. Arsitektur dan Peta File

### 4.1 Frontend

| File | Peran |
|---|---|
| `web/src/Pages/Admin/Employees/Karyawan/Index.vue` | Orkestrator halaman: memuat work base + periode payroll, membangun tab, membaca/menulis query URL, header/toolbar, memasang `WorkBaseEmployeeGrid`, `EmployeePlacementBoard`, `ExportModal`. |
| `web/src/Pages/Admin/Employees/Karyawan/Components/WorkBaseEmployeeGrid.vue` | Isi tab work base: 4 kartu statistik, search, 3 filter, tombol reset, daftar kartu karyawan, loading/empty state, pagination. |
| `web/src/Pages/Admin/Employees/Karyawan/Components/EmployeePlacementBoard.vue` | Papan penempatan: memuat `/employees/placement`, pencarian lokal, pilih semua/satuan/kolom, drag-and-drop lokal, bulk move, pending changes, konfirmasi, POST simpan, batal, refetch. |
| `web/src/Pages/Admin/Employees/Karyawan/Components/PlacementColumn.vue` | Satu kolom papan: header work base + checkbox pilih semua kolom, area drop, render kartu. |
| `web/src/Pages/Admin/Employees/Karyawan/Components/PlacementCard.vue` | Kartu karyawan ringkas di papan, checkbox, drag start, badge `Non-aktif`, kode karyawan. |
| `web/src/Pages/Admin/Employees/Karyawan/Components/ExportModal.vue` | Modal export 2 checkbox keaktifan + select status kepegawaian + unduh xlsx via `fetch` bertoken. |
| `web/src/Stores/workBase.js` | Memuat `GET /api/organization/work-bases?active_only=1`, menyediakan `activeItems`, `findByCode`, `hasTabs`, `hasMultipleWorkBases`. |
| `web/src/Stores/permission.js` | Pembungkus `can`, `canView`, `canCreate`, `canUpdate`, `canDelete` dari `auth` (scopes). |
| `web/src/Stores/auth.js` | User, token, permissions legacy, scopes V/C/U/D, `isSuperadmin`, `can`, `canView`, `canCreate`, dll. |
| `web/src/Stores/notification.js` | Toast `addNotification(message, type)`, `success/error/warning/info`. |
| `web/src/composables/useApi.js` | Semua request JSON lewat `api()`/`useApi()`. Bearer token, redirect 401, ekstraksi pesan error. |
| `web/src/Components/PageTabs.vue` | Pita tab yang bisa terikat ke query URL (`query="tab"`), normalisasi tab pertama, navigasi keyboard. |
| `web/src/Components/Table/Pagination.vue` | Pagination: menampilkan rentang data dan tombol halaman; emit `page-change`. |
| `web/src/router/index.js` | Route `/admin/employees/daftar-karyawan` (name `employees`), alias `/admin/employees`, guard scope resource. |
| `web/src/Layouts/Admin/Sidebar.vue` | Menu `Data Karyawan > Daftar Karyawan`; visibilitas berdasarkan permission & hidden menus. |

Halaman terkait yang ditautkan (bukan bagian komponen halaman ini):
- `web/src/Pages/Admin/Employees/Karyawan/Create.vue` — wizard tambah karyawan (`/admin/employees/create`).
- `web/src/Pages/Admin/Employees/Karyawan/Show.vue` — detail karyawan (`/admin/employees/:id`).
- `web/src/Pages/Admin/Employees/Import.vue` — import karyawan (`/admin/employees/import`).

### 4.2 Backend

| File | Peran |
|---|---|
| `internal/modules/employees/module.go` | Registrasi route `/api/v1/employees*` dan middleware permission. Route statis didaftarkan sebelum wildcard `{employee}`. |
| `internal/modules/employees/employees.go` | `listFilters`, `placementFilters` (validasi query), `applyFilters` (query builder), `index`, `stats`, `options`, `show`, `detailResource`, `listResource`. |
| `internal/modules/employees/rows.go` | Struct `employeeRow`, `workRow`, `historiesFor`, `historiesForPeriod`, pemetaan nama departemen/posisi/work base/profil. |
| `internal/modules/employees/query.go` | `gormQuery` builder (`where`, `args`, `count`). |
| `internal/modules/employees/helpers.go` | Parser payload/query, validasi, `paginator`, `photoURL`, validasi tanggal, utilitas. |
| `internal/modules/employees/crud.go` | `store`, `update`, `destroy`, `toggleStatus`, `placementIndex`, `placementStore`, `applyPlacement`. |
| `internal/modules/employees/export.go` | `export` xlsx 30 kolom, layout cetak, query data pendukung. |
| `internal/domain/period_employees.go` | `ActiveInPeriodPredicate`, `ActiveEmployeesInPeriod`, `PeriodMembersForWorkBase`. |
| `internal/domain/helpers.go` | `SyncActivePeriod` (menandai baris riwayat terbaru `periode_aktif = 1`, sisanya 0). |
| `internal/modules/org/workbases.go` | `GET /api/organization/work-bases` dan `/options`. |
| `internal/modules/payroll/module.go`, `periods.go` | `GET /api/v1/payroll/periods` (dropdown periode). |
| `internal/auth/middleware.go`, `scope.go`, `catalog.go`, `scopes_store.go` | Middleware `RequireAuth`, `RequireView/Create/Update/Delete`, `RequireManagementReadOnly`, scope V/C/U/D. |
| `internal/httpx/respond.go` | Bentuk respons JSON: `{"data": ...}`, `{"message": ...}`, validasi `{"message","errors"}`. |

### 4.3 Diagram alur sederhana

```
Browser /admin/employees/daftar-karyawan
  │
  ├─ GET /api/organization/work-bases?active_only=1      (workBase store → tab)
  ├─ GET /api/v1/payroll/periods                         (jika permission.can('view payroll'))
  │
  ├─ tab work base aktif
  │    ├─ GET /api/v1/employees/options                  (departemen + status kepegawaian)
  │    ├─ GET /api/v1/employees?...                       (daftar + meta pagination)
  │    └─ GET /api/v1/employees/stats?...                 (4 kartu statistik)
  │
  ├─ tab Employee Placement
  │    └─ GET /api/v1/employees/placement                 (kolom + semua karyawan)
  │         └─ POST /api/v1/employees/placement           (hanya setelah konfirmasi simpan)
  │
  └─ aksi
       ├─ Import  → /admin/employees/import
       ├─ Export  → GET /api/v1/employees/export?...      (xlsx)
       ├─ Tambah  → /admin/employees/create
       └─ PROFILE → /admin/employees/:id
```

---

## 5. Route, Akses, dan Permission

### 5.1 Route frontend

| Item | Nilai |
|---|---|
| Path | `/admin/employees/daftar-karyawan` |
| Name | `employees` |
| Komponen | `Pages/Admin/Employees/Karyawan/Index.vue` |
| Meta | `{ title: 'Daftar Karyawan', resource: 'employees' }` |
| Alias lama | `/admin/employees` redirect ke `/admin/employees/daftar-karyawan` |
| Parent | `/admin` (`RootLayout`) → child `AdminLayout`, `requiresAuth: true`, `requiresAdmin: true` |
| Guard | `router.beforeEach`: fetch user, cek `canAccessAdmin`, lalu `auth.canView('employees')` (scope V resource `employees`). Gagal → `auth.homePath`. |

Menu sidebar:
- Item `Data Karyawan > Daftar Karyawan` dengan route yang sama, dicek dengan `permission.can('view employees')` (legacy) dan bisa disembunyikan lewat `/api/v1/settings/sidebar-hidden-menus`.

### 5.2 Matriks permission halaman

| Aksi / bagian | Frontend check | Backend guard |
|---|---|---|
| Buka halaman | Route guard `auth.canView('employees')` | — |
| Fetch daftar, stats, options, placement GET, detail | tidak dicek eksplisit di komponen; halaman sudah lolos guard | `RequireAuth` + `RequireManagementReadOnly` + `RequireView("employees")` |
| Fetch work base untuk tab | tidak dicek eksplisit; jika gagal/tanpa izin store kosong | `RequireView("work_bases")` di `/api/organization/work-bases` |
| Fetch periode payroll | `permission.can('view payroll')` (legacy string; superadmin true) | `RequireAnyResourceScope` view untuk salah satu `payroll_periods`, `payroll_records`, `payroll_payslips`, `payroll_thr`, `payroll_configs`, `payroll_export` |
| Tombol Import | `disabled = !permission.canCreate('employees')` (scope C) | route `/admin/employees/import` meta resource `employees` scope `create`; endpoint import `RequireCreate("employees")` |
| Tombol Export | `disabled = !permission.canView('employees')` (scope V) | `GET /api/v1/employees/export` → `RequireView("employees")` |
| Tombol Tambah Karyawan | `disabled = !permission.canCreate('employees')` (scope C) | route create meta scope `create`; `POST /api/v1/employees` → `RequireCreate("employees")` |
| Tab/board Placement — lihat | halaman sudah view | `GET /api/v1/employees/placement` → `RequireView("employees")` |
| Tab/board Placement — edit/simpan | `canEdit = permission.canUpdate('employees')` (scope U); drag, checkbox, tombol simpan disembunyikan/nonaktif bila false | `POST /api/v1/employees/placement` → `RequireUpdate("employees")` |
| User role `management` | UI tetap mengikuti scope-nya | `RequireManagementReadOnly` menolak semua method non-GET/HEAD/OPTIONS dengan 403 `"Management hanya memiliki akses baca."` (kecuali superadmin) |

Catatan penting:
- `permission.can('view payroll')` membaca `user.permissions` (legacy). Backend `/periods` memakai scopes. Bila user diberi scope `payroll_periods`/`payroll_records` tanpa string legacy `view payroll`, dropdown periode tidak dimuat. Ini perilaku saat ini; jangan diubah tanpa keputusan produk.
- `superadmin` selalu lolos `auth.can`, `auth.canView`, `auth.canScope`, dan semua backend scope guard.
- Frontend tidak menyimpan daftar role→permission; semuanya dari `/api/user` (`permissions` dan `scopes`).

---

## 6. Skema Data dan Relasi

Tabel relevan (kolom utama; kolom timestamp/audit/foreign key lengkap ada di `internal/provision/sql/schema.sql`).

### 6.1 `employees`

| Kolom | Tipe | Catatan |
|---|---|---|
| `id` | bigint unsigned PK | |
| `no_urut` | int nullable | urutan tampil; `ORDER BY no_urut ASC, name ASC` |
| `uuid` | char(36) unique | |
| `user_id` | bigint nullable | akun login terkait |
| `employee_code` | varchar(255) unique | kode karyawan internal |
| `nip` | varchar(255) unique nullable | |
| `nik` | varchar(16) unique nullable | |
| `name` | varchar(200) | |
| `photo` | varchar(255) nullable | path relatif; URL `/storage/<path>` |
| `is_active` | tinyint(1) default 1 | status akun/record, bukan status kepegawaian |
| `created_at`, `updated_at`, `deleted_at` | timestamp | soft delete |

### 6.2 `employee_profiles`

Satu baris per karyawan (`employee_id` unique): `gender` (`L`/`P`), `place_of_birth`, `date_of_birth`, `religion`, `blood_type`, `marital_status`, `address`, `postal_code`, `phone`, `email`, `npwp`, `has_npwp`, `ptkp`, `bpjs_ketenagakerjaan`, `bpjs_kesehatan`, `bank_name`, `bank_account_number`, `bank_account_name`, `bank_cabang`, timestamp, `deleted_at`.

### 6.3 `employee_work_histories`

| Kolom | Catatan |
|---|---|
| `id`, `uuid`, `employee_id` | |
| `company_id`, `work_base_id`, `department_id`, `position_id`, `salary_grade_id` | FK nullable |
| `employment_status` | kode konstanta `employment_status` (mis. `permanent`, `contract`, `resign`, `fired`) |
| `contract_type` | kode konstanta `contract_type` (mis. `pkwtt`, `pkwt`) |
| `payroll_cycle` | kode konstanta `payroll_cycle` |
| `start_date` | date, wajib |
| `end_date` | date nullable; `NULL` = periode berjalan |
| `actual_end` | date nullable; mengalahkan `end_date` untuk keaktifan |
| `periode_aktif` | tinyint(1) default 0; dikelola `SyncActivePeriod`; **tidak dipakai** filter Daftar Karyawan |
| `tenure_start_date` | date nullable; acuan masa kerja |
| `change_reason` | kode konstanta |
| `notes`, `created_by`, `updated_by`, `created_at`, `updated_at`, `deleted_at` | |

### 6.4 `work_bases`

`id`, `uuid`, `branch_id` (snapshot identitas; bukan dimensi payroll), `code` (unik per branch, immutable), `name`, `type`, `address`, `timezone`, `is_primary`, `is_active`, `sort_order`, audit, `deleted_at`.

### 6.5 `pay_periods`

`id`, `uuid`, `name`, `period_year`, `period_month` (unik per tahun+bulan), `status` enum `active`/`inactive`, `start_date`, `end_date`, `tanggal_penggajian`, `is_split`, `system_setting_id`, audit, `deleted_at`.

### 6.6 `employee_period_members`

Dipakai hanya fallback "Karyawan Periode" legacy: `id`, `uuid`, `employee_id`, `pay_period_id`, `work_base_id`, `groups` JSON, `salary_snapshot` JSON, `manual_insentif`, `pot_bank`, `revisi`, audit. Tidak diubah halaman Daftar Karyawan.

### 6.7 `departments`, `positions`, `konstanta`

- `departments`: `id`, `name`, `is_active`, `deleted_at`.
- `positions`: `id`, `name`, `is_active`, `deleted_at`.
- `konstanta`: `grup`, `kode`, `label`, `warna`, `urutan`, `is_active`. Label/warna tetap dipakai untuk kode historis meski `is_active=0`; dropdown hanya kode aktif.

---

## 7. State URL dan Siklus Hidup Halaman

### 7.1 Parameter query URL

| Query | Nilai | Sumber kebenaran | Perilaku |
|---|---|---|---|
| `tab` | kode work base (mis. `BASE-01`) atau `placement` | URL | Tab aktif. Jika tidak ada/tidak valid, `PageTabs` menormalkan ke tab pertama (work base pertama atau `placement` jika tidak ada work base). |
| `period` | kode periode `PAY-YYYY-MM` | URL | Periode payroll terpilih. Jika tidak valid/tidak dikenal, fallback ke periode default lalu URL ditulis ulang. |
| `work_base` | kode work base lama | URL (legacy) | Saat halaman dimuat, jika ada dan tidak ada `tab`, diarahkan ke `?tab=CODE` dan `work_base` dihapus. |

Navigasi tab dan periode memakai `router.replace({ query: { ...route.query, ... } })`, sehingga query lain tidak hilang.

### 7.2 Urutan inisialisasi (wajib diikuti agar tidak salah tab)

```
Index.vue setup
  ready = false
  tabs = computed(() => {
    if (!ready) return []
    activeItems.map(item => { key: item.code, label: `${item.code} · ${item.name}`, icon: 'bx bx-map-pin' })
    + { key: 'placement', label: 'Employee Placement', icon: 'bx bx-move' }
  })
  activeKey = query.tab if valid in tabs else tabs[0]?.key ?? null
  isPlacement = activeKey === 'placement'
  activeWorkBase = workBase.findByCode(activeKey)

onMounted:
  await Promise.all([ workBase.fetch(), loadPeriods() ])
  ready = true
  // setelah ready, PageTabs watch menormalkan ?tab
  // lalu migrasi legacy: jika route.query.work_base && !route.query.tab:
  //   router.replace({ query: { ...route.query, tab: legacy, work_base: undefined } })
```

Alasan `ready` penting:
- Sebelum `ready`, `PageTabs` tidak dirender (`v-if="items.length"`), sehingga tidak ada normalisasi URL dini ke tab `placement`.
- Setelah `ready`, `tabs` berisi semua work base + placement, baru `PageTabs` boleh menormalkan `?tab`.
- Grid dipasang hanya jika `!isPlacement && ready && activeWorkBase?.id`; board dipasang jika `isPlacement`.

Urutan pemuatan data:
1. `workBase.fetch()` → `GET /api/organization/work-bases?active_only=1` (store `loaded` flag; hanya sekali).
2. `loadPeriods()`:
   - jika `!permission.can('view payroll')` → langsung return, `payPeriods = []`, tidak ada request, tidak ada toast.
   - jika punya → `GET /api/v1/payroll/periods`; sukses isi `payPeriods = res.data || []`; gagal `payPeriods = []` + toast error `"Gagal memuat periode payroll."` (pesan error server bila ada).
3. Setelah `ready`, komponen aktif memuat datanya sendiri:
   - grid: `fetchOptions()`, `fetchEmployees()`, `fetchStats()` saat mounted.
   - board: `fetchBoard()` saat mounted.

### 7.3 Logika pemilihan periode payroll

```js
const queriedPeriodCode = computed(() => {
  const raw = route.query.period
  const value = Array.isArray(raw) ? raw[0] : raw
  return typeof value === 'string' && value !== '' ? value : null
})

const selectedPeriod = computed(() => {
  const code = queriedPeriodCode.value
  if (!code) return null
  return payPeriods.value.find(p => p.period_code === code) ?? null
})

const defaultPeriodItem = computed(() => {
  const today = new Date().toISOString().slice(0, 10)
  return payPeriods.value.find(p => p.start_date <= today && p.end_date >= today)
      ?? payPeriods.value.find(p => p.start_date <= today)
      ?? payPeriods.value[0]
      ?? null
})

const effectivePeriod = computed(() => selectedPeriod.value ?? defaultPeriodItem.value)

const periodModel = computed({
  get: () => effectivePeriod.value?.id ?? '',
  set: (id) => {
    const period = payPeriods.value.find(p => p.id === Number(id))
    router.replace({ query: { ...route.query, period: period?.period_code || undefined } })
  },
})
```

Aturan:
- Dropdown hanya tampil jika `!isPlacement && payPeriods.length > 0`.
- Opsi menampilkan `{{ p.name }} · {{ p.date_range }}`; value = `p.id`.
- Setelah `loadPeriods` selesai, jika `selectedPeriod` null dan `effectivePeriod` ada, URL selalu dinormalkan ke `?period=fallback.period_code`.
- `WorkBaseEmployeeGrid` menerima `:pay-period-id="effectivePeriod?.id ?? null"` (bukan `selectedPeriod`), supaya request pertama tidak menunggu `router.replace` asinkron.
- Jika tidak ada periode atau tanpa izin: `payPeriods=[]`, dropdown tersembunyi, grid tidak mengirim `pay_period_id`; filter `is_active` jatuh ke aturan legacy `employee_period_members`.
- `ExportModal` menerima `:pay-period-id="isPlacement ? null : effectivePeriod?.id ?? null"`.
- Ganti periode tidak me-reset filter departemen/status/kepegawaian; hanya reset `currentPage = 1` lalu `fetchEmployees()` + `fetchStats()`.

### 7.4 Logika tab

```js
const tabs = computed(() => {
  if (!ready.value) return []
  const items = workBase.activeItems.map(item => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
  items.push({ key: 'placement', label: 'Employee Placement', icon: 'bx bx-move' })
  return items
})

const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw
  if (value && tabs.value.some(tab => tab.key === value)) return value
  return tabs.value[0]?.key ?? null
})
```

- `PageTabs` diberi `:tabs="tabs" :query="'tab'" variant="strip"`.
- `PageTabs` memanggil `router.replace({ query: { ...route.query, tab: item.key } })` saat klik tab atau saat normalisasi tab pertama.
- Jika tidak ada work base aktif, `tabs` hanya berisi `placement`; halaman terbuka di board.
- Jika `workBase.fetch` gagal/403, store menelan error (`items=[]`) tanpa toast; halaman jatuh ke tab `placement`.

---

## 8. Proses-proses di Halaman

### 8.1 Memuat tab work base dan header

**Pemicu:** halaman dibuka atau refresh.

**Frontend:**
- `workBase.fetch()` memanggil `GET /api/organization/work-bases?active_only=1`.
- `activeItems` = item dengan `is_active !== false`; API sudah memfilter `active_only=1`, jadi semua item dari API aktif.
- Tab label: `${code} · ${name}` dengan ikon `bx bx-map-pin`.
- Judul halaman: `<h1 class="ui-page-title">Daftar Karyawan</h1>`.
- Subjudul:
  - tab `placement` → `Atur penempatan karyawan ke tiap work base`
  - tab work base dengan label → `Karyawan yang berpenempatan di ${CODE} — ${NAME}`
  - fallback (belum ada tab work base) → `Kelola data karyawan per work base`

**Tombol toolbar (urutan):**
1. Dropdown periode payroll (jika `!isPlacement && payPeriods.length`), kelas `mr-auto`.
2. `Import` (`variant="secondary"`, ikon `IconUpload`) → `router.push('/admin/employees/import')`; disabled jika `!permission.canCreate('employees')`.
3. `Export` (`variant="secondary"`, ikon `IconDownload`) → `exportOpen = true`; disabled jika `!permission.canView('employees')`.
4. `Tambah Karyawan` (`variant="primary"`, ikon `IconPlus`) → `router.push('/admin/employees/create')`; disabled jika `!permission.canCreate('employees')`.

### 8.2 Pindah tab work base

**Pemicu:** klik tab di `PageTabs`.

**Langkah:**
1. `PageTabs` menulis `?tab=CODE` (replace) dan emit `change`.
2. `Index.vue` `activeKey` berubah; `isPlacement` false; `activeWorkBase = workBase.findByCode(activeKey)`.
3. `WorkBaseEmployeeGrid` menerima prop `workBaseId` baru. Komponen di-reuse (tanpa `:key`), watcher `props.workBaseId` menjalankan:
   ```js
   currentPage.value = 1
   resetFilters(false)   // search='', department='', status='1', employmentStatus=''
   fetchEmployees()
   fetchStats()
   ```
4. `resetFilters(false)` tidak memanggil fetch sendiri; watcher hanya memanggil `fetchEmployees`/`fetchStats` sekali (kecuali efek samping debounce search bila `searchQuery` sebelumnya tidak kosong — lihat §16).
5. Jika berpindah dari tab work base ke `placement`, grid di-unmount dan `EmployeePlacementBoard` di-mount (memanggil `fetchBoard`). Sebaliknya saat kembali ke work base, grid di-mount ulang dengan filter default (`filterStatus='1'`).
6. Query `period` tetap dipertahankan saat pindah tab.

**Backend:** tidak ada request tambahan selain `GET /api/v1/employees` + `/stats` dengan `work_base_id` baru dan `pay_period_id` yang sama (jika ada).

### 8.3 Memuat daftar karyawan tab work base

**Pemicu:** grid mounted, filter berubah, periode berubah, tab berubah, pagination berubah.

**Request frontend (`WorkBaseEmployeeGrid.fetchEmployees`):**

```
GET /api/v1/employees
  ?work_base_id=<id>
  [&pay_period_id=<id>]
  &page=<currentPage>
  [&search=<searchQuery>]
  [&department_id=<id>]
  [&employment_status=<kode>]
  [&is_active=1|0]        // hanya jika filterStatus !== ''
```

- `baseParams()` hanya menambahkan `work_base_id` dan `pay_period_id` bila truthy.
- `page` selalu dikirim; `per_page` tidak dikirim → default backend 15.
- Default filter: `filterStatus = '1'` (`Aktif di periode ini`).
- Saat request berjalan `loading=true`, tampil spinner dan teks `Memuat data karyawan...`.
- Sukses: `employees = res.data || []`; `pagination = res.meta || {}`.
- Gagal: `employees = []`, toast error `e.message || 'Gagal memuat data karyawan.'`; state loading selesai → tampil empty state (bukan halaman error khusus).

**Alur backend (`handler.index`):**

1. `placementFilters(r, w)` memvalidasi dan membentuk `listFilters`:
   - `work_base_id` (parse int) wajib kecuali `all_work_bases` truthy (`1/true/on/yes`).
   - `work_base_id` harus ada di `work_bases`.
   - `department_id` harus ada di `departments` bila > 0.
   - `period_start`/`period_end` valid date dan `period_end >= period_start`.
   - `period_id` (legacy) valid & ada di `pay_periods` non-deleted.
   - `pay_period_id` valid & ada di `pay_periods` non-deleted (selain itu 422).
   - `is_active`/`account_active` dibaca `boolPtrParam` (`0` → false pointer, `1/true/on/yes` → true pointer; kosong/tidak ada → nil).
   - `search` di-trim.
   - Validasi gagal → HTTP 422 `{message, errors: {field: [pesan]}}`.
2. `applyFilters(f)` membangun `gormQuery` (`employees.deleted_at IS NULL` + predikat scope + `is_active` + `search`).
3. `parsePageParams(r, 15)`: `page < 1` → 1; `per_page < 1` → 15; `per_page > 100` → 100.
4. Hitung `total := q.count(db)`.
5. Ambil baris halaman:
   ```sql
   SELECT employees.id, uuid, user_id, employee_code, nip, nik, name, photo, no_urut, is_active
   FROM employees
   WHERE <q.sql()>
   ORDER BY employees.no_urut ASC, employees.name ASC
   LIMIT ? OFFSET ?
   ```
   offset = `(page - 1) * perPage`.
6. Ambil `historiesFor(ids)` → map `latest` (terbaru `start_date DESC, id DESC`) dan `active` (baris terbaru dengan `end_date == ""`).
7. Bila `pay_period_id` (atau `period_id` legacy) > 0: `historiesForPeriod(ids, start, end, f.workBaseID)` — baris overlap terbaru per karyawan; bila period tidak valid tidak ada periodRows.
8. Untuk setiap row pilih history:
   - `periodRows[id]` jika ada;
   - else `active[id]`;
   - else `latest[id]`.
9. Muat konstanta, nama departemen, nama posisi, work base, profil; bentuk `listResource` (lihat §9.3).
10. Kembalikan envelope `{data, links, meta}` dengan `meta` pagination + `membership` legacy.

**Penentuan baris yang ditampilkan (penting):**
- Dengan periode: baris yang beririsan dengan periode (bukan selalu baris terakhir). Contoh: karyawan punya riwayat Juni–Juli (`pkwt`, contract) dan Agustus–sekarang (`pkwtt`, permanent). Saat `pay_period_id` = periode Juli, kartu menampilkan baris Juni–Juli (`contract_type=pkwt`, `employment_status=contract`, `join_date=2099-06-01`).
- Bila tidak ada baris periode untuk karyawan itu, fallback ke baris aktif/terakhir.

### 8.4 Kartu statistik

**Pemicu:** mount grid, ganti tab work base, ganti periode, ganti filter (watch `[filterDepartment, filterStatus, filterEmploymentStatus]`). Search tidak memicu stats.

**Request (`statsParams`):**

```
GET /api/v1/employees/stats
  ?work_base_id=<id>
  [&pay_period_id=<id>]
  [&is_active=1|0]     // hanya jika filterStatus !== ''
```

Perhatikan: **tidak** mengirim `search`, `department_id`, `employment_status`. Jadi kartu statistik hanya mengikuti work base, periode, dan filter status (`Aktif/Tidak aktif/Semua`).

**Respons:** `{ "data": { "total": n, "active": n, "permanent": n, "contract": n, "unplaced": n } }`.

**Arti di UI:**
| Kartu | Field | Label | Warna/ikon |
|---|---|---|---|
| Total Karyawan | `total` | Total Karyawan | `bx-group` |
| Karyawan Aktif | `active` | Karyawan Aktif | emerald `bx-user-check` |
| Karyawan Tetap | `permanent` | Karyawan Tetap | blue `bx-badge-check` |
| Karyawan Kontrak | `contract` | Karyawan Kontrak | amber `bx-time` |

**Logika backend `stats`:**
- `total` = hitung `applyFilters(f)` (f apa adanya, termasuk `is_active` dari query).
- `active` = hanya dihitung bila `f.isActive == nil || *f.isActive`: salin f, set `isActive = true`, hitung. Bila filter `is_active=0`, `active = 0`.
- `permanent` = hitung dengan `employment_status = "permanent"` (menimpa filter employment_status) + filter lain.
- `contract` = hitung dengan `employment_status = "contract"` + filter lain.
- `unplaced` = hitung semua `employees` non-deleted dengan `is_active=1` dan tidak punya work history terbuka (`end_date IS NULL` dan `work_base_id IS NOT NULL`). **Tidak ditampilkan** di halaman ini.

Konsekuensi kombinasi filter status:
- `Aktif`: total = active; permanent/contract dihitung dari himpunan aktif.
- `Tidak aktif`: total = jumlah nonaktif; active = 0; permanent/contract dihitung dari himpunan nonaktif.
- `Semua` (`filterStatus=''`, `is_active` tidak dikirim): total semua; active = yang aktif periode; permanent/contract = semua yang berstatus itu tanpa saringan aktif.

### 8.5 Filter, pencarian, dan reset

**Kontrol toolbar filter (dalam `BaseCard padding="p-2"`):**
1. Search input `v-model="searchQuery"` placeholder `"Cari nama, NIK, atau email..."`, kelas `ui-input ui-input-icon`, ikon `bx-search`.
2. Select departemen `v-model="filterDepartment"` opsi pertama `"Semua Bagian"` value `""`, opsi dari `departments`.
3. Select status kepegawaian `v-model="filterEmploymentStatus"` opsi pertama `"Semua Status"` value `""`, opsi dari `employmentStatusOptions`.
4. Select keaktifan `v-model="filterStatus"`:
   - `"1"` → `Aktif di periode ini` (default)
   - `"0"` → `Tidak aktif di periode ini`
   - `""` → `Semua (tanpa saringan periode)`
5. Tombol ikon `BaseButton variant="ghost"` dengan ikon `bx-filter-alt`, title `"Reset Filter"`, klik `resetFilters()`.

**Watcher:**
- `searchQuery`: debounce 400 ms (`searchTimeout` dibersihkan setiap perubahan); setelah timeout `currentPage = 1; fetchEmployees()` **(tidak memanggil `fetchStats`)`.
- `[filterDepartment, filterStatus, filterEmploymentStatus]`: langsung `currentPage = 1; fetchEmployees(); fetchStats()`.
- `props.workBaseId`: `currentPage = 1; resetFilters(false); fetchEmployees(); fetchStats()`.
- `props.payPeriodId`: `currentPage = 1; fetchEmployees(); fetchStats()`.

**`resetFilters(refetch = true)`:**
```js
searchQuery.value = ''
filterDepartment.value = ''
filterStatus.value = '1'
filterEmploymentStatus.value = ''
currentPage.value = 1
if (refetch) fetchEmployees()
```
Reset mempertahankan tab aktif dan periode; hanya mengembalikan filter ke default `Aktif` dan halaman 1.

**Semantik backend tiap parameter:**

| Parameter | Efek query |
|---|---|
| `search` | `(employees.name LIKE ? OR employee_code LIKE ? OR nip LIKE ? OR nik LIKE ?)` dengan `%term%`. **Tidak mencari email/telepon** meski placeholder menyebut email. |
| `department_id` | Cek `wh.department_id = ?` pada baris penempatan terakhir (atau baris yang overlap bila `period_start`/`period_end` legacy dikirim). |
| `employment_status` | Cek `wh.employment_status = ?` pada baris penempatan terakhir; tidak divalidasi terhadap konstanta (string apa pun dikirim apa adanya). |
| `is_active` dengan `pay_period_id` | `EXISTS / NOT EXISTS` predikat kanonik §3.3 dengan `work_base_id` bila >0. |
| `is_active` tanpa `pay_period_id` | Aturan Karyawan Periode legacy (`effectiveMembership`): pakai `employee_period_members`; jika belum ada `pay_periods` sama sekali, `is_active=1` tidak menambah filter (semua dianggap aktif) dan `is_active=0` menghasilkan `1=0`. |
| `all_work_bases=1` | Tidak wajib `work_base_id`; predikat aktif tanpa syarat work base. |
| `pay_period_id` tanpa `is_active` | Tidak memfilter daftar; hanya memengaruhi baris riwayat yang ditampilkan pada kartu (§3.4). |
| `period_start`/`period_end` (legacy) | Scope penempatan memakai overlap rentang tanggal, bukan penempatan terakhir. |

### 8.6 Pagination

- `WorkBaseEmployeeGrid` memakai komponen `Pagination` dengan prop:
  `current-page="pagination.current_page ?? 1"`, `total-pages="pagination.last_page ?? 1"`, `total="pagination.total ?? 0"`, `per-page="pagination.per_page ?? 15"`.
- `Pagination` menampilkan `"Menampilkan {from} - {to} dari {total} data"` bila `total > 0`.
- Klik halaman → emit `page-change(page)` → `handlePageChange(page)` → `currentPage = page; fetchEmployees()`.
- `Pagination` hanya dirender jika `employees.length > 0`; empty state tidak menampilkan pagination.
- Perubahan filter/tab/periode selalu reset `currentPage = 1`.

### 8.7 Kartu karyawan dan tombol PROFILE

**Tampilan kartu (grid 1 kolom; `xl:grid-cols-2`):**
- Kiri: foto `emp.photo_url` (object-cover) atau inisial nama (huruf pertama tiap kata, maksimal 1 huruf, uppercase); badge status di pojok foto:
  - `hasEnded(emp)` true → border merah, ikon `bx-power-off`, title `Sudah keluar` (+ tanggal bila `employment_end_date`);
  - false → border emerald, ikon `bx-check`, title `Masih bekerja`.
- Kanan:
  - Nama (`emp.name`, truncate), badge kode `emp.employee_code || 'Tanpa kode'`, jabatan `emp.position?.name || 'Tidak ada jabatan'`.
  - Tombol `PROFILE` (`variant="secondary" size="sm"`, ikon `bx-show`) → `router.push('/admin/employees/' + emp.id)`.
  - Baris kontak: `emp.email || '-'` (ikon `bx-envelope`), `emp.phone || '-'` (ikon `bx-phone`).
  - Footer:
    - `StatusBadge` dengan `emp.employment_status_label` dan `emp.employment_status_warna`;
    - bila `emp.contract_type_label` ada → `StatusBadge` `emp.contract_type_label` / `emp.contract_type_warna`;
    - bila `emp.employment_end_date` ada → teks `Keluar {formatDate(emp.employment_end_date)}` (title `Penempatan terakhir berakhir {tanggal}`);
    - else → `calculateMasaKerja(emp.tenure_start_date || emp.join_date)` dengan title `Acuan masa kerja {tanggal}` atau `Acuan masa kerja belum diisi`;
    - kanan: nama departemen `emp.department?.name` bila ada.

**Fungsi frontend:**
- `hasEnded(emp) = Boolean(emp.employment_end_date) || TERMINAL_STATUSES.includes(emp.employment_status)` dengan `TERMINAL_STATUSES = ['resign','fired','contract_end','retirement','death','other']`.
- `formatDate(value)`: jika kosong `'-'`; else `new Date(value + 'T00:00:00').toLocaleDateString('id-ID', { day:'2-digit', month:'short', year:'numeric' })`.
- `calculateMasaKerja(joinDate)`: jika kosong `'-'`; hitung selisih tahun/bulan/hari dari `joinDate` ke hari ini (koreksi hari negatif dengan jumlah hari bulan sebelumnya, bulan negatif → tahun-1/bulan+12); hasil `"X thn Y bln"` (hanya bagian > 0); jika tidak ada tahun/bulan → `"Baru bergabung"`.
- `getInitials(name)`: jika kosong `'?'`; ambil huruf pertama kata pertama uppercase (kode: `name.split(' ').map(n => n[0]).slice(0,1).join('').toUpperCase()`).

**Klik PROFILE:** halaman detail `Show.vue` memuat `GET /api/v1/employees/{id}` (lihat §9.9). Halaman ini tidak melakukan edit langsung.

### 8.8 Tombol Tambah Karyawan

- Hanya navigasi: `router.push('/admin/employees/create')`; disabled jika `!permission.canCreate('employees')`.
- Halaman tujuan (`Create.vue`) adalah wizard 4 langkah (Data Pribadi → Data Kepegawaian → Data Keluarga → Ringkasan) yang mengirim satu `FormData` ke `POST /api/v1/employees`; backend membuat `employees`, `employee_profiles`, `employee_work_histories` (initial, dengan `work_base_id` wajib), keluarga, dan `syncActivePeriod` dalam satu transaksi.
- Setelah sukses, `Create.vue` redirect ke `/admin/employees/{id}`; tombol Kembali di halaman create menuju `/admin/employees/daftar-karyawan`.
- Karyawan baru dengan `work_base_id` terisi akan muncul di tab work base tersebut (sesuai filter periode/keaktifan).

### 8.9 Tombol Import

- Hanya navigasi: `router.push('/admin/employees/import')`; disabled jika `!permission.canCreate('employees')`.
- Halaman `Import.vue` (di luar cakupan komponen ini) memiliki alur:
  1. `GET /api/v1/employees/import/columns?mode=legacy|karyawan-2026` untuk katalog kolom.
  2. `POST /api/v1/employees/import/preview` (multipart: `file`, `mode`) → hasil preview + token.
  3. `POST /api/v1/employees/import` body `{ token }` → menyimpan baris valid.
  4. Setelah simpan sukses, `router.push('/admin/employees/daftar-karyawan?tab=placement')`.
- Karyawan hasil import dibuat dengan `work_base_id = NULL` (lihat `import.go`), sehingga muncul di kolom `Belum Ditempatkan` pada papan penempatan untuk ditempatkan HR.

### 8.10 Tombol Export dan Modal Export

**Tombol:** `BaseButton variant="secondary"` `Export`; disabled jika `!permission.canView('employees')`; klik → `exportOpen = true`.

**Modal `ExportModal.vue`:**
- Prop: `show`, `workBaseId`, `workBaseLabel`, `payPeriodId`; emit `close`.
- Saat `show` berubah true: reset `onlyActive=false`, `onlyResign=false`, `employmentStatus=''`; jika `statusOptions` kosong panggil `GET /api/v1/employees/options` dan ambil `employment_statuses`.
- Isi modal:
  - teks bantuan: `"Berkas mengikuti template impor karyawan (kolom A–AD), jadi bisa diimpor kembali."` + cakupan: `Cakupan: work base <strong>{label}</strong>.` atau `Cakupan: seluruh work base.`
  - field `Keaktifan di Periode Payroll`: checkbox `Aktif di periode` (`onlyActive`) dan `Tidak aktif di periode` (`onlyResign`); bantuan `"Tanpa centang, atau keduanya dicentang, berarti semua karyawan tanpa terkecuali."`
  - field `Status Kepegawaian`: select `employmentStatus`, opsi pertama `"Semua status kepegawaian"` value `""`, opsi dari `statusOptions`.
  - footer: tombol `Batal` (emit close) dan `Export` (`variant="primary"`, loading `exporting`).
- Nilai prop dari halaman:
  - `workBaseId`: `isPlacement ? null : activeWorkBase?.id ?? null`
  - `workBaseLabel`: `isPlacement ? '' : activeWorkBaseLabel`
  - `payPeriodId`: `isPlacement ? null : effectivePeriod?.id ?? null`

**Parameter request export (`params()`):**
```js
if (props.workBaseId) query.set('work_base_id', props.workBaseId)
else query.set('all_work_bases', '1')
if (props.payPeriodId) query.set('pay_period_id', props.payPeriodId)
if (onlyActive !== onlyResign) query.set('is_active', onlyActive ? '1' : '0')
if (employmentStatus) query.set('employment_status', employmentStatus)
```
- XOR checkbox: hanya salah satu yang dicentang yang mengirim `is_active`; keduanya atau tidak satupun → tidak mengirim `is_active` (semua karyawan).
- Tab placement: mengirim `all_work_bases=1` dan tidak mengirim `pay_period_id`; bila checkbox keaktifan dicentang, backend memakai fallback Karyawan Periode legacy untuk semua work base.

**Proses unduh (`exportData`):**
1. Ambil token `localStorage.getItem('token')`.
2. `fetch('/api/v1/employees/export?' + params().toString(), { headers: { Authorization: 'Bearer ' + token } })` (sengaja raw `fetch` karena response biner, bukan JSON `useApi`).
3. Jika `!res.ok` → throw.
4. `blob = await res.blob()`; buat `URL.createObjectURL(blob)`; buat `<a>`; `href=url`; `download` dari header `Content-Disposition` regex `filename="?([^"]+)"?` atau fallback `data-karyawan-YYYY-MM-DD.xlsx`; append ke body; `link.click()`; remove; revoke; emit `close`.
5. Gagal → toast error `"Gagal mengunduh berkas data karyawan."`; `exporting=false`.

**Backend `GET /api/v1/employees/export`:**
- Guard: `RequireView("employees")`.
- Memakai `placementFilters` + `applyFilters` yang sama dengan daftar (tanpa pagination), urut `no_urut ASC, name ASC`.
- File Excel `.xlsx` satu sheet `Data Karyawan`, header 30 kolom A–AD (lihat §9.8), styling header biru `1F4E79`, border, freeze baris 1, autofilter, landscape A4 fit width, print title baris 1.
- Header respons:
  - `Content-Type: application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`
  - `Content-Disposition: attachment; filename="data-karyawan-YYYYMMDD-HHMMSS.xlsx"`
- Baris data memakai `active` (penempatan berjalan) fallback `latest` (penempatan terakhir) untuk `position`, `start_date`, `employment_status`, `payroll_cycle`; bukan `historiesForPeriod` (lihat catatan §16).

### 8.11 Papan Employee Placement

#### 8.11.1 Memuat papan

**Pemicu:** tab `placement` aktif → komponen `EmployeePlacementBoard` mounted.

**Request:** `GET /api/v1/employees/placement` (RequireView employees).

**Backend `placementIndex`:**
- Kolom = semua `work_bases` aktif (`is_active=1 AND deleted_at IS NULL`) urut `id`, dengan bentuk:
  ```json
  { "key": "<id string>", "work_base_id": 2, "code": "BASE-01", "name": "Pabrik", "is_primary": true }
  ```
  lalu ditambah kolom terakhir:
  ```json
  { "key": "unplaced", "work_base_id": null, "code": null, "name": "Belum Ditempatkan", "is_primary": false }
  ```
- Karyawan = semua `employees` non-deleted (termasuk non-aktif/resign) urut `no_urut ASC, name ASC`; tiap karyawan memakai riwayat `active` (end_date NULL terbuka) else `latest`; `placement_key` = string `work_base_id` bila ada, else `"unplaced"`.
- Field karyawan: `id`, `name`, `employee_code`, `nip`, `nik`, `photo_url`, `is_active`, `position_id`, `position_name`, `department_id`, `department_name`, `employment_status`, `employment_status_label`, `work_base_id`, `placement_key`.

**Frontend state setelah fetch:**
- `columns = res.data?.columns || []`
- `employees = res.data?.employees || []`
- reset `localPlacement = {}` dan `selectedIds = new Set()`.
- Gagal: `columns=[]`, `employees=[]`, toast error `e.message || 'Gagal memuat papan penempatan.'`.

#### 8.11.2 Pencarian, pilih, dan tampilan kolom

- `search` adalah state lokal; `visibleEmployees`:
  - jika search kosong → semua `employees`;
  - else filter case-insensitive `name`, `employee_code`, `nip`, `nik`, `position_name` mengandung term (trim + lowercase).
- `employeesByColumn`: kelompokkan `visibleEmployees` berdasarkan `effectiveKey(employee) = localPlacement[employee.id] ?? employee.placement_key`.
- `isSearching = search.trim() !== ''`.
- Tampilkan info `"Menampilkan X dari Y karyawan"` saat searching.
- Pilihan banyak (`selectedIds`):
  - checkbox `Pilih semua (N)` hanya saat `canEdit`; checked = `allVisibleSelected` (semua karyawan yang tampak terpilih), indeterminate = sebagian terpilih dan belum semua.
  - `toggleAllVisible`: jika semua tampak sudah dipilih → kosongkan; else pilih semua `visibleEmployees`.
  - `toggleOne(id)`: toggle satu id.
  - `toggleColumn(columnKey)`: toggle semua karyawan di kolom itu (yang tampak); jika semua sudah dipilih → hapus, else tambah semua.
  - `clearSelection`: kosongkan.
- Kolom `PlacementColumn`:
  - header menampilkan kode dan nama work base (atau `Belum Ditempatkan`), jumlah karyawan di kolom, checkbox pilih semua kolom bila `selectable`.
  - area drop dengan `@dragover.prevent` dan `@drop="handleDrop"`; `handleDrop` tidak emit bila `column.isUnplaced` (kolom `Belum Ditempatkan` bukan target drop).
  - empty text: jika `filtered` → `"Tidak ada yang cocok"`; else jika unplaced → `"Semua karyawan sudah ditempatkan"`; else `"Belum ada karyawan"`.
- `PlacementCard`:
  - `draggable` hanya bila `canEdit`; `@dragstart` emit id (`event.preventDefault()` bila tidak draggable).
  - checkbox hanya bila `selectable`; checked = `selectedIds.has(id)`.
  - tampilan foto/inisial, nama, jabatan/status/label `Tanpa jabatan`, badge `Non-aktif` bila `!employee.is_active`, kode karyawan.

#### 8.11.3 Drag-and-drop staging

- `draggedId` diset saat kartu mulai drag.
- `onDrop(columnKey)`:
  - reset `draggedId = null`;
  - abaikan `columnKey === 'unplaced'`;
  - abaikan jika tanpa `draggedId` atau `!canEdit`;
  - cari employee; jika `columnKey === employee.placement_key` → hapus override (`delete localPlacement[employeeId]`); else set `localPlacement = { ...localPlacement, [employeeId]: columnKey }`.
- Perubahan hanya di `localPlacement` (staging visual), belum ada request.
- `pendingChanges`: semua karyawan yang `effectiveKey !== placement_key`, mapping `{ employee, from: placement_key, to: effectiveKey }`.
- `hasChanges = pendingChanges.length > 0`.
- `confirmMessage`: dikelompokkan per target; `"Penempatan N karyawan akan diubah: X ke CODE — NAME, Y dilepas dari penempatan. Lanjutkan?"`.

#### 8.11.4 Pindahkan banyak (bulk move)

UI muncul bila `canEdit && selectedIds.size > 0`:
- teks `${selectedIds.size} dipilih`;
- select `bulkTarget` opsi `Pindahkan ke...` disabled + semua kolom kecuali `unplaced`;
- tombol `Pindahkan` disabled bila `!bulkTarget`;
- tombol `Kosongkan Pilihan`.

`applyBulkMove()`:
- return jika `!bulkTarget` atau `bulkTarget === 'unplaced'` atau `selectedIds.size === 0`;
- untuk setiap employee yang terpilih: jika `bulkTarget === employee.placement_key` → delete override; else set override `bulkTarget`; hitung `moved` (semua selected);
- set `localPlacement = next`; `clearSelection()`;
- toast info: `${moved} karyawan disiapkan pindah ke ${columnLabel(bulkTarget)}. Tekan Simpan Perubahan untuk menyimpan.`;

#### 8.11.5 Simpan perubahan

1. Tombol `Simpan Perubahan (N)` disabled bila `!hasChanges`; klik → `askSave()` membuka `ConfirmDialog` (`title="Simpan Penempatan"`, `confirm-text="Ya, Simpan"`, `cancel-text="Batal"`).
2. `saveChanges()`:
   - `saving=true`;
   - payload:
     ```json
     {
       "changes": [
         { "employee_id": 12, "work_base_id": 2 }
       ]
     }
     ```
     `work_base_id` = `to === 'unplaced' ? null : Number(to)` (namun UI tidak mengizinkan target unplaced).
   - `POST /api/v1/employees/placement` (RequireUpdate employees).
   - Respons sukses:
     ```json
     {
       "message": "Penempatan disimpan.",
       "data": {
         "summary": { "total": 1, "updated": 1, "created": 0, "unchanged": 0, "failed": 0 },
         "results": [ { "employee_id": 12, "status": "updated", "work_base_id": 2 } ]
       }
     }
     ```
   - Toast ringkasan: `"Penempatan disimpan: X diubah, Y periode dibuat, Z tidak berubah[, W gagal]."` (tipe `warning` jika `summary.failed > 0`, else `success`).
   - Jika ada `results` status `failed`: toast error `"Gagal: " + 3 pesan pertama dipisah " | "`.
   - Tutup confirm; `await fetchBoard()` (reset staging/selection dan muat ulang dari server).
   - Gagal request/HTTP: toast error `e.message || 'Gagal menyimpan penempatan.'`; confirm tetap terbuka (state `showConfirm` tidak diubah di catch).
   - `finally saving=false`.

#### 8.11.6 Batal perubahan

Tombol `Batalkan` tampil bila `hasChanges`; klik → `cancelChanges()`: `localPlacement = {}`, clear selection, toast info `"Perubahan penempatan dibatalkan."`.

#### 8.11.7 Aturan backend `POST /api/v1/employees/placement`

Guard: `RequireUpdate("employees")` + `RequireAuth` + `RequireManagementReadOnly`.

Validasi request (`placementStore`):
- `changes` harus array non-empty; jika tidak → 422 error field `changes` `"The changes field is required."`.
- Untuk setiap item:
  - `employee_id` harus ada di tabel `employees` (cek `exists`); jika tidak → 422 field `changes.<i>.employee_id`.
  - `work_base_id` jika ada dan tidak null harus ada di `work_bases`; jika tidak → 422 field `changes.<i>.work_base_id`.
  - Jika `work_base_id` absen/null → target nil (lolos validasi awal, tapi ditolak `applyPlacement`).
- Duplikat `employee_id`: yang dipakai adalah nilai terakhir; urutan proses mengikuti kemunculan pertama.
- Jika ada error validasi → JSON 422 `{message, errors}`.

Proses `applyPlacement(employeeID, target, actor)` per karyawan dalam transaksi:
1. `SELECT id, employee_code, name, is_active FROM employees WHERE id=? AND deleted_at IS NULL FOR UPDATE`; tidak ketemu → result `{status:"failed", message:"Karyawan tidak ditemukan."}`.
2. Jika target nil → failed `"Melepas penempatan tidak tersedia di Employee Placement. Pilih work base tujuan."`.
3. Cari apakah sudah pernah punya penempatan:
   ```sql
   SELECT id, work_base_id FROM employee_work_histories
   WHERE employee_id=? AND deleted_at IS NULL AND work_base_id IS NOT NULL
   ORDER BY start_date DESC, id DESC LIMIT 1 FOR UPDATE
   ```
   - Jika ada dan `work_base_id` sama dengan target → `{status:"unchanged", work_base_id: target}`.
   - Jika ada dan berbeda → failed `"Penempatan awal sudah tercatat. Perpindahan work base dilakukan lewat Pengelolaan Karyawan."`.
4. Jika belum pernah ditempatkan (tidak ada baris `work_base_id IS NOT NULL`):
   - Ambil baris riwayat terbaru:
     ```sql
     SELECT id FROM employee_work_histories
     WHERE employee_id=? AND deleted_at IS NULL
     ORDER BY (end_date IS NULL) DESC, start_date DESC, id DESC LIMIT 1 FOR UPDATE
     ```
   - Jika ada → `UPDATE employee_work_histories SET work_base_id=?, updated_by=?, updated_at=NOW() WHERE id=?`; status `"updated"`.
   - Jika tidak ada riwayat sama sekali → insert riwayat baru dengan:
     `uuid`, `employee_id`, `work_base_id=target`, `employment_status='contract'`, `start_date=today`, `end_date=NULL`, `tenure_start_date=today`, `change_reason='initial'`, `created_by/updated_by=actor`, timestamp; lalu `syncActivePeriod(tx, employeeID)`; status `"created"`.
5. Error transaksi → status `"failed"` dengan pesan error.
6. Ringkasan `summary`: `{total, updated, created, unchanged, failed}`; `results` berisi hasil per karyawan.

Catatan aturan:
- Transaksi memakai `FOR UPDATE` pada employee & riwayat untuk mencegah balapan.
- `syncActivePeriod` (`internal/domain/helpers.go`) menandai baris riwayat dengan `start_date/id` terbaru `periode_aktif=1`, semua baris lain `periode_aktif=0`.
- Papan ini hanya untuk penempatan pertama; perpindahan/pelepasan setelah pernah ditempatkan ditolak server. Frontend secara visual masih mengizinkan drag karyawan yang sudah ditempatkan, tetapi server mengembalikan `failed`.

### 8.12 Penanganan error dan sesi

`useApi.js`:
- Menambahkan `Authorization: Bearer <token>` bila ada token.
- Respons 401: `localStorage.removeItem('token')`; jika bukan di `/login`, `window.location.assign('/login?expired=1')`.
- Non-OK: parse JSON untuk `message` atau `errors` (ambil pesan pertama); throw `Error(message)` dengan `error.response = {status, data}`.
- `useApi` menyediakan `get`, `post`, `put`, `patch`, `destroy`; `FormData` tidak diberi `Content-Type: application/json` agar boundary multipart benar.

Komponen:
- List error → kosongkan daftar + toast error; UI menampilkan empty state (`Tidak ada data karyawan`) dengan tombol Reset Filter.
- Stats error → toast error; nilai stats sebelumnya dipertahankan (awal `{total:0, active:0, permanent:0, contract:0}`).
- Options error → toast error; select departemen/status kosong.
- Period error → toast error; `payPeriods=[]`, dropdown hilang, fallback legacy.
- Export error → toast `"Gagal mengunduh berkas data karyawan."`.
- Placement fetch error → papan kosong + toast error; simpan error → toast error; confirm tetap terbuka.
- Work base fetch error → store `items=[]` tanpa toast; halaman menjadi tab `placement` saja.

---

## 9. Kontrak API Lengkap

Semua endpoint di bawah `/api/v1/employees*` dan `/api/organization/*` memakai `Accept: application/json`, Bearer token, dan `RequireAuth` + `RequireManagementReadOnly` (kecuali disebut lain). Bentuk error umum:
- 401 `{"message": "Unauthenticated."}`
- 403 `{"message": "This action is unauthorized."}`
- 404 `{"message": "Data tidak ditemukan."}` atau pesan spesifik
- 422 `{"message": "...", "errors": {"field": ["pesan"]}}`
- 500 `{"message": "..."}`

### 9.1 `GET /api/organization/work-bases?active_only=1`

- Guard: `RequireView("work_bases")`.
- Query: `active_only=1` (opsional; filter `is_active=1`), `search` (opsional).
- Response 200:
  ```json
  {
    "data": [
      {
        "id": 1, "uuid": "...", "code": "BASE-01", "name": "Pabrik",
        "type": "plant", "address": null, "timezone": null,
        "is_primary": true, "is_active": true, "sort_order": 0,
        "created_by": 1, "updated_by": 1,
        "created_at": "...", "updated_at": "...", "deleted_at": null,
        "points": []
      }
    ]
  }
  ```
- Halaman hanya memakai `id`, `code`, `name`, `is_active`.

### 9.2 `GET /api/v1/payroll/periods`

- Guard: `RequireAnyResourceScope` view salah satu `payroll_periods`, `payroll_records`, `payroll_payslips`, `payroll_thr`, `payroll_configs`, `payroll_export`.
- Query: tidak ada.
- Urut: `start_date DESC` (semua `pay_periods` non-deleted, termasuk `status` inactive).
- Response 200:
  ```json
  {
    "data": [
      {
        "id": 5,
        "period_code": "PAY-2026-12",
        "name": "Desember 2026",
        "start_date": "2026-12-01",
        "end_date": "2026-12-31",
        "tanggal_penggajian": "2026-12-25",
        "status": "active",
        "is_split": false,
        "total_employees": 0,
        "total_amount": 0,
        "date_range": "01 Dec - 31 Dec 2026"
      }
    ]
  }
  ```
- `date_range` dibentuk server dari `start_date`/`end_date` (`periodDateRange`); nilai kosong menjadi `"-"`.

### 9.3 `GET /api/v1/employees`

- Guard: `RequireView("employees")`.
- Query parameter:

| Parameter | Tipe | Wajib | Validasi / efek |
|---|---|---|---|
| `work_base_id` | int | wajib kecuali `all_work_bases` | harus ada di `work_bases`; menjadi filter penempatan terakhir dan predikat aktif |
| `all_work_bases` | bool (`1/true/on/yes`) | jika `work_base_id` tidak ada | mengizinkan lintas work base; predikat aktif tanpa syarat work base |
| `department_id` | int | tidak | harus ada di `departments`; filter `wh.department_id` pada baris penempatan |
| `employment_status` | string | tidak | tanpa validasi konstanta; filter `wh.employment_status` pada baris penempatan |
| `pay_period_id` | int | tidak | harus ada di `pay_periods` non-deleted; 422 jika tidak valid |
| `is_active` | `0/1/true/false/on/yes` | tidak | dengan `pay_period_id` → predikat kanonik §3.3; tanpa `pay_period_id` → membership legacy |
| `search` | string | tidak | LIKE `%term%` ke `name`, `employee_code`, `nip`, `nik` |
| `period_id` | int | tidak | legacy membership period; harus ada di `pay_periods` |
| `period_start`, `period_end` | date | tidak | legacy rentang; format valid; `period_end >= period_start` |
| `account_active` | bool | tidak | filter `employees.is_active` |
| `page` | int | tidak | default 1, minimal 1 |
| `per_page` | int | tidak | default 15, min 1, max 100 |

- Validasi gagal → 422 dengan field errors (`work_base_id`, `department_id`, `period_start`, `period_end`, `period_id`, `pay_period_id`).
- Response 200 (contoh):
  ```json
  {
    "data": [
      {
        "id": 12,
        "uuid": "…",
        "employee_code": "EMP2412",
        "nip": "198701012010011001",
        "nik": "3201010101010001",
        "name": "Budi Santoso",
        "photo_url": "/storage/employees/photos/….jpg",
        "is_active": true,
        "email": "budi@example.com",
        "phone": "081200000000",
        "gender": "L",
        "employment_status": "permanent",
        "employment_status_label": "Karyawan Tetap",
        "employment_status_warna": "#1F4E79",
        "contract_type": "pkwtt",
        "contract_type_label": "PKWTT",
        "contract_type_warna": "#…",
        "payroll_cycle": "monthly",
        "join_date": "2024-01-15",
        "tenure_start_date": "2024-01-15",
        "employment_end_date": null,
        "work_base_id": 1,
        "position": { "id": 5, "name": "Operator" },
        "department": { "id": 3, "name": "Produksi" },
        "work_base": { "id": 1, "code": "BASE-01", "name": "Pabrik" }
      }
    ],
    "links": { "first": "…", "last": "…", "prev": null, "next": "…" },
    "meta": {
      "current_page": 1, "from": 1, "last_page": 1, "links": [],
      "path": "/api/v1/employees", "per_page": 15, "to": 1, "total": 1,
      "membership": {
        "period_code": "PAY-2026-12",
        "period_label": "Desember 2026",
        "determined": true,
        "carried_from": null
      }
    }
  }
  ```
- `position`, `department`, `work_base` dapat `null` bila ID kosong/tidak ditemukan. `employment_status_label`/`warna`, `contract_type_label`/`warna` dapat `null`. `photo_url` `null` bila `employees.photo` kosong.
- `meta.membership` dihitung untuk kompatibilitas; frontend tidak menampilkannya.
- `links` adalah URL absolut relatif path + query (`path?page=…&per_page=…`) atau `null`.

### 9.4 `GET /api/v1/employees/stats`

- Guard: `RequireView("employees")`.
- Query: sama dengan `GET /api/v1/employees` (validasi sama; `search` diterima tapi frontend tidak mengirimnya).
- Response 200:
  ```json
  { "data": { "total": 10, "active": 8, "permanent": 6, "contract": 2, "unplaced": 1 } }
  ```
- Definisi tiap field ada di §8.4.

### 9.5 `GET /api/v1/employees/options`

- Guard: `RequireView("employees")`.
- Tanpa parameter (halaman memanggil ini). Bila `employees=1`/`active_only=1` atau Referer legacy, endpoint mengembalikan array karyawan (kontrak kompatibilitas lama); halaman ini **tidak** memakai bentuk itu.
- Response 200 (bentuk yang dipakai halaman):
  ```json
  {
    "data": {
      "departments": [{ "id": 3, "name": "Produksi" }],
      "positions": [{ "id": 5, "name": "Operator" }],
      "work_bases": [{ "id": 1, "code": "BASE-01", "name": "Pabrik", "is_primary": true }],
      "employment_statuses": [{ "value": "permanent", "label": "Karyawan Tetap", "warna": "#…" }, "…"],
      "active_employment_statuses": [{ "value": "permanent", "label": "Karyawan Tetap", "warna": "#…" }, "…"],
      "contract_types": [{ "value": "pkwtt", "label": "PKWTT", "warna": "#…" }],
      "payroll_cycles": [{ "value": "monthly", "label": "Bulanan", "warna": null }]
    }
  }
  ```
- Hanya master aktif (`is_active=1 AND deleted_at IS NULL`) yang masuk daftar opsi; label/warna konstanta historis tetap diselesaikan server untuk data lama.

### 9.6 `GET /api/v1/employees/placement`

- Guard: `RequireView("employees")`.
- Response 200:
  ```json
  {
    "data": {
      "columns": [
        { "key": "1", "work_base_id": 1, "code": "BASE-01", "name": "Pabrik", "is_primary": true },
        { "key": "unplaced", "work_base_id": null, "code": null, "name": "Belum Ditempatkan", "is_primary": false }
      ],
      "employees": [
        {
          "id": 12, "name": "Budi Santoso", "employee_code": "EMP2412",
          "nip": "…", "nik": "…", "photo_url": null, "is_active": true,
          "position_id": 5, "position_name": "Operator",
          "department_id": 3, "department_name": "Produksi",
          "employment_status": "contract", "employment_status_label": "Kontrak",
          "work_base_id": 1, "placement_key": "1"
        }
      ]
    }
  }
  ```
- Semua karyawan `deleted_at IS NULL` dikembalikan, termasuk yang akunnya non-aktif; `is_active` di sini adalah status akun.

### 9.7 `POST /api/v1/employees/placement`

- Guard: `RequireUpdate("employees")` + `RequireManagementReadOnly`.
- Body JSON:
  ```json
  { "changes": [ { "employee_id": 12, "work_base_id": 1 } ] }
  ```
- Validasi 422:
  - `changes` tidak ada/bukan array/kosong → `{"errors":{"changes":["The changes field is required."]}}`
  - `employee_id` tidak valid → `changes.<i>.employee_id`
  - `work_base_id` tidak valid → `changes.<i>.work_base_id`
- Respons 200:
  ```json
  {
    "message": "Penempatan disimpan.",
    "data": {
      "summary": { "total": 2, "updated": 1, "created": 1, "unchanged": 0, "failed": 0 },
      "results": [
        { "employee_id": 12, "status": "updated", "work_base_id": 1 },
        { "employee_id": 13, "status": "created", "work_base_id": 1 }
      ]
    }
  }
  ```
- `results[].status` ∈ `updated | created | unchanged | failed`; failed punya `message`. Aturan detail §8.11.7.

### 9.8 `GET /api/v1/employees/export`

- Guard: `RequireView("employees")`.
- Query: `work_base_id` atau `all_work_bases=1`, opsional `pay_period_id`, `is_active` (0/1), `employment_status`, `department_id`, `search`, `account_active` (semua lewat `placementFilters` + `applyFilters`); tanpa pagination.
- Response: binary `.xlsx` dengan header seperti §8.10.
- Kolom (0-based index → huruf → header → sumber):
  | # | Kolom | Header | Nilai |
  |---|---|---|---|
  | 0 | A | NIP | `employees.nip` (teks, leading zero dipertahankan) |
  | 1 | B | NAMA LENGKAP | `employees.name` |
  | 2 | C | L/P | `employee_profiles.gender` |
  | 3 | D | NIK KTP | `employees.nik` (teks) |
  | 4 | E | TEMPAT LAHIR | profil `place_of_birth` |
  | 5 | F | TANGGAL LAHIR (YYYY-MM-DD) | profil `date_of_birth` |
  | 6 | G | AGAMA | profil `religion` |
  | 7 | H | GOL DARAH | profil `blood_type` |
  | 8 | I | ALAMAT LENGKAP | profil `address` |
  | 9 | J | PEKERJAAN/POSISI | `positionNames[history.PositionID]` |
  | 10 | K | GAJI POKOK | `employee_salaries` terbaru `gaji_pokok` (angka) |
  | 11 | L | PREMI | `employee_salaries` terbaru `premi` |
  | 12 | M | TUNJANGAN | `employee_salaries` terbaru `tunjangan` |
  | 13 | N | TANGGAL MASUK (YYYY-MM-DD) | `history.StartDate` |
  | 14 | O | STATUS (PERMANENT/CONTRACT) | `strings.ToUpper(history.EmploymentStatus)` |
  | 15 | P | TIPE GAJI (MONTHLY/DAILY) | `strings.ToUpper(history.PayrollCycle)` |
  | 16 | Q | NAMA BANK | profil `bank_name` |
  | 17 | R | NOMOR REKENING | profil `bank_account_number` (teks) |
  | 18 | S | NAMA DI REKENING | profil `bank_account_name` |
  | 19 | T | NOMOR KONTRAK | kontrak terbaru `contract_number` |
  | 20 | U | MULAI KONTRAK | kontrak terbaru `start_date` |
  | 21 | V | DURASI | kontrak terbaru `duration_months` |
  | 22 | W | HUBUNGAN KELUARGA | kontak darurat `relation_label` |
  | 23 | X | NAMA KONTAK DARURAT | kontak darurat `name` |
  | 24 | Y | L/P KONTAK | kontak darurat `gender` |
  | 25 | Z | NO TELP DARURAT | kontak darurat `emergency_phone` |
  | 26 | AA | SHIFT | **kosong** (tidak diisi implementasi saat ini) |
  | 27 | AB | BPJS TK | profil `bpjs_ketenagakerjaan` (teks) |
  | 28 | AC | BPJS KS | profil `bpjs_kesehatan` (teks) |
  | 29 | AD | PTKP | profil `ptkp` |
- Kolom teks dipaksa string (A, D, R, AB, AC) agar nomor dengan nol depan tidak berubah. Kolom uang K/L/M diberi format `#,##0`.
- `latestSalaries`: baris `employee_salaries` non-deleted per karyawan order `effective_date DESC, id DESC`; yang diambil pertama. `latestContracts`: kontrak terbaru per karyawan. `emergencyContacts`: `employee_families` `is_emergency_contact=1` pertama per karyawan.
- History untuk export memakai `active` (penempatan berjalan `end_date IS NULL` terbaru) else `latest` (penempatan terakhir), bukan baris periode.

### 9.9 `GET /api/v1/employees/{employee}`

- Guard: `RequireView("employees")`.
- Dipanggil halaman detail setelah klik `PROFILE`; bukan bagian komponen halaman, tetapi kontraknya perlu diketahui.
- Respons 200 `{"data": {...}}` berisi `id`, `uuid`, `employee_code`, `contract_type`, `nip`, `nik`, `name`, `photo_url`, `is_active`, `has_account`, `profile` (objek profil), `placement` (objek penempatan aktif dari baris `end_date IS NULL` terbaru), `latest_contract`, `tenure`.
- 404 `{"message":"Karyawan tidak ditemukan."}` bila id tidak ada/soft-deleted.

### 9.10 Kontrak import dan create (halaman terkait)

Nota: halaman Daftar Karyawan hanya menavigasi; detail ini untuk memastikan alur lintas halaman tidak terputus.

- `GET /api/v1/employees/import/columns?mode=legacy|karyawan-2026` → `{"data": { letters, template_columns, groups, fixed_mapping, ... }}` (guard `RequireCreate("employees")`).
- `POST /api/v1/employees/import/preview` — multipart `file` (xlsx), `mode` → `{"data": { token, summary, rows, mapping, mapping_warnings, suggested_mapping, file }}` (guard create employees).
- `POST /api/v1/employees/import` — JSON `{"token":"..."}` → `{"message": "...", "data": {"failed": [...]}}`; menyimpan karyawan + profil + riwayat awal dengan `work_base_id = NULL` (guard create employees).
- `POST /api/v1/employees` — `FormData` atau JSON berisi identitas + biodata + kepegawaian + keluarga; guard create employees; 201 `{"message":"Karyawan X berhasil ditambahkan.","data":{...}}`. Wajib `nik` 16 digit unik, `name`, `gender` L/P, `work_base_id`, `employment_status`, `join_date`; `employee_code` kosong otomatis `EMP{YY}{0001}`; foto jpg/jpeg/png/webp maks 2 MB.

---

## 10. Spesifikasi UI

### 10.1 Kerangka halaman

```html
<div class="ui-page">
  <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

  <div class="ui-page-head">
    <div>
      <h1 class="ui-page-title">Daftar Karyawan</h1>
      <p class="ui-page-sub">…subjudul sesuai tab…</p>
    </div>
    <div class="ui-toolbar">
      <!-- select periode jika !isPlacement && payPeriods.length -->
      <!-- tombol Import, Export, Tambah Karyawan -->
    </div>
  </div>

  <EmployeePlacementBoard v-if="isPlacement" />
  <WorkBaseEmployeeGrid
    v-else-if="ready && activeWorkBase?.id"
    :work-base-id="activeWorkBase.id"
    :work-base-label="activeWorkBaseLabel"
    :pay-period-id="effectivePeriod?.id ?? null"
  />

  <ExportModal
    :show="exportOpen"
    :work-base-id="isPlacement ? null : activeWorkBase?.id ?? null"
    :work-base-label="isPlacement ? '' : activeWorkBaseLabel"
    :pay-period-id="isPlacement ? null : effectivePeriod?.id ?? null"
    @close="exportOpen = false"
  />
</div>
```

Gaya mengikuti `docs/uistyle.md`:
- Semua request lewat `useApi` (kecuali download blob export yang memakai `fetch` bertoken).
- Tidak boleh hardcode warna Tailwind; gunakan CSS variable `--*` dan komponen yang ada.
- Sudut `rounded-md`, komponen baku `BaseCard`, `BaseButton`, `BaseModal`, `ConfirmDialog`, `StatusBadge`, `Badge`, `PageTabs`, `Pagination`.
- Target layar HR 1366×768; layout responsif, tidak boleh scroll horizontal halaman (papan penempatan boleh scroll horizontal internal).

### 10.2 WorkBaseEmployeeGrid

Susunan vertikal (`space-y-4`):
1. **4 kartu statistik**, grid `grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4`; tiap kartu `BaseCard` dengan dekorasi lingkaran pojok kanan (opacity rendah), label `text-sm text-(--text-muted)`, angka `text-3xl font-bold`, ikon 12×12. Warna:
   - Total: `text-(--text-main)`, ikon `bg-(--primary)/10 text-(--primary)`.
   - Aktif: `text-emerald-600 dark:text-emerald-400`, ikon `bg-emerald-500/10`.
   - Tetap: `text-blue-600 dark:text-blue-400`, ikon `bg-blue-500/10`.
   - Kontrak: `text-amber-600 dark:text-amber-400`, ikon `bg-amber-500/10`.
2. **Toolbar filter** dalam `BaseCard padding="p-2"`; flex wrap gap-2:
   - Search `flex-1 min-w-[200px] relative` dengan ikon kiri `pl-3`, input `ui-input ui-input-icon`.
   - Select departemen lebar `w-40`; select status kepegawaian `w-44`; select keaktifan `w-44`.
   - Tombol reset `BaseButton variant="ghost"` padding `px-3`, ikon `bx-filter-alt`.
3. **Loading**: div `p-12 flex flex-col items-center justify-center`, spinner `w-10 h-10 border-4 border-(--primary)/30 border-t-(--primary) rounded-full animate-spin mb-4`, teks `Memuat data karyawan...`.
4. **Card grid** (bila `employees.length > 0`):
   - container `grid grid-cols-1 xl:grid-cols-2 gap-4`;
   - kartu `bg-(--bg-card) rounded-md border border-(--border-soft) p-4 hover:border-(--primary)/50 hover:shadow-md transition-all duration-300 group flex gap-4 relative`;
   - struktur dan teks persis §8.7;
   - pagination dibungkus `BaseCard padding="p-4"`.
5. **Empty state** (bila tidak loading dan `employees.length === 0`):
   - container `bg-(--bg-card) rounded-md border border-(--border-soft) p-16 text-center shadow-sm`;
   - ikon `bx-user-x text-4xl` dalam lingkaran `bg-(--primary)/5`;
   - judul `Tidak ada data karyawan`;
   - pesan `Tidak ada karyawan yang cocok dengan filter pada {workBaseLabel/work base ini}.`;
   - tombol `BaseButton variant="ghost"` `Reset Filter` → `resetFilters()`.

### 10.3 EmployeePlacementBoard

Susunan (`space-y-4`):
1. **Toolbar** flex wrap items-center gap-3:
   - search lokal `relative w-full sm:w-72`, input `ui-input ui-input-icon`, placeholder `"Cari nama, NIK, NIP, atau kode..."`.
   - checkbox `Pilih semua ({{ visibleEmployees.length }})` hanya `canEdit`; binding `:checked="allVisibleSelected"`, `:indeterminate="partlyVisibleSelected"`; event `toggleAllVisible`.
   - info `Menampilkan {{ visibleEmployees.length }} dari {{ employees.length }} karyawan` saat searching.
   - blok bulk saat `canEdit && selectedIds.size > 0`: teks jumlah, select target `w-52`, tombol `Pindahkan` (`:disabled="!bulkTarget"`), tombol `Kosongkan Pilihan`.
2. **Baris instruksi & aksi simpan** flex wrap justify-between:
   - teks kiri: `"Geser kartu, atau centang beberapa lalu pindahkan sekaligus. Perubahan baru tersimpan setelah menekan Simpan Perubahan."` dan baris kecil `"Papan ini hanya untuk penempatan pertama. Memindahkan atau melepas work base dilakukan di Pengelolaan Karyawan."`
   - kanan hanya `canEdit`: tombol `Batalkan` (jika hasChanges, ghost) dan `Simpan Perubahan` (primary, disabled `!hasChanges`, loading `saving`, teks `Simpan Perubahan (N)` saat ada perubahan).
3. **Loading** papan: spinner + `"Memuat papan penempatan..."`.
4. **Papan**: `flex gap-3 overflow-x-auto pb-2`; render `PlacementColumn` per kolom dalam `columns`, props `column` (ditambah `isUnplaced`), `employees` dari `employeesByColumn[column.key] || []`, `draggable=canEdit`, `dragging=draggedId !== null`, `selectable=canEdit`, `selectedIds`, `filtered=isSearching`; listener `dragstart`, `drop`, `toggle`, `toggle-all`.
5. **ConfirmDialog**: `show`, `title="Simpan Penempatan"`, `message=confirmMessage`, `confirm-text="Ya, Simpan"`, `cancel-text="Batal"`, `loading=saving`; `@confirm="saveChanges"`, `@cancel="showConfirm=false"`.

Detail kolom/kartu ada di §8.11.2.

### 10.4 ExportModal

Struktur `BaseModal :show="show" title="Export Data Karyawan" size="md" @close="emit('close')"`; isi `space-y-4`:
- paragraf `.ui-help` template A–AD + cakupan work base / seluruh work base;
- field keaktifan: `label.ui-label "Keaktifan di Periode Payroll"`; dua checkbox `.ui-checkbox` dalam flex gap-4; bantuan `"Tanpa centang, atau keduanya dicentang, berarti semua karyawan tanpa terkecuali."`;
- field status: `label.ui-label "Status Kepegawaian"`; `select.ui-select` opsi `"Semua status kepegawaian"` + `statusOptions`;
- footer slot: `Batal` ghost dan `Export` primary loading.

### 10.5 Aksesibilitas dan perilaku kecil

- Select periode `aria-label="Periode payroll"`.
- Checkbox pilih satu di papan `aria-label="Pilih ${employee.name}"`.
- Checkbox pilih semua kolom `aria-label="Pilih semua di ${column.code || column.name}"`.
- Tombol tab memakai `role="tablist"`, `role="tab"`, `aria-selected`.
- Semua tanggal tampil format Indonesia (`dd MMM yyyy` via `toLocaleDateString('id-ID')`) di kartu; input/tanggal di API tetap `YYYY-MM-DD`.

---

## 11. Edge Case dan Aturan Pengujian

1. **Tidak ada work base aktif**: `workBase.activeItems` kosong → `tabs` hanya `[{key:'placement'}]`; halaman terbuka di Employee Placement; tidak ada tab work base.
2. **Tidak ada periode payroll**: `payPeriods=[]` → dropdown disembunyikan; grid mengirim `is_active` tanpa `pay_period_id`. Backend legacy: karena belum ada `pay_periods` sama sekali, `is_active=1` tidak menyaring (semua dalam cakupan work base dianggap aktif), `is_active=0` mengembalikan kosong (`1=0`).
3. **Tidak punya izin view payroll**: `loadPeriods` return tanpa request/toast; `payPeriods=[]`; perilaku sama dengan tidak ada periode (fallback membership legacy).
4. **Query `period` tidak dikenal**: `selectedPeriod=null`; `effectivePeriod=defaultPeriodItem`; setelah load periods URL di-`replace` ke period default; grid memakai default tanpa menunggu replace.
5. **Query `tab` tidak valid/tidak ada**: `activeKey` mengambil tab pertama; `PageTabs` menormalkan URL ke `?tab=<tab pertama>`.
6. **Legacy `?work_base=CODE` tanpa `tab`**: diarahkan ke `?tab=CODE` setelah `ready`; `work_base` dihapus dari query.
7. **`pay_period_id` tidak valid/terhapus/nol/negatif/nonnumeric**: `GET /employees` & `/stats` → 422 `errors.pay_period_id`; bukan 500 dan bukan diabaikan diam-diam.
8. **Batas keaktifan**:
   - `start_date` setelah `period.end_date` → tidak aktif.
   - `end_date`/`actual_end` sebelum `period.start_date` → tidak aktif.
   - berakhir tepat `period.start_date` → tidak aktif (`end >= start + 1 hari` false).
   - berakhir `period.start_date + 1 hari` → aktif.
   - `end_date` null dan `actual_end` null → aktif selama `start_date <= period.end_date`.
   - `actual_end` terisi → mengalahkan `end_date`.
   - `periode_aktif=0` tidak membuat baris diabaikan selama rentang beririsan.
   - `all_work_bases=1` + `is_active=1`: predikat tidak memuat `wh.work_base_id`.
9. **Baris riwayat kartu**: periode dipilih memilih baris overlap terbaru; jika tidak ada baris overlap untuk karyawan yang lolos filter (misalnya filter "Semua"), fallback ke baris aktif lalu terakhir; tidak error.
10. **Filter "Tidak aktif di periode ini"**: hasil adalah komplemen dari himpunan aktif dalam cakupan penempatan terakhir work base (bukan sekadar `employees.is_active=0`).
11. **Filter "Semua" + periode dipilih**: daftar tidak disaring keaktifan, tetapi baris riwayat kartu tetap dipilih dari periode (bila ada). Export juga tidak menyaring `is_active` saat checkbox tidak dicentang/keduanya dicentang.
12. **Kombinasi `pay_period_id` + `is_active` + `employment_status`/`department_id`**: semua predikat digabung `AND`. Filter departemen/status menilai baris penempatan terakhir; filter aktif menilai baris mana pun yang beririsan.
13. **Halaman di luar `last_page`**: backend mengembalikan `data=[]` dengan `meta.total` tetap; frontend menampilkan empty state; filter/pagination sebaiknya reset ke halaman 1.
14. **Search & debounce**: mengetik memicu satu request setelah 400 ms tanpa perubahan; tidak memuat ulang stats. Search kosong mengembalikan semua (sesuai filter lain).
15. **Error list**: `employees=[]`, empty state tampil, toast error; `pagination` tidak direset tetapi tidak dirender.
16. **Error stats**: toast error; nilai statistik lama (atau nol) tetap tampil.
17. **Error options**: toast error; dropdown departemen/status hanya berisi opsi default.
18. **Error work base fetch**: tab hanya `placement`, tanpa toast; halaman tetap bisa dipakai.
19. **Placement — drop ke "Belum Ditempatkan"**: diabaikan frontend (`PlacementColumn.handleDrop` return; `onDrop` return untuk `unplaced`).
20. **Placement — pindah ke kolom asal**: override dihapus; tidak ada perubahan pending.
21. **Placement — bulk target sama dengan posisi asal karyawan**: override dihapus; jumlah `moved` tetap menghitung karyawan terpilih; tidak ada error.
22. **Placement — `work_base_id` null**: frontend tidak menghasilkan target unplaced, tapi jika dikirim langsung server menolak per karyawan dengan status `failed` (HTTP tetap 200 untuk ringkasan).
23. **Placement — karyawan sudah pernah ditempatkan**: pindah ke work base lain → `failed` dengan pesan `"Penempatan awal sudah tercatat. Perpindahan work base dilakukan lewat Pengelolaan Karyawan."`; pindah ke work base yang sama → `unchanged`.
24. **Placement — karyawan belum punya riwayat**: membuat baris riwayat baru (`employment_status='contract'`, `start_date` hari ini, `change_reason='initial'`, `work_base_id` target) lalu `syncActivePeriod`; status `created`.
25. **Placement — karyawan punya riwayat tanpa work base (mis. hasil import)**: baris riwayat terpilih (yang end_date NULL didahulukan) di-update `work_base_id`-nya; status `updated`.
26. **Placement — duplikat employee_id dalam `changes`**: hanya satu hasil per karyawan; nilai target terakhir dipakai; urutan hasil mengikuti kemunculan pertama.
27. **Placement — validasi 422**: `changes` kosong/tidak ada, employee tidak ada, work base tidak ada → 422 dengan `errors`; tidak ada perubahan database.
28. **Export tanpa hasil**: tetap mengembalikan xlsx valid dengan header dan 0 baris data; tidak error.
29. **Export dengan sel teks NIP/NIK/No rekening/BPJS**: ditulis sebagai string (leading zero aman).
30. **401**: token hilang/expired → `useApi` bersihkan token lalu redirect `/login?expired=1`; tidak hanya menampilkan toast merah.
31. **Double-click/race**: tombol simpan papan `loading=saving`; request list async bisa selesai tidak berurutan (tidak ada pembatalan request; UI mengikuti respons terakhir yang diterima).

---

## 12. Rencana Implementasi untuk AI Lokal

> Jalankan langkah berurutan. Jangan mengubah file di luar cakupan. Jika kode sudah ada, gunakan sebagai referensi dan pastikan perilakunya cocok dengan PRD ini, bukan menulis ulang tanpa alasan.

### Task 0 — Guardrail & persiapan

- Baca dokumen ini sampai selesai, lalu baca file sumber di §"Sumber kebenaran kode".
- Cek `git status`; jangan sentuh perubahan unrelated (mis. `internal/modules/employeedata/grouping*.go`, `Grouping/Index.vue`).
- Pastikan Anda memahami aturan §3.3 (predikat aktif kanonik) dan §3.4 (pemilihan baris riwayat).
- Jangan menambah tabel/kolom; halaman ini tidak butuh migrasi database.

### Task 1 — Backend: filter, daftar, stats, options

File:
- `internal/domain/period_employees.go` (pastikan `ActiveInPeriodPredicate` tersedia; jika belum, buat dengan kode §3.3)
- `internal/modules/employees/employees.go`
- `internal/modules/employees/rows.go`
- `internal/modules/employees/query.go`

Checklist:
- [ ] `listFilters` memuat `workBaseID`, `allWorkBases`, `departmentID`, `employmentStatus`, `periodStart`, `periodEnd`, `memberPeriodID`, `accountActive`, `isActive`, `payPeriodID`, `search`.
- [ ] `placementFilters` memvalidasi `work_base_id`/`all_work_bases`, `department_id`, `period_start/end`, `period_id`, `pay_period_id`; error dikumpulkan per field dan dibalas 422.
- [ ] `scopeByPlacement` menghasilkan `EXISTS` pada `employee_work_histories` dengan penempatan terakhir (`latestPlacementSQL`) atau overlap bila `period_start/end` dikirim.
- [ ] `applyFilters`:
  - [ ] `memberPeriodID > 0` memakai `employee_period_members` (legacy) dan menggantikan scope penempatan.
  - [ ] selain itu memakai `scopeByPlacement`.
  - [ ] `accountActive` → `employees.is_active = ?`.
  - [ ] `isActive != nil && payPeriodID > 0` → `ActiveInPeriodPredicate("employees.id", start, end, workBaseID)`; `is_active=0` → prefix `NOT `; period tidak valid → `1=0`.
  - [ ] `isActive != nil && payPeriodID == 0` → `effectiveMembership(membershipBase())` legacy; belum ada period → `is_active=1` tanpa filter, `is_active=0` → `1=0`; ada period → `IN`/`NOT IN` member ids.
  - [ ] `search` → LIKE ke `name`, `employee_code`, `nip`, `nik`.
- [ ] `index` menerapkan count + query halaman order `no_urut ASC, name ASC` limit/offset; pilih history `periodRows[id] ?? active[id] ?? latest[id]`; bentuk `listResource`; `paginator` dengan `meta.membership`.
- [ ] `historiesForPeriod(ids, start, end, workBaseID)` memakai predikat overlap kanonik dengan `DATE_ADD(start, INTERVAL 1 DAY)` dan order `start_date DESC, id DESC`; ambil baris pertama per employee.
- [ ] `stats` menghitung `total`, `active`, `permanent`, `contract`, `unplaced` sesuai §8.4; `active` hanya dihitung bila `isActive == nil || *isActive`.
- [ ] `options` mengembalikan bentuk grouped §9.5; `wantsEmployeeList` tetap mempertahankan kompatibilitas legacy.
- [ ] `show`/`detailResource` tidak diubah perilakunya.

Verifikasi cepat:
```powershell
go build ./...
go test ./internal/modules/employees -run 'TestPayPeriodActiveList|TestPayPeriodDisplayRow' -v
```
(Tanpa `HRIS_EMP_IT=1`, test integrasi akan skip; set env dan arahkan ke database development bila ingin menjalankannya.)

### Task 2 — Backend: export dan placement

File:
- `internal/modules/employees/export.go`
- `internal/modules/employees/crud.go`
- `internal/modules/employees/module.go`

Checklist:
- [ ] `export` memakai `placementFilters` + `applyFilters`, tanpa pagination, order `no_urut ASC, name ASC`.
- [ ] Sheet `Data Karyawan`; 30 header A–AD persis §9.8; data dari profil, riwayat, kontrak terbaru, gaji terbaru, kontak darurat; kolom teks string; layout header/print/freeze/autofilter; header response xlsx + filename timestamp.
- [ ] `placementIndex`: kolom work base aktif urut id + `unplaced`; semua karyawan non-deleted urut `no_urut, name`; history `active` else `latest`; field lengkap §9.6.
- [ ] `placementStore`: validasi `changes`; dedupe employee_id (nilai terakhir, urutan pertama); panggil `applyPlacement` per karyawan; response ringkasan.
- [ ] `applyPlacement`: transaksi + `FOR UPDATE`; tolak target null; cek penempatan yang pernah ada (`work_base_id IS NOT NULL`) → unchanged/failed; jika belum, update riwayat terbaru (utamakan `end_date IS NULL`) atau insert riwayat baru `contract` + `syncActivePeriod`; kembalikan status/result.
- [ ] Pastikan route di `module.go`:
  - [ ] `GET /api/v1/employees`, `/stats`, `/options`, `/placement` di grup `RequireView("employees")`, sebelum `GET /{employee}`.
  - [ ] `POST /api/v1/employees/placement` di grup `RequireUpdate("employees")` (dan route statis sebelum wildcard).
  - [ ] `GET /api/v1/employees/export` dengan `RequireView("employees")`.
  - [ ] Jangan membuka endpoint tulis untuk `management` (middleware `RequireManagementReadOnly` sudah terpasang di grup).
- [ ] `go build ./...`; jalankan test package `./internal/modules/employees`.

### Task 3 — Frontend: halaman & grid

File:
- `web/src/Pages/Admin/Employees/Karyawan/Index.vue`
- `web/src/Pages/Admin/Employees/Karyawan/Components/WorkBaseEmployeeGrid.vue`
- `web/src/Pages/Admin/Employees/Karyawan/Components/ExportModal.vue`

Checklist `Index.vue`:
- [ ] Import `useWorkBaseStore`, `usePermissionStore`, `useNotificationStore`, `useApi`, `PageTabs`, `BaseButton`, grid, board, `ExportModal`, ikon.
- [ ] State `payPeriods`, computed `queriedPeriodCode`, `selectedPeriod`, `defaultPeriodItem`, `effectivePeriod`, `periodModel` (setter `router.replace` query `period`).
- [ ] `loadPeriods`: return jika `!permission.can('view payroll')`; GET `/api/v1/payroll/periods`; error toast + `[]`; normalkan URL ke period fallback bila `selectedPeriod` null.
- [ ] `ready=false`; `tabs` computed hanya berisi item saat ready; item work base label `${code} · ${name}`, icon `bx bx-map-pin`; append `placement` label `Employee Placement`, icon `bx bx-move`.
- [ ] `activeKey`, `isPlacement`, `activeWorkBase`, `activeWorkBaseLabel`.
- [ ] `onMounted`: `await Promise.all([workBase.fetch(), loadPeriods()])`; `ready=true`; migrasi `work_base` ke `tab`.
- [ ] Header judul/subjudul, toolbar dropdown periode (`v-if="!isPlacement && payPeriods.length"`), tombol Import/Export/Tambah dengan disabled permission & navigasi.
- [ ] Render `EmployeePlacementBoard v-if="isPlacement"`; `WorkBaseEmployeeGrid v-else-if="ready && activeWorkBase?.id"` dengan props; `ExportModal` dengan props yang sama seperti §10.1.

Checklist `WorkBaseEmployeeGrid.vue`:
- [ ] Props `workBaseId`, `workBaseLabel`, `payPeriodId`.
- [ ] State stats/employees/pagination/filters/options; `filterStatus` default `'1'`.
- [ ] `baseParams`, `statsParams`, `fetchEmployees`, `fetchStats`, `fetchOptions` sesuai §8.
- [ ] Watcher search debounce 400ms; watcher filter trio; watcher `workBaseId` reset filters; watcher `payPeriodId` reset page & refetch.
- [ ] `resetFilters`, `handlePageChange`, `viewEmployee`, helpers `hasEnded`, `getInitials`, `calculateMasaKerja`, `formatDate`.
- [ ] Template kartu statistik, filter toolbar, loading, card grid, pagination, empty state sesuai §10.2.
- [ ] Jangan menampilkan alert `membership` lama (sudah dihapus).

Checklist `ExportModal.vue`:
- [ ] Props `show`, `workBaseId`, `workBaseLabel`, `payPeriodId`.
- [ ] Saat show true reset checkbox/select; fetch `/api/v1/employees/options` untuk `employment_statuses` bila belum ada.
- [ ] `params()` sesuai §8.10 (XOR checkbox, all_work_bases, pay_period_id, work_base_id, employment_status).
- [ ] `exportData` raw fetch bertoken, blob, nama file dari `Content-Disposition`, fallback `data-karyawan-YYYY-MM-DD.xlsx`, emit close, toast error.
- [ ] Template modal sesuai §10.4.

### Task 4 — Frontend: papan penempatan

File:
- `web/src/Pages/Admin/Employees/Karyawan/Components/EmployeePlacementBoard.vue`
- `web/src/Pages/Admin/Employees/Karyawan/Components/PlacementColumn.vue`
- `web/src/Pages/Admin/Employees/Karyawan/Components/PlacementCard.vue`

Checklist:
- [ ] `fetchBoard`: GET `/api/v1/employees/placement`, isi columns/employees, reset `localPlacement`/`selectedIds`; error toast.
- [ ] Search lokal 5 field; `visibleEmployees`; `employeesByColumn`; `effectiveKey`; `pendingChanges`; `hasChanges`.
- [ ] Selection: `toggleOne`, `toggleAllVisible`, `toggleColumn`, `clearSelection`; computed `allVisibleSelected`, `partlyVisibleSelected`.
- [ ] Drag: `onDragStart`, `onDrop` (abaikan `unplaced`, tanpa `canEdit`, tanpa draggedId; drop ke kolom asal hapus override); staging `localPlacement`.
- [ ] Bulk: `bulkTarget` (opsi tanpa unplaced), `applyBulkMove` (set override/hapus jika sama, clear selection, toast info).
- [ ] Simpan: `askSave`, `confirmMessage` dikelompokkan per target, `saveChanges` POST `/api/v1/employees/placement` body `{changes:[{employee_id, work_base_id}]}`; toast ringkasan & error failed 3 pertama; tutup confirm; refetch; catch toast; `finally saving=false`.
- [ ] Batalkan: reset staging + clear selection + toast info.
- [ ] `canEdit = computed(() => permission.canUpdate('employees'))`; sembunyikan checkbox/drag/tombol simpan bila bukan canEdit.
- [ ] Template sesuai §10.3; `PlacementColumn` tidak men-drop ke unplaced; `PlacementCard` badge `Non-aktif` untuk `!employee.is_active`.
- [ ] `ConfirmDialog` props & event sesuai §10.3.

### Task 5 — Build & verifikasi

```powershell
go build ./...
go test ./internal/modules/employees/... ./internal/domain/...
cd web; npm run build; cd ..
```

- Pastikan build frontend sukses (Vite).
- Jalankan test integrasi terarah bila database development tersedia:
  ```powershell
  $env:HRIS_EMP_IT="1"; go test ./internal/modules/employees -run 'TestPayPeriodActiveList|TestPayPeriodDisplayRow' -v
  ```
- Uji manual memakai daftar di §13.2.
- Jangan commit `.env`, `dist/`, `web/dist`, `update-staging/`, atau file uji sementara.
- Jangan menjalankan `scripts/build-release.ps1` kecuali diminta rilis.

---

## 13. Pengujian dan Kriteria Penerimaan

### 13.1 Backend test otomatis (sudah ada / wajib dipertahankan)

File `internal/modules/employees/pay_period_active_integration_test.go`:
- `TestPayPeriodActiveList`: fixture work base + periode 2099-03 + tiga karyawan (di dalam periode, mulai setelah periode, end_date sebelum periode); assert:
  - `is_active=1` hanya karyawan dalam periode;
  - `is_active=0` karyawan di luar periode;
  - tanpa `is_active` semua muncul;
  - `all_work_bases=1` + `is_active=1` tanpa syarat work base;
  - tanpa `pay_period_id` memakai legacy membership (kosong);
  - `stats` total/active mengikuti periode;
  - `pay_period_id` invalid (`999999999`, `abc`, `0`, `-1`) → 422.
- `TestPayPeriodDisplayRow`: dua riwayat (Juni–Juli pkwt/contract, Agustus– pkwtt/permanent); request dengan `pay_period_id` Juli + `is_active=1` mengembalikan `join_date=2099-06-01`, `contract_type=pkwt`, `employment_status=contract`.

File lain yang relevan:
- `export_test.go`: `TestExportUsesEmployeeNip`, `TestExportReportLayout`, `TestExportEmptyResultStillValid`.
- `integration_test.go`: smoke endpoint manual (butuh DB).
- Test domain: `internal/domain` package.

### 13.2 Uji manual halaman

| Langkah | Hasil yang diharapkan |
|---|---|
| Buka `/admin/employees/daftar-karyawan` | Tab work base aktif + tab `Employee Placement`; tab pertama terpilih bila URL tanpa `tab`; URL mendapat `?tab=...&period=...`. |
| Refresh URL dengan `?tab=<kode>&period=<kode>` | Tab dan periode yang sama tampil. |
| Buka URL `?tab=ngawur` | URL dinormalkan ke tab pertama; isi sesuai tab pertama. |
| Buka URL `?work_base=<kode>` | Diarahkan ke `?tab=<kode>`; `work_base` hilang. |
| Buka URL `?period=PAY-9999-99` | Setelah fetch, URL diganti period default; daftar memakai period default. |
| Pilih dropdown periode lain | URL `period` berubah; daftar dan 4 kartu statistik dimuat ulang; filter lain tidak reset. |
| Tab `Employee Placement` | Dropdown periode hilang; papan tampil; tombol Import/Export/Tambah tetap ada. |
| Default filter tab work base | Select keaktifan `Aktif di periode ini`; daftar hanya karyawan yang beririsan dengan periode. |
| Pilih `Tidak aktif di periode ini` | Daftar komplemen; kartu Total = jumlah nonaktif; kartu Aktif = 0. |
| Pilih `Semua (tanpa saringan periode)` | Semua karyawan cakupan work base; kartu Aktif tetap menghitung yang aktif di periode. |
| Ketik search 400ms | Satu request daftar; tidak ada request stats tambahan; hasil LIKE nama/kode/NIP/NIK. |
| Ganti departemen/status kepegawaian | Daftar + stats dimuat ulang; stats hanya berubah karena filter status keaktifan (lihat §16). |
| Reset filter / tombol reset di empty state | Search kosong, departemen/status kosong, keaktifan `1`, halaman 1. |
| Klik PROFILE | Navigasi ke `/admin/employees/{id}`; detail tampil. |
| Klik Import (bila punya izin) | Navigasi `/admin/employees/import`. |
| Klik Tambah Karyawan (bila punya izin) | Navigasi `/admin/employees/create`. |
| Klik Export | Modal muncul; checkbox/select reset; Export mengunduh xlsx dengan nama `data-karyawan-...xlsx`. |
| Export dengan tab work base + periode + centang `Aktif di periode` | Jumlah baris mengikuti filter aktif periode work base. |
| Export dari tab placement | `all_work_bases=1`; tanpa periode; semua work base. |
| Papan: drag kartu ke work base lain | Kartu pindah visual, tombol `Simpan Perubahan (1)` aktif, belum ada POST. |
| Papan: drop ke `Belum Ditempatkan` | Tidak terjadi apa-apa. |
| Papan: pilih banyak → pilih target → Pindahkan | Kartu staging pindah; selection kosong; toast info; belum POST. |
| Papan: Simpan Perubahan → Ya, Simpan | POST `/employees/placement`; toast ringkasan; papan refetch; staging bersih. |
| Papan: Batalkan | Staging bersih; selection kosong; toast info. |
| Papan: user view-only (`canUpdate=false`) | Tidak ada checkbox/drag/tombol simpan; papan tetap bisa dicari/dibaca. |
| Papan: pindah karyawan yang sudah pernah ditempatkan | POST mengembalikan result failed; toast error; papan refetch. |
| Papan: `changes` kosong / employee id palsu / work base id palsu via API | HTTP 422 dengan `errors`. |
| Token expired/401 | Token dihapus, redirect `/login?expired=1`. |

### 13.3 Perintah verifikasi

```powershell
go build ./...
go test ./internal/modules/employees/... ./internal/domain/...
HRIS_EMP_IT=1 go test ./internal/modules/employees -run 'TestPayPeriodActiveList|TestPayPeriodDisplayRow' -v
cd web && npm run build
```

Catatan: test integrasi memakai database development (`config.Load()`); jangan arahkan ke database produksi. Build frontend diperlukan agar `web/dist` terbaru tersaji server.

---

## 14. Definition of Done

- [ ] Semua checklist Task 1–4 selesai dan tidak ada file di luar cakupan yang diubah tanpa alasan.
- [ ] `go build ./...` lulus.
- [ ] Test backend relevan lulus (minimal package `internal/modules/employees` dan `internal/domain`; test integrasi lulus dengan `HRIS_EMP_IT=1`).
- [ ] `cd web && npm run build` lulus tanpa error.
- [ ] Manual test §13.2 lulus untuk skenario utama: tab/URL, periode default & invalid, filter aktif/nonaktif/semua, stats, search, pagination, export, import/create navigation, board drag/bulk/save/cancel, permission view-only, error 422/401.
- [ ] Tidak ada perubahan skema database; tidak ada migrasi otomatis; tidak ada commit `.env`, `dist/`, `web/dist`, `update-staging/`.
- [ ] Tidak ada endpoint tulis yang terbuka untuk user tanpa scope; `management` tetap read-only; `superadmin` tetap bisa.

---

## 15. Batasan dan Hal yang Dilarang untuk AI Lokal

1. **Jangan memakai axios**; gunakan `useApi` untuk semua request JSON dan raw `fetch` hanya untuk download blob export.
2. **Jangan menambah dependency baru** tanpa perlu.
3. **Jangan mengubah skema/menambah migrasi**; halaman ini memakai tabel yang sudah ada. Jika benar-benar perlu perubahan DB, ikuti aturan `CLAUDE.md` (file SQL `scripts/YYYY-MM-DD-<nama>.sql`, update `schema.sql`, sebut di rilis) — tetapi itu di luar PRD ini.
4. **Jangan mengubah aturan update/installer/rilis** (`docs/sistem-update.md`, `installer/`, `scripts/build-release.ps1`).
5. **Jangan membuka endpoint update `/api/system/update*`** atau menurunkan guard permission.
6. **Jangan mengubah `periode_aktif` predicate halaman ini menjadi rumus lama**; gunakan `domain.ActiveInPeriodPredicate` yang berlaku.
7. **Jangan menyalin perilaku dokumen 2026-12-04 mentah**; dokumen itu sudah tertinggal dari kode (lihat §16).
8. **Jangan commit** `.env`, `dist/`, `web/dist`, `update-staging/`, atau file sensitif lain.
9. **Jangan menyentuh** file dirty yang tidak terkait (misalnya perubahan `internal/modules/employeedata/grouping*.go` dan `web/src/Pages/Admin/Employees/Grouping/Index.vue` yang sudah ada di working tree) kecuali tugas secara eksplisit memintanya.
10. **Jangan menjalankan test yang menghapus data produksi**; test integrasi hanya untuk DB development dan membersihkan fixture-nya.

---

## 16. Catatan Perilaku Saat Ini dan Perbedaan Dokumen Lama

Bagian ini mencatat perilaku aktual yang mungkin terlihat seperti bug/inkonsistensi. **Untuk implementasi ulang tanpa mengubah semantik, pertahankan perilaku ini**; perubahan hanya boleh dilakukan jika ada tiket/keputusan produk terpisah.

1. **Dokumen lama vs kode aktif**:
   - `docs/superpowers/specs/2026-12-04-daftar-karyawan-periode-payroll-design.md` (dan rencana turunannya) menyebut filter memakai `wh.periode_aktif = 1` dan overlap `wh.end_date >= P.start_date`.
   - Kode saat ini memakai `domain.ActiveInPeriodPredicate` tanpa `periode_aktif`, dengan `COALESCE(actual_end, end_date)` dan `>= DATE_ADD(P.start_date, INTERVAL 1 DAY)`.
   - Komentar di `WorkBaseEmployeeGrid.vue` yang menyebut `periode_aktif = 1` juga sudah usang.
2. **Search placeholder vs backend**: placeholder `"Cari nama, NIK, atau email..."` menyebut email, tetapi backend mencari `name`, `employee_code`, `nip`, `nik` (bukan email/phone).
3. **Stats tidak mengikuti semua filter**: `statsParams()` hanya mengirim `work_base_id`, `pay_period_id`, `is_active`; `department_id`, `employment_status`, `search` tidak ikut, meskipun watcher filter memanggil `fetchStats` saat departemen/status berubah.
4. **Export vs tampilan kartu**: export memilih baris riwayat `active`/`latest` untuk data posisi/tanggal/status, sedangkan daftar memilih baris `historiesForPeriod` bila periode dipilih. Jadi isi kolom export untuk karyawan dengan pergantian kontrak bisa berbeda dari kartu yang sedang tampil.
5. **Kolom SHIFT export**: header `SHIFT` ada di kolom AA, tetapi nilai sel tidak pernah diisi (kosong).
6. **Permission payroll legacy**: frontend memakai `permission.can('view payroll')` (array legacy), backend `/payroll/periods` memakai scope view salah satu resource payroll. Bisa terjadi user punya scope tetapi dropdown tidak muncul, atau sebaliknya bila legacy permission masih ada.
7. **Placement UI vs server**: papan menampilkan semua karyawan dan mengizinkan drag karyawan yang sudah ditempatkan; server menolak perpindahan karyawan yang sudah punya `work_base_id` (status `failed`), sehingga error baru muncul setelah Simpan.
8. **`exists` validasi**: pengecekan `exists("employees"/"work_bases"/"departments")` tidak memfilter `deleted_at`; ID yang sudah di-soft-delete bisa lolos validasi awal, lalu gagal saat query/applyPlacement.
9. **Reset filter & debounce**: `resetFilters()` memanggil `fetchEmployees()` langsung; jika `searchQuery` sebelumnya tidak kosong, watcher debounce juga menjadwalkan `fetchEmployees()` 400 ms kemudian (potensi dua request).
10. **Uniformitas error**: `WorkBaseEmployeeGrid` error menampilkan empty state (bukan pesan error khusus); stats error mempertahankan nilai lama; `workBase.fetch` gagal tanpa toast dan halaman jatuh ke tab placement.
11. **`pay_period_id` + `is_active` tanpa work base**: `placementFilters` defaultnya butuh `work_base_id` atau `all_work_bases=1`; export tab placement mengirim `all_work_bases=1`. Jangan lupa parameter ini jika memanggil endpoint langsung.
12. **`unplaced` di stats**: dihitung oleh backend tetapi tidak ditampilkan di UI saat ini.

---

*Dokumen ini dibuat berdasarkan analisis kode per 23 Desember 2026. Jika kode berubah, perbarui dokumen ini dan sebutkan perubahan pada catatan rilis terkait bila menyentuh perilaku update/rilis.*

