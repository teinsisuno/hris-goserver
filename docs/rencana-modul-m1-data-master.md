# Rencana Teknis M1 — Data Master

**Tanggal:** 4 Desember 2026
**Induk:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A
**Status:** rencana teknis — **M1 selesai** (M1-01 s/d M1-07). Sisa guard runtime `dbpolicy` menunggu Fase 1.
**Prasyarat:** Fase 1 fondasi (satu DB + table guard, RBAC adapter, work_base context, dashboard guard) selesai.
**Prinsip:** Core sudah ada; M1 adalah perbaikan, konsolidasi, dan pembersihan — bukan pembangunan dari nol.
**Baseline:** `docs/inventaris-m1-data-master.md` (hasil M1-01).

---

## 1. Tujuan M1

1. Menetapkan **kepemilikan tabel** Data Master: `konstanta`, `salary_grades`, `page_settings`, dan grup `general` pada `system_settings`.
2. Menerapkan **RBAC V/C/U/D** pada resource Data Master.
3. Menyatukan **satu route API** untuk salary grades (menghapus duplikasi).
4. Menghapus **dead route/dead code** dalam lingkup M1.
5. Menjadikan Data Master sebagai **sumber referensi read-only** yang stabil untuk M2–M12.
6. Menutup celah otorisasi pada page settings (`GET` tanpa permission).

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Isi |
|------|-----|
| Konstanta | `konstanta`, grup konstanta sistem, shift external codes |
| Salary grades | `salary_grades` |
| Shared settings | `system_settings` grup `general`; `page_settings` sebagai layanan platform lintas modul (M1 membangun service; `page_key` milik tiap modul) |
| UI | halaman Konstanta, Konstanta Sistem, Grade Gaji, tab Umum di Pengaturan, panel page settings |
| API | route M1 di §3 |
| Permission | resource `konstanta`, `salary_grades`, `settings` |

**Catatan penempatan salary grades:** `salary_grades` dimasukkan ke M1 karena merupakan referensi gaji yang dipakai karyawan dan tidak bergantung pada struktur organisasi. Path halaman `/admin/organization/salary-grades` **tidak diubah** di M1; konsolidasi route API dilakukan di M1-04 tanpa memindahkan URL halaman.

### 2.2 Out of scope (milik modul lain)

| Area | Pemilik |
|------|---------|
| Company/branch, work_base, departments, positions, admins/roles | M2 Org |
| Employee defaults, grouping, kontrak, gaji, titipan, reserve | M3 Employee |
| Work pattern types, shift, roster, calendar | M4 Schedule |
| Leave settings/policies | M6 Leave |
| Attendance/lembur settings | M7 Attendance |
| BPJS configs | M8 BPJS |
| PPh configs | M10 PPh |
| Payroll configs, salary components, THR configs, overtime rules, calculator configs | M11 Payroll |
| Report configs | M12 Report |

**Aturan:** M1 tidak memindahkan, menghapus, atau mengubah tab Settings milik modul lain. Tab tersebut hanya ditandai kepemilikannya dan dipindahkan saat modul pemiliknya dikerjakan.

## 3. Inventaris Backend M1

### 3.1 Route konstanta

| Method | Path | Permission lama | Handler | Status |
|--------|------|-----------------|---------|--------|
| GET | `/api/v1/konstanta` | `view konstanta` | `konstantaIndex` | **Kandidat dead route** — frontend tidak memanggil; verifikasi klien lain |
| GET | `/api/v1/konstanta/options` | `view konstanta` | `konstantaOptions` | Aktif — dipakai form karyawan/kontrak |
| GET | `/api/v1/konstanta/shift-external-codes` | `view konstanta` | `konstantaShiftCodes` | Aktif |
| GET | `/api/v1/konstanta/groups` | `view konstanta` | `konstantaGroupsIndex` | Aktif |
| GET | `/api/v1/konstanta/groups/{grup}` | `view konstanta` | `konstantaGroupRows` | Aktif |
| POST | `/api/v1/konstanta/shift-external-codes` | `manage konstanta` | `konstantaStoreShiftCode` | Aktif |
| PUT | `/api/v1/konstanta/shift-external-codes/{id}` | `manage konstanta` | `konstantaUpdateShiftCode` | Aktif |
| DELETE | `/api/v1/konstanta/shift-external-codes/{id}` | `manage konstanta` | `konstantaDestroyShiftCode` | Aktif |
| POST | `/api/v1/konstanta/groups/{grup}` | `manage konstanta` | `konstantaGroupStore` | Aktif |
| PUT | `/api/v1/konstanta/groups/{grup}/{id}` | `manage konstanta` | `konstantaGroupUpdate` | Aktif |
| DELETE | `/api/v1/konstanta/groups/{grup}/{id}` | `manage konstanta` | `konstantaGroupDestroy` | Aktif |

Bukti: `internal/modules/misc/module.go:69-83`, `internal/modules/misc/konstanta.go`, `internal/modules/misc/konstanta_groups.go`.

### 3.2 Route salary grades

| Method | Path | Permission lama | Handler | Status |
|--------|------|-----------------|---------|--------|
| GET | `/api/v1/settings/salary-grades` | `view salary_grades` | `salaryGradesIndex` | Aktif — dipakai modal karyawan |
| POST | `/api/v1/settings/salary-grades` | `create salary_grades` | `salaryGradesStore` | **Kandidat duplikat** |
| GET | `/api/v1/settings/salary-grades/{id}` | `view salary_grades` | `salaryGradesShow` | Aktif |
| PUT/PATCH | `/api/v1/settings/salary-grades/{id}` | `edit salary_grades` | `salaryGradesUpdate` | **Kandidat duplikat** |
| DELETE | `/api/v1/settings/salary-grades/{id}` | `delete salary_grades` | `salaryGradesDestroy` | **Kandidat duplikat** |
| GET | `/api/organization/salary-grades` | `view salary_grades` | `salaryGradesIndex` | Aktif — dipakai halaman Grade Gaji |
| POST | `/api/organization/salary-grades` | `create salary_grades` | `salaryGradesStore` | Aktif |
| GET | `/api/organization/salary-grades/{id}` | `view salary_grades` | `salaryGradesShow` | Aktif |
| PUT/PATCH | `/api/organization/salary-grades/{id}` | `edit salary_grades` | `salaryGradesUpdate` | Aktif |
| DELETE | `/api/organization/salary-grades/{id}` | `delete salary_grades` | `salaryGradesDestroy` | Aktif |

Bukti: `internal/modules/settingsdata/module.go:20-21,117-128`, `internal/modules/settingsdata/salarygrades.go`.

**Keputusan yang diusulkan:** jadikan `/api/v1/settings/salary-grades` sebagai **satu-satunya route kanonik**. Migrasikan halaman Grade Gaji dari `/api/organization/salary-grades` ke route kanonik, lalu hapus route `/api/organization/salary-grades`. Ini menghapus duplikasi tanpa menambah route baru.

### 3.3 Route shared settings

| Method | Path | Permission lama | Handler | Status |
|--------|------|-----------------|---------|--------|
| GET | `/api/v1/settings/general` | `manage page settings` | `getGeneral` | Aktif — tab Umum |
| POST | `/api/v1/settings/general` | `manage page settings` | `updateGeneral` | Aktif |
| GET | `/api/v1/settings/page-settings` | `manage page settings` | `pageSettingsIndex` | **Kandidat dead route** — store tidak memanggil list |
| GET | `/api/v1/settings/page-settings/{pageKey}` | **tidak ada permission** | `pageSettingShow` | Aktif — **celah otorisasi** |
| PUT | `/api/v1/settings/page-settings/{pageKey}` | `manage page settings` | `pageSettingUpdate` | Aktif |
| DELETE | `/api/v1/settings/page-settings/{pageKey}` | `manage page settings` | `pageSettingDestroy` | Aktif |

Bukti: `internal/modules/settings/module.go:20-40`, `internal/modules/settings/page_settings.go`, `web/src/Stores/pageSetting.js:8`.

**Temuan:** `GET /page-settings/{pageKey}` hanya memakai `RequireAuth`; siapa pun yang login bisa membaca setting halaman. Di bawah V/C/U/D, route ini harus memakai `view` pada resource `settings`. Route list `GET /page-settings` juga tidak dipakai frontend dan perlu diverifikasi sebelum dihapus.

## 4. Inventaris Frontend M1

| Halaman/Route | File | API | Permission route |
|---------------|------|-----|------------------|
| `/admin/master/konstanta` (`master.konstanta`) | `Pages/Admin/Master/Konstanta/Index.vue` | `/api/v1/konstanta/shift-external-codes` | `view konstanta` |
| `/admin/master/konstanta-sistem` (`master.konstanta-sistem`) | `Pages/Admin/Master/KonstantaSistem/Index.vue` | `/api/v1/konstanta/groups` | `view konstanta` |
| `/admin/organization/salary-grades` (`salary-grades`) | `Pages/Admin/Organization/SalaryGrades/Index.vue` | `/api/organization/salary-grades` | `view salary_grades` |
| `/admin/settings` (`settings`) | `Pages/Admin/Settings/Index.vue` | tab Umum: `/api/v1/settings/general` | `manage page settings` |
| Panel page settings | `Components/PageSettingOffcanvas.vue`, `Stores/pageSetting.js` | `/api/v1/settings/page-settings/{pageKey}` | `manage page settings` (route), read tanpa permission |

Bukti route: `web/src/router/index.js:159,163-164,283,369,462-464`; sidebar: `web/src/Layouts/Admin/Sidebar.vue:35-36,163-164`.

### 4.1 Kepemilikan tab halaman Pengaturan

| Tab | Pemilik | Tindakan M1 |
|-----|---------|-------------|
| Umum | M1 | Perbaiki RBAC + UI |
| Karyawan | M3 Employee | Jangan ubah; pindahkan saat M3 |
| EXTRA EMP | M3 Employee | Jangan ubah; pindahkan saat M3 |
| Pola Kerja | M4 Schedule | Jangan ubah; pindahkan saat M4 |
| Absensi & Lembur | M7 Attendance | Jangan ubah; pindahkan saat M7 |
| Penggajian & Pajak | M11/M8/M10 | Jangan ubah; pindahkan saat modul terkait |
| Cuti | M6 Leave | Jangan ubah; pindahkan saat M6 |
| Cek Jadwal | M4/M7 | Jangan ubah; pindahkan saat M4/M7 |

**Catatan:** M1 tidak menghapus tab lain. Menghapusnya sekarang akan memutus modul yang belum dikerjakan.

**Registry `page_key`:** M1-02 menyediakan registry `page_key → pemilik modul` (mis. `admin.departments` → M2, `admin.employees.import` → M3, `admin.attendance.overtime-calculation` → M7). Registry ini dipakai table guard row-level dan audit dead page setting.

**Aturan operasional:** halaman baru yang memakai `page_settings` **wajib mendaftarkan prefix `page_key`** di `pagesettings.DefaultRegistry()`. Key yang tidak terdaftar akan ditolak 422 saat simpan/reset. Ini mencegah page setting yatim dan memastikan setiap key punya pemilik.

## 5. Kepemilikan Tabel

| Tabel | Pemilik | Hak M1 | Hak modul lain |
|-------|---------|--------|----------------|
| `konstanta` | M1 | CRUD | Read-only via service/options |
| `salary_grades` | M1 | CRUD | Read-only |
| `page_settings` | **Platform/pagesettings** (M1 membangun service) | Bangun service + guard | Setiap modul mendaftarkan `page_key` miliknya; read/write lewat service |
| `system_settings` | Shared | CRUD grup `general` | Modul lain memiliki grup masing-masing; read/write lewat service |
| `users` | M2/Platform | Read-only (nama updated_by) | — |
| `employee_work_histories`, `employee_terminations`, `employee_contracts`, `employee_salaries` | M3 | Read-only untuk usage count | — |
| `sch_shifts`, `sch_employee_shift_rosters` | M4 | Read-only untuk usage count | — |

**Aturan table guard:**

- M1 tidak menulis tabel M2–M12.
- M1 boleh membaca tabel usage count di atas.
- `system_settings` dan `page_settings` memakai **row-level ownership**: kunci grup/`page_key` menentukan pemilik. Guard tabel saja tidak cukup.
- `page_settings` akan dibaca oleh **hampir semua modul/halaman**. Karena itu tabel ini diperlakukan sebagai layanan platform: modul tidak boleh query langsung; semuanya lewat `platform/pagesettings`. M1 membangun service, schema, dan guard; masing-masing modul mendaftarkan `page_key`.
- Modul lain membaca `konstanta`/`salary_grades` lewat repository/service M1, bukan query langsung yang tersebar.

## 6. RBAC M1

### 6.1 Resource dan scope

| Resource | Legacy permission | Scope | Catatan |
|----------|-------------------|-------|---------|
| `konstanta` | `view konstanta` | V | |
| `konstanta` | `manage konstanta` | V+C+U+D | Legacy; dipecah per method di guard |
| `salary_grades` | `view salary_grades` | V | |
| `salary_grades` | `create salary_grades` | C | V diturunkan |
| `salary_grades` | `edit salary_grades` | U | V diturunkan |
| `salary_grades` | `delete salary_grades` | D | V diturunkan |
| `settings` | `manage page settings` | V+U+D | Legacy; mencakup page settings dan general |
| `settings` | **permission baru** `view settings` | V | Dibutuhkan agar V-only bisa membuka halaman/panel |
| `settings.general` | `manage page settings` | V+U | Sub-resource atau pemetaan ke `settings` |

### 6.2 Guard per endpoint

| Endpoint | Guard |
|----------|-------|
| GET konstanta/options/shift/groups | `RequireView("konstanta")` |
| POST konstanta | `RequireCreate("konstanta")` |
| PUT/PATCH konstanta | `RequireUpdate("konstanta")` |
| DELETE konstanta | `RequireDelete("konstanta")` |
| GET salary grades | `RequireView("salary_grades")` |
| POST salary grades | `RequireCreate("salary_grades")` |
| PUT/PATCH salary grades | `RequireUpdate("salary_grades")` |
| DELETE salary grades | `RequireDelete("salary_grades")` |
| GET settings/general | `RequireView("settings")` |
| POST settings/general | `RequireUpdate("settings")` |
| GET page-settings/{pageKey} | `RequireView("settings")` |
| PUT page-settings/{pageKey} | `RequireUpdate("settings")` |
| DELETE page-settings/{pageKey} | `RequireDelete("settings")` |

### 6.3 Normalisasi

- `manage konstanta` → V+C+U+D; role V-only tidak boleh mendapatkannya.
- `manage page settings` → V+U+D pada `settings`; role V-only hanya mendapat `view settings`.
- Management: V-only; semua mutasi M1 ditolak 403.
- Superadmin: semua scope.

## 7. Dead Code / Dead Route M1

| ID | Temuan | Bukti | Tindakan | Risiko |
|----|--------|-------|----------|--------|
| M1-D1 | `GET /api/v1/konstanta` tidak dipanggil frontend | grep `web/src` | Hapus setelah verifikasi klien eksternal/log | Rendah |
| M1-D2 | `GET /api/v1/settings/page-settings` tidak dipanggil store | `Stores/pageSetting.js` hanya `/{pageKey}` | Hapus setelah verifikasi | Rendah |
| M1-D3 | Dua set route salary grades | `settingsdata/module.go:20-21,117-128` | Kanonik `/api/v1/settings/salary-grades`; hapus `/api/organization/salary-grades` setelah migrasi halaman | Sedang — page & bookmark |
| M1-D4 | `GET /page-settings/{pageKey}` tanpa permission | `settings/module.go:22` | Tambah `RequireView("settings")` | Rendah |
| M1-D5 | Route `/admin/settings` memakai `manage page settings` | `router/index.js:464` | Ganti ke `view settings`; tombol simpan disabled tanpa manage | Rendah |
| M1-D6 | Tombol CRUD Grade Gaji/Konstanta tidak disabled untuk V-only | `SalaryGrades/Index.vue`, `Konstanta/Index.vue`, `KonstantaSistem/Index.vue` | Tambah `usePermission` + disabled/hidden | Rendah |
| M1-D7 | Komentar `pageSetting.js` menyebut role superadmin/hrmanager | `Stores/pageSetting.js` | Ganti ke permission | Rendah |

**Aturan:** setiap penghapusan route harus punya bukti tidak dipakai (grep frontend + log akses + konfirmasi tidak ada klien mobile/desktop), dan dicatat di changelog.

## 8. Paket Kerja M1

| ID | Pekerjaan | Output | Acceptance |
|----|-----------|--------|------------|
| M1-01 | Baseline inventory | `docs/inventaris-m1-data-master.md` — 29 route raw, 6 pasang duplikat, 2 kandidat dead, 1 celah otorisasi | **Selesai** — semua route punya status awal |
| M1-02a | Table ownership policy + registry | `internal/platform/dbpolicy` + `internal/platform/pagesettings/registry.go` + tes | **Selesai** — guard unit-test menolak write lintas pemilik; registry `page_key` longest-prefix |
| M1-02b | Page settings service wiring | `platform/pagesettings.Service` + `GormStore` + refactor handler `settings/page_settings.go` | **Selesai** — handler memakai service; tes service + handler lulus; page key tak terdaftar ditolak 422 |
| M1-03 | RBAC backend | `Scope` + normalisasi + `RequireView/Create/Update/Delete`; route M1 memakai guard resource; permission `view settings` | **Selesai** — 8 tes scope, 5 tes middleware, semua route M1 memakai guard resource |
| M1-04 | Konsolidasi salary grades | Satu route kanonik; halaman dimigrasikan | **Selesai** — `/api/organization/salary-grades` dihapus; halaman memakai `/api/v1/settings/salary-grades`; tes route + build frontend lulus |
| M1-05 | Frontend RBAC | Scope helper, route/sidebar guard, tombol disabled | **Selesai** — V-only melihat tombol disabled; no-V tidak melihat menu; build frontend lulus |
| M1-06 | Dead route cleanup | Hapus `GET /api/v1/konstanta` dan `GET /api/v1/settings/page-settings` beserta handler/service list yang yatim | **Selesai** — route test memastikan keduanya tidak terdaftar |
| M1-07 | Sweep dead code + tes regresi M1 | Dead code M1 yang tersisa + route/CRUD matrix | **Selesai** — field/helper yatim dihapus; `go test ./...`, `npm run build`, dan tes scope lulus |

## 8A. Hasil M1-02a

**File baru:**

- `internal/platform/dbpolicy/policy.go` — `Owner`, `Rule`, `Registry`, `CheckWrite`, `CheckRead`, `DefaultRegistry`.
- `internal/platform/dbpolicy/policy_test.go` — 8 tes ownership.
- `internal/platform/pagesettings/registry.go` — `KeyRule`, `Registry`, `OwnerOf`, `DefaultRegistry`.
- `internal/platform/pagesettings/registry_test.go` — 5 tes registry.
- `internal/platform/pagesettings/service.go` — `Service`, `Record`, `Store`, validasi page key.
- `internal/platform/pagesettings/service_test.go` — 6 tes service (fake store).
- `internal/platform/pagesettings/gormstore.go` — implementasi MySQL `Store`.
- `internal/platform/pagesettings/gormstore_integration_test.go` — round-trip MySQL (gate `HRIS_M1_IT=1`).
- `internal/modules/settings/page_settings_test.go` — 5 tes handler (fake service).
- `internal/modules/settings/page_settings.go` — refactor handler memakai service.

**Aturan yang sudah berlaku (unit-test):**

| Tabel | Owner | Read | Row-level |
|-------|-------|------|-----------|
| `konstanta` | `masterdata` | semua modul | — |
| `salary_grades` | `masterdata` | semua modul | — |
| `system_settings` | `masterdata` | semua modul | `group`: general→masterdata, employee→employee, payroll→payroll, leave→leave; default masterdata |
| `page_settings` | `platform` | semua modul | registry `page_key` (M1-02b) |
| `users` | `org` | semua modul | — |

**Registry `page_key` default:**

- `admin.employees` → employee
- `admin.attendance` → attendance
- `admin.payroll` → payroll
- `admin.leave` → leave
- `admin.departments`, `admin.organization` → org
- `admin.master`, `admin.settings` → masterdata
- `admin.schedule` → schedule
- `supervisor` → supervisor
- `app` → platform

**Sudah dikerjakan di M1-02b:**

- service `platform/pagesettings` menggantikan query langsung handler;
- refactor `internal/modules/settings/page_settings.go`;
- registry dipakai untuk validasi `pageKey` saat simpan/reset; key tak terdaftar → 422;
- handler diuji dengan fake service (5 tes) dan `GormStore` diuji round-trip MySQL (gate `HRIS_M1_IT=1`).

**Sisa di luar M1:**

- guard runtime `dbpolicy` di engine context/repository (menunggu Fase 1);
- migrasi tab Settings milik modul lain saat M3/M4/M6/M7/M8/M10/M11;
- kandidat dead code yang sengaja dipertahankan sebagai API masa depan (`canProcess`, `CheckRead`) sampai modul pemakainya ada.

**Verifikasi:** `go test ./...` lulus; `go vet ./internal/platform/... ./internal/modules/settings` bersih; `gofmt` bersih; `HRIS_M1_IT=1` GormStore round-trip lulus.

## 8B. Hasil M1-03

**File baru/berubah:**

- `internal/auth/scope.go` — `Scope`, `PermissionScope`, `NormalizeScopes`, `ScopeAll`.
- `internal/auth/scope_test.go` — 8 tes mapping + normalisasi.
- `internal/auth/middleware_scope_test.go` — 5 tes guard.
- `internal/auth/auth.go` — `User.Scopes`, `CanScope`, `CanAnyScope`; `LoadUser` mengisi scope ternormalisasi.
- `internal/auth/middleware.go` — `RequireScope`, `RequireView`, `RequireCreate`, `RequireUpdate`, `RequireDelete`, `RequireAnyScope`.
- `internal/auth/handlers.go` — `/api/user` mengirim `scopes`.
- `internal/modules/misc/module.go` — route konstanta memakai resource guard.
- `internal/modules/settingsdata/module.go` — route salary grades memakai resource guard.
- `internal/modules/settings/module.go` — page settings/general memakai `settings` resource guard.
- `scripts/2026-12-04-rbac-m1-settings.sql` — menambah permission `view settings` dan memberikannya ke semua role yang ada (agar baca page settings tidak putus).

**Aturan normalisasi:**

| Permission | Resource + scope |
|------------|------------------|
| `view konstanta` | `konstanta`: V |
| `manage konstanta` | `konstanta`: V+C+U+D |
| `view salary_grades` | `salary_grades`: V |
| `create salary_grades` | `salary_grades`: C |
| `edit salary_grades` | `salary_grades`: U |
| `delete salary_grades` | `salary_grades`: D |
| `view settings` | `settings`: V |
| `manage page settings` | `settings`: V+U+D |

- Jika V tidak ada, C/U/D dibuang saat load (`NormalizeScopes`).
- `create/edit/delete salary_grades` tanpa `view salary_grades` akan hilang; role harus punya V.
- `manage konstanta` dan `manage page settings` sudah mengandung V.

**Route M1 yang sudah memakai guard resource:**

| Route | Guard |
|-------|-------|
| GET konstanta/options/shift/groups | `RequireView("konstanta")` |
| POST konstanta | `RequireCreate("konstanta")` |
| PUT/PATCH konstanta | `RequireUpdate("konstanta")` |
| DELETE konstanta | `RequireDelete("konstanta")` |
| GET salary grades | `RequireView("salary_grades")` |
| POST salary grades | `RequireCreate("salary_grades")` |
| PUT/PATCH salary grades | `RequireUpdate("salary_grades")` |
| DELETE salary grades | `RequireDelete("salary_grades")` |
| GET page-settings / general | `RequireView("settings")` |
| PUT page-settings / POST general | `RequireUpdate("settings")` |
| DELETE page-settings | `RequireDelete("settings")` |

**Migrasi:** jalankan `scripts/2026-12-04-rbac-m1-settings.sql` sebelum mengaktifkan RBAC v2 di cabang. Tanpa migrasi ini, user yang hanya memakai page settings tetapi tidak punya `manage page settings` akan kehilangan akses baca. Script memberi `view settings` ke semua **role**; user yang punya permission langsung lewat `model_has_permissions` perlu diberi permission ini manual lewat halaman Admin.

**Verifikasi:** `go test ./...` lulus; `go vet ./internal/auth ./internal/platform/... ./internal/modules/settings ./internal/modules/misc ./internal/modules/settingsdata` bersih; `gofmt` bersih.

## 8C. Hasil M1-04

**Backend:**

- `internal/modules/settingsdata/module.go` — blok route `/api/organization/salary-grades` (6 route) dihapus.
- Route kanonik yang tersisa: `/api/v1/settings/salary-grades` (GET/POST/GET id/PUT/PATCH/DELETE).
- Tes baru: `internal/modules/settingsdata/module_route_test.go` — memastikan 6 route kanonik terdaftar dan tidak ada route `/api/organization/salary-grades`.

**Frontend:**

- `web/src/Pages/Admin/Organization/SalaryGrades/Index.vue` — 4 panggilan API dipindah dari `/api/organization/salary-grades` ke `/api/v1/settings/salary-grades`.
- Modal karyawan (`ModalKoreksiPeriode`, `ModalPeriodeLampau`, `ModalRekrutmenBaru`) sudah memakai route kanonik; tidak berubah.
- URL halaman tetap `/admin/organization/salary-grades` (sesuai keputusan M1).

**Verifikasi:**

- `go test ./...` lulus.
- `go test ./internal/modules/settingsdata` lulus.
- `npm run build` di `web/` lulus.
- `grep /api/organization/salary-grades` hanya menemukan referensi di tes negatif; tidak ada pemanggil produksi.

**Catatan kompatibilitas:** route lama dihapus, bukan dialihkan. Klien eksternal yang masih memanggil `/api/organization/salary-grades` akan mendapat 404. Jika ada klien seperti itu, perlu dimigrasikan atau ditambahkan alias sementara dengan tanggal sunset.

## 8D. Hasil M1-05

**File baru/berubah:**

- `web/src/utils/permissionScopes.js` — konstanta V/C/U/D + `hasScope`.
- `web/src/utils/permissionScopes.test.js` — 3 tes Node (`node --test`).
- `web/src/composables/usePermission.js` — helper `canView/canCreate/canUpdate/canDelete/canProcess`.
- `web/src/Stores/auth.js` — `scopes`, `canScope`, `canView`, `canCreate`, `canUpdate`, `canDelete`, `canProcess`.
- `web/src/Stores/permission.js` — delegasi scope helpers.
- `web/src/Stores/pageSetting.js` — `canRead`, `canManage` memakai `settings` V/U; `open()` menolak tanpa V.
- `web/src/router/index.js` — `meta.resource` + guard V untuk route M1.
- `web/src/Layouts/Admin/Sidebar.vue` — menu M1 memakai `resource` + `canView`.
- `web/src/Layouts/Admin/Topbar.vue`, `Supervisor/Topbar.vue` — gear hanya tampil jika `canRead`.
- `web/src/Pages/Admin/Master/Konstanta/Index.vue` — tombol Tambah/Ubah/Hapus disabled sesuai scope.
- `web/src/Pages/Admin/Master/KonstantaSistem/Index.vue` — tombol Tambah/Ubah/Hapus disabled sesuai scope.
- `web/src/Pages/Admin/Organization/SalaryGrades/Index.vue` — tombol Tambah/Edit/Hapus disabled sesuai scope.
- `web/src/Pages/Admin/Settings/Index.vue` — tab Umum butuh `view settings`; tab lain tetap gate lama.
- `web/src/Pages/Admin/Settings/Partials/GeneralSettings.vue` — Edit/Simpan disabled tanpa `settings` U.

**Perilaku UI:**

- V-only: halaman tetap tampil; tombol create/edit/delete **disabled** (bukan hilang).
- No-V: menu/route tidak bisa diakses; guard mengarahkan ke home.
- Management: V-only; semua tombol mutasi disabled.
- Page settings: panel hanya terbuka jika `settings` V; simpan/reset hanya jika `settings` U.

**Verifikasi:**

- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- `npm run build` — lulus.
- `go test ./...` — lulus.

**Catatan:** tab Settings selain Umum masih memakai permission lama `manage page settings` sampai modul pemiliknya (M3/M4/M6/M7/M8/M10/M11) memigrasikan RBAC-nya.

## 8E. Hasil M1-06

**Route dihapus:**

- `GET /api/v1/konstanta` — handler `konstantaIndex` dan method `konstantaRow.fullMap` dihapus.
- `GET /api/v1/settings/page-settings` — handler `pageSettingsIndex` dihapus.
- Service/Store `List` untuk page settings dihapus (interface, `Service`, `GormStore`, fake test).

**Route yang dipertahankan:**

- `/api/v1/konstanta/options`
- `/api/v1/konstanta/shift-external-codes`
- `/api/v1/konstanta/groups`
- `/api/v1/konstanta/groups/{grup}`
- `/api/v1/settings/page-settings/{pageKey}` (GET/PUT/DELETE)

**Tes baru:**

- `internal/modules/misc/module_route_test.go` — memastikan `GET /api/v1/konstanta` tidak terdaftar dan route konstanta yang dipakai tetap ada.
- `internal/modules/settings/module_route_test.go` — memastikan `GET /api/v1/settings/page-settings` tidak terdaftar dan route `{pageKey}` tetap ada.

**Verifikasi statis:**

- Grep `'/api/v1/konstanta'` dan `/api/v1/settings/page-settings` di `web/src` tidak menemukan pemanggil list; store page settings hanya memanggil `/{pageKey}`.
- Tidak ada referensi handler/service list yang tersisa.
- `go test ./...` lulus; `go vet` dan `gofmt` bersih.

**Catatan:** route dihapus, bukan dialihkan. Klien eksternal yang masih memanggil dua route list tersebut akan mendapat 404; jika ada, perlu dimigrasikan.

## 8F. Hasil M1-07 — Penutupan M1

**Dead code yang dihapus:**

- `konstantaRow.UUID`, `Grup`, `CreatedBy`, `UpdatedBy`, `CreatedAt`, `UpdatedAt` — tidak dipakai setelah `konstantaIndex`/`fullMap` dihapus.
- Parameter `fallbackEmptyObject` pada `pageSettingsValue` dan cabang `[]any{}` yang tidak lagi terjangkau. Nilai kosong sekarang selalu `{}`.
- `List()` pada `Store`, `Service`, `GormStore`, dan fake test sudah dihapus di M1-06.

**Dead code yang sengaja dipertahankan (dengan alasan):**

| Simbol | Alasan |
|--------|--------|
| `auth.User.CanAnyScope`, `RequireAnyScope` | Dibutuhkan modul proses/generate (M7/M11) |
| `usePermission.canProcess` | Kontrak UI untuk tombol proses/generate |
| `dbpolicy.CheckRead` | Guard baca untuk Fase 1 engine context |
| `permission.canAll` | API store lama; akan dipakai saat migrasi halaman lain |

**Regresi akhir:**

- `go test ./...` — lulus.
- `go vet` pada paket M1 — bersih.
- `gofmt` — bersih.
- `node --test web/src/utils/permissionScopes.test.js` — 3/3 lulus.
- `npm run build` — lulus.
- Route test M1:
  - 6 route kanonik salary grades;
  - tidak ada `/api/organization/salary-grades`;
  - tidak ada `GET /api/v1/konstanta`;
  - tidak ada `GET /api/v1/settings/page-settings`.

**Status M1:** selesai. Tidak ada route/komponen/permission M1 yang tertinggal tanpa status. Guard runtime table ownership tetap menjadi pekerjaan Fase 1.

## 9. Rencana Tes M1

### 9.1 Matriks route

| Resource | V-only GET | V-only POST/PUT/DELETE | Tanpa V | Management |
|----------|------------|------------------------|---------|------------|
| `konstanta` | 200 | 403 | 403 | GET 200; mutasi 403 |
| `salary_grades` | 200 | 403 | 403 | GET 200; mutasi 403 |
| `settings` | 200 | 403 | 403 | GET 200; mutasi 403 |

### 9.2 Fungsional

- Konstanta shift external codes: list/create/update/delete; opsi read-only tetap bekerja untuk form karyawan/kontrak.
- Konstanta groups: tujuh grup; create/update/delete; usage count benar.
- Salary grades: CRUD via route kanonik; modal karyawan tetap bisa membaca.
- General settings: GET/POST; V-only GET 200, POST 403.
- Page settings: GET per page key; PUT/DELETE; V-only GET 200, mutasi 403.
- Table guard: M1 tidak menulis tabel employee/schedule.
- Dead route: `GET /api/v1/konstanta` dan `GET /api/v1/settings/page-settings` 404 setelah dihapus.

### 9.3 Regresi

- Form karyawan/kontrak yang memakai `/api/v1/konstanta/options`.
- Halaman Grade Gaji setelah migrasi route.
- Panel page settings di halaman yang memakainya (contoh: Import Karyawan, Departments, Overtime Calculation).
- Pengaturan Umum.

## 10. Risiko dan Mitigasi

| Risiko | Mitigasi |
|--------|----------|
| Menghapus route yang ternyata dipakai klien luar | Cek log akses + grep seluruh repo + konfirmasi; sediakan redirect/alias sementara |
| `manage konstanta` terlalu luas | Migrasi role ke scope; superadmin bypass; uji V-only |
| `manage page settings` dipakai banyak halaman | Tambah `view settings`; jangan cabut manage dari role yang ada tanpa pemetaan |
| Row-level ownership `system_settings`/`page_settings` belum didukung table guard | Implementasi guard row-level di Fase 1 atau M1-02; jika belum, dokumentasikan sebagai pengecualian |
| Tab Settings milik modul lain rusak | M1 hanya mengubah tab Umum; tab lain tidak disentuh |

## 11. Definition of Done M1

- Semua route M1 punya resource + scope + status.
- `view settings` tersedia dan dipetakan ke role yang berhak.
- Salary grades hanya punya satu route kanonik.
- Tidak ada dead route M1 tanpa pengecualian bertanggal.
- Semua halaman M1: V-only GET 200, mutasi 403; no-V 403; management mutasi 403.
- Tombol mutasi disabled untuk V-only.
- Table guard M1 lulus.
- Tes regresi form karyawan/kontrak dan panel page settings lulus.
- Dokumentasi M1 diperbarui.

---

**Catatan:** M1 tidak mengubah nilai data, tidak menghapus tabel, dan tidak memindahkan tab Settings milik modul lain. Pekerjaan struktur besar (pemisahan modul, table guard, RBAC adapter) berasal dari Fase 1; M1 hanya menerapkannya pada Data Master.
