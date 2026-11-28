package leave

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

type RequestInput struct {
	EmployeeID    int64
	LeaveTypeID   int64
	LeavePeriodID *int64
	StartDate     string
	EndDate       string
	Reason        *string
	Note          any
	HasAttachment bool
}

type Conflict struct {
	ID            int64   `json:"id"`
	EmployeeID    int64   `json:"employee_id"`
	LeaveType     string  `json:"leave_type"`
	Status        string  `json:"status"`
	StatusLabel   string  `json:"status_label"`
	StartDate     any     `json:"start_date"`
	EndDate       any     `json:"end_date"`
	DaysRequested float64 `json:"days_requested"`
	RangeLabel    string  `json:"range_label"`
}

type Service struct {
	db       *gorm.DB
	settings *LeaveSettings
	ledger   *Ledger
	resolver *DayResolver
	rules    *RuleService
	periods  *PeriodService
}

func NewService(db *gorm.DB, settings *LeaveSettings, ledger *Ledger, resolver *DayResolver, rules *RuleService, periods *PeriodService) *Service {
	return &Service{db: db, settings: settings, ledger: ledger, resolver: resolver, rules: rules, periods: periods}
}

// ── Pengajuan ────────────────────────────────────────────────────────────

func (s *Service) Submit(in RequestInput, userID int64) (*LeaveRequest, []Violation, []Conflict, error) {
	typ, err := s.loadType(in.LeaveTypeID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("Jenis cuti tidak ditemukan.")
	}
	period, err := s.periods.Resolve(in.LeavePeriodID)
	if err != nil {
		return nil, nil, nil, err
	}
	summary := s.resolver.Summarise(in.EmployeeID, in.StartDate, in.EndDate, typ)

	violations := s.rules.AssertAllowed(typ, in.EmployeeID, period, in.StartDate, in.EndDate, summary.DaysCharged, in.HasAttachment, nil)
	if len(violations) > 0 {
		return nil, violations, nil, nil
	}
	conflicts := s.assertNoOverlap(in.EmployeeID, in.StartDate, in.EndDate, nil)
	if len(conflicts) > 0 {
		return nil, nil, conflicts, nil
	}

	var created *LeaveRequest
	err = s.db.Transaction(func(tx *gorm.DB) error {
		req, err := s.insertRequest(tx, in, typ, period, "pending", nil, userID)
		if err != nil {
			return err
		}
		if err := s.syncDays(tx, req, summary.Days, userID); err != nil {
			return err
		}
		created = req
		return nil
	})
	if err != nil {
		if isDuplicate(err) {
			return nil, nil, []Conflict{}, nil
		}
		return nil, nil, nil, err
	}
	s.hydrateRequest(created, true, true)
	return created, nil, nil, nil
}

func (s *Service) ApproveAndPrint(in RequestInput, userID int64) (*LeaveRequest, []Violation, []Conflict, error) {
	typ, err := s.loadType(in.LeaveTypeID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("Jenis cuti tidak ditemukan.")
	}
	period, err := s.periods.Resolve(in.LeavePeriodID)
	if err != nil {
		return nil, nil, nil, err
	}
	summary := s.resolver.Summarise(in.EmployeeID, in.StartDate, in.EndDate, typ)

	violations := s.rules.AssertAllowed(typ, in.EmployeeID, period, in.StartDate, in.EndDate, summary.DaysCharged, in.HasAttachment, nil)
	if len(violations) > 0 {
		return nil, violations, nil, nil
	}
	conflicts := s.assertNoOverlap(in.EmployeeID, in.StartDate, in.EndDate, nil)
	if len(conflicts) > 0 {
		return nil, nil, conflicts, nil
	}

	var created *LeaveRequest
	err = s.db.Transaction(func(tx *gorm.DB) error {
		req, err := s.insertRequest(tx, in, typ, period, "approved", &userID, userID)
		if err != nil {
			return err
		}
		if err := s.syncDays(tx, req, summary.Days, userID); err != nil {
			return err
		}
		if err := s.settleApproval(tx, req, typ, userID); err != nil {
			return err
		}
		created = req
		return nil
	})
	if err != nil {
		if isDuplicate(err) {
			return nil, nil, []Conflict{}, nil
		}
		return nil, nil, nil, err
	}
	s.hydrateRequest(created, true, true)
	return created, nil, nil, nil
}

func (s *Service) Update(req *LeaveRequest, in RequestInput, userID int64) (*LeaveRequest, []Violation, []Conflict, error) {
	if !req.isPending() {
		return nil, nil, nil, fmt.Errorf("Hanya pengajuan dengan status pending yang dapat diedit.")
	}
	typ, err := s.loadType(in.LeaveTypeID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("Jenis cuti tidak ditemukan.")
	}

	// Bug fix: the old update never reassigned leave_period_id. Resolve from the
	// payload when supplied, otherwise keep the row's current period.
	var period *LeavePeriod
	if in.LeavePeriodID != nil {
		period, err = s.periods.Resolve(in.LeavePeriodID)
	} else if req.LeavePeriodID != nil {
		period = s.periods.Find(*req.LeavePeriodID)
	}
	if period == nil {
		return nil, nil, nil, fmt.Errorf("Tidak ada periode cuti yang aktif. Buat periodenya lebih dulu di halaman Generate Cuti Tahunan.")
	}

	summary := s.resolver.Summarise(in.EmployeeID, in.StartDate, in.EndDate, typ)
	hasAttachment := s.hasDocuments(req.ID)
	ignore := req.ID
	violations := s.rules.AssertAllowed(typ, in.EmployeeID, period, in.StartDate, in.EndDate, summary.DaysCharged, hasAttachment, &ignore)
	if len(violations) > 0 {
		return nil, violations, nil, nil
	}
	conflicts := s.assertNoOverlap(in.EmployeeID, in.StartDate, in.EndDate, &ignore)
	if len(conflicts) > 0 {
		return nil, nil, conflicts, nil
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		noteJSON := noteBytes(in.Note)
		if err := tx.Exec(`UPDATE leave_requests SET employee_id = ?, leave_type_id = ?, leave_period_id = ?,
			start_date = ?, end_date = ?, tanggal_transaksi = ?, days_requested = ?, days_calendar = ?, days_working = ?,
			day_count_basis = ?, reason = ?, note = ?, updated_by = ?, updated_at = NOW() WHERE id = ?`,
			in.EmployeeID, typ.ID, period.ID, in.StartDate, in.EndDate, in.StartDate,
			summary.DaysCharged, summary.DaysCalendar, summary.DaysWorking, typ.DayCountBasis,
			in.Reason, noteJSON, userID, req.ID).Error; err != nil {
			return err
		}
		return s.syncDays(tx, req, summary.Days, userID)
	})
	if err != nil {
		if isDuplicate(err) {
			return nil, nil, []Conflict{}, nil
		}
		return nil, nil, nil, err
	}
	updated := s.findRequest(req.ID)
	if updated != nil {
		s.hydrateRequest(updated, true, false)
	}
	return updated, nil, nil, nil
}

// ── Keputusan ────────────────────────────────────────────────────────────

func (s *Service) Approve(req *LeaveRequest, userID int64) (*LeaveRequest, []Conflict, error) {
	if !req.isPending() {
		return nil, nil, fmt.Errorf("Hanya pengajuan dengan status pending yang dapat disetujui.")
	}
	typ, err := s.loadType(req.LeaveTypeID)
	if err != nil {
		return nil, nil, fmt.Errorf("Jenis cuti tidak ditemukan.")
	}
	if conflicts := s.assertNoOverlap(req.EmployeeID, req.StartDate.Str(), req.EndDate.Str(), &req.ID); len(conflicts) > 0 {
		return nil, conflicts, nil
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE leave_requests SET status = 'approved', approved_by = ?, approved_at = NOW(), updated_at = NOW() WHERE id = ?`,
			userID, req.ID).Error; err != nil {
			return err
		}
		summary := s.resolver.Summarise(req.EmployeeID, req.StartDate.Str(), req.EndDate.Str(), typ)
		if err := s.syncDays(tx, req, summary.Days, userID); err != nil {
			return err
		}
		return s.settleApproval(tx, req, typ, userID)
	})
	if err != nil {
		return nil, nil, err
	}
	updated := s.findRequest(req.ID)
	if updated != nil {
		s.hydrateRequest(updated, true, false)
	}
	return updated, nil, nil
}

func (s *Service) Reject(req *LeaveRequest, userID int64, reason string) (*LeaveRequest, error) {
	if !req.isPending() {
		return nil, fmt.Errorf("Hanya pengajuan dengan status pending yang dapat ditolak.")
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE leave_requests SET status = 'rejected', rejection_reason = ?, approved_by = ?, approved_at = NOW(), updated_at = NOW() WHERE id = ?`,
			reason, userID, req.ID).Error; err != nil {
			return err
		}
		return s.clearDays(tx, req.ID)
	})
	if err != nil {
		return nil, err
	}
	return s.findRequest(req.ID), nil
}

func (s *Service) Cancel(req *LeaveRequest, userID int64) (*LeaveRequest, error) {
	if req.Status == "cancelled" {
		return nil, fmt.Errorf("Pengajuan ini sudah dibatalkan.")
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		wasApproved := req.Status == "approved"
		if err := tx.Exec(`UPDATE leave_requests SET status = 'cancelled', cancelled_by = ?, cancelled_at = NOW(), updated_at = NOW() WHERE id = ?`,
			userID, req.ID).Error; err != nil {
			return err
		}
		if err := s.clearDays(tx, req.ID); err != nil {
			return err
		}
		if wasApproved {
			NewLedger(tx).ReverseUsage(req, userID)
			balance := NewLedger(tx).Balance(req.EmployeeID, req.LeaveTypeID, req.periodID())
			tx.Table("leave_requests").Where("id = ?", req.ID).Update("sisa_cuti", round2(balance))
		}
		return s.clearRoster(tx, req)
	})
	if err != nil {
		return nil, err
	}
	return s.findRequest(req.ID), nil
}

// ── Perubahan cuti ───────────────────────────────────────────────────────

func (s *Service) SubmitChange(original *LeaveRequest, newStart, newEnd, reason string, userID int64) (*LeaveChangeRequest, error) {
	if original.Status != "approved" {
		return nil, fmt.Errorf("Hanya cuti yang sudah disetujui yang dapat diajukan perubahannya.")
	}
	var pending int64
	s.db.Table("leave_change_requests").Where("leave_request_id = ? AND status = 'pending'", original.ID).Count(&pending)
	if pending > 0 {
		return nil, fmt.Errorf("Sudah ada pengajuan perubahan cuti yang masih pending untuk cuti ini.")
	}
	typ, err := s.loadType(original.LeaveTypeID)
	if err != nil {
		return nil, err
	}
	summary := s.resolver.Summarise(original.EmployeeID, newStart, newEnd, typ)
	if summary.DaysCharged <= 0 {
		return nil, fmt.Errorf("Rentang tanggal baru tidak memuat hari kerja (Sabtu, Minggu, atau hari libur).")
	}

	change := &LeaveChangeRequest{
		UUID:             ptr(uuid()),
		LeaveRequestID:   original.ID,
		NewDaysRequested: summary.DaysCharged,
		NewDaysCalendar:  float64(summary.DaysCalendar),
		NewDaysWorking:   float64(summary.DaysWorking),
		Reason:           &reason,
		Status:           "pending",
	}
	if d, ok := parseDate(newStart); ok {
		change.NewStartDate = Date{Time: d}
	}
	if d, ok := parseDate(newEnd); ok {
		change.NewEndDate = Date{Time: d}
	}

	res := s.db.Exec(`INSERT INTO leave_change_requests
		(uuid, leave_request_id, new_start_date, new_end_date, new_days_requested, new_days_calendar, new_days_working,
		 reason, status, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?, NOW(), NOW())`,
		change.UUID, original.ID, newStart, newEnd, summary.DaysCharged, summary.DaysCalendar, summary.DaysWorking,
		reason, userID, userID)
	if res.Error != nil {
		return nil, res.Error
	}
	var id int64
	s.db.Raw("SELECT LAST_INSERT_ID()").Scan(&id)
	change.ID = id
	return change, nil
}

func (s *Service) ApproveChange(change *LeaveChangeRequest, userID int64) (*LeaveChangeRequest, []Conflict, error) {
	if change.Status != "pending" {
		return nil, nil, fmt.Errorf("Hanya pengajuan perubahan dengan status pending yang dapat disetujui.")
	}
	original := s.findRequest(change.LeaveRequestID)
	if original == nil {
		return nil, nil, fmt.Errorf("Pengajuan cuti tidak ditemukan.")
	}
	typ, err := s.loadType(original.LeaveTypeID)
	if err != nil {
		return nil, nil, err
	}

	newStart := change.NewStartDate.Str()
	newEnd := change.NewEndDate.Str()
	summary := s.resolver.Summarise(original.EmployeeID, newStart, newEnd, typ)
	if summary.DaysCharged <= 0 {
		return nil, nil, fmt.Errorf("Rentang tanggal baru tidak memuat hari kerja (Sabtu, Minggu, atau hari libur).")
	}
	if conflicts := s.assertNoOverlap(original.EmployeeID, newStart, newEnd, &original.ID); len(conflicts) > 0 {
		return nil, conflicts, nil
	}

	newDays := summary.DaysCharged
	oldDays := original.DaysRequested
	diff := round2(newDays - oldDays)

	if diff > 0 && typ.consumesBalance() {
		allowNegative := s.settings.Bool("allow_negative_balance")
		if pol := s.policyFor(typ.ID); pol != nil {
			allowNegative = pol.AllowNegativeBalance
		}
		if !allowNegative && diff > s.ledger.Balance(original.EmployeeID, typ.ID, original.periodID()) {
			return nil, nil, fmt.Errorf("Saldo cuti tidak mencukupi untuk penambahan hari pada perubahan cuti ini.")
		}
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		txLedger := NewLedger(tx)
		if err := tx.Exec(`UPDATE leave_change_requests SET status = 'approved', approved_by = ?, approved_at = NOW(), updated_at = NOW() WHERE id = ?`,
			userID, change.ID).Error; err != nil {
			return err
		}
		if typ.consumesBalance() && diff != 0 {
			key := fmt.Sprintf("change:%d:%d", change.ID, original.ID)
			refType := "leave_request"
			refID := original.ID
			if diff > 0 {
				effective := newStart
				desc := fmt.Sprintf("Tambahan hari dari perubahan cuti #%d", change.ID)
				txLedger.Debit(original.EmployeeID, typ.ID, original.periodID(), "usage", diff, key,
					EntryOptions{ReferenceType: &refType, ReferenceID: &refID, EffectiveDate: &effective, Description: &desc}, userID)
			} else {
				effective := today()
				desc := fmt.Sprintf("Pengurangan hari dari perubahan cuti #%d", change.ID)
				txLedger.Credit(original.EmployeeID, typ.ID, original.periodID(), "adjustment", -diff, key,
					EntryOptions{ReferenceType: &refType, ReferenceID: &refID, EffectiveDate: &effective, Description: &desc}, userID)
			}
		}
		if err := s.clearRoster(tx, original); err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE leave_requests SET start_date = ?, end_date = ?, tanggal_transaksi = ?,
			days_requested = ?, days_calendar = ?, days_working = ?, updated_by = ?, updated_at = NOW() WHERE id = ?`,
			newStart, newEnd, newStart, summary.DaysCharged, summary.DaysCalendar, summary.DaysWorking,
			userID, original.ID).Error; err != nil {
			return err
		}
		original.StartDate = Date{Time: change.NewStartDate.Time}
		original.EndDate = Date{Time: change.NewEndDate.Time}
		original.DaysRequested = summary.DaysCharged
		if err := s.syncDays(tx, original, summary.Days, userID); err != nil {
			return err
		}
		if err := s.applyRoster(tx, original, typ); err != nil {
			return err
		}
		balance := txLedger.Balance(original.EmployeeID, typ.ID, original.periodID())
		return tx.Table("leave_requests").Where("id = ?", original.ID).Update("sisa_cuti", round2(balance)).Error
	})
	if err != nil {
		return nil, nil, err
	}
	s.db.Table("leave_change_requests").Where("id = ?", change.ID).Take(change)
	return change, nil, nil
}

func (s *Service) RejectChange(change *LeaveChangeRequest, userID int64, reason string) (*LeaveChangeRequest, error) {
	if change.Status != "pending" {
		return nil, fmt.Errorf("Hanya pengajuan perubahan dengan status pending yang dapat ditolak.")
	}
	err := s.db.Table("leave_change_requests").Where("id = ?", change.ID).Updates(map[string]any{
		"status": "rejected", "rejection_reason": reason, "approved_by": userID,
		"approved_at": sqlNow(), "updated_at": sqlNow(),
	}).Error
	if err != nil {
		return nil, err
	}
	s.db.Table("leave_change_requests").Where("id = ?", change.ID).Take(change)
	return change, nil
}

// ImportApproved backfills one already-occurred working day as an approved
// request. The caller (import preview) resolves the day against the same
// roster/work-pattern/calendar sources as normal requests, so weekends and
// public holidays never reach this function.
func (s *Service) ImportApproved(employeeID, typeID, periodID int64, date, reason string, portion float64, isWorking bool, sourceRow int, userID int64) error {
	typ, err := s.loadType(typeID)
	if err != nil {
		return fmt.Errorf("Jenis cuti tidak ditemukan.")
	}
	period := s.periods.Find(periodID)
	if period == nil {
		return fmt.Errorf("Periode cuti tidak ditemukan.")
	}
	d, ok := parseDate(date)
	if !ok {
		return fmt.Errorf("Tanggal %s tidak valid.", date)
	}
	date = d.Format("2006-01-02")
	if !period.covers(date) {
		return fmt.Errorf("Tanggal %s berada di luar periode \"%s\".", date, period.Name)
	}
	if !isWorking || portion <= 0 {
		return fmt.Errorf("Tanggal %s adalah hari libur dan tidak dapat diimpor sebagai cuti.", date)
	}
	daysWorking := 0
	if isWorking {
		daysWorking = 1
	}
	plans := []dayPlan{{Date: date, IsWorking: isWorking, Portion: portion, Source: sourceCalendar}}

	var reasonPtr *string
	if reason != "" {
		reasonPtr = &reason
	}
	in := RequestInput{
		EmployeeID:  employeeID,
		LeaveTypeID: typeID,
		StartDate:   date,
		EndDate:     date,
		Reason:      reasonPtr,
		Note:        map[string]any{"import": true, "source_row": sourceRow},
	}
	fakePeriod := period
	return s.db.Transaction(func(tx *gorm.DB) error {
		req, err := s.insertRequestWithDays(tx, in, typ, fakePeriod, "approved", &userID, userID, 1, daysWorking, portion)
		if err != nil {
			return err
		}
		if err := s.syncDays(tx, req, plans, userID); err != nil {
			return err
		}
		return s.settleApproval(tx, req, typ, userID)
	})
}

// ── Alat HR ──────────────────────────────────────────────────────────────

func (s *Service) CalibrateBalances(periodID *int64) (map[string]any, error) {
	var period *LeavePeriod
	if periodID != nil {
		period = s.periods.Find(*periodID)
	} else {
		period = s.periods.Active()
	}
	if period == nil {
		return nil, fmt.Errorf("Tidak ada periode cuti.")
	}
	var typ LeaveType
	if err := s.db.Table("leave_types").Where("code = 'CT' AND deleted_at IS NULL").Take(&typ).Error; err != nil {
		return nil, fmt.Errorf("Jenis cuti CT tidak ditemukan.")
	}
	pol := s.policyFor(typ.ID)
	entitlement := 0.0
	if pol != nil {
		entitlement = pol.EntitlementDays
	}

	employeeCount, requestCount := 0, 0
	err := s.db.Transaction(func(tx *gorm.DB) error {
		txLedger := NewLedger(tx)
		tx.Exec(`DELETE FROM employee_leaves WHERE leave_period_id = ? AND leave_type_id = ?
			AND transaction_type IN ('usage','adjustment') AND reference_type = 'leave_request'`, period.ID, typ.ID)

		var employees []int64
		tx.Table("employee_leaves").Where("leave_period_id = ? AND leave_type_id = ? AND transaction_type = 'accrual' AND deleted_at IS NULL",
			period.ID, typ.ID).Distinct().Pluck("employee_id", &employees)

		effective := period.StartDate.Str()
		desc := "Saldo awal hasil kalibrasi"
		for _, empID := range employees {
			txLedger.Credit(empID, typ.ID, period.ID, "initial", entitlement,
				initialKey(empID, typ.ID, period.ID),
				EntryOptions{EffectiveDate: &effective, Description: &desc}, 0)
		}

		var requests []LeaveRequest
		tx.Table("leave_requests").
			Where("leave_period_id = ? AND leave_type_id = ? AND status = 'approved' AND deleted_at IS NULL", period.ID, typ.ID).
			Order("start_date").Scan(&requests)
		for i := range requests {
			txLedger.PostUsage(&requests[i], 0)
			requestCount++
			balance := txLedger.Balance(requests[i].EmployeeID, typ.ID, period.ID)
			tx.Table("leave_requests").Where("id = ?", requests[i].ID).Update("sisa_cuti", round2(balance))
		}
		employeeCount = len(employees)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"updated_employees": employeeCount,
		"updated_requests":  requestCount,
		"leave_period_name": period.Name,
	}, nil
}

func (s *Service) NormalizePeriods(periodID int64) (map[string]any, error) {
	period := s.periods.Find(periodID)
	if period == nil {
		return nil, fmt.Errorf("Periode cuti tidak ditemukan.")
	}
	var ids []int64
	s.db.Table("leave_requests").
		Where("(start_date BETWEEN ? AND ? OR end_date BETWEEN ? AND ?) AND leave_period_id <> ? AND deleted_at IS NULL",
			period.StartDate.Str(), period.EndDate.Str(), period.StartDate.Str(), period.EndDate.Str(), period.ID).
		Pluck("id", &ids)

	if len(ids) > 0 {
		err := s.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Table("leave_requests").Where("id IN ?", ids).Update("leave_period_id", period.ID).Error; err != nil {
				return err
			}
			return tx.Table("employee_leaves").
				Where("reference_type = 'leave_request' AND reference_id IN ?", ids).
				Update("leave_period_id", period.ID).Error
		})
		if err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"updated_requests":  len(ids),
		"leave_period_name": period.Name,
	}, nil
}

// ── Internal ─────────────────────────────────────────────────────────────

func (s *Service) insertRequest(tx *gorm.DB, in RequestInput, typ *LeaveType, period *LeavePeriod, status string, approvedBy *int64, userID int64) (*LeaveRequest, error) {
	summary := s.resolver.Summarise(in.EmployeeID, in.StartDate, in.EndDate, typ)
	return s.insertRequestWithDays(tx, in, typ, period, status, approvedBy, userID,
		summary.DaysCalendar, summary.DaysWorking, summary.DaysCharged)
}

func (s *Service) insertRequestWithDays(tx *gorm.DB, in RequestInput, typ *LeaveType, period *LeavePeriod, status string, approvedBy *int64, userID int64, daysCalendar, daysWorking int, daysCharged float64) (*LeaveRequest, error) {
	noteJSON := noteBytes(in.Note)
	res := tx.Exec(`INSERT INTO leave_requests
		(uuid, employee_id, leave_type_id, leave_period_id, start_date, end_date, tanggal_transaksi,
		 days_requested, days_calendar, days_working, day_count_basis, reason, note, status,
		 approved_by, approved_at, submitted_at, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), ?, ?, NOW(), NOW())`,
		uuid(), in.EmployeeID, typ.ID, period.ID, in.StartDate, in.EndDate, in.StartDate,
		round2(daysCharged), daysCalendar, daysWorking, typ.DayCountBasis, in.Reason, noteJSON, status,
		approvedBy, approvedAtFor(status), userID, userID)
	if res.Error != nil {
		return nil, res.Error
	}
	var id int64
	tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id)
	req := &LeaveRequest{
		ID:            id,
		EmployeeID:    in.EmployeeID,
		LeaveTypeID:   typ.ID,
		LeavePeriodID: &period.ID,
		Status:        status,
		DaysRequested: round2(daysCharged),
		Reason:        in.Reason,
		Note:          noteJSON,
	}
	if d, ok := parseDate(in.StartDate); ok {
		req.StartDate = Date{Time: d}
		req.TanggalTransaksi = NDate{Time: d, Valid: true}
	}
	if d, ok := parseDate(in.EndDate); ok {
		req.EndDate = Date{Time: d}
	}
	return req, nil
}

func approvedAtFor(status string) any {
	if status == "approved" {
		return sqlNow()
	}
	return nil
}

func (s *Service) syncDays(tx *gorm.DB, req *LeaveRequest, days []dayPlan, userID int64) error {
	if err := s.clearDays(tx, req.ID); err != nil {
		return err
	}
	for _, day := range days {
		source := day.Source
		res := tx.Exec(`INSERT INTO leave_request_days
			(uuid, leave_request_id, employee_id, date, portion, is_working_day, day_source,
			 created_by, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
			uuid(), req.ID, req.EmployeeID, day.Date, round2(day.Portion), day.IsWorking, source, userID, userID)
		if res.Error != nil {
			return res.Error
		}
	}
	return nil
}

func (s *Service) clearDays(tx *gorm.DB, requestID int64) error {
	return tx.Exec("DELETE FROM leave_request_days WHERE leave_request_id = ?", requestID).Error
}

func (s *Service) settleApproval(tx *gorm.DB, req *LeaveRequest, typ *LeaveType, userID int64) error {
	ledger := NewLedger(tx)
	ledger.PostUsage(req, userID)
	if err := s.applyRoster(tx, req, typ); err != nil {
		return err
	}
	balance := ledger.Balance(req.EmployeeID, typ.ID, req.periodID())
	updates := map[string]any{"sisa_cuti": round2(balance)}
	if req.DocumentNumber == nil || *req.DocumentNumber == "" {
		docNo := s.generateDocumentNumber(tx, req, typ)
		updates["document_number"] = docNo
		req.DocumentNumber = &docNo
	}
	return tx.Table("leave_requests").Where("id = ?", req.ID).Updates(updates).Error
}

func (s *Service) applyRoster(tx *gorm.DB, req *LeaveRequest, typ *LeaveType) error {
	isLeave, isPermit := 0, 0
	if typ.isLeaveCategory() {
		isLeave = 1
	}
	if typ.isPermitCategory() {
		isPermit = 1
	}
	return tx.Exec(`UPDATE sch_employee_shift_rosters SET external_code = ?, is_leave = ?, is_permit = ?,
		leave_id = ?, updated_at = NOW() WHERE employee_id = ? AND date BETWEEN ? AND ?`,
		typ.Code, isLeave, isPermit, req.ID, req.EmployeeID, req.StartDate.Str(), req.EndDate.Str()).Error
}

func (s *Service) clearRoster(tx *gorm.DB, req *LeaveRequest) error {
	return tx.Exec(`UPDATE sch_employee_shift_rosters SET external_code = NULL, is_leave = 0, is_permit = 0,
		leave_id = NULL, updated_at = NOW() WHERE employee_id = ? AND leave_id = ?`, req.EmployeeID, req.ID).Error
}

func (s *Service) generateDocumentNumber(tx *gorm.DB, req *LeaveRequest, typ *LeaveType) string {
	var count int64
	tx.Table("leave_requests").Where("leave_period_id = ? AND document_number IS NOT NULL AND deleted_at IS NULL", req.periodID()).Count(&count)
	issued := time.Now()
	if req.ApprovedAt.Valid {
		issued = req.ApprovedAt.Time
	}
	roman := []string{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}
	month := int(issued.Month())
	code := typ.Code
	format := s.settings.String("document_number_format")
	replacer := strings.NewReplacer(
		"{n}", itoa(int(count)+1),
		"{roman}", roman[month],
		"{month}", fmt.Sprintf("%02d", month),
		"{year}", fmt.Sprintf("%d", issued.Year()),
		"{code}", code,
	)
	return replacer.Replace(format)
}

func (s *Service) assertNoOverlap(employeeID int64, startDate, endDate string, ignore *int64) []Conflict {
	q := s.db.Table("leave_requests AS lr").
		Select(`lr.id, lr.employee_id, lr.status, lr.start_date, lr.end_date, lr.days_requested, lt.name AS leave_type_name`).
		Joins("LEFT JOIN leave_types lt ON lt.id = lr.leave_type_id").
		Where("lr.employee_id = ? AND lr.status IN ? AND lr.deleted_at IS NULL", employeeID, []string{"pending", "approved"}).
		Where("lr.start_date <= ? AND lr.end_date >= ?", endDate, startDate)
	if ignore != nil {
		q = q.Where("lr.id <> ?", *ignore)
	}
	var rows []struct {
		ID            int64   `gorm:"column:id"`
		EmployeeID    int64   `gorm:"column:employee_id"`
		Status        string  `gorm:"column:status"`
		StartDate     Date    `gorm:"column:start_date"`
		EndDate       Date    `gorm:"column:end_date"`
		DaysRequested float64 `gorm:"column:days_requested"`
		LeaveTypeName *string `gorm:"column:leave_type_name"`
	}
	q.Order("lr.start_date").Scan(&rows)

	out := make([]Conflict, 0, len(rows))
	for _, r := range rows {
		label := "-"
		if r.LeaveTypeName != nil {
			label = *r.LeaveTypeName
		}
		statusLabel := map[string]string{"pending": "Menunggu persetujuan", "approved": "Sudah disetujui"}[r.Status]
		if statusLabel == "" {
			statusLabel = r.Status
		}
		out = append(out, Conflict{
			ID:            r.ID,
			EmployeeID:    r.EmployeeID,
			LeaveType:     label,
			Status:        r.Status,
			StatusLabel:   statusLabel,
			StartDate:     r.StartDate.Str(),
			EndDate:       r.EndDate.Str(),
			DaysRequested: r.DaysRequested,
			RangeLabel:    rangeLabel(r.StartDate.Str(), r.EndDate.Str()),
		})
	}
	return out
}

func rangeLabel(start, end string) string {
	if start == "" || end == "" {
		return "-"
	}
	s, _ := parseDate(start)
	e, _ := parseDate(end)
	if start == end {
		return s.Format("02/01/2006")
	}
	return s.Format("02/01/2006") + " – " + e.Format("02/01/2006")
}

func overlapMessage(conflicts []Conflict) string {
	seen := map[string]bool{}
	var labels []string
	for _, c := range conflicts {
		if !seen[c.RangeLabel] {
			seen[c.RangeLabel] = true
			labels = append(labels, c.RangeLabel)
		}
	}
	return "Tanggal " + strings.Join(labels, ", ") + " sudah dipakai pengajuan lain untuk karyawan ini. Satu hari hanya boleh satu pengajuan cuti, lintas jenis cuti."
}

func (s *Service) loadType(id int64) (*LeaveType, error) {
	var typ LeaveType
	if err := s.db.Table("leave_types").Where("id = ? AND deleted_at IS NULL", id).Take(&typ).Error; err != nil {
		return nil, err
	}
	typ.Policy = s.policyFor(typ.ID)
	return &typ, nil
}

func (s *Service) policyFor(typeID int64) *LeavePolicy {
	var policy LeavePolicy
	if err := s.db.Table("leave_policies").
		Where("leave_type_id = ? AND deleted_at IS NULL", typeID).
		Order("id").Limit(1).Take(&policy).Error; err != nil {
		return nil
	}
	return &policy
}

func (s *Service) findRequest(id int64) *LeaveRequest {
	var req LeaveRequest
	if err := s.db.Table("leave_requests").Where("id = ? AND deleted_at IS NULL", id).Take(&req).Error; err != nil {
		return nil
	}
	return &req
}

func (s *Service) hasDocuments(requestID int64) bool {
	var count int64
	s.db.Table("leave_documents").Where("leave_request_id = ? AND deleted_at IS NULL", requestID).Count(&count)
	return count > 0
}

func (s *Service) hydrateRequest(req *LeaveRequest, withRelations, withDays bool) {
	if req == nil {
		return
	}
	if typ := s.typeByID(req.LeaveTypeID); typ != nil {
		req.LeaveType = typ
	}
	if req.LeavePeriodID != nil {
		req.LeavePeriod = s.periods.Find(*req.LeavePeriodID)
	}
	if withRelations {
		on := today()
		if req.LeavePeriodID != nil {
			if p := s.periods.Find(*req.LeavePeriodID); p != nil {
				on = p.EndDate.Str()
			}
		}
		req.Employee = loadEmployee(s.db, req.EmployeeID, on)
		var docs []LeaveDocument
		s.db.Table("leave_documents").Where("leave_request_id = ? AND deleted_at IS NULL", req.ID).Order("id DESC").Scan(&docs)
		if docs == nil {
			docs = []LeaveDocument{}
		}
		req.Documents = docs
	}
	if withDays {
		var days []LeaveRequestDay
		s.db.Table("leave_request_days").Where("leave_request_id = ?", req.ID).Order("date").Scan(&days)
		if days == nil {
			days = []LeaveRequestDay{}
		}
		req.Days = days
	}
}

func (s *Service) typeByIDLite(id int64) *LeaveType {
	var typ LeaveType
	if err := s.db.Table("leave_types").Where("id = ? AND deleted_at IS NULL", id).Take(&typ).Error; err != nil {
		return nil
	}
	return &typ
}

func (s *Service) typeByID(id int64) *LeaveType {
	var typ LeaveType
	if err := s.db.Table("leave_types").Where("id = ? AND deleted_at IS NULL", id).Take(&typ).Error; err != nil {
		return nil
	}
	typ.Policy = s.policyFor(typ.ID)
	return &typ
}

func noteBytes(note any) JSONField {
	if note == nil {
		return nil
	}
	if m, ok := note.(map[string]any); ok && len(m) == 0 {
		return nil
	}
	b, err := json.Marshal(note)
	if err != nil {
		return nil
	}
	return JSONField(b)
}

func ptr[T any](v T) *T { return &v }
