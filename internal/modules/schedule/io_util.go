package schedule

import (
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

// ---------- membaca workbook ----------

type ioSheet struct {
	Name string
	Rows [][]string
}

func readXLSXSheets(data []byte) ([]ioSheet, error) {
	// Raw values avoid locale/number-format drift (mis. sel jam menjadi
	// "8:00:00 AM" atau tanggal terformat); serial Excel tetap diterima
	// parser waktu sebagai pecahan 0–1.
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, err
	}
	defer f.Close()

	names := f.GetSheetList()
	if len(names) == 0 {
		return nil, errors.New("berkas tidak memiliki sheet")
	}
	out := make([]ioSheet, 0, len(names))
	for _, name := range names {
		rows, err := f.GetRows(name)
		if err != nil {
			return nil, err
		}
		out = append(out, ioSheet{Name: name, Rows: rows})
	}
	return out, nil
}

func findSheet(sheets []ioSheet, name string) *ioSheet {
	want := normHeading(name)
	for i := range sheets {
		if normHeading(sheets[i].Name) == want {
			return &sheets[i]
		}
	}
	return nil
}

func normHeading(s string) string {
	lower := strings.ToLower(s)
	var b strings.Builder
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normCodeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

const headerScanLimit = 20

type headerLookup struct {
	idx      int
	hasIndex bool
	missing  []string
}

func findHeaderRow(rows [][]string, required []string) (int, map[string]int, []string) {
	req := make([]string, len(required))
	for i, h := range required {
		req[i] = normHeading(h)
	}

	best := headerLookup{idx: -1, missing: required}
	bestCount := 0
	found := false

	limit := len(rows)
	if limit > headerScanLimit {
		limit = headerScanLimit
	}
	for i := 0; i < limit; i++ {
		rowMap := map[string]int{}
		for c, cell := range rows[i] {
			key := normHeading(cell)
			if key == "" {
				continue
			}
			if _, exists := rowMap[key]; exists {
				continue
			}
			rowMap[key] = c
		}

		count := 0
		missing := []string{}
		for j, key := range req {
			if _, ok := rowMap[key]; ok {
				count++
			} else {
				missing = append(missing, required[j])
			}
		}
		if len(missing) == 0 {
			return i, rowMap, nil
		}
		if count > bestCount {
			bestCount = count
			best = headerLookup{idx: i, missing: missing}
		}
	}
	if bestCount > 0 {
		return -1, nil, best.missing
	}
	_ = found
	return -1, nil, best.missing
}

func cellAt(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func isBlankRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

// ---------- parser nilai sel ----------

func parseImportBool(s string, def bool) (bool, bool) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return def, true
	}
	switch v {
	case "ya", "y", "aktif", "true", "1", "yes", "on":
		return true, true
	case "tidak", "t", "nonaktif", "false", "0", "no", "off":
		return false, true
	}
	return false, false
}

func parseImportInt(s string) (*int64, bool) {
	v := strings.TrimSpace(s)
	if v == "" {
		return nil, true
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		return &n, true
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
		return nil, false
	}
	if f > math.MaxInt64 || f < math.MinInt64 {
		return nil, false
	}
	n := int64(f)
	return &n, true
}

func parseImportTime(s string) (*string, bool) {
	v := strings.TrimSpace(s)
	if v == "" {
		return nil, true
	}

	upper := strings.ToUpper(v)
	suffix := ""
	if strings.HasSuffix(upper, "AM") {
		suffix = "AM"
		upper = strings.TrimSpace(upper[:len(upper)-2])
	} else if strings.HasSuffix(upper, "PM") {
		suffix = "PM"
		upper = strings.TrimSpace(upper[:len(upper)-2])
	}
	v = upper

	if !strings.Contains(v, ":") {
		if suffix != "" {
			return nil, false
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || f < 0 || f >= 1 {
			return nil, false
		}
		seconds := int(math.Round(f * 86400))
		if seconds >= 86400 {
			seconds = 86399
		}
		out := fmt.Sprintf("%02d:%02d:%02d", seconds/3600, (seconds%3600)/60, seconds%60)
		return &out, true
	}

	parts := strings.Split(v, ":")
	if len(parts) != 2 && len(parts) != 3 {
		return nil, false
	}
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return nil, false
		}
		nums[i] = n
	}
	hour, minute, second := nums[0], nums[1], 0
	if len(nums) == 3 {
		second = nums[2]
	}
	if minute > 59 || second > 59 {
		return nil, false
	}
	if suffix != "" {
		if hour < 1 || hour > 12 {
			return nil, false
		}
		if suffix == "AM" {
			if hour == 12 {
				hour = 0
			}
		} else if hour < 12 {
			hour += 12
		}
	} else if hour > 23 {
		return nil, false
	}
	out := fmt.Sprintf("%02d:%02d:%02d", hour, minute, second)
	return &out, true
}

func normalizeImportLabel(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

func parseImportSatType(s string) (string, bool) {
	v := normalizeImportLabel(s)
	if v == "" {
		return "", true
	}
	switch v {
	case "off", "libur", "libur (off)":
		return "off", true
	case "half", "setengah hari", "setengah hari (half)":
		return "half", true
	case "full", "kerja penuh", "kerja penuh (full)":
		return "full", true
	}
	return "", false
}

func parseImportDayType(s string) (string, bool) {
	v := normalizeImportLabel(s)
	if v == "" {
		return "", true
	}
	switch v {
	case "work_day", "kerja":
		return "work_day", true
	case "half_day", "½ hari", "1/2 hari", "half hari":
		return "half_day", true
	case "day_off", "libur":
		return "day_off", true
	case "is_sun", "minggu":
		return "is_sun", true
	}
	return "", false
}

// ---------- label untuk laporan ----------

func boolYaTidak(v bool) string {
	if v {
		return "Ya"
	}
	return "Tidak"
}

func statusLabel(v bool) string {
	if v {
		return "Aktif"
	}
	return "Nonaktif"
}

func satTypeLabel(s string) string {
	switch s {
	case "off":
		return "Libur"
	case "half":
		return "Setengah Hari"
	case "full":
		return "Kerja Penuh"
	}
	return s
}

func dayTypeLabel(s string) string {
	switch s {
	case "work_day":
		return "Kerja"
	case "half_day":
		return "½ Hari"
	case "day_off":
		return "Libur"
	case "is_sun":
		return "Minggu"
	}
	return s
}

var indonesianMonths = []string{
	"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

func formatReportTimestamp(t time.Time) string {
	return fmt.Sprintf("%02d %s %04d %02d:%02d",
		t.Day(), indonesianMonths[int(t.Month())-1], t.Year(), t.Hour(), t.Minute())
}

func formatDBTime(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	raw := strings.TrimSpace(v.String)
	if raw == "" {
		return ""
	}
	if parsed, ok := parseImportTime(raw); ok && parsed != nil {
		return *parsed
	}
	return raw
}

// ---------- workbook laporan ----------

const reportHeaderRow = 4

type reportSheet struct {
	Name     string
	Title    string
	Subtitle string
	Columns  []string
	Rows     [][]any
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func buildReportFile(sheets []reportSheet) (*excelize.File, error) {
	if len(sheets) == 0 {
		return nil, errors.New("tidak ada sheet untuk ditulis")
	}
	f := excelize.NewFile()

	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	subtitleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Italic: true, Size: 10, Color: "#666666"},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	thin := func(color string) []excelize.Border {
		return []excelize.Border{
			{Type: "left", Color: color, Style: 1},
			{Type: "top", Color: color, Style: 1},
			{Type: "right", Color: color, Style: 1},
			{Type: "bottom", Color: color, Style: 1},
		}
	}
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "#FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#1F4E78"}},
		Border:    thin("#BFBFBF"),
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	dataStyle, _ := f.NewStyle(&excelize.Style{
		Border:    thin("#D9D9D9"),
		Alignment: &excelize.Alignment{Vertical: "center"},
	})

	for i, sheet := range sheets {
		name := strings.TrimSpace(sheet.Name)
		if name == "" {
			name = fmt.Sprintf("Sheet%d", i+1)
		}
		if i == 0 {
			_ = f.SetSheetName(f.GetSheetName(0), name)
		} else {
			if _, err := f.NewSheet(name); err != nil {
				return nil, err
			}
		}

		lastCol := len(sheet.Columns)
		if lastCol < 1 {
			lastCol = 1
		}
		lastColName, _ := excelize.ColumnNumberToName(lastCol)

		_ = f.SetCellValue(name, "A1", sheet.Title)
		if lastCol > 1 {
			_ = f.MergeCell(name, "A1", lastColName+"1")
		}
		_ = f.SetCellStyle(name, "A1", lastColName+"1", titleStyle)
		_ = f.SetRowHeight(name, 1, 24)

		_ = f.SetCellValue(name, "A2", sheet.Subtitle)
		if lastCol > 1 {
			_ = f.MergeCell(name, "A2", lastColName+"2")
		}
		_ = f.SetCellStyle(name, "A2", lastColName+"2", subtitleStyle)
		_ = f.SetRowHeight(name, 2, 18)

		head := make([]any, len(sheet.Columns))
		for c, col := range sheet.Columns {
			head[c] = col
		}
		if err := f.SetSheetRow(name, fmt.Sprintf("A%d", reportHeaderRow), &head); err != nil {
			return nil, err
		}
		headerEnd := fmt.Sprintf("%s%d", lastColName, reportHeaderRow)
		_ = f.SetCellStyle(name, fmt.Sprintf("A%d", reportHeaderRow), headerEnd, headerStyle)
		_ = f.SetRowHeight(name, reportHeaderRow, 22)

		for r, row := range sheet.Rows {
			excelRow := reportHeaderRow + 1 + r
			cell, _ := excelize.CoordinatesToCellName(1, excelRow)
			if err := f.SetSheetRow(name, cell, &row); err != nil {
				return nil, err
			}
			_ = f.SetCellStyle(name,
				fmt.Sprintf("A%d", excelRow),
				fmt.Sprintf("%s%d", lastColName, excelRow),
				dataStyle)
		}

		for c := 0; c < lastCol; c++ {
			maxLen := 0
			if c < len(sheet.Columns) {
				maxLen = runeLen(sheet.Columns[c])
			}
			for _, row := range sheet.Rows {
				if c >= len(row) || row[c] == nil {
					continue
				}
				if n := runeLen(fmt.Sprint(row[c])); n > maxLen {
					maxLen = n
				}
			}
			width := float64(maxLen + 2)
			if width < 12 {
				width = 12
			}
			if width > 40 {
				width = 40
			}
			colName, _ := excelize.ColumnNumberToName(c + 1)
			_ = f.SetColWidth(name, colName, colName, width)
		}

		_ = f.SetPanes(name, &excelize.Panes{
			Freeze:      true,
			YSplit:      reportHeaderRow,
			TopLeftCell: fmt.Sprintf("A%d", reportHeaderRow+1),
			ActivePane:  "bottomLeft",
		})

		lastRow := reportHeaderRow + len(sheet.Rows)
		if lastRow < reportHeaderRow {
			lastRow = reportHeaderRow
		}
		_ = f.AutoFilter(name, fmt.Sprintf("A%d:%s%d", reportHeaderRow, lastColName, lastRow), nil)
	}
	f.SetActiveSheet(0)
	return f, nil
}

func writeReportXLSX(w http.ResponseWriter, filename string, sheets []reportSheet) error {
	f, err := buildReportFile(sheets)
	if err != nil {
		return err
	}
	defer f.Close()
	safeName := strings.ReplaceAll(filename, `"`, "")
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+safeName+`"`)
	w.Header().Set("Cache-Control", "no-store")
	return f.Write(w)
}

// ---------- token pratinjau ----------

type importTokenRecord struct {
	UserID  int64
	Path    string
	Name    string
	SHA1    string
	Expires time.Time
}

var scheduleImportTokens = struct {
	sync.Mutex
	m map[string]importTokenRecord
}{m: map[string]importTokenRecord{}}

func newImportToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func sha1Hex(data []byte) string {
	sum := sha1.Sum(data)
	return hex.EncodeToString(sum[:])
}

func savePreviewFile(userID int64, prefix, filename string, data []byte) (token, path string, err error) {
	dir := filepath.Join(os.TempDir(), "hris-schedule-imports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	token = newImportToken()
	path = filepath.Join(dir, fmt.Sprintf("%s-user-%d-%s.xlsx", prefix, userID, token))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", "", err
	}
	rec := importTokenRecord{
		UserID:  userID,
		Path:    path,
		Name:    filename,
		SHA1:    sha1Hex(data),
		Expires: time.Now().Add(60 * time.Minute),
	}
	scheduleImportTokens.Lock()
	if scheduleImportTokens.m == nil {
		scheduleImportTokens.m = map[string]importTokenRecord{}
	}
	scheduleImportTokens.m[token] = rec
	scheduleImportTokens.Unlock()
	return token, path, nil
}

func loadPreviewRecord(token string, userID int64) (importTokenRecord, bool) {
	scheduleImportTokens.Lock()
	rec, ok := scheduleImportTokens.m[token]
	scheduleImportTokens.Unlock()
	if !ok || rec.UserID != userID || time.Now().After(rec.Expires) {
		return importTokenRecord{}, false
	}
	return rec, true
}

func readPreviewFile(rec importTokenRecord) ([]byte, bool) {
	data, err := os.ReadFile(rec.Path)
	if err != nil || sha1Hex(data) != rec.SHA1 {
		return nil, false
	}
	return data, true
}

func dropPreviewRecord(token string) {
	scheduleImportTokens.Lock()
	rec, ok := scheduleImportTokens.m[token]
	if ok {
		delete(scheduleImportTokens.m, token)
	}
	scheduleImportTokens.Unlock()
	if ok && rec.Path != "" {
		_ = os.Remove(rec.Path)
	}
}

func readUploadedXLSX(r *http.Request) (data []byte, filename, errMsg string) {
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		return nil, "", "Berkas tidak bisa dibaca."
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return nil, "", "Berkas wajib dipilih."
	}
	defer file.Close()
	if strings.ToLower(filepath.Ext(header.Filename)) != ".xlsx" {
		return nil, "", "Format berkas harus .xlsx."
	}
	const maxSize = 10 * 1024 * 1024
	if header.Size > maxSize {
		return nil, "", "Berkas terlalu besar (maksimal 10 MB)."
	}
	data, err = io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		return nil, "", "Berkas tidak bisa dibaca."
	}
	if len(data) > maxSize {
		return nil, "", "Berkas terlalu besar (maksimal 10 MB)."
	}
	return data, header.Filename, ""
}
