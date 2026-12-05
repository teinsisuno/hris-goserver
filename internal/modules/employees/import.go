package employees

import (
	"crypto/sha1"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"hris/internal/httpx"
	orgmodule "hris/internal/modules/org"
)

// ---------------------------------------------------------------------------
// Column catalog (ported from EmployeeImportColumns)
// ---------------------------------------------------------------------------

type importField struct {
	Label   string
	Column  string
	Aliases []string
}

var importFields = map[string]importField{
	"nip":                 {"NIP", "A", []string{"nip", "noinduk", "nomorinduk", "nomorindukkaryawan", "nikaryawan"}},
	"name":                {"Nama Lengkap", "B", []string{"namalengkap", "nama", "name", "namakaryawan"}},
	"gender":              {"L/P", "C", []string{"lp", "jeniskelamin", "jk", "gender", "sex"}},
	"nik":                 {"NIK KTP", "D", []string{"nikktp", "nik", "noktp", "nomorktp", "ktp"}},
	"place_of_birth":      {"Tempat Lahir", "E", []string{"tempatlahir", "tempatlahirkota", "tempat"}},
	"date_of_birth":       {"Tanggal Lahir", "F", []string{"tanggallahiryyyymmdd", "tanggallahir", "tgllahir", "birthdate", "dateofbirth"}},
	"religion":            {"Agama", "G", []string{"agama", "religion"}},
	"blood_type":          {"Golongan Darah", "H", []string{"goldarah", "golongandarah", "bloodtype"}},
	"address":             {"Alamat Lengkap", "I", []string{"alamatlengkap", "alamat", "address"}},
	"position":            {"Pekerjaan/Posisi", "J", []string{"pekerjaanposisi", "pekerjaan", "posisi", "jabatan", "position"}},
	"join_date":           {"Tanggal Masuk", "N", []string{"tanggalmasukyyyymmdd", "tanggalmasuk", "tglmasuk", "joindate", "dateofjoining"}},
	"employment_status":   {"Status Kepegawaian", "O", []string{"statuspermanentcontract", "status", "statuskepegawaian", "employmentstatus"}},
	"contract_type":       {"Tipe Kontrak", "AE", []string{"tipekontrak", "jeniskontrak", "contracttype", "pkwtpkwtt"}},
	"payroll_cycle":       {"Tipe Gaji", "P", []string{"tipegajimonthlydaily", "tipegaji", "siklusgaji", "payrollcycle", "tipeupah"}},
	"bank_name":           {"Nama Bank", "Q", []string{"namabank", "bank"}},
	"bank_account_number": {"Nomor Rekening", "R", []string{"nomorrekening", "norekening", "norek", "rekening", "accountnumber"}},
	"bank_account_name":   {"Nama di Rekening", "S", []string{"namadirekening", "namarekening", "pemilikrekening", "accountname"}},
	"bpjs_tk":             {"BPJS Ketenagakerjaan", "AB", []string{"bpjstk", "bpjsketenagakerjaan", "bpjstenagakerjaan", "jamsostek"}},
	"bpjs_ks":             {"BPJS Kesehatan", "AC", []string{"bpjsks", "bpjskesehatan"}},
	"ptkp":                {"PTKP", "AD", []string{"ptkp", "statusptkp"}},
	"family_relation":     {"Hubungan Keluarga", "W", []string{"hubungankeluarga", "hubungan", "relasi", "relationship"}},
	"emergency_name":      {"Nama Kontak Darurat", "X", []string{"namakontakdarurat", "namakontak", "kontakdarurat"}},
	"emergency_gender":    {"L/P Kontak", "Y", []string{"lpkontak", "jeniskelaminkontak", "jkkontak", "genderkontak"}},
	"emergency_phone":     {"No Telp Darurat", "Z", []string{"notelpdarurat", "notelepondarurat", "notelpon", "notelepon", "telpdarurat", "nohpdarurat", "nohp", "phone"}},
}

var importFieldOrder = []string{
	"nip", "name", "gender", "nik", "place_of_birth", "date_of_birth", "religion",
	"blood_type", "address", "position", "join_date", "employment_status", "contract_type",
	"payroll_cycle", "bank_name", "bank_account_number", "bank_account_name",
	"bpjs_tk", "bpjs_ks", "ptkp", "family_relation", "emergency_name",
	"emergency_gender", "emergency_phone",
}

type importGroup struct {
	Key    string
	Label  string
	Fields []string
}

var importGroups = []importGroup{
	{"identitas", "Identitas", []string{"nip", "name", "gender", "nik"}},
	{"biodata", "Biodata", []string{"place_of_birth", "date_of_birth", "religion", "blood_type", "address"}},
	{"penempatan", "Penempatan", []string{"position", "join_date", "employment_status", "contract_type", "payroll_cycle"}},
	{"bank_pajak", "Bank & Pajak", []string{"bank_name", "bank_account_number", "bank_account_name", "bpjs_tk", "bpjs_ks", "ptkp"}},
	{"kontak_darurat", "Kontak Darurat", []string{"family_relation", "emergency_name", "emergency_gender", "emergency_phone"}},
}

var importRequired = map[string]bool{"name": true, "nik": true, "position": true}

var templateHeaders = map[string]string{
	"A": "NIP", "B": "NAMA LENGKAP", "C": "L/P", "D": "NIK KTP", "E": "TEMPAT LAHIR",
	"F": "TANGGAL LAHIR (YYYY-MM-DD)", "G": "AGAMA", "H": "GOL DARAH", "I": "ALAMAT LENGKAP",
	"J": "PEKERJAAN/POSISI", "K": "GAJI POKOK", "L": "PREMI", "M": "TUNJANGAN",
	"N": "TANGGAL MASUK (YYYY-MM-DD)", "O": "STATUS (PERMANENT/CONTRACT)",
	"P": "TIPE GAJI (MONTHLY/DAILY)", "Q": "NAMA BANK", "R": "NOMOR REKENING",
	"S": "NAMA DI REKENING", "T": "NOMOR KONTRAK", "U": "MULAI KONTRAK", "V": "DURASI",
	"W": "HUBUNGAN KELUARGA", "X": "NAMA KONTAK DARURAT", "Y": "L/P KONTAK",
	"Z": "NO TELP DARURAT", "AA": "SHIFT", "AB": "BPJS TK", "AC": "BPJS KS", "AD": "PTKP",
	"AE": "TIPE KONTRAK",
}

var templateHeaderOrder = []string{
	"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O",
	"P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z", "AA", "AB", "AC", "AD", "AE",
}

var unusedLetters = []string{"K", "L", "M", "T", "U", "V", "AA"}

const importPageKey = "admin.employees.import"

type importMode string

const (
	importModeLegacy importMode = "legacy"
	importMode2026   importMode = "karyawan-2026"
)

func parseImportMode(raw string) (importMode, bool) {
	switch importMode(strings.ToLower(strings.TrimSpace(raw))) {
	case "", importModeLegacy:
		return importModeLegacy, true
	case importMode2026:
		return importMode2026, true
	}
	return "", false
}

func importModeLabel(m importMode) string {
	if m == importMode2026 {
		return "Karyawan 2026"
	}
	return "Template Lama"
}

type importColumns struct {
	HeaderRow int
	Map       map[string]string
}

func defaultImportColumns() importColumns {
	m := map[string]string{}
	for field, def := range importFields {
		m[field] = def.Column
	}
	return importColumns{HeaderRow: 1, Map: m}
}

func importColumnsFromSettings(settings map[string]any) importColumns {
	cols := defaultImportColumns()
	if raw, ok := settings["column_map"].(map[string]any); ok {
		for field, value := range raw {
			if _, known := importFields[field]; !known {
				continue
			}
			letter, ok := cleanColumnLetter(value)
			if ok {
				cols.Map[field] = letter
			}
		}
	}
	if raw, ok := settings["header_row"]; ok {
		if n := intValue(raw); n >= 1 && n <= 50 {
			cols.HeaderRow = int(n)
		}
	}
	return cols
}

func (c importColumns) index(field string) int {
	letter := c.Map[field]
	n, err := excelize.ColumnNameToNumber(letter)
	if err != nil || n <= 0 {
		return -1
	}
	return n - 1
}

var letterRe = regexp.MustCompile(`^[A-Za-z]{1,3}$`)

func cleanColumnLetter(v any) (string, bool) {
	s := strings.ToUpper(strings.TrimSpace(fmt.Sprint(v)))
	if !letterRe.MatchString(s) {
		return "", false
	}
	return s, true
}

func (h *handler) importSettings() map[string]any {
	var raw sql.NullString
	h.deps.DB.Raw(`SELECT settings FROM page_settings WHERE page_key = ? AND deleted_at IS NULL LIMIT 1`,
		importPageKey).Scan(&raw)
	out := map[string]any{}
	if raw.Valid && raw.String != "" {
		_ = json.Unmarshal([]byte(raw.String), &out)
	}
	return out
}

func importCatalog(mode importMode) httpx.H {
	fieldsDef := importFields
	fieldOrder := importFieldOrder
	groupsDef := importGroups
	requiredDef := importRequired
	if mode == importMode2026 {
		fieldsDef = importFields2026
		fieldOrder = importFieldOrder2026
		groupsDef = importGroups2026
		requiredDef = importRequired2026
	}

	groups := make([]httpx.H, 0, len(groupsDef))
	for _, group := range groupsDef {
		fields := make([]httpx.H, 0, len(group.Fields))
		for _, field := range group.Fields {
			def := fieldsDef[field]
			fields = append(fields, httpx.H{
				"key": field, "label": def.Label, "column": def.Column,
				"required": requiredDef[field],
			})
		}
		groups = append(groups, httpx.H{"key": group.Key, "label": group.Label, "fields": fields})
	}

	templateColumns := make([]httpx.H, 0, len(templateHeaderOrder))
	unused := make([]httpx.H, 0, len(unusedLetters))
	letterCount := 52
	if mode == importMode2026 {
		letterCount = 31
		for i := 1; i <= letterCount; i++ {
			letter, _ := excelize.ColumnNumberToName(i)
			header := ""
			for _, field := range fieldOrder {
				if fieldsDef[field].Column == letter {
					header = fieldsDef[field].Label
					break
				}
			}
			templateColumns = append(templateColumns, httpx.H{"letter": letter, "header": header})
		}
	} else {
		for _, letter := range templateHeaderOrder {
			templateColumns = append(templateColumns, httpx.H{"letter": letter, "header": templateHeaders[letter]})
		}
		for _, letter := range unusedLetters {
			unused = append(unused, httpx.H{"letter": letter, "header": templateHeaders[letter]})
		}
	}
	letters := make([]string, 0, letterCount)
	for i := 1; i <= letterCount; i++ {
		name, _ := excelize.ColumnNumberToName(i)
		letters = append(letters, name)
	}

	return httpx.H{
		"page_key":           importPageKey,
		"default_header_row": 1,
		"max_header_row":     50,
		"letters":            letters,
		"template_columns":   templateColumns,
		"unused_columns":     unused,
		"groups":             groups,
		"mode":               string(mode),
		"label":              importModeLabel(mode),
		"fixed_mapping":      mode == importMode2026,
		"header_row":         1,
	}
}

func (h *handler) importColumns(w http.ResponseWriter, r *http.Request) {
	mode, ok := parseImportMode(r.URL.Query().Get("mode"))
	if !ok {
		httpx.Err(w, http.StatusUnprocessableEntity, "Mode template tidak dikenal.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": importCatalog(mode)})
}

// ---------------------------------------------------------------------------
// Preview / store
// ---------------------------------------------------------------------------

const importExpiredMessage = "Pratinjau sudah kedaluwarsa atau bukan milik Anda. Unggah ulang berkasnya."

func (h *handler) importPreview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		respondErrors(w, fieldErrors{"file": {"The file field is required."}})
		return
	}
	header := files[0]
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(header.Filename)), ".")
	if !inList(ext, []string{"xlsx", "xls", "csv"}) {
		respondErrors(w, fieldErrors{"file": {"The file must be a file of type: xlsx, xls, csv."}})
		return
	}
	if header.Size > 10240*1024 {
		respondErrors(w, fieldErrors{"file": {"The file may not be greater than 10240 kilobytes."}})
		return
	}
	mode, modeOK := parseImportMode(r.FormValue("mode"))
	if !modeOK {
		httpx.Err(w, http.StatusUnprocessableEntity, "Mode template tidak dikenal.")
		return
	}

	userID := h.currentUserID(r)
	dir := importTempDir()
	path := filepath.Join(dir, fmt.Sprintf("user-%d.%s", userID, ext))
	_ = os.Remove(path)
	if err := copyMultipartFile(header, path); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Berkas gagal disimpan.")
		return
	}

	cols := defaultColumns2026()
	if mode == importModeLegacy {
		cols = importColumnsFromSettings(h.importSettings())
	}
	analysis, err := h.analyseForMode(path, mode, cols)
	if err != nil {
		_ = os.Remove(path)
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca: "+err.Error())
		return
	}
	if analysis.HeaderError != "" {
		_ = os.Remove(path)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}

	sha, _ := fileSHA1(path)
	token := importTokenValue()
	h.token.put(token, importToken{
		UserID: userID, Path: path, Name: header.Filename, SHA1: sha, Mode: mode, Columns: cols,
	})

	deptCount := len(analysis.Requirements.Departments)
	posCount := len(analysis.Requirements.Positions)
	if mode == importMode2026 && analysis.Requirements2026 != nil {
		deptCount = len(analysis.Requirements2026.Departments)
		posCount = len(analysis.Requirements2026.Positions)
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"token": token,
		"mode":  string(mode),
		"file": httpx.H{
			"name": header.Filename, "size": header.Size,
			"blank_rows": analysis.BlankRows, "header_row": cols.HeaderRow,
			"headers": analysis.Headers,
		},
		"mapping":           cols.Map,
		"mapping_warnings":  analysis.Warnings,
		"suggested_mapping": analysis.Suggestions,
		"summary":           analysis.Summary,
		"organization": httpx.H{
			"departments": deptCount,
			"positions":   posCount,
		},
		"rows": analysis.PreviewRows(),
	}})
}

func copyMultipartFile(header *multipart.FileHeader, path string) error {
	src, err := header.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, src)
	return err
}

func (h *handler) importStore(w http.ResponseWriter, r *http.Request) {
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	token := p.str("token")
	if len(token) != 48 {
		respondErrors(w, fieldErrors{"token": {"The token must be 48 characters."}})
		return
	}
	record, ok := h.token.get(token)
	if !ok || record.UserID != h.currentUserID(r) {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	if _, err := os.Stat(record.Path); err != nil {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	sha, _ := fileSHA1(record.Path)
	if sha != record.SHA1 {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}

	analysis, err := h.analyseForMode(record.Path, record.Mode, record.Columns)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca: "+err.Error())
		return
	}
	if analysis.HeaderError != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}

	result, err := h.commitImport(analysis, record.Name)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Impor gagal disimpan: "+err.Error())
		return
	}
	_ = os.Remove(record.Path)
	h.token.delete(token)

	message := fmt.Sprintf("%d karyawan berhasil diimpor.", result["saved"])
	if failed := result["failed"].([]httpx.H); len(failed) > 0 {
		message += fmt.Sprintf(" %d baris gagal disimpan.", len(failed))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data": httpx.H{
			"saved":       result["saved"],
			"failed":      result["failed"],
			"departments": result["departments"],
			"positions":   result["positions"],
			"summary":     analysis.Summary,
		},
	})
}

// ---------------------------------------------------------------------------
// Analysis
// ---------------------------------------------------------------------------

type importRow struct {
	Row            int                   `json:"row"`
	Nip            any                   `json:"nip"`
	Nik            any                   `json:"nik"`
	Name           any                   `json:"name"`
	DepartmentCode any                   `json:"department_code"`
	DepartmentName any                   `json:"department_name"`
	PositionName   any                   `json:"position_name"`
	JoinDate       any                   `json:"join_date"`
	EndDate        any                   `json:"end_date"`
	Status         string                `json:"status"`
	Messages       []string              `json:"messages"`
	Payload        map[string]any        `json:"payload"`
	Employee2026   *importedEmployee2026 `json:"-"`
}

type importRequirements struct {
	Departments []httpx.H
	Positions   []httpx.H
}

type importAnalysis struct {
	Mode             importMode
	Rows             []importRow
	Headers          map[string]any
	BlankRows        int
	HeaderError      string
	Warnings         []httpx.H
	Suggestions      map[string]string
	Summary          map[string]int
	Requirements     importRequirements
	Requirements2026 *importRequirements2026
}

func (a *importAnalysis) PreviewRows() []httpx.H {
	out := make([]httpx.H, 0, len(a.Rows))
	for _, row := range a.Rows {
		out = append(out, httpx.H{
			"row": row.Row, "nip": row.Nip, "nik": row.Nik, "name": row.Name,
			"department_code": row.DepartmentCode, "department_name": row.DepartmentName,
			"position_name": row.PositionName, "join_date": row.JoinDate,
			"end_date": row.EndDate,
			"status":   row.Status, "messages": row.Messages,
		})
	}
	return out
}

func (h *handler) analyseImport(path string, cols importColumns) (*importAnalysis, error) {
	grid, err := readSpreadsheet(path)
	if err != nil {
		return nil, err
	}
	analysis := &importAnalysis{
		Headers: map[string]any{}, Suggestions: map[string]string{},
		Summary: map[string]int{"total": 0, "ok": 0, "peringatan": 0, "gagal": 0, "dilewati": 0},
	}

	headerIndex := cols.HeaderRow - 1
	if headerIndex < 0 || headerIndex >= len(grid) {
		analysis.HeaderError = fmt.Sprintf(
			"Baris header (%d) melewati baris terakhir berkas, atau berkasnya kosong. Periksa pengaturan \"Baris Header\" pada panel pengaturan halaman.",
			cols.HeaderRow)
		return analysis, nil
	}
	header := grid[headerIndex]
	headerLetters := make([]string, len(header))
	for i := range header {
		name, _ := excelize.ColumnNumberToName(i + 1)
		headerLetters[i] = name
		analysis.Headers[name] = strOrNil(strings.TrimSpace(header[i]))
	}

	analysis.Warnings = importWarnings(cols, header)
	analysis.Suggestions = importSuggestions(cols, header)

	statusSet := loadKonstanta(h.deps.DB, grupEmploymentStatus)
	cycleSet := loadKonstanta(h.deps.DB, grupPayrollCycle)

	// First pass: collect NIK/NIP so the "already exists" lookup is one query.
	var candidates []importCandidate
	for i := headerIndex + 1; i < len(grid); i++ {
		data := grid[i]
		if isBlankImportRow(data, cols) {
			analysis.BlankRows++
			continue
		}
		candidates = append(candidates, importCandidate{row: i + 1, data: data})
	}

	existing := h.importExistingLookup(candidates, cols)

	seenNik := map[string]int{}
	seenNip := map[string]int{}
	for _, c := range candidates {
		analysis.Rows = append(analysis.Rows, analyseImportRow(c.row, c.data, cols, seenNik, seenNip, existing, statusSet, cycleSet))
	}

	for _, row := range analysis.Rows {
		analysis.Summary["total"]++
		analysis.Summary[row.Status]++
	}

	depts := map[string]httpx.H{}
	positions := map[string]httpx.H{}
	for _, row := range analysis.Rows {
		code, _ := row.DepartmentCode.(string)
		if code == "" || row.Status == "gagal" {
			continue
		}
		depts[code] = httpx.H{"code": code, "name": positionDepartments[code]}
		if name, ok := row.PositionName.(string); ok && name != "" {
			positions[name] = httpx.H{
				"code": importPositionCode(name), "name": name, "department_code": code,
			}
		}
	}
	analysis.Requirements.Departments = mapValues(depts)
	analysis.Requirements.Positions = mapValues(positions)
	return analysis, nil
}

func mapValues(m map[string]httpx.H) []httpx.H {
	out := make([]httpx.H, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func isBlankImportRow(data []string, cols importColumns) bool {
	for _, field := range []string{"name", "nik", "nip"} {
		if importText(fieldValue(data, cols.index(field))) != nil {
			return false
		}
	}
	return true
}

func fieldValue(data []string, index int) any {
	if index < 0 || index >= len(data) {
		return nil
	}
	return data[index]
}

func importText(v any) *string {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(fmt.Sprint(v))
	if s == "" {
		return nil
	}
	return &s
}

type existingLookup struct {
	Nik map[string]string
	Nip map[string]string
}

type importCandidate struct {
	row  int
	data []string
}

func (h *handler) importExistingLookup(candidates []importCandidate, cols importColumns) existingLookup {
	out := existingLookup{Nik: map[string]string{}, Nip: map[string]string{}}
	var niks, nips []string
	seenNik := map[string]bool{}
	seenNip := map[string]bool{}
	for _, c := range candidates {
		if v := importText(fieldValue(c.data, cols.index("nik"))); v != nil && !seenNik[*v] {
			seenNik[*v] = true
			niks = append(niks, *v)
		}
		if v := importText(fieldValue(c.data, cols.index("nip"))); v != nil && !seenNip[*v] {
			seenNip[*v] = true
			nips = append(nips, *v)
		}
	}
	if len(niks) == 0 && len(nips) == 0 {
		return out
	}
	query := `SELECT nik, nip, name, employee_code, deleted_at FROM employees WHERE `
	args := []any{}
	parts := []string{}
	if len(niks) > 0 {
		parts = append(parts, "nik IN ("+inPlaceholders(len(niks))+")")
		args = append(args, stringsToAny(niks)...)
	}
	if len(nips) > 0 {
		parts = append(parts, "nip IN ("+inPlaceholders(len(nips))+")")
		args = append(args, stringsToAny(nips)...)
	}
	query += strings.Join(parts, " OR ")
	var rows []struct {
		Nik          sql.NullString `gorm:"column:nik"`
		Nip          sql.NullString `gorm:"column:nip"`
		Name         string         `gorm:"column:name"`
		EmployeeCode string         `gorm:"column:employee_code"`
		DeletedAt    sql.NullTime   `gorm:"column:deleted_at"`
	}
	h.deps.DB.Raw(query, args...).Scan(&rows)
	for _, row := range rows {
		desc := row.Name + " (" + row.EmployeeCode + ")"
		if row.DeletedAt.Valid {
			desc += " — sudah dihapus"
		}
		if row.Nik.Valid {
			out.Nik[row.Nik.String] = desc
		}
		if row.Nip.Valid {
			out.Nip[row.Nip.String] = desc
		}
	}
	return out
}

func stringsToAny(list []string) []any {
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = v
	}
	return out
}

func analyseImportRow(sheetRow int, data []string, cols importColumns,
	seenNik, seenNip map[string]int, existing existingLookup,
	statusSet, cycleSet konstantaSet) importRow {

	messages := []string{}
	status := "ok"
	warn := func(message string) {
		messages = append(messages, message)
		if status == "ok" {
			status = "peringatan"
		}
	}
	fail := func(message string) {
		messages = append(messages, message)
		status = "gagal"
	}

	namePtr := importText(fieldValue(data, cols.index("name")))
	nikPtr := importText(fieldValue(data, cols.index("nik")))
	nipPtr := importText(fieldValue(data, cols.index("nip")))

	var name, nik, nip any
	if namePtr != nil {
		name = *namePtr
	}
	if nikPtr != nil {
		nik = *nikPtr
	}
	if nipPtr != nil {
		nip = *nipPtr
	}

	if namePtr == nil {
		fail("Nama kosong.")
	}
	if nikPtr == nil {
		fail("NIK kosong.")
	} else if len(*nikPtr) != 16 || !isDigits(*nikPtr) {
		fail(fmt.Sprintf("NIK '%s' bukan 16 digit.", *nikPtr))
	} else if prev, ok := seenNik[*nikPtr]; ok {
		fail(fmt.Sprintf("NIK %s sudah dipakai baris %d.", *nikPtr, prev))
	} else if desc, ok := existing.Nik[*nikPtr]; ok {
		status = "dilewati"
		messages = append(messages, fmt.Sprintf("NIK %s sudah terdaftar sebagai %s.", *nikPtr, desc))
	} else {
		seenNik[*nikPtr] = sheetRow
	}

	if status != "dilewati" {
		if nipPtr == nil {
			warn("NIP belum ada.")
		} else if prev, ok := seenNip[*nipPtr]; ok {
			warn(fmt.Sprintf("NIP %s ganda di berkas (baris %d); dikosongkan.", *nipPtr, prev))
			nip = nil
		} else if desc, ok := existing.Nip[*nipPtr]; ok {
			warn(fmt.Sprintf("NIP %s sudah dipakai %s; dikosongkan.", *nipPtr, desc))
			nip = nil
		} else {
			seenNip[*nipPtr] = sheetRow
		}
	}

	gender := importGender(fieldValue(data, cols.index("gender")))
	if gender == nil && status != "dilewati" {
		warn("Jenis kelamin kosong atau tidak dikenali.")
	}
	dateOfBirth := importParseDate(fieldValue(data, cols.index("date_of_birth")))
	if dateOfBirth != "" && dateOfBirth > today() {
		warn(fmt.Sprintf("Tanggal lahir %s berada di masa depan.", dateOfBirth))
	}

	rawPosition := importText(fieldValue(data, cols.index("position")))
	var positionName any
	departmentCode := ""
	if rawPosition != nil {
		canonical := positionCanonical(*rawPosition)
		if code, ok := positionDepartments2[canonical]; ok {
			departmentCode = code
			positionName = canonical
		}
	}
	if rawPosition == nil {
		warn("Jabatan kosong.")
	} else if departmentCode == "" {
		warn(fmt.Sprintf("Jabatan '%s' belum terdaftar; dikosongkan.", *rawPosition))
	}

	joinDate := importParseDate(fieldValue(data, cols.index("join_date")))
	if joinDate == "" {
		warn("Tanggal masuk belum ada — karyawan masuk kolam Belum Ditempatkan.")
	} else if joinDate > today() {
		warn(fmt.Sprintf("Tanggal masuk %s berada di masa depan.", joinDate))
	}

	rawStatus := importText(fieldValue(data, cols.index("employment_status")))
	employmentStatus := ""
	if rawStatus != nil {
		employmentStatus = importEmploymentStatus(*rawStatus)
		if employmentStatus == "" || !statusSet.has(employmentStatus) {
			warn(fmt.Sprintf("Status '%s' tidak dikenali; dikosongkan.", *rawStatus))
			employmentStatus = ""
		}
	} else {
		warn("Status kepegawaian kosong.")
	}
	payrollCycle := ""
	if raw := importText(fieldValue(data, cols.index("payroll_cycle"))); raw != nil {
		payrollCycle = importPayrollCycle(*raw)
		if payrollCycle != "" && !cycleSet.has(payrollCycle) {
			payrollCycle = ""
		}
	}

	contractType := ""
	if raw := importText(fieldValue(data, cols.index("contract_type"))); raw != nil {
		contractType = importContractType(*raw)
		if contractType == "" {
			warn(fmt.Sprintf("Tipe kontrak '%s' tidak dikenali; dikosongkan.", *raw))
		}
	}
	if contractType == "" {
		if derived := defaultContractType(employmentStatus); derived != "" {
			contractType = derived
			messages = append(messages, "Tipe kontrak kosong; diturunkan dari status kepegawaian: "+derived+".")
		}
	}

	family := importFamily(data, cols, warn, status)

	profile := map[string]any{}
	if gender != nil {
		profile["gender"] = *gender
	}
	for _, pair := range [][2]string{
		{"place_of_birth", "place_of_birth"}, {"address", "address"},
		{"bank_name", "bank_name"}, {"bank_account_number", "bank_account_number"},
		{"bank_account_name", "bank_account_name"},
	} {
		if v := importText(fieldValue(data, cols.index(pair[0]))); v != nil {
			profile[pair[1]] = *v
		}
	}
	if dateOfBirth != "" {
		profile["date_of_birth"] = dateOfBirth
	}
	if v := importText(fieldValue(data, cols.index("religion"))); v != nil {
		profile["religion"] = importReligion(*v)
	}
	if v := importText(fieldValue(data, cols.index("blood_type"))); v != nil {
		profile["blood_type"] = strings.ToUpper(*v)
	}
	if nikPtr != nil {
		profile["npwp"] = *nikPtr
		profile["has_npwp"] = true
	}
	if v := importText(fieldValue(data, cols.index("bpjs_tk"))); v != nil {
		profile["bpjs_ketenagakerjaan"] = *v
	}
	if v := importText(fieldValue(data, cols.index("bpjs_ks"))); v != nil {
		profile["bpjs_kesehatan"] = *v
	}
	if v := importText(fieldValue(data, cols.index("ptkp"))); v != nil {
		profile["ptkp"] = strings.ToUpper(strings.ReplaceAll(*v, " ", ""))
	}

	row := importRow{
		Row: sheetRow, Nip: nip, Nik: nik, Name: name, Status: status, Messages: messages,
		JoinDate: strOrNil(joinDate),
	}
	if departmentCode != "" {
		row.DepartmentCode = departmentCode
		row.DepartmentName = positionDepartments[departmentCode]
	}
	row.PositionName = positionName
	row.Payload = map[string]any{
		"employee": map[string]any{"nip": nip, "nik": nik, "name": name},
		"profile":  profile,
		"work_history": map[string]any{
			"department_code": departmentCode, "position_name": positionName,
			"employment_status": employmentStatus, "contract_type": contractType,
			"payroll_cycle": payrollCycle, "start_date": strOrNil(joinDate),
		},
		"family": family,
	}
	return row
}

func importFamily(data []string, cols importColumns, warn func(string), status string) map[string]any {
	if status == "gagal" || status == "dilewati" {
		return nil
	}
	rawRelation := importText(fieldValue(data, cols.index("family_relation")))
	contactName := importText(fieldValue(data, cols.index("emergency_name")))
	if rawRelation != nil && strings.ToUpper(strings.TrimSpace(*rawRelation)) == "DIRI SENDIRI" {
		warn("Kontak darurat \"DIRI SENDIRI\" dilewati — itu karyawannya sendiri.")
		return nil
	}
	if contactName == nil {
		return nil
	}
	if rawRelation == nil {
		warn("Hubungan kontak darurat kosong; diisi \"Lainnya\".")
	}
	contactGender := importGender(fieldValue(data, cols.index("emergency_gender")))
	if contactGender == nil {
		warn("Jenis kelamin kontak darurat kosong; diisi L.")
		lg := "L"
		contactGender = &lg
	}
	relation := "other"
	if rawRelation != nil {
		relation = importFamilyRelation(*rawRelation)
	}
	family := map[string]any{
		"relation": relation, "name": *contactName, "gender": *contactGender,
		"is_emergency_contact": true, "is_dependent": false,
	}
	if phone := importText(fieldValue(data, cols.index("emergency_phone"))); phone != nil {
		family["emergency_phone"] = *phone
	}
	return family
}

// ---------------------------------------------------------------------------
// Header warnings / suggestions
// ---------------------------------------------------------------------------

func normalizeHeader(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func importWarnings(cols importColumns, header []string) []httpx.H {
	warnings := []httpx.H{}
	used := map[string]string{}
	for _, field := range importFieldOrder {
		letter := cols.Map[field]
		index := cols.index(field)
		label := importFields[field].Label
		if index < 0 || index >= len(header) {
			if importRequired[field] {
				warnings = append(warnings, httpx.H{
					"field": field, "label": label, "letter": letter, "header": nil,
					"reason": "missing_column",
				})
			}
			continue
		}
		if prev, ok := used[letter]; ok {
			warnings = append(warnings, httpx.H{
				"field": field, "label": label + " (" + prev + ")", "letter": letter,
				"header": strOrNil(header[index]), "reason": "duplicate_column",
			})
			continue
		}
		used[letter] = label
		text := strings.TrimSpace(header[index])
		if text == "" {
			continue
		}
		normalized := normalizeHeader(text)
		matched := false
		for _, alias := range importFields[field].Aliases {
			if alias == normalized {
				matched = true
				break
			}
		}
		if !matched {
			warnings = append(warnings, httpx.H{
				"field": field, "label": label, "letter": letter,
				"header": text, "reason": "header_mismatch",
			})
		}
	}
	return warnings
}

func importSuggestions(cols importColumns, header []string) map[string]string {
	suggestions := map[string]string{}
	for index, text := range header {
		normalized := normalizeHeader(text)
		if normalized == "" {
			continue
		}
		letter, _ := excelize.ColumnNumberToName(index + 1)
		for _, field := range importFieldOrder {
			for _, alias := range importFields[field].Aliases {
				if alias == normalized && cols.Map[field] != letter {
					suggestions[field] = letter
				}
			}
		}
	}
	return suggestions
}

// ---------------------------------------------------------------------------
// Spreadsheet reading
// ---------------------------------------------------------------------------

func readSpreadsheet(path string) ([][]string, error) {
	if strings.EqualFold(filepath.Ext(path), ".csv") {
		return readCSV(path)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("berkas tidak punya worksheet")
	}
	return f.GetRows(sheets[0])
}

func readCSV(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	// Detect semicolon-separated files (common in Indonesian exports).
	if len(rows) > 0 && len(rows[0]) == 1 && strings.Contains(rows[0][0], ";") {
		if _, err := f.Seek(0, 0); err != nil {
			return nil, err
		}
		reader = csv.NewReader(f)
		reader.Comma = ';'
		reader.FieldsPerRecord = -1
		return reader.ReadAll()
	}
	return rows, nil
}

// ---------------------------------------------------------------------------
// Commit
// ---------------------------------------------------------------------------

func (h *handler) commitImport(analysis *importAnalysis, sourceName string) (map[string]any, error) {
	if analysis.Mode == importMode2026 {
		return h.commitImport2026(analysis, sourceName)
	}
	departmentIDs, positionIDs, created, err := h.ensureImportOrganization(analysis.Requirements)
	if err != nil {
		return nil, err
	}

	failed := []httpx.H{}
	saved := 0
	for _, row := range analysis.Rows {
		if row.Status != "ok" && row.Status != "peringatan" {
			continue
		}
		if err := h.writeImportedEmployee(row, departmentIDs, positionIDs, sourceName); err != nil {
			failed = append(failed, httpx.H{
				"row": row.Row, "name": row.Name, "message": err.Error(),
			})
			continue
		}
		saved++
	}

	return map[string]any{
		"saved": saved, "failed": failed,
		"departments": created["departments"], "positions": created["positions"],
	}, nil
}

func (h *handler) ensureImportOrganization(req importRequirements) (map[string]int64, map[string]int64, map[string]int, error) {
	departmentIDs := map[string]int64{}
	positionIDs := map[string]int64{}
	created := map[string]int{"departments": 0, "positions": 0}
	service := orgmodule.NewService(h.deps.DB)

	var parentID sql.NullInt64
	h.deps.DB.Raw(`SELECT id FROM departments WHERE code = 'BOD' AND deleted_at IS NULL LIMIT 1`).Scan(&parentID)

	for _, item := range req.Departments {
		code := fmt.Sprint(item["code"])
		name := fmt.Sprint(item["name"])
		var row struct {
			ID        int64        `gorm:"column:id"`
			DeletedAt sql.NullTime `gorm:"column:deleted_at"`
		}
		h.deps.DB.Raw(`SELECT id, deleted_at FROM departments WHERE code = ? LIMIT 1`, code).Scan(&row)
		if row.ID == 0 {
			id, err := service.CreateDepartment(uuid4(), code, name, parentID)
			if err != nil {
				return nil, nil, nil, err
			}
			row.ID = id
			created["departments"]++
		} else {
			if err := service.RestoreDepartment(row.ID, name); err != nil {
				return nil, nil, nil, err
			}
		}
		departmentIDs[code] = row.ID
	}

	for _, item := range req.Positions {
		name := fmt.Sprint(item["name"])
		code := fmt.Sprint(item["code"])
		departmentCode := fmt.Sprint(item["department_code"])
		departmentID := departmentIDs[departmentCode]
		if departmentID == 0 {
			continue
		}
		var row struct {
			ID        int64        `gorm:"column:id"`
			Name      string       `gorm:"column:name"`
			DeletedAt sql.NullTime `gorm:"column:deleted_at"`
		}
		h.deps.DB.Raw(`SELECT id, name, deleted_at FROM positions WHERE department_id = ? AND name = ? LIMIT 1`,
			departmentID, name).Scan(&row)
		if row.ID == 0 {
			var byCode struct {
				ID        int64        `gorm:"column:id"`
				Name      string       `gorm:"column:name"`
				DeletedAt sql.NullTime `gorm:"column:deleted_at"`
			}
			h.deps.DB.Raw(`SELECT id, name, deleted_at FROM positions WHERE code = ? LIMIT 1`, code).Scan(&byCode)
			if byCode.ID != 0 && byCode.Name == name {
				row.ID, row.Name, row.DeletedAt = byCode.ID, byCode.Name, byCode.DeletedAt
			} else if byCode.ID != 0 {
				// Code belongs to a different position; suffix this one so the
				// existing position is not silently renamed (same rule as the
				// Laravel freePositionCode()).
				sum := sha1.Sum([]byte(name))
				suffix := hex.EncodeToString(sum[:])[:6]
				code = strings.TrimSuffix(code, "-")
				if len(code) > 42 {
					code = code[:42]
				}
				code = code + "-" + suffix
			}
		}
		if row.ID == 0 {
			id, err := service.CreatePosition(uuid4(), departmentID, code, name)
			if err != nil {
				return nil, nil, nil, err
			}
			row.ID = id
			created["positions"]++
		} else {
			if err := service.RestorePositionInDepartment(row.ID, departmentID, name); err != nil {
				return nil, nil, nil, err
			}
		}
		positionIDs[name] = row.ID
	}
	return departmentIDs, positionIDs, created, nil
}

func (h *handler) writeImportedEmployee(row importRow, departmentIDs, positionIDs map[string]int64, sourceName string) error {
	return h.deps.DB.Transaction(func(tx *gorm.DB) error {
		code, err := nextEmployeeCode(tx)
		if err != nil {
			return err
		}
		employee := row.Payload["employee"].(map[string]any)
		res := tx.Exec(`INSERT INTO employees
			(uuid, employee_code, nip, nik, name, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 1, NOW(), NOW())`,
			uuid4(), code, employee["nip"], employee["nik"], employee["name"])
		if res.Error != nil {
			return res.Error
		}
		var employeeID int64
		if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&employeeID).Error; err != nil {
			return err
		}

		profile := row.Payload["profile"].(map[string]any)
		cols := []string{"uuid", "employee_id"}
		args := []any{uuid4(), employeeID}
		for _, field := range []string{
			"gender", "place_of_birth", "date_of_birth", "religion", "blood_type",
			"address", "npwp", "has_npwp", "bank_name", "bank_account_number",
			"bank_account_name", "bpjs_ketenagakerjaan", "bpjs_kesehatan", "ptkp",
		} {
			if v, ok := profile[field]; ok {
				cols = append(cols, field)
				args = append(args, v)
			}
		}
		placeholders := make([]string, len(cols))
		for i := range cols {
			placeholders[i] = "?"
		}
		if err := tx.Exec("INSERT INTO employee_profiles ("+strings.Join(cols, ", ")+
			", created_at, updated_at) VALUES ("+strings.Join(placeholders, ", ")+", NOW(), NOW())", args...).Error; err != nil {
			return err
		}

		work := row.Payload["work_history"].(map[string]any)
		if start, ok := work["start_date"].(string); ok && start != "" {
			departmentCode, _ := work["department_code"].(string)
			positionName, _ := work["position_name"].(string)
			var departmentID, positionID any
			if id := departmentIDs[departmentCode]; id > 0 {
				departmentID = id
			}
			if id := positionIDs[positionName]; id > 0 {
				positionID = id
			}
			if err := tx.Exec(`INSERT INTO employee_work_histories
				(uuid, employee_id, work_base_id, department_id, position_id, employment_status,
				 contract_type, payroll_cycle, start_date, end_date, tenure_start_date, change_reason, notes,
				 created_at, updated_at)
				VALUES (?, ?, NULL, ?, ?, ?, ?, ?, ?, NULL, ?, 'initial', ?, NOW(), NOW())`,
				uuid4(), employeeID, departmentID, positionID,
				nilIfEmpty(stringValue(work["employment_status"])),
				nilIfEmpty(stringValue(work["contract_type"])),
				nilIfEmpty(stringValue(work["payroll_cycle"])),
				start, start, "Impor Excel: "+sourceName).Error; err != nil {
				return err
			}
			if err := syncActivePeriod(tx, employeeID); err != nil {
				return err
			}
		}

		if family, ok := row.Payload["family"].(map[string]any); ok && family != nil {
			if err := tx.Exec(`INSERT INTO employee_families
				(uuid, employee_id, relation, name, gender, emergency_phone,
				 is_dependent, is_emergency_contact, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, 0, 1, NOW(), NOW())`,
				uuid4(), employeeID, family["relation"], family["name"], family["gender"],
				family["emergency_phone"]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Import normalizers (ported)
// ---------------------------------------------------------------------------

var positionDepartments = map[string]string{
	"PRD": "Printing Production", "FNS": "Finishing", "QAC": "Quality Control",
	"INK": "Ink & Color", "SMP": "Sample & Design", "ADM": "Administration",
	"GA": "General Affairs", "MKT": "Marketing", "MNT": "Maintenance", "HRD": "Human Resources",
}

var positionAliases = map[string]string{
	"OPERATOR HAND PRINT": "OPERATOR HANDPRINT",
	"CHIEFF MIXING":       "CHIEF MIXING",
}

var positionDepartments2 = map[string]string{
	"OPERATOR AUTOPRINT": "PRD", "OPERATOR HANDPRINT": "PRD", "AUTO PRINT": "PRD",
	"SCREEN": "PRD", "MANDOR AUTO PRINT": "PRD", "SUPERVISOR PRINT": "PRD",
	"SUPERVISOR AUTO PRINT": "PRD", "CHIEF AUTOPRINT": "PRD", "CHIEF PRODUKSI": "PRD",
	"MANAGER PRODUKSI": "PRD", "MANAGER FACTORY": "PRD",
	"OPERATOR TEMPEL": "FNS", "SUPERVISOR TEMPEL": "FNS", "FINISHING": "FNS",
	"QUALITY CONTROL LINE": "QAC", "QUALITY CONTROL": "QAC",
	"MANAGER QUALITY CONTROL": "QAC", "LAB": "QAC",
	"MIXING TINTA": "INK", "TINTA": "INK", "CHIEF MIXING": "INK",
	"PRINT SAMPLE": "SMP", "SAMPLE": "SMP", "HELPER SAMPLE": "SMP",
	"SHIPING SAMPLE": "SMP", "DESIGN": "SMP",
	"ADMINISTRASI": "ADM", "ADM": "ADM", "ADM SJ": "ADM", "ADMIN GUDANG": "ADM",
	"UMUM": "GA", "SUPPORTING": "GA", "SECURITY": "GA", "DRIVER": "GA",
	"MERCHANDISER": "MKT", "MAINTENANCE": "MNT", "HRD": "HRD", "HRGA": "HRD",
}

func positionCanonical(position string) string {
	normalized := strings.ToUpper(strings.Join(strings.Fields(position), " "))
	if alias, ok := positionAliases[normalized]; ok {
		return alias
	}
	return normalized
}

func importPositionCode(name string) string {
	upper := strings.ToUpper(name)
	var b strings.Builder
	prevDash := false
	for _, r := range upper {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteRune('-')
			prevDash = true
		}
	}
	code := "POS-" + strings.Trim(b.String(), "-")
	if len(code) > 50 {
		code = code[:50]
	}
	return code
}

func importGender(v any) *string {
	s := importText(v)
	if s == nil {
		return nil
	}
	upper := strings.ToUpper(*s)
	if upper == "L" || upper == "P" {
		return &upper
	}
	return nil
}

func importParseDate(v any) string {
	if v == nil {
		return ""
	}
	if f, ok := v.(float64); ok && f > 0 {
		return excelSerialDate(f)
	}
	s := strings.TrimSpace(fmt.Sprint(v))
	if s == "" {
		return ""
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 0 && n < 100000 {
		return excelSerialDate(n)
	}
	// Day-first numeric forms (25/06/2025, 1-2-2026).
	if m := regexp.MustCompile(`^(\d{1,2})[\/\-.](\d{1,2})[\/\-.](\d{4})$`).FindStringSubmatch(s); m != nil {
		first, _ := strconv.Atoi(m[1])
		second, _ := strconv.Atoi(m[2])
		year, _ := strconv.Atoi(m[3])
		day, month := first, second
		if second > 12 {
			day, month = second, first
		}
		if month >= 1 && month <= 12 && day >= 1 && day <= 31 {
			if t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.Local); t.Day() == day {
				return t.Format("2006-01-02")
			}
		}
		return ""
	}
	for _, layout := range []string{"2006-01-02", "02-01-2006", "02/01/2006", "02.01.2006", "2 January 2006", "02 Jan 2006"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

func excelSerialDate(serial float64) string {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.Local)
	t := base.AddDate(0, 0, int(serial))
	return t.Format("2006-01-02")
}

func importReligion(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "ISLAM", "MUSLIM":
		return "Islam"
	case "KRISTEN", "PROTESTAN":
		return "Kristen"
	case "KATOLIK", "KATHOLIK":
		return "Katolik"
	case "HINDU":
		return "Hindu"
	case "BUDDHA", "BUDHA":
		return "Buddha"
	case "KONGHUCU":
		return "Konghucu"
	}
	lower := strings.ToLower(strings.TrimSpace(v))
	if lower == "" {
		return ""
	}
	return strings.ToUpper(lower[:1]) + lower[1:]
}

func importEmploymentStatus(v string) string {
	switch strings.ToUpper(strings.Join(strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(v)), " ")) {
	case "PKWTT", "TETAP", "PERMANENT", "ALL IN":
		return "permanent"
	case "PKWT", "KONTRAK", "CONTRACT":
		return "contract"
	case "UTUSAN":
		return "utusan"
	case "MAGANG", "INTERN", "INTERNSHIP", "PRAKERIN":
		return "magang"
	case "FREELANCE", "LEPAS", "FREELANCER":
		return "freelance"
	case "RESIGN", "MENGUNDURKAN DIRI":
		return "resign"
	case "PHK", "FIRED", "DIBERHENTIKAN", "TERMINATED":
		return "fired"
	case "HABIS KONTRAK", "KONTRAK BERAKHIR", "CONTRACT END", "END CONTRACT":
		return "contract_end"
	case "PENSIUN", "RETIREMENT", "RETIRED":
		return "retirement"
	case "MENINGGAL", "MENINGGAL DUNIA", "DEATH", "DECEASED":
		return "death"
	case "LAINNYA", "OTHER":
		return "other"
	}
	return ""
}

// importContractType normalizes an optional contract-type cell. A blank cell
// falls back to the employment status (permanent → pkwtt, contract → pkwt).
func importContractType(v string) string {
	switch strings.ToUpper(strings.Join(strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(v)), " ")) {
	case "PKWT", "KONTRAK", "CONTRACT":
		return "pkwt"
	case "PKWTT", "TETAP", "PERMANENT":
		return "pkwtt"
	case "HARIAN LEPAS", "HL", "DAILY":
		return "harian_lepas"
	case "FREELANCE", "LEPAS", "FREELANCER":
		return "freelance"
	case "ALIH DAYA", "OUTSOURCING":
		return "alih_daya"
	}
	return ""
}

func defaultContractType(status string) string {
	switch status {
	case "permanent":
		return "pkwtt"
	case "contract":
		return "pkwt"
	}
	return ""
}

func importPayrollCycle(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "MONTHLY", "BULANAN":
		return "monthly"
	case "WEEKLY", "MINGGUAN":
		return "weekly"
	case "DAILY", "HARIAN":
		return "daily"
	}
	return ""
}

func importFamilyRelation(v string) string {
	key := strings.ToUpper(strings.Join(strings.Fields(v), " "))
	switch key {
	case "ISTRI", "SUAMI":
		return "spouse"
	case "ANAK", "ANAK KANDUNG":
		return "child"
	case "IBU", "IBU KANDUNG", "AYAH", "AYAH KANDUNG", "BAPAK", "BAPAK KANDUNG",
		"ORANG TUA", "ORANG TUA/AYAH":
		return "parent"
	case "ADIK", "ADIK KANDUNG", "KAKA", "KAKA KANDUNG", "KAKA IPAR", "KAKAK",
		"KAKAK KANDUNG", "KAKAK IPAR", "KAKAK PEREMPUAN", "SAUDARA",
		"SAUDARA KANDUNG", "SAUDARA LAKI-LAKI", "SAUDARA SEPUPU", "SODARA":
		return "sibling"
	}
	return "other"
}
