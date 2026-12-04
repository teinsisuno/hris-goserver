
## kriteria aplikasi:
- satu aplikasi 2 engine core ntuk real penggajian fasilitas lengkap, perhitungan lengkap, dan tabel lengkap dan supervisor untuk pengawaran / dilihat oleh auditor external, fasilitas terbatas, perhitungan lengkap tersendiri dan tabel sebagian tersendiri.
- switch dashboard hanya untuk superadmin dan management (management view-only); switch hanya berpindah antar dashboard, bukan mengaktifkan/mematikan engine.
- satu aplikasi untuk satu cabang
- satu cabang satu aturan dan kebijakan
- satu aplikasi bisa mengelola lebih dari satu work_base

## Keputusan 4 Desember 2026 (mengikat)

1. **Urutan:** engine Supervisor dibangun setelah Core dinyatakan selesai (gate G-CORE). Tidak ada pekerjaan Supervisor yang mendahului gate itu.
2. **Database:** tetap satu database untuk kedua engine. Yang membedakan adalah **tabel di dalam database**: tabel Core vs tabel Supervisor. Tidak ada DSN/pool kedua.
3. **RBAC:** superadmin dapat melihat, membuat, mengubah, menghapus, dan mengatur V/C/U/D untuk **setiap role**. Superadmin juga memiliki akses penuh.
4. **Switch:** switch dashboard hanya privilege superadmin dan management. Management hanya boleh melihat (view-only). Switch hanya berpindah antar dashboard; kedua engine otomatis aktif di dashboard masing-masing, jadi tidak ada “mode engine” global.
5. **Karyawan aktif:** definisi yang ada sekarang masih perlu diperbaiki; perbaikan dijadwalkan terpisah dan bukan bagian perubahan besar.
6. **Hasil akhir bersih:** tidak ada dead code, dead route, komponen/endpoint/permission/tabel yang tidak terpakai. Setiap penghapusan harus tercatat dan diuji regresi.

User Management :  (1. Read/)
- role & permission base
- permission scope "V" = view, "C" = create, "U" = update, "D" = delete
- permission view = hanya bisa lihat, otomatis tidak bisa Create, Update, Delete. bila view tidak bisa view maka menu atau tombol atau halaman tidak tampil dan tidak bisa di akses, bila hanya view, maka tombol yang create, update, delete dan proses/generate, disable.
- **pengelolaan permission:** superadmin dapat melihat, membuat, mengubah, menghapus, dan mengatur V/C/U/D untuk setiap role.
- superadmin : full permission
- management : view-only (tidak boleh Create/Update/Delete, termasuk di dashboard Supervisor)
- role default lain = hrmanager
- role auditor dapat ditambahkan saat engine Supervisor dibangun.

**Matriks Permission V / C / U / D & Perilaku View / Action**
Setiap resource/modul memakai bitmask atau struktur boolean empat aksi: V (View), C (Create), U (Update), D (Delete).
Aturan Turunan Wajib
1.	Ketergantungan pada V (View):
    -	Jika V = false, maka C, U, D otomatis dianggap false meskipun di database tercatat aktif (normalisasi saat load permission).
    -	UI (web/): Menu sidebar, tab work_base/modul, route halaman, dan tombol aksi tidak dirender sama sekali.
    -	Backend (router): Semua endpoint GET, POST, PUT, PATCH, DELETE pada resource tersebut mengembalikan 403 Forbidden.
2.	Mode Read-Only (V = true, sedangkan C = false, U = false, D = false):
    -	UI (web/): Halaman dan tabel tetap tampil, tetapi tombol Tambah (Create), Edit (Update), Hapus (Delete), serta tombol Proses / Generate / Sync / Approve dirender dalam kondisi disabled (bukan hilang, sesuai spesifikasi kamu agar user tahu fiturnya ada namun terkunci).
    -	Backend (router): Endpoint GET diizinkan; semua endpoint mutasi (POST, PUT, PATCH, DELETE) dan endpoint aksi (*/process, */generate, */sync, */calculate) ditolak dengan 403 Forbidden.
3.	Pemetaan Aksi Proses / Generate:
    -	Aksi seperti payroll.generate, attendance.sync, attendance.process, pph.calculate, atau leave.approve dipetakan ke kebutuhan minimal C atau U (misalnya RequireAny("payroll", PermCreate, PermUpdate)), sehingga user yang hanya memiliki V otomatis tertolak di backend dan tombolnya disabled di frontend.

## Urutan Pengerjaan Modul (Core sudah ada; fokus perbaikan)

Core sudah berjalan. Pekerjaan berikut adalah perbaikan bertahap per modul, bukan pembangunan dari nol:

**Data Master → Org → Employee → Schedule → Kasbon → Leave → Attendance → BPJS → Non-Employee → PPh → Payroll → Report**

Alasan urutan:

- Data Master dan Org menjadi fondasi referensi dan penempatan.
- Employee menjadi entitas inti semua modul.
- Schedule dibutuhkan Leave dan Attendance.
- Kasbon hanya butuh Employee/Periode dan menjadi input Payroll.
- Leave dibutuhkan Attendance; Attendance menjadi input Payroll.
- BPJS dan Non-Employee dibutuhkan PPh; PPh dibutuhkan Payroll.
- Payroll merangkum semua modul; Report merangkum seluruh aplikasi.

Setiap modul selesai hanya jika: RBAC V/C/U/D berlaku, tabel miliknya dijaga, work_base tervalidasi, tes lulus, dan **tidak ada dead code/dead route** yang ditinggalkan.

## Kepemilikan Helper, Template Hitungan, dan Page Settings

- **`page_settings` adalah layanan platform lintas modul.** Setiap halaman/modul mendaftarkan `page_key` miliknya; semua modul membaca/menulis lewat service `platform/pagesettings`. M1 hanya membangun service dan guard, bukan pemilik seluruh isi tabel. Baca = `view settings` (V), simpan/reset = `manage page settings` (U/D).
- **Helper/formula murni** (tanpa akses DB/HTTP) masuk `internal/modules/shared/formula`. Dipakai Core dan Supervisor dengan policy berbeda sebagai parameter.
- **Template/config hitungan (data)** masuk modul pemilik hitungan:
  - `salary_components`, `thr_configs`, payroll calculator → **Payroll (M11)**
  - `overtime_rules`, `attendance_calculator_configs` → **Attendance (M7)**
  - `bpjs_configs` → **BPJS (M8)**
  - `pph_configs` → **PPh (M10)**
  - `report_configs` → **Report (M12)**
- **Helper domain ber-DB** (periode, work_base, penempatan, karyawan aktif) masuk `internal/domain`.
- **Format** uang/tanggal/angka masuk `internal/modules/shared/format` (backend) dan `composables/useCurrency`/`useDate` (frontend).
- **Policy engine** (aturan cabang, policy audit Core vs Supervisor) masuk `internal/engine/policy`; formula menerima policy sebagai parameter, bukan fork kode.

## Struktur Folder Backend

```
D:\hris-goserver\
├── cmd/
│   ├── hris/                     # entrypoint utama aplikasi cabang (Core lebih dulu; Supervisor menyusul)
│   ├── supervisor/               # opsional: binary terpisah setelah Core selesai, untuk isolasi proses
│   └── routedump/                # cetak semua route terdaftar beserta permission/dashboard guard
├── internal/
│   ├── auth/                     # login, token, RBAC (V/C/U/D), middleware guard; tanpa active-engine global
│   ├── config/                   # .env loader, config cabang, satu DATABASE_DSN, storage path
│   ├── db/                       # satu pool (*gorm.DB); guard/repository memisahkan tabel Core & Supervisor
│   ├── engine/                   # konteks engine ("core" vs "supervisor"), kebijakan cabang, resolver work_base
│   │   ├── core/                 # konteks & aturan engine Core (tabel Core, full calculation, full features)
│   │   └── supervisor/           # konteks & aturan engine Supervisor (tabel Supervisor, audit calculation)
│   ├── httpx/                    # kontrak respons standar, pagination/filter, helper error & 403
│   ├── domain/                   # kontrak & helper lintas modul (kebijakan cabang, work_base, periode, penempatan)
│   ├── platform/                 # layanan lintas modul: page settings, dsb. (bukan modul bisnis)
│   ├── router/                   # chi router, middleware auth/dashboard/work_base/permission, mount modul, SPA fallback
│   └── modules/                  # domain bisnis per engine + shared murni
│       ├── core/                 # modul engine Core (kalkulasi & fitur penuh)
│       │   ├── payroll/          # proses/generate gaji real, THR, BPJS, kasbon penuh
│       │   ├── pph/              # proses/generate PPh 21 penuh
│       │   ├── attendance/       # import log, sync, lembur, deteksi penuh + multi work_base
│       │   └── ...               # modul lain sesuai kebutuhan cabang di dashboard Core
│       ├── supervisor/           # modul engine Supervisor (perhitungan mandiri utk audit + fitur terbatas)
│       │   ├── payroll/          # kalkulasi/generate penggajian versi audit (aturan & tabel supervisor)
│       │   ├── attendance/       # data & kalkulasi kehadiran versi audit per work_base
│       │   ├── reports/          # laporan & ekspor khusus audit eksternal
│       │   └── ...               # hanya modul yang diizinkan di dashboard Supervisor
│       └── shared/               # formula/format murni tanpa akses DB; config/template data tetap di modul pemilik
├── web/                          # sumber Vue + Vite (dashboard switcher, work_base switcher, permission guard)
├── scripts/                      # skrip build, migrasi tabel Core & Supervisor, seed role/permission, verifikasi
├── local/                        # skrip operasional lokal (dev/start/stop/update)
├── storage/                      # direktori file (pisahkan folder core vs supervisor agar tidak tercampur)
├── docs/                         # dokumentasi arsitektur, matriks V/C/U/D, aturan kalkulasi Core vs Supervisor
└── .env                          # BRANCH_ID, DATABASE_DSN, DEFAULT_DASHBOARD, APP_PORT, WEB_DIR, STORAGE_DIR

``` 
## Route
- /admin = dashboard Core
- /supervisor = dashboard Supervisor
- switch hanya berpindah antar dashboard; kedua engine otomatis aktif di dashboard masing-masing
- setiap halaman ter representasikan di route 
- /{dashboard}/{modul}/{submenu}/{halaman}/{sub-halaman}
- contoh benar halaman daftar karyawan, /admin/employee/daftar-karyawan

## Struktur Folder Frontend

- tiap halaman memiliki folder sendiri
- seperti struktur foldernya nuxt

```
D:\hris-goserver\
├── cmd/
│   ├── hris/                         # entrypoint utama aplikasi (Core lebih dulu; Supervisor menyusul)
│   ├── supervisor/                   # opsional: binary terpisah setelah Core selesai, untuk isolasi proses
│   └── routedump/                    # cetak daftar route per dashboard & matriks permission V/C/U/D
├── internal/
│   ├── auth/                         # login, token/sesi, RBAC bitmask (V/C/U/D) & normalisasi; tanpa active-engine global
│   ├── config/                       # .env loader (BRANCH_ID, DATABASE_DSN, WEB_DIR, STORAGE_DIR)
│   ├── db/                           # satu pool (*gorm.DB) + guard/repository tabel Core & Supervisor
│   ├── engine/                       # kontrak engine ("core" vs "supervisor"), resolver dashboard, kebijakan cabang & resolver work_base
│   │   ├── core/                     # konteks & dependensi engine Core (tabel Core, full rules)
│   │   └── supervisor/               # konteks & dependensi engine Supervisor (tabel Supervisor, audit rules)
│   ├── domain/                       # kontrak/helper lintas modul (kebijakan tunggal cabang, work_base, periode, penempatan)
│   ├── platform/                     # layanan lintas modul: page settings, dsb. (bukan modul bisnis)
│   ├── httpx/                        # kontrak respons standar, pagination/filter, helper 403/validation
│   ├── router/                       # chi router: auth, route dashboard, work_base scope, permission guard, mount modul, SPA fallback
│   └── modules/
│       ├── core/                     # modul bisnis engine Core (akses & kalkulasi penuh)
│       │   ├── dashboard/            # API & agregasi Dashboard Core (data real penuh per work_base)
│       │   ├── payroll/              # proses/generate gaji real, THR, BPJS, slip penuh
│       │   ├── pph/                  # PPh 21 penuh
│       │   ├── attendance/           # log, sync, lembur, deteksi penuh
│       │   ├── settings/             # kebijakan cabang, sistem, payroll config
│       │   ├── kasbon/               # kasbon per periode
│       │   ├── nonemployee/          # freelance/intern/komisaris
│       │   ├── reports/              # laporan operasional & finansial penuh
│       │   └── ...                   # modul lain khusus Core (employees, employeedata, leave, schedule, org, dll.)
│       ├── supervisor/               # modul bisnis engine Supervisor (fasilitas terbatas & kalkulasi mandiri untuk audit)
│       │   ├── dashboard/            # API & agregasi Dashboard Supervisor (ringkasan audit per work_base)
│       │   ├── payroll/              # kalkulasi & data penggajian versi audit (aturan & tabel supervisor)
│       │   ├── attendance/           # rekap & kalkulasi kehadiran versi audit
│       │   ├── employees/            # data karyawan terbatas sesuai kebutuhan audit
│       │   ├── reports/              # laporan & ekspor khusus auditor eksternal
│       │   └── ...                   # hanya modul yang dibuka untuk dashboard Supervisor
│       └── shared/                   # formula murni tanpa akses DB langsung, konstanta, utilitas format
├── web/
│   ├── index.html
│   ├── vite.config.js
│   ├── package.json
│   ├── public/
│   ├── dist/                         # hasil build Vite yang disajikan Go (WEB_DIR)
│   └── src/
│       ├── app.js                    # bootstrap Vue + Pinia + Router + directive/helper permission
│       ├── App.vue
│       ├── src_css/
│       │   └── app.css               # token tema (termasuk pembeda visual Core vs Supervisor)
│       ├── router/
│       │   ├── index.js              # root router, guard auth, guard dashboard, guard V/C/U/D
│       │   ├── core.routes.js        # definisi route engine Core (Dashboard Core + 18 domain)
│       │   └── supervisor.routes.js  # definisi route engine Supervisor (Dashboard Supervisor + 7 domain)
│       ├── Stores/
│       │   ├── auth.store.js         # user, role (superadmin/management/hrmanager/auditor), allowedDashboards
│       │   ├── engine.store.js       # activeDashboard ("admin"|"supervisor"), switchDashboard(), activeWorkBase
│       │   ├── permission.store.js   # peta V/C/U/D per resource; berlaku lintas dashboard
│       │   └── ...                   # store domain lainnya
│       ├── composables/
│       │   ├── usePermission.js      # canView(), canCreate(), canUpdate(), canDelete(), canProcess()
│       │   ├── useEngine.js          # helper navigasi dashboard; bukan otorisasi; tanpa header engine
│       │   ├── useWorkBase.js        # filter & state multi work_base dalam 1 cabang
│       │   └── ...
│       ├── Components/
│       │   ├── Navigation/
│       │   │   ├── EngineToggle.vue  # tombol pindah dashboard (hanya superadmin/management; management view-only)
│       │   │   └── WorkBaseSelect.vue# pemilih work_base di dalam cabang aktif
│       │   ├── Table/                # DataTable.vue, Pagination.vue (otomatis terikat work_base & V/C/U/D)
│       │   ├── ReportPage/
│       │   └── Icons/
│       ├── Layouts/
│       │   ├── RootLayout.vue        # memilih AdminLayout (Core) vs SupervisorLayout (Supervisor)
│       │   ├── Admin/                # AdminLayout, Sidebar, Topbar (dengan DashboardSwitch & WorkBaseSelect), Footer
│       │   └── Supervisor/           # SupervisorLayout, Sidebar, Topbar (badge Audit + DashboardSwitch & WorkBaseSelect), Footer
│       └── Pages/
│           ├── Index.vue
│           ├── Auth/Login.vue
│           ├── Errors/Forbidden.vue  # halaman 403 saat akses tanpa permission View
│           ├── Admin/                # Halaman engine Core
│           │   ├── Dashboard/        # Dashboard Core (metrik real penuh, shortcut proses/generate)
│           │   ├── Payroll/
│           │   ├── Attendance/
│           │   ├── Settings/         # pengaturan kebijakan tunggal cabang & role/permission V/C/U/D
│           │   └── ...               # domain Core lainnya
│           └── Supervisor/           # Halaman engine Supervisor
│               ├── Dashboard/        # Dashboard Supervisor (ringkasan audit, status rekonsiliasi, ekspor)
│               ├── Payroll/
│               ├── Attendance/
│               ├── Reports/
│               └── ...               # domain Supervisor lainnya
├── scripts/                          # build, migrasi tabel Core & Supervisor dalam satu DB, seed role/permission
├── local/                            # skrip dev/start/stop/update lokal
├── storage/
│   ├── core/                         # file manager & ekspor engine Core
│   └── supervisor/                   # file manager & ekspor engine Supervisor (terisolasi)
├── docs/                             # spesifikasi arsitektur, matriks V/C/U/D, aturan kalkulasi Core vs Supervisor
└── .env                              # BRANCH_ID, DATABASE_DSN, DEFAULT_DASHBOARD, APP_PORT, WEB_DIR, STORAGE_DIR
```


## Karyawan aktif (status: perbaikan terjadwal)

> **Catatan 4 Des 2026:** aturan di bawah masih ambigu dan **tidak menjadi bagian perubahan besar**. Perbaikan definisi dijadwalkan terpisah, setelah Core stabil.

Aturan yang tertulis saat ini:

- employee dari work_base yang dipilih -> `employee_work_histories`
- `employee_work_histories->periode_aktif === true`
- `employee_work_histories->end_date` null dan `employee_work_histories->end_date` lebih lama dari `pay_periods->end_date`
- `employee_work_histories->start_date` lebih baru dari `pay_periods->start_date`

Yang perlu dikoreksi saat perbaikan terjadwal: `end_date` tidak bisa null sekaligus lebih besar dari `pay_periods.end_date`; arah `start_date` perlu dipastikan; dan definisi ini harus disatukan dengan `employee_period_members` yang dipakai payroll/absensi/cuti/kasbon.

Sementara itu, implementasi Daftar Karyawan yang berjalan memakai irisan periode (overlap):

`start_date <= pay_periods.end_date AND (end_date IS NULL OR end_date >= pay_periods.start_date)` dengan `periode_aktif = true` dan work_base terpilih. 