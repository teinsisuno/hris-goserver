# Inventaris Baseline — Perbaikan Modul Cuti

**Tanggal:** 12 Desember 2026
**Status:** inventaris baseline — **belum ada perubahan kode/data**.
**Dasar utama:** `data-sample/modul_cuti.md` (target penuh), `data-sample/REKAP CUTI 2026-2027 .xlsx` (contoh keluaran laporan), implementasi `internal/modules/leave`, halaman `web/src/Pages/Admin/Leave` dan `web/src/Pages/Supervisor/Leave`, serta salinan DB lokal `hris_go` (baca-saja).
**Konteks:** perbaikan ini menggantikan pola perbaikan sebelumnya yang tidak memakai spec. Spec adalah target penuh; hasil akhir harus mengikuti `modul_cuti.md`, tetap dalam lingkup **work base**, dan tidak mengulang kerusakan data.

---

## 1. Ringkasan

Modul cuti sudah ada, sudah melewati M6 (RBAC V/C/U/D, kepemilikan tabel, ledger, periode, approval, kalender, tes dasar). Namun model data dan UI masih memakai model lama **empat kategori** (`leave`, `permit`, `sick`, `special`), bukan model spec **dua kategori** (`leave`, `permit`). Beberapa perilaku spec juga belum ada atau bertentangan dengan implementasi sekarang:

| Area spec | Kondisi sekarang | Status |
|---|---|---|
| §1 Master data 12 jenis, 2 kategori | 12 jenis aktif ada, tetapi kategori masih 4; `CTM` masih `decrement`; `IMT`/`IPA` masih `unpaid`; beberapa `max_days` berbeda | 🟡 sebagian |
| §2 Generate CT saja, 12 hari, masa kerja 1 tahun | Preview/generate memakai **kebijakan apa pun**; UI menampilkan semua kebijakan | 🟡 sebagian |
| §3 Tab Cuti & Izin, ajukan per kategori | Tab yang ada adalah **tab work base**; modal menampilkan semua jenis sekaligus | ❌ belum |
| §3 Lampiran hanya `SKT`, jpg/png, boleh menyusul | Lampiran tampil untuk semua jenis, menerima PDF + multi-file; `SKT` wajib lampiran saat approve | 🟡 sebagian |
| §4 Pembatalan + alasan + riwayat + saldo kembali | Pembatalan langsung, **tanpa alasan**, tanpa daftar riwayat cancelled; saldo kembali sudah ada | 🟡 sebagian |
| §5 Saldo hanya `decrement`, Kalibrasi, hapus Normalisasi | Saldo sudah hanya `decrement`; Kalibrasi ada; **Normalisasi masih ada** di route/UI | 🟡 sebagian |
| §6 Rekap = laporan + ekspor Excel seperti contoh | Halaman Rekap sekarang adalah **halaman tutup periode**, bukan laporan | ❌ belum |
| §7 Kalender bulanan/mingguan, beda status & kategori | Kalender bulanan ada; warna hanya dari jenis cuti; belum ada tampilan mingguan | 🟡 sebagian |

**Angka baseline (DB `hris_go`, 12 Desember 2026):**

| Ukuran | Nilai |
|---|---:|
| `leave_types` (semua baris) | 14 |
| `leave_types` aktif | 12 |
| `leave_policies` (semua baris) | 4 (1 baris `CTM` masih hidup, 1 `ITM` sudah dihapus) |
| `leave_periods` | 2 (1 closed, 1 active) |
| `leave_requests` | 1.607 |
| `leave_request_days` | 1.606 |
| `employee_leaves` | 1.774 |
| `leave_documents` | 0 |
| Karyawan dengan gender | 244 (106 `P`, 138 `L`); 0 tanpa gender |
| Route backend cuti | 49 |

Tes modul saat baseline: `go test ./internal/modules/leave/` **lulus**.

---

## 2. Metode dan Batasan

- Kode dibaca langsung di `internal/modules/leave/**`, `internal/modules/{schedule,attendance,reports,payroll,dashboard}/**`, dan halaman Vue cuti.
- Data DB diperiksa **read-only** lewat program sementara `tmpx/dbquery` (SELECT saja): jenis cuti, kebijakan, periode, jumlah baris, sebaran status, dan sebaran ledger.
- Contoh Excel dibaca dengan `openpyxl` (`data_only=True` dan `data_only=False`) untuk melihat judul, header, formula, kolom, dan lembar.
- Tidak ada `ALTER`, `UPDATE`, `DELETE`, atau penulisan ke DB pada tahap inventaris.
- Kesimpulan tentang perilaku UI adalah hasil pembacaan kode, bukan uji browser menyeluruh.

---

## 3. Konformitas per Bagian Spec

### §1 — Master Data

Spec menetapkan 12 jenis dengan kode: `CHJ`, `CTH`, `CTI`, `CTK`, `CMD`, `CTM`, `CTN`, `CT`, `SKT`, `IMT`, `IPA`, `ITM`; kategori hanya `leave` dan `permit`; saldo `none`/`increment`/`decrement`; paid/unpaid; `CTH` dan `CTM` hanya perempuan.

Temuan:

- Ke-12 kode sudah ada, ditambah dua baris lama: `CB` (sudah dihapus) dan `IZN` (sudah nonaktif). Keduanya tidak perlu tampil.
- `SKT` sekarang berkategori `sick`, bukan `leave`; lima jenis lain berkategori `special`.
- `CTM` sekarang `decrement` dengan kebijakan 90 hari; spec menetapkan `none - 0`.
- `IMT` dan `IPA` sekarang `is_paid = 0`; spec menetapkan `paid`.
- `SKT` sekarang bernama “Sakit”; spec “Cuti Sakit”.
- `CMD` dan `CHJ` sekarang `max_days = 3`; spec menyebut 2 hari untuk kasus standar (CMD 2/1 hari, CHJ 1–2 hari).
- `CTM` sekarang `max_days = 90`; spec menyebut 3 bulan pertama + perpanjangan hingga total 6 bulan.
- `CTH` dan `CTM` sudah `applicable_gender = female`; `CTK` juga `female` (spec menyebut kasus suami mendampingi istri keguguran 2 hari, sehingga ada ambiguitas — lihat §12).
- Validasi backend masih menerima `category` `sick` dan `special` (`handlers_settings.go:155`), dan dropdown Settings masih menampilkan empat kategori.

### §2 — Generate Cuti Tahunan

- Endpoint `POST /api/v1/leave/generate-quota` menerima `leave_policy_id` apa pun; tidak ada batas bahwa kebijakan harus milik `CT`.
- UI `Generate.vue` memuat semua kebijakan (`/api/v1/leave/policies`) dan menampilkannya di pemilih.
- Preview sudah memfilter masa kerja minimal sesuai kebijakan (kebijakan `CT` memakai `min_service_months = 12`), tetapi karena kebijakan lain dapat dipilih, aturan “hanya CT, 12 hari, 1 tahun” tidak dijamin.
- Periode aktif `2026-03-19` s/d `2027-03-08` sudah `is_generated = 1`; `is_carry_forward = 0`.
- Penutupan periode dan expiry/carry forward sudah ada di halaman Rekap dan Generate.

### §3 — Pengajuan Cuti & Izin

- Halaman `Admin/Leave/Requests.vue` memakai **PageTabs work base** di atas. Tidak ada tab kategori `Cuti & Sakit` / `Izin`.
- Modal pengajuan menampilkan semua jenis dalam empat grup (`Cuti`, `Khusus`, `Izin`, `Sakit`) dan tombol “Ajukan Cuti” untuk semua.
- Endpoint daftar pengajuan belum menerima filter `category`; stats juga global.
- Lampiran:
  - input file tampil untuk semua jenis;
  - `accept=".pdf,.jpg,.jpeg,.png"`, `multiple`;
  - `has_attachment` dikirim dari klien hanya sebagai penanda;
  - `storeDocument` menerima semua ekstensi yang diatur setting (`pdf,jpg,jpeg,png` default) tanpa memeriksa jenis cuti;
  - aturan approve `AssertAllowed(..., enforceAttachment=true)` mewajibkan lampiran untuk jenis dengan `requires_attachment` (`SKT` = 1). Spec: lampiran **hanya SKT**, **boleh menyusul** (tidak wajib saat approve).
- Backend sudah punya validasi gender (`rules.go:119`), tetapi frontend belum menyaring pilihan jenis berdasarkan gender karyawan yang dipilih. Daftar karyawan dari `/api/v1/employees` juga belum memuat `gender` di list resource.
- “Ajukan Cuti” dan “Approve & Print” hanya tersedia bagi pemegang permission (`canCreate`/`canUpdate`), sesuai keputusan tidak ada self-service.

### §4 — Pembatalan Cuti

- `Cancel` menerima status `pending` atau `approved`, mengubah status menjadi `cancelled`, mengembalikan saldo untuk `decrement`, dan membersihkan roster.
- Halaman `Cancellations.vue` hanya menampilkan pengajuan yang bisa dibatalkan (`pending,approved`); tidak ada tab/daftar riwayat `cancelled`.
- Tidak ada input **alasan pembatalan** di UI, dan `leave_requests` tidak punya kolom `cancel_reason`. Yang ada hanya `cancelled_by` dan `cancelled_at`.
- Alur spec menyebut “karyawan mengirim permohonan batal → HR menyetujui”. Aplikasi sekarang tidak memiliki self-service; pembatalan dilakukan langsung oleh pengguna berwenang.

### §5 — Saldo Cuti

- `computeBalances` sudah hanya memakai jenis `balance_type = 'decrement'`; ini sesuai spec (praktis hanya `CT`).
- `CalibrateBalances` sudah:
  - hanya `CT`;
  - menghapus usage/adjustment lama untuk `CT` pada periode itu;
  - membuat entri `initial` sebesar entitlement;
  - memposting ulang seluruh pengajuan `approved` secara kronologis;
  - menulis ulang `leave_requests.sisa_cuti`.
- **Normalisasi Periode masih ada**: route `POST /api/v1/leave/normalize-period`, handler `normalizePeriod`, service `NormalizePeriods`, dan tombol di `Balances.vue`. Spec menyatakan fitur ini **dihapus sepenuhnya**.
- `storeAdjustment` (`handlers_balances.go:296`) menolak jenis non-decrement; ini selaras.
- Saldo untuk jenis `increment` belum dihitung/ditampilkan karena `balanceScope` hanya `decrement`.

### §6 — Rekap Cuti (laporan)

- Halaman `Admin/Leave/Recap.vue` sekarang adalah **halaman tutup periode**: info periode, peringatan carry forward, tombol “Akhiri & Tutup Periode”, dan preview saldo.
- Belum ada halaman laporan dengan filter tanggal/periode/departemen/nama/kategori, matriks per karyawan, pemisahan paid/unpaid, dan ekspor Excel.
- Modul Reports sudah punya `Laporan Cuti` (`/admin/reports/cuti`) dengan tab rekap/saldo/tren dan ekspor Excel, tetapi bentuknya agregat (per departemen/jenis/karyawan), bukan matriks bulanan seperti contoh `REKAP CUTI`.
- Route `/api/v1/leave/export/requests` dan `/export/balances` sudah ada; belum ada route ekspor laporan rekap cuti dari modul leave.

### §7 — Kalender Cuti

- Kalender bulanan sudah ada; backend memakai `schedule.NewService(...).WeekendDays(year)` dan hari libur dari `sch_holidays`, jadi Sabtu tidak lagi hardcode akhir pekan.
- Data tiap orang sudah membawa `status` (`pending`/`approved`), `leave_type_code`, `leave_type_name`, dan `color` (dari `leave_types.color_hex`).
- UI hanya menampilkan titik warna jenis cuti; belum membedakan `pending` vs `approved` secara visual dan belum membedakan kategori `leave` vs `permit` selain dari warna jenis.
- Belum ada tampilan mingguan; navigasi masih per bulan.
- Mode `team`/`company` sudah ada dan memakai work base untuk mode tim.

---

## 4. Data Master Saat Ini (`leave_types`)

| ID | Kode | Nama | Kategori | Saldo | Paid | Gender | Dasar Hari | Aktif | Max hari | Catatan terhadap spec |
|---:|---|---|---|---|---|---|---|---|---|---:|---|
| 1 | `CT` | Cuti Tahunan | leave | decrement | ya | all | working | ya | 12 | sesuai |
| 2 | `CTN` | Cuti Menikah | special | none | ya | all | calendar | ya | 3 | kategori → leave; max 3 sesuai |
| 3 | `CMD` | Cuti Keluarga Meninggal | special | none | ya | all | calendar | ya | 3 | kategori → leave; spec 2/1 hari |
| 4 | `CHJ` | Cuti Hajatan | special | none | ya | all | calendar | ya | 3 | kategori → leave; spec 1–2 hari |
| 5 | `CTM` | Cuti Melahirkan | special | **decrement** | ya | female | calendar | ya | **90** | kategori → leave; saldo → none; max → 180 |
| 6 | `CTK` | Cuti Keguguran | special | none | ya | female | calendar | ya | 45 | kategori → leave; gender ambigu (lihat §12) |
| 7 | `SKT` | **Sakit** | **sick** | increment | ya | all | calendar | ya | null | kategori → leave; nama → “Cuti Sakit” |
| 8 | `CTH` | Cuti Hamil | special | none | ya | female | calendar | ya | 2 | kategori → leave; max tidak ditetapkan spec |
| 9 | `CTI` | Cuti Ibadah | special | none | ya | all | calendar | ya | 7 | kategori → leave; max tidak ditetapkan spec |
| 10 | `ITM` | Izin Tidak Masuk | permit | none | **tidak** | all | working | ya | 3 | sesuai (unpaid); max tidak ditetapkan spec |
| 11 | `IMT` | Izin Masuk Terlambat | permit | none | **tidak** | all | working | ya | null | spec paid |
| 12 | `IPA` | Izin Pulang Awal | permit | none | **tidak** | all | working | ya | null | spec paid |
| 13 | `CB` | Cuti Bersama | leave | none | ya | all | working | tidak | null | baris lama dihapus; tidak dipakai |
| 14 | `IZN` | Izin | permit | none | tidak | all | working | tidak | null | baris lama nonaktif; sudah digabung ke `ITM` |

Catatan: kolom `category` di DB adalah `ENUM('leave','permit','sick','special')`. Menyederhanakan nilai data tidak memerlukan `ALTER`; membatasi enum di level DB memerlukan `ALTER`.

### 4.1 Kebijakan (`leave_policies`)

| ID | Jenis | Nama | Entitlement | Accrual | Carry | Min service | Aktif | Catatan |
|---:|---|---|---:|---|---|---:|---|---|
| 1 | `CT` | Kebijakan Cuti Tahunan Standar | 12 | annual_full | all | 12 | ya | sesuai spec |
| 2 | `SKT` | Kebijakan Cuti Sakit | 0 | annual_full | none | 0 | ya | tidak menambah kuota; relevan untuk `increment` |
| 3 | `ITM` | Kebijakan Izin Pribadi | 3 | annual_full | none | 0 | **tidak** (deleted) | sudah dihapus |
| 4 | `CTM` | Kebijakan Cuti Melahirkan | 90 | annual_full | none | 0 | ya | harus di-retire karena `CTM` menjadi `none` |

### 4.2 Periode (`leave_periods`)

| ID | Nama | Mulai | Selesai | Status | Carry | Generated |
|---:|---|---|---|---|---|---|
| 3 | Periode 2025-2026 (Pasca Lebaran) | 2025-04-10 | 2026-03-18 | closed | tidak | ya |
| 4 | Periode 2026-2027 (Pasca Lebaran) | 2026-03-19 | 2027-03-08 | active | tidak | ya |

---

## 5. Data Transaksi Saat Ini

### 5.1 Pengajuan per jenis dan status

| Kode | Kategori | Saldo | Status | Jumlah | Total hari |
|---|---|---|---|---:|---:|
| CHJ | special | none | approved | 4 | 4 |
| CMD | special | none | approved | 19 | 19 |
| CT | leave | decrement | approved | 647 | 646 |
| CT | leave | decrement | cancelled | 1 | 1 |
| CTH | special | none | approved | 2 | 2 |
| CTM | special | **decrement** | approved | 8 | 8 |
| CTN | special | none | approved | 18 | 18 |
| ITM | permit | none | approved | 349 | 348 |
| SKT | **sick** | increment | approved | 559 | 558 |

Tidak ada pengajuan `pending`, `rejected`, atau `deleted` pada data baseline. Tiga baris memiliki `days_requested <= 0`.

### 5.2 Ledger (`employee_leaves`)

| Kode | Kategori | Saldo | Tipe transaksi | Jumlah | Total amount |
|---|---|---|---|---:|---:|
| CT | leave | decrement | accrual | 187 | +2.244 |
| CT | leave | decrement | usage | 647 | −647 |
| CT | leave | decrement | adjustment | 1 | +1 |
| CHJ | special | none | usage | 4 | −4 |
| CMD | special | none | usage | 19 | −19 |
| CTH | special | none | usage | 2 | −2 |
| CTM | special | decrement | usage | 8 | −8 |
| CTN | special | none | usage | 18 | −18 |
| ITM | permit | none | usage | 346 | −346 |
| SKT | sick | increment | usage | 542 | −542 |

**Temuan penting:**

- Ada **939 baris `usage`** untuk jenis `none`/`increment`. Baris ini adalah sisa perilaku lama; `balanceScope` M6 sudah mengabaikannya untuk saldo, tetapi ledger tetap menampilkannya dan angkanya negatif.
- Untuk `SKT` (`increment`), spec menghendaki saldo **mulai 0 dan bertambah** setiap pengajuan disetujui. Data lama justru berisi 542 baris `usage` negatif. Perlu normalisasi/backfill agar sesuai.
- `CTM` masih `decrement` dan punya 8 baris usage; setelah menjadi `none`, baris ini harus diperlakukan sebagai histori non-saldo atau dibersihkan.
- `leave_documents` masih 0; belum ada data lampiran yang perlu dimigrasikan.
- Tidak ada pengajuan dengan `leave_period_id` kosong dan tidak ada pengajuan yang rentangnya keluar periode.

### 5.3 Pemakaian periode aktif (ID 4)

| Kode | Jumlah pengajuan |
|---|---:|
| `ITM` | 309 |
| `CT` | 598 |
| `SKT` | 391 |
| `CTN` | 18 |
| `CTH` | 2 |
| `CMD` | 17 |
| `CTM` | 6 |
| `CHJ` | 4 |

---

## 6. Route Backend dan Gap

Mount: `internal/modules/leave/module.go`, base `/api/v1/leave`, 49 route. Ringkasan yang relevan dengan spec:

| Kebutuhan spec | Route sekarang | Gap |
|---|---|---|
| Daftar pengajuan per kategori | `GET /requests` | belum menerima `category` |
| Lampiran hanya SKT | `POST /requests/{id}/documents` | belum memeriksa jenis cuti/ekstensi khusus |
| Pembatalan + alasan | `POST /requests/{id}/cancel`, `POST /requests/bulk-cancel` | tidak menerima/menyimpan alasan |
| Riwayat pembatalan | `GET /requests?status=cancelled` | data bisa diambil, tetapi UI/route rekap pembatalan belum ada |
| Saldo decrement | `GET /balances` | sudah hanya decrement |
| Kalibrasi | `POST /calibrate` | ada |
| Normalisasi dihapus | `POST /normalize-period` | **harus dihapus** |
| Generate CT saja | `POST /generate-quota` | belum membatasi kebijakan ke CT |
| Rekap laporan + Excel | belum ada | perlu route baru, mis. `GET /reports/recap` dan `GET /reports/recap/export` |
| Kalender mingguan | `GET /calendar` | bisa dipakai ulang; UI belum menyediakan mode minggu |

Route `carry-forward/run` dan `carry-forward/expire` tetap dipertahankan; tidak bertentangan dengan spec dan sudah dipakai halaman Generate.

---

## 7. Halaman Frontend dan Gap

### 7.1 Admin (`web/src/Pages/Admin/Leave`)

| Halaman | Kondisi sekarang | Gap terhadap spec |
|---|---|---|
| `Generate.vue` | Manajemen periode + preview/generate semua kebijakan; memakai selector work base | Batasi generate ke `CT`; tampilkan hanya kebijakan `CT`; pastikan saldo periode sebelumnya di-reset lewat tutup periode |
| `Requests.vue` | Tab work base; filter status/search; modal semua jenis; lampiran semua jenis | Tambah tab kategori; filter jenis per kategori; tombol “Ajukan Cuti/Izin”; filter jenis perempuan; lampiran hanya `SKT` jpg/png dan opsional |
| `Cancellations.vue` | Daftar `pending,approved`; tombol batal; ekspor; tanpa alasan/riwayat | Tambah modal alasan wajib; tambah tab riwayat `cancelled` dengan alasan; pertahankan pengembalian saldo |
| `Balances.vue` | Daftar saldo decrement; tombol Kalibrasi; tombol Normalisasi | Hapus Normalisasi dan kode terkait; pertahankan Kalibrasi; pastikan hanya `CT` yang tampil |
| `Recap.vue` | Halaman tutup periode; preview saldo | Ganti menjadi halaman laporan (filter + matriks + ekspor) dan pertahankan tutup periode sebagai tab/aksi terpisah |
| `Calendar.vue` | Kalender bulanan; titik warna jenis cuti; mode tim/perusahaan | Tambah tampilan mingguan; bedakan `pending`/`approved`; bedakan kategori `leave`/`permit`; pertahankan hari kerja dari Schedule |
| `Settings.vue` | CRUD jenis/kebijakan/periode; form jenis sudah punya `day_count_basis`, `applicable_gender`, `is_paid`, `max_days` | Sederhanakan kategori menjadi `leave`/`permit`; sesuaikan opsi jenis; jangan tampilkan jenis lama nonaktif |
| `Ledger.vue` | Riwayat mutasi + koreksi saldo | Tidak ada di spec; usulan tetap dipertahankan sebagai alat audit (keputusan §12) |

### 7.2 Supervisor (`web/src/Pages/Supervisor/Leave`)

- Halaman Supervisor memakai backend yang sama, tetapi **tidak memakai tab/filter work base**; daftar karyawan pengajuan memakai `all_work_bases=1`.
- Form `Master/LeaveSettings/Index.vue` belum punya `day_count_basis`, `applicable_gender`, dan `is_paid` lengkap seperti Admin.
- Halaman Supervisor belum memiliki Kalender Cuti dan Ledger.
- Jika “semua halaman dalam work base” juga berlaku untuk Supervisor, perlu paket kerja paritas tersendiri. Jika fokus perbaikan hanya Admin, Supervisor cukup mengikuti perubahan backend (kategori, lampiran, pembatalan) tanpa penambahan tab work base.

---

## 8. Dependensi Lintas Modul

| Modul | Lokasi | Ketergantungan | Dampak perubahan kategori |
|---|---|---|---|
| Schedule | `internal/modules/schedule/service.go:468`, `roster_write.go:567` | `leave`, `sick`, `special` dianggap cuti; `permit` dianggap izin | Setelah konsolidasi, cukup `leave`/`permit`; kondisi lama tetap aman bila dibiarkan, tetapi perlu disederhanakan |
| Attendance | `internal/modules/attendance/recap.go:284` | Menghitung `cuti`, `izin`, `sakit` dari `category` | `sakit` tidak lagi menjadi kategori; hitung sakit dari kode `SKT` |
| Leave dokumen | `internal/modules/leave/requests.go:656` | Prefix nomor dokumen: `sick` → `SPIS` | Ganti deteksi menjadi kode `SKT`, bukan kategori |
| Employees | `internal/modules/employees/employees.go:333` | List karyawan tidak memuat `gender` | Perlu tambah `gender` di list resource untuk filter jenis perempuan |
| Reports | `internal/modules/reports/handlers_leave.go` | Laporan cuti agregat | Tidak wajib diubah; halaman Rekap baru berada di modul leave |
| Payroll | `internal/modules/payroll/gaji.go`, `payslip.go` | Memakai `is_paid` dan saldo CT | Perubahan `IMT`/`IPA` menjadi paid memengaruhi hitungan cuti tidak dibayar |
| Dashboard | `internal/modules/dashboard/module.go` | Memakai kode `ITM` | Tidak terpengaruh |

---

## 9. Analisis Contoh Excel `REKAP CUTI 2026-2027 .xlsx`

### 9.1 Daftar lembar

| Lembar | Isi | Bisa dibuat dari data sekarang? |
|---|---|---|
| `REKAP CUTI` | Matriks cuti tahunan per karyawan, per bulan, + kolom PP | Ya, dari `leave_requests`, `leave_request_days`, `employee_leaves`, data karyawan |
| `Sheet1` | Rekap pemakaian per bulan (tidak lengkap) | Tidak prioritas |
| `REKAP CUTI TAHUNAN&TIDAK MASUK` | Daftar transaksi cuti/izin/sakit: No, NIK, Nama, Divisi, Tgl Pengajuan, Tanggal Cuti, Tanggal Masuk, Σ Hari, Remark, Sisa, Jam Pengajuan | Ya, dari `leave_requests` + `leave_types` + data karyawan |
| `FORM` | Formulir | Tidak terkait laporan |
| `REKAP IBU HAMIL` | Data PIN ibu hamil | **Tidak ada di skema saat ini** |
| `REKAP SURAT DOKTER` | Riwayat sakit + keterangan | Sebagian ya (`SKT`), tetapi tidak ada kolom keterangan sakit terstruktur |
| `IZIN KELUAR` | Form surat izin keluar | Tidak terkait data cuti |
| `MEMO` | Memo | Tidak terkait |
| `REKAP KEMATIAN-MENIKAH-HAJATAN` | Riwayat cuti khusus | Ya, dari `CTN`/`CMD`/`CHJ` |
| `boyolali` | Data lain | Tidak terkait |

### 9.2 Struktur `REKAP CUTI`

- Baris 1–3: nama perusahaan, judul “REKAPAN CUTI 2026 BERLAKU SAMPAI LEBARAN 2027”, dan label unit (“PRINTING”).
- Baris 5–7: header dua tingkat:
  - `No`, `ID`, `Nama`, `Divisi`, `Tgl masuk`, `Masa kerja`, `Hak Cuti`, `Sisa Cuti`;
  - `Rekap Penggunaan Cuti Tahunan (12)` dengan 13 kolom bulan: Maret, April, Mei, Juni, Juli, Agustus, September, Oktober, November, Desember, Januari, Februari, Maret;
  - `PERATURAN PERUSAHAAN (PP)` dengan kolom: Menikah (3), Meninggal kandung (2), Meninggal serumah (1), Hajatan (2), Istri Melahirkan (2).
- Baris data: satu baris per karyawan; angka pada kolom bulan = jumlah hari cuti tahunan yang dipakai pada bulan itu.
- Formula contoh:
  - `Masa kerja` = `DATEDIF(tgl_masuk, tgl_cutoff, "M")`;
  - `Hak Cuti` = 12 jika masa kerja ≥ 12 bulan, selain itu 0;
  - `Sisa Cuti` = `Hak Cuti - SUM(kolom bulan)`.
- Workbook dikelompokkan per bagian/departemen dengan baris judul seperti `ALL IN`, `PRODUKSI PRINT`; kolom tanggal cutoff ada di sel E4.

### 9.3 Struktur `REKAP CUTI TAHUNAN&TIDAK MASUK`

Kolom: `No`, `NIK`, `Nama`, `Divisi`, `Tgl Pengajuan`, `Tanggal CUTI/TIDAK MASUK`, `Tanggal Masuk`, `Σ Hari`, `REMARK`, `SISA`, `JAM PENGAJUAN`. Ini cocok dipetakan ke daftar transaksi cuti/izin/sakit per periode.

### 9.4 Implikasi untuk implementasi

- Laporan baru sebaiknya menghasilkan **minimal dua lembar**: `REKAP CUTI` (matriks) dan `REKAP CUTI TAHUNAN&TIDAK MASUK` (detail).
- Lembar `REKAP IBU HAMIL` tidak dapat dibuat tanpa data PIN; perlu keputusan apakah akan ditambahkan atau dilewati.
- Lembar `REKAP SURAT DOKTER` dan `REKAP KEMATIAN-MENIKAH-HAJATAN` secara data bisa dibuat, tetapi bukan bagian eksplisit §6; bisa menjadi lembar opsional.
- Kolom bulan harus dihitung dari rentang periode cuti yang dipilih, bukan hardcode Maret–Maret.
- `Rekap Cuti` harus tetap memisahkan paid/unpaid di tabel halaman dan/atau lembar tambahan.

---

## 10. Kandidat Pembersihan Data

| Data | Jumlah | Usulan | Sifat |
|---|---:|---|---|
| `usage` untuk jenis `none` (CHJ, CMD, CTH, CTN, ITM, IMT, IPA) | 389 baris (di luar CTM) | Soft-delete atau biarkan sebagai histori non-saldo; jangan dihitung | Perlu keputusan |
| `usage` untuk `SKT` (`increment`) | 542 baris, amount negatif | Normalisasi menjadi entri positif/akumulasi, lalu hitung ulang `amount_after` | Perlu keputusan |
| `usage` untuk `CTM` setelah menjadi `none` | 8 baris | Soft-delete atau biarkan sebagai histori | Perlu keputusan |
| Pengajuan `days_requested <= 0` | 3 baris | Periksa dan koreksi/hapus sesuai audit | Perlu keputusan |
| Baris `leave_types` `CB` dan `IZN` | 2 baris, sudah deleted/nonaktif | Biarkan; jangan tampilkan | Tidak perlu |
| Kebijakan `CTM` | 1 baris hidup | Nonaktifkan/soft-delete setelah `CTM` menjadi `none` | Perlu eksekusi |
| Dokumen lampiran lama | 0 | Tidak ada | — |

---

## 11. Risiko dan Pertanyaan Terbuka

1. **Spec ditulis dari sudut pandang self-service karyawan**, sedangkan aplikasi ini sengaja memakai input oleh HR (`manage leave`) dan self-service sudah ditutup pada P-01. Apakah alur “karyawan mengajukan pembatalan lalu HR menyetujui” harus benar-benar dibuat, atau cukup pembatalan satu langkah oleh HR dengan alasan wajib + riwayat?
2. **Gender `CTM`/`CTK`**: spec menyebut `CTH` dan `CTM` hanya perempuan, tetapi deskripsi `CTM`/`CTK` juga menyebut hak suami 2 hari. Apakah `CTM` tetap `female`, atau dibuat `all` agar suami bisa memakai 2 hari? Bagaimana dengan `CTK`?
3. **Cakupan lembar Excel**: apakah cukup dua lembar utama (`REKAP CUTI` + detail), atau harus meniru seluruh workbook termasuk `REKAP IBU HAMIL` yang datanya belum ada?
4. **Supervisor**: apakah halaman Supervisor juga harus mendapat tab/filter work base dan halaman Kalender/Ledger, atau perbaikan ini fokus Admin dan Supervisor hanya mengikuti backend?
5. **Ledger dan Normalisasi**: spec tidak mencantumkan halaman Ledger. Apakah Ledger tetap dipertahankan sebagai alat audit? Normalisasi pasti dihapus sesuai spec.
6. **Enum kategori**: cukup normalkan data dan validasi aplikasi ke `leave`/`permit`, atau ubah `ENUM` DB menjadi dua nilai juga?
7. **Batas hari**: perlu konfirmasi `max_days` final untuk `CTM` (180?), `CMD` (2?), `CHJ` (2?), serta `CTH`/`CTI`/`ITM`/`IMT`/`IPA` (null?).

---

## 12. Verifikasi Baseline yang Sudah Dijalankan

| Pemeriksaan | Hasil |
|---|---|
| `go test ./internal/modules/leave/` | lulus |
| Baca 49 route cuti dari `module.go` | selesai |
| Query read-only `leave_types`, `leave_policies`, `leave_periods` | selesai |
| Query read-only jumlah pengajuan, hari, ledger, dokumen | selesai |
| Baca struktur dan formula contoh Excel | selesai |
| Pemetaan halaman Admin/Supervisor terhadap spec | selesai |

Belum dijalankan: uji browser, uji end-to-end approve/cancel, dan uji ekspor pada data nyata. Semua itu masuk rencana verifikasi setelah implementasi.
