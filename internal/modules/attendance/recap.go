package attendance

import (
	"database/sql"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

type recapRow struct {
	ID        string
	Employee  map[string]any
	HariKerja float64
	HKBase    int
	HKMode    string
	DeductDay int
	DeductAbs int
	DeductIzn int
	Cuti      float64
	Izin      float64
	Sakit     float64
	Absen     int
	Late      int
	LM        int
	LMCount   int
	Lembur    int
	LemburCnt int
}

func (r recapRow) toJSON(started bool) map[string]any {
	return map[string]any{
		"id":             r.ID,
		"employee":       r.Employee,
		"hari_kerja":     math.Round(r.HariKerja*100) / 100,
		"hk_base":        r.HKBase,
		"hk_mode":        r.HKMode,
		"deduct_day":     r.DeductDay,
		"deduct_absen":   r.DeductAbs,
		"deduct_izin":    r.DeductIzn,
		"cuti":           math.Round(r.Cuti*100) / 100,
		"izin":           math.Round(r.Izin*100) / 100,
		"sakit":          math.Round(r.Sakit*100) / 100,
		"absen":          r.Absen,
		"late_minutes":   r.Late,
		"lm":             r.LM,
		"lm_count":       r.LMCount,
		"lembur":         r.Lembur,
		"lembur_count":   r.LemburCnt,
		"status":         "on_the_fly",
		"period_started": started,
	}
}

const (
	recapJoinTailDays   = 7
	recapResignHeadDays = 7
	recapFallbackFixed  = 25
)

func (h *handler) fixedWorkingDay() int {
	return payrollread.FixedWorkingDay(h.deps.DB)
}

type recapEmployee struct {
	ID           int64          `gorm:"column:id"`
	Name         string         `gorm:"column:name"`
	EmployeeCode string         `gorm:"column:employee_code"`
	NIP          sql.NullString `gorm:"column:nip"`
	NoUrut       sql.NullInt64  `gorm:"column:no_urut"`
}

func (h *handler) recapRows(periodID int64, periodStart, periodEnd string, workBaseID int64, search string, departmentID int64, groupCodes []string) []recapRow {
	holidays := h.holidaySet(periodStart, periodEnd)

	var employees []recapEmployee
	h.deps.DB.Raw(`SELECT e.id, e.name, e.employee_code, e.nip, e.no_urut
		FROM employees e
		JOIN employee_period_members m ON m.employee_id = e.id
		WHERE m.pay_period_id = ? AND m.work_base_id = ? AND e.deleted_at IS NULL
		ORDER BY COALESCE(e.no_urut, 0), e.nip`, periodID, workBaseID).Scan(&employees)

	if len(groupCodes) > 0 {
		ids := make([]int64, 0, len(employees))
		for _, e := range employees {
			ids = append(ids, e.ID)
		}
		keep := map[int64]bool{}
		for _, id := range filterEmployeeIDsByGroupCodes(ids,
			h.periodGroupCodesByEmployee(periodID, workBaseID), groupCodes) {
			keep[id] = true
		}
		filtered := employees[:0]
		for _, e := range employees {
			if keep[e.ID] {
				filtered = append(filtered, e)
			}
		}
		employees = filtered
		if len(employees) == 0 {
			return []recapRow{}
		}
	}

	if needle := strings.ToLower(strings.TrimSpace(search)); needle != "" {
		filtered := employees[:0]
		for _, e := range employees {
			if strings.Contains(strings.ToLower(e.Name), needle) ||
				strings.Contains(strings.ToLower(e.EmployeeCode), needle) {
				filtered = append(filtered, e)
			}
		}
		employees = filtered
	}
	if len(employees) == 0 {
		return []recapRow{}
	}

	empIDs := []int64{}
	for _, e := range employees {
		empIDs = append(empIDs, e.ID)
	}

	// Contracts + work histories with department.
	contractStart := map[int64]string{}
	var contracts []struct {
		EmployeeID int64          `gorm:"column:employee_id"`
		StartDate  sql.NullString `gorm:"column:start_date"`
	}
	h.deps.DB.Raw(`SELECT employee_id, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date
		FROM employee_contracts WHERE employee_id IN ? AND deleted_at IS NULL`, empIDs).Scan(&contracts)
	for _, c := range contracts {
		if !c.StartDate.Valid {
			continue
		}
		if cur, ok := contractStart[c.EmployeeID]; !ok || c.StartDate.String < cur {
			contractStart[c.EmployeeID] = c.StartDate.String
		}
	}

	type history struct {
		EmployeeID     int64          `gorm:"column:employee_id"`
		DepartmentID   sql.NullInt64  `gorm:"column:department_id"`
		DepartmentName sql.NullString `gorm:"column:department_name"`
		StartDate      sql.NullString `gorm:"column:start_date"`
		EndDate        sql.NullString `gorm:"column:end_date"`
		ActualEnd      sql.NullString `gorm:"column:actual_end"`
	}
	var histories []history
	h.deps.DB.Raw(`SELECT wh.employee_id, wh.department_id, d.name AS department_name,
		DATE_FORMAT(wh.start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(wh.end_date,'%Y-%m-%d') AS end_date,
		DATE_FORMAT(wh.actual_end,'%Y-%m-%d') AS actual_end
		FROM employee_work_histories wh
		LEFT JOIN departments d ON d.id = wh.department_id
		WHERE wh.employee_id IN ? AND wh.deleted_at IS NULL
		ORDER BY wh.start_date ASC, wh.id ASC`, empIDs).Scan(&histories)
	hByEmp := map[int64][]history{}
	for _, row := range histories {
		hByEmp[row.EmployeeID] = append(hByEmp[row.EmployeeID], row)
	}

	periodStartT, _ := parseDate(periodStart)
	periodEndT, _ := parseDate(periodEnd)
	periodHistory := func(empID int64) *history {
		var chosen *history
		for i := range hByEmp[empID] {
			row := hByEmp[empID][i]
			if row.StartDate.Valid {
				st, _ := parseDate(row.StartDate.String)
				if st.After(periodEndT) {
					continue
				}
			}
			if row.EndDate.Valid {
				en, _ := parseDate(row.EndDate.String)
				if en.Before(periodStartT) {
					continue
				}
			}
			chosen = &hByEmp[empID][i]
		}
		return chosen
	}

	if departmentID > 0 {
		filtered := employees[:0]
		for _, e := range employees {
			ph := periodHistory(e.ID)
			if ph != nil && ph.DepartmentID.Valid && ph.DepartmentID.Int64 == departmentID {
				filtered = append(filtered, e)
			}
		}
		employees = filtered
		if len(employees) == 0 {
			return []recapRow{}
		}
		empIDs = empIDs[:0]
		for _, e := range employees {
			empIDs = append(empIDs, e.ID)
		}
	}

	prepares := map[string]prepareRow{}
	var prepareRows []prepareRow
	h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
		WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL`,
		empIDs, periodStart, periodEnd).Scan(&prepareRows)
	for _, p := range prepareRows {
		prepares[strconv.FormatInt(p.EmployeeID, 10)+"|"+p.Date] = p
	}

	leaves := map[string]leaveDay{}
	for _, d := range h.leaveDaysInRange(empIDs, periodStart, periodEnd) {
		leaves[strconv.FormatInt(d.EmployeeID, 10)+"|"+d.Date] = d
	}

	rosters := map[string]rosterRow{}
	for _, r := range h.rostersInRange(empIDs, periodStart, periodEnd) {
		rosters[strconv.FormatInt(r.EmployeeID, 10)+"|"+r.Date] = r
	}

	unpaidCodes := h.unpaidLeaveCodes()
	fixedDays := h.fixedWorkingDay()
	todayStr := today()
	todayT, _ := parseDate(todayStr)
	pb := h.periodBounds(periodID)
	if pb == nil {
		pb = &periodBound{Start: periodStart, End: periodEnd}
	}
	splitDays := payrollread.SplitDays(h.deps.DB)

	rows := []recapRow{}
	for _, emp := range employees {
		windowStart := periodStartT
		if s, ok := contractStart[emp.ID]; ok {
			if st, ok2 := parseDate(s); ok2 && st.After(windowStart) {
				windowStart = st
			}
		} else {
			// fallback earliest work history start
			var earliest timeValue
			for _, wh := range hByEmp[emp.ID] {
				if wh.StartDate.Valid {
					if t, ok := parseDate(wh.StartDate.String); ok && (!earliest.ok || t.Before(earliest.t)) {
						earliest = timeValue{t, true}
					}
				}
			}
			if earliest.ok && earliest.t.After(windowStart) {
				windowStart = earliest.t
			}
		}

		windowEnd := periodEndT
		var actualEnd *timeValue
		if len(hByEmp[emp.ID]) > 0 {
			last := hByEmp[emp.ID][len(hByEmp[emp.ID])-1]
			if last.ActualEnd.Valid {
				if t, ok := parseDate(last.ActualEnd.String); ok {
					actualEnd = &timeValue{t, true}
				}
			}
		}
		if actualEnd != nil && actualEnd.t.Before(windowEnd) {
			windowEnd = actualEnd.t
		}
		if windowStart.After(windowEnd) {
			continue
		}
		windowStartStr := windowStart.Format(dateLayout)
		windowEndStr := windowEnd.Format(dateLayout)

		joinTail := false
		if s, ok := contractStart[emp.ID]; ok {
			if st, ok2 := parseDate(s); ok2 {
				joinTail = !st.Before(periodStartT) && !st.After(periodEndT) &&
					!st.Before(periodEndT.AddDate(0, 0, -recapJoinTailDays))
			}
		}
		resignHead := false
		if actualEnd != nil {
			resignHead = !actualEnd.t.Before(periodStartT) && !actualEnd.t.After(periodEndT) &&
				!actualEnd.t.After(periodStartT.AddDate(0, 0, recapResignHeadDays))
		}

		base := fixedDays
		if joinTail || resignHead {
			base = h.countRecapWorkingDays(windowStartStr, windowEndStr, rosters, holidays, emp.ID)
		}

		absen, unpaid := h.countRecapDeductions(windowStartStr, windowEndStr, todayT, prepares, leaves, rosters, holidays, unpaidCodes, emp.ID)

		cuti, izin, sakit := 0.0, 0.0, 0.0
		for _, day := range leaves {
			if day.EmployeeID != emp.ID {
				continue
			}
			portion := day.Portion
			if portion <= 0 || day.Date < windowStartStr || day.Date > windowEndStr {
				continue
			}
			switch day.Category {
			case "leave":
				// SKT is category leave after consolidation; keep sickness separate
				// by code so the attendance recap does not merge it into cuti.
				if strings.EqualFold(day.Code, "skt") {
					sakit += portion
				} else {
					cuti += portion
				}
			case "permit":
				izin += portion
			case "sick": // legacy rows before category consolidation
				sakit += portion
			case "special": // legacy rows before category consolidation
				cuti += portion
			}
		}

		late, lm, lmCount, lembur, lemburCount := 0, 0, 0, 0, 0
		var hkSums overtimeHadirSums
		for _, p := range prepares {
			if p.EmployeeID != emp.ID || p.Date < windowStartStr || p.Date > windowEndStr {
				continue
			}
			hkSums.add(p.HariKerja)
			late += p.LateMinutes
			lm += p.LM
			lmCount += p.LMCount
			lembur += p.Overtime
			lemburCount += p.OvertimeCount
		}

		deduct := absen + unpaid
		var hkBaseOverride *int
		if joinTail || resignHead {
			b := base
			hkBaseOverride = &b
		}
		hariKerja, hkBase, hkMode := computeRecapHariKerja(pb, todayStr, fixedDays, splitDays,
			windowStartStr, windowEndStr, hkBaseOverride, hkSums)
		var dept any
		var deptID any
		if ph := periodHistory(emp.ID); ph != nil {
			deptID = nullableInt(ph.DepartmentID)
			if ph.DepartmentName.Valid {
				dept = map[string]any{"id": nullableInt(ph.DepartmentID), "name": ph.DepartmentName.String}
			} else {
				dept = nil
			}
		}
		rows = append(rows, recapRow{
			ID: "recap-" + strconv.FormatInt(emp.ID, 10),
			Employee: map[string]any{
				"id": emp.ID, "name": emp.Name, "employee_code": emp.EmployeeCode,
				"department_id": deptID, "department": dept,
			},
			HariKerja: hariKerja, HKBase: hkBase, HKMode: hkMode, DeductDay: deduct,
			DeductAbs: absen, DeductIzn: unpaid,
			Cuti: cuti, Izin: izin, Sakit: sakit, Absen: absen,
			Late: late, LM: lm, LMCount: lmCount, Lembur: lembur, LemburCnt: lemburCount,
		})
	}
	return rows
}

// computeRecapHariKerja applies the Total Hadir rule to one employee's recap
// window: sum every att_prepares.hari_kerja while the period is still active
// (today <= end_date), otherwise base working days - sum(0.5) + sum(-1).
func computeRecapHariKerja(period *periodBound, todayStr string, fixedWorkingDay int, splitDays map[string]int,
	windowStart, windowEnd string, baseOverride *int, sums overtimeHadirSums) (hariKerja float64, base int, mode string) {
	if period == nil {
		return 0, fixedWorkingDay, "sum"
	}
	if todayStr <= period.End {
		hk := computeTotalHariKerja(period, todayStr, fixedWorkingDay, splitDays,
			windowStart, windowEnd, baseOverride, sums, 0)
		if hk < 0 {
			hk = 0
		}
		return hk, fixedWorkingDay, "sum"
	}
	start, end := clampDateRange(windowStart, windowEnd, period.Start, period.End)
	if start == "" {
		return 0, fixedWorkingDay, "base"
	}
	base = int(math.Round(hariKerjaBase(period, fixedWorkingDay, splitDays, start, end, baseOverride)))
	hk := computeTotalHariKerja(period, todayStr, fixedWorkingDay, splitDays,
		windowStart, windowEnd, baseOverride, sums, 0)
	if hk < 0 {
		hk = 0
	}
	return hk, base, "base"
}

type timeValue struct {
	t  time.Time
	ok bool
}

func (h *handler) countRecapWorkingDays(start, end string, rosters map[string]rosterRow, holidays map[string]bool, employeeID int64) int {
	days := 0
	for _, d := range datesBetween(start, end) {
		roster, ok := rosters[strconv.FormatInt(employeeID, 10)+"|"+d]
		if h.recapIsWorkingDay(d, &roster, ok, holidays) {
			days++
		}
	}
	return days
}

func (h *handler) countRecapDeductions(start, end string, todayT time.Time, prepares map[string]prepareRow,
	leaves map[string]leaveDay, rosters map[string]rosterRow, holidays map[string]bool,
	unpaidCodes map[string]bool, employeeID int64) (int, int) {
	absen, unpaid := 0, 0
	for _, d := range datesBetween(start, end) {
		roster, hasRoster := rosters[strconv.FormatInt(employeeID, 10)+"|"+d]
		isWorking := h.recapIsWorkingDay(d, &roster, hasRoster, holidays)
		leave, hasLeave := leaves[strconv.FormatInt(employeeID, 10)+"|"+d]
		p, hasPrepare := prepares[strconv.FormatInt(employeeID, 10)+"|"+d]
		dateT, _ := parseDate(d)

		if hasLeave && isWorking {
			if unpaidCodes[strings.ToLower(leave.Code)] && leave.Portion >= 1 {
				unpaid++
			}
			continue
		}
		if !isWorking {
			continue
		}
		if hasPrepare {
			status := strings.ToLower(p.Status)
			if !dateT.After(todayT) {
				if status == "absent" {
					absen++
				} else if unpaidCodes[status] {
					unpaid++
				}
			}
			continue
		}
		if hasRoster && dateT.Before(todayT) {
			absen++
		}
	}
	return absen, unpaid
}

func (h *handler) recapIsWorkingDay(date string, roster *rosterRow, hasRoster bool, holidays map[string]bool) bool {
	if hasRoster {
		if !roster.ShiftID.Valid {
			return false
		}
		ext := strings.ToUpper(strings.TrimSpace(roster.external()))
		return ext != "L" && ext != "M"
	}
	return !isSundayStr(date) && !holidays[date]
}

func (h *handler) unpaidLeaveCodes() map[string]bool {
	out := map[string]bool{}
	var codes []string
	h.deps.DB.Raw(`SELECT LOWER(code) FROM leave_types WHERE is_active = 1
		AND is_paid = 0 AND affects_monthly_worker = 1 AND deleted_at IS NULL`).Scan(&codes)
	for _, c := range codes {
		out[c] = true
	}
	return out
}

// ─── Handlers ───────────────────────────────────────────────────────

func (h *handler) validateRecapRequest(w http.ResponseWriter, r *http.Request) (periodID, workBaseID int64, ok bool) {
	q := r.URL.Query()
	periodID, _ = strconv.ParseInt(q.Get("period_id"), 10, 64)
	workBaseID, _ = strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	return h.validateRecapValues(w, periodID, workBaseID)
}

func (h *handler) validateRecapValues(w http.ResponseWriter, periodID, workBaseID int64) (int64, int64, bool) {
	errors := map[string][]string{}
	if periodID == 0 {
		errors["period_id"] = []string{"Silakan pilih periode payroll."}
	}
	if workBaseID == 0 {
		errors["work_base_id"] = []string{"Silakan pilih work base (tab buku kerja) sebelum memuat resume."}
	} else if !h.workBaseExists(workBaseID) {
		errors["work_base_id"] = []string{"Work base yang dipilih tidak ditemukan."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return 0, 0, false
	}
	return periodID, workBaseID, true
}

func (h *handler) recapList(w http.ResponseWriter, r *http.Request) {
	periodID, workBaseID, ok := h.validateRecapRequest(w, r)
	if !ok {
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	q := r.URL.Query()
	search := q.Get("search")
	var departmentID int64
	if v := q.Get("department_id"); v != "" {
		departmentID, _ = strconv.ParseInt(v, 10, 64)
	}
	rows := h.recapRows(periodID, pb.Start, pb.End, workBaseID, search, departmentID, q["group_codes[]"])

	perPage := intQuery(r, "per_page", 50)
	if perPage < 1 {
		perPage = 50
	}
	page := intQuery(r, "page", 1)
	if page < 1 {
		page = 1
	}
	total := len(rows)
	lastPage := 1
	if perPage > 0 {
		lastPage = int(math.Ceil(float64(total) / float64(perPage)))
		if lastPage < 1 {
			lastPage = 1
		}
	}
	from := (page - 1) * perPage
	to := from + perPage
	if from > total {
		from = total
	}
	if to > total {
		to = total
	}
	items := rows[from:to]
	started := pb.Start <= today()
	data := make([]map[string]any, 0, len(items))
	for _, row := range items {
		data = append(data, row.toJSON(started))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": data, "current_page": page, "last_page": lastPage,
		"total": total, "per_page": perPage, "fixed_days": h.fixedWorkingDay(),
	})
}

func (h *handler) recapSave(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		body = map[string]any{}
	}
	periodID := int64(toInt(body["period_id"]))
	workBaseID := int64(toInt(body["work_base_id"]))
	periodID, workBaseID, ok := h.validateRecapValues(w, periodID, workBaseID)
	if !ok {
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	if h.rejectPayrollLocked(w, periodID, workBaseID, nil) {
		return
	}
	rows := h.recapRows(periodID, pb.Start, pb.End, workBaseID, "", 0, nil)
	uid := currentUserID(r)
	saved := 0
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			empID := int64(toInt(row.Employee["id"]))
			var existingID int64
			if err := tx.Raw(`SELECT id FROM att_records WHERE employee_id = ? AND pay_period_id = ?
				AND segment = '' AND deleted_at IS NULL LIMIT 1`, empID, periodID).Scan(&existingID).Error; err != nil {
				return err
			}
			if existingID > 0 {
				if err := tx.Exec(`UPDATE att_records SET hari_kerja = ?, cuti = ?, izin = ?, sakit = ?,
					absen = ?, deduct_day = ?, late_minutes = ?, lm = ?, lm_count = ?,
					lembur = ?, lembur_count = ?, status = 'generated', updated_by = ?, updated_at = NOW()
					WHERE id = ?`,
					row.HariKerja, row.Cuti, row.Izin, row.Sakit, row.Absen, row.DeductDay,
					row.Late, row.LM, row.LMCount, row.Lembur, row.LemburCnt, nullableID(uid), existingID).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Exec(`INSERT INTO att_records
					(uuid, employee_id, pay_period_id, segment, hari_kerja, cuti, izin, sakit, absen,
					 deduct_day, late_minutes, lm, lm_count, lembur, lembur_count, status,
					 created_by, updated_by, created_at, updated_at)
					VALUES (?,?,?,'',?,?,?,?,?,?,?,?,?,?,?, 'generated', ?,?,NOW(),NOW())`,
					randomUUID(), empID, periodID, row.HariKerja, row.Cuti, row.Izin, row.Sakit,
					row.Absen, row.DeductDay, row.Late, row.LM, row.LMCount, row.Lembur, row.LemburCnt,
					nullableID(uid), nullableID(uid)).Error; err != nil {
					return err
				}
			}
			saved++
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": sprintf("Berhasil menyimpan resume kehadiran untuk %d karyawan.", saved),
	})
}
