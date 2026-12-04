# Daftar Karyawan — Dropdown Periode Payroll

Tanggal: 2026-12-04
Status: menunggu persetujuan

## Tujuan

Halaman **Daftar Karyawan** punya dropdown periode payroll. Status **Aktif** di
halaman ini tidak lagi dibaca dari keanggotaan **Karyawan Periode**
(`employee_period_members`, keputusan 18 Nov 2026), melainkan dari riwayat kerja
(`employee_work_histories`) yang beririsan dengan periode payroll terpilih.

## Aturan aktif (final)

Untuk periode payroll `P` dan tab work base `W`, karyawan dianggap **aktif** bila
ada baris `employee_work_histories wh` dengan:

- `wh.employee_id = employees.id`
- `wh.deleted_at IS NULL`
- `wh.work_base_id = W`
- `wh.periode_aktif = 1`
- `wh.start_date <= P.end_date`
- `wh.end_date IS NULL OR wh.end_date >= P.start_date`

Ini aturan **beririsan** (overlap). Tidak ada tambahan toleransi 5 hari.

## Cakupan

Hanya halaman Daftar Karyawan dan endpoint yang dipakainya:

- `GET /api/v1/employees`
- `GET /api/v1/employees/stats`
- `GET /api/v1/employees/export`

Definisi Karyawan Periode di modul gaji, absensi, cuti, kasbon, dan dashboard
**tidak berubah**.

## Backend

- `listFilters` menerima parameter baru `pay_period_id`; divalidasi harus ada di
  `pay_periods` (`deleted_at IS NULL`).
- `applyFilters`:
  - `is_active` dikirim **dan** `pay_period_id` valid → predicate `EXISTS` di atas.
  - `is_active=0` → `NOT EXISTS` predicate yang sama.
  - `pay_period_id` tidak dikirim → perilaku lama (anggota Karyawan Periode),
    supaya pemanggil lain tidak berubah.
- `stats` dan `export` otomatis ikut karena memakai `applyFilters`.
- `meta.membership` tetap dikirim (kompatibilitas), tetapi halaman tidak lagi
  memakainya.
- Parameter `work_base_id` tetap memakai penempatan terakhir seperti sekarang;
  predikat aktif menambahkan syarat work base + periode.

## Frontend

- `Pages/Admin/Employees/Karyawan/Index.vue`
  - Muat `GET /api/v1/payroll/periods`.
  - Periode terpilih hidup di URL: `?period=PAY-YYYY-MM` (kode periode), seperti
    `?tab=CODE`.
  - Default: periode yang mencakup hari ini, lalu periode terakhir dengan
    `start_date <= hari ini`, lalu periode pertama.
  - Dropdown ditempatkan di toolbar kepala halaman, hanya tampil saat tab work
    base aktif (bukan Employee Placement).
  - Kirim `payPeriodId` ke grid dan modal export.
- `WorkBaseEmployeeGrid.vue`
  - Prop baru `payPeriodId`; disertakan di parameter list dan stats.
  - Default filter status tetap **Aktif**.
  - Label filter: "Aktif di periode ini" / "Tidak aktif di periode ini" / "Semua".
  - Hapus kartu alert Karyawan Periode dan state `membership` (tidak relevan lagi).
- `ExportModal.vue`
  - Prop baru `payPeriodId`; sertakan `pay_period_id` di parameter export.
  - Label "Keaktifan di periode payroll".
- Bila belum ada periode payroll: dropdown nonaktif, `pay_period_id` tidak
  dikirim, perilaku lama (membership) tetap berjalan.

## Konsekuensi yang disadari

- Hanya baris `periode_aktif = 1` yang dinilai. Karyawan yang punya baris kerja
  baru sesudah periode terpilih (ganti kontrak/penempatan) tidak muncul di
  periode lama, karena baris lamanya bukan `periode_aktif` lagi.
- "Semua" berarti semua penempatan di work base, tanpa saringan periode;
  periode hanya memengaruhi pilihan Aktif / Tidak aktif.
- Karyawan yang sudah resign tetap punya baris terakhir `periode_aktif = 1`,
  jadi bisa muncul sebagai aktif pada periode saat ia memang masih bekerja
  (sesuai `end_date`).

## Non-goals

- Mengubah definisi Karyawan Periode di modul lain.
- Toleransi 5 hari atau aturan "patokan start_date + 5".

## Testing

- Integration test (`HRIS_EMP_IT=1`) dengan work base, pay period, employee, dan
  work history sementara:
  - `end_date` di dalam periode → masuk saat `is_active=1`.
  - `start_date` setelah `P.end_date` → tidak masuk.
  - `periode_aktif=0` → tidak masuk.
  - tanpa `pay_period_id` → perilaku lama.
- Manual: dropdown default benar, ganti periode memuat ulang daftar + kartu
  statistik, export dengan filter aktif mengikuti periode.
