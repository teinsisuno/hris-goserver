package attendance

import (
	"database/sql"
	"time"
)

// ─── Detection windows ──────────────────────────────────────────────

type detectWindow struct{ Start, End string }

func detectionIsOvernight(start, end string) bool { return end <= start }

func detectionRangeForDate(date, start, end string) (time.Time, time.Time) {
	from, _ := time.ParseInLocation("2006-01-02 15:04:05", date+" "+start, time.Local)
	to, _ := time.ParseInLocation("2006-01-02 15:04:05", date+" "+end, time.Local)
	if detectionIsOvernight(start, end) {
		to = to.AddDate(0, 0, 1)
	}
	return from, to
}

// logsWithinWindow keeps only scans inside the configured detection window.
// An overnight window includes the early hours of the next date.
func logsWithinWindow(logs []rawLog, date string, win detectWindow) []rawLog {
	from, to := detectionRangeForDate(date, win.Start, win.End)
	out := []rawLog{}
	for _, log := range logs {
		if !log.ScanDatetime.Before(from) && !log.ScanDatetime.After(to) {
			out = append(out, log)
		}
	}
	return out
}

// nearestWithinWindow picks check-in/check-out from the scans that already
// passed the detection window: IN is nearest to work_hour_start, OUT is the
// nearest scan after IN to work_hour_end (next day for an overnight shift).
func nearestWithinWindow(logs []rawLog, shift *rosterRow, date string, win detectWindow) (*time.Time, *time.Time) {
	if shift == nil || len(logs) == 0 {
		return nil, nil
	}
	workStart := shift.workStart()
	workEnd := shift.workEnd()
	if workStart == nil || workEnd == nil {
		return nil, nil
	}
	candidates := logsWithinWindow(logs, date, win)
	if len(candidates) == 0 {
		return nil, nil
	}
	targetIn, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+*workStart, time.Local)
	if err != nil {
		return nil, nil
	}
	targetOut, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+*workEnd, time.Local)
	if err != nil {
		return nil, nil
	}
	if shift.IsOvernight || targetOut.Before(targetIn) {
		targetOut = targetOut.AddDate(0, 0, 1)
	}

	bestIn := candidates[0]
	bestInDiff := absDuration(bestIn.ScanDatetime.Sub(targetIn))
	for _, c := range candidates[1:] {
		if d := absDuration(c.ScanDatetime.Sub(targetIn)); d < bestInDiff {
			bestIn, bestInDiff = c, d
		}
	}

	var bestOut *rawLog
	var bestOutDiff time.Duration
	for i := range candidates {
		c := candidates[i]
		if !c.ScanDatetime.After(bestIn.ScanDatetime) {
			continue
		}
		d := absDuration(c.ScanDatetime.Sub(targetOut))
		if bestOut == nil || d < bestOutDiff {
			bestOut = &candidates[i]
			bestOutDiff = d
		}
	}

	in := bestIn.ScanDatetime
	var out *time.Time
	if bestOut != nil {
		v := bestOut.ScanDatetime
		out = &v
	}
	return &in, out
}

// ─── Per-pattern detection ──────────────────────────────────────────

type detectInput struct {
	Date       string
	Pattern    string
	RawLogs    []rawLog
	WindowLogs []rawLog
	Window     detectWindow
	Shift      *rosterRow
	IsHoliday  bool
	IsSunday   bool
}

type detectResult struct {
	In, Out *time.Time
}

type patternDetector func(detectInput) detectResult

var patternDetectors = map[string]patternDetector{
	"FIXED":      detectFixed,
	"SHIFT":      detectShift,
	"LONGSHIFT":  detectShift,
	"FLEX-SHIFT": detectFlexShift,
}

func detectManual(in detectInput) detectResult {
	if in.Shift == nil || !in.Shift.ShiftID.Valid {
		return detectResult{}
	}
	if fn, ok := patternDetectors[in.Pattern]; ok {
		return fn(in)
	}
	return detectDefault(in)
}

func detectDefault(in detectInput) detectResult {
	ci, co := nearestWithinWindow(in.WindowLogs, in.Shift, in.Date, in.Window)
	return detectResult{In: ci, Out: co}
}

// detectByShiftRange picks IN and OUT from window_logs using the shift's
// check-in/check-out ranges, then the closest scan to the work hours. A
// missing range falls back to the old nearest-in-window behaviour; a range
// that is configured but has no scan leaves that side empty.
func detectByShiftRange(in detectInput) detectResult {
	shift := in.Shift
	if shift == nil {
		return detectResult{}
	}
	workStart, workEnd := shift.workStart(), shift.workEnd()
	if workStart == nil || workEnd == nil {
		return detectResult{}
	}

	var inLog *rawLog
	if log, configured := nearestInShiftRange(in.WindowLogs, in.Date, shift.CheckInStart, shift.CheckInEnd, *workStart, false); configured {
		inLog = log
	} else if target, err := time.ParseInLocation("2006-01-02 15:04:05", in.Date+" "+*workStart, time.Local); err == nil {
		inLog = nearestToTarget(in.WindowLogs, target)
	}

	outStart, outEnd := shift.CheckOutStart, shift.CheckOutEnd
	if shift.IsOvernight && shift.CheckOutOvStart.Valid && shift.CheckOutOvEnd.Valid {
		outStart, outEnd = shift.CheckOutOvStart, shift.CheckOutOvEnd
	}
	nextDayOut := shift.IsOvernight
	var outLog *rawLog
	if log, configured := nearestInShiftRange(in.WindowLogs, in.Date, outStart, outEnd, *workEnd, nextDayOut); configured {
		outLog = log
	} else if target, err := time.ParseInLocation("2006-01-02 15:04:05", in.Date+" "+*workEnd, time.Local); err == nil {
		targetIn, errIn := time.ParseInLocation("2006-01-02 15:04:05", in.Date+" "+*workStart, time.Local)
		if shift.IsOvernight || (errIn == nil && target.Before(targetIn)) {
			target = target.AddDate(0, 0, 1)
		}
		if inLog != nil {
			outLog = nearestAfterTarget(in.WindowLogs, inLog.ScanDatetime, target)
		}
	}

	if outLog != nil && inLog != nil && outLog.ID == inLog.ID {
		outLog = nil
	}

	var result detectResult
	if inLog != nil {
		v := inLog.ScanDatetime
		result.In = &v
	}
	if outLog != nil {
		v := outLog.ScanDatetime
		result.Out = &v
	}
	return result
}

// nearestInShiftRange returns the scan inside [startS, endS] closest to
// targetS. The bool reports whether the range was configured; a configured
// range without a scan returns (nil, true).
func nearestInShiftRange(logs []rawLog, date string, startS, endS sql.NullString, targetS string, nextDay bool) (*rawLog, bool) {
	if !startS.Valid || !endS.Valid || len(logs) == 0 {
		return nil, false
	}
	st, en := normalizeHour(startS.String), normalizeHour(endS.String)
	if st == nil || en == nil {
		return nil, false
	}
	start, err1 := time.ParseInLocation("2006-01-02 15:04:05", date+" "+*st, time.Local)
	end, err2 := time.ParseInLocation("2006-01-02 15:04:05", date+" "+*en, time.Local)
	target, err3 := time.ParseInLocation("2006-01-02 15:04:05", date+" "+targetS, time.Local)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil, false
	}
	if !end.After(start) {
		end = end.AddDate(0, 0, 1)
	}
	if nextDay && start.Hour() < 12 {
		start = start.AddDate(0, 0, 1)
		end = end.AddDate(0, 0, 1)
	}
	if nextDay && target.Hour() < 12 {
		target = target.AddDate(0, 0, 1)
	}

	candidates := []rawLog{}
	for _, log := range logs {
		if !log.ScanDatetime.Before(start) && !log.ScanDatetime.After(end) {
			candidates = append(candidates, log)
		}
	}
	if len(candidates) == 0 {
		return nil, true
	}
	best := &candidates[0]
	bestDiff := absDuration(best.ScanDatetime.Sub(target))
	for i := 1; i < len(candidates); i++ {
		if d := absDuration(candidates[i].ScanDatetime.Sub(target)); d < bestDiff {
			best, bestDiff = &candidates[i], d
		}
	}
	return best, true
}

func nearestToTarget(logs []rawLog, target time.Time) *rawLog {
	var best *rawLog
	var bestDiff time.Duration
	for i := range logs {
		d := absDuration(logs[i].ScanDatetime.Sub(target))
		if best == nil || d < bestDiff {
			best, bestDiff = &logs[i], d
		}
	}
	return best
}

func nearestAfterTarget(logs []rawLog, after, target time.Time) *rawLog {
	var best *rawLog
	var bestDiff time.Duration
	for i := range logs {
		if !logs[i].ScanDatetime.After(after) {
			continue
		}
		d := absDuration(logs[i].ScanDatetime.Sub(target))
		if best == nil || d < bestDiff {
			best, bestDiff = &logs[i], d
		}
	}
	return best
}
