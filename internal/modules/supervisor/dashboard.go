package supervisor

import (
	"database/sql"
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
		Where("work_base_id = ? AND date = ? AND status = 'present' AND deleted_at IS NULL", wb.ID, time.Now().Format("2006-01-02")).
		Count(&hadirToday)
	var totalPayroll struct {
		Total float64 `gorm:"column:total"`
	}
	h.deps.DB.Raw(`SELECT COALESCE(SUM(p.gaji_kotor),0) AS total
		FROM spv_payroll_snapshoot p
		JOIN pay_periods pp ON pp.id = p.pay_period_id AND pp.status = 'active'
		WHERE p.work_base_id = ? AND p.deleted_at IS NULL`, wb.ID).Scan(&totalPayroll)

	type leaveItem struct {
		ID        int64   `json:"id"`
		Name      *string `json:"employee_name"`
		LeaveType *string `json:"leave_type"`
		StartDate *string `json:"start_date"`
		EndDate   *string `json:"end_date"`
		Days      float64 `json:"days"`
		Status    string  `json:"status"`
	}
	pendingList := []leaveItem{}
	_ = h.deps.DB.Raw(`SELECT id, name AS employee_name, leave_type_name AS leave_type,
			DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
			days_requested AS days, status
		FROM spv_leave_request
		WHERE work_base_id = ? AND status = 'pending' AND deleted_at IS NULL
		ORDER BY created_at DESC LIMIT 10`, wb.ID).Scan(&pendingList).Error

	type contractItem struct {
		ID           int64   `json:"id"`
		Name         *string `json:"employee_name"`
		ContractType *string `json:"contract_type"`
		EndDate      *string `json:"end_date"`
	}
	expiring := []contractItem{}
	_ = h.deps.DB.Raw(`SELECT id, name AS employee_name, contract_type,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date
		FROM spv_employee_contract
		WHERE work_base_id = ? AND deleted_at IS NULL AND end_date IS NOT NULL
		  AND end_date BETWEEN CURDATE() AND DATE_ADD(CURDATE(), INTERVAL 30 DAY)
		ORDER BY end_date LIMIT 10`, wb.ID).Scan(&expiring).Error

	type auditItem struct {
		ID        int64   `json:"id"`
		UserName  *string `json:"user_name"`
		Action    string  `json:"action"`
		Module    string  `json:"module"`
		CreatedAt *string `json:"created_at"`
	}
	auditLogs := []auditItem{}
	_ = h.deps.DB.Raw(`SELECT id, COALESCE(actor_display, actor_name) AS user_name, action,
			table_name AS module, DATE_FORMAT(created_at,'%Y-%m-%d %H:%i') AS created_at
		FROM spv_audit_logs WHERE work_base_id = ? ORDER BY id DESC LIMIT 15`, wb.ID).Scan(&auditLogs).Error

	type birthdayItem struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Dob  string `json:"dob"`
	}
	birthdays := []birthdayItem{}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"stats": map[string]any{
			"totalKaryawan": totalEmployees,
			"hadirHariIni":  hadirToday,
			"menungguCuti":  pendingLeaves,
			"totalPayroll":  totalPayroll.Total,
		},
		"pendingLeaves":     pendingList,
		"contractsExpiring": expiring,
		"recentAuditLogs":   auditLogs,
		"birthdays":         birthdays,
	})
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
	summary := map[string]int64{"total": 0, "present": 0, "absent": 0, "leave": 0, "sakit": 0, "izin": 0, "off": 0, "holiday": 0}
	for _, s := range statuses {
		summary["total"] += s.Total
		summary[s.Status] += s.Total
	}
	labels := map[string]string{
		"present": "Hadir", "absent": "Absen", "leave": "Cuti", "sakit": "Sakit",
		"izin": "Izin", "off": "Off", "holiday": "Libur",
	}
	colors := map[string]string{
		"present": "#10b981", "absent": "#ef4444", "leave": "#3b82f6", "sakit": "#eab308",
		"izin": "#f97316", "off": "#64748b", "holiday": "#9ca3af",
	}
	chart := []map[string]any{}
	for key, val := range summary {
		if key == "total" || val == 0 {
			continue
		}
		chart = append(chart, map[string]any{"label": labels[key], "value": val, "color": colors[key]})
	}

	type trendRow struct {
		Date    string `gorm:"column:date"`
		Total   int64  `gorm:"column:total"`
		Present int64  `gorm:"column:present"`
	}
	var trends []trendRow
	_ = h.deps.DB.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') AS date, COUNT(*) AS total,
			SUM(CASE WHEN status = 'present' THEN 1 ELSE 0 END) AS present
		FROM spv_att_snapshoot
		WHERE work_base_id = ? AND deleted_at IS NULL AND DATE_FORMAT(date,'%Y-%m') = ?
		GROUP BY date ORDER BY date`, wb.ID, khMonth).Scan(&trends).Error
	trendMap := map[string]trendRow{}
	for _, t := range trends {
		trendMap[t.Date] = t
	}
	daily := []map[string]any{}
	base, err := time.Parse("2006-01", khMonth)
	if err == nil {
		next := base.AddDate(0, 1, 0)
		for d := base; d.Before(next); d = d.AddDate(0, 0, 1) {
			ds := d.Format("2006-01-02")
			tr := trendMap[ds]
			daily = append(daily, map[string]any{"date": ds, "label": d.Format("02"), "total": tr.Total, "present": tr.Present})
		}
	}

	monthOption := func(ym string) map[string]any {
		t, err := time.Parse("2006-01", ym)
		label := ym
		if err == nil {
			label = t.Format("January 2006")
		}
		return map[string]any{"ym": ym, "label": label}
	}
	khMonths := []map[string]any{monthOption(khMonth)}
	payMonths := []map[string]any{monthOption(payMonth)}

	type payByPos struct {
		Position string  `gorm:"column:position" json:"position"`
		Jml      int64   `gorm:"column:jml" json:"count"`
		Gaji     float64 `gorm:"column:gaji" json:"gaji"`
	}
	var byPos []payByPos
	_ = h.deps.DB.Raw(`SELECT COALESCE(p.position_name,'Tanpa Jabatan') AS position, COUNT(*) AS jml,
			COALESCE(SUM(p.gaji_kotor),0) AS gaji
		FROM spv_payroll_snapshoot p
		JOIN pay_periods pp ON pp.id = p.pay_period_id
		WHERE p.work_base_id = ? AND p.deleted_at IS NULL
		  AND DATE_FORMAT(pp.start_date,'%Y-%m') = ?
		GROUP BY position ORDER BY gaji DESC`, wb.ID, payMonth).Scan(&byPos).Error
	payTotal := 0.0
	payData := []map[string]any{}
	for _, p := range byPos {
		payTotal += p.Gaji
		payData = append(payData, map[string]any{"position": p.Position, "count": p.Jml, "gaji": p.Gaji})
	}
	var monthLabel string
	if t, err := time.Parse("2006-01", khMonth); err == nil {
		monthLabel = t.Format("January 2006")
	}
	var payLabel string
	if t, err := time.Parse("2006-01", payMonth); err == nil {
		payLabel = t.Format("January 2006")
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"kehadiran": map[string]any{
			"month": khMonth, "month_label": monthLabel, "months": khMonths,
			"summary": summary, "chart": chart, "daily_trend": daily,
		},
		"payroll": map[string]any{
			"month": payMonth, "month_label": payLabel, "months": payMonths,
			"total": payTotal, "data": payData,
		},
	})
}

var _ = fmt.Sprintf
var _ = sql.ErrNoRows
