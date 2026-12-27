package attendance

import (
	"encoding/json"
	"strings"
)

type periodGroupSnapshotEntry struct {
	Label string `json:"label"`
	Code  string `json:"code"`
}

// parsePeriodGroupEntries extracts the non-empty, unique (label, code) pairs
// from the JSON snapshot stored in employee_period_members.groups. NULL, empty,
// or invalid snapshots yield no entries (pure snapshot, no fallback to live
// employee_group_members). Entries without a label or code are ignored.
func parsePeriodGroupEntries(raw []byte) []periodGroupSnapshotEntry {
	if len(raw) == 0 {
		return nil
	}
	var entries []periodGroupSnapshotEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil
	}
	seen := map[periodGroupSnapshotEntry]bool{}
	var out []periodGroupSnapshotEntry
	for _, entry := range entries {
		entry.Label = strings.TrimSpace(entry.Label)
		entry.Code = strings.TrimSpace(entry.Code)
		if entry.Label == "" || entry.Code == "" || seen[entry] {
			continue
		}
		seen[entry] = true
		out = append(out, entry)
	}
	return out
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

// periodGroupEntriesByEmployee returns each employee's (label, code) snapshot
// entries for the given pay period (optionally narrowed to one work base).
// Employees with a NULL, empty, or invalid snapshot are omitted.
func (h *handler) periodGroupEntriesByEmployee(periodID, workBaseID int64) map[int64][]periodGroupSnapshotEntry {
	out := map[int64][]periodGroupSnapshotEntry{}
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
		entries := parsePeriodGroupEntries(row.Groups)
		if len(entries) == 0 {
			continue
		}
		out[row.EmployeeID] = mergeGroupEntries(out[row.EmployeeID], entries)
	}
	return out
}

func mergeGroupEntries(existing, add []periodGroupSnapshotEntry) []periodGroupSnapshotEntry {
	if len(existing) == 0 {
		return add
	}
	seen := map[periodGroupSnapshotEntry]bool{}
	for _, entry := range existing {
		seen[entry] = true
	}
	for _, entry := range add {
		if seen[entry] {
			continue
		}
		seen[entry] = true
		existing = append(existing, entry)
	}
	return existing
}

// filterEmployeeIDsByGroupSnapshot keeps the ids whose period snapshot has an
// entry matching both label and one of codes. An empty label or no usable
// codes means no filtering (same semantics as overtimeGroupFilter). Missing,
// NULL, empty, or invalid snapshots never match (pure snapshot).
func filterEmployeeIDsByGroupSnapshot(ids []int64, byEmp map[int64][]periodGroupSnapshotEntry, label string, codes []string) []int64 {
	label = strings.TrimSpace(label)
	if label == "" {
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
		return ids
	}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		for _, entry := range byEmp[id] {
			if entry.Label == label && want[entry.Code] {
				out = append(out, id)
				break
			}
		}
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
