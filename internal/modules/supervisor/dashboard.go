package supervisor

import (
	"fmt"
	"net/http"
	"time"

	"hris/internal/httpx"
)

func (h *handler) dashboardIndex(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	var totalEmployees, pendingLeaves int64
	h.deps.DB.Table("spv_employee").
		Where("work_base_id = ? AND deleted_at IS NULL", wb.ID).Count(&totalEmployees)
	h.deps.DB.Table("spv_leave_request").
		Where("work_base_id = ? AND status = 'pending' AND deleted_at IS NULL", wb.ID).Count(&pendingLeaves)
	var hadirToday int64
	h.deps.DB.Table("spv_att_snapshoot").
		Where("work_base_id = ? AND date = CURDATE() AND status = 'present' AND deleted_at IS NULL", wb.ID).
		Count(&hadirToday)
	var totalPayroll struct {
		Total float64 `gorm:"column:total"`
	}
	h.deps.DB.Raw(`SELECT COALESCE(SUM(p.gaji_kotor),0) AS total
		FROM spv_payroll_snapshoot p
		JOIN pay_periods pp ON pp.id = p.pay_period_id AND pp.status = 'active'
		WHERE p.work_base_id = ? AND p.deleted_at IS NULL`, wb.ID).Scan(&totalPayroll)

	type leaveItem struct {
		ID          int64   `json:"id"`
		Name        *string `json:"employee_name"`
		LeaveType   *string `json:"leave_type"`
		StartDate   *string `json:"start_date"`
		EndDate     *string `json:"end_date"`
		Days        float64 `json:"days"`
		Status      string  `json:"status"`
	}
	pendingList := []leaveItem{}
	_ = h.deps.DB.Raw(`SELECT id, name AS employee_name, leave_type_name AS leave_type,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
			days_requested AS days, status
		FROM spv_leave_request
		WHERE work_base_id = ? AND status = 'pending' AND deleted_at IS NULL
		ORDER BY created_at DESC LIMIT 10`, wb.ID).Scan(&pendingList).Error

	type contractItem struct {
		ID             int64   `json:"id"`
		Name           *string `json:"employee_name"`
		ContractType   *string `json:"contract_type"`
		EndDate        *string `json:"end_date"`
	}
	expiring := []contractItem{}
	_ = h.deps.DB.Raw(`SELECT id, name AS employee_name, contract_type,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date
		FROM spv_employee_contract
		WHERE work_base_id = ? AND deleted_at IS NULL AND end_date IS NOT NULL
		  AND end_date BETWEEN CURDATE() AND DATE_ADD(CURDATE(), INTERVAL 30 DAY)
		ORDER BY end_date LIMIT 10`, wb.ID).Scan(&expiring).Error

	type auditItem struct {
		ID           int64   `json:"id"`
		UserName     *string `json:"user_name"`
		ActorDisplay *string `json:"actor_display"`
		Action       string  `json:"action"`
		Module       string  `json:"module"`
		CreatedAt    *string `json:"created_at"`
	}
	auditLogs := []auditItem{}
	_ = h.deps.DB.Raw(`SELECT id, actor_name AS user_name, actor_display, action, table_name AS module,
			DATE_FORMAT(created_at,'%Y-%m-%d %H:%i') AS created_at
		FROM spv_audit_logs WHERE work_base_id = ? ORDER BY id DESC LIMIT 15`, wb.ID).Scan(&auditLogs).Error

	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{
		"stats": map[string]any{
			"totalKaryawan": totalEmployees,
			"hadirHariIni":  hadirToday,
			"menungguCuti":  pendingLeaves,
			"totalPayroll":  totalPayroll.Total,
		},
		"pendingLeaves":     pendingList,
		"contractsExpiring": expiring,
		"recentAuditLogs":   auditLogs,
	}})
}

func (h *handler) dashboardStatistik(w http.ResponseWriter, r *http.Request) {
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return
	}
	khMonth := r.URL.Query().Get("kehadiran_month")
	if khMonth == "" {
		khMonth = time.Now().Format("2006-01")
	}
	payMonth := r.URL.Query().Get("payroll_month")
	if payMonth == "" {
		payMonth = time.Now().Format("2006-01")
	}
	type statusCount struct {
		Status string `gorm:"column:status" json:"status"`
		Total  int64  `gorm:"column:total" json:"total"`
	}
	var statuses []statusCount
	_ = h.deps.DB.Raw(`SELECT status, COUNT(*) AS total FROM spv_att_snapshoot
		WHERE work_base_id = ? AND deleted_at IS NULL AND DATE_FORMAT(date,'%Y-%m') = ?
		GROUP BY status`, wb.ID, khMonth).Scan(&statuses).Error
	var payTotal struct {
		Total float64 `gorm:"column:total"`
	}
	_ = h.deps.DB.Raw(`SELECT COALESCE(SUM(p.gaji_kotor),0) AS total
		FROM spv_payroll_snapshoot p
		JOIN pay_periods pp ON pp.id = p.pay_period_id
		WHERE p.work_base_id = ? AND p.deleted_at IS NULL
		  AND DATE_FORMAT(pp.start_date,'%Y-%m') = ?`, wb.ID, payMonth).Scan(&payTotal).Error
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{
		"kehadiran": map[string]any{"month": khMonth, "statuses": statuses},
		"payroll":   map[string]any{"month": payMonth, "total": payTotal.Total},
	}})
}

var _ = fmt.Sprintf
