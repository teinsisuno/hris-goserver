# Tambah Periode Lampau — Desain

Tanggal: 2026-11-28

## Tujuan

HR bisa menyisipkan **periode kerja lama** ke `employee_work_histories` tanpa
harus menghapus/mengubah periode berjalan. Ini melengkapi mesin masa kerja yang
sekarang hanya punya tiga pintu: Rekrutmen Baru (hanya saat riwayat kosong),
Pergerakan (hanya ke depan), dan Koreksi (hanya mengubah periode yang ada).

Contoh yang memicu fitur: ASMANAH dan DHIMAS BAYU NUGROHO punya urutan
PKWT → HL (`contract` + `harian_lepas`) → PKWT. Riwayat kerja keduanya baru
berisi periode PKWT terakhir, sehingga seharusnya menjadi **3 record**:

| # | ASMANAH | DHIMAS | Status / tipe | Acuan Masa Kerja |
|---|---|---|---|---|
| 1 | 2021-06-24 – 2026-04-07 | 2021-09-21 – 2026-04-29 | `contract` / `pkwt` | tanggal mulai (2021) |
| 2 | 2026-04-08 – 2026-06-24 | 2026-04-30 – 2026-06-24 | `contract` / `harian_lepas` | tanggal mulai (HL, tidak warisi) |
| 3 | 2026-06-25 – berjalan | 2026-06-25 – berjalan | `contract` / `pkwt` | tanggal mulai (2026-06-25) |

HL tidak dihitung sebagai masa kerja dan tidak berhak cuti tahunan, sehingga
PKWT kedua setelah HL **tidak mewarisi** tenure 2021 — masa kerjanya mulai
dari 2026-06-25. Jatah cuti yang sudah terlanjur diberikan tetap disimpan,
tetapi pengajuan cuti terblokir aturan masa kerja minimal 12 bulan.

## Non-goals

- Tidak membuat atau mengubah `employee_contracts`.
- Tidak menghitung ulang payroll, roster, atau kehadiran.
- Tidak mengimpor otomatis seluruh kontrak menjadi riwayat kerja.
- Tidak membuka backdate lewat tombol Pergerakan.

## Anti-goals

- Periode baru tidak boleh tumpang tindih dengan periode mana pun.
- Tenure periode lain tidak boleh berubah diam-diam.
- Menghapus periode historis tidak boleh menghapus periode lain.

## Pendekatan

Tiga cara dipertimbangkan:

1. **Endpoint + modal terpisah (dipilih).** Pintu baru yang jelas, validasi
   sendiri, tidak mengubah perilaku Rekrutmen/Pergerakan.
2. Longgarkan `recordInitial` agar boleh dipakai saat riwayat sudah ada.
   Ditolak: alasan `initial` dan aturan tenure-nya salah untuk periode tengah.
3. Longgarkan `recordMovement` agar tanggal efektif boleh mundur. Ditolak:
   mesin ini menutup periode berjalan; menyisipkan masa lalu akan menutup
   periode yang salah.

## Rancangan

### Konstanta

Tambah `change_reason` kode `historical`, label **"Periode Historis"**,
urutan 5 (sebelum `initial`), warna `neutral`, di `konstanta_seed.go`.
Seed berjalan saat start dan hanya menambah baris yang belum ada.
Perbarui jumlah di `konstanta_seed_test.go` (12 → 13, total 39 → 40).

### Backend

- Route baru: `POST /api/v1/employees/{employee}/work-histories/historical`
  dengan izin `manage employee movements`.
- Handler `workHistoryHistoricalStore` → service `recordHistorical`.
- Input: `start_date`, `end_date` (wajib), `work_base_id`, `department_id`,
  `position_id`, `employment_status`, `contract_type`, `payroll_cycle`,
  `salary_grade_id`, `tenure_start_date`, `notes`.
- Validasi:
  - `start_date` dan `end_date` wajib, valid, `end_date >= start_date`.
  - `assertNoOverlap` menolak periode yang bertumpang tindih. Celah tanggal
    diperbolehkan.
  - `employment_status` wajib salah satu status aktif
    (`permanent`, `contract`, `utusan`, `magang`, `freelance`).
  - Referensi ID dan konstanta divalidasi seperti form Koreksi.
  - Karyawan nonaktif tetap boleh diberi riwayat lampau.
- `change_reason` selalu diisi server: `historical`.
- Tenure **manual, ditentukan HR**:
  - `tenure_start_date` adalah keputusan HR. Server **tidak** mewarisi
    otomatis dari periode lain.
  - Jika diisi, nilai itu yang dipakai. Jika kosong, tenure = `start_date`
    periode baru (masa kerja mulai dari periode itu).
  - Validasi server: `tenure_start_date` tidak boleh setelah `start_date`.
  - Server **tidak** menulis ulang tenure periode lain.
  - Panduan di modal (peringatan lembut, bukan penghalang):
    - **HL** (`contract_type = harian_lepas`) tidak berhak cuti, jadi
      sebaiknya **tidak mewarisi** tenure — isi tenure = tanggal mulai.
    - Jika **jeda ke kontrak berikutnya lebih dari 1 bulan**, sebaiknya
      **tidak mewarisi** tenure — isi tenure = tanggal mulai.
    - Selain itu HR boleh menulis tenure lebih awal untuk menandai masa kerja
      menerus (mis. 2021).
- Insert lewat `insertWorkHistory`. Tidak menyentuh kontrak/roster/payroll.

### Hapus periode historis

`deletePeriod` diperlonggar: periode dengan `change_reason = 'historical'`
boleh dihapus walau punya periode sesudahnya. Pemeriksaan blocker data
(roster/kehadiran/payroll/gaji) **dilewati** untuk periode historis, karena
tujuan fitur ini adalah mengoreksi salah input; data itu kembali ke keadaan
sebelum periode salah ditambahkan. Konfirmasi di UI menyebut akibatnya.
Periode non-historis tetap memakai aturan lama.

### Frontend

- Tombol **"Tambah Periode Lampau"** di `TabRiwayatKerja.vue`, tampil bersama
  tombol pergerakan saat `canMove` dan `items.length > 0`.
- Modal baru `ModalPeriodeLampau.vue` dengan field lengkap seperti Koreksi:
  Base Kerja, Status Kepegawaian, Bagian, Jabatan, Tipe Kontrak, Siklus
  Payroll, Grade Gaji, Tanggal Mulai, Tanggal Berakhir, Acuan Masa Kerja,
  Catatan.
- Nilai awal: field penempatan diwarisi dari periode terbaru; tanggal
  mulai/berakhir dan **Acuan Masa Kerja kosong** agar HR menentukan sendiri.
- Petunjuk di modal: tidak boleh tumpang tindih, tidak mengubah kontrak/roster/
  payroll, dan HL = status **Kontrak** + tipe **Harian Lepas**.
- Peringatan lembut (bukan penghalang):
  - HL dengan tenure lebih awal dari tanggal mulai → sarankan isi = tanggal
    mulai.
  - Jeda ke kontrak berikutnya > 1 bulan dan tenure lebih awal dari tanggal
    mulai → sarankan isi = tanggal mulai.
- Sukses → muat ulang daftar periode. Baris historis tetap bisa diedit lewat
  Koreksi dan dihapus lewat tombol hapus.

## Verifikasi

- Unit/integration test Go:
  - periode tumpang tindih ditolak;
  - `end_date` kosong ditolak;
  - tenure kosong → `start_date`; tenure manual dipakai; tenure setelah
    `start_date` ditolak;
  - periode historis bisa dihapus walau ada successor;
  - periode non-historis tetap tidak bisa dihapus bila ada successor.
- Manual: tambah 2 periode lampau untuk ASMANAH dan DHIMAS, pastikan menjadi
  3 baris dan saldo cuti tetap benar (tenure 2021).
