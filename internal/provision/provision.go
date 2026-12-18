// Package provision menyiapkan database MySQL untuk instance/perusahaan baru:
// skema lengkap, full auth (roles, permissions, scopes, users), pengaturan
// dasar, dan konstanta. Aman dijalankan pada database kosong; database yang
// sudah berisi tabel ditolak kecuali Options.Reset bernilai true.
package provision

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"

	"hris/internal/config"
	"hris/internal/db"
)

//go:embed sql/schema.sql
var schemaSQL string

//go:embed sql/seed_auth.sql
var seedAuthSQL string

//go:embed sql/seed_basic.sql
var seedBasicSQL string

// Options mengatur perilaku provisioning.
type Options struct {
	// Reset menghapus database target terlebih dahulu bila sudah ada.
	Reset bool
}

// Result merangkum isi database setelah provisioning selesai.
type Result struct {
	Database         string
	Tables           int64
	Roles            int64
	Permissions      int64
	RolePermissions  int64
	Users            int64
	ModelHasRoles    int64
	PermissionScopes int64
	Settings         int64
	WorkPatternTypes int64
	Konstanta        int64
}

// Run menyiapkan database sesuai cfg.DSN. Database dibuat bila belum ada.
// Bila database sudah berisi tabel dan opts.Reset false, Run mengembalikan
// error tanpa mengubah apa pun.
func Run(ctx context.Context, cfg config.Config, opts Options) (Result, error) {
	parsed, err := mysql.ParseDSN(cfg.DSN)
	if err != nil {
		return Result{}, fmt.Errorf("DSN tidak valid: %w", err)
	}
	if strings.TrimSpace(parsed.DBName) == "" {
		return Result{}, errors.New("nama database kosong: isi DB_NAME di .env atau DATABASE_DSN")
	}
	dbName := parsed.DBName
	quotedDB := quoteIdent(dbName)

	if err := prepareDatabase(ctx, parsed, dbName, quotedDB, opts.Reset); err != nil {
		return Result{}, err
	}

	targetCfg, err := mysql.ParseDSN(cfg.DSN)
	if err != nil {
		return Result{}, fmt.Errorf("DSN target tidak valid: %w", err)
	}
	targetCfg.MultiStatements = true
	conn, err := sql.Open("mysql", targetCfg.FormatDSN())
	if err != nil {
		return Result{}, fmt.Errorf("buka database target: %w", err)
	}
	defer conn.Close()

	if err := conn.PingContext(ctx); err != nil {
		return Result{}, fmt.Errorf("ping database target: %w", err)
	}

	for _, step := range []struct {
		name string
		sql  string
	}{
		{"skema", schemaSQL},
		{"seed auth", seedAuthSQL},
		{"seed pengaturan dasar", seedBasicSQL},
	} {
		if _, err := conn.ExecContext(ctx, step.sql); err != nil {
			return Result{}, fmt.Errorf("terapkan %s: %w", step.name, err)
		}
	}

	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		return Result{}, fmt.Errorf("buka database untuk konstanta: %w", err)
	}
	if _, err := db.SeedKonstanta(gdb); err != nil {
		return Result{}, fmt.Errorf("seed konstanta: %w", err)
	}
	if sqlDB, err := gdb.DB(); err == nil {
		_ = sqlDB.Close()
	}

	res := Result{Database: dbName}
	queries := []struct {
		dest  *int64
		query string
	}{
		{&res.Tables, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'`},
		{&res.Roles, `SELECT COUNT(*) FROM roles`},
		{&res.Permissions, `SELECT COUNT(*) FROM permissions`},
		{&res.RolePermissions, `SELECT COUNT(*) FROM role_has_permissions`},
		{&res.Users, `SELECT COUNT(*) FROM users`},
		{&res.ModelHasRoles, `SELECT COUNT(*) FROM model_has_roles`},
		{&res.PermissionScopes, `SELECT COUNT(*) FROM permission_scopes`},
		{&res.Settings, `SELECT COUNT(*) FROM system_settings`},
		{&res.WorkPatternTypes, `SELECT COUNT(*) FROM sch_work_pattern_types WHERE deleted_at IS NULL`},
		{&res.Konstanta, `SELECT COUNT(*) FROM konstanta`},
	}
	for _, q := range queries {
		if err := count(ctx, conn, q.query, q.dest); err != nil {
			return Result{}, fmt.Errorf("hitung hasil: %w", err)
		}
	}
	return res, nil
}

func prepareDatabase(ctx context.Context, parsed *mysql.Config, dbName, quotedDB string, reset bool) error {
	adminCfg := *parsed
	adminCfg.DBName = ""
	adminCfg.MultiStatements = false
	admin, err := sql.Open("mysql", adminCfg.FormatDSN())
	if err != nil {
		return fmt.Errorf("buka koneksi admin: %w", err)
	}
	defer admin.Close()

	if err := admin.PingContext(ctx); err != nil {
		return fmt.Errorf("ping MySQL: %w", err)
	}

	if !reset {
		var tables int64
		if err := admin.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = ?`, dbName,
		).Scan(&tables); err != nil {
			return fmt.Errorf("cek database target: %w", err)
		}
		if tables > 0 {
			return fmt.Errorf("database %q sudah berisi %d tabel; gunakan -reset untuk menghapus dan membuat ulang", dbName, tables)
		}
	} else {
		if _, err := admin.ExecContext(ctx, "DROP DATABASE IF EXISTS "+quotedDB); err != nil {
			return fmt.Errorf("hapus database %s: %w", dbName, err)
		}
	}

	if _, err := admin.ExecContext(ctx,
		"CREATE DATABASE IF NOT EXISTS "+quotedDB+" CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci",
	); err != nil {
		return fmt.Errorf("buat database %s: %w", dbName, err)
	}
	return nil
}

func quoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func count(ctx context.Context, conn *sql.DB, query string, dest *int64) error {
	return conn.QueryRowContext(ctx, query).Scan(dest)
}
