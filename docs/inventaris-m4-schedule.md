# Inventaris Baseline M4 — Schedule

**Tanggal:** 5 Desember 2026
**Paket kerja:** M4-01 (baseline inventory)
**Status:** baseline M4-01 — dieksekusi 5 Desember 2026 pada branch `m4-schedule`; hasil ada di `docs/rencana-modul-m4-schedule.md` §16. Route backend baseline 28; M4 menambahkan 1 route template import menjadi 29.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A (M4 Schedule), `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, serta pola `docs/inventaris-m2-org.md`.
**Cakupan:** `internal/modules/schedule/**`, route Schedule di `internal/router/router.go`, frontend `web/src/Pages/Admin/Schedule/**`, menu/route Schedule, tabel `sch_*`, dan pemakaian lintas modul.
**Metode:** pembacaan route registrasi Go, handler, query tabel, `grep` frontend, serta penelusuran pemakaian `sch_*` di seluruh repo. Verifikasi runtime (`cmd/routedump`, log akses) tetap dijalankan saat verifikasi akhir G-CORE.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Route backend Schedule | **28 registrasi (28 unik)** |
| Halaman/route frontend Admin | **11 route + 10 komponen halaman** (1 route duplikat/orphan) |
| Route frontend Supervisor yang memakai endpoint Schedule | **7 route** (di luar cakupan M4; dicatat sebagai utang Fase 2) |
| Permission string lama | **10** |
| Tabel milik M4 | **7** |
| Pemakai tabel `sch_*` di luar modul | **29 file Go** (produksi + tes), 11 modul |
| Penulis tabel `sch_*` dari luar modul | **2 modul**: Leave dan Settings |
| Penulis tabel modul lain dari Schedule | **1 titik langsung** (`employee_group_members`) + service `employeedata` |
| Kandidat dead/orphan/gap | **22 kelompok** |

---

## 2. Route Backend M4

Mount: `internal/router/router.go:31,57` → `schedule.Mount(r, d)`.
Sumber: `internal/modules/schedule/module.go:14-61`. Base path **`/api/schedule`** (bukan `/api/v1`).

| # | Method | Path | Permission lama | Handler | Status |
|---|--------|------|-----------------|---------|--------|
| 1 | GET | `/api/schedule/work-patterns` | `view work patterns` | `getWorkPatterns` | Aktif |
| 2 | POST | `/api/schedule/work-patterns` | `manage work patterns` | `storeWorkPattern` | Aktif |
| 3 | DELETE | `/api/schedule/work-patterns/{id}/details/group` | `manage work patterns` | `destroyWorkPatternDetailsGroup` | Aktif |
| 4 | POST | `/api/schedule/work-patterns/{id}/details` | `manage work patterns` | `storeWorkPatternDetails` | Aktif |
| 5 | PUT | `/api/schedule/work-patterns/{id}` | `manage work patterns` | `updateWorkPattern` | Aktif |
| 6 | DELETE | `/api/schedule/work-patterns/{id}` | `manage work patterns` | `destroyWorkPattern` | Aktif |
| 7 | GET | `/api/schedule/shift-families` | `view shifts` | `getShiftFamilies` | Aktif — membaca `konstanta` grup `shift_external_code` |
| 8 | GET | `/api/schedule/shifts` | `view shifts` | `getShifts` | Aktif |
| 9 | POST | `/api/schedule/shifts` | `manage shifts` | `storeShift` | Aktif |
| 10 | PUT | `/api/schedule/shifts/{id}` | `manage shifts` | `updateShift` | Aktif |
| 11 | DELETE | `/api/schedule/shifts/{id}` | `manage shifts` | `destroyShift` | Aktif |
| 12 | GET | `/api/schedule/calendars` | `view calendars` | `getCalendars` | Aktif |
| 13 | POST | `/api/schedule/calendars` | `manage calendars` | `storeCalendar` | Aktif |
| 14 | PUT | `/api/schedule/calendars/{id}` | `manage calendars` | `updateCalendar` | Aktif |
| 15 | DELETE | `/api/schedule/calendars/{id}` | `manage calendars` | `destroyCalendar` | Aktif — hari libur tidak ikut dihapus |
| 16 | POST | `/api/schedule/calendars/{id}/holidays` | `manage calendars` | `storeHoliday` | Aktif |
| 17 | PUT | `/api/schedule/calendars/{id}/holidays/{holiday_id}` | `manage calendars` | `updateHoliday` | Aktif |
| 18 | DELETE | `/api/schedule/calendars/{id}/holidays/{holiday_id}` | `manage calendars` | `destroyHoliday` | Aktif |
| 19 | GET | `/api/schedule/roster` | `view rosters` | `getRoster` | Aktif |
| 20 | GET | `/api/schedule/roster/employees` | `view rosters` | `getRosterEmployees` | Aktif |
| 21 | POST | `/api/schedule/roster/generate` | `generate rosters` | `generateRoster` | Aktif |
| 22 | POST | `/api/schedule/roster/import` | `import rosters` | `importRoster` | Aktif |
| 23 | POST | `/api/schedule/roster/override` | `manage rosters` | `overrideRoster` | Aktif |
| 24 | POST | `/api/schedule/roster/update-cuti` | `manage rosters` | `updateRosterCuti` | Aktif |
| 25 | GET | `/api/schedule/work-pattern-assignments` | `view rosters` | `getWorkPatternAssignments` | Aktif |
| 26 | POST | `/api/schedule/work-pattern-assignments` | `manage rosters` | `assignWorkPatterns` | Aktif |
| 27 | GET | `/api/schedule/work-pattern-groups` | `view rosters` | `workPatternGroupIndex` | Aktif |
| 28 | POST | `/api/schedule/work-pattern-groups/bulk-update` | `manage rosters` | `workPatternGroupBulkUpdate` | Aktif |

**Catatan route:**
- Semua guard masih `auth.RequirePermission(...)`; belum ada V/C/U/D, belum ada `RequireManagementReadOnly`.
- Tidak ada route DELETE roster; roster diubah lewat override/generate/import/assign/cuti.
- `work-pattern-groups/bulk-update` menulis `employee_group_masters`/`employee_group_members` (tabel milik Employee) — sudah sebagian lewat service `employeedata`, satu titik masih langsung (lihat §6.1).
- `roster/update-cuti` membaca `leave_requests`/`leave_types` (tabel milik Leave) secara langsung.

---

## 3. Tabel MySQL

Skema `sch_*` tidak dibuat oleh repo ini (tidak ada DDL/seed `sch_*` di `internal/db` maupun `scripts/`). Kolom disimpulkan dari struct di `internal/modules/schedule/types.go`.

| Tabel | Pemilik wajar | Bukti tulis | Catatan |
|-------|---------------|-------------|---------|
| `sch_work_patterns` | M4/Schedule | `patterns.go:233,260,277` | Pola kerja + tipe karyawan |
| `sch_work_pattern_details` | M4/Schedule | `patterns.go:347,351,390` | Siklus hari per pola |
| `sch_work_pattern_types` | M4/Schedule | **tidak ada tulis dari Schedule**; ditulis Settings `system_settings.go:394` | Referensi label tipe pola |
| `sch_shifts` | M4/Schedule | `shifts.go:420,447,464` | Shift + jam kerja + keluarga kode |
| `sch_working_calendars` | M4/Schedule | `calendars.go:159,186,205` | Kalender tahunan + `weekend_days` |
| `sch_holidays` | M4/Schedule | `calendars.go:298,338,365` | Hari libur per kalender |
| `sch_employee_shift_rosters` | M4/Schedule | `roster_write.go:91,100`; `import.go:342,350,383` | Roster harian per karyawan |

**Aturan dbpolicy:** belum ada satu pun tabel `sch_*` di `internal/platform/dbpolicy/policy.go:140-199`. `OwnerSchedule` sudah tersedia di `policy.go:20` tetapi baru dipakai untuk page ownership `admin.schedule` (`internal/platform/pagesettings/registry.go:81`).

---

## 4. Permission String Lama M4 (10)

`view work patterns`, `manage work patterns`, `view shifts`, `manage shifts`, `view calendars`, `manage calendars`, `view rosters`, `generate rosters`, `import rosters`, `manage rosters`.

Pemetaan generik `auth.PermissionScopes` (`internal/auth/scope.go:99-139`) sudah menghasilkan resource yang diinginkan tanpa `explicitScopes`:

| Permission lama | Resource + scope |
|-----------------|------------------|
| `view work patterns` | `work_patterns` V |
| `manage work patterns` | `work_patterns` V+C+U+D |
| `view shifts` | `shifts` V |
| `manage shifts` | `shifts` V+C+U+D |
| `view calendars` | `calendars` V |
| `manage calendars` | `calendars` V+C+U+D |
| `view rosters` | `rosters` V |
| `generate rosters` | `rosters` C |
| `import rosters` | `rosters` C |
| `manage rosters` | `rosters` V+C+U+D |

**Catatan migrasi:** `cmd/migrate-scopes` mengategorikan permission dengan resource yang belum ada di katalog sebagai `deferred` (`cmd/migrate-scopes/main.go:249-265`). Jadi keempat resource harus ditambahkan ke `internal/auth/catalog.go` sebelum migrasi dijalankan.

---

## 5. Halaman Frontend

### 5.1 Route Admin

Sumber: `web/src/router/index.js:30,62-71,119-124,201,250-261,409-418`.

| Halaman | Route | Komponen | Permission route | Catatan |
|---------|-------|----------|------------------|---------|
| Roster (duplikat) | `/admin/attendance/roster` | `Pages/Admin/Schedule/Roster/Index.vue` | `view rosters` | **Tidak ada menu**; duplikat route roster |
| Pola Kerja | `/admin/schedule/work-patterns` | `WorkPatterns/Index.vue` | `view work patterns` | |
| Detail Pola Kerja | `/admin/schedule/work-patterns/:id/details` | `WorkPatterns/Details.vue` | `view work patterns` | Redirect read-only |
| Shift | `/admin/schedule/shifts` | `Shifts/Index.vue` | `view shifts` | |
| Kalender | `/admin/schedule/calendars` | `Calendars/Index.vue` | `view calendars` | Menu di grup Data Master |
| Detail Kalender | `/admin/schedule/calendars/:id` | `Calendars/Show.vue` | `view calendars` | |
| Roster | `/admin/schedule/roster` | `Roster/Index.vue` | `view rosters` | |
| Generate Roster | `/admin/schedule/roster/generate` | `Roster/Generate.vue` | `generate rosters` | |
| Import Roster | `/admin/schedule/roster/import` | `Roster/Import.vue` | `import rosters` | Tidak ada link menu; import Admin juga ada sebagai modal di Roster/Index |
| Pengelolaan Pola Kerja | `/admin/schedule/pengelolaan-pola-kerja` | `WorkPatterns/Assignments.vue` | `view rosters` | Dibuka dari tombol Roster |
| Group Pola Kerja | `/admin/schedule/group-pola-kerja` | `WorkPatterns/Groups.vue` | `view rosters` | Dibuka dari halaman Pola Kerja |

### 5.2 Menu Admin

Sumber: `web/src/Layouts/Admin/Sidebar.vue:29,63-72`.

| Grup | Item | Route | Permission | Catatan |
|------|------|-------|------------|---------|
| Data Master | Kalender | `/admin/schedule/calendars` | `view calendars` | Tidak satu grup dengan item Jadwal lain |
| Jadwal Kerja | Jadwal Umum | `/admin/schedule/roster` | `view rosters` | |
| Jadwal Kerja | Pola & Jadwal Kerja | `/admin/schedule/work-patterns` | `view work patterns` | |
| Jadwal Kerja | Shift | `/admin/schedule/shifts` | `view shifts` | |
| Jadwal Kerja | Buat Jadwal | `/admin/schedule/roster/generate` | `manage rosters` | Route memakai `generate rosters`; menu memakai `manage rosters` |
| — | Import Roster | `/admin/schedule/roster/import` | — | Tidak ada item menu |
| — | Pengelolaan/Group Pola Kerja | `/admin/schedule/...` | — | Dibuka dari tombol halaman |

Sidebar belum memakai `resource`; filter menu memakai `permission` string lama (`Sidebar.vue:176-198`).

### 5.3 Endpoint yang Dipakai Halaman

| Halaman | Endpoint utama |
|---------|----------------|
| Shifts/Index | GET/POST/PUT/DELETE `/api/schedule/shifts`; GET `/api/schedule/work-patterns`; GET `/api/schedule/shift-families` |
| WorkPatterns/Index | GET/POST/PUT/DELETE `/api/schedule/work-patterns`; GET `/api/v1/settings/work-pattern-types` |
| WorkPatterns/Details | GET `/api/schedule/shifts`, `/api/schedule/work-patterns`; POST `/work-patterns/{id}/details`; DELETE `/details/group`; GET `/api/v1/payroll/periods` |
| WorkPatterns/Groups | GET/POST `/api/schedule/work-pattern-groups[/bulk-update]`; GET `/api/organization/work-bases?active_only=1` |
| WorkPatterns/Assignments | GET/POST `/api/schedule/work-pattern-assignments`; GET `/api/schedule/work-patterns`; GET work bases |
| Calendars/Index | GET/POST/PUT/DELETE `/api/schedule/calendars` |
| Calendars/Show | GET `/api/schedule/calendars`; POST/PUT/DELETE `/calendars/{id}/holidays[/{holiday_id}]` |
| Roster/Index | GET `/api/schedule/roster`; GET shifts + departments; POST `/roster/import`, `/roster/update-cuti`, `/roster/override` |
| Roster/Generate | GET `/api/schedule/roster/employees`; GET work patterns/shifts/departments; POST `/roster/generate` |
| Roster/Import | POST `/api/schedule/roster/import`; GET work bases |

Pola API: `web/src/composables/useApi.js` (`get/post/put/destroy`), store `web/src/Stores/schedule.js`. Work base dikirim sebagai query `?work_base_id=` untuk GET dan body/FormData untuk mutasi. `override` dan `update-cuti` **tidak mengirim** `work_base_id`.

---

## 6. Pemakaian Lintas Modul

### 6.1 Penulisan ke tabel Schedule dari luar modul

| Modul | File | Tabel | Operasi | Tindakan M4 |
|-------|------|-------|---------|-------------|
| Leave | `internal/modules/leave/requests.go:661-677` | `sch_employee_shift_rosters` | UPDATE `external_code`, `is_leave`, `is_permit`, `leave_id` saat approve/cancel | Ganti dengan service Schedule |
| Settings | `internal/modules/settings/cekJadwal.go:462-464` | `sch_employee_shift_rosters` | UPDATE `work_pattern_id`, `shift_id`, `shift_code`, `external_code` | Ganti dengan service Schedule |
| Settings | `internal/modules/settings/cekJadwal.go:500-533` | `sch_employee_shift_rosters` | UPDATE `external_code`, `shift_code`, `shift_id` | Ganti dengan service Schedule |
| Settings | `internal/modules/settings/system_settings.go:394` | `sch_work_pattern_types` | UPDATE `label`, `keterangan` | Ganti dengan service Schedule |
| Tes Attendance/Detect | `attendance/*_test.go`, `detect/store_test.go` | `sch_*` | INSERT/DELETE setup | Tidak diubah; hanya tes |

### 6.2 Penulisan Schedule ke tabel modul lain

| File | Tabel | Operasi | Status |
|------|-------|---------|--------|
| `internal/modules/schedule/groups.go:330-333` | `employee_group_members` | UPDATE `deleted_at` langsung | **Masih melanggar** aturan M3; pindah ke service `employeedata` |
| `internal/modules/schedule/groups.go:354-365` | `employee_group_masters`, `employee_group_members` | lewat `employeedata.Service.EnsureWorkPatternGroup` / `EnsureGroupMember` | Sudah sesuai |

### 6.3 Pembacaan tabel Schedule dari modul lain (produksi)

| Modul | File dan tabel |
|-------|----------------|
| Attendance | `audit.go:238` (`sch_work_patterns`); `manualsync.go:567,739,1125,1138,1286` (`sch_shifts`, roster); `manualsync_lengkapi.go:184`; `overtime.go:265`; `sync.go:252`; `util.go:760-762,880` (`sch_holidays`) |
| Detect | `detect/store.go:440,477,515,558` (roster, shifts) |
| Leave | `handlers_misc.go:362` (`sch_holidays`); `resolver.go:221,228,247,255,268,289,292` (roster, work pattern details, holidays, calendars) |
| Payroll | `gaji.go:101` (`sch_holidays`); `gaji.go:1066` (roster) |
| Dashboard | `module.go:447` (`sch_holidays`) |
| Reports | `handlers_kehadiran.go:92`; `handlers_leave.go:528`; `handlers_uang_makan.go:369`; `legacy.go:20,197,393` |
| Employees | `workhistory_service.go:922-923` (roster count sebagai blocker koreksi) |
| Misc/Konstanta | `konstanta.go:71-79,89-90,307,417,441-442` (usage count `sch_shifts`, roster) |
| Settings | `cekJadwal.go:63,79,105,169,188,194,362,432,450,506`; `payroll_configs.go:568,585`; `payroll_configs2.go:152,348`; `system_settings.go:334,387,398` |

**Aturan yang berlaku:** modul lain boleh **membaca** tabel Schedule, tetapi tidak boleh **menulis**. M4 menutup dua penulis (Leave, Settings) dan menyediakan service kontrak. Migrasi pembaca ke service dilakukan bertahap saat modul pemiliknya dikerjakan (M6/M7/M11/M12).

### 6.4 Konsumen frontend lintas modul

| File | Endpoint | Catatan |
|------|----------|---------|
| `web/src/composables/useShiftFamily.js:71` | GET `/api/schedule/shift-families` | Dipakai halaman Shift |
| `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/SettingsOffcanvas.vue:88` | GET `/api/schedule/work-patterns` | Butuh `view work patterns` |
| `web/src/Pages/Admin/Attendance/Components/ManualSyncSettingsOffcanvas.vue:114` | GET `/api/schedule/work-patterns` | Hanya dijaga `manage attendance configs` |
| `web/src/Pages/Supervisor/Schedule/**` | GET/POST/PUT/DELETE `/api/schedule/*` | 7 route Supervisor memakai endpoint Core; di luar M4, dicatat untuk Fase 2 |

**Dampak RBAC:** setelah guard Schedule memakai `work_patterns` V, user yang membuka pengaturan Attendance harus punya `work_patterns` V. Migrasi scope harus memverifikasi role HR/attendance.

---

## 7. Kandidat Dead/Duplicate/Orphan/Gap

| ID | Temuan | Bukti | Status / tindakan |
|----|--------|-------|-------------------|
| M4-C1 | Route duplikat `/admin/attendance/roster` memuat komponen roster yang sama, tanpa menu | `web/src/router/index.js:201`; `Sidebar.vue:98-105` | Verifikasi log akses; hapus atau redirect ke `/admin/schedule/roster` |
| M4-C2 | Halaman Import Roster tidak tertaut menu/tombol; import Admin sudah berupa modal di Roster/Index | `router/index.js:257`; `Roster/Index.vue:189-325` | Putuskan: pertahankan + tautkan, atau hapus dan pindahkan template ke modal |
| M4-C3 | `Roster/Import.vue` menampilkan `store.shifts` tetapi tidak pernah memanggil `fetchShifts()` | `Roster/Import.vue:148,173-190` | Perbaiki bila halaman dipertahankan |
| M4-C4 | Tombol download template hanya `alert` simulasi; tidak ada endpoint template | `Roster/Import.vue:270-272`; `module.go` tidak punya route template | Tambah endpoint CSV/XLSX atau sembunyikan tombol |
| M4-C5 | `sch_work_pattern_types` tidak punya CRUD di Schedule; ditulis Settings | `settings/system_settings.go:332-404`; `schedule/patterns.go` hanya baca | Tetapkan pemilik + service tulis |
| M4-C6 | `appendPatternDetails` mengisi `DayName = DateLabel` dua kali | `patterns.go:41-46` | Bersihkan |
| M4-C7 | `validateShift` cek kode unik tidak mengecualikan baris soft-deleted | `shifts.go:315-323` | Perbaiki agar kode bisa dipakai ulang setelah hapus |
| M4-C8 | `destroyCalendar` menghapus kalender tetapi hari libur tetap | `calendars.go:193-213` (pesan eksplisit) | Cascade soft-delete atau blokir |
| M4-C9 | `storeHoliday` tidak memvalidasi tanggal berada di tahun kalender; tipe bebas string | `calendars.go:217-263` | Validasi tahun + tipe |
| M4-C10 | Roster berpotensi duplikat `(employee_id, date)`; pembaca memakai `pickRoster` | `types.go:234-255`; `roster_write.go` insert tanpa upsert | Bersihkan + unique index + upsert |
| M4-C11 | `getRoster` memuat seluruh baris roster semua karyawan lalu memetakan; hanya karyawan yang sudah punya baris tampil | `roster.go:126-137`; komentar `roster.go:113` | Filter per employee; putuskan apakah semua anggota periode ditampilkan |
| M4-C12 | `overrideRoster` dan `updateRosterCuti` tidak menerima `work_base_id` | `web/src/Pages/Admin/Schedule/Roster/Index.vue:619-627,722-725` | Tambah konteks work base + validasi membership |
| M4-C13 | `assignWorkPatterns` menulis ulang semua sel menjadi kosong termasuk saat pola tidak berubah | `roster_write.go:759-808` | Skip bila pola sama; hanya kosongkan saat pola berubah |
| M4-C14 | `importRoster` memakai `employee_code = ? OR nip = ?`, bukan urutan NIP → fallback employee_code | `import.go:178-179`; keputusan M3 §7.3.1 | Pakai `domain.EmployeeByReference` |
| M4-C15 | Halaman Detail Pola Kerja memaksa user read-only keluar | `WorkPatterns/Details.vue:256-258` | Ganti dengan tombol disabled |
| M4-C16 | Menu "Buat Jadwal" memakai `manage rosters`, route memakai `generate rosters`; Kalender berada di grup Data Master | `Sidebar.vue:29,70`; `router/index.js:415` | Selaraskan resource/scope dan grup menu |
| M4-C17 | `schedule/groups.go:330-333` masih UPDATE langsung `employee_group_members` | lihat §6.2 | Pindah ke service `employeedata` |
| M4-C18 | `bindWorkBase`/`workBaseFromBody` hanya cek keberadaan, tidak cek `deleted_at`/aktif | `roster_write.go:14-50` | Validasi work base aktif |
| M4-C19 | `periodEmployeeIDs` menduplikasi gate S15 dan menambah syarat work-history overlap | `util.go:283-314`; `domain.PeriodMembers` tersedia | Pusatkan ke `domain`/service Schedule |
| M4-C20 | Kalender tidak dipakai sebagai sumber tunggal hari libur; query roster mengambil semua `sch_holidays` dalam periode | `roster_write.go:246-254`; `import.go:137-144` | Service kalender + filter kalender aktif |
| M4-C21 | `work_pattern_types` label ditulis Settings, dibaca Schedule; tidak ada validasi `employee_type` terhadap tabel tipe | `patterns.go:131-138` | Validasi + service |
| M4-C22 | Route Supervisor memakai endpoint Core Schedule | `web/src/Pages/Supervisor/Schedule/**` | Di luar M4; catat untuk Fase 2 WP-23 |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/log akses, konfirmasi tidak ada klien mobile/desktop, tambah route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 8. Verifikasi yang Harus Dijalankan

```bash
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

Route matrix Schedule belum ada; M4 harus menambah `internal/modules/schedule/module_route_test.go` mengikuti pola `internal/modules/misc/module_route_test.go:13-26`.

**Status:** baseline M4-01. Rencana teknis ada di `docs/rencana-modul-m4-schedule.md`; eksekusi menunggu review user.
