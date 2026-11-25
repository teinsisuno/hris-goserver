package attendance

import (
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
)

// ─── Overtime policy (page_settings) ─────────────────────────────────

const overtimePolicyPageKey = "admin.attendance.overtime-calculation"

const defaultBucket = "ALLIN"

func overtimePolicyDefaults() map[string]any {
	return map[string]any{
		"group_label":    "PERHITUNGAN",
		"default_helper": "none",
		"group_pointers": map[string]any{
			"UM": "meal_position_jakarta", "UM_ALL": "meal_position_allin",
			"LEMBUR": "overtime_minutes", "LEMBUR KHUSUS": "overtime_minutes",
			"SPESIFIK": "overtime_minutes_fixed_rate", "NON_UM_LEMBUR": "none",
		},
		"duration_rules": map[string]any{
			"FIXED":      map[string]any{"P": "rule_1", "S": "rule_2", "ML": "rule_2", "*": "rule_1"},
			"FLEX-SHIFT": map[string]any{"P": "rule_1", "S": "rule_2", "ML": "rule_2", "*": "rule_2"},
			"SPLIT":      map[string]any{"P": "rule_1", "S": "rule_2", "ML": "rule_2", "*": "rule_2"},
			"FLEXI":      map[string]any{"P": "rule_1", "S": "rule_2", "ML": "rule_2", "*": "rule_2"},
			"SEASONAL":   map[string]any{"P": "rule_1", "S": "rule_2", "ML": "rule_2", "*": "rule_2"},
			"SHIFT":      map[string]any{"saturday": 120, "holiday": 480, "weekday": 0},
			"LONGSHIFT":  map[string]any{"weekday": 180, "saturday": 300, "sunday_holiday": 480},
		},
		"meal_buckets": map[string]any{"KABAG": []any{}, "KASHIFT": []any{}, "ALLIN": []any{}},
		"position_rules": map[string]any{
			"KABAG":   map[string]any{"weekday": 15000, "sabtu_dua": 55000, "sabtu_full": 110000, "minggu_half": 110000, "minggu_full": 220000},
			"KASHIFT": map[string]any{"weekday": 15000, "sabtu_dua": 52522, "sabtu_full": 105000, "minggu_half": 105000, "minggu_full": 210000},
			"ALLIN":   map[string]any{"weekday": 15000, "sabtu_dua": 50000, "sabtu_full": 100000, "minggu_half": 100000, "minggu_full": 200000},
		},
		"technician_rules":                     map[string]any{"weekday": 15000, "saturday": 100000, "holiday": 200000},
		"emp_tanpa_sabtu_minggu_holiday":       []any{},
		"emp_tanpa_allin_sabtu_minggu_holiday": []any{},
	}
}

type overtimePolicy struct {
	raw map[string]any
}

func (h *handler) loadOvertimePolicy() *overtimePolicy {
	var raw []byte
	h.deps.DB.Raw(`SELECT settings FROM page_settings WHERE page_key = ? AND deleted_at IS NULL
		ORDER BY id LIMIT 1`, overtimePolicyPageKey).Scan(&raw)
	return &overtimePolicy{raw: mergeSettings(overtimePolicyDefaults(), jsonBytesToMap(raw))}
}

func (p *overtimePolicy) groupLabel() string {
	return strOr(toString(p.raw["group_label"]), "PERHITUNGAN")
}

func (p *overtimePolicy) helperKeyFor(groupCode *string) string {
	def := strOr(toString(p.raw["default_helper"]), "none")
	if groupCode == nil || *groupCode == "" {
		return def
	}
	pointers, _ := p.raw["group_pointers"].(map[string]any)
	if v, ok := pointers[*groupCode]; ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return def
}

func (p *overtimePolicy) durationRuleFor(patternType, family string) string {
	pt := strings.ToUpper(patternType)
	if pt == "SHIFT" || pt == "LONGSHIFT" {
		return "fixed"
	}
	rules, _ := p.raw["duration_rules"].(map[string]any)
	patternRules, _ := rules[patternType].(map[string]any)
	if family != "" {
		if v, ok := patternRules[family]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	if v, ok := patternRules["*"]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return "rule_2"
}

func (p *overtimePolicy) fixedMinutes(patternType, dayKey string) int {
	rules, _ := p.raw["duration_rules"].(map[string]any)
	patternRules, _ := rules[patternType].(map[string]any)
	return toInt(patternRules[dayKey])
}

func (p *overtimePolicy) bucketFor(employeeID int64) string {
	buckets, _ := p.raw["meal_buckets"].(map[string]any)
	for _, bucket := range []string{"KABAG", "KASHIFT"} {
		for _, id := range toIntSlice(buckets[bucket]) {
			if id == employeeID {
				return bucket
			}
		}
	}
	return defaultBucket
}

func (p *overtimePolicy) positionRules() map[string]map[string]float64 {
	out := map[string]map[string]float64{}
	raw, _ := p.raw["position_rules"].(map[string]any)
	for bucket, rules := range raw {
		m, _ := rules.(map[string]any)
		out[bucket] = map[string]float64{}
		for k, v := range m {
			out[bucket][k] = toFloat(v)
		}
	}
	return out
}

func (p *overtimePolicy) technicianRules() map[string]float64 {
	out := map[string]float64{}
	raw, _ := p.raw["technician_rules"].(map[string]any)
	for k, v := range raw {
		out[k] = toFloat(v)
	}
	return out
}

func (p *overtimePolicy) exceptions() (jakarta, allIn []int64) {
	return toIntSlice(p.raw["emp_tanpa_sabtu_minggu_holiday"]),
		toIntSlice(p.raw["emp_tanpa_allin_sabtu_minggu_holiday"])
}

// ─── Calculator config ──────────────────────────────────────────────

type calculatorConfig struct {
	NormalMinutes     int
	SaturdayMinutes   int
	LMRestDeduction   int
	RoundingInterval  int
	RoundingThreshold int
	HourlyDivisor     int
}

func (h *handler) calculatorConfig(wpID *int64) calculatorConfig {
	cfg := calculatorConfig{NormalMinutes: 480, SaturdayMinutes: 360, LMRestDeduction: 60,
		RoundingInterval: 30, RoundingThreshold: 5, HourlyDivisor: 173}
	var rows []struct {
		Normal            int `gorm:"column:normal_work_minutes"`
		Saturday          int `gorm:"column:saturday_work_minutes"`
		LMRest            int `gorm:"column:lm_rest_deduction"`
		RoundingInterval  int `gorm:"column:rounding_interval"`
		RoundingThreshold int `gorm:"column:rounding_threshold"`
		Divisor           int `gorm:"column:hourly_divisor"`
	}
	q := `SELECT normal_work_minutes, saturday_work_minutes, lm_rest_deduction,
		rounding_interval, rounding_threshold, hourly_divisor
		FROM attendance_calculator_configs WHERE is_active = 1`
	if wpID != nil {
		h.deps.DB.Raw(q+` AND work_pattern_id = ? ORDER BY id LIMIT 1`, *wpID).Scan(&rows)
	}
	if len(rows) == 0 {
		h.deps.DB.Raw(q + ` AND work_pattern_id IS NULL ORDER BY id LIMIT 1`).Scan(&rows)
	}
	if len(rows) > 0 {
		r := rows[0]
		cfg.NormalMinutes = r.Normal
		cfg.SaturdayMinutes = r.Saturday
		cfg.LMRestDeduction = r.LMRest
		cfg.RoundingInterval = r.RoundingInterval
		cfg.RoundingThreshold = r.RoundingThreshold
		cfg.HourlyDivisor = r.Divisor
	}
	return cfg
}

// ─── Duration rules ─────────────────────────────────────────────────

type durationContext struct {
	CheckIn           *time.Time
	CheckOut          *time.Time
	ScheduleIn        *time.Time
	ScheduleOut       *time.Time
	WorkDayMinutes    int
	LateTolerance     int
	HasIMT            bool
	HasIPA            bool
	RoundingInterval  int
	RoundingThreshold int
	FixedMinutes      int
}

type durationResult struct{ LateMinutes, DurationMinutes int }

func roundUpInterval(minutes, interval, threshold int) int {
	if interval <= 0 {
		return minutes
	}
	return int(math.Floor(float64(minutes+threshold)/float64(interval))) * interval
}

func minutesBetween(from, to time.Time) int {
	return int(math.Round(to.Sub(from).Minutes()))
}

func ruleOne(c durationContext) durationResult {
	if c.CheckIn == nil || c.CheckOut == nil {
		return durationResult{}
	}
	scheduleIn := c.ScheduleIn
	if scheduleIn == nil {
		scheduleIn = c.CheckIn
	}
	late := minutesBetween(*scheduleIn, *c.CheckIn) - c.LateTolerance
	if late < 0 {
		late = 0
	}
	if c.HasIMT || c.HasIPA {
		late = 0
	}
	work := minutesBetween(*scheduleIn, *c.CheckOut) - late
	overtime := work - c.WorkDayMinutes
	if overtime < 0 {
		overtime = 0
	}
	if c.HasIPA {
		overtime = 0
	}
	return durationResult{late, roundUpInterval(overtime, c.RoundingInterval, c.RoundingThreshold)}
}

func ruleTwo(c durationContext) durationResult {
	if c.CheckIn == nil || c.CheckOut == nil {
		return durationResult{}
	}
	work := minutesBetween(*c.CheckIn, *c.CheckOut)
	overtime := work - c.WorkDayMinutes
	if overtime < 0 {
		overtime = 0
	}
	if c.HasIPA {
		overtime = 0
	}
	return durationResult{0, roundUpInterval(overtime, c.RoundingInterval, c.RoundingThreshold)}
}

func ruleThree(c durationContext) durationResult {
	if c.CheckIn == nil || c.CheckOut == nil {
		return durationResult{}
	}
	work := minutesBetween(*c.CheckIn, *c.CheckOut)
	dur := 0
	if work >= 435 {
		dur = 480
	} else if work >= 240 {
		dur = 240
	}
	return durationResult{0, dur}
}

func ruleSpecial(c durationContext) durationResult {
	if c.CheckIn == nil || c.CheckOut == nil {
		return durationResult{}
	}
	return durationResult{0, minutesBetween(*c.CheckIn, *c.CheckOut)}
}

func fixedHours(c durationContext) durationResult {
	return durationResult{0, c.FixedMinutes}
}

func applyDurationRule(key string, ctx durationContext) durationResult {
	switch key {
	case "rule_1":
		return ruleOne(ctx)
	case "rule_3":
		return ruleThree(ctx)
	case "rule_special":
		return ruleSpecial(ctx)
	case "fixed":
		return fixedHours(ctx)
	}
	return ruleTwo(ctx)
}

// ─── Overtime engine ────────────────────────────────────────────────

type overtimeEngine struct {
	h        *handler
	policy   *overtimePolicy
	setting  map[string]any
	wpCache  map[int64]wpattern
	cfgCache map[int64]calculatorConfig
}

func (h *handler) newOvertimeEngine() *overtimeEngine {
	return &overtimeEngine{
		h: h, policy: h.loadOvertimePolicy(), setting: h.settingConfig("attendance_overtime_setting"),
		wpCache: map[int64]wpattern{}, cfgCache: map[int64]calculatorConfig{},
	}
}

func (e *overtimeEngine) workPattern(id *int64) *wpattern {
	if id == nil {
		return nil
	}
	if wp, ok := e.wpCache[*id]; ok {
		return &wp
	}
	var rows []wpattern
	e.h.deps.DB.Raw(`SELECT id, work_day_hours, half_day_hours, employee_type, code, sat_type
		FROM sch_work_patterns WHERE id = ?`, *id).Scan(&rows)
	if len(rows) == 0 {
		return nil
	}
	e.wpCache[*id] = rows[0]
	return &rows[0]
}

func (e *overtimeEngine) config(id *int64) calculatorConfig {
	key := int64(0)
	if id != nil {
		key = *id
	}
	if c, ok := e.cfgCache[key]; ok {
		return c
	}
	c := e.h.calculatorConfig(id)
	e.cfgCache[key] = c
	return c
}

func (e *overtimeEngine) workDayMinutes(wpID *int64, patternType string, isSaturday bool) int {
	wp := e.workPattern(wpID)
	cfg := e.config(wpID)
	if wp != nil && wp.WorkDayHours.Valid {
		if isSaturday && strings.EqualFold(wp.SatType.String, "half") {
			return int(wp.HalfDayHours.Int64) * 60
		}
		return int(wp.WorkDayHours.Int64) * 60
	}

	workHours, _ := e.setting["work_hours"].(map[string]any)
	patternKey := patternType
	if patternKey == "" {
		patternKey = "FIXED"
	}
	var hours map[string]any
	if wp != nil && wp.Code.Valid {
		if v, ok := workHours[wp.Code.String].(map[string]any); ok {
			hours = v
		}
	}
	if hours == nil {
		hours, _ = workHours[patternKey].(map[string]any)
	}
	if hours == nil {
		hours, _ = workHours["FIXED"].(map[string]any)
	}
	if isSaturday {
		if v := toInt(hours["saturday"]); v > 0 {
			return v
		}
		return cfg.SaturdayMinutes
	}
	if v := toInt(hours["weekday"]); v > 0 {
		return v
	}
	return cfg.NormalMinutes
}

func (e *overtimeEngine) isTechnician(employeeID int64, date string) bool {
	rule, _ := e.setting["technician_rule"].(map[string]any)
	ids := toIntSlice(rule["employee_ids"])
	startDate := toString(rule["start_date"])
	if len(ids) == 0 || startDate == "" || date < startDate {
		return false
	}
	return containsID(ids, employeeID)
}

func (e *overtimeEngine) calculate(p prepareRow, shift *rosterRow, isHoliday, isSunday, isSaturday bool,
	patternType string, wpID *int64, shiftFamily string, hasIMT, hasIPA bool) calcResult {
	cfg := e.config(wpID)
	lateMinutes, rawOvertime := 0, 0

	if hasIPA {
		rawOvertime = 0
	} else if !p.CheckIn.Valid || !p.CheckOut.Valid {
		rawOvertime = 0
	} else {
		checkIn := p.CheckIn.Time.Truncate(time.Minute)
		checkOut := p.CheckOut.Time.Truncate(time.Minute)
		if checkOut.Before(checkIn) {
			checkOut = checkOut.AddDate(0, 0, 1)
		}
		dateStr := p.Date
		var scheduleIn, scheduleOut *time.Time
		if shift != nil {
			if v := shift.workStart(); v != nil {
				if t, err := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" "+*v, time.Local); err == nil {
					scheduleIn = &t
				}
			}
			if v := shift.workEnd(); v != nil {
				if t, err := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" "+*v, time.Local); err == nil {
					scheduleOut = &t
				}
			}
		}
		if scheduleIn != nil && scheduleOut != nil && scheduleOut.Before(*scheduleIn) {
			v := scheduleOut.AddDate(0, 0, 1)
			scheduleOut = &v
		}
		tolerance := 0
		if shift != nil {
			tolerance = shift.Tolerance
		}

		pt := patternType
		if pt == "" {
			pt = "FIXED"
		}
		fixedMinutes := 0
		ruleKey := ""
		if pt == "SHIFT" || pt == "LONGSHIFT" {
			dayKey := "weekday"
			if pt == "LONGSHIFT" {
				if isHoliday || isSunday {
					dayKey = "sunday_holiday"
				} else if isSaturday {
					dayKey = "saturday"
				}
			} else {
				if isHoliday {
					dayKey = "holiday"
				} else if isSaturday {
					dayKey = "saturday"
				}
			}
			fixedMinutes = e.policy.fixedMinutes(pt, dayKey)
			ruleKey = "fixed"
		} else if isHoliday || isSunday {
			if e.isTechnician(p.EmployeeID, p.Date) {
				ruleKey = "rule_special"
			} else {
				ruleKey = "rule_3"
			}
		} else {
			ruleKey = e.policy.durationRuleFor(pt, shiftFamily)
		}

		dctx := durationContext{
			CheckIn: &checkIn, CheckOut: &checkOut, ScheduleIn: scheduleIn, ScheduleOut: scheduleOut,
			WorkDayMinutes: e.workDayMinutes(wpID, pt, isSaturday), LateTolerance: tolerance,
			HasIMT: hasIMT, HasIPA: hasIPA,
			RoundingInterval:  roundingValue(e.setting, cfg, "rounding_interval", 30),
			RoundingThreshold: roundingValue(e.setting, cfg, "rounding_threshold", 5),
			FixedMinutes:      fixedMinutes,
		}
		res := applyDurationRule(ruleKey, dctx)
		lateMinutes, rawOvertime = res.LateMinutes, res.DurationMinutes
	}

	isLmDay := false
	if patternType == "SHIFT" {
		isLmDay = isHoliday
	} else {
		isLmDay = isHoliday || isSunday
	}

	out := calcResult{LateMinutes: lateMinutes}
	if isLmDay {
		out.LM = rawOvertime
		out.LMCount = e.lmMultiplier(rawOvertime, wpID, isSaturday, cfg)
	} else {
		out.Overtime = rawOvertime
		out.OvertimeCount = e.overtimeMultiplier(rawOvertime, wpID)
	}
	return out
}

func roundingValue(setting map[string]any, cfg calculatorConfig, key string, def int) int {
	if v, ok := setting[key]; ok && toInt(v) != 0 {
		return toInt(v)
	}
	if key == "rounding_interval" {
		return cfg.RoundingInterval
	}
	return cfg.RoundingThreshold
}

type calcResult struct {
	LateMinutes, LM, LMCount, Overtime, OvertimeCount int
}

func (e *overtimeEngine) lmMultiplier(minutes int, wpID *int64, isSaturday bool, cfg calculatorConfig) int {
	if minutes <= 0 {
		return 0
	}
	effective := minutes - cfg.LMRestDeduction
	if effective < 0 {
		effective = 0
	}
	if v := e.multiplyFromRule(effective, true, 8, wpID, isSaturday); v != nil {
		return *v
	}
	hours := float64(effective) / 60
	if hours > 8 {
		hours = 8
	}
	return int(math.Round(hours * 2 * 60))
}

func (e *overtimeEngine) overtimeMultiplier(minutes int, wpID *int64) int {
	if minutes <= 0 {
		return 0
	}
	if minutes < 60 {
		return minutes
	}
	if v := e.multiplyFromRule(minutes, false, 0, wpID, false); v != nil {
		return *v
	}
	if minutes <= 60 {
		return int(math.Round(float64(minutes) * 1.5))
	}
	return int(math.Round(60*1.5 + float64(minutes-60)*2))
}

func (e *overtimeEngine) multiplyFromRule(minutes int, isHoliday bool, maxHours int, wpID *int64, isSaturday bool) *int {
	type rule struct {
		ID int64 `gorm:"column:id"`
	}
	var rules []rule
	q := `SELECT id FROM overtime_rules WHERE deleted_at IS NULL AND is_active = 1
		AND is_holiday = ? AND is_saturday = ?`
	args := []any{isHoliday, isSaturday}
	if wpID != nil {
		e.h.deps.DB.Raw(q+` AND work_pattern_id = ? ORDER BY id LIMIT 1`, append(args, *wpID)...).Scan(&rules)
	}
	if len(rules) == 0 {
		e.h.deps.DB.Raw(q+` AND work_pattern_id IS NULL ORDER BY id LIMIT 1`, args...).Scan(&rules)
	}
	if len(rules) == 0 {
		return nil
	}
	var details []struct {
		Hour       int     `gorm:"column:hour"`
		Multiplier float64 `gorm:"column:multiplier"`
	}
	e.h.deps.DB.Raw(`SELECT hour, multiplier FROM overtime_rule_details
		WHERE overtime_rule_id = ? ORDER BY hour`, rules[0].ID).Scan(&details)
	if len(details) == 0 {
		return nil
	}
	remaining := minutes
	if maxHours > 0 && remaining > maxHours*60 {
		remaining = maxHours * 60
	}
	total := 0.0
	currentHour := 1
	for remaining > 0 {
		var detail *struct {
			Hour       int     `gorm:"column:hour"`
			Multiplier float64 `gorm:"column:multiplier"`
		}
		for i := len(details) - 1; i >= 0; i-- {
			if details[i].Hour <= currentHour {
				detail = &details[i]
				break
			}
		}
		if detail == nil {
			break
		}
		block := remaining
		if block > 60 {
			block = 60
		}
		total += float64(block) * detail.Multiplier
		remaining -= block
		currentHour++
	}
	v := int(math.Round(total))
	return &v
}

// calculateManual mirrors AttendanceCalculatorService::calculateManual.
func (h *handler) calculateManual(minutes int, wpID *int64, isHoliday, isSunday, isSaturday bool, patternType string) calcResult {
	e := h.newOvertimeEngine()
	cfg := e.config(wpID)
	isLmDay := false
	if patternType == "SHIFT" {
		isLmDay = isHoliday
	} else {
		isLmDay = isHoliday || isSunday
	}
	if isLmDay && patternType == "SHIFT" {
		hours := float64(minutes) / 60
		remaining := hours - 1
		if remaining < 0 {
			remaining = 0
		}
		lmCount := 0.0
		if isSaturday {
			for i := 1; i <= int(math.Ceil(remaining)); i++ {
				seg := math.Min(1, math.Max(0, remaining-float64(i-1)))
				mult := 4.0
				if i <= 5 {
					mult = 2
				} else if i == 6 {
					mult = 3
				}
				lmCount += seg * mult
			}
			lmCount = math.Round(lmCount * 60)
		} else {
			lmCount = math.Round(remaining * 2 * 60)
		}
		return calcResult{LM: minutes, LMCount: int(lmCount)}
	}
	if isLmDay {
		return calcResult{LM: minutes, LMCount: e.lmMultiplier(minutes, wpID, isSaturday, cfg)}
	}
	return calcResult{Overtime: minutes, OvertimeCount: e.overtimeMultiplier(minutes, wpID)}
}

// ─── POST /attendance/prepare/hitung-lembur ─────────────────────────

func (h *handler) prepareHitungLembur(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"start_date": {"The start date field is required."}})
		return
	}
	startDate := toString(body["start_date"])
	endDate := toString(body["end_date"])
	wb := int64(toInt(body["work_base_id"]))
	errors := map[string][]string{}
	if startDate == "" {
		errors["start_date"] = []string{"The start date field is required."}
	}
	if endDate == "" || endDate < startDate {
		errors["end_date"] = []string{"The end date field must be a date after or equal to start date."}
	}
	if wb == 0 {
		errors["work_base_id"] = []string{"The work base id field is required."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}

	updated, skipped := h.bulkHitungLembur(startDate, endDate, wb)
	msg := sprintf("Hitung lembur selesai. %d record dihitung", updated)
	if skipped > 0 {
		msg += sprintf(", %d diskip (cuti/izin/sakit).", skipped)
	} else {
		msg += "."
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true, "message": msg,
		"data": httpx.H{"updated": updated, "skipped": skipped},
	})
}

func (h *handler) bulkHitungLembur(startDate, endDate string, workBaseID int64) (int, int) {
	ids := h.employeeIDsInWorkBasePeriod(workBaseID, startDate, endDate)
	if len(ids) == 0 {
		return 0, 0
	}
	var prepares []prepareRow
	h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
		WHERE date >= ? AND date <= ? AND is_locked = 0 AND deleted_at IS NULL
		  AND check_in IS NOT NULL AND check_out IS NOT NULL
		  AND employee_id IN ? ORDER BY employee_id, date`, startDate, endDate, ids).Scan(&prepares)

	rosters := h.rostersInRange(ids, startDate, endDate)
	rosterMap := map[string][]rosterRow{}
	for _, r := range rosters {
		rosterMap[strconv.FormatInt(r.EmployeeID, 10)+"|"+r.Date] = append(rosterMap[strconv.FormatInt(r.EmployeeID, 10)+"|"+r.Date], r)
	}
	holidays := h.holidaySet(startDate, endDate)
	leaveCodes := h.leaveCodeSet()
	engine := h.newOvertimeEngine()

	updated, skipped := 0, 0
	imtCache := map[string]bool{}
	ipaCache := map[string]bool{}
	for _, p := range prepares {
		isOff := p.Status == "libur" || p.Status == "off"
		if !isOff && (leaveCodes[strings.ToLower(p.Status)] || p.Status == "cuti" || p.Status == "izin" || p.Status == "sakit") {
			skipped++
			continue
		}
		roster := pickRoster(rosterMap[strconv.FormatInt(p.EmployeeID, 10)+"|"+p.Date])
		isHoliday := holidays[p.Date]
		isSunday := isSundayStr(p.Date)
		isSaturday := isSaturdayStr(p.Date)
		var wpID *int64
		patternType := ""
		shiftFamily := ""
		if roster != nil {
			isHoliday = isHoliday || roster.IsHoliday
			isSunday = isSunday || roster.IsSun
			isSaturday = isSaturday || roster.IsSat
			patternType = roster.pattern()
			if roster.WorkPatternID.Valid {
				v := roster.WorkPatternID.Int64
				wpID = &v
			}
			shiftFamily = h.shiftFamily(roster.external())
		}
		key := strconv.FormatInt(p.EmployeeID, 10) + "|" + p.Date
		if _, ok := imtCache[key]; !ok {
			imtCache[key] = h.approvedPermit(p.EmployeeID, p.Date, "IMT")
			ipaCache[key] = h.approvedPermit(p.EmployeeID, p.Date, "IPA")
		}
		res := engine.calculate(p, roster, isHoliday, isSunday, isSaturday, patternType, wpID,
			shiftFamily, imtCache[key], ipaCache[key])
		h.updatePreparedRow(p.ID, map[string]any{
			"late_minutes": res.LateMinutes, "lm": res.LM, "lm_count": res.LMCount,
			"overtime": res.Overtime, "overtime_count": res.OvertimeCount,
		})
		updated++
	}
	return updated, skipped
}

// ─── POST /attendance/prepare/hitung-uang-lembur (stage 2) ──────────

type overtimeHelperResult struct {
	Lembur       float64
	LemburHitung float64
	UMCode       string
	Nominal      float64
	Komponen     map[string]any
}

type earningContext struct {
	EmployeeID      int64
	Date            time.Time
	IsHoliday       bool
	Status          string
	OvertimeMinutes int
	LMMinutes       int
	OvertimeCount   int
	LMCount         int
	HourlyWage      float64
	BaseWage        float64
	Bucket          string
	PositionRules   map[string]map[string]float64
	TechnicianRules map[string]float64
	ExceptionsJKT   []int64
	ExceptionsAllIn []int64
}

func (c earningContext) overtimeHours() float64 {
	return math.Round(float64(c.OvertimeMinutes)/60*100) / 100
}
func (c earningContext) lmHours() float64 { return math.Round(float64(c.LMMinutes)/60*100) / 100 }
func (c earningContext) isSundayOrHoliday() bool {
	return c.Date.Weekday() == time.Sunday || c.IsHoliday
}
func (c earningContext) dayOfWeek() int { return int(c.Date.Weekday()) }
func (c earningContext) day() int       { return int(c.Date.Weekday()) }

func (c earningContext) positionRate(key string) float64 {
	if v, ok := c.PositionRules[c.Bucket][key]; ok {
		return v
	}
	if v, ok := c.PositionRules["ALLIN"][key]; ok {
		return v
	}
	return 0
}

func zeroEarning(status string) overtimeHelperResult {
	return overtimeHelperResult{Komponen: map[string]any{"status": status}}
}

func helperMealJakarta(c earningContext, exceptions []int64) overtimeHelperResult {
	record := zeroEarning(c.Status)
	// Holiday-aware: Sunday or national holiday uses the LM path.
	if c.isSundayOrHoliday() {
		if containsID(exceptions, c.EmployeeID) {
			return record
		}
		if c.lmHours() >= 8 {
			return overtimeHelperResult{Lembur: c.lmHours(), UMCode: "FULL", Nominal: c.positionRate("minggu_full"), Komponen: record.Komponen}
		}
		if c.lmHours() >= 4 {
			return overtimeHelperResult{Lembur: c.lmHours(), UMCode: "HALF", Nominal: c.positionRate("minggu_half"), Komponen: record.Komponen}
		}
		return record
	}
	if c.day() >= 1 && c.day() <= 5 {
		if c.overtimeHours() >= 2 {
			return overtimeHelperResult{Lembur: c.overtimeHours(), UMCode: "UM", Nominal: c.positionRate("weekday"), Komponen: record.Komponen}
		}
		return record
	}
	if c.day() == 6 {
		if containsID(exceptions, c.EmployeeID) {
			return record
		}
		if c.overtimeHours() >= 4 {
			return overtimeHelperResult{Lembur: c.overtimeHours(), UMCode: "FULL", Nominal: c.positionRate("sabtu_full"), Komponen: record.Komponen}
		}
		if c.overtimeHours() >= 2 {
			return overtimeHelperResult{Lembur: c.overtimeHours(), UMCode: "2", Nominal: c.positionRate("sabtu_dua"), Komponen: record.Komponen}
		}
		return record
	}
	return record
}

func helperMealAllIn(c earningContext, exceptions []int64) overtimeHelperResult {
	return helperMealJakarta(c, exceptions)
}

func helperMealTechnician(c earningContext) overtimeHelperResult {
	record := zeroEarning(c.Status)
	if c.isSundayOrHoliday() {
		if c.lmHours() > 0 {
			rate := c.TechnicianRules["holiday"]
			if rate == 0 {
				rate = 200000
			}
			return overtimeHelperResult{Lembur: c.lmHours(), UMCode: "TKN",
				Nominal: math.Round(c.lmHours()*(rate/7)*100) / 100, Komponen: record.Komponen}
		}
		return record
	}
	if c.day() >= 1 && c.day() <= 5 {
		if c.overtimeHours() > 2 {
			rate := c.TechnicianRules["weekday"]
			if rate == 0 {
				rate = 15000
			}
			return overtimeHelperResult{Lembur: c.overtimeHours(), UMCode: "UM", Nominal: rate, Komponen: record.Komponen}
		}
		return record
	}
	if c.day() == 6 {
		if c.overtimeHours() > 0 {
			rate := c.TechnicianRules["saturday"]
			if rate == 0 {
				rate = 100000
			}
			return overtimeHelperResult{Lembur: c.overtimeHours(), UMCode: "TKN",
				Nominal: math.Round(c.overtimeHours()*(rate/7)*100) / 100, Komponen: record.Komponen}
		}
	}
	return record
}

func helperOvertimeMinutes(c earningContext) overtimeHelperResult {
	record := zeroEarning(c.Status)
	if c.isSundayOrHoliday() {
		hitung := math.Round(float64(c.LMCount)/60*100) / 100
		return overtimeHelperResult{Lembur: c.lmHours(), LemburHitung: hitung,
			Nominal: math.Round(hitung*c.HourlyWage*100) / 100, Komponen: record.Komponen}
	}
	hitung := math.Round(float64(c.OvertimeCount)/60*100) / 100
	return overtimeHelperResult{Lembur: c.overtimeHours(), LemburHitung: hitung,
		Nominal: math.Round(hitung*c.HourlyWage*100) / 100, Komponen: record.Komponen}
}

func helperOvertimeFixedRate(c earningContext) overtimeHelperResult {
	record := zeroEarning(c.Status)
	rate := math.Round(c.BaseWage/173*100) / 100
	if c.isSundayOrHoliday() {
		hitung := math.Round(float64(c.LMCount)/60*100) / 100
		return overtimeHelperResult{Lembur: c.lmHours(), LemburHitung: hitung,
			Nominal: math.Round(hitung*rate*100) / 100, Komponen: record.Komponen}
	}
	hitung := math.Round(float64(c.OvertimeCount)/60*100) / 100
	return overtimeHelperResult{Lembur: c.overtimeHours(), LemburHitung: hitung,
		Nominal: math.Round(hitung*rate*100) / 100, Komponen: record.Komponen}
}

func helperSundayOnly(c earningContext) overtimeHelperResult {
	record := zeroEarning(c.Status)
	if !c.isSundayOrHoliday() {
		return record
	}
	hitung := math.Round(float64(c.LMCount)/60*100) / 100
	return overtimeHelperResult{Lembur: c.lmHours(), LemburHitung: hitung,
		Nominal: math.Round(hitung*c.HourlyWage*100) / 100, Komponen: record.Komponen}
}

func helperType(key string) string {
	switch key {
	case "meal_position_jakarta", "meal_position_allin", "meal_technician":
		return "uang_makan"
	case "overtime_minutes", "overtime_minutes_fixed_rate", "overtime_sunday_only":
		return "lembur"
	}
	return "none"
}

func helperExists(key string) bool {
	switch key {
	case "none", "meal_position_jakarta", "meal_position_allin", "meal_technician",
		"overtime_minutes", "overtime_minutes_fixed_rate", "overtime_sunday_only":
		return true
	}
	return false
}

func applyHelper(key string, c earningContext) overtimeHelperResult {
	switch key {
	case "meal_position_jakarta":
		return helperMealJakarta(c, c.ExceptionsJKT)
	case "meal_position_allin":
		return helperMealJakarta(c, c.ExceptionsAllIn)
	case "meal_technician":
		return helperMealTechnician(c)
	case "overtime_minutes":
		return helperOvertimeMinutes(c)
	case "overtime_minutes_fixed_rate":
		return helperOvertimeFixedRate(c)
	case "overtime_sunday_only":
		return helperSundayOnly(c)
	}
	return zeroEarning(c.Status)
}

func (h *handler) prepareHitungUangLembur(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	wb := int64(toInt(body["work_base_id"]))
	periodID := int64(toInt(body["period_id"]))
	errors := map[string][]string{}
	if wb == 0 {
		errors["work_base_id"] = []string{"The work base id field is required."}
	}
	if periodID == 0 {
		errors["period_id"] = []string{"The period id field is required."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	result := h.generateEmployeeOvertime(periodID, pb.Start, pb.End, wb, currentUserID(r))
	httpx.JSON(w, http.StatusOK, result)
}

func (h *handler) generateEmployeeOvertime(periodID int64, periodStart, periodEnd string, workBaseID int64, uid int64) map[string]any {
	startT, _ := parseDate(periodStart)
	endT, _ := parseDate(periodEnd)
	todayT, _ := parseDate(today())
	if endT.After(todayT) {
		endT = todayT
	}
	dates := []string{}
	for d := startT; !d.After(endT); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d.Format(dateLayout))
	}

	memberIDs := h.employeeIDsInPeriodMembership(periodID, workBaseID)
	emps := h.employeesByIDs(memberIDs)
	names := make([]employeeRow, 0, len(emps))
	for _, e := range emps {
		names = append(names, e)
	}
	sort.Slice(names, func(i, j int) bool { return names[i].Name < names[j].Name })

	policy := h.loadOvertimePolicy()
	positionRules := policy.positionRules()
	technicianRules := policy.technicianRules()
	exceptionsJKT, exceptionsAllIn := policy.exceptions()
	groupLabel := policy.groupLabel()

	groupCodes := h.groupCodesForLabel(memberIDs, groupLabel)
	prepares := map[string][]prepareRow{}
	rosters := map[string][]rosterRow{}
	payRecords := map[int64]map[string]float64{}
	existingInsentif := map[string]float64{}

	if len(memberIDs) > 0 {
		var rows []prepareRow
		h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
			WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL`,
			memberIDs, periodStart, onlyIfEmpty(dates, dateOf(endT))).Scan(&rows)
		for _, p := range rows {
			prepares[strconv.FormatInt(p.EmployeeID, 10)+"|"+p.Date] = append(prepares[strconv.FormatInt(p.EmployeeID, 10)+"|"+p.Date], p)
		}
		rs := h.rostersInRange(memberIDs, periodStart, dateOf(endT))
		for _, r := range rs {
			rosters[strconv.FormatInt(r.EmployeeID, 10)+"|"+r.Date] = append(rosters[strconv.FormatInt(r.EmployeeID, 10)+"|"+r.Date], r)
		}

		var prs []struct {
			EmployeeID int64   `gorm:"column:employee_id"`
			GajiPokok  float64 `gorm:"column:gaji_pokok"`
			TjMasa     float64 `gorm:"column:tj_masa_kerja"`
			Tunjangan  float64 `gorm:"column:tunjangan"`
		}
		h.deps.DB.Raw(`SELECT employee_id, gaji_pokok, tj_masa_kerja, tunjangan
			FROM pay_records WHERE pay_period_id = ? AND employee_id IN ? AND deleted_at IS NULL`,
			periodID, memberIDs).Scan(&prs)
		for _, pr := range prs {
			payRecords[pr.EmployeeID] = map[string]float64{
				"gaji": pr.GajiPokok, "tj": pr.TjMasa, "tunjangan": pr.Tunjangan,
			}
		}

		var existing []struct {
			EmployeeID int64   `gorm:"column:employee_id"`
			Date       string  `gorm:"column:date"`
			Insentif   float64 `gorm:"column:insentif"`
		}
		h.deps.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date, insentif
			FROM employee_overtime WHERE pay_periode_id = ? AND employee_id IN ? AND deleted_at IS NULL`,
			periodID, memberIDs).Scan(&existing)
		for _, row := range existing {
			existingInsentif[strconv.FormatInt(row.EmployeeID, 10)+"|"+row.Date] = row.Insentif
		}
	}

	inserts := []map[string]any{}
	byRule := map[string]int{}
	for _, key := range []string{"none", "meal_position_jakarta", "meal_position_allin", "meal_technician",
		"overtime_minutes", "overtime_minutes_fixed_rate", "overtime_sunday_only"} {
		byRule[key] = 0
	}

	now := time.Now()
	for _, emp := range names {
		code := groupCodes[emp.ID]
		groupCode := (*string)(nil)
		if code != "" {
			groupCode = &code
		}
		requestedKey := policy.helperKeyFor(groupCode)
		effectiveKey := requestedKey
		if !helperExists(effectiveKey) {
			effectiveKey = "none"
		}
		byRule[effectiveKey]++

		bucket := policy.bucketFor(emp.ID)
		parts := payRecords[emp.ID]
		var gaji, tj, tunjangan float64
		if parts != nil {
			gaji, tj, tunjangan = parts["gaji"], parts["tj"], parts["tunjangan"]
		} else {
			gaji, tj, tunjangan = h.salaryParts(emp.ID, periodEnd)
		}
		hourlyWage := 0.0
		if gaji+tj+tunjangan > 0 {
			hourlyWage = math.Round((gaji+tj+tunjangan)/173*100) / 100
		}
		rates := map[string]any{}
		if helperType(effectiveKey) == "uang_makan" {
			if effectiveKey == "meal_technician" {
				rates = mapAnyFloat(technicianRules)
			} else if r, ok := positionRules[bucket]; ok {
				rates = mapAnyFloat(r)
			} else {
				rates = mapAnyFloat(positionRules["ALLIN"])
			}
		}

		for _, date := range dates {
			empKey := strconv.FormatInt(emp.ID, 10) + "|" + date
			p := pickPrepare(prepares[empKey])
			roster := pickRoster(rosters[empKey])
			status := "-"
			otMinutes, lmMinutes, otCount, lmCount := 0, 0, 0, 0
			if p != nil {
				status = p.Status
				otMinutes, lmMinutes, otCount, lmCount = p.Overtime, p.LM, p.OvertimeCount, p.LMCount
			}
			isHoliday := false
			if roster != nil {
				isHoliday = roster.IsHoliday
			}
			t, _ := parseDate(date)
			ctx := earningContext{
				EmployeeID: emp.ID, Date: t, IsHoliday: isHoliday, Status: status,
				OvertimeMinutes: otMinutes, LMMinutes: lmMinutes, OvertimeCount: otCount, LMCount: lmCount,
				HourlyWage: hourlyWage, BaseWage: gaji, Bucket: bucket,
				PositionRules: positionRules, TechnicianRules: technicianRules,
				ExceptionsJKT: exceptionsJKT, ExceptionsAllIn: exceptionsAllIn,
			}
			row := applyHelper(effectiveKey, ctx)
			if row.Lembur == 0 && row.UMCode == "" && row.Nominal == 0 && status == "-" {
				continue
			}
			komponen := map[string]any{}
			for k, v := range row.Komponen {
				komponen[k] = v
			}
			komponen["status"] = status
			komponen["group_code"] = code
			komponen["helper"] = effectiveKey
			komponen["bucket"] = bucket
			komponen["rates"] = rates
			if effectiveKey != requestedKey {
				komponen["helper_requested"] = requestedKey
			}
			inserts = append(inserts, map[string]any{
				"uuid": randomUUID(), "autolog_id": nil, "employee_id": emp.ID,
				"pay_periode_id": periodID, "date": date,
				"lembur": row.Lembur, "lembur_hitung": row.LemburHitung,
				"um_code": nullableText(row.UMCode), "nominal": row.Nominal,
				"insentif":   existingInsentif[empKey],
				"komponen":   jsonObjectBytes(komponen),
				"created_by": nullableID(uid), "updated_by": nullableID(uid),
				"created_at": now, "updated_at": now,
			})
		}
	}

	tx := h.deps.DB.Begin()
	if len(memberIDs) > 0 {
		tx.Exec(`DELETE FROM employee_overtime WHERE pay_periode_id = ? AND employee_id IN ?`,
			periodID, memberIDs)
	}
	for _, row := range inserts {
		tx.Exec(`INSERT INTO employee_overtime
			(uuid, autolog_id, employee_id, pay_periode_id, date, lembur, lembur_hitung,
			 um_code, nominal, insentif, komponen, created_by, updated_by, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			row["uuid"], row["autolog_id"], row["employee_id"], row["pay_periode_id"], row["date"],
			row["lembur"], row["lembur_hitung"], row["um_code"], row["nominal"], row["insentif"],
			row["komponen"], row["created_by"], row["updated_by"], row["created_at"], row["updated_at"])
	}
	tx.Commit()

	periodName := h.periodName(periodID)
	message := sprintf("Hitung uang makan & lembur %s selesai untuk %d karyawan (%d baris).",
		periodName, len(memberIDs), len(inserts))
	if len(memberIDs) == 0 {
		message += " Buku ini belum punya anggota Karyawan Periode pada periode tersebut."
	}
	return map[string]any{
		"success": true, "period_id": periodID, "work_base_id": workBaseID,
		"employees": len(memberIDs), "by_rule": byRule, "total_rows": len(inserts), "message": message,
	}
}

func mapAnyFloat(in map[string]float64) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

func nullableText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func pickPrepare(rows []prepareRow) *prepareRow {
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

func onlyIfEmpty(_ []string, fallback string) string { return fallback }

func (h *handler) groupCodesForLabel(employeeIDs []int64, label string) map[int64]string {
	out := map[int64]string{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []struct {
		ID         int64  `gorm:"column:id"`
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
	}
	h.deps.DB.Raw(`SELECT gm.id, gm.employee_id, g.code FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE gm.deleted_at IS NULL AND g.group_label = ? AND gm.employee_id IN ?
		ORDER BY gm.id`, label, employeeIDs).Scan(&rows)
	for _, row := range rows {
		out[row.EmployeeID] = row.Code
	}
	return out
}

func (h *handler) salaryParts(employeeID int64, periodEnd string) (float64, float64, float64) {
	var row struct {
		GajiPokok   float64 `gorm:"column:gaji_pokok"`
		TjMasaKerja float64 `gorm:"column:tunjangan_masa_kerja"`
		Tunjangan   float64 `gorm:"column:tunjangan"`
	}
	err := h.deps.DB.Raw(`SELECT gaji_pokok, tunjangan_masa_kerja, tunjangan
		FROM employee_salaries WHERE employee_id = ? AND deleted_at IS NULL
		  AND effective_date <= ? ORDER BY effective_date DESC, id DESC LIMIT 1`,
		employeeID, periodEnd).Scan(&row).Error
	if err != nil {
		return 0, 0, 0
	}
	return row.GajiPokok, row.TjMasaKerja, row.Tunjangan
}

// ─── Overtime summary / navigation ──────────────────────────────────

func (h *handler) prepareOvertimeSummary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	wb, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	if wb == 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	startDate := q.Get("start_date")
	if startDate == "" {
		startDate = monthStart()
	}
	endDate := q.Get("end_date")
	if endDate == "" {
		endDate = monthEnd()
	}
	search := strings.TrimSpace(q.Get("search"))
	perPage := intQuery(r, "per_page", 20)
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 200 {
		perPage = 200
	}
	page := intQuery(r, "page", 1)
	if page < 1 {
		page = 1
	}
	var periodID int64
	if v := q.Get("period_id"); v != "" {
		periodID, _ = strconv.ParseInt(v, 10, 64)
	}

	baseIDs := h.employeeIDsInWorkBasePeriod(wb, startDate, endDate)
	baseIDs = intersectIDs(baseIDs, h.employeeIDsInPeriodMembershipRange(startDate, endDate, wb))

	where := []string{"e.deleted_at IS NULL"}
	args := []any{}
	if len(baseIDs) == 0 {
		where = append(where, "1=0")
	} else {
		where = append(where, "e.id IN ?")
		args = append(args, baseIDs)
	}
	if search != "" {
		where = append(where, "(e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ? OR e.nik LIKE ?)")
		s := "%" + search + "%"
		args = append(args, s, s, s, s)
	}
	label, groupCodes := overtimeGroupParams(r)
	if clause, groupArgs := overtimeGroupFilter("e.id", label, groupCodes); clause != "" {
		where = append(where, clause)
		args = append(args, groupArgs...)
	}
	base := "FROM employees e WHERE " + strings.Join(where, " AND ")

	var total int64
	h.deps.DB.Raw("SELECT COUNT(*) "+base, args...).Scan(&total)

	var employees []employeeRow
	listArgs := append(append([]any{}, args...), perPage, (page-1)*perPage)
	h.deps.DB.Raw("SELECT e.id, e.name, e.nip, e.employee_code, e.no_urut "+base+
		" ORDER BY e.employee_code LIMIT ? OFFSET ?", listArgs...).Scan(&employees)

	empIDs := []int64{}
	for _, e := range employees {
		empIDs = append(empIDs, e.ID)
	}
	histories := h.workHistoriesFor(empIDs, startDate, endDate)

	type agg struct{ hadir, lm, lmCount, overtime, overtimeCount int }
	aggs := map[int64]*agg{}
	if len(empIDs) > 0 {
		var rows []struct {
			EmployeeID    int64  `gorm:"column:employee_id"`
			Status        string `gorm:"column:status"`
			LM            int    `gorm:"column:lm"`
			LMCount       int    `gorm:"column:lm_count"`
			Overtime      int    `gorm:"column:overtime"`
			OvertimeCount int    `gorm:"column:overtime_count"`
		}
		h.deps.DB.Raw(`SELECT employee_id, status, lm, lm_count, overtime, overtime_count
			FROM att_prepares WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL`,
			empIDs, startDate, endDate).Scan(&rows)
		for _, row := range rows {
			if aggs[row.EmployeeID] == nil {
				aggs[row.EmployeeID] = &agg{}
			}
			a := aggs[row.EmployeeID]
			if row.Status == "hadir" || row.Status == "lembur" {
				a.hadir++
			}
			a.lm += row.LM
			a.lmCount += row.LMCount
			a.overtime += row.Overtime
			a.overtimeCount += row.OvertimeCount
		}
	}

	var hasStage1 any = nil
	if periodID > 0 {
		hasStage1 = false
		if len(baseIDs) > 0 {
			var n int64
			h.deps.DB.Raw(`SELECT COUNT(*) FROM att_prepares WHERE employee_id IN ?
				AND date >= ? AND date <= ? AND deleted_at IS NULL
				AND (overtime > 0 OR lm > 0 OR overtime_count > 0 OR lm_count > 0)`,
				baseIDs, startDate, endDate).Scan(&n)
			hasStage1 = n > 0
		}
	}

	uangMakanTotals := map[int64]float64{}
	lemburNominalTotals := map[int64]float64{}
	if periodID > 0 && len(empIDs) > 0 {
		var rows []struct {
			EmployeeID int64   `gorm:"column:employee_id"`
			Nominal    float64 `gorm:"column:nominal"`
			Komponen   []byte  `gorm:"column:komponen"`
		}
		h.deps.DB.Raw(`SELECT employee_id, nominal, komponen FROM employee_overtime
			WHERE pay_periode_id = ? AND employee_id IN ? AND deleted_at IS NULL`,
			periodID, empIDs).Scan(&rows)
		for _, row := range rows {
			komp := jsonBytesToMap(row.Komponen)
			helperKey := toString(komp["helper"])
			switch helperType(helperKey) {
			case "uang_makan":
				uangMakanTotals[row.EmployeeID] += row.Nominal
			case "lembur":
				lemburNominalTotals[row.EmployeeID] += row.Nominal
			}
		}
	}

	data := make([]map[string]any, 0, len(employees))
	for _, e := range employees {
		a := aggs[e.ID]
		if a == nil {
			a = &agg{}
		}
		var dept any
		if wh, ok := histories[e.ID]; ok {
			dept = nullableString(wh.DepartmentName)
		}
		data = append(data, map[string]any{
			"id": e.ID, "employee_code": e.EmployeeCode, "employee_name": e.Name,
			"department":  dept,
			"total_hadir": a.hadir, "lm": a.lm, "total_lm": a.lmCount,
			"lembur_hb": a.overtime, "total_lhb": a.overtimeCount,
			"total_lembur":         a.lmCount + a.overtimeCount,
			"uang_makan_total":     math.Round(uangMakanTotals[e.ID]*100) / 100,
			"lembur_nominal_total": math.Round(lemburNominalTotals[e.ID]*100) / 100,
		})
	}

	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	from, to := 0, 0
	if len(data) > 0 {
		from = (page-1)*perPage + 1
		to = from + len(data) - 1
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": data,
		"meta": httpx.H{
			"current_page": page, "last_page": lastPage, "total": total,
			"from": from, "to": to,
			"links":           httpx.H{"prev": nil, "next": nil},
			"has_stage1_data": hasStage1,
		},
	})
}

func (h *handler) prepareOvertimeNavigation(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	wb, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	startDate := q.Get("start_date")
	endDate := q.Get("end_date")
	if wb == 0 || startDate == "" || endDate == "" {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	employeeID, _ := strconv.ParseInt(q.Get("employee_id"), 10, 64)
	search := strings.TrimSpace(q.Get("search"))

	ids := h.employeeIDsInWorkBasePeriod(wb, startDate, endDate)
	ids = intersectIDs(ids, h.employeeIDsInPeriodMembershipRange(startDate, endDate, wb))

	qry := `SELECT e.id FROM employees e WHERE e.deleted_at IS NULL AND e.id IN ?`
	args := []any{ids}
	if len(ids) == 0 {
		qry = `SELECT e.id FROM employees e WHERE 1=0`
		args = []any{}
	}
	if search != "" {
		qry += ` AND (e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ? OR e.nik LIKE ?)`
		s := "%" + search + "%"
		args = append(args, s, s, s, s)
	}
	qry += ` ORDER BY e.employee_code`
	var ordered []int64
	h.deps.DB.Raw(qry, args...).Scan(&ordered)

	var prevID, nextID any
	for i, id := range ordered {
		if id == employeeID {
			if i > 0 {
				prevID = ordered[i-1]
			}
			if i < len(ordered)-1 {
				nextID = ordered[i+1]
			}
			break
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"prev_id": prevID, "next_id": nextID})
}
