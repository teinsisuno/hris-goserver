# Inventaris Baseline M3 — Employee

**Tanggal:** 5 Desember 2026 (revisi 2)
**Paket kerja:** M3-01 (baseline inventory)
**Status:** baseline terverifikasi dan dieksekusi 5 Des 2026 pada branch `m3-employee`; hasil ada di `docs/rencana-modul-m3-employee.md` §16. Verifikasi runtime (`cmd/routedump`, log akses) tetap dijalankan saat verifikasi akhir G-CORE.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A, `docs/rencana-modul-m3-employee.md`, dan pola `docs/inventaris-m2-org.md`.
**Cakupan:** `internal/modules/employees`, `internal/modules/employeedata`, bagian employee pada `internal/modules/settingsdata`, route Karyawan Titipan di `internal/modules/misc`; frontend `web/src/Pages/Admin/Employees/**`, halaman Karyawan Titipan (Reports), dan tab Extra EMP (Settings).

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Route backend M3 (method+path) | **149 registrasi (147 unik)** = 137 awal + 12 route Karyawan Titipan |
| Halaman/route frontend M3 | **21 halaman Employee + 2 halaman pindahan** (Karyawan Titipan, Karyawan Extra) |
| Permission string lama | **24** (ditambah permission titipan/extra yang sudah ada) |
| Tabel milik M3 | **15+** (termasuk `karyawan_titipan`, `karyawan_titipan_rosters`) |
| Penulis tabel M3 dari luar | **6 titik** (Payroll, Schedule, misc/titipan, settingsdata/extraemployees) |
| Kandidat dead/duplicate/orphan | **12** kelompok (2 koreksi: bukan dead) |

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
| Extra employees (Karyawan Extra) | 6 | `GET/POST /settings/extra-employees`; `GET/PUT/PATCH/DELETE /{id}` — **pindah ke `/api/v1/employees/karyawan-extra`** | `view/manage karyawan titipan` → resource `karyawan_extra` |
| Employee reserves | 5 | `GET/POST /settings/employee-reserves`; `GET/PUT/DELETE /{id}` — **dihapus** | `manage employee reserves` (retired) |
| Karyawan Titipan | 12 registrasi (10 unik) | `GET /api/v1/karyawan-titipan/periods`, `/roster`, `/`, `/{id}`; `POST /roster/generate`, `/roster/regenerate`, `/`; `PUT /roster/{id}`, `/{id}`; `DELETE /{id}` | `view/manage karyawan titipan` → resource `karyawan_titipan` |

Bukti utama: `internal/modules/employees/module.go:30-136`, `internal/modules/employeedata/module.go:13-135`, `internal/modules/settingsdata/module.go:51-111`, `internal/modules/misc/module.go:89-113`.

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
| `extra_employees` | M3/Employee (Karyawan Extra) | `extraemployees.go`, `payroll/gaji.go:623` (baca) |
| `karyawan_titipan`, `karyawan_titipan_rosters` | M3/Employee (Karyawan Titipan) | `misc/titipan.go` |
| `employee_reserves` | M3 legacy; route dihapus | `reserves.go:99+` (akan dihapus) |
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

**Pemetaan final M3:** 8 resource (`employees`, `employee_movements`, `employee_salaries`, `employee_contracts`, `employee_compensations`, `employee_grouping`, `karyawan_titipan`, `karyawan_extra`). `view/manage karyawan titipan` memetakan ke **dua** resource (titipan dan extra). `view employee data` dan `manage employee reserves` retired. Rincian di `docs/rencana-modul-m3-employee.md` §6.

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
| Karyawan Titipan (pindah dari Reports) | `/admin/employees/karyawan-titipan` (lama `/admin/reports/karyawan-titipan`) | `/api/v1/karyawan-titipan` | `karyawan_titipan` |
| Karyawan Extra (pindah dari Settings) | `/admin/employees/karyawan-extra` | `/api/v1/employees/karyawan-extra` | `karyawan_extra` |
| ~~PositionHistories~~ | `/employees/position-histories` | position-histories | **dihapus** (M3) |
| ~~Families~~ | `/employees/families` | families | **dihapus** (M3) |
| ~~Documents~~ | `/employees/documents` | documents, verify, download | **dihapus** (M3) |
| ~~Terminations~~ | `/employees/terminations` | terminations, approve, reject | **dihapus** (M3) |
| ~~Ordering~~ | `/employees/ordering` | ordering, auto-number, reorder | **dihapus** (M3) |

Bukti: `web/src/router/index.js:168-202,373-399`; sidebar Data Karyawan 8 item (`web/src/Layouts/Admin/Sidebar.vue:47-60`), ditambah Karyawan Titipan dan Karyawan Extra di M3.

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

| Temuan | Bukti | Status / tindakan |
|--------|-------|-------------------|
| `GET /employees/salary-grid/catalog` | `employeedata/module.go:24`; `salary.go:849` | **Dead** — 0 referensi frontend; hapus |
| `GET /employees/grouping/period/files` | `employeedata/module.go:36`; `period.go:598` | **Bukan dead** — dipakai `Salaries/Components/PeriodFileUpdateModal.vue:88`; pertahankan |
| `POST /employees/grouping/bulk-update` | `employeedata/module.go:119`; `grouping.go:260` | **Bukan dead** — dipakai `Grouping/Index.vue:292`; pertahankan |
| 5 route `/settings/employee-reserves` | `settingsdata/module.go:101-110` | **Dead** — hapus route + handler; tabel legacy |
| 4 route `/settings/employee-data/categories` | `settingsdata/module.go:53-60` | **Dead** — hapus |
| `GET /settings/employee-data/by-group/{code}` | `settingsdata/module.go:80-81` | **Dead** — hapus |
| Alias `position-histories` vs `work-histories` | `employees/module.go:117-121`; `workhistory_handlers.go:70,406-409` | **Hapus** bersama halaman PositionHistories |
| Duplikasi method multipart | `employees/module.go:82-84,90-91,95-96,130-131` | Sengaja untuk `_method=PUT`; dipertahankan |
| Halaman orphan | `router/index.js:183,199-202`; `Sidebar.vue:47-60` | **Hapus** Ordering, PositionHistories, Families, Documents, Terminations |
| Permission route fiktif | `router/index.js:396-398` | `view employee data` tidak dipakai backend; ganti resource `employees` |
| Dua konsep gaji | Salaries (salary-grid) vs GajiKaryawan (salary-records) | Saling tertaut; bukan duplikat route |
| Import preview vs store | employees/contracts/salary-records | Keduanya dipakai; pola token preview→store |

**Aturan:** verifikasi grep final dan route test tetap dijalankan sebelum penghapusan; koreksi di atas berasal dari grep 5 Des 2026.

---

## 8. Keputusan Final M3 (5 Des 2026)

1. **Karyawan Titipan** (`karyawan_titipan` + `karyawan_titipan_rosters`): bukan karyawan cabang, gaji dititipkan, tidak masuk payroll, muncul di laporan, punya kehadiran sendiri. Pindah dari menu Reports ke submenu Employee; resource `karyawan_titipan`.
2. **Karyawan Extra** (`extra_employees`, tab Extra EMP): pindah dari Settings ke submenu Employee; tetap dipakai payroll; resource `karyawan_extra`.
3. **`employee_salary_components`** milik M3.
4. **Halaman orphan** PositionHistories, Families, Documents, Terminations, dan **Ordering** dihapus.
5. **Alias `position-histories`** dihapus.
6. **`employee_reserves`** dihapus; tabel legacy.
7. **Import `contract_type`** memakai kolom opsional + fallback status.
8. **Kontrak dari Pengangkatan/Demosi**: nomor diurus sistem; `end_date` = start + durasi bulan; record berikutnya mulai `end_date + 1`.
9. **Notifikasi kontrak** dikirim ke semua role aktif.
10. **Transfer mid-period** mempertahankan membership periode berjalan di work base asal.
11. **Reference key** `employees.nip` → fallback `employees.employee_code`.
12. **Definisi karyawan aktif** tetap tidak diubah di M3 (SCH-01).

---

**Status:** baseline M3-01 selesai; rencana teknis ada di `docs/rencana-modul-m3-employee.md`. Eksekusi dimulai pada branch `m3-employee`.
