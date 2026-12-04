package employeedata

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"hris/internal/auth"
	"hris/internal/domain"
	"hris/internal/httpx"
)

type contractRow struct {
	ID             int64          `gorm:"column:id"`
	EmployeeID     int64          `gorm:"column:employee_id"`
	WorkHistoryID  sql.NullInt64  `gorm:"column:work_history_id"`
	ContractNumber string         `gorm:"column:contract_number"`
	ContractType   sql.NullString `gorm:"column:contract_type"`
	StartDate      string         `gorm:"column:start_date"`
	EndDate        sql.NullString `gorm:"column:end_date"`
	DurationMonths sql.NullInt64  `gorm:"column:duration_months"`
	DocumentPath   sql.NullString `gorm:"column:document_path"`
	Notes          sql.NullString `gorm:"column:notes"`
	Version        int            `gorm:"column:version"`
	IsLatest       bool           `gorm:"column:is_latest"`
	Status         sql.NullString `gorm:"column:status"`
}

const contractSelectC = `c.id, c.employee_id, c.work_history_id, c.contract_number, c.contract_type,
	DATE_FORMAT(c.start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(c.end_date,'%Y-%m-%d') AS end_date,
	c.duration_months, c.document_path, c.notes, c.version, c.is_latest, c.status`

const contractSelect = `id, employee_id, work_history_id, contract_number, contract_type,
	DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
	duration_months, document_path, notes, version, is_latest, status`

func daysLeft(end string) any {
	if end == "" {
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02", end, time.Local)
	if err != nil {
		return nil
	}
	now := time.Now()
	todayMidnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	return int(t.Sub(todayMidnight).Hours() / 24)
}

func (h *handler) contractPayload(c contractRow, cs *constantSet) httpx.H {
	row := httpx.H{
		"id":                  c.ID,
		"contract_number":     c.ContractNumber,
		"contract_type":       nullableNS(c.ContractType),
		"contract_type_label": cs.label("contract_type", c.ContractType.String),
		"contract_type_warna": cs.color("contract_type", c.ContractType.String),
		"start_date":          c.StartDate,
		"end_date":            nullableNS(c.EndDate),
		"duration_months":     nullableNI(c.DurationMonths),
		"days_left":           daysLeft(c.EndDate.String),
		"is_latest":           c.IsLatest,
		"status":              nullableNS(c.Status),
		"status_label":        cs.label("contract_status", c.Status.String),
		"status_warna":        cs.color("contract_status", c.Status.String),
		"version":             c.Version,
		"notes":               nullableNS(c.Notes),
	}
	return row
}

func (h *handler) latestContract(empID int64) *contractRow {
	var rows []contractRow
	h.db().Table("employee_contracts").Select(contractSelect).
		Where("employee_id = ? AND is_latest = 1 AND deleted_at IS NULL", empID).
		Order("start_date DESC, id DESC").Limit(1).Scan(&rows)
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

func (h *handler) contractByID(id int64) *contractRow {
	var c contractRow
	err := h.db().Table("employee_contracts").Select(contractSelect).
		Where("id = ? AND deleted_at IS NULL", id).Take(&c).Error
	if err != nil {
		return nil
	}
	return &c
}

func (h *handler) contractFiltered(workBaseID *int64, search, contractType, contractStatus string) (string, []any) {
	var b strings.Builder
	args := []any{}
	b.WriteString("e.deleted_at IS NULL")
	b.WriteString(` AND EXISTS (SELECT 1 FROM employee_work_histories aw
		WHERE aw.employee_id = e.id AND aw.deleted_at IS NULL AND aw.end_date IS NULL
		  AND aw.employment_status = 'contract'`)
	if workBaseID != nil && *workBaseID > 0 {
		b.WriteString(" AND aw.work_base_id = ?")
		args = append(args, *workBaseID)
	}
	b.WriteString(")")
	if term := strings.TrimSpace(search); term != "" {
		like := "%" + term + "%"
		b.WriteString(` AND (e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ?
			OR EXISTS (SELECT 1 FROM employee_contracts sc WHERE sc.employee_id = e.id
				AND sc.deleted_at IS NULL AND sc.contract_number LIKE ?))`)
		args = append(args, like, like, like, like)
	}
	if contractStatus != "" {
		b.WriteString(` AND EXISTS (SELECT 1 FROM employee_contracts sc
			WHERE sc.employee_id = e.id AND sc.deleted_at IS NULL AND sc.is_latest = 1 AND sc.status = ?)`)
		args = append(args, contractStatus)
	}

	// Contract-type constraint (see EmployeeContractApiController).
	b.WriteString(` AND (
		NOT EXISTS (SELECT 1 FROM employee_contracts c WHERE c.employee_id = e.id AND c.deleted_at IS NULL)
		OR (NOT EXISTS (SELECT 1 FROM employee_contracts lc WHERE lc.employee_id = e.id AND lc.deleted_at IS NULL AND lc.is_latest = 1)
			AND EXISTS (SELECT 1 FROM employee_work_histories ah
				WHERE ah.employee_id = e.id AND ah.deleted_at IS NULL AND ah.end_date IS NULL`)
	if contractType != "" {
		b.WriteString(" AND ah.contract_type = ?")
		args = append(args, contractType)
	} else {
		b.WriteString(" AND (ah.contract_type IS NULL OR ah.contract_type NOT IN ('pkwtt'))")
	}
	b.WriteString(`))
		OR EXISTS (SELECT 1 FROM employee_contracts lc2 WHERE lc2.employee_id = e.id AND lc2.deleted_at IS NULL AND lc2.is_latest = 1`)
	if contractType != "" {
		b.WriteString(" AND lc2.contract_type = ?")
		args = append(args, contractType)
	} else {
		b.WriteString(" AND lc2.contract_type NOT IN ('pkwtt')")
	}
	b.WriteString("))")
	return b.String(), args
}

func (h *handler) contractsIndex(w http.ResponseWriter, r *http.Request) {
	var wbID *int64
	if v, ok := inputInt64(r.URL.Query().Get("work_base_id")); ok && v > 0 {
		wbID = &v
	}
	where, args := h.contractFiltered(wbID, httpx.Query(r, "search"), httpx.Query(r, "contract_type"), httpx.Query(r, "contract_status"))
	page, perPage := httpx.PageParams(r, 25)
	if perPage > 100 {
		perPage = 100
	}

	var total int64
	h.db().Raw("SELECT COUNT(*) FROM employees e WHERE "+where, args...).Scan(&total)

	var employees []employeeLite
	h.db().Raw(`SELECT e.id, e.employee_code, e.nip, e.nik, e.name, e.photo, e.is_active, e.no_urut
		FROM employees e WHERE `+where+`
		ORDER BY (SELECT c.end_date FROM employee_contracts c
			WHERE c.employee_id = e.id AND c.is_latest = 1 AND c.deleted_at IS NULL
			ORDER BY c.start_date DESC LIMIT 1) ASC, e.name
		LIMIT ? OFFSET ?`, append(args, perPage, (page-1)*perPage)...).Scan(&employees)

	cs := h.loadConstants("contract_type", "contract_status", "employment_status")
	data := make([]httpx.H, 0, len(employees))
	for _, e := range employees {
		hists := h.historiesFor([]int64{e.ID})[e.ID]
		active := hists.current()
		var wb, dept, pos any
		var empStatus, empStatusLabel any
		workHistoryType := ""
		if active != nil {
			if active.WorkBaseID.Valid {
				wb = httpx.H{"id": active.WorkBaseID.Int64, "code": active.WorkBaseCode.String, "name": active.WorkBaseName.String}
			}
			if active.DepartmentID.Valid {
				dept = httpx.H{"id": active.DepartmentID.Int64, "name": active.DepartmentName.String}
			}
			if active.PositionID.Valid {
				pos = httpx.H{"id": active.PositionID.Int64, "name": active.PositionName.String}
			}
			empStatus = nullableNS(active.EmploymentStatus)
			empStatusLabel = cs.label("employment_status", active.EmploymentStatus.String)
			workHistoryType = active.ContractType.String
		}
		latest := h.latestContract(e.ID)
		var latestPayload any
		tipe := workHistoryType
		if latest != nil {
			latestPayload = h.contractPayload(*latest, cs)
			if latest.ContractType.Valid {
				tipe = latest.ContractType.String
			}
		}
		row := httpx.H{
			"id":                      e.ID,
			"employee_code":           e.EmployeeCode,
			"nip":                     nullableNS(e.Nip),
			"name":                    e.Name,
			"photo_url":               photoURL(e.Photo),
			"work_base":               wb,
			"department":              dept,
			"position":                pos,
			"employment_status":       empStatus,
			"employment_status_label": empStatusLabel,
			"contract_type":           nilIfEmpty(tipe),
			"contract_type_label":     cs.label("contract_type", tipe),
			"contract_type_warna":     cs.color("contract_type", tipe),
			"latest_contract":         latestPayload,
		}
		data = append(data, row)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	httpx.JSON(w, http.StatusOK, httpx.Collection(data, int(total), perPage, page))
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (h *handler) contractStats(w http.ResponseWriter, r *http.Request) {
	var wbID *int64
	if v, ok := inputInt64(r.URL.Query().Get("work_base_id")); ok && v > 0 {
		wbID = &v
	}
	base := func() (string, []any) {
		b := `e.deleted_at IS NULL AND EXISTS (SELECT 1 FROM employee_work_histories aw
			WHERE aw.employee_id = e.id AND aw.deleted_at IS NULL AND aw.end_date IS NULL
			  AND aw.employment_status = 'contract'`
		args := []any{}
		if wbID != nil && *wbID > 0 {
			b += " AND aw.work_base_id = ?"
			args = append(args, *wbID)
		}
		b += ")"
		return b, args
	}
	todayStr := today()
	limit := addDays(todayStr, 15)

	baseSQL, args := base()
	var total, noContract, expiring, expired int64
	h.db().Raw("SELECT COUNT(*) FROM employees e WHERE "+baseSQL, args...).Scan(&total)
	h.db().Raw("SELECT COUNT(*) FROM employees e WHERE "+baseSQL+` AND NOT EXISTS (
		SELECT 1 FROM employee_contracts c WHERE c.employee_id = e.id AND c.deleted_at IS NULL AND c.is_latest = 1)`, args...).Scan(&noContract)
	h.db().Raw("SELECT COUNT(*) FROM employees e WHERE "+baseSQL+` AND EXISTS (
		SELECT 1 FROM employee_contracts c WHERE c.employee_id = e.id AND c.deleted_at IS NULL AND c.is_latest = 1
		  AND c.end_date IS NOT NULL AND c.end_date >= ? AND c.end_date <= ?)`, append(args, todayStr, limit)...).Scan(&expiring)
	h.db().Raw("SELECT COUNT(*) FROM employees e WHERE "+baseSQL+` AND EXISTS (
		SELECT 1 FROM employee_contracts c WHERE c.employee_id = e.id AND c.deleted_at IS NULL AND c.is_latest = 1
		  AND c.end_date IS NOT NULL AND c.end_date < ?)`, append(args, todayStr)...).Scan(&expired)

	httpx.Data(w, httpx.H{
		"total": total, "no_contract": noContract,
		"expiring_soon": expiring, "expired": expired,
	})
}

func (h *handler) contractsExpired(w http.ResponseWriter, r *http.Request) {
	var wbID *int64
	if v, ok := inputInt64(r.URL.Query().Get("work_base_id")); ok && v > 0 {
		wbID = &v
	}
	todayStr := today()
	overdueDays := 7
	if v, ok := inputInt64(r.URL.Query().Get("overdue_days")); ok && v >= 0 {
		overdueDays = int(v)
	}
	cutoff := addDays(todayStr, -overdueDays)
	b := strings.Builder{}
	args := []any{cutoff}
	b.WriteString(`c.is_latest = 1 AND c.end_date IS NOT NULL AND c.end_date < ? AND c.deleted_at IS NULL
		AND EXISTS (SELECT 1 FROM employee_work_histories aw
			WHERE aw.employee_id = c.employee_id AND aw.deleted_at IS NULL AND aw.end_date IS NULL
			  AND aw.employment_status = 'contract'`)
	if wbID != nil && *wbID > 0 {
		b.WriteString(" AND aw.work_base_id = ?")
		args = append(args, *wbID)
	}
	b.WriteString(")")

	var rows []contractRow
	h.db().Table("employee_contracts c").Select(contractSelectC).
		Where(b.String(), args...).Order("c.start_date DESC, c.id DESC").Scan(&rows)
	cs := h.loadConstants("contract_type", "contract_status")
	out := []httpx.H{}
	for _, c := range rows {
		payload := h.contractPayload(c, cs)
		if emp := h.employeeByID(c.EmployeeID); emp != nil {
			payload["employee"] = httpx.H{
				"id":            emp.ID,
				"employee_code": emp.EmployeeCode,
				"nip":           nullableNS(emp.Nip),
				"name":          emp.Name,
				"photo_url":     photoURL(emp.Photo),
			}
		}
		out = append(out, payload)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) contractForEmployee(w http.ResponseWriter, r *http.Request) {
	empID, ok := pathID(r, "employee")
	if !ok || h.employeeByID(empID) == nil {
		notFound(w)
		return
	}
	cs := h.loadConstants("contract_type", "contract_status")
	var rows []contractRow
	h.db().Table("employee_contracts").Select(contractSelect).
		Where("employee_id = ? AND deleted_at IS NULL", empID).
		Order("start_date DESC, id DESC").Scan(&rows)
	out := make([]httpx.H, 0, len(rows))
	for _, c := range rows {
		out = append(out, h.contractPayload(c, cs))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func rawStringOrNil(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return s
}

func validDateString(s string) bool {
	if s == "" {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func (h *handler) contractStore(w http.ResponseWriter, r *http.Request) {
	empID, ok := pathID(r, "employee")
	if !ok || h.employeeByID(empID) == nil {
		notFound(w)
		return
	}
	var body struct {
		ContractNumber string `json:"contract_number"`
		ContractType   any    `json:"contract_type"`
		StartDate      string `json:"start_date"`
		EndDate        any    `json:"end_date"`
		Status         any    `json:"status"`
		Notes          any    `json:"notes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "contract_number", "Data tidak terbaca.")
		return
	}
	number := strings.TrimSpace(body.ContractNumber)
	if number == "" {
		validationErr(w, "contract_number", "The contract number field is required.")
		return
	}
	var exists int64
	h.db().Table("employee_contracts").Where("contract_number = ?", number).Count(&exists)
	if exists > 0 {
		validationErr(w, "contract_number", "The contract number has already been taken.")
		return
	}
	start := strings.TrimSpace(body.StartDate)
	if !validDateString(start) {
		validationErr(w, "start_date", "The start date field is required.")
		return
	}
	end := ""
	if e := strings.TrimSpace(inputStr(body.EndDate)); e != "" {
		if !validDateString(e) {
			validationErr(w, "end_date", "The end date is not a valid date.")
			return
		}
		if e < start {
			validationErr(w, "end_date", "The end date must be a date after or equal to start date.")
			return
		}
		end = e
	}

	var pernah int64
	h.db().Table("employee_contracts").Where("employee_id = ?", empID).Count(&pernah)
	hists := h.historiesFor([]int64{empID})[empID]
	riwayat := hists.current()
	if riwayat == nil {
		riwayat = hists.latest()
	}

	tipe := strings.TrimSpace(inputStr(body.ContractType))
	if pernah > 0 {
		tipe = ""
		if riwayat != nil {
			tipe = riwayat.ContractType.String
		}
		if tipe == "" {
			validationErr(w, "contract_type", "Perpanjangan mengambil jenis kontrak dari riwayat kerja, tetapi riwayat kerja terbaru karyawan ini belum punya jenis kontrak.")
			return
		}
	} else {
		if tipe == "" {
			validationErr(w, "contract_type", "Kontrak pertama harus menyebutkan jenis kontraknya.")
			return
		}
		// Work history owns contract type: first contract writes it back.
		if riwayat != nil {
			h.db().Table("employee_work_histories").Where("id = ?", riwayat.ID).Update("contract_type", tipe)
		}
	}

	var maxVersion int64
	h.db().Table("employee_contracts").Where("employee_id = ?", empID).Select("COALESCE(MAX(version),0)").Scan(&maxVersion)
	status := strings.TrimSpace(inputStr(body.Status))
	if status == "" {
		status = "draft"
	}
	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	var workHistoryID any
	if riwayat != nil {
		workHistoryID = riwayat.ID
	}
	var duration any
	if end != "" {
		duration = monthsDiff(start, end)
	}
	newUUID := uuid4()
	h.db().Table("employee_contracts").Where("employee_id = ?", empID).Update("is_latest", false)
	err := h.db().Exec(`INSERT INTO employee_contracts
		(uuid, employee_id, work_history_id, contract_number, contract_type, start_date, end_date,
		 duration_months, document_path, notes, version, is_latest, status, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, 1, ?, ?, ?, ?, ?)`,
		newUUID, empID, workHistoryID, number, tipe, start, nullableInputDate(end), duration,
		nullableMeta(map[string]any{"v": body.Notes}, "v"), maxVersion+1, status,
		actorID, actorID, nowTS(), nowTS()).Error
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var id int64
	h.db().Table("employee_contracts").Select("id").Where("uuid = ?", newUUID).Scan(&id)
	created := h.contractByID(id)
	if created == nil {
		httpx.Err(w, http.StatusInternalServerError, "Kontrak gagal dibaca kembali.")
		return
	}
	cs := h.loadConstants("contract_type", "contract_status")
	httpx.JSON(w, http.StatusCreated, h.contractPayload(*created, cs))
}

func (h *handler) contractUpdate(w http.ResponseWriter, r *http.Request) {
	empID, _ := pathID(r, "employee")
	cid, ok := pathID(r, "contract")
	if !ok {
		notFound(w)
		return
	}
	c := h.contractByID(cid)
	if c == nil || c.EmployeeID != empID {
		notFound(w)
		return
	}
	var body struct {
		ContractNumber string          `json:"contract_number"`
		StartDate      string          `json:"start_date"`
		EndDate        json.RawMessage `json:"end_date"`
		Status         json.RawMessage `json:"status"`
		DocumentPath   json.RawMessage `json:"document_path"`
		Notes          json.RawMessage `json:"notes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "contract_number", "Data tidak terbaca.")
		return
	}
	number := strings.TrimSpace(body.ContractNumber)
	if number == "" {
		validationErr(w, "contract_number", "The contract number field is required.")
		return
	}
	var dup int64
	h.db().Table("employee_contracts").Where("contract_number = ? AND id <> ?", number, cid).Count(&dup)
	if dup > 0 {
		validationErr(w, "contract_number", "The contract number has already been taken.")
		return
	}
	start := strings.TrimSpace(body.StartDate)
	if !validDateString(start) {
		validationErr(w, "start_date", "The start date field is required.")
		return
	}
	// Fix: omitted end_date keeps the stored value; explicit null clears it.
	end := c.EndDate.String
	endDateUpdate := len(body.EndDate) > 0
	if endDateUpdate {
		end = ""
		if string(body.EndDate) != "null" {
			var s string
			_ = json.Unmarshal(body.EndDate, &s)
			end = strings.TrimSpace(s)
			if end != "" {
				if !validDateString(end) {
					validationErr(w, "end_date", "The end date is not a valid date.")
					return
				}
				if end < start {
					validationErr(w, "end_date", "The end date must be a date after or equal to start date.")
					return
				}
			}
		}
	}

	updates := map[string]any{
		"contract_number": number,
		"start_date":      start,
		"updated_at":      nowTS(),
	}
	if len(body.Status) > 0 {
		updates["status"] = rawStringOrNil(body.Status)
	}
	if len(body.Notes) > 0 {
		updates["notes"] = rawStringOrNil(body.Notes)
	}
	if len(body.DocumentPath) > 0 {
		updates["document_path"] = rawStringOrNil(body.DocumentPath)
	}
	if endDateUpdate {
		updates["end_date"] = nullableInputDate(end)
	}
	if end != "" {
		updates["duration_months"] = monthsDiff(start, end)
	} else {
		updates["duration_months"] = nil
	}
	h.db().Table("employee_contracts").Where("id = ?", cid).Updates(updates)

	// Fix: changing start_date must recompute which contract is latest.
	h.db().Table("employee_contracts").Where("employee_id = ? AND deleted_at IS NULL", empID).
		Update("is_latest", false)
	var latestID int64
	h.db().Table("employee_contracts").Select("id").
		Where("employee_id = ? AND deleted_at IS NULL", empID).
		Order("start_date DESC, id DESC").Limit(1).Scan(&latestID)
	if latestID > 0 {
		h.db().Table("employee_contracts").Where("id = ?", latestID).Update("is_latest", true)
	}

	cs := h.loadConstants("contract_type", "contract_status")
	httpx.JSON(w, http.StatusOK, h.contractPayload(*h.contractByID(cid), cs))
}

func (h *handler) contractDestroy(w http.ResponseWriter, r *http.Request) {
	empID, _ := pathID(r, "employee")
	cid, ok := pathID(r, "contract")
	if !ok {
		notFound(w)
		return
	}
	c := h.contractByID(cid)
	if c == nil || c.EmployeeID != empID {
		notFound(w)
		return
	}
	var compensations int64
	h.db().Table("employee_compensations").
		Where("employee_contract_id = ? AND deleted_at IS NULL", cid).Count(&compensations)
	if compensations > 0 {
		validationErr(w, "contract", "Kontrak tidak bisa dihapus karena masih memiliki data kompensasi.")
		return
	}
	wasLatest := c.IsLatest
	h.db().Table("employee_contracts").Where("id = ?", cid).
		Updates(map[string]any{"deleted_at": nowTS(), "updated_at": nowTS(), "is_latest": false})
	if wasLatest {
		var prevID int64
		h.db().Table("employee_contracts").Select("id").
			Where("employee_id = ? AND deleted_at IS NULL", empID).
			Order("start_date DESC, id DESC").Limit(1).Scan(&prevID)
		if prevID > 0 {
			h.db().Table("employee_contracts").Where("id = ?", prevID).Update("is_latest", true)
		}
	}
	httpx.OK(w, "Kontrak dihapus.")
}

func (h *handler) contractExport(w http.ResponseWriter, r *http.Request) {
	var wbID *int64
	if v, ok := inputInt64(r.URL.Query().Get("work_base_id")); ok && v > 0 {
		wbID = &v
	}
	where, args := h.contractFiltered(wbID, httpx.Query(r, "search"), httpx.Query(r, "contract_type"), httpx.Query(r, "contract_status"))
	var employees []employeeLite
	h.db().Raw(`SELECT e.id, e.employee_code, e.nip, e.nik, e.name, e.photo, e.is_active, e.no_urut
		FROM employees e WHERE `+where+`
		ORDER BY (SELECT c.end_date FROM employee_contracts c
			WHERE c.employee_id = e.id AND c.is_latest = 1 AND c.deleted_at IS NULL
			ORDER BY c.start_date DESC LIMIT 1) ASC, e.name`, args...).Scan(&employees)

	cs := h.loadConstants("contract_type", "contract_status")
	header := []string{"NIP", "Nama", "Work Base", "Bagian", "Jabatan", "No. Kontrak", "Tipe", "Mulai", "Akhir", "Durasi", "Status", "Sisa Hari"}
	rows := [][]any{}
	for _, e := range employees {
		hists := h.historiesFor([]int64{e.ID})[e.ID]
		active := hists.current()
		wbName, deptName, posName := "", "", ""
		if active != nil {
			wbName = active.WorkBaseName.String
			deptName = active.DepartmentName.String
			posName = active.PositionName.String
		}
		latest := h.latestContract(e.ID)
		var contractNumber, tipe, start, end, status string
		var duration any
		if latest != nil {
			contractNumber = latest.ContractNumber
			tipe = latest.ContractType.String
			start = latest.StartDate
			end = latest.EndDate.String
			status = toStr(cs.label("contract_status", latest.Status.String))
			if latest.DurationMonths.Valid {
				duration = latest.DurationMonths.Int64
			}
		}
		rows = append(rows, []any{
			nullableNS(e.Nip), e.Name, wbName, deptName, posName,
			contractNumber, toStr(cs.label("contract_type", tipe)), start, end, duration, status,
			daysLeft(end),
		})
	}
	filename := "kontrak-kerja-" + time.Now().Format("20060102-150405") + ".xlsx"
	if err := writeXLSX(w, filename, "Kontrak Kerja", header, rows); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat berkas.")
	}
}

// ── print HTML ─────────────────────────────────────────────────────────────

func (h *handler) contractPrint(w http.ResponseWriter, r *http.Request) {
	empID, _ := pathID(r, "employee")
	cid, ok := pathID(r, "contract")
	if !ok {
		notFound(w)
		return
	}
	c := h.contractByID(cid)
	if c == nil || c.EmployeeID != empID {
		notFound(w)
		return
	}
	emp := h.employeeByID(empID)
	if emp == nil {
		notFound(w)
		return
	}

	var company struct {
		Name    string         `gorm:"column:name"`
		Address sql.NullString `gorm:"column:address"`
		Phone   sql.NullString `gorm:"column:phone"`
	}
	h.db().Table("companies").Select("name, address, phone").Order("id").Take(&company)
	var branch struct {
		Name    string         `gorm:"column:name"`
		Address sql.NullString `gorm:"column:address"`
		Phone   sql.NullString `gorm:"column:phone"`
		PicName sql.NullString `gorm:"column:pic_name"`
	}
	h.db().Table("branches").Select("name, address, phone, pic_name").Order("id").Take(&branch)

	var profile struct {
		Address       sql.NullString `gorm:"column:address"`
		BankName      sql.NullString `gorm:"column:bank_name"`
		BankAccountNo sql.NullString `gorm:"column:bank_account_number"`
	}
	h.db().Table("employee_profiles").Select("address, bank_name, bank_account_number").
		Where("employee_id = ? AND deleted_at IS NULL", empID).Take(&profile)

	hists := h.historiesFor([]int64{empID})[empID]
	hist := hists.effective(c.StartDate)
	if hist == nil {
		hist = hists.latest()
	}
	jabatan := "-"
	if hist != nil {
		if hist.PositionName.String != "" {
			jabatan = hist.PositionName.String
		} else if hist.DepartmentName.String != "" {
			jabatan = hist.DepartmentName.String
		}
	}

	gaji := h.salaryNominalAt(empID, c.StartDate, "GAJI_POKOK")
	gajiText := "Rp. .........................,-"
	if gaji > 0 {
		gajiText = "Rp. " + formatThousands(gaji) + ",-"
	}

	companyName := strings.ToUpper(company.Name)
	if companyName == "" {
		companyName = "PERUSAHAAN"
	}
	address := branch.Address.String
	if address == "" {
		address = company.Address.String
	}
	phone := branch.Phone.String
	if phone == "" {
		phone = company.Phone.String
	}
	pic := branch.PicName.String
	duration := ""
	if c.DurationMonths.Valid {
		duration = fmt.Sprintf("%d bulan", c.DurationMonths.Int64)
	}

	page := fmt.Sprintf(`<!DOCTYPE html>
<html lang="id"><head><meta charset="utf-8">
<title>Perjanjian Kerja - %s</title>
<style>
@page { size: 216mm 356mm; margin: 10mm; }
* { box-sizing: border-box; }
body { font-family: Arial, Helvetica, sans-serif; font-size: 10pt; color:#000; margin:0; }
.kop { text-align:center; border-bottom:1.6px solid #000; padding-bottom:6px; }
.kop .name { font-size:14pt; font-weight:bold; letter-spacing:.4px; }
.kop .addr { font-size:9pt; }
.title { text-align:center; margin:14px 0; }
.title .t1 { font-size:13pt; font-weight:bold; text-decoration:underline; }
.title .t2 { font-size:10pt; font-weight:bold; }
table.id { width:100%%; border-collapse:collapse; margin-top:8px; }
table.id td { padding:2px 0; vertical-align:top; }
table.id .lbl { width:150px; }
.pasal { margin-top:12px; }
.pasal h3 { text-align:center; font-size:11pt; margin:8px 0 4px; }
p { text-align:justify; margin:4px 0; line-height:1.35; }
.sign { margin-top:36px; width:100%%; }
.sign td { text-align:center; vertical-align:top; }
.sign .space { height:70px; }
</style></head><body>
<div class="kop"><div class="name">%s</div><div class="addr">%s</div><div class="addr">%s</div></div>
<div class="title"><div class="t1">PERJANJIAN KERJA</div><div class="t2">(UNTUK WAKTU TERTENTU)</div>
<div>Nomor: %s</div></div>
<p>Pada hari ini, dibuat perjanjian kerja antara:</p>
<table class="id">
<tr><td class="lbl">Nama Perusahaan</td><td>: %s</td></tr>
<tr><td class="lbl">Alamat</td><td>: %s</td></tr>
<tr><td class="lbl">Diwakili oleh</td><td>: %s</td></tr>
</table>
<p>dengan karyawan:</p>
<table class="id">
<tr><td class="lbl">Nama</td><td>: %s</td></tr>
<tr><td class="lbl">NIP</td><td>: %s</td></tr>
<tr><td class="lbl">Jabatan</td><td>: %s</td></tr>
<tr><td class="lbl">Alamat</td><td>: %s</td></tr>
<tr><td class="lbl">Bank</td><td>: %s - %s</td></tr>
</table>
<div class="pasal"><h3>Pasal 1 — Masa Kerja</h3>
<p>Perjanjian kerja ini berlaku sejak <strong>%s</strong> sampai dengan <strong>%s</strong>%s.</p></div>
<div class="pasal"><h3>Pasal 2 — Upah</h3>
<p>Perusahaan membayar upah pokok sebesar <strong>%s</strong> per bulan.</p></div>
<div class="pasal"><h3>Pasal 3 — Ketentuan Penutup</h3>
<p>Hal-hal yang belum diatur dalam perjanjian ini akan diatur kemudian berdasarkan kesepakatan para pihak dan peraturan perundang-undangan yang berlaku.</p></div>
<table class="sign"><tr>
<td>Pihak Pertama<div class="space"></div><strong>%s</strong><br>Pimpinan Cabang</td>
<td>Pihak Kedua<div class="space"></div><strong>%s</strong><br>Karyawan</td>
</tr></table>
</body></html>`,
		html.EscapeString(emp.Name),
		html.EscapeString(companyName), html.EscapeString(address), html.EscapeString(phone),
		html.EscapeString(c.ContractNumber),
		html.EscapeString(companyName), html.EscapeString(address), html.EscapeString(pic),
		html.EscapeString(emp.Name), html.EscapeString(emp.Nip.String), html.EscapeString(jabatan),
		html.EscapeString(profile.Address.String), html.EscapeString(profile.BankName.String), html.EscapeString(profile.BankAccountNo.String),
		html.EscapeString(c.StartDate), html.EscapeString(c.EndDate.String), html.EscapeString(duration),
		html.EscapeString(gajiText), html.EscapeString(pic), html.EscapeString(emp.Name))

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(page))
}

func formatThousands(f float64) string {
	n := int64(f)
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, c)
	}
	return string(out)
}

// salaryNominalAt resolves one component's value for a date (payroll resolver).
func (h *handler) salaryNominalAt(empID int64, date, code string) float64 {
	p := h.periodForDate(date)
	if p == nil {
		return 0
	}
	comps := h.entitlementsFor(p.ID, []int64{empID})[empID]
	if len(comps) == 0 {
		return 0
	}
	recs := h.salaryRecordsForBefore([]int64{empID}, p.StartDate)
	var recPtr *salaryRecordRow
	if rec, ok := recs[empID]; ok {
		recPtr = &rec
	}
	hist := h.historiesFor([]int64{empID})[empID]
	values := entitlementValues(comps, recPtr, p, tenureYearsFor(hist.current(), p.EndDate))
	return values[strings.ToUpper(code)]
}

// ── contract import ────────────────────────────────────────────────────────

type contractImportRow struct {
	Row      int      `json:"row"`
	Nip      string   `json:"nip"`
	Nama     string   `json:"nama"`
	Status   string   `json:"status"`
	Messages []string `json:"messages"`
	Periode  int      `json:"periode"`
}

type contractImportAnalysis struct {
	HeaderError string
	Rows        []contractImportRow
	Summary     httpx.H
}

var contractTokens = struct {
	sync.Mutex
	m map[string]importTokenRecord
}{m: map[string]importTokenRecord{}}

func contractTypeCode(raw string) string {
	switch strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(raw), "_", " "), "-", " ")) {
	case "", "PKWT", "KONTRAK", "CONTRACT":
		return "pkwt"
	case "PKWTT", "TETAP", "PERMANENT", "ALL IN":
		return "pkwtt"
	case "HARIAN LEPAS", "HL", "HARIAN":
		return "harian_lepas"
	case "FREELANCE", "LEPAS", "FREELANCER":
		return "freelance"
	case "ALIH DAYA", "OUTSOURCING":
		return "alih_daya"
	}
	return "pkwt"
}

func (h *handler) analyseContractImport(path string) *contractImportAnalysis {
	a := &contractImportAnalysis{Rows: []contractImportRow{}}
	raw, err := readSpreadsheet(path)
	if err != nil {
		a.HeaderError = "Berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak."
		return a
	}
	if len(raw) == 0 {
		a.HeaderError = "Berkas kosong."
		return a
	}
	if len(raw[0]) == 0 || !strings.EqualFold(strings.TrimSpace(raw[0][0]), "nip") {
		a.HeaderError = "Header tidak dikenali. Kolom pertama harus NIP, Nama, Tipe Kontrak, Start Data, End Date, Durasi — pakai template terbaru yang disediakan."
		return a
	}

	type periode struct {
		row   int
		start string
		end   string
		tipe  string
	}
	groups := map[string]struct {
		nama  string
		row   int
		items []periode
	}{}
	order := []string{}
	for i := 1; i < len(raw); i++ {
		row := raw[i]
		cell := func(n int) string {
			if n < len(row) {
				return strings.TrimSpace(row[n])
			}
			return ""
		}
		nip := normalizeCell(cell(0))
		if nip == "" {
			continue
		}
		if _, seen := groups[nip]; !seen {
			order = append(order, nip)
		}
		g := groups[nip]
		g.nama = cell(1)
		if g.row == 0 {
			g.row = i + 1
		}
		start := parseDateValue(cell(3))
		var end *string
		if e := parseDateValue(cell(4)); e != nil {
			end = e
		}
		tipe := contractTypeCode(cell(2))
		g.items = append(g.items, periode{row: i + 1, start: derefDate(start), end: derefDate(end), tipe: tipe})
		groups[nip] = g
	}

	total, siap, gagal, kontrak := 0, 0, 0, 0
	rows := []contractImportRow{}
	for _, nip := range order {
		g := groups[nip]
		messages := []string{}
		valid := []periode{}
		seenStart := map[string]int{}
		for _, p := range g.items {
			if p.start == "" {
				messages = append(messages, fmt.Sprintf("Baris %d: tanggal mulai kosong atau tidak terbaca.", p.row))
				continue
			}
			if p.end != "" && p.end < p.start {
				messages = append(messages, fmt.Sprintf("Baris %d: tanggal akhir sebelum tanggal mulai.", p.row))
				continue
			}
			if prev, ok := seenStart[p.start]; ok {
				messages = append(messages, fmt.Sprintf("Baris %d: tanggal mulai %s ganda dengan baris %d.", p.row, p.start, prev))
				continue
			}
			seenStart[p.start] = p.row
			valid = append(valid, p)
		}
		if emp := h.employeeByNip(nip); emp == nil {
			messages = append(messages, "Karyawan dengan NIP tersebut tidak ditemukan.")
		}
		if len(valid) == 0 && len(messages) == 0 {
			messages = append(messages, "Tidak ada periode kontrak yang terbaca.")
		}
		status := "siap"
		if len(messages) > 0 {
			status = "gagal"
			gagal++
		} else {
			siap++
			kontrak += len(valid)
		}
		total++
		rows = append(rows, contractImportRow{
			Row: g.row, Nip: nip, Nama: g.nama, Status: status,
			Messages: messages, Periode: len(valid),
		})
	}
	a.Rows = rows
	a.Summary = httpx.H{"total": total, "siap": siap, "gagal": gagal, "kontrak": kontrak}
	return a
}

func derefDate(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// employeeByNip resolves NIP first, then employee_code. The import column is
// still labelled NIP, but older files may carry the employee code instead.
func (h *handler) employeeByNip(nip string) *employeeLite {
	ref, err := domain.EmployeeByReference(h.db(), nip)
	if err != nil || ref == nil {
		return nil
	}
	var e employeeLite
	if err := h.db().Table("employees").
		Select("id, employee_code, nip, nik, name, photo, is_active, no_urut").
		Where("id = ?", ref.ID).Take(&e).Error; err != nil {
		return nil
	}
	return &e
}

func (h *handler) contractImportPreview(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca.")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		validationErr(w, "file", "The file field is required.")
		return
	}
	defer file.Close()
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(header.Filename)), ".")
	if ext == "" {
		ext = "xlsx"
	}
	if header.Size > 10*1024*1024 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas terlalu besar (maksimal 10 MB).")
		return
	}
	dir := filepath.Join(os.TempDir(), "hris-contract-imports")
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, fmt.Sprintf("user-%d.%s", user.ID, ext))
	_ = os.Remove(path)
	data, err := ioReadAll(file)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca.")
		return
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas sementara.")
		return
	}
	analysis := h.analyseContractImport(path)
	if analysis.HeaderError != "" {
		_ = os.Remove(path)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}
	token := randomToken()
	contractTokens.Lock()
	contractTokens.m[token] = importTokenRecord{
		UserID: user.ID, Path: path, Name: header.Filename,
		SHA1: fileSHA1(path), Expires: time.Now().Add(60 * time.Minute),
	}
	contractTokens.Unlock()

	httpx.Data(w, httpx.H{
		"token":   token,
		"file":    httpx.H{"name": header.Filename, "size": header.Size},
		"summary": analysis.Summary,
		"rows":    analysis.Rows,
	})
}

func (h *handler) contractImportStore(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Token == "" {
		validationErr(w, "token", "The token field is required.")
		return
	}
	contractTokens.Lock()
	record, ok := contractTokens.m[body.Token]
	contractTokens.Unlock()
	if !ok || record.UserID != user.ID || time.Now().After(record.Expires) {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	if _, err := os.Stat(record.Path); err != nil || fileSHA1(record.Path) != record.SHA1 {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	analysis := h.analyseContractImport(record.Path)
	if analysis.HeaderError != "" {
		_ = os.Remove(record.Path)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}

	saved, contracts := 0, 0
	failed := []httpx.H{}
	for _, row := range analysis.Rows {
		if row.Status != "siap" {
			failed = append(failed, httpx.H{"row": row.Row, "nip": row.Nip, "errors": row.Messages})
			continue
		}
		n, err := h.commitContractsForNIP(row.Nip, record.Path)
		if err != nil {
			failed = append(failed, httpx.H{"row": row.Row, "nip": row.Nip, "errors": []string{err.Error()}})
			continue
		}
		saved++
		contracts += n
	}

	_ = os.Remove(record.Path)
	contractTokens.Lock()
	delete(contractTokens.m, body.Token)
	contractTokens.Unlock()

	message := fmt.Sprintf("%d karyawan berhasil diimpor (%d kontrak).", saved, contracts)
	if len(failed) > 0 {
		message += fmt.Sprintf(" %d baris gagal.", len(failed))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data":    httpx.H{"saved": saved, "failed": failed, "contracts": contracts},
	})
}

func (h *handler) commitContractsForNIP(nip, path string) (int, error) {
	emp := h.employeeByNip(nip)
	if emp == nil {
		return 0, fmt.Errorf("Karyawan tidak ditemukan.")
	}
	raw, err := readSpreadsheet(path)
	if err != nil {
		return 0, err
	}
	written := 0
	for i := 1; i < len(raw); i++ {
		row := raw[i]
		cell := func(n int) string {
			if n < len(row) {
				return strings.TrimSpace(row[n])
			}
			return ""
		}
		if normalizeCell(cell(0)) != nip {
			continue
		}
		start := parseDateValue(cell(3))
		if start == nil {
			continue
		}
		end := parseDateValue(cell(4))
		tipe := contractTypeCode(cell(2))
		if err := h.upsertImportedContract(emp.ID, *start, derefDate(end), tipe); err != nil {
			return written, err
		}
		written++
	}
	h.syncLatestContracts(emp.ID)
	return written, nil
}

func (h *handler) upsertImportedContract(employeeID int64, start, end, tipe string) error {
	var existingID int64
	h.db().Table("employee_contracts").Select("id").
		Where("employee_id = ? AND start_date = ? AND deleted_at IS NULL", employeeID, start).Scan(&existingID)
	var duration any
	if end != "" {
		duration = monthsDiff(start, end)
	}
	if existingID > 0 {
		return h.db().Table("employee_contracts").Where("id = ?", existingID).Updates(map[string]any{
			"contract_type":   tipe,
			"end_date":        nullableInputDate(end),
			"duration_months": duration,
			"updated_at":      nowTS(),
		}).Error
	}
	var maxVersion int64
	h.db().Table("employee_contracts").Where("employee_id = ?", employeeID).
		Select("COALESCE(MAX(version),0)").Scan(&maxVersion)
	month := strings.ReplaceAll(start[:7], "-", "")
	var seq int64
	h.db().Table("employee_contracts").Where("contract_number LIKE ?", "CTR"+month+"%").
		Select("COALESCE(MAX(CAST(SUBSTRING(contract_number, 10) AS UNSIGNED)),0)").Scan(&seq)
	number := fmt.Sprintf("CTR%s%04d", month, seq+1)
	var whID any
	if hist := h.historiesFor([]int64{employeeID})[employeeID].effective(start); hist != nil {
		whID = hist.ID
	}
	status := "active"
	if end != "" && end < today() {
		status = "expired"
	}
	return h.db().Exec(`INSERT INTO employee_contracts
		(uuid, employee_id, work_history_id, contract_number, contract_type, start_date, end_date,
		 duration_months, version, is_latest, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
		uuid4(), employeeID, whID, number, tipe, start, nullableInputDate(end), duration,
		maxVersion+1, status, nowTS(), nowTS()).Error
}

func (h *handler) syncLatestContracts(employeeID int64) {
	h.db().Table("employee_contracts").Where("employee_id = ? AND deleted_at IS NULL", employeeID).
		Update("is_latest", false)
	var id int64
	h.db().Table("employee_contracts").Select("id").
		Where("employee_id = ? AND deleted_at IS NULL", employeeID).
		Order("start_date DESC, id DESC").Limit(1).Scan(&id)
	if id > 0 {
		h.db().Table("employee_contracts").Where("id = ?", id).Update("is_latest", true)
	}
}

func ioReadAll(f io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(f, 10*1024*1024+1))
}
