# Rencana Perbaikan Manual Sync

**Tanggal:** 2026-11-29
**Cakupan:** `/admin/attendance/manual-sync` — fetch, save, dan temuan review sebelumnya.

---

## 0. Status saat ini

| Hal | Status |
|---|---|
| Jalur lama `GET /manual-sync/data?mode=fetch` | **Sudah dihapus** (kode, helper, dan sisa `mode` di frontend). |
| Verifikasi penghapusan | `go build ./...`, `go vet`, `go test ./internal/modules/attendance/`, `npm run build` — lolos. |
| Duplikat roster di data | **Tidak ada**: `preparekrj` 43.419 baris, `kusmajalengka` 30.318, `hris_go` 65.738 — 0 grup duplikat. |
| Skema roster | Index `(employee_id, date)` **non-unique** → duplikat masih mungkin terjadi. |
| Skema `att_manual_detect` | Punya **unique key `uq_att_md_employee_date`** `(employee_id, date)`. |
| Single save (backend) | **Terbukti bekerja** lewat integration test: `manual:HH:MM` dan ID log numerik sama-sama tersimpan (HTTP 200). |
| Single save (UI) | **Tidak bisa direproduksi** di instance 8090 dan 8099: tombol enabled, tidak tertutup, klik → POST 200 + banner "1 record disimpan". |

### Bukti single save (hasil test sementara terhadap DB dev)

```
manual: http=200 {"errors":[],"message":"1 record disimpan.","saved":1,"success":true}
manual: db in=2099-01-01 08:00:00 out=2099-01-01 17:00:00 status=lengkap
logid : http=200 {"errors":[],"message":"1 record disimpan.","saved":1,"success":true}
logid : db in=2026-01-25 05:41:00 out=NULL status=perhatian
```

Kesimpulan: `manualSyncSave` menerima `manual:HH:MM` maupun ID log numerik, menulis ke DB, dan mengembalikan
`success: true`. Jadi bug "single save tidak jalan" **bukan** di handler Go.

---

## A. Masalah roster duplikat (pilih satu)

**Keputusan:** Opsi 1 dipilih (2026-11-29).

Konteks: `fetchManualSync` mengiterasi setiap baris roster tanpa men-collapse `(employee_id, date)` dan tidak
menyegarkan map `existing` setelah menulis. Selama data masih bersih, ini tidak terasa. Kalau duplikat muncul
(mis. dua request generate/import bersamaan), fetch bisa mencoba INSERT dua kali; karena `att_manual_detect`
punya unique key, INSERT kedua gagal dan error-nya ditelan — hitungan "N record baru" menjadi bohong.

### Opsi 1 — Dedup di fetch (tanpa migrasi)

- Kelompokkan roster per `employee|date`, pilih satu dengan `pickRoster` (sudah ada di
  `internal/modules/attendance/util.go`).
- Perbarui map `existing` setiap kali INSERT/UPDATE berhasil.
- Ubah `roster_days` di `manualSyncEmployees` menjadi `COUNT(DISTINCT date)`.
- **Risiko:** rendah. **Migrasi:** tidak ada. **Menutup:** efek duplikat pada fetch, bukan penyebabnya.
- **Cocok kalau:** ingin perbaikan cepat dan aman.

### Opsi 2 — Unique index di `sch_employee_shift_rosters`

- Tambah `UNIQUE (employee_id, date)` (dengan mempertimbangkan `deleted_at`; MySQL menganggap NULL berbeda,
  jadi soft-delete + insert ulang bisa konflik).
- Tangani error duplicate di jalur tulis (generate/import/override) agar menjadi update atau pesan jelas.
- **Risiko:** sedang — perlu memastikan tidak ada penulis lain (aplikasi lama) dan tidak ada soft-delete roster.
- **Migrasi:** ya. **Menutup:** akar penyebab di level DB.

### Opsi 3 — Opsi 1 + Opsi 2 (defense in depth)

- **Risiko:** sedang. **Migrasi:** ya. **Cocok kalau:** ingin tuntas dan siap untuk concurrency.

**Rekomendasi:** mulai dari **Opsi 1**. Opsi 2 menyusul setelah dipastikan tidak ada penulis lain ke tabel roster.

---

## B. Bug "single save tidak jalan"

### B1. Fakta hasil reproduksi

- Handler backend lolos test (di atas).
- Reproduksi UI lewat CDP pada **dua instance**:
  - `http://127.0.0.1:8090` (`D:\hris-goserver`, repo ini),
  - `http://127.0.0.1:8099` (`D:\preparekrj`, salinan repo lain).

  Pada keduanya: tombol Save per baris **enabled**, tidak tertutup elemen lain, klik mengirim
  `POST /manual-sync/save` (`mode: single`) dan menerima **HTTP 200**; banner "1 record disimpan" muncul.
- Ada instance ketiga di `http://127.0.0.1:8091` (`D:\hrisserver\api\server.exe`) yang memakai WEB_DIR
  berbeda dan bundle frontend minimal (tanpa chunk ManualSync). Pastikan instance mana yang diuji.
- Akun di DB: beberapa peran punya `view attendances` tetapi **tidak** punya `sync attendances`
  (HR Assistant, HR Branch, HR Branch Assistant, Manajemen). Untuk akun itu semua aksi tulis akan 403.
- Halaman **tidak** menyembunyikan/menonaktifkan tombol aksi berdasarkan izin, dan banner hasil berada di
  atas halaman sehingga bisa tidak terlihat saat pengguna sedang scroll di tabel.

### B2. Hipotesis yang tersisa

1. **Bundle lama / cache browser** — `web/dist` baru dibangun 2026-11-29 16:48; halaman yang masih terbuka
   bisa menjalankan chunk lama. Uji ulang dengan hard refresh (Ctrl+Shift+R).
2. **Instance yang berbeda** — pastikan URL yang diuji 8090/8099/8091 dan folder deployment-nya.
3. **Akun tanpa `sync attendances`** — cek `GET /api/user` atau banner 403.
4. **Banner di luar viewport** — simpan terjadi tetapi pesan tidak terlihat.

### B3. Data yang masih dibutuhkan bila masih gagal

1. URL/port dan folder instance yang dipakai.
2. Status HTTP + body di Network untuk `POST /manual-sync/save` saat klik.
3. Pesan console (jika ada).
4. Akun/peran yang dipakai.

### B4. Rencana berdasarkan penyebab

| Penyebab | Perbaikan |
|---|---|
| 403 karena akun tanpa `sync attendances` | Gunakan `usePermissionStore`; sembunyikan/disable tombol tulis dan tampilkan pesan izin. (Perbaikan UI, bukan menambah izin.) |
| Ada error JS sebelum request | Perbaiki handler; tambahkan penanganan error yang terlihat. |
| ID record basi / "record tidak ditemukan" | Muat ulang data sebelum save atau tampilkan pesan yang jelas. |
| Data tersimpan tetapi UI tidak berubah | Perbaiki pembaruan status lokal / snapshot `_initial`. |

### B5. Regression test

Tambahkan test permanen (pola `HRIS_ATT_IT=1` + baris scratch, seperti test sementara yang dipakai saat
investigasi) untuk dua bentuk payload: `manual:HH:MM` dan ID log numerik.

---

## C. Temuan review sebelumnya

| # | Temuan | Status | Rencana |
|---|---|---|---|
| 1 | GET data tanpa `mode` menulis data dengan izin view | **Selesai** | Jalur lama dihapus. |
| 2 | Roster duplikat → fetch tidak dedup | Laten (data bersih) | Lihat Bagian A. |
| 3 | Error INSERT/UPDATE ditelan, counter tetap naik | Terbuka | Cek `Exec` error/rows-affected; hitung `failed`; laporkan di response. |
| 4 | Jendela deteksi saat fetch ≠ saat tampil | Terbuka | Simpan `window`/`overnight` di `time_scan_result`, atau join shift untuk `external_code` + pakai `employee_type` yang sama. |
| 5 | Dua detektor berbeda | Berkurang | Jalur GET sudah dihapus; putuskan apakah `detectionServiceDetect` perlu memakai jendela check-in/out shift dan aturan FLEX-SHIFT hari libur. |
| 6 | Perubahan belum disimpan hilang saat reload/tab | Terbuka | Alirkan `displayData`, watcher tab, dan reload pasca-fetch lewat `confirmDiscardUnsaved`. |
| 7 | Jam manual shift malam ditempel ke tanggal record | Terbuka | Tambah satu hari bila shift overnight dan jam manual < jam masuk. |
| 8 | `created_at`/`created_by` INSERT, `work_pattern_type` mentah, race pencarian modal | Terbuka (kecil) | Perbaiki saat menyentuh file terkait. |

Catatan: temuan #1 pada review awal (GET mode fetch) sudah tidak berlaku. Temuan #7 (pencocokan NIP vs
`employee_code` di GET mode fetch) ikut hilang bersama jalur lama.

---

## D. Urutan eksekusi yang disarankan

1. **Konfirmasi gejala single save** (Bagian B2) — tanpa ini, perbaikan akan menebak.
2. Perbaiki single save sesuai penyebab + tambahkan regression test.
3. Terapkan Opsi yang dipilih pada Bagian A.
4. Tutup #3 (error DB) karena berkaitan langsung dengan Opsi 1/2.
5. Tutup #6 (kehilangan perubahan belum disimpan).
6. Tutup #7 lalu #4.
7. Rapikan #8.

## E. Verifikasi setiap langkah

- `go build ./...`
- `go vet ./internal/modules/attendance/`
- `go test ./internal/modules/attendance/ -count=1`
- `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run 'ManualSync' -v` (test baru)
- `npm --prefix web run build`
- Uji UI: fetch → ubah radio → Save per baris → muat ulang → nilai tetap; lalu ulangi dengan Save Halaman Ini.

---

## F. Status implementasi (2026-11-29)

Semua item A–C sudah dikerjakan inline.

- **Opsi 1** — `collapseRostersByEmployeeDate` (pilih satu roster per karyawan+tanggal dengan
  `pickRoster`), map `existing` disegarkan setelah update, `roster_days` memakai `COUNT(DISTINCT date)`.
- **#3** — `updateManualDetect` mengembalikan error; INSERT/UPDATE fetch yang gagal dihitung sebagai
  `failed`; response `success=false` dan pesan menyebut jumlah gagal. Modal Fetch kini menahan modal
  terbuka bila `success=false`.
- **#4** — fetch menyimpan `detection_window {start,end,overnight}` di `time_scan_result`; display
  memakainya dan hanya jatuh ke fallback untuk baris lama. Window dianggap overnight bila window
  konfigurasi **atau** shift-nya overnight, sehingga log dini hari tidak dibuang.
- **#5** — fetch memakai `detectForPattern` (jendela check-in/out shift + aturan FLEX-SHIFT hari
  libur/Minggu) dengan `detectionServiceDetect` sebagai fallback untuk shift yang jendelanya tidak lengkap.
- **#6** — guard konfirmasi pada `displayData`, `openFetchModal`, perubahan `?tab=` (route update), dan
  pengembalian tab tampilan bila dibatalkan.
- **#7** — check-out manual pada shift overnight yang lebih kecil dari check-in/jam mulai digeser ke hari
  berikutnya (`adjustOvernightManualCheckOut`).
- **#8** — INSERT mengisi `created_at`/`created_by`; `work_pattern_type` memakai `roster.pattern()`;
  pencarian karyawan di modal memakai urutan request (`loadSeq`) agar respons lama tidak menimpa.
- **Single save** — tombol aksi dibatasi izin `sync attendances`, banner digulirkan ke viewport, dan
  regression test save ditambahkan.

### Insiden

- Saat menguji manual, `GET /manual-sync/data` tanpa `mode` dikirim ke server lama yang masih berjalan di
  `:8090`. Binary lama menjalankan jalur fetch yang sudah dihapus dan menulis ke DB aplikasi
  (`preparekrj`): 0 inserted, 6659 updated, 564 skipped. Tidak ada backup untuk mengembalikannya; operasi
  itu hanya mengisi jam yang kosong dan menghitung ulang status, serta melewati baris `lengkap`.
- Server `:8090` masih menjalankan binary lama. Perlu rebuild/restart agar perbaikan aktif.

### Verifikasi

- `go build ./...` — lolos.
- `go vet ./internal/modules/attendance/` — lolos.
- `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -count=1` — `ok`.
- `npm --prefix web run build` — sukses.
- Smoke UI (CDP, server baru di `:8092`): Save per baris → POST 200 + banner; guard perubahan belum
  disimpan → dialog muncul, Batal mempertahankan pilihan, Ya membuang dan memuat ulang.

---

## G. Redesign deteksi Manual Sync (2026-11-30)

Perubahan sesuai keputusan pemilik:

1. **Urutan data**: untuk setiap karyawan+tanggal roster, ambil semua scan pada tanggal itu
   apa adanya dari `att_raw_logs` (tanpa filter jendela, tanpa spill) → `raw_logs`.
2. **Jendela deteksi dari Pengaturan → Deteksi**: `employee_type` diambil dari
   `employee → work_patterns`; keluarga shift dari `employee → shift → external_code`
   (`konstanta`). Tidak lagi memakai jendela `check_in_start/end` milik shift.
3. **`window_logs`**: subset `raw_logs` yang jatuh di dalam jendela; bila jendela overnight,
   ikut mengambil scan dini hari tanggal berikutnya.
4. **Deteksi**: IN = scan di `window_logs` terdekat dengan `work_hour_start`; OUT = scan setelah IN
   terdekat dengan `work_hour_end` (+1 hari untuk shift overnight). Aturan khusus FLEX-SHIFT
   hari libur **tidak** dipakai lagi di Manual Sync.
5. **Penyimpanan**: `time_scan_result` berisi `raw_logs`, `window_logs`, `auto_detect`, dan
   `detection_window`. Baris baru tidak menulis `all_logs`; layar tampil memakai `window_logs`
   dan jatuh ke `all_logs` hanya untuk baris lama.
6. **Tabel**: radio jam scan memakai `window_logs`; `raw_logs` tersedia di API dan ditampilkan
   sebagai detail "Raw scan (N)" untuk audit.

**Catatan data lama**: baris `att_manual_detect` yang sudah ada tetap memakai `all_logs` sampai
di-fetch ulang. Fetch ulang pada rentang tersebut akan menulis `raw_logs`/`window_logs`.

**Verifikasi**: `TestDetectWithinWindow`, `TestFetchManualSyncCollapsesDuplicateRosters`,
`TestFetchManualSyncKeepsNextDayLogForOvernightShift` (termasuk cek endpoint tampil), dan
seluruh suite attendance lolos; `npm run build` sukses.
