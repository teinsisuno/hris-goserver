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
	if category := strings.TrimSpace(httpx.Query(r, "category")); category != "" {
		if !IsConformanceCategory(category) {
			fieldError(w, "category", "Kategori harus \"leave\" atau \"permit\".")
			return
		}
		if category == "leave" {
			conds = append(conds, "lr.leave_type_id IN (SELECT id FROM leave_types WHERE category IN ('leave','sick','special') AND deleted_at IS NULL)")
		} else {
			conds = append(conds, "lr.leave_type_id IN (SELECT id FROM leave_types WHERE category = ? AND deleted_at IS NULL)")
			args = append(args, category)
		}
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
	if status := strings.TrimSpace(httpx.Query(r, "status")); status != "" {
		parts := strings.Split(status, ",")
		statuses := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			switch part {
			case "pending", "approved", "rejected", "cancelled":
				statuses = append(statuses, part)
			}
		}
		if len(statuses) == 0 {
			fieldError(w, "status", "Status pengajuan tidak valid.")
			return
		}
		where += " AND lr.status IN ?"
		listArgs = append(listArgs, statuses)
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

func (h *handler) assertWorkBase(w http.ResponseWriter, body map[string]any, employeeID int64, on string) bool {
	workBaseID, present := bodyInt64(body, "work_base_id")
	if !present {
		return true
	}
	if !recordExists(h.db(), "work_bases", *workBaseID) {
		fieldError(w, "work_base_id", "Work base tidak ditemukan.")
		return false
	}
	if !employeeInWorkBase(h.db(), employeeID, *workBaseID, on) {
		fieldError(w, "employee_id", "Karyawan tidak berada di work base aktif pada tanggal pengajuan.")
		return false
	}
	return true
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
	if !h.assertWorkBase(w, body, in.EmployeeID, in.StartDate) {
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
	if !h.assertWorkBase(w, body, in.EmployeeID, in.StartDate) {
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
	updated, conflicts, violations, err := h.service().Approve(req, h.userID(r))
	if len(violations) > 0 {
		writeRuleViolations(w, violations)
		return
	}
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
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	reason, _ := bodyString(body, "reason")
	if err := validateCancelReason(reason); err != nil {
		fieldError(w, "reason", err.Error())
		return
	}
	updated, err := h.service().Cancel(req, reason, h.userID(r))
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
		_, conflicts, violations, err := h.service().Approve(req, h.userID(r))
		if err != nil {
			return err
		}
		if len(violations) > 0 {
			return fmt.Errorf("%s", violations[0].Message)
		}
		if len(conflicts) > 0 {
			return fmt.Errorf("%s", overlapMessage(conflicts))
		}
		return nil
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
	h.runBulkBody(w, body, "ditolak", func(req *LeaveRequest) error {
		_, err := h.service().Reject(req, h.userID(r), reason)
		return err
	})
}

func (h *handler) bulkCancel(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	reason, _ := bodyString(body, "reason")
	if err := validateCancelReason(reason); err != nil {
		fieldError(w, "reason", err.Error())
		return
	}
	h.runBulkBody(w, body, "dibatalkan", func(req *LeaveRequest) error {
		_, err := h.service().Cancel(req, reason, h.userID(r))
		return err
	})
}

func (h *handler) runBulk(w http.ResponseWriter, r *http.Request, verb string, action func(*LeaveRequest) error) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	h.runBulkBody(w, body, verb, action)
}

func (h *handler) runBulkBody(w http.ResponseWriter, body map[string]any, verb string, action func(*LeaveRequest) error) {
	raw, _ := body["ids"].([]any)
	if len(raw) == 0 {
		fieldError(w, "ids", "Pilih setidaknya satu pengajuan.")
		return
	}
	ids := make([]int64, 0, len(raw))
	for _, item := range raw {
		id, ok := asInt64(item)
		if !ok {
			fieldError(w, "ids", "ID pengajuan harus berupa angka, bukan objek baris.")
			return
		}
		ids = append(ids, id)
	}
	success := 0
	failed := []map[string]any{}
	for _, id := range ids {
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
	if period := h.periods().Find(req.periodID()); period != nil && period.isClosed() {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Periode pengajuan ini sudah ditutup; tanggal masuk tidak boleh diubah.",
		})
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
	if err := h.db().Table("leave_requests").Where("id = ?", id).Updates(map[string]any{
		"note": encoded, "updated_by": h.userID(r), "updated_at": sqlNow(),
	}).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan tanggal masuk.")
		return
	}
	fresh := h.service().findRequest(id)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Tanggal masuk berhasil diupdate.", "data": fresh})
}
