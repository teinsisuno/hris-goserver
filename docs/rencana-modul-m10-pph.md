# Rencana Teknis M10 — PPh 21

**Tanggal:** 7 Desember 2026
**Prasyarat:** M3 Employee, M8 BPJS (commit `deb86de`), dan M9 Non-Employee (commit `31f9e13`, merge/push `8fc75dd`) selesai. M8 menyediakan `bpjs.ReadService`; M9 menyediakan `nonemployee.ReadService`/`ReportRows`. PPh menjadi pemilik konfigurasi/tarif dan hasil PPh karyawan.
**Dasar:** `docs/inventaris-m10-pph.md`, `docs/rencana_pengerjaan_upgrade_v2.md` §10A, `docs/catatanku.md`, `docs/rencana-modul-m9-non-employee.md` §5–§6 dan §16–§17, `docs/inventaris-m9-non-employee.md`, `docs/rencana-modul-m8-bpjs.md` §5–§6 dan §16–§17, `docs/inventaris-m8-bpjs.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, dan `docs/inventaris-m1-data-master.md`.
**Sifat:** M10 menjadikan PPh pemilik tunggal konfigurasi/tarif PPh 21 dan `employee_pph`, menegakkan konfigurasi berbasis tanggal periode, memperbaiki kalkulasi bulanan/Desember, serta menyediakan kontrak baca untuk Payroll (M11), Reports (M12), dan Non-Employee (M9).
**Larangan:** jangan menyentuh engine/tabel/route Supervisor; jangan mengubah definisi karyawan aktif (SCH-01); jangan menambah DSN/pool kedua; jangan menulis tabel Payroll/BPJS/Non-Employee/Employee; jangan mengubah nominal historis secara otomatis; jangan mengubah `pay_records`.

---

## 0. Ringkasan Keputusan (usulan)

| # | Keputusan | Usulan |
|---|-----------|--------|
| K-1 | Resource RBAC M10 | **4 resource**: `pph_roster`, `pph_configs`, `pph_report`, `pph_export` |
| K-2 | Pemilihan konfigurasi | Berdasarkan **tanggal periode**, bukan `is_active`; versi lama tetap terbaca |
| K-3 | Integritas versi | Versi terbit **immutable**; versi aktif hanya boleh diedit sebelum dipakai `employee_pph` |
| K-4 | Metode bulanan | `ter` tetap TER bulanan; `progressive` memakai metode disetahunkan ÷ 12 |
| K-5 | Metode PPh | `gross` dan `net` diimplementasikan; `gross_up` ditunda dan ditolak eksplisit sampai M11 |
| K-6 | Desember | Menulis PPh final Desember = PPh setahun − Jan–Nov |
| K-7 | PTKP/TER hilang | Tolak `422`; error DB dipropagasikan; tidak ada fallback diam-diam |
| K-8 | Work base/duplikat | Satu baris per karyawan × periode; karyawan di beberapa buku ditolak eksplisit |
| K-9 | Lock payroll | Generate/koreksi/hapus ditolak bila `pay_records.status='locked'`; `generated` diberi peringatan |
| K-10 | Kontrak baca | Subpackage `pph/readservice`; migrasikan Non-Employee dan Reports; Payroll memakai di M11 |
| K-11 | Grant role | Pertahankan grant lama lewat mapping; `view pph` juga memberi `pph_configs` V (usulan) |
| K-12 | Bersih-bersih/gate | Hapus route mati setelah verifikasi; G-M10 digabung ke **G-CORE** |

Keputusan yang masih perlu persetujuan ada di §14.

---

## 1. Tujuan M10

1. Menjadikan PPh **pemilik tunggal** `pph_configs`, `ptkp_rates`, `ter_rates`, `progressive_rates`, dan `employee_pph`.
2. Menerapkan **RBAC V/C/U/D** dan **management view-only** pada seluruh route PPh.
3. Menegakkan **periode, work base aktif, membership, dan konfigurasi yang berlaku pada periode**.
4. Menyimpan **snapshot konfigurasi dan komponen** pada setiap baris `employee_pph` agar laporan historis tidak berubah saat config diedit.
5. Memperbaiki **kalkulasi bulanan** (TER/progresif) dan **rekonsiliasi Desember**.
6. Menerapkan perilaku **gross/net**, DTP, penalti Non-NPWP, dan validasi PTKP/NPWP secara eksplisit.
7. Menyediakan **kontrak baca** yang stabil untuk Payroll (M11), Reports (M12), dan Non-Employee (M9) tanpa impor melingkar.
8. Menutup **race/partial write**: generate dan publish transaksional, error tidak ditelan.
9. Membersihkan route, permission, halaman, dan helper yang mati.
10. Menyiapkan hasil PPh sebagai **sumber potongan PPh Payroll (M11)** dan laporan tahunan.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Cakupan |
|------|---------|
| Konfigurasi | `pph_configs`: umum, PTKP, TER, progresif, publish versi, riwayat versi |
| Pajak karyawan | `employee_pph`: roster, generate, hitung ulang, koreksi, hapus |
| Kalkulasi | TER bulanan, progresif bulanan/disetahunkan, biaya jabatan, PTKP, penalti Non-NPWP, DTP, gross/net |
| Desember | Rekonsiliasi tahunan, PPh final Desember, `pph_paid_until_nov` |
| Laporan | Laporan tahunan karyawan, ringkasan non-karyawan, ekspor XLSX |
| RBAC/ownership | Katalog, mapping permission, `dbpolicy`, route guard, UI guard |
| Frontend | Route/menu/tombol Admin PPh 21 |
| Kontrak | `pph/readservice` untuk Payroll/Reports/Non-Employee |
| Dokumentasi | Inventaris, rencana, hasil, skrip integritas |
| Data | Laporan integritas read-only; tidak ada rewrite otomatis |

### 2.2 Out of scope

| Area | Alasan |
|------|--------|
| Integrasi potongan PPh ke `pay_records`/slip | M11 Payroll; M10 hanya menghasilkan `employee_pph` |
| Pembacaan `employee_pph` oleh Payroll | Milik M11; M10 hanya menyediakan kontrak |
| PPh Non-Karyawan (bukan pegawai, TER harian, bebas) | Milik M9; M10 hanya menyediakan konfigurasi/tarif |
| Backend/Halaman Supervisor | Fase Supervisor setelah G-CORE |
| Gross-up penuh | Perlu definisi payroll M11; M10 menolak eksplisit |
| Perubahan skema besar / drop kolom | Risiko tinggi; kolom lama dipertahankan |
| Mengubah data historis/`pay_records` | Tidak boleh; hanya dilaporkan |
| Self-service karyawan | Tidak ada; modul back-office |

---

## 3. Inventaris dan Koreksi

Angka baseline lengkap ada di `docs/inventaris-m10-pph.md`. Ringkasan koreksi:

| Temuan baseline | Koreksi M10 |
|-----------------|-------------|
| 14 route PPh, guard `RequirePermission` | 14 route final, V/C/U/D + `RequireManagementReadOnly` |
| 5 permission Core, 4 menjadi deferred | 4 resource baru; mapping eksplisit; katalog 42 → 46 |
| 0 baris `permission_scopes` PPh | Migrasi kumulatif; grant lama dipertahankan |
| 5 tabel tanpa `dbpolicy` | `OwnerPPh` + 5 rule |
| Config dipilih `is_active` terbaru | `ConfigForDate(periode)` |
| Edit config mengubah versi terbit | Versi terbit immutable; edit aktif hanya sebelum dipakai |
| Error DB ditelan | Propagasikan; transaksi untuk publish/save |
| `calculation_method`/`pph_method` tidak dipakai | Implementasi TER/progresif dan gross/net |
| Desember tidak menulis PPh final | True-up Desember |
| Laporan tahunan memakai config aktif | Snapshot `pph_config_id` per baris |
| PTKP/TER hilang → 0/fallback | Tolak `422` |
| Generate delete-lalu-insert | Transaksi penuh |
| Tidak ada lock guard | Guard `pay_records.status='locked'` |
| Roster tidak memfilter work base | Filter + tolak duplikat lintas buku |
| Gaji dari `PeriodByMonth` | Pakai `period_id` terpilih |
| Reports/Non-Employee query langsung | Migrasi ke `pph/readservice` |
| Frontend permission lama | `meta.resource`/scope + tombol disabled |
| `/config/versions` dan 5 redirect mati | Hapus setelah verifikasi |

---

## 4. Prinsip Data dan Aturan Bisnis

### 4.1 Periode, work base, dan membership

**Aturan wajib untuk semua endpoint PPh:**

1. `pay_period_id` wajib > 0; baris `pay_periods` ada dan `deleted_at IS NULL`.
2. `work_base_id` wajib > 0; baris `work_bases` ada, `deleted_at IS NULL`, dan **`is_active = 1`**. M10 memakai helper lokal karena `payroll.LoadWorkBase` belum memeriksa `is_active`.
3. Karyawan harus ada di `employee_period_members` untuk pasangan periode × work base. Karyawan di luar membership ditolak `422` dengan nama karyawan dan work base.
4. Baris `employees` harus `deleted_at IS NULL`.
5. `employee_pph` adalah **satu baris per karyawan × periode**. `work_base_id` adalah snapshot buku saat baris dibuat.
6. Bila karyawan terdaftar di lebih dari satu work base pada periode yang sama:
   - roster hanya menampilkan baris milik work base terpilih;
   - generate menolak karyawan tersebut dengan `422` dan daftar nama;
   - tidak ada pemindahan baris otomatis dari buku lain.
7. Semua daftar, generate, laporan, dan ekspor difilter `period_id`/`year` **dan** `work_base_id`.
8. Work base adalah buku pengelolaan, bukan otorisasi cabang. Satu instance tetap satu cabang.

### 4.2 Konfigurasi dan versi

**Definisi:**

- `is_active` = versi terbit terbaru yang ditampilkan di UI konfigurasi.
- Konfigurasi yang **berlaku untuk suatu periode** = baris `deleted_at IS NULL` dengan `effective_date` terbesar yang **≤ akhir periode** dan (`end_date IS NULL` atau `end_date ≥ akhir periode`).
- Pemilihan konfigurasi **tidak** memakai `is_active`, karena `configPublish` menonaktifkan versi lama. `is_active` hanya untuk UI/versi terbaru.
- Versi terbit menyimpan tarif PTKP/TER/progresif sendiri; versi lama tidak berubah saat versi baru diterbitkan.

**Aturan:**

1. `effective_date` wajib dan valid. Dua versi non-deleted tidak boleh memiliki `effective_date` yang sama; `configPublish` pada tanggal yang sama memperbarui versi tersebut, bukan membuat duplikat.
2. Publish versi baru:
   - menutup versi sebelumnya dengan `end_date = effective_date baru − 1 hari` dan `is_active = 0`;
   - membuat baris `pph_configs` baru (`version = MAX(version)+1`, `is_active = 1`);
   - mengkloning seluruh `ptkp_rates`, `ter_rates`, dan `progressive_rates` dari versi sebelumnya;
   - seluruh proses dalam **satu transaksi**; error apa pun membatalkan semuanya.
3. **Versi terbit immutable.** `configSaveGeneral/Ptkp/Ter/Progressive` hanya boleh mengubah versi aktif bila versi itu **belum dipakai** oleh satu pun baris `employee_pph`. Bila sudah dipakai → `422` “Terbitkan versi baru; versi ini sudah dipakai perhitungan.”
4. Penghapusan konfigurasi tidak disediakan. Versi lama dipertahankan untuk audit.
5. Semua update tarif memakai transaksi; setiap ID tarif harus milik `pph_config_id` yang aktif. Tidak ada update parsial yang ditelan.
6. `description` maksimum **1000 karakter** (kolom `pph_configs.description` bertipe `text`; batas praktis untuk UI).
7. `scope_type`, `scope_id`, dan `synced_at` adalah reserved; tidak diekspos UI.
8. Bila tidak ada konfigurasi yang berlaku untuk periode → `422` dengan instruksi membuka Konfigurasi PPh.
9. `GET /config` menampilkan versi aktif dan tarifnya. `GET /config/versions` dipertahankan hanya bila UI menampilkan riwayat; bila tidak, route dihapus (lihat §8).

### 4.3 Profil karyawan: NPWP dan PTKP

1. NPWP/PTKP dibaca dari `employee_profiles`; PPh tidak menulis profil.
2. `ptkp_status` kosong → **TK/0** dengan peringatan pada respons, bukan fallback diam-diam.
3. `ptkp_status` tidak ada di `ptkp_rates` versi yang berlaku → `422` per karyawan; PPh tidak memakai angka 54.000.000 sebagai fallback.
4. `has_npwp` efektif = `employee_profiles.has_npwp` **atau** `pph_configs.nik_as_npwp = 1`.
5. Bila `nik_as_npwp = 0`, NIK **tidak** boleh disimpan/ditampilkan sebagai NPWP. Bila `nik_as_npwp = 1`, NIK boleh menjadi NPWP efektif.
6. Bila `has_npwp = 1` tetapi NPWP dan NIK kosong → peringatan; penalti Non-NPWP mengikuti `has_npwp` efektif.
7. Format NIK/NPWP divalidasi ringan (digit, panjang 16/15) sebagai peringatan, bukan blokir, agar data lama tetap dapat diproses.
8. `rosterUpdate` hanya boleh mengubah `ptkp_status` ke status yang ada di `ptkp_rates` versi baris tersebut; nilai lain ditolak `422`.

### 4.4 Perhitungan bulanan

**Komponen bruto:**

```
gross = gaji_pokok + premi + tunjangan + lembur_bonus_thr
        + bpjs_jkk_perusahaan + bpjs_jkm_perusahaan + bpjs_kes_perusahaan
```

- `premi` = `PREMI + INSENTIF` dari `payroll.SalaryValues`.
- `tunjangan` = `TUNJANGAN + TUNJANGAN_MASA_KERJA + TUNJANGAN_LAIN`.
- `lembur_bonus_thr` = total `employee_overtime.nominal + insentif` pada periode terpilih.
- Iuran perusahaan JKK/JKM/KES adalah manfaat kena pajak; JHT/JP perusahaan tidak dimasukkan.

**Pengurang:**

```
biaya_jabatan = min(500.000, 5% × gross)          # per bulan
pengurang     = biaya_jabatan + bpjs_jht_karyawan + bpjs_jp_karyawan + bpjs_kes_karyawan
netto         = max(0, gross − pengurang)
```

**Metode `ter`:**

- Kategori TER: A untuk TK/0, TK/1, K/0; B untuk TK/2, TK/3, K/1, K/2; C untuk K/3.
- Tarif diambil dari `ter_rates` versi yang berlaku untuk periode, berdasarkan `gross` bulanan.
- `pph_amount = round2(gross × rate / 100)`.
- Bila `non_npwp_penalty = 1` dan `has_npwp` efektif false → `pph_amount × non_npwp_multiplier` (default 1,20).
- Bila tabel TER untuk kategori tersebut kosong → `422` “Tabel TER belum tersedia untuk periode ini.”

**Metode `progressive` (bulanan disetahunkan):**

```
annualized_netto = netto × 12
pkp              = floor(max(0, annualized_netto − ptkp) / 1000) × 1000
pph_setahun      = progressive_tax(config, pkp)
pph_amount       = round2(pph_setahun / 12)
```

- Penalti Non-NPWP diterapkan pada `pph_setahun` sebelum dibagi 12.
- `progressive_tax` memakai `progressive_rates` versi yang berlaku; bila kosong → `422`.

**Metode PPh (`pph_method`):**

| Metode | `pph_amount` | `pph_deducted` | Catatan |
|--------|--------------|----------------|---------|
| `gross` | dihitung | = `pph_amount` | Ditanggung karyawan |
| `net` | dihitung | `0` | Ditanggung perusahaan tanpa gross-up; gaji tidak berubah |
| `gross_up` | dihitung | `0` | **Ditunda**; M10 menolak `422` sampai formula payroll M11 disetujui |

**DTP:**

- `is_dtp` global (`pph_configs.is_dtp=1`) atau per baris (`employee_pph.is_dtp=1`) → `pph_deducted = 0`, `pph_amount` tetap tercatat.
- DTP per baris boleh diubah lewat koreksi.

**Pembulatan dan snapshot:**

- Nominal 2 desimal; tarif 4 desimal bila perlu.
- `pph_rate` menyimpan tarif tabel untuk TER, dan **tarif efektif** (`pph_amount / gross × 100`) untuk progresif.
- Yang disimpan per baris: `pph_config_id`, `work_base_id`, `calculation_method`, `pph_method`, `npwp`, `nik`, `has_npwp`, `ptkp_status`, seluruh komponen bruto/pengurang, `gross_income`, `netto_income`, `pph_rate`, `pph_amount`, `pph_deducted`, `is_dtp`.
- PPh tidak pernah diterima dari klien pada generate; selalu dihitung server.
- Tidak ada fallback diam-diam: PTKP, TER, progresif, dan error DB harus eksplisit.

### 4.5 Desember dan laporan tahunan

**Rekonsiliasi Desember:**

1. Saat generate periode Desember, setelah baris Desember dibuat, hitung tahunan dari seluruh baris karyawan pada tahun tersebut (semua work base, karena PPh tahunan bersifat per karyawan):
   - `bruto_setahun` = jumlah `gross_income` Jan–Des;
   - `biaya_jabatan_setahun` = `min(6.000.000, jumlah biaya_jabatan bulanan)`;
   - `jht_setahun` dan `jp_setahun` = jumlah potongan karyawan JHT/JP (BPJS Kesehatan karyawan tidak dikurangkan);
   - `netto_setahun` = `max(0, bruto − biaya_jabatan − jht − jp)`;
   - `ptkp` dari baris terakhir/Desember;
   - `pkp` = `floor(max(0, netto_setahun − ptkp) / 1000) × 1000`;
   - `pph_setahun` = `progressive_tax(config, pkp)`, dikali penalti Non-NPWP bila berlaku;
   - `pph_jan_nov` = jumlah `pph_amount` Jan–Nov;
   - `pph_desember` = `max(0, pph_setahun − pph_jan_nov)`.
2. Baris Desember menyimpan:
   - `annualized_income = netto_setahun`;
   - `pkp = pkp`;
   - `pph_paid_until_nov = pph_jan_nov`;
   - `pph_amount = pph_desember` (**angsuran final**, bukan total setahun);
   - `pph_deducted` mengikuti `pph_method`/DTP;
   - `pph_rate` = tarif efektif tahunan (`pph_setahun / pkp × 100`, atau 0 bila PKP 0);
   - `is_december_calc = 1`.
3. Dengan begitu jumlah `pph_amount` Jan–Des = PPh setahun; laporan tahunan tidak menghitung ganda.
4. Bila Jan–Nov dihitung ulang setelah Desember, Desember menjadi **stale**. UI menandai “Perhitungan Desember perlu diperbarui”; generate ulang Desember (force) memperbaikinya.
5. Bila `pph_jan_nov > pph_setahun`, `pph_desember = 0`; selisih lebih ditampilkan sebagai informasi, tidak dipotong negatif.
6. `pph_method=gross_up` tetap ditolak pada Desember sampai formula M11 disetujui.

**Laporan tahunan:**

1. `GET /annual` membaca `employee_pph` per `year` × `work_base_id`, dikelompokkan per karyawan × 12 bulan.
2. Matriks bulanan memakai `pph_amount` per bulan; Desember adalah angsuran final.
3. Detail karyawan memakai **snapshot** `pph_config_id` per baris (config terakhir/Desember) untuk breakdown tahunan; bila snapshot tidak lengkap, tampilkan peringatan, bukan diam-diam memakai config aktif.
4. `ptkp_status`/`has_npwp` detail memakai baris terakhir.
5. `availableYears` difilter ke tahun yang punya data pada work base terpilih.
6. Ringkasan Non-Karyawan tetap memakai `nonemployee.ReadService.ReportRows`; `include_non_employee=0` berlaku untuk layar **dan** ekspor.
7. Ekspor XLSX memakai data yang sama dengan layar.
8. **Catatan lintas buku:** true-up Desember bersifat per karyawan (menggabungkan seluruh baris tahun itu). Laporan tetap menampilkan work base terpilih. Bila karyawan berpindah buku dalam satu tahun, detail menampilkan peringatan bahwa total tahunan mencakup buku lain; angka per buku tidak dijumlahkan ulang secara otomatis.

### 4.6 Roster, generate, koreksi, dan hapus

1. **Roster index** wajib `period_id` + `work_base_id` aktif; daftar karyawan dari `employee_period_members`; baris PPh difilter work base. Karyawan tanpa baris tampil “Belum dihitung”.
2. **Generate**:
   - validasi periode, work base aktif, konfigurasi berlaku, membership, duplikat lintas buku, dan lock payroll;
   - ambil seluruh karyawan periode × work base;
   - bila `force=false`, karyawan yang sudah punya baris dilewati;
   - bila `force=true`, baris lama diganti;
   - seluruh proses dalam **satu transaksi**; error apa pun membatalkan seluruh generate (keputusan D-8);
   - tidak menulis `pay_records`.
3. **Hitung ulang** adalah generate dengan `force=true`. Konfirmasi UI tetap ada.
4. **Koreksi (`PUT /roster/{id}`)**:
   - hanya field yang diizinkan: komponen bruto, `biaya_jabatan`, potongan karyawan, `ptkp_status`, `has_npwp`, `pph_rate`, `pph_amount`, `is_dtp`;
   - `employee_id`, `pay_period_id`, `work_base_id`, `pph_config_id` **immutable**;
   - server menghitung ulang `gross_income`, `total_pengurang`, `netto_income`;
   - bila `pph_amount` dikirim, nilainya dipakai sebagai override eksplisit; bila tidak, server menghitung ulang dari konfigurasi/komponen;
   - `pph_deducted` dihitung dari `is_dtp`/`pph_method`;
   - ditolak bila payroll `locked`.
5. **Hapus (`DELETE /roster/{id}`)**:
   - ditolak bila payroll `locked`;
   - menghapus baris (tabel tidak punya soft delete);
   - dicatat di audit log platform;
   - setelah hapus, karyawan tampil “Belum dihitung” dan Desember ditandai stale.
6. Setelah generate/koreksi/hapus, respons menyertakan peringatan bila payroll sudah `generated` agar payroll di-generate ulang (M11).

### 4.7 Ekspor dan laporan

1. Ekspor tahunan memuat sheet karyawan (12 bulan + total) dan sheet Non-Karyawan bila ada.
2. Ekspor memakai filter `year`, `work_base_id`, `search`, dan `include_non_employee` yang sama dengan layar.
3. Format kolom/berkas dipertahankan agar kontrak frontend dan pengguna tidak berubah.
4. Tidak ada query duplikat yang berbeda dari layar.

### 4.8 Data historis

- `employee_pph` kosong; tidak ada migrasi/backfill yang diperlukan.
- `pph_configs` id 1 tetap dipakai; M10 tidak mengubah `effective_date`, tarif, atau `is_dtp` secara otomatis.
- Dua `non_employee_incomes` yang menunjuk config 1 tetap valid; M10 tidak menulis tabel M9.
- Bila pemilik data ingin mengubah tarif, ia menerbitkan versi baru; versi lama tetap untuk audit.

### 4.9 Lock dan status payroll

| Kondisi | Perilaku |
|---------|----------|
| `pay_records.status='locked'` untuk karyawan terdampak | Generate/koreksi/hapus **403** |
| `pay_records.status='generated'` | Operasi diizinkan, respons memberi peringatan “payroll sudah digenerate; generate ulang payroll setelah PPh” |
| Tidak ada `pay_records` | Operasi normal |
| `pay_records.status='draft'` | Operasi normal |

PPh **tidak menulis** `pay_records`; integrasi potongan adalah M11.

### 4.10 Validasi dan error

1. Semua error DB dikembalikan sebagai `500` dengan pesan aman; tidak ada `_ =` yang menelan error pada alur tulis/baca penting.
2. Validasi input → `422` dengan field errors.
3. Konflik versi/duplikat → `422` dengan pesan yang menjelaskan tindakan.
4. Lock → `403`.
5. Generate mengembalikan ringkasan `generated`, `skipped`, `replaced`, `warnings`, `errors`, dan `config` yang dipakai.
6. Tidak ada angka PPh yang “diam-diam 0” karena config/tarif hilang.

---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Hak M10 | Hak modul lain |
|-------|---------|---------|----------------|
| `pph_configs` | PPh | CRUD (tanpa delete) | Read-only lewat `pph/readservice` |
| `ptkp_rates` | PPh | CRUD | Read-only lewat `pph/readservice` |
| `ter_rates` | PPh | CRUD | Read-only lewat `pph/readservice` |
| `progressive_rates` | PPh | CRUD | Read-only lewat `pph/readservice` |
| `employee_pph` | PPh | CRUD | Read-only lewat `pph/readservice` |
| `employees`, `employee_profiles`, `employee_period_members` | Employee (M3) | Read-only | Pemilik menulis |
| `employee_salaries`, `employee_salary_components`, `salary_components` | Employee/Payroll | Read-only via resolver | Pemilik menulis |
| `employee_overtime` | Attendance (M7) | Read-only | Pemilik menulis |
| `employee_bpjs` | BPJS (M8) | Read-only via `bpjs.ReadService` | Pemilik menulis |
| `non_employees`, `non_employee_incomes` | Non-Employee (M9) | Read-only via `nonemployee.ReadService` | Pemilik menulis |
| `pay_periods`, `pay_records` | Payroll (M11) | Read-only | Pemilik menulis |
| `work_bases` | Org (M2) | Read-only | Pemilik menulis |
| `users` | Org (M2) | Read-only (FK audit) | Pemilik menulis |

**Aturan `dbpolicy`:**

- `OwnerPPh` sudah ada di `internal/platform/dbpolicy/policy.go`.
- Tambah 5 rule: `pph_configs`, `ptkp_rates`, `ter_rates`, `progressive_rates`, `employee_pph` → `OwnerPPh`, `ReadAll: true`.
- Tes memastikan:
  - PPh boleh menulis kelima tabel.
  - Payroll/BPJS/Non-Employee/Employee/Org/Reports tidak boleh menulis tabel PPh.
  - PPh tidak boleh menulis `employee_bpjs`, `non_employees`, `non_employee_incomes`, `pay_records`, `employee_salaries`, `work_bases`.
  - Modul lain boleh membaca tabel PPh (`ReadAll`).

### 5.2 Struktur modul

```
internal/modules/pph/
├── module.go              # route + guard
├── config.go              # konfigurasi, versi, publish, clone
├── roster.go              # roster, generate, koreksi, hapus
├── annual.go              # laporan tahunan, ringkasan non-karyawan
├── calculator.go          # formula murni (TER, progresif, biaya jabatan, Desember)
├── util.go                # helper JSON/validasi/response
├── readservice/
│   └── read_service.go    # kontrak baca; hanya impor gorm
├── xlsx.go                # ekspor
└── *_test.go              # unit, route, integrasi
```

**Aturan paket:**

- `pph/readservice` **hanya** boleh mengimpor `gorm`/`database/sql`/`errors` dan tipe standar; tidak boleh mengimpor `pph`, `payroll`, `bpjs`, `nonemployee`, atau `employees`.
- Paket `pph` boleh mengimpor `readservice`, `payroll`, `bpjs`, `nonemployee`.
- `nonemployee` boleh mengimpor `pph/readservice` (bukan `pph`) untuk membaca config/tarif.
- `reports` boleh mengimpor `pph/readservice` (bukan `pph`) untuk membaca `employee_pph`.
- `payroll` (M11) boleh mengimpor `pph/readservice` (bukan `pph`) untuk membaca hasil PPh. Ini mencegah siklus `pph → payroll → pph`.

### 5.3 Service kontrak baca

File baru `internal/modules/pph/readservice/read_service.go`:

```go
type Config struct {
    ID                int64
    Version           int
    EffectiveDate     string
    EndDate           string
    IsActive          bool
    CalculationMethod string
    PPhMethod         string
    NonNpwpPenalty    bool
    NonNpwpMultiplier float64
    NikAsNpwp         bool
    IsDTP             bool
    Description       string
}

type PtkpRate struct {
    StatusCode string
    StatusName string
    Value      float64
    SortOrder  int
    IsActive   bool
}

type TerRate struct {
    Category  string
    MinIncome float64
    MaxIncome *float64
    Rate      float64
    SortOrder int
}

type ProgressiveRate struct {
    MinIncome  float64
    MaxIncome  *float64
    Rate       float64
    SortOrder  int
}

type EmployeePPh struct {
    ID            int64
    EmployeeID    int64
    PayPeriodID   int64
    WorkBaseID    *int64
    PPhConfigID   *int64
    PeriodYear    int
    PeriodMonth   int
    GrossIncome   float64
    NettoIncome   float64
    PKP           float64
    PPhAmount     float64
    PPhDeducted   float64
    PPhRate       float64
    IsDTP         bool
    IsDecemberCalc bool
    PtkpStatus    string
    HasNPWP       bool
}

type ReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *ReadService

func (s *ReadService) ActiveConfig() (*Config, error)
func (s *ReadService) ConfigByID(id int64) (*Config, error)
func (s *ReadService) ConfigForDate(date string) (*Config, error)
func (s *ReadService) PtkpRates(configID int64) ([]PtkpRate, error)
func (s *ReadService) TerRates(configID int64, category string) ([]TerRate, error)
func (s *ReadService) ProgressiveRates(configID int64) ([]ProgressiveRate, error)
func (s *ReadService) ForPeriod(periodID, workBaseID int64, employeeIDs []int64) (map[int64]EmployeePPh, error)
func (s *ReadService) ForYear(workBaseID int64, year int) ([]EmployeePPh, error)
```

**Aturan:**

- Semua method mengembalikan error DB; tidak ada error yang ditelan.
- `ConfigForDate` memakai aturan §4.2; **tidak** memfilter `is_active` (versi lama tetap terbaca).
- `ForPeriod` memfilter `pay_period_id`, `work_base_id`, dan `employee_id IN (...)`; hanya baris yang ditemukan.
- `ForYear` memfilter `work_base_id` dan `period_year`; dipakai Reports.
- Service tidak menulis.
- Bentuk payload API lama (`roster`, `annual`, `config`) dipertahankan; `readservice` adalah kontrak internal, bukan pengganti respons JSON.

### 5.4 Migrasi pembaca

| Konsumen | Sekarang | Sesudah |
|----------|----------|---------|
| Non-Employee `taxdb.go` | Query langsung `pph_configs`, `ter_rates`, `progressive_rates` | `readservice.ConfigForDate`, `TerRates`, `ProgressiveRates` |
| Reports `handlers_pph.go:loadPph` | `Raw SELECT ... employee_pph` | `readservice.ForPeriod(periodID, workBaseID, ids)` |
| Payroll (M11) | `pph=0` | `readservice.ForPeriod` → `pph_deducted` |
| Dashboard | `pay_records` | Tidak berubah |
| PPh sendiri | helper `loadActiveConfig`/`loadTerRates`/... | Memakai `readservice` + helper perhitungan murni |

**Catatan Non-Employee:** `computeTax` tetap murni; yang berubah hanya sumber config/tarif. Pemilihan config memakai **tanggal akhir periode** income, bukan config aktif. Ini memperbaiki perilaku historis M9 tanpa mengubah rumus.

**Catatan Reports:** `loadPph` harus memfilter work base agar baris buku lain tidak bocor. Bila karyawan punya satu baris lintas buku (unique saat ini), baris itu hanya muncul di buku pemiliknya.

**Catatan Payroll:** M10 **tidak** mengubah `payroll/gaji.go`; M11 mengganti `pph := 0.0` dengan hasil `readservice.ForPeriod` dan menulis `pay_records.pph` + `gaji_bersih`.

### 5.5 Pembacaan modul lain oleh PPh

| Kebutuhan | Sumber | Tindakan M10 |
|-----------|--------|--------------|
| Periode | `pay_periods` / `domain.GetPeriod` | Pakai helper domain bila cocok; validasi tanggal |
| Work base aktif | `work_bases` | Helper lokal `activeWorkBase` |
| Anggota periode | `employee_period_members` | Query read-only; validasi membership |
| Profil NPWP/PTKP | `employee_profiles` | Query read-only; validasi |
| Komponen gaji | `payroll.SalaryValues` | Injeksi/resolver; pakai `period_id` terpilih |
| Lembur/bonus/THR | `employee_overtime` | Query read-only per periode |
| Iuran BPJS | `bpjs.ReadService` | `ForPeriodWithFallback` atau `ForPeriod` (lihat D-9) |
| Non-karyawan | `nonemployee.ReadService` | `ReportRows`/`ReportTotals` |
| Lock payroll | `pay_records` | Query read-only status |

---

## 6. RBAC M10

### 6.1 Katalog resource

Tambahan pada `internal/auth/catalog.go` (42 → **46** resource):

| Resource | Label UI | Modul | V | C | U | D |
|----------|----------|-------|---|---|---|---|
| `pph_roster` | PPh Karyawan | pph | ✓ | ✓ | ✓ | ✓ |
| `pph_configs` | Konfigurasi PPh | pph | ✓ | ✓ | ✓ | ✓ |
| `pph_report` | Laporan Pajak Tahunan | pph | ✓ | — | — | — |
| `pph_export` | Ekspor PPh | pph | ✓ | — | — | — |

**Alasan:**

- `pph_roster` All: roster, generate (C/U), koreksi (U), hapus (D).
- `pph_configs` All: baca konfigurasi, simpan PTKP/TER/progresif, publish versi.
- `pph_report` V-only: halaman laporan tahunan.
- `pph_export` V-only: ekspor tahunan, paritas `export pph`.

**Tes katalog:** `TestResourceCatalogCount` berubah 42 → **46**; tambah `TestM10ResourceCatalog` yang mengunci 4 resource dan mask-nya.

### 6.2 Pemetaan permission lama

Tambahan `explicitScopes`/`multiScopes` di `internal/auth/scope.go`:

| Permission lama | Resource + scope |
|-----------------|------------------|
| `view pph` | `pph_roster` V **+** `pph_report` V **+** `pph_configs` V |
| `manage pph data` | `pph_roster` U **+** D |
| `generate pph` | `pph_roster` C **+** U |
| `export pph` | `pph_export` V |
| `manage pph configs` | `pph_configs` All |

Tidak ada permission Core yang di-retire. Tiga permission Supervisor PPh tetap deferred (resource `supervisor_pph*` tidak ada di katalog).

**Catatan multi-resource:** `view pph` lama membuka roster, laporan, dan route konfigurasi. Mapping ke tiga resource mempertahankan perilaku. Konsekuensinya `hr_ast` dan `manajemen` mendapat `pph_configs` V; sidebar Konfigurasi diubah memakai `pph_configs` V agar mereka melihat halaman dalam mode read-only (tombol disabled), sesuai aturan V/C/U/D. Bila pemilik produk ingin konfigurasi hanya untuk `manage pph configs`, mapping `view pph` cukup dua resource (keputusan D-11).

**Dampak role setelah migrasi:**

| Role | Efektif |
|------|---------|
| `superadmin` | 4 resource penuh (otomatis dari katalog) |
| `hrmanager` | `pph_roster` All, `pph_configs` All, `pph_report` V, `pph_export` V |
| `hr_ast` | `pph_roster` V, `pph_configs` V, `pph_report` V, `pph_export` V |
| `manajemen` | `pph_roster` V, `pph_configs` V, `pph_report` V |
| `hrbranch`, `hrb_ast`, `adm_manager`, `management` | — (kecuali diberi manual) |

**Keputusan D-13:** migrasi mempertahankan grant lama; tidak menambah privilege otomatis ke role lain.

### 6.3 Guard per route

Pasang `d.Auth.RequireAuth` + `auth.RequireManagementReadOnly` pada group `/api/v1/pph`. Tidak ada lagi `RequirePermission` di modul ini.

| Route | Guard |
|-------|-------|
| `GET /periods` | `RequireAnyResourceScope(pph_roster V, pph_report V, pph_configs V)` |
| `GET /roster` | `RequireView("pph_roster")` |
| `POST /roster/generate` | `RequireAnyScope("pph_roster", Create, Update)` |
| `PUT /roster/{id}` | `RequireUpdate("pph_roster")` |
| `DELETE /roster/{id}` | `RequireDelete("pph_roster")` |
| `GET /annual` | `RequireView("pph_report")` |
| `GET /annual/export` | `RequireView("pph_export")` |
| `GET /config` | `RequireView("pph_configs")` |
| `PUT /config/general` | `RequireUpdate("pph_configs")` |
| `PUT /config/ptkp` | `RequireUpdate("pph_configs")` |
| `PUT /config/ter` | `RequireUpdate("pph_configs")` |
| `PUT /config/progressive` | `RequireUpdate("pph_configs")` |
| `POST /config/publish` | `RequireAnyScope("pph_configs", Create, Update)` |

**Jumlah route final:** **13** setelah `GET /config/versions` dihapus. Route test mengunci jumlah dan memastikan route lama tidak terdaftar.

**Middleware group:** `RequireManagementReadOnly` wajib; management GET 200, semua mutasi 403.

### 6.4 Migrasi scope

1. Tambah 4 resource ke `catalog.go`; update tes 42 → 46.
2. Tambah mapping multi `view pph` dan explicit `manage pph data`, `generate pph`, `export pph`, `manage pph configs`.
3. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
   - `unknown=0`;
   - permission Supervisor PPh muncul sebagai `deferred`;
   - resource baru muncul sebagai baris baru untuk role yang punya grant lama.
4. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
5. Periksa `permission_scopes`:
   - superadmin otomatis penuh saat runtime;
   - `hrmanager` mendapat 4 resource;
   - `hr_ast` dan `manajemen` mendapat V;
   - role lain tidak mendapat PPh Core.
6. Uji login superadmin, `hrmanager`, `hr_ast`, `manajemen`, `management`, V-only, no-V.

**Perkiraan:** `permission_scopes` 135 baris / 37 resource → sekitar **146 baris / 41 resource** (4 resource baru; baris bergantung mapping D-11). Angka final dicatat saat eksekusi.

### 6.5 Perilaku UI

| Kondisi | Perilaku |
|---------|----------|
| `V = false` | Menu dan route PPh tidak tampil; akses langsung diarahkan ke home |
| `V = true`, `C/U/D = false` | Halaman tampil; tombol Hitung/Rehit/Koreksi/Hapus/Simpan/Terbitkan **disabled** dengan tooltip |
| Management | GET 200; semua mutasi 403; tombol disabled |
| Superadmin | Semua resource sesuai katalog |
| `pph_export` V-only | Tombol ekspor aktif |
| `pph_report` V-only | Halaman Laporan tampil; ekspor mengikuti `pph_export` |
| `pph_configs` V-only | Halaman Konfigurasi tampil read-only; input tarif dan tombol simpan/publish disabled |
| `pph_roster` V-only | Halaman Pajak Karyawan tampil read-only; Hitung/Koreksi/Hapus disabled |

---

## 7. Frontend dan Gap

### 7.1 Route dan resource

Ubah `web/src/router/index.js:230-232`:

| Route | `meta.resource` | `meta.scope` |
|-------|-----------------|--------------|
| `pph.pajak-karyawan` | `pph_roster` | `view` |
| `pph.laporan-tahunan` | `pph_report` | `view` |
| `pph.konfigurasi` | `pph_configs` | `view` |

Hapus entri `ROUTE_PERMISSIONS` `pph.*` (`370-372`).

### 7.2 Menu

`web/src/Layouts/Admin/Sidebar.vue:122-124`:

| Item | Resource | Scope |
|------|----------|-------|
| Pajak Karyawan | `pph_roster` | `view` |
| Laporan Pajak Tahunan | `pph_report` | `view` |
| Konfigurasi Pajak Karyawan | `pph_configs` | `view` |

### 7.3 Perbaikan halaman

| Halaman | Perbaikan |
|---------|-----------|
| Pajak Karyawan | `canGenerate = canCreate/canUpdate('pph_roster')`; `canEdit = canUpdate`; `canDelete = canDelete`; tombol disabled, bukan hilang; tombol Hapus mengikuti D; peringatan DTP global, PTKP kosong, NPWP kosong, duplikat work base; tampilkan versi config yang berlaku untuk periode |
| Laporan Tahunan | `canExport = canView('pph_export')`; route `pph_report`; tampilkan versi/snapshot config; peringatan Desember stale; ekspor menghormati `include_non_employee` |
| Konfigurasi | `canManage = canUpdate('pph_configs')`; `canPublish = canCreate/canUpdate`; input tarif disabled V-only; tampilkan status “sudah dipakai employee_pph” dan tombol Terbitkan versi baru; ganti teks Laravel seeder menjadi instruksi aplikasi |
| RolePermissionsTab | Tambah grup **PPh 21** berisi 4 resource |
| Redirect legacy | Verifikasi grep, lalu hapus 5 redirect `/admin/pph/*` (D-12) |

### 7.4 Pola tombol

- Tombol mutasi dirender **disabled** (bukan hilang) untuk V-only, dengan tooltip.
- Hitung/Rehit mengikuti `pph_roster` C/U.
- Koreksi mengikuti U; Hapus mengikuti D.
- Simpan tarif/PTKP/TER/progresif mengikuti `pph_configs` U.
- Terbitkan versi mengikuti `pph_configs` C/U.
- Ekspor mengikuti `pph_export` V.
- Setelah simpan/generate/hapus, muat ulang roster/statistik dan tandai Desember stale bila perlu.

### 7.5 Halaman Supervisor

Tidak ada perubahan. Dua halaman Supervisor PPh tetap deferred sampai backend Supervisor dibangun.

---

## 8. Dead Code / Dead Route M10

| ID | Item | Tindakan |
|----|------|----------|
| M10-D1 | `GET /api/v1/pph/config/versions` | Hapus setelah grep; payload sudah ada di `GET /config`, atau pakai untuk panel riwayat bila disetujui |
| M10-D2 | 5 redirect frontend `/admin/pph`, `/admin/pph/ter`, `/admin/pph/tahunan`, `/admin/pph/employees`, `/admin/pph/bulanan` | Hapus setelah grep `router-link`/bookmark; catat sunset bila dipertahankan |
| M10-D3 | Helper config/tarif duplikat di `pph` dan `nonemployee` | Satukan lewat `pph/readservice`; jangan hapus formula murni M9 |
| M10-D4 | Tidak ada tes PPh | Tambah unit, route, integrasi |
| M10-D5 | Kolom reserved `scope_type`, `scope_id`, `synced_at`, `ter_rates.description`, `ptkp_rates.is_active` | Dokumentasikan reserved; jangan drop |
| M10-D6 | Pesan `PphConfigSeeder` Laravel di halaman Konfigurasi | Ganti |
| M10-D7 | `GET /config/versions` tanpa pemanggil (bila dihapus) | Hapus handler + route |
| M10-D8 | Halaman Supervisor PPh tanpa backend | Deferred; jangan hapus tanpa keputusan fase Supervisor |

**Aturan:** setiap penghapusan route/handler/komponen harus disertai grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, dan route test yang memastikan route mati tidak terdaftar. Bila ada klien eksternal yang belum teridentifikasi, route dipertahankan dengan catatan sunset.

---

## 9. Paket Kerja M10

### 9.1 Urutan dan dependency

```
M10-01 Inventaris baseline (selesai)
   ↓
M10-02 RBAC + table ownership
   ↓
M10-03 Kontrak baca + migrasi pembaca
   ↓
M10-04 Konfigurasi temporal, versi, dan error handling
   ↓
M10-05 Kalkulator TER/progresif/gross/net/Desember
   ↓
M10-06 Roster, generate, koreksi, lock, work base
   ↓
M10-07 Laporan tahunan, ekspor, snapshot
   ↓
M10-08 Frontend
   ↓
M10-09 Integritas, cleanup, dokumen, verifikasi
```

### M10-01 — Inventaris baseline

- `docs/inventaris-m10-pph.md` (selesai).
- Tidak ada perubahan kode.

**Tes:** tidak ada; baseline route/DB dicatat.

### M10-02 — RBAC dan table ownership

- `internal/auth/catalog.go`: 4 resource.
- `internal/auth/scope.go`: mapping multi + explicit.
- `internal/auth/rbac_v2_test.go`: katalog 46.
- `internal/auth/m10_scopes_test.go`: 4 resource, mapping, sanitize.
- `internal/platform/dbpolicy/policy.go`: 5 rule `OwnerPPh`.
- `internal/platform/dbpolicy/policy_test.go`: tulis/baca PPh, larangan lintas modul.
- `cmd/migrate-scopes` dry-run/apply (setelah review).

**Gate:** katalog 46; `unknown=0`; 5 rule lolos tes tulis/baca.

### M10-03 — Kontrak baca dan migrasi pembaca

- `internal/modules/pph/readservice/read_service.go` + tes.
- `nonemployee/taxdb.go` memakai `readservice`; tes M9 tetap lulus.
- `reports/handlers_pph.go` memakai `readservice.ForPeriod`; filter work base.
- Pastikan tidak ada impor melingkar (`go list`).
- Dokumentasikan pemakaian Payroll M11.

**Gate:** `go list -deps` bersih; Non-Employee/Reports memakai kontrak; angka M9 tidak berubah.

### M10-04 — Konfigurasi temporal, versi, dan error handling

- `loadActiveConfig`/`configByID`/`load*Rates` mengembalikan error.
- `ConfigForDate` dipakai roster/generate/annual.
- `configSave*` transaksional, validasi ID milik config, error dipropagasikan.
- Versi terbit immutable: cek `employee_pph` per `pph_config_id`; tolak edit bila sudah dipakai.
- `configPublish` transaksional penuh; `cloneRates` error dipropagasikan.
- Validasi `effective_date`, duplikat tanggal, deskripsi 255.
- Tes: pilih config per tanggal, publish versi, edit versi terpakai, clone gagal rollback.

**Gate:** periode lama memakai versi lama; edit versi terpakai ditolak; tidak ada error ditelan.

### M10-05 — Kalkulator TER/progresif/gross/net/Desember

- `calculator.go` murni: kategori TER, biaya jabatan, PTKP, progresif, penalti Non-NPWP, DTP.
- Metode bulanan `ter` dan `progressive` (disetahunkan ÷ 12).
- `pph_method` `gross`/`net`; `gross_up` ditolak `422`.
- Desember: true-up, simpan `annualized_income`, `pkp`, `pph_paid_until_nov`, `pph_amount` = angsuran final, `pph_rate` efektif, `is_december_calc`.
- Validasi PTKP/TER/progresif hilang → `422`.
- Tes unit untuk semua formula dan batas pembulatan.

**Gate:** angka uji sesuai skenario; tidak ada PPh 0 karena data tarif hilang; Desember menjumlah ke PPh setahun.

### M10-06 — Roster, generate, koreksi, lock, work base

- Helper work base aktif + periode + membership.
- `rosterRecords` filter `work_base_id`.
- Duplikat lintas work base: tolak `422` + daftar nama.
- Generate transaksional; lock guard; peringatan generated.
- `salaryForPeriod(employeeID, periodID)` menggantikan `PeriodByMonth`.
- Koreksi: immutable period/work base/config; recompute gross/netto; validasi PTKP; override eksplisit.
- Hapus: lock guard; audit log.
- Route test 14 route + guard.

**Gate:** V-only GET 200, mutasi 403; management mutasi 403; lock 403; tidak ada baris lintas buku.

### M10-07 — Laporan tahunan, ekspor, snapshot

- `annualRecords`/`annualIndex` memakai snapshot config per baris.
- Detail tahunan memakai config Desember/terakhir; `availableYears` filter work base.
- Ringkasan Non-Karyawan tetap lewat M9; `include_non_employee=0` berlaku layar+ekspor.
- Ekspor XLSX sama dengan layar.
- Tes paritas laporan sebelum/sesudah untuk data uji.

**Gate:** total tahunan = jumlah `pph_amount`; tidak ada ganda Desember; ekspor sama dengan layar.

### M10-08 — Frontend

- Route `meta.resource`/`scope`; hapus `ROUTE_PERMISSIONS` PPh.
- Sidebar resource/scope.
- Pajak Karyawan: tombol per scope, disabled V-only, peringatan data, `canDelete`.
- Laporan Tahunan: route `pph_report`, ekspor `pph_export`, snapshot/stale.
- Konfigurasi: input disabled V-only; status versi terpakai; teks aplikasi.
- RolePermissionsTab grup PPh 21.
- Redirect legacy dihapus/diverifikasi.
- `npm run build`, `node --test src/utils/permissionScopes.test.js`.

**Gate:** 3 route Admin; tidak ada route mock; V-only melihat tombol disabled; management read-only.

### M10-09 — Integritas, cleanup, dokumen, verifikasi

- `scripts/2026-12-07-m10-pph-integrity.sql`: laporan read-only.
- Hapus route/helper mati yang disetujui.
- Update `docs/inventaris-m10-pph.md` bila ada koreksi dan `docs/rencana-modul-m10-pph.md` §16.
- Update `scripts/api-paths.json`/`pages.json` bila ada.
- Jalankan verifikasi:

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
HRIS_PPH_IT=1 go test ./internal/modules/pph -v
go run ./cmd/routedump | grep -i pph
```

**Gate:** skrip integritas berjalan; temuan historis tercatat; tidak ada dead code dalam lingkup.

---

## 10. Migrasi dan Skrip

### 10.1 Integritas

File baru `scripts/2026-12-07-m10-pph-integrity.sql` (read-only):

- Config: baris aktif > 1; `effective_date` NULL/duplikat; `end_date < effective_date`; celah/tumpang tindih masa berlaku.
- PTKP: status wajib hilang; duplikat `(config,status)`; nilai 0/negatif; `is_active=0`.
- TER: kategori A/B/C tidak lengkap; celah/tumpang tindih per kategori; `min_income > max_income`; rate di luar 0–100.
- Progresif: celah/tumpang tindih; `min_income > max_income`; rate di luar 0–100.
- `employee_pph`: karyawan/periode/work base hilang; config tidak berlaku untuk periode; duplikat `(employee,period)`; work base tidak cocok dengan membership; `gross_income` tidak sama dengan jumlah komponen; `total_pengurang`/`netto` tidak konsisten; DTP dengan `pph_deducted > 0`; non-DTP dengan `pph_deducted <> pph_amount`; baris Desember tanpa `is_december_calc`/`pkp`; `pph_amount` negatif.
- `employee_pph` vs `pay_records`: baris PPh pada payroll `locked`; payroll `generated` dengan PPh baru/berbeda.
- Config yang dipakai `employee_pph` dan `non_employee_incomes`.
- Baris `permission_scopes` PPh.

Tidak ada `UPDATE`/`DELETE` otomatis.

### 10.2 Migrasi scope

```bash
go run ./cmd/migrate-scopes -dry-run -report -preserve-existing
go run ./cmd/migrate-scopes -apply -preserve-existing
```

### 10.3 Urutan operasional

1. Backup DB.
2. Jalankan skrip integritas read-only; catat temuan.
3. Build & test kode.
4. Migrasi scope dry-run; pastikan `unknown=0`; periksa `deferred` hanya Supervisor.
5. Migrasi scope apply.
6. Build ulang `hris.exe`; restart server; cek `/api/health`.
7. Smoke PPh dan role.
8. Uji generate pada salinan/periode uji; bandingkan angka dengan perhitungan manual.
9. Uji periode historis setelah menerbitkan versi kedua (config lama tetap dipakai).
10. Uji Desember dengan 12 baris; pastikan total = PPh setahun.

### 10.4 Rollback

- Kode: revert branch/commit M10.
- DB: migrasi scope hanya menambah baris; rollback dengan menghapus baris resource M10 bila diperlukan (dengan backup).
- Tidak ada perubahan data pajak otomatis.
- Tidak ada perubahan `pay_records`/`employee_pph` historis di luar generate uji.
- Versi config baru dapat dinonaktifkan/dihapus manual dengan backup bila belum dipakai.

---

## 11. Rencana Tes

### 11.1 Unit

- `ConfigForDate`: sebelum/sesudah effective date, `end_date`, versi nonaktif, tidak ada config.
- Kategori TER (A/B/C), batas lapisan, celah 1 rupiah, tabel kosong.
- Progresif: lapisan, PKP 0, pembulatan ribuan, PKP di atas lapisan tertinggi.
- Biaya jabatan: 5%, cap 500.000/bulan, cap 6.000.000/tahun.
- PTKP: status valid, kosong → TK/0, status tidak dikenal → error.
- Penalti Non-NPWP: aktif/nonaktif, `nik_as_npwp`.
- DTP: global dan per baris.
- Metode `ter`, `progressive`, `gross`, `net`; `gross_up` → 422.
- Desember: 12 baris, kurang bulan, lebih bayar, stale.
- Mapping permission M10.
- `dbpolicy` 5 tabel.

### 11.2 Matriks route × role

| Route | superadmin | hrmanager | hr_ast | manajemen | V-only | no-V |
|-------|-----------|-----------|--------|-----------|--------|------|
| GET roster/annual/config | 200 | 200 | 200 | 200 | 200 | 403 |
| POST generate | 200 | 200 | 403 | 403 | 403 | 403 |
| PUT/DELETE roster | 200 | 200 | 403 | 403 | 403 | 403 |
| PUT config/* | 200 | 200 | 403 | 403 | 403 | 403 |
| POST publish | 200 | 200 | 403 | 403 | 403 | 403 |
| GET export | 200 | 200 | 200 | 403 | 200 | 403 |

### 11.3 Integrasi (`HRIS_PPH_IT=1`)

- Publish versi 2; generate periode lama memakai versi 1.
- Edit versi yang sudah dipakai `employee_pph` → 422.
- Generate 12 bulan untuk satu karyawan uji; Desember true-up; total = PPh setahun.
- Generate periode dengan TER kosong → 422, bukan 0.
- Duplikat work base → 422.
- Payroll `locked` → 403; `generated` → peringatan.
- Generate rollback: satu karyawan error membatalkan seluruh transaksi.
- Koreksi manual: gross/netto recompute; PTKP invalid 422.
- Reports `loadPph` memakai `readservice`; angka sama.
- Non-Employee `taxdb` memakai `readservice`; angka M9 sama.

### 11.4 Frontend

- `vite build`.
- `permissionScopes.test.js`.
- Uji manual: V-only tombol disabled; management read-only; menu muncul/hilang sesuai V; konfigurasi read-only; tombol hapus hanya dengan D.

### 11.5 Regresi

- Smoke demo 15/15.
- `smoke.mjs` pph-roster tetap 200.
- `compare.mjs` roster/annual tetap bentuk sama.
- Ringkasan Non-Karyawan tahunan tetap sama.
- Rekap PPh & Kompensasi (M12) tetap sama.

---

## 12. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
|--------|--------|----------|
| Perubahan formula Desember | Angka berbeda dari kebiasaan | `employee_pph` kosong; uji manual 12 bulan; dokumentasikan |
| Progresif bulanan disetahunkan | Angka bulanan berubah bila config progresif | Default config `ter`; uji kedua metode; keputusan D-4 |
| `gross_up` ditolak | Fitur config tidak berfungsi | Pesan jelas; definisi ditunda ke M11/D-5 |
| Versi terbit immutable | Admin tidak bisa edit cepat | Pesan “Terbitkan versi baru”; publish mudah |
| Config lama tidak `is_active` | Salah pilih versi | `ConfigForDate` tidak memakai `is_active`; tes |
| Migrasi Non-Employee ke readservice | Angka M9 berubah | Snapshot M9; tes paritas; config date = akhir periode |
| Duplikat work base | Generate gagal | Pesan nama; roster filter; unique tetap |
| Lock payroll | Generate gagal | Pesan 403; dokumentasi |
| Readservice subpackage | Impor melingkar | Aturan paket + `go list -deps` |
| DTP global aktif | PPh dipotong 0 | Peringatan UI; laporan menampilkan amount vs deducted |
| PTKP kosong 19 karyawan | Error massal | Default TK/0 + warning; bukan 422 untuk kosong |
| 15 karyawan tanpa NPWP | PPh lebih tinggi | Peringatan; `nik_as_npwp` default 1 |
| Reports masih query langsung | Bocor work base | Migrasi ke `ForPeriod`; tes |
| Payroll belum memakai PPh | Slip tetap 0 | Dinyatakan out of scope; M11 |
| Data historis config 1 | Edit memengaruhi hitung ulang M9 | Snapshot M9; jangan ubah otomatis |

---

## 13. Definition of Done M10 (G-M10)

- `go build ./...`, `go vet ./...`, `go test ./...`, `gofmt` bersih.
- Katalog 46 resource; mapping 5 permission; tes lulus.
- 13 route PPh punya guard V/C/U/D; `RequirePermission` dihapus.
- `RequireManagementReadOnly` aktif; management GET 200, mutasi 403.
- 5 tabel terdaftar `OwnerPPh`; PPh tidak menulis tabel modul lain.
- Konfigurasi dipilih berdasarkan tanggal periode; versi terbit immutable.
- Generate/koreksi/hapus memvalidasi periode, work base aktif, membership, duplikat lintas buku, dan lock.
- Generate/publish transaksional; error DB dipropagasikan.
- PTKP/TER/progresif hilang → 422; tidak ada PPh 0 diam-diam.
- Desember menulis true-up; total tahunan = PPh setahun.
- Laporan tahunan memakai snapshot config; ekspor sama dengan layar.
- `pph/readservice` dipakai Non-Employee dan Reports; kontrak siap untuk Payroll M11.
- Tidak ada dead route/handler/komponen/permission dalam lingkup; pengecualian punya tanggal sunset.
- Smoke alur dan role lulus.
- Dokumentasi §16 diperbarui.

**Gate M10 penuh digabung ke G-CORE** sesuai `docs/rencana_pengerjaan_upgrade_v2.md` §10A.7.

---

## 14. Keputusan yang Diminta

| # | Pertanyaan | Usulan |
|---|------------|--------|
| D-1 | Apakah resource RBAC dipecah 4 (`pph_roster`, `pph_configs`, `pph_report`, `pph_export`)? | **Ya** |
| D-2 | Apakah konfigurasi dipilih berdasarkan akhir periode (bukan `is_active`), sehingga periode lama memakai versi lama? | **Ya** |
| D-3 | Apakah versi terbit immutable, dan versi aktif hanya boleh diedit sebelum dipakai `employee_pph`? | **Ya** |
| D-4 | Apakah `calculation_method=progressive` memakai metode disetahunkan ÷ 12 untuk bulanan? | **Ya** |
| D-5 | Apakah `pph_method` `gross` dan `net` diimplementasikan, sedangkan `gross_up` ditolak `422` sampai M11? | **Ya**; `gross_up` ditunda |
| D-6 | Apakah Desember memakai rekonsiliasi tahunan dan `pph_amount` Desember = PPh setahun − Jan–Nov? | **Ya** |
| D-7 | Apakah PTKP kosong → TK/0 dengan peringatan, sedangkan status tidak dikenal/tarif hilang → `422`? | **Ya** |
| D-8 | Apakah generate memakai satu transaksi penuh (all-or-nothing), bukan update sebagian? | **Ya** |
| D-9 | Apakah karyawan di beberapa work base pada periode yang sama ditolak `422` dan unique tetap `(employee, period)`? | **Ya** |
| D-10 | Apakah generate/koreksi/hapus ditolak `403` saat `pay_records.status='locked'`, dan memberi peringatan saat `generated`? | **Ya** |
| D-11 | Apakah `view pph` juga memberi `pph_configs` V (mempertahankan akses konfigurasi lama), dan menu Konfigurasi memakai V? | **Ya**; alternatif: konfigurasi hanya `manage pph configs` |
| D-12 | Apakah `GET /config/versions` dan 5 redirect `/admin/pph/*` dihapus setelah verifikasi? | **Ya**; hapus bila tidak ada klien |
| D-13 | Apakah grant role dipertahankan (hrmanager full, hr_ast view+export, manajemen view), tanpa grant otomatis baru? | **Ya** |
| D-14 | Apakah verifikasi G-M10 digabung ke G-CORE? | **Ya** |

---

## 15. Keputusan Final

User menyetujui D-1 sampai D-14 pada 7 Desember 2026 dan meminta eksekusi langsung.

| # | Keputusan | Status |
|---|-----------|--------|
| D-1 | 4 resource: `pph_roster`, `pph_configs`, `pph_report`, `pph_export` | Disetujui & dieksekusi |
| D-2 | Konfigurasi dipilih berdasarkan tanggal periode | Disetujui & dieksekusi |
| D-3 | Versi terbit immutable; edit aktif hanya sebelum dipakai `employee_pph` | Disetujui & dieksekusi |
| D-4 | `progressive` bulanan memakai metode disetahunkan ÷ 12 | Disetujui & dieksekusi |
| D-5 | `gross` dan `net` diimplementasikan; `gross_up` ditolak `422` | Disetujui & dieksekusi |
| D-6 | Desember true-up: `pph_amount` = PPh setahun − Jan–Nov | Disetujui & dieksekusi |
| D-7 | PTKP kosong → TK/0 warning; status/tarif hilang → `422` | Disetujui & dieksekusi |
| D-8 | Generate satu transaksi penuh | Disetujui & dieksekusi |
| D-9 | Duplikat lintas work base ditolak; unique `(employee, period)` dipertahankan | Disetujui & dieksekusi |
| D-10 | Guard `pay_records.status='locked'`; peringatan `generated` | Disetujui & dieksekusi |
| D-11 | `view pph` juga memberi `pph_configs` V; menu Konfigurasi memakai V | Disetujui & dieksekusi |
| D-12 | `GET /config/versions` dan 5 redirect `/admin/pph/*` dihapus | Disetujui & dieksekusi |
| D-13 | Grant role lama dipertahankan; tanpa grant otomatis baru | Disetujui & dieksekusi |
| D-14 | Verifikasi G-M10 digabung ke G-CORE | Disetujui & dieksekusi |

---

## 16. Hasil Implementasi M10

**Status:** dieksekusi 7 Desember 2026 di branch `m10-pph`, commit utama `9ae16da`, perbaikan `10f170a`, `4d4ff08`, regresi `c729c03`. Verifikasi gate penuh tetap digabung ke G-CORE.

### 16.1 RBAC dan route

- `internal/auth/catalog.go` — 4 resource baru: `pph_roster` All, `pph_configs` All, `pph_report` V, `pph_export` V. Katalog 42 → **46**.
- `internal/auth/scope.go` — `view pph` menjadi tiga resource V; `manage pph data` → roster U+D; `generate pph` → roster C+U; `export pph` → export V; `manage pph configs` → configs All.
- `internal/auth/m10_scopes_test.go` — katalog, mapping, multi-resource, sanitize.
- `internal/auth/rbac_v2_test.go` — jumlah katalog 46.
- `internal/modules/pph/module.go` — **13 route** memakai V/C/U/D dan `RequireManagementReadOnly`; `GET /config/versions` dihapus.
- `internal/modules/pph/module_route_test.go` — mengunci 13 route dan memastikan `/config/versions` tidak terdaftar.
- `cmd/routedump` — **13 route** `/api/v1/pph/*`.

### 16.2 Kepemilikan tabel

- `internal/platform/dbpolicy/policy.go` — 5 rule `OwnerPPh`: `pph_configs`, `ptkp_rates`, `ter_rates`, `progressive_rates`, `employee_pph` (`ReadAll`).
- `internal/platform/dbpolicy/m10_policy_test.go` — PPh boleh menulis kelima tabel; modul lain tidak; PPh tidak menulis BPJS/Non-Employee/Payroll/Employee/Org.
- Migrasi scope: `unknown=0`, `new_scope_rows=11`, `permission_scopes` **146 baris / 41 resource**; PPh rows untuk role 2, 3, dan 6.

### 16.3 Konfigurasi dan kalkulasi

- `configForDate`/`readservice.ConfigForDate` memilih versi berdasarkan akhir periode; `is_active` hanya untuk UI.
- `configSaveGeneral/Ptkp/Ter/Progressive` menolak versi yang sudah dipakai `employee_pph` (`422`); update tarif transaksional; error DB dipropagasikan.
- `configPublish` transaksional, memvalidasi duplikat tanggal, menutup versi lama, mengkloning PTKP/TER/progresif dengan error yang tidak ditelan.
- `monthlyTaxFor` — TER bulanan, progresif disetahunkan ÷ 12, biaya jabatan, PTKP, penalti Non-NPWP, DTP, `gross`/`net`; `gross_up` ditolak `422`.
- `annualCalc` — rekonsiliasi tahunan; `fillDecemberSummary` menulis `annualized_income`, `pkp`, `pph_paid_until_nov`, `pph_amount` = angsuran final Desember, `pph_rate` efektif, `pph_deducted` sesuai metode/DTP. Semua update memakai handle transaksi yang diteruskan, bukan pool root.
- Penalti Non-NPWP untuk metode progresif diterapkan ke PPh setahun sebelum dibagi 12; `pph_rate` efektif dihitung setelah penalti.
- Koreksi Desember dengan `pph_amount` eksplisit tidak ditimpa true-up; nilai override dipertahankan.
- Generate dengan TER/PTKP/progresif hilang mengembalikan `422` dengan pesan aman, bukan `500` berisi error internal.
- Detail laporan tahunan memakai PTKP/NPWP baris terakhir (Desember), bukan Januari.
- PTKP kosong → TK/0; status tidak dikenal, TER kosong, progresif kosong → error eksplisit.
- NPWP: NIK hanya dipakai sebagai NPWP bila `nik_as_npwp=1`.

### 16.4 Roster, work base, dan lock

- `rosterRecords` memfilter `pay_period_id` + `work_base_id`.
- Work base wajib aktif (`is_active=1`) di roster/generate/laporan.
- Karyawan di lebih dari satu work base pada periode yang sama ditolak `422` dengan daftar nama.
- Generate memakai satu transaksi penuh; delete+insert dalam transaksi; error membatalkan seluruh generate.
- Guard `pay_records.status='locked'` → `403`; status `generated` → peringatan `payroll_generated` dan pesan generate ulang.
- Gaji memakai `salaryForPeriod(employeeID, periodID)`, bukan `PeriodByMonth`.
- Koreksi: periode/work base/config immutable; gross/netto dihitung ulang; PTKP divalidasi; `pph_amount` tanpa input dihitung ulang; Desember dihitung ulang setelah koreksi.
- Hapus: guard lock; baris dihapus permanen (tabel tanpa soft delete).

### 16.5 Laporan tahunan dan ekspor

- `employeeDetail` memakai snapshot `pph_config_id` baris terakhir/Desember, bukan config aktif.
- `availableYears` difilter work base.
- `include_non_employee=0` berlaku untuk layar dan ekspor.
- Ekspor XLSX memakai data yang sama dengan layar.

### 16.6 Kontrak baca

- `internal/modules/pph/readservice` — `ConfigForDate`, `ActiveConfig`, `ConfigByID`, `PtkpRates`, `TerRates`, `ProgressiveRates`, `ForPeriod`, `ForYear`.
- `nonemployee/taxdb.go` memakai `readservice`; config dipilih dari akhir periode income.
- `reports/handlers_pph.go` memakai `readservice.ForPeriod` dan memfilter work base; error dipropagasikan.
- Payroll (M11) dapat mengimpor `readservice` tanpa siklus; `payroll/gaji.go` belum diubah (`pph=0` tetap sampai M11).

### 16.7 Frontend

- `router/index.js` — tiga route PPh memakai `meta.resource`/`meta.scope`; 5 redirect legacy dihapus; `ROUTE_PERMISSIONS` PPh dihapus.
- `Layouts/Admin/Sidebar.vue` — tiga item memakai `resource`/`scope`; Konfigurasi memakai `pph_configs` V.
- `PajakKaryawan/Index.vue` — tombol per scope (disabled V-only), `canRemove` untuk hapus, peringatan DTP global.
- `LaporanTahunan/Index.vue` — route `pph_report`, ekspor `pph_export` V.
- `Konfigurasi/Index.vue` — fieldset disabled untuk V-only, tombol publish/simpan per scope, teks Laravel seeder diganti, komentar temporal diperbarui.
- `RolePermissionsTab.vue` — grup **PPh 21** berisi 4 resource.
- `scripts/pages.json` — 5 path legacy dihapus.

### 16.8 Verifikasi yang sudah dijalankan

- `go build ./...` — lulus.
- `go test ./...` — lulus.
- `go vet ./...` — lulus.
- `gofmt` pada file yang diubah — bersih.
- `npm run build` — lulus.
- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- `go run ./cmd/routedump | grep -i api/v1/pph` — **13 route**; `/config/versions` tidak ada.
- `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` — `unknown=0`, `new_scope_rows=11`.
- `go run ./cmd/migrate-scopes -apply -preserve-existing` — `permission_scopes` **146/41**.
- `HRIS_PPH_IT=1 go test ./internal/modules/pph ./internal/modules/pph/readservice ./internal/modules/nonemployee` — seluruh tes integrasi lulus (config per tanggal, roster generate rollback, December true-up, store record, publish inheritance, **fillDecemberSummary memakai tx**, **koreksi Desember mempertahankan override**, **penalti progresif Non-NPWP**, **TER hilang mengembalikan sentinel**).
- `scripts/2026-12-07-m10-pph-integrity.sql` — berjalan; 0 temuan pada config/PTKP/TER/progresif/employee_pph; config 1 dipakai 2 income Non-Employee; 11 baris `permission_scopes` PPh.
- `node scripts/smoke.mjs` — **15/15 lulus**.
- Smoke PPh GET: `periods`, `roster`, `annual`, `config`, `annual/export` — **200**.
- Server dibangun ulang; PID **8020**; `/api/health` **200**.

### 16.9 Sisa pekerjaan / utang

- `gross_up` belum didukung (D-5); konfigurasi `gross_up` ditolak `422` sampai M11.
- Payroll belum memakai `employee_pph`; `pay_records.pph` tetap 0 sampai M11.
- `employee_pph` masih kosong; generate nyata belum dijalankan di DB lokal (hanya uji rollback).
- Config aktif `is_dtp=1`; PPh dihitung tetapi tidak dipotong pada data demo.
- Halaman/permission Supervisor PPh tetap deferred.
- Gate G-M10 penuh digabung ke G-CORE.
- Penerbitan versi pertama pada instalasi yang benar-benar kosong belum menyediakan seed tarif PTKP/TER/progresif; data produksi sudah memiliki config 1 dan tarif lengkap.
- UI belum menampilkan penanda proaktif “versi ini sudah dipakai employee_pph”; backend menolak edit dengan `422`.

---

## 17. Operasional yang Dijalankan

| Langkah | Hasil |
|---------|-------|
| Commit | `9ae16da` + perbaikan `10f170a`, `4d4ff08`, regresi `c729c03` di branch `m10-pph` |
| Backup DB | Tidak dijalankan; perubahan DB hanya **11 baris `permission_scopes`** (aditif, `new_scope_rows=11`) |
| Migrasi scope | dry-run `unknown=0`, `new_scope_rows=11`; apply selesai; `permission_scopes` **146 baris / 41 resource** |
| Skrip integritas | `scripts/2026-12-07-m10-pph-integrity.sql` berjalan; 0 pelanggaran pada config/PTKP/TER/progresif/employee_pph |
| Build & test | `go build ./...`, `go test ./...`, `go vet ./...` lulus; tes integrasi PPh lulus |
| Frontend | `npm run build` lulus; `permissionScopes.test.js` 3/3 |
| Route | `cmd/routedump` 13 route PPh; `/config/versions` hilang |
| Server | `hris.exe` dibangun ulang; PID **8020**; `/api/health` **200** |
| Smoke demo | `node scripts/smoke.mjs` — **15/15 lulus** |
| Smoke PPh GET | periods/roster/annual/config/annual-export — **200** |
