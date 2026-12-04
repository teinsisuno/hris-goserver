package attendance

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ─── Time helpers ─────────────────────────────────────────────────────

const dateLayout = "2006-01-02"

func parseDate(s string) (time.Time, bool) {
	t, err := time.ParseInLocation(dateLayout, strings.TrimSpace(s), time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func dateOf(t time.Time) string { return t.Format(dateLayout) }

func sprintf(format string, args ...any) string { return fmt.Sprintf(format, args...) }

func today() string { return time.Now().Format(dateLayout) }

func monthStart() string {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.Local).Format(dateLayout)
}

func monthEnd() string {
	n := time.Now()
	return time.Date(n.Year(), n.Month()+1, 0, 0, 0, 0, 0, time.Local).Format(dateLayout)
}

// laravelDateTime renders a datetime the way Laravel serializes model dates.
func laravelDateTime(t time.Time) string {
	return t.Format("2006-01-02T15:04:05.000000Z")
}

func nullableDateTime(v sql.NullTime) any {
	if v.Valid {
		return laravelDateTime(v.Time)
	}
	return nil
}

func nullableDBTime(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return laravelDateTime(*t)
}

func nullableString(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func nullableInt(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}

func addDays(d string, n int) string {
	t, ok := parseDate(d)
	if !ok {
		return d
	}
	return t.AddDate(0, 0, n).Format(dateLayout)
}

func datesBetween(start, end string) []string {
	s, ok1 := parseDate(start)
	e, ok2 := parseDate(end)
	if !ok1 || !ok2 {
		return []string{}
	}
	out := []string{}
	for d := s; !d.After(e); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format(dateLayout))
	}
	return out
}

func daysInclusive(start, end string) int {
	s, ok1 := parseDate(start)
	e, ok2 := parseDate(end)
	if !ok1 || !ok2 || e.Before(s) {
		return 0
	}
	return int(e.Sub(s).Hours()/24) + 1
}

func isSundayStr(d string) bool {
	t, ok := parseDate(d)
	return ok && t.Weekday() == time.Sunday
}

func isSaturdayStr(d string) bool {
	t, ok := parseDate(d)
	return ok && t.Weekday() == time.Saturday
}

// normalizeHour turns "8:5" / "08:05:00" / "1970-01-01 08:00:00" into HH:MM:SS.
func normalizeHour(v string) *string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if strings.Contains(v, " ") {
		parts := strings.Fields(v)
		v = parts[len(parts)-1]
	}
	if t, err := time.Parse("15:04:05", v); err == nil {
		s := t.Format("15:04:05")
		return &s
	}
	if t, err := time.Parse("15:04", v); err == nil {
		s := t.Format("15:04:05")
		return &s
	}
	return &v
}

// formatTimeHM renders H:i (Laravel time cast H:i).
func formatTimeHM(t sql.NullString) any {
	if !t.Valid || t.String == "" {
		return nil
	}
	n := normalizeHour(t.String)
	if n == nil {
		return nil
	}
	return (*n)[:5]
}

func zeroHour(v *string) bool {
	return v == nil || *v == "00:00:00"
}

// ─── JSON helpers ─────────────────────────────────────────────────────

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	return dec.Decode(dst)
}

func jsonBytesToMap(b []byte) map[string]any {
	out := map[string]any{}
	if len(b) == 0 {
		return out
	}
	_ = json.Unmarshal(b, &out)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

func jsonStringToMap(s string) map[string]any {
	return jsonBytesToMap([]byte(s))
}

func jsonStringToAny(s string) any {
	var v any
	if len(s) == 0 {
		return nil
	}
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return nil
	}
	return v
}

func jsonObjectBytes(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func toInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(n))
		return i
	case bool:
		if n {
			return 1
		}
		return 0
	}
	return 0
}

func toString(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case nil:
		return ""
	case float64:
		if s == float64(int64(s)) {
			return strconv.FormatInt(int64(s), 10)
		}
		return strconv.FormatFloat(s, 'f', -1, 64)
	case int:
		return strconv.Itoa(s)
	case int64:
		return strconv.FormatInt(s, 10)
	case bool:
		if s {
			return "1"
		}
		return "0"
	}
	return fmt.Sprint(v)
}

func toBool(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case float64:
		return b != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(b))
		return s == "1" || s == "true" || s == "on" || s == "yes"
	case int:
		return b != 0
	}
	return false
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f
	}
	return 0
}

func toStringSlice(v any) []string {
	out := []string{}
	switch arr := v.(type) {
	case []any:
		for _, item := range arr {
			out = append(out, toString(item))
		}
	case []string:
		out = append(out, arr...)
	case []int64:
		for _, item := range arr {
			out = append(out, strconv.FormatInt(item, 10))
		}
	case []int:
		for _, item := range arr {
			out = append(out, strconv.Itoa(item))
		}
	case string:
		if arr != "" {
			out = append(out, arr)
		}
	}
	return out
}

func toIntSlice(v any) []int64 {
	out := []int64{}
	switch arr := v.(type) {
	case []int64:
		return append(out, arr...)
	case []int:
		for _, item := range arr {
			out = append(out, int64(item))
		}
	case []any:
		for _, item := range arr {
			if n := int64(toInt(item)); n != 0 {
				out = append(out, n)
			}
		}
		return out
	}
	for _, s := range toStringSlice(v) {
		if s == "" {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err == nil {
			out = append(out, n)
		}
	}
	return out
}

// mergeSettings mirrors array_replace(defaults, stored): stored keys replace
// defaults wholesale.
func mergeSettings(defaults map[string]any, stored map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range defaults {
		out[k] = v
	}
	for k, v := range stored {
		out[k] = v
	}
	return out
}

// ─── Config access ────────────────────────────────────────────────────

func (h *handler) pageConfig(page string) map[string]any {
	cfg, _ := h.pageConfigStrict(page)
	return cfg
}

// pageConfigStrict is the error-returning variant used by the destructive
// jobs: a missing row still yields the defaults, but a failed read is
// reported so the job can abort before touching any data.
func (h *handler) pageConfigStrict(page string) (map[string]any, error) {
	defaults := defaultsFor(page)
	var row struct {
		Config []byte `gorm:"column:config"`
	}
	if err := h.deps.DB.Raw(`SELECT config FROM attendance_configs WHERE page = ? ORDER BY id LIMIT 1`, page).Scan(&row).Error; err != nil {
		return defaults, err
	}
	if len(row.Config) == 0 {
		return defaults, nil
	}
	return mergeSettings(defaults, jsonBytesToMap(row.Config)), nil
}

func defaultsFor(page string) map[string]any {
	switch page {
	case "manual-sync":
		return map[string]any{
			"default_department":    "",
			"auto_fill_absent":      false,
			"show_log_table":        true,
			"max_employees_in_list": 20,
			"detection_default":     map[string]any{"start": "05:00:00", "end": "23:00:00"},
			"detection_windows":     map[string]any{},
			"display_group_label":   "MANAJEMEN GAJI",
			"display_tabs":          []any{},
		}
	case "sync-kehadiran":
		return map[string]any{
			"auto_sync_on_period_change": false,
			"show_lengkapi_absent":       true,
			"display_group_label":        "MANAJEMEN GAJI",
			"display_tabs":               []any{},
			"audit_tolerance_minutes":    0,
			"audit_max_overtime_minutes": 0,
			"audit_max_work_hours":       0,
			"audit_excluded_group_codes": []any{},
			"audit_group_label":          "PERHITUNGAN",
			"lengkapi_jkt_group_label":   "",
			"lengkapi_jkt_group_codes":   []any{},
		}
	case "import":
		return map[string]any{
			"auto_process_after_upload": false,
			"skip_duplicate_pins":       true,
			"column_maps": map[string]any{
				"raw": map[string]any{
					"nip": "E", "name": "F", "scan_datetime": "A",
					"date": "B", "time": "C", "verify": "J",
					"io": "K", "sn": "M", "machine": "N",
				},
				"pivoted": map[string]any{
					"nip": "B", "name": "C", "date": "G",
					"scan_start": "H", "scan_count": 4,
				},
				"finger_daily": map[string]any{
					"pin": "A", "name": "B", "department": "C",
					"date": "D", "time_start": "E",
				},
			},
			"header_rows": map[string]any{"raw": 0, "pivoted": 0, "finger_daily": 0},
		}
	case "recap":
		return map[string]any{"auto_generate_on_approve": false}
	case "consecutive":
		return map[string]any{"max_days_threshold": 7, "auto_approve": false}
	case "hitung-lembur-general":
		return map[string]any{
			"late_tolerance_minutes":             0,
			"max_overtime_minutes":               map[string]any{"workday": 0, "saturday": 0, "sunday_holiday": 0},
			"sunday_holiday_exempt_employee_ids": []any{},
			"incentive_group_label":              "MANAJEMEN GAJI",
			"incentive_by_label":                 map[string]any{},
		}
	case "hitung-lembur-group":
		return map[string]any{"source_group_label": "MANAJEMEN GAJI", "by_label": map[string]any{}}
	case "hitung-lembur-um-ov":
		return map[string]any{"source_group_label": "PERHITUNGAN", "by_label": map[string]any{}}
	case "hitung-lembur-kalkulasi-ov":
		return map[string]any{"rules": map[string]any{}}
	case "hitung-lembur-rate-um":
		return map[string]any{
			"rates": map[string]any{
				"KABAG":   map[string]any{"weekday": 15000, "sabtu_dua": 55000, "sabtu_full": 110000, "minggu_half": 110000, "minggu_full": 220000},
				"KASHIFT": map[string]any{"weekday": 15000, "sabtu_dua": 52522, "sabtu_full": 105000, "minggu_half": 105000, "minggu_full": 210000},
				"ALLIN":   map[string]any{"weekday": 15000, "sabtu_dua": 50000, "sabtu_full": 100000, "minggu_half": 100000, "minggu_full": 200000},
			},
			"technician_rates": map[string]any{"work_day": 0, "sabtu": 100000, "minggu": 200000},
			"bucket_members":   map[string]any{"KABAG": []any{}, "KASHIFT": []any{}},
		}
	}
	return map[string]any{}
}

func (h *handler) settingConfig(configType string) map[string]any {
	var raw []byte
	err := h.deps.DB.Raw(`SELECT config FROM payroll_configs WHERE config_type = ? ORDER BY id LIMIT 1`, configType).Scan(&raw).Error
	if err == nil && len(raw) > 0 {
		return jsonBytesToMap(raw)
	}
	if configType == "attendance_overtime_setting" {
		return map[string]any{
			"formulas": map[string]any{
				"FIXED": "rumus_1", "FLEX_S": "rumus_1", "FLEX_P": "rumus_1",
			},
			"special_employees": map[string]any{"ids": []any{}, "formula": "rumus_1"},
			"technician_rule": map[string]any{
				"employee_ids": []any{31, 115, 174}, "start_date": "2026-06-01", "max_holiday_minutes": 1200,
			},
			"zero_late_shift_codes": []any{"S", "P"},
			"work_hours": map[string]any{
				"FIXED":      map[string]any{"weekday": 540, "saturday": 360},
				"FLEX-SHIFT": map[string]any{"weekday": 480, "saturday": 360},
				"SHIFT":      map[string]any{"weekday": 480, "saturday": 360},
			},
		}
	}
	return map[string]any{}
}

// ─── S15 employee scopes ─────────────────────────────────────────────

func (h *handler) employeeIDsInWorkBasePeriod(workBaseID int64, start, end string) []int64 {
	ids, _ := h.employeeIDsInWorkBasePeriodStrict(workBaseID, start, end)
	return ids
}

// employeeIDsInWorkBasePeriodStrict is the error-returning variant used by the
// destructive jobs.
func (h *handler) employeeIDsInWorkBasePeriodStrict(workBaseID int64, start, end string) ([]int64, error) {
	var ids []int64
	if err := h.deps.DB.Raw(`SELECT DISTINCT e.id FROM employees e
		WHERE e.deleted_at IS NULL AND EXISTS (
			SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL
			  AND wh.work_base_id = ? AND wh.start_date <= ?
			  AND (wh.end_date IS NULL OR wh.end_date >= ?)
		)`, workBaseID, end, start).Scan(&ids).Error; err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return ids, nil
}

func (h *handler) employeeIDsInPeriodMembership(periodID, workBaseID int64) []int64 {
	ids, _ := h.employeeIDsInPeriodMembershipStrict(periodID, workBaseID)
	return ids
}

// employeeIDsInPeriodMembershipStrict is the error-returning variant used by the
// destructive jobs.
func (h *handler) employeeIDsInPeriodMembershipStrict(periodID, workBaseID int64) ([]int64, error) {
	var ids []int64
	q := `SELECT DISTINCT m.employee_id FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		WHERE m.pay_period_id = ?`
	args := []any{periodID}
	if workBaseID > 0 {
		q += ` AND m.work_base_id = ?`
		args = append(args, workBaseID)
	}
	if err := h.deps.DB.Raw(q, args...).Scan(&ids).Error; err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return ids, nil
}

func (h *handler) employeeIDsInPeriodMembershipRange(start, end string, workBaseID int64) []int64 {
	var ids []int64
	q := `SELECT DISTINCT m.employee_id FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		JOIN pay_periods p ON p.id = m.pay_period_id
		WHERE p.start_date <= ? AND p.end_date >= ?`
	args := []any{end, start}
	if workBaseID > 0 {
		q += ` AND m.work_base_id = ?`
		args = append(args, workBaseID)
	}
	h.deps.DB.Raw(q, args...).Scan(&ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

// overtimeEmployeeIDs returns the employee scope of the Hitung Lembur dan UM
// page (list, navigation, and exports).
//
// When a payroll period is selected, membership of that period × work base is
// the authority — the same rule as /admin/attendance/sync. Placement history is
// deliberately NOT intersected: an employee can be a period member of a work
// base without an overlapping employee_work_histories row.
//
// Without a period the legacy behaviour is kept: work-base placement overlap
// intersected with membership of any pay period overlapping the date range.
func (h *handler) overtimeEmployeeIDs(periodID, workBaseID int64, start, end string) ([]int64, error) {
	if periodID > 0 {
		return h.employeeIDsInPeriodMembershipStrict(periodID, workBaseID)
	}
	ids, err := h.employeeIDsInWorkBasePeriodStrict(workBaseID, start, end)
	if err != nil {
		return nil, err
	}
	return intersectIDs(ids, h.employeeIDsInPeriodMembershipRange(start, end, workBaseID)), nil
}

// hitungLemburEmployeeIDs is the employee scope of the stage 1 job. With a
// period it is exactly the page scope (membership of that period × work base).
// Without one it keeps the legacy job scope — work-base placement only — which
// is wider than the legacy page list on purpose: existing callers that do not
// send period_id must keep computing the same rows as before.
func (h *handler) hitungLemburEmployeeIDs(periodID, workBaseID int64, start, end string) ([]int64, error) {
	if periodID > 0 {
		return h.employeeIDsInPeriodMembershipStrict(periodID, workBaseID)
	}
	return h.employeeIDsInWorkBasePeriodStrict(workBaseID, start, end)
}

// employeeIDsInGroupCodes returns the employees belonging to any of the group
// master codes.
func (h *handler) employeeIDsInGroupCodes(codes []string) []int64 {
	if len(codes) == 0 {
		return []int64{}
	}
	var ids []int64
	h.deps.DB.Raw(`SELECT DISTINCT gm.employee_id FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE gm.deleted_at IS NULL AND g.code IN ?`, codes).Scan(&ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

func intersectIDs(a, b []int64) []int64 {
	set := map[int64]bool{}
	for _, v := range a {
		set[v] = true
	}
	out := []int64{}
	for _, v := range b {
		if set[v] {
			out = append(out, v)
			delete(set, v)
		}
	}
	return out
}

// scopedEmployeeIDs applies S15: work base → period membership → explicit ids.
func (h *handler) scopedEmployeeIDs(workBaseID, periodID int64, start, end string, requested []int64) []int64 {
	ids := h.employeeIDsInWorkBasePeriod(workBaseID, start, end)
	if periodID > 0 {
		ids = intersectIDs(ids, h.employeeIDsInPeriodMembership(periodID, workBaseID))
	}
	if len(requested) > 0 {
		ids = intersectIDs(ids, requested)
	}
	return ids
}

func idsToAny(ids []int64) []any {
	out := make([]any, len(ids))
	for i, v := range ids {
		out[i] = v
	}
	return out
}

// ─── Employee basics ─────────────────────────────────────────────────

type employeeRow struct {
	ID           int64          `gorm:"column:id" json:"id"`
	Name         string         `gorm:"column:name" json:"name"`
	NIP          sql.NullString `gorm:"column:nip" json:"nip"`
	EmployeeCode string         `gorm:"column:employee_code" json:"employee_code"`
	NoUrut       sql.NullInt64  `gorm:"column:no_urut"`
}

func (e employeeRow) nipOrCode() string {
	if e.NIP.Valid && e.NIP.String != "" {
		return e.NIP.String
	}
	return e.EmployeeCode
}

func (h *handler) employeesByIDs(ids []int64) map[int64]employeeRow {
	out := map[int64]employeeRow{}
	if len(ids) == 0 {
		return out
	}
	var rows []employeeRow
	h.deps.DB.Raw(`SELECT id, name, nip, employee_code, no_urut FROM employees
		WHERE id IN ? AND deleted_at IS NULL`, ids).Scan(&rows)
	for _, r := range rows {
		out[r.ID] = r
	}
	return out
}

func employeeJSON(e employeeRow) map[string]any {
	return map[string]any{
		"id":            e.ID,
		"name":          e.Name,
		"nip":           nullableString(e.NIP),
		"employee_code": e.EmployeeCode,
	}
}

// department/position from the work history covering a date range (latest start).
type workHistoryInfo struct {
	EmployeeID     int64          `gorm:"column:employee_id"`
	DepartmentID   sql.NullInt64  `gorm:"column:department_id"`
	DepartmentName sql.NullString `gorm:"column:department_name"`
	PositionID     sql.NullInt64  `gorm:"column:position_id"`
	PositionName   sql.NullString `gorm:"column:position_name"`
	StartDate      string         `gorm:"column:start_date"`
	EndDate        sql.NullString `gorm:"column:end_date"`
	ActualEnd      sql.NullString `gorm:"column:actual_end"`
	WorkBaseID     sql.NullInt64  `gorm:"column:work_base_id"`
}

func (h *handler) workHistoriesFor(ids []int64, start, end string) map[int64]workHistoryInfo {
	out := map[int64]workHistoryInfo{}
	if len(ids) == 0 {
		return out
	}
	var rows []workHistoryInfo
	h.deps.DB.Raw(`SELECT wh.employee_id, wh.department_id, d.name AS department_name,
		wh.position_id, p.name AS position_name, DATE_FORMAT(wh.start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(wh.end_date,'%Y-%m-%d') AS end_date, DATE_FORMAT(wh.actual_end,'%Y-%m-%d') AS actual_end,
		wh.work_base_id
		FROM employee_work_histories wh
		LEFT JOIN departments d ON d.id = wh.department_id
		LEFT JOIN positions p ON p.id = wh.position_id
		WHERE wh.employee_id IN ? AND wh.deleted_at IS NULL
		  AND wh.start_date <= ? AND (wh.end_date IS NULL OR wh.end_date >= ?)
		ORDER BY wh.start_date ASC, wh.id ASC`, ids, end, start).Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = r
	}
	return out
}

// ─── Roster / shift ──────────────────────────────────────────────────

type rosterRow struct {
	ID              int64          `gorm:"column:id"`
	EmployeeID      int64          `gorm:"column:employee_id"`
	ShiftID         sql.NullInt64  `gorm:"column:shift_id"`
	WorkPatternID   sql.NullInt64  `gorm:"column:work_pattern_id"`
	Date            string         `gorm:"column:date"`
	ShiftCode       sql.NullString `gorm:"column:shift_code"`
	WorkPatternType sql.NullString `gorm:"column:work_pattern_type"`
	ExternalCode    sql.NullString `gorm:"column:external_code"`
	IsHoliday       bool           `gorm:"column:is_holiday"`
	IsSat           bool           `gorm:"column:is_sat"`
	IsSun           bool           `gorm:"column:is_sun"`

	ShiftExternal   sql.NullString `gorm:"column:shift_external"`
	ShiftWorkStart  sql.NullString `gorm:"column:shift_work_start"`
	ShiftWorkEnd    sql.NullString `gorm:"column:shift_work_end"`
	CheckInStart    sql.NullString `gorm:"column:check_in_start"`
	CheckInEnd      sql.NullString `gorm:"column:check_in_end"`
	CheckOutStart   sql.NullString `gorm:"column:check_out_start"`
	CheckOutEnd     sql.NullString `gorm:"column:check_out_end"`
	CheckOutOvStart sql.NullString `gorm:"column:check_out_ov_start"`
	CheckOutOvEnd   sql.NullString `gorm:"column:check_out_ov_end"`
	IsOvernight     bool           `gorm:"column:is_overnight"`
	Tolerance       int            `gorm:"column:tolerance_minutes"`
	HasModifier     bool           `gorm:"column:has_modifier"`
	ShiftMetadata   sql.NullString `gorm:"column:shift_metadata"`
	IsDayoff        bool           `gorm:"column:is_dayoff"`
	WPEmployeeType  sql.NullString `gorm:"column:wp_employee_type"`
	WPCode          sql.NullString `gorm:"column:wp_code"`
}

func (h *handler) rostersInRange(employeeIDs []int64, start, end string) []rosterRow {
	rows, _ := h.rostersInRangeStrict(employeeIDs, start, end)
	return rows
}

// rostersInRangeStrict is the error-returning variant used by the destructive
// jobs.
func (h *handler) rostersInRangeStrict(employeeIDs []int64, start, end string) ([]rosterRow, error) {
	if len(employeeIDs) == 0 {
		return []rosterRow{}, nil
	}
	var rows []rosterRow
	err := h.deps.DB.Raw(`SELECT r.id, r.employee_id, r.shift_id, r.work_pattern_id,
		DATE_FORMAT(r.date,'%Y-%m-%d') AS date, r.shift_code, r.work_pattern_type, r.external_code,
		r.is_holiday, r.is_sat, r.is_sun,
		s.external_code AS shift_external,
		TIME_FORMAT(s.work_hour_start,'%H:%i:%s') AS shift_work_start,
		TIME_FORMAT(s.work_hour_end,'%H:%i:%s') AS shift_work_end,
		TIME_FORMAT(s.check_in_start,'%H:%i:%s') AS check_in_start,
		TIME_FORMAT(s.check_in_end,'%H:%i:%s') AS check_in_end,
		TIME_FORMAT(s.check_out_start,'%H:%i:%s') AS check_out_start,
		TIME_FORMAT(s.check_out_end,'%H:%i:%s') AS check_out_end,
		TIME_FORMAT(s.check_out_overnight_start,'%H:%i:%s') AS check_out_ov_start,
		TIME_FORMAT(s.check_out_overnight_end,'%H:%i:%s') AS check_out_ov_end,
		s.is_overnight, s.tolerance_minutes, s.has_modifier,
		s.metadata AS shift_metadata, s.is_dayoff,
		w.employee_type AS wp_employee_type, w.code AS wp_code
		FROM sch_employee_shift_rosters r
		LEFT JOIN sch_shifts s ON s.id = r.shift_id
		LEFT JOIN sch_work_patterns w ON w.id = r.work_pattern_id
		WHERE r.employee_id IN ? AND r.deleted_at IS NULL
		  AND r.date >= ? AND r.date <= ?
		ORDER BY r.date, r.employee_id, r.id`, employeeIDs, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []rosterRow{}
	}
	return rows, nil
}

// pickRoster picks the deterministic roster per Laravel's AttendanceRosterPicker.
func pickRoster(rows []rosterRow) *rosterRow {
	if len(rows) == 0 {
		return nil
	}
	best := 0
	for i := 1; i < len(rows); i++ {
		a, b := rows[i], rows[best]
		ak, bk := 1, 1
		if a.ShiftID.Valid {
			ak = 0
		}
		if b.ShiftID.Valid {
			bk = 0
		}
		if ak < bk || (ak == bk && a.ID < b.ID) {
			best = i
		}
	}
	return &rows[best]
}

func (r *rosterRow) pattern() string {
	if r == nil {
		return "FIXED"
	}
	if r.WorkPatternType.Valid && strings.TrimSpace(r.WorkPatternType.String) != "" {
		return strings.ToUpper(strings.TrimSpace(r.WorkPatternType.String))
	}
	if r.WPEmployeeType.Valid && strings.TrimSpace(r.WPEmployeeType.String) != "" {
		return strings.ToUpper(strings.TrimSpace(r.WPEmployeeType.String))
	}
	return "FIXED"
}

func (r *rosterRow) external() string {
	if r == nil {
		return ""
	}
	if r.ExternalCode.Valid && strings.TrimSpace(r.ExternalCode.String) != "" {
		return strings.ToUpper(strings.TrimSpace(r.ExternalCode.String))
	}
	if r.ShiftExternal.Valid {
		return strings.ToUpper(strings.TrimSpace(r.ShiftExternal.String))
	}
	return ""
}

func (r *rosterRow) workStart() *string {
	if r == nil || !r.ShiftWorkStart.Valid {
		return nil
	}
	return normalizeHour(r.ShiftWorkStart.String)
}

func (r *rosterRow) workEnd() *string {
	if r == nil || !r.ShiftWorkEnd.Valid {
		return nil
	}
	return normalizeHour(r.ShiftWorkEnd.String)
}

// shiftFamily mirrors Konstanta::familyOf() using the declared family rows.
func (h *handler) shiftFamily(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return ""
	}
	type famRow struct {
		Kode       string         `gorm:"column:kode"`
		ParentKode sql.NullString `gorm:"column:parent_kode"`
	}
	var rows []famRow
	h.deps.DB.Raw(`SELECT kode, parent_kode FROM konstanta
		WHERE grup = 'shift_external_code'`).Scan(&rows)
	families := map[string]bool{}
	parent := map[string]string{}
	for _, row := range rows {
		k := strings.ToUpper(strings.TrimSpace(row.Kode))
		if !row.ParentKode.Valid || strings.TrimSpace(row.ParentKode.String) == "" {
			families[k] = true
		} else {
			parent[k] = strings.ToUpper(strings.TrimSpace(row.ParentKode.String))
		}
	}
	if families[code] {
		return code
	}
	if p, ok := parent[code]; ok && families[p] {
		return p
	}
	return ""
}

// ─── Holiday / leave helpers ─────────────────────────────────────────

func (h *handler) holidaySet(start, end string) map[string]bool {
	out, _ := h.holidaySetStrict(start, end)
	return out
}

// holidaySetStrict is the error-returning variant used by the destructive jobs.
func (h *handler) holidaySetStrict(start, end string) (map[string]bool, error) {
	out := map[string]bool{}
	var dates []string
	if err := h.deps.DB.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') FROM sch_holidays
		WHERE date >= ? AND date <= ? AND deleted_at IS NULL`, start, end).Scan(&dates).Error; err != nil {
		return nil, err
	}
	for _, d := range dates {
		out[d] = true
	}
	return out, nil
}

type leaveDay struct {
	EmployeeID int64   `gorm:"column:employee_id"`
	Date       string  `gorm:"column:date"`
	Code       string  `gorm:"column:code"`
	Category   string  `gorm:"column:category"`
	Portion    float64 `gorm:"column:portion"`
}

func (h *handler) leaveDaysInRange(employeeIDs []int64, start, end string) []leaveDay {
	rows, _ := h.leaveDaysInRangeStrict(employeeIDs, start, end)
	return rows
}

// leaveDaysInRangeStrict is the error-returning variant used by the destructive
// jobs.
func (h *handler) leaveDaysInRangeStrict(employeeIDs []int64, start, end string) ([]leaveDay, error) {
	if len(employeeIDs) == 0 {
		return []leaveDay{}, nil
	}
	var rows []leaveDay
	if err := h.deps.DB.Raw(`SELECT d.employee_id, DATE_FORMAT(d.date,'%Y-%m-%d') AS date,
		LOWER(lt.code) AS code, lt.category, d.portion
		FROM leave_request_days d
		JOIN leave_requests r ON r.id = d.leave_request_id AND r.deleted_at IS NULL
		JOIN leave_types lt ON lt.id = r.leave_type_id
		WHERE d.employee_id IN ? AND d.date >= ? AND d.date <= ?
		  AND r.status = 'approved'`, employeeIDs, start, end).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []leaveDay{}
	}
	return rows, nil
}

func (h *handler) leaveCodeSet() map[string]bool {
	out, _ := h.leaveCodeSetStrict()
	return out
}

// leaveCodeSetStrict is the error-returning variant used by the destructive
// jobs.
func (h *handler) leaveCodeSetStrict() (map[string]bool, error) {
	out := map[string]bool{}
	var codes []string
	if err := h.deps.DB.Raw(`SELECT LOWER(code) FROM leave_types`).Scan(&codes).Error; err != nil {
		return nil, err
	}
	for _, c := range codes {
		out[c] = true
	}
	out["cuti"] = true
	out["izin"] = true
	out["sakit"] = true
	return out, nil
}

func (h *handler) leaveTypeName(code string) (string, bool) {
	var name string
	err := h.deps.DB.Raw(`SELECT name FROM leave_types WHERE UPPER(code) = ? AND deleted_at IS NULL LIMIT 1`,
		strings.ToUpper(code)).Scan(&name).Error
	if err != nil || name == "" {
		return "", false
	}
	return name, true
}

func (h *handler) approvedPermit(employeeID int64, date, code string) bool {
	var n int64
	h.deps.DB.Raw(`SELECT COUNT(*) FROM leave_requests r
		JOIN leave_types lt ON lt.id = r.leave_type_id
		WHERE r.employee_id = ? AND r.status = 'approved' AND r.deleted_at IS NULL
		  AND r.start_date <= ? AND r.end_date >= ? AND UPPER(lt.code) = ?`,
		employeeID, date, date, strings.ToUpper(code)).Scan(&n)
	return n > 0
}

// ─── Small query helpers ─────────────────────────────────────────────

func (h *handler) exists(query string, args ...any) bool {
	var n int64
	h.deps.DB.Raw("SELECT COUNT(*) FROM ("+query+") x", args...).Scan(&n)
	return n > 0
}

func (h *handler) periodName(periodID int64) string {
	var name sql.NullString
	h.deps.DB.Raw(`SELECT name FROM pay_periods WHERE id = ? AND deleted_at IS NULL`, periodID).Scan(&name)
	return name.String
}

func (h *handler) workBaseExists(id int64) bool {
	var n int64
	h.deps.DB.Raw(`SELECT COUNT(*) FROM work_bases WHERE id = ? AND deleted_at IS NULL`, id).Scan(&n)
	return n > 0
}

func (h *handler) periodExists(id int64) bool {
	var n int64
	h.deps.DB.Raw(`SELECT COUNT(*) FROM pay_periods WHERE id = ? AND deleted_at IS NULL`, id).Scan(&n)
	return n > 0
}
