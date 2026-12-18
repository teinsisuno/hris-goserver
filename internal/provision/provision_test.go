package provision

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"hris/internal/config"
)

func TestProvisionFreshDatabase(t *testing.T) {
	if os.Getenv("HRIS_PROVISION_IT") != "1" {
		t.Skip("set HRIS_PROVISION_IT=1 to run against MySQL")
	}

	base := config.Load()
	dbName := fmt.Sprintf("hris_provision_it_%d", time.Now().UnixNano())

	parsed, err := mysql.ParseDSN(base.DSN)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	parsed.DBName = dbName
	cfg := base
	cfg.DSN = parsed.FormatDSN()

	t.Cleanup(func() { dropTestDatabase(t, base, dbName) })

	ctx := context.Background()
	res, err := Run(ctx, cfg, Options{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	want := Result{
		Database:         dbName,
		Tables:           118,
		Roles:            8,
		Permissions:      199,
		RolePermissions:  590,
		Users:            7,
		ModelHasRoles:    7,
		PermissionScopes: 182,
		Settings:         7,
		WorkPatternTypes: 9,
		Konstanta:        46,
	}
	if res != want {
		t.Fatalf("result = %+v, want %+v", res, want)
	}

	if _, err := Run(ctx, cfg, Options{}); err == nil {
		t.Fatal("Run kedua tanpa -reset seharusnya ditolak karena database sudah berisi tabel")
	}

	res2, err := Run(ctx, cfg, Options{Reset: true})
	if err != nil {
		t.Fatalf("Run reset: %v", err)
	}
	if res2 != want {
		t.Fatalf("result reset = %+v, want %+v", res2, want)
	}
}

func dropTestDatabase(t *testing.T, base config.Config, dbName string) {
	t.Helper()
	parsed, err := mysql.ParseDSN(base.DSN)
	if err != nil {
		t.Fatalf("parse dsn cleanup: %v", err)
	}
	parsed.DBName = ""
	parsed.MultiStatements = false
	admin, err := sql.Open("mysql", parsed.FormatDSN())
	if err != nil {
		t.Fatalf("open admin: %v", err)
	}
	defer admin.Close()
	if _, err := admin.Exec("DROP DATABASE IF EXISTS `" + dbName + "`"); err != nil {
		t.Fatalf("drop %s: %v", dbName, err)
	}
}
