# Desain Engine Supervisor

**Tanggal:** 31 Desember 2026
**Status:** draf — menunggu persetujuan user
**Konteks:** `docs/catatanku.md`, `docs/rencana_pengerjaan_upgrade_v2.md`, `docs/daftar-tabel-engine-supervisor.md`

## 1. Intent dan Alasan

HRIS Go saat ini berjalan sebagai satu engine (Core). Frontend dashboard Supervisor sudah
lengkap (47 file halaman, 121 panggilan ke `/api/v1/supervisor/...`), tetapi backend
Supervisor belum ada: 0 route `/api/v1/supervisor/...`, tidak ada paket modul Supervisor,
dan 5 tabel warisan `supervisor_*` di skema kosong serta tidak direferensikan kode Go.

Engine Supervisor adalah dashboard audit untuk supervisor internal dan auditor eksternal:
fitur terbatas, **tabel sendiri** di database yang sama, **aturan dan hitungan sendiri**
yang sebagian besar sama dengan Core dengan beberapa perbedaan yang disengaja, terikat
**work_base**, dan Core hanya dibaca. Tujuannya agar angka yang diaudit dapat ditelusuri
ke data Supervisor sendiri dan jejak perubahan HR, terpisah dari operasional Core.

## 2. Goals, Non-Goals, Anti-Goals

### Goals

1. Engine Supervisor punya tabel `spv_*` sendiri di database yang sama dengan Core;
   Core tidak diubah oleh engine Supervisor.
2. Data Supervisor bersumber dari Core untuk Employee, Schedule, Cuti, dan Attendance
   (utama), dengan aturan/hitungan Supervisor sendiri saat memprosesnya.
3. HR dapat menyesuaikan data snapshot di Supervisor tanpa kehilangan penyesuaian saat
   data Core ditarik ulang.
4. Setiap penulisan ke tabel Supervisor tercatat di audit log khusus Supervisor.
5. Dashboard Supervisor berjalan dari data `spv_*`, terikat work_base, dengan route
   `/api/v1/supervisor/...`; tabel bersama hanya dibaca.

### Non-Goals

- Tidak membangun ulang seluruh UI Supervisor dari nol; halaman yang ada adalah acuan kontrak.
- Tidak membuat engine/modul Laporan di Supervisor (Supervisor tidak punya modul laporan).
- Tidak membuat tabel BPJS/PPh terpisah (disimpan di `spv_payroll_snapshoot`).
- Tidak membuat DSN/pool database kedua.
- Tidak menulis apa pun ke tabel Core atau ke tabel bersama dari dashboard Supervisor.
- Tidak mengubah perilaku/perhitungan Core.

### Anti-Goals

- Engine Supervisor yang menulis langsung ke tabel Core atau mengubah data Core adalah kegagalan.
- Data penyesuaian HR yang hilang saat tarik ulang adalah kegagalan.
- Penulisan tanpa jejak audit adalah kegagalan.

## 3. Batasan yang Disepakati

- **Database:** tetap satu database dengan Core. Keputusan struktur/skema database
  (pakai lama, ganti, atau buat baru) adalah keputusan user; desain ini memakai nama tabel
  `spv_*` yang ditetapkan user. 5 tabel lama `supervisor_*` tidak dipakai engine baru;
  nasibnya (dibuang/dibiarkan) ikut keputusan database user.
- **Work_base:** semua data Supervisor terikat work_base. Satu instance satu cabang,
  satu cabang bisa punya beberapa work_base.
- **Tabel bersama:** modul yang tidak disebut di bawah (master data, users, dll.)
  memakai tabel yang sama dengan Core dan **read-only** bagi Supervisor.
- **Core read-only:** Supervisor membaca tabel Core lewat query/lapisan read-only, tanpa
  perubahan skema/perilaku Core.
- **Bahasa & pola repo:** Go (chi + GORM/MySQL), pola `Mount(r, d)`; Vue 3 di `web/`;
  migrasi SQL manual di `scripts/YYYY-MM-DD-<nama>.sql` + pembaruan
  `internal/provision/sql/schema.sql` sesuai CLAUDE.md.

## 4. Keputusan yang Sudah Disepakati

### 4.1 Tabel Supervisor (`spv_*`)

| Tabel | Isi | Sumber data |
| --- | --- | --- |
| `spv_employee` | Snapshot karyawan, periode, group, gaji | Core, bisa disesuaikan HR |
| `spv_employee_contract` | Snapshot kontrak dan periode kerja | Core, bisa disesuaikan HR |
| `spv_schedule_roster` | Snapshot work_pattern, shift, holiday | Core, bisa disesuaikan HR |
| `spv_wp_shift` | Work_pattern dan shift milik Supervisor | Milik Supervisor |
| `spv_leave_request` | Request cuti + saldo rekap dalam satu tabel | Core, bisa diubah/ditambah HR |
| `spv_att_snapshoot` | Snapshot kehadiran, lembur, hari_kerja, status | Core (utama) atau Excel saat inspeksi |
| `spv_payroll_snapshoot` | Penggajian lengkap, termasuk BPJS dan PPh | Dihitung Supervisor |

Tabel audit log khusus Supervisor diusulkan terpisah: **`spv_audit_logs`** (keputusan
builder; lihat §4.6). Semua tabel `spv_*` memuat identitas work_base.

### 4.2 Sumber data per modul

- **Employee** (`spv_employee`, `spv_employee_contract`): data diambil dari Core lalu dapat
  disesuaikan HR di Supervisor. Core tidak berubah.
- **Schedule** (`spv_schedule_roster`, `spv_wp_shift`): roster/work_pattern/shift/holiday
  diambil dari Core lalu dapat disesuaikan HR; `spv_wp_shift` adalah work_pattern + shift
  milik Supervisor untuk menerapkan remap shift.
- **Cuti** (`spv_leave_request`): snapshot dari Core; HR dapat mengubah dan menambah
  snapshot tersebut (request dan saldo rekap ada di satu tabel).
- **Attendance** (`spv_att_snapshoot`):
  - Mode utama: data dari Core, dihitung ulang dengan aturan/hitungan Supervisor.
  - Mode inspeksi/demo: ambil data mentah dari Excel untuk **periode + work_base tertentu**,
    dan data itu menggantikan data Core-based untuk lingkup tersebut.
- **Payroll** (`spv_payroll_snapshoot`): dihitung engine Supervisor dari Attendance
  Supervisor sendiri (+ data snapshot karyawan/kontrak), bukan dari payroll Core.
  BPJS dan PPh disimpan di tabel ini; tidak ada tabel BPJS/PPh terpisah.
- **Shared tables:** read-only dari Supervisor (tulis tetap di Core).
- **Laporan:** tidak ada modul laporan di Supervisor.

### 4.3 Tarik data dari Core (sinkronisasi)

- **Manual:** tombol **"Update Data"** di dashboard Supervisor.
- **Otomatis:** setiap **tengah periode penggajian** dan **akhir periode penggajian**
  berdasarkan `pay_periods`.
- Cara pilihan user: manual + otomatis (opsi 3).
- Lingkup: per work_base; data berperiode (attendance, cuti, payroll) per work_base + periode.
- Setiap tarikan tercatat sebagai aktivitas/batch di audit log Supervisor.

### 4.4 Aturan tarik ulang (merge)

Saat data Core berubah dan ditarik ulang ke snapshot Supervisor:

- Baris yang **belum pernah diubah/ditambah HR** → diperbarui dari Core.
- Baris yang **sudah diubah atau ditambah HR** → dipertahankan, ditandai "diubah HR",
  dan dilewati oleh tarik ulang.
- Aturan ini berlaku untuk snapshot Employee, Schedule, dan Cuti.

### 4.5 Perbedaan hitungan Supervisor vs Core

Hitungan Supervisor hampir sama dengan Core. Perbedaan yang disengaja:

1. **Employee:** status kontrak karyawan dapat berbeda antara Core dan Supervisor.
2. **Schedule:** remap shift karyawan produksi — shift siang dan malam menjadi shift siang
   dengan pulang maksimal 23.00.
3. **Attendance:** jam lembur maksimal 3 jam untuk hari kerja; lembur hari Minggu dan
   holiday dihilangkan.
4. **Payroll:** tidak ada perbedaan hitungan (termasuk BPJS/PPh mengikuti hitungan Core).

Konfigurasi/aturan dasar dapat mengikuti Core (read-only) lalu penyesuaian di atas
diterapkan oleh engine Supervisor. Keputusan teknis apakah penyesuaian ini tetap atau
dapat dikonfigurasi per work_base diserahkan ke builder pada rencana teknis.

### 4.6 Audit log khusus Supervisor

- Semua **penulisan** ke tabel `spv_*` (create/update/delete, tarik data dari Core,
  import Excel, hitung payroll) dicatat di audit log khusus Supervisor:
  user/role, waktu, work_base, tabel + ID record, aksi, nilai sebelum → sesudah, dan
  sumber aksi (manual HR, tarik Core, import Excel, hitung, otomatis).
- **Tidak tercampur** dengan audit log Core. Aksi Core tidak masuk log Supervisor.
- **Penyamaran UI:** aksi oleh `superadmin` ditampilkan di UI audit log sebagai
  `hrbranch`; identitas asli (user id) tetap tersimpan di database.
- Asumsi builder (perlu koreksi bila salah): yang dicatat adalah perubahan data
  (create/update/delete/tarik/import/hitung); aktivitas lihat/ekspor/print tidak dicatat.

### 4.7 Arsitektur yang dipilih

Dipilih dari tiga pendekatan:

- **A. Modul Supervisor mandiri (dipilih)** — paket baru `internal/modules/supervisor/...`
  (mis. `employees`, `schedule`, `leave`, `attendance`, `payroll`, `auditlog`, `sync`),
  repository dan tabel `spv_*` sendiri, lapisan read-only ke Core, route
  `/api/v1/supervisor/...`. Core tidak disentuh; halaman Supervisor yang sudah ada
  diarahkan ke route ini.
- B. Pakai ulang modul Core dengan mode engine — ditolak: data HR bercampur alur Core,
  risiko menyentuh data Core besar, isolasi tabel tidak tegas.
- C. Proses/skema terpisah penuh — ditolak: tarik data, audit, dan deployment lebih rumit;
  database tetap satu.

### 4.8 Frontend

- Halaman Supervisor yang sudah ada di `web/src/Pages/Supervisor/**` menjadi acuan kontrak
  endpoint; semua panggilan ke endpoint Core diarahkan ke `/api/v1/supervisor/...`.
- Menu **Laporan** di dashboard Supervisor dihapus.
- Halaman yang memakai modul bersama (master data, dll.) menjadi read-only (tombol tulis
  disembunyikan/disabled).
- Tombol **Update Data** untuk tarik data manual; input Excel untuk inspeksi per
  work_base + periode.

## 5. Yang Diserahkan ke Builder (Rencana Teknis)

- Rancangan kolom dan indeks tiap tabel `spv_*` (termasuk kolom penanda "diubah HR",
  sumber data Core/Excel, work_base, periode, penanda batch, kolom audit).
- Definisi tepat "tengah periode" dan "akhir periode" dari `pay_periods` serta mekanisme
  penjalanan otomatis yang tersedia di repo.
- Pemetaan 121 panggilan frontend Supervisor ke endpoint baru dan penyesuaian halaman.
- Strategi membaca tabel Core (read service yang ada vs query read-only baru) dan aturan
  batas akses/permission untuk route Supervisor.
- Migrasi SQL bernomor, pembaruan `schema.sql`/seed instalasi baru, dan rollback.
- Rencana tes: unit test merge/preserve, aturan hitung berbeda (remap shift, batas lembur,
  hapus lembur Minggu/holiday), audit log, otorisasi/read-only, Excel import per
  work_base+periode, dan smoke test halaman Supervisor.
