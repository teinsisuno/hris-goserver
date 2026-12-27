package attendance

import (
	"database/sql"
	stderrors "errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

// ─── Audit rule matrix (pure) ────────────────────────────────────────

func auditIsShift(pattern string) bool {
	p := strings.ToUpper(strings.TrimSpace(pattern))
	return p == "SHIFT" || p == "LONGSHIFT"
}

func auditDurationMinutes(in, out *time.Time) *int {
	if in == nil || out == nil {
		return nil
	}
	secs := int(out.Unix() - in.Unix())
	if secs <= 0 {
		secs += 24 * 60 * 60
	}
	m := secs / 60
	return &m
}

func auditEvaluate(ctx map[string]any) (string, string) {
	pattern := toString(ctx["pattern"])
	if pattern == "" {
		pattern = "FIXED"
	}
	hasIn := toBool(ctx["has_in"])
	hasOut := toBool(ctx["has_out"])
	hasAny := hasIn || hasOut
	isSunday := toBool(ctx["is_sunday"])
	isHoliday := toBool(ctx["is_holiday"])
	rosterDayOff := toBool(ctx["roster_day_off"])
	isConsecutive := toBool(ctx["is_consecutive"])
	halfDayLeave := toBool(ctx["half_day_leave"])
	leaveCode := strings.TrimSpace(toString(ctx["leave_code"]))

	if isConsecutive {
		return "hadir", "lengkap"
	}
	if leaveCode != "" && !halfDayLeave {
		return leaveCode, "lengkap"
	}
	if halfDayLeave && !hasAny {
		if leaveCode == "" {
			return "absent", "lengkap"
		}
		return leaveCode, "lengkap"
	}
	if isSunday || isHoliday {
		if auditIsShift(pattern) {
			if hasIn && hasOut {
				return "hadir", "lengkap"
			}
			if hasAny {
				return "hadir", "perhatian"
			}
			if rosterDayOff {
				return "off", "lengkap"
			}
			return "absent", "cek"
		}
		if hasIn && hasOut {
			return "lembur", "lengkap"
		}
		if hasAny {
			return "lembur", "perhatian"
		}
		return "off", "lengkap"
	}
	if rosterDayOff && !hasAny {
		return "off", "lengkap"
	}
	if !hasAny {
		return "absent", "perhatian"
	}
	if !(hasIn && hasOut) {
		return "hadir", "tidak_lengkap"
	}
	return "hadir", auditReviewForDuration(ctx)
}

func auditReviewForDuration(ctx map[string]any) string {
	dur, ok := ctx["duration_minutes"].(*int)
	if !ok || dur == nil {
		return "lengkap"
	}
	if maxWork := toInt(ctx["max_work_minutes"]); maxWork > 0 &&
		*dur > maxWork && !toBool(ctx["excluded_from_over_hour"]) {
		return "over_hour"
	}
	if auditIsShift(toString(ctx["pattern"])) {
		return "lengkap"
	}
	wm, ok := ctx["work_minutes"].(*int)
	if !ok || wm == nil || *wm <= 0 {
		return "lengkap"
	}
	tolerance := toInt(ctx["tolerance_minutes"])
	if *dur < *wm-tolerance {
		return "under_hour"
	}
	return "lengkap"
}

// auditMaxWorkMinutes converts the configured maximum total work hours to
// minutes. Zero, negative, or missing disables the Over Hour check.
func auditMaxWorkMinutes(cfg map[string]any) int {
	hours := toFloat(cfg["audit_max_work_hours"])
	if hours <= 0 {
		return 0
	}
	return int(hours*60 + 0.5)
}

func auditIsLeaveStatus(status string, ctx map[string]any) bool {
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "off" || status == "libur" || status == "cuti" || status == "izin" || status == "sakit" {
		return true
	}
	if toBool(ctx["is_leave_status"]) {
		return true
	}
	if lc := strings.ToLower(strings.TrimSpace(toString(ctx["leave_code"]))); lc != "" && lc == status {
		return true
	}
	for _, code := range toStringSlice(ctx["leave_codes"]) {
		if strings.ToLower(strings.TrimSpace(code)) == status {
			return true
		}
	}
	return false
}

func auditReviewForManualSave(ctx map[string]any) string {
	status := strings.ToLower(strings.TrimSpace(toString(ctx["status"])))
	hasIn := toBool(ctx["has_in"])
	hasOut := toBool(ctx["has_out"])
	if status == "" {
		return "cek"
	}
	if auditIsLeaveStatus(status, ctx) {
		return "lengkap"
	}
	switch status {
	case "absent":
		return "perhatian"
	case "lembur":
		if hasIn && hasOut {
			return "lengkap"
		}
		return "perhatian"
	case "hadir":
		if !(hasIn && hasOut) {
			if hasIn || hasOut {
				return "tidak_lengkap"
			}
			return "perhatian"
		}
		return auditReviewForDuration(ctx)
	}
	return "cek"
}

// ─── Audit facts ─────────────────────────────────────────────────────

type wpattern struct {
	ID           int64          `gorm:"column:id"`
	WorkDayHours sql.NullInt64  `gorm:"column:work_day_hours"`
	HalfDayHours sql.NullInt64  `gorm:"column:half_day_hours"`
	EmployeeType sql.NullString `gorm:"column:employee_type"`
	Code         sql.NullString `gorm:"column:code"`
	SatType      sql.NullString `gorm:"column:sat_type"`
}

type auditFacts struct {
	holidayDates      map[string]bool
	rosterMap         map[string]*rosterRow
	timeline          map[int64][]timelineEntry
	leaveDayMap       map[string]leaveDay
	leaveCodes        map[string]bool
	legacyLeaveCodes  map[string]bool
	consecutiveDates  map[string]bool
	excludedEmployees map[int64]bool
	tolerance         int
	maxWorkMinutes    int
	workPatterns      map[int64]wpattern
}

type timelineEntry struct {
	Date        string
	Pattern     string
	WorkPattern *wpattern
}

func (h *handler) loadAuditFacts(employeeIDs []int64, start, end string) *auditFacts {
	facts := &auditFacts{
		holidayDates:      h.holidaySet(start, end),
		rosterMap:         map[string]*rosterRow{},
		timeline:          map[int64][]timelineEntry{},
		leaveDayMap:       map[string]leaveDay{},
		leaveCodes:        h.leaveCodeSet(),
		legacyLeaveCodes:  map[string]bool{"cuti": true, "izin": true, "sakit": true},
		consecutiveDates:  map[string]bool{},
		excludedEmployees: map[int64]bool{},
		workPatterns:      map[int64]wpattern{},
	}

	rosters := h.rostersInRange(employeeIDs, start, end)
	grouped := map[string][]rosterRow{}
	wpIDs := []int64{}
	for _, r := range rosters {
		key := strconv.FormatInt(r.EmployeeID, 10) + "_" + r.Date
		grouped[key] = append(grouped[key], r)
		if r.WorkPatternID.Valid {
			wpIDs = append(wpIDs, r.WorkPatternID.Int64)
		}
	}
	for key, rows := range grouped {
		facts.rosterMap[key] = pickRoster(rows)
	}
	if len(wpIDs) > 0 {
		refs, err := h.schedule.WorkPatterns(uniqueInt64(wpIDs))
		if err == nil {
			for id, ref := range refs {
				facts.workPatterns[id] = wpatternFromRef(ref)
			}
		}
	}
	for _, roster := range facts.rosterMap {
		if roster == nil {
			continue
		}
		pattern := ""
		if roster.WorkPatternType.Valid {
			pattern = roster.WorkPatternType.String
		}
		if pattern == "" && roster.WorkPatternID.Valid {
			if wp, ok := facts.workPatterns[roster.WorkPatternID.Int64]; ok {
				pattern = wp.EmployeeType.String
			}
		}
		if pattern == "" {
			continue
		}
		var wp *wpattern
		if roster.WorkPatternID.Valid {
			if v, ok := facts.workPatterns[roster.WorkPatternID.Int64]; ok {
				wp = &v
			}
		}
		facts.timeline[roster.EmployeeID] = append(facts.timeline[roster.EmployeeID], timelineEntry{
			Date: roster.Date, Pattern: strings.ToUpper(strings.TrimSpace(pattern)), WorkPattern: wp,
		})
	}
	for id, rows := range facts.timeline {
		sort.Slice(rows, func(i, j int) bool { return rows[i].Date < rows[j].Date })
		facts.timeline[id] = rows
	}

	for _, d := range h.leaveDaysInRange(employeeIDs, start, end) {
		if d.Portion <= 0 {
			continue
		}
		facts.leaveDayMap[strconv.FormatInt(d.EmployeeID, 10)+"|"+d.Date] = d
	}

	// Consecutive (worked only) clipped to the audit range.
	var consecutive []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		StartDate  string `gorm:"column:start_date"`
		EndDate    string `gorm:"column:end_date"`
	}
	h.deps.DB.Raw(`SELECT employee_id, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date FROM att_consecutive_days
		WHERE employee_id IN ? AND type = 'worked' AND deleted_at IS NULL
		  AND start_date <= ? AND end_date >= ?`, employeeIDs, end, start).Scan(&consecutive)
	rangeStart, _ := parseDate(start)
	rangeEnd, _ := parseDate(end)
	for _, rec := range consecutive {
		from, ok1 := parseDate(rec.StartDate)
		to, ok2 := parseDate(rec.EndDate)
		if !ok1 || !ok2 {
			continue
		}
		if from.Before(rangeStart) {
			from = rangeStart
		}
		if to.After(rangeEnd) {
			to = rangeEnd
		}
		for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
			facts.consecutiveDates[strconv.FormatInt(rec.EmployeeID, 10)+"|"+d.Format(dateLayout)] = true
		}
	}

	cfg := h.pageConfig("auto-sync")
	facts.tolerance = toInt(cfg["audit_tolerance_minutes"])
	facts.maxWorkMinutes = auditMaxWorkMinutes(cfg)
	groupLabel := toString(cfg["audit_group_label"])
	if groupLabel == "" {
		groupLabel = "PERHITUNGAN"
	}
	excluded := []string{}
	for _, c := range toStringSlice(cfg["audit_excluded_group_codes"]) {
		if strings.TrimSpace(c) != "" {
			excluded = append(excluded, c)
		}
	}
	if len(excluded) > 0 && len(employeeIDs) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(excluded)), ",")
		var members []int64
		args := []any{groupLabel}
		for _, c := range excluded {
			args = append(args, c)
		}
		args = append(args, employeeIDs)
		h.deps.DB.Raw(`SELECT DISTINCT gm.employee_id FROM employee_group_members gm
			JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
			WHERE gm.deleted_at IS NULL AND g.group_label = ? AND g.code IN (`+placeholders+`)
			  AND gm.employee_id IN ?`, args...).Scan(&members)
		for _, id := range members {
			facts.excludedEmployees[id] = true
		}
	}
	return facts
}

func (h *handler) patternEntryForDate(entries []timelineEntry, date string) *timelineEntry {
	if len(entries) == 0 {
		return nil
	}
	var prev *timelineEntry
	for i := range entries {
		if entries[i].Date > date {
			break
		}
		prev = &entries[i]
	}
	if prev != nil {
		return prev
	}
	return &entries[0]
}

func (h *handler) buildAuditContext(p prepareRow, facts *auditFacts) map[string]any {
	key := strconv.FormatInt(p.EmployeeID, 10) + "|" + p.Date
	roster := facts.rosterMap[strconv.FormatInt(p.EmployeeID, 10)+"_"+p.Date]

	rosterPattern := ""
	if roster != nil {
		if roster.WorkPatternType.Valid {
			rosterPattern = roster.WorkPatternType.String
		}
		if rosterPattern == "" && roster.WorkPatternID.Valid {
			if wp, ok := facts.workPatterns[roster.WorkPatternID.Int64]; ok {
				rosterPattern = wp.EmployeeType.String
			}
		}
	}
	defaultEntry := h.patternEntryForDate(facts.timeline[p.EmployeeID], p.Date)
	pattern := strings.ToUpper(strings.TrimSpace(rosterPattern))
	var workPattern *wpattern
	if roster != nil && roster.WorkPatternID.Valid {
		if wp, ok := facts.workPatterns[roster.WorkPatternID.Int64]; ok {
			workPattern = &wp
		}
	}
	if pattern == "" && defaultEntry != nil {
		pattern = defaultEntry.Pattern
		workPattern = defaultEntry.WorkPattern
	}
	if pattern == "" {
		pattern = "FIXED"
	}

	leave, hasLeave := facts.leaveDayMap[key]
	leaveCode := ""
	halfDayLeave := false
	if hasLeave {
		leaveCode = strings.ToLower(leave.Code)
		halfDayLeave = leave.Portion < 1
	} else {
		statusKey := strings.ToLower(strings.TrimSpace(p.Status))
		if statusKey != "" && (facts.leaveCodes[statusKey] || facts.legacyLeaveCodes[statusKey]) {
			leaveCode = statusKey
		}
	}

	rosterDayOff := false
	if roster != nil {
		start, end := rosterWorkHours(roster)
		if roster.IsDayoff || (start == nil && end == nil) {
			rosterDayOff = true
		}
		if external := roster.external(); external == "L" || external == "M" {
			rosterDayOff = true
		}
	}

	var workMinutes *int
	if workPattern != nil {
		var hours sql.NullInt64
		if isSaturdayStr(p.Date) {
			hours = workPattern.HalfDayHours
		} else {
			hours = workPattern.WorkDayHours
		}
		if hours.Valid {
			v := int(hours.Int64) * 60
			workMinutes = &v
		}
	}

	return map[string]any{
		"pattern":                 pattern,
		"is_holiday":              facts.holidayDates[p.Date],
		"is_sunday":               isSundayStr(p.Date) || (roster != nil && roster.IsSun),
		"roster_day_off":          rosterDayOff,
		"has_in":                  p.CheckIn.Valid,
		"has_out":                 p.CheckOut.Valid,
		"duration_minutes":        auditDurationMinutes(timeOrNil(p.CheckIn), timeOrNil(p.CheckOut)),
		"is_consecutive":          facts.consecutiveDates[key],
		"leave_code":              leaveCode,
		"half_day_leave":          halfDayLeave,
		"work_minutes":            workMinutes,
		"tolerance_minutes":       facts.tolerance,
		"max_work_minutes":        facts.maxWorkMinutes,
		"excluded_from_over_hour": facts.excludedEmployees[p.EmployeeID],
	}
}

func rosterWorkHours(roster *rosterRow) (*string, *string) {
	if roster == nil {
		return nil, nil
	}
	s := roster.workStart()
	e := roster.workEnd()
	if zeroHour(s) && zeroHour(e) {
		return nil, nil
	}
	return s, e
}

func timeOrNil(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}

func (h *handler) writeAuditDecision(p prepareRow, status, review string) bool {
	sets := map[string]any{}
	if p.Status != status {
		sets["status"] = status
	}
	if p.ReviewStatus != review {
		sets["review_status"] = review
	}
	if len(sets) == 0 {
		return false
	}
	h.updatePreparedRow(p.ID, sets)
	return true
}

func (h *handler) reviewForPrepare(employeeID int64, date, statusOverride string) string {
	p, err := h.prepareByEmployeeDate(employeeID, date)
	if err != nil {
		return "cek"
	}
	start, end := date, date
	if p.PeriodeStart.Valid && p.PeriodeEnd.Valid {
		start, end = p.PeriodeStart.String, p.PeriodeEnd.String
		if end < start {
			start, end = date, date
		}
	}
	facts := h.loadAuditFacts([]int64{employeeID}, start, end)
	ctx := h.buildAuditContext(*p, facts)
	status := strings.ToLower(strings.TrimSpace(statusOverride))
	if status == "" {
		status = strings.ToLower(strings.TrimSpace(p.Status))
	}
	ctx["status"] = status
	isLeave := status != "" && (facts.leaveCodes[status] || facts.legacyLeaveCodes[status])
	if isLeave {
		ctx["leave_code"] = status
	}
	ctx["is_leave_status"] = isLeave
	keys := make([]string, 0, len(facts.leaveCodes))
	for k := range facts.leaveCodes {
		keys = append(keys, k)
	}
	ctx["leave_codes"] = keys
	return auditReviewForManualSave(ctx)
}

func (h *handler) prepareByEmployeeDate(employeeID int64, date string) (*prepareRow, error) {
	var rows []prepareRow
	err := h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
		WHERE employee_id = ? AND date = ? AND deleted_at IS NULL LIMIT 1`, employeeID, date).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, sql.ErrNoRows
	}
	return &rows[0], nil
}

func (h *handler) auditSingleRow(p prepareRow) (prepareRow, error) {
	start, end := p.Date, p.Date
	if p.PeriodeStart.Valid && p.PeriodeEnd.Valid {
		start, end = p.PeriodeStart.String, p.PeriodeEnd.String
		if end < start {
			start, end = p.Date, p.Date
		}
	}
	facts := h.loadAuditFacts([]int64{p.EmployeeID}, start, end)
	status, review := auditEvaluate(h.buildAuditContext(p, facts))
	h.writeAuditDecision(p, status, review)
	fresh, err := h.loadPrepare(p.ID)
	if err != nil {
		return p, err
	}
	return *fresh, nil
}

// ─── Audit background jobs ──────────────────────────────────────────

type auditJob struct {
	mu      sync.Mutex
	payload map[string]any
}

var auditJobs sync.Map

func (h *handler) auditStart(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	wb := int64(toInt(body["work_base_id"]))
	periodID := int64(toInt(body["period_id"]))
	startDate := toString(body["start_date"])
	endDate := toString(body["end_date"])
	employeeIDs := toIntSlice(body["employee_ids"])

	errors := map[string][]string{}
	if wb == 0 {
		errors["work_base_id"] = []string{"The work base id field is required."}
	}
	if periodID == 0 {
		errors["period_id"] = []string{"The period id field is required."}
	}
	if startDate == "" {
		errors["start_date"] = []string{"The start date field is required."}
	}
	if endDate == "" || endDate < startDate {
		errors["end_date"] = []string{"The end date field must be a date after or equal to start date."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	period := h.periodBounds(periodID)
	if period == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	if startDate < period.Start || endDate > period.End {
		httpx.Validation(w, map[string][]string{
			"start_date": {sprintf("Rentang audit harus berada di dalam periode %s sampai %s.", period.Start, period.End)},
		})
		return
	}

	auditID, err := h.startJob("audit", wb, periodID, startDate, endDate, 0)
	if stderrors.Is(err, errDuplicateJob) {
		httpx.Err(w, http.StatusConflict, "Audit untuk scope ini sedang berjalan atau baru dimulai.")
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat job audit: "+err.Error())
		return
	}
	payload := map[string]any{
		"audit_id":  auditID,
		"status":    "queued",
		"processed": 0,
		"total":     0,
		"scope": map[string]any{
			"work_base_id": wb,
			"period_id":    periodID,
			"start_date":   startDate,
			"end_date":     endDate,
			"employee_ids": employeeIDs,
		},
		"stats":   nil,
		"message": nil,
	}
	auditJobs.Store(auditID, &auditJob{payload: payload})

	go h.runAuditJob(auditID, wb, periodID, startDate, endDate, employeeIDs)

	httpx.JSON(w, http.StatusAccepted, httpx.H{"audit_id": auditID, "status": "queued"})
}

type periodBound struct {
	Start, End string
	IsSplit    bool
}

func (h *handler) periodBounds(periodID int64) *periodBound {
	var row struct {
		Start   sql.NullString `gorm:"column:start_date"`
		End     sql.NullString `gorm:"column:end_date"`
		IsSplit int            `gorm:"column:is_split"`
	}
	err := h.deps.DB.Raw(`SELECT DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, is_split FROM pay_periods
		WHERE id = ? AND deleted_at IS NULL`, periodID).Scan(&row).Error
	if err != nil || !row.Start.Valid || !row.End.Valid {
		return nil
	}
	return &periodBound{Start: row.Start.String, End: row.End.String, IsSplit: row.IsSplit != 0}
}

func (h *handler) patchAudit(auditID string, changes map[string]any) {
	v, ok := auditJobs.Load(auditID)
	if !ok {
		return
	}
	job := v.(*auditJob)
	job.mu.Lock()
	defer job.mu.Unlock()
	for k, val := range changes {
		job.payload[k] = val
	}
}

func (h *handler) auditPayload(auditID string) map[string]any {
	if v, ok := auditJobs.Load(auditID); ok {
		job := v.(*auditJob)
		job.mu.Lock()
		defer job.mu.Unlock()
		out := map[string]any{}
		for k, val := range job.payload {
			out[k] = val
		}
		return out
	}
	// After a restart the in-memory job is gone; rebuild the scope from the
	// persisted attendance_jobs row so results remain readable.
	if h.deps == nil || h.deps.DB == nil {
		return nil
	}
	var rows []struct {
		WorkBaseID int64          `gorm:"column:work_base_id"`
		PeriodID   sql.NullInt64  `gorm:"column:period_id"`
		StartDate  string         `gorm:"column:start_date"`
		EndDate    string         `gorm:"column:end_date"`
		Status     string         `gorm:"column:status"`
		Processed  int            `gorm:"column:processed"`
		Total      int            `gorm:"column:total"`
		Message    sql.NullString `gorm:"column:message"`
	}
	h.deps.DB.Raw(`SELECT work_base_id, period_id,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
			status, processed, total, message
		FROM attendance_jobs WHERE uuid = ? AND type = 'audit' LIMIT 1`, auditID).Scan(&rows)
	if len(rows) == 0 {
		return nil
	}
	row := rows[0]
	status := row.Status
	if status == "queued" || status == "running" {
		status = "running"
	}
	return map[string]any{
		"audit_id":  auditID,
		"status":    status,
		"processed": row.Processed,
		"total":     row.Total,
		"message":   row.Message.String,
		"scope": map[string]any{
			"work_base_id": row.WorkBaseID,
			"period_id":    row.PeriodID.Int64,
			"start_date":   row.StartDate,
			"end_date":     row.EndDate,
			"employee_ids": []int64{},
		},
	}
}

func (h *handler) runAuditJob(auditID string, workBaseID, periodID int64, startDate, endDate string, employeeIDs []int64) {
	h.patchAudit(auditID, map[string]any{"status": "running"})
	result := h.runAudit(workBaseID, periodID, startDate, endDate, employeeIDs, func(processed, total int) {
		h.patchAudit(auditID, map[string]any{"processed": processed, "total": total})
		h.updateJob(auditID, processed, total, "Audit berjalan...")
	})
	stats := result.Stats
	h.patchAudit(auditID, map[string]any{
		"status":    "completed",
		"success":   result.Success,
		"processed": stats["processed"],
		"total":     stats["total"],
		"stats":     stats,
		"message":   result.Message,
	})
	h.updateJob(auditID, toInt(stats["processed"]), toInt(stats["total"]), "Audit selesai")
	h.finishJob(auditID, "done", result.Message)
}

type auditRunResult struct {
	Success bool
	Message string
	Stats   map[string]any
}

func emptyAuditStats(total, outOfScope int) map[string]any {
	return map[string]any{
		"total": total, "processed": 0, "changed": 0, "locked": 0,
		"out_of_scope": outOfScope, "failed": 0,
		"hadir": 0, "lembur": 0, "absent": 0, "off": 0, "leave": 0,
		"lengkap": 0, "perhatian": 0, "tidak_lengkap": 0, "under_hour": 0,
		"over_hour": 0, "cek": 0,
	}
}

func (h *handler) runAudit(workBaseID, periodID int64, startDate, endDate string, requested []int64, onProgress func(int, int)) auditRunResult {
	scoped := h.employeeIDsInWorkBasePeriod(workBaseID, startDate, endDate)
	scoped = intersectIDs(scoped, h.employeeIDsInPeriodMembership(periodID, workBaseID))
	sort.Slice(scoped, func(i, j int) bool { return scoped[i] < scoped[j] })

	outOfScope := 0
	effective := scoped
	if len(requested) > 0 {
		effective = intersectIDs(scoped, requested)
		outOfScope = len(requested) - len(effective)
	}
	if len(effective) == 0 {
		msg := "Tidak ada karyawan dalam lingkup Karyawan Periode di work base ini."
		if len(requested) > 0 {
			msg = "Tidak ada karyawan terpilih yang berada dalam lingkup Karyawan Periode work base ini."
		}
		return auditRunResult{Success: false, Message: msg, Stats: emptyAuditStats(0, outOfScope)}
	}

	var prepares []prepareRow
	h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
		WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL
		ORDER BY employee_id, date, id`, effective, startDate, endDate).Scan(&prepares)

	stats := emptyAuditStats(len(prepares), outOfScope)
	if len(prepares) == 0 {
		return auditRunResult{Success: true, Message: "Tidak ada baris att_prepare dalam rentang/lingkup ini.", Stats: stats}
	}

	facts := h.loadAuditFacts(effective, startDate, endDate)
	for _, p := range prepares {
		if p.IsLocked {
			stats["locked"] = toInt(stats["locked"]) + 1
			continue
		}
		ctx := h.buildAuditContext(p, facts)
		status, review := auditEvaluate(ctx)
		if h.writeAuditDecision(p, status, review) {
			stats["changed"] = toInt(stats["changed"]) + 1
		}
		stats["processed"] = toInt(stats["processed"]) + 1
		category := ""
		switch status {
		case "hadir":
			category = "hadir"
		case "lembur":
			category = "lembur"
		case "absent":
			category = "absent"
		case "off":
			category = "off"
		default:
			if toString(ctx["leave_code"]) != "" {
				category = "leave"
			}
		}
		if category != "" {
			stats[category] = toInt(stats[category]) + 1
		}
		if _, ok := stats[review]; ok {
			stats[review] = toInt(stats[review]) + 1
		}
		if onProgress != nil && toInt(stats["processed"])%50 == 0 {
			onProgress(toInt(stats["processed"]), toInt(stats["total"]))
		}
	}

	msg := sprintf("Audit selesai. %d baris diperbarui dari %d baris dinilai.",
		toInt(stats["changed"]), toInt(stats["processed"]))
	if toInt(stats["locked"]) > 0 {
		msg += sprintf(" %d baris terkunci dilewati.", toInt(stats["locked"]))
	}
	if toInt(stats["failed"]) > 0 {
		msg += sprintf(" %d baris gagal diproses.", toInt(stats["failed"]))
	}
	if outOfScope > 0 {
		msg += sprintf(" %d karyawan di luar lingkup dilewati.", outOfScope)
	}
	return auditRunResult{Success: true, Message: msg, Stats: stats}
}

// ─── Audit endpoints ────────────────────────────────────────────────

func (h *handler) auditStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "auditId")
	payload := h.auditPayload(id)
	if payload == nil {
		httpx.JSON(w, http.StatusOK, httpx.H{"status": "processing", "message": "Audit sedang diproses..."})
		return
	}
	httpx.JSON(w, http.StatusOK, payload)
}

func (h *handler) auditEmployees(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	wb, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	periodID, _ := strconv.ParseInt(q.Get("period_id"), 10, 64)
	if wb == 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	if periodID == 0 {
		httpx.Validation(w, map[string][]string{"period_id": {"The period id field is required."}})
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	ids := h.employeeIDsInWorkBasePeriod(wb, pb.Start, pb.End)
	ids = intersectIDs(ids, h.employeeIDsInPeriodMembership(periodID, wb))
	var rows []employeeRow
	if len(ids) > 0 {
		h.deps.DB.Raw(`SELECT id, name, nip, employee_code, no_urut FROM employees
			WHERE id IN ? AND deleted_at IS NULL ORDER BY name`, ids).Scan(&rows)
	}
	data := make([]map[string]any, 0, len(rows))
	for _, e := range rows {
		data = append(data, map[string]any{
			"id": e.ID, "name": e.Name, "nip": nullableString(e.NIP), "employee_code": e.EmployeeCode,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) auditResults(w http.ResponseWriter, r *http.Request) {
	auditID := chi.URLParam(r, "auditId")
	q := r.URL.Query()

	scope, errs := h.resolveAuditScope(auditID, q)
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}
	startDate := scope.StartDate
	endDate := scope.EndDate
	ids := scope.EmployeeIDs
	filterStart := scope.FilterStart
	filterEnd := scope.FilterEnd

	baseWhere := []string{"p.deleted_at IS NULL", "p.date >= ?", "p.date <= ?"}
	baseArgs := []any{startDate, endDate}
	if len(ids) == 0 {
		baseWhere = append(baseWhere, "1=0")
	} else {
		baseWhere = append(baseWhere, "p.employee_id IN ?")
		baseArgs = append(baseArgs, ids)
	}
	if filterStart != "" {
		baseWhere = append(baseWhere, "p.date >= ?")
		baseArgs = append(baseArgs, filterStart)
	}
	if filterEnd != "" {
		baseWhere = append(baseWhere, "p.date <= ?")
		baseArgs = append(baseArgs, filterEnd)
	}
	base := "FROM att_prepares p WHERE " + strings.Join(baseWhere, " AND ")

	var lockedCount, unlockedCount int64
	h.deps.DB.Raw("SELECT COUNT(*) "+base+" AND p.is_locked = 1", baseArgs...).Scan(&lockedCount)
	h.deps.DB.Raw("SELECT COUNT(*) "+base+" AND p.is_locked = 0", baseArgs...).Scan(&unlockedCount)

	var reviewRows []struct {
		ReviewStatus string `gorm:"column:review_status"`
		Aggregate    int64  `gorm:"column:aggregate"`
	}
	h.deps.DB.Raw("SELECT p.review_status, COUNT(*) AS aggregate "+base+
		" AND p.is_locked = 0 GROUP BY p.review_status", baseArgs...).Scan(&reviewRows)
	counts := map[string]int64{}
	for _, row := range reviewRows {
		counts[row.ReviewStatus] = row.Aggregate
	}
	stats := map[string]any{
		"total": unlockedCount, "lengkap": counts["lengkap"], "perhatian": counts["perhatian"],
		"tidak_lengkap": counts["tidak_lengkap"], "under_hour": counts["under_hour"],
		"over_hour": counts["over_hour"], "cek": counts["cek"], "locked": lockedCount,
	}

	where := append(append([]string{}, baseWhere...), "p.is_locked = 0",
		"(p.review_status IS NULL OR p.review_status <> 'lengkap')")
	args := append([]any{}, baseArgs...)
	if v := q.Get("review_status"); v != "" {
		where = append(where, "p.review_status = ?")
		args = append(args, v)
	}
	if search := strings.TrimSpace(q.Get("search")); search != "" {
		where = append(where, `EXISTS (SELECT 1 FROM employees e WHERE e.id = p.employee_id
			AND (e.name LIKE ? OR e.nip LIKE ?))`)
		args = append(args, "%"+search+"%", "%"+search+"%")
	}
	query := "FROM att_prepares p WHERE " + strings.Join(where, " AND ")

	var total int64
	h.deps.DB.Raw("SELECT COUNT(*) "+query, args...).Scan(&total)

	perPage := intQuery(r, "per_page", 50)
	if perPage < 1 {
		perPage = 50
	}
	if perPage > 200 {
		perPage = 200
	}
	page := intQuery(r, "page", 1)
	if page < 1 {
		page = 1
	}

	var rows []prepareRow
	sel := `p.id, p.uuid, p.employee_id, DATE_FORMAT(p.date,'%Y-%m-%d') AS date,
		DATE_FORMAT(p.periode_start,'%Y-%m-%d') AS periode_start,
		DATE_FORMAT(p.periode_end,'%Y-%m-%d') AS periode_end,
		p.check_in, p.check_out,
		TIME_FORMAT(p.schedule_in,'%H:%i:%s') AS schedule_in,
		TIME_FORMAT(p.schedule_out,'%H:%i:%s') AS schedule_out,
		p.lm, p.lm_count, p.overtime, p.overtime_count, p.late_minutes,
		p.status, p.review_status, p.is_locked, p.locked_at, p.locked_by,
		p.notes, p.created_at, p.updated_at`
	listArgs := append(append([]any{}, args...), perPage, (page-1)*perPage)
	h.deps.DB.Raw("SELECT "+sel+" "+query+" ORDER BY p.date, p.employee_id, p.id LIMIT ? OFFSET ?", listArgs...).Scan(&rows)

	empIDs := []int64{}
	for _, row := range rows {
		empIDs = append(empIDs, row.EmployeeID)
	}
	emps := h.employeesByIDs(empIDs)
	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		var emp map[string]any
		if e, ok := emps[row.EmployeeID]; ok {
			emp = employeeJSON(e)
		}
		data = append(data, h.serializePrepare(row, emp))
	}
	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	paginator := httpx.H{
		"current_page": page, "data": data, "from": nil, "last_page": lastPage,
		"per_page": perPage, "to": nil, "total": total,
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": paginator, "stats": stats})
}

func (h *handler) auditRow(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"id": {"The id field is required."}})
		return
	}
	id := int64(toInt(body["id"]))
	wb := int64(toInt(body["work_base_id"]))
	if id == 0 {
		httpx.Validation(w, map[string][]string{"id": {"The id field is required."}})
		return
	}
	if wb == 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	p, err := h.loadPrepare(id)
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	if p.IsLocked {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"success": false,
			"message": "Record absensi terkunci. Buka kunci terlebih dahulu sebelum mengaudit ulang.",
		})
		return
	}
	ids := h.employeeIDsInWorkBasePeriod(wb, p.Date, p.Date)
	if !containsID(ids, p.EmployeeID) {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"success": false,
			"message": "Karyawan record ini tidak berada di buku kerja yang dipilih pada tanggal tersebut.",
		})
		return
	}
	fresh, err := h.auditSingleRow(*p)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal audit baris.")
		return
	}
	var emp map[string]any
	if e, ok := h.employeesByIDs([]int64{fresh.EmployeeID})[fresh.EmployeeID]; ok {
		emp = employeeJSON(e)
	}
	httpx.JSON(w, http.StatusOK, h.serializePrepare(fresh, emp))
}
