# Checklist Commissioning / Serah Terima Fungsional — Core

**Tanggal:** 8 Desember 2026
**Lingkup:** Aplikasi **Core** saja (Admin). Supervisor, desktop offline, dan Fase 2 **di luar** checklist ini.
**Sifat:** checklist fungsional per **menu → halaman → proses**, untuk uji terima aplikasi sebelum digunakan pertama kali dan untuk mengisi data historis (backfill).
**Peserta:** Dev (tim implementasi) dan HR (pemilik proses bisnis).

> **Aplikasi:** checklist ini dapat dijalankan dari menu **Commissioning** di aplikasi. Panduan pemasangan, akses, tanda tangan, dan export ada di [`docs/commissioning-runbook.md`](commissioning-runbook.md).
>
> **Cara pakai:** Dev menguji di lingkungan uji dan mencentang kolom `dev`. HR mengulang proses yang sama dengan data salinan produksi dan mencentang kolom `HR`. Proses dianggap **diterima** hanya bila kedua kolom tercentang. Setiap kegagalan/ketidaksesuaian ditulis di kolom **Koreksi dan perbaikan** dengan nomor temuan, prioritas, PIC, dan target perbaikan.

---

## 0. Aturan dan definisi

| Istilah | Arti |
|---|---|
| **Dev** | Tim implementasi memverifikasi fungsi, validasi, pesan error, dan integritas data di lingkungan uji. |
| **HR** | Pengguna memverifikasi bahwa proses sesuai kebijakan dan hasilnya dapat dipakai untuk operasional. |
| **Backfill** | Mengisi data historis (master, transaksi, saldo, payroll) agar aplikasi dapat menampilkan dan menghitung periode lampau. |
| **P0** | Tidak bisa lanjut commissioning: data salah, proses inti gagal, atau kehilangan data. |
| **P1** | Harus diperbaiki sebelum serah terima; ada pekerjaan yang terhambat. |
| **P2** | Boleh menyusul; ada workaround dan dicatat. |
| **`-`** | Tidak berlaku untuk peran/halaman tersebut. |

**Aturan pengisian kolom koreksi:**

| Kolom | Isi |
|---|---|
| No. temuan | `K-001`, `K-002`, … |
| Prioritas | `P0` / `P1` / `P2` |
| Halaman/proses | Nomor checklist, mis. `7.2` |
| Gejala | Apa yang terjadi vs yang diharapkan |
| PIC | Nama penanggung jawab |
| Target | Tanggal target perbaikan |
| Status | `Open` / `Fixed` / `Verified` |

---

## 1. Skenario data commissioning

Gunakan **salinan database produksi** atau database uji yang setara. Jangan memakai database live.

| Kebutuhan | Skenario minimum |
|---|---|
| Cabang | 1 instance = 1 cabang. |
| Work base | Minimal **2 work base** agar filter dan tab work base teruji. |
| Periode | 1 periode **historis tertutup**, 1 periode **berjalan**, 1 periode **mendatang**. |
| Karyawan | Karyawan aktif, karyawan baru masuk, karyawan keluar, karyawan mutasi, karyawan kontrak berakhir, karyawan titipan, karyawan extra. |
| Cuti | Cuti tahunan, izin, sakit, cuti khusus, cuti bersama; satu pengajuan disetujui, satu ditolak, satu dibatalkan. |
| Kehadiran | Minimal satu periode dengan log fingerprint, lembur, uang makan, cuti, dan hari libur. |
| Payroll | Satu periode yang sudah final/locked, satu periode draft, satu THR. |
| BPJS/PPh | Peserta BPJS TK/KES/Pensiun, PPh gross/net/DTP, satu non-karyawan. |
| Kasbon | Satu kasbon berjalan dan satu kasbon lunas. |
| Peran | superadmin, hrmanager, management (view-only), user V-only, user tanpa akses modul. |

---

## 2. Urutan commissioning yang disarankan

Checklist disusun mengikuti menu, tetapi eksekusi pertama kali sebaiknya mengikuti urutan dependency berikut.

| Urutan | Tahap | Menu terkait |
|---:|---|---|
| 1 | Siapkan perusahaan, work base, departemen, jabatan | Perusahaan |
| 2 | Siapkan pengguna, role, dan V/C/U/D | Settings → User Management |
| 3 | Siapkan data master dan kebijakan | Data Master, Pengaturan Cuti, Konfigurasi Payroll/BPJS/PPh |
| 4 | Isi master karyawan dan riwayat | Data Karyawan |
| 5 | Siapkan pola kerja, shift, kalender | Jadwal Kerja |
| 6 | Isi kasbon, cuti, kehadiran historis | Kasbon, Pengelolaan Cuti, Kehadiran |
| 7 | Hitung BPJS, PPh, non-karyawan | BPJS, PPh 21, Non Karyawan |
| 8 | Jalankan payroll periode historis dan berjalan | Payroll |
| 9 | Verifikasi laporan dan statistik | Laporan |
| 10 | Uji end-to-end, rekonsiliasi, dan serah terima | Lintas menu |

---

## 3. Checklist per menu

### 1. Dashboard

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **1** | **Dashboard** | | | |
| 1.1 | **Login dan akses** | | | |
| | - Login sebagai superadmin dan masuk ke Dashboard Admin | [ ] | [ ] | |
| | - Login sebagai hrmanager dan melihat menu sesuai izin | [ ] | [ ] | |
| | - Login sebagai management: dashboard tampil, tombol mutasi disabled | [ ] | [ ] | |
| | - Login sebagai user V-only: hanya halaman yang diizinkan yang tampil | [ ] | [ ] | |
| | - Login sebagai user tanpa akses modul: menu dan route ditolak dengan pesan jelas | [ ] | [ ] | |
| | - Logout dan logout semua perangkat | [ ] | [ ] | |
| 1.2 | **Dashboard Admin** | | | |
| | - Muat dashboard dan klik Refresh | [ ] | [ ] | |
| | - Cek kartu statistik: jumlah karyawan, cuti/izin periode, total payroll, kontrak berakhir, grafik 6 periode | [ ] | [ ] | |
| | - Buka tautan Statistik dari dashboard | [ ] | [ ] | |
| | - **Backfill:** setelah data historis diisi, angka dashboard berubah sesuai periode dan work base | [ ] | [ ] | |
| | - Bandingkan angka dashboard dengan laporan/sumber data | [ ] | [ ] | |
| 1.3 | **Notifikasi** | | | |
| | - Buka halaman notifikasi, tandai satu dibaca, tandai semua dibaca | [ ] | [ ] | |
| | - Notifikasi kontrak berakhir/pengajuan cuti muncul untuk penerima yang benar | [ ] | [ ] | |

---

### 2. Data Master

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **2** | **Data Master** | | | |
| 2.1 | **Pengaturan Cuti** | | | |
| | - Tambah, ubah, dan hapus **tipe cuti** (kategori cuti/izin/sakit/khusus, tipe saldo, dibayar, lampiran) | [ ] | [ ] | |
| | - Tambah, ubah, dan hapus **kebijakan cuti** (kuota, gender, masa kerja, carry forward, kedaluwarsa) | [ ] | [ ] | |
| | - Tambah, ubah, dan hapus **periode cuti** (tanggal mulai/selesai, status, carry forward) | [ ] | [ ] | |
| | - Atur format nomor dokumen, aturan lampiran, kalender, dan pengaturan modul cuti | [ ] | [ ] | |
| | - Validasi: kode tipe unik, tipe izin/sakit/khusus tersimpan benar, tipe non-kuota tidak memotong saldo | [ ] | [ ] | |
| | - **Backfill:** buat periode cuti historis dan kebijakan yang berlaku pada periode tersebut | [ ] | [ ] | |
| | - **Backfill:** siapkan saldo awal/opening balance karyawan untuk periode lampau | [ ] | [ ] | |
| 2.2 | **Konstanta** | | | |
| | - Tambah keluarga kode, tambah/ubah/hapus kode eksternal shift | [ ] | [ ] | |
| | - Cari/filter dan Refresh daftar konstanta | [ ] | [ ] | |
| | - **Backfill:** impor kode eksternal dari mesin fingerprint/legacy | [ ] | [ ] | |
| | - Validasi: kode yang dipakai mesin fingerprint tidak berubah makna | [ ] | [ ] | |
| 2.3 | **Konstanta Sistem** | | | |
| | - Lihat grup konstanta sistem dan tambah/ubah/hapus nilai | [ ] | [ ] | |
| | - Refresh dan cari nilai | [ ] | [ ] | |
| | - **Backfill:** samakan nilai sistem (agama, pendidikan, status, jenis kelamin, dan sejenisnya) dengan data lama | [ ] | [ ] | |

---

### 3. Perusahaan

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **3** | **Perusahaan** | | | |
| 3.1 | **Profil Perusahaan** | | | |
| | - Ubah identitas perusahaan, alamat, kontak, NPWP, logo, dan tanda tangan | [ ] | [ ] | |
| | - Simpan profil dan hapus tanda tangan | [ ] | [ ] | |
| | - Pastikan nama/logo/tanda tangan muncul di slip, kontrak, dan laporan | [ ] | [ ] | |
| | - **Backfill:** samakan profil dengan dokumen resmi yang berlaku | [ ] | [ ] | |
| 3.2 | **Work Base** | | | |
| | - Tambah work base, tambah lokasi/titik, ubah, dan Refresh | [ ] | [ ] | |
| | - Aktifkan/nonaktifkan work base; pastikan kode `BASE-xx` benar | [ ] | [ ] | |
| | - **Backfill:** buat seluruh work base dan titik lokasi yang sudah ada | [ ] | [ ] | |
| | - Validasi: work base muncul di filter karyawan, absensi, cuti, payroll, dan laporan | [ ] | [ ] | |
| 3.3 | **Departemen** | | | |
| | - Tambah, ubah, hapus, dan Refresh departemen | [ ] | [ ] | |
| | - Pastikan hierarki/path departemen benar | [ ] | [ ] | |
| | - **Backfill:** impor struktur departemen lama | [ ] | [ ] | |
| | - Validasi: departemen dipakai di karyawan, laporan, dan grouping | [ ] | [ ] | |
| 3.4 | **Jabatan** | | | |
| | - Tambah, ubah, hapus, dan Refresh jabatan | [ ] | [ ] | |
| | - **Backfill:** impor seluruh jabatan lama | [ ] | [ ] | |
| | - Validasi: jabatan muncul di form karyawan dan laporan | [ ] | [ ] | |

---

### 4. Data Karyawan

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **4** | **Data Karyawan** | | | |
| 4.1 | **Daftar Karyawan** | | | |
| | - Muat daftar per work base, filter status/departemen/jabatan, cari, dan reset filter | [ ] | [ ] | |
| | - Tambah karyawan baru, simpan, dan simpan & tambah lagi | [ ] | [ ] | |
| | - Edit karyawan dan buka detail karyawan | [ ] | [ ] | |
| | - Export daftar karyawan | [ ] | [ ] | |
| | - **Backfill:** impor seluruh karyawan aktif dan nonaktif dengan NIP, tanggal masuk, data pribadi, rekening, BPJS, dan PTKP | [ ] | [ ] | |
| | - Validasi: NIP duplikat, karyawan tanpa work base, tanggal masuk tidak valid, dan data wajib kosong ditolak dengan pesan jelas | [ ] | [ ] | |
| 4.2 | **Detail Karyawan** | | | |
| | - Buka tab profil, keluarga, dokumen, kontrak, gaji, dan riwayat kerja | [ ] | [ ] | |
| | - Tambah anggota keluarga dan unggah dokumen | [ ] | [ ] | |
| | - Tambah kontrak dan tambah data gaji dari detail karyawan | [ ] | [ ] | |
| | - Pindahkan karyawan antar work base/departemen/jabatan lewat papan penempatan | [ ] | [ ] | |
| | - Catat rekrutmen baru, koreksi periode, dan periode lampau | [ ] | [ ] | |
| | - Catat pengakhiran dan batalkan pengakhiran | [ ] | [ ] | |
| | - **Backfill:** isi riwayat penempatan, kontrak, gaji, keluarga, dan dokumen historis | [ ] | [ ] | |
| 4.3 | **Import Karyawan** | | | |
| | - Unduh template, atur pengaturan kolom, unggah file, pratinjau, dan simpan | [ ] | [ ] | |
| | - Uji isi otomatis dan hapus pilihan | [ ] | [ ] | |
| | - Validasi: baris error ditampilkan per kolom; baris valid tetap bisa disimpan | [ ] | [ ] | |
| | - **Backfill:** impor massal karyawan historis dan ulangi impor untuk memastikan tidak menggandakan data | [ ] | [ ] | |
| 4.4 | **Pengelolaan Karyawan** | | | |
| | - Catat pergerakan/mutasi karyawan (work base, departemen, jabatan) | [ ] | [ ] | |
| | - Catat pengakhiran karyawan dan batalkan pengakhiran | [ ] | [ ] | |
| | - Lihat riwayat pergerakan dan pengakhiran | [ ] | [ ] | |
| | - **Backfill:** catat mutasi dan pengakhiran historis | [ ] | [ ] | |
| 4.5 | **Group Karyawan** | | | |
| | - Tambah/ubah group, atur anggota, buka pengaturan grouping, dan terapkan | [ ] | [ ] | |
| | - Kelola master group dan tab grouping | [ ] | [ ] | |
| | - **Backfill:** susun group sesuai data payroll lama dan pastikan label group aktif | [ ] | [ ] | |
| | - Validasi: satu karyawan hanya berada di group yang benar; group kosong ditangani | [ ] | [ ] | |
| 4.6 | **Kelompok Kerja** | | | |
| | - Tambah/ubah bagian dan pekerjaan; pindahkan karyawan; simpan perubahan | [ ] | [ ] | |
| | - Rename bagian/pekerjaan dan bersihkan pilihan | [ ] | [ ] | |
| | - **Backfill:** susun kelompok kerja historis | [ ] | [ ] | |
| 4.7 | **Kontrak Kerja** | | | |
| | - Lihat daftar kontrak, tambah kontrak, dan import kontrak | [ ] | [ ] | |
| | - Export daftar kontrak dan buka detail kontrak | [ ] | [ ] | |
| | - Uji perpanjangan kontrak dan kontrak yang berakhir | [ ] | [ ] | |
| | - **Backfill:** impor kontrak aktif dan historis, termasuk tanggal mulai/berakhir dan status | [ ] | [ ] | |
| 4.8 | **Kompensasi** | | | |
| | - Buat kelompok kompensasi, tambah anggota, dan simpan | [ ] | [ ] | |
| | - Cetak massal, cetak sekarang, dan export Excel | [ ] | [ ] | |
| | - Tandai kompensasi dibayar/belum dibayar | [ ] | [ ] | |
| | - **Backfill:** impor kompensasi historis beserta status pembayaran | [ ] | [ ] | |
| 4.9 | **Pengelolaan Gaji** | | | |
| | - Pilih periode/work base, siapkan hak periode, dan jalankan | [ ] | [ ] | |
| | - Salin periode sebelumnya dan update dari file | [ ] | [ ] | |
| | - Buka komponen gaji dan export hak | [ ] | [ ] | |
| | - **Backfill:** isi hak gaji historis per periode | [ ] | [ ] | |
| | - Validasi: komponen, nominal, dan karyawan periode sesuai sumber | [ ] | [ ] | |
| 4.10 | **Gaji Karyawan (Data Karyawan)** | | | |
| | - Muat daftar gaji per karyawan/periode, tambah gaji, dan buka detail | [ ] | [ ] | |
| | - Import gaji, pratinjau, dan simpan baris | [ ] | [ ] | |
| | - Export data gaji | [ ] | [ ] | |
| | - **Backfill:** impor riwayat gaji dan komponen historis | [ ] | [ ] | |
| 4.11 | **Karyawan Titipan** | | | |
| | - Lihat daftar, tambah, ubah, dan hapus karyawan titipan | [ ] | [ ] | |
| | - Regenerate data dan buka laporan karyawan titipan | [ ] | [ ] | |
| | - **Backfill:** impor data titipan historis | [ ] | [ ] | |
| 4.12 | **Karyawan Extra** | | | |
| | - Lihat daftar, tambah, ubah, dan hapus karyawan extra | [ ] | [ ] | |
| | - Pastikan karyawan extra tampil di payroll/laporan sesuai aturan | [ ] | [ ] | |
| | - **Backfill:** impor data extra historis | [ ] | [ ] | |

---

### 5. Jadwal Kerja

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **5** | **Jadwal Kerja** | | | |
| 5.1 | **Jadwal Umum (Roster)** | | | |
| | - Pilih periode/work base dan muat roster | [ ] | [ ] | |
| | - Kelola WP (pola kerja) karyawan dari roster | [ ] | [ ] | |
| | - Import Excel roster dan unduh template CSV | [ ] | [ ] | |
| | - Override shift per tanggal dan sinkronkan dengan cuti | [ ] | [ ] | |
| | - Export roster | [ ] | [ ] | |
| | - **Backfill:** impor roster historis dan pastikan hari libur/cuti sudah benar | [ ] | [ ] | |
| 5.2 | **Pola & Jadwal Kerja** | | | |
| | - Tambah pola kerja dan buka detail siklus | [ ] | [ ] | |
| | - Tambah siklus baru, generate hari siklus, pilih semua/clear, dan terapkan ke hari | [ ] | [ ] | |
| | - Kelola Group Pola Kerja dan papan penugasan pola kerja | [ ] | [ ] | |
| | - **Backfill:** buat pola kerja lama beserta siklusnya | [ ] | [ ] | |
| 5.3 | **Shift** | | | |
| | - Tambah, ubah, hapus shift; atur jam masuk/pulang dan toleransi | [ ] | [ ] | |
| | - **Backfill:** impor shift lama | [ ] | [ ] | |
| 5.4 | **Kalender** | | | |
| | - Tambah kalender dan buka detail kalender | [ ] | [ ] | |
| | - Tambah, ubah, dan hapus hari libur | [ ] | [ ] | |
| | - **Backfill:** impor hari libur historis | [ ] | [ ] | |
| | - Validasi: hari libur dipakai cuti, absensi, lembur, dan laporan | [ ] | [ ] | |
| 5.5 | **Buat Jadwal (Generate)** | | | |
| | - Pilih periode/work base/pola kerja dan generate roster | [ ] | [ ] | |
| | - Preview hasil, terapkan, dan kembali ke roster | [ ] | [ ] | |
| | - **Backfill:** generate roster untuk periode lampau | [ ] | [ ] | |
| | - Validasi: generate ulang tidak menggandakan/menimpa data yang sudah dikoreksi | [ ] | [ ] | |

---

### 6. Kasbon

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **6** | **Kasbon** | | | |
| 6.1 | **Kasbon per Periode** | | | |
| | - Pilih periode/work base dan muat daftar kasbon | [ ] | [ ] | |
| | - Tambah kasbon, ubah, dan hapus | [ ] | [ ] | |
| | - Lihat potongan/angsuran dan simpan kasbon | [ ] | [ ] | |
| | - **Backfill:** impor kasbon historis dan sisa angsuran | [ ] | [ ] | |
| | - Validasi: total kasbon dan potongan payroll periode berjalan cocok | [ ] | [ ] | |

---

### 7. Pengelolaan Cuti

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **7** | **Pengelolaan Cuti** | | | |
| 7.1 | **Generate Cuti Tahunan** | | | |
| | - Pilih periode, kebijakan, dan work base; klik Lihat Cakupan | [ ] | [ ] | |
| | - Proses generate kuota cuti tahunan | [ ] | [ ] | |
| | - Generate cuti tahunan di awal periode cuti | [ ] | [ ] | |
| | - Generate cuti tahunan karyawan baru yang memasuki satu tahun | [ ] | [ ] | |
| | - Hanguskan bawaan yang kedaluwarsa | [ ] | [ ] | |
| | - Tambah periode cuti dari halaman generate | [ ] | [ ] | |
| | - **Backfill:** generate kuota untuk periode lampau dan isi saldo awal | [ ] | [ ] | |
| | - Validasi: karyawan baru, karyawan keluar, pindah work base, dan carry forward dihitung benar | [ ] | [ ] | |
| 7.2 | **Pengajuan Cuti** | | | |
| | - Ajukan cuti baru (cuti/izin/sakit/khusus) dan simpan | [ ] | [ ] | |
| | - Import pengajuan cuti dan pratinjau | [ ] | [ ] | |
| | - Setujui, tolak, dan batalkan pengajuan | [ ] | [ ] | |
| | - Approve & Print dokumen cuti | [ ] | [ ] | |
| | - Buka lampiran/dokumen pengajuan | [ ] | [ ] | |
| | - Ubah tanggal masuk | [ ] | [ ] | |
| | - Export daftar pengajuan | [ ] | [ ] | |
| | - **Backfill:** impor pengajuan historis beserta status approval dan pastikan saldo terpotong | [ ] | [ ] | |
| | - Validasi: overlap tanggal, saldo tidak cukup, periode tertutup, dan lampiran wajib | [ ] | [ ] | |
| 7.3 | **Pembatalan Cuti** | | | |
| | - Ajukan pembatalan cuti | [ ] | [ ] | |
| | - Setujui/tolak pembatalan dan pastikan saldo kembali | [ ] | [ ] | |
| | - **Backfill:** catat pembatalan historis | [ ] | [ ] | |
| 7.4 | **Saldo Cuti** | | | |
| | - Lihat saldo per periode/work base dan cari karyawan | [ ] | [ ] | |
| | - Buka saldo per karyawan (`employee-balance`) | [ ] | [ ] | |
| | - Normalisasi period dan kalibrasi cuti | [ ] | [ ] | |
| | - Export saldo cuti | [ ] | [ ] | |
| | - **Backfill:** isi saldo awal dan koreksi saldo historis | [ ] | [ ] | |
| | - Validasi: saldo akhir = kuota + carry forward − pemakaian ± koreksi | [ ] | [ ] | |
| 7.5 | **Rekap Cuti** | | | |
| | - Muat rekap per periode/work base | [ ] | [ ] | |
| | - Akhiri & tutup periode cuti | [ ] | [ ] | |
| | - Jalankan carry forward/expiry dan pastikan saldo periode berikutnya benar | [ ] | [ ] | |
| | - Export rekap cuti | [ ] | [ ] | |
| | - **Backfill:** rekap periode lampau dan carry forward historis | [ ] | [ ] | |
| 7.6 | **Kalender Cuti** | | | |
| | - Buka kalender tim dan kalender perusahaan | [ ] | [ ] | |
| | - Filter tanggal/work base dan lihat detail pengajuan | [ ] | [ ] | |
| | - Cek penanda penumpukan cuti sesuai ambang | [ ] | [ ] | |
| | - **Backfill:** tampilkan kalender cuti historis | [ ] | [ ] | |
| 7.7 | **Riwayat Mutasi Cuti** | | | |
| | - Lihat ledger mutasi cuti dan filter karyawan/periode | [ ] | [ ] | |
| | - Koreksi saldo dan simpan koreksi | [ ] | [ ] | |
| | - **Backfill:** pastikan setiap perubahan saldo historis punya jurnal | [ ] | [ ] | |
| | - Validasi: total ledger = saldo akhir | [ ] | [ ] | |

---

### 8. Kehadiran

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **8** | **Kehadiran** | | | |
| 8.1 | **Import Kehadiran** | | | |
| | - Atur pengaturan kolom, unduh template, dan unggah file | [ ] | [ ] | |
| | - Import data, cek log, dan lihat status batch | [ ] | [ ] | |
| | - Hapus batch import | [ ] | [ ] | |
| | - **Backfill:** impor log kehadiran historis dan pastikan tidak ada duplikat | [ ] | [ ] | |
| 8.2 | **Manual Sync** | | | |
| | - Atur pengaturan manual sync, fetch data, dan lengkapi | [ ] | [ ] | |
| | - Tampilkan data, push prepare, dan simpan halaman | [ ] | [ ] | |
| | - **Backfill:** tarik dan lengkapi data historis dari sumber | [ ] | [ ] | |
| 8.3 | **Sync Kehadiran** | | | |
| | - Pilih periode/work base, jalankan Sync, dan Lengkapi JKT | [ ] | [ ] | |
| | - Jalankan Audit Kehadiran untuk seluruh karyawan atau karyawan terpilih | [ ] | [ ] | |
| | - Audit baris, ubah jam/status/catatan, dan simpan | [ ] | [ ] | |
| | - Kunci baris/kehadiran yang sudah final | [ ] | [ ] | |
| | - **Backfill:** sync dan audit periode lampau, lalu kunci | [ ] | [ ] | |
| | - Validasi: baris terkunci tidak berubah saat sync ulang | [ ] | [ ] | |
| 8.4 | **Hitung Lembur dan UM** | | | |
| | - Pilih periode/work base, buka Pengaturan, dan terapkan | [ ] | [ ] | |
| | - Hitung Lembur | [ ] | [ ] | |
| | - Hitung Uang Makan & Lembur | [ ] | [ ] | |
| | - Export Excel dan Export Roster | [ ] | [ ] | |
| | - **Backfill:** hitung lembur/uang makan periode historis | [ ] | [ ] | |
| | - Validasi: hasil hitung sama dengan aturan lembur yang berlaku | [ ] | [ ] | |
| 8.5 | **Resume Kehadiran** | | | |
| | - Pilih periode/work base, filter, dan reset | [ ] | [ ] | |
| | - Save Resume dan Export Excel | [ ] | [ ] | |
| | - **Backfill:** buat resume periode historis | [ ] | [ ] | |
| | - Validasi: HK, deduct, cuti/izin/sakit, terlambat, lembur, dan uang makan cocok dengan detail | [ ] | [ ] | |
| 8.6 | **Consecutive Day** | | | |
| | - Tambah data consecutive day dan hapus | [ ] | [ ] | |
| | - Import Excel dan Export Excel | [ ] | [ ] | |
| | - **Backfill:** impor consecutive day historis | [ ] | [ ] | |
| 8.7 | **Raw Finger** | | | |
| | - Pilih periode dan muat preview raw finger | [ ] | [ ] | |
| | - Cek kelengkapan dan kualitas raw log | [ ] | [ ] | |
| | - **Backfill:** pastikan raw log historis tersedia sebelum audit | [ ] | [ ] | |
| 8.8 | **Deteksi Kehadiran** | | | |
| | - Jalankan Deteksi dan Deteksi 2 (Roster) | [ ] | [ ] | |
| | - Lihat Pola, Roster, Hasil Deteksi, Selisih dengan HR, dan Selisih Varian | [ ] | [ ] | |
| | - Buka sesi deteksi dan bandingkan hasil | [ ] | [ ] | |
| | - **Backfill:** jalankan deteksi untuk periode historis | [ ] | [ ] | |
| 8.9 | **Konfigurasi Kehadiran** | | | |
| | - Atur **Aturan Lembur**: tambah aturan, tambah jam, ubah, hapus | [ ] | [ ] | |
| | - Atur **Konfigurasi Kalkulasi**: tambah, ubah, hapus | [ ] | [ ] | |
| | - **Backfill:** buat konfigurasi yang berlaku pada periode historis | [ ] | [ ] | |

---

### 9. Pengelolaan BPJS

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **9** | **Pengelolaan BPJS** | | | |
| 9.1 | **Keanggotaan** | | | |
| | - Pilih periode/work base dan muat daftar peserta | [ ] | [ ] | |
| | - Atur peserta BPJS TK, BPJS KES, dan BPJS Pensiun per karyawan | [ ] | [ ] | |
| | - Simpan perubahan dan muat ulang | [ ] | [ ] | |
| | - **Backfill:** isi keanggotaan historis (tanggal join/keluar, kelas, dependents) | [ ] | [ ] | |
| | - Validasi: karyawan tanpa baris BPJS diperlakukan sesuai aturan | [ ] | [ ] | |
| 9.2 | **Iuran BPJS** | | | |
| | - Pilih periode/work base dan Generate Iuran | [ ] | [ ] | |
| | - Lihat/edit iuran dan Export | [ ] | [ ] | |
| | - **Backfill:** generate iuran periode historis | [ ] | [ ] | |
| | - Validasi: iuran karyawan = gaji dasar × tarif yang berlaku | [ ] | [ ] | |
| 9.3 | **Konfigurasi BPJS** | | | |
| | - Tambah konfigurasi, edit, aktifkan/publish, pause, dan hapus | [ ] | [ ] | |
| | - Lihat versi/riwayat konfigurasi | [ ] | [ ] | |
| | - **Backfill:** buat konfigurasi yang berlaku pada periode historis | [ ] | [ ] | |

---

### 10. PPh 21

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **10** | **PPh 21** | | | |
| 10.1 | **Pajak Karyawan** | | | |
| | - Pilih periode/work base dan muat roster PPh | [ ] | [ ] | |
| | - Hitung ulang PPh dan edit baris | [ ] | [ ] | |
| | - Hapus baris dan export | [ ] | [ ] | |
| | - **Backfill:** hitung PPh periode historis | [ ] | [ ] | |
| | - Validasi: gross/net/gross-up, DTP, dan PTKP dihitung sesuai konfigurasi | [ ] | [ ] | |
| 10.2 | **Laporan Pajak Tahunan** | | | |
| | - Pilih tahun/work base, muat laporan, dan reset | [ ] | [ ] | |
| | - Export laporan pajak tahunan | [ ] | [ ] | |
| | - **Backfill:** tampilkan laporan tahun historis | [ ] | [ ] | |
| 10.3 | **Konfigurasi Pajak Karyawan** | | | |
| | - Terbitkan versi baru konfigurasi | [ ] | [ ] | |
| | - Atur PTKP, TER, dan tarif progresif | [ ] | [ ] | |
| | - **Backfill:** buat versi tarif yang berlaku pada tahun historis | [ ] | [ ] | |

---

### 11. Non Karyawan

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **11** | **Non Karyawan** | | | |
| 11.1 | **Data Non Karyawan** | | | |
| | - Muat daftar dan tambah non karyawan | [ ] | [ ] | |
| | - Isi data opsional: kontrak, bank, kontak | [ ] | [ ] | |
| | - Ubah dan hapus data non karyawan | [ ] | [ ] | |
| | - **Backfill:** impor master non karyawan historis | [ ] | [ ] | |
| 11.2 | **PPh Non Karyawan** | | | |
| | - Catat penghasilan per masa | [ ] | [ ] | |
| | - Hitung pratinjau dan hitung ulang masa | [ ] | [ ] | |
| | - Hapus baris dan ekspor | [ ] | [ ] | |
| | - **Backfill:** isi penghasilan dan PPh historis | [ ] | [ ] | |
| | - Validasi: tarif 50% × Pasal 17, TER bulanan/harian, bebas, dan DTP sesuai aturan | [ ] | [ ] | |
| 11.3 | **Laporan PPh Non Karyawan** | | | |
| | - Muat laporan per periode/tahun | [ ] | [ ] | |
| | - Ekspor laporan | [ ] | [ ] | |
| | - **Backfill:** tampilkan laporan historis | [ ] | [ ] | |

---

### 12. Payroll

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **12** | **Payroll** | | | |
| 12.1 | **Konfigurasi Payroll** | | | |
| | - Tab **Komponen Gaji**: tambah, ubah, hapus komponen | [ ] | [ ] | |
| | - Tab **Tunjangan Hari Raya**: tambah aturan THR, ubah, hapus | [ ] | [ ] | |
| | - Atur pengaturan payroll (cut-off, hari kerja, section) dan password kunci | [ ] | [ ] | |
| | - **Backfill:** buat komponen/THR/config yang berlaku pada periode historis | [ ] | [ ] | |
| 12.2 | **Periode Penggajian** | | | |
| | - Tambah periode, edit, dan hapus | [ ] | [ ] | |
| | - Unlock payroll dan atur status periode | [ ] | [ ] | |
| | - **Backfill:** buat periode payroll historis | [ ] | [ ] | |
| | - Validasi: periode dengan payroll terkunci tidak bisa dihapus/diubah sembarangan | [ ] | [ ] | |
| 12.3 | **Gaji Karyawan (Payroll)** | | | |
| | - Pilih periode/work base dan muat data payroll | [ ] | [ ] | |
| | - Simpan snapshot payroll | [ ] | [ ] | |
| | - Finalisasi payroll | [ ] | [ ] | |
| | - Lock dan Unlock payroll | [ ] | [ ] | |
| | - Update Data (sync missing) dan Setting section | [ ] | [ ] | |
| | - Export payroll | [ ] | [ ] | |
| | - **Backfill:** isi payroll historis, finalisasi, dan lock sesuai status lama | [ ] | [ ] | |
| | - Validasi: PPh, BPJS, kasbon, cuti, lembur, dan THR masuk ke angka payroll | [ ] | [ ] | |
| 12.4 | **Transfer Bank** | | | |
| | - Pilih periode/work base dan muat daftar transfer | [ ] | [ ] | |
| | - Isi semua cabang dan ubah tanggal/cabang/keterangan transfer | [ ] | [ ] | |
| | - Export Excel | [ ] | [ ] | |
| | - **Backfill:** isi data transfer historis | [ ] | [ ] | |
| 12.5 | **Slip Gaji** | | | |
| | - Pilih periode dan muat slip | [ ] | [ ] | |
| | - Cetak semua (per grup/lembar) dan cetak per karyawan | [ ] | [ ] | |
| | - **Backfill:** cetak slip periode historis | [ ] | [ ] | |
| 12.6 | **Perhitungan THR** | | | |
| | - Pilih tahun/work base dan Generate THR | [ ] | [ ] | |
| | - Filter, reset, dan ubah komponen THR | [ ] | [ ] | |
| | - Setujui, bayar, dan hapus THR draft | [ ] | [ ] | |
| | - Bulk Print dan Export | [ ] | [ ] | |
| | - **Backfill:** hitung THR historis dan tandai status | [ ] | [ ] | |
| | - Validasi: THR paid tidak ter-reset saat generate ulang | [ ] | [ ] | |

---

### 13. Laporan

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **13** | **Laporan** | | | |
| 13.1 | **Lembur & Uang Makan** | | | |
| | - Pilih periode/work base dan muat tab Detail serta Resume | [ ] | [ ] | |
| | - Atur Pengaturan Section dan terapkan | [ ] | [ ] | |
| | - Export laporan | [ ] | [ ] | |
| | - **Backfill:** tampilkan periode historis dan cocokkan dengan data absensi/lembur | [ ] | [ ] | |
| 13.2 | **Laporan Kehadiran** | | | |
| | - Pilih periode/work base dan muat laporan | [ ] | [ ] | |
| | - Atur section, Print, dan Export | [ ] | [ ] | |
| | - **Backfill:** tampilkan periode historis dan cocokkan dengan Resume Kehadiran | [ ] | [ ] | |
| 13.3 | **Laporan Payroll** | | | |
| | - Muat tab Payroll dan Resume | [ ] | [ ] | |
| | - Atur section, Export Excel | [ ] | [ ] | |
| | - **Backfill:** tampilkan periode historis dan cocokkan dengan Gaji Karyawan | [ ] | [ ] | |
| 13.4 | **Laporan BPJS** | | | |
| | - Pilih periode/work base, Print, dan Export | [ ] | [ ] | |
| | - Atur section dan cocokkan dengan Iuran BPJS | [ ] | [ ] | |
| | - **Backfill:** tampilkan periode historis | [ ] | [ ] | |
| 13.5 | **Rekap Uang Makan** | | | |
| | - Muat tab Rekap dan Resume; Print dan Export | [ ] | [ ] | |
| | - Atur section dan cocokkan dengan Hitung Lembur/UM | [ ] | [ ] | |
| | - **Backfill:** tampilkan periode historis | [ ] | [ ] | |
| 13.6 | **Rekap Gaji** | | | |
| | - Pilih periode/work base; Print dan Export | [ ] | [ ] | |
| | - Atur section dan cocokkan total dengan payroll | [ ] | [ ] | |
| | - **Backfill:** tampilkan periode historis | [ ] | [ ] | |
| 13.7 | **Rekap Kerja** | | | |
| | - Pilih periode/work base; Print dan Export | [ ] | [ ] | |
| | - Atur section dan cocokkan dengan kehadiran/schedule | [ ] | [ ] | |
| | - **Backfill:** tampilkan periode historis | [ ] | [ ] | |
| 13.8 | **Laporan Cuti** | | | |
| | - Pilih periode/work base, atur group by, dan Export | [ ] | [ ] | |
| | - Cocokkan dengan Saldo Cuti/Rekap Cuti | [ ] | [ ] | |
| | - **Backfill:** tampilkan periode historis | [ ] | [ ] | |
| 13.9 | **Rekap PPH & Kompensasi** | | | |
| | - Export PPh dan Export Kompensasi | [ ] | [ ] | |
| | - Atur section dan cocokkan dengan PPh Karyawan/Kompensasi | [ ] | [ ] | |
| | - **Backfill:** tampilkan periode historis | [ ] | [ ] | |
| 13.10 | **Statistik** | | | |
| | - Refresh statistik dan pilih tampilan Bulanan/Semester | [ ] | [ ] | |
| | - Cocokkan angka statistik dengan laporan terkait | [ ] | [ ] | |
| | - **Backfill:** tampilkan statistik periode historis | [ ] | [ ] | |

---

### 14. Settings

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **14** | **Settings** | | | |
| 14.1 | **Pengaturan** | | | |
| | - Tab **Umum**: ubah dan simpan pengaturan umum | [ ] | [ ] | |
| | - Tab **Karyawan**: atur default karyawan, group master, dan group settings | [ ] | [ ] | |
| | - Tab **Pola Kerja**: ubah dan simpan | [ ] | [ ] | |
| | - Tab **Absensi & Lembur**: atur dan buka menu terkait | [ ] | [ ] | |
| | - Tab **Penggajian & Pajak**: atur dan buka menu terkait | [ ] | [ ] | |
| | - Tab **Cuti**: atur dan simpan pengaturan cuti | [ ] | [ ] | |
| | - Tab **Cek Jadwal**: atur jadwal dan simpan | [ ] | [ ] | |
| | - **Backfill:** sesuaikan seluruh pengaturan dengan kebijakan lama | [ ] | [ ] | |
| 14.2 | **User Management** | | | |
| | - Tab **Users**: tambah user, ubah, nonaktifkan, dan cari | [ ] | [ ] | |
| | - Tab **Roles**: tambah role dan atur permission dasar | [ ] | [ ] | |
| | - Tab **Assign**: ubah role user | [ ] | [ ] | |
| | - Tab **Permissions**: lihat katalog permission | [ ] | [ ] | |
| | - Tab **Role Permissions**: atur matriks V/C/U/D per role dan simpan | [ ] | [ ] | |
| | - Uji login setiap role setelah matriks disimpan | [ ] | [ ] | |
| | - Pastikan management hanya view-only dan superadmin penuh | [ ] | [ ] | |
| | - **Backfill:** buat role/user sesuai struktur organisasi dan beri akses sesuai tugas | [ ] | [ ] | |

---

### 15. File Manager

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **15** | **File Manager** | | | |
| 15.1 | **Pengelolaan Berkas** | | | |
| | - Buka folder, buat folder baru, dan upload berkas | [ ] | [ ] | |
| | - Rename, pindahkan, dan hapus berkas/folder | [ ] | [ ] | |
| | - Download, preview, dan preview Excel | [ ] | [ ] | |
| | - **Backfill:** unggah dokumen lama (kontrak, lampiran cuti, berkas pendukung) ke folder yang benar | [ ] | [ ] | |
| | - Validasi: user hanya bisa mengakses folder/berkas yang diizinkan | [ ] | [ ] | |

---

## 4. Uji lintas menu (end-to-end)

| No. | Proses | dev | HR | Koreksi dan perbaikan |
|---|---|---|---|---|
| **16** | **Lintas Menu** | | | |
| 16.1 | **Alur pemakaian pertama kali** | | | |
| | - Setup perusahaan → work base → departemen → jabatan | [ ] | [ ] | |
| | - Setup role/user/scope → login tiap role | [ ] | [ ] | |
| | - Setup tipe/kebijakan/periode cuti, shift, pola kerja, kalender | [ ] | [ ] | |
| | - Setup komponen payroll, THR, BPJS, PPh | [ ] | [ ] | |
| | - Impor karyawan dan seluruh riwayat | [ ] | [ ] | |
| | - Siapkan jadwal, kehadiran, cuti, kasbon untuk satu periode | [ ] | [ ] | |
| | - Jalankan payroll → finalisasi → lock → slip → laporan | [ ] | [ ] | |
| 16.2 | **Backfill data historis** | | | |
| | - Impor master (perusahaan, work base, departemen, jabatan, konstanta) | [ ] | [ ] | |
| | - Impor karyawan, keluarga, dokumen, kontrak, gaji, penempatan | [ ] | [ ] | |
| | - Impor jadwal, roster, hari libur, kehadiran, lembur, cuti, kasbon | [ ] | [ ] | |
| | - Impor BPJS, PPh, non-karyawan, payroll, THR historis | [ ] | [ ] | |
| | - Rekonsiliasi hasil backfill dengan sumber lama | [ ] | [ ] | |
| | - Pastikan periode historis yang sudah final berstatus locked | [ ] | [ ] | |
| 16.3 | **Rekonsiliasi dan kontrol** | | | |
| | - Total karyawan per work base/periode cocok | [ ] | [ ] | |
| | - Total gaji kotor/bersih payroll cocok dengan slip/ekspor | [ ] | [ ] | |
| | - Total BPJS, PPh, kasbon, lembur, dan THR cocok dengan modul sumber | [ ] | [ ] | |
| | - Saldo cuti akhir cocok dengan ledger | [ ] | [ ] | |
| | - Laporan dan dashboard menampilkan angka yang sama | [ ] | [ ] | |
| | - Audit log mencatat aksi penting (create/update/delete/approve/lock) | [ ] | [ ] | |
| 16.4 | **Kontrol akses dan keamanan** | | | |
| | - User V-only: GET 200, semua mutasi 403 | [ ] | [ ] | |
| | - User tanpa V: semua endpoint modul 403 | [ ] | [ ] | |
| | - Management: GET 200, semua mutasi 403 | [ ] | [ ] | |
| | - User hanya melihat work base/menu yang diizinkan | [ ] | [ ] | |
| | - Session/logout dan token tidak bocor | [ ] | [ ] | |
| 16.5 | **Ketahanan operasional** | | | |
| | - Uji dengan volume data produksi (212+ karyawan, 24.000+ baris absensi) | [ ] | [ ] | |
| | - Halaman kosong, filter tanpa hasil, dan data tidak ditemukan menampilkan pesan jelas | [ ] | [ ] | |
| | - Ekspor Excel/PDF terbuka dan isinya benar | [ ] | [ ] | |
| | - Backup dan restore database uji berhasil | [ ] | [ ] | |
| | - Restart server dan login ulang tanpa kehilangan data | [ ] | [ ] | |

---

## 5. Log koreksi dan perbaikan

Isi hanya bila ada proses yang gagal/tidak sesuai. Proses yang sudah lulus tidak perlu diisi.

| No. temuan | Prioritas | No. checklist | Halaman/proses | Gejala | Harapan | PIC | Target | Status |
|---|---|---|---|---|---|---|---|---|
| K-001 | P1 | 7.2 | Pengajuan cuti | | | | | Open |
| K-002 | P2 | 13.6 | Rekap Gaji | | | | | Open |
| | | | | | | | | |
| | | | | | | | | |

**Aturan penutupan temuan:**

- P0: harus `Verified` sebelum commissioning dilanjutkan.
- P1: harus `Verified` sebelum berita acara serah terima ditandatangani.
- P2: boleh `Open` dengan workaround tertulis dan target tanggal.

---

## 6. Berita acara serah terima

| Pemeriksaan | Hasil | Bukti | Tanggal | Dev | HR |
|---|---|---|---|---|---|
| Seluruh proses menu 1–15 dicentang dev dan HR | ⬜ | Checklist ini | | | |
| Uji lintas menu 16 lulus | ⬜ | Berita acara uji | | | |
| Tidak ada temuan P0/P1 terbuka | ⬜ | Log koreksi | | | |
| Backfill historis tervalidasi | ⬜ | Laporan rekonsiliasi | | | |
| Kontrol akses per role lulus | ⬜ | Matriks role | | | |
| Backup/restore diuji | ⬜ | Log backup | | | |
| **Serah terima Core** | ⬜ | | | | |

---

## 7. Di luar cakupan

- Dashboard/engine Supervisor dan seluruh endpoint `/api/v1/supervisor/**`.
- Desktop offline (outbox, replika MySQL).
- SCH-01/perbaikan definisi karyawan aktif.
- Migrasi cutover produksi dan rollback.
- Pengujian beban ekstrem dan keamanan penetrasi.
