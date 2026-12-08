package auth

import "strings"

// Scope is the V/C/U/D bitmask for one resource.
type Scope uint8

const (
	ScopeView   Scope = 1 << iota // V
	ScopeCreate                   // C
	ScopeUpdate                   // U
	ScopeDelete                   // D
)

const ScopeAll = ScopeView | ScopeCreate | ScopeUpdate | ScopeDelete

func (s Scope) Has(want Scope) bool {
	return want != 0 && s&want == want
}

type explicitScope struct {
	resource string
	scope    Scope
}

// explicitScopes contains permissions whose resource name is not the literal
// text after the action. Everything else uses the generic action mapping.
var explicitScopes = map[string]explicitScope{
	"view konstanta":       {"konstanta", ScopeView},
	"manage konstanta":     {"konstanta", ScopeAll},
	"view salary_grades":   {"salary_grades", ScopeView},
	"create salary_grades": {"salary_grades", ScopeCreate},
	"edit salary_grades":   {"salary_grades", ScopeUpdate},
	"delete salary_grades": {"salary_grades", ScopeDelete},
	"view settings":        {"settings", ScopeView},
	"manage page settings": {"settings", ScopeView | ScopeUpdate | ScopeDelete},

	// Org: the legacy strings do not always follow the generic verb mapping.
	"view companies":         {"company_profile", ScopeView},
	"manage company profile": {"company_profile", ScopeView | ScopeCreate | ScopeUpdate},
	"view work bases":        {"work_bases", ScopeView},
	"manage work bases":      {"work_bases", ScopeAll},

	// Employee: legacy verbs that do not follow the generic mapping.
	"terminate employees": {"employee_movements", ScopeCreate | ScopeUpdate},
	"view compensations":  {"employee_compensations", ScopeView},
	"manage compensations": {
		"employee_compensations", ScopeAll,
	},
	// Legacy frontend-only permission; kept so migration preserves access.
	"view employee data": {"employees", ScopeView},

	// Attendance: import logs and export are separate resources so role access
	// stays identical to the legacy permission strings.
	"import attendances": {"attendance_logs", ScopeCreate},
	"export attendances": {"attendance_export", ScopeView},

	// BPJS: legacy strings do not follow the generic mapping. Membership and
	// contributions are separate resources; export stays V-only for parity.
	"view employee bpjs": {"bpjs_membership", ScopeView},
	"edit employee bpjs": {"bpjs_membership", ScopeUpdate},
	"export bpjs":        {"bpjs_export", ScopeView},

	// Non-employee: the legacy process/export verbs do not map to the new
	// resource names.
	"manage non employee pph data": {"non_employee_income", ScopeAll},
	"export non employee pph":      {"non_employee_export", ScopeView},

	// PPh 21: the legacy verbs mix roster, report, and configuration access.
	"manage pph data":    {"pph_roster", ScopeUpdate | ScopeDelete},
	"generate pph":       {"pph_roster", ScopeCreate | ScopeUpdate},
	"export pph":         {"pph_export", ScopeView},
	"manage pph configs": {"pph_configs", ScopeAll},

	// Payroll (M11): legacy verbs that do not follow the generic mapping.
	"manage payroll periods":       {"payroll_periods", ScopeAll},
	"generate payroll":             {"payroll_records", ScopeCreate | ScopeUpdate},
	"edit payroll":                 {"payroll_records", ScopeUpdate},
	"close payroll":                {"payroll_records", ScopeUpdate},
	"lock payroll":                 {"payroll_records", ScopeUpdate},
	"unlock payroll":               {"payroll_records", ScopeUpdate},
	"print payslip":                {"payroll_payslips", ScopeView},
	"export payroll":               {"payroll_export", ScopeView},
	"manage payroll configs":       {"payroll_configs", ScopeAll},
	"manage payroll lock password": {"payroll_lock", ScopeView | ScopeUpdate},
	"view thr":                     {"payroll_thr", ScopeView},
	"generate thr":                 {"payroll_thr", ScopeCreate | ScopeUpdate},
	"manage thr configs":           {"payroll_configs", ScopeAll},
	"export thr":                   {"payroll_export", ScopeView},

	// Report (M12): report access and export are separate resources. Export and
	// print are read-only actions, so both map to the V-only report_export.
	"view reports":          {"reports", ScopeView},
	"export reports":        {"report_export", ScopeView},
	"print reports":         {"report_export", ScopeView},
	"view payroll reports":  {"payroll_reports", ScopeView},
	"manage report configs": {"report_configs", ScopeView | ScopeCreate | ScopeUpdate},

	// Dashboard access and switch.
	"view admin dashboard":      {"admin.dashboard", ScopeView},
	"view supervisor dashboard": {"supervisor.dashboard", ScopeView},
	"switch application":        {"dashboard.switch", ScopeView},

	// Legacy process verbs whose resource is not the literal rest of the string.
	"adjust supervisor attendance": {"supervisor_attendance", ScopeUpdate},
	"pay supervisor contracts":     {"supervisor_contracts", ScopeUpdate},
}

// multiScopes maps one legacy permission to more than one resource. Karyawan
// Titipan and Karyawan Extra share the old `karyawan titipan` permission; the
// migration must preserve access to both pages.
var multiScopes = map[string][]explicitScope{
	"view karyawan titipan": {
		{"karyawan_titipan", ScopeView},
		{"karyawan_extra", ScopeView},
	},
	"manage karyawan titipan": {
		{"karyawan_titipan", ScopeAll},
		{"karyawan_extra", ScopeAll},
	},
	// `view bpjs` historically opened both the contribution page and the
	// configuration list API. Keep that access with a read-only config scope.
	"view bpjs": {
		{"bpjs_contributions", ScopeView},
		{"bpjs_configs", ScopeView},
	},
	// `view non employees` historically opened Data, PPh, and Laporan pages.
	"view non employees": {
		{"non_employees", ScopeView},
		{"non_employee_income", ScopeView},
		{"non_employee_report", ScopeView},
	},
	// `view pph` historically opened the roster, annual report, and the
	// configuration page (even when the sidebar hid Configuration).
	"view pph": {
		{"pph_roster", ScopeView},
		{"pph_report", ScopeView},
		{"pph_configs", ScopeView},
	},
	// Payroll reading is split into period and record resources; both are
	// needed to open the pay-period dropdown and the payroll page.
	"view payroll": {
		{"payroll_periods", ScopeView},
		{"payroll_records", ScopeView},
	},
}

// retiredPermissions are old strings whose routes/features were removed.
// They are reported separately by the migration command, not as unknown.
var retiredPermissions = map[string]bool{
	"manage employee reserves": true,
	"approve kasbon":           true,
	"disburse kasbon":          true,
	"pay kasbon installments":  true,
	"push kasbon to payroll":   true,
	// Attendance permissions with no route (M7).
	"manage overtime":    true,
	"approve overtime":   true,
	"unlock attendances": true,
	// BPJS permission with no route (M8).
	"manage bpjs membership": true,
}

// PermissionResource is one resource/scope pair produced by a legacy
// permission string. One permission may produce more than one pair.
type PermissionResource struct {
	Resource string
	Scope    Scope
}

func IsRetiredPermission(permission string) bool {
	return retiredPermissions[strings.TrimSpace(permission)]
}

// PermissionScopes maps a legacy Spatie permission string to every resource
// and scope it grants. Unknown verbs return an empty slice.
func PermissionScopes(permission string) []PermissionResource {
	p := strings.TrimSpace(permission)
	if p == "" || retiredPermissions[p] {
		return nil
	}
	if entries, found := multiScopes[p]; found {
		out := make([]PermissionResource, 0, len(entries))
		for _, e := range entries {
			out = append(out, PermissionResource{Resource: e.resource, Scope: e.scope})
		}
		return out
	}
	if e, found := explicitScopes[p]; found {
		return []PermissionResource{{Resource: e.resource, Scope: e.scope}}
	}

	action, rest, found := strings.Cut(p, " ")
	if !found {
		return nil
	}
	resource := strings.ReplaceAll(strings.TrimSpace(rest), " ", "_")
	if resource == "" {
		return nil
	}

	switch action {
	case "view", "export", "print":
		return []PermissionResource{{resource, ScopeView}}
	case "create", "import", "generate", "sync", "calculate", "process":
		return []PermissionResource{{resource, ScopeCreate}}
	case "edit", "update", "approve", "close", "lock", "unlock", "terminate", "cancel",
		"adjust", "disburse", "pay", "push":
		return []PermissionResource{{resource, ScopeUpdate}}
	case "delete":
		return []PermissionResource{{resource, ScopeDelete}}
	case "manage":
		return []PermissionResource{{resource, ScopeAll}}
	default:
		return nil
	}
}

// PermissionScope maps a legacy permission to its first resource+scope. It is
// kept for callers that only need the primary mapping; use PermissionScopes
// when one permission can grant multiple resources.
func PermissionScope(permission string) (resource string, scope Scope, ok bool) {
	entries := PermissionScopes(permission)
	if len(entries) == 0 {
		return "", 0, false
	}
	return entries[0].Resource, entries[0].Scope, true
}

// NormalizeScopes builds the per-resource bitmask and enforces the V rule:
// when View is absent, Create/Update/Delete are discarded.
func NormalizeScopes(permissions []string) map[string]Scope {
	scopes := map[string]Scope{}
	for _, permission := range permissions {
		for _, entry := range PermissionScopes(permission) {
			scopes[entry.Resource] |= entry.Scope
		}
	}
	for resource, scope := range scopes {
		if !scope.Has(ScopeView) {
			delete(scopes, resource)
		}
	}
	return scopes
}

func scopeMapJSON(scopes map[string]Scope) map[string]int {
	out := make(map[string]int, len(scopes))
	for resource, scope := range scopes {
		out[resource] = int(scope)
	}
	return out
}
