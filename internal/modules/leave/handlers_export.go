package leave

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

func (h *handler) buildExportData(r *http.Request) ([]LeaveRequest, string, error) {
	leavePeriodID, hasLeave, validLeave := queryID(r, "leave_period_id")
	if !validLeave {
		return nil, "", fmt.Errorf("Periode cuti tidak valid.")
	}
	payPeriodID, hasPay, validPay := queryID(r, "pay_period_id")
	if !validPay {
		return nil, "", fmt.Errorf("Periode gaji tidak valid.")
	}
	workBaseID, hasWB, validWB := queryID(r, "work_base_id")
	if !validWB {
		return nil, "", fmt.Errorf("Work base tidak valid.")
	}

	var leavePeriod *LeavePeriod
	var payPeriodStart, payPeriodEnd, payPeriodName string
	if hasLeave {
		leavePeriod = h.periods().Find(*leavePeriodID)
	}
	if hasPay {
		var pp struct {
			ID        int64  `gorm:"column:id"`
			Name      string `gorm:"column:name"`
			StartDate NDate  `gorm:"column:start_date"`
			EndDate   NDate  `gorm:"column:end_date"`
		}
		if err := h.db().Table("pay_periods").Select("id, name, start_date, end_date").
			Where("id = ? AND deleted_at IS NULL", *payPeriodID).Take(&pp).Error; err == nil {
			payPeriodStart = pp.StartDate.Str()
			payPeriodEnd = pp.EndDate.Str()
			payPeriodName = pp.Name
		}
	}

	placementOn := today()
	windowStart, windowEnd := "", ""
	periodName := ""
	if leavePeriod != nil {
		placementOn = leavePeriod.EndDate.Str()
		windowStart, windowEnd = leavePeriod.StartDate.Str(), leavePeriod.EndDate.Str()
		periodName = leavePeriod.Name
	} else if payPeriodName != "" {
		placementOn = payPeriodEnd
		windowStart, windowEnd = payPeriodStart, payPeriodEnd
		periodName = payPeriodName
	}

	conds := []string{"lr.deleted_at IS NULL"}
	args := []any{}
	if leavePeriod != nil {
		conds = append(conds, "(lr.start_date BETWEEN ? AND ? OR lr.end_date BETWEEN ? AND ? OR (lr.start_date <= ? AND lr.end_date >= ?))")
		args = append(args, windowStart, windowEnd, windowStart, windowEnd, windowStart, windowEnd)
	}
	if payPeriodName != "" {
		conds = append(conds, "(lr.start_date <= ? AND lr.end_date >= ?)")
		args = append(args, payPeriodEnd, payPeriodStart)
	}
	if hasWB && windowStart != "" {
		conds = append(conds, `EXISTS (SELECT 1 FROM employee_work_histories wh WHERE wh.employee_id = lr.employee_id
			AND wh.deleted_at IS NULL AND wh.work_base_id = ? AND wh.start_date <= ? AND (wh.end_date IS NULL OR wh.end_date >= ?))`)
		args = append(args, *workBaseID, windowEnd, windowStart)
	}
	if status := strings.TrimSpace(httpx.Query(r, "status")); status != "" {
		parts := strings.Split(status, ",")
		statuses := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			switch part {
			case "pending", "approved", "rejected", "cancelled":
				statuses = append(statuses, part)
			}
		}
		if len(statuses) > 0 {
			conds = append(conds, "lr.status IN ?")
			args = append(args, statuses)
		}
	}

	var rows []LeaveRequest
	if err := h.db().Raw("SELECT lr.* FROM leave_requests lr WHERE "+strings.Join(conds, " AND ")+" ORDER BY lr.start_date DESC", args...).Scan(&rows).Error; err != nil {
		return nil, "", err
	}
	if rows == nil {
		rows = []LeaveRequest{}
	}
	h.hydrateList(rows, placementOn)
	return rows, periodName, nil
}

func exportStatusLabel(status string) string {
	m := map[string]string{"pending": "Pending", "approved": "Disetujui", "rejected": "Ditolak", "cancelled": "Dibatalkan"}
	if v, ok := m[status]; ok {
		return v
	}
	return status
}

func (h *handler) exportRequests(w http.ResponseWriter, r *http.Request) {
	rows, periodName, err := h.buildExportData(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	filename := "Pengajuan_Cuti" + suffixPeriod(periodName) + ".xlsx"

	f := excelize.NewFile()
	defer f.Close()
	sheet := "Pengajuan Cuti"
	_ = f.SetSheetName("Sheet1", sheet)

	headerRow := 3
	if periodName != "" {
		headerRow = 4
	}
	_ = f.SetCellValue(sheet, "A1", "REKAP PENGAJUAN CUTI")
	_ = f.MergeCell(sheet, "A1", "J1")
	if periodName != "" {
		_ = f.SetCellValue(sheet, "A2", "Periode: "+periodName)
		_ = f.MergeCell(sheet, "A2", "J2")
	}
	headers := []string{"No", "NIP", "Nama Karyawan", "Departemen", "Tipe Cuti", "Tgl Mulai", "Tgl Selesai", "Durasi (Hari)", "Status", "Alasan"}
	for i, title := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, headerRow)
		_ = f.SetCellValue(sheet, cell, title)
	}
	for i, req := range rows {
		nip, name, dept := "-", "-", "-"
		if req.Employee != nil {
			if req.Employee.Nip != nil && *req.Employee.Nip != "" {
				nip = *req.Employee.Nip
			}
			name = req.Employee.Name
			if req.Employee.Department != nil && req.Employee.Department.Name != "" {
				dept = req.Employee.Department.Name
			}
		}
		typeName := "-"
		if req.LeaveType != nil {
			typeName = req.LeaveType.Name
		}
		reason := "-"
		if req.Reason != nil && *req.Reason != "" {
			reason = *req.Reason
		}
		values := []any{i + 1, nip, name, dept, typeName, req.StartDate.Str(), req.EndDate.Str(),
			req.DaysRequested, exportStatusLabel(req.Status), reason}
		for c, value := range values {
			cell, _ := excelize.CoordinatesToCellName(c+1, headerRow+1+i)
			_ = f.SetCellValue(sheet, cell, value)
		}
	}
	_ = f.SetColWidth(sheet, "A", "A", 6)
	_ = f.SetColWidth(sheet, "C", "C", 28)
	_ = f.SetColWidth(sheet, "J", "J", 30)

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	_ = f.Write(w)
}

func (h *handler) exportRequestsPDF(w http.ResponseWriter, r *http.Request) {
	rows, periodName, err := h.buildExportData(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	companyName := ""
	var company struct {
		Name *string `gorm:"column:name"`
	}
	if err := h.db().Table("companies").Select("name").Where("deleted_at IS NULL").Take(&company).Error; err == nil && company.Name != nil {
		companyName = *company.Name
	}
	filename := "Pengajuan_Cuti" + suffixPeriod(periodName) + ".pdf"
	payload := buildRequestsPDF(rows, periodName, companyName)

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func (h *handler) exportBalances(w http.ResponseWriter, r *http.Request) {
	workBaseID, hasWB, validWB := queryID(r, "work_base_id")
	if !validWB {
		fieldError(w, "work_base_id", "Work base tidak valid.")
		return
	}
	if hasWB && !recordExists(h.db(), "work_bases", *workBaseID) {
		fieldError(w, "work_base_id", "Work base tidak ditemukan.")
		return
	}
	periodID, hasPeriod, valid := queryID(r, "leave_period_id")
	if !valid {
		fieldError(w, "leave_period_id", "Periode cuti tidak valid.")
		return
	}
	if hasPeriod && !recordExists(h.db(), "leave_periods", *periodID) {
		fieldError(w, "leave_period_id", "Periode cuti tidak ditemukan.")
		return
	}

	var period *LeavePeriod
	if hasPeriod {
		period = h.periods().Find(*periodID)
	} else {
		period = h.periods().Active()
	}
	if period == nil {
		httpx.Err(w, http.StatusBadRequest, "Tidak ada periode cuti.")
		return
	}
	if !hasWB {
		workBaseID = nil
	}
	rows := h.computeBalances(period, workBaseID)
	filename := "Saldo_Cuti_" + strings.ReplaceAll(period.Name, " ", "_") + ".xlsx"

	f := excelize.NewFile()
	defer f.Close()
	sheet := "Saldo Cuti"
	_ = f.SetSheetName("Sheet1", sheet)
	_ = f.SetCellValue(sheet, "A1", "REKAP SALDO CUTI KARYAWAN")
	_ = f.MergeCell(sheet, "A1", "J1")
	_ = f.SetCellValue(sheet, "A2", "Periode: "+period.Name)
	_ = f.MergeCell(sheet, "A2", "J2")
	headers := []string{"No", "NIP", "Nama Karyawan", "Departemen", "Jenis Cuti", "Jatah Kuota (Hari)", "Terpakai (Hari)", "Menunggu (Hari)", "Sisa Saldo (Hari)", "Tersedia (Hari)"}
	for i, title := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 4)
		_ = f.SetCellValue(sheet, cell, title)
	}
	for i, row := range rows {
		values := []any{i + 1, row["nip"], row["employee_name"], row["department_name"], row["leave_type_name"],
			row["entitlement"], row["used"], row["pending"], row["balance"], row["available"]}
		for c, value := range values {
			cell, _ := excelize.CoordinatesToCellName(c+1, 5+i)
			_ = f.SetCellValue(sheet, cell, value)
		}
	}
	_ = f.SetColWidth(sheet, "A", "A", 6)
	_ = f.SetColWidth(sheet, "C", "C", 28)

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	_ = f.Write(w)
}

func suffixPeriod(periodName string) string {
	if periodName == "" {
		return ""
	}
	return "_" + strings.ReplaceAll(periodName, " ", "_")
}

var _ = fmt.Sprintf
