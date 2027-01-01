package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hris/internal/auth"
	"hris/internal/buildinfo"
	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	"hris/internal/modules/supervisor"
	"hris/internal/provision"
	"hris/internal/router"
	"hris/internal/updater"
)

func main() {
	// Subcommand provisioning untuk instalasi baru / installer:
	//   hris.exe provision
	//   hris.exe provision -reset
	if len(os.Args) > 1 && os.Args[1] == "provision" {
		os.Exit(runProvision(os.Args[2:]))
	}

	cfg := config.Load()

	if loc, err := time.LoadLocation(cfg.Timezone); err == nil {
		time.Local = loc
	}

	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		log.Fatalf("database pool: %v", err)
	}
	if err := sqlDB.Ping(); err != nil {
		log.Fatalf("database ping: %v", err)
	}

	inserted, err := db.SeedKonstanta(gdb)
	if err != nil {
		log.Fatalf("seed konstanta: %v", err)
	}
	if inserted > 0 {
		log.Printf("konstanta: %d baris awal ditambahkan", inserted)
	}

	if ok, err := db.RosterUniqueIndexPresent(gdb); err != nil {
		log.Printf("peringatan: gagal memeriksa unique index roster: %v", err)
	} else if !ok {
		log.Printf("PERINGATAN: unique index sch_employee_shift_rosters_unique (employee_id, date) belum ada; " +
			"update roster akan membuat baris duplikat. Jalankan scripts/2026-12-15-roster-dedupe-unique.sql.")
	}

	restartCh := make(chan struct{}, 1)
	upd := updater.New(updater.Options{
		Enabled:        cfg.UpdateEnabled,
		ServerURL:      cfg.UpdateServerURL,
		AppSlug:        cfg.UpdateAppSlug,
		Platform:       cfg.UpdatePlatform,
		APIKey:         cfg.UpdateAPIKey,
		CurrentVersion: buildinfo.Version,
		Interval:       time.Duration(cfg.UpdateCheckIntervalHours) * time.Hour,
		StagingDir:     cfg.UpdateStagingDir,
		WebDir:         cfg.WebDir,
		Restart: func() {
			select {
			case restartCh <- struct{}{}:
			default:
			}
		},
	})
	updCtx, cancelUpd := context.WithCancel(context.Background())
	defer cancelUpd()
	upd.Start(updCtx)

	deps := &core.Deps{DB: gdb, Cfg: cfg, Auth: auth.NewManager(gdb), Updater: upd}

	schedCtx, cancelSched := context.WithCancel(context.Background())
	defer cancelSched()
	go supervisor.NewScheduler(deps).Start(schedCtx)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router.New(deps),
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       10 * time.Minute,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	go func() {
		log.Printf("HRIS Go %s listening on http://127.0.0.1:%s (db=%s)", buildinfo.Version, cfg.Port, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-stop:
	case <-restartCh:
		log.Printf("update: restart diminta, mematikan server...")
	}
	cancelUpd()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func runProvision(args []string) int {
	fs := flag.NewFlagSet("provision", flag.ContinueOnError)
	reset := fs.Bool("reset", false, "hapus database target lalu buat ulang dari nol (destruktif)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg := config.Load()
	res, err := provision.Run(context.Background(), cfg, provision.Options{Reset: *reset})
	if err != nil {
		fmt.Fprintf(os.Stderr, "provision: %v\n", err)
		return 1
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
	return 0
}
