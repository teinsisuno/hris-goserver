package attendance

import (
	"bufio"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type importStatusRecord struct {
	mu     sync.Mutex
	result map[string]any
}

var importResults sync.Map

func setImportResult(batch string, result map[string]any) {
	v, ok := importResults.Load(batch)
	if !ok {
		importResults.Store(batch, &importStatusRecord{result: result})
		return
	}
	rec := v.(*importStatusRecord)
	rec.mu.Lock()
	rec.result = result
	rec.mu.Unlock()
}

func getImportResult(batch string) map[string]any {
	v, ok := importResults.Load(batch)
	if !ok {
		return nil
	}
	rec := v.(*importStatusRecord)
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.result == nil {
		return nil
	}
	out := map[string]any{}
	for k, val := range rec.result {
		out[k] = val
	}
	return out
}

func (h *handler) importStore(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(25 << 20); err != nil {
		httpx.Validation(w, map[string][]string{"file": {"The file field is required."}})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.Validation(w, map[string][]string{"file": {"The file field is required."}})
		return
	}
	defer file.Close()
	if header.Size > 20*1024*1024 {
		httpx.Validation(w, map[string][]string{"file": {"The file may not be greater than 20480 kilobytes."}})
		return
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".xlsx" && ext != ".xls" && ext != ".csv" {
		httpx.Validation(w, map[string][]string{"file": {"The file must be a file of type: xlsx, xls, csv."}})
		return
	}
	mode := r.FormValue("mode")
	if mode == "" {
		mode = "create"
	}
	format := r.FormValue("format")
	if format == "" {
		format = "auto"
	}

	path, err := saveUpload(file, "import_", header.Filename)
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{"success": false, "message": "Gagal memulai import: " + err.Error()})
		return
	}
	batch, err := h.startImportJob(currentUserID(r))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat job import: "+err.Error())
		return
	}
	setImportResult(batch, map[string]any{
		"status": "processing", "message": "Import sedang diproses...", "batch": batch,
	})

	go h.processImportFile(path, header.Filename, batch, mode, format)

	modeText := "Create (tambah baru)"
	if mode == "replace" {
		modeText = "Replace (ganti log karyawan+tanggal yang ada di berkas)"
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": "Import mode " + modeText + " sedang diproses di background.",
		"batch":   batch,
		"mode":    mode,
	})
}

func saveUpload(file multipart.File, prefix, original string) (string, error) {
	dir := filepath.Join(os.TempDir(), "hris_attendance_imports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	safe := sanitizeFilename(original)
	path := filepath.Join(dir, prefix+randomHex(8)+"_"+safe)
	out, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer out.Close()
	if _, err := io.Copy(out, file); err != nil {
		return "", err
	}
	return path, nil
}

func sanitizeFilename(name string) string {
	base := filepath.Base(name)
	out := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '.' || r == '_' || r == '-' {
			return r
		}
		return -1
	}, base)
	if out == "" {
		out = "upload.xlsx"
	}
	return out
}

func randomHex(n int) string {
	return strings.ReplaceAll(randomUUID(), "-", "")[:n]
}

func (h *handler) importStatus(w http.ResponseWriter, r *http.Request) {
	batch := chiParam(r, "batch")
	if result := getImportResult(batch); result != nil {
		httpx.JSON(w, http.StatusOK, result)
		return
	}
	if job, ok := h.importJobStatus(batch); ok {
		status := job.Status
		if status == "queued" || status == "running" {
			status = "processing"
		}
		httpx.JSON(w, http.StatusOK, httpx.H{
			"status": status, "message": job.Message.String, "batch": batch,
			"processed": job.Processed, "total": job.Total,
		})
		return
	}
	httpx.Err(w, http.StatusNotFound, "Batch import tidak ditemukan.")
}

func chiParam(r *http.Request, key string) string {
	// Avoid importing chi in every file; the URL param is the last path segment.
	path := strings.TrimSuffix(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func (h *handler) processImportFile(path, fileName, batch, mode, format string) {
	defer os.Remove(path)
	fail := func(message string) {
		h.finishJob(batch, "failed", message)
		setImportResult(batch, map[string]any{
			"status": "failed", "success": false, "message": message,
			"batch": batch, "mode": mode, "file": fileName,
		})
	}

	var rows [][]string
	if strings.EqualFold(filepath.Ext(path), ".csv") {
		cf, err := os.Open(path)
		if err != nil {
			fail("Gagal membaca berkas: " + err.Error())
			return
		}
		reader := csv.NewReader(cf)
		reader.FieldsPerRecord = -1
		rows, err = reader.ReadAll()
		cf.Close()
		if err != nil {
			fail("Gagal membaca CSV: " + err.Error())
			return
		}
	} else {
		f, err := excelize.OpenFile(path)
		if err != nil {
			fail("Gagal membaca berkas: " + err.Error())
			return
		}
		defer f.Close()
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			fail("File Excel tidak memiliki data")
			return
		}
		rows, err = f.GetRows(sheets[0])
		if err != nil {
			fail("Gagal membaca sheet: " + err.Error())
			return
		}
	}
	if len(rows) == 0 {
		fail("File Excel tidak memiliki data")
		return
	}

	detected := format
	if detected == "auto" {
		detected = detectImportFormat(rows)
	}
	config := h.pageConfig("import")
	columnMaps, _ := config["column_maps"].(map[string]any)
	headerRows, _ := config["header_rows"].(map[string]any)
	colMap, _ := columnMaps[detected].(map[string]any)
	headerRow := toInt(headerRows[detected])

	var records []importRecord
	var errors []string
	var warnings []string
	switch detected {
	case "raw":
		records, errors, warnings = parseRawImport(rows, batch, fileName, colMap, headerRow)
	case "finger_daily":
		records, errors, warnings = parseFingerDailyImport(rows, batch, fileName, colMap, headerRow)
	default:
		records, errors, warnings = parsePivotedImport(rows, batch, fileName, colMap, headerRow)
	}

	inserted, replaced := h.insertImportRecords(records, mode == "replace", batch, fileName)

	result := map[string]any{
		"status": "completed", "success": true, "inserted": inserted, "replaced": replaced,
		"total_errors": len(errors), "total_warnings": len(warnings),
		"errors": errors, "warnings": warnings, "batch": batch, "mode": mode,
		"file": fileName, "format": detected,
	}
	if errors == nil {
		result["errors"] = []string{}
	}
	if warnings == nil {
		result["warnings"] = []string{}
	}
	h.updateJob(batch, len(records), len(records), "Import selesai")
	h.finishJob(batch, "done", sprintf("Import selesai: %d baru, %d diganti, %d error, %d peringatan.",
		inserted, replaced, len(errors), len(warnings)))
	setImportResult(batch, result)
}

// ─── Format detection ───────────────────────────────────────────────

func detectImportFormat(rows [][]string) string {
	candidates := [][]string{}
	var header []string
	for _, row := range rows {
		nonEmpty := false
		for _, v := range row {
			if strings.TrimSpace(v) != "" {
				nonEmpty = true
				break
			}
		}
		if !nonEmpty {
			continue
		}
		candidates = append(candidates, row)
		if header == nil {
			header = row
		}
		if len(candidates) >= 5 {
			break
		}
	}
	if header == nil {
		return "pivoted"
	}
	headerStr := strings.ToLower(strings.Join(header, "|"))
	markers := 0
	if strings.Contains(headerStr, "tanggal scan") {
		markers++
	}
	if strings.Contains(headerStr, "i/o") {
		markers++
	}
	if strings.Contains(headerStr, "sn") {
		markers++
	}
	if markers >= 2 {
		return "raw"
	}
	for _, candidate := range candidates {
		h := strings.ToLower(strings.Join(candidate, "|"))
		if hasNoIDHeader(h) && strings.Contains(h, "waktu") &&
			strings.Contains(h, "tanggal") && strings.Contains(h, "nama") {
			return "finger_daily"
		}
	}
	return "pivoted"
}

func letterToIndex(v any, def int) int {
	s, ok := v.(string)
	if !ok {
		if n := toInt(v); n >= 0 {
			return n
		}
		return def
	}
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return def
	}
	index := 0
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return def
		}
		index = index*26 + int(r-'A'+1)
	}
	return index - 1
}

func mapLetter(m map[string]any, key string, def int) int {
	if m == nil {
		return def
	}
	if v, ok := m[key]; ok {
		return letterToIndex(v, def)
	}
	return def
}

func cell(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[index])
}

// ─── Row parsers ────────────────────────────────────────────────────

type importRecord struct {
	Pin          string
	EmployeeCode string
	EmployeeName string
	ScanDatetime time.Time
	ScanType     string
	MachineSN    string
	MachineName  string
	VerifyType   string
	RawData      string
	Row          int
}

func parseRawImport(rows [][]string, batch, fileName string, m map[string]any, headerRow int) ([]importRecord, []string, []string) {
	nipCol := mapLetter(m, "nip", 4)
	nameCol := mapLetter(m, "name", 5)
	scanDtCol := mapLetter(m, "scan_datetime", 0)
	dateCol := mapLetter(m, "date", 1)
	timeCol := mapLetter(m, "time", 2)
	verifyCol := mapLetter(m, "verify", 9)
	ioCol := mapLetter(m, "io", 10)
	snCol := mapLetter(m, "sn", 12)
	machineCol := mapLetter(m, "machine", 13)

	start := 0
	if headerRow > 0 {
		start = headerRow
	} else {
		start = 2
		for i, row := range rows {
			first := strings.ToLower(cell(row, 0))
			tenth := strings.ToLower(cell(row, 10))
			if strings.Contains(first, "tanggal scan") || strings.Contains(tenth, "i/o") {
				start = i + 1
				break
			}
			if i == 0 {
				// fallback: first row with a parseable datetime
				for j, candidate := range rows {
					if _, ok := parseFlexibleDateTime(cell(candidate, scanDtCol)); ok {
						start = j
						break
					}
				}
			}
		}
	}

	records := []importRecord{}
	errors := []string{}
	warnings := []string{}
	for i := start; i < len(rows); i++ {
		row := rows[i]
		nip := cell(row, nipCol)
		name := cell(row, nameCol)
		if nip == "" && name == "" {
			continue
		}
		if nip == "" {
			errors = append(errors, fmt.Sprintf("Baris %d: NIP kosong", i+1))
			continue
		}
		scan, ok := parseFlexibleDateTime(cell(row, scanDtCol))
		if !ok {
			date, okDate := parseFlexibleDate(cell(row, dateCol))
			if okDate {
				if t, okTime := parseFlexibleTime(cell(row, timeCol)); okTime {
					scan = time.Date(date.Year(), date.Month(), date.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
					ok = true
				}
			}
		}
		if !ok {
			errors = append(errors, fmt.Sprintf("Baris %d: Gagal parse tanggal/waktu", i+1))
			continue
		}
		scanType := ""
		switch cell(row, ioCol) {
		case "0":
			scanType = "in"
		case "1":
			scanType = "out"
		case "4":
			scanType = "overtime_in"
		case "5":
			scanType = "overtime_out"
		}
		verify := "password"
		if cell(row, verifyCol) == "1" {
			verify = "fingerprint"
		}
		machine := cell(row, machineCol)
		if machine == "" {
			machine = "Fingerprint"
		}
		records = append(records, importRecord{
			Pin: nip, EmployeeCode: nip, EmployeeName: name, ScanDatetime: scan,
			ScanType: scanType, MachineSN: cell(row, snCol), MachineName: machine, VerifyType: verify,
			RawData: jsonObjectBytes(map[string]any{"nip": nip, "nama": name, "row": i + 1, "io": cell(row, ioCol)}),
			Row:     i + 1,
		})
	}
	return records, errors, warnings
}

func parsePivotedImport(rows [][]string, batch, fileName string, m map[string]any, headerRow int) ([]importRecord, []string, []string) {
	nipCol := mapLetter(m, "nip", 1)
	nameCol := mapLetter(m, "name", 2)
	dateCol := mapLetter(m, "date", 6)
	scanStart := mapLetter(m, "scan_start", 7)
	scanCount := toInt(m["scan_count"])
	if scanCount <= 0 || scanCount > 20 {
		scanCount = 4
	}

	start := 0
	if headerRow > 0 {
		start = headerRow
	} else {
		start = 2
		for i, row := range rows {
			first := strings.ToUpper(cell(row, 0))
			second := strings.ToUpper(cell(row, 1))
			if first == "PIN" || second == "PIN" || first == "NIP" || second == "NIP" {
				start = i + 1
				break
			}
		}
	}

	records := []importRecord{}
	errors := []string{}
	warnings := []string{}
	for i := start; i < len(rows); i++ {
		row := rows[i]
		code := cell(row, nipCol)
		dateStr := cell(row, dateCol)
		if code == "" && dateStr == "" {
			continue
		}
		if code == "" {
			errors = append(errors, fmt.Sprintf("Baris %d: NIP/PIN kosong", i+1))
			continue
		}
		if dateStr == "" {
			errors = append(errors, fmt.Sprintf("Baris %d: Tanggal kosong", i+1))
			continue
		}
		scanDate, ok := parseFlexibleDate(dateStr)
		if !ok {
			errors = append(errors, fmt.Sprintf("Baris %d: Format tanggal tidak valid '%s'", i+1, dateStr))
			continue
		}
		name := cell(row, nameCol)
		valid := 0
		for j := 0; j < scanCount; j++ {
			raw := cell(row, scanStart+j)
			if isEmptyScanToken(raw) {
				continue
			}
			t, ok := parseFlexibleTime(raw)
			if !ok {
				warnings = append(warnings, fmt.Sprintf("Baris %d - Scan%d: Gagal parse waktu '%s'", i+1, j+1, raw))
				continue
			}
			scan := time.Date(scanDate.Year(), scanDate.Month(), scanDate.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
			records = append(records, importRecord{
				Pin: code, EmployeeCode: code, EmployeeName: name, ScanDatetime: scan,
				MachineName: "Fingerprint", VerifyType: "fingerprint",
				RawData: jsonObjectBytes(map[string]any{"nip": code, "nama": name, "tanggal": dateStr, "waktu": raw, "row": i + 1}),
				Row:     i + 1,
			})
			valid++
		}
		if valid == 0 {
			warnings = append(warnings, fmt.Sprintf("Baris %d: Tidak ada data scan yang valid", i+1))
		}
	}
	return records, errors, warnings
}

func parseFingerDailyImport(rows [][]string, batch, fileName string, m map[string]any, headerRow int) ([]importRecord, []string, []string) {
	pinCol := mapLetter(m, "pin", 0)
	nameCol := mapLetter(m, "name", 1)
	deptCol := mapLetter(m, "department", 2)
	dateCol := mapLetter(m, "date", 3)
	timeCol := mapLetter(m, "time_start", 4)

	start := 0
	if headerRow > 0 {
		start = headerRow
	} else {
		limit := len(rows)
		if limit > 5 {
			limit = 5
		}
		for i := 0; i < limit; i++ {
			h := strings.ToLower(strings.Join(rows[i], "|"))
			if hasNoIDHeader(h) && strings.Contains(h, "waktu") &&
				strings.Contains(h, "tanggal") && strings.Contains(h, "nama") {
				start = i + 1
				break
			}
		}
	}

	records := []importRecord{}
	errors := []string{}
	warnings := []string{}
	for i := start; i < len(rows); i++ {
		row := rows[i]
		pin := cell(row, pinCol)
		dateStr := cell(row, dateCol)
		if pin == "" && dateStr == "" {
			continue
		}
		if pin == "" {
			errors = append(errors, fmt.Sprintf("Baris %d: No. ID kosong", i+1))
			continue
		}
		if dateStr == "" {
			errors = append(errors, fmt.Sprintf("Baris %d: Tanggal kosong", i+1))
			continue
		}
		scanDate, ok := parseFingerDailyDate(dateStr)
		if !ok {
			errors = append(errors, fmt.Sprintf("Baris %d: Format tanggal tidak valid '%s'", i+1, dateStr))
			continue
		}
		name := cell(row, nameCol)
		dept := cell(row, deptCol)
		tokens := []string{}
		for col := timeCol; col < len(row); col++ {
			for _, token := range strings.FieldsFunc(row[col], func(r rune) bool {
				return r == ' ' || r == ',' || r == ';' || r == '|' || r == '/'
			}) {
				if token != "" {
					tokens = append(tokens, token)
				}
			}
		}
		valid := 0
		for j, token := range tokens {
			if isEmptyScanToken(token) {
				warnings = append(warnings, fmt.Sprintf("Baris %d: Token '%s' dilewati (bukan scan)", i+1, token))
				continue
			}
			t, ok := parseFingerDailyTime(token)
			if !ok {
				warnings = append(warnings, fmt.Sprintf("Baris %d: Gagal parse waktu '%s'", i+1, token))
				continue
			}
			scan := time.Date(scanDate.Year(), scanDate.Month(), scanDate.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
			records = append(records, importRecord{
				Pin: pin, EmployeeCode: pin, EmployeeName: name, ScanDatetime: scan,
				MachineName: "Fingerprint", VerifyType: "fingerprint",
				RawData: jsonObjectBytes(map[string]any{"no_id": pin, "nama": name, "departemen": dept, "tanggal": dateStr, "waktu": token, "scan_ke": j + 1, "row": i + 1}),
				Row:     i + 1,
			})
			valid++
		}
		if valid == 0 {
			warnings = append(warnings, fmt.Sprintf("Baris %d: Tidak ada data scan yang valid", i+1))
		}
	}
	return records, errors, warnings
}

// ─── Insert with dedupe / replace ──────────────────────────────────

func (h *handler) insertImportRecords(records []importRecord, replace bool, batch, fileName string) (int, int) {
	if len(records) == 0 {
		return 0, 0
	}
	replacedPairs := map[string]bool{}
	replaced := 0
	if replace {
		byDate := map[string]map[string]bool{}
		for _, rec := range records {
			code := rec.EmployeeCode
			date := rec.ScanDatetime.Format(dateLayout)
			if replacedPairs[code+"|"+date] {
				continue
			}
			replacedPairs[code+"|"+date] = true
			if byDate[date] == nil {
				byDate[date] = map[string]bool{}
			}
			byDate[date][code] = true
		}
		for date, codes := range byDate {
			codeList := make([]any, 0, len(codes))
			for c := range codes {
				codeList = append(codeList, c)
			}
			res := h.deps.DB.Exec(`DELETE FROM att_raw_logs WHERE employee_code IN ?
				AND scan_datetime BETWEEN ? AND ?`, codeList, date+" 00:00:00", date+" 23:59:59")
			replaced += int(res.RowsAffected)
		}
	}

	// Existing keys.
	codes := []string{}
	minDate, maxDate := records[0].ScanDatetime, records[0].ScanDatetime
	for _, rec := range records {
		codes = append(codes, rec.EmployeeCode)
		if rec.ScanDatetime.Before(minDate) {
			minDate = rec.ScanDatetime
		}
		if rec.ScanDatetime.After(maxDate) {
			maxDate = rec.ScanDatetime
		}
	}
	codes = uniqueStrings(codes)
	existing := map[string]bool{}
	if len(codes) > 0 {
		var rows []struct {
			EmployeeCode sql.NullString `gorm:"column:employee_code"`
			ScanDatetime time.Time      `gorm:"column:scan_datetime"`
		}
		h.deps.DB.Raw(`SELECT employee_code, scan_datetime FROM att_raw_logs
			WHERE employee_code IN ? AND scan_datetime BETWEEN ? AND ?`,
			codes, minDate.Add(-time.Minute), maxDate.Add(time.Minute)).Scan(&rows)
		for _, row := range rows {
			existing[row.EmployeeCode.String+"|"+row.ScanDatetime.Format("2006-01-02 15:04:05")] = true
		}
	}

	inserted := 0
	batchInsert := []importRecord{}
	flush := func() {
		for _, rec := range batchInsert {
			res := h.deps.DB.Exec(`INSERT INTO att_raw_logs
				(uuid, pin, employee_code, employee_name, scan_datetime, scan_type, machine_sn,
				 machine_name, verify_type, is_processed, import_batch, source_file, raw_data, created_at, updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,0,?,?,?,NOW(),NOW())`,
				randomUUID(), rec.Pin, rec.EmployeeCode, nullableText(rec.EmployeeName),
				rec.ScanDatetime.Format("2006-01-02 15:04:05"), nullableText(rec.ScanType),
				nullableText(rec.MachineSN), nullableText(rec.MachineName), rec.VerifyType,
				nullableText(batch), nullableText(fileName), rec.RawData)
			if res.Error == nil {
				inserted++
			}
		}
		batchInsert = batchInsert[:0]
	}
	for _, rec := range records {
		key := rec.EmployeeCode + "|" + rec.ScanDatetime.Format("2006-01-02 15:04:05")
		if existing[key] {
			continue
		}
		existing[key] = true
		batchInsert = append(batchInsert, rec)
		if len(batchInsert) >= 500 {
			flush()
		}
	}
	flush()
	return inserted, replaced
}

// ─── POST /attendance/logs/import-bin ──────────────────────────────

func (h *handler) importBin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(55 << 20); err != nil {
		httpx.Validation(w, map[string][]string{"file": {"The file field is required."}})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.Validation(w, map[string][]string{"file": {"The file field is required."}})
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".bin" && ext != ".txt" && ext != ".dat" {
		httpx.Validation(w, map[string][]string{"file": {"The file must be a file of type: bin, txt, dat."}})
		return
	}
	mode := r.FormValue("mode")
	if mode == "" {
		mode = "create"
	}
	path, err := saveUpload(file, "bin_", header.Filename)
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{"success": false, "message": "Gagal import file .bin: " + err.Error()})
		return
	}
	defer os.Remove(path)
	batch := "bin_batch_" + randomHex(8)
	if mode == "replace" {
		h.deps.DB.Exec(`DELETE FROM att_raw_logs WHERE source_file = ?`, header.Filename)
	}
	result := h.parseBinFile(path, batch, header.Filename)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success":     true,
		"message":     fmt.Sprintf("Import .bin selesai. %d record berhasil diimport.", result["inserted"]),
		"batch":       batch,
		"inserted":    result["inserted"],
		"total_lines": result["total_lines"],
		"errors":      result["errors"],
	})
}

func (h *handler) parseBinFile(path, batch, sourceFile string) map[string]any {
	f, err := os.Open(path)
	if err != nil {
		return map[string]any{"inserted": 0, "total_lines": 0, "errors": []string{err.Error()}}
	}
	defer f.Close()

	inserted := 0
	totalLines := 0
	errors := []string{}
	seen := map[string]bool{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		totalLines = lineNo
		line := strings.TrimSpace(scanner.Text())
		if line == "" || isBinHeaderLine(line) {
			continue
		}
		delimiter := "\t"
		if strings.Count(line, ",") > strings.Count(line, "\t") {
			delimiter = ","
		}
		cols := strings.Split(line, delimiter)
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}
		pin := ""
		if len(cols) > 0 {
			pin = cols[0]
		}
		dateStr, timeStr, machineSN, verify := "", "", "", "fingerprint"
		if len(cols) > 1 {
			dateStr = cols[1]
		}
		if len(cols) > 2 {
			timeStr = cols[2]
		}
		if len(cols) > 3 {
			machineSN = cols[3]
		}
		if len(cols) > 4 && cols[4] != "" {
			verify = cols[4]
		}
		if pin == "" {
			errors = append(errors, fmt.Sprintf("Baris %d: PIN kosong", lineNo))
			continue
		}
		date, ok := parseFlexibleDate(dateStr)
		if !ok {
			errors = append(errors, fmt.Sprintf("Baris %d: Format tanggal tidak valid '%s'", lineNo, dateStr))
			continue
		}
		t, ok := parseFlexibleTime(timeStr)
		if !ok {
			errors = append(errors, fmt.Sprintf("Baris %d: Format jam tidak valid '%s'", lineNo, timeStr))
			continue
		}
		scan := time.Date(date.Year(), date.Month(), date.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
		key := pin + "|" + scan.Format("2006-01-02 15:04:05")
		if seen[key] {
			continue
		}
		var existing int64
		h.deps.DB.Raw(`SELECT COUNT(*) FROM att_raw_logs WHERE employee_code = ? AND scan_datetime = ?`,
			pin, scan.Format("2006-01-02 15:04:05")).Scan(&existing)
		if existing > 0 {
			seen[key] = true
			continue
		}
		seen[key] = true
		res := h.deps.DB.Exec(`INSERT INTO att_raw_logs
			(uuid, pin, employee_code, scan_datetime, machine_sn, verify_type, is_processed,
			 import_batch, source_file, raw_data, created_at, updated_at)
			VALUES (?,?,?,?,?,?,0,?,?,?,NOW(),NOW())`,
			randomUUID(), pin, pin, scan.Format("2006-01-02 15:04:05"),
			nullableText(machineSN), verify, batch, sourceFile,
			jsonObjectBytes(map[string]any{"line": lineNo, "raw": line, "pin": pin, "date": dateStr, "time": timeStr}))
		if res.Error == nil {
			inserted++
		}
	}
	return map[string]any{"inserted": inserted, "total_lines": totalLines, "errors": errors}
}

func isBinHeaderLine(line string) bool {
	upper := strings.ToUpper(line)
	for _, keyword := range []string{"PIN", "NIP", "NIK", "TANGGAL", "DATE", "JAM", "TIME", "MESIN", "NO."} {
		if strings.Contains(upper, keyword) && len(line) < 200 {
			return true
		}
	}
	if len(line) < 100 {
		for _, r := range line {
			if r < 0x20 && r != '\t' {
				return true
			}
		}
	}
	return false
}

// ─── Date/time parsing ──────────────────────────────────────────────

func parseFlexibleDate(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, false
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil && n > 1 {
		if t, err := excelize.ExcelDateToTime(n, false); err == nil {
			return t, true
		}
	}
	layouts := []string{"02-01-2006", "2006-01-02", "01/02/2006", "02/01/2006", "2006/01/02", "02.01.2006", "2006.01.02"}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil && t.Year() > 2000 {
			return t, true
		}
	}
	return time.Time{}, false
}

func parseFingerDailyDate(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, false
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil && n > 1 {
		if t, err := excelize.ExcelDateToTime(n, false); err == nil {
			return t, true
		}
	}
	for _, layout := range []string{"02/01/2006", "02-01-2006", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil && t.Year() > 2000 {
			return t, true
		}
	}
	return time.Time{}, false
}

func parseFlexibleTime(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, false
	}
	// HH.MM / HH:MM (checked before numeric fraction, as in the Laravel importer).
	normalized := strings.ReplaceAll(v, ".", ":")
	for _, layout := range []string{"15:04:05", "15:04", "3:04:05 PM", "3:04 PM", "15:04:05"} {
		if t, err := time.ParseInLocation(layout, normalized, time.Local); err == nil {
			return t, true
		}
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil && n > 0 && n < 1 {
		seconds := int(n*86400 + 0.5)
		return time.Date(2000, 1, 1, seconds/3600, (seconds%3600)/60, seconds%60, 0, time.Local), true
	}
	return time.Time{}, false
}

func parseFingerDailyTime(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, false
	}
	normalized := strings.ReplaceAll(v, ".", ":")
	for _, layout := range []string{"15:04:05", "15:04"} {
		if t, err := time.ParseInLocation(layout, normalized, time.Local); err == nil {
			return t, true
		}
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil && n > 0 && n < 1 {
		seconds := int(n*86400 + 0.5)
		return time.Date(2000, 1, 1, seconds/3600, (seconds%3600)/60, seconds%60, 0, time.Local), true
	}
	return time.Time{}, false
}

func parseFlexibleDateTime(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, false
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil && n > 1 {
		if t, err := excelize.ExcelDateToTime(n, false); err == nil {
			return t, true
		}
	}
	layouts := []string{
		"02-01-2006 15:04:05", "02/01/2006 15:04:05", "2006-01-02 15:04:05",
		"2006/01/02 15:04:05", "02-01-2006 15:04", "02/01/2006 15:04", "2006-01-02 15:04",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil && t.Year() > 2000 {
			return t, true
		}
	}
	return time.Time{}, false
}

func isEmptyScanToken(v string) bool {
	v = strings.TrimSpace(v)
	switch v {
	case "", "0", "00:00", "00:00:00", "0:00:00", "0:00", "null", "NULL", "00.00":
		return true
	}
	allZero := true
	for _, r := range v {
		if r != '0' && r != ':' && r != '.' {
			allZero = false
			break
		}
	}
	return allZero
}

func hasNoIDHeader(header string) bool {
	for _, variant := range []string{"no. id", "no id", "no.id", "no.  id"} {
		if strings.Contains(header, variant) {
			return true
		}
	}
	return false
}
