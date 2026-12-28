package employeedata

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

const potBankOtherBankAmount = 2000.0

// potBankForBankName returns 0 when the employee's bank name matches the
// configured default bank (trimmed, case-insensitive) and the fixed charge
// otherwise.
func potBankForBankName(employeeBank, defaultBank string) float64 {
	if strings.TrimSpace(defaultBank) == "" {
		defaultBank = periodBoardDefaultBankName
	}
	if strings.EqualFold(strings.TrimSpace(employeeBank), strings.TrimSpace(defaultBank)) {
		return 0
	}
	return potBankOtherBankAmount
}

// applyPotBankTx fills pot_bank on the given member rows from employee_profiles
// bank_name compared against the board's default bank setting.
func applyPotBankTx(tx *gorm.DB, rows []periodMemberRef) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(rows))
	seen := map[int64]bool{}
	for _, row := range rows {
		if !seen[row.EmployeeID] {
			seen[row.EmployeeID] = true
			ids = append(ids, row.EmployeeID)
		}
	}
	var profiles []struct {
		EmployeeID int64          `gorm:"column:employee_id"`
		BankName   sql.NullString `gorm:"column:bank_name"`
	}
	if err := tx.Raw(`SELECT employee_id, bank_name FROM employee_profiles
		WHERE employee_id IN ? AND deleted_at IS NULL`, ids).Scan(&profiles).Error; err != nil {
		return err
	}
	bankByEmp := make(map[int64]string, len(profiles))
	for _, p := range profiles {
		if p.BankName.Valid {
			bankByEmp[p.EmployeeID] = p.BankName.String
		}
	}
	defaultBank := loadPeriodBoardConfigDB(tx).DefaultBankName
	for _, row := range rows {
		potBank := potBankForBankName(bankByEmp[row.EmployeeID], defaultBank)
		if err := tx.Exec(`UPDATE employee_period_members SET pot_bank = ? WHERE id = ?`,
			potBank, row.ID).Error; err != nil {
			return err
		}
	}
	return nil
}

// periodUpdateData refreshes the group and salary snapshots of every member
// row in one pay period + work base from current master data, and recalculates
// pot_bank from the employee's bank name vs the configured default bank.
// Manual columns manual_insentif and revisi are left untouched.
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
		if err := applyPotBankTx(tx, rows); err != nil {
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

// periodMemberFieldsUpdate saves inline-edited manual fields for one employee
// period member. Only fields present in the request body are changed.
func (h *handler) periodMemberFieldsUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID     any      `json:"work_base_id"`
		Period         string   `json:"period"`
		EmployeeID     any      `json:"employee_id"`
		ManualInsentif *float64 `json:"manual_insentif"`
		PotBank        *float64 `json:"pot_bank"`
		Revisi         *float64 `json:"revisi"`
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
	empID, ok := inputInt64(body.EmployeeID)
	if !ok || empID <= 0 {
		validationErr(w, "employee_id", "The selected employee id is invalid.")
		return
	}
	p := h.periodByCode(body.Period)
	if p == nil {
		validationErr(w, "period", "Periode "+body.Period+" tidak ada di daftar periode gaji.")
		return
	}
	if body.ManualInsentif == nil && body.PotBank == nil && body.Revisi == nil {
		validationErr(w, "revisi", "Minimal satu kolom harus diisi.")
		return
	}
	if body.ManualInsentif != nil && *body.ManualInsentif < 0 {
		validationErr(w, "manual_insentif", "Nilai manual_insentif tidak boleh negatif.")
		return
	}
	if body.PotBank != nil && *body.PotBank < 0 {
		validationErr(w, "pot_bank", "Nilai pot_bank tidak boleh negatif.")
		return
	}
	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}

	updates := map[string]any{"updated_by": actorID, "updated_at": nowTS()}
	if body.ManualInsentif != nil {
		updates["manual_insentif"] = *body.ManualInsentif
	}
	if body.PotBank != nil {
		updates["pot_bank"] = *body.PotBank
	}
	if body.Revisi != nil {
		updates["revisi"] = *body.Revisi
	}

	var notFound, locked bool
	var out struct {
		EmployeeID     int64   `gorm:"column:employee_id"`
		ManualInsentif float64 `gorm:"column:manual_insentif"`
		PotBank        float64 `gorm:"column:pot_bank"`
		Revisi         float64 `gorm:"column:revisi"`
	}
	err := h.db().Transaction(func(tx *gorm.DB) error {
		var memberID int64
		if err := tx.Table("employee_period_members").Select("id").
			Where("employee_id = ? AND pay_period_id = ? AND work_base_id = ?", empID, p.ID, wbID).
			Take(&memberID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				notFound = true
				return nil
			}
			return err
		}
		if h.payrollLockedTx(tx, empID, p.ID) {
			locked = true
			return nil
		}
		if err := tx.Table("employee_period_members").Where("id = ?", memberID).Updates(updates).Error; err != nil {
			return err
		}
		return tx.Raw(`SELECT employee_id, manual_insentif, pot_bank, revisi
			FROM employee_period_members WHERE id = ?`, memberID).Scan(&out).Error
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan data karyawan periode.")
		return
	}
	if notFound {
		httpx.Err(w, http.StatusUnprocessableEntity, "Karyawan bukan anggota periode ini.")
		return
	}
	if locked {
		httpx.Err(w, http.StatusUnprocessableEntity, "Payroll periode ini sudah dikunci.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Data karyawan periode diperbarui.",
		"data": httpx.H{
			"employee_id":     out.EmployeeID,
			"manual_insentif": out.ManualInsentif,
			"pot_bank":        out.PotBank,
			"revisi":          out.Revisi,
		},
	})
}
