package attendance

import (
	"encoding/json"
	"strings"
)

type periodGroupSnapshotEntry struct {
	Code string `json:"code"`
}

// parsePeriodGroupCodes extracts the non-empty, unique group codes from the
// JSON snapshot stored in employee_period_members.groups. NULL, empty, or
// invalid snapshots yield no codes (pure snapshot, no fallback to live
// employee_group_members).
func parsePeriodGroupCodes(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var entries []periodGroupSnapshotEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, entry := range entries {
		code := strings.TrimSpace(entry.Code)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}

// periodGroupCodesByEmployee returns each employee's snapshot group codes for
// the given pay period (optionally narrowed to one work base). Employees with
// a NULL, empty, or invalid snapshot are omitted.
func (h *handler) periodGroupCodesByEmployee(periodID, workBaseID int64) map[int64][]string {
	out := map[int64][]string{}
	if periodID <= 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Groups     []byte `gorm:"column:groups"`
	}
	q := "SELECT employee_id, `groups` FROM employee_period_members WHERE pay_period_id = ?"
	args := []any{periodID}
	if workBaseID > 0 {
		q += " AND work_base_id = ?"
		args = append(args, workBaseID)
	}
	if err := h.deps.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return out
	}
	for _, row := range rows {
		codes := parsePeriodGroupCodes(row.Groups)
		if len(codes) == 0 {
			continue
		}
		out[row.EmployeeID] = mergeGroupCodes(out[row.EmployeeID], codes)
	}
	return out
}

func mergeGroupCodes(existing, add []string) []string {
	if len(existing) == 0 {
		return add
	}
	seen := map[string]bool{}
	for _, code := range existing {
		seen[code] = true
	}
	for _, code := range add {
		if seen[code] {
			continue
		}
		seen[code] = true
		existing = append(existing, code)
	}
	return existing
}

// filterEmployeeIDsByGroupCodes keeps the ids whose snapshot codes intersect
// codes. An empty codes slice means no filtering; a slice with only blank
// codes matches nobody.
func filterEmployeeIDsByGroupCodes(ids []int64, byEmp map[int64][]string, codes []string) []int64 {
	if len(codes) == 0 {
		return ids
	}
	want := map[string]bool{}
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code != "" {
			want[code] = true
		}
	}
	if len(want) == 0 {
		return []int64{}
	}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		for _, code := range byEmp[id] {
			if want[code] {
				out = append(out, id)
				break
			}
		}
	}
	return out
}
