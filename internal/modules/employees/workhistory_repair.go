package employees

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/httpx"
)

var repairPeriodFields = []string{
	"employment_status", "contract_type", "payroll_cycle",
	"start_date", "end_date", "actual_end", "tenure_start_date", "periode_aktif",
}

// repairPeriodData hanya mengambil delapan field yang boleh diperbaiki.
func repairPeriodData(p *payload) map[string]any {
	data := map[string]any{}
	for _, field := range []string{"employment_status", "contract_type", "payroll_cycle"} {
		if p.has(field) {
			data[field] = nilIfEmpty(p.str(field))
		}
	}
	for _, field := range []string{"start_date", "end_date", "actual_end", "tenure_start_date"} {
		if !p.has(field) {
			continue
		}
		value := p.str(field)
		if value == "" {
			data[field] = nil
			continue
		}
		if normalised, ok := parseDate(value); ok {
			data[field] = normalised
		} else {
			data[field] = value
		}
	}
	if p.has("periode_aktif") {
		data["periode_aktif"] = p.boolean("periode_aktif")
	}
	return data
}

func (h *handler) workHistoryRepair(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	historyID := parseInt(chi.URLParam(r, "history"))
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	data := repairPeriodData(p)
	if len(data) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada perubahan yang dicatat.")
		return
	}

	errs := fieldErrors{}
	if v, ok := data["employment_status"].(string); ok && v != "" {
		statuses := loadKonstanta(h.deps.DB, grupEmploymentStatus)
		terminations := loadKonstanta(h.deps.DB, grupTerminationType)
		if !statuses.has(v) && !terminations.has(v) {
			errs.add("employment_status", "Status kepegawaian tidak sah.")
		}
	}
	for _, item := range []struct{ field, grup string }{
		{"contract_type", grupContractType},
		{"payroll_cycle", grupPayrollCycle},
	} {
		if v, ok := data[item.field].(string); ok && v != "" && !h.hasKonstanta(item.grup, v) {
			errs.add(item.field, "Nilai tidak sah.")
		}
	}
	if v, ok := data["start_date"]; ok && stringValue(v) == "" {
		errs.add("start_date", "Tanggal mulai wajib diisi.")
	}
	for _, field := range []string{"start_date", "end_date", "actual_end", "tenure_start_date"} {
		if v, ok := data[field].(string); ok && v != "" && !validDate(v) {
			errs.add(field, "Tanggal tidak sah.")
		}
	}
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	updated, err := h.repairPeriod(employee.ID, historyID, data, h.currentUserID(r))
	if err != nil {
		h.respondWorkError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    h.historyOne(updated),
		"message": "Periode kerja berhasil diperbaiki.",
	})
}

func (h *handler) repairPeriod(employeeID, periodID int64, data map[string]any, actor int64) (workRow, error) {
	var result workRow
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		employee, err := lockEmployee(tx, employeeID)
		if err != nil {
			return err
		}
		period, err := periodByID(tx, periodID)
		if err != nil || period.ID == 0 || period.EmployeeID != employeeID {
			return reject("period", "Periode kerja tidak ditemukan.")
		}

		start := period.StartDate
		if v, ok := data["start_date"]; ok {
			start = stringValue(v)
		}
		end := period.EndDate
		if v, ok := data["end_date"]; ok {
			end = stringValue(v)
		}
		tenure := period.TenureStartDate
		if v, ok := data["tenure_start_date"]; ok {
			tenure = stringValue(v)
		}
		actual := period.ActualEnd
		if v, ok := data["actual_end"]; ok {
			actual = stringValue(v)
		}

		if start == "" {
			return reject("start_date", "Tanggal mulai periode wajib diisi.")
		}
		if end != "" && end < start {
			return reject("end_date", "Tanggal berakhir tidak boleh lebih awal dari tanggal mulai.")
		}
		if tenure != "" && tenure > start {
			return reject("tenure_start_date", "Acuan masa kerja tidak boleh setelah tanggal mulai.")
		}
		if actual != "" && end == "" {
			return reject("actual_end", "Tanggal aktual berakhir memerlukan tanggal berakhir periode.")
		}
		if actual != "" && actual > end {
			return reject("actual_end", "Tanggal aktual berakhir tidak boleh setelah tanggal berakhir periode.")
		}
		// Hanya transisi tertutup -> terbuka yang dilarang untuk karyawan
		// nonaktif. Periode yang sudah terbuka sejak awal adalah data rusak
		// yang justru sedang diperbaiki lewat endpoint ini.
		if end == "" && period.EndDate != "" && !employee.IsActive {
			return reject("end_date", "Karyawan sudah nonaktif; periode terakhirnya tidak boleh dibuka kembali menjadi periode berjalan.")
		}
		// Hanya perubahan tanggal yang perlu memeriksa overlap. Data lama bisa
		// sudah tumpang tindih; repair non-tanggal (mis. periode_aktif atau
		// status) tidak boleh terhalang oleh kerusakan yang sedang diperbaiki.
		_, startChanged := data["start_date"]
		_, endChanged := data["end_date"]
		if startChanged || endChanged {
			if err := assertNoOverlap(tx, employee.ID, start, end, period.ID, "start_date"); err != nil {
				return err
			}
		}

		changes := map[string]any{}
		for _, field := range repairPeriodFields {
			if value, ok := data[field]; ok {
				changes[field] = value
			}
		}
		if len(changes) == 0 {
			return reject("period", "Tidak ada perubahan yang dicatat.")
		}

		if raw, ok := changes["periode_aktif"]; ok {
			if boolValue(raw) {
				var others int64
				tx.Raw(`SELECT COUNT(*) FROM employee_work_histories
					WHERE employee_id = ? AND deleted_at IS NULL AND periode_aktif = 1 AND id <> ?`,
					employee.ID, period.ID).Scan(&others)
				if others > 0 {
					return reject("periode_aktif", "Masih ada periode aktif. Nonaktifkan periode itu dulu.")
				}
				changes["periode_aktif"] = 1
			} else {
				changes["periode_aktif"] = 0
			}
		}

		sets := make([]string, 0, len(changes)+2)
		args := make([]any, 0, len(changes)+3)
		for field, value := range changes {
			sets = append(sets, field+" = ?")
			args = append(args, value)
		}
		sets = append(sets, "updated_by = ?", "updated_at = NOW()")
		args = append(args, actor, period.ID)
		if err := tx.Exec("UPDATE employee_work_histories SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
			return err
		}
		if err := writeRepairAudit(tx, period, changes, actor); err != nil {
			return err
		}

		return tx.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh WHERE wh.id = ?`, workColumns), period.ID).Scan(&result).Error
	})
	return result, err
}

func writeRepairAudit(tx *gorm.DB, period workRow, changes map[string]any, actor int64) error {
	oldValues := map[string]any{}
	newValues := map[string]any{}
	for _, field := range repairPeriodFields {
		oldValues[field] = valueOf(period, field)
		if value, ok := changes[field]; ok {
			newValues[field] = value
		}
	}
	oldJSON, _ := json.Marshal(oldValues)
	newJSON, _ := json.Marshal(newValues)
	return tx.Exec("INSERT INTO audit_logs "+
		"(uuid, `context`, user_id, action, module, model_type, model_id, old_values, new_values, created_at, updated_at) "+
		"VALUES (?, 'main', ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())",
		uuid4(), actor, "employee.work_history.repair", "employees",
		"employee_work_histories", period.ID, string(oldJSON), string(newJSON)).Error
}
