# Export Daftar Karyawan — Satu Sheet, Rapi, Tetap Bisa Diimpor

Tanggal: 2026-12-04
Status: menunggu persetujuan

## Tujuan dan alasan

Export di `/admin/employees/daftar-karyawan` (`GET /api/v1/employees/export`)
menghasilkan satu berkas Excel 30 kolom (A–AD) yang mengikuti template impor.
File itu masih polos dan kolom **NIP memakai `employee_code`**, padahal importer
memetakan kolom "NIP" ke `employees.nip`. Pemilik ingin hasil yang rapi, layak
dijadikan laporan dan dicetak, **tetapi tetap bisa diimpor ulang**.

## Sasaran

- Kolom **NIP** berisi `employees.nip`; bila NULL/kosong, sel dibiarkan kosong.
- Tetap **satu sheet** dan tetap dapat diimpor ulang tanpa mengubah pengaturan
  impor (header baris 1, 30 kolom A–AD, urutan dan nama kolom sama).
- Tampilan rapi untuk dibaca dan dicetak: header berwarna, border, lebar kolom,
  freeze, autofilter, format angka, dan pengaturan cetak.

## Non-sasaran

- Tidak menambah/menghapus/mengurutkan ulang kolom.
- Tidak menambah baris judul atau baris ringkasan di dalam grid data.
- Tidak menambah sheet kedua.
- Tidak mengubah logika impor, isi tanggal, atau sumber data lain.
- Tidak mengisi kolom SHIFT (importer tidak memiliki field shift).

## Anti-sasaran

- Berkas yang gagal diimpor ulang karena header bergeser.
- NIP diam-diam diisi `employee_code` saat `nip` kosong.

## Batasan teknis

- Importer membaca **sheet pertama** dan header pada **baris 1** (default
  `HeaderRow: 1`); sel yang dihitung adalah nilai sel, bukan gaya.
- Freeze, autofilter, lebar kolom, format angka, page setup, serta header/footer
  cetak tidak mengubah nilai sel, sehingga aman untuk impor.
- Format teks diperlukan agar NIP/NIK/nomor rekening berawalan nol tidak
  berubah menjadi angka.

## Pendekatan yang dipilih

**Satu sheet dengan styling + pengaturan cetak** (dipilih pemilik). Alternatif
dua sheet atau dua berkas ditolak karena permintaannya satu sheet dan satu
berkas.

## Keputusan desain

1. `values[0] = row.Nip.String` bila `row.Nip.Valid`, selain itu kosong.
2. Kolom A (NIP) ditambahkan ke kolom berformat teks, bersama D (NIK),
   R (nomor rekening), AB (BPJS TK), AC (BPJS KS).
3. Header baris 1: bold, teks putih, latar biru gelap, rata tengah, wrap,
   border tipis. Baris data: border tipis, tinggi baris otomatis.
4. Lebar kolom disesuaikan per jenis isi (NIP/NIK/rekening lebih lebar,
   alamat paling lebar, tanggal cukup).
5. Freeze di `A2`; autofilter `A1:AD<baris terakhir>`.
6. Format angka `#,##0` untuk GAJI POKOK, PREMI, TUNJANGAN (K–M).
7. Page setup: A4 landscape, fit-to-width 1 halaman, margin wajar,
   `PrintTitleRows = 1:1`, print area A1:AD<baris terakhir>.
8. Tanpa judul/label tambahan di sheet maupun header cetak. Footer cetak
   (tanpa menambah baris): kiri tanggal cetak, kanan "Halaman &P dari &N".
9. Isi sel lain tidak berubah (tanggal tetap `YYYY-MM-DD`), sehingga hasil
   impor tetap sama seperti sekarang.

## Testing

- Test integrasi baru (env `HRIS_EMP_IT=1`): seed dua karyawan pada satu work
  base — satu dengan `nip` berbeda dari `employee_code`, satu `nip` NULL —
  panggil handler export, buka xlsx dengan excelize, lalu pastikan:
  - hanya satu sheet dan header baris 1 sama dengan `exportHeaders`;
  - sel NIP = `employees.nip`, dan kosong untuk yang NULL;
  - freeze pane, autofilter, dan page setup (landscape, fit-to-width,
    print title row) terpasang.
- Test lama `GET /api/v1/employees/export` tetap lolos.

## Yang diserahkan ke pelaksana

- Nilai warna/lebar kolom persis (cukup wajar dan konsisten).
- Teks footer cetak (tanggal + nomor halaman).
- Apakah `row.Nip` kosong tetapi `employee_code` ada perlu penanda khusus —
  keputusan: tidak, biarkan kosong sesuai permintaan.
