// Command _verify is a scratch server used to exercise the attendance module
// against the real hris_go database while other modules are still in flight.
// The leading underscore keeps it out of `go build ./...`.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	"hris/internal/modules/attendance"
	authmodule "hris/internal/modules/auth"
)

func main() {
	cfg := config.Load()
	if loc, err := time.LoadLocation(cfg.Timezone); err == nil {
		time.Local = loc
	}
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		log.Fatal(err)
	}
	deps := &core.Deps{DB: gdb, Cfg: cfg, Auth: auth.NewManager(gdb)}
	r := chi.NewRouter()
	authmodule.Mount(r, deps)
	attendance.Mount(r, deps)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	})
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8125"
	}
	log.Printf("verify server on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}
