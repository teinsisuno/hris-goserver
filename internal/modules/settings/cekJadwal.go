package settings

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type rosterRow struct {
	ID              int64      `gorm:"column:id"`
	EmployeeID      int64      `gorm:"column:employee_id"`
	ShiftID         *int64     `gorm:"column:shift_id"`
	WorkPatternID   *int64     `gorm:"column:work_pattern_id"`
	Date            *time.Time `gorm:"column:date"`
	ShiftCode       *string    `gorm:"column:shift_code"`
	WorkPatternType *string    `gorm:"column:work_pattern_type"`
	ExternalCode    *string    `gorm:"column:external_code"`
	EmployeeName    *string    `gorm:"column:employee_name"`
	EmployeeNip     *string    `gorm:"column:employee_nip"`
	EmployeeCode    *string    `gorm:"column:employee_code"`
}

type rawLogRow struct {
	EmployeeCode string    `gorm:"column:employee_code"`
	ScanDatetime time.Time `gorm:"column:scan_datetime"`
}

func (h *handler) loadPeriod(id int64) (*payPeriod, bool) {
	var row payPeriod
	err := h.deps.DB.Table("pay_periods").Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func strPtrOrDash(s *string) any {
	if s == nil || *s == "" {
		return "-"
	}
	return *s
}

func strVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (h *handler) shiftsByID(ids []int64) map[int64]*shift {
	out := map[int64]*shift{}
	if len(ids) == 0 {
		return out
	}
	rows := []shift{}
	_ = h.deps.DB.Table("sch_shifts").
		Select("id, work_pattern_id, code, name, external_code, work_hour_start, work_hour_end, check_in_start, check_in_end, is_active").
		Where("id IN ? AND deleted_at IS NULL", ids).
		Find(&rows).Error
	for i := range rows {
		out[rows[i].ID] = &rows[i]
	}
	return out
}

func (h *handler) activeShiftsByWorkPattern(ids []int64) map[int64][]shift {
	out := map[int64][]shift{}
	if len(ids) == 0 {
		return out
	}
	rows := []shift{}
	_ = h.deps.DB.Table("sch_shifts").
		Select("id, work_pattern_id, code, name, external_code, work_hour_start, work_hour_end, check_in_start, check_in_end, is_active").
		Where("work_pattern_id IN ? AND is_active = 1 AND deleted_at IS NULL", ids).
		Order("id").
		Find(&rows).Error
	for i := range rows {
		if rows[i].WorkPatternID == nil {
			continue
		}
		out[*rows[i].WorkPatternID] = append(out[*rows[i].WorkPatternID], rows[i])
	}
	return out
}

type workPatternLite struct {
	ID   int64  `gorm:"column:id"`
	Code string `gorm:"column:code"`
	Name string `gorm:"column:name"`
}

func (h *handler) workPatternsLite(ids []int64) map[int64]workPatternLite {
	out := map[int64]workPatternLite{}
	if len(ids) == 0 {
		return out
	}
	rows := []workPatternLite{}
	_ = h.deps.DB.Table("sch_work_patterns").
		Select("id, code, name").
		Where("id IN ? AND deleted_at IS NULL", ids).
		Find(&rows).Error
	for _, row := range rows {
		out[row.ID] = row
	}
	return out
}

func shiftOptionMaps(shifts []shift) []any {
	out := make([]any, 0, len(shifts))
	for i := range shifts {
		out = append(out, httpx.H{
			"id":            shifts[i].ID,
			"code":          shifts[i].Code,
			"external_code": nilStr(shifts[i].ExternalCode),
		})
	}
	return out
}

func (h *handler) cekJadwalIndex(w http.ResponseWriter, r *http.Request) {
	periodIDRaw := httpx.Query(r, "period_id")
	v := newV()
	var periodID int64
	if periodIDRaw == "" {
		v.add("period_id", "The period id field is required.")
	} else if n, err := strconv.ParseInt(periodIDRaw, 10, 64); err != nil {
		v.add("period_id", "The selected period id is invalid.")
	} else if h.countRows("SELECT COUNT(*) FROM pay_periods WHERE id = ?", n) == 0 {
		v.add("period_id", "The selected period id is invalid.")
	} else {
		periodID = n
	}
	if !v.ok() {
		v.send(w)
		return
	}

	period, ok := h.loadPeriod(periodID)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	startDate := dateOnly(period.StartDate)
	endDate := dateOnly(period.EndDate)

	perPage := httpx.QueryInt(r, "per_page", 50)
	if perPage > 200 {
		perPage = 200
	}
	if perPage < 1 {
		perPage = 50
	}
	page := httpx.QueryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * perPage
	search := httpx.Query(r, "search")

	// Dropdown work patterns.
	wpRows := []workPatternLite{}
	_ = h.deps.DB.Table("sch_work_patterns").
		Select("id, code, name").
		Where("is_active = 1 AND deleted_at IS NULL").
		Order("code").
		Find(&wpRows).Error
	workPatternsOut := make([]any, 0, len(wpRows))
	for _, wp := range wpRows {
		workPatternsOut = append(workPatternsOut, httpx.H{"id": wp.ID, "code": wp.Code, "name": wp.Name})
	}

	baseWhere := "r.deleted_at IS NULL AND r.date BETWEEN ? AND ?"
	baseArgs := []any{startDate, endDate}
	if search != "" {
		baseWhere += " AND (e.name LIKE ? OR e.nip LIKE ?)"
		like := "%" + search + "%"
		baseArgs = append(baseArgs, like, like)
	}

	var total int64
	_ = h.deps.DB.Table("sch_employee_shift_rosters r").
		Joins("LEFT JOIN employees e ON e.id = r.employee_id AND e.deleted_at IS NULL").
		Where(baseWhere, baseArgs...).
		Count(&total).Error

	rows := []rosterRow{}
	_ = h.deps.DB.Table("sch_employee_shift_rosters r").
		Select("r.id, r.employee_id, r.shift_id, r.work_pattern_id, r.date, r.shift_code, r.work_pattern_type, r.external_code, "+
			"e.name AS employee_name, e.nip AS employee_nip, e.employee_code AS employee_code").
		Joins("LEFT JOIN employees e ON e.id = r.employee_id AND e.deleted_at IS NULL").
		Where(baseWhere, baseArgs...).
		Order("r.date").Order("r.id").
		Offset(offset).Limit(perPage).
		Scan(&rows).Error

	wpIDs := []int64{}
	shiftIDs := []int64{}
	codes := []string{}
	for i := range rows {
		if rows[i].WorkPatternID != nil {
			wpIDs = append(wpIDs, *rows[i].WorkPatternID)
		}
		if rows[i].ShiftID != nil {
			shiftIDs = append(shiftIDs, *rows[i].ShiftID)
		}
		if rows[i].EmployeeCode != nil && *rows[i].EmployeeCode != "" {
			codes = append(codes, *rows[i].EmployeeCode)
		}
	}
	shiftsByID := h.shiftsByID(shiftIDs)
	activeByWP := h.activeShiftsByWorkPattern(wpIDs)
	wps := h.workPatternsLite(wpIDs)

	logsByKey := map[string][]rawLogRow{}
	if len(codes) > 0 {
		logs := []rawLogRow{}
		_ = h.deps.DB.Table("att_raw_logs").
			Select("employee_code, scan_datetime").
			Where("employee_code IN ?", codes).
			Where("scan_datetime BETWEEN ? AND ?", startDate+" 05:30:00", endDate+" 23:55:00").
			Order("scan_datetime").
			Find(&logs).Error
		for _, log := range logs {
			key := log.EmployeeCode + "|" + log.ScanDatetime.Format("2006-01-02")
			logsByKey[key] = append(logsByKey[key], log)
		}
	}

	rostersOut := make([]any, 0, len(rows))
	for i := range rows {
		roster := &rows[i]
		dateStr := dateOnly(roster.Date)
		var empCode, dateKey string
		if roster.EmployeeCode != nil {
			empCode = *roster.EmployeeCode
		}
		dateKey = empCode + "|" + dateStr
		logs := logsByKey[dateKey]

		logParts := make([]string, 0, len(logs))
		for _, log := range logs {
			logParts = append(logParts, log.ScanDatetime.Format("15:04"))
		}
		scanLog := "-"
		if len(logParts) > 0 {
			scanLog = joinStrings(logParts, ", ")
		}

		sh := (*shift)(nil)
		if roster.ShiftID != nil {
			sh = shiftsByID[*roster.ShiftID]
		}
		var wpShifts []shift
		if roster.WorkPatternID != nil {
			wpShifts = activeByWP[*roster.WorkPatternID]
		}

		hasCheckIn := false
		var checkInStart, checkInEnd any
		if sh != nil {
			checkInStart = nilStr(sh.CheckInStart)
			checkInEnd = nilStr(sh.CheckInEnd)
			if sh.CheckInStart != nil && sh.CheckInEnd != nil {
				start := *sh.CheckInStart
				end := *sh.CheckInEnd
				for _, log := range logs {
					scanTime := log.ScanDatetime.Format("15:04:05")
					if scanTime >= start && scanTime <= end {
						hasCheckIn = true
						break
					}
				}
			}
		}

		isSunday := roster.Date != nil && roster.Date.Weekday() == time.Sunday
		defaultKode := "None"
		if isSunday {
			defaultKode = "M"
		} else if hasCheckIn {
			if v := strVal(roster.ExternalCode); v != "" {
				defaultKode = v
			} else if sh != nil && strVal(sh.ExternalCode) != "" {
				defaultKode = strVal(sh.ExternalCode)
			}
		}

		jadwal := defaultKode
		if defaultKode == "None" {
			if sh != nil && sh.WorkHourStart != nil && *sh.WorkHourStart != "" {
				jadwal = *sh.WorkHourStart
			} else {
				jadwal = "-"
			}
		}

		shiftCode := any(nil)
		if sh != nil {
			shiftCode = sh.Code
		} else if roster.ShiftCode != nil {
			shiftCode = *roster.ShiftCode
		}

		wpCode := "-"
		if roster.WorkPatternID != nil {
			if wp, exists := wps[*roster.WorkPatternID]; exists && wp.Code != "" {
				wpCode = wp.Code
			}
		}

		rostersOut = append(rostersOut, httpx.H{
			"id":                roster.ID,
			"date":              dateStr,
			"is_sunday":         isSunday,
			"nip":               strPtrOrDash(roster.EmployeeNip),
			"nama":              strPtrOrDash(roster.EmployeeName),
			"scan_log":          scanLog,
			"work_pattern_id":   nilInt(roster.WorkPatternID),
			"work_pattern_code": wpCode,
			"shift_id":          nilInt(roster.ShiftID),
			"shift_code":        shiftCode,
			"external_code":     nilStr(roster.ExternalCode),
			"kode":              defaultKode,
			"jadwal":            jadwal,
			"jadwal_is_red":     defaultKode == "None",
			"has_check_in":      hasCheckIn,
			"shift_options":     shiftOptionMaps(wpShifts),
			"check_in_start":    checkInStart,
			"check_in_end":      checkInEnd,
		})
	}

	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": httpx.H{
			"period":        period.toMap(),
			"work_patterns": workPatternsOut,
			"rosters":       rostersOut,
		},
		"meta": httpx.H{
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
		},
	})
}

func (h *handler) loadRoster(id int64) (*rosterRow, bool) {
	var row rosterRow
	err := h.deps.DB.Table("sch_employee_shift_rosters").
		Where("id = ? AND deleted_at IS NULL", id).
		Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) rosterResponse(roster *rosterRow) map[string]any {
	var wpShifts []shift
	if roster.WorkPatternID != nil {
		wpShifts = h.activeShiftsByWorkPattern([]int64{*roster.WorkPatternID})[*roster.WorkPatternID]
	}

	sh := (*shift)(nil)
	if roster.ShiftID != nil {
		byID := h.shiftsByID([]int64{*roster.ShiftID})
		sh = byID[*roster.ShiftID]
	}

	wpCode := "-"
	if roster.WorkPatternID != nil {
		wps := h.workPatternsLite([]int64{*roster.WorkPatternID})
		if wp, exists := wps[*roster.WorkPatternID]; exists && wp.Code != "" {
			wpCode = wp.Code
		}
	}

	shiftCode := any(nil)
	if sh != nil {
		shiftCode = sh.Code
	} else if roster.ShiftCode != nil {
		shiftCode = *roster.ShiftCode
	}

	kode := "None"
	if strVal(roster.ExternalCode) != "" {
		kode = strVal(roster.ExternalCode)
	}

	return httpx.H{
		"id":                roster.ID,
		"work_pattern_id":   nilInt(roster.WorkPatternID),
		"work_pattern_code": wpCode,
		"shift_id":          nilInt(roster.ShiftID),
		"shift_code":        shiftCode,
		"external_code":     nilStr(roster.ExternalCode),
		"kode":              kode,
		"shift_options":     shiftOptionMaps(wpShifts),
	}
}

func (h *handler) cekJadwalUpdateWorkPattern(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	var newWP int64
	if raw, exists := body["work_pattern_id"]; !exists || raw == nil {
		v.add("work_pattern_id", "The work pattern id field is required.")
	} else if n, okID := asInt(raw); !okID {
		v.add("work_pattern_id", "The work pattern id field must be an integer.")
	} else if h.countRows("SELECT COUNT(*) FROM sch_work_patterns WHERE id = ?", n) == 0 {
		v.add("work_pattern_id", "The selected work pattern id is invalid.")
	} else {
		newWP = n
	}
	if !v.ok() {
		v.send(w)
		return
	}

	if _, found := h.loadRoster(id); !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	var first shift
	var shiftID any
	var shiftCode, extCode any
	err = h.deps.DB.Table("sch_shifts").
		Select("id, code, external_code").
		Where("work_pattern_id = ? AND is_active = 1 AND deleted_at IS NULL", newWP).
		Order("id").
		Take(&first).Error
	if err == nil && first.ID != 0 {
		shiftID = first.ID
		shiftCode = first.Code
		extCode = nilStr(first.ExternalCode)
	}

	user := auth.UserFrom(r.Context())
	_ = h.deps.DB.Exec(`UPDATE sch_employee_shift_rosters
		SET work_pattern_id = ?, shift_id = ?, shift_code = ?, external_code = ?, updated_by = ?, updated_at = ?
		WHERE id = ?`, newWP, shiftID, shiftCode, extCode, user.ID, dbNow(), id).Error

	updated, _ := h.loadRoster(id)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Work Pattern berhasil diupdate",
		"data":    h.rosterResponse(updated),
	})
}

func (h *handler) cekJadwalUpdateKode(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	kode, _ := requiredString(v, body, "kode")
	if !v.ok() {
		v.send(w)
		return
	}

	roster, found := h.loadRoster(id)
	if !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	user := auth.UserFrom(r.Context())
	now := dbNow()
	if kode == "None" {
		_ = h.deps.DB.Exec("UPDATE sch_employee_shift_rosters SET external_code = NULL, updated_by = ?, updated_at = ? WHERE id = ?",
			user.ID, now, id).Error
	} else {
		var sh shift
		var shiftID, shiftCode any
		if roster.WorkPatternID != nil {
			err = h.deps.DB.Table("sch_shifts").
				Select("id, code").
				Where("work_pattern_id = ? AND external_code = ? AND is_active = 1 AND deleted_at IS NULL", *roster.WorkPatternID, kode).
				Take(&sh).Error
		} else {
			err = fmt.Errorf("no work pattern")
		}
		if err == nil && sh.ID != 0 {
			shiftID = sh.ID
			shiftCode = sh.Code
		} else {
			shiftID = nilInt(roster.ShiftID)
			// PHP reads `$roster->shift_code`, whose accessor prefers the
			// currently linked shift's code over the stored column.
			shiftCode = nil
			if roster.ShiftID != nil {
				byID := h.shiftsByID([]int64{*roster.ShiftID})
				if cur := byID[*roster.ShiftID]; cur != nil {
					shiftCode = cur.Code
				}
			}
			if shiftCode == nil && roster.ShiftCode != nil {
				shiftCode = *roster.ShiftCode
			}
		}
		_ = h.deps.DB.Exec(`UPDATE sch_employee_shift_rosters
			SET external_code = ?, shift_code = ?, shift_id = ?, updated_by = ?, updated_at = ?
			WHERE id = ?`, kode, shiftCode, shiftID, user.ID, now, id).Error
	}

	updated, _ := h.loadRoster(id)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Kode berhasil diupdate",
		"data":    h.rosterResponse(updated),
	})
}

func joinStrings(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}
