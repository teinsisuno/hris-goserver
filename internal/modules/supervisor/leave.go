package supervisor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type leaveRecapInput struct {
	EmployeeID    int64
	LeaveTypeCode string
	Status        string
	Days          float64
	SisaCuti      *float64
	HRAdded       bool
}

type leaveRecapRow struct {
	EmployeeID    int64   `json:"employee_id"`
	LeaveTypeCode string  `json:"leave_type_code"`
	SaldoAwal     float64 `json:"saldo_awal"`
	Terpakai      float64 `json:"terpakai"`
	SaldoRekap    float64 `json:"saldo_rekap"`
}

func summarizeLeaveBalances(rows []leaveRecapInput) []leaveRecapRow {
	type key struct {
		EmployeeID int64
		Code       string
	}
	order := []key{}
	acc := map[key]*leaveRecapRow{}
	for _, row := range rows {
		k := key{row.EmployeeID, row.LeaveTypeCode}
		item, ok := acc[k]
		if !ok {
			item = &leaveRecapRow{EmployeeID: row.EmployeeID, LeaveTypeCode: row.LeaveTypeCode}
			acc[k] = item
			order = append(order, k)
		}
		if row.SisaCuti != nil && *row.SisaCuti > item.SaldoAwal {
			item.SaldoAwal = *row.SisaCuti
		}
		if strings.EqualFold(row.Status, "approved") {
			item.Terpakai += row.Days
		}
	}
	out := make([]leaveRecapRow, 0, len(order))
	for _, k := range order {
		item := *acc[k]
		item.SaldoRekap = item.SaldoAwal - item.Terpakai
		out = append(out, item)
	}
	return out
}

type leaveFilter struct {
	WorkBaseID    int64
	LeavePeriodID int64
	Status        string
	Search        string
	Page          int
	PerPage       int
}

func parseLeaveFilter(q url.Values) leaveFilter {
	first := func(key string) string {
		if v := q[key]; len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	wb, _ := parseID(first("work_base_id"))
	lp, _ := parseID(first("leave_period_id"))
	page, _ := parseID(first("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := parseID(first("per_page"))
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 200 {
		perPage = 200
	}
	return leaveFilter{
		WorkBaseID: wb, LeavePeriodID: lp, Status: first("status"),
		Search: first("search"), Page: int(page), PerPage: int(perPage),
	}
}

type leaveRow struct {
	ID              int64    `gorm:"column:id" json:"id"`
	UUID            string   `gorm:"column:uuid" json:"uuid"`
	WorkBaseID      int64    `gorm:"column:work_base_id" json:"work_base_id"`
	LeavePeriodID   *int64   `gorm:"column:leave_period_id" json:"leave_period_id"`
	EmployeeID      int64    `gorm:"column:employee_id" json:"employee_id"`
	EmployeeCode    *string  `gorm:"column:employee_code" json:"employee_code"`
	Name            *string  `gorm:"column:name" json:"name"`
	LeaveTypeID     *int64   `gorm:"column:leave_type_id" json:"leave_type_id"`
	LeaveTypeCode   *string  `gorm:"column:leave_type_code" json:"leave_type_code"`
	LeaveTypeName   *string  `gorm:"column:leave_type_name" json:"leave_type_name"`
	StartDate       *string  `gorm:"column:start_date" json:"start_date"`
	EndDate         *string  `gorm:"column:end_date" json:"end_date"`
	DaysRequested   float64  `gorm:"column:days_requested" json:"days_requested"`
	SisaCuti        *float64 `gorm:"column:sisa_cuti" json:"sisa_cuti"`
	SaldoRekap      *float64 `gorm:"column:saldo_rekap" json:"saldo_rekap"`
	Reason          *string  `gorm:"column:reason" json:"reason"`
	Note            *string  `gorm:"column:note" json:"note"`
	Status          string   `gorm:"column:status" json:"status"`
	ApprovedBy      *int64   `gorm:"column:approved_by" json:"approved_by"`
	ApprovedAt      *string  `gorm:"column:approved_at" json:"approved_at"`
	RejectionReason *string  `gorm:"column:rejection_reason" json:"rejection_reason"`
	IsHRModified    bool     `gorm:"column:is_hr_modified" json:"is_hr_modified"`
}

func (h *handler) listLeaveRequests(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	f := parseLeaveFilter(r.URL.Query())
	q := h.deps.DB.Table("spv_leave_request").Where("work_base_id = ? AND deleted_at IS NULL", wb.ID)
	if f.LeavePeriodID > 0 {
		q = q.Where("leave_period_id = ?", f.LeavePeriodID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Search != "" {
		like := "%" + f.Search + "%"
		q = q.Where("(name LIKE ? OR employee_code LIKE ?)", like, like)
	}
	var total int64
	q.Count(&total)
	rows := []leaveRow{}
	if err := q.Order("start_date DESC, id DESC").Limit(f.PerPage).Offset((f.Page - 1) * f.PerPage).Scan(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat cuti: "+err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": rows,
		"meta": map[string]any{"current_page": f.Page, "per_page": f.PerPage, "total": total},
	})
}

func (h *handler) createLeaveRequest(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	wb, ok := h.resolveWorkBase(w, fmt.Sprint(bodyInt64(body, "work_base_id")))
	if !ok {
		return
	}
	employeeID := bodyInt64(body, "employee_id")
	if employeeID <= 0 {
		httpx.Validation(w, map[string][]string{"employee_id": {"Karyawan wajib dipilih."}})
		return
	}
	var emp struct {
		EmployeeCode *string `gorm:"column:employee_code"`
		Name         *string `gorm:"column:name"`
	}
	_ = h.deps.DB.Raw(`SELECT employee_code, name FROM spv_employee
		WHERE work_base_id = ? AND (employee_id = ? OR id = ?) AND deleted_at IS NULL ORDER BY id DESC LIMIT 1`,
		wb.ID, employeeID, employeeID).Scan(&emp).Error
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	u := newUUID()
	days := floatVal(body["days_requested"])
	err := h.deps.DB.Exec(`INSERT INTO spv_leave_request
		(uuid, work_base_id, leave_period_id, employee_id, employee_code, name,
		 leave_type_id, leave_type_code, leave_type_name, start_date, end_date, days_requested,
		 sisa_cuti, saldo_rekap, reason, note, status, approved_by, approved_at, rejection_reason,
		 is_hr_modified, hr_modified_by, hr_modified_at, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, NOW(), ?, ?, NOW(), NOW())`,
		u, wb.ID, nullableBodyInt(body, "leave_period_id"), employeeID, emp.EmployeeCode, emp.Name,
		nullableBodyInt(body, "leave_type_id"), strVal(body["leave_type_code"]), strVal(body["leave_type_name"]),
		strVal(body["start_date"]), strVal(body["end_date"]), days,
		floatVal(body["sisa_cuti"]), floatVal(body["saldo_rekap"]), strVal(body["reason"]),
		strVal(body["note"]), defaultStr(body["status"], "pending"), nullableBodyInt(body, "approved_by"),
		strVal(body["approved_at"]), strVal(body["rejection_reason"]), actorID, actorID, actorID).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan cuti: "+err.Error())
		return
	}
	var id int64
	_ = h.deps.DB.Raw(`SELECT id FROM spv_leave_request WHERE uuid = ?`, u).Scan(&id).Error
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: wb.ID, Actor: actor, Action: "CREATE", Table: "spv_leave_request",
		RecordID: id, RecordUUID: u, Source: "manual", NewValues: body,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": id, "uuid": u}})
}

func (h *handler) updateLeaveRequest(w http.ResponseWriter, r *http.Request) {
	var row leaveRow
	if err := h.deps.DB.Table("spv_leave_request").
		Where("id = ? AND deleted_at IS NULL", chi.URLParam(r, "id")).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Pengajuan cuti tidak ditemukan.")
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	if !scopeAllows(r, body, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Pengajuan cuti tidak ditemukan.")
		return
	}
	allowed := map[string]bool{
		"leave_type_id": true, "leave_type_code": true, "leave_type_name": true,
		"start_date": true, "end_date": true, "days_requested": true, "sisa_cuti": true,
		"saldo_rekap": true, "reason": true, "note": true, "status": true,
		"approved_by": true, "approved_at": true, "rejection_reason": true,
	}
	sets := []string{}
	args := []any{}
	for k, v := range body {
		if allowed[k] {
			sets = append(sets, "`"+k+"` = ?")
			args = append(args, v)
		}
	}
	if len(sets) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada perubahan yang dikirim.")
		return
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	sets = append(sets, "is_hr_modified = 1", "hr_modified_by = ?", "hr_modified_at = NOW()", "updated_at = NOW()")
	args = append(args, actorID, row.ID)
	if err := h.deps.DB.Exec("UPDATE spv_leave_request SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui cuti: "+err.Error())
		return
	}
	periodID := int64(0)
	if row.LeavePeriodID != nil {
		periodID = *row.LeavePeriodID
	}
	var pp *int64
	if periodID > 0 {
		pp = &periodID
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: row.WorkBaseID, PayPeriodID: pp, Actor: actor, Action: "UPDATE",
		Table: "spv_leave_request", RecordID: row.ID, RecordUUID: row.UUID,
		Source: "manual", NewValues: body,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": row.ID}})
}

func (h *handler) deleteLeaveRequest(w http.ResponseWriter, r *http.Request) {
	var row leaveRow
	if err := h.deps.DB.Table("spv_leave_request").
		Where("id = ? AND deleted_at IS NULL", chi.URLParam(r, "id")).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Pengajuan cuti tidak ditemukan.")
		return
	}
	if !scopeAllows(r, nil, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Pengajuan cuti tidak ditemukan.")
		return
	}
	if err := h.deps.DB.Exec(`UPDATE spv_leave_request SET deleted_at = NOW(), updated_at = NOW() WHERE id = ?`, row.ID).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus cuti: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: row.WorkBaseID, Actor: actorFrom(r), Action: "DELETE",
		Table: "spv_leave_request", RecordID: row.ID, RecordUUID: row.UUID, Source: "manual",
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": row.ID}})
}

func (h *handler) leaveRecap(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	f := parseLeaveFilter(r.URL.Query())
	q := h.deps.DB.Table("spv_leave_request").
		Select("employee_id, COALESCE(leave_type_code,'') AS leave_type_code, status, days_requested, sisa_cuti").
		Where("work_base_id = ? AND deleted_at IS NULL", wb.ID)
	if f.LeavePeriodID > 0 {
		q = q.Where("leave_period_id = ?", f.LeavePeriodID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Search != "" {
		like := "%" + f.Search + "%"
		q = q.Where("(name LIKE ? OR employee_code LIKE ?)", like, like)
	}
	var raw []struct {
		EmployeeID    int64    `gorm:"column:employee_id"`
		LeaveTypeCode string   `gorm:"column:leave_type_code"`
		Status        string   `gorm:"column:status"`
		Days          float64  `gorm:"column:days_requested"`
		SisaCuti      *float64 `gorm:"column:sisa_cuti"`
	}
	if err := q.Scan(&raw).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat rekap cuti.")
		return
	}
	inputs := make([]leaveRecapInput, 0, len(raw))
	for _, r0 := range raw {
		inputs = append(inputs, leaveRecapInput{
			EmployeeID: r0.EmployeeID, LeaveTypeCode: r0.LeaveTypeCode,
			Status: r0.Status, Days: r0.Days, SisaCuti: r0.SisaCuti,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": summarizeLeaveBalances(inputs)})
}

func (h *handler) exportLeaveRequests(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	var rows []leaveRow
	h.deps.DB.Table("spv_leave_request").Where("work_base_id = ? AND deleted_at IS NULL", wb.ID).
		Order("start_date DESC").Scan(&rows)
	f := excelize.NewFile()
	_ = f.SetSheetRow("Sheet1", "A1", &[]any{"NIP", "Nama", "Jenis", "Mulai", "Selesai", "Hari", "Status"})
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		_ = f.SetSheetRow("Sheet1", cell, &[]any{
			derefStr(row.EmployeeCode), derefStr(row.Name), derefStr(row.LeaveTypeName),
			derefStr(row.StartDate), derefStr(row.EndDate), row.DaysRequested, row.Status,
		})
	}
	writeXLSXResponse(w, f, "Cuti_Supervisor.xlsx")
}

func (h *handler) leaveCoreOption(w http.ResponseWriter, r *http.Request, kind string) {
	var rows []map[string]any
	var err error
	switch kind {
	case "periods":
		err = h.deps.DB.Table("leave_periods").Select("id, name, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, status").
			Where("deleted_at IS NULL").Order("start_date DESC").Scan(&rows).Error
	case "types":
		err = h.deps.DB.Table("leave_types").Select("id, code, name, category, is_paid").
			Where("deleted_at IS NULL").Order("name").Scan(&rows).Error
	case "policies":
		err = h.deps.DB.Table("leave_policies").Select("id, name, leave_type_id, effective_date, end_date, entitlement_days, is_active").
			Where("deleted_at IS NULL").Order("id DESC").Scan(&rows).Error
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data Core.")
		return
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": rows})
}

func nullableBodyInt(body map[string]any, key string) any {
	n := bodyInt64(body, key)
	if n <= 0 {
		return nil
	}
	return n
}

func (h *handler) leavePeriods(w http.ResponseWriter, r *http.Request) {
	h.leaveCoreOption(w, r, "periods")
}

func (h *handler) leaveTypes(w http.ResponseWriter, r *http.Request) {
	h.leaveCoreOption(w, r, "types")
}

func (h *handler) leavePolicies(w http.ResponseWriter, r *http.Request) {
	h.leaveCoreOption(w, r, "policies")
}

func defaultStr(v any, fallback string) string {
	s := strings.TrimSpace(fmt.Sprint(valueOrZero(v)))
	if s == "" || s == "<nil>" {
		return fallback
	}
	return s
}
