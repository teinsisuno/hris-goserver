package schedule

import (
	"net/http"
	"time"

	"hris/internal/httpx"
)

type employeeLite struct {
	ID           int64   `gorm:"column:id"`
	Name         string  `gorm:"column:name"`
	EmployeeCode string  `gorm:"column:employee_code"`
	Nik          *string `gorm:"column:nik"`
	NoUrut       *int64  `gorm:"column:no_urut"`
}

type placement struct {
	EmployeeID     int64
	DepartmentID   *int64
	DepartmentName *string
}

// placements returns the placement row that applies on the given date (or the
// latest placement when effectiveOn is empty), first row per employee.
func (h *handler) placements(employeeIDs []int64, effectiveOn string, latest bool) map[int64]placement {
	out := map[int64]placement{}
	if len(employeeIDs) == 0 {
		return out
	}
	sql := `SELECT h.employee_id, h.department_id, d.name AS department_name
		FROM employee_work_histories h
		LEFT JOIN departments d ON d.id = h.department_id AND d.deleted_at IS NULL
		WHERE h.deleted_at IS NULL AND h.employee_id IN ?`
	args := []any{employeeIDs}
	if effectiveOn != "" {
		sql += ` AND h.start_date <= ? AND (h.end_date IS NULL OR h.end_date >= ?)`
		args = append(args, effectiveOn, effectiveOn)
	}
	sql += ` ORDER BY h.start_date DESC, h.id DESC`
	var rows []struct {
		EmployeeID     int64   `gorm:"column:employee_id"`
		DepartmentID   *int64  `gorm:"column:department_id"`
		DepartmentName *string `gorm:"column:department_name"`
	}
	h.deps.DB.Raw(sql, args...).Scan(&rows)
	for _, row := range rows {
		if _, seen := out[row.EmployeeID]; !seen {
			out[row.EmployeeID] = placement{
				EmployeeID:     row.EmployeeID,
				DepartmentID:   row.DepartmentID,
				DepartmentName: row.DepartmentName,
			}
		}
	}
	return out
}

func (h *handler) rosterEmployees(ids []int64) []employeeLite {
	if len(ids) == 0 {
		return []employeeLite{}
	}
	var rows []employeeLite
	h.deps.DB.Table("employees").
		Select("id, name, employee_code, nik, no_urut").
		Where("deleted_at IS NULL AND id IN ?", ids).
		Order("no_urut").Order("name").Scan(&rows)
	if rows == nil {
		rows = []employeeLite{}
	}
	return rows
}

// loadRosterRows reads roster rows (optionally restricted to employees) in a
// date range joined with shift details. Duplicates are left intact; callers use
// pickRoster/groupRosterPicks to resolve them deterministically.
func (h *handler) loadRosterRows(start, end string, employeeIDs []int64) []rosterRow {
	sql := `SELECT ` + rosterGridCols + `
		FROM sch_employee_shift_rosters r
		LEFT JOIN sch_shifts s ON s.id = r.shift_id AND s.deleted_at IS NULL
		WHERE r.deleted_at IS NULL AND r.date BETWEEN ? AND ?`
	args := []any{start, end}
	if employeeIDs != nil {
		if len(employeeIDs) == 0 {
			return []rosterRow{}
		}
		sql += ` AND r.employee_id IN ?`
		args = append(args, employeeIDs)
	}
	sql += ` ORDER BY r.employee_id, r.date, r.id`
	var rows []rosterRow
	h.deps.DB.Raw(sql, args...).Scan(&rows)
	if rows == nil {
		rows = []rosterRow{}
	}
	return rows
}

func (h *handler) getRoster(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	year := httpx.QueryInt(r, "year", now.Year())
	month := httpx.QueryInt(r, "month", int(now.Month()))
	workBaseID, ok := h.bindWorkBase(w, r)
	if !ok {
		return
	}
	p, ok := h.periodFor(w, int64(year), int64(month))
	if !ok {
		return
	}

	ids := h.periodEmployeeIDs(p, workBaseID)
	// Only employees who already have roster rows appear on the grid.
	if len(ids) > 0 {
		var withRoster []int64
		h.deps.DB.Raw(`SELECT DISTINCT e.id FROM employees e
			WHERE e.deleted_at IS NULL AND e.id IN ?
			AND EXISTS (SELECT 1 FROM sch_employee_shift_rosters rr
				WHERE rr.employee_id = e.id AND rr.deleted_at IS NULL
				AND rr.date BETWEEN ? AND ?)`, ids, p.Start, p.End).Scan(&withRoster)
		ids = withRoster
	}

	employees := h.rosterEmployees(ids)
	placements := h.placements(ids, p.End, false)
	allRows := h.loadRosterRows(p.Start, p.End, nil)
	byEmployee := map[int64]map[string]*rosterRow{}

	// collapse duplicates per employee+date deterministically
	perEmp := map[int64][]rosterRow{}
	for _, row := range allRows {
		perEmp[row.EmployeeID] = append(perEmp[row.EmployeeID], row)
	}
	for empID, rows := range perEmp {
		picks := groupRosterPicks(rows)
		byEmployee[empID] = picks
	}

	startDate, _ := time.Parse("2006-01-02", p.Start)
	endDate, _ := time.Parse("2006-01-02", p.End)
	dates := dateStrings(startDate, endDate)

	out := make([]httpx.H, 0, len(employees))
	for _, emp := range employees {
		picks := byEmployee[emp.ID]
		schedule := make([]any, 0, len(dates))
		var employeePattern *int64
		for _, date := range dates {
			row := picks[date]
			if row == nil {
				schedule = append(schedule, nil)
				continue
			}
			hasShift := row.ShiftID != nil && row.ShiftJoinCode != nil
			code := "NS"
			name := "Non Shift"
			external := row.ExternalCode
			if hasShift {
				code = *row.ShiftJoinCode
				if row.ShiftJoinName != nil {
					name = *row.ShiftJoinName
				}
			} else if row.IsHoliday {
				code = "L"
				name = "Libur"
			}
			if external == nil {
				if row.IsHoliday {
					l := "L"
					external = &l
				} else {
					dash := "-"
					external = &dash
				}
			}
			isOff := row.IsHoliday || (hasShift && row.ShiftJoinIsDayoff != nil && *row.ShiftJoinIsDayoff)
			schedule = append(schedule, httpx.H{
				"date":            date,
				"code":            code,
				"name":            name,
				"external_code":   external,
				"is_off":          isOff,
				"shift_id":        row.ShiftID,
				"work_pattern_id": row.WorkPatternID,
			})
		}
		// latest non-null pattern (by date, then id)
		var latestDate string
		var latestID int64
		for _, row := range picks {
			if row.WorkPatternID == nil {
				continue
			}
			if latestDate == "" || row.Date > latestDate ||
				(row.Date == latestDate && row.ID > latestID) {
				latestDate = row.Date
				latestID = row.ID
				employeePattern = row.WorkPatternID
			}
		}

		pl := placements[emp.ID]
		deptName := "-"
		var deptID *int64
		if pl.DepartmentName != nil {
			deptName = *pl.DepartmentName
		}
		if pl.DepartmentID != nil {
			deptID = pl.DepartmentID
		}
		out = append(out, httpx.H{
			"id":              emp.ID,
			"name":            emp.Name,
			"nik":             emp.EmployeeCode,
			"department":      deptName,
			"department_id":   deptID,
			"work_pattern_id": employeePattern,
			"schedule":        schedule,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) getRosterEmployees(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	year := httpx.QueryInt(r, "year", now.Year())
	month := httpx.QueryInt(r, "month", int(now.Month()))
	if month < 1 || month > 12 {
		httpx.Validation(w, map[string][]string{"month": {"The month must be between 1 and 12."}})
		return
	}
	workBaseID, ok := h.bindWorkBase(w, r)
	if !ok {
		return
	}
	p, ok := h.periodFor(w, int64(year), int64(month))
	if !ok {
		return
	}
	ids := h.periodEmployeeIDs(p, workBaseID)
	employees := h.rosterEmployees(ids)
	placements := h.placements(ids, p.End, false)

	out := make([]httpx.H, 0, len(employees))
	for _, emp := range employees {
		pl := placements[emp.ID]
		var department any
		if pl.DepartmentID != nil {
			name := ""
			if pl.DepartmentName != nil {
				name = *pl.DepartmentName
			}
			department = httpx.H{"id": *pl.DepartmentID, "name": name}
		}
		out = append(out, httpx.H{
			"id":            emp.ID,
			"name":          emp.Name,
			"employee_code": emp.EmployeeCode,
			"nik":           emp.Nik,
			"department":    department,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

type rosterPatternRow struct {
	ID            int64  `gorm:"column:id"`
	EmployeeID    int64  `gorm:"column:employee_id"`
	Date          string `gorm:"column:date"`
	WorkPatternID *int64 `gorm:"column:work_pattern_id"`
	IsLeave       bool   `gorm:"column:is_leave"`
	IsPermit      bool   `gorm:"column:is_permit"`
}

func resolveRosterPattern(rows []rosterPatternRow) *int64 {
	var bestWithPattern *rosterPatternRow
	var bestAny *rosterPatternRow
	for i := range rows {
		row := &rows[i]
		if row.WorkPatternID == nil {
			continue
		}
		if bestAny == nil || row.Date > bestAny.Date || (row.Date == bestAny.Date && row.ID > bestAny.ID) {
			bestAny = row
		}
		if row.IsLeave || row.IsPermit {
			continue
		}
		if bestWithPattern == nil || row.Date > bestWithPattern.Date ||
			(row.Date == bestWithPattern.Date && row.ID > bestWithPattern.ID) {
			bestWithPattern = row
		}
	}
	if bestWithPattern != nil {
		return bestWithPattern.WorkPatternID
	}
	if bestAny != nil {
		return bestAny.WorkPatternID
	}
	return nil
}

func (h *handler) getWorkPatternAssignments(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	year := httpx.QueryInt(r, "year", now.Year())
	month := httpx.QueryInt(r, "month", int(now.Month()))
	workBaseID, ok := h.bindWorkBase(w, r)
	if !ok {
		return
	}
	p, ok := h.periodFor(w, int64(year), int64(month))
	if !ok {
		return
	}
	ids := h.periodEmployeeIDs(p, workBaseID)
	employees := h.rosterEmployees(ids)
	placements := h.placements(ids, p.End, false)

	var patternRows []rosterPatternRow
	if len(ids) > 0 {
		h.deps.DB.Raw(`SELECT id, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
			work_pattern_id, is_leave, is_permit
			FROM sch_employee_shift_rosters
			WHERE deleted_at IS NULL AND date BETWEEN ? AND ? AND employee_id IN ?
			ORDER BY employee_id, date, id`, p.Start, p.End, ids).Scan(&patternRows)
	}
	byEmp := map[int64][]rosterPatternRow{}
	for _, row := range patternRows {
		byEmp[row.EmployeeID] = append(byEmp[row.EmployeeID], row)
	}

	out := make([]httpx.H, 0, len(employees))
	for _, emp := range employees {
		pl := placements[emp.ID]
		deptName := "-"
		if pl.DepartmentName != nil {
			deptName = *pl.DepartmentName
		}
		out = append(out, httpx.H{
			"id":              emp.ID,
			"name":            emp.Name,
			"employee_code":   emp.EmployeeCode,
			"department":      deptName,
			"department_id":   pl.DepartmentID,
			"work_pattern_id": resolveRosterPattern(byEmp[emp.ID]),
			"roster_rows":     len(byEmp[emp.ID]),
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"period": httpx.H{
			"start": p.Start,
			"end":   p.End,
			"year":  year,
			"month": month,
		},
		"employees": out,
	}})
}
