package main

// Dumps every route registered in the Go router, one "METHOD PATH" per line.
// Used to compare Core route coverage against the Laravel app.
import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	"hris/internal/router"
)

func main() {
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		panic(err)
	}
	h := router.New(&core.Deps{DB: gdb, Cfg: cfg, Auth: auth.NewManager(gdb)})
	r, ok := h.(chi.Routes)
	if !ok {
		panic("router is not chi.Routes")
	}
	_ = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		fmt.Printf("%s %s\n", method, route)
		return nil
	})
}
