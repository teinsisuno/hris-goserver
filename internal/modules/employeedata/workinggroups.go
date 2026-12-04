package employeedata

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/domain"
	"hris/internal/httpx"
	orgmodule "hris/internal/modules/org"
)

func (h *handler) workingGroupsIndex(w http.ResponseWriter, r *http.Request) {
	_ = r
	type deptRow struct {
		ID   int64  `gorm:"column:id"`
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	var depts []deptRow
	h.db().Table("departments").Select("id, code, name").
		Where("is_active = 1 AND deleted_at IS NULL").Order("name").Scan(&depts)
	deptOut := make([]httpx.H, 0, len(depts))
	for _, d := range depts {
		deptOut = append(deptOut, httpx.H{"id": d.ID, "code": d.Code, "name": d.Name})
	}

	type posRow struct {
		ID           int64  `gorm:"column:id"`
		Code         string `gorm:"column:code"`
		Name         string `gorm:"column:name"`
		DepartmentID int64  `gorm:"column:department_id"`
	}
	var positions []posRow
	h.db().Table("positions").Select("id, code, name, department_id").
		Where("is_active = 1 AND deleted_at IS NULL").Order("name").Scan(&positions)
	posOut := make([]httpx.H, 0, len(positions))
	for _, p := range positions {
		posOut = append(posOut, httpx.H{
			"id": p.ID, "code": p.Code, "name": p.Name, "department_id": p.DepartmentID,
		})
	}

	type wbRow struct {
		ID        int64  `gorm:"column:id"`
		Code      string `gorm:"column:code"`
		Name      string `gorm:"column:name"`
		IsPrimary bool   `gorm:"column:is_primary"`
	}
	var bases []wbRow
	h.db().Table("work_bases").Select("id, code, name, is_primary").
		Where("is_active = 1 AND deleted_at IS NULL").Order("sort_order, id").Scan(&bases)
	wbOut := make([]httpx.H, 0, len(bases))
	for _, b := range bases {
		wbOut = append(wbOut, httpx.H{
			"id": b.ID, "code": b.Code, "name": b.Name, "is_primary": b.IsPrimary,
		})
	}

	var employees []employeeLite
	h.db().Table("employees").
		Select("id, employee_code, nip, nik, name, photo, is_active, no_urut").
		Where("is_active = 1 AND deleted_at IS NULL").
		Order("no_urut, name").Scan(&employees)
	ids := make([]int64, 0, len(employees))
	for _, e := range employees {
		ids = append(ids, e.ID)
	}
	histories := h.historiesFor(ids)

	cards := make([]httpx.H, 0, len(employees))
	cs := h.loadConstants("employment_status")
	for _, e := range employees {
		hist := histories[e.ID].current()
		card := e.basePayload()
		var posID, deptID, wbID, status, statusLabel any
		positionName, departmentName := "", ""
		placementKey := "unplaced"
		if hist != nil {
			if hist.PositionID.Valid {
				posID = hist.PositionID.Int64
				positionName = hist.PositionName.String
			}
			if hist.DepartmentID.Valid {
				deptID = hist.DepartmentID.Int64
				departmentName = hist.DepartmentName.String
			}
			if hist.WorkBaseID.Valid {
				wbID = hist.WorkBaseID.Int64
				placementKey = fmt.Sprintf("%d", hist.WorkBaseID.Int64)
			}
			status = nullableNS(hist.EmploymentStatus)
			if hist.EmploymentStatus.Valid {
				statusLabel = cs.label("employment_status", hist.EmploymentStatus.String)
			}
		}
		card["position_id"] = posID
		card["position_name"] = nilIfEmpty(positionName)
		card["department_id"] = deptID
		card["department_name"] = nilIfEmpty(departmentName)
		card["employment_status"] = status
		card["employment_status_label"] = statusLabel
		card["work_base_id"] = wbID
		card["placement_key"] = placementKey
		cards = append(cards, card)
	}

	httpx.Data(w, httpx.H{
		"departments": deptOut,
		"positions":   posOut,
		"work_bases":  wbOut,
		"employees":   cards,
	})
}

func (h *handler) workingGroupsPositions(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Changes []struct {
			PositionID   any `json:"position_id"`
			DepartmentID any `json:"department_id"`
		} `json:"changes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "changes", "Data perubahan tidak terbaca.")
		return
	}
	if len(body.Changes) == 0 || len(body.Changes) > 500 {
		validationErr(w, "changes", "The changes field is required.")
		return
	}
	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}

	// Last occurrence per position wins.
	ordered := []int64{}
	byID := map[int64]struct{ pos, dept int64 }{}
	for _, c := range body.Changes {
		pid, ok := inputInt64(c.PositionID)
		if !ok || pid <= 0 {
			validationErr(w, "changes.0.position_id", "The selected position id is invalid.")
			return
		}
		did, ok := inputInt64(c.DepartmentID)
		if !ok || did <= 0 {
			validationErr(w, "changes.0.department_id", "The selected department id is invalid.")
			return
		}
		if _, seen := byID[pid]; !seen {
			ordered = append(ordered, pid)
		}
		byID[pid] = struct{ pos, dept int64 }{pid, did}
	}

	results := make([]httpx.H, 0, len(ordered))
	for _, pid := range ordered {
		change := byID[pid]
		res := h.moveOnePosition(change.pos, change.dept, actorID)
		if toStr(res["status"]) == "updated" {
			res["employees"] = h.cascadeIncumbents(change.pos, change.dept, actorID)
		}
		results = append(results, res)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Kelompok kerja disimpan.", "data": summarizeWorking(results)})
}

func summarizeWorking(results []httpx.H) httpx.H {
	count := func(status string) int {
		n := 0
		for _, r := range results {
			if toStr(r["status"]) == status {
				n++
			}
		}
		return n
	}
	return httpx.H{
		"summary": httpx.H{
			"total":     len(results),
			"updated":   count("updated"),
			"created":   count("created"),
			"unchanged": count("unchanged"),
			"failed":    count("failed"),
		},
		"results": results,
	}
}

func (h *handler) moveOnePosition(positionID, departmentID int64, actorID any) httpx.H {
	var row struct {
		ID           int64 `gorm:"column:id"`
		DepartmentID int64 `gorm:"column:department_id"`
	}
	err := h.db().Raw("SELECT id, department_id FROM positions WHERE id = ? AND deleted_at IS NULL FOR UPDATE", positionID).Scan(&row).Error
	if err != nil || row.ID == 0 {
		return httpx.H{"position_id": positionID, "status": "failed", "message": "Pekerjaan tidak ditemukan."}
	}
	if row.DepartmentID == departmentID {
		return httpx.H{"position_id": positionID, "status": "unchanged", "department_id": departmentID}
	}
	if err := orgmodule.NewService(h.db()).MovePosition(positionID, departmentID, actorID); err != nil {
		return httpx.H{"position_id": positionID, "status": "failed", "message": "Pekerjaan gagal dipindahkan."}
	}
	return httpx.H{"position_id": positionID, "status": "updated", "department_id": departmentID}
}

func (h *handler) cascadeIncumbents(positionID, departmentID int64, actorID any) httpx.H {
	var employeeIDs []int64
	h.db().Table("employee_work_histories").
		Where("position_id = ? AND end_date IS NULL AND deleted_at IS NULL", positionID).
		Pluck("employee_id", &employeeIDs)

	results := []httpx.H{}
	for _, empID := range employeeIDs {
		emp := h.employeeByID(empID)
		if emp == nil {
			results = append(results, httpx.H{"employee_id": empID, "status": "failed", "message": "Karyawan tidak ditemukan."})
			continue
		}
		var current struct {
			ID           int64 `gorm:"column:id"`
			DepartmentID int64 `gorm:"column:department_id"`
		}
		h.db().Raw("SELECT id, department_id FROM employee_work_histories WHERE employee_id = ? AND end_date IS NULL AND deleted_at IS NULL ORDER BY start_date DESC, id DESC LIMIT 1", empID).Scan(&current)
		if current.ID > 0 && current.DepartmentID == departmentID {
			results = append(results, httpx.H{"employee_id": empID, "status": "unchanged"})
			continue
		}
		hid, err := h.recordMovement(empID, "rotation", today(), map[string]any{
			"position_id":   positionID,
			"department_id": departmentID,
		}, actorID)
		if err != nil {
			results = append(results, httpx.H{"employee_id": empID, "status": "failed", "message": err.Error()})
			continue
		}
		status := "updated"
		if current.ID == 0 {
			status = "created"
		}
		results = append(results, httpx.H{"employee_id": empID, "status": status, "work_history_id": hid})
	}
	return summarizeWorking(results)
}

func (h *handler) workingGroupsEmployees(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Changes []struct {
			EmployeeID any `json:"employee_id"`
			PositionID any `json:"position_id"`
		} `json:"changes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "changes", "Data perubahan tidak terbaca.")
		return
	}
	if len(body.Changes) == 0 || len(body.Changes) > 500 {
		validationErr(w, "changes", "The changes field is required.")
		return
	}
	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}

	ordered := []int64{}
	byID := map[int64]int64{}
	for _, c := range body.Changes {
		empID, ok := inputInt64(c.EmployeeID)
		if !ok || empID <= 0 {
			validationErr(w, "changes.0.employee_id", "The selected employee id is invalid.")
			return
		}
		posID, ok := inputInt64(c.PositionID)
		if !ok || posID <= 0 {
			validationErr(w, "changes.0.position_id", "The selected position id is invalid.")
			return
		}
		if _, seen := byID[empID]; !seen {
			ordered = append(ordered, empID)
		}
		byID[empID] = posID
	}

	results := make([]httpx.H, 0, len(ordered))
	for _, empID := range ordered {
		results = append(results, h.moveOneEmployee(empID, byID[empID], actorID))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Kelompok kerja disimpan.", "data": summarizeWorking(results)})
}

func (h *handler) moveOneEmployee(employeeID, positionID int64, actorID any) httpx.H {
	emp := h.employeeByID(employeeID)
	if emp == nil {
		return httpx.H{"employee_id": employeeID, "status": "failed", "message": "Karyawan tidak ditemukan."}
	}
	var pos struct {
		ID           int64 `gorm:"column:id"`
		DepartmentID int64 `gorm:"column:department_id"`
	}
	err := h.db().Raw("SELECT id, department_id FROM positions WHERE id = ? AND deleted_at IS NULL", positionID).Scan(&pos).Error
	if err != nil || pos.ID == 0 {
		return httpx.H{"employee_id": employeeID, "status": "failed", "message": "Pekerjaan tidak ditemukan."}
	}

	var current struct {
		ID         int64         `gorm:"column:id"`
		PositionID sql.NullInt64 `gorm:"column:position_id"`
	}
	h.db().Raw("SELECT id, position_id FROM employee_work_histories WHERE employee_id = ? AND end_date IS NULL AND deleted_at IS NULL ORDER BY start_date DESC, id DESC LIMIT 1", employeeID).Scan(&current)
	if current.ID > 0 && current.PositionID.Valid && current.PositionID.Int64 == positionID {
		return httpx.H{"employee_id": employeeID, "status": "unchanged", "position_id": positionID}
	}

	hid, err := h.recordMovement(employeeID, "rotation", today(), map[string]any{
		"position_id":   positionID,
		"department_id": pos.DepartmentID,
	}, actorID)
	if err != nil {
		return httpx.H{"employee_id": employeeID, "status": "failed", "message": err.Error()}
	}
	status := "updated"
	if current.ID == 0 {
		status = "created"
	}
	return httpx.H{"employee_id": employeeID, "status": status, "position_id": positionID, "work_history_id": hid}
}

func (h *handler) workingGroupsRename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Type string `json:"type"`
		ID   any    `json:"id"`
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "name", "Data tidak terbaca.")
		return
	}
	id, ok := inputInt64(body.ID)
	if !ok || id <= 0 {
		validationErr(w, "id", "The id field is required.")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		validationErr(w, "name", "The name field is required.")
		return
	}
	service := orgmodule.NewService(h.db())
	switch body.Type {
	case "department":
		var exists int64
		h.db().Table("departments").Where("id = ? AND deleted_at IS NULL", id).Count(&exists)
		if exists == 0 {
			validationErr(w, "id", "The selected id is invalid.")
			return
		}
		if err := service.RenameDepartment(id, name); err != nil {
			validationErr(w, "name", "Nama bagian gagal disimpan.")
			return
		}
		httpx.JSON(w, http.StatusOK, httpx.H{"message": "Nama bagian diperbarui.", "data": httpx.H{"id": id, "name": name}})
	case "position":
		var exists int64
		h.db().Table("positions").Where("id = ? AND deleted_at IS NULL", id).Count(&exists)
		if exists == 0 {
			validationErr(w, "id", "The selected id is invalid.")
			return
		}
		if err := service.RenamePosition(id, name); err != nil {
			validationErr(w, "name", "Nama pekerjaan gagal disimpan.")
			return
		}
		httpx.JSON(w, http.StatusOK, httpx.H{"message": "Nama pekerjaan diperbarui.", "data": httpx.H{"id": id, "name": name}})
	default:
		validationErr(w, "type", "The selected type is invalid.")
	}
}

// ── work-history movement engine (subset used by working groups) ───────────

type workHistoryState struct {
	ID               int64          `gorm:"column:id"`
	CompanyID        sql.NullInt64  `gorm:"column:company_id"`
	WorkBaseID       sql.NullInt64  `gorm:"column:work_base_id"`
	DepartmentID     sql.NullInt64  `gorm:"column:department_id"`
	PositionID       sql.NullInt64  `gorm:"column:position_id"`
	SalaryGradeID    sql.NullInt64  `gorm:"column:salary_grade_id"`
	EmploymentStatus sql.NullString `gorm:"column:employment_status"`
	ContractType     sql.NullString `gorm:"column:contract_type"`
	PayrollCycle     sql.NullString `gorm:"column:payroll_cycle"`
	StartDate        string         `gorm:"column:start_date"`
	EndDate          sql.NullString `gorm:"column:end_date"`
	TenureStart      sql.NullString `gorm:"column:tenure_start_date"`
}

func (h *handler) recordMovement(employeeID int64, reason, effective string, changes map[string]any, actorID any) (int64, error) {
	var newID int64
	err := h.db().Transaction(func(tx *gorm.DB) error {
		var emp struct {
			ID       int64 `gorm:"column:id"`
			IsActive bool  `gorm:"column:is_active"`
		}
		if err := tx.Raw("SELECT id, is_active FROM employees WHERE id = ? AND deleted_at IS NULL FOR UPDATE", employeeID).Scan(&emp).Error; err != nil || emp.ID == 0 {
			return fmt.Errorf("Karyawan tidak ditemukan.")
		}
		if !emp.IsActive {
			return fmt.Errorf("Karyawan sudah nonaktif. Pergerakan tidak dapat dilakukan.")
		}

		var prev workHistoryState
		tx.Raw(`SELECT id, company_id, work_base_id, department_id, position_id, salary_grade_id,
			employment_status, contract_type, payroll_cycle,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
			DATE_FORMAT(tenure_start_date,'%Y-%m-%d') AS tenure_start_date
			FROM employee_work_histories WHERE employee_id = ? AND deleted_at IS NULL
			ORDER BY start_date DESC, id DESC LIMIT 1 FOR UPDATE`, employeeID).Scan(&prev)

		newUUID := uuid4()
		if prev.ID == 0 {
			if err := tx.Exec(`INSERT INTO employee_work_histories
				(uuid, employee_id, company_id, work_base_id, department_id, position_id, salary_grade_id,
				 employment_status, contract_type, payroll_cycle, start_date, end_date, tenure_start_date,
				 change_reason, created_by, updated_by, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?, ?, ?)`,
				newUUID, employeeID, changeValue(changes, "company_id"), changeValue(changes, "work_base_id"),
				changeValue(changes, "department_id"), changeValue(changes, "position_id"),
				changeValue(changes, "salary_grade_id"), changeValue(changes, "employment_status"),
				changeValue(changes, "contract_type"), changeValue(changes, "payroll_cycle"),
				effective, effective, reason, actorID, actorID, nowTS(), nowTS()).Error; err != nil {
				return err
			}
			tx.Table("employee_work_histories").Select("id").Where("uuid = ?", newUUID).Scan(&newID)
			return domain.SyncActivePeriod(tx, employeeID)
		}

		if effective <= prev.StartDate {
			return fmt.Errorf("Tanggal berlaku harus setelah tanggal mulai periode berjalan (%s).", prev.StartDate)
		}
		if prev.EndDate.Valid && prev.EndDate.String != "" && prev.EndDate.String < effective {
			return fmt.Errorf("Tanggal berlaku berada setelah periode kerja terakhir berakhir (%s).", prev.EndDate.String)
		}

		inheritedEnd := ""
		if prev.EndDate.Valid && prev.EndDate.String >= effective {
			inheritedEnd = prev.EndDate.String
		}
		tx.Table("employee_work_histories").Where("id = ?", prev.ID).Updates(map[string]any{
			"end_date": addDays(effective, -1), "updated_by": actorID, "updated_at": nowTS(),
		})

		carried := func(field string, current sql.NullInt64) any {
			if v, ok := changes[field]; ok && v != nil {
				return v
			}
			if current.Valid {
				return current.Int64
			}
			return nil
		}
		carriedStr := func(field string, current sql.NullString) any {
			if v, ok := changes[field]; ok && v != nil {
				return v
			}
			if current.Valid {
				return current.String
			}
			return nil
		}
		tenure := prev.TenureStart.String
		if tenure == "" {
			tenure = prev.StartDate
		}
		var endVal any
		if inheritedEnd != "" {
			endVal = inheritedEnd
		}
		newUUID = uuid4()
		if err := tx.Exec(`INSERT INTO employee_work_histories
			(uuid, employee_id, company_id, work_base_id, department_id, position_id, salary_grade_id,
			 employment_status, contract_type, payroll_cycle, start_date, end_date, tenure_start_date,
			 change_reason, created_by, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			newUUID, employeeID, carried("company_id", prev.CompanyID), carried("work_base_id", prev.WorkBaseID),
			carried("department_id", prev.DepartmentID), carried("position_id", prev.PositionID),
			carried("salary_grade_id", prev.SalaryGradeID), carriedStr("employment_status", prev.EmploymentStatus),
			carriedStr("contract_type", prev.ContractType), carriedStr("payroll_cycle", prev.PayrollCycle),
			effective, endVal, tenure, reason, actorID, actorID, nowTS(), nowTS()).Error; err != nil {
			return err
		}
		tx.Table("employee_work_histories").Select("id").Where("uuid = ?", newUUID).Scan(&newID)
		return domain.SyncActivePeriod(tx, employeeID)
	})
	return newID, err
}

func changeValue(changes map[string]any, key string) any {
	if v, ok := changes[key]; ok && v != nil {
		return v
	}
	return nil
}
