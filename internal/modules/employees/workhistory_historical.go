package employees

import (
	"net/http"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

// recordHistorical inserts one past work period. It never closes or rewrites
// another period: overlaps are rejected, gaps are allowed, and tenure is chosen
// by HR — an empty tenure starts at the period itself.
func (h *handler) recordHistorical(employeeID int64, data map[string]any, actor int64) (int64, error) {
	var newID int64
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		employee, err := lockEmployee(tx, employeeID)
		if err != nil {
			return err
		}

		start := stringValue(data["start_date"])
		end := stringValue(data["end_date"])
		if !validDate(start) {
			return reject("start_date", "Tanggal mulai tidak sah.")
		}
		if !validDate(end) {
			return reject("end_date", "Tanggal berakhir wajib diisi untuk periode lampau.")
		}
		if end < start {
			return reject("end_date", "Tanggal berakhir tidak boleh lebih awal dari tanggal mulai.")
		}
		if err := assertNoOverlap(tx, employee.ID, start, end, 0, "start_date"); err != nil {
			return err
		}

		status := stringValue(data["employment_status"])
		if status == "" {
			return reject("employment_status", "Status kepegawaian wajib diisi.")
		}
		if !inList(status, activeEmploymentStatuses) {
			return reject("employment_status", "Status berakhir hanya bisa dicatat lewat Pengakhiran Kerja, bukan periode lampau.")
		}

		tenure := stringValue(data["tenure_start_date"])
		if tenure == "" {
			tenure = start
		} else if !validDate(tenure) {
			return reject("tenure_start_date", "Tanggal acuan masa kerja tidak sah.")
		} else if tenure > start {
			return reject("tenure_start_date", "Acuan masa kerja tidak boleh setelah tanggal mulai periode.")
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
			"end_date":          end,
			"actual_end":        nil,
			"tenure_start_date": tenure,
			"change_reason":     "historical",
			"notes":             nilIfEmpty(stringValue(data["notes"])),
		}
		if err := insertWorkHistory(tx, employee.ID, values, actor); err != nil {
			return err
		}
		return tx.Raw("SELECT LAST_INSERT_ID()").Scan(&newID).Error
	})
	return newID, err
}

func (h *handler) workHistoryHistoricalStore(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}

	data := workHistoryData(p)
	errs := fieldErrors{}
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

	id, err := h.recordHistorical(employee.ID, data, h.currentUserID(r))
	if err != nil {
		h.respondWorkError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"data":    h.historyOne(h.loadPeriod(id)),
		"message": "Periode lampau berhasil ditambahkan.",
	})
}
