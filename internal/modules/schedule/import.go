package schedule

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/domain"
	"hris/internal/httpx"
)

// periodMemberIDs is the Karyawan Periode list only (no work-history gate),
// matching ShiftRosterMatrixImport's employee source.
func (h *handler) periodMemberIDs(p *periodRow, workBaseID *int64) []int64 {
	q := h.deps.DB.Table("employee_period_members").Where("pay_period_id = ?", p.ID)
	if workBaseID != nil {
		q = q.Where("work_base_id = ?", *workBaseID)
	}
	var ids []int64
	q.Pluck("employee_id", &ids)
	if len(ids) == 0 {
		return []int64{}
	}
	var alive []int64
	h.deps.DB.Table("employees").Where("id IN ? AND deleted_at IS NULL", ids).Pluck("id", &alive)
	if alive == nil {
		alive = []int64{}
	}
	return alive
}

func (h *handler) importRoster(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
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
	if ext != ".xlsx" && ext != ".csv" && ext != ".xls" {
		httpx.Validation(w, map[string][]string{"file": {"The file must be a file of type: xlsx, xls, csv."}})
		return
	}
	year, err1 := strconv.ParseInt(strings.TrimSpace(r.FormValue("year")), 10, 64)
	month, err2 := strconv.ParseInt(strings.TrimSpace(r.FormValue("month")), 10, 64)
	if err1 != nil || err2 != nil || month < 1 || month > 12 {
		httpx.Validation(w, map[string][]string{"year": {"The year and month fields are required."}})
		return
	}
	rawWorkBase := strings.TrimSpace(r.FormValue("work_base_id"))
	if rawWorkBase == "" {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The work base id field is required."}})
		return
	}
	id, err := strconv.ParseInt(rawWorkBase, 10, 64)
	if err != nil || id <= 0 || !h.activeWorkBase(id) {
		httpx.Validation(w, map[string][]string{"work_base_id": {"The selected work base id is invalid or inactive."}})
		return
	}
	workBaseID := &id
	p, ok := h.periodFor(w, year, month)
	if !ok {
		return
	}

	rows, err := parseSpreadsheet(file, ext)
	if err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"success": false,
			"message": "Gagal import: " + err.Error(),
		})
		return
	}

	inserted, updated, errs := h.importRosterRows(w, p, workBaseID, rows, actorID(r))
	if errs == nil {
		errs = []string{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": fmt.Sprintf("Berhasil mengimpor %d data baru, %d diupdate.", inserted, updated),
		"errors":  errs,
	})
}

func (h *handler) importRosterRows(w http.ResponseWriter, p *periodRow, workBaseID *int64, rows [][]string, actor int64) (int, int, []string) {
	errs := []string{}
	if len(rows) < 3 {
		return 0, 0, []string{"File tidak memuat baris data (heading di baris 2, data mulai baris 3)."}
	}

	// heading row = index 1
	headers := rows[1]
	headerIndex := map[string]int{}
	for i, hd := range headers {
		key := normalizeHeader(hd)
		if key == "" {
			continue
		}
		if _, exists := headerIndex[key]; !exists {
			headerIndex[key] = i
		}
	}
	nipCol, hasNIP := headerIndex["nip"]
	wpCol, hasWP := headerIndex["wp"]
	if !hasNIP || !hasWP {
		return 0, 0, []string{"Heading baris kedua harus memuat kolom NIP dan WP."}
	}
	dayCols := map[int]int{}
	for key, idx := range headerIndex {
		if n, err := strconv.Atoi(key); err == nil {
			dayCols[n] = idx
		}
	}

	// dates by day-of-month within the pay period
	start, _ := time.Parse("2006-01-02", p.Start)
	end, _ := time.Parse("2006-01-02", p.End)
	type dateInfo struct {
		Date string
		Dow  int
	}
	datesByDay := map[int]dateInfo{}
	for _, date := range dateStrings(start, end) {
		d, _ := time.Parse("2006-01-02", date)
		datesByDay[d.Day()] = dateInfo{Date: date, Dow: int(d.Weekday())}
	}

	holidaySet := NewService(h.deps.DB).HolidaysInRange(p.Start, p.End)

	memberIDs := h.periodMemberIDs(p, workBaseID)
	memberSet := map[int64]bool{}
	for _, id := range memberIDs {
		memberSet[id] = true
	}

	type codeEntry struct {
		External    string
		Pattern     *patternLite
		PatternCode string
		RowNumber   int
		DayNum      int
	}
	codesByEmployee := map[int64]map[string]codeEntry{}

	for i := 2; i < len(rows); i++ {
		row := rows[i]
		cell := func(idx int) string {
			if idx < 0 || idx >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[idx])
		}
		nip := cell(nipCol)
		if nip == "" {
			continue
		}
		wpCode := cell(wpCol)

		emp, _ := domain.EmployeeByReference(h.deps.DB, nip)
		if emp == nil || emp.ID == 0 {
			errs = append(errs, fmt.Sprintf("Baris %d: Data master karyawan untuk NIP %s tidak ditemukan.", i+1, nip))
			continue
		}
		if !memberSet[emp.ID] {
			errs = append(errs, fmt.Sprintf(
				"Baris %d: NIP %s tidak ada di daftar Karyawan Periode %s. Tandai karyawan itu di tab Karyawan Periode halaman Pengelolaan Gaji lebih dulu.",
				i+1, nip, p.Name))
			continue
		}

		var pattern *patternLite
		if wpCode != "" {
			var patterns []patternLite
			h.deps.DB.Table("sch_work_patterns").
				Select("id, code, name, employee_type, sat_type").
				Where("code = ? AND deleted_at IS NULL", wpCode).Limit(1).Scan(&patterns)
			if len(patterns) == 0 {
				errs = append(errs, fmt.Sprintf("Baris %d: WP '%s' tidak terdaftar di sistem.", i+1, wpCode))
				continue
			}
			pattern = &patterns[0]
		}

		for dayNum, col := range dayCols {
			external := cell(col)
			if external == "" {
				continue
			}
			info, ok := datesByDay[dayNum]
			if !ok {
				continue
			}
			if codesByEmployee[emp.ID] == nil {
				codesByEmployee[emp.ID] = map[string]codeEntry{}
			}
			codesByEmployee[emp.ID][info.Date] = codeEntry{
				External:    external,
				Pattern:     pattern,
				PatternCode: wpCode,
				RowNumber:   i + 1,
				DayNum:      dayNum,
			}
		}
	}

	employees := memberIDs
	if len(employees) == 0 {
		return 0, 0, errs
	}

	picks := h.rosterPicks(employees, p.Start, p.End)

	// patterns referenced by existing rows, for fallback inheritance
	patternIDs := []int64{}
	for _, empPicks := range picks {
		for _, row := range empPicks {
			if row.WorkPatternID != nil {
				patternIDs = append(patternIDs, *row.WorkPatternID)
			}
		}
	}
	patternMap := map[int64]patternLite{}
	if len(patternIDs) > 0 {
		var pats []patternLite
		h.deps.DB.Table("sch_work_patterns").Select("id, code, name, employee_type, sat_type").
			Where("id IN ?", patternIDs).Scan(&pats)
		for _, p := range pats {
			patternMap[p.ID] = p
		}
	}

	inserted := 0
	updated := 0
	actorAny := any(nil)
	if actor > 0 {
		actorAny = actor
	}
	nowExpr := gorm.Expr("NOW()")

	for _, empID := range employees {
		empPicks := picks[empID]

		// latest pattern in existing rows (by date desc, id desc)
		var pattern *patternLite
		var latest string
		var latestID int64
		for _, row := range empPicks {
			if row.WorkPatternID == nil {
				continue
			}
			if latest == "" || row.Date > latest || (row.Date == latest && row.ID > latestID) {
				latest = row.Date
				latestID = row.ID
				if pat, ok := patternMap[*row.WorkPatternID]; ok {
					p := pat
					pattern = &p
				}
			}
		}

		codes := codesByEmployee[empID]
		for dayNum, info := range datesByDay {
			_ = dayNum
			date := info.Date
			entry, hasCode := codes[date]
			existing := empPicks[date]

			if hasCode {
				effPattern := entry.Pattern
				if effPattern == nil {
					effPattern = pattern
				}
				shift := resolveImportShift(h, entry.External, effPattern, info.Dow)
				if shift == nil {
					errs = append(errs, fmt.Sprintf(
						"Baris %d: Kode '%s' tidak ditemukan untuk WP %s pada tanggal %d.",
						entry.RowNumber, entry.External, entry.PatternCode, entry.DayNum))
					continue
				}
				// Keep the pattern identity even when the shift resolves globally.
				if effPattern == nil && existing != nil && existing.WorkPatternID != nil {
					if pat, ok := patternMap[*existing.WorkPatternID]; ok {
						p := pat
						effPattern = &p
					}
				}
				if effPattern == nil || effPattern.EmployeeType == nil {
					errs = append(errs, fmt.Sprintf(
						"Baris %d: Pola kerja untuk NIP ini tidak diketahui; baris tidak ditulis (work_pattern_type wajib).",
						entry.RowNumber))
					continue
				}
				isSaturday := info.Dow == 6
				isHalfDay := effPattern.SatType == "half" && isSaturday
				isHoliday := shift.IsDayoff || holidaySet[date]
				isSatpam := *effPattern.EmployeeType == "SHIFT"
				shouldOverride := isHoliday && effPattern.Code != "SC" && !isSatpam
				external := entry.External
				if shouldOverride {
					external = "L"
				}
				status := "scheduled"
				if isHoliday && !isSatpam {
					status = "holiday"
				}
				data := map[string]any{
					"shift_id":          shift.ID,
					"work_pattern_id":   effPattern.ID,
					"shift_code":        shift.Code,
					"work_pattern_type": *effPattern.EmployeeType,
					"external_code":     external,
					"is_holiday":        isHoliday,
					"is_sat":            isSaturday,
					"is_sun":            info.Dow == 0,
					"is_half_day":       isHalfDay,
					"status":            status,
					"source":            "import",
					"synced_at":         nowExpr,
				}
				if existing != nil {
					data["updated_by"] = actorAny
					if !h.upsertRoster(w, empID, date, data) {
						return inserted, updated, errs
					}
					updated++
				} else {
					data["created_by"] = actorAny
					if !h.upsertRoster(w, empID, date, data) {
						return inserted, updated, errs
					}
					inserted++
				}
				continue
			}

			if existing != nil {
				continue
			}
			// Blank placeholder row — only with a known pattern (never without
			// work_pattern_type).
			if pattern == nil || pattern.EmployeeType == nil {
				continue
			}
			data := map[string]any{
				"shift_id":          nil,
				"work_pattern_id":   pattern.ID,
				"shift_code":        nil,
				"work_pattern_type": *pattern.EmployeeType,
				"external_code":     nil,
				"is_holiday":        holidaySet[date],
				"is_sat":            info.Dow == 6,
				"is_sun":            info.Dow == 0,
				"is_half_day":       false,
				"status":            "scheduled",
				"source":            "import",
				"created_by":        actorAny,
				"updated_by":        actorAny,
				"synced_at":         nowExpr,
			}
			if !h.upsertRoster(w, empID, date, data) {
				return inserted, updated, errs
			}
			inserted++
		}
	}

	return inserted, updated, errs
}

func resolveImportShift(h *handler, externalCode string, pattern *patternLite, dow int) *shiftLite {
	fetch := func(sql string, args ...any) *shiftLite {
		var rows []shiftLite
		h.deps.DB.Raw(sql, args...).Scan(&rows)
		if len(rows) == 0 {
			return nil
		}
		return &rows[0]
	}
	cols := "id, code, name, external_code, is_dayoff, work_pattern_id"
	base := "SELECT " + cols + " FROM sch_shifts WHERE deleted_at IS NULL"

	if dow == 6 && (pattern == nil || pattern.SatType != "full") {
		if pattern != nil {
			if s := fetch(base+" AND is_weekend = 1 AND work_pattern_id = ? AND external_code = ? ORDER BY id LIMIT 1",
				pattern.ID, externalCode); s != nil {
				return s
			}
			if s := fetch(base+" AND is_weekend = 1 AND work_pattern_id = ? ORDER BY id LIMIT 1",
				pattern.ID); s != nil {
				return s
			}
		} else {
			if s := fetch(base+" AND is_weekend = 1 AND work_pattern_id IS NULL AND external_code = ? ORDER BY id LIMIT 1",
				externalCode); s != nil {
				return s
			}
			if s := fetch(base + " AND is_weekend = 1 AND work_pattern_id IS NULL ORDER BY id LIMIT 1"); s != nil {
				return s
			}
		}
	}

	if pattern != nil {
		if s := fetch(base+" AND work_pattern_id = ? AND external_code = ? ORDER BY id LIMIT 1",
			pattern.ID, externalCode); s != nil {
			return s
		}
	}
	if s := fetch(base+" AND work_pattern_id IS NULL AND external_code = ? ORDER BY id LIMIT 1",
		externalCode); s != nil {
		return s
	}
	return fetch(base+" AND code = ? ORDER BY id LIMIT 1", externalCode)
}

// rosterImportTemplate returns an Excel-friendly CSV template. The importer
// reads the heading row at index 1 and data from row 3, so the template keeps
// row 1 as a title and row 2 as NIP/WP/1..31.
func (h *handler) rosterImportTemplate(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	year := httpx.QueryInt(r, "year", now.Year())
	month := httpx.QueryInt(r, "month", int(now.Month()))
	if month < 1 || month > 12 {
		httpx.Validation(w, map[string][]string{"month": {"The month must be between 1 and 12."}})
		return
	}
	days := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=template-roster-%04d-%02d.csv", year, month))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{fmt.Sprintf("Template Roster %04d-%02d", year, month)})
	header := []string{"NIP", "WP"}
	for d := 1; d <= days; d++ {
		header = append(header, strconv.Itoa(d))
	}
	_ = cw.Write(header)
	_ = cw.Write(make([]string, len(header)))
	cw.Flush()
}

func normalizeHeader(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "ï»¿"))
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	return s
}

// ---------- minimal xlsx + csv reader (stdlib only) ----------

func parseSpreadsheet(reader io.Reader, ext string) ([][]string, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if ext == ".csv" {
		cr := csv.NewReader(bytes.NewReader(data))
		cr.FieldsPerRecord = -1
		cr.TrimLeadingSpace = true
		records, err := cr.ReadAll()
		if err != nil {
			return nil, err
		}
		return records, nil
	}
	return parseXLSX(data)
}

type xlsxShared struct {
	Items []struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}

type xlsxCell struct {
	R  string `xml:"r,attr"`
	T  string `xml:"t,attr"`
	V  string `xml:"v"`
	IS struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"is"`
}

type xlsxSheet struct {
	Rows []struct {
		R     int        `xml:"r,attr"`
		Cells []xlsxCell `xml:"c"`
	} `xml:"sheetData>row"`
}

func parseXLSX(data []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("file bukan xlsx yang valid (simpan ulang sebagai .xlsx)")
	}
	var sharedXML, sheetXML []byte
	sheetByName := ""
	for _, f := range zr.File {
		switch {
		case f.Name == "xl/sharedStrings.xml":
			sharedXML = readZipFile(f)
		case strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml"):
			if sheetXML == nil || f.Name == "xl/worksheets/sheet1.xml" {
				sheetXML = readZipFile(f)
				sheetByName = f.Name
			}
		}
	}
	_ = sheetByName
	if sheetXML == nil {
		return nil, errors.New("worksheet tidak ditemukan di file xlsx")
	}

	shared := []string{}
	if len(sharedXML) > 0 {
		var sst xlsxShared
		if err := xml.Unmarshal(sharedXML, &sst); err != nil {
			return nil, err
		}
		for _, item := range sst.Items {
			if item.T != "" {
				shared = append(shared, item.T)
				continue
			}
			var b strings.Builder
			for _, r := range item.R {
				b.WriteString(r.T)
			}
			shared = append(shared, b.String())
		}
	}

	var sheet xlsxSheet
	if err := xml.Unmarshal(sheetXML, &sheet); err != nil {
		return nil, err
	}

	maxRow := 0
	for _, row := range sheet.Rows {
		if row.R > maxRow {
			maxRow = row.R
		}
	}
	if maxRow == 0 {
		return [][]string{}, nil
	}
	grid := make([][]string, maxRow)
	for _, row := range sheet.Rows {
		if row.R <= 0 {
			continue
		}
		for _, cell := range row.Cells {
			col := columnIndex(cell.R)
			if col < 0 {
				continue
			}
			value := cellValue(cell, shared)
			if grid[row.R-1] == nil {
				grid[row.R-1] = []string{}
			}
			for len(grid[row.R-1]) <= col {
				grid[row.R-1] = append(grid[row.R-1], "")
			}
			grid[row.R-1][col] = value
		}
	}
	for i := range grid {
		if grid[i] == nil {
			grid[i] = []string{}
		}
	}
	return grid, nil
}

func readZipFile(f *zip.File) []byte {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return b
}

func cellValue(cell xlsxCell, shared []string) string {
	switch cell.T {
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(cell.V))
		if err == nil && idx >= 0 && idx < len(shared) {
			return shared[idx]
		}
		return ""
	case "inlineStr":
		if cell.IS.T != "" {
			return cell.IS.T
		}
		var b strings.Builder
		for _, r := range cell.IS.R {
			b.WriteString(r.T)
		}
		return b.String()
	default:
		return cell.V
	}
}

func columnIndex(ref string) int {
	n := 0
	seen := false
	for _, ch := range ref {
		if ch >= 'A' && ch <= 'Z' {
			n = n*26 + int(ch-'A'+1)
			seen = true
		} else if ch >= 'a' && ch <= 'z' {
			n = n*26 + int(ch-'a'+1)
			seen = true
		} else {
			break
		}
	}
	if !seen {
		return -1
	}
	return n - 1
}
