package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	"hris/internal/router"
)

func main() {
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

	deps := &core.Deps{DB: gdb, Cfg: cfg, Auth: auth.NewManager(gdb)}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router.New(deps),
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       10 * time.Minute,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	go func() {
		log.Printf("HRIS Go listening on http://127.0.0.1:%s (db=%s)", cfg.Port, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
