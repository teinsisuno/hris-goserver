package leave

import (
	"fmt"

	"gorm.io/gorm"
)

type PeriodService struct {
	db       *gorm.DB
	settings *LeaveSettings
	ledger   *Ledger
}

func NewPeriodService(db *gorm.DB, settings *LeaveSettings, ledger *Ledger) *PeriodService {
	return &PeriodService{db: db, settings: settings, ledger: ledger}
}

func (p *PeriodService) Active() *LeavePeriod {
	var period LeavePeriod
	err := p.db.Table("leave_periods").
		Where("status = ? AND deleted_at IS NULL", "active").
		Order("start_date DESC").Limit(1).Take(&period).Error
	if err != nil {
		return nil
	}
	return &period
}

func (p *PeriodService) Find(id int64) *LeavePeriod {
	var period LeavePeriod
	if err := p.db.Table("leave_periods").Where("id = ? AND deleted_at IS NULL", id).Take(&period).Error; err != nil {
		return nil
	}
	return &period
}

func (p *PeriodService) Resolve(id *int64) (*LeavePeriod, error) {
	if id != nil {
		period := p.Find(*id)
		if period == nil {
			return nil, fmt.Errorf("Periode cuti tidak ditemukan.")
		}
		if period.isClosed() {
			return nil, fmt.Errorf("Periode \"%s\" sudah ditutup dan tidak bisa menerima pengajuan.", period.Name)
		}
		return period, nil
	}
	period := p.Active()
	if period == nil {
		return nil, fmt.Errorf("Tidak ada periode cuti yang aktif. Buat periodenya lebih dulu di halaman Generate Cuti Tahunan.")
	}
	if period.isClosed() {
		return nil, fmt.Errorf("Periode \"%s\" sudah ditutup dan tidak bisa menerima pengajuan.", period.Name)
	}
	return period, nil
}

// Activate makes one period active. It refuses to silently close another
// active period: that would bypass Close and its carry/expiry step.
func (p *PeriodService) Activate(period *LeavePeriod, userID int64) error {
	var other int64
	if err := p.db.Table("leave_periods").
		Where("id <> ? AND status = ? AND deleted_at IS NULL", period.ID, "active").
		Count(&other).Error; err != nil {
		return err
	}
	if other > 0 {
		return fmt.Errorf("Masih ada periode aktif lain. Tutup periode itu lewat Rekap Cuti sebelum mengaktifkan periode ini.")
	}
	return p.db.Table("leave_periods").Where("id = ?", period.ID).
		Updates(map[string]any{"status": "active", "updated_by": userID}).Error
}

type closePlan struct {
	carry  float64
	expiry float64
}

// planClose decides how one employee/type balance is handled at period close.
// A negative balance is carried as debt (negative carry) and never debited a
// second time. When automatic carry is off, the balance is left untouched for
// HR to handle manually.
func planClose(balance, allowance float64, autoCarry bool) closePlan {
	if balance < 0 {
		return closePlan{carry: round2(balance)}
	}
	if !autoCarry {
		return closePlan{}
	}
	if allowance < 0 {
		allowance = 0
	}
	if allowance > balance {
		allowance = balance
	}
	return closePlan{carry: round2(allowance), expiry: round2(balance - allowance)}
}

// Close expires leftovers and carries forward what policies allow.
func (p *PeriodService) Close(period *LeavePeriod, userID int64) (map[string]any, error) {
	var next *LeavePeriod
	if period.IsCarryForward {
		var np LeavePeriod
		if err := p.db.Table("leave_periods").
			Where("start_date > ? AND status <> ? AND deleted_at IS NULL", period.EndDate.Str(), "closed").
			Order("start_date ASC").Limit(1).Take(&np).Error; err == nil {
			next = &np
		}
	}
	autoCarry := p.settings.Bool("auto_carry_forward_on_close")

	carried, expired, employees, negativeCarried, negativeHeld := 0, 0, 0, 0, 0

	err := p.db.Transaction(func(tx *gorm.DB) error {
		txLedger := NewLedger(tx)

		var rows []struct {
			EmployeeID  int64   `gorm:"column:employee_id"`
			LeaveTypeID int64   `gorm:"column:leave_type_id"`
			Saldo       float64 `gorm:"column:saldo"`
		}
		if err := tx.Table("employee_leaves el").
			Select("el.employee_id, el.leave_type_id, SUM(el.amount) AS saldo").
			Joins(balanceScope).
			Where("el.leave_period_id = ? AND el.deleted_at IS NULL", period.ID).
			Group("el.employee_id, el.leave_type_id").
			Having("SUM(el.amount) <> 0").Scan(&rows).Error; err != nil {
			return err
		}

		policies := p.policiesByType(tx)

		for _, row := range rows {
			balance := round2(row.Saldo)
			if balance == 0 {
				continue
			}
			employees++

			allowance := 0.0
			policy := policies[row.LeaveTypeID]
			if balance > 0 && next != nil && autoCarry && policy != nil {
				allowance = round2(policy.carryForwardAllowance(balance))
			}

			plan := planClose(balance, allowance, autoCarry)
			if plan.carry > 0 && next != nil {
				effective := next.StartDate.Str()
				var expiresAt *string
				if policy != nil && policy.CarryForwardExpiryMonths != nil && *policy.CarryForwardExpiryMonths > 0 {
					e := addMonths(next.StartDate.Time, int(*policy.CarryForwardExpiryMonths)).Format("2006-01-02")
					expiresAt = &e
				}
				desc := "Bawaan sisa dari periode " + period.Name
				if _, err := txLedger.Credit(row.EmployeeID, row.LeaveTypeID, next.ID, "carry_forward", plan.carry,
					carryForwardKey(row.EmployeeID, row.LeaveTypeID, next.ID),
					EntryOptions{EffectiveDate: &effective, ExpiresAt: expiresAt, Description: &desc}, userID); err != nil {
					return err
				}
				carried++
			}
			if plan.carry < 0 {
				if next != nil {
					effective := next.StartDate.Str()
					desc := "Saldo minus dibawa dari periode " + period.Name
					if _, err := txLedger.Post(row.EmployeeID, row.LeaveTypeID, next.ID, "carry_forward", plan.carry,
						carryForwardKey(row.EmployeeID, row.LeaveTypeID, next.ID),
						EntryOptions{EffectiveDate: &effective, Description: &desc}, userID); err != nil {
						return err
					}
					negativeCarried++
				} else {
					negativeHeld++
				}
			}

			if plan.expiry > 0 {
				effective := period.EndDate.Str()
				desc := "Penghangusan sisa akhir periode " + period.Name
				if _, err := txLedger.Debit(row.EmployeeID, row.LeaveTypeID, period.ID, "expiry", plan.expiry,
					expiryKey(row.EmployeeID, row.LeaveTypeID, period.ID, "period_close"),
					EntryOptions{EffectiveDate: &effective, Description: &desc}, userID); err != nil {
					return err
				}
				expired++
			}
		}

		nextName := " (tidak ada periode berikutnya)"
		if next != nil {
			nextName = ", tujuan carry forward: " + next.Name
		}
		notes := fmt.Sprintf("Ditutup: %d karyawan×jenis dibawa, %d dihanguskan, %d saldo minus dibawa, %d saldo minus ditahan%s.",
			carried, expired, negativeCarried, negativeHeld, nextName)
		if !autoCarry {
			notes += " Carry otomatis mati; sisa positif dibiarkan untuk aksi manual."
		}

		return tx.Table("leave_periods").Where("id = ?", period.ID).Updates(map[string]any{
			"status": "closed", "closed_at": sqlNow(), "closed_by": userID, "recap_notes": notes,
		}).Error
	})
	if err != nil {
		return nil, err
	}

	var nextName any
	var nextID any
	if next != nil {
		nextName = next.Name
		nextID = next.ID
	}
	return map[string]any{
		"carried":          carried,
		"expired":          expired,
		"employees":        employees,
		"negative_carried": negativeCarried,
		"negative_held":    negativeHeld,
		"next_period":      nextName,
		"next_period_id":   nextID,
	}, nil
}

// CarryForward moves the remaining balance of one period into the next one
// according to each policy's allowance. It is the manual path used when
// automatic carry on close is disabled. The idempotency key makes it safe to
// run twice.
func (p *PeriodService) CarryForward(period *LeavePeriod, userID int64) (map[string]any, error) {
	var next LeavePeriod
	if err := p.db.Table("leave_periods").
		Where("start_date > ? AND status <> ? AND deleted_at IS NULL", period.EndDate.Str(), "closed").
		Order("start_date ASC").Limit(1).Take(&next).Error; err != nil {
		return nil, fmt.Errorf("Tidak ada periode berikutnya yang masih terbuka untuk carry forward.")
	}

	carried, skipped, negative := 0, 0, 0
	err := p.db.Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			EmployeeID  int64   `gorm:"column:employee_id"`
			LeaveTypeID int64   `gorm:"column:leave_type_id"`
			Saldo       float64 `gorm:"column:saldo"`
		}
		if err := tx.Table("employee_leaves el").
			Select("el.employee_id, el.leave_type_id, SUM(el.amount) AS saldo").
			Joins(balanceScope).
			Where("el.leave_period_id = ? AND el.deleted_at IS NULL", period.ID).
			Group("el.employee_id, el.leave_type_id").
			Having("SUM(el.amount) <> 0").Scan(&rows).Error; err != nil {
			return err
		}
		policies := p.policiesByType(tx)
		txLedger := NewLedger(tx)
		for _, row := range rows {
			balance := round2(row.Saldo)
			if balance == 0 {
				continue
			}
			policy := policies[row.LeaveTypeID]
			if balance > 0 {
				allowance := 0.0
				if policy != nil {
					allowance = round2(policy.carryForwardAllowance(balance))
				}
				if allowance <= 0 {
					skipped++
					continue
				}
				effective := next.StartDate.Str()
				desc := "Bawaan manual dari periode " + period.Name
				entry, err := txLedger.Credit(row.EmployeeID, row.LeaveTypeID, next.ID, "carry_forward", allowance,
					carryForwardKey(row.EmployeeID, row.LeaveTypeID, next.ID),
					EntryOptions{EffectiveDate: &effective, Description: &desc}, userID)
				if err != nil {
					return err
				}
				if entry != nil {
					carried++
				}
				continue
			}
			effective := next.StartDate.Str()
			desc := "Saldo minus dibawa dari periode " + period.Name
			entry, err := txLedger.Post(row.EmployeeID, row.LeaveTypeID, next.ID, "carry_forward", balance,
				carryForwardKey(row.EmployeeID, row.LeaveTypeID, next.ID),
				EntryOptions{EffectiveDate: &effective, Description: &desc}, userID)
			if err != nil {
				return err
			}
			if entry != nil {
				negative++
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"carried":        carried,
		"skipped":        skipped,
		"negative":       negative,
		"next_period":    next.Name,
		"next_period_id": next.ID,
	}, nil
}

func (p *PeriodService) policiesByType(tx *gorm.DB) map[int64]*LeavePolicy {
	out := map[int64]*LeavePolicy{}
	var rows []LeavePolicy
	tx.Table("leave_policies").Where("deleted_at IS NULL").Order("id").Scan(&rows)
	for i := range rows {
		pol := rows[i]
		if _, seen := out[pol.LeaveTypeID]; !seen {
			out[pol.LeaveTypeID] = &pol
		}
	}
	return out
}

// expireAmount returns how much of one carry-forward entry is still unused.
// Usage is assumed FIFO: carry is consumed before fresh accrual, so the
// amount consumed since the carry must be subtracted before expiring.
func expireAmount(entryAmount, consumed, balance float64) float64 {
	remaining := entryAmount - consumed
	if remaining <= 0 || balance <= 0 {
		return 0
	}
	if remaining > balance {
		remaining = balance
	}
	return round2(remaining)
}

// ExpireStaleCarryForward debits only the remaining (not yet consumed) portion
// of each expired carry-forward entry — never fresh accrual or the whole period
// balance.
func (p *PeriodService) ExpireStaleCarryForward(userID int64) (map[string]any, error) {
	todayStr := today()
	var entries []EmployeeLeave
	if err := p.db.Table("employee_leaves el").
		Select("el.*").
		Joins(balanceScope).
		Where("el.transaction_type = ? AND el.expires_at IS NOT NULL AND el.expires_at < ? AND el.deleted_at IS NULL",
			"carry_forward", todayStr).Scan(&entries).Error; err != nil {
		return nil, err
	}

	count := 0
	days := 0.0
	for _, entry := range entries {
		balance := p.ledger.Balance(entry.EmployeeID, entry.LeaveTypeID, entry.LeavePeriodID)
		if balance <= 0 {
			continue
		}
		cutoff := entry.EffectiveDate.Str()
		var consumed struct {
			Total *float64 `gorm:"column:total"`
		}
		if err := p.db.Table("employee_leaves").
			Select("COALESCE(SUM(-amount),0) AS total").
			Where(`employee_id = ? AND leave_type_id = ? AND leave_period_id = ? AND deleted_at IS NULL
				AND id <> ? AND amount < 0 AND transaction_type IN ('usage','adjustment')
				AND (effective_date IS NULL OR effective_date >= ?)`,
				entry.EmployeeID, entry.LeaveTypeID, entry.LeavePeriodID, entry.ID, cutoff).
			Take(&consumed).Error; err != nil {
			return nil, err
		}
		used := 0.0
		if consumed.Total != nil {
			used = *consumed.Total
		}
		sisa := expireAmount(entry.Amount, used, balance)
		if sisa <= 0 {
			continue
		}
		desc := "Bawaan kedaluwarsa " + entry.ExpiresAt.Str()
		posted, err := p.ledger.Debit(entry.EmployeeID, entry.LeaveTypeID, entry.LeavePeriodID, "expiry", sisa,
			carryForwardExpiryKey(entry.ID, entry.EmployeeID, entry.LeaveTypeID, entry.LeavePeriodID),
			EntryOptions{EffectiveDate: &todayStr, Description: &desc}, userID)
		if err != nil {
			return nil, err
		}
		if posted != nil {
			count++
			days += sisa
		}
	}
	return map[string]any{"expired": count, "days": round2(days)}, nil
}

func periodPayload(p *LeavePeriod) map[string]any {
	if p == nil {
		return nil
	}
	return map[string]any{
		"id":               p.ID,
		"name":             p.Name,
		"start_date":       p.StartDate.Str(),
		"end_date":         p.EndDate.Str(),
		"status":           p.Status,
		"is_carry_forward": p.IsCarryForward,
		"is_generated":     p.IsGenerated,
	}
}
