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
	"hris/internal/modules/kasbon"
	payrollread "hris/internal/modules/payroll/readservice"
)

// PeriodData and WorkBaseData are aliases of the shared read model.
type PeriodData = payrollread.Period

type WorkBaseData = payrollread.WorkBase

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

// ─── Payroll config (fixed days / sections) ───────────────────────────────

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
	out, err := payrollread.NewReadService(db).GroupCodes(employeeIDs)
	if err != nil {
		return map[int64]string{}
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

// overtimePayByEmployee returns upah lembur per employee for the period from
// employee_overtime: the sum of nominal on rows classified as lembur
// (template ulembur_* or the legacy helper keys). Uang makan rows are excluded.
func overtimePayByEmployee(db *gorm.DB, periodID int64, employeeIDs []int64) (map[int64]float64, error) {
	out := map[int64]float64{}
	if periodID <= 0 || len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Nominal    float64 `gorm:"column:nominal"`
		Komponen   []byte  `gorm:"column:komponen"`
	}
	if err := db.Table("employee_overtime").
		Select("employee_id, nominal, komponen").
		Where("pay_periode_id = ? AND deleted_at IS NULL AND employee_id IN ?", periodID, employeeIDs).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if overtimeRowIsLembur(row.Komponen) {
			out[row.EmployeeID] += row.Nominal
		}
	}
	for id, v := range out {
		out[id] = math.Round(v*100) / 100
	}
	return out, nil
}

// mealTemplateEmployees returns employees whose UM-OV template is a uang makan
// template (umakan_*). They receive uang makan only — uang makan is not payroll
// — so Payroll must not pay them lembur or carry LM/LBR counts.
func mealTemplateEmployees(db *gorm.DB, employeeIDs []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var row struct {
		Config []byte `gorm:"column:config"`
	}
	if err := db.Raw(`SELECT config FROM attendance_configs WHERE page = ? ORDER BY id LIMIT 1`,
		"hitung-lembur-um-ov").Scan(&row).Error; err != nil {
		return nil, err
	}
	if len(row.Config) == 0 {
		return out, nil
	}
	var cfg map[string]any
	if err := json.Unmarshal(row.Config, &cfg); err != nil {
		return nil, err
	}
	label, _ := asString(cfg["source_group_label"])
	label = strings.TrimSpace(label)
	if label == "" {
		return out, nil
	}
	mealCodes := map[string]bool{}
	for _, raw := range asList(asMap(cfg["by_label"])[label]) {
		m := asMap(raw)
		code, _ := asString(m["code"])
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		tmpl, _ := asString(m["template"])
		tmpl = strings.TrimSpace(tmpl)
		if tmpl == "" {
			// Legacy entitlement rows: um -> umakan_general, um_khusus -> umakan_teknisi.
			ent, _ := asString(m["entitlement"])
			switch strings.TrimSpace(ent) {
			case "um":
				tmpl = "umakan_general"
			case "um_khusus":
				tmpl = "umakan_teknisi"
			}
		}
		if strings.HasPrefix(tmpl, "umakan_") {
			mealCodes[code] = true
		}
	}
	if len(mealCodes) == 0 {
		return out, nil
	}
	var members []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
	}
	if err := db.Table("employee_group_members gm").
		Select("gm.employee_id, g.code").
		Joins("JOIN employee_group_masters g ON g.id = gm.employee_group_master_id").
		Where("gm.deleted_at IS NULL AND g.group_label = ? AND gm.employee_id IN ?", label, employeeIDs).
		Order("gm.id").Scan(&members).Error; err != nil {
		return nil, err
	}
	for _, m := range members {
		if mealCodes[strings.TrimSpace(m.Code)] {
			out[m.EmployeeID] = true
		}
	}
	return out, nil
}

// overtimeRowIsLembur mirrors attendance.moneyClass: a template with the
// ulembur_ prefix classifies as lembur; rows without a template fall back to
// the legacy helper key.
func overtimeRowIsLembur(komponen []byte) bool {
	var komp map[string]any
	if len(komponen) > 0 {
		_ = json.Unmarshal(komponen, &komp)
	}
	template := ""
	if v, ok := komp["template"].(string); ok {
		template = strings.TrimSpace(v)
	}
	if template != "" {
		return strings.HasPrefix(template, "ulembur_")
	}
	helper := ""
	if v, ok := komp["helper"].(string); ok {
		helper = strings.TrimSpace(v)
	}
	switch helper {
	case "overtime_minutes", "overtime_minutes_fixed_rate", "overtime_sunday_only":
		return true
	}
	return false
}

// ─── Kasbon / BPJS ────────────────────────────────────────────────────────

func kasbonForPeriod(db *gorm.DB, periodID int64) (map[int64]float64, error) {
	return kasbon.NewService(db).AmountsForPeriod(periodID)
}

func FixedWorkingDay(db *gorm.DB) int { return payrollread.FixedWorkingDay(db) }

func SplitDays(db *gorm.DB) map[string]int { return payrollread.SplitDays(db) }

func LoadPeriod(db *gorm.DB, id int64) (*PeriodData, bool) { return payrollread.LoadPeriod(db, id) }

func PeriodByMonth(db *gorm.DB, year, month int) *PeriodData {
	return payrollread.PeriodByMonth(db, year, month)
}

func PeriodByDate(db *gorm.DB, date string) *PeriodData { return payrollread.PeriodByDate(db, date) }

func workBaseExists(db *gorm.DB, id int64) bool {
	var n int64
	db.Table("work_bases").Where("id = ? AND deleted_at IS NULL AND is_active = 1", id).Count(&n)
	return n > 0
}

func LoadWorkBase(db *gorm.DB, id int64) (*WorkBaseData, bool) {
	return payrollread.LoadWorkBase(db, id)
}

func primaryWorkBaseID(db *gorm.DB) int64 {
	var id int64
	_ = db.Table("work_bases").Select("id").Where("is_primary = 1 AND deleted_at IS NULL AND is_active = 1").
		Order("id").Scan(&id).Error
	return id
}

func SalaryValues(db *gorm.DB, employeeID, periodID int64) (map[string]float64, error) {
	return payrollread.SalaryValues(db, employeeID, periodID)
}

func SalaryValuesBatch(db *gorm.DB, employeeIDs []int64, periodID int64) (map[int64]map[string]float64, error) {
	return payrollread.SalaryValuesBatch(db, employeeIDs, periodID)
}

func SalaryRecordID(db *gorm.DB, employeeID, periodID int64) (int64, error) {
	return payrollread.SalaryRecordID(db, employeeID, periodID)
}
