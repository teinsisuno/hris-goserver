package attendance

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
	"hris/internal/modules/schedule"
)

// ─── Overtime policy (page_settings) ─────────────────────────────────

const overtimePolicyPageKey = "admin.attendance.overtime-calculation"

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
	if record, ok, err := h.pages.Get(overtimePolicyPageKey); err == nil && ok {
		raw = record.Settings
	}
	return &overtimePolicy{raw: mergeSettings(overtimePolicyDefaults(), jsonBytesToMap(raw))}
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
		h: h, policy: h.loadOvertimePolicy(), setting: h.pageConfig("hitung-lembur-engine"),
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
	refs, err := e.h.schedule.WorkPatterns([]int64{*id})
	if err != nil {
		return nil
	}
	ref, ok := refs[*id]
	if !ok {
		return nil
	}
	wp := wpatternFromRef(ref)
	e.wpCache[*id] = wp
	return &wp
}

func wpatternFromRef(ref schedule.WorkPatternRef) wpattern {
	return wpattern{
		ID:           ref.ID,
		WorkDayHours: nullInt64Ptr(ref.WorkDayHours),
		HalfDayHours: nullInt64Ptr(ref.HalfDayHours),
		EmployeeType: nullStringPtr(ref.EmployeeType),
		Code:         nullStringPtr(ref.Code),
		SatType:      nullStringPtr(ref.SatType),
	}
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

// overtimeRounding resolves rounding for the Hitung Lembur job. A page
// tolerance T wins over Calculator Configs: roundUpInterval rounds up when
// the remainder is within threshold minutes of the next interval, so T maps
// to threshold T-1. Zero tolerance keeps the legacy fallback.
func overtimeRounding(general, setting map[string]any, cfg calculatorConfig) (interval, threshold int) {
	if tol := toInt(general["rounding_tolerance_minutes"]); tol > 0 {
		return 30, tol - 1
	}
	return roundingValue(setting, cfg, "rounding_interval", 30),
		roundingValue(setting, cfg, "rounding_threshold", 5)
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

// sundayMultiplier returns the Sunday/lembur-minggu multiplier for lmMinutes:
// lm > 10 jam → max(0, (lmMinutes-120)*2); selain itu max(0, (lmMinutes-60)*2).
func sundayMultiplier(lmMinutes int) int {
	deduction := 60
	if lmMinutes > 10*60 {
		deduction = 2 * 60
	}
	if lmMinutes <= deduction {
		return 0
	}
	return (lmMinutes - deduction) * 2
}

// workdayMultiplier resolves the weekday overtime multiplier: first from
// overtime_rules, falling back to 1.5x for the first 60 minutes and 2x after.
func (e *overtimeEngine) workdayMultiplier(minutes int, wpID *int64, isSaturday bool) int {
	if minutes <= 0 {
		return 0
	}
	if v := e.multiplyFromRule(minutes, false, 0, wpID, isSaturday); v != nil {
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
	return calculateManualWithEngine(h.newOvertimeEngine(), minutes, wpID, isHoliday, isSunday, isSaturday, patternType)
}

// calculateManualWithEngine is calculateManual with a caller-owned engine so
// batch jobs do not load the engine config for every row.
func calculateManualWithEngine(e *overtimeEngine, minutes int, wpID *int64, isHoliday, isSunday, isSaturday bool, patternType string) calcResult {
	isLmDay := false
	if patternType == "SHIFT" {
		isLmDay = isHoliday
	} else {
		isLmDay = isHoliday || isSunday
	}
	if isLmDay {
		// LM count dalam menit berbobot: LM > 10 jam → (LM − 2 jam) × 2;
		// selain itu (LM − 1 jam) × 2
		// (contoh: LM 8 jam → 480 menit → (480−60)×2 = 840 menit = 14 jam).
		return calcResult{LM: minutes, LMCount: sundayMultiplier(minutes)}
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
	validationErrors := map[string][]string{}
	if startDate == "" {
		validationErrors["start_date"] = []string{"The start date field is required."}
	}
	if endDate == "" || endDate < startDate {
		validationErrors["end_date"] = []string{"The end date field must be a date after or equal to start date."}
	}
	if wb == 0 {
		validationErrors["work_base_id"] = []string{"The work base id field is required."}
	}
	// period_id opsional: bila dikirim, karyawan dibatasi anggota Karyawan
	// Periode untuk periode × work base itu. Tanpa period_id perilaku lama.
	var periodID int64
	if raw := strings.TrimSpace(toString(body["period_id"])); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 || h.periodBounds(n) == nil {
			validationErrors["period_id"] = []string{"The selected period id is invalid."}
		} else {
			periodID = n
		}
	}
	if len(validationErrors) > 0 {
		httpx.Validation(w, validationErrors)
		return
	}

	ids, err := h.hitungLemburEmployeeIDs(periodID, wb, startDate, endDate)
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{
			"success": false,
			"message": "Gagal memuat karyawan periode.",
		})
		return
	}
	total := h.countHitungLemburPrepares(ids, startDate, endDate)
	jobID, err := h.startJob(jobTypeHitungLembur, wb, periodID, startDate, endDate, total)
	if errors.Is(err, errDuplicateJob) {
		httpx.JSON(w, http.StatusConflict, httpx.H{
			"success": false,
			"message": "Job hitung lembur untuk rentang ini masih berjalan. Coba lagi.",
		})
		return
	}
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{
			"success": false,
			"message": "Gagal memulai job hitung lembur.",
		})
		return
	}

	go h.runHitungLemburJob(jobID, startDate, endDate, wb, periodID)
	httpx.JSON(w, http.StatusAccepted, httpx.H{
		"success": true, "job_id": jobID, "message": "Hitung lembur dijadwalkan.",
	})
}

// ─── POST /attendance/prepare/hitung-uang-lembur (stage 2) ──────────

func (h *handler) prepareHitungUangLembur(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	wb := int64(toInt(body["work_base_id"]))
	periodID := int64(toInt(body["period_id"]))
	validationErrors := map[string][]string{}
	if wb == 0 {
		validationErrors["work_base_id"] = []string{"The work base id field is required."}
	}
	if periodID == 0 {
		validationErrors["period_id"] = []string{"The period id field is required."}
	}
	if len(validationErrors) > 0 {
		httpx.Validation(w, validationErrors)
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"period_id": {"The selected period id is invalid."}})
		return
	}
	// Preflight the UM-OV config before starting a destructive job: an empty
	// config would replace the whole period with zero rows.
	rc, err := h.loadRuleConfigStrict()
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{
			"success": false,
			"message": "Gagal membaca konfigurasi UM-OV.",
		})
		return
	}
	if len(rc.UmOv) == 0 {
		httpx.Validation(w, map[string][]string{"config": {
			"Tab UM-OV belum berisi baris group untuk label sumber. Isi Tab UM-OV terlebih dahulu.",
		}})
		return
	}
	effectiveEnd := pb.End
	if todayStr := today(); todayStr < effectiveEnd {
		effectiveEnd = todayStr
	}
	members := h.employeeIDsInPeriodMembership(periodID, wb)
	jobID, err := h.startJob(jobTypeHitungUang, wb, periodID, pb.Start, pb.End, len(members))
	if errors.Is(err, errDuplicateJob) {
		httpx.JSON(w, http.StatusConflict, httpx.H{
			"success": false,
			"message": "Job hitung uang makan & lembur untuk periode ini masih berjalan. Coba lagi.",
		})
		return
	}
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{
			"success": false,
			"message": "Gagal memulai job hitung uang makan & lembur.",
		})
		return
	}

	go h.runHitungUangJob(jobID, periodID, wb, currentUserID(r), pb.Start, effectiveEnd, pb.End)
	httpx.JSON(w, http.StatusAccepted, httpx.H{
		"success": true, "job_id": jobID, "message": "Hitung uang makan & lembur dijadwalkan.",
	})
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

// groupCodesForLabelStrict is the error-returning variant used by the
// destructive jobs.
func (h *handler) groupCodesForLabelStrict(employeeIDs []int64, label string) (map[int64]string, error) {
	out := map[int64]string{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		ID         int64  `gorm:"column:id"`
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
	}
	if err := h.deps.DB.Raw(`SELECT gm.id, gm.employee_id, g.code FROM employee_group_members gm
		JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
		WHERE gm.deleted_at IS NULL AND g.group_label = ? AND gm.employee_id IN ?
		ORDER BY gm.id`, label, employeeIDs).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.EmployeeID] = row.Code
	}
	return out, nil
}

// helperType classifies the legacy komponen.helper key written by older rows so
// the summary can split uang makan and lembur nominal totals.
func helperType(key string) string {
	switch key {
	case "meal_position_jakarta", "meal_position_allin", "meal_technician":
		return "uang_makan"
	case "overtime_minutes", "overtime_minutes_fixed_rate", "overtime_sunday_only":
		return "lembur"
	}
	return "none"
}

// moneyClass classifies an employee_overtime komponen map for the summary.
// New rows carry a template; older rows carry only a legacy helper key, which
// remains the fallback. Unknown or tidak_dihitung templates contribute nothing.
func moneyClass(komp map[string]any) string {
	if template := strings.TrimSpace(toString(komp["template"])); template != "" {
		switch {
		case strings.HasPrefix(template, "umakan_"):
			return "uang_makan"
		case strings.HasPrefix(template, "ulembur_"):
			return "lembur"
		}
		return "none"
	}
	return helperType(toString(komp["helper"]))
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
	periodID, ok := h.queryPeriodID(w, q.Get("period_id"))
	if !ok {
		return
	}

	baseIDs, err := h.overtimeEmployeeIDs(periodID, wb, startDate, endDate)
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{
			"success": false,
			"message": "Gagal memuat karyawan periode.",
		})
		return
	}

	label, groupCodes := overtimeGroupParams(r)
	listIDs, groupClause, groupArgs := h.applyOvertimeGroupFilter(baseIDs, periodID, wb, label, groupCodes)

	where := []string{"e.deleted_at IS NULL"}
	args := []any{}
	if len(listIDs) == 0 {
		where = append(where, "1=0")
	} else {
		where = append(where, "e.id IN ?")
		args = append(args, listIDs)
	}
	if search != "" {
		where = append(where, "(e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ? OR e.nik LIKE ?)")
		s := "%" + search + "%"
		args = append(args, s, s, s, s)
	}
	if groupClause != "" {
		where = append(where, groupClause)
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

	hadirCalc := h.newOvertimeHadirCalc(periodID, startDate, endDate)
	type agg struct {
		hadir, lm, lmCount, overtime, overtimeCount int
		hadirSums                                   overtimeHadirSums
	}
	aggs := map[int64]*agg{}
	if len(empIDs) > 0 {
		var rows []struct {
			EmployeeID    int64   `gorm:"column:employee_id"`
			Date          string  `gorm:"column:date"`
			Status        string  `gorm:"column:status"`
			HariKerja     float64 `gorm:"column:hari_kerja"`
			LM            int     `gorm:"column:lm"`
			LMCount       int     `gorm:"column:lm_count"`
			Overtime      int     `gorm:"column:overtime"`
			OvertimeCount int     `gorm:"column:overtime_count"`
		}
		h.deps.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date, status, hari_kerja,
			lm, lm_count, overtime, overtime_count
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
			if hadirCalc.inRange(row.Date) {
				a.hadirSums.add(row.HariKerja)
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
			switch moneyClass(komp) {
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
			"total_hadir": hadirCalc.total(a.hadirSums, a.hadir), "lm": a.lm, "total_lm": a.lmCount,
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

	periodID, ok := h.queryPeriodID(w, q.Get("period_id"))
	if !ok {
		return
	}
	ids, err := h.overtimeEmployeeIDs(periodID, wb, startDate, endDate)
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{
			"success": false,
			"message": "Gagal memuat karyawan periode.",
		})
		return
	}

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
