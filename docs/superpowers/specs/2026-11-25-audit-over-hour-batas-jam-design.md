# Desain: Over Hour audit berdasarkan batas total waktu kerja

Tanggal: 2026-11-25
Status: menunggu persetujuan

## Maksud

Over Hour pada Audit Kehadiran tidak lagi dibandingkan dengan jam kerja work
pattern. Sebagai gantinya, jarak `check_in` → `check_out` dibandingkan dengan
satu batas yang diatur HR di tab **Audit Kehadiran**, dan hasilnya ditulis ke
`review_status = over_hour`. Karyawan yang tergabung dalam grup yang
dikecualikan tidak pernah ditandai Over Hour.

Alasan: `work_day_hours` tidak memasukkan jam istirahat (`wd_rest_hours` tidak
pernah dipakai), sehingga rentang kerja nyata selalu terlihat "kelebihan" dan
hampir semua hari menjadi Over Hour.

## Tujuan

- Setelan baru `audit_max_work_hours` (jam, boleh desimal) pada config halaman
  `sync-kehadiran`, di tab Audit Kehadiran.
- Audit menilai `over_hour` bila `check_out − check_in > batas`, dengan aturan
  overnight yang sudah ada (selisih ≤ 0 ditambah 24 jam).
- Nilai 0 atau kosong berarti pemeriksaan Over Hour dimatikan.
- Pengecualian memakai mekanisme yang sudah ada: `audit_group_label`
  (default `PERHITUNGAN`) + `audit_excluded_group_codes`.
- Under Hour tetap memakai `work_day_hours`/`half_day_hours` dan
  `audit_tolerance_minutes`.
- Matriks status lain tidak berubah: cuti, Minggu/libur, roster day off,
  absen, dan pasangan jam tidak lengkap.
- Konsisten di tiga jalur: audit massal, Audit Baris Ini, dan review saat
  simpan di halaman hasil (`prepare/lengkapi`).

## Non-tujuan

- Tidak mengubah perhitungan lembur / Hitung Lembur.
- Tidak mengubah cara Under Hour dihitung.
- Tidak menambah tabel atau kolom database.
- Tidak mengubah arti status (`hadir`, `lembur`, `absent`, `off`, kode cuti).

## Pendekatan

- **A. Ganti penilaian durasi (dipilih).** Hanya
  `auditReviewForDuration` yang berubah; matriks status di
  `auditEvaluate` tetap. Under Hour tidak tersentuh. Berlaku untuk semua pola,
  termasuk SHIFT, sesuai permintaan "cek jarak check_in dan check_out".
- **B. Pemeriksaan global setelah evaluasi.** Dipaksa `over_hour` untuk semua
  baris dengan dua jam, termasuk hari libur dan cuti. Ditolak karena
  bertabrakan dengan status `lembur` dan menandai lembur hari libur.
- **C. Hanya non-shift.** Ditolak karena shift panjang tidak akan pernah
  ditandai.

## Perubahan yang direncanakan

### Backend

- `util.go` `defaultsFor("sync-kehadiran")`: tambah `"audit_max_work_hours": 0`.
- `audit.go` `auditFacts`: ganti `maxOvertime` menjadi `maxWorkMinutes`.
- `loadAuditFacts`: `maxWorkMinutes = round(audit_max_work_hours × 60)`.
- `buildAuditContext`: kirim `"max_work_minutes"`; hapus
  `"max_overtime_minutes"`.
- `auditReviewForDuration`:
  1. Ambil `duration_minutes`; null → `lengkap`.
  2. `max_work_minutes > 0 && durasi > max_work_minutes && !excluded` →
     `over_hour`.
  3. Pola shift → `lengkap` (tanpa Under Hour, seperti sekarang).
  4. Non-shift: `durasi < work_minutes − tolerance` → `under_hour`.
  5. Selain itu `lengkap`.
- Key config lama `audit_max_overtime_minutes` dibiarkan di config (tidak
  dipakai lagi) supaya data lama tidak hilang.

### Frontend

- `SyncKehadiranSettingsOffcanvas.vue`, tab Audit Kehadiran:
  - Field "Maksimal lembur (menit)" diganti "Batas total waktu kerja (jam)"
    (input angka, min 0, step 0.5) dengan bantuan: diisi 0 berarti pemeriksaan
    Over Hour dimatikan.
  - Tambah `audit_max_work_hours` ke `MANAGED_KEYS`, load/save sebagai angka
    jam; normalisasi nilai non-negatif.
  - `audit_max_overtime_minutes` dikeluarkan dari `MANAGED_KEYS` agar tetap
    ikut tersimpan lewat passthrough.
- Teks pengantar tab disesuaikan: Over Hour = durasi melebihi batas total
  waktu kerja, bukan melebihi jam kerja pola.

### Tes

- Unit test baru `internal/modules/attendance/audit_test.go` untuk
  `auditReviewForDuration` dan satu kasus `auditEvaluate`:
  - durasi di atas batas → `over_hour`;
  - durasi di bawah batas → `lengkap`;
  - batas 0 → pemeriksaan nonaktif;
  - karyawan dikecualikan → `lengkap`;
  - shift di atas batas → `over_hour`, shift di bawah batas → `lengkap`;
  - non-shift di bawah jam kerja − toleransi tetap `under_hour`.

## Verifikasi

- `go test ./internal/modules/attendance/`
- `go build ./...`
- Build/lint frontend sesuai skrip yang tersedia di `web/`.
- Uji manual: atur batas 8 jam, jalankan audit, pastikan baris dengan rentang
  > 8 jam menjadi `over_hour`, yang ≤ 8 jam tidak, dan grup yang dikecualikan
  tidak tertandai.
