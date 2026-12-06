package attendance

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

func randomUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	dst := make([]byte, 36)
	hex.Encode(dst[0:8], b[0:4])
	dst[8] = '-'
	hex.Encode(dst[9:13], b[4:6])
	dst[13] = '-'
	hex.Encode(dst[14:18], b[6:8])
	dst[18] = '-'
	hex.Encode(dst[19:23], b[8:10])
	dst[23] = '-'
	hex.Encode(dst[24:36], b[10:16])
	return string(dst)
}

func currentUserID(r *http.Request) int64 {
	if u := auth.UserFrom(r.Context()); u != nil {
		return u.ID
	}
	return 0
}

// ─── Prepare row projection ──────────────────────────────────────────

type prepareRow struct {
	ID            int64          `gorm:"column:id"`
	UUID          sql.NullString `gorm:"column:uuid"`
	EmployeeID    int64          `gorm:"column:employee_id"`
	Date          string         `gorm:"column:date"`
	PeriodeStart  sql.NullString `gorm:"column:periode_start"`
	PeriodeEnd    sql.NullString `gorm:"column:periode_end"`
	CheckIn       sql.NullTime   `gorm:"column:check_in"`
	CheckOut      sql.NullTime   `gorm:"column:check_out"`
	ScheduleIn    sql.NullString `gorm:"column:schedule_in"`
	ScheduleOut   sql.NullString `gorm:"column:schedule_out"`
	LM            int            `gorm:"column:lm"`
	LMCount       int            `gorm:"column:lm_count"`
	Overtime      int            `gorm:"column:overtime"`
	OvertimeCount int            `gorm:"column:overtime_count"`
	LateMinutes   int            `gorm:"column:late_minutes"`
	HariKerja     float64        `gorm:"column:hari_kerja"`
	Status        string         `gorm:"column:status"`
	ReviewStatus  string         `gorm:"column:review_status"`
	IsLocked      bool           `gorm:"column:is_locked"`
	LockedAt      sql.NullTime   `gorm:"column:locked_at"`
	LockedBy      sql.NullInt64  `gorm:"column:locked_by"`
	Notes         sql.NullString `gorm:"column:notes"`
	CreatedAt     sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt     sql.NullTime   `gorm:"column:updated_at"`
}

func prepareSelectColumns() string {
	return `id, uuid, employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		DATE_FORMAT(periode_start,'%Y-%m-%d') AS periode_start,
		DATE_FORMAT(periode_end,'%Y-%m-%d') AS periode_end,
		check_in, check_out,
		TIME_FORMAT(schedule_in,'%H:%i:%s') AS schedule_in,
		TIME_FORMAT(schedule_out,'%H:%i:%s') AS schedule_out,
		lm, lm_count, overtime, overtime_count, late_minutes, hari_kerja,
		status, review_status, is_locked, locked_at, locked_by, notes, created_at, updated_at`
}

// allowedHariKerja are the only work-day portions a prepare row may carry.
func allowedHariKerja(v float64) bool {
	return v == 1 || v == 0.75 || v == 0.5
}

func statusLabelFor(h *handler, status string) string {
	if name, ok := h.leaveTypeName(status); ok {
		return name
	}
	switch status {
	case "hadir":
		return "Hadir"
	case "absent":
		return "Absen"
	case "libur":
		return "Libur"
	case "off":
		return "Off"
	case "lembur":
		return "Lembur"
	}
	if status == "" {
		return ""
	}
	return strings.ToUpper(status[:1]) + status[1:]
}

func statusBadgeFor(h *handler, status string) string {
	if _, ok := h.leaveTypeName(status); ok {
		return "bg-blue-100 text-blue-800"
	}
	switch status {
	case "hadir":
		return "bg-green-100 text-green-800"
	case "absent":
		return "bg-red-100 text-red-800"
	case "libur":
		return "bg-gray-100 text-gray-800"
	case "off":
		return "bg-gray-200 text-gray-500"
	case "lembur":
		return "bg-amber-100 text-amber-800"
	}
	return "bg-gray-100 text-gray-800"
}

func reviewLabelFor(review string) string {
	switch review {
	case "cek":
		return "Cek"
	case "perhatian":
		return "Perhatian"
	case "lengkap":
		return "Lengkap"
	case "csf":
		return "CSF"
	case "tidak_lengkap":
		return "Tidak Lengkap"
	case "under_hour":
		return "Under Hour"
	case "over_hour":
		return "Over Hour"
	}
	if review == "" {
		return ""
	}
	return strings.ToUpper(review[:1]) + review[1:]
}

func reviewBadgeFor(review string) string {
	switch review {
	case "cek":
		return "bg-yellow-100 text-yellow-800"
	case "perhatian":
		return "bg-orange-100 text-orange-800"
	case "lengkap":
		return "bg-green-100 text-green-800"
	case "csf":
		return "bg-blue-100 text-blue-800"
	case "tidak_lengkap":
		return "bg-yellow-100 text-yellow-800"
	case "under_hour":
		return "bg-orange-100 text-orange-800"
	case "over_hour":
		return "bg-red-100 text-red-800"
	}
	return "bg-gray-100 text-gray-800"
}

func (h *handler) serializePrepare(p prepareRow, employee map[string]any) map[string]any {
	out := map[string]any{
		"id":                        p.ID,
		"uuid":                      nullableString(p.UUID),
		"employee_id":               p.EmployeeID,
		"date":                      p.Date,
		"periode_start":             nullableString(p.PeriodeStart),
		"periode_end":               nullableString(p.PeriodeEnd),
		"check_in":                  nullableDateTime(p.CheckIn),
		"check_out":                 nullableDateTime(p.CheckOut),
		"schedule_in":               formatTimeHM(p.ScheduleIn),
		"schedule_out":              formatTimeHM(p.ScheduleOut),
		"lm":                        p.LM,
		"lm_count":                  p.LMCount,
		"overtime":                  p.Overtime,
		"overtime_count":            p.OvertimeCount,
		"late_minutes":              p.LateMinutes,
		"hari_kerja":                p.HariKerja,
		"status":                    p.Status,
		"review_status":             p.ReviewStatus,
		"is_locked":                 p.IsLocked,
		"locked_at":                 nullableDateTime(p.LockedAt),
		"locked_by":                 nullableInt(p.LockedBy),
		"notes":                     nullableString(p.Notes),
		"created_at":                nullableDateTime(p.CreatedAt),
		"updated_at":                nullableDateTime(p.UpdatedAt),
		"status_label":              statusLabelFor(h, p.Status),
		"status_badge_class":        statusBadgeFor(h, p.Status),
		"review_status_label":       reviewLabelFor(p.ReviewStatus),
		"review_status_badge_class": reviewBadgeFor(p.ReviewStatus),
	}
	if employee != nil {
		out["employee"] = employee
	}
	return out
}

func (h *handler) loadPrepare(id int64) (*prepareRow, error) {
	var rows []prepareRow
	err := h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares WHERE id = ? AND deleted_at IS NULL`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("not found")
	}
	return &rows[0], nil
}

func combineDateTime(date, value string) *string {
	value = strings.TrimSpace(value)
	if value == "" || value == "null" {
		return nil
	}
	// A full datetime keeps its time component.
	if strings.Contains(value, "T") {
		value = strings.Replace(value, "T", " ", 1)
	}
	if len(value) > 10 && strings.Contains(value, " ") {
		parts := strings.Fields(value)
		if len(parts) >= 2 {
			d := parts[0]
			if _, ok := parseDate(d); ok {
				date = d
			}
			value = parts[1]
		}
	}
	value = strings.TrimSpace(value)
	// HH:MM / HH:MM:SS
	if len(value) == 5 {
		value += ":00"
	}
	s := date + " " + value
	if _, err := parseDateTime(s); err != nil {
		return nil
	}
	return &s
}

func parseDateTime(s string) (string, error) {
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if _, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return s, nil
		}
	}
	return "", fmt.Errorf("invalid datetime %q", s)
}

// ─── GET /attendance/prepare/list ────────────────────────────────────

func (h *handler) prepareList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	startDate := q.Get("start_date")
	if startDate == "" {
		startDate = monthStart()
	}
	endDate := q.Get("end_date")
	if endDate == "" {
		endDate = monthEnd()
	}
	perPage := intQuery(r, "per_page", 50)
	page := intQuery(r, "page", 1)
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 50
	}

	where := []string{"p.deleted_at IS NULL", "p.date >= ?", "p.date <= ?"}
	args := []any{startDate, endDate}

	if v := q.Get("employee_id"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			where = append(where, "p.employee_id = ?")
			args = append(args, n)
		}
	}
	if v := q.Get("status"); v != "" {
		where = append(where, "p.status = ?")
		args = append(args, v)
	}
	if v := q.Get("review_status"); v != "" {
		where = append(where, "p.review_status = ?")
		args = append(args, v)
	}
	if v, ok := q["is_locked"]; ok && len(v) > 0 && v[0] != "" {
		lock := v[0] == "1" || v[0] == "true"
		where = append(where, "p.is_locked = ?")
		if lock {
			args = append(args, 1)
		} else {
			args = append(args, 0)
		}
	}
	periodID, ok := h.queryPeriodID(w, q.Get("period_id"))
	if !ok {
		return
	}
	var workBaseID int64
	if v := q.Get("work_base_id"); v != "" {
		if wb, err := strconv.ParseInt(v, 10, 64); err == nil && wb > 0 {
			workBaseID = wb
		}
	}
	if pred, pargs := preparePeriodScope(periodID, workBaseID); pred != "" {
		where = append(where, pred)
		args = append(args, pargs...)
	} else if workBaseID > 0 {
		where = append(where, `EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = p.employee_id AND wh.deleted_at IS NULL
			  AND wh.work_base_id = ? AND wh.start_date <= ?
			  AND (wh.end_date IS NULL OR wh.end_date >= ?))`)
		args = append(args, workBaseID, endDate, startDate)
	}
	if codes := q["group_codes[]"]; len(codes) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(codes)), ",")
		where = append(where, fmt.Sprintf(`EXISTS (SELECT 1 FROM employee_group_members gm
			JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
			WHERE gm.employee_id = p.employee_id AND gm.deleted_at IS NULL AND g.code IN (%s))`, placeholders))
		for _, c := range codes {
			args = append(args, c)
		}
	}
	if b := q.Get("incomplete_only"); b == "1" || b == "true" {
		where = append(where, "(p.check_in IS NULL OR p.check_out IS NULL)")
	}

	base := "FROM att_prepares p WHERE " + strings.Join(where, " AND ")

	var total int64
	h.deps.DB.Raw("SELECT COUNT(*) "+base, args...).Scan(&total)

	rows := h.queryPrepareRows(base, args, page, perPage)

	empIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		empIDs = append(empIDs, row.EmployeeID)
	}
	emps := h.employeesByIDs(empIDs)

	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		var emp map[string]any
		if e, ok := emps[row.EmployeeID]; ok {
			emp = employeeJSON(e)
		}
		data = append(data, h.serializePrepare(row, emp))
	}

	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	paginator := httpx.H{
		"current_page":   page,
		"data":           data,
		"first_page_url": "",
		"from":           nil,
		"last_page":      lastPage,
		"last_page_url":  "",
		"links":          []any{},
		"next_page_url":  nil,
		"path":           "",
		"per_page":       perPage,
		"prev_page_url":  nil,
		"to":             nil,
		"total":          total,
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": paginator,
		"meta": httpx.H{
			"current_page": page,
			"last_page":    lastPage,
			"total":        total,
		},
	})
}

func (h *handler) queryPrepareRows(base string, args []any, page, perPage int) []prepareRow {
	var rows []prepareRow
	sel := `p.id, p.uuid, p.employee_id, DATE_FORMAT(p.date,'%Y-%m-%d') AS date,
		DATE_FORMAT(p.periode_start,'%Y-%m-%d') AS periode_start,
		DATE_FORMAT(p.periode_end,'%Y-%m-%d') AS periode_end,
		p.check_in, p.check_out,
		TIME_FORMAT(p.schedule_in,'%H:%i:%s') AS schedule_in,
		TIME_FORMAT(p.schedule_out,'%H:%i:%s') AS schedule_out,
		p.lm, p.lm_count, p.overtime, p.overtime_count, p.late_minutes, p.hari_kerja,
		p.status, p.review_status, p.is_locked, p.locked_at, p.locked_by,
		p.notes, p.created_at, p.updated_at`
	listArgs := append(append([]any{}, args...), perPage, (page-1)*perPage)
	h.deps.DB.Raw("SELECT "+sel+" "+base+" ORDER BY p.date, p.employee_id LIMIT ? OFFSET ?", listArgs...).Scan(&rows)
	return rows
}

func intQuery(r *http.Request, key string, fallback int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

// preparePeriodScope returns the membership predicate for a payroll period.
// When it returns a non-empty predicate the caller must skip the
// work-history work-base predicate; membership already carries the work base.
func preparePeriodScope(periodID, workBaseID int64) (string, []any) {
	if periodID <= 0 {
		return "", nil
	}
	pred := `EXISTS (SELECT 1 FROM employee_period_members m
		WHERE m.employee_id = p.employee_id AND m.pay_period_id = ?`
	args := []any{periodID}
	if workBaseID > 0 {
		pred += " AND m.work_base_id = ?"
		args = append(args, workBaseID)
	}
	return pred + ")", args
}

// queryPeriodID parses and validates the optional period_id query parameter.
// ok=false means the caller already wrote a 422 response.
func (h *handler) queryPeriodID(w http.ResponseWriter, raw string) (periodID int64, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 || h.periodBounds(n) == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return 0, false
	}
	return n, true
}

// ─── GET /attendance/prepare/stats ───────────────────────────────────

func (h *handler) prepareStats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	startDate := q.Get("start_date")
	if startDate == "" {
		startDate = monthStart()
	}
	endDate := q.Get("end_date")
	if endDate == "" {
		endDate = monthEnd()
	}

	where := []string{"p.deleted_at IS NULL", "p.date >= ?", "p.date <= ?"}
	args := []any{startDate, endDate}

	periodID, ok := h.queryPeriodID(w, q.Get("period_id"))
	if !ok {
		return
	}
	var workBaseID int64
	if v := q.Get("work_base_id"); v != "" {
		if wb, err := strconv.ParseInt(v, 10, 64); err == nil && wb > 0 {
			workBaseID = wb
		}
	}
	if pred, pargs := preparePeriodScope(periodID, workBaseID); pred != "" {
		where = append(where, pred)
		args = append(args, pargs...)
	} else if workBaseID > 0 {
		where = append(where, `EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = p.employee_id AND wh.deleted_at IS NULL
			  AND wh.work_base_id = ? AND wh.start_date <= ?
			  AND (wh.end_date IS NULL OR wh.end_date >= ?))`)
		args = append(args, workBaseID, endDate, startDate)
	}
	if codes := q["group_codes[]"]; len(codes) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(codes)), ",")
		where = append(where, fmt.Sprintf(`EXISTS (SELECT 1 FROM employee_group_members gm
			JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
			WHERE gm.employee_id = p.employee_id AND gm.deleted_at IS NULL AND g.code IN (%s))`, placeholders))
		for _, c := range codes {
			args = append(args, c)
		}
	}
	base := "FROM att_prepares p WHERE " + strings.Join(where, " AND ")

	countWhere := func(extra string, extraArgs ...any) int64 {
		var n int64
		a := append(append([]any{}, args...), extraArgs...)
		h.deps.DB.Raw("SELECT COUNT(*) "+base+" AND "+extra, a...).Scan(&n)
		return n
	}

	var leaveCodes []string
	h.deps.DB.Raw(`SELECT LOWER(code) FROM leave_types WHERE is_active = 1 AND deleted_at IS NULL`).Scan(&leaveCodes)
	if leaveCodes == nil {
		leaveCodes = []string{}
	}

	stats := map[string]any{
		"total":   countWhere("1=1"),
		"hadir":   countWhere("p.status IN ('hadir','lembur')"),
		"absent":  countWhere("p.status = 'absent'"),
		"libur":   countWhere("p.status = 'libur'"),
		"off":     countWhere("p.status = 'off'"),
		"leave":   countWhere(inClause("p.status", len(leaveCodes)), stringsToAny(leaveCodes)...),
		"cek":     countWhere("p.review_status = 'cek'"),
		"lengkap": countWhere("p.review_status = 'lengkap'"),
		"locked":  countWhere("p.is_locked = 1"),
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": stats})
}

func inClause(col string, n int) string {
	if n == 0 {
		return "1=0"
	}
	return col + " IN (" + strings.TrimSuffix(strings.Repeat("?,", n), ",") + ")"
}

func stringsToAny(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

// ─── POST /attendance/prepare/lock ───────────────────────────────────

func (h *handler) prepareLock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs  []any `json:"ids"`
		Lock *bool `json:"lock"`
	}
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"ids": {"The ids field is required."}})
		return
	}
	if len(body.IDs) == 0 {
		httpx.Validation(w, map[string][]string{"ids": {"The ids field is required."}})
		return
	}
	if body.Lock == nil {
		httpx.Validation(w, map[string][]string{"lock": {"The lock field is required."}})
		return
	}
	uid := currentUserID(r)
	var updated int64
	for _, raw := range body.IDs {
		id := int64(toInt(raw))
		if id == 0 {
			continue
		}
		if *body.Lock {
			res := h.deps.DB.Exec(`UPDATE att_prepares SET is_locked = 1, locked_at = NOW(), locked_by = ?, updated_at = NOW()
				WHERE id = ? AND deleted_at IS NULL`, uid, id)
			updated += res.RowsAffected
		} else {
			res := h.deps.DB.Exec(`UPDATE att_prepares SET is_locked = 0, locked_at = NULL, locked_by = NULL, updated_at = NOW()
				WHERE id = ? AND deleted_at IS NULL`, id)
			updated += res.RowsAffected
		}
	}
	label := "Unlock"
	if *body.Lock {
		label = "Lock"
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": fmt.Sprintf("%s selesai. %d record.", label, updated),
		"data":    httpx.H{"updated": updated},
	})
}

// ─── POST /attendance/prepare/lengkapi ───────────────────────────────

func (h *handler) prepareLengkapi(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Records []map[string]any `json:"records"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Records == nil {
		httpx.Validation(w, map[string][]string{"records": {"The records field is required."}})
		return
	}
	validationErrors := map[string][]string{}
	for i, item := range body.Records {
		v, ok := item["hari_kerja"]
		if !ok || v == nil || toString(v) == "" {
			continue
		}
		if !allowedHariKerja(toFloat(v)) {
			validationErrors[fmt.Sprintf("records.%d.hari_kerja", i)] =
				[]string{"The hari kerja must be one of 1, 0.75, 0.5."}
		}
	}
	if len(validationErrors) > 0 {
		httpx.Validation(w, validationErrors)
		return
	}

	// Resolve and validate every row before writing anything, so one invalid
	// employee/date cannot leave a partially applied batch.
	for i, item := range body.Records {
		prefix := fmt.Sprintf("records.%d", i)
		id := int64(toInt(item["id"]))
		var current *prepareRow
		if id > 0 {
			loaded, err := h.loadPrepare(id)
			if err != nil || loaded == nil {
				validationErrors[prefix+".id"] = []string{"Record kehadiran tidak ditemukan."}
				continue
			}
			current = loaded
		}
		empID := int64(toInt(item["employee_id"]))
		date := toString(item["date"])
		if current != nil {
			empID = current.EmployeeID
			date = current.Date
		}
		if empID == 0 {
			validationErrors[prefix+".employee_id"] = []string{"The employee id field is required."}
		} else if !h.employeeExists(empID) {
			validationErrors[prefix+".employee_id"] = []string{"Karyawan tidak ditemukan."}
		}
		if date == "" {
			validationErrors[prefix+".date"] = []string{"The date field is required."}
		}
		if empID > 0 && date != "" {
			periodID, _, ok := h.periodForDate(date)
			if !ok {
				validationErrors[prefix+".date"] = []string{"Tanggal tidak berada dalam periode gaji."}
			} else {
				if !h.employeeInPeriodWorkBase(empID, periodID, 0) {
					validationErrors[prefix+".employee_id"] = []string{"Karyawan bukan anggota periode pada tanggal tersebut."}
				}
				if h.payrollLocked(periodID, 0, []int64{empID}) {
					validationErrors[prefix+".date"] = []string{"Payroll periode ini sudah dikunci."}
				}
			}
		}
		if current != nil && current.IsLocked {
			validationErrors[prefix+".id"] = []string{"Record kehadiran terkunci."}
		}
		if status := toString(item["status"]); status != "" && !h.allowedStatus(status) {
			validationErrors[prefix+".status"] = []string{"Status kehadiran tidak valid."}
		}
		if review := toString(item["review_status"]); review != "" && !validReviewStatus(review) {
			validationErrors[prefix+".review_status"] = []string{"Review status tidak valid."}
		}
	}
	if len(validationErrors) > 0 {
		httpx.Validation(w, validationErrors)
		return
	}

	uid := currentUserID(r)
	updated, created := 0, 0
	errs := []string{}

	for _, item := range body.Records {
		id := int64(toInt(item["id"]))
		var current *prepareRow
		isNew := false
		if id > 0 {
			current, _ = h.loadPrepare(id)
		} else {
			empID := int64(toInt(item["employee_id"]))
			date := toString(item["date"])
			if empID == 0 || date == "" {
				continue
			}
			var rows []prepareRow
			h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
				WHERE employee_id = ? AND date = ? AND deleted_at IS NULL LIMIT 1`, empID, date).Scan(&rows)
			if len(rows) > 0 {
				current = &rows[0]
			} else {
				isNew = true
				current = &prepareRow{EmployeeID: empID, Date: date, Status: "absent", ReviewStatus: "cek"}
			}
		}
		if current == nil {
			continue
		}
		if current.ID > 0 && current.IsLocked {
			continue
		}

		sets := map[string]any{}
		if v, ok := item["check_in"]; ok {
			if s := combineDateTime(current.Date, toString(v)); s != nil {
				sets["check_in"] = *s
			} else {
				sets["check_in"] = nil
			}
		}
		if v, ok := item["check_out"]; ok {
			if s := combineDateTime(current.Date, toString(v)); s != nil {
				sets["check_out"] = *s
			} else {
				sets["check_out"] = nil
			}
		}
		if v, ok := item["status"]; ok && v != nil {
			sets["status"] = toString(v)
		}
		if v, ok := item["overtime"]; ok && v != nil {
			sets["overtime"] = toInt(v)
		}
		if v, ok := item["lm"]; ok && v != nil {
			sets["lm"] = toInt(v)
		}
		if v, ok := item["overtime_count"]; ok && v != nil {
			sets["overtime_count"] = toInt(v)
		}
		if v, ok := item["lm_count"]; ok && v != nil {
			sets["lm_count"] = toInt(v)
		}
		if v, ok := item["hari_kerja"]; ok && v != nil && toString(v) != "" {
			sets["hari_kerja"] = toFloat(v)
		}
		if v, ok := item["notes"]; ok {
			if v == nil || toString(v) == "" {
				sets["notes"] = nil
			} else {
				sets["notes"] = toString(v)
			}
		} else if note := item["notes"]; note != nil && toString(note) != "" {
			prefix := ""
			if current.Notes.Valid && current.Notes.String != "" {
				prefix = current.Notes.String + "\n"
			}
			sets["notes"] = prefix + fmt.Sprintf("Dilengkapi oleh: #%d", uid)
		}

		if len(sets) == 0 {
			continue
		}

		status := current.Status
		if v, ok := sets["status"]; ok {
			status = toString(v)
		}
		review := ""
		if v, ok := item["review_status"]; ok && v != nil && toString(v) != "" {
			review = toString(v)
		} else {
			review = h.reviewForPrepare(current.EmployeeID, current.Date, status)
		}
		sets["review_status"] = review

		if isNew {
			h.insertPreparedRow(current.EmployeeID, current.Date, sets)
			created++
		} else {
			h.updatePreparedRow(current.ID, sets)
			updated++
		}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": fmt.Sprintf("Lengkapi selesai. %d update, %d baru.", updated, created),
		"data":    httpx.H{"updated": updated, "created": created, "errors": errs},
	})
}

func (h *handler) insertPreparedRow(employeeID int64, date string, sets map[string]any) {
	ps, pe := h.periodBoundsFor(date)
	cols := []string{"uuid", "employee_id", "date", "periode_start", "periode_end", "created_at", "updated_at"}
	vals := []any{randomUUID(), employeeID, date, ps, pe, nowString(), nowString()}
	for k, v := range sets {
		cols = append(cols, k)
		vals = append(vals, v)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")
	h.deps.DB.Exec("INSERT INTO att_prepares ("+strings.Join(cols, ",")+") VALUES ("+placeholders+")", vals...)
}

func (h *handler) updatePreparedRow(id int64, sets map[string]any) {
	_ = updatePreparedRow(h.deps.DB, id, sets)
}

// updatePreparedRow writes sets through db so callers can run it inside a
// transaction and observe failures.
func updatePreparedRow(db *gorm.DB, id int64, sets map[string]any) error {
	if len(sets) == 0 {
		return nil
	}
	keys := make([]string, 0, len(sets))
	for k := range sets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	clauses := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys)+1)
	for _, k := range keys {
		clauses = append(clauses, k+" = ?")
		args = append(args, sets[k])
	}
	args = append(args, id)
	return db.Exec("UPDATE att_prepares SET "+strings.Join(clauses, ", ")+", updated_at = NOW() WHERE id = ?", args...).Error
}

func nowString() string { return time.Now().Format("2006-01-02 15:04:05") }

func (h *handler) periodBoundsFor(date string) (string, string) {
	var row struct {
		Start sql.NullString `gorm:"column:start_date"`
		End   sql.NullString `gorm:"column:end_date"`
	}
	h.deps.DB.Raw(`SELECT DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date
		FROM pay_periods WHERE start_date <= ? AND end_date >= ? AND deleted_at IS NULL
		ORDER BY start_date LIMIT 1`, date, date).Scan(&row)
	if row.Start.Valid && row.End.Valid {
		return row.Start.String, row.End.String
	}
	t, _ := parseDate(date)
	return t.Format("2006-01") + "-01", t.AddDate(0, 1, -1).Format(dateLayout)
}

// ─── POST /attendance/prepare/manual-overtime ────────────────────────

func (h *handler) prepareManualOvertime(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"id": {"The id field is required."}})
		return
	}
	id := int64(toInt(body["id"]))
	wb := int64(toInt(body["work_base_id"]))
	if id == 0 {
		httpx.Validation(w, map[string][]string{"id": {"The id field is required."}})
		return
	}
	if wb == 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}

	hasLM := body["lm"] != nil
	hasOT := body["overtime"] != nil
	if !hasLM && !hasOT {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"success": false, "message": "Isi LM atau Lembur (menit) yang akan diubah.",
		})
		return
	}

	p, err := h.loadPrepare(id)
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	periodID, _, ok := h.periodForDate(p.Date)
	if !ok || !h.employeeInPeriodWorkBase(p.EmployeeID, periodID, wb) {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"success": false,
			"message": "Karyawan record ini tidak berada di Karyawan Periode pada work base dan tanggal tersebut.",
		})
		return
	}
	if p.IsLocked {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"success": false,
			"message": "Record absensi terkunci. Buka kunci terlebih dahulu sebelum mengubah LM/Lembur.",
		})
		return
	}
	if h.rejectPayrollLocked(w, periodID, wb, []int64{p.EmployeeID}) {
		return
	}

	roster := pickRoster(h.rostersInRange([]int64{p.EmployeeID}, p.Date, p.Date))
	isHoliday := h.holidaySet(p.Date, p.Date)[p.Date]
	isSunday := isSundayStr(p.Date)
	isSaturday := isSaturdayStr(p.Date)
	if roster != nil {
		isSunday = isSunday || roster.IsSun
		isSaturday = isSaturday || roster.IsSat
		isHoliday = isHoliday || roster.IsHoliday
	}
	patternType := ""
	var wpID *int64
	if roster != nil {
		patternType = roster.pattern()
		if roster.WorkPatternID.Valid {
			v := roster.WorkPatternID.Int64
			wpID = &v
		}
	}

	minutes := 0
	if hasLM {
		minutes = toInt(body["lm"])
	} else {
		minutes = toInt(body["overtime"])
	}
	if minutes < 0 || minutes > 24*60 {
		httpx.Validation(w, map[string][]string{
			"lm": {"Nilai LM/Lembur harus antara 0 dan 1440 menit."},
		})
		return
	}
	calc := h.calculateManual(minutes, wpID, isHoliday, isSunday, isSaturday, patternType)

	h.updatePreparedRow(id, map[string]any{
		"lm": calc.LM, "lm_count": calc.LMCount,
		"overtime": calc.Overtime, "overtime_count": calc.OvertimeCount,
	})

	fresh, _ := h.loadPrepare(id)
	var emp map[string]any
	if e, ok := h.employeesByIDs([]int64{p.EmployeeID})[p.EmployeeID]; ok {
		emp = employeeJSON(e)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": "LM/Lembur berhasil diperbarui.",
		"data":    h.serializePrepare(*fresh, emp),
	})
}

func containsID(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// ─── GET /attendance/prepare/employee-groups ─────────────────────────

func (h *handler) prepareEmployeeGroups(w http.ResponseWriter, _ *http.Request) {
	groups := map[string][]string{}

	masters := map[string][]string{}
	var memberRows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
	}
	// Baris group tanpa work_base_id adalah penugasan dari papan penempatan;
	// work base karyawan dibaca dari penempatan/keanggotaan periode, bukan
	// dari baris group ini.
	h.deps.DB.Raw(`SELECT gm.employee_id, g.code FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE gm.deleted_at IS NULL`).Scan(&memberRows)
	seen := map[string]map[string]bool{}
	for _, row := range memberRows {
		key := strconv.FormatInt(row.EmployeeID, 10)
		if seen[key] == nil {
			seen[key] = map[string]bool{}
		}
		if row.Code != "" && !seen[key][row.Code] {
			seen[key][row.Code] = true
			masters[key] = append(masters[key], row.Code)
		}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"groups": groups, "masters": masters})
}
