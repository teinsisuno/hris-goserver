package schedule

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

// bindWorkBase validates work_base_id from the query string.
func (h *handler) bindWorkBase(w http.ResponseWriter, r *http.Request) (*int64, bool) {
	raw := httpx.Query(r, "work_base_id")
	if raw == "" {
		return nil, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The selected work base id is invalid."}})
		return nil, false
	}
	var n int64
	h.deps.DB.Table("work_bases").Where("id = ?", id).Count(&n)
	if n == 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The selected work base id is invalid."}})
		return nil, false
	}
	return &id, true
}

func workBaseFromBody(h *handler, w http.ResponseWriter, m map[string]any) (*int64, bool) {
	if !present(m, "work_base_id") {
		return nil, true
	}
	id, ok := asInt(m["work_base_id"])
	if !ok || id <= 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The selected work base id is invalid."}})
		return nil, false
	}
	var n int64
	h.deps.DB.Table("work_bases").Where("id = ?", id).Count(&n)
	if n == 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The selected work base id is invalid."}})
		return nil, false
	}
	return &id, true
}

type patternLite struct {
	ID           int64   `gorm:"column:id"`
	Code         string  `gorm:"column:code"`
	Name         string  `gorm:"column:name"`
	EmployeeType *string `gorm:"column:employee_type"`
	SatType      string  `gorm:"column:sat_type"`
}

func (h *handler) loadPattern(id int64) (*patternLite, bool) {
	var rows []patternLite
	h.deps.DB.Table("sch_work_patterns").
		Select("id, code, name, employee_type, sat_type").
		Where("id = ? AND deleted_at IS NULL", id).Limit(1).Scan(&rows)
	if len(rows) == 0 {
		return nil, false
	}
	return &rows[0], true
}

type cycleDetail struct {
	ID        int64  `gorm:"column:id"`
	ShiftID   *int64 `gorm:"column:shift_id"`
	DayNumber int64  `gorm:"column:day_number"`
	DayType   string `gorm:"column:day_type"`
}

type shiftLite struct {
	ID           int64   `gorm:"column:id"`
	Code         string  `gorm:"column:code"`
	Name         string  `gorm:"column:name"`
	ExternalCode *string `gorm:"column:external_code"`
	IsDayoff     bool    `gorm:"column:is_dayoff"`
	PatternID    *int64  `gorm:"column:work_pattern_id"`
}

func (h *handler) insertRoster(w http.ResponseWriter, data map[string]any) bool {
	data["uuid"] = uuidV4()
	data["created_at"] = gorm.Expr("NOW()")
	data["updated_at"] = gorm.Expr("NOW()")
	if err := h.deps.DB.Table("sch_employee_shift_rosters").Create(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan roster.")
		return false
	}
	return true
}

func (h *handler) updateRoster(w http.ResponseWriter, id int64, data map[string]any) bool {
	data["updated_at"] = gorm.Expr("NOW()")
	if err := h.deps.DB.Table("sch_employee_shift_rosters").Where("id = ?", id).Updates(data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui roster.")
		return false
	}
	return true
}

func (h *handler) rosterPicks(employeeIDs []int64, start, end string) map[int64]map[string]*rosterRow {
	rows := h.loadRosterRows(start, end, employeeIDs)
	perEmp := map[int64][]rosterRow{}
	for _, row := range rows {
		perEmp[row.EmployeeID] = append(perEmp[row.EmployeeID], row)
	}
	out := map[int64]map[string]*rosterRow{}
	for empID, list := range perEmp {
		out[empID] = groupRosterPicks(list)
	}
	return out
}

// latestPatternForEmployee returns the employee's most recent roster pattern,
// used as a fallback when an override/leave row does not carry one.
func (h *handler) latestPatternForEmployee(empID int64) (*int64, *string) {
	var row struct {
		WorkPatternID *int64  `gorm:"column:work_pattern_id"`
		EmployeeType  *string `gorm:"column:employee_type"`
	}
	err := h.deps.DB.Raw(`SELECT r.work_pattern_id, p.employee_type
		FROM sch_employee_shift_rosters r
		LEFT JOIN sch_work_patterns p ON p.id = r.work_pattern_id AND p.deleted_at IS NULL
		WHERE r.deleted_at IS NULL AND r.employee_id = ? AND r.work_pattern_id IS NOT NULL
		ORDER BY r.date DESC, r.id DESC LIMIT 1`, empID).Scan(&row).Error
	if err != nil || row.WorkPatternID == nil {
		return nil, nil
	}
	return row.WorkPatternID, row.EmployeeType
}

// ---------- generate ----------

func (h *handler) generateRoster(w http.ResponseWriter, r *http.Request) {
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"year": {"Payload tidak valid."}})
		return
	}
	verr := vErrors{}
	year, yok := asInt(m["year"])
	if !present(m, "year") || !yok {
		verr.add("year", "The year field is required.")
	}
	month, mok := asInt(m["month"])
	if !present(m, "month") || !mok || month < 1 || month > 12 {
		verr.add("month", "The month field must be between 1 and 12.")
	}
	patternID, pok := asInt(m["work_pattern_id"])
	if !present(m, "work_pattern_id") || !pok || !h.recordExists("sch_work_patterns", patternID) {
		verr.add("work_pattern_id", "The selected work pattern id is invalid.")
	}
	groupName, gok := asString(m["detail_group_name"])
	if !present(m, "detail_group_name") || !gok || strings.TrimSpace(groupName) == "" {
		verr.add("detail_group_name", "The detail group name field is required.")
	}
	var employeeIDs []int64
	rawIDs, aok := m["employee_ids"].([]any)
	if !present(m, "employee_ids") || !aok || len(rawIDs) == 0 {
		verr.add("employee_ids", "The employee ids field is required.")
	} else {
		for i, v := range rawIDs {
			id, ok := asInt(v)
			if !ok || !h.recordExists("employees", id) {
				verr.add("employee_ids."+strconv.Itoa(i), "The selected employee id is invalid.")
				continue
			}
			employeeIDs = append(employeeIDs, id)
		}
	}
	if verr.respond(w) {
		return
	}
	workBaseID, ok := workBaseFromBody(h, w, m)
	if !ok {
		return
	}

	p, ok := h.periodFor(w, year, month)
	if !ok {
		return
	}
	if !h.ensureInPeriodMembership(w, p, workBaseID, employeeIDs) {
		return
	}

	pattern, found := h.loadPattern(patternID)
	if !found {
		notFound(w)
		return
	}
	if pattern.EmployeeType == nil || strings.TrimSpace(*pattern.EmployeeType) == "" {
		httpx.Err(w, http.StatusUnprocessableEntity, "Pola kerja tidak punya tipe karyawan; roster tidak boleh dibuat tanpa work_pattern_type.")
		return
	}

	var cycle []cycleDetail
	h.deps.DB.Table("sch_work_pattern_details").
		Select("id, shift_id, day_number, day_type").
		Where("work_pattern_id = ? AND name = ?", patternID, groupName).
		Order("day_number").Scan(&cycle)
	if len(cycle) == 0 {
		httpx.JSON(w, http.StatusNotFound, httpx.H{"success": false,
			"message": "Grup siklus tidak ditemukan pada pola kerja ini."})
		return
	}

	shiftIDs := []int64{}
	for _, d := range cycle {
		if d.ShiftID != nil {
			shiftIDs = append(shiftIDs, *d.ShiftID)
		}
	}
	shifts := map[int64]shiftLite{}
	if len(shiftIDs) > 0 {
		var rows []shiftLite
		h.deps.DB.Table("sch_shifts").Select("id, code, name, external_code, is_dayoff, work_pattern_id").
			Where("id IN ? AND deleted_at IS NULL", shiftIDs).Scan(&rows)
		for _, s := range rows {
			shifts[s.ID] = s
		}
	}
	// Rule: never create a work-day roster row without a resolvable shift.
	for _, d := range cycle {
		if d.DayType == "day_off" || d.DayType == "is_sun" {
			continue
		}
		if d.ShiftID == nil {
			httpx.Err(w, http.StatusUnprocessableEntity,
				"Grup siklus memuat hari kerja tanpa shift. Lengkapi siklusnya lebih dulu.")
			return
		}
		if _, ok := shifts[*d.ShiftID]; !ok {
			httpx.Err(w, http.StatusUnprocessableEntity,
				"Shift pada grup siklus tidak ditemukan; roster tidak boleh dibuat tanpa shift.")
			return
		}
	}

	overrideHoliday := *pattern.EmployeeType != "SHIFT" && pattern.Code != "SC"
	holidays := map[string]bool{}
	var holDates []string
	h.deps.DB.Table("sch_holidays").
		Where("deleted_at IS NULL AND date BETWEEN ? AND ?", p.Start, p.End).
		Pluck("DATE_FORMAT(date,'%Y-%m-%d')", &holDates)
	for _, d := range holDates {
		holidays[d] = true
	}

	picks := h.rosterPicks(employeeIDs, p.Start, p.End)
	startDate, _ := time.Parse("2006-01-02", p.Start)
	endDate, _ := time.Parse("2006-01-02", p.End)
	dates := dateStrings(startDate, endDate)
	actor := nullableActor(r)

	savedCount := 0
	skippedLeave := 0
	for _, empID := range employeeIDs {
		empPicks := picks[empID]
		index := 0
		for _, date := range dates {
			var row *rosterRow
			if empPicks != nil {
				row = empPicks[date]
			}
			if row != nil && row.IsLeave {
				skippedLeave++
				index++
				continue
			}
			detail := cycle[index%len(cycle)]
			isCycleOff := detail.DayType == "day_off" || detail.DayType == "is_sun"
			var shift *shiftLite
			if !isCycleOff && detail.ShiftID != nil {
				if s, ok := shifts[*detail.ShiftID]; ok {
					sc := s
					shift = &sc
				}
			}
			isHoliday := isCycleOff || (overrideHoliday && holidays[date])
			var shiftID any
			var shiftCode any
			var external any
			if shift != nil {
				shiftID = shift.ID
				shiftCode = shift.Code
				if shift.ExternalCode != nil && *shift.ExternalCode != "" {
					external = *shift.ExternalCode
				} else {
					external = shift.Code
				}
			}
			if isHoliday {
				external = "L"
			}
			status := "scheduled"
			if isHoliday {
				status = "holiday"
			}
			d, _ := time.Parse("2006-01-02", date)
			data := map[string]any{
				"shift_id":          shiftID,
				"work_pattern_id":   pattern.ID,
				"shift_code":        shiftCode,
				"external_code":     external,
				"work_pattern_type": *pattern.EmployeeType,
				"is_holiday":        isHoliday,
				"is_sat":            d.Weekday() == time.Saturday,
				"is_sun":            d.Weekday() == time.Sunday,
				"is_half_day":       detail.DayType == "half_day",
				"status":            status,
				"source":            "generate",
			}
			if row != nil {
				data["updated_by"] = actor
				if !h.updateRoster(w, row.ID, data) {
					return
				}
			} else {
				data["employee_id"] = empID
				data["date"] = date
				data["created_by"] = actor
				if !h.insertRoster(w, data) {
					return
				}
			}
			savedCount++
			index++
		}
	}

	message := "Berhasil men-generate roster untuk " + strconv.Itoa(len(employeeIDs)) +
		" karyawan (" + strconv.Itoa(savedCount) + " jadwal diperbarui"
	if skippedLeave > 0 {
		message += ", " + strconv.Itoa(skippedLeave) + " hari cuti dipertahankan"
	}
	message += ")."
	successNoData(w, message)
}

// ---------- override ----------

func (h *handler) overrideRoster(w http.ResponseWriter, r *http.Request) {
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"employee_id": {"Payload tidak valid."}})
		return
	}
	verr := vErrors{}
	empID, eok := asInt(m["employee_id"])
	if !present(m, "employee_id") || !eok || !h.recordExists("employees", empID) {
		verr.add("employee_id", "The selected employee id is invalid.")
	}
	rawDate, dok := asString(m["date"])
	date := ""
	if !present(m, "date") || !dok {
		verr.add("date", "The date field is required.")
	} else if d, ok := parseDate(rawDate); ok {
		date = d.Format("2006-01-02")
	} else {
		verr.add("date", "The date is not a valid date.")
	}
	var shiftID *int64
	if present(m, "shift_id") {
		if v, ok := asInt(m["shift_id"]); ok && v > 0 {
			if !h.recordExists("sch_shifts", v) {
				verr.add("shift_id", "The selected shift id is invalid.")
			} else {
				shiftID = &v
			}
		}
	}
	isOff := false
	if present(m, "is_off") {
		if b, ok := asBool(m["is_off"]); ok {
			isOff = b
		}
	}
	if verr.respond(w) {
		return
	}

	// The date must belong to a roster scope (a pay period) and the employee
	// must be a Karyawan Periode member of it.
	p, ok := h.periodForDate(date)
	if !ok {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Tanggal "+date+" di luar periode roster. Buat/periksa periodenya lebih dulu.")
		return
	}
	if !h.ensureInPeriodMembership(w, p, nil, []int64{empID}) {
		return
	}

	var shift *shiftLite
	if shiftID != nil {
		var rows []shiftLite
		h.deps.DB.Table("sch_shifts").
			Select("id, code, name, external_code, is_dayoff, work_pattern_id").
			Where("id = ? AND deleted_at IS NULL", *shiftID).Limit(1).Scan(&rows)
		if len(rows) > 0 {
			shift = &rows[0]
		}
	}

	// A scheduled (non-off) cell requires a real shift.
	if !isOff && shift == nil {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Shift wajib dipilih untuk hari kerja; roster tidak dibuat tanpa shift.")
		return
	}

	var existing []rosterRow
	h.deps.DB.Raw(`SELECT `+rosterLiteCols+`
		FROM sch_employee_shift_rosters r
		LEFT JOIN sch_shifts s ON s.id = r.shift_id AND s.deleted_at IS NULL
		WHERE r.deleted_at IS NULL AND r.employee_id = ? AND r.date = ?
		ORDER BY r.id`, empID, date).Scan(&existing)
	row := pickRoster(existing)

	var patternID *int64
	if row != nil {
		patternID = row.WorkPatternID
	}
	if patternID == nil && shift != nil {
		patternID = shift.PatternID
	}
	var patternType *string
	if patternID != nil {
		if pat, ok := h.loadPattern(*patternID); ok {
			patternType = pat.EmployeeType
		}
	}
	if patternType == nil {
		fallbackID, fallbackType := h.latestPatternForEmployee(empID)
		if patternID == nil {
			patternID = fallbackID
		}
		patternType = fallbackType
	}
	// Rule: no roster row without work_pattern_type.
	if patternType == nil || strings.TrimSpace(*patternType) == "" {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Pola kerja karyawan belum diketahui; generate roster lebih dulu sebelum mengubah jadwal.")
		return
	}

	data := map[string]any{
		"shift_id":          nil,
		"work_pattern_id":   patternID,
		"shift_code":        nil,
		"external_code":     nil,
		"work_pattern_type": *patternType,
		"is_holiday":        isOff,
		"is_sat":            false,
		"is_sun":            false,
		"is_half_day":       false,
		"status":            "scheduled",
		"source":            "manual",
		"is_leave":          false,
		"is_permit":         false,
		"leave_id":          nil,
	}
	if d, ok := parseDate(date); ok {
		data["is_sat"] = d.Weekday() == time.Saturday
		data["is_sun"] = d.Weekday() == time.Sunday
	}
	if shift != nil {
		data["shift_id"] = shift.ID
		data["shift_code"] = shift.Code
		if shift.ExternalCode != nil && *shift.ExternalCode != "" {
			data["external_code"] = *shift.ExternalCode
		} else {
			data["external_code"] = shift.Code
		}
	} else if isOff {
		data["shift_code"] = "L"
		data["external_code"] = "L"
	}
	if isOff {
		data["status"] = "holiday"
	}
	data["updated_by"] = nullableActor(r)

	if row != nil {
		if !h.updateRoster(w, row.ID, data) {
			return
		}
	} else {
		data["employee_id"] = empID
		data["date"] = date
		data["created_by"] = nullableActor(r)
		if !h.insertRoster(w, data) {
			return
		}
	}
	successNoData(w, "Jadwal berhasil diupdate")
}

// ---------- update cuti ----------

func (h *handler) updateRosterCuti(w http.ResponseWriter, r *http.Request) {
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"year": {"Payload tidak valid."}})
		return
	}
	year, yok := asInt(m["year"])
	month, mok := asInt(m["month"])
	if !present(m, "year") || !yok {
		httpx.Validation(w, map[string][]string{"year": {"The year field is required."}})
		return
	}
	if !present(m, "month") || !mok || month < 1 || month > 12 {
		httpx.Validation(w, map[string][]string{"month": {"The month field must be between 1 and 12."}})
		return
	}
	p, ok := h.periodFor(w, year, month)
	if !ok {
		return
	}
	memberIDs := h.periodEmployeeIDs(p, nil)
	if len(memberIDs) == 0 {
		successNoData(w, "Roster cuti berhasil diperbarui untuk 0 jadwal (0 diperbarui, 0 dibuat baru).")
		return
	}
	memberSet := map[int64]bool{}
	for _, id := range memberIDs {
		memberSet[id] = true
	}

	type leaveRow struct {
		ID         int64   `gorm:"column:id"`
		EmployeeID int64   `gorm:"column:employee_id"`
		Start      string  `gorm:"column:start_date"`
		End        string  `gorm:"column:end_date"`
		Code       *string `gorm:"column:code"`
		Category   *string `gorm:"column:category"`
	}
	var leaves []leaveRow
	h.deps.DB.Raw(`SELECT lr.id, lr.employee_id,
			DATE_FORMAT(lr.start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(lr.end_date,'%Y-%m-%d') AS end_date,
			lt.code, lt.category
		FROM leave_requests lr
		LEFT JOIN leave_types lt ON lt.id = lr.leave_type_id AND lt.deleted_at IS NULL
		WHERE lr.deleted_at IS NULL AND lr.status = 'approved'
		  AND (lr.start_date BETWEEN ? AND ? OR lr.end_date BETWEEN ? AND ?
		       OR (lr.start_date <= ? AND lr.end_date >= ?))
		  AND lr.employee_id IN ?`,
		p.Start, p.End, p.Start, p.End, p.Start, p.End, memberIDs).Scan(&leaves)

	picks := h.rosterPicks(memberIDs, p.Start, p.End)
	patternCache := map[int64]struct {
		ID   *int64
		Type *string
	}{}

	updatedCount := 0
	createdCount := 0
	skippedCount := 0
	actor := nullableActor(r)

	for _, lr := range leaves {
		if !memberSet[lr.EmployeeID] {
			continue
		}
		isLeave := false
		isPermit := false
		if lr.Category != nil {
			switch *lr.Category {
			case "leave", "sick", "special":
				isLeave = true
			case "permit":
				isPermit = true
			}
		}
		overlapStart, _ := time.Parse("2006-01-02", lr.Start)
		overlapEnd, _ := time.Parse("2006-01-02", lr.End)
		pStart, _ := time.Parse("2006-01-02", p.Start)
		pEnd, _ := time.Parse("2006-01-02", p.End)
		if overlapStart.Before(pStart) {
			overlapStart = pStart
		}
		if overlapEnd.After(pEnd) {
			overlapEnd = pEnd
		}
		empPicks := picks[lr.EmployeeID]
		for _, date := range dateStrings(overlapStart, overlapEnd) {
			var row *rosterRow
			if empPicks != nil {
				row = empPicks[date]
			}
			var code any
			if lr.Code != nil {
				code = *lr.Code
			}
			data := map[string]any{
				"external_code": code,
				"leave_id":      lr.ID,
				"is_leave":      isLeave,
				"is_permit":     isPermit,
				"updated_by":    actor,
			}
			if row != nil {
				if !h.updateRoster(w, row.ID, data) {
					return
				}
				updatedCount++
				continue
			}
			// Create a leave row. Rule: never without work_pattern_type/status.
			cached, seen := patternCache[lr.EmployeeID]
			if !seen {
				pid, ptype := h.latestPatternForEmployee(lr.EmployeeID)
				cached = struct {
					ID   *int64
					Type *string
				}{pid, ptype}
				patternCache[lr.EmployeeID] = cached
			}
			if cached.Type == nil {
				skippedCount++
				continue
			}
			d, _ := time.Parse("2006-01-02", date)
			data["employee_id"] = lr.EmployeeID
			data["date"] = date
			data["work_pattern_id"] = cached.ID
			data["work_pattern_type"] = *cached.Type
			data["shift_id"] = nil
			data["is_holiday"] = false
			data["is_sat"] = d.Weekday() == time.Saturday
			data["is_sun"] = d.Weekday() == time.Sunday
			data["is_half_day"] = false
			data["status"] = "scheduled"
			data["source"] = "leave"
			data["created_by"] = actor
			if !h.insertRoster(w, data) {
				return
			}
			createdCount++
		}
	}

	total := updatedCount + createdCount
	message := "Roster cuti berhasil diperbarui untuk " + strconv.Itoa(total) + " jadwal (" +
		strconv.Itoa(updatedCount) + " diperbarui, " + strconv.Itoa(createdCount) + " dibuat baru)."
	if skippedCount > 0 {
		message += " " + strconv.Itoa(skippedCount) +
			" tanggal dilewati karena pola kerja karyawan belum diketahui."
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": message,
		"updated": total,
	})
}

// ---------- assignments ----------

func (h *handler) assignWorkPatterns(w http.ResponseWriter, r *http.Request) {
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"year": {"Payload tidak valid."}})
		return
	}
	verr := vErrors{}
	year, yok := asInt(m["year"])
	if !present(m, "year") || !yok {
		verr.add("year", "The year field is required.")
	}
	month, mok := asInt(m["month"])
	if !present(m, "month") || !mok || month < 1 || month > 12 {
		verr.add("month", "The month field must be between 1 and 12.")
	}
	rawAssignments, aok := m["assignments"].([]any)
	if !present(m, "assignments") || !aok || len(rawAssignments) == 0 {
		verr.add("assignments", "The assignments field is required.")
	}
	type assignment struct {
		EmployeeID    int64
		WorkPatternID int64
	}
	assignments := []assignment{}
	seen := map[int64]int{}
	if aok {
		for i, item := range rawAssignments {
			itemMap, ok := item.(map[string]any)
			if !ok {
				verr.add("assignments."+strconv.Itoa(i), "The assignment must be an array.")
				continue
			}
			empID, eok := asInt(itemMap["employee_id"])
			patternID, pok := asInt(itemMap["work_pattern_id"])
			if !present(itemMap, "employee_id") || !eok || !h.recordExists("employees", empID) {
				verr.add("assignments."+strconv.Itoa(i)+".employee_id", "The selected employee id is invalid.")
			}
			if !present(itemMap, "work_pattern_id") || !pok || !h.recordExists("sch_work_patterns", patternID) {
				verr.add("assignments."+strconv.Itoa(i)+".work_pattern_id", "The selected work pattern id is invalid.")
			}
			if eok && pok {
				if idx, dup := seen[empID]; dup {
					assignments[idx].WorkPatternID = patternID
				} else {
					seen[empID] = len(assignments)
					assignments = append(assignments, assignment{EmployeeID: empID, WorkPatternID: patternID})
				}
			}
		}
	}
	if verr.respond(w) {
		return
	}
	workBaseID, ok := workBaseFromBody(h, w, m)
	if !ok {
		return
	}
	p, ok := h.periodFor(w, year, month)
	if !ok {
		return
	}
	empIDs := make([]int64, 0, len(assignments))
	for _, a := range assignments {
		empIDs = append(empIDs, a.EmployeeID)
	}
	if !h.ensureInPeriodMembership(w, p, workBaseID, empIDs) {
		return
	}

	patternIDs := []int64{}
	for _, a := range assignments {
		patternIDs = append(patternIDs, a.WorkPatternID)
	}
	var patterns []patternLite
	h.deps.DB.Table("sch_work_patterns").Select("id, code, name, employee_type, sat_type").
		Where("id IN ? AND deleted_at IS NULL", patternIDs).Scan(&patterns)
	patternMap := map[int64]patternLite{}
	for _, p := range patterns {
		patternMap[p.ID] = p
	}

	picks := h.rosterPicks(empIDs, p.Start, p.End)
	startDate, _ := time.Parse("2006-01-02", p.Start)
	endDate, _ := time.Parse("2006-01-02", p.End)
	dates := dateStrings(startDate, endDate)
	actor := nullableActor(r)

	rowsWritten := 0
	skippedLeave := 0
	processed := 0

	for _, a := range assignments {
		pattern, ok := patternMap[a.WorkPatternID]
		if !ok {
			continue
		}
		if pattern.EmployeeType == nil || strings.TrimSpace(*pattern.EmployeeType) == "" {
			httpx.Err(w, http.StatusUnprocessableEntity,
				"Pola kerja "+pattern.Code+" tidak punya tipe karyawan; roster tidak boleh dibuat tanpa work_pattern_type.")
			return
		}
		empPicks := picks[a.EmployeeID]
		for _, date := range dates {
			var row *rosterRow
			if empPicks != nil {
				row = empPicks[date]
			}
			if row != nil && row.IsLeave {
				skippedLeave++
				continue
			}
			d, _ := time.Parse("2006-01-02", date)
			data := map[string]any{
				"work_pattern_id":   pattern.ID,
				"work_pattern_type": *pattern.EmployeeType,
				"shift_id":          nil,
				"shift_code":        nil,
				"external_code":     nil,
				"is_holiday":        false,
				"is_half_day":       false,
				"is_sat":            d.Weekday() == time.Saturday,
				"is_sun":            d.Weekday() == time.Sunday,
				"status":            "scheduled",
				"source":            "manual",
				"updated_by":        actor,
			}
			if row != nil {
				if !h.updateRoster(w, row.ID, data) {
					return
				}
			} else {
				data["employee_id"] = a.EmployeeID
				data["date"] = date
				data["created_by"] = actor
				if !h.insertRoster(w, data) {
					return
				}
			}
			rowsWritten++
		}
		processed++
	}

	message := "Pola kerja " + strconv.Itoa(processed) + " karyawan diperbarui (" +
		strconv.Itoa(rowsWritten) + " baris roster berganti pola, sel hariannya dikosongkan"
	if skippedLeave > 0 {
		message += "; " + strconv.Itoa(skippedLeave) + " hari cuti dipertahankan"
	}
	message += ")."
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": message,
		"data": httpx.H{
			"employees":     processed,
			"rows":          rowsWritten,
			"skipped_leave": skippedLeave,
			"period":        httpx.H{"start": p.Start, "end": p.End},
		},
	})
}
