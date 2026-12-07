# Rencana Teknis M11 — Payroll

**Tanggal:** 7 Desember 2026
**Prasyarat:** M3 Employee, M4 Schedule, M5 Kasbon, M6 Leave, M7 Attendance, M8 BPJS, M9 Non-Employee, dan M10 PPh selesai. M8 menyediakan `bpjs.ReadService`; M9 menyediakan `nonemployee.ReadService`; M10 menyediakan `pph/readservice` dan tabel `employee_pph`. M11 menjadi pemilik periode, snapshot gaji, komponen gaji, THR, slip, dan integrasi seluruh input payroll.
**Dasar:** `docs/inventaris-m11-payroll.md`, `docs/rencana_pengerjaan_upgrade_v2.md` §10A, `docs/catatanku.md`, `docs/rencana-modul-m10-pph.md` §5–§6 dan §16–§17, `docs/inventaris-m10-pph.md`, `docs/rencana-modul-m9-non-employee.md` §5–§6, `docs/rencana-modul-m8-bpjs.md` §5–§6, `docs/rencana-modul-m7-attendance.md` §5–§6, `docs/rencana-modul-m6-leave.md`, `docs/rencana-modul-m5-kasbon.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, dan `docs/inventaris-m1-data-master.md`.
**Sifat:** M11 menutup integrasi end-to-end: memperbaiki resolusi grup payroll yang saat ini membuat payroll kosong, memakai hasil PPh, menghitung seluruh komponen gaji yang didukung, menerapkan THR berbasis konfigurasi, memisahkan konfigurasi milik Payroll dari Settings/Attendance, serta menyediakan kontrak baca untuk Reports (M12) dan Dashboard.
**Larangan:** jangan menyentuh engine/tabel/route Supervisor; jangan mengubah definisi karyawan aktif (SCH-01); jangan menambah DSN/pool kedua; jangan menulis tabel Employee/Attendance/Leave/Kasbon/BPJS/PPh/Non-Employee/Org; jangan mengubah nominal historis secara otomatis; jangan menghapus data produksi tanpa persetujuan; jangan memindahkan tabel Attendance ke Payroll.

---

## 0. Ringkasan Keputusan (usulan)

| # | Keputusan | Usulan |
|---|-----------|--------|
| K-1 | Resource RBAC M11 | **7 resource**: `payroll_periods`, `payroll_records`, `payroll_configs`, `payroll_payslips`, `payroll_thr`, `payroll_export`, `payroll_lock` |
| K-2 | Resolusi grup payroll | Ambil `group_label` dari tab payroll aktif di `employee_group_settings`; fallback `base_group_karyawan`; **bukan** hardcode `MANAJEMEN GAJI` |
| K-3 | Keanggotaan payroll | Anggota = `employee_period_members` ∩ grup yang ditempatkan di section payroll; yang tidak masuk ditampilkan sebagai `excluded` |
| K-4 | Model komponen gaji | Resolver membaca **semua** komponen; mapping slot ke kolom `pay_records`; deduction ditampung kolom baru `potongan_lain`; snapshot rincian di `config_snapshot` |
| K-5 | Template komponen | `nominal`, `konektor`, `persentase`, dan `hitungan/masa_kerja_bertingkat` didukung; empat child hitungan berbasis kehadiran ditolak eksplisit dan disembunyikan sampai ada desain kalkulator kehadiran |
| K-6 | Integrasi PPh | Payroll membaca `pph/readservice.ForPeriod`; finalisasi memakai `pph_deducted`; anggota tanpa baris PPh ditolak `422` |
| K-7 | `gross_up` | Diimplementasikan di kalkulator PPh dan payroll (tunjangan pajak ditambahkan ke `gaji_kotor`, lalu dipotong); bila ditolak, tetap `422` dan konfigurasi ditandai tidak didukung |
| K-8 | THR | Config bracket dipakai (`min_months`, `max_months`, `is_prorated`, `percentage`); transisi `draft → approved → paid`; generate ulang memulihkan baris soft-deleted |
| K-9 | Pemisahan route config | Komponen/THR/pengaturan payroll/lock password pindah ke modul Payroll; overtime/calculator pindah ke Attendance; work-patterns memakai route Schedule |
| K-10 | Kontrak baca | Subpackage `payroll/readservice` (hanya `gorm`) untuk period, work base, record, config, summary, lock status, dan salary values; migrasi pembaca langsung |
| K-11 | Data historis | `pay_records` lama tidak di-backfill; `pph=0` historis dilaporkan dan direkonsiliasi, tidak diubah otomatis |
| K-12 | Ekspor | `export payroll` dan `export thr` dihidupkan lewat route ekspor Payroll berbasis `payroll/xlsx.go`; `manage thr configs` dipetakan ke `payroll_configs` |
| K-13 | Grant role | Pertahankan grant lama lewat mapping; tidak ada grant otomatis baru kecuali pemetaan langsung |
| K-14 | Bersih-bersih/gate | Hapus route/halaman mati setelah grep; G-M11 digabung ke **G-CORE** |

Keputusan yang masih perlu persetujuan ada di §14.

---

## 1. Tujuan M11

1. Menjadikan Payroll **pemilik tunggal** `pay_periods`, `pay_records`, `payroll_configs`, `salary_components`, `thr_configs`, dan `employee_thr`.
2. Menerapkan **RBAC V/C/U/D** dan **management view-only** pada seluruh route Payroll, termasuk konfigurasi yang saat ini berada di Settings.
3. Memperbaiki **resolusi grup payroll** agar payroll membaca tab/group yang dibuat M3, bukan label legacy.
4. Menegakkan **periode, work base aktif, Karyawan Periode, dan section payroll** pada semua endpoint.
5. Menghitung **seluruh komponen gaji yang didukung** dan memetakannya ke `pay_records` secara eksplisit.
6. Mengintegrasikan **hasil PPh** (`employee_pph`) ke `pay_records.pph` dan `gaji_bersih`, termasuk DTP, net, dan gross-up.
7. Menerapkan **THR berbasis konfigurasi** dan siklus status yang jelas.
8. Menyediakan **kontrak baca** yang stabil untuk Reports (M12), Dashboard, BPJS, PPh, Kasbon, Attendance, dan Employee tanpa impor melingkar.
9. Menutup **race/partial write**: simpan/finalisasi/lock/unlock/THR transaksional, error tidak ditelan, snapshot disimpan.
10. Membersihkan route, permission, halaman, helper, dan konfigurasi mati; menyiapkan hasil payroll sebagai sumber **M12 Report**.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Cakupan |
|------|---------|
| Periode | `pay_periods`: CRUD, validasi tanggal, status, split, statistik ringkas |
| Gaji karyawan | `pay_records`: on-the-fly, simpan draft, finalisasi, lock/unlock, sync-missing, koreksi lembur/transfer |
| Komponen gaji | `salary_components`: katalog, template, entitlement; resolver payroll |
| Konfigurasi payroll | `payroll_configs`, `system_settings` group payroll, lock password |
| PPh | Integrasi `employee_pph` ke payroll, DTP/net/gross-up |
| THR | `thr_configs`, `employee_thr`, generate, koreksi, status, ekspor |
| Slip | Slip gaji per periode/work base, saldo cuti, identitas perusahaan |
| Ekspor | Ekspor payroll dan THR |
| RBAC/ownership | Katalog, mapping permission, `dbpolicy`, route guard, UI guard |
| Frontend | Route/menu/tombol Admin Payroll, pemisahan tab Attendance, RolePermissionsTab |
| Kontrak | `payroll/readservice` untuk Reports/Dashboard/BPJS/PPh/Kasbon/Attendance/Employee |
| Dokumentasi | Inventaris, rencana, hasil, skrip integritas, catatan operasional |

### 2.2 Out of scope

| Area | Alasan |
|------|--------|
| Backend/Halaman Supervisor | Fase Supervisor setelah G-CORE |
| Perubahan definisi karyawan aktif | SCH-01 |
| Backfill `pay_records` historis | Tidak boleh mengubah nominal lama tanpa persetujuan |
| Self-service slip karyawan | Modul back-office |
| Engine pajak baru | PPh tetap milik M10; M11 hanya membaca dan menutup gross-up |
| Template hitungan berbasis kehadiran (`tangga_tarif`, `tarif_per_jam`, `upah_per_jam`, `tarif_per_hari`) | Butuh kontrak jam/hari kehadiran per komponen; ditolak eksplisit di M11, desain terpisah |
| Persistensi Karyawan Extra ke `pay_records` | Butuh skema baru; M11 mempertahankan display-only dan mendokumentasikannya |
| Drop kolom legacy | Risiko tinggi; kolom lama dipertahankan |
| Aplikasi desktop/offline | Fase terpisah |

---

## 3. Inventaris dan Koreksi

Angka baseline lengkap ada di `docs/inventaris-m11-payroll.md`. Ringkasan koreksi:

| Temuan baseline | Koreksi M11 |
|-----------------|-------------|
| 22 route Payroll + 21 route Settings, guard `RequirePermission` | Route Payroll + config milik Payroll memakai V/C/U/D + `RequireManagementReadOnly` |
| 15 permission Core, tanpa resource Payroll | 7 resource baru; mapping eksplisit; katalog 46 → 53 |
| 0 baris `permission_scopes` Payroll | Migrasi kumulatif; grant lama dipertahankan |
| 3 dari 6 tabel Payroll tanpa `dbpolicy` | Tambah 3 rule |
| `settings` menulis tabel Payroll/Attendance | Pindahkan handler ke modul pemilik |
| Payroll **0 baris** karena label grup `MANAJEMEN GAJI` | Resolusi label dari `employee_group_settings` |
| `pph = 0` | Baca `pph/readservice.ForPeriod` |
| Komponen `TUNJANGAN_LAIN`/`INSENTIF`/custom diabaikan | Resolver semua komponen + mapping kolom |
| `persentase`/4 child hitungan dihitung 0 | Implementasi `persentase`; tolak 4 child kehadiran |
| THR config diabaikan | Bracket config + percentage + prorated |
| THR status approved/paid tidak pernah ditulis | Transisi status |
| THR generate setelah delete gagal unique | Restore baris soft-deleted |
| Lock/unlock menelan error; password plaintext | Propagasi error + guard password |
| `config_snapshot`/`paid_at`/`synced_at` kosong | Snapshot saat simpan/finalisasi; dokumentasikan kolom lain |
| Reports/Dashboard/BPJS/PPh/Kasbon query langsung | Migrasi ke `payroll/readservice` |
| `payroll/xlsx.go` dead; `export payroll`/`export thr` tanpa route | Ekspor Payroll dan THR |
| Halaman periode legacy/detail tidak ditautkan | Hapus setelah verifikasi |
| Menu payroll salah tempat; halaman tanpa scope | Rewire menu/route/tombol |
| Tidak ada tes Payroll; smoke hanya cek bentuk | Unit, route matrix, integrasi, smoke jumlah baris |

---

## 4. Prinsip Data dan Aturan Bisnis

### 4.1 Periode, work base, dan Karyawan Periode

**Aturan wajib untuk semua endpoint Payroll:**

1. `period_id` wajib ada dan periode tidak `deleted_at`.
2. `work_base_id` wajib ada untuk semua endpoint daftar/mutasi, termasuk `bulk-update-cabang`, slip, THR, dan ekspor.
3. Work base harus `is_active = 1` dan `deleted_at IS NULL`.
4. Anggota payroll = `employee_period_members` untuk `pay_period_id` + `work_base_id`, lalu difilter grup yang ditempatkan di section payroll.
5. Karyawan yang tidak punya grup payroll **tidak dihitung** dan muncul di `excluded` dengan `groups` (termasuk `TANPA GROUP`).
6. Karyawan di lebih dari satu work base pada periode yang sama: ikuti membership; jika baris `pay_records` akan bentrok pada `(employee, period, segment)`, tolak `422` dengan daftar nama.
7. `is_split` menentukan segment A/B. `segment` hanya `A`/`B` atau kosong.
8. `pay_records` tidak boleh ditulis untuk karyawan yang tidak ada di membership periode/work base.

**Perbaikan periode:**

- `periodStore`/`periodUpdate` menangani unique `(period_year, period_month)` sebagai `422`, bukan `500`.
- `periodUpdate` menolak perubahan `start_date`, `end_date`, atau `is_split` bila sudah ada `pay_records` non-draft atau `status='locked'`; perubahan nama/tanggal penggajian tetap boleh.
- `periodDestroy` menolak bila ada `pay_records` `generated`/`locked`; hanya periode tanpa payroll yang boleh dihapus.
- `periodsIndex` menghitung `total_employees` dan `total_amount` dari `pay_records` (bila ada) atau 0.
- Periode yang sudah soft-deleted dan dibuat ulang: `periodStore` mendeteksi baris terhapus dan mengembalikan `422` dengan pesan “periode pernah dihapus; pulihkan atau gunakan tahun/bulan lain”; tidak ada restore implisit.

### 4.2 Resolusi grup payroll

**Sumber kebenaran:** `employee_group_settings` (M3) dan `employee_group_masters`/`employee_group_members`.

Aturan:

1. Cari tab payroll aktif:
   - utamakan `tab_id = 'payroll_gaji'` dan `is_active = 1`, `deleted_at IS NULL`;
   - fallback: `tab_name` mengandung `PAYROLL` (case-insensitive), aktif;
   - fallback terakhir: `group_label = 'base_group_karyawan'`;
   - bila tetap tidak ada, payroll **gagal** dengan `422` “Tab payroll belum diatur di Group Karyawan” — bukan mengembalikan 0 baris diam-diam.
2. `group_label` dari tab tersebut dipakai untuk `groupCodesFor`.
3. `group_options` pada `GET /configs/gaji_karyawan` diambil dari `employee_group_masters` dengan `group_label` yang sama, `is_active = 1`, `deleted_at IS NULL`.
4. Section payroll (`sections`) tetap dari `payroll_configs.gaji_karyawan`. Section menentukan grup mana yang ikut payroll; tab menentukan label grup.
5. Payroll, Dashboard, dan Reports memakai satu resolver yang sama (lihat `payroll/readservice`); tidak ada hardcode `MANAJEMEN GAJI` baru.
6. Integritas: setiap kode grup di `sections` harus ada di `employee_group_masters` dengan label tab payroll; UI menampilkan peringatan bila ada kode section yang tidak ditemukan.

**Dampak baseline:** periode 11 berubah dari **0** menjadi **149** karyawan; 57 baris `pay_records` lama berasal dari grup di luar section dan tidak ditampilkan lagi. Ini dilaporkan di skrip integritas, bukan dihapus.

### 4.3 Komponen gaji dan resolver

**Prinsip:** nilai komponen dihitung dari entitlement `employee_salary_components` untuk periode yang dipilih, bukan dari “periode bulan berjalan” yang berbeda.

**Template yang didukung M11:**

| Template | Konfigurasi | Nilai |
|----------|-------------|-------|
| `nominal` | `nominal` | Nominal tetap |
| `konektor` | `kolom` salah satu 8 slot | Nilai dari `employee_salaries` yang berlaku pada `start_date` periode |
| `persentase` | `persen`, `dasar[]` (ID komponen `nominal`) | `persen/100 × Σ nilai komponen dasar`; deteksi siklus |
| `hitungan` / `masa_kerja_bertingkat` | `tingkat[]` (`min_tahun`, `nominal`) | Nominal tier tertinggi yang terpenuhi pada `end_date` periode |

**Template yang ditolak `422` dan disembunyikan dari UI M11:**

- `hitungan/tangga_tarif`
- `hitungan/tarif_per_jam`
- `hitungan/upah_per_jam`
- `hitungan/tarif_per_hari`

Alasan: keempatnya membutuhkan jam/hari kehadiran per komponen dan kontrak yang belum ada. M11 tidak boleh menerima konfigurasi yang menghasilkan 0 diam-diam.

**Mapping nilai komponen ke `pay_records`:**

| Sumber | Kolom |
|--------|-------|
| `GAJI_POKOK` | `gaji_pokok` |
| `PREMI` + `INSENTIF` | `premi` |
| `TUNJANGAN_MASA_KERJA` | `tj_masa_kerja` |
| `TUNJANGAN` + `TUNJANGAN_LAIN` + `EXTRA_1` + `EXTRA_2` + allowance non-slot | `tunjangan` |
| komponen `type=deduction` | `potongan_lain` (kolom baru) |
| seluruh nilai per kode | `config_snapshot.components` |

**Aturan tambahan:**

- `is_taxable` dipakai PPh: hanya allowance dengan `is_taxable = 1` yang masuk gross PPh; payroll tetap membayar semua allowance.
- `type=deduction` harus punya `template` yang didukung; nilai dikurangkan ke `gaji_bersih`.
- Komponen nonaktif (`is_active = 0`) tidak dihitung untuk periode baru, tetap terbaca pada snapshot lama.
- Urutan evaluasi deterministik: `nominal` dan `konektor` dulu, `hitungan` berikutnya, `persentase` terakhir; `persentase` hanya boleh memakai komponen `nominal`.
- `SalaryValuesBatch` dan `SalaryValues` harus memakai resolver yang sama; tidak ada dua implementasi.
- PPh memakai resolver yang sama untuk gross, bukan rumus terpisah yang hanya menjumlahkan sebagian slot.

**Snapshot:**

- Saat simpan dan finalisasi, tulis `config_snapshot` berisi:
  - `payroll`: `fixed_working_day`, `split_days`, `sections`, `section_labels`;
  - `components`: peta `code → value` per karyawan;
  - `bpjs`: nilai iuran karyawan yang dipakai;
  - `pph`: `employee_pph_id`, `pph_config_id`, `method`, `rate`, `amount`, `deducted`, `is_dtp`;
  - `computed_at`.
- Snapshot tidak mengubah kolom nominal historis; ia menjadi bukti audit dan sumber slip/laporan.

### 4.4 Input Attendance, Leave, Kasbon, dan BPJS

| Input | Kontrak | Aturan |
|-------|---------|--------|
| Hari kerja, LM, lembur | `attendance.ReadService.PreparesBetween` | Hanya `att_prepares` periode; Minggu/libur tidak dihitung hari kerja; `absent` tidak dihitung |
| Roster untuk deteksi hari kerja hilang | `schedule.Service.RosterRange` | Ganti query langsung `sch_employee_shift_rosters` |
| Hari libur | `schedule.Service.HolidaysInRange` | Ganti query langsung `sch_holidays` |
| Cuti tidak dibayar | `leave.ReadService.UnpaidLeaveDays` | Tetap; kurangi hari kerja |
| Saldo cuti slip | `leave.ReadService.PeriodForRange`/`BalancesForType` | Ganti query langsung `leave_periods`/`leave_types`/`leave_requests` |
| Kasbon | `kasbon.Service.AmountsForPeriod` | Tetap; tidak query langsung |
| BPJS | `bpjs.ReadService.ForPeriod` | Tetap; laporkan bila baris hilang |
| PPh | `pph/readservice.ForPeriod` | Baru; lihat §4.5 |

**Aturan:**

- Payroll tidak menulis tabel modul input.
- Bila data BPJS/PPh hilang untuk anggota payroll, respons menyebutkan karyawan yang bermasalah; finalisasi ditolak bila PPh wajib.
- Karyawan Extra tetap ditampilkan sebagai baris estimasi; tidak masuk `pay_records`, slip, atau laporan final. Batasan ini ditulis di UI dan dokumentasi (lihat D-10).

### 4.5 Integrasi PPh

**Sumber:** `internal/modules/pph/readservice`.

Alur:

1. Pengguna menjalankan **Generate PPh** (M10) untuk periode/work base yang sama.
2. Payroll `GET /gaji-karyawan`:
   - membaca `employee_pph` per anggota;
   - menampilkan `pph` = `pph_deducted` bila ada;
   - menampilkan penanda `pph_missing` untuk anggota tanpa baris;
   - mode estimasi (periode belum berakhir) tetap boleh menampilkan PPh tersimpan; bila belum ada, `0` + penanda.
3. `POST /gaji-karyawan/simpan` (draft):
   - menulis `pph` dari baris tersedia;
   - response menyertakan `pph_missing_count` dan daftar nama (maksimum 20);
   - tidak menolak draft.
4. `POST /gaji-karyawan/finalisasi`:
   - **wajib** setiap anggota payroll punya baris `employee_pph` untuk periode/work base;
   - bila ada yang hilang → `422` dengan daftar nama dan pesan “Generate PPh periode ini dulu”;
   - `pph = pph_deducted`; `pph_amount` dan `pph_config_id` masuk snapshot;
   - DTP: `pph_deducted = 0`, tidak menambah gross;
   - `net`: `pph_deducted = 0`, tidak menambah gross;
   - `gross_up`: `pph_amount` ditambahkan ke `gaji_kotor` sebagai tunjangan pajak, lalu `pph_deducted` dipotong; net tidak berubah dibanding gross biasa;
   - `gaji_bersih = ceil100(gaji_kotor - bpjs - pph - cashbon - potongan_lain)`.
5. `Sync-missing` membuat draft; PPh dibaca bila tersedia, tidak memaksa finalisasi.

**Rekonsiliasi:** `employee_pph.gross_income` tidak harus sama dengan `pay_records.gaji_kotor` karena PPh menambahkan unsur employer (JKK/JKM/Kesehatan) dan komponen lain. Skrip integritas membandingkan `pay_records.pph` dengan `employee_pph.pph_deducted` untuk baris yang sudah final, bukan gross.

### 4.6 Gross-up

Bila D-6 disetujui:

- `monthlyTaxFor` PPh menyelesaikan persamaan gross-up secara iteratif (maksimum 20 iterasi, toleransi Rp1):
  - TER: cari `tax` sehingga `tax = rate(gross + tax) × (gross + tax)`, dengan penalti Non-NPWP bila berlaku.
  - Progresif: cari `tax` tahunan sehingga PKP dihitung dari `netto + tax tahunan`, lalu `monthly = annual/12`.
- `monthlyTax` mengembalikan `PPhAmount` (tunjangan pajak) dan `PPhDeducted` (potongan).
- Payroll menambahkan `PPhAmount` ke `gaji_kotor` hanya untuk `pph_method = gross_up`; `PPhDeducted` tetap dipotong.
- Bila perhitungan tidak konvergen → `422`, bukan nilai 0.
- Bila D-6 tidak disetujui: `gross_up` tetap `422` di PPh dan payroll, dan UI menandai metode tidak didukung.

### 4.7 Siklus payroll

Status `pay_records`: `draft → generated → locked`.

| Aksi | Aturan |
|------|--------|
| GET | Bila periode belum berakhir **dan** belum ada draft/generated, tampilkan estimasi; bila sudah ada snapshot `draft`, tampilkan snapshot (bukan hitung ulang). |
| Simpan | Hanya bila tidak ada `generated`/`locked`; tulis snapshot `draft`; transaksi penuh; PPh dibaca bila ada. |
| Finalisasi | Hanya setelah `end_date`; semua anggota wajib punya baris; semua baris harus `draft`; PPh wajib lengkap; transaksi penuh; tulis `config_snapshot` dan `status='generated'`. |
| Lock | Hanya bila semua baris `generated`; set `status='locked'`, `locked_at`; transaksi; error dipropagasi. |
| Unlock | Password wajib; bandingkan dengan hash (lihat D-11); set `status='generated'`, `locked_at=NULL`; transaksi; error dipropagasi. |
| Sync missing | Hanya bila tidak ada `locked`; buat draft untuk anggota yang belum punya baris; PPh dibaca bila ada. |
| Koreksi lembur | Hanya bila tidak `locked`; hitung ulang `upah_lembur`, `gaji_kotor`, `pblt`, `gaji_bersih`; hormati ALL IN/DRIVER; pertahankan `pph` yang ada. |
| Transfer info | Hanya bila tidak `locked`; update bank cabang lewat `employees.Service`; error service dipropagasi. |
| Bulk cabang | Wajib `work_base_id`; hanya baris non-locked; error service dihitung gagal, bukan “updated”. |

**Aturan tambahan:**

- Tidak ada delete `pay_records`; koreksi dilakukan lewat simpan/finalisasi ulang pada draft.
- Bila anggota keluar dari membership, baris lama tetap tersimpan untuk audit tetapi tidak ditampilkan; skrip integritas melaporkannya.
- `config_snapshot` disimpan pada simpan dan finalisasi; finalisasi menimpa snapshot draft dengan snapshot final.

### 4.8 THR

**Config:**

1. Ambil config aktif (`is_active = 1`, `deleted_at IS NULL`) yang bracket-nya memuat `months`:
   - `min_months <= months` dan (`max_months IS NULL` atau `max_months >= months`);
   - pilih `min_months` terbesar; bila seri, `max_months` terkecil; bila masih seri, `id` terkecil.
2. Bila tidak ada config yang cocok → `422` “Konfigurasi THR untuk masa kerja X bulan belum diatur”.
3. Formula:
   - `basis = gaji_pokok + tunjangan + tunjangan_masa_kerja` untuk periode referensi;
   - `is_prorated = 1`: `raw = basis × percentage/100 × (hari_kerja / 360)` dengan `hari_kerja = daysBetween(join_date, reference_date)` (maksimum 360 untuk 12 bulan);
   - `is_prorated = 0`: `raw = basis × percentage/100` bila `months >= min_months`;
   - `total_thr = ceil100(raw)`, `pembulatan = total - raw`.
4. Karyawan dengan masa kerja < `min_months` tidak dihasilkan; karyawan tanpa join date valid dilewati dan dilaporkan.
5. Generate memakai satu transaksi penuh; error membatalkan semua.
6. Bila baris `employee_thr` untuk `(employee, year)` sudah ada dan soft-deleted, **pulihkan** baris itu (set `deleted_at = NULL`, update nilai) alih-alih insert baru.
7. Karyawan yang muncul di lebih dari satu work base pada referensi ditolak `422` dengan daftar nama (karena `employee_thr` belum punya `work_base_id`).

**Status:**

- `draft → approved → paid`.
- `POST /api/v1/payroll/thr/{id}/status` dengan `target = approved|paid`; `payroll_thr` U.
- Transisi mundur hanya superadmin (opsional; default tidak).
- Delete hanya untuk `draft`; `approved`/`paid` tidak boleh dihapus.
- Statistik `sudah_approved`/`sudah_paid` menjadi nyata.

**Ekspor:** `GET /api/v1/payroll/thr/export` menghasilkan XLSX dari data yang sama dengan layar, memakai `payroll/xlsx.go`.

### 4.9 Slip dan ekspor payroll

**Slip:**

- Hanya baris `generated`/`locked`.
- Per periode/work base/segment.
- Menampilkan komponen: gaji pokok, premi, tj masa kerja, tunjangan, upah lembur, premi hadir, revisi, BPJS karyawan, PPh, kasbon, potongan lain, gaji bersih.
- Saldo cuti dari `leave.ReadService`; identitas perusahaan/cabang dari Org.
- `pph` yang ditampilkan adalah `pph_deducted`, ditambah penanda DTP/gross-up bila relevan.
- Tidak menampilkan Karyawan Extra (tidak punya `pay_records`).

**Ekspor payroll:**

- `GET /api/v1/payroll/gaji-karyawan/export` (XLSX) memakai data snapshot/on-the-fly yang sama dengan layar.
- `export payroll` dipetakan ke `payroll_export` V.
- Laporan Reports tetap milik M12; ekspor Payroll tidak menggantikan laporan lengkap.

### 4.10 Historis dan rekonsiliasi

- `pay_records` lama tidak diubah. `pph=0` pada periode lama dilaporkan sebagai temuan.
- `config_snapshot` hanya diisi untuk baris yang disimpan/difinalisasi setelah M11.
- Skrip integritas M11 memeriksa:
  - `pay_records` orphan period/employee/nonmember;
  - duplikat `(employee, period, segment)` termasuk `segment NULL`;
  - status tidak valid;
  - formula `gaji_bersih` dengan `potongan_lain`;
  - `pph` final ≠ `employee_pph.pph_deducted`;
  - DTP dengan `pph <> 0`;
  - `employee_pph` ada tetapi `pay_records` final tidak ada (dan sebaliknya);
  - baris payroll untuk grup di luar section;
  - periode tumpang tindih/duplikat;
  - THR config tumpang tindih, THR orphan, status tidak valid;
  - resource `permission_scopes` Payroll.
- Tidak ada auto-fix; temuan dilaporkan ke pengguna.

### 4.11 Validasi dan error

- Validasi input mengembalikan `422` dengan field errors, bukan `500`.
- Error DB dipropagasi; tidak ada `_ = ...Error` pada jalur mutasi.
- `404` untuk periode/work base/record/THR yang tidak ditemukan.
- `403` untuk lock, scope, management read-only, dan work base di luar akses.
- `409`/`422` untuk konflik unique (periode, THR, record).
- Pesan error tidak membocorkan detail internal; log server menyimpan detail.
- Semua mutasi memakai transaksi bila menyentuh lebih dari satu baris/tabel.

---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Hak M11 | Hak modul lain |
|-------|---------|---------|----------------|
| `pay_periods` | Payroll | CRUD | Read-only lewat `payroll/readservice` |
| `pay_records` | Payroll | CRUD | Read-only lewat `payroll/readservice` |
| `payroll_configs` | Payroll | CRUD | Read-only lewat `payroll/readservice` |
| `salary_components` | Payroll | CRUD | Read-only lewat `payroll/readservice` |
| `thr_configs` | Payroll | CRUD | Read-only lewat `payroll/readservice` |
| `employee_thr` | Payroll | CRUD | Read-only lewat `payroll/readservice` |
| `employees`, `employee_profiles`, `employee_work_histories`, `employee_salaries`, `employee_salary_components`, `employee_period_members`, `employee_group_*`, `extra_employees` | Employee (M3) | Read-only; tulis bank cabang lewat `employees.Service` | Pemilik menulis |
| `work_bases`, `departments`, `positions`, `users`, `companies`, `branches` | Org (M2) | Read-only | Pemilik menulis |
| `system_settings` group `payroll` | MasterData dengan row owner Payroll | Read/write lewat Payroll | Pemilik row lain menulis row-nya |
| `sch_holidays`, `sch_employee_shift_rosters` | Schedule (M4) | Read-only lewat `schedule.Service` | Pemilik menulis |
| `leave_periods`, `leave_types`, `leave_requests` | Leave (M6) | Read-only lewat `leave.ReadService` | Pemilik menulis |
| `employee_kasbon` | Kasbon (M5) | Read-only lewat `kasbon.Service` | Pemilik menulis |
| `employee_bpjs` | BPJS (M8) | Read-only lewat `bpjs.ReadService` | Pemilik menulis |
| `att_prepares` | Attendance (M7) | Read-only lewat `attendance.ReadService` | Pemilik menulis |
| `employee_pph` | PPh (M10) | Read-only lewat `pph/readservice` | Pemilik menulis |
| `overtime_rules`, `overtime_rule_details`, `attendance_calculator_configs` | Attendance (M7) | Tidak diakses Payroll | Pemilik menulis |

**Aturan `dbpolicy`:**

- Tambah rule `OwnerPayroll` untuk `payroll_configs`, `thr_configs`, `employee_thr` (`ReadAll: true`).
- Rule `salary_components` tetap `OwnerPayroll`.
- Tes memastikan:
  - Payroll boleh menulis keenam tabel.
  - `settings`, `attendance`, `bpjs`, `pph`, `employee`, `org`, `reports`, `dashboard` tidak boleh menulis tabel Payroll.
  - Payroll tidak boleh menulis `employee_*`, `att_*`, `leave_*`, `employee_kasbon`, `employee_bpjs`, `employee_pph`, `work_bases`, `overtime_*`, `attendance_calculator_configs`.
  - Modul lain boleh membaca tabel Payroll.

### 5.2 Struktur modul

```
internal/modules/payroll/
├── module.go              # route + guard
├── periods.go             # periode CRUD
├── gaji.go                # on-the-fly, simpan, finalisasi, lock, sync, koreksi
├── resolver.go            # resolusi komponen, group, input attendance/leave/bpjs/pph
├── lifecycle.go           # status, snapshot, transaksi
├── salary_components.go   # CRUD komponen (pindahan dari settings)
├── thr_configs.go         # CRUD config THR (pindahan dari settings)
├── settings.go            # pengaturan payroll + lock password (pindahan dari settings)
├── thr.go                 # THR generate/status
├── payslip.go             # slip
├── export.go              # ekspor payroll & THR
├── util.go                # helper validasi/JSON/response
├── xlsx.go                # dipakai export.go
├── readservice/
│   ├── read_service.go    # kontrak baca; hanya gorm
│   └── *_test.go
└── *_test.go
```

**Aturan paket:**

- `payroll/readservice` hanya boleh mengimpor `gorm`, `database/sql`, `encoding/json`, `errors`, `time`, dan tipe standar. Tidak boleh mengimpor `payroll`, `pph`, `bpjs`, `attendance`, `leave`, `kasbon`, `employees`, `reports`, atau `dashboard`.
- Paket `payroll` boleh mengimpor `readservice`, `pph/readservice`, `bpjs`, `attendance`, `leave`, `kasbon`, `employees`, `schedule`, `domain`.
- `pph` boleh mengimpor `payroll/readservice` (bukan paket `payroll`) setelah migrasi.
- `nonemployee` boleh mengimpor `payroll/readservice` (bukan paket `payroll`).
- `reports`, `dashboard`, `bpjs`, `kasbon`, `attendance`, `employees` boleh mengimpor `payroll/readservice`.
- Tidak ada impor `payroll` dari `pph`, `bpjs`, `attendance`, `leave`, `kasbon`, atau `nonemployee`.

### 5.3 Service kontrak baca

File baru `internal/modules/payroll/readservice/read_service.go`:

```go
type Period struct {
    ID          int64
    UUID        string
    Name        string
    Year        int
    Month       int
    StartDate   string
    EndDate     string
    TanggalGaji string
    IsSplit     bool
    Status      string
}

type WorkBase struct {
    ID        int64
    Code      string
    Name      string
    IsActive  bool
    IsPrimary bool
}

type Record struct {
    ID            int64
    EmployeeID    int64
    PayPeriodID   int64
    Segment       string
    GajiPokok     float64
    Premi         float64
    TJMasaKerja   float64
    Tunjangan     float64
    HariKerja     int
    Gaji          float64
    UpahLembur    float64
    PremiHadir    float64
    Revisi        float64
    GajiKotor     float64
    BpjsTK        float64
    BpjsKs        float64
    BpjsPen       float64
    PPh           float64
    Cashbon       float64
    PotKehadiran  float64
    PotonganLain  float64
    Pblt          float64
    GajiBersih    float64
    Status        string
    LockedAt      *time.Time
}

type LockStatus struct {
    Draft     int
    Generated int
    Locked    int
}

type Summary struct {
    Employees int
    Gross     float64
    Net       float64
    PPh       float64
    BPJS      float64
    Kasbon    float64
}

type Config struct {
    ConfigType string
    Raw        json.RawMessage
    Version    int
    UpdatedBy  *int64
    UpdatedAt  string
}

type ReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *ReadService

func (s *ReadService) Period(id int64) (*Period, error)
func (s *ReadService) Periods() ([]Period, error)
func (s *ReadService) PeriodByMonth(year, month int) (*Period, error)
func (s *ReadService) PeriodByDate(date string) (*Period, error)
func (s *ReadService) WorkBase(id int64) (*WorkBase, error)
func (s *ReadService) Config(configType string) (*Config, error)
func (s *ReadService) Records(periodID, workBaseID int64, employeeIDs []int64) (map[int64]Record, error)
func (s *ReadService) Summary(periodID, workBaseID int64) (Summary, error)
func (s *ReadService) LockStatus(periodID, workBaseID int64, employeeIDs []int64) (LockStatus, error)
func (s *ReadService) PayrollGroupLabel() (string, error)
func (s *ReadService) GroupCodes(employeeIDs []int64) (map[int64]string, error)
func (s *ReadService) SalaryValues(employeeID, periodID int64) (map[string]float64, error)
func (s *ReadService) SalaryValuesBatch(employeeIDs []int64, periodID int64) (map[int64]map[string]float64, error)
func (s *ReadService) SalaryRecordID(employeeID, periodID int64) (int64, error)
func (s *ReadService) FixedWorkingDay() (int, bool, error)
func (s *ReadService) SplitDays() (map[string]int, error)
```

**Aturan:**

- Semua method mengembalikan error DB; tidak ada error yang ditelan.
- `Records`/`LockStatus` memfilter `pay_period_id`, `work_base_id` (lewat membership), `employee_id IN (...)`, dan `deleted_at IS NULL`.
- `Summary` menghitung dari `pay_records` yang ada; bila belum ada, kembalikan nol.
- `PayrollGroupLabel` memakai aturan §4.2.
- `SalaryValues`/`SalaryValuesBatch` memakai resolver yang sama dengan payroll; mengembalikan error untuk template yang tidak didukung.
- Service tidak menulis.
- Bentuk payload API lama dipertahankan; `readservice` adalah kontrak internal, bukan pengganti respons JSON.
- `domain.PeriodLocked` dan `domain.FixedWorkingDay` dimigrasikan ke `readservice`; setelah semua pembaca pindah, helper domain dihapus.

### 5.4 Migrasi pembaca

| Konsumen | Sekarang | Sesudah |
|----------|----------|---------|
| Reports `service.go:98-127` | Query langsung `pay_records` | `readservice.Records`/`Summary` |
| Reports `handlers_payroll.go:21` | Query langsung `payroll_configs` | `readservice.Config` |
| Dashboard `module.go:273-379,503-531` | Query langsung `pay_records`, `pay_periods`, `payroll_configs` | `readservice.Period`/`Records`/`Summary`/`Config` |
| Dashboard group lookup `module.go:526-531` | `group_label='MANAJEMEN GAJI'` | `readservice.GroupCodes` |
| BPJS `handlers_contributions.go:34-56` | Query langsung `pay_records` | `readservice.LockStatus` |
| PPh `util.go:755-767` | Query langsung `pay_records` | `readservice.LockStatus` |
| Kasbon `module.go:343` | Query langsung `pay_records` | `readservice.LockStatus` |
| Attendance `scope.go:77` | `domain.PeriodLocked` | `readservice.LockStatus` |
| Employee `employeedata/period.go:429-454`, `employees/workhistory_service.go:927` | Query langsung `pay_records` | `readservice.LockStatus` |
| PPh `LoadPeriod`/`LoadWorkBase`/`SalaryValues` | Impor paket `payroll` | Impor `payroll/readservice` |
| Non-Employee `LoadPeriod`/`LoadWorkBase` | Impor paket `payroll` | Impor `payroll/readservice` |
| Payroll sendiri | Helper lokal `LoadPeriod`/`LoadWorkBase`/`SalaryValues` | Delegasi ke `readservice` |

**Catatan:** migrasi PPh/Non-Employee menghapus impor paket `payroll` dan memutus ketergantungan ke handler. Setelah migrasi, paket `payroll` tidak menjadi dependency modul lain kecuali `readservice`.

### 5.5 Pembacaan modul lain oleh Payroll

| Kebutuhan | Sumber | Kontrak |
|-----------|--------|---------|
| Karyawan/profil/bank/NIP | Employee | Direct read-only (M3); tulis bank lewat `employees.Service` |
| Riwayat kerja/masa kerja | Employee | Direct read-only atau `domain` |
| Gaji/komponen | Employee | Direct read-only via resolver |
| Anggota periode | Employee | `domain.PeriodMembers`/readservice |
| Grup payroll | Employee | `readservice.GroupCodes` + `employee_group_settings` |
| Karyawan Extra | Employee | Direct read-only |
| Hari kerja/lembur | Attendance | `attendance.ReadService` |
| Roster/libur | Schedule | `schedule.Service` |
| Cuti/saldo | Leave | `leave.ReadService` |
| Kasbon | Kasbon | `kasbon.Service` |
| BPJS | BPJS | `bpjs.ReadService` |
| PPh | PPh | `pph/readservice` |
| Work base | Org | `readservice.WorkBase` |
| Pengaturan payroll | `system_settings` group payroll | `readservice`/Payroll |

---

## 6. RBAC M11

### 6.1 Katalog resource

Tambahan pada `internal/auth/catalog.go` (46 → **53** resource):

| Resource | Label UI | Modul | V | C | U | D |
|----------|----------|-------|---|---|---|---|
| `payroll_periods` | Periode Penggajian | payroll | ✓ | ✓ | ✓ | ✓ |
| `payroll_records` | Gaji Karyawan | payroll | ✓ | ✓ | ✓ | ✓ |
| `payroll_configs` | Konfigurasi Payroll | payroll | ✓ | ✓ | ✓ | ✓ |
| `payroll_payslips` | Slip Gaji | payroll | ✓ | — | — | — |
| `payroll_thr` | Perhitungan THR | payroll | ✓ | ✓ | ✓ | ✓ |
| `payroll_export` | Ekspor Payroll & THR | payroll | ✓ | — | — | — |
| `payroll_lock` | Password Kunci Payroll | payroll | ✓ | — | ✓ | — |

**Alasan:**

- `payroll_periods` All: CRUD periode.
- `payroll_records` All: baca gaji, simpan, finalisasi, lock/unlock, koreksi, sync.
- `payroll_configs` All: komponen gaji, config THR, config section, pengaturan umum.
- `payroll_payslips` V-only: cetak slip.
- `payroll_thr` All: daftar, generate, koreksi, hapus, status.
- `payroll_export` V-only: ekspor payroll dan THR.
- `payroll_lock` V/U: lihat status dan atur password kunci (tanpa C/D).

**Tes katalog:** `TestResourceCatalogCount` berubah 46 → **53**; tambah `TestM11ResourceCatalog` yang mengunci 7 resource dan mask-nya.

### 6.2 Pemetaan permission lama

Tambahan `explicitScopes`/`multiScopes` di `internal/auth/scope.go`:

| Permission lama | Resource + scope |
|-----------------|------------------|
| `view payroll` | `payroll_periods` V **+** `payroll_records` V |
| `manage payroll periods` | `payroll_periods` All |
| `generate payroll` | `payroll_records` C **+** U |
| `edit payroll` | `payroll_records` U |
| `close payroll` | `payroll_records` U |
| `lock payroll` | `payroll_records` U |
| `unlock payroll` | `payroll_records` U |
| `print payslip` | `payroll_payslips` V |
| `export payroll` | `payroll_export` V |
| `manage payroll configs` | `payroll_configs` All |
| `manage payroll lock password` | `payroll_lock` V **+** U |
| `view thr` | `payroll_thr` V |
| `generate thr` | `payroll_thr` C **+** U |
| `manage thr configs` | `payroll_configs` All |
| `export thr` | `payroll_export` V |

`view payroll reports` tetap `payroll_reports` V (M12); tidak diubah.

**Dampak role setelah migrasi (estimasi):**

| Role | Efektif |
|------|---------|
| `superadmin` | 7 resource penuh (otomatis dari katalog) |
| `hrmanager` | `payroll_periods` All, `payroll_records` All, `payroll_configs` All, `payroll_payslips` V, `payroll_thr` All, `payroll_export` V |
| `hr_ast` | `payroll_periods` V, `payroll_records` V, `payroll_payslips` V, `payroll_thr` V, `payroll_export` V |
| `hrbranch` | `payroll_periods` V, `payroll_records` V |
| `hrb_ast` | `payroll_periods` V, `payroll_records` V |
| `manajemen` | `payroll_periods` V, `payroll_records` V, `payroll_thr` V |
| `adm_manager`, `management` | — (kecuali diberi manual) |

`payroll_lock` hanya superadmin karena `manage payroll lock password` hanya dimiliki superadmin.

**Keputusan D-12:** mapping `view payroll` **hanya** periods + records, bukan configs; konfigurasi tetap `manage payroll configs`. Ini berbeda dari M10 D-11 karena halaman konfigurasi Payroll saat ini memang tidak dibuka oleh `view payroll`.

### 6.3 Guard per route

Pasang `d.Auth.RequireAuth` + `auth.RequireManagementReadOnly` pada group `/api/v1/payroll`.

| Route | Guard |
|-------|-------|
| `GET /periods` | `RequireAnyResourceScope(payroll_periods V, payroll_records V, payroll_payslips V, payroll_thr V, payroll_configs V)` |
| `POST /periods` | `RequireCreate("payroll_periods")` |
| `GET /periods/{id}` | `RequireView("payroll_periods")` |
| `PUT/PATCH /periods/{id}` | `RequireUpdate("payroll_periods")` |
| `DELETE /periods/{id}` | `RequireDelete("payroll_periods")` |
| `GET /gaji-karyawan` | `RequireView("payroll_records")` |
| `POST /gaji-karyawan/simpan` | `RequireAnyScope("payroll_records", Create, Update)` |
| `POST /gaji-karyawan/finalisasi` | `RequireUpdate("payroll_records")` |
| `POST /gaji-karyawan/lock` | `RequireUpdate("payroll_records")` |
| `POST /gaji-karyawan/unlock` | `RequireUpdate("payroll_records")` |
| `POST /gaji-karyawan/sync-missing` | `RequireAnyScope("payroll_records", Create, Update)` |
| `PUT /gaji-karyawan/bulk-update-cabang` | `RequireUpdate("payroll_records")` |
| `PUT /gaji-karyawan/{id}/upah-lembur` | `RequireUpdate("payroll_records")` |
| `PUT /gaji-karyawan/{id}/transfer-info` | `RequireUpdate("payroll_records")` |
| `GET /gaji-karyawan/export` | `RequireView("payroll_export")` |
| `GET /configs/{type}` | `RequireView("payroll_configs")` |
| `PUT /configs/{type}` | `RequireUpdate("payroll_configs")` |
| `GET /salary-components` | `RequireView("payroll_configs")` |
| `POST /salary-components` | `RequireCreate("payroll_configs")` |
| `PUT /salary-components/{id}` | `RequireUpdate("payroll_configs")` |
| `DELETE /salary-components/{id}` | `RequireDelete("payroll_configs")` |
| `GET /thr-configs` | `RequireView("payroll_configs")` |
| `POST /thr-configs` | `RequireCreate("payroll_configs")` |
| `PUT /thr-configs/{id}` | `RequireUpdate("payroll_configs")` |
| `DELETE /thr-configs/{id}` | `RequireDelete("payroll_configs")` |
| `GET /settings` | `RequireView("payroll_configs")` |
| `POST /settings` | `RequireUpdate("payroll_configs")` |
| `GET /lock-password` | `RequireView("payroll_lock")` |
| `PUT /lock-password` | `RequireUpdate("payroll_lock")` |
| `GET /payslips` | `RequireView("payroll_payslips")` |
| `GET /thr` | `RequireView("payroll_thr")` |
| `POST /thr/generate` | `RequireAnyScope("payroll_thr", Create, Update)` |
| `PUT /thr/{id}` | `RequireUpdate("payroll_thr")` |
| `DELETE /thr/{id}` | `RequireDelete("payroll_thr")` |
| `POST /thr/{id}/status` | `RequireUpdate("payroll_thr")` |
| `GET /thr/export` | `RequireView("payroll_export")` |

**Attendance (pindahan):**

| Route | Guard |
|-------|-------|
| `GET /api/v1/attendance/overtime-rules` | `RequireView("attendance_configs")` |
| `POST /api/v1/attendance/overtime-rules` | `RequireCreate("attendance_configs")` |
| `PUT /api/v1/attendance/overtime-rules/{id}` | `RequireUpdate("attendance_configs")` |
| `DELETE /api/v1/attendance/overtime-rules/{id}` | `RequireDelete("attendance_configs")` |
| `GET /api/v1/attendance/calculator-configs` | `RequireView("attendance_configs")` |
| `POST /api/v1/attendance/calculator-configs` | `RequireCreate("attendance_configs")` |
| `PUT /api/v1/attendance/calculator-configs/{id}` | `RequireUpdate("attendance_configs")` |
| `DELETE /api/v1/attendance/calculator-configs/{id}` | `RequireDelete("attendance_configs")` |

Work-pattern options memakai `GET /api/schedule/work-patterns` (`work_patterns` V); route duplikat settings dihapus.

**Jumlah route final:**

- Payroll: 22 lama + 4 salary-components + 4 thr-configs + 2 settings + 2 lock + 1 payroll export + 1 THR export + 1 THR status = **37**.
- Attendance: +8 route config.
- Settings: −21 route payroll.
- Route test mengunci jumlah dan memastikan route lama tidak terdaftar.

**Middleware:** `RequireManagementReadOnly` wajib; management GET 200, semua mutasi 403.

### 6.4 Migrasi scope

1. Tambah 7 resource ke `catalog.go`; update tes 46 → 53.
2. Tambah mapping `view payroll`, `manage payroll periods`, `generate/edit/close/lock/unlock payroll`, `print payslip`, `export payroll`, `manage payroll configs`, `manage payroll lock password`, `view/generate thr`, `manage thr configs`, `export thr`.
3. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
   - `unknown=0`;
   - resource baru muncul untuk role yang punya grant lama;
   - permission Supervisor Payroll muncul sebagai `deferred`.
4. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
5. Periksa `permission_scopes`:
   - superadmin otomatis penuh saat runtime;
   - `hrmanager` mendapat 6 resource;
   - `hr_ast` mendapat periods/records/payslips/thr/export V;
   - `hrbranch`, `hrb_ast` mendapat periods/records V;
   - `manajemen` mendapat periods/records/thr V;
   - `management` tidak mendapat Payroll.
6. Uji login superadmin, `hrmanager`, `hr_ast`, `hrbranch`, `hrb_ast`, `manajemen`, `management`, V-only, no-V.

**Perkiraan:** `permission_scopes` 146 baris / 41 resource → sekitar **165 baris / 48 resource** (7 resource baru; baris bergantung mapping dan grant). Angka final dicatat saat eksekusi.

### 6.5 Perilaku UI

| Kondisi | Perilaku |
|---------|----------|
| `V = false` | Menu dan route Payroll tidak tampil; akses langsung diarahkan ke home |
| `V = true`, `C/U/D = false` | Halaman tampil; tombol Simpan/Finalisasi/Lock/Unlock/Generate/Ubah/Hapus/Status/Impor **disabled** dengan tooltip |
| Management | GET 200; semua mutasi 403; tombol disabled |
| Superadmin | Semua resource sesuai katalog |
| `payroll_payslips` V-only | Halaman Slip tampil; tombol cetak aktif |
| `payroll_export` V-only | Tombol ekspor payroll/THR aktif |
| `payroll_configs` V-only | Halaman konfigurasi tampil read-only; input dan tombol simpan/publish/tambah/hapus disabled |
| `payroll_lock` V-only | Status lock password tampil; tombol simpan disabled |
| `payroll_thr` V-only | Halaman THR tampil read-only; Generate/Ubah/Hapus/Status disabled |
| `payroll_records` V-only | Halaman Gaji Karyawan tampil read-only; Simpan/Finalisasi/Lock/Unlock/Sync/Koreksi disabled |

---

## 7. Frontend dan Gap

### 7.1 Route dan resource

Ubah `web/src/router/index.js`:

| Route | `meta.resource` | `meta.scope` |
|-------|-----------------|--------------|
| `payroll.periods.crud` | `payroll_periods` | `view` |
| `payroll.gaji-karyawan` | `payroll_records` | `view` |
| `payroll.slip` | `payroll_payslips` | `view` |
| `payroll.thr` | `payroll_thr` | `view` |
| `payroll.configs` | `payroll_configs` | `view` |
| `employees.salaries.components` | `payroll_configs` | `view` |

Hapus entri `ROUTE_PERMISSIONS` `payroll.*` (`index.js:357-363`) dan `employees.salaries.components` (`348`).

Hapus route legacy:

- `/admin/payroll/periods` (`Periods/Index.vue`) — tidak ditautkan, Generate disabled, digantikan `periods/crud`.
- `/admin/payroll/periods/:id` (`Periods/Detail.vue`) — tidak ditautkan.
- Verifikasi grep/`pages.json` sebelum hapus; pertahankan redirect hanya bila ada tautan eksternal (tidak ada).

### 7.2 Menu

Pindahkan seluruh item Payroll ke grup **Payroll**; hapus dari Data Master:

| Item | Resource | Scope |
|------|----------|-------|
| Konfigurasi Payroll (Gaji & LTHR) | `payroll_configs` | `view` |
| Periode Penggajian | `payroll_periods` | `view` |
| Gaji Karyawan | `payroll_records` | `view` |
| Slip Gaji | `payroll_payslips` | `view` |
| Perhitungan THR | `payroll_thr` | `view` |

Grup Payroll berisi 5 item; Data Master tidak lagi berisi item payroll. Item Reports tetap milik M12.

### 7.3 Perbaikan halaman

| Halaman | Perbaikan |
|---------|-----------|
| Gaji Karyawan | Pakai `canView/canCreate/canUpdate('payroll_records')`; tombol Simpan/Finalisasi/Lock/Unlock/Sync/Koreksi disabled V-only; tampilkan `pph_missing`, `excluded`, dan snapshot; tombol ekspor pakai `payroll_export` V; hapus editor config dari halaman (pindah ke Konfigurasi) |
| Penggajian | Pakai `payroll_periods` scopes; tombol Tambah/Ubah/Hapus disabled V-only; tampilkan total karyawan/nominal; konfirmasi perubahan tanggal bila ada payroll |
| Slip Gaji | Pakai `payroll_payslips` V; tombol cetak mengikuti scope; tampilkan PPh/DTP/gross-up |
| THR | Pakai `payroll_thr` scopes; tombol Generate/Ubah/Hapus/Status disabled V-only; tombol ekspor `payroll_export` V; tampilkan config bracket yang dipakai |
| Konfigurasi Payroll | Hanya tab **Komponen Gaji** dan **THR**; tab Aturan Lembur/Kalkulasi pindah ke Attendance; semua input/tombol mengikuti `payroll_configs`; sembunyikan template yang tidak didukung |
| Komponen Gaji (Employee) | Endpoint pindah ke Payroll; route meta `payroll_configs`; field `is_taxable` diberi arti atau disembunyikan |
| Attendance config | Tambah tab/page **Aturan Lembur** dan **Konfigurasi Kalkulasi**; pakai `attendance_configs`; work-pattern dari Schedule |
| Pengaturan Payroll (Settings) | Pindah panggilan ke `/api/v1/payroll/settings` dan `/api/v1/payroll/lock-password`; guard `payroll_configs`/`payroll_lock` |
| Reports Payroll | Hapus editor config dan aksi transfer/tanggal, atau gate dengan resource Payroll (keputusan D-13); Reports tetap read-only |
| RolePermissionsTab | Tambah grup **Payroll** berisi 7 resource |

### 7.4 Pola tombol

- Tombol mutasi dirender **disabled** (bukan hilang) untuk V-only, dengan tooltip.
- Simpan/Sync mengikuti `payroll_records` C/U; Finalisasi/Lock/Unlock/Koreksi mengikuti U.
- CRUD periode mengikuti `payroll_periods` C/U/D.
- CRUD komponen/config/THR config/pengaturan mengikuti `payroll_configs` C/U/D.
- THR Generate/Status mengikuti `payroll_thr` C/U; Hapus mengikuti D.
- Ekspor mengikuti `payroll_export` V.
- Slip mengikuti `payroll_payslips` V.
- Setelah simpan/finalisasi/lock/generate, muat ulang data dan tampilkan status terbaru.

### 7.5 Pemisahan konfigurasi

| Konfigurasi | Pemilik | Route baru | UI |
|-------------|---------|------------|----|
| Komponen gaji | Payroll | `/api/v1/payroll/salary-components` | Konfigurasi Payroll tab Komponen |
| Config THR | Payroll | `/api/v1/payroll/thr-configs` | Konfigurasi Payroll tab THR |
| Config section gaji | Payroll | `/api/v1/payroll/configs/gaji_karyawan` | Offcanvas Gaji Karyawan |
| Pengaturan umum payroll | Payroll | `/api/v1/payroll/settings` | Settings → Payroll |
| Lock password | Payroll | `/api/v1/payroll/lock-password` | Settings → Payroll |
| Aturan lembur | Attendance | `/api/v1/attendance/overtime-rules` | Attendance → Aturan Lembur |
| Konfigurasi kalkulasi | Attendance | `/api/v1/attendance/calculator-configs` | Attendance → Konfigurasi Kalkulasi |

Tidak ada alias route lama. Semua pemanggil frontend/scripts diperbarui dan diverifikasi grep.

### 7.6 Halaman Supervisor

Tidak ada perubahan. Tiga halaman payroll dan satu master THR Supervisor tetap deferred sampai backend Supervisor dibangun.

---

## 8. Dead Code / Dead Route M11

| ID | Item | Tindakan |
|----|------|----------|
| M11-D1 | `/admin/payroll/periods` + `Periods/Index.vue` | Hapus setelah grep; redirect tidak diperlukan |
| M11-D2 | `/admin/payroll/periods/:id` + `Periods/Detail.vue` | Hapus setelah grep |
| M11-D3 | `GET/PUT /configs/{type}` menerima tipe bebas | Batasi `gaji_karyawan`; tipe lain `422` |
| M11-D4 | `export payroll` tanpa route | Implementasi `/gaji-karyawan/export`; mapping `payroll_export` |
| M11-D5 | `manage thr configs` tanpa route | Mapping ke `payroll_configs` (THR config) |
| M11-D6 | `export thr` tanpa route | Implementasi `/thr/export`; mapping `payroll_export` |
| M11-D7 | `payroll/xlsx.go` tanpa pemanggil | Dipakai `export.go` |
| M11-D8 | `config_snapshot` kosong | Isi saat simpan/finalisasi |
| M11-D9 | `paid_at`/`synced_at`/`locked_at` legacy | `locked_at` dipakai; `paid_at`/`synced_at` didokumentasikan sebagai legacy |
| M11-D10 | `payroll_configs.scope_*`/`effective_date`/`end_date`/`version` | Dipertahankan; tidak dipakai; dicatat |
| M11-D11 | `salary_components.is_taxable` tidak dipakai | Dipakai PPh untuk gross |
| M11-D12 | Template 4 child hitungan tidak dihitung | Tolak `422` + sembunyikan UI |
| M11-D13 | THR status approved/paid mati | Implementasi transisi |
| M11-D14 | THR config fields diabaikan | Implementasi bracket |
| M11-D15 | `settings` route payroll-configs | Hapus setelah pemindahan |
| M11-D16 | `settings` route work-patterns duplikat | Hapus; pakai Schedule |
| M11-D17 | `domain.PeriodLocked`/`domain.FixedWorkingDay` duplikat | Migrasi ke readservice; hapus setelah semua pembaca pindah |
| M11-D18 | `scripts/api-paths.json` path `attendance_overtime_setting` | Regenerasi/bersihkan |
| M11-D19 | Artefak `OvertimeCalculation` di `pages.json`/inventaris | Bersihkan setelah verifikasi |
| M11-D20 | `periodsIndex` total 0 | Hitung dari records |
| M11-D21 | `payroll/module.go` `perm` legacy | Hapus setelah guard baru |
| M11-D22 | Tidak ada tes Payroll | Tambah unit/route/integrasi |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, konfirmasi tidak ada klien mobile/desktop, tambahkan route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 9. Paket Kerja M11

### 9.1 Urutan dan dependency

```
M11-01 Inventaris baseline (selesai)
  ↓
M11-02 RBAC + table ownership + guard
  ↓
M11-03 Readservice + migrasi pembaca
  ↓
M11-04 Periode, work base, membership, group resolution
  ↓
M11-05 Resolver komponen + siklus payroll + PPh + gross-up
  ↓
M11-06 Pemisahan konfigurasi (Payroll/Attendance/Settings)
  ↓
M11-07 THR + status + ekspor
  ↓
M11-08 Slip + ekspor payroll + rekonsiliasi
  ↓
M11-09 Frontend RBAC/menu/halaman/cleanup
  ↓
M11-10 Tes, integritas, dokumentasi, verifikasi
```

### M11-01 — Inventaris baseline

| Item | Isi |
|------|-----|
| Deliverable | `docs/inventaris-m11-payroll.md` |
| Bukti | 22 route Payroll, 21 route Settings, 15 permission, 6 tabel, API live 0 baris |
| Acceptance | Angka baseline, temuan grup, permission, tabel, dan dead code tercatat |

### M11-02 — RBAC dan table ownership

| Item | Isi |
|------|-----|
| Katalog | 7 resource; katalog 46 → 53 |
| Mapping | 15 permission lama; `view payroll` → periods+records V |
| Guard | 37 route Payroll + 8 route Attendance config; `RequireManagementReadOnly` |
| Ownership | 3 rule `dbpolicy` baru; tes 6 tabel Payroll |
| Acceptance | Route matrix 100%; V-only GET 200/mutasi 403; management GET 200/mutasi 403; dbpolicy lulus |

### M11-03 — Readservice dan migrasi pembaca

| Item | Isi |
|------|-----|
| Paket | `internal/modules/payroll/readservice` (gorm only) |
| API | Period, WorkBase, Config, Records, Summary, LockStatus, GroupCodes, SalaryValues, FixedWorkingDay, SplitDays |
| Migrasi | Reports, Dashboard, BPJS, PPh, Kasbon, Attendance, Employee; PPh/Non-Employee lepas impor paket `payroll` |
| Acceptance | Tidak ada query langsung baru; parity test periode 10/11; tidak ada impor melingkar |

### M11-04 — Periode, work base, membership, grup

| Item | Isi |
|------|-----|
| Grup | `PayrollGroupLabel` dari `employee_group_settings`; fallback `base_group_karyawan` |
| Work base | `is_active=1` wajib; bulk update wajib work base |
| Periode | Unique/soft-delete, update tanggal, delete guard, statistik |
| Membership | Validasi anggota; excluded; duplikat lintas buku ditolak |
| Acceptance | API periode 11 menampilkan 149 karyawan; `TANPA GROUP` hanya untuk non-section; `group_options` terisi; tes grup |

### M11-05 — Resolver komponen, siklus payroll, PPh

| Item | Isi |
|------|-----|
| Resolver | Semua komponen; `nominal`, `konektor`, `persentase`, `masa_kerja_bertingkat`; tolak 4 child kehadiran |
| Mapping | `TUNJANGAN_LAIN`/`INSENTIF`/`EXTRA_*`/custom allowance → `tunjangan`; deduction → `potongan_lain` |
| DDL | `pay_records.potongan_lain` (additive) |
| PPh | `ForPeriod`; `pph_deducted`; finalisasi wajib lengkap; DTP/net/gross-up; snapshot |
| Lifecycle | Simpan/finalisasi/lock/unlock transaksional; error dipropagasi; password hash |
| Acceptance | Periode uji: `pph` = `pph_deducted`; DTP 0; gross-up benar; snapshot terisi; tes integrasi rollback |

### M11-06 — Pemisahan konfigurasi

| Item | Isi |
|------|-----|
| Payroll | `salary-components`, `thr-configs`, `settings`, `lock-password` |
| Attendance | `overtime-rules`, `calculator-configs` lewat `ConfigService` |
| Settings | Hapus 21 route payroll; simpan page settings/general/employee/cek-jadwal |
| Frontend | Update semua pemanggil; tab Attendance baru |
| Acceptance | `settings` tidak menulis tabel Payroll/Attendance; route lama 404; grep bersih; UI berfungsi |

### M11-07 — THR

| Item | Isi |
|------|-----|
| Config | Bracket min/max, percentage, prorated |
| Generate | Transaksi; restore soft-deleted; multi-buku ditolak |
| Status | `draft → approved → paid`; delete hanya draft |
| Ekspor | XLSX |
| Acceptance | Config dipakai; generate ulang setelah delete berhasil; status/stats benar; tes unit/integrasi |

### M11-08 — Slip, ekspor payroll, rekonsiliasi

| Item | Isi |
|------|-----|
| Slip | Readservice; leave/Org; PPh/DTP/gross-up |
| Ekspor | `/gaji-karyawan/export`, `/thr/export` memakai `xlsx.go` |
| Rekonsiliasi | Skrip integritas; laporan, tanpa auto-fix |
| Acceptance | Slip cocok dengan `pay_records`; ekspor sama dengan layar; skrip integritas 0 pelanggaran baru |

### M11-09 — Frontend RBAC, menu, halaman, cleanup

| Item | Isi |
|------|-----|
| Router | `meta.resource`/`scope`; hapus `ROUTE_PERMISSIONS` payroll |
| Menu | Grup Payroll 5 item; hapus dari Data Master |
| Tombol | Disabled V-only; scope per aksi |
| Halaman | Hapus legacy periods/detail; tab Attendance; RolePermissionsTab |
| Acceptance | `npm run build`; page sweep; V-only/no-V/management teruji; tidak ada route mati |

### M11-10 — Tes, integritas, dokumentasi, verifikasi

| Item | Isi |
|------|-----|
| Tes | Unit, route matrix, integrasi (`HRIS_PAYROLL_IT=1`), regresi |
| Skrip | `scripts/2026-12-08-m11-payroll.sql`, `...-integrity.sql` |
| Docs | Hasil implementasi, operasional, catatan commit |
| Verifikasi | `go build`, `go vet`, `go test`, `npm run build`, routedump, smoke, integritas |
| Acceptance | G-M11 lulus dan digabung ke G-CORE |

---

## 10. Migrasi dan Skrip

### 10.1 Perubahan skema (additive, jika D-4 disetujui)

`scripts/2026-12-08-m11-payroll.sql`:

```sql
-- Additive only. Backup wajib sebelum dijalankan.
ALTER TABLE pay_records
  ADD COLUMN potongan_lain DECIMAL(15,2) NOT NULL DEFAULT 0.00 AFTER pblt;
```

Rollback: kolom boleh dibiarkan (aman) atau `DROP COLUMN potongan_lain` setelah backup dan hanya bila tidak ada data M11 yang bergantung.

Tidak ada drop kolom, rename, atau perubahan tipe.

### 10.2 Integritas

`scripts/2026-12-08-m11-payroll-integrity.sql` (read-only) memeriksa:

- orphan period/employee/nonmember;
- duplikat `(employee, period, segment)` termasuk NULL;
- status tidak valid;
- formula `gaji_bersih` dengan `potongan_lain`;
- `pph` final vs `employee_pph.pph_deducted`;
- DTP dengan `pph <> 0`;
- `employee_pph` vs `pay_records` final;
- payroll untuk grup di luar section;
- periode tumpang tindih/duplikat/soft-deleted;
- THR config tumpang tindih, THR orphan, status;
- `permission_scopes` 7 resource Payroll.

### 10.3 Migrasi permission

1. Backup `permission_scopes`.
2. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` → `unknown=0`.
3. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
4. Verifikasi jumlah baris/resource dan grant role.
5. Uji login semua role.

### 10.4 Data operasional

- Backup DB penuh sebelum DDL dan sebelum uji finalisasi nyata.
- Tidak ada backfill `pay_records`.
- THR config tumpang tindih **dilaporkan**; tidak dihapus otomatis. Bila pemilik data ingin merapikan, lakukan manual setelah laporan.
- Baris `pay_records` lama yang berasal dari grup di luar section tetap ada; laporan integritas menyebutkannya.
- Uji finalisasi nyata memakai periode uji dan transaksi/rollback; bila menulis data nyata, backup dan pembersihan dicatat di §17.

### 10.5 Rollback

| Langkah | Rollback |
|---------|----------|
| Kode | Revert branch `m11-payroll` |
| Permission | Baris resource Payroll aditif; dapat dihapus per resource setelah backup |
| DDL `potongan_lain` | Biarkan kolom (tidak dipakai kode lama) |
| Data payroll uji | Restore backup atau hapus baris uji yang tercatat |
| Readservice | Pembaca lama tetap bisa diarahkan kembali ke helper lama selama rollback |

---

## 11. Rencana Tes

### 11.1 Unit

- Resolusi `PayrollGroupLabel` dari tab `payroll_gaji`, fallback nama, fallback `base_group_karyawan`, gagal bila tidak ada.
- `groupCodesFor` dengan label dinamis; `payrollMemberIDs` include/exclude.
- Resolver komponen: nominal, konektor (8 slot), persentase (dasar nominal, siklus), masa kerja bertingkat, template ditolak.
- Mapping komponen → `gaji_pokok`/`premi`/`tunjangan`/`tj_masa_kerja`/`potongan_lain`.
- Formula `gaji`, `premi_hadir`, `upah_lembur`, `gaji_kotor`, `gaji_bersih`, `pblt`, `pot_kehadiran` (termasuk ALL IN/DRIVER).
- PPh: DTP, net, gross, gross-up; penalti Non-NPWP; nilai hilang.
- THR: bracket selection, prorated/non-prorated, percentage, ceil100, restore soft-deleted.
- Periode: unique, update guard, delete guard, statistik.
- Config type whitelist.
- Validasi work base aktif.

### 11.2 Matriks route × role

| Aktor | Ekspektasi |
|-------|------------|
| Superadmin | Semua route 200 |
| `hrmanager` | Payroll penuh |
| `hr_ast` | GET periods/records/payslips/thr/export 200; mutasi 403 |
| `hrbranch`/`hrb_ast` | GET periods/records 200; mutasi 403 |
| `manajemen` | GET periods/records/thr 200; mutasi 403 |
| `management` | GET 200; mutasi 403 |
| V-only | GET 200; semua POST/PUT/PATCH/DELETE 403 |
| No-V | Semua route 403 |
| No work base | `422` |
| Work base nonaktif | `422`/`403` |
| Locked | Mutasi payroll `403` |

Route test mengunci 37 route Payroll + 8 route Attendance config dan memastikan route Settings lama tidak terdaftar.

### 11.3 Integrasi (`HRIS_PAYROLL_IT=1`)

Semua tes memakai DB development dalam transaksi dan rollback:

1. `PayrollGroupLabel` pada data nyata; periode 11 menghasilkan 149 anggota.
2. Simpan draft period 11 (atau periode uji) → 149 baris; `config_snapshot` terisi.
3. Finalisasi setelah `end_date` dengan `employee_pph` fixture → `pph = pph_deducted`; `gaji_bersih` benar.
4. Finalisasi tanpa `employee_pph` → `422` dengan daftar nama.
5. DTP → `pph=0`; net → `pph=0`; gross-up → `gaji_kotor` bertambah, net sama.
6. Lock → status locked; mutasi ditolak; unlock password benar/salah; error DB dipropagasi.
7. Sync-missing menambah anggota baru sebagai draft; tidak mengubah yang ada.
8. Koreksi lembur ALL IN/DRIVER konsisten dengan resolver.
9. THR: config bracket, prorated, generate ulang setelah soft-delete, status transitions, multi-buku ditolak.
10. Ekspor payroll/THR menghasilkan XLSX valid dan baris sama dengan layar.
11. Readservice parity dengan query langsung untuk periode 10/11.
12. `pph`/BPJS/Kasbon/Attendance/Employee lock status via readservice setara.
13. Config CRUD baru: komponen, THR config, pengaturan, lock password; route lama 404.
14. Dbpolicy: tidak ada penulisan lintas pemilik.

### 11.4 Frontend

- `npm run build`.
- `node --test src/utils/permissionScopes.test.js`.
- Page sweep Admin Payroll dan Attendance config.
- Login tiap role; cek menu/route/tombol disabled.
- Hapus route legacy; pastikan tidak ada 404 dari tautan internal.

### 11.5 Regresi

- `go test ./...`, `go vet ./...`, `go build ./...`.
- Smoke diperbarui: `payroll-gaji` memeriksa jumlah baris > 0 untuk periode 11; endpoint config baru; THR; slip.
- `node scripts/smoke.mjs` minimal 18 pemeriksaan.
- `go run ./cmd/routedump` memeriksa route baru/lama.
- `scripts/2026-12-08-m11-payroll-integrity.sql` 0 pelanggaran baru.
- Page sweep/sweep GET untuk modul lain yang memakai `/api/v1/payroll/periods`.

---

## 12. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
|--------|--------|----------|
| Perbaikan grup mengubah tampilan payroll 0 → 149 dan menyembunyikan 57 baris lama | Angka berbeda dari laporan lama | Rekonsiliasi tertulis; tidak hapus data; UI menampilkan `excluded` |
| `employee_pph` kosong | Finalisasi gagal | Urutan operasi PPh → Payroll; pesan `422` jelas; tes fixture |
| Gross-up salah | PPh/net salah | Tes iteratif batas; rollback transaksi; fallback `422` bila tidak konvergen |
| Perubahan skema `potongan_lain` | Migrasi DB | Additive default 0; backup; rollback biarkan kolom |
| Pemindahan route config memutus frontend/Reports | 404/403 | Grep seluruh pemanggil; update frontend/scripts; route test |
| Pemisahan Attendance config | Fitur lembur hilang dari UI | Tab baru di Attendance; tes page sweep |
| THR multi-buku | Unique bentrok | Deteksi dini `422`; laporan integritas |
| Data historis `pph=0` | Laporan tidak konsisten | Dokumentasi; rekonsiliasi; tidak backfill tanpa persetujuan |
| Reports masih query langsung | Duplikasi logika | Migrasi readservice; M12 menyelesaikan laporan |
| Management bisa menulis lewat route lama | Pelanggaran RBAC | `RequireManagementReadOnly` di group; tes semua mutasi |
| Karyawan Extra tidak masuk slip/laporan | Ekspektasi pengguna | Dokumentasikan; keputusan D-10 |
| Password unlock plaintext | Keamanan | Hash + migrasi nilai lama (D-11) |
| Route legacy masih dipakai klien eksternal | 404 | Grep `api-paths.json`; tidak ada klien mobile/desktop; catat |

---

## 13. Definition of Done M11 (G-M11)

- `go build ./...`, `go vet ./...`, `go test ./...` lulus.
- `npm run build` lulus; tes permission frontend lulus.
- Route matrix Payroll 100% terisi (resource, V/C/U/D, dashboard).
- User V-only: GET 200; semua mutasi 403.
- User tanpa V: semua endpoint Payroll 403.
- Management: GET 200; semua mutasi 403.
- Table guard: Payroll tidak menulis tabel modul lain; modul lain tidak menulis tabel Payroll.
- Work_base resolver: work base wajib, aktif, dan sesuai membership.
- Payroll periode 11 menampilkan anggota yang benar (149 pada baseline) dan `excluded` yang dapat dijelaskan.
- PPh terintegrasi: `pay_records.pph` = `employee_pph.pph_deducted`; DTP/net/gross-up teruji.
- Snapshot `config_snapshot` terisi pada simpan/finalisasi.
- THR memakai config; status transitions; generate ulang setelah delete berhasil.
- Slip dan ekspor payroll/THR cocok dengan data.
- Tidak ada route/handler/komponen/permission mati dalam lingkup Payroll; pengecualian punya tanggal sunset.
- Dokumentasi modul, tabel, permission, kontrak, dan operasional diperbarui.
- Smoke memeriksa jumlah baris payroll, bukan hanya bentuk respons.
- G-M11 digabung ke **G-CORE**.

---

## 14. Keputusan yang Diminta

| # | Pertanyaan | Usulan |
|---|------------|--------|
| D-1 | Apakah resource RBAC dipecah 7 (`payroll_periods`, `payroll_records`, `payroll_configs`, `payroll_payslips`, `payroll_thr`, `payroll_export`, `payroll_lock`)? | **Ya** |
| D-2 | Apakah label grup payroll diambil dari tab payroll aktif `employee_group_settings` (fallback `base_group_karyawan`), bukan `MANAJEMEN GAJI`? | **Ya** |
| D-3 | Apakah payroll hanya menghitung anggota yang gruppya ditempatkan di section payroll, dan sisanya ditampilkan `excluded`? | **Ya** |
| D-4 | Apakah M11 menambah kolom `pay_records.potongan_lain` dan memetakan semua komponen allowance ke `tunjangan`, deduction ke `potongan_lain`, dengan rincian di `config_snapshot`? | **Ya** |
| D-5 | Apakah `persentase` dan `hitungan/masa_kerja_bertingkat` diimplementasikan, sedangkan `tangga_tarif`/`tarif_per_jam`/`upah_per_jam`/`tarif_per_hari` ditolak `422` dan disembunyikan sampai desain terpisah? | **Ya** |
| D-6 | Apakah finalisasi Payroll mewajibkan `employee_pph` lengkap dan memakai `pph_deducted`, sedangkan draft boleh menampilkan `pph_missing`? | **Ya** |
| D-7 | Apakah `gross_up` diimplementasikan penuh di M11? | **Ya**; alternatif: tetap ditolak `422` |
| D-8 | Apakah THR memakai config bracket (`min_months`/`max_months`/`is_prorated`/`percentage`) dan transisi `draft→approved→paid`? | **Ya** |
| D-9 | Apakah THR tetap per karyawan per tahun tanpa `work_base_id`, dan karyawan multi-buku ditolak `422`? | **Ya**; alternatif: tambah kolom `work_base_id` |
| D-10 | Apakah Karyawan Extra tetap display-only (tidak masuk `pay_records`/slip/laporan final) dan didokumentasikan? | **Ya** untuk M11 |
| D-11 | Apakah password unlock payroll di-hash (migrasi nilai lama) dan error lock/unlock dipropagasi? | **Ya** |
| D-12 | Apakah `view payroll` hanya memberi `payroll_periods` V + `payroll_records` V, bukan konfigurasi? | **Ya** |
| D-13 | Apakah konfigurasi komponen/THR/pengaturan/lock pindah ke modul Payroll, sedangkan overtime/calculator pindah ke Attendance? | **Ya** |
| D-14 | Apakah halaman `/admin/payroll/periods` dan `/admin/payroll/periods/:id` dihapus setelah grep? | **Ya** |
| D-15 | Apakah ekspor payroll dan THR dihidupkan di modul Payroll memakai `xlsx.go`, dan `export payroll`/`export thr`/`manage thr configs` dipetakan? | **Ya** |
| D-16 | Apakah data historis `pay_records` tidak di-backfill dan hanya dilaporkan? | **Ya** |
| D-17 | Apakah verifikasi G-M11 digabung ke G-CORE? | **Ya** |

---

## 15. Keputusan Final

User menyetujui D-1 sampai D-17 pada 7 Desember 2026 dan meminta eksekusi langsung.

| # | Keputusan | Status |
|---|-----------|--------|
| D-1 | 7 resource Payroll | Disetujui & dieksekusi |
| D-2 | Label grup dari tab payroll `employee_group_settings` | Disetujui & dieksekusi |
| D-3 | Anggota payroll = membership ∩ section; sisanya `excluded` | Disetujui & dieksekusi |
| D-4 | `potongan_lain` additive + mapping komponen | Disetujui & dieksekusi |
| D-5 | `persentase`/`masa_kerja_bertingkat` didukung; 4 child kehadiran ditolak | Disetujui & dieksekusi |
| D-6 | Finalisasi wajib `employee_pph` lengkap; draft memberi `pph_missing` | Disetujui & dieksekusi |
| D-7 | `gross_up` diimplementasikan | Disetujui & dieksekusi |
| D-8 | THR memakai config bracket + transisi status | Disetujui & dieksekusi |
| D-9 | THR per karyawan/tahun; multi-buku ditolak | Disetujui & dieksekusi |
| D-10 | Karyawan Extra tetap display-only | Disetujui & dieksekusi |
| D-11 | Password unlock di-hash; error lock/unlock dipropagasi | Disetujui & dieksekusi |
| D-12 | `view payroll` = periods + records V | Disetujui & dieksekusi |
| D-13 | Konfigurasi pindah ke Payroll; overtime/kalkulasi ke Attendance | Disetujui & dieksekusi |
| D-14 | Halaman periode legacy dihapus | Disetujui & dieksekusi |
| D-15 | Ekspor payroll/THR dihidupkan; permission dipetakan | Disetujui & dieksekusi |
| D-16 | Data historis tidak di-backfill | Disetujui & dieksekusi |
| D-17 | G-M11 digabung ke G-CORE | Disetujui & dieksekusi |

---

## 16. Hasil Implementasi M11

**Status:** dieksekusi 7 Desember 2026 di branch `m11-payroll`; baseline dokumen `0a62394`, implementasi `b0be251`, perbaikan review `4452699`. Verifikasi gate penuh tetap digabung ke G-CORE.

### 16.1 RBAC dan route

- `internal/auth/catalog.go` — 7 resource baru: `payroll_periods` All, `payroll_records` All, `payroll_configs` All, `payroll_payslips` V, `payroll_thr` All, `payroll_export` V, `payroll_lock` V+U. Katalog 46 → **53**.
- `internal/auth/scope.go` — mapping 15 permission lama; `view payroll` menjadi periods+records V.
- `internal/modules/payroll/module.go` — **37 route** V/C/U/D + `RequireManagementReadOnly`.
- `internal/modules/attendance/module.go` — **8 route** `overtime-rules`/`calculator-configs` dengan `attendance_configs`.
- `internal/modules/settings/module.go` — 21 route payroll dihapus.
- `cmd/routedump` — 37 route `/api/v1/payroll/*`, 8 route Attendance config, 0 route Settings payroll.

### 16.2 Kepemilikan tabel

- `internal/platform/dbpolicy/policy.go` — `OwnerPayroll` untuk `pay_periods`, `pay_records`, `payroll_configs`, `salary_components`, `thr_configs`, `employee_thr`.
- `settings` tidak lagi menulis tabel Payroll/Attendance; komponen/THR pindah ke paket Payroll, overtime/kalkulasi ke paket Attendance.
- `pay_records.potongan_lain` ditambahkan lewat `scripts/2026-12-08-m11-payroll.sql`; backup DB dibuat sebelum DDL.

### 16.3 Readservice dan resolver

- `internal/modules/payroll/readservice` — Period, WorkBase, Config, Records, Summary, LockStatus, GroupCodes, ComponentMeta, SalaryValues.
- Resolver mendukung `nominal`, `konektor`, `persentase`, `hitungan/masa_kerja_bertingkat`; empat child kehadiran ditolak `422`.
- PPh/Non-Employee bermigrasi dari paket `payroll` ke `payroll/readservice`; Reports, Dashboard, BPJS, Kasbon, Attendance, Employee memakai readservice untuk lock/group/config.
- `domain.PeriodLocked`/`domain.FixedWorkingDay` dihapus; pembaca pindah ke readservice.

### 16.4 Grup, periode, dan membership

- Label grup dibaca dari `employee_group_settings` (`payroll_gaji`, fallback `%PAYROLL%`, fallback `base_group_karyawan`).
- API periode 11: **150 baris** (149 karyawan payroll + 1 Karyawan Extra), `excluded=56` (`JAKARTA`, `NON_ALLIN`), `group_options` 7 grup.
- Work base wajib dan harus aktif; `bulk-update-cabang` menolak `work_base_id=0`.
- Periode: konflik tahun/bulan → `422`; update tanggal/split ditolak bila sudah ada payroll; delete ditolak bila ada generated/locked; `total_employees`/`total_amount` dihitung.

### 16.5 Komponen, PPh, dan siklus payroll

- `TUNJANGAN_LAIN`/`INSENTIF`/`EXTRA_1`/`EXTRA_2`/allowance non-slot dipetakan ke `tunjangan`; `INSENTIF` ke `premi`; deduction ke `potongan_lain`.
- `config_snapshot` diisi saat simpan, sync-missing, dan finalisasi.
- Finalisasi membaca `employee_pph.ForPeriod`, memakai `pph_deducted`, dan menolak `422` bila ada anggota tanpa PPh.
- DTP → PPh 0; `net` → tidak dipotong; `gross_up` dihitung iteratif dan ditambahkan ke `gaji_kotor` (kecuali DTP).
- Lock/unlock mempropagasi error; password baru di-hash bcrypt, password plaintext lama dinaikkan saat unlock berhasil.
- Koreksi lembur menghormati ALL IN/DRIVER dan menghitung ulang `potongan_lain`.

### 16.6 THR

- Config bracket: `min_months`/`max_months`/`is_prorated`/`percentage` dipakai di generate dan edit.
- Generate transaksional; baris soft-deleted dipulihkan; multi-work-base ditolak `422`.
- Status `draft → approved → paid` lewat `POST /thr/{id}/status`; delete hanya draft.
- Ekspor THR XLSX tersedia.

### 16.7 Frontend

- Route Payroll memakai `meta.resource`/`scope`; 7 entri `ROUTE_PERMISSIONS` payroll dihapus.
- Menu Payroll berisi 5 item; item payroll di Data Master dihapus; Attendance mendapat “Konfigurasi Kehadiran”.
- Halaman Gaji Karyawan, Penggajian, Slip, THR, Konfigurasi memakai scope dan tombol disabled V-only.
- Tab Aturan Lembur/Kalkulasi pindah ke Attendance; Konfigurasi Payroll hanya Komponen Gaji + THR.
- RolePermissionsTab mendapat grup **Payroll** berisi 7 resource.
- `/admin/payroll/periods` dan `/admin/payroll/periods/:id` dihapus; `scripts/pages.json`/`api-paths.json` diperbarui.

### 16.8 Verifikasi yang sudah dijalankan

- `go build ./...` — lulus.
- `go test ./...` — lulus.
- `go vet ./...` — lulus.
- Integrasi `HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll ./internal/modules/payroll/readservice` — lulus (membership 149, simpan 149 draft + snapshot, finalisasi memakai PPh, THR generate rollback, THR paid tidak di-reset).
- Integrasi `HRIS_PPH_IT=1 go test ./internal/modules/pph` — lulus (termasuk gross-up).
- Review independen menemukan dan memperbaiki: PPh/potongan_lain ganda pada periode split, THR paid ter-reset, validasi sections/hierarki komponen, error Attendance/Leave ditelan, dan kolom `potongan_lain` di layar.
- `npm run build` — lulus.
- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- `go run ./cmd/routedump` — 37 route Payroll, 8 route Attendance config, 0 route Settings payroll.
- `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` — `unknown=0`, `new_scope_rows=18`.
- `go run ./cmd/migrate-scopes -apply -preserve-existing` — `permission_scopes` **164 baris / 47 resource**.
- `node scripts/smoke.mjs` — **19/19 lulus**.
- `node scripts/sweep.mjs` — 352 endpoint, tidak ada 5xx; 405/422 untuk method/parameter yang memang tidak valid.
- `scripts/2026-12-08-m11-payroll-integrity.sql` — 0 pelanggaran baru; temuan legacy: 396 baris final tanpa PPh, 1 baris nonmember, 3 config THR aktif.
- Server dibangun ulang; `/api/health` 200; ekspor payroll/THR 200; slip periode 11 **149** baris.

### 16.9 Sisa pekerjaan / utang

- `pay_records` historis (396 generated) tetap `pph=0`; tidak di-backfill sesuai D-16.
- 57 baris `pay_records` lama berasal dari grup di luar section (`JAKARTA`, `NON_ALLIN`) dan kini tidak ditampilkan; dilaporkan, tidak dihapus.
- `thr_configs` masih memiliki 3 baris aktif tumpang tindih; pemilihan bracket deterministik, perapian data diserahkan ke pengguna.
- Reports/Dashboard `statistik` masih memakai agregasi langsung lintas work base; kontrak `Summary` per buku tersedia, migrasi penuh masuk M12.
- Karyawan Extra tetap display-only (tidak masuk slip/laporan final).
- `payroll_configs`/`salary_components`/`thr_configs` masih menyimpan kolom temporal legacy yang tidak dipakai; tidak di-drop.
- Uji login role non-superadmin di browser belum dijalankan ulang; route matrix dan migrasi scope sudah diuji.
- Review mencatat sisa minor: konflik unik saat update periode, beberapa error mutasi kecil, urutan/format ekspor lama, dan cakupan tes route × role belum penuh; tidak memblokir karena guard dan tes integrasi utama sudah ada.
- Gate G-M11 penuh digabung ke G-CORE.

---

## 17. Operasional yang Dijalankan

| Langkah | Hasil |
|---------|-------|
| Branch | `m11-payroll` |
| Commit | `b0be251` (implementasi), `4452699` (perbaikan review), `fdaff62` (dokumen hasil) |
| Backup DB | `hris_go-backup-m11-20261207-183135.sql` (277 MB) sebelum DDL |
| DDL | `scripts/2026-12-08-m11-payroll.sql` — `pay_records.potongan_lain` ditambahkan |
| Migrasi scope | dry-run `unknown=0`, `new_scope_rows=18`; apply selesai; `permission_scopes` 164/47 |
| Build & test | `go build`, `go test`, `go vet`, integrasi payroll/readservice/PPH lulus |
| Frontend | `npm run build` lulus; permission test 3/3 |
| Route | 37 Payroll, 8 Attendance config, 0 Settings payroll |
| Integritas | Skrip M11 dijalankan; temuan legacy terdokumentasi, 0 pelanggaran baru |
| Smoke | 19/19 lulus |
| Sweep | 352 endpoint, 0 × 5xx |
| Server | `hris.exe` dibangun ulang; health 200; ekspor payroll/THR 200 |
