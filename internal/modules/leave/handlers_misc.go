package leave

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
	"hris/internal/modules/schedule"
)

const maxCalendarRangeDays = 62

func calendarRangeDays(start, end time.Time) int {
	if end.Before(start) {
		return 0
	}
	return int(end.Sub(start).Hours()/24) + 1
}

func calendarRangeTooLong(start, end time.Time) bool {
	return calendarRangeDays(start, end) > maxCalendarRangeDays
}

// ── Kuota ────────────────────────────────────────────────────────────────

func (h *handler) accrualPreview(w http.ResponseWriter, r *http.Request) {
	body := queryBody(r)
	periodID, okPeriod := bodyInt64(body, "leave_period_id")
	if !okPeriod || !recordExists(h.db(), "leave_periods", *periodID) {
		fieldError(w, "leave_period_id", "Periode cuti wajib dipilih dan harus valid.")
		return
	}
	policyID, okPolicy := bodyInt64(body, "leave_policy_id")
	if !okPolicy || !recordExists(h.db(), "leave_policies", *policyID) {
		fieldError(w, "leave_policy_id", "Kebijakan cuti wajib dipilih dan harus valid.")
		return
	}
	workBaseID, hasWB, validWB := queryID(r, "work_base_id")
	if !validWB {
		fieldError(w, "work_base_id", "Work base tidak valid.")
		return
	}
	if hasWB && !recordExists(h.db(), "work_bases", *workBaseID) {
		fieldError(w, "work_base_id", "Work base tidak ditemukan.")
		return
	}
	if !hasWB {
		workBaseID = nil
	}

	period := h.periods().Find(*periodID)
	policy := h.findPolicy(*policyID)
	if period == nil || policy == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	typ, err := h.service().loadType(policy.LeaveTypeID)
	if err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": "Jenis cuti kebijakan tidak ditemukan."})
		return
	}
	if err := validateGeneratePolicy(typ, policy); err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": err.Error()})
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.accrual().Preview(period, policy, workBaseID)})
}

func (h *handler) generateQuota(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	periodID, okPeriod := bodyInt64(body, "leave_period_id")
	if !okPeriod || !recordExists(h.db(), "leave_periods", *periodID) {
		fieldError(w, "leave_period_id", "Periode cuti wajib dipilih dan harus valid.")
		return
	}
	policyID, okPolicy := bodyInt64(body, "leave_policy_id")
	if !okPolicy || !recordExists(h.db(), "leave_policies", *policyID) {
		fieldError(w, "leave_policy_id", "Kebijakan cuti wajib dipilih dan harus valid.")
		return
	}
	var wb *int64
	if v, present := bodyInt64(body, "work_base_id"); present {
		if !recordExists(h.db(), "work_bases", *v) {
			fieldError(w, "work_base_id", "Work base tidak ditemukan.")
			return
		}
		wb = v
	}

	period := h.periods().Find(*periodID)
	if period == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if period.isClosed() {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": fmt.Sprintf("Periode \"%s\" sudah ditutup.", period.Name)})
		return
	}
	policy := h.findPolicy(*policyID)
	if policy == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	typ, err := h.service().loadType(policy.LeaveTypeID)
	if err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": "Jenis cuti kebijakan tidak ditemukan."})
		return
	}
	if err := validateGeneratePolicy(typ, policy); err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": err.Error()})
		return
	}

	result, err := h.accrual().Seed(period, policy, wb, h.userID(r))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyemai kuota: "+err.Error())
		return
	}
	// A scoped generate can leave employees in other work bases due. Refresh
	// the notification list immediately instead of waiting for the daily scan.
	h.notifyAnniversaries()
	seeded := result["seeded"].(int)
	days := result["days"].(float64)
	skipped := result["skipped"].(int)
	message := "Tidak ada kuota baru: seluruh karyawan dalam cakupan sudah punya jatah, atau tidak ada yang memenuhi syarat kebijakan."
	if seeded > 0 {
		message = fmt.Sprintf("Kuota disemai untuk %d karyawan (%s hari), %d dilewati karena sudah punya jatah.",
			seeded, formatNumber(days), skipped)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":         message,
		"generated_count": seeded,
		"skipped_count":   skipped,
		"days":            days,
		"scope":           result["scope"],
	})
}

// ── Tutup / kalibrasi / normalisasi ──────────────────────────────────────

func (h *handler) recapPeriod(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	periodID, okPeriod := bodyInt64(body, "leave_period_id")
	if !okPeriod || !recordExists(h.db(), "leave_periods", *periodID) {
		fieldError(w, "leave_period_id", "Periode cuti wajib dipilih dan harus valid.")
		return
	}
	period := h.periods().Find(*periodID)
	if period == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if period.isClosed() {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": fmt.Sprintf("Periode \"%s\" sudah ditutup.", period.Name)})
		return
	}
	stats, err := h.periods().Close(period, h.userID(r))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menutup periode: "+err.Error())
		return
	}
	message := fmt.Sprintf("Periode '%s' ditutup. %d baris saldo diproses: %d dibawa ke periode berikutnya, %d dihanguskan.",
		period.Name, stats["employees"], stats["carried"], stats["expired"])
	if stats["next_period"] == nil && period.IsCarryForward {
		message += " Tidak ada periode berikutnya, jadi seluruh sisa dihanguskan."
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": message, "data": stats})
}

func (h *handler) calibrate(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	var periodID *int64
	if v, present := bodyInt64(body, "leave_period_id"); present {
		if !recordExists(h.db(), "leave_periods", *v) {
			fieldError(w, "leave_period_id", "Periode cuti tidak ditemukan.")
			return
		}
		periodID = v
	}
	result, err := h.service().CalibrateBalances(periodID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal kalibrasi cuti: "+err.Error())
		return
	}
	message := fmt.Sprintf("Kalibrasi selesai: %d karyawan, %d pengajuan ditulis ulang pada periode '%s'.",
		result["updated_employees"], result["updated_requests"], result["leave_period_name"])
	httpx.JSON(w, http.StatusOK, httpx.H{"message": message, "data": result})
}

func (h *handler) carryForwardRun(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	periodID, okPeriod := bodyInt64(body, "leave_period_id")
	if !okPeriod || !recordExists(h.db(), "leave_periods", *periodID) {
		fieldError(w, "leave_period_id", "Periode cuti wajib dipilih dan harus valid.")
		return
	}
	period := h.periods().Find(*periodID)
	if period == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if !period.isClosed() {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Carry forward manual hanya untuk periode yang sudah ditutup. Tutup periode lewat Rekap Cuti lebih dulu.",
		})
		return
	}
	result, err := h.periods().CarryForward(period, h.userID(r))
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": fmt.Sprintf("Carry forward %s: %d karyawan×jenis dibawa ke %s, %d dilewati, %d saldo minus ditransfer.",
			period.Name, result["carried"], result["next_period"], result["skipped"], result["negative"]),
		"data": result,
	})
}

func (h *handler) carryForwardExpire(w http.ResponseWriter, r *http.Request) {
	result, err := h.periods().ExpireStaleCarryForward(h.userID(r))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghanguskan bawaan kedaluwarsa: "+err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": fmt.Sprintf("%d entri bawaan kedaluwarsa dihanguskan (%s hari).", result["expired"], formatNumber(result["days"].(float64))),
		"data":    result,
	})
}

// ── Kalender ─────────────────────────────────────────────────────────────

func (h *handler) calendar(w http.ResponseWriter, r *http.Request) {
	startRaw := httpx.Query(r, "start")
	startTime, okStart := parseDate(startRaw)
	if !okStart {
		fieldError(w, "start", "Tanggal mulai wajib diisi dengan tanggal yang valid.")
		return
	}
	endRaw := httpx.Query(r, "end")
	endTime, okEnd := parseDate(endRaw)
	if !okEnd {
		fieldError(w, "end", "Tanggal selesai wajib diisi dengan tanggal yang valid.")
		return
	}
	if endTime.Before(startTime) {
		fieldError(w, "end", "Tanggal selesai harus setelah atau sama dengan tanggal mulai.")
		return
	}
	if calendarRangeTooLong(startTime, endTime) {
		fieldError(w, "end", "Rentang kalender maksimal 62 hari. Persempit tanggal lalu coba lagi.")
		return
	}
	start := startTime.Format("2006-01-02")
	end := endTime.Format("2006-01-02")

	mode := httpx.Query(r, "mode")
	if mode == "" {
		mode = "team"
	}
	if mode != "team" && mode != "company" {
		fieldError(w, "mode", "Mode kalender tidak valid.")
		return
	}

	workBaseID, hasWB, validWB := queryID(r, "work_base_id")
	if !validWB {
		fieldError(w, "work_base_id", "Work base tidak valid.")
		return
	}
	if hasWB && !recordExists(h.db(), "work_bases", *workBaseID) {
		fieldError(w, "work_base_id", "Work base tidak ditemukan.")
		return
	}
	if mode == "team" && !hasWB {
		fieldError(w, "work_base_id", "Mode kalender tim wajib memilih work base.")
		return
	}
	leavePeriodID, hasPeriod, valid := queryID(r, "leave_period_id")
	if !valid {
		fieldError(w, "leave_period_id", "Periode cuti tidak valid.")
		return
	}
	var leavePeriod *LeavePeriod
	if hasPeriod {
		if !recordExists(h.db(), "leave_periods", *leavePeriodID) {
			fieldError(w, "leave_period_id", "Periode cuti tidak ditemukan.")
			return
		}
		leavePeriod = h.periods().Find(*leavePeriodID)
	}

	conds := []string{"lr.status IN ('pending','approved')", "lr.deleted_at IS NULL",
		"EXISTS (SELECT 1 FROM leave_request_days d WHERE d.leave_request_id = lr.id AND d.date BETWEEN ? AND ?)"}
	args := []any{start, end}
	if mode == "team" && hasWB {
		wbStart, wbEnd := start, end
		if leavePeriod != nil {
			wbStart = leavePeriod.StartDate.Str()
			wbEnd = leavePeriod.EndDate.Str()
		}
		conds = append(conds, `EXISTS (SELECT 1 FROM employee_work_histories wh WHERE wh.employee_id = lr.employee_id
			AND wh.deleted_at IS NULL AND wh.work_base_id = ? AND wh.start_date <= ? AND (wh.end_date IS NULL OR wh.end_date >= ?))`)
		args = append(args, *workBaseID, wbEnd, wbStart)
	}

	var reqRows []struct {
		ID          int64  `gorm:"column:id"`
		EmployeeID  int64  `gorm:"column:employee_id"`
		LeaveTypeID int64  `gorm:"column:leave_type_id"`
		Status      string `gorm:"column:status"`
	}
	h.db().Raw("SELECT lr.id, lr.employee_id, lr.leave_type_id, lr.status FROM leave_requests lr WHERE "+
		strings.Join(conds, " AND "), args...).Scan(&reqRows)
	if reqRows == nil {
		reqRows = []struct {
			ID          int64  `gorm:"column:id"`
			EmployeeID  int64  `gorm:"column:employee_id"`
			LeaveTypeID int64  `gorm:"column:leave_type_id"`
			Status      string `gorm:"column:status"`
		}{}
	}

	reqByID := map[int64]struct {
		ID          int64  `gorm:"column:id"`
		EmployeeID  int64  `gorm:"column:employee_id"`
		LeaveTypeID int64  `gorm:"column:leave_type_id"`
		Status      string `gorm:"column:status"`
	}{}
	reqIDs := make([]int64, 0, len(reqRows))
	empIDs := make([]int64, 0, len(reqRows))
	typeIDs := make([]int64, 0, len(reqRows))
	for _, row := range reqRows {
		reqByID[row.ID] = row
		reqIDs = append(reqIDs, row.ID)
		empIDs = append(empIDs, row.EmployeeID)
		typeIDs = append(typeIDs, row.LeaveTypeID)
	}

	empNames := map[int64][]any{}
	var empRows []struct {
		ID   int64   `gorm:"column:id"`
		Name string  `gorm:"column:name"`
		Nip  *string `gorm:"column:nip"`
	}
	if len(empIDs) > 0 {
		h.db().Table("employees").Select("id, name, nip").Where("id IN ?", empIDs).Scan(&empRows)
	}
	for _, e := range empRows {
		empNames[e.ID] = []any{e.Name, e.Nip}
	}
	typeInfo := map[int64][]any{}
	var typeRows []struct {
		ID       int64   `gorm:"column:id"`
		Name     string  `gorm:"column:name"`
		Code     string  `gorm:"column:code"`
		Category string  `gorm:"column:category"`
		ColorHex *string `gorm:"column:color_hex"`
	}
	if len(typeIDs) > 0 {
		h.db().Table("leave_types").Select("id, name, code, category, color_hex").Where("id IN ?", typeIDs).Scan(&typeRows)
	}
	for _, t := range typeRows {
		typeInfo[t.ID] = []any{t.Name, t.Code, t.Category, t.ColorHex}
	}

	byDate := map[string][]map[string]any{}
	if len(reqIDs) > 0 {
		var dayRows []struct {
			LeaveRequestID int64   `gorm:"column:leave_request_id"`
			Date           Date    `gorm:"column:date"`
			IsWorkingDay   bool    `gorm:"column:is_working_day"`
			Portion        float64 `gorm:"column:portion"`
		}
		h.db().Table("leave_request_days").
			Select("leave_request_id, date, is_working_day, portion").
			Where("leave_request_id IN ? AND date BETWEEN ? AND ?", reqIDs, start, end).
			Order("date").Scan(&dayRows)
		for _, d := range dayRows {
			req, ok := reqByID[d.LeaveRequestID]
			if !ok {
				continue
			}
			emp := empNames[req.EmployeeID]
			typ := typeInfo[req.LeaveTypeID]
			var empName, nip, typeName, typeCode, category, color any
			if len(emp) == 2 {
				empName, nip = emp[0], emp[1]
			}
			if len(typ) == 4 {
				typeName, typeCode, category, color = typ[0], typ[1], typ[2], typ[3]
			}
			date := d.Date.Str()
			byDate[date] = append(byDate[date], map[string]any{
				"leave_request_id": req.ID,
				"employee_id":      req.EmployeeID,
				"employee_name":    empName,
				"nip":              nip,
				"leave_type_code":  typeCode,
				"leave_type_name":  typeName,
				"category":         category,
				"color":            color,
				"status":           req.Status,
				"is_working_day":   d.IsWorkingDay,
				"portion":          round2(d.Portion),
				"half_day":         d.Portion > 0 && d.Portion < 1,
			})
		}
	}

	holidays := map[string]map[string]any{}
	var holRows []struct {
		Date              Date    `gorm:"column:date"`
		Name              *string `gorm:"column:name"`
		IsNationalHoliday bool    `gorm:"column:is_national_holiday"`
		IsCompanyHoliday  bool    `gorm:"column:is_company_holiday"`
	}
	// Use the same canonical calendar as schedule.Service.HolidaysInRange so
	// the leave calendar cannot disagree with the attendance resolver.
	h.db().Raw(`SELECT DATE_FORMAT(h.date,'%Y-%m-%d') AS date, h.name,
			h.is_national_holiday, h.is_company_holiday
		FROM sch_holidays h
		JOIN sch_working_calendars c ON c.id = h.working_calendar_id AND c.deleted_at IS NULL
		WHERE h.deleted_at IS NULL AND h.date BETWEEN ? AND ?
		  AND c.id = (
			SELECT c2.id FROM sch_working_calendars c2
			WHERE c2.year = YEAR(h.date) AND c2.deleted_at IS NULL
			ORDER BY c2.is_active DESC, c2.id DESC LIMIT 1
		  )`, start, end).Scan(&holRows)
	for _, hrow := range holRows {
		htype := "perusahaan"
		if hrow.IsNationalHoliday {
			htype = "nasional"
		}
		holidays[hrow.Date.Str()] = map[string]any{
			"name": hrow.Name,
			"type": htype,
		}
	}

	threshold := h.settings().Int("calendar_density_warning")
	if threshold < 1 {
		threshold = 1
	}

	weekends := map[int][]int{}
	weekendFor := func(d time.Time) []int {
		if v, ok := weekends[d.Year()]; ok {
			return v
		}
		v := schedule.NewService(h.db()).WeekendDays(d.Year())
		weekends[d.Year()] = v
		return v
	}

	days := []map[string]any{}
	for d := startTime; !d.After(endTime); d = d.AddDate(0, 0, 1) {
		date := d.Format("2006-01-02")
		people := byDate[date]
		if people == nil {
			people = []map[string]any{}
		}
		var holiday any
		var holidayName any
		var holidayType any
		if hol, ok := holidays[date]; ok {
			holiday = true
			holidayName = hol["name"]
			holidayType = hol["type"]
		} else {
			holiday = false
		}
		dow := int(d.Weekday())
		days = append(days, map[string]any{
			"date":         date,
			"day_of_week":  dow,
			"is_weekend":   containsInt(weekendFor(d), dow),
			"is_holiday":   holiday,
			"holiday_name": holidayName,
			"holiday_type": holidayType,
			"total":        len(people),
			"is_dense":     len(people) >= threshold,
			"people":       people,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{
		"start":             start,
		"end":               end,
		"mode":              mode,
		"density_threshold": threshold,
		"days":              days,
	}})
}

// ── helpers ──────────────────────────────────────────────────────────────

func (h *handler) findPolicy(id int64) *LeavePolicy {
	var policy LeavePolicy
	if err := h.db().Table("leave_policies").Where("id = ? AND deleted_at IS NULL", id).Take(&policy).Error; err != nil {
		return nil
	}
	return &policy
}

func queryBody(r *http.Request) map[string]any {
	out := map[string]any{}
	for key, values := range r.URL.Query() {
		if len(values) > 0 {
			out[key] = values[0]
		}
	}
	return out
}

func formatNumber(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
