package supervisor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type employeeRow struct {
	ID                int64   `gorm:"column:id" json:"id"`
	UUID              string  `gorm:"column:uuid" json:"uuid"`
	WorkBaseID        int64   `gorm:"column:work_base_id" json:"work_base_id"`
	PayPeriodID       int64   `gorm:"column:pay_period_id" json:"pay_period_id"`
	EmployeeID        int64   `gorm:"column:employee_id" json:"employee_id"`
	EmployeeCode      *string `gorm:"column:employee_code" json:"employee_code"`
	NIP               *string `gorm:"column:nip" json:"nip"`
	Name              string  `gorm:"column:name" json:"name"`
	Gender            *string `gorm:"column:gender" json:"gender"`
	DepartmentID      *int64  `gorm:"column:department_id" json:"department_id"`
	DepartmentName    *string `gorm:"column:department_name" json:"department_name"`
	PositionID        *int64  `gorm:"column:position_id" json:"position_id"`
	PositionName      *string `gorm:"column:position_name" json:"position_name"`
	JoinDate          *string `gorm:"column:join_date" json:"join_date"`
	EmploymentStatus  *string `gorm:"column:employment_status" json:"employment_status"`
	ContractStatus    *string `gorm:"column:contract_status" json:"contract_status"`
	BankName          *string `gorm:"column:bank_name" json:"bank_name"`
	BankAccountNumber *string `gorm:"column:bank_account_number" json:"bank_account_number"`
	BankAccountName   *string `gorm:"column:bank_account_name" json:"bank_account_name"`
	NPWP              *string `gorm:"column:npwp" json:"npwp"`
	PTKP              *string `gorm:"column:ptkp" json:"ptkp"`
	GroupCode         *string `gorm:"column:group_code" json:"group_code"`
	GroupName         *string `gorm:"column:group_name" json:"group_name"`
	GroupComponent    *string `gorm:"column:group_component" json:"group_component"`
	GajiPokok         float64 `gorm:"column:gaji_pokok" json:"gaji_pokok"`
	Premi             float64 `gorm:"column:premi" json:"premi"`
	TjMasaKerja       float64 `gorm:"column:tj_masa_kerja" json:"tj_masa_kerja"`
	Tunjangan         float64 `gorm:"column:tunjangan" json:"tunjangan"`
	IsHRModified      bool    `gorm:"column:is_hr_modified" json:"is_hr_modified"`
	HRModifiedBy      *int64  `gorm:"column:hr_modified_by" json:"hr_modified_by"`
	HRModifiedAt      *string `gorm:"column:hr_modified_at" json:"hr_modified_at"`
	CreatedAt         *string `gorm:"column:created_at" json:"created_at"`
	UpdatedAt         *string `gorm:"column:updated_at" json:"updated_at"`
}

var employeeUpdatableFields = map[string]bool{
	"name": true, "employee_code": true, "nip": true, "gender": true,
	"department_id": true, "department_name": true, "position_id": true, "position_name": true,
	"join_date": true, "employment_status": true, "contract_status": true,
	"bank_name": true, "bank_account_number": true, "bank_account_name": true,
	"npwp": true, "ptkp": true, "group_code": true, "group_name": true, "group_component": true,
	"gaji_pokok": true, "premi": true, "tj_masa_kerja": true, "tunjangan": true,
}

type employeeFilter struct {
	WorkBaseID  int64
	PayPeriodID int64
	Search      string
	Page        int
	PerPage     int
}

func parseEmployeeFilter(r *http.Request) employeeFilter {
	wb, _ := parseID(r.URL.Query().Get("work_base_id"))
	pp, _ := parseID(r.URL.Query().Get("pay_period_id"))
	page := httpx.QueryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	perPage := httpx.QueryInt(r, "per_page", 25)
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 200 {
		perPage = 200
	}
	return employeeFilter{
		WorkBaseID: wb, PayPeriodID: pp,
		Search: strings.TrimSpace(r.URL.Query().Get("search")),
		Page:   page, PerPage: perPage,
	}
}

func applyEmployeeUpdate(body map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range body {
		if employeeUpdatableFields[k] {
			out[k] = v
		}
	}
	return out
}

func employeeMap(e employeeRow) map[string]any {
	return map[string]any{
		"name": e.Name, "employee_code": e.EmployeeCode, "nip": e.NIP,
		"gender": e.Gender, "department_id": e.DepartmentID, "department_name": e.DepartmentName,
		"position_id": e.PositionID, "position_name": e.PositionName, "join_date": e.JoinDate,
		"employment_status": e.EmploymentStatus, "contract_status": e.ContractStatus,
		"bank_name": e.BankName, "bank_account_number": e.BankAccountNumber,
		"bank_account_name": e.BankAccountName, "npwp": e.NPWP, "ptkp": e.PTKP,
		"group_code": e.GroupCode, "group_name": e.GroupName, "group_component": e.GroupComponent,
		"gaji_pokok": e.GajiPokok, "premi": e.Premi, "tj_masa_kerja": e.TjMasaKerja, "tunjangan": e.Tunjangan,
	}
}

func (h *handler) listEmployees(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	f := parseEmployeeFilter(r)
	q := h.deps.DB.Table("spv_employee").
		Where("work_base_id = ? AND deleted_at IS NULL", wb.ID)
	if f.PayPeriodID > 0 {
		q = q.Where("pay_period_id = ?", f.PayPeriodID)
	}
	if f.Search != "" {
		like := "%" + f.Search + "%"
		q = q.Where("(name LIKE ? OR employee_code LIKE ? OR nip LIKE ?)", like, like, like)
	}
	var total int64
	q.Count(&total)
	var rows []employeeRow
	if err := q.Order("name").Limit(f.PerPage).Offset((f.Page - 1) * f.PerPage).Scan(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat karyawan: "+err.Error())
		return
	}
	if rows == nil {
		rows = []employeeRow{}
	}
	lastPage := int((total + int64(f.PerPage) - 1) / int64(f.PerPage))
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": rows,
		"meta": map[string]any{
			"current_page": f.Page, "last_page": lastPage,
			"per_page": f.PerPage, "total": total,
		},
		"stats": map[string]any{"total": total},
	})
}

func (h *handler) employeeStats(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	var total int64
	h.deps.DB.Table("spv_employee").Where("work_base_id = ? AND deleted_at IS NULL", wb.ID).Count(&total)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"total": total}})
}

func employeeScopeMatches(r *http.Request, rowWorkBaseID int64) bool {
	return scopeAllows(r, nil, rowWorkBaseID)
}

func (h *handler) loadEmployeeByID(id string) (*employeeRow, bool) {
	row := employeeRow{}
	if err := h.deps.DB.Table("spv_employee").Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error; err != nil {
		return nil, false
	}
	return &row, true
}

func (h *handler) showEmployee(w http.ResponseWriter, r *http.Request) {
	row, ok := h.loadEmployeeByID(chi.URLParam(r, "id"))
	if !ok || !employeeScopeMatches(r, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row})
}

func (h *handler) createEmployee(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	workBaseRaw := fmt.Sprint(valueOrZero(body["work_base_id"]))
	wb, ok := h.resolveWorkBase(w, workBaseRaw)
	if !ok {
		return
	}
	payPeriodRaw := fmt.Sprint(valueOrZero(body["pay_period_id"]))
	period, ok := h.resolvePeriod(w, payPeriodRaw)
	if !ok {
		return
	}
	employeeID, _ := asInt64Value(body["employee_id"])
	if employeeID <= 0 {
		httpx.Validation(w, map[string][]string{"employee_id": {"Karyawan wajib dipilih."}})
		return
	}
	name := strings.TrimSpace(fmt.Sprint(valueOrZero(body["name"])))
	if name == "" || name == "<nil>" {
		httpx.Validation(w, map[string][]string{"name": {"Nama wajib diisi."}})
		return
	}
	fields := applyEmployeeUpdate(body)
	u := newUUID()
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	err := h.deps.DB.Exec(`INSERT INTO spv_employee
		(uuid, work_base_id, pay_period_id, employee_id, employee_code, nip, name, gender,
		 department_id, department_name, position_id, position_name, join_date, employment_status,
		 contract_status, bank_name, bank_account_number, bank_account_name, npwp, ptkp,
		 group_code, group_name, group_component, gaji_pokok, premi, tj_masa_kerja, tunjangan,
		 is_hr_modified, hr_modified_by, hr_modified_at, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
		 1, ?, NOW(), ?, ?, NOW(), NOW())`,
		u, wb.ID, period.ID, employeeID, strVal(fields["employee_code"]), strVal(fields["nip"]), name,
		strVal(fields["gender"]), intVal(fields["department_id"]), strVal(fields["department_name"]),
		intVal(fields["position_id"]), strVal(fields["position_name"]), strVal(fields["join_date"]),
		strVal(fields["employment_status"]), strVal(fields["contract_status"]), strVal(fields["bank_name"]),
		strVal(fields["bank_account_number"]), strVal(fields["bank_account_name"]), strVal(fields["npwp"]),
		strVal(fields["ptkp"]), strVal(fields["group_code"]), strVal(fields["group_name"]),
		strVal(fields["group_component"]), floatVal(fields["gaji_pokok"]), floatVal(fields["premi"]),
		floatVal(fields["tj_masa_kerja"]), floatVal(fields["tunjangan"]), actorID, actorID).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan karyawan: "+err.Error())
		return
	}
	var id int64
	_ = h.deps.DB.Raw(`SELECT id FROM spv_employee WHERE uuid = ?`, u).Scan(&id).Error
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: wb.ID, PayPeriodID: &period.ID, Actor: actor,
		Action: "CREATE", Table: "spv_employee", RecordID: id, RecordUUID: u,
		Source: "manual", NewValues: fields,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": id, "uuid": u}})
}

func (h *handler) updateEmployee(w http.ResponseWriter, r *http.Request) {
	row, ok := h.loadEmployeeByID(chi.URLParam(r, "id"))
	if !ok || !employeeScopeMatches(r, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	if !scopeAllows(r, body, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	updates := applyEmployeeUpdate(body)
	if len(updates) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada perubahan yang dikirim.")
		return
	}
	sets := make([]string, 0, len(updates)+3)
	args := make([]any, 0, len(updates)+4)
	for k, v := range updates {
		sets = append(sets, "`"+k+"` = ?")
		args = append(args, v)
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	sets = append(sets, "is_hr_modified = 1", "hr_modified_by = ?", "hr_modified_at = NOW()", "updated_at = NOW()")
	args = append(args, actorID, row.ID)
	if err := h.deps.DB.Exec("UPDATE spv_employee SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui karyawan: "+err.Error())
		return
	}
	oldMap := employeeMap(*row)
	newMap := map[string]any{}
	for k := range oldMap {
		newMap[k] = oldMap[k]
	}
	for k, v := range updates {
		newMap[k] = v
	}
	oldDiff, newDiff := diffMap(oldMap, newMap)
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: row.WorkBaseID, PayPeriodID: &row.PayPeriodID, Actor: actor,
		Action: "UPDATE", Table: "spv_employee", RecordID: row.ID, RecordUUID: row.UUID,
		Source: "manual", OldValues: oldDiff, NewValues: newDiff,
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": row.ID}})
}

func (h *handler) deleteEmployee(w http.ResponseWriter, r *http.Request) {
	row, ok := h.loadEmployeeByID(chi.URLParam(r, "id"))
	if !ok || !employeeScopeMatches(r, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	if err := h.deps.DB.Exec(`UPDATE spv_employee SET deleted_at = NOW(), updated_at = NOW() WHERE id = ?`, row.ID).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus karyawan: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: row.WorkBaseID, PayPeriodID: &row.PayPeriodID, Actor: actorFrom(r),
		Action: "DELETE", Table: "spv_employee", RecordID: row.ID, RecordUUID: row.UUID,
		Source: "manual", OldValues: employeeMap(*row),
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": row.ID}})
}

func (h *handler) deactivateEmployee(w http.ResponseWriter, r *http.Request) {
	row, ok := h.loadEmployeeByID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	if !scopeAllows(r, body, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	status := "inactive"
	if raw := strings.TrimSpace(fmt.Sprint(valueOrZero(body["employment_status"]))); raw != "" && raw != "<nil>" {
		status = raw
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	if err := h.deps.DB.Exec(`UPDATE spv_employee SET employment_status = ?, is_hr_modified = 1,
		hr_modified_by = ?, hr_modified_at = NOW(), updated_at = NOW() WHERE id = ?`, status, actorID, row.ID).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menonaktifkan karyawan: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: row.WorkBaseID, PayPeriodID: &row.PayPeriodID, Actor: actor,
		Action: "UPDATE", Table: "spv_employee", RecordID: row.ID, RecordUUID: row.UUID,
		Source:    "manual",
		OldValues: map[string]any{"employment_status": row.EmploymentStatus},
		NewValues: map[string]any{"employment_status": status},
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"id": row.ID, "employment_status": status}})
}

func (h *handler) exportEmployees(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	var rows []employeeRow
	h.deps.DB.Table("spv_employee").Where("work_base_id = ? AND deleted_at IS NULL", wb.ID).Order("name").Scan(&rows)
	f := excelize.NewFile()
	sheet := "Karyawan"
	f.SetSheetName("Sheet1", sheet)
	_ = f.SetSheetRow(sheet, "A1", &[]any{"NIP", "Kode", "Nama", "Departemen", "Jabatan", "Status Kontrak", "Gaji Pokok", "Premi", "Tj Masa Kerja", "Tunjangan"})
	for i, e := range rows {
		row := i + 2
		cell, _ := excelize.CoordinatesToCellName(1, row)
		_ = f.SetSheetRow(sheet, cell, &[]any{
			derefStr(e.NIP), derefStr(e.EmployeeCode), e.Name, derefStr(e.DepartmentName), derefStr(e.PositionName),
			derefStr(e.ContractStatus), e.GajiPokok, e.Premi, e.TjMasaKerja, e.Tunjangan,
		})
	}
	writeXLSXResponse(w, f, "Karyawan_Supervisor.xlsx")
}

func (h *handler) employeeSalaryComponents(w http.ResponseWriter, r *http.Request) {
	row, ok := h.loadEmployeeByID(chi.URLParam(r, "id"))
	if !ok || !employeeScopeMatches(r, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": []map[string]any{
		{"code": "GAJI_POKOK", "nominal": row.GajiPokok},
		{"code": "PREMI", "nominal": row.Premi},
		{"code": "TUNJANGAN_MASA_KERJA", "nominal": row.TjMasaKerja},
		{"code": "TUNJANGAN", "nominal": row.Tunjangan},
	}})
}

func (h *handler) employeeFamilies(w http.ResponseWriter, r *http.Request) {
	row, ok := h.loadEmployeeByID(chi.URLParam(r, "id"))
	if !ok || !employeeScopeMatches(r, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	var families []map[string]any
	_ = h.deps.DB.Table("employee_families").
		Where("employee_id = ? AND deleted_at IS NULL", row.EmployeeID).Scan(&families).Error
	if families == nil {
		families = []map[string]any{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": families})
}

func writeXLSXResponse(w http.ResponseWriter, f *excelize.File, filename string) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_ = f.Write(w)
}

func derefStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func valueOrZero(v any) any {
	if v == nil {
		return ""
	}
	return v
}

func asInt64Value(v any) (int64, bool) {
	switch t := v.(type) {
	case float64:
		return int64(t), true
	case int64:
		return t, true
	case int:
		return int64(t), true
	case json.Number:
		n, err := t.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(t, 10, 64)
		return n, err == nil
	}
	return 0, false
}

func intVal(v any) any {
	n, ok := asInt64Value(v)
	if !ok || n == 0 {
		return nil
	}
	return n
}

func strVal(v any) any {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(fmt.Sprint(v))
	if s == "" || s == "<nil>" {
		return nil
	}
	return s
}

func floatVal(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	}
	return 0
}
