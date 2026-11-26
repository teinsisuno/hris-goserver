# Desain: Modul Non Karyawan (Freelance, Intern, Komisaris) & PPh 21-nya

Tanggal: 2026-11-26
Status: disetujui dan diimplementasikan (2026-11-26)

## Maksud

HRIS sekarang hanya mengenal satu jenis penerima penghasilan: **karyawan**
(`employees` → `employee_period_members` → payroll → `employee_pph`). Freelance,
intern, dan komisaris yang menerima honorarium bukan karyawan tetap, sehingga
hari ini:

- tidak ada tempat mencatat penghasilan bulanan mereka,
- PPh 21-nya tidak pernah dihitung,
- tidak muncul di laporan PPh mana pun.

Modul baru **Non Karyawan** menutup celah itu: master penerima, pencatatan
penghasilan per masa, hitung PPh 21 sesuai kategori, plus halaman laporan
sendiri. Modul PPh 21 yang ada **hanya menarik data** (read-only) dari modul ini
— modul non karyawan tidak menulis apa pun ke tabel modul lain.

## Keputusan yang sudah disepakati (2026-11-26)

1. **Data di tabel master baru** `non_employees`, bukan flag di `employees` dan
   bukan menumpang `extra_employees`.
2. **Cakupan**: catat penghasilan + hitung PPh. Bukan penggajian — tanpa slip
   gaji, tanpa transfer bank, tanpa BPJS, THR, lembur, atau potongan lain.
3. **Laporan**: halaman sendiri dulu, karena HR belum memberi contoh format.
   Bentuknya dibuat netral (rekap per masa + matriks tahunan) supaya mudah
   disesuaikan tanpa membongkar data.
4. **Perlakuan pajak** mengikuti matriks di bawah. Modul independen; modul PPh
   hanya membaca.

## Tujuan

- Satu tempat mendata penerima non karyawan: identitas pajak (NIK/NPWP/PTKP),
  kategori, buku (work base), masa kontrak, rekening, status aktif.
- Mencatat penghasilan per masa pajak dengan komponen (honorarium, tunjangan,
  lain-lain) dan menghitung PPh 21 di server — klien tidak pernah mengirim
  angka pajak.
- Menyajikan rekap PPh per masa (per penerima dan per kategori) dan laporan
  tahunan (matriks 12 bulan), keduanya bisa diekspor XLSX.
- Menyediakan bahan bagi Laporan Tahunan PPh 21 karyawan: satu bagian
  read-only berisi total non karyawan, tanpa mengubah perilaku laporan
  karyawan yang sudah ada.

## Non-tujuan (fase 1)

- Tidak mengubah `employees`, payroll, absensi, BPJS, THR, cuti, `employee_pph`,
  atau laporan karyawan mana pun.
- Tidak membuat slip/bukti bayar, tidak menyentuh `pay_records`, tidak
  memotong BPJS, tidak menghitung THR/lembur.
- Tidak menangani **PPh 23** untuk freelance berbentuk badan (CV/PT).
- Tidak membuat file impor e-Bupot/Coretax, bukti potong PDF, atau nomor urut
  bukti potong resmi.
- Tidak ada alur approval/lock masa, import Excel, atau API publik.

## Batasan independensi (aturan keras)

Ini yang membedakan desain ini dari sekadar menambah kolom di modul karyawan:

| Aturan | Konsekuensi |
| --- | --- |
| Semua data modul hidup di 2 tabel: `non_employees`, `non_employee_incomes`. | Tidak ada migrasi yang menyentuh tabel existing; rollback = drop 2 tabel. |
| Tabel lain hanya **dibaca**: `pay_periods`, `work_bases`, `pph_configs`, `ptkp_rates`, `ter_rates`, `progressive_rates`, `employees` (khusus cek NIK ganda). | Tidak ada efek samping ke payroll/absensi walaupun modul dihapus. |
| Paket `internal/modules/nonemployee` **tidak** mengimpor `pph`. | Tidak ada siklus; tarif dibaca lewat SQL, bukan lewat kode modul PPh. |
| `pph` **boleh** mengimpor `nonemployee` satu arah (hanya untuk menarik laporan). | Arah ketergantungan tunggal dan mudah dibaca. |
| Non karyawan tidak pernah masuk `employee_period_members`, `employee_pph`, atau `pay_records`. | Angka payroll & laporan karyawan tidak bergeser sedikit pun. |
| Kode non karyawan berprefix `NE-`. | Tidak mungkin bentrok dengan `employees.employee_code`. |

## Model data

### `non_employees` — master penerima

| Kolom | Tipe | Catatan |
| --- | --- | --- |
| `id`, `uuid` | bigint, char(36) | pola tabel existing |
| `code` | varchar(30) unik | `NE-0001`, dibuat server |
| `name` | varchar(200) | wajib |
| `category` | enum(`freelance`,`intern`,`komisaris`) | wajib |
| `calc_method` | enum(`bukan_pegawai`,`ter_bulanan`,`ter_harian`,`bebas`) | default per kategori, boleh diubah per orang |
| `nik` | varchar(16) | 16 digit bila diisi |
| `npwp` | varchar(50) | |
| `has_npwp` | tinyint(1) | default 0 |
| `ptkp_status` | varchar(10) | `TK/0`…`K/3`, default `TK/0` saat dipakai |
| `gender` | char(1) | L/P, opsional |
| `work_base_id` | bigint | buku tempat dibebankan |
| `position_title` | varchar(150) | teks bebas ("Konsultan Pajak", "Komisaris Independen") |
| `contract_start`, `contract_end` | date | opsional, untuk intern/freelance |
| `bank_name`, `bank_account_number`, `bank_account_name` | varchar | informasi bayar, tidak dipakai payroll |
| `email`, `phone`, `address` | varchar/text | opsional |
| `is_active` | tinyint(1) | default 1 |
| `notes` | text | |
| `created_by`, `updated_by`, `created_at`, `updated_at`, `deleted_at` | | soft delete |

Index: `code` unik, `uuid` unik, `work_base_id`, `category`, `nik`, `npwp`.

### `non_employee_incomes` — penghasilan per masa

Satu baris = satu penerima × satu masa pajak. Bukan satu baris per invoice:
PPh 21 dipotong dan dilaporkan per masa per penerima (satu bukti potong per
masa), sehingga beberapa pembayaran dalam bulan yang sama digabung sebagai
komponen. Ini juga mencegah tarif progresif dihitung terpisah-pisah sehingga
totalnya lebih rendah dari yang seharusnya.

| Kolom | Tipe | Catatan |
| --- | --- | --- |
| `id`, `uuid` | | |
| `non_employee_id` | bigint | wajib |
| `pay_period_id` | bigint | wajib, FK logis ke `pay_periods` |
| `work_base_id` | bigint | snapshot |
| `period_year`, `period_month` | smallint, tinyint | snapshot untuk laporan cepat |
| `category`, `calc_method` | enum | **snapshot** saat dihitung |
| `pph_config_id` | bigint | konfigurasi tarif yang dipakai |
| `npwp`, `has_npwp`, `ptkp_status` | | **snapshot** identitas pajak |
| `honorarium`, `tunjangan`, `lain_lain` | decimal(15,2) | komponen bruto |
| `gross_income` | decimal(15,2) | jumlah komponen |
| `hari_kerja` | smallint | hanya untuk `ter_harian` |
| `dpp_percent` | decimal(5,2) | 50.00 atau 100.00 |
| `dpp` | decimal(15,2) | dasar pengenaan pajak |
| `ter_category` | varchar(2) | A/B/C untuk metode TER |
| `tax_rate` | decimal(8,4) | tarif efektif (%) untuk tampilan |
| `pph_amount` | decimal(15,2) | PPh terutang |
| `is_dtp` | tinyint(1) | ditanggung pemerintah |
| `pph_deducted` | decimal(15,2) | 0 bila DTP |
| `net_income` | decimal(15,2) | bruto − pph_deducted |
| `payment_date` | date | opsional |
| `reference_no` | varchar(100) | no. kuitansi/invoice internal |
| `notes` | text | |
| audit + `deleted_at` | | |

Index: `(period_year, period_month, work_base_id)`, `(pay_period_id, work_base_id)`,
`(non_employee_id, period_year)`.

## Kategori & matriks pajak

| Kategori | `calc_method` default | DPP | Tarif | PTKP | Biaya jabatan | Kode objek (label ekspor) |
| --- | --- | --- | --- | --- | --- | --- |
| Freelance / tenaga ahli | `bukan_pegawai` | 50% bruto | Pasal 17 progresif | tidak dipakai | tidak ada | 21-100-07 |
| Intern (uang saku bulanan) | `ter_bulanan` | 100% bruto | TER bulanan (kategori A/B/C dari PTKP) | hanya untuk pilih kategori TER | tidak ada | 21-100-03 |
| Intern (dibayar harian) | `ter_harian` | 100% bruto | TER harian | tidak dipakai | tidak ada | 21-100-03 |
| Intern (uang saku belajar) | `bebas` | — | 0% | — | — | — |
| Komisaris (honor tidak teratur) | `ter_bulanan` | 100% bruto | TER bulanan | hanya untuk pilih kategori TER | tidak ada | 21-100-10 (verifikasi) |

Dasar aturan:

- **Bukan pegawai** — PPh 21 = tarif Pasal 17 × 50% bruto per masa. Sejak
  [PMK 168/2023](https://peraturan.go.id/files/permenkeu-no-168-tahun-2023.pdf)
  (berlaku 1 Januari 2024) tidak ada lagi pemisahan berkesinambungan/tidak
  berkesinambungan dan tidak ada pengurangan PTKP; lihat juga
  [petunjuk umum PMK 168/2023](https://news.ddtc.co.id/berita/nasional/1799716/petunjuk-umum-penghitungan-pph-pasal-21-bukan-pegawai-di-pmk-1682023).
- **Penerima tanpa NPWP** — tarif 20% lebih tinggi. Konfigurasi PPh yang ada
  sudah punya `non_npwp_penalty`/`non_npwp_multiplier` (default 1,2) dan
  `nik_as_npwp`; modul ini menghormati keduanya.
- **Komisaris** — yang menerima penghasilan **teratur** masuk definisi pegawai
  tetap (Pasal 1 angka 10 PMK 168/2023) dan harus tetap di modul karyawan.
  Yang menerima penghasilan **tidak teratur** dihitung dengan **TER bulanan**
  menurut Pasal 16 ayat (1) PMK 168/2023, tanpa perhitungan kumulatif tahunan —
  lihat [DDTC](https://news.ddtc.co.id/berita/nasional/1799861/penghitungan-pph-21-terbaru-atas-penghasilan-tidak-teratur-komisaris)
  dan [Ortax](https://ortax.org/subjek-pilihan/6/penghitungan-pph-pasal-21-atas-anggota-dewan-komisaris-atau-dewan-pengawas).
- **Intern** — uang saku rutin diperlakukan sebagai penghasilan pegawai tidak
  tetap (TER); uang saku yang semata-mata tunjangan belajar/transport dapat
  ditandai bebas pajak. Pembeda mahasiswa magang vs karyawan magang dijelaskan
  [Klikpajak](https://klikpajak.id/blog/pajak-magang-dan-cara-menghitung-pph-21-pegawai-magang/).
  Untuk peserta Program Magang Nasional 2026, PPh 21-nya ditanggung pemerintah
  ([PMK 6/2026](https://www.pajak.go.id/sites/default/files/lampiran/Lampiran%20PMK%206%20Tahun%202026.pdf))
  sehingga cukup ditandai **DTP** per baris.
- **TER harian** — ≤ Rp450.000 = 0%; > Rp450.000–Rp2.500.000 = 0,5%;
  > Rp2.500.000 = 1% (Lampiran PP 58/2023).
- **TER bulanan** — kategori A: TK/0, TK/1, K/0; B: TK/2, TK/3, K/1, K/2;
  C: K/3. Tarifnya dibaca dari tabel `ter_rates` milik konfigurasi PPh aktif,
  bukan konstanta baru.

Batas kategori dipakai sebagai peringatan, bukan pengecualian: modul mendeteksi
NIK/NPWP yang sama dengan karyawan lalu mengembalikan `warnings` ("NIK sudah
terdaftar sebagai karyawan; penghasilan teratur komisaris sebaiknya dicatat di
modul karyawan"), tetapi tetap mengizinkan penyimpanan.

## Perhitungan (urutan pasti)

```
bruto   = honorarium + tunjangan + lain_lain
bukan_pegawai : dpp_percent=50 ; dpp=round2(bruto×50%) ; pph=pasal17(dpp)
ter_bulanan   : dpp_percent=100; dpp=bruto ; rate=terRate(kategori_ptkp, bruto)
                pph=round2(bruto×rate/100)
ter_harian    : dpp_percent=100; dpp=bruto ; harian=bruto/hari_kerja
                rate=terHarianRate(harian); pph=round2(harian×rate/100)×hari_kerja
bebas         : pph=0 (dpp tetap dicatat untuk transparansi)
non-NPWP      : pph=round2(pph×1,2) bila non_npwp_penalty aktif
DTP           : pph_deducted=0, pph_amount tetap
net_income    = round2(bruto−pph_deducted)
tax_rate      = pph_amount/dpp×100 (0 bila dpp=0)
```

Pembulatan 2 desimal di setiap langkah; DPP dibulatkan sebelum tarif progresif.
Pasal 17 memakai lapisan 5% / 15% / 25% / 30% / 35% (batas 60 jt / 250 jt /
500 jt / 5 M) sebagai konstanta fallback, dan tabel `progressive_rates` bila
konfigurasi tersedia.

**DTP tidak diwarisi** dari `pph_configs.is_dtp`. Kolom itu adalah saklar demo
untuk karyawan (saat ini bernilai 1 di database), jadi kalau diwarisi semua PPh
non karyawan akan tampil nol. DTP di modul ini selalu keputusan per baris.

## Alur kerja

1. HR mendata penerima di **Data Non Karyawan** (sekali per orang).
2. HR mencatat penghasilan di **PPh Non Karyawan** untuk satu masa: isi
   komponen, pilih masa, tekan *Hitung* (pratinjau), lalu simpan.
3. Server menghitung dan menyimpan snapshot identitas + tarif.
4. **Rekap Masa** menampilkan per penerima & per kategori, bisa ekspor.
5. **Laporan Tahunan** menampilkan matriks 12 bulan per penerima, bisa ekspor.
6. Laporan Tahunan PPh 21 karyawan menampilkan satu blok tambahan berisi total
   non karyawan yang ditarik dari modul ini (read-only).

## API

Semua di bawah `/api/v1`, Bearer token, izin sesuai tabel.

| Method | Path | Izin | Guna |
| --- | --- | --- | --- |
| GET | `/non-employees/periods` | view non employees | opsi masa (pay_periods) |
| GET | `/non-employees/options` | view non employees | opsi ringkas untuk select |
| GET | `/non-employees` | view non employees | daftar + filter `search`, `category`, `is_active`, `work_base_id` |
| POST | `/non-employees` | manage non employees | tambah |
| GET | `/non-employees/{id}` | view non employees | detail + riwayat 12 bulan terakhir |
| PUT | `/non-employees/{id}` | manage non employees | ubah |
| DELETE | `/non-employees/{id}` | manage non employees | hapus (ditolak bila ada riwayat) |
| POST | `/non-employees/pph/preview` | manage non employee pph data | hitung tanpa simpan |
| GET | `/non-employees/pph/recap` | view non employees | rekap satu masa |
| POST | `/non-employees/pph/incomes` | manage non employee pph data | simpan penghasilan (hitung ulang di server) |
| PUT | `/non-employees/pph/incomes/{id}` | manage non employee pph data | ubah + hitung ulang |
| DELETE | `/non-employees/pph/incomes/{id}` | manage non employee pph data | hapus |
| POST | `/non-employees/pph/recalculate` | manage non employee pph data | hitung ulang semua baris satu masa |
| GET | `/non-employees/pph/annual` | view non employees | matriks tahunan |
| GET | `/non-employees/pph/recap/export` | export non employee pph | XLSX rekap masa |
| GET | `/non-employees/pph/annual/export` | export non employee pph | XLSX tahunan |

Bentuk respons mengikuti idiom repo: master memakai `{data:[...]}` /
`{data:{...}}` + `{message}`; rekap & tahunan memakai objek dengan `rows`,
`stats`, `filters` (meniru `pph/annual.go`); error 422
`{message, errors:{field:[msg]}}`.

### `GET /non-employees/pph/recap?period_id=&work_base_id=&category=&search=`

```json
{
  "period": {"id": 12, "name": "Desember 2026", "period_month": 12, "period_year": 2026},
  "work_base": {"id": 1, "code": "BASE-01", "name": "Utama"},
  "rows": [{
    "id": 9, "non_employee_id": 3, "code": "NE-0003", "name": "Budi Santoso",
    "category": "komisaris", "category_label": "Komisaris",
    "calc_method": "ter_bulanan", "nik": "3210...", "npwp": "", "has_npwp": false,
    "ptkp_status": "K/1", "honorarium": 15000000, "tunjangan": 0, "lain_lain": 0,
    "gross_income": 15000000, "dpp_percent": 100, "dpp": 15000000,
    "ter_category": "B", "tax_rate": 6, "pph_amount": 900000,
    "is_dtp": false, "pph_deducted": 900000, "net_income": 14100000,
    "payment_date": "2026-12-05", "reference_no": "KW/2026/12/07", "notes": ""
  }],
  "by_category": [{"category": "komisaris", "label": "Komisaris", "count": 1,
                   "gross_income": 15000000, "pph_amount": 900000, "pph_deducted": 900000}],
  "stats": {"total_penerima": 1, "total_bruto": 15000000, "total_dpp": 15000000,
            "total_pph": 900000, "total_dtp": 0, "total_dipotong": 900000},
  "config": {"id": 1, "version": 1, "calculation_method": "ter"},
  "filters": {"period_id": 12, "work_base_id": 1, "category": null, "search": ""}
}
```

### `GET /non-employees/pph/annual?year=&work_base_id=&search=&non_employee_id=`

Meniru `pph/annual.go`: `rows` berisi `monthly_pph` (kunci "1".."12"),
`total_pph_report`, `total_bruto`, `total_dipotong`, plus `by_category`,
`monthNames`, `availableYears`, `filters`.

## Halaman & menu

Menu baru (grup sendiri, setelah **PPh 21**):

| Menu | Route | Izin |
| --- | --- | --- |
| Data Non Karyawan | `/admin/non-employee` | `view non employees` |
| PPh Non Karyawan | `/admin/non-employee/pph` | `view non employees` (aksi: `manage non employee pph data`) |
| Laporan PPh Non Karyawan | `/admin/non-employee/laporan` | `view non employees` |

Izin baru (4): `view non employees`, `manage non employees`,
`manage non employee pph data`, `export non employee pph`.

Halaman **PPh Non Karyawan** adalah halaman kerja: pilih masa lewat tab
work base + dropdown masa, daftar penerima pada masa itu (yang belum dicatat
tetap tampil dengan penanda "Belum dicatat"), tombol *Catat Penghasilan* /
*Ubah*, dan kartu ringkasan. Halaman **Laporan** memuat matriks 12 bulan +
subtotal kategori + ekspor.

## Integrasi read-only ke Laporan Tahunan PPh 21

`GET /api/v1/pph/annual` mendapat satu kunci tambahan:

```json
"non_employee": {
  "source": "modul non karyawan",
  "stats": {"count": 4, "total_bruto": 62000000, "total_pph": 3100000, "total_dipotong": 3100000},
  "rows": [{"non_employee_id": 3, "name": "Budi Santoso", "category": "komisaris",
            "gross_income": 15000000, "pph_amount": 900000, "pph_deducted": 900000}]
}
```

- Hanya bila `include_non_employee` tidak bernilai `0` (default ikut).
- Ekspor `Laporan_PPh21_<tahun>.xlsx` mendapat sheet kedua
  `PPh Non Karyawan` bila ada baris.
- Tidak ada tombol/aksi tulis dari modul PPh ke modul non karyawan; angka
  karyawan (`stats`, `rows`, `december_breakdown`) tidak berubah.

## Kasus tepi & aturan validasi

| Kasus | Perilaku |
| --- | --- |
| Konfigurasi PPh belum ada | Metode `bukan_pegawai` tetap jalan (bracket Pasal 17 bawaan); `ter_bulanan`/`ter_harian` → 422 "Konfigurasi PPh belum ada…" |
| `ptkp_status` kosong | Dipakai `TK/0` untuk mencari kategori TER, disimpan apa adanya |
| Bruto ≤ 0 | 422 "Penghasilan bruto harus lebih dari 0." |
| `ter_harian` tanpa `hari_kerja` | 422 "Hari kerja wajib diisi untuk penghasilan harian." |
| Masa sudah di-lock / tutup buku | Tidak ada konsep lock di fase 1 (dicatat sebagai non-tujuan) |
| Hapus master yang punya riwayat | 422 "Non karyawan sudah punya riwayat penghasilan; nonaktifkan saja." |
| Ubah kategori/`calc_method` master | Hanya memengaruhi baris baru; baris lama memakai snapshot |
| Ubah baris lama | Dihitung ulang dengan tarif konfigurasi **aktif** dan `pph_config_id` diperbarui |
| Tarif konfigurasi berubah | Angka lama tetap sampai tombol *Hitung Ulang* masa ditekan |
| DTP | Per baris; `pph_amount` tetap tercatat, `pph_deducted` = 0 |
| NIK sama dengan karyawan | Simpan tetap boleh, respons menyertakan `warnings` |
| Non karyawan nonaktif | Masih muncul di laporan masa lalu, tidak muncul di opsi pencatatan baru |

## Risiko & pertanyaan terbuka

1. **Format laporan HR belum ada.** Rekap masa + matriks tahunan adalah bentuk
   paling netral; perubahan kolom nanti hanya di penyajian.
2. **Kode objek pajak.** 21-100-03 (pegawai tidak tetap) dan 21-100-07 (tenaga
   ahli) dipakai sebagai label; 21-100-10 untuk komisaris berasal dari
   PER-14/PJ/2013 dan **perlu diverifikasi** ke PER-11/PJ/2025 sebelum dipakai
   untuk e-Bupot. Fase 1 hanya label ekspor.
3. **PPh 23** untuk freelance berbentuk badan belum ditangani; kalau nanti
   perlu, tambah `tax_subject` + tarif 2% tanpa membongkar tabel.
4. **Komisaris yang merangkap pegawai tetap** harus tetap di modul karyawan;
   modul hanya memperingatkan.
5. **DTP 2026** hanya untuk kriteria tertentu (PMK 105/2025 untuk karyawan
   sektor padat karya, PMK 6/2026 untuk peserta pemagangan); karena itu tidak
   dijadikan default.
6. **`extra_employees`/Karyawan Titipan** tidak disentuh dan tidak dipakai ulang.

## Catatan implementasi (2026-11-26)

Penyimpangan kecil dari desain awal, semuanya tanpa mengubah perilaku modul lain:

1. **Ekspor memakai `excelize`** (sudah menjadi dependensi proyek), bukan salinan
   penulis XLSX manual. Hasilnya: header berwarna, angka berformat ribuan, baris
   TOTAL tebal, panel beku, dan lebar kolom.
2. **`pph/xlsx.go` diperluas menjadi penulis multi-sheet** (`writeXLSXMulti`).
   Sheet karyawan `PPh 21` tetap ditulis dengan bentuk yang sama; hanya ada
   tambahan sheet kedua `PPh Non Karyawan` bila ada datanya.
3. **NIK pada baris penghasilan** dibaca dari master (tidak disnapshot). Yang
   disnapshot tetap NPWP, status NPWP, PTKP, kategori, metode, dan
   `pph_config_id` — sama seperti desain.
4. **Laporan tahunan** mengembalikan tambahan `monthly_totals` (total PPh per
   bulan) untuk dipakai UI; kunci lain sesuai desain.
5. **`periods` & `options`** disediakan di modul sendiri supaya pengguna dengan
   izin `view non employees` saja tidak perlu izin `view pph`.

