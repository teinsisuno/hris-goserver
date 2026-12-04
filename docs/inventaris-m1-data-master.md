# Inventaris Baseline M1 — Data Master

**Tanggal:** 4 Desember 2026
**Paket kerja:** M1-01 (baseline inventory)
**Status:** baseline — belum ada perubahan kode
**Dasar:** `docs/rencana-modul-m1-data-master.md`
**Metode:** pembacaan route registrasi Go, handler, pemakaian frontend (`grep`), dan pemakaian tabel. Verifikasi runtime (`cmd/routedump`, log akses) masih diperlukan untuk status final route yang ditandai kandidat.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Route backend M1 (raw) | **29** |
| Route backend M1 setelah konsolidasi duplikat | **23** |
| Route backend M1 setelah kandidat dead route dihapus | **21** |
| Pasangan route duplikat salary grades | **6 pasang** (12 route) |
| Halaman/komponen M1 yang dimiliki | **4 halaman + 1 panel + 1 store** |
| Resource RBAC M1 | `konstanta`, `salary_grades`, `settings` |
| Tabel bisnis milik M1 | `konstanta`, `salary_grades`, `system_settings` (grup `general`) |
| Tabel layanan platform | `page_settings` — dibaca hampir semua modul; service dibangun M1 |
| Permission lama yang dipakai | 7 string |
| Permission baru yang dibutuhkan | `view settings` |
| Kandidat dead route | 2 |
| Kandidat duplikat route | 6 pasang |
| Pembaca tabel langsung di luar M1 | 10+ lokasi (lihat §6) |

---

## 2. Route Backend M1

### 2.1 Konstanta

Sumber: `internal/modules/misc/module.go:69-83`.

| # | Method | Path | Permission | Handler | Status |
|---|--------|------|------------|---------|--------|
| 1 | GET | `/api/v1/konstanta` | `view konstanta` | `konstantaIndex` | **Kandidat dead** — tidak dipanggil frontend |
| 2 | GET | `/api/v1/konstanta/options` | `view konstanta` | `konstantaOptions` | Aktif — form karyawan/kontrak |
| 3 | GET | `/api/v1/konstanta/shift-external-codes` | `view konstanta` | `konstantaShiftCodes` | Aktif — halaman Konstanta |
| 4 | GET | `/api/v1/konstanta/groups` | `view konstanta` | `konstantaGroupsIndex` | Aktif — halaman Konstanta Sistem |
| 5 | GET | `/api/v1/konstanta/groups/{grup}` | `view konstanta` | `konstantaGroupRows` | Aktif |
| 6 | POST | `/api/v1/konstanta/shift-external-codes` | `manage konstanta` | `konstantaStoreShiftCode` | Aktif |
| 7 | PUT | `/api/v1/konstanta/shift-external-codes/{id}` | `manage konstanta` | `konstantaUpdateShiftCode` | Aktif |
| 8 | DELETE | `/api/v1/konstanta/shift-external-codes/{id}` | `manage konstanta` | `konstantaDestroyShiftCode` | Aktif |
| 9 | POST | `/api/v1/konstanta/groups/{grup}` | `manage konstanta` | `konstantaGroupStore` | Aktif |
| 10 | PUT | `/api/v1/konstanta/groups/{grup}/{id}` | `manage konstanta` | `konstantaGroupUpdate` | Aktif |
| 11 | DELETE | `/api/v1/konstanta/groups/{grup}/{id}` | `manage konstanta` | `konstantaGroupDestroy` | Aktif |

**Catatan:** `GET /api/v1/konstanta` tidak dipanggil frontend. Sebelum dihapus, cek log akses dan kemungkinan klien mobile/desktop.

### 2.2 Salary grades

Sumber: `internal/modules/settingsdata/module.go:20-21,117-128`.

| # | Method | Path | Permission | Handler | Status |
|---|--------|------|------------|---------|--------|
| 12 | GET | `/api/v1/settings/salary-grades` | `view salary_grades` | `salaryGradesIndex` | Aktif — modal karyawan |
| 13 | POST | `/api/v1/settings/salary-grades` | `create salary_grades` | `salaryGradesStore` | **Duplikat** |
| 14 | GET | `/api/v1/settings/salary-grades/{id}` | `view salary_grades` | `salaryGradesShow` | Aktif |
| 15 | PUT | `/api/v1/settings/salary-grades/{id}` | `edit salary_grades` | `salaryGradesUpdate` | **Duplikat** |
| 16 | PATCH | `/api/v1/settings/salary-grades/{id}` | `edit salary_grades` | `salaryGradesUpdate` | **Duplikat** |
| 17 | DELETE | `/api/v1/settings/salary-grades/{id}` | `delete salary_grades` | `salaryGradesDestroy` | **Duplikat** |
| 18 | GET | `/api/organization/salary-grades` | `view salary_grades` | `salaryGradesIndex` | Aktif — halaman Grade Gaji |
| 19 | POST | `/api/organization/salary-grades` | `create salary_grades` | `salaryGradesStore` | Aktif |
| 20 | GET | `/api/organization/salary-grades/{id}` | `view salary_grades` | `salaryGradesShow` | Aktif |
| 21 | PUT | `/api/organization/salary-grades/{id}` | `edit salary_grades` | `salaryGradesUpdate` | Aktif |
| 22 | PATCH | `/api/organization/salary-grades/{id}` | `edit salary_grades` | `salaryGradesUpdate` | Aktif |
| 23 | DELETE | `/api/organization/salary-grades/{id}` | `delete salary_grades` | `salaryGradesDestroy` | Aktif |

**Keputusan baseline:** route kanonik = `/api/v1/settings/salary-grades`. Route `/api/organization/salary-grades` (18–23) dihapus setelah halaman Grade Gaji dimigrasikan. Enam route kanonik (12–17) tetap; mutation-nya menjadi aktif setelah halaman dimigrasikan.

### 2.3 Shared settings

Sumber: `internal/modules/settings/module.go:20-40`.

| # | Method | Path | Permission | Handler | Status |
|---|--------|------|------------|---------|--------|
| 24 | GET | `/api/v1/settings/page-settings` | `manage page settings` | `pageSettingsIndex` | **Kandidat dead** — store hanya memanggil `/{pageKey}` |
| 25 | GET | `/api/v1/settings/page-settings/{pageKey}` | **tidak ada** (hanya auth) | `pageSettingShow` | Aktif — **celah otorisasi** |
| 26 | PUT | `/api/v1/settings/page-settings/{pageKey}` | `manage page settings` | `pageSettingUpdate` | Aktif |
| 27 | DELETE | `/api/v1/settings/page-settings/{pageKey}` | `manage page settings` | `pageSettingDestroy` | Aktif |
| 28 | GET | `/api/v1/settings/general` | `manage page settings` | `getGeneral` | Aktif — tab Umum |
| 29 | POST | `/api/v1/settings/general` | `manage page settings` | `updateGeneral` | Aktif |

**Catatan:** `pageSettingShow` mengembalikan `can_manage`, tetapi route-nya sendiri tidak memeriksa permission. Di bawah V/C/U/D, route ini harus memakai `RequireView("settings")`.

---

## 3. Halaman dan Route Frontend M1

| Route | Nama | File | Permission route | API utama |
|-------|------|------|------------------|-----------|
| `/admin/master/konstanta` | `master.konstanta` | `Pages/Admin/Master/Konstanta/Index.vue` | `view konstanta` | `/api/v1/konstanta/shift-external-codes` |
| `/admin/master/konstanta-sistem` | `master.konstanta-sistem` | `Pages/Admin/Master/KonstantaSistem/Index.vue` | `view konstanta` | `/api/v1/konstanta/groups` |
| `/admin/organization/salary-grades` | `salary-grades` | `Pages/Admin/Organization/SalaryGrades/Index.vue` | `view salary_grades` | `/api/organization/salary-grades` |
| `/admin/settings` | `settings` | `Pages/Admin/Settings/Index.vue` | `manage page settings` | tab Umum: `/api/v1/settings/general` |

Bukti: `web/src/router/index.js:159,163-164,283,369,462-464`; sidebar `web/src/Layouts/Admin/Sidebar.vue:35-36,163-164`.

### 3.1 Komponen/Store M1

| File | Fungsi | Status |
|------|--------|--------|
| `web/src/Stores/pageSetting.js` | Store page settings; endpoint `/{pageKey}` | Aktif; komentar role lama perlu diganti permission |
| `web/src/composables/usePageSetting.js` | Composable pendaftaran panel halaman | Aktif |
| `web/src/Components/PageSettingOffcanvas.vue` | Panel pengaturan halaman | Aktif |
| `web/src/Pages/Admin/Settings/Partials/GeneralSettings.vue` | Tab Umum | Aktif |

### 3.2 Kepemilikan tab Settings

| Tab | Pemilik | Tindakan M1 |
|-----|---------|-------------|
| Umum | M1 | Ubah RBAC/UI |
| Karyawan | M3 | Jangan ubah |
| EXTRA EMP | M3 | Jangan ubah |
| Pola Kerja | M4 | Jangan ubah |
| Absensi & Lembur | M7 | Jangan ubah |
| Penggajian & Pajak | M11/M8/M10 | Jangan ubah |
| Cuti | M6 | Jangan ubah |
| Cek Jadwal | M4/M7 | Jangan ubah |

**Catatan:** halaman `/admin/settings` adalah shell lintas modul. M1 hanya memiliki tab **Umum**; tab lain tidak dihapus sampai modul pemiliknya mengerjakan pemindahan.

---

## 4. Peta Panggilan Frontend → Endpoint M1

### 4.1 Halaman M1

| Pemanggil | Method | Endpoint |
|-----------|--------|----------|
| `Master/Konstanta/Index.vue` | GET/POST/PUT/DELETE | `/api/v1/konstanta/shift-external-codes` |
| `Master/KonstantaSistem/Index.vue` | GET/POST/PUT/DELETE | `/api/v1/konstanta/groups` |
| `Organization/SalaryGrades/Index.vue` | GET/POST/PUT/DELETE | `/api/organization/salary-grades` |
| `Settings/Partials/GeneralSettings.vue` | GET/POST | `/api/v1/settings/general` |
| `Stores/pageSetting.js` | GET/PUT/DELETE | `/api/v1/settings/page-settings/{pageKey}` |

### 4.2 Konsumen read-only M1

| Pemanggil | Endpoint | Data |
|-----------|----------|------|
| `Employees/Contracts/Form.vue` | `/api/v1/konstanta/options?grup=contract_type|contract_status` | Opsi kontrak |
| `Employees/Contracts/Index.vue` | `/api/v1/konstanta/options?grup=contract_type|contract_status` | Filter kontrak |
| `Employees/Karyawan/Components/ModalKoreksiPeriode.vue` | `/api/v1/konstanta/options`, `/api/v1/settings/salary-grades` | Status & grade |
| `Employees/Karyawan/Components/ModalPeriodeLampau.vue` | idem | Status & grade |
| `Employees/Karyawan/Components/ModalRekrutmenBaru.vue` | idem | Status & grade |
| `Employees/PengelolaanKaryawan/Components/ModalPengakhiran.vue` | `/api/v1/konstanta/options?grup=termination_type` | Jenis pengakhiran |
| `Employees/Import.vue` | `/api/v1/settings/page-settings/{pageKey}` (via store) | Pemetaan kolom |
| `Organization/Departments/Index.vue` | page settings (via store) | Kolom & per page |
| `Attendance/OvertimeCalculation/Index.vue` | page settings (via store) | Aturan tampilan |
| `Settings/Partials/PayrollSettings.vue` | tautan ke `/admin/organization/salary-grades` | Navigasi |

**Implikasi:** perubahan pada `konstanta`/`salary_grades`/page settings harus menjaga kontrak read-only ini. M1 tidak boleh menghapus endpoint options atau GET salary grades.

---

## 5. Kepemilikan dan Pemakaian Tabel

### 5.1 Ringkasan

| Tabel | Pemilik | Writer | Reader langsung | Catatan |
|-------|---------|--------|-----------------|---------|
| `konstanta` | M1 | `misc/konstanta.go`, `misc/konstanta_groups.go`, `db/konstanta_seed.go` | attendance, dashboard, employeedata, employees, misc/mobile, schedule | Banyak modul membaca langsung; kandidat migrasi ke repository M1 |
| `salary_grades` | M1 | `settingsdata/salarygrades.go` | `settingsdata`; referensi validasi di `employees/workhistory_handlers.go:203` | Tidak ada query tulis di luar M1 |
| `page_settings` | **Platform/pagesettings** (M1 membangun service) | `settings/page_settings.go` | `attendance/overtime.go:54`, `employees/import.go:185` | Akan dibaca hampir semua modul; dua pembaca langsung saat ini harus migrasi ke service |
| `system_settings` | Shared (row-level) | `settings/system_settings.go` (general + grup lain), `leave/settings.go` (leave) | `attendance/recap.go:64`, `payroll/gaji.go:1187`, `payroll/util.go:383,394`, `leave/settings.go` | M1 hanya grup `general`; grup lain milik modul masing-masing |

### 5.2 Pembaca langsung `konstanta`

| File | Baris | Modul |
|------|-------|-------|
| `internal/modules/attendance/util.go` | 848 | Attendance |
| `internal/modules/dashboard/module.go` | 145 | Dashboard |
| `internal/modules/employeedata/helpers.go` | 376 | Employee data |
| `internal/modules/employees/konstanta.go` | 42 | Employee |
| `internal/modules/employees/management_ordering.go` | 65 | Employee |
| `internal/modules/misc/mobile.go` | 171 | Mobile |
| `internal/modules/schedule/shifts.go` | 28 | Schedule |

**Rekomendasi M1-02:** sediakan repository/service `konstanta` dan migrasikan pembaca langsung secara bertahap. M1 tidak mengubah modul lain di paket M1 ini; pembaca langsung dicatat sebagai utang teknis yang harus ditutup sebelum G-CORE.

### 5.3 Pembaca langsung `page_settings`

| File | Baris | Modul | Tindakan |
|------|-------|-------|----------|
| `internal/modules/attendance/overtime.go` | 54 | Attendance | Ganti ke service `platform/pagesettings` saat M7 |
| `internal/modules/employees/import.go` | 185 | Employee | Ganti ke service `platform/pagesettings` saat M3 |

**Rekomendasi:** M1-02 mendefinisikan service `platform/pagesettings` dengan API `Get(pageKey)`, `Set(pageKey, settings)`, dan registry `page_key → pemilik`. Karena setiap halaman di setiap modul akan punya pengaturan, service ini adalah **kontrak lintas modul**, bukan detail internal M1. Modul lain tidak boleh query `page_settings` langsung setelah service tersedia; pengecualian sementara dicatat di table guard.

### 5.4 Pembaca/penulis `system_settings` di luar M1

| File | Baris | Grup | Modul |
|------|-------|------|-------|
| `internal/modules/attendance/recap.go` | 64 | `general`/fixed_working_day | Attendance (read) |
| `internal/modules/payroll/gaji.go` | 1187 | — | Payroll (read) |
| `internal/modules/payroll/util.go` | 383,394 | — | Payroll (read) |
| `internal/modules/leave/settings.go` | 60,205-220 | `leave` | Leave (read/write) |

**Rekomendasi:** `system_settings` memakai **row-level ownership** per `group`. M1 hanya memiliki `general`; modul lain memiliki grupnya. Table guard harus mendukung policy per grup, atau akses lewat service settings bersama.

---

## 6. Inventaris Permission

### 6.1 Permission lama yang dipakai

| Permission | Dipakai di | Resource | Scope turunan |
|------------|-----------|----------|---------------|
| `view konstanta` | backend + sidebar + route | `konstanta` | V |
| `manage konstanta` | backend + `KonstantaSistem/Index.vue` | `konstanta` | V+C+U+D |
| `view salary_grades` | backend + route + 3 modal | `salary_grades` | V |
| `create salary_grades` | backend | `salary_grades` | C |
| `edit salary_grades` | backend | `salary_grades` | U |
| `delete salary_grades` | backend | `salary_grades` | D |
| `manage page settings` | backend + sidebar + route + store | `settings` | V+U+D |

### 6.2 Permission baru yang dibutuhkan

| Permission | Resource | Scope | Alasan |
|------------|----------|-------|--------|
| `view settings` | `settings` | V | V-only harus bisa membuka `/admin/settings` dan membaca page settings; saat ini route memakai `manage page settings` |

### 6.3 Kesenjangan

- `GET /api/v1/settings/page-settings/{pageKey}` tidak memakai permission.
- `GET /api/v1/settings/general` memakai `manage page settings`, sehingga V-only tidak bisa membaca.
- `manage konstanta` menggabungkan C/U/D; role yang hanya boleh create/edit/delete tidak bisa dibedakan tanpa scope.
- `manage page settings` menggabungkan page settings dan general settings.
- `view settings` belum ada di katalog permission.

---

## 7. Kandidat Dead/Duplicate Route

| ID | Temuan | Bukti | Klasifikasi | Verifikasi |
|----|--------|-------|-------------|------------|
| M1-D1 | `GET /api/v1/konstanta` tidak dipanggil frontend | grep `web/src` | Kandidat dead | Log akses + klien mobile/desktop |
| M1-D2 | `GET /api/v1/settings/page-settings` tidak dipanggil store | `Stores/pageSetting.js` hanya `/{pageKey}` | Kandidat dead | Log akses + halaman lain |
| M1-D3 | 6 pasang route salary grades | `settingsdata/module.go:20-21,117-128` | Duplikat | Migrasi halaman Grade Gaji |
| M1-D4 | `GET page-settings/{pageKey}` tanpa permission | `settings/module.go:22` | Celah otorisasi | Test 403 |
| M1-D5 | Route `/admin/settings` memakai `manage page settings` | `router/index.js:464` | RBAC tidak sesuai V/C/U/D | Test V-only |
| M1-D6 | Tombol CRUD Grade Gaji/Konstanta belum disabled untuk V-only | `SalaryGrades/Index.vue`; `Master/Konstanta/Index.vue` | UI gap | Test V-only |
| M1-D7 | Komentar `pageSetting.js` menyebut role superadmin/hrmanager | `Stores/pageSetting.js` | Dokumentasi usang | Ganti permission |
| M1-D8 | Komentar `router/index.js` menyebut “grup lain masih dikelola seeder” | `router/index.js:162` | Dokumentasi usang | Konstanta Sistem sudah mengelola grup |

**Aturan penghapusan:** route hanya dihapus setelah (a) grep seluruh repo, (b) log akses, (c) konfirmasi tidak ada klien luar, (d) redirect/alias bila perlu. Status “kandidat” belum final.

**Status M1-D3:** selesai di M1-04 — `/api/organization/salary-grades` dihapus; halaman Grade Gaji dan modal karyawan memakai `/api/v1/settings/salary-grades`.

**Status M1-D1/M1-D2:** selesai di M1-06 — `GET /api/v1/konstanta` dan `GET /api/v1/settings/page-settings` dihapus setelah verifikasi statis; route test memastikan keduanya tidak terdaftar.

---

## 8. Temuan Struktural untuk M1-02/M1-03

1. **Paket `settings` mencampur banyak modul.** `system_settings.go` menangani general, employee, payroll, work pattern; `module.go` mendaftarkan page settings, general, employee, payroll, work pattern, cek jadwal. M1 hanya boleh menyentuh general/page settings. Jangan memindahkan handler modul lain di M1.
2. **Paket `settingsdata` mencampur banyak modul.** `module.go` mendaftarkan salary grades, BPJS configs, report configs, employee grouping, extra employees, reserves. M1 hanya salary grades.
3. **`konstanta` dibaca langsung oleh 7 modul.** M1 perlu repository/service dan migrasi bertahap; jangan mengubah query modul lain di M1.
4. **`page_settings` adalah layanan lintas modul.** Hampir setiap halaman/modul akan memakainya. M1-02 harus membangun service `platform/pagesettings` + registry `page_key → pemilik`; pembaca langsung Attendance/Employee dicatat sebagai pengecualian sampai modulnya dikerjakan.
5. **`system_settings` dipakai lintas grup.** Butuh row-level ownership; M1 hanya grup `general`.
6. **`employees/workhistory_handlers.go:203`** memakai `salary_grades` sebagai referensi validasi; bukan query tulis, tetapi perlu dipastikan tetap kompatibel.

---

## 9. Baseline Keputusan

1. **Salary grades dimiliki M1**, meskipun halaman berada di `/admin/organization/salary-grades`. URL halaman tidak diubah di M1.
2. **Route kanonik salary grades** = `/api/v1/settings/salary-grades`; `/api/organization/salary-grades` dihapus setelah migrasi.
3. **M1 hanya memiliki tab Umum** di halaman Settings; tab lain tidak disentuh.
4. **`view settings`** ditambahkan; `manage page settings` tetap untuk mutasi.
5. **Kandidat dead route** belum dihapus sampai verifikasi runtime selesai.
6. **Pembaca langsung tabel M1** dicatat sebagai utang teknis; migrasi ke service dilakukan saat modul pemiliknya dikerjakan, kecuali yang menghalangi table guard.

---

## 10. Verifikasi yang Harus Dijalankan

```bash
# Route backend (butuh DB yang bisa diakses)
go run ./cmd/routedump | grep -E 'konstanta|salary-grades|page-settings|settings/general'

# Pemakaian frontend
grep -rn "konstanta\|salary-grades\|page-settings\|settings/general" web/src

# Pemakaian tabel
grep -rn 'Table("konstanta")\|salary_grades\|page_settings\|system_settings' internal --include="*.go"

# Tes regresi M1
go test ./internal/modules/misc/... ./internal/modules/settingsdata/... ./internal/modules/settings/...
```

**Log akses** untuk `GET /api/v1/konstanta` dan `GET /api/v1/settings/page-settings` harus diperiksa sebelum penghapusan.

---

## 11. Langkah Berikutnya

| Paket | Fokus | Dependent pada |
|-------|-------|----------------|
| M1-02 | Table ownership, repository/service, row-level policy | Baseline ini |
| M1-03 | RBAC backend: `view settings`, guard V/C/U/D, normalisasi | M1-02 |
| M1-04 | Konsolidasi salary grades + migrasi halaman | M1-03 |
| M1-05 | Frontend RBAC: route meta, tombol disabled, panel settings | M1-03 |
| M1-06 | Hapus dead route/duplikat setelah verifikasi | M1-04, log akses |
| M1-07 | Tes + dokumentasi | Semua di atas |

---

**Catatan penutup:** baseline ini menemukan **29 route raw**, **6 pasang duplikat**, **2 kandidat dead route**, **1 celah otorisasi**, dan **pembaca tabel langsung lintas modul** yang harus dijaga. Tidak ada kode yang diubah pada M1-01.

**Status lanjutan:** M1-02a menambahkan `internal/platform/dbpolicy` dan registry `page_key`; M1-02b menambahkan `pagesettings.Service`, `GormStore`, dan refactor handler; M1-03 menambahkan `Scope`/normalisasi/guard resource dan permission `view settings` (migrasi `scripts/2026-12-04-rbac-m1-settings.sql`); M1-04 menghapus route `/api/organization/salary-grades` dan memigrasikan halaman Grade Gaji ke `/api/v1/settings/salary-grades`; M1-05 menambahkan helper scope frontend, guard route/sidebar, dan tombol disabled untuk V-only; M1-06 menghapus dua kandidat dead route; M1-07 menutup sweep dead code dan regresi akhir. **M1 selesai** — detail ada di `docs/rencana-modul-m1-data-master.md` §8A–§8F.
