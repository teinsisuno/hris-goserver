package leave

import (
	"fmt"
	"net/http"
	"strings"

	"hris/internal/httpx"
)

func paginatorMap(data any, total int64, perPage, page int) map[string]any {
	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	from := nilIfZero((page-1)*perPage + 1)
	if total == 0 {
		from = nil
	}
	to := nilIfZero((page-1)*perPage + lenLen(data))
	if total == 0 || int64((page-1)*perPage+lenLen(data)) > total {
		to = nil
	}
	return map[string]any{
		"current_page": page,
		"data":         data,
		"from":         from,
		"last_page":    lastPage,
		"per_page":     perPage,
		"to":           to,
		"total":        total,
	}
}

func lenLen(data any) int {
	switch d := data.(type) {
	case []map[string]any:
		return len(d)
	case []LeaveRequest:
		return len(d)
	case []LeaveChangeRequest:
		return len(d)
	}
	return 0
}

func nilIfZero(v int) any {
	if v <= 0 {
		return nil
	}
	return v
}

// ── Daftar pengajuan ─────────────────────────────────────────────────────

func (h *handler) indexRequests(w http.ResponseWriter, r *http.Request) {
	workBaseID, hasWB, validWB := queryID(r, "work_base_id")
	if !validWB {
		fieldError(w, "work_base_id", "Work base tidak valid.")
		return
	}
	if hasWB && !recordExists(h.db(), "work_bases", *workBaseID) {
		fieldError(w, "work_base_id", "Work base tidak ditemukan.")
		return
	}
	periodID, hasPeriod, valid := queryID(r, "leave_period_id")
	if !valid {
		fieldError(w, "leave_period_id", "Periode cuti tidak valid.")
		return
	}
	if hasPeriod && !recordExists(h.db(), "leave_periods", *periodID) {
		fieldError(w, "leave_period_id", "Periode cuti tidak ditemukan.")
		return
	}

	var period *LeavePeriod
	if hasPeriod {
		period = h.periods().Find(*periodID)
	} else {
		period = h.periods().Active()
	}

	placementOn := today()
	conds := []string{"lr.deleted_at IS NULL"}
	args := []any{}
	if period != nil {
		placementOn = period.EndDate.Str()
		conds = append(conds, "(lr.start_date BETWEEN ? AND ? OR lr.end_date BETWEEN ? AND ? OR (lr.start_date <= ? AND lr.end_date >= ?))")
		args = append(args, period.StartDate.Str(), period.EndDate.Str(), period.StartDate.Str(), period.EndDate.Str(), period.StartDate.Str(), period.EndDate.Str())
	}
	if workBaseID != nil && period != nil {
		conds = append(conds, `EXISTS (SELECT 1 FROM employee_work_histories wh WHERE wh.employee_id = lr.employee_id
			AND wh.deleted_at IS NULL AND wh.work_base_id = ? AND wh.start_date <= ? AND (wh.end_date IS NULL OR wh.end_date >= ?))`)
		args = append(args, *workBaseID, period.EndDate.Str(), period.StartDate.Str())
	}
	if !h.isHrViewer(r) {
		viewer := h.viewerEmployeeID(r)
		if viewer == nil {
			conds = append(conds, "1 = 0")
		} else {
			conds = append(conds, "lr.employee_id = ?")
			args = append(args, *viewer)
		}
	}
	baseWhere := strings.Join(conds, " AND ")

	count := func(extra string, extraArgs ...any) int64 {
		var total int64
		q := append(append([]any{}, args...), extraArgs...)
		h.db().Raw("SELECT COUNT(*) FROM leave_requests lr WHERE "+baseWhere+extra, q...).Scan(&total)
		return total
	}

	stats := map[string]any{
		"total":     count(""),
		"pending":   count(" AND lr.status = ?", "pending"),
		"approved":  count(" AND lr.status = ?", "approved"),
		"rejected":  count(" AND lr.status = ?", "rejected"),
		"cancelled": count(" AND lr.status = ?", "cancelled"),
	}

	where := baseWhere
	listArgs := append([]any{}, args...)
	if status := httpx.Query(r, "status"); status != "" {
		where += " AND lr.status = ?"
		listArgs = append(listArgs, status)
	}
	if tid, ok, valid := queryID(r, "leave_type_id"); !valid {
		fieldError(w, "leave_type_id", "Jenis cuti tidak valid.")
		return
	} else if ok {
		where += " AND lr.leave_type_id = ?"
		listArgs = append(listArgs, *tid)
	}
	if search := strings.TrimSpace(httpx.Query(r, "search")); search != "" {
		where += " AND EXISTS (SELECT 1 FROM employees e WHERE e.id = lr.employee_id AND (e.name LIKE ? OR e.nip LIKE ?))"
		listArgs = append(listArgs, "%"+search+"%", "%"+search+"%")
	}

	page := httpx.QueryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	perPage := 15
	total := countFor(h, "SELECT COUNT(*) FROM leave_requests lr WHERE "+where, listArgs)
	offset := (page - 1) * perPage

	var rows []LeaveRequest
	q := append([]any{}, listArgs...)
	q = append(q, perPage, offset)
	h.db().Raw("SELECT lr.* FROM leave_requests lr WHERE "+where+" ORDER BY lr.start_date DESC, lr.id DESC LIMIT ? OFFSET ?", q...).Scan(&rows)
	if rows == nil {
		rows = []LeaveRequest{}
	}
	h.hydrateList(rows, placementOn)

	payload := make([]any, 0, len(rows))
	for i := range rows {
		payload = append(payload, rows[i])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"paginated": paginatorMap(payload, total, perPage, page),
		"stats":     stats,
	})
}

func countFor(h *handler, sql string, args []any) int64 {
	var total int64
	h.db().Raw(sql, args...).Scan(&total)
	return total
}

func (h *handler) hydrateList(rows []LeaveRequest, on string) {
	if len(rows) == 0 {
		return
	}
	typeIDs := map[int64]bool{}
	periodIDs := map[int64]bool{}
	empIDs := map[int64]bool{}
	reqIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		typeIDs[row.LeaveTypeID] = true
		if row.LeavePeriodID != nil {
			periodIDs[*row.LeavePeriodID] = true
		}
		empIDs[row.EmployeeID] = true
		reqIDs = append(reqIDs, row.ID)
	}

	types := map[int64]LeaveType{}
	var typeRows []LeaveType
	h.db().Table("leave_types").Where("id IN ? AND deleted_at IS NULL", keysInt64(typeIDs)).Scan(&typeRows)
	for _, t := range typeRows {
		types[t.ID] = t
	}
	periods := map[int64]LeavePeriod{}
	var periodRows []LeavePeriod
	h.db().Table("leave_periods").Where("id IN ? AND deleted_at IS NULL", keysInt64(periodIDs)).Scan(&periodRows)
	for _, p := range periodRows {
		periods[p.ID] = p
	}
	employees := map[int64]Employee{}
	var empRows []Employee
	h.db().Table("employees").Where("id IN ? AND deleted_at IS NULL", keysInt64(empIDs)).Scan(&empRows)
	applyPlacement(empRows, placementsFor(h.db(), keysInt64(empIDs), on))
	for _, e := range empRows {
		employees[e.ID] = e
	}
	docs := map[int64][]LeaveDocument{}
	var docRows []LeaveDocument
	h.db().Table("leave_documents").Where("leave_request_id IN ? AND deleted_at IS NULL", reqIDs).Order("id").Scan(&docRows)
	for _, d := range docRows {
		docs[d.LeaveRequestID] = append(docs[d.LeaveRequestID], d)
	}

	for i := range rows {
		if t, ok := types[rows[i].LeaveTypeID]; ok {
			tt := t
			rows[i].LeaveType = &tt
		}
		if rows[i].LeavePeriodID != nil {
			if p, ok := periods[*rows[i].LeavePeriodID]; ok {
				pp := p
				rows[i].LeavePeriod = &pp
			}
		}
		if e, ok := employees[rows[i].EmployeeID]; ok {
			ee := e
			rows[i].Employee = &ee
		}
		list := docs[rows[i].ID]
		if list == nil {
			list = []LeaveDocument{}
		}
		rows[i].Documents = list
	}
}

func keysInt64(set map[int64]bool) []int64 {
	out := make([]int64, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}

// ── Detail / tulis ───────────────────────────────────────────────────────

func (h *handler) showRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	req := h.service().findRequest(id)
	if req == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if !h.isHrViewer(r) {
		viewer := h.viewerEmployeeID(r)
		if viewer == nil || *viewer != req.EmployeeID {
			httpx.Err(w, http.StatusForbidden, "Anda hanya dapat melihat pengajuan cuti Anda sendiri.")
			return
		}
	}
	h.service().hydrateRequest(req, true, true)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": req})
}

func (h *handler) storeRequest(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	in, ok := h.validateRequestInput(w, body, true)
	if !ok {
		return
	}
	req, violations, conflicts, err := h.service().Submit(in, h.userID(r))
	if violations != nil {
		writeRuleViolations(w, violations)
		return
	}
	if conflicts != nil {
		writeConflicts(w, conflicts)
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Pengajuan cuti berhasil disubmit", "data": req})
}

func (h *handler) approveAndPrint(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	in, ok := h.validateRequestInput(w, body, true)
	if !ok {
		return
	}
	req, violations, conflicts, err := h.service().ApproveAndPrint(in, h.userID(r))
	if violations != nil {
		writeRuleViolations(w, violations)
		return
	}
	if conflicts != nil {
		writeConflicts(w, conflicts)
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Pengajuan cuti disetujui & siap cetak.", "data": req})
}

func (h *handler) updateRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	req := h.service().findRequest(id)
	if req == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	in, ok := h.validateRequestInput(w, body, false)
	if !ok {
		return
	}
	updated, violations, conflicts, err := h.service().Update(req, in, h.userID(r))
	if violations != nil {
		writeRuleViolations(w, violations)
		return
	}
	if conflicts != nil {
		writeConflicts(w, conflicts)
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Pengajuan cuti berhasil diupdate", "data": updated})
}

func (h *handler) validateRequestInput(w http.ResponseWriter, body map[string]any, requirePeriod bool) (RequestInput, bool) {
	in := RequestInput{}

	empID, ok := bodyInt64(body, "employee_id")
	if !ok || !recordExists(h.db(), "employees", *empID) {
		fieldError(w, "employee_id", "Karyawan wajib dipilih dan harus valid.")
		return in, false
	}
	in.EmployeeID = *empID

	typeID, ok := bodyInt64(body, "leave_type_id")
	if !ok || !recordExists(h.db(), "leave_types", *typeID) {
		fieldError(w, "leave_type_id", "Jenis cuti wajib dipilih dan harus valid.")
		return in, false
	}
	in.LeaveTypeID = *typeID

	periodID, hasPeriod := bodyInt64(body, "leave_period_id")
	if requirePeriod {
		if !hasPeriod || !recordExists(h.db(), "leave_periods", *periodID) {
			fieldError(w, "leave_period_id", "Periode cuti wajib dipilih dan harus valid.")
			return in, false
		}
		in.LeavePeriodID = periodID
	} else if hasPeriod {
		if !recordExists(h.db(), "leave_periods", *periodID) {
			fieldError(w, "leave_period_id", "Periode cuti tidak ditemukan.")
			return in, false
		}
		in.LeavePeriodID = periodID
	}

	start, _ := bodyString(body, "start_date")
	startTime, okStart := parseDate(start)
	if !okStart {
		fieldError(w, "start_date", "Tanggal mulai wajib diisi dengan tanggal yang valid.")
		return in, false
	}
	in.StartDate = startTime.Format("2006-01-02")

	end, _ := bodyString(body, "end_date")
	endTime, okEnd := parseDate(end)
	if !okEnd {
		fieldError(w, "end_date", "Tanggal selesai wajib diisi dengan tanggal yang valid.")
		return in, false
	}
	if endTime.Before(startTime) {
		fieldError(w, "end_date", "Tanggal selesai harus setelah atau sama dengan tanggal mulai.")
		return in, false
	}
	in.EndDate = endTime.Format("2006-01-02")

	if v, present := body["days_requested"]; present && v != nil {
		if floatOf(v) < 0 {
			fieldError(w, "days_requested", "Jumlah hari tidak boleh negatif.")
			return in, false
		}
	}
	if v, present := body["reason"]; present {
		if v == nil {
			in.Reason = nil
		} else if s, ok := asString(v); ok {
			in.Reason = &s
		} else {
			fieldError(w, "reason", "Alasan tidak valid.")
			return in, false
		}
	}
	if v, present := body["note"]; present {
		if v == nil {
			in.Note = nil
		} else if _, ok := v.(map[string]any); ok {
			in.Note = v
		} else {
			fieldError(w, "note", "Catatan harus berupa objek.")
			return in, false
		}
	}
	if v, present := body["has_attachment"]; present {
		in.HasAttachment = boolOf(v)
	}
	return in, true
}

// ── Keputusan ────────────────────────────────────────────────────────────

func (h *handler) approveRequest(w http.ResponseWriter, r *http.Request) {
	req := h.requestByID(w, r)
	if req == nil {
		return
	}
	updated, conflicts, err := h.service().Approve(req, h.userID(r))
	if conflicts != nil {
		writeConflicts(w, conflicts)
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusForbidden, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Pengajuan cuti disetujui", "data": updated})
}

func (h *handler) rejectRequest(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	reason, _ := bodyString(body, "rejection_reason")
	if strings.TrimSpace(reason) == "" {
		fieldError(w, "rejection_reason", "Alasan penolakan wajib diisi.")
		return
	}
	req := h.requestByID(w, r)
	if req == nil {
		return
	}
	updated, err := h.service().Reject(req, h.userID(r), reason)
	if err != nil {
		httpx.Err(w, http.StatusForbidden, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Pengajuan cuti ditolak", "data": updated})
}

func (h *handler) cancelRequest(w http.ResponseWriter, r *http.Request) {
	req := h.requestByID(w, r)
	if req == nil {
		return
	}
	updated, err := h.service().Cancel(req, h.userID(r))
	if err != nil {
		httpx.Err(w, http.StatusForbidden, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Pengajuan cuti dibatalkan, kuota dikembalikan, dan roster dibersihkan.",
		"data":    updated,
	})
}

func (h *handler) bulkApprove(w http.ResponseWriter, r *http.Request) {
	h.runBulk(w, r, "disetujui", func(req *LeaveRequest) error {
		_, _, err := h.service().Approve(req, h.userID(r))
		return err
	})
}

func (h *handler) bulkReject(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	reason, _ := bodyString(body, "rejection_reason")
	if strings.TrimSpace(reason) == "" {
		fieldError(w, "rejection_reason", "Alasan penolakan wajib diisi.")
		return
	}
	h.runBulkBody(w, r, body, "ditolak", func(req *LeaveRequest) error {
		_, err := h.service().Reject(req, h.userID(r), reason)
		return err
	})
}

func (h *handler) bulkCancel(w http.ResponseWriter, r *http.Request) {
	h.runBulk(w, r, "dibatalkan", func(req *LeaveRequest) error {
		_, err := h.service().Cancel(req, h.userID(r))
		return err
	})
}

func (h *handler) runBulk(w http.ResponseWriter, r *http.Request, verb string, action func(*LeaveRequest) error) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	h.runBulkBody(w, r, body, verb, action)
}

func (h *handler) runBulkBody(w http.ResponseWriter, r *http.Request, body map[string]any, verb string, action func(*LeaveRequest) error) {
	raw, _ := body["ids"].([]any)
	if len(raw) == 0 {
		fieldError(w, "ids", "Pilih setidaknya satu pengajuan.")
		return
	}
	success := 0
	failed := []map[string]any{}
	for _, item := range raw {
		id, ok := asInt64(item)
		if !ok {
			failed = append(failed, map[string]any{"id": item, "error": "Data tidak ditemukan."})
			continue
		}
		req := h.service().findRequest(id)
		if req == nil {
			failed = append(failed, map[string]any{"id": id, "error": "Data tidak ditemukan."})
			continue
		}
		if err := action(req); err != nil {
			failed = append(failed, map[string]any{"id": id, "error": err.Error()})
			continue
		}
		success++
	}
	message := fmt.Sprintf("%d pengajuan %s", success, verb)
	if len(failed) > 0 {
		message += fmt.Sprintf(", %d gagal", len(failed))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":       message,
		"success_count": success,
		"failed":        failed,
	})
}

func (h *handler) requestByID(w http.ResponseWriter, r *http.Request) *LeaveRequest {
	id, ok := parsePathID(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return nil
	}
	req := h.service().findRequest(id)
	if req == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return nil
	}
	return req
}

// ── Perubahan cuti ───────────────────────────────────────────────────────

func (h *handler) indexChangeRequests(w http.ResponseWriter, r *http.Request) {
	conds := []string{"1 = 1"}
	args := []any{}
	if status := httpx.Query(r, "status"); status != "" {
		conds = append(conds, "cr.status = ?")
		args = append(args, status)
	}
	if !h.isHrViewer(r) {
		viewer := h.viewerEmployeeID(r)
		if viewer == nil {
			conds = append(conds, "1 = 0")
		} else {
			conds = append(conds, "EXISTS (SELECT 1 FROM leave_requests lr2 WHERE lr2.id = cr.leave_request_id AND lr2.employee_id = ?)")
			args = append(args, *viewer)
		}
	}
	where := strings.Join(conds, " AND ")

	var total int64
	h.db().Raw("SELECT COUNT(*) FROM leave_change_requests cr WHERE "+where, args...).Scan(&total)

	page := httpx.QueryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	perPage := 15
	q := append([]any{}, args...)
	q = append(q, perPage, (page-1)*perPage)
	var rows []LeaveChangeRequest
	h.db().Raw("SELECT cr.* FROM leave_change_requests cr WHERE "+where+" ORDER BY cr.created_at DESC LIMIT ? OFFSET ?", q...).Scan(&rows)
	if rows == nil {
		rows = []LeaveChangeRequest{}
	}
	svc := h.service()
	for i := range rows {
		if orig := svc.findRequest(rows[i].LeaveRequestID); orig != nil {
			svc.hydrateRequest(orig, true, false)
			rows[i].LeaveRequest = orig
		}
	}
	payload := make([]any, 0, len(rows))
	for i := range rows {
		payload = append(payload, rows[i])
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"paginated": paginatorMap(payload, total, perPage, page)})
}

func (h *handler) storeChangeRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	original := h.service().findRequest(id)
	if original == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	newStart, _ := bodyString(body, "new_start_date")
	startTime, okStart := parseDate(newStart)
	if !okStart {
		fieldError(w, "new_start_date", "Tanggal mulai baru wajib diisi dengan tanggal yang valid.")
		return
	}
	newEnd, _ := bodyString(body, "new_end_date")
	endTime, okEnd := parseDate(newEnd)
	if !okEnd || endTime.Before(startTime) {
		fieldError(w, "new_end_date", "Tanggal selesai baru harus setelah atau sama dengan tanggal mulai.")
		return
	}
	reason, _ := bodyString(body, "reason")
	if strings.TrimSpace(reason) == "" {
		fieldError(w, "reason", "Alasan perubahan wajib diisi.")
		return
	}
	change, err := h.service().SubmitChange(original, startTime.Format("2006-01-02"), endTime.Format("2006-01-02"), reason, h.userID(r))
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Pengajuan perubahan cuti berhasil disubmit", "data": change})
}

func (h *handler) approveChangeRequest(w http.ResponseWriter, r *http.Request) {
	change := h.changeByID(w, r)
	if change == nil {
		return
	}
	updated, conflicts, err := h.service().ApproveChange(change, h.userID(r))
	if conflicts != nil {
		writeConflicts(w, conflicts)
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusForbidden, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Perubahan cuti disetujui", "data": updated})
}

func (h *handler) rejectChangeRequest(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	reason, _ := bodyString(body, "rejection_reason")
	if strings.TrimSpace(reason) == "" {
		fieldError(w, "rejection_reason", "Alasan penolakan wajib diisi.")
		return
	}
	change := h.changeByID(w, r)
	if change == nil {
		return
	}
	updated, err := h.service().RejectChange(change, h.userID(r), reason)
	if err != nil {
		httpx.Err(w, http.StatusForbidden, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Perubahan cuti ditolak", "data": updated})
}

func (h *handler) changeByID(w http.ResponseWriter, r *http.Request) *LeaveChangeRequest {
	id, ok := parsePathID(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return nil
	}
	var change LeaveChangeRequest
	if err := h.db().Table("leave_change_requests").Where("id = ?", id).Take(&change).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return nil
	}
	return &change
}

// ── Tanggal masuk ────────────────────────────────────────────────────────

func (h *handler) updateTanggalMasuk(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	req := h.service().findRequest(id)
	if req == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	var tanggal any
	if v, present := body["tanggal_masuk"]; present && v != nil {
		s, _ := asString(v)
		if s != "" {
			t, okDate := parseDate(s)
			if !okDate {
				fieldError(w, "tanggal_masuk", "Tanggal masuk tidak valid.")
				return
			}
			tanggal = t.Format("2006-01-02")
		}
	}

	note := map[string]any{}
	if len(req.Note) > 0 {
		_ = jsonUnmarshal(req.Note, &note)
	}
	note["tanggal_masuk"] = tanggal
	encoded, _ := jsonMarshal(note)
	h.db().Table("leave_requests").Where("id = ?", id).Updates(map[string]any{
		"note": encoded, "updated_at": sqlNow(),
	})
	fresh := h.service().findRequest(id)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Tanggal masuk berhasil diupdate.", "data": fresh})
}
