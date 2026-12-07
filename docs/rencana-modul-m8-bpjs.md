# Rencana Teknis M8 — BPJS

**Tanggal:** 7 Desember 2026
**Prasyarat:** M3 Employee selesai dan sudah di-merge; periode payroll (M11) tersedia sebagai domain baca. M7 Attendance selesai, di-commit (`ec1b431`, `5a9dd68`), dan di-push ke `origin/master`.
**Dasar:** `docs/inventaris-m8-bpjs.md`, `docs/rencana_pengerjaan_upgrade_v2.md` §10A, `docs/catatanku.md`, `docs/rencana-modul-m7-attendance.md` §5–§6 dan §16–§17, `docs/inventaris-m7-attendance.md`, `docs/rencana-modul-m6-leave.md` §5–§6 dan §16, `docs/inventaris-m6-leave.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`.
**Sifat:** M8 memisahkan BPJS dari Payroll/Settings menjadi modul pemilik, menerapkan RBAC dan table ownership, lalu memperbaiki semantik keanggotaan, konfigurasi temporal, dan generate iuran.
**Larangan:** jangan menyentuh engine/tabel/route Supervisor; jangan mengubah definisi karyawan aktif (SCH-01); jangan menambah DSN/pool kedua; jangan menulis tabel Payroll/Employee dari BPJS; jangan mengubah angka iuran historis secara otomatis.

---

## 0. Ringkasan Keputusan (usulan)

| # | Keputusan | Usulan |
|---|-----------|--------|
| K-1 | Resource RBAC M8 | **4 resource**: `bpjs_membership`, `bpjs_contributions`, `bpjs_configs`, `bpjs_export` |
| K-2 | Permission tanpa route | **Retire** `manage bpjs membership` |
| K-3 | Kepemilikan kode | Pindah handler BPJS dari `payroll`/`settingsdata` ke **`internal/modules/bpjs`**; URL tidak berubah |
| K-4 | Konfigurasi | Model **temporal**: banyak config aktif, pilih `effective_date` terbaru ≤ akhir periode; hapus penonaktifan otomatis |
| K-5 | Keanggotaan tanpa baris | Generate **mematerialisasi** baris untuk semua anggota; default peserta tetap seperti perilaku lama |
| K-6 | Perubahan flag | Nominal lama **dikosongkan** dan `last_generated_at` di-reset; generate ulang wajib |
| K-7 | Lock payroll | Mutasi membership dan generate **ditolak** saat payroll terkunci; payroll yang sudah generated hanya diberi peringatan |
| K-8 | Tanggungan KES | `kesehatan_dependents` **dibuka** di API/UI (0–5) dan dipakai pada iuran karyawan KES |
| K-9 | Batas upah | Cap hanya untuk JHT/JP/KES; JKK/JKM memakai dasar upah penuh (perilaku lama dipertahankan) |
| K-10 | Kontrak baca | Payroll/PPh/Reports memakai **`bpjs.ReadService`**; Dashboard tetap membaca `pay_records` |
| K-11 | Kolom mati | Kolom `employee_bpjs`/`bpjs_configs` yang tidak dipakai **dipertahankan** sebagai reserved; tidak ada drop di M8 |
| K-12 | Route mati | Hapus `GET/POST /settings/payroll-configs/bpjs`; `bpjs-configs-active` dihapus setelah verifikasi klien eksternal |
| K-13 | Gate | Verifikasi G-M8 digabung ke **G-CORE** |

Keputusan yang masih perlu persetujuan ada di §14.

---

## 1. Tujuan M8

1. Menjadikan BPJS **pemilik tunggal** tabel `employee_bpjs` dan `bpjs_configs`.
2. Menerapkan **RBAC V/C/U/D** dan **management view-only** pada seluruh route BPJS.
3. Menegakkan **periode, work base, Karyawan Periode, lock payroll, dan status** pada keanggotaan dan generate iuran.
4. Menyediakan **service contract** agar Payroll, PPh, dan Reports membaca BPJS dengan semantik yang sama dan tidak menduplikasi query.
5. Memperbaiki **pemilihan konfigurasi per periode** agar config historis tetap terbaca saat periode lama dihitung ulang.
6. Membuat keanggotaan **eksplisit**: karyawan tanpa baris, bukan peserta, dan dasar upah 0 tidak lagi ambigu.
7. Menutup gap validasi: work base aktif, lock payroll, deskripsi config, tanggal efektif ganda, hapus config aktif, dan stale amounts.
8. Membersihkan route, handler, model, permission, dan halaman yang mati.
9. Menyiapkan BPJS sebagai **input Payroll (M11) dan PPh (M10)** dengan angka yang dapat dilacak.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Cakupan |
|------|---------|
| Keanggotaan | `employee_bpjs`, daftar peserta per periode × work base, upsert flag TK/KES/PEN, tanggungan KES |
| Iuran | Generate iuran, ringkasan, daftar per karyawan, ekspor XLSX |
| Konfigurasi | `bpjs_configs`, CRUD, aktivasi/nonaktivasi, pemilihan config per tanggal |
| RBAC/ownership | Katalog, mapping permission, `dbpolicy`, route guard, UI guard |
| Kontrak | `bpjs.ReadService` untuk Payroll/PPh/Reports |
| Frontend | Route/menu/tombol Admin BPJS; tautan Settings; grup User Management |
| Dokumentasi | Inventaris, rencana, hasil, skrip integritas |
| Data | Laporan integritas read-only; tidak ada rewrite otomatis |

### 2.2 Out of scope

| Area | Alasan |
|------|--------|
| Backend Supervisor `/api/v1/supervisor/*bpjs*` | Fase Supervisor setelah G-CORE |
| Halaman Supervisor BPJS | Deferred; jangan diubah |
| Perhitungan PPh dan payroll | M10/M11; M8 hanya menyediakan data |
| Laporan BPJS (halaman/route Reports) | M12; M8 menyediakan service baca dan boleh memigrasikan query-nya |
| Definisi karyawan aktif (SCH-01) | Perbaikan terjadwal terpisah |
| Perubahan skema besar / drop kolom | Risiko tinggi; kolom mati dipertahankan sebagai reserved |
| Normalisasi data historis otomatis | Perlu keputusan bisnis; hanya dilaporkan |
| Upload/download nomor BPJS massal | Tidak diminta; nomor tetap di Employee |

---

## 3. Inventaris dan Koreksi

Angka baseline lengkap ada di `docs/inventaris-m8-bpjs.md`. Ringkasan koreksi:

| Temuan baseline | Koreksi M8 |
|-----------------|------------|
| 19 route masih `RequirePermission` | 14 route BPJS pindah ke `RequireView/Create/Update/Delete` atau `RequireAnyResourceScope`; 2 route legacy dan 1 route `bpjs-configs-active` dihapus |
| 10 permission lama, 1 tanpa route | Petakan 6 permission Core; retire `manage bpjs membership`; 3 permission Supervisor tetap deferred |
| 0 baris `permission_scopes` BPJS | Katalog 34 → 38 resource; migrasi scope kumulatif |
| 2 tabel BPJS belum terdaftar `dbpolicy` | Daftarkan `OwnerBPJS` + `ReadAll` |
| Handler tersebar di `payroll`, `settingsdata`, `settings` | Pindah ke `internal/modules/bpjs`; Settings berhenti memiliki route BPJS |
| Config lama dinonaktifkan saat config baru dibuat | Model temporal; pilih berdasarkan `effective_date` |
| Beberapa config bisa aktif sekaligus | Validasi tanggal efektif dan aktivasi |
| Karyawan tanpa baris dianggap peserta penuh | Materialisasi baris saat generate + label UI |
| Flag berubah tetapi nominal lama tetap | Kosongkan nominal dan reset `last_generated_at` |
| `kesehatan_dependents` tidak bisa diisi | Buka field + validasi + pakai di hitungan |
| Payroll/PPh/Reports query langsung | `bpjs.ReadService` |
| Tidak ada route test/integrity script BPJS | Tambah keduanya |

---

## 4. Prinsip Data dan Aturan Bisnis

### 4.1 Periode, work base, dan Karyawan Periode

**Aturan wajib untuk semua endpoint BPJS:**

1. `pay_period_id` wajib > 0, baris `pay_periods` ada dan `deleted_at IS NULL`.
2. `work_base_id` wajib > 0 pada daftar keanggotaan/iuran/generate; baris `work_bases` ada, `deleted_at IS NULL`, dan `is_active = 1`.
3. Karyawan harus ada di `employee_period_members` untuk pasangan periode × work base. Karyawan di luar membership ditolak `422` dengan nama karyawan dan work base.
4. Baris `employees` harus `deleted_at IS NULL`.
5. Tidak ada kolom `work_base_id` pada `employee_bpjs`; work base adalah lensa daftar.
6. `employee_bpjs` unik per `(employee_id, pay_period_id)`. Bila ada baris soft-deleted, upsert menghidupkan kembali baris yang sama.

### 4.2 Keanggotaan

**Definisi flag:**

| Flag | Arti |
|------|------|
| `has_bpjs_tk` | Peserta BPJS Ketenagakerjaan: JHT, JKK, JKM |
| `has_bpjs_ks` | Peserta BPJS Kesehatan |
| `has_bpjs_pen` | Peserta JP (pensiun) |

**Aturan:**

1. Baris yang belum ada berarti **belum dikonfigurasi**; perilaku lama menganggap peserta penuh (`true/true/true`). M8 mempertahankan default itu tetapi menampilkannya sebagai “belum dikonfigurasi”.
2. Generate **membuat baris** untuk seluruh anggota periode × work base, termasuk yang bukan peserta dan yang dasar upahnya 0. Dengan begitu status keanggotaan menjadi eksplisit dan tidak bergantung pada default.
3. Ketiga flag boleh `false`; baris tersebut adalah **bukan peserta** dan nominalnya 0.
4. `kesehatan_dependents` = jumlah tanggungan tambahan yang menambah 1% iuran karyawan KES per orang. Nilai divalidasi bilangan bulat 0–5 (batas bisnis final diminta di D-8).
5. Nomor BPJS TK/KES tetap milik `employee_profiles` (Employee). BPJS hanya membaca dan menampilkannya; kolom nomor di `employee_bpjs` tidak dipakai.
6. Perubahan flag atau tanggungan pada baris yang sudah pernah digenerate **mengosongkan** seluruh nominal dan `last_generated_at` baris itu. UI menandai “perlu generate ulang”.
7. Upsert keanggotaan ditolak bila payroll periode untuk karyawan tersebut berstatus `locked` (`pay_records.status='locked'`).

### 4.3 Konfigurasi

**Definisi:**

- `is_active` = konfigurasi boleh dipakai. **Banyak konfigurasi boleh aktif**; yang menentukan adalah tanggal efektif.
- Konfigurasi yang berlaku untuk suatu tanggal/periode = baris `is_active=1`, `deleted_at IS NULL`, dan `effective_date` **terbesar** yang ≤ akhir periode (atau ≤ tanggal yang diminta).

**Aturan:**

1. `effective_date` wajib dan valid.
2. Dua konfigurasi non-deleted tidak boleh memiliki `effective_date` yang sama (validasi aplikasi; bukan unique index karena soft delete).
3. Create/update **tidak** menonaktifkan konfigurasi lain secara otomatis. `activate`/`deactivate` hanya mengubah flag baris yang dipilih.
4. Delete ditolak bila konfigurasi masih `is_active=1`; nonaktifkan dulu. Delete tetap soft delete.
5. `description` maksimum **255** karakter mengikuti kolom DB.
6. Persentase divalidasi 0–100; `max_wage_cap` ≥ 0. Nilai 0 berarti **tanpa batas**.
7. `scope_type`, `scope_id`, `end_date`, dan `version` tidak dipakai dan tidak diekspos di UI; dipertahankan sebagai reserved.
8. Bila tidak ada konfigurasi yang berlaku untuk periode, generate mengembalikan `422` dengan instruksi membuka Konfigurasi BPJS.

### 4.4 Dasar upah dan tarif

**Dasar upah (`bpjs_base_salary`):**

```
gaji pokok + tunjangan masa kerja + tunjangan
```

Nilai diambil dari `payroll.SalaryValues` (komponen gaji per karyawan × periode). Rincian `gaji_pokok`, `tj_masa_kerja`, dan `tunjangan` disimpan di baris agar laporan dapat menelusuri.

**Tarif:**

| Program | Perusahaan | Karyawan | Dasar |
|---------|------------|----------|-------|
| JHT | `jht_employer%` | `jht_employee%` | `min(base, max_wage_cap)` |
| JKK | `jkk%` | — | `base` |
| JKM | `jkm%` | — | `base` |
| JP | `jp_employer%` | `jp_employee%` | `min(base, max_wage_cap)` |
| KES | `kesehatan_employer%` | `kesehatan_employee% + dependents` | `min(base, max_wage_cap)` |

**Aturan:**

1. Setiap komponen dibulatkan ke 2 desimal dengan `round2`.
2. Bila `max_wage_cap = 0`, tidak ada batas.
3. JKK/JKM memakai `base` penuh, bukan `capped` (perilaku lama; D-9).
4. Bila salah satu flag program `false`, seluruh komponen program itu = 0.
5. Bila `base <= 0`, semua komponen = 0 dan baris tetap disimpan/diperbarui.
6. Formula murni dipisahkan ke `internal/modules/bpjs/calculator.go` agar dapat diuji tanpa DB; handler hanya mengambil input dan menyimpan hasil.

### 4.5 Generate iuran

1. Validasi periode, work base aktif, konfigurasi berlaku, membership, dan lock payroll.
2. Ambil seluruh anggota `employee_period_members` untuk periode × work base.
3. Untuk setiap karyawan:
   - baca flag dan tanggungan dari baris yang ada (default `true/true/true`, 0);
   - hitung `base` dari `SalaryValues`;
   - hitung komponen dengan `calculator.Calculate`;
   - upsert baris `employee_bpjs` (termasuk bukan peserta dan base 0);
   - isi `last_generated_at = now`, `bpjs_base_type='gaji_pokok'`, audit user.
4. Seluruh proses dalam satu transaksi; error apa pun membatalkan semuanya.
5. Respons memuat `generated`, `non_peserta`, `zero_base`, `zero_base_names`, total perusahaan/karyawan/grand total, config yang dipakai, dan `payroll_generated` (jumlah `pay_records` berstatus `generated` untuk karyawan terdampak).
6. Bila `payroll_generated > 0`, pesan mengingatkan bahwa payroll perlu di-generate ulang agar memakai angka BPJS terbaru.
7. Generate **tidak** menulis `pay_records`.

### 4.6 Lock dan status

| Kondisi | Perilaku |
|---------|----------|
| `pay_records.status='locked'` untuk karyawan terdampak | Upsert keanggotaan dan generate **403** |
| `pay_records.status='generated'` | Generate tetap boleh; respons memberi peringatan `payroll_generated` |
| `pay_periods.status='active'`/`inactive` | Keduanya boleh dihitung; status bukan lock |
| Periode tidak ditemukan / work base nonaktif | `422` dengan pesan jelas |

### 4.7 Ekspor

1. `GET /api/v1/bpjs/iuran/export` memakai guard `bpjs_export` V.
2. Hanya baris dengan `bpjs_base_salary > 0` yang diekspor; kolom dan footer mengikuti implementasi lama.
3. Bila belum ada baris terhitung, `422` dengan instruksi Generate Iuran.
4. Nama file tetap `Iuran_BPJS_<periode>.xlsx`.
5. Laporan BPJS di modul Reports tetap milik M12; export-nya boleh memakai `bpjs_export` V setelah keputusan D-10.

### 4.8 Data historis

- Tidak ada penulisan ulang data historis otomatis.
- Baris `employee_bpjs` tanpa membership (1 baris di DB lokal), membership tanpa baris BPJS (3 baris), dan baris dasar upah 0 hanya **dilaporkan**.
- Baris bukan peserta dengan nominal lama dibersihkan hanya saat generate ulang yang disetujui, bukan oleh skrip otomatis.

---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Hak M8 | Hak modul lain |
|-------|---------|--------|----------------|
| `employee_bpjs` | BPJS | CRUD | Read-only lewat `bpjs.ReadService` |
| `bpjs_configs` | BPJS | CRUD | Read-only lewat `bpjs.ReadService` |
| `employees`, `employee_profiles`, `employee_period_members` | Employee (M3) | Read-only | Pemilik menulis |
| `employee_salaries`, `employee_salary_components`, `salary_components` | Employee/Payroll | Read-only lewat resolver | Pemilik menulis |
| `pay_periods`, `pay_records` | Payroll (M11) | Read-only | Pemilik menulis |
| `work_bases` | Org (M2) | Read-only | Pemilik menulis |
| `users` | Org (M2) | Read-only (FK audit) | Pemilik menulis |

**Aturan `dbpolicy`:**

- Tambah 2 rule: `employee_bpjs` dan `bpjs_configs` → `OwnerBPJS`, `ReadAll: true`.
- Tes memastikan:
  - BPJS boleh menulis kedua tabel.
  - Payroll/PPh/Reports/Employee/Org/Settings tidak boleh menulis tabel BPJS.
  - BPJS tidak boleh menulis tabel Employee/Payroll/Org (kecuali lewat service pemilik).
  - Modul lain boleh membaca tabel BPJS (`ReadAll`).

### 5.2 Struktur modul

```
internal/modules/bpjs/
├── module.go          # mount /api/v1/bpjs dan /api/v1/settings/bpjs-configs
├── handlers_membership.go
├── handlers_contributions.go
├── handlers_configs.go
├── calculator.go      # formula murni (rates, base, flags) → result
├── read_service.go    # kontrak baca untuk Payroll/PPh/Reports
└── *_test.go          # route, calculator, config selection, read service, integrasi
```

**Mount dan dependency:**

```go
// internal/modules/bpjs/module.go
type SalaryResolver func(db *gorm.DB, employeeID, periodID int64) map[string]float64

func Mount(r chi.Router, d *core.Deps, salary SalaryResolver)
```

Di `internal/router/router.go`:

```go
bpjs.Mount(r, d, payroll.SalaryValues)
```

**Alasan injeksi:** handler BPJS butuh `SalaryValues` milik Payroll, tetapi Payroll juga harus memakai `bpjs.ReadService`. Injeksi fungsi menghindari impor melingkar `bpjs ↔ payroll`.

**Pemindahan:**

- `payroll/bpjs.go` → handler BPJS; `/api/v1/bpjs` dilepas dari `payroll.Mount`.
- `settingsdata/bpjs.go` → handler config; route `/api/v1/settings/bpjs-configs*` dilepas dari `settingsdata.Mount`.
- `settings/payroll_configs.go` `getBpjs`/`updateBpjs` dan model `bpjsConfig` → **dihapus**.
- URL dan bentuk respons dipertahankan agar frontend lama tidak berubah.

### 5.3 Service kontrak baca

File baru `internal/modules/bpjs/read_service.go`:

```go
type Contribution struct {
    EmployeeID        int64
    Found             bool
    BaseSalary        float64
    TJMasaKerja       float64
    Tunjangan         float64
    EmployerJHT       float64
    EmployerJKK       float64
    EmployerJKM       float64
    EmployerKesehatan float64
    EmployerJP        float64
    EmployeeJHT       float64
    EmployeeKesehatan float64
    EmployeeJP        float64
    LastGeneratedAt   *time.Time
}

type Membership struct {
    EmployeeID      int64
    Found           bool
    HasTK           bool
    HasKS           bool
    HasPen          bool
    Dependents      int
    LastGeneratedAt *time.Time
}

type Config struct {
    ID                int64
    EffectiveDate     string
    JHTEmployer       float64
    JHTEmployee       float64
    JKK               float64
    JKM               float64
    JPEmployer        float64
    JPEmployee        float64
    KesehatanEmployer float64
    KesehatanEmployee float64
    MaxWageCap        float64
    Description       string
}

type ReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *ReadService
func (s *ReadService) ForPeriod(periodID int64, employeeIDs []int64) (map[int64]Contribution, error)
func (s *ReadService) ForPeriodWithFallback(periodID int64, employeeIDs []int64) (map[int64]Contribution, error)
func (s *ReadService) MembershipForPeriod(periodID int64, employeeIDs []int64) (map[int64]Membership, error)
func (s *ReadService) ConfigForDate(date string) (*Config, error)
```

**Aturan:**

- Semua method mengembalikan error DB; tidak ada error yang ditelan.
- `ForPeriod` hanya membaca baris periode yang diminta (perilaku Payroll).
- `ForPeriodWithFallback` membaca baris periode, lalu untuk karyawan yang belum ada memakai baris terbaru (perilaku PPh).
- `ConfigForDate` memakai aturan §4.3; tidak ada duplikasi payload di handler lain.
- Service tidak menulis.

**Pemakaian:**

| Konsumen | Method |
|----------|--------|
| `payroll/gaji.go:167,928` | `ForPeriod` |
| `pph/util.go:666-701` → `pph/roster.go:338` | `ForPeriodWithFallback` |
| `reports/handlers_rekap_gaji.go:25-61` | `ForPeriod` |
| `reports/handlers_bpjs.go:164-203` | `ConfigForDate` |
| Dashboard | Tidak berubah; membaca `pay_records` |

### 5.4 Pembacaan Employee/Org/Payroll oleh BPJS

| Kebutuhan | Sumber | Tindakan |
|-----------|--------|----------|
| Periode | `domain.GetPeriod` | Pakai helper domain |
| Anggota periode | `domain.PeriodMembers` | Pakai helper domain |
| Work base | Query `work_bases` read-only | Validasi `is_active` + `deleted_at` |
| Profil + nomor BPJS | Query `employee_profiles` read-only | Tetap; nomor milik Employee |
| Dasar upah | `SalaryResolver` (injeksi `payroll.SalaryValues`) | Tidak impor Payroll langsung |
| Lock payroll | Query `pay_records` read-only | Guard + peringatan |

---

## 6. RBAC M8

### 6.1 Katalog resource

Tambahan pada `internal/auth/catalog.go` (34 → **38** resource):

| Resource | Label UI | Modul | V | C | U | D |
|----------|----------|-------|---|---|---|---|
| `bpjs_membership` | Keanggotaan BPJS | bpjs | ✓ | — | ✓ | — |
| `bpjs_contributions` | Iuran BPJS | bpjs | ✓ | ✓ | — | — |
| `bpjs_configs` | Konfigurasi BPJS | bpjs | ✓ | ✓ | ✓ | ✓ |
| `bpjs_export` | Ekspor BPJS | bpjs | ✓ | — | — | — |

**Alasan:**

- `bpjs_membership` tanpa C/D: hanya ada satu endpoint upsert (`PUT`) dan tidak ada create/delete eksplisit; upsert dimodelkan sebagai U.
- `bpjs_contributions` tanpa U/D: hanya ada GET dan generate (C).
- `bpjs_configs` All: ada CRUD + activate/deactivate.
- `bpjs_export` V-only: mempertahankan paritas `export bpjs`; role tanpa export tetap tidak bisa ekspor.

**Tes katalog:** `TestResourceCatalogCount` berubah 34 → **38**; tambah `TestM8ResourceCatalog` yang mengunci 4 resource dan mask-nya.

### 6.2 Pemetaan permission lama

Tambahan `explicitScopes`/`multiScopes` di `internal/auth/scope.go`:

| Permission lama | Resource + scope |
|-----------------|------------------|
| `view employee bpjs` | `bpjs_membership` V |
| `edit employee bpjs` | `bpjs_membership` U |
| `view bpjs` | `bpjs_contributions` V **+** `bpjs_configs` V |
| `generate bpjs contributions` | `bpjs_contributions` C |
| `export bpjs` | `bpjs_export` V |
| `manage bpjs configs` | `bpjs_configs` All |
| **`manage bpjs membership`** | **retired** |
| `view/manage supervisor bpjs*` | Deferred; tidak masuk katalog M8 |

**Catatan `view bpjs` → dua resource:** mapping ini mempertahankan akses API lama ke daftar konfigurasi. Konsekuensinya user `hr_ast`/`manajemen` akan melihat menu Konfigurasi BPJS **read-only** setelah frontend memakai scope; ini sesuai aturan V/C/U/D (V tampil, tombol mutasi disabled).

**Retired:** tambahkan `manage bpjs membership` ke `retiredPermissions`; migrasi melaporkannya terpisah.

**Dampak role setelah migrasi:**

| Role | Efektif |
|------|---------|
| `superadmin` | 4 resource penuh |
| `hrmanager` | membership V+U; contributions V+C; configs All; export V |
| `hr_ast` | membership V; contributions V; configs V; export V |
| `hrbranch` | membership V |
| `hrb_ast` | membership V |
| `manajemen` | membership V; contributions V; configs V |
| `management` | — (grant manual bila perlu) |
| `adm_manager` | — |

### 6.3 Guard per route

Pasang `d.Auth.RequireAuth` + `auth.RequireManagementReadOnly` pada group `/api/v1/bpjs` dan `/api/v1/settings/bpjs-configs`. Tidak ada lagi `RequirePermission` di modul BPJS.

| Route | Guard |
|-------|-------|
| `GET /api/v1/bpjs/periods` | `RequireAnyResourceScope(bpjs_membership V, bpjs_contributions V)` |
| `GET /api/v1/bpjs/keanggotaan` | `RequireView("bpjs_membership")` |
| `PUT /api/v1/bpjs/keanggotaan/{employee}` | `RequireUpdate("bpjs_membership")` |
| `GET /api/v1/bpjs/iuran` | `RequireView("bpjs_contributions")` |
| `GET /api/v1/bpjs/iuran/export` | `RequireView("bpjs_export")` |
| `POST /api/v1/bpjs/generate-iuran` | `RequireCreate("bpjs_contributions")` |
| `GET /api/v1/settings/bpjs-configs` | `RequireView("bpjs_configs")` |
| `GET /api/v1/settings/bpjs-configs/{id}` | `RequireView("bpjs_configs")` |
| `POST /api/v1/settings/bpjs-configs` | `RequireCreate("bpjs_configs")` |
| `PUT/PATCH /api/v1/settings/bpjs-configs/{id}` | `RequireUpdate("bpjs_configs")` |
| `DELETE /api/v1/settings/bpjs-configs/{id}` | `RequireDelete("bpjs_configs")` |
| `POST /activate`, `/deactivate` | `RequireUpdate("bpjs_configs")` |
| `GET /api/v1/settings/bpjs-configs-active` | Dihapus (D-12); bila dipertahankan: `RequireView("bpjs_configs")` |
| `GET /api/v1/settings/payroll-configs/bpjs` | **Dihapus** |
| `POST /api/v1/settings/payroll-configs/bpjs` | **Dihapus** |
| Reports BPJS GET | Tetap `view payroll reports` sampai M12 |
| Reports BPJS export | `RequireView("bpjs_export")` bila D-10 disetujui; jika tidak, tetap `export bpjs` |

**Jumlah route BPJS final:** 14 (6 membership/iuran + 8 config), turun dari 19 registrasi karena 2 route legacy Settings dan 1 route `bpjs-configs-active` dihapus, serta 2 route Reports tetap milik M12.

**Middleware group:** `RequireManagementReadOnly` wajib; management GET 200, semua mutasi 403.

### 6.4 Migrasi scope

1. Tambah 4 resource ke `catalog.go`; update tes 34 → 38.
2. Tambah mapping eksplisit/multi + retired.
3. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
   - `unknown=0`;
   - `manage bpjs membership` muncul di laporan retired;
   - resource BPJS muncul sebagai baris baru.
4. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
5. Periksa `permission_scopes` (baseline 122 baris / 33 resource):
   - `hrmanager`: membership V+U, contributions V+C, configs All, export V.
   - `hr_ast`: membership V, contributions V, configs V, export V.
   - `hrbranch`/`hrb_ast`: membership V.
   - `manajemen`: membership V, contributions V, configs V.
   - `management`: tidak ada baris.
6. Uji login superadmin, HR, `hr_ast`, `hrbranch`, `manajemen`, `management`, V-only, no-V.

**Catatan:** migrasi M8 kumulatif di atas M7; tidak ada perubahan skema.

### 6.5 Perilaku UI

| Kondisi | Perilaku |
|---------|----------|
| `V = false` | Menu dan route BPJS tidak tampil; akses langsung diarahkan ke home |
| `V = true`, `C/U/D = false` | Halaman tampil; tombol Tambah/Edit/Hapus/Generate/Aktifkan/Nonaktifkan/Simpan **disabled** dengan tooltip |
| Management | GET 200; semua mutasi 403; tombol disabled |
| Superadmin | Semua resource sesuai katalog |
| `bpjs_export` V-only | Tombol ekspor aktif; tombol generate/mutasi mengikuti resource lain |
| `bpjs_configs` V-only | Halaman Konfigurasi tampil; seluruh tombol mutasi disabled |
| `bpjs_membership` V-only | Checkbox keanggotaan disabled dan tidak mengirim request |

---

## 7. Frontend dan Gap

### 7.1 Route dan resource

Ubah `web/src/router/index.js:220-222`:

| Route | `meta.resource` | `meta.scope` |
|-------|-----------------|--------------|
| `payroll.bpjs.keanggotaan` | `bpjs_membership` | `view` |
| `payroll.bpjs.iuran` | `bpjs_contributions` | `view` |
| `payroll.bpjs.konfigurasi` | `bpjs_configs` | `view` |

Hapus entri `ROUTE_PERMISSIONS` `payroll.bpjs.*` (`370-372`).

### 7.2 Menu

`web/src/Layouts/Admin/Sidebar.vue:112-114`:

| Item | Resource | Scope |
|------|----------|-------|
| Keanggotaan | `bpjs_membership` | `view` |
| Iuran BPJS | `bpjs_contributions` | `view` |
| Konfigurasi BPJS | `bpjs_configs` | `view` |

Perbaiki kartu `PayrollSettings.vue:203-207` agar menaut ke `/admin/payroll/bpjs/konfigurasi`.

### 7.3 Perbaikan halaman

| Halaman | Perbaikan |
|---------|-----------|
| Keanggotaan | `canEdit = auth.canUpdate('bpjs_membership')`; checkbox disabled bila tidak boleh; label “belum dikonfigurasi”; tambah input tanggungan KES 0–5; tampilkan status generated/stale |
| Iuran | `canGenerate = auth.canCreate('bpjs_contributions')`; `canExport = auth.canView('bpjs_export')`; `canManageConfig = auth.canView('bpjs_configs')`; tombol disabled V-only; tampilkan peringatan `payroll_generated`; tampilkan config yang dipakai |
| Konfigurasi | Ganti `isReadOnly` dengan `canCreate/canUpdate/canDelete('bpjs_configs')`; badge “berlaku” berdasarkan tanggal efektif, bukan hanya `is_active`; konfirmasi hapus config aktif; validasi deskripsi 255 |
| RolePermissionsTab | Tambah grup **BPJS** berisi 4 resource |

### 7.4 Pola tombol

- Tombol mutasi dirender **disabled** (bukan hilang) untuk V-only, dengan tooltip “Anda hanya memiliki akses lihat”.
- `Generate Iuran`, `Aktifkan`, `Nonaktifkan`, `Hapus` mengikuti scope masing-masing.
- Setelah generate/mutasi berhasil, muat ulang daftar dan ringkasan.
- Ekspor memeriksa `res.ok` sebelum menyimpan file.

### 7.5 Halaman Supervisor

Tidak diubah di M8. Dua halaman Supervisor BPJS tetap memanggil endpoint `/api/v1/supervisor/*bpjs*` yang belum ada; implementasinya menunggu fase Supervisor setelah G-CORE.

---

## 8. Dead Code / Dead Route M8

| ID | Item | Tindakan |
|----|------|----------|
| M8-D1 | `GET/POST /api/v1/settings/payroll-configs/bpjs` | Hapus route, handler `getBpjs`/`updateBpjs`, model `bpjsConfig` |
| M8-D2 | `GET /api/v1/settings/bpjs-configs-active` | Tidak ada pemanggil frontend; hapus setelah verifikasi klien eksternal |
| M8-D3 | Permission `manage bpjs membership` | Retire; hapus dari katalog migrasi |
| M8-D4 | `employee_bpjs` kolom nomor/status/tanggal/kelas/faskes/notes | Reserved; tidak diekspos/di-drop di M8 |
| M8-D5 | `bpjs_configs.scope_type/scope_id/end_date/version` | Reserved; tidak diekspos/di-drop di M8 |
| M8-D6 | `bpjsConfig` model Settings | Hapus bersama route legacy |
| M8-D7 | Duplikasi payload config di Payroll/Reports | Ganti dengan `ReadService.ConfigForDate` |
| M8-D8 | `payroll.bpjs.*` di `ROUTE_PERMISSIONS` | Hapus setelah route memakai `meta.resource` |
| M8-D9 | `PayrollSettings.vue` tautan Konfigurasi BPJS ke halaman salah | Perbaiki tautan |
| M8-D10 | Halaman/permission Supervisor BPJS | Deferred; jangan diubah |

**Aturan:** setiap penghapusan route/handler/komponen harus disertai grep seluruh repo, cek `scripts/api-paths.json`/`pages.json`, dan route test yang memastikan route mati tidak terdaftar. Bila ada klien eksternal yang belum teridentifikasi, route dipertahankan dengan catatan sunset.

---

## 9. Paket Kerja M8

### 9.1 Urutan dan dependency

```
M8-01 Inventaris baseline (selesai)
   ↓
M8-02 RBAC + table ownership
   ↓
M8-03 Ekstraksi modul bpjs + route guard
   ↓
M8-04 Service contract + migrasi pembaca
   ↓
M8-05 Keanggotaan + validasi + tanggungan
   ↓
M8-06 Konfigurasi temporal + validasi
   ↓
M8-07 Generate iuran + kalkulator + ekspor
   ↓
M8-08 Frontend
   ↓
M8-09 Integritas + dokumen + cleanup
   ↓
M8-10 Verifikasi + G-M8 checklist (digabung G-CORE)
```

### M8-01 — Inventaris baseline

- `docs/inventaris-m8-bpjs.md` (selesai).
- Tidak ada perubahan kode.

**Tes:** tidak ada; baseline route/DB dicatat.

### M8-02 — RBAC dan table ownership

- `internal/auth/catalog.go`: 4 resource.
- `internal/auth/scope.go`: mapping eksplisit/multi + retire `manage bpjs membership`.
- `internal/auth/rbac_v2_test.go`, `m8_scopes_test.go`, `m8_middleware_test.go`.
- `internal/platform/dbpolicy/policy.go`: 2 rule OwnerBPJS.
- `internal/platform/dbpolicy/policy_test.go`.
- `cmd/migrate-scopes` dry-run/apply (setelah review).

**Gate:** katalog 38; `unknown=0`; retired terpisah; 2 rule lolos tes tulis/baca.

### M8-03 — Ekstraksi modul BPJS dan route guard

- Buat `internal/modules/bpjs`; pindahkan handler membership/iuran dari `payroll/bpjs.go` dan config dari `settingsdata/bpjs.go`.
- `module.go`: mount `/api/v1/bpjs` dan `/api/v1/settings/bpjs-configs*`; `RequireManagementReadOnly`.
- `internal/router/router.go`: mount `bpjs.Mount(r, d, payroll.SalaryValues)`; hapus mount BPJS dari `payroll` dan `settingsdata`.
- Hapus route/handler/model legacy `settings/payroll_configs.go`.
- Route test: 14 route BPJS; 2 route legacy dan `bpjs-configs-active` hilang; route Reports tetap.
- Update `settingsdata/module_route_test.go` bila perlu.

**Gate:** `routedump` 14 route BPJS; V-only GET 200, mutasi 403; management mutasi 403; route legacy tidak terdaftar.

### M8-04 — Service contract dan migrasi pembaca

- `bpjs/read_service.go` + tes.
- `payroll/gaji.go` memakai `ForPeriod`; hapus `bpjsForPeriod`/`bpjsEmployee` dari `payroll/util.go`.
- `pph/util.go`/`roster.go` memakai `ForPeriodWithFallback`; hapus `bpjsSourcesFor`/`bpjsSource`.
- `reports/handlers_rekap_gaji.go` memakai `ForPeriod`; `reports/handlers_bpjs.go` memakai `ConfigForDate`.
- Tidak ada impor melingkar: `bpjs` tidak mengimpor `payroll`/`pph`/`reports`; resolver diinjeksi.
- Tes paritas: nilai Payroll/PPh/Reports sebelum vs sesudah untuk periode 10–11.

**Gate:** grep tidak menemukan query `employee_bpjs`/`bpjs_configs` di luar `internal/modules/bpjs` (kecuali skrip); angka paritas sama.

### M8-05 — Keanggotaan

- Validasi periode, work base aktif, membership, lock payroll.
- Materialisasi baris saat generate; default `true/true/true` tetap.
- Tanggungan KES 0–5; update flag/tanggungan mengosongkan nominal + `last_generated_at`.
- Ringkasan `configured`/`generated`/`stale` eksplisit.
- Tes: upsert create/update/restore, non-member 422, work base nonaktif 422, locked 403, flag change reset, dependents.

**Gate:** listing tidak ambigu; tidak ada baris peserta dengan nominal stale; lock dihormati.

### M8-06 — Konfigurasi

- `ConfigForDate` temporal; create/update tidak menonaktifkan config lain.
- Validasi duplikat `effective_date`, persentase, cap, deskripsi 255.
- Delete aktif ditolak; activate/deactivate hanya flag.
- Tes: pemilihan config untuk tanggal/periode lama, duplikat tanggal, delete aktif, beberapa config aktif, rollback.

**Gate:** generate periode lama tetap menemukan config yang berlaku; tidak ada dua config bertanggal sama; UI menampilkan config yang dipakai.

### M8-07 — Generate iuran dan ekspor

- `calculator.go` murni + tes (semua kombinasi flag, cap, tanggungan, pembulatan).
- Handler generate: validasi, transaksi, upsert semua anggota, respons lengkap + `payroll_generated`.
- Ekspor: guard `bpjs_export`; paritas kolom/footer/filename.
- Tes: bukan peserta → 0, base 0 → 0, config tidak ada → 422, lock → 403, payroll generated → warning, idempotensi, rollback saat error.

**Gate:** angka iuran sama dengan baseline untuk data uji; tidak ada duplikat; tidak ada baris setengah jadi saat error.

### M8-08 — Frontend

- Route `meta.resource`/`scope`; hapus entri `ROUTE_PERMISSIONS` BPJS.
- Sidebar resource/scope; RolePermissionsTab grup BPJS.
- Keanggotaan: checkbox + tanggungan + label belum dikonfigurasi.
- Iuran: tombol per scope; peringatan payroll generated; config yang dipakai.
- Konfigurasi: tombol per scope; badge temporal; konfirmasi hapus.
- Perbaiki tautan Settings.
- `npm run build`, `node --test src/utils/permissionScopes.test.js`.

**Gate:** 3 route Admin; tidak ada route mock; V-only melihat tombol disabled; management read-only.

### M8-09 — Integritas, cleanup, dokumen

- `scripts/2026-12-07-m8-bpjs-integrity.sql`: laporan read-only (duplikat, orphan, membership/BPJS mismatch, non-peserta dengan nominal, base 0, dependents, config ganda, config historis, lock).
- Hapus route/handler/model mati yang disetujui.
- Update `docs/inventaris-m8-bpjs.md` bila ada koreksi dan `docs/rencana-modul-m8-bpjs.md` §16.
- Update `scripts/api-paths.json`/`pages.json` bila ada.

**Gate:** skrip berjalan di `hris_go` tanpa error; temuan historis tercatat; tidak ada dead code dalam lingkup.

### M8-10 — Verifikasi dan gate

Jalankan:

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
HRIS_BPJS_IT=1 go test ./internal/modules/bpjs -v
go run ./cmd/routedump | grep -i bpjs
```

Verifikasi G-M8 (digabung ke G-CORE):

- Route matrix 100% (resource, V/C/U/D, dashboard).
- User V-only GET 200; semua mutasi 403.
- User tanpa V: semua endpoint BPJS 403.
- Management: GET 200; mutasi 403.
- Work base/periode/membership/lock lulus.
- Table guard: BPJS tidak menulis tabel modul lain; modul lain tidak menulis tabel BPJS.
- Tidak ada penurunan kontrak API yang dipakai frontend lama.
- Tidak ada dead route/handler/komponen/permission dalam lingkup.
- Smoke: keanggotaan → config → generate → iuran → ekspor → laporan.
- Paritas Payroll/PPh/Reports sebelum vs sesudah (angka).

---

## 10. Migrasi dan Skrip

### 10.1 Integritas

File baru `scripts/2026-12-07-m8-bpjs-integrity.sql` (read-only):

- Duplikat `employee_bpjs (employee_id, pay_period_id)` termasuk `pay_period_id IS NULL`.
- Baris BPJS tanpa karyawan/periode.
- Baris BPJS tanpa membership periode × work base.
- Membership periode 10–12 tanpa baris BPJS.
- Baris bukan peserta (`has_*` semua 0) dengan nominal > 0.
- Baris `bpjs_base_salary = 0` dengan `last_generated_at` tidak NULL.
- `kesehatan_dependents` di luar 0–5.
- `employee_bpjs` nomor BPJS terisi sementara `employee_profiles` kosong (atau sebaliknya).
- Config: lebih dari satu aktif, `effective_date` duplikat, tidak ada config aktif, config nonaktif tetapi dipakai baris generated.
- `pay_records` berstatus `locked` per periode.
- Baris `permission_scopes` BPJS.

Tidak ada `UPDATE`/`DELETE` otomatis. Bila diperlukan pembersihan, disediakan komentar dengan persetujuan eksplisit.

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
7. Smoke BPJS dan role.
8. Uji generate pada salinan/periode uji; bandingkan angka dengan baseline.

### 10.4 Rollback

- Kode: revert branch/commit M8.
- DB: migrasi scope hanya menambah baris; rollback dengan menghapus baris resource BPJS bila diperlukan (dengan backup).
- Tidak ada perubahan data iuran otomatis; data lama tetap.
- Perubahan semantik config tidak menulis ulang `employee_bpjs`.

---

## 11. Rencana Tes

### 11.1 Unit

- `calculator`: kombinasi flag TK/KES/PEN, cap 0/non-0, tanggungan 0–5, pembulatan, base 0.
- `ConfigForDate`: tanggal sebelum/sesudah config, beberapa config aktif, tidak ada config.
- Validasi config: persentase, cap, deskripsi 255, duplikat `effective_date`, delete aktif.
- Keanggotaan: default, all-false, dependents, reset nominal saat flag berubah.
- Mapping permission M8 + retired.

### 11.2 Matriks route × role

| Route | superadmin | hrmanager | hr_ast | manajemen | management | V-only | no-V |
|-------|-----------|-----------|--------|-----------|------------|--------|------|
| GET keanggotaan/iuran | 200 | 200 | 200 | 200 | 403 | 200 | 403 |
| PUT keanggotaan | 200 | 200 | 403 | 403 | 403 | 403 | 403 |
| POST generate | 200 | 200 | 403 | 403 | 403 | 403 | 403 |
| GET config | 200 | 200 | 200 | 200 | 403 | 200 | 403 |
| POST/PUT/DELETE config | 200 | 200 | 403 | 403 | 403 | 403 | 403 |
| GET export | 200 | 200 | 200 | 403 | 403 | 200 | 403 |

### 11.3 Integrasi (`HRIS_BPJS_IT=1`)

- Upsert keanggotaan create/update/restore.
- Generate: peserta, bukan peserta, base 0, multiple work base, locked payroll, payroll generated.
- Idempotensi: generate dua kali menghasilkan baris dan angka yang sama.
- ReadService parity dengan query langsung untuk periode 10–11.
- Config temporal: config 2024 + config 2026; generate periode 2024 memakai config 2024.

### 11.4 Frontend

- `vite build`.
- `permissionScopes.test.js`.
- Uji manual: V-only melihat tombol disabled; management read-only; menu muncul/hilang sesuai V.

### 11.5 Regresi

- Payroll `gaji` periode 10–11: `bpjs_tk`, `bpjs_ks`, `bpjs_pen` sama sebelum/sesudah.
- PPh: `bpjs_jkk_perusahaan`, `bpjs_jkm_perusahaan`, `bpjs_kes_perusahaan`, `bpjs_jht_karyawan`, `bpjs_jp_karyawan`, `bpjs_kes_karyawan` sama.
- Reports BPJS: total employer/employee/grand total sama.
- Smoke demo lama tetap 15/15.

---

## 12. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
|--------|--------|----------|
| Ekstraksi paket mengubah registrasi route | Frontend 404 | Pertahankan URL; route test 15; smoke semua halaman |
| ReadService mengubah angka Payroll/PPh | Gaji/pajak salah | Tes paritas periode 10–11; fallback PPh dipertahankan |
| Model config temporal mengubah config terpilih | Iuran periode lama berubah | Uji dengan dua config; bandingkan periode historis; backup |
| Materialisasi baris saat generate | Jumlah baris naik | Generate uji di salinan DB; transaksi; laporan sebelum/sesudah |
| Reset nominal saat flag berubah | Iuran hilang sampai generate ulang | UI menandai stale; pesan jelas; generate ulang |
| Lock payroll terlalu ketat | HR tidak bisa koreksi | Pesan jelas; unlock lewat Payroll/superadmin |
| Tanggungan 0–5 tidak sesuai aturan bisnis | Iuran KES salah | Konfirmasi batas di D-8; formula terpisah dan mudah diubah |
| Kolom mati dipertahankan | Kebingungan | Dokumentasi reserved; tidak diekspos UI |
| Reports masih membaca langsung | Duplikasi query | Migrasi `loadBpjs`/config payload; route Reports tetap M12 |
| Klien eksternal memakai route legacy | Integrasi putus | Grep + konfirmasi + sunset sebelum hapus |
| Supervisor BPJS tetap nonfungsional | Ekspektasi user | Dokumentasikan out of scope |

---

## 13. Definition of Done M8 (G-M8)

- `go build ./...`, `go vet ./...`, `go test ./...`, `gofmt` bersih.
- Katalog 38 resource; mapping 6 permission Core + 1 retired; tes lulus.
- 14 route BPJS punya guard V/C/U/D; `RequirePermission` dihapus dari modul BPJS.
- `RequireManagementReadOnly` aktif; management GET 200, mutasi 403.
- Semua endpoint BPJS memvalidasi periode, work base aktif, membership, dan lock sesuai §4.
- 2 tabel terdaftar `OwnerBPJS`; modul lain tidak menulis tabel BPJS.
- `bpjs.ReadService` dipakai Payroll/PPh/Reports; tidak ada query langsung baru.
- Config temporal: periode lama tetap menemukan config yang berlaku.
- Keanggotaan eksplisit: tidak ada default ambigu; stale nominal direset.
- Generate transaksional, idempoten, dan tidak menulis `pay_records`.
- Tidak ada dead route/handler/komponen/permission dalam lingkup; pengecualian punya tanggal sunset.
- Smoke alur dan role lulus.
- Paritas Payroll/PPh/Reports lulus.
- Dokumentasi §16 diperbarui.

**Gate M8 penuh digabung ke G-CORE** sesuai `docs/rencana_pengerjaan_upgrade_v2.md` §10A.7.

---

## 14. Keputusan yang Diminta

| # | Pertanyaan | Usulan |
|---|------------|--------|
| D-1 | Apakah resource RBAC dipecah 4 (`bpjs_membership`, `bpjs_contributions`, `bpjs_configs`, `bpjs_export`)? | **Ya**; sesuai pemisahan aksi dan pola M4–M7 |
| D-2 | Apakah `manage bpjs membership` di-retire? | **Ya**; tidak ada route |
| D-3 | Apakah handler dipindah ke `internal/modules/bpjs` dengan URL tetap dan `SalaryResolver` diinjeksi? | **Ya**; menghindari impor melingkar |
| D-4 | Apakah konfigurasi memakai model temporal (banyak config aktif, pilih `effective_date` terbaru ≤ periode)? | **Ya**; memperbaiki config historis |
| D-5 | Apakah generate mematerialisasi baris untuk semua anggota, termasuk bukan peserta dan base 0? | **Ya**; keanggotaan menjadi eksplisit |
| D-6 | Apakah perubahan flag/tanggungan mengosongkan nominal dan mewajibkan generate ulang? | **Ya**; mencegah angka stale |
| D-7 | Apakah membership/generate diblokir saat payroll `locked`, dan hanya memberi peringatan saat `generated`? | **Ya** |
| D-8 | Apakah `kesehatan_dependents` dibuka (0–5) dan dipakai pada iuran KES karyawan? | **Ya**; batas 5 dikonfirmasi bisnis |
| D-9 | Apakah JKK/JKM tetap memakai dasar upah penuh (tidak di-cap)? | **Ya**; mempertahankan angka lama |
| D-10 | Apakah Payroll/PPh/Reports dimigrasikan ke `bpjs.ReadService`, dan export laporan BPJS memakai `bpjs_export` V? | **Ya** |
| D-11 | Apakah kolom `employee_bpjs`/`bpjs_configs` yang mati dipertahankan sebagai reserved (tanpa drop)? | **Ya**; risiko skema rendah |
| D-12 | Apakah route legacy `/settings/payroll-configs/bpjs` dan `bpjs-configs-active` dihapus? | **Ya**, setelah verifikasi klien eksternal |
| D-13 | Apakah verifikasi G-M8 digabung ke G-CORE? | **Ya** |

---

## 15. Keputusan Final

User menyetujui D-1 sampai D-13 pada 7 Desember 2026 dan meminta eksekusi langsung.

| # | Keputusan | Status |
|---|-----------|--------|
| D-1 | 4 resource: `bpjs_membership`, `bpjs_contributions`, `bpjs_configs`, `bpjs_export` | Disetujui & dieksekusi |
| D-2 | `manage bpjs membership` di-retire | Disetujui & dieksekusi |
| D-3 | Handler pindah ke `internal/modules/bpjs`; URL tetap; `SalaryResolver` diinjeksi | Disetujui & dieksekusi |
| D-4 | Konfigurasi temporal; banyak config aktif; pilih `effective_date` terbaru | Disetujui & dieksekusi |
| D-5 | Generate mematerialisasi baris untuk semua anggota | Disetujui & dieksekusi |
| D-6 | Perubahan flag/tanggungan mengosongkan nominal dan wajib generate ulang | Disetujui & dieksekusi |
| D-7 | Membership/generate diblokir saat payroll locked; `generated` hanya peringatan | Disetujui & dieksekusi |
| D-8 | `kesehatan_dependents` dibuka 0–5 dan dipakai pada iuran KES | Disetujui & dieksekusi |
| D-9 | JKK/JKM memakai dasar upah penuh (tidak di-cap) | Disetujui & dieksekusi |
| D-10 | Payroll/PPh/Reports memakai `bpjs.ReadService`; export laporan memakai `bpjs_export` V | Disetujui & dieksekusi |
| D-11 | Kolom mati dipertahankan sebagai reserved | Disetujui & dieksekusi |
| D-12 | Hapus route legacy Settings dan `bpjs-configs-active` | Disetujui & dieksekusi |
| D-13 | Verifikasi G-M8 digabung ke G-CORE | Disetujui & dieksekusi |

---

## 16. Hasil Implementasi M8

**Status:** dieksekusi 7 Desember 2026 di branch `m8-bpjs`, di-commit `deb86de`, di-merge fast-forward ke `master`, dan di-push ke `origin/master`. Verifikasi gate penuh tetap digabung ke G-CORE.

### 16.1 RBAC dan route

- `internal/auth/catalog.go` — 4 resource baru: `bpjs_membership` (V+U), `bpjs_contributions` (V+C), `bpjs_configs` (All), `bpjs_export` (V). Katalog 34 → **38**.
- `internal/auth/scope.go` — mapping `view/edit employee bpjs`, `view bpjs` (dua resource), `export bpjs`; retire `manage bpjs membership`.
- `internal/auth/m8_scopes_test.go` — katalog, mapping, multi-resource, retired, sanitize.
- `internal/auth/rbac_v2_test.go` — jumlah katalog 38.
- `internal/modules/bpjs/module.go` — 14 route memakai V/C/U/D dan `RequireManagementReadOnly`.
- `internal/modules/bpjs/module_route_test.go` — mengunci 14 route; memastikan route legacy tidak terdaftar.
- `internal/modules/payroll/module.go`, `settingsdata/module.go`, `settings/module.go` — mount/route BPJS lama dihapus.
- `cmd/routedump` — **14 route BPJS** (6 membership/iuran + 8 config).

### 16.2 Kepemilikan tabel dan modul

- `internal/platform/dbpolicy/policy.go` — `employee_bpjs` dan `bpjs_configs` terdaftar `OwnerBPJS` + `ReadAll`.
- `internal/platform/dbpolicy/policy_test.go` — tes tulis/baca tabel BPJS dan larangan tulis ke Employee/Payroll/Org.
- Paket baru `internal/modules/bpjs`: `module.go`, `handlers_membership.go`, `handlers_contributions.go`, `handlers_configs.go`, `calculator.go`, `read_service.go`, `helpers.go`, `xlsx.go`.
- `payroll/bpjs.go`, `settingsdata/bpjs.go`, dan route/model `bpjsConfig` di `settings` dihapus.

### 16.3 Service contract

- `internal/modules/bpjs/read_service.go` — `ForPeriod`, `ForPeriodWithFallback`, `MembershipForPeriod`, `ConfigForDate`.
- `internal/modules/payroll/gaji.go` — `bpjsForPeriod` diganti `ReadService.ForPeriod`.
- `internal/modules/pph/roster.go` — `bpjsSourcesFor` diganti `ForPeriodWithFallback`.
- `internal/modules/reports/handlers_rekap_gaji.go` — `loadBpjs` memakai `ForPeriod`.
- `internal/modules/reports/handlers_bpjs.go` — payload config memakai `ConfigForDate`.
- `internal/modules/reports/module.go` — export laporan BPJS memakai `RequireView("bpjs_export")`; route view tetap `view payroll reports` sampai M12.
- `internal/router/router.go` — `bpjs.Mount(r, d, payroll.SalaryValues)`; resolver diinjeksi agar tidak ada impor melingkar.
- `internal/modules/bpjs/read_service_integration_test.go` — paritas service vs query langsung (`HRIS_BPJS_IT=1`).

### 16.4 Keanggotaan, konfigurasi, dan generate

- Keanggotaan: validasi work base aktif, Karyawan Periode, lock payroll; upsert; tanggungan KES 0–5; perubahan flag/tanggungan mengosongkan nominal dan `last_generated_at`.
- Konfigurasi: model temporal; `effective_date` unik di antara baris non-deleted; create/update tidak menonaktifkan config lain; config aktif tidak bisa dihapus; deskripsi maksimum 255.
- Generate: formula murni `calculator.go`; transaksi; upsert semua anggota; bukan peserta dan dasar upah 0 tetap disimpan; respons memuat `payroll_generated`; tidak menulis `pay_records`.
- Iuran: baris bukan peserta ditampilkan nol dan tidak dihitung ke total; ekspor mengecualikan bukan peserta.
- Tes: `calculator_test.go`, `configs_integration_test.go`, `generate_integration_test.go` (transaksi rollback), `read_service_integration_test.go`.

### 16.5 Frontend

- `router/index.js` — route BPJS memakai `meta.resource`/`meta.scope`; entri `ROUTE_PERMISSIONS` BPJS dihapus.
- `Layouts/Admin/Sidebar.vue` — tiga item BPJS memakai `resource`/`scope`.
- `RolePermissionsTab.vue` — grup **BPJS** berisi 4 resource.
- `Keanggotaan/Index.vue` — `canUpdate('bpjs_membership')`; kolom dan input tanggungan KES; tombol disabled saat V-only.
- `Iuran/Index.vue` — `canCreate('bpjs_contributions')`, `canView('bpjs_export')`, `canView('bpjs_configs')`; peringatan payroll sudah final; nama karyawan dasar upah 0.
- `Konfigurasi/Index.vue` — `canCreate/canUpdate/canDelete('bpjs_configs')`; config aktif tidak bisa dihapus; badge temporal.
- `Settings/Partials/PayrollSettings.vue` — tautan Konfigurasi BPJS diperbaiki ke `/admin/payroll/bpjs/konfigurasi`.

### 16.6 Verifikasi yang sudah dijalankan

- `go build ./...` — lulus.
- `go test ./...` — lulus (seluruh paket).
- `go vet ./...` — lulus.
- `gofmt` pada file yang diubah — bersih.
- `npx vite build` — lulus (`✓ built in 3.64s`).
- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- `go run ./cmd/routedump | grep -i bpjs` — 14 route BPJS + 2 route Reports.
- `HRIS_BPJS_IT=1 go test ./internal/modules/bpjs -run 'TestConfigCRUDRollback|TestGenerateIuranRollback|TestReadServiceParity'` — 3/3 lulus; generate dan config diuji di dalam transaksi yang di-rollback.
- `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` — `unknown=0`, `new_scope_rows=13`, `existing_rows=122`.
- `go run ./cmd/migrate-scopes -apply -preserve-existing` — selesai; `permission_scopes` 122 → **135 baris**, 33 → **37 resource**.
- Smoke demo — **15/15 lulus**.
- Smoke BPJS GET: periods, keanggotaan (205 anggota; 202 configured; 201 generated; 8 bukan peserta), iuran (193 computed), config list/show, export iuran, laporan BPJS, export laporan — semua **200**. Route legacy `payroll-configs/bpjs` dan `bpjs-configs-active` — **404**.
- Guard role:
  - `hrmanager`: GET semua 200; PUT/generate/config POST lolos guard (422 validasi).
  - `hr_ast`: GET semua 200 termasuk config; semua mutasi 403.
  - `hrbranch`: keanggotaan 200; iuran/config/export/mutasi 403.
  - `manajemen`: keanggotaan/iuran/config 200; export/mutasi 403.
  - `adm_manager`: semua 403.

### 16.7 Sisa pekerjaan / utang

- Commit `deb86de` sudah di-merge fast-forward ke `master` dan di-push ke `origin/master`.
- 8 baris `employee_bpjs` periode 11 berstatus bukan peserta tetapi masih menyimpan nominal lama; skrip integritas melaporkannya. Tidak dibersihkan otomatis.
- 1 baris `employee_bpjs` (employee 158, periode 11) tidak ada di Karyawan Periode; dilaporkan, tidak dihapus.
- 3 anggota periode 11 belum punya baris BPJS; akan dimaterialisasi saat generate ulang.
- Halaman Supervisor BPJS tetap memanggil endpoint yang belum ada (out of scope).
- Kolom `employee_bpjs`/`bpjs_configs` yang mati tetap reserved.
- Gate G-M8 penuh digabung ke G-CORE.

---

## 17. Operasional yang Dijalankan

| Langkah | Hasil |
|---------|-------|
| Commit & push | `deb86de` di branch `m8-bpjs`; merge fast-forward ke `master`; push ke `origin/master` |
| Backup DB | `C:/Users/TENGKU/AppData/Local/Temp/hris_go-m8-backup-20261207-094633.sql` (277 MB) |
| Skrip integritas | `scripts/2026-12-07-m8-bpjs-integrity.sql` berjalan; duplikat 0, orphan 0, 1 BPJS tanpa membership, 3 membership tanpa BPJS (periode 11), 8 bukan peserta dengan nominal lama, config aktif 1 |
| Migrasi scope | dry-run `unknown=0`, `new_scope_rows=13`; apply selesai; `permission_scopes` 135 baris / 37 resource |
| Build & restart server | `hris.exe` dibangun; server PID **1656**; `/api/health` **200** |
| Smoke demo | `node scripts/smoke.mjs` — **15/15 lulus** |
| Smoke BPJS GET | semua endpoint **200**; route legacy **404** |
| Guard role | `hrmanager`, `hr_ast`, `hrbranch`, `manajemen`, `adm_manager` sesuai matriks |
| Integrasi rollback | config CRUD, generate iuran, dan paritas ReadService lulus tanpa mengubah data |
