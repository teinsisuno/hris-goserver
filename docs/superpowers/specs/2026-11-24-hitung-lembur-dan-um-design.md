# Hitung Lembur dan UM — Design

**Tanggal:** 24 November 2026
**Status:** draft — menunggu persetujuan pemilik produk
**Halaman:** `/admin/attendance/hitung-lembur-dan-um` (ganti nama dari `overtime-calculation`)

## 1. Tujuan

Menyatukan dua UI pengaturan yang sekarang terpisah — modal **Setting Kalkulasi** dan offcanvas **Kebijakan** — menjadi satu offcanvas **Pengaturan** bertab di halaman Hitung Lembur dan UM.

Perubahan utama:

1. Halaman dan route diganti nama menjadi `hitung-lembur-dan-um`.
2. Seluruh file halaman dibuat baru. File lama ditandai `DEPRECATED`, tetap bisa dibuka sampai halaman baru setara, lalu dihapus total.
3. Ada dua lapis tab: tab **work base** (tetap, `BASE-01`) dan tab **group** (baru, buatan HR, hanya menyaring baris tabel).
4. Satu offcanvas Pengaturan dengan lima tab, masing-masing punya record sendiri:
   - General
   - Group
   - UM-OV
   - Kalkulasi OV
   - Rate UM
5. Lapisan **rule waktu** dan lapisan **template uang** dipisahkan:
   - Rule waktu (`rule_1`, `rule_2`, `rule_3`, `rule_special`) menentukan durasi dan multiplier waktu.
   - Multiplier waktu memakai tabel `overtime_rules`.
   - Template uang (`ulembur_general`, `ulembur_spesifik`, `umakan_general`, `umakan_teknisi`) menentukan rupiah dan dapat bertambah. Rumusnya menyusul.

## 2. Keputusan yang sudah dikunci

- **Pendekatan A**: halaman baru berjalan berdampingan dengan halaman lama; baru dihapus setelah setara dan terverifikasi.
- **UI dulu, backend kemudian**: tab pengaturan tampil dengan data mock; tabel rekap tetap memakai API yang sudah ada.
- **Tab group hanya menyaring tampilan**. Tombol Hitung Lembur dan Hitung Uang Makan & Lembur tetap memproses seluruh karyawan work base.
- **Export Excel dan Export Roster mengikuti tab group aktif**. Navigasi Sebelumnya/Selanjutnya di halaman Detail dikerjakan terpisah.
- **Setiap tab pengaturan punya record sendiri**, tidak digabung dalam satu JSON.
- **Label group tidak di-hardcode**: setiap tab yang membutuhkan group memilih label sumber lewat dropdown.
- **Config disimpan per label** (`by_label`). Mengganti label sumber tidak menghapus konfigurasi label lain.
- **Kalkulasi OV di-key dengan kode pola kerja** (`sch_work_patterns.code`), bukan tipe pola. Pola baru mendapat nilai default dan disimpan saat HR menyimpan.
- **Permission route tidak diubah**. Bila user tidak punya `view work patterns` atau `view employees`, tab terkait menampilkan pesan dan tidak dapat diedit.
- **Tidak ada migrasi otomatis** dari config lama. Halaman lama tetap menjadi acuan sampai fase engine; pemetaan config lama ke record baru diputuskan bersama rumus rule/template.
- **`toleransi_jam_kerja` dibatalkan** dari lingkup ini.
- **`maks_lembur`** = tiga kolom per hari: `workday`, `saturday`, `sunday_holiday`, satuan menit. `0` berarti tanpa batas.
- **`toleransi_terlambat`** menggantikan `tolerance_minutes` tiap shift bila diisi; bila `0`, tetap memakai toleransi shift.
- **Insentif manual per group**: checkbox checked berarti **tidak** mengambil insentif dari `employee_salary` (manual); unchecked berarti mengambil dari `employee_salary`.
- **UM-OV**: dropdown per group berisi `UM`, `OV`, `UM Khusus`, `OV Khusus`; tiga checkbox hari `workday`, `saturday`, `sunday_holiday`.
- **Kalkulasi OV**: baris = pola kerja, kolom = keluarga shift `P`, `S`, `ML`, isi sel = salah satu dari empat rule. Tidak ada hardcode; keempat rule dapat dipilih.
- **Rate UM**: baris `KABAG`, `KASHIFT`, `ALLIN` (other); kolom mengikuti yang sekarang: `weekday`, `sabtu_dua`, `sabtu_full`, `minggu_half`, `minggu_full`; pemilihan karyawan untuk `KABAG` dan `KASHIFT`.
- **`UM Khusus` / `OV Khusus`** dipakai untuk teknisi yang perhitungan lemburnya memakai perkalian, bukan half/full.
- **Rule dan template belum final**. Perbaikan rumus dikerjakan setelah design ini, di fase terpisah.

## 3. Non-goals

- Tidak memindahkan input nominal insentif ke halaman ini. Input insentif manual tetap akan pindah ke payroll.
- Tidak mengubah arti atau perilaku tab work base.
- Tidak mengganti path API yang sudah dipakai frontend pada fase ini.
- Tidak menulis ulang engine kalkulasi sebelum rumus rule/template diberikan.
- Tidak menghapus halaman lama sebelum halaman baru diverifikasi setara.

## 4. Anti-goals

- Jangan menggabungkan lima tab ke satu record config.
- Jangan meng-hardcode label group (`PERHITUNGAN`, `MANAJEMEN GAJI`) di komponen.
- Jangan membuat tab group ikut membatasi tombol Hitung.
- Jangan menampilkan angka uang dari sumber kedua yang berbeda dari engine nanti.
- Jangan membuat UI baru bergantung pada config lama yang akan dihapus.

## 5. Constraint teknis

- Stack: Vue 3 + Vite, komponen UI internal (`Offcanvas`, `PageTabs`, `BaseButton`, `DataTable`), Go `chi`, GORM + raw SQL, MySQL.
- Penyimpanan config memakai `attendance_configs` yang sudah generik: `GET/PUT /api/v1/attendance/configs/{page}`. Satu record = satu `page`.
- Endpoint group master yang sudah ada: `GET /api/v1/attendance/manual-sync/groups` (mengembalikan `labels` dan `masters`).
- Endpoint ringkasan `GET /api/v1/attendance/prepare/overtime-summary` memakai paginasi server, sehingga filter tab group harus di server.
- Permission baca: `view attendances`. Permission tulis config: `manage attendance configs` (mengikuti pola offcanvas attendance lain). Halaman tetap memakai `calculate overtime` untuk tombol hitung.
- Gaya UI mengikuti `uistyle.md` dan komponen yang sudah ada; offcanvas memakai `web/src/Components/Offcanvas.vue`.

## 6. Pendekatan

- **A — halaman baru berdampingan (dipilih).** Route/folder baru, offcanvas baru, mock config. Halaman lama ditandai deprecat dan dihapus setelah cutover. Kelebihan: pembanding dan rollback mudah. Kekurangan: duplikasi sementara.
- **B — rename dan bangun ulang di tempat.** Lebih sedikit duplikasi, tetapi halaman lama langsung hilang dan tidak ada pembanding.
- **C — mock statis di luar aplikasi.** Cepat dilihat, tetapi layout bukan komponen asli dan pekerjaan diulang.

Alasan memilih A: risiko cutover paling kecil, dan halaman lama tetap bisa dipakai HR selama UI baru diuji.

## 7. UI halaman

```
[ BASE-01 | BASE-02 ]                                   ← tab work base (tetap)
Hitung Lembur dan UM
Judul + periode

[ Pengaturan ] [ Hitung Lembur ] [ Hitung Uang Makan & Lembur ] [ Export Excel ] [ Export Roster ]

[ Semua | Jakarta | Produksi | Security ]               ← tab group (baru, filter tabel)

Tabel rekap (kolom tetap seperti sekarang)
```

- Tombol **Kebijakan** dan **Setting Kalkulasi** dihapus, diganti satu tombol **Pengaturan**.
- Tab group berasal dari record `hitung-lembur-group`; tab **Semua** selalu ada dan tidak memfilter.
- Ganti tab group memuat ulang tabel dari halaman pertama, dengan parameter filter group.
- **Export Excel** dan **Export Roster** mengirim label + kode group tab aktif, sehingga isi berkas sama dengan baris yang tampil.
- Tombol Hitung tidak terpengaruh tab group.
- Navigasi Sebelumnya/Selanjutnya di halaman Detail belum mengikuti tab group; dikerjakan sebagai tugas terpisah.

## 8. Offcanvas Pengaturan

Satu offcanvas, lima tab. Tiap tab punya tombol **Simpan** sendiri dan hanya menulis record miliknya. Perpindahan tab tidak menyimpan otomatis; perubahan yang belum disimpan dipertahankan selama offcanvas terbuka dan diberi penanda.

### 8.1 Tab General

Record: `hitung-lembur-general`.

| Field | Kontrol | Aturan |
|---|---|---|
| Toleransi terlambat | input menit >= 0 | `0` = pakai toleransi shift; `>0` menimpa toleransi semua shift |
| Maks lembur — Workday | input menit >= 0 | `0` = tanpa batas |
| Maks lembur — Sabtu | input menit >= 0 | `0` = tanpa batas |
| Maks lembur — Minggu/Libur | input menit >= 0 | `0` = tanpa batas |
| Label sumber group insentif | dropdown label | tidak di-hardcode |
| Insentif manual per group | daftar group + checkbox | checked = tidak ambil dari `employee_salary`; unchecked = ambil dari `employee_salary` |

Bentuk record:

```json
{
  "late_tolerance_minutes": 0,
  "max_overtime_minutes": { "workday": 0, "saturday": 0, "sunday_holiday": 0 },
  "incentive_group_label": "MANAJEMEN GAJI",
  "incentive_by_label": {
    "MANAJEMEN GAJI": ["JAKARTA", "PRODUKSI"]
  }
}
```

Catatan: `incentive_group_label` hanya nilai awal; HR dapat menggantinya. Daftar centang disimpan per label di `incentive_by_label`, sehingga mengganti label tidak menghapus centang label lain.

### 8.2 Tab Group

Record: `hitung-lembur-group`. Pola sama dengan tab **Group** di `SyncKehadiranSettingsOffcanvas.vue`:

- Dropdown label sumber.
- Daftar kode group pada label itu; klik kode untuk menempel ke tab aktif.
- Input nama tab baru (maks 100 karakter).
- Daftar tab; tiap tab dapat diganti nama, dihapus, dan dilihat isi kodenya.
- Tab tampil di atas tabel halaman. Tab group **hanya filter tampilan**.

Bentuk record:

```json
{
  "source_group_label": "MANAJEMEN GAJI",
  "by_label": {
    "MANAJEMEN GAJI": [
      { "id": "view-abc", "name": "Jakarta", "codes": ["JAKARTA"] }
    ]
  }
}
```

`source_group_label` adalah label yang sedang dilihat; `by_label` menyimpan tab tiap label. Tab yang belum dibuat pada sebuah label dimulai dari daftar kosong.

### 8.3 Tab UM-OV

Record: `hitung-lembur-um-ov`.

- Dropdown label sumber, default `PERHITUNGAN` (bukan hardcode; nilai awal saja).
- Tabel: `Group Name` | `Jenis hak` | `WORKDAY` | `SABTU` | `MINGGU/LIBUR`.
- Satu baris per group pada label terpilih.
- Checkbox hari menentukan hak berlaku pada jenis hari itu.
- Group `UM Khusus` / `OV Khusus` dipakai untuk teknisi (perkalian).

Bentuk record:

```json
{
  "source_group_label": "PERHITUNGAN",
  "by_label": {
    "PERHITUNGAN": [
      {
        "code": "UM",
        "entitlement": "um",
        "days": { "workday": true, "saturday": true, "sunday_holiday": true }
      }
    ]
  }
}
```

Catatan: tab ini nanti menjadi konstanta perhitungan rule. Belum mengubah engine. Konfigurasi disimpan per label; group yang belum punya baris dianggap belum diberi hak sampai HR menyimpannya.

### 8.4 Tab Kalkulasi OV

Record: `hitung-lembur-kalkulasi-ov`.

- Baris = pola kerja aktif dari `sch_work_patterns` (kode + nama + tipe).
- Kolom = keluarga shift `P`, `S`, `ML`.
- Sel = dropdown salah satu dari `rule_1`, `rule_2`, `rule_3`, `rule_special`.
- Tidak ada hardcode pemetaan; default hanya nilai awal.

Bentuk record:

```json
{
  "rules": {
    "OS": { "P": "rule_1", "S": "rule_2", "ML": "rule_2" }
  }
}
```

Kunci `rules` adalah **kode pola kerja**. Pola yang belum punya entri memakai default `rule_2`; saat HR menyimpan, semua pola yang tampil ditulis lengkap. Mekanisme menit tetap `SHIFT`/`LONGSHIFT` lama tidak ditampilkan di halaman baru dan nasibnya diputuskan bersama rumus rule.

### 8.5 Tab Rate UM

Record: `hitung-lembur-rate-um`.

- Tabel nominal: baris `KABAG`, `KASHIFT`, `ALLIN`; kolom `weekday`, `sabtu_dua`, `sabtu_full`, `minggu_half`, `minggu_full`.
- Semua nilai >= 0.
- Pemilih karyawan multi-select untuk `KABAG` dan `KASHIFT`; karyawan lain otomatis `ALLIN`.
- Daftar karyawan memakai sumber yang sudah ada di halaman (`/api/v1/employees?all_work_bases=1`).

Bentuk record:

```json
{
  "rates": {
    "KABAG":   { "weekday": 15000, "sabtu_dua": 55000, "sabtu_full": 110000, "minggu_half": 110000, "minggu_full": 220000 },
    "KASHIFT": { "weekday": 15000, "sabtu_dua": 52522, "sabtu_full": 105000, "minggu_half": 105000, "minggu_full": 210000 },
    "ALLIN":   { "weekday": 15000, "sabtu_dua": 50000, "sabtu_full": 100000, "minggu_half": 100000, "minggu_full": 200000 }
  },
  "bucket_members": { "KABAG": [], "KASHIFT": [] }
}
```

## 9. Penyimpanan dan backend

Fase backend:

1. Tambahkan lima page key di `defaultsFor()` (`internal/modules/attendance/util.go`) dengan bentuk record di atas.
2. Manfaatkan endpoint config generik yang sudah ada; tidak perlu endpoint baru untuk config.
3. Tambahkan parameter opsional `group_label` dan `group_codes[]` pada `GET /api/v1/attendance/prepare/overtime-summary`. Filter dilakukan di query dasar karyawan, sebelum paginasi, sehingga jumlah halaman dan total ikut benar. Tanpa parameter, perilaku lama tidak berubah.
4. Tambahkan parameter yang sama pada `GET /api/v1/attendance/prepare/overtime-summary/export` (Export Excel) dan `GET /api/v1/attendance/prepare/overtime-roster/export` (Export Roster), dengan query filter yang sama supaya isi berkas identik dengan tabel.
5. Reuse `GET /api/v1/attendance/manual-sync/groups` untuk daftar label dan master group.
6. Reuse endpoint work pattern yang ada untuk baris Tab Kalkulasi OV.
7. Permission tulis config: `manage attendance configs`; baca: `view attendances`. Route dan tombol hitung tetap memakai `calculate overtime`. Bila user tidak punya `view work patterns`/`view employees`, tab menampilkan pesan dan mode baca; bila tidak punya `view attendances`, offcanvas Pengaturan menampilkan pesan izin dan tidak dapat menyimpan. Tidak ada perubahan seeding permission.
8. Navigasi Sebelumnya/Selanjutnya di halaman Detail **tidak** ikut filter tab group pada fase ini; dikerjakan sebagai tugas terpisah.
9. Tidak ada migrasi otomatis dari config lama. Lima record baru mulai dari default; config lama tetap dibaca engine lama sampai fase engine.

Fase ini **belum** mengubah engine. Setting General (toleransi, maks lembur, insentif) dan konfigurasi lain baru tersimpan, belum memengaruhi hasil hitung sampai fase rumus. Ini disengaja karena rumus rule/template belum final. UI harus memberi keterangan bahwa perubahan baru berlaku setelah engine diperbarui, supaya HR tidak mengira angka berubah.

## 10. Mock

Fase UI memakai composable `useMockSettings` di folder halaman baru:

- Mengembalikan lima record default dalam state reaktif.
- Dibaca oleh offcanvas sebagai pengganti API.
- Simpan hanya memperbarui state dan menampilkan notifikasi; tidak ada request.
- Perubahan disimpan ke `localStorage` dengan `try/catch` agar mudah dilihat ulang saat refresh, tetapi bukan sumber kebenaran.
- Kontrak composable dibuat sama dengan pemanggilan API nanti (`load(page)`, `save(page, config)`), sehingga penggantian mock ke backend tidak mengubah komponen tab.

Tabel rekap tetap memakai API nyata. Filter tab group pada fase mock dilakukan di sisi klien hanya untuk halaman yang sedang tampil dan diberi catatan sementara; filter server dikerjakan di fase backend.

## 11. Migrasi dan cutover

- File lama (`web/src/Pages/Admin/Attendance/OvertimeCalculation/*`) diberi komentar header `DEPRECATED — digantikan HitungLemburDanUm`.
- Route lama tetap terdaftar selama pengujian, tidak ditautkan dari sidebar.
- Sidebar berubah ke route baru `/admin/attendance/hitung-lembur-dan-um`.
- `scripts/pages.json` diperbarui.
- Detail route baru: `/admin/attendance/hitung-lembur-dan-um/:id`.
- Setelah halaman baru setara dan terverifikasi: hapus folder lama, route lama, dan entri sidebar lama; tambahkan redirect dari URL lama ke URL baru bila diperlukan.
- Path API tetap sampai fase berikutnya.

### 11.1 Nasib setting lama

Setting lama tidak hilang diam-diam. Sampai fase engine, engine lama tetap membacanya. Pemetaannya:

| Setting lama | Sumber | Nasib |
|---|---|---|
| `group_pointers`, `default_helper` | `page_settings` | Diganti Tab UM-OV + template uang (fase engine) |
| `duration_rules` pola × keluarga | `page_settings` | Diganti Tab Kalkulasi OV (fase engine) |
| `duration_rules.SHIFT/LONGSHIFT` (menit tetap) | `page_settings` | Tidak dipakai di halaman baru; perilaku SHIFT/LONGSHIFT dibahas saat rumus rule |
| `meal_buckets` | `page_settings` | Diganti `bucket_members` Tab Rate UM |
| `position_rules` | `page_settings` | Diganti `rates` Tab Rate UM |
| `technician_rules` | `page_settings` | Menjadi `UM Khusus` / `OV Khusus` + template `umakan_teknisi` / `ulembur_spesifik` (fase engine) |
| `technician_rule.employee_ids`, `start_date`, `max_holiday_minutes` | `attendance_overtime_setting` | `employee_ids` → group `UM Khusus`; `start_date` dan `max_holiday_minutes` masih terbuka |
| `emp_tanpa_sabtu_minggu_holiday`, `emp_tanpa_allin_sabtu_minggu_holiday` | `page_settings` | Diganti checkbox hari Tab UM-OV |
| `work_hours` | `attendance_overtime_setting` | Tetap dari `sch_work_patterns`; tidak ada UI baru |
| `rounding_interval`, `rounding_threshold` | `attendance_overtime_setting` / calculator config | Tetap dari `attendance_calculator_configs`; tidak ada UI baru (`toleransi_jam_kerja` dibatalkan) |
| `lm_rest_deduction` | calculator config | Tetap |
| `zero_late_shift_codes` | `attendance_overtime_setting` | Tidak dipakai |
| Insentif manual | — | Tab General (checkbox per group per label) |
| `page_settings` `admin.attendance.overtime-calculation` | `page_settings` | Tidak dibaca halaman baru; dihapus saat fase engine |
| `attendance_overtime_setting` | `payroll_configs` | Tetap sumber engine lama sampai fase engine; setelah itu dihapus |

### 11.2 Kriteria cutover

Halaman lama **tidak** dihapus pada fase UI maupun fase backend. Penghapusan hanya terjadi di fase engine setelah:

1. Engine baru membaca lima record baru untuk durasi dan uang.
2. Setting lama yang masih relevan sudah dimigrasikan atau diputuskan dibuang secara eksplisit.
3. Verifikasi membandingkan hasil engine lama vs baru pada periode contoh.
4. Tugas navigasi Detail (bila tetap dilanjutkan) selesai atau diputuskan ditunda.

"Setara" berarti paritas hasil engine, bukan hanya paritas tampilan.

## 12. Fase pekerjaan

1. **Fase UI (mock)**: rename route/folder, halaman baru, tab group di atas tabel, offcanvas lima tab dengan mock, sidebar, detail, penanda file lama.
2. **Fase backend**: lima record config + filter group di summary, Export Excel, dan Export Roster + ganti mock ke API.
3. **Fase engine**: rumus rule dan template uang (setelah diberikan), pemetaan/migrasi setting lama, wiring ke kalkulasi, lalu hapus halaman lama.

## 13. Yang diserahkan ke builder

- Susunan komponen dan nama file di dalam folder halaman baru.
- Detail validasi form (pesan, batas panjang, angka negatif).
- Cara menandai dirty state antar-tab.
- Apakah mock memakai `localStorage` (diputuskan: ya, sebagai kenyamanan sementara).
- Penyesuaian kecil gaya UI selama mengikuti `uistyle.md`.

## 14. Yang masih terbuka (bukan untuk builder)

- Rumus final `rule_1`–`rule_special`.
- Rumus template `ulembur_general`, `ulembur_spesifik`, `umakan_general`, `umakan_teknisi`.
- Pemetaan jenis hari UM ke kolom rate (`sabtu_dua`/`sabtu_full`, `minggu_half`/`minggu_full`).
- Cara insentif dihitung dari `employee_salary` untuk group yang unchecked.
- Apakah batas `maks_lembur` dipotong sebelum multiplier (usulan: ya, pada durasi mentah).
- Nasib mekanisme menit tetap `SHIFT`/`LONGSHIFT` setelah rule baru.
- Nasib `technician_rule.start_date` dan `max_holiday_minutes`.
- Tugas terpisah: navigasi Sebelumnya/Selanjutnya di Detail mengikuti tab group.
- Pemetaan/migrasi final config lama saat fase engine.
