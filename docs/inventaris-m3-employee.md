# Inventaris Baseline M3 — Employee

**Tanggal:** 5 Desember 2026
**Paket kerja:** M3-01 (baseline inventory)
**Status:** baseline awal — belum ada perubahan kode M3; verifikasi runtime (`cmd/routedump`, log akses) masih diperlukan.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A dan pola `docs/inventaris-m2-org.md`.
**Cakupan:** `internal/modules/employees`, `internal/modules/employeedata`, bagian employee pada `internal/modules/settingsdata`; frontend `web/src/Pages/Admin/Employees/**`.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Route backend M3 (method+path) | **137** |
| Halaman/route frontend M3 | **21** |
| Permission string lama | **24** |
| Tabel milik M3 | **13+** |
| Penulis tabel M3 dari luar | **4** titik |
| Kandidat dead/duplicate/orphan | **9** kelompok |

---

## 2. Route Backend M3

Mount: `internal/router/router.go:53-55` (settingsdata, employees, employeedata).

| Area | Jml | Route | Permission lama |
|------|-----|-------|-----------------|
| Import karyawan | 3 | `GET /api/v1/employees/import/columns`; `POST /api/v1/employees/import/preview`; `POST /api/v1/employees/import` | `import employees` |
| Pengelolaan | 1 | `GET /api/v1/employees/management` | `view employee movements` |
| Ordering | 3 | `GET /api/v1/employees/ordering`; `POST /ordering/auto-number`; `POST /ordering/reorder` | `manage employee grouping` |
| Export | 1 | `GET /api/v1/employees/export` | `export employees` |
| Baca karyawan | 9 | `GET /employees`, `/stats`, `/options`, `/placement`, `/{employee}`, `/{employee}/work-histories`, `/{employee}/position-histories`, `/{employee}/families`, `/{employee}/documents` | `view employees` |
| CRUD karyawan + keluarga/dokumen/placement | 15 | `POST /employees`; `PUT/POST/PATCH /{employee}`; `PATCH /{employee}/toggle-status`; `POST /placement`; families/doc CRUD; `POST documents/{document}/verify` | `create employees`, `edit employees` |
| Download dokumen | 1 | `GET /{employee}/documents/{document}/download` | `view employees` |
| Hapus karyawan | 1 | `DELETE /{employee}` | `delete employees` |
| Movements/work histories | 11 | `POST /{employee}/movements`; `POST /{employee}/work-histories`; `POST .../historical`; `PATCH/PUT/DELETE .../{history}`; `PATCH .../periode-aktif`; alias `/position-histories` | `manage employee movements` |
| Terminasi | 7 | `GET /{employee}/terminations`; `POST /{employee}/terminations`; `PUT/POST/DELETE /{termination}`; `POST approve`; `POST reject` | `view employee movements`, `terminate employees` |
| Salary grid/records | 25 | `GET /salary-grid`, `/catalog`, `/periods`, `/export`; `POST /salary-grid/toggle`, `/bulk`, `/prepare-preview`, `/prepare`; `GET/POST/PUT/DELETE /salary-records`; `POST /salary-records/import[/preview]`; period grouping | `view/edit/import employee salaries` |
| Contracts | 11 | `GET /contracts`, `/stats`, `/expired`, `/export`, `/{employee}/contracts`, `.../print`; `POST /contracts/import[/preview]`; `POST/PUT/DELETE /{employee}/contracts` | `view/export/import/create/edit/delete employee contracts` |
| Compensation | 10 | `GET /compensation`, `/periods`, `/export`, `/print`, `/{employee}/compensations`; group CRUD; `PATCH mark-paid/mark-unpaid` | `view/manage compensations` |
| Grouping + working groups | 14 | grouping board, groups, tab-settings; working-groups, positions, employees, rename | `manage employee grouping` |
| Employee-data (settingsdata) | 14 | categories, groups, group-settings, `by-group/{code}`, `pay-periods` | `view employees`, `manage employee grouping` |
| Extra employees | 6 | `GET/POST /settings/extra-employees`; `GET/PUT/PATCH/DELETE /{id}` | `view/manage karyawan titipan` |
| Employee reserves | 5 | `GET/POST /settings/employee-reserves`; `GET/PUT/DELETE /{id}` | `manage employee reserves` |

Bukti utama: `internal/modules/employees/module.go:30-136`, `internal/modules/employeedata/module.go:13-135`, `internal/modules/settingsdata/module.go:51-111`.

---

## 3. Tabel MySQL

| Tabel | Pemilik wajar | Bukti tulis |
|-------|---------------|-------------|
| `employees`, `employee_profiles` | M3/employees | `crud.go:205`, `import.go:1131`, `import_2026.go:325` |
| `employee_families`, `employee_documents` | M3/employees | `families_documents.go:143,421` |
| `employee_work_histories` | M3/employees | `workhistory_service.go` |
| `employee_terminations` | M3/employees | `terminations.go:286`, `workhistory_service.go:551` |
| `employee_contracts` | M3/employeedata + engine | `contracts.go`; `workhistory_service.go:367` |
| `employee_salaries`, `employee_salary_components` | M3/employeedata | `salary.go:519,996`; `period.go:400,479` |
| `employee_period_members` | M3/employeedata | `period.go:372-400` |
| `employee_compensations` | M3/employeedata | `compensation.go:351,669` |
| `employee_group_masters`, `employee_group_members`, `employee_group_settings` | M3/employeedata + settingsdata | `grouping.go:419,533`; `settingsdata/employeedata.go` |
| `extra_employees`, `employee_reserves` | M3/settingsdata | `extraemployees.go`, `reserves.go:99+` |
| `employee_groups` (legacy) | tidak jelas; hanya dibaca | `settingsdata/employeedata.go:454`; `attendance/prepare.go:892` |
| `pay_periods` | Payroll (M11) | M3 read-only |
| `pay_records` | Payroll (M11) | M3 read-only (lock check) |
| `salary_components` | Payroll config (M11) | M3 read-only |
| `work_bases`, `departments`, `positions` | Org (M2) | read-only |
| `konstanta` | M1 | read-only |
| `companies`, `branches`, `page_settings` | Org/Settings | read-only |
| `att_*`, `sch_employee_shift_rosters` | Attendance/Schedule | read-only |

---

## 4. Permission String Lama M3 (24)

`import employees`, `view employee movements`, `manage employee movements`, `manage employee grouping`, `export employees`, `view employees`, `create employees`, `edit employees`, `delete employees`, `terminate employees`, `view employee salaries`, `edit employee salaries`, `import employee salaries`, `view employee contracts`, `export employee contracts`, `import employee contracts`, `create employee contracts`, `edit employee contracts`, `delete employee contracts`, `view compensations`, `manage compensations`, `view karyawan titipan`, `manage karyawan titipan`, `manage employee reserves`.

Di luar cakupan employee, `settingsdata` juga memakai `view bpjs`, `manage bpjs configs`, `view reports`, `manage report configs`, dan resource `salary_grades` — milik modul lain.

---

## 5. Halaman Frontend M3

| Halaman | Route | API utama | Permission route |
|---------|-------|-----------|------------------|
| Karyawan/Index | `/admin/employees/daftar-karyawan` | `/employees`, `/stats`, `/options`, `/export` | `view employees` |
| Karyawan/Show | `/employees/:id` | detail + families/documents/contracts/salary-records/terminations/work-histories | `view employees` |
| Karyawan/Create | `/employees/create` | `POST /employees`, options | `create employees` |
| Karyawan/Edit | `/employees/:id/edit` | `PUT/POST /employees/{id}` | `edit employees` |
| Import.vue | `/employees/import` | import columns/preview/store | `import employees` |
| PengelolaanKaryawan | `/employees/pengelolaan-karyawan` | management, movements, terminations | `view employee movements` |
| Contracts/Index | `/employees/contracts` | contracts, stats, expired, export, CRUD | `view employee contracts` |
| Contracts/Import | `/employees/contracts/import` | contract import | `import employee contracts` |
| Kompensasi | `/employees/kompensasi` | compensation, periods, groups | `view compensations` |
| Grouping | `/employees/grouping` | grouping, groups, tab-settings | `manage employee grouping` |
| KelompokKerja | `/employees/kelompok-kerja` | working-groups | `manage employee grouping` |
| Ordering | `/employees/ordering` | ordering, auto-number, reorder | `manage employee grouping` |
| Salaries | `/employees/salaries` | salary-grid, period grouping | `view employee salaries` |
| SalaryComponents | `/employees/salaries/komponen` | `/settings/payroll-configs/components` | `manage payroll configs` (M11) |
| GajiKaryawan/Index | `/employees/gaji-karyawan` | salary-records, catalog, employees, entitlements | `view employee salaries` |
| GajiKaryawan/Detail | `/employees/gaji-karyawan/:id` | salary-records/{id} | `view employee salaries` |
| GajiKaryawan/Import | `/employees/gaji-karyawan/import` | salary import | `import employee salaries` |
| PositionHistories | `/employees/position-histories` | position-histories | `view employee data` (**tidak ada di backend**) |
| Families | `/employees/families` | families | `view employee data` (**tidak ada**) |
| Documents | `/employees/documents` | documents, verify, download | `view employee data` (**tidak ada**) |
| Terminations | `/employees/terminations` | terminations, approve, reject | `terminate employees` |

Bukti: `web/src/router/index.js:168-202,373-399`; sidebar hanya 8 item (`web/src/Layouts/Admin/Sidebar.vue:47-60`).

---

## 6. Pemakaian Lintas Modul

### 6.1 Penulisan ke tabel M3 dari luar

| Modul | Tabel | Bukti |
|-------|-------|-------|
| Payroll | `employee_profiles` (create/update) | `internal/modules/payroll/gaji.go:1437,1444` |
| Schedule | `employee_group_masters/members` (create) | `internal/modules/schedule/groups.go:397,423` |
| Settings | `salary_components` (milik Payroll/M11, bukan M3) | `internal/modules/settings/payroll_configs.go:194,281,308` |
| Domain helper | `employee_work_histories.periode_aktif` | `internal/domain/helpers.go:86,90` |

Tidak ditemukan tulisan dari modul lain ke `employees`, `employee_salaries`, `employee_contracts`, `employee_terminations`, `employee_compensations`, `employee_families`, `employee_documents`.

### 6.2 Pembacaan langsung tabel M3 dari modul lain

| Modul | Tabel dibaca | Bukti |
|-------|--------------|-------|
| Attendance | `employee_work_histories`, `employee_salaries`, `employee_contracts`, `employee_group_*` | `manualsync.go:314`; `overtime_engine_job.go:358`; `recap.go:116,139` |
| Dashboard | `employee_work_histories`, `employee_contracts`, `employee_salaries`, `employee_group_*` | `dashboard/module.go:112,163,428,527` |
| Reports | `employee_salaries`, `employee_work_histories`, `employee_profiles`, `employee_compensations`, `employee_contracts` | `service.go:142`; `shared.go:463,516`; `handlers_pph.go:197` |
| Payroll | `employee_profiles`, `employee_work_histories`, `employee_salaries`, `extra_employees` | `util.go:696-700`; `bpjs.go:65`; `gaji.go:623,1410`; `thr.go:102` |
| Leave | `employees`, `employee_work_histories` | `accrual.go:250,257` |
| Org | `employee_work_histories` (usage count) | `departments.go:185`; `positions.go:188`; `workbases.go:376` |
| Schedule | `employees`, `employee_group_*` | `groups.go:220,294` |
| Misc/mobile | `employees`, `employee_work_histories` | `mobile.go:33,488,522` |
| Nonemployee | `employees`, `employee_profiles` | `master.go:592,601` |
| Kasbon | `employees` | `module.go:127` |
| Settings | `employee_salaries` (cek kolom) | `payroll_configs.go:440` |

---

## 7. Kandidat Dead/Duplicate/Orphan

| Temuan | Bukti | Catatan |
|--------|-------|---------|
| `GET /employees/salary-grid/catalog` | `employeedata/module.go:24`; `salary.go:849` | 0 referensi frontend |
| `GET /employees/grouping/period/files` | `employeedata/module.go:36`; `period.go:598` | 0 referensi frontend |
| `POST /employees/grouping/bulk-update` | `employeedata/module.go:119`; `grouping.go:260` | 0 referensi frontend |
| 5 route `/settings/employee-reserves` | `settingsdata/module.go:101-110` | 0 referensi frontend; tidak ada halaman |
| 4 route `/settings/employee-data/categories` | `settingsdata/module.go:53-60` | 0 referensi frontend |
| `GET /settings/employee-data/by-group/{code}` | `settingsdata/module.go:80-81` | 0 referensi frontend |
| Alias `position-histories` vs `work-histories` | `employees/module.go:117-121`; `workhistory_handlers.go:70,406-409` | Mesin sama; alias lama dipakai halaman PositionHistories |
| Duplikasi method multipart | `employees/module.go:82-84,90-91,95-96,130-131` | Sengaja untuk `_method=PUT`; kandidat konsolidasi |
| Halaman orphan | `router/index.js:183,199-202`; `Sidebar.vue:47-60` | Ordering, PositionHistories, Families, Documents, Terminations tanpa link sidebar |
| Permission route fiktif | `router/index.js:396-398` | `view employee data` tidak dipakai backend; backend memakai `view employees` |
| Dua konsep gaji | Salaries (salary-grid) vs GajiKaryawan (salary-records) | Saling tertaut; bukan duplikat route |
| Import preview vs store | employees/contracts/salary-records | Keduanya dipakai; pola token preview→store |

**Aturan:** status “kandidat” belum final; verifikasi runtime/log akses dan grep seluruh repo diperlukan sebelum penghapusan.

---

## 8. Pertanyaan/Keputusan Awal untuk Rencana M3

1. **Karyawan titipan & employee reserves**: masuk M3 atau M9 Non-Employee? Saat ini route berada di `settingsdata` dan permission-nya `karyawan titipan`/`employee reserves`.
2. **`employee_salary_components`**: milik M3 atau M11 Payroll? Tabel dipakai salary grid/period dan payroll.
3. **Alias `position-histories` vs `work-histories`**: pertahankan alias sampai halaman PositionHistories dimigrasikan, atau konsolidasikan di M3?
4. **Halaman orphan** (Ordering, PositionHistories, Families, Documents, Terminations): tambah ke sidebar, atau hapus route/halaman yang tidak dipakai?
5. **`employee_groups` legacy**: pemilik dan nasibnya.
6. **Definisi karyawan aktif** tetap tidak diubah di M3 (SCH-01).

---

**Status:** baseline M3-01. Rencana teknis M3 disusun pada sesi berikutnya setelah user menulis “kita lanjutkan M3”.
