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

	// Dashboard access and switch.
	"view admin dashboard":      {"admin.dashboard", ScopeView},
	"view supervisor dashboard": {"supervisor.dashboard", ScopeView},
	"switch application":        {"dashboard.switch", ScopeView},

	// Legacy process verbs whose resource is not the literal rest of the string.
	"adjust supervisor attendance": {"supervisor_attendance", ScopeUpdate},
	"disburse kasbon":              {"kasbon", ScopeUpdate},
	"pay kasbon installments":      {"kasbon", ScopeUpdate},
	"pay supervisor contracts":     {"supervisor_contracts", ScopeUpdate},
	"push kasbon to payroll":       {"kasbon", ScopeUpdate},
}

// PermissionScope maps a legacy Spatie permission string to resource+scope.
// Unknown verbs return ok=false and are ignored by normalization.
func PermissionScope(permission string) (resource string, scope Scope, ok bool) {
	p := strings.TrimSpace(permission)
	if p == "" {
		return "", 0, false
	}
	if e, found := explicitScopes[p]; found {
		return e.resource, e.scope, true
	}

	action, rest, found := strings.Cut(p, " ")
	if !found {
		return "", 0, false
	}
	resource = strings.ReplaceAll(strings.TrimSpace(rest), " ", "_")
	if resource == "" {
		return "", 0, false
	}

	switch action {
	case "view", "export", "print":
		return resource, ScopeView, true
	case "create", "import", "generate", "sync", "calculate", "process":
		return resource, ScopeCreate, true
	case "edit", "update", "approve", "close", "lock", "unlock", "terminate", "cancel",
		"adjust", "disburse", "pay", "push":
		return resource, ScopeUpdate, true
	case "delete":
		return resource, ScopeDelete, true
	case "manage":
		return resource, ScopeAll, true
	default:
		return "", 0, false
	}
}

// NormalizeScopes builds the per-resource bitmask and enforces the V rule:
// when View is absent, Create/Update/Delete are discarded.
func NormalizeScopes(permissions []string) map[string]Scope {
	scopes := map[string]Scope{}
	for _, permission := range permissions {
		resource, scope, ok := PermissionScope(permission)
		if !ok {
			continue
		}
		scopes[resource] |= scope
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
