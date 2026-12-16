# Inventaris Fitur — Auto Sync Kehadiran

**Tanggal:** 16 Desember 2026
**Status:** inventaris baseline — disusun sebelum perubahan. Angka di bawah adalah kondisi kode saat ini.
**Dasar:** permintaan user 16 Desember 2026 (halaman baru Auto Sync Kehadiran), `docs/rencana-modul-m7-attendance.md`, `docs/inventaris-m7-attendance.md`, pembacaan kode `internal/modules/attendance/**` dan `web/src/Pages/Admin/Attendance/**`.
**Cakupan:** halaman `Sync Kehadiran`, `Manual Sync`, komponen dan endpoint yang dipakai bersama, halaman config `attendance_configs`, tabel sumber, serta kandidat pembersihan setelah halaman baru berjalan.
**Metode:** pembacaan kode Go/Vue, grep pemakaian lintas file, pencocokan route dengan `internal/modules/attendance/module.go`. Tidak ada perubahan DB, route, atau file aplikasi.

> **Temuan kritis baseline:**
> 1. Halaman lama **Sync Kehadiran** sudah membaca `att_prepares` lewat `/prepare/list` dan `/prepare/stats`, tetapi tombol **Sync** memakai mesin `syncPeriod` yang mendeteksi scan sendiri (`detectForPattern`) — bukan jendela deteksi per pola milik Manual Sync. Spesifikasi baru minta **Auto Sync mencontoh Manual Sync** (jendela deteksi per pola) tetapi **menulis langsung ke `att_prepares`**.
> 2. Mesin **Lengkapi** (`lengkapiManualSync`) dan **Hitung Waktu Kerja** (`applyWorktime`) kodenya terikat ke `att_manual_detect` (baca dan tulis). Tidak ada versi yang menulis ke `att_prepares`. Keduanya harus ditulis ulang sebagai mesin paralel yang menulis `att_prepares`.
> 3. `att_prepares` **tidak punya kolom `time_scan_result`, `work_pattern_type`, `shift_id`, `roster_id`, `leave_id`, `waktu_kerja`**. Akibatnya: penanda `raw_logs` untuk Lengkapi tidak ada, dan "Hitung Waktu Kerja" tidak bisa menyimpan `waktu_kerja` tanpa menambah kolom.
> 4. `att_prepares.hari_kerja` adalah `DECIMAL(3,2) NOT NULL DEFAULT 1.00` dan hanya menerima **1 / 0.75 / 0.5** (validasi `prepareLengkapi`). Hasil `computeWorktime` di Manual Sync bisa `-1`, `0`, `0.5`, `0.75`, `1` — perlu aturan pemetaan untuk Auto Sync.
> 5. `att_prepares` status cuti/izin/sakit di Jalur lama berisi **kode jenis cuti huruf kecil** (`leave_types.code`), sedangkan hasil `computeWorktime` Manual Sync menormalkan menjadi `cuti`/`izin`/`sakit`. Dua jalur ini harus disatukan sebelum statistik Cuti/Izin/Sakit dihitung.
> 6. Endpoint `prepare/stats` belum punya rincian `cuti`, `izin`, `sakit`, atau kartu **Perhatian Terkunci**; yang ada: total, hadir, absent, libur, off, leave (gabungan), cek, lengkap, locked.
> 7. `GET /prepare/list` berhalaman (default 50) dan `employeeJSON` hanya berisi `id/name/nip/employee_code` — tanpa departemen/"Bagian". Halaman lama mengambil karyawan terpisah dari `/api/v1/employees` (butuh izin resource `employees`) dan `prepare/employee-groups` untuk master group.
> 8. `GET /api/v1/attendance/configs/{page}` sudah generik; menambah halaman konfigurasi baru cukup menambah kunci di `allowedConfigPages` (`configs.go:12`) dan default di `defaultsFor` (`util.go:366`).
> 9. Config `sync-kehadiran` masih dibaca `audit.go:311` (`pageConfig("sync-kehadiran")`). Menghapus halaman Sync Kehadiran lama nanti **tidak otomatis** boleh menghapus halaman config `sync-kehadiran` sebelum audit dipindah.
> 10. Working tree saat ini punya perubahan belum-commit di `internal/modules/schedule/**`, `cmd/hris/main.go`, dan `web/src/Pages/Admin/Schedule/Roster/Index.vue` (pekerjaan roster dedupe/export). Fitur Auto Sync tidak menyentuh file-file itu.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Total route modul attendance (`module.go`) | **63** route |
| Route prepare | **17** (`prepare/sync`, `list`, `stats`, `overtime-summary*`, `lengkapi`, `lengkapi-jkt`, `hitung-lembur*`, `manual-overtime`, `lock`, `employee-groups`, `jobs*`) |
| Route manual-sync | **8** (`data`, `employees`, `fetch`, `groups`, `save`, `push-prepare`, `lengkapi`, `worktime`) |
| Route configs attendances | **3** (`GET /configs`, `GET /configs/{page}`, `PUT /configs/{page}`) |
| Halaman config di `allowedConfigPages` | **11** (`manual-sync`, `sync-kehadiran`, `import`, `recap`, `consecutive`, 6 halaman hitung-lembur) |
| File halaman Vue Admin Attendance (inti) | `SyncKehadiran.vue` **1.763** baris, `ManualSync.vue` **1.189** baris |
| Komponen Attendance | **8** file, **2.581** baris |
| File Go attendance | **58** file (termasuk **31** file `_test.go`) |
| Baris kode manual-sync + sync + prepare | **7.030** baris |
| Route frontend | `attendance.sync` (`SyncKehadiran.vue`), `attendance.manual-sync` (`ManualSync.vue`) |
| Menu sidebar | `Sync Kehadiran`, `Manual Sync` (resource `attendances`, scope `view`) |
| Entry `scripts/pages.json` | `/admin/attendance/sync`, `/admin/attendance/manual-sync` |
| Resource RBAC yang dipakai | `attendances` (V/C/U), `attendance_configs` (V/C/U), `attendance_logs`, `overtime`, `attendance_export` |
| Tabel utama yang ditulis fitur terkait | `att_prepares`, `att_manual_detect`, `attendance_configs` |

---

## 2. Halaman Lama — Sync Kehadiran

**File:** `web/src/Pages/Admin/Attendance/SyncKehadiran.vue`

| Bagian | Isi |
|--------|-----|
| Tab work base | `PageTabs` dengan `?tab=CODE`, sumber `workBase.activeItems` |
| Judul & tombol | `Pengaturan`, `Sync` (`POST /prepare/sync`), `Lengkapi JKT` (modal), `Audit Kehadiran` (modal), `Kunci` (`POST /prepare/lock` semua baris belum terkunci yang dimuat) |
| Tab tampilan | `display_tabs` dari config `sync-kehadiran`, tampil di atas tabel |
| Kartu statistik | Total, Hadir, Absen, Cuti/Izin/Sakit, Belum Lengkap, Terkunci — dari `GET /prepare/stats` |
| Panel | dropdown Periode (`GET /api/v1/payroll/periods`), navigasi tanggal 7 tombol + pager, search, filter departemen, filter status |
| Tabel | baris = karyawan (dari `GET /api/v1/employees?period_id=&work_base_id=`), kolom = tanggal; isi: check in/out, overtime, badge status, badge review |
| Edit | modal `Edit Absensi` → `POST /prepare/lengkapi` (`records: [...]`) |
| Sinkronisasi data | `GET /prepare/list`, `GET /prepare/stats`, `GET /prepare/employee-groups`, `GET /api/v1/leave/types` |
| Komponen dipakai | `SyncKehadiranSettingsOffcanvas`, `LengkapiJktModal`, `PushPrepareModal`, `BaseModal`, `PageTabs` |

Endpoint yang hanya dipakai halaman ini (kandidat pembersihan):
- `POST /api/v1/attendance/prepare/sync` — hanya dipanggil `SyncKehadiran.vue:1096`.
- `POST /api/v1/attendance/prepare/lengkapi-jkt` — hanya dipanggil `LengkapiJktModal.vue:90`.
- Config page `sync-kehadiran` — dibaca `SyncKehadiran.vue:732`, `SyncKehadiranSettingsOffcanvas.vue:28`, dan **`audit.go:311`**.
- `GET /prepare/stats` — saat ini hanya dipanggil halaman lama.

---

## 3. Halaman Manual Sync (referensi alur)

**File:** `web/src/Pages/Admin/Attendance/ManualSync.vue` + komponen:

| Komponen | Baris | Endpoint yang dipanggil |
|----------|-------|-------------------------|
| `ManualSyncSettingsOffcanvas.vue` | 597 | config page `manual-sync`; `GET /manual-sync/groups` |
| `FetchEmployeesModal.vue` | 241 | `GET /manual-sync/employees`, `POST /manual-sync/fetch` |
| `LengkapiModal.vue` | 260 | `GET /manual-sync/employees`, `POST /manual-sync/lengkapi` |
| `WorktimeModal.vue` | 244 | `GET /manual-sync/employees`, `POST /manual-sync/worktime` |
| `PushPrepareModal.vue` | 342 | `GET /manual-sync/employees`, `GET /manual-sync/groups`, `POST /manual-sync/push-prepare` |

Alur Manual Sync: **Fetch** → deteksi per pola dari `att_raw_logs` → simpan `att_manual_detect` → edit manual di tabel → **Lengkapi** (perbaiki baris belum lengkap) → **Hitung Waktu Kerja** (analisis) → **Push ke Prepare** (`att_prepares`).

---

## 4. Backend — Mesin & Fungsi Kunci

| Fungsi | Lokasi | Baca/Tulis | Catatan untuk Auto Sync |
|--------|--------|-----------|-------------------------|
| `detectionWindow` | `manualsync.go:61` | baca config `manual-sync` | Jendela deteksi per tipe karyawan × keluarga shift; bisa dipakai ulang dengan config `auto-sync` |
| `fetchManualSync` | `manualsync.go:751` | tulis `att_manual_detect` | Deteksi scan per roster + `resolveFetchedTimes`; logika deteksi bisa diangkat ke mesin baru |
| `resolveFetchedTimes` / `fetchRowReviewStatus` | `manualsync_fetch_times.go` | pure | Aturan isi-kosong vs timpa; review `lengkap`/`perhatian` |
| `evaluateManualLengkapi` | `manualsync_lengkapi.go:35` | pure | Aturan lengkapi; parameter `rawScans` tidak tersedia di `att_prepares` |
| `lengkapiManualSync` | `manualsync_lengkapi.go:91` | baca/tulis `att_manual_detect` | Butuh versi `att_prepares` |
| `computeWorktime` | `manualsync_worktime.go:217` | pure | Menghitung status, hari_kerja, waktu_kerja, overtime, review |
| `applyWorktime` | `manualsync_worktime_handler.go:144` | baca/tulis `att_manual_detect` | Butuh versi `att_prepares` |
| `worktimeConfigFromPage` | `manualsync_worktime_handler.go:97` | baca config `manual-sync` | Butuh pembaca config `auto-sync` |
| `calculateManual` | `overtime.go:595` | baca engine lembur | Menghitung `lm_count`/`overtime_count` (multiplier); dipakai untuk isi ulang saat jam berubah |
| `prepareSync` / `syncPeriod` / `processPreparedRow` | `sync.go:62`, `:172`, `:375` | tulis `att_prepares` | Peta status/review + schedule + insert/update; status cuti memakai kode cuti mentah |
| `prepareLengkapi` | `prepare.go:589` | tulis `att_prepares` | Validasi `hari_kerja` 1/0.75/0.5, status, review; bisa membuat baris baru bila `id` kosong |
| `prepareLock` | `prepare.go:542` | tulis `att_prepares.is_locked` | Per `ids`; belum ada mode per scope |
| `prepareList` | `prepare.go:262` | baca `att_prepares` | Berhalaman; filter `group_codes[]`, `period_id`, `work_base_id` |
| `prepareStats` | `prepare.go:453` | baca `att_prepares` | Agregat lama; belum ada cuti/izin/sakit/perhatian |
| `serializePrepare` | `prepare.go:174` | pure | Bentuk objek prepare + label/badge |
| `manualSyncGroups` | `manualsync.go:1356` | baca `employee_group_masters` | Daftar `labels` + `masters` untuk pengaturan tab |
| `manualSyncEmployees` | `manualsync.go:596` | baca keanggotaan periode | Daftar anggota periode + `roster_days` untuk modal pilih karyawan |
| `employeeIDsInPeriodMembership`, `employeeIDsInGroupCodes`, `manualSyncMissingMembers`, `rejectPayrollLocked` | `manualsync*.go`, `prepare.go` | baca/lock | Helper scope yang sama dipakai semua aksi tulis |
| `defaultsFor` | `util.go:366` | pure | Default config per page; belum ada `auto-sync` |
| `leaveDaysInRange`, `leaveTypeName`, `allowedStatus`, `validReviewStatus`, `reviewForPrepare` | `util.go`, `prepare.go`, `sync.go` | baca | Aturan leave/status/review yang sudah ada |

**Mesin lembur:** `newOvertimeEngine`, `calculateManual` (`overtime.go`), membaca `overtime_rules`, `overtime_rule_details`, `attendance_calculator_configs`, `employee_overtime`.

---

## 5. Tabel yang Dibaca/Ditulis

| Tabel | Peran di fitur | Status di Auto Sync (usulan) |
|-------|----------------|------------------------------|
| `att_prepares` | target utama: `check_in`, `check_out`, `schedule_in`, `schedule_out`, `status`, `review_status`, `hari_kerja`, `lm`, `lm_count`, `overtime`, `overtime_count`, `late_minutes`, `notes`, `is_locked`, `locked_at`, `locked_by`, `periode_start`, `periode_end` | **ditulis langsung** (satu-satunya tabel data yang ditulis) |
| `attendance_configs` | config `auto-sync` (baru) | ditulis lewat `PUT /configs/auto-sync` |
| `att_raw_logs` | sumber deteksi Auto Sync | baca |
| `sch_employee_shift_rosters`, `sch_shifts`, `sch_work_patterns`, `sch_holidays` | roster, jadwal shift, pola kerja, hari libur | baca |
| `employee_period_members`, `employees`, `employee_work_histories`, `departments` | anggota periode, identitas, NIP, bagian | baca |
| `employee_group_masters`, `employee_group_members` | filter tab group & Lengkapi per tab | baca |
| `leave_requests`, `leave_types`, `leave_request_days` | status cuti/izin/sakit | baca |
| `pay_periods` | batas periode | baca |
| `overtime_rules`, `overtime_rule_details`, `attendance_calculator_configs`, `employee_overtime` | multiplier overtime/lm | baca |
| `att_manual_detect` | milik Manual Sync | **tidak disentuh** Auto Sync |

Catatan skema penting: `att_prepares` punya **UNIQUE `(employee_id, date)`**; tidak ada kolom `updated_by`; `hari_kerja` `DECIMAL(3,2) NOT NULL DEFAULT 1.00` dengan nilai sah 1 / 0.75 / 0.5; `status` menyimpan status tetap (`hadir`, `lembur`, `absent`, `off`, `libur`) atau kode jenis cuti.

---

## 6. Kesenjangan terhadap Spesifikasi Baru

| # | Spesifikasi | Kondisi sekarang | Dampak / pekerjaan |
|---|-------------|------------------|--------------------|
| 1 | Halaman & route `/admin/attendance/auto-sync` | belum ada | halaman, route, menu, `scripts/pages.json` baru |
| 2 | Nama "Auto Sync Kehadiran" | belum ada | judul halaman, menu, meta route |
| 3 | Tab work_base | pola `PageTabs` + `?tab=CODE` sudah ada | tiru pola halaman lama |
| 4 | Tombol Auto Sync | Manual Sync fetch ke `att_manual_detect`; Sync lama menulis `att_prepares` dengan detektor berbeda | mesin deteksi Manual Sync yang menulis `att_prepares` |
| 5 | Tombol Lengkapi = dropdown per tab pengaturan | Lengkapi lama global / `Lengkapi JKT` satu group | aksi lengkapi per tab `display_tabs.codes` |
| 6 | Tombol Hitung Waktu Kerja | `applyWorktime` hanya untuk `att_manual_detect` | mesin worktime untuk `att_prepares`; mapping `hari_kerja`, `lm`/`overtime`, count |
| 7 | Tombol Kunci | `prepareLock` per `ids` | usulan endpoint scope (periode × buku × tab aktif) |
| 8 | Pengaturan | `manual-sync` dan `sync-kehadiran` terpisah | page config `auto-sync` baru + default |
| 9 | Tab group karyawan | `display_tabs` sudah ada di kedua config | pakai `display_tabs` halaman `auto-sync` |
| 10 | Kartu Hadir/Absen/Cuti/Izin/Sakit/Perhatian Terkunci | `prepareStats` hanya agregat lama | endpoint statistik/rincian baru |
| 11 | Navigasi minggu Senin–Minggu, Minggu merah 20% | halaman lama navigasi per tanggal | state minggu + kolom Minggu berwarna |
| 12 | Kolom Nama: nama, NIP, Bagian | NIP = `employee.nip`/`employee_code`; bagian = `department.name` dari `/api/v1/employees` | data endpoint baru menyertakan `nip` + `bagian` (tanpa gantung izin `employees`) |
| 13 | Inline edit `check_in`, `check_out`, `hari_kerja` + overtime/lm otomatis + count + status/review | hanya modal edit lama; `prepareLengkapi` tidak menghitung ulang overtime/lm/status | endpoint preview + save dengan hitung ulang server-side |
| 14 | Tombol ✓ / ✗ di bawah sel | belum ada | komponen sel edit inline |
| 15 | Menyimpan langsung ke `att_prepares` | Manual Sync `att_manual_detect` | semua aksi tulis baru ke `att_prepares`; tanpa tabel/migrasi baru |

---

## 7. Kandidat Pembersihan Setelah Halaman Baru Terbukti

Dikerjakan **setelah** UAT halaman baru (bukan bagian Fase 1):

| File / route | Pemakai saat ini | Syarat hapus |
|--------------|------------------|--------------|
| `web/src/Pages/Admin/Attendance/SyncKehadiran.vue` | route `attendance.sync`, menu, `pages.json` | halaman baru sudah terbukti; redirect/alias route bila perlu |
| `web/src/Pages/Admin/Attendance/Components/SyncKehadiranSettingsOffcanvas.vue` | hanya `SyncKehadiran.vue` | ikut dihapus |
| `web/src/Pages/Admin/Attendance/Components/LengkapiJktModal.vue` | hanya `SyncKehadiran.vue` | ikut dihapus |
| `POST /api/v1/attendance/prepare/sync` | hanya `SyncKehadiran.vue` + tes | hapus handler/route/tes, pastikan tidak ada job/engine lain yang memanggil `syncPeriod` |
| `POST /api/v1/attendance/prepare/lengkapi-jkt` | hanya `LengkapiJktModal.vue` + tes | hapus handler/route/tes |
| Config page `sync-kehadiran` | halaman lama **dan `audit.go:311`** | pindahkan dulu pengaturan audit ke page lain (`hitung-lembur-*`/config baru) sebelum menghapus |
| `GET /api/v1/attendance/prepare/stats` | halaman lama | hapus setelah halaman baru tidak memakainya |
| Route menu `attendance.sync` + item sidebar + `scripts/pages.json` | menu admin | hapus bersamaan |
| `Supervisor/Attendance/SyncKehadiran.vue` (`supervisor.attendance.sync`) | route terpisah milik Supervisor | **tidak disentuh** |

Komponen Manual Sync (`ManualSyncSettingsOffcanvas`, `FetchEmployeesModal`, `LengkapiModal`, `WorktimeModal`, `PushPrepareModal`) tetap dipakai Manual Sync; komponen modal boleh dibuat menerima prop endpoint agar dipakai bersama Auto Sync.
