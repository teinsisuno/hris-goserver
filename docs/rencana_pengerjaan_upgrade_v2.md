# Rencana Pengerjaan Upgrade v2

**Tanggal:** 4 Desember 2026
**Dasar:** `docs/catatanku.md` dan `docs/laporan_konflik_upgrade_v2.md`
**Status:** rencana — menunggu keputusan pada §17 sebelum Fase 1 dimulai
**Sifat:** rencana induk; setiap paket kerja tetap diturunkan menjadi rencana teknis dan tes tersendiri.

---

## 1. Tujuan dan Non-Goal

### 1.1 Tujuan

1. Menjadikan **Core** dan **Supervisor** dua engine yang nyata: batas route, batas dashboard, batas otorisasi, dan batas perhitungan.
2. Menyediakan **tabel Supervisor tersendiri di dalam satu database**, berisi hasil perhitungan audit, tanpa mengganggu tabel Core.
3. Menerapkan **RBAC V/C/U/D** dengan normalisasi, guard backend resource-level, dan perilaku UI yang seragam; **superadmin mengatur V/C/U/D setiap role**, management view-only.
4. Menjadikan **work_base** konteks aktif yang tervalidasi server, bukan sekadar tab halaman.
5. Menyediakan **switch dashboard** hanya untuk superadmin/management, hanya antar dashboard; kedua engine otomatis aktif.
6. Menjaga **kompatibilitas** API Core dan frontend lama selama transisi.
7. Menyediakan **jejak audit dan rekonsiliasi** yang layak untuk auditor eksternal.
8. **Menunda** definisi karyawan aktif ke paket perbaikan terjadwal (D-5).
9. **Hasil akhir bersih:** tidak ada dead code, dead route, komponen/permission/tabel zombie; setiap penghapusan tercatat dan diuji regresi.

### 1.2 Non-goal fase ini

- Menulis ulang seluruh frontend Vue dari nol.
- Membuat database/DSN/pool kedua; database tetap satu (D-2).
- Membangun engine Supervisor sebelum gate **G-CORE**.
- Mengubah skema tabel Core yang sudah dipakai produksi tanpa alasan yang disetujui.
- Memindahkan data historis seluruh cabang sekaligus.
- Membangun desktop offline.
- Menjadikan `cmd/supervisor` sebagai binary wajib; itu opsional setelah engine stabil.
- Menghapus `employee_period_members` sebelum pengganti terbukti dan disetujui.
- Menjadikan definisi karyawan aktif sebagai blocker Fase 1 (D-5).
- Mempertahankan dead code/dead route “untuk jaga-jaga” tanpa tanggal sunset.

### 1.3 Asumsi

- Satu instance aplikasi melayani satu cabang, sesuai `docs/multi-instance.md`.
- Database produksi adalah salinan MySQL dengan data nyata; tidak ada AutoMigrate.
- Database tunggal dipakai kedua engine; pemisahan lewat tabel.
- Tim kecil (indikatif 2 backend + 1 frontend); estimasi waktu harus dikalibrasi ulang.
- Core tidak boleh berhenti beroperasi selama refactor.

---

## 2. Strategi Eksekusi: Big Change lalu Incremental

### 2.1 Definisi “perubahan besar”

Perubahan besar adalah **Fase 1**: memindahkan batas engine, kepemilikan tabel, otorisasi, dan konteks work_base. Setelah Fase 1 selesai, aplikasi secara struktur sudah siap v2, tetapi fitur Supervisor belum dibangun. **Engine Supervisor baru dimulai setelah gate G-CORE** (D-1). Fase 1 harus bisa dinyalakan/dimatikan dengan feature flag dan tidak mengubah perilaku Core saat flag mati.

Definisi karyawan aktif **tidak** termasuk Fase 1; ia masuk paket perbaikan terjadwal (D-5).

### 2.2 Definisi “perubahan kecil bertahap”

Setelah Fase 1, setiap perubahan harus:

- hanya menyentuh satu modul atau satu resource;
- punya tes regresi;
- bisa dirilis sendiri;
- tidak mengubah kontrak API Core;
- tidak memerlukan freeze produksi;
- menghapus artefak yang digantikannya, atau mencatat tanggal sunset.

### 2.3 Feature flag

| Flag | Fungsi | Default |
|------|--------|---------|
| `ENGINE_V2_ENABLED` | Mengaktifkan engine context/router split | `false` saat rilis pertama |
| `RBAC_V2_ENABLED` | Mengaktifkan normalisasi dan guard V/C/U/D | `false` sampai migrasi permission selesai |
| `DASHBOARD_SWITCH_ENABLED` | Menampilkan switch dashboard untuk superadmin/management | `true` setelah RBAC siap |
| `SUPERVISOR_ENGINE_ENABLED` | Mengaktifkan route dan UI Supervisor | `false` sampai G-CORE dan tabel Supervisor siap |
| `SUPERVISOR_READONLY` | Memaksa seluruh aksi tulis tabel Supervisor ditolak | `true` untuk management/auditor |
| `ACTIVE_EMPLOYEE_V2` | Memakai query karyawan aktif canonical | `false` sampai paket perbaikan terjadwal selesai |

### 2.4 Alur besar

```
Fase 0  Keputusan & desain rinci
   │
Fase 1  PERUBAHAN BESAR (Core): engine boundary, satu DB + table ownership,
        RBAC V/C/U/D, work_base, dashboard switch
   │
Fase 1B Modul Core bertahap: M1 Data Master → ... → M12 Report (lihat §10A)
   │
G-CORE  Gate: Core selesai & stabil (D-1)
   │
   ├── Fase 2  Tabel Supervisor & populate/rekonsiliasi
   ├── Fase 3  Supervisor API
   ├── Fase 4  Frontend v2 & UX
   └── Fase 5  Enforcement, migrasi, cutover
          │
       Fase 6  Cleanup & dokumentasi
          │
       SCH-01  Perbaikan terjadwal: definisi karyawan aktif (D-5)
```

Fase 2–4 boleh berjalan sebagian paralel setelah G-CORE, dengan urutan dependency di §10. SCH-01 boleh berjalan paralel setelah Core stabil, tetapi tidak boleh mengubah definisi yang dipakai Supervisor tanpa persetujuan.

**Ringkasan urutan modul Fase 1B:**

**Data Master → Org → Employee → Schedule → Kasbon → Leave → Attendance → BPJS → Non-Employee → PPh → Payroll → Report.**

Detail, prasyarat, dan gate per modul ada di §10A.

---

## 3. Fase 0 — Keputusan dan Desain Rinci

**Tujuan:** mengubah pertanyaan terbuka menjadi keputusan tertulis yang bisa dikoding.
**Durasi indikatif:** 3–5 hari.
**Gate:** tidak ada coding Fase 1 sebelum ADR disetujui.

### 3.1 Deliverable

| ID | Deliverable | Isi | Menjawab |
|----|-------------|-----|----------|
| D-01 | ADR engine/dashboard | Bentuk proses, penentu akses dashboard, switch navigasi, tanpa header/token engine | D-1, D-4, Q-14 |
| D-02 | ADR database | Satu pool, table ownership Core vs Supervisor, storage | D-2, Q-03, Q-04 |
| D-03 | Matriks kepemilikan tabel | Tabel Core vs Supervisor vs read-only/snapshot | Q-03 |
| D-04 | ADR RBAC | Resource, scope, mapping permission lama, adapter, UI matriks per role | D-3, Q-11, Q-12 |
| D-05 | ADR role | Superadmin, management view-only, hrmanager, auditor | D-3, D-4, Q-13 |
| D-06 | ADR work_base | Konteks global, user-workbase, validasi | Q-08, Q-09 |
| D-07 | ADR cabang | `BRANCH_ID`, satu instance per cabang, validasi | Q-10 |
| D-08 | **Ditunda** — definisi karyawan aktif | SQL canonical + kasus join/keluar/pinjam, dibahas di SCH-01 | D-5, Q-01, Q-02 |
| D-09 | Kontrak Supervisor | Daftar endpoint dari 121 panggilan frontend, versi final | Q-06, Q-07 |
| D-10 | Rencana migrasi | Urutan, backfill tabel, rekonsiliasi, rollback | Q-04, Q-12 |

### 3.2 Keputusan yang harus tertulis

**Sudah diputuskan (4 Des 2026):**

1. Database tunggal; pemisahan lewat tabel (D-2).
2. Switch hanya superadmin/management, management view-only, hanya antar dashboard (D-4).
3. Superadmin mengatur V/C/U/D setiap role (D-3).
4. Supervisor dibangun setelah Core selesai (D-1).
5. Definisi karyawan aktif ditunda ke SCH-01 (D-5).

**Masih harus ditulis di ADR/Fase 0:**

6. Tabel yang dimiliki Supervisor dan aturan baca/tulis per tabel.
7. Cara Supervisor mengakses tabel Core: read-only langsung atau snapshot per tabel.
8. Batas tulis role supervisor/auditor (management sudah view-only).
9. Formula Supervisor: salinan, subset, atau independen.
10. Scope kebijakan: cabang atau work_base.
11. Pemetaan user → work_base.
12. Arti `BRANCH_ID`.
13. Mapping permission lama → V/C/U/D.
14. Kompatibilitas `/api/user`.
15. Role `hrbranch`/`hr_ast` dan pembuatan role bebas.
16. Nasib `supervisor_breakdowns`.

### 3.3 Gate Fase 0

- Semua ADR ditandatangani pemilik produk.
- Matriks kepemilikan tabel disetujui.
- Kontrak switch dashboard (superadmin/management, management view-only) disetujui.
- Tidak ada pertanyaan §17 yang masih terbuka untuk item yang menghalangi Fase 1. Definisi karyawan aktif (SCH-01) tidak termasuk gate ini.

---

## 4. Fase 1 — Perubahan Besar (Fondasi)

**Tujuan:** aplikasi punya engine boundary, satu database dengan table ownership, RBAC adapter, work_base context, dan dashboard switch yang dibatasi — tanpa mengubah perilaku Core saat flag mati.
**Durasi indikatif:** 3–5 minggu.
**Gate:** semua tes regresi Core lulus; flag mati = perilaku lama; flag hidup = perilaku baru teruji.

### WP-01 — Config, satu database, dan table guard

**Scope**

- Tambah `Config`:
  - `BranchID`
  - `DSN` (satu; alias `DATABASE_DSN`/`DB_*` untuk kompatibilitas)
  - `DefaultDashboard`
  - `StorageDir` + turunan `core/`, `supervisor/`
  - `EngineV2Enabled`, `RBACV2Enabled`, `DashboardSwitchEnabled`, `SupervisorEngineEnabled`
- **Tidak ada** `db.Set`, `CoreDSN`, atau `SupervisorDSN` (D-2).
- Buat `internal/db/policy`:
  ```go
  type Owner string // "core" | "supervisor"

  type TablePolicy struct {
      Table string
      Owner Owner
  }

  // Guard menolak query yang menulis tabel milik engine lain.
  func (p TablePolicy) Check(engine Engine, operation string) error
  ```
- Daftar tabel Core dan Supervisor disimpan di satu file konfigurasi (bukan tersebar).
- Validasi startup:
  - `DSN` wajib.
  - `BRANCH_ID` dicocokkan dengan `work_bases.branch_id`/`branches`; gagal start bila tidak cocok.
  - Jika `SUPERVISOR_ENGINE_ENABLED=true`, migrasi tabel Supervisor wajib sudah diterapkan; jika belum, route Supervisor mengembalikan 503.
- Jangan mengubah `db.Open` lama; tetap satu pool.

**File utama:** `internal/config/config.go`, `internal/db/db.go`, `internal/db/policy`, `cmd/hris/main.go`.

**Acceptance**

- `go build ./...` lulus.
- Dengan env lama, aplikasi tetap berjalan seperti sekarang.
- Tidak ada DSN/pool kedua di config.
- `StorageDir/core` dan `StorageDir/supervisor` dibuat otomatis dan tidak saling menimpa.
- Unit test table guard: modul Supervisor tidak bisa menulis tabel Core; modul Core tidak bisa menulis tabel Supervisor.

### WP-02 — Engine contract dan context

**Scope**

- Buat `internal/engine`:
  ```go
  type Engine string
  const (
      Core       Engine = "core"
      Supervisor Engine = "supervisor"
  )
  type Context struct {
      Engine Engine
      DB     *gorm.DB // satu pool yang sama
      Policy *dbpolicy.TablePolicy
      Cfg    config.Config
      Auth   *auth.Manager
  }
  ```
- `Context` dipilih oleh middleware berdasarkan **route/dashboard**, bukan token scope atau header.
- Tambah `internal/engine/policy` untuk aturan cabang/work_base yang berlaku di kedua engine.
- Ganti `core.Deps` secara bertahap: pertahankan alias `type Deps = engine.Context` atau adapter agar modul lama tidak perlu diubah serentak.
- Modul Supervisor hanya boleh mengakses tabel Supervisor untuk write; tabel Core untuk read.

**File utama:** `internal/engine/`, `internal/core/deps.go`, `internal/router/router.go`.

**Acceptance**

- Unit test: `Context.DB` menunjuk pool yang sama untuk kedua engine.
- Tidak ada modul yang bisa mengakses `*gorm.DB` tanpa table policy; hanya lewat context/repository.
- Modul lama tetap kompilasi.
- Supervisor write ke tabel Core ditolak oleh guard, bukan hanya oleh code review.

### WP-03 — Router split, dashboard guard, dan management view-only

**Scope**

- Pisahkan registrasi route:
  - Core: `/api/v1/...` (tidak berubah).
  - Supervisor: `/api/v1/supervisor/...` (baru; dikerjakan setelah G-CORE).
- Tambah middleware `RequireDashboard(dashboard)`:
  - Core: permission `view admin dashboard`;
  - Supervisor: permission `view supervisor dashboard`;
  - menolak 403 bila tidak punya akses;
  - menulis `engine`/`dashboard` ke context.
- Tambah `RequireManagementReadOnly`:
  - jika role user `management`, semua POST/PUT/PATCH/DELETE ditolak 403;
  - GET tetap diizinkan.
- **Tidak ada** `POST /api/engine/switch`, token exchange, atau `X-Engine-Mode`.
- Tambah `GET /api/dashboards`:
  - mengembalikan daftar dashboard yang boleh diakses;
  - menandai `can_switch` hanya untuk superadmin/management.
- Switch di frontend hanya `router.push` antar dashboard.

**File utama:** `internal/router/router.go`, `internal/auth/middleware.go`, `internal/auth/handlers.go`, `internal/modules/*/module.go`.

**Acceptance**

- User tanpa `view supervisor dashboard` tidak bisa membuka `/api/v1/supervisor/*` (403).
- Management bisa GET dashboard, tetapi POST/PUT/PATCH/DELETE selalu 403.
- Superadmin bisa switch dashboard; management bisa switch tetapi tetap view-only.
- Tidak ada token baru yang diterbitkan saat switch.
- Route dump menunjukkan dua kelompok route dengan dashboard guard yang jelas.

### WP-04 — Reorganisasi modul

**Scope**

- Pindahkan modul bisnis Core ke `internal/modules/core/<modul>`.
- Siapkan `internal/modules/supervisor/<modul>` (boleh kosong di Fase 1).
- Pindahkan formula murni ke `internal/modules/shared/formula`; konstanta dan helper format ke `internal/modules/shared`.
- Ganti `internal/core` menjadi `internal/platform/deps` (atau nama setara) agar tidak rancu dengan engine Core.
- Pertahankan nama paket Go yang stabil; gunakan alias import bila perlu.
- Lakukan pemindahan mekanis dalam satu PR per kelompok modul, bukan sekaligus, agar review mudah.

**Urutan pemindahan yang disarankan**

1. `shared` (tidak bergantung modul lain)
2. `platform`/`engine`
3. `auth`, `httpx`, `domain`
4. `settings`, `org`, `employees`, `employeedata`
5. `schedule`, `attendance`
6. `leave`, `payroll`, `pph`, `nonemployee`
7. `reports`, `dashboard`, `misc`

**Acceptance**

- `go build ./...` dan `go vet ./...` lulus setiap PR.
- Tidak ada import melingkar.
- `cmd/routedump` menghasilkan route yang sama seperti sebelum pemindahan (kecuali route Supervisor baru).

### WP-05 — RBAC V/C/U/D: schema dan adapter

**Scope**

- Tambah model scope:
  - `resource` (string, mis. `employees`, `payroll`, `supervisor.dashboard`);
  - `scope` bitmask: V=1, C=2, U=4, D=8;
  - simpan di tabel baru `permission_scopes` (user/role → resource → bitmask) atau kolom baru di `permissions` dengan `resource` + `action`.
- Rekomendasi: **tabel baru** `permission_scopes` agar tabel Spatie lama tidak berubah dan Laravel tetap kompatibel.
- Tambah `auth.Scope`:
  ```go
  type Scope uint8
  const (
      View Scope = 1 << iota
      Create
      Update
      Delete
  )
  ```
- `User.Scopes map[string]Scope`; `Can(resource, action)`.
- Normalisasi saat load:
  - jika V tidak ada, C/U/D dibersihkan;
  - jika C/U/D ada tanpa V, tambahkan V saat migrasi (bukan saat request) dan catat.
- Adapter kompatibilitas:
  - `User.Permissions []string` tetap diisi dari scope agar frontend lama tidak pecah;
  - tambah `User.Scopes` di `/api/user`.
- Guard baru:
  - `RequireView(resource)`
  - `RequireCreate(resource)`
  - `RequireUpdate(resource)`
  - `RequireDelete(resource)`
  - `RequireAny(resource, scopes...)`
- Guard lama tetap ada selama `RBAC_V2_ENABLED=false`.

**Acceptance**

- Unit test normalisasi: C tanpa V → V+C; U tanpa V → V+U; D tanpa V → V+D; V saja → V.
- Test adapter: user dengan `edit employees` lama menghasilkan `employees: V+U` dan tetap bisa memanggil endpoint lama.
- `RequireView` menolak user tanpa V meskipun punya U.
- Semua tes lama lulus dengan flag mati.

### WP-06 — Migrasi permission dan seed

**Scope**

- Buat mapping resmi 112 permission lama → resource+scope (contoh di laporan §8.1).
- Buat `scripts/migrate-permissions`:
  - idempotent;
  - dry-run;
  - laporan permission tak dikenal;
  - backup tabel lama.
- Seed role default (sesuai Q-13):
  - `superadmin`: semua resource, semua scope, kedua dashboard;
  - `management`: V saja di kedua dashboard (view-only);
  - `hrmanager`: sesuai matriks;
  - `auditor`: V saja, dashboard Supervisor.
- Seed permission katalog baru (resource + label + deskripsi).
- Jangan menghapus permission lama di fase ini.

**Acceptance**

- Dry-run pada salinan DB menghasilkan 0 permission tak dikenal.
- Jumlah scope per role sesuai matriks yang disetujui.
- Menjalankan migrasi dua kali tidak mengubah hasil.

### WP-07 — Frontend dashboard store, API client, route guard

**Scope**

- Tambah `web/src/Stores/engine.store.js` dengan semantik **dashboard**, bukan mode engine:
  - `activeDashboard` (`admin`|`supervisor`);
  - `activeWorkBase`;
  - `allowedDashboards`;
  - `canSwitch` (superadmin/management);
  - `switchDashboard()` cukup `router.push` ke dashboard tujuan; **tidak** memanggil endpoint switch.
  - persist pilihan terakhir di localStorage (bukan sumber otorisasi).
- Tambah `web/src/composables/useEngine.js` sebagai helper navigasi, bukan otorisasi.
- Ubah `useApi.js`:
  - **tidak** mengirim `X-Engine-Mode`;
  - tangani 403 dashboard/management dengan pesan yang jelas;
  - jangan menyimpan token di tempat baru.
- Ubah router guard:
  - tentukan dashboard dari prefix route;
  - periksa permission `view admin dashboard` / `view supervisor dashboard`;
  - tolak bila user tidak punya akses.
- Tambah `EngineToggle.vue` (nama file dipertahankan) yang menampilkan switch hanya untuk superadmin/management; management tetap view-only.
- Ganti tombol inline di kedua topbar dengan komponen ini.
- `RootLayout.vue` memilih layout berdasarkan route dashboard.

**Acceptance**

- Membuka `/supervisor` tanpa permission supervisor menghasilkan redirect/403 yang jelas.
- Management bisa berpindah dashboard, tetapi semua tombol mutasi disabled dan API tetap 403.
- `useApi` tidak mengirim header engine.
- Refresh halaman mempertahankan dashboard terakhir selama masih diizinkan.
- Tidak ada token baru saat switch.

### WP-08 — Work_base context dan selector

**Scope**

- Tambah `web/src/composables/useWorkBase.js` dan `Components/Navigation/WorkBaseSelect.vue`.
- `engine.store` menyimpan `activeWorkBase`.
- Semua halaman yang membutuhkan work_base membaca dari store/route, bukan state lokal.
- Backend:
  - tambah `user_work_bases` (atau mekanisme yang disetujui Q-09);
  - middleware `ResolveWorkBase` memvalidasi `work_base_id` terhadap daftar user;
  - endpoint yang menerima `work_base_id` wajib memakai resolver;
  - `all_work_bases` hanya boleh untuk user dengan izin lintas work_base.
- Default work_base: pilihan terakhir → primary → pertama.
- Core dan Supervisor memakai resolver yang sama.

**Acceptance**

- User yang hanya punya akses WB-A tidak bisa meminta `work_base_id=WB-B` (403).
- Halaman tanpa work_base menampilkan selector yang benar.
- Query tanpa work_base memakai default yang terdokumentasi, bukan “semua” secara diam-diam.

### WP-09 — Ditunda: canonical active employee → SCH-01

Sesuai D-5, definisi karyawan aktif **tidak** dikerjakan di Fase 1. Pekerjaan ini dipindahkan ke **SCH-01** di §16A, setelah Core stabil. Fase 1 hanya mencatat definisi yang sedang berjalan dan tidak mengubahnya.

**Konsekuensi:** modul yang sudah ada tetap memakai `employee_period_members`/irisan histori seperti sekarang. Supervisor yang dibangun setelah G-CORE harus memakai definisi yang sama sampai SCH-01 selesai.

### WP-10 — Storage dan file manager

**Scope**

- Pisahkan `StorageDir/core` dan `StorageDir/supervisor`.
- `FileManagerDir()` menerima engine.
- File manager Supervisor hanya melihat folder Supervisor.
- Migrasi file lama ke `core/` dengan skrip idempotent.
- Endpoint `/storage/*` memvalidasi engine dan kepemilikan file.

**Acceptance**

- File Core tidak bisa diakses dari route Supervisor.
- File lama tetap bisa diakses setelah migrasi.
- Tidak ada path traversal.

### WP-11 — Test harness dan route inventory

**Scope**

- Perluas `cmd/routedump` agar mencetak engine, resource, dan scope yang dibutuhkan per route.
- Buat `scripts/route-matrix.mjs` atau tes Go yang membandingkan route dengan matriks permission.
- Tambah tes integrasi:
  - dashboard access isolation;
  - table isolation (Supervisor tidak menulis tabel Core);
  - RBAC normalization;
  - management view-only;
  - work_base resolver.
- Tambah `scripts/smoke-v2.mjs` untuk alur Core + Supervisor.

**Acceptance**

- Setiap route punya engine dan resource/scope yang eksplisit.
- CI gagal bila ada route tanpa guard.
- Laporan route bisa dibaca manusia.

---

## 5. Fase 2 — Tabel Supervisor dan Populate (setelah G-CORE)

**Prasyarat:** Fase 1B (M1–M12) dan gate **G-CORE** sudah lulus. Lihat §10A.
**Tujuan:** Supervisor punya tabel sendiri di database yang sama dan bisa diaudit.
**Durasi indikatif:** 2–3 minggu.
**Gate:** **G-CORE lulus** (Core selesai & stabil) dan rekonsiliasi sampel 100% cocok atau selisih dijelaskan.

### WP-12 — Skema tabel Supervisor (database yang sama)

**Tabel usulan**

| Tabel | Isi | Kunci |
|-------|-----|-------|
| `sup_employees` | snapshot identitas & penempatan | `employee_id`, `batch_id` |
| `sup_work_histories` | snapshot riwayat kerja | `work_history_id` |
| `sup_attendance` | snapshot/rekap absensi | `employee_id`, `date` |
| `sup_payroll_breakdowns` | hasil perhitungan audit | `employee_id`, `pay_period_id` |
| `sup_payroll_periods` | periode audit | `pay_period_id` |
| `sup_configs` | konfigurasi audit | `key`, `version` |
| `sup_batches` | batch, watermark, status | `id`, `started_at` |
| `sup_reconciliations` | hasil rekonsiliasi | `batch_id`, `employee_id` |
| `sup_audit_logs` | jejak aksi Supervisor | `id` |

**Aturan**

- Semua tabel berada di **database yang sama** dengan tabel Core (D-2).
- Tidak ada DSN/pool kedua; tidak ada foreign key ke tabel Core.
- Semua tabel punya `batch_id`, `source_updated_at`, `checksum`.
- Identitas karyawan memakai `employee_id` Core, bukan auto-increment baru.
- Skema dibuat dengan migration SQL bernomor, bukan AutoMigrate.
- Tabel Core tidak diubah; tabel Supervisor bersifat aditif.

**Acceptance**

- Migrasi bisa dijalankan pada DB kosong dan DB yang sudah ada.
- Rollback migration tersedia.
- Tidak ada tabel Core yang berubah.
- Tidak ada koneksi database kedua di config.

### WP-13 — Populate/read model tabel Supervisor

**Scope**

- Buat `internal/modules/supervisor/populate` atau `internal/supervisor/populate`:
  - membaca tabel Core secara **read-only**;
  - menulis ke tabel Supervisor dengan upsert;
  - menyimpan watermark `updated_at`/`id` di `sup_batches`;
  - menghitung checksum per baris;
  - mencatat batch sukses/gagal.
- Mode:
  - full snapshot (awal);
  - incremental (perubahan);
  - manual (tombol “Tarik Data” di Supervisor).
- Bila tabel snapshot tidak diperlukan, Supervisor boleh membaca tabel Core langsung secara read-only; keputusan per tabel ada di Fase 0.
- Idempotent: batch yang sama tidak menggandakan baris.
- Tidak ada write balik ke tabel Core.

**Acceptance**

- Full snapshot 1 periode sampel selesai tanpa duplikat.
- Incremental setelah perubahan Core menghasilkan selisih yang diharapkan.
- Batch gagal tidak meninggalkan data setengah jadi (transaksi per batch).
- Guard menolak write ke tabel Core.

### WP-14 — Rekonsiliasi dalam satu database

**Scope**

- Bandingkan tabel Core vs tabel Supervisor:
  - jumlah karyawan per work_base/periode;
  - total gaji kotor/bersih;
  - komponen utama (gaji pokok, lembur, BPJS, PPh, kasbon);
  - status per karyawan.
- Hasil disimpan di `sup_reconciliations`.
- UI Supervisor menampilkan status “cocok/selisih” dan alasan.
- Selisih harus bisa di-drill-down.

**Acceptance**

- Rekonsiliasi periode sampel menghasilkan 0 selisih yang tidak dijelaskan.
- Selisih yang disengaja (mis. pembulatan) punya kode alasan.
- Laporan rekonsiliasi bisa diekspor.

### WP-15 — Auth dan role Supervisor

**Scope**

- Tambah role `auditor` (V saja) dan `supervisor` (V + aksi terbatas).
- `management` tetap view-only di kedua dashboard.
- Tidak ada token/engine scope; akses ditentukan permission dashboard + V/C/U/D.
- `SUPERVISOR_READONLY=true` menolak semua POST/PUT/PATCH/DELETE kecuali endpoint yang diizinkan (populate, calculate).
- Audit setiap aksi tulis Supervisor.

**Acceptance**

- Auditor dan management hanya bisa GET dan ekspor.
- Supervisor tidak bisa menyentuh tabel Core.
- Setiap write tercatat di `sup_audit_logs`.

---

## 6. Fase 3 — Supervisor API

**Prasyarat:** Fase 2 (tabel Supervisor + populate + rekonsiliasi) selesai.
**Tujuan:** mengimplementasikan 121 panggilan frontend Supervisor sebagai endpoint nyata, dengan data dari tabel Supervisor.
**Durasi indikatif:** 4–6 minggu.
**Gate:** WP-12/WP-13 selesai; semua halaman Supervisor yang diaktifkan lulus smoke test; tidak ada panggilan ke endpoint Core.

### WP-16 — Dashboard Supervisor

- `GET /api/v1/supervisor/dashboard`
- `GET /api/v1/supervisor/dashboard/statistik`
- Data: total karyawan audit, kehadiran, cuti, payroll breakdown, kontrak berakhir, audit log, ulang tahun.
- Tidak membaca `pay_records` Core; membaca `sup_payroll_breakdowns`.

### WP-17 — Attendance Supervisor

- `GET /api/v1/supervisor/attendance/absensi`
- `POST /api/v1/supervisor/attendance/import`
- `GET/POST /api/v1/supervisor/attendance/absensi/adjustment`
- `GET /api/v1/supervisor/attendance/rekap-absensi`
- `GET/POST /api/v1/supervisor/attendance/snapshoot`
- `GET/POST /api/v1/supervisor/attendance/roster`
- Ekspor/print.
- Semua data dari `sup_attendance`/`sup_employees`.

### WP-18 — Payroll Audit Supervisor

- `GET /api/v1/supervisor/payroll/breakdown`
- `POST /api/v1/supervisor/payroll/breakdown/calculate`
- `POST /api/v1/supervisor/payroll/breakdown/import`
- `GET /api/v1/supervisor/payroll/breakdown/export`
- `GET /api/v1/supervisor/payroll/payslips`
- `GET/POST/PUT/DELETE /api/v1/supervisor/payroll/thr`
- Perhitungan memakai `modules/shared/formula` dengan policy Supervisor.
- Tidak menulis `pay_records` Core.

### WP-19 — Reports dan ekspor Supervisor

- `GET /api/v1/supervisor/reports/absensi`
- Laporan payroll, BPJS, PPh, THR versi audit.
- Ekspor Excel/PDF dengan header “AUDIT”.
- Semua angka bisa dilacak ke `sup_*` dan batch.

### WP-20 — Read-only enforcement

- Semua route Supervisor melewati `RequireDashboard(Supervisor)` + `RequireView`.
- Mutasi hanya diizinkan untuk resource yang disetujui.
- `SUPERVISOR_READONLY` adalah lapisan kedua, bukan pengganti permission.
- Test matrix: management (view-only), auditor, supervisor, superadmin.

---

## 7. Fase 4 — Frontend v2 dan UX

**Tujuan:** UI mengikuti dashboard dan RBAC baru tanpa memecah halaman Core.
**Durasi indikatif:** 3–4 minggu.

### WP-21 — Dashboard switch dan navigasi

- `EngineToggle.vue` (nama file dipertahankan) menggantikan tombol inline.
- Tampil hanya untuk **superadmin dan management** yang punya akses ke dashboard tujuan.
- Switch hanya `router.push`; tidak memanggil endpoint dan tidak menukar token.
- Management tetap view-only setelah berpindah dashboard.
- Badge “Audit” di layout Supervisor.
- Ingat halaman terakhir per dashboard.

### WP-22 — Permission directive dan perilaku tombol

- `usePermission.js`:
  - `canView(resource)`, `canCreate`, `canUpdate`, `canDelete`, `canProcess`.
- Directive `v-can`.
- Aturan UI:
  - V=false → menu/route/tombol tidak dirender;
  - V=true, C/U/D=false → tombol dirender **disabled** dengan tooltip;
  - proses/generate → disabled bila tidak punya C/U.
- Hapus `isReadOnly` heuristik setelah semua halaman migrasi.
- Audit 158 route: setiap route punya `{resource, action:'view'}`.

### WP-23 — Rewire halaman Supervisor

- Ganti panggilan Core di halaman Supervisor ke `/api/v1/supervisor/...`.
- Hapus fallback ke endpoint Core.
- Setiap halaman Supervisor memakai work_base context.
- Halaman master yang tidak diizinkan di Supervisor dihapus dari menu.

### WP-24 — UI auditor dan management read-only

- Sembunyikan/disabled aksi tulis untuk role auditor dan management.
- Tampilkan banner “Mode Audit — hanya baca” untuk auditor, dan indikator view-only untuk management.
- Ekspor tetap tersedia.
- Tidak ada tombol generate/import untuk auditor/management.

---

## 8. Fase 5 — Enforcement, Migrasi, Cutover

**Durasi indikatif:** 2–3 minggu.
**Gate:** Core dan Supervisor berjalan paralel pada data nyata; rekonsiliasi bersih; rollback teruji.

### WP-25 — Audit 403 dan guard menyeluruh

- Jalankan `cmd/routedump` versi baru.
- Bandingkan setiap route dengan matriks resource/scope.
- Perbaiki route tanpa guard.
- Test: untuk setiap resource, user V-only → GET 200, POST/PUT/PATCH/DELETE 403.
- Test: user tanpa V → semua 403.
- Test: proses/generate → 403 untuk V-only.

### WP-26 — Backfill dan migrasi data

- Backfill `permission_scopes` dari permission lama.
- Backfill `user_work_bases` dari data yang disetujui.
- Backfill snapshot Supervisor untuk periode yang dipilih.
- Verifikasi jumlah baris dan checksum.
- Simpan backup sebelum migrasi.

### WP-27 — Dual-run dan rekonsiliasi

- Core tetap menjadi sumber operasional.
- Supervisor menghitung periode yang sama.
- Bandingkan total dan per karyawan.
- Selisih dikategorikan: bug, perbedaan policy, data kotor.
- Perbaiki sampai selisih yang tersisa disetujui.

### WP-28 — Cutover per cabang

- Pilih satu cabang pilot.
- Aktifkan flag:
  1. `ENGINE_V2_ENABLED`
  2. `RBAC_V2_ENABLED`
  3. `SUPERVISOR_ENGINE_ENABLED`
- Monitor error, 403, dan keluhan.
- Jika gagal: matikan flag, kembali ke perilaku lama; DB additive tidak perlu di-rollback.
- Setelah pilot stabil, ulangi per cabang.

---

## 9. Fase 6 — Cleanup, Dead Code/Dead Route Sweep, dan Dokumentasi

### WP-29 — Inventaris resmi route dan endpoint

- Perluas `cmd/routedump`:
  - method, path, dashboard, resource, scope, handler;
  - tandai route yang tidak punya guard;
  - bandingkan dengan daftar route Vue.
- Buat `scripts/route-inventory.mjs`:
  - daftar path frontend dari router;
  - daftar path backend dari `routedump`;
  - selisih: frontend memanggil endpoint yang tidak ada, endpoint tidak dipakai frontend.
- Klasifikasi setiap route:
  - `aktif`;
  - `redirect legacy` + tanggal hapus;
  - `dihapus`.
- Gate: tidak ada route tanpa status.

### WP-30 — Sweep dead code, komponen, permission, dan tabel

- Go:
  - `go vet`, `staticcheck`, `deadcode`;
  - daftar fungsi/paket yang tidak dipakai;
  - hapus atau beri alasan.
- Vue:
  - daftar komponen/store/composable yang tidak diimpor;
  - daftar halaman yang tidak punya route;
  - hapus atau beri alasan.
- Permission:
  - daftar permission yang tidak dipakai route/sidebar/halaman;
  - hapus atau petakan ulang;
  - pastikan tidak ada permission typo.
- Tabel/kolom:
  - daftar tabel yang hanya dibaca/tidak pernah diisi;
  - tentukan pemilik dan tanggal keputusan (mis. `supervisor_breakdowns`);
  - hapus setelah data dimigrasikan.
- Gate: laporan “0 dead code/dead route” atau daftar pengecualian dengan tanggal sunset.

### WP-31 — Hapus adapter dan alias lama

- Hapus adapter permission lama setelah semua frontend memakai scope baru.
- Hapus alias route/redirect yang sudah melewati tanggal sunset.
- Hapus flag yang sudah permanen aktif/mati.
- Pastikan migrasi DB tidak menyisakan kolom/tabel yatim.

### WP-32 — Dokumentasi, pelatihan, dan review

- Perbarui:
  - `docs/arsitektur-v2.md`
  - `docs/matriks-vcud.md`
  - `docs/aturan-karyawan-aktif.md`
  - `docs/supervisor-audit.md`
  - `docs/migrasi-v2.md`
  - `docs/route-inventory.md`
- Pelatihan admin, supervisor, auditor.
- Review pasca-implementasi.
- Gate: tidak ada dead code/dead route yang tercatat tanpa alasan.

---

## 10. Dependency dan Urutan

```
Fase 0
  └── WP-01 Config + table guard
        └── WP-02 Engine context (satu DB)
              ├── WP-03 Router split + dashboard guard + management view-only
              ├── WP-04 Module reorg
              └── WP-05 RBAC adapter
                    └── WP-06 Migrasi permission
                          └── WP-25 Audit 403

WP-07 Frontend dashboard store ── WP-21/22/23
WP-08 Work_base context ───────── WP-23
WP-10 Storage split ───────────── WP-19/23

Fase 1B: M1 Data Master → M2 Org → M3 Employee → M4 Schedule
         → M5 Kasbon → M6 Leave → M7 Attendance → M8 BPJS
         → M9 Non-Employee → M10 PPh → M11 Payroll → M12 Report
         └── G-CORE (Core selesai & stabil)

G-CORE
  └── WP-12 Tabel Supervisor ── WP-13 Populate ── WP-14 Rekonsiliasi ── WP-16..20
        └── WP-15 Auth/role Supervisor

SCH-01 Karyawan aktif (setelah Core stabil; tidak memblokir G-CORE)
```

**Aturan urutan**

- WP-03 tidak boleh dimulai sebelum WP-02.
- WP-05/WP-06 harus selesai sebelum WP-22/25.
- **G-CORE wajib lulus sebelum WP-12 dimulai.**
- WP-12/WP-13 harus selesai sebelum WP-16..20.
- WP-09 ditunda; SCH-01 tidak boleh mengubah definisi yang dipakai Supervisor tanpa persetujuan.
- WP-21/22/23 boleh paralel dengan WP-16..20, tetapi tidak boleh mengaktifkan UI Supervisor sebelum endpoint-nya siap.
- Management view-only harus lulus tes sebelum switch dashboard diaktifkan.

---

## 10A. Roadmap Modul Core Bertahap (Fase 1B)

### 10A.1 Posisi dalam urutan

```
Fase 1  Fondasi (engine, satu DB + table guard, RBAC, work_base, dashboard switch)
   ↓
Fase 1B Modul Core bertahap: M1 .. M12
   ↓
G-CORE  Core selesai & stabil
   ↓
Fase 2+ Supervisor
```

Modul di bawah **sudah ada** di aplikasi. Pekerjaan Fase 1B bukan membangun dari nol, melainkan:

- menerapkan table ownership/guard;
- menerapkan RBAC V/C/U/D dan perilaku UI;
- menerapkan work_base context;
- merapikan kontrak antar-modul;
- menutup bug dan tes regresi;
- menyiapkan modul agar siap menjadi sumber data Supervisor.

### 10A.2 Prinsip urutan

1. **Dependency dulu, bukan urutan menu.** Modul yang menjadi prasyarat modul lain dikerjakan lebih dulu.
2. **Satu modul, satu siklus rilis.** Jangan mencampur dua modul besar dalam satu PR.
3. **Tidak ada modul yang mulai sebelum gate prasyaratnya lulus.**
4. **Kontrak antar-modul lewat domain/service.** Modul lain tidak boleh menulis tabel modul ini secara langsung.
5. **Perubahan definisi data (mis. karyawan aktif) tidak dicampur** ke Fase 1B; itu SCH-01.
6. **Bersih setiap modul.** Route, handler, komponen, permission, dan tabel yang digantikan harus dihapus atau diberi tanggal sunset sebelum modul dinyatakan selesai.

### 10A.3 Urutan modul yang ditetapkan

| # | Modul | Prasyarat | Cakupan utama | Alasan urutan |
|---|-------|-----------|---------------|---------------|
| M1 | **Data Master** | Fase 1 | `konstanta`, `konstanta sistem`, `salary_grades`, settings/master bersama | Semua modul membaca referensi ini; harus stabil lebih dulu |
| M2 | **Org** | M1 | company/branch, work_base, departments, positions, admin org | Employee placement dan work_base scope bergantung pada org |
| M3 | **Employee** | M1, M2 | employees, contracts, salaries, families, documents, movements, terminations, grouping, compensation, period membership | Entitas inti yang dipakai semua modul berikutnya |
| M4 | **Schedule** | M2, M3 | shifts, work patterns, calendars, roster, assignments | Leave dan attendance membutuhkan jadwal/calendar |
| M5 | **Kasbon** | M3 | kasbon per periode, penyimpanan, potongan | Hanya butuh employee/periode; menjadi input payroll |
| M6 | **Leave** | M3, M4 | types, policies, periods, requests, approvals, cancellations, balances, ledger, calendar, recap, generate | Attendance membutuhkan cuti yang disetujui |
| M7 | **Attendance** | M3, M4, M6 | logs, import, sync, prepare, audit, overtime, consecutive, recap, detect | Menjadi input utama payroll |
| M8 | **BPJS** | M3, periode payroll (read-only) | membership, contributions, configs, reports | Payroll dan PPh membutuhkan BPJS |
| M9 | **Non-Employee** | M1, M2 | data non-karyawan, penghasilan, PPh non-karyawan, laporan | PPh membutuhkan data non-karyawan |
| M10 | **PPh** | M3, M8, M9 | config, pajak karyawan, laporan tahunan, kalkulasi | Payroll membutuhkan PPh |
| M11 | **Payroll** | M3–M10 | periods, gaji karyawan, komponen, THR, slip, integrasi | Konsumen semua modul sebelumnya |
| M12 | **Report** | M1–M11 | semua laporan, ekspor, dashboard | Konsumen terakhir; read-only |

**Catatan urutan:**

- **`pay_periods` dan komponen gaji adalah domain bersama** yang sudah ada. BPJS (M8) dan PPh (M10) boleh membacanya secara read-only sebelum Payroll (M11); keduanya tidak boleh menulis tabel payroll.
- **Non-Employee (M9) didahulukan sebelum PPh (M10)** karena modul PPh membaca data non-karyawan. Ini berbeda dari urutan daftar awal, tetapi sesuai dependency.
- **PPh sebelum Payroll** karena payroll memakai potongan PPh; PPh membaca komponen gaji/periode sebagai domain bersama secara read-only.
- **BPJS sebelum PPh** karena perhitungan PPh memakai BPJS.
- **Kasbon sebelum Leave/Attendance** karena kasbon hanya bergantung pada employee/periode dan tidak menunggu absensi.
- **Leave sebelum Attendance** karena attendance memakai cuti yang disetujui.
- **Schedule sebelum Leave/Attendance** karena kalender/roster menjadi acuan.
- **Payroll dan Report terakhir** karena keduanya merangkum modul lain.

### 10A.4 Paket kerja standar per modul

Setiap modul M1–M12 wajib mengerjakan urutan yang sama:

1. **Inventaris** — daftar route, tabel, permission lama, dan halaman yang memakai modul.
2. **RBAC** — petakan ke resource + V/C/U/D; tambahkan normalisasi; daftar aksi proses/generate ke C atau U.
3. **Table ownership** — tandai tabel milik modul; tambahkan guard; larang write lintas pemilik.
4. **Work_base** — pastikan semua endpoint memakai resolver; default dan `all_work_bases` divalidasi.
5. **Kontrak modul** — sediakan service/repository untuk modul lain; larang query langsung ke tabel internal.
6. **UI** — menu/route/tombol mengikuti V/C/U/D; management view-only; tombol disabled saat V-only.
7. **Tes** — unit, integrasi, kontrak, route matrix, CRUD matrix.
8. **Bersih-bersih** — hapus route/handler/komponen/permission/tabel modul yang tidak dipakai; catat pengecualian dan tanggal sunset.
9. **Dokumentasi** — catatan modul, tabel, permission, dan kontrak.
10. **Gate modul** — lihat 10A.5.

### 10A.5 Definition of Done per modul

- `go build ./...` dan `go vet ./...` lulus.
- Route matrix modul 100% terisi (resource, V/C/U/D, dashboard).
- User V-only: GET 200; semua mutasi 403.
- User tanpa V: semua endpoint modul 403.
- Management: GET 200; semua mutasi 403.
- Table guard: modul tidak menulis tabel milik modul lain.
- Work_base resolver: user tidak bisa meminta work_base di luar aksesnya.
- Smoke test modul dan tes regresi Core lulus.
- Tidak ada penurunan kontrak API yang dipakai frontend lama.
- Tidak ada dead route/handler/komponen/permission dalam lingkup modul; pengecualian punya tanggal sunset.
- Dokumentasi modul diperbarui.

### 10A.6 Catatan khusus per modul

- **M1 Data Master** — **selesai**. `konstanta` dibaca hampir semua modul; repository/cache belum dimigrasikan ke semua pembaca langsung. Rencana teknis rinci ada di `docs/rencana-modul-m1-data-master.md`.
- **M2 Org** — tegakkan `BRANCH_ID` dan work_base; validasi bahwa work_base milik cabang yang benar. Admin/role UI RBAC masuk di sini atau di Fase 1 (pilih salah satu, jangan dua tempat).
- **M3 Employee** — definisi karyawan aktif **tidak diubah** di sini; SCH-01 menyusul. Fokus pada CRUD, kontrak, gaji, dokumen, mutasi, terminasi, grouping, compensation, dan period membership.
- **M4 Schedule** — roster memakai employee period membership; calendar menjadi kontrak untuk leave/attendance.
- **M5 Kasbon** — pastikan kasbon per periode/work_base dan dapat dibaca payroll tanpa query langsung.
- **M6 Leave** — approval dan saldo cuti; attendance membaca cuti yang disetujui lewat kontrak.
- **M7 Attendance** — modul terberat; pecah sub-fase: import/sync → prepare/audit → overtime/consecutive → detect/recap.
- **M8 BPJS** — membership/iuran/config; payroll dan PPh membaca lewat kontrak.
- **M9 Non-Employee** — independen; jadikan sumber PPh non-karyawan.
- **M10 PPh** — formula bersama; baca BPJS/non-employee; payroll membaca hasil PPh.
- **M11 Payroll** — integrasi end-to-end; rekonsiliasi; tidak menulis tabel modul lain.
- **M12 Report** — read-only; semua angka harus bisa dilacak ke modul sumber; tidak ada write.

### 10A.7 Gate antar-modul

| Gate | Syarat |
|------|--------|
| G-M1 | Data master stabil; tidak ada query konstanta langsung di modul lain |
| G-M2 | Org/work_base tervalidasi; employee bisa memakai resolver |
| G-M3 | Employee CRUD/kontrak/gaji lulus; work_base scope lulus |
| G-M4 | Schedule/roster/calendar lulus; leave/attendance bisa membaca |
| G-M5 | Kasbon per periode lulus; payroll bisa membaca |
| G-M6 | Leave approval/balance lulus; attendance bisa membaca cuti |
| G-M7 | Attendance prepare/overtime lulus; payroll bisa membaca |
| G-M8 | BPJS membership/iuran lulus; payroll/PPh bisa membaca |
| G-M9 | Non-employee lulus; PPh bisa membaca |
| G-M10 | PPh lulus; payroll bisa membaca |
| G-M11 | Payroll end-to-end lulus; rekonsiliasi bersih |
| G-M12 | Report read-only lulus; tidak ada write |
| **G-CORE** | M1–M12 lulus, tidak ada P0/P1, tes Core hijau, tidak ada dead code/dead route dalam lingkup modul |

**Catatan 5 Des 2026:** verifikasi gate per modul (termasuk G-M2) **ditunda dan digabung ke G-CORE** di akhir pengerjaan Core. Implementasi modul tetap diselesaikan dan di-commit; checklist gate dijalankan sekaligus pada verifikasi akhir Core.

### 10A.8 Helper, Template Hitungan, dan Page Settings

**`page_settings` adalah layanan platform lintas modul.** Setiap halaman di setiap modul akan punya pengaturan, sehingga:

- pemilik tabel = `platform/pagesettings`, bukan M1;
- setiap modul/halaman mendaftarkan `page_key` miliknya;
- semua modul membaca/menulis lewat service, bukan query langsung;
- M1-02 membangun service + registry `page_key → pemilik`;
- guard memakai row-level ownership per `page_key`.

**Helper/formula murni** — tanpa DB/HTTP:

| Jenis | Lokasi | Contoh |
|-------|--------|--------|
| Formula hitungan | `internal/modules/shared/formula` | overtime, THR, PPh 21, BPJS, proration, rounding |
| Format | `internal/modules/shared/format` | Rupiah, tanggal, angka |
| Konstanta kode | `internal/modules/shared/constants` | nama grup, kode status internal |

**Helper domain ber-DB** — konsep lintas modul yang stabil:

| Jenis | Lokasi | Contoh |
|-------|--------|--------|
| Periode, work_base, penempatan, karyawan aktif | `internal/domain` | `GetPeriod`, `PeriodMembers`, `ActivePlacements` |

**Template/config hitungan (data)** — milik modul yang melakukan hitungan:

| Tabel/config | Pemilik | Dibaca oleh |
|--------------|---------|-------------|
| `salary_components`, `thr_configs`, payroll calculator | **M11 Payroll** | Payroll, PPh |
| `overtime_rules`, `attendance_calculator_configs` | **M7 Attendance** | Attendance, Payroll |
| `bpjs_configs` | **M8 BPJS** | BPJS, Payroll, PPh |
| `pph_configs` | **M10 PPh** | PPh, Payroll |
| `report_configs` | **M12 Report** | Report |
| `page_settings` | **Platform** | Semua modul (baca `view settings`; tulis `manage page settings`) |

**Aturan:**

- Formula tidak boleh query DB; ia menerima nilai dan policy sebagai parameter.
- Template/config tidak boleh disalin ke `shared`; `shared` hanya logika murni.
- Core dan Supervisor memakai formula yang sama dengan policy berbeda; jangan fork kode formula.
- Policy engine (aturan cabang, policy audit) berada di `internal/engine/policy`.
- Modul lain membaca config lewat service pemilik, bukan query tabel langsung.

**Konsekuensi untuk M1:** M1 tidak memiliki seluruh isi `page_settings`; M1 membangun layanan dan guard. Detail ada di `docs/rencana-modul-m1-data-master.md`.

---

## 11. Rincian Migrasi

### 11.1 Permission

1. **Inventaris** — ekstrak 112 permission backend + 113 frontend; buang duplikat; tandai yang tidak dipakai.
2. **Mapping** — isi tabel `old_permission → resource + scope` (contoh di laporan §8.1).
3. **Dry-run** — jalankan di salinan DB; laporkan yang tidak dikenal.
4. **Backfill** — isi `permission_scopes` untuk user dan role; normalisasi V.
5. **Dual-read** — `User` mengisi `Permissions` lama dari scope; `/api/user` mengembalikan keduanya.
6. **Dual-write** — sementara UI Admin menulis ke kedua model sampai UI baru siap.
7. **Cutover** — aktifkan `RBAC_V2_ENABLED`; guard baru menjadi sumber kebenaran.
8. **Cleanup** — hapus dual-write; pertahankan kolom lama sebagai arsip.

**Aturan normalisasi**

- `V=0` → `C=U=D=0`.
- `C/U/D` tanpa `V` → tambah `V` saat migrasi, catat sebagai anomali.
- `manage` → `C+U`; `manage` yang mencakup hapus → `C+U+D`.
- `import`/`generate`/`sync`/`calculate` → `C` atau `U` sesuai Q-11.
- `export`/`print` → `V`.
- `approve`/`lock`/`unlock`/`close` → `U`.
- `switch application` → flag **dashboard switch** (superadmin/management), bukan engine scope.
- Role `management` → semua scope C/U/D dipaksa 0; hanya V.

### 11.2 Tabel Supervisor

1. Buat tabel `sup_*` di database yang sama dengan migration bernomor.
2. Populate tabel Supervisor untuk periode pilot (read-only dari tabel Core).
3. Jalankan rekonsiliasi; perbaiki selisih.
4. Aktifkan endpoint Supervisor dengan `SUPERVISOR_ENGINE_ENABLED=false` (route ada, UI belum).
5. Uji kontrak dengan frontend Supervisor.
6. Aktifkan UI Supervisor per cabang setelah G-CORE.

### 11.3 Karyawan aktif (SCH-01, setelah Core stabil)

1. Tetapkan definisi (Q-01) saat paket SCH-01 dimulai.
2. Buat query domain + view.
3. Bandingkan hasil dengan definisi lama pada 3 periode sampel.
4. Kategorikan perbedaan: bug lama, data kotor, perubahan definisi.
5. Jalankan dual-read (halaman menampilkan keduanya) bila perlu.
6. Ganti modul satu per satu; monitor angka payroll.
7. Hapus definisi lama setelah 1 siklus payroll stabil.

### 11.4 Work_base dan user

1. Inventaris work_base per cabang.
2. Tentukan pemetaan user → work_base.
3. Backfill `user_work_bases`.
4. Aktifkan resolver; monitoring 403.
5. Default untuk user tanpa pemetaan: tolak, jangan “semua”.

---

## 12. Rencana Pengujian

### 12.1 Unit

- Normalisasi scope.
- Mapping permission lama → baru.
- Engine context memakai pool yang sama; table policy menolak write lintas pemilik.
- Work_base resolver.
- Formula bersama (golden test).

### 12.2 Integrasi

- Matriks route × role × dashboard:
  - superadmin;
  - management (view-only);
  - hrmanager;
  - supervisor;
  - auditor;
  - user V-only;
  - user tanpa V.
- Setiap sel: status GET/POST/PUT/DELETE yang diharapkan.
- Dashboard isolation: user tanpa permission dashboard tidak bisa membuka route/API dashboard tersebut.
- Table isolation: query Supervisor tidak menulis tabel Core.
- Management view-only: GET 200, semua mutasi 403.
- Rekonsiliasi payroll Core vs tabel Supervisor.

### 12.3 Kontrak

- Semua endpoint Core yang dipakai frontend lama tetap mengembalikan bentuk yang sama.
- Endpoint Supervisor mengembalikan bentuk yang diharapkan 31 file frontend.
- 401/403/422 tetap sesuai.

### 12.4 UAT

- Admin: karyawan, absensi, cuti, payroll, laporan.
- Supervisor: dashboard, import, rekap, payroll audit, ekspor.
- Auditor dan management: hanya baca, tidak ada tombol tulis.
- Ganti dashboard bolak-balik tanpa kehilangan sesi dan tanpa token baru.

### 12.5 Gerbang kualitas

- `go build ./...`, `go vet ./...` lulus.
- Smoke Core lama 15/15.
- Route matrix 100% terisi.
- Tidak ada route tanpa dashboard/scope.
- Rekonsiliasi pilot 0 selisih tak dijelaskan.
- Tidak ada panggilan Core dari halaman Supervisor.
- Tidak ada write ke tabel Core dari modul Supervisor (dibuktikan test table guard).
- Route inventory bersih: tidak ada route tanpa status; tidak ada halaman tanpa route.
- Dead code/dead route sweep: 0 temuan, atau daftar pengecualian dengan tanggal sunset.

---

## 13. Rollback dan Cutover

### 13.1 Prinsip

- Semua perubahan DB bersifat **aditif** sampai cutover.
- Feature flag mematikan perilaku baru tanpa rollback DB.
- Backup penuh sebelum migrasi.
- Cutover per cabang, bukan global.

### 13.2 Skenario rollback

| Skenario | Tindakan |
|----------|----------|
| Engine v2 bermasalah | `ENGINE_V2_ENABLED=false`; route lama tetap |
| RBAC v2 bermasalah | `RBAC_V2_ENABLED=false`; guard lama tetap |
| Supervisor API bermasalah | `SUPERVISOR_ENGINE_ENABLED=false`; UI Supervisor disembunyikan |
| Migrasi permission salah | Restore tabel scope dari backup; flag mati |
| Tabel Supervisor kotor | Hapus batch terakhir; jalankan ulang populate |
| Active employee berubah angka (SCH-01) | `ACTIVE_EMPLOYEE_V2=false`; kembali ke definisi lama |

### 13.3 Kriteria cutover

- Pilot satu cabang.
- Minimal satu siklus payroll paralel.
- Rekonsiliasi bersih.
- Tidak ada 5xx baru.
- Management, auditor, dan supervisor sudah dilatih.
- Rollback diuji, bukan hanya ditulis.

---

## 14. Risiko

| ID | Risiko | Dampak | Mitigasi |
|----|--------|--------|----------|
| R-01 | Refactor modul memecah import/route | Core berhenti | Pemindahan mekanis per PR; route dump pembanding |
| R-02 | Normalisasi permission mengunci user yang sah | Operasional berhenti | Dry-run; dual-read; flag; role superadmin bypass |
| R-03 | Definisi karyawan aktif salah | Payroll salah | SCH-01 terpisah; putusan Q-01 saat paket dimulai; uji fixture; dual-run |
| R-04 | Tabel Supervisor tidak sinkron | Audit salah | Batch, checksum, rekonsiliasi; read-only Core |
| R-05 | Formula Core dan Supervisor divergen | Selisih audit | Formula bersama + golden test |
| R-06 | Frontend Supervisor memanggil Core | Isolasi bocor | Route audit; hapus fallback; test kontrak |
| R-07 | Migrasi DB produksi gagal | Downtime | Backup; migration bernomor; rollback |
| R-08 | Scope creep “sekalian rapikan semua” | Tidak selesai | Non-goal; fase; gate |
| R-09 | Keputusan tabel/RBAC belum lengkap | Rework besar | Fase 0 wajib; keputusan 4 Des 2026 menjadi baseline |
| R-10 | Dua versi permission hidup terlalu lama | Kebingungan | Tanggal cleanup; dual-write terbatas |
| R-11 | Modul Supervisor menulis tabel Core | Isolasi bocor | Table guard; test; review query |
| R-12 | Supervisor dibangun sebelum Core stabil | Fondasi berubah di tengah | Gate G-CORE wajib |
| R-13 | Switch dashboard diberikan ke role yang salah | Data Core terlihat | Batasi superadmin/management; management view-only; audit switch |
| R-14 | Dead code/dead route menumpuk selama migrasi | Kode sulit dirawat; bug tersembunyi | Gate per modul; inventory; sweep Fase 6 |

---

## 15. Definition of Done

### 15.1 Per paket kerja

- Kode + tes.
- Dokumentasi singkat.
- Tidak melanggar kontrak Core.
- Review oleh minimal satu orang lain.
- Feature flag (bila relevan) diuji mati dan hidup.

### 15.2 Fase 1

- Engine context berjalan dengan **satu** pool database.
- Table ownership/guard aktif; tidak ada DSN/pool kedua.
- RBAC V/C/U/D aktif dengan adapter; superadmin bisa mengatur matriks per role.
- Management view-only ditegakkan backend.
- Dashboard switch hanya superadmin/management; tanpa token exchange.
- Work_base resolver aktif.
- SCH-01 (karyawan aktif) tercatat sebagai pekerjaan terjadwal, belum dikerjakan.
- Semua tes Core lama lulus.
- Route dump menunjukkan dashboard/scope.

### 15.3 v2

- G-CORE terpenuhi sebelum Supervisor dimulai.
- Supervisor tidak memanggil endpoint Core.
- Management dan auditor hanya bisa membaca.
- Rekonsiliasi pilot bersih.
- Semua route punya guard dan status (aktif/redirect/dihapus).
- Tidak ada dead code, dead route, komponen/permission/tabel zombie tanpa tanggal sunset.
- Dokumentasi dan pelatihan selesai.
- Cutover minimal satu cabang berhasil.

---

## 16. Backlog Perubahan Kecil Setelah Big Change

Setelah Fase 1, pekerjaan dipecah menjadi perubahan kecil yang bisa dirilis sendiri. Urutan usulan:

1. Ganti `manage rosters` → `generate rosters` di sidebar.
2. Ganti `view employee tax` → `view supervisor pph` di sidebar Supervisor.
3. Tambah `scopes` ke `/api/user` tanpa mengubah `permissions`.
4. Tambah `usePermission.canView/canCreate/...` dan migrasikan 10 halaman pertama.
5. Tambah `v-can` directive.
6. Ubah tombol Create/Edit/Delete di halaman karyawan menjadi disabled saat V-only.
7. Ubah halaman cuti menjadi disabled saat V-only.
8. Ubah halaman payroll menjadi disabled saat V-only.
9. Tambah `WorkBaseSelect` di topbar Admin.
10. Tambah `WorkBaseSelect` di topbar Supervisor.
11. Tambah badge “Audit” di layout Supervisor.
12. Tambah banner read-only untuk auditor dan management.
13. Tambah audit log untuk switch dashboard.
14. Tambah audit log untuk setiap write Supervisor.
15. Tambah laporan rekonsiliasi per periode.
16. Tambah ekspor route matrix untuk auditor internal.
17. Tambah tes kontrak untuk 10 endpoint Supervisor pertama.
18. Tambah tes isolasi dashboard/table di CI.
19. Tambah UI matriks V/C/U/D per role untuk superadmin.
20. Tambah dashboard kesehatan populate/rekonsiliasi Supervisor.
21. Tambah dokumentasi definisi karyawan aktif saat SCH-01 dimulai.
22. Tambah laporan route inventory ke CI.
23. Tambah pemeriksaan dead code (Go/Vue) ke CI.
24. Hapus redirect legacy satu per satu sesuai tanggal sunset.

Setiap item harus:

- satu PR;
- satu tes;
- tidak mengubah kontrak Core;
- bisa dimatikan dengan flag bila menyentuh otorisasi.

---

## 16A. SCH-01 — Perbaikan Terjadwal: Definisi Karyawan Aktif

**Pemicu:** D-5 (definisi karyawan aktif diperbaiki terjadwal, bukan bagian perubahan besar).
**Prasyarat:** Core stabil. Tidak memblokir G-CORE dan tidak memblokir Supervisor, tetapi perubahan definisi harus dikoordinasikan dengan Supervisor bila sudah berjalan.
**Tujuan:** satu definisi karyawan aktif untuk `work_base + periode` yang dipakai payroll, attendance, leave, kasbon, report, dan dashboard.

### Langkah

1. **Putuskan Q-01** — overlap, aktif sampai akhir periode, atau aktif pada awal periode.
2. **Putuskan Q-02** — apakah `employee_period_members` tetap menjadi override eksplisit.
3. **Tulis SQL canonical** dan uji pada 3 periode sampel (termasuk periode lampau, join/keluar tengah periode, pindah work_base).
4. **Bandingkan** hasil dengan definisi lama per modul; kategorikan perbedaan.
5. **Terapkan** bertahap: Daftar Karyawan → payroll → attendance → leave → kasbon → report → dashboard.
6. **Dual-read** bila perlu; monitor angka payroll satu siklus.
7. **Hapus** definisi lama setelah stabil dan disetujui.
8. **Dokumentasikan** di `docs/aturan-karyawan-aktif.md`.

### Gate

- Semua modul mengembalikan himpunan karyawan yang sama untuk fixture yang sama.
- Perbedaan dengan perilaku lama dijelaskan dan disetujui.
- Tidak ada query duplikat definisi di modul.
- Payroll satu siklus berjalan tanpa selisih yang tidak dijelaskan.
- Jika Supervisor sudah berjalan, rekonsiliasi diulang dan disetujui.

### Larangan

- Mencampur SCH-01 dengan migrasi RBAC/table guard.
- Mengubah definisi tanpa persetujuan pemilik produk.
- Menghapus `employee_period_members` sebelum pengganti terbukti.

---

## 17. Pertanyaan yang Harus Dijawab Sebelum Fase 1

Ini ringkasan dari laporan §5; jawaban harus masuk ke ADR Fase 0.

**Sudah diputuskan (4 Des 2026):**

- **Q-03/Q-04** — satu database; pemisahan lewat tabel. Tidak ada ETL lintas DB.
- **Q-05** — switch hanya superadmin/management; management view-only; hanya antar dashboard.
- **Q-13** — role minimum: superadmin, management (view-only), hrmanager; auditor saat Supervisor.
- **Q-14** — tidak ada mode engine global; Core tetap `/api/v1/...`, Supervisor `/api/v1/supervisor/...`; switch hanya navigasi.

**Dijadwalkan (SCH-01):**

- **Q-01** Definisi karyawan aktif.
- **Q-02** Precedence `employee_period_members`.

**Masih harus dijawab sebelum Fase 1:**

1. **Q-06** Aksi tulis apa yang boleh di role supervisor/auditor? (management sudah view-only)
2. **Q-07** Formula Supervisor: salinan, subset, atau independen?
3. **Q-08** Kebijakan per cabang atau per work_base?
4. **Q-09** Pemetaan user → work_base dari mana?
5. **Q-10** `BRANCH_ID` hanya identitas atau filter semua query?
6. **Q-11** Mapping `import/export/sync/generate/calculate/approve/lock` ke V/C/U/D?
7. **Q-12** `/api/user` tetap mengembalikan permission lama?
8. **Q-15** Nasib `supervisor_breakdowns`.

**Gate:** Fase 1 tidak dimulai sebelum Q-08..Q-12 tercatat (kebijakan cabang/work_base, scope user, `BRANCH_ID`, mapping V/C/U/D, kompatibilitas permission). Q-06/Q-07 dibutuhkan sebelum Supervisor; Q-15 sebelum tabel Supervisor dibuat. Q-01/Q-02 ditunda ke SCH-01. Q-03/Q-04/Q-05/Q-13/Q-14 sudah menjadi baseline.
