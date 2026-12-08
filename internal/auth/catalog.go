package auth

// Resource is one RBAC resource shown in the User Management matrix.
// AllowCreate/AllowUpdate/AllowDelete are false for read-only resources
// (dashboards) and for resources that never expose that action.
type Resource struct {
	Key         string
	Label       string
	Module      string
	AllowCreate bool
	AllowUpdate bool
	AllowDelete bool
}

func (r Resource) ScopeMask() Scope {
	mask := ScopeView
	if r.AllowCreate {
		mask |= ScopeCreate
	}
	if r.AllowUpdate {
		mask |= ScopeUpdate
	}
	if r.AllowDelete {
		mask |= ScopeDelete
	}
	return mask
}

var resourceCatalog = []Resource{
	{Key: "konstanta", Label: "Konstanta", Module: "masterdata", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "salary_grades", Label: "Grade Gaji", Module: "masterdata", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "settings", Label: "Pengaturan", Module: "masterdata", AllowCreate: false, AllowUpdate: true, AllowDelete: true},
	{Key: "company_profile", Label: "Profil Perusahaan & Cabang", Module: "org", AllowCreate: true, AllowUpdate: true, AllowDelete: false},
	{Key: "work_bases", Label: "Work Base & Lokasi", Module: "org", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "departments", Label: "Departemen", Module: "org", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "positions", Label: "Jabatan", Module: "org", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "admins", Label: "User Management", Module: "org", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "employees", Label: "Data Karyawan", Module: "employee", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "employee_movements", Label: "Riwayat, Pergerakan & Pengakhiran", Module: "employee", AllowCreate: true, AllowUpdate: true},
	{Key: "employee_salaries", Label: "Gaji & Karyawan Periode", Module: "employee", AllowCreate: true, AllowUpdate: true},
	{Key: "employee_contracts", Label: "Kontrak Kerja", Module: "employee", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "employee_compensations", Label: "Kompensasi", Module: "employee", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "employee_grouping", Label: "Grouping & Kelompok Kerja", Module: "employee", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "karyawan_titipan", Label: "Karyawan Titipan", Module: "employee", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "karyawan_extra", Label: "Karyawan Extra", Module: "employee", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "work_patterns", Label: "Pola Kerja", Module: "schedule", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "shifts", Label: "Shift", Module: "schedule", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "calendars", Label: "Kalender Kerja & Hari Libur", Module: "schedule", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "rosters", Label: "Roster & Penugasan", Module: "schedule", AllowCreate: true, AllowUpdate: true},
	{Key: "kasbon", Label: "Kasbon", Module: "kasbon", AllowCreate: true, AllowUpdate: true},
	{Key: "leave", Label: "Cuti", Module: "leave", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "leave_types", Label: "Jenis Cuti", Module: "leave", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "leave_settings", Label: "Kebijakan & Periode Cuti", Module: "leave", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "leave_quota", Label: "Generate Kuota Cuti", Module: "leave", AllowCreate: true},
	{Key: "attendances", Label: "Kehadiran", Module: "attendance", AllowCreate: true, AllowUpdate: true},
	{Key: "attendance_logs", Label: "Log & Import Kehadiran", Module: "attendance", AllowCreate: true, AllowDelete: true},
	{Key: "attendance_export", Label: "Ekspor Kehadiran", Module: "attendance"},
	{Key: "overtime", Label: "Lembur & Uang Makan", Module: "attendance", AllowCreate: true, AllowUpdate: true},
	{Key: "consecutive_days", Label: "Consecutive Day", Module: "attendance", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "attendance_configs", Label: "Pengaturan Kehadiran", Module: "attendance", AllowCreate: true, AllowUpdate: true},
	{Key: "bpjs_membership", Label: "Keanggotaan BPJS", Module: "bpjs", AllowUpdate: true},
	{Key: "bpjs_contributions", Label: "Iuran BPJS", Module: "bpjs", AllowCreate: true},
	{Key: "bpjs_configs", Label: "Konfigurasi BPJS", Module: "bpjs", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "bpjs_export", Label: "Ekspor BPJS", Module: "bpjs"},
	{Key: "non_employees", Label: "Data Non Karyawan", Module: "nonemployee", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "non_employee_income", Label: "PPh Non Karyawan", Module: "nonemployee", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "non_employee_report", Label: "Laporan PPh Non Karyawan", Module: "nonemployee"},
	{Key: "non_employee_export", Label: "Ekspor PPh Non Karyawan", Module: "nonemployee"},
	{Key: "pph_roster", Label: "PPh Karyawan", Module: "pph", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "pph_configs", Label: "Konfigurasi PPh", Module: "pph", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "pph_report", Label: "Laporan Pajak Tahunan", Module: "pph"},
	{Key: "pph_export", Label: "Ekspor PPh", Module: "pph"},
	{Key: "payroll_periods", Label: "Periode Penggajian", Module: "payroll", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "payroll_records", Label: "Gaji Karyawan", Module: "payroll", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "payroll_configs", Label: "Konfigurasi Payroll", Module: "payroll", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "payroll_payslips", Label: "Slip Gaji", Module: "payroll"},
	{Key: "payroll_thr", Label: "Perhitungan THR", Module: "payroll", AllowCreate: true, AllowUpdate: true, AllowDelete: true},
	{Key: "payroll_export", Label: "Ekspor Payroll & THR", Module: "payroll"},
	{Key: "payroll_lock", Label: "Password Kunci Payroll", Module: "payroll", AllowUpdate: true},
	{Key: "reports", Label: "Laporan Operasional", Module: "report"},
	{Key: "payroll_reports", Label: "Laporan Payroll", Module: "report"},
	{Key: "report_export", Label: "Ekspor & Cetak Laporan", Module: "report"},
	{Key: "report_configs", Label: "Pengaturan Laporan", Module: "report", AllowCreate: true, AllowUpdate: true},
	{Key: "commissioning", Label: "Commissioning & Serah Terima", Module: "commissioning", AllowCreate: true, AllowUpdate: true},
	{Key: "commissioning_dev", Label: "Commissioning — Pemeriksaan Dev", Module: "commissioning", AllowUpdate: true},
	{Key: "commissioning_hr", Label: "Commissioning — Pemeriksaan HR", Module: "commissioning", AllowUpdate: true},
	{Key: "admin.dashboard", Label: "Dashboard Admin", Module: "dashboard"},
	{Key: "supervisor.dashboard", Label: "Dashboard Supervisor", Module: "dashboard"},
	{Key: "dashboard.switch", Label: "Pindah Dashboard", Module: "dashboard"},
}

// Resources returns a copy of the resource catalog.
func Resources() []Resource {
	out := make([]Resource, len(resourceCatalog))
	copy(out, resourceCatalog)
	return out
}

// LookupResource finds a catalog entry by key.
func LookupResource(key string) (Resource, bool) {
	for _, resource := range resourceCatalog {
		if resource.Key == key {
			return resource, true
		}
	}
	return Resource{}, false
}

// CatalogAllScopes returns the maximum supported scope for every resource.
func CatalogAllScopes() map[string]Scope {
	out := make(map[string]Scope, len(resourceCatalog))
	for _, resource := range resourceCatalog {
		out[resource.Key] = resource.ScopeMask()
	}
	return out
}

// LegacyScopes converts legacy permission strings into scopes for migration.
// Unlike NormalizeScopes, it grants View when a legacy write action exists
// without an explicit view action, preserving existing access while the
// migration report flags the anomaly.
func LegacyScopes(permissions []string) map[string]Scope {
	scopes := map[string]Scope{}
	for _, permission := range permissions {
		for _, entry := range PermissionScopes(permission) {
			scopes[entry.Resource] |= entry.Scope
		}
	}
	for resource, scope := range scopes {
		if scope != 0 && !scope.Has(ScopeView) {
			scopes[resource] = scope | ScopeView
		}
	}
	return scopes
}

// ApplyScopePolicy computes the effective scopes for a user:
//   - roleScopes are the default template;
//   - userScopes replace the role default for the same resource (0 revokes);
//   - superadmin always gets the full catalog;
//   - management is always view-only.
func ApplyScopePolicy(roles []string, roleScopes, userScopes map[string]Scope) map[string]Scope {
	out := map[string]Scope{}
	for resource, scope := range roleScopes {
		if scope.Has(ScopeView) {
			out[resource] = scope & ScopeAll
		}
	}
	for resource, scope := range userScopes {
		if scope.Has(ScopeView) {
			out[resource] = scope & ScopeAll
		} else {
			delete(out, resource)
		}
	}
	if hasRole(roles, "superadmin") {
		return CatalogAllScopes()
	}
	if hasRole(roles, "management") {
		for resource, scope := range out {
			out[resource] = scope & ScopeView
		}
	}
	return out
}

// CatalogOnlyScopes filters a migration map down to resources this build
// knows about. Modules M3–M12 keep using their legacy guards until they add
// their resources to the catalog.
func CatalogOnlyScopes(scopes map[string]Scope) map[string]Scope {
	out := map[string]Scope{}
	for resource, scope := range scopes {
		if _, ok := LookupResource(resource); ok {
			out[resource] = scope
		}
	}
	return out
}

// UserMigrationOverrides computes the user rows that must be written during
// migration to preserve the old additive semantics. A user row is written only
// when direct permissions add something beyond the role default; the row holds
// the union so a lower direct permission never narrows a role grant.
func UserMigrationOverrides(roleScopes, directScopes map[string]Scope) map[string]Scope {
	roleScopes = CatalogOnlyScopes(roleScopes)
	directScopes = CatalogOnlyScopes(directScopes)
	out := map[string]Scope{}
	for resource, direct := range directScopes {
		merged := roleScopes[resource] | direct
		if merged != roleScopes[resource] {
			out[resource] = merged
		}
	}
	return out
}

func hasRole(roles []string, want string) bool {
	for _, role := range roles {
		if role == want {
			return true
		}
	}
	return false
}
