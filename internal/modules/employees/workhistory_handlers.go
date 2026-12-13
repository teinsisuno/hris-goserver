package employees

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

func historyResource(row workRow, k allKonstanta, departments, positions map[int64]string, bases map[int64]workBaseRow) httpx.H {
	return httpx.H{
		"id":                      row.ID,
		"work_base":               workBaseObject(row.WorkBaseID, bases),
		"department":              positionName(row.DepartmentID, departments),
		"position":                positionName(row.PositionID, positions),
		"department_id":           nullInt(row.DepartmentID),
		"position_id":             nullInt(row.PositionID),
		"employment_status":       strOrNil(row.EmploymentStatus),
		"employment_status_label": k.statusLabelFor(row.EmploymentStatus),
		"employment_status_warna": k.statusWarnaFor(row.EmploymentStatus),
		"contract_type":           strOrNil(row.ContractType),
		"contract_type_label":     k.contract.labelFor(row.ContractType),
		"contract_type_warna":     k.contract.warnaFor(row.ContractType),
		"change_reason":           strOrNil(row.ChangeReason),
		"change_reason_label":     k.change.labelFor(row.ChangeReason),
		"start_date":              strOrNil(row.StartDate),
		"end_date":                strOrNil(row.EndDate),
		"actual_end":              strOrNil(row.ActualEnd),
		"tenure_start_date":       strOrNil(row.TenureStartDate),
		"payroll_cycle":           strOrNil(row.PayrollCycle),
		"payroll_cycle_label":     k.payroll.labelFor(row.PayrollCycle),
		"salary_grade_id":         nullInt(row.SalaryGradeID),
		"is_current":              row.EndDate == "",
		"periode_aktif":           row.PeriodeAktif == 1,
		"notes":                   strOrNil(row.Notes),
	}
}

func (h *handler) workHistories(w http.ResponseWriter, r *http.Request) ([]httpx.H, bool) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return nil, false
	}
	var rows []workRow
	h.deps.DB.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh
		WHERE wh.employee_id = ? AND wh.deleted_at IS NULL
		ORDER BY wh.start_date DESC, wh.id DESC`, workColumns), employee.ID).Scan(&rows)

	k := loadAllKonstanta(h.deps.DB)
	departments := h.departmentNames()
	positions := h.positionNames()
	bases := h.workBases()

	out := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		out = append(out, historyResource(row, k, departments, positions, bases))
	}
	return out, true
}

func (h *handler) workHistoriesIndex(w http.ResponseWriter, r *http.Request) {
	data, ok := h.workHistories(w, r)
	if !ok {
		return
	}
	httpx.Data(w, data)
}

// workHistoryData collects the fields accepted by recordInitial/correctPeriod.
func workHistoryData(p *payload) map[string]any {
	data := map[string]any{}
	for _, field := range []string{
		"start_date", "end_date", "tenure_start_date", "work_base_id", "department_id",
		"position_id", "employment_status", "contract_type", "change_reason",
		"notes", "salary_grade_id", "payroll_cycle", "company_id",
	} {
		if p.has(field) {
			v := p.str(field)
			if field == "notes" {
				data[field] = v
				continue
			}
			if v == "" {
				data[field] = nil
				continue
			}
			switch field {
			case "work_base_id", "department_id", "position_id", "salary_grade_id", "company_id":
				data[field] = p.intOrZero(field)
			case "start_date", "end_date", "tenure_start_date":
				if normalised, ok := parseDate(v); ok {
					data[field] = normalised
				} else {
					data[field] = v
				}
			default:
				data[field] = v
			}
		}
	}
	return data
}

// workHistorySetActive is the manual override behind the Periode Aktif switch.
// At most one period per employee may be active: turning a second one on is
// rejected until the active period is turned off first.
func (h *handler) workHistorySetActive(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	periodID := parseInt(chi.URLParam(r, "history"))
	p, err := readPayload(r)
	if err != nil || !p.has("periode_aktif") {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	active := p.boolean("periode_aktif")
	row, err := h.setActivePeriod(employee.ID, periodID, active, h.currentUserID(r))
	if err != nil {
		h.respondWorkError(w, err)
		return
	}

	message := "Periode kerja dinonaktifkan."
	if active {
		message = "Periode kerja dijadikan aktif."
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    h.historyOne(row),
		"message": message,
	})
}

func (h *handler) workHistoryStore(w http.ResponseWriter, r *http.Request) {
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	h.doWorkHistoryStore(w, r, p)
}

func (h *handler) doWorkHistoryStore(w http.ResponseWriter, r *http.Request, p *payload) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	errs := fieldErrors{}
	data := workHistoryData(p)
	if start, _ := data["start_date"].(string); start == "" || !validDate(start) {
		errs.add("start_date", "The start date field is required.")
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

	historyID, err := h.recordInitial(employee.ID, data, h.currentUserID(r))
	if err != nil {
		h.respondWorkError(w, err)
		return
	}
	history := h.loadPeriod(historyID)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"data":    h.historyOne(history),
		"message": "Rekrutmen karyawan berhasil dicatat.",
	})
}

func (h *handler) validateRefIDs(data map[string]any) error {
	for _, pair := range [][2]string{
		{"work_base_id", "work_bases"}, {"department_id", "departments"},
		{"position_id", "positions"}, {"salary_grade_id", "salary_grades"},
		{"company_id", "companies"},
	} {
		id := intValue(data[pair[0]])
		if id > 0 && !h.exists(pair[1], id) {
			return reject(pair[0], "The selected "+strings.ReplaceAll(pair[0], "_", " ")+" is invalid.")
		}
	}
	return nil
}

func (h *handler) validateWorkFields(data map[string]any) error {
	if status := stringValue(data["employment_status"]); status != "" {
		if !h.hasKonstanta(grupEmploymentStatus, status) {
			return reject("employment_status", "The selected employment status is invalid.")
		}
	}
	if ct := stringValue(data["contract_type"]); ct != "" {
		if !h.hasKonstanta(grupContractType, ct) {
			return reject("contract_type", "The selected contract type is invalid.")
		}
	}
	if pc := stringValue(data["payroll_cycle"]); pc != "" {
		if !h.hasKonstanta(grupPayrollCycle, pc) {
			return reject("payroll_cycle", "The selected payroll cycle is invalid.")
		}
	}
	if cr := stringValue(data["change_reason"]); cr != "" {
		if !h.hasKonstanta(grupChangeReason, cr) {
			return reject("change_reason", "The selected change reason is invalid.")
		}
	}
	return nil
}

func (h *handler) hasKonstanta(grup, kode string) bool {
	if kode == "" {
		return true
	}
	return loadKonstanta(h.deps.DB, grup).has(kode)
}

func (h *handler) respondWorkError(w http.ResponseWriter, err error) {
	if ve, ok := err.(*validationError); ok {
		respondErrors(w, fieldErrors{ve.Field: {ve.Message}})
		return
	}
	httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
}

func (h *handler) loadPeriod(id int64) workRow {
	var row workRow
	h.deps.DB.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh WHERE wh.id = ?`, workColumns), id).Scan(&row)
	return row
}

func (h *handler) historyOne(row workRow) httpx.H {
	k := loadAllKonstanta(h.deps.DB)
	return historyResource(row, k, h.departmentNames(), h.positionNames(), h.workBases())
}

func (h *handler) workHistoryUpdate(w http.ResponseWriter, r *http.Request) {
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
	for _, field := range []string{"start_date", "end_date", "tenure_start_date"} {
		if v, ok := data[field].(string); ok && v != "" && !validDate(v) {
			errs.add(field, "Tanggal tidak sah.")
		}
	}
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	updated, err := h.correctPeriod(employee.ID, historyID, data, h.currentUserID(r))
	if err != nil {
		h.respondWorkError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    h.historyOne(updated),
		"message": "Periode kerja berhasil dikoreksi.",
	})
}

func (h *handler) workHistoryDestroy(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	historyID := parseInt(chi.URLParam(r, "history"))
	if err := h.deletePeriod(employee.ID, historyID, h.currentUserID(r)); err != nil {
		h.respondWorkError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Periode kerja berhasil dihapus."})
}

// ---------------------------------------------------------------------------
// POST movements
// ---------------------------------------------------------------------------

var movementReasons = []string{"promotion", "demotion", "rotation", "transfer", "appointment"}

func (h *handler) movementStore(w http.ResponseWriter, r *http.Request) {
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
	data := map[string]any{}
	reason := p.str("change_reason")
	if !inList(reason, movementReasons) || !h.hasKonstanta(grupChangeReason, reason) {
		errs.add("change_reason", "The selected change reason is invalid.")
	} else {
		data["change_reason"] = reason
	}
	effective, okDate := parseDate(p.str("effective_date"))
	if !okDate {
		errs.add("effective_date", "The effective date field is required.")
	} else {
		data["effective_date"] = effective
	}
	for _, field := range []string{"work_base_id", "department_id", "position_id", "salary_grade_id"} {
		if p.has(field) {
			if id := p.intOrZero(field); id > 0 {
				data[field] = id
			} else {
				data[field] = nil
			}
		}
	}
	for _, field := range []string{"employment_status", "contract_type", "payroll_cycle", "notes"} {
		if p.has(field) {
			if p.str(field) == "" {
				data[field] = nil
			} else {
				data[field] = p.str(field)
			}
		}
	}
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
	for _, field := range []string{"employment_status", "contract_type", "payroll_cycle"} {
		if v := stringValue(data[field]); v != "" {
			grup := map[string]string{"employment_status": grupEmploymentStatus, "contract_type": grupContractType, "payroll_cycle": grupPayrollCycle}[field]
			if !h.hasKonstanta(grup, v) {
				errs.add(field, "The selected "+strings.ReplaceAll(field, "_", " ")+" is invalid.")
			}
		}
	}
	if reason == "appointment" || reason == "demotion" {
		if stringValue(data["employment_status"]) == "" {
			errs.add("employment_status", "The employment status field is required when change reason is "+reason+".")
		}
		if stringValue(data["contract_type"]) == "" {
			errs.add("contract_type", "The contract type field is required when change reason is "+reason+".")
		}
		if stringValue(data["contract_type"]) == "pkwt" && intValue(data["contract_duration_months"]) <= 0 {
			errs.add("contract_duration_months", "Durasi kontrak (bulan) wajib untuk PKWT.")
		}
	}
	if err := h.validateRefIDs(data); err != nil {
		ve := err.(*validationError)
		errs.add(ve.Field, ve.Message)
	}
	if errs.any() {
		respondErrors(w, errs)
		return
	}
	// Pengangkatan/demosi juga menulis employee_contracts; user harus punya
	// scope Create kontrak. Ini kombinasi matrix yang sah, jadi diperiksa
	// eksplisit alih-alih diasumsikan dari scope movement.
	if reason == "appointment" || reason == "demotion" {
		user := userFrom(r)
		if user == nil || !user.CanScope("employee_contracts", auth.ScopeCreate) {
			httpx.Err(w, http.StatusForbidden, "Anda tidak memiliki izin membuat kontrak untuk pengangkatan/demosi.")
			return
		}
		if user.IsSuperadmin {
			// Jalur perbaikan superadmin boleh memilih tanggal efektif lain.
			data["_bypass_contract_date"] = true
		}
	}

	historyID, err := h.recordMovement(employee.ID, data, h.currentUserID(r))
	if err != nil {
		h.respondWorkError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"data":    h.historyOne(h.loadPeriod(historyID)),
		"message": "Pergerakan karyawan berhasil dicatat.",
	})
}
