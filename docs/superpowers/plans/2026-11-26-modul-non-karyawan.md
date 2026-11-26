# Modul Non Karyawan (Freelance, Intern, Komisaris) + PPh 21 — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Modul mandiri `non_employee` untuk mendata freelance, intern, dan komisaris, mencatat penghasilan per masa, menghitung PPh 21 sesuai kategori, serta menyajikan rekap masa dan laporan tahunan — tanpa mengubah satu pun perilaku modul lain.

**Architecture:** Dua tabel baru (`non_employees`, `non_employee_incomes`) dimiliki paket `internal/modules/nonemployee`. Semua hitungan pajak terjadi di server lewat fungsi murni yang menerima pembaca tarif sebagai parameter (mudah diuji tanpa DB). Paket `nonemployee` hanya **membaca** `pay_periods`, `work_bases`, dan tabel konfigurasi PPh; paket `pph` mengimpor `nonemployee` satu arah untuk menarik totalnya ke Laporan Tahunan.

**Tech Stack:** Go 1 (chi, GORM), MySQL 8, Vue 3 `<script setup>`, Pinia `workBase`/`permission`, Vite 8, XLSX writer lokal (pola `pph/xlsx.go`).

**Spec:** `docs/superpowers/specs/2026-11-26-modul-non-karyawan-design.md`
**Status:** **selesai diimplementasikan (2026-11-26).** Skrip migrasi sudah dijalankan ke `hris_go`; backend + 3 halaman Vue + integrasi laporan sudah terpasang dan teruji.

## Catatan pelaksanaan

- Task 1 dijalankan apa adanya (`scripts/2026-11-26-non-employee.sql`).
- Task 8 memakai `excelize` (bukan salinan `pph/xlsx.go`) — lihat catatan
  implementasi di spec.
- Task 12 mengubah `pph/xlsx.go` menjadi penulis multi-sheet; sheet karyawan
  tidak berubah bentuk.
- Bukti uji: `go build ./...` lulus, `go test ./internal/modules/nonemployee/`
  hijau (29 tes), uji API end-to-end di port 8171 (bukan 8090), uji izin 403
  untuk role tanpa izin dan 200/403 sesuai izin `view`/`export`, tangkapan layar
  halaman di `shots-ne/` (light & dark, 1366×768).

## Global Constraints

- Nama tabel: `non_employees`, `non_employee_incomes`. Tidak ada tabel lain yang dibuat/diubah.
- Nama paket & folder: `internal/modules/nonemployee`.
- Prefix kode penerima: `NE-` + 4 digit (contoh `NE-0001`).
- Izin persis: `view non employees`, `manage non employees`, `manage non employee pph data`, `export non employee pph`.
- `category` ∈ {`freelance`,`intern`,`komisaris`}; `calc_method` ∈ {`bukan_pegawai`,`ter_bulanan`,`ter_harian`,`bebas`}.
- Pemetaan metode yang sah: freelance→`bukan_pegawai`; intern→`ter_bulanan`|`ter_harian`|`bebas`; komisaris→`ter_bulanan`.
- Route statis (`/periods`, `/options`, `/pph/...`) didaftarkan sebelum `/{id}`.
- Klien tidak pernah mengirim `pph_amount`, `dpp`, atau `tax_rate`; server selalu menghitung ulang.
- DTP **tidak** diwarisi dari `pph_configs.is_dtp`; hanya dari isian per baris.
- Nol tulis ke `employees`, `employee_period_members`, `employee_pph`, `pay_records`, `extra_employees`, `karyawan_titipan*`.
- Semua uang 2 desimal (`round2`); tarif tersimpan dalam persen (mis. `0.5000` = 0,5%).
- Copy UI berbahasa Indonesia, mengikuti nada halaman PPh 21 yang ada.
- Build wajib lulus setelah setiap task: `go build ./...`; frontend `cd web && npm run build`.

## Review Focus

- **Independensi**: `grep -rn "employee_pph\|pay_records\|employee_period_members" internal/modules/nonemployee` hanya boleh kosong; payroll/absensi tidak berubah perilaku meski modul dihapus.
- **Arah impor**: `nonemployee` tidak boleh mengimpor `pph`. Yang benar hanya `pph` → `nonemployee`.
- **Pajak**: bukan pegawai = 50% × Pasal 17 berlapis (bukan 50% × tarif tunggal); komisaris/intern = TER, bukan Pasal 17; non-NPWP ×1,2 hanya bila `non_npwp_penalty`.
- **Snapshot**: baris penghasilan menyimpan `npwp`, `has_npwp`, `ptkp_status`, `category`, `calc_method`, `pph_config_id` saat dihitung.
- **Idempotensi**: *Hitung Ulang* satu masa dua kali menghasilkan angka yang sama (tidak menumpuk).
- **Duplikat**: satu penerima hanya boleh punya satu baris per masa; percobaan kedua = 422, bukan 500.
- **Laporan**: total `stats` sama dengan jumlah baris; ekspor XLSX memuat total yang sama dengan layar.
- **Route order**: `/non-employees/pph/...` dan `/non-employees/options` tidak boleh tertangkap `/{id}`.
- **Izin**: tanpa `export non employee pph`, endpoint ekspor = 403; tanpa `manage non employee pph data`, simpan = 403.

---

### Task 1: Skema database & izin

**Files:**
- Create: `scripts/2026-11-26-non-employee.sql`

**Interfaces:**
- Produces: tabel `non_employees`, `non_employee_incomes`, 4 baris `permissions`, pemetaan `role_has_permissions` untuk role `superadmin`.

- [ ] **Step 1: Tulis skrip DDL**

```sql
-- Modul Non Karyawan (freelance, intern, komisaris).
-- Dijalankan manual ke hris_go dan database produksi (tidak ada migration runner).

CREATE TABLE IF NOT EXISTS non_employees (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  uuid CHAR(36) NOT NULL,
  code VARCHAR(30) NOT NULL,
  name VARCHAR(200) NOT NULL,
  category ENUM('freelance','intern','komisaris') NOT NULL,
  calc_method ENUM('bukan_pegawai','ter_bulanan','ter_harian','bebas') NOT NULL DEFAULT 'bukan_pegawai',
  nik VARCHAR(16) NULL,
  npwp VARCHAR(50) NULL,
  has_npwp TINYINT(1) NOT NULL DEFAULT 0,
  ptkp_status VARCHAR(10) NULL,
  gender CHAR(1) NULL,
  work_base_id BIGINT UNSIGNED NULL,
  position_title VARCHAR(150) NULL,
  contract_start DATE NULL,
  contract_end DATE NULL,
  bank_name VARCHAR(100) NULL,
  bank_account_number VARCHAR(100) NULL,
  bank_account_name VARCHAR(200) NULL,
  email VARCHAR(200) NULL,
  phone VARCHAR(50) NULL,
  address TEXT NULL,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  notes TEXT NULL,
  created_by BIGINT UNSIGNED NULL,
  updated_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  deleted_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_non_employees_uuid (uuid),
  UNIQUE KEY uq_non_employees_code (code),
  KEY idx_non_employees_work_base (work_base_id),
  KEY idx_non_employees_category (category),
  KEY idx_non_employees_nik (nik),
  KEY idx_non_employees_npwp (npwp),
  KEY idx_non_employees_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS non_employee_incomes (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  uuid CHAR(36) NOT NULL,
  non_employee_id BIGINT UNSIGNED NOT NULL,
  pay_period_id BIGINT UNSIGNED NOT NULL,
  work_base_id BIGINT UNSIGNED NULL,
  period_year SMALLINT NOT NULL,
  period_month TINYINT NOT NULL,
  category ENUM('freelance','intern','komisaris') NOT NULL,
  calc_method ENUM('bukan_pegawai','ter_bulanan','ter_harian','bebas') NOT NULL,
  pph_config_id BIGINT UNSIGNED NULL,
  npwp VARCHAR(50) NULL,
  has_npwp TINYINT(1) NOT NULL DEFAULT 0,
  ptkp_status VARCHAR(10) NULL,
  honorarium DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  tunjangan DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  lain_lain DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  gross_income DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  hari_kerja SMALLINT NOT NULL DEFAULT 0,
  dpp_percent DECIMAL(5,2) NOT NULL DEFAULT 0.00,
  dpp DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  ter_category VARCHAR(2) NULL,
  tax_rate DECIMAL(8,4) NOT NULL DEFAULT 0.0000,
  pph_amount DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  is_dtp TINYINT(1) NOT NULL DEFAULT 0,
  pph_deducted DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  net_income DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  payment_date DATE NULL,
  reference_no VARCHAR(100) NULL,
  notes TEXT NULL,
  created_by BIGINT UNSIGNED NULL,
  updated_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  deleted_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_non_employee_incomes_uuid (uuid),
  KEY idx_nei_masa (period_year, period_month, work_base_id),
  KEY idx_nei_period (pay_period_id, work_base_id),
  KEY idx_nei_employee (non_employee_id, period_year)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO permissions (name, guard_name, source, is_custom, created_at, updated_at)
SELECT v.name, 'web', 'custom', 0, NOW(), NOW()
FROM (
  SELECT 'view non employees' AS name
  UNION ALL SELECT 'manage non employees'
  UNION ALL SELECT 'manage non employee pph data'
  UNION ALL SELECT 'export non employee pph'
) v
WHERE NOT EXISTS (
  SELECT 1 FROM permissions p WHERE p.name = v.name AND p.guard_name = 'web'
);

INSERT INTO role_has_permissions (permission_id, role_id)
SELECT p.id, r.id
FROM permissions p
JOIN roles r ON r.name = 'superadmin'
WHERE p.name IN ('view non employees','manage non employees',
                 'manage non employee pph data','export non employee pph')
  AND NOT EXISTS (
    SELECT 1 FROM role_has_permissions rp
    WHERE rp.permission_id = p.id AND rp.role_id = r.id
  );
```

- [ ] **Step 2: Terapkan ke database lokal**

```powershell
$c = "C:\laragon\bin\mysql\mysql-8.4.9-winx64\bin\mysql.exe"
& $c -u root hris_go -e "source D:/hris-goserver/scripts/2026-11-26-non-employee.sql"
```

- [ ] **Step 3: Verifikasi**

```powershell
& $c -u root hris_go -e "SHOW TABLES LIKE 'non_employee%'; SELECT name FROM permissions WHERE name LIKE '%non employee%';"
```

Harapan: 2 tabel, 4 izin, dan `role_has_permissions` berisi 4 baris untuk `superadmin`.

---

### Task 2: Kerangka paket, route, dan util

**Files:**
- Create: `internal/modules/nonemployee/module.go`
- Create: `internal/modules/nonemployee/util.go`
- Modify: `internal/router/router.go` (satu baris `nonemployee.Mount(r, d)` setelah `pph.Mount`)

**Interfaces:**
- Consumes: `core.Deps`, `auth.RequireAuth`, `auth.RequirePermission`, `httpx` (`JSON`, `H`, `Err`, `Validation`, `OK`), `payroll.LoadPeriod`, `payroll.LoadWorkBase`.
- Produces: `func Mount(r chi.Router, d *core.Deps)`; util lokal `decodeBody`, `asFloat`, `asInt`, `asBool`, `asString`, `round2`, `uuid`, `pathID`, `queryInt64`, `nullIfEmpty`, `nullableID`, `categoryLabel`, `calcMethodLabel`, `defaultCalcMethod`, `validCalcMethods`.

- [ ] **Step 1: Tulis `module.go`**

```go
package nonemployee

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct{ deps *core.Deps }

func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}
	perm := auth.RequirePermission

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Route("/api/v1/non-employees", func(r chi.Router) {
			// Statis dulu, wildcard terakhir.
			r.With(perm("view non employees")).Get("/periods", h.periods)
			r.With(perm("view non employees")).Get("/options", h.options)

			r.With(perm("view non employees")).Get("/pph/recap", h.pphRecap)
			r.With(perm("view non employees")).Get("/pph/annual", h.pphAnnual)
			r.With(perm("manage non employee pph data")).Post("/pph/preview", h.pphPreview)
			r.With(perm("manage non employee pph data")).Post("/pph/incomes", h.incomeStore)
			r.With(perm("manage non employee pph data")).Put("/pph/incomes/{id}", h.incomeUpdate)
			r.With(perm("manage non employee pph data")).Delete("/pph/incomes/{id}", h.incomeDestroy)
			r.With(perm("manage non employee pph data")).Post("/pph/recalculate", h.pphRecalculate)
			r.With(perm("export non employee pph")).Get("/pph/recap/export", h.pphRecapExport)
			r.With(perm("export non employee pph")).Get("/pph/annual/export", h.pphAnnualExport)

			r.With(perm("view non employees")).Get("/", h.index)
			r.With(perm("manage non employees")).Post("/", h.store)
			r.With(perm("view non employees")).Get("/{id}", h.show)
			r.With(perm("manage non employees")).Put("/{id}", h.update)
			r.With(perm("manage non employees")).Delete("/{id}", h.destroy)
		})
	})
}
```

- [ ] **Step 2: Tulis `util.go`**

Salin pola `internal/modules/pph/util.go` (helper JSON `decodeBody` dengan `UseNumber`, `asFloat`, `asInt`, `asBool`, `asString`, `round2`, `uuid`, `pathID`, `queryInt64`, `nullIfEmpty`, `nullableID`) lalu tambahkan:

```go
var categoryLabels = map[string]string{
	"freelance":  "Freelance / Tenaga Ahli",
	"intern":     "Intern / Magang",
	"komisaris":  "Komisaris",
}

var calcMethodLabels = map[string]string{
	"bukan_pegawai": "Bukan Pegawai (50% × Pasal 17)",
	"ter_bulanan":   "TER Bulanan",
	"ter_harian":    "TER Harian",
	"bebas":         "Bebas Pajak",
}

func categoryLabel(c string) string   { if v, ok := categoryLabels[c]; ok { return v }; return c }
func calcMethodLabel(m string) string { if v, ok := calcMethodLabels[m]; ok { return v }; return m }

func defaultCalcMethod(category string) string {
	if category == "intern" || category == "komisaris" {
		return "ter_bulanan"
	}
	return "bukan_pegawai"
}

func validCalcMethods(category string) []string {
	switch category {
	case "freelance":
		return []string{"bukan_pegawai"}
	case "intern":
		return []string{"ter_bulanan", "ter_harian", "bebas"}
	case "komisaris":
		return []string{"ter_bulanan"}
	}
	return nil
}

func methodAllowed(category, method string) bool {
	for _, m := range validCalcMethods(category) {
		if m == method {
			return true
		}
	}
	return false
}
```

- [ ] **Step 3: Mount di router**

Tambahkan import `"hris/internal/modules/nonemployee"` dan panggilan `nonemployee.Mount(r, d)` tepat setelah `pph.Mount(r, d)`.

- [ ] **Step 4: Build**

```powershell
go build ./...
```

Harapan: lulus. Handler yang belum ada akan gagal kompilasi — untuk sementara tambahkan stub `func (h *handler) periods(w http.ResponseWriter, r *http.Request) { httpx.Err(w, http.StatusNotImplemented, "Belum diimplementasikan") }` dan sejenisnya untuk semua route, lalu ganti per task.

- [ ] **Step 5: Smoke test route**

```powershell
go build -o hris.exe ./cmd/hris
$env:APP_PORT="8171"; Start-Process .\hris.exe -ArgumentList "" -WindowStyle Hidden
$t = (Invoke-RestMethod -Method Post http://127.0.0.1:8171/api/login -ContentType 'application/json' -Body '{"email":"superadmin@uranop.com","password":"PassTersulit2026"}').token
Invoke-WebRequest http://127.0.0.1:8171/api/v1/non-employees -Headers @{Authorization="Bearer $t"} | Select-Object StatusCode
```

Harapan: 501 (stub) atau 200 `{data:[]}`, bukan 404/401.

---

### Task 3: Master non karyawan (CRUD)

**Files:**
- Create: `internal/modules/nonemployee/master.go`
- Create: `internal/modules/nonemployee/master_test.go`
- Modify: `internal/modules/nonemployee/module.go` (ganti stub `index`, `store`, `show`, `update`, `destroy`, `options`, `periods`)

**Interfaces:**
- Produces:
  - `type masterRow struct` (kolom tabel + `work_base_name` join)
  - `func (h *handler) index(w http.ResponseWriter, r *http.Request)`
  - `func (h *handler) store/update/destroy/show/options/periods(...)`
  - `func validateMaster(body map[string]any, current *masterRow) (*validation, map[string]any)`
  - `func nextCode(db *gorm.DB) string` → `NE-0001`
  - `func employeeMatchWarnings(db *gorm.DB, nik, npwp string) []string`

- [ ] **Step 1: Uji validasi lebih dulu** (`master_test.go`)

```go
func TestValidateMasterRejectsUnknownCategory(t *testing.T)
func TestValidateMasterRequiresNameAndCategory(t *testing.T)
func TestValidateMasterRejectsMethodNotAllowedForCategory(t *testing.T) // intern + bukan_pegawai = error
func TestValidateMasterNikLength(t *testing.T)                          // 15 digit = error
func TestValidateMasterDefaultsInternToTerBulanan(t *testing.T)
```

Jalankan: `go test ./internal/modules/nonemployee/ -run Master -v` → merah.

- [ ] **Step 2: Implementasi validasi**

Aturan:
- `name` wajib, ≤200.
- `category` wajib dan harus salah satu dari tiga.
- `calc_method` opsional; default `defaultCalcMethod(category)`; harus `methodAllowed`.
- `nik` opsional, tepat 16 digit bila diisi.
- `ptkp_status` opsional, harus salah satu `TK/0`,`TK/1`,`TK/2`,`TK/3`,`K/0`,`K/1`,`K/2`,`K/3`.
- `has_npwp` boolean; bila `true` maka `npwp` wajib.
- `work_base_id` opsional tetapi bila diisi harus ada di `work_bases` (baca via `payroll.LoadWorkBase`).
- `contract_end` tidak boleh sebelum `contract_start`.
- `email` bila diisi harus mengandung `@`.
- `code` tidak diterima dari klien (dibuat server).

- [ ] **Step 3: Implementasi CRUD**

- `index`: filter `search` (name/code/nik/npwp), `category`, `is_active` (`1`/`0`/kosong=semua), `work_base_id`; urut `name`; balas `{data:[...]}` dengan `category_label`, `calc_method_label`, `work_base_name`, dan `has_incomes` (bool, dari `EXISTS`).
- `store`: 201 `{message:"Non karyawan berhasil ditambahkan", data, warnings}`.
- `update`: 200 bentuk sama; `warnings` dari `employeeMatchWarnings`.
- `destroy`: tolak 422 bila ada `non_employee_incomes` aktif; bila tidak ada, soft delete (`deleted_at = NOW()`).
- `show`: detail + `incomes` 12 baris terakhir (tahun berjalan, urut masa turun).
- `options`: `{data:[{id, code, name, category, calc_method, ptkp_status, has_npwp, is_active}]}` urut nama, hanya `is_active=1` bila `?active=1`.
- `periods`: salin pola `pph/roster.go::periods` (id, name, period_year, period_month, start_date, end_date, is_split).

- [ ] **Step 4: Tes & build**

```powershell
go test ./internal/modules/nonemployee/ -v
go build ./...
```

- [ ] **Step 5: Uji endpoint**

```powershell
$h=@{Authorization="Bearer $t"; "Content-Type"="application/json"}
Invoke-RestMethod -Method Post http://127.0.0.1:8171/api/v1/non-employees -Headers $h -Body '{"name":"Budi Santoso","category":"komisaris","ptkp_status":"K/1","nik":"3210161011790101","has_npwp":false,"work_base_id":1}'
Invoke-RestMethod http://127.0.0.1:8171/api/v1/non-employees -Headers $h
```

Harapan: `code` = `NE-0001`, `calc_method` = `ter_bulanan`, daftar memuat baris itu.

---

### Task 4: Mesin pajak (fungsi murni + tes)

**Files:**
- Create: `internal/modules/nonemployee/tax.go`
- Create: `internal/modules/nonemployee/tax_test.go`

**Interfaces:**
- Produces:

```go
type taxConfig struct {
	ID                int64
	NonNpwpPenalty    bool
	NonNpwpMultiplier float64
	NikAsNpwp         bool
	CalculationMethod string // "ter" | "progressive"
}

type taxInput struct {
	Gross     float64
	Method    string // bukan_pegawai | ter_bulanan | ter_harian | bebas
	Ptkp      string
	HasNpwp   bool
	HariKerja int
	IsDTP     bool
}

type taxResult struct {
	Method      string
	DPPercent   float64
	DPP         float64
	TERCategory string
	TaxRate     float64
	PPh         float64
	Deducted    float64
}

// Pembaca tarif disuntikkan supaya fungsi bisa diuji tanpa DB.
type terLookup func(category string, gross float64) float64
type progressiveLookup func(pkp float64) float64

func computeTax(cfg *taxConfig, in taxInput, ter terLookup, progressive progressiveLookup) taxResult
func pasal17Fallback(pkp float64) float64
func terHarianRate(daily float64) float64
func terCategoryFor(ptkp string) string
```

- [ ] **Step 1: Tulis tes lebih dulu**

| Tes | Input | Harapan |
| --- | --- | --- |
| `TestBukanPegawaiTenJuta` | gross 10.000.000, `bukan_pegawai` | DPP 5.000.000, PPh 250.000 (5%) |
| `TestBukanPegawaiLapisan` | gross 200.000.000 | DPP 100.000.000, PPh 9.000.000 (3 jt + 6 jt) |
| `TestTerBulananPakaiKategoriPTKP` | gross 10.000.000, PTKP `K/1`, ter→5 | kategori B, PPh 500.000 |
| `TestTerBulananPtpkKosongKategoriA` | PTKP `` | kategori A |
| `TestTerHarianDiBawahBatas` | gross 3.000.000, 10 hari | harian 300.000 → 0 |
| `TestTerHarianKenaLapisan` | gross 10.000.000, 10 hari | harian 1.000.000 → 0,5% → PPh 50.000 |
| `TestNonNpwpDikalikan` | PPh 1.000.000, `NonNpwpPenalty` | 1.200.000 |
| `TestNonNpwpAbaikanBilaNikAsNpwp` | `NikAsNpwp` true | 1.000.000 |
| `TestBebasPajak` | method `bebas` | PPh 0, DPP = bruto |
| `TestDTPTidakDipotong` | `IsDTP` | PPh 900.000, Deducted 0 |
| `TestDPPNolTidakBagiNol` | gross 0 | TaxRate 0 |

- [ ] **Step 2: Implementasi**

Ikuti urutan di spec ("Perhitungan (urutan pasti)"). `pasal17Fallback`:

```go
func pasal17Fallback(pkp float64) float64 {
	if pkp <= 0 {
		return 0
	}
	brackets := []struct{ up, rate float64 }{
		{60_000_000, 5}, {250_000_000, 15}, {500_000_000, 25},
		{5_000_000_000, 30}, {math.Inf(1), 35},
	}
	tax, lower := 0.0, 0.0
	for _, b := range brackets {
		if pkp <= lower {
			break
		}
		slice := math.Min(pkp, b.up) - lower
		tax += slice * b.rate / 100
		lower = b.up
	}
	return round2(tax)
}
```

`terHarianRate`: ≤450.000 → 0; ≤2.500.000 → 0,5; sisanya 1.

- [ ] **Step 3: Jalankan tes**

```powershell
go test ./internal/modules/nonemployee/ -run 'Tax|Pegawai|Npwp|DTP|Ter' -v
```

Harapan: semua hijau tanpa butuh MySQL.

- [ ] **Step 4: Pembaca tarif berbasis DB** (`tax_db.go` di task ini juga)

```go
func loadTaxConfig(db *gorm.DB) *taxConfig
func dbTerLookup(db *gorm.DB, cfg *taxConfig) terLookup
func dbProgressiveLookup(db *gorm.DB, cfg *taxConfig) progressiveLookup
```

Query memakai `ter_rates`, `ptkp_rates`, `progressive_rates` (baca saja). Bila tidak ada konfigurasi aktif, `loadTaxConfig` mengembalikan `nil` dan pemanggil memakai `cfg = &taxConfig{NonNpwpMultiplier: 1.2}` + `pasal17Fallback`.

---

### Task 5: Penghasilan per masa (preview, simpan, ubah, hapus, hitung ulang)

**Files:**
- Create: `internal/modules/nonemployee/income.go`
- Modify: `internal/modules/nonemployee/module.go` (ganti stub `pphPreview`, `incomeStore`, `incomeUpdate`, `incomeDestroy`, `pphRecalculate`)

**Interfaces:**
- Consumes: `computeTax`, `loadTaxConfig`, `dbTerLookup`, `dbProgressiveLookup`, `payroll.LoadPeriod`.
- Produces:
  - `type incomeInput struct { NonEmployeeID int64; PeriodID int64; Honorarium, Tunjangan, LainLain float64; HariKerja int; IsDTP bool; PaymentDate, ReferenceNo, Notes string; CalcMethod string }`
  - `func (h *handler) computeIncome(in incomeInput, emp *masterRow) (map[string]any, *httpx.H, bool)` — mengembalikan nilai siap simpan atau payload error 422.
  - `func (h *handler) pphPreview(...)`, `incomeStore`, `incomeUpdate`, `incomeDestroy`, `pphRecalculate`.

- [ ] **Step 1: Aturan validasi**

| Kondisi | Respons |
| --- | --- |
| `non_employee_id` tidak ada / nonaktif | 422 `non_employee_id` |
| `pay_period_id` tidak ada (`payroll.LoadPeriod`) | 422 `period_id` |
| `honorarium + tunjangan + lain_lain ≤ 0` | 422 `gross_income` "Penghasilan bruto harus lebih dari 0." |
| `calc_method` tidak sah untuk kategori | 422 `calc_method` "Metode … tidak berlaku untuk kategori …" |
| `ter_harian` dan `hari_kerja ≤ 0` | 422 `hari_kerja` |
| `ter_*` dan konfigurasi PPh tidak ada | 422 "Konfigurasi PPh belum ada…" |
| Baris untuk (penerima, masa) sudah ada saat POST | 422 `non_employee_id` "Penghasilan masa ini sudah dicatat; ubah baris yang ada." |
| Semua nilai negatif | 422 per field |

- [ ] **Step 2: Preview**

`POST /pph/preview` — tidak menulis apa pun; balas:

```json
{"data": {"gross_income": 10000000, "dpp_percent": 50, "dpp": 5000000,
          "ter_category": null, "tax_rate": 5, "pph_amount": 250000,
          "is_dtp": false, "pph_deducted": 250000, "net_income": 9750000,
          "calc_method": "bukan_pegawai", "category_label": "Freelance / Tenaga Ahli"},
 "config": {"id": 1, "version": 1}}
```

- [ ] **Step 3: Simpan / ubah**

`POST /pph/incomes` dan `PUT /pph/incomes/{id}`: hitung ulang penuh di server, simpan snapshot (`npwp`, `has_npwp`, `ptkp_status`, `category`, `calc_method`, `pph_config_id`, `period_year`, `period_month`, `work_base_id`). Balas 201/200 `{message, data}` dengan seluruh kolom hasil hitung.

- [ ] **Step 4: Hapus & hitung ulang**

- `DELETE /pph/incomes/{id}` → soft delete, `{message}`.
- `POST /pph/recalculate` body `{period_id, work_base_id}` → hitung ulang semua baris pada masa itu, balas `{updated, errors:[], message}`. Tidak membuat baris baru, tidak menghapus baris.

- [ ] **Step 5: Uji**

```powershell
Invoke-RestMethod -Method Post http://127.0.0.1:8171/api/v1/non-employees/pph/preview -Headers $h -Body '{"non_employee_id":1,"period_id":12,"honorarium":15000000}'
Invoke-RestMethod -Method Post http://127.0.0.1:8171/api/v1/non-employees/pph/incomes -Headers $h -Body '{"non_employee_id":1,"period_id":12,"honorarium":15000000,"reference_no":"KW/12/07"}'
```

Harapan: komisaris K/1 15 juta → kategori B, PPh sesuai tabel TER (bukan 750.000 hasil 50%), `pph_deducted` = `pph_amount` (DTP mati), lalu POST kedua = 422.

---

### Task 6: Rekap PPh per masa

**Files:**
- Create: `internal/modules/nonemployee/recap.go`
- Modify: `internal/modules/nonemployee/module.go` (stub `pphRecap`)

**Interfaces:**
- Produces: `type recapFilters struct { PeriodID, WorkBaseID int64; Category, Search string }`, `func (h *handler) recapData(f recapFilters) (httpx.H, bool)`, `func (h *handler) pphRecap(...)`.

- [ ] **Step 1: Endpoint**

`GET /pph/recap?period_id=&work_base_id=&category=&search=`
- Wajib `period_id` dan `work_base_id` (422 bila kosong, sama seperti `pph/roster`).
- Daftar = **semua** non karyawan aktif di work base itu **plus** yang punya baris di masa tersebut (yang belum dicatat tetap tampil dengan `has_record:false`, `pph_amount:0`), meniru perilaku roster PPh karyawan.
- `rows`, `by_category`, `stats`, `config`, `filters` persis seperti contoh di spec.
- `category_label`, `calc_method_label` pada tiap baris.

- [ ] **Step 2: Uji**

```powershell
Invoke-RestMethod "http://127.0.0.1:8171/api/v1/non-employees/pph/recap?period_id=12&work_base_id=1" -Headers $h
```

Harapan: penerima tanpa penghasilan tetap muncul; `stats.total_pph` = jumlah `pph_amount`; filter kategori menyaring baris **dan** `stats`.

---

### Task 7: Laporan tahunan + fungsi tarik untuk modul PPh

**Files:**
- Create: `internal/modules/nonemployee/annual.go`
- Modify: `internal/modules/nonemployee/module.go` (stub `pphAnnual`)

**Interfaces:**
- Produces:
```go
type ReportRow struct {
	NonEmployeeID int64
	Code, Name, Nik, Npwp, Ptkp, Category string
	HasNpwp   bool
	Month     int
	Gross     float64
	PPh       float64
	Deducted  float64
	IsDTP     bool
}

// Dipakai modul pph (impor satu arah, baca saja).
func ReportRows(db *gorm.DB, workBaseID int64, year int) []ReportRow
func ReportTotals(rows []ReportRow) (count int, gross, pph, deducted float64)
```

- [ ] **Step 1: `ReportRows`**

Query `non_employee_incomes` + `non_employees` (`deleted_at IS NULL`), filter `work_base_id`, `period_year`, urut nama & bulan. Tidak menyentuh tabel lain.

- [ ] **Step 2: Endpoint tahunan**

`GET /pph/annual?year=&work_base_id=&search=&non_employee_id=` meniru bentuk `pph/annual.go`:
- `rows[]`: `non_employee_id, code, name, nik, npwp, has_npwp, ptkp_status, category, category_label, monthly_pph{"1".."12":{has_data, report, pph_amount, gross_income, is_dtp}}, total_pph_report, total_bruto, total_dipotong`.
- `stats`: `total_penerima, total_bruto, total_pph, total_dipotong, total_dtp`.
- `by_category`, `monthNames`, `availableYears` (dari `SELECT DISTINCT period_year` di tabel sendiri), `filters`, `detail` bila `non_employee_id` diisi.

- [ ] **Step 3: Uji**

```powershell
Invoke-RestMethod "http://127.0.0.1:8171/api/v1/non-employees/pph/annual?year=2026&work_base_id=1" -Headers $h
```

Harapan: 12 kunci bulan, total = jumlah baris rekap 12 bulan, `availableYears` memuat 2026.

---

### Task 8: Ekspor XLSX

**Files:**
- Create: `internal/modules/nonemployee/xlsx.go` (salin `internal/modules/pph/xlsx.go`)
- Create: `internal/modules/nonemployee/export.go`
- Modify: `internal/modules/nonemployee/module.go` (stub `pphRecapExport`, `pphAnnualExport`)

**Interfaces:**
- Produces: `func (h *handler) pphRecapExport(w, r)`, `func (h *handler) pphAnnualExport(w, r)`, `writeXLSX(w, filename, sheetName string, rows [][]xlsxCell)`.

- [ ] **Step 1: Rekap masa**

Nama file `Rekap_PPh_Non_Karyawan_<nama-masa>.xlsx`. Kolom:
`No, Kode, Nama, Kategori, NIK, NPWP, PTKP, Metode, Bruto, DPP, Tarif (%), PPh, DTP, Dipotong, Netto, Tgl Bayar, No. Referensi`
+ baris `TOTAL` (jumlah Bruto/DPP/PPh/Dipotong/Netto) + blok kecil per kategori di bawahnya.

- [ ] **Step 2: Tahunan**

Nama file `Laporan_PPh_Non_Karyawan_<tahun>.xlsx`. Judul, tahun, header `Nama, NIP, Kategori, PTKP, Jan..Des, Total`, total per bulan di baris `TOTAL`, lalu subtotal per kategori.

- [ ] **Step 3: Uji**

```powershell
Invoke-WebRequest "http://127.0.0.1:8171/api/v1/non-employees/pph/recap/export?period_id=12&work_base_id=1" -Headers $h -OutFile recap.xlsx
```

Harapan: file terbuka di Excel, total baris = `stats.total_pph` di layar.

---

### Task 9: Frontend — halaman Data Non Karyawan + menu

**Files:**
- Create: `web/src/Pages/Admin/NonEmployee/Data/Index.vue`
- Modify: `web/src/router/index.js` (import, route, `permissionMap`)
- Modify: `web/src/Layouts/Admin/Sidebar.vue` (grup menu baru)

**Interfaces:**
- Consumes: `useApi`, `useNotification`, `usePermissionStore`, `useWorkBaseStore`, komponen `PageTabs`, `BaseCard`, `BaseButton`, `BaseModal`, `SelectInput`, `Badge`.
- Produces: route `non-employee.data` → `/admin/non-employee`.

- [ ] **Step 1: Route & menu**

```js
{ path: 'non-employee', name: 'non-employee.data', component: NonEmployeeDataIndex, meta: { title: 'Data Non Karyawan' } },
{ path: 'non-employee/pph', name: 'non-employee.pph', component: NonEmployeePphIndex, meta: { title: 'PPh Non Karyawan' } },
{ path: 'non-employee/laporan', name: 'non-employee.laporan', component: NonEmployeeLaporanIndex, meta: { title: 'Laporan PPh Non Karyawan' } },
```

`permissionMap`: tiga route di atas → `{ permission: 'view non employees' }`.

Sidebar, grup baru setelah **PPh 21**:

```js
{
  title: 'Non Karyawan',
  icon: 'bx bx-user-voice',
  children: [
    { title: 'Data Non Karyawan', icon: 'bx bx-id-card', route: '/admin/non-employee', permission: 'view non employees' },
    { title: 'PPh Non Karyawan', icon: 'bx bx-receipt', route: '/admin/non-employee/pph', permission: 'view non employees' },
    { title: 'Laporan PPh Non Karyawan', icon: 'bx bx-bar-chart-alt-2', route: '/admin/non-employee/laporan', permission: 'view non employees' },
  ],
},
```

- [ ] **Step 2: Halaman**

- Tab work base (`workBase.activeItems`), tombol **Tambah Non Karyawan** (izin `manage non employees`).
- Filter: pencarian, kategori, status aktif.
- Tabel: Kode, Nama, Kategori, NIK, NPWP, PTKP, Metode, Buku, Status, aksi (Ubah/Hapus).
- Modal form: semua field master; `calc_method` berupa select yang opsinya mengikuti kategori (`freelance`→1 opsi, `intern`→3, `komisaris`→1); menampilkan `warnings` dari server sebagai banner kuning.
- Hapus: konfirmasi; tampilkan pesan 422 apa adanya.

- [ ] **Step 3: Build**

```powershell
cd web; npm run build; cd ..
```

Harapan: build sukses, menu muncul untuk user dengan izin, halaman bisa CRUD.

---

### Task 10: Frontend — halaman PPh Non Karyawan (rekap + form)

**Files:**
- Create: `web/src/Pages/Admin/NonEmployee/Pph/Index.vue`

**Interfaces:**
- Consumes: `GET /non-employees/pph/recap`, `POST /pph/preview`, `POST/PUT/DELETE /pph/incomes`, `POST /pph/recalculate`, `GET /non-employees/options`, `GET /non-employees/periods`.

- [ ] **Step 1: Halaman**

- Tab work base + dropdown masa (`periods`), pencarian, filter kategori.
- Kartu ringkasan: Penerima, Total Bruto, Total PPh, DTP, Dipotong.
- Tabel: Nama, Kode, Kategori, PTKP, Bruto, DPP, Tarif, PPh, DTP, Dipotong, Netto, aksi. Baris tanpa catatan: badge **Belum dicatat** + tombol **Catat**.
- Modal catat/ubah: komponen (Honorarium, Tunjangan, Lain-lain), `hari_kerja` (hanya tampil untuk `ter_harian`), `is_dtp`, tanggal bayar, no. referensi, catatan; tombol **Hitung** memanggil `/pph/preview` dan menampilkan hasil (DPP, tarif, PPh, netto) sebelum **Simpan**.
- Tombol **Hitung Ulang Masa** (izin `manage non employee pph data`).
- Tombol **Ekspor** hanya bila `permission.can('export non employee pph')`, mengunduh XLSX lewat blob (`useFileBlob`).

- [ ] **Step 2: Uji manual**

Login sebagai superadmin → buka `/admin/non-employee/pph` → catat penghasilan komisaris 15 juta → angka di layar sama dengan hasil `preview`; ubah bruto → angka berubah; hapus → baris hilang dari rekap.

---

### Task 11: Frontend — halaman Laporan PPh Non Karyawan

**Files:**
- Create: `web/src/Pages/Admin/NonEmployee/Laporan/Index.vue`

**Interfaces:**
- Consumes: `GET /non-employees/pph/annual`, `GET /non-employees/pph/annual/export`.

- [ ] **Step 1: Halaman**

- Filter tahun (dari `availableYears`), tab work base, pencarian.
- Matriks 12 bulan (Jan–Des) per penerima + kolom Total Bruto, Total PPh, Total Dipotong; klik baris membuka detail bulanan.
- Subtotal per kategori di bawah tabel, plus kartu ringkasan.
- Tombol **Ekspor** (izin `export non employee pph`).
- Catatan kecil di halaman: "Bentuk laporan masih menunggu contoh dari HR" supaya jelas ini belum final.

- [ ] **Step 2: Uji manual**

Data uji 2 kategori × 2 masa → matriks terisi di bulan yang benar, total = rekap masa, ekspor cocok dengan layar.

---

### Task 12: Integrasi read-only ke Laporan Tahunan PPh 21

**Files:**
- Modify: `internal/modules/pph/annual.go` (tambah blok `non_employee` + parameter `include_non_employee`)
- Modify: `internal/modules/pph/module.go` (tidak perlu route baru)
- Modify: `web/src/Pages/Admin/Pph/LaporanTahunan/Index.vue` (satu blok tabel tambahan)

**Interfaces:**
- Consumes: `nonemployee.ReportRows`, `nonemployee.ReportTotals`.
- Produces: kunci `non_employee` pada respons `GET /api/v1/pph/annual`; sheet kedua pada `GET /api/v1/pph/annual/export`.

- [ ] **Step 1: Backend**

Di `annualIndex`, setelah blok karyawan: bila query `include_non_employee` ≠ `0`, panggil `nonemployee.ReportRows(db, workBaseID, year)` lalu tempel:

```json
"non_employee": {"source":"modul non karyawan",
  "stats":{"count":4,"total_bruto":62000000,"total_pph":3100000,"total_dipotong":3100000},
  "rows":[{"non_employee_id":3,"code":"NE-0003","name":"Budi Santoso","category":"komisaris",
           "gross_income":15000000,"pph_amount":900000,"pph_deducted":900000}]}
```

Tanpa baris: `{"stats":{...nol}, "rows":[]}`. `stats`/`rows` karyawan tidak berubah.

- [ ] **Step 2: Ekspor**

`annualExport`: bila ada baris non karyawan, tambahkan sheet `PPh Non Karyawan` (Nama, Kode, Kategori, Bruto, PPh, Dipotong, Total) memakai `writeXLSX` yang sudah ada (panggil dua kali: sheet karyawan seperti sekarang, lalu tulis file kedua? **Jangan** — `writeXLSX` menulis satu sheet per respons). Solusi: tambahkan helper lokal `writeXLSXMulti(w, filename string, sheets []xlsxSheet)` di `pph/xlsx.go`, lalu pakai untuk dua sheet. Tes: file hasil punya 2 sheet.

- [ ] **Step 3: Frontend**

Di `LaporanTahunan/Index.vue`, blok **Non Karyawan (dari modul Non Karyawan)** di bawah tabel karyawan: kartu total + tabel ringkas + tautan ke `/admin/non-employee/laporan`. Blok disembunyikan bila `rows` kosong.

- [ ] **Step 4: Uji**

```powershell
Invoke-RestMethod "http://127.0.0.1:8171/api/v1/pph/annual?year=2026&work_base_id=1" -Headers $h | Select-Object -ExpandProperty non_employee
Invoke-RestMethod "http://127.0.0.1:8171/api/v1/pph/annual?year=2026&work_base_id=1&include_non_employee=0" -Headers $h | Select-Object -ExpandProperty non_employee
```

Harapan: kunci ada; dengan `0` → `stats` nol & `rows` kosong; angka `stats` karyawan identik sebelum/sesudah perubahan.

---

### Task 13: Verifikasi menyeluruh & dokumentasi

**Files:**
- Modify: `docs/status-board.md` (baris modul baru)
- Modify: `docs/superpowers/specs/2026-11-26-modul-non-karyawan-design.md` (status → "disetujui dan diimplementasikan")

- [ ] **Step 1: Pemeriksaan independensi**

```powershell
Select-String -Path internal\modules\nonemployee\*.go -Pattern "employee_pph|pay_records|employee_period_members|INSERT INTO employees|UPDATE employees"
Select-String -Path internal\modules\nonemployee\*.go -Pattern '"hris/internal/modules/pph"'
```

Harapan: dua-duanya kosong.

- [ ] **Step 2: Build & tes**

```powershell
go build ./... ; go vet ./internal/modules/nonemployee/ ; go test ./internal/modules/nonemployee/ -v
cd web; npm run build; cd ..
go build -o hris.exe ./cmd/hris
```

- [ ] **Step 3: Uji end-to-end**

Skenario minimum, satu work base, satu masa:

1. Buat 3 penerima (freelance, intern harian, komisaris K/1).
2. Catat penghasilan: freelance 10 jt, intern 10 jt/10 hari, komisaris 15 jt.
3. Cocokkan angka dengan hitungan manual:
   - freelance → DPP 5 jt, PPh 250.000
   - intern harian → 1 jt/hari → 0,5% → PPh 50.000
   - komisaris K/1 → kategori B → TER sesuai tabel
4. Tandai satu baris DTP → `pph_deducted` 0, `pph_amount` tetap.
5. Ekspor rekap & tahunan, cocokkan total.
6. Buka Laporan Tahunan PPh karyawan: blok non karyawan muncul, angka karyawan tidak berubah.
7. Hapus modul tidak mempengaruhi payroll: generate payroll masa yang sama, bandingkan `pay_records` sebelum/sesudah (harus identik).

- [ ] **Step 4: Uji izin**

Buat admin uji tanpa keempat izin baru (atau pakai role `hr_ast`): menu tidak muncul, endpoint 403. Beri `view non employees` saja: halaman terbaca, tombol simpan/hapus/ekspor tidak muncul dan endpoint tulis 403.

- [ ] **Step 5: Catat status**

Tambahkan baris modul di `docs/status-board.md` dan ubah status spec menjadi "disetujui dan diimplementasikan (2026-11-26)" setelah semua tes hijau.

---

## Urutan, ketergantungan, dan perkiraan

```
1 (skema) → 2 (kerangka) → 3 (master) → 4 (pajak) → 5 (penghasilan)
                                  ↓                        ↓
                              6 (rekap) ←-----------------┘
                                  ↓
                              7 (tahunan) → 8 (ekspor) → 12 (integrasi pph)
                                  ↓
                    9 (frontend data) → 10 (frontend pph) → 11 (frontend laporan)
                                                             ↓
                                                        13 (verifikasi)
```

Perkiraan: backend (task 2–8) ±2 hari, frontend (9–11) ±1,5 hari, integrasi + verifikasi (12–13) ±0,5 hari → **±3–4 hari kerja** untuk satu orang, dengan tes pajak sebagai penentu utama.

## Risiko implementasi

| Risiko | Mitigasi |
| --- | --- |
| Tarif TER tabel konfigurasi berubah di tengah tahun | Baris menyimpan `pph_config_id` + `tax_rate`; *Hitung Ulang* eksplisit, bukan otomatis |
| HR mengira modul ini penggajian | Judul halaman & catatan: "pencatatan penghasilan & PPh, bukan slip gaji" |
| Kode objek pajak komisaris salah | Fase 1 hanya label ekspor; verifikasi PER-11/PJ/2025 sebelum dipakai e-Bupot |
| Duplikat baris karena double-click | Cek (penerima, masa) di server + tombol nonaktif saat menyimpan |
| `pph_configs.is_dtp = 1` membuat PPh terlihat nol | DTP hanya per baris; diuji di Task 4 & 13 |
| Laporan HR berubah format | Data & API sudah memisahkan penyajian; perubahan hanya di Vue/ekspor |
