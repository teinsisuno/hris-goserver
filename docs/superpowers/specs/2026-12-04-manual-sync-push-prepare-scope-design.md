# Manual Sync — Push Prepare Terbatas Pilihan Karyawan / Group

Tanggal: 2026-12-04
Status: menunggu persetujuan

## Tujuan

Push Prepare di `/admin/attendance/manual-sync` tidak lagi menimpa seluruh
`att_prepares` dalam rentang tanggal. HR memilih karyawan (search + multi-select)
atau group, dan hanya anggota Karyawan Periode terpilih di work base aktif yang
boleh ikut di-push.

## Aturan push

- **Rentang tanggal**: hanya `att_manual_detect.date` di antara `start_date` dan
  `end_date`; keduanya wajib di dalam periode terpilih (default = batas periode).
- **Cakupan karyawan**: minimal salah satu dari `employee_ids[]` atau
  `group_codes[]` wajib dikirim. Bila keduanya ada, hasilnya irisan.
- **Keanggotaan periode**: semua karyawan disaring lagi dengan
  `employee_period_members` untuk `period_id` + `work_base_id`. Karyawan yang
  bukan anggota ditolak (422) bila dipilih eksplisit.
- **Baris terkunci** (`att_prepares.is_locked = 1`) tetap dilewati.

## Status dan nilai yang ditulis

| Kondisi baris detect | `status` | `check_in` / `check_out` | `review_status` |
|---|---|---|---|
| Punya `leave_id` (cuti/izin/sakit) | kode tipe cuti (lowercase) | NULL | `lengkap` |
| Hari off (`work_pattern_type` OFF/LIBUR atau `sch_shifts.is_dayoff`) | `off` | tetap seperti hasil deteksi | `lengkap` |
| Ada scan | `hadir` | hasil deteksi | `lengkap` bila kedua ada, selain itu `perhatian`/`cek` |
| Tidak ada scan | `absent` | NULL | `perhatian` |

Saat menimpa baris yang sudah ada:

- `check_in`, `check_out`, `schedule_in`, `schedule_out`, `status`,
  `review_status`, `periode_start`, `periode_end` ditulis ulang.
- `lm = 0`, `lm_count = 0`, `overtime = 0`, `overtime_count = 0`.
- `late_minutes` **tidak** disentuh, karena perhitungan late hanya berlaku untuk
  shift keluarga P.
- Baris baru memakai nilai default kolom (nol) untuk kolom LM/overtime.

## Backend

`internal/modules/attendance/manualsync.go` — `manualSyncPushPrepare`:

- Terima `employee_ids[]` dan `group_codes[]`; `work_base_id` menjadi wajib.
- Validasi periode, work base, dan rentang di dalam periode (pola yang sama
  dengan `manualSyncFetch`).
- Resolve `members = employeeIDsInPeriodMembership(periodID, workBaseID)`.
- `employee_ids`: tolak dengan `manualSyncMissingMembers` bila ada yang bukan
  anggota.
- `group_codes`: saring `members` lewat `employee_group_members` +
  `employee_group_masters.code`.
- Bila tidak ada `employee_ids` maupun `group_codes` → 422
  ("Pilih karyawan atau group terlebih dahulu.").
- Tambahkan `d.employee_id IN (scope)` ke query `att_manual_detect`.
- Muat `sch_shifts.is_dayoff` bersama start/end shift yang sudah diambil, dan
  petakan `leave_id` → `leave_types.code` seperti yang dipakai daftar manual sync.
- Ganti blok "skip off/cuti" dengan penentuan status di tabel atas.
- Tetap lewati `is_locked`.
- Query update menambahkan empat kolom nol; `late_minutes` tidak diubah.

## Frontend

- Komponen baru `web/src/Pages/Admin/Attendance/Components/PushPrepareModal.vue`:
  - Dua mode: **Pilih Karyawan** (search + centang banyak + pilih semua) dan
    **Per Group** (centang group dari `GET /manual-sync/groups`).
  - Daftar karyawan dari `GET /manual-sync/employees` (sudah disaring keanggotaan
    periode + work base), dengan `group_codes[]` saat mode group.
  - Ringkasan: periode, rentang tanggal, work base, jumlah karyawan/group.
  - Tombol "Push Prepare" mengirim `period_id`, `start_date`, `end_date`,
    `work_base_id`, dan `employee_ids`/`group_codes`.
- `ManualSync.vue`:
  - Tombol Push Prepare membuka modal (bukan langsung `confirm` + push).
  - Tombol dinonaktifkan bila periode/work base belum dipilih.
  - Setelah push, banner menampilkan `pushed`/`skipped` dari respons.

## Non-goals

- Mengubah Fetch Data, Lengkapi, atau cara `att_manual_detect` dibuat.
- Mengubah baris `att_prepares` di luar karyawan yang dipilih.
- Menimpa baris terkunci.

## Testing

- Integration test backend (`HRIS_EMP_IT=1`):
  - Hanya karyawan yang dipilih yang tertimpa; karyawan lain di rentang yang
    sama tidak berubah.
  - Karyawan bukan anggota periode ditolak 422.
  - `group_codes` mempersempit ke anggota group.
  - Off → `status=off`; cuti → kode cuti dan `check_in`/`check_out` NULL.
  - Baris terkunci tidak berubah; `lm`/`overtime` ternolkan; `late_minutes` tetap.
- Build frontend + smoke manual modal (tanpa browser otomatis bila tidak tersedia).
