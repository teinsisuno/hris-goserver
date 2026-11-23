package payroll

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

// ─── JSON body helpers ────────────────────────────────────────────────────

func decodeBody(r *http.Request) map[string]any {
	m := map[string]any{}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return map[string]any{}
	}
	if m == nil {
		m = map[string]any{}
	}
	return m
}

func keyPresent(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func asString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case nil:
		return "", false
	}
	return "", false
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		if err == nil {
			return f, true
		}
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err == nil {
			return f, true
		}
	}
	return 0, false
}

func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return int(n), true
		}
		if f, err := x.Float64(); err == nil {
			return int(f), true
		}
	case float64:
		return int(x), true
	case int:
		return x, true
	case int64:
		return int(x), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		if err == nil {
			return n, true
		}
	}
	return 0, false
}

func asBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case json.Number:
		n, _ := x.Int64()
		return n != 0, true
	case float64:
		return x != 0, true
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true", "on", "yes":
			return true, true
		case "0", "false", "off", "no", "":
			return false, true
		}
	}
	return false, false
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	return m
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func invalid(w http.ResponseWriter, field, msg string) {
	httpx.Validation(w, map[string][]string{field: {msg}})
}

// ─── Misc ─────────────────────────────────────────────────────────────────

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b)
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32]
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func ceil100(v float64) float64 {
	return math.Ceil(v/100) * 100
}

func today() string {
	return time.Now().Format("2006-01-02")
}

func queryInt64(r *http.Request, key string) int64 {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func formatDate(t time.Time) string { return t.Format("2006-01-02") }

func endOfMonth(s string) string {
	t, ok := parseDate(s)
	if !ok {
		return s
	}
	return formatDate(time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()))
}

func startOfMonth(s string) string {
	t, ok := parseDate(s)
	if !ok {
		return s
	}
	return formatDate(time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()))
}

func addDays(s string, days int) string {
	t, ok := parseDate(s)
	if !ok {
		return s
	}
	return formatDate(t.AddDate(0, 0, days))
}

func daysBetween(a, b string) int {
	ta, ok1 := parseDate(a)
	tb, ok2 := parseDate(b)
	if !ok1 || !ok2 {
		return 0
	}
	return int(tb.Sub(ta).Hours() / 24)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func strOrDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func isoTime(v sql.NullString) any {
	if !v.Valid || v.String == "" {
		return nil
	}
	if t, err := time.Parse("2006-01-02 15:04:05", v.String); err == nil {
		return t.Format(time.RFC3339)
	}
	return v.String
}

func dateTimeNow() string { return time.Now().Format("2006-01-02 15:04:05") }

// ─── Period ───────────────────────────────────────────────────────────────

type PeriodData struct {
	ID          int64
	UUID        string
	Name        string
	Year        int
	Month       int
	StartDate   string
	EndDate     string
	TanggalGaji string
	IsSplit     bool
	Status      string
	CreatedBy   int64
	UpdatedBy   int64
	CreatedAt   string
	UpdatedAt   string
}

func LoadPeriod(db *gorm.DB, id int64) (*PeriodData, bool) {
	var row struct {
		ID          int64  `gorm:"column:id"`
		UUID        string `gorm:"column:uuid"`
		Name        string `gorm:"column:name"`
		Year        int    `gorm:"column:period_year"`
		Month       int    `gorm:"column:period_month"`
		StartDate   string `gorm:"column:start_date"`
		EndDate     string `gorm:"column:end_date"`
		TanggalGaji string `gorm:"column:tanggal_penggajian"`
		IsSplit     int    `gorm:"column:is_split"`
		Status      string `gorm:"column:status"`
		CreatedBy   int64  `gorm:"column:created_by"`
		UpdatedBy   int64  `gorm:"column:updated_by"`
		CreatedAt   string `gorm:"column:created_at"`
		UpdatedAt   string `gorm:"column:updated_at"`
	}
	err := db.Table("pay_periods").
		Select(`id, uuid, name, period_year, period_month,
			COALESCE(DATE_FORMAT(start_date,'%Y-%m-%d'),'') AS start_date,
			COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date,
			COALESCE(DATE_FORMAT(tanggal_penggajian,'%Y-%m-%d'),'') AS tanggal_penggajian,
			is_split, status, COALESCE(created_by,0) AS created_by, COALESCE(updated_by,0) AS updated_by,
			COALESCE(DATE_FORMAT(created_at,'%Y-%m-%d %H:%i:%s'),'') AS created_at,
			COALESCE(DATE_FORMAT(updated_at,'%Y-%m-%d %H:%i:%s'),'') AS updated_at`).
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil {
		return nil, false
	}
	return &PeriodData{
		ID: row.ID, UUID: row.UUID, Name: row.Name, Year: row.Year, Month: row.Month,
		StartDate: row.StartDate, EndDate: row.EndDate, TanggalGaji: row.TanggalGaji,
		IsSplit: row.IsSplit != 0, Status: row.Status,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, true
}

func PeriodByMonth(db *gorm.DB, year, month int) *PeriodData {
	var id int64
	err := db.Table("pay_periods").Select("id").
		Where("period_year = ? AND period_month = ? AND deleted_at IS NULL", year, month).
		Scan(&id).Error
	if err != nil || id == 0 {
		return nil
	}
	p, _ := LoadPeriod(db, id)
	return p
}

func PeriodByDate(db *gorm.DB, date string) *PeriodData {
	var id int64
	_ = db.Table("pay_periods").Select("id").
		Where("DATE(start_date) <= ? AND DATE(end_date) >= ? AND deleted_at IS NULL", date, date).
		Order("start_date DESC").Scan(&id).Error
	if id == 0 {
		// Same fallback as PayPeriod::forDate(): last period that already started.
		_ = db.Table("pay_periods").Select("id").
			Where("DATE(start_date) <= ? AND deleted_at IS NULL", date).
			Order("start_date DESC").Scan(&id).Error
		if id == 0 {
			return nil
		}
	}
	p, _ := LoadPeriod(db, id)
	return p
}

func workBaseExists(db *gorm.DB, id int64) bool {
	var n int64
	db.Table("work_bases").Where("id = ? AND deleted_at IS NULL", id).Count(&n)
	return n > 0
}

type WorkBaseData struct {
	ID        int64
	Code      string
	Name      string
	IsPrimary bool
}

func LoadWorkBase(db *gorm.DB, id int64) (*WorkBaseData, bool) {
	var row struct {
		ID        int64  `gorm:"column:id"`
		Code      string `gorm:"column:code"`
		Name      string `gorm:"column:name"`
		IsPrimary int    `gorm:"column:is_primary"`
	}
	err := db.Table("work_bases").Select("id, code, name, is_primary").
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil {
		return nil, false
	}
	return &WorkBaseData{ID: row.ID, Code: row.Code, Name: row.Name, IsPrimary: row.IsPrimary != 0}, true
}

func primaryWorkBaseID(db *gorm.DB) int64 {
	var id int64
	_ = db.Table("work_bases").Select("id").Where("is_primary = 1 AND deleted_at IS NULL").
		Order("id").Scan(&id).Error
	return id
}

// ─── Payroll config (fixed days / sections) ───────────────────────────────

func FixedWorkingDay(db *gorm.DB) int {
	var v sql.NullInt64
	db.Table("system_settings").Select("fixed_working_day").
		Where("`key` = ?", "payroll_config").Limit(1).Scan(&v)
	if v.Valid && v.Int64 > 0 {
		return int(v.Int64)
	}
	return 25
}

func SplitDays(db *gorm.DB) map[string]int {
	out := map[string]int{}
	var raw sql.NullString
	db.Table("system_settings").Select("value").
		Where("`key` = ?", "payroll_config").Limit(1).Scan(&raw)
	if raw.Valid && raw.String != "" {
		var m map[string]any
		if json.Unmarshal([]byte(raw.String), &m) == nil {
			for k, v := range m {
				if n, ok := asInt(v); ok {
					out[k] = n
				}
			}
		}
	}
	return out
}

func defaultPayrollConfig() map[string]any {
	return map[string]any{
		"sections": map[string]any{
			"A": []any{"ALL IN", "AUTO SPV"},
			"B": []any{"JAKARTA", "PRODUKSI", "SECURITY", "DRIVER"},
		},
		"section_labels": map[string]any{
			"A": "A. KARYAWAN ALL IN",
			"B": "B. KARYAWAN BULANAN PRINT",
		},
	}
}

func payrollConfig(db *gorm.DB) map[string]any {
	var raw sql.NullString
	db.Table("payroll_configs").Select("config").
		Where("config_type = ?", "gaji_karyawan").Limit(1).Scan(&raw)
	if raw.Valid && raw.String != "" {
		var m map[string]any
		if json.Unmarshal([]byte(raw.String), &m) == nil && m != nil {
			return m
		}
	}
	return defaultPayrollConfig()
}

type section struct {
	Key   string
	Label string
	Codes []string
}

func gajiSections(db *gorm.DB) []section {
	cfg := payrollConfig(db)
	labels := asMap(cfg["section_labels"])
	raw := cfg["sections"]
	out := []section{}

	if list, ok := raw.([]any); ok {
		for i, item := range list {
			m := asMap(item)
			key, _ := asString(m["key"])
			if key == "" {
				key = string(rune('A' + i))
			}
			label, _ := asString(m["label"])
			if label == "" {
				label, _ = asString(labels[key])
			}
			if label == "" {
				label = defaultSectionLabel(key)
			}
			codes := []string{}
			for _, c := range asList(m["codes"]) {
				if s, ok := asString(c); ok {
					codes = append(codes, s)
				}
			}
			out = append(out, section{Key: key, Label: label, Codes: codes})
		}
		return out
	}

	if m, ok := raw.(map[string]any); ok {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			label, _ := asString(labels[k])
			if label == "" {
				label = defaultSectionLabel(k)
			}
			codes := []string{}
			for _, c := range asList(m[k]) {
				if s, ok := asString(c); ok {
					codes = append(codes, s)
				}
			}
			out = append(out, section{Key: k, Label: label, Codes: codes})
		}
	}
	return out
}

func defaultSectionLabel(key string) string {
	switch key {
	case "A":
		return "A. KARYAWAN ALL IN"
	case "B":
		return "B. KARYAWAN BULANAN PRINT"
	}
	return key
}

func includedGroupCodes(db *gorm.DB) []string {
	codes := []string{}
	seen := map[string]bool{}
	for _, sec := range gajiSections(db) {
		for _, c := range sec.Codes {
			if !seen[c] {
				seen[c] = true
				codes = append(codes, c)
			}
		}
	}
	return codes
}

func gajiIncludesGroups(db *gorm.DB, groupCodes []string) bool {
	included := includedGroupCodes(db)
	for _, g := range groupCodes {
		if containsString(included, g) {
			return true
		}
	}
	return false
}

// sectionForSegment returns the section whose key matches the requested segment.
func sectionForSegment(db *gorm.DB, segment string) *section {
	for _, sec := range gajiSections(db) {
		if sec.Key == segment {
			s := sec
			return &s
		}
	}
	return nil
}

// ─── Membership ───────────────────────────────────────────────────────────

func periodMemberIDs(db *gorm.DB, periodID, workBaseID int64) []int64 {
	ids := []int64{}
	q := db.Table("employee_period_members").Where("pay_period_id = ?", periodID)
	if workBaseID > 0 {
		q = q.Where("work_base_id = ?", workBaseID)
	}
	q.Order("id").Pluck("employee_id", &ids)
	return ids
}

func groupCodesFor(db *gorm.DB, employeeIDs []int64) map[int64]string {
	out := map[int64]string{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
	}
	db.Table("employee_group_members m").
		Select("m.employee_id, gm.code").
		Joins("JOIN employee_group_masters gm ON gm.id = m.employee_group_master_id").
		Where("m.employee_id IN ? AND m.deleted_at IS NULL AND gm.deleted_at IS NULL AND gm.group_label = ?",
			employeeIDs, "MANAJEMEN GAJI").
		Order("m.id").Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = r.Code
	}
	return out
}

func payrollMemberIDs(db *gorm.DB, periodID, workBaseID int64) []int64 {
	memberIDs := periodMemberIDs(db, periodID, workBaseID)
	if len(memberIDs) == 0 {
		return memberIDs
	}
	included := includedGroupCodes(db)
	if len(included) == 0 {
		return []int64{}
	}
	codes := groupCodesFor(db, memberIDs)
	out := []int64{}
	for _, id := range memberIDs {
		if code, ok := codes[id]; ok && containsString(included, code) {
			out = append(out, id)
		}
	}
	return out
}

func excludedSummary(db *gorm.DB, periodID, workBaseID int64) (int, []string) {
	members := periodMemberIDs(db, periodID, workBaseID)
	participating := payrollMemberIDs(db, periodID, workBaseID)
	inParticipating := map[int64]bool{}
	for _, id := range participating {
		inParticipating[id] = true
	}
	excluded := []int64{}
	for _, id := range members {
		if !inParticipating[id] {
			excluded = append(excluded, id)
		}
	}
	groups := []string{}
	if len(excluded) == 0 {
		return 0, groups
	}
	included := includedGroupCodes(db)
	codes := groupCodesFor(db, excluded)
	seen := map[string]bool{}
	for _, id := range excluded {
		code := codes[id]
		if code == "" {
			if !seen["TANPA GROUP"] {
				seen["TANPA GROUP"] = true
				groups = append(groups, "TANPA GROUP")
			}
			continue
		}
		if containsString(included, code) {
			continue
		}
		if !seen[code] {
			seen[code] = true
			groups = append(groups, code)
		}
	}
	sort.Strings(groups)
	return len(excluded), groups
}

// ─── Employees ────────────────────────────────────────────────────────────

type EmployeeInfo struct {
	ID              int64
	Code            string
	Nip             string
	Name            string
	Nik             string
	NoUrut          int
	HasNoUrut       bool
	Gender          string
	Department      string
	Position        string
	JoinDate        string
	BankName        string
	BankAccountNo   string
	BankAccountName string
	BankCabang      string
	Npwp            string
	HasNpwp         bool
	Ptkp            string
	BpjsTKNo        string
	BpjsKesNo       string
}

func loadEmployees(db *gorm.DB, ids []int64) map[int64]*EmployeeInfo {
	out := map[int64]*EmployeeInfo{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID              int64  `gorm:"column:id"`
		Code            string `gorm:"column:employee_code"`
		Nip             string `gorm:"column:nip"`
		Name            string `gorm:"column:name"`
		Nik             string `gorm:"column:nik"`
		NoUrut          int    `gorm:"column:no_urut"`
		Gender          string `gorm:"column:gender"`
		Department      string `gorm:"column:department"`
		Position        string `gorm:"column:position"`
		JoinDate        string `gorm:"column:join_date"`
		BankName        string `gorm:"column:bank_name"`
		BankAccountNo   string `gorm:"column:bank_account_number"`
		BankAccountName string `gorm:"column:bank_account_name"`
		BankCabang      string `gorm:"column:bank_cabang"`
		Npwp            string `gorm:"column:npwp"`
		HasNpwp         int    `gorm:"column:has_npwp"`
		Ptkp            string `gorm:"column:ptkp"`
		BpjsTKNo        string `gorm:"column:bpjs_ketenagakerjaan"`
		BpjsKesNo       string `gorm:"column:bpjs_kesehatan"`
	}
	db.Table("employees e").
		Select(`e.id, e.employee_code, COALESCE(e.nip,'') AS nip, e.name, COALESCE(e.nik,'') AS nik,
			COALESCE(e.no_urut,0) AS no_urut,
			COALESCE(p.gender,'') AS gender, COALESCE(p.bank_name,'') AS bank_name,
			COALESCE(p.bank_account_number,'') AS bank_account_number,
			COALESCE(p.bank_account_name,'') AS bank_account_name,
			COALESCE(p.bank_cabang,'') AS bank_cabang,
			COALESCE(p.npwp,'') AS npwp, COALESCE(p.has_npwp,0) AS has_npwp,
			COALESCE(p.ptkp,'') AS ptkp,
			COALESCE(p.bpjs_ketenagakerjaan,'') AS bpjs_ketenagakerjaan,
			COALESCE(p.bpjs_kesehatan,'') AS bpjs_kesehatan,
			COALESCE(d.name,'') AS department, COALESCE(pos.name,'') AS position,
			COALESCE(DATE_FORMAT((SELECT MIN(wh3.start_date) FROM employee_work_histories wh3
				WHERE wh3.employee_id = e.id AND wh3.deleted_at IS NULL),'%Y-%m-%d'),'') AS join_date`).
		Joins("LEFT JOIN employee_profiles p ON p.employee_id = e.id AND p.deleted_at IS NULL").
		Joins(`LEFT JOIN employee_work_histories wh ON wh.id = (
			SELECT wh2.id FROM employee_work_histories wh2
			WHERE wh2.employee_id = e.id AND wh2.deleted_at IS NULL AND wh2.end_date IS NULL
			ORDER BY wh2.start_date DESC, wh2.id DESC LIMIT 1)`).
		Joins("LEFT JOIN departments d ON d.id = wh.department_id").
		Joins("LEFT JOIN positions pos ON pos.id = wh.position_id").
		Where("e.id IN ? AND e.deleted_at IS NULL", ids).
		Scan(&rows)
	for _, r := range rows {
		out[r.ID] = &EmployeeInfo{
			ID: r.ID, Code: r.Code, Nip: r.Nip, Name: r.Name, Nik: r.Nik,
			NoUrut: r.NoUrut, Gender: r.Gender,
			Department: r.Department, Position: r.Position, JoinDate: r.JoinDate,
			BankName: r.BankName, BankAccountNo: r.BankAccountNo,
			BankAccountName: r.BankAccountName, BankCabang: r.BankCabang,
			Npwp: r.Npwp, HasNpwp: r.HasNpwp != 0, Ptkp: r.Ptkp,
			BpjsTKNo: r.BpjsTKNo, BpjsKesNo: r.BpjsKesNo,
		}
	}
	return out
}

// ─── Salary resolver (same formula as Employee::componentValue) ───────────

var salaryValueColumns = map[string]bool{
	"gaji_pokok": true, "tunjangan": true, "tunjangan_masa_kerja": true,
	"tunjangan_lain": true, "premi": true, "insentif": true, "extra_1": true, "extra_2": true,
}

type salaryComponentRow struct {
	Code        string `gorm:"column:code"`
	Template    string `gorm:"column:template"`
	Konfigurasi string `gorm:"column:konfigurasi"`
}

// SalaryValues resolves every salary component the employee is entitled to in
// the given pay period, matching Employee::salaryValuesFrom().
func SalaryValues(db *gorm.DB, employeeID, periodID int64) map[string]float64 {
	out := map[string]float64{}
	period, ok := LoadPeriod(db, periodID)
	if !ok {
		return out
	}

	var comps []salaryComponentRow
	db.Table("employee_salary_components esc").
		Select("sc.code, sc.template, COALESCE(sc.konfigurasi,'') AS konfigurasi").
		Joins("JOIN salary_components sc ON sc.id = esc.salary_component_id AND sc.deleted_at IS NULL").
		Where("esc.employee_id = ? AND esc.pay_period_id = ?", employeeID, periodID).
		Scan(&comps)
	if len(comps) == 0 {
		return out
	}

	record := salaryRecord(db, employeeID, period.StartDate)
	tenureYears, hasTenure := tenureYearsAt(db, employeeID, period.EndDate)

	for _, c := range comps {
		code := strings.ToUpper(strings.TrimSpace(c.Code))
		if code == "" {
			continue
		}
		var konf map[string]any
		if c.Konfigurasi != "" {
			_ = json.Unmarshal([]byte(c.Konfigurasi), &konf)
		}
		if konf == nil {
			konf = map[string]any{}
		}
		switch c.Template {
		case "konektor":
			col, _ := asString(konf["kolom"])
			if salaryValueColumns[col] {
				out[code] = record[col]
			} else {
				out[code] = 0
			}
		case "nominal":
			v, _ := asFloat(konf["nominal"])
			out[code] = v
		case "hitungan":
			if child, _ := asString(konf["child"]); child == "masa_kerja_bertingkat" && hasTenure {
				best := 0.0
				bestMin := -1
				for _, item := range asList(konf["tingkat"]) {
					m := asMap(item)
					minYears, ok1 := asInt(m["min_tahun"])
					nominal, ok2 := asFloat(m["nominal"])
					if !ok1 || !ok2 {
						continue
					}
					if minYears <= tenureYears && minYears > bestMin {
						bestMin = minYears
						best = nominal
					}
				}
				out[code] = best
			} else {
				out[code] = 0
			}
		default:
			out[code] = 0
		}
	}
	return out
}

func salaryRecord(db *gorm.DB, employeeID int64, effectiveOn string) map[string]float64 {
	out := map[string]float64{}
	if effectiveOn == "" {
		return out
	}
	var row struct {
		GajiPokok          float64 `gorm:"column:gaji_pokok"`
		Tunjangan          float64 `gorm:"column:tunjangan"`
		TunjanganMasaKerja float64 `gorm:"column:tunjangan_masa_kerja"`
		TunjanganLain      float64 `gorm:"column:tunjangan_lain"`
		Premi              float64 `gorm:"column:premi"`
		Insentif           float64 `gorm:"column:insentif"`
		Extra1             float64 `gorm:"column:extra_1"`
		Extra2             float64 `gorm:"column:extra_2"`
	}
	err := db.Table("employee_salaries").
		Select("gaji_pokok, tunjangan, tunjangan_masa_kerja, tunjangan_lain, premi, insentif, extra_1, extra_2").
		Where("employee_id = ? AND deleted_at IS NULL AND DATE(effective_date) <= ?", employeeID, effectiveOn).
		Order("effective_date DESC, id DESC").Limit(1).Take(&row).Error
	if err != nil {
		return out
	}
	out["gaji_pokok"] = row.GajiPokok
	out["tunjangan"] = row.Tunjangan
	out["tunjangan_masa_kerja"] = row.TunjanganMasaKerja
	out["tunjangan_lain"] = row.TunjanganLain
	out["premi"] = row.Premi
	out["insentif"] = row.Insentif
	out["extra_1"] = row.Extra1
	out["extra_2"] = row.Extra2
	return out
}

// SalaryRecordID returns the employee_salaries row effective in the period.
func SalaryRecordID(db *gorm.DB, employeeID, periodID int64) int64 {
	period, ok := LoadPeriod(db, periodID)
	if !ok || period.StartDate == "" {
		return 0
	}
	var id int64
	_ = db.Table("employee_salaries").Select("id").
		Where("employee_id = ? AND deleted_at IS NULL AND DATE(effective_date) <= ?", employeeID, period.StartDate).
		Order("effective_date DESC, id DESC").Limit(1).Scan(&id).Error
	return id
}

func SalaryNominal(db *gorm.DB, employeeID, periodID int64, code string) float64 {
	return SalaryValues(db, employeeID, periodID)[strings.ToUpper(code)]
}

func tenureYearsAt(db *gorm.DB, employeeID int64, until string) (int, bool) {
	if until == "" {
		until = today()
	}
	var raw sql.NullString
	_ = db.Table("employee_work_histories").Select("DATE_FORMAT(COALESCE(tenure_start_date, start_date),'%Y-%m-%d')").
		Where("employee_id = ? AND deleted_at IS NULL AND end_date IS NULL", employeeID).
		Order("start_date DESC, id DESC").Limit(1).Scan(&raw)
	if !raw.Valid || raw.String == "" {
		_ = db.Table("employee_work_histories").Select("DATE_FORMAT(COALESCE(tenure_start_date, start_date),'%Y-%m-%d')").
			Where("employee_id = ? AND deleted_at IS NULL", employeeID).
			Order("start_date DESC, id DESC").Limit(1).Scan(&raw)
	}
	if !raw.Valid || raw.String == "" {
		return 0, false
	}
	start, ok1 := parseDate(raw.String)
	end, ok2 := parseDate(until)
	if !ok1 || !ok2 || start.After(end) {
		return 0, false
	}
	years := end.Year() - start.Year()
	if end.Month() < start.Month() || (end.Month() == start.Month() && end.Day() < start.Day()) {
		years--
	}
	if years < 0 {
		years = 0
	}
	return years, true
}

// ─── Kasbon / BPJS ────────────────────────────────────────────────────────

func kasbonForPeriod(db *gorm.DB, periodID int64) map[int64]float64 {
	out := map[int64]float64{}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Amount     float64 `gorm:"column:amount"`
	}
	db.Table("employee_kasbon").Select("employee_id, amount").
		Where("pay_period_id = ? AND deleted_at IS NULL", periodID).Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = r.Amount
	}
	return out
}

type bpjsEmployee struct {
	EmployerJHT       float64 `gorm:"column:employer_jht"`
	EmployerJKK       float64 `gorm:"column:employer_jkk"`
	EmployerJKM       float64 `gorm:"column:employer_jkm"`
	EmployerKesehatan float64 `gorm:"column:employer_kesehatan"`
	EmployerJP        float64 `gorm:"column:employer_jp"`
	EmployeeJHT       float64 `gorm:"column:employee_jht"`
	EmployeeKesehatan float64 `gorm:"column:employee_kesehatan"`
	EmployeeJP        float64 `gorm:"column:employee_jp"`
}

func bpjsForPeriod(db *gorm.DB, periodID int64) map[int64]bpjsEmployee {
	out := map[int64]bpjsEmployee{}
	var rows []struct {
		EmployeeID        int64   `gorm:"column:employee_id"`
		EmployerJHT       float64 `gorm:"column:employer_jht"`
		EmployerJKK       float64 `gorm:"column:employer_jkk"`
		EmployerJKM       float64 `gorm:"column:employer_jkm"`
		EmployerKesehatan float64 `gorm:"column:employer_kesehatan"`
		EmployerJP        float64 `gorm:"column:employer_jp"`
		EmployeeJHT       float64 `gorm:"column:employee_jht"`
		EmployeeKesehatan float64 `gorm:"column:employee_kesehatan"`
		EmployeeJP        float64 `gorm:"column:employee_jp"`
	}
	db.Table("employee_bpjs").
		Select(`employee_id, employer_jht, employer_jkk, employer_jkm, employer_kesehatan, employer_jp,
			employee_jht, employee_kesehatan, employee_jp`).
		Where("pay_period_id = ? AND deleted_at IS NULL", periodID).Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = bpjsEmployee{
			EmployerJHT: r.EmployerJHT, EmployerJKK: r.EmployerJKK, EmployerJKM: r.EmployerJKM,
			EmployerKesehatan: r.EmployerKesehatan, EmployerJP: r.EmployerJP,
			EmployeeJHT: r.EmployeeJHT, EmployeeKesehatan: r.EmployeeKesehatan, EmployeeJP: r.EmployeeJP,
		}
	}
	return out
}

// SalaryValuesBatch resolves salary components for many employees at once.
// It follows exactly the same rules as SalaryValues()/Employee::componentValue,
// but issues a fixed number of queries instead of four per employee.
func SalaryValuesBatch(db *gorm.DB, employeeIDs []int64, periodID int64) map[int64]map[string]float64 {
	out := map[int64]map[string]float64{}
	for _, id := range employeeIDs {
		out[id] = map[string]float64{}
	}
	if len(employeeIDs) == 0 {
		return out
	}
	period, ok := LoadPeriod(db, periodID)
	if !ok {
		return out
	}

	var comps []struct {
		EmployeeID  int64  `gorm:"column:employee_id"`
		Code        string `gorm:"column:code"`
		Template    string `gorm:"column:template"`
		Konfigurasi string `gorm:"column:konfigurasi"`
	}
	db.Table("employee_salary_components esc").
		Select("esc.employee_id, sc.code, sc.template, COALESCE(sc.konfigurasi,'') AS konfigurasi").
		Joins("JOIN salary_components sc ON sc.id = esc.salary_component_id AND sc.deleted_at IS NULL").
		Where("esc.employee_id IN ? AND esc.pay_period_id = ?", employeeIDs, periodID).
		Scan(&comps)
	if len(comps) == 0 {
		return out
	}

	records := map[int64]map[string]float64{}
	var recRows []struct {
		EmployeeID         int64   `gorm:"column:employee_id"`
		GajiPokok          float64 `gorm:"column:gaji_pokok"`
		Tunjangan          float64 `gorm:"column:tunjangan"`
		TunjanganMasaKerja float64 `gorm:"column:tunjangan_masa_kerja"`
		TunjanganLain      float64 `gorm:"column:tunjangan_lain"`
		Premi              float64 `gorm:"column:premi"`
		Insentif           float64 `gorm:"column:insentif"`
		Extra1             float64 `gorm:"column:extra_1"`
		Extra2             float64 `gorm:"column:extra_2"`
	}
	if period.StartDate != "" {
		db.Table("employee_salaries").
			Select(`employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, tunjangan_lain,
				premi, insentif, extra_1, extra_2`).
			Where("deleted_at IS NULL AND employee_id IN ? AND DATE(effective_date) <= ?", employeeIDs, period.StartDate).
			Order("employee_id, effective_date DESC, id DESC").Scan(&recRows)
	}
	for _, r := range recRows {
		if _, seen := records[r.EmployeeID]; seen {
			continue
		}
		records[r.EmployeeID] = map[string]float64{
			"gaji_pokok": r.GajiPokok, "tunjangan": r.Tunjangan,
			"tunjangan_masa_kerja": r.TunjanganMasaKerja, "tunjangan_lain": r.TunjanganLain,
			"premi": r.Premi, "insentif": r.Insentif, "extra_1": r.Extra1, "extra_2": r.Extra2,
		}
	}

	tenure := map[int64]int{}
	var tenRows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		StartDate  string `gorm:"column:start_date"`
		IsCurrent  int    `gorm:"column:is_current"`
	}
	db.Table("employee_work_histories").
		Select(`employee_id, DATE_FORMAT(COALESCE(tenure_start_date, start_date),'%Y-%m-%d') AS start_date,
			CASE WHEN end_date IS NULL THEN 1 ELSE 0 END AS is_current`).
		Where("deleted_at IS NULL AND employee_id IN ?", employeeIDs).
		Order("employee_id, is_current DESC, start_date DESC, id DESC").Scan(&tenRows)
	until := period.EndDate
	if until == "" {
		until = today()
	}
	for _, r := range tenRows {
		if _, seen := tenure[r.EmployeeID]; seen {
			continue
		}
		if years, ok := yearsBetween(r.StartDate, until); ok {
			tenure[r.EmployeeID] = years
		} else {
			tenure[r.EmployeeID] = -1
		}
	}

	for _, c := range comps {
		code := strings.ToUpper(strings.TrimSpace(c.Code))
		if code == "" {
			continue
		}
		var konf map[string]any
		if c.Konfigurasi != "" {
			_ = json.Unmarshal([]byte(c.Konfigurasi), &konf)
		}
		if konf == nil {
			konf = map[string]any{}
		}
		switch c.Template {
		case "konektor":
			col, _ := asString(konf["kolom"])
			if salaryValueColumns[col] {
				out[c.EmployeeID][code] = records[c.EmployeeID][col]
			}
		case "nominal":
			v, _ := asFloat(konf["nominal"])
			out[c.EmployeeID][code] = v
		case "hitungan":
			child, _ := asString(konf["child"])
			years, has := tenure[c.EmployeeID]
			if child == "masa_kerja_bertingkat" && has && years >= 0 {
				best, bestMin := 0.0, -1
				for _, item := range asList(konf["tingkat"]) {
					m := asMap(item)
					minYears, ok1 := asInt(m["min_tahun"])
					nominal, ok2 := asFloat(m["nominal"])
					if !ok1 || !ok2 || minYears > years || minYears <= bestMin {
						continue
					}
					bestMin, best = minYears, nominal
				}
				out[c.EmployeeID][code] = best
			}
		}
	}
	return out
}

func yearsBetween(start, end string) (int, bool) {
	s, ok1 := parseDate(start)
	e, ok2 := parseDate(end)
	if !ok1 || !ok2 || s.After(e) {
		return 0, false
	}
	years := e.Year() - s.Year()
	if e.Month() < s.Month() || (e.Month() == s.Month() && e.Day() < s.Day()) {
		years--
	}
	if years < 0 {
		years = 0
	}
	return years, true
}
