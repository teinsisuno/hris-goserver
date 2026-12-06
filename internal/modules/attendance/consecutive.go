package attendance

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

type consecutiveRow struct {
	ID         int64          `gorm:"column:id"`
	UUID       string         `gorm:"column:uuid"`
	EmployeeID int64          `gorm:"column:employee_id"`
	StartDate  string         `gorm:"column:start_date"`
	EndDate    string         `gorm:"column:end_date"`
	TotalDays  int            `gorm:"column:total_days"`
	Type       string         `gorm:"column:type"`
	Status     string         `gorm:"column:status"`
	Notes      sql.NullString `gorm:"column:notes"`
	CreatedAt  sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt  sql.NullTime   `gorm:"column:updated_at"`
}

func (h *handler) serializeConsecutive(c consecutiveRow, employee map[string]any) map[string]any {
	out := map[string]any{
		"id": c.ID, "uuid": c.UUID, "employee_id": c.EmployeeID,
		"start_date": c.StartDate, "end_date": c.EndDate, "total_days": c.TotalDays,
		"type": c.Type, "status": c.Status, "notes": nullableString(c.Notes),
		"created_at": nullableDateTime(c.CreatedAt), "updated_at": nullableDateTime(c.UpdatedAt),
	}
	if employee != nil {
		out["employee"] = employee
	}
	return out
}

func (h *handler) consecutiveList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	where := []string{"c.deleted_at IS NULL"}
	args := []any{}
	if s, e := q.Get("start_date"), q.Get("end_date"); s != "" && e != "" {
		where = append(where, `(c.start_date BETWEEN ? AND ? OR c.end_date BETWEEN ? AND ? OR (c.start_date <= ? AND c.end_date >= ?))`)
		args = append(args, s, e, s, e, s, e)
	}
	if v := q.Get("employee_id"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			where = append(where, "c.employee_id = ?")
			args = append(args, n)
		}
	}
	if v := q.Get("type"); v != "" {
		where = append(where, "c.type = ?")
		args = append(args, v)
	}
	if v := q.Get("min_days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			where = append(where, "c.total_days >= ?")
			args = append(args, n)
		}
	}
	base := "FROM att_consecutive_days c WHERE " + strings.Join(where, " AND ")

	var total int64
	h.deps.DB.Raw("SELECT COUNT(*) "+base, args...).Scan(&total)
	perPage := intQuery(r, "per_page", 50)
	if perPage < 1 {
		perPage = 50
	}
	page := intQuery(r, "page", 1)
	if page < 1 {
		page = 1
	}
	var rows []consecutiveRow
	listArgs := append(append([]any{}, args...), perPage, (page-1)*perPage)
	h.deps.DB.Raw(`SELECT c.id, c.uuid, c.employee_id, DATE_FORMAT(c.start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(c.end_date,'%Y-%m-%d') AS end_date, c.total_days, c.type, c.status,
		c.notes, c.created_at, c.updated_at `+base+` ORDER BY c.start_date DESC, c.employee_id
		LIMIT ? OFFSET ?`, listArgs...).Scan(&rows)

	empIDs := []int64{}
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
		data = append(data, h.serializeConsecutive(row, emp))
	}
	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	paginator := httpx.H{
		"current_page": page, "data": data, "from": nil, "last_page": lastPage,
		"per_page": perPage, "to": nil, "total": total,
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": paginator})
}

func (h *handler) consecutiveStore(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"employee_id": {"The employee id field is required."}})
		return
	}
	empID := int64(toInt(body["employee_id"]))
	start := toString(body["start_date"])
	end := toString(body["end_date"])
	typ := toString(body["type"])
	errors := map[string][]string{}
	if empID == 0 {
		errors["employee_id"] = []string{"The employee id field is required."}
	}
	if start == "" {
		errors["start_date"] = []string{"The start date field is required."}
	}
	if end == "" || end < start {
		errors["end_date"] = []string{"The end date field must be a date after or equal to start date."}
	}
	if typ != "worked" && typ != "absent" {
		errors["type"] = []string{"The selected type is invalid."}
	}
	if len(errors) == 0 {
		if !h.employeeExists(empID) {
			errors["employee_id"] = []string{"Karyawan tidak ditemukan."}
		} else if h.consecutiveOverlap(empID, typ, start, end, 0) {
			errors["start_date"] = []string{"Rentang consecutive day tumpang tindih dengan data lain."}
		}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	uid := currentUserID(r)
	days := daysInclusive(start, end)
	notes := nullableText(toString(body["notes"]))
	res := h.deps.DB.Exec(`INSERT INTO att_consecutive_days
		(uuid, employee_id, start_date, end_date, total_days, type, status, notes, created_by, updated_by, created_at, updated_at)
		VALUES (?,?,?,?,?,?, 'calculated', ?,?,?,NOW(),NOW())`,
		randomUUID(), empID, start, end, days, typ, notes, nullableID(uid), nullableID(uid))
	if res.Error != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan consecutive day.")
		return
	}
	var id int64
	h.deps.DB.Raw(`SELECT LAST_INSERT_ID()`).Scan(&id)
	h.syncConsecutivePrepares(empID, start, end, typ, true)

	row := h.loadConsecutive(id)
	var emp map[string]any
	if e, ok := h.employeesByIDs([]int64{empID})[empID]; ok {
		emp = employeeJSON(e)
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"success": true, "message": "Consecutive day berhasil ditambahkan.",
		"data": h.serializeConsecutive(row, emp),
	})
}

// consecutiveOverlap reports whether another non-deleted row overlaps the
// employee/type range. excludeID skips the row being updated.
func (h *handler) consecutiveOverlap(employeeID int64, typ, start, end string, excludeID int64) bool {
	q := `SELECT COUNT(*) FROM att_consecutive_days
		WHERE employee_id = ? AND type = ? AND deleted_at IS NULL
		  AND start_date <= ? AND end_date >= ?`
	args := []any{employeeID, typ, end, start}
	if excludeID > 0 {
		q += " AND id <> ?"
		args = append(args, excludeID)
	}
	var count int64
	h.deps.DB.Raw(q, args...).Scan(&count)
	return count > 0
}

func (h *handler) loadConsecutive(id int64) consecutiveRow {
	var rows []consecutiveRow
	h.deps.DB.Raw(`SELECT id, uuid, employee_id, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, total_days, type, status, notes,
		created_at, updated_at FROM att_consecutive_days WHERE id = ? AND deleted_at IS NULL`, id).Scan(&rows)
	if len(rows) == 0 {
		return consecutiveRow{}
	}
	return rows[0]
}

func (h *handler) consecutiveUpdate(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var existing consecutiveRow
	var rows []consecutiveRow
	h.deps.DB.Raw(`SELECT id, employee_id, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date FROM att_consecutive_days
		WHERE id = ? AND deleted_at IS NULL`, id).Scan(&rows)
	if len(rows) == 0 {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	existing = rows[0]

	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"start_date": {"The start date field is required."}})
		return
	}
	start := toString(body["start_date"])
	end := toString(body["end_date"])
	typ := toString(body["type"])
	errors := map[string][]string{}
	if start == "" {
		errors["start_date"] = []string{"The start date field is required."}
	}
	if end == "" || end < start {
		errors["end_date"] = []string{"The end date field must be a date after or equal to start date."}
	}
	if typ != "worked" && typ != "absent" {
		errors["type"] = []string{"The selected type is invalid."}
	}
	if len(errors) == 0 && h.consecutiveOverlap(existing.EmployeeID, typ, start, end, id) {
		errors["start_date"] = []string{"Rentang consecutive day tumpang tindih dengan data lain."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	uid := currentUserID(r)
	days := daysInclusive(start, end)
	notes := body["notes"]
	if notes == nil {
		notes = nullableString(existing.Notes)
	}
	h.deps.DB.Exec(`UPDATE att_consecutive_days SET start_date = ?, end_date = ?, total_days = ?,
		type = ?, notes = ?, updated_by = ?, updated_at = NOW() WHERE id = ?`,
		start, end, days, typ, notes, nullableID(uid), id)

	h.revertConsecutivePrepares(existing.EmployeeID, existing.StartDate, existing.EndDate)
	h.syncConsecutivePrepares(existing.EmployeeID, start, end, typ, true)

	row := h.loadConsecutive(id)
	var emp map[string]any
	if e, ok := h.employeesByIDs([]int64{row.EmployeeID})[row.EmployeeID]; ok {
		emp = employeeJSON(e)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true, "message": "Consecutive day berhasil diperbarui.",
		"data": h.serializeConsecutive(row, emp),
	})
}

func (h *handler) consecutiveDestroy(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	rows := h.loadConsecutive(id)
	if rows.ID == 0 {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	h.revertConsecutivePrepares(rows.EmployeeID, rows.StartDate, rows.EndDate)
	h.deps.DB.Exec(`UPDATE att_consecutive_days SET deleted_at = NOW() WHERE id = ?`, id)
	httpx.JSON(w, http.StatusOK, httpx.H{"success": true, "message": "Consecutive day berhasil dihapus."})
}

// syncConsecutivePrepares writes status + csf review for each date. Locked
// rows are never overwritten (documented attendance invariant).
func (h *handler) syncConsecutivePrepares(employeeID int64, start, end, typ string, skipLocked bool) {
	status := "absent"
	if typ == "worked" {
		status = "hadir"
	}
	for _, date := range datesBetween(start, end) {
		periodStart, periodEnd := h.calendarMonthBounds(date)
		var existing struct {
			ID       int64 `gorm:"column:id"`
			IsLocked bool  `gorm:"column:is_locked"`
		}
		err := h.deps.DB.Raw(`SELECT id, is_locked FROM att_prepares WHERE employee_id = ? AND date = ?
			AND deleted_at IS NULL LIMIT 1`, employeeID, date).Scan(&existing).Error
		if err == nil && existing.ID > 0 {
			if skipLocked && existing.IsLocked {
				continue
			}
			h.deps.DB.Exec(`UPDATE att_prepares SET status = ?, review_status = 'csf',
				periode_start = ?, periode_end = ?, updated_at = NOW() WHERE id = ?`,
				status, periodStart, periodEnd, existing.ID)
		} else {
			h.deps.DB.Exec(`INSERT INTO att_prepares
				(uuid, employee_id, date, periode_start, periode_end, status, review_status, notes, created_at, updated_at)
				VALUES (?,?,?,?,?,?, 'csf', NULL, NOW(), NOW())`,
				randomUUID(), employeeID, date, periodStart, periodEnd, status)
		}
	}
}

func (h *handler) calendarMonthBounds(date string) (string, string) {
	t, ok := parseDate(date)
	if !ok {
		return date, date
	}
	first := t.AddDate(0, 0, -t.Day()+1)
	return first.Format(dateLayout), first.AddDate(0, 1, -1).Format(dateLayout)
}

func (h *handler) revertConsecutivePrepares(employeeID int64, start, end string) {
	h.deps.DB.Exec(`UPDATE att_prepares SET review_status = 'cek', updated_at = NOW()
		WHERE employee_id = ? AND date BETWEEN ? AND ? AND review_status = 'csf' AND deleted_at IS NULL`,
		employeeID, start, end)
}
