package employees

import (
	"database/sql"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"hris/internal/domain"
)

type validationError struct {
	Field   string
	Message string
}

func (e *validationError) Error() string { return e.Message }

func reject(field, message string) error {
	return &validationError{Field: field, Message: message}
}

var continuingReasons = []string{
	"transfer", "promotion", "demotion", "rotation", "restructuring",
	"suspended", "unpaid_leave", "idle", "appointment",
}

var resetReasons = []string{"initial", "rehire", "no_status"}

var carriedFields = []string{
	"company_id", "work_base_id", "department_id", "position_id",
	"salary_grade_id", "employment_status", "contract_type", "payroll_cycle",
}

var correctableFields = []string{
	"work_base_id", "department_id", "position_id", "employment_status",
	"contract_type", "payroll_cycle", "salary_grade_id", "change_reason",
	"notes", "start_date", "end_date", "tenure_start_date",
}

// ---------------------------------------------------------------------------
// Locking + reads
// ---------------------------------------------------------------------------

func lockEmployee(tx *gorm.DB, id int64) (*employeeRow, error) {
	var row employeeRow
	err := tx.Raw(`SELECT id, uuid, user_id, employee_code, nip, nik, name, photo, no_urut, is_active
		FROM employees WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, id).Scan(&row).Error
	if err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, reject("employee", "Karyawan tidak ditemukan.")
	}
	return &row, nil
}

func latestPeriod(tx *gorm.DB, employeeID int64) (workRow, error) {
	var row workRow
	err := tx.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh
		WHERE wh.employee_id = ? AND wh.deleted_at IS NULL
		ORDER BY wh.start_date DESC, wh.id DESC LIMIT 1 FOR UPDATE`, workColumns), employeeID).Scan(&row).Error
	return row, err
}

func periodByID(tx *gorm.DB, id int64) (workRow, error) {
	var row workRow
	err := tx.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh
		WHERE wh.id = ? AND wh.deleted_at IS NULL FOR UPDATE`, workColumns), id).Scan(&row).Error
	return row, err
}

func valueOf(row workRow, field string) any {
	switch field {
	case "company_id":
		return nullInt(row.CompanyID)
	case "work_base_id":
		return nullInt(row.WorkBaseID)
	case "department_id":
		return nullInt(row.DepartmentID)
	case "position_id":
		return nullInt(row.PositionID)
	case "salary_grade_id":
		return nullInt(row.SalaryGradeID)
	case "employment_status":
		return strOrNil(row.EmploymentStatus)
	case "contract_type":
		return strOrNil(row.ContractType)
	case "payroll_cycle":
		return strOrNil(row.PayrollCycle)
	case "start_date":
		return strOrNil(row.StartDate)
	case "end_date":
		return strOrNil(row.EndDate)
	case "tenure_start_date":
		return strOrNil(row.TenureStartDate)
	case "notes":
		return strOrNil(row.Notes)
	case "change_reason":
		return strOrNil(row.ChangeReason)
	}
	return nil
}

// ---------------------------------------------------------------------------
// recordMovement
// ---------------------------------------------------------------------------

// RecordMovement is the single movement engine. Other packages call this
// exported function instead of writing employee_work_histories directly.
func RecordMovement(db *gorm.DB, employeeID int64, data map[string]any, actor int64) (int64, error) {
	var newID int64
	err := db.Transaction(func(tx *gorm.DB) error {
		employee, err := lockEmployee(tx, employeeID)
		if err != nil {
			return err
		}
		if !employee.IsActive {
			return reject("employee", "Karyawan sudah nonaktif. Pergerakan tidak dapat dilakukan.")
		}

		reason, _ := data["change_reason"].(string)
		effective, _ := data["effective_date"].(string)
		if !validDate(effective) {
			return reject("effective_date", "Tanggal berlaku tidak sah.")
		}

		if !hasPlacementChange(data) {
			return reject("work_base_id", "Pilih minimal satu perubahan (base kerja, bagian, jabatan, status kepegawaian, atau jenis kontrak).")
		}

		previous, err := latestPeriod(tx, employee.ID)
		if err != nil {
			return err
		}

		if previous.ID == 0 {
			values := carriedValues(nil, data)
			values["start_date"] = effective
			values["end_date"] = nil
			values["tenure_start_date"] = effective
			values["change_reason"] = reason
			values["notes"] = nilIfEmpty(stringValue(data["notes"]))
			if err := insertWorkHistory(tx, employee.ID, values, actor); err != nil {
				return err
			}
			if err := syncActivePeriod(tx, employee.ID); err != nil {
				return err
			}
			if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&newID).Error; err != nil {
				return err
			}
			if err := replaceContract(tx, employee, newID, effective, reason, data, actor); err != nil {
				return err
			}
			return nil
		}

		if err := assertEffectiveDateFits(previous, effective, false); err != nil {
			return err
		}

		inheritedEnd := ""
		if previous.EndDate != "" && previous.EndDate >= effective {
			inheritedEnd = previous.EndDate
		}

		if err := closePeriod(tx, previous.ID, addDays(effective, -1), actor); err != nil {
			return err
		}
		if err := assertNoOverlap(tx, employee.ID, effective, inheritedEnd, previous.ID, "effective_date"); err != nil {
			return err
		}

		values := carriedValues(&previous, data)
		values["start_date"] = effective
		values["end_date"] = nilIfEmpty(inheritedEnd)
		values["tenure_start_date"] = resolveTenureStart(previous, reason, effective)
		values["change_reason"] = reason
		values["notes"] = nilIfEmpty(stringValue(data["notes"]))
		if err := insertWorkHistory(tx, employee.ID, values, actor); err != nil {
			return err
		}
		if err := syncActivePeriod(tx, employee.ID); err != nil {
			return err
		}
		if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&newID).Error; err != nil {
			return err
		}
		if err := replaceContract(tx, employee, newID, effective, reason, data, actor); err != nil {
			return err
		}
		return nil
	})
	return newID, err
}

func (h *handler) recordMovement(employeeID int64, data map[string]any, actor int64) (int64, error) {
	return RecordMovement(h.deps.DB, employeeID, data, actor)
}

func stringValue(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func hasPlacementChange(data map[string]any) bool {
	for _, field := range []string{"work_base_id", "department_id", "position_id", "employment_status", "contract_type"} {
		v, ok := data[field]
		if !ok || v == nil {
			continue
		}
		if n, ok := v.(int64); ok {
			if n != 0 {
				return true
			}
			continue
		}
		if s, ok := v.(string); ok {
			if s != "" {
				return true
			}
			continue
		}
		return true
	}
	return false
}

func carriedValues(previous *workRow, data map[string]any) map[string]any {
	values := map[string]any{}
	for _, field := range carriedFields {
		if v, ok := data[field]; ok && v != nil {
			values[field] = v
			continue
		}
		if previous != nil {
			values[field] = valueOf(*previous, field)
		} else {
			values[field] = nil
		}
	}
	return values
}

func resolveTenureStart(previous workRow, reason, effective string) string {
	if inList(reason, resetReasons) {
		return effective
	}
	return firstNonEmpty(previous.TenureStartDate, previous.StartDate, effective)
}

func closePeriod(tx *gorm.DB, id int64, endDate string, actor int64) error {
	return tx.Exec(`UPDATE employee_work_histories SET end_date = ?, updated_by = ?, updated_at = NOW() WHERE id = ?`,
		endDate, actor, id).Error
}

// syncActivePeriod activates the newest period after a new period is created.
// Manual switches stay untouched by later edits.
func syncActivePeriod(tx *gorm.DB, employeeID int64) error {
	return domain.SyncActivePeriod(tx, employeeID)
}

// setActivePeriod is the manual override behind the Periode Aktif switch. At
// most one period per employee may be active: turning a second one on is
// rejected until the active period is turned off first.
func (h *handler) setActivePeriod(employeeID, periodID int64, active bool, actor int64) (workRow, error) {
	var row workRow
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		// Serialize switches per employee so two requests cannot both see
		// "no active period" and both turn theirs on.
		if _, err := lockEmployee(tx, employeeID); err != nil {
			return err
		}
		period, err := periodByID(tx, periodID)
		if err != nil {
			return err
		}
		if period.ID == 0 || period.EmployeeID != employeeID {
			return reject("period", "Periode kerja tidak ditemukan.")
		}

		if active {
			var activeIDs []int64
			if err := tx.Raw(`SELECT id FROM employee_work_histories
				WHERE employee_id = ? AND deleted_at IS NULL AND periode_aktif = 1 AND id <> ?
				FOR UPDATE`, employeeID, period.ID).Scan(&activeIDs).Error; err != nil {
				return err
			}
			if len(activeIDs) > 0 {
				return reject("periode_aktif", "Masih ada periode aktif. Nonaktifkan periode itu dulu.")
			}
		}

		flag := 0
		if active {
			flag = 1
		}
		if err := tx.Exec(`UPDATE employee_work_histories SET periode_aktif = ?, updated_by = ?, updated_at = NOW()
			WHERE id = ?`, flag, actor, period.ID).Error; err != nil {
			return err
		}
		return tx.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh WHERE wh.id = ?`, workColumns), period.ID).Scan(&row).Error
	})
	return row, err
}

func assertNoOverlap(tx *gorm.DB, employeeID int64, start, end string, ignoreID int64, field string) error {
	if end == "" {
		end = "9999-12-31"
	}
	query := `SELECT COUNT(*) FROM employee_work_histories
		WHERE employee_id = ? AND deleted_at IS NULL AND start_date <= ?
		  AND (end_date IS NULL OR end_date >= ?)`
	args := []any{employeeID, end, start}
	if ignoreID > 0 {
		query += " AND id <> ?"
		args = append(args, ignoreID)
	}
	var count int64
	tx.Raw(query, args...).Scan(&count)
	if count > 0 {
		return reject(field, "Periode kerja bertumpang tindih dengan periode lain. Periksa tanggal berlaku.")
	}
	return nil
}

func assertEffectiveDateFits(period workRow, effective string, allowEqual bool) error {
	if period.EndDate != "" && period.EndDate < effective {
		return reject("effective_date", fmt.Sprintf(
			"Tanggal berlaku (%s) berada setelah periode kerja terakhir berakhir (%s). Lakukan penempatan awal terlebih dahulu.",
			humanDate(effective), humanDate(period.EndDate)))
	}
	if effective < period.StartDate {
		return reject("effective_date", fmt.Sprintf(
			"Tanggal berlaku (%s) lebih awal dari tanggal mulai periode berjalan (%s).",
			humanDate(effective), humanDate(period.StartDate)))
	}
	if !allowEqual && effective == period.StartDate {
		return reject("effective_date", fmt.Sprintf(
			"Tanggal berlaku harus setelah tanggal mulai periode berjalan (%s). Pilih tanggal berikutnya.",
			humanDate(period.StartDate)))
	}
	return nil
}

// replaceContract closes the current contract and writes the new one for an
// appointment or demotion. The work-history period and the contract row are
// created in the same transaction.
func replaceContract(tx *gorm.DB, employee *employeeRow, historyID int64, effective, reason string, data map[string]any, actor int64) error {
	if reason != "appointment" && reason != "demotion" {
		return nil
	}

	limit := addDays(effective, -1)
	var contracts []struct {
		ID        int64
		StartDate string
		EndDate   string
	}
	if err := tx.Raw(`SELECT id, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date
		FROM employee_contracts WHERE employee_id = ? AND is_latest = 1 AND deleted_at IS NULL FOR UPDATE`,
		employee.ID).Scan(&contracts).Error; err != nil {
		return err
	}
	for _, c := range contracts {
		endDate := limit
		if c.EndDate != "" && c.EndDate < limit {
			endDate = c.EndDate
		}
		if c.StartDate != "" && endDate < c.StartDate {
			endDate = c.StartDate
		}
		duration := sql.NullInt64{}
		tx.Raw(`SELECT TIMESTAMPDIFF(MONTH, ?, ?)`, c.StartDate, endDate).Scan(&duration)
		if err := tx.Exec(`UPDATE employee_contracts SET end_date = ?, duration_months = ?, status = 'expired',
			is_latest = 0, updated_by = ?, updated_at = NOW() WHERE id = ?`,
			endDate, duration, actor, c.ID).Error; err != nil {
			return err
		}
	}
	expectedStart := ""
	for _, c := range contracts {
		if c.EndDate != "" {
			expectedStart = addDays(c.EndDate, 1)
		}
	}
	if expectedStart != "" && effective != expectedStart && !boolValue(data["_bypass_contract_date"]) {
		return reject("effective_date", fmt.Sprintf(
			"Tanggal berlaku harus %s (sehari setelah kontrak terakhir berakhir).",
			humanDate(expectedStart)))
	}

	contractType := strings.TrimSpace(stringValue(data["contract_type"]))
	if contractType == "" {
		return reject("contract_type", "Jenis kontrak wajib diisi untuk pengangkatan/demosi.")
	}
	months := int(intValue(data["contract_duration_months"]))
	if contractType == "pkwt" && months <= 0 {
		return reject("contract_duration_months", "Durasi kontrak (bulan) wajib untuk PKWT.")
	}
	var endDate any
	var duration any
	if months > 0 {
		end, err := contractEndDate(effective, months)
		if err != nil {
			return reject("contract_duration_months", "Durasi kontrak tidak valid.")
		}
		endDate = end
		duration = months
	}

	number := strings.TrimSpace(stringValue(data["contract_number"]))
	if number == "" {
		number = nextContractNumber(tx, employee.EmployeeCode, effective)
	} else {
		var dup int64
		tx.Table("employee_contracts").Where("contract_number = ?", number).Count(&dup)
		if dup > 0 {
			return reject("contract_number", "Nomor kontrak sudah dipakai.")
		}
	}
	var maxVersion int64
	tx.Table("employee_contracts").Where("employee_id = ?", employee.ID).
		Select("COALESCE(MAX(version),0)").Scan(&maxVersion)
	return tx.Exec(`INSERT INTO employee_contracts
		(uuid, employee_id, work_history_id, contract_number, contract_type, start_date, end_date,
		 duration_months, document_path, notes, version, is_latest, status, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, 1, 'active', ?, ?, NOW(), NOW())`,
		uuid4(), employee.ID, historyID, number, contractType, effective, endDate, duration,
		nilIfEmpty(stringValue(data["notes"])), maxVersion+1, actor, actor).Error
}

func nextContractNumber(tx *gorm.DB, employeeCode, effective string) string {
	base := "AUTO-" + strings.ReplaceAll(strings.TrimSpace(employeeCode), " ", "") + "-" + strings.ReplaceAll(effective, "-", "")
	candidate := base
	for i := 2; ; i++ {
		var count int64
		tx.Table("employee_contracts").Where("contract_number = ?", candidate).Count(&count)
		if count == 0 {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
	}
}

// ---------------------------------------------------------------------------
// recordInitial
// ---------------------------------------------------------------------------

func (h *handler) recordInitial(employeeID int64, data map[string]any, actor int64) (int64, error) {
	var newID int64
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		employee, err := lockEmployee(tx, employeeID)
		if err != nil {
			return err
		}
		if !employee.IsActive {
			return reject("employee", "Karyawan sudah nonaktif. Rekrutmen tidak dapat dicatat.")
		}
		var count int64
		tx.Table("employee_work_histories").Where("employee_id = ? AND deleted_at IS NULL", employee.ID).Count(&count)
		if count > 0 {
			return reject("employee", "Karyawan ini sudah punya periode kerja. Gunakan tombol pergerakan atau koreksi periode.")
		}

		start, _ := data["start_date"].(string)
		if !validDate(start) {
			return reject("start_date", "Tanggal mulai tidak sah.")
		}
		status := stringValue(data["employment_status"])
		if status == "" {
			status = "contract"
		}
		if !inList(status, activeEmploymentStatuses) {
			return reject("employment_status", "Status berakhir hanya bisa dicatat lewat Pengakhiran Kerja, bukan rekrutmen.")
		}
		tenureStart := stringValue(data["tenure_start_date"])
		if !validDate(tenureStart) {
			tenureStart = start
		}
		values := map[string]any{
			"company_id":        nilIfZero(intValue(data["company_id"])),
			"work_base_id":      nilIfZero(intValue(data["work_base_id"])),
			"department_id":     nilIfZero(intValue(data["department_id"])),
			"position_id":       nilIfZero(intValue(data["position_id"])),
			"salary_grade_id":   nilIfZero(intValue(data["salary_grade_id"])),
			"employment_status": status,
			"contract_type":     nilIfEmpty(stringValue(data["contract_type"])),
			"payroll_cycle":     nilIfEmpty(stringValue(data["payroll_cycle"])),
			"start_date":        start,
			"end_date":          nil,
			"actual_end":        nil,
			"tenure_start_date": tenureStart,
			"change_reason":     "initial",
			"notes":             nilIfEmpty(stringValue(data["notes"])),
		}
		if err := insertWorkHistory(tx, employee.ID, values, actor); err != nil {
			return err
		}
		if err := syncActivePeriod(tx, employee.ID); err != nil {
			return err
		}
		return tx.Raw("SELECT LAST_INSERT_ID()").Scan(&newID).Error
	})
	return newID, err
}

func intValue(v any) int64 {
	switch t := v.(type) {
	case nil:
		return 0
	case int64:
		return t
	case int:
		return int64(t)
	case float64:
		return int64(t)
	case string:
		var n int64
		fmt.Sscanf(strings.TrimSpace(t), "%d", &n)
		return n
	}
	return 0
}

// ---------------------------------------------------------------------------
// recordTermination
// ---------------------------------------------------------------------------

// recordTermination closes the employee's latest work period and writes the
// termination record. `bypass` is set for a superadmin repair: the employee may
// already be inactive, and when a live termination row exists (imports can
// leave it pointing at an older period) that row is re-pointed at the period
// being closed instead of inserting a duplicate.
func (h *handler) recordTermination(employeeID int64, data map[string]any, actor int64, bypass bool) (int64, error) {
	var terminationID int64
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		employee, err := lockEmployee(tx, employeeID)
		if err != nil {
			return err
		}
		if !employee.IsActive && !bypass {
			return reject("employee", "Karyawan sudah nonaktif. Pengakhiran tidak dapat dilakukan.")
		}

		effective, _ := data["effective_date"].(string)
		if !validDate(effective) {
			return reject("effective_date", "Tanggal efektif tidak sah.")
		}
		terminationDate, _ := data["termination_date"].(string)
		if !validDate(terminationDate) {
			return reject("termination_date", "Tanggal terminasi tidak sah.")
		}
		terminationType, _ := data["termination_type"].(string)
		if terminationType == "" {
			return reject("termination_type", "Jenis pengakhiran wajib diisi.")
		}

		period, err := latestPeriod(tx, employee.ID)
		if err != nil {
			return err
		}
		if period.ID == 0 {
			return reject("effective_date", "Karyawan belum memiliki periode kerja untuk diakhiri.")
		}
		// An import can leave the latest period open after the employee was
		// already deactivated. The ordinary flow requires the effective date to
		// fit that period; the superadmin repair does not.
		if !bypass {
			if err := assertEffectiveDateFits(period, effective, true); err != nil {
				return err
			}
		}

		previousStatus := sql.NullString{String: period.EmploymentStatus, Valid: period.EmploymentStatus != ""}
		endDate := h.periodEndFor(tx, effective)

		notes := firstNonEmpty(stringValue(data["reason"]), stringValue(data["settlement_notes"]))
		tx.Exec(`UPDATE employee_work_histories SET end_date = ?, actual_end = ?, employment_status = ?,
			notes = ?, change_reason = ?, updated_by = ?, updated_at = NOW() WHERE id = ?`,
			endDate, effective, terminationType, nilIfEmpty(notes), terminationType, actor, period.ID)

		var existingID int64
		if bypass {
			tx.Raw(`SELECT id FROM employee_terminations WHERE employee_id = ? AND deleted_at IS NULL
				ORDER BY effective_date DESC, id DESC LIMIT 1 FOR UPDATE`, employee.ID).Scan(&existingID)
		}

		if existingID != 0 {
			terminationID = existingID
			if err := tx.Exec(`UPDATE employee_terminations SET work_history_id = ?, termination_type = ?,
				termination_date = ?, effective_date = ?, reason = ?, settlement_amount = ?,
				settlement_notes = ?, is_eligible_for_rehire = ?, clearance_asset = ?, clearance_finance = ?,
				clearance_it = ?, clearance_notes = ?, approval_status = 'approved', approved_by = ?,
				approved_at = NOW(), updated_by = ?, updated_at = NOW() WHERE id = ?`,
				period.ID, terminationType, terminationDate, effective, nilIfEmpty(stringValue(data["reason"])),
				nilIfEmpty(stringValue(data["settlement_amount"])), nilIfEmpty(stringValue(data["settlement_notes"])),
				boolValue(data["is_eligible_for_rehire"]), boolValue(data["clearance_asset"]),
				boolValue(data["clearance_finance"]), boolValue(data["clearance_it"]),
				nilIfEmpty(stringValue(data["clearance_notes"])), actor, actor, existingID).Error; err != nil {
				return err
			}
		} else {
			cols := []string{"uuid", "employee_id", "work_history_id", "termination_type",
				"termination_date", "effective_date", "reason", "settlement_amount", "settlement_notes",
				"is_eligible_for_rehire", "clearance_asset", "clearance_finance", "clearance_it",
				"clearance_notes", "approval_status", "approved_by", "approved_at",
				"created_by", "updated_by", "created_at", "updated_at"}
			args := []any{uuid4(), employee.ID, period.ID, terminationType,
				terminationDate, effective, nilIfEmpty(stringValue(data["reason"])),
				nilIfEmpty(stringValue(data["settlement_amount"])), nilIfEmpty(stringValue(data["settlement_notes"])),
				boolValue(data["is_eligible_for_rehire"]), boolValue(data["clearance_asset"]),
				boolValue(data["clearance_finance"]), boolValue(data["clearance_it"]),
				nilIfEmpty(stringValue(data["clearance_notes"])), "approved", actor, nowTime(),
				actor, actor, nowTime(), nowTime()}

			if h.prevStatusCol {
				cols = append(cols, "previous_employment_status")
				args = append(args, nullString(previousStatus))
			}
			placeholders := make([]string, len(cols))
			for i := range cols {
				placeholders[i] = "?"
			}
			if err := tx.Exec("INSERT INTO employee_terminations ("+strings.Join(cols, ", ")+
				") VALUES ("+strings.Join(placeholders, ", ")+")", args...).Error; err != nil {
				return err
			}
			if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&terminationID).Error; err != nil {
				return err
			}
		}

		tx.Exec(`UPDATE employees SET is_active = 0, updated_by = ?, updated_at = NOW() WHERE id = ?`, actor, employee.ID)
		return nil
	})
	return terminationID, err
}

func boolValue(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "1" || strings.EqualFold(t, "true")
	case float64:
		return t != 0
	case int64:
		return t != 0
	}
	return false
}

func (h *handler) periodEndFor(tx *gorm.DB, date string) string {
	var end sql.NullString
	tx.Raw(`SELECT DATE_FORMAT(end_date,'%Y-%m-%d') FROM pay_periods
		WHERE deleted_at IS NULL AND start_date <= ? AND end_date >= ?
		ORDER BY start_date DESC LIMIT 1`, date, date).Scan(&end)
	if end.Valid && end.String != "" {
		return end.String
	}
	return endOfMonth(date)
}

// ---------------------------------------------------------------------------
// cancelTermination
// ---------------------------------------------------------------------------

func (h *handler) cancelTermination(employeeID, terminationID int64, actor int64) error {
	return h.deps.DB.Transaction(func(tx *gorm.DB) error {
		var termination struct {
			ID          int64          `gorm:"column:id"`
			EmployeeID  int64          `gorm:"column:employee_id"`
			WorkHistory sql.NullInt64  `gorm:"column:work_history_id"`
			Effective   sql.NullString `gorm:"column:effective_date"`
			PrevStatus  sql.NullString `gorm:"column:previous_employment_status"`
			DeletedAt   sql.NullTime   `gorm:"column:deleted_at"`
		}
		selectCols := `id, employee_id, work_history_id, DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective_date, deleted_at`
		if h.prevStatusCol {
			selectCols += ", previous_employment_status"
		}
		tx.Raw(`SELECT `+selectCols+` FROM employee_terminations WHERE id = ? AND deleted_at IS NULL FOR UPDATE`,
			terminationID).Scan(&termination)
		if termination.ID == 0 || termination.EmployeeID != employeeID {
			return reject("termination", "Pengakhiran tidak ditemukan.")
		}

		employee, err := lockEmployee(tx, employeeID)
		if err != nil {
			return err
		}

		var latestID int64
		tx.Raw(`SELECT id FROM employee_terminations WHERE employee_id = ? AND deleted_at IS NULL
			ORDER BY effective_date DESC, id DESC LIMIT 1 FOR UPDATE`, employeeID).Scan(&latestID)
		if latestID != termination.ID {
			return reject("termination", "Hanya pengakhiran terakhir yang bisa dibatalkan. Ada pengakhiran yang lebih baru untuk karyawan ini.")
		}

		if !termination.WorkHistory.Valid {
			return reject("termination", "Pengakhiran ini tidak lagi menunjuk periode kerja yang ada, jadi tidak ada periode yang bisa dibuka kembali. Periksa riwayat kerjanya lebih dulu.")
		}
		period, err := periodByID(tx, termination.WorkHistory.Int64)
		if err != nil || period.ID == 0 {
			return reject("termination", "Pengakhiran ini tidak lagi menunjuk periode kerja yang ada, jadi tidak ada periode yang bisa dibuka kembali. Periksa riwayat kerjanya lebih dulu.")
		}

		successor, err := successorOf(tx, period)
		if err != nil {
			return err
		}
		if successor.ID != 0 {
			return reject("termination", fmt.Sprintf(
				"Karyawan sudah punya periode kerja setelah pengakhiran (mulai %s). Membatalkan pengakhiran akan membuat periode bertumpang tindih.",
				humanDate(successor.StartDate)))
		}

		effective := termination.Effective.String
		recordedEnd := period.ActualEnd
		if recordedEnd == "" {
			recordedEnd = period.EndDate
		}
		if recordedEnd != "" && recordedEnd != effective {
			return reject("termination", fmt.Sprintf(
				"Periode terakhir berakhir pada %s, bukan pada tanggal efektif pengakhiran (%s). Periksa riwayat kerja sebelum membatalkan.",
				humanDate(recordedEnd), humanDate(effective)))
		}
		if err := assertNoOverlap(tx, employee.ID, period.StartDate, "", period.ID, "termination"); err != nil {
			return err
		}

		status := period.EmploymentStatus
		if termination.PrevStatus.Valid && termination.PrevStatus.String != "" {
			status = termination.PrevStatus.String
		} else if !inList(status, activeEmploymentStatuses) {
			// The deployment schema may predate `previous_employment_status`.
			// Fall back to the predecessor period's form of work so cancelling a
			// termination does not leave the employee flagged as resigned.
			var previous workRow
			tx.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh
				WHERE wh.employee_id = ? AND wh.id <> ? AND wh.deleted_at IS NULL
				  AND (wh.start_date < ? OR (wh.start_date = ? AND wh.id < ?))
				ORDER BY wh.start_date DESC, wh.id DESC LIMIT 1`, workColumns),
				period.EmployeeID, period.ID, period.StartDate, period.StartDate, period.ID).Scan(&previous)
			if previous.ID != 0 && inList(previous.EmploymentStatus, activeEmploymentStatuses) {
				status = previous.EmploymentStatus
			}
		}

		tx.Exec(`UPDATE employee_work_histories SET end_date = NULL, actual_end = NULL,
			employment_status = ?, updated_by = ?, updated_at = NOW() WHERE id = ?`,
			nilIfEmpty(status), actor, period.ID)
		tx.Exec(`UPDATE employee_terminations SET deleted_at = NOW(), updated_by = ?, updated_at = NOW() WHERE id = ?`,
			actor, termination.ID)
		tx.Exec(`UPDATE employees SET is_active = 1, updated_by = ?, updated_at = NOW() WHERE id = ?`, actor, employee.ID)
		return nil
	})
}

func successorOf(tx *gorm.DB, period workRow) (workRow, error) {
	var row workRow
	err := tx.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh
		WHERE wh.employee_id = ? AND wh.id <> ? AND wh.deleted_at IS NULL
		  AND (wh.start_date > ? OR (wh.start_date = ? AND wh.id > ?))
		ORDER BY wh.start_date ASC, wh.id ASC LIMIT 1`, workColumns),
		period.EmployeeID, period.ID, period.StartDate, period.StartDate, period.ID).Scan(&row).Error
	return row, err
}

// ---------------------------------------------------------------------------
// correctPeriod
// ---------------------------------------------------------------------------

func (h *handler) correctPeriod(employeeID, periodID int64, data map[string]any, actor int64) (workRow, error) {
	var result workRow
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		period, err := periodByID(tx, periodID)
		if err != nil || period.ID == 0 || period.EmployeeID != employeeID {
			return reject("period", "Periode kerja tidak ditemukan.")
		}
		employee, err := lockEmployee(tx, employeeID)
		if err != nil {
			return err
		}

		var terminationCount int64
		tx.Table("employee_terminations").Where("work_history_id = ? AND deleted_at IS NULL", period.ID).Count(&terminationCount)
		terminated := terminationCount > 0

		changes := map[string]any{}
		for _, field := range correctableFields {
			value, ok := data[field]
			if !ok {
				continue
			}
			newValue := ""
			if value != nil {
				newValue = stringValue(value)
			}
			current := stringValue(valueOf(period, field))
			if field == "start_date" || field == "end_date" || field == "tenure_start_date" {
				if newValue != "" {
					normalised, okDate := parseDate(newValue)
					if !okDate {
						return reject(field, "Tanggal tidak sah.")
					}
					newValue = normalised
				}
			}
			if current == newValue {
				continue
			}
			// `historical` is an immutable marker: it gates the relaxed delete
			// rule, so it must never be assignable through Koreksi.
			if field == "change_reason" && newValue == "historical" {
				return reject("change_reason", "Alasan \"Periode Historis\" hanya dipakai oleh periode yang dibuat lewat Tambah Periode Lampau.")
			}
			if terminated && (field == "end_date" || field == "employment_status") {
				if field == "end_date" {
					return reject(field, "Periode ini ditutup oleh pengakhiran kerja. Tanggal berakhirnya hanya bisa diubah lewat alur pengakhiran.")
				}
				return reject(field, "Status periode ini ditetapkan oleh pengakhiran kerja. Batalkan pengakhiran bila statusnya ingin diubah.")
			}
			if field == "employment_status" && newValue != "" && !inList(newValue, activeEmploymentStatuses) {
				return reject("employment_status", "Status berakhir hanya bisa dicatat lewat Pengakhiran Kerja, bukan koreksi periode.")
			}
			if value == nil || newValue == "" {
				changes[field] = nil
			} else if field == "work_base_id" || field == "department_id" || field == "position_id" || field == "salary_grade_id" {
				changes[field] = intValue(value)
			} else {
				changes[field] = newValue
			}
		}

		if len(changes) == 0 {
			return reject("notes", "Tidak ada perubahan yang dicatat.")
		}

		// Only `notes` is harmless; anything else is blocked by transaction traces.
		onlyNotes := true
		for field := range changes {
			if field != "notes" {
				onlyNotes = false
			}
		}
		if !onlyNotes {
			blockers := correctionBlockers(tx, period, period.StartDate, firstNonEmpty(period.EndDate, "9999-12-31"))
			if len(blockers) > 0 {
				return reject("period", "Periode ini sudah dirujuk data lain: "+strings.Join(blockers, ", ")+
					". Hanya catatan yang boleh diubah. Bereskan data itu lebih dulu.")
			}
		}

		start := period.StartDate
		if v, ok := changes["start_date"]; ok {
			if v == nil {
				start = ""
			} else {
				start = fmt.Sprint(v)
			}
		}
		end := period.EndDate
		if v, ok := changes["end_date"]; ok {
			if v == nil {
				end = ""
			} else {
				end = fmt.Sprint(v)
			}
		}
		if start == "" {
			return reject("start_date", "Tanggal mulai periode tidak boleh kosong.")
		}
		if end != "" && end < start {
			return reject("end_date", "Tanggal berakhir tidak boleh lebih awal dari tanggal mulai periode.")
		}
		if end == "" && !employee.IsActive {
			return reject("end_date", "Karyawan sudah nonaktif; periode terakhirnya tidak boleh dibuka kembali menjadi periode berjalan.")
		}
		if err := assertNoOverlap(tx, employee.ID, start, end, period.ID, "start_date"); err != nil {
			return err
		}

		sets := []string{}
		args := []any{}
		for field, value := range changes {
			sets = append(sets, field+" = ?")
			args = append(args, value)
		}
		sets = append(sets, "updated_by = ?", "updated_at = NOW()")
		args = append(args, actor, period.ID)
		if err := tx.Exec("UPDATE employee_work_histories SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
			return err
		}

		return tx.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh WHERE wh.id = ?`, workColumns), period.ID).Scan(&result).Error
	})
	return result, err
}

func correctionBlockers(tx *gorm.DB, period workRow, start, end string) []string {
	var blockers []string
	check := func(label, query string, args ...any) {
		var count int64
		tx.Raw(query, args...).Scan(&count)
		if count > 0 {
			blockers = append(blockers, label)
		}
	}

	check("pengakhiran kerja", `SELECT COUNT(*) FROM employee_terminations
		WHERE work_history_id = ? AND deleted_at IS NULL`, period.ID)
	check("jadwal (roster)", `SELECT COUNT(*) FROM sch_employee_shift_rosters
		WHERE employee_id = ? AND deleted_at IS NULL AND date >= ? AND date <= ?`, period.EmployeeID, start, end)
	check("kehadiran", `SELECT (
			(SELECT COUNT(*) FROM att_prepares WHERE employee_id = ? AND deleted_at IS NULL AND date >= ? AND date <= ?)
		  + (SELECT COUNT(*) FROM att_manual_detect WHERE employee_id = ? AND date >= ? AND date <= ?)
		  + (SELECT COUNT(*) FROM att_records WHERE employee_id = ? AND deleted_at IS NULL AND tanggal_transaksi >= ? AND tanggal_transaksi <= ?)
		  + (SELECT COUNT(*) FROM att_consecutive_days WHERE employee_id = ? AND deleted_at IS NULL AND start_date <= ? AND end_date >= ?)
		)`, period.EmployeeID, start, end, period.EmployeeID, start, end,
		period.EmployeeID, start, end, period.EmployeeID, end, start)
	check("hasil payroll", `SELECT COUNT(*) FROM pay_records pr
		JOIN pay_periods pp ON pp.id = pr.pay_period_id
		WHERE pr.employee_id = ? AND pr.deleted_at IS NULL AND pp.start_date <= ? AND pp.end_date >= ?`,
		period.EmployeeID, end, start)

	return blockers
}

// ---------------------------------------------------------------------------
// deletePeriod
// ---------------------------------------------------------------------------

func (h *handler) deletePeriod(employeeID, periodID int64, actor int64) error {
	return h.deps.DB.Transaction(func(tx *gorm.DB) error {
		period, err := periodByID(tx, periodID)
		if err != nil || period.ID == 0 || period.EmployeeID != employeeID {
			return reject("period", "Periode kerja tidak ditemukan.")
		}
		// A historical period is a correction row: it may sit before later
		// periods, so the successor rule does not apply. Data references
		// (roster/attendance/payroll) are ignored too because the row itself is
		// the thing being corrected away.
		historical := period.ChangeReason == "historical"

		successor, err := successorOf(tx, period)
		if err != nil {
			return err
		}
		if successor.ID != 0 && !historical {
			return reject("period", fmt.Sprintf(
				"Periode ini bukan periode terakhir (ada periode yang mulai %s). Menghapusnya meninggalkan celah tanggal — hapus dari periode terakhir, atau koreksi tanggal berakhirnya.",
				humanDate(successor.StartDate)))
		}
		if period.EndDate == "" {
			return reject("period", "Periode yang masih berjalan tidak bisa dihapus. Tutup periodenya lebih dulu lewat pengakhiran kerja.")
		}
		var total int64
		tx.Table("employee_work_histories").Where("employee_id = ? AND deleted_at IS NULL", period.EmployeeID).Count(&total)
		if total <= 1 {
			return reject("period", "Ini satu-satunya periode kerja karyawan. Menghapusnya menghilangkan seluruh riwayat kepegawaiannya.")
		}

		if !historical {
			blockers := deleteBlockers(tx, period, period.StartDate, period.EndDate)
			if len(blockers) > 0 {
				return reject("period", "Periode ini masih dirujuk data lain: "+strings.Join(blockers, ", ")+
					". Hapus atau pindahkan data itu lebih dulu.")
			}
		}

		return tx.Exec(`UPDATE employee_work_histories SET deleted_at = NOW(), updated_by = ?, updated_at = NOW() WHERE id = ?`,
			actor, period.ID).Error
	})
}

func deleteBlockers(tx *gorm.DB, period workRow, start, end string) []string {
	blockers := correctionBlockers(tx, period, start, end)
	var count int64
	tx.Raw(`SELECT COUNT(*) FROM employee_salaries
		WHERE employee_id = ? AND deleted_at IS NULL AND effective_date >= ? AND effective_date <= ?`,
		period.EmployeeID, start, end).Scan(&count)
	if count > 0 {
		blockers = append(blockers, "gaji (riwayat nilai)")
	}
	tx.Raw(`SELECT COUNT(*) FROM employee_salary_components esc
		JOIN pay_periods pp ON pp.id = esc.pay_period_id
		WHERE esc.employee_id = ? AND pp.deleted_at IS NULL AND pp.start_date <= ? AND pp.end_date >= ?`,
		period.EmployeeID, end, start).Scan(&count)
	if count > 0 {
		blockers = append(blockers, "hak komponen gaji")
	}
	return blockers
}
