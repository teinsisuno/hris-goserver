package attendance

import (
	"net/http"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

// workBaseActive verifies that a work base exists and is active.
func (h *handler) workBaseActive(id int64) bool {
	if id <= 0 {
		return false
	}
	var row struct {
		ID       int64 `gorm:"column:id"`
		IsActive bool  `gorm:"column:is_active"`
	}
	h.deps.DB.Raw(`SELECT id, is_active FROM work_bases
		WHERE id = ? AND deleted_at IS NULL`, id).Scan(&row)
	return row.ID > 0 && row.IsActive
}

func (h *handler) validateWorkBase(w http.ResponseWriter, id int64) bool {
	if h.workBaseActive(id) {
		return true
	}
	httpx.Validation(w, map[string][]string{
		"work_base_id": {"Work base tidak ditemukan atau tidak aktif."},
	})
	return false
}

// periodForDate returns the pay period that contains the date.
func (h *handler) periodForDate(date string) (int64, *periodBound, bool) {
	var row struct {
		ID      int64  `gorm:"column:id"`
		Start   string `gorm:"column:start_date"`
		End     string `gorm:"column:end_date"`
		IsSplit int    `gorm:"column:is_split"`
	}
	err := h.deps.DB.Raw(`SELECT id,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, is_split
		FROM pay_periods WHERE deleted_at IS NULL AND start_date <= ? AND end_date >= ?
		ORDER BY start_date LIMIT 1`, date, date).Scan(&row).Error
	if err != nil || row.ID == 0 {
		return 0, nil, false
	}
	return row.ID, &periodBound{Start: row.Start, End: row.End, IsSplit: row.IsSplit != 0}, true
}

func (h *handler) employeeExists(id int64) bool {
	var count int64
	h.deps.DB.Raw(`SELECT COUNT(*) FROM employees WHERE id = ? AND deleted_at IS NULL`, id).Scan(&count)
	return count > 0
}

func (h *handler) employeeInPeriodWorkBase(employeeID, periodID, workBaseID int64) bool {
	if employeeID <= 0 || periodID <= 0 {
		return false
	}
	q := `SELECT COUNT(*) FROM employee_period_members
		WHERE employee_id = ? AND pay_period_id = ?`
	args := []any{employeeID, periodID}
	if workBaseID > 0 {
		q += " AND work_base_id = ?"
		args = append(args, workBaseID)
	}
	var count int64
	h.deps.DB.Raw(q, args...).Scan(&count)
	return count > 0
}

// payrollLocked reports whether the period is locked. The caller decides
// whether to reject or to report the condition in a job summary.
func (h *handler) payrollLocked(periodID, workBaseID int64, employeeIDs []int64) bool {
	status, err := payrollread.NewReadService(h.deps.DB).LockStatus(periodID, workBaseID, employeeIDs)
	return err == nil && status.AnyLocked()
}

func (h *handler) rejectPayrollLocked(w http.ResponseWriter, periodID, workBaseID int64, employeeIDs []int64) bool {
	if !h.payrollLocked(periodID, workBaseID, employeeIDs) {
		return false
	}
	httpx.JSON(w, http.StatusConflict, httpx.H{
		"success": false,
		"message": "Payroll periode ini sudah dikunci. Buka kunci payroll sebelum mengubah kehadiran.",
	})
	return true
}
