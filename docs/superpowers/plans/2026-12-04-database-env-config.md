# Konfigurasi Database dari .env — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Database dapat diganti lewat field terpisah `DB_HOST`/`DB_PORT`/`DB_NAME`/`DB_USER`/`DB_PASSWORD` di `.env`, dengan `DATABASE_DSN` tetap didukung sebagai override.

**Architecture:** `config.Load()` menyusun DSN dari variabel `DB_*` memakai `mysql.Config.FormatDSN()` (driver MySQL) agar nilai dengan karakter khusus aman. Bila `DATABASE_DSN` tidak kosong, nilainya dipakai apa adanya sebagai kompatibilitas mundur.

**Tech Stack:** Go 1.27, `github.com/go-sql-driver/mysql` (sudah ada di module graph via GORM), GORM MySQL.

**Spec:** `docs/superpowers/specs/2026-12-04-database-env-config-design.md`

## Global Constraints

- Hanya MySQL; tidak ada pemilihan engine database.
- `DATABASE_DSN` yang tidak kosong **menimpa** DSN hasil susunan `DB_*`.
- Default: `DB_HOST=127.0.0.1`, `DB_PORT=3306`, `DB_NAME=hris_go`, `DB_USER=root`, `DB_PASSWORD=` (kosong).
- Parameter koneksi dipertahankan persis: `charset=utf8mb4`, `parseTime=true`, `loc=Local`.
- `DB_HOST` hanya berisi host (port ada di `DB_PORT`); nilai lain gagal saat koneksi, bukan diam-diam pindah DB.
- `.env` gitignored — jangan pernah `git add .env`.
- Tidak mengubah `start.bat`, `stop.bat`, `update.bat`, atau `scripts/*.bat`.

## Review Focus

1. User/password mengandung `@`, `:`, atau `/` → DSN tetap ter-parse dan nilai utuh.
2. `DB_NAME` ber-hyphen (`hris-krj`) → DSN benar (nama DB di-escape, bukan rusak).
3. `DATABASE_DSN` terisi bersamaan dengan `DB_*` → DSN penuh menang.
4. Hanya sebagian `DB_*` diisi → sisanya memakai default, bukan string kosong.
5. Nilai berkutip di `.env` (`DB_NAME="hris-krj"`) → tanda kutip dibuang oleh loader.

---

### Task 1: Susun DSN dari field `DB_*`

**Files:**
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go` (create)
- Modify: `go.mod`, `go.sum` (hasil `go mod tidy`)

**Interfaces:**
- Consumes: `env(key, fallback)` dan `loadDotEnv(path)` yang sudah ada di `internal/config/config.go`.
- Produces: `func buildDSN() string` (unexported) dan `Config.DSN` yang kini berisi hasil override `DATABASE_DSN` atau susunan `DB_*`. Tidak ada perubahan tipe/pemanggil `Config`.

- [ ] **Step 1: Tulis test yang gagal**

Create `internal/config/config_test.go`:

```go
package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func resetDBEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"DATABASE_DSN", "DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD",
	} {
		t.Setenv(key, "")
	}
}

func mustParseDSN(t *testing.T, dsn string) *mysql.Config {
	t.Helper()
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("ParseDSN(%q) error: %v", dsn, err)
	}
	return cfg
}

func TestLoadDefaults(t *testing.T) {
	resetDBEnv(t)

	cfg := mustParseDSN(t, Load().DSN)
	if cfg.User != "root" || cfg.Passwd != "" {
		t.Fatalf("kredensial = %q/%q, mau root/(kosong)", cfg.User, cfg.Passwd)
	}
	if cfg.Addr != "127.0.0.1:3306" {
		t.Fatalf("addr = %q, mau 127.0.0.1:3306", cfg.Addr)
	}
	if cfg.DBName != "hris_go" {
		t.Fatalf("db = %q, mau hris_go", cfg.DBName)
	}
	if !cfg.ParseTime || cfg.Params["charset"] != "utf8mb4" || cfg.Loc != time.Local {
		t.Fatalf("params = %+v loc=%v, mau parseTime=true charset=utf8mb4 loc=Local",
			cfg.Params, cfg.Loc)
	}
}

func TestLoadFillsMissingFieldsWithDefaults(t *testing.T) {
	resetDBEnv(t)
	t.Setenv("DB_NAME", "hris-krj")

	cfg := mustParseDSN(t, Load().DSN)
	if cfg.DBName != "hris-krj" {
		t.Fatalf("db = %q, mau hris-krj", cfg.DBName)
	}
	if cfg.User != "root" || cfg.Addr != "127.0.0.1:3306" {
		t.Fatalf("field lain = %q@%q, mau root@127.0.0.1:3306", cfg.User, cfg.Addr)
	}
}

func TestDatabaseDSNOverridesDBFields(t *testing.T) {
	resetDBEnv(t)
	t.Setenv("DB_NAME", "diabaikan")
	const full = "app:secret@tcp(10.0.0.5:3307)/lain?charset=utf8mb4&parseTime=True&loc=Local"
	t.Setenv("DATABASE_DSN", full)

	if got := Load().DSN; got != full {
		t.Fatalf("DSN = %q, mau DATABASE_DSN dipakai apa adanya", got)
	}
}

func TestDSNHandlesSpecialCredentialsAndHyphenatedName(t *testing.T) {
	resetDBEnv(t)
	t.Setenv("DB_USER", "app@corp")
	t.Setenv("DB_PASSWORD", "p@ss:/word")
	t.Setenv("DB_NAME", "hris-krj")

	cfg := mustParseDSN(t, Load().DSN)
	if cfg.User != "app@corp" || cfg.Passwd != "p@ss:/word" {
		t.Fatalf("kredensial = %q/%q, mau app@corp/p@ss:/word", cfg.User, cfg.Passwd)
	}
	if cfg.DBName != "hris-krj" {
		t.Fatalf("db = %q, mau hris-krj", cfg.DBName)
	}
}

func TestLoadDotEnvStripsQuotes(t *testing.T) {
	for _, key := range []string{"DB_NAME", "DB_PASSWORD", "DB_PORT"} {
		t.Setenv(key, "")
	}
	path := filepath.Join(t.TempDir(), ".env")
	body := "# komentar\nDB_NAME=\"hris-krj\"\nDB_PASSWORD='p@ss'\nDB_PORT=3307\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	loadDotEnv(path)

	if got := os.Getenv("DB_NAME"); got != "hris-krj" {
		t.Fatalf("DB_NAME = %q, mau hris-krj", got)
	}
	if got := os.Getenv("DB_PASSWORD"); got != "p@ss" {
		t.Fatalf("DB_PASSWORD = %q, mau p@ss", got)
	}
	if got := os.Getenv("DB_PORT"); got != "3307" {
		t.Fatalf("DB_PORT = %q, mau 3307", got)
	}
}
```

- [ ] **Step 2: Jalankan test, pastikan gagal**

Run: `go test ./internal/config -run 'TestLoad|TestDatabaseDSN|TestDSN' -v`

Expected: FAIL — beberapa test gagal karena `Load().DSN` masih selalu default `hris_go`, mis. `TestLoadFillsMissingFieldsWithDefaults` melaporkan `db = "hris_go", mau hris-krj`.

- [ ] **Step 3: Implementasikan `buildDSN()` dan ubah `Load()`**

Di `internal/config/config.go`:

- Tambah import `net` dan `github.com/go-sql-driver/mysql`.
- Tambah:

```go
func buildDSN() string
```

  - Basis `cfg := mysql.NewConfig()` (default `AllowNativePasswords`, dll. ikut).
  - `cfg.User = env("DB_USER", "root")`
  - `cfg.Passwd = env("DB_PASSWORD", "")`
  - `cfg.Net = "tcp"`
  - `cfg.Addr = net.JoinHostPort(env("DB_HOST", "127.0.0.1"), env("DB_PORT", "3306"))`
  - `cfg.DBName = env("DB_NAME", "hris_go")`
  - `cfg.ParseTime = true`
  - `cfg.Params = map[string]string{"charset": "utf8mb4", "loc": "Local"}`
  - `return cfg.FormatDSN()`

- Ubah field di `Load()` menjadi `DSN: env("DATABASE_DSN", buildDSN()),`.

- [ ] **Step 4: Rapikan modul**

Run: `go mod tidy`

Expected: `github.com/go-sql-driver/mysql` pindah dari blok `// indirect` ke require langsung; tidak ada error.

- [ ] **Step 5: Jalankan test, pastikan lulus**

Run: `go test ./internal/config -v` lalu `go vet ./internal/config`

Expected: semua test PASS, `go vet` tanpa output.

- [ ] **Step 6: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go go.mod go.sum
git commit -m "feat(config): susun DSN database dari DB_* di .env"
```

---

### Task 2: Terapkan ke `.env` lokal dan dokumentasi

**Files:**
- Modify: `.env` (lokal, gitignored — jangan di-commit)
- Modify: `README.md`
- Modify: `docs/multi-instance.md`

**Interfaces:**
- Consumes: `config.Load()` dari Task 1 (`DB_*` + `DATABASE_DSN` override).
- Produces: tidak ada API baru.

- [ ] **Step 1: Ubah `.env` lokal ke bentuk field terpisah**

Isi `.env` menjadi (nilai mengikuti isi sekarang):

```env
APP_PORT=8090
APP_ENV=local
APP_TIMEZONE=Asia/Jakarta
DB_HOST=127.0.0.1
DB_PORT=3306
DB_NAME=hris_go
DB_USER=root
DB_PASSWORD=
# Opsional - DSN penuh menimpa DB_* di atas:
# DATABASE_DSN=root:@tcp(127.0.0.1:3306)/hris_go?charset=utf8mb4&parseTime=True&loc=Local
WEB_DIR=./web/dist
STORAGE_DIR=C:/laragon/www/kusmajalengka2.megakomsel.com/storage/app/public
```

- [ ] **Step 2: Perbarui `README.md`**

- Di bagian "Menjalankan", setelah paragraf `.env` per klon, tambahkan:

```markdown
Database diatur lewat `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, dan `DB_PASSWORD` di
`.env`; server perlu di-restart setelah mengubahnya. `DATABASE_DSN` (DSN penuh) tetap
didukung dan menimpa field-field itu.
```

- Ubah rujukan di bagian "Update dari repo" dari `DATABASE_DSN` di `.env` menjadi
  `DB_*`/`DATABASE_DSN` di `.env`.

- [ ] **Step 3: Perbarui `docs/multi-instance.md`**

Ganti isi blok `.env` contoh (baris `DATABASE_DSN=...`) menjadi:

```env
DB_HOST=127.0.0.1
DB_PORT=3306
DB_NAME=hris-<nama>
DB_USER=root
DB_PASSWORD=<password-root-mysql>
# Opsional - menimpa DB_* di atas:
# DATABASE_DSN=root:<password-root-mysql>@tcp(127.0.0.1:3306)/hris-<nama>?charset=utf8mb4&parseTime=True&loc=Local
```

- [ ] **Step 4: Verifikasi**

Run: `go test ./internal/config` dan `go build -o hris.exe ./cmd/hris`

Expected: test PASS dan build sukses.

Run dari root repo (MySQL harus hidup): `go run ./cmd/routedump > $null; $LASTEXITCODE`

Expected: `0` — artinya DSN hasil susunan dari `.env` nyata berhasil terhubung. Bila MySQL
mati, catat itu dan lewati langkah ini (bukan kegagalan kode).

- [ ] **Step 5: Commit dokumentasi**

```bash
git add README.md docs/multi-instance.md docs/superpowers/specs/2026-12-04-database-env-config-design.md docs/superpowers/plans/2026-12-04-database-env-config.md
git commit -m "docs(config): dokumentasikan pengaturan database lewat DB_* di .env"
```
