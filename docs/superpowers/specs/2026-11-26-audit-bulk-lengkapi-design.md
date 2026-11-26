# Desain: Aksi Lengkapi massal di Hasil Audit Kehadiran

Tanggal: 2026-11-26
Status: disetujui dan diimplementasikan (2026-11-26)

## Maksud

Halaman **Hasil Audit Kehadiran** (`/admin/attendance/audit`) saat ini hanya bisa
memperbaiki satu baris per Save. HR ingin membereskan sekelompok baris yang
polanya jelas secara massal lewat tombol **Lengkapi {nama review}**, tanpa
memuat ribuan baris ke browser dan tanpa menebak aturan hari libur/cuti di
sisi klien.

Empat tombol dan artinya:

1. **Lengkapi Tidak Lengkap** — baris yang hanya punya `check_in` **atau**
   `check_out`. Sisi jam yang kosong diisi dari jadwal
   (`schedule_in`/`schedule_out`), lalu status & review dihitung ulang dengan
   matriks audit yang sama.
2. **Lengkapi Perhatian** — baris `review_status = perhatian` dengan
   `status = absent` pada hari kerja (bukan Minggu, bukan hari libur, bukan
   izin/cuti) dijadikan `lengkap` (status tetap `absent`).
3. **Lengkapi Over Hour** — baris `review_status = over_hour` yang durasi
   kerjanya **di bawah 15 jam** dijadikan `lengkap`.
4. **Lengkapi Under Hour** — baris `review_status = under_hour` yang durasi
   kerjanya **di atas 6 jam** dijadikan `lengkap`.

Bagi HR, "checked" berarti `lengkap`: baris dianggap sudah diperiksa dan hilang
dari daftar hasil.

## Tujuan

- Empat aksi massal di halaman hasil audit, masing-masing berupa tombol yang
  membuka dropdown pratinjau berisi keterangan aturan, jumlah baris yang cocok,
  dan tombol **Terapkan**.
- Aksi berlaku atas seluruh lingkup sesi audit ∩ filter tanggal yang sedang
  aktif, bukan hanya 50 baris yang tampil.
- Baris terkunci (`is_locked = 1`) tidak pernah diubah.
- Aturan hari kerja, hari libur, cuti/izin, jadwal, dan durasi dinilai di
  server dengan fungsi audit yang sudah ada, supaya hasilnya konsisten dengan
  Audit Kehadiran.
- Setelah Terapkan, daftar dan kartu ringkasan dimuat ulang.

## Non-tujuan

- Tidak mengubah matriks `auditEvaluate`, perhitungan lembur, atau arti status
  lain.
- Tidak menambah tabel/kolom database.
- Tidak menjadikan ambang 15 jam / 6 jam sebagai setelan halaman (konstanta
  bernama dulu; bisa dipromosikan nanti).
- Tidak mengganti alur edit inline per baris yang sudah ada.
- Tidak menambah pemilihan baris per-baris di dalam dropdown (aksi bersifat
  "semua yang cocok").

## Pendekatan

- **A. Aksi massal di server dengan pratinjau + terapkan (dipilih).** Pasangan
  endpoint baru di bawah sesi audit: `GET …/bulk/preview` menghitung jumlah
  baris yang cocok, `POST …/bulk` mengeksekusi. Server sudah memegang semua
  bahan (kalender Minggu, `sch_holidays`, cuti, jadwal, durasi), dan satu
  permintaan bisa menangani seluruh lingkup.
- **B. Sebagian dihitung di browser.** Ditolak: halaman hanya memegang satu
  halaman hasil (50 baris) dan payload baris tidak membawa info Minggu/libur/
  cuti, sehingga tiga dari empat aturan tidak bisa dinilai benar.
- **C. Browser mengirim id semua baris ke `prepare/lengkapi`.** Ditolak:
  butuh memuat seluruh baris ke browser lebih dulu, payload besar, ribuan
  update, dan info libur/cuti tetap tidak tersedia di klien.

## Perilaku tiap aksi

Lingkup dasar untuk semua aksi (sama dengan `auditResults`):

- `work_base_id`, `period_id`, `start_date`, `end_date`, `employee_ids` dari
  payload sesi audit; bila payload hilang, fallback dari query seperti
  `auditResults`.
- `ids = employeeIDsInWorkBasePeriod ∩ membership periode ∩ requested`.
- Filter tanggal opsional `start_date`/`end_date` dari halaman dipersempit ke
  dalam rentang sesi.
- Selalu `p.deleted_at IS NULL`, `p.is_locked = 0`.
- Rentang tanggal untuk `loadAuditFacts` = rentang sesi audit (bukan hanya
  filter halaman), supaya roster/holiday/cuti tetap terbaca.

### 1. `tidak_lengkap` — Lengkapi Tidak Lengkap

Kandidat: tepat satu dari `check_in` / `check_out` bernilai NULL.

- `check_in` NULL dan jadwal masuk tersedia → `check_in = tanggal + jadwal masuk`.
- `check_out` NULL dan jadwal keluar tersedia → `check_out = tanggal + jadwal keluar`.
- Jadwal diambil dari `att_prepares.schedule_in/schedule_out`; bila kolom itu
  kosong (belum terisi untuk periode berjalan), dipakai roster/shift yang sudah
  dimuat audit (`sch_employee_shift_rosters` + `sch_shifts`). Nilai `00:00:00`
  dianggap kosong.
- Bila jadwal sisi yang dibutuhkan kosong/tidak valid → baris dilewati dan
  **tidak** dihitung sebagai cocok.
- Setelah jam diisi, baris dievaluasi ulang dengan `buildAuditContext` +
  `auditEvaluate` (baris di memori memakai jam baru) lalu ditulis lewat
  `writeAuditDecision`. Hasilnya bisa `lengkap`, `over_hour`, `under_hour`,
  atau `perhatian` (mis. hari Minggu) — sesuai aturan audit yang berlaku.
- Hitungan `matched` = jumlah baris yang benar-benar punya jadwal pengganti.

### 2. `perhatian` — Lengkapi Perhatian

Kandidat:

- `review_status = 'perhatian'`
- `status = 'absent'`
- bukan hari Minggu (`isSundayStr(date)` atau roster `IsSun`)
- tanggal bukan hari libur (`facts.holidayDates`)
- tidak ada catatan cuti/izin (`facts.leaveDayMap` untuk karyawan|tanggal)

Aksi: `review_status = 'lengkap'` (status sudah `absent`).

### 3. `over_hour` — Lengkapi Over Hour

Kandidat: `review_status = 'over_hour'` dan durasi `check_out − check_in`
(memakai `auditDurationMinutes`, aturan overnight +24 jam) **< 15 jam**.
Batas 15 jam itu sendiri tidak cocok. Durasi NULL tidak cocok.

Aksi: `review_status = 'lengkap'`.

### 4. `under_hour` — Lengkapi Under Hour

Kandidat: `review_status = 'under_hour'` dan durasi **> 6 jam**. Tepat 6 jam
tidak cocok. Durasi NULL tidak cocok.

Aksi: `review_status = 'lengkap'`.

## API

Ditambahkan di grup **ATTENDANCE AUDIT**:

```
GET  /api/v1/attendance/audit/{auditId}/bulk/preview?action=<action>&start_date=&end_date=
     izin: view attendances
     → 200 { action, label, description, matched }

POST /api/v1/attendance/audit/{auditId}/bulk
     izin: edit attendances
     body: { action, start_date?, end_date? }
     → 200 { success: true, message: "...", data: { matched, updated } }
```

- `action` divalidasi terhadap empat nilai di atas; nilai lain → 422.
- Sesi audit tidak dikenal dan fallback tidak lengkap → 422 (sama dengan
  `auditResults`).
- Pesan sukses: `"Lengkapi <label> selesai. N baris diperbarui dari M baris cocok."`

## Perubahan backend

File baru `internal/modules/attendance/audit_bulk.go`:

- Konstanta aksi dan ambang:
  `auditBulkOverHourCeilingMinutes = 15 * 60`,
  `auditBulkUnderHourFloorMinutes = 6 * 60`.
- `auditBulkScope` (work base, periode, rentang, ids) dan
  `resolveAuditBulkScope(r, auditID)`; `auditResults` direfaktor agar memakai
  resolver yang sama agar lingkup tidak melenceng.
- Predikat murni per aksi (mudah dites tanpa DB), mis.
  `auditBulkMatch(action, p, facts) (bool, reason)`.
- `runAuditBulk(action, scope, apply bool) (matched, updated int)`:
  memuat baris kandidat, menilai predikat, dan bila `apply` menulis perubahan.
- Handler `auditBulkPreview` dan `auditBulkApply`.

`internal/modules/attendance/module.go`: daftarkan dua route di atas.

## Perubahan frontend

`web/src/Pages/Admin/Attendance/Audit/Index.vue`:

- Daftar `BULK_ACTIONS` (action, label, deskripsi singkat).
- Baris tombol **Lengkapi:** di bawah judul halaman (hanya saat sesi audit ada
  dan tidak kedaluwarsa), satu tombol per aksi memakai komponen `Dropdown.vue`.
- Saat dropdown dibuka → `GET …/bulk/preview` menampilkan jumlah baris;
  isi dropdown: judul **Lengkapi {label}**, deskripsi aturan, jumlah cocok,
  dan tombol **Terapkan ke N baris** (nonaktif saat N = 0 / sedang menyimpan).
- Terapkan → `confirm(...)` → `POST …/bulk` → notifikasi sukses → muat ulang
  `results` + `status` (pola `reloadAfterSave`).
- Error ditampilkan di dalam dropdown; tombol Muat Ulang tetap bekerja.

## Tes

- `internal/modules/attendance/audit_bulk_test.go` — tes tabel untuk predikat
  murni:
  - `tidak_lengkap`: hanya check-in, hanya check-out, lengkap, jadwal kosong.
  - `perhatian`: hari kerja cocok; Minggu, hari libur, dan cuti/izin ditolak;
    status non-absent ditolak.
  - `over_hour`: 14:59 cocok, tepat 15 jam ditolak, di atas 15 jam ditolak.
  - `under_hour`: 6:01 cocok, tepat 6 jam ditolak, di bawah 6 jam ditolak.
- `go test ./internal/modules/attendance/`
- `go build ./...`
- `cd web && npm run build`

## Verifikasi manual

1. Jalankan Audit Kehadiran untuk satu periode.
2. Buka halaman hasil; catat angka kartu ringkasan.
3. Buka tiap dropdown dan bandingkan jumlah cocok dengan daftar terfilter
   (`review_status` sama).
4. Terapkan salah satu aksi; pastikan baris yang berubah hilang dari daftar,
   kartu ringkasan ikut berubah, dan baris terkunci tidak tersentuh.
