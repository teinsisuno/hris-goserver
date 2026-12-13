package leave

import (
	"net/http"
	"strings"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

func (h *handler) computeBalances(period *LeavePeriod, workBaseID *int64) []map[string]any {
	// Tenure/activity is measured today for an active period (or at period end
	// for a closed one), matching the generate eligibility rule.
	on := h.accrual().eligibilityDate(period)
	onStr := on.Format("2006-01-02")
	q := h.db().Table("employees").
		Where("deleted_at IS NULL").
		// Saldo adalah saldo periode: hanya karyawan yang masuk Karyawan
		// Periode pada rentang periode cuti ini.
		Where(`EXISTS (SELECT 1 FROM employee_period_members m
			JOIN pay_periods pp ON pp.id = m.pay_period_id
			WHERE m.employee_id = employees.id AND pp.deleted_at IS NULL
			  AND pp.start_date <= ? AND pp.end_date >= ?)`,
			period.EndDate.Str(), period.StartDate.Str()).
		// Karyawan yang sudah resign/berakhir tidak lagi ditampilkan.
		Where(`EXISTS (SELECT 1 FROM employee_work_histories wh_active
			WHERE wh_active.employee_id = employees.id AND wh_active.deleted_at IS NULL
			  AND wh_active.periode_aktif = 1 AND wh_active.start_date <= ?
			  AND wh_active.employment_status IN ('permanent','contract','utusan','magang','freelance')
			  AND (wh_active.actual_end IS NULL OR wh_active.actual_end >= ?)
			  AND (wh_active.end_date IS NULL OR wh_active.end_date >= ?))`,
			onStr, onStr, onStr)
	if workBaseID != nil {
		q = q.Where(`EXISTS (SELECT 1 FROM employee_work_histories wh WHERE wh.employee_id = employees.id
			AND wh.deleted_at IS NULL AND wh.work_base_id = ? AND wh.start_date <= ? AND (wh.end_date IS NULL OR wh.end_date >= ?))`,
			*workBaseID, period.EndDate.Str(), period.StartDate.Str())
	}
	var employees []Employee
	q.Order("name").Scan(&employees)
	if len(employees) == 0 {
		return []map[string]any{}
	}

	ids := make([]int64, 0, len(employees))
	for _, e := range employees {
		ids = append(ids, e.ID)
	}
	placements := placementsFor(h.db(), ids, period.EndDate.Str())

	// Only quota-managed types have a meaningful balance. Types with
	// balance_type "none"/"increment" (sakit, izin, cuti khusus) have no
	// entitlement, so showing them here produced negative "Sisa Saldo".
	var orderedTypes []LeaveType
	h.db().Table("leave_types").
		Where("is_active = 1 AND deleted_at IS NULL AND balance_type = 'decrement'").
		Order("sort_order, name").Scan(&orderedTypes)

	ledger := h.ledger()
	svc := h.service()
	rows := []map[string]any{}
	for _, typ := range orderedTypes {
		balances := ledger.BalancesFor(ids, typ.ID, period.ID)
		pending := sumRequestsByEmployee(h.db(), ids, typ.ID, period.ID, "pending")
		used := sumRequestsByEmployee(h.db(), ids, typ.ID, period.ID, "approved")
		entitlements := accruedEntitlements(h.db(), ids, typ.ID, period.ID)
		policy := svc.policyFor(typ.ID)
		policyEntitlement := 0.0
		if policy != nil {
			policyEntitlement = policy.EntitlementDays
		}

		for _, emp := range employees {
			balance := balances[emp.ID]
			onHold := pending[emp.ID]
			usedDays := used[emp.ID]
			entitlement := entitlements[emp.ID]
			eligible := svc.rules.EligibleForType(&typ, policy, emp.ID, on)
			if !shouldIncludeBalanceRow(eligible, entitlement, balance, onHold, usedDays, policyEntitlement) {
				continue
			}
			notGenerated := eligible && entitlement == 0 && policyEntitlement > 0
			deptName, posName := "-", "-"
			var joinDate any
			if p, ok := placements[emp.ID]; ok {
				if p.DepartmentName != nil && *p.DepartmentName != "" {
					deptName = *p.DepartmentName
				}
				if p.PositionName != nil && *p.PositionName != "" {
					posName = *p.PositionName
				}
				if jd := joinDateFor(p); jd.Valid {
					joinDate = jd.Str()
				}
			}
			rows = append(rows, map[string]any{
				"employee_id":        emp.ID,
				"employee_name":      emp.Name,
				"nip":                emp.Nip,
				"department_name":    deptName,
				"position_name":      posName,
				"join_date":          joinDate,
				"leave_type_id":      typ.ID,
				"leave_type_code":    typ.Code,
				"leave_type_name":    typ.Name,
				"entitlement":        round2(entitlement),
				"policy_entitlement": round2(policyEntitlement),
				"not_generated":      notGenerated,
				"used":               round2(usedDays),
				"pending":            round2(onHold),
				"balance":            round2(balance),
				"available":          round2(balance - onHold),
			})
		}
	}
	return rows
}

// shouldIncludeBalanceRow keeps ineligible employees out of the balance table,
// while still showing eligible employees who have not been generated yet.
func shouldIncludeBalanceRow(eligible bool, entitlement, balance, pending, used, policyEntitlement float64) bool {
	if !eligible {
		return false
	}
	return !(entitlement == 0 && balance == 0 && pending == 0 && used == 0 && policyEntitlement == 0)
}

func sumRequestsByEmployee(db *gorm.DB, employeeIDs []int64, typeID, periodID int64, status string) map[int64]float64 {
	out := map[int64]float64{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Total      float64 `gorm:"column:total"`
	}
	db.Table("leave_requests").
		Select("employee_id, SUM(days_requested) AS total").
		Where("employee_id IN ? AND leave_type_id = ? AND leave_period_id = ? AND status = ? AND deleted_at IS NULL",
			employeeIDs, typeID, periodID, status).
		Group("employee_id").Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = r.Total
	}
	return out
}

// accruedEntitlements returns the quota actually granted (accrual + initial)
// per employee for one type/period. It replaces the old policy entitlement,
// which overstated prorated/monthly quotas.
func accruedEntitlements(db *gorm.DB, employeeIDs []int64, typeID, periodID int64) map[int64]float64 {
	out := map[int64]float64{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Total      float64 `gorm:"column:total"`
	}
	db.Table("employee_leaves").
		Select("employee_id, SUM(amount) AS total").
		Where("employee_id IN ? AND leave_type_id = ? AND leave_period_id = ? AND transaction_type IN ? AND deleted_at IS NULL",
			employeeIDs, typeID, periodID, []string{"accrual", "initial"}).
		Group("employee_id").Scan(&rows)
	for _, row := range rows {
		out[row.EmployeeID] = row.Total
	}
	return out
}

func (h *handler) balances(w http.ResponseWriter, r *http.Request) {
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
		httpx.JSON(w, http.StatusOK, httpx.H{"data": []map[string]any{}, "period": nil})
		return
	}
	if !hasWB {
		workBaseID = nil
	}
	rows := h.computeBalances(period, workBaseID)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": rows, "period": periodPayload(period)})
}

func (h *handler) employeeBalance(w http.ResponseWriter, r *http.Request) {
	empID, hasEmp, validEmp := queryID(r, "employee_id")
	if !validEmp || !hasEmp || !recordExists(h.db(), "employees", *empID) {
		fieldError(w, "employee_id", "Karyawan wajib dipilih dan harus valid.")
		return
	}
	typeID, hasType, validType := queryID(r, "leave_type_id")
	if !validType || !hasType || !recordExists(h.db(), "leave_types", *typeID) {
		fieldError(w, "leave_type_id", "Jenis cuti wajib dipilih dan harus valid.")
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
		httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"balance": 0, "pending": 0, "available": 0}})
		return
	}

	ledger := h.ledger()
	balance := ledger.Balance(*empID, *typeID, period.ID)
	pending := ledger.PendingDays(*empID, *typeID, period.ID, nil)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{
		"employee_id":   *empID,
		"leave_type_id": *typeID,
		"period_id":     period.ID,
		"balance":       round2(balance),
		"pending":       round2(pending),
		"available":     round2(balance - pending),
	}})
}

func (h *handler) ledgerHistory(w http.ResponseWriter, r *http.Request) {
	empID, hasEmp, validEmp := queryID(r, "employee_id")
	if !validEmp || !hasEmp || !recordExists(h.db(), "employees", *empID) {
		fieldError(w, "employee_id", "Karyawan wajib dipilih dan harus valid.")
		return
	}
	typeID, hasType, validType := queryID(r, "leave_type_id")
	if !validType {
		fieldError(w, "leave_type_id", "Jenis cuti tidak valid.")
		return
	}
	if hasType && !recordExists(h.db(), "leave_types", *typeID) {
		fieldError(w, "leave_type_id", "Jenis cuti tidak ditemukan.")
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

	if !h.isHrViewer(r) {
		viewer := h.viewerEmployeeID(r)
		if viewer == nil || *viewer != *empID {
			httpx.Err(w, http.StatusForbidden, "Anda hanya dapat melihat saldo cuti Anda sendiri.")
			return
		}
	}

	entries := h.ledger().History(*empID, typeID, periodID)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": entries})
}

func (h *handler) storeAdjustment(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	empID, okEmp := bodyInt64(body, "employee_id")
	if !okEmp || !recordExists(h.db(), "employees", *empID) {
		fieldError(w, "employee_id", "Karyawan wajib dipilih dan harus valid.")
		return
	}
	typeID, okType := bodyInt64(body, "leave_type_id")
	if !okType || !recordExists(h.db(), "leave_types", *typeID) {
		fieldError(w, "leave_type_id", "Jenis cuti wajib dipilih dan harus valid.")
		return
	}
	periodID, okPeriod := bodyInt64(body, "leave_period_id")
	if !okPeriod || !recordExists(h.db(), "leave_periods", *periodID) {
		fieldError(w, "leave_period_id", "Periode cuti wajib dipilih dan harus valid.")
		return
	}
	amount, hasAmount := body["amount"]
	if !hasAmount || amount == nil || floatOf(amount) == 0 {
		fieldError(w, "amount", "Jumlah hari tidak boleh nol.")
		return
	}
	adj := round2(floatOf(amount))
	if adj < -365 || adj > 365 {
		fieldError(w, "amount", "Koreksi saldo maksimal 365 hari per aksi.")
		return
	}
	description, _ := bodyString(body, "description")
	if strings.TrimSpace(description) == "" || len(description) > 255 {
		fieldError(w, "description", "Alasan koreksi wajib diisi (maksimal 255 karakter).")
		return
	}

	typ := h.service().typeByID(*typeID)
	if typ == nil || !typ.consumesBalance() {
		fieldError(w, "leave_type_id", "Koreksi saldo hanya untuk jenis cuti yang memakai kuota.")
		return
	}

	period := h.periods().Find(*periodID)
	if period == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if period.isClosed() {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Periode ini sudah ditutup; saldonya tidak boleh diubah lagi.",
		})
		return
	}

	balance := h.ledger().Balance(*empID, *typeID, *periodID)
	if balance+adj < 0 {
		allowNegative := h.settings().Bool("allow_negative_balance")
		if policy := h.service().policyFor(*typeID); policy != nil {
			allowNegative = policy.AllowNegativeBalance
		}
		if !allowNegative {
			httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
				"message": "Koreksi ini membuat saldo minus; kebijakan jenis cuti tidak mengizinkan saldo minus.",
			})
			return
		}
	}

	effective := today()
	entry, err := h.ledger().Post(*empID, *typeID, *periodID, "adjustment", adj,
		adjustmentKey(*empID, *typeID, *periodID, uuid()),
		EntryOptions{Description: &description, EffectiveDate: &effective}, h.userID(r))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal mencatat koreksi saldo: "+err.Error())
		return
	}
	if entry == nil {
		httpx.Err(w, http.StatusInternalServerError, "Koreksi saldo tidak tersimpan.")
		return
	}

	var stored EmployeeLeave
	if err := h.db().Table("employee_leaves").Where("id = ?", entry.ID).Take(&stored).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membaca koreksi saldo.")
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Koreksi saldo tercatat.", "data": stored})
}
