package attendance

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

type rawLogRow struct {
	ID           int64          `gorm:"column:id"`
	UUID         sql.NullString `gorm:"column:uuid"`
	Pin          sql.NullString `gorm:"column:pin"`
	EmployeeCode sql.NullString `gorm:"column:employee_code"`
	EmployeeName sql.NullString `gorm:"column:employee_name"`
	ScanDatetime time.Time      `gorm:"column:scan_datetime"`
	ScanType     sql.NullString `gorm:"column:scan_type"`
	MachineSN    sql.NullString `gorm:"column:machine_sn"`
	MachineName  sql.NullString `gorm:"column:machine_name"`
	VerifyType   sql.NullString `gorm:"column:verify_type"`
	IsProcessed  bool           `gorm:"column:is_processed"`
	ProcessedAt  sql.NullTime   `gorm:"column:processed_at"`
	ProcessedBy  sql.NullInt64  `gorm:"column:processed_by"`
	ImportBatch  sql.NullString `gorm:"column:import_batch"`
	SourceFile   sql.NullString `gorm:"column:source_file"`
	RawData      []byte         `gorm:"column:raw_data"`
	CreatedAt    sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt    sql.NullTime   `gorm:"column:updated_at"`
}

func serializeRawLog(row rawLogRow) map[string]any {
	var rawData any
	if len(row.RawData) > 0 {
		rawData = jsonStringToAny(string(row.RawData))
	}
	return map[string]any{
		"id": row.ID, "uuid": nullableString(row.UUID), "pin": nullableString(row.Pin),
		"employee_code": nullableString(row.EmployeeCode), "employee_name": nullableString(row.EmployeeName),
		"scan_datetime": laravelDateTime(row.ScanDatetime), "scan_type": nullableString(row.ScanType),
		"machine_sn": nullableString(row.MachineSN), "machine_name": nullableString(row.MachineName),
		"verify_type": nullableString(row.VerifyType), "is_processed": row.IsProcessed,
		"processed_at": nullableDateTime(row.ProcessedAt), "processed_by": nullableInt(row.ProcessedBy),
		"import_batch": nullableString(row.ImportBatch), "source_file": nullableString(row.SourceFile),
		"raw_data": rawData, "created_at": nullableDateTime(row.CreatedAt),
		"updated_at": nullableDateTime(row.UpdatedAt),
	}
}

func (h *handler) logsIndex(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	startDate := q.Get("start_date")
	if startDate == "" {
		startDate = monthStart()
	}
	endDate := q.Get("end_date")
	if endDate == "" {
		endDate = monthEnd()
	}
	where := []string{"scan_datetime BETWEEN ? AND ?"}
	args := []any{startDate + " 00:00:00", endDate + " 23:59:59"}
	statArgs := append([]any{}, args...)

	if v := q.Get("employee_code"); v != "" {
		where = append(where, "employee_code = ?")
		args = append(args, v)
	}
	if processed, ok := q["processed"]; ok && len(processed) > 0 && processed[0] != "" {
		val := 0
		if processed[0] == "1" {
			val = 1
			where = append(where, "is_processed = 1")
		} else {
			where = append(where, "is_processed = 0")
		}
		_ = val
	}
	cond := strings.Join(where, " AND ")

	var total int64
	h.deps.DB.Raw("SELECT COUNT(*) FROM att_raw_logs WHERE "+cond, args...).Scan(&total)
	perPage := 50
	page := intQuery(r, "page", 1)
	if page < 1 {
		page = 1
	}
	var rows []rawLogRow
	listArgs := append(append([]any{}, args...), perPage, (page-1)*perPage)
	h.deps.DB.Raw(`SELECT id, uuid, pin, employee_code, employee_name, scan_datetime, scan_type,
		machine_sn, machine_name, verify_type, is_processed, processed_at, processed_by,
		import_batch, source_file, raw_data, created_at, updated_at
		FROM att_raw_logs WHERE `+cond+` ORDER BY scan_datetime DESC LIMIT ? OFFSET ?`, listArgs...).Scan(&rows)
	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, serializeRawLog(row))
	}

	stats := map[string]any{
		"total":            h.countRaw("1=1", statArgs),
		"processed":        h.countRaw("is_processed = 1", statArgs),
		"unprocessed":      h.countRaw("is_processed = 0", statArgs),
		"with_employee":    h.countRaw("employee_code IS NOT NULL", statArgs),
		"without_employee": h.countRaw("employee_code IS NULL", statArgs),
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

func (h *handler) countRaw(extra string, args []any) int64 {
	var n int64
	h.deps.DB.Raw(`SELECT COUNT(*) FROM att_raw_logs WHERE scan_datetime BETWEEN ? AND ? AND `+extra, args...).Scan(&n)
	return n
}

func (h *handler) logsStats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	startDate := q.Get("start_date")
	if startDate == "" {
		startDate = monthStart()
	}
	endDate := q.Get("end_date")
	if endDate == "" {
		endDate = monthEnd()
	}
	args := []any{startDate + " 00:00:00", endDate + " 23:59:59"}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"total":       h.countRaw("1=1", args),
		"processed":   h.countRaw("is_processed = 1", args),
		"unprocessed": h.countRaw("is_processed = 0", args),
	})
}

func (h *handler) logsDeleteBatch(w http.ResponseWriter, r *http.Request) {
	batch := chi.URLParam(r, "batch")
	res := h.deps.DB.Exec(`DELETE FROM att_raw_logs WHERE import_batch = ?`, batch)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": sprintf("Berhasil menghapus %d log dari batch %s", res.RowsAffected, batch),
	})
}

// ─── GET /attendance/logs/cek ───────────────────────────────────────

func (h *handler) logsCek(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dateStr := q.Get("date")
	if dateStr == "" {
		dateStr = today()
	}
	_, ok := parseDate(dateStr)
	if !ok {
		httpx.Validation(w, map[string][]string{"date": {"The date is not a valid date."}})
		return
	}

	var employees []employeeRow
	h.deps.DB.Raw(`SELECT id, name, nip, employee_code, no_urut FROM employees
		WHERE is_active = 1 AND deleted_at IS NULL`).Scan(&employees)

	codes := []string{}
	empIDs := []int64{}
	for _, e := range employees {
		empIDs = append(empIDs, e.ID)
		if e.EmployeeCode != "" {
			codes = append(codes, e.EmployeeCode)
		}
		if e.NIP.Valid && e.NIP.String != "" {
			codes = append(codes, e.NIP.String)
		}
	}
	codes = uniqueStrings(codes)

	rosters := map[int64]rosterRow{}
	if len(empIDs) > 0 {
		for _, r := range h.rostersInRange(empIDs, dateStr, dateStr) {
			existing, exists := rosters[r.EmployeeID]
			if !exists {
				rosters[r.EmployeeID] = r
				continue
			}
			if (r.ShiftID.Valid && !existing.ShiftID.Valid) ||
				(r.ShiftID.Valid == existing.ShiftID.Valid && r.ID < existing.ID) {
				rosters[r.EmployeeID] = r
			}
		}
	}

	fetchStart := dateStr + " 00:00:00"
	fetchEnd := addDays(dateStr, 1) + " 06:29:59"
	allLogs := map[string][]rawLog{}
	if len(codes) > 0 {
		logs := h.rawLogsBetween(fetchStart, fetchEnd)
		for _, log := range logs {
			if log.EmployeeCode.Valid && containsString(codes, log.EmployeeCode.String) {
				allLogs[log.EmployeeCode.String] = append(allLogs[log.EmployeeCode.String], log)
			}
		}
	}

	result := []map[string]any{}
	for _, emp := range employees {
		if emp.EmployeeCode == "" && !emp.NIP.Valid {
			continue
		}
		empLogs := []rawLog{}
		seen := map[int64]bool{}
		for _, code := range []string{emp.EmployeeCode, emp.NIP.String} {
			if code == "" {
				continue
			}
			for _, log := range allLogs[code] {
				if !seen[log.ID] {
					seen[log.ID] = true
					empLogs = append(empLogs, log)
				}
			}
		}
		sortRawLogs(empLogs)

		workPattern := "NON-SHIFT"
		isShift := false
		if r, ok := rosters[emp.ID]; ok {
			if r.WorkPatternType.Valid && r.WorkPatternType.String != "" {
				workPattern = r.WorkPatternType.String
			}
			isShift = strings.ToUpper(workPattern) == "SHIFT"
		}

		scans := []map[string]any{}
		if isShift {
			rangeStart, _ := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" 05:30:00", time.Local)
			rangeEnd, _ := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" 23:00:00", time.Local)
			dayStart, _ := time.ParseInLocation("2006-01-02 00:00:00", dateStr, time.Local)
			dayEnd := dayStart.AddDate(0, 0, 1).Add(-time.Second)
			for _, log := range empLogs {
				if log.ScanDatetime.Before(dayStart) || log.ScanDatetime.After(dayEnd) {
					continue
				}
				scans = append(scans, map[string]any{
					"id": log.ID, "time": log.ScanDatetime.Format("15:04:05"),
					"datetime": laravelDateTime(log.ScanDatetime),
					"in_range": !log.ScanDatetime.Before(rangeStart) && !log.ScanDatetime.After(rangeEnd),
				})
			}
		} else {
			rangeStart, _ := time.ParseInLocation("2006-01-02 15:04:05", dateStr+" 06:30:00", time.Local)
			rangeEnd, _ := time.ParseInLocation("2006-01-02 15:04:05", addDays(dateStr, 1)+" 06:29:59", time.Local)
			for _, log := range empLogs {
				if log.ScanDatetime.Before(rangeStart) || log.ScanDatetime.After(rangeEnd) {
					continue
				}
				scans = append(scans, map[string]any{
					"id": log.ID, "time": log.ScanDatetime.Format("02/01 15:04"),
					"datetime": laravelDateTime(log.ScanDatetime), "in_range": true,
				})
			}
		}
		result = append(result, map[string]any{
			"employee_code": emp.EmployeeCode, "nip": nullableString(emp.NIP), "name": emp.Name,
			"work_pattern": workPattern, "is_shift": isShift, "scans": scans,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"date": dateStr, "data": result})
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range in {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func sortRawLogs(logs []rawLog) {
	for i := 1; i < len(logs); i++ {
		for j := i; j > 0 && logs[j].ScanDatetime.Before(logs[j-1].ScanDatetime); j-- {
			logs[j], logs[j-1] = logs[j-1], logs[j]
		}
	}
}

// ─── Raw finger preview ─────────────────────────────────────────────

func (h *handler) rawFingerPeriods(w http.ResponseWriter, _ *http.Request) {
	var rows []struct {
		ID        int64          `gorm:"column:id"`
		Name      string         `gorm:"column:name"`
		StartDate sql.NullString `gorm:"column:start_date"`
		EndDate   sql.NullString `gorm:"column:end_date"`
	}
	h.deps.DB.Raw(`SELECT id, name, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date FROM pay_periods
		WHERE deleted_at IS NULL ORDER BY period_year DESC, period_month DESC`).Scan(&rows)
	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, map[string]any{
			"id": row.ID, "name": row.Name,
			"start_date": nullableString(row.StartDate), "end_date": nullableString(row.EndDate),
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) rawFinger(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	periodID, _ := strconv.ParseInt(q.Get("pay_period_id"), 10, 64)
	wb, _ := strconv.ParseInt(q.Get("work_base_id"), 10, 64)
	errors := map[string][]string{}
	if periodID == 0 {
		errors["pay_period_id"] = []string{"The pay period id field is required."}
	}
	if wb == 0 {
		errors["work_base_id"] = []string{"The work base id field is required."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	pb := h.periodBounds(periodID)
	if pb == nil {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"The selected pay period id is invalid."}})
		return
	}
	search := strings.TrimSpace(q.Get("search"))
	perPage := intQuery(r, "per_page", 25)
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	page := intQuery(r, "page", 1)
	if page < 1 {
		page = 1
	}

	ids := h.employeeIDsInWorkBasePeriod(wb, pb.Start, pb.End)
	where := []string{"e.deleted_at IS NULL"}
	args := []any{}
	if len(ids) == 0 {
		where = append(where, "1=0")
	} else {
		where = append(where, "e.id IN ?")
		args = append(args, ids)
	}
	if search != "" {
		where = append(where, "(e.name LIKE ? OR e.nip LIKE ? OR e.employee_code LIKE ?)")
		s := "%" + search + "%"
		args = append(args, s, s, s)
	}
	base := "FROM employees e WHERE " + strings.Join(where, " AND ")

	var total int64
	h.deps.DB.Raw("SELECT COUNT(*) "+base, args...).Scan(&total)

	var employees []employeeRow
	listArgs := append(append([]any{}, args...), perPage, (page-1)*perPage)
	h.deps.DB.Raw("SELECT e.id, e.name, e.nip, e.employee_code, e.no_urut "+base+
		" ORDER BY e.name LIMIT ? OFFSET ?", listArgs...).Scan(&employees)

	codes := []string{}
	for _, e := range employees {
		if e.EmployeeCode != "" {
			codes = append(codes, e.EmployeeCode)
		}
		if e.NIP.Valid && e.NIP.String != "" {
			codes = append(codes, e.NIP.String)
		}
	}
	codes = uniqueStrings(codes)

	logsByCode := map[string][]rawLogRow{}
	if len(codes) > 0 {
		var logs []rawLogRow
		h.deps.DB.Raw(`SELECT id, uuid, pin, employee_code, employee_name, scan_datetime,
			scan_type, machine_sn, machine_name, verify_type, is_processed,
			processed_at, processed_by, import_batch, source_file, raw_data, created_at, updated_at
			FROM att_raw_logs WHERE employee_code IN ?
			  AND scan_datetime BETWEEN ? AND ? ORDER BY scan_datetime`,
			codes, pb.Start+" 00:00:00", pb.End+" 23:59:59").Scan(&logs)
		for _, log := range logs {
			if log.EmployeeCode.Valid {
				logsByCode[log.EmployeeCode.String] = append(logsByCode[log.EmployeeCode.String], log)
			}
		}
	}

	rows := []map[string]any{}
	for _, e := range employees {
		scans := map[string][]map[string]any{}
		seen := map[int64]bool{}
		merged := []rawLogRow{}
		for _, code := range []string{e.EmployeeCode, e.NIP.String} {
			if code == "" {
				continue
			}
			for _, log := range logsByCode[code] {
				if !seen[log.ID] {
					seen[log.ID] = true
					merged = append(merged, log)
				}
			}
		}
		for i := 1; i < len(merged); i++ {
			for j := i; j > 0 && merged[j].ScanDatetime.Before(merged[j-1].ScanDatetime); j-- {
				merged[j], merged[j-1] = merged[j-1], merged[j]
			}
		}
		for _, log := range merged {
			date := log.ScanDatetime.Format(dateLayout)
			scans[date] = append(scans[date], map[string]any{
				"id": log.ID, "time": log.ScanDatetime.Format("15:04"),
				"datetime":     log.ScanDatetime.Format("2006-01-02 15:04:05"),
				"machine_name": nullableString(log.MachineName), "verify_type": nullableString(log.VerifyType),
				"scan_type": nullableString(log.ScanType), "is_processed": log.IsProcessed,
			})
		}
		rows = append(rows, map[string]any{
			"id": e.ID, "employee_code": e.EmployeeCode, "nip": nullableString(e.NIP),
			"name": e.Name, "scans": scans,
		})
	}

	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"period": httpx.H{"id": periodID, "name": h.periodName(periodID),
			"start_date": pb.Start, "end_date": pb.End},
		"dates": datesBetween(pb.Start, pb.End),
		"data":  rows,
		"meta":  httpx.H{"current_page": page, "last_page": lastPage, "per_page": perPage, "total": total},
	})
}

// ─── Import template ───────────────────────────────────────────────

func (h *handler) importTemplate(w http.ResponseWriter, r *http.Request) {
	candidates := []string{}
	if h.deps.Cfg.StorageDir != "" {
		base := filepath.Dir(filepath.Dir(filepath.Dir(h.deps.Cfg.StorageDir)))
		candidates = append(candidates, filepath.Join(base, "public", "templates", "template_import_absensi.xlsx"))
	}
	candidates = append(candidates,
		`C:\laragon\www\kusmajalengka2.megakomsel.com\public\templates\template_import_absensi.xlsx`,
		filepath.Join(".", "web", "public", "templates", "template_import_absensi.xlsx"),
	)
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			w.Header().Set("Content-Disposition", `attachment; filename="Template_Import_Absensi.xlsx"`)
			w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
			http.ServeFile(w, r, path)
			return
		}
	}
	httpx.Err(w, http.StatusNotFound, "Template tidak ditemukan.")
}
