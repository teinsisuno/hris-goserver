package employeedata

import (
	"database/sql"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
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

type salarySnapshotSegment struct {
	Key            string                    `json:"key"`
	StartDate      string                    `json:"start_date,omitempty"`
	EndDate        string                    `json:"end_date,omitempty"`
	EffectiveDate  string                    `json:"effective_date,omitempty"`
	SalaryRecordID int64                     `json:"salary_record_id,omitempty"`
	Components     []salarySnapshotComponent `json:"components"`
	Total          float64                   `json:"total"`
}

type salarySnapshot struct {
	EffectiveDate  string                    `json:"effective_date,omitempty"`
	SalaryRecordID int64                     `json:"salary_record_id,omitempty"`
	Components     []salarySnapshotComponent `json:"components"`
	Total          float64                   `json:"total"`
	Segments       []salarySnapshotSegment   `json:"segments,omitempty"`
}

func (s salarySnapshotSegment) componentValue(code string) (float64, bool) {
	for _, c := range s.Components {
		if strings.EqualFold(c.Code, code) {
			return c.Nominal, true
		}
	}
	return 0, false
}

func (s salarySnapshot) componentValue(code string) (float64, bool) {
	for _, c := range s.Components {
		if strings.EqualFold(c.Code, code) {
			return c.Nominal, true
		}
	}
	return 0, false
}

func snapshotComponentsPayload(list []salarySnapshotComponent) []httpx.H {
	out := make([]httpx.H, 0, len(list))
	for _, c := range list {
		out = append(out, httpx.H{"code": c.Code, "name": c.Name, "nominal": c.Nominal})
	}
	return out
}

func snapshotSegmentsPayload(list []salarySnapshotSegment) []httpx.H {
	out := make([]httpx.H, 0, len(list))
	for _, s := range list {
		out = append(out, httpx.H{
			"key":            s.Key,
			"start_date":     s.StartDate,
			"end_date":       s.EndDate,
			"effective_date": s.EffectiveDate,
			"components":     snapshotComponentsPayload(s.Components),
			"total":          s.Total,
		})
	}
	return out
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

type salarySegmentRange struct {
	Key   string
	Start string
	End   string
}

// salarySegmentRanges mirrors payroll buildSegments: a split period has segment
// A from the period start to the end of that calendar month and segment B from
// the first day of the end month to the period end.
func salarySegmentRanges(p *payPeriod) []salarySegmentRange {
	if p == nil || !p.IsSplit || p.StartDate == "" || p.EndDate == "" {
		return nil
	}
	return []salarySegmentRange{
		{Key: "A", Start: p.StartDate, End: endOfMonthDate(p.StartDate)},
		{Key: "B", Start: startOfMonthDate(p.EndDate), End: p.EndDate},
	}
}

func endOfMonthDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location()).
		AddDate(0, 0, -1).Format("2006-01-02")
}

func startOfMonthDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).Format("2006-01-02")
}

// periodForMonthDB resolves the pay period whose period_year/period_month match
// the YYYY-MM prefix, falling back to fallback when no such period exists.
func periodForMonthDB(db *gorm.DB, ym string, fallback *payPeriod) *payPeriod {
	if len(ym) < 7 {
		return fallback
	}
	year, err1 := strconv.Atoi(ym[:4])
	month, err2 := strconv.Atoi(ym[5:7])
	if err1 != nil || err2 != nil {
		return fallback
	}
	var p payPeriod
	if err := db.Table("pay_periods").Select(periodSelect).
		Where("period_year = ? AND period_month = ? AND deleted_at IS NULL", year, month).
		Take(&p).Error; err != nil {
		return fallback
	}
	return &p
}

// salarySegmentsForDB resolves the per-segment snapshot of a split period.
// Each segment uses the target month's period (same as payroll): segment A of
// January 2027 reads December 2026 entitlements and salary at that period's
// end date; segment B reads the split period itself.
func (h *handler) salarySegmentsForDB(db *gorm.DB, p *payPeriod, employeeIDs []int64, histories map[int64]historyRows) (map[int64][]salarySnapshotSegment, error) {
	out := map[int64][]salarySnapshotSegment{}
	ranges := salarySegmentRanges(p)
	if len(ranges) == 0 || len(employeeIDs) == 0 {
		return out, nil
	}
	manualInsentif, err := h.manualInsentifForEmployeesDB(db, p.ID, employeeIDs)
	if err != nil {
		return nil, err
	}
	for _, seg := range ranges {
		target := periodForMonthDB(db, seg.Start[:7], p)
		comps := h.entitlementsForDB(db, target.ID, employeeIDs)
		records := h.salaryRecordsForBeforeDB(db, employeeIDs, salaryCutoffDate(target))
		for _, empID := range employeeIDs {
			snap := salarySnapshotSegment{
				Key: seg.Key, StartDate: seg.Start, EndDate: seg.End,
				Components: []salarySnapshotComponent{},
			}
			rec, hasRec := records[empID]
			var recPtr *salaryRecordRow
			if hasRec {
				snap.EffectiveDate = rec.EffectiveDate
				snap.SalaryRecordID = rec.ID
				recPtr = &rec
			}
			tenure := tenureYearsFor(histories[empID].current(), target.EndDate)
			values := entitlementValues(comps[empID], recPtr, target, tenure)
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
			out[empID] = append(out[empID], snap)
		}
	}
	return out, nil
}

// buildSalarySnapshots resolves each employee's entitled components for the
// period and stores only the resulting nominal values (no template/config).
// Split periods additionally store one snapshot per segment; the top-level
// fields mirror the last segment for existing readers.
func (h *handler) buildSalarySnapshots(db *gorm.DB, p *payPeriod, employeeIDs []int64) (map[int64][]byte, error) {
	out := make(map[int64][]byte, len(employeeIDs))
	if len(employeeIDs) == 0 {
		return out, nil
	}
	histories := h.historiesForDB(db, employeeIDs)
	if p.IsSplit {
		segmentsByEmp, err := h.salarySegmentsForDB(db, p, employeeIDs, histories)
		if err != nil {
			return nil, err
		}
		for _, empID := range employeeIDs {
			snap := salarySnapshot{Components: []salarySnapshotComponent{}}
			if segs := segmentsByEmp[empID]; len(segs) > 0 {
				snap.Segments = segs
				last := segs[len(segs)-1]
				snap.EffectiveDate = last.EffectiveDate
				snap.SalaryRecordID = last.SalaryRecordID
				snap.Components = last.Components
				snap.Total = last.Total
			}
			raw, err := json.Marshal(snap)
			if err != nil {
				return nil, err
			}
			out[empID] = raw
		}
		return out, nil
	}
	comps := h.entitlementsForDB(db, p.ID, employeeIDs)
	records := h.salaryRecordsForBeforeDB(db, employeeIDs, salaryCutoffDate(p))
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
