# Checklist Teknikal Review Core M1–M12 (Pra-G-CORE)

**Tanggal:** 8 Desember 2026
**Branch / HEAD:** `master` / `745581a`
**Status:** **draft untuk direview** — dokumen ini adalah checklist review, bukan eksekusi Fase 2.
**Dasar:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A, §12, §14–§15; `docs/catatanku.md`; `docs/status-board.md`; dokumen inventaris/rencana M1–M12; pembacaan kode dan verifikasi lokal 8 Desember 2026.

> **Batas dokumen:** WP-12 (tabel Supervisor), engine Supervisor, dan seluruh Fase 2 **tidak** dimulai di sini. Checklist ini hanya memutuskan apakah Core M1–M12 layak melewati gate **G-CORE**.

---

## 0. Legenda dan cara pakai

| Tanda | Arti |
|---|---|
| `[ ]` | belum diverifikasi / belum lulus |
| `[x]` | sudah diverifikasi lulus |
| **P0** | blocker G-CORE: bug integritas, keamanan, atau data yang harus ditutup |
| **P1** | syarat gate: harus lulus atau diberi pengecualian tertulis bertanggal sebelum G-CORE |
| **P2** | utang minor: boleh tetap ada bila tercatat dengan tanggal sunset |
| **Bukti** | perintah, file, atau dokumen yang harus dilampirkan saat sign-off |

Setiap item dianggap **lulus** hanya bila ada bukti yang bisa dijalankan ulang, bukan karena “sudah dikerjakan sebelumnya”.

---

## 1. Baseline yang sudah diverifikasi

Dicek langsung pada 8 Desember 2026 di `master` `745581a`.

| Pemeriksaan | Hasil | Bukti |
|---|---|---|
| `go build ./...` | **lulus** | dijalankan ulang |
| `go vet ./...` | **lulus** | dijalankan ulang |
| `go test ./...` | **lulus** (semua paket; tes integrasi ber-flag tidak ikut) | dijalankan ulang |
| Jumlah route terdaftar | **506** | `go run ./cmd/routedump` |
| Guard `RequireView` | **156** pemakaian | grep `internal/modules` |
| Guard legacy `RequirePermission` di `module.go` | **9** (Settings 7, Misc 2) | grep `internal/modules/*/module.go` |
| `RequireManagementReadOnly` | **20** pemakaian di **16** modul | grep `internal/modules` |
| Modul dengan route `RequireView` tetapi **tanpa** `RequireManagementReadOnly` | **Settings** | `internal/modules/settings/module.go` |
| Query langsung Report/Dashboard ke tabel sumber | **0**; tersisa `report_configs` (milik Report) dan join `users` | grep `DB.Raw`/`DB.Table` |
| `dbpolicy.CheckWrite`/`CheckRead` dipanggil di runtime | **tidak ada**; hanya definisi dan tes | grep seluruh `internal` |
| `user_work_bases` | **belum ada** di kode | grep seluruh repo |
| Route `/api/v1/supervisor/**` | **0** | `routedump` |
| Feature flag engine (`ENGINE_V2_ENABLED`, dll.) | **belum ada** di config | grep `internal/config`, `cmd` |
| Working tree | **kotor**: 3 file Leave berubah + 2 tes baru belum dilacak | `git status --short` |
| `/api/user` | mengembalikan `permissions`, `scopes`, `switch_application` | `internal/auth/handlers.go` |
| Tes integrasi ber-flag | **belum dijalankan** pada baseline ini | grep `HRIS_*_IT` |

### 1.1 Perubahan working tree yang harus diputuskan lebih dulu

| File | Isi | Status |
|---|---|---|
| `internal/modules/leave/print.go` | label “Sisa …” mengikuti jenis cuti; nilai `none` untuk tipe non-decrement | belum di-commit |
| `internal/modules/leave/requests.go` | token `{prefix}` nomor dokumen (SPC/SPI/SPIS) + normalisasi format legacy | belum di-commit |
| `internal/modules/leave/settings.go` | default format nomor dokumen memakai `{prefix}` | belum di-commit |
| `internal/modules/leave/document_number_test.go` | tes prefix & normalisasi | belum dilacak |
| `internal/modules/leave/print_test.go` | tes label/nilai sisa cuti | belum dilacak |

**Aksi:** review, jalankan tes, lalu commit sebagai satu paket sebelum baseline G-CORE dibekukan. Jangan mencampur dengan perubahan Fase 2.

---

## 2. Gate G-CORE — kriteria lulus

Mengacu §10A.7 dan §10A.5:

- [ ] **G-01** M1–M12 dinyatakan selesai dan di-commit.
- [ ] **G-02** Tidak ada temuan **P0/P1** yang terbuka; P2 punya tanggal sunset.
- [ ] **G-03** `go build ./...`, `go vet ./...`, dan seluruh tes Core hijau.
- [ ] **G-04** Route matrix 100% terisi: setiap route punya resource, V/C/U/D, dan dashboard/engine.
- [ ] **G-05** User V-only: GET 200; seluruh mutasi 403. User tanpa V: semua 403. Management: GET 200; seluruh mutasi 403.
- [ ] **G-06** Table guard: tidak ada modul yang menulis tabel milik modul lain; aturan kepemilikan terbukti, bukan hanya terdaftar.
- [ ] **G-07** Work_base tervalidasi sesuai keputusan yang disepakati (lihat H-02).
- [ ] **G-08** Smoke Core dan tes regresi lulus; kontrak API lama tidak turun.
- [ ] **G-09** Tidak ada dead route/handler/komponen/permission dalam lingkup modul; pengecualian punya tanggal sunset.
- [ ] **G-10** Dokumentasi modul, tabel, permission, dan kontrak diperbarui.
- [ ] **G-11** Rekonsiliasi angka Core terhadap sumbernya bersih atau selisihnya dijelaskan.
- [ ] **G-12** Bukti G-CORE diarsipkan (commit, laporan tes, route dump, rekonsiliasi).

---

## 3. Ringkasan temuan awal

Temuan di bawah adalah hasil pemindaian awal, bukan keputusan final. Setiap temuan harus dikonfirmasi di review.

| ID | Temuan | Bukti | Prioritas |
|---|---|---|---|
| F-01 | Working tree belum bersih; perbaikan nomor dokumen/cetak cuti belum di-commit | `git status --short` | **P0** |
| F-02 | `dbpolicy` hanya registry; `CheckWrite`/`CheckRead` tidak dipanggil di jalur query | grep seluruh `internal`; M5 §16 mencatat M-6 | **P0/P1** (lihat H-01) |
| F-03 | Belum ada pembatasan user → work_base (`user_work_bases`) | M2/M3/M4/M5 menyatakan WP-08 | **P1** (lihat H-02) |
| F-04 | 9 route masih memakai permission string legacy; Settings tanpa `RequireManagementReadOnly` | `settings/module.go`, `misc/module.go` | **P1** |
| F-05 | `cmd/routedump` hanya mencetak method/path; belum ada resource/scope/dashboard | `cmd/routedump/main.go` | **P1** |
| F-06 | Tes route modul hanya memastikan path terdaftar, bukan guard-nya | `*module_route_test.go` | **P1** |
| F-07 | Tes integrasi ber-flag belum dijalankan pada baseline | grep `HRIS_*_IT` | **P1** |
| F-08 | 5 route log Attendance masih terdaftar menunggu konfirmasi klien eksternal | M7 §16.8 | **P1** |
| F-09 | Tes DB-backed `Close`/`CarryForward`/`Expire` Leave belum ada | M6 §16 (R-9) | **P1** |
| F-10 | Data historis Payroll: 396 `pay_records` `pph=0`, 57 baris di luar section, 3 config THR tumpang tindih | M11 §16.9 | **P1/P2** |
| F-11 | Data anomali BPJS/Non-Employee/Leave tercatat, belum diputuskan | M6/M8/M9 §16 | **P1/P2** |
| F-12 | Migration Report/Dashboard ke read service sudah bersih; hanya `report_configs` yang dibaca langsung | grep `reports`/`dashboard` | **lulus** |
| F-13 | `employees/import.go` membaca `page_settings` langsung, bukan lewat service | `internal/modules/employees/import.go:188` | **P2** |
| F-14 | Belum ada engine context/router split/table guard runtime; ini pekerjaan Fase 1 | config, router, `dbpolicy` | **keputusan** |
| F-15 | `scripts/api-paths.json` masih memuat route yang sudah dihapus (mis. legacy Report, settings report-configs) | sweep report: 92 × 404 | **P2** |
| F-16 | `scripts/sweep-report.json` mencatat 92 × 404 dan 112 × 405; belum semua ditriage | `scripts/sweep-report.json` | **P1** |
| F-17 | `work_bases.branch_id` masih ada dan diekspos di response | M2-D1/M2-D11 | **P2** |
| F-18 | `supervisor_breakdowns` tidak lagi dibaca Core, tetapi tabelnya masih ada | M12 §16.7; DB | **P2** |
| F-19 | Belum ada seed PTKP/TER/progresif untuk instalasi kosong | M10 §16.9 | **P2** |
| F-20 | Ekspor UI belum digate `report_export` di semua halaman | M12 §16.9 | **P2** |

---

## 4. A — Status dan utang per modul M1–M12

Bagian ini memverifikasi **gate per modul** yang oleh keputusan 5 Desember 2026 digabung ke G-CORE. Setiap modul minimal harus lulus item gate-nya sendiri.

### A.1 M1 — Data Master

- [ ] **A-M1-1 (P1)** `GET /api/v1/konstanta` dan `GET /api/v1/settings/page-settings` tetap 404; route test M1 lulus.
- [ ] **A-M1-2 (P1)** Tidak ada pembaca `konstanta` langsung di luar M1. Saat ini tersisa: `employeedata/helpers.go`, `employees/konstanta.go`, `employees/management_ordering.go`, `misc/mobile.go`. Migrasikan ke service atau catat pengecualian.
- [ ] **A-M1-3 (P2)** `employees/import.go` membaca `page_settings` langsung; pindahkan ke `platform/pagesettings` atau catat sunset.
- [ ] **A-M1-4 (P2)** Field/helper yang sengaja dipertahankan (`canProcess`, `CheckRead`) punya alasan dan pemakai yang jelas.
- [ ] **A-M1-5 (P1)** `go test ./internal/modules/misc ./internal/platform/konstanta ./internal/platform/pagesettings` lulus.

### A.2 M2 — Org

- [ ] **A-M2-1 (P1)** Route test Org lulus; kandidat dead `GET work-bases/{id}/points`, `GET departments/{id}`, `GET positions/{id}`, `GET admins/{id}` sudah tidak terdaftar.
- [ ] **A-M2-2 (P2)** `work_bases.branch_id` (kolom + response) diputuskan: disembunyikan/di-drop atau dipertahankan dengan alasan dan tanggal sunset.
- [ ] **A-M2-3 (P1)** Seluruh mutasi Org memakai `RequireCreate/Update/Delete` + `RequireManagementReadOnly`; management GET 200, mutasi 403.
- [ ] **A-M2-4 (P1)** Keputusan user → work_base (H-02) dicatat; bila tetap WP-08, tulis eksplisit bahwa G-CORE tidak mensyaratkannya.
- [ ] **A-M2-5 (P1)** Role matrix Org (superadmin, management, hrmanager, hrbranch, hr_ast, V-only, no-V) diuji.

### A.3 M3 — Employee

- [ ] **A-M3-1 (P1)** `HRIS_EMP_IT=1 go test ./internal/modules/employees ./internal/modules/employeedata` lulus.
- [ ] **A-M3-2 (P1)** 5 temuan review `a62cbe9` punya tes regresi: guard salary mutation, scope kontrak, membership terkunci, template import, referensi gaji NIP-first.
- [ ] **A-M3-3 (P1)** Definisi karyawan aktif **tidak berubah**; SCH-01 tetap terpisah.
- [ ] **A-M3-4 (P1)** Unique/index `employee_period_members`, `karyawan_titipan_rosters`, `employee_salaries`, `employee_contracts` terpasang (operasional M6).
- [ ] **A-M3-5 (P1)** Route matrix dan RBAC matrix Employee lulus.

### A.4 M4 — Schedule

- [ ] **A-M4-1 (P1)** `go test ./internal/modules/schedule` lulus; route test Schedule lulus.
- [ ] **A-M4-2 (P1)** 4.343 baris roster yang merujuk `work_pattern_id=24` (soft-deleted) diputuskan: dibersihkan, dipertahankan, atau dilaporkan dengan alasan.
- [ ] **A-M4-3 (P2)** M4-U9 (template download masih `alert`) diimplementasikan atau diberi sunset.
- [ ] **A-M4-4 (P1)** Work_base dan membership divalidasi pada roster/calendar; user tidak bisa memakai work_base yang tidak valid.
- [ ] **A-M4-5 (P1)** Kontrak Schedule untuk Leave/Attendance (kalender, hari libur, roster) teruji.

### A.5 M5 — Kasbon

- [ ] **A-M5-1 (P1)** `HRIS_M5_IT=1 go test ./internal/modules/kasbon` lulus.
- [ ] **A-M5-2 (P1)** M-1..M-6 diputuskan. Khusus M-6 (`dbpolicy` belum ditegakkan) mengikuti H-01.
- [ ] **A-M5-3 (P2)** M-1 `PeriodMembers` DISTINCT, M-2 TOCTOU lock, M-3 overflow pagination, M-4 error DB ditelan, M-5 `crypto/rand` diabaikan — perbaiki atau catat.
- [ ] **A-M5-4 (P1)** Payroll membaca kasbon lewat kontrak, bukan query langsung ke `employee_kasbon`.

### A.6 M6 — Leave

- [ ] **A-M6-1 (P1)** Tes DB-backed `Close`, `CarryForward`, `ExpireStaleCarryForward` (positif, negatif, `auto=false`, tanpa next, next closed) ditambahkan — utang tes G-CORE.
- [ ] **A-M6-2 (P1)** `HRIS_LEAVE_IT=1 go test ./internal/modules/leave` lulus.
- [ ] **A-M6-3 (P1)** Data anomali cuti diputuskan: 931 usage non-decrement, 321/12 grup negatif, 1.016 approved pada periode closed, 3 approved 0 hari.
- [ ] **A-M6-4 (P1)** Paritas angka slip Payroll sebelum/sesudah pemakaian cuti diuji.
- [ ] **A-M6-5 (P1)** Perbaikan nomor dokumen `{prefix}` dan label cetak “Sisa …” direview, dites, dan di-commit.
- [ ] **A-M6-6 (P1)** Route matrix dan RBAC matrix Leave lulus; management view-only.

### A.7 M7 — Attendance

- [ ] **A-M7-1 (P1)** 5 route log (`GET /logs`, `GET /logs/stats`, `DELETE /logs/batch`, `GET /prepare/jobs`, `POST /logs/import-bin`) diputuskan: hapus, atau pertahankan dengan konfirmasi klien eksternal + tanggal sunset.
- [ ] **A-M7-2 (P1)** `HRIS_ATT_IT=1 go test ./internal/modules/attendance ./internal/modules/detect/...` lulus penuh.
- [ ] **A-M7-3 (P1)** Normalisasi `att_records.segment` dan `att_prepares.periode_start/end` diverifikasi ulang (0 mismatch, 0 duplikat).
- [ ] **A-M7-4 (P1)** Report/Dashboard memakai read service Attendance (bulk), bukan query langsung; N+1 tidak tersisa.
- [ ] **A-M7-5 (P2)** `attendance_autologs` dan halaman Supervisor Attendance tetap out of scope sampai Fase 2.

### A.8 M8 — BPJS

- [ ] **A-M8-1 (P1)** `HRIS_BPJS_IT=1 go test ./internal/modules/bpjs` lulus.
- [ ] **A-M8-2 (P1)** Data anomali diputuskan: 8 baris `employee_bpjs` bukan peserta dengan nominal lama; 1 baris tanpa membership; 3 membership belum punya BPJS.
- [ ] **A-M8-3 (P2)** Kolom mati `employee_bpjs`/`bpjs_configs` tetap reserved dengan catatan.
- [ ] **A-M8-4 (P1)** Payroll/PPh membaca BPJS lewat `bpjs.ReadService`; tidak ada write lintas pemilik.
- [ ] **A-M8-5 (P1)** Route matrix dan RBAC matrix BPJS lulus.

### A.9 M9 — Non-Employee

- [ ] **A-M9-1 (P1)** `HRIS_NE_IT=1 go test ./internal/modules/nonemployee` lulus.
- [ ] **A-M9-2 (P1)** Keputusan akses “hanya superadmin” (D-8) dikonfirmasi; bila HR/manajemen perlu akses, scope ditambahkan dan diuji.
- [ ] **A-M9-3 (P1)** 1 master dan 1 income tanpa work base diputuskan; unique index `(non_employee_id, pay_period_id)` ditambahkan atau alasan aplikasi dicatat.
- [ ] **A-M9-4 (P1)** Pembacaan `pph_configs`/`ter_rates`/`progressive_rates` sudah lewat `pph.ReadService` setelah M10, atau dicatat.
- [ ] **A-M9-5 (P1)** Rekap tidak bocor lintas work base.

### A.10 M10 — PPh

- [ ] **A-M10-1 (P1)** `HRIS_PPH_IT=1 go test ./internal/modules/pph ./internal/modules/pph/readservice` lulus.
- [ ] **A-M10-2 (P1)** Status `gross_up` dikonfirmasi: M10 menolak sampai M11; M11 mengklaim sudah menghitung. Pastikan hanya satu perilaku yang berlaku dan ada tes.
- [ ] **A-M10-3 (P1)** `employee_pph` dan `pay_records.pph` direkonsiliasi untuk periode yang sudah final; 396 baris historis `pph=0` dijelaskan.
- [ ] **A-M10-4 (P2)** Seed PTKP/TER/progresif untuk instalasi kosong disediakan atau dicatat sebagai syarat operasional.
- [ ] **A-M10-5 (P2)** UI menampilkan peringatan “versi config sudah dipakai `employee_pph`” atau alasan penundaan dicatat.
- [ ] **A-M10-6 (P1)** Route matrix dan RBAC matrix PPh lulus.

### A.11 M11 — Payroll

- [ ] **A-M11-1 (P1)** `HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll ./internal/modules/payroll/readservice` lulus.
- [ ] **A-M11-2 (P1)** 396 `pay_records` historis `pph=0`, 57 baris `JAKARTA`/`NON_ALLIN` di luar section, dan 3 config THR tumpang tindih diputuskan/dijelaskan.
- [ ] **A-M11-3 (P2)** Kolom temporal legacy `payroll_configs`/`salary_components`/`thr_configs` dipertahankan dengan catatan atau di-drop setelah aman.
- [ ] **A-M11-4 (P1)** Matriks route × role Payroll lengkap; sisa minor review (konflik unik update periode, error mutasi kecil, urutan/format ekspor) diperbaiki atau dicatat.
- [ ] **A-M11-5 (P1)** Payroll tidak menulis tabel modul lain; seluruh input lewat read service.
- [ ] **A-M11-6 (P1)** Rekonsiliasi payroll: total `pay_records` vs `employee_pph` vs BPJS vs Attendance vs Kasbon.

### A.12 M12 — Report

- [ ] **A-M12-1 (P1)** `go test ./internal/modules/reports ./internal/modules/dashboard` dan seluruh read service terkait lulus.
- [ ] **A-M12-2 (P1)** §16.9 diputuskan: `attendance_overtime_setting` default, ekspor UI belum digate `report_export`, `report_configs` dibaca langsung (milik sendiri), komposisi gaji per karyawan unik.
- [ ] **A-M12-3 (P1)** Report/Dashboard tidak membaca tabel sumber secara langsung; hanya `report_configs` dan join `users` yang tersisa.
- [ ] **A-M12-4 (P1)** Section per laporan (8 laporan) dan editor di halaman masing-masing teruji: gabung grup, urutan, section kosong, grup belum ditempatkan.
- [ ] **A-M12-5 (P1)** Ekspor/print semua laporan kanonik lulus; label/urutan section sama dengan tampilan.
- [ ] **A-M12-6 (P1)** Rekonsiliasi angka Report vs sumber (lihat G).
- [ ] **A-M12-7 (P1)** Route legacy Report dan `kirim-audit` tetap 404; route test M12 lulus.
- [ ] **A-M12-8 (P2)** `scripts/api-paths.json` diperbarui agar tidak lagi memuat route legacy.

---

## 5. B — Route dan RBAC

### B.1 Inventaris route

- [ ] **B-01 (P1)** Route dump 506 baris diarsipkan di `docs/` atau `tmpx/` dengan commit yang jelas.
- [ ] **B-02 (P1)** `cmd/routedump` diperluas mencetak **method, path, dashboard/engine, resource, scope, handler, dan status route** (WP-11).
- [ ] **B-03 (P1)** Setiap route diklasifikasikan: `aktif`, `publik`, `auth-only`, `mobile`, `redirect legacy`, `dihapus`.
- [ ] **B-04 (P1)** Route publik/auth-only yang disengaja didaftarkan sebagai pengecualian: `/api/health`, `/api/login`, `/api/company`, `/api/notifications*`, `/api/mobile/*`, `/api/v1/instance/*`, push-subscribe.
- [ ] **B-05 (P1)** Tidak ada route bisnis yang hanya memakai `RequireAuth` tanpa resource/scope.

### B.2 Guard dan catalog

- [ ] **B-06 (P1)** 9 route legacy `RequirePermission` ditutup: Settings 7 route (`manage page settings`, `view/manage work patterns`, `view/manage rosters`) dan Misc 2 route (`manage file manager`, `view audit logs`).
- [ ] **B-07 (P1)** Resource `file_manager` dan `audit_logs` ditambahkan ke `internal/auth/catalog.go` atau route-nya dipetakan ke resource yang sudah ada.
- [ ] **B-08 (P1)** Settings memakai `RequireManagementReadOnly` pada seluruh mutasi.
- [ ] **B-09 (P1)** Setiap modul yang punya route mutasi memakai `RequireManagementReadOnly`; verifikasi per route, bukan per file.
- [ ] **B-10 (P1)** Tidak ada route mutasi yang lolos hanya karena permission string legacy.

### B.3 Matriks role

- [ ] **B-11 (P1)** Matriks HTTP dijalankan pada DB salinan produksi untuk: superadmin, management, hrmanager, hrbranch, hr_ast, user V-only, user tanpa V.
- [ ] **B-12 (P1)** Setiap sel diuji: GET 200/403, POST/PUT/PATCH/DELETE 200/403, proses/generate/sync/calculate 200/403.
- [ ] **B-13 (P1)** Normalisasi V: C/U/D tanpa V dibersihkan; V-only tidak bisa mutasi; `manage` memetakan ke V+C+U+D sesuai aturan.
- [ ] **B-14 (P1)** `management` tidak bisa mutasi di dashboard Admin maupun Supervisor; `RequireManagementReadOnly` adalah lapisan kedua, bukan pengganti scope.
- [ ] **B-15 (P1)** `/api/user` tetap mengembalikan `permissions` lama dan menambahkan `scopes`; `switch_application` benar untuk superadmin/management.
- [ ] **B-16 (P1)** Frontend route guard (`web/src/router/index.js`), sidebar, dan tombol memakai `resource`/`scope` yang sama dengan backend.
- [ ] **B-17 (P2)** Tombol ekspor/print digate `report_export`/`payroll_export`/`bpjs_export`; V-only melihat tombol disabled, bukan hilang (sesuai `catatanku.md`).
- [ ] **B-18 (P1)** Error contract tetap: 401 `{message}`, 403 `{message}`, 422 `{message, errors}`, 404 `{message}`.

### B.4 Dashboard dan switch

- [ ] **B-19 (P1)** `admin.dashboard`, `supervisor.dashboard`, `dashboard.switch` hanya diberikan sesuai keputusan; management view-only.
- [ ] **B-20 (P1)** Tidak ada token baru/engine header saat switch; switch hanya navigasi.
- [ ] **B-21 (P2)** Route Supervisor yang belum ada tetap 404/503 dan tidak dipanggil halaman Admin.

---

## 6. C — Read service dan kontrak modul

### C.1 Inventaris kontrak

Read service yang sudah ada:

| Modul | Kontrak | Status |
|---|---|---|
| Attendance | `attendance.ReadService` | ada |
| BPJS | `bpjs.ReadService` | ada |
| Employee | `employees.ReadService` | ada |
| Leave | `leave.ReadService` | ada |
| Misc/Audit | `misc.ReadService` / audit log | ada |
| Non-Employee | `nonemployee.ReadService` | ada |
| Org | `org.ReadService` | ada |
| Payroll | `payroll/readservice` | ada |
| PPh | `pph/readservice` | ada |
| Schedule | `schedule.ReadService` | ada |

- [ ] **C-01 (P1)** Setiap tabel yang dibaca lintas modul punya kontrak read service yang jelas; daftar tabel → kontrak diperbarui.
- [ ] **C-02 (P1)** Report/Dashboard tidak query langsung ke tabel sumber (sudah terverifikasi; pertahankan lewat tes).
- [ ] **C-03 (P1)** Audit pembacaan/penulisan lintas pemilik di modul M1–M11; setiap pelanggaran diperbaiki atau dicatat.
- [ ] **C-04 (P1)** Tidak ada impor melingkar (`go list -deps`/`go list -f '{{.ImportPath}} {{.Imports}}'`).
- [ ] **C-05 (P1)** Modul sumber tidak mengimpor Report/Dashboard (arah impor satu arah).
- [ ] **C-06 (P1)** Method bulk tersedia untuk laporan: `att_prepares`, `employee_overtime`, `sch_holidays`, `leave_requests`, `employee_salaries`, `employee_compensations`, `employee_contracts`, `group`/`placement`.
- [ ] **C-07 (P1)** Tidak ada N+1 pada laporan besar; ukur waktu query pada periode 11 (149 karyawan).
- [ ] **C-08 (P2)** `employees/import.go` memakai `platform/pagesettings`, bukan query langsung.
- [ ] **C-09 (P1)** `all_work_bases` hanya untuk user yang berhak; default work base tidak pernah “semua” secara diam-diam.
- [ ] **C-10 (P1)** `GET /api/v1/reports/options` mencakup work base, periode payroll, periode cuti, dan grup; halaman Report tidak lagi bergantung pada izin modul lain.

---

## 7. D — Table ownership dan `dbpolicy`

- [ ] **D-01 (P1)** Registry `dbpolicy.DefaultRegistry()` memuat seluruh tabel yang dipakai; tidak ada `ErrUnknownTable` pada tabel aktif.
- [ ] **D-02 (P1)** `CheckWrite`/`CheckRead` benar-benar dipanggil pada jalur query/repository, bukan hanya di tes. Bila tidak, tulis keputusan H-01.
- [ ] **D-03 (P1)** Row-level ownership `system_settings` (`general`, `employee`, `payroll`, `leave`) dan `page_settings` (prefix `page_key`) diuji.
- [ ] **D-04 (P1)** Audit write lintas pemilik: setiap `INSERT/UPDATE/DELETE` dan GORM `Create/Updates/Delete` dicocokkan dengan owner tabel.
- [ ] **D-05 (P1)** Modul Core tidak menulis tabel `supervisor_*`; modul Supervisor nanti tidak menulis tabel Core.
- [ ] **D-06 (P2)** Tabel yang belum terdaftar (`audit_logs`, `supervisor_breakdowns`, `supervisor_*`) punya pemilik dan tanggal keputusan.
- [ ] **D-07 (P1)** Migrasi/backfill tabel ownership dan permission scope idempotent; backup sebelum apply.

---

## 8. E — Dead code, dead route, dan zombie

- [ ] **E-01 (P1)** 5 route log Attendance diputuskan (hapus atau sunset).
- [ ] **E-02 (P1)** Route/halaman legacy Report tetap 404; `Reports/Index` mock dan redirect mati tidak kembali.
- [ ] **E-03 (P1)** Permission mati/duplikat diinventarisasi: `print reports`, permission retired, resource tanpa route.
- [ ] **E-04 (P1)** Tabel/kolom zombie diputuskan: `supervisor_breakdowns`, `work_bases.branch_id`, kolom temporal Payroll/Report, `attendance_autologs`.
- [ ] **E-05 (P1)** `staticcheck`/`deadcode` (Go) dijalankan; fungsi/paket tak terpakai dihapus atau diberi alasan.
- [ ] **E-06 (P1)** Komponen/store/composable Vue yang tidak diimpor dan halaman tanpa route diinventarisasi; `Reports/KaryawanTitipan` tetap dipertahankan karena dipakai wrapper Employee.
- [ ] **E-07 (P1)** `scripts/api-paths.json` dan `scripts/pages.json` diperbarui dari frontend terbaru; 92 × 404 pada sweep ditriage.
- [ ] **E-08 (P2)** Setiap pengecualian punya tanggal sunset dan pemilik.
- [ ] **E-09 (P2)** Klien eksternal (mobile/desktop) dikonfirmasi untuk route yang dipertahankan.

---

## 9. F — Tes dan verifikasi

### F.1 Tes yang harus dijalankan

- [ ] **F-01 (P1)** `go build ./...`
- [ ] **F-02 (P1)** `go vet ./...`
- [ ] **F-03 (P1)** `go test ./...`
- [ ] **F-04 (P1)** `HRIS_M2_IT=1 go test ./internal/auth ./internal/platform/dbpolicy`
- [ ] **F-05 (P1)** `HRIS_EMP_IT=1 go test ./internal/modules/employees ./internal/modules/employeedata ./internal/db ./internal/modules/misc`
- [ ] **F-06 (P1)** `HRIS_M5_IT=1 go test ./internal/modules/kasbon`
- [ ] **F-07 (P1)** `HRIS_LEAVE_IT=1 go test ./internal/modules/leave`
- [ ] **F-08 (P1)** `HRIS_ATT_IT=1 go test ./internal/modules/attendance ./internal/modules/detect/...`
- [ ] **F-09 (P1)** `HRIS_BPJS_IT=1 go test ./internal/modules/bpjs`
- [ ] **F-10 (P1)** `HRIS_NE_IT=1 go test ./internal/modules/nonemployee`
- [ ] **F-11 (P1)** `HRIS_PPH_IT=1 go test ./internal/modules/pph ./internal/modules/pph/readservice`
- [ ] **F-12 (P1)** `HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll ./internal/modules/payroll/readservice`
- [ ] **F-13 (P1)** `HRIS_REPORT_IT=1 go test ./internal/modules/reports ./internal/modules/employees ./internal/modules/attendance ./internal/modules/leave ./internal/modules/schedule ./internal/modules/misc ./internal/modules/payroll/readservice`
- [ ] **F-14 (P1)** Tes PHP/DB baru untuk `Close`/`CarryForward`/`Expire` Leave.
- [ ] **F-15 (P1)** Matriks HTTP route × role (B-11/B-12).

### F.2 Tes kontrak dan regresi

- [ ] **F-16 (P1)** Tes route matrix setiap modul lulus dan menghitung jumlah route yang diharapkan.
- [ ] **F-17 (P1)** Tes guard per modul, bukan hanya path: V-only GET 200, mutasi 403; tanpa V semua 403; management GET 200, mutasi 403.
- [ ] **F-18 (P1)** Tes normalisasi scope dan adapter permission lama.
- [ ] **F-19 (P1)** Tes table isolation (write lintas pemilik ditolak).
- [ ] **F-20 (P1)** Tes work_base: user tidak bisa meminta work_base di luar aksesnya (bila H-02 disetujui untuk G-CORE).
- [ ] **F-21 (P1)** Tes kontrak bentuk respons untuk endpoint yang dipakai frontend lama.
- [ ] **F-22 (P1)** Tes ekspor/print semua laporan kanonik; isi dan urutan section sama.

### F.3 Smoke, sweep, frontend

- [ ] **F-23 (P1)** `node scripts/smoke.mjs` — target 19/19 (atau lebih bila route baru ditambah).
- [ ] **F-24 (P1)** `node scripts/sweep.mjs` — 0 × 5xx; 404/405/422 ditriage dan dijelaskan.
- [ ] **F-25 (P1)** `cd web && npm run build` lulus.
- [ ] **F-26 (P1)** `node scripts/page-sweep.mjs` — 92 halaman Admin tanpa exception (perbarui bila halaman berubah).
- [ ] **F-27 (P2)** `node --test src/utils/permissionScopes.test.js` lulus.
- [ ] **F-28 (P1)** Login browser untuk role nyata: superadmin, management, hrmanager, hrbranch, hr_ast, V-only.
- [ ] **F-29 (P1)** Bukti tes diarsipkan: commit, log perintah, hasil smoke/sweep, route dump.

---

## 10. G — Rekonsiliasi dan integritas data

- [ ] **G-01 (P1)** Snapshot baseline angka sebelum perubahan: jumlah karyawan per work_base/periode, total gaji kotor/bersih, komponen utama, saldo cuti, iuran BPJS, PPh.
- [ ] **G-02 (P1)** Payroll: total `pay_records` = total slip = total ekspor; `employee_pph` = `pay_records.pph` untuk baris final.
- [ ] **G-03 (P1)** Report vs sumber: Rekap Gaji vs Payroll, BPJS vs BPJS, PPh/Kompensasi vs PPh, Kehadiran vs Attendance, Cuti vs Leave, Rekap Kerja vs Attendance/Schedule.
- [ ] **G-04 (P1)** Dashboard/Statistik vs Report: angka karyawan, kehadiran, payroll, komposisi sama atau selisihnya dijelaskan.
- [ ] **G-05 (P1)** `TestKirimAllReconcilesPayRecords` dan tes rekonsiliasi lain lulus pada DB salinan produksi.
- [ ] **G-06 (P1)** Skrip integritas M3–M12 dijalankan ulang; temuan historis dibandingkan dengan baseline.
- [ ] **G-07 (P1)** Daftar anomali data (M6/M7/M8/M9/M11) punya keputusan: perbaiki, biarkan dengan alasan, atau backfill dengan persetujuan.
- [ ] **G-08 (P1)** Selisih yang disengaja (pembulatan, DTP, PPh historis 0, baris di luar section) punya kode/alasan dan bisa diekspor.
- [ ] **G-09 (P1)** Tidak ada write ke tabel sumber Report/Dashboard (grep + SQL read-only).
- [ ] **G-10 (P2)** Laporan rekonsiliasi bisa dibaca manusia dan dilampirkan ke sign-off.

---

## 11. H — Risiko dan keputusan terbuka

### H.1 Keputusan yang harus diambil sebelum G-CORE

- [ ] **H-01 (P0/P1)** **Table guard:** apakah G-CORE mensyaratkan `dbpolicy` **ditegakkan di runtime**, atau cukup audit perilaku + registry? Saat ini registry ada, tetapi `CheckWrite`/`CheckRead` tidak dipanggil. Bila ditegakkan, ini pekerjaan Fase 1 (WP-01/WP-02) yang harus masuk sebelum WP-12.
- [ ] **H-02 (P1)** **Work_base per user:** apakah G-CORE mensyaratkan `user_work_bases` + resolver (WP-08), atau cukup validasi work_base ada/aktif seperti sekarang? M2–M5 menyatakan WP-08; `catatanku.md` menyebut “work_base tervalidasi”. Putuskan satu tafsir.
- [ ] **H-03 (P1)** **Engine v2:** apakah `ENGINE_V2_ENABLED`, engine context, router split, dan table guard runtime harus selesai sebelum WP-12? Saat ini belum ada.
- [ ] **H-04 (P2)** **`work_bases.branch_id`:** kolom legacy dipertahankan atau dibersihkan dari response/skema.
- [ ] **H-05 (P1)** **SCH-01:** definisi karyawan aktif tetap ditunda; pastikan tidak ada modul yang mengubah definisi diam-diam.
- [ ] **H-06 (P2)** **`supervisor_breakdowns`:** tabel dipertahankan untuk Fase 2, dimigrasikan, atau dihapus.
- [ ] **H-07 (P1)** **Akses M9:** hanya superadmin adalah keputusan produk; konfirmasi atau tambah scope HR/manajemen.
- [ ] **H-08 (P1)** **Q-06..Q-15** yang masih terbuka di §17 rencana induk dicatat atau dinyatakan tidak menghalangi G-CORE.

### H.2 Risiko §14 yang harus dicek

| ID | Risiko | Status checklist |
|---|---|---|
| R-01 | Refactor modul memecah import/route | C-04, F-16 |
| R-02 | Normalisasi permission mengunci user | B-11, B-13, F-18 |
| R-03 | Definisi karyawan aktif salah | H-05, G-01 |
| R-04 | Tabel Supervisor tidak sinkron | Di luar G-CORE; dicatat untuk Fase 2 |
| R-05 | Formula Core/Supervisor divergen | Di luar G-CORE; formula bersama sudah ada |
| R-06 | Frontend Supervisor memanggil Core | Di luar G-CORE; B-21 |
| R-07 | Migrasi DB produksi gagal | D-07, G-06 |
| R-08 | Scope creep | Dokumen ini menjaga batas G-CORE |
| R-09 | Keputusan RBAC/tabel belum lengkap | H-01, H-02, H-08 |
| R-10 | Dua versi permission hidup terlalu lama | B-06, B-07, E-03 |
| R-11 | Modul Supervisor menulis tabel Core | D-05 (Fase 2) |
| R-12 | Supervisor dibangun sebelum Core stabil | Gate G-CORE |
| R-13 | Switch dashboard salah role | B-19 |
| R-14 | Dead code menumpuk | E-01..E-09 |

---

## 12. Urutan review yang diusulkan

| Tahap | Isi | Alasan |
|---|---|---|
| 1 | Bekukan baseline: review + commit perubahan Leave, catat `745581a`/commit baru, arsipkan route dump | Semua bukti harus menunjuk commit yang sama |
| 2 | Putuskan H-01/H-02/H-03 | Menentukan apakah G-CORE = kualitas modul saja atau termasuk fondasi Fase 1 |
| 3 | Jalankan seluruh tes ber-flag (F-04..F-15) | Menutup celah bukti terbesar |
| 4 | Route + RBAC audit (B) dan perbaiki Settings/Misc | Menutup P1 guard |
| 5 | Table ownership + read service audit (C/D) | Menutup P1 kontrak dan integritas |
| 6 | Dead code/route sweep (E) | Menutup syarat “hasil akhir bersih” |
| 7 | Rekonsiliasi (G) | Menutup syarat angka |
| 8 | Sign-off G-CORE | Baru setelah semua P0/P1 lulus |

---

## 13. Sign-off

| Gate | Bukti | Status | Tanggal | Reviewer |
|---|---|---|---|---|
| Build/vet/test | log perintah | ⬜ | | |
| Route matrix | route dump + matriks | ⬜ | | |
| RBAC matrix | hasil tes role | ⬜ | | |
| Table ownership | audit write + tes guard | ⬜ | | |
| Work_base | keputusan H-02 + tes | ⬜ | | |
| Read service | daftar kontrak + grep | ⬜ | | |
| Dead code/route | laporan sweep + daftar sunset | ⬜ | | |
| Rekonsiliasi | laporan angka + kode alasan | ⬜ | | |
| **G-CORE** | paket bukti lengkap | ⬜ | | |

---

## 14. Di luar cakupan dokumen ini

- WP-12 skema tabel Supervisor dan seluruh Fase 2–5.
- Engine Supervisor, endpoint `/api/v1/supervisor/**`, dan halaman Supervisor.
- Desktop offline (outbox, replika MySQL).
- SCH-01 implementasi definisi karyawan aktif.
- Redesign frontend dan perubahan kontrak API Core.

Semua item di atas baru boleh dimulai setelah G-CORE dinyatakan lulus dan user memberikan trigger Fase 2.
