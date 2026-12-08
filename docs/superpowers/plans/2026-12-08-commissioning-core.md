# Commissioning Core Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambahkan fitur commissioning/serah terima Core — checklist per menu/halaman/proses, pemeriksaan Dev dan HR terpisah, temuan, tanda tangan, dan export Excel/PDF.

**Architecture:** Modul baru `internal/modules/commissioning` menulis delapan tabel `commissioning_*` di database yang sama. Template checklist berversi di-seed dari JSON; setiap sesi menyalin template menjadi snapshot. Frontend menambahkan menu Commissioning dengan halaman daftar dan detail, memakai RBAC, `useApi`, dan komponen Admin yang sudah ada.

**Tech Stack:** Go 1.27, chi, GORM, MySQL, `excelize/v2`, `go-pdf/fpdf`, Vue 3 + Pinia + Vue Router, Tailwind.

**Spec:** `docs/superpowers/specs/2026-12-08-commissioning-core-design.md`

## Global Constraints

- Satu database, satu pool. Tidak ada DSN/pool kedua.
- Tabel baru bersifat aditif; tidak ada foreign key ke tabel Core; tidak ada AutoMigrate.
- Migrasi: `scripts/2026-12-08-commissioning.sql`, idempotent.
- API prefix `/api/v1/commissioning`; response `{data:...}`, pagination `{data, links, meta}`.
- RBAC: `commissioning`, `commissioning_dev`, `commissioning_hr`; mutasi memakai `RequireManagementReadOnly`.
- Party binding: `dev` hanya `commissioning_dev` U; `hr` hanya `commissioning_hr` U; superadmin boleh keduanya.
- Tanda tangan disimpan sebagai BLOB di DB, dinormalisasi ke PNG, maksimal 2 MB; tidak lewat `/storage/*`.
- Status item: `pending`, `pass`, `fail`, `na`; `na` wajib catatan.
- Gate tanda tangan: semua item `pass`/`na`, tidak ada P0/P1 aktif (selain `verified`/`cancelled`), setiap `fail` punya minimal satu temuan aktif.
- Template disalin ke sesi (snapshot); sesi `completed` read-only.
- Export Excel dan PDF; PDF memakai `go-pdf/fpdf`.
- Komentar dan pesan pengguna berbahasa Indonesia; kode mengikuti gaya repo.

## Review Focus

- Dua pengguna mengubah item yang sama bersamaan: update kedua harus 409, bukan menimpa perubahan pertama.
- Item `fail` atau temuan P0/P1 yang belum `verified` harus menghalangi tanda tangan, walau tombol UI terlihat aktif.
- Upload tanda tangan rusak/terlalu besar harus ditolak; gambar tanda tangan tidak boleh bisa diakses tanpa izin.
- Template checklist berubah setelah sesi dibuat: sesi lama harus tetap memakai snapshot lama; sesi baru memakai versi baru.
- Export sesi yang belum lengkap/belum ditandatangani harus jelas berstatus DRAFT dan tidak menampilkan tanda tangan palsu.

---

### Task 1: Migrasi schema `commissioning_*`

**Files:**
- Create: `scripts/2026-12-08-commissioning.sql`
- Create: `internal/modules/commissioning/schema_integration_test.go`

**Interfaces:**
- Produces: delapan tabel `commissioning_templates`, `commissioning_template_sections`, `commissioning_template_items`, `commissioning_sessions`, `commissioning_session_sections`, `commissioning_session_items`, `commissioning_findings`, `commissioning_signatures` dengan kolom sesuai design §9.

- [ ] **Step 1: Tulis tes schema yang gagal**

```go
// internal/modules/commissioning/schema_integration_test.go
package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

func TestCommissioningSchema(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	tables := []string{
		"commissioning_templates",
		"commissioning_template_sections",
		"commissioning_template_items",
		"commissioning_sessions",
		"commissioning_session_sections",
		"commissioning_session_items",
		"commissioning_findings",
		"commissioning_signatures",
	}
	for _, table := range tables {
		var count int
		if err := gdb.Raw(`SELECT COUNT(*) FROM information_schema.tables
			WHERE table_schema = DATABASE() AND table_name = ?`, table).Scan(&count).Error; err != nil {
			t.Fatalf("lookup %s: %v", table, err)
		}
		if count != 1 {
			t.Errorf("table %s tidak ada", table)
		}
	}

	columns := map[string][]string{
		"commissioning_template_items": {"page_no", "page_title", "process_text", "is_backfill", "sort_order"},
		"commissioning_session_items":  {"page_no", "page_title", "dev_status", "hr_status", "lock_version"},
		"commissioning_signatures":     {"party", "image_blob", "image_sha256", "snapshot_hash", "revoked_at"},
	}
	for table, names := range columns {
		for _, column := range names {
			var count int
			if err := gdb.Raw(`SELECT COUNT(*) FROM information_schema.columns
				WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
				table, column).Scan(&count).Error; err != nil {
				t.Fatalf("lookup %s.%s: %v", table, column, err)
			}
			if count != 1 {
				t.Errorf("column %s.%s tidak ada", table, column)
			}
		}
	}
}
```

- [ ] **Step 2: Jalankan tes dan pastikan gagal**

Run: `HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run TestCommissioningSchema -v`

Expected: FAIL karena paket/tabel belum ada.

- [ ] **Step 3: Tulis migrasi**

Buat `scripts/2026-12-08-commissioning.sql` dengan `CREATE TABLE IF NOT EXISTS` untuk delapan tabel. Wajib memuat:

- `commissioning_templates`: `id`, `uuid`, `code`, `version`, `title`, `source_doc`, `checksum`, `is_active`, `created_by`, `created_at`, `updated_at`; unique `(code, version)`.
- `commissioning_template_sections`: `id`, `template_id`, `no`, `title`, `sort_order`.
- `commissioning_template_items`: `id`, `template_id`, `section_id`, `page_no`, `page_title`, `process_text`, `is_backfill`, `sort_order`.
- `commissioning_sessions`: kolom design §9.4, termasuk `status`, `lock_version`, `snapshot_hash`, `reopen_count`.
- `commissioning_session_sections`: `id`, `session_id`, `no`, `title`, `sort_order`.
- `commissioning_session_items`: kolom design §9.6, termasuk `page_no`, `page_title`, `dev_*`, `hr_*`, `priority`, `pic`, `target_date`, `lock_version`; unique `(session_id, template_item_id)`.
- `commissioning_findings`: kolom design §9.7, termasuk `code`, `priority`, `status`, `fixed_*`, `verified_*`.
- `commissioning_signatures`: kolom design §9.8, termasuk `image_blob MEDIUMBLOB`, `image_sha256`, `snapshot_hash`, `revoked_at`.
- Semua `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`.
- Tidak ada `FOREIGN KEY` ke tabel Core.

- [ ] **Step 4: Terapkan migrasi ke DB uji**

Run: `mysql -h127.0.0.1 -uroot hris_go < scripts/2026-12-08-commissioning.sql`

Expected: selesai tanpa error; menjalankan ulang juga tidak error.

- [ ] **Step 5: Jalankan tes schema**

Run: `HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run TestCommissioningSchema -v`

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add scripts/2026-12-08-commissioning.sql internal/modules/commissioning/schema_integration_test.go
git commit -m "feat(commissioning): tambah schema tabel commissioning"
```

---

### Task 2: Resource RBAC `commissioning`

**Files:**
- Modify: `internal/auth/catalog.go`
- Create: `internal/auth/commissioning_scopes_test.go`

**Interfaces:**
- Produces: `LookupResource("commissioning")`, `LookupResource("commissioning_dev")`, `LookupResource("commissioning_hr")` dengan mask V; `commissioning` = V+C+U; `commissioning_dev` = V+U; `commissioning_hr` = V+U.

- [ ] **Step 1: Tulis tes katalog yang gagal**

```go
// internal/auth/commissioning_scopes_test.go
package auth

import "testing"

func TestCommissioningResourceCatalog(t *testing.T) {
	cases := []struct {
		key  string
		mask Scope
	}{
		{"commissioning", ScopeView | ScopeCreate | ScopeUpdate},
		{"commissioning_dev", ScopeView | ScopeUpdate},
		{"commissioning_hr", ScopeView | ScopeUpdate},
	}
	for _, c := range cases {
		res, ok := LookupResource(c.key)
		if !ok {
			t.Fatalf("resource %s tidak ada", c.key)
		}
		if got := res.ScopeMask(); got != c.mask {
			t.Errorf("%s mask = %d, want %d", c.key, got, c.mask)
		}
	}
}
```

- [ ] **Step 2: Jalankan tes dan pastikan gagal**

Run: `go test ./internal/auth -run TestCommissioningResourceCatalog -v`

Expected: FAIL karena resource belum ada.

- [ ] **Step 3: Tambah resource ke katalog**

Di `internal/auth/catalog.go`, tambahkan setelah resource laporan:

```go
{Key: "commissioning", Label: "Commissioning & Serah Terima", Module: "commissioning", AllowCreate: true, AllowUpdate: true},
{Key: "commissioning_dev", Label: "Commissioning — Pemeriksaan Dev", Module: "commissioning", AllowUpdate: true},
{Key: "commissioning_hr", Label: "Commissioning — Pemeriksaan HR", Module: "commissioning", AllowUpdate: true},
```

- [ ] **Step 4: Jalankan tes**

Run: `go test ./internal/auth -run TestCommissioningResourceCatalog -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/auth/catalog.go internal/auth/commissioning_scopes_test.go
git commit -m "feat(commissioning): tambah resource RBAC commissioning"
```

---

### Task 3: Template JSON, parser, dan seed

**Files:**
- Create: `scripts/checklist-commissioning-to-json.mjs`
- Create: `internal/modules/commissioning/templates/core-v1.json`
- Create: `internal/modules/commissioning/template.go`
- Create: `internal/modules/commissioning/template_test.go`
- Create: `internal/modules/commissioning/template_seed_integration_test.go`
- Create: `cmd/commissioning-seed/main.go`

**Interfaces:**
- Produces:
  - `type Template struct { Code string; Version int; Title string; SourceDoc string; Checksum string; Sections []TemplateSection; Items []TemplateItem }`
  - `type TemplateSection struct { No int; Title string; SortOrder int }`
  - `type TemplateItem struct { SectionNo int; PageNo, PageTitle, ProcessText string; IsBackfill bool; SortOrder int }`
  - `func LoadEmbeddedTemplate() (Template, error)`
  - `func (t Template) ComputeChecksum() (string, error)`
  - `func SeedTemplate(db *gorm.DB, t Template, dryRun bool) (SeedResult, error)`
  - `type SeedResult struct { TemplateID int64; Sections, Items int; Action string }`

- [ ] **Step 1: Tulis parser dan hasilkan JSON**

`scripts/checklist-commissioning-to-json.mjs` membaca `docs/checklist-commissioning-core.md`, lalu:

- Hanya memproses baris tabel dengan lima kolom.
- Baris section: kolom 1 cocok `**\d+**`, kolom 2 judul tebal → section baru.
- Baris page: kolom 1 cocok `\d+\.\d+`, kolom 2 judul tebal → page aktif.
- Baris proses: kolom 1 kosong dan kolom 2 diawali `- ` → item; buang `- `, `**`, dan spasi berlebih.
- Jika teks proses diawali `Backfill:` atau `**Backfill:**`, set `is_backfill=true`.
- `sort_order` naik per item.
- Tulis `internal/modules/commissioning/templates/core-v1.json` dengan bentuk:

```json
{
  "code": "core",
  "version": 1,
  "title": "Commissioning Core",
  "source_doc": "docs/checklist-commissioning-core.md",
  "sections": [{"no": 1, "title": "Dashboard", "sort_order": 1}],
  "items": [{
    "section_no": 1,
    "page_no": "1.1",
    "page_title": "Login dan akses",
    "process_text": "Login sebagai superadmin dan masuk ke Dashboard Admin",
    "is_backfill": false,
    "sort_order": 1
  }]
}
```

Run: `node scripts/checklist-commissioning-to-json.mjs`

Expected: file JSON terbentuk; `sections` = 16; `items` = 338.

- [ ] **Step 2: Tulis tes template yang gagal**

```go
// internal/modules/commissioning/template_test.go
package commissioning

import "testing"

func TestEmbeddedTemplateShape(t *testing.T) {
	tpl, err := LoadEmbeddedTemplate()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if tpl.Code != "core" || tpl.Version != 1 {
		t.Fatalf("template = %s v%d", tpl.Code, tpl.Version)
	}
	if len(tpl.Sections) != 16 {
		t.Fatalf("sections = %d, want 16", len(tpl.Sections))
	}
	if len(tpl.Items) != 338 {
		t.Fatalf("items = %d, want 338", len(tpl.Items))
	}
	if tpl.Items[0].PageNo == "" || tpl.Items[0].PageTitle == "" {
		t.Fatalf("item pertama tanpa halaman: %+v", tpl.Items[0])
	}
}

func TestTemplateChecksumStable(t *testing.T) {
	tpl, err := LoadEmbeddedTemplate()
	if err != nil {
		t.Fatal(err)
	}
	a, err := tpl.ComputeChecksum()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := tpl.ComputeChecksum()
	if a != b || len(a) != 64 {
		t.Fatalf("checksum tidak stabil: %q vs %q", a, b)
	}
}
```

- [ ] **Step 3: Jalankan tes dan pastikan gagal**

Run: `go test ./internal/modules/commissioning -run 'TestEmbeddedTemplate|TestTemplateChecksum' -v`

Expected: FAIL karena `LoadEmbeddedTemplate` belum ada.

- [ ] **Step 4: Implementasikan template + seed**

`template.go`:

- `//go:embed templates/core-v1.json`.
- Parse JSON, urutkan `Sections` dan `Items` berdasarkan `sort_order`.
- `ComputeChecksum` = SHA-256 dari JSON kanonik (marshal struct dengan field tetap, tanpa `Checksum`).
- `SeedTemplate`:
  - Baca template existing `(code, version)`.
  - Jika ada dan checksum sama → `Action="unchanged"`, return.
  - Jika ada dan checksum berbeda → error.
  - Jika belum ada: insert template, sections, items dalam satu transaksi; `Action="created"`.
  - `dryRun` tidak menulis; mengembalikan hitungan yang akan dibuat.

`cmd/commissioning-seed/main.go`:

- Flag `-dry-run`.
- `config.Load()`, `db.Open(cfg.DSN)`, `LoadEmbeddedTemplate()`, `SeedTemplate`.
- Cetak `template id`, `sections`, `items`, `action`.

- [ ] **Step 5: Tulis tes seed integrasi**

```go
// internal/modules/commissioning/template_seed_integration_test.go
package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

func TestSeedTemplateIdempotent(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := LoadEmbeddedTemplate()
	if err != nil {
		t.Fatal(err)
	}
	reset := func() {
		gdb.Exec(`DELETE FROM commissioning_template_items WHERE template_id IN
			(SELECT id FROM commissioning_templates WHERE code = ? AND version = ?)`, tpl.Code, tpl.Version)
		gdb.Exec(`DELETE FROM commissioning_template_sections WHERE template_id IN
			(SELECT id FROM commissioning_templates WHERE code = ? AND version = ?)`, tpl.Code, tpl.Version)
		gdb.Exec(`DELETE FROM commissioning_templates WHERE code = ? AND version = ?`, tpl.Code, tpl.Version)
	}
	reset()
	t.Cleanup(reset)

	first, err := SeedTemplate(gdb, tpl, false)
	if err != nil {
		t.Fatalf("seed pertama: %v", err)
	}
	if first.Action != "created" || first.Items != 338 {
		t.Fatalf("seed pertama = %+v", first)
	}
	second, err := SeedTemplate(gdb, tpl, false)
	if err != nil {
		t.Fatalf("seed kedua: %v", err)
	}
	if second.Action != "unchanged" {
		t.Fatalf("seed kedua = %+v", second)
	}
}
```

- [ ] **Step 6: Jalankan tes**

Run:

```bash
go test ./internal/modules/commissioning -run 'TestEmbeddedTemplate|TestTemplateChecksum' -v
HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run TestSeedTemplateIdempotent -v
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add scripts/checklist-commissioning-to-json.mjs internal/modules/commissioning/templates/core-v1.json \
  internal/modules/commissioning/template.go internal/modules/commissioning/template_test.go \
  internal/modules/commissioning/template_seed_integration_test.go cmd/commissioning-seed/main.go
git commit -m "feat(commissioning): tambah template checklist dan seeder"
```

---

### Task 4: Model, status gate, dan snapshot hash

**Files:**
- Create: `internal/modules/commissioning/model.go`
- Create: `internal/modules/commissioning/status.go`
- Create: `internal/modules/commissioning/snapshot.go`
- Create: `internal/modules/commissioning/status_test.go`
- Create: `internal/modules/commissioning/snapshot_test.go`

**Interfaces:**
- Produces:
  - Struct `Session`, `SessionSection`, `SessionItem`, `Finding`, `Signature` dengan field sesuai design §9.
  - `const StatusInProgress/StatusReadyToSign/StatusPartiallySigned/StatusCompleted/StatusCancelled`.
  - `const ItemPending/ItemPass/ItemFail/ItemNA`.
  - `type Gate struct { Ready bool; DevDone, DevTotal, HRDone, HRTotal, FindingsActive, P0Active, P1Active, P2Active int; Problems []string }`
  - `func EvaluateGate(items []SessionItem, findings []Finding) Gate`
  - `func ValidateItemStatus(status, note string) error`
  - `func SnapshotHash(s Session, sections []SessionSection, items []SessionItem, findings []Finding) (string, error)`

- [ ] **Step 1: Tulis tes gate yang gagal**

```go
// internal/modules/commissioning/status_test.go
package commissioning

import "testing"

func TestGateRequiresBothParties(t *testing.T) {
	items := []SessionItem{
		{DevStatus: ItemPass, HRStatus: ItemPending},
	}
	if got := EvaluateGate(items, nil); got.Ready {
		t.Fatalf("gate siap padahal HR belum: %+v", got)
	}
	items[0].HRStatus = ItemPass
	if got := EvaluateGate(items, nil); !got.Ready {
		t.Fatalf("gate belum siap padahal lengkap: %+v", got)
	}
}

func TestGateBlocksUnverifiedP0(t *testing.T) {
	items := []SessionItem{{DevStatus: ItemPass, HRStatus: ItemPass}}
	findings := []Finding{{Priority: "P0", Status: "fixed"}}
	if got := EvaluateGate(items, findings); got.Ready {
		t.Fatalf("P0 fixed belum verified tidak boleh lolos: %+v", got)
	}
	findings[0].Status = "verified"
	if got := EvaluateGate(items, findings); !got.Ready {
		t.Fatalf("P0 verified harus lolos: %+v", got)
	}
}

func TestGateAllowsOpenP2(t *testing.T) {
	items := []SessionItem{{DevStatus: ItemPass, HRStatus: ItemPass}}
	findings := []Finding{{Priority: "P2", Status: "open"}}
	if got := EvaluateGate(items, findings); !got.Ready {
		t.Fatalf("P2 open boleh: %+v", got)
	}
}

func TestGateRequiresFindingForFail(t *testing.T) {
	items := []SessionItem{{DevStatus: ItemFail, HRStatus: ItemPass}}
	if got := EvaluateGate(items, nil); got.Ready {
		t.Fatalf("fail tanpa temuan tidak boleh siap: %+v", got)
	}
}

func TestValidateItemStatusNARequiresNote(t *testing.T) {
	if err := ValidateItemStatus(ItemNA, ""); err == nil {
		t.Fatal("na tanpa catatan harus ditolak")
	}
	if err := ValidateItemStatus(ItemNA, "tidak berlaku untuk cabang ini"); err != nil {
		t.Fatalf("na dengan catatan: %v", err)
	}
}
```

- [ ] **Step 2: Jalankan tes dan pastikan gagal**

Run: `go test ./internal/modules/commissioning -run 'TestGate|TestValidateItem' -v`

Expected: FAIL karena tipe/fungsi belum ada.

- [ ] **Step 3: Implementasikan model dan gate**

`model.go` memakai struct dengan tag `gorm` dan `json`. Field minimal:

```go
type Session struct {
	ID              int64      `gorm:"column:id" json:"id"`
	UUID            string     `gorm:"column:uuid" json:"uuid"`
	TemplateID      int64      `gorm:"column:template_id" json:"template_id"`
	TemplateCode    string     `gorm:"column:template_code" json:"template_code"`
	TemplateVersion int        `gorm:"column:template_version" json:"template_version"`
	Title           string     `gorm:"column:title" json:"title"`
	AppVersion      string     `gorm:"column:app_version" json:"app_version"`
	CompanyName     string     `gorm:"column:company_name" json:"company_name"`
	BranchName      string     `gorm:"column:branch_name" json:"branch_name"`
	Status          string     `gorm:"column:status" json:"status"`
	Notes           string     `gorm:"column:notes" json:"notes"`
	LockVersion     int        `gorm:"column:lock_version" json:"lock_version"`
	SnapshotHash    string     `gorm:"column:snapshot_hash" json:"snapshot_hash"`
	StartedAt       time.Time  `gorm:"column:started_at" json:"started_at"`
	ReadyAt         *time.Time `gorm:"column:ready_at" json:"ready_at"`
	CompletedAt     *time.Time `gorm:"column:completed_at" json:"completed_at"`
	CancelledAt     *time.Time `gorm:"column:cancelled_at" json:"cancelled_at"`
	ReopenCount     int        `gorm:"column:reopen_count" json:"reopen_count"`
	CreatedBy       int64      `gorm:"column:created_by" json:"created_by"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
}
```

`SessionItem` memuat `PageNo`, `PageTitle`, `ProcessText`, `IsBackfill`, `SortOrder`, `DevStatus`, `DevNote`, `DevCheckedBy`, `DevCheckedAt`, `HRStatus`, `HRNote`, `HRCheckedBy`, `HRCheckedAt`, `Priority`, `Pic`, `TargetDate`, `LockVersion`.

`EvaluateGate`:

- Hitung `DevDone`/`HRDone` = jumlah status `pass`/`na`.
- `FindingsActive` = status bukan `verified`/`cancelled`.
- `P0Active`/`P1Active`/`P2Active` dari temuan aktif.
- `Ready` = semua item `dev_status`/`hr_status` ∈ {`pass`,`na`} **dan** `P0Active==0` **dan** `P1Active==0` **dan** setiap item `fail` punya temuan aktif.
- `Problems` berisi pesan spesifik untuk UI/422.

`ValidateItemStatus` hanya mengizinkan `pending`/`pass`/`fail`/`na`; `na` wajib catatan.

- [ ] **Step 4: Tulis tes snapshot yang gagal**

```go
// internal/modules/commissioning/snapshot_test.go
package commissioning

import "testing"

func TestSnapshotHashStableAndPageAware(t *testing.T) {
	s := Session{UUID: "s-1", Title: "Core", TemplateCode: "core", TemplateVersion: 1}
	sections := []SessionSection{{No: 1, Title: "Dashboard", SortOrder: 1}}
	items := []SessionItem{{PageNo: "1.1", PageTitle: "Login", ProcessText: "Login", SortOrder: 1, DevStatus: ItemPass, HRStatus: ItemPass}}
	a, err := SnapshotHash(s, sections, items, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := SnapshotHash(s, sections, items, nil)
	if a != b || len(a) != 64 {
		t.Fatalf("hash tidak stabil: %q vs %q", a, b)
	}
	items[0].PageTitle = "Login berubah"
	c, _ := SnapshotHash(s, sections, items, nil)
	if c == a {
		t.Fatal("perubahan page_title harus mengubah hash")
	}
}
```

- [ ] **Step 5: Implementasikan snapshot hash**

Marshal struct kanonik (field tetap, slice sudah diurutkan berdasarkan `sort_order`), lalu `sha256.Sum256`. Jangan memakai `map` untuk payload.

- [ ] **Step 6: Jalankan tes**

Run: `go test ./internal/modules/commissioning -run 'TestGate|TestValidateItem|TestSnapshot' -v`

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/modules/commissioning/model.go internal/modules/commissioning/status.go \
  internal/modules/commissioning/snapshot.go internal/modules/commissioning/status_test.go \
  internal/modules/commissioning/snapshot_test.go
git commit -m "feat(commissioning): tambah model, gate, dan snapshot hash"
```

---

### Task 5: Modul, route, dan sesi (list/create/detail)

**Files:**
- Create: `internal/modules/commissioning/module.go`
- Create: `internal/modules/commissioning/handlers_sessions.go`
- Create: `internal/modules/commissioning/repository.go`
- Create: `internal/modules/commissioning/module_route_test.go`
- Create: `internal/modules/commissioning/sessions_integration_test.go`
- Modify: `internal/router/router.go`

**Interfaces:**
- Consumes: `core.Deps`, `auth.Require*`, model/gate/template dari Task 4 dan 3.
- Produces:
  - `func Mount(r chi.Router, d *core.Deps)`
  - `type handler struct { deps *core.Deps }`
  - `type SessionDetail struct { Session Session; Sections []SectionView; Findings []Finding; Signatures []SignatureView; Progress Gate }`
  - `type SectionView struct { No int; Title string; Pages []PageView }`
  - `type PageView struct { No, Title string; Items []SessionItem }`
  - `type SignatureView` dengan field `Party`, `SignerName`, `SignerRole`, `Method`, `Image []byte` (json:"-"), `ImageSHA256`, `SnapshotHash`, `SignedAt`, `RevokedAt`.
  - `func (h *handler) createSessionRecord(templateID int64, tpl Template, title, appVersion, notes string, userID int64) (Session, error)`
  - `func (h *handler) loadSession(id int64) (Session, error)`
  - `func (h *handler) loadSessionDetail(id int64) (SessionDetail, error)`
  - Endpoint `GET /api/v1/commissioning/templates`, `GET /api/v1/commissioning/sessions`, `POST /api/v1/commissioning/sessions`, `GET /api/v1/commissioning/sessions/{id}`, `PATCH /api/v1/commissioning/sessions/{id}`.

- [ ] **Step 1: Tulis route test yang gagal**

```go
// internal/modules/commissioning/module_route_test.go
package commissioning

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestCommissioningRoutes(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, &core.Deps{Auth: auth.NewManager(nil)})
	routes := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"GET /api/v1/commissioning/templates",
		"GET /api/v1/commissioning/sessions",
		"POST /api/v1/commissioning/sessions",
		"GET /api/v1/commissioning/sessions/{id}",
		"PATCH /api/v1/commissioning/sessions/{id}",
	} {
		if !routes[path] {
			t.Errorf("route hilang: %s", path)
		}
	}
}
```

- [ ] **Step 2: Jalankan tes dan pastikan gagal**

Run: `go test ./internal/modules/commissioning -run TestCommissioningRoutes -v`

Expected: FAIL karena `Mount` belum ada.

- [ ] **Step 3: Implementasikan module.go dan route**

`module.go`:

```go
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}
	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		view := auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeView},
		)
		r.With(view).Get("/api/v1/commissioning/templates", h.listTemplates)
		r.With(view).Get("/api/v1/commissioning/sessions", h.listSessions)
		r.With(auth.RequireCreate("commissioning")).Post("/api/v1/commissioning/sessions", h.createSession)
		r.With(view).Get("/api/v1/commissioning/sessions/{id}", h.showSession)
		r.With(auth.RequireUpdate("commissioning")).Patch("/api/v1/commissioning/sessions/{id}", h.updateSession)
	})
}
```

Tambahkan `commissioning.Mount(r, d)` di `internal/router/router.go` setelah `misc.Mount`.

- [ ] **Step 4: Implementasikan create/list/detail**

`listTemplates`:

- Query `commissioning_templates WHERE is_active = 1` diurutkan `code, version DESC`.
- Response `{data:[{id, code, version, title, source_doc}]}`.

`createSession`:

- Body `{template_id, title, app_version, notes}`.
- Baca template aktif + sections + items; 422 bila tidak ada.
- Baca `companies` (`name`) dan `branches` (`name`) pertama; boleh kosong.
- Insert `commissioning_sessions` (`status='in_progress'`, `lock_version=1`, `started_at=NOW()`, `created_by`).
- Insert snapshot sections dan items dalam transaksi; `template_item_id` diisi.
- Audit `session.create`.
- Response `{data: SessionDetail}`.

`listSessions`:

- Query parameter `status`, `q`, `page`, `per_page` (default 15).
- Response `{data:[SessionListItem], links:{...}, meta:{...}}`; `SessionListItem` memuat session + progress (hitung gate untuk item sesi terpilih; gunakan query agregat agar tidak N+1).

`showSession`:

- Load session by `id`; 404 bila tidak ada.
- Load sections, items, findings, signatures aktif.
- Susun `Sections[].Pages[]` berdasarkan `page_no`/`page_title`; urutkan `sort_order`.
- Hitung `EvaluateGate`.
- Response `{data: SessionDetail}` dengan signature tanpa `image_blob` (hanya metadata).

`updateSession`:

- Body `{title, app_version, notes, lock_version}`.
- Tolak bila status `partially_signed`/`completed` (409).
- Update dengan `WHERE id=? AND lock_version=?`; 409 bila 0 baris.
- Audit `session.update`.

- [ ] **Step 5: Tulis tes integrasi create/detail**

```go
// internal/modules/commissioning/sessions_integration_test.go
package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestCreateSessionSnapshotsTemplate(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := LoadEmbeddedTemplate()
	if err != nil {
		t.Fatal(err)
	}
	seed, err := SeedTemplate(gdb, tpl, false)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, err := h.createSessionRecord(seed.TemplateID, tpl, "Uji", "test", "", 7)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM commissioning_session_items WHERE session_id = ?`, session.ID)
		gdb.Exec(`DELETE FROM commissioning_session_sections WHERE session_id = ?`, session.ID)
		gdb.Exec(`DELETE FROM commissioning_sessions WHERE id = ?`, session.ID)
	})
	if seed.Items != 338 {
		t.Fatalf("seed items = %d", seed.Items)
	}
	var itemCount int64
	gdb.Table("commissioning_session_items").Where("session_id = ?", session.ID).Count(&itemCount)
	if itemCount != 338 {
		t.Fatalf("session items = %d, want 338", itemCount)
	}
}
```

- [ ] **Step 6: Jalankan tes**

Run:

```bash
go test ./internal/modules/commissioning -run TestCommissioningRoutes -v
HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run TestCreateSessionSnapshotsTemplate -v
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/modules/commissioning/module.go internal/modules/commissioning/handlers_sessions.go \
  internal/modules/commissioning/repository.go internal/modules/commissioning/module_route_test.go \
  internal/modules/commissioning/sessions_integration_test.go internal/router/router.go
git commit -m "feat(commissioning): tambah route dan manajemen sesi"
```

---

### Task 6: Update item Dev/HR dan optimistic locking

**Files:**
- Create: `internal/modules/commissioning/handlers_items.go`
- Create: `internal/modules/commissioning/items_integration_test.go`
- Modify: `internal/modules/commissioning/module.go`

**Interfaces:**
- Consumes: `SessionItem`, `ValidateItemStatus`, `EvaluateGate`, `handler`.
- Produces:
  - `PUT /api/v1/commissioning/sessions/{id}/items/{itemId}/dev`
  - `PUT /api/v1/commissioning/sessions/{id}/items/{itemId}/hr`
  - Body `{status, note, lock_version}`; response `{data: SessionItem, progress: Gate}`.
  - `func (h *handler) updateItemRecord(sessionID, itemID int64, party, status, note string, lockVersion int, userID int64) (SessionItem, error)`

- [ ] **Step 1: Tulis tes integrasi update dan konflik**

```go
// internal/modules/commissioning/items_integration_test.go
package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestUpdateItemDevAndHRGate(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, item := seedOneItemSession(t, gdb)
	t.Cleanup(func() { cleanupSession(t, gdb, session.ID) })

	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemPass, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.updateItemRecord(session.ID, item.ID, "hr", ItemPass, "", item.LockVersion, 8); err != nil {
		t.Fatal(err)
	}
	detail, err := h.loadSessionDetail(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !detail.Progress.Ready {
		t.Fatalf("gate belum siap: %+v", detail.Progress)
	}
}

func TestUpdateItemStaleLockVersion(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, item := seedOneItemSession(t, gdb)
	t.Cleanup(func() { cleanupSession(t, gdb, session.ID) })

	oldLock := item.LockVersion
	if _, err := h.updateItemRecord(session.ID, item.ID, "dev", ItemPass, "", oldLock, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := h.updateItemRecord(session.ID, item.ID, "dev", ItemFail, "", oldLock, 7); err == nil {
		t.Fatal("lock_version lama harus 409")
	}
}
```

Tambahkan helper `seedOneItemSession` dan `cleanupSession` di file test yang sama:

- `seedOneItemSession` membuat satu session (`status='in_progress'`, `template_id=0`, `lock_version=1`), satu `commissioning_session_sections` (no 1, title "Dashboard"), dan satu `commissioning_session_items` (`page_no='1.1'`, `page_title='Login'`, `dev_status='pending'`, `hr_status='pending'`, `lock_version=1`). Kembalikan session + item.
- `cleanupSession` menghapus `commissioning_findings`, `commissioning_signatures`, `commissioning_session_items`, `commissioning_session_sections`, lalu `commissioning_sessions` untuk `session_id` tersebut.

- [ ] **Step 2: Jalankan tes dan pastikan gagal**

Run: `HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run 'TestUpdateItem' -v`

Expected: FAIL karena `updateItemRecord` belum ada.

- [ ] **Step 3: Implementasikan handler dan record**

`handlers_items.go`:

- `updateDevItem`/`updateHRItem` memanggil `updateItemRecord`.
- Party binding:
  - `party=="dev"`: user harus `CanScope("commissioning_dev", ScopeUpdate)` atau superadmin.
  - `party=="hr"`: user harus `CanScope("commissioning_hr", ScopeUpdate)` atau superadmin.
  - Selain itu 403.
- `updateItemRecord`:
  - Tolak bila session status `partially_signed`/`completed` (409).
  - `ValidateItemStatus`.
  - `UPDATE commissioning_session_items SET dev_status=?, dev_note=?, dev_checked_by=?, dev_checked_at=NOW(), lock_version=lock_version+1 WHERE id=? AND session_id=? AND lock_version=?`.
  - 0 rows → 409.
  - Hitung ulang gate dari semua item + findings; update session `status` (`in_progress`/`ready_to_sign`) dan `ready_at`.
  - Audit `item.dev_update`/`item.hr_update`.
  - Return item + progress.

- [ ] **Step 4: Tambah route**

```go
r.With(auth.RequireAnyResourceScope(
	auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeUpdate},
	auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeUpdate},
	auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeUpdate},
)).Put("/api/v1/commissioning/sessions/{id}/items/{itemId}/dev", h.updateDevItem)
```

Route HR sama dengan path `/hr`.

- [ ] **Step 5: Jalankan tes dan route test**

Run:

```bash
go test ./internal/modules/commissioning -run TestCommissioningRoutes -v
HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run 'TestUpdateItem' -v
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/commissioning/handlers_items.go internal/modules/commissioning/module.go \
  internal/modules/commissioning/items_integration_test.go
git commit -m "feat(commissioning): tambah update item dev/hr dengan locking"
```

---

### Task 7: Temuan (findings)

**Files:**
- Create: `internal/modules/commissioning/handlers_findings.go`
- Create: `internal/modules/commissioning/findings_integration_test.go`
- Modify: `internal/modules/commissioning/module.go`

**Interfaces:**
- Produces:
  - `POST /api/v1/commissioning/sessions/{id}/items/{itemId}/findings`
  - `PUT /api/v1/commissioning/sessions/{id}/findings/{findingId}`
  - Body create `{priority, symptom, expectation, pic, target_date}`.
  - Body update `{status, priority, symptom, expectation, pic, target_date, notes}`.
  - Kode temuan `K-001`, `K-002`, … per sesi.
  - `func (h *handler) createFindingRecord(sessionID, itemID int64, priority, symptom, expectation, pic string, targetDate *time.Time, userID int64) (Finding, error)`
  - `func (h *handler) updateFindingRecord(sessionID, findingID int64, updates map[string]any, userID int64) error`

- [ ] **Step 1: Tulis tes integrasi temuan**

```go
// internal/modules/commissioning/findings_integration_test.go
package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestFindingLifecycleBlocksAndUnblocksGate(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, item := seedOneItemSession(t, gdb)
	t.Cleanup(func() { cleanupSession(t, gdb, session.ID) })

	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemFail, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	finding, err := h.createFindingRecord(session.ID, item.ID, "P0", "gejala", "harapan", "dev", nil, 7)
	if err != nil {
		t.Fatal(err)
	}
	if finding.Code != "K-001" {
		t.Fatalf("code = %s", finding.Code)
	}
	if err := h.updateFindingRecord(session.ID, finding.ID, map[string]any{"status": "fixed"}, 7); err != nil {
		t.Fatal(err)
	}
	detail, _ := h.loadSessionDetail(session.ID)
	if detail.Progress.Ready {
		t.Fatal("P0 fixed belum verified tidak boleh siap")
	}
	if err := h.updateFindingRecord(session.ID, finding.ID, map[string]any{"status": "verified"}, 8); err != nil {
		t.Fatal(err)
	}
	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemPass, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.updateItemRecord(session.ID, item.ID, "hr", ItemPass, "", item.LockVersion, 8); err != nil {
		t.Fatal(err)
	}
	detail, _ = h.loadSessionDetail(session.ID)
	if !detail.Progress.Ready {
		t.Fatalf("setelah verified + pass gate harus siap: %+v", detail.Progress)
	}
}
```

- [ ] **Step 2: Jalankan tes dan pastikan gagal**

Run: `HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run TestFindingLifecycle -v`

Expected: FAIL karena fungsi belum ada.

- [ ] **Step 3: Implementasikan create/update temuan**

Aturan:

- Create: item harus milik sesi; sesi tidak `completed`/`partially_signed` (409); status awal `open`; `code = K-%03d` dari count+1 dalam transaksi.
- Update:
  - `open` → `fixed`: user `commissioning_dev` U atau superadmin; set `fixed_by/fixed_at`.
  - `fixed` → `verified`: user `commissioning_hr` U atau superadmin; tolak bila `fixed_by == user.ID` dan bukan superadmin; set `verified_by/verified_at`.
  - `cancelled`: pembuat atau superadmin; wajib `notes`.
  - `verified` final; perubahan lain 422.
  - `fixed` → `open` (ditolak HR): `commissioning_hr` U atau superadmin; reset `fixed_by/at`.
- Setelah perubahan, hitung ulang gate dan update status sesi.
- Update ringkasan item (`priority`, `pic`, `target_date`) dari temuan aktif prioritas tertinggi **tanpa** menaikkan `lock_version` item; `lock_version` hanya berubah saat status/catatan item diubah.
- Audit `finding.create`/`finding.update`.

- [ ] **Step 4: Tambah route**

```go
r.With(auth.RequireAnyResourceScope(
	auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeUpdate},
	auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeUpdate},
	auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeUpdate},
)).Post("/api/v1/commissioning/sessions/{id}/items/{itemId}/findings", h.createFinding)
r.With(...same...).Put("/api/v1/commissioning/sessions/{id}/findings/{findingId}", h.updateFinding)
```

- [ ] **Step 5: Jalankan tes**

Run: `HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run TestFindingLifecycle -v`

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/commissioning/handlers_findings.go internal/modules/commissioning/module.go \
  internal/modules/commissioning/findings_integration_test.go
git commit -m "feat(commissioning): tambah temuan dan verifikasi"
```

---

### Task 8: Tanda tangan dan gambar

**Files:**
- Create: `internal/modules/commissioning/handlers_signatures.go`
- Create: `internal/modules/commissioning/signature_image.go`
- Create: `internal/modules/commissioning/signature_test.go`
- Create: `internal/modules/commissioning/signatures_integration_test.go`
- Modify: `internal/modules/commissioning/module.go`

**Interfaces:**
- Produces:
  - `POST /api/v1/commissioning/sessions/{id}/sign` (multipart).
  - `GET /api/v1/commissioning/sessions/{id}/signatures/{party}/image`.
  - `func normalizeSignatureImage(raw []byte) ([]byte, error)`
  - `func (h *handler) signRecord(sessionID int64, party, signerName, method string, image []byte, userID int64, ip, ua string) error`

- [ ] **Step 1: Tulis tes normalisasi gambar**

```go
// internal/modules/commissioning/signature_test.go
package commissioning

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.Set(1, 1, color.Black)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNormalizeSignatureImage(t *testing.T) {
	got, err := normalizeSignatureImage(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got, []byte("\x89PNG")) {
		t.Fatal("hasil bukan PNG")
	}
	if _, err := normalizeSignatureImage([]byte("bukan gambar")); err == nil {
		t.Fatal("teks harus ditolak")
	}
}
```

- [ ] **Step 2: Jalankan tes dan pastikan gagal**

Run: `go test ./internal/modules/commissioning -run TestNormalizeSignatureImage -v`

Expected: FAIL.

- [ ] **Step 3: Implementasikan normalisasi**

`signature_image.go`:

- Tolak `len(raw) == 0` atau `> 2<<20`.
- `image.Decode` dengan import `_ "image/jpeg"`, `_ "image/png"`.
- Re-encode ke PNG dengan `png.Encode`.
- Return bytes.

- [ ] **Step 4: Tulis tes integrasi tanda tangan**

```go
// internal/modules/commissioning/signatures_integration_test.go
package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestSignCompletesSessionAndLocksItems(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, item := seedOneItemSession(t, gdb)
	t.Cleanup(func() { cleanupSession(t, gdb, session.ID) })

	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemPass, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	item, err = h.updateItemRecord(session.ID, item.ID, "hr", ItemPass, "", item.LockVersion, 8)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "dev", "Dev Satu", "draw", testPNG(t), 7, "127.0.0.1", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.updateItemRecord(session.ID, item.ID, "dev", ItemFail, "", item.LockVersion, 7); err == nil {
		t.Fatal("item harus terkunci setelah tanda tangan pertama")
	}
	if err := h.signRecord(session.ID, "hr", "HR Satu", "upload", testPNG(t), 8, "127.0.0.1", "test"); err != nil {
		t.Fatal(err)
	}
	s, _ := h.loadSession(session.ID)
	if s.Status != StatusCompleted {
		t.Fatalf("status = %s, want completed", s.Status)
	}
}
```

- [ ] **Step 5: Implementasikan sign + image endpoint**

`signSession`:

- Parse multipart (`2<<20`), field `party`, `method`, `signer_name`; file `image` atau `image_data`.
- Party binding seperti Task 6.
- Session harus `ready_to_sign` (tanda tangan pertama) atau `partially_signed` untuk party yang belum tanda tangan.
- Hitung `SnapshotHash` dari data saat ini; simpan di session (jika masih kosong) dan signature.
- Insert signature aktif; `image_sha256` dari PNG.
- Jika setelah insert ada dua signature aktif → status `completed`, `completed_at=NOW()`; jika satu → `partially_signed`.
- Audit `session.sign`.

`signatureImage`:

- Guard view; cari signature aktif `(session_id, party)`; 404 bila tidak ada.
- `Content-Type: image/png`, `Cache-Control: private, max-age=0`.
- Tulis `image_blob`.

- [ ] **Step 6: Tambah route**

```go
r.With(view).Get("/api/v1/commissioning/sessions/{id}/signatures/{party}/image", h.signatureImage)
r.With(auth.RequireAnyResourceScope(
	auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeUpdate},
	auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeUpdate},
	auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeUpdate},
)).Post("/api/v1/commissioning/sessions/{id}/sign", h.signSession)
```

- [ ] **Step 7: Jalankan tes**

Run:

```bash
go test ./internal/modules/commissioning -run TestNormalizeSignatureImage -v
HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run TestSignCompletesSession -v
```

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add internal/modules/commissioning/handlers_signatures.go internal/modules/commissioning/signature_image.go \
  internal/modules/commissioning/signature_test.go internal/modules/commissioning/signatures_integration_test.go \
  internal/modules/commissioning/module.go
git commit -m "feat(commissioning): tambah tanda tangan dan endpoint gambar"
```

---

### Task 9: Cancel, reopen, dan lock enforcement

**Files:**
- Create: `internal/modules/commissioning/handlers_lifecycle.go`
- Create: `internal/modules/commissioning/lifecycle_integration_test.go`
- Modify: `internal/modules/commissioning/module.go`

**Interfaces:**
- Produces:
  - `POST /api/v1/commissioning/sessions/{id}/cancel`
  - `POST /api/v1/commissioning/sessions/{id}/reopen`
  - Aturan: cancel hanya `in_progress`/`ready_to_sign`; reopen hanya superadmin, status `partially_signed`/`completed`, body `{reason}`.
  - `func (h *handler) cancelRecord(sessionID, userID int64) error`
  - `func (h *handler) reopenRecord(sessionID int64, reason string, userID int64) error`

- [ ] **Step 1: Tulis tes integrasi lifecycle**

```go
// internal/modules/commissioning/lifecycle_integration_test.go
package commissioning

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestReopenRevokesSignaturesAndReturnsToProgress(t *testing.T) {
	if os.Getenv("HRIS_COMMISSIONING_IT") != "1" {
		t.Skip("set HRIS_COMMISSIONING_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	session, item := seedOneItemSession(t, gdb)
	t.Cleanup(func() { cleanupSession(t, gdb, session.ID) })

	item, err = h.updateItemRecord(session.ID, item.ID, "dev", ItemPass, "", item.LockVersion, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.updateItemRecord(session.ID, item.ID, "hr", ItemPass, "", item.LockVersion, 8); err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "dev", "Dev", "draw", testPNG(t), 7, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.signRecord(session.ID, "hr", "HR", "draw", testPNG(t), 8, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.reopenRecord(session.ID, "salah tanda tangan", 99); err != nil {
		t.Fatal(err)
	}
	s, _ := h.loadSession(session.ID)
	if s.Status != StatusInProgress || s.ReopenCount != 1 {
		t.Fatalf("session = %+v", s)
	}
	var active int64
	gdb.Table("commissioning_signatures").Where("session_id = ? AND revoked_at IS NULL", session.ID).Count(&active)
	if active != 0 {
		t.Fatalf("signature aktif = %d", active)
	}
}
```

- [ ] **Step 2: Jalankan tes dan pastikan gagal**

Run: `HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run TestReopen -v`

Expected: FAIL.

- [ ] **Step 3: Implementasikan cancel/reopen**

`cancelRecord`:

- Status harus `in_progress` atau `ready_to_sign`; selain itu 422.
- Set `status='cancelled'`, `cancelled_at=NOW()`.
- Audit `session.cancel`.

`reopenRecord`:

- Hanya superadmin (handler memeriksa `user.IsSuperadmin`).
- Status harus `partially_signed` atau `completed`.
- Set `revoked_at=NOW()`, `revoked_by`, `revoke_reason` untuk signature aktif.
- Set session `status='in_progress'`, `reopen_count+1`, `last_reopened_by`, `last_reopened_at`, `reopen_reason`.
- Audit `session.reopen`.

- [ ] **Step 4: Tambah route**

```go
r.With(auth.RequireUpdate("commissioning")).Post("/api/v1/commissioning/sessions/{id}/cancel", h.cancelSession)
r.With(auth.RequireRole("superadmin")).Post("/api/v1/commissioning/sessions/{id}/reopen", h.reopenSession)
```

- [ ] **Step 5: Jalankan tes**

Run: `HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -run TestReopen -v`

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/commissioning/handlers_lifecycle.go internal/modules/commissioning/module.go \
  internal/modules/commissioning/lifecycle_integration_test.go
git commit -m "feat(commissioning): tambah cancel dan reopen sesi"
```

---

### Task 10: Export Excel

**Files:**
- Create: `internal/modules/commissioning/export_xlsx.go`
- Create: `internal/modules/commissioning/export_xlsx_test.go`
- Modify: `internal/modules/commissioning/module.go`

**Interfaces:**
- Produces:
  - `GET /api/v1/commissioning/sessions/{id}/export.xlsx`
  - `func BuildSessionXLSX(detail SessionDetail) (*excelize.File, error)`
- Sheet names: `Ringkasan`, `Checklist`, `Temuan`, `Tanda Tangan`.

- [ ] **Step 1: Tulis tes workbook**

```go
// internal/modules/commissioning/export_xlsx_test.go
package commissioning

import "testing"

func TestBuildSessionXLSXSheets(t *testing.T) {
	detail := SessionDetail{
		Session:  Session{UUID: "s-1", Title: "Core", TemplateCode: "core", TemplateVersion: 1, Status: StatusInProgress},
		Sections: []SectionView{{No: 1, Title: "Dashboard", Pages: []PageView{{No: "1.1", Title: "Login", Items: []SessionItem{{PageNo: "1.1", PageTitle: "Login", ProcessText: "Login", DevStatus: ItemPass, HRStatus: ItemPending}}}}}},
	}
	f, err := BuildSessionXLSX(detail)
	if err != nil {
		t.Fatal(err)
	}
	for _, sheet := range []string{"Ringkasan", "Checklist", "Temuan", "Tanda Tangan"} {
		if idx, _ := f.GetSheetIndex(sheet); idx < 0 {
			t.Errorf("sheet %s tidak ada", sheet)
		}
	}
}
```

- [ ] **Step 2: Jalankan tes dan pastikan gagal**

Run: `go test ./internal/modules/commissioning -run TestBuildSessionXLSX -v`

Expected: FAIL.

- [ ] **Step 3: Implementasikan workbook**

- `Ringkasan`: metadata, progress, hash, daftar tanda tangan.
- `Checklist`: header kolom sesuai design §14.1; baris section dan item; status diterjemahkan ke `Belum/Lulus/Gagal/N/A`.
- `Temuan`: daftar findings.
- `Tanda Tangan`: metadata + `AddPicture` jika signature punya image.
- Style: header bold + fill, border tipis, freeze pane baris header, auto width secukupnya.

- [ ] **Step 4: Tambah handler export**

- Load detail; isi `detail.Signatures[].Image` dari `image_blob` (data ini tidak pernah dikirim ke JSON API).
- `BuildSessionXLSX`, `Write` ke response dengan `Content-Disposition: attachment; filename="commissioning-core-v1-YYYYMMDD.xlsx"`.
- Audit `session.export` dengan format `xlsx`.
- Guard view.

- [ ] **Step 5: Tambah route dan jalankan tes**

```go
r.With(view).Get("/api/v1/commissioning/sessions/{id}/export.xlsx", h.exportXLSX)
```

Run: `go test ./internal/modules/commissioning -run TestBuildSessionXLSX -v`

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/commissioning/export_xlsx.go internal/modules/commissioning/export_xlsx_test.go \
  internal/modules/commissioning/module.go
git commit -m "feat(commissioning): tambah export Excel"
```

---

### Task 11: Export PDF

**Files:**
- Create: `internal/modules/commissioning/export_pdf.go`
- Create: `internal/modules/commissioning/export_pdf_test.go`
- Modify: `internal/modules/commissioning/module.go`
- Modify: `go.mod`, `go.sum`

**Interfaces:**
- Produces:
  - `GET /api/v1/commissioning/sessions/{id}/export.pdf`
  - `func BuildSessionPDF(detail SessionDetail) ([]byte, error)`

- [ ] **Step 1: Tambah dependency**

Run: `go get github.com/go-pdf/fpdf`

Expected: `go.mod`/`go.sum` berubah.

- [ ] **Step 2: Tulis tes PDF**

```go
// internal/modules/commissioning/export_pdf_test.go
package commissioning

import (
	"bytes"
	"testing"
)

func TestBuildSessionPDF(t *testing.T) {
	detail := SessionDetail{
		Session:  Session{UUID: "s-1", Title: "Core", TemplateCode: "core", TemplateVersion: 1, Status: StatusInProgress},
		Sections: []SectionView{{No: 1, Title: "Dashboard", Pages: []PageView{{No: "1.1", Title: "Login", Items: []SessionItem{{PageNo: "1.1", PageTitle: "Login", ProcessText: "Login", DevStatus: ItemPass, HRStatus: ItemPending}}}}}},
	}
	data, err := BuildSessionPDF(detail)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatal("bukan PDF")
	}
	if !bytes.Contains(data, []byte("DRAFT")) {
		t.Fatal("sesi belum selesai harus menampilkan DRAFT")
	}
}
```

- [ ] **Step 3: Jalankan tes dan pastikan gagal**

Run: `go test ./internal/modules/commissioning -run TestBuildSessionPDF -v`

Expected: FAIL.

- [ ] **Step 4: Implementasikan PDF**

- `fpdf.New("P", "mm", "A4", "")`, margin 12 mm.
- Cover: judul, company/branch, app version, tanggal, status, snapshot hash; `DRAFT` besar jika belum `completed`.
- Ringkasan progress.
- Checklist: untuk setiap section → page → item, tulis baris; status Dev/HR; catatan dipotong; page break saat `GetY() > 270`.
- Temuan.
- Tanda tangan: kotak Dev/HR, `RegisterImageOptionsReader` + `ImageOptions` untuk PNG dari `detail.Signatures`; nama, metode, waktu, hash.
- Footer setiap halaman dengan UUID + hash + nomor halaman.
- `Output` ke `bytes.Buffer`, return bytes.

- [ ] **Step 5: Tambah handler/route**

- Load detail; isi `detail.Signatures[].Image` dari `image_blob`.
- `BuildSessionPDF`, tulis `application/pdf`, filename `commissioning-core-v1-YYYYMMDD.pdf`.
- Audit `session.export` format `pdf`.
- Guard view.

- [ ] **Step 6: Jalankan tes**

Run: `go test ./internal/modules/commissioning -run TestBuildSessionPDF -v`

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/modules/commissioning/export_pdf.go internal/modules/commissioning/export_pdf_test.go \
  internal/modules/commissioning/module.go go.mod go.sum
git commit -m "feat(commissioning): tambah export PDF bertanda tangan"
```

---

### Task 12: Frontend route, sidebar, dan halaman daftar

**Files:**
- Modify: `web/src/Layouts/Admin/Sidebar.vue`
- Modify: `web/src/router/index.js`
- Create: `web/src/Pages/Admin/Commissioning/Index.vue`
- Create: `web/src/Pages/Admin/Commissioning/Show.vue` (placeholder; diisi di Task 13)
- Create: `web/src/Pages/Admin/Commissioning/Components/SessionCreateModal.vue`

**Interfaces:**
- Consumes: `GET/POST /api/v1/commissioning/sessions`, `GET /templates`.
- Produces: route `/admin/commissioning` dan menu **Commissioning**.

- [ ] **Step 1: Perluas `canOpen` sidebar untuk `resources`**

Di `Sidebar.vue`, ubah `canOpen` agar item dengan `resources: ['commissioning','commissioning_dev','commissioning_hr']` lolos bila salah satu `canView` bernilai true. Jangan mengubah perilaku item lama yang memakai `resource` tunggal.

- [ ] **Step 2: Tambah menu**

Sebelum item Settings:

```js
{
  title: 'Commissioning',
  icon: 'bx bx-check-shield',
  route: '/admin/commissioning',
  resources: ['commissioning', 'commissioning_dev', 'commissioning_hr'],
},
```

- [ ] **Step 3: Tambah route frontend**

Di `web/src/router/index.js`:

```js
const CommissioningIndex = () => import('../Pages/Admin/Commissioning/Index.vue')
const CommissioningShow = () => import('../Pages/Admin/Commissioning/Show.vue')
```

Tambahkan child route:

```js
{ path: 'commissioning', name: 'commissioning.index', component: CommissioningIndex, meta: { title: 'Commissioning', resources: ['commissioning', 'commissioning_dev', 'commissioning_hr'] } },
{ path: 'commissioning/:id', name: 'commissioning.show', component: CommissioningShow, meta: { title: 'Detail Commissioning', resources: ['commissioning', 'commissioning_dev', 'commissioning_hr'] } },
```

Tambahkan `ROUTE_PERMISSIONS`:

```js
'commissioning.index': { resources: ['commissioning', 'commissioning_dev', 'commissioning_hr'], scope: 'view' },
'commissioning.show': { resources: ['commissioning', 'commissioning_dev', 'commissioning_hr'], scope: 'view' },
```

Perluas `router.beforeEach` agar mendukung `meta.resources`: bila `meta.resources` ada, izinkan bila salah satu resource lolos `auth.canView`. Jangan mengubah perilaku `meta.resource` tunggal yang sudah ada.

Buat `Show.vue` placeholder sederhana (judul + tombol kembali) agar build Task 12 tidak gagal karena import route belum ada; isi lengkapnya dikerjakan di Task 13.

- [ ] **Step 4: Buat halaman daftar**

`Index.vue`:

- Header judul + tombol **Buat Sesi** (hanya `canCreate('commissioning')`).
- Filter status dan pencarian judul.
- Tabel: Judul, Template, Status, Progress Dev, Progress HR, P0/P1, Dibuat, Aksi.
- Tombol **Buka** ke `/admin/commissioning/:id`.
- Tombol **Export Excel/PDF** memanggil endpoint dan mengunduh blob.
- Modal `SessionCreateModal.vue`: select template (dari `GET /templates`), judul, app version, catatan; POST; redirect ke detail.
- Gunakan `useApi`, `usePermission`, `useNotification`, `BaseCard`, `BaseButton`, `DataTable`/tabel biasa, `Badge`.

- [ ] **Step 5: Build dan cek route**

Run:

```bash
cd web && npm run build
```

Expected: build lulus. Buka `/admin/commissioning` dengan user yang punya `commissioning` V; halaman tampil tanpa exception.

- [ ] **Step 6: Commit**

```bash
git add web/src/Layouts/Admin/Sidebar.vue web/src/router/index.js \
  web/src/Pages/Admin/Commissioning/Index.vue \
  web/src/Pages/Admin/Commissioning/Show.vue \
  web/src/Pages/Admin/Commissioning/Components/SessionCreateModal.vue
git commit -m "feat(commissioning): tambah menu dan halaman daftar sesi"
```

---

### Task 13: Halaman detail, item, dan temuan

**Files:**
- Modify: `web/src/Pages/Admin/Commissioning/Show.vue`
- Create: `web/src/Pages/Admin/Commissioning/Components/ItemRow.vue`
- Create: `web/src/Pages/Admin/Commissioning/Components/FindingModal.vue`
- Create: `web/src/Pages/Admin/Commissioning/Components/ProgressBar.vue`

**Interfaces:**
- Consumes: `GET /sessions/{id}`, `PUT .../items/{itemId}/dev|hr`, `POST/PUT findings`, `PATCH /sessions/{id}`, `POST /cancel`.
- Produces: halaman detail dengan section/page/item, filter, progress, dan temuan.

- [ ] **Step 1: Buat `ProgressBar.vue`**

Props `{label: String, done: Number, total: Number}`. Tampilkan label, `done/total`, dan bar persentase.

- [ ] **Step 2: Buat `ItemRow.vue`**

Props: `item`, `canDev`, `canHR`, `readonly`.
Emits: `update-dev`, `update-hr`, `open-finding`.

Tampilkan:

- Teks proses + badge `Backfill`.
- Dev: select `Belum/Lulus/Gagal/N/A`, tombol catatan, nama/waktu pemeriksa.
- HR: sama.
- Temuan: jumlah aktif + tombol tambah.
- `fail` menampilkan peringatan “Wajib ada temuan aktif”.
- `na` menampilkan catatan wajib.

- [ ] **Step 3: Buat `FindingModal.vue`**

Form: prioritas (P0/P1/P2), gejala, harapan, PIC, target, catatan. Mode create/update. Tombol status `Fixed`/`Verified`/`Cancelled` sesuai izin.

- [ ] **Step 4: Buat `Show.vue`**

- Muat detail; tampilkan header metadata + progress Dev/HR + P0/P1/P2.
- Filter: cari proses, status, party, hanya backfill.
- Render `sections → pages → items` dengan `ItemRow`.
- Aksi: `Export Excel`, `Export PDF`, `Batalkan`, `Reopen` (superadmin). Tombol `Tanda Tangan` dan import `SignatureModal` baru ditambahkan di Task 14 agar build Task 13 tidak bergantung pada file yang belum ada.
- Autosave item dengan debounce 300 ms; kirim `lock_version`; 409 → reload detail + toast.
- Setelah `partially_signed`/`completed`: item read-only.
- Catatan dan temuan memakai modal.
- Progress dihitung dari respons server; jangan hitung ulang di klien.

- [ ] **Step 5: Build**

Run: `cd web && npm run build`

Expected: lulus.

- [ ] **Step 6: Uji manual**

- Buka sesi; ubah satu item dev; refresh; perubahan tersimpan.
- Ubah item HR dengan user HR; progress bertambah.
- Buat item `fail`, tambah temuan; gate tidak siap.
- Filter dan pencarian bekerja.

- [ ] **Step 7: Commit**

```bash
git add web/src/Pages/Admin/Commissioning/Show.vue \
  web/src/Pages/Admin/Commissioning/Components/ItemRow.vue \
  web/src/Pages/Admin/Commissioning/Components/FindingModal.vue \
  web/src/Pages/Admin/Commissioning/Components/ProgressBar.vue
git commit -m "feat(commissioning): tambah halaman detail dan temuan"
```

---

### Task 14: Modal tanda tangan dan canvas

**Files:**
- Create: `web/src/Pages/Admin/Commissioning/Components/SignatureModal.vue`
- Create: `web/src/Pages/Admin/Commissioning/Components/SignatureCanvas.vue`

**Interfaces:**
- Consumes: `POST /sessions/{id}/sign` (multipart), `GET .../signatures/{party}/image`.
- Produces: tanda tangan Dev/HR, upload atau gambar.

- [ ] **Step 1: Buat `SignatureCanvas.vue`**

- `<canvas>` dengan pointer events (`pointerdown`, `pointermove`, `pointerup`).
- Props: `modelValue` (data URL), `height` (default 220).
- Emits `update:modelValue`.
- Tombol `Hapus` dan `Undo`.
- Background putih; garis hitam 2 px; simpan sebagai `toDataURL('image/png')`.
- Tangani `devicePixelRatio` agar tidak blur.

- [ ] **Step 2: Buat `SignatureModal.vue`**

- Props: `session`, `party`, `signerName`.
- Tab **Upload** / **Gambar**.
- Upload: input file PNG/JPEG, preview, validasi ≤ 2 MB.
- Gambar: `SignatureCanvas`.
- Input nama penandatangan, checkbox pernyataan.
- Submit: `FormData` dengan `party`, `method`, `signer_name`, `image` (blob dari canvas) atau file; POST.
- Setelah sukses: reload detail; tampilkan gambar tanda tangan dari endpoint.

- [ ] **Step 3: Integrasikan ke `Show.vue`**

- Tombol **Tanda Tangan Dev** dan **Tanda Tangan HR** muncul bila:
  - `progress.ready` true,
  - party belum tanda tangan,
  - user punya `commissioning_dev`/`commissioning_hr` U.
- Setelah salah satu tanda tangan, tombol pihak lain tetap tampil; item disabled.
- Tampilkan kartu tanda tangan dengan gambar, nama, waktu, hash.

- [ ] **Step 4: Build**

Run: `cd web && npm run build`

Expected: lulus.

- [ ] **Step 5: Uji manual**

- Gambar tanda tangan dengan mouse dan sentuh (jika ada).
- Upload PNG dan JPEG.
- Coba upload file teks → pesan error.
- Tanda tangan Dev, lalu HR; sesi `completed`; item read-only.
- Buka gambar tanda tangan via UI; pastikan tidak bisa diakses tanpa login.

- [ ] **Step 6: Commit**

```bash
git add web/src/Pages/Admin/Commissioning/Components/SignatureModal.vue \
  web/src/Pages/Admin/Commissioning/Components/SignatureCanvas.vue \
  web/src/Pages/Admin/Commissioning/Show.vue
git commit -m "feat(commissioning): tambah tanda tangan upload dan canvas"
```

---

### Task 15: End-to-end, seed, dan verifikasi akhir

**Files:**
- Modify: `docs/checklist-commissioning-core.md` (tambahkan bagian “Cara memakai di aplikasi”)
- Create: `docs/commissioning-runbook.md` (langkah migrasi, seed, assign role, tanda tangan, export)
- Modify: `docs/status-board.md` (catat fitur commissioning)

**Interfaces:**
- Consumes: seluruh task sebelumnya.

- [ ] **Step 1: Jalankan seluruh tes Go**

Run:

```bash
go build ./...
go vet ./...
go test ./...
```

Expected: lulus.

- [ ] **Step 2: Jalankan seluruh tes integrasi commissioning**

Run:

```bash
mysql -h127.0.0.1 -uroot hris_go < scripts/2026-12-08-commissioning.sql
go run ./cmd/commissioning-seed
HRIS_COMMISSIONING_IT=1 go test ./internal/modules/commissioning -v
```

Expected: schema dan seed idempotent; seluruh tes PASS.

- [ ] **Step 3: Build frontend**

Run:

```bash
cd web && npm run build
```

Expected: lulus.

- [ ] **Step 4: Uji end-to-end manual**

1. Login superadmin; buat user dev dan user HR; beri `commissioning` V, `commissioning_dev` V+U, `commissioning_hr` V+U.
2. Login dev; buka sesi baru; isi seluruh item dev (boleh memakai beberapa item untuk uji); buat satu item `fail` + temuan P1.
3. Login HR; isi item HR; setujui/tolak temuan; verifikasi temuan; ubah item `fail` menjadi `pass`.
4. Pastikan tombol tanda tangan muncul hanya saat gate siap.
5. Dev tanda tangan (gambar); HR tanda tangan (upload).
6. Buka export Excel dan PDF; periksa status, catatan, temuan, tanda tangan, hash.
7. Coba edit item setelah completed → harus ditolak.
8. Reopen sebagai superadmin dengan alasan; pastikan tanda tangan dicabut dan sesi kembali `in_progress`.

- [ ] **Step 5: Perbarui dokumentasi**

`docs/commissioning-runbook.md` memuat:

- Urutan migrasi + seed.
- Cara memberi akses lewat User Management.
- Alur dev/HR, aturan gate, cara tanda tangan.
- cara export.
- cara reopen.
- Catatan bahwa tanda tangan internal, bukan PSrE.

Tambahkan tautan runbook di `docs/checklist-commissioning-core.md` dan `docs/status-board.md`.

- [ ] **Step 6: Commit**

```bash
git add docs/commissioning-runbook.md docs/checklist-commissioning-core.md docs/status-board.md
git commit -m "docs(commissioning): tambah runbook dan status fitur"
```

---

## Self-Review Notes

- Spec coverage: schema §9 → Task 1; RBAC §12 → Task 2; template §15 → Task 3; gate/snapshot §10 → Task 4; sesi/API §11 → Task 5; item §10.2/§11 → Task 6; findings §9.7/§11 → Task 7; signatures §9.8/§13.4 → Task 8; lifecycle §10.1 → Task 9; export §14 → Tasks 10–11; frontend §13 → Tasks 12–14; docs/acceptance §17 → Task 15.
- Type consistency: `SessionDetail.Sections[].Pages[].Items[]` dipakai konsisten di API, frontend, dan export.
- Review Focus tests: Task 6 (stale lock), Task 4/7/8 (gate), Task 8 (image validation/auth), Task 3/5 (snapshot), Task 10/11 (DRAFT export).
