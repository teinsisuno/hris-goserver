# Desain: Tombol Lengkapi JKT di Halaman Sync Kehadiran

Tanggal: 2026-12-01
Status: disetujui 2026-12-01

## Maksud

Halaman **Sync Kehadiran** (`/admin/attendance/sync`) menampilkan baris
`att_prepares` hasil Sync. Banyak baris milik karyawan group Jakarta tetap
kosong (`check_in`/`check_out` `NULL`) padahal menurut roster mereka masuk
kerja. HR saat ini harus membuka sel satu per satu untuk mengisi jam.

Fitur ini menambah tombol **Lengkapi JKT** yang mengisi jam kehadiran secara
massal untuk karyawan group Jakarta berdasarkan roster → shift
(`work_hour_start`/`work_hour_end`):

- hanya hari kerja dan Sabtu — **Minggu dan holiday tidak disentuh**;
- hari dengan cuti/izin/sakit approved dilewati;
- hari off roster, baris terkunci, dan baris yang jamnya sudah lengkap
  dilewati;
- sisi jam yang kosong diisi dari jadwal shift, termasuk bila kedua sisi
  kosong.

## Tujuan

- Tombol **Lengkapi JKT** di toolbar Sync Kehadiran, membuka modal rentang
  tanggal (default: awal periode terpilih sampai hari ini, dibatasi akhir
  periode).
- Aksi memproses **semua karyawan group Jakarta** dalam rentang tersebut —
  tidak memilih karyawan satu per satu.
- Group Jakarta diatur lewat **pointing** di Pengaturan Sync Kehadiran:
  pilih label group sumber + centang kode group. Disimpan di config
  `sync-kehadiran`.
- Server menghitung aturan dan menulis update; UI hanya mengirim periode,
  buku kerja, dan rentang tanggal.
- Setelah proses, tabel dimuat ulang dan hasilnya tampil sebagai banner.

## Non-tujuan

- Tidak mengubah alur `prepare/sync`, `prepare/lengkapi` (editor sel), audit,
  atau lock.
- Tidak membuat baris `att_prepares` baru. Hanya baris hasil Sync yang sudah
  ada yang diperbarui.
- Tidak mengubah `schedule_in`/`schedule_out`, `late_minutes`, `lm`,
  `overtime`, `hari_kerja`, atau `notes`.
- Tidak menyentuh `att_manual_detect`; tombol Lengkapi di halaman Manual Sync
  tetap seperti sekarang.
- Tidak memproses Minggu atau hari libur, walau roster-nya berisi shift.

## Anti-tujuan

- Mengisi jam pada hari libur/Minggu atau hari cuti seolah karyawan masuk.
- Menimpa jam hasil scan/editan HR yang sudah ada.
- Mengubah baris terkunci.
- Memproses karyawan di luar group Jakarta, periode, atau buku kerja yang
  dipilih.
- Membuat baris kehadiran dari nol untuk karyawan yang belum pernah di-Sync.

## Kendala & konteks yang sudah ada

- `/admin/attendance/sync` → `SyncKehadiran.vue`; backend menulis
  `att_prepares`, bukan `att_manual_detect` (itu halaman Manual Sync).
- `att_prepares` punya satu baris per `(employee_id, date)` dan kolom
  `check_in`, `check_out`, `status`, `review_status`, `is_locked`.
- Sync mengisi seluruh hari dalam rentang untuk setiap anggota Karyawan
  Periode, jadi baris yang perlu dilengkapi umumnya sudah ada.
- Jam kerja shift tersedia lewat `rosterRow.workStart()` / `workEnd()` dan
  flag `IsOvernight`.
- Hari libur dibaca dari `sch_holidays` (`holidaySet`) dan/atau
  `roster.IsHoliday`; Minggu dari tanggal dan/atau `roster.IsSun` — pola yang
  sama dipakai `processPreparedRow`.
- Cuti/izin/sakit approved dibaca dari `leave_request_days` +
  `leave_requests.status = 'approved'` (`leaveDaysInRange`).
- Group karyawan: `employee_group_masters` (`group_label`, `code`) dan
  `employee_group_members`. Pola filter yang sama dipakai Manual Sync dan
  Audit.
- Config halaman dibaca via `pageConfig("sync-kehadiran")`; offcanvas
  menyimpan seluruh config (PUT menimpa), dengan `passthrough` untuk key yang
  tidak dikelola form.
- Aksi tulis baris prepare memakai izin `edit attendances` (sama dengan
  `prepare/lengkapi`).

## Pendekatan

- **A. Endpoint bulk di server (dipilih).**
  `POST /api/v1/attendance/prepare/lengkapi-jkt` menerima periode, buku
  kerja, dan rentang tanggal. Server membaca config group JKT, memuat roster
  + holiday + leave + baris prepare, mengevaluasi, lalu meng-update. Aturan
  dapat diuji di Go dan konsisten dengan `prepare/sync`/`manual-sync/lengkapi`.
- **B. Klien memanggil `/prepare/lengkapi` per baris.** Ditolak: aturan pindah
  ke frontend, N request, rawan timeout, dan endpoint itu menerima jam manual,
  bukan perintah "isi dari jadwal".
- **C. Job async ala Audit.** Ditunda: `syncPeriod` sendiri sudah memproses
  rentang penuh secara sinkron. Bila volume terbukti berat, isi endpoint bisa
  dipindah ke job tanpa mengubah kontraknya.

## Kontrak API

`POST /api/v1/attendance/prepare/lengkapi-jkt`
Izin: `edit attendances`.

Request:

```json
{
  "period_id": 12,
  "work_base_id": 3,
  "start_date": "2026-12-01",
  "end_date": "2026-12-20"
}
```

Validasi:

- `period_id`, `work_base_id`, `start_date`, `end_date` wajib; `start_date <=
  end_date`; rentang harus di dalam periode (422, pola yang sama dengan Manual
  Sync).
- `end_date` di-clamp ke hari ini (tanggal setelah hari ini tidak diproses,
  sama seperti Sync). Bila `start_date > hari ini` → 422.
- Bila pointing group JKT belum diatur (`group_label` kosong atau
  `group_codes` kosong) → 422 dengan pesan yang mengarahkan ke Pengaturan.
- Bila tidak ada karyawan group JKT di Karyawan Periode/buku itu → sukses
  dengan pesan "Tidak ada karyawan group Jakarta pada lingkup ini."

Respons:

```json
{
  "success": true,
  "message": "12 baris dilengkapi (12 check-in, 10 check-out), 40 dilewati, 2 terkunci.",
  "stats": {
    "dilengkapi": 12,
    "diisi_in": 12,
    "diisi_out": 10,
    "dilewati": 40,
    "terkunci": 2,
    "gagal": 0
  }
}
```

- `dilengkapi`: baris yang berubah (minimal satu sisi terisi).
- `diisi_in` / `diisi_out`: jumlah sisi yang terisi.
- `dilewati`: baris tidak memenuhi kriteria (Minggu, holiday, leave, off,
  tanpa shift, tanpa jam shift, sudah lengkap, tidak punya baris prepare).
- `terkunci`: baris `is_locked` yang dilewati.
- `gagal`: update DB gagal.

## Aturan evaluasi (fungsi murni)

Evaluasi per baris `att_prepares` yang sudah ada, dengan roster
`(employee_id, date)` hasil `pickRoster` (prefer roster bershift, lalu id
terkecil).

Urutan:

1. Tanggal Minggu (`isSundayStr` atau `roster.IsSun`) → lewati.
2. Holiday (`holidaySet` atau `roster.IsHoliday`) → lewati.
3. Ada `leave_request_days` approved pada tanggal itu (portion > 0) → lewati.
4. `roster == nil` → lewati.
5. `workStart`/`workEnd` kosong atau `00:00:00` → lewati.
6. Hari off roster (`external` persis `M`/`L`, `roster.IsDayoff`, atau status
   baris `libur`/`off`) → lewati.
7. Status baris adalah kode tipe cuti (`leaveCodeSet()`, termasuk
   `cuti`/`izin`/`sakit`) → lewati.
8. `is_locked` → hitung `terkunci`, lewati.
9. `check_in` **dan** `check_out` sudah ada → lewati.
10. Isi sisi yang kosong:
    - `check_in` kosong → `date + workStart`.
    - `check_out` kosong → `date + workEnd`; bila `IsOvernight` atau
      `workEnd <= workStart` → `+1 hari`.
11. Setelah pengisian: bila `status` baris adalah `absent` (atau kosong) →
    `hadir`. Status lain (`hadir`, `lembur`) dipertahankan. `review_status`
    di-set `cek` pada baris yang berubah, supaya HR memeriksa jam hasil
    jadwal.

Catatan:

- Pencocokan `M`/`L` dan kode cuti mengikuti konvensi Manual Sync: persis,
  bukan kode turunan.
- Jam yang sudah ada tidak pernah ditimpa. Bila hanya satu sisi kosong, hanya
  sisi itu yang diisi.
- Pengecekan "kedua sisi ada" memakai nilai di `att_prepares`, bukan hasil
  deteksi ulang.

## Perubahan backend

- File baru `internal/modules/attendance/prepare_lengkapi_jkt.go`:
  - `evaluateLengkapiJKT(...)` — fungsi murni, tanpa DB, untuk aturan di atas.
  - `lengkapiJKTPrepare(periodID, workBaseID int64, label string, codes []string, start, end string) map[string]int`
    yang:
    1. menerima label + kode group hasil pembacaan config oleh handler
       (`lengkapi_jkt_group_label`, `lengkapi_jkt_group_codes`) — parameter
       eksplisit membuat service dapat diuji tanpa menulis config global;
    2. resolve karyawan = irisan keanggotaan group JKT,
       `employee_period_members` untuk periode + buku kerja;
    3. `rostersInRange` → `collapseRostersByEmployeeDate` → map
       `employee|date`;
    4. memuat `att_prepares` untuk karyawan + rentang (tidak termasuk
       `deleted_at`);
    5. holiday + leave map;
    6. evaluasi per baris lalu `updatePreparedRow` (hanya kolom yang berubah);
    7. mengumpulkan statistik.
  - `prepareLengkapiJKT` — handler HTTP: decode, validasi, panggil service,
    balas JSON.
- `internal/modules/attendance/module.go` — daftarkan route di blok
  ATTENDANCE PREPARE:
  `r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/prepare/lengkapi-jkt", h.prepareLengkapiJKT)`.
- `internal/modules/attendance/util.go` — tambah default config
  `sync-kehadiran`: `lengkapi_jkt_group_label: ""`,
  `lengkapi_jkt_group_codes: []any{}`.

## Perubahan frontend

### Pengaturan (`SyncKehadiranSettingsOffcanvas.vue`)

Tambah sub-tab ketiga **Lengkapi JKT** (sejajar "Tab Group" dan "Audit
Kehadiran"):

- Pilih **label group sumber** (dropdown `groupLabels`, dengan fallback label
  tersimpan yang tidak ada lagi di master).
- Daftar **checkbox kode** pada label itu (pola sama dengan "Kecualikan dari
  Over Hour"), dengan jumlah terpilih.
- Teks bantuan: kode yang dicentang adalah karyawan yang diproses tombol
  **Lengkapi JKT** di halaman Sync; jam diisi dari shift roster, bukan dari
  scan.
- Simpan ke config: `lengkapi_jkt_group_label`,
  `lengkapi_jkt_group_codes`; tambahkan ke `MANAGED_KEYS` agar tidak
  terhapus.

### Halaman Sync (`SyncKehadiran.vue`)

- Tombol **Lengkapi JKT** di toolbar (dekat tombol Sync), disabled bila
  `auth.isReadOnly`, buku kerja belum aktif, atau periode belum dipilih.
- Klik tombol:
  - bila config `lengkapi_jkt_group_codes` kosong → banner "Atur group
    Jakarta dulu di Pengaturan → Lengkapi JKT." dan jangan buka modal;
  - selain itu buka modal.
- Komponen baru `Components/LengkapiJktModal.vue`:
  - input **Dari Tanggal** dan **Sampai Tanggal**; default awal periode dan
    `min(akhir periode, hari ini)`; batas input mengikuti periode dan hari
    ini;
  - keterangan lingkup: buku aktif + semua karyawan group JKT;
  - tombol **Proses** (loading) dan **Batal**; error 422 tampil di modal.
- Setelah sukses: tutup modal, `fetchData(true)`, tampilkan banner hasil.
- Config group JKT dimuat bersamaan dengan `fetchDisplayConfig()` (atau saat
  modal dibuka) supaya tombol tahu apakah pointing sudah diatur.

## Pengujian

- Unit test `evaluateLengkapiJKT` (tanpa DB):
  - Minggu → tidak berubah;
  - holiday → tidak berubah;
  - leave approved → tidak berubah;
  - roster off (`M`/`L`/`IsDayoff`) → tidak berubah;
  - tanpa roster / tanpa jam shift / `00:00:00` → tidak berubah;
  - kedua jam kosong → dua sisi terisi dari jadwal;
  - hanya check-in kosong → check-out tidak berubah;
  - hanya check-out kosong → check-in tidak berubah;
  - kedua jam sudah ada → tidak berubah;
  - shift overnight → check-out `+1 hari`;
  - status `absent` → `hadir`, status `lembur` dipertahankan, review `cek`.
- Integration test (pola `manualsync_integration_test.go`, `HRIS_ATT_IT=1`):
  - handler hanya memproses karyawan group JKT dalam periode/buku itu;
  - baris Minggu/holiday/leave/terkunci tidak berubah;
  - config kosong → 422;
  - karyawan di luar group tidak tersentuh.
- Verifikasi: `go build ./...`, `go vet ./...`,
  `go test ./internal/modules/attendance/`, `npm run build`.

## Yang diserahkan ke builder

- Nama file helper dan susunan struct statistik.
- Cara batch update (per baris seperti `prepare/lengkapi`, atau dikelompokkan)
  — mulai per baris; optimasi menyusul bila perlu.
- Teks pesan/banner, judul modal, dan judul sub-tab.
- Apakah `LengkapiJktModal.vue` ditulis terpisah atau modal inline di halaman.
- Apakah tombol juga memuat ulang config group JKT setiap kali dibuka (agar
  perubahan pointing langsung terpakai tanpa reload).

## Keputusan yang sudah dikonfirmasi

1. **Mode rentang tanggal / per periode** (dikonfirmasi HR, 2026-12-01):
   tombol membuka modal dengan rentang tanggal; default awal periode sampai
   hari ini, dan memproses semua karyawan group Jakarta pada lingkup itu.
2. **Isi sisi yang kosong** (dikonfirmasi HR, 2026-12-01): bila hanya satu
   sisi kosong, hanya sisi itu diisi; bila kedua sisi kosong, keduanya diisi.
3. **Hanya hari kerja & Sabtu** (dikonfirmasi HR, 2026-12-01): Minggu dan
   holiday tidak diproses sama sekali; karyawan cuti/izin/sakit dilewati.
4. **Hanya memperbarui baris yang sudah ada** (dikonfirmasi HR, 2026-12-01):
   tidak membuat baris prepare baru.
5. **Status `hadir`, review `cek`** (dikonfirmasi HR, 2026-12-01): status
   `absent` menjadi `hadir`; status lain dipertahankan; review di-set `cek`
   agar HR memeriksa hasil isian jadwal.

## Keputusan builder

Diambil saat menulis desain; dicatat supaya bisa diperiksa.

1. **Izin `edit attendances`**, bukan `sync attendances`, karena aksi menulis
   `att_prepares` — sejalan dengan `prepare/lengkapi`.
2. **Pointing group JKT disimpan terpisah dari tab tampilan** (`display_tabs`),
   dengan key sendiri. Tab tampilan adalah penyaring visual; pointing JKT
   adalah target aksi tulis, jadi tidak boleh berubah saat HR berpindah tab.
3. **Config kosong = tolak aksi (422)**, bukan menebak group. Accidentally
   writing jam ke group yang salah lebih mahal daripada satu kali atur
   pointing.
4. **`end_date` di-clamp ke hari ini** dan `start_date` setelah hari ini
   ditolak, konsisten dengan `syncPeriod` yang tidak memproses masa depan.
5. **Kode cuti dicek ganda**: lewat `leave_request_days` approved dan lewat
   `status` baris (kode tipe cuti). Ini menutup baris lama yang status cutinya
   sudah tersimpan tetapi datanya tidak lagi cocok dengan query leave.
