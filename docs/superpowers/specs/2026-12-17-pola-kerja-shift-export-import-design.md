# Desain: Export & Import Pola Kerja dan Shift (Modul Schedule)

**Tanggal:** 17 Desember 2026
**Modul:** Schedule (`internal/modules/schedule`, halaman Pola Kerja & Shift Kerja)
**Status:** desain — menunggu persetujuan user sebelum disusun rencana implementasi.

## 1. Intent dan Tujuan

Menambahkan **Export** dan **Import** untuk dua master modul Schedule:

1. **Pola Kerja** (`sch_work_patterns` + `sch_work_pattern_details`) — halaman `/admin/schedule/work-patterns`.
2. **Shift** (`sch_shifts`) — halaman `/admin/schedule/shifts`.

Tujuan utama:

- Hasil export bisa diimpor kembali **tanpa ada detail yang tertinggal** (round-trip): semua field master, seluruh grup & hari detail siklus pola kerja, dan seluruh field shift termasuk `metadata` (warna, slot spesial, jam spesial) ikut terbawa.
- Format berkas **rapi seperti laporan** (judul, subjudul, header tebal berwarna, border, lebar kolom, freeze header, autofilter).
- Pola kerja & UX mengikuti fitur export/import Group Karyawan yang sudah ada: tombol Export (unduh `.xlsx`) dan Import (modal unggah → pratinjau → simpan).

### Keputusan yang sudah diambil

- **Dua berkas terpisah per halaman** (bukan satu workbook gabungan). Referensi antar-master dikunci memakai **kode** (KODE POLA / KODE SHIFT), bukan ID database.
- Konsekuensi yang disetujui: bila impor ke instance kosong, referensi yang belum ada akan ditolak dengan pesan jelas. Untuk transfer lintas instance, pola kerja dan shift harus sudah ada di target sebelum baris yang merujuknya diimpor (atau impor bertahap: pola master tanpa detail → shift → pola lengkap dengan detail).

## 2. Non-goals / Anti-goals

- Tidak mengubah/menambah field database, tidak ada migrasi.
- Tidak menyentuh export/import roster (`/roster/export`, `/roster/import`) yang sudah ada.
- Tidak mengekspor audit/sync (`id`, `uuid`, `created_by`, `updated_by`, `synced_at`, `created_at`, `updated_at`, `deleted_at`).
- Tidak membuat master tipe pola kerja (`sch_work_pattern_types`) baru dari impor, dan **tidak menolak** kode tipe lama yang sudah tidak terdaftar: nilainya dipertahankan apa adanya (dengan catatan pada pratinjau) agar data lama bisa round-trip.
- Tidak mengubah perilaku hapus/guard shift & pola kerja yang ada.
- Tidak menambah dukungan CSV/XLS untuk fitur ini; format berkas **hanya `.xlsx`** (template & export sama-sama `.xlsx`). Ini menjaga struktur multi-sheet dan mencegah detail hilang.

## 3. Endpoint Baru

Prefix route mengikuti modul Schedule: `/api/schedule/...` (`internal/modules/schedule/module.go`).

### Pola Kerja

| Method | Path | Permission | Handler |
|---|---|---|---|
| GET | `/api/schedule/work-patterns/export` | `RequireView("work_patterns")` | `exportWorkPatterns` |
| GET | `/api/schedule/work-patterns/import/template` | `RequireView("work_patterns")` | `workPatternImportTemplate` |
| POST | `/api/schedule/work-patterns/import/preview` | `RequireCreate("work_patterns")` | `workPatternImportPreview` |
| POST | `/api/schedule/work-patterns/import` | `RequireCreate("work_patterns")` | `workPatternImportStore` |

### Shift

| Method | Path | Permission | Handler |
|---|---|---|---|
| GET | `/api/schedule/shifts/export` | `RequireView("shifts")` | `exportShifts` |
| GET | `/api/schedule/shifts/import/template` | `RequireView("shifts")` | `shiftImportTemplate` |
| POST | `/api/schedule/shifts/import/preview` | `RequireCreate("shifts")` | `shiftImportPreview` |
| POST | `/api/schedule/shifts/import` | `RequireCreate("shifts")` | `shiftImportStore` |

Catatan:
- `RequireManagementReadOnly` dari grup route tetap berlaku (management hanya bisa baca/export).
- Prestige permission mengikuti Group Karyawan (export/template = view, preview/save = create). Route statis didaftarkan sebelum route ber-param `{id}`.
- `module_route_test.go` diperbarui: 8 route baru ditambahkan ke daftar `want` (jumlah total 38).

## 4. Format Berkas Export (`.xlsx`, rapi seperti laporan)

### 4.1 Gaya laporan (berlaku untuk semua sheet)

- Baris 1: **judul laporan** huruf besar, bold 14, digabung (merge) sepanjang kolom sheet, rata tengah.
- Baris 2: subjudul miring abu-abu — tanggal & jam ekspor (format Indonesia, mis. `17 Desember 2026 18:30`) dan jumlah data. Untuk template: petunjuk singkat.
- Baris 3: kosong (pemisah).
- Baris 4: **header kolom** — bold putih, latar biru tua (`#1F4E78`), border tipis, rata tengah/vertikal tengah.
- Baris 5 dst: data — border tipis, angka rata kanan, teks rata kiri, lebar kolom disesuaikan per kolom (dibatasi min/maks), freeze pane di bawah header (`YSplit = 4`), autofilter pada rentang header–baris terakhir.
- Data diurutkan stabil: Pola Kerja & Shift berdasarkan `id`; Detail Siklus berdasarkan pola (`id`), urutan kemunculan grup siklus, lalu `day_number`.
- Kode ditulis sebagai teks agar tidak berubah oleh Excel.
- Baris header pada file hasil export/template/modifikasi user **ditemukan dengan memindai beberapa baris awal** (mencocokkan nama kolom ternormalisasi), jadi judul laporan tidak mengganggu impor.

### 4.2 Berkas Pola Kerja

Nama file: `pola-kerja-YYYYMMDD-HHMMSS.xlsx`; template: `template-import-pola-kerja.xlsx`.
Dua sheet:

**Sheet `Pola Kerja`** (satu baris per pola):

| Kolom | Sumber | Nilai export |
|---|---|---|
| KODE POLA | `code` | teks |
| NAMA POLA | `name` | teks |
| TIPE KARYAWAN | `employee_type` | kode tipe (mis. `SHIFT`) |
| HARI KERJA/MINGGU | `work_day` | angka 1–7 |
| TIPE SABTU | `sat_type` | label: `Libur` / `Setengah Hari` / `Kerja Penuh` |
| TANGGAL CUT-OFF | `cut_off_date` | angka 1–31 |
| JAM KERJA/HARI | `work_day_hours` | angka |
| JAM 1/2 HARI | `half_day_hours` | angka |
| ISTIRAHAT KERJA | `wd_rest_hours` | angka |
| ISTIRAHAT 1/2 HARI | `hd_rest_hours` | angka |
| LEMBUR MINGGU | `sun_overtime` | `Ya` / `Tidak` |
| SETENGAH HARI SEMUA | `is_half_day_all` | `Ya` / `Tidak` |
| STATUS | `is_active` | `Aktif` / `Nonaktif` |
| DESKRIPSI | `description` | teks (kosong bila null) |

**Sheet `Detail Siklus`** (satu baris per hari siklus):

| Kolom | Sumber | Nilai export |
|---|---|---|
| KODE POLA | `work_pattern_code` | teks |
| NAMA POLA | `work_pattern_name` | teks (info; diabaikan saat impor) |
| NAMA SIKLUS | `detail.name` | teks |
| HARI KE | `day_number` | angka |
| NAMA HARI | `date_label` | teks (mis. `Senin`) |
| TIPE HARI | `day_type` | label: `Kerja` / `½ Hari` / `Libur` / `Minggu` |
| KODE SHIFT | `shift.code` hasil join `shift_id` | teks (kosong bila `shift_id` null) |
| NAMA SHIFT | `shift.name` hasil join | teks (info; diabaikan saat impor) |

`cycle_day` tidak diekspor sebagai kolom; nilainya selalu jumlah hari dalam grup siklus (`len(inputs)`), jadi dihitung ulang saat impor sama seperti `storeWorkPatternDetails`. `is_workday` dan `is_half_day` juga diturunkan dari `day_type`. `is_sun`/`day_off` tetap bisa punya `shift_id` bila ada di data lama — export mengeluarkan KODE SHIFT-nya dan impor akan mempertahankannya.

### 4.3 Berkas Shift

Nama file: `shift-YYYYMMDD-HHMMSS.xlsx`; template: `template-import-shift.xlsx`.
Satu sheet `Shift` (satu baris per shift):

| Kolom | Sumber | Nilai export |
|---|---|---|
| KODE SHIFT | `code` | teks |
| NAMA SHIFT | `name` | teks |
| KODE POLA | `work_pattern.code` hasil join `work_pattern_id` | teks (kosong bila null) |
| KODE EKSTERNAL | `external_code` | teks |
| JAM MULAI | `work_hour_start` | `HH:MM:SS` |
| JAM SELESAI | `work_hour_end` | `HH:MM:SS` |
| OPSI CHECK-IN | `shift_checkin_options` | teks |
| CHECK-IN MULAI | `check_in_start` | `HH:MM:SS` / kosong |
| CHECK-IN SELESAI | `check_in_end` | `HH:MM:SS` / kosong |
| CHECK-OUT MULAI | `check_out_start` | `HH:MM:SS` / kosong |
| CHECK-OUT SELESAI | `check_out_end` | `HH:MM:SS` / kosong |
| LEWAT TENGAH MALAM | `is_overnight` | `Ya` / `Tidak` |
| CHECK-OUT OVERNIGHT MULAI | `check_out_overnight_start` | `HH:MM:SS` / kosong |
| CHECK-OUT OVERNIGHT SELESAI | `check_out_overnight_end` | `HH:MM:SS` / kosong |
| TOLERANSI (MENIT) | `tolerance_minutes` | angka |
| MIN JAM KERJA | `min_work_hours` | angka / kosong |
| BISA LEMBUR | `has_overtime` | `Ya` / `Tidak` |
| PUNYA MODIFIER | `has_modifier` | `Ya` / `Tidak` |
| SHIFT SABTU | `is_weekend` | `Ya` / `Tidak` |
| SHIFT LIBUR | `is_dayoff` | `Ya` / `Tidak` |
| STATUS | `is_active` | `Aktif` / `Nonaktif` |
| WARNA | `metadata.color` | teks (mis. `#3b82f6`) / kosong |
| SLOT SPESIAL | `metadata.is_special` | `Ya` / `Tidak` |
| JAM SPESIAL MULAI | `metadata.special_hour_start` | `HH:MM:SS` / kosong |
| JAM SPESIAL SELESAI | `metadata.special_hour_end` | `HH:MM:SS` / kosong |

Rekonstruksi `metadata` saat impor mengikuti bentuk yang ditulis form Shift:
- `color` bila WARNA diisi; bila WARNA kosong key `color` dihapus;
- bila PUNYA MODIFIER = Ya: set `work_hour_start`, `work_hour_end` (nilai jam kerja), `is_special`, `special_hour_start`, `special_hour_end`;
- key `is_special`/`special_hour_start`/`special_hour_end` juga disimpan bila PUNYA MODIFIER = Tidak tetapi SLOT SPESIAL = Ya atau jam spesial terisi (data lama) — agar tidak hilang;
- bila PUNYA MODIFIER = Tidak, key `work_hour_start`/`work_hour_end` di metadata dihapus (nilainya turunan jam kerja shift, hanya dipakai saat modifier aktif);
- **saat update shift yang sudah ada**: mulai dari metadata lama, hapus semua key yang dikelola (`color`, `work_hour_start`, `work_hour_end`, `is_special`, `special_hour_start`, `special_hour_end`), lalu isi ulang sesuai aturan di atas; key lain yang tidak dikenal dipertahankan sehingga metadata legacy tidak hilang. Bila hasil akhir kosong (tidak ada key) → `metadata = NULL`. Untuk shift baru, mulai dari map kosong dengan aturan yang sama.
- Hasil impor stabil untuk round-trip berikutnya: nilai yang diekspor dari hasil impor kembali menghasilkan metadata yang sama.

## 5. Perilaku Import

### 5.1 Alur dua fase (mengikuti Group Karyawan)

1. **Preview** — `POST .../import/preview` (multipart `file`), maks. 10 MB, hanya `.xlsx`. Server menyimpan berkas sementara di `os.TempDir()` (folder `hris-schedule-imports`), menganalisis semua baris, mengembalikan token + ringkasan + baris pratinjau. Token terikat user, kedaluwarsa 60 menit, disimpan di map memori (mutex) dan dilindungi SHA1 berkas.
2. **Simpan** — `POST .../import` JSON `{ "token": "..." }`. Server membaca ulang berkas token, menganalisis ulang terhadap data DB terkini, lalu menulis baris `siap` dalam **satu transaksi**. Baris `gagal` tidak ditulis dan dilaporkan di `failed`. Token & berkas sementara dihapus setelah sukses.

Header dicari di 20 baris pertama tiap sheet dengan mencocokkan judul kolom ternormalisasi (huruf kecil, hanya alfanumerik). **Semua kolom pada tabel format wajib ada di header** (kolom tambahan diabaikan); bila ada yang kurang → error 422 berisi daftar kolom wajib.
- Berkas Pola Kerja wajib punya kedua sheet (`Pola Kerja` dan `Detail Siklus`, nama dicocokkan ternormalisasi). Sheet yang ada **wajib punya baris header lengkap**; sheet `Detail Siklus` yang hanya berisi header (0 baris data) valid dan berarti detail pola tidak diubah. Sheet yang benar-benar kosong tanpa header, atau sheet yang hilang, → 422 "Sheet ... tidak memiliki baris header; gunakan template terbaru."
- Sheet `Pola Kerja`/`Shift` dengan header lengkap tetapi 0 baris data valid → pratinjau 0 baris (tombol Import nonaktif).
- Untuk tipe data Excel: tanggal/jam yang diubah Excel menjadi serial/format waktu tetap dikenali pada §5.2.

### 5.1a Data lama & round-trip (nullable)

Skema database mengizinkan nilai NULL pada `sch_work_patterns.employee_type`, `sch_work_patterns.cut_off_date`, `sch_work_patterns.description`, `sch_work_pattern_details.name`, `sch_work_pattern_details.date_label`, `sch_work_pattern_details.shift_id`, `sch_shifts.work_hour_start`, `sch_shifts.work_hour_end`, `sch_shifts.min_work_hours`, `sch_shifts.metadata` dan semua kolom opsional shift. Aturan impor:

- Sel kosong untuk kolom nullable di atas → disimpan **NULL** (bukan error), sehingga baris lama hasil export tetap bisa diimpor kembali.
- Sel kosong untuk kolom NOT NULL ber-default mengikuti default database: pola `work_day=5`, `sat_type=off`, `sun_overtime=false`, `is_half_day_all=false`, `work_day_hours=8`, `half_day_hours=4`, `wd_rest_hours=1`, `hd_rest_hours=0`, `is_active=true`; detail `day_type=work_day`; shift `tolerance_minutes=0`, semua flag boolean `false` kecuali `is_active=true`, dan `name` shift tetap wajib.
- Kode yang hanya beda huruf besar/kecil atau spasi tepi dianggap duplikat di dalam berkas (normalisasi trim + case-insensitive). Pencocokan ke data DB memakai query `WHERE code = ? AND deleted_at IS NULL` (semantis kolasi DB `utf8mb4_unicode_ci`). Saat memperbarui baris yang cocok, kolom `code` yang tersimpan **tidak diubah** (kode adalah kunci; ganti kode di berkas = buat baris baru).
- `employee_type` non-kosong disimpan apa adanya meskipun tidak terdaftar di `sch_work_pattern_types` (pratinjau memberi catatan non-blocking "Tipe karyawan X belum terdaftar").

### 5.2 Normalisasi input yang diterima

- **Boolean**: `Ya`/`Tidak`, `Aktif`/`Nonaktif`, `true`/`false`, `1`/`0`, `yes`/`no` (tidak peka huruf besar). Kosong: `false`, kecuali STATUS kosong dianggap `Aktif` (true).
- **Waktu**: `HH:MM`, `HH:MM:SS`, `H:MM`, atau pecahan serial Excel 0–1; dinormalisasi ke `HH:MM:SS`. Jam wajib (JAM MULAI/SELESAI) harus terisi valid; kolom jam opsional kosong → `NULL`.
- **TIPE SABTU**: label (`Libur`, `Setengah Hari`, `Kerja Penuh`) atau kode (`off`, `half`, `full`), tidak peka huruf besar.
- **TIPE HARI**: label (`Kerja`, `½ Hari`, `1/2 Hari`, `Libur`, `Minggu`) atau kode (`work_day`, `half_day`, `day_off`, `is_sun`).
- **Angka**: dibaca sebagai integer; nilai non-integer gagal validasi, sel kosong mengikuti aturan default/NULL §5.1a.
- Kode master (KODE POLA, KODE SHIFT) dicocokkan ke DB memakai query `WHERE code = ?` (kolasi DB) dan duplikat dalam berkas memakai trim + case-insensitive; update tidak mengubah `code` tersimpan (§5.1a).

### 5.3 Import Pola Kerja — aturan validasi & penulisan

Setiap baris sheet `Pola Kerja` dianalisis:
- KODE POLA dan NAMA POLA wajib; `work_day` (bila terisi) 1–7, `cut_off_date` (bila terisi) 1–31, `sat_type` (bila terisi) off/half/full. `employee_type` boleh kosong/NULL; bila terisi disimpan apa adanya (catatan non-blocking bila belum terdaftar di tipe pola, tidak menolak).
- Angka jam/istirahat (bila terisi) mengikuti rentang form: `work_day_hours` 1–24, `half_day_hours` 0–24, `wd_rest_hours` 0–12, `hd_rest_hours` 0–12. Sel kosong memakai default database/pola di §5.1a.
- Kode duplikat di dalam berkas (trim + case-insensitive) → semua baris dengan kode itu gagal.
- Aksi terhadap DB (by `code` non-deleted): `buat` bila belum ada, `perbarui` bila sudah ada.

Setiap baris sheet `Detail Siklus` dianalisis:
- KODE POLA wajib dan **harus ada pada sheet `Pola Kerja` berkas yang sama** (baris pola itu bisa baru atau akan diperbarui). Jika tidak → gagal.
- NAMA SIKLUS boleh kosong (disimpan NULL; semua baris ber-NAMA SIKLUS kosong untuk pola yang sama menjadi satu grup); HARI KE wajib bilangan bulat positif dan unik dalam satu grup (KODE POLA + NAMA SIKLUS); TIPE HARI valid (bila kosong → `work_day`).
- Bila KODE SHIFT terisi (untuk tipe apa pun, termasuk `day_off`/`is_sun`), harus ditemukan di `sch_shifts` (`deleted_at IS NULL`). Jika tidak → gagal dengan pesan "Kode shift X tidak ditemukan. Import data shift terlebih dahulu." Tipe `work_day`/`half_day` wajib punya KODE SHIFT.
- NAMA HARI boleh kosong; jika terisi disimpan ke `date_label`, kosong → NULL.
- Kode duplikat di dalam berkas (trim + case-insensitive) → semua baris dengan kode itu gagal.
- Jika baris pola induk gagal validasi (atau duplikat), semua baris detailnya ditandai `gagal` dengan pesan induk, dan **tidak ada penulisan** untuk pola tersebut.
- Jika satu baris detail sebuah pola gagal, seluruh pola itu dianggap gagal (tidak ditulis sama sekali) agar detail lama tidak terhapus sebagian; pesan pola merangkum baris detail yang gagal. Baris detail lain yang valid tetap ditandai gagal dengan pesan "Pola kerja induk gagal sehingga detail tidak disimpan."

Penulisan (satu transaksi untuk seluruh baris `siap`):
- Pola baru → INSERT `sch_work_patterns` (`uuid` baru, field semua, `created_by`/`updated_by` user, `created_at`/`updated_at` NOW()).
- Pola ada → UPDATE field master yang sama (`updated_by`, `updated_at` NOW()); `code`, `uuid`, `created_by`, `synced_at` tidak diubah. Sel nullable yang kosong ditulis NULL; kolom NOT NULL ber-default yang kosong ditulis default §5.1a.
- Detail siklus: bila berkas memuat ≥1 baris valid untuk pola tersebut, `DELETE FROM sch_work_pattern_details WHERE work_pattern_id = ?` lalu INSERT ulang seluruh grup/hari dari berkas (`uuid` baru, `name` = NAMA SIKLUS atau NULL, `cycle_day` = jumlah baris grup, `day_number`, `day_type`, `shift_id` hasil resolve KODE SHIFT, `is_workday` = day_type == `work_day`, `is_half_day` = day_type == `half_day`, `date_label` = NAMA HARI atau NULL, `created_at`/`updated_at` NOW()). Insert per grup mengikuti urutan kemunculan grup di berkas, hari urut `day_number`. Grup ber-NAMA SIKLUS kosong diproses seperti nama biasa (NULL).
- Bila pola tidak punya baris di sheet Detail Siklus, detail lamanya **dibiarkan** (tidak dihapus) — impor master saja tidak menghapus siklus yang sudah ada.

Respon preview:
```
{
  "token": "...",
  "file": {"name": "...", "size": 1234},
  "summary": {
    "total": 3, "siap": 2, "gagal": 1, "baru": 1, "diperbarui": 1,
    "detail_total": 14, "detail_siap": 14, "detail_gagal": 0
  },
  "rows": [{ "row": 5, "kode": "...", "nama": "...", "tipe": "...", "work_day": 5,
             "sat_type": "off", "cut_off_date": 25, "status": "siap|gagal",
             "action": "buat|perbarui", "messages": ["..."] }],
  "detail_rows": [{ "row": 5, "kode_pola": "...", "nama_siklus": "...", "hari_ke": 1,
                    "nama_hari": "Senin", "tipe_hari": "work_day", "kode_shift": "P-R",
                    "status": "siap|gagal", "messages": ["..."] }]
}
```
Respon simpan: `message` + `data: {saved, created_patterns, updated_patterns, updated_details, failed: [{row, kode, errors}]}`.

### 5.4 Import Shift — aturan validasi & penulisan

Setiap baris sheet `Shift` dianalisis (mengikuti `validateShift`, dengan aturan nullable §5.1a):
- KODE SHIFT & NAMA SHIFT wajib; kode duplikat di dalam berkas (trim + case-insensitive) → semua baris kode itu gagal.
- JAM MULAI & JAM SELESAI boleh kosong (NULL untuk data lama); bila terisi harus valid. Semua jam lain juga boleh kosong dan bila terisi harus valid.
- KODE POLA kosong → `work_pattern_id = NULL`; terisi → harus ada di `sch_work_patterns` (`deleted_at IS NULL`), jika tidak → gagal "Kode pola X tidak ditemukan. Import pola kerja terlebih dahulu."
- TOLERANSI (MENIT) kosong → 0; terisi bilangan bulat ≥ 0. MIN JAM KERJA kosong → NULL; terisi bilangan bulat ≥ 0.
- Opsional string kosong → NULL (`external_code`, `shift_checkin_options`, jam check-in/out, check-out overnight, metadata special hours).
- Aksi terhadap DB (by `code` non-deleted): `buat` / `perbarui`.
- Validasi keluarga kode eksternal tidak memblokir (hanya peringatan di UI seperti perilaku sekarang).

Penulisan (satu transaksi untuk seluruh baris `siap`):
- Baru → INSERT `sch_shifts` semua kolom field + `metadata` hasil rekonstruksi, `uuid` baru, audit user/NOW().
- Ada → UPDATE semua kolom field + `metadata` (§4.3), `updated_by`, `updated_at`; `code`, `uuid`, `created_by`, `synced_at` tetap. Sel nullable kosong ditulis NULL; `tolerance_minutes` kosong → 0, flag kosong → false kecuali `is_active` → true.
- `has_modifier` disimpan apa adanya; field `metadata` mengikuti aturan §4.3.

Respon preview:
```
{
  "token": "...",
  "file": {...},
  "summary": {"total": 5, "siap": 4, "gagal": 1, "baru": 2, "diperbarui": 2},
  "rows": [{ "row": 5, "kode": "...", "nama": "...", "kode_pola": "...",
             "external_code": "...", "jam_mulai": "08:00:00", "jam_selesai": "17:00:00",
             "status": "siap|gagal", "action": "buat|perbarui", "messages": ["..."] }]
}
```
Respon simpan: `message` + `data: {saved, created, updated, failed: [{row, kode, errors}]}`.

## 6. UI

### 6.1 Halaman Pola Kerja (`web/src/Pages/Admin/Schedule/WorkPatterns/Index.vue`)

- Tambah dua tombol di toolbar header di samping "Group Pola Kerja"/"Tambah Pola":
  - **Import** (`variant="secondary"`, ikon unggah, tampil bila `permission.canCreate('work_patterns')`) → membuka `WorkPatternImportModal.vue`.
  - **Export** (`variant="secondary"`, ikon unduh, loading state) → `fetch('/api/schedule/work-patterns/export')` dengan Bearer token seperti halaman Grouping, unduh blob memakai nama dari `Content-Disposition` (fallback `pola-kerja.xlsx`).
- `WorkPatternImportModal.vue` (di `WorkPatterns/Components/`) memakai `BaseModal` + `BaseButton`:
  - Penjelasan format 2 sheet & tombol "Unduh Template" (`/api/schedule/work-patterns/import/template`).
  - Dropzone file `.xlsx` (maks 10 MB), tombol **Pratinjau** → `POST .../import/preview` (FormData), tombol **Import** aktif bila `summary.siap > 0` → `POST .../import` `{token}`.
  - Ringkasan: Total, Siap, Gagal, Baru, Diperbarui, Detail siap/gagal.
  - Dua tabel pratinjau (scroll): `rows` (Baris, Kode, Nama, Tipe, Hari/Minggu, Sabtu, Cut-off, Status·Aksi, Keterangan) dan `detail_rows` (Baris, Kode Pola, Siklus, Hari Ke, Nama Hari, Tipe Hari, Kode Shift, Status, Keterangan) dengan badge `ui-badge-success`/`ui-badge-danger` seperti GroupingImportModal.
  - Setelah simpan sukses: notifikasi pesan server (+ peringatan bila ada baris gagal), emit `imported`, tutup modal, halaman memanggil `store.fetchWorkPatterns()`.

### 6.2 Halaman Shift (`web/src/Pages/Admin/Schedule/Shifts/Index.vue`)

- Tambah tombol **Import** (bila `canCreateShift`) dan **Export** di toolbar header di samping "Tambah Shift", gaya sama.
- `ShiftImportModal.vue` (di `Shifts/Components/`): struktur sama; tabel pratinjau kolom Baris, Kode, Nama, Kode Pola, External, Jam Kerja, Status·Aksi, Keterangan; ringkasan Total/Siap/Gagal/Baru/Diperbarui.
- Setelah simpan sukses: `store.fetchShifts()` (dan `store.fetchWorkPatterns()` bila perlu).

## 7. Perubahan Kode (peta singkat)

Backend (`internal/modules/schedule/`):
- `io_util.go` — helper bersama: membaca sheet xlsx via excelize (per nama sheet, fallback urutan), pencarian baris header, normalisasi boolean/waktu/angka/label, penulis laporan xlsx (judul, subjudul, header berwarna, border, lebar kolom, freeze, autofilter), penyimpanan token pratinjau + SHA1/expiry + upload sementara.
- `workpattern_export.go` — query pola + detail + join kode shift, susun workbook, handler export & template.
- `workpattern_import.go` — snapshot lookup dari DB (pola by kode, shift by kode, tipe pola), analisis murni (bisa diuji tanpa DB), parse `rows`/`detail_rows`, handler preview & store (transaksi), respon.
- `shift_export.go` — query shift + join kode pola, susun workbook, handler export & template.
- `shift_import.go` — snapshot lookup (shift by kode, pola by kode), analisis, handler preview & store (transaksi), rekonstruksi metadata.
- `module.go` — 8 route baru; `module_route_test.go` — daftar route diperbarui.
- `io_export_test.go` / `io_import_test.go` — unit test: struktur workbook export (dibaca ulang dengan excelize), header discovery, parsing bool/waktu/label, normalisasi & validasi baris, rekonstruksi metadata, round-trip export→analisis; test handler route tanpa DB bila memungkinkan; integrasi DB (gated `HRIS_REPORT_IT=1`) untuk preview+store Pola Kerja & Shift termasuk round-trip ke DB.

Frontend (`web/src/Pages/Admin/Schedule/`):
- `WorkPatterns/Index.vue`, `WorkPatterns/Components/WorkPatternImportModal.vue`
- `Shifts/Index.vue`, `Shifts/Components/ShiftImportModal.vue`

## 8. Verifikasi

- `go test ./internal/modules/schedule/...` (unit + route matrix); integrasi DB opsional dengan `HRIS_REPORT_IT=1`.
- `cd web && npm run build` untuk memastikan komponen Vue terkompilasi.
- Uji manual: export pola kerja & shift dari data nyata → impor ulang berkas yang sama → preview semua `siap`/`perbarui`, simpan, lalu bandingkan data (termasuk detail siklus & metadata) tidak berubah; impor ke pola/shift baru (ubah kode di Excel) → data baru lengkap terbentuk; uji file rusak/kolom hilang/kode shift atau pola tidak ada → pesan gagal jelas.

## 9. Keputusan yang Diserahkan ke Builder

- Nama helper internal, pembagian fungsi, format bulat tanggal Indonesia.
- Detail implementasi pembacaan sel Excel (nilai terformat vs numerik untuk jam) selama input yang diterima sesuai §5.2.
- Penyesuaian kecil layout modal agar konsisten dengan komponen UI yang ada (BaseModal/BaseButton/table kelas `ui-*`).
