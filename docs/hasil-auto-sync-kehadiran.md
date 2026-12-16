# Hasil Implementasi — Auto Sync Kehadiran

**Tanggal:** 16 Desember 2026
**Acuan:** `docs/inventaris-auto-sync-kehadiran.md`, `docs/rencana-auto-sync-kehadiran.md`
**Status:** Fase 1–4 selesai dan terverifikasi. Pembersihan halaman Sync Kehadiran lama menjadi paket terpisah setelah UAT (§11 rencana).

---

## 1. Ringkasan

Halaman baru **Auto Sync Kehadiran** tersedia di `/admin/attendance/auto-sync` (name `attendance.auto-sync`, menu sidebar **Auto Sync Kehadiran**). Halaman ini menggabungkan deteksi ala Manual Sync dengan penyimpanan langsung ke `att_prepares`, tanpa menulis ke `att_manual_detect`, tanpa tabel/kolom baru.

Cakupan yang selesai:

| Area | Hasil |
|------|-------|
| Config | Page config `auto-sync` di `attendance_configs` (`allowedConfigPages` + `defaultsFor`) |
| API baca | `GET /auto-sync/data`, `/auto-sync/stats`, `/auto-sync/employees` |
| API tulis | `POST /auto-sync/fetch`, `/lengkapi`, `/worktime`, `/preview`, `/save`, `/lock` |
| RBAC | Resource `attendances`: GET = view; `fetch` = create; `lengkapi`/`worktime`/`save`/`lock` = update; `RequireManagementReadOnly` tetap berlaku |
| Frontend | `AutoSync.vue`, `AutoSyncSettingsOffcanvas.vue`; `FetchEmployeesModal.vue` dan `WorktimeModal.vue` diberi prop endpoint (default manual-sync) |
| Navigasi | Route, item sidebar, `scripts/pages.json` |
| Halaman lama | `SyncKehadiran.vue` + route `attendance.sync` dan `supervisor.attendance.sync` tidak diubah dan masih terpasang |

### File utama

- Baru: `internal/modules/attendance/autosync.go`, `autosync_engine.go`, `autosync_test.go`, `autosync_integration_test.go`, `autosync_write_integration_test.go`, `web/src/Pages/Admin/Attendance/AutoSync.vue`, `web/src/Pages/Admin/Attendance/Components/AutoSyncSettingsOffcanvas.vue`
- Diubah: `configs.go`, `util.go`, `module.go`, `module_route_test.go`, `FetchEmployeesModal.vue`, `WorktimeModal.vue`, `router/index.js`, `Sidebar.vue`, `scripts/pages.json`

---

## 2. Keputusan yang Dipilih

Keputusan §12 rencana (D-1..D-13) diimplementasikan sesuai usulan; tidak ada koreksi dari user:

| # | Keputusan |
|---|-----------|
| D-1 | Config `auto-sync` terpisah dari `manual-sync` |
| D-2 | Satu kartu **Perhatian Terkunci** (union `perhatian` atau `terkunci`), rincian tersedia di respons stats (`perhatian`, `terkunci`) |
| D-3 | Auto Sync memakai modal pilih karyawan + opsi **Timpa** (`overwrite`), default hanya mengisi sisi kosong |
| D-4 | Dropdown Lengkapi hanya berisi item per tab tampilan (`display_tabs`) |
| D-5 | Sel kosong boleh dibuat lewat inline edit (upsert untuk anggota periode pada tanggal dalam periode) |
| D-6 | Navigasi minggu bebas lintas minggu; data hanya diambil untuk tanggal di dalam periode |
| D-7 | Kunci mencakup seluruh periode × work base × tab group aktif |
| D-8 | `overtime`/`lm` di inline edit bisa diedit manual; count dihitung ulang server |
| D-9 | `status`/`review` inline edit dihitung otomatis server; tidak ada dropdown status manual |
| D-10 | Status cuti/izin/sakit hasil Hitung Waktu Kerja dinormalkan; stats tetap membaca kode lama |
| D-11 | `waktu_kerja` tidak disimpan (kolom tidak ada) |
| D-12 | `hari_kerja` saat Hitung Waktu Kerja mempertahankan nilai lama untuk hari tidak hadir |
| D-13 | Guard tulis: `fetch` = `attendances` create; `lengkapi`/`worktime`/`save`/`lock` = `attendances` update |

---

## 3. Verifikasi (Fase 4)

### Otomatis

- `go test ./internal/modules/attendance/...` → lulus.
- `HRIS_ATT_IT=1 go test ./internal/modules/attendance/...` → seluruh tes `AutoSync*` dan route matrix lulus. Kegagalan yang tersisa adalah pra-existing dan tidak terkait: `TestHitungLemburJobAtomic`, `TestHitungLemburJobRuleSelection`, `TestHitungUangJobAtomic`.
- `go build ./...` → sukses; `npm run build` di `web/` → sukses.
- Grep: tidak ada penulisan/rujukan `att_manual_detect` di `autosync*.go`.

### Smoke manual (lokal, port 8090, Edge headless via CDP)

Skenario yang dijalankan dan hasilnya:

1. **Render halaman** — judul, 5 tombol (Auto Sync, Lengkapi, Hitung Waktu Kerja, Kunci, Pengaturan), 6 kartu statistik, 206 karyawan, kolom Minggu beraksen merah 20%, tanpa console error.
2. **Navigasi & filter** — panah minggu `<`/`>`, ganti periode November↔Desember, search karyawan berfungsi.
3. **Pengaturan** — tambah tab group di sub-tab Group, tempel kode `POLA-GP07`, Simpan → tab group tampil, tabel & statistik terfilter ke 1 karyawan (ADI WISNU PRATAMA / 4440).
4. **Auto Sync** — 1 karyawan uji (DIAN HANDIANA / 3151), tanpa Timpa: jam masuk/keluar Nov 25–Des 7 dari scan terisi ke `att_prepares` (`hadir`, `lengkap`).
5. **Hitung Waktu Kerja** — 30 baris diproses/diperbarui; `late_minutes`, `status`, `review_status` terisi.
6. **Lengkapi per tab** — hasil: `27 baris diproses, 8 dilengkapi, 1 diisi, 19 dilewati`; kartu Perhatian Terkunci 22→19.
7. **Inline edit** — ubah keluar 15:01→20:00 pada 25 Nov: preview server menampilkan `OT 300 · 570`, status Hadir, review Lengkap; tombol ✗ membatalkan tanpa mengubah sel; tombol ✓ menyimpan (`overtime=300`, `overtime_count=570` di DB); setelah reload nilai tetap.
8. **Kunci** — dialog konfirmasi menyebut tab aktif & buku; 30 baris karyawan uji terkunci, sel menampilkan “Terkunci” dan tidak bisa dibuka untuk diedit, kartu Perhatian Terkunci naik ke 30.

Data uji di DB (`att_prepares` karyawan 1, 44, 116) dan config `auto-sync` dipulihkan ke kondisi semula setelah smoke; diff terhadap snapshot = 0.

---

## 4. Catatan Implementasi

- `FetchEmployeesModal` memilih semua karyawan secara default saat dibuka (perilaku bawaan modal Manual Sync). Untuk memproses sebagian, klik **Lepas semua** lalu centang yang diinginkan.
- Modal Auto Sync dan Hitung Waktu Kerja mengirim rentang seluruh periode terpilih (tidak ada input tanggal di modal); rentang per tanggal dapat dilakukan lewat pemanggilan API langsung bila diperlukan.
- `overtime_count`/`lm_count` menyimpan menit berbobot multiplier aturan lembur (bukan jumlah hari); contoh OT 300 menit menghasilkan count 570.
- `rounding_tolerance_minutes` bawaan 6; overtime dibulatkan ke kelipatan 30 menit.
- Server lokal (root utama) sudah dibangun ulang dengan `hris.exe` + `web/dist` terbaru agar fitur live saat smoke.

---

## 5. Gate Selesai

- [x] Semua endpoint `auto-sync/*` terdaftar dan lulus tes integration + route matrix.
- [x] Tidak ada penulisan ke `att_manual_detect` dari kode Auto Sync.
- [x] Aksi tulis menghormati lock baris, payroll lock, keanggotaan periode, work base, dan rentang periode (diuji integration).
- [x] Halaman `/admin/attendance/auto-sync` tampil sesuai layout dan smoke manual.
- [x] Auto Sync, Lengkapi per tab, Hitung Waktu Kerja, Kunci berfungsi dan memperbarui tabel + statistik.
- [x] Inline edit menghitung ulang overtime/lm, count, status, review dan menyimpan ke `att_prepares`.
- [x] `go test ./internal/modules/attendance/...` dan build frontend lulus.
- [x] Halaman Sync Kehadiran lama belum dihapus dan tetap terpasang sampai UAT selesai.

---

## 6. Pembersihan Halaman Sync Kehadiran Lama (17 Desember 2026)

Dikerjakan sesuai §11 rencana:

**Dihapus (frontend):**
- `Pages/Admin/Attendance/SyncKehadiran.vue`, `Components/SyncKehadiranSettingsOffcanvas.vue`, `Components/LengkapiJktModal.vue`
- Route `attendance.sync` (`/admin/attendance/sync`), item sidebar **Sync Kehadiran**, entri `/admin/attendance/sync` di `scripts/pages.json`.

**Dihapus (backend):**
- `POST /prepare/sync`, `GET /prepare/stats`, `POST /prepare/lock`, `GET /prepare/employee-groups`, `POST /prepare/lengkapi-jkt` beserta handler-nya.
- Mesin `syncPeriod`/`processPreparedRow`/detector lama di `sync.go`; helper bersama yang masih dipakai Auto Sync, Manual Sync, dan Audit dipindah ke `attendance_rules.go`.
- `prepare_lengkapi_jkt.go` beserta tesnya; file tes scope `prepare/list` dipertahankan (bagian `prepare/stats`/`employee-groups` disesuaikan).
- Config page `sync-kehadiran` dari `allowedConfigPages` dan `defaultsFor`.

**Penyesuaian:**
- Audit Kehadiran dihapus dari UI (keputusan user): tombol/modal audit lama hilang bersama halaman lama; backend audit (`/api/v1/attendance/audit*`) dan halaman hasil `attendance.audit` tetap ada tanpa tombol pemicu. Teks kosong/kedaluwarsa halaman hasil tidak lagi menaut ke Sync Kehadiran.
- Setelan audit dibaca dari config `auto-sync` (`audit_tolerance_minutes`, `audit_max_work_hours`, `audit_excluded_group_codes`, `audit_group_label`; default sama seperti sebelumnya). Nilai lama di config `sync-kehadiran` lokal semuanya default; bila di server pernah diubah, salin ke config `auto-sync` sebelum menghapus baris lama.
- Link balik di Hitung Lembur dan UM diarahkan ke `/admin/attendance/auto-sync`; teks panduan dashboard memakai **Auto Sync Kehadiran**; `scripts/api-paths.json` digenerate ulang.
- `supervisor.attendance.sync` (`Supervisor/Attendance/SyncKehadiran.vue`) tidak disentuh.

**Verifikasi:**
- `go test ./internal/modules/attendance/...` lulus; dengan `HRIS_ATT_IT=1` hanya 3 kegagalan pra-existing yang sama.
- `go build ./...` dan `npm run build` sukses; route test tanpa 5 endpoint lama.
- Smoke lokal: endpoint lama membalas 404, `configs/sync-kehadiran` ditolak 422, `configs/auto-sync` & data Auto Sync tetap 200; menu/route lama hilang, URL lama jatuh ke Dashboard, halaman Auto Sync/Audit/Hitung Lembur tampil tanpa error.
