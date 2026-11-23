package authmodule

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct {
	deps    *core.Deps
	limiter *auth.LoginLimiter
}

func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d, limiter: auth.NewLoginLimiter()}

	r.Post("/api/login", h.login)
	r.Get("/api/login", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	})

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Post("/api/logout", d.Auth.HandleLogout)
		r.Post("/api/logout-all", d.Auth.HandleLogoutAll)
		r.Get("/api/user", d.Auth.HandleUser)
	})
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	// The 5/minute throttle is a production guard; during the sprint it would
	// block repeated logins from one machine, so it only applies in production.
	if h.deps.Cfg.Env == "production" && !h.limiter.Allow(auth.ClientIP(r), 5, 60*time.Second) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"message":"Too Many Attempts."}`))
		return
	}
	h.deps.Auth.HandleLogin(w, r)
}
