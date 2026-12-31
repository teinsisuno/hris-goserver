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
		r.With(write("manage supervisor data")).Get("/api/v1/supervisor/update-data/periods", h.updateDataPeriods)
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

		// Schedule: work pattern, shift, roster
		r.With(view("manage supervisor work schedules")).Get("/api/v1/supervisor/schedule/work-pattern-types", h.workPatternTypes)
		r.With(view("manage supervisor work schedules")).Get("/api/v1/supervisor/schedule/work-patterns", h.listWorkPatterns)
		r.With(write("manage supervisor work schedules")).Post("/api/v1/supervisor/schedule/work-patterns", h.createWorkPattern)
		r.With(view("manage supervisor work schedules")).Get("/api/v1/supervisor/schedule/work-patterns/{id}", h.getWpShift)
		r.With(write("manage supervisor work schedules")).Put("/api/v1/supervisor/schedule/work-patterns/{id}", h.updateWpShift)
		r.With(write("manage supervisor work schedules")).Delete("/api/v1/supervisor/schedule/work-patterns/{id}", h.deleteWpShift)
		r.With(view("manage supervisor shifts")).Get("/api/v1/supervisor/schedule/shifts", h.listShifts)
		r.With(write("manage supervisor shifts")).Post("/api/v1/supervisor/schedule/shifts", h.createShift)
		r.With(view("manage supervisor shifts")).Get("/api/v1/supervisor/schedule/shifts/{id}", h.getWpShift)
		r.With(write("manage supervisor shifts")).Put("/api/v1/supervisor/schedule/shifts/{id}", h.updateWpShift)
		r.With(write("manage supervisor shifts")).Delete("/api/v1/supervisor/schedule/shifts/{id}", h.deleteWpShift)
		r.With(view("manage roster autolog")).Get("/api/v1/supervisor/schedule/roster", h.listRoster)
		r.With(write("manage roster autolog")).Post("/api/v1/supervisor/schedule/roster/update", h.updateRoster)
		r.With(write("manage roster autolog")).Post("/api/v1/supervisor/schedule/roster/generate", h.generateRoster)
		r.With(write("manage roster autolog")).Post("/api/v1/supervisor/schedule/roster/import", h.importRoster)
		r.With(view("manage roster autolog")).Get("/api/v1/supervisor/attendance/roster", h.listRoster)
		r.With(write("manage roster autolog")).Post("/api/v1/supervisor/attendance/roster/adjustment", h.updateRoster)
		r.With(write("manage roster autolog")).Post("/api/v1/supervisor/attendance/roster/holiday", h.updateRosterHoliday)
		r.With(write("manage roster autolog")).Post("/api/v1/supervisor/attendance/roster/update-schedule", h.updateRoster)
		r.With(write("manage roster autolog")).Post("/api/v1/supervisor/attendance/roster/update", h.updateRoster)

		// Cuti: snapshot spv_leave_request (tanpa alur approve/generate)
		r.With(view("view leave")).Get("/api/v1/supervisor/leave/requests", h.listLeaveRequests)
		r.With(view("view leave")).Get("/api/v1/supervisor/leave/requests/recap", h.leaveRecap)
		r.With(view("view leave")).Get("/api/v1/supervisor/leave/export/requests", h.exportLeaveRequests)
		r.With(view("view leave")).Get("/api/v1/supervisor/leave/periods", h.leavePeriods)
		r.With(view("view leave")).Get("/api/v1/supervisor/leave/types", h.leaveTypes)
		r.With(view("view leave")).Get("/api/v1/supervisor/leave/policies", h.leavePolicies)
		r.With(write("manage supervisor data")).Post("/api/v1/supervisor/leave/requests", h.createLeaveRequest)
		r.With(write("manage supervisor data")).Put("/api/v1/supervisor/leave/requests/{id}", h.updateLeaveRequest)
		r.With(write("manage supervisor data")).Delete("/api/v1/supervisor/leave/requests/{id}", h.deleteLeaveRequest)

		// Attendance
		r.With(view("import supervisor attendance")).Get("/api/v1/supervisor/attendance/import", h.attendanceImportInfo)
		r.With(write("import supervisor attendance")).Post("/api/v1/supervisor/attendance/import", h.importAttendance)
		r.With(view("view supervisor attendance")).Get("/api/v1/supervisor/attendance/absensi", h.listAbsensi)
		r.With(view("view supervisor attendance")).Get("/api/v1/supervisor/attendance/absensi/employees", h.attendanceAbsensiEmployees)
		r.With(view("export supervisor attendance")).Get("/api/v1/supervisor/attendance/absensi/export", h.exportAttendanceSummary)
		r.With(view("print supervisor attendance")).Get("/api/v1/supervisor/attendance/absensi/print", h.printAttendance)
		r.With(view("export supervisor attendance")).Get("/api/v1/supervisor/attendance/absensi/export-by-date", h.exportAttendanceDetail)
		r.With(view("export supervisor attendance")).Post("/api/v1/supervisor/attendance/absensi/export-selected", h.exportAttendanceDetail)
		r.With(write("adjust supervisor attendance")).Post("/api/v1/supervisor/attendance/absensi/adjustment", h.adjustAttendance)
		r.With(view("view supervisor attendance")).Get("/api/v1/supervisor/attendance/absensi/{employee_id}", h.attendanceDetail)
		r.With(view("export supervisor attendance")).Get("/api/v1/supervisor/attendance/absensi/{employee_id}/export", h.exportAttendanceDetail)
		r.With(view("print supervisor attendance")).Get("/api/v1/supervisor/attendance/absensi/{employee_id}/print", h.printAttendance)
		r.With(view("view supervisor attendance recap")).Get("/api/v1/supervisor/attendance/rekap-absensi", h.rekapAbsensi)
		r.With(view("export supervisor attendance recap")).Get("/api/v1/supervisor/attendance/rekap-absensi/export", h.exportAttendanceSummary)
		r.With(view("print supervisor attendance recap")).Get("/api/v1/supervisor/attendance/rekap-absensi/print", h.printAttendance)
		r.With(view("view supervisor snapshot")).Get("/api/v1/supervisor/attendance/snapshoot", h.snapshootAbsensi)
		r.With(write("create supervisor snapshot")).Post("/api/v1/supervisor/attendance/snapshoot", h.snapshootAbsensiWrite)
		r.With(write("create supervisor snapshot")).Post("/api/v1/supervisor/attendance/snapshoot/bulk", h.snapshootAbsensiWrite)
		r.With(view("print supervisor snapshot")).Get("/api/v1/supervisor/attendance/snapshoot/print", h.printAttendance)
		r.With(view("view supervisor overtime")).Get("/api/v1/supervisor/attendance/lembur-staf", h.lemburStaf)
		r.With(view("export supervisor overtime")).Get("/api/v1/supervisor/attendance/lembur-staf/export", h.exportAttendanceSummary)
		r.With(view("print supervisor overtime")).Get("/api/v1/supervisor/attendance/lembur-staf/print", h.printAttendance)
		r.With(view("view supervisor overtime")).Get("/api/v1/supervisor/attendance/lembur-staf/{employee_id}", h.lemburStafDetail)
		r.With(view("print supervisor overtime")).Get("/api/v1/supervisor/attendance/lembur-staf/{employee_id}/print", h.printAttendance)

		// Payroll & dashboard
		r.With(view("view supervisor payroll breakdown")).Get("/api/v1/supervisor/payroll/breakdown", h.listPayrollBreakdown)
		r.With(write("calculate supervisor payroll breakdown")).Post("/api/v1/supervisor/payroll/breakdown/calculate", h.payrollCalculate)
		r.With(write("import supervisor payroll breakdown")).Post("/api/v1/supervisor/payroll/breakdown/import", h.payrollImport)
		r.With(write("manage supervisor payroll breakdown"), auth.RequireRole("superadmin")).Put("/api/v1/supervisor/payroll/breakdown/{id}/revisi", h.payrollUpdateRevisi)
		r.With(view("export supervisor payroll breakdown")).Get("/api/v1/supervisor/payroll/breakdown/export", h.payrollExport)
		r.With(view("print supervisor payroll breakdown")).Get("/api/v1/supervisor/payroll/breakdown/print", h.payrollPrint)
		r.With(view("view supervisor payslips")).Get("/api/v1/supervisor/payroll/payslips", h.payrollPayslips)
		r.With(view("view supervisor thr")).Get("/api/v1/supervisor/payroll/thr", h.payrollThrReadOnly)
		r.With(view("view supervisor dashboard")).Get("/api/v1/supervisor/dashboard", h.dashboardIndex)
		r.With(view("view supervisor dashboard")).Get("/api/v1/supervisor/dashboard/statistik", h.dashboardStatistik)

		// Shared read-only: master, config, BPJS/PPh karyawan, kompensasi
		r.With(view("view supervisor departments")).Get("/api/v1/supervisor/master/departments", h.masterDepartments)
		r.With(view("view supervisor departments")).Get("/api/v1/supervisor/master/departments/options", h.masterDepartments)
		r.With(view("view supervisor positions")).Get("/api/v1/supervisor/master/positions", h.masterPositions)
		r.With(view("view supervisor positions")).Get("/api/v1/supervisor/master/positions/options", h.masterPositions)
		r.With(view("manage supervisor bpjs configs")).Get("/api/v1/supervisor/master/bpjs-configs", h.masterBpjsConfigs)
		r.With(view("manage supervisor pph configs")).Get("/api/v1/supervisor/master/pph-configs", h.masterPphConfigs)
		r.With(view("manage supervisor thr configs")).Get("/api/v1/supervisor/master/thr-configs", h.masterThrConfigs)
		r.With(view("manage supervisor scan detection")).Get("/api/v1/supervisor/master/scan-detection", h.masterScanDetection)
		r.With(view("manage supervisor leave settings")).Get("/api/v1/supervisor/master/leave-settings/types", h.leaveTypes)
		r.With(view("manage supervisor leave settings")).Get("/api/v1/supervisor/master/leave-settings/policies", h.leavePolicies)
		r.With(view("manage supervisor leave settings")).Get("/api/v1/supervisor/master/leave-settings/periods", h.leavePeriods)
		r.With(view("view supervisor bpjs")).Get("/api/v1/supervisor/employee-data/bpjs-karyawan/keanggotaan", h.employeeBpjsMemberships)
		r.With(view("view supervisor bpjs")).Get("/api/v1/supervisor/employee-data/bpjs-karyawan/keanggotaan/{id}", h.employeeBpjsMembershipShow)
		r.With(view("view supervisor pph")).Get("/api/v1/supervisor/employee-data/pph/employees", h.employeePphList)
		r.With(view("view supervisor compensations")).Get("/api/v1/supervisor/employee-data/kompensasi", h.employeeCompensations)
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
