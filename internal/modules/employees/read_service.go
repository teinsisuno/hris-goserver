// Package employees exposes a read contract for other modules. It centralises
// queries over employee-owned tables (employees, profiles, work history,
// contracts, compensations, salaries, group membership) so Report/Dashboard do
// not query them directly.
package employees

import (
	"gorm.io/gorm"
)

type ReadService struct {
	db *gorm.DB
}

func NewReadService(db *gorm.DB) *ReadService { return &ReadService{db: db} }

// Detail is the employee identity used by reports and dashboards. Placement,
// salary and group membership are resolved from their owning tables; the
// legacy employees columns for department/position no longer exist.
type Detail struct {
	ID               int64
	Name             string
	EmployeeCode     string
	NIP              string
	NIK              string
	NoUrut           *int
	Gender           string
	PTKP             string
	BankName         string
	BankAccount      string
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
}

func (s *ReadService) Details(ids []int64, whStart, whEnd, groupLabel string) ([]Detail, error) {
	if len(ids) == 0 {
		return []Detail{}, nil
	}

	var raw []struct {
		ID           int64   `gorm:"column:id"`
		Name         string  `gorm:"column:name"`
		NIP          *string `gorm:"column:nip"`
		EmployeeCode string  `gorm:"column:employee_code"`
		NIK          *string `gorm:"column:nik"`
		NoUrut       *int    `gorm:"column:no_urut"`
	}
	err := s.db.Raw(`SELECT id, name, nip, employee_code, nik, no_urut FROM employees
		WHERE id IN ? AND deleted_at IS NULL ORDER BY name ASC`, ids).Scan(&raw).Error
	if err != nil {
		return nil, err
	}

	byID := map[int64]*Detail{}
	out := make([]Detail, 0, len(raw))
	for _, e := range raw {
		out = append(out, Detail{
			ID:           e.ID,
			Name:         e.Name,
			EmployeeCode: e.EmployeeCode,
			NIP:          deref(e.NIP),
			NIK:          deref(e.NIK),
			NoUrut:       e.NoUrut,
		})
	}
	for i := range out {
		byID[out[i].ID] = &out[i]
	}

	var profiles []struct {
		EmployeeID      int64   `gorm:"column:employee_id"`
		Gender          *string `gorm:"column:gender"`
		PTKP            *string `gorm:"column:ptkp"`
		BankName        *string `gorm:"column:bank_name"`
		BankAccountNo   *string `gorm:"column:bank_account_number"`
		BankAccountName *string `gorm:"column:bank_account_name"`
		BankCabang      *string `gorm:"column:bank_cabang"`
		KPJtk           *string `gorm:"column:bpjs_ketenagakerjaan"`
		KPJks           *string `gorm:"column:bpjs_kesehatan"`
	}
	if err := s.db.Raw(`SELECT employee_id, gender, ptkp, bank_name, bank_account_number,
			bank_account_name, bank_cabang, bpjs_ketenagakerjaan, bpjs_kesehatan
		FROM employee_profiles WHERE employee_id IN ? AND deleted_at IS NULL`, ids).Scan(&profiles).Error; err != nil {
		return nil, err
	}
	for _, p := range profiles {
		if info := byID[p.EmployeeID]; info != nil {
			info.Gender = deref(p.Gender)
			info.PTKP = deref(p.PTKP)
			info.BankName = deref(p.BankName)
			info.BankAccount = deref(p.BankAccountNo)
			info.BankAccountName = deref(p.BankAccountName)
			info.BankCabang = deref(p.BankCabang)
			info.KPJtk = deref(p.KPJtk)
			info.KPJks = deref(p.KPJks)
		}
	}

	var groups []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
		Name       string `gorm:"column:name"`
	}
	if err := s.db.Raw(`SELECT m.employee_id, g.code, g.name
		FROM employee_group_members m
		JOIN employee_group_masters g ON g.id = m.employee_group_master_id
		WHERE m.deleted_at IS NULL AND g.is_active = 1 AND g.deleted_at IS NULL
		  AND g.group_label = ? AND m.employee_id IN ?
		ORDER BY m.id ASC`, groupLabel, ids).Scan(&groups).Error; err != nil {
		return nil, err
	}
	for _, g := range groups {
		if info := byID[g.EmployeeID]; info != nil {
			info.GroupCode = g.Code
			info.GroupName = g.Name
		}
	}

	var histories []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Position   *string `gorm:"column:position"`
		Department *string `gorm:"column:department"`
		Tenure     *string `gorm:"column:tenure_start"`
		Start      *string `gorm:"column:start_date"`
		Employment *string `gorm:"column:employment_status"`
	}
	if err := s.db.Raw(`SELECT wh.employee_id,
			p.name AS position, d.name AS department,
			DATE_FORMAT(wh.tenure_start_date,'%Y-%m-%d') AS tenure_start,
			DATE_FORMAT(wh.start_date,'%Y-%m-%d') AS start_date,
			wh.employment_status
		FROM employee_work_histories wh
		LEFT JOIN positions p ON p.id = wh.position_id
		LEFT JOIN departments d ON d.id = wh.department_id
		WHERE wh.deleted_at IS NULL AND wh.employee_id IN ?
		  AND wh.start_date <= ?
		  AND (wh.end_date IS NULL OR wh.end_date >= ?)
		ORDER BY wh.start_date DESC, wh.id DESC`, ids, whEnd, whStart).Scan(&histories).Error; err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, wh := range histories {
		info := byID[wh.EmployeeID]
		if info == nil || seen[wh.EmployeeID] {
			continue
		}
		seen[wh.EmployeeID] = true
		info.Position = deref(wh.Position)
		info.Department = deref(wh.Department)
		info.TenureStart = deref(wh.Tenure)
		info.WHStart = deref(wh.Start)
		info.EmploymentStatus = deref(wh.Employment)
	}
	return out, nil
}

type Salary struct {
	GajiPokok float64
	TJMK      float64
	Tunjangan float64
	Premi     float64
	Effective string
}

// EffectiveSalaries returns the latest salary row effective on or before the
// given date for each employee.
func (s *ReadService) EffectiveSalaries(ids []int64, onDate string) (map[int64]Salary, error) {
	out := map[int64]Salary{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		GajiPokok  float64 `gorm:"column:gaji_pokok"`
		TJMK       float64 `gorm:"column:tunjangan_masa_kerja"`
		Tunjangan  float64 `gorm:"column:tunjangan"`
		Premi      float64 `gorm:"column:premi"`
		Effective  string  `gorm:"column:effective_date"`
	}
	err := s.db.Raw(`SELECT s.employee_id, s.gaji_pokok, s.tunjangan_masa_kerja, s.tunjangan,
			COALESCE(s.premi,0) AS premi,
			DATE_FORMAT(s.effective_date,'%Y-%m-%d') AS effective_date
		FROM employee_salaries s
		WHERE s.deleted_at IS NULL AND s.employee_id IN ?
		  AND s.effective_date = (
			SELECT MAX(s2.effective_date) FROM employee_salaries s2
			WHERE s2.employee_id = s.employee_id AND s2.deleted_at IS NULL
			  AND s2.effective_date <= ?)`, ids, onDate).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.EmployeeID] = Salary{GajiPokok: r.GajiPokok, TJMK: r.TJMK, Tunjangan: r.Tunjangan, Premi: r.Premi, Effective: r.Effective}
	}
	return out, nil
}

type GroupMaster struct {
	ID   int64
	Code string
	Name string
}

// GroupMasters returns active masters under one group label.
func (s *ReadService) GroupMasters(label string) ([]GroupMaster, error) {
	var rows []GroupMaster
	err := s.db.Raw(`SELECT id, code, name FROM employee_group_masters
		WHERE group_label = ? AND is_active = 1 AND deleted_at IS NULL
		ORDER BY id ASC`, label).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

type Placement struct {
	DepartmentID int64
	Department   string
	WorkBaseID   int64
	WorkBase     string
}

// PlacementsOn returns the effective placement per employee on a date.
func (s *ReadService) PlacementsOn(date string) (map[int64]Placement, error) {
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		DeptID     *int64  `gorm:"column:department_id"`
		Department *string `gorm:"column:department"`
		WBID       *int64  `gorm:"column:work_base_id"`
		WorkBase   *string `gorm:"column:work_base"`
	}
	err := s.db.Raw(`SELECT wh.employee_id, wh.department_id, d.name AS department,
			wh.work_base_id, wb.name AS work_base
		FROM employee_work_histories wh
		LEFT JOIN departments d ON d.id = wh.department_id
		LEFT JOIN work_bases wb ON wb.id = wh.work_base_id
		WHERE wh.deleted_at IS NULL AND wh.start_date <= ?
		  AND (wh.end_date IS NULL OR wh.end_date >= ?)
		ORDER BY wh.start_date DESC, wh.id DESC`, date, date).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := map[int64]Placement{}
	for _, r := range rows {
		if _, exists := out[r.EmployeeID]; exists {
			continue
		}
		pl := Placement{Department: deref(r.Department), WorkBase: deref(r.WorkBase)}
		if r.DeptID != nil {
			pl.DepartmentID = *r.DeptID
		}
		if r.WBID != nil {
			pl.WorkBaseID = *r.WBID
		}
		out[r.EmployeeID] = pl
	}
	return out, nil
}

type EmployeeRef struct {
	ID   int64
	Name string
	NIP  string
}

// EmployeesByIDs returns identity for a set of employees (leave saldo).
func (s *ReadService) EmployeesByIDs(ids []int64) ([]EmployeeRef, error) {
	out := []EmployeeRef{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   int64   `gorm:"column:id"`
		Name string  `gorm:"column:name"`
		NIP  *string `gorm:"column:nip"`
	}
	err := s.db.Raw(`SELECT id, name, nip FROM employees
		WHERE id IN ? AND deleted_at IS NULL ORDER BY name ASC`, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, EmployeeRef{ID: r.ID, Name: r.Name, NIP: deref(r.NIP)})
	}
	return out, nil
}

type Compensation struct {
	EmployeeID int64
	PaidAt     string
	CompGroup  string
	Total      float64
}

// Compensations sums compensation payments per employee, paid date and
// payment group (comp_group; empty when paid outside a group).
func (s *ReadService) Compensations(ids []int64, start, end string) ([]Compensation, error) {
	out := []Compensation{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		PaidAt     string  `gorm:"column:paid_at"`
		CompGroup  string  `gorm:"column:comp_group"`
		Total      float64 `gorm:"column:total"`
	}
	err := s.db.Raw(`SELECT c.employee_id,
			DATE_FORMAT(k.paid_at,'%Y-%m-%d') AS paid_at,
			COALESCE(k.comp_group,'') AS comp_group,
			COALESCE(SUM(k.amount),0) AS total
		FROM employee_compensations k
		JOIN employee_contracts c ON c.id = k.employee_contract_id
		WHERE k.paid_at >= ? AND k.paid_at <= ? AND c.employee_id IN ?
		GROUP BY c.employee_id, DATE_FORMAT(k.paid_at,'%Y-%m-%d'), COALESCE(k.comp_group,'')`, start, end, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, Compensation{EmployeeID: r.EmployeeID, PaidAt: r.PaidAt, CompGroup: r.CompGroup, Total: r.Total})
	}
	return out, nil
}

type Contract struct {
	ID           int64
	EmployeeName string
	Department   string
	ContractType string
	EndDate      string
}

// ContractsExpiring returns the latest contract per employee ending in range.
func (s *ReadService) ContractsExpiring(start, end string) ([]Contract, error) {
	var rows []struct {
		ID           int64  `gorm:"column:id"`
		EmployeeName string `gorm:"column:employee_name"`
		Department   string `gorm:"column:department"`
		ContractType string `gorm:"column:contract_type"`
		EndDate      string `gorm:"column:end_date"`
	}
	err := s.db.Raw(`SELECT c.id, COALESCE(e.name,'-') AS employee_name,
			COALESCE(d.name,'-') AS department, c.contract_type,
			DATE_FORMAT(c.end_date,'%Y-%m-%d') AS end_date
		FROM employee_contracts c
		JOIN employees e ON e.id = c.employee_id
		LEFT JOIN employee_work_histories wh ON wh.id = c.work_history_id
		LEFT JOIN departments d ON d.id = wh.department_id
		WHERE c.deleted_at IS NULL AND c.is_latest = 1 AND c.end_date IS NOT NULL
		  AND c.end_date >= ? AND c.end_date <= ?
		ORDER BY c.end_date ASC, c.id ASC LIMIT 10`, start, end).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]Contract, 0, len(rows))
	for _, r := range rows {
		out = append(out, Contract{
			ID: r.ID, EmployeeName: r.EmployeeName, Department: r.Department,
			ContractType: r.ContractType, EndDate: r.EndDate,
		})
	}
	return out, nil
}

type Birthday struct {
	ID         int64
	Name       string
	Department string
	DOB        string
}

// Birthdays returns active employees whose birth month matches.
func (s *ReadService) Birthdays(month int) ([]Birthday, error) {
	var rows []struct {
		ID         int64   `gorm:"column:id"`
		Name       string  `gorm:"column:name"`
		Department string  `gorm:"column:department"`
		DOB        *string `gorm:"column:dob"`
	}
	err := s.db.Raw(`SELECT e.id, e.name, COALESCE(d.name,'-') AS department,
			DATE_FORMAT(p.date_of_birth,'%Y-%m-%d') AS dob
		FROM employees e
		JOIN employee_profiles p ON p.employee_id = e.id AND p.deleted_at IS NULL
		LEFT JOIN employee_work_histories wh ON wh.id = (
			SELECT wh2.id FROM employee_work_histories wh2
			WHERE wh2.employee_id = e.id AND wh2.deleted_at IS NULL
			ORDER BY wh2.start_date DESC, wh2.id DESC LIMIT 1)
		LEFT JOIN departments d ON d.id = wh.department_id
		WHERE e.is_active = 1 AND e.deleted_at IS NULL AND MONTH(p.date_of_birth) = ?
		ORDER BY DAY(p.date_of_birth) ASC, e.name ASC`, month).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]Birthday, 0, len(rows))
	for _, r := range rows {
		out = append(out, Birthday{ID: r.ID, Name: r.Name, Department: r.Department, DOB: deref(r.DOB)})
	}
	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// CountActive returns active employees (dashboard card).
func (s *ReadService) CountActive() (int, error) {
	var n int
	err := s.db.Raw(`SELECT COUNT(*) FROM employees WHERE is_active = 1 AND deleted_at IS NULL`).Scan(&n).Error
	return n, err
}

type PositionRef struct {
	PositionID *int64
	Position   string
}

// LatestPositions returns the most recent position per employee.
func (s *ReadService) LatestPositions(ids []int64) (map[int64]PositionRef, error) {
	out := map[int64]PositionRef{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		PositionID *int64  `gorm:"column:position_id"`
		Position   *string `gorm:"column:position"`
	}
	err := s.db.Raw(`SELECT wh.employee_id, p.id AS position_id, p.name AS position
		FROM employee_work_histories wh
		LEFT JOIN positions p ON p.id = wh.position_id
		WHERE wh.deleted_at IS NULL AND wh.employee_id IN ?
		  AND wh.id = (
			SELECT wh2.id FROM employee_work_histories wh2
			WHERE wh2.employee_id = wh.employee_id AND wh2.deleted_at IS NULL
			ORDER BY wh2.start_date DESC, wh2.id DESC LIMIT 1)`, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.EmployeeID] = PositionRef{PositionID: r.PositionID, Position: deref(r.Position)}
	}
	return out, nil
}
