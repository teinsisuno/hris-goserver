# Kompensasi: Rentang Kontrak ±7 Hari & Gaji Pokok Desember

Tanggal: 2026-12-28

## Tujuan

1. Kontrak PKWT yang muncul di halaman Kompensasi mencakup kontrak yang berakhir
   7 hari sebelum `pay_periods.start_date` sampai 7 hari sesudah `pay_periods.end_date`.
2. Untuk periode Desember, gaji pokok memakai nominal tahun berikutnya
   (`period_year + 1`) yang diatur di pengaturan halaman. Pengaturan bisa menyimpan
   daftar pasangan **tahun** dan **nominal gaji pokok**.

## Keputusan yang Disepakati

- **Cakupan Desember:** berlaku untuk **semua kontrak** yang tampil di periode
  Desember (termasuk kontrak yang masuk karena rentang ±7 hari), menggantikan
  gaji pokok masing-masing karyawan. Tunjangan masa kerja tetap dihitung seperti
  sebelumnya.
- **Fallback bila nominal tahun +1 belum diatur** (atau periode bukan Desember):
  1. komponen `GAJI_POKOK` dari `employee_period_members.salary_snapshot` untuk
     `(employee_id, pay_period_id, work_base_id)` terpilih;
  2. bila snapshot tidak ada / tidak memuat `GAJI_POKOK`, pakai perhitungan
     gaji pokok tahun berjalan yang sekarang (`salaryNominalAt` pada tanggal
     akhir kontrak).

## Pendekatan

### Rentang kontrak

`compScopeWhere` (`internal/modules/employeedata/compensation.go`) mengubah batas
`c.end_date` menjadi `pay_periods.start_date - 7 hari` s.d. `pay_periods.end_date + 7 hari`.
Pemeriksaan penempatan karyawan (work history) tetap memakai `start_date` periode.
Karena daftar, kelompok, ekspor, dan cetak semua memakai `compContracts`, perubahan
ini otomatis berlaku di semuanya.

### Pengaturan halaman

- Offcanvas **Pengaturan** di halaman Kompensasi (pola `PeriodBoardSettingsOffcanvas`),
  berisi daftar baris `tahun` + `nominal gaji pokok` (tambah/ubah/hapus).
- Disimpan sebagai JSON di `system_settings` (`group = 'employees'`,
  `key = 'compensation_salary_settings'`) — tidak ada migrasi database.
- Endpoint baru:
  - `GET /api/v1/employees/compensation/settings` — izin `view compensations`.
  - `PUT /api/v1/employees/compensation/settings` — izin update
    `employee_compensations`.
- Validasi: `tahun` bilangan bulat wajar (2000–2100), unik; `nominal` angka ≥ 0.

### Perhitungan nominal

`compNominal` menerima konteks periode (`payPeriod`) dan `work_base_id`:

- Jika `period_month == 12` dan pengaturan punya entri `period_year + 1`, gaji pokok
  = nominal entri tersebut.
- Selain itu, gaji pokok = snapshot `GAJI_POKOK` periode/work base; bila tidak ada,
  fallback ke `salaryNominalAt` seperti sekarang.
- Tunjangan masa kerja tetap memakai `salaryNominalAt`.

Pemanggil yang punya periode terpilih (index, kelompok, ekspor, cetak) memakai
periode tersebut. Pemanggil tanpa periode (tab karyawan, mark-paid/unpaid)
menurunkan periode dari tanggal akhir kontrak.

## Non-goal

- Tidak mengubah perhitungan tunjangan masa kerja.
- Tidak mengubah statistik "Karyawan PKWT" (populasi work base).
- Tidak menambah tabel atau migrasi SQL.
