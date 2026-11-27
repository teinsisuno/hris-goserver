# Deteksi Kehadiran — Varian Roster dan Perbandingan Varian

Tanggal: 2026-11-27

## 1. Maksud dan alasan

Deteksi kehadiran saat ini memakai **pola kerja** (`work_pattern` →
`sch_shifts`) sebagai petunjuk arah siang/malam. Petunjuk itu memutus
ambiguitas dua tap per hari, tetapi mengabaikan shift yang benar-benar
tercatat di roster pada tanggal tersebut.

Kita ingin **varian kedua** yang memakai `sch_employee_shift_rosters.shift_id`
pada tanggal itu sebagai petunjuk arah. Kedua varian dijalankan berdampingan,
lalu dibandingkan pada tab **Selisih Varian** untuk melihat sesi mana yang
berbeda dan menilai varian mana yang lebih dekat ke kenyataan.

Varian pola tetap menjadi varian utama; varian roster adalah pembanding.

## 2. Sasaran

- Run deteksi dapat dijalankan per varian: `pattern` (bawaan) dan `roster`.
- Kedua varian dapat berstatus `done` bersamaan untuk satu (work base,
  periode) tanpa saling menandai `superseded`.
- Tab **Selisih Varian** menampilkan hanya (karyawan, tanggal) yang hasil
  pasangan IN/OUT-nya berbeda antara dua run `done` terbaru, satu varian per
  mode.
- Perilaku varian pola tidak berubah bila tidak diminta.

## 3. Bukan sasaran

- Mengganti varian pola sebagai hasil utama.
- Menjalankan kedua varian otomatis dari satu tombol.
- Memakai roster sebagai bukti kehadiran: hint hanya arah, jam tetap dari scan.
- UI pengaturan bobot atau ambang.

## 4. Anti-sasaran

- Engine membaca `att_prepares` atau data HR lain.
- Satu varian menandai `superseded` hasil varian lain.
- Tab selisih mengubah/menyimpan hasil deteksi.
- Hari tanpa shift roster dipaksa menjadi siang atau malam.

## 5. Batasan

- Engine tetap tidak mengimpor modul attendance; hint per tanggal diberikan
  oleh `detect/store.go`.
- Hari dengan shift libur (`work_hour_start` dan `work_hour_end` = 00:00) tidak
  memberi hint.
- MySQL 8 (Laragon), Vue 3 + Tailwind yang sudah dipakai halaman Deteksi.
- Snapshot config run tetap menyimpan konfigurasi engine.

## 6. Pendekatan yang dipertimbangkan

1. **Modul/detector terpisah untuk roster** — menduplikasi pipeline dan tabel;
   perbandingan menjadi rumit. Ditolak.
2. **Engine sama + hint per tanggal + kolom `mode`** — satu pipeline, dua
   sumber hint, hasil dibedakan oleh mode. Dipilih.
3. **Dua tabel hasil terpisah** — migrasi dan query ganda tanpa manfaat.
   Ditolak.

## 7. Desain

### 7.1 Database

`att_detect_runs` mendapat kolom:

```sql
mode VARCHAR(20) NOT NULL DEFAULT 'pattern'
```

`EnsureSchema` menambah kolom bila belum ada (cek `information_schema`), karena
`CREATE TABLE IF NOT EXISTS` tidak mengubah tabel lama. Baris lama otomatis
menjadi `pattern`.

Semua query yang memilih run aktif/superseded dibatasi per mode:

- `ActiveRun(workBaseID, periodID, mode)`
- `MarkSuperseded(workBaseID, periodID, keepUUID, mode)`
- `LatestDoneOther(workBaseID, periodID, keepUUID, mode)`
- `ListRuns` mengembalikan `mode` pada setiap item.

### 7.2 Engine — hint per tanggal

`ShiftHint` mendapat peta tanggal:

```go
type ShiftHint struct {
    DayOnly   bool
    NightOnly bool
    Shifts    []ShiftWindow
    ByDate    map[string]ShiftHint // "2006-01-02" → hint hari itu
}
```

`GenerateCandidates` memilih hint berdasarkan tanggal IN pasangan:
`ByDate[tanggal]` bila ada, selain itu `ShiftHint{DayOnly, NightOnly}`.
Hanya `DayOnly`/`NightOnly` yang memengaruhi biaya
(`MisalignedShiftPenalty`), sama seperti sekarang.

**Profil histori memakai hint pola untuk kedua varian.** Bootstrap 90 hari
selalu menerima hint pola (`EmployeeShiftHints`), termasuk untuk varian roster.
Hint roster hanya masuk `ByDate` untuk tanggal di dalam periode yang diaudit
(`start..end`); tanggal buffer (`start-1`, `end+1`) dan tanggal tanpa baris
roster memakai hint pola sebagai cadangan. Dengan begitu kedua varian belajar
profil yang identik, dan isi tab selisih murni berasal dari hint per tanggal —
bukan dari perbedaan profil.

### 7.3 Store — hint roster

`EmployeeRosterShiftHints(empIDs, start, end) map[int64]engine.ShiftHint`:

- Baca `sch_employee_shift_rosters` per (employee, date) → `shift_id`.
- Join `sch_shifts` untuk `work_hour_start`, `work_hour_end`, `is_overnight`.
- Bila ada beberapa baris untuk satu (employee, date), ikuti aturan modul
  schedule: utamakan `shift_id` tidak null, lalu id terkecil.
- Lewati shift 00:00–00:00 (hari libur/off).
- Hasil: `ByDate[tanggal]` berisi satu `ShiftWindow` per tanggal kerja;
  `HintFromShifts` dipakai untuk hari itu. Field `DayOnly`/`NightOnly` global
  tetap kosong di sini — cadangan ke hint pola dilakukan saat penggabungan di
  `executeRun`.
- Tanggal tanpa roster/shift tidak masuk `ByDate`.

Varian pola tetap memakai `EmployeeShiftHints` yang sudah ada.

### 7.4 API run

`POST /api/v1/attendance/detect/runs` menerima `mode` (`pattern`|`roster`,
bawaan `pattern`); nilai lain → 422. `go executeRun(uuid)` mengambil hint
sesuai mode dan menempelkannya ke `EmployeeTaps` (histori dan periode).

### 7.5 API selisih varian

`GET /api/v1/attendance/detect/variant-diff?work_base_id=&pay_period_id=`

- Ambil run `done` terbaru per mode untuk scope.
- Bila salah satu belum ada → 200 dengan `missing: ["pattern"]` dsb.
- Bandingkan `input_watermark` kedua run; bila berbeda (atau salah satu
  kosong), sertakan `watermark_mismatch: true` agar selisih akibat koreksi data
  mentah tidak disalahartikan sebagai selisih varian. UI menampilkan peringatan
  di atas tabel.
- Bandingkan sesi per `(employee_id, work_date)` dan `seq`; sesi dianggap sama
  bila `in_time` dan `out_time` identik (datetime, bukan menit).
- Hanya selisih yang dikirim. Baris: `employee_id, employee_code, nip, name,
  work_date, pattern: [{seq,in,out,status}], roster: [...]`.
- Ringkasan: `employees_affected`, `cells_differ`.
- Paginasi per baris (karyawan, tanggal), `page`/`per_page` (maks 100).
- Permission `view attendance logs`.

### 7.6 UI halaman Deteksi

- Toolbar: dua tombol — **Jalankan Deteksi** (pola) dan **Jalankan Deteksi 2**
  (roster). Tombol kedua memanggil endpoint dengan `mode=roster`.
- Pemilih varian `Pola | Roster` di atas matriks; matriks memakai run `done`
  terbaru pada mode terpilih.
- Riwayat run menampilkan badge mode.
- Tombol view baru **Selisih Varian** (tab ketiga, di samping Selisih dengan
  HR), berisi tabel:

```
Karyawan        Tanggal      Pola            Roster          Keterangan
WAHYUDDIN       2026-09-29   08:09–20:56     08:09–20:40     OUT +16m
SUPRIYADI       2026-10-16   — (single)      20:08–05:00     hanya roster
```

- Bila salah satu varian belum dijalankan: pesan "Jalankan Deteksi 2 untuk
  membandingkan" dengan tombol pintasan.
- Bila `watermark_mismatch`: tampilkan peringatan "Data mentah berubah antara
  kedua run; selisih bisa berasal dari koreksi data."
- Tab **Selisih dengan HR** tetap memakai run **pola** terbaru (varian utama),
  tidak mengikuti pemilih varian.

## 8. Keputusan yang diambil perancang

- Dua tombol terpisah, bukan satu tombol yang menjalankan keduanya.
- Selisih dibandingkan pada jam IN/OUT saja; status/confidence tidak dihitung
  sebagai selisih agar tabel tetap fokus pada pasangan.
- Profil histori dibangun dengan hint pola untuk **kedua** varian; hint roster
  hanya berlaku pada tanggal di periode yang diaudit. Tanggal buffer dan tanggal
  tanpa roster memakai hint pola.
- Baris roster ganda diselesaikan seperti modul schedule: `shift_id` tidak null,
  lalu id terkecil; shift 00:00–00:00 dilewati.
- Diff membandingkan `input_watermark` dan mengembalikan peringatan bila beda.
- Tab Selisih dengan HR tetap terikat ke run pola terbaru.
- Satu run `done` per mode per scope; run lama pada mode yang sama menjadi
  `superseded`.

## 9. Yang diserahkan ke pelaksana

- Tata letak detail tabel selisih dan pemilih varian.
- Nama kelas/tailwind yang konsisten dengan halaman Deteksi.
- Bentuk pesan kosong/loading.
