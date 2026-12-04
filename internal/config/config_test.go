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

func TestLoadUsesCustomHostAndPort(t *testing.T) {
	resetDBEnv(t)
	t.Setenv("DB_HOST", "10.0.0.9")
	t.Setenv("DB_PORT", "3307")

	cfg := mustParseDSN(t, Load().DSN)
	if cfg.Addr != "10.0.0.9:3307" {
		t.Fatalf("addr = %q, mau 10.0.0.9:3307", cfg.Addr)
	}
}

func TestLoadWrapsIPv6Host(t *testing.T) {
	resetDBEnv(t)
	t.Setenv("DB_HOST", "::1")
	t.Setenv("DB_PORT", "3307")

	cfg := mustParseDSN(t, Load().DSN)
	if cfg.Addr != "[::1]:3307" {
		t.Fatalf("addr = %q, mau [::1]:3307", cfg.Addr)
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
