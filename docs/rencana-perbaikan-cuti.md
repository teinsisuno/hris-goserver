# Rencana Teknis — Perbaikan Modul Cuti sesuai `modul_cuti.md`

**Tanggal:** 12 Desember 2026
**Status:** rencana disetujui 12 Desember 2026; implementasi inti selesai. **Migrasi data sudah di-apply** ke `hris_go` pada 12 Desember 2026 13:53 (backup otomatis `*_bak_20261212_135339`).
**Dasar:** `data-sample/modul_cuti.md` (target penuh), `data-sample/REKAP CUTI 2026-2027 .xlsx` (contoh keluaran), `docs/inventaris-perbaikan-cuti.md`, kode `internal/modules/leave/**`, halaman `web/src/Pages/Admin/Leave/**`, dan data read-only `hris_go` per 12 Desember 2026.
**Prinsip kerja:** spec adalah target penuh; setiap halaman operasional tetap dalam lingkup **work base**; perubahan data dilakukan lewat migrasi yang bisa di-dry-run dan di-backup; tidak ada perubahan destruktif tanpa persetujuan.

---

## 0. Ringkasan Keputusan (usulan)

1. **Dua kategori saja:** `leave` (semua cuti, termasuk sakit) dan `permit` (izin). `sick` dan `special` dihapus dari data aktif dan dari validasi aplikasi; nilai enum lama di DB dibiarkan untuk kompatibilitas kecuali disetujui untuk di-`ALTER`.
2. **Master data 12 jenis** dinormalkan sesuai spec: `CTM` menjadi `none`, `IMT`/`IPA` menjadi paid, `SKT` menjadi `Cuti Sakit` berkategori `leave`, dan batas hari disesuaikan.
3. **`increment` benar-benar diimplementasikan:** approve `SKT` menambah catatan akumulasi positif; cancel menguranginya. Data historis `SKT` yang negatif dinormalisasi.
4. **Generate hanya untuk `CT`:** server menolak kebijakan non-`CT`, UI hanya menampilkan kebijakan `CT`; kuota 12 hari dan masa kerja 12 bulan divalidasi.
5. **Pengajuan punya tab kategori:** “Cuti & Sakit” dan “Izin”; tombol dan pilihan jenis mengikuti tab; jenis perempuan disembunyikan untuk karyawan laki-laki.
6. **Lampiran hanya `SKT`:** jpg/png, opsional, boleh menyusul; backend menolak lampiran untuk jenis lain dan ekstensi lain.
7. **Pembatalan punya alasan dan riwayat:** alasan wajib disimpan; halaman menampilkan riwayat `cancelled`. Alur satu langkah oleh HR dipertahankan (lihat Keputusan §11 butir 2).
8. **Normalisasi Periode dihapus total:** route, handler, service, dan tombol UI.
9. **Halaman Rekap menjadi laporan:** tab “Laporan” (default) + tab “Tutup Periode”; ekspor Excel mengikuti contoh `REKAP CUTI`, ditambah CSV.
10. **Kalender:** mode bulanan dan mingguan; status `pending`/`approved` dan kategori `leave`/`permit` dibedakan secara visual.
11. **Work base:** semua halaman operasional tetap memakai tab work base; backend menolak/menyaring data di luar work base yang dipilih.
12. **Migrasi data lewat command baru** `cmd/migrate-leave-conformance` dengan `-dry-run`, `-apply`, dan laporan audit.

---

## 1. Tujuan

1. Menjadikan master data cuti **sesuai `modul_cuti.md`**, bukan model lama empat kategori.
2. Menjadikan perilaku pengajuan, approval, pembatalan, saldo, generate, dan kalender sesuai spec.
3. Menjadikan halaman **Rekap Cuti** sebagai laporan yang bisa diekspor Excel/CSV seperti contoh.
4. Menutup celah data lama yang membuat saldo/ledger membingungkan (`increment` negatif, `none` menulis usage, `CTM` masih decrement).
5. Menjaga integritas work base di seluruh halaman operasional.
6. Menambah tes yang mengunci perilaku baru agar perbaikan berikutnya tidak mengulang kerusakan.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Isi |
|---|---|
| Master data | 12 jenis cuti, kategori, saldo, paid/unpaid, batas hari, gender, lampiran |
| Kebijakan | Kebijakan `CT` dipertahankan; kebijakan `CTM` di-retire |
| Generate | Hanya `CT`, 12 hari, masa kerja 12 bulan, periode + work base |
| Pengajuan | Tab kategori, pilihan jenis per kategori/gender, lampiran `SKT`, approval |
| Pembatalan | Alasan wajib, riwayat cancelled, pengembalian saldo |
| Saldo | Hanya `decrement`, Kalibrasi, hapus Normalisasi |
| Rekap | Laporan matriks per karyawan, paid/unpaid, ekspor Excel/CSV |
| Kalender | Bulanan/mingguan, status, kategori |
| Ledger | Tetap ada sebagai audit; menampilkan akumulasi `increment` dengan label benar |
| Backend | Service, handler, validasi, migrasi data, tes |
| Frontend Admin | 8 halaman cuti + Settings partial |
| Frontend Supervisor | Perubahan backend yang sama; paritas penuh sesuai Keputusan §11 butir 4 |
| Cross-module | Schedule, Attendance, document prefix, employee list gender, Reports |
| Dokumentasi | Update inventaris, rencana, hasil implementasi, catatan migrasi |

### 2.2 Out of scope

| Area | Alasan |
|---|---|
| Login/self-service karyawan | Sudah ditutup pada P-01; spec dibaca sebagai target perilaku, bukan penambahan portal karyawan |
| Data PIN ibu hamil | Tidak ada di skema; lembar Excel terkait tidak dibuat kecuali diminta |
| Form surat izin keluar / memo | Bukan bagian modul leave |
| Redesain Payroll | Hanya menerima dampak `is_paid`; tidak ada perubahan engine |
| Perubahan skema besar | Tidak ada kolom baru wajib; alasan pembatalan disimpan di JSON `note` (lihat §6.5) |
| Full parity Supervisor (tab work base, Kalender, Ledger) | Menunggu keputusan §11 butir 4 |
| Gate/checklist G-CORE | Tidak diubah oleh paket ini |

---

## 3. Interpretasi Spec

| Topik | Interpretasi yang dipakai |
|---|---|
| Kategori | Hanya `leave` dan `permit`. `SKT` masuk `leave`. `special`/`sick` hanya nilai historis yang dibiarkan di enum DB. |
| Saldo | `decrement` = kuota berkurang; `increment` = akumulasi positif untuk histori; `none` = tidak menulis/membaca saldo. |
| Paid | `ITM` satu-satunya jenis unpaid; `IMT`/`IPA` menjadi paid. |
| Gender | `CTH` dan `CTM` hanya perempuan sesuai catatan eksplisit spec. Ambiguitas hak suami dibahas di §11 butir 1. |
| Lampiran | Hanya `SKT`; ekstensi jpg/png; tidak wajib; nama file disarankan `surat izin.jpg`/`surat izin.png`. |
| Pembatalan | Saldo `decrement` dikembalikan otomatis; alasan wajib; riwayat ditampilkan. Alur dua langkah menunggu keputusan §11 butir 2. |
| Work base | Halaman operasional selalu memakai work base aktif; master data (jenis/kebijakan/periode) bersifat global instance. |
| Rekap | Periode cuti menjadi sumbu utama; filter tanggal hanya mempersempit. Ekspor utama mengikuti contoh `REKAP CUTI`. |
| Generate | Hanya `CT`; sisa periode sebelumnya dihanguskan lewat tutup periode, bukan dengan menghapus data saat generate. |
| Normalisasi | Dihapus; Kalibrasi tetap satu-satunya alat rekonsiliasi saldo `CT`. |

---

## 4. Target Master Data

### 4.1 `leave_types`

Nilai final yang akan ditulis (kolom lain dipertahankan):

| Kode | Nama | Kategori | Saldo | Paid | Gender | Dasar hari | Max hari | Lampiran |
|---|---|---|---|---|---|---:|---|
| `CT` | Cuti Tahunan | leave | decrement | ya | all | working | 12 | tidak |
| `CTN` | Cuti Menikah | leave | none | ya | all | calendar | 3 | tidak |
| `CMD` | Cuti Keluarga Meninggal | leave | none | ya | all | calendar | 2 | tidak |
| `CHJ` | Cuti Hajatan | leave | none | ya | all | calendar | 2 | tidak |
| `CTM` | Cuti Melahirkan | leave | none | ya | female | calendar | 180 | tidak |
| `CTK` | Cuti Keguguran | leave | none | ya | female* | calendar | 45 | tidak |
| `SKT` | Cuti Sakit | leave | increment | ya | all | calendar | null | ya (opsional) |
| `CTH` | Cuti Hamil | leave | none | ya | female | calendar | null | tidak |
| `CTI` | Cuti Ibadah | leave | none | ya | all | calendar | null | tidak |
| `ITM` | Izin Tidak Masuk | permit | none | **tidak** | all | working | null | tidak |
| `IMT` | Izin Masuk Terlambat | permit | none | **ya** | all | working | null | tidak |
| `IPA` | Izin Pulang Awal | permit | none | **ya** | all | working | null | tidak |

\* `CTK` menunggu keputusan §11 butir 1. Default rencana: tetap `female` sampai ada keputusan lain.

Catatan:
- `requires_attachment = 0` untuk semua; `SKT` memperoleh `attachment_hint = "surat izin (.jpg/.png)"`. Lampiran tetap boleh diunggah untuk `SKT` karena diperiksa di kode, bukan di flag wajib.
- `max_days` `CMD`/`CHJ` = 2 mengikuti batas standar spec; `CTM` = 180 (6 bulan).
- `max_days` yang tidak ditetapkan spec (`CTH`, `CTI`, `ITM`, `IMT`, `IPA`) dibuat `NULL` agar tidak membatasi tanpa dasar.
- `sort_order` diisi sesuai urutan tabel spec agar tampilan konsisten.
- Baris `CB` dan `IZN` tetap deleted/nonaktif; tidak ditampilkan.

### 4.2 `leave_policies`

| Kebijakan | Tindakan |
|---|---|
| `CT` — 12 hari, annual_full, carry all, min 12 bulan | pertahankan |
| `SKT` — 0 hari | pertahankan; tidak dipakai untuk saldo |
| `CTM` — 90 hari | **nonaktifkan/soft-delete** karena `CTM` menjadi `none` |
| `ITM` — 3 hari | sudah deleted; tidak diubah |

Validasi generate akan memastikan kebijakan yang dipakai adalah milik `CT` dan `entitlement_days = 12`.

---

## 5. Migrasi Data

### 5.1 Prinsip

- Semua perubahan data lewat satu command baru: `cmd/migrate-leave-conformance`.
- Command mendukung:
  - `-dry-run` (default): hanya membaca, menampilkan rencana perubahan dan jumlah baris;
  - `-apply`: menjalankan dalam transaksi per langkah;
  - `-report`: menulis ringkasan audit ke stdout/berkas.
- Sebelum `-apply`, wajib backup DB.
- Tidak ada `DROP`/`TRUNCATE`; pembersihan memakai soft-delete (`deleted_at`) atau update nilai.
- Setelah migrasi, jalankan Kalibrasi `CT` untuk menulis ulang `sisa_cuti`.

### 5.2 Langkah migrasi

| # | Langkah | Detail | Reversibel |
|---:|---|---|---|
| M1 | Audit | Hitung baris per jenis/status/ledger, daftar pengajuan 0 hari, daftar `SKT` negatif | read-only |
| M2 | Normalisasi `leave_types` | `UPDATE` kategori `special/sick` → `leave`; `CTM` saldo `none`, max 180; `IMT`/`IPA` paid; `SKT` nama; `CMD`/`CHJ` max 2; sort order | ya (backup) |
| M3 | Retire kebijakan `CTM` | `is_active = 0`, `deleted_at = NOW()` | ya |
| M4 | `SKT` increment | Ubah 542 baris `usage` `SKT` dari amount negatif menjadi positif; hitung ulang `amount_after` per karyawan/periode secara kronologis | ya (backup) |
| M5 | Histori non-saldo | Soft-delete `usage` untuk jenis `none` (CHJ, CMD, CTH, CTM, CTN, ITM, IMT, IPA) setelah laporan; permintaan tetap ada di `leave_requests` | ya |
| M6 | Pengajuan 0 hari | Laporkan 3 baris; koreksi hanya jika hari kerja benar-benar ada, selain itu tandai untuk audit | perlu keputusan |
| M7 | Kalibrasi `CT` | Jalankan `CalibrateBalances` per periode aktif setelah M2–M6 | ya (recompute) |
| M8 | Verifikasi | Bandingkan jumlah baris, saldo `CT`, dan ledger `SKT` sebelum/sesudah | read-only |

**Catatan M4:** `amount_after` saat ini menyimpan saldo berjalan. Untuk `SKT`, setelah tanda dibalik, nilai itu harus dihitung ulang dari 0 secara kronologis (`effective_date`, `id`). Command harus melakukannya, bukan hanya mengubah `amount`.

**Catatan M5:** soft-delete dipilih agar ledger tidak lagi menampilkan baris non-saldo yang negatif tanpa menghapus riwayat pengajuan. Jika user ingin histori ledger tetap terlihat, M5 dapat dilewati; keputusan ada di §11 butir 7.

### 5.3 Urutan operasional

1. Backup DB.
2. Jalankan `go run ./cmd/migrate-leave-conformance -dry-run -report` dan review angka.
3. Setujui `-apply`.
4. Jalankan Kalibrasi `CT` dari halaman Saldo (atau command).
5. Verifikasi: `go test ./internal/modules/leave/`, cek saldo `CT` beberapa karyawan, cek ledger `SKT`, cek laporan.
6. Simpan report dry-run/apply sebagai lampiran dokumentasi.

---

## 6. Perubahan Backend

### 6.1 Model dan validasi jenis cuti

File: `internal/modules/leave/models.go`, `handlers_settings.go`.

- `isLeaveCategory()` → hanya `Category == "leave"`.
- `isPermitCategory()` → `Category == "permit"`.
- Tambah helper:
  - `isSickType()` → `Code == "SKT"` (untuk prefix dokumen dan lampiran);
  - `isIncrement()` → `BalanceType == "increment"`;
  - `isBalanceManaged()` → `decrement` atau `increment` (hati-hati: hanya `decrement` yang masuk `balanceScope`).
- `validateType` hanya menerima `category` `leave`/`permit`; `sick`/`special` ditolak 422 dengan pesan jelas.
- `getTypes` tetap mengembalikan semua jenis aktif; tambahkan filter opsional `category` untuk dipakai halaman pengajuan.

### 6.2 Semantik `increment` di ledger

File: `internal/modules/leave/ledger.go`, `requests.go`, `import.go`.

- `PostUsage`:
  - `decrement` → debit seperti sekarang;
  - `increment` → credit sebesar `req.DaysRequested` dengan `transaction_type = 'usage'`, amount positif, deskripsi “Akumulasi Cuti Sakit #ID”;
  - `none` → no-op.
- `ReverseUsage`:
  - `decrement` → credit seperti sekarang;
  - `increment` → debit sebesar hari;
  - `none` → no-op.
- Tambah `Ledger.Accumulated(employeeID, typeID, periodID)` untuk membaca total `increment` (tanpa `balanceScope`).
- `History` menambahkan `balance_type` dan label:
  - `usage` pada `increment` → “Akumulasi Pemakaian”;
  - `usage` pada `decrement` → “Pemakaian Cuti”.
- Pastikan `settleApproval`, `ApproveAndPrint`, `ImportApproved`, dan `Cancel` memakai jalur baru. Tidak ada perubahan pada `Close`/`CarryForward` karena `balanceScope` sudah hanya `decrement`.
- `CalibrateBalances` tetap hanya `CT`; tidak menyentuh `SKT`.

### 6.3 Pengajuan: kategori, gender, lampiran

File: `handlers_requests.go`, `requests.go`, `rules.go`, `handlers_documents.go`, `web/src/Pages/Admin/Leave/Requests.vue`.

**Filter kategori**
- `indexRequests` menerima `category=leave|permit`.
- Statistik (`total`, `pending`, `approved`, `rejected`, `cancelled`) dihitung dalam kategori yang dipilih.
- `leave_type_id` tetap didukung; jika dikirim, harus konsisten dengan kategori.
- Frontend memakai dua tab kategori di bawah PageTabs work base:
  - “Cuti & Sakit” → `category=leave`;
  - “Izin” → `category=permit`;
  - tombol berubah “Ajukan Cuti” / “Ajukan Izin”;
  - modal hanya menampilkan jenis kategori aktif.

**Gender**
- Tambah `gender` ke list resource karyawan (`internal/modules/employees/employees.go`) agar frontend bisa menyaring jenis.
- Di modal, setelah karyawan dipilih, sembunyikan jenis dengan `applicable_gender` yang tidak cocok.
- Backend tetap menolak 422 sebagai lapisan kedua (`rules.go` sudah melakukannya).

**Lampiran**
- UI: blok lampiran hanya muncul bila jenis terpilih `SKT`; `accept=".jpg,.jpeg,.png"`; tidak `multiple` (satu file); teks bantu “surat izin.jpg / surat izin.png”; tidak wajib.
- Backend `storeDocument`:
  - hanya menerima request dengan jenis `SKT` (selain itu 422);
  - ekstensi hanya `jpg`, `jpeg`, `png`;
  - ukuran mengikuti setting;
  - tetap memakai `attachment_max_size_kb`;
  - tidak perlu mengubah `has_attachment` di create; hapus ketergantungan approve pada flag wajib dengan mengubah `requires_attachment = 0`.
- Setting `attachment_allowed_mimes` dapat diubah menjadi `jpg,jpeg,png` untuk konsistensi, meskipun validasi `SKT` sudah cukup.

**Approval**
- `AssertAllowed` tetap dipanggil saat approve; karena `requires_attachment = 0`, lampiran tidak lagi memblokir.
- Revalidasi saldo/tipe/periode tetap berjalan.

### 6.4 Generate hanya `CT`

File: `handlers_misc.go`, `accrual.go`, `Generate.vue`.

- `accrualPreview` dan `generateQuota`:
  - memuat kebijakan dan jenisnya;
  - tolak 422 bila `leave_type.code != "CT"`;
  - tolak bila `policy.EntitlementDays != 12` atau `policy.MinServiceMonths < 12` dengan pesan yang menjelaskan spec.
- `accrualPreview`/`Seed` tetap memakai work base.
- UI `Generate.vue`:
  - muat kebijakan, filter hanya `leave_type.code === 'CT'`;
  - hapus pilihan kebijakan lain;
  - tampilkan penjelasan “12 hari, masa kerja minimal 1 tahun, sisa periode sebelumnya dihanguskan saat tutup periode”.
- Reset sisa periode sebelumnya:
  - tidak menghapus data saat generate;
  - alur yang benar: tutup periode lama (expiry) → buat/aktifkan periode baru → generate;
  - tambahkan peringatan di UI bila masih ada periode aktif lain atau periode sebelumnya belum closed.

### 6.5 Pembatalan: alasan dan riwayat

File: `requests.go`, `handlers_requests.go`, `Cancellations.vue`, `models.go`.

- Ubah `Cancel(req, userID)` menjadi `Cancel(req, reason string, userID int64)`.
- Alasan wajib (minimal 3 karakter). Simpan di `leave_requests.note` sebagai JSON:
  ```json
  {"cancel_reason":"...","cancel_requested_at":"..."}
  ```
  `note` sudah `longtext` + `json_valid`, dan `updateTanggalMasuk` sudah memakai pola merge JSON. Tidak perlu kolom baru.
- `cancelRequest` dan `bulkCancel` menerima `reason`; bulk memakai satu alasan untuk semua item.
- `hydrateList`/`showRequest` sudah mengembalikan `note`; frontend menampilkan alasan di detail dan riwayat.
- Halaman `Cancellations.vue`:
  - tambah segmented control “Bisa Dibatalkan” / “Riwayat Pembatalan”;
  - tab pertama tetap `pending,approved`;
  - tab kedua `status=cancelled`, kolom alasan, dibatalkan oleh, tanggal;
  - modal batal memiliki textarea alasan wajib.
- Alur dua langkah (permohonan karyawan → approval HR) **tidak** diimplementasikan pada paket ini kecuali diputuskan lain (§11 butir 2), karena aplikasi tidak punya self-service dan penambahan status/tabel baru akan memperbesar risiko.

### 6.6 Hapus Normalisasi Periode

File: `module.go`, `handlers_misc.go`, `requests.go`, `Balances.vue`.

- Hapus route `POST /api/v1/leave/normalize-period`.
- Hapus handler `normalizePeriod`.
- Hapus service `NormalizePeriods`.
- Hapus tombol, state `normalizing`, dan fungsi `executeNormalizePeriod` di `Balances.vue`.
- Hapus teks “kalibrasi/normalisasi” pada komentar UI; sisakan Kalibrasi.
- Pastikan tidak ada referensi di docs/tes.

### 6.7 Rekap: endpoint laporan

File baru: `internal/modules/leave/report.go`, `handlers_report.go`, `report_export.go`; route di `module.go`.

**Route usulan**

| Method | Path | Permission | Fungsi |
|---|---|---|---|
| GET | `/api/v1/leave/report/recap` | `view leave` | data laporan JSON |
| GET | `/api/v1/leave/report/recap/export` | `export leave` | ekspor Excel/CSV |

**Query parameter**

- `leave_period_id` (wajib; default periode aktif),
- `work_base_id` (wajib untuk halaman; divalidasi),
- `department_id` (opsional),
- `search` (nama/NIP),
- `category` (`leave`/`permit`/kosong=semua),
- `start_date`, `end_date` (opsional, mempersempit rentang di dalam periode),
- `format` (`xlsx` default, `csv`).

**Bentuk data per karyawan**

- Identitas: `employee_id`, `nip`, `name`, `department_name`, `join_date`, `service_months`.
- Cuti tahunan: `entitlement`, `used`, `pending`, `balance` (dari ledger `CT`).
- Matriks per kode: `by_code[code] = { days, requests }` untuk seluruh jenis `approved` dalam rentang.
- Bulanan: `monthly[YYYY-MM] = days` untuk `CT`.
- Paid/unpaid: `paid_days`, `unpaid_days` (unpaid dari `is_paid = 0`, saat ini `ITM`).
- Total: `total_days`, `total_requests`.

**Sumber data**

- Karyawan: `employees` + penempatan (`employee_work_histories`) untuk work base/departemen/join date.
- Hari: `leave_request_days` join `leave_requests` (status approved) untuk monthly dan total hari; `portion` mendukung setengah hari.
- Frekuensi: `leave_requests` per karyawan/jenis.
- Saldo `CT`: ledger `accrual + initial + usage + adjustment` (`balanceScope`).
- Entitlement: `SUM(accrual + initial)` untuk `CT`; fallback kebijakan jika karyawan belum digenerate, dengan penanda `not_generated`.

**Implementasi**

- Query agregat per employee/type/month; hindari N+1.
- Urutkan karyawan berdasarkan departemen lalu nama, agar bisa dikelompokkan seperti contoh.
- Batasi periode/rentang agar query tetap ringan.

### 6.8 Rekap: ekspor Excel/CSV

File: `report_export.go` (pakai `excelize` yang sudah ada).

**Lembar 1 — `REKAP CUTI`** (mengikuti contoh)

- Baris 1: nama perusahaan (dari `companies.name`).
- Baris 2: `REKAPAN CUTI {tahunMulai} BERLAKU SAMPAI {tahunSelesai}`.
- Baris 3: nama work base / filter departemen.
- Baris 5–7: header bertingkat:
  - `No`, `ID`, `Nama`, `Divisi`, `Tgl masuk`, `Masa Kerja`, `Hak Cuti`, `Sisa Cuti`;
  - `Rekap Penggunaan Cuti Tahunan (12)` + satu kolom per bulan dalam rentang periode;
  - `PERATURAN PERUSAHAAN (PP)` + kolom jenis non-`CT` (mis. Menikah, Meninggal, Hajatan, Melahirkan) sesuai jenis yang ada.
- Baris data per karyawan; kelompokkan per departemen dengan baris judul bagian, seperti contoh.
- Angka bulan = jumlah `portion` `CT` approved pada bulan itu.
- `Masa Kerja` = bulan antara `join_date` dan `end_date` periode.
- `Hak Cuti` = entitlement `CT` (12 bila sudah digenerate; 0 bila belum memenuhi syarat).
- `Sisa Cuti` = saldo `CT`.
- Baris total di bawah (opsional) dan format angka/border/wrap.
- Freeze panes di bawah header dan setelah kolom `Nama`; print area A1:kolom terakhir.

**Lembar 2 — `REKAP CUTI TAHUNAN&TIDAK MASUK`**

- Kolom: `No`, `NIK`, `Nama`, `Divisi`, `Tgl Pengajuan`, `Tanggal CUTI/TIDAK MASUK`, `Tanggal Masuk`, `Σ Hari`, `REMARK`, `SISA`, `JAM PENGAJUAN`.
- Sumber: seluruh `leave_requests` approved dalam rentang, termasuk `CT` dan `ITM`/`SKT`; `REMARK` = nama jenis.
- `SISA` = saldo `CT` setelah transaksi (dari `sisa_cuti` bila ada, atau saldo ledger).
- `JAM PENGAJUAN` = `submitted_at`/`created_at`.

**Lembar opsional** (bila disetujui §11 butir 3)

- `REKAP SURAT DOKTER`: daftar `SKT` + tanggal + nama + divisi + keterangan (dari `reason`).
- `REKAP KEMATIAN-MENIKAH-HAJATAN`: daftar `CTN`/`CMD`/`CHJ` + tanggal + keterangan.
- `REKAP IBU HAMIL`: **tidak dibuat** karena data PIN tidak ada.

**CSV**

- `format=csv` mengembalikan satu CSV datar (matriks per karyawan) dengan header yang sama; untuk detail bisa ditambahkan `sheet=detail`.

### 6.9 Halaman Rekap

File: `web/src/Pages/Admin/Leave/Recap.vue` (dan Supervisor bila disetujui).

- Struktur:
  - PageTabs work base tetap di atas.
  - Header + pemilih periode.
  - Dua tab internal: **Laporan** (default) dan **Tutup Periode**.
- Tab Laporan:
  - filter departemen, pencarian nama/NIP, kategori, rentang tanggal opsional;
  - kartu ringkasan: jumlah karyawan, total hari, paid, unpaid;
  - tabel matriks: karyawan × kode cuti (hari/frekuensi), kolom bulan untuk `CT`;
  - tombol `Export Excel` dan `Export CSV`;
  - empty state dan loading.
- Tab Tutup Periode:
  - pindahkan isi `Recap.vue` sekarang (info periode, peringatan, preview saldo, tombol tutup) ke tab ini;
  - pertahankan permission gate `manage leave_settings`;
  - pertahankan dialog konfirmasi.
- Work base: semua request laporan dan tutup periode menyertakan `work_base_id`; peringatan “tindakan mencakup seluruh work base” hanya untuk tutup periode (sesuai perilaku sekarang).

### 6.10 Kalender

File: `handlers_misc.go`, `Calendar.vue`.

- Backend:
  - tambahkan `category` dan `leave_type_code` pada payload `people` (sudah ada code/name/status/color; tinggal category);
  - tidak ada perubahan struktur hari.
- UI:
  - toggle `Bulanan` / `Mingguan`;
  - tampilan mingguan memakai 7 kolom × baris anggota/tim (atau kisi hari) dengan navigasi minggu;
  - gaya:
    - `approved`: titik/solid penuh;
    - `pending`: garis putus-putus/opacity;
    - `leave`: ikon cuti;
    - `permit`: ikon izin;
    - legenda status + kategori;
  - pertahankan warna jenis cuti sebagai aksen.
- Scope: mode tim tetap memakai work base; mode perusahaan tetap hanya untuk HR (permission existing).

### 6.11 Work base di seluruh halaman operasional

File: `handlers_requests.go`, `handlers_balances.go`, `handlers_misc.go`, `handlers_documents.go`, `print.go`, `report.go`, dan halaman Vue.

- Audit endpoint baca:
  - `indexRequests` sudah memakai `work_base_id`; pertahankan.
  - `balances`/`computeBalances` sudah memakai; pertahankan.
  - `calendar` sudah memakai mode team; pertahankan.
  - `employeeBalance`, `ledgerHistory`, `indexDocuments`, `printForm`: tambahkan validasi work base/ownership yang konsisten.
- Audit endpoint tulis:
  - `storeRequest`/`approveAndPrint`: terima `work_base_id` dan validasi karyawan berada di work base itu pada tanggal pengajuan.
  - `approve/reject/cancel`: validasi request milik work base aktif? Minimal halaman mengirim work base dan backend memeriksa penempatan karyawan pada periode.
  - `generateQuota`/`accrualPreview`: sudah menerima work base; jadikan validasi wajib bila multipel.
  - `calibrate`: tetap seluruh work base (tindakan rekonsiliasi), dengan peringatan UI.
- Helper baru: `assertEmployeeInWorkBase(employeeID, workBaseID, date)`.
- Pastikan daftar work base di UI tidak kosong; jika hanya satu work base, tetap tampil sesuai pola PageTabs yang ada.

### 6.12 Cross-module

| File | Perubahan |
|---|---|
| `internal/modules/schedule/service.go`, `roster_write.go` | Ganti switch menjadi `leave`/`permit`; pertahankan nilai lama sebagai fallback historis bila perlu |
| `internal/modules/attendance/recap.go` | Hitung `sakit` dari `code == "skt"` (ReadService sudah mengembalikan `Code`), bukan `category == "sick"` |
| `internal/modules/leave/requests.go` (`documentPrefix`) | `SPIS` berdasarkan `typ.Code == "SKT"`, bukan category `sick` |
| `internal/modules/employees/employees.go` | Tambah `gender` ke list resource (untuk filter jenis perempuan) |
| `internal/modules/payroll/*` | Tidak diubah; catat bahwa `IMT`/`IPA` menjadi paid sehingga hitungan cuti tidak dibayar berubah sesuai spec |
| `internal/modules/reports/handlers_leave.go` | Tidak diubah; halaman Laporan Cuti lama tetap ada |

### 6.13 Settings dan UI master

File: `Settings.vue`, `Supervisor/Master/LeaveSettings/Index.vue`.

- Kategori options: `leave`, `permit` saja.
- Form jenis: pastikan `day_count_basis`, `applicable_gender`, `is_paid`, `max_days`, `requires_attachment`, `attachment_hint` dapat diedit (Admin sudah; Supervisor perlu disamakan).
- Jangan tampilkan jenis `deleted`/nonaktif di form pengajuan.
- Tampilkan label paid/unpaid dan tipe saldo dengan jelas.
- Validasi error per field ditampilkan (sudah ada sebagian).

---

## 7. Perubahan Frontend per Halaman

| Halaman | Perubahan utama |
|---|---|
| `Generate.vue` | Filter kebijakan hanya `CT`; teks aturan 12 hari/1 tahun/reset; peringatan periode; work base tetap |
| `Requests.vue` | Tab kategori; tombol dinamis; filter jenis per kategori/gender; lampiran hanya `SKT`; alasan batal di detail; work base tetap |
| `Cancellations.vue` | Alasan wajib; tab riwayat cancelled; tampilkan `cancel_reason`, `cancelled_by`, `cancelled_at`; work base tetap |
| `Balances.vue` | Hapus Normalisasi; pertahankan Kalibrasi; teks hanya `CT`; work base tetap |
| `Recap.vue` | Tab Laporan + Tutup Periode; filter/dashboard/tabel; ekspor Excel/CSV; work base tetap |
| `Calendar.vue` | Toggle bulan/minggu; legenda status/kategori; work base tetap |
| `Settings.vue` | Dua kategori; field lengkap; error per field |
| `Ledger.vue` | Label akumulasi `increment`; tetap sebagai audit; tidak dihapus kecuali diputuskan |
| `Supervisor/Leave/*` | Ikuti perubahan backend; tab work base/Kalender/Ledger menunggu keputusan §11 butir 4 |
| `Supervisor/Master/LeaveSettings` | Samakan field form dengan Admin |

---

## 8. Tes dan Verifikasi

### 8.1 Unit test

| Test | Isi |
|---|---|
| `rules_test.go` | Kategori hanya leave/permit; gender; lampiran hanya SKT; saldo decrement |
| `ledger_test.go` (baru) | `PostUsage` decrement debit; `increment` credit; reversal; idempotency |
| `cancel_test.go` (baru) | Alasan wajib; `note` menyimpan alasan; saldo kembali; increment berkurang |
| `generate_test.go` (baru) | Kebijakan non-CT ditolak; entitlement != 12 ditolak; min service |
| `report_test.go` (baru) | Agregasi per karyawan/kode/bulan; paid/unpaid; filter work base/departemen |
| `report_export_test.go` (baru) | Workbook berisi sheet/kolom wajib; angka bulan benar |
| `calendar_test.go` | Payload memuat status/kategori; weekend dari Schedule |
| `document_number_test.go` | `SKT` tetap `SPIS` walau kategori `leave` |

### 8.2 Integrasi / manual

- Migrasi `-dry-run` dan `-apply` pada salinan DB; bandingkan jumlah baris.
- Alur: generate CT → ajukan cuti → ajukan izin → approve → cancel dengan alasan → cek saldo/ledger/riwayat.
- Lampiran: ajukan `SKT` tanpa file (lolos), unggah jpg (lolos), unggah pdf (ditolak), lampiran pada `CT` (ditolak).
- Saldo: Kalibrasi CT; Normalisasi tidak ada di UI/route.
- Rekap: filter work base/departemen/kategori; ekspor Excel dibuka dan dicek header/angka; CSV.
- Kalender: bulan/minggu; pending vs approved; leave vs permit.
- Build: `go build ./...`, `go test ./internal/modules/...`, `npm run build` (atau perintah frontend yang dipakai repo).

### 8.3 Regresi

- Payroll: cuti tidak dibayar (`ITM`) dan saldo CT.
- Attendance: rekap cuti/izin/sakit setelah kategori berubah.
- Schedule: roster dari cuti.
- Reports: Laporan Cuti lama tetap berjalan.
- Dashboard: statistik `ITM`.

---

## 9. Paket Kerja dan Urutan

| Paket | Isi | Dependency |
|---|---|---|
| C1 | Command migrasi + dry-run + audit | — |
| C2 | Master data & validasi kategori | C1 |
| C3 | Semantik increment ledger + normalisasi SKT | C2 |
| C4 | Generate CT-only | C2 |
| C5 | Pengajuan: tab kategori, gender, lampiran | C2 |
| C6 | Pembatalan: alasan + riwayat | C2 |
| C7 | Saldo: hapus normalisasi | C2 |
| C8 | Rekap backend (JSON) | C2, C3 |
| C9 | Rekap frontend + ekspor Excel/CSV | C8 |
| C10 | Kalender bulan/minggu + status/kategori | C2 |
| C11 | Work base audit backend/frontend | C5–C10 |
| C12 | Cross-module (Schedule/Attendance/Employee) | C2 |
| C13 | Tes, dokumentasi, verifikasi akhir | semua |

Urutan eksekusi yang disarankan: **C1 → C2 → C3 → C12 → C4 → C5 → C6 → C7 → C8 → C9 → C10 → C11 → C13**.

---

## 10. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
|---|---|---|
| Normalisasi ledger SKT salah | Saldo akumulasi salah, audit sulit | Dry-run + backup; hitung ulang `amount_after`; verifikasi per karyawan |
| Soft-delete histori non-saldo | Kehilangan tampilan histori | Backup; permintaan tetap ada; opsi M5 bisa dilewati |
| Perubahan paid `IMT`/`IPA` | Payroll berubah | Catat di release note; uji payroll; sesuai spec |
| Kategori `sick`/`special` masih di enum DB | Data baru bisa masuk jika insert langsung | Validasi aplikasi; opsional ALTER enum setelah data bersih |
| Filter work base belum seragam | Data lintas buku terlihat | Audit endpoint; helper; tes role/work base |
| Laporan berat | Timeout | Query agregat, index, batasi periode |
| Supervisor tertinggal | UX tidak konsisten | Keputusan §11 butir 4; jika ya, paket C14 |
| Zero-day requests | Laporan aneh | Audit dan koreksi terbatas |
| Spec self-service vs HR-input | Alur batal dua langkah tidak ada | Keputusan §11 butir 2 |

---

## 11. Keputusan yang Diminta

1. **Gender `CTM`/`CTK`.** Rekomendasi: `CTM` dan `CTH` tetap `female` sesuai catatan eksplisit; `CTK` tetap `female` untuk sementara; hak suami 2 hari tidak dimodelkan sebagai jenis terpisah. Setuju, atau buat `CTM`/`CTK` `all`?
2. **Pembatalan dua langkah.** Rekomendasi: satu langkah oleh HR + alasan wajib + riwayat, karena tidak ada self-service. Setuju, atau harus ada status “permohonan batal” yang disetujui HR?
3. **Cakupan lembar Excel.** Rekomendasi: dua lembar utama (`REKAP CUTI` + `REKAP CUTI TAHUNAN&TIDAK MASUK`). Setuju, atau tambahkan `REKAP SURAT DOKTER` / `REKAP KEMATIAN-MENIKAH-HAJATAN`? `REKAP IBU HAMIL` tidak bisa tanpa data PIN.
4. **Supervisor.** Rekomendasi: Admin menjadi target penuh; Supervisor mengikuti perubahan backend dan form Settings, tetapi tab work base + Kalender + Ledger menyusul sebagai paket terpisah. Setuju, atau harus paritas penuh sekarang?
5. **Ledger.** Rekomendasi: tetap dipertahankan sebagai alat audit, tidak dihapus. Setuju?
6. **Enum kategori.** Rekomendasi: normalkan data + validasi aplikasi, biarkan `ENUM` DB berisi `sick`/`special` untuk kompatibilitas. Setuju, atau `ALTER` enum menjadi hanya `leave`/`permit`?
7. **Batas hari.** Rekomendasi final: `CT` 12, `CTN` 3, `CMD` 2, `CHJ` 2, `CTM` 180, `CTK` 45, `CTH`/`CTI`/`ITM`/`IMT`/`IPA` null. Setuju?
8. **Histori ledger non-saldo.** Rekomendasi: soft-delete baris `usage` untuk jenis `none` setelah backup (M5). Setuju, atau biarkan sebagai histori?

---

## 12. Definition of Done

- [ ] Master data 12 jenis sesuai tabel §4.1; `CB`/`IZN` tidak tampil.
- [ ] Validasi hanya menerima kategori `leave`/`permit`.
- [ ] `SKT` increment menulis akumulasi positif; cancel menguranginya; data lama ternormalisasi.
- [ ] Generate hanya `CT`, 12 hari, min 12 bulan, work base.
- [ ] Tab Cuti & Sakit / Izin; pilihan jenis per kategori/gender.
- [ ] Lampiran hanya `SKT`, jpg/png, opsional.
- [ ] Pembatalan wajib alasan; riwayat cancelled tampil; saldo kembali.
- [ ] Normalisasi dihapus dari route, service, UI.
- [ ] Rekap: laporan per karyawan/kode/bulan, paid/unpaid, filter, ekspor Excel + CSV.
- [ ] Tutup periode tetap berfungsi di tab terpisah.
- [ ] Kalender bulan/minggu dengan status & kategori.
- [ ] Semua halaman operasional tersaring work base.
- [ ] Cross-module (Schedule/Attendance/Employee) konsisten.
- [ ] Tes lulus; migrasi dry-run/apply terverifikasi; dokumentasi diperbarui.

---

## 13. Hasil Implementasi (12 Desember 2026)

### 13.1 Yang sudah dikerjakan

| Paket | Hasil |
|---|---|
| C1 | `cmd/migrate-leave-conformance` dengan `-dry-run`, `-apply`, `-report`; target master data ada di `internal/modules/leave/conformance.go` |
| C2 | Validasi kategori hanya `leave`/`permit`; helper kategori dan prefix dokumen berbasis kode `SKT`; dropdown Settings Admin/Supervisor hanya dua kategori |
| C3 | `increment` diimplementasikan di ledger (`usageAmount`, `reverseUsageAmount`, `BalanceForType`); label history `Akumulasi Pemakaian` |
| C4 | Generate hanya kebijakan `CT`, entitlement 12, masa kerja 12 bulan; UI hanya menampilkan kebijakan `CT` |
| C5 | Filter kategori di `GET /requests`; tab Cuti & Sakit / Izin; pilihan jenis per gender; lampiran hanya `SKT`, jpg/png, satu file, opsional; `gender` ditambahkan ke list karyawan |
| C6 | Alasan pembatalan wajib disimpan di `note.cancel_reason`; riwayat cancelled di halaman Pembatalan; bulk cancel memakai satu alasan |
| C7 | Route/handler/service Normalisasi Period dihapus; tombol UI dihapus |
| C8 | `GET /report/recap` + `GET /report/recap/export` (xlsx/csv); agregasi per karyawan, kode, bulan, paid/unpaid; dua lembar Excel |
| C9 | `Recap.vue` menjadi tab Laporan + Tutup Periode; filter departemen/kategori/tanggal/cari; ekspor Excel/CSV |
| C10 | Kalender bulan/minggu; payload membawa kategori; legenda status/kategori; gaya pending vs approved |
| C11 | Validasi work base pada create/approve-print; laporan memakai work base; halaman tetap memakai tab work base |
| C12 | Attendance menghitung sakit dari kode `SKT`; Schedule tetap kompatibel dengan nilai lama; dokumen prefix berbasis `SKT` |

### 13.2 Verifikasi yang sudah dijalankan

| Pemeriksaan | Hasil |
|---|---|
| `go build ./...` | lulus |
| `go test ./...` | lulus |
| `go test ./internal/modules/leave` | lulus, termasuk tes baru kategori, increment, cancel, generate, report |
| `HRIS_LEAVE_REPORT_IT=1 go test ./internal/modules/leave -run TestBuildRecapReportIntegration` | lulus terhadap DB lokal |
| `npm run build` (web) | lulus |
| Dry-run migrasi | 12 jenis berubah; 1 kebijakan CTM; 542 baris SKT; **16 pengajuan SKT approved tanpa usage akan dibuat**; 397 baris non-saldo; 3 pengajuan 0 hari |

### 13.3 Status migrasi dan yang belum dijalankan

- **Migrasi `-apply` sudah dijalankan** 12 Desember 2026 13:53 dengan backup otomatis:
  - `leave_types_bak_20261212_135339`
  - `leave_policies_bak_20261212_135339`
  - `employee_leaves_bak_20261212_135339`
- Kalibrasi `CT` sudah dijalankan: 98 karyawan, 597 pengajuan.
- Verifikasi pasca-migrasi: 12 jenis sesuai tabel §4.1; `SKT` 558 usage positif (1 pengajuan 0 hari tidak dibuatkan usage); ledger non-saldo 0 baris aktif; tidak ada `initial` CT baru; backup tabel ada.
- **Paritas penuh Supervisor** (tab work base, Kalender, Ledger, Recap baru) — sesuai keputusan §11 butir 4, ditunda sebagai paket terpisah. Supervisor Pembatalan sudah dikirim alasan agar tidak rusak oleh validasi baru.
- **Uji browser end-to-end** pada data nyata — belum dijalankan.

### 13.4 Catatan operasional

1. `-apply` otomatis membuat tabel backup `leave_types_bak_<timestamp>`, `leave_policies_bak_<timestamp>`, dan `employee_leaves_bak_<timestamp>` sebelum menulis. Tetap disarankan backup penuh DB bila tersedia.
2. Jalankan `go run ./cmd/migrate-leave-conformance -dry-run -report`, simpan output.
3. Jalankan `-apply`, lalu Kalibrasi `CT` dari halaman Saldo.
4. Periksa: jenis cuti (12 aktif), kategori leave/permit, `SKT` increment, `CTM` none, `IMT`/`IPA` paid, ledger SKT positif, laporan Excel/CSV.
5. Rollback: restore backup, lalu revert kode ke commit sebelum perubahan ini.

### 13.5 Tindak lanjut review independen

| Temuan review | Tindakan |
|---|---|
| Kode baru memutus data legacy `sick`/`special` sebelum migrasi | `EffectiveCategory`/`categoryMatches` dipakai di request filter, report, dan roster; UI grouping legacy tetap masuk tab Cuti |
| 16 pengajuan `SKT` approved belum punya usage | Migrasi membuat usage positif untuk yang belum ada; `ReverseUsage` no-op bila usage tidak ada |
| Kalibrasi `CT` menggandakan entitlement | Kalibrasi kini menghapus `initial` lama dan memakai `accrual` sebagai baseline; tidak lagi menambah `initial = 12` di atas accrual |
| Lembar detail export mengabaikan kategori dan salah kolom | Query detail memfilter kategori; `Tgl Pengajuan` memakai tanggal submit; `SISA` hanya diisi untuk `CT` |
| Supervisor Balances masih memanggil normalisasi | Tombol dan fungsi dihapus |
| Supervisor Generate menawarkan kebijakan non-CT | Hanya kebijakan `CT` yang dimuat/ditampilkan |
| Validasi generate tidak memeriksa `accrual_method` | Wajib `annual_full`; tes ditambahkan |
| Work base laporan opsional | Laporan now mewajibkan `work_base_id` |

**Ditunda (minor):** nama `cancelled_by` di riwayat pembatalan, alasan batal di modal detail Pengajuan, penanda `not_generated` pada laporan, dan validasi work base wajib pada create/approve bagi klien lama/Supervisor.
