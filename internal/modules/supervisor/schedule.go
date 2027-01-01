package supervisor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type wpShiftRow struct {
	ID              int64   `gorm:"column:id" json:"id"`
	UUID            string  `gorm:"column:uuid" json:"uuid"`
	WorkBaseID      int64   `gorm:"column:work_base_id" json:"work_base_id"`
	RecordType      string  `gorm:"column:record_type" json:"record_type"`
	SourceID        *int64  `gorm:"column:source_id" json:"source_id"`
	Code            string  `gorm:"column:code" json:"code"`
	Name            string  `gorm:"column:name" json:"name"`
	WorkPatternType *string `gorm:"column:work_pattern_type" json:"work_pattern_type"`
	ExternalCode    *string `gorm:"column:external_code" json:"external_code"`
	WorkHourStart   *string `gorm:"column:work_hour_start" json:"work_hour_start"`
	WorkHourEnd     *string `gorm:"column:work_hour_end" json:"work_hour_end"`
	BreakStart      *string `gorm:"column:break_start" json:"break_start"`
	BreakEnd        *string `gorm:"column:break_end" json:"break_end"`
	Details         *string `gorm:"column:details" json:"details"`
	IsActive        bool    `gorm:"column:is_active" json:"is_active"`
	IsHRModified    bool    `gorm:"column:is_hr_modified" json:"is_hr_modified"`
}

var rosterUpdatableFields = map[string]bool{
	"shift_id": true, "shift_code": true, "external_code": true,
	"work_hour_start": true, "work_hour_end": true, "is_remapped": true,
	"work_pattern_id": true, "work_pattern_code": true,
	"is_sun": true, "is_sat": true, "is_holiday": true, "is_half_day": true,
	"notes": true,
}

func allowedRosterUpdate(body map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range body {
		if rosterUpdatableFields[k] {
			out[k] = v
		}
	}
	return out
}

func normalizeTimeHHMM(v string) string {
	s := strings.TrimSpace(v)
	if len(s) >= 5 {
		return s[:5]
	}
	return s
}

func (h *handler) listWpShift(w http.ResponseWriter, r *http.Request, recordType string) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	q := h.deps.DB.Table("spv_wp_shift").
		Where("work_base_id = ? AND record_type = ? AND deleted_at IS NULL", wb.ID, recordType)
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		q = q.Where("(name LIKE ? OR code LIKE ?)", "%"+search+"%", "%"+search+"%")
	}
	var rows []wpShiftRow
	if err := q.Order("name").Scan(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data: "+err.Error())
		return
	}
	if rows == nil {
		rows = []wpShiftRow{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": rows})
}

func wpShiftRecordTypeForPath(path string) string {
	if strings.Contains(path, "/shifts") {
		return "shift"
	}
	return "work_pattern"
}

func (h *handler) getWpShift(w http.ResponseWriter, r *http.Request) {
	var row wpShiftRow
	err := h.deps.DB.Table("spv_wp_shift").Where("id = ? AND deleted_at IS NULL", chi.URLParam(r, "id")).Take(&row).Error
	if err != nil || !scopeAllows(r, nil, row.WorkBaseID) || row.RecordType != wpShiftRecordTypeForPath(r.URL.Path) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row})
}

func (h *handler) saveWpShift(w http.ResponseWriter, r *http.Request, recordType string) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	wb, ok := h.resolveWorkBase(w, fmt.Sprint(bodyInt64(body, "work_base_id")))
	if !ok {
		return
	}
	code := strings.TrimSpace(fmt.Sprint(valueOrZero(body["code"])))
	name := strings.TrimSpace(fmt.Sprint(valueOrZero(body["name"])))
	if code == "" || name == "" || code == "<nil>" || name == "<nil>" {
		httpx.Validation(w, map[string][]string{"code": {"Kode dan nama wajib diisi."}})
		return
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	u := newUUID()
	err := h.deps.DB.Exec(`INSERT INTO spv_wp_shift
		(uuid, work_base_id, record_type, code, name, work_pattern_type, external_code,
		 work_hour_start, work_hour_end, break_start, break_end, details, is_active,
		 is_hr_modified, hr_modified_by, hr_modified_at, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''),
		 ?, 1, ?, NOW(), ?, ?, NOW(), NOW())`,
		u, wb.ID, recordType, code, name, strVal(body["work_pattern_type"]), strVal(body["external_code"]),
		strVal(body["work_hour_start"]), strVal(body["work_hour_end"]), strVal(body["break_start"]),
		strVal(body["break_end"]), strVal(body["details"]), boolDefaultTrue(body["is_active"]),
		actorID, actorID, actorID).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan: "+err.Error())
		return
	}
	var id int64
	_ = h.deps.DB.Raw(`SELECT id FROM spv_wp_shift WHERE uuid = ?`, u).Scan(&id).Error
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: wb.ID, Actor: actor, Action: "CREATE", Table: "spv_wp_shift",
		RecordID: id, RecordUUID: u, Source: "manual", NewValues: body,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": id, "uuid": u}})
}

func (h *handler) updateWpShift(w http.ResponseWriter, r *http.Request) {
	var row wpShiftRow
	err := h.deps.DB.Table("spv_wp_shift").Where("id = ? AND deleted_at IS NULL", chi.URLParam(r, "id")).Take(&row).Error
	if err != nil || row.RecordType != wpShiftRecordTypeForPath(r.URL.Path) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	if !scopeAllows(r, body, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	allowed := map[string]bool{
		"code": true, "name": true, "work_pattern_type": true, "external_code": true,
		"work_hour_start": true, "work_hour_end": true, "break_start": true, "break_end": true,
		"details": true, "is_active": true,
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
	if err := h.deps.DB.Exec("UPDATE spv_wp_shift SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: row.WorkBaseID, Actor: actor, Action: "UPDATE", Table: "spv_wp_shift",
		RecordID: row.ID, RecordUUID: row.UUID, Source: "manual", NewValues: body,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": row.ID}})
}

func (h *handler) deleteWpShift(w http.ResponseWriter, r *http.Request) {
	var row wpShiftRow
	if err := h.deps.DB.Table("spv_wp_shift").Where("id = ? AND deleted_at IS NULL", chi.URLParam(r, "id")).Take(&row).Error; err != nil || row.RecordType != wpShiftRecordTypeForPath(r.URL.Path) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if !scopeAllows(r, nil, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if err := h.deps.DB.Exec(`UPDATE spv_wp_shift SET deleted_at = NOW(), updated_at = NOW() WHERE id = ?`, row.ID).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: row.WorkBaseID, Actor: actorFrom(r), Action: "DELETE", Table: "spv_wp_shift",
		RecordID: row.ID, RecordUUID: row.UUID, Source: "manual",
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": row.ID}})
}

func (h *handler) workPatternTypes(w http.ResponseWriter, _ *http.Request) {
	var rows []map[string]any
	_ = h.deps.DB.Table("sch_work_pattern_types").
		Select("id, code, name, COALESCE(label,'') AS label").
		Where("deleted_at IS NULL").Order("name").Scan(&rows).Error
	if rows == nil {
		rows = []map[string]any{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": rows})
}

func (h *handler) listRoster(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	f := parseEmployeeFilter(r)
	q := h.deps.DB.Table("spv_schedule_roster").
		Where("work_base_id = ? AND deleted_at IS NULL", wb.ID)
	if f.PayPeriodID > 0 {
		q = q.Where("pay_period_id = ?", f.PayPeriodID)
	}
	if start := r.URL.Query().Get("start_date"); start != "" {
		q = q.Where("date >= ?", start)
	}
	if end := r.URL.Query().Get("end_date"); end != "" {
		q = q.Where("date <= ?", end)
	}
	if f.Search != "" {
		like := "%" + f.Search + "%"
		q = q.Where("(name LIKE ? OR employee_code LIKE ?)", like, like)
	}
	var total int64
	q.Count(&total)
	type row struct {
		ID                int64   `json:"id"`
		EmployeeID        int64   `json:"employee_id"`
		EmployeeCode      *string `json:"employee_code"`
		Name              *string `json:"name"`
		Date              string  `json:"date"`
		WorkPatternID     *int64  `json:"work_pattern_id"`
		WorkPatternCode   *string `json:"work_pattern_code"`
		ShiftID           *int64  `json:"shift_id"`
		ShiftCode         *string `json:"shift_code"`
		ExternalCode      *string `json:"external_code"`
		OriginalShiftCode *string `json:"original_shift_code"`
		WorkHourStart     *string `json:"work_hour_start"`
		WorkHourEnd       *string `json:"work_hour_end"`
		IsRemapped        bool    `json:"is_remapped"`
		IsSun             bool    `json:"is_sun"`
		IsSat             bool    `json:"is_sat"`
		IsHoliday         bool    `json:"is_holiday"`
		IsHalfDay         bool    `json:"is_half_day"`
		IsHRModified      bool    `json:"is_hr_modified"`
	}
	rows := []row{}
	if err := q.Order("date, name").Limit(f.PerPage).Offset((f.Page - 1) * f.PerPage).Scan(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat roster: "+err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": rows,
		"meta": map[string]any{"current_page": f.Page, "per_page": f.PerPage, "total": total},
	})
}

func (h *handler) updateRoster(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	updates := allowedRosterUpdate(body)
	if len(updates) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada perubahan yang dikirim.")
		return
	}
	type row struct {
		ID          int64
		UUID        string
		WorkBaseID  int64
		PayPeriodID int64
	}
	var target row
	q := h.deps.DB.Table("spv_schedule_roster").Select("id, uuid, work_base_id, pay_period_id").
		Where("deleted_at IS NULL")
	if id, ok := parseID(fmt.Sprint(body["id"])); ok {
		q = q.Where("id = ?", id)
	} else {
		wbID := bodyInt64(body, "work_base_id")
		empID := bodyInt64(body, "employee_id")
		date := strings.TrimSpace(fmt.Sprint(valueOrZero(body["date"])))
		if wbID <= 0 || empID <= 0 || date == "" || date == "<nil>" {
			httpx.Err(w, http.StatusUnprocessableEntity, "id atau work_base_id+employee_id+date wajib dikirim.")
			return
		}
		q = q.Where("work_base_id = ? AND employee_id = ? AND date = ?", wbID, empID, date)
	}
	if err := q.Take(&target).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Roster tidak ditemukan.")
		return
	}
	if !scopeAllows(r, body, target.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Roster tidak ditemukan.")
		return
	}
	sets := []string{}
	args := []any{}
	for k, v := range updates {
		sets = append(sets, "`"+k+"` = ?")
		args = append(args, v)
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	sets = append(sets, "is_hr_modified = 1", "hr_modified_by = ?", "hr_modified_at = NOW()", "updated_at = NOW()")
	args = append(args, actorID, target.ID)
	if err := h.deps.DB.Exec("UPDATE spv_schedule_roster SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui roster: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: target.WorkBaseID, PayPeriodID: &target.PayPeriodID, Actor: actor,
		Action: "UPDATE", Table: "spv_schedule_roster", RecordID: target.ID, RecordUUID: target.UUID,
		Source: "manual", NewValues: updates,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": target.ID}})
}

func (h *handler) updateRosterHoliday(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID int64  `json:"work_base_id"`
		Date       string `json:"date"`
		IsHoliday  bool   `json:"is_holiday"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.WorkBaseID <= 0 || body.Date == "" {
		httpx.Err(w, http.StatusUnprocessableEntity, "work_base_id dan date wajib dikirim.")
		return
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	if err := h.deps.DB.Exec(`UPDATE spv_schedule_roster SET is_holiday = ?, is_hr_modified = 1,
		hr_modified_by = ?, hr_modified_at = NOW(), updated_at = NOW()
		WHERE work_base_id = ? AND date = ? AND deleted_at IS NULL`,
		body.IsHoliday, actorID, body.WorkBaseID, body.Date).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui hari libur: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: body.WorkBaseID, Actor: actor, Action: "UPDATE", Table: "spv_schedule_roster",
		Source: "manual", NewValues: map[string]any{"date": body.Date, "is_holiday": body.IsHoliday},
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Hari libur roster diperbarui."})
}

func (h *handler) generateRoster(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID  int64            `json:"work_base_id"`
		PayPeriodID int64            `json:"pay_period_id"`
		Items       []map[string]any `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.WorkBaseID <= 0 || body.PayPeriodID <= 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "work_base_id dan pay_period_id wajib dikirim.")
		return
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	inserted, updated := 0, 0
	for _, item := range body.Items {
		empID := bodyInt64(item, "employee_id")
		date := strings.TrimSpace(fmt.Sprint(valueOrZero(item["date"])))
		if empID <= 0 || date == "" || date == "<nil>" {
			continue
		}
		shiftCode := strings.TrimSpace(fmt.Sprint(valueOrZero(item["shift_code"])))
		var shift struct {
			ID           *int64
			ExternalCode *string `gorm:"column:external_code"`
			Start        *string `gorm:"column:work_hour_start"`
			End          *string `gorm:"column:work_hour_end"`
		}
		if shiftCode != "" && shiftCode != "<nil>" {
			_ = h.deps.DB.Raw(`SELECT id, external_code, work_hour_start, work_hour_end FROM spv_wp_shift
				WHERE work_base_id = ? AND record_type = 'shift' AND code = ? AND deleted_at IS NULL LIMIT 1`,
				body.WorkBaseID, shiftCode).Scan(&shift).Error
		}
		origStart, origEnd := normalizeTimeHHMM(derefStr(shift.Start)), normalizeTimeHHMM(derefStr(shift.End))
		dateObj, _ := time.Parse("2006-01-02", date)
		start, end, remapped := remapShift(derefStr(shift.ExternalCode), dateObj, origStart, origEnd)
		remappedInt := 0
		if remapped {
			remappedInt = 1
		}
		var existing struct {
			ID int64
		}
		_ = h.deps.DB.Raw(`SELECT id FROM spv_schedule_roster
			WHERE work_base_id = ? AND employee_id = ? AND date = ?`, body.WorkBaseID, empID, date).Scan(&existing).Error
		var emp struct {
			EmployeeCode *string `gorm:"column:employee_code"`
			Name         string  `gorm:"column:name"`
		}
		_ = h.deps.DB.Raw(`SELECT employee_code, name FROM spv_employee
			WHERE work_base_id = ? AND pay_period_id = ? AND employee_id = ? AND deleted_at IS NULL LIMIT 1`,
			body.WorkBaseID, body.PayPeriodID, empID).Scan(&emp).Error
		if existing.ID > 0 {
			if err := h.deps.DB.Exec(`UPDATE spv_schedule_roster SET shift_id = ?, shift_code = ?, external_code = ?,
				original_shift_code = ?, original_work_hour_start = NULLIF(?, ''), original_work_hour_end = NULLIF(?, ''),
				work_hour_start = NULLIF(?, ''), work_hour_end = NULLIF(?, ''), is_remapped = ?,
				is_hr_modified = 1, hr_modified_by = ?, hr_modified_at = NOW(), updated_at = NOW()
				WHERE id = ?`,
				shift.ID, shiftCode, derefStr(shift.ExternalCode), shiftCode, origStart, origEnd,
				start, end, remappedInt, actorID, existing.ID).Error; err != nil {
				continue
			}
			_ = h.writeAudit(nil, auditEntry{Request: r,
				WorkBaseID: body.WorkBaseID, PayPeriodID: &body.PayPeriodID, Actor: actor,
				Action: "UPDATE", Table: "spv_schedule_roster", RecordID: existing.ID,
				Source: "manual", NewValues: map[string]any{"employee_id": empID, "date": date, "shift_code": shiftCode},
			})
			updated++
			continue
		}
		u := newUUID()
		if err := h.deps.DB.Exec(`INSERT INTO spv_schedule_roster
			(uuid, work_base_id, pay_period_id, employee_id, employee_code, name, date,
			 shift_id, shift_code, external_code, original_shift_code, original_work_hour_start,
			 original_work_hour_end, work_hour_start, work_hour_end, is_remapped, source,
			 is_hr_modified, hr_modified_by, hr_modified_at, created_by, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''),
			 ?, 'hr', 1, ?, NOW(), ?, ?, NOW(), NOW())`,
			u, body.WorkBaseID, body.PayPeriodID, empID, emp.EmployeeCode, emp.Name, date,
			shift.ID, shiftCode, derefStr(shift.ExternalCode), shiftCode, origStart, origEnd, start, end,
			remappedInt, actorID, actorID, actorID).Error; err != nil {
			continue
		}
		var id int64
		_ = h.deps.DB.Raw(`SELECT id FROM spv_schedule_roster WHERE uuid = ?`, u).Scan(&id).Error
		_ = h.writeAudit(nil, auditEntry{Request: r,
			WorkBaseID: body.WorkBaseID, PayPeriodID: &body.PayPeriodID, Actor: actor,
			Action: "CREATE", Table: "spv_schedule_roster", RecordID: id, RecordUUID: u,
			Source: "manual", NewValues: map[string]any{"employee_id": empID, "date": date, "shift_code": shiftCode},
		})
		inserted++
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"inserted": inserted, "updated": updated}})
}

func parseRosterImportRows(rows [][]string) []map[string]string {
	out := []map[string]string{}
	for i, row := range rows {
		if i == 0 || len(row) < 3 {
			continue
		}
		nip, date, shift := strings.TrimSpace(row[0]), strings.TrimSpace(row[1]), strings.TrimSpace(row[2])
		if nip == "" || date == "" {
			continue
		}
		out = append(out, map[string]string{"nip": nip, "date": date, "shift_code": shift})
	}
	return out
}

func (h *handler) importRoster(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.FormValue("work_base_id"))
	if !ok {
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpx.Validation(w, map[string][]string{"file": {"File wajib diunggah."}})
		return
	}
	defer file.Close()
	f, err := excelize.OpenReader(file)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "File Excel tidak valid.")
		return
	}
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "File Excel kosong.")
		return
	}
	rows, _ := f.GetRows(sheets[0])
	data := parseRosterImportRows(rows)
	items := make([]map[string]any, 0, len(data))
	for _, row := range data {
		var emp struct {
			EmployeeID int64 `gorm:"column:employee_id"`
			PeriodID   int64 `gorm:"column:pay_period_id"`
		}
		if err := h.deps.DB.Raw(`SELECT employee_id, pay_period_id FROM spv_employee
			WHERE work_base_id = ? AND deleted_at IS NULL AND (nip = ? OR employee_code = ?)
			ORDER BY id DESC LIMIT 1`, wb.ID, row["nip"], row["nip"]).Scan(&emp).Error; err != nil || emp.EmployeeID == 0 {
			continue
		}
		items = append(items, map[string]any{
			"employee_id": emp.EmployeeID, "date": row["date"], "shift_code": row["shift_code"],
			"pay_period_id": emp.PeriodID,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"rows": items}})
}

func (h *handler) createWorkPattern(w http.ResponseWriter, r *http.Request) {
	h.saveWpShift(w, r, "work_pattern")
}

func (h *handler) listWorkPatterns(w http.ResponseWriter, r *http.Request) {
	h.listWpShift(w, r, "work_pattern")
}

func (h *handler) createShift(w http.ResponseWriter, r *http.Request) {
	h.saveWpShift(w, r, "shift")
}

func (h *handler) listShifts(w http.ResponseWriter, r *http.Request) {
	h.listWpShift(w, r, "shift")
}

func boolDefaultTrue(v any) bool {
	if v == nil {
		return true
	}
	return boolVal(v)
}
