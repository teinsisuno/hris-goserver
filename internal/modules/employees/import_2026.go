package employees

import (
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"hris/internal/httpx"
	orgmodule "hris/internal/modules/org"
)

// ---------------------------------------------------------------------------
// Template "Karyawan 2026" — fixed column map (A–AE).
// ---------------------------------------------------------------------------

var importFields2026 = map[string]importField{
	"nip":                 {"NIP", "A", []string{"nip", "noinduk", "nomorinduk", "nomorindukkaryawan", "nikaryawan"}},
	"name":                {"Nama Lengkap", "B", []string{"namalengkap", "nama", "name", "namakaryawan"}},
	"gender":              {"L/P", "C", []string{"lp", "jeniskelamin", "jk", "gender", "sex"}},
	"nik":                 {"NIK", "D", []string{"nik", "nikktp", "noktp", "nomorktp", "ktp"}},
	"place_of_birth":      {"Tempat Lahir", "E", []string{"tempatlahir", "tempatlahirkota", "tempat"}},
	"date_of_birth":       {"Tanggal Lahir", "F", []string{"tanggallahir", "tgllahir", "birthdate", "dateofbirth"}},
	"religion":            {"Agama", "G", []string{"agama", "religion"}},
	"blood_type":          {"Gol. Darah", "H", []string{"goldarah", "golongandarah", "bloodtype"}},
	"address":             {"Alamat", "I", []string{"alamat", "alamatlengkap", "address"}},
	"department":          {"Departemen", "J", []string{"departemen", "department", "bagian"}},
	"position":            {"Jabatan", "K", []string{"jabatan", "position", "posisi", "pekerjaan"}},
	"end_date":            {"Tanggal Berakhir", "L", []string{"tanggalberakhir", "enddate", "tanggalakhir"}},
	"resign_date":         {"Tanggal Resign", "M", []string{"tanggalresign", "resigndate", "tanggalberhenti"}},
	"join_date":           {"Tanggal Bergabung", "N", []string{"tanggalbergabung", "tanggalmasuk", "tglmasuk", "joindate"}},
	"employment_status":   {"Status Kepegawaian", "O", []string{"statuskepegawaian", "statuspermanentcontract", "status", "employmentstatus"}},
	"contract_type":       {"Tipe Kontrak", "AE", []string{"tipekontrak", "jeniskontrak", "contracttype", "pkwtpkwtt"}},
	"payroll_cycle":       {"Tipe Gaji", "P", []string{"tipegaji", "tipegajimonthlydaily", "siklusgaji", "payrollcycle", "tipeupah"}},
	"bank_name":           {"Nama Bank", "Q", []string{"namabank", "bank"}},
	"bank_account_number": {"No. Rekening", "R", []string{"norekening", "nomorrekening", "norek", "rekening", "accountnumber"}},
	"bank_account_name":   {"Nama Rekening", "S", []string{"namarekening", "namadirekening", "pemilikrekening", "accountname"}},
	"family_relation":     {"Hubungan Keluarga", "W", []string{"hubungankeluarga", "hubungan", "relasi", "relationship"}},
	"emergency_name":      {"Nama Kontak Darurat", "X", []string{"namakontakdarurat", "namakontak", "kontakdarurat"}},
	"emergency_gender":    {"L/P", "Y", []string{"lp", "jeniskelaminkontak", "jkkontak", "genderkontak"}},
	"emergency_phone":     {"No. Telp", "Z", []string{"notelp", "notelepon", "notelpon", "notelpdarurat", "nohp", "phone"}},
	"npwp":                {"NPWP", "AA", []string{"npwp", "nomornpwp"}},
	"bpjs_tk":             {"BPJS Ketenagakerjaan", "AB", []string{"bpjstk", "bpjsketenagakerjaan", "bpjstenagakerjaan", "jamsostek"}},
	"bpjs_ks":             {"BPJS Kesehatan", "AC", []string{"bpjsks", "bpjskesehatan"}},
	"ptkp":                {"PTKP", "AD", []string{"ptkp", "statusptkp"}},
}

var importFieldOrder2026 = []string{
	"nip", "name", "gender", "nik", "place_of_birth", "date_of_birth", "religion",
	"blood_type", "address", "department", "position", "end_date", "resign_date",
	"join_date", "employment_status", "contract_type", "payroll_cycle", "bank_name",
	"bank_account_number", "bank_account_name", "family_relation", "emergency_name",
	"emergency_gender", "emergency_phone", "npwp", "bpjs_tk", "bpjs_ks", "ptkp",
}

var importGroups2026 = []importGroup{
	{"identitas", "Identitas", []string{"nip", "name", "gender", "nik"}},
	{"biodata", "Biodata", []string{"place_of_birth", "date_of_birth", "religion", "blood_type", "address"}},
	{"penempatan", "Penempatan", []string{"department", "position", "end_date", "resign_date", "join_date", "employment_status", "contract_type", "payroll_cycle"}},
	{"bank_pajak", "Bank & Pajak", []string{"bank_name", "bank_account_number", "bank_account_name", "npwp", "bpjs_tk", "bpjs_ks", "ptkp"}},
	{"kontak_darurat", "Kontak Darurat", []string{"family_relation", "emergency_name", "emergency_gender", "emergency_phone"}},
}

var importRequired2026 = map[string]bool{"name": true, "nik": true}

func defaultColumns2026() importColumns {
	m := map[string]string{}
	for field, def := range importFields2026 {
		m[field] = def.Column
	}
	return importColumns{HeaderRow: 1, Map: m}
}

// ---------------------------------------------------------------------------
// Analysis
// ---------------------------------------------------------------------------

type importPositionReq2026 struct {
	Department string
	Name       string
}

type importRequirements2026 struct {
	Departments []string
	Positions   []importPositionReq2026
}

type importedEmployee2026 struct {
	Nip              string
	Nik              string
	Name             string
	Profile          map[string]any
	Department       string
	Position         string
	EmploymentStatus string
	ContractType     string
	PayrollCycle     string
	StartDate        string
	EndDate          *string
	ActualEnd        *string
	Family           map[string]any
	IsActive         bool
}

func normalizeCell(v any) *string {
	s := importText(v)
	if s == nil {
		return nil
	}
	out := strings.Join(strings.Fields(*s), " ")
	if out == "" || out == "-" {
		return nil
	}
	return &out
}

func importBpjsCell(v any) *string {
	s := normalizeCell(v)
	if s == nil {
		return nil
	}
	if *s == "0" {
		return nil
	}
	return s
}

func importBloodType(v any) *string {
	s := normalizeCell(v)
	if s == nil {
		return nil
	}
	out := strings.TrimSpace(strings.TrimRight(strings.ToUpper(*s), "+-"))
	if out == "" {
		return nil
	}
	return &out
}

func orgKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(name)), " "))
}

// ---------------------------------------------------------------------------
// Organization codes and creation
// ---------------------------------------------------------------------------

func importDepartmentCode(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToUpper(strings.TrimSpace(name)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	code := strings.Trim(b.String(), "-")
	if code == "" {
		code = "DEPT"
	}
	if len(code) > 50 {
		code = code[:50]
	}
	return code
}

func uniqueOrgCode(base, seed string, taken func(string) bool) string {
	if len(base) > 43 {
		base = base[:43]
	}
	if !taken(base) {
		return base
	}
	for i := 0; i < 20; i++ {
		sum := sha1.Sum([]byte(fmt.Sprintf("%s#%d", seed, i)))
		candidate := base + "-" + hex.EncodeToString(sum[:])[:6]
		if !taken(candidate) {
			return candidate
		}
	}
	sum := sha1.Sum([]byte(seed + "#x"))
	return base + "-" + hex.EncodeToString(sum[:])[:8]
}

func (h *handler) departmentCode(name string) string {
	return uniqueOrgCode(importDepartmentCode(name), orgKey(name), func(code string) bool {
		var n int64
		h.deps.DB.Raw(`SELECT COUNT(*) FROM departments WHERE code = ?`, code).Scan(&n)
		return n > 0
	})
}

func (h *handler) positionCode(name, department string) string {
	return uniqueOrgCode(importPositionCode(name), orgKey(name)+"#"+orgKey(department), func(code string) bool {
		var n int64
		h.deps.DB.Raw(`SELECT COUNT(*) FROM positions WHERE code = ?`, code).Scan(&n)
		return n > 0
	})
}

func (h *handler) ensureOrganization2026(req *importRequirements2026) (map[string]int64, map[string]int64, map[string]int, error) {
	deptIDs := map[string]int64{}
	posIDs := map[string]int64{}
	created := map[string]int{"departments": 0, "positions": 0}
	if req == nil {
		return deptIDs, posIDs, created, nil
	}
	service := orgmodule.NewService(h.deps.DB)

	var parentID sql.NullInt64
	h.deps.DB.Raw(`SELECT id FROM departments WHERE code = 'BOD' AND deleted_at IS NULL LIMIT 1`).Scan(&parentID)

	for _, name := range req.Departments {
		key := orgKey(name)
		if key == "" {
			continue
		}
		var row struct {
			ID        int64        `gorm:"column:id"`
			DeletedAt sql.NullTime `gorm:"column:deleted_at"`
		}
		h.deps.DB.Raw(`SELECT id, deleted_at FROM departments
			WHERE LOWER(TRIM(name)) = ? ORDER BY id LIMIT 1`, key).Scan(&row)
		if row.ID == 0 {
			id, err := service.CreateDepartment(uuid4(), h.departmentCode(name), name, parentID)
			if err != nil {
				return nil, nil, nil, err
			}
			row.ID = id
			created["departments"]++
		} else {
			if row.DeletedAt.Valid {
				if err := service.RestoreDepartmentOnly(row.ID); err != nil {
					return nil, nil, nil, err
				}
			} else if err := service.TouchDepartment(row.ID); err != nil {
				return nil, nil, nil, err
			}
		}
		deptIDs[key] = row.ID
	}

	for _, item := range req.Positions {
		deptKey := orgKey(item.Department)
		deptID := deptIDs[deptKey]
		if deptID == 0 {
			continue
		}
		posKey := deptKey + "\x00" + orgKey(item.Name)
		var row struct {
			ID        int64        `gorm:"column:id"`
			DeletedAt sql.NullTime `gorm:"column:deleted_at"`
		}
		h.deps.DB.Raw(`SELECT id, deleted_at FROM positions
			WHERE department_id = ? AND LOWER(TRIM(name)) = ? ORDER BY id LIMIT 1`,
			deptID, orgKey(item.Name)).Scan(&row)
		if row.ID == 0 {
			id, err := service.CreatePosition(uuid4(), deptID, h.positionCode(item.Name, item.Department), item.Name)
			if err != nil {
				return nil, nil, nil, err
			}
			row.ID = id
			created["positions"]++
		} else {
			if err := service.RestorePosition(row.ID); err != nil {
				return nil, nil, nil, err
			}
		}
		posIDs[posKey] = row.ID
	}
	return deptIDs, posIDs, created, nil
}

// ---------------------------------------------------------------------------
// Commit
// ---------------------------------------------------------------------------

func (h *handler) commitImport2026(analysis *importAnalysis, sourceName string) (map[string]any, error) {
	departmentIDs, positionIDs, created, err := h.ensureOrganization2026(analysis.Requirements2026)
	if err != nil {
		return nil, err
	}

	failed := []httpx.H{}
	saved := 0
	for _, row := range analysis.Rows {
		if row.Status != "ok" && row.Status != "peringatan" {
			continue
		}
		if row.Employee2026 == nil {
			continue
		}
		if err := h.writeImportedEmployee2026(row.Employee2026, departmentIDs, positionIDs, sourceName); err != nil {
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

func (h *handler) writeImportedEmployee2026(emp *importedEmployee2026, deptIDs, posIDs map[string]int64, sourceName string) error {
	return h.deps.DB.Transaction(func(tx *gorm.DB) error {
		code, err := nextEmployeeCode(tx)
		if err != nil {
			return err
		}
		isActive := 1
		if !emp.IsActive {
			isActive = 0
		}
		res := tx.Exec(`INSERT INTO employees
			(uuid, employee_code, nip, nik, name, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, NOW(), NOW())`,
			uuid4(), code, nilIfEmpty(emp.Nip), emp.Nik, emp.Name, isActive)
		if res.Error != nil {
			return res.Error
		}
		var employeeID int64
		if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&employeeID).Error; err != nil {
			return err
		}

		cols := []string{"uuid", "employee_id"}
		args := []any{uuid4(), employeeID}
		for _, field := range []string{
			"gender", "place_of_birth", "date_of_birth", "religion", "blood_type",
			"address", "npwp", "has_npwp", "bank_name", "bank_account_number",
			"bank_account_name", "bpjs_ketenagakerjaan", "bpjs_kesehatan", "ptkp",
		} {
			if v, ok := emp.Profile[field]; ok {
				cols = append(cols, field)
				args = append(args, v)
			}
		}
		placeholders := make([]string, len(cols))
		for i := range placeholders {
			placeholders[i] = "?"
		}
		if err := tx.Exec("INSERT INTO employee_profiles ("+strings.Join(cols, ", ")+
			", created_at, updated_at) VALUES ("+strings.Join(placeholders, ", ")+", NOW(), NOW())", args...).Error; err != nil {
			return err
		}

		var departmentID, positionID any
		deptKey := orgKey(emp.Department)
		if id := deptIDs[deptKey]; id > 0 {
			departmentID = id
		}
		if id := posIDs[deptKey+"\x00"+orgKey(emp.Position)]; id > 0 {
			positionID = id
		}
		var endDate, actualEnd any
		if emp.EndDate != nil {
			endDate = *emp.EndDate
		}
		if emp.ActualEnd != nil {
			actualEnd = *emp.ActualEnd
		}
		if err := tx.Exec(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, department_id, position_id, employment_status,
			 contract_type, payroll_cycle, start_date, end_date, actual_end, tenure_start_date, change_reason, notes,
			 created_at, updated_at)
			VALUES (?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'initial', ?, NOW(), NOW())`,
			uuid4(), employeeID, departmentID, positionID,
			nilIfEmpty(emp.EmploymentStatus), nilIfEmpty(emp.ContractType), nilIfEmpty(emp.PayrollCycle),
			emp.StartDate, endDate, actualEnd, emp.StartDate,
			"Impor Excel: "+sourceName).Error; err != nil {
			return err
		}
		if err := syncActivePeriod(tx, employeeID); err != nil {
			return err
		}

		if emp.Family != nil {
			if err := tx.Exec(`INSERT INTO employee_families
				(uuid, employee_id, relation, name, gender, emergency_phone,
				 is_dependent, is_emergency_contact, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, 0, 1, NOW(), NOW())`,
				uuid4(), employeeID, emp.Family["relation"], emp.Family["name"],
				emp.Family["gender"], emp.Family["emergency_phone"]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (h *handler) analyseImport2026(path string) (*importAnalysis, error) {
	grid, err := readSpreadsheet(path)
	if err != nil {
		return nil, err
	}
	cols := defaultColumns2026()
	var candidates []importCandidate
	for i := 1; i < len(grid); i++ {
		if isBlankImportRow(grid[i], cols) {
			continue
		}
		candidates = append(candidates, importCandidate{row: i + 1, data: grid[i]})
	}
	existing := h.importExistingLookup(candidates, cols)
	active := loadKonstanta(h.deps.DB, grupEmploymentStatus)
	terminal := loadKonstanta(h.deps.DB, grupTerminationType)
	return analyseImport2026Grid(grid, active, terminal, existing), nil
}

func (h *handler) analyseForMode(path string, mode importMode, cols importColumns) (*importAnalysis, error) {
	if mode == importMode2026 {
		return h.analyseImport2026(path)
	}
	analysis, err := h.analyseImport(path, cols)
	if err != nil {
		return nil, err
	}
	analysis.Mode = importModeLegacy
	return analysis, nil
}

func analyseImport2026Grid(grid [][]string, active, terminal konstantaSet, existing existingLookup) *importAnalysis {
	cols := defaultColumns2026()
	analysis := &importAnalysis{
		Mode:        importMode2026,
		Headers:     map[string]any{},
		Suggestions: map[string]string{},
		Summary:     map[string]int{"total": 0, "ok": 0, "peringatan": 0, "gagal": 0, "dilewati": 0},
	}
	if len(grid) == 0 {
		analysis.HeaderError = "Baris header (1) melewati baris terakhir berkas, atau berkasnya kosong. Periksa pengaturan \"Baris Header\" pada panel pengaturan halaman."
		return analysis
	}
	for i, text := range grid[0] {
		name, _ := excelize.ColumnNumberToName(i + 1)
		analysis.Headers[name] = strOrNil(strings.TrimSpace(text))
	}

	seenNik := map[string]int{}
	seenNip := map[string]int{}
	for i := 1; i < len(grid); i++ {
		data := grid[i]
		if isBlankImportRow(data, cols) {
			analysis.BlankRows++
			continue
		}
		analysis.Rows = append(analysis.Rows,
			analyseImportRow2026(i+1, data, cols, seenNik, seenNip, existing, active, terminal))
	}

	for _, row := range analysis.Rows {
		analysis.Summary["total"]++
		analysis.Summary[row.Status]++
	}

	req := &importRequirements2026{}
	deptSeen := map[string]bool{}
	posSeen := map[string]bool{}
	for _, row := range analysis.Rows {
		if row.Status != "ok" && row.Status != "peringatan" {
			continue
		}
		emp := row.Employee2026
		if emp == nil || emp.Department == "" {
			continue
		}
		key := orgKey(emp.Department)
		if !deptSeen[key] {
			deptSeen[key] = true
			req.Departments = append(req.Departments, emp.Department)
		}
		if emp.Position == "" {
			continue
		}
		pkey := key + "\x00" + orgKey(emp.Position)
		if !posSeen[pkey] {
			posSeen[pkey] = true
			req.Positions = append(req.Positions, importPositionReq2026{
				Department: emp.Department, Name: emp.Position,
			})
		}
	}
	analysis.Requirements2026 = req
	return analysis
}

func analyseImportRow2026(sheetRow int, data []string, cols importColumns,
	seenNik, seenNip map[string]int, existing existingLookup,
	active, terminal konstantaSet) importRow {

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

	namePtr := normalizeCell(fieldValue(data, cols.index("name")))
	nikPtr := normalizeCell(fieldValue(data, cols.index("nik")))
	nipPtr := normalizeCell(fieldValue(data, cols.index("nip")))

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

	deptPtr := normalizeCell(fieldValue(data, cols.index("department")))
	posPtr := normalizeCell(fieldValue(data, cols.index("position")))
	dept, pos := "", ""
	if deptPtr != nil {
		dept = *deptPtr
	}
	if posPtr != nil {
		pos = *posPtr
	}
	if dept == "" && pos != "" {
		warn("Departemen kosong; jabatan diabaikan.")
		pos = ""
	}
	if pos == "" {
		warn("Jabatan kosong.")
	}

	joinDate := importParseDate(fieldValue(data, cols.index("join_date")))
	if joinDate == "" {
		if status != "dilewati" {
			fail("Tanggal Bergabung kosong atau tidak sah.")
		}
	} else if joinDate > today() {
		warn(fmt.Sprintf("Tanggal masuk %s berada di masa depan.", joinDate))
	}

	rawStatus := normalizeCell(fieldValue(data, cols.index("employment_status")))
	employmentStatus := ""
	if rawStatus != nil {
		employmentStatus = importEmploymentStatus(*rawStatus)
		if employmentStatus == "" || (!active.has(employmentStatus) && !terminal.has(employmentStatus)) {
			warn(fmt.Sprintf("Status '%s' tidak dikenali; dikosongkan.", *rawStatus))
			employmentStatus = ""
		}
	} else {
		warn("Status kepegawaian kosong.")
	}

	contractType := ""
	if raw := normalizeCell(fieldValue(data, cols.index("contract_type"))); raw != nil {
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

	endDate := importParseDate(fieldValue(data, cols.index("end_date")))
	resignDate := importParseDate(fieldValue(data, cols.index("resign_date")))
	if endDate != "" || resignDate != "" {
		if employmentStatus != "resign" {
			warn("Status sel bukan Resign; status dijadikan Resign.")
		}
		employmentStatus = "resign"
	}
	terminalStatus := inList(employmentStatus,
		[]string{"resign", "fired", "contract_end", "retirement", "death"})
	if terminalStatus && endDate == "" && resignDate == "" {
		warn("Tanggal resign/berakhir kosong; riwayat dibiarkan terbuka.")
	}
	effectiveEnd := endDate
	effectiveActual := resignDate
	if effectiveEnd == "" {
		effectiveEnd = resignDate
	}
	if effectiveActual == "" {
		effectiveActual = endDate
	}
	isActive := !terminalStatus && effectiveEnd == ""

	payrollCycle := ""
	if raw := normalizeCell(fieldValue(data, cols.index("payroll_cycle"))); raw != nil {
		payrollCycle = importPayrollCycle(*raw)
	}

	profile := map[string]any{}
	if gender != nil {
		profile["gender"] = *gender
	}
	for _, pair := range [][2]string{
		{"place_of_birth", "place_of_birth"}, {"address", "address"},
		{"bank_name", "bank_name"}, {"bank_account_number", "bank_account_number"},
		{"bank_account_name", "bank_account_name"},
	} {
		if v := normalizeCell(fieldValue(data, cols.index(pair[0]))); v != nil {
			profile[pair[1]] = *v
		}
	}
	if dateOfBirth != "" {
		profile["date_of_birth"] = dateOfBirth
	}
	if v := normalizeCell(fieldValue(data, cols.index("religion"))); v != nil {
		profile["religion"] = importReligion(*v)
	}
	if v := importBloodType(fieldValue(data, cols.index("blood_type"))); v != nil {
		profile["blood_type"] = *v
	}
	npwp := normalizeCell(fieldValue(data, cols.index("npwp")))
	if npwp == nil {
		npwp = nikPtr
	}
	if npwp != nil {
		profile["npwp"] = *npwp
		profile["has_npwp"] = true
	}
	if v := importBpjsCell(fieldValue(data, cols.index("bpjs_tk"))); v != nil {
		profile["bpjs_ketenagakerjaan"] = *v
	}
	if v := importBpjsCell(fieldValue(data, cols.index("bpjs_ks"))); v != nil {
		profile["bpjs_kesehatan"] = *v
	}
	if v := normalizeCell(fieldValue(data, cols.index("ptkp"))); v != nil {
		profile["ptkp"] = strings.ToUpper(strings.ReplaceAll(*v, " ", ""))
	}

	family := importFamily(data, cols, warn, status)

	var endAny any
	if effectiveEnd != "" {
		endAny = effectiveEnd
	}
	row := importRow{
		Row: sheetRow, Nip: nip, Nik: nik, Name: name, Status: status, Messages: messages,
		JoinDate: strOrNil(joinDate), EndDate: endAny,
	}
	if dept != "" {
		row.DepartmentName = dept
	}
	if pos != "" {
		row.PositionName = pos
	}
	var endPtr, actualPtr *string
	if effectiveEnd != "" {
		v := effectiveEnd
		endPtr = &v
	}
	if effectiveActual != "" {
		v := effectiveActual
		actualPtr = &v
	}
	nipStr, _ := nip.(string)
	nikStr, _ := nik.(string)
	nameStr, _ := name.(string)
	row.Employee2026 = &importedEmployee2026{
		Nip: nipStr, Nik: nikStr, Name: nameStr,
		Profile: profile, Department: dept, Position: pos,
		EmploymentStatus: employmentStatus, ContractType: contractType, PayrollCycle: payrollCycle,
		StartDate: joinDate, EndDate: endPtr, ActualEnd: actualPtr,
		Family: family, IsActive: isActive,
	}
	return row
}
