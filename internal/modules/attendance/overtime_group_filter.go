package attendance

import (
	"fmt"
	"net/http"
	"strings"
)

// overtimeGroupParams reads the optional group filter from the query string.
// Codes are repeated keys: `?group_label=X&group_codes[]=A&group_codes[]=B`.
func overtimeGroupParams(r *http.Request) (label string, codes []string) {
	q := r.URL.Query()
	return strings.TrimSpace(q.Get("group_label")), q["group_codes[]"]
}

// applyOvertimeGroupFilter narrows employeeIDs using the period group snapshot
// when a payroll period is selected. Without a period the legacy live
// employee_group_members clause is returned for the caller's query instead
// (the list ids stay unchanged).
func (h *handler) applyOvertimeGroupFilter(employeeIDs []int64, periodID, workBaseID int64, label string, codes []string) ([]int64, string, []any) {
	if periodID > 0 {
		if strings.TrimSpace(label) == "" || len(codes) == 0 {
			return employeeIDs, "", nil
		}
		entries := h.periodGroupEntriesByEmployee(periodID, workBaseID)
		return filterEmployeeIDsByGroupSnapshot(employeeIDs, entries, label, codes), "", nil
	}
	clause, args := overtimeGroupFilter("e.id", label, codes)
	return employeeIDs, clause, args
}

// overtimeGroupFilter builds an EXISTS clause that keeps employees belonging
// to any of the given master-group codes under `label`. An empty label or no
// usable codes means "no filter" — the caller's query stays as it was.
//
// `employeeColumn` is a trusted SQL identifier supplied by the caller
// (e.g. "e.id", "p.employee_id"), never user input.
func overtimeGroupFilter(employeeColumn, label string, codes []string) (clause string, args []any) {
	label = strings.TrimSpace(label)

	clean := make([]string, 0, len(codes))
	seen := map[string]bool{}
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		clean = append(clean, code)
	}

	if label == "" || len(clean) == 0 {
		return "", nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(clean)), ",")
	clause = fmt.Sprintf(`EXISTS (SELECT 1 FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE gm.employee_id = %s AND gm.deleted_at IS NULL AND g.deleted_at IS NULL
		  AND g.is_active = 1 AND g.group_label = ? AND g.code IN (%s))`, employeeColumn, placeholders)

	args = make([]any, 0, len(clean)+1)
	args = append(args, label)
	for _, code := range clean {
		args = append(args, code)
	}
	return clause, args
}
