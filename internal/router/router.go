package router

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"hris/internal/buildinfo"
	"hris/internal/core"
	"hris/internal/httpx"
	"hris/internal/modules/attendance"
	authmodule "hris/internal/modules/auth"
	"hris/internal/modules/bpjs"
	"hris/internal/modules/commissioning"
	"hris/internal/modules/dashboard"
	"hris/internal/modules/detect"
	"hris/internal/modules/employeedata"
	"hris/internal/modules/employees"
	"hris/internal/modules/kasbon"
	"hris/internal/modules/laporan"
	"hris/internal/modules/leave"
	"hris/internal/modules/misc"
	"hris/internal/modules/nonemployee"
	"hris/internal/modules/org"
	"hris/internal/modules/payroll"
	"hris/internal/modules/platform"
	"hris/internal/modules/pph"
	"hris/internal/modules/reports"
	"hris/internal/modules/schedule"
	"hris/internal/modules/settings"
	"hris/internal/modules/settingsdata"
	"hris/internal/modules/supervisor"
	"hris/internal/modules/system"
)

func New(d *core.Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(requestLog)

	r.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"status":  "ok",
			"time":    time.Now().Format(time.RFC3339),
			"version": buildinfo.Version,
		})
	})

	if d.Cfg.StorageDir != "" {
		r.Handle("/storage/*", http.StripPrefix("/storage/", http.FileServer(http.Dir(d.Cfg.StorageDir))))
	}

	authmodule.Mount(r, d)
	platform.Mount(r, d)
	org.Mount(r, d)
	settings.Mount(r, d)
	settingsdata.Mount(r, d)
	employees.Mount(r, d)
	employeedata.Mount(r, d)
	dashboard.Mount(r, d)
	schedule.Mount(r, d)
	attendance.Mount(r, d)
	detect.Mount(r, d)
	leave.Mount(r, d)
	payroll.Mount(r, d)
	bpjs.Mount(r, d, payroll.SalaryValues)
	pph.Mount(r, d)
	nonemployee.Mount(r, d)
	reports.Mount(r, d)
	laporan.Mount(r, d)
	kasbon.Mount(r, d)
	commissioning.Mount(r, d)
	misc.Mount(r, d)
	supervisor.Mount(r, d)
	system.Mount(r, d)

	r.NotFound(spa(d.Cfg.WebDir))
	return r
}

func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		if strings.HasPrefix(r.URL.Path, "/api") || ww.Status() >= 500 {
			println(r.Method, r.URL.Path, ww.Status(), time.Since(start).String())
		}
	})
}

func spa(webDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api") {
			httpx.Err(w, http.StatusNotFound, "Not Found")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		clean := path.Clean("/" + r.URL.Path)
		file := filepath.Join(webDir, filepath.FromSlash(clean))
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			http.ServeFile(w, r, file)
			return
		}
		if path.Ext(clean) != "" {
			http.NotFound(w, r)
			return
		}

		index := filepath.Join(webDir, "index.html")
		if _, err := os.Stat(index); err != nil {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("Frontend belum dibangun. Jalankan: cd web && npm run build"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeFile(w, r, index)
	}
}
