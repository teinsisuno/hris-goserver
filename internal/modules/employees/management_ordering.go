package employees

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"hris/internal/httpx"
)

// ---------------------------------------------------------------------------
// GET /api/v1/employees/management
// ---------------------------------------------------------------------------

func (h *handler) managementIndex(w http.ResponseWriter, r *http.Request) {
	workBaseID := parseInt(r.URL.Query().Get("work_base_id"))
	if workBaseID == 0 {
		respondErrors(w, fieldErrors{"work_base_id": {
			"Pilih work base terlebih dahulu — daftar karyawan selalu dibaca per buku.",
		}})
		return
	}
	if !h.exists("work_bases", workBaseID) {
		respondErrors(w, fieldErrors{"work_base_id": {"The selected work base id is invalid."}})
		return
	}

	search := strings.TrimSpace(r.URL.Query().Get("search"))
	sortKey := r.URL.Query().Get("sort")
	direction := strings.ToLower(r.URL.Query().Get("direction"))
	if direction != "desc" {
		direction = "asc"
	}
	if !inList(sortKey, []string{"employee_code", "name", "employment_status_label"}) {
		sortKey = ""
	}

	where := []string{
		"employees.deleted_at IS NULL",
		`EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = employees.id AND wh.deleted_at IS NULL
			  AND wh.work_base_id = ? AND ` + latestPlacementSQL + `)`,
	}
	args := []any{workBaseID}
	if search != "" {
		like := "%" + search + "%"
		where = append(where, "(employees.name LIKE ? OR employees.employee_code LIKE ? OR employees.nip LIKE ? OR employees.nik LIKE ?)")
		args = append(args, like, like, like, like)
	}

	order := "employees.no_urut ASC, employees.name ASC"
	switch sortKey {
	case "employee_code":
		order = "employees.employee_code IS NULL ASC, employees.employee_code " + direction + ", employees.id ASC"
	case "name":
		order = "employees.name " + direction + ", employees.id ASC"
	case "employment_status_label":
		statusSub := `(SELECT h.employment_status FROM employee_work_histories h
			WHERE h.employee_id = employees.id AND h.deleted_at IS NULL
			ORDER BY h.start_date DESC, h.id DESC LIMIT 1)`
		labelSub := `(SELECT k.label FROM konstanta k WHERE k.grup = 'employment_status' AND k.kode = ` + statusSub + `)`
		order = labelSub + " IS NULL ASC, " + labelSub + " " + direction + ", employees.id ASC"
	}

	page, perPage := parsePageParams(r, 25)

	whereSQL := strings.Join(where, " AND ")
	var total int64
	h.deps.DB.Table("employees").Where(whereSQL, args...).Count(&total)

	var rows []employeeRow
	err := h.deps.DB.Raw(`SELECT employees.id, employees.uuid, employees.user_id, employees.employee_code,
		employees.nip, employees.nik, employees.name, employees.photo, employees.no_urut, employees.is_active
		FROM employees WHERE `+whereSQL+` ORDER BY `+order+` LIMIT ? OFFSET ?`,
		append(args, perPage, (page-1)*perPage)...).Scan(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat daftar karyawan.")
		return
	}

	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	latest, _ := h.historiesFor(ids)
	k := loadAllKonstanta(h.deps.DB)
	departments := h.departmentNames()
	positions := h.positionNames()
	bases := h.workBases()
	contracts := h.latestContracts(ids)
	terminations := h.latestTerminations(ids)

	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		history := latest[row.ID]
		item := httpx.H{
			"id":                      row.ID,
			"employee_code":           row.EmployeeCode,
			"nip":                     nullString(row.Nip),
			"nik":                     nullString(row.Nik),
			"name":                    row.Name,
			"is_active":               row.IsActive,
			"employment_status":       strOrNil(history.EmploymentStatus),
			"employment_status_label": k.employment.labelFor(history.EmploymentStatus),
			"employment_status_warna": k.employment.warnaFor(history.EmploymentStatus),
			"position":                positionName(history.PositionID, positions),
			"department":              departmentName(history.DepartmentID, departments),
			"work_base":               workBaseObject(history.WorkBaseID, bases),
			"contract_type":           strOrNil(history.ContractType),
			"contract_type_label":     k.contract.labelFor(history.ContractType),
			"contract_type_warna":     k.contract.warnaFor(history.ContractType),
			"contract":                contracts[row.ID],
			"termination":             terminations[row.ID],
		}
		data = append(data, item)
	}

	httpx.JSON(w, http.StatusOK, paginator(r, data, int(total), perPage, page, nil))
}

func (h *handler) latestContracts(ids []int64) map[int64]httpx.H {
	out := map[int64]httpx.H{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID     int64          `gorm:"column:employee_id"`
		ID             int64          `gorm:"column:id"`
		ContractNumber string         `gorm:"column:contract_number"`
		StartDate      string         `gorm:"column:start_date"`
		EndDate        string         `gorm:"column:end_date"`
		Status         sql.NullString `gorm:"column:status"`
		DurationMonths sql.NullInt64  `gorm:"column:duration_months"`
	}
	h.deps.DB.Raw(`SELECT employee_id, id, contract_number,
		DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date, status,
		duration_months
		FROM employee_contracts WHERE employee_id IN (`+inPlaceholders(len(ids))+`)
		  AND is_latest = 1 AND deleted_at IS NULL
		ORDER BY employee_id, start_date DESC, id DESC`, toAny(ids)...).Scan(&rows)

	k := loadAllKonstanta(h.deps.DB)
	seen := map[int64]bool{}
	todayT, _ := time.ParseInLocation("2006-01-02", today(), time.Local)
	for _, row := range rows {
		if seen[row.EmployeeID] || row.ID == 0 {
			continue
		}
		seen[row.EmployeeID] = true
		var daysLeft any
		expired := false
		if row.EndDate != "" {
			if t, err := time.ParseInLocation("2006-01-02", row.EndDate, time.Local); err == nil {
				daysLeft = int(t.Sub(todayT).Hours() / 24)
				expired = t.Before(todayT)
			}
		}
		out[row.EmployeeID] = httpx.H{
			"id":              row.ID,
			"contract_number": row.ContractNumber,
			"start_date":      strOrNil(row.StartDate),
			"end_date":        strOrNil(row.EndDate),
			"status":          nullString(row.Status),
			"status_label":    k.contractStatus.labelFor(row.Status.String),
			"status_warna":    k.contractStatus.warnaFor(row.Status.String),
			"is_expired":      expired,
			"days_left":       daysLeft,
			"duration_months": nullInt(row.DurationMonths),
		}
	}
	return out
}

// latestTerminations returns the termination that is still in effect for each
// employee: the latest row of an employee who is not active. A rehire flips
// `employees.is_active` back to 1, so the old termination stops being returned
// and the list stops showing a resigned status for an employee who works again.
// Keying off the employee flag (not the newest work period) also keeps import
// artifacts visible when a live termination points at an older period.
func (h *handler) latestTerminations(ids []int64) map[int64]httpx.H {
	out := map[int64]httpx.H{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		ID              int64  `gorm:"column:id"`
		EmployeeID      int64  `gorm:"column:employee_id"`
		TerminationType string `gorm:"column:termination_type"`
		EffectiveDate   string `gorm:"column:effective_date"`
	}
	h.deps.DB.Raw(`SELECT t.id, t.employee_id, t.termination_type,
		DATE_FORMAT(t.effective_date,'%Y-%m-%d') AS effective_date
		FROM employee_terminations t
		JOIN employees e ON e.id = t.employee_id AND e.deleted_at IS NULL AND e.is_active = 0
		WHERE t.employee_id IN (`+inPlaceholders(len(ids))+`)
		  AND t.deleted_at IS NULL
		ORDER BY t.effective_date DESC, t.id DESC`, toAny(ids)...).Scan(&rows)

	k := loadAllKonstanta(h.deps.DB)
	seen := map[int64]bool{}
	for _, row := range rows {
		if seen[row.EmployeeID] || row.ID == 0 {
			continue
		}
		seen[row.EmployeeID] = true
		out[row.EmployeeID] = httpx.H{
			"id":                     row.ID,
			"termination_type":       row.TerminationType,
			"termination_type_label": k.termination.labelFor(row.TerminationType),
			"termination_type_warna": k.termination.warnaFor(row.TerminationType),
			"effective_date":         strOrNil(row.EffectiveDate),
		}
	}
	return out
}
