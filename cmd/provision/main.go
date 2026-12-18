// Command provision menyiapkan database MySQL untuk instance/perusahaan baru
// dari repo yang baru di-clone: skema lengkap, full auth, pengaturan dasar,
// dan konstanta. Konfigurasi database dibaca dari .env di root repo.
//
// Jalankan dari root repo:
//
//	go run ./cmd/provision          # database target harus kosong
//	go run ./cmd/provision -reset   # hapus database target lalu buat ulang
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"hris/internal/config"
	"hris/internal/provision"
)

func main() {
	reset := flag.Bool("reset", false, "hapus database target lalu buat ulang dari nol (destruktif)")
	flag.Parse()

	cfg := config.Load()
	res, err := provision.Run(context.Background(), cfg, provision.Options{Reset: *reset})
	if err != nil {
		log.Fatalf("provision: %v", err)
	}

	fmt.Printf("Database %s siap dipakai:\n", res.Database)
	fmt.Printf("  tabel              : %d\n", res.Tables)
	fmt.Printf("  roles              : %d\n", res.Roles)
	fmt.Printf("  permissions        : %d\n", res.Permissions)
	fmt.Printf("  role permissions   : %d\n", res.RolePermissions)
	fmt.Printf("  users              : %d\n", res.Users)
	fmt.Printf("  user roles         : %d\n", res.ModelHasRoles)
	fmt.Printf("  permission scopes  : %d\n", res.PermissionScopes)
	fmt.Printf("  system settings    : %d\n", res.Settings)
	fmt.Printf("  work pattern types : %d\n", res.WorkPatternTypes)
	fmt.Printf("  konstanta          : %d\n", res.Konstanta)
}
