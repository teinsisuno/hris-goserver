# Laporan Analisis Bug — Modul Pengelolaan Cuti

**Aplikasi:** HRIS GoServer (Go + Vue 3)
**Tanggal analisis:** 4 Desember 2026
**Lingkup:** Menu Admin → **Pengelolaan Cuti** (7 submenu sidebar) dan **Pengaturan Cuti** (Data Master)
**Metode:** pembacaan kode statis pada `internal/modules/leave`, halaman `web/src/Pages/Admin/Leave`, komponen tabel/form, serta pencocokan kontrak API dengan pemakaian frontend. `go build ./...` berhasil; modul cuti tidak memiliki satu pun berkas `_test.go`, sehingga tidak ada regression test yang menangkap temuan di bawah.

> Catatan: laporan ini adalah hasil review kode, bukan hasil uji beban atau uji data produksi. Temuan yang ditandai **“terbukti di kode”** bersifat deterministik (alur pasti gagal), sedangkan temuan lain bergantung pada data/permission/konfigurasi.

---

## 1. Ringkasan Eksekutif

Ditemukan **43 temuan**: **16 Tinggi**, **19 Sedang**, **8 Rendah**.

| Tingkat | Jumlah | Makna |
|---|---:|---|
| **Tinggi** | 16 | Fitur inti gagal total, atau integritas saldo/jadwal bisa salah tanpa peringatan. Perbaiki sebelum modul dipakai luas. |
| **Sedang** | 19 | Fitur berjalan tetapi hasilnya menyesatkan, tidak konsisten, atau hanya aman pada kondisi tertentu. |
| **Rendah** | 8 | Cacat tampilan/UX, keterbatasan performa, atau utang teknis yang belum berdampak langsung. |

### 1.1 Sepuluh temuan paling mendesak

| Peringkat | ID | Temuan | Submenu | Tingkat |
|---:|---|---|---|---|
| 1 | X-01 | Bulk approve/reject/cancel mengirim objek baris, bukan ID — semua item gagal | Pengajuan, Pembatalan | Tinggi |
| 2 | G-01 | Tombol **Hapus Periode** memanggil `api.delete` yang tidak ada — selalu gagal | Generate | Tinggi |
| 3 | T-01 | **Tambah Tipe Cuti** selalu ditolak 422 karena field wajib tidak dikirim | Pengaturan | Tinggi |
| 4 | T-02 | **Tambah Kebijakan** selalu ditolak 422 karena field wajib tidak dikirim | Pengaturan | Tinggi |
| 5 | G-03 | Periode bisa diubah menjadi `closed` lewat form edit, melewati carry forward/expiry | Generate, Pengaturan | Tinggi |
| 6 | X-02 | `Ledger.Post` menelan semua error insert — saldo bisa “sukses” tanpa jurnal | Saldo, Generate, Rekap | Tinggi |
| 7 | X-03 | Approve/Cancel/Import tetap bisa mengubah saldo pada periode yang sudah ditutup | Pengajuan, Pembatalan, Rekap | Tinggi |
| 8 | P-03 | Validasi periode bolong: rentang yang sebagian di luar periode tetap lolos | Pengajuan | Tinggi |
| 9 | P-02 | Aturan lampiran hanya percaya `has_attachment` dari klien — bisa dilewati | Pengajuan | Tinggi |
| 10 | C-01 | Daftar Pembatalan memfilter status **setelah** pagination — baris bisa hilang/“kosong” | Pembatalan | Tinggi |

Dua temuan Tinggi lain yang mudah terlewat: **P-01** (pengajuan mandiri karyawan selalu gagal karena `employee_id` tidak pernah tersedia di frontend) dan **K-01** (kalender menandai Sabtu sebagai akhir pekan, padahal resolver dan laporan kehadiran menganggap Sabtu hari kerja). Per 4 Desember 2026, **P-01 sudah ditutup** dengan menghapus jalur pengajuan mandiri (lihat catatan status di Bagian 4).

### 1.2 Peta submenu dan jumlah temuan

| No | Submenu sidebar | Route | Jumlah |
|---:|---|---|---:|
| — | *Lintas submenu (fondasi backend)* | — | 6 |
| 1 | Generate Cuti Tahunan | `/admin/leave/generate` | 6 |
| 2 | Pengajuan Cuti | `/admin/leave/requests` | 10 |
| 3 | Pembatalan Cuti | `/admin/leave/cancellations` | 3 |
| 4 | Saldo Cuti | `/admin/leave/balances` | 4 |
| 5 | Rekap Cuti | `/admin/leave/recap` | 3 |
| 6 | Kalender Cuti | `/admin/leave/calendar` | 4 |
| 7 | Riwayat Mutasi Cuti | `/admin/leave/ledger` | 3 |
| — | Pengaturan Cuti (Data Master) | `/admin/leave/settings` | 4 |

---

## 2. Temuan Lintas Submenu

Temuan di bagian ini berada di service/helper bersama. Dampaknya muncul di beberapa submenu sekaligus, jadi diperbaiki sekali di fondasi.

### X-01 — Bulk action mengirim objek baris, bukan ID · **Tinggi**

**Lokasi:**
- `web/src/Components/Table/DataTable.vue:269-287` — `toggleAll`/`toggleItem` meng-emit salinan objek baris (`{ ...item }`).
- `web/src/Pages/Admin/Leave/Requests.vue:1192-1199` dan `1208-1230` — payload `{ ids: selectedIds.value }`.
- `web/src/Pages/Admin/Leave/Cancellations.vue:334-341` — payload yang sama.
- `internal/modules/leave/handlers_requests.go:535-547` — `asInt64(item)` dipanggil pada elemen `map[string]any`, selalu gagal.

**Akar masalah:** `DataTable` mengirim array objek, sedangkan backend mengharapkan array angka. `asInt64` hanya mengenal `float64`, `json.Number`, `int`, `int64`, dan `string`; objek langsung jatuh ke `failed` dengan pesan “Data tidak ditemukan.”

**Dampak:** Tombol **Setujui N Pengajuan**, **Tolak N Pengajuan**, dan **Batalkan N Pengajuan** selalu menghasilkan `success_count: 0` dan seluruh item masuk daftar gagal. Dari sisi pengguna, aksi massal tidak pernah berfungsi; hanya aksi satu-per-satu yang berhasil. Karena pesannya “0 pengajuan disetujui, N gagal”, sering disalahartikan sebagai masalah data, bukan masalah payload.

**Perbaikan:** Sebelum POST, petakan `selectedIds.value.map((item) => item.id)`, atau ubah `DataTable` agar meng-emit ID melalui prop `itemKey`. Tambahkan validasi backend yang menolak `ids` non-numerik dengan pesan 422 yang jelas.

---

### X-02 — `Ledger.Post` menelan seluruh error insert · **Tinggi**

**Lokasi:** `internal/modules/leave/ledger.go:77-107` (khususnya `95-98`).

**Akar masalah:**
```go
if res.Error != nil {
    // Unique key race — the other writer already recorded it.
    return nil
}
```
Semua error diperlakukan sebagai “duplikat idempotency”. Padahal error bisa berupa kolom wajib kosong, foreign key, koneksi putus, atau constraint lain.

**Dampak:** Pemanggil menganggap entri berhasil/sudah ada. Akibatnya:
- `AccrualService.Seed` (`accrual.go:102-107`) menghitung karyawan sebagai “dilewati” meski jatah tidak pernah tersimpan.
- `PeriodService.Close` (`periods.go:131-144`) melaporkan carry forward/expiry padahal jurnal gagal ditulis.
- `storeAdjustment` (`handlers_balances.go:276-284`) menjawab 201 dengan data kosong.
Saldo bisa terlihat “berhasil dikalibrasi” tetapi ledger tidak berubah.

**Perbaikan:** Ubah `Post` menjadi `(*EmployeeLeave, error)`. Hanya telan error yang benar-benar duplicate-key (mis. `1062`); error lain dikembalikan dan transaksi dibatalkan. Pemanggil wajib memeriksa error dan menggagalkan keseluruhan operasi.

---

### X-03 — Periode `closed` masih bisa diubah lewat Approve/Cancel/Import · **Tinggi**

**Lokasi:**
- `internal/modules/leave/requests.go:197-227` (`Approve`), `246-270` (`Cancel`), `323-408` (`ApproveChange`).
- `internal/modules/leave/requests.go:443-445` (`ImportApproved` hanya memeriksa `period.covers`).
- `internal/modules/leave/import.go:389-402` (`periodFor` memuat periode apa pun, termasuk closed).
- `internal/modules/leave/handlers_settings.go:429-462` (status `closed` bisa diset lewat PUT).

**Akar masalah:** Hanya `Submit` yang memakai `PeriodService.Resolve`, dan `Resolve` menolak periode closed. Jalur keputusan (approve/reject/cancel/change) dan import tidak memeriksa `period.isClosed()`.

**Dampak:** Setelah Rekap menutup periode, pengajuan pending yang masih ada tetap bisa disetujui; pemakaian cuti kemudian diposting ke periode yang sudah ditutup dan sudah di-expire. Saldo historis berubah setelah laporan ditutup. Pembatalan cuti lama juga bisa mengkredit saldo ke periode closed. Ini merusak rekonsiliasi payroll dan audit.

**Perbaikan:** Tambahkan guard `if period.isClosed() { tolak }` pada seluruh transisi status dan import. Ubah `updatePeriod` agar **tidak** menerima transisi ke `closed`; satu-satunya jalan menutup periode adalah `Close` (yang menjalankan carry forward/expiry). Untuk koreksi darurat, sediakan mekanisme “reopen” yang eksplisit dan ber-audit.

---

### X-04 — Scoping kepemilikan tidak konsisten pada endpoint baca · **Sedang**

**Lokasi:**
- `internal/modules/leave/handlers_balances.go:150-193` (`employeeBalance`) — tanpa cek `isHrViewer`.
- `internal/modules/leave/handlers_balances.go:113-148` (`balances`) — mengembalikan saldo seluruh karyawan tanpa cek HR.
- `internal/modules/leave/handlers_misc.go:184-257` (`calendar`) — menampilkan cuti seluruh perusahaan.
- `internal/modules/leave/handlers_documents.go:29-34` (`indexDocuments`) — hanya memeriksa request ada.
- `internal/modules/leave/print.go:145-157` (`printForm`) — tanpa cek pemilik/HR.

**Akar masalah:** `showRequest` (`handlers_requests.go:260-266`) dan `ledgerHistory` (`handlers_balances.go:220-226`) sudah memakai `isHrViewer`, tetapi endpoint lain tidak. Pola pengamanannya tidak seragam.

**Dampak:** Pemegang `view leave` dapat membaca saldo, kalender, dokumen pendukung, dan formulir cetak karyawan lain, termasuk dokumen cuti sakit. Kalender membocorkan siapa cuti kapan.

**Perbaikan:** Terapkan helper scoping yang sama pada semua endpoint baca: HR/approver boleh lintas karyawan; selain itu batasi ke `viewerEmployeeID`. Untuk `calendar`, sediakan mode “saya” dan “tim”; mode perusahaan hanya untuk HR.

---

### X-05 — `isHrViewer` membuka semua data saat self-service dimatikan · **Sedang**

**Lokasi:** `internal/modules/leave/handler.go:171-180`.

**Akar masalah:**
```go
if u.Can("approve leave") || u.Can("manage leave") { return true }
return !h.settings().Bool("self_service_enabled")
```
Jika `self_service_enabled = false` (default), **semua** pemegang `view leave` dianggap HR viewer.

**Dampak:** Karyawan yang hanya punya `view leave` dapat melihat seluruh pengajuan, saldo, dan dokumen rekan kerja. Pengaturan “self service mati” seharusnya berarti “pengajuan dibuat HR”, bukan “semua orang boleh melihat semua data”.

**Perbaikan:** Jangan gunakan setting modul sebagai penentu akses data. Tambahkan permission eksplisit, misalnya `view all leave`, atau tetap batasi ke `viewerEmployeeID` kecuali pengguna punya `approve leave`/`manage leave`/`view all leave`.

**Status (4 Desember 2026): selesai — penentu akses dipindah ke permission.**
- `internal/modules/leave/settings.go:18-20` — setting `self_service_enabled` dihapus dari `settingDefs`. Setting ini tidak lagi tampil di Pengaturan Cuti dan tidak lagi dibaca kode mana pun.
- `internal/modules/leave/handler.go:170-180` — `isHrViewer` sekarang murni berbasis permission: `view leave` / `approve leave` / `manage leave`.
- Konsekuensi yang diterima secara sadar: pemegang `view leave` saja tetap melihat data seluruh karyawan — sama seperti perilaku default lama — tetapi penetapnya kini permission, bukan setting modul, sehingga tidak bisa berubah lewat halaman Pengaturan. Scoping `viewerEmployeeID` di `handlers_requests.go:96,260,594` dan `handlers_balances.go:220` dibiarkan tersedia bila nanti dibutuhkan.
- Baris lama `system_settings` (`group = 'leave'`, `key = 'self_service_enabled'`) pada instance yang sudah berjalan kini diabaikan; boleh dihapus manual.

---

### X-06 — Permission tombol tidak selaras dengan permission API · **Sedang**

**Lokasi:**
- `web/src/router/index.js:413-420` — route `leave.settings` = `manage leave settings`; route `leave.generate` = `generate leave quota`; route `leave.recap` = `view leave`.
- `internal/modules/leave/module.go:22-31` — CRUD tipe cuti = `manage leave types`; CRUD kebijakan/periode = `manage leave settings`.
- `web/src/Pages/Admin/Leave/Requests.vue:789-792` — `isHrOrAdmin = auth.can('manage leave')`, padahal approve = `approve leave`.
- `web/src/Pages/Admin/Leave/Recap.vue:66-75` — tombol tutup periode tidak dicek `manage leave settings`.
- `web/src/Pages/Admin/Leave/Generate.vue:163-191` — tombol tambah/edit/hapus periode tidak dicek `manage leave settings`.

**Dampak:** Pengguna dengan `approve leave` tetapi tanpa `manage leave` tidak melihat tombol Setujui/Tolak. Pengguna `manage leave settings` tanpa `manage leave types` bisa membuka Pengaturan dan gagal saat menyimpan tipe. Pengguna `view leave` melihat tombol tutup periode dan mendapat 403. Hak akses yang seharusnya terpisah menjadi tidak dapat dipakai sesuai desain.

**Perbaikan:** Samakan sumber kebenaran: route guard, visibilitas tombol, dan `RequirePermission` di API harus memakai permission yang sama. Untuk aksi gabungan, gunakan `auth.canAny([...])` atau pisahkan tombol per permission.

---

## 3. Generate Cuti Tahunan

Submenu ini menangani penyemaian kuota dan siklus hidup periode. Mayoritas temuan berdampak pada saldo seluruh karyawan.

| ID | Temuan | Tingkat |
|---|---|---|
| G-01 | Hapus Periode memakai `api.delete` yang tidak ada | Tinggi |
| G-02 | `Seed` menelan error transaksi | Tinggi |
| G-03 | Tutup periode lewat edit status melewati carry forward/expiry | Tinggi |
| G-04 | Carry forward manual dan expiry bawaan tidak berfungsi | Tinggi |
| G-05 | Saldo negatif ter-debit dua kali saat periode ditutup | Sedang |
| G-06 | Pratinjau/konfirmasi salah menandai karyawan yang sudah punya jatah | Rendah |

### G-01 — Tombol Hapus Periode selalu gagal · **Tinggi · terbukti di kode**

**Lokasi:** `web/src/Pages/Admin/Leave/Generate.vue:448-456`; `web/src/composables/useApi.js:62-69`.

**Akar masalah:** `useApi()` mengembalikan `{ get, post, put, patch, destroy, api }`. Tidak ada metode `delete`. Baris `await api.delete(...)` melempar `TypeError: api.delete is not a function`, lalu ditangkap `catch` dan ditampilkan sebagai “Gagal menghapus periode.”

**Dampak:** Admin tidak bisa menghapus periode dari halaman Generate. Satu-satunya jalan adalah halaman Pengaturan Cuti (yang memakai `api.destroy`). Bug yang sama ada di `web/src/Pages/Supervisor/Leave/Generate.vue:330`.

**Perbaikan:** Ganti dengan `api.destroy(...)` atau tambahkan alias `delete` di `useApi`. Tambahkan unit test kecil untuk memastikan semua pemanggil memakai nama metode yang tersedia.

### G-02 — `Seed` menelan error transaksi · **Tinggi**

**Lokasi:** `internal/modules/leave/accrual.go:53-82` (khususnya `74`).

**Akar masalah:** Hasil `a.db.Transaction(...)` dibuang (`_ = err`). Variabel `seeded`, `days`, dan `skipped` dihitung di dalam closure, lalu tetap dipakai untuk menyusun respons meskipun transaksi rollback.

**Dampak:** Jika satu karyawan gagal disemai (constraint, koneksi, data kotor), seluruh transaksi rollback tetapi UI menerima pesan “Kuota disemai untuk N karyawan”. `is_generated` juga tidak berubah, sehingga admin mengulang dan melihat hasil yang membingungkan.

**Perbaikan:** Kembalikan error dari `Seed`, batalkan respons sukses bila transaksi gagal, dan hitung ulang statistik hanya setelah commit berhasil.

### G-03 — Tutup periode lewat edit status · **Tinggi**

**Lokasi:** `internal/modules/leave/handlers_settings.go:429-462`; dropdown status di `Generate.vue:205-218` dan `Settings.vue:294-298`.

**Akar masalah:** `validatePeriodBody` menerima `status = closed`, dan `updatePeriod` langsung menyimpannya. Tidak ada pemanggilan `PeriodService.Close`, sehingga carry forward, expiry, dan `closed_at` tidak dijalankan.

**Dampak:** Periode berubah menjadi closed secara permanen tanpa proses akhir periode. Karena `recapPeriod` menolak periode yang sudah closed (`handlers_misc.go:122-125`), admin tidak bisa menjalankan penutupan yang benar setelahnya. Saldo sisa tidak pernah di-expire/di-carry, dan laporan menjadi tidak konsisten. Ini juga bisa terjadi dari halaman Pengaturan Cuti.

**Perbaikan:** Larang `status = closed` pada PUT periode. Sediakan aksi “Tutup Periode” yang memanggil `Close`; form edit hanya boleh mengubah nama, tanggal, dan `is_carry_forward`. Bila perlu koreksi status, gunakan endpoint khusus dengan audit.

### G-04 — Carry forward manual dan expiry bawaan tidak berfungsi · **Tinggi**

**Lokasi:** `internal/modules/leave/periods.go:80`, `119-145`, `192-222`; `internal/modules/leave/settings.go:28-29`.

**Akar masalah:**
1. `auto_carry_forward_on_close = false` membuat `allowance = 0`, lalu seluruh sisa di-expire. Tidak ada endpoint/UI untuk menjalankan carry forward secara manual, meskipun teks setting menjanjikan “HR harus menjalankannya sendiri.”
2. `ExpireStaleCarryForward` tidak pernah dipanggil dari mana pun. `carry_forward_expiry_months` hanya ditulis ke `expires_at`, tetapi tidak ada proses yang membaca `expires_at` untuk menghanguskan sisa bawaan.
3. Setting `expire_carry_forward` juga tidak pernah dibaca.

**Dampak:** Bawaan periode sebelumnya tidak pernah kedaluwarsa sesuai kebijakan; saldo dapat dipakai melewati batas bulan yang dijanjikan. Sebaliknya, mematikan auto carry membuat sisa langsung hangus tanpa alternatif manual.

**Perbaikan:** Tambahkan endpoint/job “Jalankan Carry Forward” dan “Expire Bawaan”, lalu panggil `ExpireStaleCarryForward` dari scheduler atau saat pembukaan halaman Saldo. Hormati `expire_carry_forward`. Jika `auto_carry_forward_on_close = false`, jangan expire otomatis; tunggu aksi manual.

### G-05 — Saldo negatif ter-debit dua kali saat penutupan · **Sedang**

**Lokasi:** `internal/modules/leave/periods.go:137-143`; `ledger.go:116-121`.

**Akar masalah:** Untuk saldo negatif, `remainder = balance - allowance` bernilai negatif. `Ledger.Debit(remainder)` menormalkan nilai negatif menjadi positif lalu memposting `-amount`, sehingga minus bertambah.

**Dampak:** Karyawan dengan saldo minus (misalnya karena `allow_negative_balance` atau koreksi manual) akan menjadi dua kali lebih minus saat periode ditutup.

**Perbaikan:** Tangani saldo negatif secara terpisah: jangan `Debit` nilai negatif; gunakan `Credit` sebesar `-balance` bila kebijakan mengizinkan, atau biarkan dan catat sebagai “saldo minus dibawa” dengan keputusan eksplisit.

### G-06 — Pratinjau/konfirmasi salah menandai karyawan yang sudah punya jatah · **Rendah**

**Lokasi:** `internal/modules/leave/accrual.go:31-34`; `Generate.vue:88-90`, `249`.

**Akar masalah:** `already_seeded` dihitung dari `Balance != 0`. Karyawan yang sudah menerima jatah lalu memakai seluruh jatahnya memiliki saldo 0, sehingga ditandai “Akan disemai”. Konfirmasi juga menjumlahkan seluruh baris sebagai “akan disemai”, padahal karyawan yang sudah punya jatah akan dilewati.

**Dampak:** Jumlah di dialog konfirmasi lebih besar dari yang benar-benar disemai; admin mengira ada kuota baru padahal `generated_count` 0.

**Perbaikan:** Deteksi keberadaan entri accrual dengan `accrualKey(employee, type, period)` (atau query `employee_leaves` transaction_type `accrual`), bukan dari saldo. Pisahkan hitungan “akan disemai” dan “sudah punya jatah” di dialog.

---

## 4. Pengajuan Cuti

Submenu dengan alur paling kompleks: pembuatan, validasi aturan, approval, lampiran, impor, cetak, dan ekspor.

| ID | Temuan | Tingkat |
|---|---|---|
| P-01 | Pengajuan mandiri selalu gagal karena `employee_id` tidak tersedia | Tinggi |
| P-02 | Aturan lampiran percaya `has_attachment` dari klien | Tinggi |
| P-03 | Validasi periode bolong untuk rentang yang sebagian di luar periode | Tinggi |
| P-04 | Approve tidak memvalidasi ulang saldo, tipe aktif, dan lampiran | Tinggi |
| P-05 | Approve memakai jumlah hari lama untuk ledger | Sedang |
| P-06 | Bulk approve mengabaikan konflik | Sedang |
| P-07 | Import bisa menulis ke periode closed dan melewati aturan saldo | Sedang |
| P-08 | Nomor dokumen pada cetak pengajuan pending tidak persisten | Sedang |
| P-09 | Jenis nonaktif tampil, pagination tidak reset, ekspor pay period bolong | Rendah |
| P-10 | Endpoint update/change latent dengan cacat data | Rendah |

### P-01 — Pengajuan mandiri selalu gagal · **Tinggi · terbukti di kode**

**Lokasi:** `internal/auth/handlers.go:141-169` (`AuthResource` tidak memuat `employee_id`); `web/src/Pages/Admin/Leave/Requests.vue:988-1006` (`auth.user?.employee_id`).

**Akar masalah:** Payload `/api/user` hanya berisi `id`, `name`, `email`, `employee_number`, `phone`, `roles`, `permissions`, dan `home_dashboard`. Tidak ada `employee_id`. Di modal, `createForm.employee_id = auth.user?.employee_id || ''` selalu menjadi string kosong. `fetchSisaCuti` juga tidak pernah dipanggil pada jalur non-HR.

**Dampak:** Ketika `self_service_enabled` dinyalakan, karyawan non-HR tidak bisa mengajukan cuti: submit mengirim `employee_id: ""` dan backend menjawab “Karyawan wajib dipilih dan harus valid.” Fitur self-service secara efektif tidak pernah berfungsi.

**Perbaikan:** Tambahkan `employee_id` (hasil join `employees.user_id`) ke `AuthResource`, atau sediakan endpoint `/api/v1/leave/my-employee`. Frontend memakai nilai itu dan menampilkan fallback yang jelas bila akun belum tertaut ke karyawan.

**Status (4 Desember 2026): ditutup dengan menghapus fiturnya, bukan memperbaikinya.**
Keputusan produk: **tidak ada pengajuan mandiri dari karyawan**; seluruh pengajuan diinput pengguna yang berhak (`manage leave`), sesuai gating API di `internal/modules/leave/module.go:42`.
- `web/src/Pages/Admin/Leave/Requests.vue` — tombol **Ajukan Cuti** di-gating `isHrOrAdmin` (`:157-163`); blok “Mengajukan cuti untuk: {nama sendiri}” dihapus sehingga selector karyawan selalu tampil (`:283-292`); `openCreateModal` tidak lagi membaca `auth.user?.employee_id` (`:984`); validasi `employee_id` berlaku untuk semua peran (`:1012`, `:1114`).
- `web/src/Pages/Supervisor/Leave/Requests.vue` — perlakuan sama (`:145`, `:253-261`, `:564`, `:587`).
- `AuthResource` (`internal/auth/handlers.go:141-169`) dan endpoint `/api/v1/leave/my-employee` tidak diperlukan selama self-service tidak ada. Bila fitur ini dihidupkan kembali (mis. aplikasi absensi online), terapkan opsi perbaikan di atas **dan** longgarkan gating `manage leave` pada `POST /api/v1/leave/requests`.
- Verifikasi: `go build ./...`, `go vet ./internal/modules/leave/`, `go test ./internal/modules/leave/`, dan `vite build` lulus.

### P-02 — Aturan lampiran bisa dilewati · **Tinggi · terbukti di kode**

**Lokasi:** `internal/modules/leave/requests.go:61`; `internal/modules/leave/handlers_requests.go:434-436`; `Requests.vue:1043` dan `1144`.

**Akar masalah:** `HasAttachment` diambil mentah dari body (`has_attachment`). `RuleService.AssertAllowed` hanya memeriksa boolean itu. Dokumen baru diunggah **setelah** request dibuat (`uploadPendingFiles`), dan kegagalan unggah hanya menghasilkan toast warning.

**Dampak:** Klien bisa mengirim `has_attachment: true` tanpa file untuk melewati aturan “wajib lampiran”. Pada UI, request tetap tersimpan meski semua unggahan gagal, sehingga HR melihat pengajuan tanpa dokumen pendukung yang diwajibkan. Approval juga tidak memeriksa dokumen.

**Perbaikan:** Jangan percaya flag klien. Saat submit, hitung dokumen yang benar-benar tersimpan (atau ubah alur menjadi unggah lampiran lebih dulu); saat approve, validasi ulang keberadaan dokumen. Bila unggahan gagal, batalkan/rollback request atau tandai sebagai draft yang tidak bisa disetujui.

### P-03 — Validasi periode bolong · **Tinggi · terbukti di kode**

**Lokasi:** `internal/modules/leave/rules.go:106-111`.

**Akar masalah:**
```go
if !period.covers(start.Format("2006-01-02")) && !period.covers(end.Format("2006-01-02")) {
    // violation out_of_period
}
```
Hanya menolak bila **kedua** ujung berada di luar periode. Rentang yang mulai sebelum periode dan berakhir di dalam periode (atau sebaliknya) lolos tanpa pelanggaran.

**Dampak:** Hari cuti di luar periode ikut dihitung dan dibebankan ke periode tersebut (`employee_leaves.leave_period_id`). Contoh: periode 1 Jan–31 Des, pengajuan 28 Des–2 Jan; ujung akhir 2 Jan berada di dalam periode, sehingga pengajuan diterima dan seluruh 6 hari (termasuk 28–31 Des) dibebankan ke periode Jan–Des.

**Perbaikan:** Validasi setiap hari, atau minimal `period.covers(start) && period.covers(end)`. Jika cuti lintas periode memang didukung, pecah pengajuan per periode dan bebankan porsi masing-masing.

### P-04 — Approve tidak memvalidasi ulang kondisi pengajuan · **Tinggi**

**Lokasi:** `internal/modules/leave/requests.go:197-227`; `settleApproval` di `645-659`.

**Akar masalah:** `Approve` hanya memeriksa status pending dan overlap. Tidak ada pemanggilan `AssertAllowed` untuk saldo, tipe cuti aktif, masa kerja, lampiran, atau periode. `PostUsage` langsung mendebit `days_requested` tanpa cek saldo.

**Dampak:** Pengajuan yang dibuat saat saldo cukup bisa disetujui setelah saldo berkurang oleh pengajuan lain atau koreksi manual, sehingga saldo menjadi minus meskipun kebijakan melarang. Pengajuan jenis cuti yang kemudian dinonaktifkan, atau yang tidak lagi punya lampiran, tetap bisa disetujui.

**Perbaikan:** Panggil ulang `AssertAllowed` pada saat approve (dengan dokumen yang benar-benar ada), atau minimal cek saldo dan status tipe. Kembalikan 422 dengan daftar pelanggaran yang sama seperti saat submit.

### P-05 — Approve memakai jumlah hari lama · **Sedang**

**Lokasi:** `internal/modules/leave/requests.go:213-217`; `ledger.go:123-133`.

**Akar masalah:** Saat approve, `summary` dihitung ulang dan `syncDays` menulis ulang `leave_request_days`, tetapi kolom `days_requested`, `days_calendar`, dan `days_working` tidak diperbarui. `settleApproval` memakai `req.DaysRequested` (nilai lama) untuk `PostUsage`.

**Dampak:** Bila roster, hari libur, atau pola kerja berubah antara submit dan approve, kalender menampilkan jumlah hari baru tetapi saldo dipotong dengan jumlah lama. Contoh: hari yang semula kerja kemudian dijadikan libur; `leave_request_days` menjadi 0 hari, ledger tetap memotong 1 hari.

**Perbaikan:** Dalam transaksi approve, update ketiga kolom dari `summary` sebelum memanggil `settleApproval`, dan gunakan `summary.DaysCharged` untuk `PostUsage`.

### P-06 — Bulk approve mengabaikan konflik · **Sedang**

**Lokasi:** `internal/modules/leave/handlers_requests.go:497-502`.

**Akar masalah:** `Approve` mengembalikan `(request, conflicts, error)`. Di bulk handler, nilai `conflicts` dibuang:
```go
_, _, err := h.service().Approve(req, h.userID(r))
return err
```
Saat ada konflik, `error` bernilai `nil`, sehingga item dihitung sukses.

**Dampak:** Setelah X-01 diperbaiki, bulk approve akan melaporkan “N pengajuan disetujui” padahal sebagian tidak berubah karena bentrok tanggal. Ini membuat audit approval tidak dapat dipercaya.

**Perbaikan:** Perlakukan `len(conflicts) > 0` sebagai kegagalan item, masukkan ke `failed` beserta ringkasan konflik.

### P-07 — Import menulis ke periode closed dan melewati aturan saldo · **Sedang**

**Lokasi:** `internal/modules/leave/import.go:389-402`; `internal/modules/leave/requests.go:443-445`, `468-477`.

**Akar masalah:** `periodFor` memilih periode pertama yang mencakup tanggal tanpa memfilter `status = closed`. `ImportApproved` hanya memeriksa `covers` dan `isWorking`, lalu langsung `settleApproval`; tidak ada cek saldo, plafon, masa kerja, atau lampiran.

**Dampak:** Impor bisa menambah pemakaian ke periode yang sudah ditutup dan membuat saldo minus. Karena impor adalah backfill, hal ini mungkin disengaja, tetapi tidak ada peringatan atau batas.

**Perbaikan:** Tolak periode closed pada preview/commit. Untuk backfill, sediakan opsi eksplisit “izinkan melewati batas saldo” dengan audit, atau jalankan validasi saldo minimal.

### P-08 — Nomor dokumen cetak tidak persisten · **Sedang**

**Lokasi:** `internal/modules/leave/print.go:211-217`.

**Akar masalah:** Bila `document_number` kosong (pengajuan pending), `printForm` memanggil `generateDocumentNumber` hanya untuk ditampilkan. Nomor tidak disimpan ke `leave_requests`.

**Dampak:** Cetak pengajuan pending dua kali dapat menghasilkan nomor berbeda, terutama jika ada approval lain di antaranya. Nomor pada formulir cetak tidak bisa dilacak kembali ke database.

**Perbaikan:** Simpan nomor saat pertama kali dicetak (atau hanya tampilkan “DRAFT” sampai disetujui). Gunakan transaksi dan unique index untuk mencegah duplikasi nomor.

### P-09 — Temuan rendah pada Pengajuan Cuti · **Rendah**

| ID | Temuan | Lokasi | Dampak | Perbaikan |
|---|---|---|---|---|
| P-09a | Jenis cuti nonaktif tetap tampil di form | `handlers_settings.go:41-50`; `Requests.vue:819-823` | Dipilih → ditolak 422 “jenis cuti sedang tidak aktif” | Filter `is_active = 1` di endpoint atau sembunyikan di UI |
| P-09b | Pagination tidak direset saat periode diganti | `Requests.vue:18` | Berada di halaman 3 lalu ganti periode → halaman kosong | Set `pagination.currentPage = 1` sebelum fetch |
| P-09c | Ekspor pay period melewatkan pengajuan lintas batas | `handlers_export.go:57-59` | Pengajuan yang mulai sebelum dan berakhir setelah pay period tidak ikut | Tambahkan kondisi `start <= end_period AND end >= start_period` seperti jalur leave period |

### P-10 — Endpoint update/change latent · **Rendah**

**Lokasi:** `internal/modules/leave/requests.go:137-193`, `274-408`.

- `Update` mengubah `employee_id` di tabel request, tetapi `syncDays(tx, req, ...)` masih memakai `req.EmployeeID` lama, sehingga `leave_request_days.employee_id` menunjuk karyawan lama. Endpoint ini belum dipakai UI (tidak ada tombol edit pengajuan pending), jadi dampaknya laten.
- `SubmitChange` tidak memeriksa periode/overlap; `ApproveChange` tidak memeriksa status asli request. Perubahan yang masih pending tetap bisa disetujui setelah request aslinya dibatalkan.
- Tidak ada halaman/submenu “Perubahan Cuti” di frontend, sehingga seluruh fitur change request tidak dapat diakses pengguna.

**Perbaikan:** Perbaiki `syncDays` agar memakai `in.EmployeeID` (atau muat ulang request setelah update), tambahkan validasi periode/overlap pada change request, dan cek `original.Status == "approved"` saat approve change. Jika fitur belum dipakai, hapus route agar tidak menjadi permukaan serangan yang tidak terawat, atau sediakan UI-nya.

---

## 5. Pembatalan Cuti

| ID | Temuan | Tingkat |
|---|---|---|
| C-01 | Filter status dilakukan setelah pagination | Tinggi |
| C-02 | Tombol Export PDF hanya menampilkan notifikasi | Sedang |
| C-03 | Export Excel mencakup semua status dan tidak memeriksa respons | Rendah |

### C-01 — Filter status setelah pagination · **Tinggi**

**Lokasi:** `web/src/Pages/Admin/Leave/Cancellations.vue:261-298`.

**Akar masalah:** Server diminta 15 baris **semua status** (`status=` kosong), lalu frontend menyaring `['pending','approved']` setelahnya. `pagination.total` dan `last_page` tetap dihitung dari seluruh status.

**Dampak:** Halaman bisa menampilkan jauh lebih sedikit dari 15 baris — bahkan 0 — meski ada banyak pengajuan yang bisa dibatalkan; baris cancellable bisa berada di halaman lain. Total di footer menyesatkan. Pada data dengan banyak pengajuan rejected/cancelled, halaman Pembatalan tampak kosong atau “bolong”.

**Perbaikan:** Kirim filter ke server. Tambahkan dukungan `status=pending,approved` atau parameter `cancellable=1` di `indexRequests`, lalu gunakan total dari server. Jangan menyaring ulang di klien.

### C-02 — Export PDF belum diimplementasikan · **Sedang**

**Lokasi:** `web/src/Pages/Admin/Leave/Cancellations.vue:392-394`; `Balances.vue:255`.

**Akar masalah:** `exportPdf()` hanya memanggil `notify.info('Export PDF akan diimplementasikan.')`. Tombol tetap ditampilkan seolah berfungsi.

**Dampak:** Pengguna mengira PDF sedang diunduh; tidak ada berkas yang dihasilkan. Backend sebenarnya sudah punya `/api/v1/leave/export/requests-pdf`, jadi ini murni belum disambungkan.

**Perbaikan:** Sambungkan ke endpoint PDF yang ada (dengan filter status yang sama), atau sembunyikan tombol sampai fitur siap.

### C-03 — Export Excel tidak mencerminkan daftar yang bisa dibatalkan · **Rendah**

**Lokasi:** `Cancellations.vue:369-390`.

**Akar masalah:** Ekspor hanya menambahkan `status` bila filter dipilih; tanpa filter, seluruh status ikut. Selain itu `fetch(...).then(r => r.blob())` tidak memeriksa `r.ok`, sehingga respons 403/500 diunduh sebagai berkas `.xlsx` rusak.

**Perbaikan:** Defaultkan ekspor ke `pending,approved`, dan periksa `res.ok` sebelum membuat blob.

---

## 6. Saldo Cuti

| ID | Temuan | Tingkat |
|---|---|---|
| S-01 | Normalisasi periode memindahkan pemakaian tanpa jatah/awal | Tinggi |
| S-02 | Koreksi saldo tanpa batas dan untuk jenis non-decrement | Sedang |
| S-03 | Jatah ditampilkan dari kebijakan, bukan accrual; baris nol disembunyikan | Sedang |
| S-04 | Export PDF stub, respons error diunduh sebagai xlsx, tanpa pagination | Rendah |

### S-01 — Normalisasi periode menggeser saldo lintas periode · **Tinggi**

**Lokasi:** `internal/modules/leave/requests.go:543-570`.

**Akar masalah:** `NormalizePeriods` memilih request berdasarkan **irisan** tanggal dengan periode target (`start OR end BETWEEN`), mengubah `leave_period_id`, lalu memindahkan seluruh entri `employee_leaves` bertipe `leave_request` (usage dan reversal) ke periode target. Entri `accrual`, `initial`, dan `carry_forward` tidak ikut dipindah. `sisa_cuti` pada request juga tidak dihitung ulang.

**Dampak:** Pemakaian berpindah ke periode yang tidak memiliki jatah/awal untuk karyawan tersebut, sehingga saldo periode target bisa minus dan periode asal menjadi lebih besar. Request yang hanya bersinggungan satu hari di periode target ikut dipindah seluruhnya, padahal sebagian harinya milik periode asal. Riwayat mutasi menjadi tidak cocok dengan tanggal cuti.

**Perbaikan:** Batasi normalisasi pada request yang **seluruh rentangnya** berada di dalam periode target. Setelah memindahkan, hitung ulang saldo per periode dan perbarui `sisa_cuti`. Jika memungkinkan, pindahkan juga porsi accrual atau buat jurnal koreksi eksplisit, bukan memindahkan usage secara mentah. Tambahkan pratinjau “sebelum/sesudah” sebelum eksekusi.

### S-02 — Koreksi saldo tanpa batas · **Sedang**

**Lokasi:** `internal/modules/leave/handlers_balances.go:232-284`.

**Akar masalah:** `storeAdjustment` menerima `amount` positif/negatif berapa pun, untuk jenis cuti apa pun (termasuk `balance_type` `none`/`increment`), tanpa batas bawah. Hanya periode closed yang dicek.

**Dampak:** Koreksi dapat membuat saldo minus pada jenis yang tidak seharusnya, atau menambah saldo pada jenis yang tidak memakai kuota. Karena koreksi manual adalah jalur audit, kesalahan di sini sulit dilacak.

**Perbaikan:** Batasi ke jenis `decrement`; tolak hasil akhir negatif kecuali kebijakan mengizinkan; validasi `amount` terhadap batas wajar; wajibkan referensi/alasan (sudah ada) dan catat pelaku. Tampilkan saldo sebelum/sesudah di UI.

### S-03 — Jatah kuota tidak mencerminkan accrual sebenarnya · **Sedang**

**Lokasi:** `internal/modules/leave/handlers_balances.go:47-50`, `52-88`.

**Akar masalah:** Kolom `entitlement` diambil dari `policy.EntitlementDays` (kuota penuh), bukan dari entri accrual yang benar-benar disemai. Untuk kebijakan `prorata`/`monthly`, angka ini bisa jauh lebih besar dari saldo awal karyawan. Selain itu baris dengan `balance == 0 && pending == 0 && used == 0` dilewati, sehingga karyawan yang punya entitlement tetapi belum pernah disemai tidak muncul.

**Dampak:** HR melihat “Jatah Kuota 12” padahal karyawan hanya menerima 6 hari secara prorata. Karyawan baru yang belum di-generate tidak terlihat di halaman Saldo Cuti, sehingga dikira tidak punya kuota.

**Perbaikan:** Hitung `entitlement` dari jumlah entri accrual/initial pada periode tersebut (atau simpan snapshot saat seed). Tampilkan semua karyawan dalam cakupan yang punya entitlement > 0, dengan status “belum di-generate” bila ledger kosong.

### S-04 — Temuan rendah pada Saldo Cuti · **Rendah**

| Temuan | Lokasi | Dampak | Perbaikan |
|---|---|---|---|
| Export PDF stub | `Balances.vue:255` | Tombol tidak menghasilkan berkas | Sambungkan ke endpoint PDF atau sembunyikan |
| Export Excel tidak cek `res.ok` | `Balances.vue:231-253` | 403/500 diunduh sebagai `.xlsx` rusak | Periksa `res.ok`, tampilkan pesan |
| Tanpa pagination/search | `Balances.vue:68-102`; `handlers_balances.go:12-91` | Payload seluruh karyawan × jenis bisa berat | Tambahkan pagination server dan pencarian |

---

## 7. Rekap Cuti

| ID | Temuan | Tingkat |
|---|---|---|
| R-01 | Tombol tutup periode tidak digating permission | Sedang |
| R-02 | Teks carry forward menyesatkan dan mengabaikan setting auto carry | Sedang |
| R-03 | Pratinjau hanya menampilkan saldo positif | Rendah |

### R-01 — Tombol tutup periode bisa ditekan tanpa izin · **Sedang**

**Lokasi:** `Recap.vue:66-75`; route `leave.recap` di `web/src/router/index.js:418` hanya meminta `view leave`; API `recap-period` meminta `manage leave settings`.

**Dampak:** Pemegang `view leave` melihat tombol **Akhiri & Tutup Periode** aktif. Saat diklik, API menjawab 403 dan pengguna tidak mengerti mengapa. Ini juga memberi kesan bahwa aksi destruktif tersedia bagi pengguna baca-saja.

**Perbaikan:** Bungkus tombol dengan `v-if="auth.can('manage leave settings')"`, dan tampilkan penjelasan bila tidak berhak.

### R-02 — Narasi carry forward tidak sesuai perilaku backend · **Sedang**

**Lokasi:** `Recap.vue:45-62`; `periods.go:119-145`; `settings.go:28`.

**Akar masalah:** UI menyatakan bila carry forward diaktifkan, “sisa jatah cuti tetap dibiarkan utuh di ledger.” Backend justru mendebit seluruh sisa di periode lama (`expiry`) dan membuat entri `carry_forward` baru di periode berikutnya, sebatas allowance kebijakan. Jika `auto_carry_forward_on_close = false`, tidak ada carry sama sekali dan sisa tetap di-expire. UI tidak membaca setting tersebut.

**Dampak:** HR mengambil keputusan destruktif berdasarkan janji yang salah. Bisa terjadi kehilangan sisa cuti yang dikira “dibiarkan utuh”.

**Perbaikan:** Tulis ulang narasi: “Sisa dihitung ulang; sebesar allowance kebijakan dipindahkan sebagai entri baru ke periode berikutnya, sisanya dihanguskan.” Tampilkan status `auto_carry_forward_on_close` dan ringkasan allowance per jenis cuti sebelum konfirmasi.

### R-03 — Pratinjau menyembunyikan saldo negatif · **Rendah**

**Lokasi:** `Recap.vue:195-197`.

**Dampak:** Karyawan dengan saldo minus tidak muncul di pratinjau “Sisa > 0”, padahal penutupan periode juga memproses saldo negatif (dan saat ini salah menghitungnya — lihat G-05). HR tidak melihat kasus yang paling perlu diperiksa.

**Perbaikan:** Tampilkan juga saldo negatif di bagian terpisah “Perlu perhatian”, atau tampilkan semua baris dengan penanda.

---

## 8. Kalender Cuti

| ID | Temuan | Tingkat |
|---|---|---|
| K-01 | Sabtu ditandai akhir pekan dan tidak dihitung hari kerja | Tinggi |
| K-02 | Navigasi bulan melompat saat tanggal 31 | Sedang |
| K-03 | Kalender tidak dibatasi ke karyawan/tim pemilik | Sedang |
| K-04 | Rentang tanggal tidak dibatasi | Rendah |

### K-01 — Sabtu dianggap akhir pekan · **Tinggi · terbukti di kode**

**Lokasi:** `internal/modules/leave/handlers_misc.go:399` (`dow == 0 || dow == 6`); `Calendar.vue:162-174` dan `188-193`; pembanding `resolver.go:29-32` dan `reports/handlers_kehadiran.go:45`.

**Akar masalah:** Backend kalender menghardcode `is_weekend = Minggu atau Sabtu`. Resolver cuti secara eksplisit menyatakan “Saturday is a working (half) day in this company” dan default weekend hanya `[0]` (Minggu). Laporan kehadiran juga memakai `Weekday() == 0`. Kalender juga mengabaikan `sch_working_calendars.weekend_days`.

**Dampak:** Sabtu tampil merah seperti hari libur, dan kartu **Hari Kerja** mengurangi jumlah Sabtu. Jadwal cuti Sabtu terlihat seolah di luar hari kerja. Keputusan staf bisa salah karena kalender tidak konsisten dengan modul absensi dan resolver cuti.

**Perbaikan:** Gunakan sumber yang sama dengan resolver: baca `weekend_days` dari `sch_working_calendars` (default Minggu), dan hitung `is_weekend` dari situ. Jangan hardcode Sabtu. Tambahkan test yang membandingkan hasil kalender dengan `DayResolver` untuk tanggal yang sama.

### K-02 — Navigasi bulan melompat · **Sedang**

**Lokasi:** `Calendar.vue:195-200`.

**Akar masalah:** `next.setMonth(next.getMonth() + delta)` pada `Date` yang tanggalnya 29–31. Contoh: 31 Januari + 1 bulan menjadi 3 Maret (karena 31 Februari dinormalisasi), sehingga Februari terlewat.

**Dampak:** Pengguna yang membuka kalender pada tanggal 31 (atau setelah beberapa navigasi) bisa melompati satu bulan.

**Perbaikan:** Normalisasi ke tanggal 1 sebelum mengubah bulan (`setDate(1); setMonth(...)`), atau simpan `year`/`month` sebagai angka terpisah.

### K-03 — Kalender tidak dibatasi ke pemilik · **Sedang**

**Lokasi:** `handlers_misc.go:184-257`.

**Dampak:** Pemegang `view leave` dapat melihat nama, NIP, jenis cuti, dan tanggal cuti seluruh karyawan, termasuk cuti sakit. Tidak ada parameter “saya” atau pembatasan tim.

**Perbaikan:** Terapkan X-04: mode “saya” untuk self-service, mode “tim” berdasarkan work base, dan mode “perusahaan” hanya untuk HR.

### K-04 — Rentang tanggal tidak dibatasi · **Rendah**

**Lokasi:** `handlers_misc.go:185-211`, `378-407`.

**Dampak:** Permintaan `start=2000-01-01&end=2100-12-31` membangun ribuan objek hari dan query besar dalam satu respons. Ini bisa membebani server meski hanya oleh pengguna terautentikasi.

**Perbaikan:** Batasi rentang maksimum (misalnya 62 hari untuk tampilan bulanan) dan kembalikan 422 bila melebihi.

---

## 9. Riwayat Mutasi Cuti

| ID | Temuan | Tingkat |
|---|---|---|
| L-01 | “Menunggu Persetujuan” tidak termuat atau basi | Sedang |
| L-02 | Pemilih karyawan hanya memuat 100 orang pertama | Sedang |
| L-03 | “Saldo Saat Ini” bukan total saldo; riwayat dipotong 200 baris | Sedang |

### L-01 — Pending tidak termuat atau basi · **Sedang**

**Lokasi:** `Ledger.vue:272-284`.

**Akar masalah:** `loadPending` langsung `return` bila `leave_type_id` atau `leave_period_id` kosong, tanpa mengosongkan nilai lama. Halaman membuka dengan hanya `employee_id` terisi, sehingga kartu **Menunggu Persetujuan** selalu 0. Jika pengguna sebelumnya memilih jenis+periode lalu menghapus filternya, angka pending dari pilihan lama tetap tampil.

**Dampak:** Angka “Menunggu” menyesatkan; bisa 0 padahal ada pengajuan pending, atau menampilkan angka periode lain.

**Perbaikan:** Selalu reset `pending.value = 0` saat filter berubah. Muat pending selama `employee_id` ada; jadikan `leave_type_id`/`leave_period_id` opsional di endpoint `employeeBalance` (atau jumlahkan seluruh jenis/periode).

### L-02 — Pemilih karyawan hanya 100 orang · **Sedang**

**Lokasi:** `Ledger.vue:220-229`.

**Akar masalah:** Hanya satu panggilan `/api/v1/employees?per_page=100&all_work_bases=1`. Tidak ada loop pagination seperti di halaman Pengajuan.

**Dampak:** Pada perusahaan dengan lebih dari 100 karyawan, sebagian karyawan tidak bisa dicari/dipilih, sehingga riwayat mutasinya tidak bisa dibuka dari UI.

**Perbaikan:** Loop seluruh halaman seperti `Requests.vue:882-916`, atau gunakan endpoint pencarian karyawan async.

### L-03 — Ringkasan saldo dan batas riwayat · **Sedang**

**Lokasi:** `Ledger.vue:195-207`; `ledger.go:176`.

**Akar masalah:** `summary.balance` diambil dari `amount_after` entri pertama yang ditemukan. `History` diurutkan `effective_date DESC, id DESC` dan `amount_after` dihitung per jenis+periode saat entri dibuat. Tanpa filter jenis/periode, angka ini adalah saldo jenis/periode dari entri terakhir — bukan total saldo karyawan. Riwayat juga dipotong 200 baris tanpa indikator.

**Dampak:** Label “Saldo Saat Ini” bisa menampilkan saldo jenis cuti yang salah atau bukan total. Pada karyawan dengan banyak mutasi, riwayat lama hilang tanpa peringatan.

**Perbaikan:** Ambil saldo dari ledger/`employeeBalance` dengan cakupan yang jelas, dan beri label “Saldo jenis/periode terpilih”. Tampilkan total saldo terpisah bila diperlukan. Beri indikator “menampilkan 200 mutasi terbaru” dan sediakan pagination.

---

## 10. Pengaturan Cuti (Data Master)

Halaman ini adalah satu-satunya jalur UI untuk menambah jenis cuti dan kebijakan. Dua formulir utamanya saat ini tidak bisa dipakai untuk membuat data baru.

| ID | Temuan | Tingkat |
|---|---|---|
| T-01 | Tambah Tipe Cuti selalu 422 | Tinggi |
| T-02 | Tambah Kebijakan selalu 422 | Tinggi |
| T-03 | Checkbox kebijakan tidak terhubung ke field backend | Sedang |
| T-04 | Kolom tipe cuti kosong; error validasi generik | Rendah |

### T-01 — Tambah Tipe Cuti selalu ditolak · **Tinggi · terbukti di kode**

**Lokasi:** `Settings.vue:305` (form hanya `code`, `name`, `category`, `balance_type`, `is_paid`, `max_days`) vs `handlers_settings.go:164-176` (mewajibkan `day_count_basis` dan `applicable_gender`).

**Akar masalah:** `validateType` selalu meminta `day_count_basis` (`working`/`calendar`) dan `applicable_gender` (`all`/`male`/`female`). Form create tidak memiliki kedua field itu, sehingga `inSet("", ...)` gagal dan respons 422.

**Dampak:** Admin tidak bisa menambah jenis cuti baru dari UI. Saat mengedit, `Object.assign(leaveTypeForm, item)` ikut menyalin field dari record lama, sehingga edit kebetulan berhasil — membuat bug ini tampak seperti “hanya create yang rusak”.

**Perbaikan:** Tambahkan default `day_count_basis: 'working'`, `applicable_gender: 'all'`, dan `is_active: true` pada `leaveTypeForm`; sediakan kontrolnya di modal. Tambahkan test API create type dengan payload UI.

### T-02 — Tambah Kebijakan selalu ditolak · **Tinggi · terbukti di kode**

**Lokasi:** `Settings.vue:306` vs `handlers_settings.go:325-337`.

**Akar masalah:** `validatePolicy` mewajibkan `accrual_method` (`annual_full`/`prorata`/`monthly`) dan `carry_forward_mode` (`none`/`all`/`limited`). `policyForm` create tidak memiliki keduanya.

**Dampak:** Admin tidak bisa membuat kebijakan baru dari UI; kuota tidak bisa diatur untuk jenis cuti baru. Sama seperti T-01, edit berhasil karena `Object.assign` menyalin field dari record.

**Perbaikan:** Tambahkan field `accrual_method` dan `carry_forward_mode` (select) dengan default yang aman, plus `accrual_days_per_month` bila monthly. Kirim hanya field yang dikenal backend.

### T-03 — Checkbox kebijakan tidak berefek · **Sedang**

**Lokasi:** `Settings.vue:190-200`, `306`; `handlers_settings.go:300-385`.

**Akar masalah:** Form memakai `requires_one_year_service` dan `can_carry_forward`, sedangkan backend memakai `min_service_months` dan `carry_forward_mode`. Backend mengabaikan field tak dikenal. Saat edit, `min_service_months`/`carry_forward_mode` ikut tersalin dari record sehingga nilai lama terus tersimpan meski checkbox diubah.

**Dampak:** Mencentang “Syarat masa kerja 1 tahun” atau “Sisa bisa dibawa ke tahun depan” tidak mengubah perilaku apa pun. HR merasa kebijakan sudah diubah padahal belum.

**Perbaikan:** Ikat checkbox ke field sebenarnya: `requires_one_year_service` → `min_service_months = 12` (atau kontrol angka), `can_carry_forward` → `carry_forward_mode = 'all'`/`'limited'`/`'none'`. Hapus field semu dari payload.

### T-04 — Temuan rendah pada Pengaturan · **Rendah**

| Temuan | Lokasi | Dampak | Perbaikan |
|---|---|---|---|
| Kolom “Tipe Cuti” tabel kebijakan kosong | `Settings.vue:318-323`; `DataTable.vue:114` | Header memakai key `leave_type.name`, sedangkan tabel mengakses `item['leave_type.name']`; tidak ada slot | Ganti key menjadi `leave_type_id` dan tambahkan slot yang menampilkan `item.leave_type?.name`, atau dukung dot-path di DataTable |
| Error validasi ditelan toast generik | `Settings.vue:384-386`, `422-424` | Pesan 422 “Dasar hitung hari tidak valid” tidak terlihat; hanya “Gagal menyimpan tipe cuti” | Tampilkan `err.response.data.errors` per field |
| Permission route vs API | `router/index.js:413`; `module.go:23-25` | Route `manage leave settings`, CRUD tipe `manage leave types` | Samakan permission atau pisahkan tab dengan guard masing-masing |

---

## 11. Catatan Varian Supervisor

Sidebar Supervisor memiliki 5 submenu cuti (Generate, Pengajuan, Pembatalan, Saldo, Rekap) dan memakai API `/api/v1/leave/*` yang sama. Temuan backend di laporan ini berlaku seluruhnya. Tiga bug frontend khusus yang ditemukan:

1. **Bulk action rusak** — `Supervisor/Leave/Requests.vue:651, 679` dan `Cancellations.vue:296` juga mengirim objek, bukan ID (X-01).
2. **Hapus periode rusak** — `Supervisor/Leave/Generate.vue:330` memakai `api.delete` (G-01).
3. **Tambah/edit periode selalu 422** — `Supervisor/Leave/Generate.vue:298-303` tidak mengirim `status`, sedangkan `validatePeriodBody` mewajibkannya. Berbeda dengan halaman Admin yang mengirim status.

---

## 12. Rekomendasi Urutan Perbaikan

### Sprint 1 — Hentikan kerusakan data (1–3 hari)

1. **X-01** perbaiki payload bulk (frontend) + validasi `ids` (backend).
2. **X-02** ubah `Ledger.Post` agar mengembalikan error dan semua pemanggil memeriksanya.
3. **X-03** guard periode closed pada approve/cancel/change/import; larang `status=closed` lewat PUT.
4. **G-03** jadikan `Close` satu-satunya jalur penutupan periode.
5. **T-01 / T-02** lengkapi field form jenis cuti dan kebijakan.
6. **G-01** ganti `api.delete` menjadi `api.destroy`.
7. **P-03** perbaiki validasi `covers` untuk seluruh hari.
8. **P-02** validasi lampiran di server, bukan dari flag klien.

### Sprint 2 — Pulihkan fitur yang tidak berfungsi (3–5 hari)

9. **G-02** propagasi error `Seed`.
10. **G-04** endpoint/job carry forward manual + expiry.
11. **P-01** sediakan `employee_id` di `/api/user`.
12. **P-04 / P-05** revalidasi dan perhitungan hari saat approve.
13. **C-01** filter status di server untuk Pembatalan.
14. **S-01** batasi dan hitung ulang normalisasi periode.
15. **K-01** satukan sumber hari kerja kalender dengan resolver.
16. **L-01 / L-02** perbaiki pending dan pemilih karyawan.

### Sprint 3 — Keamanan, konsistensi, dan UX (5–7 hari)

17. **X-04 / X-05** scoping data dan `isHrViewer`.
18. **X-06 / R-01** selaraskan permission tombol, route, dan API.
19. **P-08 / P-09 / P-10** nomor dokumen, filter jenis nonaktif, pagination, endpoint latent.
20. **C-02 / S-04** sambungkan atau sembunyikan tombol PDF.
21. **R-02 / R-03** perbaiki narasi dan pratinjau penutupan periode.
22. **K-02 / K-03 / K-04** navigasi bulan, scoping kalender, batas rentang.
23. **L-03 / T-03 / T-04** ringkasan ledger, checkbox kebijakan, kolom tabel.
24. **G-05 / G-06** saldo negatif dan penanda sudah punya jatah.

### Utang teknis yang perlu ditutup

- **Tidak ada test sama sekali** di `internal/modules/leave`. Tambahkan minimal:
  - unit test `RuleService.AssertAllowed` untuk batas periode (P-03) dan saldo;
  - test `Ledger` untuk idempotency dan error non-duplikat (X-02);
  - test `PeriodService.Close` untuk saldo positif, negatif, dan carry forward (G-05/G-04);
  - test kontrak handler bulk (`ids` numerik vs objek) (X-01);
  - test kalender vs resolver untuk Sabtu/Minggu (K-01);
  - test form payload untuk create type/policy (T-01/T-02).

---

## 13. Lampiran

### 13.1 Berkas utama yang diperiksa

**Backend**
- `internal/modules/leave/module.go`
- `handler.go`, `requests.go`, `rules.go`, `resolver.go`, `accrual.go`, `periods.go`, `ledger.go`
- `handlers_requests.go`, `handlers_balances.go`, `handlers_settings.go`, `handlers_misc.go`, `handlers_import.go`, `handlers_documents.go`, `handlers_export.go`
- `import.go`, `models.go`, `settings.go`, `print.go`, `pdf.go`, `employees.go`

**Frontend**
- `web/src/Pages/Admin/Leave/Generate.vue`
- `.../Requests.vue`, `.../Cancellations.vue`, `.../Balances.vue`, `.../Recap.vue`, `.../Calendar.vue`, `.../Ledger.vue`, `.../Settings.vue`
- `.../Components/ImportModal.vue`
- `web/src/Components/Table/DataTable.vue`, `SelectInput.vue`, `SearchableSelect.vue`
- `web/src/composables/useApi.js`, `web/src/Stores/auth.js`
- `web/src/router/index.js`, `web/src/Layouts/Admin/Sidebar.vue`, `web/src/Layouts/Supervisor/Sidebar.vue`

**Pembanding**
- `internal/auth/handlers.go` (payload `/api/user`)
- `internal/modules/schedule/roster_write.go` (semantik roster)
- `internal/modules/reports/handlers_kehadiran.go` (definisi akhir pekan)

### 13.2 Asumsi

1. Sidebar yang dimaksud adalah **Admin → Pengelolaan Cuti** (7 submenu) karena itu sidebar dengan modul cuti terlengkap; varian Supervisor dibahas terpisah di Bagian 11.
2. “Pengaturan Cuti” dimasukkan karena berada di sidebar Data Master dan merupakan tempat mengelola jenis cuti, kebijakan, dan periode yang dipakai seluruh submenu cuti.
3. Hari kerja mengikuti kode resolver: **Sabtu adalah hari kerja (half day), Minggu adalah akhir pekan default**, kecuali `sch_working_calendars.weekend_days` menentukan lain.
4. Saldo bersifat per kombinasi karyawan × jenis cuti × periode; tidak ada saldo tunggal lintas jenis.

### 13.3 Keterbatasan

- Tidak dilakukan pengujian terhadap database produksi; beberapa dampak (misalnya saldo minus aktual) bergantung pada data.
- Skema database tidak ada di repositori (hanya migrasi terpisah di `scripts/`), sehingga constraint seperti unique index tidak dapat diverifikasi. Temuan yang bergantung pada constraint ditulis sebagai risiko, bukan kepastian.
- Tidak ada test otomatis modul cuti, sehingga regresi sulit dicegah sebelum perbaikan dilakukan.
