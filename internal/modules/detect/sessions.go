package detect

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

type detectEmployeeRow struct {
	ID           int64          `gorm:"column:id"`
	Name         string         `gorm:"column:name"`
	EmployeeCode string         `gorm:"column:employee_code"`
	NIP          sql.NullString `gorm:"column:nip"`
}

func (h *handler) detectSessions(w http.ResponseWriter, r *http.Request) {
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
	start, _ := time.ParseInLocation(dateLayout, run.StartDate, time.Local)
	end, _ := time.ParseInLocation(dateLayout, run.EndDate, time.Local)

	stored, err := h.store.LoadStoredSessions(runUUID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi.")
		return
	}
	empIDs, _ := h.store.FindEmployeeIDs(run.WorkBaseID, run.PayPeriodID, start, end)
	var employees []detectEmployeeRow
	if len(empIDs) > 0 {
		h.deps.DB.Raw(`SELECT id, name, employee_code, nip FROM employees WHERE id IN ? ORDER BY name`, empIDs).Scan(&employees)
	}

	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	auditFilter := strings.TrimSpace(r.URL.Query().Get("needs_audit"))
	byEmployee := make(map[int64]map[string][]StoredSession)
	for _, ss := range stored {
		if statusFilter != "" && string(ss.Session.Status) != statusFilter {
			continue
		}
		if auditFilter == "1" && !ss.Session.NeedsAudit {
			continue
		}
		if auditFilter == "0" && ss.Session.NeedsAudit {
			continue
		}
		date := ss.Session.WorkDate.Format(dateLayout)
		if byEmployee[ss.Session.EmpID] == nil {
			byEmployee[ss.Session.EmpID] = make(map[string][]StoredSession)
		}
		byEmployee[ss.Session.EmpID][date] = append(byEmployee[ss.Session.EmpID][date], ss)
	}

	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	filtered := make([]detectEmployeeRow, 0, len(employees))
	for _, e := range employees {
		if search != "" {
			haystack := strings.ToLower(e.Name + " " + e.EmployeeCode + " " + e.NIP.String)
			if !strings.Contains(haystack, search) {
				continue
			}
		}
		filtered = append(filtered, e)
	}

	page := intQuery(r, "page", 1)
	perPage := intQuery(r, "per_page", 25)
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	total := len(filtered)
	lastPage := 0
	if perPage > 0 {
		lastPage = int((int64(total) + perPage - 1) / perPage)
	}
	from := int((page - 1) * perPage)
	if from > len(filtered) {
		from = len(filtered)
	}
	to := from + int(perPage)
	if to > len(filtered) {
		to = len(filtered)
	}

	data := make([]map[string]any, 0, to-from)
	for _, e := range filtered[from:to] {
		sessionsByDate := make(map[string][]map[string]any)
		for date, list := range byEmployee[e.ID] {
			for _, ss := range list {
				sessionsByDate[date] = append(sessionsByDate[date], sessionView(ss))
			}
		}
		data = append(data, map[string]any{
			"employee_id":     e.ID,
			"employee_code":   e.EmployeeCode,
			"name":            e.Name,
			"nip":             nullableNIP(e.NIP),
			"sessions_by_date": sessionsByDate,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"dates": datesBetween(run.StartDate, run.EndDate),
		"data":  data,
		"meta": httpx.H{
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
		},
		"run": runView(run),
	})
}

func (h *handler) detectSessionDetail(w http.ResponseWriter, r *http.Request) {
	var id int64
	if _, err := fmt.Sscanf(chi.URLParam(r, "id"), "%d", &id); err != nil || id == 0 {
		httpx.Validation(w, map[string][]string{"id": {"The id field is invalid."}})
		return
	}
	ss, err := h.store.GetStoredSession(id)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi.")
		return
	}
	if ss == nil {
		httpx.Err(w, http.StatusNotFound, "Sesi tidak ditemukan.")
		return
	}

	logIDs := append(append([]int64{}, ss.Session.InLogIDs...), ss.Session.OutLogIDs...)
	var logs []struct {
		ID          int64          `gorm:"column:id"`
		ScanDatetime time.Time     `gorm:"column:scan_datetime"`
		MachineName sql.NullString `gorm:"column:machine_name"`
		VerifyType  sql.NullString `gorm:"column:verify_type"`
	}
	if len(logIDs) > 0 {
		h.deps.DB.Raw(`SELECT id, scan_datetime, machine_name, verify_type
			FROM att_raw_logs WHERE id IN ? ORDER BY scan_datetime, id`, logIDs).Scan(&logs)
	}
	logViews := make([]map[string]any, 0, len(logs))
	for _, l := range logs {
		logViews = append(logViews, map[string]any{
			"id":            l.ID,
			"scan_datetime": l.ScanDatetime.Format("2006-01-02 15:04:05"),
			"machine_name":  nullableString(l.MachineName),
			"verify_type":   nullableString(l.VerifyType),
		})
	}

	view := sessionView(*ss)
	view["work_date"] = ss.Session.WorkDate.Format(dateLayout)
	view["employee_id"] = ss.Session.EmpID
	view["employee_code"] = ss.Session.EmpCode
	view["in_logs"] = logViews
	view["out_logs"] = logViews
	httpx.JSON(w, http.StatusOK, httpx.H{"data": view})
}

func sessionView(ss StoredSession) map[string]any {
	s := ss.Session
	view := map[string]any{
		"id":           ss.ID,
		"uuid":         ss.UUID,
		"seq":          s.Seq,
		"status":       s.Status,
		"type":         s.Type,
		"confidence":   s.Confidence,
		"needs_audit":  s.NeedsAudit,
		"audit_codes":  s.AuditCodes,
		"evidence":     s.Evidence,
		"in_log_ids":   s.InLogIDs,
		"out_log_ids":  s.OutLogIDs,
		"tap_count":    s.TapCount,
		"in_time":      clockOf(s.InTime),
		"out_time":     clockOf(s.OutTime),
		"in_datetime":  datetimeOf(s.InTime),
		"out_datetime": datetimeOf(s.OutTime),
	}
	return view
}

func clockOf(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("15:04")
}

func datetimeOf(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02 15:04:05")
}

func nullableNIP(v sql.NullString) any {
	if !v.Valid || v.String == "" {
		return nil
	}
	return v.String
}

func nullableString(v sql.NullString) any {
	if !v.Valid || v.String == "" {
		return nil
	}
	return v.String
}

func runView(run *Run) map[string]any {
	return map[string]any{
		"uuid":           run.UUID,
		"work_base_id":   run.WorkBaseID,
		"pay_period_id":  run.PayPeriodID,
		"start_date":     run.StartDate,
		"end_date":       run.EndDate,
		"status":         run.Status,
		"mode":           run.Mode,
		"phase":          run.Phase,
		"processed":      run.Processed,
		"total":          run.Total,
		"message":        run.Message,
		"summary":        rawJSON(run.Summary),
		"data_warnings":  rawJSON(run.DataWarnings),
		"created_at":     run.CreatedAt.Format("2006-01-02 15:04:05"),
		"finished_at":    timeOrNil(run.FinishedAt),
	}
}

func timeOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02 15:04:05")
}

func rawJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return json.RawMessage(b)
}

func datesBetween(start, end string) []string {
	from, err1 := time.ParseInLocation(dateLayout, start, time.Local)
	to, err2 := time.ParseInLocation(dateLayout, end, time.Local)
	if err1 != nil || err2 != nil {
		return []string{}
	}
	out := []string{}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format(dateLayout))
	}
	return out
}
