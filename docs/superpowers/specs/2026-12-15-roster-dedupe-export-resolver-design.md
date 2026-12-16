# Desain — Perbaikan Roster (dedup + unique index), Export Excel Jadwal, dan Resolver Import Sabtu

Tanggal: 2026-12-15
Status: menunggu persetujuan

## 1. Maksud dan alasan

Tiga masalah yang saling terkait ditemukan saat menelusuri jadwal Sabtu 28 Nov 2026:

1. **Update shift manual di `/admin/schedule/roster` tidak terlihat.** Sejak commit
   `8334fbe` (5 Des 2026), `upsertRosterRow` memakai `ON DUPLICATE KEY UPDATE`
   yang bergantung pada unique index `(employee_id, date)`. Index itu tidak pernah
   terpasang (skrip M4 hanya menambahkannya bila tidak ada duplikat). Akibatnya
   setiap override membuat baris baru; pembaca (`pickRoster`) memilih baris dengan
   id terkecil — baris import lama — sehingga perubahan manual tidak pernah tampil.
2. **Shift Sabtu FLEX-SHIFT salah.** `resolveImportShift` pada hari Sabtu jatuh ke
   fallback "weekend shift pertama di work pattern" ketika kode sheet tidak cocok
   dengan weekend shift yang sudah ditandai. Saat import 1–2 Des, flag weekend
   master belum lengkap, sehingga semua Sabtu WP20 mendapat shift 94 (`ML 1830`).
3. **Tidak ada jalur koreksi jadwal lewat Excel.** Pemilik ingin mengekspor jadwal
   dalam format matriks seperti `data-sample/Jadwal September 2026.xlsx`, mengoreksi
   isinya, lalu meng-import ulang.

## 2. Sasaran

1. Deduplikasi baris `sch_employee_shift_rosters`: per `(employee_id, date)`
   pertahankan baris terbaru yang aktif (id terbesar), hapus sisanya; backup dulu.
2. Pasang unique index `sch_employee_shift_rosters_unique (employee_id, date)`.
3. Perkuat `upsertRosterRow` dan tambahkan peringatan saat startup bila unique index
   tidak ada.
4. Perbaiki `resolveImportShift`: buang fallback diam-diam ke weekend shift
   sembarang; urutan pencocokan deterministik; kode yang tidak ditemukan menjadi
   error seperti jalur yang sudah ada.
5. Endpoint export Excel + tombol **Export Excel** di halaman roster; format sama
   dengan file contoh; isi sel dari `roster.external_code`; dapat di-import ulang
   oleh importer yang ada.

## 3. Bukan sasaran

- Tidak mengubah generate roster, cuti, atau modul attendance (selain verifikasi
  fetch ulang setelah perbaikan).
- Tidak otomatis memperbaiki `shift_id` baris Sabtu yang sudah terlanjur; koreksi
  dilakukan lewat export → edit → import ulang atau override UI setelah index
  terpasang.
- Tidak mengubah template CSV yang sudah ada (`/roster/import/template`).

## 4. Keputusan yang sudah diambil

- **Dedup:** pertahankan baris terbaru (id terbesar) per key — hasil manual terakhir
  — bukan baris import lawas, supaya jadwal tidak dikembalikan ke `ML4`.
- **Export:** approach A — endpoint + tombol di halaman roster.
- **Resolver:** diperbaiki sekalian pada pekerjaan ini.
- **Sel cuti/izin di export:** tidak boleh berisi kode cuti. Isinya diambil dari
  `roster.external_code` hari terdekat sebelum/sesudahnya yang bukan `M`, bukan
  `L`, bukan cuti/izin, dan tidak kosong (rincian di §5.4).
- **Hari Minggu:** tetap `M` (dari `roster.external_code`).
- **Kode `L`:** hanya muncul dari `roster.external_code` yang memang `L`; tidak
  diambil dari hari tetangga.
- **Importer:** melewati sel yang baris lama nya `is_leave`/`is_permit` (cuti/izin
  tidak tertimpa saat import ulang).
- **Sel kosong:** importer tetap melewati sel kosong (baris lama tidak diubah);
  untuk libur/off dipakai kode `L`.
- **WP per karyawan:** satu kolom `WP` per baris (data 25 Okt–24 Des: tidak ada
  karyawan dengan >1 `work_pattern_id` dalam satu periode). Karyawan tanpa baris
  roster mendapat `WP` kosong.
- **`work_base_id` export:** mengikuti `getRoster` (opsional); UI mengirim tab work
  base aktif.

## 5. Desain

### 5.1 Dedup & unique index (skrip SQL sekali jalan)

File: `scripts/2026-12-15-roster-dedupe-unique.sql`.

1. **Backup** semua baris yang key-nya duplikat ke
   `sch_employee_shift_rosters_dup_backup_20261215` (struktur sama, `CREATE TABLE
   IF NOT EXISTS ... LIKE ...; INSERT IGNORE ... SELECT`).
2. **Dedup** dalam satu transaksi. Untuk setiap `(employee_id, date)` dengan >1
   baris, keep = baris dengan `deleted_at IS NULL` diprioritaskan, lalu `id`
   terbesar; kalau semua terhapus, `id` terbesar. Hapus permanen baris lain.
   - Hard delete dipakai karena soft-deleted tetap bentrok dengan unique index.
   - Sebelum DELETE, verifikasi tidak ada `att_manual_detect.roster_id` yang
     menunjuk baris yang dihapus (pemeriksaan awal: 0).
3. **Tambah unique index**
   `sch_employee_shift_rosters_unique (employee_id, date)` bila belum ada.
4. **Verifikasi**: query duplikat mengembalikan 0 baris; `SHOW INDEX` memuat unique
   key tersebut.

Index non-unique lama `sch_employee_shift_rosters_employee_id_date_index` dibiarkan
(opsional dihapus setelah verifikasi).

### 5.2 Upsert dan preflight

- `internal/modules/schedule/service.go` — `upsertRosterRow`: tambahkan
  `Columns: []clause.Column{{Name: "employee_id"}, {Name: "date"}}` pada
  `clause.OnConflict` untuk menyatakan target konflik secara eksplisit. (MySQL tetap
  memakai `ON DUPLICATE KEY UPDATE`; kolom hanya dokumentasi niat.)
- Preflight: fungsi pengecekan `information_schema.statistics` untuk unique index
  roster, dipanggil dari `cmd/hris/main.go` setelah seed konstanta. Bila tidak ada,
  tulis log peringatan yang jelas (tidak menghentikan startup).
- Test integrasi (gated env): upsert dua kali untuk employee+tanggal yang sama
  menghasilkan satu baris dengan nilai terbaru dan id yang sama; override lewat
  handler dua kali tidak menambah baris.

### 5.3 Resolver import (`resolveImportShift`)

Urutan pencocokan baru di `internal/modules/schedule/import.go`:

1. Bila Sabtu dan `sat_type != "full"`: shift `is_weekend=1` dengan
   `work_pattern_id = pattern` dan `external_code = kode`.
2. Shift (weekend atau bukan) dengan `work_pattern_id = pattern` dan
   `external_code = kode`.
3. Shift global (`work_pattern_id IS NULL`) dengan `external_code = kode`.
4. Shift dengan `code = kode` (jalur terakhir yang sudah ada).
5. Tidak ada yang cocok → `nil`; pemanggil sudah punya jalur error
   (`import.go:291-295`).

Fallback "weekend shift pertama di work pattern" dihapus. Semua query tetap
memfilter `deleted_at IS NULL`. Bila ada lebih dari satu kandidat pada langkah yang
sama, tetap `ORDER BY id LIMIT 1` (deterministik); kode keluarga yang punya beberapa
varian dalam satu work pattern dicatat sebagai isu data master, bukan fallback
diam-diam.

`external_code` pada roster tetap ditulis dari sel sheet seperti sekarang.

Test integrasi (gated): Sabtu dengan shift cocok weekend → shift itu; Sabtu dengan
shift cocok yang belum `is_weekend=1` dan ada weekend shift lain → tetap memilih
shift yang cocok; Sabtu tanpa kandidat → `nil`; hari biasa → shift cocok.

### 5.4 Export Excel jadwal

**Endpoint:** `GET /api/schedule/roster/export?year=&month=&work_base_id=`
dengan guard `RequireView("rosters")` (route baru di `module.go`).

**Pengambilan data** sama dengan `getRoster`: periode (`periodFor`), karyawan
(`periodEmployeeIDs` + `rosterEmployees`), baris roster (`loadRosterRows` +
`groupRosterPicks`). `employeeLite`/query ditambah kolom `nip` karena kolom `NIP`
di file harus berisi `employees.nip` (fallback `employee_code`) — nilainya yang
dikenali `domain.EmployeeByReference` saat import. (`nik` yang dipakai halaman
adalah NIK 16 digit, bukan NIP.)

**Format file** (mengikuti `data-sample/Jadwal September 2026.xlsx`):

- Sheet `Jadwal`.
- Baris 1: judul `strings.ToUpper(period.Name)` (mis. `DESEMBER 2026`), digabung
  A1 sampai kolom terakhir.
- Baris 2: `NIP`, `NAMA LENGKAP`, `WP`, lalu nomor tanggal periode berurutan
  (`25..31`, `1..24` untuk periode 25–24).
- Baris 3 dst: satu baris per karyawan roster (urut `no_urut`, `name`):
  - `NIP`: `nip` bila ada, else `employee_code`.
  - `NAMA LENGKAP`: nama karyawan.
  - `WP`: kode work pattern karyawan (pola terbaru non-null dari baris roster
    periode itu; bila tidak ada, kosong).
  - Sel tanggal, untuk baris roster hasil `pickRoster` (`deleted_at IS NULL`):
    - **bukan cuti/izin** (`is_leave=0` dan `is_permit=0`): tulis
      `external_code` apa adanya — `M` tetap `M`, `L` tetap `L`.
    - **cuti/izin** (`is_leave=1` atau `is_permit=1`): jangan tulis kode cuti.
      Cari hari terdekat sebelum/sesudahnya di periode yang sama yang barisnya
      **bukan cuti/izin**, `external_code`-nya tidak kosong, dan **bukan `M`
      dan bukan `L`**. Pakai `external_code` hari itu.
      - Urutan: jarak terdekat dulu (hari ke-1, ke-2, dst.); bila jarak sama,
        hari **sebelum** dipilih.
      - Tidak menyeberang batas periode.
      - Bila tidak ada kandidat sampai ujung periode, sel dikosongkan.
    - **tidak ada baris roster** untuk tanggal itu: sel kosong.
- Gaya minimal: header tebal, lebar kolom disesuaikan; import mengabaikan gaya.

**Respons:** `Content-Type`
`application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`,
`Content-Disposition: attachment; filename="Jadwal <Nama Periode>.xlsx"`.

**Frontend:** tombol **Export Excel** di action bar halaman roster (sebelah Import
Excel), memakai periode + tab work base aktif. Unduh blob dengan header
`Authorization` (pola yang sama dengan halaman Kontrak), nama file diambil dari
`Content-Disposition`.

**Guard importer (cuti/izin):** di `importRosterRows`, untuk sel yang tanggalnya
sudah punya baris roster dengan `is_leave=1` atau `is_permit=1`, sel dilewati
(tidak di-resolve, tidak ditulis). Dengan begitu import ulang file hasil export
tidak menimpa penanda cuti/izin, `leave_id`, atau kode cuti. Sel kosong tetap
dilewati seperti sekarang.

Catatan kompatibilitas import: importer membaca header di baris kedua, data mulai
baris ketiga, kolom tanggal dari angka header; `NAMA LENGKAP` diabaikan. Karena itu
file hasil export dapat langsung di-import ulang.

### 5.5 Alur koreksi yang dituju

1. Pasang dedup + unique index (5.1) dan resolver (5.3).
2. Export jadwal (5.4), koreksi sel yang salah di Excel.
3. Import ulang lewat modal Import Excel yang sudah ada (bulan/tahun sesuai).
4. Fetch ulang manual-sync untuk periode yang dikoreksi.

## 6. Verifikasi

- `go build ./...`, `go vet ./...`, `go test ./internal/modules/schedule/` dan
  `go test ./internal/modules/attendance/` (termasuk test integrasi gated yang
  disetujui).
- DB: query duplikat 0; unique index ada.
- Fungsional: override shift di UI meng-update baris yang sama (id tetap), reload
  menampilkan shift baru; fetch manual-sync mengikuti.
- Export: buka file, cocokkan header dan isi `external_code`; baris cuti/izin
  terisi kode hari tetangga non-`M`/non-`L` (atau kosong bila tidak ada kandidat);
  Minggu tetap `M`; `L` hanya dari roster yang `L`.
- Import ulang: sel cuti/izin yang barisnya `is_leave`/`is_permit` dilewati
  (penanda cuti, `leave_id`, kode cuti tetap); file tidak menghasilkan duplikat
  dan me-resolve shift sesuai kode (mis. `P1` → shift weekend `P1`).

## 7. Yang diserahkan ke pelaksana

- Gaya visual Excel (minimal: header tebal, kolom cukup lebar).
- Preflight berupa peringatan log, bukan startup gagal.
- Urutan karyawan mengikuti `no_urut`, `name` seperti `rosterEmployees`.
