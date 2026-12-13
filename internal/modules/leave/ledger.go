package leave

import (
	"database/sql"
	"strings"

	"gorm.io/gorm"
)

type EntryOptions struct {
	ReferenceType *string
	ReferenceID   *int64
	EffectiveDate *string
	ExpiresAt     *string
	Description   *string
}

type Ledger struct{ db *gorm.DB }

func NewLedger(db *gorm.DB) *Ledger { return &Ledger{db: db} }

// balanceScope keeps only quota-managed (decrement) types. Ledger rows for
// none/increment types are historical noise from before M6 and must never be
// read as a balance.
const balanceScope = `JOIN leave_types lt ON lt.id = el.leave_type_id AND lt.balance_type = 'decrement'`

func (l *Ledger) Balance(employeeID, typeID, periodID int64) float64 {
	var row struct {
		Total *float64 `gorm:"column:total"`
	}
	l.db.Table("employee_leaves el").Select("SUM(el.amount) AS total").
		Joins(balanceScope).
		Where("el.employee_id = ? AND el.leave_type_id = ? AND el.leave_period_id = ? AND el.deleted_at IS NULL",
			employeeID, typeID, periodID).Take(&row)
	if row.Total == nil {
		return 0
	}
	return *row.Total
}

func (l *Ledger) BalancesFor(employeeIDs []int64, typeID, periodID int64) map[int64]float64 {
	out := map[int64]float64{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Saldo      float64 `gorm:"column:saldo"`
	}
	l.db.Table("employee_leaves el").
		Select("el.employee_id, SUM(el.amount) AS saldo").
		Joins(balanceScope).
		Where("el.employee_id IN ? AND el.leave_type_id = ? AND el.leave_period_id = ? AND el.deleted_at IS NULL",
			employeeIDs, typeID, periodID).
		Group("el.employee_id").Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = r.Saldo
	}
	return out
}

func (l *Ledger) PendingDays(employeeID, typeID, periodID int64, except *int64) float64 {
	q := l.db.Table("leave_requests").
		Where("employee_id = ? AND leave_type_id = ? AND leave_period_id = ? AND status = ? AND deleted_at IS NULL",
			employeeID, typeID, periodID, "pending")
	if except != nil {
		q = q.Where("id <> ?", *except)
	}
	var row struct {
		Total *float64 `gorm:"column:total"`
	}
	q.Select("SUM(days_requested) AS total").Take(&row)
	if row.Total == nil {
		return 0
	}
	return *row.Total
}

func (l *Ledger) Available(employeeID, typeID, periodID int64, except *int64) float64 {
	return l.Balance(employeeID, typeID, periodID) - l.PendingDays(employeeID, typeID, periodID, except)
}

// Post writes one signed mutation. A nil entry with nil error means the
// idempotency key already exists. Any other insert error is returned so the
// caller can roll back the whole operation.
func (l *Ledger) Post(employeeID, typeID, periodID int64, txType string, amount float64, key string, opts EntryOptions, userID int64) (*EmployeeLeave, error) {
	var existingID int64
	if err := l.db.Table("employee_leaves").Select("id").Where("idempotency_key = ?", key).Take(&existingID).Error; err == nil {
		return nil, nil
	}

	effective := today()
	if opts.EffectiveDate != nil && *opts.EffectiveDate != "" {
		effective = *opts.EffectiveDate
	}
	res := l.db.Exec(`INSERT INTO employee_leaves
		(uuid, employee_id, leave_type_id, leave_period_id, transaction_type, amount, idempotency_key,
		 reference_type, reference_id, effective_date, expires_at, description,
		 created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuid(), employeeID, typeID, periodID, txType, round2(amount), key,
		opts.ReferenceType, opts.ReferenceID, effective, opts.ExpiresAt, opts.Description,
		nullableUserID(userID), nullableUserID(userID))
	if res.Error != nil {
		if isDuplicate(res.Error) {
			// Unique key race — the other writer already recorded it.
			return nil, nil
		}
		return nil, res.Error
	}

	var entry EmployeeLeave
	if err := l.db.Table("employee_leaves").Where("idempotency_key = ?", key).Take(&entry).Error; err != nil {
		return nil, err
	}
	after := l.BalanceForType(employeeID, typeID, periodID)
	if err := l.db.Table("employee_leaves").Where("id = ?", entry.ID).Update("amount_after", round2(after)).Error; err != nil {
		return nil, err
	}
	entry.AmountAfter = &after
	entry.Amount = round2(amount)
	return &entry, nil
}

func (l *Ledger) Credit(employeeID, typeID, periodID int64, txType string, amount float64, key string, opts EntryOptions, userID int64) (*EmployeeLeave, error) {
	if amount < 0 {
		amount = -amount
	}
	return l.Post(employeeID, typeID, periodID, txType, amount, key, opts, userID)
}

func (l *Ledger) Debit(employeeID, typeID, periodID int64, txType string, amount float64, key string, opts EntryOptions, userID int64) (*EmployeeLeave, error) {
	if amount < 0 {
		amount = -amount
	}
	return l.Post(employeeID, typeID, periodID, txType, -amount, key, opts, userID)
}

// usageAmount returns the signed ledger amount for an approved request and
// whether the type records usage at all. Decrement types consume quota
// (negative); increment types accumulate usage history (positive); none types
// do not write a ledger row.
func usageAmount(balanceType string, days float64) (float64, bool) {
	if days <= 0 {
		return 0, false
	}
	switch balanceType {
	case "decrement":
		return -days, true
	case "increment":
		return days, true
	default:
		return 0, false
	}
}

func reverseUsageAmount(balanceType string, days float64) (float64, bool) {
	if days <= 0 {
		return 0, false
	}
	switch balanceType {
	case "decrement":
		return days, true
	case "increment":
		return -days, true
	default:
		return 0, false
	}
}

func usageTypeLabel(balanceType string) string {
	if balanceType == "increment" {
		return "Akumulasi Pemakaian"
	}
	return "Pemakaian Cuti"
}

// PostUsage writes the ledger entry for one approved request. Decrement types
// are debited; increment types are credited so their history accumulates.
func (l *Ledger) PostUsage(req *LeaveRequest, typ *LeaveType, userID int64) (*EmployeeLeave, error) {
	if typ == nil || req.DaysRequested <= 0 || req.LeavePeriodID == nil {
		return nil, nil
	}
	amount, apply := usageAmount(typ.BalanceType, req.DaysRequested)
	if !apply {
		return nil, nil
	}
	refType := "leave_request"
	refID := req.ID
	effective := req.StartDate.Str()
	desc := "Pemakaian cuti #" + itoa(int(req.ID))
	if typ.BalanceType == "increment" {
		desc = "Akumulasi pemakaian cuti #" + itoa(int(req.ID))
	}
	return l.Post(req.EmployeeID, req.LeaveTypeID, *req.LeavePeriodID, "usage", amount,
		usageKey(req.ID), EntryOptions{ReferenceType: &refType, ReferenceID: &refID, EffectiveDate: &effective, Description: &desc}, userID)
}

// ReverseUsage reverses the ledger entry of a cancelled approved request.
// Types that never wrote a usage entry are not reversed.
func (l *Ledger) ReverseUsage(req *LeaveRequest, typ *LeaveType, userID int64) (*EmployeeLeave, error) {
	if typ == nil || req.DaysRequested <= 0 || req.LeavePeriodID == nil {
		return nil, nil
	}
	// A request without a matching usage row must not create a credit. This
	// covers legacy approvals made before the increment writer existed.
	if !l.HasUsage(req.ID) {
		return nil, nil
	}
	amount, apply := reverseUsageAmount(typ.BalanceType, req.DaysRequested)
	if !apply {
		return nil, nil
	}
	refType := "leave_request"
	refID := req.ID
	effective := today()
	desc := "Pembatalan pemakaian cuti #" + itoa(int(req.ID))
	return l.Post(req.EmployeeID, req.LeaveTypeID, *req.LeavePeriodID, "adjustment", amount,
		usageReversalKey(req.ID), EntryOptions{ReferenceType: &refType, ReferenceID: &refID, EffectiveDate: &effective, Description: &desc}, userID)
}

// BalanceForType returns the meaningful running total for a type: decrement
// types use Balance (quota remaining), increment types use Accumulated
// (history total), and none types have no balance.
func (l *Ledger) BalanceForType(employeeID, typeID, periodID int64) float64 {
	var balanceType string
	l.db.Table("leave_types").Select("balance_type").Where("id = ?", typeID).Scan(&balanceType)
	switch balanceType {
	case "increment":
		return l.Accumulated(employeeID, typeID, periodID)
	case "decrement":
		return l.Balance(employeeID, typeID, periodID)
	default:
		return 0
	}
}

// Accumulated returns the total accumulation of an increment type. It is the
// counterpart of Balance for types whose ledger grows with approved requests.
func (l *Ledger) Accumulated(employeeID, typeID, periodID int64) float64 {
	var row struct {
		Total *float64 `gorm:"column:total"`
	}
	l.db.Table("employee_leaves el").Select("SUM(el.amount) AS total").
		Where("el.employee_id = ? AND el.leave_type_id = ? AND el.leave_period_id = ? AND el.deleted_at IS NULL",
			employeeID, typeID, periodID).Take(&row)
	if row.Total == nil {
		return 0
	}
	return *row.Total
}

// History returns a employee's mutation list (limit 200), enriched with names.
func (l *Ledger) History(employeeID int64, typeID, periodID *int64) []map[string]any {
	q := l.db.Table("employee_leaves AS el").
		Select(`el.id, el.uuid, el.employee_id, el.leave_type_id, el.leave_period_id, el.reference_id,
			el.amount_after, el.effective_date, el.expires_at, el.transaction_type, el.amount,
			el.idempotency_key, el.reference_type, el.description,
			el.created_at, el.updated_at, el.deleted_at, el.created_by, el.updated_by,
			lt.name AS leave_type_name, lt.balance_type AS balance_type, lp.name AS leave_period_name`).
		Joins("LEFT JOIN leave_types lt ON lt.id = el.leave_type_id AND lt.deleted_at IS NULL").
		Joins("LEFT JOIN leave_periods lp ON lp.id = el.leave_period_id AND lp.deleted_at IS NULL").
		Where("el.employee_id = ? AND el.deleted_at IS NULL", employeeID)
	if typeID != nil {
		q = q.Where("el.leave_type_id = ?", *typeID)
	}
	if periodID != nil {
		q = q.Where("el.leave_period_id = ?", *periodID)
	}
	var rows []struct {
		ID              int64    `gorm:"column:id"`
		AmountAfter     *float64 `gorm:"column:amount_after"`
		EffectiveDate   NDate    `gorm:"column:effective_date"`
		ExpiresAt       NDate    `gorm:"column:expires_at"`
		TransactionType string   `gorm:"column:transaction_type"`
		Amount          float64  `gorm:"column:amount"`
		ReferenceID     *int64   `gorm:"column:reference_id"`
		Description     *string  `gorm:"column:description"`
		LeaveTypeName   *string  `gorm:"column:leave_type_name"`
		BalanceType     string   `gorm:"column:balance_type"`
		LeavePeriodName *string  `gorm:"column:leave_period_name"`
	}
	q.Order("el.effective_date DESC, el.id DESC").Limit(200).Scan(&rows)

	out := make([]map[string]any, 0, len(rows))
	labels := map[string]string{
		"initial": "Saldo Awal", "accrual": "Penambahan Jatah", "carry_forward": "Bawaan Periode Sebelumnya",
		"usage": "Pemakaian Cuti", "adjustment": "Koreksi Manual", "expiry": "Penghangusan / Kedaluwarsa", "encashment": "DiUangkan",
	}
	for _, r := range rows {
		label := labels[r.TransactionType]
		if r.TransactionType == "usage" {
			label = usageTypeLabel(r.BalanceType)
		}
		if label == "" {
			label = r.TransactionType
		}
		var date any
		if r.EffectiveDate.Valid {
			date = r.EffectiveDate.Str()
		}
		var amountAfter any
		if r.AmountAfter != nil {
			amountAfter = round2(*r.AmountAfter)
		}
		var expires any
		if r.ExpiresAt.Valid {
			expires = r.ExpiresAt.Str()
		}
		out = append(out, map[string]any{
			"id":                r.ID,
			"date":              date,
			"transaction_type":  r.TransactionType,
			"type_label":        label,
			"amount":            round2(r.Amount),
			"amount_after":      amountAfter,
			"leave_type_name":   r.LeaveTypeName,
			"leave_period_name": r.LeavePeriodName,
			"description":       r.Description,
			"expires_at":        expires,
			"reference_id":      r.ReferenceID,
		})
	}
	return out
}

func (l *Ledger) HasUsage(requestID int64) bool {
	var id int64
	return l.db.Table("employee_leaves").Select("id").
		Where("idempotency_key = ? AND deleted_at IS NULL", usageKey(requestID)).Take(&id).Error == nil
}

// ── Idempotency keys ─────────────────────────────────────────────────────

func usageKey(requestID int64) string {
	return "usage:leave_request:" + itoa(int(requestID))
}
func usageReversalKey(requestID int64) string {
	return "usage-reversal:leave_request:" + itoa(int(requestID))
}
func accrualKey(employeeID, typeID, periodID int64, source string) string {
	if source == "" {
		source = "generate"
	}
	return "accrual:" + source + ":" + itoa(int(employeeID)) + ":" + itoa(int(typeID)) + ":" + itoa(int(periodID))
}
func carryForwardKey(employeeID, typeID, toPeriodID int64) string {
	return "carry_forward:" + itoa(int(employeeID)) + ":" + itoa(int(typeID)) + ":" + itoa(int(toPeriodID))
}
func expiryKey(employeeID, typeID, periodID int64, reason string) string {
	if reason == "" {
		reason = "period_close"
	}
	return "expiry:" + reason + ":" + itoa(int(employeeID)) + ":" + itoa(int(typeID)) + ":" + itoa(int(periodID))
}
func carryForwardExpiryKey(entryID, employeeID, typeID, periodID int64) string {
	return "expiry:carry_forward:" + itoa(int(entryID)) + ":" + itoa(int(employeeID)) + ":" + itoa(int(typeID)) + ":" + itoa(int(periodID))
}
func adjustmentKey(employeeID, typeID, periodID int64, token string) string {
	return "adjustment:" + itoa(int(employeeID)) + ":" + itoa(int(typeID)) + ":" + itoa(int(periodID)) + ":" + token
}

func isDuplicate(err error) bool {
	return err != nil && (strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(err.Error(), "1062"))
}

var _ = sql.ErrNoRows
