package reports

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/core"
	"hris/internal/domain"
	"hris/internal/httpx"
	employeesmodule "hris/internal/modules/employees"
	payrollread "hris/internal/modules/payroll/readservice"
)

const ungrouped = "__none"

type handler struct {
	d   *core.Deps
	svc *service
}

func newHandler(d *core.Deps) *handler {
	h := &handler{d: d}
	h.svc = &service{h: h}
	return h
}

// ───────────────────────── period / work base ─────────────────────────

type period struct {
	ID                int64
	Name              string
	StartDate         string
	EndDate           string
	Year              int
	Month             int
	IsSplit           bool
	Status            string
	TanggalPenggajian *string
}

type workBase struct {
	ID   int64
	Code string
	Name string
}

func (h *handler) loadPeriod(id int64) (*period, error) {
	row, err := payrollread.NewReadService(h.d.DB).Period(id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, gorm.ErrRecordNotFound
	}
	p := &period{
		ID: row.ID, Name: row.Name, StartDate: row.StartDate, EndDate: row.EndDate,
		Year: row.Year, Month: row.Month, IsSplit: row.IsSplit, Status: row.Status,
	}
	if row.TanggalGaji != "" {
		tanggal := row.TanggalGaji
		p.TanggalPenggajian = &tanggal
	}
	return p, nil
}

func (h *handler) loadWorkBase(id int64) (*workBase, error) {
	row, err := payrollread.NewReadService(h.d.DB).WorkBase(id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return &workBase{ID: row.ID, Code: row.Code, Name: row.Name}, nil
}

type filters struct {
	WorkBaseID   int64
	PeriodID     int64
	GroupCodes   []string
	CompGroups   []string
	OnlyWithData bool
	Period       *period
	WorkBase     *workBase
}

// parseFilters enforces the documented S15 gate: work_base_id + period_id are
// required (422 without them). The caller supplies the per-report wording.
func (h *handler) parseFilters(w http.ResponseWriter, r *http.Request, reportNoun string) (*filters, bool) {
	q := r.URL.Query()
	wbID, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	if wbID <= 0 {
		httpx.Validation(w, map[string][]string{
			"work_base_id": {fmt.Sprintf("Work base wajib dipilih — %s selalu dibaca per buku.", reportNoun)},
		})
		return nil, false
	}
	if _, err := h.loadWorkBase(wbID); err != nil {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return nil, false
	}

	pid, _ := strconv.ParseInt(q.Get("period_id"), 10, 64)
	if pid <= 0 {
		httpx.Validation(w, map[string][]string{
			"period_id": {"Periode payroll wajib dipilih."},
		})
		return nil, false
	}
	p, err := h.loadPeriod(pid)
	if err != nil {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return nil, false
	}

	codes := groupCodesFromQuery(r)
	only := httpx.BoolParam(r, "only_with_data")

	return &filters{
		WorkBaseID:   wbID,
		PeriodID:     pid,
		GroupCodes:   codes,
		CompGroups:   compGroupsFromQuery(r),
		OnlyWithData: only,
		Period:       p,
		WorkBase:     workBaseByID(h, wbID),
	}, true
}

// compGroupsFromQuery reads the compensation payment group filter
// (`comp_groups[]` or comma-separated `comp_groups`). An empty string is kept
// on purpose: it means the ungrouped payments (comp_group NULL).
func compGroupsFromQuery(r *http.Request) []string {
	q := r.URL.Query()
	raw := append([]string{}, q["comp_groups[]"]...)
	for _, part := range q["comp_groups"] {
		raw = append(raw, strings.Split(part, ",")...)
	}
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, name := range raw {
		name = strings.TrimSpace(name)
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func compGroupSelected(names []string, group string) bool {
	for _, name := range names {
		if name == group {
			return true
		}
	}
	return false
}

func workBaseByID(h *handler, id int64) *workBase {
	wb, err := h.loadWorkBase(id)
	if err != nil {
		return &workBase{ID: id}
	}
	return wb
}

func groupCodesFromQuery(r *http.Request) []string {
	q := r.URL.Query()
	raw := append([]string{}, q["group_codes[]"]...)
	for _, part := range q["group_codes"] {
		raw = append(raw, strings.Split(part, ",")...)
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, code := range raw {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}

func (f *filters) selected(code string) bool {
	if len(f.GroupCodes) == 0 {
		return true
	}
	for _, c := range f.GroupCodes {
		if c == code {
			return true
		}
	}
	return false
}

func (h *handler) periodPayload(p *period) httpx.H {
	return httpx.H{
		"id":         p.ID,
		"name":       p.Name,
		"start_date": p.StartDate,
		"end_date":   p.EndDate,
	}
}

func (h *handler) workBasePayload(w *workBase) httpx.H {
	return httpx.H{"id": w.ID, "code": w.Code, "name": w.Name}
}

// ───────────────────────── dates ─────────────────────────

func (h *handler) loc() *time.Location {
	loc, err := time.LoadLocation(h.d.Cfg.Timezone)
	if err != nil {
		return time.Local
	}
	return loc
}

func (h *handler) today() string {
	return time.Now().In(h.loc()).Format("2006-01-02")
}

func parseDate(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

// dateRange returns period start .. min(period end, today).
func (h *handler) dateRange(p *period) []string {
	start := parseDate(p.StartDate)
	end := parseDate(p.EndDate)
	today := parseDate(h.today())
	if end.After(today) {
		end = today
	}
	var dates []string
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d.Format("2006-01-02"))
	}
	return dates
}

func monthNameID(m time.Month) string {
	names := []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	if m < 1 || m > 12 {
		return ""
	}
	return names[m-1]
}

func monthShortID(m int) string {
	names := []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	if m < 1 || m > 12 {
		return ""
	}
	return names[m-1]
}

func dayNameID(t time.Time) string {
	names := []string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}
	return names[int(t.Weekday())]
}

// ───────────────────────── groups & rules ─────────────────────────

const (
	ruleJKT      = "jkt"
	ruleALLIN    = "allin"
	ruleTKN      = "tkn"
	rulePrinting = "printing"
	ruleSPC      = "spc"
	ruleSPR      = "spr"
)

var ruleLabels = map[string]string{
	ruleJKT:      "Uang Makan — Jakarta",
	ruleALLIN:    "Uang Makan — All In",
	ruleTKN:      "Uang Makan — Teknisi",
	rulePrinting: "Lembur — Produksi",
	ruleSPC:      "Lembur — Spesifik",
	ruleSPR:      "Lembur — Sopir (hanya Minggu/libur)",
}

var defaultGroupRules = map[string]string{
	"JAKARTA":  ruleJKT,
	"ALL IN":   ruleALLIN,
	"AUTO SPV": ruleALLIN,
	"PRODUKSI": rulePrinting,
	"SECURITY": rulePrinting,
	"DRIVER":   ruleSPR,
}

var uangMakanRules = map[string]bool{ruleJKT: true, ruleALLIN: true, ruleTKN: true, ruleSPC: true}

type groupMaster struct {
	Code  string
	Name  string
	Order int64
}

func (h *handler) groupMasters() map[string]groupMaster {
	masters, err := employeesmodule.NewReadService(h.d.DB).GroupMasters(h.payrollGroupLabel())
	if err != nil {
		return map[string]groupMaster{}
	}
	out := map[string]groupMaster{}
	for _, r := range masters {
		if _, exists := out[r.Code]; exists {
			continue // first row wins, matching a stable section order
		}
		out[r.Code] = groupMaster{Code: r.Code, Name: r.Name, Order: r.ID}
	}
	return out
}

// payrollGroupLabel resolves the active payroll group label (M11). It never
// never falls back to the legacy MANAJEMEN GAJI label, which is no longer active.
func (h *handler) payrollGroupLabel() string {
	if label, err := payrollread.NewReadService(h.d.DB).PayrollGroupLabel(); err == nil && label != "" {
		return label
	}
	return "base_group_karyawan"
}

func (h *handler) groupRules() map[string]string {
	rules := map[string]string{}
	for k, v := range defaultGroupRules {
		rules[k] = v
	}
	var cfg string
	h.d.DB.Raw(`SELECT COALESCE(config,'') FROM report_configs
		WHERE report_type = 'lembur_uang_makan' AND deleted_at IS NULL
		ORDER BY id DESC LIMIT 1`).Scan(&cfg)
	for code, rule := range parseGroupRules(cfg) {
		if code == "" {
			continue
		}
		if _, ok := ruleLabels[rule]; !ok {
			continue
		}
		rules[code] = rule
	}
	return rules
}

// parseGroupRules extracts the "group_rules": {"CODE":"rule"} object from the
// report config JSON without pulling in a JSON dependency on a fixed schema.
func parseGroupRules(cfg string) map[string]string {
	out := map[string]string{}
	idx := strings.Index(cfg, `"group_rules"`)
	if idx < 0 {
		return out
	}
	rest := cfg[idx:]
	open := strings.Index(rest, "{")
	if open < 0 {
		return out
	}
	depth := 0
	end := -1
	for i := open; i < len(rest); i++ {
		switch rest[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return out
	}
	block := rest[open+1 : end]
	pairs := strings.Split(block, ",")
	for _, pair := range pairs {
		kv := strings.SplitN(pair, ":", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(kv[0]), `"`)
		val := strings.Trim(strings.TrimSpace(kv[1]), `"`)
		if key == "" || val == "" {
			continue
		}
		out[key] = val
	}
	return out
}

func ruleForCode(code string, rules map[string]string) string {
	if code == "" || code == ungrouped {
		return ruleALLIN
	}
	if rule, ok := rules[code]; ok {
		return rule
	}
	return ruleALLIN
}

func typeForRule(rule string) string {
	if uangMakanRules[rule] {
		return "uang_makan"
	}
	return "lembur"
}

// ───────────────────────── employees ─────────────────────────

type employeeInfo struct {
	ID               int64
	Name             string
	NIP              string
	EmployeeCode     string
	NIK              string
	Gender           string
	PTKP             string
	BankAccount      string
	BankName         string
	BankAccountName  string
	BankCabang       string
	KPJtk            string
	KPJks            string
	GroupCode        string // "" when ungrouped
	GroupName        string
	Position         string
	Department       string
	TenureStart      string
	WHStart          string
	EmploymentStatus string
	NoUrut           *int
}

func (h *handler) loadEmployees(p *period, workBaseID int64) []employeeInfo {
	ids := domain.PeriodMembers(h.d.DB, p.ID, workBaseID)
	if len(ids) == 0 {
		return []employeeInfo{}
	}
	return h.loadEmployeeDetails(ids, p.StartDate, p.EndDate)
}

// loadEmployeeDetails hydrates identity from profiles and work histories.
// Department and position NEVER come from `employees` columns (they do not
// exist there since the table was slimmed down).
func (h *handler) loadEmployeeDetails(ids []int64, whStart, whEnd string) []employeeInfo {
	if len(ids) == 0 {
		return []employeeInfo{}
	}
	details, err := employeesmodule.NewReadService(h.d.DB).Details(ids, whStart, whEnd, h.payrollGroupLabel())
	if err != nil {
		return []employeeInfo{}
	}
	out := make([]employeeInfo, 0, len(details))
	for _, d := range details {
		out = append(out, employeeInfo{
			ID: d.ID, Name: d.Name, NIP: d.NIP, EmployeeCode: d.EmployeeCode, NIK: d.NIK,
			Gender: d.Gender, PTKP: d.PTKP, BankAccount: d.BankAccount, BankName: d.BankName,
			BankAccountName: d.BankAccountName, BankCabang: d.BankCabang, KPJtk: d.KPJtk, KPJks: d.KPJks,
			GroupCode: d.GroupCode, GroupName: d.GroupName, Position: d.Position,
			Department: d.Department, TenureStart: d.TenureStart, WHStart: d.WHStart,
			EmploymentStatus: d.EmploymentStatus, NoUrut: d.NoUrut,
		})
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// groupItemCode is the grouping key used by sections.
func groupItemCode(info *employeeInfo) string {
	if info.GroupCode == "" {
		return ungrouped
	}
	return info.GroupCode
}

// ───────────────────────── Karyawan Periode group snapshot ─────────────────────────

type periodGroupEntry struct {
	Label string `json:"label"`
	Code  string `json:"code"`
	Name  string `json:"name"`
}

// periodGroupFromSnapshot reads the group code/name for one label from the
// JSON snapshot stored in employee_period_members.groups. Missing, empty, or
// invalid snapshots yield empty values (pure snapshot, no live fallback).
func periodGroupFromSnapshot(raw []byte, label string) (string, string) {
	if len(raw) == 0 || strings.TrimSpace(label) == "" {
		return "", ""
	}
	var entries []periodGroupEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return "", ""
	}
	label = strings.TrimSpace(label)
	for _, entry := range entries {
		if strings.TrimSpace(entry.Label) != label {
			continue
		}
		code := strings.TrimSpace(entry.Code)
		if code == "" {
			continue
		}
		return code, strings.TrimSpace(entry.Name)
	}
	return "", ""
}

// applyPeriodGroupSnapshot replaces each employee's group with the snapshot
// saved on that employee's Karyawan Periode membership row for the period and
// work base. Employees without a matching snapshot entry are ungrouped.
func (h *handler) applyPeriodGroupSnapshot(employees []employeeInfo, periodID, workBaseID int64, groupLabel string) {
	if len(employees) == 0 || periodID <= 0 {
		return
	}
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Groups     []byte `gorm:"column:groups"`
	}
	q := "SELECT employee_id, `groups` FROM employee_period_members WHERE pay_period_id = ?"
	args := []any{periodID}
	if workBaseID > 0 {
		q += " AND work_base_id = ?"
		args = append(args, workBaseID)
	}
	if err := h.d.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		return
	}
	snapshots := make(map[int64][]byte, len(rows))
	for _, row := range rows {
		snapshots[row.EmployeeID] = row.Groups
	}
	for i := range employees {
		code, name := periodGroupFromSnapshot(snapshots[employees[i].ID], groupLabel)
		employees[i].GroupCode = code
		employees[i].GroupName = name
	}
}

// ───────────────────────── misc ─────────────────────────

func round2(v float64) float64 {
	return float64(int64(v*100+sign(v)*0.5)) / 100
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func intMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func sectionLetter(i int) string {
	return string(rune('A' + intMin(i, 25)))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func parseInt64(s string) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(s), 10, 64)
}

// diffMonths mirrors Carbon's diffInMonths: whole months between two dates.
func diffMonths(from, to time.Time) int {
	months := (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month())
	if to.Day() < from.Day() {
		months--
	}
	if months < 0 {
		return 0
	}
	return months
}

func strconvFormatInt(v int64) string {
	return strconv.FormatInt(v, 10)
}

func safeFile(name string) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range name {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if isAlnum {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}
