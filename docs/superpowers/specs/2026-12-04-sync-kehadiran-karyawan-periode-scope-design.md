# Sync Kehadiran — Karyawan & Statistik Dibatasi Karyawan Periode

Tanggal: 2026-12-04
Status: menunggu persetujuan

## Tujuan

Di `/admin/attendance/sync`, daftar karyawan yang tampil dan kartu statistik
hanya boleh memuat **anggota Karyawan Periode** (`employee_period_members`)
untuk **periode yang dipilih × work base yang dipilih**.

Saat ini daftar karyawan diambil dari `/api/v1/employees` dengan filter
**riwayat penempatan** (`employee_work_histories`), sehingga karyawan yang
punya penempatan di buku itu tetapi bukan anggota Karyawan Periode tetap
muncul (dengan sel kosong). Statistik dari `att_prepares` juga belum dibatasi
keanggotaan, sehingga baris lama karyawan yang sudah keluar dari periode masih
ikut terhitung.

## Goals

- Baris karyawan di halaman sync = irisan `employee_period_members` untuk
  `pay_period_id` terpilih dan `work_base_id` aktif.
- Filter group/tab tetap bekerja, tetapi hanya sebagai **irisan**: anggota
  group yang bukan anggota Karyawan Periode tidak muncul.
- Kartu statistik (Total, Hadir, Absen, Cuti/Izin/Sakit, Belum Lengkap,
  Terkunci) hanya menghitung baris `att_prepares` milik anggota periode
  tersebut.
- Halaman lain yang memakai `/api/v1/employees` dan `/prepare/*` tidak berubah
  perilakunya.

## Non-goals

- Tidak mengubah isi/semantik `att_prepares` maupun proses Sync.
- Tidak mengubah `att_manual_detect`, Manual Sync, atau Push Prepare.
- Tidak memindahkan filter group ke server untuk endpoint karyawan (filter
  lokal tetap, karena daftar dasarnya sudah terbatas keanggotaan).
- Tidak mengubah arti kartu statistik: tetap menghitung **baris karyawan-hari**,
  bukan jumlah karyawan unik.
- Tidak mengubah parameter `pay_period_id`/`is_active` yang sudah ada
  (keduanya memakai `employee_work_histories.periode_aktif`, bukan keanggotaan).

## Pendekatan

Dua opsi dipertimbangkan:

1. **Parameter `period_id` di backend (dipilih).** Endpoint karyawan dan
   prepare menerima `period_id` opsional dan menyaring lewat
   `employee_period_members`. Aturan tetap satu tempat di server; daftar,
   sel data, dan statistik pasti konsisten; modal audit yang memakai helper
   karyawan yang sama ikut benar.
2. Daftar memakai `/attendance/manual-sync/employees` dan statistik dihitung
   di frontend. Ditolak: endpoint itu dirancang untuk modal (wajib work base,
   tidak mendukung mode semua buku, field minim), dan logika statistik
   (terutama hitungan cuti) akan terduplikasi di frontend.

## Desain

### Backend — `GET /api/v1/employees`

- Tambah query param opsional `period_id` (int64) di `listFilters`.
- Validasi: bila `period_id` dikirim dan bukan id `pay_periods` yang valid →
  `422` dengan pesan field `period_id` (pola `pay_period_id` yang sudah ada).
- Bila `period_id` terisi, `applyFilters` memakai predikat:

  ```sql
  EXISTS (SELECT 1 FROM employee_period_members m
          WHERE m.employee_id = employees.id AND m.pay_period_id = ?)
  ```

  dan menambahkan `AND m.work_base_id = ?` bila `work_base_id > 0`
  (mode `all_work_bases=1` → tanpa kerja work base).
- Bila `period_id` terisi, **filter penempatan** (`scopeByPlacement`) tidak
  dipakai, agar anggota periode yang riwayat penempatannya tidak beririsan
  tidak ikut terpotong. Syarat validasi `work_base_id`/`all_work_bases` tetap
  seperti sekarang.
- `period_id` kosong → perilaku lama tidak berubah.

### Backend — `GET /attendance/prepare/list` dan `GET /attendance/prepare/stats`

- Keduanya menerima `period_id` opsional.
- Bila terisi, tambahkan predikat pada `p.employee_id`:

  ```sql
  EXISTS (SELECT 1 FROM employee_period_members m
          WHERE m.employee_id = p.employee_id AND m.pay_period_id = ?)
  ```

  plus `AND m.work_base_id = ?` bila `work_base_id > 0`.
- Bila `period_id` terisi, predikat work base berbasis
  `employee_work_histories` **diganti** predikat keanggotaan di atas (bukan
  ditambahkan), sehingga anggota periode tidak terpotong oleh riwayat
  penempatan.
- `period_id` tidak valid → `422`.
- Filter `group_codes[]` yang sudah ada tetap berlaku dan otomatis menjadi
  irisan dengan keanggotaan.
- Bila `period_id` kosong → perilaku lama tidak berubah.
- Logika penyusunan predikat dibagi lewat satu helper kecil agar list dan
  stats tidak menyalin kode.

### Frontend — `web/src/Pages/Admin/Attendance/SyncKehadiran.vue`

- `fetchEmployeesForRange(start, end)` menerima `periodId`; panggilan
  `/api/v1/employees` menambahkan `period_id` bila id periode valid.
- `scopedParams(start, end)` menambahkan `period_id` dari periode terpilih;
  otomatis ikut terkirim ke `/prepare/list` dan `/prepare/stats`.
- Bila tidak ada periode terpilih (mis. daftar `pay_periods` kosong dan
  fallback ke bulan berjalan), `period_id` tidak dikirim → perilaku lama.
- Tidak ada perubahan template; `filteredEmployees` dan `statsCards` tetap.

### Perilaku yang diharapkan

- Karyawan punya penempatan di buku tetapi tidak ada di `employee_period_members`
  → tidak tampil dan tidak dihitung.
- Anggota group yang bukan anggota periode → tersaring oleh filter group lokal
  karena tidak ada di daftar dasar.
- Anggota periode yang belum punya roster/`att_prepares` → tetap tampil
  sebagai baris (sel kosong), sama seperti perilaku sync saat ini.
- Modal audit memakai `fetchEmployees` yang sama → ikut hanya anggota periode.

## Testing

- Integration test `employees` (gate `HRIS_EMP_IT=1`): seed dua karyawan dengan
  riwayat penempatan overlap; hanya yang punya baris `employee_period_members`
  untuk periode+buku yang muncul. Varian `all_work_bases=1` hanya menyaring
  periode. `period_id` tidak valid → 422.
- Integration test `attendance` (gate `HRIS_ATT_IT=1`): seed `att_prepares`
  untuk satu anggota dan satu non-anggota; `stats` dan `list` dengan
  `period_id` hanya menghitung/menampilkan anggota. Varian `group_codes[]`
  mempersempit ke irisan group × keanggotaan.
- `go build ./...`, `go test ./internal/modules/employees ./internal/modules/attendance`
  (unit), dan build frontend.

## Yang diserahkan ke builder

- Nama/letak helper predikat keanggotaan bersama di paket attendance.
- Detail seed test dan nama test.
