# Record gaji dipilih pada akhir periode — desain singkat

**Tanggal:** 2026-12-29

## Latar belakang

Periode gaji berjalan 25 s/d 24. Contoh: `Januari 2027` = 2026-12-25 → 2027-01-24
dengan `is_split = 1`, sehingga payroll menghasilkan segmen A (25–31 Des, target
periode Desember 2026) dan segmen B (1–24 Jan, target periode Januari 2027).

Record gaji karyawan `EMP260012`:

- id 12, `effective_date = 2026-01-01`, gaji pokok 2.595.368, insentif 0
- id 228, `effective_date = 2027-01-01`, gaji pokok 3.254.225, insentif 381.058

Semua pembaca nilai gaji memilih record dengan syarat
`effective_date <= period.start_date`. Untuk segmen B, target periodenya
Januari 2027 yang `start_date`-nya 2026-12-25, sehingga record 2027-01-01 tidak
pernah terpilih — segmen A dan B sama-sama memakai record 2026, dan insentif
381.058 tidak muncul.

## Keputusan

1. Record gaji untuk satu periode dipilih dengan batas **`period.end_date`**
   (fallback ke `start_date` bila `end_date` kosong). Untuk split period,
   target periode tiap segmen sudah berbeda bulan (A → Desember, B → Januari),
   sehingga A memakai record 2026 dan B memakai record 2027 tanpa logika
   tambahan.
2. Berlaku di semua pembaca: `payroll/readservice` (`SalaryValuesBatch`,
   `SalaryRecordID`), snapshot Karyawan Periode (`buildSalarySnapshots`),
   fallback live papan periode (`groupingPeriod`), dan export hak komponen.
3. `salaryNominalAt` (kontrak/kompensasi) memakai tanggal yang diminta
   (`date`), bukan `period.start_date`, karena nilainya diminta per tanggal
   tertentu.
4. Papan Karyawan Periode untuk periode split menampilkan nilai record akhir
   periode (Januari 2027 → gaji 2027 + insentif 381.058).

## Non-goal

- Tidak mengubah formula payroll, mapping `PREMI + INSENTIF → premi`, atau
  skema database.
- Tidak memprorasi perubahan gaji di tengah periode non-split; periode yang
  membutuhkan pemisahan tetap memakai `pay_periods.is_split`.

## Dampak data

Setelah kode terpasang: klik **Update Data** untuk Januari 2027 (snapshot board)
dan jalankan ulang **Hitung Uang Makan & Lembur** Januari 2027. Payroll Januari
2027 masih on-the-fly sehingga otomatis benar.
