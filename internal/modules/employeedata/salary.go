package employeedata

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"hris/internal/auth"
	"hris/internal/httpx"
)

// ── salary records: columns & helpers ──────────────────────────────────────

func (h *handler) salaryColumns() []httpx.H {
	var comps []componentDef
	h.db().Table("salary_components").
		Select("id, code, name, type, template, urutan, konfigurasi").
		Where("is_active = 1 AND template = ? AND deleted_at IS NULL", "konektor").
		Order("urutan, id").Scan(&comps)
	out := []httpx.H{}
	for _, c := range comps {
		cfg := c.config()
		valid := false
		for _, v := range valueColumns {
			if v == cfg.Kolom {
				valid = true
				break
			}
		}
		if !valid {
			continue
		}
		out = append(out, httpx.H{
			"component_id": c.ID,
			"code":         c.Code,
			"name":         c.Name,
			"slot":         cfg.Kolom,
			"urutan":       c.Urutan,
		})
	}
	return out
}

func (h *handler) salaryChangeTypes() ([]httpx.H, []string) {
	cs := h.loadConstants("salary_change_type")
	values := []string{}
	for _, o := range cs.options["salary_change_type"] {
		values = append(values, toStr(o["value"]))
	}
	if len(values) == 0 {
		values = []string{"initial", "adjustment", "increase", "decrease"}
	}
	return cs.options["salary_change_type"], values
}

func salaryValues(rec *salaryRecordRow) httpx.H {
	vals := httpx.H{}
	total := 0.0
	for _, col := range valueColumns {
		v := rec.value(col)
		vals[col] = v
		total += v
	}
	return httpx.H{"nilai": vals, "total": total}
}

func (h *handler) salaryRecordPayload(rec salaryRecordRow, emp *employeeLite, wbName any, cs *constantSet) httpx.H {
	vals := httpx.H{}
	total := 0.0
	for _, col := range valueColumns {
		v := rec.value(col)
		vals[col] = v
		total += v
	}
	row := httpx.H{
		"id":                rec.ID,
		"employee_id":       rec.EmployeeID,
		"effective_date":    rec.EffectiveDate,
		"end_date":          nullableNS(rec.EndDate),
		"change_type":       nullableNS(rec.ChangeType),
		"change_type_label": cs.label("salary_change_type", rec.ChangeType.String),
		"change_type_warna": cs.color("salary_change_type", rec.ChangeType.String),
		"letter_number":     nullableNS(rec.LetterNumber),
		"reason":            nullableNS(rec.Reason),
		"is_latest":         rec.IsLatest,
		"nilai":             vals,
		"total":             total,
	}
	if row["change_type_warna"] == nil {
		row["change_type_warna"] = "neutral"
	}
	if emp != nil {
		row["employee"] = httpx.H{
			"id":            emp.ID,
			"employee_code": emp.EmployeeCode,
			"nip":           nullableNS(emp.Nip),
			"name":          emp.Name,
			"work_base":     wbName,
		}
	}
	return row
}

func (h *handler) salaryFilteredEmployees(workBaseID *int64, search, changeType string) (string, []any) {
	where := strings.Builder{}
	where.WriteString("e.deleted_at IS NULL AND e.is_active = 1")
	where.WriteString(" AND EXISTS (SELECT 1 FROM employee_work_histories wh WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL AND wh.end_date IS NULL)")
	args := []any{}
	if workBaseID != nil && *workBaseID > 0 {
		where.WriteString(` AND EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL AND wh.end_date IS NULL AND wh.work_base_id = ?)`)
		args = append(args, *workBaseID)
	}
	if term := strings.TrimSpace(search); term != "" {
		like := "%" + term + "%"
		where.WriteString(" AND (e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ? OR e.nik LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if changeType != "" {
		where.WriteString(` AND EXISTS (SELECT 1 FROM employee_salaries s
			WHERE s.employee_id = e.id AND s.deleted_at IS NULL AND s.is_latest = 1 AND s.change_type = ?)`)
		args = append(args, changeType)
	}
	return where.String(), args
}

func (h *handler) salaryRecIndex(w http.ResponseWriter, r *http.Request) {
	var wbID *int64
	if v, ok := inputInt64(r.URL.Query().Get("work_base_id")); ok && v > 0 {
		wbID = &v
	}
	where, args := h.salaryFilteredEmployees(wbID, httpx.Query(r, "search"), httpx.Query(r, "change_type"))
	page, perPage := httpx.PageParams(r, 25)
	if perPage > 200 {
		perPage = 200
	}

	var total int64
	h.db().Raw("SELECT COUNT(*) FROM employees e WHERE "+where, args...).Scan(&total)

	var employees []employeeLite
	h.db().Raw(`SELECT e.id, e.employee_code, e.nip, e.nik, e.name, e.photo, e.is_active, e.no_urut
		FROM employees e WHERE `+where+` ORDER BY e.name LIMIT ? OFFSET ?`,
		append(args, perPage, (page-1)*perPage)...).Scan(&employees)

	ids := make([]int64, 0, len(employees))
	for _, e := range employees {
		ids = append(ids, e.ID)
	}
	records := h.latestRecords(ids)
	histories := h.historiesFor(ids)
	cs := h.loadConstants("salary_change_type")

	rows := make([]httpx.H, 0, len(employees))
	for _, e := range employees {
		rec, ok := records[e.ID]
		if ok {
			var wb any
			if hv := histories[e.ID].current(); hv != nil {
				wb = nullableNS(hv.WorkBaseName)
			}
			row := h.salaryRecordPayload(rec, &e, wb, cs)
			row["has_record"] = true
			rows = append(rows, row)
			continue
		}
		var wb any
		if hv := histories[e.ID].current(); hv != nil {
			wb = nullableNS(hv.WorkBaseName)
		}
		rows = append(rows, httpx.H{
			"id": nil, "employee_id": e.ID, "effective_date": nil, "end_date": nil,
			"change_type": nil, "change_type_label": nil, "change_type_warna": "neutral",
			"letter_number": nil, "reason": nil, "is_latest": false,
			"nilai": httpx.H{}, "total": 0,
			"employee": httpx.H{
				"id": e.ID, "employee_code": e.EmployeeCode,
				"nip": nullableNS(e.Nip), "name": e.Name, "work_base": wb,
			},
			"has_record": false,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":         rows,
		"columns":      h.salaryColumns(),
		"change_types": cs.options["salary_change_type"],
		"meta": httpx.H{
			"current_page": page,
			"last_page":    pageCount(total, perPage),
			"per_page":     perPage,
			"total":        total,
		},
	})
}

func pageCount(total int64, perPage int) int {
	if perPage <= 0 {
		return 0
	}
	return int((total + int64(perPage) - 1) / int64(perPage))
}

func (h *handler) latestRecords(ids []int64) map[int64]salaryRecordRow {
	out := map[int64]salaryRecordRow{}
	if len(ids) == 0 {
		return out
	}
	var rows []salaryRecordRow
	h.db().Table("employee_salaries").Select(salaryRecordSelect).
		Where("employee_id IN ? AND is_latest = 1 AND deleted_at IS NULL", ids).Scan(&rows)
	for _, row := range rows {
		out[row.EmployeeID] = row
	}
	return out
}

func (h *handler) salaryRecCatalog(w http.ResponseWriter, _ *http.Request) {
	cs := h.loadConstants("salary_change_type")
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":         h.salaryColumns(),
		"change_types": cs.options["salary_change_type"],
	})
}

func (h *handler) salaryRecEmployees(w http.ResponseWriter, r *http.Request) {
	var wbID *int64
	if v, ok := inputInt64(r.URL.Query().Get("work_base_id")); ok && v > 0 {
		wbID = &v
	}
	where, args := h.salaryFilteredEmployees(wbID, httpx.Query(r, "search"), "")
	limit := int64(httpx.QueryInt(r, "limit", 50))
	if limit > 100 {
		limit = 100
	}
	var rows []employeeLite
	h.db().Raw(`SELECT e.id, e.employee_code, e.nip, e.nik, e.name, e.photo, e.is_active, e.no_urut
		FROM employees e WHERE `+where+` ORDER BY e.name LIMIT ?`, append(args, limit)...).Scan(&rows)
	out := make([]httpx.H, 0, len(rows))
	for _, e := range rows {
		out = append(out, httpx.H{
			"id": e.ID, "employee_code": e.EmployeeCode,
			"nip": nullableNS(e.Nip), "name": e.Name,
		})
	}
	httpx.Data(w, out)
}

func (h *handler) entitlementIDs(employeeID, periodID int64) []int64 {
	ids := []int64{}
	h.db().Table("employee_salary_components").
		Where("employee_id = ? AND pay_period_id = ?", employeeID, periodID).
		Pluck("salary_component_id", &ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

func (h *handler) salaryRecEntitlements(w http.ResponseWriter, r *http.Request) {
	empID, ok := inputInt64(r.URL.Query().Get("employee_id"))
	if !ok || empID <= 0 {
		validationErr(w, "employee_id", "The employee id field is required.")
		return
	}
	date := strings.TrimSpace(httpx.Query(r, "effective_date"))
	if date == "" {
		validationErr(w, "effective_date", "The effective date field is required.")
		return
	}
	p := h.periodForDate(date)
	entitled := []int64{}
	if p != nil {
		entitled = h.entitlementIDs(empID, p.ID)
	}
	httpx.Data(w, httpx.H{"period": periodBrief(p), "entitled": entitled})
}

func (h *handler) salaryRecShow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "salary")
	if !ok {
		notFound(w)
		return
	}
	rec := h.recordByID(id)
	if rec == nil {
		notFound(w)
		return
	}
	emp := h.employeeByID(rec.EmployeeID)
	cs := h.loadConstants("salary_change_type")
	var wb any
	if emp != nil {
		if hv := h.historiesFor([]int64{emp.ID})[emp.ID].current(); hv != nil {
			wb = nullableNS(hv.WorkBaseName)
		}
	}
	httpx.Data(w, h.salaryRecordPayload(*rec, emp, wb, cs))
}

func (h *handler) recordByID(id int64) *salaryRecordRow {
	var rec salaryRecordRow
	err := h.db().Table("employee_salaries").Select(salaryRecordSelect).
		Where("id = ? AND deleted_at IS NULL", id).Take(&rec).Error
	if err != nil {
		return nil
	}
	return &rec
}

func (h *handler) salaryRecForEmployee(w http.ResponseWriter, r *http.Request) {
	empID, ok := pathID(r, "employee")
	if !ok {
		notFound(w)
		return
	}
	emp := h.employeeByID(empID)
	if emp == nil {
		notFound(w)
		return
	}
	var rows []salaryRecordRow
	h.db().Table("employee_salaries").Select(salaryRecordSelect).
		Where("employee_id = ? AND deleted_at IS NULL", empID).
		Order("effective_date DESC, id DESC").Scan(&rows)

	cs := h.loadConstants("salary_change_type")
	var wb any
	if hv := h.historiesFor([]int64{empID})[empID].current(); hv != nil {
		wb = nullableNS(hv.WorkBaseName)
	}

	out := make([]httpx.H, 0, len(rows))
	for _, rec := range rows {
		out = append(out, h.salaryRecordPayload(rec, emp, wb, cs))
	}

	var p *payPeriod
	if pid, ok := inputInt64(r.URL.Query().Get("pay_period_id")); ok && pid > 0 {
		p = h.periodByID(pid)
	} else {
		p = h.periodForDate(today())
	}
	entitled := []int64{}
	if p != nil {
		entitled = h.entitlementIDs(empID, p.ID)
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    out,
		"columns": h.salaryColumns(),
		"employee": httpx.H{
			"id": emp.ID, "employee_code": emp.EmployeeCode,
			"nip": nullableNS(emp.Nip), "name": emp.Name, "work_base": wb,
		},
		"period":       periodBrief(p),
		"entitlements": entitled,
	})
}

func (h *handler) salaryRecStore(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "effective_date", "Data tidak terbaca.")
		return
	}
	empID, ok := inputInt64(body["employee_id"])
	if !ok || empID <= 0 || h.employeeByID(empID) == nil {
		validationErr(w, "employee_id", "The selected employee id is invalid.")
		return
	}
	date := strings.TrimSpace(inputStr(body["effective_date"]))
	if _, err := time.Parse("2006-01-02", date); err != nil {
		validationErr(w, "effective_date", "The effective date field is required.")
		return
	}
	if msg := validateSalaryMeta(body, date); msg != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, msg)
		return
	}

	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	id, inherited, err := h.createSalaryRecord(empID, body, actorID)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	rec := h.recordByID(id)
	if rec == nil {
		httpx.Err(w, http.StatusInternalServerError, "Record gaji gagal dibaca kembali.")
		return
	}
	emp := h.employeeByID(empID)
	cs := h.loadConstants("salary_change_type")
	var wb any
	if hv := h.historiesFor([]int64{empID})[empID].current(); hv != nil {
		wb = nullableNS(hv.WorkBaseName)
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message":      "Gaji disimpan.",
		"data":         h.salaryRecordPayload(*rec, emp, wb, cs),
		"inherited":    inherited,
		"entitlements": h.entitlementPayload(*rec),
	})
}

func validateSalaryMeta(body map[string]any, effective string) string {
	if raw, ok := body["end_date"]; ok && raw != nil {
		end := strings.TrimSpace(inputStr(raw))
		if end != "" {
			if _, err := time.Parse("2006-01-02", end); err != nil {
				return "The end date is not a valid date."
			}
			if end < effective {
				return "The end date must be a date after or equal to effective date."
			}
		}
	}
	if raw, ok := body["change_type"]; ok && raw != nil {
		ct := strings.TrimSpace(inputStr(raw))
		if ct != "" && len(ct) > 30 {
			return "The change type may not be greater than 30 characters."
		}
	}
	for _, col := range valueColumns {
		if raw, ok := body[col]; ok && raw != nil {
			if s := strings.TrimSpace(inputStr(raw)); s != "" {
				if _, err := strconv.ParseFloat(s, 64); err != nil {
					return "The " + col + " must be a number."
				}
			}
		}
	}
	return ""
}

func (h *handler) entitlementPayload(rec salaryRecordRow) httpx.H {
	p := h.periodForDate(rec.EffectiveDate)
	entitled := []int64{}
	if p != nil {
		entitled = h.entitlementIDs(rec.EmployeeID, p.ID)
	}
	return httpx.H{
		"period":   periodBrief(p),
		"entitled": entitled,
	}
}

func (h *handler) createSalaryRecord(empID int64, body map[string]any, actorID any) (int64, []string, error) {
	date := strings.TrimSpace(inputStr(body["effective_date"]))
	values := map[string]*float64{}
	for _, col := range valueColumns {
		raw, present := body[col]
		if !present || raw == nil || strings.TrimSpace(inputStr(raw)) == "" {
			values[col] = nil // inherit
			continue
		}
		f := inputFloat(raw)
		if f == nil {
			return 0, nil, fmt.Errorf("Nilai %s tidak valid.", col)
		}
		values[col] = f
	}

	inherited := []string{}
	var previous salaryRecordRow
	previousFound := false
	needPrevious := false
	for _, v := range values {
		if v == nil {
			needPrevious = true
		}
	}
	if needPrevious {
		var rows []salaryRecordRow
		h.db().Table("employee_salaries").Select(salaryRecordSelect).
			Where("employee_id = ? AND effective_date < ? AND deleted_at IS NULL", empID, date).
			Order("effective_date DESC, id DESC").Limit(1).Scan(&rows)
		if len(rows) > 0 {
			previous = rows[0]
			previousFound = true
		}
	}

	finalValues := map[string]float64{}
	for _, col := range valueColumns {
		if values[col] != nil {
			finalValues[col] = *values[col]
			continue
		}
		if previousFound {
			finalValues[col] = previous.value(col)
			inherited = append(inherited, col)
		} else {
			finalValues[col] = 0
		}
	}

	endDate := nullableInputDate(body["end_date"])
	changeType := nullableMeta(body, "change_type")
	letter := nullableMeta(body, "letter_number")
	reason := nullableMeta(body, "reason")

	newUUID := uuid4()
	err := h.db().Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, tunjangan_lain,
		 premi, insentif, extra_1, extra_2, effective_date, end_date, change_type,
		 letter_number, reason, is_latest, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?)`,
		newUUID, empID,
		finalValues["gaji_pokok"], finalValues["tunjangan"], finalValues["tunjangan_masa_kerja"],
		finalValues["tunjangan_lain"], finalValues["premi"], finalValues["insentif"],
		finalValues["extra_1"], finalValues["extra_2"], date, endDate, changeType,
		letter, reason, actorID, actorID, nowTS(), nowTS()).Error
	if err != nil {
		return 0, nil, err
	}
	var id int64
	h.db().Table("employee_salaries").Select("id").Where("uuid = ?", newUUID).Scan(&id)
	h.syncLatest(empID)
	return id, inherited, nil
}

func nullableInputDate(v any) any {
	s := strings.TrimSpace(inputStr(v))
	if s == "" {
		return nil
	}
	return s
}

func nullableMeta(body map[string]any, key string) any {
	raw, ok := body[key]
	if !ok || raw == nil {
		return nil
	}
	s := strings.TrimSpace(inputStr(raw))
	if s == "" {
		return nil
	}
	return s
}

func (h *handler) syncLatest(empID int64) {
	h.db().Table("employee_salaries").
		Where("employee_id = ? AND deleted_at IS NULL AND is_latest = 1", empID).
		Update("is_latest", false)
	var id int64
	h.db().Table("employee_salaries").Select("id").
		Where("employee_id = ? AND deleted_at IS NULL", empID).
		Order("effective_date DESC, id DESC").Limit(1).Scan(&id)
	if id > 0 {
		h.db().Table("employee_salaries").Where("id = ?", id).Update("is_latest", true)
	}
}

func (h *handler) salaryRecUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "salary")
	if !ok {
		notFound(w)
		return
	}
	rec := h.recordByID(id)
	if rec == nil {
		notFound(w)
		return
	}
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "effective_date", "Data tidak terbaca.")
		return
	}
	date := rec.EffectiveDate
	if raw, present := body["effective_date"]; present {
		date = strings.TrimSpace(inputStr(raw))
		if _, err := time.Parse("2006-01-02", date); err != nil {
			validationErr(w, "effective_date", "The effective date field is required.")
			return
		}
	}
	if msg := validateSalaryMeta(body, date); msg != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, msg)
		return
	}

	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}

	// Values: absent keeps the current record; empty means "inherit previous".
	finalValues := map[string]float64{}
	inheritCols := []string{}
	for _, col := range valueColumns {
		raw, present := body[col]
		if !present {
			finalValues[col] = rec.value(col)
			continue
		}
		if raw == nil || strings.TrimSpace(inputStr(raw)) == "" {
			inheritCols = append(inheritCols, col)
			finalValues[col] = 0
			continue
		}
		f := inputFloat(raw)
		if f == nil {
			httpx.Err(w, http.StatusUnprocessableEntity, "Nilai "+col+" tidak valid.")
			return
		}
		finalValues[col] = *f
	}
	inherited := []string{}
	if len(inheritCols) > 0 {
		var rows []salaryRecordRow
		h.db().Table("employee_salaries").Select(salaryRecordSelect).
			Where("employee_id = ? AND effective_date < ? AND id <> ? AND deleted_at IS NULL", rec.EmployeeID, date, rec.ID).
			Order("effective_date DESC, id DESC").Limit(1).Scan(&rows)
		if len(rows) > 0 {
			for _, col := range inheritCols {
				finalValues[col] = rows[0].value(col)
				inherited = append(inherited, col)
			}
		}
	}

	updates := map[string]any{
		"effective_date":       date,
		"gaji_pokok":           finalValues["gaji_pokok"],
		"tunjangan":            finalValues["tunjangan"],
		"tunjangan_masa_kerja": finalValues["tunjangan_masa_kerja"],
		"tunjangan_lain":       finalValues["tunjangan_lain"],
		"premi":                finalValues["premi"],
		"insentif":             finalValues["insentif"],
		"extra_1":              finalValues["extra_1"],
		"extra_2":              finalValues["extra_2"],
		"updated_by":           actorID,
		"updated_at":           nowTS(),
	}
	// Fix: omitting end_date must not erase it; sending null does clear it.
	if raw, present := body["end_date"]; present {
		updates["end_date"] = nullableInputDate(raw)
	}
	if raw, present := body["change_type"]; present {
		updates["change_type"] = nullableMeta(map[string]any{"v": raw}, "v")
	}
	if raw, present := body["letter_number"]; present {
		updates["letter_number"] = nullableMeta(map[string]any{"v": raw}, "v")
	}
	if raw, present := body["reason"]; present {
		updates["reason"] = nullableMeta(map[string]any{"v": raw}, "v")
	}

	h.db().Table("employee_salaries").Where("id = ?", rec.ID).Updates(updates)
	h.syncLatest(rec.EmployeeID)

	fresh := h.recordByID(rec.ID)
	emp := h.employeeByID(rec.EmployeeID)
	cs := h.loadConstants("salary_change_type")
	var wb any
	if hv := h.historiesFor([]int64{rec.EmployeeID})[rec.EmployeeID].current(); hv != nil {
		wb = nullableNS(hv.WorkBaseName)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":      "Perubahan gaji disimpan.",
		"data":         h.salaryRecordPayload(*fresh, emp, wb, cs),
		"inherited":    inherited,
		"entitlements": h.entitlementPayload(*fresh),
	})
}

func (h *handler) salaryRecDestroy(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "salary")
	if !ok {
		notFound(w)
		return
	}
	rec := h.recordByID(id)
	if rec == nil {
		notFound(w)
		return
	}
	var locked int64
	h.db().Raw(`SELECT COUNT(*) FROM pay_records pr
		JOIN pay_periods pp ON pp.id = pr.pay_period_id
		WHERE pr.employee_id = ? AND pr.locked_at IS NOT NULL AND pr.deleted_at IS NULL
		  AND pp.deleted_at IS NULL AND pp.start_date <= ? AND pp.end_date >= ?`,
		rec.EmployeeID, rec.EffectiveDate, rec.EffectiveDate).Scan(&locked)
	if locked > 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Record gaji tidak bisa dihapus karena payroll periode terkait sudah dikunci.")
		return
	}
	h.db().Table("employee_salaries").Where("id = ?", id).
		Updates(map[string]any{"deleted_at": nowTS(), "updated_at": nowTS(), "is_latest": false})
	h.syncLatest(rec.EmployeeID)
	httpx.OK(w, "Record gaji dihapus.")
}

// ── salary grid ────────────────────────────────────────────────────────────

func (h *handler) gridColumns() []httpx.H {
	var comps []componentDef
	h.db().Table("salary_components").
		Select("id, code, name, type, template, urutan").
		Where("is_active = 1 AND deleted_at IS NULL").Order("urutan, id").Scan(&comps)
	out := make([]httpx.H, 0, len(comps))
	for _, c := range comps {
		out = append(out, httpx.H{
			"id": c.ID, "code": c.Code, "name": c.Name,
			"type": c.Type, "template": c.Template, "urutan": c.Urutan,
		})
	}
	return out
}

func (h *handler) gridEmployeeIDs(p *payPeriod, wbID int64, search string) []int64 {
	q := h.db().Table("employees e").
		Select("e.id").
		Where(`EXISTS (SELECT 1 FROM employee_period_members m
			WHERE m.employee_id = e.id AND m.pay_period_id = ? AND m.work_base_id = ?)`, p.ID, wbID).
		Where("e.deleted_at IS NULL")
	if term := strings.TrimSpace(search); term != "" {
		like := "%" + term + "%"
		q = q.Where("(e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ?)", like, like, like)
	}
	var ids []int64
	q.Order("e.name").Pluck("id", &ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

func (h *handler) salaryGridIndex(w http.ResponseWriter, r *http.Request) {
	pid, ok := inputInt64(r.URL.Query().Get("pay_period_id"))
	if !ok || pid <= 0 {
		validationErr(w, "pay_period_id", "The pay period id field is required.")
		return
	}
	wbID, ok := inputInt64(r.URL.Query().Get("work_base_id"))
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	p := h.periodByID(pid)
	if p == nil {
		validationErr(w, "pay_period_id", "The selected pay period id is invalid.")
		return
	}

	allIDs := h.gridEmployeeIDs(p, wbID, httpx.Query(r, "search"))
	page, perPage := httpx.PageParams(r, 25)
	if perPage > 200 {
		perPage = 200
	}
	total := int64(len(allIDs))
	start := (page - 1) * perPage
	if start > len(allIDs) {
		start = len(allIDs)
	}
	end := start + perPage
	if end > len(allIDs) {
		end = len(allIDs)
	}
	pageIDs := allIDs[start:end]

	var employees []employeeLite
	if len(pageIDs) > 0 {
		h.db().Table("employees").
			Select("id, employee_code, nip, nik, name, photo, is_active, no_urut").
			Where("id IN ?", pageIDs).Order("name").Scan(&employees)
	}

	entitled := map[int64][]int64{}
	if len(pageIDs) > 0 {
		var rows []struct {
			EmployeeID  int64 `gorm:"column:employee_id"`
			ComponentID int64 `gorm:"column:salary_component_id"`
		}
		h.db().Table("employee_salary_components").
			Select("employee_id, salary_component_id").
			Where("pay_period_id = ? AND employee_id IN ?", p.ID, pageIDs).Scan(&rows)
		for _, row := range rows {
			entitled[row.EmployeeID] = append(entitled[row.EmployeeID], row.ComponentID)
		}
	}

	histories := h.historiesFor(pageIDs)
	rows := make([]httpx.H, 0, len(employees))
	for _, e := range employees {
		var wbName any
		if hv := histories[e.ID].effective(p.StartDate); hv != nil {
			wbName = nullableNS(hv.WorkBaseName)
		}
		list := entitled[e.ID]
		if list == nil {
			list = []int64{}
		}
		rows = append(rows, httpx.H{
			"id":            e.ID,
			"employee_code": e.EmployeeCode,
			"nip":           nullableNS(e.Nip),
			"name":          e.Name,
			"photo":         nullableNS(e.Photo),
			"work_base":     wbName,
			"department":    nil,
			"entitled":      list,
		})
	}

	// Entitled counts cover every employee matching the filter, not this page.
	counts := map[string]int64{}
	if len(allIDs) > 0 {
		var crow []struct {
			SalaryComponentID int64 `gorm:"column:salary_component_id"`
			Aggregate         int64 `gorm:"column:aggregate"`
		}
		h.db().Table("employee_salary_components").
			Select("salary_component_id, COUNT(*) AS aggregate").
			Where("pay_period_id = ? AND employee_id IN ?", p.ID, allIDs).
			Group("salary_component_id").Scan(&crow)
		for _, c := range crow {
			counts[strconv.FormatInt(c.SalaryComponentID, 10)] = c.Aggregate
		}
	}

	var terisi int64
	h.db().Table("employee_salary_components").Where("pay_period_id = ?", p.ID).Limit(1).Count(&terisi)

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    rows,
		"columns": h.gridColumns(),
		"meta": httpx.H{
			"current_page": page,
			"last_page":    pageCount(total, perPage),
			"per_page":     perPage,
			"total":        total,
		},
		"entitled_counts": counts,
		"period":          periodPayload(p),
		"terisi":          terisi > 0,
	})
}

func (h *handler) salaryGridPeriods(w http.ResponseWriter, _ *http.Request) {
	var rows []payPeriod
	h.db().Table("pay_periods").Select(periodSelect).Where("deleted_at IS NULL").
		Order("period_year DESC, period_month DESC").Scan(&rows)
	out := make([]httpx.H, 0, len(rows))
	for i := range rows {
		out = append(out, periodPayload(&rows[i]))
	}
	httpx.Data(w, out)
}

func (h *handler) salaryGridExport(w http.ResponseWriter, r *http.Request) {
	pid, ok := inputInt64(r.URL.Query().Get("pay_period_id"))
	if !ok || pid <= 0 {
		validationErr(w, "pay_period_id", "The pay period id field is required.")
		return
	}
	wbID, ok := inputInt64(r.URL.Query().Get("work_base_id"))
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	p := h.periodByID(pid)
	if p == nil {
		validationErr(w, "pay_period_id", "The selected pay period id is invalid.")
		return
	}

	ids := h.gridEmployeeIDs(p, wbID, httpx.Query(r, "search"))
	members := memberSet(h.periodMemberIDs(p.ID, &wbID))
	ents := h.entitlementsFor(p.ID, ids)
	records := h.salaryRecordsForBefore(ids, salaryCutoffDate(p))
	histories := h.historiesFor(ids)
	columns := h.activeComponents()

	type exportRow struct {
		emp   employeeLite
		hist  *historyRow
		vals  map[string]float64
		total float64
	}
	rows := []exportRow{}
	for _, id := range ids {
		if !members[id] || len(ents[id]) == 0 {
			continue
		}
		var recPtr *salaryRecordRow
		if rec, ok := records[id]; ok {
			recPtr = &rec
		}
		hist := histories[id].overlapping(p.StartDate, p.EndDate)
		if hist == nil {
			hist = histories[id].latest()
		}
		values := entitlementValues(ents[id], recPtr, p, tenureYearsFor(histories[id].current(), p.EndDate))
		total := 0.0
		for _, v := range values {
			total += v
		}
		emp := h.employeeByID(id)
		if emp == nil {
			continue
		}
		rows = append(rows, exportRow{emp: *emp, hist: hist, vals: values, total: total})
	}
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada karyawan dengan hak komponen pada periode/work base ini.")
		return
	}

	header := []string{"Kode", "NIP", "Nama", "Bagian", "Jabatan", "Work Base"}
	for _, c := range columns {
		header = append(header, c.Name)
	}
	header = append(header, "Total")
	data := make([][]any, 0, len(rows))
	for _, row := range rows {
		line := []any{row.emp.EmployeeCode, nullableNS(row.emp.Nip), row.emp.Name, "", "", ""}
		if row.hist != nil {
			line[3] = nullableNS(row.hist.DepartmentName)
			line[4] = nullableNS(row.hist.PositionName)
			if row.hist.WorkBaseName.Valid {
				line[5] = row.hist.WorkBaseCode.String + " — " + row.hist.WorkBaseName.String
			}
		}
		for _, c := range columns {
			if v, ok := row.vals[c.upperCode()]; ok {
				line = append(line, v)
			} else {
				line = append(line, "")
			}
		}
		line = append(line, row.total)
		data = append(data, line)
	}
	filename := "hak-komponen-" + p.code() + "-" + time.Now().Format("20060102-150405") + ".xlsx"
	_ = writeXLSX(w, filename, "Hak Komponen", header, data)
}

func (h *handler) gridMemberEmployee(empID int64, periodID int64) bool {
	var n int64
	h.db().Table("employee_period_members").
		Where("employee_id = ? AND pay_period_id = ?", empID, periodID).Count(&n)
	return n > 0
}

func (h *handler) salaryGridToggle(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EmployeeID        any `json:"employee_id"`
		SalaryComponentID any `json:"salary_component_id"`
		PayPeriodID       any `json:"pay_period_id"`
		Entitled          any `json:"entitled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "employee_id", "Data tidak terbaca.")
		return
	}
	empID, ok := inputInt64(body.EmployeeID)
	if !ok || empID <= 0 {
		validationErr(w, "employee_id", "The employee id field is required.")
		return
	}
	compID, ok := inputInt64(body.SalaryComponentID)
	if !ok || compID <= 0 {
		validationErr(w, "salary_component_id", "The salary component id field is required.")
		return
	}
	pid, ok := inputInt64(body.PayPeriodID)
	if !ok || pid <= 0 {
		validationErr(w, "pay_period_id", "The pay period id field is required.")
		return
	}
	if !h.gridMemberEmployee(empID, pid) {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Karyawan ini tidak ada di daftar Karyawan Periode untuk periode tersebut. Tandai dulu di tab Karyawan Periode halaman ini.")
		return
	}

	if inputBool(body.Entitled) {
		var n int64
		h.db().Table("employee_salary_components").
			Where("employee_id = ? AND salary_component_id = ? AND pay_period_id = ?", empID, compID, pid).Count(&n)
		if n == 0 {
			h.db().Exec(`INSERT INTO employee_salary_components
				(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, compID, pid, nowTS(), nowTS())
			var newID int64
			h.db().Table("employee_salary_components").Select("id").
				Where("employee_id = ? AND salary_component_id = ? AND pay_period_id = ?", empID, compID, pid).Scan(&newID)
			httpx.JSON(w, http.StatusOK, httpx.H{"message": "Komponen dinyalakan.", "data": httpx.H{"id": newID}})
			return
		}
		var existingID int64
		h.db().Table("employee_salary_components").Select("id").
			Where("employee_id = ? AND salary_component_id = ? AND pay_period_id = ?", empID, compID, pid).Scan(&existingID)
		httpx.JSON(w, http.StatusOK, httpx.H{"message": "Komponen sudah menyala.", "data": httpx.H{"id": existingID}})
		return
	}

	res := h.db().Exec("DELETE FROM employee_salary_components WHERE employee_id = ? AND salary_component_id = ? AND pay_period_id = ?", empID, compID, pid)
	message := "Komponen memang sudah mati."
	if res.RowsAffected > 0 {
		message = "Komponen dimatikan."
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": message, "data": nil})
}

func (h *handler) salaryGridBulk(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EmployeeIDs       []any  `json:"employee_ids"`
		AllMatching       any    `json:"all_matching"`
		SalaryComponentID any    `json:"salary_component_id"`
		PayPeriodID       any    `json:"pay_period_id"`
		Entitled          any    `json:"entitled"`
		WorkBaseID        any    `json:"work_base_id"`
		Search            string `json:"search"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "employee_ids", "Data tidak terbaca.")
		return
	}
	compID, ok := inputInt64(body.SalaryComponentID)
	if !ok || compID <= 0 {
		validationErr(w, "salary_component_id", "The salary component id field is required.")
		return
	}
	pid, ok := inputInt64(body.PayPeriodID)
	if !ok || pid <= 0 {
		validationErr(w, "pay_period_id", "The pay period id field is required.")
		return
	}
	wbID, ok := inputInt64(body.WorkBaseID)
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	entitled := inputBool(body.Entitled)
	p := h.periodByID(pid)
	if p == nil {
		validationErr(w, "pay_period_id", "The selected pay period id is invalid.")
		return
	}

	ids := []int64{}
	if inputBool(body.AllMatching) {
		ids = h.gridEmployeeIDs(p, wbID, body.Search)
	} else {
		if len(body.EmployeeIDs) == 0 || len(body.EmployeeIDs) > 1000 {
			validationErr(w, "employee_ids", "The employee ids field is required.")
			return
		}
		seen := map[int64]bool{}
		for _, raw := range body.EmployeeIDs {
			id, ok := inputInt64(raw)
			if !ok || id <= 0 {
				continue
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}

	affected := int64(0)
	if entitled {
		// Fix: rights may only exist for actual Karyawan Periode members.
		for _, id := range ids {
			if !h.gridMemberEmployeeInWB(id, pid, wbID) {
				httpx.Err(w, http.StatusUnprocessableEntity,
					"Ada karyawan yang tidak ada di daftar Karyawan Periode untuk periode tersebut. Tandai dulu di tab Karyawan Periode halaman ini.")
				return
			}
		}
		for _, id := range ids {
			var n int64
			h.db().Table("employee_salary_components").
				Where("employee_id = ? AND salary_component_id = ? AND pay_period_id = ?", id, compID, pid).Count(&n)
			if n == 0 {
				h.db().Exec(`INSERT INTO employee_salary_components
					(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), id, compID, pid, nowTS(), nowTS())
				affected++
			}
		}
		httpx.JSON(w, http.StatusOK, httpx.H{"message": fmt.Sprintf("%d karyawan dinyalakan.", affected), "affected": affected})
		return
	}

	if len(ids) > 0 {
		res := h.db().Exec("DELETE FROM employee_salary_components WHERE pay_period_id = ? AND salary_component_id = ? AND employee_id IN ?", pid, compID, ids)
		affected = res.RowsAffected
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": fmt.Sprintf("%d karyawan dimatikan.", affected), "affected": affected})
}

func (h *handler) gridMemberEmployeeInWB(empID, periodID, wbID int64) bool {
	var n int64
	h.db().Table("employee_period_members").
		Where("employee_id = ? AND pay_period_id = ? AND work_base_id = ?", empID, periodID, wbID).Count(&n)
	return n > 0
}

func (h *handler) salaryGridPreparePreview(w http.ResponseWriter, r *http.Request) {
	p, wbID, ok := h.prepareRequest(w, r)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, h.preparationPreview(p, wbID))
}

func (h *handler) salaryGridPrepare(w http.ResponseWriter, r *http.Request) {
	p, wbID, ok := h.prepareRequest(w, r)
	if !ok {
		return
	}
	created, skipped, employees := h.preparationPrepare(p, wbID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":   fmt.Sprintf("%d baris dibuat untuk %d karyawan pada daftar periode ini.", created, employees),
		"created":   created,
		"skipped":   skipped,
		"employees": employees,
	})
}

func (h *handler) prepareRequest(w http.ResponseWriter, r *http.Request) (*payPeriod, int64, bool) {
	var body struct {
		PayPeriodID any `json:"pay_period_id"`
		WorkBaseID  any `json:"work_base_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "pay_period_id", "Data tidak terbaca.")
		return nil, 0, false
	}
	pid, ok := inputInt64(body.PayPeriodID)
	if !ok || pid <= 0 {
		validationErr(w, "pay_period_id", "The pay period id field is required.")
		return nil, 0, false
	}
	wbID, ok := inputInt64(body.WorkBaseID)
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return nil, 0, false
	}
	p := h.periodByID(pid)
	if p == nil {
		validationErr(w, "pay_period_id", "The selected pay period id is invalid.")
		return nil, 0, false
	}
	return p, wbID, true
}

func (h *handler) preparationData(p *payPeriod, wbID int64) (employeeIDs []int64, previous *payPeriod, rowsByComponent map[int64]int, existingCount int) {
	employeeIDs = h.periodMemberIDs(p.ID, &wbID)
	previous = h.previousPeriod(p)
	rowsByComponent = map[int64]int{}
	if len(employeeIDs) == 0 {
		return
	}

	carried := map[int64][]int64{}
	if previous != nil {
		var rows []struct {
			EmployeeID  int64 `gorm:"column:employee_id"`
			ComponentID int64 `gorm:"column:salary_component_id"`
		}
		h.db().Table("employee_salary_components").
			Select("employee_id, salary_component_id").
			Where("pay_period_id = ? AND employee_id IN ?", previous.ID, employeeIDs).Scan(&rows)
		for _, row := range rows {
			carried[row.EmployeeID] = append(carried[row.EmployeeID], row.ComponentID)
		}
	}
	defaults := []int64{}
	h.db().Table("salary_components").Where("is_active = 1 AND is_default = 1 AND deleted_at IS NULL").Pluck("id", &defaults)

	existing := map[int64]map[int64]bool{}
	var rows []struct {
		EmployeeID  int64 `gorm:"column:employee_id"`
		ComponentID int64 `gorm:"column:salary_component_id"`
	}
	h.db().Table("employee_salary_components").
		Select("employee_id, salary_component_id").
		Where("pay_period_id = ? AND employee_id IN ?", p.ID, employeeIDs).Scan(&rows)
	for _, row := range rows {
		if existing[row.EmployeeID] == nil {
			existing[row.EmployeeID] = map[int64]bool{}
		}
		existing[row.EmployeeID][row.ComponentID] = true
	}

	for _, empID := range employeeIDs {
		comps := carried[empID]
		if len(comps) == 0 {
			comps = defaults
		}
		seen := map[int64]bool{}
		for _, c := range comps {
			if seen[c] {
				continue
			}
			seen[c] = true
			if existing[empID][c] {
				existingCount++
				continue
			}
			rowsByComponent[c]++
		}
	}
	return
}

func (h *handler) preparationPreview(p *payPeriod, wbID int64) httpx.H {
	ids, prev, rowsByComponent, existingCount := h.preparationData(p, wbID)
	perComponent := httpx.H{}
	total := 0
	for id, n := range rowsByComponent {
		perComponent[strconv.FormatInt(id, 10)] = httpx.H{"jumlah": n}
		total += n
	}
	return httpx.H{
		"period":          periodBrief(p),
		"previous_period": periodBrief(prev),
		"ringkasan": httpx.H{
			"karyawan_aktif":    len(ids),
			"baris_akan_dibuat": total,
			"baris_sudah_ada":   existingCount,
		},
		"per_komponen": perComponent,
	}
}

func (h *handler) preparationPrepare(p *payPeriod, wbID int64) (created int, skipped int, employees int) {
	ids, prev, _, existingCount := h.preparationData(p, wbID)
	employees = len(ids)

	carried := map[int64][]int64{}
	if prev != nil {
		var rows []struct {
			EmployeeID  int64 `gorm:"column:employee_id"`
			ComponentID int64 `gorm:"column:salary_component_id"`
		}
		h.db().Table("employee_salary_components").
			Select("employee_id, salary_component_id").
			Where("pay_period_id = ? AND employee_id IN ?", prev.ID, ids).Scan(&rows)
		for _, row := range rows {
			carried[row.EmployeeID] = append(carried[row.EmployeeID], row.ComponentID)
		}
	}
	defaults := []int64{}
	h.db().Table("salary_components").Where("is_active = 1 AND is_default = 1 AND deleted_at IS NULL").Pluck("id", &defaults)

	existing := map[int64]map[int64]bool{}
	var rows []struct {
		EmployeeID  int64 `gorm:"column:employee_id"`
		ComponentID int64 `gorm:"column:salary_component_id"`
	}
	h.db().Table("employee_salary_components").
		Select("employee_id, salary_component_id").
		Where("pay_period_id = ? AND employee_id IN ?", p.ID, ids).Scan(&rows)
	for _, row := range rows {
		if existing[row.EmployeeID] == nil {
			existing[row.EmployeeID] = map[int64]bool{}
		}
		existing[row.EmployeeID][row.ComponentID] = true
	}
	skipped = existingCount

	for _, empID := range ids {
		comps := carried[empID]
		if len(comps) == 0 {
			comps = defaults
		}
		seen := map[int64]bool{}
		for _, c := range comps {
			if seen[c] {
				continue
			}
			seen[c] = true
			if existing[empID][c] {
				continue
			}
			h.db().Exec(`INSERT INTO employee_salary_components
				(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, c, p.ID, nowTS(), nowTS())
			created++
			if existing[empID] == nil {
				existing[empID] = map[int64]bool{}
			}
			existing[empID][c] = true
		}
	}
	return
}

// ── salary import (two-phase) ──────────────────────────────────────────────

type importTokenRecord struct {
	UserID  int64
	Path    string
	Name    string
	SHA1    string
	Expires time.Time
}

var salaryTokens = struct {
	sync.Mutex
	m map[string]importTokenRecord
}{m: map[string]importTokenRecord{}}

const importExpiredMessage = "Pratinjau sudah kedaluwarsa atau bukan milik Anda. Unggah ulang berkasnya."

func randomToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func fileSHA1(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

type salaryImportRow struct {
	Row           int            `json:"row"`
	Nip           string         `json:"nip"`
	Name          *string        `json:"name"`
	Message       *string        `json:"message"`
	Payload       map[string]any `json:"-"`
	EmployeeID    int64          `json:"employee_id,omitempty"`
	EffectiveDate string         `json:"effective_date,omitempty"`
	Total         float64        `json:"total,omitempty"`
	Period        *string        `json:"period,omitempty"`
	PunyaHak      bool           `json:"punya_hak"`
	Status        string         `json:"status"`
}

type salaryAnalysis struct {
	HeaderError        string
	Rows               []salaryImportRow
	BlankRows          int
	UnknownHeadings    []string
	WithoutEntitlement int
}

// salaryHeadingMap maps a normalized spreadsheet heading to the column it feeds.
// The aliases follow the spellings actually found in the files HR sends: "Nomer
// Surat" (not "Nomor") and "Insentive" both used to land in unknown_headings and
// were dropped silently.
var salaryHeadingMap = map[string]string{
	"nip":            "nip",
	"nama":           "name",
	"gajipokok":      "gaji_pokok",
	"tunjanganskill": "tunjangan",
	"tunjangan":      "tunjangan",
	"insentif":       "insentif",
	"insentive":      "insentif",
	"premi":          "premi",
	"tanggalefektif": "effective_date",
	"tanggalakhir":   "end_date",
	"enddate":        "end_date",
	"nomorsurat":     "letter_number",
	"nomersurat":     "letter_number",
	"nosurat":        "letter_number",
	"alasan":         "reason",
}

func parseSalaryHeaderRow(cells []string) (map[int]string, []string) {
	columns := map[int]string{}
	unknown := []string{}
	for idx, cell := range cells {
		label := strings.TrimSpace(cell)
		if label == "" {
			continue
		}
		target, ok := salaryHeadingMap[normalizeHeading(label)]
		if !ok {
			unknown = append(unknown, label)
			continue
		}
		columns[idx] = target
	}
	return columns, unknown
}

// detectSalaryHeader finds the header row. Template gaji has a merged title
// row ("Gaji Karyawan") above the header, while older files put the header on
// row 1; the first row carrying any recognized heading wins.
func detectSalaryHeader(raw [][]string) (int, map[int]string, []string) {
	limit := len(raw)
	if limit > 10 {
		limit = 10
	}
	for i := 0; i < limit; i++ {
		columns, unknown := parseSalaryHeaderRow(raw[i])
		if len(columns) > 0 {
			return i, columns, unknown
		}
	}
	columns, unknown := parseSalaryHeaderRow(raw[0])
	return 0, columns, unknown
}

func normalizeHeading(s string) string {
	lower := strings.ToLower(s)
	var b strings.Builder
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func amountValue(v string) *float64 {
	s := strings.TrimSpace(v)
	if s == "" {
		return nil
	}
	if strings.Contains(s, ",") {
		s = strings.ReplaceAll(s, ".", "")
		s = strings.ReplaceAll(s, ",", ".")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &f
}

func (h *handler) analyseSalary(path string) *salaryAnalysis {
	a := &salaryAnalysis{Rows: []salaryImportRow{}, UnknownHeadings: []string{}}
	raw, err := readSpreadsheet(path)
	if err != nil {
		a.HeaderError = "Berkas tidak bisa dibaca: " + err.Error()
		return a
	}
	if len(raw) == 0 {
		a.HeaderError = "Berkas kosong — tidak ada baris header."
		return a
	}

	headerRow, columns, unknown := detectSalaryHeader(raw)
	a.UnknownHeadings = append(a.UnknownHeadings, unknown...)
	required := []string{"nip", "gaji_pokok"}
	found := map[string]bool{}
	for _, t := range columns {
		found[t] = true
	}
	missing := []string{}
	for _, r := range required {
		if !found[r] {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		a.HeaderError = "Kolom wajib tidak ditemukan: " + strings.Join(missing, ", ") + "."
		return a
	}

	type candidate struct {
		row  int
		nip  string
		data map[string]string
	}
	candidates := []candidate{}
	for i := headerRow + 1; i < len(raw); i++ {
		blank := true
		for _, cell := range raw[i] {
			if strings.TrimSpace(cell) != "" {
				blank = false
				break
			}
		}
		if blank {
			a.BlankRows++
			continue
		}
		data := map[string]string{}
		for pos, target := range columns {
			if pos < len(raw[i]) {
				data[target] = raw[i][pos]
			}
		}
		candidates = append(candidates, candidate{row: i + 1, nip: strings.TrimSpace(data["nip"]), data: data})
	}

	refs := []string{}
	seenRefSet := map[string]bool{}
	for _, c := range candidates {
		if c.nip != "" && !seenRefSet[c.nip] {
			seenRefSet[c.nip] = true
			refs = append(refs, c.nip)
		}
	}
	employees := map[string]employeeLite{}
	if len(refs) > 0 {
		var list []employeeLite
		h.db().Table("employees").Select("id, employee_code, nip, nik, name, photo, is_active, no_urut").
			Where("(nip IN ? OR employee_code IN ?) AND deleted_at IS NULL", refs, refs).Scan(&list)
		employees = salaryReferenceMap(list)
	}

	// Existing records per employee: effective_date → gaji pokok. The amounts are
	// kept (not just the dates) because change_type for the rows being imported is
	// decided by comparing against the value in force on the previous date.
	employeeIDs := []int64{}
	for _, e := range employees {
		employeeIDs = append(employeeIDs, e.ID)
	}
	existing := map[int64]map[string]float64{}
	if len(employeeIDs) > 0 {
		var recs []struct {
			EmployeeID    int64   `gorm:"column:employee_id"`
			EffectiveDate string  `gorm:"column:effective_date"`
			GajiPokok     float64 `gorm:"column:gaji_pokok"`
		}
		h.db().Table("employee_salaries").
			Select("employee_id, DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective_date, gaji_pokok").
			Where("employee_id IN ? AND deleted_at IS NULL", employeeIDs).Scan(&recs)
		for _, r := range recs {
			if existing[r.EmployeeID] == nil {
				existing[r.EmployeeID] = map[string]float64{}
			}
			existing[r.EmployeeID][r.EffectiveDate] = r.GajiPokok
		}
	}

	// Entitlement pairs.
	pairs := map[string]bool{}
	if len(employeeIDs) > 0 {
		var rows []struct {
			EmployeeID  int64 `gorm:"column:employee_id"`
			PayPeriodID int64 `gorm:"column:pay_period_id"`
		}
		h.db().Table("employee_salary_components").
			Select("employee_id, pay_period_id").
			Where("employee_id IN ?", employeeIDs).Scan(&rows)
		for _, r := range rows {
			pairs[fmt.Sprintf("%d:%d", r.EmployeeID, r.PayPeriodID)] = true
		}
	}

	// A file may carry the whole salary history: the same NIP appears once per
	// effective date. That is legal — employee_salaries is keyed by
	// (employee_id, effective_date), not by employee — so a duplicate is that
	// pair repeating, never the NIP alone.
	seenInFile := map[string]bool{}
	okRows := map[int64][]int{}
	pokok := map[int]float64{}
	for _, c := range candidates {
		row := salaryImportRow{Row: c.row, Nip: c.nip, Status: "ok", Payload: map[string]any{}}
		fail := func(msg string) {
			row.Status = "gagal"
			row.Message = &msg
			a.Rows = append(a.Rows, row)
		}

		formula := ""
		for _, col := range []string{"gaji_pokok", "tunjangan", "insentif", "premi"} {
			if strings.HasPrefix(strings.TrimSpace(c.data[col]), "=") {
				formula = col
				break
			}
		}
		if formula != "" {
			fail("Kolom " + formula + " berisi rumus (" + truncate(c.data[formula], 40) + ") — tempel sebagai angka dulu.")
			continue
		}
		if c.nip == "" {
			fail("NIP/kode karyawan kosong.")
			continue
		}
		emp, found := employees[c.nip]
		if !found {
			fail("NIP/kode " + c.nip + " tidak ditemukan di data karyawan.")
			continue
		}
		name := emp.Name
		row.Name = &name
		row.EmployeeID = emp.ID

		effective := parseDateValue(c.data["effective_date"])
		if effective == nil {
			fail("Tanggal efektif kosong atau tidak terbaca.")
			continue
		}

		values := map[string]*float64{}
		for _, col := range valueColumns {
			values[col] = amountValue(c.data[col])
		}
		if values["gaji_pokok"] == nil {
			fail("Gaji Pokok kosong — belum ada record sebelumnya untuk diwarisi. Isi dulu di berkasnya.")
			continue
		}
		row.EffectiveDate = *effective
		total := 0.0
		for _, v := range values {
			if v != nil {
				total += *v
			}
		}
		row.Total = total

		// Checked before the in-file duplicate so a re-upload of the same file
		// reads as "already there" instead of "duplicate", and so the operator
		// is not pushed to delete rows that are simply the current record.
		if _, exists := existing[emp.ID][*effective]; exists {
			msg := "Sudah ada record gaji bertanggal " + *effective + "."
			row.Status = "dilewati"
			row.Message = &msg
			a.Rows = append(a.Rows, row)
			continue
		}

		key := fmt.Sprintf("%d:%s", emp.ID, *effective)
		if seenInFile[key] {
			fail("NIP " + c.nip + " dengan tanggal efektif " + *effective + " muncul lebih dari sekali di berkas ini.")
			continue
		}
		seenInFile[key] = true

		p := h.periodForDate(*effective)
		if p != nil {
			row.Period = &p.Name
		}
		if p != nil && !pairs[fmt.Sprintf("%d:%d", emp.ID, p.ID)] {
			a.WithoutEntitlement++
			row.PunyaHak = false
		} else {
			row.PunyaHak = true
		}

		letter := strings.TrimSpace(c.data["letter_number"])
		reason := strings.TrimSpace(c.data["reason"])
		payload := map[string]any{
			"employee_id":    emp.ID,
			"effective_date": *effective,
			"change_type":    "initial",
			"letter_number":  nil,
			"reason":         nil,
		}
		if letter != "" {
			payload["letter_number"] = letter
		}
		if reason != "" {
			payload["reason"] = reason
		}
		if end := parseDateValue(c.data["end_date"]); end != nil {
			payload["end_date"] = *end
		}
		for _, col := range valueColumns {
			if values[col] != nil {
				payload[col] = *values[col]
			}
		}
		row.Payload = payload
		okRows[emp.ID] = append(okRows[emp.ID], len(a.Rows))
		pokok[len(a.Rows)] = *values["gaji_pokok"]
		a.Rows = append(a.Rows, row)
	}

	// change_type is decided per row: "initial" only when no record was in force
	// before that date, otherwise compared against the previous point in the
	// timeline built from the existing records plus the rows from this file.
	type salaryPoint struct {
		date   string
		pokok  float64
		rowIdx int
	}
	for empID, idxs := range okRows {
		points := make([]salaryPoint, 0, len(idxs)+len(existing[empID]))
		for d, v := range existing[empID] {
			points = append(points, salaryPoint{date: d, pokok: v, rowIdx: -1})
		}
		for _, i := range idxs {
			points = append(points, salaryPoint{date: a.Rows[i].EffectiveDate, pokok: pokok[i], rowIdx: i})
		}
		sort.Slice(points, func(i, j int) bool {
			if points[i].date != points[j].date {
				return points[i].date < points[j].date
			}
			return points[i].rowIdx < points[j].rowIdx
		})
		previous := -1
		for i := range points {
			pt := points[i]
			if pt.rowIdx >= 0 {
				change := "initial"
				if previous >= 0 {
					switch {
					case pt.pokok > points[previous].pokok:
						change = "increase"
					case pt.pokok < points[previous].pokok:
						change = "decrease"
					default:
						change = "adjustment"
					}
				}
				a.Rows[pt.rowIdx].Payload["change_type"] = change
			}
			previous = i
		}
	}
	return a
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func (a *salaryAnalysis) summary() httpx.H {
	siap, dilewati, gagal := 0, 0, 0
	for _, r := range a.Rows {
		switch r.Status {
		case "ok":
			siap++
		case "dilewati":
			dilewati++
		case "gagal":
			gagal++
		}
	}
	return httpx.H{
		"siap": siap, "dilewati": dilewati, "gagal": gagal,
		"total": len(a.Rows), "belum_jadi_hak": a.WithoutEntitlement,
	}
}

// salaryReferenceMap resolves import references NIP-first, then employee_code.
// It builds both indexes first so a NIP that happens to equal another
// employee's code cannot win by scan order.
func salaryReferenceMap(list []employeeLite) map[string]employeeLite {
	byNip := map[string]employeeLite{}
	byCode := map[string]employeeLite{}
	for _, e := range list {
		if e.Nip.Valid && e.Nip.String != "" {
			byNip[e.Nip.String] = e
		}
		byCode[e.EmployeeCode] = e
	}
	out := map[string]employeeLite{}
	for key, e := range byNip {
		out[key] = e
	}
	for key, e := range byCode {
		if _, exists := out[key]; !exists {
			out[key] = e
		}
	}
	return out
}

func (h *handler) salaryImportPreview(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	ext := "xlsx"
	if r.MultipartForm != nil {
		ext = "xlsx"
	}
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca.")
		return
	}
	headerFile, header, err := r.FormFile("file")
	if err != nil {
		validationErr(w, "file", "The file field is required.")
		return
	}
	ext = strings.TrimPrefix(strings.ToLower(filepath.Ext(header.Filename)), ".")
	if ext == "" {
		ext = "xlsx"
	}
	if !isSpreadsheet("x." + ext) {
		_ = headerFile.Close()
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas harus spreadsheet Excel (.xlsx, .xls, .csv).")
		return
	}
	if header.Size > 10*1024*1024 {
		_ = headerFile.Close()
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas terlalu besar (maksimal 10 MB).")
		return
	}
	dir := filepath.Join(os.TempDir(), "hris-salary-imports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyiapkan berkas sementara.")
		return
	}
	path := filepath.Join(dir, fmt.Sprintf("user-%d.%s", user.ID, ext))
	_ = os.Remove(path)
	data, err := io.ReadAll(io.LimitReader(headerFile, 10*1024*1024+1))
	_ = headerFile.Close()
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca.")
		return
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas sementara.")
		return
	}

	analysis := h.analyseSalary(path)
	if analysis.HeaderError != "" {
		_ = os.Remove(path)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}

	token := randomToken()
	salaryTokens.Lock()
	salaryTokens.m[token] = importTokenRecord{
		UserID: user.ID, Path: path, Name: header.Filename,
		SHA1: fileSHA1(path), Expires: time.Now().Add(60 * time.Minute),
	}
	salaryTokens.Unlock()

	httpx.Data(w, httpx.H{
		"token": token,
		"file": httpx.H{
			"name":       header.Filename,
			"size":       header.Size,
			"blank_rows": analysis.BlankRows,
		},
		"summary":          analysis.summary(),
		"unknown_headings": analysis.UnknownHeadings,
		"rows":             analysis.Rows,
	})
}

func (h *handler) salaryImportStore(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.Token) == 0 {
		validationErr(w, "token", "The token field is required.")
		return
	}
	salaryTokens.Lock()
	record, ok := salaryTokens.m[body.Token]
	salaryTokens.Unlock()
	if !ok || record.UserID != user.ID || time.Now().After(record.Expires) {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	if _, err := os.Stat(record.Path); err != nil || fileSHA1(record.Path) != record.SHA1 {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}

	analysis := h.analyseSalary(record.Path)
	if analysis.HeaderError != "" {
		_ = os.Remove(record.Path)
		salaryTokens.Lock()
		delete(salaryTokens.m, body.Token)
		salaryTokens.Unlock()
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}

	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	saved, failed := h.saveSalaryImportRows(analysis, actorID)

	_ = os.Remove(record.Path)
	salaryTokens.Lock()
	delete(salaryTokens.m, body.Token)
	salaryTokens.Unlock()

	message := fmt.Sprintf("%d record gaji berhasil diimpor.", saved)
	if len(failed) > 0 {
		message += fmt.Sprintf(" %d baris gagal disimpan.", len(failed))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data": httpx.H{
			"saved": saved, "failed": failed, "summary": analysis.summary(),
		},
	})
}

// saveSalaryImportRows writes the analyser's writable rows. Rows of one employee
// are inserted oldest-first because createSalaryRecord inherits blank amounts
// from the record in force just before the new date — newest-first would make
// each row inherit from the wrong (later) record.
func (h *handler) saveSalaryImportRows(analysis *salaryAnalysis, actorID any) (int, []httpx.H) {
	rows := make([]salaryImportRow, 0, len(analysis.Rows))
	for _, row := range analysis.Rows {
		if row.Status == "ok" {
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].EmployeeID != rows[j].EmployeeID {
			return rows[i].EmployeeID < rows[j].EmployeeID
		}
		return rows[i].EffectiveDate < rows[j].EffectiveDate
	})

	saved := 0
	failed := []httpx.H{}
	for _, row := range rows {
		if _, _, err := h.createSalaryRecord(row.EmployeeID, row.Payload, actorID); err != nil {
			failed = append(failed, httpx.H{"row": row.Row, "nip": row.Nip, "message": err.Error()})
		} else {
			saved++
		}
	}
	return saved, failed
}
