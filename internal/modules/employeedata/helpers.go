package employeedata

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/core"
	"hris/internal/httpx"
)

type handler struct{ deps *core.Deps }

func (h *handler) db() *gorm.DB { return h.deps.DB }

// ── value converters ───────────────────────────────────────────────────────
// MySQL returns DECIMAL/VARCHAR values as []byte when scanning into maps and
// DATE columns as time.Time (parseTime is on). These helpers keep the payload
// shapes stable: numbers stay numbers, booleans stay booleans.

func toStr(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []byte:
		return string(t)
	case time.Time:
		return t.Format("2006-01-02")
	case bool:
		if t {
			return "1"
		}
		return "0"
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

func nullStr(v any) any {
	s := toStr(v)
	if s == "" {
		return nil
	}
	return s
}

func nullableNS(n sql.NullString) any {
	if !n.Valid || n.String == "" {
		return nil
	}
	return n.String
}

func nullableNI(n sql.NullInt64) any {
	if !n.Valid {
		return nil
	}
	return n.Int64
}

func toFloat(v any) float64 {
	switch t := v.(type) {
	case nil:
		return 0
	case float64:
		return t
	case float32:
		return float64(t)
	case int64:
		return float64(t)
	case int:
		return float64(t)
	case []byte:
		f, _ := strconv.ParseFloat(string(t), 64)
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.ReplaceAll(t, ",", ""), 64)
		return f
	default:
		f, _ := strconv.ParseFloat(fmt.Sprint(t), 64)
		return f
	}
}

func toInt64(v any) int64 {
	switch t := v.(type) {
	case nil:
		return 0
	case int64:
		return t
	case int:
		return int64(t)
	case float64:
		return int64(t)
	case []byte:
		n, _ := strconv.ParseInt(string(t), 10, 64)
		return n
	case string:
		n, _ := strconv.ParseInt(t, 10, 64)
		return n
	default:
		return 0
	}
}

func toBool(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case int64:
		return t != 0
	case int:
		return t != 0
	case []byte:
		return string(t) == "1" || strings.EqualFold(string(t), "true")
	case string:
		return t == "1" || strings.EqualFold(t, "true")
	default:
		return false
	}
}

func dateVal(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case time.Time:
		return t.Format("2006-01-02")
	case sql.NullTime:
		if t.Valid {
			return t.Time.Format("2006-01-02")
		}
		return nil
	case string:
		if t == "" {
			return nil
		}
		return t[:datePrefixLen(t)]
	case []byte:
		s := string(t)
		if s == "" {
			return nil
		}
		return s[:datePrefixLen(s)]
	default:
		s := toStr(t)
		if s == "" {
			return nil
		}
		return s
	}
}

func datePrefixLen(s string) int {
	if len(s) > 10 {
		return 10
	}
	return len(s)
}

func today() string { return time.Now().Format("2006-01-02") }

func addDays(date string, days int) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

// monthsDiff returns whole months between two dates (Carbon::diffInMonths).
func monthsDiff(start, end string) int {
	s, err1 := time.Parse("2006-01-02", start)
	e, err2 := time.Parse("2006-01-02", end)
	if err1 != nil || err2 != nil || e.Before(s) {
		return 0
	}
	months := (e.Year()-s.Year())*12 + int(e.Month()) - int(s.Month())
	if e.Day() < s.Day() {
		months--
	}
	if months < 0 {
		return 0
	}
	return months
}

func yearsBetween(start, end string) int {
	s, err1 := time.Parse("2006-01-02", start)
	e, err2 := time.Parse("2006-01-02", end)
	if err1 != nil || err2 != nil || e.Before(s) {
		return 0
	}
	years := e.Year() - s.Year()
	if e.Month() < s.Month() || (e.Month() == s.Month() && e.Day() < s.Day()) {
		years--
	}
	if years < 0 {
		return 0
	}
	return years
}

func uuid4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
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

// ── request helpers ────────────────────────────────────────────────────────

func decodeJSON(r *http.Request, out any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(out); err != nil && err.Error() != "EOF" {
		return err
	}
	return nil
}

func inputBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case json.Number:
		return t.String() == "1" || t.String() == "true"
	case string:
		return t == "1" || strings.EqualFold(t, "true")
	case float64:
		return t != 0
	default:
		return false
	}
}

func inputStr(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

func inputFloat(v any) *float64 {
	switch t := v.(type) {
	case nil:
		return nil
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return nil
		}
		return &f
	case float64:
		return &t
	case int64:
		f := float64(t)
		return &f
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil
		}
		return &f
	default:
		return nil
	}
}

func inputInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case json.Number:
		n, err := t.Int64()
		return n, err == nil
	case float64:
		return int64(t), true
	case int64:
		return t, true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func pathID(r *http.Request, name string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(chi.URLParam(r, name)), 10, 64)
	return n, err == nil && n > 0
}

func validationErr(w http.ResponseWriter, field, message string) {
	httpx.Validation(w, map[string][]string{field: {message}})
}

func notFound(w http.ResponseWriter) {
	httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
}

func fieldError(field, message string) map[string][]string {
	return map[string][]string{field: {message}}
}

// ── constants (konstanta) ──────────────────────────────────────────────────

type constantSet struct {
	labels  map[string]map[string]string
	warna   map[string]map[string]string
	options map[string][]httpx.H
}

func (h *handler) loadConstants(groups ...string) *constantSet {
	cs := &constantSet{
		labels:  map[string]map[string]string{},
		warna:   map[string]map[string]string{},
		options: map[string][]httpx.H{},
	}
	if len(groups) == 0 {
		return cs
	}
	var rows []struct {
		Grup     string         `gorm:"column:grup"`
		Kode     string         `gorm:"column:kode"`
		Label    string         `gorm:"column:label"`
		Warna    sql.NullString `gorm:"column:warna"`
		IsActive bool           `gorm:"column:is_active"`
	}
	h.db().Table("konstanta").
		Select("grup, kode, label, warna, is_active").
		Where("grup IN ?", groups).
		Order("urutan, id").
		Scan(&rows)
	for _, row := range rows {
		if cs.labels[row.Grup] == nil {
			cs.labels[row.Grup] = map[string]string{}
			cs.warna[row.Grup] = map[string]string{}
		}
		// Labels/colors cover inactive rows so historical records still render;
		// dropdown options stay active-only.
		cs.labels[row.Grup][row.Kode] = row.Label
		cs.warna[row.Grup][row.Kode] = row.Warna.String
		if row.IsActive {
			cs.options[row.Grup] = append(cs.options[row.Grup], httpx.H{
				"value": row.Kode,
				"label": row.Label,
				"warna": nullableNS(row.Warna),
			})
		}
	}
	return cs
}

func (cs *constantSet) label(group, code string) any {
	if code == "" {
		return nil
	}
	if v, ok := cs.labels[group][code]; ok {
		return v
	}
	return code
}

func (cs *constantSet) color(group, code string) any {
	if code == "" {
		return nil
	}
	if v, ok := cs.warna[group][code]; ok && v != "" {
		return v
	}
	return nil
}

// ── pay periods ────────────────────────────────────────────────────────────

type payPeriod struct {
	ID          int64  `gorm:"column:id"`
	Name        string `gorm:"column:name"`
	PeriodYear  int    `gorm:"column:period_year"`
	PeriodMonth int    `gorm:"column:period_month"`
	StartDate   string `gorm:"column:start_date"`
	EndDate     string `gorm:"column:end_date"`
	IsSplit     bool   `gorm:"column:is_split"`
	Status      string `gorm:"column:status"`
}

const periodSelect = "id, name, period_year, period_month, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, is_split, status"

func (h *handler) periodByID(id int64) *payPeriod {
	var p payPeriod
	if err := h.db().Table("pay_periods").Select(periodSelect).
		Where("id = ? AND deleted_at IS NULL", id).Take(&p).Error; err != nil {
		return nil
	}
	return &p
}

func (h *handler) periodByCode(code string) *payPeriod {
	parts := strings.SplitN(strings.TrimSpace(code), "-", 2)
	if len(parts) != 2 {
		return nil
	}
	year, err1 := strconv.Atoi(parts[0])
	month, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return nil
	}
	var p payPeriod
	if err := h.db().Table("pay_periods").Select(periodSelect).
		Where("period_year = ? AND period_month = ? AND deleted_at IS NULL", year, month).
		Take(&p).Error; err != nil {
		return nil
	}
	return &p
}

// resolvePeriod mirrors EmployeePeriodService::resolvePeriod: unknown codes
// fall back to the period containing today, then to the latest started period,
// then to the earliest period.
func (h *handler) resolvePeriod(code string) *payPeriod {
	if p := h.periodByCode(code); p != nil {
		return p
	}
	var p payPeriod
	if err := h.db().Table("pay_periods").Select(periodSelect).
		Where("start_date <= ? AND deleted_at IS NULL", today()).
		Order("period_year DESC, period_month DESC").Take(&p).Error; err == nil {
		return &p
	}
	if err := h.db().Table("pay_periods").Select(periodSelect).
		Where("deleted_at IS NULL").Order("period_year ASC, period_month ASC").Take(&p).Error; err == nil {
		return &p
	}
	return nil
}

func (h *handler) previousPeriod(p *payPeriod) *payPeriod {
	var prev payPeriod
	err := h.db().Table("pay_periods").Select(periodSelect).
		Where("deleted_at IS NULL").
		Where("period_year < ? OR (period_year = ? AND period_month < ?)", p.PeriodYear, p.PeriodYear, p.PeriodMonth).
		Order("period_year DESC, period_month DESC").Take(&prev).Error
	if err != nil {
		return nil
	}
	return &prev
}

func (h *handler) periodForDate(date string) *payPeriod {
	var p payPeriod
	err := h.db().Table("pay_periods").Select(periodSelect).
		Where("start_date <= ? AND end_date >= ? AND deleted_at IS NULL", date, date).
		Order("start_date DESC").Take(&p).Error
	if err != nil {
		return nil
	}
	return &p
}

func (h *handler) allPeriods() []payPeriod {
	var rows []payPeriod
	h.db().Table("pay_periods").Select(periodSelect).
		Where("deleted_at IS NULL").Order("period_year, period_month").Scan(&rows)
	if rows == nil {
		rows = []payPeriod{}
	}
	return rows
}

func (p *payPeriod) code() string {
	return fmt.Sprintf("%04d-%02d", p.PeriodYear, p.PeriodMonth)
}

func periodPayload(p *payPeriod) httpx.H {
	if p == nil {
		return nil
	}
	return httpx.H{
		"id":           p.ID,
		"code":         p.code(),
		"name":         p.Name,
		"period_year":  p.PeriodYear,
		"period_month": p.PeriodMonth,
		"start_date":   p.StartDate,
		"end_date":     p.EndDate,
	}
}

func periodBrief(p *payPeriod) httpx.H {
	if p == nil {
		return nil
	}
	return httpx.H{
		"id":         p.ID,
		"name":       p.Name,
		"start_date": p.StartDate,
		"end_date":   p.EndDate,
	}
}

var shortMonths = []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func shortMonth(month int) string {
	if month >= 1 && month <= 12 {
		return shortMonths[month]
	}
	return strconv.Itoa(month)
}

// ── employees & placements ─────────────────────────────────────────────────

type employeeLite struct {
	ID           int64          `gorm:"column:id"`
	EmployeeCode string         `gorm:"column:employee_code"`
	Nip          sql.NullString `gorm:"column:nip"`
	Nik          sql.NullString `gorm:"column:nik"`
	Name         string         `gorm:"column:name"`
	Photo        sql.NullString `gorm:"column:photo"`
	IsActive     bool           `gorm:"column:is_active"`
	NoUrut       sql.NullInt64  `gorm:"column:no_urut"`
}

func photoURL(p sql.NullString) any {
	if !p.Valid || p.String == "" {
		return nil
	}
	return "/storage/" + strings.TrimLeft(p.String, "/")
}

func (e employeeLite) basePayload() httpx.H {
	return httpx.H{
		"id":            e.ID,
		"employee_code": e.EmployeeCode,
		"nip":           nullableNS(e.Nip),
		"nik":           nullableNS(e.Nik),
		"name":          e.Name,
		"photo_url":     photoURL(e.Photo),
		"is_active":     e.IsActive,
	}
}

func (h *handler) employeeByID(id int64) *employeeLite {
	var e employeeLite
	err := h.db().Table("employees").
		Select("id, employee_code, nip, nik, name, photo, is_active, no_urut").
		Where("id = ? AND deleted_at IS NULL", id).Take(&e).Error
	if err != nil {
		return nil
	}
	return &e
}

type historyRow struct {
	ID               int64          `gorm:"column:id"`
	EmployeeID       int64          `gorm:"column:employee_id"`
	WorkBaseID       sql.NullInt64  `gorm:"column:work_base_id"`
	DepartmentID     sql.NullInt64  `gorm:"column:department_id"`
	PositionID       sql.NullInt64  `gorm:"column:position_id"`
	EmploymentStatus sql.NullString `gorm:"column:employment_status"`
	ContractType     sql.NullString `gorm:"column:contract_type"`
	WorkBaseCode     sql.NullString `gorm:"column:work_base_code"`
	WorkBaseName     sql.NullString `gorm:"column:work_base_name"`
	DepartmentName   sql.NullString `gorm:"column:department_name"`
	PositionName     sql.NullString `gorm:"column:position_name"`
	StartDate        string         `gorm:"column:start_date"`
	EndDate          sql.NullString `gorm:"column:end_date"`
	ActualEnd        sql.NullString `gorm:"column:actual_end"`
	TenureStartDate  sql.NullString `gorm:"column:tenure_start_date"`
	ChangeReason     sql.NullString `gorm:"column:change_reason"`
}

const historySelect = `wh.id, wh.employee_id, wh.work_base_id, wh.department_id, wh.position_id,
	wh.employment_status, wh.contract_type, wh.change_reason,
	wb.code AS work_base_code, wb.name AS work_base_name,
	d.name AS department_name, p.name AS position_name,
	DATE_FORMAT(wh.start_date,'%Y-%m-%d') AS start_date,
	DATE_FORMAT(wh.end_date,'%Y-%m-%d') AS end_date,
	DATE_FORMAT(wh.actual_end,'%Y-%m-%d') AS actual_end,
	DATE_FORMAT(wh.tenure_start_date,'%Y-%m-%d') AS tenure_start_date`

func (h *handler) historiesFor(ids []int64) map[int64]historyRows {
	return h.historiesForDB(h.db(), ids)
}

func (h *handler) historiesForDB(db *gorm.DB, ids []int64) map[int64]historyRows {
	out := map[int64]historyRows{}
	if len(ids) == 0 {
		return out
	}
	var rows []historyRow
	db.Table("employee_work_histories wh").
		Select(historySelect).
		Joins("LEFT JOIN work_bases wb ON wb.id = wh.work_base_id").
		Joins("LEFT JOIN departments d ON d.id = wh.department_id").
		Joins("LEFT JOIN positions p ON p.id = wh.position_id").
		Where("wh.employee_id IN ? AND wh.deleted_at IS NULL", ids).
		Order("wh.start_date DESC, wh.id DESC").
		Scan(&rows)
	for _, row := range rows {
		out[row.EmployeeID] = append(out[row.EmployeeID], row)
	}
	return out
}

type historyRows []historyRow

func (rows historyRows) current() *historyRow {
	for i := range rows {
		if !rows[i].EndDate.Valid || rows[i].EndDate.String == "" {
			return &rows[i]
		}
	}
	return nil
}

// effective returns the placement valid on a date (start <= date and end >= date).
func (rows historyRows) effective(date string) *historyRow {
	for i := range rows {
		if rows[i].StartDate <= date && (!rows[i].EndDate.Valid || rows[i].EndDate.String == "" || rows[i].EndDate.String >= date) {
			return &rows[i]
		}
	}
	return nil
}

func (rows historyRows) latest() *historyRow {
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

// workedOn implements EmployeeWorkHistory::workedOn for one date.
func (row *historyRow) workedOn(date string) bool {
	if row == nil || row.StartDate > date {
		return false
	}
	if row.ActualEnd.Valid && row.ActualEnd.String != "" {
		return row.ActualEnd.String >= date
	}
	return !row.EndDate.Valid || row.EndDate.String == "" || row.EndDate.String >= date
}

func (h *handler) periodMemberIDs(periodID int64, workBaseID *int64) []int64 {
	var ids []int64
	q := h.db().Table("employee_period_members").Where("pay_period_id = ?", periodID)
	if workBaseID != nil && *workBaseID > 0 {
		q = q.Where("work_base_id = ?", *workBaseID)
	} else if workBaseID == nil {
		q = q.Where("work_base_id IS NULL")
	}
	q.Pluck("employee_id", &ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

// latestWorkBaseIDs returns employee ids whose latest placement (open or closed)
// is in the given work base (Employee::latestInWorkBase()).
func (h *handler) latestWorkBaseIDs(workBaseID int64) []int64 {
	var ids []int64
	h.db().Raw(`SELECT wh.employee_id FROM employee_work_histories wh
		WHERE wh.deleted_at IS NULL AND wh.work_base_id = ?
		  AND NOT EXISTS (
			SELECT 1 FROM employee_work_histories newer
			WHERE newer.employee_id = wh.employee_id AND newer.deleted_at IS NULL
			  AND (newer.start_date > wh.start_date
			       OR (newer.start_date = wh.start_date AND newer.id > wh.id))
		  )`, workBaseID).Scan(&ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

func (h *handler) workBaseExists(id int64) bool {
	var n int64
	h.db().Table("work_bases").Where("id = ? AND deleted_at IS NULL", id).Count(&n)
	return n > 0
}

// ── salary components & values ─────────────────────────────────────────────

type componentDef struct {
	ID          int64  `gorm:"column:id"`
	Code        string `gorm:"column:code"`
	Name        string `gorm:"column:name"`
	Type        string `gorm:"column:type"`
	Template    string `gorm:"column:template"`
	Urutan      int    `gorm:"column:urutan"`
	Konfigurasi []byte `gorm:"column:konfigurasi"`
}

type componentConfig struct {
	Kolom   string  `json:"kolom"`
	Nominal float64 `json:"nominal"`
	Child   string  `json:"child"`
	Tingkat []struct {
		MinTahun int     `json:"min_tahun"`
		Nominal  float64 `json:"nominal"`
	} `json:"tingkat"`
}

func (c componentDef) config() componentConfig {
	var cfg componentConfig
	if len(c.Konfigurasi) > 0 {
		_ = json.Unmarshal(c.Konfigurasi, &cfg)
	}
	return cfg
}

func (c componentDef) upperCode() string { return strings.ToUpper(strings.TrimSpace(c.Code)) }

var valueColumns = []string{
	"gaji_pokok", "tunjangan", "tunjangan_masa_kerja", "tunjangan_lain",
	"premi", "insentif", "extra_1", "extra_2",
}

func (h *handler) activeComponents() []componentDef {
	var rows []componentDef
	h.db().Table("salary_components").
		Select("id, code, name, type, template, urutan, konfigurasi").
		Where("is_active = 1 AND deleted_at IS NULL").
		Order("urutan, id").Scan(&rows)
	if rows == nil {
		rows = []componentDef{}
	}
	return rows
}

func (h *handler) entitlementsFor(periodID int64, employeeIDs []int64) map[int64][]componentDef {
	return h.entitlementsForDB(h.db(), periodID, employeeIDs)
}

func (h *handler) entitlementsForDB(db *gorm.DB, periodID int64, employeeIDs []int64) map[int64][]componentDef {
	out := map[int64][]componentDef{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID  int64  `gorm:"column:employee_id"`
		ID          int64  `gorm:"column:id"`
		Code        string `gorm:"column:code"`
		Name        string `gorm:"column:name"`
		Type        string `gorm:"column:type"`
		Template    string `gorm:"column:template"`
		Urutan      int    `gorm:"column:urutan"`
		Konfigurasi []byte `gorm:"column:konfigurasi"`
	}
	db.Table("employee_salary_components esc").
		Select(`esc.employee_id, sc.id, sc.code, sc.name, sc.type, sc.template, sc.urutan, sc.konfigurasi`).
		Joins("JOIN salary_components sc ON sc.id = esc.salary_component_id AND sc.deleted_at IS NULL").
		Where("esc.pay_period_id = ? AND esc.employee_id IN ?", periodID, employeeIDs).
		Order("sc.urutan, sc.id").Scan(&rows)
	for _, row := range rows {
		out[row.EmployeeID] = append(out[row.EmployeeID], componentDef{
			ID: row.ID, Code: row.Code, Name: row.Name, Type: row.Type,
			Template: row.Template, Urutan: row.Urutan, Konfigurasi: row.Konfigurasi,
		})
	}
	return out
}

type salaryRecordRow struct {
	ID                 int64          `gorm:"column:id"`
	EmployeeID         int64          `gorm:"column:employee_id"`
	GajiPokok          float64        `gorm:"column:gaji_pokok"`
	Tunjangan          float64        `gorm:"column:tunjangan"`
	TunjanganMasaKerja float64        `gorm:"column:tunjangan_masa_kerja"`
	TunjanganLain      float64        `gorm:"column:tunjangan_lain"`
	Premi              float64        `gorm:"column:premi"`
	Insentif           float64        `gorm:"column:insentif"`
	Extra1             float64        `gorm:"column:extra_1"`
	Extra2             float64        `gorm:"column:extra_2"`
	EffectiveDate      string         `gorm:"column:effective_date"`
	EndDate            sql.NullString `gorm:"column:end_date"`
	ChangeType         sql.NullString `gorm:"column:change_type"`
	ChangeTypeLabel    sql.NullString `gorm:"column:change_type_label"`
	ChangeTypeWarna    sql.NullString `gorm:"column:change_type_warna"`
	LetterNumber       sql.NullString `gorm:"column:letter_number"`
	Reason             sql.NullString `gorm:"column:reason"`
	IsLatest           bool           `gorm:"column:is_latest"`
}

const salaryRecordSelect = `id, employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, tunjangan_lain,
	premi, insentif, extra_1, extra_2,
	DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective_date,
	DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
	change_type, letter_number, reason, is_latest`

func (r salaryRecordRow) value(column string) float64 {
	switch column {
	case "gaji_pokok":
		return r.GajiPokok
	case "tunjangan":
		return r.Tunjangan
	case "tunjangan_masa_kerja":
		return r.TunjanganMasaKerja
	case "tunjangan_lain":
		return r.TunjanganLain
	case "premi":
		return r.Premi
	case "insentif":
		return r.Insentif
	case "extra_1":
		return r.Extra1
	case "extra_2":
		return r.Extra2
	}
	return 0
}

// salaryCutoffDate returns the date used to pick the employee_salaries record
// for a pay period: period end date, falling back to start date when end is empty.
func salaryCutoffDate(p *payPeriod) string {
	if p == nil {
		return ""
	}
	if p.EndDate != "" {
		return p.EndDate
	}
	return p.StartDate
}

func (h *handler) salaryRecordsForBefore(employeeIDs []int64, date string) map[int64]salaryRecordRow {
	return h.salaryRecordsForBeforeDB(h.db(), employeeIDs, date)
}

func (h *handler) salaryRecordsForBeforeDB(db *gorm.DB, employeeIDs []int64, date string) map[int64]salaryRecordRow {
	out := map[int64]salaryRecordRow{}
	if len(employeeIDs) == 0 || date == "" {
		return out
	}
	var rows []salaryRecordRow
	db.Table("employee_salaries").Select(salaryRecordSelect).
		Where("employee_id IN ? AND effective_date <= ? AND deleted_at IS NULL", employeeIDs, date).
		Order("effective_date DESC, id DESC").Scan(&rows)
	for _, row := range rows {
		if _, seen := out[row.EmployeeID]; !seen {
			out[row.EmployeeID] = row
		}
	}
	return out
}

func componentNominal(c componentDef, rec *salaryRecordRow, period *payPeriod, tenureYears int) float64 {
	cfg := c.config()
	switch c.Template {
	case "konektor":
		if rec == nil {
			return 0
		}
		col := cfg.Kolom
		valid := false
		for _, v := range valueColumns {
			if v == col {
				valid = true
				break
			}
		}
		if !valid {
			return 0
		}
		return rec.value(col)
	case "nominal":
		return cfg.Nominal
	case "hitungan":
		if cfg.Child != "masa_kerja_bertingkat" {
			return 0
		}
		tiers := cfg.Tingkat
		sort.Slice(tiers, func(i, j int) bool { return tiers[i].MinTahun > tiers[j].MinTahun })
		for _, tier := range tiers {
			if tier.MinTahun <= tenureYears {
				return tier.Nominal
			}
		}
		return 0
	default:
		return 0
	}
}

// entitlementValues mirrors Employee::salaryValuesFrom — entitled components only.
func entitlementValues(comps []componentDef, rec *salaryRecordRow, period *payPeriod, tenureYears int) map[string]float64 {
	values := map[string]float64{}
	for _, c := range comps {
		code := c.upperCode()
		if code == "" {
			continue
		}
		values[code] = componentNominal(c, rec, period, tenureYears)
	}
	return values
}

func tenureYearsFor(hist *historyRow, until string) int {
	if hist == nil {
		return 0
	}
	start := hist.StartDate
	if hist.TenureStartDate.Valid && hist.TenureStartDate.String != "" {
		start = hist.TenureStartDate.String
	}
	return yearsBetween(start, until)
}
