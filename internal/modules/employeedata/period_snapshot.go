package employeedata

import (
	"net/http"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

// periodUpdateData refreshes the group and salary snapshots of every member
// row in one pay period + work base from current master data. Manual columns
// (manual_insentif, pot_bank, revisi) are left untouched.
func (h *handler) periodUpdateData(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID any    `json:"work_base_id"`
		Period     string `json:"period"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "period", "Data tidak terbaca.")
		return
	}
	wbID, ok := inputInt64(body.WorkBaseID)
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	if !h.workBaseExists(wbID) {
		validationErr(w, "work_base_id", "The selected work base id is invalid.")
		return
	}
	p := h.periodByCode(body.Period)
	if p == nil {
		validationErr(w, "period", "Periode "+body.Period+" tidak ada di daftar periode gaji.")
		return
	}

	updated, total := 0, 0
	var locked bool
	err := h.db().Transaction(func(tx *gorm.DB) error {
		if h.periodLockedTx(tx, p.ID) {
			locked = true
			return nil
		}
		var rows []periodMemberRef
		if err := tx.Raw(`SELECT id, employee_id FROM employee_period_members
			WHERE pay_period_id = ? AND work_base_id = ?`, p.ID, wbID).Scan(&rows).Error; err != nil {
			return err
		}
		total = len(rows)
		n, err := h.refreshSnapshotsForRows(tx, p, rows)
		if err != nil {
			return err
		}
		updated = n
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui snapshot karyawan periode.")
		return
	}
	if locked {
		httpx.Err(w, http.StatusUnprocessableEntity, "Payroll periode ini sudah dikunci — snapshot tidak dapat diperbarui.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Snapshot karyawan periode diperbarui.",
		"data":    httpx.H{"updated": updated, "total": total},
	})
}
