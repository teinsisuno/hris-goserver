package schedule

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hris/internal/auth"
	"hris/internal/httpx"

	"gorm.io/gorm"
)

// ---------- responses ----------

func success(w http.ResponseWriter, message string, data any) {
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": message,
		"data":    data,
	})
}

func successNoData(w http.ResponseWriter, message string) {
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": message,
	})
}

func notFound(w http.ResponseWriter) {
	httpx.Err(w, http.StatusNotFound, "Resource not found.")
}

// vErrors collects Laravel-style validation messages keyed by field.
type vErrors map[string][]string

func (v vErrors) add(field, msg string) { v[field] = append(v[field], msg) }
func (v vErrors) empty() bool           { return len(v) == 0 }

func (v vErrors) respond(w http.ResponseWriter) bool {
	if v.empty() {
		return false
	}
	httpx.Validation(w, v)
	return true
}

// ---------- request decoding ----------

func readJSON(r *http.Request) (map[string]any, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func present(m map[string]any, key string) bool {
	v, ok := m[key]
	return ok && v != nil
}

func asString(v any) (string, bool) {
	switch t := v.(type) {
	case string:
		return t, true
	case json.Number:
		return t.String(), true
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), true
	case int:
		return strconv.Itoa(t), true
	case int64:
		return strconv.FormatInt(t, 10), true
	case bool:
		return strconv.FormatBool(t), true
	}
	return "", false
}

func asInt(v any) (int64, bool) {
	switch t := v.(type) {
	case json.Number:
		n, err := t.Int64()
		if err == nil {
			return n, true
		}
		f, err := t.Float64()
		if err == nil {
			return int64(f), true
		}
	case float64:
		return int64(t), true
	case int:
		return int64(t), true
	case int64:
		return t, true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		if err == nil {
			return n, true
		}
	}
	return 0, false
}

func asBool(v any) (bool, bool) {
	switch t := v.(type) {
	case bool:
		return t, true
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "1", "true", "on", "yes":
			return true, true
		case "0", "false", "off", "no", "":
			return false, true
		}
	case json.Number:
		n, _ := t.Int64()
		return n != 0, true
	case float64:
		return t != 0, true
	}
	return false, false
}

func strPtr(v any) *string {
	s, ok := asString(v)
	if !ok {
		return nil
	}
	return &s
}

func timePtr(v any) *string {
	s, ok := asString(v)
	if !ok {
		return nil
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if t, err := time.Parse("15:04", s); err == nil {
		s = t.Format("15:04") + ":00"
	}
	return &s
}

func jsonColumn(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// ---------- misc helpers ----------

func uuidV4() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b)
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32]
}

func limitText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02", "2006-01-02T15:04:05Z07:00", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func dateStrings(start, end time.Time) []string {
	out := []string{}
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

func actorID(r *http.Request) int64 {
	if u := auth.UserFrom(r.Context()); u != nil {
		return u.ID
	}
	return 0
}

func nullableActor(r *http.Request) any {
	id := actorID(r)
	if id == 0 {
		return nil
	}
	return id
}

// ---------- period ----------

type periodRow struct {
	ID     int64  `gorm:"column:id"`
	Name   string `gorm:"column:name"`
	Start  string `gorm:"column:start_date"`
	End    string `gorm:"column:end_date"`
	Year   int64  `gorm:"column:period_year"`
	Month  int64  `gorm:"column:period_month"`
	Status string `gorm:"column:status"`
}

// periodFor mirrors ScheduleApiController::periodFor(). The roster period is a
// row of pay_periods; a missing row is a 422, not an empty roster.
func (h *handler) periodFor(w http.ResponseWriter, year, month int64) (*periodRow, bool) {
	var p periodRow
	err := h.deps.DB.Table("pay_periods").
		Select(`id, name, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, period_year, period_month, status`).
		Where("period_year = ? AND period_month = ? AND deleted_at IS NULL", year, month).
		Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		httpx.Err(w, http.StatusUnprocessableEntity, fmt.Sprintf(
			"Periode %02d/%d belum dibuat. Buat periodenya lebih dulu di Pengelolaan Periode sebelum menyusun jadwalnya.",
			month, year))
		return nil, false
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat periode.")
		return nil, false
	}
	return &p, true
}

func (h *handler) periodForDate(date string) (*periodRow, bool) {
	var p periodRow
	err := h.deps.DB.Table("pay_periods").
		Select(`id, name, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, period_year, period_month, status`).
		Where("deleted_at IS NULL AND start_date <= ? AND end_date >= ?", date, date).
		Take(&p).Error
	if err != nil {
		return nil, false
	}
	return &p, true
}

// periodEmployeeIDs is the S15 chain: work_base -> Karyawan Periode.
func (h *handler) periodEmployeeIDs(p *periodRow, workBaseID *int64) []int64 {
	sql := `SELECT e.id FROM employees e WHERE e.deleted_at IS NULL`
	args := []any{}
	if workBaseID != nil {
		sql += ` AND EXISTS (SELECT 1 FROM employee_work_histories h
			WHERE h.employee_id = e.id AND h.deleted_at IS NULL AND h.work_base_id = ?
			AND h.start_date <= ? AND (h.end_date IS NULL OR h.end_date >= ?))`
		args = append(args, *workBaseID, p.End, p.Start)
	} else {
		sql += ` AND EXISTS (SELECT 1 FROM employee_work_histories h
			WHERE h.employee_id = e.id AND h.deleted_at IS NULL
			AND h.start_date <= ? AND (h.end_date IS NULL OR h.end_date >= ?))`
		args = append(args, p.End, p.Start)
	}
	sql += ` AND EXISTS (SELECT 1 FROM employee_period_members m
		WHERE m.employee_id = e.id AND m.pay_period_id = ?`
	if workBaseID != nil {
		sql += ` AND m.work_base_id = ?`
	}
	sql += `)`
	args = append(args, p.ID)
	if workBaseID != nil {
		args = append(args, *workBaseID)
	}
	var ids []int64
	h.deps.DB.Raw(sql, args...).Scan(&ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

// ensureInPeriodMembership rejects the whole request when any employee is not a
// Karyawan Periode member of the selected work base. It names the offenders.
func (h *handler) ensureInPeriodMembership(w http.ResponseWriter, p *periodRow, workBaseID *int64, employeeIDs []int64) bool {
	requested := map[int64]bool{}
	for _, id := range employeeIDs {
		requested[id] = true
	}
	if len(requested) == 0 {
		return true
	}
	eligible := map[int64]bool{}
	for _, id := range h.periodEmployeeIDs(p, workBaseID) {
		eligible[id] = true
	}
	var outside []int64
	for id := range requested {
		if !eligible[id] {
			outside = append(outside, id)
		}
	}
	if len(outside) == 0 {
		return true
	}

	var names []struct {
		ID   int64  `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	h.deps.DB.Table("employees").Select("id, name").Where("id IN ?", outside).Order("name").Scan(&names)
	shown := make([]string, 0, 10)
	for i, n := range names {
		if i >= 10 {
			break
		}
		shown = append(shown, n.Name)
	}
	remaining := len(names) - len(shown)
	suffix := ""
	if remaining > 0 {
		suffix = fmt.Sprintf(", dan %d lainnya", remaining)
	}
	message := fmt.Sprintf(
		"%d karyawan tidak ada di daftar Karyawan Periode %s: %s%s. Tandai mereka di tab Karyawan Periode halaman Pengelolaan Gaji lebih dulu.",
		len(outside), p.Name, strings.Join(shown, ", "), suffix)
	httpx.Err(w, http.StatusUnprocessableEntity, message)
	return false
}

// ---------- small DB helpers ----------

func (h *handler) recordExists(table string, id int64) bool {
	if id <= 0 {
		return false
	}
	var n int64
	h.deps.DB.Table(table).Where("id = ? AND deleted_at IS NULL", id).Count(&n)
	return n > 0
}

func (h *handler) firstID(sql string, args ...any) (int64, bool) {
	var id int64
	err := h.deps.DB.Raw(sql, args...).Scan(&id).Error
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}
