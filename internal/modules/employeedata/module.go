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
	startContractNotifier(d)
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		// ── view employee salaries ────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireView("employee_salaries"))

			r.Get("/api/v1/employees/salary-grid", h.salaryGridIndex)
			r.Get("/api/v1/employees/salary-grid/periods", h.salaryGridPeriods)
			r.Get("/api/v1/employees/salary-grid/export", h.salaryGridExport)

			r.Get("/api/v1/employees/salary-records/catalog", h.salaryRecCatalog)
			r.Get("/api/v1/employees/salary-records/employees", h.salaryRecEmployees)
			r.Get("/api/v1/employees/salary-records/entitlements", h.salaryRecEntitlements)
			r.Get("/api/v1/employees/salary-records", h.salaryRecIndex)
			r.Get("/api/v1/employees/salary-records/export", h.salaryRecExport)
			r.Get("/api/v1/employees/salary-records/{salary}", h.salaryRecShow)
			r.Get("/api/v1/employees/{employee}/salary-records", h.salaryRecForEmployee)

			r.Get("/api/v1/employees/grouping/period", h.groupingPeriod)
			r.Get("/api/v1/employees/grouping/period/settings", h.periodBoardSettingsGet)
			r.Get("/api/v1/employees/grouping/period/files", h.groupingPeriodFiles)
		})

		// ── edit employee salaries ────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireUpdate("employee_salaries"))

			r.Post("/api/v1/employees/salary-grid/toggle", h.salaryGridToggle)
			r.Post("/api/v1/employees/salary-grid/bulk", h.salaryGridBulk)
			r.Post("/api/v1/employees/salary-grid/prepare-preview", h.salaryGridPreparePreview)
			r.Post("/api/v1/employees/salary-grid/prepare", h.salaryGridPrepare)

			r.Post("/api/v1/employees/salary-records", h.salaryRecStore)
			r.Put("/api/v1/employees/salary-records/{salary}", h.salaryRecUpdate)
			r.Delete("/api/v1/employees/salary-records/{salary}", h.salaryRecDestroy)

			r.Post("/api/v1/employees/grouping/period/bulk-update", h.groupingPeriodBulkUpdate)
			r.Post("/api/v1/employees/grouping/period/update-data", h.periodUpdateData)
			r.Patch("/api/v1/employees/grouping/period/member-fields", h.periodMemberFieldsUpdate)
			r.Put("/api/v1/employees/grouping/period/settings", h.periodBoardSettingsPut)
			r.Post("/api/v1/employees/grouping/period/carry-forward", h.groupingPeriodCarryForward)
			r.Post("/api/v1/employees/grouping/period/import-from-file/preview", h.groupingPeriodImportPreview)
			r.Post("/api/v1/employees/grouping/period/import-from-file", h.groupingPeriodImport)
		})

		// ── import employee salaries ──────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireCreate("employee_salaries"))
			r.Post("/api/v1/employees/salary-records/import/preview", h.salaryImportPreview)
			r.Post("/api/v1/employees/salary-records/import", h.salaryImportStore)
		})

		// ── contracts ─────────────────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireView("employee_contracts"))
			r.Get("/api/v1/employees/contracts/stats", h.contractStats)
			r.Get("/api/v1/employees/contracts/expired", h.contractsExpired)
			r.Get("/api/v1/employees/contracts", h.contractsIndex)
			r.Get("/api/v1/employees/contracts/export", h.contractExport)
			r.Get("/api/v1/employees/{employee}/contracts/{contract}/print", h.contractPrint)
			r.Get("/api/v1/employees/{employee}/contracts", h.contractForEmployee)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireCreate("employee_contracts"))
			r.Post("/api/v1/employees/contracts/import/preview", h.contractImportPreview)
			r.Post("/api/v1/employees/contracts/import", h.contractImportStore)
			r.Post("/api/v1/employees/{employee}/contracts", h.contractStore)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireUpdate("employee_contracts"))
			r.Put("/api/v1/employees/{employee}/contracts/{contract}", h.contractUpdate)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireDelete("employee_contracts"))
			r.Delete("/api/v1/employees/{employee}/contracts/{contract}", h.contractDestroy)
		})

		// ── compensation ──────────────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireView("employee_compensations"))
			r.Get("/api/v1/employees/compensation", h.compIndex)
			r.Get("/api/v1/employees/compensation/periods", h.compPeriods)
			r.Get("/api/v1/employees/compensation/export", h.compExport)
			r.Get("/api/v1/employees/compensation/print", h.compPrint)
			r.Get("/api/v1/employees/compensation/settings", h.compSettingsGet)
			r.Get("/api/v1/employees/compensation/bank/template", h.bankImportTemplate)
			r.Get("/api/v1/employees/{employee}/compensations", h.compForEmployee)
		})
		r.With(auth.RequireCreate("employee_compensations")).
			Post("/api/v1/employees/compensation/groups", h.compGroupsStore)
		r.With(auth.RequireUpdate("employee_compensations")).Group(func(r chi.Router) {
			r.Put("/api/v1/employees/compensation/groups", h.compGroupsUpdate)
			r.Patch("/api/v1/employees/compensation/{contract}/mark-paid", h.compMarkPaid)
			r.Patch("/api/v1/employees/compensation/{contract}/mark-unpaid", h.compMarkUnpaid)
			r.Put("/api/v1/employees/compensation/settings", h.compSettingsPut)
			r.Post("/api/v1/employees/compensation/bank/import/preview", h.bankImportPreview)
			r.Post("/api/v1/employees/compensation/bank/import", h.bankImportStore)
		})
		r.With(auth.RequireDelete("employee_compensations")).
			Delete("/api/v1/employees/compensation/groups", h.compGroupsDestroy)

		// ── grouping board + working groups ───────────────────────────────
		r.With(auth.RequireView("employee_grouping")).
			Get("/api/v1/employees/grouping", h.groupingIndex)
		r.With(auth.RequireView("employee_grouping")).
			Get("/api/v1/employees/grouping/export", h.groupingExport)
		r.With(auth.RequireView("employee_grouping")).
			Get("/api/v1/employees/grouping/import/template", h.groupingImportTemplate)
		r.With(auth.RequireCreate("employee_grouping")).
			Post("/api/v1/employees/grouping/import/preview", h.groupingImportPreview)
		r.With(auth.RequireCreate("employee_grouping")).
			Post("/api/v1/employees/grouping/import", h.groupingImportStore)
		r.With(auth.RequireUpdate("employee_grouping")).
			Post("/api/v1/employees/grouping/bulk-update", h.groupingBulkUpdate)
		r.With(auth.RequireView("employee_grouping")).
			Get("/api/v1/employees/grouping/groups", h.groupingGroupsList)
		r.With(auth.RequireCreate("employee_grouping")).
			Post("/api/v1/employees/grouping/groups", h.groupingStoreGroup)
		r.With(auth.RequireUpdate("employee_grouping")).
			Put("/api/v1/employees/grouping/groups/{id}", h.groupingUpdateGroup)
		r.With(auth.RequireDelete("employee_grouping")).
			Delete("/api/v1/employees/grouping/groups/{id}", h.groupingDestroyGroup)
		r.With(auth.RequireView("employee_grouping")).
			Get("/api/v1/employees/grouping/tab-settings", h.groupingTabList)
		r.With(auth.RequireCreate("employee_grouping")).
			Post("/api/v1/employees/grouping/tab-settings", h.groupingStoreTab)
		r.With(auth.RequireUpdate("employee_grouping")).
			Put("/api/v1/employees/grouping/tab-settings/{id}", h.groupingUpdateTab)
		r.With(auth.RequireDelete("employee_grouping")).
			Delete("/api/v1/employees/grouping/tab-settings/{id}", h.groupingDestroyTab)

		r.With(auth.RequireView("employee_grouping")).
			Get("/api/v1/employees/working-groups", h.workingGroupsIndex)
		// Kelompok Kerja: hanya superadmin yang boleh mengubah.
		r.With(auth.RequireRole("superadmin")).Group(func(r chi.Router) {
			r.Post("/api/v1/employees/working-groups/positions", h.workingGroupsPositions)
			r.Post("/api/v1/employees/working-groups/employees", h.workingGroupsEmployees)
			r.Post("/api/v1/employees/working-groups/rename", h.workingGroupsRename)
		})
	})
}
