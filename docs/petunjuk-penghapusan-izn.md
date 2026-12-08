# Petunjuk Penghapusan Tipe Izin Duplikat `IZN`

Dokumen ini menjelaskan cara menghapus tipe izin duplikat **`IZN` (Izin)** dan
menggabungkan seluruh datanya ke **`ITM` (Izin Tidak Masuk)**.

Berlaku untuk database `hris_go`. Skrip migrasi: `scripts/2026-12-08-merge-izn-into-itm.sql`.

---

## 1. Ringkasan keputusan

- `IZN` dihapus (soft-delete) dan tidak boleh dipakai lagi.
- `ITM` dipertahankan sebagai satu-satunya tipe "Izin Tidak Masuk".
- `ITM` **tidak punya kuota/saldo** (`balance_type = none`), tetapi **mengurangi kehadiran**
  karena kategorinya `permit`.
- Policy kuota ITM 3 hari ("Kebijakan Izin Pribadi") dinonaktifkan karena tidak relevan.

---

## 2. Kondisi data saat migrasi

| Data | Jumlah | Perlakuan |
|---|---:|---|
| `leave_types` `IZN` (id 14) | 1 | soft-delete (`deleted_at`, `is_active = 0`) |
| `leave_types` `ITM` (id 10) | 1 | `balance_type` diubah `decrement` → `none` |
| `leave_policies` milik ITM | 1 | soft-delete |
| `leave_requests` memakai IZN | 347 | `leave_type_id` → ITM |
| `employee_leaves` (ledger) memakai IZN | 346 | `leave_type_id` → ITM |
| `att_prepares.status = 'izn'` | 44 | diubah menjadi `itm` |
| `sch_employee_shift_rosters.external_code = 'IZN'` | 22 | diubah menjadi `ITM` |

Karena ITM `none`, baris ledger historis hasil penggabungan **tidak dihitung
sebagai saldo** — sama seperti perilaku IZN sebelumnya. Saldo cuti tidak berubah.

---

## 3. Prasyarat

- Akses ke database target (`mysql`).
- Akses tulis ke direktori `scripts/` dan `tmpx/` (untuk backup).
- Pastikan tidak ada proses impor cuti yang sedang berjalan.
- Pastikan kode `ITM` ada dan `IZN` masih ada (belum dihapus) sebelum migrasi.
  Skrip aman dijalankan ulang (idempotent), tetapi verifikasi tetap wajib.

Cek cepat:

```sql
SELECT id, code, name, balance_type, is_active, deleted_at
FROM leave_types
WHERE code IN ('ITM', 'IZN');
```

---

## 4. Langkah eksekusi

### Langkah 1 — Backup baris terdampak

```bash
mkdir -p tmpx/izn-merge-$(date +%Y%m%d)
DUMP=mysqldump
DB="-h 127.0.0.1 -P 3306 -u root hris_go"

$DUMP $DB --no-create-info --skip-triggers --compact --where="leave_type_id=14" leave_requests                > tmpx/izn-merge-$(date +%Y%m%d)/leave_requests.sql
$DUMP $DB --no-create-info --skip-triggers --compact --where="leave_type_id=14" employee_leaves               > tmpx/izn-merge-$(date +%Y%m%d)/employee_leaves.sql
$DUMP $DB --no-create-info --skip-triggers --compact --where="status='izn'"     att_prepares                  > tmpx/izn-merge-$(date +%Y%m%d)/att_prepares.sql
$DUMP $DB --no-create-info --skip-triggers --compact --where="external_code='IZN'" sch_employee_shift_rosters > tmpx/izn-merge-$(date +%Y%m%d)/sch_employee_shift_rosters.sql
$DUMP $DB --no-create-info --skip-triggers --compact --where="id IN (10,14)"    leave_types                   > tmpx/izn-merge-$(date +%Y%m%d)/leave_types.sql
$DUMP $DB --no-create-info --skip-triggers --compact --where="leave_type_id=10" leave_policies                > tmpx/izn-merge-$(date +%Y%m%d)/leave_policies.sql
```

### Langkah 2 — Jalankan migrasi

```bash
mysql -h 127.0.0.1 -P 3306 -u root hris_go < scripts/2026-12-08-merge-izn-into-itm.sql
```

Skrip berjalan dalam satu transaksi:

1. `ITM.balance_type` → `none`.
2. Policy ITM di-soft-delete.
3. `leave_requests` dan `employee_leaves` IZN → ITM.
4. `att_prepares.status` dan `sch_employee_shift_rosters.external_code` disamakan.
5. `IZN` di-soft-delete hanya setelah tidak ada referensi tersisa.

### Langkah 3 — Verifikasi

Keluaran skrip harus menunjukkan:

```
1. IZN still active ......................... 0
2. leave_requests ........................... 0
   employee_leaves .......................... 0
   leave_policies ........................... 0
   att_prepares ............................. 0
   sch_employee_shift_rosters ............... 0
3. leave_types:
   ITM  Izin Tidak Masuk  none  aktif
   IZN  Izin              none  nonaktif (deleted_at terisi)
4. leave_requests memakai ITM ............... 347
   employee_leaves memakai ITM .............. 346
```

Query verifikasi tambahan:

```sql
-- Tidak ada kode tipe aktif yang duplikat
SELECT code, COUNT(*) AS c
FROM leave_types
WHERE deleted_at IS NULL
GROUP BY code
HAVING c > 1;

-- Policy ITM sudah tidak aktif
SELECT COUNT(*) AS active_policies
FROM leave_policies
WHERE leave_type_id = (SELECT id FROM leave_types WHERE code = 'ITM')
  AND deleted_at IS NULL;

-- Status attendance dan roster sudah memakai ITM
SELECT 'att_prepares' AS tabel, COUNT(*) AS baris FROM att_prepares WHERE status = 'izn'
UNION ALL
SELECT 'roster', COUNT(*) FROM sch_employee_shift_rosters WHERE external_code = 'IZN';
```

### Langkah 4 — Cek di aplikasi

1. Buka **Pengaturan → Jenis Cuti**. `IZN` harus hilang dari daftar.
2. Buka halaman pengajuan cuti (`/admin/leave/requests?tab=BASE-01`).
   Pengajuan lama harus tampil sebagai **Izin Tidak Masuk (ITM)**.
3. Buka saldo cuti. ITM tidak boleh muncul sebagai jenis berkuota.
4. Buka rekap/atribusi kehadiran. Hari izin tetap tercatat mengurangi kehadiran.

### Langkah 5 — Deploy kode pendukung

Perubahan kode yang menyertai migrasi:

| File | Perubahan |
|---|---|
| `internal/modules/leave/import.go` | alias impor `IZN` → `ITM`, agar file impor lama tidak gagal |
| `internal/modules/reports/service.go` | status `itm` ikut dikecualikan dari hitungan hari aktif laporan lembur/uang makan |

Deploy ulang service setelah perubahan kode diterapkan.

---

## 5. Rollback

Rollback hanya diperlukan bila verifikasi gagal. Urutan restore (setelah
mengembalikan tipe terlebih dahulu):

```bash
DIR=tmpx/izn-merge-YYYYMMDD
mysql ... hris_go < $DIR/leave_types.sql
mysql ... hris_go < $DIR/leave_policies.sql
mysql ... hris_go < $DIR/leave_requests.sql
mysql ... hris_go < $DIR/employee_leaves.sql
mysql ... hris_go < $DIR/att_prepares.sql
mysql ... hris_go < $DIR/sch_employee_shift_rosters.sql
```

Catatan: dump menggunakan `--no-create-info`; restore akan menimpa baris dengan
primary key yang sama. Pastikan tidak ada penulisan baru ke tabel terkait
selama rollback.

---

## 6. Larangan & catatan operasional

- **Jangan hard-delete** baris `IZN`. Biarkan sebagai soft-delete untuk jejak audit.
- **Jangan membuat ulang** jenis cuti dengan kode `IZN` atau `IZIN`.
  Gunakan `ITM` untuk semua izin tidak masuk.
- Impor cuti lama yang memakai kode `IZN` sekarang otomatis dipetakan ke `ITM`
  melalui alias di `internal/modules/leave/import.go`.
- `ITM` memiliki `is_paid = 0` dan `affects_monthly_worker = 1`, sehingga tetap
  memengaruhi potongan kehadiran/gaji bulanan sesuai aturan yang berlaku.
- Bila ingin memberi kuota pada suatu izin, buat **jenis cuti baru** dengan
  `balance_type = decrement` + policy; jangan mengubah ITM.
