package employees

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

var prohibitedUpdateFields = []string{
	"department_id", "position_id", "work_base_id", "company_id",
	"employment_status", "payroll_cycle", "join_date",
	"tenure_start_date", "change_reason", "is_active",
}

func (h *handler) uniqueEmployee(field, value string, ignoreID int64) bool {
	if strings.TrimSpace(value) == "" {
		return false
	}
	var count int64
	q := h.deps.DB.Table("employees").Where(field+" = ?", value)
	if ignoreID > 0 {
		q = q.Where("id <> ?", ignoreID)
	}
	q.Count(&count)
	return count > 0
}

// validatePhoto checks the optional multipart photo.
func validatePhoto(f *uploadedFile, required bool) []string {
	if f == nil {
		if required {
			return []string{"The photo field is required."}
		}
		return nil
	}
	ext := uploadExt(f)
	switch ext {
	case "jpg", "jpeg", "png", "webp":
	default:
		return []string{"The photo must be a file of type: jpg, jpeg, png, webp."}
	}
	if f.Size > 2048*1024 {
		return []string{"The photo may not be greater than 2048 kilobytes."}
	}
	return nil
}

// ---------------------------------------------------------------------------
// POST /api/v1/employees
// ---------------------------------------------------------------------------

func (h *handler) store(w http.ResponseWriter, r *http.Request) {
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}

	errs := fieldErrors{}
	code := p.str("employee_code")
	nip := p.str("nip")
	nik := p.str("nik")
	name := p.str("name")
	gender := p.str("gender")
	workBaseID := p.intOrZero("work_base_id")
	departmentID := p.intOrZero("department_id")
	positionID := p.intOrZero("position_id")
	companyID := p.intOrZero("company_id")
	employmentStatus := p.str("employment_status")
	contractType := p.str("contract_type")
	joinDate, joinOK := parseDate(p.str("join_date"))
	tenureStart := ""
	if v := p.str("tenure_start_date"); v != "" {
		ts, ok := parseDate(v)
		if !ok {
			errs.add("tenure_start_date", "The tenure start date is not a valid date.")
		} else {
			tenureStart = ts
		}
	}

	if code != "" {
		if len(code) > 50 {
			errs.add("employee_code", "The employee code may not be greater than 50 characters.")
		} else if h.uniqueEmployee("employee_code", code, 0) {
			errs.add("employee_code", "The employee code has already been taken.")
		}
	}
	if nip != "" {
		if len(nip) > 50 {
			errs.add("nip", "The nip may not be greater than 50 characters.")
		} else if h.uniqueEmployee("nip", nip, 0) {
			errs.add("nip", "The nip has already been taken.")
		}
	}
	if nik == "" {
		errs.add("nik", "The nik field is required.")
	} else if len(nik) != 16 || !isDigits(nik) {
		errs.add("nik", "The nik must be 16 characters.")
	} else if h.uniqueEmployee("nik", nik, 0) {
		errs.add("nik", "The nik has already been taken.")
	}
	if name == "" {
		errs.add("name", "The name field is required.")
	} else if len(name) > 200 {
		errs.add("name", "The name may not be greater than 200 characters.")
	}
	if gender != "L" && gender != "P" {
		errs.add("gender", "The selected gender is invalid.")
	}
	if workBaseID == 0 {
		errs.add("work_base_id", "The work base id field is required.")
	} else if !h.exists("work_bases", workBaseID) {
		errs.add("work_base_id", "The selected work base id is invalid.")
	}
	if departmentID > 0 && !h.exists("departments", departmentID) {
		errs.add("department_id", "The selected department id is invalid.")
	}
	if positionID > 0 && !h.exists("positions", positionID) {
		errs.add("position_id", "The selected position id is invalid.")
	}
	if companyID > 0 && !h.exists("companies", companyID) {
		errs.add("company_id", "The selected company id is invalid.")
	}
	if employmentStatus == "" {
		errs.add("employment_status", "The employment status field is required.")
	} else if !loadKonstanta(h.deps.DB, grupEmploymentStatus).has(employmentStatus) {
		errs.add("employment_status", "The selected employment status is invalid.")
	}
	if contractType != "" && !loadKonstanta(h.deps.DB, grupContractType).has(contractType) {
		errs.add("contract_type", "The selected contract type is invalid.")
	}
	payrollCycle := p.str("payroll_cycle")
	if payrollCycle != "" && !loadKonstanta(h.deps.DB, grupPayrollCycle).has(payrollCycle) {
		errs.add("payroll_cycle", "The selected payroll cycle is invalid.")
	}
	if !joinOK {
		errs.add("join_date", "The join date field is required.")
	}
	if tenureStart != "" && joinOK && tenureStart > joinDate {
		errs.add("tenure_start_date", "The tenure start date must be a date before or equal to join date.")
	}
	if email := p.str("email"); email != "" && !validEmail(email) {
		errs.add("email", "The email must be a valid email address.")
	}
	for _, field := range []string{"place_of_birth", "religion", "blood_type", "marital_status", "postal_code", "phone", "npwp", "ptkp", "bpjs_ketenagakerjaan", "bpjs_kesehatan", "bank_name", "bank_account_number", "bank_account_name", "bank_cabang"} {
		if max := fieldMax(field); max > 0 && len(p.str(field)) > max {
			errs.add(field, fmt.Sprintf("The %s may not be greater than %d characters.", strings.ReplaceAll(field, "_", " "), max))
		}
	}
	if endDate := p.str("date_of_birth"); endDate != "" && !validDate(endDate) {
		errs.add("date_of_birth", "The date of birth is not a valid date.")
	}
	if list := validatePhoto(p.file("photo"), false); list != nil {
		for _, msg := range list {
			errs.add("photo", msg)
		}
	}

	// Families
	for i, fam := range p.families {
		prefix := fmt.Sprintf("families.%d.", i)
		fname := payloadString(fam, "name")
		relation := payloadString(fam, "relation")
		fgender := payloadString(fam, "gender")
		if fname == "" {
			errs.add(prefix+"name", "The name field is required.")
		}
		if !inList(relation, []string{"spouse", "child", "parent", "sibling", "other"}) {
			errs.add(prefix+"relation", "The selected relation is invalid.")
		}
		if fgender != "L" && fgender != "P" {
			errs.add(prefix+"gender", "The selected gender is invalid.")
		}
		if dob := payloadString(fam, "date_of_birth"); dob != "" && !validDate(dob) {
			errs.add(prefix+"date_of_birth", "The date of birth is not a valid date.")
		}
	}
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	var photoPath string
	if f := p.file("photo"); f != nil {
		photoPath, err = h.saveUploaded(f, "employees/photos", uploadExt(f))
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan foto.")
			return
		}
	}

	actor := h.currentUserID(r)
	var employeeID int64
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		if code == "" {
			code, err = nextEmployeeCode(tx)
			if err != nil {
				return err
			}
		}

		res := tx.Exec(`INSERT INTO employees
			(uuid, employee_code, nip, nik, name, photo, is_active, created_by, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, NOW(), NOW())`,
			uuid4(), code, nilIfEmpty(nip), nik, name, nilIfEmpty(photoPath), actor, actor)
		if res.Error != nil {
			return res.Error
		}
		if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&employeeID).Error; err != nil {
			return err
		}

		if err := insertProfile(tx, employeeID, p, gender); err != nil {
			return err
		}

		if err := insertWorkHistory(tx, employeeID, map[string]any{
			"company_id":        nilIfZero(companyID),
			"work_base_id":      workBaseID,
			"department_id":     nilIfZero(departmentID),
			"position_id":       nilIfZero(positionID),
			"employment_status": employmentStatus,
			"contract_type":     nilIfEmpty(contractType),
			"payroll_cycle":     nilIfEmpty(payrollCycle),
			"start_date":        joinDate,
			"end_date":          nil,
			"actual_end":        nil,
			"tenure_start_date": firstNonEmpty(tenureStart, joinDate),
			"change_reason":     "initial",
			"notes":             nilIfEmpty(p.str("notes")),
		}, actor); err != nil {
			return err
		}
		if err := syncActivePeriod(tx, employeeID); err != nil {
			return err
		}

		for _, fam := range p.families {
			if err := insertFamily(tx, employeeID, fam, actor); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Karyawan gagal disimpan: "+err.Error())
		return
	}

	employee, _ := h.loadEmployee(employeeID)
	detail, _ := h.detailResource(employee)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": fmt.Sprintf("Karyawan %s berhasil ditambahkan.", employee.Name),
		"data":    detail,
	})
}

func fieldMax(field string) int {
	switch field {
	case "place_of_birth", "bank_name":
		return 100
	case "religion", "phone", "npwp", "bpjs_ketenagakerjaan", "bpjs_kesehatan", "bank_account_number":
		return 50
	case "blood_type":
		return 5
	case "marital_status":
		return 20
	case "postal_code":
		return 20
	case "ptkp":
		return 10
	case "bank_account_name":
		return 200
	case "bank_cabang":
		return 100
	}
	return 0
}

func payloadString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case bool:
		if t {
			return "1"
		}
		return "0"
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func payloadBool(m map[string]any, key string) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "1" || s == "true" || s == "on" || s == "yes"
	case float64:
		return t != 0
	}
	return false
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nilIfZero(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// nextEmployeeCode generates EMP{YY}{0001}. The SELECT ... FOR UPDATE on the
// unique employee_code index takes a gap lock, so two concurrent requests
// cannot pick the same candidate.
func nextEmployeeCode(tx *gorm.DB) (string, error) {
	prefix := "EMP" + nowTime().Format("06")
	var codes []string
	if err := tx.Raw(`SELECT employee_code FROM employees
		WHERE employee_code LIKE ? FOR UPDATE`, prefix+"%").Scan(&codes).Error; err != nil {
		return "", err
	}
	highest := 0
	for _, code := range codes {
		if len(code) < 4 {
			continue
		}
		var n int
		fmt.Sscanf(code[len(code)-4:], "%d", &n)
		if n > highest {
			highest = n
		}
	}
	return fmt.Sprintf("%s%04d", prefix, highest+1), nil
}

func insertProfile(tx *gorm.DB, employeeID int64, p *payload, gender string) error {
	values := map[string]any{
		"uuid":        uuid4(),
		"employee_id": employeeID,
		"gender":      gender,
		"has_npwp":    p.boolean("has_npwp"),
	}
	columns := []string{"uuid", "employee_id", "gender", "has_npwp"}
	args := []any{values["uuid"], values["employee_id"], values["gender"], values["has_npwp"]}

	profileCols := []string{
		"place_of_birth", "religion", "blood_type", "marital_status", "address",
		"postal_code", "phone", "email", "npwp", "ptkp", "bpjs_ketenagakerjaan",
		"bpjs_kesehatan", "bank_name", "bank_account_number", "bank_account_name", "bank_cabang",
	}
	for _, col := range profileCols {
		if p.has(col) && p.str(col) != "" {
			columns = append(columns, col)
			args = append(args, p.str(col))
		}
	}
	if dob, ok := parseDate(p.str("date_of_birth")); ok {
		columns = append(columns, "date_of_birth")
		args = append(args, dob)
	}

	placeholders := make([]string, len(columns))
	for i := range columns {
		placeholders[i] = "?"
	}
	sqlText := "INSERT INTO employee_profiles (" + strings.Join(columns, ", ") +
		", created_at, updated_at) VALUES (" + strings.Join(placeholders, ", ") + ", NOW(), NOW())"
	return tx.Exec(sqlText, args...).Error
}

func insertWorkHistory(tx *gorm.DB, employeeID int64, values map[string]any, actor int64) error {
	res := tx.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, company_id, work_base_id, department_id, position_id, salary_grade_id,
		 employment_status, contract_type, payroll_cycle, start_date, end_date, actual_end,
		 tenure_start_date, change_reason, notes, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuid4(), employeeID, values["company_id"], values["work_base_id"], values["department_id"],
		values["position_id"], values["salary_grade_id"], values["employment_status"],
		values["contract_type"], values["payroll_cycle"], values["start_date"], values["end_date"],
		values["actual_end"], values["tenure_start_date"], values["change_reason"], values["notes"],
		actor, actor)
	return res.Error
}

func insertFamily(tx *gorm.DB, employeeID int64, fam map[string]any, actor int64) error {
	dob, _ := parseDate(payloadString(fam, "date_of_birth"))
	return tx.Exec(`INSERT INTO employee_families
		(uuid, employee_id, relation, name, gender, nik, date_of_birth, education, occupation,
		 is_dependent, is_emergency_contact, emergency_phone, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuid4(), employeeID, payloadString(fam, "relation"), payloadString(fam, "name"),
		payloadString(fam, "gender"), nilIfEmpty(payloadString(fam, "nik")), nilIfEmpty(dob),
		nilIfEmpty(payloadString(fam, "education")), nilIfEmpty(payloadString(fam, "occupation")),
		payloadBool(fam, "is_dependent"), payloadBool(fam, "is_emergency_contact"),
		nilIfEmpty(payloadString(fam, "emergency_phone")), actor, actor).Error
}

// ---------------------------------------------------------------------------
// PUT/POST /api/v1/employees/{employee}
// ---------------------------------------------------------------------------

func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}

	errs := fieldErrors{}
	for _, field := range prohibitedUpdateFields {
		if p.has(field) {
			errs.add(field, fmt.Sprintf("The %s field is prohibited.", strings.ReplaceAll(field, "_", " ")))
		}
	}

	code := p.str("employee_code")
	nip := p.str("nip")
	nik := p.str("nik")
	name := p.str("name")
	gender := p.str("gender")

	if code != "" {
		if len(code) > 50 {
			errs.add("employee_code", "The employee code may not be greater than 50 characters.")
		} else if h.uniqueEmployee("employee_code", code, employee.ID) {
			errs.add("employee_code", "The employee code has already been taken.")
		}
	}
	if nip != "" {
		if h.uniqueEmployee("nip", nip, employee.ID) {
			errs.add("nip", "The nip has already been taken.")
		}
	} else if p.has("nip") {
		// Explicit null clears the column, like Laravel's nullable rule.
	}
	if nik == "" {
		errs.add("nik", "The nik field is required.")
	} else if len(nik) != 16 || !isDigits(nik) {
		errs.add("nik", "The nik must be 16 characters.")
	} else if h.uniqueEmployee("nik", nik, employee.ID) {
		errs.add("nik", "The nik has already been taken.")
	}
	if name == "" {
		errs.add("name", "The name field is required.")
	} else if len(name) > 200 {
		errs.add("name", "The name may not be greater than 200 characters.")
	}
	if gender != "L" && gender != "P" {
		errs.add("gender", "The selected gender is invalid.")
	}
	if email := p.str("email"); email != "" && !validEmail(email) {
		errs.add("email", "The email must be a valid email address.")
	}
	for _, field := range []string{"place_of_birth", "religion", "blood_type", "marital_status", "postal_code", "phone", "npwp", "ptkp", "bpjs_ketenagakerjaan", "bpjs_kesehatan", "bank_name", "bank_account_number", "bank_account_name", "bank_cabang"} {
		if max := fieldMax(field); max > 0 && len(p.str(field)) > max {
			errs.add(field, fmt.Sprintf("The %s may not be greater than %d characters.", strings.ReplaceAll(field, "_", " "), max))
		}
	}
	if dob := p.str("date_of_birth"); dob != "" && !validDate(dob) {
		errs.add("date_of_birth", "The date of birth is not a valid date.")
	}
	if list := validatePhoto(p.file("photo"), false); list != nil {
		for _, msg := range list {
			errs.add("photo", msg)
		}
	}
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	var newPhoto string
	if f := p.file("photo"); f != nil {
		newPhoto, err = h.saveUploaded(f, "employees/photos", uploadExt(f))
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan foto.")
			return
		}
	}

	actor := h.currentUserID(r)
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		photo := employee.Photo.String
		if newPhoto != "" {
			photo = newPhoto
		} else if p.boolean("remove_photo") {
			photo = ""
		}
		if code == "" {
			code = employee.EmployeeCode
		}
		res := tx.Exec(`UPDATE employees SET employee_code = ?, nip = ?, nik = ?, name = ?, photo = ?,
			updated_by = ?, updated_at = NOW() WHERE id = ?`,
			code, nilIfEmpty(nip), nik, name, nilIfEmpty(photo), actor, employee.ID)
		if res.Error != nil {
			return res.Error
		}
		return upsertProfile(tx, employee.ID, p, gender)
	})
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data karyawan gagal diperbarui: "+err.Error())
		return
	}
	if newPhoto != "" {
		h.deleteStored(employee.Photo.String)
	} else if p.boolean("remove_photo") {
		h.deleteStored(employee.Photo.String)
	}

	updated, _ := h.loadEmployee(employee.ID)
	detail, _ := h.detailResource(updated)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": fmt.Sprintf("Data karyawan %s berhasil diperbarui.", updated.Name),
		"data":    detail,
	})
}

func upsertProfile(tx *gorm.DB, employeeID int64, p *payload, gender string) error {
	var count int64
	tx.Table("employee_profiles").Where("employee_id = ?", employeeID).Count(&count)

	if count == 0 {
		return insertProfile(tx, employeeID, p, gender)
	}

	sets := []string{"gender = ?", "updated_at = NOW()"}
	args := []any{gender}
	if p.has("has_npwp") {
		sets = append(sets, "has_npwp = ?")
		args = append(args, p.boolean("has_npwp"))
	}
	cols := []string{
		"place_of_birth", "religion", "blood_type", "marital_status", "address",
		"postal_code", "phone", "email", "npwp", "ptkp", "bpjs_ketenagakerjaan",
		"bpjs_kesehatan", "bank_name", "bank_account_number", "bank_account_name", "bank_cabang",
	}
	for _, col := range cols {
		if p.has(col) {
			sets = append(sets, col+" = ?")
			args = append(args, nilIfEmpty(p.str(col)))
		}
	}
	if p.has("date_of_birth") {
		dob, ok := parseDate(p.str("date_of_birth"))
		if !ok {
			dob = ""
		}
		sets = append(sets, "date_of_birth = ?")
		args = append(args, nilIfEmpty(dob))
	}
	args = append(args, employeeID)
	return tx.Exec("UPDATE employee_profiles SET "+strings.Join(sets, ", ")+" WHERE employee_id = ?", args...).Error
}

// ---------------------------------------------------------------------------
// DELETE / PATCH toggle
// ---------------------------------------------------------------------------

func (h *handler) destroy(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	h.deps.DB.Exec(`UPDATE employees SET deleted_at = NOW(), updated_by = ?, updated_at = NOW() WHERE id = ?`,
		h.currentUserID(r), employee.ID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": fmt.Sprintf("Karyawan %s berhasil dihapus.", employee.Name),
	})
}

func (h *handler) toggleStatus(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	next := !employee.IsActive
	h.deps.DB.Exec(`UPDATE employees SET is_active = ?, updated_by = ?, updated_at = NOW() WHERE id = ?`,
		next, h.currentUserID(r), employee.ID)
	status := "diaktifkan"
	if !next {
		status = "dinonaktifkan"
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": fmt.Sprintf("Karyawan %s berhasil %s.", employee.Name, status),
		"data":    httpx.H{"id": employee.ID, "is_active": next},
	})
}

// ---------------------------------------------------------------------------
// Placement board
// ---------------------------------------------------------------------------

func (h *handler) placementIndex(w http.ResponseWriter, r *http.Request) {
	var wbRows []workBaseRow
	h.deps.DB.Table("work_bases").Select("id, code, name, is_primary").
		Where("is_active = 1 AND deleted_at IS NULL").Order("id").Scan(&wbRows)

	columns := make([]httpx.H, 0, len(wbRows)+1)
	for _, row := range wbRows {
		columns = append(columns, httpx.H{
			"key":          fmt.Sprint(row.ID),
			"work_base_id": row.ID,
			"code":         row.Code,
			"name":         row.Name,
			"is_primary":   row.IsPrimary,
		})
	}
	columns = append(columns, httpx.H{
		"key": "unplaced", "work_base_id": nil, "code": nil,
		"name": "Belum Ditempatkan", "is_primary": false,
	})

	// Every employee is on the board, including resigned/non-active ones, so HR
	// can see the whole roster after an import. The board is for first placement
	// only: an employee with no work base yet is fillable, one that already has
	// a work base is locked (moving it belongs to Pengelolaan Karyawan).
	var rows []employeeRow
	h.deps.DB.Raw(`SELECT id, uuid, user_id, employee_code, nip, nik, name, photo, no_urut, is_active
		FROM employees WHERE deleted_at IS NULL
		ORDER BY no_urut ASC, name ASC`).Scan(&rows)
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	latest, active := h.historiesFor(ids)
	k := loadAllKonstanta(h.deps.DB)
	departments := h.departmentNames()
	positions := h.positionNames()

	employees := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		// Column follows the running placement. A resigned employee has none, so
		// fall back to the latest closed period — the first-placement work base
		// recorded there must stay visible on the board.
		history := active[row.ID]
		if history.ID == 0 {
			history = latest[row.ID]
		}
		key := "unplaced"
		if history.WorkBaseID.Valid {
			key = fmt.Sprint(history.WorkBaseID.Int64)
		}
		employees = append(employees, httpx.H{
			"id":                      row.ID,
			"name":                    row.Name,
			"employee_code":           row.EmployeeCode,
			"nip":                     nullString(row.Nip),
			"nik":                     nullString(row.Nik),
			"photo_url":               photoURL(row.Photo.String),
			"is_active":               row.IsActive,
			"position_id":             nullInt(history.PositionID),
			"position_name":           positionName(history.PositionID, positions),
			"department_id":           nullInt(history.DepartmentID),
			"department_name":         departmentName(history.DepartmentID, departments),
			"employment_status":       strOrNil(history.EmploymentStatus),
			"employment_status_label": k.employment.labelFor(history.EmploymentStatus),
			"work_base_id":            nullInt(history.WorkBaseID),
			"placement_key":           key,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"columns":   columns,
		"employees": employees,
	}})
}

func positionName(id sql.NullInt64, names map[int64]string) any {
	if !id.Valid {
		return nil
	}
	if v, ok := names[id.Int64]; ok {
		return v
	}
	return nil
}

func departmentName(id sql.NullInt64, names map[int64]string) any {
	return positionName(id, names)
}

func (h *handler) placementStore(w http.ResponseWriter, r *http.Request) {
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	list, ok := p.values["changes"].([]any)
	if !ok || len(list) == 0 {
		respondErrors(w, fieldErrors{"changes": {"The changes field is required."}})
		return
	}

	type change struct {
		employeeID int64
		workBaseID any
	}
	errs := fieldErrors{}
	seen := map[int64]change{}
	order := []int64{}
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			errs.add(fmt.Sprintf("changes.%d", i), "The changes entry is invalid.")
			continue
		}
		eid := asInt64(m["employee_id"])
		if eid == 0 || !h.exists("employees", eid) {
			errs.add(fmt.Sprintf("changes.%d.employee_id", i), "The selected employee id is invalid.")
			continue
		}
		var wb any
		if raw, ok := m["work_base_id"]; ok && raw != nil {
			id := asInt64(raw)
			if id == 0 || !h.exists("work_bases", id) {
				errs.add(fmt.Sprintf("changes.%d.work_base_id", i), "The selected work base id is invalid.")
				continue
			}
			wb = id
		}
		if _, exists := seen[eid]; !exists {
			order = append(order, eid)
		}
		seen[eid] = change{employeeID: eid, workBaseID: wb}
	}
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	actor := h.currentUserID(r)
	results := make([]httpx.H, 0, len(order))
	summary := map[string]int{"total": 0, "updated": 0, "created": 0, "unchanged": 0, "failed": 0}

	for _, eid := range order {
		c := seen[eid]
		result := h.applyPlacement(c.employeeID, c.workBaseID, actor)
		results = append(results, result)
		summary["total"]++
		summary[result["status"].(string)]++
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Penempatan disimpan.",
		"data":    httpx.H{"summary": summary, "results": results},
	})
}

// applyPlacement handles **first placement only**. Once a work base appears
// anywhere in the employee's work history, the employee counts as placed:
// changing it is a movement (Pengelolaan Karyawan), not placement, so the board
// rejects it. An empty work base is filled regardless of is_active — resigned
// employees from an import still need their book, and filling it must not
// reopen a work period. Only an employee with no work history at all gets a new
// period (status contract, start/tenure today). Releasing a placement (null
// target) is rejected: this board only places.
func (h *handler) applyPlacement(employeeID int64, target any, actor int64) httpx.H {
	result := httpx.H{"employee_id": employeeID}
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		var employee employeeRow
		if err := tx.Raw(`SELECT id, employee_code, name, is_active FROM employees
			WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, employeeID).Scan(&employee).Error; err != nil || employee.ID == 0 {
			result["status"] = "failed"
			result["message"] = "Karyawan tidak ditemukan."
			return nil
		}

		targetID := int64(0)
		if target != nil {
			targetID = target.(int64)
		}

		// This board only places employees into a book. Releasing a placement is
		// not part of it, so a null target is rejected instead of silently
		// ignored.
		if target == nil {
			result["status"] = "failed"
			result["message"] = "Melepas penempatan tidak tersedia di Employee Placement. Pilih work base tujuan."
			return nil
		}

		var placed struct {
			ID         int64         `gorm:"column:id"`
			WorkBaseID sql.NullInt64 `gorm:"column:work_base_id"`
		}
		tx.Raw(`SELECT id, work_base_id FROM employee_work_histories
			WHERE employee_id = ? AND deleted_at IS NULL AND work_base_id IS NOT NULL
			ORDER BY start_date DESC, id DESC LIMIT 1 FOR UPDATE`, employeeID).Scan(&placed)
		if placed.ID != 0 {
			if targetID != 0 && placed.WorkBaseID.Valid && placed.WorkBaseID.Int64 == targetID {
				result["status"] = "unchanged"
				result["work_base_id"] = target
				return nil
			}
			result["status"] = "failed"
			result["message"] = "Penempatan awal sudah tercatat. Perpindahan work base dilakukan lewat Pengelolaan Karyawan."
			return nil
		}

		// No work base yet: fill the existing period — the running one first,
		// otherwise the latest closed one — without looking at is_active.
		var period struct {
			ID int64 `gorm:"column:id"`
		}
		tx.Raw(`SELECT id FROM employee_work_histories
			WHERE employee_id = ? AND deleted_at IS NULL
			ORDER BY (end_date IS NULL) DESC, start_date DESC, id DESC LIMIT 1 FOR UPDATE`, employeeID).Scan(&period)
		if period.ID != 0 {
			tx.Exec(`UPDATE employee_work_histories SET work_base_id = ?, updated_by = ?, updated_at = NOW() WHERE id = ?`,
				target, actor, period.ID)
			result["status"] = "updated"
			result["work_base_id"] = target
			return nil
		}

		start := today()
		if err := tx.Exec(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, employment_status, start_date, end_date,
			 tenure_start_date, change_reason, created_by, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, 'contract', ?, NULL, ?, 'initial', ?, ?, NOW(), NOW())`,
			uuid4(), employeeID, target, start, start, actor, actor).Error; err != nil {
			return err
		}
		if err := syncActivePeriod(tx, employeeID); err != nil {
			return err
		}
		result["status"] = "created"
		result["work_base_id"] = target
		return nil
	})
	if err != nil {
		result["status"] = "failed"
		result["message"] = err.Error()
	}
	return result
}

func nowTime() time.Time { return time.Now() }
