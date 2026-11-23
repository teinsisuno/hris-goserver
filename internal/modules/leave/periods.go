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

func (p *PeriodService) Activate(period *LeavePeriod, userID int64) error {
	return p.db.Transaction(func(tx *gorm.DB) error {
		tx.Table("leave_periods").
			Where("id <> ? AND status = ? AND deleted_at IS NULL", period.ID, "active").
			Updates(map[string]any{"status": "closed", "closed_at": sqlNow(), "closed_by": userID, "updated_by": userID})
		return tx.Table("leave_periods").Where("id = ?", period.ID).
			Updates(map[string]any{"status": "active", "updated_by": userID}).Error
	})
}

// Close expires leftovers and carries forward what policies allow.
func (p *PeriodService) Close(period *LeavePeriod, userID int64) (map[string]any, error) {
	var next *LeavePeriod
	if period.IsCarryForward {
		var np LeavePeriod
		if err := p.db.Table("leave_periods").
			Where("start_date > ? AND deleted_at IS NULL", period.StartDate.Str()).
			Order("start_date ASC").Limit(1).Take(&np).Error; err == nil {
			next = &np
		}
	}
	autoCarry := p.settings.Bool("auto_carry_forward_on_close")

	carried, expired, employees := 0, 0, 0

	err := p.db.Transaction(func(tx *gorm.DB) error {
		txLedger := NewLedger(tx)

		var rows []struct {
			EmployeeID  int64   `gorm:"column:employee_id"`
			LeaveTypeID int64   `gorm:"column:leave_type_id"`
			Saldo       float64 `gorm:"column:saldo"`
		}
		tx.Table("employee_leaves").
			Select("employee_id, leave_type_id, SUM(amount) AS saldo").
			Where("leave_period_id = ? AND deleted_at IS NULL", period.ID).
			Group("employee_id, leave_type_id").
			Having("SUM(amount) <> 0").Scan(&rows)

		types := map[int64]*LeaveType{}
		var typeRows []LeaveType
		tx.Table("leave_types").Where("deleted_at IS NULL").Scan(&typeRows)
		for i := range typeRows {
			t := typeRows[i]
			types[t.ID] = &t
		}
		policies := p.policiesByType(tx)

		for _, row := range rows {
			balance := round2(row.Saldo)
			if balance == 0 {
				continue
			}
			employees++

			allowance := 0.0
			var policy *LeavePolicy
			if t, ok := types[row.LeaveTypeID]; ok {
				policy = policies[t.ID]
			}
			if balance > 0 && next != nil && autoCarry && policy != nil {
				allowance = round2(policy.carryForwardAllowance(balance))
			}

			if allowance > 0 {
				effective := next.StartDate.Str()
				var expiresAt *string
				if policy.CarryForwardExpiryMonths != nil && *policy.CarryForwardExpiryMonths > 0 {
					e := addMonths(next.StartDate.Time, int(*policy.CarryForwardExpiryMonths)).Format("2006-01-02")
					expiresAt = &e
				}
				desc := "Bawaan sisa dari periode " + period.Name
				txLedger.Credit(row.EmployeeID, row.LeaveTypeID, next.ID, "carry_forward", allowance,
					carryForwardKey(row.EmployeeID, row.LeaveTypeID, next.ID),
					EntryOptions{EffectiveDate: &effective, ExpiresAt: expiresAt, Description: &desc}, userID)
				carried++
			}

			remainder := round2(balance - allowance)
			if remainder != 0 {
				effective := period.EndDate.Str()
				desc := "Penghangusan sisa akhir periode " + period.Name
				txLedger.Debit(row.EmployeeID, row.LeaveTypeID, period.ID, "expiry", remainder,
					expiryKey(row.EmployeeID, row.LeaveTypeID, period.ID, "period_close"),
					EntryOptions{EffectiveDate: &effective, Description: &desc}, userID)
				expired++
			}
		}

		nextName := ""
		if next != nil {
			nextName = ", tujuan carry forward: " + next.Name
		} else {
			nextName = " (tidak ada periode berikutnya)"
		}
		notes := fmt.Sprintf("Ditutup: %d karyawan×jenis dibawa, %d dihanguskan%s.", carried, expired, nextName)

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
		"carried":        carried,
		"expired":        expired,
		"employees":      employees,
		"next_period":    nextName,
		"next_period_id": nextID,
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

// ExpireStaleCarryForward debits only the remaining (not yet consumed) portion
// of each expired carry-forward entry — never the whole period balance.
func (p *PeriodService) ExpireStaleCarryForward(userID int64) map[string]any {
	todayStr := today()
	var entries []EmployeeLeave
	p.db.Table("employee_leaves").
		Where("transaction_type = ? AND expires_at IS NOT NULL AND expires_at < ? AND deleted_at IS NULL",
			"carry_forward", todayStr).Scan(&entries)

	count := 0
	days := 0.0
	for _, entry := range entries {
		balance := p.ledger.Balance(entry.EmployeeID, entry.LeaveTypeID, entry.LeavePeriodID)
		if balance <= 0 {
			continue
		}
		sisa := balance
		if entry.Amount > 0 && sisa > entry.Amount {
			sisa = entry.Amount
		}
		desc := "Bawaan kedaluwarsa " + entry.ExpiresAt.Str()
		posted := p.ledger.Debit(entry.EmployeeID, entry.LeaveTypeID, entry.LeavePeriodID, "expiry", sisa,
			carryForwardExpiryKey(entry.EmployeeID, entry.LeaveTypeID, entry.LeavePeriodID),
			EntryOptions{EffectiveDate: &todayStr, Description: &desc}, userID)
		if posted != nil {
			count++
			days += sisa
		}
	}
	return map[string]any{"expired": count, "days": round2(days)}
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
