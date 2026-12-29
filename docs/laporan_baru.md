# Catatan Kerja — Modul Laporan Baru

> **Untuk agent (sesi baru):** Jika user bilang "baca `docs/laporan_baru.md`", artinya kita
> sedang mengerjakan **pembuatan ulang modul Laporan** (migrasi laporan lama → modul baru).
> Baca seluruh dokumen ini sebelum melakukan apa pun. Jangan mulai mengerjakan halaman
> sendiri tanpa instruksi user — user memberi instruksi **satu per satu per halaman**.

## Tujuan

Membuat modul Laporan baru (backend + frontend) yang **menggantikan semua laporan lama**.
Laporan lama dibiarkan dulu selama transisi, lalu dihapus per halaman setelah penggantinya
selesai dan diuji.

## Lokasi

| Bagian | Baru | Lama (akan dihapus) |
|---|---|---|
| Backend | `internal/modules/laporan` | `internal/modules/reports` |
| Frontend | `web/src/Pages/Admin/Laporan` | `web/src/Pages/Admin/Reports` |
| Route frontend | `/admin/laporan/...` | `/admin/reports/...` |
| Route API | `/api/v1/laporan/...` (subpath baru) | `/api/v1/reports/...` dan `/api/v1/laporan/...` (kehadiran, payroll, cuti) |
| Menu | Menu **Laporan** baru: submenu **Laporan Absensi**, **Laporan Rekapitulasi** | Menu "Laporan" lama di `web/src/Layouts/Admin/Sidebar.vue` |

## Cara Kerja (alur yang sudah disepakati)

1. Mulai dari **desain frontend laporan bersama** — layout/komponen yang akan dipakai di
   setiap halaman laporan baru (di `web/src/Pages/Admin/Laporan`).
2. Setelah itu user memberi instruksi **satu per satu halaman**: isi laporan, kolom, filter,
   export, dll.
3. Tiap halaman: buat (backend + frontend) → **test** → **hapus laporan lama** yang sudah
   digantikan (route, handler, halaman, menu).
4. Menu "Laporan" lama tetap tampil sampai laporan baru selesai; penggantian/penghapusan
   menu dilakukan di akhir.

## Keputusan yang Sudah Diambil

- Modul baru **menggantikan semua** laporan lama agar penghapusan lama mudah.
- Frontend route baru `/admin/laporan/...` **tidak konflik** dengan lama `/admin/reports/...`.
- Backend: modul lama memakai `/api/v1/reports/...` dan `/api/v1/laporan/...`. Selama modul
  lama masih ter-mount, endpoint modul baru harus memakai **subpath berbeda** (mis.
  `/api/v1/laporan/absensi/...`) agar tidak panic registrasi route chi; atau endpoint lama
  yang sudah digantikan dicabut saat halaman itu dimigrasikan.
- Laporan lama **belum dihapus** sekarang; dihapus per halaman setelah penggantinya diuji.
- User akan menginstruksikan isi tiap halaman secara bertahap.

## Status Progres

> Perbarui bagian ini setiap kali ada halaman/selesai langkah.

- [x] Desain frontend laporan bersama — shell jadi 2026-12-29
  (`web/src/Pages/Admin/Laporan/Layouts/{LaporanShell,LaporanPage,LaporanSettingsModal}.vue`,
  `registry.js`, `composables/useLaporanContext.js`). Spec:
  `docs/superpowers/specs/2026-12-29-laporan-frontend-design.md`. Pratinjau sementara:
  `/admin/laporan/contoh` (`Laporan/Demo/Index.vue`, hapus saat halaman nyata ada).
- [x] Modul backend `internal/modules/laporan` (mulai 2026-12-29): `Mount` di
  `internal/router/router.go` memakai `r.Group` (path `/api/v1/laporan/{options,gaji,gaji/export,configs/{page}}`)
  karena modul lama masih me-mount `/api/v1/laporan` — jangan pakai `Route("/api/v1/laporan")`
  sampai modul lama dihapus. Config section per halaman disimpan di `report_configs`
  (report_type `laporan_gaji`, fallback ke `payroll_configs.gaji_karyawan`).
- [~] Menu Laporan baru — 2026-12-29: menu `Laporan (new)` + submenu `Laporan Absensi`
  ditambahkan di Sidebar; route `/admin/laporan/:group/:page?` (`laporan.group`, izin
  `reports` view), komponen `web/src/Pages/Admin/Laporan/Index.vue`. Halaman pratinjau
  `/admin/laporan/contoh` dihapus. Submenu `Laporan Rekapitulasi` belum dibuat.
  2026-12-29: submenu **Absensi Staff** ditambahkan (group `absensi-staff` di registry,
  route `/admin/laporan/absensi-staff/...`); Export Grup & Pengaturan disembunyikan untuk
  grup ini.
  2026-12-29: submenu **Rincian BPJS** ditambahkan (group single-page `rincian-bpjs` di
  registry, route `/admin/laporan/rincian-bpjs`); rail halaman disembunyikan otomatis
  untuk grup yang hanya punya satu halaman.
- [~] Halaman laporan (diisi sesuai instruksi user satu per satu). Rail Laporan Absensi
  (2026-12-29): Laporan Gaji, Laporan Uang Makan, Laporan Kompensasi, Resume Gaji, Rekap
  Gaji.
  - [x] **Laporan Gaji** (2026-12-29) — pengganti laporan lama Laporan Payroll (tab
    Payroll); komponen `web/src/Pages/Admin/Laporan/Gaji/Index.vue`, endpoint
    `GET /api/v1/laporan/gaji` + `/export` (kolom sama dengan laporan lama, section dari
    pengaturan drawer). Laporan lama belum dihapus. Pengaturan baru (2026-12-29): HR dapat
    memilih section karyawan extra (`extra_section` di config `gaji`; kosong/otomatis =
    section yang memuat grup ALL IN). Perubahan (2026-12-29): kolom INSENTIF ditambahkan di
    tabel UI Laporan Gaji (posisi setelah PR. HADIR, sebelum PBLT — sama dengan export).
    Perbaikan (2026-12-29): kolom HK di export Excel kini selalu ditulis (termasuk 0) agar
    sama dengan tabel UI yang menampilkan `hari_kerja` 0 untuk karyawan tanpa hari kerja
    (mis. karyawan extra), bukan sel kosong.
  - [x] **Laporan Uang Makan** (2026-12-29) — tabel & export mengikuti
    `docs/laporan_um.xlsx` (No, Nama, Group, Jabatan, LEMBUR [UM/2/FULL/1/2 HK/FULL D],
    UANG MAKAN, LEMBUR SABTU, LEMBUR MINGGU, INSENTIF, PBLT, REVISI, TOTAL); sumber data
    `employee_overtime`; komponen `web/src/Pages/Admin/Laporan/UangMakan/Index.vue`,
    endpoint `GET /api/v1/laporan/uang-makan` + `/export`. Filter section di tabel UI
    (pengaturan section halaman `uang-makan`, default 1 section semua grup); dialog export
    memilih section, hasilnya satu sheet berisi baris section terpilih (`?sections=A,B`).
    Laporan lama belum dihapus.
  - [x] **Laporan Kompensasi** (2026-12-29) — tabel & export mengikuti
    `docs/laporan_kompensasi.xlsx`; sumber `employee_compensations` (lewat helper baru
    `employeedata.CompensationReportGroups/Rows` di `compensation_report.go`); checkbox
    kelompok kompensasi (`comp_group`) di halaman — hanya yang dicentang tampil & diekspor;
    TIDAK punya pengaturan section/group global (tidak muncul di drawer Pengaturan);
    komponen `web/src/Pages/Admin/Laporan/Kompensasi/Index.vue`, endpoint
    `GET /api/v1/laporan/kompensasi` + `/export` (`?groups[]=`). Laporan lama belum dihapus.
    Perbaikan (2026-12-29): pencarian kelompok kompensasi disamakan dengan Rekap PPh &
    Kompensasi (`employee_compensations` milik Karyawan Periode work base terkait dengan
    `paid_at` antara tanggal mulai periode s.d. akhir bulan tanggal akhir periode; nama
    kelompok diurutkan alfabetis) — sebelumnya diambil dari kontrak PKWT yang berakhir di
    periode ±7 hari tanpa melihat `paid_at`. Ikut memperbaiki pilihan kelompok di Export
    Grup dan F. KOMPENSASI PERKONTAK pada Resume Gaji karena memakai helper yang sama.
  - [x] **Resume Gaji** (2026-12-29) — mengikuti `docs/resume_gaji.xlsx`; blok section
    dinamis dari pengaturan (`configKey: resume-gaji`, sumber `pay_records` join
    `employee_period_members` untuk `manual_insentif`), blok hardcode D. UANG MAKAN
    (`employee_overtime`, grup dipilih lewat picker "D. UANG MAKAN — Kelompok Karyawan" di
    drawer) dan F. KOMPENSASI PERKONTAK (`employee_compensations`, checkbox kelompok di atas
    tabel). Kolom G sengaja kosong. Endpoint `GET /api/v1/laporan/resume-gaji` + `/export`.
    Catatan: baris ringkasan HL/TAM/TF belum dihitung (yang ada GRAND TOTAL ALL, UM, KOMP).
    Pengaturan baru (2026-12-29): karyawan extra ikut digabung ke kelompok posisi/pekerjaan
    pilihan HR (`extra_position` di config `resume-gaji`, default `UMUM 2`), masuk ke section
    yang memuat grup ALL IN dengan komponen seperti laporan lama.
  - [x] **Rekap Gaji** (2026-12-29) — mengikuti `docs/rekap_gaji.xlsx`; sumber utama
    `pay_records` (+ BPJS employer & uang makan seperti laporan lama Rekap Gaji), satu tabel
    per karyawan urut nama dengan kolom No, Nama, Account No, Status, L/P, GAJI {periode},
    TOTAL GAJI, BPJS TK, BPJS Kesehatan, UM + baris TOTAL. Endpoint
    `GET /api/v1/laporan/rekap-gaji` + `/export`. Pengaturan global (drawer): pilihan
    Group Karyawan ("Rekap Gaji — Kelompok Karyawan", disimpan `groups` di
    `report_configs` report_type `laporan_rekap_gaji`) membatasi daftar karyawan yang masuk;
    sebelum disimpan, semua grup ditampilkan.
  - [x] **Export Grup Laporan Absensi** (2026-12-29) — tombol Export Grup membuka modal
    pilihan dinamis dari `GET /api/v1/laporan/export-group/options` (kelompok kompensasi,
    section uang makan, kelompok kompensasi untuk Resume); `GET /api/v1/laporan/export-group`
    menghasilkan satu workbook: sheet `Gaji Karyawan`, `Uang Makan`, satu sheet per kelompok
    `Kompensasi <nama grup>`, `Resume`, `Rekap Gaji` (seperti `docs/GAJI_KUS (1).xlsx`).
  - Semua halaman Laporan Absensi yang diinstruksikan sudah dikerjakan; laporan lama
    (Laporan Payroll/Resume/Rekap Uang Makan/Lembur & UM/Rekap Gaji/Kompensasi dll) belum
    dihapus — menunggu instruksi.
- [~] Halaman **Absensi Staff** (mulai 2026-12-29) — submenu baru di `Laporan (new)`.
  - [x] **Laporan Absensi Staff** (2026-12-29) — tabel UI & export mengikuti
    `docs/absensi staff.xlsx`: tabel referensi tarif per jabatan (ALL IN, KEPALA SHIFT,
    KABAG, PIMPINAN) + catatan `TOLERANSI MAKSIMAL 10 MENIT`, lalu blok per karyawan staff
    (grup POLA KERJA `POLA-OS` OFFICE STAFF & `POLA-OSP` OFFICE STAFF PRODUKSI) berisi
    NO, NIK (`employees.nip`), Nama, Jabatan (bucket overtime dari
    `employee_overtime.komponen.bucket`, fallback `hitung-lembur-rate-um.bucket_members`),
    Tanggal, Scan Masuk/Pulang + Total Jam (selisih `att_prepares.check_in/check_out`),
    Ket(Um,Dua,Full,1/2 Hk,L) + Nominal (`employee_overtime.um_code`/`nominal`),
    Keterangan (`att_prepares.status` → SAKIT/CUTI/IZIN), dan baris TOTAL nominal.
    Komponen `web/src/Pages/Admin/Laporan/AbsensiStaff/Index.vue`, endpoint
    `GET /api/v1/laporan/absensi-staff` + `/export` (izin `reports` view).
  - [x] **Laporan UM dan Lembur Staff** (2026-12-29) — tabel UI & export mengikuti
    `docs/lembur_staff.xlsx`; sumber `employee_overtime` (periode terpilih, karyawan staff
    sesuai Pengaturan Umum kelompok). Kolom: No, NAMA, JABATAN (bucket), BAGIAN (position
    karyawan saat ini), UM (jumlah), LEMBUR SABTU [DUA, FULL], LEMBUR MINGGU [1/2 HK, L],
    UANG MAKAN, LEMBUR SABTU, LEMBUR MINGGU, REVISI (`employee_period_members.revisi`
    per karyawan/periode/work base, 2026-12-29), TOTAL + baris TOTAL
    (semua kolom angka dijumlah). Pemetaan `um_code` + jenis hari memakai
    `absensiStaffKet`. Komponen `web/src/Pages/Admin/Laporan/LemburStaff/Index.vue`,
    endpoint `GET /api/v1/laporan/lembur-staff` + `/export` (izin `reports` view).
  - [x] **Resume UM Staff** (2026-12-29) — tabel UI & export mengikuti
    `docs/resum_um_staff.xlsx`; sumber `employee_overtime` melalui agregasi hasil
    `buildLemburStaff(f)` per BAGIAN (position karyawan; daftar baris dibuat dinamis dari
    BAGIAN yang ada, bukan 21 label lama di xlsx). Isi: judul perusahaan (`companies.name`),
    judul periode (`RESUME UANG MAKAN & LEMBUR 25 OKTOBER - 24 NOVEMBER 2026`), section
    `A.  ALL IN`, kolom No, BAGIAN, UANG MAKAN, LEMBUR SABTU/TANGGAL MERAH, LEMBUR MINGGU,
    REVISI, TOTAL, baris `TOTAL BULANAN`, lalu total dari UM & Lembur Staff dan selisih
    pengecekan (harus 0). Komponen `web/src/Pages/Admin/Laporan/ResumeUmStaff/Index.vue`,
    endpoint `GET /api/v1/laporan/resume-um-staff` + `/export` (izin `reports` view).
  - [x] **Rekap Absensi Staff** (2026-12-29) — format matrix mengikuti Laporan Kehadiran
    lama: tanggal periode sebagai kolom, tiap tanggal 2 kolom (`St` status + `Jam`
    overtime hari kerja / LM Minggu & libur), kolom Total Jam, Uang Makan, Insentif
    (tampil bila ada), legenda status H/A/L/Off/C/I/S, ringkasan karyawan staff. Data:
    `att_prepares` (status, lm, overtime), `employee_overtime` (nominal → Uang Makan,
    insentif), `sch_holidays`, karyawan staff dari Pengaturan Umum. Komponen
    `web/src/Pages/Admin/Laporan/RekapAbsensiStaff/Index.vue`, endpoint
    `GET /api/v1/laporan/rekap-absensi-staff` + `/export` (izin `reports` view; sheet
    "Rekap Absensi Staff", judul LAPORAN KEHADIRAN / REKAP ABSENSI STAFF / periode, header
    2 baris, baris TOTAL). Catatan: aturan lama yang menyembunyikan kolom Jam untuk section
    JAKARTA tidak diterapkan — semua staff ditampilkan dengan kolom Jam.
    **Perubahan 2026-12-29:** kolom OT/LM harian (Jam per tanggal) disembunyikan di tabel
    UI & export (per tanggal hanya kolom Status; kolom Total Jam tetap ada). Nilai kolom
    Uang Makan / Total UM = total nominal overtime + `employee_period_members.revisi`
    karyawan pada periode & work base terpilih (ikut dijumlah di baris TOTAL).
  - [x] **Export Grup Absensi Staff** (2026-12-29) — tombol Export Grup di grup Absensi
    Staff langsung mengunduh satu workbook berisi 4 sheet: `Laporan Absensi Staff`,
    `UM dan Lembur Staff`, `Resume UM Staff`, `Rekap Absensi Staff` (memakai builder sheet
    yang sama dengan export masing-masing halaman). Endpoint
    `GET /api/v1/laporan/absensi-staff/export-group?work_base_id=&period_id=` (izin
    `reports` view), memakai periode & work base yang sedang dipilih di halaman.
  - [x] **Pengaturan Umum Absensi Staff** (2026-12-29) — tombol Pengaturan pada grup membuka
    drawer "Pengaturan Umum — Absensi Staff"; HR memilih kelompok karyawan
    (`employee_group_masters`, semua label, ditampilkan kode + nama + label) yang dianggap
    staff. Disimpan di `report_configs` report_type `laporan_absensi_staff` (`groups`),
    default `POLA-OS` + `POLA-OSP`; dibaca semua halaman dalam grup lewat
    `absensiStaffGroupCodes()`. Endpoint `GET/PUT /api/v1/laporan/configs/absensi-staff`
    (`groups`, `staff_group_options`, `has_saved_groups`); registry grup punya
    `configKey: 'absensi-staff'`.
- [~] Submenu **Rincian BPJS** (mulai 2026-12-29) — halaman laporan single mengikuti
  Laporan BPJS lama; tabel & export mengikuti `docs/detail_bpjs.xlsx` (kolom No, ID No,
  NAMA, L/P, THN KONTRAK KARYAWAN, MASA KERJA, GAJI POKOK, TUNJ MASA KERJA, TUNJANGAN, KTP,
  NOMOR KPJ BPJS TENAGAKERJA, NOMOR KARTU BPJS KESEHATAN, TOTAL GAJI, BPJS DIBAYAR
  PERUSAHAAN [JHT, JKK, JKM, TOTAL (JKK JKM), PENSIUN, KESEHATAN], BPJS DIBAYAR KARYAWAN
  [BPJS TK, PENSIUN, KESEHATAN], TOTAL BPJS [BPJS TK, BPJS TK PENSIUN, TOTAL BPJS TK,
  BPJS KESEHATAN]). Data dari `employee_bpjs` + `employee_period_members`; filter work base,
  periode, Group Karyawan; konfigurasi BPJS per tanggal akhir periode; section dari
  pengaturan (config `rincian-bpjs`, fallback ke report_configs lama `bpjs`, lalu satu
  section per grup). Komponen `web/src/Pages/Admin/Laporan/RincianBpjs/Index.vue`,
  endpoint `GET /api/v1/laporan/rincian-bpjs` (izin `payroll_reports` view) + `/export`
  (izin `bpjs_export` view). Laporan BPJS lama belum dihapus.
- [~] Submenu **PPh dan Kompensasi** (mulai 2026-12-29) — halaman laporan single mengikuti
  Rekap PPh & Kompensasi lama persis: filter work base, periode, checkbox Group Karyawan;
  tabel PPh per section (No, Nama, NIK, NIK TKU, L/P, Status, Total Gaji, UM, BPJS TK,
  BPJS KS, PPh) + tabel Kompensasi (dengan checkbox Group pembayaran `comp_group`);
  dua tombol export terpisah (Export PPh → `Rekap_PPH.xlsx`, Export Kompensasi →
  `Rekap_Kompensasi.xlsx`; tombol Export bawaan shell disembunyikan lewat flag
  `customExport`). Sumber: `pay_records`, `employee_bpjs`, `employee_overtime`,
  `employee_pph` (modul PPh), `employee_compensations`; section dari pengaturan (config
  `pph-kompensasi`, fallback report_configs lama `rekap-pph-kompensasi`, lalu satu section
  per grup). Komponen `web/src/Pages/Admin/Laporan/PphKompensasi/Index.vue`, endpoint
  `GET /api/v1/laporan/pph-kompensasi`, `/export-pph`, `/export-kompensasi` (izin
  `payroll_reports` view). Laporan lama belum dihapus. Perubahan (2026-12-29): karyawan
  extra (`extra_employees`, hanya work base utama) ditambahkan di bagian paling bawah
  section PPh terakhir (dan baris paling bawah daftar/export PPh) dengan Total Gaji &
  PPh dari `komponen_gaji` (`total_gaji`, `ttl_pph`), UM/BPJS 0; section
  "BELUM DITEMPATKAN" (`__unplaced`) tidak lagi ditampilkan di halaman ini.
  Non karyawan (`non_employees` + `non_employee_incomes` untuk periode & work base
  terpilih) ikut ditambahkan di bawah karyawan extra pada section PPh terakhir: Total Gaji
  dari `gross_income`, `pph_amount` tidak dimasukkan (PPh = 0), UM/BPJS 0.
- [ ] Hapus semua laporan lama + menu lama setelah selesai

## Catatan Teknis Singkat (kondisi repo saat catatan ini dibuat)

- Backend Go chi + GORM/MySQL; modul di-mount di `internal/router/router.go` lewat `Mount(r, d)`.
- Modul lama `internal/modules/reports/module.go` me-mount `/api/v1/reports` dan
  `/api/v1/laporan` (kehadiran, payroll, kirim-all, cuti) dengan `auth.RequireView(...)`.
- Permission yang dipakai laporan lama: `reports`, `report_export`, `payroll_reports`,
  `bpjs_export`, `report_configs`. Perlu diputuskan nanti apakah modul baru memakai resource
  yang sama atau resource baru.
- Frontend Vue 3: route di `web/src/router/index.js`, menu di
  `web/src/Layouts/Admin/Sidebar.vue`; komponen laporan lama di `web/src/Pages/Admin/Reports/`
  dan `web/src/Components/ReportPage/`.
- Halaman lama yang ada: Kehadiran, Lembur & Uang Makan, Payroll, BPJS, Rekap Uang Makan,
  Rekap Gaji, Rekap Kerja, Cuti, Rekap PPh & Kompensasi, Karyawan Titipan.
- Ikuti aturan repo di `CLAUDE.md` (build `web/dist` setelah ubah frontend, dll).
