package supervisor

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

func (h *handler) queryAttendanceRows(workBaseID int64, periodID int64, startDate, endDate string) ([]attDailyRow, error) {
	q := h.deps.DB.Table("spv_att_snapshoot").
		Select(`id, work_base_id, pay_period_id, employee_id,
			COALESCE(employee_code,'') AS employee_code, COALESCE(name,'') AS name,
			DATE_FORMAT(date,'%Y-%m-%d') AS date, COALESCE(status,'') AS status,
			COALESCE(DATE_FORMAT(check_in,'%Y-%m-%d %H:%i:%s'),'') AS check_in,
			COALESCE(DATE_FORMAT(check_out,'%Y-%m-%d %H:%i:%s'),'') AS check_out,
			COALESCE(DATE_FORMAT(actual_in,'%Y-%m-%d %H:%i:%s'),'') AS actual_in,
			COALESCE(DATE_FORMAT(actual_out,'%Y-%m-%d %H:%i:%s'),'') AS actual_out,
			late_duration, early_leave_duration, lembur, lm, izin_duration, sakit_duration,
			COALESCE(deduct_day,0) AS deduct_day, is_hr_modified,
			COALESCE(data_source,'core') AS data_source, COALESCE(notes,'') AS notes`).
		Where("work_base_id = ? AND deleted_at IS NULL", workBaseID)
	if periodID > 0 {
		q = q.Where("pay_period_id = ?", periodID)
	}
	if startDate != "" {
		q = q.Where("date >= ?", startDate)
	}
	if endDate != "" {
		q = q.Where("date <= ?", endDate)
	}
	var rows []attDailyRow
	err := q.Order("employee_id, date").Scan(&rows).Error
	return rows, err
}

func (h *handler) attendanceScopeFromQuery(w http.ResponseWriter, r *http.Request) (workBase, int64, string, string, bool) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return workBase{}, 0, "", "", false
	}
	periodID, _ := parseID(r.URL.Query().Get("pay_period_id"))
	start := r.URL.Query().Get("start_date")
	end := r.URL.Query().Get("end_date")
	if periodID > 0 && start == "" && end == "" {
		if p, ok := h.resolvePeriod(w, fmt.Sprintf("%d", periodID)); ok {
			start, end = p.Start(), p.End()
		} else {
			return workBase{}, 0, "", "", false
		}
	}
	return wb, periodID, start, end, true
}

func (h *handler) listAbsensi(w http.ResponseWriter, r *http.Request) {
	h.attendanceSummary(w, r, false)
}

func (h *handler) attendanceSummary(w http.ResponseWriter, r *http.Request, overtimeOnly bool) {
	wb, periodID, start, end, ok := h.attendanceScopeFromQuery(w, r)
	if !ok {
		return
	}
	rows, err := h.queryAttendanceRows(wb.ID, periodID, start, end)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat absensi: "+err.Error())
		return
	}
	summary := summarizeAttendance(rows)
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	filtered := make([]attSummary, 0, len(summary))
	for _, s := range summary {
		if search != "" && !strings.Contains(strings.ToLower(s.Name), search) && !strings.Contains(strings.ToLower(s.EmployeeCode), search) {
			continue
		}
		if overtimeOnly && s.Lembur == 0 && s.LM == 0 {
			continue
		}
		filtered = append(filtered, s)
	}
	page := httpx.QueryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	perPage := httpx.QueryInt(r, "per_page", 25)
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 200 {
		perPage = 200
	}
	total := len(filtered)
	from := (page - 1) * perPage
	if from > total {
		from = total
	}
	to := from + perPage
	if to > total {
		to = total
	}
	stats := map[string]any{"total_employees": total}
	for _, s := range summary {
		stats["hadir"] = toInt(stats["hadir"]) + s.Hadir
		stats["lembur"] = toInt(stats["lembur"]) + s.Lembur
		stats["cuti"] = toInt(stats["cuti"]) + s.Cuti
		stats["izin"] = toInt(stats["izin"]) + s.Izin
		stats["sakit"] = toInt(stats["sakit"]) + s.Sakit
		stats["absen"] = toInt(stats["absen"]) + s.Absen
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":  filtered[from:to],
		"stats": stats,
		"meta":  map[string]any{"current_page": page, "per_page": perPage, "total": total},
	})
}

func toInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	}
	return 0
}

func (h *handler) attendanceAbsensiEmployees(w http.ResponseWriter, r *http.Request) {
	wb, periodID, start, end, ok := h.attendanceScopeFromQuery(w, r)
	if !ok {
		return
	}
	rows, err := h.queryAttendanceRows(wb.ID, periodID, start, end)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat karyawan absensi.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": summarizeAttendance(rows)})
}

func (h *handler) attendanceDetail(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	empID, ok := parseID(chi.URLParam(r, "employee_id"))
	if !ok {
		httpx.Err(w, http.StatusUnprocessableEntity, "employee_id tidak valid.")
		return
	}
	periodID, _ := parseID(r.URL.Query().Get("pay_period_id"))
	rows, err := h.queryAttendanceRows(wb.ID, periodID, r.URL.Query().Get("start_date"), r.URL.Query().Get("end_date"))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat detail absensi.")
		return
	}
	out := []attDailyRow{}
	for _, row := range rows {
		if row.EmployeeID == empID {
			out = append(out, row)
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) rekapAbsensi(w http.ResponseWriter, r *http.Request) {
	h.attendanceSummary(w, r, false)
}

func (h *handler) snapshootAbsensi(w http.ResponseWriter, r *http.Request) {
	h.attendanceSummary(w, r, false)
}

func (h *handler) snapshootAbsensiWrite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID  int64 `json:"work_base_id"`
		PayPeriodID int64 `json:"pay_period_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.WorkBaseID <= 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "work_base_id wajib dikirim.")
		return
	}
	wb, ok := h.resolveWorkBase(w, fmt.Sprintf("%d", body.WorkBaseID))
	if !ok {
		return
	}
	var start, end string
	if body.PayPeriodID > 0 {
		p, ok := h.resolvePeriod(w, fmt.Sprintf("%d", body.PayPeriodID))
		if !ok {
			return
		}
		start, end = p.Start(), p.End()
	}
	rows, _ := h.queryAttendanceRows(wb.ID, body.PayPeriodID, start, end)
	summary := summarizeAttendance(rows)
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: wb.ID, Actor: actorFrom(r), Action: "CALCULATE", Table: "spv_att_snapshoot",
		Source: "manual", NewValues: map[string]any{"employees": len(summary)},
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": summary})
}

func (h *handler) lemburStaf(w http.ResponseWriter, r *http.Request) {
	h.attendanceSummary(w, r, true)
}

func (h *handler) lemburStafDetail(w http.ResponseWriter, r *http.Request) {
	h.attendanceDetail(w, r)
}

func (h *handler) adjustAttendance(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	wb, ok := h.resolveWorkBase(w, fmt.Sprint(bodyInt64(body, "work_base_id")))
	if !ok {
		return
	}
	empID := bodyInt64(body, "employee_id")
	date := strings.TrimSpace(fmt.Sprint(valueOrZero(body["date"])))
	if empID <= 0 || date == "" || date == "<nil>" {
		httpx.Err(w, http.StatusUnprocessableEntity, "employee_id dan date wajib dikirim.")
		return
	}
	var existing struct {
		ID          int64
		UUID        string
		WorkBaseID  int64
		PayPeriodID int64
	}
	err := h.deps.DB.Table("spv_att_snapshoot").
		Select("id, uuid, work_base_id, pay_period_id").
		Where("work_base_id = ? AND employee_id = ? AND date = ? AND deleted_at IS NULL", wb.ID, empID, date).
		Take(&existing).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Baris attendance tidak ditemukan.")
		return
	}
	if err := validateAdjustmentScope(existing.WorkBaseID, wb.ID); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	allowed := map[string]bool{
		"check_in": true, "check_out": true, "actual_in": true, "actual_out": true,
		"status": true, "lembur": true, "lm": true, "lembur_calc": true, "lm_calc": true,
		"late_duration": true, "early_leave_duration": true, "notes": true,
	}
	sets := []string{}
	args := []any{}
	for k, v := range body {
		if allowed[k] {
			sets = append(sets, "`"+k+"` = NULLIF(?, '')")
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
	sets = append(sets,
		"is_hr_modified = 1", "hr_modified_by = ?", "hr_modified_at = NOW()",
		"metadata = ?", "updated_at = NOW()")
	args = append(args, actorID, `{"adjusted":true}`)
	args = append(args, existing.ID)
	if err := h.deps.DB.Exec("UPDATE spv_att_snapshoot SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyesuaikan attendance: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: wb.ID, PayPeriodID: &existing.PayPeriodID, Actor: actor,
		Action: "UPDATE", Table: "spv_att_snapshoot", RecordID: existing.ID, RecordUUID: existing.UUID,
		Source: "manual", NewValues: body,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": existing.ID}})
}

func (h *handler) exportAttendanceSummary(w http.ResponseWriter, r *http.Request) {
	h.attendanceExport(w, r, false)
}

func (h *handler) exportAttendanceDetail(w http.ResponseWriter, r *http.Request) {
	h.attendanceExport(w, r, true)
}

func (h *handler) attendanceExport(w http.ResponseWriter, r *http.Request, daily bool) {
	wb, periodID, start, end, ok := h.attendanceScopeFromQuery(w, r)
	if !ok {
		return
	}
	rows, err := h.queryAttendanceRows(wb.ID, periodID, start, end)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data ekspor.")
		return
	}
	f := excelize.NewFile()
	if daily {
		_ = f.SetSheetRow("Sheet1", "A1", &[]any{"NIP", "Nama", "Tanggal", "Masuk", "Pulang", "Status", "Lembur (menit)", "LM (menit)"})
		for i, row := range rows {
			cell, _ := excelize.CoordinatesToCellName(1, i+2)
			_ = f.SetSheetRow("Sheet1", cell, &[]any{
				row.EmployeeCode, row.Name, row.Date, row.CheckIn, row.CheckOut, row.Status, row.Lembur, row.LM,
			})
		}
		writeXLSXResponse(w, f, "Absensi_Detail_Supervisor.xlsx")
		return
	}
	summary := summarizeAttendance(rows)
	_ = f.SetSheetRow("Sheet1", "A1", &[]any{"NIP", "Nama", "Hadir", "Cuti", "Izin", "Sakit", "Absen", "Libur", "Off", "Lembur (menit)", "LM (menit)"})
	for i, s := range summary {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		_ = f.SetSheetRow("Sheet1", cell, &[]any{
			s.EmployeeCode, s.Name, s.Hadir, s.Cuti, s.Izin, s.Sakit, s.Absen, s.Libur, s.Off, s.Lembur, s.LM,
		})
	}
	writeXLSXResponse(w, f, "Absensi_Supervisor.xlsx")
}

func (h *handler) printAttendance(w http.ResponseWriter, r *http.Request) {
	wb, periodID, start, end, ok := h.attendanceScopeFromQuery(w, r)
	if !ok {
		return
	}
	rows, _ := h.queryAttendanceRows(wb.ID, periodID, start, end)
	summary := summarizeAttendance(rows)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, "<table border=1 cellspacing=0 cellpadding=4><tr><th>NIP</th><th>Nama</th><th>Hadir</th><th>Cuti</th><th>Izin</th><th>Sakit</th><th>Absen</th><th>Lembur</th></tr>")
	for _, s := range summary {
		fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td></tr>",
			html.EscapeString(s.EmployeeCode), html.EscapeString(s.Name), s.Hadir, s.Cuti, s.Izin, s.Sakit, s.Absen, s.Lembur)
	}
	fmt.Fprint(w, "</table>")
}
