# Rencana Teknis M9 — Non-Employee

**Tanggal:** 7 Desember 2026
**Prasyarat:** M1 Data Master dan M2 Org selesai; M8 BPJS selesai, di-commit `45ef874`, dan di-push ke `origin/master`. PPh (M10) belum dikerjakan; M9 membaca konfigurasi/tarif PPh secara read-only.
**Dasar:** `docs/inventaris-m9-non-employee.md`, `docs/rencana_pengerjaan_upgrade_v2.md` §10A, `docs/catatanku.md`, `docs/rencana-modul-m8-bpjs.md` §5–§6 dan §16–§17, `docs/inventaris-m8-bpjs.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`.
**Sifat:** M9 menjadikan Non-Employee pemilik tunggal data penerima non-karyawan dan PPh-nya, menegakkan work base/periode, lalu menyediakan kontrak baca ke PPh (M10).
**Larangan:** jangan menyentuh engine/tabel/route Supervisor; jangan mengubah definisi karyawan aktif (SCH-01); jangan menambah DSN/pool kedua; jangan menulis tabel Payroll/Employee/PPh; jangan mengubah angka pajak historis secara otomatis.

---

## 0. Ringkasan Keputusan (usulan)

| # | Keputusan | Usulan |
|---|-----------|--------|
| K-1 | Resource RBAC M9 | **4 resource**: `non_employees`, `non_employee_income`, `non_employee_report`, `non_employee_export` |
| K-2 | Work base master | **Wajib** work base aktif untuk master baru/perubahan; data lama `NULL` dilaporkan, tidak diubah otomatis |
| K-3 | Work base penghasilan | **Wajib**; harus sama dengan work base master; disimpan sebagai snapshot dan tidak berubah saat recalculate |
| K-4 | Bocor lintas work base | Perbaiki rekap/opsi; semua pembacaan PPh difilter `work_base_id` |
| K-5 | Duplikat income | Transaksi + lock master; tidak menambah unique index di M9 (soft delete) |
| K-6 | TER bulanan tanpa tarif | Tolak `422`, jangan diam-diam PPh 0 |
| K-7 | Error DB tarif | Dipropagasikan, bukan ditelan |
| K-8 | PPh config | Read-only; M9 tidak menulis `pph_configs`/`ter_rates`/`progressive_rates` |
| K-9 | Grant role | **Pertahankan yang ada**: hanya superadmin; grant ke HR dilakukan lewat User Management |
| K-10 | Alias trailing slash | Hapus setelah verifikasi klien; final **16 route** |
| K-11 | Gate | Verifikasi G-M9 digabung ke **G-CORE** |

Keputusan yang masih perlu persetujuan ada di §14.

---

## 1. Tujuan M9

1. Menjadikan Non-Employee **pemilik tunggal** `non_employees` dan `non_employee_incomes`.
2. Menerapkan **RBAC V/C/U/D** dan **management view-only** pada seluruh route non-employee.
3. Menegakkan **work base aktif, periode, dan konsistensi master × penghasilan**.
4. Menutup kebocoran rekap lintas work base dan memastikan laporan tahunan hanya membaca buku yang dipilih.
5. Menyimpan **snapshot** kategori, metode, NPWP/PTKP, konfigurasi, dan work base pada baris penghasilan.
6. Menyediakan **kontrak baca** yang stabil untuk PPh (M10).
7. Menutup gap perhitungan: TER tanpa tarif, error DB, recalculate tidak transaksional, dan duplikat race.
8. Membersihkan route, permission, halaman, dan helper yang mati.
9. Menyiapkan data non-karyawan sebagai **sumber PPh non-karyawan (M10)** dan laporan tahunan.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Cakupan |
|------|---------|
| Master | `non_employees`: CRUD, kode, kategori, metode, NIK/NPWP/PTKP, work base, status, kontak/bank |
| Penghasilan | `non_employee_incomes`: preview, catat, ubah, hapus, hitung ulang per masa |
| PPh non-karyawan | Metode bukan pegawai (50% × Pasal 17), TER bulanan, TER harian, bebas, DTP, penalty tanpa NPWP |
| Rekap | Rekap per masa × work base, subtotal kategori |
| Laporan | Laporan tahunan per work base, detail bulanan |
| Ekspor | Ekspor rekap dan laporan tahunan |
| RBAC/ownership | Katalog, mapping permission, `dbpolicy`, route guard, UI guard |
| Frontend | Route/menu/tombol Admin Non Karyawan |
| Dokumentasi | Inventaris, rencana, hasil, skrip integritas |
| Data | Laporan integritas read-only; tidak ada rewrite otomatis |

### 2.2 Out of scope

| Area | Alasan |
|------|--------|
| Konfigurasi PPh (`pph_configs`, `ter_rates`, `progressive_rates`) | Milik M10; M9 hanya membaca |
| PPh karyawan dan payroll | M10/M11 |
| Backend/Halaman Supervisor | Fase Supervisor setelah G-CORE |
| Import massal non-karyawan | Tidak diminta |
| Perubahan skema besar / drop kolom | Risiko tinggi; kolom lama dipertahankan |
| Penghapusan/penetapan work base historis otomatis | Perlu keputusan bisnis; hanya dilaporkan |
| Self-service non-karyawan | Tidak ada; modul back-office |

---

## 3. Inventaris dan Koreksi

Angka baseline lengkap ada di `docs/inventaris-m9-non-employee.md`. Ringkasan koreksi:

| Temuan baseline | Koreksi M9 |
|-----------------|------------|
| 18 registrasi route (2 alias) | 16 route final; alias trailing slash dihapus setelah verifikasi |
| Guard masih `RequirePermission` | Ganti ke V/C/U/D + `RequireManagementReadOnly` |
| 4 permission lama, hanya superadmin | Petakan ke 4 resource; grant role dipertahankan (kebijakan D-8) |
| 0 baris `permission_scopes` non-employee | Katalog 38 → 42 resource; migrasi scope kumulatif |
| 2 tabel belum terdaftar `dbpolicy` | `OwnerNonEmployee` + 2 rule |
| Rekap bocor lintas work base | Join/filter `work_base_id` di recap/opsi |
| Income bisa dicatat untuk buku lain | `work_base_id` wajib pada preview/store; cocok dengan master |
| Recalculate dapat memindahkan income | Work base snapshot immutable |
| Master/income `NULL` work base | Kebijakan: dilaporkan; income baru wajib work base |
| Duplikat income hanya aplikasi | Transaksi + lock; integrity report |
| TER kosong menghasilkan PPh 0 | Tolak 422 |
| Error DB tarif ditelan | Propagasikan error |
| Frontend memakai permission lama | `meta.resource`/scope; tombol disabled |
| Tidak ada route test/integrity script | Tambah keduanya |

---

## 4. Prinsip Data dan Aturan Bisnis

### 4.1 Work base dan periode

**Aturan wajib:**

1. Setiap master non-employee baru atau yang diubah wajib memiliki `work_base_id` aktif:
   - `work_bases.id` ada, `deleted_at IS NULL`, `is_active = 1`.
   - Data historis dengan `work_base_id NULL` tetap dibaca/ditampilkan lewat filter **Belum ditugaskan** (`work_base_id=0`); tidak diubah otomatis.
2. Setiap request penghasilan (`preview`, `store`, `recalculate`) wajib membawa `work_base_id` aktif.
3. Master yang dipakai untuk mencatat penghasilan harus memiliki `work_base_id` yang sama dengan request. Bila berbeda → `422` dengan nama master dan buku.
4. `pay_period_id` wajib ada di `pay_periods`, `deleted_at IS NULL`; `period_year`/`period_month` diambil dari periode, bukan dari klien.
5. Semua daftar rekap/laporan difilter `period_id`/`year` **dan** `work_base_id`.
6. Income dengan work base `NULL` (data historis) tidak dimasukkan ke rekap/laporan; dilaporkan di skrip integritas.
7. Master dengan work base `NULL` tidak dapat dicatat penghasilannya sampai work base diisi.

**Catatan:** work base adalah buku pengelolaan, bukan otorisasi cabang. Satu instance tetap satu cabang.

### 4.2 Master non-employee

1. Kode `NE-xxxx` dibuat server dan unik. M9 mengganti `MAX(id)+1` dengan pola insert placeholder + update kode berdasarkan ID di dalam transaksi, agar aman terhadap konkurensi.
2. Kategori: `freelance`, `intern`, `komisaris`.
3. Metode:
   - `freelance` → `bukan_pegawai`
   - `intern` → `ter_bulanan`, `ter_harian`, `bebas`
   - `komisaris` → `ter_bulanan`
4. NIK 16 digit bila diisi; NPWP wajib bila `has_npwp=true`; PTKP harus salah satu TK/0…K/3; email harus mengandung `@`.
5. Perubahan work base pada master **ditolak** bila sudah punya penghasilan; riwayat harus tetap di buku asal. Bila belum punya penghasilan, work base boleh diubah.
6. Delete master hanya boleh bila tidak punya penghasilan aktif (perilaku lama dipertahankan).
7. NIK/NPWP ganda dengan karyawan hanya menghasilkan **warning**, bukan blokir.
8. `is_active=false` menolak pencatatan penghasilan baru, tetapi riwayat tetap terbaca.

### 4.3 Penghasilan dan snapshot

1. Satu baris = satu non-employee × satu `pay_period_id`. Duplikat aktif ditolak.
2. Snapshot yang disimpan: `category`, `calc_method`, `npwp`, `has_npwp`, `ptkp_status`, `pph_config_id`, `work_base_id`, `period_year`, `period_month`.
3. `work_base_id` dan `pay_period_id` **immutable** setelah baris dibuat. Update hanya boleh mengubah nominal, hari kerja, DTP, tanggal bayar, referensi, dan catatan.
4. `calc_method` boleh diubah saat update/preview; nilai efektif disimpan di baris.
5. `computeIncome` memakai data master saat hitung; perubahan master setelahnya tidak mengubah baris lama kecuali **Hitung Ulang**.
6. Hitung ulang:
   - memakai snapshot `honorarium/tunjangan/lain_lain/hari_kerja/is_dtp/calc_method`;
   - **tidak** mengubah `work_base_id`, `pay_period_id`, `non_employee_id`;
   - memperbarui snapshot pajak (`npwp`, `ptkp`, `pph_config_id`, dll.) dan nominal;
   - seluruh update dalam satu transaksi; baris yang gagal dihitung dilaporkan tanpa membatalkan baris valid (atau rollback penuh — keputusan D-6).
7. `net_income = gross - pph_deducted`; DTP membuat `pph_deducted=0` tetapi `pph_amount` tetap tercatat.

### 4.4 Perhitungan PPh

**Metode:**

| Metode | DPP | PPh | Catatan |
|--------|-----|-----|---------|
| `bukan_pegawai` | 50% bruto | Pasal 17 progresif dari `progressive_rates`; fallback tarif bawaan | Wajib untuk freelance |
| `ter_bulanan` | 100% bruto | Tarif TER A/B/C dari `ter_rates` | Wajib config + tabel TER |
| `ter_harian` | 100% bruto | Tarif harian PP 58/2023 (0%/0,5%/1%) × hari kerja | `hari_kerja > 0` |
| `bebas` | 100% bruto | 0 | DTP-like; `pph_deducted=0` |

**Aturan:**

1. PPh tidak pernah diterima dari klien; selalu dihitung server.
2. `has_npwp` efektif = master `has_npwp` **atau** `pph_configs.nik_as_npwp=1`.
3. Bila `non_npwp_penalty=1` dan efektif tanpa NPWP dan PPh > 0, PPh dikali `non_npwp_multiplier` (default 1,20).
4. `ter_bulanan`:
   - config aktif wajib ada;
   - `ter_rates` untuk config tersebut wajib berisi data; bila kosong → `422` "Tabel TER belum tersedia".
5. `bukan_pegawai`:
   - `progressive_rates` dipakai bila tersedia;
   - bila tidak tersedia, fallback `pasal17Fallback` (5/15/25/30/35%).
6. `ter_harian` tidak membutuhkan `ter_rates`; memakai aturan PP 58/2023 di kode.
7. `pph_configs`, `ter_rates`, dan `progressive_rates` **read-only**; M9 tidak menulis.
8. Error DB saat membaca config/tarif dipropagasikan sebagai `500`, bukan fallback diam-diam.
9. `tax_rate` yang disimpan adalah tarif tabel untuk TER, dan tarif efektif `PPh/DPP` untuk bukan pegawai/bebas.
10. Semua nominal dibulatkan 2 desimal; tarif 4 desimal bila perlu.

### 4.5 Rekap dan laporan

1. **Rekap per masa** menampilkan:
   - seluruh non-employee aktif pada work base terpilih;
   - ditambah non-employee nonaktif yang punya penghasilan pada masa × work base tersebut;
   - tidak menampilkan penghasilan dari work base lain.
2. Status baris: `Belum dicatat` / `Tercatat`.
3. Statistik dipisah: `total_terdaftar` (baris rekap), `total_dicatat` (punya income).
4. **Laporan tahunan** hanya membaca `non_employee_incomes.work_base_id = work_base_id` dan `period_year = year`.
5. `availableYears` difilter work base.
6. Ekspor memakai data yang sama dengan layar (bukan query terpisah yang berbeda).
7. Data historis `NULL` work base tidak muncul di rekap/laporan; dilaporkan terpisah.

### 4.6 Data historis

- Tidak ada penetapan work base otomatis.
- 1 master `NULL` (`NE-0001`) dan 1 income `NULL` (periode 10/2026) hanya dilaporkan.
- Bila pemilik data ingin memasukkannya ke buku, lakukan lewat UI setelah M9: isi work base master, lalu buat/ubah income. Income lama `NULL` tetap tidak otomatis dipindahkan; keputusan migrasi terpisah.
- Tidak ada backfill `period_year/month`; data sudah cocok.

---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Hak M9 | Hak modul lain |
|-------|---------|--------|----------------|
| `non_employees` | NonEmployee | CRUD | Read-only lewat `ReadService` |
| `non_employee_incomes` | NonEmployee | CRUD | Read-only lewat `ReadService` |
| `work_bases` | Org (M2) | Read-only | Pemilik menulis |
| `pay_periods` | Payroll (M11) | Read-only | Pemilik menulis |
| `pph_configs`, `ter_rates`, `progressive_rates` | PPh (M10) | Read-only | M10 menulis; M9 membaca langsung sampai service tersedia |
| `employees`, `employee_profiles` | Employee (M3) | Read-only | Peringatan NIK/NPWP |
| `users` | Org (M2) | Read-only (FK audit) | Pemilik menulis |

**Aturan `dbpolicy`:**

- Tambah `OwnerNonEmployee` di `internal/platform/dbpolicy/policy.go`.
- Tambah 2 rule: `non_employees` dan `non_employee_incomes` → `OwnerNonEmployee`, `ReadAll: true`.
- Tes memastikan:
  - NonEmployee boleh menulis kedua tabel.
  - PPh/Payroll/Employee/Org/Reports tidak boleh menulis tabel M9.
  - NonEmployee tidak boleh menulis `pph_configs`, `ter_rates`, `progressive_rates`, `employees`, `pay_periods`, `work_bases`.
  - Modul lain boleh membaca tabel M9 (`ReadAll`).

### 5.2 Struktur modul

```
internal/modules/nonemployee/
├── module.go           # route + guard
├── master.go           # master CRUD + validasi
├── income.go           # preview/store/update/delete/recalculate
├── recap.go            # rekap per masa
├── annual.go           # laporan tahunan
├── export.go           # ekspor
├── tax.go              # formula murni
├── taxdb.go            # pembacaan config/tarif (read-only)
├── read_service.go     # kontrak baca untuk PPh
└── *_test.go
```

Tidak perlu paket baru; modul ini sudah berdiri sendiri. Yang ditambahkan adalah `read_service.go` dan pemisahan helper work base/validasi.

### 5.3 Service kontrak baca

File baru `internal/modules/nonemployee/read_service.go`:

```go
type MasterRef struct {
    ID          int64
    Code        string
    Name        string
    Category    string
    CalcMethod  string
    WorkBaseID  *int64
    IsActive    bool
}

type IncomeRef struct {
    ID            int64
    NonEmployeeID int64
    PayPeriodID   int64
    WorkBaseID    *int64
    PeriodYear    int
    PeriodMonth   int
    Gross         float64
    PPh           float64
    Deducted      float64
    IsDTP         bool
}

type ReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *ReadService
func (s *ReadService) Master(id int64) (*MasterRef, error)
func (s *ReadService) IncomesForPeriod(periodID, workBaseID int64) ([]IncomeRef, error)
func (s *ReadService) ReportRows(workBaseID int64, year int) ([]ReportRow, error)
func (s *ReadService) ReportTotals(rows []ReportRow) (count int, gross, pph, deducted float64)
```

**Aturan:**

- Semua method mengembalikan error DB; tidak ada error yang ditelan.
- `ReportRow` dipertahankan bentuknya agar `pph.nonEmployeeSummary` tidak rusak.
- PPh (M10) memakai `ReadService.ReportRows`/`ReportTotals`; PPh tidak menulis tabel M9.
- `ReportRows` hanya membaca baris dengan `work_base_id` valid; baris `NULL` dilaporkan di integrity script, bukan laporan.
- `ReportTotals` menghitung penerima unik.

### 5.4 Pembacaan PPh config oleh M9

- M9 membaca `pph_configs` aktif, `ter_rates`, dan `progressive_rates` secara langsung.
- Ini **pengecualian read-only** sampai M10 menyediakan `pph.ReadService`.
- M9 tidak boleh menulis ketiga tabel.
- Bila M10 selesai, pembacaan dapat dipindah ke service PPh tanpa mengubah kontrak `ReportRows`.
- Error DB dari pembacaan config/tarif wajib dikembalikan, bukan diubah menjadi PPh 0.

---

## 6. RBAC M9

### 6.1 Katalog resource

Tambahan pada `internal/auth/catalog.go` (38 → **42** resource):

| Resource | Label UI | Modul | V | C | U | D |
|----------|----------|-------|---|---|---|---|
| `non_employees` | Data Non Karyawan | nonemployee | ✓ | ✓ | ✓ | ✓ |
| `non_employee_income` | PPh Non Karyawan | nonemployee | ✓ | ✓ | ✓ | ✓ |
| `non_employee_report` | Laporan PPh Non Karyawan | nonemployee | ✓ | — | — | — |
| `non_employee_export` | Ekspor PPh Non Karyawan | nonemployee | ✓ | — | — | — |

**Alasan:**

- `non_employees` All: ada create/update/delete master.
- `non_employee_income` All: ada preview, create, update, delete, recalculate.
- `non_employee_report` V-only: halaman laporan tahunan.
- `non_employee_export` V-only: mempertahankan paritas `export non employee pph`.

**Tes katalog:** `TestResourceCatalogCount` berubah 38 → **42**; tambah `TestM9ResourceCatalog` yang mengunci 4 resource dan mask-nya.

### 6.2 Pemetaan permission lama

Tambahan `explicitScopes`/`multiScopes` di `internal/auth/scope.go`:

| Permission lama | Resource + scope |
|-----------------|------------------|
| `view non employees` | `non_employees` V **+** `non_employee_income` V **+** `non_employee_report` V |
| `manage non employees` | `non_employees` All |
| `manage non employee pph data` | `non_employee_income` All |
| `export non employee pph` | `non_employee_export` V |

Tidak ada permission yang di-retire.

**Catatan multi-resource:** `view non employees` lama membuka ketiga halaman (Data, PPh, Laporan). Mapping ke tiga resource mempertahankan perilaku itu. `manage non employees` tidak perlu memberi resource lain; pemegangnya juga biasanya memegang `view non employees`.

**Dampak role setelah migrasi:**

| Role | Efektif |
|------|---------|
| `superadmin` | 4 resource penuh (otomatis dari katalog) |
| `hrmanager` | — (kecuali diberi manual lewat User Management) |
| `hr_ast` | — |
| `hrbranch` | — |
| `hrb_ast` | — |
| `manajemen` | — |
| `management` | — |
| `adm_manager` | — |

**Keputusan D-8:** migrasi mempertahankan grant lama, yaitu hanya superadmin. Bila pemilik produk ingin HR/manajemen memakai modul ini, superadmin memberi scope lewat User Management **atau** M9 menambahkan seed grant default. Usulan: **tidak menambah privilege otomatis**; dokumentasikan cara memberi akses.

### 6.3 Guard per route

Pasang `d.Auth.RequireAuth` + `auth.RequireManagementReadOnly` pada group `/api/v1/non-employees`. Tidak ada lagi `RequirePermission` di modul ini.

| Route | Guard |
|-------|-------|
| `GET /periods` | `RequireAnyResourceScope(non_employees V, non_employee_income V, non_employee_report V)` |
| `GET /options` | `RequireAnyResourceScope(non_employees V, non_employee_income V, non_employee_report V)` |
| `GET /` | `RequireView("non_employees")` |
| `GET /{id}` | `RequireView("non_employees")` |
| `POST /` | `RequireCreate("non_employees")` |
| `PUT /{id}` | `RequireUpdate("non_employees")` |
| `DELETE /{id}` | `RequireDelete("non_employees")` |
| `POST /pph/preview` | `RequireAnyScope("non_employee_income", Create, Update)` |
| `POST /pph/incomes` | `RequireCreate("non_employee_income")` |
| `PUT /pph/incomes/{id}` | `RequireUpdate("non_employee_income")` |
| `DELETE /pph/incomes/{id}` | `RequireDelete("non_employee_income")` |
| `POST /pph/recalculate` | `RequireAnyScope("non_employee_income", Create, Update)` |
| `GET /pph/recap` | `RequireView("non_employee_income")` |
| `GET /pph/annual` | `RequireView("non_employee_report")` |
| `GET /pph/recap/export` | `RequireView("non_employee_export")` |
| `GET /pph/annual/export` | `RequireView("non_employee_export")` |

**Jumlah route final:** **16** setelah alias trailing slash dihapus. Route test mengunci 16 dan memastikan alias tidak terdaftar.

**Middleware group:** `RequireManagementReadOnly` wajib; management GET 200, semua mutasi 403.

### 6.4 Migrasi scope

1. Tambah 4 resource ke `catalog.go`; update tes 38 → 42.
2. Tambah mapping multi `view non employees` + explicit `export non employee pph`.
3. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
   - `unknown=0`;
   - resource baru muncul sebagai baris baru;
   - hanya superadmin yang punya akses (grant lama).
4. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
5. Periksa `permission_scopes`:
   - superadmin otomatis penuh saat runtime;
   - role lain tidak punya baris non-employee kecuali diberi manual.
6. Uji login superadmin, HR, `hr_ast`, `manajemen`, `management`, V-only, no-V.

**Catatan:** migrasi M9 kumulatif di atas 135 baris / 37 resource (M8). Tidak ada perubahan skema.

### 6.5 Perilaku UI

| Kondisi | Perilaku |
|---------|----------|
| `V = false` | Menu dan route Non Karyawan tidak tampil; akses langsung diarahkan ke home |
| `V = true`, `C/U/D = false` | Halaman tampil; tombol Tambah/Edit/Hapus/Simpan/Hitung Ulang **disabled** dengan tooltip |
| Management | GET 200; semua mutasi 403; tombol disabled |
| Superadmin | Semua resource sesuai katalog |
| `non_employee_export` V-only | Tombol ekspor aktif; tombol mutasi mengikuti resource lain |
| `non_employee_report` V-only | Halaman Laporan tampil; ekspor mengikuti `non_employee_export` |
| `non_employee_income` V-only | Halaman PPh tampil; tombol catat/hitung ulang disabled |

---

## 7. Frontend dan Gap

### 7.1 Route dan resource

Ubah `web/src/router/index.js:234-236`:

| Route | `meta.resource` | `meta.scope` |
|-------|-----------------|--------------|
| `non-employee.data` | `non_employees` | `view` |
| `non-employee.pph` | `non_employee_income` | `view` |
| `non-employee.laporan` | `non_employee_report` | `view` |

Hapus entri `ROUTE_PERMISSIONS` `non-employee.*` (`373-375`).

### 7.2 Menu

`web/src/Layouts/Admin/Sidebar.vue:131-133`:

| Item | Resource | Scope |
|------|----------|-------|
| Data Non Karyawan | `non_employees` | `view` |
| PPh Non Karyawan | `non_employee_income` | `view` |
| Laporan PPh Non Karyawan | `non_employee_report` | `view` |

### 7.3 Perbaikan halaman

| Halaman | Perbaikan |
|---------|-----------|
| Data | `canCreate/canUpdate/canDelete('non_employees')`; tombol disabled, bukan hilang; filter **Belum ditugaskan** (`work_base_id=0`) untuk master tanpa buku; form mewajibkan work base |
| PPh | `canCreate/canUpdate/canDelete('non_employee_income')`; `canExport = canView('non_employee_export')`; `fetchOptions` mengirim `work_base_id`; `requestBody` mengirim `work_base_id`; tombol disabled V-only |
| Laporan | `canExport = canView('non_employee_export')`; route memakai `non_employee_report` |
| RolePermissionsTab | Tambah grup **Non Karyawan** berisi 4 resource |

### 7.4 Pola tombol

- Tombol mutasi dirender **disabled** (bukan hilang) untuk V-only, dengan tooltip.
- `Hitung Ulang` dan `Simpan` mengikuti scope income.
- `Ekspor` mengikuti `non_employee_export`.
- Setelah simpan/hitung ulang, muat ulang rekap dan statistik.

### 7.5 Halaman Supervisor

Tidak ada halaman Supervisor Non Karyawan. Tidak ada perubahan.

---

## 8. Dead Code / Dead Route M9

| ID | Item | Tindakan |
|----|------|----------|
| M9-D1 | `GET /api/v1/non-employees/` dan `POST /api/v1/non-employees/` | Hapus alias setelah grep/verifikasi klien |
| M9-D2 | `nextCode` berbasis `MAX(id)+1` | Ganti pola insert placeholder + update kode |
| M9-D3 | Error DB yang ditelan di `taxdb.go` | Propagasikan |
| M9-D4 | `total_penerima` yang mencampur terdaftar/tercatat | Pisahkan statistik |
| M9-D5 | Tidak ada route test/integrity script | Tambah |
| M9-D6 | Kode mati/duplikat setelah refactor work base | Hapus setelah grep |

**Aturan:** setiap penghapusan route/handler/komponen harus disertai grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, dan route test yang memastikan route mati tidak terdaftar. Bila ada klien eksternal yang belum teridentifikasi, route dipertahankan dengan catatan sunset.

---

## 9. Paket Kerja M9

### 9.1 Urutan dan dependency

```
M9-01 Inventaris baseline (selesai)
   ↓
M9-02 RBAC + table ownership
   ↓
M9-03 Work base, periode, dan route guard
   ↓
M9-04 Master non-employee hardening
   ↓
M9-05 Penghasilan: snapshot, transaksi, dan hitung ulang
   ↓
M9-06 Integrasi tarif PPh + error handling
   ↓
M9-07 Rekap, laporan tahunan, ekspor
   ↓
M9-08 Frontend
   ↓
M9-09 Integritas, cleanup, dokumen, verifikasi
```

### M9-01 — Inventaris baseline

- `docs/inventaris-m9-non-employee.md` (selesai).
- Tidak ada perubahan kode.

**Tes:** tidak ada; baseline route/DB dicatat.

### M9-02 — RBAC dan table ownership

- `internal/auth/catalog.go`: 4 resource.
- `internal/auth/scope.go`: mapping multi + explicit.
- `internal/auth/rbac_v2_test.go`, `m9_scopes_test.go`.
- `internal/platform/dbpolicy/policy.go`: `OwnerNonEmployee` + 2 rule.
- `internal/platform/dbpolicy/policy_test.go`.
- `cmd/migrate-scopes` dry-run/apply (setelah review).

**Gate:** katalog 42; `unknown=0`; 2 rule lolos tes tulis/baca.

### M9-03 — Work base, periode, dan route guard

- Helper validasi work base aktif + periode di `nonemployee` (gunakan `domain.GetPeriod`/`work_bases` read-only).
- `module.go`: seluruh 16 route memakai V/C/U/D + `RequireManagementReadOnly`.
- Hapus alias trailing slash.
- `module_route_test.go` mengunci 16 route.
- `periods`/`options` mendukung `work_base_id`; `options` memfilter work base dan `active=1`.

**Gate:** V-only GET 200, mutasi 403; management mutasi 403; route alias tidak terdaftar.

### M9-04 — Master non-employee hardening

- `store`: kode transaksional (`TMP-uuid` → `NE-%04d`).
- `validateMaster`: work base wajib aktif; NIK/NPWP/PTKP/email tetap; tolak perubahan work base bila sudah punya income.
- `destroy`: tetap menolak bila ada income.
- `index`: filter work base; `work_base_id=0` menampilkan master tanpa buku (belum ditugaskan); penanda `has_incomes`.
- Tes: work base wajib/nonaktif, perubahan work base dengan income, kode unik, warning NIK/NPWP.

**Gate:** master baru selalu punya work base; tidak ada perubahan work base yang memindahkan riwayat.

### M9-05 — Penghasilan: snapshot, transaksi, dan hitung ulang

- `incomeInput` mendapat `WorkBaseID`.
- `validateIncome`: wajib work base + period; cocok dengan master.
- `computeIncome`: simpan snapshot work base; jangan ambil dari master saat update/recalculate.
- `incomeStore`: transaksi + lock master + cek duplikat; `income.work_base_id` dari input.
- `incomeUpdate`: hanya field yang diizinkan; work base/period/non-employee tidak berubah.
- `pphRecalculate`: transaksi; snapshot work base tetap; error per baris dilaporkan.
- `recapRows`: join/filter `work_base_id`.
- Tes: duplikat, work base mismatch, snapshot tetap setelah master pindah (bila diizinkan), recalculate tidak memindahkan.

**Gate:** tidak ada penghasilan yang berpindah buku; rekap hanya buku terpilih.

### M9-06 — Integrasi tarif PPh dan error handling

- `taxdb.go`: `loadTaxConfig`, `dbTerLookup`, `dbProgressiveLookup` mengembalikan error.
- `computeIncome`: `ter_bulanan` tanpa config/tarif → `422`.
- `bukan_pegawai`: fallback Pasal 17 dipertahankan.
- `ter_harian`: aturan PP 58/2023 dipertahankan.
- Tes: config kosong, TER kosong, progressive kosong, error DB, non-NPWP, DTP.

**Gate:** tidak ada PPh 0 diam-diam karena tabel tarif hilang; angka sama dengan baseline untuk data uji.

### M9-07 — Rekap, laporan tahunan, dan ekspor

- `recapRows`: filter work base; statistik `total_terdaftar`/`total_dicatat`.
- `ReportRows`: filter work base + tahun; `availableYears` difilter.
- `annual`: detail bulanan; tidak ada baris lintas buku.
- Ekspor memakai data yang sama dengan layar.
- `read_service.go` + tes paritas dengan query langsung.
- PPh `nonEmployeeSummary` memakai `ReadService.ReportRows` (read-only).

**Gate:** rekap/laporan tidak bocor lintas work base; ekspor sama dengan layar; PPh tahunan tetap sama.

### M9-08 — Frontend

- Route `meta.resource`/`scope`; hapus `ROUTE_PERMISSIONS`.
- Sidebar resource/scope.
- Data: tombol per scope, work base wajib, filter **Belum ditugaskan** untuk data historis tanpa buku.
- PPh: options/request membawa work base; tombol per scope.
- Laporan: resource `non_employee_report`; ekspor `non_employee_export`.
- RolePermissionsTab grup Non Karyawan.
- `npm run build`, `node --test src/utils/permissionScopes.test.js`.

**Gate:** 3 route Admin; tidak ada route mock; V-only melihat tombol disabled; management read-only.

### M9-09 — Integritas, cleanup, dokumen, verifikasi

- `scripts/2026-12-07-m9-non-employee-integrity.sql`: laporan read-only.
- Hapus alias/helper mati yang disetujui.
- Update `docs/inventaris-m9-non-employee.md` bila ada koreksi dan `docs/rencana-modul-m9-non-employee.md` §16.
- Update `scripts/api-paths.json`/`pages.json` bila ada.
- Jalankan verifikasi:

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
HRIS_NE_IT=1 go test ./internal/modules/nonemployee -v
go run ./cmd/routedump | grep -i non-employee
```

**Gate:** skrip integritas berjalan; temuan historis tercatat; tidak ada dead code dalam lingkup.

---

## 10. Migrasi dan Skrip

### 10.1 Integritas

File baru `scripts/2026-12-07-m9-non-employee-integrity.sql` (read-only):

- Duplikat `non_employee_incomes (non_employee_id, pay_period_id)`.
- Income tanpa non-employee/periode.
- Income dengan `period_year/month` tidak cocok periode.
- Master tanpa work base dan income tanpa work base.
- Income dengan work base berbeda dari master.
- Income DTP dengan `pph_deducted > 0`; non-DTP dengan `pph_deducted <> pph_amount`.
- Master nonaktif dengan income baru.
- Master dengan NIK/NPWP yang juga dipakai karyawan.
- `nextCode` gap/kode tidak berpola `NE-xxxx`.
- Config PPh aktif dan jumlah TER/progresif.
- Baris `permission_scopes` non-employee.

Tidak ada `UPDATE`/`DELETE` otomatis.

### 10.2 Migrasi scope

```bash
go run ./cmd/migrate-scopes -dry-run -report -preserve-existing
go run ./cmd/migrate-scopes -apply -preserve-existing
```

### 10.3 Urutan operasional

1. Backup DB.
2. Jalankan skrip integritas read-only; catat temuan.
3. Build & test kode.
4. Migrasi scope dry-run; pastikan `unknown=0`.
5. Migrasi scope apply.
6. Build ulang `hris.exe`; restart server; cek `/api/health`.
7. Smoke non-employee dan role.
8. Uji master/income pada salinan/periode uji; bandingkan angka PPh dengan baseline.

### 10.4 Rollback

- Kode: revert branch/commit M9.
- DB: migrasi scope hanya menambah baris; rollback dengan menghapus baris resource M9 bila diperlukan (dengan backup).
- Tidak ada perubahan data pajak otomatis.
- Perubahan work base snapshot tidak menulis ulang data lama.

---

## 11. Rencana Tes

### 11.1 Unit

- Validasi master: work base wajib/aktif, kategori/metode, NIK, NPWP, PTKP, email, kontrak.
- Validasi income: work base wajib, period, master match, duplikat, nominal negatif, hari kerja.
- Snapshot: work base/period/non-employee immutable.
- Rekap: tidak ada baris lintas work base.
- Tax: test lama + config kosong, TER kosong, progressive kosong, error DB.
- Mapping permission M9.

### 11.2 Matriks route × role

| Route | superadmin | HR (jika diberi) | manajemen (jika diberi) | V-only | no-V |
|-------|-----------|------------------|--------------------------|--------|------|
| GET master/rekap/laporan | 200 | 200 | 200 | 200 | 403 |
| POST/PUT/DELETE master | 200 | sesuai scope | 403 | 403 | 403 |
| POST/PUT/DELETE income | 200 | sesuai scope | 403 | 403 | 403 |
| POST preview/recalculate | 200 | sesuai scope | 403 | 403 | 403 |
| GET export | 200 | sesuai scope | 403 | 200 | 403 |

### 11.3 Integrasi (`HRIS_NE_IT=1`)

- Master create/update/delete; work base wajib; perubahan work base dengan income ditolak.
- Income store/update/delete; duplikat ditolak; snapshot tetap.
- Recalculate transaksi; work base tidak berubah.
- Rekap/annual tidak bocor lintas work base.
- ReadService parity dengan query langsung.
- PPh annual summary tetap sama.

### 11.4 Frontend

- `vite build`.
- `permissionScopes.test.js`.
- Uji manual: V-only tombol disabled; management read-only; menu muncul/hilang sesuai V.

### 11.5 Regresi

- PPh tahunan non-employee summary sebelum/sesudah.
- Laporan tahunan/rekap total sebelum/sesudah untuk data uji.
- Smoke demo lama tetap 15/15.

---

## 12. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
|--------|--------|----------|
| Work base wajib mengubah perilaku data lama | Data `NULL` tidak bisa dicatat | Penanda UI, laporan integritas, keputusan D-2/D-3 |
| Snapshot work base mengubah rekap historis | Angka rekap berubah | Uji data historis; bandingkan sebelum/sesudah |
| Rekap diperbaiki menghilangkan baris lintas buku | Angka turun | Itu bug yang diperbaiki; catat di hasil |
| Grant role hanya superadmin | HR tidak bisa memakai | Dokumentasikan; superadmin memberi scope |
| TER/config kosong ditolak | Input gagal | Pesan jelas; config M10 sudah ada |
| Recalculate transaksi | Sebagian baris gagal | Laporkan error per baris; rollback bila disetujui |
| Duplikat race | Dua baris income | Lock master + transaksi; integrity report |
| PPh config read-only berubah | Angka berbeda | Snapshot config ID + uji paritas |
| Alias route dipakai klien eksternal | Integrasi putus | Grep + konfirmasi + sunset |
| Data historis NULL | Laporan tidak lengkap | Laporkan; migrasi manual terpisah |

---

## 13. Definition of Done M9 (G-M9)

- `go build ./...`, `go vet ./...`, `go test ./...`, `gofmt` bersih.
- Katalog 42 resource; mapping 4 permission + multi-resource; tes lulus.
- 16 route non-employee punya guard V/C/U/D; `RequirePermission` dihapus.
- `RequireManagementReadOnly` aktif; management GET 200, mutasi 403.
- Semua endpoint memvalidasi work base aktif, periode, dan kecocokan master × penghasilan.
- 2 tabel terdaftar `OwnerNonEmployee`; PPh tidak menulis tabel M9.
- Rekap/laporan tidak membaca work base lain; snapshot work base/period/non-employee tidak berubah.
- Income duplikat ditolak secara transaksional.
- TER/config kosong menghasilkan error, bukan PPh 0.
- `ReadService` dipakai PPh; kontrak `ReportRow` stabil.
- Tidak ada dead route/handler/komponen/permission dalam lingkup; pengecualian punya tanggal sunset.
- Smoke alur dan role lulus.
- Paritas PPh/rekap/laporan lulus.
- Dokumentasi §16 diperbarui.

**Gate M9 penuh digabung ke G-CORE** sesuai `docs/rencana_pengerjaan_upgrade_v2.md` §10A.7.

---

## 14. Keputusan yang Diminta

| # | Pertanyaan | Usulan |
|---|------------|--------|
| D-1 | Apakah resource RBAC dipecah 4 (`non_employees`, `non_employee_income`, `non_employee_report`, `non_employee_export`)? | **Ya** |
| D-2 | Apakah master baru/perubahan wajib work base aktif? | **Ya**; data lama `NULL` hanya dilaporkan |
| D-3 | Apakah income wajib work base dan harus sama dengan master? | **Ya** |
| D-4 | Apakah work base income menjadi snapshot immutable, dan perubahan work base master ditolak bila sudah ada income? | **Ya** |
| D-5 | Apakah rekap/opsi diperbaiki agar hanya membaca work base terpilih? | **Ya** |
| D-6 | Apakah recalculate memakai satu transaksi penuh (rollback bila ada baris gagal), atau update baris valid + laporkan yang gagal? | **Update baris valid + laporkan**, dengan transaksi per batch |
| D-7 | Apakah TER bulanan tanpa tabel tarif ditolak `422`? | **Ya** |
| D-8 | Apakah grant role dipertahankan hanya superadmin, atau diberi default ke HR/manajemen? | **Pertahankan hanya superadmin**; grant manual lewat User Management |
| D-9 | Apakah `pph_configs`/`ter_rates`/`progressive_rates` dibaca langsung (read-only) sampai M10? | **Ya**, dicatat sebagai utang kontrak |
| D-10 | Apakah alias trailing slash dihapus? | **Ya**, setelah verifikasi klien |
| D-11 | Apakah verifikasi G-M9 digabung ke G-CORE? | **Ya** |

---

## 15. Keputusan Final

User menyetujui D-1 sampai D-11 pada 7 Desember 2026 dan meminta eksekusi langsung.

| # | Keputusan | Status |
|---|-----------|--------|
| D-1 | 4 resource: `non_employees`, `non_employee_income`, `non_employee_report`, `non_employee_export` | Disetujui & dieksekusi |
| D-2 | Master baru/perubahan wajib work base aktif; data lama `NULL` dilaporkan | Disetujui & dieksekusi |
| D-3 | Income wajib work base dan harus sama dengan master | Disetujui & dieksekusi |
| D-4 | Work base income immutable; perubahan work base master ditolak bila sudah ada income | Disetujui & dieksekusi |
| D-5 | Rekap/opsi hanya membaca work base terpilih | Disetujui & dieksekusi |
| D-6 | Recalculate memakai transaksi untuk baris valid dan melaporkan baris gagal | Disetujui & dieksekusi |
| D-7 | TER bulanan tanpa tarif ditolak `422` | Disetujui & dieksekusi |
| D-8 | Grant role dipertahankan hanya superadmin | Disetujui & dieksekusi |
| D-9 | `pph_configs`/`ter_rates`/`progressive_rates` dibaca langsung (read-only) sampai M10 | Disetujui & dieksekusi |
| D-10 | Alias trailing slash dihapus | Disetujui & dieksekusi |
| D-11 | Verifikasi G-M9 digabung ke G-CORE | Disetujui & dieksekusi |

---

## 16. Hasil Implementasi M9

**Status:** dieksekusi 7 Desember 2026 di branch `m9-non-employee`, di-commit `31f9e13`, di-merge fast-forward ke `master`, dan di-push ke `origin/master`. Verifikasi gate penuh tetap digabung ke G-CORE.

### 16.1 RBAC dan route

- `internal/auth/catalog.go` — 4 resource baru: `non_employees` (All), `non_employee_income` (All), `non_employee_report` (V), `non_employee_export` (V). Katalog 38 → **42**.
- `internal/auth/scope.go` — `view non employees` menjadi tiga resource V; `manage non employee pph data` → `non_employee_income` All; `export non employee pph` → `non_employee_export` V.
- `internal/auth/m9_scopes_test.go` — katalog, mapping, multi-resource, sanitize.
- `internal/auth/rbac_v2_test.go` — jumlah katalog 42.
- `internal/modules/nonemployee/module.go` — 16 route memakai V/C/U/D dan `RequireManagementReadOnly`; alias trailing slash dihapus.
- `internal/modules/nonemployee/module_route_test.go` — mengunci 16 route dan memastikan alias tidak terdaftar.
- `cmd/routedump` — **16 route** Non-Employee.

### 16.2 Kepemilikan tabel

- `internal/platform/dbpolicy/policy.go` — `OwnerNonEmployee` + rule `non_employees` dan `non_employee_incomes` (`ReadAll`).
- `internal/platform/dbpolicy/policy_test.go` — tes tulis/baca tabel M9 dan larangan tulis ke PPh/Employee/Payroll/Org.
- `pph_configs`, `ter_rates`, `progressive_rates` tetap read-only; belum didaftarkan karena milik M10.

### 16.3 Work base, master, dan penghasilan

- Master baru/perubahan wajib work base aktif; `work_base_id=0` pada daftar menampilkan master **Belum ditugaskan**.
- Perubahan work base master ditolak bila sudah punya penghasilan.
- Kode `NE-xxxx` dibuat transaksional: insert kode sementara + update dari ID.
- Income wajib `work_base_id`; harus sama dengan master; disimpan sebagai snapshot dan tidak berubah saat update/recalculate.
- Duplikat income dicek di dalam transaksi dengan `SELECT ... FOR UPDATE` pada master; race dua request tidak lagi membuat dua baris.
- Recalculate hanya memproses work base terpilih, menjaga snapshot, dan menyimpan baris valid dalam satu transaksi.
- Rekap/opsi memfilter `work_base_id`; penghasilan dari buku lain tidak bocor.

### 16.4 PPh dan kontrak baca

- `taxdb.go` — `loadTaxConfig`, `dbTerLookup`, `dbProgressiveLookup` mengembalikan error; error DB dipropagasikan.
- `computeIncome` — `ter_bulanan` tanpa config/TER ditolak `422`; work base master × income divalidasi.
- `read_service.go` — `Master`, `IncomesForPeriod`, `ReportRows`, `ReportTotals`.
- `internal/modules/pph/annual.go` — ringkasan non karyawan memakai `nonemployee.NewReadService(...).ReportRows` dan mempropagasikan error.
- `annual.go`/`export.go` Non-Employee memakai `ReadService.ReportRows`; `availableYears` difilter work base.

### 16.5 Frontend

- `router/index.js` — route Non-Employee memakai `meta.resource`/`meta.scope`; entri `ROUTE_PERMISSIONS` dihapus.
- `Layouts/Admin/Sidebar.vue` — tiga item memakai `resource`/`scope`.
- `RolePermissionsTab.vue` — grup **Non Karyawan** berisi 4 resource.
- `Data/Index.vue` — `canCreate/canUpdate/canDelete('non_employees')`; tombol filter **Belum ditugaskan**; peringatan buku kosong.
- `Pph/Index.vue` — `canCreate/canUpdate/canDelete('non_employee_income')`, `canExport` dari `non_employee_export`; opsi dan request membawa `work_base_id`.
- `Laporan/Index.vue` — ekspor memakai `non_employee_export`.

### 16.6 Verifikasi yang sudah dijalankan

- `go build ./...` — lulus.
- `go test ./...` — lulus (seluruh paket).
- `go vet ./...` — lulus.
- `gofmt` pada file yang diubah — bersih.
- `npx vite build` — lulus.
- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- `go run ./cmd/routedump | grep -i non-employee` — **16 route**; alias trailing slash **404**.
- `HRIS_NE_IT=1 go test ./internal/modules/nonemployee -run TestMasterAndIncomeRollback` — lulus; master tanpa work base 422, create master/income 201, duplikat 422, recalculate menjaga `work_base_id`.
- `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` — `unknown=0`, `new_scope_rows=0`, `existing_rows=135` (hanya superadmin punya grant lama).
- `go run ./cmd/migrate-scopes -apply -preserve-existing` — selesai; `permission_scopes` tetap **135 baris / 37 resource**.
- Smoke demo — **15/15 lulus**.
- Smoke M9 GET:
  - `periods`, `options`, daftar buku aktif, daftar belum ditugaskan, detail master, rekap, laporan tahunan, dua ekspor — **200**.
  - `GET /api/v1/non-employees/` (alias) — **404**.
  - Rekap periode 10 buku 1 hanya memuat `NE-0002`; income `NE-0001` (work base `NULL`) tidak bocor.
  - Laporan tahunan 2026 buku 1: 1 penerima, bruto 1.600.000, PPh 40.000.
- Guard role: `superadmin` 200/422; `hrmanager`, `hr_ast`, `manajemen`, `adm_manager` — **403** untuk master/rekap/mutasi (sesuai D-8).
- PPh tahunan karyawan tetap 200; ringkasan non karyawan 1 penerima, bruto 1.600.000, PPh 40.000.

### 16.7 Sisa pekerjaan / utang

- Commit `31f9e13` sudah di-merge fast-forward ke `master` dan di-push ke `origin/master`.
- Hanya superadmin memiliki akses; HR/manajemen perlu diberi scope lewat User Management (D-8).
- 1 master (`NE-0001`) dan 1 income periode 10/2026 masih tanpa work base; dilaporkan, tidak diubah otomatis.
- Tidak ada unique index `(non_employee_id, pay_period_id)`; duplikat dijaga transaksi aplikasi.
- `pph_configs`/`ter_rates`/`progressive_rates` masih dibaca langsung; menunggu `pph.ReadService` M10.
- Halaman Supervisor Non Karyawan tidak ada.
- Gate G-M9 penuh digabung ke G-CORE.

---

## 17. Operasional yang Dijalankan

| Langkah | Hasil |
|---------|-------|
| Commit & push | `31f9e13` di branch `m9-non-employee`; merge fast-forward ke `master`; push ke `origin/master` |
| Backup DB | `C:/Users/TENGKU/AppData/Local/Temp/hris_go-m9-backup-20261207-103211.sql` (277 MB) |
| Skrip integritas | `scripts/2026-12-07-m9-non-employee-integrity.sql` berjalan; 1 master dan 1 income tanpa work base; 0 duplikat/orphan/mismatch |
| Migrasi scope | dry-run `unknown=0`, `new_scope_rows=0`; apply selesai; `permission_scopes` 135 baris / 37 resource |
| Build & restart server | `hris.exe` dibangun; server PID **13708**; `/api/health` **200** |
| Smoke demo | `node scripts/smoke.mjs` — **15/15 lulus** |
| Smoke M9 GET | semua endpoint **200**; alias **404**; rekap tidak bocor lintas buku |
| Guard role | hanya superadmin yang lolos; role lain 403 sesuai keputusan D-8 |
| Integrasi rollback | master/income/recalculate lulus tanpa mengubah data |
