package employees

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"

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
	h.deps.DB.Raw(`SELECT id, employee_id, termination_type,
		DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective_date
		FROM employee_terminations WHERE employee_id IN (`+inPlaceholders(len(ids))+`)
		  AND deleted_at IS NULL ORDER BY effective_date DESC, id DESC`, toAny(ids)...).Scan(&rows)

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

// ---------------------------------------------------------------------------
// Ordering
// ---------------------------------------------------------------------------

func (h *handler) orderingIndex(w http.ResponseWriter, r *http.Request) {
	groupID := parseInt(r.URL.Query().Get("group_id"))

	var groups []httpx.H
	var groupRows []struct {
		ID    int64  `gorm:"column:id"`
		Name  string `gorm:"column:name"`
		Label string `gorm:"column:group_label"`
	}
	h.deps.DB.Raw(`SELECT id, name, group_label FROM employee_group_masters
		WHERE deleted_at IS NULL AND is_active = 1 ORDER BY group_label, name`).Scan(&groupRows)
	for _, row := range groupRows {
		groups = append(groups, httpx.H{"id": row.ID, "name": row.Name, "group_label": row.Label})
	}
	if groups == nil {
		groups = []httpx.H{}
	}

	query := `SELECT employees.id, employees.name, employees.employee_code, employees.nik,
		employees.photo, employees.no_urut FROM employees WHERE employees.deleted_at IS NULL`
	args := []any{}
	if groupID > 0 {
		query += ` AND EXISTS (SELECT 1 FROM employee_group_members m
			WHERE m.employee_id = employees.id AND m.deleted_at IS NULL AND m.employee_group_master_id = ?)`
		args = append(args, groupID)
	}
	query += " ORDER BY (employees.no_urut IS NULL) ASC, employees.no_urut ASC, employees.name ASC"

	var rows []struct {
		ID           int64          `gorm:"column:id"`
		Name         string         `gorm:"column:name"`
		EmployeeCode string         `gorm:"column:employee_code"`
		Nik          sql.NullString `gorm:"column:nik"`
		Photo        sql.NullString `gorm:"column:photo"`
		NoUrut       sql.NullInt64  `gorm:"column:no_urut"`
	}
	h.deps.DB.Raw(query, args...).Scan(&rows)

	employees := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		employees = append(employees, httpx.H{
			"id":            row.ID,
			"name":          row.Name,
			"employee_code": row.EmployeeCode,
			"nik":           nullString(row.Nik),
			"photo_url":     photoURL(row.Photo.String),
			"no_urut":       nullInt(row.NoUrut),
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"employees": employees, "groups": groups})
}

func (h *handler) orderingReorder(w http.ResponseWriter, r *http.Request) {
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	list, ok := p.values["ordered_ids"].([]any)
	if !ok || len(list) == 0 {
		respondErrors(w, fieldErrors{"ordered_ids": {"The ordered ids field is required."}})
		return
	}
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for index, raw := range list {
			id := asInt64(raw)
			if id == 0 {
				continue
			}
			if err := tx.Exec(`UPDATE employees SET no_urut = ?, updated_at = NOW()
				WHERE id = ? AND deleted_at IS NULL`, index+1, id).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Urutan gagal disimpan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Urutan berhasil disimpan."})
}

func (h *handler) orderingAutoNumber(w http.ResponseWriter, r *http.Request) {
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	scope := p.str("scope")
	groupID := p.intOrZero("group_id")

	query := `SELECT employees.id FROM employees WHERE employees.deleted_at IS NULL`
	args := []any{}
	if scope == "group" {
		if groupID == 0 {
			respondErrors(w, fieldErrors{"group_id": {"The group id field is required."}})
			return
		}
		query += ` AND EXISTS (SELECT 1 FROM employee_group_members m
			WHERE m.employee_id = employees.id AND m.deleted_at IS NULL AND m.employee_group_master_id = ?)`
		args = append(args, groupID)
	}
	query += " ORDER BY (employees.no_urut IS NULL) ASC, employees.no_urut ASC, employees.name ASC"

	var ids []int64
	h.deps.DB.Raw(query, args...).Scan(&ids)

	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for index, id := range ids {
			if err := tx.Exec(`UPDATE employees SET no_urut = ?, updated_at = NOW() WHERE id = ?`,
				index+1, id).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Auto-number gagal.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": fmt.Sprintf("Nomor urut %d karyawan berhasil dibuat.", len(ids)),
		"data":    httpx.H{"total": len(ids)},
	})
}
