# Import Karyawan — Mode Template "Karyawan 2026"

Tanggal: 2026-11-27

## 1. Maksud dan alasan

Halaman `/admin/employees/import` membaca berkas HR lewat satu susunan kolom
tetap: jabatan di kolom J, lalu departemen **ditebak** dari daftar
`positionDepartments2` di kode. Berkas HR terbaru
(`Data_Karyawan_2026-11-27.xlsx`) memisahkan **Departemen (J)** dan
**Jabatan (K)**, memakai sekitar 13 nama departemen dan 39 nama jabatan bebas,
serta menambahkan **Tanggal Berakhir (L)**, **Tanggal Resign (M)**, dan
**NPWP (AA)**.

Kalau berkas ini diimpor lewat mode lama, seluruh karyawan masuk tanpa
bagian/jabatan karena tebakan departemen tidak mengenal nama-nama baru. Daftar
tetap di kode juga membuat setiap perubahan susunan organisasi menuntut
perubahan kode.

Kita menambah **mode template kedua** yang membaca departemen dan jabatan
langsung dari berkas dan membuatnya otomatis. Mode lama tetap tersedia dan
tidak berubah.

## 2. Sasaran

- HR memilih mode template di langkah 1: **Template Lama** (bawaan) atau
  **Karyawan 2026**.
- Mode **Karyawan 2026** membaca Departemen (J) dan Jabatan (K) dari berkas,
  membuat departemen/jabatan yang belum ada tanpa mengubah kode.
- Setiap karyawan hasil impor mode 2026 menulis **tepat satu** baris
  `employee_work_histories` (riwayat masuk).
- Baris dengan Tanggal Berakhir/Resign menghasilkan riwayat yang sudah
  ditutup (`end_date`/`actual_end`) dan status `resign`.
- Baris dengan NIK yang sudah terdaftar **dilewati** (sama seperti mode lama);
  data karyawan lama tidak disentuh.
- Perilaku dan tampilan mode lama tidak berubah.

## 3. Bukan sasaran

- Memperbarui (upsert) karyawan yang sudah ada.
- Membuat record `employee_terminations`.
- Mengisi `companies`, `work_bases`, atau cabang dari berkas (berkas tidak
  memuat kolomnya).
- Membaca **T Cabang Bank**, **U**, dan **V**.
- Membuat peta kolom mode 2026 bisa diubah HR.
- Menambah konstanta status terminal ke grup `employment_status`.
- Mengimpor nominal gaji (kolom K–M template lama tetap tidak dibaca).

## 4. Anti-sasaran

- Mengubah data karyawan yang NIK-nya sudah ada.
- Karyawan hasil impor tanpa riwayat kerja.
- Menghapus atau mengganti departemen/jabatan lama yang namanya kebetulan sama.
- Kehilangan status resign karena tanggalnya ada tetapi status selnya berbeda.
- Perubahan perilaku mode lama, termasuk pemetaan kolom lewat Pengaturan Kolom.

## 5. Batasan

- MySQL 8 (Laragon), Go + GORM `Raw`/`Exec` seperti modul `employees`.
- Skema: `departments.code` dan `positions.code` `varchar(50)` **unik global**;
  `departments.name`/`positions.name` `varchar(200)`; `employees.nik` unik;
  `positions.department_id` wajib.
- Berkas uji: 282 baris data, header baris 1, satu sheet, tanggal berupa teks
  `YYYY-MM-DD`; C1 kosong (tidak berheader) tetapi berisi L/P.
- `konstanta` grup `employment_status` hanya berisi 4 status aktif; status
  terminal ada di grup `termination_type`.
- Frontend Vue 3 + Tailwind yang sudah dipakai halaman Import.

## 6. Pendekatan yang dipertimbangkan

1. **Profil template di server, satu endpoint** — parameter `mode` ikut
   pratinjau, disimpan di token, dan dipakai saat menyimpan. Peta kolom,
   validasi, dan perilaku berbeda per profil. Dipilih.
2. **Endpoint dan halaman terpisah** — menduplikasi unggah/pratinjau/token/
   simpan; HR harus tahu halaman mana yang dipakai. Ditolak.
3. **Auto-deteksi header tanpa pilihan** — melanggar permintaan HR memilih
   mode, dan berkas yang header-nya diedit akan salah tebak. Ditolak.

## 7. Desain

### 7.1 Mode dan API

Mode: `legacy` (bawaan) dan `karyawan-2026`.

- `GET /api/v1/employees/import/columns?mode=legacy|karyawan-2026`
  mengembalikan katalog profil terpilih dengan bentuk yang sama seperti
  sekarang, ditambah:
  - `mode`, `label`, `fixed_mapping` (bool), `header_row`.
  - Mode 2026: `fixed_mapping=true`, `header_row=1`, `letters` A–AD,
    `groups` berisi field profil 2026, `unused_columns=[]`.
  - Mode lama tetap memakai pengaturan halaman
    (`admin.employees.import`), `fixed_mapping=false`.
  - Mode tak dikenal → 422.
- `POST /api/v1/employees/import/preview` menerima multipart `file` dan
  `mode` (opsional, bawaan `legacy`). `importToken` menyimpan `Mode`.
  Respons menambah `data.mode`, `rows[].end_date`, dan untuk mode 2026
  `data.mapping` berisi peta tetap 7.2 (dipakai UI sebagai tampilan
  read-only).
- `POST /api/v1/employees/import` tetap hanya menerima `token`; mode dibaca
  dari token.
- Mode 2026 **tidak** membaca/menulis `page_settings`.

### 7.2 Peta kolom mode 2026

| Huruf | Field | Huruf | Field |
|---|---|---|---|
| A | `nip` | Q | `bank_name` |
| B | `name` | R | `bank_account_number` |
| C | `gender` | S | `bank_account_name` |
| D | `nik` | T | *(tidak dibaca)* |
| E | `place_of_birth` | W | `family_relation` |
| F | `date_of_birth` | X | `emergency_name` |
| G | `religion` | Y | `emergency_gender` |
| H | `blood_type` | Z | `emergency_phone` |
| I | `address` | AA | `npwp` |
| J | `department` | AB | `bpjs_tk` |
| K | `position` | AC | `bpjs_ks` |
| L | `end_date` | AD | `ptkp` |
| M | `resign_date` | | |
| N | `join_date` | | |
| O | `employment_status` | | |
| P | `payroll_cycle` | | |

Grup katalog: Identitas (A–D), Biodata (E–I), Penempatan
(J–P), Bank & Pajak (Q–AD), Kontak Darurat (W–Z). Wajib: `name`, `nik`.

Pada baris pratinjau, `department_name` dan `position_name` diisi teks J/K
apa adanya (bukan hasil tebakan), supaya HR melihat persis yang akan dibuat.

### 7.3 Analisis baris mode 2026

Memakai ulang pembaca spreadsheet, `importParseDate`, `importGender`,
`importReligion`, normalisasi status/cycle, dan pembuat profil/keluarga yang
ada. Aturan khusus:

- Semua teks di-`TrimSpace`; spasi ganda dirapatkan. Nilai `"-"` dianggap
  kosong untuk field opsional. Untuk `bpjs_tk`/`bpjs_ks`, `"0"` juga kosong.
- NIK wajib 16 digit; duplikat dalam berkas → `gagal`; sudah ada di DB →
  `dilewati`. NIP duplikat/terpakai → peringatan, NIP dikosongkan (sama
  seperti mode lama).
- **Tanggal Bergabung wajib dan harus valid.** Kosong/tidak terbaca →
  `gagal` ("Tanggal Bergabung kosong…"), supaya tidak ada karyawan tanpa
  riwayat.
- Status dipetakan dengan `importEmploymentStatus` (menerima `CONTRACT`,
  `PERMANENT`, `Resign`, …). Status sah bila ada di grup
  `employment_status` **atau** `termination_type`. Tak dikenal → peringatan,
  status dikosongkan.
- **Tanggal akhir**: bila L atau M terisi:
  - status dipaksa `resign` (peringatan bila sel O menyebut status lain);
  - `end_date = L ?? M`, `actual_end = M ?? L`;
  - `is_active = 0`.
- Status terminal (`resign`, `fired`, `contract_end`, `retirement`, `death`)
  tanpa tanggal → `is_active = 0`, riwayat terbuka, peringatan. `other` tidak
  menonaktifkan.
- Departemen kosong → jabatan diabaikan (peringatan). Jabatan kosong →
  riwayat tanpa `position_id` (peringatan).
- NPWP = AA; bila kosong memakai NIK (perilaku lama), `has_npwp=true`.
- Golongan darah di-`ToUpper` lalu `+`/`-` di ujung dibuang
  (`AB+` → `AB`).
- Keluarga/kontak darurat memakai aturan lama (W–Z), termasuk melewati
  "DIRI SENDIRI".
- Peringatan tanggal di masa depan (lahir/masuk) mengikuti mode lama.

Ringkasan pratinjau tetap `total/ok/peringatan/gagal/dilewati`, ditambah
`organization` (`departments` = jumlah nama departemen unik,
`positions` = jumlah pasangan departemen+jabatan unik, dari baris
`ok`/`peringatan` saja).
Departemen/jabatan hanya diambil dari baris `ok`/`peringatan`; baris `gagal`
dan `dilewati` tidak ikut membuat organisasi.

### 7.4 Organisasi dari berkas

Dijalankan sebelum menyimpan, di luar transaksi per karyawan (seperti
`ensureImportOrganization`).

- **Departemen** per nama unik J (case-insensitive, spasi dirapatkan):
  - Cari `departments` dengan `LOWER(TRIM(name)) = LOWER(?)` (termasuk yang
    soft-delete); bila ada beberapa, pakai `id` terkecil. Bila ada: pulihkan
    `deleted_at`, set `is_active=1`. **Nama lama tidak diubah.**
  - Bila tidak ada: buat baru. `code` dibuat otomatis dari nama
    (uppercase, non-alfanumerik → `-`, maksimal 50). Bila kode sudah dipakai
    nama lain, potong dan tambah `-<6 hex sha1(nama)>`. `parent_id` = BOD bila
    ada, `level = 2` (mengikuti perilaku lama), `is_active=1`.
- **Jabatan** per pasangan (departemen, nama K):
  - Cari `positions` pada departemen itu dengan nama case-insensitive
    (termasuk soft-delete); bila ada beberapa, pakai `id` terkecil; pulihkan
    bila terhapus, nama tidak diubah.
  - Bila tidak ada: `code` dari `importPositionCode` (POS-…), maksimal 42
    karakter dasar; bila kode global sudah dipakai jabatan lain, tambah
    `-<6 hex sha1(nama)>`. `is_active=1`.
- Pencocokan departemen/jabatan **tidak** memakai alias atau peta tetap.

### 7.5 Penyimpanan satu baris

Transaksi per karyawan, hanya untuk status `ok`/`peringatan`:

1. `employees` — seperti sekarang, tetapi `is_active = 0` bila status terminal
   (atau tanggal akhir terisi).
2. `employee_profiles` — daftar kolom yang sama dengan mode lama; `npwp` dari
   AA/fallback NIK.
3. `employee_work_histories` — **selalu tepat satu baris**:
   `department_id`, `position_id`, `employment_status`, `payroll_cycle`,
   `start_date = N`, `tenure_start_date = N`, `end_date`/`actual_end` sesuai
   7.3, `change_reason='initial'`, `notes='Impor Excel: <nama berkas>'`.
4. `employee_families` — seperti mode lama.
5. Tidak membuat `employee_terminations`.

### 7.6 UI halaman Import

- Kartu **1. Pilih Berkas** mendapat select mode:
  `Template Lama` (bawaan) / `Karyawan 2026`, dengan keterangan singkat.
  Mengganti mode mengosongkan hasil pratinjau (berkas terpilih tetap).
- Katalog dimuat ulang saat mode berubah (`/import/columns?mode=…`).
- Mode 2026:
  - Tombol **Pengaturan Kolom** disembunyikan; panel pengaturan tidak dipakai.
  - Blok "Kolom disesuaikan dari template" dan peringatan `previewStale`
    tidak ditampilkan; tombol Simpan hanya bergantung pada baris yang bisa
    disimpan.
  - Peringatan pemetaan header tidak ditampilkan (`fixed_mapping`).
  - Tombol **Unduh Template** mengarah ke template 2026.
- Tabel pratinjau menambah kolom **Tgl Akhir** (`end_date`); kosong di mode
  lama.
- Ringkasan menampilkan jumlah departemen/jabatan seperti sekarang; untuk
  mode 2026 teksnya menegaskan "dibuat otomatis bila belum ada".
- Mode lama: seluruh perilaku, tombol, dan panel tetap seperti sekarang.

### 7.7 Template unduhan

Berkas statis baru
`web/public/templates/template_import_karyawan_2026.xlsx`: satu sheet, header
baris 1 sesuai peta 7.2 (C berheader `L/P`), tanpa baris data. Label header
mengikuti berkas sumber pada huruf yang sama: A–T lalu **W–AD** (hubungan
keluarga W, kontak darurat X–Z, NPWP AA, BPJS AB–AC, PTKP AD); kolom **U dan
V sengaja kosong** seperti berkas sumber.

### 7.8 Berkas yang disentuh

- `internal/modules/employees/import.go` — abstraksi profil ringan, katalog
  per mode, preview/store menerima mode, kolom `end_date` di baris pratinjau.
- `internal/modules/employees/import_2026.go` (baru) — peta, analisis,
  organisasi, dan penyimpanan mode 2026.
- `internal/modules/employees/token.go` — `Mode` di `importToken`.
- `internal/modules/employees/import_2026_test.go` (baru) — unit test.
- `web/src/Pages/Admin/Employees/Import.vue` — select mode dan penyesuaian UI.
- `web/public/templates/template_import_karyawan_2026.xlsx` (baru).

## 8. Keputusan yang diambil perancang

- Mode tidak disimpan sebagai pengaturan halaman; setiap kunjungan mulai dari
  mode lama. Mode hanya hidup di state UI dan token pratinjau.
- Peta kolom mode 2026 tetap dan tidak bisa diubah HR; Pengaturan Kolom tetap
  milik mode lama.
- Departemen/jabatan dicocokkan berdasarkan nama (case-insensitive) dan tidak
  pernah mengganti nama yang sudah ada; kode hanya dibuat untuk record baru.
- Kode departemen memakai seluruh nama (bukan singkatan buatan); bentrok
  kode diselesaikan dengan sufiks hash.
- Status terminal disimpan apa adanya di riwayat dan `employees.is_active=0`;
  tidak ada `employee_terminations`. Label di UI bisa tampil sebagai kode
  mentah (`resign`) karena grup `employment_status` tidak diubah.
- Bila L/M terisi, resign menang atas status sel; tanggal saling mengisi.
- Tanggal Bergabung kosong = baris gagal — jaminan satu riwayat per karyawan.
- NIK yang sudah terdaftar dilewati tanpa menyentuh data lama.
- `-`/`0` dianggap kosong hanya untuk field opsional yang disebut di 7.3.

## 9. Yang diserahkan ke pelaksana

- Cara memecah `import.go` agar mode lama tidak berubah (profil/interface
  ringan vs fungsi terpisah).
- Nama fungsi/tipe dan letak helper bersama.
- Detail tata letak select mode dan kolom Tgl Akhir (kelas Tailwind mengikuti
  halaman yang ada).
- Isi pesan peringatan/kesalahan per baris (bahasa Indonesia, ringkas).
- Cakupan unit test tambahan selain yang disebut di 7.8.
