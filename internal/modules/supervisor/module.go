package supervisor

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
	"hris/internal/httpx"
)

type handler struct {
	deps *core.Deps
}

// Mount mendaftarkan route engine Supervisor di bawah /api/v1/supervisor.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		r.With(view("view supervisor dashboard")).Get("/api/v1/supervisor/health", h.health)
		r.With(write("manage supervisor data")).Post("/api/v1/supervisor/update-data", h.updateData)

		// Employee & contract snapshot
		r.With(view("view supervisor employees")).Get("/api/v1/supervisor/employee-data/karyawan", h.listEmployees)
		r.With(view("view supervisor employees")).Get("/api/v1/supervisor/employee-data/karyawan/stats", h.employeeStats)
		r.With(view("view supervisor employees")).Get("/api/v1/supervisor/employee-data/karyawan/export", h.exportEmployees)
		r.With(view("view supervisor contracts")).Get("/api/v1/supervisor/employee-data/karyawan/contracts/stats", h.contractStats)
		r.With(write("import supervisor contracts")).Post("/api/v1/supervisor/employee-data/karyawan/contracts/import", h.importContracts)
		r.With(write("create supervisor employees")).Post("/api/v1/supervisor/employee-data/karyawan", h.createEmployee)
		r.With(view("view supervisor employees")).Get("/api/v1/supervisor/employee-data/karyawan/{id}", h.showEmployee)
		r.With(write("edit supervisor employees")).Put("/api/v1/supervisor/employee-data/karyawan/{id}", h.updateEmployee)
		r.With(write("delete supervisor employees")).Delete("/api/v1/supervisor/employee-data/karyawan/{id}", h.deleteEmployee)
		r.With(write("edit supervisor employees")).Patch("/api/v1/supervisor/employee-data/karyawan/{id}/deactivate", h.deactivateEmployee)
		r.With(view("view supervisor employees")).Get("/api/v1/supervisor/employee-data/karyawan/{id}/salary-components", h.employeeSalaryComponents)
		r.With(view("view supervisor employees")).Get("/api/v1/supervisor/employee-data/karyawan/{id}/families", h.employeeFamilies)
		r.With(view("view supervisor contracts")).Get("/api/v1/supervisor/employee-data/karyawan/{id}/contracts", h.listContracts)
		r.With(write("manage supervisor contracts")).Post("/api/v1/supervisor/employee-data/karyawan/{id}/contracts", h.createContract)
		r.With(view("view supervisor contracts")).Get("/api/v1/supervisor/employee-data/karyawan/{id}/contracts/{cid}", h.showContract)
		r.With(write("manage supervisor contracts")).Put("/api/v1/supervisor/employee-data/karyawan/{id}/contracts/{cid}", h.updateContract)
		r.With(write("manage supervisor contracts")).Delete("/api/v1/supervisor/employee-data/karyawan/{id}/contracts/{cid}", h.deleteContract)
		r.With(write("pay supervisor contracts")).Patch("/api/v1/supervisor/employee-data/karyawan/{id}/contracts/{cid}/mark-paid", h.markContract)
		r.With(write("pay supervisor contracts")).Patch("/api/v1/supervisor/employee-data/karyawan/{id}/contracts/{cid}/mark-unpaid", h.markContract)

		// Karyawan Group (group tersimpan di spv_employee)
		r.With(view("view supervisor employees")).Get("/api/v1/supervisor/employee-data/karyawan-group", h.listEmployeeGroups)
		r.With(view("view supervisor employees")).Get("/api/v1/supervisor/employee-data/karyawan-group/options", h.employeeGroupOptions)
		r.With(view("view supervisor employees")).Get("/api/v1/supervisor/employee-data/karyawan-group/template", h.employeeGroupTemplate)
		r.With(write("manage supervisor employee grouping")).Post("/api/v1/supervisor/employee-data/karyawan-group", h.saveEmployeeGroup)
		r.With(write("manage supervisor employee grouping")).Post("/api/v1/supervisor/employee-data/karyawan-group/bulk-update", h.bulkUpdateEmployeeGroups)
		r.With(write("manage supervisor employee grouping")).Post("/api/v1/supervisor/employee-data/karyawan-group/preview-import", h.employeeGroupImport)
		r.With(write("manage supervisor employee grouping")).Post("/api/v1/supervisor/employee-data/karyawan-group/import", h.employeeGroupImport)
		r.With(write("manage supervisor employee grouping")).Delete("/api/v1/supervisor/employee-data/karyawan-group/{employee_id}", h.deleteEmployeeGroup)
	})
}

func view(permission string) func(http.Handler) http.Handler {
	return auth.RequirePermission(permission)
}

func write(permission string) func(http.Handler) http.Handler {
	return auth.RequirePermission(permission)
}

func (h *handler) health(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"status": "ok"}})
}
