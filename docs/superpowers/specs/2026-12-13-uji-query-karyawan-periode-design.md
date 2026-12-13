# Uji Query Karyawan Periode — Desain

Tanggal: 2026-12-13
Status: disetujui

## Tujuan

Menyediakan halaman **read-only** untuk membandingkan dua sumber penentuan
karyawan pada satu periode payroll:

1. **Hasil query kanonik** — karyawan yang aktif pada periode terpilih menurut
   `employee_work_histories`.
2. **Karyawan Periode** — isi `employee_period_members` untuk periode dan work
   base yang sama.

Halaman ini adalah alat uji, bukan tempat mengubah data. Tujuannya agar selisih
antara formula dan keanggotaan periode langsung terlihat sebelum formula itu
dipakai di semua halaman.

## Formula kanonik

Parameter: `P.start_date`, `P.end_date`, work base `W`.

### Aktif pada periode

Karyawan dianggap aktif bila ada baris riwayat kerja yang **beririsan** dengan
periode. HL tetap dihitung aktif; yang 0 adalah masa kerjanya.

```sql
EXISTS (
  SELECT 1 FROM employee_work_histories wh
  WHERE wh.employee_id = e.id
    AND wh.deleted_at IS NULL
    AND wh.work_base_id = W
    AND wh.start_date <= P.end_date
    AND (COALESCE(wh.actual_end, wh.end_date) IS NULL
         OR COALESCE(wh.actual_end, wh.end_date) >= P.start_date)
)
```

`NULL` pada `actual_end`/`end_date` berarti masih berjalan. `actual_end` dipakai
lebih dulu karena itu tanggal berhenti sebenarnya; `end_date` menjadi cadangan.

### Baris yang ditampilkan

Untuk tiap karyawan, tampilkan **baris terbaru yang beririsan** di work base
terpilih:

```sql
ORDER BY wh.start_date DESC, wh.id DESC
LIMIT 1
```

### Acuan masa kerja

Diambil dari baris yang ditampilkan:

```sql
CASE
  WHEN wh.contract_type = 'harian_lepas' THEN NULL
  ELSE COALESCE(wh.tenure_start_date, wh.start_date)
END
```

Contoh AMALIA ZAKIAH (NIP 4732): Mei/Juni aktif tetapi acuan kosong (HL);
Juli/Agustus acuan 2026-07-13; September kosong (HL); Oktober dan sesudahnya
2026-10-05.

### Karyawan Periode

```sql
SELECT e.id, e.name, e.nip
FROM employee_period_members m
JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
WHERE m.pay_period_id = P.id AND m.work_base_id = W
ORDER BY e.no_urut, e.name
```

## Halaman

- **Menu:** Data Karyawan → **Uji Query Periode**.
- **Route:** `/admin/employees/uji-periode`, izin `view employees`.
- **Kontrol atas:** dropdown **Work Base** dan dropdown **Periode**.
  Keduanya wajib; default work base pertama aktif dan periode yang mencakup
  hari ini.
- **Ringkasan:** jumlah aktif, jumlah anggota, hanya di query, hanya di
  Karyawan Periode, dan jumlah di keduanya.
- **Pencarian:** satu kotak di atas kedua tabel, memfilter keduanya berdasarkan
  nama atau NIP.
- **Dua tabel bersebelahan:**
  - Kiri — **Hasil Query Aktif**: NIP, Nama, Tipe Kontrak, Mulai, Berakhir,
    Acuan Masa Kerja. Selisih acuan HL ditampilkan `—`.
  - Kanan — **Karyawan Periode**: Nama, NIP.
- Baris yang tidak punya pasangan di tabel sebelah ditandai.
- Di layar sempit kedua tabel bertumpuk.
- Tanpa pagination: seluruh baris dimuat dan disaring di klien, karena halaman
  ini untuk membandingkan keseluruhan isi periode.

## Backend

Dua endpoint baru di modul `employees`, keduanya `RequireView("employees")`:

1. `GET /api/v1/employees/period-check/options`
   - `work_bases`: work base aktif (`id`, `code`, `name`).
   - `periods`: seluruh periode payroll (`id`, `name`, `period_code`,
     `start_date`, `end_date`), terbaru lebih dulu.
   - Dibuat terpisah agar halaman tidak bergantung pada izin payroll.

2. `GET /api/v1/employees/period-check?work_base_id=…&pay_period_id=…`
   - Validasi kedua ID; `422` bila kosong/tidak dikenal.
   - `data.period`, `data.work_base`, `data.active[]`, `data.members[]`.
   - `active[]`: `employee_id`, `employee_code`, `nip`, `name`,
     `contract_type`, `contract_type_label`, `start_date`, `end_date`,
     `tenure_start_date`, `work_base_id`.
   - `members[]`: `employee_id`, `employee_code`, `nip`, `name`.

Formula diletakkan di `internal/domain/period_employees.go` sebagai satu
sumber. Endpoint halaman uji memanggil fungsi itu, bukan menulis query sendiri.

## Pendekatan yang dipertimbangkan

1. **Builder predikat di `internal/domain` (dipilih).** Tanpa DDL, mudah dipakai
   ulang di query yang sudah ada, mudah dites, dan formula masih bisa
   diiterasi.
2. **SQL VIEW.** Sumber tunggal paling literal dan mudah diaudit manual, tetapi
   butuh DDL/migration di server dan lebih kaku saat formula berubah.
3. **Tabel snapshot materialized.** Cepat untuk payroll terkunci, tetapi butuh
   job/trigger dan berisiko data basi. Belum layak selama formula bergerak.

## Non-goals

- Belum mengubah halaman Daftar Karyawan, attendance, payroll, atau report.
- Belum menambah filter Karyawan Periode ke modul lain; itu pekerjaan terpisah
  setelah formula ini terbukti.
- Tidak menulis/mengubah `employee_period_members`.
- Tidak membuat halaman CRUD.

## Anti-goals

- Halaman uji tidak boleh mengubah data apa pun.
- Formula tidak boleh bergantung pada `periode_aktif`.
- Tabel kiri dan kanan tidak boleh memakai definisi karyawan yang berbeda.

## Testing

- Integration test Go (`HRIS_EMP_IT=1`) dengan fixture periode 2099:
  - HL di dalam periode → muncul aktif, acuan kosong.
  - PKWT setelah HL di dalam periode → acuan tanggal mulai PKWT.
  - Anggota periode yang tidak beririsan → muncul di tabel kanan saja.
  - Karyawan aktif yang belum menjadi anggota → muncul di tabel kiri saja.
  - Filter work base memisahkan karyawan antar buku.
- Manual: buka halaman, pilih work base dan Juli 2026, bandingkan AMALIA
  ZAKIAH dengan data riwayat kerjanya.

## Di luar dokumen ini

Setelah halaman uji menunjukkan formula benar, pekerjaan berikutnya adalah
memakai predikat yang sama di seluruh modul dan menambahkan filter
`employee_period_members` pada attendance, payroll, dan report.
