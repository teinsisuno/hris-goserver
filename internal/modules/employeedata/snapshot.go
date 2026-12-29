package employeedata

import (
	"database/sql"
	"encoding/json"
	"math"
	"strings"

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

func (s salarySnapshot) componentValue(code string) (float64, bool) {
	for _, c := range s.Components {
		if strings.EqualFold(c.Code, code) {
			return c.Nominal, true
		}
	}
	return 0, false
}

type periodMemberRef struct {
	ID         int64
	EmployeeID int64
}

// isInsentifComponent reports whether a salary component takes its value from
// the insentif source (konektor column "insentif" or the INSENTIF code).
func isInsentifComponent(c componentDef) bool {
	if c.upperCode() == "INSENTIF" {
		return true
	}
	return c.Template == "konektor" && strings.EqualFold(strings.TrimSpace(c.config().Kolom), "insentif")
}

// snapshotNominal resolves a component's nominal for a period member. Insentif
// has two sources: a non-zero manual_insentif wins; when it is 0/null the
// hak komponen value (non-manual salary insentif) is used.
func snapshotNominal(c componentDef, hakKomponen, manualInsentif float64) float64 {
	if manualInsentif > 0 && isInsentifComponent(c) {
		return manualInsentif
	}
	return hakKomponen
}

// manualInsentifForEmployeesDB loads manual_insentif per employee for one pay
// period. Employees without a member row resolve to 0 (fallback to hak komponen).
func (h *handler) manualInsentifForEmployeesDB(db *gorm.DB, periodID int64, employeeIDs []int64) (map[int64]float64, error) {
	out := map[int64]float64{}
	if periodID <= 0 || len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Manual     float64 `gorm:"column:manual_insentif"`
	}
	if err := db.Table("employee_period_members").
		Select("employee_id, COALESCE(manual_insentif, 0) AS manual_insentif").
		Where("pay_period_id = ? AND employee_id IN ?", periodID, employeeIDs).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.Manual > 0 {
			out[row.EmployeeID] = row.Manual
		} else if _, exists := out[row.EmployeeID]; !exists {
			out[row.EmployeeID] = 0
		}
	}
	return out, nil
}

// buildGroupsSnapshots copies the employee's active group memberships from
// employee_group_members into a JSON array, without filtering by period start
// date. Only labels that are configured as active tabs in
// employee_group_settings are included (when any settings exist). If several
// active rows exist for the same group_label, the record with the largest
// start_date (tie-break largest id) wins.
func (h *handler) buildGroupsSnapshots(db *gorm.DB, p *payPeriod, employeeIDs []int64) (map[int64][]byte, error) {
	out := make(map[int64][]byte, len(employeeIDs))
	for _, id := range employeeIDs {
		out[id] = []byte("[]")
	}
	if len(employeeIDs) == 0 || p == nil {
		return out, nil
	}
	var rows []struct {
		ID            int64          `gorm:"column:id"`
		EmployeeID    int64          `gorm:"column:employee_id"`
		Label         string         `gorm:"column:group_label"`
		MasterID      int64          `gorm:"column:master_id"`
		Code          string         `gorm:"column:code"`
		Name          string         `gorm:"column:name"`
		WorkPatternID sql.NullInt64  `gorm:"column:work_pattern_id"`
		StartDate     sql.NullString `gorm:"column:start_date"`
	}
	err := db.Raw(`SELECT gm.id, gm.employee_id, g.group_label, g.id AS master_id, g.code, g.name, g.work_pattern_id,
			DATE_FORMAT(gm.start_date,'%Y-%m-%d') AS start_date
		FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id AND g.deleted_at IS NULL
		WHERE gm.deleted_at IS NULL AND gm.employee_id IN ?
		  AND (
			NOT EXISTS (SELECT 1 FROM employee_group_settings s
				WHERE s.deleted_at IS NULL AND s.group_label IS NOT NULL AND s.group_label <> '')
			OR EXISTS (SELECT 1 FROM employee_group_settings s
				WHERE s.deleted_at IS NULL AND s.group_label = g.group_label)
		  )
		ORDER BY gm.employee_id, gm.id`, employeeIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	type memberKey struct {
		EmployeeID int64
		Label      string
	}
	best := map[memberKey]int{}
	for i, row := range rows {
		key := memberKey{row.EmployeeID, row.Label}
		cur, exists := best[key]
		if !exists || row.StartDate.String > rows[cur].StartDate.String ||
			(row.StartDate.String == rows[cur].StartDate.String && row.ID > rows[cur].ID) {
			best[key] = i
		}
	}
	byEmp := map[int64][]periodGroupSnapshot{}
	emitted := map[memberKey]bool{}
	for i, row := range rows {
		key := memberKey{row.EmployeeID, row.Label}
		if best[key] != i || emitted[key] {
			continue
		}
		emitted[key] = true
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
	manualInsentif, err := h.manualInsentifForEmployeesDB(db, p.ID, employeeIDs)
	if err != nil {
		return nil, err
	}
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
		manual := manualInsentif[empID]
		for _, c := range comps[empID] {
			code := c.upperCode()
			if code == "" {
				continue
			}
			nominal := snapshotNominal(c, values[code], manual)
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
	groupSnapshots, err := h.buildGroupsSnapshots(db, p, ids)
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
