# Rencana Teknis — Auto Sync Kehadiran

**Tanggal:** 16 Desember 2026
**Status:** diimplementasikan dan terverifikasi (Fase 1–4 selesai 16 Desember 2026); halaman Sync Kehadiran lama sudah dibersihkan 17 Desember 2026. Lihat `docs/hasil-auto-sync-kehadiran.md` §6.
**Dasar:** `docs/inventaris-auto-sync-kehadiran.md`, permintaan user 16 Desember 2026, `docs/rencana-modul-m7-attendance.md`, `docs/inventaris-m7-attendance.md`.
**Sifat:** menambah halaman baru `/admin/attendance/auto-sync` yang menggantikan Sync Kehadiran. Semua aksi tulis langsung ke `att_prepares`; tidak memakai `att_manual_detect`. Halaman Sync Kehadiran lama tetap hidup sampai halaman baru lolos UAT, lalu dihapus pada paket terpisah.
**Larangan:** jangan menyentuh file schedule yang sedang dimodifikasi di working tree (`internal/modules/schedule/**`, `cmd/hris/main.go`, `web/src/Pages/Admin/Schedule/Roster/Index.vue`); jangan menulis `att_manual_detect` dari fitur Auto Sync; jangan menambah kolom/tabel DB tanpa persetujuan; jangan menghapus halaman Sync Kehadiran lama sebelum halaman baru terbukti; jangan mengubah engine/tabel/route Supervisor.

---

## 0. Ringkasan Keputusan (usulan)

| # | Keputusan | Usulan |
|---|-----------|--------|
| K-1 | Halaman & route | `/admin/attendance/auto-sync`, name `attendance.auto-sync`, file `Pages/Admin/Attendance/AutoSync.vue`, judul & menu **Auto Sync Kehadiran** |
| K-2 | Target simpan | Semua aksi tulis langsung ke `att_prepares`; `att_manual_detect` tidak disentuh; tanpa tabel/kolom baru |
| K-3 | Config halaman | Page config baru `auto-sync` di `attendance_configs`, bentuk menyalin `manual-sync` (deteksi, waktu kerja, tab group). Ditambahkan ke `allowedConfigPages` & `defaultsFor` |
| K-4 | RBAC | Pakai resource `attendances` yang ada: GET = view; `fetch` = create; `lengkapi`, `worktime`, `save`, `lock` = update. `RequireManagementReadOnly` tetap berlaku. Tanpa resource baru |
| K-5 | Mesin Auto Sync | Deteksi Manual Sync (jendela deteksi per pola, `detectManual`, `resolveFetchedTimes`) dipetakan ke kolom `att_prepares` memakai aturan status/review/schedule dari `sync.go` |
| K-6 | Lingkup data | Semua aksi tulis dibatasi anggota Karyawan Periode × work base; range dalam satu periode; tanggal masa depan dilewati; baris `is_locked` tidak disentuh; payroll terkunci ditolak |
| K-7 | Auto Sync default | Seperti Manual Sync: hanya isi sisi kosong; ada opsi **Timpa** (`overwrite`) yang mengganti jam dan mengosongkan analisis (lm/overtime/count/late) |
| K-8 | Lengkapi | Tombol dropdown; item = tab `display_tabs` dari Pengaturan. Klik item → modal singkat (checkbox `Lengkapi Absen`) → proses baris non-`lengkap` milik group codes tab itu |
| K-9 | Hitung Waktu Kerja | Modal pilih karyawan (pakai ulang `WorktimeModal`), memakai `computeWorktime` + `calculateManual`, menulis `hari_kerja`, `status`, `review_status`, `late_minutes`, `lm`, `lm_count`, `overtime`, `overtime_count` |
| K-10 | Inline edit | Klik sel → mode edit di sel: `check_in`, `check_out`, `hari_kerja` (1 / 0.75 / 0.5), `overtime` (Senin–Sabtu) atau `lm` (Minggu/hari libur/lembur), count read-only, status & review badge. Perubahan memanggil `POST /auto-sync/preview` (server yang menghitung); tombol ✓ simpan, ✗ batal di bawah sel |
| K-11 | Rumus inline | Server sebagai sumber kebenaran (`preview` + `save`), memakai mesin yang sama dengan Hitung Waktu Kerja; tidak ada duplikasi rumus di JS |
| K-12 | Navigasi minggu | Senin–Minggu, 7 kolom; panah `<` `>` geser ±7 hari bebas; data hanya diambil untuk tanggal yang berada di dalam periode terpilih; tanggal di luar periode tampil kosong |
| K-13 | Statistik | Kartu dihitung untuk seluruh periode terpilih × work base × tab group aktif (bukan hanya minggu yang tampil): Hadir, Absen, Cuti, Izin, Sakit, Perhatian Terkunci |
| K-14 | Kunci | `POST /auto-sync/lock` mengunci semua baris belum terkunci pada periode × work base × tab group aktif (dengan dialog konfirmasi) |
| K-15 | Komponen bersama | `FetchEmployeesModal` dan `WorktimeModal` diberi prop endpoint (default tetap endpoint `manual-sync`) agar dipakai bersama tanpa memecah Manual Sync |
| K-16 | Pembersihan halaman lama | Paket terpisah setelah UAT: hapus file/route/menu/endpoint Sync Kehadiran lama; config `sync-kehadiran` baru bisa dihapus setelah `audit.go:311` dipindah |

Keputusan yang masih perlu persetujuan ada di §12.

---

## 1. Tujuan

1. Menyediakan halaman **Auto Sync Kehadiran** yang nyaman untuk review dan koreksi kehadiran harian per minggu, dengan tampilan roster.
2. Menggabungkan **deteksi ala Manual Sync** dengan **penyimpanan langsung ke `att_prepares`** (tanpa push terpisah).
3. Menyediakan Lengkapi per tab, Hitung Waktu Kerja, inline edit dengan hitung ulang otomatis, dan Kunci.
4. Menghitung statistik lengkap: Hadir, Absen, Cuti, Izin, Sakit, Perhatian Terkunci.
5. Menyiapkan pembersihan Sync Kehadiran lama setelah halaman baru terbukti.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Cakupan |
|------|---------|
| Backend | Endpoint `auto-sync/*`, config page `auto-sync`, mesin deteksi/lengkapi/worktime/preview/save/lock/stats |
| Frontend | Halaman `AutoSync.vue`, drawer `AutoSyncSettingsOffcanvas.vue`, pemakaian ulang modal Manual Sync |
| Navigasi | Route, menu sidebar, `scripts/pages.json`, judul |
| Uji | Unit test fungsi murni, integration test endpoint, route matrix, build frontend |
| Dokumentasi | Laporan hasil singkat setelah eksekusi |

### 2.2 Out of scope (paket terpisah)

- Penghapusan halaman Sync Kehadiran lama dan file/route/endpoint terkait (§11).
- Perubahan Supervisi (`supervisor.attendance.sync`).
- Perubahan skema `att_prepares` (mis. menambah `waktu_kerja` atau `time_scan_result`).
- Refactor Manual Sync.

---

## 3. Kontrak API (usulan)

Semua di bawah guard `RequireAuth` + `RequireManagementReadOnly`; prefix `/api/v1/attendance`.

| Method | Path | Guard | Fungsi |
|--------|------|-------|--------|
| GET | `/auto-sync/data` | `attendances` V | Data grid 1 minggu: karyawan + baris prepare |
| GET | `/auto-sync/stats` | `attendances` V | Angka 6 kartu |
| GET | `/auto-sync/employees` | `attendances` V | Daftar anggota periode untuk modal (wrapper `manualSyncEmployees`) |
| POST | `/auto-sync/fetch` | `attendances` C | **Auto Sync**: deteksi → `att_prepares` |
| POST | `/auto-sync/lengkapi` | `attendances` U | Lengkapi baris per scope/tab |
| POST | `/auto-sync/worktime` | `attendances` U | Hitung waktu kerja & lembur |
| POST | `/auto-sync/preview` | `attendances` V | Hitung ulang satu sel tanpa menyimpan |
| POST | `/auto-sync/save` | `attendances` U | Simpan inline edit satu sel |
| POST | `/auto-sync/lock` | `attendances` U | Kunci baris per scope |

Config memakai endpoint generik yang sudah ada:
- `GET /api/v1/attendance/configs/auto-sync` (configRead)
- `PUT /api/v1/attendance/configs/auto-sync` (`attendance_configs` U)
- `GET /api/v1/attendance/manual-sync/groups` dipakai ulang untuk daftar master group di drawer.

### 3.1 `GET /auto-sync/data`

Query: `period_id` (wajib), `work_base_id` (wajib), `start_date`, `end_date` (wajib, ≤ 7 hari, di dalam periode), `group_codes[]` (opsional).

Respons:

```json
{
  "employees": [
    { "id": 1, "name": "IFAN SOFYAN MUNAWAR", "nip": "EMP260009", "bagian": "Ink & Color", "group_codes": ["A1"] }
  ],
  "rows": [ /* serializePrepare + employee_id, date, check_in, check_out, hari_kerja, overtime, overtime_count, lm, lm_count, status, review_status, is_locked, schedule_in, schedule_out */ ],
  "leave_types": [{ "code": "itm", "name": "Izin..." }]
}
```

- `employees` = anggota periode × work base (sudah disaring `group_codes[]` bila dikirim), memuat `nip` (`employees.nip`/`employee_code`) dan `bagian` (`departments.name` lewat work history yang berlaku di range).
- `rows` = baris `att_prepares` untuk employee di atas pada range tanggal (tidak berhalaman; maksimal 7 hari).
- Tidak bergantung pada izin resource `employees` atau `leave`.

### 3.2 `GET /auto-sync/stats`

Query sama dengan data, `start_date`/`end_date` default batas periode. Respons:

```json
{ "hadir": 121, "absen": 206, "cuti": 2, "izin": 1, "sakit": 0,
  "perhatian_terkunci": 4, "perhatian": 3, "terkunci": 2, "total": 330 }
```

Aturan hitung (scope periode × work base × group codes):
- `hadir` = `status IN ('hadir','lembur')`
- `absen` = `status = 'absent'`
- `izin` = `LOWER(status) IN ('izin','itm','imt','ipa')`
- `sakit` = `LOWER(status) IN ('sakit','skt')`
- `cuti` = status berupa kode jenis cuti aktif lain (case-insensitive) atau `'cuti'`
- `perhatian` = `review_status = 'perhatian'`
- `terkunci` = `is_locked = 1`
- `perhatian_terkunci` = `review_status = 'perhatian' OR is_locked = 1` (union)

### 3.3 `POST /auto-sync/fetch`

Body: `period_id`, `work_base_id`, `start_date`, `end_date`, `employee_ids[]` (wajib), `overwrite` (bool).

Validasi sama dengan `manualSyncFetch`: range dalam periode, semua karyawan anggota periode × buku, payroll tidak terkunci. Rentang dipotong sampai `MIN(end_date, hari ini)`.

Alur per karyawan × tanggal roster (`collapseRostersByEmployeeDate`):
1. Ambil scan mentah hari itu (plus hari berikutnya untuk roster overnight) dari `att_raw_logs`; hitung jendela dengan `detectionWindow(config auto-sync, tipe karyawan, keluarga shift)`; `detectManual` menghasilkan `detectIn`, `detectOut`.
2. Cek cuti (`leaveDaysInRange`): cuti penuh → status = kode cuti huruf kecil, review `lengkap`; setengah hari → status mengikuti kehadiran, catatan `Cuti setengah hari` (`notesFor` dipakai ulang).
3. Tanpa cuti: status = `statusFor(pattern, hasTimes, isHoliday, isSunday, external)` (aturan `sync.go`); pertahankan `lembur` bila baris lama berstatus `lembur` dan hasilnya `hadir` (sama seperti `processPreparedRow`).
4. Jam: pakai `resolveFetchedTimes` (tanpa `overwrite`: isi sisi kosong; dengan `overwrite`: ganti keduanya). Review pakai `syncReview` (nilai lama `perhatian`/`tidak_lengkap`/`under_hour`/`over_hour` dipertahankan).
5. Schedule in/out dari roster (termasuk shift khusus) — ekstrak helper dari `processPreparedRow` agar tidak menyalin logika.
6. Tulis `att_prepares`:
   - Baris belum ada → INSERT (`uuid`, `employee_id`, `date`, `periode_start/end`, `check_in/out`, `schedule_in/out`, `status`, `review_status`, `hari_kerja = 1.00`, overtime/lm/count/late = 0, `notes`, timestamp).
   - Baris ada & `is_locked` → lewati (`skipped_locked`).
   - Baris ada → UPDATE kolom yang berubah; bila `overwrite`, reset `lm/lm_count/overtime/overtime_count/late_minutes = 0` agar Hitung Waktu Kerja dijalankan ulang. `hari_kerja` tidak diubah saat overwrite.
7. Ringkasan respons: `inserted`, `updated`, `unchanged`, `skipped_locked`, `skipped_future`, `failed`, `message`.

Catatan: baris di bulan yang sama tetapi tidak punya roster tidak dibuat (mengikuti Manual Sync = hanya hari roster).

### 3.4 `POST /auto-sync/lengkapi`

Body: `period_id`, `work_base_id`, `start_date`, `end_date` (default batas periode), `group_codes[]` atau `employee_ids[]`, `fill_absen` (bool).

- Scope = anggota periode × buku ∩ group/employee.
- Ambil baris `att_prepares` di range yang `review_status <> 'lengkap'` dan `is_locked = 0`.
- Per baris pakai aturan `evaluateManualLengkapi(date, pattern, external, checkIn, checkOut, rawScans=false, roster, fill_absen)` (baris prepare tidak menyimpan raw scan).
- Tulis `check_in`/`check_out` bila terisi dari jadwal, dan `review_status` bila hasil tidak kosong. Status tidak diubah (sama seperti Manual Sync).
- Respons: `{ success, message, stats: { processed, lengkap, diisi, dilewati, gagal } }`.

### 3.5 `POST /auto-sync/worktime`

Body: `period_id`, `work_base_id`, `start_date`, `end_date` (default batas periode), `employee_ids[]` atau `group_codes[]` (wajib salah satu).

- Scope baris `att_prepares` milik anggota periode × buku ∩ pilihan. Baris `is_locked = 1` dilewati (`skipped_locked`).
- Per baris kumpulkan input seperti `applyWorktime`: roster (scheduleIn, pattern/employeeType, shift external, dayoff, Minggu, libur), work hour dari `sch_work_patterns` (termasuk Sabtu `sat_type = half`), leave code, config `worktime_*` dari page `auto-sync`.
- Jalankan `computeWorktime` → `res` (`Status`, `HariKerja`, `WaktuKerja`, `Overtime`, `ReviewStatus`).
- Petakan ke `att_prepares`:
  - `status` = `res.Status`
  - `review_status` = `res.ReviewStatus`
  - `late_minutes` = `lateMinutes(checkIn, scheduleIn, lateTolerance)`
  - `hari_kerja` = `res.HariKerja` bila nilainya 0.5 / 0.75 / 1; selain itu nilai lama dipertahankan (kolom hanya menerima 1 / 0.75 / 0.5)
  - Lembur/LM: `calc := calculateManual(res.Overtime, workPatternID, isHoliday, isSunday, isSaturday, patternType)`; tulis `lm/lm_count` atau `overtime/overtime_count` sesuai hasil `calc` (keduanya direset dulu bila tidak dipakai).
  - `waktu_kerja` tidak disimpan (tidak ada kolomnya).
- Respons: `{ success, message, stats: { processed, updated, skipped_locked, failed } }`.

### 3.6 `POST /auto-sync/preview`

Body: `{ employee_id, date, check_in, check_out, hari_kerja?, overtime?, lm? }`.

- Resolve roster & pekerjaan (`membership`, `isSunday`, `isHoliday`, pattern, shift, workHour) — tanpa menulis.
- Hitung dengan `computeWorktime` (input jam dari body).
- Tentukan hari LM (aturan `calculateManual`: `SHIFT` → hanya libur; non-`SHIFT` → libur atau Minggu).
- Bila body mengirim `overtime`/`lm` eksplisit (diedit pengguna), pakai nilai itu sebagai menit; selain itu pakai `res.Overtime`.
- Hitung count via `calculateManual`.
- Respons: `{ check_in, check_out, hari_kerja, status, review_status, overtime, overtime_count, lm, lm_count, late_minutes }`.

### 3.7 `POST /auto-sync/save`

Body: `{ id?, employee_id?, date?, check_in, check_out, hari_kerja, overtime?, lm? }`.

- Validasi: baris ada (atau karyawan+date untuk baris baru — usulan D-5), karyawan anggota periode × buku, tanggal dalam periode, payroll tidak terkunci, baris tidak terkunci, `hari_kerja` ∈ {1, 0.75, 0.5}.
- Check-out shift malam: pakai `adjustOvernightManualCheckOut` seperti `manualSyncSave`.
- Hitung ulang seperti preview di server; tulis `check_in`, `check_out`, `hari_kerja`, `status`, `review_status`, `late_minutes`, `overtime`, `overtime_count`, `lm`, `lm_count`, `schedule_in/out` (bila baris baru).
- Respons: `{ success, message, data: <serializePrepare + employee> }`.

### 3.8 `POST /auto-sync/lock`

Body: `{ period_id, work_base_id, group_codes[] }` (group kosong = semua anggota).
- `UPDATE att_prepares SET is_locked = 1, locked_at = NOW(), locked_by = ?, updated_at = NOW()` untuk scope belum terkunci.
- Respons: `{ success, message, data: { updated } }`.

---

## 4. Config `auto-sync`

`defaultsFor` (`util.go:366`) ditambah:

```go
case "auto-sync":
    return map[string]any{
        "detection_default":          map[string]any{"start": "05:00:00", "end": "23:00:00"},
        "detection_windows":          map[string]any{},
        "display_group_label":        "MANAJEMEN GAJI",
        "display_tabs":               []any{},
        "worktime_half_day":          false,
        "worktime_tolerance_minutes": 0,
        "late_tolerance_minutes":     0,
        "rounding_tolerance_minutes": 6,
        "worktime_templates":         map[string]any{},
    }
```

`allowedConfigPages` (`configs.go:12`) ditambah `"auto-sync": true`.

---

## 5. Frontend

### 5.1 File baru

| File | Isi |
|------|-----|
| `web/src/Pages/Admin/Attendance/AutoSync.vue` | Halaman utama |
| `web/src/Pages/Admin/Attendance/Components/AutoSyncSettingsOffcanvas.vue` | Drawer pengaturan (sub-tab Deteksi, Waktu Kerja, Group) |

### 5.2 Struktur halaman (sesuai permintaan)

1. **Tab work_base** di paling atas: `PageTabs` mode strip, `?tab=CODE`, sumber `workBase.activeItems` (pola sama dengan halaman lama).
2. **Judul + tombol**: `Auto Sync Kehadiran`; tombol urut:
   - **Auto Sync** (primary) → buka `FetchEmployeesModal` (endpoint auto-sync)
   - **Lengkapi** (dropdown) → item dari `display_tabs` aktif; klik item → modal kecil berisi nama tab, rentang tanggal, checkbox `Lengkapi Absen`, tombol Proses
   - **Hitung Waktu Kerja** → buka `WorktimeModal` (endpoint auto-sync)
   - **Kunci** → `ConfirmDialog`, lalu `POST /auto-sync/lock`
   - **Pengaturan** → buka `AutoSyncSettingsOffcanvas`
3. **Tab group karyawan** di bawah header: `PageTabs` dari `display_tabs`; pilihan memfilter baris tabel berdasarkan `employee.group_codes` (lokal, tanpa reload).
4. **6 kartu statistik**: Hadir, Absen, Cuti, Izin, Sakit, Perhatian Terkunci (warna mengikuti kartu lama: Hadir hijau, Absen merah, Cuti biru, Izin kuning, Sakit ungu, Perhatian Terkunci oranye/merah).
5. **Panel**: dropdown Periode; navigasi minggu (`<`, label rentang minggu, `>`), 7 tombol/kolom hari Senin–Minggu dengan hari Minggu ber-aksen merah; search karyawan; filter Bagian; filter Status.
6. **Tabel roster**:
   - Kolom sticky Nama: Nama (bold), NIP (`nip`), Bagian (`bagian`).
   - 7 kolom tanggal Senin–Minggu; header menampilkan tanggal + nama hari; kolom Minggu background merah 20% (`bg-(--danger)/20`) di header dan sel.
   - Isi sel (mode tampil): `check_in` – `check_out`, `hari_kerja`, `overtime`/`lm` + count, badge status, badge review; ikon gembok bila `is_locked`.
   - Klik sel → mode edit di dalam sel:
     - input time `check_in`, input time `check_out`
     - select `hari_kerja` (1 / 0.75 / 0.5)
     - input menit `overtime` (Senin–Sabtu) atau `lm` (Minggu/hari libur/lembur)
     - badge read-only `overtime_count` / `lm_count` (hasil multiplier)
     - badge status & review yang ikut berubah
     - baris bawah sel: tombol **✓** (simpan → `POST /auto-sync/save`) dan **✗** (batal)
   - Setiap perubahan input memicu `POST /auto-sync/preview` (debounce 250–300 ms, request terakhir yang menang); tombol simpan disabled selama request berjalan.
   - Sel terkunci / di luar periode / bukan anggota: tidak bisa diedit.
   - Sel kosong (belum ada baris prepare): tampil `—`; usulan dapat diklik untuk membuat baris (lihat §12).
7. **Banner hasil aksi** (sukses/gagal) dan state loading/empty.

### 5.3 Drawer Pengaturan

Meniru `ManualSyncSettingsOffcanvas.vue`:
- **Deteksi**: jendela bawaan (mulai/selesai) + matriks jendela per tipe karyawan × keluarga shift.
- **Waktu Kerja**: half day, toleransi waktu kerja, toleransi telat, toleransi pembulatan, matriks template aturan per tipe × keluarga.
- **Group**: `display_group_label`, daftar tab tampilan `{ id, name, codes[] }` (tab ini dipakai untuk tab group karyawan sekaligus item dropdown Lengkapi).
- Simpan ke `PUT /api/v1/attendance/configs/auto-sync`; emit `saved` ke halaman.

### 5.4 Komponen yang diubah

| File | Perubahan |
|------|-----------|
| `FetchEmployeesModal.vue` | Tambah prop `actionEndpoint` (default `/api/v1/attendance/manual-sync/fetch`) dan `employeesEndpoint` (default manual-sync) |
| `WorktimeModal.vue` | Sama: prop endpoint, default manual-sync |
| `router/index.js` | Tambah route `attendance/auto-sync` meta `{ title: 'Auto Sync Kehadiran', resource: 'attendances', scope: 'view' }` |
| `Sidebar.vue` | Tambah item `Auto Sync Kehadiran` (ikon sinkron) sebelum item lama |
| `scripts/pages.json` | Tambah `/admin/attendance/auto-sync` (urut alfabetis) |

Halaman lama tidak diubah pada paket ini.

---

## 6. Peta File Backend

| File | Aksi |
|------|------|
| `internal/modules/attendance/autosync.go` | **Baru** — handler HTTP semua endpoint + validasi scope |
| `internal/modules/attendance/autosync_engine.go` | **Baru** — mesin fetch/lengkapi/worktime/preview/save/lock + fungsi purnahitung |
| `internal/modules/attendance/autosync_test.go` | **Baru** — unit test fungsi murni |
| `internal/modules/attendance/autosync_integration_test.go` | **Baru** — integration test endpoint |
| `internal/modules/attendance/module.go` | **Ubah** — daftarkan 9 route `auto-sync/*` |
| `internal/modules/attendance/configs.go` | **Ubah** — `"auto-sync": true` |
| `internal/modules/attendance/util.go` | **Ubah** — `defaultsFor("auto-sync")` |
| `internal/modules/attendance/sync.go` | **Ubah** — ekstrak helper schedule/notes/status-prepare agar dipakai bersama tanpa mengubah perilaku `syncPeriod` |
| `internal/modules/attendance/module_route_test.go` | **Ubah** — tambah route baru ke matriks |
| `web/src/Pages/Admin/Attendance/AutoSync.vue` | **Baru** |
| `web/src/Pages/Admin/Attendance/Components/AutoSyncSettingsOffcanvas.vue` | **Baru** |
| `web/src/Pages/Admin/Attendance/Components/FetchEmployeesModal.vue` | **Ubah** — prop endpoint |
| `web/src/Pages/Admin/Attendance/Components/WorktimeModal.vue` | **Ubah** — prop endpoint |
| `web/src/router/index.js` | **Ubah** |
| `web/src/Layouts/Admin/Sidebar.vue` | **Ubah** |
| `scripts/pages.json` | **Ubah** |

Tidak diubah: `sync.go` fungsi yang dipanggil halaman lama (kecuali ekstraksi helper tanpa perubahan perilaku), `manualsync*.go`, `prepare.go`, `audit.go`, file schedule yang sedang dirty.

---

## 7. Tahapan Pengerjaan

### Fase 1 — Fondasi config & baca (backend)
1. Tambah `"auto-sync"` ke `allowedConfigPages` + `defaultsFor` + tes validasi config.
2. Implementasi `GET /auto-sync/data` (bundle karyawan + baris + leave types).
3. Implementasi `GET /auto-sync/stats` (6 kartu + rincian).
4. Implementasi `GET /auto-sync/employees` (wrapper `manualSyncEmployees`).
5. Daftarkan route + perbarui `module_route_test.go`.
6. Tes: integration data/stats (anggota periode, filter group, range), config auto-sync.

### Fase 2 — Aksi tulis (backend)
1. Ekstrak helper prepare dari `sync.go` (status/review/schedule/notes) dan bungkus `defaultsFor("auto-sync")`.
2. Implementasi mesin **fetch** → `att_prepares` (deteksi manual + insert/update/lock/overwrite).
3. Implementasi **lengkapi** per scope/group.
4. Implementasi **worktime** (computeWorktime + calculateManual → kolom prepare).
5. Implementasi **preview** & **save** inline (dengan validasi lock/periode/member/overnight).
6. Implementasi **lock** per scope.
7. Daftarkan route; guard RBAC; tes integration tiap aksi.

### Fase 3 — UI (frontend)
1. `AutoSync.vue` kerangka: tab work base, header + tombol, tab group, kartu statistik, panel periode/minggu/filter.
2. Tabel roster mingguan + kolom Minggu merah 20% + format Nama/NIP/Bagian.
3. `AutoSyncSettingsOffcanvas.vue` + simpan/muat config `auto-sync`.
4. Hubungkan aksi: Auto Sync (FetchEmployeesModal), Lengkapi dropdown + modal konfirmasi, Hitung Waktu Kerja (WorktimeModal), Kunci (ConfirmDialog).
5. Inline edit sel + preview debounce + tombol ✓/✗ + refresh baris/stats setelah simpan.
6. Loading/empty/error states, guard izin (`auth.canUpdate('attendances')`).

### Fase 4 — Verifikasi
1. `go test ./internal/modules/attendance/...` (unit + integration + route).
2. `go build ./...` (atau perintah build proyek).
3. `npm run build` di `web/`.
4. Smoke manual di aplikasi lokal: buka `/admin/attendance/auto-sync`, login, tab work base, ganti minggu, periode, tab group, auto sync pada 1 karyawan uji, lengkapi per tab, hitung waktu kerja, inline edit (ubah jam → overtime/lm/count/status/review berubah → ✓ simpan → reload tetap; ✗ batal), kunci.

### Fase 5 — Penutup
1. Dokumentasi hasil singkat (`docs/`), catat keputusan yang dipilih.
2. Pembersihan Sync Kehadiran lama dikerjakan sebagai paket berikutnya setelah UAT (§11).

---

## 8. Rencana Uji

**Unit (tanpa DB):**
- mapping hasil `computeWorktime` → kolom `att_prepares` (status, review, hari_kerja, lm/overtime + count, hari Minggu/libur/SHIFT).
- `preview` untuk skenario: Senin–Sabtu dengan lembur, Minggu dengan LM, cuti, hari libur, setengah hari, overnight.
- aturan stats (izin = itm/imt/ipa, sakit = skt, cuti = kode lain, perhatian_terkunci union).

**Integration (gaya `manualSyncTestHandler` yang sudah ada):**
- fetch: insert baru, isi sisi kosong tanpa overwrite, overwrite mengganti jam + reset analisis, baris terkunci dilewati, tanggal masa depan dilewati, non-anggota ditolak.
- lengkapi: baris lengkap tidak disentuh, fill_absen mengisi satu sisi dari jadwal, scope group_codes hanya karyawan group.
- worktime: menulis semua kolom analisis, skip baris terkunci, status cuti/izin/sakit, count multiplier.
- preview/save: save menolak locked / payroll locked / hari_kerja tidak sah / non-anggota; save memperbarui count setelah overtime berubah; overnight check_out.
- lock: hanya scope, karyawan lain tidak terkunci; stats `terkunci` bertambah.
- route matrix: 9 route baru terdaftar dengan guard yang benar.

**Frontend:**
- `npm run build` sukses.
- Smoke manual checklist Fase 4.

---

## 9. Kriteria Selesai (Gates)

- [ ] Semua endpoint `auto-sync/*` terdaftar dan lulus tes integration + route matrix.
- [ ] Tidak ada penulisan ke `att_manual_detect` dari kode Auto Sync (diverifikasi grep + tes).
- [ ] Semua aksi tulis menghormati lock baris, payroll lock, keanggotaan periode, work base, dan rentang periode.
- [ ] Halaman `/admin/attendance/auto-sync` tampil sesuai layout: tab work base, judul + 5 tombol, tab group, 6 kartu, panel minggu/filter, tabel roster dengan Minggu merah 20%, inline edit ✓/✗.
- [ ] Auto Sync, Lengkapi per tab, Hitung Waktu Kerja, Kunci berfungsi dan memperbarui tabel + statistik.
- [ ] Inline edit menghitung ulang overtime/lm, count, status, review dan menyimpan ke `att_prepares`.
- [ ] `go test ./internal/modules/attendance/...` dan build frontend lulus.
- [ ] Halaman Sync Kehadiran lama belum dihapus dan tetap berfungsi sampai UAT selesai.

---

## 10. Risiko & Mitigasi

| Risiko | Mitigasi |
|--------|----------|
| Rumus beda antara preview dan worktime/save | Satu helper bersama di `autosync_engine.go` dipakai preview, save, worktime |
| `hari_kerja` hasil worktime di luar nilai sah kolom | Petakan hanya 0.5/0.75/1; selain itu pertahankan nilai lama |
| Status cuti campur kode vs kata (cuti/izin/sakit) | Stats membaca keduanya; worktime auto-sync menulis nilai `computeWorktime`; putuskan di §12 |
| Data minggu besar memperlambat halaman | Query range ≤ 7 hari, satu request `data`; index `att_prepares(date)` & `(employee_id,date)` sudah ada |
| Modal Manual Sync berubah perilaku | Prop endpoint ber-default nilai lama; tes/build memastikan Manual Sync tidak berubah |
| File schedule sedang dimodifikasi di working tree | Tidak menyentuh file tersebut; cek `git status` sebelum/sesudah |

---

## 11. Pembersihan Sync Kehadiran Lama (paket terpisah, setelah UAT)

1. Inventory ulang pemakai (`SyncKehadiran.vue`, `SyncKehadiranSettingsOffcanvas.vue`, `LengkapiJktModal.vue`, endpoint `prepare/sync`, `prepare/lengkapi-jkt`, `prepare/stats`, config `sync-kehadiran`).
2. Pindahkan pembacaan audit dari config `sync-kehadiran` (`audit.go:311`) ke config yang disetujui.
3. Hapus file Vue, route `attendance.sync`, item sidebar, entri `pages.json`.
4. Hapus handler/route/tes yang hanya dipakai halaman lama setelah dipastikan tidak ada job/engine lain memakai `syncPeriod`.
5. Refresh route test & build.

---

## 12. Keputusan yang Perlu Persetujuan

| # | Pertanyaan | Usulan |
|---|-----------|--------|
| D-1 | Config Auto Sync terpisah atau memakai config `manual-sync`? | **Terpisah** (`auto-sync`) agar perubahan pengaturan tidak memengaruhi Manual Sync |
| D-2 | Kartu "Perhatian Terkunci": satu kartu gabungan atau dua angka? | **Satu kartu** berisi jumlah baris `perhatian` ATAU `terkunci` (dengan rincian di tooltip) |
| D-3 | Auto Sync: rentang dan pilihan karyawan | Modal seperti Manual Sync: pilih karyawan + rentang (default seluruh periode, dipotong sampai hari ini) + opsi Timpa |
| D-4 | Lengkapi dropdown: apakah juga butuh opsi "Semua karyawan"? | **Hanya item per tab** sesuai permintaan |
| D-5 | Sel tanggal yang belum punya baris `att_prepares`: boleh dibuat lewat inline edit? | **Boleh** (upsert untuk anggota periode di tanggal dalam periode) — alternatif: read-only sampai Auto Sync/Lengkapi |
| D-6 | Navigasi minggu | **Bebas** geser lintas minggu; data hanya untuk tanggal dalam periode terpilih |
| D-7 | Lingkup tombol Kunci | **Seluruh periode × buku × tab aktif** (bukan hanya minggu yang tampil) |
| D-8 | `overtime`/`lm` di inline edit | Bisa diedit manual; count selalu dihitung ulang server dari nilai itu |
| D-9 | Rumus inline edit mengubah `status`/`review` secara otomatis | Ya, otomatis dari server; tidak ada dropdown status manual di sel |
| D-10 | `status` cuti/izin/sakit hasil Hitung Waktu Kerja | **Normalkan** ke `cuti`/`izin`/`sakit` (seperti `computeWorktime`), stats tetap membaca kode lama |
| D-11 | `waktu_kerja` | Tidak disimpan (kolom tidak ada); bila perlu disimpan, butuh kolom baru → di luar lingkup |
| D-12 | `hari_kerja` saat Hitung Waktu Kerja untuk hari tidak hadir | Pertahankan nilai lama; hanya hari hadir yang memakai hasil 0.5/0.75/1 |
| D-13 | Guard tombol aksi tulis | `attendances` C untuk fetch; `attendances` U untuk lengkapi/worktime/save/lock (berbeda dengan Manual Sync yang memakai C) |
