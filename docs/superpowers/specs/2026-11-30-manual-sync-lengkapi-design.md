# Desain: Proses Lengkapi di Halaman Manual Sync

Tanggal: 2026-11-30
Status: menunggu persetujuan

## Maksud

Halaman **Manual Sync** (`/admin/attendance/manual-sync`) menghasilkan baris
`att_manual_detect` berstatus `draft` (check_in & check_out terdeteksi) atau
`perhatian` (salah satu/both tidak ada). HR masih harus membuka dan menyimpan
baris satu per satu agar statusnya menjadi `lengkap`.

Fitur ini menambah tombol **Lengkapi** yang memproses sekelompok baris di
server sekaligus:

1. Baris yang sudah punya `check_in` **dan** `check_out` → `lengkap`.
2. Selain pola `SHIFT`, hari dengan `external_code` `M` (Minggu) atau `L`
   (libur) dan **tanpa scan** → `lengkap`.
3. Pola `SHIFT`, hari `external_code` `L` dan **tanpa scan** → `lengkap`.
4. Bila checkbox **Lengkapi Absen** dicentang, sisi jam yang kosong diisi dari
   jadwal shift:
   - hanya `check_in` → `check_out` = `roster->shift->work_hour_end`;
   - hanya `check_out` → `check_in` = `roster->shift->work_hour_start`.

Baris yang sudah `lengkap` tidak disentuh. Proses bersifat idempoten: menjalankan
ulang hanya memproses baris yang belum `lengkap`.

## Tujuan

- Satu tombol **Lengkapi** di toolbar Manual Sync, membuka modal pemilihan
  karyawan.
- Cakupan karyawan di modal mengikuti **tab tampilan yang sedang aktif**
  (tab buatan HR dari Pengaturan → Group). Bila belum ada tab / belum Fetch,
  modal menampilkan semua karyawan periode di buku aktif.
- Di modal: pencarian karyawan, daftar centang, tombol **Pilih semua**
  (untuk baris yang sedang tampil), checkbox **Lengkapi Absen**, dan tombol
  **Proses Lengkapi**. Bisa memilih semua atau satu/beberapa karyawan.
- Aturan status dan pengisian jam dihitung di server, memakai data roster &
  shift yang sudah dimuat modul attendance.
- Setelah proses, tabel dimuat ulang (bila sudah pernah dimuat) dan hasilnya
  ditampilkan sebagai banner.

## Non-tujuan

- Tidak mengubah arti `fetch`, `save`, atau `push-prepare`.
- Tidak menambah tabel/kolom database.
- Tidak mengubah status selain `draft`/`perhatian` → `lengkap` untuk baris yang
  memenuhi kriteria.
- Tidak memproses baris di luar karyawan, rentang tanggal, dan buku kerja yang
  dipilih.
- Tidak membuat scan/jam untuk hari kerja biasa yang sama sekali tidak punya
  scan.
- Tidak menyentuh `att_prepares` (itu tugas Push Prepare).

## Anti-tujuan

- Menandai `lengkap` pada hari kerja yang tidak punya bukti kehadiran.
- Mengisi jam dari jadwal pada hari kerja yang dua-duanya kosong (tidak ada
  jangkar untuk memutuskan sisi mana yang diisi).
- Mengubah baris milik tab/karyawan lain secara diam-diam.
- Menjalankan proses massal tanpa konfirmasi bila ada koreksi jam yang belum
  disimpan di tabel.

## Kendala & konteks yang sudah ada

- `att_manual_detect` punya unique key `(employee_id, date)`; satu baris per
  karyawan per tanggal.
- Fetch menghasilkan `draft` bila check_in & check_out ada, `perhatian` bila
  salah satu kosong. Save menghasilkan `lengkap` bila keduanya ada.
- `att_manual_detect` menyimpan `roster_id`, `shift_id`, `work_pattern_type`,
  `time_scan_result`, dan jam. Kode `external_code` hari libur sering hanya ada
  di `sch_employee_shift_rosters.external_code`, bukan di `sch_shifts`, karena
  roster hari libur biasanya tidak punya `shift_id`.
- `rosterRow.external()` sudah membaca `roster.external_code` lalu fallback ke
  `shift.external_code`; ini yang dipakai modul audit dan dipakai juga di sini.
- Jam kerja shift tersedia di `rosterRow.workStart()` / `workEnd()` dan flag
  `IsOvernight`.
- Validasi keanggotaan periode/buku kerja sudah ada di `manualSyncFetch`
  (`employeeIDsInPeriodMembership`), begitu pula format error 422-nya.
- Izin yang dipakai aksi tulis Manual Sync adalah `sync attendances`.

## Pendekatan

- **A. Endpoint bulk di server (dipilih).** `POST
  /api/v1/attendance/manual-sync/lengkapi` menerima periode, buku kerja,
  rentang tanggal, daftar karyawan, dan flag `lengkapi_absen`. Server memuat
  roster + baris detect, mengevaluasi, lalu menulis update. Modal hanya
  mengirim pilihan. Konsisten dengan `fetch`/`push-prepare` yang sudah sinkron,
  dan aturannya dapat diuji di Go.
- **B. Hitung di browser lalu `/save` per baris.** Ditolak: aturan pindah ke
  frontend, N request, rawan timeout, dan `/save` menerima log id/jam manual,
  bukan perintah "jadikan lengkap".
- **C. Job async ala Audit.** Ditunda: `fetch` saja sudah memproses rentang
  penuh secara sinkron. Bila volume terbukti tidak tertangani, proses bisa
  dipindah ke job tanpa mengubah kontrak endpoint.

## Kontrak API

`POST /api/v1/attendance/manual-sync/lengkapi`
Izin: `sync attendances`.

Request:

```json
{
  "period_id": 12,
  "work_base_id": 3,
  "start_date": "2026-11-01",
  "end_date": "2026-11-30",
  "employee_ids": [101, 102],
  "lengkapi_absen": true
}
```

Validasi mengikuti `manualSyncFetch`: `period_id`, `work_base_id`,
`start_date`, `end_date` (di dalam periode), dan `employee_ids` wajib;
karyawan harus anggota Karyawan Periode di buku itu (422 dengan nama-nama
pelanggar).

Respons:

```json
{
  "success": true,
  "message": "18 record dilengkapi, 4 absen diisi, 2 dilewati.",
  "stats": { "lengkap": 18, "diisi": 4, "dilewati": 2, "gagal": 0 }
}
```

- `lengkap`: jumlah baris yang berubah menjadi `lengkap`.
- `diisi`: jumlah baris yang check_in/check_out-nya diisi dari jadwal
  (termasuk yang sekaligus menjadi `lengkap`).
- `dilewati`: baris yang tidak memenuhi kriteria.
- `gagal`: update DB gagal.

## Aturan evaluasi (fungsi murni)

Evaluasi dilakukan per baris `att_manual_detect` dengan `status <> 'lengkap'`.

Input: `date`, `pattern` (dari `work_pattern_type`, fallback roster), `external`
(dari `rosterRow.external()`; fallback lookup shift bila roster tidak ada),
`check_in`, `check_out`, `hasRawScans`, `roster`, `fillAbsen`.

`hasRawScans` = `time_scan_result` memuat minimal satu entri pada `raw_logs`,
`window_logs`, atau `all_logs` (baris lama hanya punya `all_logs`).

Urutan:

1. `check_in != nil && check_out != nil` → status `lengkap`.
2. Keduanya `nil` **dan** `!hasRawScans`:
   - `pattern != "SHIFT"` dan `external` ∈ {`M`, `L`} → `lengkap`.
   - `pattern == "SHIFT"` dan `external == "L"` → `lengkap`.
   - selain itu → tidak berubah.
   Bila ada raw scan, baris tetap `perhatian` agar bukti scan tidak tersembunyi.
3. Tepat satu sisi ada **dan** `fillAbsen`:
   - hanya `check_in`, roster punya `workEnd`:
     `out = date + workEnd`; bila shift overnight (`IsOvernight` atau
     `workEnd <= workStart`) → `+1 hari`. Isi `check_out` hanya bila `out`
     setelah `check_in`; lalu status `lengkap`.
   - hanya `check_out`, roster punya `workStart`:
     `in = date + workStart`. Isi `check_in` hanya bila `in` sebelum
     `check_out`; lalu status `lengkap`.
   - Bila jam jadwal tidak ada atau hasilnya tidak masuk akal → tidak berubah
     (tetap `perhatian`).
4. Selain itu → tidak berubah.

Catatan: `SHIFT` yang dimaksud adalah nilai `work_pattern_type` persis
`"SHIFT"`. `LONGSHIFT` **tidak** ikut diperlakukan sebagai `SHIFT`; ia dan pola
lain masuk kelompok "selain SHIFT" (Minggu `M` dan libur `L` tanpa scan →
`lengkap`).

Pencocokan `M`/`L` bersifat **persis** pada `external_code`. Kode turunan
seperti `ML`/`ML3`, nilai kosong, dan flag `is_sun`/`is_holiday`/`is_dayoff`
**tidak** dianggap `M`/`L`. Bila data produksi ternyata memakai kode turunan,
aturan ini perlu ditinjau ulang.

`time_scan_result` tidak diubah. Tampilan sudah menurunkan "jam manual" dari
`check_in`/`check_out` yang tidak cocok dengan log mana pun, sehingga hasil
pengisian tampil sebagai jam manual.

## Perubahan backend

File: `internal/modules/attendance/manualsync.go` (atau file baru
`manualsync_lengkapi.go` bila lebih rapi).

- `evaluateManualLengkapi(...)` — fungsi murni, tanpa DB, untuk aturan di atas.
- `lengkapiManualSync(start, end string, employeeIDs []int64, fillAbsen bool, uid int64) map[string]int`:
  1. `rostersInRange` → `collapseRostersByEmployeeDate` → map `employee|date`.
  2. Muat baris `att_manual_detect` untuk `employee_id IN ?` dan rentang
     tanggal, `status <> 'lengkap'`.
  3. Untuk tiap baris: ambil roster, evaluasi, lalu `updateManualDetect` dengan
     `check_in`/`check_out` (bila diisi), `status`, `updated_by`, dan
     `updated_at = NOW()`.
  4. Kumpulkan statistik.
- `manualSyncLengkapi` — handler HTTP: decode, validasi (pola sama dengan
  `manualSyncFetch`), panggil `lengkapiManualSync`, balas JSON.
- `internal/modules/attendance/module.go` — daftarkan route:
  `r.With(auth.RequirePermission("sync attendances")).Post("/api/v1/attendance/manual-sync/lengkapi", h.manualSyncLengkapi)`.
- `manualSyncEmployees` — tambah filter opsional `group_codes[]` (klausa
  `EXISTS` yang sama dengan `returnManualRecords`) agar modal hanya memuat
  karyawan tab aktif.

## Perubahan frontend

File baru: `web/src/Pages/Admin/Attendance/Components/LengkapiModal.vue`.

Props: `show`, `periodId`, `startDate`, `endDate`, `workBaseId`, `groupCodes`
(array kode tab tampilan aktif). Emits: `close`, `processed`.

Isi modal:
- Pencarian karyawan (server-side, debounce ±300 ms) memakai
  `GET /manual-sync/employees` dengan `group_codes[]`.
- Daftar centang nama + NIP + jumlah hari roster. Default **tidak ada** yang
  terpilih.
- Tombol **Pilih semua** / **Lepas semua** untuk baris yang sedang tampil.
- Checkbox **Lengkapi Absen**.
- Footer: **Batal** dan **Proses Lengkapi** (disabled bila tidak ada pilihan
  atau sedang memproses). Error 422 tampil di dalam modal.

`ManualSync.vue`:
- Tombol **Lengkapi** di toolbar (dekat Fetch Data), disabled bila
  `!selectedPeriod || !activeWorkBaseId || !canSync` atau tanggal belum lengkap.
- Sebelum membuka modal: `confirmDiscardUnsaved('Lengkapi')` bila ada koreksi
  jam yang belum disimpan.
- Kirim `activeViewTab?.codes || []` sebagai `groupCodes` **hanya** bila tab
  tampilan sedang tampil (`hasLoaded && viewTabItems.length > 0`); selain itu
  kirim array kosong.
- Saat `processed`: tutup modal, muat ulang halaman saat ini bila
  `hasLoaded` (pola `onFetchProcessed`), lalu tampilkan banner.

## Pengujian

- Unit test `evaluateManualLengkapi` (tanpa DB):
  - keduanya ada → `lengkap`;
  - non-SHIFT `M` / `L` tanpa scan → `lengkap`;
  - non-SHIFT `ML` / `ML3` (kode turunan) → tidak berubah;
  - non-SHIFT hari kerja tanpa scan → tidak berubah;
  - SHIFT `L` tanpa scan → `lengkap`;
  - SHIFT `M` tanpa scan → tidak berubah;
  - M/L tanpa jam tetapi `hasRawScans` → tidak berubah;
  - hanya check_in + fill → check_out dari `workEnd`, overnight `+1 hari`;
  - hanya check_out + fill → check_in dari `workStart`;
  - tepat satu sisi tanpa fill → tidak berubah;
  - jam jadwal `00:00:00` / tidak ada / hasil tidak masuk akal → tidak
    berubah;
  - baris `lengkap` tidak diproses (di tingkat query).
- Integration test (pola `manualsync_integration_test.go`, `HRIS_ATT_IT=1`):
  - handler menulis status/jam yang benar untuk sekelompok karyawan;
  - isian dari jadwal menulis `manual_in`/`manual_out`, lalu
    `fetchManualSync(overwrite=true)` mempertahankannya (tidak kembali
    `perhatian`);
  - filter `group_codes[]` pada `manualSyncEmployees`;
  - karyawan di luar anggota periode → 422.
- Verifikasi: `go build ./...`, `go vet ./...`,
  `go test ./internal/modules/attendance/`, `npm run build`.

## Yang diserahkan ke builder

- Pemilihan nama file helper dan susunan struct statistik.
- Cara batch update (per baris seperti `fetch`, atau dikelompokkan) — mulai
  dari per baris; optimasi menyusul bila perlu.
- Teks pesan/banner dan judul modal.
- Apakah `LengkapiModal.vue` memakai ulang sebagian markup
  `FetchEmployeesModal.vue` atau ditulis terpisah.
- Penanganan baris yang rosternya sudah terhapus (fallback lookup shift).

## Keputusan yang sudah dikonfirmasi

1. **`LONGSHIFT` bukan `SHIFT`** (dikonfirmasi HR, 2026-11-30): hanya
   `work_pattern_type` persis `"SHIFT"` yang memakai aturan shift. `LONGSHIFT`,
   `FLEX-SHIFT`, `FIXED`, dan pola lain mengikuti aturan "selain SHIFT".
2. **`M`/`L` dicocokkan persis** (dikonfirmasi HR, 2026-11-30): tidak memakai
   `shiftFamily()`, tidak memakai flag hari.
3. **"Tidak ada scan" berarti tidak ada log mentah** (dikonfirmasi HR,
   2026-11-30): baris M/L yang punya raw scan tetapi jamnya tidak terdeteksi
   tetap `perhatian`.

## Keputusan builder

Diambil dari hasil review dokumen; dicatat di sini supaya bisa diperiksa.

1. **Isian jam bertahan saat Fetch ulang "Timpa".** Saat mengisi sisi yang
   kosong, tulis juga `manual_in`/`manual_out` (`"HH:MM"`) di
   `time_scan_result`. Jalur `fetchManualSync(overwrite=true)` sudah
   mempertahankan nilai bertanda manual, sehingga isian tidak hilang saat
   HR menjalankan Fetch ulang.
2. **`00:00:00` dianggap kosong saat mengisi.** Mengikuti konvensi
   `audit-bulk-lengkapi`: bila `work_hour_start`/`work_hour_end` bernilai
   `00:00:00`, sisi itu tidak diisi. Konsekuensinya shift yang benar-benar
   berakhir tepat tengah malam tidak akan diisi otomatis; HR mengisinya
   manual.
3. **`groupCodes` hanya dikirim bila tab tampilan benar-benar tampil**
   (`hasLoaded && viewTabItems.length > 0`). Sebelum Fetch, `activeViewTab`
   sudah terisi dari konfigurasi, tetapi pita tab belum terlihat; pada kondisi
   itu modal menampilkan semua karyawan periode.
