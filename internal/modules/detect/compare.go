package detect

import (
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
	"hris/internal/modules/detect/engine"
)

// PrepareTimes is one HR-entered attendance row. It is read only, after the
// engine has finished; the engine never sees it.
type PrepareTimes struct {
	EmployeeID int64        `gorm:"column:employee_id"`
	Date       string       `gorm:"column:date"`
	CheckIn    sql.NullTime `gorm:"column:check_in"`
	CheckOut   sql.NullTime `gorm:"column:check_out"`
}

// Difference is one comparison row: a detected session against its best HR
// match, or an HR row with no detection.
type Difference struct {
	EmployeeID int64
	Date       string
	Kind       string
	Detected   *engine.Session
	HRIn       *time.Time
	HROut      *time.Time
	HRLookback bool
}

func compareKey(empID int64, date string) string {
	return fmt.Sprintf("%d|%s", empID, date)
}

// BuildComparison matches detected sessions to att_prepares rows. Each detected
// session yields one row; an HR pair with times but no detection yields a
// MISSING_IN_DETECTION row.
func BuildComparison(sessions []engine.Session, prepares map[string]PrepareTimes, toleranceMinutes int) []Difference {
	groups := make(map[string][]engine.Session)
	for _, s := range sessions {
		k := compareKey(s.EmpID, s.WorkDate.Format(dateLayout))
		groups[k] = append(groups[k], s)
	}

	out := make([]Difference, 0, len(sessions))
	matchedHR := make(map[string]bool)
	for k, group := range groups {
		parts := strings.SplitN(k, "|", 2)
		if len(parts) != 2 {
			continue
		}
		empID, _ := strconv.ParseInt(parts[0], 10, 64)
		date := parts[1]
		hr, ok := prepares[k]
		lookback := false
		if !ok && len(group) == 1 && group[0].Status == engine.StatusSingleOut {
			prev := addDays(date, -1)
			if h2, ok2 := prepares[compareKey(empID, prev)]; ok2 {
				hr = h2
				ok = true
				lookback = true
				matchedHR[compareKey(empID, prev)] = true
			}
		}

		matchIdx := -1
		if ok {
			best := math.Inf(1)
			for i := range group {
				if c := matchScore(group[i], hr); c < best {
					best = c
					matchIdx = i
				}
			}
		}

		for i := range group {
			d := Difference{EmployeeID: empID, Date: date, Detected: &group[i], HRLookback: lookback}
			if hr.CheckIn.Valid {
				v := hr.CheckIn.Time
				d.HRIn = &v
			}
			if hr.CheckOut.Valid {
				v := hr.CheckOut.Time
				d.HROut = &v
			}
			switch {
			case !ok:
				d.Kind = "MISSING_IN_HR"
			case i != matchIdx:
				d.Kind = "EXTRA_SESSION"
			default:
				d.Kind = matchKind(group[i], hr, toleranceMinutes)
				matchedHR[k] = true
			}
			out = append(out, d)
		}
	}

	for k, hr := range prepares {
		if matchedHR[k] {
			continue
		}
		if !hr.CheckIn.Valid && !hr.CheckOut.Valid {
			continue
		}
		parts := strings.SplitN(k, "|", 2)
		if len(parts) != 2 {
			continue
		}
		empID, _ := strconv.ParseInt(parts[0], 10, 64)
		d := Difference{EmployeeID: empID, Date: parts[1], Kind: "MISSING_IN_DETECTION"}
		if hr.CheckIn.Valid {
			v := hr.CheckIn.Time
			d.HRIn = &v
		}
		if hr.CheckOut.Valid {
			v := hr.CheckOut.Time
			d.HROut = &v
		}
		out = append(out, d)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].EmployeeID != out[j].EmployeeID {
			return out[i].EmployeeID < out[j].EmployeeID
		}
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return seqOf(out[i]) < seqOf(out[j])
	})
	return out
}

func seqOf(d Difference) int {
	if d.Detected == nil {
		return 1 << 30
	}
	return d.Detected.Seq
}

func matchScore(s engine.Session, hr PrepareTimes) float64 {
	total := 0.0
	if s.InTime != nil && hr.CheckIn.Valid {
		total += math.Abs(s.InTime.Sub(hr.CheckIn.Time).Minutes())
	}
	if s.OutTime != nil && hr.CheckOut.Valid {
		total += math.Abs(s.OutTime.Sub(hr.CheckOut.Time).Minutes())
	}
	return total
}

func matchKind(s engine.Session, hr PrepareTimes, toleranceMinutes int) string {
	if !hr.CheckIn.Valid && !hr.CheckOut.Valid {
		return "HR_HAS_NO_TIME"
	}
	if s.InTime == nil || s.OutTime == nil || !hr.CheckIn.Valid || !hr.CheckOut.Valid {
		return "TIME_DIFF"
	}
	tol := time.Duration(toleranceMinutes) * time.Minute
	if absDuration(s.InTime.Sub(hr.CheckIn.Time)) <= tol && absDuration(s.OutTime.Sub(hr.CheckOut.Time)) <= tol {
		return "MATCH"
	}
	return "TIME_DIFF"
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func addDays(date string, days int) string {
	t, err := time.ParseInLocation(dateLayout, date, time.Local)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format(dateLayout)
}

func (h *handler) detectCompare(w http.ResponseWriter, r *http.Request) {
	runUUID := r.URL.Query().Get("run_id")
	run, err := h.store.GetRun(runUUID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat run.")
		return
	}
	if run == nil {
		httpx.Err(w, http.StatusNotFound, "Run tidak ditemukan.")
		return
	}
	stored, err := h.store.LoadStoredSessions(runUUID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi.")
		return
	}
	sessions := make([]engine.Session, 0, len(stored))
	for _, ss := range stored {
		sessions = append(sessions, ss.Session)
	}

	start, _ := time.ParseInLocation(dateLayout, run.StartDate, time.Local)
	end, _ := time.ParseInLocation(dateLayout, run.EndDate, time.Local)
	empIDs, _ := h.store.FindEmployeeIDs(run.WorkBaseID, run.PayPeriodID, start, end)

	prepares := make(map[string]PrepareTimes)
	if len(empIDs) > 0 {
		var rows []PrepareTimes
		h.deps.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date, check_in, check_out
			FROM att_prepares
			WHERE employee_id IN ? AND date BETWEEN ? AND ? AND deleted_at IS NULL`,
			empIDs, start.AddDate(0, 0, -1).Format(dateLayout), end.Format(dateLayout)).Scan(&rows)
		for _, row := range rows {
			prepares[compareKey(row.EmployeeID, row.Date)] = row
		}
	}

	diffs := BuildComparison(sessions, prepares, h.cfg.CompareToleranceMinutes)

	names := make(map[int64]detectEmployeeRow)
	if len(empIDs) > 0 {
		var emps []detectEmployeeRow
		h.deps.DB.Raw(`SELECT id, name, employee_code, nip FROM employees WHERE id IN ?`, empIDs).Scan(&emps)
		for _, e := range emps {
			names[e.ID] = e
		}
	}

	summary := make(map[string]int)
	data := make([]map[string]any, 0, len(diffs))
	for _, d := range diffs {
		summary[d.Kind]++
		emp := names[d.EmployeeID]
		row := map[string]any{
			"employee_id":  d.EmployeeID,
			"employee_code": emp.EmployeeCode,
			"name":         emp.Name,
			"nip":          nullableNIP(emp.NIP),
			"date":         d.Date,
			"kind":         d.Kind,
			"hr_in":        clockOf(d.HRIn),
			"hr_out":       clockOf(d.HROut),
			"hr_lookback":  d.HRLookback,
			"detected":     nil,
		}
		if d.Detected != nil {
			row["detected"] = map[string]any{
				"in_time":    clockOf(d.Detected.InTime),
				"out_time":   clockOf(d.Detected.OutTime),
				"status":     d.Detected.Status,
				"type":       d.Detected.Type,
				"confidence": d.Detected.Confidence,
				"seq":        d.Detected.Seq,
			}
		}
		data = append(data, row)
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    data,
		"summary": summary,
		"run":     runView(run),
	})
}
