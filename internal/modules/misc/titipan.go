package misc

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type payPeriod struct {
	ID        int64  `gorm:"column:id"`
	Name      string `gorm:"column:name"`
	StartDate string `gorm:"column:start_date"`
	EndDate   string `gorm:"column:end_date"`
}

type titipanRow struct {
	ID           int64          `gorm:"column:id"`
	UUID         sql.NullString `gorm:"column:uuid"`
	Nama         string         `gorm:"column:nama"`
	EmployeeCode sql.NullString `gorm:"column:employee_code"`
	StartDate    sql.NullString `gorm:"column:start_date"`
	EndDate      sql.NullString `gorm:"column:end_date"`
	Status       string         `gorm:"column:status"`
	Component    sql.NullString `gorm:"column:component"`
	CreatedBy    sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy    sql.NullInt64  `gorm:"column:updated_by"`
	CreatedAt    sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt    sql.NullTime   `gorm:"column:updated_at"`
}

func (row titipanRow) mapValue() httpx.H {
	return httpx.H{
		"id":            row.ID,
		"uuid":          nullStr(row.UUID),
		"nama":          row.Nama,
		"employee_code": nullStr(row.EmployeeCode),
		"start_date":    nullStr(row.StartDate),
		"end_date":      nullStr(row.EndDate),
		"status":        row.Status,
		"component":     decodeJSONCol(row.Component),
		"created_by":    nullInt(row.CreatedBy),
		"updated_by":    nullInt(row.UpdatedBy),
		"created_at":    nullTime(row.CreatedAt),
		"updated_at":    nullTime(row.UpdatedAt),
	}
}

func (h *handler) fetchPeriod(id int64) (*payPeriod, bool) {
	var period payPeriod
	err := h.deps.DB.Table("pay_periods").
		Select("id, name, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date").
		Where("id = ? AND deleted_at IS NULL", id).Take(&period).Error
	if err != nil || period.StartDate == "" || period.EndDate == "" {
		return nil, false
	}
	return &period, true
}

func (h *handler) allPeriods() []httpx.H {
	rows := []payPeriod{}
	_ = h.deps.DB.Table("pay_periods").
		Select("id, name, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date").
		Where("deleted_at IS NULL").Order("start_date DESC").Find(&rows).Error
	out := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		out = append(out, httpx.H{"id": row.ID, "name": row.Name, "start_date": row.StartDate, "end_date": row.EndDate})
	}
	return out
}

func (h *handler) titipanPeriods(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.allPeriods()})
}

func (h *handler) titipanGenerate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PeriodID int64 `json:"period_id"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	if req.PeriodID <= 0 {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	period, ok := h.fetchPeriod(req.PeriodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	created, herr := h.generateTitipanRoster(period, h.userID(r))
	if herr != nil {
		herr.write(w)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Roster berhasil digenerate: " + strconv.Itoa(created) + " entri baru.",
		"created": created,
	})
}

func (h *handler) titipanRegenerate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PeriodID int64 `json:"period_id"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	if req.PeriodID <= 0 {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	period, ok := h.fetchPeriod(req.PeriodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	if err := h.deps.DB.Exec("DELETE FROM karyawan_titipan_rosters WHERE date BETWEEN ? AND ?",
		period.StartDate, period.EndDate).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Roster gagal dihapus.")
		return
	}
	created, herr := h.generateTitipanRoster(period, h.userID(r))
	if herr != nil {
		herr.write(w)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Roster berhasil digenerate: " + strconv.Itoa(created) + " entri baru.",
		"created": created,
	})
}

func (h *handler) generateTitipanRoster(period *payPeriod, userID int64) (int, *httpError) {
	start, err := time.ParseInLocation("2006-01-02", period.StartDate, time.Local)
	if err != nil {
		return 0, fail(http.StatusUnprocessableEntity, "Periode tidak valid.")
	}
	end, err := time.ParseInLocation("2006-01-02", period.EndDate, time.Local)
	if err != nil {
		return 0, fail(http.StatusUnprocessableEntity, "Periode tidak valid.")
	}
	today := time.Now()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	if end.After(today) {
		end = today
	}

	employees := []struct {
		ID int64
	}{}
	_ = h.deps.DB.Table("karyawan_titipan").Select("id").
		Where("status = 'aktif' AND deleted_at IS NULL").Find(&employees).Error
	if len(employees) == 0 {
		return 0, fail(http.StatusUnprocessableEntity, "Tidak ada karyawan titipan aktif.")
	}

	created := 0
	for _, employee := range employees {
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			date := d.Format("2006-01-02")
			var exists int64
			_ = h.deps.DB.Table("karyawan_titipan_rosters").
				Where("karyawan_titipan_id = ? AND date = ?", employee.ID, date).Count(&exists).Error
			if exists > 0 {
				continue
			}
			if err := h.deps.DB.Exec(`INSERT INTO karyawan_titipan_rosters
				(uuid, karyawan_titipan_id, date, status, created_by, created_at, updated_at)
				VALUES (?, ?, ?, 'H', ?, NOW(), NOW())`, uuidV4(), employee.ID, date, userID).Error; err != nil {
				return created, fail(http.StatusInternalServerError, "Roster gagal digenerate.")
			}
			created++
		}
	}
	return created, nil
}

// userID returns the authenticated user's id for audit columns.
func (h *handler) userID(r *http.Request) int64 {
	if u := auth.UserFrom(r.Context()); u != nil {
		return u.ID
	}
	return 0
}

func (h *handler) titipanRoster(w http.ResponseWriter, r *http.Request) {
	periodID := int64(httpx.QueryInt(r, "period_id", 0))
	var period *payPeriod
	if periodID > 0 {
		period, _ = h.fetchPeriod(periodID)
	} else {
		var row payPeriod
		err := h.deps.DB.Table("pay_periods").
			Select("id, name, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date").
			Where("deleted_at IS NULL").Order("start_date DESC").Take(&row).Error
		if err == nil {
			period = &row
		}
	}
	periods := h.allPeriods()
	if period == nil {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"dates": []any{}, "records": []any{}, "periods": periods, "period": nil,
		})
		return
	}

	start, _ := time.ParseInLocation("2006-01-02", period.StartDate, time.Local)
	end, _ := time.ParseInLocation("2006-01-02", period.EndDate, time.Local)
	today := time.Now()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	if end.After(today) {
		end = today
	}

	dates := []httpx.H{}
	dateStrings := []string{}
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		dates = append(dates, httpx.H{
			"date":       d.Format("2006-01-02"),
			"day":        d.Format("02"),
			"day_name":   indonesianShortDays[d.Weekday()],
			"is_weekend": d.Weekday() == time.Sunday,
		})
		dateStrings = append(dateStrings, d.Format("2006-01-02"))
	}

	employees := []titipanRow{}
	_ = h.deps.DB.Table("karyawan_titipan").
		Select("id, nama, employee_code").Where("status = 'aktif' AND deleted_at IS NULL").
		Order("nama ASC").Find(&employees).Error

	type rosterCell struct {
		ID     int64  `gorm:"column:id"`
		EmpID  int64  `gorm:"column:karyawan_titipan_id"`
		Date   string `gorm:"column:date"`
		Status string `gorm:"column:status"`
	}
	cells := []rosterCell{}
	empIDs := make([]int64, 0, len(employees))
	for _, e := range employees {
		empIDs = append(empIDs, e.ID)
	}
	if len(empIDs) > 0 {
		_ = h.deps.DB.Table("karyawan_titipan_rosters").
			Select("id, karyawan_titipan_id, DATE_FORMAT(date, '%Y-%m-%d') AS date, status").
			Where("karyawan_titipan_id IN ? AND date BETWEEN ? AND ?", empIDs, period.StartDate, end.Format("2006-01-02")).
			Find(&cells).Error
	}
	cellMap := map[int64]map[string]rosterCell{}
	for _, c := range cells {
		if cellMap[c.EmpID] == nil {
			cellMap[c.EmpID] = map[string]rosterCell{}
		}
		cellMap[c.EmpID][c.Date] = c
	}

	records := make([]httpx.H, 0, len(employees))
	for _, employee := range employees {
		attendance := map[string]any{}
		for _, date := range dateStrings {
			cell, ok := cellMap[employee.ID][date]
			if !ok {
				attendance[date] = httpx.H{"roster_id": nil, "status": "-"}
				continue
			}
			attendance[date] = httpx.H{"roster_id": cell.ID, "status": cell.Status}
		}
		records = append(records, httpx.H{
			"id":            employee.ID,
			"nama":          employee.Nama,
			"employee_code": nullStr(employee.EmployeeCode),
			"attendance":    attendance,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"dates":   dates,
		"records": records,
		"periods": periods,
		"period":  httpx.H{"id": period.ID, "name": period.Name},
	})
}

func (h *handler) titipanUpdateRoster(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	allowed := map[string]bool{"H": true, "A": true, "C": true, "I": true, "S": true, "Off": true, "-": true}
	if !allowed[req.Status] {
		httpx.Validation(w, map[string][]string{"status": {"The selected status is invalid."}})
		return
	}
	var count int64
	_ = h.deps.DB.Table("karyawan_titipan_rosters").Where("id = ?", id).Count(&count).Error
	if count == 0 {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	err := h.deps.DB.Exec("UPDATE karyawan_titipan_rosters SET status = ?, updated_by = ?, updated_at = NOW() WHERE id = ?",
		req.Status, h.userID(r), id).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Status gagal diupdate.")
		return
	}
	row := struct {
		ID        int64          `gorm:"column:id"`
		UUID      sql.NullString `gorm:"column:uuid"`
		EmpID     int64          `gorm:"column:karyawan_titipan_id"`
		Date      string         `gorm:"column:date"`
		Stat      string         `gorm:"column:status"`
		CreatedBy sql.NullInt64  `gorm:"column:created_by"`
		UpdatedBy sql.NullInt64  `gorm:"column:updated_by"`
		CreatedAt sql.NullTime   `gorm:"column:created_at"`
		UpdatedAt sql.NullTime   `gorm:"column:updated_at"`
	}{}
	_ = h.deps.DB.Table("karyawan_titipan_rosters").
		Select("id, uuid, karyawan_titipan_id, DATE_FORMAT(date, '%Y-%m-%d') AS date, status, created_by, updated_by, created_at, updated_at").
		Where("id = ?", id).Take(&row).Error
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Status berhasil diupdate.",
		"data": httpx.H{
			"id": row.ID, "uuid": nullStr(row.UUID), "karyawan_titipan_id": row.EmpID,
			"date": row.Date, "status": row.Stat,
			"created_by": nullInt(row.CreatedBy), "updated_by": nullInt(row.UpdatedBy),
			"created_at": nullTime(row.CreatedAt), "updated_at": nullTime(row.UpdatedAt),
		},
	})
}

func (h *handler) titipanIndex(w http.ResponseWriter, r *http.Request) {
	page, perPage := httpx.PageParams(r, 15)
	offset := (page - 1) * perPage
	q := h.deps.DB.Table("karyawan_titipan").Where("deleted_at IS NULL")
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		like := likeContains(search)
		q = q.Where("(nama LIKE ? OR employee_code LIKE ?)", like, like)
	}
	if status := r.URL.Query().Get("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	q.Count(&total)
	rows := []titipanRow{}
	_ = q.Select("id, uuid, nama, employee_code, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, " +
		"DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date, status, component, created_by, updated_by, created_at, updated_at").
		Order("created_at DESC").Offset(offset).Limit(perPage).Find(&rows).Error

	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	lastPage := 0
	if total > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": data,
		"pagination": httpx.H{
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
		},
	})
}

func (h *handler) titipanStore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nama         string   `json:"nama"`
		EmployeeCode *string  `json:"employee_code"`
		PeriodID     int64    `json:"period_id"`
		UangMakan    *float64 `json:"uang_makan"`
		Status       string   `json:"status"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	fields := map[string][]string{}
	if strings.TrimSpace(req.Nama) == "" {
		fields["nama"] = []string{"The nama field is required."}
	} else if len([]rune(req.Nama)) > 200 {
		fields["nama"] = []string{"The nama may not be greater than 200 characters."}
	}
	code := any(nil)
	if req.EmployeeCode != nil && strings.TrimSpace(*req.EmployeeCode) != "" {
		trimmed := strings.TrimSpace(*req.EmployeeCode)
		if len(trimmed) > 50 {
			fields["employee_code"] = []string{"The employee code may not be greater than 50 characters."}
		} else {
			var count int64
			_ = h.deps.DB.Table("karyawan_titipan").Where("employee_code = ?", trimmed).Count(&count).Error
			if count > 0 {
				fields["employee_code"] = []string{"The employee code has already been taken."}
			}
			code = trimmed
		}
	}
	if req.PeriodID <= 0 {
		fields["period_id"] = []string{"The period id field is required."}
	}
	if req.UangMakan != nil && *req.UangMakan < 0 {
		fields["uang_makan"] = []string{"The uang makan must be at least 0."}
	}
	if req.Status != "aktif" && req.Status != "nonaktif" {
		fields["status"] = []string{"The selected status is invalid."}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	period, ok := h.fetchPeriod(req.PeriodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	uangMakan := float64(0)
	if req.UangMakan != nil {
		uangMakan = *req.UangMakan
	}
	component, _ := json.Marshal(map[string]any{"uang_makan": uangMakan})
	user := h.userID(r)
	err := h.deps.DB.Exec(`INSERT INTO karyawan_titipan
		(uuid, nama, employee_code, start_date, end_date, status, component, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuidV4(), req.Nama, code, period.StartDate, period.EndDate, req.Status, string(component), user).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Karyawan titipan gagal disimpan.")
		return
	}
	var id int64
	_ = h.deps.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error

	// Build the default roster for the period, capped at today.
	start, _ := time.ParseInLocation("2006-01-02", period.StartDate, time.Local)
	end, _ := time.ParseInLocation("2006-01-02", period.EndDate, time.Local)
	today := time.Now()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	if end.After(today) {
		end = today
	}
	rosterCount := 0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		_ = h.deps.DB.Exec(`INSERT INTO karyawan_titipan_rosters
			(uuid, karyawan_titipan_id, date, status, created_by, created_at, updated_at)
			VALUES (?, ?, ?, 'H', ?, NOW(), NOW())`, uuidV4(), id, d.Format("2006-01-02"), user).Error
		rosterCount++
	}
	row, herr := h.findTitipan(id)
	if herr != nil {
		herr.write(w)
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message":      "Karyawan titipan berhasil ditambahkan dengan " + strconv.Itoa(rosterCount) + " entri roster.",
		"data":         row.mapValue(),
		"roster_count": rosterCount,
	})
}

func (h *handler) findTitipan(id int64) (*titipanRow, *httpError) {
	var row titipanRow
	err := h.deps.DB.Table("karyawan_titipan").
		Select("id, uuid, nama, employee_code, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, "+
			"DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date, status, component, created_by, updated_by, created_at, updated_at").
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil {
		return nil, fail(http.StatusNotFound, "Data tidak ditemukan.")
	}
	return &row, nil
}

func (h *handler) titipanShow(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	row, herr := h.findTitipan(id)
	if herr != nil {
		herr.write(w)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row.mapValue()})
}

func (h *handler) titipanUpdate(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	existing, herr := h.findTitipan(id)
	if herr != nil {
		herr.write(w)
		return
	}
	var raw map[string]json.RawMessage
	if herr := decodeJSON(r, &raw); herr != nil {
		herr.write(w)
		return
	}
	var nama, status string
	_ = json.Unmarshal(raw["nama"], &nama)
	_ = json.Unmarshal(raw["status"], &status)
	fields := map[string][]string{}
	if strings.TrimSpace(nama) == "" {
		fields["nama"] = []string{"The nama field is required."}
	}
	if status != "aktif" && status != "nonaktif" {
		fields["status"] = []string{"The selected status is invalid."}
	}
	updates := map[string]any{
		"nama":       nama,
		"status":     status,
		"updated_by": h.userID(r),
		"updated_at": nowTime(),
	}
	if v, ok := raw["employee_code"]; ok {
		var code *string
		_ = json.Unmarshal(v, &code)
		if code != nil && strings.TrimSpace(*code) != "" {
			trimmed := strings.TrimSpace(*code)
			var count int64
			_ = h.deps.DB.Table("karyawan_titipan").
				Where("employee_code = ? AND id <> ?", trimmed, id).Count(&count).Error
			if count > 0 {
				fields["employee_code"] = []string{"The employee code has already been taken."}
			}
			updates["employee_code"] = trimmed
		} else {
			updates["employee_code"] = nil
		}
	}
	if v, ok := raw["start_date"]; ok {
		var date *string
		_ = json.Unmarshal(v, &date)
		if date != nil && *date != "" {
			if !validDate(*date) {
				fields["start_date"] = []string{"The start date is not a valid date."}
			} else {
				updates["start_date"] = *date
			}
		} else {
			updates["start_date"] = nil
		}
	}
	if v, ok := raw["end_date"]; ok {
		var date *string
		_ = json.Unmarshal(v, &date)
		if date != nil && *date != "" {
			if !validDate(*date) {
				fields["end_date"] = []string{"The end date is not a valid date."}
			} else {
				updates["end_date"] = *date
			}
		} else {
			updates["end_date"] = nil
		}
	}
	if v, ok := raw["component"]; ok {
		var asString *string
		if json.Unmarshal(v, &asString) == nil {
			if asString == nil || strings.TrimSpace(*asString) == "" {
				updates["component"] = nil
			} else {
				var decoded any
				if err := json.Unmarshal([]byte(*asString), &decoded); err != nil {
					fields["component"] = []string{"The component field must be a valid JSON string."}
				} else {
					updates["component"] = *asString
				}
			}
		} else {
			updates["component"] = string(v)
		}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	start, end := existing.StartDate.String, existing.EndDate.String
	if v, ok := updates["start_date"].(string); ok {
		start = v
	}
	if v, ok := updates["end_date"].(string); ok {
		end = v
	}
	if start != "" && end != "" && end < start {
		httpx.Validation(w, map[string][]string{"end_date": {"The end date must be a date after or equal to start date."}})
		return
	}
	if err := h.deps.DB.Table("karyawan_titipan").Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Karyawan titipan gagal diupdate.")
		return
	}
	row, herr := h.findTitipan(id)
	if herr != nil {
		herr.write(w)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Karyawan titipan berhasil diupdate.",
		"data":    row.mapValue(),
	})
}

func (h *handler) titipanDestroy(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	if _, herr := h.findTitipan(id); herr != nil {
		herr.write(w)
		return
	}
	if err := h.deps.DB.Exec("UPDATE karyawan_titipan SET deleted_at = NOW(), updated_at = NOW() WHERE id = ?", id).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Karyawan titipan gagal dihapus.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Karyawan titipan berhasil dihapus."})
}

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}
