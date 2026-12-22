package employeedata

import (
	"database/sql"
	"encoding/json"
	"math"

	"gorm.io/gorm"
)

type periodGroupSnapshot struct {
	Label         string `json:"label"`
	MasterID      int64  `json:"master_id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	WorkPatternID *int64 `json:"work_pattern_id,omitempty"`
}

type salarySnapshotComponent struct {
	Code    string  `json:"code"`
	Name    string  `json:"name,omitempty"`
	Nominal float64 `json:"nominal"`
}

type salarySnapshot struct {
	EffectiveDate  string                    `json:"effective_date,omitempty"`
	SalaryRecordID int64                     `json:"salary_record_id,omitempty"`
	Components     []salarySnapshotComponent `json:"components"`
	Total          float64                   `json:"total"`
}

type periodMemberRef struct {
	ID         int64
	EmployeeID int64
}

// buildGroupsSnapshots copies the employee's active group memberships into a
// JSON array. One entry per group_label is kept: the master with the lowest id
// wins, so duplicate memberships in the same label collapse deterministically.
func (h *handler) buildGroupsSnapshots(db *gorm.DB, employeeIDs []int64) (map[int64][]byte, error) {
	out := make(map[int64][]byte, len(employeeIDs))
	for _, id := range employeeIDs {
		out[id] = []byte("[]")
	}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID    int64         `gorm:"column:employee_id"`
		Label         string        `gorm:"column:group_label"`
		MasterID      int64         `gorm:"column:id"`
		Code          string        `gorm:"column:code"`
		Name          string        `gorm:"column:name"`
		WorkPatternID sql.NullInt64 `gorm:"column:work_pattern_id"`
	}
	err := db.Raw(`SELECT gm.employee_id, g.group_label, g.id, g.code, g.name, g.work_pattern_id
		FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id AND g.deleted_at IS NULL
		WHERE gm.deleted_at IS NULL AND gm.employee_id IN ?
		ORDER BY gm.employee_id, g.id`, employeeIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	byEmp := map[int64][]periodGroupSnapshot{}
	seen := map[int64]map[string]bool{}
	for _, row := range rows {
		if seen[row.EmployeeID] == nil {
			seen[row.EmployeeID] = map[string]bool{}
		}
		if seen[row.EmployeeID][row.Label] {
			continue
		}
		seen[row.EmployeeID][row.Label] = true
		var wp *int64
		if row.WorkPatternID.Valid {
			v := row.WorkPatternID.Int64
			wp = &v
		}
		byEmp[row.EmployeeID] = append(byEmp[row.EmployeeID], periodGroupSnapshot{
			Label: row.Label, MasterID: row.MasterID, Code: row.Code, Name: row.Name, WorkPatternID: wp,
		})
	}
	for empID, groups := range byEmp {
		raw, err := json.Marshal(groups)
		if err != nil {
			return nil, err
		}
		out[empID] = raw
	}
	return out, nil
}

// buildSalarySnapshots resolves each employee's entitled components for the
// period and stores only the resulting nominal values (no template/config).
func (h *handler) buildSalarySnapshots(db *gorm.DB, p *payPeriod, employeeIDs []int64) (map[int64][]byte, error) {
	out := make(map[int64][]byte, len(employeeIDs))
	if len(employeeIDs) == 0 {
		return out, nil
	}
	comps := h.entitlementsForDB(db, p.ID, employeeIDs)
	records := h.salaryRecordsForBeforeDB(db, employeeIDs, p.StartDate)
	histories := h.historiesForDB(db, employeeIDs)
	for _, empID := range employeeIDs {
		snap := salarySnapshot{Components: []salarySnapshotComponent{}}
		rec, hasRec := records[empID]
		var recPtr *salaryRecordRow
		if hasRec {
			snap.EffectiveDate = rec.EffectiveDate
			snap.SalaryRecordID = rec.ID
			recPtr = &rec
		}
		tenure := tenureYearsFor(histories[empID].current(), p.EndDate)
		values := entitlementValues(comps[empID], recPtr, p, tenure)
		for _, c := range comps[empID] {
			code := c.upperCode()
			if code == "" {
				continue
			}
			nominal := values[code]
			snap.Components = append(snap.Components, salarySnapshotComponent{
				Code: code, Name: c.Name, Nominal: nominal,
			})
			snap.Total += nominal
		}
		snap.Total = math.Round(snap.Total*100) / 100
		raw, err := json.Marshal(snap)
		if err != nil {
			return nil, err
		}
		out[empID] = raw
	}
	return out, nil
}

// refreshSnapshotsForRows rebuilds the group and salary snapshots from current
// master data and writes them onto the given employee_period_members rows.
// Manual columns are never touched.
func (h *handler) refreshSnapshotsForRows(db *gorm.DB, p *payPeriod, rows []periodMemberRef) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	ids := make([]int64, 0, len(rows))
	seen := map[int64]bool{}
	for _, row := range rows {
		if !seen[row.EmployeeID] {
			seen[row.EmployeeID] = true
			ids = append(ids, row.EmployeeID)
		}
	}
	groupSnapshots, err := h.buildGroupsSnapshots(db, ids)
	if err != nil {
		return 0, err
	}
	salarySnapshots, err := h.buildSalarySnapshots(db, p, ids)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, row := range rows {
		res := db.Exec(`UPDATE employee_period_members
			SET `+"`groups`"+` = ?, salary_snapshot = ? WHERE id = ?`,
			groupSnapshots[row.EmployeeID], salarySnapshots[row.EmployeeID], row.ID)
		if res.Error != nil {
			return updated, res.Error
		}
		updated += int(res.RowsAffected)
	}
	return updated, nil
}
