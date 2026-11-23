package schedule

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

type groupPattern struct {
	ID           int64  `gorm:"column:id" json:"id"`
	Code         string `gorm:"column:code" json:"code"`
	Name         string `gorm:"column:name" json:"name"`
	EmployeeType string `gorm:"column:employee_type" json:"employee_type"`
}

type groupEmployeeRow struct {
	ID           int64  `gorm:"column:id"`
	Name         string `gorm:"column:name"`
	EmployeeCode string `gorm:"column:employee_code"`
	NoUrut       *int64 `gorm:"column:no_urut"`
}

type groupMembership struct {
	EmployeeID    int64  `gorm:"column:employee_id"`
	MasterID      int64  `gorm:"column:employee_group_master_id"`
	WorkPatternID *int64 `gorm:"column:work_pattern_id"`
}

func (h *handler) workPatternGroupIndex(w http.ResponseWriter, r *http.Request) {
	workBaseID, ok := h.bindWorkBase(w, r)
	if !ok {
		return
	}

	var patterns []groupPattern
	h.deps.DB.Table("sch_work_patterns").
		Select("id, code, name, COALESCE(employee_type,'') AS employee_type").
		Where("is_active = ? AND deleted_at IS NULL", true).
		Order("code").Scan(&patterns)
	if patterns == nil {
		patterns = []groupPattern{}
	}
	patternIDs := []int64{}
	for _, p := range patterns {
		patternIDs = append(patternIDs, p.ID)
	}

	sql := `SELECT e.id, e.name, e.employee_code, e.no_urut
		FROM employees e WHERE e.deleted_at IS NULL`
	args := []any{}
	if workBaseID != nil {
		sql += ` AND EXISTS (SELECT 1 FROM employee_work_histories h
			WHERE h.employee_id = e.id AND h.deleted_at IS NULL AND h.work_base_id = ?
			AND NOT EXISTS (SELECT 1 FROM employee_work_histories newer
				WHERE newer.employee_id = h.employee_id AND newer.deleted_at IS NULL
				AND (newer.start_date > h.start_date
					OR (newer.start_date = h.start_date AND newer.id > h.id))))`
		args = append(args, *workBaseID)
	}
	sql += ` ORDER BY e.no_urut, e.name`
	var employees []groupEmployeeRow
	h.deps.DB.Raw(sql, args...).Scan(&employees)
	if employees == nil {
		employees = []groupEmployeeRow{}
	}

	placements := h.placements(employeeIDsOf(employees), "", true)

	memberships := map[int64]groupMembership{}
	if len(employees) > 0 && len(patternIDs) > 0 {
		empIDs := employeeIDsOf(employees)
		msql := `SELECT m.employee_id, m.employee_group_master_id, g.work_pattern_id
			FROM employee_group_members m
			JOIN employee_group_masters g ON g.id = m.employee_group_master_id
			WHERE m.deleted_at IS NULL AND g.deleted_at IS NULL
			  AND m.employee_id IN ? AND g.work_pattern_id IN ?`
		margs := []any{empIDs, patternIDs}
		if workBaseID != nil {
			msql += ` AND g.work_base_id = ?`
			margs = append(margs, *workBaseID)
		}
		msql += ` ORDER BY m.employee_group_master_id`
		var rows []groupMembership
		h.deps.DB.Raw(msql, margs...).Scan(&rows)
		for _, row := range rows {
			if existing, seen := memberships[row.EmployeeID]; !seen || row.MasterID < existing.MasterID {
				memberships[row.EmployeeID] = row
			}
		}
	}

	employeesOut := make([]httpx.H, 0, len(employees))
	for _, emp := range employees {
		pl := placements[emp.ID]
		var department any
		if pl.DepartmentName != nil {
			department = *pl.DepartmentName
		}
		var patternID any
		var groupID any
		if m, ok := memberships[emp.ID]; ok {
			patternID = m.WorkPatternID
			groupID = m.MasterID
		}
		employeesOut = append(employeesOut, httpx.H{
			"id":              emp.ID,
			"name":            emp.Name,
			"employee_code":   emp.EmployeeCode,
			"department":      department,
			"work_pattern_id": patternID,
			"group_id":        groupID,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"patterns":  patterns,
		"employees": employeesOut,
	}})
}

func employeeIDsOf(rows []groupEmployeeRow) []int64 {
	out := make([]int64, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func (h *handler) workPatternGroupBulkUpdate(w http.ResponseWriter, r *http.Request) {
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Payload tidak valid."}})
		return
	}
	verr := vErrors{}
	workBaseID, wok := asInt(m["work_base_id"])
	if !present(m, "work_base_id") || !wok || !h.recordExists("work_bases", workBaseID) {
		verr.add("work_base_id", "The selected work base id is invalid.")
	}
	rawChanges, cok := m["changes"].([]any)
	if !present(m, "changes") || !cok || len(rawChanges) == 0 {
		verr.add("changes", "The changes field is required.")
	} else if len(rawChanges) > 500 {
		verr.add("changes", "The changes may not have more than 500 items.")
	}
	type change struct {
		EmployeeID    int64
		WorkPatternID *int64
	}
	changes := []change{}
	seen := map[int64]int{}
	if cok {
		for i, item := range rawChanges {
			itemMap, ok := item.(map[string]any)
			if !ok {
				verr.add("changes."+strconv.Itoa(i), "The change must be an array.")
				continue
			}
			empID, eok := asInt(itemMap["employee_id"])
			if !present(itemMap, "employee_id") || !eok || !h.recordExists("employees", empID) {
				verr.add("changes."+strconv.Itoa(i)+".employee_id", "The selected employee id is invalid.")
			}
			var patternID *int64
			if present(itemMap, "work_pattern_id") {
				v, ok := asInt(itemMap["work_pattern_id"])
				if !ok || !h.recordExists("sch_work_patterns", v) {
					verr.add("changes."+strconv.Itoa(i)+".work_pattern_id", "The selected work pattern id is invalid.")
				} else {
					patternID = &v
				}
			}
			if eok {
				if idx, dup := seen[empID]; dup {
					changes[idx].WorkPatternID = patternID
				} else {
					seen[empID] = len(changes)
					changes = append(changes, change{EmployeeID: empID, WorkPatternID: patternID})
				}
			}
		}
	}
	if verr.respond(w) {
		return
	}

	// Every employee must belong to the selected work base (latest placement).
	empIDs := make([]int64, 0, len(changes))
	for _, c := range changes {
		empIDs = append(empIDs, c.EmployeeID)
	}
	var knownIDs []int64
	h.deps.DB.Raw(`SELECT e.id FROM employees e WHERE e.deleted_at IS NULL AND e.id IN ?
		AND EXISTS (SELECT 1 FROM employee_work_histories h
			WHERE h.employee_id = e.id AND h.deleted_at IS NULL AND h.work_base_id = ?
			AND NOT EXISTS (SELECT 1 FROM employee_work_histories newer
				WHERE newer.employee_id = h.employee_id AND newer.deleted_at IS NULL
				AND (newer.start_date > h.start_date
					OR (newer.start_date = h.start_date AND newer.id > h.id))))`,
		empIDs, workBaseID).Scan(&knownIDs)
	known := map[int64]bool{}
	for _, id := range knownIDs {
		known[id] = true
	}
	var missing []int64
	for _, id := range empIDs {
		if !known[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		var names []struct {
			ID   int64  `gorm:"column:id"`
			Name string `gorm:"column:name"`
		}
		h.deps.DB.Table("employees").Select("id, name").Where("id IN ?", missing).Order("name").Scan(&names)
		labels := make([]string, 0, len(names))
		for _, n := range names {
			label := n.Name
			if label == "" {
				label = "#" + strconv.FormatInt(n.ID, 10)
			}
			labels = append(labels, label)
		}
		listed := ""
		if len(labels) > 10 {
			listed = strings.Join(labels[:10], ", ") + " dan " +
				strconv.Itoa(len(labels)-10) + " lainnya"
		} else {
			listed = strings.Join(labels, ", ")
		}
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Karyawan berikut bukan anggota work base ini: "+listed+".")
		return
	}

	var systemMasterIDs []int64
	h.deps.DB.Table("employee_group_masters").
		Where("work_pattern_id IS NOT NULL AND work_base_id = ? AND deleted_at IS NULL", workBaseID).
		Pluck("id", &systemMasterIDs)

	results := make([]httpx.H, 0, len(changes))
	actor := nullableActor(r)
	for _, c := range changes {
		var result httpx.H
		txErr := h.deps.DB.Transaction(func(tx *gorm.DB) error {
			res, err := applyGroupChange(tx, c.EmployeeID, c.WorkPatternID, workBaseID, actor, systemMasterIDs)
			result = res
			return err
		})
		if txErr != nil {
			results = append(results, httpx.H{
				"employee_id": c.EmployeeID,
				"status":      "failed",
				"message":     txErr.Error(),
			})
			continue
		}
		results = append(results, result)
	}

	summary := httpx.H{
		"total":     len(results),
		"updated":   countStatus(results, "updated"),
		"removed":   countStatus(results, "removed"),
		"unchanged": countStatus(results, "unchanged"),
		"failed":    countStatus(results, "failed"),
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Group pola kerja disimpan.",
		"data": httpx.H{
			"summary": summary,
			"results": results,
		},
	})
}

func countStatus(rows []httpx.H, status string) int {
	n := 0
	for _, row := range rows {
		if s, _ := row["status"].(string); s == status {
			n++
		}
	}
	return n
}

func applyGroupChange(tx *gorm.DB, employeeID int64, patternID *int64, workBaseID int64, actor any, systemMasterIDs []int64) (httpx.H, error) {
	var empCount int64
	tx.Table("employees").Where("id = ? AND deleted_at IS NULL", employeeID).Count(&empCount)
	if empCount == 0 {
		return httpx.H{"employee_id": employeeID, "status": "failed", "message": "Karyawan tidak ditemukan."}, nil
	}

	current := []int64{}
	if len(systemMasterIDs) > 0 {
		tx.Table("employee_group_members").
			Where("employee_id = ? AND deleted_at IS NULL AND employee_group_master_id IN ?",
				employeeID, systemMasterIDs).
			Pluck("employee_group_master_id", &current)
	}

	var targetID int64
	if patternID != nil {
		id, err := groupForPattern(tx, workBaseID, *patternID, actor)
		if err != nil {
			return nil, err
		}
		targetID = id
	}

	if targetID != 0 {
		for _, id := range current {
			if id == targetID {
				return httpx.H{
					"employee_id":     employeeID,
					"status":          "unchanged",
					"work_pattern_id": *patternID,
				}, nil
			}
		}
	}

	if len(current) > 0 {
		tx.Table("employee_group_members").
			Where("employee_id = ? AND deleted_at IS NULL AND employee_group_master_id IN ?",
				employeeID, current).
			Updates(map[string]any{"deleted_at": gorm.Expr("NOW()"), "updated_at": gorm.Expr("NOW()")})
	}

	if targetID == 0 {
		status := "removed"
		if len(current) == 0 {
			status = "unchanged"
		}
		return httpx.H{"employee_id": employeeID, "status": status}, nil
	}

	if err := openGroupMembership(tx, employeeID, targetID, workBaseID, actor); err != nil {
		return nil, err
	}
	return httpx.H{
		"employee_id":     employeeID,
		"status":          "updated",
		"work_pattern_id": *patternID,
	}, nil
}

func groupForPattern(tx *gorm.DB, workBaseID int64, patternID int64, actor any) (int64, error) {
	var pattern patternLite
	if err := tx.Table("sch_work_patterns").Select("id, code, name, employee_type, sat_type").
		Where("id = ?", patternID).Take(&pattern).Error; err != nil {
		return 0, errors.New("Pola kerja tidak ditemukan.")
	}

	var existing struct {
		ID        int64   `gorm:"column:id"`
		DeletedAt *string `gorm:"column:deleted_at"`
	}
	err := tx.Raw(`SELECT id, deleted_at FROM employee_group_masters
		WHERE work_base_id = ? AND work_pattern_id = ? LIMIT 1`, workBaseID, patternID).Scan(&existing).Error
	if err == nil && existing.ID != 0 {
		if existing.DeletedAt != nil {
			tx.Table("employee_group_masters").Where("id = ?", existing.ID).
				Updates(map[string]any{"deleted_at": nil, "updated_at": gorm.Expr("NOW()"), "updated_by": actor})
		}
		return existing.ID, nil
	}

	base := limitText("POLA-"+pattern.Code, 40)
	var taken int64
	tx.Table("employee_group_masters").
		Where("work_base_id = ? AND code = ?", workBaseID, base).Count(&taken)
	if taken > 0 {
		base = base + "-" + strconv.FormatInt(pattern.ID, 10)
	}

	uid := uuidV4()
	row := map[string]any{
		"uuid":            uid,
		"work_base_id":    workBaseID,
		"work_pattern_id": patternID,
		"group_label":     "POLA KERJA",
		"name":            pattern.Name,
		"code":            base,
		"description":     "Grup sistem modul Jadwal — dibuat otomatis dari pola kerja.",
		"is_active":       true,
		"created_by":      actor,
		"updated_by":      actor,
		"created_at":      gorm.Expr("NOW()"),
		"updated_at":      gorm.Expr("NOW()"),
	}
	if err := tx.Table("employee_group_masters").Create(row).Error; err != nil {
		return 0, err
	}
	var id int64
	tx.Raw("SELECT id FROM employee_group_masters WHERE uuid = ?", uid).Scan(&id)
	return id, nil
}

func openGroupMembership(tx *gorm.DB, employeeID, groupID, workBaseID int64, actor any) error {
	var existing struct {
		ID        int64   `gorm:"column:id"`
		DeletedAt *string `gorm:"column:deleted_at"`
	}
	tx.Raw(`SELECT id, deleted_at FROM employee_group_members
		WHERE employee_id = ? AND employee_group_master_id = ? LIMIT 1`,
		employeeID, groupID).Scan(&existing)
	if existing.ID != 0 {
		tx.Table("employee_group_members").Where("id = ?", existing.ID).
			Updates(map[string]any{
				"deleted_at":   nil,
				"work_base_id": workBaseID,
				"updated_by":   actor,
				"updated_at":   gorm.Expr("NOW()"),
			})
		return nil
	}
	return tx.Table("employee_group_members").Create(map[string]any{
		"uuid":                     uuidV4(),
		"employee_id":              employeeID,
		"employee_group_master_id": groupID,
		"work_base_id":             workBaseID,
		"created_by":               actor,
		"created_at":               gorm.Expr("NOW()"),
		"updated_at":               gorm.Expr("NOW()"),
	}).Error
}
