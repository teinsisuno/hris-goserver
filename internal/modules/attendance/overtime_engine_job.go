package attendance

import (
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	payrollread "hris/internal/modules/payroll/readservice"
)

// hitungLemburBeforeCommit is a test seam. In production it is nil. When set,
// it runs inside the job transaction after all row updates and before commit;
// a returned error rolls the transaction back and marks the job failed.
var hitungLemburBeforeCommit func() error

// prepareUpdate is one att_prepares row's computed overtime values.
type prepareUpdate struct {
	ID            int64
	LateMinutes   int
	LM            int
	LMCount       int
	Overtime      int
	OvertimeCount int
}

// countHitungLemburPrepares counts the rows runHitungLemburJob will load. It
// uses exactly the same filters so the job's initial total matches its rows.
func (h *handler) countHitungLemburPrepares(employeeIDs []int64, startDate, endDate string) int {
	if len(employeeIDs) == 0 {
		return 0
	}
	var n int64
	h.deps.DB.Raw(`SELECT COUNT(*) FROM att_prepares
		WHERE date >= ? AND date <= ? AND is_locked = 0 AND deleted_at IS NULL
		  AND check_in IS NOT NULL AND check_out IS NOT NULL
		  AND employee_id IN ?`, startDate, endDate, employeeIDs).Scan(&n)
	return int(n)
}

// hitungLemburDayKind classifies a calendar day following spec §15.1: holiday
// first, then Sunday, then Saturday, otherwise a normal workday.
func hitungLemburDayKind(date string, roster *rosterRow, holidays map[string]bool) timeDayKind {
	if holidays[date] || (roster != nil && roster.IsHoliday) {
		return dayHoliday
	}
	if isSundayStr(date) || (roster != nil && roster.IsSun) {
		return daySunday
	}
	if isSaturdayStr(date) || (roster != nil && roster.IsSat) {
		return daySaturday
	}
	return dayWorkday
}

// hitungLemburMinutes returns the work-day and half-day minutes for a pattern.
// A pattern's own hours win; otherwise the calculator config is used.
func hitungLemburMinutes(engine *overtimeEngine, wpID *int64) (workDay, halfDay int) {
	cfg := engine.config(wpID)
	workDay, halfDay = cfg.NormalMinutes, cfg.SaturdayMinutes
	if wp := engine.workPattern(wpID); wp != nil {
		if wp.WorkDayHours.Valid {
			workDay = int(wp.WorkDayHours.Int64) * 60
		}
		if wp.HalfDayHours.Valid {
			halfDay = int(wp.HalfDayHours.Int64) * 60
		}
	}
	return workDay, halfDay
}

// hitungLemburMaxMinutes reads the General maks_lembur cap for a day kind.
// Zero means no cap.
func hitungLemburMaxMinutes(maxByDay map[string]any, day timeDayKind) int {
	key := "workday"
	switch day {
	case daySaturday:
		key = "saturday"
	case daySunday, dayHoliday:
		key = "sunday_holiday"
	}
	return toInt(maxByDay[key])
}

// hitungLemburEffectiveMax returns the cap for a day. Employees marked exempt
// get no cap on Sunday/holiday; every other day keeps its configured cap.
func hitungLemburEffectiveMax(maxByDay map[string]any, day timeDayKind, exempt bool) int {
	if exempt && (day == daySunday || day == dayHoliday) {
		return 0
	}
	return hitungLemburMaxMinutes(maxByDay, day)
}

// hitungLemburScheduleIn parses roster.workStart() onto the row date.
func hitungLemburScheduleIn(roster *rosterRow, date string) *time.Time {
	if roster == nil {
		return nil
	}
	start := roster.workStart()
	if start == nil {
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+*start, time.Local)
	if err != nil {
		return nil
	}
	return &t
}

// runHitungLemburJob computes every prepare row in memory and writes the result
// in one transaction. It is started in a goroutine by prepareHitungLembur and
// invoked synchronously by the DB tests. periodID > 0 narrows the employee
// scope to that period's Karyawan Periode members.
func (h *handler) runHitungLemburJob(jobID, startDate, endDate string, workBaseID, periodID int64) {
	var tx *gorm.DB
	defer func() {
		if rec := recover(); rec != nil {
			if tx != nil {
				tx.Rollback()
			}
			h.finishJob(jobID, "failed", sprintf("Hitung lembur gagal: %v", rec))
		}
	}()

	ids, err := h.hitungLemburEmployeeIDs(periodID, workBaseID, startDate, endDate)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	var prepares []prepareRow
	if len(ids) > 0 {
		if err := h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
			WHERE date >= ? AND date <= ? AND is_locked = 0 AND deleted_at IS NULL
			  AND check_in IS NOT NULL AND check_out IS NOT NULL
			  AND employee_id IN ? ORDER BY employee_id, date`, startDate, endDate, ids).Scan(&prepares).Error; err != nil {
			h.finishJob(jobID, "failed", err.Error())
			return
		}
	}

	total := len(prepares)
	h.updateJob(jobID, 0, total, "Menghitung lembur...")

	rosters, err := h.rostersInRangeStrict(ids, startDate, endDate)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	rosterMap := map[string][]rosterRow{}
	for _, r := range rosters {
		key := strconv.FormatInt(r.EmployeeID, 10) + "|" + r.Date
		rosterMap[key] = append(rosterMap[key], r)
	}
	holidays, err := h.holidaySetStrict(startDate, endDate)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	rc, err := h.loadRuleConfigStrict()
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	// Aturan waktu & pembulatan mengikuti Manual Sync (Hitung Waktu Kerja).
	manualCfg, err := h.pageConfigStrict("manual-sync")
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	worktimeCfg := worktimeConfigFromPage(manualCfg)
	groupCodes, err := h.groupCodesForLabelStrict(ids, rc.UmOvLabel)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	leaveCodes := h.leaveCodeSet()
	engine := h.newOvertimeEngine()

	familyCache := map[string]string{}

	updates := make([]prepareUpdate, 0, total)
	skipped := 0
	for i, p := range prepares {
		if (i+1)%25 == 0 {
			h.updateJob(jobID, i+1, total, "Menghitung lembur...")
		}
		if rc.ExcludedEmployees[p.EmployeeID] {
			// Karyawan yang dikecualikan di UM-OV tidak dapat UM maupun
			// lembur: seluruh nilai waktu lembur/LM dinolkan.
			updates = append(updates, prepareUpdate{ID: p.ID})
			skipped++
			continue
		}

		isOff := p.Status == "libur" || p.Status == "off"
		if !isOff && (leaveCodes[strings.ToLower(p.Status)] ||
			p.Status == "cuti" || p.Status == "izin" || p.Status == "sakit") {
			skipped++
			continue
		}
		if !p.CheckIn.Valid || !p.CheckOut.Valid {
			skipped++
			continue
		}
		key := strconv.FormatInt(p.EmployeeID, 10) + "|" + p.Date
		roster := pickRoster(rosterMap[key])
		if roster == nil {
			skipped++
			continue
		}
		scheduleIn := hitungLemburScheduleIn(roster, p.Date)

		day := hitungLemburDayKind(p.Date, roster, holidays)
		var wpID *int64
		if roster.WorkPatternID.Valid {
			v := roster.WorkPatternID.Int64
			wpID = &v
		}
		patternType := roster.pattern()
		external := roster.external()
		family, ok := familyCache[external]
		if !ok {
			family = h.shiftFamily(external)
			familyCache[external] = family
		}

		// Jam kerja standar mengikuti Manual Sync: work_day_hours pola (default
		// 480 menit), dan Sabtu memakai half_day_hours hanya bila sat_type half.
		workHour := defaultWorkHourMinutes
		if wp := engine.workPattern(wpID); wp != nil {
			if wp.WorkDayHours.Valid && wp.WorkDayHours.Int64 > 0 {
				workHour = int(wp.WorkDayHours.Int64) * 60
			}
			if isSaturdayStr(p.Date) && wp.SatType.Valid &&
				strings.EqualFold(strings.TrimSpace(wp.SatType.String), "half") &&
				wp.HalfDayHours.Valid && wp.HalfDayHours.Int64 > 0 {
				workHour = int(wp.HalfDayHours.Int64) * 60
			}
		}

		isSundayDate := isSundayStr(p.Date)
		isHolidayDate := holidays[p.Date]
		isDayoff := patternType == "OFF" || patternType == "LIBUR"
		if roster.IsDayoff {
			isDayoff = true
		}

		// Waktu lembur dihitung dengan engine Manual Sync (Hitung Waktu Kerja).
		res := computeWorktime(worktimeInput{
			Date:            p.Date,
			CheckIn:         &p.CheckIn.Time,
			CheckOut:        &p.CheckOut.Time,
			ScheduleIn:      scheduleIn,
			WorkHourMinutes: workHour,
			EmployeeType:    patternType,
			Family:          family,
			IsDayoff:        isDayoff,
			IsSunday:        isSundayDate || roster.IsSun,
			IsHoliday:       isHolidayDate || roster.IsHoliday,
		}, worktimeCfg)

		// Pemetaan LM/overtime dan multiplier mengikuti Push Prepare Manual Sync.
		calc := calculateManualWithEngine(engine, res.Overtime, wpID,
			isHolidayDate, isSundayDate, isSaturdayStr(p.Date), patternType)

		update := prepareUpdate{ID: p.ID}
		row, exists := rc.UmOv[groupCodes[p.EmployeeID]]
		if dayAllowed(row, exists, day) {
			update.LateMinutes = lateMinutes(&p.CheckIn.Time, scheduleIn, worktimeCfg.LateTolerance)
			update.LM = calc.LM
			update.LMCount = calc.LMCount
			update.Overtime = calc.Overtime
			update.OvertimeCount = calc.OvertimeCount
		}
		updates = append(updates, update)
	}

	h.updateJob(jobID, total, total, "Menyimpan hasil...")

	tx = h.deps.DB.Begin()
	if tx.Error != nil {
		h.finishJob(jobID, "failed", tx.Error.Error())
		return
	}
	for _, u := range updates {
		if err := tx.Exec(`UPDATE att_prepares
			SET late_minutes = ?, lm = ?, lm_count = ?, overtime = ?, overtime_count = ?
			WHERE id = ?`,
			u.LateMinutes, u.LM, u.LMCount, u.Overtime, u.OvertimeCount, u.ID).Error; err != nil {
			tx.Rollback()
			h.finishJob(jobID, "failed", err.Error())
			return
		}
	}
	if hitungLemburBeforeCommit != nil {
		if err := hitungLemburBeforeCommit(); err != nil {
			tx.Rollback()
			h.finishJob(jobID, "failed", err.Error())
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}

	h.finishJob(jobID, "done",
		sprintf("Hitung lembur selesai. %d record dihitung, %d diskip.", len(updates), skipped))
}

// hitungUangBeforeCommit is a test seam. In production it is nil. When set, it
// runs inside the money job transaction after every insert and before commit; a
// returned error rolls the transaction back and marks the job failed.
var hitungUangBeforeCommit func() error

// hitungUangAfterRead is a test seam. In production it is nil. When set, it
// runs after every read and before the money job opens its transaction or
// deletes any row; a returned error aborts the job and preserves the period.
var hitungUangAfterRead func() error

// hitungUangRow is one employee_overtime row destined for the money job.
type hitungUangRow struct {
	EmployeeID   int64
	Date         string
	Lembur       float64
	LemburHitung float64
	UMCode       string
	Nominal      float64
	Insentif     float64
	Komponen     map[string]any
}

func isWeekendMealDay(day timeDayKind) bool {
	return day == daySaturday || day == daySunday || day == dayHoliday
}

func isMealMoneyTemplate(template string) bool {
	return template == moneyTemplateUmakanGeneral || template == moneyTemplateUmakanTeknisi
}

// hitungUangSalary is the employee_salaries slice the money job needs.
type hitungUangSalary struct {
	GajiPokok   float64
	Tunjangan   float64
	TJMasaKerja float64
	Insentif    float64
}

// toFloatMap converts a config map's numeric values to float64.
func toFloatMap(in map[string]any) map[string]float64 {
	out := make(map[string]float64, len(in))
	for k, v := range in {
		out[k] = toFloat(v)
	}
	return out
}

// loadHitungUangSalaries resolves each employee's salary for the period.
// Employees with active salary components use the same component resolution as
// Payroll (SalaryValuesBatch + PayrollAmounts), so computed components such as
// tunjangan_masa_kerja are included even when employee_salaries stores 0.
// Employees without components fall back to the latest salary row effective at
// periodEnd.
func (h *handler) loadHitungUangSalaries(employeeIDs []int64, periodID int64, periodEnd string) (map[int64]hitungUangSalary, error) {
	out := map[int64]hitungUangSalary{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	if periodID > 0 {
		svc := payrollread.NewReadService(h.deps.DB)
		values, err := svc.SalaryValuesBatch(employeeIDs, periodID)
		if err != nil {
			return nil, err
		}
		meta, err := svc.ComponentMeta(employeeIDs, periodID)
		if err != nil {
			return nil, err
		}
		for _, id := range employeeIDs {
			vals := values[id]
			if len(vals) == 0 {
				continue
			}
			amounts := payrollread.PayrollAmounts(vals, meta[id])
			out[id] = hitungUangSalary{
				GajiPokok:   amounts.GajiPokok,
				Tunjangan:   amounts.Tunjangan,
				TJMasaKerja: amounts.TJMasaKerja,
				Insentif:    resolvedInsentif(vals),
			}
		}
	}
	missing := make([]int64, 0, len(employeeIDs))
	for _, id := range employeeIDs {
		if _, ok := out[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		var rows []struct {
			EmployeeID  int64   `gorm:"column:employee_id"`
			GajiPokok   float64 `gorm:"column:gaji_pokok"`
			Tunjangan   float64 `gorm:"column:tunjangan"`
			TJMasaKerja float64 `gorm:"column:tunjangan_masa_kerja"`
			Insentif    float64 `gorm:"column:insentif"`
		}
		if err := h.deps.DB.Raw(`SELECT s.employee_id, s.gaji_pokok, s.tunjangan,
				s.tunjangan_masa_kerja, s.insentif
			FROM employee_salaries s
			WHERE s.employee_id IN ? AND s.deleted_at IS NULL AND s.effective_date <= ?
			  AND s.id = (
				SELECT s2.id FROM employee_salaries s2
				WHERE s2.employee_id = s.employee_id AND s2.deleted_at IS NULL
				  AND s2.effective_date <= ?
				ORDER BY s2.effective_date DESC, s2.id DESC LIMIT 1
			  )`, missing, periodEnd, periodEnd).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.EmployeeID] = hitungUangSalary{
				GajiPokok:   row.GajiPokok,
				Tunjangan:   row.Tunjangan,
				TJMasaKerja: row.TJMasaKerja,
				Insentif:    row.Insentif,
			}
		}
	}
	if periodID > 0 {
		var members []struct {
			EmployeeID int64   `gorm:"column:employee_id"`
			Insentif   float64 `gorm:"column:manual_insentif"`
		}
		if err := h.deps.DB.Raw(`SELECT employee_id, manual_insentif FROM employee_period_members
			WHERE pay_period_id = ? AND employee_id IN ?`, periodID, employeeIDs).Scan(&members).Error; err != nil {
			return nil, err
		}
		for _, m := range members {
			if m.Insentif <= 0 {
				continue
			}
			if sal, ok := out[m.EmployeeID]; ok {
				sal.Insentif = m.Insentif
				out[m.EmployeeID] = sal
			}
		}
	}
	return out, nil
}

// resolvedInsentif reads the INSENTIF component value resolved by Payroll.
func resolvedInsentif(vals map[string]float64) float64 {
	for k, v := range vals {
		if strings.EqualFold(strings.TrimSpace(k), "INSENTIF") {
			return v
		}
	}
	return 0
}

// runHitungUangJob computes every employee_overtime row in memory and replaces
// the period's rows in one transaction. It is started in a goroutine by
// prepareHitungUangLembur and invoked synchronously by the DB tests.
// periodStart..effectiveEnd is the daily prepare/roster range; periodEnd is the
// real period close used for the salary cutoff and the insentif row.
func (h *handler) runHitungUangJob(jobID string, periodID, workBaseID, uid int64, periodStart, effectiveEnd, periodEnd string) {
	var tx *gorm.DB
	defer func() {
		if rec := recover(); rec != nil {
			if tx != nil {
				tx.Rollback()
			}
			h.finishJob(jobID, "failed", sprintf("Hitung uang makan & lembur gagal: %v", rec))
		}
	}()

	memberIDs, err := h.employeeIDsInPeriodMembershipStrict(periodID, workBaseID)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	total := len(memberIDs)
	h.updateJob(jobID, 0, total, "Menghitung uang makan & lembur...")

	rc, err := h.loadRuleConfigStrict()
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	groupCodes, err := h.groupCodesForLabelStrict(memberIDs, rc.UmOvLabel)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}

	rateCfg, err := h.pageConfigStrict("hitung-lembur-rate-um")
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	rawRates := configMap(rateCfg["rates"])
	ratesByBucket := map[string]map[string]float64{}
	for _, bucket := range []string{"KABAG", "KASHIFT", "ALLIN"} {
		ratesByBucket[bucket] = toFloatMap(configMap(rawRates[bucket]))
	}
	technicianRates := toFloatMap(configMap(rateCfg["technician_rates"]))
	bucketMembers := configMap(rateCfg["bucket_members"])
	kabagIDs := toIntSlice(bucketMembers["KABAG"])
	kashiftIDs := toIntSlice(bucketMembers["KASHIFT"])
	bucketFor := func(employeeID int64) string {
		if containsID(kabagIDs, employeeID) {
			return "KABAG"
		}
		if containsID(kashiftIDs, employeeID) {
			return "KASHIFT"
		}
		return "ALLIN"
	}

	general, err := h.pageConfigStrict("hitung-lembur-general")
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	incentiveLabel := toString(general["incentive_group_label"])
	incentiveCodes, err := h.groupCodesForLabelStrict(memberIDs, incentiveLabel)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	manualCodes := map[string]bool{}
	for _, code := range toStringSlice(configMap(general["incentive_by_label"])[incentiveLabel]) {
		if code = strings.TrimSpace(code); code != "" {
			manualCodes[code] = true
		}
	}

	salaries, err := h.loadHitungUangSalaries(memberIDs, periodID, periodEnd)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}

	preparesByEmployee := map[int64][]prepareRow{}
	if len(memberIDs) > 0 {
		var prepares []prepareRow
		if err := h.deps.DB.Raw(`SELECT `+prepareSelectColumns()+` FROM att_prepares
			WHERE employee_id IN ? AND date >= ? AND date <= ? AND deleted_at IS NULL
			ORDER BY employee_id, date`, memberIDs, periodStart, effectiveEnd).Scan(&prepares).Error; err != nil {
			h.finishJob(jobID, "failed", err.Error())
			return
		}
		for _, p := range prepares {
			preparesByEmployee[p.EmployeeID] = append(preparesByEmployee[p.EmployeeID], p)
		}
	}

	rosters, err := h.rostersInRangeStrict(memberIDs, periodStart, effectiveEnd)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}
	rosterMap := map[string][]rosterRow{}
	for _, r := range rosters {
		key := strconv.FormatInt(r.EmployeeID, 10) + "|" + r.Date
		rosterMap[key] = append(rosterMap[key], r)
	}
	holidays, err := h.holidaySetStrict(periodStart, effectiveEnd)
	if err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}

	rows := []*hitungUangRow{}
	byKey := map[string]*hitungUangRow{}
	templateFor := func(employeeID int64) string {
		if rc.ExcludedEmployees[employeeID] {
			return moneyTemplateTidakDihitung
		}
		if row, ok := rc.UmOv[groupCodes[employeeID]]; ok {
			return row.Template
		}
		return moneyTemplateTidakDihitung
	}

	for i, employeeID := range memberIDs {
		template := templateFor(employeeID)
		bucket := bucketFor(employeeID)
		rates := ratesByBucket[bucket]
		sal := salaries[employeeID]
		var lemburRows []*hitungUangRow

		for _, p := range preparesByEmployee[employeeID] {
			key := strconv.FormatInt(employeeID, 10) + "|" + p.Date
			if _, exists := byKey[key]; exists {
				continue // one row per employee/date: the unique key forbids duplicates
			}
			roster := pickRoster(rosterMap[key])
			day := hitungLemburDayKind(p.Date, roster, holidays)
			calendarDay := day
			rawMinutes := p.Overtime
			switch day {
			case daySunday, dayHoliday:
				rawMinutes = p.LM
			}
			if rc.ExcludedEmployees[employeeID] {
				rawMinutes = 0
			}
			// rule_shift stores Sunday work in the overtime column. When lm is
			// empty, the workday meal entitlement and raw hours are used instead.
			if day == daySunday && p.LM == 0 && p.Overtime > 0 {
				day = dayWorkday
				rawMinutes = p.Overtime
			}

			res := computeDayMoney(moneyInput{
				Template:        template,
				OvertimeMinutes: p.Overtime,
				LMMinutes:       p.LM,
				OvertimeCount:   p.OvertimeCount,
				LMCount:         p.LMCount,
				GajiPokok:       sal.GajiPokok,
				Tunjangan:       sal.Tunjangan,
				TJMasakerja:     sal.TJMasaKerja,
				Rates:           rates,
				TechnicianRates: technicianRates,
				Day:             day,
			})
			if rc.WeekendMealExcludedEmployees[employeeID] &&
				isWeekendMealDay(calendarDay) && isMealMoneyTemplate(template) {
				res.Nominal = 0
				res.UMCode = ""
			}

			row := &hitungUangRow{
				EmployeeID:   employeeID,
				Date:         p.Date,
				Lembur:       float64(rawMinutes) / 60,
				LemburHitung: res.LemburHours,
				UMCode:       res.UMCode,
				Nominal:      res.Nominal,
				Komponen: map[string]any{
					"status":     p.Status,
					"group_code": nullableText(groupCodes[employeeID]),
					"template":   template,
					"bucket":     bucket,
				},
			}
			rows = append(rows, row)
			byKey[key] = row
			if (template == moneyTemplateUlemburGeneral || template == moneyTemplateUlemburSpesifik) && row.Nominal > 0 {
				lemburRows = append(lemburRows, row)
			}
		}
		// Upah lembur per karyawan dibulatkan ke atas ke 100, sama seperti
		// Payroll (ceil100 pada total lembur karyawan).
		applyLemburCeil100(lemburRows)

		if (i+1)%10 == 0 || i+1 == total {
			h.updateJob(jobID, i+1, total, "Menghitung uang makan & lembur...")
		}
	}

	// Insentif: every non-manual employee gets exactly one row dated periodEnd.
	for _, employeeID := range memberIDs {
		if manualCodes[incentiveCodes[employeeID]] {
			continue
		}
		key := strconv.FormatInt(employeeID, 10) + "|" + periodEnd
		if row, ok := byKey[key]; ok {
			row.Insentif = salaries[employeeID].Insentif
			continue
		}
		row := &hitungUangRow{
			EmployeeID: employeeID,
			Date:       periodEnd,
			Insentif:   salaries[employeeID].Insentif,
			Komponen: map[string]any{
				// A neutral status keeps report day-status logic from treating
				// this standalone insentif row as an absent/izin day.
				"status":     "-",
				"kind":       "insentif",
				"group_code": nullableText(groupCodes[employeeID]),
				"template":   templateFor(employeeID),
				"bucket":     bucketFor(employeeID),
			},
		}
		rows = append(rows, row)
		byKey[key] = row
	}

	h.updateJob(jobID, total, total, "Menyimpan hasil...")

	// All reads are done. Any failure from here on must happen before the
	// transaction (and its DELETE) so the period is never replaced with zeroes.
	if hitungUangAfterRead != nil {
		if err := hitungUangAfterRead(); err != nil {
			h.finishJob(jobID, "failed", err.Error())
			return
		}
	}

	tx = h.deps.DB.Begin()
	if tx.Error != nil {
		h.finishJob(jobID, "failed", tx.Error.Error())
		return
	}
	if len(memberIDs) > 0 {
		if err := tx.Exec(`DELETE FROM employee_overtime
			WHERE pay_periode_id = ? AND employee_id IN ?`, periodID, memberIDs).Error; err != nil {
			tx.Rollback()
			h.finishJob(jobID, "failed", err.Error())
			return
		}
	}
	now := time.Now()
	for _, row := range rows {
		err := tx.Exec(`INSERT INTO employee_overtime
			(uuid, autolog_id, employee_id, pay_periode_id, date, lembur, lembur_hitung,
			 um_code, nominal, insentif, komponen, created_by, updated_by, created_at, updated_at)
			VALUES (?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			randomUUID(), row.EmployeeID, periodID, row.Date, row.Lembur, row.LemburHitung,
			nullableText(row.UMCode), row.Nominal, row.Insentif, jsonObjectBytes(row.Komponen),
			nullableID(uid), nullableID(uid), now, now).Error
		if err != nil {
			tx.Rollback()
			h.finishJob(jobID, "failed", err.Error())
			return
		}
	}
	if hitungUangBeforeCommit != nil {
		if err := hitungUangBeforeCommit(); err != nil {
			tx.Rollback()
			h.finishJob(jobID, "failed", err.Error())
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		h.finishJob(jobID, "failed", err.Error())
		return
	}

	h.finishJob(jobID, "done", sprintf(
		"Hitung uang makan & lembur %s selesai untuk %d karyawan (%d baris).",
		h.periodName(periodID), len(memberIDs), len(rows)))
}
