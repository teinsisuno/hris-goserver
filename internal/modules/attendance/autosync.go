package attendance

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"hris/internal/httpx"
)

// autoSyncMaxWeekDays is the widest range the roster grid requests: one
// Monday-to-Sunday week.
const autoSyncMaxWeekDays = 7

type autoSyncScope struct {
	periodID   int64
	workBaseID int64
	startDate  string
	endDate    string
	groupCodes []string
}

// parseAutoSyncScope parses the shared auto-sync query parameters. For
// stats, start_date/end_date are optional and default to the period bounds;
// for the grid (requireRange) both are required.
func (h *handler) parseAutoSyncScope(w http.ResponseWriter, r *http.Request, requireRange bool) (*autoSyncScope, bool) {
	q := r.URL.Query()
	errs := map[string][]string{}

	periodRaw := strings.TrimSpace(q.Get("period_id"))
	periodID, _ := strconv.ParseInt(periodRaw, 10, 64)
	if periodRaw == "" {
		errs["period_id"] = []string{"The period id field is required."}
	} else if periodID <= 0 {
		errs["period_id"] = []string{"The selected period id is invalid."}
	}

	wbRaw := strings.TrimSpace(q.Get("work_base_id"))
	workBaseID, _ := strconv.ParseInt(wbRaw, 10, 64)
	if wbRaw == "" {
		errs["work_base_id"] = []string{"The work base id field is required."}
	} else if workBaseID <= 0 {
		errs["work_base_id"] = []string{"Work base tidak ditemukan atau tidak aktif."}
	}

	startDate := strings.TrimSpace(q.Get("start_date"))
	endDate := strings.TrimSpace(q.Get("end_date"))
	rangeProvided := startDate != "" || endDate != ""
	if requireRange || rangeProvided {
		if startDate == "" {
			errs["start_date"] = []string{"The start date field is required."}
		} else if _, ok := parseDate(startDate); !ok {
			errs["start_date"] = []string{"The start date field must be a valid date."}
		}
		if endDate == "" {
			errs["end_date"] = []string{"The end date field is required."}
		} else if _, ok := parseDate(endDate); !ok {
			errs["end_date"] = []string{"The end date field must be a valid date."}
		}
		if startDate != "" && endDate != "" && endDate < startDate {
			errs["end_date"] = []string{"The end date field must be a date after or equal to start date."}
		}
	}
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return nil, false
	}

	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return nil, false
	}
	if !h.workBaseActive(workBaseID) {
		httpx.Validation(w, map[string][]string{
			"work_base_id": {"Work base tidak ditemukan atau tidak aktif."},
		})
		return nil, false
	}

	if startDate == "" && endDate == "" {
		startDate, endDate = pb.Start, pb.End
	}
	if startDate < pb.Start || endDate > pb.End {
		httpx.Err(w, http.StatusUnprocessableEntity,
			sprintf("Rentang tanggal harus di dalam periode %s.", h.periodName(periodID)))
		return nil, false
	}

	codes := []string{}
	seen := map[string]bool{}
	for _, raw := range q["group_codes[]"] {
		code := strings.TrimSpace(raw)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		codes = append(codes, code)
	}

	return &autoSyncScope{
		periodID:   periodID,
		workBaseID: workBaseID,
		startDate:  startDate,
		endDate:    endDate,
		groupCodes: codes,
	}, true
}

// autoSyncEmployeeIDs is the member scope: period membership ∩ work base,
// narrowed by group codes when the active display tab filters the page.
func (h *handler) autoSyncEmployeeIDs(scope *autoSyncScope) []int64 {
	ids := h.employeeIDsInPeriodMembership(scope.periodID, scope.workBaseID)
	if len(scope.groupCodes) > 0 {
		ids = intersectIDs(ids, h.employeeIDsInGroupCodes(scope.groupCodes))
	}
	return ids
}

// ─── GET /attendance/auto-sync/data ──────────────────────────────────

func (h *handler) autoSyncData(w http.ResponseWriter, r *http.Request) {
	scope, ok := h.parseAutoSyncScope(w, r, true)
	if !ok {
		return
	}
	startT, _ := parseDate(scope.startDate)
	endT, _ := parseDate(scope.endDate)
	if endT.After(startT.AddDate(0, 0, autoSyncMaxWeekDays-1)) {
		httpx.Err(w, http.StatusUnprocessableEntity, "Rentang data maksimal 7 hari.")
		return
	}

	ids := h.autoSyncEmployeeIDs(scope)
	employees := []map[string]any{}
	rows := []map[string]any{}

	if len(ids) > 0 {
		var empRows []employeeRow
		h.deps.DB.Raw(`SELECT id, name, nip, employee_code, no_urut FROM employees
			WHERE deleted_at IS NULL AND id IN ? ORDER BY name, id`, ids).Scan(&empRows)

		histories := h.workHistoriesFor(ids, scope.startDate, scope.endDate)

		groupMap := map[int64][]string{}
		var groupRows []struct {
			EmployeeID int64  `gorm:"column:employee_id"`
			Code       string `gorm:"column:code"`
		}
		h.deps.DB.Raw(`SELECT gm.employee_id, g.code FROM employee_group_members gm
			JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
			WHERE gm.deleted_at IS NULL AND g.deleted_at IS NULL AND gm.employee_id IN ?
			ORDER BY g.code`, ids).Scan(&groupRows)
		seenGroup := map[string]bool{}
		for _, gr := range groupRows {
			if gr.Code == "" {
				continue
			}
			key := strconv.FormatInt(gr.EmployeeID, 10) + "|" + gr.Code
			if seenGroup[key] {
				continue
			}
			seenGroup[key] = true
			groupMap[gr.EmployeeID] = append(groupMap[gr.EmployeeID], gr.Code)
		}

		for _, e := range empRows {
			bagian := ""
			if wh, ok := histories[e.ID]; ok && wh.DepartmentName.Valid {
				bagian = wh.DepartmentName.String
			}
			codes := groupMap[e.ID]
			if codes == nil {
				codes = []string{}
			}
			employees = append(employees, map[string]any{
				"id":          e.ID,
				"name":        e.Name,
				"nip":         e.nipOrCode(),
				"bagian":      bagian,
				"group_codes": codes,
			})
		}

		var prepareRows []prepareRow
		h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
			WHERE deleted_at IS NULL AND employee_id IN ? AND date >= ? AND date <= ?
			ORDER BY date, employee_id`, ids, scope.startDate, scope.endDate).Scan(&prepareRows)
		for _, p := range prepareRows {
			rows = append(rows, h.serializePrepare(p, nil))
		}
	}

	leaveTypes := []map[string]any{}
	var leaveRows []struct {
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	h.deps.DB.Raw(`SELECT LOWER(code) AS code, name FROM leave_types
		WHERE is_active = 1 AND deleted_at IS NULL ORDER BY name`).Scan(&leaveRows)
	for _, lt := range leaveRows {
		leaveTypes = append(leaveTypes, map[string]any{"code": lt.Code, "name": lt.Name})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"employees":   employees,
		"rows":        rows,
		"leave_types": leaveTypes,
	})
}

// ─── GET /attendance/auto-sync/stats ─────────────────────────────────

func (h *handler) autoSyncStats(w http.ResponseWriter, r *http.Request) {
	scope, ok := h.parseAutoSyncScope(w, r, false)
	if !ok {
		return
	}
	stats := map[string]int{
		"total": 0, "hadir": 0, "absen": 0, "cuti": 0, "izin": 0, "sakit": 0,
		"perhatian": 0, "terkunci": 0, "perhatian_terkunci": 0,
	}

	ids := h.autoSyncEmployeeIDs(scope)
	if len(ids) > 0 {
		var leaveCodes []string
		h.deps.DB.Raw(`SELECT LOWER(code) FROM leave_types
			WHERE is_active = 1 AND deleted_at IS NULL`).Scan(&leaveCodes)
		izinSet := map[string]bool{"izin": true, "itm": true, "imt": true, "ipa": true, "izn": true}
		sakitSet := map[string]bool{"sakit": true, "skt": true}
		cutiSet := map[string]bool{"cuti": true}
		for _, c := range leaveCodes {
			c = strings.ToLower(strings.TrimSpace(c))
			if c == "" || izinSet[c] || sakitSet[c] {
				continue
			}
			cutiSet[c] = true
		}

		var rows []struct {
			Status       string `gorm:"column:status"`
			ReviewStatus string `gorm:"column:review_status"`
			IsLocked     bool   `gorm:"column:is_locked"`
		}
		h.deps.DB.Raw(`SELECT status, review_status, is_locked FROM att_prepares
			WHERE deleted_at IS NULL AND date >= ? AND date <= ? AND employee_id IN ?`,
			scope.startDate, scope.endDate, ids).Scan(&rows)
		for _, row := range rows {
			stats["total"]++
			st := strings.ToLower(strings.TrimSpace(row.Status))
			switch {
			case st == "hadir" || st == "lembur":
				stats["hadir"]++
			case st == "absent":
				stats["absen"]++
			case izinSet[st]:
				stats["izin"]++
			case sakitSet[st]:
				stats["sakit"]++
			case cutiSet[st]:
				stats["cuti"]++
			}
			if row.ReviewStatus == "perhatian" {
				stats["perhatian"]++
			}
			if row.IsLocked {
				stats["terkunci"]++
			}
			if row.ReviewStatus == "perhatian" || row.IsLocked {
				stats["perhatian_terkunci"]++
			}
		}
	}

	httpx.JSON(w, http.StatusOK, stats)
}

// ─── GET /attendance/auto-sync/employees ─────────────────────────────

func (h *handler) autoSyncEmployees(w http.ResponseWriter, r *http.Request) {
	h.manualSyncEmployees(w, r)
}

// ─── Shared POST scope parsing ───────────────────────────────────────

type autoSyncBodyScope struct {
	periodID    int64
	workBaseID  int64
	periodStart string
	periodEnd   string
	startDate   string
	endDate     string
	employeeIDs []int64
	groupCodes  []string
	scope       []int64
}

func (h *handler) autoSyncScopeFromBody(w http.ResponseWriter, body map[string]any, requireSelection bool) (*autoSyncBodyScope, bool) {
	errs := map[string][]string{}
	periodID := int64(toInt(body["period_id"]))
	wbID := int64(toInt(body["work_base_id"]))
	if periodID == 0 {
		errs["period_id"] = []string{"The period id field is required."}
	}
	if wbID == 0 {
		errs["work_base_id"] = []string{"The work base id field is required."}
	}
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return nil, false
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return nil, false
	}
	if !h.workBaseActive(wbID) {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return nil, false
	}

	startDate := strings.TrimSpace(toString(body["start_date"]))
	endDate := strings.TrimSpace(toString(body["end_date"]))
	if startDate == "" && endDate == "" {
		startDate, endDate = pb.Start, pb.End
	} else {
		if startDate == "" {
			errs["start_date"] = []string{"The start date field is required."}
		} else if _, ok := parseDate(startDate); !ok {
			errs["start_date"] = []string{"The start date field must be a valid date."}
		}
		if endDate == "" {
			errs["end_date"] = []string{"The end date field is required."}
		} else if _, ok := parseDate(endDate); !ok {
			errs["end_date"] = []string{"The end date field must be a valid date."}
		}
		if startDate != "" && endDate != "" && endDate < startDate {
			errs["end_date"] = []string{"The end date field must be a date after or equal to start date."}
		}
		if len(errs) > 0 {
			httpx.Validation(w, errs)
			return nil, false
		}
	}
	if startDate < pb.Start || endDate > pb.End {
		httpx.Err(w, http.StatusUnprocessableEntity,
			sprintf("Rentang tanggal harus di dalam periode %s.", h.periodName(periodID)))
		return nil, false
	}

	employeeIDs := toIntSlice(body["employee_ids"])
	groupCodes := []string{}
	seen := map[string]bool{}
	for _, raw := range toStringSlice(body["group_codes"]) {
		code := strings.TrimSpace(raw)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		groupCodes = append(groupCodes, code)
	}
	if requireSelection && len(employeeIDs) == 0 && len(groupCodes) == 0 {
		httpx.Validation(w, map[string][]string{
			"employee_ids": {"Pilih karyawan atau group terlebih dahulu."},
		})
		return nil, false
	}
	if len(employeeIDs) > 0 {
		if msg := h.manualSyncMissingMembers(periodID, employeeIDs, wbID); msg != "" {
			httpx.Err(w, http.StatusUnprocessableEntity, msg)
			return nil, false
		}
	}
	if h.rejectPayrollLocked(w, periodID, wbID, employeeIDs) {
		return nil, false
	}

	scope := h.employeeIDsInPeriodMembership(periodID, wbID)
	if len(employeeIDs) > 0 {
		scope = intersectIDs(scope, employeeIDs)
	}
	if len(groupCodes) > 0 {
		scope = intersectIDs(scope, h.employeeIDsInGroupCodes(groupCodes))
	}
	if len(scope) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Tidak ada karyawan anggota periode yang cocok dengan pilihan.")
		return nil, false
	}

	return &autoSyncBodyScope{
		periodID: periodID, workBaseID: wbID,
		periodStart: pb.Start, periodEnd: pb.End,
		startDate: startDate, endDate: endDate,
		employeeIDs: employeeIDs, groupCodes: groupCodes, scope: scope,
	}, true
}

// ─── POST /attendance/auto-sync/fetch ────────────────────────────────

func (h *handler) autoSyncFetch(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	if len(toIntSlice(body["employee_ids"])) == 0 {
		httpx.Validation(w, map[string][]string{"employee_ids": {"The employee ids field is required."}})
		return
	}
	scope, ok := h.autoSyncScopeFromBody(w, body, false)
	if !ok {
		return
	}
	overwrite := toBool(body["overwrite"])
	stats := h.autoSyncFetchRows(scope.periodStart, scope.periodEnd, scope.startDate, scope.endDate, scope.employeeIDs, overwrite)

	msg := sprintf("%d baru, %d diperbarui, %d tetap, %d dilewati terkunci.",
		stats["inserted"], stats["updated"], stats["unchanged"], stats["skipped_locked"])
	if stats["failed"] > 0 {
		msg += sprintf(" %d gagal.", stats["failed"])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": stats["failed"] == 0,
		"message": msg,
		"stats":   stats,
	})
}

// ─── POST /attendance/auto-sync/lengkapi ─────────────────────────────

func (h *handler) autoSyncLengkapi(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	scope, ok := h.autoSyncScopeFromBody(w, body, true)
	if !ok {
		return
	}
	fillAbsen := toBool(body["fill_absen"]) || toBool(body["lengkapi_absen"])

	stats := h.autoSyncLengkapiRows(scope.startDate, scope.endDate, scope.scope, fillAbsen)
	msg := sprintf("%d baris diproses, %d dilengkapi, %d diisi, %d dilewati.",
		stats["processed"], stats["lengkap"], stats["diisi"], stats["dilewati"])
	if stats["gagal"] > 0 {
		msg += sprintf(" %d gagal.", stats["gagal"])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": stats["gagal"] == 0,
		"message": msg,
		"stats":   stats,
	})
}

// ─── POST /attendance/auto-sync/worktime ─────────────────────────────

func (h *handler) autoSyncWorktime(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	scope, ok := h.autoSyncScopeFromBody(w, body, true)
	if !ok {
		return
	}

	stats := h.autoSyncWorktimeRows(scope.startDate, scope.endDate, scope.scope)
	msg := sprintf("%d baris diproses, %d diperbarui, %d dilewati terkunci.",
		stats["processed"], stats["updated"], stats["skipped_locked"])
	if stats["failed"] > 0 {
		msg += sprintf(" %d gagal.", stats["failed"])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": stats["failed"] == 0,
		"message": msg,
		"stats":   stats,
	})
}

// ─── POST /attendance/auto-sync/preview ──────────────────────────────

func (h *handler) autoSyncPreview(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"employee_id": {"The employee id field is required."}})
		return
	}
	empID := int64(toInt(body["employee_id"]))
	date := strings.TrimSpace(toString(body["date"]))
	errs := map[string][]string{}
	if empID <= 0 {
		errs["employee_id"] = []string{"The employee id field is required."}
	} else if !h.employeeExists(empID) {
		errs["employee_id"] = []string{"Karyawan tidak ditemukan."}
	}
	if date == "" {
		errs["date"] = []string{"The date field is required."}
	} else if _, ok := parseDate(date); !ok {
		errs["date"] = []string{"The date field must be a valid date."}
	}
	checkIn, okIn := autoSyncParseTime(date, body["check_in"])
	if !okIn {
		errs["check_in"] = []string{"Format jam tidak valid."}
	}
	checkOut, okOut := autoSyncParseTime(date, body["check_out"])
	if !okOut {
		errs["check_out"] = []string{"Format jam tidak valid."}
	}
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}

	existing, _ := h.prepareByEmployeeDate(empID, date)
	hariKerja := 1.0
	fallback := sql.NullString{}
	if existing != nil {
		fallback = existing.ScheduleIn
		if allowedHariKerja(existing.HariKerja) {
			hariKerja = existing.HariKerja
		}
	}
	if raw, exists := body["hari_kerja"]; exists && raw != nil && strings.TrimSpace(toString(raw)) != "" {
		hariKerja = toFloat(raw)
	}
	if !allowedHariKerja(hariKerja) {
		errs["hari_kerja"] = []string{"The hari kerja must be one of 1, 0.75, 0.5."}
	}
	ot, okOT := autoSyncOptionalMinutes(body, "overtime")
	if !okOT {
		errs["overtime"] = []string{"Nilai lembur harus antara 0 dan 1440 menit."}
	}
	lm, okLM := autoSyncOptionalMinutes(body, "lm")
	if !okLM {
		errs["lm"] = []string{"Nilai LM harus antara 0 dan 1440 menit."}
	}
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}

	res := h.autoSyncCompute(autoSyncCalcInput{
		EmployeeID: empID, Date: date,
		CheckIn: checkIn, CheckOut: checkOut, HariKerja: hariKerja,
		OvertimeOverride: ot, LMOverride: lm,
		ScheduleFallback: fallback,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{
		"check_in":       autoSyncHM(res.CheckIn),
		"check_out":      autoSyncHM(res.CheckOut),
		"hari_kerja":     res.HariKerja,
		"status":         res.Status,
		"review_status":  res.ReviewStatus,
		"late_minutes":   res.LateMinutes,
		"lm":             res.LM,
		"lm_count":       res.LMCount,
		"overtime":       res.Overtime,
		"overtime_count": res.OvertimeCount,
		"is_lm_day":      res.IsLMDay,
	})
}

// ─── POST /attendance/auto-sync/save ─────────────────────────────────

func (h *handler) autoSyncSave(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"id": {"The id field is required."}})
		return
	}
	id := int64(toInt(body["id"]))
	errs := map[string][]string{}
	var existing *prepareRow
	var empID int64
	var date string

	if id > 0 {
		row, err := h.loadPrepare(id)
		if err != nil || row == nil {
			httpx.Validation(w, map[string][]string{"id": {"Record kehadiran tidak ditemukan."}})
			return
		}
		if row.IsLocked {
			httpx.Validation(w, map[string][]string{"id": {"Record kehadiran terkunci."}})
			return
		}
		existing = row
		empID = row.EmployeeID
		date = row.Date
	} else {
		empID = int64(toInt(body["employee_id"]))
		date = strings.TrimSpace(toString(body["date"]))
		if empID <= 0 {
			errs["employee_id"] = []string{"The employee id field is required."}
		} else if !h.employeeExists(empID) {
			errs["employee_id"] = []string{"Karyawan tidak ditemukan."}
		}
		if date == "" {
			errs["date"] = []string{"The date field is required."}
		} else if _, ok := parseDate(date); !ok {
			errs["date"] = []string{"The date field must be a valid date."}
		}
		if len(errs) > 0 {
			httpx.Validation(w, errs)
			return
		}
		row, err := h.prepareByEmployeeDate(empID, date)
		if err == nil {
			existing = row
			if row.IsLocked {
				httpx.Validation(w, map[string][]string{"id": {"Record kehadiran terkunci."}})
				return
			}
		}
	}

	periodID, _, ok := h.periodForDate(date)
	if !ok {
		httpx.Validation(w, map[string][]string{"date": {"Tanggal tidak berada dalam periode gaji."}})
		return
	}
	if !h.employeeInPeriodWorkBase(empID, periodID, 0) {
		httpx.Validation(w, map[string][]string{"employee_id": {"Karyawan bukan anggota periode pada tanggal tersebut."}})
		return
	}
	if h.rejectPayrollLocked(w, periodID, 0, []int64{empID}) {
		return
	}

	checkIn, okIn := autoSyncParseTime(date, body["check_in"])
	if !okIn {
		errs["check_in"] = []string{"Format jam tidak valid."}
	}
	checkOut, okOut := autoSyncParseTime(date, body["check_out"])
	if !okOut {
		errs["check_out"] = []string{"Format jam tidak valid."}
	}
	hariKerja := 1.0
	fallback := sql.NullString{}
	if existing != nil {
		fallback = existing.ScheduleIn
		if allowedHariKerja(existing.HariKerja) {
			hariKerja = existing.HariKerja
		}
	}
	if raw, exists := body["hari_kerja"]; exists && raw != nil && strings.TrimSpace(toString(raw)) != "" {
		hariKerja = toFloat(raw)
	}
	if !allowedHariKerja(hariKerja) {
		errs["hari_kerja"] = []string{"The hari kerja must be one of 1, 0.75, 0.5."}
	}
	ot, okOT := autoSyncOptionalMinutes(body, "overtime")
	if !okOT {
		errs["overtime"] = []string{"Nilai lembur harus antara 0 dan 1440 menit."}
	}
	lm, okLM := autoSyncOptionalMinutes(body, "lm")
	if !okLM {
		errs["lm"] = []string{"Nilai LM harus antara 0 dan 1440 menit."}
	}
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}

	res := h.autoSyncCompute(autoSyncCalcInput{
		EmployeeID: empID, Date: date,
		CheckIn: checkIn, CheckOut: checkOut, HariKerja: hariKerja,
		OvertimeOverride: ot, LMOverride: lm,
		ScheduleFallback: fallback,
	})
	sets := map[string]any{
		"check_in":       nullableTimeValue(res.CheckIn),
		"check_out":      nullableTimeValue(res.CheckOut),
		"status":         res.Status,
		"review_status":  res.ReviewStatus,
		"late_minutes":   res.LateMinutes,
		"hari_kerja":     res.HariKerja,
		"lm":             res.LM,
		"lm_count":       res.LMCount,
		"overtime":       res.Overtime,
		"overtime_count": res.OvertimeCount,
	}
	if existing != nil {
		if err := updatePreparedRow(h.deps.DB, existing.ID, sets); err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan absensi.")
			return
		}
	} else {
		sets["schedule_in"] = nullableTimePtr(res.ScheduleIn)
		sets["schedule_out"] = nullableTimePtr(res.ScheduleOut)
		h.insertPreparedRow(empID, date, sets)
	}

	fresh, err := h.prepareByEmployeeDate(empID, date)
	if err != nil || fresh == nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat absensi tersimpan.")
		return
	}
	var emp map[string]any
	if e, ok := h.employeesByIDs([]int64{empID})[empID]; ok {
		emp = employeeJSON(e)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": "Absensi disimpan.",
		"data":    h.serializePrepare(*fresh, emp),
	})
}

// ─── POST /attendance/auto-sync/lock ─────────────────────────────────

func (h *handler) autoSyncLock(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	errs := map[string][]string{}
	periodID := int64(toInt(body["period_id"]))
	wbID := int64(toInt(body["work_base_id"]))
	if periodID == 0 {
		errs["period_id"] = []string{"The period id field is required."}
	}
	if wbID == 0 {
		errs["work_base_id"] = []string{"The work base id field is required."}
	}
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	if !h.workBaseActive(wbID) {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}
	scope := h.employeeIDsInPeriodMembership(periodID, wbID)
	groupCodes := []string{}
	for _, raw := range toStringSlice(body["group_codes"]) {
		if code := strings.TrimSpace(raw); code != "" {
			groupCodes = append(groupCodes, code)
		}
	}
	if len(groupCodes) > 0 {
		scope = intersectIDs(scope, h.employeeIDsInGroupCodes(groupCodes))
	}

	var updated int64
	if len(scope) > 0 {
		uid := currentUserID(r)
		res := h.deps.DB.Exec(`UPDATE att_prepares
			SET is_locked = 1, locked_at = NOW(), locked_by = ?, updated_at = NOW()
			WHERE deleted_at IS NULL AND is_locked = 0 AND employee_id IN ?
			  AND date >= ? AND date <= ?`, nullableID(uid), scope, pb.Start, pb.End)
		updated = res.RowsAffected
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": sprintf("%d record dikunci.", updated),
		"data":    httpx.H{"updated": updated},
	})
}
