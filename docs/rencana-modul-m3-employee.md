# Rencana Teknis M3 — Employee

**Tanggal:** 5 Desember 2026
**Induk:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A
**Status:** **dieksekusi 5 Des 2026** pada branch `m3-employee`. Lihat §16 untuk hasil dan langkah operasional yang tersisa.
**Prasyarat:** M1 Data Master dan M2 Org selesai; scope engine `permission_scopes`, service Org, dan RBAC V/C/U/D sudah ada.
**Dasar tambahan:** `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, dan dokumen pemilik produk `D:\Data & Template\new-krj\karyawan.md` (5 Des 2026).
**Prinsip:** Core sudah ada. M3 adalah perbaikan, konsolidasi kepemilikan tabel, penerapan RBAC, penutupan celah integritas, dan pembersihan — bukan pembangunan dari nol. Frontend saat ini sudah ±90% benar; tidak ada perombakan UI di luar RBAC dan perbaikan perilaku yang disebut `karyawan.md`.
**Gate:** verifikasi gate per modul tetap **ditunda dan digabung ke G-CORE** (keputusan 5 Des 2026). Implementasi M3 tetap diselesaikan dan di-commit; checklist G-M3 dijalankan pada verifikasi akhir Core.

---

## 0. Ringkasan Keputusan (final 5 Des 2026)

1. **Resource RBAC M3 (8):** `employees`, `employee_movements`, `employee_salaries`, `employee_contracts`, `employee_compensations`, `employee_grouping`, `karyawan_titipan`, `karyawan_extra`.
2. **Dua konsep berbeda, keduanya pindah ke menu Employee:**
   - **Karyawan Titipan** — tabel `karyawan_titipan` + `karyawan_titipan_rosters`; bukan karyawan cabang ini, gaji hanya dititipkan, **tidak muncul di payroll**, muncul di laporan, punya kehadiran/roster sendiri. Halaman pindah dari menu Reports ke submenu Employee.
   - **Karyawan Extra** — tabel `extra_employees` (EXTRA EMP yang selama ini di Settings); tetap dipakai payroll sebagai baris tambahan. Halaman pindah dari Settings ke submenu Employee.
3. **`employee_salary_components` milik M3**, karena berisi nilai komponen per karyawan/per periode. Konfigurasi `salary_components` tetap milik Payroll (M11), read-only bagi M3.
4. **Manual CRUD Riwayat Pekerjaan hanya superadmin.** Tombol pergerakan (Promosi, Demosi, Mutasi, Rotasi, Transfer, Pengangkatan) tetap memakai scope `employee_movements`.
5. **Mutasi Kelompok Kerja hanya superadmin**, sesuai `karyawan.md`.
6. **Pengangkatan dan Demosi menulis dua tempat:** `employee_work_histories` dan `employee_contracts`. Nomor kontrak diurus sistem. `end_date` = `start_date` + durasi bulan dengan tanggal yang sama (9 Okt + 3 bulan = 9 Jan); record berikutnya mulai `end_date + 1 hari`.
7. **Pengakhiran tidak menambah record work history**; hanya memperbarui `employment_status`, `end_date`, `actual_end`, `notes`, dan `change_reason`.
8. **Transfer di tengah periode payroll tidak memindahkan membership periode berjalan.** Gaji periode berjalan tetap di work base asal; work base baru dipakai pada periode berikutnya.
9. **Notifikasi kontrak:** lonceng untuk kontrak berakhir ≤15 hari dan kontrak yang baru lewat (<7 hari); modal halaman Kontrak untuk kontrak lewat >7 hari yang work history-nya masih terbuka. **Penerima: semua role aktif.**
10. **Definisi karyawan aktif tidak diubah** (SCH-01). Formula irisan yang sudah berjalan dan yang tertulis di `karyawan.md` justru dikunci dengan tes.
11. **Halaman orphan dihapus** — PositionHistories, Families, Documents, Terminations, dan Ordering; fungsinya sudah dikompakkan di tab Detail Karyawan.
12. **`employee_reserves` dihapus** (route + handler); tabel dibiarkan legacy. `employee_groups` juga legacy read-only.
13. **Reference key karyawan:** `employees.nip` lebih dulu; bila NULL/kosong fallback ke `employees.employee_code`. Dipakai pada lookup/import yang mengidentifikasi karyawan dengan satu nilai (contract import, salary import, dan helper referensi).
14. **Kontrak berdurasi:** `duration_months` menjadi input; `end_date` dihitung sistem = start + durasi bulan (tanggal sama); kontrak berikutnya mulai `end_date + 1`.

---

## 1. Tujuan M3

1. Menetapkan **kepemilikan tabel Employee**: `employees`, `employee_profiles`, `employee_families`, `employee_documents`, `employee_work_histories`, `employee_terminations`, `employee_contracts`, `employee_salaries`, `employee_salary_components`, `employee_period_members`, `employee_compensations`, `employee_group_masters`, `employee_group_members`, `employee_group_settings`, `extra_employees`, `karyawan_titipan`, `karyawan_titipan_rosters`, `employee_reserves`, `employee_groups`.
2. Menerapkan **RBAC V/C/U/D** pada seluruh route Employee dan menghapus ketergantungan guard lama `RequirePermission` di modul ini.
3. Menegakkan **management view-only** pada route Employee.
4. Menutup **penulisan lintas modul** ke tabel Employee: Payroll menulis `employee_profiles`, Schedule menulis `employee_group_*`, dan `employeedata/workinggroups.go` punya mesin pergerakan duplikat.
5. Menyatukan **mesin pergerakan** dan menutup celah integritas: pengangkatan/demosi membuat kontrak, pengakhiran memperbarui kolom yang benar, transfer tidak mengubah membership periode berjalan.
6. Menyelaraskan **Import dan Create Karyawan** dengan `karyawan.md`: satu record work history, `employment_status`, `contract_type`, `start_date`, `tenure_start_date`, `periode_aktif`.
7. Menambahkan **notifikasi kontrak** (lonceng + modal) dan mempertahankan print/import/export kontrak.
8. Menjaga **Karyawan Periode / salary grid / salary records** dengan tes regresi dan perbaikan bug yang ditemukan.
9. Merapikan **Grouping, Kelompok Kerja, dan pengaturan employee-data** sesuai aturan akses baru.
10. Menghapus **dead route/dead code** M3 dan mencatat setiap pengecualian.
11. Menyiapkan Employee sebagai **sumber data modul berikutnya** lewat service kontrak yang stabil.
12. Memindahkan **Karyawan Titipan dan Karyawan Extra** ke menu Employee, dengan resource, route, dan halaman masing-masing.
13. Menerapkan **reference key** `employees.nip` → fallback `employees.employee_code` pada lookup/import karyawan.
14. Menetapkan aturan **kontrak berdurasi**: nomor diurus sistem, `end_date` = start + durasi bulan, kontrak berikutnya mulai `end_date + 1`.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Isi |
|------|-----|
| Karyawan | CRUD, profil, foto, keluarga, dokumen, placement, daftar per work base, export |
| Riwayat kerja | work histories, periode aktif, koreksi periode, rekrutmen baru, pergerakan |
| Pergerakan | promosi, demosi, mutasi, rotasi, transfer, pengangkatan |
| Pengakhiran | termination, approval, cancel, superadmin repair |
| Kontrak | CRUD kontrak, print, import, export, statistik, notifikasi kedaluwarsa |
| Gaji karyawan | salary grid, salary records, komponen per karyawan, import, Karyawan Periode |
| Kompensasi | daftar, group, mark paid/unpaid, export, print |
| Grouping | master group, tab, membership, working groups |
| Karyawan titipan | `karyawan_titipan`, roster/kehadiran sendiri (`karyawan_titipan_rosters`), halaman pindah ke menu Employee |
| Karyawan extra | `extra_employees` (EXTRA EMP), halaman pindah dari Settings ke menu Employee |
| RBAC & ownership | 8 resource, guard route, middleware management, dbpolicy, service kontrak |
| Referensi karyawan | helper `nip` → fallback `employee_code` untuk lookup/import |
| Pembersihan | dead route/handler/page M3, termasuk Ordering dan alias `position-histories` |

### 2.2 Out of scope

| Area | Pemilik / jadwal |
|------|------------------|
| Definisi karyawan aktif versi baru (SCH-01) | Setelah Core stabil; M3 hanya mengunci formula berjalan |
| Engine Supervisor, tabel/route Supervisor | Setelah G-CORE |
| Payroll engine (proses gaji, slip, THR) | M11 |
| Konfigurasi `salary_components`, payroll configs | M11 |
| Absensi, cuti, kasbon, BPJS, PPh | M6–M10 |
| Pembatasan user per work base (`user_work_bases`) | Fase 1 WP-08 |
| Perombakan desain UI di luar RBAC | Tidak dilakukan |
| Drop tabel legacy (`employee_groups`, `employee_reserves`) | Perlu persetujuan terpisah; M3 hanya menghentikan pemakaian |
| Multi-cabang | Tidak didukung (satu instance = satu cabang) |

---

## 3. Inventaris dan Koreksi Inventaris

Acuan angka: `docs/inventaris-m3-employee.md` — **137 route backend**, **21 halaman frontend**, **24 permission lama**, **13+ tabel**, **4 titik penulis lintas modul**, **9 kelompok kandidat dead**.

**Tambahan M3 (5 Des 2026):** route **Karyawan Titipan** di `internal/modules/misc/module.go:89-113` — **12 registrasi route** (10 unik; `GET /` dan `POST /` terdaftar ganda): periods, roster, index, show, roster generate/regenerate, roster update, CRUD titipan. Tiga tabel baru masuk cakupan: `karyawan_titipan`, `karyawan_titipan_rosters`, dan `extra_employees` (tabel extra sudah dihitung di inventaris awal); ditambah dua halaman hasil pindahan menu. Total route backend M3 menjadi **149 registrasi (147 unik)**.

Mount route: `internal/router/router.go:53-55` — `settingsdata`, `employees`, `employeedata`; ditambah route titipan dari `misc` yang dipindahkan ke modul Employee.

**Koreksi hasil verifikasi ulang (5 Des 2026):**

| Temuan inventaris | Verifikasi | Keputusan |
|-------------------|------------|-----------|
| `POST /employees/grouping/bulk-update` 0 referensi | **Dipakai** `web/src/Pages/Admin/Employees/Grouping/Index.vue:292` | Bukan dead; pertahankan + RBAC |
| `GET /employees/grouping/period/files` 0 referensi | **Dipakai** `web/src/Pages/Admin/Employees/Salaries/Components/PeriodFileUpdateModal.vue:88` | Bukan dead; pertahankan + RBAC |
| `GET /employees/salary-grid/catalog` 0 referensi | Tidak ditemukan pemanggil frontend | Kandidat dead; verifikasi grep final |
| `GET /settings/employee-data/categories` + 3 mutasi | Tidak ada pemanggil frontend; mutasi memanggil `categoriesUnavailable` | Hapus 4 route |
| `GET /settings/employee-data/by-group/{code}` | Tidak ada pemanggil frontend | Hapus |
| 5 route `/settings/employee-reserves` | Tidak ada halaman/pemanggil | Hapus route + handler |
| Alias `position-histories` | Hanya dipakai halaman orphan PositionHistories | **Hapus** halaman + alias (disetujui) |
| Halaman orphan Families/Documents/Terminations/Ordering | Tidak ada link sidebar/router | **Hapus** (disetujui; sudah dikompakkan di Detail Karyawan) |
| Permission route fiktif `view employee data` | Tidak ada di backend | Ganti ke resource `employees` |
| `/api/v1/karyawan-titipan/*` di `misc` | 12 registrasi route, bukan bagian inventaris awal | Pindah ke modul Employee; resource `karyawan_titipan` |
| `/api/v1/settings/extra-employees` | Halaman Settings EXTRA EMP | Pindah ke modul Employee; resource `karyawan_extra` |

Frontend tambahan yang tidak masuk inventaris awal tetapi memakai route M3:

- `web/src/Pages/Admin/Settings/Partials/Tabs/EmployeeGroupMastersTab.vue` — `/settings/employee-data/groups`.
- `web/src/Pages/Admin/Settings/Partials/Tabs/EmployeeGroupSettingsTab.vue` — `/settings/employee-data/group-settings`.
- `web/src/Pages/Admin/Settings/Partials/ExtraEmployeesSettings.vue` — `/settings/extra-employees`; **pindah** menjadi halaman Karyawan Extra di menu Employee.
- `web/src/Pages/Admin/Settings/Partials/CekJadwalSettings.vue` — `/settings/employee-data/pay-periods` (read-only).
- `web/src/Pages/Admin/Reports/KaryawanTitipan/Index.vue` — `/api/v1/karyawan-titipan`; **pindah** menjadi halaman Karyawan Titipan di menu Employee.
- `web/src/Pages/Admin/Reports/Kehadiran/Index.vue` — tombol menuju halaman Karyawan Titipan (link diperbarui).
- `web/src/Pages/Admin/Reports/Payroll/TabPayroll.vue` — membaca `/settings/extra-employees` untuk laporan; path API disesuaikan.

---

## 4. Kesesuaian dengan `karyawan.md`

| # | Ketentuan `karyawan.md` | Kondisi kode sekarang | Tindakan M3 |
|---|--------------------------|------------------------|-------------|
| 1 | Karyawan aktif per periode = `periode_aktif = 1` + irisan `start_date <= periode.end_date` dan (`end_date IS NULL` atau `end_date >= periode.start_date`) | Sudah dipakai `employees/employees.go:282-300` dan `Web/src/.../WorkBaseEmployeeGrid.vue` | Tidak ubah definisi; pusatkan predikat + tes 5 skenario |
| 2 | Daftar Karyawan: tab Work_base dan Placement; kartu berisi foto, detail, tombol profil | Sudah ada `Karyawan/Index.vue` + `WorkBaseEmployeeGrid` + `EmployeePlacementBoard` | Pertahankan; sambungkan RBAC |
| 3 | Placement berisi card kanban work base + kolom belum ditempatkan; BASE-01 default lokasi utama | `placementIndex` sudah mengirim semua work base aktif + `unplaced`; BASE-01 adalah `is_primary` dari M2 | Pertahankan; tambah validasi work base aktif |
| 4 | Import membuat 1 record `employee_work_histories` dengan `employment_type`, `contract_type`, `start_date`, `tenure_start_date`, `periode_aktif` | `employment_status` dan `periode_aktif` sudah; **`contract_type` tidak ditulis** (`import.go:1176`, `import_2026.go:373`) | Tambah kolom import `contract_type` + fallback dari status; tes |
| 5 | Create Karyawan = wizard yang menulis employee, work histories, families, dll. | Wizard 4 langkah sudah ada (`Create.vue:31-36`); belum mengirim `contract_type` | Tambah field `contract_type` di langkah Data Kepegawaian; backend menerima |
| 6 | Pengelolaan Karyawan: tabel nama, status kepegawaian, kontrak; klik ke detail | Sudah ada `PengelolaanKaryawan/Index.vue` | Pertahankan; RBAC `employee_movements` |
| 7 | Detail: inline edit data karyawan | `DetailEditControl.vue` sudah ada | Pertahankan; tombol Edit mengikuti U |
| 8 | Pengakhiran: tidak menambah record work history; hanya ubah `employment_status`, `end_date`, `notes`, `change_reason` | `recordTermination` mengubah `end_date`, `actual_end`, `employment_status`; **`notes` dan `change_reason` tidak diubah** (`workhistory_service.go:505-507`) | Tambah update `notes` + `change_reason`; tes tidak ada insert baru |
| 9 | Pengangkatan HL→PKWT / PKWT→PKWTT menambah record di `employee_work_histories` **dan** `employee_contracts` | Work history bertambah; kontrak lama hanya ditutup; **tidak ada record kontrak baru** (`workhistory_service.go:343-371`) | Buat record kontrak baru; nomor diurus sistem; `end_date` = start + durasi bulan |
| 10 | Demosi PKWTT→PKWT / PKWT→HL menambah record di dua tempat | Modal Demosi hanya mengubah bagian/jabatan; tidak mengirim status/contract_type (`ModalPergerakan.vue:118-131, 215-229`) | Tambah target demosi + kirim status/jenis/durasi; backend wajibkan + buat kontrak |
| 11 | Transfer pindah work base; bila di tengah periode, gaji tetap di work base asal sampai periode baru | `employeeOnBoardTx` memakai penempatan **terakhir**, sehingga work base baru bisa menambah member periode berjalan (`period.go:432-455`) | Pin membership ke penempatan pada awal periode |
| 12 | Tab Riwayat Pekerjaan: hanya superadmin CRUD manual tanpa tombol pergerakan | `canMove` (`manage employee movements`) membuka CRUD manual dan tombol pergerakan (`TabRiwayatKerja.vue:76-78`) | Pisahkan: manual CRUD `RequireRole("superadmin")`; tombol pergerakan scope C/U |
| 13 | Tab Gaji / Kontrak / Kompensasi / Keluarga / Dokumen | Sudah ada; tab disembunyikan memakai permission lama (`Show.vue:272-293`) | Ganti ke `canView('employee_salaries'/'employee_contracts'/'employee_compensations')` |
| 14 | Grouping: multiple select drag-and-drop kanban; semua karyawan di work base, aktif maupun tidak | Sudah ada `Grouping/Index.vue` + `groupingIndex` tanpa filter aktif (`grouping.go:148-165`) | Pertahankan; RBAC + tombol sesuai scope |
| 15 | Kelompok Kerja: informasi HR; hanya superadmin yang boleh mengubah | Route mutasi memakai `manage employee grouping`; tidak ada `RequireRole` (`settingsdata/module.go` tidak terlibat; `employeedata/module.go:114-133`) | GET `employee_grouping` V; mutasi `RequireRole("superadmin")` |
| 16 | Kontrak: modal kontrak berakhir >7 hari dan `employee_work_histories.end_date IS NULL` | `/contracts/expired` mengembalikan **semua** kontrak lewat (`contracts.go:269-306`); modal membuka untuk semua (`Contracts/Index.vue:135-144`) | Tambah filter overdue ≥7 hari untuk modal |
| 17 | Kontrak: lonceng untuk kontrak berakhir ≤15 hari dan kontrak lewat <7 hari | Belum ada job notifikasi kontrak; baru ada notifikasi cuti | Tambah job harian + dedup `notifications` |
| 18 | Kontrak: print per record, import, export | Sudah ada | Pertahankan; RBAC |
| 19 | Kompensasi tidak ada perubahan | Sudah ada | Hanya RBAC + audit bug |
| 20 | Pengelolaan Gaji: cek kemungkinan bug | Sudah ada | Audit + tes regresi, bukan desain ulang |
| 21 | Gaji Karyawan sudah benar, tidak ada perubahan | Sudah ada | Hanya RBAC + tes regresi |
| 22 | Karyawan Titipan: bukan karyawan cabang, gaji dititipkan, tidak muncul di payroll, muncul di laporan, punya kehadiran sendiri | Data `karyawan_titipan` + roster ada di `misc/titipan.go`; halaman ada di menu Reports | Pindah ke submenu Employee; resource `karyawan_titipan`; pertahankan roster; pastikan tidak masuk payroll |
| 23 | Karyawan Extra dipindah dari Settings ke Employee | Halaman `Settings/Partials/ExtraEmployeesSettings.vue`; API `/settings/extra-employees`; dipakai payroll | Pindah halaman + API ke modul Employee; resource `karyawan_extra`; payroll tetap membacanya |
| 24 | Reference key karyawan: NIP dulu, fallback employee_code | Contract import dan salary import hanya lookup NIP (`contracts.go:974-978`, `salary.go:1490-1493`) | Tambah helper referensi + fallback di lookup/import |
| 25 | Kontrak berdurasi: end_date = start + durasi bulan; record berikutnya mulai end_date + 1 | `contracts.go` memakai end_date manual; `monthsDiff` hanya turunan | Tambah `duration_months` pada kontrak dari pergerakan; hitung end_date sistem |

---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Hak M3 | Hak modul lain |
|-------|---------|--------|----------------|
| `employees` | Employee | CRUD | Read-only |
| `employee_profiles` | Employee | CRUD | Read-only; write lewat service |
| `employee_families` | Employee | CRUD | Read-only |
| `employee_documents` | Employee | CRUD | Read-only |
| `employee_work_histories` | Employee | CRUD | Read-only |
| `employee_terminations` | Employee | CRUD | Read-only |
| `employee_contracts` | Employee | CRUD | Read-only |
| `employee_salaries` | Employee | CRUD | Read-only |
| `employee_salary_components` | Employee | CRUD | Read-only |
| `employee_period_members` | Employee | CRUD | Read-only |
| `employee_compensations` | Employee | CRUD | Read-only |
| `employee_group_masters` | Employee (grouping) | CRUD | Read-only; write lewat service |
| `employee_group_members` | Employee (grouping) | CRUD | Read-only; write lewat service |
| `employee_group_settings` | Employee (grouping) | CRUD | Read-only |
| `extra_employees` | Employee (Karyawan Extra) | CRUD | Read-only; payroll membaca |
| `karyawan_titipan` | Employee (Karyawan Titipan) | CRUD | Read-only |
| `karyawan_titipan_rosters` | Employee (Karyawan Titipan) | CRUD | Read-only |
| `employee_reserves` | Employee (legacy) | Tidak dipakai; route dihapus | Tidak ada pembaca |
| `employee_groups` | Employee (legacy) | Tidak ditulis | Read-only; attendance boleh baca sampai M7 |
| `pay_periods`, `pay_records`, `salary_components` | Payroll (M11) | Read-only | Pemilik menulis |
| `work_bases`, `departments`, `positions` | Org (M2) | Read-only | Pemilik menulis |

**Aturan dbpolicy:**

- `internal/platform/dbpolicy/policy.go` ditambah rule seluruh tabel Employee di atas dengan `OwnerEmployee` dan `ReadAll: true` (kecuali tabel legacy yang dibaca lintas modul, tetap `ReadAll: true`).
- `pay_periods`, `pay_records`, `salary_components` didaftarkan sebagai `OwnerPayroll` + `ReadAll: true` agar M3 terbukti tidak menulis tabel Payroll.
- Uji `dbpolicy` memastikan penulis lain tidak bisa menulis tabel Employee dan Employee tidak bisa menulis tabel Org/Payroll.

### 5.2 Penulis lintas modul yang ditutup

| Lokasi | Tabel | Masalah | Tindakan M3 |
|--------|-------|---------|-------------|
| `internal/modules/payroll/gaji.go:1424-1444` | `employee_profiles` | Payroll create/update profil bank cabang langsung | Pindah ke `employees.Service.UpdateBankCabang` |
| `internal/modules/schedule/groups.go:353-432` | `employee_group_masters`, `employee_group_members` | Schedule membuat group/member langsung | Pindah ke `employeedata.Service.EnsureWorkPatternGroup` + `EnsureGroupMember` |
| `internal/modules/employeedata/workinggroups.go:404-502` | `employee_work_histories` | **Mesin pergerakan duplikat** di luar paket `employees` | Hapus; panggil `employees.RecordMovement` |
| `internal/modules/misc/titipan.go` | `karyawan_titipan`, `karyawan_titipan_rosters` | Handler/route di paket `misc` | Pindah handler + registrasi route ke modul Employee |
| `internal/modules/settingsdata/extraemployees.go` | `extra_employees` | Handler/route di paket `settingsdata` | Pindah handler + registrasi route ke modul Employee |
| `internal/domain/helpers.go:81-93` | `employee_work_histories` | Helper domain menulis `periode_aktif` | Setelah duplikat dihapus, pindahkan ke paket `employees` (atau dokumentasikan sebagai helper Employee yang disahkan) |

**Keputusan arsitektur:** mesin pergerakan tetap di paket `employees`; paket `employeedata` mengimpor `employees` untuk memanggilnya. `employees` tidak mengimpor `employeedata`, sehingga tidak ada siklus. Operasi kontrak yang dibuat oleh pergerakan ditulis di paket `employees` (tabel tetap milik modul Employee).

### 5.3 Service kontrak

| Service | Method | Dipakai oleh | Tujuan |
|---------|--------|--------------|--------|
| `employees.Service` | `UpdateBankCabang(employeeID, value, actor)` | Payroll | tulis profil bank cabang |
| `employees.Service` | `RecordMovement(employeeID, data, actor)` | `employeedata/workinggroups.go` | mesin pergerakan tunggal |
| `employees.Service` | `RecordTermination(employeeID, data, actor, bypass)` | internal M3 | pengakhiran tunggal |
| `employees.Service` | `ActivePlacements(ids)` / `Profiles(ids)` | modul lain (bertahap) | baca stabil |
| `employeedata.Service` | `EnsureWorkPatternGroup(tx, workBaseID, patternID, code, name, actor)` | Schedule | buat/restore group pola kerja |
| `employeedata.Service` | `EnsureGroupMember(tx, employeeID, groupID, workBaseID, actor)` | Schedule | upsert membership |
| `org.Service` (sudah ada) | department/position/work base | Employee | baca/tulis Org lewat service |

**Aturan:** modul M4–M12 boleh membaca tabel Employee, tetapi tidak menulis. Pembacaan langsung yang sudah ada tetap dicatat; migrasi pembaca ke service dilakukan saat modul pemiliknya dikerjakan. Yang ditutup di M3 adalah semua **penulisan** dari luar.

### 5.4 Tabel legacy

| Tabel | Status | Tindakan |
|-------|--------|----------|
| `employee_groups` | Legacy, hanya dibaca `settingsdata/employeedata.go:454` dan `attendance/prepare.go:892` | Pemilik historis Employee; read-only; route by-group dihapus; migrasi pembaca ke grouping baru saat M7 |
| `employee_reserves` | Legacy, tidak dibaca/ditulis modul lain; 5 route tanpa frontend | Hapus route + handler; tabel dibiarkan, tanpa owner aktif sampai persetujuan drop |

---

## 6. RBAC M3

### 6.1 Katalog resource

Tambahan pada `internal/auth/catalog.go`:

| Resource | Label UI | Modul | V | C | U | D |
|----------|----------|-------|---|---|---|---|
| `employees` | Data Karyawan | employee | ✓ | ✓ | ✓ | ✓ |
| `employee_movements` | Riwayat, Pergerakan & Pengakhiran | employee | ✓ | ✓ | ✓ | — |
| `employee_salaries` | Gaji & Karyawan Periode | employee | ✓ | ✓ | ✓ | — |
| `employee_contracts` | Kontrak Kerja | employee | ✓ | ✓ | ✓ | ✓ |
| `employee_compensations` | Kompensasi | employee | ✓ | ✓ | ✓ | ✓ |
| `employee_grouping` | Grouping & Kelompok Kerja | employee | ✓ | ✓ | ✓ | ✓ |
| `karyawan_titipan` | Karyawan Titipan | employee | ✓ | ✓ | ✓ | ✓ |
| `karyawan_extra` | Karyawan Extra | employee | ✓ | ✓ | ✓ | ✓ |

**Alasan `employee_movements` tanpa D:** penghapusan work history adalah jalur perbaikan superadmin (role), bukan scope yang bisa diberikan ke HR. Penghapusan group/tab tetap memakai `employee_grouping` D.

**Alasan `employee_salaries` tanpa D:** route hapus salary record saat ini memakai guard `edit employee salaries` (U). Memetakan legacy edit ke U+D akan mengubah hak akses lama; jadi hapus tetap U dan resource tidak mengekspos D.

### 6.2 Pemetaan permission lama

Tambahan `explicitScopes` di `internal/auth/scope.go`:

| Permission lama | Resource + scope |
|-----------------|------------------|
| `terminate employees` | `employee_movements` C+U (LegacyScopes menambah V) |
| `view compensations` | `employee_compensations` V |
| `manage compensations` | `employee_compensations` V+C+U+D |
| `view employee data` | `employees` V (legacy frontend) |
| `manage employee reserves` | **retired** — route dihapus |

Permission lain sudah cocok dengan pemetaan generik:

- `view/export/print employees` → `employees` V; `create/import employees` → C; `edit employees` → U; `delete employees` → D.
- `view employee movements` → `employee_movements` V; `manage employee movements` → All; `terminate employees` → C+U.
- `view/edit/import employee salaries` → `employee_salaries` V/U/C.
- `view/export/print employee contracts` → V; `import/create` → C; `edit` → U; `delete` → D.
- `manage employee grouping` → `employee_grouping` All.
- `view karyawan titipan` → **`karyawan_titipan` V + `karyawan_extra` V**.
- `manage karyawan titipan` → **`karyawan_titipan` All + `karyawan_extra` All**.

**Pemetaan satu-ke-banyak:** `PermissionScope` saat ini mengembalikan satu resource. Tambahkan `PermissionScopes(permission) []explicitScope` (dan pakai di `LegacyScopes`, `NormalizeScopes`, `classify`) agar satu permission lama dapat memberi scope ke dua resource. `PermissionScope` tetap ada sebagai wrapper resource pertama untuk kompatibilitas.

**Retired permission:** `view employee data`, `manage employee reserves` tidak boleh muncul sebagai unknown di laporan migrasi. Tambahkan daftar `retiredPermissions` di `auth` dan laporkan terpisah.

### 6.3 Guard per kelompok route

| Kelompok route | Guard |
|----------------|-------|
| `POST /employees/import/*` | `RequireCreate("employees")` |
| `GET /employees`, `/stats`, `/options`, `/{employee}`, families, documents, download, export | `RequireView("employees")` |
| `POST /employees`, placement, families, documents | `RequireCreate/Update("employees")` sesuai aksi |
| `PUT/POST/PATCH /employees/{employee}`, toggle-status | `RequireUpdate("employees")` |
| `DELETE /employees/{employee}` | `RequireDelete("employees")` |
| `GET /employees/management` | `RequireView("employee_movements")` |
| `GET /employees/{employee}/work-histories` | `RequireView("employees")` |
| CRUD manual work history, `historical`, `periode-aktif`, alias `position-histories` | `RequireRole("superadmin")` |
| `POST /movements` | `RequireCreate("employee_movements")` |
| `GET /terminations` | `RequireView("employee_movements")` |
| `POST /terminations`, approve/reject | `RequireCreate/Update("employee_movements")` |
| `DELETE /terminations/{termination}` (cancel) | `RequireUpdate("employee_movements")` |
| Salary grid/records/catalog/period GET | `RequireView("employee_salaries")` |
| Salary toggle/bulk/prepare/update | `RequireUpdate("employee_salaries")` |
| Salary import | `RequireCreate("employee_salaries")` |
| Contract GET/print/export/expired/stats | `RequireView("employee_contracts")` |
| Contract import/create | `RequireCreate("employee_contracts")` |
| Contract update | `RequireUpdate("employee_contracts")` |
| Contract delete | `RequireDelete("employee_contracts")` |
| Compensation GET/export/print | `RequireView("employee_compensations")` |
| Compensation create/group CRUD | `RequireCreate/Update/Delete("employee_compensations")` |
| Compensation mark paid/unpaid | `RequireUpdate("employee_compensations")` |
| Grouping GET, working groups GET, tabs GET | `RequireView("employee_grouping")` |
| Grouping/group/tab mutations, ordering mutations | `RequireCreate/Update/Delete("employee_grouping")` |
| Working-group mutations (`positions`, `employees`, `rename`) | `RequireRole("superadmin")` |
| Employee-data groups/group-settings GET | `RequireView("employees")` (mempertahankan akses lintas modul) |
| Employee-data groups/group-settings mutations | `RequireCreate/Update/Delete("employee_grouping")` |
| Employee-data pay-periods GET | `RequireView("employees")` |
| Karyawan titipan GET (periods, roster, index, show) | `RequireView("karyawan_titipan")` |
| Karyawan titipan roster generate/regenerate | `RequireCreate("karyawan_titipan")` |
| Karyawan titipan roster update, master update | `RequireUpdate("karyawan_titipan")` |
| Karyawan titipan create | `RequireCreate("karyawan_titipan")` |
| Karyawan titipan delete | `RequireDelete("karyawan_titipan")` |
| Karyawan extra GET | `RequireView("karyawan_extra")` |
| Karyawan extra create/update/delete | `RequireCreate/Update/Delete("karyawan_extra")` |

**Middleware:** `RequireManagementReadOnly` dipasang pada group route Employee di `employees`, `employeedata`, dan employee-related `settingsdata`.

**Aturan tambahan:** ketika pergerakan `appointment`/`demotion` membuat record kontrak, handler juga memeriksa `CanScope("employee_contracts", ScopeCreate)`. User dengan C movement tetapi tanpa C contract mendapat 403 dan pesan yang jelas.

### 6.4 Migrasi scope

**Masalah yang harus diperbaiki lebih dulu:** `UpsertRoleScopes`/`UpsertUserScopes` memakai `ON DUPLICATE KEY UPDATE scope = VALUES(scope)` (`internal/auth/scopes_store.go:164-184`). Menjalankan ulang migrasi setelah M2 akan **menimpa pengaturan manual** yang sudah dibuat superadmin.

**Perbaikan M3:**

- Tambah flag `-preserve-existing` (default **true**) yang memakai `INSERT IGNORE` untuk baris yang sudah ada; `-overwrite` untuk perilaku lama.
- Migrasi M3 dijalankan dengan `-preserve-existing`, sehingga hanya resource M3 yang belum punya baris yang ditambahkan.
- Laporan dry-run memisahkan: resource baru, baris baru, baris dilewati karena sudah ada, permission retired, permission unknown.
- Setelah katalog M3 ditambahkan, `migrate-scopes -dry-run -report` harus 0 unknown (retired dipisahkan).

### 6.5 Perilaku UI

| Kondisi | Perilaku |
|---------|----------|
| `V = false` | Menu, tab, route, dan tombol tidak dirender; route guard mengarahkan ke home |
| `V = true`, `C/U/D = false` | Halaman dan data tampil; tombol mutasi **disabled** (bukan hilang), dengan tooltip |
| Management | Semua mutasi disabled; backend 403 |
| Superadmin | Semua resource V+C+U+D; kontrol khusus superadmin tampil |
| Tanpa role khusus | Mengikuti matrix role/user di User Management |

**Perluasan route guard frontend:** tambah `meta.scope` (`view` default, `create`, `update`, `delete`) ke `web/src/router/index.js:571-578`. Halaman Create/Import memakai `create`; halaman Edit memakai `update`. Ini mencegah halaman aksi terbuka bagi user V-only.

---

## 7. Perilaku Bisnis dan Perbaikan

### 7.1 Karyawan aktif per periode (tanpa perubahan definisi)

- Predikat yang berlaku tetap:
  `periode_aktif = 1 AND start_date <= pay_periods.end_date AND (end_date IS NULL OR end_date >= pay_periods.start_date)`.
- Pusatkan predikat di satu helper (`domain` atau helper `employees`) dan pakai di daftar, stats, export, serta board.
- Tambah tes yang mengunci 5 skenario dari `karyawan.md`: masuk di rentang, keluar di rentang, masuk sebelum & belum keluar, keluar setelah rentang, keluar sebelum rentang.
- Tidak ada backfill atau perubahan data pada M3.

### 7.2 Import dan Create

**Import:**

- Tambah field `contract_type` (opsional) pada `importFields` (`import.go`) dan `importFields2026` (`import_2026.go`) dengan alias `tipekontrak`, `jeniskontrak`, `contracttype`.
- Bila kolom tidak ada, turunkan dari `employment_status`: `permanent` → `pkwtt`, `contract` → `pkwt`; status lain → null. Preview menampilkan peringatan "contract_type diturunkan dari status".
- Tulis satu record `employee_work_histories` dengan `employment_status`, `contract_type`, `start_date = join_date`, `tenure_start_date`, lalu `SyncActivePeriod` untuk `periode_aktif`.
- Duplikat NIK/NIP tetap ditolak seperti sekarang; import tidak membuat record work history kedua untuk karyawan yang sudah ada.

**Create:**

- Tambah `contract_type` pada form wizard langkah 2 dan pada payload `store` (`crud.go:220-235`).
- Validasi `contract_type` terhadap konstanta; `employment_status` tetap wajib.
- Tetap menulis employee, profile, satu work history, dan families dalam satu transaksi.

### 7.3 Pergerakan

| Aksi | Perilaku M3 |
|------|-------------|
| `promotion`, `rotation`, `transfer`, `mutation` | Tetap membuat periode kerja baru seperti sekarang |
| `appointment` | Buat periode kerja baru + **record kontrak baru**; tutup kontrak lama |
| `demotion` | Sama seperti appointment, arah sebaliknya (PKWTT→PKWT, PKWT→HL); modal wajib mengirim status + jenis kontrak |
| `transfer` di tengah periode | Periode kerja baru; **membership Karyawan Periode periode berjalan tetap di work base asal** |

**Detail pengangkatan/demosi:**

- Payload movement ditambah `contract_duration_months` (wajib untuk PKWT) dan `contract_number` (opsional; sistem yang mengisi bila kosong).
- **Tanggal mulai record baru** untuk pengangkatan/demosi: bila ada kontrak terakhir dengan `end_date`, default `effective_date` = `end_date + 1 hari`; frontend mengisi otomatis dan backend menolak tanggal yang tidak sama (kecuali superadmin repair dengan alasan). Bila tidak ada kontrak berakhir (mis. PKWTT), tanggal diisi HR.
- Record kontrak baru: `work_history_id` = periode baru, `contract_type` = target, `start_date` = effective date, `duration_months` = payload, `end_date` dihitung sistem, `is_latest = 1`, `version` bertambah, `status` dihitung seperti `contractStore`.
- **Aturan tanggal kontrak:** `end_date` = `start_date` + `duration_months` dengan tanggal yang sama. Contoh: start 9 Okt 2026 + 3 bulan = end 9 Jan 2027. Kontrak berikutnya mulai `end_date + 1 hari` (10 Jan 2027). Jika tanggal tidak ada di bulan tujuan (mis. 31 Jan + 1 bulan), pakai hari terakhir bulan itu.
- Nomor kontrak diurus sistem: `AUTO-{employee_code}-{start_date}` (atau sequence setara); unique tetap dijaga. Nomor manual hanya sebagai override.
- Kontrak lama ditutup (`end_date = start_baru - 1`, `status = expired`, `is_latest = 0`) sebelum record baru dibuat.
- Modal `ModalPergerakan.vue` diperluas: Demosi menampilkan pilihan target kontrak terbalik; Pengangkatan/Demosi menampilkan field durasi (bulan) untuk PKWT, sedangkan nomor kontrak tidak perlu diisi HR.

**Detail transfer:**

- Tambah helper `PlacementAtPeriodStart(db, employeeID, periodStart)`.
- `employeeOnBoardTx` dan `boardEmployees` memakai helper itu untuk menentukan work base eligibility periode berjalan, bukan penempatan terakhir.
- Karyawan yang pindah setelah awal periode tetap muncul di work base asal untuk periode itu; work base baru baru memuatnya pada periode berikutnya.
- Bila transfer efektif ≤ awal periode dan payroll belum dikunci, membership boleh disesuaikan; bila payroll sudah dikunci, tolak perubahan membership.

**7.3.1 Reference key karyawan**

- Helper `EmployeeByReference(value)` mencari `employees.nip = value` lebih dulu; bila tidak ditemukan atau NIP kosong, cari `employees.employee_code = value`.
- Dipakai pada contract import (`employeeByNip` → `employeeByReference`), salary import (lookup NIP → fallback employee_code), dan helper lookup lain yang mengidentifikasi karyawan dengan satu nilai.
- Import karyawan tetap memakai NIK sebagai identitas utama; reference key dipakai saat mencocokkan NIP/kode yang ada di berkas.
- Nilai yang tidak ditemukan tetap menghasilkan pesan validasi yang jelas, bukan 500.

### 7.4 Pengakhiran

- Tetap memakai record `employee_terminations`, tetapi work history yang ditutup juga diperbarui:
  - `employment_status` = `termination_type`,
  - `end_date` = akhir periode,
  - `actual_end` = effective date,
  - `notes` = alasan/catatan pengakhiran,
  - `change_reason` = `termination_type` (ditambahkan ke konstanta `change_reason` bila belum ada, atau label fallback ke kode).
- Tidak ada INSERT baru ke `employee_work_histories`.
- Cancel termination tetap mengembalikan periode dan status seperti sekarang.
- Guard `terminate employees` dipetakan ke `employee_movements` C+U; hanya superadmin yang bisa melakukan repair pada karyawan nonaktif (perilaku `bypass` yang sudah ada).

### 7.5 Kontrak dan notifikasi

**Modal halaman Kontrak:**

- `GET /employees/contracts/expired` ditambah parameter `overdue_days` (default 7 untuk modal).
- Query hanya mengembalikan kontrak `is_latest = 1`, `end_date < today - 7 hari`, dan work history berjalan (`end_date IS NULL`).
- Kartu statistik "Sudah Berakhir" tetap menghitung semua kontrak lewat; modal memakai filter baru.

**Notifikasi lonceng:**

- Job harian baru di `employeedata` (pola `leave/notify.go`, menghormati `HRIS_DISABLE_BACKGROUND_JOBS`).
- Notifikasi A — kontrak akan berakhir: `end_date` antara hari ini dan +15 hari, work history berjalan, `employment_status = contract`.
- Notifikasi B — kontrak baru lewat: `end_date` < hari ini dan ≥ hari ini−6 (kurang dari 7 hari), work history `end_date IS NULL`.
- Penerima: **semua user aktif, semua role** (sesuai keputusan pemilik produk). Tidak difilter scope kontrak.
- Dedup deterministik: SHA-1 dari tipe + contract ID + tanggal ambang + user ID, `INSERT IGNORE` ke `notifications`.
- Payload memakai `data.title` dan `data.message` yang sudah dirender `NotificationBell.vue`.

**Print/import/export:** tidak berubah, hanya RBAC.

### 7.6 Gaji dan Karyawan Periode

- Audit dan tes regresi untuk:
  - salary grid per periode/work base,
  - salary records efektif (`effective_date`) dan `is_latest`,
  - `employee_salary_components` per periode,
  - import salary,
  - membership `employee_period_members` dan lock payroll.
- Perbaikan integritas:
  - membership periode berjalan dipin ke penempatan awal periode (lihat §7.3),
  - tolak perubahan membership bila `pay_records.locked_at` terisi (sebagian sudah ada di `period.go:289-296, 363-371`; perluas ke alur transfer),
  - salary record delete tetap U; cek apakah perlu guard payroll terkunci dan dokumentasikan keputusan.
- Tidak ada perubahan desain halaman Pengelolaan Gaji/Gaji Karyawan.

### 7.7 Grouping dan Kelompok Kerja

- Grouping tetap memuat semua karyawan di work base terpilih, termasuk resign/non-aktif; checkbox frontend hanya menyaring tampilan.
- Multiple select + drag-and-drop tetap dipertahankan.
- Mutasi working group (`positions`, `employees`, `rename`) hanya superadmin; GET tetap untuk HR dengan `employee_grouping` V.
- `employee-data` groups/group-settings (Settings → tab Employee Group) memakai scope `employee_grouping` untuk mutasi dan `employees` V untuk baca.

### 7.8 Kompensasi, keluarga, dokumen, Karyawan Titipan, Karyawan Extra

- Kompensasi: RBAC `employee_compensations`; mark paid/unpaid U; group C/U/D; tidak ada perubahan tampilan.
- Keluarga/dokumen: tetap di bawah resource `employees` (V/C/U/D) karena bagian dari data karyawan.
- **Karyawan Titipan** (`karyawan_titipan` + `karyawan_titipan_rosters`):
  - Bukan karyawan cabang ini; gaji hanya dititipkan. **Tidak boleh masuk payroll**; tetap muncul di laporan.
  - Memiliki kehadiran/roster sendiri: periods, roster, generate/regenerate, update status.
  - Pindah dari menu Reports ke submenu **Employee → Karyawan Titipan**; route lama `/admin/reports/karyawan-titipan` menjadi redirect.
  - Resource `karyawan_titipan`; RBAC V/C/U/D.
  - Handler/route dipindah dari `misc/titipan.go` ke modul Employee; API path dipertahankan `/api/v1/karyawan-titipan` sampai verifikasi klien.
- **Karyawan Extra** (`extra_employees`):
  - Tetap dipakai Payroll sebagai baris tambahan (`payroll/gaji.go:623-660`); tidak dihapus dari payroll.
  - Pindah dari tab Settings **EXTRA EMP** ke submenu **Employee → Karyawan Extra**; tab Settings dihapus.
  - API `/api/v1/settings/extra-employees` pindah ke `/api/v1/employees/karyawan-extra`; frontend dan laporan disesuaikan.
  - Resource `karyawan_extra`; RBAC V/C/U/D.
- **Employee reserves**: berbeda dari Karyawan Extra; route + handler dihapus, tabel dibiarkan legacy.

---

## 8. Inventaris Frontend dan Gap

### 8.1 Halaman dan resource

| Halaman | Route | Resource baru |
|---------|-------|---------------|
| Daftar Karyawan | `/admin/employees/daftar-karyawan` | `employees` |
| Detail Karyawan | `/admin/employees/:id` | `employees` |
| Create | `/admin/employees/create` | `employees` (C) |
| Edit | `/admin/employees/:id/edit` | `employees` (U) |
| Import | `/admin/employees/import` | `employees` (C) |
| Pengelolaan Karyawan | `/admin/employees/pengelolaan-karyawan` | `employee_movements` |
| Kontrak Kerja | `/admin/employees/contracts` | `employee_contracts` |
| Import Kontrak | `/admin/employees/contracts/import` | `employee_contracts` (C) |
| Kompensasi | `/admin/employees/kompensasi` | `employee_compensations` |
| Grouping | `/admin/employees/grouping` | `employee_grouping` |
| Kelompok Kerja | `/admin/employees/kelompok-kerja` | `employee_grouping` |
| Pengelolaan Gaji | `/admin/employees/salaries` | `employee_salaries` |
| Gaji Karyawan | `/admin/employees/gaji-karyawan` | `employee_salaries` |
| Import Gaji | `/admin/employees/gaji-karyawan/import` | `employee_salaries` (C) |
| Settings Employee Group | `/admin/settings` tab | baca `employees`, mutasi `employee_grouping` |
| **Karyawan Titipan** (pindah dari Reports) | `/admin/employees/karyawan-titipan` | `karyawan_titipan` |
| **Karyawan Extra** (pindah dari Settings) | `/admin/employees/karyawan-extra` | `karyawan_extra` |
| Orphan: PositionHistories, Families, Documents, Terminations, Ordering | `/admin/employees/...` | **dihapus** |

### 8.2 Gap UI

| ID | Temuan | Bukti | Tindakan |
|----|--------|-------|----------|
| M3-U1 | Tombol memakai permission string lama; V-only tidak konsisten disabled | `Karyawan/Index.vue:191-212`; `Show.vue:534`; `TabKontrak.vue:46-48`; `TabGaji.vue:50`; `TabKompensasi.vue:38` | Ganti ke `canView/canCreate/canUpdate/canDelete` + disabled |
| M3-U2 | Tab detail memakai permission string | `Show.vue:272-293` | Ganti ke `canView(resource)` |
| M3-U3 | Manual CRUD Riwayat Pekerjaan terbuka untuk `manage employee movements` | `TabRiwayatKerja.vue:76-78, 318-363, 439-450` | Pisahkan manual CRUD (superadmin) dari tombol pergerakan (scope) |
| M3-U4 | Kelompok Kerja memakai `manage employee grouping` untuk semua aksi | `KelompokKerja/Index.vue:44` | GET V; tombol mutasi hanya superadmin |
| M3-U5 | Modal kontrak membuka untuk semua kontrak lewat | `Contracts/Index.vue:135-144` | Gunakan `overdue_days=7`; tambah teks >7 hari |
| M3-U6 | Permission route fiktif `view employee data` | `router/index.js:396-398` | Hapus; pakai `employees` |
| M3-U7 | Route Employee belum punya `meta.resource`/`meta.scope` | `router/index.js:168-202` | Tambah resource/scope; perkuat guard |
| M3-U8 | Sidebar Employee memakai permission string | `Sidebar.vue:47-60` | Tambah `resource` + `canView` |
| M3-U9 | Form Create belum mengirim `contract_type` | `Create.vue:42-69, 346-373` | Tambah field + payload |
| M3-U10 | Modal Demosi tidak mengirim status/jenis kontrak | `ModalPergerakan.vue:118-131, 215-229` | Tambah target demosi + payload kontrak |
| M3-U11 | Halaman orphan Families/Documents/Terminations/PositionHistories/Ordering tidak punya menu | `router/index.js:183,199-202`; `Sidebar.vue:47-60` | **Hapus** route/halaman (disetujui) |
| M3-U12 | `isReadOnly` lama dipakai halaman orphan | `Families/Index.vue:13-14`; `Terminations/Index.vue:13-14` | Hilang bersama halaman orphan |
| M3-U13 | Import employee belum punya kolom contract_type | `Import.vue` mapping | Tambah field opsional + preview warning |
| M3-U14 | Notifikasi kontrak belum tampil di lonceng | `NotificationBell.vue`; job belum ada | Tambah job + payload |
| M3-U15 | Karyawan Titipan berada di menu Reports, bukan Employee | `Sidebar.vue:156`; `router/index.js:283` | Pindah ke submenu Employee + redirect route lama |
| M3-U16 | Karyawan Extra (EXTRA EMP) berada di tab Settings | `Settings/Index.vue:18`; `ExtraEmployeesSettings.vue` | Pindah ke submenu Employee; hapus tab Settings |
| M3-U17 | Lookup kontrak/gaji hanya NIP | `contracts.go:974-978`; `salary.go:1490-1493` | Helper NIP → fallback employee_code |
| M3-U18 | Kontrak dari pergerakan belum punya durasi/nomor sistem | `ModalPergerakan.vue`; `workhistory_service.go:343-371` | Field durasi + nomor sistem + end_date otomatis |

### 8.3 Menu

- Sidebar **Data Karyawan** menjadi 10 item: 8 item lama + **Karyawan Titipan** + **Karyawan Extra**.
- `Karyawan Titipan` dihapus dari menu Reports; halaman tetap ada di path baru dan link dari Reports → Kehadiran diarahkan ke path baru.
- Tab Settings **EXTRA EMP** dihapus; Settings tidak lagi memuat Karyawan Extra.
- Orphan PositionHistories/Families/Documents/Terminations/Ordering dihapus; fungsinya sudah ada di Detail Karyawan.
- Ordering tidak mendapat menu; route/halaman dihapus.

---

## 9. Dead Code / Dead Route M3

| ID | Temuan | Bukti | Tindakan | Risiko |
|----|--------|-------|----------|--------|
| M3-C1 | `GET /employees/salary-grid/catalog` | `employeedata/module.go:24`; grep frontend 0 | Hapus route + handler `salaryGridCatalog` | Rendah |
| M3-C2 | 4 route `/settings/employee-data/categories` | `settingsdata/module.go:53-60`; handler `categoriesUnavailable` | Hapus route + handler | Rendah |
| M3-C3 | `GET /settings/employee-data/by-group/{code}` | `settingsdata/module.go:80-81`; 0 frontend | Hapus route + handler; `employee_groups` tetap legacy | Rendah |
| M3-C4 | 5 route `/settings/employee-reserves` | `settingsdata/module.go:101-110`; 0 frontend | Hapus route + `reserves.go` | Sedang — data tabel tetap |
| M3-C5 | Alias `position-histories` (5 route) | `employees/module.go:117-121`; hanya halaman orphan | Hapus setelah halaman PositionHistories dihapus | Rendah |
| M3-C6 | Halaman PositionHistories | `router/index.js:199`; tidak ada menu | **Hapus** route + folder halaman (disetujui) | Rendah |
| M3-C7 | Halaman Families | `router/index.js:200`; tidak ada menu | **Hapus** route + folder halaman (disetujui) | Rendah |
| M3-C8 | Halaman Documents | `router/index.js:201`; tidak ada menu | **Hapus** route + folder halaman (disetujui) | Rendah |
| M3-C9 | Halaman Terminations | `router/index.js:202`; tidak ada menu | **Hapus** route + folder halaman (disetujui) | Rendah |
| M3-C10 | Halaman Ordering + 3 route ordering | `router/index.js:184`; hanya halaman orphan | **Hapus** (disetujui); urutan tampilan tetap memakai `no_urut` | Sedang — fitur urutan manual hilang |
| M3-C11 | Mesin pergerakan duplikat working groups | `employeedata/workinggroups.go:404-502` | Ganti dengan service `employees.RecordMovement` | Sedang — regresi working group |
| M3-C12 | `view employee data` permission fiktif | `router/index.js:396-398` | Hapus; route pakai `employees` | Rendah |
| M3-C13 | Payload `branch_id`/`branches[]` Org bukan M3 | — | Tidak disentuh | — |
| M3-C14 | Route lama `/admin/reports/karyawan-titipan` setelah pindah menu | `router/index.js:283` | Redirect ke `/admin/employees/karyawan-titipan`; catat sunset | Rendah |
| M3-C15 | API lama `/api/v1/settings/extra-employees` setelah pindah | `settingsdata/module.go:87-98` | Ganti ke `/api/v1/employees/karyawan-extra`; verifikasi tidak ada klien lain lalu hapus | Sedang — klien luar |
| M3-C16 | Tab Settings `EXTRA EMP` | `Settings/Index.vue:18` | Hapus dari daftar tab | Rendah |
| M3-C17 | Route `/api/v1/karyawan-titipan` di paket `misc` | `misc/module.go:89-113` | Pindah registrasi + handler ke modul Employee; path dipertahankan | Sedang — regresi roster |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/`sweep-report.json`, konfirmasi tidak ada klien mobile/desktop, tambah route test yang memastikan route mati tidak terdaftar, catat di hasil paket kerja.

---

## 10. Paket Kerja M3

| ID | Pekerjaan | Output | Acceptance |
|----|-----------|--------|------------|
| M3-01 | Baseline & verifikasi inventaris | `docs/inventaris-m3-employee.md` diperbarui: route matrix, koreksi dead route, daftar halaman/settings, tabel, permission | Semua route M3 punya resource/guard; semua tabel punya pemilik; kandidat dead terverifikasi |
| M3-02 | RBAC catalog, migrasi, guard backend | 8 resource + explicit/retired mapping + pemetaan satu-ke-banyak; `migrate-scopes -preserve-existing`; guard `RequireView/Create/Update/Delete` di 3 paket; management RO; route matrix | V-only GET 200/mutasi 403; no-V 403; management GET 200/mutasi 403; migrasi dry-run 0 unknown; baris manual tidak tertimpa |
| M3-03 | Ownership, dbpolicy, service kontrak | Rule 17 tabel; `employees.Service`; `employeedata.Service`; Payroll bank cabang lewat service; Schedule group lewat service; hapus mesin duplikat working groups | Tidak ada write ke tabel Employee dari luar paket; tes dbpolicy + working group + payroll lulus |
| M3-04 | Employee core & data pendukung | CRUD karyawan/profil, placement, daftar/stats/export, keluarga, dokumen, validasi work base, predikat aktif terpusat, helper `EmployeeByReference` | 5 skenario aktif lulus; CRUD/families/documents/placement lulus; work base invalid 422; lookup NIP→employee_code lulus |
| M3-05 | Pergerakan & pengakhiran | record kontrak pada appointment/demotion; durasi + nomor sistem + end_date otomatis; field demosi; termination notes/change_reason; transfer membership pinning; manual CRUD superadmin | 2 record (history+contract) untuk appointment/demotion; end_date = start+durasi; termination tanpa insert; transfer mid-period tetap di base asal; non-superadmin manual CRUD 403 |
| M3-06 | Import & Create | `contract_type` di import lama/2026 + fallback; wizard field; satu work history + periode_aktif; reference fallback di contract/salary import | Import menghasilkan tepat 1 history; contract_type terisi/terderivasi; create wizard menyimpan contract_type; import tetap cocok saat NIP kosong tetapi employee_code ada |
| M3-07 | Kontrak & notifikasi | expired `overdue_days=7`; job lonceng 15/7 hari; dedup; modal | Modal hanya >7 hari; notifikasi dibuat sekali per kontrak/user; print/import/export tetap |
| M3-08 | Gaji & Karyawan Periode | audit bug salary grid/records/import/components; guard lock; tes regresi | Alur salary utama lulus; tidak ada regresi; temuan bug dicatat & diperbaiki |
| M3-09 | Grouping, working groups, settings data, Karyawan Titipan & Extra | RBAC grouping; superadmin-only working group mutations; employee-data groups/settings; pindah Karyawan Titipan + Karyawan Extra ke modul/menu Employee; reserves cleanup | GET V; mutations sesuai scope; working group non-superadmin 403; titipan & extra punya route/resource/halaman; reserves route hilang |
| M3-10 | Frontend RBAC & UI | `meta.resource`/`meta.scope`; sidebar resource; tombol disabled; tab scope; modal demosi/contract; pindah menu titipan/extra; hapus orphan | Build lulus; V-only tombol disabled; no-V menu/route hilang; management disabled; menu Data Karyawan memuat Titipan & Extra; tidak ada route orphan |
| M3-11 | Cleanup, tes, dokumentasi, G-M3 | Hapus dead route/handler/page; route tests; integration tests; update docs; checklist gate | `go test`, `go vet`, `gofmt`, `npm run build` lulus; route matrix 100%; dokumentasi M3 selesai |

### 10.1 Urutan dan dependency

```
M3-01
  ├── M3-02 RBAC ───────────────┐
  ├── M3-03 Ownership/service ──┤
  │        ├── M3-04 Core      │
  │        ├── M3-05 Movement  │
  │        ├── M3-06 Import    │
  │        ├── M3-07 Contracts │
  │        ├── M3-08 Salary    │
  │        └── M3-09 Grouping  │
  └────────────────────────────┤
                               M3-10 Frontend
                                 └── M3-11 Cleanup/Docs/Gate
```

- M3-02 dan M3-03 boleh paralel setelah M3-01.
- M3-05 bergantung pada M3-03 (service movement) dan M3-04 (core).
- M3-07 bergantung pada M3-02 (scope kontrak) dan M3-05 (kontrak dari pergerakan).
- M3-10 baru mengaktifkan guard frontend setelah M3-02 selesai dan migrasi scope dijalankan.
- M3-11 terakhir setelah route stabil.

---

## 11. Migrasi dan Skrip

### 11.1 Skrip SQL (aditif, opsional)

`scripts/2026-12-05-m3-employee-integrity.sql`:

1. Laporan duplikat `employee_period_members (employee_id, pay_period_id, work_base_id)` sebelum unique index.
2. `ALTER TABLE employee_period_members ADD UNIQUE KEY ...` bila bersih.
3. `ALTER TABLE employee_salaries ADD INDEX (employee_id, effective_date)` bila belum ada.
4. `ALTER TABLE employee_contracts ADD INDEX (employee_id, is_latest, deleted_at)` bila belum ada.
5. Laporan duplikat `karyawan_titipan_rosters (karyawan_titipan_id, date)`; unique index bila bersih.
6. Tidak ada DROP TABLE/kolom.

Bila data produksi duplikat, unique index **tidak dipasang**; aplikasi tetap menjaga lewat transaksi dan laporan ditulis.

### 11.2 Migrasi scope

1. Tambah 8 resource + explicit/retired mapping + pemetaan satu-ke-banyak.
2. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` — periksa resource baru dan unknown.
3. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
4. Tes: role/user yang sudah punya baris M1/M2 tidak berubah; resource M3 bertambah; user tanpa baris M3 mendapat scope dari permission lama.

### 11.3 Job notifikasi

- Tidak ada tabel baru; memakai `notifications` yang sudah ada.
- Job dimulai dari `employeedata.Mount` (pola `leave/module.go:13`).
- Penerima: semua user aktif (`users.is_active = 1`, belum dihapus), semua role.
- `HRIS_DISABLE_BACKGROUND_JOBS` tetap dihormati.

### 11.4 Urutan operasional

1. Backup DB.
2. Jalankan skrip integrity (setelah review duplikat).
3. Deploy binary + frontend.
4. Jalankan `migrate-scopes -dry-run -report -preserve-existing`; pastikan 0 unknown.
5. Jalankan `migrate-scopes -apply -preserve-existing`.
6. Uji login superadmin, HR, management, V-only user; buka Daftar Karyawan, Detail, Kontrak, Gaji, Grouping, Kelompok Kerja.
7. Uji notifikasi kontrak (atau jalankan job manual di lingkungan uji).
8. Jika `permission_scopes` M3 kosong, user non-superadmin tidak punya akses M3 sampai migrasi dijalankan — konsekuensi model tanpa fallback.

### 11.5 Rollback

| Skenario | Tindakan |
|----------|----------|
| Scope M3 salah | Perbaiki lewat User Management atau `permission_scopes`; superadmin bypass |
| Migrasi menimpa baris manual | `-preserve-existing` mencegahnya; restore baris dari backup bila perlu |
| Job notifikasi bermasalah | Set `HRIS_DISABLE_BACKGROUND_JOBS=1`; hapus notifikasi bertipe kontrak bila perlu |
| Service movement bermasalah | Kembalikan pemanggil working group ke implementasi lama sementara, dengan catatan; data tidak berubah |
| Unique index gagal | Jangan pasang; pertahankan validasi aplikasi dan catat temuan |

---

## 12. Rencana Tes

### 12.1 Unit

- `auth.PermissionScope`: 8 resource M3 + explicit mapping + retired.
- `SanitizeScope`: resource M3, D yang tidak didukung hilang.
- `ApplyScopePolicy`: role union, user override, management V-only, superadmin bypass.
- Predikat karyawan aktif: 5 skenario `karyawan.md`.
- `recordMovement`: appointment/demotion menghasilkan 1 work history + 1 contract; kontrak lama tertutup; rollback bila salah satu gagal.
- `recordTermination`: tidak ada INSERT work history; `notes`/`change_reason` terisi.
- Transfer: `PlacementAtPeriodStart` + membership periode berjalan.
- Contract expiry: ambang 15/7 hari dan query overdue 7 hari; penerima semua role aktif.
- Contract duration: start 9 Okt + 3 bulan = end 9 Jan; kontrak berikutnya mulai 10 Jan; clamp akhir bulan; effective date pengangkatan/demosi divalidasi terhadap `end_date + 1`.
- Reference key: lookup NIP lebih dulu; NIP NULL/kosong fallback ke employee_code.
- Grouping: semua karyawan termasuk non-aktif; filter hanya di UI.
- Working group: mutasi non-superadmin 403; GET V 200.
- Karyawan Titipan: tidak ada query payroll yang mengambil `karyawan_titipan`; roster terpisah.
- Karyawan Extra: proyeksi payroll `extra_employees` tetap berjalan setelah pindah modul.

### 12.2 Matriks route × role

| Resource | V-only GET | V-only mutasi | Tanpa V | Management | Superadmin |
|----------|------------|---------------|---------|------------|------------|
| `employees` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `employee_movements` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `employee_salaries` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `employee_contracts` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `employee_compensations` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `employee_grouping` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `karyawan_titipan` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `karyawan_extra` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| Manual work history | — | 403 non-superadmin | 403 | 403 | 200 |
| Working-group mutation | — | 403 non-superadmin | 403 | 403 | 200 |

### 12.3 Integrasi (gate `HRIS_EMP_IT=1`, tambahan `HRIS_M3_IT=1`)

- Create karyawan + work history + keluarga; detail menampilkan placement.
- Import karyawan: `contract_type` terbaca/terderivasi; tepat 1 work history; `periode_aktif` benar.
- Movement appointment: work history + contract baru; kontrak lama expired.
- Movement demotion: work history + contract baru; target terbalik.
- Termination: work history tidak bertambah; `notes`/`change_reason` terisi; cancel mengembalikan status.
- Transfer mid-period: membership periode berjalan tetap di base asal; base baru tidak bisa menambah member periode itu.
- Kontrak: expired >7 hari masuk modal; 15/7 hari menghasilkan notifikasi; dedup saat job dijalankan dua kali; penerima semua role.
- Kontrak dari pergerakan: nomor sistem, durasi 3 bulan → end_date 9 Jan, record berikutnya 10 Jan.
- Salary: grid/records/import/components; lock payroll menolak perubahan membership; import cocok via NIP atau employee_code.
- Grouping: karyawan non-aktif tetap tampil; bulk update; working group superadmin.
- Karyawan Titipan: CRUD + roster generate/update; tidak muncul di payroll; muncul di laporan.
- Karyawan Extra: CRUD dari menu Employee; proyeksi payroll tetap; API lama tidak dipakai.
- RBAC: user V-only, no-V, management, superadmin pada endpoint perwakilan tiap resource.
- Cross-module: payroll update bank cabang lewat service; schedule group lewat service; tidak ada write langsung (tes dbpolicy).

### 12.4 Frontend

- `npm run build` lulus.
- `node --test src/utils/permissionScopes.test.js` lulus.
- V-only: tombol Tambah/Import/Edit/Hapus/Proses disabled di halaman M3.
- No-V: menu, tab, route M3 tidak tampil; guard mengarahkan ke home.
- Management: semua tombol mutasi disabled.
- Superadmin: manual CRUD Riwayat Pekerjaan dan mutasi Kelompok Kerja tampil.
- Modal kontrak hanya muncul untuk kontrak >7 hari.
- Create wizard mengirim `contract_type`; modal Demosi mengirim status/jenis/durasi kontrak.
- Menu Data Karyawan memuat Karyawan Titipan dan Karyawan Extra; menu Reports/Settings tidak lagi memuat keduanya.
- Halaman Karyawan Titipan (roster) dan Karyawan Extra tampil sesuai scope.
- Tidak ada route orphan yang tersisa.

### 12.5 Regresi

```bash
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

- Route test: route M3 yang dihapus tidak terdaftar; route baru terdaftar dengan guard resource.
- `cmd/routedump` dibandingkan dengan matriks route M3.

---

## 13. Risiko dan Mitigasi

| Risiko | Mitigasi |
|--------|----------|
| Migrasi scope M3 menimpa pengaturan M2 | `-preserve-existing` default; dry-run/report; tes baris manual tidak berubah |
| User non-superadmin kehilangan akses M3 | Migrasi menambah resource dari permission lama; superadmin bypass; uji per role sebelum deploy |
| Kontrak baru dari pergerakan tidak lengkap | Wajibkan tanggal akhir untuk PKWT; nomor auto-generate; validasi status; rollback transaksi |
| Transfer mid-period memecah gaji | Pin membership ke penempatan awal periode; tes payroll member |
| Notifikasi kontrak dobel | ID deterministik + `INSERT IGNORE`; job harian |
| Penghapusan halaman orphan dipakai klien lain | Grep repo + `scripts/api-paths.json`/`sweep-report.json`; route test; catat sunset |
| Service movement mengubah perilaku working group | Pertahankan input/output yang sama; tes integration working group |
| Pindah Karyawan Titipan/Extra memutus link atau API lama | Redirect route lama, grep seluruh repo, sesuaikan laporan/Payroll, uji roster + payroll |
| Perhitungan end_date kontrak salah di akhir bulan | Helper `addMonthsClamp` + tes 31 Jan, 29 Feb, 30 Apr |
| Fallback reference key salah orang (NIP kosong) | Cari NIP dulu; bila kosong cari employee_code; pesan ambigu ditolak, bukan menebak |
| Unique index gagal karena data lama | Laporan duplikat lebih dulu; index tidak dipasang bila kotor |
| Scope creep ke payroll/attendance | Non-goal §2.2; M3 hanya menutup write lintas modul |

---

## 14. Definition of Done M3 (G-M3)

**Catatan 5 Des 2026:** verifikasi gate M3 ditunda dan digabung ke G-CORE. Checklist ini menjadi verifikasi akhir Core, bukan blocker untuk lanjut M4.

- `go build ./...`, `go vet ./...`, `gofmt` bersih.
- Route matrix M3 100% terisi: resource, V/C/U/D, status.
- V-only: GET 200; semua mutasi 403.
- Tanpa V: semua endpoint M3 403.
- Management: GET 200; semua mutasi 403.
- Superadmin-only: manual work history CRUD dan mutasi working group 403 untuk non-superadmin.
- `permission_scopes` menjadi satu-satunya sumber scope; migrasi dry-run 0 unknown; baris manual M2 tidak tertimpa.
- Tidak ada write ke tabel Employee dari luar modul (dibuktikan tes dbpolicy + service).
- Appointment/demotion menghasilkan work history + contract.
- Termination tidak menambah work history dan mengisi `notes`/`change_reason`.
- Transfer mid-period tidak memindahkan membership periode berjalan.
- Import/create menulis `contract_type` dan `periode_aktif` dengan benar; reference key NIP → employee_code berfungsi.
- Kontrak dari pengangkatan/demosi memakai durasi + nomor sistem + end_date otomatis.
- Notifikasi kontrak 15/7 hari dan modal >7 hari berfungsi; penerima semua role.
- Grouping memuat karyawan non-aktif; Kelompok Kerja hanya superadmin yang bisa mengubah.
- Karyawan Titipan dan Karyawan Extra tampil di menu Employee dengan resource masing-masing; Titipan tetap di luar payroll; Extra tetap masuk payroll.
- Dead route/handler/page M3 tidak tersisa; pengecualian punya catatan.
- Frontend build + tes helper permission lulus.
- Dokumentasi M3 diperbarui.

---

## 15. Keputusan Final 5 Des 2026

| # | Keputusan pemilik produk | Dampak pada rencana |
|---|--------------------------|---------------------|
| 1 | **Karyawan Titipan** adalah `/admin/reports/karyawan-titipan` (`karyawan_titipan` + roster): bukan karyawan cabang, gaji hanya dititipkan, tidak masuk payroll, muncul di laporan, punya kehadiran sendiri. Buat submenu di menu Employee. | Halaman + route/API pindah ke Employee; resource `karyawan_titipan`; roster dipertahankan; redirect route lama |
| 2 | **Karyawan Extra** adalah tab **Extra EMP** di `/admin/settings` (`extra_employees`). Pindahkan dari Settings ke menu Employee. | Halaman + API pindah; resource `karyawan_extra`; tab Settings dihapus; payroll tetap membaca `extra_employees` |
| 3 | `employee_salary_components` melekat ke karyawan → tetap M3. | Sesuai usulan |
| 4 | Halaman orphan PositionHistories, Families, Documents, Terminations **dihapus** karena sudah dikompakkan di Detail Karyawan. | M3-C5..C9 |
| 5 | Halaman Ordering **dihapus**. | M3-C10 |
| 6 | Alias `position-histories` **dihapus**. | M3-C5 |
| 7 | `employee_reserves` berbeda dari Karyawan Extra → **hapus**. | M3-C4; tabel legacy |
| 8 | Import `contract_type` mengikuti usulan: kolom opsional + fallback dari status. | M3-06 |
| 9 | Kontrak dari Pengangkatan/Demosi: **nomor diurus sistem**; `end_date` = start + durasi bulan (9 Okt + 3 bln = 9 Jan); record berikutnya mulai `end_date + 1`. | §7.3, M3-05 |
| 10 | Notifikasi kontrak: penerima **semua role**. | §7.5 |
| 11 | Transfer mid-period: pin membership ke penempatan awal periode. | §7.3 |
| 12 | Reference key: **`employees.nip` lebih dulu; bila NULL/kosong fallback `employees.employee_code`.** | §7.3.1; M3-04/M3-06 |

**Catatan pemahaman reference key:** helper ini dipakai pada lookup/import yang mengidentifikasi karyawan dengan satu nilai — contract import, salary import, dan helper referensi. Import karyawan tetap memakai NIK sebagai identitas utama. Jika maksudnya khusus untuk Karyawan Titipan, koreksi sebelum M3-06.

---

**Status akhir dokumen:** revisi 3 — dieksekusi 5 Des 2026. Lihat §16.

---

## 16. Hasil Implementasi M3

**Branch:** `m3-employee` (dibuat dari `m2-org`). **Commit:** `11c7a6f` .. `c306151` + commit dokumentasi akhir.

### 16.1 RBAC dan kepemilikan

- `internal/auth/catalog.go` — 8 resource M3: `employees`, `employee_movements`, `employee_salaries`, `employee_contracts`, `employee_compensations`, `employee_grouping`, `karyawan_titipan`, `karyawan_extra`.
- `internal/auth/scope.go` — `PermissionScopes` satu-ke-banyak (`view/manage karyawan titipan` → titipan + extra), explicit mapping `terminate employees`, `compensations`, `view employee data`, retired `manage employee reserves`.
- `cmd/migrate-scopes` — `-preserve-existing` (default) memakai `INSERT IGNORE`; laporan baris baru/dilewati/retired.
- `internal/modules/employees/module.go`, `employeedata/module.go`, `settingsdata/module.go`, `misc/module.go` — guard `RequireView/Create/Update/Delete`; `RequireManagementReadOnly`; manual work-history CRUD dan mutasi working group `RequireRole("superadmin")`.
- `internal/platform/dbpolicy/policy.go` — 19 tabel Employee + 3 tabel Payroll read-only.

### 16.2 Service dan integritas

- `employees.Service` — `RecordMovement`, `UpdateBankCabang`; Payroll memakai service profil.
- `employeedata.Service` — `EnsureWorkPatternGroup`, `EnsureGroupMember`; Schedule memakai service.
- `employeedata/workinggroups.go` — mesin pergerakan duplikat dihapus, memakai `employees.RecordMovement`.
- `employee_contracts` — pengangkatan/demosi membuat kontrak baru; nomor sistem; `duration_months`; `end_date` = start + durasi (clamp akhir bulan); record berikutnya `end_date + 1`.
- `employee_work_histories` — pengakhiran mengisi `notes` dan `change_reason`; tidak menambah record.
- `employee_period_members` — eligibility memakai penempatan pada awal periode, sehingga transfer mid-period tetap di base asal.
- Kontrak: hapus ditolak bila ada kompensasi; record gaji ditolak dihapus bila payroll terkunci.
- Referensi: `domain.EmployeeByReference` (NIP → employee_code), dipakai contract/salary import.
- Import/Create: `contract_type` opsional + fallback status; `periode_aktif` lewat `SyncActivePeriod`.
- Notifikasi kontrak: job harian, lonceng 15/7 hari, penerima semua role aktif; `/contracts/expired?overdue_days=7`.

### 16.3 Frontend

- Route Employee memakai `meta.resource`/`meta.scope`; guard router mendukung `create/update/delete`.
- Sidebar Data Karyawan 10 item, termasuk Karyawan Titipan dan Karyawan Extra; item Reports/Settings lama dihapus.
- Tombol mutasi memakai `canCreate/canUpdate/canDelete` dan disabled untuk V-only.
- Manual CRUD Riwayat Pekerjaan hanya superadmin; tombol pergerakan memakai scope movement.
- Kelompok Kerja hanya superadmin yang bisa mengubah.
- Halaman orphan PositionHistories, Families, Documents, Terminations, Ordering dihapus; alias `position-histories` dihapus.
- Modal Demosi mengirim status/jenis/durasi kontrak; effective date diisi `end_date + 1`.
- Modal kontrak hanya menampilkan kontrak lewat >7 hari.

### 16.4 Verifikasi yang sudah dijalankan

- `go build ./...` — lulus.
- `go test ./...` — lulus.
- `go vet ./...` — lulus.
- `gofmt` pada file yang diubah — bersih.
- `npm run build` di `web/` — lulus.
- Unit test baru: resource mapping M3, retired permission, contract date, contract alert boundary, import contract type, template kolom AE, referensi gaji NIP-first, dbpolicy Employee.
- **Review independen branch:** 5 temuan Important diperbaiki di commit `a62cbe9` — guard salary mutation memakai Update, cek scope kontrak pada pengangkatan/demosi, membership periode terkunci tidak bisa ditambah, template import A–AE diregenerasi, dan referensi gaji NIP-first. Minor yang ditunda dicatat di ledger SDD.

### 16.5 Langkah operasional yang belum dijalankan (butuh DB)

1. Backup DB.
2. Jalankan `scripts/2026-12-05-m3-employee-integrity.sql` setelah query duplikat kosong.
3. Jalankan `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`; pastikan `unknown=0`.
4. Jalankan `go run ./cmd/migrate-scopes -apply -preserve-existing`.
5. Uji login superadmin, HR, management, dan user V-only; buka Daftar Karyawan, Detail, Kontrak, Gaji, Grouping, Kelompok Kerja, Karyawan Titipan, Karyawan Extra.
6. Uji job notifikasi kontrak di lingkungan uji.
7. Verifikasi gate M3 penuh tetap digabung ke G-CORE.

**Catatan:** M3 tidak mengubah definisi karyawan aktif (SCH-01), tidak menambah DSN/pool kedua, dan tidak menyentuh engine Supervisor.
