package supervisor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type contractRow struct {
	ID             int64   `gorm:"column:id" json:"id"`
	UUID           string  `gorm:"column:uuid" json:"uuid"`
	WorkBaseID     int64   `gorm:"column:work_base_id" json:"work_base_id"`
	PayPeriodID    *int64  `gorm:"column:pay_period_id" json:"pay_period_id"`
	EmployeeID     int64   `gorm:"column:employee_id" json:"employee_id"`
	EmployeeCode   *string `gorm:"column:employee_code" json:"employee_code"`
	Name           *string `gorm:"column:name" json:"name"`
	ContractNumber *string `gorm:"column:contract_number" json:"contract_number"`
	ContractType   *string `gorm:"column:contract_type" json:"contract_type"`
	ContractStatus *string `gorm:"column:contract_status" json:"contract_status"`
	StartDate      *string `gorm:"column:start_date" json:"start_date"`
	EndDate        *string `gorm:"column:end_date" json:"end_date"`
	IsLatest       bool    `gorm:"column:is_latest" json:"is_latest"`
	Notes          *string `gorm:"column:notes" json:"notes"`
	IsHRModified   bool    `gorm:"column:is_hr_modified" json:"is_hr_modified"`
}

type contractImportRow struct {
	NIP            string
	ContractNumber string
	ContractType   string
	ContractStatus string
	StartDate      string
	EndDate        string
}

func normalizeContractStatus(v string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	if s == "paid" || s == "unpaid" {
		return s
	}
	return s
}

func parseContractImportRows(rows [][]string) []contractImportRow {
	out := []contractImportRow{}
	for i, row := range rows {
		if i == 0 {
			continue
		}
		get := func(idx int) string {
			if idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
			return ""
		}
		nip := get(0)
		if nip == "" {
			continue
		}
		out = append(out, contractImportRow{
			NIP: nip, ContractNumber: get(1), ContractType: get(2),
			ContractStatus: get(3), StartDate: get(4), EndDate: get(5),
		})
	}
	return out
}

func (h *handler) employeeForContract(w http.ResponseWriter, r *http.Request) (*employeeRow, bool) {
	row, ok := h.loadEmployeeByID(chi.URLParam(r, "id"))
	if !ok || !employeeScopeMatches(r, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return nil, false
	}
	return row, true
}

func (h *handler) listContracts(w http.ResponseWriter, r *http.Request) {
	emp, ok := h.employeeForContract(w, r)
	if !ok {
		return
	}
	rows := []contractRow{}
	if err := h.deps.DB.Table("spv_employee_contract").
		Where("work_base_id = ? AND employee_id = ? AND deleted_at IS NULL", emp.WorkBaseID, emp.EmployeeID).
		Order("start_date DESC, id DESC").Scan(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat kontrak: "+err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": rows})
}

func (h *handler) showContract(w http.ResponseWriter, r *http.Request) {
	emp, ok := h.employeeForContract(w, r)
	if !ok {
		return
	}
	var row contractRow
	err := h.deps.DB.Table("spv_employee_contract").
		Where("id = ? AND work_base_id = ? AND employee_id = ? AND deleted_at IS NULL",
			chi.URLParam(r, "cid"), emp.WorkBaseID, emp.EmployeeID).Take(&row).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Kontrak tidak ditemukan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row})
}

func (h *handler) createContract(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	emp, ok := h.loadEmployeeByID(chi.URLParam(r, "id"))
	if !ok || !scopeAllows(r, body, emp.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	u := newUUID()
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	err := h.deps.DB.Exec(`INSERT INTO spv_employee_contract
		(uuid, work_base_id, pay_period_id, employee_id, employee_code, name,
		 contract_number, contract_type, contract_status, start_date, end_date, is_latest, notes,
		 is_hr_modified, hr_modified_by, hr_modified_at, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, 1, ?, NOW(), ?, ?, NOW(), NOW())`,
		u, emp.WorkBaseID, emp.PayPeriodID, emp.EmployeeID, derefStr(emp.EmployeeCode), emp.Name,
		strVal(body["contract_number"]), strVal(body["contract_type"]), strVal(body["contract_status"]),
		strVal(body["start_date"]), strVal(body["end_date"]), boolVal(body["is_latest"]),
		strVal(body["notes"]), actorID, actorID, actorID).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan kontrak: "+err.Error())
		return
	}
	var id int64
	_ = h.deps.DB.Raw(`SELECT id FROM spv_employee_contract WHERE uuid = ?`, u).Scan(&id).Error
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: emp.WorkBaseID, PayPeriodID: &emp.PayPeriodID, Actor: actor,
		Action: "CREATE", Table: "spv_employee_contract", RecordID: id, RecordUUID: u,
		Source: "manual", NewValues: body,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": id, "uuid": u}})
}

func (h *handler) updateContract(w http.ResponseWriter, r *http.Request) {
	emp, ok := h.employeeForContract(w, r)
	if !ok {
		return
	}
	var oldRow contractRow
	if err := h.deps.DB.Table("spv_employee_contract").
		Where("id = ? AND work_base_id = ? AND employee_id = ? AND deleted_at IS NULL",
			chi.URLParam(r, "cid"), emp.WorkBaseID, emp.EmployeeID).Take(&oldRow).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Kontrak tidak ditemukan.")
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	if !scopeAllows(r, body, emp.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Kontrak tidak ditemukan.")
		return
	}
	allowed := map[string]bool{
		"contract_number": true, "contract_type": true, "contract_status": true,
		"start_date": true, "end_date": true, "is_latest": true, "notes": true,
	}
	sets := []string{}
	args := []any{}
	for k, v := range body {
		if !allowed[k] {
			continue
		}
		sets = append(sets, "`"+k+"` = ?")
		args = append(args, v)
	}
	if len(sets) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada perubahan yang dikirim.")
		return
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	sets = append(sets, "is_hr_modified = 1", "hr_modified_by = ?", "hr_modified_at = NOW()", "updated_at = NOW()")
	args = append(args, actorID, oldRow.ID)
	if err := h.deps.DB.Exec("UPDATE spv_employee_contract SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui kontrak: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: emp.WorkBaseID, PayPeriodID: &emp.PayPeriodID, Actor: actor,
		Action: "UPDATE", Table: "spv_employee_contract", RecordID: oldRow.ID, RecordUUID: oldRow.UUID,
		Source: "manual", NewValues: body,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": oldRow.ID}})
}

func (h *handler) deleteContract(w http.ResponseWriter, r *http.Request) {
	emp, ok := h.employeeForContract(w, r)
	if !ok {
		return
	}
	oldRow := contractRow{}
	err := h.deps.DB.Table("spv_employee_contract").
		Where("id = ? AND work_base_id = ? AND employee_id = ? AND deleted_at IS NULL",
			chi.URLParam(r, "cid"), emp.WorkBaseID, emp.EmployeeID).Take(&oldRow).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Kontrak tidak ditemukan.")
		return
	}
	if err := h.deps.DB.Exec(`UPDATE spv_employee_contract SET deleted_at = NOW(), updated_at = NOW() WHERE id = ?`, oldRow.ID).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus kontrak: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: emp.WorkBaseID, PayPeriodID: &emp.PayPeriodID, Actor: actorFrom(r),
		Action: "DELETE", Table: "spv_employee_contract", RecordID: oldRow.ID, RecordUUID: oldRow.UUID,
		Source: "manual",
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": oldRow.ID}})
}

func (h *handler) markContract(w http.ResponseWriter, r *http.Request) {
	emp, ok := h.employeeForContract(w, r)
	if !ok {
		return
	}
	status := "paid"
	if strings.HasSuffix(r.URL.Path, "/mark-unpaid") {
		status = "unpaid"
	}
	status = normalizeContractStatus(status)
	oldRow := contractRow{}
	err := h.deps.DB.Table("spv_employee_contract").
		Where("id = ? AND work_base_id = ? AND employee_id = ? AND deleted_at IS NULL",
			chi.URLParam(r, "cid"), emp.WorkBaseID, emp.EmployeeID).Take(&oldRow).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Kontrak tidak ditemukan.")
		return
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	if err := h.deps.DB.Exec(`UPDATE spv_employee_contract SET contract_status = ?, is_hr_modified = 1,
		hr_modified_by = ?, hr_modified_at = NOW(), updated_at = NOW() WHERE id = ?`, status, actorID, oldRow.ID).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui status kontrak: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: emp.WorkBaseID, PayPeriodID: &emp.PayPeriodID, Actor: actor,
		Action: "UPDATE", Table: "spv_employee_contract", RecordID: oldRow.ID, RecordUUID: oldRow.UUID,
		Source: "manual", OldValues: map[string]any{"contract_status": oldRow.ContractStatus},
		NewValues: map[string]any{"contract_status": status},
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": oldRow.ID, "contract_status": status}})
}

func (h *handler) contractStats(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	type row struct {
		Status string `gorm:"column:contract_status"`
		Total  int64  `gorm:"column:total"`
	}
	var rows []row
	_ = h.deps.DB.Table("spv_employee_contract").
		Select("COALESCE(contract_status,'') AS contract_status, COUNT(*) AS total").
		Where("work_base_id = ? AND deleted_at IS NULL", wb.ID).
		Group("contract_status").Scan(&rows).Error
	out := map[string]int64{}
	for _, r := range rows {
		out[r.Status] = r.Total
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) importContracts(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.FormValue("work_base_id"))
	if !ok {
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpx.Validation(w, map[string][]string{"file": {"File kontrak wajib diunggah."}})
		return
	}
	defer file.Close()
	f, err := excelize.OpenReader(file)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "File Excel tidak valid.")
		return
	}
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "File Excel kosong.")
		return
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Gagal membaca Excel.")
		return
	}
	imported := 0
	skipped := 0
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	batch := newUUID()
	for _, row := range parseContractImportRows(rows) {
		var emp struct {
			ID           int64   `gorm:"column:id"`
			EmployeeCode *string `gorm:"column:employee_code"`
			Name         string  `gorm:"column:name"`
		}
		err := h.deps.DB.Raw(`SELECT id, employee_code, name FROM employees
			WHERE deleted_at IS NULL AND (nip = ? OR employee_code = ?) LIMIT 1`, row.NIP, row.NIP).Scan(&emp).Error
		if err != nil || emp.ID == 0 {
			skipped++
			continue
		}
		var existing struct {
			ID int64 `gorm:"column:id"`
		}
		_ = h.deps.DB.Raw(`SELECT id FROM spv_employee_contract
			WHERE work_base_id = ? AND employee_id = ? AND contract_number = ? AND deleted_at IS NULL`,
			wb.ID, emp.ID, row.ContractNumber).Scan(&existing).Error
		if existing.ID > 0 {
			_ = h.deps.DB.Exec(`UPDATE spv_employee_contract SET contract_type = ?, contract_status = ?,
				start_date = NULLIF(?, ''), end_date = NULLIF(?, ''), is_hr_modified = 1,
				hr_modified_by = ?, hr_modified_at = NOW(), updated_at = NOW() WHERE id = ?`,
				row.ContractType, row.ContractStatus, row.StartDate, row.EndDate, actorID, existing.ID).Error
		} else {
			u := newUUID()
			err := h.deps.DB.Exec(`INSERT INTO spv_employee_contract
				(uuid, work_base_id, employee_id, employee_code, name, contract_number, contract_type,
				 contract_status, start_date, end_date, is_hr_modified, hr_modified_by, hr_modified_at,
				 created_by, updated_by, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), 1, ?, NOW(), ?, ?, NOW(), NOW())`,
				u, wb.ID, emp.ID, derefStr(emp.EmployeeCode), emp.Name, row.ContractNumber, row.ContractType,
				row.ContractStatus, row.StartDate, row.EndDate, actorID, actorID, actorID).Error
			if err != nil {
				skipped++
				continue
			}
		}
		imported++
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: wb.ID, Actor: actor, Action: "IMPORT", Table: "spv_employee_contract",
		BatchID: batch, Source: "excel", NewValues: map[string]any{"imported": imported, "skipped": skipped},
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"imported": imported, "skipped": skipped}})
}

func boolVal(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "1" || s == "true" || s == "yes"
	}
	return false
}

var _ = fmt.Sprintf
