package attendance

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/httpx"
)

const (
	auditBulkTidakLengkap = "tidak_lengkap"
	auditBulkPerhatian    = "perhatian"
	auditBulkOverHour     = "over_hour"
	auditBulkUnderHour    = "under_hour"

	auditBulkOverHourCeilingMinutes = 15 * 60
	auditBulkUnderHourFloorMinutes  = 6 * 60
)

var auditBulkActions = []string{
	auditBulkTidakLengkap, auditBulkPerhatian, auditBulkOverHour, auditBulkUnderHour,
}

type auditBulkChange struct {
	ID   int64
	Sets map[string]any
}

func auditBulkValidAction(action string) bool {
	for _, candidate := range auditBulkActions {
		if action == candidate {
			return true
		}
	}
	return false
}

func auditBulkLabel(action string) string {
	switch action {
	case auditBulkTidakLengkap:
		return "Tidak Lengkap"
	case auditBulkPerhatian:
		return "Perhatian"
	case auditBulkOverHour:
		return "Over Hour"
	case auditBulkUnderHour:
		return "Under Hour"
	}
	return ""
}

func auditBulkDescription(action string) string {
	switch action {
	case auditBulkTidakLengkap:
		return "Isi jam yang kosong dari jadwal (check-in/check-out), lalu review dihitung ulang."
	case auditBulkPerhatian:
		return "Absen di hari kerja (bukan Minggu, libur, izin, atau cuti) dijadikan lengkap."
	case auditBulkOverHour:
		return "Review Over Hour dengan durasi di bawah 15 jam dijadikan lengkap."
	case auditBulkUnderHour:
		return "Review Under Hour dengan durasi di atas 6 jam dijadikan lengkap."
	}
	return ""
}

func auditBulkDuration(p prepareRow) *int {
	return auditDurationMinutes(timeOrNil(p.CheckIn), timeOrNil(p.CheckOut))
}

// auditBulkSchedule returns the day's scheduled start/end for a row. The
// schedule stored on the prepare row wins; otherwise it falls back to the
// roster/shift the audit already loaded, because att_prepares.schedule_* is
// not populated for every synced period.
func auditBulkSchedule(p prepareRow, facts *auditFacts) (scheduleIn, scheduleOut *string) {
	if p.ScheduleIn.Valid && !zeroHour(&p.ScheduleIn.String) {
		v := p.ScheduleIn.String
		scheduleIn = &v
	}
	if p.ScheduleOut.Valid && !zeroHour(&p.ScheduleOut.String) {
		v := p.ScheduleOut.String
		scheduleOut = &v
	}
	if facts != nil {
		key := strconv.FormatInt(p.EmployeeID, 10) + "_" + p.Date
		if roster := facts.rosterMap[key]; roster != nil {
			if scheduleIn == nil {
				scheduleIn = roster.workStart()
			}
			if scheduleOut == nil {
				scheduleOut = roster.workEnd()
			}
		}
	}
	return scheduleIn, scheduleOut
}

// auditBulkFillTimes returns the datetime strings that fill whichever single
// side of check_in/check_out is missing, taken from the schedule. Rows with
// both sides present or both missing are not completed.
func auditBulkFillTimes(p prepareRow, facts *auditFacts) (checkIn, checkOut *string) {
	if p.CheckIn.Valid == p.CheckOut.Valid {
		return nil, nil
	}
	scheduleIn, scheduleOut := auditBulkSchedule(p, facts)
	if !p.CheckIn.Valid && scheduleIn != nil && !zeroHour(scheduleIn) {
		checkIn = combineDateTime(p.Date, *scheduleIn)
	}
	if !p.CheckOut.Valid && scheduleOut != nil && !zeroHour(scheduleOut) {
		checkOut = combineDateTime(p.Date, *scheduleOut)
	}
	return checkIn, checkOut
}

func auditBulkMatches(action string, p prepareRow, facts *auditFacts) bool {
	switch action {
	case auditBulkTidakLengkap:
		checkIn, checkOut := auditBulkFillTimes(p, facts)
		return checkIn != nil || checkOut != nil
	case auditBulkPerhatian:
		if strings.ToLower(strings.TrimSpace(p.Status)) != "absent" {
			return false
		}
		if p.ReviewStatus != "perhatian" || facts == nil {
			return false
		}
		if isSundayStr(p.Date) || facts.holidayDates[p.Date] {
			return false
		}
		empDate := strconv.FormatInt(p.EmployeeID, 10) + "_" + p.Date
		if roster := facts.rosterMap[empDate]; roster != nil && roster.IsSun {
			return false
		}
		empKey := strconv.FormatInt(p.EmployeeID, 10) + "|" + p.Date
		if _, onLeave := facts.leaveDayMap[empKey]; onLeave {
			return false
		}
		return true
	case auditBulkOverHour:
		if p.ReviewStatus != "over_hour" {
			return false
		}
		duration := auditBulkDuration(p)
		return duration != nil && *duration < auditBulkOverHourCeilingMinutes
	case auditBulkUnderHour:
		if p.ReviewStatus != "under_hour" {
			return false
		}
		duration := auditBulkDuration(p)
		return duration != nil && *duration > auditBulkUnderHourFloorMinutes
	}
	return false
}

func auditBulkPlan(h *handler, action string, rows []prepareRow, facts *auditFacts) []auditBulkChange {
	changes := make([]auditBulkChange, 0)
	for _, p := range rows {
		if p.IsLocked || !auditBulkMatches(action, p, facts) {
			continue
		}

		var sets map[string]any
		switch action {
		case auditBulkTidakLengkap:
			checkIn, checkOut := auditBulkFillTimes(p, facts)
			sets = map[string]any{}
			if checkIn != nil {
				p.CheckIn = bulkNullTime(*checkIn)
				sets["check_in"] = *checkIn
			}
			if checkOut != nil {
				p.CheckOut = bulkNullTime(*checkOut)
				sets["check_out"] = *checkOut
			}
			status, review := auditEvaluate(h.buildAuditContext(p, facts))
			sets["status"] = status
			sets["review_status"] = review
		default:
			sets = map[string]any{"review_status": "lengkap"}
		}

		changes = append(changes, auditBulkChange{ID: p.ID, Sets: sets})
	}
	return changes
}

func bulkNullTime(value string) sql.NullTime {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local)
	if err != nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t, Valid: true}
}

// ─── Lingkup audit (dipakai hasil audit dan aksi massal) ─────────────

type auditScope struct {
	WorkBaseID  int64
	PeriodID    int64
	StartDate   string
	EndDate     string
	EmployeeIDs []int64
	FilterStart string
	FilterEnd   string
}

// resolveAuditScope mirrors the scope derivation audit results has always used:
// the session payload when present, otherwise query parameters.
func (h *handler) resolveAuditScope(auditID string, q url.Values) (*auditScope, map[string][]string) {
	payload := h.auditPayload(auditID)

	var raw map[string]any
	if payload != nil {
		if s, ok := payload["scope"].(map[string]any); ok {
			raw = s
		}
	}
	if raw == nil {
		wb, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
		startDate := q.Get("start_date")
		endDate := q.Get("end_date")
		if wb == 0 || startDate == "" || endDate == "" {
			return nil, map[string][]string{"work_base_id": {"The work base id field is required."}}
		}
		var requested []int64
		for _, v := range q["employee_ids[]"] {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				requested = append(requested, n)
			}
		}
		raw = map[string]any{
			"work_base_id": wb,
			"period_id":    int64(0),
			"start_date":   startDate,
			"end_date":     endDate,
			"employee_ids": requested,
		}
	}

	wb := int64(toInt(raw["work_base_id"]))
	startDate := toString(raw["start_date"])
	endDate := toString(raw["end_date"])
	periodID := int64(toInt(raw["period_id"]))
	requested := toIntSlice(raw["employee_ids"])

	ids := h.employeeIDsInWorkBasePeriod(wb, startDate, endDate)
	if periodID > 0 {
		ids = intersectIDs(ids, h.employeeIDsInPeriodMembership(periodID, wb))
	}
	if len(requested) > 0 {
		ids = intersectIDs(ids, requested)
	}

	filterStart := q.Get("start_date")
	filterEnd := q.Get("end_date")
	if filterStart != "" && filterEnd != "" && filterEnd < filterStart {
		return nil, map[string][]string{"end_date": {"Tanggal akhir tidak boleh sebelum tanggal awal."}}
	}

	return &auditScope{
		WorkBaseID:  wb,
		PeriodID:    periodID,
		StartDate:   startDate,
		EndDate:     endDate,
		EmployeeIDs: ids,
		FilterStart: filterStart,
		FilterEnd:   filterEnd,
	}, nil
}

// ─── Aksi massal ─────────────────────────────────────────────────────

func (h *handler) auditBulkLoadRows(scope *auditScope, action string) ([]prepareRow, error) {
	if scope == nil || len(scope.EmployeeIDs) == 0 {
		return nil, nil
	}

	where := []string{
		"p.deleted_at IS NULL", "p.date >= ?", "p.date <= ?", "p.is_locked = 0", "p.employee_id IN ?",
	}
	args := []any{scope.StartDate, scope.EndDate, scope.EmployeeIDs}
	if scope.FilterStart != "" {
		where = append(where, "p.date >= ?")
		args = append(args, scope.FilterStart)
	}
	if scope.FilterEnd != "" {
		where = append(where, "p.date <= ?")
		args = append(args, scope.FilterEnd)
	}

	switch action {
	case auditBulkTidakLengkap:
		where = append(where,
			"((p.check_in IS NULL AND p.check_out IS NOT NULL) OR (p.check_in IS NOT NULL AND p.check_out IS NULL))")
	case auditBulkPerhatian:
		where = append(where, "p.review_status = ?", "p.status = ?")
		args = append(args, "perhatian", "absent")
	case auditBulkOverHour:
		where = append(where, "p.review_status = ?")
		args = append(args, "over_hour")
	case auditBulkUnderHour:
		where = append(where, "p.review_status = ?")
		args = append(args, "under_hour")
	default:
		return nil, nil
	}

	var rows []prepareRow
	if err := h.deps.DB.Raw(`SELECT `+
		prepareSelectColumns()+` FROM att_prepares p WHERE `+
		strings.Join(where, " AND ")+` ORDER BY p.date, p.employee_id, p.id`, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// applyAuditBulkChanges runs every change through update and stops at the
// first failure so a partial batch is never reported as complete.
func applyAuditBulkChanges(changes []auditBulkChange, update func(auditBulkChange) error) (int, error) {
	updated := 0
	for _, change := range changes {
		if err := update(change); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

func (h *handler) auditBulkApplyChanges(changes []auditBulkChange) (int, error) {
	updated := 0
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		n, err := applyAuditBulkChanges(changes, func(change auditBulkChange) error {
			return updatePreparedRow(tx, change.ID, change.Sets)
		})
		updated = n
		return err
	})
	return updated, err
}

func (h *handler) auditBulkExecute(scope *auditScope, action string, apply bool) (matched, updated int, err error) {
	if scope == nil || len(scope.EmployeeIDs) == 0 {
		return 0, 0, nil
	}
	rows, err := h.auditBulkLoadRows(scope, action)
	if err != nil {
		return 0, 0, err
	}
	facts := h.loadAuditFacts(scope.EmployeeIDs, scope.StartDate, scope.EndDate)
	changes := auditBulkPlan(h, action, rows, facts)
	matched = len(changes)
	if !apply {
		return matched, 0, nil
	}
	updated, err = h.auditBulkApplyChanges(changes)
	return matched, updated, err
}

func (h *handler) auditBulkPreview(w http.ResponseWriter, r *http.Request) {
	auditID := chi.URLParam(r, "auditId")
	q := r.URL.Query()
	action := q.Get("action")
	if !auditBulkValidAction(action) {
		httpx.Validation(w, map[string][]string{"action": {"The selected action is invalid."}})
		return
	}

	scope, errs := h.resolveAuditScope(auditID, q)
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}

	matched, _, err := h.auditBulkExecute(scope, action, false)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung baris yang cocok.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"action":      action,
		"label":       auditBulkLabel(action),
		"description": auditBulkDescription(action),
		"matched":     matched,
	})
}

func (h *handler) auditBulkApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action    string `json:"action"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"action": {"The action field is required."}})
		return
	}
	if !auditBulkValidAction(body.Action) {
		httpx.Validation(w, map[string][]string{"action": {"The selected action is invalid."}})
		return
	}

	scope, errs := h.resolveAuditScope(chi.URLParam(r, "auditId"), nil)
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}
	scope.FilterStart = body.StartDate
	scope.FilterEnd = body.EndDate
	if scope.FilterStart != "" && scope.FilterEnd != "" && scope.FilterEnd < scope.FilterStart {
		httpx.Validation(w, map[string][]string{"end_date": {"Tanggal akhir tidak boleh sebelum tanggal awal."}})
		return
	}

	matched, updated, err := h.auditBulkExecute(scope, body.Action, true)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menerapkan aksi. Tidak ada baris yang diubah.")
		return
	}
	message := fmt.Sprintf("Lengkapi %s selesai. %d baris diperbarui dari %d baris cocok.",
		auditBulkLabel(body.Action), updated, matched)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": message,
		"data":    httpx.H{"matched": matched, "updated": updated},
	})
}
