package employeedata

import (
	"database/sql"
	"encoding/json"
	"fmt"
	payrollread "hris/internal/modules/payroll/readservice"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/httpx"
)

// ── Karyawan Periode board ─────────────────────────────────────────────────

// boardEmployees is the single definition of "who is on the board": every
// employee whose latest placement is in the selected work base (open or
// closed), plus anyone already marked as a member of this period+work base (so
// a moved employee can still be released). The period dates do not filter the
// roster; HR decides membership per period.
func (h *handler) boardEmployees(p *payPeriod, workBaseID int64, search string) []employeeLite {
	q := h.db().Table("employees e").
		Select("e.id, e.employee_code, e.nip, e.nik, e.name, e.photo, e.is_active, e.no_urut").
		Where("e.deleted_at IS NULL")

	if workBaseID > 0 {
		q = q.Where(`(
			EXISTS (SELECT 1 FROM employee_work_histories wh
				WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL AND wh.work_base_id = ?
				  AND NOT EXISTS (SELECT 1 FROM employee_work_histories newer
					WHERE newer.employee_id = wh.employee_id AND newer.deleted_at IS NULL
					  AND (newer.start_date > wh.start_date
					       OR (newer.start_date = wh.start_date AND newer.id > wh.id))))
			OR EXISTS (SELECT 1 FROM employee_period_members m
				WHERE m.employee_id = e.id AND m.pay_period_id = ? AND m.work_base_id = ?)
		)`, workBaseID, p.ID, workBaseID)
	}

	if term := strings.TrimSpace(search); term != "" {
		like := "%" + term + "%"
		q = q.Where("(e.name LIKE ? OR e.employee_code LIKE ? OR e.nik LIKE ?)", like, like, like)
	}

	var rows []employeeLite
	q.Order("e.name").Scan(&rows)
	if rows == nil {
		rows = []employeeLite{}
	}
	return rows
}

func memberSet(ids []int64) map[int64]bool {
	set := make(map[int64]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func (h *handler) groupingPeriod(w http.ResponseWriter, r *http.Request) {
	wbID, ok := inputInt64(r.URL.Query().Get("work_base_id"))
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	if !h.workBaseExists(wbID) {
		validationErr(w, "work_base_id", "The selected work base id is invalid.")
		return
	}

	p := h.resolvePeriod(httpx.Query(r, "period"))
	if p == nil {
		httpx.Data(w, httpx.H{
			"period": nil, "years": []int{}, "periods": []httpx.H{},
			"summary":   httpx.H{"total": 0, "in_period": 0, "not_in_period": 0},
			"employees": []httpx.H{},
		})
		return
	}

	employees := h.boardEmployees(p, wbID, httpx.Query(r, "search"))
	ids := make([]int64, 0, len(employees))
	for _, e := range employees {
		ids = append(ids, e.ID)
	}

	type boardMemberRow struct {
		EmployeeID     int64   `gorm:"column:employee_id"`
		Groups         []byte  `gorm:"column:groups"`
		SalarySnapshot []byte  `gorm:"column:salary_snapshot"`
		ManualInsentif float64 `gorm:"column:manual_insentif"`
		PotBank        float64 `gorm:"column:pot_bank"`
		Revisi         float64 `gorm:"column:revisi"`
	}
	var memberRows []boardMemberRow
	if err := h.db().Raw(`SELECT employee_id, `+"`groups`"+`, salary_snapshot,
		manual_insentif, pot_bank, revisi
		FROM employee_period_members WHERE pay_period_id = ? AND work_base_id = ?`, p.ID, wbID).Scan(&memberRows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat karyawan periode.")
		return
	}
	members := make(map[int64]boardMemberRow, len(memberRows))
	for _, m := range memberRows {
		members[m.EmployeeID] = m
	}
	lockedIDs := map[int64]bool{}
	var lockedEmpIDs []int64
	if err := h.db().Raw(`SELECT DISTINCT employee_id FROM pay_records
		WHERE pay_period_id = ? AND status = 'locked' AND deleted_at IS NULL`, p.ID).Scan(&lockedEmpIDs).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat status kunci payroll.")
		return
	}
	for _, id := range lockedEmpIDs {
		lockedIDs[id] = true
	}

	histories := h.historiesFor(ids)
	entitlements := h.entitlementsFor(p.ID, ids)
	records := h.salaryRecordsForBefore(ids, salaryCutoffDate(p))
	var liveSegments map[int64][]salarySnapshotSegment
	if p.IsSplit {
		liveSegments, _ = h.salarySegmentsForDB(h.db(), p, ids, histories)
	}
	consts := h.loadConstants("contract_type", "employment_status")

	rows := make([]httpx.H, 0, len(employees))
	inPeriod := 0
	for _, e := range employees {
		member, isMember := members[e.ID]
		if isMember {
			inPeriod++
		}
		hists := histories[e.ID]
		hv := hists.overlapping(p.StartDate, p.EndDate)
		if hv == nil {
			hv = hists.latest()
		}

		groups := []periodGroupSnapshot{}
		if len(member.Groups) > 0 {
			var decoded []periodGroupSnapshot
			if err := json.Unmarshal(member.Groups, &decoded); err == nil && decoded != nil {
				groups = decoded
			}
		}

		components := make([]httpx.H, 0)
		segments := make([]httpx.H, 0)
		total := 0.0
		var snap salarySnapshot
		usedSnapshot := false
		if len(member.SalarySnapshot) > 0 && json.Unmarshal(member.SalarySnapshot, &snap) == nil && snap.Components != nil {
			usedSnapshot = true
			components = snapshotComponentsPayload(snap.Components)
			segments = snapshotSegmentsPayload(snap.Segments)
			total = snap.Total
		}
		if !usedSnapshot {
			if segs := liveSegments[e.ID]; len(segs) > 0 {
				segments = snapshotSegmentsPayload(segs)
				last := segs[len(segs)-1]
				components = snapshotComponentsPayload(last.Components)
				total = last.Total
			} else {
				comps := entitlements[e.ID]
				rec, hasRec := records[e.ID]
				var recPtr *salaryRecordRow
				if hasRec {
					recPtr = &rec
				}
				values := entitlementValues(comps, recPtr, p, tenureYearsFor(hists.current(), p.EndDate))
				components = make([]httpx.H, 0, len(comps))
				for _, comp := range comps {
					nominal := snapshotNominal(comp, values[comp.upperCode()], member.ManualInsentif)
					components = append(components, httpx.H{
						"code":    comp.upperCode(),
						"name":    comp.Name,
						"nominal": nominal,
					})
					total += nominal
				}
			}
		}

		var contractType, employmentStatus, contractLabel, contractColor, statusLabel, statusColor any
		var workBaseID any
		if hv != nil {
			contractType = nullableNS(hv.ContractType)
			employmentStatus = nullableNS(hv.EmploymentStatus)
			contractLabel = consts.label("contract_type", hv.ContractType.String)
			contractColor = consts.color("contract_type", hv.ContractType.String)
			statusLabel = consts.label("employment_status", hv.EmploymentStatus.String)
			statusColor = consts.color("employment_status", hv.EmploymentStatus.String)
			workBaseID = nullableNI(hv.WorkBaseID)
		}

		row := e.basePayload()
		delete(row, "nip")
		row["in_period"] = isMember
		row["salary_components"] = components
		row["salary_segments"] = segments
		row["salary_total"] = total
		row["groups"] = groups
		row["manual_insentif"] = member.ManualInsentif
		row["pot_bank"] = member.PotBank
		row["revisi"] = member.Revisi
		row["locked"] = lockedIDs[e.ID]
		row["contract_type"] = contractType
		row["contract_type_label"] = contractLabel
		row["contract_type_warna"] = contractColor
		row["employment_status"] = employmentStatus
		row["employment_status_label"] = statusLabel
		row["employment_status_warna"] = statusColor
		row["work_base_id"] = workBaseID
		rows = append(rows, row)
	}

	// Month tabs with member counts in this work base.
	counts := map[int64]int64{}
	var cntRows []struct {
		PayPeriodID int64 `gorm:"column:pay_period_id"`
		Aggregate   int64 `gorm:"column:aggregate"`
	}
	h.db().Table("employee_period_members").
		Select("pay_period_id, COUNT(*) AS aggregate").
		Where("work_base_id = ?", wbID).Group("pay_period_id").Scan(&cntRows)
	for _, c := range cntRows {
		counts[c.PayPeriodID] = c.Aggregate
	}

	periods := h.allPeriods()
	tabs := make([]httpx.H, 0, len(periods))
	yearSet := map[int]bool{}
	for _, pp := range periods {
		yearSet[pp.PeriodYear] = true
		n := counts[pp.ID]
		tabs = append(tabs, httpx.H{
			"code":         pp.code(),
			"name":         pp.Name,
			"period_year":  pp.PeriodYear,
			"period_month": pp.PeriodMonth,
			"label":        shortMonth(pp.PeriodMonth),
			"members":      n,
			"terisi":       n > 0,
		})
	}
	years := make([]int, 0, len(yearSet))
	for y := range yearSet {
		years = append(years, y)
	}
	sort.Ints(years)

	httpx.Data(w, httpx.H{
		"period":  periodPayload(p),
		"years":   years,
		"periods": tabs,
		"summary": httpx.H{
			"total":         len(rows),
			"in_period":     inPeriod,
			"not_in_period": len(rows) - inPeriod,
		},
		"employees": rows,
	})
}

func (rows historyRows) overlapping(start, end string) *historyRow {
	for i := range rows {
		if rows[i].StartDate <= end && (!rows[i].EndDate.Valid || rows[i].EndDate.String == "" || rows[i].EndDate.String >= start) {
			return &rows[i]
		}
	}
	return nil
}

// ── membership writes ──────────────────────────────────────────────────────

func (h *handler) groupingPeriodBulkUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID any    `json:"work_base_id"`
		Period     string `json:"period"`
		Changes    []struct {
			EmployeeID any `json:"employee_id"`
			InPeriod   any `json:"in_period"`
		} `json:"changes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "changes", "Data perubahan tidak terbaca.")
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
	if len(body.Changes) == 0 || len(body.Changes) > 500 {
		validationErr(w, "changes", "The changes field is required.")
		return
	}

	// Last occurrence wins, matching collect()->keyBy().
	type change struct {
		employeeID int64
		inPeriod   bool
	}
	ordered := []int64{}
	byID := map[int64]change{}
	for _, c := range body.Changes {
		id, ok := inputInt64(c.EmployeeID)
		if !ok || id <= 0 {
			validationErr(w, "changes.0.employee_id", "The selected employee id is invalid.")
			return
		}
		if _, seen := byID[id]; !seen {
			ordered = append(ordered, id)
		}
		byID[id] = change{employeeID: id, inPeriod: inputBool(c.InPeriod)}
	}

	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}

	changes := make([]change, 0, len(ordered))
	for _, id := range ordered {
		changes = append(changes, byID[id])
	}

	// Fix: a member cannot be removed while locked payroll exists for the period.
	for _, c := range changes {
		if !c.inPeriod && h.payrollLocked(c.employeeID, p.ID) {
			httpx.Err(w, http.StatusUnprocessableEntity,
				"Karyawan tidak dapat dikeluarkan karena payroll periode ini sudah dikunci.")
			return
		}
	}

	results := make([]httpx.H, 0, len(changes))
	for _, c := range changes {
		res := h.applyMembership(p, c.employeeID, c.inPeriod, wbID, actorID)
		results = append(results, res)
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Karyawan periode disimpan.",
		"data":    summarizeResults(results),
	})
}

func summarizeResults(results []httpx.H) httpx.H {
	count := func(status string) int {
		n := 0
		for _, r := range results {
			if toStr(r["status"]) == status {
				n++
			}
		}
		return n
	}
	return httpx.H{
		"summary": httpx.H{
			"total":     len(results),
			"updated":   count("updated"),
			"removed":   count("removed"),
			"unchanged": count("unchanged"),
			"failed":    count("failed"),
		},
		"results": results,
	}
}

func (h *handler) applyMembership(p *payPeriod, employeeID int64, inPeriod bool, workBaseID int64, actorID any) httpx.H {
	var result httpx.H
	err := h.db().Transaction(func(tx *gorm.DB) error {
		var emp struct {
			ID       int64 `gorm:"column:id"`
			IsActive bool  `gorm:"column:is_active"`
		}
		if err := tx.Raw("SELECT id, is_active FROM employees WHERE id = ? AND deleted_at IS NULL FOR UPDATE", employeeID).Scan(&emp).Error; err != nil || emp.ID == 0 {
			result = httpx.H{"employee_id": employeeID, "status": "failed", "message": "Karyawan tidak ditemukan."}
			return nil
		}

		var existingID int64
		q := tx.Table("employee_period_members").
			Where("employee_id = ? AND pay_period_id = ?", employeeID, p.ID)
		if workBaseID > 0 {
			q = q.Where("work_base_id = ?", workBaseID)
		} else {
			q = q.Where("work_base_id IS NULL")
		}
		q.Pluck("id", &existingID)

		if inPeriod && existingID > 0 {
			result = httpx.H{"employee_id": employeeID, "status": "unchanged"}
			return nil
		}
		if !inPeriod && existingID == 0 {
			result = httpx.H{"employee_id": employeeID, "status": "unchanged"}
			return nil
		}

		if !inPeriod {
			// Fix: locked payroll blocks removing a member from the period.
			if h.payrollLockedTx(tx, employeeID, p.ID) {
				result = httpx.H{
					"employee_id": employeeID, "status": "failed",
					"message": "Payroll periode ini sudah dikunci — karyawan tidak dapat dikeluarkan.",
				}
				return nil
			}
			if err := tx.Table("employee_period_members").Where("id = ?", existingID).Delete(nil).Error; err != nil {
				return err
			}
			var still int64
			tx.Table("employee_period_members").
				Where("employee_id = ? AND pay_period_id = ?", employeeID, p.ID).Count(&still)
			if still == 0 {
				tx.Table("employee_salary_components").
					Where("employee_id = ? AND pay_period_id = ?", employeeID, p.ID).Delete(nil)
			}
			result = httpx.H{"employee_id": employeeID, "status": "removed"}
			return nil
		}

		// Payroll yang sudah dikunci membekukan komposisi periode. Menambah
		// anggota baru akan mengubah komponen gaji periode itu.
		if h.periodLockedTx(tx, p.ID) {
			result = httpx.H{
				"employee_id": employeeID,
				"status":      "failed",
				"message":     "Payroll periode ini sudah dikunci — karyawan tidak dapat ditambahkan.",
			}
			return nil
		}

		// Membership must not point at a work base the employee is not in.
		if !h.employeeOnBoardTx(tx, p, workBaseID, employeeID) {
			result = httpx.H{
				"employee_id": employeeID,
				"status":      "failed",
				"message":     "Karyawan tidak berada di work base ini.",
			}
			return nil
		}

		var wbVal any
		if workBaseID > 0 {
			wbVal = workBaseID
		}
		memberUUID := uuid4()
		if err := tx.Exec(`INSERT INTO employee_period_members
			(uuid, employee_id, pay_period_id, work_base_id, created_by, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			memberUUID, employeeID, p.ID, wbVal, actorID, actorID, nowTS(), nowTS()).Error; err != nil {
			return err
		}
		h.prepareForEmployeeTx(tx, employeeID, p, actorID)
		var memberID int64
		if err := tx.Table("employee_period_members").Select("id").
			Where("uuid = ?", memberUUID).Scan(&memberID).Error; err != nil {
			return err
		}
		if _, err := h.refreshSnapshotsForRows(tx, p, []periodMemberRef{{ID: memberID, EmployeeID: employeeID}}); err != nil {
			return err
		}
		result = httpx.H{"employee_id": employeeID, "status": "updated"}
		return nil
	})
	if err != nil {
		return httpx.H{"employee_id": employeeID, "status": "failed", "message": err.Error()}
	}
	return result
}

func (h *handler) payrollLocked(employeeID, periodID int64) bool {
	status, err := payrollread.NewReadService(h.db()).LockStatus(periodID, 0, []int64{employeeID})
	return err == nil && status.AnyLocked()
}

func (h *handler) payrollLockedTx(tx *gorm.DB, employeeID, periodID int64) bool {
	status, err := payrollread.NewReadService(tx).LockStatus(periodID, 0, []int64{employeeID})
	return err == nil && status.AnyLocked()
}

// periodLockedTx reports whether any payroll row in the period is locked. A
// locked period owns its membership; adding a new member would change its
// salary components.
func (h *handler) periodLockedTx(tx *gorm.DB, periodID int64) bool {
	status, err := payrollread.NewReadService(tx).LockStatus(periodID, 0, nil)
	return err == nil && status.AnyLocked()
}

func (h *handler) employeeOnBoardTx(tx *gorm.DB, p *payPeriod, workBaseID, employeeID int64) bool {
	var n int64
	if workBaseID > 0 {
		tx.Raw(`SELECT COUNT(*) FROM employees e WHERE e.id = ? AND e.deleted_at IS NULL AND (
			EXISTS (SELECT 1 FROM employee_work_histories wh
				WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL AND wh.work_base_id = ?
				  AND NOT EXISTS (SELECT 1 FROM employee_work_histories newer
					WHERE newer.employee_id = wh.employee_id AND newer.deleted_at IS NULL
					  AND (newer.start_date > wh.start_date
					       OR (newer.start_date = wh.start_date AND newer.id > wh.id))))
			OR EXISTS (SELECT 1 FROM employee_period_members m
				WHERE m.employee_id = e.id AND m.pay_period_id = ? AND m.work_base_id = ?)
		)`, employeeID, workBaseID, p.ID, workBaseID).Scan(&n)
	} else {
		tx.Raw(`SELECT COUNT(*) FROM employees e WHERE e.id = ? AND e.deleted_at IS NULL`, employeeID).Scan(&n)
	}
	return n > 0
}

func (h *handler) prepareForEmployeeTx(tx *gorm.DB, employeeID int64, p *payPeriod, actorID any) {
	prev := h.previousPeriod(p)
	carried := []int64{}
	if prev != nil {
		tx.Table("employee_salary_components").
			Where("employee_id = ? AND pay_period_id = ?", employeeID, prev.ID).
			Pluck("salary_component_id", &carried)
	}
	if len(carried) == 0 {
		tx.Table("salary_components").
			Where("is_active = 1 AND is_default = 1 AND deleted_at IS NULL").
			Pluck("id", &carried)
	}
	already := []int64{}
	tx.Table("employee_salary_components").
		Where("employee_id = ? AND pay_period_id = ?", employeeID, p.ID).
		Pluck("salary_component_id", &already)
	seen := memberSet(already)
	for _, componentID := range carried {
		if seen[componentID] {
			continue
		}
		_ = tx.Exec(`INSERT INTO employee_salary_components
			(uuid, employee_id, salary_component_id, pay_period_id, created_by, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			uuid4(), employeeID, componentID, p.ID, actorID, actorID, nowTS(), nowTS()).Error
		seen[componentID] = true
	}
}

func (h *handler) groupingPeriodCarryForward(w http.ResponseWriter, r *http.Request) {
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
	p := h.periodByCode(body.Period)
	if p == nil {
		validationErr(w, "period", "Periode "+body.Period+" tidak ada di daftar periode gaji.")
		return
	}

	prev := h.previousPeriod(p)
	if prev == nil {
		httpx.JSON(w, http.StatusOK, httpx.H{"message": "Daftar periode sebelumnya disalin.", "data": httpx.H{
			"carried": 0, "skipped": 0, "source": nil,
			"reason": "Ini periode paling awal — tidak ada periode sebelumnya untuk disalin.",
		}})
		return
	}

	source := h.periodMemberIDs(prev.ID, nil)
	if len(source) == 0 {
		httpx.JSON(w, http.StatusOK, httpx.H{"message": "Daftar periode sebelumnya disalin.", "data": httpx.H{
			"carried": 0, "skipped": 0, "source": prev.Name,
			"reason": "Daftar " + prev.Name + " masih kosong — tidak ada yang bisa disalin.",
		}})
		return
	}

	eligible := memberSet(func() []int64 {
		emps := h.boardEmployees(p, wbID, "")
		ids := make([]int64, 0, len(emps))
		for _, e := range emps {
			ids = append(ids, e.ID)
		}
		return ids
	}())

	existing := memberSet(h.periodMemberIDs(p.ID, &wbID))
	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}

	carried, skipped, failed := 0, 0, 0
	for _, id := range source {
		if !eligible[id] {
			continue
		}
		if existing[id] {
			skipped++
			continue
		}
		res := h.applyMembership(p, id, true, wbID, actorID)
		switch toStr(res["status"]) {
		case "updated":
			carried++
		case "failed":
			failed++
		default:
			skipped++
		}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Daftar periode sebelumnya disalin.", "data": httpx.H{
		"carried": carried, "skipped": skipped, "failed": failed, "source": prev.Name, "reason": nil,
	}})
}

// ── files & update from spreadsheet ────────────────────────────────────────

func normalizeRelPath(p string) (string, bool) {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if p == "" || strings.ContainsRune(p, 0) || strings.HasPrefix(p, "/") ||
		(len(p) > 1 && p[1] == ':') {
		return "", false
	}
	segments := []string{}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", false
		}
		segments = append(segments, seg)
	}
	if len(segments) > 20 {
		return "", false
	}
	return strings.Join(segments, "/"), true
}

func isSpreadsheet(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".xlsx", ".xls", ".ods", ".csv", ".xlsm":
		return true
	}
	return false
}

func (h *handler) groupingPeriodFiles(w http.ResponseWriter, r *http.Request) {
	root := config.FileManagerDir()
	needle := strings.ToLower(strings.TrimSpace(httpx.Query(r, "search")))

	files := []httpx.H{}
	visited := 0
	truncated := false

	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		visited++
		if visited > 5000 {
			truncated = true
			return filepath.SkipAll
		}
		if d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		name := d.Name()
		if !isSpreadsheet(name) {
			return nil
		}
		if needle != "" && !strings.Contains(strings.ToLower(name), needle) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		files = append(files, httpx.H{
			"name":        name,
			"path":        filepath.ToSlash(rel),
			"size":        info.Size(),
			"modified_at": info.ModTime().Format("2006-01-02 15:04:05"),
		})
		if len(files) >= 200 {
			truncated = true
			return filepath.SkipAll
		}
		return nil
	})

	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(toStr(files[i]["name"])) < strings.ToLower(toStr(files[j]["name"]))
	})

	httpx.Data(w, httpx.H{"files": files, "truncated": truncated})
}

type identifierRow struct {
	ID   string  `json:"id"`
	Name *string `json:"name"`
}

type importFile struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Header any    `json:"header"`
	Rows   int    `json:"rows"`
}

type resolvedImport struct {
	File               importFile
	InFile             []int64
	WillAdd            []int64
	WillRemove         []int64
	Unknown            []identifierRow
	Outside            []httpx.H
	OutsideNoPlacement int
	OutsideOtherBase   int
	Summary            httpx.H
}

func (h *handler) resolveImport(p *payPeriod, workBaseID int64, path string) (*resolvedImport, string) {
	rel, ok := normalizeRelPath(path)
	if !ok {
		return nil, "Path berkas tidak sah."
	}
	root := config.FileManagerDir()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if info, err := os.Stat(abs); err != nil || info.IsDir() {
		return nil, "Berkas tidak ditemukan di File Manager. Mungkin sudah dipindah atau dihapus."
	}
	if !isSpreadsheet(abs) {
		return nil, "Berkas harus spreadsheet Excel (.xlsx, .xls, .ods) atau .csv."
	}
	if info, err := os.Stat(abs); err == nil && info.Size() > 10*1024*1024 {
		return nil, "Berkas terlalu besar (maksimal 10 MB)."
	}
	rows, err := readSpreadsheet(abs)
	if err != nil {
		return nil, "Isi berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak."
	}
	header, rowsCount, ids := extractIdentifiers(rows)
	if len(ids) == 0 {
		return nil, "Tidak ada NIK yang terbaca dari berkas. Pastikan ada kolom NIK (atau NIP/kode karyawan) dengan baris identitas di bawahnya."
	}

	// One identifier counts once, first spelling wins.
	seen := map[string]bool{}
	identifiers := []string{}
	names := map[string]*string{}
	for _, row := range ids {
		key := strings.ToLower(row.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		identifiers = append(identifiers, row.ID)
		names[key] = row.Name
	}

	employeeByKey := h.mapIdentifiers(identifiers)
	unknown := []identifierRow{}
	matched := []int64{}
	for _, id := range identifiers {
		key := strings.ToLower(id)
		if empID, found := employeeByKey[key]; found {
			matched = append(matched, empID)
		} else {
			unknown = append(unknown, identifierRow{ID: id, Name: names[key]})
		}
	}

	emps := h.boardEmployees(p, workBaseID, "")
	eligible := map[int64]bool{}
	for _, e := range emps {
		eligible[e.ID] = true
	}

	inFile := []int64{}
	outsideIDs := []int64{}
	seenMatched := map[int64]bool{}
	for _, id := range matched {
		if seenMatched[id] {
			continue
		}
		seenMatched[id] = true
		if eligible[id] {
			inFile = append(inFile, id)
		} else {
			outsideIDs = append(outsideIDs, id)
		}
	}

	// Outside the board: latest placement is in another work base, or the
	// employee has no placement history at all.
	latestBase := h.latestPlacementWorkBase(outsideIDs)
	outside := make([]httpx.H, 0, len(outsideIDs))
	outsideNoPlacement, outsideOtherBase := 0, 0
	for _, id := range outsideIDs {
		reason := "no_placement"
		if _, hasBase := latestBase[id]; hasBase {
			reason = "other_work_base"
			outsideOtherBase++
		} else {
			outsideNoPlacement++
		}
		outside = append(outside, httpx.H{
			"employee_id": id,
			"name":        h.employeeName(id),
			"reason":      reason,
		})
	}

	current := h.periodMemberIDs(p.ID, &workBaseID)
	currentSet := memberSet(current)
	inFileSet := memberSet(inFile)
	willAdd := []int64{}
	for _, id := range inFile {
		if !currentSet[id] {
			willAdd = append(willAdd, id)
		}
	}
	willRemove := []int64{}
	for _, id := range current {
		if !inFileSet[id] {
			willRemove = append(willRemove, id)
		}
	}

	file := importFile{Name: filepath.Base(abs), Path: rel, Rows: rowsCount}
	if header != "" {
		file.Header = header
	}

	return &resolvedImport{
		File:               file,
		InFile:             inFile,
		WillAdd:            willAdd,
		WillRemove:         willRemove,
		Unknown:            unknown,
		Outside:            outside,
		OutsideNoPlacement: outsideNoPlacement,
		OutsideOtherBase:   outsideOtherBase,
		Summary: httpx.H{
			"in_file":              len(inFile),
			"will_add":             len(willAdd),
			"will_remove":          len(willRemove),
			"will_unchanged":       len(inFile) - len(willAdd),
			"unknown":              len(unknown),
			"outside_scope":        len(outside),
			"outside_no_placement": outsideNoPlacement,
			"outside_other_base":   outsideOtherBase,
		},
	}, ""
}

// latestPlacementWorkBase maps employee id to the work base of the employee's
// latest placement row (open or closed). Employees with no placement history
// are omitted.
func (h *handler) latestPlacementWorkBase(ids []int64) map[int64]int64 {
	out := make(map[int64]int64, len(ids))
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64         `gorm:"column:employee_id"`
		WorkBaseID sql.NullInt64 `gorm:"column:work_base_id"`
	}
	h.db().Raw(`SELECT wh.employee_id, wh.work_base_id
		FROM employee_work_histories wh
		WHERE wh.deleted_at IS NULL AND wh.employee_id IN ?
		  AND NOT EXISTS (SELECT 1 FROM employee_work_histories newer
			WHERE newer.employee_id = wh.employee_id AND newer.deleted_at IS NULL
			  AND (newer.start_date > wh.start_date
			       OR (newer.start_date = wh.start_date AND newer.id > wh.id)))`, ids).Scan(&rows)
	for _, row := range rows {
		if row.WorkBaseID.Valid {
			out[row.EmployeeID] = row.WorkBaseID.Int64
		}
	}
	return out
}

func (h *handler) employeeName(id int64) any {
	var name string
	h.db().Table("employees").Where("id = ?", id).Pluck("name", &name)
	if name == "" {
		return nil
	}
	return name
}

func (h *handler) mapIdentifiers(identifiers []string) map[string]int64 {
	raw := []string{}
	seen := map[string]bool{}
	for _, id := range identifiers {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		raw = append(raw, id)
	}
	if len(raw) == 0 {
		return map[string]int64{}
	}
	lower := make([]string, 0, len(raw))
	for _, id := range raw {
		lower = append(lower, strings.ToLower(id))
	}
	keys := append(append([]string{}, raw...), lower...)

	var rows []struct {
		ID           int64          `gorm:"column:id"`
		Nik          sql.NullString `gorm:"column:nik"`
		Nip          sql.NullString `gorm:"column:nip"`
		EmployeeCode sql.NullString `gorm:"column:employee_code"`
	}
	h.db().Table("employees").Select("id, nik, nip, employee_code").
		Where("nik IN ? OR nip IN ? OR employee_code IN ?", keys, keys, keys).
		Where("deleted_at IS NULL").Scan(&rows)

	out := map[string]int64{}
	for _, row := range rows {
		for _, v := range []sql.NullString{row.Nik, row.Nip, row.EmployeeCode} {
			if !v.Valid || v.String == "" {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(v.String))
			if _, exists := out[key]; !exists {
				out[key] = row.ID
			}
		}
	}
	return out
}

var identityHeader = regexp.MustCompile(`(?i)nik|nip|no\.?\s*(urut|induk)|kode|employee|pegawai|karyawan`)
var nameHeader = regexp.MustCompile(`(?i)nama|name`)

func extractIdentifiers(rows [][]string) (string, int, []identifierRow) {
	if len(rows) > 5000 {
		rows = rows[:5000]
	}
	headerIndex, idCol, nameCol := -1, -1, -1
	headerName := ""
	limit := 5
	if len(rows) < limit {
		limit = len(rows)
	}
	for i := 0; i < limit; i++ {
		for col, cell := range rows[i] {
			if strings.TrimSpace(cell) != "" && identityHeader.MatchString(strings.TrimSpace(cell)) {
				headerIndex, idCol = i, col
				headerName = strings.TrimSpace(cell)
				break
			}
		}
		if headerIndex >= 0 {
			for col, cell := range rows[i] {
				if nameHeader.MatchString(strings.TrimSpace(cell)) {
					nameCol = col
					break
				}
			}
			break
		}
	}
	if headerIndex < 0 || idCol < 0 {
		return "", len(rows), nil
	}

	ids := []identifierRow{}
	for _, row := range rows[headerIndex+1:] {
		if idCol >= len(row) {
			continue
		}
		id := normalizeCell(row[idCol])
		if id == "" {
			continue
		}
		var name *string
		if nameCol >= 0 && nameCol < len(row) {
			if v := strings.TrimSpace(row[nameCol]); v != "" {
				name = &v
			}
		}
		ids = append(ids, identifierRow{ID: id, Name: name})
	}
	return headerName, len(rows), ids
}

func normalizeCell(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	// Numeric cells may arrive as "3012" or "3012.0".
	if f, err := strings.CutSuffix(v, ".0"); err && f != "" {
		if _, err2 := parseFloatStrict(f); err2 == nil {
			return f
		}
	}
	return v
}

func parseFloatStrict(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(s, "%g", &f)
	return f, err
}

func (h *handler) groupingPeriodImportPreview(w http.ResponseWriter, r *http.Request) {
	p, wbID, path, ok := h.importRequest(w, r)
	if !ok {
		return
	}
	resolved, msg := h.resolveImport(p, wbID, path)
	if msg != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, msg)
		return
	}
	httpx.Data(w, httpx.H{
		"file":                resolved.File,
		"summary":             resolved.Summary,
		"unknown":             limitUnknown(resolved.Unknown, 50),
		"unknown_total":       len(resolved.Unknown),
		"outside_scope":       limitOutside(resolved.Outside, 50),
		"outside_scope_total": len(resolved.Outside),
	})
}

func (h *handler) groupingPeriodImport(w http.ResponseWriter, r *http.Request) {
	p, wbID, path, ok := h.importRequest(w, r)
	if !ok {
		return
	}
	resolved, msg := h.resolveImport(p, wbID, path)
	if msg != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, msg)
		return
	}

	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}

	results := []httpx.H{}
	for _, id := range resolved.WillAdd {
		results = append(results, h.applyMembership(p, id, true, wbID, actorID))
	}
	for _, id := range resolved.WillRemove {
		results = append(results, h.applyMembership(p, id, false, wbID, actorID))
	}
	summary := summarizeResults(results)

	out := httpx.H{}
	for k, v := range summary["summary"].(httpx.H) {
		out[k] = v
	}
	out["in_file"] = len(resolved.InFile)
	out["unknown"] = len(resolved.Unknown)
	out["outside_scope"] = len(resolved.Outside)
	out["outside_no_placement"] = resolved.OutsideNoPlacement
	out["outside_other_base"] = resolved.OutsideOtherBase

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Daftar periode diselaraskan ke berkas.",
		"data": httpx.H{
			"file":          resolved.File,
			"summary":       out,
			"unknown":       limitUnknown(resolved.Unknown, 50),
			"unknown_total": len(resolved.Unknown),
		},
	})
}

func (h *handler) importRequest(w http.ResponseWriter, r *http.Request) (*payPeriod, int64, string, bool) {
	var body struct {
		WorkBaseID any    `json:"work_base_id"`
		Period     string `json:"period"`
		Path       string `json:"path"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "path", "Data tidak terbaca.")
		return nil, 0, "", false
	}
	wbID, ok := inputInt64(body.WorkBaseID)
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return nil, 0, "", false
	}
	p := h.periodByCode(body.Period)
	if p == nil {
		validationErr(w, "period", "Periode "+body.Period+" tidak ada di daftar periode gaji.")
		return nil, 0, "", false
	}
	if strings.TrimSpace(body.Path) == "" {
		validationErr(w, "path", "The path field is required.")
		return nil, 0, "", false
	}
	return p, wbID, body.Path, true
}

func limitUnknown(in []identifierRow, n int) []identifierRow {
	if len(in) > n {
		return in[:n]
	}
	if in == nil {
		return []identifierRow{}
	}
	return in
}

func limitOutside(in []httpx.H, n int) []httpx.H {
	if len(in) > n {
		return in[:n]
	}
	if in == nil {
		return []httpx.H{}
	}
	return in
}

func nowTS() string { return time.Now().Format("2006-01-02 15:04:05") }
