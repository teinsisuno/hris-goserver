package employeedata

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

// Mount registers the Employee Data module routes (salary records, salary grid,
// contracts, compensation, grouping, working groups) under /api/v1/employees.
// Static segments are always registered before {employee}/{salary}/{contract}.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		// ── view employee salaries ────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("view employee salaries"))

			r.Get("/api/v1/employees/salary-grid", h.salaryGridIndex)
			r.Get("/api/v1/employees/salary-grid/catalog", h.salaryGridCatalog)
			r.Get("/api/v1/employees/salary-grid/periods", h.salaryGridPeriods)
			r.Get("/api/v1/employees/salary-grid/export", h.salaryGridExport)

			r.Get("/api/v1/employees/salary-records/catalog", h.salaryRecCatalog)
			r.Get("/api/v1/employees/salary-records/employees", h.salaryRecEmployees)
			r.Get("/api/v1/employees/salary-records/entitlements", h.salaryRecEntitlements)
			r.Get("/api/v1/employees/salary-records", h.salaryRecIndex)
			r.Get("/api/v1/employees/salary-records/{salary}", h.salaryRecShow)
			r.Get("/api/v1/employees/{employee}/salary-records", h.salaryRecForEmployee)

			r.Get("/api/v1/employees/grouping/period", h.groupingPeriod)
			r.Get("/api/v1/employees/grouping/period/files", h.groupingPeriodFiles)
		})

		// ── edit employee salaries ────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("edit employee salaries"))

			r.Post("/api/v1/employees/salary-grid/toggle", h.salaryGridToggle)
			r.Post("/api/v1/employees/salary-grid/bulk", h.salaryGridBulk)
			r.Post("/api/v1/employees/salary-grid/prepare-preview", h.salaryGridPreparePreview)
			r.Post("/api/v1/employees/salary-grid/prepare", h.salaryGridPrepare)

			r.Post("/api/v1/employees/salary-records", h.salaryRecStore)
			r.Put("/api/v1/employees/salary-records/{salary}", h.salaryRecUpdate)
			r.Delete("/api/v1/employees/salary-records/{salary}", h.salaryRecDestroy)

			r.Post("/api/v1/employees/grouping/period/bulk-update", h.groupingPeriodBulkUpdate)
			r.Post("/api/v1/employees/grouping/period/carry-forward", h.groupingPeriodCarryForward)
			r.Post("/api/v1/employees/grouping/period/import-from-file/preview", h.groupingPeriodImportPreview)
			r.Post("/api/v1/employees/grouping/period/import-from-file", h.groupingPeriodImport)
		})

		// ── import employee salaries ──────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("import employee salaries"))
			r.Post("/api/v1/employees/salary-records/import/preview", h.salaryImportPreview)
			r.Post("/api/v1/employees/salary-records/import", h.salaryImportStore)
		})

		// ── contracts ─────────────────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("view employee contracts"))
			r.Get("/api/v1/employees/contracts/stats", h.contractStats)
			r.Get("/api/v1/employees/contracts/expired", h.contractsExpired)
			r.Get("/api/v1/employees/contracts", h.contractsIndex)
			r.Get("/api/v1/employees/{employee}/contracts/{contract}/print", h.contractPrint)
			r.Get("/api/v1/employees/{employee}/contracts", h.contractForEmployee)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("export employee contracts"))
			r.Get("/api/v1/employees/contracts/export", h.contractExport)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("import employee contracts"))
			r.Post("/api/v1/employees/contracts/import/preview", h.contractImportPreview)
			r.Post("/api/v1/employees/contracts/import", h.contractImportStore)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("create employee contracts"))
			r.Post("/api/v1/employees/{employee}/contracts", h.contractStore)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("edit employee contracts"))
			r.Put("/api/v1/employees/{employee}/contracts/{contract}", h.contractUpdate)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("delete employee contracts"))
			r.Delete("/api/v1/employees/{employee}/contracts/{contract}", h.contractDestroy)
		})

		// ── compensation ──────────────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("view compensations"))
			r.Get("/api/v1/employees/compensation", h.compIndex)
			r.Get("/api/v1/employees/compensation/periods", h.compPeriods)
			r.Get("/api/v1/employees/compensation/export", h.compExport)
			r.Get("/api/v1/employees/compensation/print", h.compPrint)
			r.Get("/api/v1/employees/{employee}/compensations", h.compForEmployee)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("manage compensations"))
			r.Post("/api/v1/employees/compensation/groups", h.compGroupsStore)
			r.Put("/api/v1/employees/compensation/groups", h.compGroupsUpdate)
			r.Delete("/api/v1/employees/compensation/groups", h.compGroupsDestroy)
			r.Patch("/api/v1/employees/compensation/{contract}/mark-paid", h.compMarkPaid)
			r.Patch("/api/v1/employees/compensation/{contract}/mark-unpaid", h.compMarkUnpaid)
		})

		// ── grouping board + working groups ───────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("manage employee grouping"))

			r.Get("/api/v1/employees/grouping", h.groupingIndex)
			r.Post("/api/v1/employees/grouping/bulk-update", h.groupingBulkUpdate)
			r.Get("/api/v1/employees/grouping/groups", h.groupingGroupsList)
			r.Post("/api/v1/employees/grouping/groups", h.groupingStoreGroup)
			r.Put("/api/v1/employees/grouping/groups/{id}", h.groupingUpdateGroup)
			r.Delete("/api/v1/employees/grouping/groups/{id}", h.groupingDestroyGroup)
			r.Get("/api/v1/employees/grouping/tab-settings", h.groupingTabList)
			r.Post("/api/v1/employees/grouping/tab-settings", h.groupingStoreTab)
			r.Put("/api/v1/employees/grouping/tab-settings/{id}", h.groupingUpdateTab)
			r.Delete("/api/v1/employees/grouping/tab-settings/{id}", h.groupingDestroyTab)

			r.Get("/api/v1/employees/working-groups", h.workingGroupsIndex)
			r.Post("/api/v1/employees/working-groups/positions", h.workingGroupsPositions)
			r.Post("/api/v1/employees/working-groups/employees", h.workingGroupsEmployees)
			r.Post("/api/v1/employees/working-groups/rename", h.workingGroupsRename)
		})
	})
}
