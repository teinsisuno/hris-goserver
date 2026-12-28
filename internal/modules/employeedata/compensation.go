package employeedata

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type compensationRow struct {
	ID         int64           `gorm:"column:id"`
	ContractID int64           `gorm:"column:employee_contract_id"`
	Amount     sql.NullFloat64 `gorm:"column:amount"`
	Potongan   sql.NullFloat64 `gorm:"column:potongan"`
	CompGroup  sql.NullString  `gorm:"column:comp_group"`
	PaidAt     sql.NullString  `gorm:"column:paid_at"`
	Notes      sql.NullString  `gorm:"column:notes"`
}

func (h *handler) compResolvePeriod(w http.ResponseWriter, r *http.Request) (*payPeriod, bool) {
	if pid, ok := inputInt64(r.URL.Query().Get("pay_period_id")); ok && pid > 0 {
		if p := h.periodByID(pid); p != nil {
			return p, true
		}
	}
	if p := h.periodForDate(today()); p != nil {
		return p, true
	}
	validationErr(w, "pay_period_id", "Belum ada periode gaji. Buat periodenya lebih dulu di Pengaturan Periode Gaji.")
	return nil, false
}

func compContractEndRange(p *payPeriod) (string, string) {
	start, errStart := time.Parse("2006-01-02", p.StartDate)
	end, errEnd := time.Parse("2006-01-02", p.EndDate)
	if errStart != nil || errEnd != nil {
		return p.StartDate, p.EndDate
	}
	return start.AddDate(0, 0, -7).Format("2006-01-02"),
		end.AddDate(0, 0, 7).Format("2006-01-02")
}

// compPeriodForEnd resolves the period a contract belongs to when no period is
// selected. Strict containment wins; otherwise the period whose expanded ±7
// window covers the end date is used, so contracts admitted only through the
// range still resolve to a period instead of valuing at zero.
func compPeriodForEnd(periods []payPeriod, end string) *payPeriod {
	if end == "" {
		return nil
	}
	for i := len(periods) - 1; i >= 0; i-- {
		p := &periods[i]
		if p.StartDate <= end && p.EndDate >= end {
			return p
		}
	}
	for i := len(periods) - 1; i >= 0; i-- {
		p := &periods[i]
		from, to := compContractEndRange(p)
		if end >= from && end <= to {
			return p
		}
	}
	return nil
}

func (h *handler) compScopeWhere(workBaseID int64, p *payPeriod) (string, []any) {
	from, to := compContractEndRange(p)
	where := `c.deleted_at IS NULL AND c.contract_type = 'pkwt' AND c.end_date IS NOT NULL
		AND c.end_date >= ? AND c.end_date <= ?
		AND EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = c.employee_id AND wh.deleted_at IS NULL AND wh.work_base_id = ?
			  AND wh.start_date <= ?
			  AND ((wh.actual_end IS NOT NULL AND wh.actual_end >= ?)
			       OR (wh.actual_end IS NULL AND (wh.end_date IS NULL OR wh.end_date >= ?))))`
	return where, []any{from, to, workBaseID, p.StartDate, p.StartDate, p.StartDate}
}

func (h *handler) compContracts(workBaseID int64, p *payPeriod, contractIDs []int64) []contractRow {
	where, args := h.compScopeWhere(workBaseID, p)
	if len(contractIDs) > 0 {
		where += " AND c.id IN ?"
		args = append(args, contractIDs)
	}
	var rows []contractRow
	h.db().Table("employee_contracts c").Select(contractSelectC).Where(where, args...).
		Order("c.end_date DESC, c.id DESC").Scan(&rows)
	return rows
}

func (h *handler) compensationsFor(contractIDs []int64) map[int64]compensationRow {
	out := map[int64]compensationRow{}
	if len(contractIDs) == 0 {
		return out
	}
	var rows []compensationRow
	h.db().Table("employee_compensations").
		Select("id, employee_contract_id, amount, potongan, comp_group, DATE_FORMAT(paid_at,'%Y-%m-%d') AS paid_at, notes").
		Where("employee_contract_id IN ?", contractIDs).Scan(&rows)
	for _, row := range rows {
		out[row.ContractID] = row
	}
	return out
}

type compSalaryContext struct {
	period    *payPeriod
	settings  compSalarySettings
	snapshots map[int64]salarySnapshot
}

// resolveCompGajiPokok memakai nominal pengaturan untuk tahun tanggal akhir
// kontrak (mulai 1 Januari tahun tersebut), lalu snapshot GAJI_POKOK, lalu
// gaji pokok live.
func resolveCompGajiPokok(endDate string, settings compSalarySettings, snap *salarySnapshot, live float64) float64 {
	if end, err := time.Parse("2006-01-02", endDate); err == nil {
		if v, ok := settings.nominalFor(end.Year()); ok {
			return v
		}
	}
	if snap != nil {
		if v, ok := snap.componentValue("GAJI_POKOK"); ok {
			return v
		}
	}
	return live
}

func (h *handler) compPeriodSnapshots(p *payPeriod, wbID int64, employeeIDs []int64) map[int64]salarySnapshot {
	out := map[int64]salarySnapshot{}
	if p == nil || wbID <= 0 || len(employeeIDs) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Raw        []byte `gorm:"column:salary_snapshot"`
	}
	h.db().Raw(`SELECT employee_id, salary_snapshot FROM employee_period_members
		WHERE pay_period_id = ? AND work_base_id = ? AND employee_id IN ?`,
		p.ID, wbID, employeeIDs).Scan(&rows)
	for _, row := range rows {
		if len(row.Raw) == 0 {
			continue
		}
		var snap salarySnapshot
		if json.Unmarshal(row.Raw, &snap) == nil {
			out[row.EmployeeID] = snap
		}
	}
	return out
}

func (h *handler) compSalaryContext(p *payPeriod, wbID int64, employeeIDs []int64) *compSalaryContext {
	if p == nil && wbID <= 0 {
		return nil
	}
	ctx := &compSalaryContext{
		period:    p,
		settings:  h.loadCompSalarySettings(),
		snapshots: map[int64]salarySnapshot{},
	}
	if p != nil && wbID > 0 {
		ctx.snapshots = h.compPeriodSnapshots(p, wbID, employeeIDs)
	}
	return ctx
}

func roundUp100(v float64) float64 {
	return math.Ceil(v/100) * 100
}

func (h *handler) compContextForContract(c contractRow) *compSalaryContext {
	end := c.EndDate.String
	if end == "" {
		return nil
	}
	p := compPeriodForEnd(h.allPeriods(), end)
	if p == nil {
		return nil
	}
	wbID := int64(0)
	if hist := h.historiesFor([]int64{c.EmployeeID})[c.EmployeeID].effective(p.StartDate); hist != nil && hist.WorkBaseID.Valid {
		wbID = hist.WorkBaseID.Int64
	}
	return h.compSalaryContext(p, wbID, []int64{c.EmployeeID})
}

func (h *handler) compNominal(c contractRow, ctx *compSalaryContext) httpx.H {
	end := c.EndDate.String
	live := h.salaryNominalAt(c.EmployeeID, end, "GAJI_POKOK")
	var settings compSalarySettings
	var snapPtr *salarySnapshot
	if ctx != nil {
		settings = ctx.settings
		if snap, ok := ctx.snapshots[c.EmployeeID]; ok {
			snapPtr = &snap
		}
	}
	gaji := resolveCompGajiPokok(end, settings, snapPtr, live)
	tj := h.salaryNominalAt(c.EmployeeID, end, "TUNJANGAN_MASA_KERJA")
	duration := 0
	if c.DurationMonths.Valid {
		duration = int(c.DurationMonths.Int64)
	}
	monthly := 0.0
	if gaji > 0 {
		monthly = (gaji + tj) / 12
	}
	totalRaw := float64(duration) * monthly
	totalRounded := roundUp100(totalRaw)
	return httpx.H{
		"gaji_pokok":      gaji,
		"tj_masa_kerja":   tj,
		"duration_months": duration,
		"monthly_rate":    monthly,
		"total_raw":       totalRaw,
		"total_rounded":   totalRounded,
		"pembulatan":      math.Floor(totalRounded - totalRaw),
	}
}

func (h *handler) compRow(c contractRow, comp *compensationRow, hist *historyRow, emp *employeeLite, bank any, cs *constantSet, ctx *compSalaryContext) httpx.H {
	nominal := h.compNominal(c, ctx)
	paid := comp != nil && comp.PaidAt.Valid && comp.PaidAt.String != ""
	var paidAt, group, notes, potongan, amount any
	potongan = 0.0
	if comp != nil {
		if comp.PaidAt.Valid {
			paidAt = comp.PaidAt.String
		}
		group = nullableNS(comp.CompGroup)
		notes = nullableNS(comp.Notes)
		if comp.Potongan.Valid {
			potongan = comp.Potongan.Float64
		}
		if comp.Amount.Valid {
			amount = comp.Amount.Float64
		}
	}
	var department any
	if hist != nil {
		department = nullableNS(hist.DepartmentName)
	}
	row := httpx.H{
		"id":                   c.ID,
		"contract_number":      c.ContractNumber,
		"contract_type":        nullableNS(c.ContractType),
		"contract_type_label":  cs.label("contract_type", c.ContractType.String),
		"start_date":           c.StartDate,
		"end_date":             nullableNS(c.EndDate),
		"duration_months":      int(toFloat(nominal["duration_months"])),
		"is_compensation_paid": paid,
		"is_compensable":       strings.EqualFold(c.ContractType.String, "pkwt") && c.EndDate.Valid && c.EndDate.String != "",
		"compensation_paid_at": paidAt,
		"comp_group":           group,
		"nominal":              nominal["total_rounded"],
		"amount":               amount,
		"potongan":             potongan,
		"notes":                notes,
	}
	if emp != nil {
		row["employee"] = httpx.H{
			"id":                  emp.ID,
			"name":                emp.Name,
			"employee_code":       emp.EmployeeCode,
			"department":          department,
			"bank_account_number": bank,
			"base_salary":         nominal["gaji_pokok"],
		}
	}
	return row
}

func (h *handler) compIndex(w http.ResponseWriter, r *http.Request) {
	wbID, ok := inputInt64(r.URL.Query().Get("work_base_id"))
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	var workBase struct {
		ID   int64  `gorm:"column:id"`
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	if err := h.db().Table("work_bases").Select("id, code, name").
		Where("id = ? AND deleted_at IS NULL", wbID).Take(&workBase).Error; err != nil {
		validationErr(w, "work_base_id", "The selected work base id is invalid.")
		return
	}
	p, ok := h.compResolvePeriod(w, r)
	if !ok {
		return
	}

	contracts := h.compContracts(wbID, p, nil)
	ids := make([]int64, 0, len(contracts))
	for _, c := range contracts {
		ids = append(ids, c.ID)
	}
	comps := h.compensationsFor(ids)
	cs := h.loadConstants("contract_type", "employment_status")
	ctx := h.compSalaryContext(p, wbID, contractEmployeeIDs(contracts))
	histories := h.historiesFor(contractEmployeeIDs(contracts))

	rows := make([]httpx.H, 0, len(contracts))
	grouped := 0
	for i := range contracts {
		c := contracts[i]
		var compPtr *compensationRow
		if comp, ok := comps[c.ID]; ok {
			compPtr = &comp
			if comp.CompGroup.Valid && comp.CompGroup.String != "" {
				grouped++
			}
		}
		emp := h.employeeByID(c.EmployeeID)
		hist := histories[c.EmployeeID].current()
		var bank any
		if emp != nil {
			bank = h.bankAccount(emp.ID)
		}
		rows = append(rows, h.compRow(c, compPtr, hist, emp, bank, cs, ctx))
	}

	// Statistics: "employees" is the population of this work base, not the
	// period subset (matches the Laravel page).
	var employees int64
	h.db().Raw(`SELECT COUNT(*) FROM employees e WHERE e.deleted_at IS NULL
		AND EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL AND wh.work_base_id = ?
			  AND wh.start_date <= ? AND (wh.end_date IS NULL OR wh.end_date >= ?))
		AND EXISTS (SELECT 1 FROM employee_work_histories aw
			WHERE aw.employee_id = e.id AND aw.deleted_at IS NULL AND aw.end_date IS NULL
			  AND aw.employment_status = 'contract')
		AND EXISTS (SELECT 1 FROM employee_contracts lc
			WHERE lc.employee_id = e.id AND lc.deleted_at IS NULL AND lc.is_latest = 1 AND lc.contract_type = 'pkwt')`,
		wbID, p.StartDate, p.StartDate).Scan(&employees)

	httpx.Data(w, httpx.H{
		"work_base": httpx.H{"id": workBase.ID, "code": workBase.Code, "name": workBase.Name},
		"period":    periodPayload(p),
		"stats": httpx.H{
			"employees": employees,
			"contracts": len(contracts),
			"grouped":   grouped,
			"ungrouped": len(contracts) - grouped,
		},
		"contracts": rows,
		"groups":    h.compGroups(contracts, comps, ctx),
	})
}

func contractEmployeeIDs(contracts []contractRow) []int64 {
	seen := map[int64]bool{}
	ids := []int64{}
	for _, c := range contracts {
		if !seen[c.EmployeeID] {
			seen[c.EmployeeID] = true
			ids = append(ids, c.EmployeeID)
		}
	}
	return ids
}

func (h *handler) bankAccount(empID int64) any {
	var v sql.NullString
	h.db().Table("employee_profiles").Select("bank_account_number").
		Where("employee_id = ? AND deleted_at IS NULL", empID).Pluck("bank_account_number", &v)
	return nullableNS(v)
}

func (h *handler) compGroups(contracts []contractRow, comps map[int64]compensationRow, ctx *compSalaryContext) []httpx.H {
	type agg struct {
		name      string
		payment   string
		count     int
		total     float64
		contracts []int64
	}
	byName := map[string]*agg{}
	order := []string{}
	for _, c := range contracts {
		comp, ok := comps[c.ID]
		if !ok || !comp.CompGroup.Valid || comp.CompGroup.String == "" {
			continue
		}
		name := comp.CompGroup.String
		if byName[name] == nil {
			byName[name] = &agg{name: name}
			order = append(order, name)
		}
		a := byName[name]
		if comp.PaidAt.Valid && comp.PaidAt.String > a.payment {
			a.payment = comp.PaidAt.String
		}
		a.count++
		if comp.Amount.Valid {
			a.total += comp.Amount.Float64
		} else {
			a.total += toFloat(h.compNominal(c, ctx)["total_rounded"])
		}
		a.contracts = append(a.contracts, c.ID)
	}
	out := []httpx.H{}
	for _, name := range order {
		a := byName[name]
		out = append(out, httpx.H{
			"name":         a.name,
			"payment_date": nilIfEmpty(a.payment),
			"member_count": a.count,
			"total_amount": a.total,
			"contract_ids": a.contracts,
		})
	}
	return out
}

func (h *handler) compPeriods(w http.ResponseWriter, _ *http.Request) {
	var rows []payPeriod
	h.db().Table("pay_periods").Select(periodSelect).Where("deleted_at IS NULL").
		Order("start_date DESC").Scan(&rows)
	current := h.periodForDate(today())
	out := make([]httpx.H, 0, len(rows))
	for i := range rows {
		payload := periodPayload(&rows[i])
		payload["is_current"] = current != nil && current.ID == rows[i].ID
		out = append(out, payload)
	}
	httpx.Data(w, out)
}

func (h *handler) compForEmployee(w http.ResponseWriter, r *http.Request) {
	empID, ok := pathID(r, "employee")
	if !ok || h.employeeByID(empID) == nil {
		notFound(w)
		return
	}
	var contracts []contractRow
	h.db().Table("employee_contracts").Select(contractSelect).
		Where("employee_id = ? AND deleted_at IS NULL", empID).
		Order("start_date DESC, id DESC").Scan(&contracts)
	ids := make([]int64, 0, len(contracts))
	for _, c := range contracts {
		ids = append(ids, c.ID)
	}
	comps := h.compensationsFor(ids)
	cs := h.loadConstants("contract_type")
	hist := h.historiesFor([]int64{empID})[empID].current()
	emp := h.employeeByID(empID)
	bank := h.bankAccount(empID)
	out := make([]httpx.H, 0, len(contracts))
	for _, c := range contracts {
		var compPtr *compensationRow
		if comp, ok := comps[c.ID]; ok {
			compPtr = &comp
		}
		ctx := h.compContextForContract(c)
		out = append(out, h.compRow(c, compPtr, hist, emp, bank, cs, ctx))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) compRecordFor(contractID int64) compensationRow {
	var row compensationRow
	err := h.db().Table("employee_compensations").
		Select("id, employee_contract_id, amount, potongan, comp_group, DATE_FORMAT(paid_at,'%Y-%m-%d') AS paid_at, notes").
		Where("employee_contract_id = ?", contractID).Take(&row).Error
	if err == nil {
		return row
	}
	h.db().Exec(`INSERT INTO employee_compensations (uuid, employee_contract_id, created_at, updated_at)
		VALUES (?, ?, ?, ?)`, uuid4(), contractID, nowTS(), nowTS())
	h.db().Table("employee_compensations").
		Select("id, employee_contract_id, amount, potongan, comp_group, DATE_FORMAT(paid_at,'%Y-%m-%d') AS paid_at, notes").
		Where("employee_contract_id = ?", contractID).Take(&row)
	return row
}

func (h *handler) compMarkPaid(w http.ResponseWriter, r *http.Request) {
	cid, ok := pathID(r, "contract")
	if !ok {
		notFound(w)
		return
	}
	c := h.contractByID(cid)
	if c == nil {
		notFound(w)
		return
	}
	if !strings.EqualFold(c.ContractType.String, "pkwt") || !c.EndDate.Valid {
		httpx.Err(w, http.StatusUnprocessableEntity, "Kompensasi hanya untuk kontrak PKWT yang sudah punya tanggal berakhir.")
		return
	}
	ctx := h.compContextForContract(*c)
	nominal := h.compNominal(*c, ctx)
	comp := h.compRecordFor(cid)
	amount := comp.Amount
	if !amount.Valid {
		amount = sql.NullFloat64{Float64: toFloat(nominal["total_rounded"]), Valid: true}
	}
	h.db().Table("employee_compensations").Where("id = ?", comp.ID).Updates(map[string]any{
		"paid_at": nowTS(), "amount": amount.Float64, "updated_at": nowTS(),
	})

	fresh := h.compRecordFor(cid)
	emp := h.employeeByID(c.EmployeeID)
	hist := h.historiesFor([]int64{c.EmployeeID})[c.EmployeeID].current()
	var bank any
	if emp != nil {
		bank = h.bankAccount(emp.ID)
	}
	cs := h.loadConstants("contract_type")
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Kompensasi kontrak " + c.ContractNumber + " ditandai sudah dibayar.",
		"data":    h.compRow(*c, &fresh, hist, emp, bank, cs, ctx),
	})
}

func (h *handler) compMarkUnpaid(w http.ResponseWriter, r *http.Request) {
	cid, ok := pathID(r, "contract")
	if !ok {
		notFound(w)
		return
	}
	c := h.contractByID(cid)
	if c == nil {
		notFound(w)
		return
	}
	if !strings.EqualFold(c.ContractType.String, "pkwt") || !c.EndDate.Valid {
		httpx.Err(w, http.StatusUnprocessableEntity, "Kompensasi hanya untuk kontrak PKWT yang sudah punya tanggal berakhir.")
		return
	}
	comp := h.compRecordFor(cid)
	h.db().Table("employee_compensations").Where("id = ?", comp.ID).Updates(map[string]any{
		"paid_at": nil, "comp_group": nil, "updated_at": nowTS(),
	})
	fresh := h.compRecordFor(cid)
	emp := h.employeeByID(c.EmployeeID)
	hist := h.historiesFor([]int64{c.EmployeeID})[c.EmployeeID].current()
	var bank any
	if emp != nil {
		bank = h.bankAccount(emp.ID)
	}
	cs := h.loadConstants("contract_type")
	ctx := h.compContextForContract(*c)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Status kompensasi dikembalikan ke belum dibayar.",
		"data":    h.compRow(*c, &fresh, hist, emp, bank, cs, ctx),
	})
}

// ── groups ─────────────────────────────────────────────────────────────────

func (h *handler) compGroupPayload(name string, wbID int64, p *payPeriod) httpx.H {
	contracts := h.compContracts(wbID, p, nil)
	ids := make([]int64, 0, len(contracts))
	for _, c := range contracts {
		ids = append(ids, c.ID)
	}
	comps := h.compensationsFor(ids)
	contractIDs := []int64{}
	payment := ""
	for _, c := range contracts {
		comp, ok := comps[c.ID]
		if !ok || !comp.CompGroup.Valid || comp.CompGroup.String != name {
			continue
		}
		contractIDs = append(contractIDs, c.ID)
		if comp.PaidAt.Valid && comp.PaidAt.String > payment {
			payment = comp.PaidAt.String
		}
	}
	return httpx.H{
		"name":         name,
		"payment_date": nilIfEmpty(payment),
		"member_count": len(contractIDs),
		"contract_ids": contractIDs,
	}
}

func (h *handler) compNameAvailable(name string, wbID int64, p *payPeriod, except string) bool {
	where, args := h.compScopeWhere(wbID, p)
	where += ` AND c.id IN (SELECT employee_contract_id FROM employee_compensations
		WHERE comp_group = ?`
	args = append(args, name)
	if except != "" {
		where += " AND comp_group <> ?"
		args = append(args, except)
	}
	where += ")"
	var n int64
	h.db().Raw("SELECT COUNT(*) FROM employee_contracts c WHERE "+where, args...).Scan(&n)
	return n == 0
}

func (h *handler) compGroupsStore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID  any    `json:"work_base_id"`
		PayPeriodID any    `json:"pay_period_id"`
		Name        string `json:"name"`
		PaymentDate string `json:"payment_date"`
		ContractIDs []any  `json:"contract_ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "name", "Data tidak terbaca.")
		return
	}
	wbID, ok := inputInt64(body.WorkBaseID)
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	p := h.compPeriodFromBody(body.PayPeriodID)
	if p == nil {
		validationErr(w, "pay_period_id", "The selected pay period id is invalid.")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		validationErr(w, "name", "The name field is required.")
		return
	}
	if !validDateString(body.PaymentDate) {
		validationErr(w, "payment_date", "The payment date field is required.")
		return
	}
	contractIDs := int64List(body.ContractIDs)
	if len(contractIDs) == 0 {
		validationErr(w, "contract_ids", "The contract ids field is required.")
		return
	}

	contracts := h.compContracts(wbID, p, contractIDs)
	if len(contracts) != len(uniqueInt64(contractIDs)) {
		validationErr(w, "contract_ids", "Ada kontrak yang tidak berada di work base/periode ini.")
		return
	}
	if !h.compNameAvailable(name, wbID, p, "") {
		validationErr(w, "name", "Nama kelompok '"+name+"' sudah dipakai pada periode/work base ini.")
		return
	}
	comps := h.compensationsFor(contractIDs)
	conflict := []string{}
	for _, c := range contracts {
		if comp, ok := comps[c.ID]; ok && comp.CompGroup.Valid && comp.CompGroup.String != "" {
			conflict = append(conflict, c.ContractNumber)
		}
	}
	if len(conflict) > 0 {
		validationErr(w, "contract_ids", "Kontrak berikut sudah masuk kelompok lain: "+strings.Join(conflict, ", "))
		return
	}

	paidAt := body.PaymentDate
	ctx := h.compSalaryContext(p, wbID, contractEmployeeIDs(contracts))
	for _, c := range contracts {
		comp := h.compRecordFor(c.ID)
		amount := comp.Amount
		if !amount.Valid {
			amount = sql.NullFloat64{Float64: toFloat(h.compNominal(c, ctx)["total_rounded"]), Valid: true}
		}
		h.db().Table("employee_compensations").Where("id = ?", comp.ID).Updates(map[string]any{
			"comp_group": name, "paid_at": paidAt, "amount": amount.Float64, "updated_at": nowTS(),
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": fmt.Sprintf("%d kontrak digabung ke kelompok '%s'.", len(contracts), name),
		"data":    h.compGroupPayload(name, wbID, p),
	})
}

func (h *handler) compPeriodFromBody(raw any) *payPeriod {
	if id, ok := inputInt64(raw); ok && id > 0 {
		return h.periodByID(id)
	}
	return h.periodForDate(today())
}

func int64List(in []any) []int64 {
	out := []int64{}
	for _, raw := range in {
		if id, ok := inputInt64(raw); ok && id > 0 {
			out = append(out, id)
		}
	}
	return out
}

func uniqueInt64(in []int64) []int64 {
	seen := map[int64]bool{}
	out := []int64{}
	for _, id := range in {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (h *handler) compGroupsUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID   any    `json:"work_base_id"`
		PayPeriodID  any    `json:"pay_period_id"`
		OriginalName string `json:"original_name"`
		Name         string `json:"name"`
		PaymentDate  string `json:"payment_date"`
		ContractIDs  []any  `json:"contract_ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "name", "Data tidak terbaca.")
		return
	}
	wbID, ok := inputInt64(body.WorkBaseID)
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	p := h.compPeriodFromBody(body.PayPeriodID)
	if p == nil {
		validationErr(w, "pay_period_id", "The selected pay period id is invalid.")
		return
	}
	name := strings.TrimSpace(body.Name)
	original := strings.TrimSpace(body.OriginalName)
	if name == "" || original == "" {
		validationErr(w, "name", "The name field is required.")
		return
	}
	if !validDateString(body.PaymentDate) {
		validationErr(w, "payment_date", "The payment date field is required.")
		return
	}
	contractIDs := int64List(body.ContractIDs)
	if len(contractIDs) == 0 {
		validationErr(w, "contract_ids", "The contract ids field is required.")
		return
	}
	contracts := h.compContracts(wbID, p, contractIDs)
	if len(contracts) != len(uniqueInt64(contractIDs)) {
		validationErr(w, "contract_ids", "Ada kontrak yang tidak berada di work base/periode ini.")
		return
	}
	if !h.compNameAvailable(name, wbID, p, original) {
		validationErr(w, "name", "Nama kelompok '"+name+"' sudah dipakai pada periode/work base ini.")
		return
	}

	// Members of the old group inside this scope.
	scope := h.compContracts(wbID, p, nil)
	scopeIDs := make([]int64, 0, len(scope))
	for _, c := range scope {
		scopeIDs = append(scopeIDs, c.ID)
	}
	comps := h.compensationsFor(scopeIDs)
	memberIDs := []int64{}
	for _, c := range scope {
		if comp, ok := comps[c.ID]; ok && comp.CompGroup.Valid && comp.CompGroup.String == original {
			memberIDs = append(memberIDs, c.ID)
		}
	}
	if len(memberIDs) == 0 {
		validationErr(w, "original_name", "Kelompok '"+original+"' tidak ditemukan pada periode/work base ini.")
		return
	}
	wanted := map[int64]bool{}
	for _, id := range contractIDs {
		wanted[id] = true
	}
	memberSet := map[int64]bool{}
	for _, id := range memberIDs {
		memberSet[id] = true
	}
	removed := []int64{}
	for _, id := range memberIDs {
		if !wanted[id] {
			removed = append(removed, id)
		}
	}
	for _, id := range contractIDs {
		if !memberSet[id] {
			if comp, ok := comps[id]; ok && comp.CompGroup.Valid && comp.CompGroup.String != "" {
				validationErr(w, "contract_ids", "Ada kontrak yang sudah masuk kelompok lain.")
				return
			}
		}
	}

	for _, id := range removed {
		h.db().Exec("DELETE FROM employee_compensations WHERE employee_contract_id = ? AND comp_group = ?", id, original)
	}
	ctx := h.compSalaryContext(p, wbID, contractEmployeeIDs(contracts))
	for _, c := range contracts {
		comp := h.compRecordFor(c.ID)
		amount := comp.Amount
		if !amount.Valid {
			amount = sql.NullFloat64{Float64: toFloat(h.compNominal(c, ctx)["total_rounded"]), Valid: true}
		}
		h.db().Table("employee_compensations").Where("id = ?", comp.ID).Updates(map[string]any{
			"comp_group": name, "paid_at": body.PaymentDate, "amount": amount.Float64, "updated_at": nowTS(),
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Kelompok '" + name + "' diperbarui.",
		"data":    h.compGroupPayload(name, wbID, p),
	})
}

func (h *handler) compGroupsDestroy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID  any    `json:"work_base_id"`
		PayPeriodID any    `json:"pay_period_id"`
		Name        string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "name", "Data tidak terbaca.")
		return
	}
	wbID, ok := inputInt64(body.WorkBaseID)
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	p := h.compPeriodFromBody(body.PayPeriodID)
	if p == nil {
		validationErr(w, "pay_period_id", "The selected pay period id is invalid.")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		validationErr(w, "name", "The name field is required.")
		return
	}
	scope := h.compContracts(wbID, p, nil)
	scopeIDs := make([]int64, 0, len(scope))
	for _, c := range scope {
		scopeIDs = append(scopeIDs, c.ID)
	}
	deleted := int64(0)
	if len(scopeIDs) > 0 {
		res := h.db().Exec("DELETE FROM employee_compensations WHERE employee_contract_id IN ? AND comp_group = ?", scopeIDs, name)
		deleted = res.RowsAffected
	}
	message := "Tidak ada anggota kelompok '" + name + "' pada periode/work base ini."
	if deleted > 0 {
		message = fmt.Sprintf("Kelompok '%s' dihapus (%d baris kompensasi).", name, deleted)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data":    httpx.H{"deleted": deleted},
	})
}

// ── export & print ─────────────────────────────────────────────────────────

func compGroupsFromRequest(r *http.Request) []string {
	out := []string{}
	for _, v := range r.URL.Query()["groups[]"] {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	if raw := r.URL.Query().Get("groups"); raw != "" {
		for _, v := range strings.Split(raw, ",") {
			if strings.TrimSpace(v) != "" {
				out = append(out, strings.TrimSpace(v))
			}
		}
	}
	return out
}

func (h *handler) compExport(w http.ResponseWriter, r *http.Request) {
	wbID, ok := inputInt64(r.URL.Query().Get("work_base_id"))
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	var workBase struct {
		Name string `gorm:"column:name"`
	}
	if err := h.db().Table("work_bases").Select("name").
		Where("id = ? AND deleted_at IS NULL", wbID).Take(&workBase).Error; err != nil {
		validationErr(w, "work_base_id", "The selected work base id is invalid.")
		return
	}
	p, ok2 := h.compResolvePeriod(w, r)
	if !ok2 {
		return
	}
	groups := compGroupsFromRequest(r)
	contracts := h.compContracts(wbID, p, nil)
	if len(groups) > 0 {
		ids := []int64{}
		comps := h.compensationsFor(contractIDsOf(contracts))
		lookup := map[string]bool{}
		for _, g := range groups {
			lookup[g] = true
		}
		for _, c := range contracts {
			if comp, ok := comps[c.ID]; ok && comp.CompGroup.Valid && lookup[comp.CompGroup.String] && comp.PaidAt.Valid {
				ids = append(ids, c.ID)
			}
		}
		contracts = h.compContracts(wbID, p, ids)
	}

	// Berkas acuan mengurutkan baris dari akhir kontrak paling awal.
	sort.SliceStable(contracts, func(i, j int) bool {
		if contracts[i].EndDate.String != contracts[j].EndDate.String {
			return contracts[i].EndDate.String < contracts[j].EndDate.String
		}
		if contracts[i].StartDate != contracts[j].StartDate {
			return contracts[i].StartDate < contracts[j].StartDate
		}
		return contracts[i].ID < contracts[j].ID
	})

	comps := h.compensationsFor(contractIDsOf(contracts))
	ctx := h.compSalaryContext(p, wbID, contractEmployeeIDs(contracts))
	employees := h.compExportEmployees(contractEmployeeIDs(contracts))
	histories := h.historiesFor(contractEmployeeIDs(contracts))

	rows := make([]compExportRow, 0, len(contracts))
	for _, c := range contracts {
		nominal := h.compNominal(c, ctx)
		amount := toFloat(nominal["total_rounded"])
		potongan := 0.0
		paidAt := ""
		group := "(Tanpa Group)"
		if comp, ok := comps[c.ID]; ok {
			if comp.Amount.Valid {
				amount = comp.Amount.Float64
			}
			if comp.Potongan.Valid {
				potongan = comp.Potongan.Float64
			}
			if comp.PaidAt.Valid {
				paidAt = comp.PaidAt.String
			}
			if comp.CompGroup.Valid && strings.TrimSpace(comp.CompGroup.String) != "" {
				group = comp.CompGroup.String
			}
		}

		position := ""
		if hist := histories[c.EmployeeID].effective(p.StartDate); hist != nil {
			position = hist.PositionName.String
		} else if hist := histories[c.EmployeeID].current(); hist != nil {
			position = hist.PositionName.String
		}

		info := employees[c.EmployeeID]
		name := info.Name
		if name == "" {
			if emp := h.employeeByID(c.EmployeeID); emp != nil {
				name = emp.Name
			}
		}
		rows = append(rows, compExportRow{
			Name:        name,
			AccountName: info.AccountName.String,
			Norek:       info.Norek.String,
			BankName:    info.Bank.String,
			Cabang:      info.Cabang.String,
			StartDate:   compDMY(c.StartDate),
			EndDate:     compDMY(c.EndDate.String),
			GajiPokok:   toFloat(nominal["gaji_pokok"]),
			Duration:    int(toFloat(nominal["duration_months"])),
			TotalRaw:    math.Round(toFloat(nominal["total_raw"])*100) / 100,
			Pembulatan:  toFloat(nominal["pembulatan"]),
			Potongan:    potongan,
			Terima:      amount - potongan,
			PaidAt:      compDMY(paidAt),
			Group:       group,
			Gender:      info.Gender.String,
			Position:    position,
		})
	}

	var company struct {
		Name string `gorm:"column:name"`
	}
	h.db().Table("companies").Select("name").Order("id").Take(&company)

	filename := "kompensasi-" + p.code() + ".xlsx"
	data := compWorkbookData{
		WorkBaseName: workBase.Name,
		CompanyName:  company.Name,
		Period:       p,
		Rows:         rows,
	}
	if err := writeCompensationWorkbook(w, filename, data); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat berkas.")
	}
}

func contractIDsOf(contracts []contractRow) []int64 {
	ids := make([]int64, 0, len(contracts))
	for _, c := range contracts {
		ids = append(ids, c.ID)
	}
	return ids
}

func (h *handler) compPrint(w http.ResponseWriter, r *http.Request) {
	wbID, ok := inputInt64(r.URL.Query().Get("work_base_id"))
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	p, ok2 := h.compResolvePeriod(w, r)
	if !ok2 {
		return
	}
	groups := compGroupsFromRequest(r)
	contracts := h.compContracts(wbID, p, nil)
	if len(groups) > 0 {
		comps := h.compensationsFor(contractIDsOf(contracts))
		lookup := map[string]bool{}
		for _, g := range groups {
			lookup[g] = true
		}
		ids := []int64{}
		for _, c := range contracts {
			if comp, ok := comps[c.ID]; ok && comp.CompGroup.Valid && lookup[comp.CompGroup.String] && comp.PaidAt.Valid {
				ids = append(ids, c.ID)
			}
		}
		contracts = h.compContracts(wbID, p, ids)
	}

	var company struct {
		Name    string         `gorm:"column:name"`
		Address sql.NullString `gorm:"column:address"`
		Phone   sql.NullString `gorm:"column:phone"`
		Email   sql.NullString `gorm:"column:email"`
		Website sql.NullString `gorm:"column:website"`
		Logo    sql.NullString `gorm:"column:logo_path"`
	}
	h.db().Table("companies").Select("name, address, phone, email, website, logo_path").Order("id").Take(&company)

	slips := []httpx.H{}
	ctx := h.compSalaryContext(p, wbID, contractEmployeeIDs(contracts))
	for _, c := range contracts {
		nominal := h.compNominal(c, ctx)
		emp := h.employeeByID(c.EmployeeID)
		bank := "-"
		name := ""
		if emp != nil {
			name = emp.Name
			if v := h.bankAccount(emp.ID); v != nil {
				bank = toStr(v)
			}
		}
		slips = append(slips, httpx.H{
			"contract_id":         c.ID,
			"contract_number":     c.ContractNumber,
			"start_date":          c.StartDate,
			"end_date":            nullableNS(c.EndDate),
			"employee_name":       name,
			"bank_account_number": bank,
			"gajiPokok":           nominal["gaji_pokok"],
			"tjMasaKerja":         nominal["tj_masa_kerja"],
			"durationMonths":      nominal["duration_months"],
			"monthlyRate":         nominal["monthly_rate"],
			"totalRaw":            nominal["total_raw"],
			"totalRounded":        nominal["total_rounded"],
			"pembulatan":          nominal["pembulatan"],
		})
	}
	var companyPayload any
	if company.Name != "" {
		var logo any
		if company.Logo.Valid && company.Logo.String != "" {
			logo = "/storage/" + strings.TrimLeft(company.Logo.String, "/")
		}
		companyPayload = httpx.H{
			"name": company.Name, "address": company.Address.String,
			"phone": company.Phone.String, "email": company.Email.String,
			"website": company.Website.String, "logo_url": logo,
		}
	}
	user := auth.UserFrom(r.Context())
	hrd := ""
	if user != nil {
		hrd = user.Name
	}
	httpx.Data(w, httpx.H{
		"company": companyPayload,
		"bulan":   p.Name,
		"hrd":     hrd,
		"period":  httpx.H{"start": p.StartDate, "end": p.EndDate},
		"slips":   slips,
	})
}
