# Rancangan: Tab Group & Hitungan HK di Resume Kehadiran

**Tanggal:** 27 Desember 2026
**Status:** menunggu persetujuan
**Halaman:** `/admin/attendance/recap`

## Masalah

Resume Kehadiran belum punya filter tab group seperti Auto Sync Kehadiran, dan
kolom **H. Kerja** masih memakai rumus lama `fixed_working_day − (absen + izin
tidak dibayar)`. Sejak aturan HK Auto Sync berubah (1 / 0,75 / 0,5 / 0 / −1) dan
Total Hadir di Hitung Lembur memakai `att_prepares.hari_kerja`, HK di Recap perlu
diselaraskan.

## Keputusan yang Disetujui

1. **Pengaturan tab group sendiri** di config page `recap`
   (`display_group_label`, `display_tabs`), terpisah dari config `auto-sync`.
2. **HK memakai aturan Total Hadir**:
   - `today <= pay_periods.end_date` → HK = Σ `att_prepares.hari_kerja`
     (nilai −1 otomatis mengurangi).
   - setelah `end_date` → dasar hari kerja − Σ HK 0,5 + Σ HK −1.
     Dasar = `fixed_working_day`; bila `pay_periods.is_split`, pakai hari kerja
     segmen split (setting Pengaturan Penggajian & Pajak). Karyawan yang
     masuk/keluar ≤ 7 hari di tepi periode tetap memakai dasar hari kerja nyata
     seperti sebelumnya.

## Pendekatan

- **Sumber tab**: direkomendasikan & dipilih config `recap` sendiri, supaya
  tab Recap tidak mengubah tab Auto Sync. Alternatif (baca `display_tabs` dari
  config `auto-sync`) ditolak karena kedua halaman jadi saling bergantung.
- **Hitungan HK**: satu fungsi inti dipakai bersama `computeOvertimeTotalHadir`
  (Hitung Lembur) dan Recap, dengan tambahan opsi dasar untuk kasus tepi
  join/resign. Alternatif menyalin rumus di Recap ditolak agar tidak menyimpang.
- **Filter group**: memakai snapshot `employee_period_members.groups` per
  periode × work base (`periodGroupCodesByEmployee` +
  `filterEmployeeIDsByGroupCodes`), sama seperti Auto Sync. Filter dikerjakan
  server sebelum paginasi.

## Perubahan

### Backend

- `attendance/util.go` — default config `recap` ditambah `display_group_label`
  (`MANAJEMEN GAJI`) dan `display_tabs` (`[]`), `auto_generate_on_approve` tetap.
- `attendance/overtime_hadir.go` — ekstrak fungsi inti
  `computeTotalHariKerja` (dasar + override opsional); perilaku Total Hadir
  tidak berubah.
- `attendance/recap.go`:
  - `recapRows` menerima `groupCodes []string`; saring karyawan dengan snapshot
    group periode.
  - Siapkan `att_prepares.hari_kerja` per karyawan dalam window periode
    (`windowStart..windowEnd`) lalu hitung HK dengan fungsi inti:
    mode `sum` (periode aktif) atau `base` (periode selesai).
  - `HariKerja` jadi pecahan (`float64`, dibulatkan 2 desimal); JSON menambah
    `hk_mode` (`sum`/`base`) dan `hk_base` (dasar yang dipakai pada mode base).
  - `Deduct`, `DeductAbs`, `DeductIzn`, `Cuti`, `Izin`, `Sakit`, `Absen`,
    `Terlambat`, `LM`, `Lembur` tidak berubah rumusnya.
- `attendance/recapList` & `recapExport` membaca `group_codes[]` dari query;
  `recapSave` tetap menyimpan seluruh anggota buku & periode (tab hanya filter
  tampilan/ekspor).

### Database

- `att_records.hari_kerja` dari `INT` menjadi `DECIMAL(5,2)` agar snapshot Save
  Resume tidak memotong pecahan.
  - File: `scripts/2026-12-27-att-records-hari-kerja-decimal.sql`
  - `internal/provision/sql/schema.sql` ikut diperbarui untuk instalasi baru.

### Frontend

- Komponen baru `RecapSettingsOffcanvas.vue` — offcanvas tab group (label
  sumber kode, daftar kode, CRUD tab, tempel/lepas kode) yang menyimpan ke
  `/api/v1/attendance/configs/recap` sambil mempertahankan key lain.
- `Recap/Index.vue`:
  - Tombol **Pengaturan** di toolbar; muat config `recap` saat halaman dibuka.
  - `PageTabs` tab group di atas tabel (pola Auto Sync: tampil hanya bila ada
    tab, tab pertama aktif; tanpa tab = semua karyawan).
  - `group_codes[]` dikirim ke daftar & export sesuai tab aktif.
  - Ganti teks penjelasan & tooltip H. Kerja sesuai rumus baru; tampilkan HK
    pecahan hingga 2 desimal.

## Non-Goals

- Tidak mengubah tab Auto Sync, Hitung Lembur, atau payroll.
- Tidak mengubah rumus Cuti/Izin/Sakit/Absen/LM/Lembur.
- Tidak ada migrasi otomatis; SQL dijalankan manual.

## Pengujian

- Unit test fungsi HK: mode sum (termasuk −1 dan 0,75), mode base non-split,
  split per segmen, override dasar tepi, dan periode tanpa data.
- Unit test filter group snapshot sudah ada (`period_group_test.go`,
  `overtime_group_filter_test.go`).
- `go test ./internal/modules/attendance/ ./internal/modules/payroll/readservice/`
- `cd web && npm run build`
