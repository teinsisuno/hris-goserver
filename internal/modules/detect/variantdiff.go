package detect

import (
	"net/http"
	"sort"
	"time"

	"hris/internal/httpx"
)

// VariantDiffSession is one detected pair as shown in the comparison table.
type VariantDiffSession struct {
	Seq    int    `json:"seq"`
	In     string `json:"in"`
	Out    string `json:"out"`
	Status string `json:"status"`
}

// VariantDiffRow is one (employee, work date) whose sessions differ between
// the pattern and roster variants.
type VariantDiffRow struct {
	EmployeeID int64                `json:"employee_id"`
	WorkDate   string               `json:"work_date"`
	Pattern    []VariantDiffSession `json:"pattern"`
	Roster     []VariantDiffSession `json:"roster"`
}

func variantSessions(list []StoredSession) []VariantDiffSession {
	out := make([]VariantDiffSession, 0, len(list))
	for _, ss := range list {
		out = append(out, VariantDiffSession{
			Seq:    ss.Session.Seq,
			In:     variantTime(ss.Session.InTime),
			Out:    variantTime(ss.Session.OutTime),
			Status: string(ss.Session.Status),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

func variantTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func sameVariantSessions(a, b []VariantDiffSession) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Seq != b[i].Seq || a[i].In != b[i].In || a[i].Out != b[i].Out {
			return false
		}
	}
	return true
}

// buildVariantDiff compares the two runs per (employee, work date) and keeps
// only the rows whose IN/OUT pairs differ. Status and confidence are not
// differences by themselves.
func buildVariantDiff(pattern, roster []StoredSession) []VariantDiffRow {
	type key struct {
		empID int64
		day   string
	}
	type bucket struct {
		pattern []StoredSession
		roster  []StoredSession
	}
	byKey := make(map[key]*bucket)
	add := func(list []StoredSession, side int) {
		for _, ss := range list {
			k := key{empID: ss.Session.EmpID, day: ss.Session.WorkDate.Format(dateLayout)}
			b := byKey[k]
			if b == nil {
				b = &bucket{}
				byKey[k] = b
			}
			if side == 0 {
				b.pattern = append(b.pattern, ss)
			} else {
				b.roster = append(b.roster, ss)
			}
		}
	}
	add(pattern, 0)
	add(roster, 1)

	rows := make([]VariantDiffRow, 0)
	for k, b := range byKey {
		p := variantSessions(b.pattern)
		r := variantSessions(b.roster)
		if sameVariantSessions(p, r) {
			continue
		}
		rows = append(rows, VariantDiffRow{
			EmployeeID: k.empID,
			WorkDate:   k.day,
			Pattern:    p,
			Roster:     r,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].EmployeeID == rows[j].EmployeeID {
			return rows[i].WorkDate < rows[j].WorkDate
		}
		return rows[i].EmployeeID < rows[j].EmployeeID
	})
	return rows
}

func (h *handler) variantDiff(w http.ResponseWriter, r *http.Request) {
	workBaseID := intQuery(r, "work_base_id", 0)
	periodID := intQuery(r, "pay_period_id", 0)
	if workBaseID == 0 || periodID == 0 {
		httpx.Validation(w, map[string][]string{"scope": {"work_base_id dan pay_period_id wajib."}})
		return
	}

	patternRun, err := h.store.LatestDoneRun(workBaseID, periodID, "pattern")
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat run pola.")
		return
	}
	rosterRun, err := h.store.LatestDoneRun(workBaseID, periodID, "roster")
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat run roster.")
		return
	}

	missing := make([]string, 0, 2)
	if patternRun == nil {
		missing = append(missing, "pattern")
	}
	if rosterRun == nil {
		missing = append(missing, "roster")
	}
	if len(missing) > 0 {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"data":               []any{},
			"missing":            missing,
			"watermark_mismatch": false,
			"meta":               emptyDiffMeta(),
			"pattern_run":        variantRunView(patternRun),
			"roster_run":         variantRunView(rosterRun),
		})
		return
	}

	patternSessions, err := h.store.LoadStoredSessions(patternRun.UUID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi pola.")
		return
	}
	rosterSessions, err := h.store.LoadStoredSessions(rosterRun.UUID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi roster.")
		return
	}
	rows := buildVariantDiff(patternSessions, rosterSessions)

	page := int(intQuery(r, "page", 1))
	if page < 1 {
		page = 1
	}
	perPage := int(intQuery(r, "per_page", 50))
	if perPage < 1 {
		perPage = 50
	}
	if perPage > 100 {
		perPage = 100
	}
	total := len(rows)
	lastPage := 0
	if perPage > 0 {
		lastPage = (total + perPage - 1) / perPage
	}
	from := (page - 1) * perPage
	if from > total {
		from = total
	}
	to := from + perPage
	if to > total {
		to = total
	}
	pageRows := rows[from:to]

	empIDs := make([]int64, 0, len(rows))
	seenEmp := make(map[int64]bool)
	for _, row := range rows {
		if !seenEmp[row.EmployeeID] {
			seenEmp[row.EmployeeID] = true
			empIDs = append(empIDs, row.EmployeeID)
		}
	}
	employees := make([]detectEmployeeRow, 0, len(empIDs))
	if len(empIDs) > 0 {
		h.deps.DB.Raw(`SELECT id, name, employee_code, nip FROM employees WHERE id IN ?`,
			empIDs).Scan(&employees)
	}
	byID := make(map[int64]detectEmployeeRow, len(employees))
	for _, e := range employees {
		byID[e.ID] = e
	}

	data := make([]map[string]any, 0, len(pageRows))
	for _, row := range pageRows {
		e := byID[row.EmployeeID]
		data = append(data, map[string]any{
			"employee_id":   row.EmployeeID,
			"employee_code": e.EmployeeCode,
			"nip":           nullableNIP(e.NIP),
			"name":          e.Name,
			"work_date":     row.WorkDate,
			"pattern":       row.Pattern,
			"roster":        row.Roster,
		})
	}

	watermarkMismatch := len(patternRun.InputWatermark) == 0 ||
		len(rosterRun.InputWatermark) == 0 ||
		string(patternRun.InputWatermark) != string(rosterRun.InputWatermark)

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    data,
		"missing": []string{},
		"meta": httpx.H{
			"current_page":       page,
			"last_page":          lastPage,
			"per_page":           perPage,
			"total":              total,
			"employees_affected": len(empIDs),
			"cells_differ":       total,
		},
		"watermark_mismatch": watermarkMismatch,
		"pattern_run":        variantRunView(patternRun),
		"roster_run":         variantRunView(rosterRun),
	})
}

func emptyDiffMeta() httpx.H {
	return httpx.H{
		"current_page":       1,
		"last_page":          0,
		"per_page":           50,
		"total":              0,
		"employees_affected": 0,
		"cells_differ":       0,
	}
}

func variantRunView(run *Run) any {
	if run == nil {
		return nil
	}
	return httpx.H{
		"uuid":        run.UUID,
		"mode":        run.Mode,
		"finished_at": timeOrNil(run.FinishedAt),
	}
}
