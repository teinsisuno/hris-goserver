package supervisor

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

type groupMasterOption struct {
	ID    int64  `gorm:"column:id" json:"id"`
	Code  string `gorm:"column:code" json:"code"`
	Name  string `gorm:"column:name" json:"name"`
	Label string `gorm:"column:label" json:"label"`
}

func parseGroupComponentCodes(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var rows []struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return []string{}
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.Code != "" {
			out = append(out, r.Code)
		}
	}
	return out
}

func validateGroupCodes(codes []string, allowed map[string]bool) error {
	if len(codes) == 0 {
		return errors.New("minimal satu group dipilih")
	}
	for _, c := range codes {
		if !allowed[c] {
			return fmt.Errorf("group %q tidak dikenal", c)
		}
	}
	return nil
}

func (h *handler) groupOptionsFor(workBaseID int64) ([]groupMasterOption, error) {
	var rows []groupMasterOption
	err := h.deps.DB.Raw(`SELECT id, code, name, COALESCE(group_label,'') AS label
		FROM employee_group_masters
		WHERE deleted_at IS NULL AND is_active = 1
		  AND (work_base_id = ? OR work_base_id IS NULL)
		ORDER BY name`, workBaseID).Scan(&rows).Error
	return rows, err
}

func groupCodesFromBody(body map[string]any) []string {
	if raw, ok := body["group_codes"]; ok {
		out := []string{}
		switch list := raw.(type) {
		case []any:
			for _, item := range list {
				if s := strings.TrimSpace(fmt.Sprint(item)); s != "" && s != "<nil>" {
					out = append(out, s)
				}
			}
		case string:
			for _, s := range strings.Split(list, ",") {
				if t := strings.TrimSpace(s); t != "" {
					out = append(out, t)
				}
			}
		}
		return out
	}
	if raw, ok := body["group_code"]; ok {
		out := []string{}
		for _, s := range strings.Split(fmt.Sprint(raw), ",") {
			if t := strings.TrimSpace(s); t != "" && t != "<nil>" {
				out = append(out, t)
			}
		}
		return out
	}
	return nil
}

func (h *handler) resolveGroupCodes(workBaseID int64, codes []string) (string, string, string, error) {
	options, err := h.groupOptionsFor(workBaseID)
	if err != nil {
		return "", "", "", err
	}
	allowed := map[string]bool{}
	byCode := map[string]groupMasterOption{}
	for _, o := range options {
		allowed[o.Code] = true
		byCode[o.Code] = o
	}
	if err := validateGroupCodes(codes, allowed); err != nil {
		return "", "", "", err
	}
	snapshot := make([]map[string]any, 0, len(codes))
	names := []string{}
	for _, c := range codes {
		o := byCode[c]
		snapshot = append(snapshot, map[string]any{
			"master_id": o.ID, "code": o.Code, "name": o.Name, "label": o.Label,
		})
		names = append(names, o.Name)
	}
	raw, _ := json.Marshal(snapshot)
	return strings.Join(codes, ","), strings.Join(names, ", "), string(raw), nil
}

func (h *handler) listEmployeeGroups(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	f := parseEmployeeFilter(r)
	q := h.deps.DB.Table("spv_employee").
		Select("id, employee_id, employee_code, nip, name, group_code, group_name, group_component, pay_period_id").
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
	type row struct {
		ID             int64   `json:"id"`
		EmployeeID     int64   `json:"employee_id"`
		EmployeeCode   *string `json:"employee_code"`
		NIP            *string `json:"nip"`
		Name           string  `json:"name"`
		GroupCode      *string `json:"group_code"`
		GroupName      *string `json:"group_name"`
		GroupComponent *string `json:"group_component"`
		PayPeriodID    int64   `json:"pay_period_id"`
	}
	rows := []row{}
	q.Order("name").Limit(f.PerPage).Offset((f.Page - 1) * f.PerPage).Scan(&rows)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": rows,
		"meta": map[string]any{"current_page": f.Page, "per_page": f.PerPage, "total": total},
	})
}

func (h *handler) updateEmployeeGroup(w http.ResponseWriter, r *http.Request, employeeRowID int64, workBaseID, payPeriodID int64, codes []string, source string) error {
	groupCode, groupName, raw, err := h.resolveGroupCodes(workBaseID, codes)
	if err != nil {
		return err
	}
	var target struct {
		ID           int64
		EmployeeID   int64
		PayPeriodID  int64
		OldGroupCode *string `gorm:"column:group_code"`
	}
	q := h.deps.DB.Table("spv_employee").Select("id, employee_id, pay_period_id, group_code").
		Where("work_base_id = ? AND deleted_at IS NULL", workBaseID)
	if employeeRowID > 0 {
		q = q.Where("id = ?", employeeRowID)
	} else {
		q = q.Where("pay_period_id = ?", payPeriodID)
	}
	if err := q.Take(&target).Error; err != nil {
		return errors.New("karyawan tidak ditemukan di snapshot")
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	if err := h.deps.DB.Exec(`UPDATE spv_employee SET group_code = ?, group_name = ?, group_component = ?,
		is_hr_modified = 1, hr_modified_by = ?, hr_modified_at = NOW(), updated_at = NOW() WHERE id = ?`,
		groupCode, groupName, raw, actorID, target.ID).Error; err != nil {
		return err
	}
	pp := target.PayPeriodID
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: workBaseID, PayPeriodID: &pp, Actor: actor,
		Action: "UPDATE", Table: "spv_employee", RecordID: target.ID, Source: source,
		OldValues: map[string]any{"group_code": target.OldGroupCode},
		NewValues: map[string]any{"group_code": groupCode, "group_name": groupName},
	})
	return nil
}

func bodyInt64(body map[string]any, key string) int64 {
	n, _ := asInt64Value(body[key])
	return n
}

func (h *handler) saveEmployeeGroup(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	wb, ok := h.resolveWorkBase(w, fmt.Sprint(bodyInt64(body, "work_base_id")))
	if !ok {
		return
	}
	codes := groupCodesFromBody(body)
	emplRowID := bodyInt64(body, "id")
	if emplRowID <= 0 {
		emplRowID = bodyInt64(body, "spv_employee_id")
	}
	if err := h.updateEmployeeGroup(w, r, emplRowID, wb.ID, bodyInt64(body, "pay_period_id"), codes, "manual"); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Group karyawan disimpan."})
}

func (h *handler) bulkUpdateEmployeeGroups(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	wb, ok := h.resolveWorkBase(w, fmt.Sprint(bodyInt64(body, "work_base_id")))
	if !ok {
		return
	}
	codes := groupCodesFromBody(body)
	idsRaw, _ := body["employee_ids"].([]any)
	updated, skipped := 0, 0
	for _, raw := range idsRaw {
		id, _ := asInt64Value(raw)
		if id <= 0 {
			skipped++
			continue
		}
		if err := h.updateEmployeeGroup(w, r, id, wb.ID, 0, codes, "manual"); err != nil {
			skipped++
			continue
		}
		updated++
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"updated": updated, "skipped": skipped}})
}

func (h *handler) deleteEmployeeGroup(w http.ResponseWriter, r *http.Request) {
	var target struct {
		ID           int64
		WorkBaseID   int64
		PayPeriodID  int64
		OldGroupCode *string `gorm:"column:group_code"`
	}
	err := h.deps.DB.Table("spv_employee").Select("id, work_base_id, pay_period_id, group_code").
		Where("id = ? AND deleted_at IS NULL", chi.URLParam(r, "employee_id")).Take(&target).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	if !scopeAllows(r, nil, target.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	actor := actorFrom(r)
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	if err := h.deps.DB.Exec(`UPDATE spv_employee SET group_code = NULL, group_name = NULL, group_component = NULL,
		is_hr_modified = 1, hr_modified_by = ?, hr_modified_at = NOW(), updated_at = NOW() WHERE id = ?`,
		actorID, target.ID).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus group: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: target.WorkBaseID, PayPeriodID: &target.PayPeriodID, Actor: actor,
		Action: "UPDATE", Table: "spv_employee", RecordID: target.ID, Source: "manual",
		OldValues: map[string]any{"group_code": target.OldGroupCode},
		NewValues: map[string]any{"group_code": nil},
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Group dihapus."})
}

func (h *handler) employeeGroupOptions(w http.ResponseWriter, r *http.Request) {
	wbID, _ := parseID(r.URL.Query().Get("work_base_id"))
	options, err := h.groupOptionsFor(wbID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat opsi group.")
		return
	}
	if options == nil {
		options = []groupMasterOption{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": options})
}

func (h *handler) employeeGroupTemplate(w http.ResponseWriter, _ *http.Request) {
	f := excelize.NewFile()
	_ = f.SetSheetRow("Sheet1", "A1", &[]any{"NIP", "GROUP_CODE"})
	_ = f.SetSheetRow("Sheet1", "A2", &[]any{"1001", "G1"})
	writeXLSXResponse(w, f, "Template_Group_Karyawan.xlsx")
}

func parseGroupImportRows(rows [][]string) []map[string]string {
	out := []map[string]string{}
	for i, row := range rows {
		if i == 0 || len(row) < 2 {
			continue
		}
		nip := strings.TrimSpace(row[0])
		code := strings.TrimSpace(row[1])
		if nip == "" || code == "" {
			continue
		}
		out = append(out, map[string]string{"nip": nip, "group_code": code})
	}
	return out
}

func (h *handler) employeeGroupImport(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.FormValue("work_base_id"))
	if !ok {
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpx.Validation(w, map[string][]string{"file": {"File wajib diunggah."}})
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
	rows, _ := f.GetRows(sheets[0])
	data := parseGroupImportRows(rows)
	if strings.HasSuffix(r.URL.Path, "/preview-import") {
		httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
		return
	}
	updated, skipped := 0, 0
	wbPeriod, _ := parseID(r.FormValue("pay_period_id"))
	for _, row := range data {
		var target struct {
			ID             int64
			PayPeriodID    int64
			GroupComponent *string
		}
		q := `SELECT id, pay_period_id, group_component FROM spv_employee
			WHERE work_base_id = ? AND deleted_at IS NULL
			  AND (nip = ? OR employee_code = ?)`
		if wbPeriod > 0 {
			q += ` AND pay_period_id = ?`
			err = h.deps.DB.Raw(q+" ORDER BY id DESC LIMIT 1", wb.ID, row["nip"], row["nip"], wbPeriod).Scan(&target).Error
		} else {
			err = h.deps.DB.Raw(q+" ORDER BY id DESC LIMIT 1", wb.ID, row["nip"], row["nip"]).Scan(&target).Error
		}
		if err != nil || target.ID == 0 {
			skipped++
			continue
		}
		codes := parseGroupComponentCodes(derefStr(target.GroupComponent))
		codes = append(codes, row["group_code"])
		sort.Strings(codes)
		codes = uniqueStrings(codes)
		if err := h.updateEmployeeGroup(w, r, target.ID, wb.ID, target.PayPeriodID, codes, "excel"); err != nil {
			skipped++
			continue
		}
		updated++
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"updated": updated, "skipped": skipped}})
}

func uniqueStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for i, s := range in {
		if i == 0 || in[i-1] != s {
			out = append(out, s)
		}
	}
	return out
}
