package employees

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/domain"
	"hris/internal/httpx"
)

// ---------------------------------------------------------------------------
// Filters
// ---------------------------------------------------------------------------

type listFilters struct {
	workBaseID       int64
	allWorkBases     bool
	departmentID     int64
	employmentStatus string
	periodStart      string
	periodEnd        string
	memberPeriodID   int64
	accountActive    *bool
	isActive         *bool
	payPeriodID      int64
	search           string
}

func boolPtrParam(r *http.Request, key string) *bool {
	raw, ok := r.URL.Query()[key]
	if !ok || len(raw) == 0 || raw[0] == "" {
		return nil
	}
	v := raw[0]
	res := v == "1" || v == "true" || v == "on" || v == "yes"
	return &res
}

func (h *handler) placementFilters(r *http.Request, w http.ResponseWriter) (listFilters, bool) {
	f := listFilters{
		workBaseID:       parseInt(r.URL.Query().Get("work_base_id")),
		allWorkBases:     httpx.BoolParam(r, "all_work_bases"),
		departmentID:     parseInt(r.URL.Query().Get("department_id")),
		employmentStatus: strings.TrimSpace(r.URL.Query().Get("employment_status")),
		periodStart:      strings.TrimSpace(r.URL.Query().Get("period_start")),
		periodEnd:        strings.TrimSpace(r.URL.Query().Get("period_end")),
		memberPeriodID:   parseInt(r.URL.Query().Get("period_id")),
		accountActive:    boolPtrParam(r, "account_active"),
		isActive:         boolPtrParam(r, "is_active"),
		payPeriodID:      parseInt(r.URL.Query().Get("pay_period_id")),
		search:           strings.TrimSpace(r.URL.Query().Get("search")),
	}

	errs := fieldErrors{}
	if f.workBaseID == 0 && !f.allWorkBases {
		errs.add("work_base_id", "The work base id field is required.")
	}
	if f.workBaseID > 0 && !h.exists("work_bases", f.workBaseID) {
		errs.add("work_base_id", "The selected work base id is invalid.")
	}
	if f.departmentID > 0 && !h.exists("departments", f.departmentID) {
		errs.add("department_id", "The selected department id is invalid.")
	}
	if f.periodStart != "" && !validDate(f.periodStart) {
		errs.add("period_start", "The period start is not a valid date.")
	}
	if f.periodEnd != "" && !validDate(f.periodEnd) {
		errs.add("period_end", "The period end is not a valid date.")
	}
	if f.periodStart != "" && f.periodEnd != "" && f.periodEnd < f.periodStart {
		errs.add("period_end", "The period end must be a date after or equal to period start.")
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("period_id")); raw != "" {
		if f.memberPeriodID <= 0 {
			errs.add("period_id", "The selected period id is invalid.")
		} else if _, _, ok := h.payPeriodRange(f.memberPeriodID); !ok {
			errs.add("period_id", "The selected period id is invalid.")
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("pay_period_id")); raw != "" {
		if f.payPeriodID <= 0 {
			errs.add("pay_period_id", "The selected pay period id is invalid.")
		} else if _, _, ok := h.payPeriodRange(f.payPeriodID); !ok {
			errs.add("pay_period_id", "The selected pay period id is invalid.")
		}
	}
	if errs.any() {
		respondErrors(w, errs)
		return f, false
	}
	return f, true
}

func (f listFilters) membershipBase() int64 {
	if f.allWorkBases {
		return 0
	}
	return f.workBaseID
}

func parseInt(s string) int64 {
	var n int64
	fmt.Sscanf(strings.TrimSpace(s), "%d", &n)
	return n
}

// scopeByPlacement appends the placement predicate to a WHERE clause list.
func (h *handler) scopeByPlacement(f listFilters) (string, []any) {
	hasPeriod := f.periodStart != "" && f.periodEnd != ""
	if f.workBaseID == 0 && f.departmentID == 0 && f.employmentStatus == "" && !hasPeriod {
		return "", nil
	}

	sub := []string{"wh.employee_id = employees.id", "wh.deleted_at IS NULL"}
	var args []any
	if hasPeriod {
		sub = append(sub, "wh.start_date <= ?", "(wh.end_date IS NULL OR wh.end_date >= ?)")
		args = append(args, f.periodEnd, f.periodStart)
	} else {
		sub = append(sub, latestPlacementSQL)
	}
	if f.workBaseID > 0 {
		sub = append(sub, "wh.work_base_id = ?")
		args = append(args, f.workBaseID)
	}
	if f.departmentID > 0 {
		sub = append(sub, "wh.department_id = ?")
		args = append(args, f.departmentID)
	}
	if f.employmentStatus != "" {
		sub = append(sub, "wh.employment_status = ?")
		args = append(args, f.employmentStatus)
	}

	return "EXISTS (SELECT 1 FROM employee_work_histories wh WHERE " + strings.Join(sub, " AND ") + ")", args
}

type membership struct {
	periodCode  any
	periodLabel any
	determined  bool
	carriedFrom any
	memberIDs   []int64
}

func (h *handler) effectiveMembership(workBaseID int64) membership {
	todayS := today()
	var ref struct {
		ID        int64          `gorm:"column:id"`
		Name      string         `gorm:"column:name"`
		Code      sql.NullString `gorm:"column:code"`
		StartDate sql.NullString `gorm:"column:start_date"`
	}
	err := h.deps.DB.Raw(`SELECT id, name, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date
		FROM pay_periods WHERE deleted_at IS NULL AND start_date <= ? AND end_date >= ?
		ORDER BY start_date DESC, id DESC LIMIT 1`, todayS, todayS).Scan(&ref).Error
	if err != nil || ref.ID == 0 {
		var fallback struct {
			ID        int64          `gorm:"column:id"`
			Name      string         `gorm:"column:name"`
			StartDate sql.NullString `gorm:"column:start_date"`
		}
		h.deps.DB.Raw(`SELECT id, name, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date
			FROM pay_periods WHERE deleted_at IS NULL AND start_date <= ?
			ORDER BY start_date DESC, id DESC LIMIT 1`, todayS).Scan(&fallback)
		ref.ID = fallback.ID
		ref.Name = fallback.Name
		ref.StartDate = fallback.StartDate
	}
	if ref.ID == 0 {
		return membership{}
	}

	var code string
	h.deps.DB.Raw(`SELECT CONCAT(LPAD(period_year,4,'0'),'-',LPAD(period_month,2,'0')) FROM pay_periods WHERE id = ?`, ref.ID).Scan(&code)

	m := membership{periodCode: nil, periodLabel: ref.Name, determined: false, carriedFrom: nil}

	query := `SELECT epm.pay_period_id FROM employee_period_members epm
		JOIN pay_periods pp ON pp.id = epm.pay_period_id
		WHERE pp.deleted_at IS NULL AND pp.start_date <= ?`
	args := []any{ref.StartDate.String}
	if workBaseID > 0 {
		query += " AND epm.work_base_id = ?"
		args = append(args, workBaseID)
	}
	query += " ORDER BY pp.start_date DESC, pp.id DESC LIMIT 1"

	var sourceID int64
	h.deps.DB.Raw(query, args...).Scan(&sourceID)

	if sourceID == 0 {
		m.periodCode = code
		return m
	}

	m.periodCode = code
	m.determined = sourceID == ref.ID
	if !m.determined {
		var carried string
		h.deps.DB.Raw(`SELECT CONCAT(LPAD(period_year,4,'0'),'-',LPAD(period_month,2,'0')) FROM pay_periods WHERE id = ?`, sourceID).Scan(&carried)
		if carried != "" {
			m.carriedFrom = carried
		}
	}

	memberQuery := `SELECT DISTINCT employee_id FROM employee_period_members
		WHERE pay_period_id = ?`
	memberArgs := []any{sourceID}
	if workBaseID > 0 {
		memberQuery += " AND work_base_id = ?"
		memberArgs = append(memberArgs, workBaseID)
	}
	h.deps.DB.Raw(memberQuery, memberArgs...).Scan(&m.memberIDs)
	if m.memberIDs == nil {
		m.memberIDs = []int64{}
	}
	return m
}

func (m membership) meta() httpx.H {
	return httpx.H{
		"period_code":  m.periodCode,
		"period_label": m.periodLabel,
		"determined":   m.determined,
		"carried_from": m.carriedFrom,
	}
}

// applyFilters builds the full employee query used by index/stats/export.
// payPeriodRange returns the start and end dates of a live pay period.
func (h *handler) payPeriodRange(id int64) (start, end string, ok bool) {
	var row struct {
		Start string `gorm:"column:start_date"`
		End   string `gorm:"column:end_date"`
	}
	err := h.deps.DB.Raw(`SELECT DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date
		FROM pay_periods WHERE id = ? AND deleted_at IS NULL`, id).Scan(&row).Error
	if err != nil || row.Start == "" || row.End == "" {
		return "", "", false
	}
	return row.Start, row.End, true
}

func (h *handler) applyFilters(f listFilters) (*gormQuery, error) {
	q := &gormQuery{table: "employees", where: []string{"employees.deleted_at IS NULL"}}

	if f.memberPeriodID > 0 {
		// Keanggotaan Karyawan Periode menggantikan filter penempatan.
		pred := `EXISTS (SELECT 1 FROM employee_period_members m
			WHERE m.employee_id = employees.id AND m.pay_period_id = ?`
		q.args = append(q.args, f.memberPeriodID)
		if f.workBaseID > 0 {
			pred += " AND m.work_base_id = ?"
			q.args = append(q.args, f.workBaseID)
		}
		q.where = append(q.where, pred+")")
	} else {
		placement, args := h.scopeByPlacement(f)
		if placement != "" {
			q.where = append(q.where, placement)
			q.args = append(q.args, args...)
		}
	}

	if f.accountActive != nil {
		q.where = append(q.where, "employees.is_active = ?")
		q.args = append(q.args, *f.accountActive)
	}

	if f.isActive != nil {
		if f.payPeriodID > 0 {
			start, end, ok := h.payPeriodRange(f.payPeriodID)
			if !ok {
				q.where = append(q.where, "1 = 0")
			} else {
				pred, args := domain.ActiveInPeriodPredicate("employees.id", start, end, f.workBaseID)
				if !*f.isActive {
					pred = "NOT " + pred
				}
				q.where = append(q.where, pred)
				q.args = append(q.args, args...)
			}
		} else {
			m := h.effectiveMembership(f.membershipBase())
			if m.periodLabel == nil {
				// Belum ada periode payroll sama sekali (mis. instalasi baru):
				// keanggotaan Karyawan Periode belum bisa ditentukan. Jangan
				// kosongkan daftar; semua karyawan dalam cakupan dianggap aktif
				// dan filter "tidak aktif" menjadi kosong.
				if !*f.isActive {
					q.where = append(q.where, "1 = 0")
				}
			} else if *f.isActive {
				if len(m.memberIDs) == 0 {
					q.where = append(q.where, "1 = 0")
				} else {
					q.where = append(q.where, "employees.id IN ("+inPlaceholders(len(m.memberIDs))+")")
					q.args = append(q.args, toAny(m.memberIDs)...)
				}
			} else {
				if len(m.memberIDs) > 0 {
					q.where = append(q.where, "employees.id NOT IN ("+inPlaceholders(len(m.memberIDs))+")")
					q.args = append(q.args, toAny(m.memberIDs)...)
				}
			}
		}
	}

	if f.search != "" {
		like := "%" + f.search + "%"
		q.where = append(q.where, "(employees.name LIKE ? OR employees.employee_code LIKE ? OR employees.nip LIKE ? OR employees.nik LIKE ?)")
		q.args = append(q.args, like, like, like, like)
	}

	return q, nil
}

// ---------------------------------------------------------------------------
// GET /api/v1/employees
// ---------------------------------------------------------------------------

func (h *handler) index(w http.ResponseWriter, r *http.Request) {
	f, ok := h.placementFilters(r, w)
	if !ok {
		return
	}
	q, _ := h.applyFilters(f)

	page, perPage := parsePageParams(r, 15)
	total := q.count(h.deps.DB)

	var rows []employeeRow
	err := h.deps.DB.Raw(fmt.Sprintf(`SELECT employees.id, employees.uuid, employees.user_id,
		employees.employee_code, employees.nip, employees.nik, employees.name,
		employees.photo, employees.no_urut, employees.is_active
		FROM employees WHERE %s ORDER BY employees.no_urut ASC, employees.name ASC
		LIMIT ? OFFSET ?`, q.sql()), append(q.args, perPage, (page-1)*perPage)...).Scan(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat daftar karyawan.")
		return
	}

	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	latest, active := h.historiesFor(ids)

	// Kartu Daftar Karyawan menampilkan baris yang berlaku pada periode
	// terpilih. Tanpa periode, perilaku lama (baris aktif/terakhir) dipakai.
	var periodRows map[int64]workRow
	displayPeriodID := f.payPeriodID
	if displayPeriodID == 0 {
		displayPeriodID = f.memberPeriodID
	}
	if displayPeriodID > 0 {
		if start, end, ok := h.payPeriodRange(displayPeriodID); ok {
			periodRows = h.historiesForPeriod(ids, start, end, f.workBaseID)
		}
	}
	k := loadAllKonstanta(h.deps.DB)
	departments := h.departmentNames()
	positions := h.positionNames()
	bases := h.workBases()
	profiles := h.profilesFor(ids)

	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		history, ok := periodRows[row.ID]
		if !ok {
			history, ok = active[row.ID]
		}
		if !ok {
			history = latest[row.ID]
		}
		data = append(data, listResource(row, history, profiles[row.ID], departments, positions, bases, k))
	}

	m := h.effectiveMembership(f.membershipBase())
	httpx.JSON(w, http.StatusOK, paginator(r, data, total, perPage, page, httpx.H{"membership": m.meta()}))
}

func listResource(row employeeRow, history workRow, profile map[string]any,
	departments, positions map[int64]string, bases map[int64]workBaseRow, k allKonstanta) httpx.H {

	var joinDate, tenureStart, endDate any
	var status, payrollCycle any
	var workBaseID any
	var position, department, workBase any
	if history.ID != 0 {
		status = strOrNil(history.EmploymentStatus)
		payrollCycle = strOrNil(history.PayrollCycle)
		joinDate = strOrNil(history.StartDate)
		tenureStart = strOrNil(history.TenureStartDate)
		if history.ActualEnd != "" {
			endDate = history.ActualEnd
		} else {
			endDate = strOrNil(history.EndDate)
		}
		workBaseID = nullInt(history.WorkBaseID)
		position = nameObject(history.PositionID, positions)
		department = nameObject(history.DepartmentID, departments)
		workBase = workBaseObject(history.WorkBaseID, bases)
	}

	var email, phone, gender any
	if profile != nil {
		email = profileValue(profile, "email")
		phone = profileValue(profile, "phone")
		gender = profileValue(profile, "gender")
	}

	statusCode := ""
	if history.ID != 0 {
		statusCode = history.EmploymentStatus
	}

	return httpx.H{
		"id":                      row.ID,
		"uuid":                    row.UUID,
		"employee_code":           row.EmployeeCode,
		"nip":                     nullString(row.Nip),
		"nik":                     nullString(row.Nik),
		"name":                    row.Name,
		"photo_url":               photoURL(row.Photo.String),
		"is_active":               row.IsActive,
		"email":                   email,
		"phone":                   phone,
		"gender":                  gender,
		"employment_status":       status,
		"employment_status_label": k.employment.labelFor(statusCode),
		"employment_status_warna": k.employment.warnaFor(statusCode),
		"contract_type":           strOrNil(history.ContractType),
		"contract_type_label":     k.contract.labelFor(history.ContractType),
		"contract_type_warna":     k.contract.warnaFor(history.ContractType),
		"payroll_cycle":           payrollCycle,
		"join_date":               joinDate,
		"tenure_start_date":       tenureStart,
		"employment_end_date":     endDate,
		"work_base_id":            workBaseID,
		"position":                position,
		"department":              department,
		"work_base":               workBase,
	}
}

// ---------------------------------------------------------------------------
// GET /api/v1/employees/stats
// ---------------------------------------------------------------------------

func (h *handler) stats(w http.ResponseWriter, r *http.Request) {
	f, ok := h.placementFilters(r, w)
	if !ok {
		return
	}

	scoped := func(extraStatus string) int {
		g := f
		if extraStatus != "" {
			g.employmentStatus = extraStatus
		}
		q, _ := h.applyFilters(g)
		return q.count(h.deps.DB)
	}

	total := scoped("")

	// "active" = the same set filtered to membership. When the list is already
	// filtered to "bukan anggota periode" the intersection is empty, exactly as
	// in the Laravel controller (scoped() then applyPeriodMembership(true)).
	active := 0
	if f.isActive == nil || *f.isActive {
		activeFilters := f
		include := true
		activeFilters.isActive = &include
		activeQ, _ := h.applyFilters(activeFilters)
		active = activeQ.count(h.deps.DB)
	}

	permanent := scoped("permanent")
	contract := scoped("contract")

	var unplaced int64
	h.deps.DB.Raw(`SELECT COUNT(*) FROM employees
		WHERE employees.deleted_at IS NULL AND employees.is_active = 1
		  AND NOT EXISTS (SELECT 1 FROM employee_work_histories wh
		      WHERE wh.employee_id = employees.id AND wh.deleted_at IS NULL
		        AND wh.end_date IS NULL AND wh.work_base_id IS NOT NULL)`).Scan(&unplaced)

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"total":     total,
		"active":    active,
		"permanent": permanent,
		"contract":  contract,
		"unplaced":  unplaced,
	}})
}

// ---------------------------------------------------------------------------
// GET /api/v1/employees/options
// ---------------------------------------------------------------------------

func (h *handler) options(w http.ResponseWriter, r *http.Request) {
	// Legacy compatibility: several older Vue pages (Terminations, Families,
	// Documents, Position Histories, Attendance/Consecutive) were written
	// against an employee array. The current contract is the grouped object, so
	// the array is only returned when those pages explicitly ask for it via
	// `employees=1`/`active_only=1` or when the browser Referer points at them.
	if wantsEmployeeList(r) {
		h.employeeOptionsArray(w, r)
		return
	}

	k := loadAllKonstanta(h.deps.DB)

	var departments []httpx.H
	var depRows []nameRow
	h.deps.DB.Table("departments").Select("id, name").Where("is_active = 1 AND deleted_at IS NULL").Order("name").Scan(&depRows)
	for _, row := range depRows {
		departments = append(departments, httpx.H{"id": row.ID, "name": row.Name})
	}

	var positions []httpx.H
	var posRows []nameRow
	h.deps.DB.Table("positions").Select("id, name").Where("is_active = 1 AND deleted_at IS NULL").Order("name").Scan(&posRows)
	for _, row := range posRows {
		positions = append(positions, httpx.H{"id": row.ID, "name": row.Name})
	}

	var workBases []httpx.H
	var wbRows []workBaseRow
	h.deps.DB.Table("work_bases").Select("id, code, name, is_primary").
		Where("is_active = 1 AND deleted_at IS NULL").Order("id").Scan(&wbRows)
	for _, row := range wbRows {
		workBases = append(workBases, httpx.H{
			"id": row.ID, "code": row.Code, "name": row.Name, "is_primary": row.IsPrimary,
		})
	}

	if departments == nil {
		departments = []httpx.H{}
	}
	if positions == nil {
		positions = []httpx.H{}
	}
	if workBases == nil {
		workBases = []httpx.H{}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"departments":                departments,
		"positions":                  positions,
		"work_bases":                 workBases,
		"employment_statuses":        k.employment.options(),
		"active_employment_statuses": k.employment.options(activeEmploymentStatuses...),
		"contract_types":             k.contract.options(),
		"payroll_cycles":             k.payroll.options(),
	}})
}

func wantsEmployeeList(r *http.Request) bool {
	return httpx.BoolParam(r, "employees") || httpx.BoolParam(r, "active_only")
}

func (h *handler) employeeOptionsArray(w http.ResponseWriter, r *http.Request) {
	query := `SELECT employees.id, employees.uuid, employees.user_id, employees.employee_code,
		employees.nip, employees.nik, employees.name, employees.photo, employees.no_urut,
		employees.is_active FROM employees WHERE employees.deleted_at IS NULL`
	args := []any{}
	activeOnly := r.URL.Query().Get("active_only")
	if activeOnly == "" || activeOnly == "1" || activeOnly == "true" {
		// Only default to active accounts when the caller did not ask for all.
		if r.URL.Query().Get("all") != "1" {
			query += " AND employees.is_active = 1"
		}
	}
	query += " ORDER BY employees.no_urut ASC, employees.name ASC"

	var rows []employeeRow
	h.deps.DB.Raw(query, args...).Scan(&rows)
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	latest, active := h.historiesFor(ids)
	k := loadAllKonstanta(h.deps.DB)
	departments := h.departmentNames()
	positions := h.positionNames()

	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		history, ok := active[row.ID]
		if !ok {
			history = latest[row.ID]
		}
		data = append(data, httpx.H{
			"id":                      row.ID,
			"name":                    row.Name,
			"code":                    row.EmployeeCode,
			"employee_code":           row.EmployeeCode,
			"nip":                     nullString(row.Nip),
			"nik":                     nullString(row.Nik),
			"photo_url":               photoURL(row.Photo.String),
			"is_active":               row.IsActive,
			"department":              nameObject(history.DepartmentID, departments),
			"position":                nameObject(history.PositionID, positions),
			"department_id":           nullInt(history.DepartmentID),
			"position_id":             nullInt(history.PositionID),
			"employment_status":       strOrNil(history.EmploymentStatus),
			"employment_status_label": k.employment.labelFor(history.EmploymentStatus),
		})
	}
	httpx.Data(w, data)
}

// ---------------------------------------------------------------------------
// GET /api/v1/employees/{employee}
// ---------------------------------------------------------------------------

func (h *handler) show(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	detail, err := h.detailResource(employee)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat detail karyawan.")
		return
	}
	httpx.Data(w, detail)
}

func (h *handler) employeeOr404(w http.ResponseWriter, r *http.Request) (*employeeRow, bool) {
	id := parseInt(chi.URLParam(r, "employee"))
	employee, err := h.loadEmployee(id)
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return nil, false
	}
	return employee, true
}

func (h *handler) detailResource(employee *employeeRow) (httpx.H, error) {
	var works []workRow
	err := h.deps.DB.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh
		WHERE wh.employee_id = ? AND wh.deleted_at IS NULL
		ORDER BY wh.start_date DESC, wh.id DESC`, workColumns), employee.ID).Scan(&works).Error
	if err != nil {
		return nil, err
	}
	var active workRow
	var last workRow
	if len(works) > 0 {
		last = works[0]
		for _, row := range works {
			if row.EndDate == "" {
				active = row
				break
			}
		}
	}

	k := loadAllKonstanta(h.deps.DB)
	departments := h.departmentNames()
	positions := h.positionNames()
	bases := h.workBases()
	profiles := h.profilesFor([]int64{employee.ID})
	profile := profiles[employee.ID]

	var profileObj any
	if profile != nil {
		profileObj = httpx.H{
			"gender":               strOrNil(profileString(profile, "gender")),
			"gender_label":         genderLabel(profileString(profile, "gender")),
			"place_of_birth":       strOrNil(profileString(profile, "place_of_birth")),
			"date_of_birth":        strOrNil(profileString(profile, "date_of_birth")),
			"religion":             strOrNil(profileString(profile, "religion")),
			"blood_type":           strOrNil(profileString(profile, "blood_type")),
			"marital_status":       strOrNil(profileString(profile, "marital_status")),
			"address":              strOrNil(profileString(profile, "address")),
			"postal_code":          strOrNil(profileString(profile, "postal_code")),
			"phone":                strOrNil(profileString(profile, "phone")),
			"email":                strOrNil(profileString(profile, "email")),
			"npwp":                 strOrNil(profileString(profile, "npwp")),
			"has_npwp":             profileBool(profile, "has_npwp"),
			"ptkp":                 strOrNil(profileString(profile, "ptkp")),
			"bpjs_ketenagakerjaan": strOrNil(profileString(profile, "bpjs_ketenagakerjaan")),
			"bpjs_kesehatan":       strOrNil(profileString(profile, "bpjs_kesehatan")),
			"bank_name":            strOrNil(profileString(profile, "bank_name")),
			"bank_account_number":  strOrNil(profileString(profile, "bank_account_number")),
			"bank_account_name":    strOrNil(profileString(profile, "bank_account_name")),
			"bank_cabang":          strOrNil(profileString(profile, "bank_cabang")),
		}
	}

	var placement any
	if active.ID != 0 {
		placement = httpx.H{
			"id":                      active.ID,
			"work_base":               workBaseObject(active.WorkBaseID, bases),
			"department":              nameObject(active.DepartmentID, departments),
			"position":                nameObject(active.PositionID, positions),
			"employment_status":       strOrNil(active.EmploymentStatus),
			"employment_status_label": k.employment.labelFor(active.EmploymentStatus),
			"employment_status_warna": k.employment.warnaFor(active.EmploymentStatus),
			"contract_type":           strOrNil(active.ContractType),
			"contract_type_label":     k.contract.labelFor(active.ContractType),
			"contract_type_warna":     k.contract.warnaFor(active.ContractType),
			"payroll_cycle":           strOrNil(active.PayrollCycle),
			"payroll_cycle_label":     k.payroll.labelFor(active.PayrollCycle),
			"start_date":              strOrNil(active.StartDate),
			"tenure_start_date":       strOrNil(active.TenureStartDate),
			"change_reason":           strOrNil(active.ChangeReason),
			"change_reason_label":     k.change.labelFor(active.ChangeReason),
		}
	}

	contractType := active.ContractType
	if contractType == "" {
		contractType = last.ContractType
	}
	tenureStart := active.TenureStartDate
	if active.ID == 0 {
		tenureStart = last.TenureStartDate
	}
	var latestContract any
	if c, ok := h.latestContracts([]int64{employee.ID})[employee.ID]; ok {
		latestContract = c
	}

	return httpx.H{
		"id":              employee.ID,
		"uuid":            employee.UUID,
		"employee_code":   employee.EmployeeCode,
		"contract_type":   strOrNil(contractType),
		"nip":             nullString(employee.Nip),
		"nik":             nullString(employee.Nik),
		"name":            employee.Name,
		"photo_url":       photoURL(employee.Photo.String),
		"is_active":       employee.IsActive,
		"has_account":     employee.UserID.Valid,
		"profile":         profileObj,
		"placement":       placement,
		"latest_contract": latestContract,
		"tenure":          tenure(tenureStart),
	}, nil
}

func profileString(profile map[string]any, key string) string {
	v := profileValue(profile, key)
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func genderLabel(g string) any {
	switch g {
	case "L":
		return "Laki-laki"
	case "P":
		return "Perempuan"
	}
	return nil
}

func tenure(start string) any {
	if start == "" {
		return nil
	}
	startT, err := time.ParseInLocation("2006-01-02", start, time.Local)
	if err != nil {
		return nil
	}
	nowT, _ := time.ParseInLocation("2006-01-02", today(), time.Local)
	if startT.After(nowT) {
		return nil
	}
	years := nowT.Year() - startT.Year()
	months := int(nowT.Month()) - int(startT.Month())
	days := nowT.Day() - startT.Day()
	if days < 0 {
		months--
		prev := time.Date(nowT.Year(), nowT.Month(), 0, 0, 0, 0, 0, nowT.Location())
		days += prev.Day()
	}
	if months < 0 {
		years--
		months += 12
	}
	parts := []string{}
	if years > 0 {
		parts = append(parts, fmt.Sprintf("%d tahun", years))
	}
	if months > 0 {
		parts = append(parts, fmt.Sprintf("%d bulan", months))
	}
	if days > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%d hari", days))
	}
	return httpx.H{
		"years": years, "months": months, "days": days,
		"label": strings.Join(parts, " "),
	}
}
