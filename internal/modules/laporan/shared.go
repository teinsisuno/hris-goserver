// Package laporan adalah modul Laporan baru yang menggantikan
// internal/modules/reports secara bertahap per halaman.
package laporan

import (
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

type handler struct {
	d *core.Deps
}

func newHandler(d *core.Deps) *handler {
	return &handler{d: d}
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
	WorkBaseID int64
	PeriodID   int64
	Period     *period
	WorkBase   *workBase
}

// parseFilters enforces the S15 gate: work_base_id + period_id are required.
func (h *handler) parseFilters(w http.ResponseWriter, r *http.Request, reportNoun string) (*filters, bool) {
	q := r.URL.Query()
	wbID, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	if wbID <= 0 {
		httpx.Validation(w, map[string][]string{
			"work_base_id": {fmt.Sprintf("Work base wajib dipilih — %s selalu dibaca per buku.", reportNoun)},
		})
		return nil, false
	}
	wb, err := h.loadWorkBase(wbID)
	if err != nil {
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

	return &filters{WorkBaseID: wbID, PeriodID: pid, Period: p, WorkBase: wb}, true
}

// ───────────────────────── groups ─────────────────────────

type groupMaster struct {
	Code  string
	Name  string
	Order int64
}

func (h *handler) payrollGroupLabel() string {
	if label, err := payrollread.NewReadService(h.d.DB).PayrollGroupLabel(); err == nil && label != "" {
		return label
	}
	return "base_group_karyawan"
}

func (h *handler) groupMasters() map[string]groupMaster {
	masters, err := employeesmodule.NewReadService(h.d.DB).GroupMasters(h.payrollGroupLabel())
	if err != nil {
		return map[string]groupMaster{}
	}
	out := map[string]groupMaster{}
	for _, r := range masters {
		if _, exists := out[r.Code]; exists {
			continue
		}
		out[r.Code] = groupMaster{Code: r.Code, Name: r.Name, Order: r.ID}
	}
	return out
}

func (h *handler) groupOptions() []httpx.H {
	masters := h.groupMasters()
	out := make([]httpx.H, 0, len(masters))
	for _, master := range masters {
		out = append(out, httpx.H{"code": master.Code, "name": master.Name, "order": master.Order})
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, _ := out[i]["order"].(int64)
		right, _ := out[j]["order"].(int64)
		if left == right {
			return out[i]["code"].(string) < out[j]["code"].(string)
		}
		return left < right
	})
	return out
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
	GroupCode        string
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

func groupCodesOf(emp *employeeInfo) []string {
	if emp.GroupCode == "" {
		return []string{}
	}
	return []string{emp.GroupCode}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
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
