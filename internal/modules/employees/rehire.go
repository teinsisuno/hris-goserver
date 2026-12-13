package employees

import (
	"fmt"
	"net/http"
	"strings"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

// recordRehire creates a new work period and a new contract for an employee who
// has already left, resets tenure to the new contract start, and reactivates the
// employee. The previous period and termination stay untouched as history.
func (h *handler) recordRehire(employeeID int64, data map[string]any, actor int64) (int64, error) {
	var newID int64
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		employee, err := lockEmployee(tx, employeeID)
		if err != nil {
			return err
		}
		if employee.IsActive {
			return reject("employee", "Karyawan masih aktif. Rekrut ulang hanya untuk karyawan yang sudah keluar.")
		}

		latest, err := latestPeriod(tx, employee.ID)
		if err != nil {
			return err
		}
		if latest.ID == 0 {
			return reject("employee", "Karyawan belum memiliki periode kerja. Gunakan Rekrutmen Baru.")
		}
		if latest.EndDate == "" {
			return reject("employee", "Periode kerja terakhir masih berjalan. Tutup lewat Pengakhiran Kerja lebih dulu.")
		}

		start := stringValue(data["start_date"])
		if !validDate(start) {
			return reject("start_date", "Tanggal mulai tidak sah.")
		}
		if start <= latest.EndDate {
			return reject("start_date", fmt.Sprintf(
				"Tanggal mulai harus setelah periode kerja terakhir berakhir (%s).",
				humanDate(latest.EndDate)))
		}

		status := stringValue(data["employment_status"])
		if status == "" {
			return reject("employment_status", "Status kepegawaian wajib diisi.")
		}
		if !inList(status, activeEmploymentStatuses) {
			return reject("employment_status", "Status berakhir hanya bisa dicatat lewat Pengakhiran Kerja, bukan rekrut ulang.")
		}

		if err := assertNoOverlap(tx, employee.ID, start, "", 0, "start_date"); err != nil {
			return err
		}

		contractType := stringValue(data["contract_type"])
		if contractType == "" {
			return reject("contract_type", "Jenis kontrak wajib diisi.")
		}
		months := int(intValue(data["contract_duration_months"]))
		if contractType == "pkwt" && months <= 0 {
			return reject("contract_duration_months", "Durasi kontrak (bulan) wajib untuk PKWT.")
		}

		values := carriedValues(&latest, data)
		values["start_date"] = start
		values["end_date"] = nil
		values["actual_end"] = nil
		values["tenure_start_date"] = start
		values["change_reason"] = "rehire"
		values["notes"] = nilIfEmpty(stringValue(data["notes"]))
		if values["work_base_id"] == nil {
			return reject("work_base_id", "Base kerja wajib diisi.")
		}
		if err := insertWorkHistory(tx, employee.ID, values, actor); err != nil {
			return err
		}
		if err := syncActivePeriod(tx, employee.ID); err != nil {
			return err
		}
		if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&newID).Error; err != nil {
			return err
		}

		number := strings.TrimSpace(stringValue(data["contract_number"]))
		if err := writeRehireContract(tx, employee, newID, start, contractType, months, number, stringValue(data["notes"]), actor); err != nil {
			return err
		}

		return tx.Exec(`UPDATE employees SET is_active = 1, updated_by = ?, updated_at = NOW() WHERE id = ?`,
			actor, employee.ID).Error
	})
	return newID, err
}

// writeRehireContract closes the latest flag on every existing contract and
// inserts the new active contract that belongs to the rehire period.
func writeRehireContract(tx *gorm.DB, employee *employeeRow, historyID int64, start, contractType string, months int, number, notes string, actor int64) error {
	var endDate any
	var duration any
	if months > 0 {
		end, err := contractEndDate(start, months)
		if err != nil {
			return reject("contract_duration_months", "Durasi kontrak tidak valid.")
		}
		endDate = end
		duration = months
	}

	if number == "" {
		number = nextContractNumber(tx, employee.EmployeeCode, start)
	} else {
		var dup int64
		if err := tx.Table("employee_contracts").
			Where("contract_number = ? AND deleted_at IS NULL", number).
			Count(&dup).Error; err != nil {
			return err
		}
		if dup > 0 {
			return reject("contract_number", "Nomor kontrak sudah dipakai.")
		}
	}

	var maxVersion int64
	if err := tx.Table("employee_contracts").Where("employee_id = ?", employee.ID).
		Select("COALESCE(MAX(version),0)").Scan(&maxVersion).Error; err != nil {
		return err
	}

	if err := tx.Exec(`UPDATE employee_contracts SET is_latest = 0, updated_at = NOW()
		WHERE employee_id = ? AND deleted_at IS NULL`, employee.ID).Error; err != nil {
		return err
	}

	return tx.Exec(`INSERT INTO employee_contracts
		(uuid, employee_id, work_history_id, contract_number, contract_type, start_date, end_date,
		 duration_months, document_path, notes, version, is_latest, status, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, 1, 'active', ?, ?, NOW(), NOW())`,
		uuid4(), employee.ID, historyID, number, contractType, start, endDate, duration,
		nilIfEmpty(notes), maxVersion+1, actor, actor).Error
}

func (h *handler) rehireStore(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}

	user := userFrom(r)
	if user == nil || !user.CanScope("employee_contracts", auth.ScopeCreate) {
		httpx.Err(w, http.StatusForbidden, "Anda tidak memiliki izin membuat kontrak untuk rekrut ulang.")
		return
	}

	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}

	data := workHistoryData(p)
	if p.has("contract_duration_months") {
		if n := p.intOrZero("contract_duration_months"); n > 0 {
			data["contract_duration_months"] = n
		} else {
			data["contract_duration_months"] = nil
		}
	}
	if p.has("contract_number") {
		if v := strings.TrimSpace(p.str("contract_number")); v != "" {
			data["contract_number"] = v
		}
	}

	errs := fieldErrors{}
	if start, _ := data["start_date"].(string); start == "" || !validDate(start) {
		errs.add("start_date", "The start date field is required.")
	}
	contractType := stringValue(data["contract_type"])
	if stringValue(data["employment_status"]) == "" {
		errs.add("employment_status", "The employment status field is required.")
	}
	if contractType == "" {
		errs.add("contract_type", "The contract type field is required.")
	} else if contractType == "pkwt" && intValue(data["contract_duration_months"]) <= 0 {
		errs.add("contract_duration_months", "Durasi kontrak (bulan) wajib untuk PKWT.")
	}
	if err := h.validateWorkFields(data); err != nil {
		ve := err.(*validationError)
		errs.add(ve.Field, ve.Message)
	}
	if err := h.validateRefIDs(data); err != nil {
		ve := err.(*validationError)
		errs.add(ve.Field, ve.Message)
	}
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	id, err := h.recordRehire(employee.ID, data, h.currentUserID(r))
	if err != nil {
		h.respondWorkError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"data":    h.historyOne(h.loadPeriod(id)),
		"message": "Karyawan berhasil direkrut ulang.",
	})
}
