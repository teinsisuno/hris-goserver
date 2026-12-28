# Laporan Kehadiran — Tombol Update Revisi untuk Section Jakarta

Tanggal: 2026-12-28

## Tujuan

Menambah tombol **Update Revisi** di `/admin/reports/kehadiran`. Saat diklik,
laporan memuat ulang data dengan menambahkan nilai `employee_period_members.revisi`
ke **Total Uang Makan** setiap karyawan dan total section **A. GROUP JAKARTA**
(section Jakarta). Tidak ada perubahan database.

## Keputusan

- Sumber revisi: kolom `employee_period_members.revisi` (bukan `salary_snapshot`
  JSON yang hanya menyimpan komponen gaji) untuk `pay_period_id` dan
  `work_base_id` terpilih.
- Revisi ditambahkan ke `total_uang_makan` per karyawan (bukan per hari) dan
  otomatis ke total section. Tidak ada kolom baru.
- **Hanya** section Jakarta yang mendapat tambahan; section lain tetap.
- Export Excel memakai perhitungan yang sama: saat revisi sudah diterapkan di
  halaman, export ikut mengirim parameter yang sama.
- Tombol bekerja sebagai penerapan pada tampilan saat ini (tidak dikirim ke
  database). Status penerapan direset saat periode atau work base diganti;
  mengganti filter Group Karyawan tidak mereset.

## Implementasi

### Backend (`internal/modules/reports`)

- `filters.WithRevisi` dibaca dari query `with_revisi=1` di `parseFilters`.
- Helper `loadPeriodMemberRevisi(periodID, workBaseID int64) map[int64]float64`
  membaca `employee_id, revisi` dari `employee_period_members`.
- Helper `sectionIsJakarta(plan sectionPlan) bool` (diekstrak dari
  `sectionHidesJam`) untuk mengenali section Jakarta.
- `buildKehadiran`: bila `WithRevisi`, sebelum menghitung total section, tambahkan
  revisi ke `total_uang_makan` baris pada section yang `sectionIsJakarta`.
  Export memanggil `buildKehadiran`, jadi ikut sama.

### Frontend (`web/src/Pages/Admin/Reports/Kehadiran/Index.vue`)

- State `revisiApplied`; tombol **Update Revisi** di toolbar memanggil
  `updateRevisi()` → set `revisiApplied = true` lalu `loadData()`.
- `params()` menambahkan `with_revisi=1` bila `revisiApplied` (dipakai juga oleh
  export).
- Reset `revisiApplied = false` saat `periodId` atau work base berubah.

## Tes

- Unit: `sectionIsJakarta` (label/bucket Jakarta, campuran, non-Jakarta).
- Unit: helper `applyKehadiranRevisi` menambah revisi hanya untuk section Jakarta,
  mengabaikan section lain, dan melakukan rounding.
- Build frontend `npm run build`.
