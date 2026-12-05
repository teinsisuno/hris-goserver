# Laporan Konflik Upgrade v2

**Tanggal:** 4 Desember 2026
**Dasar analisis:** `docs/catatanku.md` (spesifikasi v2)
**Status:** analisis — belum ada perubahan kode
**Ruang lingkup:** seluruh backend Go (`cmd/`, `internal/`), frontend Vue (`web/src/`), konfigurasi, skrip, dan dokumentasi desain yang berlaku.
**Metode:** pembacaan kode dan dokumen, pencocokan target v2 dengan implementasi aktual, penghitungan pemakaian endpoint/permission. Klaim yang bergantung pada isi database produksi ditandai **perlu verifikasi runtime**.

---

## 1. Ringkasan Eksekutif

Aplikasi saat ini adalah **aplikasi satu engine (Core)** yang sudah berjalan untuk operasional HRIS: absensi, cuti, payroll, PPh, BPJS, laporan, dan master data. Frontend sudah memiliki dua area tampilan, `/admin` dan `/supervisor`, tetapi **area Supervisor belum memiliki backend sama sekali**. Jadi yang terlihat sebagai “dua engine” saat ini adalah **dua tampilan di atas satu engine dan satu database**.

Target v2 di `catatanku.md` menuntut perubahan yang lebih dalam daripada menambah halaman:

1. dua engine dengan batas otorisasi dan **kepemilikan tabel** yang nyata;
2. **tabel Supervisor tersendiri di dalam satu database** (bukan database terpisah);
3. perhitungan Supervisor yang mandiri;
4. RBAC V/C/U/D dengan normalisasi dan perilaku UI/backend yang seragam;
5. work_base sebagai konteks aktif, bukan sekadar tab;
6. satu definisi “karyawan aktif” yang dipakai lintas modul — **dijadwalkan sebagai perbaikan terpisah**.

### 1.1 Lima temuan yang paling menentukan

| # | Temuan | Status setelah keputusan 4 Des 2026 |
|---|--------|-------------------------------------|
| 1 | **Supervisor backend tidak ada.** Frontend Supervisor memanggil 121 endpoint `/api/v1/supervisor/...` di 31 file, tetapi tidak ada satu pun route `/api/v1/supervisor` di backend Go. | Tetap gap, tetapi **dikerjakan setelah Core selesai** (gate G-CORE). |
| 2 | **Pemisahan tabel Core vs Supervisor belum ada.** Database memang tunggal dan itu sesuai target; yang belum ada adalah kepemilikan tabel, guard akses tabel, dan pengisian tabel Supervisor. `supervisor_breakdowns` ada di DB yang sama tetapi tidak pernah diisi. | Berubah dari “database terpisah kurang” menjadi **“table ownership/guard belum ada”**. |
| 3 | **RBAC masih string permission, bukan V/C/U/D.** Ada 112 permission string unik di backend dan 113 di frontend; tidak ada bitmask, tidak ada normalisasi “V=false ⇒ C/U/D=false”. | Tetap gap. Target baru: **superadmin mengatur V/C/U/D setiap role**; management view-only. |
| 4 | **Switch dashboard belum dibatasi.** Tombol Admin ⇄ Supervisor digerakkan `switch application` di frontend; tidak ada pembatasan ke superadmin/management, dan management belum dipaksa view-only. | Target: switch **hanya superadmin dan management**, management view-only, dan switch **hanya berpindah dashboard**; kedua engine otomatis aktif. |
| 5 | **Definisi karyawan aktif tidak tunggal.** Daftar Karyawan memakai irisan `employee_work_histories`; payroll/absensi/cuti/kasbon memakai `employee_period_members`; board Karyawan Periode memakai “penempatan terakhir atau member”. Aturan literal di catatan juga kontradiktif. | **Ditunda**: masuk daftar perbaikan terjadwal, bukan blocker perubahan besar. |

### 1.2 Angka kunci

| Ukuran | Nilai aktual | Sumber |
|--------|--------------|--------|
| Binary backend | 1 (`cmd/hris`) | `cmd/` |
| Pool database | 1 (`DATABASE_DSN` / `DB_*`) | `internal/config/config.go`, `internal/core/deps.go` |
| Route API Supervisor di backend | **0** | pencarian `/api/v1/supervisor` di `internal/` |
| Panggilan frontend ke `/api/v1/supervisor/...` | **121 panggilan di 31 file** | `web/src/Pages/Supervisor` |
| Panggilan frontend Supervisor ke endpoint Core | **46 panggilan** (leave, payroll, employees, settings, bpjs, attendance) | `web/src/Pages/Supervisor` |
| Permission string backend | **112 unik** | `RequirePermission`, `perm(...)` |
| Permission string frontend | **sekitar 113 unik** | route map, sidebar, `can(...)` |
| Route frontend | **158 definisi `path:`** | `web/src/router/index.js` |
| Modul Go | 18 paket domain, semuanya flat di `internal/modules/` | `internal/modules/` |
| Migrasi otomatis | Tidak ada; skema dari dump/import manual | `README.md`, `docs/multi-instance.md` |
| Tabel Supervisor yang ditulis backend | **0**; `supervisor_breakdowns` hanya dibaca | `internal/modules/reports/handlers_payroll.go:571` |
| Storage | 1 root (`STORAGE_DIR`), tanpa `core/` dan `supervisor/` | `internal/config/config.go:31-38` |

### 1.3 Kesimpulan

Ini bukan pekerjaan “menambah engine Supervisor di samping engine Core”. Ini **refactor fondasi**: memisahkan batas engine, kepemilikan tabel, otorisasi, dan definisi data, lalu membangun Supervisor **setelah Core selesai**. Jika halaman Supervisor dipaksakan selesai lebih dulu tanpa fondasi, hasilnya adalah duplikasi endpoint Core dengan permission berbeda — persis pola yang sekarang sudah mulai terlihat dan justru melanggar tujuan isolasi.

Database tetap satu. Yang harus dibangun adalah **aturan tabel**: tabel mana milik Core, tabel mana milik Supervisor, tabel mana yang boleh dibaca Supervisor tetapi tidak boleh ditulis, dan bagaimana guard mencegah modul Supervisor menulis tabel Core.

Hasil akhir juga harus **bersih**: tidak ada dead code, dead route, komponen/permission/tabel zombie yang tertinggal. Karena itu setiap modul punya gate kebersihan, dan ada sweep akhir di Fase 6 (lihat §4.11 dan rencana §10A/§9).

### 1.4 Keputusan pemilik produk (4 Desember 2026)

| # | Keputusan | Konsekuensi pada laporan/rencana |
|---|-----------|----------------------------------|
| D-1 | Engine Supervisor dibangun **setelah Core selesai** (gate G-CORE). | Supervisor tidak masuk fase fondasi; rencana diberi gate dan urutan ulang. |
| D-2 | **Satu database** untuk kedua engine; pemisahan lewat **tabel** (tabel Core vs tabel Supervisor). | Hapus kebutuhan DSN/pool kedua, `DBSet`, dan ETL lintas database. Ganti dengan table ownership, repository/table guard, dan rekonsiliasi antar tabel. |
| D-3 | **Superadmin** dapat melihat, membuat, mengubah, menghapus, dan **mengatur V/C/U/D setiap role**. | RBAC tetap V/C/U/D; tambah UI matriks permission per role; management view-only. |
| D-4 | **Switch** hanya privilege **superadmin dan management**; management view-only; switch hanya antar **dashboard**; kedua engine otomatis aktif. | Tidak ada “mode engine” global atau token engine scope. Engine ditentukan route/dashboard; switch adalah navigasi. |
| D-5 | **Definisi karyawan aktif** diperbaiki **terjadwal**, terpisah dari perubahan besar. | Temuan K-28..K-32 menjadi backlog terjadwal; tidak memblokir Fase 1. |
| D-6 | **Hasil akhir bersih** — tidak ada dead code, dead route, komponen/permission/tabel zombie. | Setiap modul punya gate kebersihan; sweep akhir di Fase 6. |
| D-7 | **`page_settings` adalah layanan platform lintas modul**; helper/formula murni di `shared/formula`; template/config hitungan di modul pemilik. | M1 membangun service + registry `page_key`; setiap modul mendaftarkan `page_key`; formula tidak query DB. |

---

## 2. Kondisi Aktual

### 2.1 Arsitektur runtime

```
Vue SPA (web/src)
  ├── /admin/*        → halaman Core
  └── /supervisor/*   → halaman Supervisor (UI saja)
          │
          │ fetch /api/*
          ▼
Go chi router (internal/router/router.go)
  ├── auth.RequireAuth
  ├── auth.RequirePermission("<string>")
  └── 18 modul flat: employees, attendance, payroll, pph, reports, ...
          │
          ▼
  core.Deps{ DB *gorm.DB, Cfg, Auth }   ← satu pool MySQL
          │
          ▼
  Satu database (DB_NAME / DATABASE_DSN)
```

Tidak ada `internal/engine`, tidak ada `cmd/supervisor`, tidak ada middleware engine, dan tidak ada pemisahan tabel/guard. **Satu database bukan konflik** menurut keputusan D-2; yang belum ada adalah kepemilikan tabel dan guard yang memisahkan tabel Core dari tabel Supervisor. Tidak ada `X-Engine-Mode` dan tidak diperlukan, karena switch hanya navigasi dashboard (D-4).

### 2.2 Backend

- Entry point hanya `cmd/hris/main.go`. Ia membuka satu database (`db.Open(cfg.DSN)`), lalu menyerahkan `&core.Deps{DB: gdb, ...}` ke router.
- `internal/core/deps.go` adalah satu-satunya dependency bundle; isinya `DB`, `Cfg`, `Auth`.
- `internal/router/router.go` memanggil `Mount(r, d)` untuk 18 modul tanpa pembeda engine.
- `internal/auth` membaca tabel Spatie (`roles`, `permissions`, `model_has_roles`, `role_has_permissions`, `model_has_permissions`). Otorisasi memakai pencocokan string persis.
- `internal/domain/helpers.go` menyediakan helper periode, membership, penempatan, dan `SyncActivePeriod`.
- `cmd/routedump` mencetak route yang terdaftar; bisa dipakai untuk memverifikasi klaim “0 route supervisor”.

### 2.3 Frontend

- `web/src/router/index.js` mendefinisikan `/admin` dan `/supervisor` dalam satu router.
- `/admin` memakai `RootLayout` → `AdminLayout`; `/supervisor` langsung memakai `SupervisorLayout`.
- `ROUTE_PERMISSIONS` memetakan nama route → satu permission string. Guard router hanya memeriksa `meta.permission`.
- `Stores/auth.js` menyimpan `token`, `user`, `permissions`, `homeDashboard`, dan `canSwitchApplication`.
- `Stores/workBase.js` memuat daftar work_base untuk tab halaman; komentarnya tegas menyatakan work_base **bukan** pembatas akses dan **bukan** dimensi config.
- Tidak ada `Stores/engine.store.js`, `composables/useEngine.js`, `composables/useWorkBase.js`, `Components/Navigation/EngineToggle.vue`, atau `WorkBaseSelect.vue`.
- Tombol Admin ⇄ Supervisor ditulis inline di `Layouts/Admin/Topbar.vue` dan `Layouts/Supervisor/Topbar.vue`, hanya tampil bila `canSwitchApplication`.

### 2.4 RBAC aktual

- Permission adalah string bebas: `view employees`, `create employees`, `edit employees`, `delete employees`, `import employees`, `export employees`, `manage employee grouping`, `generate payroll`, `close payroll`, `lock payroll`, `sync attendances`, `calculate overtime`, `approve leave`, dan seterusnya.
- `User.Can(permission)` hanya `p == permission`.
- `RequirePermission` dan `RequireAnyPermission` hanya memeriksa string tersebut.
- Halaman Admin → Admin → tab Permissions hanya bisa membuat/mengubah `name` dan `guard_name`; tidak ada resource, scope, atau validasi terhadap route.
- Frontend punya heuristik `isReadOnly`: user dianggap read-only bila semua permission-nya berawalan `view`, `export`, `print`, atau `switch`. Heuristik ini tidak sama dengan “V=true, C/U/D=false”.

### 2.5 Work base dan karyawan aktif

Work_base sudah ada sebagai entitas (`work_bases`, `work_base_points`, `branch_id`) dan disebut di 602 baris kode backend. Namun pemakaiannya tidak seragam:

- Sebagian endpoint menerima `work_base_id` dan memfilternya.
- Sebagian memakai `all_work_bases=1` untuk melewati filter.
- Dashboard Core tidak memfilter work_base.
- Tidak ada daftar work_base yang diizinkan per user.
- Tidak ada work_base aktif global; tab aktif adalah state per halaman (`?tab=CODE`).

Definisi karyawan aktif saat ini bercabang:

1. **Daftar Karyawan** (`internal/modules/employees/employees.go:277-300`) memakai:
   `periode_aktif = 1`, `start_date <= P.end_date`, `(end_date IS NULL OR end_date >= P.start_date)`, dan `work_base_id` bila dipilih.
2. **Payroll, absensi, cuti, kasbon, dashboard** memakai `employee_period_members` (Karyawan Periode) sebagai gate.
3. **Board Karyawan Periode** (`internal/modules/employeedata/period.go:27-51`) memakai “penempatan terakhir di work base **atau** member periode”.
4. `SyncActivePeriod` (`internal/domain/helpers.go:85-93`) menandai baris dengan `start_date` terbaru sebagai `periode_aktif=1`, tanpa mempertimbangkan `end_date`.

### 2.6 Supervisor saat ini

- Frontend Supervisor terdiri dari 47 file halaman; 31 di antaranya memanggil endpoint `/api/v1/supervisor/...`, dan mencakup dashboard, absensi, payroll, THR, slip, cuti, karyawan, kontrak, BPJS, PPh, master, jadwal, dan laporan.
- Semua panggilan `/api/v1/supervisor/...` akan 404 karena backend tidak mendaftarkan route tersebut.
- Beberapa halaman Supervisor justru memanggil endpoint Core: 27 panggilan ke `/api/v1/leave`, 9 ke `/api/v1/payroll`, 6 ke `/api/v1/employees`, 2 ke `/api/v1/settings`, 1 ke `/api/v1/bpjs`, 1 ke `/api/v1/attendance`.
- Sidebar Supervisor memakai campuran permission Core (`view employees`, `view employee contracts`, `manage employee grouping`, `view rosters`, `view work patterns`, `view shifts`, `cancel leave`, `generate leave quota`) dan permission Supervisor (`view supervisor dashboard`, `view supervisor attendance`, dan seterusnya). Ini membuat batas engine makin kabur.
- `supervisor_breakdowns` hanya dibaca oleh laporan Core; tidak ada kode Go yang menulisnya. Komentar di `web/src/Pages/Admin/Reports/Payroll/Index.vue:43-45` menyatakan tabel itu “belum pernah terisi”.

### 2.7 Yang sudah baik dan harus dipertahankan

- Kontrak respons API sudah kompatibel dengan Laravel dan dipakai frontend lama (4 variasi envelope, snake_case, error 401/403/422).
- Modul Core sudah luas dan teruji (status board: 152 GET 200, smoke 15/15, 92 halaman Admin).
- `audit_logs` sudah ada dan dipakai dashboard.
- Work_base sudah menjadi dimensi data di banyak modul; tidak perlu dibangun dari nol.
- `httpx`, `domain`, dan pola `Mount(r, deps)` memudahkan pemecahan modul.
- Frontend Supervisor sudah menjadi “spec hidup” untuk endpoint yang dibutuhkan; 121 panggilan itu bisa dipakai sebagai daftar kontrak awal.

---

## 3. Target v2 vs Aktual

| # | Target di `catatanku.md` | Aktual | Status |
|---|--------------------------|--------|--------|
| 1 | Satu aplikasi, dua engine: Core dan Supervisor | Satu engine; Supervisor hanya UI | ❌ |
| 2 | Core: fasilitas lengkap, perhitungan lengkap, tabel Core lengkap | Core sudah lengkap secara fitur; satu database | 🟡 |
| 3 | Supervisor: fasilitas terbatas, perhitungan lengkap tersendiri, tabel Supervisor tersendiri | Tidak ada backend, tidak ada tabel Supervisor yang dikelola, tidak ada perhitungan | ❌ |
| 4 | Switch hanya superadmin/management (management view-only), hanya antar dashboard | Toggle UI berbasis `switch application`; tidak dibatasi role; management belum dipaksa view-only | 🟡 |
| 5 | Satu aplikasi untuk satu cabang | Satu instance per cabang lewat konvensi deploy; tidak ada `BRANCH_ID` | 🟡 |
| 6 | Satu cabang satu aturan/kebijakan | Config global per instance; scope kebijakan tidak eksplisit | 🟡 |
| 7 | Satu aplikasi mengelola lebih dari satu work_base | Sudah ada work_base dan filter, tetapi bukan konteks global | 🟡 |
| 8 | Permission V/C/U/D dengan normalisasi | String permission Spatie; tanpa normalisasi | ❌ |
| 9 | V=false ⇒ menu/route/tombol tidak tampil, backend 403 semua endpoint | Sebagian: sidebar/route menyembunyikan; backend per-route, tidak sistemik | 🟡 |
| 10 | V=true saja ⇒ tombol mutasi disabled, endpoint mutasi 403 | Sebagian: campuran hide/disable/redirect; tidak seragam | 🟡 |
| 11 | Proses/generate dipetakan ke C atau U | Memakai permission khusus (`generate ...`, `manage ...`) | ❌ |
| 12 | Struktur `cmd/{hris,supervisor,routedump}`, `internal/engine/{core,supervisor}`, `internal/modules/{core,supervisor,shared}` | Hanya `cmd/hris`, `cmd/routedump`; `internal/core` hanya Deps; modul flat | ❌ |
| 13 | Route `/{dashboard}/{modul}/{submenu}/{halaman}/{sub-halaman}` | Frontend `/admin` dan `/supervisor` ada; kedalaman dan penamaan tidak seragam; API Core tetap `/api/v1/...`; API Supervisor belum ada | 🟡 |
| 14 | Frontend punya engine store, useEngine, usePermission, useWorkBase, EngineToggle, WorkBaseSelect | Tidak ada; hanya topbar inline dan store workBase per halaman | ❌ |
| 15 | Storage `core/` dan `supervisor/` terpisah | Satu `storage/file-manager` | ❌ |
| 16 | `.env`: `BRANCH_ID`, `DATABASE_DSN`, `DEFAULT_DASHBOARD`, `WEB_DIR`, `STORAGE_DIR` | `DATABASE_DSN`/`DB_*`, `WEB_DIR`, `STORAGE_DIR` ada; `BRANCH_ID` dan `DEFAULT_DASHBOARD` belum | 🟡 |
| 17 | Skrip migrasi tabel Core & Supervisor dalam satu DB, seed role/permission | Tidak ada migration runner; 3 SQL ad-hoc; auth dari dump | ❌ |
| 18 | Karyawan aktif: definisi perlu diperbaiki, dijadwalkan terpisah | Definisi bercabang; aturan literal kontradiktif | ⏳ |

---

## 4. Daftar Konflik

**Legenda tipe:** `KONFLIK` = target dan aktual saling bertentangan; `GAP` = target belum ada; `AMBIGU` = target belum jelas; `RISIKO` = kondisi saat ini berbahaya walau target belum final.
**Severity:** `KRITIS` = menghalangi v2 atau melanggar isolasi/keamanan; `TINGGI` = harus selesai sebelum fitur Supervisor; `SEDANG` = penting tetapi bisa bertahap; `RENDAH` = rapi-rapi.

### 4.1 Engine, proses, dan isolasi

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-01 | KONFLIK | KRITIS | Target dua engine; aktual satu engine. Tidak ada konsep engine di backend, tidak ada engine context, tidak ada guard. Sesuai D-1, engine Supervisor dibangun setelah Core selesai. | `internal/core/deps.go:11-16`, `internal/router/router.go:49-66`, `cmd/hris/main.go:27-47` |
| K-02 | GAP | KRITIS | Target Supervisor punya backend; aktual 0 route `/api/v1/supervisor`, sementara frontend memanggil 121 kali. Dikerjakan setelah gate G-CORE (D-1). | pencarian `/api/v1/supervisor` di `internal/` = 0; `web/src/Pages/Supervisor/**` |
| K-03 | GAP | KRITIS | Target: satu database dengan **tabel Supervisor tersendiri** (D-2). Aktual: semua modul memakai tabel yang sama tanpa kepemilikan/guard tabel. | `internal/core/deps.go:12`, `internal/config/config.go:31-38` |
| K-04 | GAP | KRITIS | Target perhitungan Supervisor mandiri; aktual tidak ada kode perhitungan Supervisor dan `supervisor_breakdowns` tidak pernah ditulis. | `internal/modules/reports/handlers_payroll.go:571`; `web/src/Pages/Admin/Reports/Payroll/Index.vue:43-45` |
| K-05 | KONFLIK | TINGGI | Target Supervisor “fasilitas terbatas”; management view-only (D-3/D-4); aktual UI Supervisor mengekspos aksi tulis dan 46 panggilan ke endpoint Core. | `web/src/Pages/Supervisor/**`; contoh `Supervisor/Leave/Requests.vue` (approve/bulk-approve), `Supervisor/Employee/Karyawan/Create.vue` |
| K-06 | GAP | SEDANG | Target `cmd/supervisor` untuk isolasi proses; aktual hanya `cmd/hris`. Catatan menyebut ini opsional (“jika ingin isolasi proses terpisah”) dan menyusul setelah Core. | `cmd/` |
| K-07 | GAP | SEDANG | Target storage `core/` dan `supervisor/`; aktual satu root dan satu file-manager. Tidak bertentangan dengan D-2, tetapi belum dikerjakan. | `internal/config/config.go:20-38`, `storage/` |
| K-08 | GAP | TINGGI | Target `internal/modules/{core,supervisor,shared}` dan `internal/engine/{core,supervisor}`; aktual modul flat dan `internal/core` hanya dependency bundle. | `internal/modules/`, `internal/core/` |

**Uraian kritis K-01/K-02.** Frontend Supervisor bukan mockup kosong: ia sudah memuat 31 file dan memanggil endpoint dengan bentuk kontrak yang cukup spesifik (`/api/v1/supervisor/attendance/absensi`, `/api/v1/supervisor/payroll/breakdown`, `/api/v1/supervisor/reports/absensi`, dan seterusnya). Artinya, pekerjaan Supervisor bukan “desain dari nol”, tetapi “implementasi backend yang sudah punya calon kontrak”. Namun tanpa pemisahan engine dan tabel, implementasi itu akan cenderung menyalin modul Core dan memakai permission Core — persis yang harus dihindari. Sesuai D-1, implementasi ini menunggu Core selesai.

### 4.2 Konfigurasi, cabang, dan operasional

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-09 | GAP | SEDANG | Target env v2: `BRANCH_ID`, satu `DATABASE_DSN`, `DEFAULT_DASHBOARD`, `WEB_DIR`, `STORAGE_DIR`. `DATABASE_DSN` sudah ada; `BRANCH_ID` dan `DEFAULT_DASHBOARD` belum. Tidak ada dual DSN (D-2). | `internal/config/config.go:31-50`; `.env` hanya `APP_*`, `DB_*`, `WEB_DIR`, `STORAGE_DIR` |
| K-10 | KONFLIK | SEDANG | “Satu aplikasi untuk satu cabang” hanya konvensi deploy (satu folder/DB per cabang), bukan aturan kode. Tidak ada `BRANCH_ID`; query tidak memfilter `branch_id`. | `docs/multi-instance.md`; `internal/modules/org/company.go`; `work_bases.branch_id` |
| K-11 | AMBIGU | SEDANG | “Satu cabang satu aturan dan kebijakan” vs “satu aplikasi bisa mengelola lebih dari satu work_base”: belum jelas apakah kebijakan (payroll, BPJS, cuti, absensi) berlaku per cabang atau per work_base. | `catatanku.md` bagian kriteria aplikasi; config global di `internal/modules/settings`, `payroll/configs.go` |
| K-12 | GAP | TINGGI | Target skrip migrasi **tabel** Core & Supervisor dalam satu DB dan seed role/permission; aktual tidak ada migration runner, hanya 3 file SQL ad-hoc, dan data auth disalin dengan mysqldump. | `scripts/*.sql`; `docs/multi-instance.md` langkah 3 |

### 4.3 Engine toggle dan sesi

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-13 | KONFLIK | TINGGI | Target switch hanya superadmin/management, hanya antar dashboard, management view-only (D-4). Aktual `switch application` dapat diberikan ke siapa pun; tombol hanya navigasi UI; tidak ada pembatasan role. | `web/src/Layouts/Admin/Topbar.vue:33-35,59-69`; `web/src/Layouts/Supervisor/Topbar.vue:33-35`; `internal/auth/handlers.go:165-168` |
| K-14 | RISIKO | TINGGI | `switch application` dirujuk di `/api/user` dan topbar, tetapi tidak dipakai guard backend dan tidak ada di seed repo. Bisa tidak muncul untuk siapa pun, atau hanya ada di DB produksi. | `internal/auth/handlers.go:165-168`; `web/src/Stores/auth.js:59` |
| K-15 | GAP | TINGGI | Management belum dipaksa view-only. Tidak ada role/guard yang menolak C/U/D untuk management di kedua dashboard. | `internal/auth/auth.go:137-152`; `internal/auth/middleware.go:53-64` |
| K-16 | GAP | SEDANG | Target komponen switch dashboard (`EngineToggle.vue`, `engine.store.js`, `useEngine.js`) dengan semantik dashboard, bukan mode engine global; aktual tombol inline dan tidak ada state dashboard. | `web/src/Components/` (tidak ada `Navigation/`), `web/src/Stores/` |

**Uraian K-13/K-15.** Karena D-4 menetapkan switch hanya antar dashboard dan kedua engine otomatis aktif, tidak perlu “mode engine” global atau header engine. Yang tetap harus ditegakkan server:

- siapa yang boleh melihat dashboard Core dan dashboard Supervisor (permission dashboard);
- siapa yang boleh switch (superadmin/management);
- management hanya boleh V, tidak boleh C/U/D;
- user tanpa akses dashboard tidak bisa membuka route dashboard lewat URL langsung.

Jadi fokusnya bukan “engine sebagai batas otorisasi”, melainkan **akses dashboard + scope V/C/U/D + kepemilikan tabel**.

### 4.4 RBAC V/C/U/D

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-17 | KONFLIK | KRITIS | Target V/C/U/D (bitmask/boolean per resource); aktual 112 permission string berbasis verba. Tidak ada resource+scope. | `internal/auth/auth.go:30-37,137-152`; daftar permission di `internal/**` |
| K-18 | KONFLIK | KRITIS | Target V=false ⇒ C/U/D=false; aktual tidak ada normalisasi. User bisa punya `edit employees` tanpa `view employees`, dan `RequirePermission("edit employees")` tetap meloloskan. | `internal/auth/auth.go:30-37`; `internal/auth/middleware.go:53-64` |
| K-19 | KONFLIK | TINGGI | Target proses/generate dipetakan ke minimal C atau U (mis. `RequireAny("payroll", C, U)`); aktual memakai permission khusus `generate payroll`, `manage payroll periods`, `sync attendances`, `calculate overtime`. | `internal/modules/payroll/module.go:21-52`; `internal/modules/attendance/**` |
| K-20 | KONFLIK | TINGGI | Target V-only ⇒ tombol mutasi disabled (bukan hilang); aktual campuran: sebagian `v-if` menghilangkan tombol, sebagian `:disabled`, sebagian halaman redirect bila `isReadOnly`. | `web/src/Pages/Admin/Employees/Karyawan/Index.vue:192-212`; `web/src/Pages/Admin/Attendance/Consecutive/Index.vue:12-28`; `web/src/Pages/Admin/Employees/Documents/Index.vue:13-14` |
| K-21 | KONFLIK | TINGGI | `isReadOnly` frontend adalah heuristik prefix (`view/export/print/switch`), bukan V/C/U/D. User dengan hanya `export` dianggap read-only; user dengan `manage` dianggap bukan read-only walau tidak punya V. | `web/src/Stores/auth.js:5-7,48-53` |
| K-22 | RISIKO | TINGGI | Permission string tidak konsisten antar layer. Contoh: sidebar memakai `manage rosters`, route map memakai `generate rosters`; sidebar Supervisor memakai `view employee tax`, route map memakai `view supervisor pph`; backend memakai `view salary_grades` (underscore). | `web/src/Layouts/Admin/Sidebar.vue:69`; `web/src/router/index.js:444`; `web/src/Layouts/Supervisor/Sidebar.vue:39`; `web/src/router/index.js:501`; `internal/modules/settingsdata/module.go:117` |
| K-23 | GAP | TINGGI | UI admin permission hanya `name` + `guard_name`; tidak ada resource/scope, tidak ada validasi terhadap route, sehingga typo menjadi permission “hidup” yang tidak pernah cocok. | `web/src/Pages/Admin/Organization/Admins/Partials/PermissionsTab.vue:54-65` |
| K-24 | AMBIGU | SEDANG | Target role: `superadmin`, `management` (view-only), `hrmanager`; `auditor` ditambahkan saat Supervisor. Aktual produksi memakai `superadmin`, `hrmanager`, `hrbranch`, `hr_ast` (status board). Tidak ada seed role di repo. | `catatanku.md` bagian User Management; `docs/status-board.md` |
| K-25 | KONFLIK | KRITIS | Desain 23 Nov mengunci “jangan mengubah string permission” demi kompatibilitas Laravel; target V/C/U/D menuntut model baru. Perlu adapter, bukan penggantian langsung. | `docs/superpowers/specs/2026-11-23-hris-go-rewrite-design.md` aturan kompatibilitas #6 |

**D-3 — pengelolaan RBAC.** Superadmin harus bisa melihat, membuat, mengubah, menghapus, dan mengatur V/C/U/D untuk **setiap role**. Ini menambah kebutuhan yang belum ada di UI sekarang:

- matriks resource × V/C/U/D per role;
- validasi bahwa C/U/D tidak bisa aktif tanpa V;
- role `management` disimpan sebagai V-only dan guard backend menolak semua mutasi;
- audit log setiap perubahan permission role.

K-17..K-25 tetap berlaku; D-3 hanya menegaskan **siapa yang mengelola** dan **role mana yang view-only**.

**Uraian kritis K-17/K-18.** Aturan normalisasi adalah inti keamanan v2. Saat ini `permissionsFor` hanya mengumpulkan string; tidak ada tempat yang membersihkan C/U/D ketika V tidak ada. Konsekuensinya:

- user bisa diberi `edit employees` saja, lalu `PUT /api/v1/employees/{id}` lolos;
- sidebar mungkin menyembunyikan menu karena `view employees` tidak ada, tetapi API tetap terbuka;
- tombol di halaman lain bisa tetap aktif karena memeriksa permission tulis, bukan V.

Perbaikan tidak cukup menambah pengecekan di UI. Harus ada **satu fungsi normalisasi saat load permission** dan **satu guard resource-level** yang dipakai semua route.

### 4.5 Work base, cabang, dan karyawan aktif

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-26 | KONFLIK | TINGGI | Target work_base sebagai konteks aktif (pemilih di topbar, memengaruhi seluruh halaman); aktual work_base adalah tab per halaman dan secara eksplisit bukan pembatas akses/config. | `web/src/Stores/workBase.js:5-13`; `web/src/Pages/Admin/Reports/Payroll/Index.vue:38-67` |
| K-27 | GAP | TINGGI | Tidak ada pemetaan user → work_base. Supervisor/auditor bisa melihat semua work_base bila punya permission. | `internal/auth/auth.go:18-28` (User tidak punya work_base); `internal/modules/org/workbases.go` (work_base ada, tetapi bukan scope user) |
| K-28 | AMBIGU | SEDANG | Aturan literal “`end_date` null **dan** `end_date` lebih lama dari `pay_periods.end_date` **dan** `start_date` lebih baru dari `pay_periods.start_date`” tidak bisa dipenuhi satu baris. **Dijadwalkan (D-5)**; bukan blocker Fase 1. | `catatanku.md` bagian “Karyawan aktif” |
| K-29 | KONFLIK | SEDANG | Tidak ada satu definisi karyawan aktif. Daftar Karyawan memakai irisan histori; modul lain memakai `employee_period_members`; board memakai “penempatan terakhir atau member”. **Dijadwalkan (D-5).** | `internal/modules/employees/employees.go:277-300`; `internal/domain/helpers.go:35-46`; `internal/modules/employeedata/period.go:27-51` |
| K-30 | KONFLIK | SEDANG | `periode_aktif` adalah “baris terbaru”, bukan “baris yang beririsan dengan periode”. Untuk periode lampau, definisi ini bisa salah. **Dijadwalkan (D-5).** | `internal/domain/helpers.go:85-93`; `docs/superpowers/specs/2026-12-04-daftar-karyawan-periode-payroll-design.md` |
| K-31 | AMBIGU | SEDANG | Belum ada keputusan precedence: membership eksplisit vs hasil komputasi histori; bagaimana karyawan join/keluar di tengah periode; bagaimana karyawan dipinjamkan antar work_base. **Dijadwalkan (D-5).** | `catatanku.md` bagian “Karyawan aktif”; `internal/domain/helpers.go`; `employee_period_members` |
| K-32 | GAP | SEDANG | Tidak ada query/view canonical “karyawan aktif untuk work_base + periode” yang dipakai semua modul; 602 baris kode menyebut `work_base` dengan pola berbeda. **Dijadwalkan (D-5).** | `grep work_base internal/modules` = 602 baris |

**Uraian K-28/K-29.** Ini bukan lagi blocker perubahan besar; sesuai D-5, perbaikan definisi masuk paket terjadwal. Namun saat paket itu dikerjakan, tiga kemungkinan maksud aturan catatan tetap perlu diputuskan:

1. **Aktif pada akhir periode** — sudah bekerja sebelum/ketika periode berjalan dan masih bekerja sampai akhir periode. Berguna untuk komponen gaji penuh, tetapi mengecualikan karyawan yang resign di tengah periode.
2. **Beririsan dengan periode** — bekerja minimal satu hari dalam periode. Ini yang dipakai Daftar Karyawan sekarang dan paling aman untuk payroll/absensi.
3. **Aktif pada awal periode** — sudah bekerja saat periode mulai, tanpa melihat apakah resign kemudian.

Kalimat “`end_date` null dan `end_date` lebih lama dari `pay_periods.end_date`” terdengar seperti niat **1**; kalimat “`start_date` lebih baru dari `pay_periods.start_date`” terdengar seperti niat **2** tetapi dengan arah yang salah (seharusnya “lebih lama/lawan dari”). Rekomendasi: pakai **2 (overlap)** sebagai definisi dasar, lalu tambahkan pengecualian eksplisit lewat `employee_period_members` bila ada kebijakan khusus. Ini akan dikonfirmasi saat paket perbaikan terjadwal dikerjakan.

### 4.6 Route dan struktur frontend

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-33 | KONFLIK | SEDANG | Target route per dashboard `/{dashboard}/{modul}/{submenu}/{halaman}/{sub-halaman}`; aktual frontend memakai campuran kedalaman dan nama Inggris/Indonesia. API Core tetap `/api/v1/...` (disetujui Q-14), sedangkan API Supervisor belum ada. | `web/src/router/index.js:130-357`; `internal/router/router.go` |
| K-34 | GAP | TINGGI | Komponen target `EngineToggle.vue` (semantik: switch dashboard), `WorkBaseSelect.vue`, `useEngine.js`, `useWorkBase.js`, `usePermission.js` tidak ada. `usePermission` digantikan store wrapper; `workBase` store berbeda tujuan. | `web/src/Components`, `web/src/composables` |
| K-35 | KONFLIK | SEDANG | Target `RootLayout` memilih AdminLayout vs SupervisorLayout; aktual `RootLayout` hanya memilih landing vs router-view, dan `/admin` memakai nested layout, `/supervisor` langsung layout. | `web/src/Layouts/RootLayout.vue:17-23`; `web/src/router/index.js:145-152,291-295` |
| K-36 | RISIKO | SEDANG | 158 route dan tiga sumber permission (route map, sidebar, halaman) tidak sinkron; contoh `manage rosters` vs `generate rosters`, `view employee tax` vs `view supervisor pph`. | `web/src/router/index.js:363-510`; sidebar Admin/Supervisor |

### 4.7 Data dan perhitungan Supervisor

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-37 | GAP | KRITIS | Tidak ada kepemilikan/tabel Supervisor yang dikelola. `supervisor_breakdowns` berada di database yang sama tetapi hanya dibaca dan tidak pernah diisi. Ini sesuai arah D-2 (satu DB, tabel terpisah), tetapi mekanismenya belum ada. | `internal/modules/reports/handlers_payroll.go:571` |
| K-38 | GAP | KRITIS | Tidak ada mekanisme populate/read model tabel Supervisor, tidak ada batch, checksum, atau rekonsiliasi. Tidak ada ETL lintas database karena database memang tunggal (D-2). | `internal/` tidak memiliki paket populate/rekonsiliasi; `cmd/` tidak memiliki worker |
| K-39 | AMBIGU | TINGGI | Tabel mana yang dimiliki Supervisor, mana yang boleh dibaca dari tabel Core, dan mana yang disalin, belum didefinisikan. Pertanyaan “database terpisah” sudah dijawab D-2; yang tersisa adalah **table ownership**. | `catatanku.md` bagian kriteria + Keputusan 4 Des 2026 |
| K-40 | KONFLIK | TINGGI | “Perhitungan lengkap tersendiri” vs formula Core yang tertanam di modul (`payroll/util.go`, `gaji.go`, `pph`, `bpjs`). Tidak ada paket formula murni yang bisa dipakai dua engine dengan kebijakan berbeda. | `internal/modules/payroll/util.go`, `gaji.go`; `internal/modules/pph` |
| K-41 | GAP | TINGGI | Tidak ada role/constraint auditor read-only; management juga belum dipaksa view-only (D-3/D-4). UI Supervisor justru mengekspos write. | `web/src/Pages/Supervisor/**`; `internal/auth` tidak punya konsep auditor/management view-only |
| K-42 | RISIKO | TINGGI | Berpotensi dua sumber angka payroll dalam satu database (Core `pay_records` vs tabel breakdown Supervisor) tanpa rekonsiliasi. | `supervisor_breakdowns` vs `pay_records`; `internal/modules/reports/handlers_payroll.go` |

### 4.8 Keamanan dan kepatuhan

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-43 | RISIKO | TINGGI | Tidak ada pembatasan switch ke superadmin/management dan tidak ada enforcement management view-only. Route hanya memeriksa permission string; user yang memilikinya bisa membuka dashboard/endpoint terkait. | `internal/auth/middleware.go`; `internal/router/router.go`; `internal/auth/handlers.go:141-168` |
| K-44 | RISIKO | KRITIS | Halaman Supervisor memanggil 46 endpoint Core, termasuk mutasi (approve cuti, buat karyawan, kontrak, master). Management/auditor dapat menulis data Core bila permission Core-nya ada. | `web/src/Pages/Supervisor/**` |
| K-45 | RISIKO | TINGGI | Kewajiban 403 saat V=false tidak sistemik. Banyak route memakai group-level permission; sebagian endpoint mungkin tidak memeriksa permission resource yang sama. Perlu audit route-per-route. | `internal/modules/**/module.go`; `cmd/routedump` |
| K-46 | RISIKO | TINGGI | Storage tidak terisolasi; file manager Core dan Supervisor berbagi root. | `internal/config/config.go:20-38`; `internal/modules/misc/filemanager_guard.go` |
| K-47 | RISIKO | SEDANG | `audit_logs` ada, tetapi tidak immutable, tidak terpisah, dan tidak dirancang untuk auditor eksternal. | `internal/modules/misc/auditlog.go` |

### 4.9 Konflik dengan keputusan desain lama

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-48 | KONFLIK | TINGGI | Desain 23 Nov mengunci frontend Vue tidak diubah dan skema DB tidak diubah. Target v2 menambah komponen frontend, tabel Supervisor, dan RBAC baru. Urutan “Supervisor setelah Core” sejalan dengan desain lama, tetapi cakupan perubahannya lebih besar. | `docs/superpowers/specs/2026-11-23-hris-go-rewrite-design.md` (“Frontend dipertahankan”, “Skema TIDAK diubah”, “Supervisor B4 dikerjakan setelah Core”) |
| K-49 | RISIKO | SEDANG | Status board menyatakan “halaman Supervisor masih memanggil endpoint yang belum ada”. Ini konsisten dengan D-1 (Supervisor setelah Core), tetapi roadmap harus mencantumkan gate G-CORE agar tidak dianggap sudah selesai. | `docs/status-board.md` bagian “Yang belum” |
| K-50 | RISIKO | SEDANG | Zombie code: frontend Supervisor sudah ada dan terlihat seperti fitur, tetapi backend tidak ada. User bisa mengira fitur sudah siap. | `web/src/Pages/Supervisor/**`; 0 route backend |

### 4.10 Inkonsistensi di dalam catatan v2

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-51 | AMBIGU | RENDAH | Dua blok struktur folder sempat tidak identik. Sudah diselaraskan: `cmd/supervisor` tetap ada sebagai opsi dan disebut di kedua blok. | `catatanku.md` blok Backend & Frontend |
| K-53 | AMBIGU | SEDANG | Aturan route `/{engine}/{modul}/{submenu}/{halaman}/{sub-halaman}` tidak konsisten dengan contoh `/admin/employee/daftar-karyawan` yang hanya tiga segmen. | `catatanku.md` bagian Route |

**Catatan:** K-52 (perbedaan `.env`) dan K-54 (role auditor) sudah diselesaikan oleh D-2/D-3: `.env` memakai satu `DATABASE_DSN` + `DEFAULT_DASHBOARD`, dan role `auditor` ditambahkan saat Supervisor dibangun.

### 4.11 Dead code dan dead route

| ID | Tipe | Severity | Konflik | Bukti |
|----|------|----------|---------|-------|
| K-55 | GAP | TINGGI | Tidak ada inventaris resmi route/endpoint/komponen/permission yang dipakai vs tidak. Frontend punya 158 definisi route; backend tidak punya route Supervisor; banyak redirect legacy. Tidak ada CI yang mendeteksi route mati. | `web/src/router/index.js`; `cmd/routedump`; `scripts/extract-paths.mjs` |
| K-56 | RISIKO | TINGGI | Artefak zombie belum diklasifikasi: `supervisor_breakdowns` hanya dibaca, `switch application` tidak dipakai guard backend, halaman Supervisor memanggil endpoint yang tidak ada, dan beberapa redirect legacy dipertahankan tanpa tanggal sunset. | `internal/modules/reports/handlers_payroll.go:571`; `internal/auth/handlers.go:165-168`; `web/src/router/index.js:166,227-230,243-247,276` |
| K-57 | GAP | SEDANG | Tidak ada kebijakan sunset untuk permission/route/tabel lama. Adapter kompatibilitas bisa hidup selamanya dan menutupi dead code. | `internal/auth/auth.go`; `web/src/router/index.js`; `scripts/*.sql` |

**Keputusan yang dibutuhkan:** hasil akhir v2 harus bersih (ditambahkan pemilik produk 4 Des 2026). Artinya:

- setiap route Go dan route Vue punya status: aktif, redirect legacy (dengan tanggal hapus), atau dihapus;
- setiap komponen/store/composable yang tidak diimpor dihapus;
- setiap permission yang tidak dipakai route/sidebar/halaman dihapus atau dipetakan ulang;
- setiap tabel/kolom yang hanya dibaca dan tidak pernah diisi (mis. `supervisor_breakdowns` selama transisi) punya pemilik dan tanggal keputusan;
- CI gagal bila ada route/endpoint baru tanpa resource/scope, atau komponen/permission yatim.

**Rekomendasi alat:** `cmd/routedump` diperluas, `go vet`/`staticcheck`/`deadcode`, inventaris Vue (custom script atau `knip`), dan laporan diff route sebelum/sesudah setiap modul.

---

## 5. Pertanyaan Terbuka

Status setelah keputusan 4 Des 2026:

- **Sudah dijawab:** Q-03, Q-04, Q-05, Q-13, Q-14.
- **Sebagian dijawab:** Q-06 (management view-only sudah; batas tulis role supervisor masih terbuka), Q-15 (tabel tetap di DB yang sama; nasib tabel lama masih terbuka).
- **Dijadwalkan:** Q-01, Q-02 (paket perbaikan karyawan aktif).
- **Masih terbuka:** Q-07, Q-08, Q-09, Q-10, Q-11, Q-12.

### Q-01 — Definisi karyawan aktif (DIJADWALKAN, D-5)

Aturan literal di catatan:

> `periode_aktif === true`, `end_date` null **dan** `end_date` lebih lama dari `pay_periods.end_date`, `start_date` lebih baru dari `pay_periods.start_date`.

Masalah:

- `end_date` tidak bisa null sekaligus lebih besar dari `pay_periods.end_date`;
- `start_date` “lebih baru” dari awal periode akan mengecualikan karyawan yang sudah bekerja sebelum periode;
- tidak jelas apakah yang dimaksud “aktif pada akhir periode”, “beririsan dengan periode”, atau “aktif pada awal periode”.

**Pilihan:** (A) overlap — minimal satu hari bekerja dalam periode; (B) aktif sampai akhir periode; (C) aktif pada awal periode; (D) definisi lain.
**Rekomendasi:** A, dengan pengecualian eksplisit lewat `employee_period_members`.
**Status:** tidak memblokir Fase 1; dibahas saat paket perbaikan terjadwal dikerjakan.

### Q-02 — Precedence membership vs histori (DIJADWALKAN, D-5)

Apakah `employee_period_members` tetap menjadi override eksplisit (mis. karyawan titipan, pinjaman antar work_base), atau dihapus dan sepenuhnya diganti histori? Jika tetap, mana yang menang bila keduanya berbeda?

### Q-03 — Kepemilikan tabel Supervisor (DIPUTUSKAN arahnya oleh D-2; detail perlu disetujui)

Database tunggal. Tabel mana yang dimiliki Supervisor? Usulan awal:

| Kelompok | Pemilik | Sifat |
|----------|---------|-------|
| Karyawan, penempatan, kontrak | Core | Supervisor hanya baca |
| Absensi mentah / prepare | Core | Supervisor hanya baca / rekap |
| Payroll period, pay_records | Core | Supervisor tidak menulis |
| Breakdown/perhitungan audit | Supervisor | Sumber kebenaran Supervisor |
| Konfigurasi audit | Supervisor | Tabel terpisah dari config Core |
| Laporan/ekspor audit | Supervisor | Dibuat dari tabel Supervisor |

Yang perlu disetujui: daftar tabel final dan aturan baca/tulis per tabel.

### Q-04 — Cara Supervisor mengakses data Core (DIPUTUSKAN arahnya oleh D-2)

Karena database tunggal, tidak ada ETL lintas database. Pilihannya:

- (A) Supervisor membaca tabel Core secara **read-only** dan menulis hanya ke tabel Supervisor;
- (B) Supervisor menyalin sebagian data Core ke tabel snapshot Supervisor, lalu membaca snapshot itu.

Rekomendasi: A untuk data referensi, B hanya untuk data yang perlu dibekukan untuk audit. Perlu keputusan per tabel.

### Q-05 — Kewenangan switch (DIJAWAB D-4)

Switch hanya untuk **superadmin dan management**. Management view-only. Switch hanya berpindah dashboard; kedua engine otomatis aktif di dashboard masing-masing. Tidak ada token engine scope atau mode engine global.

### Q-06 — Batas tulis Supervisor (SEBAGIAN DIJAWAB)

Management view-only (D-3/D-4). Untuk role supervisor/auditor, aksi apa yang boleh? Usulan: hanya tulis ke **tabel Supervisor** (import snapshot, hitung breakdown, koreksi audit, ekspor). Tidak boleh membuat/mengubah karyawan, kontrak, cuti, payroll Core, atau konfigurasi Core. Bagian ini masih perlu persetujuan.

### Q-07 — Perhitungan Supervisor (KRITIS)

Apakah perhitungan Supervisor:

- (A) salinan formula Core dengan kebijakan berbeda;
- (B) subset formula Core (hanya komponen audit);
- (C) formula independen yang sengaja berbeda untuk pembanding?

Jika (A)/(B), formula murni harus diekstrak ke `modules/shared` agar tidak divergen. Jika (C), perlu dokumen aturan per komponen.

### Q-08 — Cabang vs work_base (SEDANG)

Kebijakan payroll/BPJS/cuti/absensi berlaku per cabang atau per work_base? Jika per work_base, tabel konfigurasi mana yang perlu kolom `work_base_id`? Jika per cabang, apakah work_base hanya dimensi data/laporan?

### Q-09 — Scope user ke work_base (TINGGI)

Apakah setiap user (terutama supervisor) harus dibatasi ke satu/beberapa work_base? Dari mana pemetaannya: tabel baru `user_work_bases`, kolom di `users`, atau diturunkan dari `employee_work_histories`? Apakah superadmin selalu melihat semua?

### Q-10 — Arti “satu aplikasi satu cabang” (SEDANG)

Apakah tetap satu instance per cabang (folder/DB/port), atau satu instance melayani banyak cabang? Catatan v2 menyebut `BRANCH_ID`; apakah `BRANCH_ID` hanya identitas, atau penentu filter semua query?

### Q-11 — Mapping proses ke V/C/U/D (TINGGI)

Untuk permission lama seperti `import`, `export`, `sync`, `generate`, `calculate`, `approve`, `lock`, `unlock`, `print`:

- `export`/`print` → V?
- `import` → C?
- `sync`/`calculate`/`generate` → C atau U?
- `approve`/`lock`/`unlock` → U?
- `manage` → C+U (+D)?

Perlu tabel keputusan resmi agar tidak ada tafsir ganda.

### Q-12 — Kompatibilitas permission lama (KRITIS)

Apakah `/api/user` tetap mengembalikan daftar permission string lama (agar halaman lama tidak pecah), sambil menambah field baru `scopes`? Atau frontend diubah serentak? Rekomendasi: adapter dua arah dan rilis bertahap.

### Q-13 — Role default (DIJAWAB sebagian oleh D-3/D-4)

Role minimum: `superadmin`, `management` (view-only), `hrmanager`. `auditor` ditambahkan saat engine Supervisor dibangun. Apakah `hrbranch` dan `hr_ast` tetap dipertahankan sebagai role operasional? Apakah role bisa dibuat bebas seperti sekarang?

### Q-14 — Route API dashboard (DIJAWAB sebagian oleh D-4)

Tidak ada “engine mode” global. Rekomendasi: pertahankan endpoint Core di `/api/v1/...`, tambahkan endpoint Supervisor di `/api/v1/supervisor/...`, dan tentukan akses lewat permission dashboard + route group. Switch hanya navigasi UI. Perlu dikonfirmasi apakah API Core perlu prefiks `/api/v1/core/...` (tidak disarankan karena memecah frontend lama).

### Q-15 — Nasib `supervisor_breakdowns` (SEDANG)

Tabel lama tetap berada di database yang sama. Apakah dipertahankan sebagai tabel Supervisor, diganti nama, atau dibuang setelah tabel baru siap? Siapa yang mengisi selama masa transisi?

---

## 6. Matriks Kesiapan

| Area | Kesiapan | Blocker utama |
|------|----------|---------------|
| Core operational | 🟢 Siap | Tidak ada; jangan dirusak saat refactor |
| Engine boundary | 🟠 Sebagian | K-01, K-03, K-43; dashboard switch perlu pembatasan |
| Supervisor backend | 🔴 Belum (setelah G-CORE) | K-02, K-37, K-38 |
| Supervisor tables | 🔴 Belum | K-03, K-12, K-39 |
| Supervisor calculation | 🔴 Belum | K-04, K-40 |
| RBAC V/C/U/D | 🔴 Belum | K-17, K-18, K-25; D-3 menambah UI matriks per role |
| Work_base active context | 🟠 Sebagian | K-26, K-27 |
| Active employee definition | ⏳ Dijadwalkan | K-28, K-29, K-30 (D-5) |
| Frontend dashboard switch | 🔴 Belum | K-34, K-35 |
| Migration/seed | 🔴 Belum | K-12 |
| Audit/read-only | 🟠 Sebagian | K-41, K-47 |
| Dead code/dead route | 🔴 Belum | K-55, K-56, K-57 |
| Documentation | 🟠 Sebagian | Catatan v2 belum menjadi aturan teknis |

---

## 7. Rekomendasi Arah

### 7.1 Prinsip

1. **Engine adalah batas dashboard dan tabel, bukan mode global.** Kedua engine otomatis aktif di dashboard masing-masing; yang dibatasi adalah akses dashboard, V/C/U/D, dan tabel yang boleh dibaca/ditulis.
2. **Satu definisi data, banyak pemakai.** Work_base dan periode harus punya satu query/domain service. Karyawan aktif menyusul di paket terjadwal (D-5).
3. **Aditif dulu, destruktif kemudian.** Permission lama tetap hidup selama migrasi; route Core tidak diubah; tabel Supervisor ditambahkan di database yang sama.
4. **Supervisor read-mostly.** Tulis hanya ke tabel Supervisor. Tidak ada mutasi tabel Core dari engine Supervisor.
5. **Fondasi sebelum fitur.** Jangan membangun 121 endpoint Supervisor sebelum table guard, RBAC adapter, dan gate G-CORE ada.
6. **Kompatibilitas adalah fitur.** Frontend lama dan API Core harus tetap berjalan selama transisi, dengan tanggal sunset yang jelas.
7. **Hasil akhir bersih.** Tidak ada dead code, dead route, komponen/permission/tabel zombie yang tertinggal setelah migrasi.

### 7.2 Keputusan arsitektur yang diusulkan

| Keputusan | Usulan | Alasan |
|-----------|--------|--------|
| Bentuk proses | Satu binary `cmd/hris` dengan dua route tree; `cmd/supervisor` opsional nanti | Paling murah; isolasi proses bisa ditambahkan tanpa mengubah kontrak |
| Urutan | Core diselesaikan lebih dulu → gate G-CORE → Supervisor | Sesuai D-1; menghindari Supervisor dibangun di atas fondasi yang berubah |
| Penentu akses | Route/dashboard + permission + scope V/C/U/D | Sesuai D-4; tidak ada mode engine global |
| Switch | Navigasi UI antar dashboard; hanya superadmin/management; management view-only | Sesuai D-4; tanpa token exchange |
| Header | Tidak ada `X-Engine-Mode`; engine ditentukan route | Menghindari rasa aman palsu |
| Database | Satu pool `*gorm.DB`; `engine.Context` + table ownership/repository guard | Sesuai D-2; tidak ada DBSet/pool kedua |
| Tabel Supervisor | Tabel `sup_*`/`supervisor_*` di database yang sama | Memenuhi “tabel sebagian tersendiri” |
| Akses data | Supervisor membaca tabel Core secara read-only; menulis hanya tabel Supervisor; snapshot opsional per tabel | Tidak perlu ETL lintas DB; isolasi tetap terjaga |
| Rekonsiliasi | Bandingkan tabel Core (`pay_records`) vs tabel Supervisor (`supervisor_breakdowns`) | Audit butuh bukti dan selisih yang dijelaskan |
| RBAC | Resource + scope V/C/U/D; superadmin mengatur matriks setiap role; management V-only | Sesuai D-3 |
| Work_base | Konteks aktif + validasi server + `user_work_bases` | Mencegah akses lintas work_base |
| Karyawan aktif | Paket perbaikan terjadwal; sementara pakai definisi berjalan | Sesuai D-5 |
| Page settings | `platform/pagesettings`; registry `page_key → pemilik`; semua modul lewat service | Sesuai D-7; setiap halaman punya pengaturan |
| Helper/formula | `modules/shared/formula` murni tanpa DB; menerima policy sebagai parameter | Dua engine memakai formula yang sama; tidak ada fork |
| Template/config hitungan | Milik modul yang menghitung: Payroll, Attendance, BPJS, PPh, Report | Tidak disalin ke `shared`; dibaca lewat service |
| Storage | `STORAGE_DIR/core`, `STORAGE_DIR/supervisor` | Isolasi file |

### 7.3 Yang tidak boleh dilakukan

- Menyalin endpoint Core menjadi `/api/v1/supervisor/...` dengan permission Core yang sama.
- Membuat database/pool/DSN kedua; database tetap satu (D-2).
- Menjadikan header atau state UI sebagai penentu akses engine.
- Mengubah string permission lama secara langsung tanpa adapter.
- Menghapus `employee_period_members` sebelum penggantinya terbukti.
- Menjalankan migrasi destruktif pada DB produksi tanpa freeze dan backup.
- Membiarkan halaman Supervisor memanggil endpoint Core “sementara”.
- Mencampur tabel Core dan Supervisor dalam satu modul tanpa guard.

### 7.4 Urutan besar

1. **Fondasi Core** — satu DB, table ownership/guard, engine context, route split, RBAC adapter, work_base context.
2. **Gate G-CORE** — Core stabil, tes hijau, tidak ada P0/P1.
3. **Supervisor tables & API** — tabel Supervisor, populate/read model, rekonsiliasi, dashboard/absensi/payroll audit/laporan.
4. **Frontend v2** — dashboard switch, workbase selector, permission directive, management view-only.
5. **Enforcement & migrasi** — V/C/U/D penuh, seed, audit route, cutover.
6. **Pembersihan** — inventaris route/kode/permission, hapus dead code dan dead route, hapus alias yang sudah melewati sunset, dokumentasi, pelatihan.
7. **Perbaikan terjadwal** — definisi karyawan aktif (D-5), di luar urutan besar.

Urutan modul Core di Fase 1B:

**Data Master → Org → Employee → Schedule → Kasbon → Leave → Attendance → BPJS → Non-Employee → PPh → Payroll → Report.**

Urutan ini mengikuti dependency, bukan urutan menu. Detail dan gate per modul ada di `docs/rencana_pengerjaan_upgrade_v2.md` §10A.

Detail lengkap ada di `docs/rencana_pengerjaan_upgrade_v2.md`.

---

## 8. Lampiran

### 8.1 Contoh pemetaan permission lama → V/C/U/D

| Permission lama | Resource | Scope turunan | Catatan |
|-----------------|----------|---------------|---------|
| `view employees` | `employees` | V | Dasar |
| `create employees` | `employees` | V+C | C otomatis butuh V |
| `edit employees` | `employees` | V+U | U otomatis butuh V |
| `delete employees` | `employees` | V+D | D otomatis butuh V |
| `import employees` | `employees` | V+C | Import = create massal |
| `export employees` | `employees` | V | Ekspor = baca |
| `manage employee grouping` | `employees` | V+C+U | Kelola = create+update |
| `terminate employees` | `employees` | V+U | Terminasi = update status |
| `view payroll` | `payroll` | V | |
| `generate payroll` | `payroll` | V+C | Proses = create |
| `close payroll` | `payroll` | V+U | Finalisasi = update |
| `lock payroll` / `unlock payroll` | `payroll` | V+U | |
| `manage payroll periods` | `payroll` | V+C+U+D | CRUD periode |
| `sync attendances` | `attendance` | V+C+U | Sinkron = tulis |
| `calculate overtime` | `attendance` | V+C+U | Hitung = tulis |
| `approve leave` | `leave` | V+U | |
| `view supervisor dashboard` | `supervisor.dashboard` | V | Resource terpisah |

Tabel ini baru usulan; keputusan final ada di Q-11.

### 8.2 Endpoint Supervisor yang hilang (ringkas; dikerjakan setelah G-CORE)

| Prefix | Jumlah panggilan | Contoh |
|--------|------------------|--------|
| `/api/v1/supervisor/master` | 42 | departments, positions, bpjs-configs, pph-configs, thr-configs, scan-detection, leave-settings |
| `/api/v1/supervisor/employee-data` | 37 | karyawan, contracts, kompensasi, bpjs, pph, karyawan-group |
| `/api/v1/supervisor/attendance` | 26 | absensi, import, roster, snapshot, lembur-staf, rekap |
| `/api/v1/supervisor/payroll` | 12 | breakdown, calculate, import, export, payslips, thr |
| `/api/v1/supervisor/reports` | 2 | absensi |
| `/api/v1/supervisor/dashboard` | 2 | dashboard, statistik |

### 8.3 Bukti utama

| Bukti | Lokasi |
|-------|--------|
| Satu DB di Deps | `internal/core/deps.go:11-16` |
| Router flat tanpa engine | `internal/router/router.go:49-66` |
| Config satu DSN (sesuai D-2) | `internal/config/config.go:31-50` |
| Permission string exact match | `internal/auth/auth.go:30-37`; `internal/auth/middleware.go:53-64` |
| `switch application` hanya UI | `internal/auth/handlers.go:165-168`; `web/src/Layouts/Admin/Topbar.vue:59-69` |
| Route map frontend | `web/src/router/index.js:363-510` |
| Guard frontend | `web/src/router/index.js:534-573` |
| `isReadOnly` heuristik | `web/src/Stores/auth.js:48-53` |
| Work_base bukan access boundary | `web/src/Stores/workBase.js:5-13` |
| Aktif Daftar Karyawan | `internal/modules/employees/employees.go:277-300` |
| Membership | `internal/domain/helpers.go:35-46` |
| Board Karyawan Periode | `internal/modules/employeedata/period.go:27-51` |
| `supervisor_breakdowns` tidak terisi | `web/src/Pages/Admin/Reports/Payroll/Index.vue:43-45` |
| Status Supervisor belum | `docs/status-board.md` |
| Desain lama mengunci frontend/skema | `docs/superpowers/specs/2026-11-23-hris-go-rewrite-design.md` |

---

**Catatan penutup:** laporan ini sudah diperbarui dengan keputusan pemilik produk 4 Desember 2026. Q-03/Q-04/Q-05/Q-13/Q-14 sudah menjadi baseline; Q-01/Q-02 ditunda ke SCH-01; Q-06..Q-12 masih terbuka dan harus masuk ADR Fase 0 sebelum Fase 1 dikunci. Urutan modul Core ada di `docs/rencana_pengerjaan_upgrade_v2.md` §10A.
