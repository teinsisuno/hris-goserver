package employees

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/httpx"
)

type terminationRow struct {
	ID               int64          `gorm:"column:id"`
	EmployeeID       int64          `gorm:"column:employee_id"`
	WorkHistoryID    sql.NullInt64  `gorm:"column:work_history_id"`
	TerminationType  string         `gorm:"column:termination_type"`
	TerminationDate  string         `gorm:"column:termination_date"`
	EffectiveDate    string         `gorm:"column:effective_date"`
	Reason           sql.NullString `gorm:"column:reason"`
	Settlement       sql.NullString `gorm:"column:settlement_amount"`
	SettlementNotes  sql.NullString `gorm:"column:settlement_notes"`
	EligibleRehire   bool           `gorm:"column:is_eligible_for_rehire"`
	ClearanceAsset   bool           `gorm:"column:clearance_asset"`
	ClearanceFinance bool           `gorm:"column:clearance_finance"`
	ClearanceIT      bool           `gorm:"column:clearance_it"`
	ClearanceNotes   sql.NullString `gorm:"column:clearance_notes"`
	ApprovalStatus   string         `gorm:"column:approval_status"`
	ApprovalNotes    sql.NullString `gorm:"column:approval_notes"`
	ApprovedAt       sql.NullTime   `gorm:"column:approved_at"`
	CreatedAt        sql.NullTime   `gorm:"column:created_at"`
}

const terminationColumns = `id, employee_id, work_history_id, termination_type,
	DATE_FORMAT(termination_date,'%Y-%m-%d') AS termination_date,
	DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective_date,
	reason, settlement_amount, settlement_notes, is_eligible_for_rehire,
	clearance_asset, clearance_finance, clearance_it, clearance_notes,
	approval_status, approval_notes, approved_at, created_at`

func (h *handler) terminationResource(row terminationRow, k allKonstanta) httpx.H {
	var settlement any
	if row.Settlement.Valid {
		settlement = row.Settlement.String
	}
	var approvedAt, createdAt any
	if row.ApprovedAt.Valid {
		approvedAt = row.ApprovedAt.Time.Format(time.RFC3339)
	}
	if row.CreatedAt.Valid {
		createdAt = row.CreatedAt.Time.Format(time.RFC3339)
	}
	return httpx.H{
		"id":                     row.ID,
		"employee_id":            row.EmployeeID,
		"work_history_id":        nullInt(row.WorkHistoryID),
		"termination_type":       row.TerminationType,
		"termination_type_label": k.termination.labelFor(row.TerminationType),
		"termination_type_warna": k.termination.warnaFor(row.TerminationType),
		"termination_date":       strOrNil(row.TerminationDate),
		"effective_date":         strOrNil(row.EffectiveDate),
		"reason":                 nullString(row.Reason),
		"settlement_amount":      settlement,
		"settlement_notes":       nullString(row.SettlementNotes),
		"is_eligible_for_rehire": row.EligibleRehire,
		"clearance_asset":        row.ClearanceAsset,
		"clearance_finance":      row.ClearanceFinance,
		"clearance_it":           row.ClearanceIT,
		"clearance_notes":        nullString(row.ClearanceNotes),
		"approval_status":        row.ApprovalStatus,
		"approval_notes":         nullString(row.ApprovalNotes),
		"approved_at":            approvedAt,
		"created_at":             createdAt,
	}
}

func (h *handler) terminationIndex(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}

	where := []string{"employee_id = ?", "deleted_at IS NULL"}
	args := []any{employee.ID}
	if v := strings.TrimSpace(r.URL.Query().Get("termination_type")); v != "" {
		where = append(where, "termination_type = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(r.URL.Query().Get("approval_status")); v != "" {
		where = append(where, "approval_status = ?")
		args = append(args, v)
	}

	var rows []terminationRow
	h.deps.DB.Raw("SELECT "+terminationColumns+" FROM employee_terminations WHERE "+
		strings.Join(where, " AND ")+" ORDER BY effective_date DESC, id DESC", args...).Scan(&rows)

	k := loadAllKonstanta(h.deps.DB)
	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		data = append(data, h.terminationResource(row, k))
	}

	// meta.stats covers the whole employee (not the current filter), matching
	// the five cards on the Resign & PHK page.
	stats := map[string]int{"total": 0, "pending": 0, "approved": 0, "resign": 0, "fired": 0}
	var all []terminationRow
	h.deps.DB.Raw("SELECT "+terminationColumns+` FROM employee_terminations
		WHERE employee_id = ? AND deleted_at IS NULL`, employee.ID).Scan(&all)
	for _, row := range all {
		stats["total"]++
		if row.ApprovalStatus == "pending" {
			stats["pending"]++
		}
		if row.ApprovalStatus == "approved" {
			stats["approved"]++
		}
		switch row.TerminationType {
		case "resign":
			stats["resign"]++
		case "fired":
			stats["fired"]++
		}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": data, "meta": httpx.H{"stats": stats}})
}

var terminationTypes = []string{"resign", "fired", "retirement", "contract_end", "death"}

func (h *handler) terminationStore(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}

	errs, data := h.terminationPayload(p)
	if errs.any() {
		respondErrors(w, errs)
		return
	}
	if data == nil {
		return
	}

	id, err := h.recordTermination(employee.ID, data, h.currentUserID(r), isSuperadmin(r))
	if err != nil {
		h.respondWorkError(w, err)
		return
	}
	row := h.loadTermination(id)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"data":    h.terminationResource(row, loadAllKonstanta(h.deps.DB)),
		"message": "Pengakhiran karyawan berhasil dicatat.",
	})
}

func (h *handler) terminationPayload(p *payload) (fieldErrors, map[string]any) {
	errs := fieldErrors{}
	data := map[string]any{}

	terminationType := p.str("termination_type")
	if !inList(terminationType, terminationTypes) {
		errs.add("termination_type", "The selected termination type is invalid.")
	} else if !h.hasKonstanta(grupTerminationType, terminationType) {
		errs.add("termination_type", "The selected termination type is invalid.")
	} else {
		data["termination_type"] = terminationType
	}

	terminationDate, okDate := parseDate(p.str("termination_date"))
	if !okDate {
		errs.add("termination_date", "The termination date field is required.")
	} else {
		data["termination_date"] = terminationDate
	}
	effectiveDate, okEffective := parseDate(p.str("effective_date"))
	if !okEffective {
		errs.add("effective_date", "The effective date field is required.")
	} else if okDate && effectiveDate < terminationDate {
		errs.add("effective_date", "The effective date must be a date after or equal to termination date.")
	} else {
		data["effective_date"] = effectiveDate
	}

	if amount := p.str("settlement_amount"); amount != "" {
		if n, err := strconv.ParseFloat(strings.ReplaceAll(amount, ",", ""), 64); err != nil || n < 0 {
			errs.add("settlement_amount", "The settlement amount must be a number.")
		} else {
			data["settlement_amount"] = amount
		}
	}
	data["reason"] = nilIfEmpty(p.str("reason"))
	data["settlement_notes"] = nilIfEmpty(p.str("settlement_notes"))
	data["clearance_notes"] = nilIfEmpty(p.str("clearance_notes"))
	data["is_eligible_for_rehire"] = p.boolean("is_eligible_for_rehire")
	data["clearance_asset"] = p.boolean("clearance_asset")
	data["clearance_finance"] = p.boolean("clearance_finance")
	data["clearance_it"] = p.boolean("clearance_it")
	return errs, data
}

func (h *handler) loadTermination(id int64) terminationRow {
	var row terminationRow
	h.deps.DB.Raw("SELECT "+terminationColumns+" FROM employee_terminations WHERE id = ?", id).Scan(&row)
	return row
}

func (h *handler) loadTerminationFor(employeeID, id int64) terminationRow {
	var row terminationRow
	h.deps.DB.Raw("SELECT "+terminationColumns+` FROM employee_terminations
		WHERE id = ? AND employee_id = ? AND deleted_at IS NULL`, id, employeeID).Scan(&row)
	return row
}

// ---------------------------------------------------------------------------
// DELETE / terminate cancel
// ---------------------------------------------------------------------------

func (h *handler) terminationDestroy(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	terminationID := parseInt(chi.URLParam(r, "termination"))
	if err := h.cancelTermination(employee.ID, terminationID, h.currentUserID(r)); err != nil {
		h.respondWorkError(w, err)
		return
	}
	updated, _ := h.loadEmployee(employee.ID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    httpx.H{"employee_id": employee.ID, "is_active": updated.IsActive},
		"message": "Pengakhiran dibatalkan. Karyawan kembali aktif dan periode terakhirnya berjalan lagi.",
	})
}

// ---------------------------------------------------------------------------
// PUT /api/v1/employees/{employee}/terminations/{termination}
// ---------------------------------------------------------------------------

func (h *handler) terminationUpdate(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	terminationID := parseInt(chi.URLParam(r, "termination"))
	existing := h.loadTerminationFor(employee.ID, terminationID)
	if existing.ID == 0 {
		httpx.Err(w, http.StatusNotFound, "Pengakhiran tidak ditemukan.")
		return
	}
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	errs, data := h.terminationPayload(p)
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	actor := h.currentUserID(r)
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		sets := []string{
			"termination_type = ?", "termination_date = ?", "effective_date = ?", "reason = ?",
			"settlement_amount = ?", "settlement_notes = ?", "is_eligible_for_rehire = ?",
			"clearance_asset = ?", "clearance_finance = ?", "clearance_it = ?", "clearance_notes = ?",
			"updated_by = ?", "updated_at = NOW()",
		}
		args := []any{
			data["termination_type"], data["termination_date"], data["effective_date"], data["reason"],
			data["settlement_amount"], data["settlement_notes"], data["is_eligible_for_rehire"],
			data["clearance_asset"], data["clearance_finance"], data["clearance_it"],
			data["clearance_notes"], actor,
		}
		args = append(args, existing.ID)
		if err := tx.Exec("UPDATE employee_terminations SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
			return err
		}

		// An approved termination owns the linked period's end dates and status.
		if existing.WorkHistoryID.Valid && existing.ApprovalStatus == "approved" {
			effective := data["effective_date"].(string)
			endDate := h.periodEndFor(tx, effective)
			if err := tx.Exec(`UPDATE employee_work_histories SET actual_end = ?, end_date = ?,
				employment_status = ?, updated_at = NOW() WHERE id = ?`,
				effective, endDate, data["termination_type"], existing.WorkHistoryID.Int64).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Pengakhiran gagal diperbarui: "+err.Error())
		return
	}
	row := h.loadTermination(terminationID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    h.terminationResource(row, loadAllKonstanta(h.deps.DB)),
		"message": "Pengakhiran berhasil diperbarui.",
	})
}

// ---------------------------------------------------------------------------
// Approve / reject
// ---------------------------------------------------------------------------

func (h *handler) terminationApprove(w http.ResponseWriter, r *http.Request) {
	h.transitionApproval(w, r, "approved")
}

func (h *handler) terminationReject(w http.ResponseWriter, r *http.Request) {
	h.transitionApproval(w, r, "rejected")
}

func (h *handler) transitionApproval(w http.ResponseWriter, r *http.Request, status string) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	terminationID := parseInt(chi.URLParam(r, "termination"))
	row := h.loadTerminationFor(employee.ID, terminationID)
	if row.ID == 0 {
		httpx.Err(w, http.StatusNotFound, "Pengakhiran tidak ditemukan.")
		return
	}
	if row.ApprovalStatus != "pending" {
		httpx.Err(w, http.StatusUnprocessableEntity, "Pengakhiran ini sudah diproses.")
		return
	}

	p, _ := readPayload(r)
	actor := h.currentUserID(r)
	if status == "approved" {
		h.deps.DB.Exec(`UPDATE employee_terminations SET approval_status = 'approved', approved_by = ?,
			approved_at = NOW(), updated_by = ?, updated_at = NOW() WHERE id = ?`, actor, actor, row.ID)
		httpx.JSON(w, http.StatusOK, httpx.H{
			"data":    h.terminationResource(h.loadTermination(row.ID), loadAllKonstanta(h.deps.DB)),
			"message": "Terminasi berhasil disetujui.",
		})
		return
	}

	reason := ""
	if p != nil {
		reason = p.str("reason")
	}
	h.deps.DB.Exec(`UPDATE employee_terminations SET approval_status = 'rejected', approval_notes = ?,
		updated_by = ?, updated_at = NOW() WHERE id = ?`, nilIfEmpty(reason), actor, row.ID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    h.terminationResource(h.loadTermination(row.ID), loadAllKonstanta(h.deps.DB)),
		"message": "Terminasi ditolak.",
	})
}
