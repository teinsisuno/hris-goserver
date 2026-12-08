# Runbook Commissioning / Serah Terima Core

Dokumen ini menjelaskan cara memasang dan memakai fitur commissioning di aplikasi.

## 1. Prasyarat

- Database `hris_go` (atau salinan produksi) dapat diakses.
- Aplikasi sudah dibangun dengan kode yang memuat modul `internal/modules/commissioning`.
- User yang akan mengisi kolom Dev/HR sudah dibuat.

## 2. Migrasi dan seed

Jalankan sekali pada database tujuan:

```bash
mysql -h127.0.0.1 -uroot hris_go < scripts/2026-12-08-commissioning.sql
go run ./cmd/commissioning-seed
```

Hasil yang diharapkan:

```text
template=core v1 action=created id=... sections=16 items=338
```

Menjalankan seed lagi tidak menggandakan data; hasilnya `action=unchanged`.

Jika template diubah, naikkan `version` di
`internal/modules/commissioning/templates/core-v1.json`, lalu jalankan seed lagi.
Sesi lama tetap memakai snapshot versi lamanya.

## 3. Memberi akses

Buka **Settings → User Management → Role Permissions** (atau Hak Akses user).

| Peran | Resource | Scope |
|---|---|---|
| Pembuat sesi / admin commissioning | `commissioning` | V + C + U |
| Pemeriksa Dev | `commissioning_dev` | V + U |
| Pemeriksa HR | `commissioning_hr` | V + U |

- User Dev sebaiknya juga diberi `commissioning` V agar dapat membuka daftar sesi.
- User HR sebaiknya juga diberi `commissioning` V.
- Party user **tidak perlu** `admin.dashboard`; aplikasi mengarahkan mereka ke `/admin/commissioning` dan hanya menampilkan menu yang diizinkan.
- Superadmin selalu penuh dan boleh mengisi/menandatangani kedua pihak.
- Management hanya view-only.

## 4. Alur Dev

1. Buka menu **Commissioning**.
2. Klik **Buat Sesi**, pilih template, isi judul dan versi aplikasi.
3. Buka sesi; isi kolom **Dev** untuk setiap proses:
   - `Lulus` bila sesuai.
   - `Gagal` bila tidak sesuai; tambahkan temuan dengan prioritas, gejala, harapan, PIC, dan target.
   - `N/A` bila tidak berlaku; wajib catatan alasan.
4. Isi catatan bila perlu.
5. Jika ada temuan, perbaiki lalu ubah status temuan menjadi **Fixed**.
6. Setelah seluruh kolom Dev selesai dan tidak ada P0/P1 aktif, Dev dapat menandatangani.

## 5. Alur HR

1. Buka sesi yang sama.
2. Isi kolom **HR** satu per satu.
3. Untuk temuan yang sudah diperbaiki Dev, klik **Kelola temuan** lalu **Verifikasi**.
4. Jika perbaikan belum sesuai, kembalikan temuan ke **Open**.
5. Setelah seluruh kolom HR selesai dan gate siap, HR menandatangani.

## 6. Tanda tangan

- Tombol **Tanda Tangan Dev/HR** muncul hanya bila gate siap.
- Pilih **Gambar** (canvas) atau **Upload** (PNG/JPEG, maksimal 2 MB).
- Isi nama penandatangan dan centang pernyataan.
- Setelah tanda tangan pertama, item terkunci; pihak kedua tetap bisa menandatangani.
- Setelah kedua tanda tangan, sesi menjadi **Selesai** dan read-only.

## 7. Export

Dari halaman detail:

- **Export Excel** — ringkasan, checklist, temuan, dan tanda tangan.
- **Export PDF** — dokumen bertanda tangan; sesi yang belum selesai ditandai **DRAFT**.

Nama berkas memuat kode template, versi, dan tanggal.

## 8. Reopen

Hanya superadmin. Tombol **Reopen** meminta alasan, mencabut tanda tangan aktif,
dan mengembalikan sesi ke status berjalan. Tanda tangan lama tetap tersimpan
sebagai riwayat yang dicabut.

## 9. Gate dan arti status

Sebuah sesi bisa ditandatangani bila:

- Semua item sudah `Lulus` atau `N/A` untuk Dev dan HR.
- Tidak ada temuan P0/P1 yang belum `Verified` atau `Cancelled`.
- Setiap item `Gagal` punya minimal satu temuan aktif.

P2 boleh tetap terbuka dan tercantum di export sebagai risiko yang diterima.

## 10. Troubleshooting

| Gejala | Penyebab | Tindakan |
|---|---|---|
| Tombol tanda tangan tidak muncul | Gate belum siap, atau pihak tersebut sudah tanda tangan | Cek progress dan masalah gate di halaman detail |
| `409` saat mengubah item | Data berubah di tab/sesi lain | Muat ulang halaman; perubahan terbaru akan dipakai |
| `422` saat menyimpan temuan | Gejala kosong atau prioritas tidak valid | Isi gejala dan pilih P0/P1/P2 |
| Upload tanda tangan ditolak | Bukan PNG/JPEG atau lebih dari 2 MB | Perkecil gambar atau gambar ulang di canvas |
| Export PDF tidak memuat gambar | Tanda tangan belum tersimpan | Simpan tanda tangan terlebih dahulu |

## 11. Catatan

- Tanda tangan di fitur ini adalah bukti internal, bukan tanda tangan elektronik tersertifikasi (PSrE).
- Gambar tanda tangan disimpan di database, bukan di folder publik `/storage`.
- Setiap perubahan penting dicatat di `audit_logs` dengan `context='commissioning'`.
