package attendance

import "time"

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
