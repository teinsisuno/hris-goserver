package employees

import (
	"database/sql"
	"fmt"

	"hris/internal/httpx"
)

type employeeRow struct {
	ID           int64          `gorm:"column:id"`
	UUID         string         `gorm:"column:uuid"`
	UserID       sql.NullInt64  `gorm:"column:user_id"`
	EmployeeCode string         `gorm:"column:employee_code"`
	Nip          sql.NullString `gorm:"column:nip"`
	Nik          sql.NullString `gorm:"column:nik"`
	Name         string         `gorm:"column:name"`
	Photo        sql.NullString `gorm:"column:photo"`
	NoUrut       sql.NullInt64  `gorm:"column:no_urut"`
	IsActive     bool           `gorm:"column:is_active"`
}

func (h *handler) loadEmployee(id int64) (*employeeRow, error) {
	var row employeeRow
	err := h.deps.DB.Table("employees").
		Select("id, uuid, user_id, employee_code, nip, nik, name, photo, no_urut, is_active").
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

type workRow struct {
	ID               int64         `gorm:"column:id"`
	EmployeeID       int64         `gorm:"column:employee_id"`
	CompanyID        sql.NullInt64 `gorm:"column:company_id"`
	WorkBaseID       sql.NullInt64 `gorm:"column:work_base_id"`
	DepartmentID     sql.NullInt64 `gorm:"column:department_id"`
	PositionID       sql.NullInt64 `gorm:"column:position_id"`
	SalaryGradeID    sql.NullInt64 `gorm:"column:salary_grade_id"`
	EmploymentStatus string        `gorm:"column:employment_status"`
	ContractType     string        `gorm:"column:contract_type"`
	PayrollCycle     string        `gorm:"column:payroll_cycle"`
	StartDate        string        `gorm:"column:start_date"`
	EndDate          string        `gorm:"column:end_date"`
	ActualEnd        string        `gorm:"column:actual_end"`
	PeriodeAktif     int64         `gorm:"column:periode_aktif"`
	TenureStartDate  string        `gorm:"column:tenure_start_date"`
	ChangeReason     string        `gorm:"column:change_reason"`
	Notes            string        `gorm:"column:notes"`
}

const workColumns = `wh.id, wh.employee_id, wh.company_id, wh.work_base_id, wh.department_id, wh.position_id,
	wh.salary_grade_id, COALESCE(wh.employment_status,'') AS employment_status,
	COALESCE(wh.contract_type,'') AS contract_type, COALESCE(wh.payroll_cycle,'') AS payroll_cycle,
	DATE_FORMAT(wh.start_date,'%Y-%m-%d') AS start_date,
	COALESCE(DATE_FORMAT(wh.end_date,'%Y-%m-%d'),'') AS end_date,
	COALESCE(DATE_FORMAT(wh.actual_end,'%Y-%m-%d'),'') AS actual_end,
	wh.periode_aktif,
	COALESCE(DATE_FORMAT(wh.tenure_start_date,'%Y-%m-%d'),'') AS tenure_start_date,
	COALESCE(wh.change_reason,'') AS change_reason, COALESCE(wh.notes,'') AS notes`

// historiesFor returns (latest, active) rows per employee. `latest` is the row
// with the greatest start_date/id; `active` is the newest row with end_date NULL.
func (h *handler) historiesFor(ids []int64) (map[int64]workRow, map[int64]workRow) {
	latest := map[int64]workRow{}
	active := map[int64]workRow{}
	if len(ids) == 0 {
		return latest, active
	}
	var rows []workRow
	h.deps.DB.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh
		WHERE wh.employee_id IN (%s) AND wh.deleted_at IS NULL
		ORDER BY wh.employee_id ASC, wh.start_date DESC, wh.id DESC`,
		workColumns, inPlaceholders(len(ids))), toAny(ids)...).Scan(&rows)
	for _, row := range rows {
		if _, ok := latest[row.EmployeeID]; !ok {
			latest[row.EmployeeID] = row
		}
		if row.EndDate == "" {
			if _, ok := active[row.EmployeeID]; !ok {
				active[row.EmployeeID] = row
			}
		}
	}
	return latest, active
}

// historiesForPeriod returns, for each employee, the latest work history row
// that overlaps the period (same canonical formula as the active filter,
// including the end_date + 1 day rule). workBaseID may be zero to ignore the
// work base. Rows are ordered newest first so the first one per employee wins.
func (h *handler) historiesForPeriod(ids []int64, start, end string, workBaseID int64) map[int64]workRow {
	out := map[int64]workRow{}
	if len(ids) == 0 {
		return out
	}
	query := fmt.Sprintf(`SELECT %s FROM employee_work_histories wh
		WHERE wh.employee_id IN (%s) AND wh.deleted_at IS NULL
		  AND wh.start_date <= ?
		  AND (COALESCE(wh.actual_end, wh.end_date) IS NULL
		       OR COALESCE(wh.actual_end, wh.end_date) >= DATE_ADD(?, INTERVAL 1 DAY))`,
		workColumns, inPlaceholders(len(ids)))
	args := append(toAny(ids), end, start)
	if workBaseID > 0 {
		query += " AND wh.work_base_id = ?"
		args = append(args, workBaseID)
	}
	query += " ORDER BY wh.employee_id ASC, wh.start_date DESC, wh.id DESC"

	var rows []workRow
	h.deps.DB.Raw(query, args...).Scan(&rows)
	for _, row := range rows {
		if _, seen := out[row.EmployeeID]; !seen {
			out[row.EmployeeID] = row
		}
	}
	return out
}

func toAny(ids []int64) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

type nameRow struct {
	ID   int64  `gorm:"column:id"`
	Name string `gorm:"column:name"`
}

type workBaseRow struct {
	ID        int64  `gorm:"column:id"`
	Code      string `gorm:"column:code"`
	Name      string `gorm:"column:name"`
	IsPrimary bool   `gorm:"column:is_primary"`
}

func (h *handler) departmentNames() map[int64]string {
	out := map[int64]string{}
	var rows []nameRow
	h.deps.DB.Table("departments").Select("id, name").Where("deleted_at IS NULL").Scan(&rows)
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

func (h *handler) positionNames() map[int64]string {
	out := map[int64]string{}
	var rows []nameRow
	h.deps.DB.Table("positions").Select("id, name").Where("deleted_at IS NULL").Scan(&rows)
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

func (h *handler) workBases() map[int64]workBaseRow {
	out := map[int64]workBaseRow{}
	var rows []workBaseRow
	h.deps.DB.Table("work_bases").Select("id, code, name, is_primary").Where("deleted_at IS NULL").Scan(&rows)
	for _, r := range rows {
		out[r.ID] = r
	}
	return out
}

func (h *handler) profilesFor(ids []int64) map[int64]map[string]any {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out
	}
	var rows []map[string]any
	h.deps.DB.Table("employee_profiles").
		Select(`employee_id, COALESCE(gender,'') AS gender, COALESCE(place_of_birth,'') AS place_of_birth,
			COALESCE(DATE_FORMAT(date_of_birth,'%Y-%m-%d'),'') AS date_of_birth, COALESCE(religion,'') AS religion,
			COALESCE(blood_type,'') AS blood_type, COALESCE(marital_status,'') AS marital_status,
			COALESCE(address,'') AS address, COALESCE(postal_code,'') AS postal_code,
			COALESCE(phone,'') AS phone, COALESCE(email,'') AS email, COALESCE(npwp,'') AS npwp,
			COALESCE(has_npwp,0) AS has_npwp, COALESCE(ptkp,'') AS ptkp,
			COALESCE(bpjs_ketenagakerjaan,'') AS bpjs_ketenagakerjaan,
			COALESCE(bpjs_kesehatan,'') AS bpjs_kesehatan, COALESCE(bank_name,'') AS bank_name,
			COALESCE(bank_account_number,'') AS bank_account_number,
			COALESCE(bank_account_name,'') AS bank_account_name, COALESCE(bank_cabang,'') AS bank_cabang`).
		Where("employee_id IN ? AND deleted_at IS NULL", ids).Find(&rows)
	for _, row := range rows {
		out[asInt64(row["employee_id"])] = row
	}
	return out
}

func asInt64(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case int32:
		return int64(t)
	case int:
		return int64(t)
	case uint64:
		return int64(t)
	case []byte:
		var n int64
		fmt.Sscanf(string(t), "%d", &n)
		return n
	case string:
		var n int64
		fmt.Sscanf(t, "%d", &n)
		return n
	case float64:
		return int64(t)
	}
	return 0
}

func profileValue(profile map[string]any, key string) any {
	if profile == nil {
		return nil
	}
	v := profile[key]
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case []byte:
		s := string(t)
		if s == "" {
			return nil
		}
		return s
	case string:
		if t == "" {
			return nil
		}
		return t
	case bool:
		return t
	case int64:
		return t
	case float64:
		return t
	}
	return v
}

func profileBool(profile map[string]any, key string) bool {
	if profile == nil {
		return false
	}
	switch t := profile[key].(type) {
	case bool:
		return t
	case int64:
		return t != 0
	case []byte:
		return string(t) == "1"
	}
	return false
}

// placementKey builds {id,name} objects (or nil).
func nameObject(id sql.NullInt64, names map[int64]string) any {
	if !id.Valid {
		return nil
	}
	name, ok := names[id.Int64]
	if !ok {
		return nil
	}
	return httpx.H{"id": id.Int64, "name": name}
}

func workBaseObject(id sql.NullInt64, bases map[int64]workBaseRow) any {
	if !id.Valid {
		return nil
	}
	b, ok := bases[id.Int64]
	if !ok {
		return nil
	}
	return httpx.H{"id": b.ID, "code": b.Code, "name": b.Name}
}

func inList(v string, list []string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// strOrNil converts "" to nil so JSON mirrors the Eloquent nullable columns.
func strOrNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// latestPlacementSQL is the NOT EXISTS predicate that selects each employee's
// latest work-history row (greatest start_date, then id).
const latestPlacementSQL = `NOT EXISTS (
	SELECT 1 FROM employee_work_histories newer
	WHERE newer.employee_id = wh.employee_id AND newer.deleted_at IS NULL
	  AND (newer.start_date > wh.start_date
	       OR (newer.start_date = wh.start_date AND newer.id > wh.id))
)`
