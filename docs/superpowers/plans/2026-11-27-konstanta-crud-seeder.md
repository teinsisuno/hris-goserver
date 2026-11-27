# Konstanta Sistem — CRUD dan Seeder Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Mengisi konstanta sistem secara otomatis saat aplikasi start dan memberi HR halaman CRUD untuk tujuh grup konstanta selain `shift_external_code`.

**Architecture:** Seeder idempoten (`INSERT IGNORE`, unique `(grup,kode)`) dipanggil dari `main` setelah ping DB. CRUD generik memakai registry grup di modul `misc` dengan peta pemakaian untuk penjaga hapus. Frontend baru "Konstanta Sistem" memakai API `/api/v1/konstanta/groups`, terpisah dari halaman kode shift yang sudah ada.

**Tech Stack:** Go 1.27, GORM/chi, MySQL 8, Vue 3 + Tailwind, komponen existing.

**Spec:** `docs/superpowers/specs/2026-11-27-konstanta-crud-seeder-design.md`

## Global Constraints

- Grup yang dikelola: `employment_status`, `termination_type`, `payroll_cycle`, `contract_type`, `contract_status`, `change_reason`, `salary_change_type`.
- `shift_external_code` **tidak** ikut seeder maupun halaman baru.
- Seeder hanya menambah baris yang belum ada; tidak pernah mengubah baris lama (label/urutan/warna HR tetap).
- Seeder harus aman dijalankan berulang dan oleh beberapa instance (unique `(grup,kode)`).
- `kode` immutable setelah dibuat; `label`, `urutan`, `warna`, `is_active` boleh diubah.
- Hapus hanya bila `usage.total == 0`; hitungan pemakaian memasukkan baris soft-delete.
- Kode: pola `^[A-Za-z0-9_-]+$`, maksimal 50, **tidak** diubah ke huruf besar.
- Label ≤ 100 karakter; `urutan` 0–9999; `warna` ∈ `primary|success|warning|danger|neutral|info` atau null (`info` ada karena data lama memakainya; `Badge` memetakannya ke primary).
- Izin lama: `view konstanta` (GET), `manage konstanta` (mutasi).
- Bentuk respons: snake_case; array kosong `[]`; error 422 `{message, errors}`; 404 `{message}`.
- Build wajib lulus: `go build ./...` dan `cd web && npm run build`.

## Review Focus

1. **Deploy pada DB yang sudah berisi konstanta** → tidak ada duplikat dan label hasil editan HR tidak tertimpa. Test: Task 1 (unit + gated).
2. **Seeder dijalankan dua kali** → run kedua menambah 0 baris. Test: Task 1 (gated).
3. **Mengubah `kode` lewat PUT** → 422, bukan diam-diam mengubah nilai yang dipakai data historis. Test: Task 2.
4. **Menghapus kode yang masih dipakai** (riwayat kerja, kontrak, gaji, terminasi) → 422 dengan jumlah pemakaian, baris tidak terhapus. Test: Task 2 (gated + unit peta pemakaian).
5. **Grup tak dikenal di URL** → 404 sebelum query apa pun; nama tabel/kolom hanya dari registry, tidak pernah dari input. Test: Task 2.
6. **Pengguna `view konstanta`** tidak melihat tombol tambah/ubah/hapus. Verifikasi: Task 3 (manual + build).

---

## File Structure

- `internal/db/konstanta_seed.go` (baru) — data 39 baris + `SeedKonstanta`.
- `internal/db/konstanta_seed_test.go` (baru) — validasi data seed.
- `internal/db/konstanta_seed_integration_test.go` (baru) — test gated idempotensi/non-overwrite.
- `cmd/hris/main.go` — panggil seeder setelah ping.
- `internal/modules/misc/konstanta_groups.go` (baru) — registry grup, validasi, handler CRUD, hitungan pemakaian.
- `internal/modules/misc/konstanta_groups_test.go` (baru) — test murni registry/validasi.
- `internal/modules/misc/module.go` — route baru.
- `web/src/Pages/Admin/Master/KonstantaSistem/Index.vue` (baru).
- `web/src/router/index.js` — route + permission.
- `web/src/Layouts/Admin/Sidebar.vue` — item menu.

---

### Task 1: Seeder konstanta idempoten

**Files:**
- Create: `internal/db/konstanta_seed.go`
- Create: `internal/db/konstanta_seed_test.go`
- Create: `internal/db/konstanta_seed_integration_test.go`
- Modify: `cmd/hris/main.go` (setelah `Ping`, sebelum `deps`)

**Interfaces:**
- Consumes: `gorm.DB`, `uuid` lewat SQL `UUID()`.
- Produces:
  - `type konstantaSeed struct { Grup, Kode, Label, Warna string; Urutan int }`
  - `var konstantaSeeds []konstantaSeed` (39 baris)
  - `func SeedKonstanta(gdb *gorm.DB) (int64, error)` — jumlah baris yang benar-benar ditambahkan.

- [ ] **Step 1: Write the failing unit test**

`internal/db/konstanta_seed_test.go`:

```go
package db

import "testing"

func TestKonstantaSeedsValid(t *testing.T) {
	want := map[string]int{
		"employment_status": 4, "termination_type": 6, "payroll_cycle": 3,
		"contract_type": 5, "contract_status": 5, "change_reason": 12,
		"salary_change_type": 4,
	}
	got := map[string]int{}
	seen := map[string]bool{}
	colors := map[string]bool{"primary": true, "success": true, "warning": true, "danger": true, "neutral": true, "info": true}
	for _, s := range konstantaSeeds {
		got[s.Grup]++
		key := s.Grup + "\x00" + s.Kode
		if seen[key] {
			t.Errorf("duplikat %s/%s", s.Grup, s.Kode)
		}
		seen[key] = true
		if s.Kode == "" || s.Label == "" || s.Urutan <= 0 || !colors[s.Warna] {
			t.Errorf("baris tidak valid: %+v", s)
		}
		if s.Grup == "shift_external_code" {
			t.Error("shift_external_code tidak boleh ikut seed")
		}
	}
	if len(konstantaSeeds) != 39 {
		t.Errorf("total = %d, want 39", len(konstantaSeeds))
	}
	for grup, n := range want {
		if got[grup] != n {
			t.Errorf("%s = %d, want %d", grup, got[grup], n)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/db -run TestKonstantaSeedsValid -v`
Expected: FAIL — `undefined: konstantaSeeds`.

- [ ] **Step 3: Implement the seed data and `SeedKonstanta`**

`internal/db/konstanta_seed.go` — data persis ini (39 baris):

| Grup | Kode | Label | Urutan | Warna |
|---|---|---|---|---|
| employment_status | permanent | Tetap | 10 | success |
| employment_status | contract | Kontrak | 20 | warning |
| employment_status | utusan | Utusan | 30 | info |
| employment_status | magang | Magang | 40 | neutral |
| termination_type | resign | Resign | 10 | neutral |
| termination_type | retirement | Pensiun | 20 | info |
| termination_type | fired | PHK | 30 | danger |
| termination_type | contract_end | Habis Kontrak | 40 | warning |
| termination_type | death | Meninggal | 50 | neutral |
| termination_type | other | Lainnya | 60 | neutral |
| payroll_cycle | monthly | Bulanan | 10 | primary |
| payroll_cycle | weekly | Mingguan | 20 | info |
| payroll_cycle | daily | Harian | 30 | warning |
| contract_type | pkwt | PKWT | 10 | warning |
| contract_type | pkwtt | PKWTT | 20 | success |
| contract_type | harian_lepas | Harian Lepas | 30 | info |
| contract_type | freelance | Freelance | 40 | neutral |
| contract_type | alih_daya | Alih Daya | 50 | neutral |
| contract_status | draft | Draft | 10 | neutral |
| contract_status | active | Aktif | 20 | success |
| contract_status | expiring_soon | Segera Berakhir | 30 | warning |
| contract_status | expired | Berakhir | 40 | danger |
| contract_status | terminated | Dihentikan | 50 | neutral |
| change_reason | initial | Penempatan Awal | 10 | primary |
| change_reason | transfer | Mutasi | 20 | info |
| change_reason | appointment | Pengangkatan | 25 | success |
| change_reason | promotion | Promosi | 30 | success |
| change_reason | demotion | Demosi | 40 | warning |
| change_reason | rotation | Rotasi | 50 | info |
| change_reason | restructuring | Restrukturisasi | 60 | warning |
| change_reason | suspended | Skorsing | 70 | warning |
| change_reason | unpaid_leave | Cuti Tanpa Gaji | 80 | info |
| change_reason | idle | Idle | 90 | neutral |
| change_reason | rehire | Rekrut Ulang | 100 | primary |
| change_reason | no_status | Tanpa Status | 110 | neutral |
| salary_change_type | initial | Gaji Awal | 10 | primary |
| salary_change_type | adjustment | Penyesuaian | 20 | info |
| salary_change_type | increase | Kenaikan Gaji | 30 | success |
| salary_change_type | decrease | Penurunan Gaji | 40 | warning |

Catatan: beberapa baris sumber memakai warna `info` (mis. `employment_status.utusan`). Seeder menyalin apa adanya dan halaman baru menyediakan `info` sebagai pilihan, karena `Badge` sudah memetakannya ke primary.

`SeedKonstanta`:

```go
func SeedKonstanta(gdb *gorm.DB) (int64, error) {
	var inserted int64
	err := gdb.Transaction(func(tx *gorm.DB) error {
		for _, s := range konstantaSeeds {
			res := tx.Exec(`INSERT IGNORE INTO konstanta
				(uuid, grup, kode, parent_kode, label, urutan, warna, is_active, created_at, updated_at)
				VALUES (UUID(), ?, ?, NULL, ?, ?, ?, 1, NOW(), NOW())`,
				s.Grup, s.Kode, s.Label, s.Urutan, s.Warna)
			if res.Error != nil {
				return res.Error
			}
			inserted += res.RowsAffected
		}
		return nil
	})
	return inserted, err
}
```

- [ ] **Step 4: Run the unit test to verify it passes**

Run: `go test ./internal/db -run TestKonstantaSeedsValid -v`
Expected: PASS.

- [ ] **Step 5: Write the failing gated integration test**

`internal/db/konstanta_seed_integration_test.go`:

```go
package db

import (
	"os"
	"testing"

	"hris/internal/config"
)

func TestSeedKonstantaIdempotentAndNonOverwrite(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	// Hapus satu grup, lalu seed harus mengisinya kembali.
	if err := tx.Exec("DELETE FROM konstanta WHERE grup = 'salary_change_type'").Error; err != nil {
		t.Fatalf("delete: %v", err)
	}
	n, err := SeedKonstanta(tx)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if n != 4 {
		t.Errorf("inserted = %d, want 4", n)
	}
	var count int64
	tx.Table("konstanta").Where("grup = ?", "salary_change_type").Count(&count)
	if count != 4 {
		t.Errorf("rows = %d, want 4", count)
	}

	// Run kedua tidak menambah apa pun.
	n, err = SeedKonstanta(tx)
	if err != nil {
		t.Fatalf("seed kedua: %v", err)
	}
	if n != 0 {
		t.Errorf("inserted kedua = %d, want 0", n)
	}

	// Label yang sudah diedit tidak ditimpa.
	if err := tx.Exec("UPDATE konstanta SET label = 'ZZ HR EDIT' WHERE grup = 'employment_status' AND kode = 'permanent'").Error; err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := SeedKonstanta(tx); err != nil {
		t.Fatalf("seed ketiga: %v", err)
	}
	var label string
	tx.Raw("SELECT label FROM konstanta WHERE grup = 'employment_status' AND kode = 'permanent'").Scan(&label)
	if label != "ZZ HR EDIT" {
		t.Errorf("label = %q, ingin tetap 'ZZ HR EDIT'", label)
	}
}
```

- [ ] **Step 6: Run the gated test to verify it passes**

Run: `HRIS_EMP_IT=1 go test ./internal/db -run TestSeedKonstantaIdempotentAndNonOverwrite -v`
Expected: PASS (semua perubahan di-rollback).

- [ ] **Step 7: Wire the seeder into startup**

Di `cmd/hris/main.go`, setelah `sqlDB.Ping()` berhasil dan sebelum `deps := ...`:

```go
inserted, err := db.SeedKonstanta(gdb)
if err != nil {
	log.Fatalf("seed konstanta: %v", err)
}
if inserted > 0 {
	log.Printf("konstanta: %d baris awal ditambahkan", inserted)
}
```

- [ ] **Step 8: Build and run all Task 1 tests**

Run: `go build ./... && go test ./internal/db -run TestKonstantaSeedsValid -v && HRIS_EMP_IT=1 go test ./internal/db -run TestSeedKonstantaIdempotentAndNonOverwrite -v`
Expected: PASS semua.

- [ ] **Step 9: Commit**

```bash
git add internal/db/konstanta_seed.go internal/db/konstanta_seed_test.go internal/db/konstanta_seed_integration_test.go cmd/hris/main.go
git commit -m "feat(konstanta): seeder idempoten saat startup"
```

---

### Task 2: Registry grup dan API CRUD

**Files:**
- Create: `internal/modules/misc/konstanta_groups.go`
- Create: `internal/modules/misc/konstanta_groups_test.go`
- Modify: `internal/modules/misc/module.go:66-79`

**Interfaces:**
- Consumes: `handler.deps.DB`, `httpx`, `auth.UserFrom`, `uuidV4`, `decodeJSON`, `fail`, `idParam`, `nullStr`, `nowTime` (semua sudah ada di paket `misc`).
- Produces:
  - `type konstantaUsage struct { Table, Field, Label string }`
  - `type konstantaGroup struct { Key, Label, Description string; Usage []konstantaUsage }`
  - `var konstantaGroups []konstantaGroup`
  - `func findKonstantaGroup(key string) *konstantaGroup`
  - `func validKonstantaKode(kode string) bool`
  - `type konstantaInput struct { Kode, Label string; Urutan *int64; Warna *string; IsActive *bool }`
  - `func validateKonstantaInput(in *konstantaInput) map[string][]string`
  - Handler: `konstantaGroupsIndex`, `konstantaGroupRows`, `konstantaGroupStore`, `konstantaGroupUpdate`, `konstantaGroupDestroy`
  - Pada UPDATE, handler mengisi `in.Kode` dari baris tersimpan lebih dulu (bila body tidak mengirim kode), baru membandingkan bila body mengirim kode berbeda.

- [ ] **Step 1: Write the failing unit tests**

`internal/modules/misc/konstanta_groups_test.go`:

```go
package misc

import "testing"

func TestKonstantaGroupsRegistry(t *testing.T) {
	want := []string{
		"employment_status", "termination_type", "payroll_cycle",
		"contract_type", "contract_status", "change_reason", "salary_change_type",
	}
	if len(konstantaGroups) != len(want) {
		t.Fatalf("grup = %d", len(konstantaGroups))
	}
	for i, key := range want {
		g := findKonstantaGroup(key)
		if g == nil || g.Key != key {
			t.Errorf("grup %s tidak ditemukan", key)
		}
		if len(konstantaGroups[i].Usage) == 0 {
			t.Errorf("%s tidak punya peta pemakaian", key)
		}
	}
	if findKonstantaGroup("shift_external_code") != nil {
		t.Error("shift_external_code tidak boleh ada di registry")
	}
	if findKonstantaGroup("nope") != nil {
		t.Error("grup tak dikenal harus nil")
	}
}

func TestValidKonstantaKode(t *testing.T) {
	for _, ok := range []string{"permanent", "contract_end", "PKWT-1", "a_b"} {
		if !validKonstantaKode(ok) {
			t.Errorf("%q harus valid", ok)
		}
	}
	for _, bad := range []string{"", "a b", "a.b", "x/y", strings.Repeat("a", 51)} {
		if validKonstantaKode(bad) {
			t.Errorf("%q harus ditolak", bad)
		}
	}
}

func TestValidateKonstantaInput(t *testing.T) {
	urutan := func(v int64) *int64 { return &v }
	str := func(v string) *string { return &v }
	base := func() *konstantaInput {
		return &konstantaInput{Kode: "new_code", Label: "Nama", Urutan: urutan(10)}
	}
	if errs := validateKonstantaInput(base()); len(errs) != 0 {
		t.Errorf("valid = %v", errs)
	}
	bad := base()
	bad.Label = strings.Repeat("x", 101)
	if errs := validateKonstantaInput(bad); errs["label"] == nil {
		t.Error("label 101 harus ditolak")
	}
	bad = base()
	bad.Urutan = urutan(10000)
	if errs := validateKonstantaInput(bad); errs["urutan"] == nil {
		t.Error("urutan 10000 harus ditolak")
	}
	bad = base()
	bad.Warna = str("pink")
	if errs := validateKonstantaInput(bad); errs["warna"] == nil {
		t.Error("warna pink harus ditolak")
	}
}
```

Tambahkan import `strings`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/misc -run 'TestKonstantaGroups|TestValidKonstantaKode|TestValidateKonstantaInput' -v`
Expected: FAIL — `undefined: konstantaGroups`.

- [ ] **Step 3: Implement registry, validation, usage, and handlers**

`konstanta_groups.go`:

- Registry persis tujuh grup dari spec §7.1 dengan peta `Usage` (tabel + kolom). Tabel/kolom **hanya** dari registry; jangan pernah memakai input URL untuk SQL.
- `konstantaInput`:
  ```go
  type konstantaInput struct {
      Kode      string
      Label     string
      Urutan    *int64
      Warna     *string
      IsActive  *bool
  }
  ```
  Parse body dengan `map[string]json.RawMessage` seperti `parseShiftCodeBody` (kode/label string; urutan int; warna *string; is_active *bool). `Kode` di-`TrimSpace` tanpa mengubah huruf.
- `validateKonstantaInput`: kode wajib + `validKonstantaKode` (pola dan panjang ≤ 50); label wajib ≤100 rune; urutan 0–9999 bila ada; warna hanya enam nilai (`primary|success|warning|danger|neutral|info`) bila ada.
- Handler mengambil grup dari `chi.URLParam(r, "grup")`; 404 sebelum query bila `findKonstantaGroup` nil.
- `konstantaUsageCounts(g, kode) []httpx.H` → `[{label, count}]` dengan `SELECT COUNT(*) FROM <table> WHERE <field> = ?` (nilai dari registry, aman).
- `konstantaGroupRows`: 404 bila grup tak dikenal; ambil baris `ORDER BY urutan, id`; tiap baris menyertakan `usage: {total, by: [...]}`; respons `{data:{group:{key,label,description}, rows:[...]}}`.
- `konstantaGroupStore`: 404 grup; validasi; unik `(grup,kode)` (SELECT COUNT); urutan default `MAX(urutan)+10`; INSERT (`uuidV4`, `parent_kode NULL`, `is_active` default true, `created_by/updated_by` dari `auth.UserFrom`); 201 `{data: row}`.
- `konstantaGroupUpdate`: 404 grup/baris; bila `kode` dikirim dan berbeda → 422 `{"kode": ["Kode tidak bisa diubah setelah dibuat..."]}`; update label/urutan/warna/is_active; 200 `{data: row}`.
- `konstantaGroupDestroy`: 404 grup/baris; hitung usage total; >0 → 422 dengan pesan menyebut jumlah; 0 → DELETE; `{message}`.
- `konstantaGroupsIndex`: daftar grup + jumlah baris per grup; `{data:[{key,label,description,total}]}`.

`module.go` — tambahkan ke grup izin `view konstanta`:

```go
r.Get("/api/v1/konstanta/groups", h.konstantaGroupsIndex)
r.Get("/api/v1/konstanta/groups/{grup}", h.konstantaGroupRows)
```

dan ke grup izin `manage konstanta`:

```go
r.Post("/api/v1/konstanta/groups/{grup}", h.konstantaGroupStore)
r.Put("/api/v1/konstanta/groups/{grup}/{id}", h.konstantaGroupUpdate)
r.Delete("/api/v1/konstanta/groups/{grup}/{id}", h.konstantaGroupDestroy)
```

- [ ] **Step 4: Run unit tests to verify they pass**

Run: `go test ./internal/modules/misc -run 'TestKonstantaGroups|TestValidKonstantaKode|TestValidateKonstantaInput' -v`
Expected: PASS.

- [ ] **Step 5: Build and check routes compile**

Run: `go build ./...`
Expected: exit 0.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/misc/konstanta_groups.go internal/modules/misc/konstanta_groups_test.go internal/modules/misc/module.go
git commit -m "feat(konstanta): API CRUD grup konstanta sistem"
```

---

### Task 3: Halaman Konstanta Sistem

**Files:**
- Create: `web/src/Pages/Admin/Master/KonstantaSistem/Index.vue`
- Modify: `web/src/router/index.js` (import, route, permission map)
- Modify: `web/src/Layouts/Admin/Sidebar.vue`

**Interfaces:**
- Consumes: `GET /api/v1/konstanta/groups`, `GET /api/v1/konstanta/groups/{grup}`, `POST`, `PUT`, `DELETE` pada grup yang sama.
- Produces: route `/admin/master/konstanta-sistem` (name `master.konstanta-sistem`).

- [ ] **Step 1: Register route, permission, and sidebar item**

Di `web/src/router/index.js`:

```js
const KonstantaSistemIndex = () => import('../Pages/Admin/Master/KonstantaSistem/Index.vue')
```

setelah import `KonstantaIndex`, route setelah `master/konstanta`:

```js
{ path: 'master/konstanta-sistem', name: 'master.konstanta-sistem', component: KonstantaSistemIndex, meta: { title: 'Konstanta Sistem' } },
```

dan peta permission:

```js
'master.konstanta-sistem': { permission: 'view konstanta' },
```

Di `web/src/Layouts/Admin/Sidebar.vue`, setelah item Konstanta:

```js
{ title: 'Konstanta Sistem', icon: 'bx bx-list-check', route: '/admin/master/konstanta-sistem', permission: 'view konstanta' },
```

- [ ] **Step 2: Build the page**

`Index.vue` memakai pola halaman Konstanta kode shift:

- Import `usePermissionStore` dari `../../../Stores/permission` (pola `Import.vue`), lalu `const permission = usePermissionStore()`; tombol mutasi memakai `v-if="permission.can('manage konstanta')"`.
- State: `groups`, `group` (key terpilih), `rows`, `loading`, `search`, `form`, `errors`, `editingId`, `showForm`, `hapusTarget`, `saving`.
- `muatGrup()` → `GET /api/v1/konstanta/groups`; pilih grup pertama bila belum ada.
- `muatBaris()` → `GET /api/v1/konstanta/groups/${group}`; isi `rows`, header grup.
- Tab grup: tombol per grup dengan label + jumlah; klik memuat baris.
- Tabel: Kode, Nama, Urutan, Dipakai (`usage.total`), Status (`Badge`), Aksi (Ubah/Hapus; hanya `permission.can('manage konstanta')`).
- Tambah/Ubah modal:
  - Tambah: Kode (TextInput), Nama (TextInput), Urutan (number), Warna (SelectInput enam nilai, termasuk `info`), Aktif (checkbox).
  - Ubah: Kode ditampilkan sebagai teks read-only (tidak dikirim atau dikirim sama), field lain bisa diubah.
  - Simpan: `POST` atau `PUT`; 422 → isi `errors` dan tampilkan `message`.
- Hapus: `ConfirmDialog`; `DELETE`; tampilkan pesan server bila 422 (dipakai).
- Pencarian lokal pada kode/nama; baris nonaktif diredupkan.
- Empty/loading state sederhana; `onMounted` memuat grup.

- [ ] **Step 3: Verify the frontend builds**

Run: `cd web && npm run build`
Expected: exit 0, "built in …".

- [ ] **Step 4: Manual API verification**

Jalankan server uji (port 8199) dan verifikasi:

```bash
go build -o /tmp/hris-konstanta.exe ./cmd/hris
APP_PORT=8199 /tmp/hris-konstanta.exe
```

Di shell lain:

```bash
TOKEN=$(curl -s -X POST localhost:8199/api/login -H "Content-Type: application/json" \
  -d '{"email":"superadmin@uranop.com","password":"PassTersulit2026"}' | python -c "import sys,json;print(json.load(sys.stdin)['token'])")
curl -s localhost:8199/api/v1/konstanta/groups -H "Authorization: Bearer $TOKEN"
curl -s localhost:8199/api/v1/konstanta/groups/employment_status -H "Authorization: Bearer $TOKEN"
curl -s -X POST localhost:8199/api/v1/konstanta/groups/employment_status \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"kode":"zz_test","label":"ZZ Test","urutan":999,"warna":"neutral","is_active":true}'
```

Expected: grup berisi 7 item; baris `employment_status` memuat `permanent/contract/utusan/magang`; POST membuat `zz_test`. Lalu ubah label, coba ubah `kode` (harus 422), hapus `zz_test` (harus sukses), dan coba hapus `employment_status/permanent` (harus 422 karena dipakai). Hentikan server setelah selesai.

- [ ] **Step 5: Manual UI verification**

Buka `/admin/master/konstanta-sistem`: tab 7 grup, tabel terisi, tambah/ubah/hapus bekerja. Pastikan halaman Konstanta (kode shift) lama tetap berjalan. Untuk gating tombol, periksa `v-if="permission.can('manage konstanta')"` pada tombol mutasi; bila tersedia kredensial role view-only, login dan pastikan tombol tidak muncul.

- [ ] **Step 6: Commit**

```bash
git add web/src/Pages/Admin/Master/KonstantaSistem/Index.vue web/src/router/index.js web/src/Layouts/Admin/Sidebar.vue
git commit -m "feat(konstanta): halaman konstanta sistem"
```

---

## Self-Review Notes

- Cakupan spec: §7.1 (Task 2), §7.2 (Task 2), §7.3 (Task 1), §7.4 (Task 3), §7.5 (semua task).
- Nama konsisten: `SeedKonstanta` (Task 1) dipanggil `main`; `konstantaGroups`/`findKonstantaGroup` (Task 2) dipakai handler; API path sama di Task 2 dan Task 3.
- Review Focus: 1–2 (Task 1), 3–5 (Task 2), 6 (Task 3).
- Data seed diverifikasi terhadap `hris_go.konstanta`: 39 baris, 7 grup, warna mengikuti DB (termasuk `utusan` = `info`).
