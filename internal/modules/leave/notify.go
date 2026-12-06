package leave

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"hris/internal/auth"
	"hris/internal/core"
)

// tenureAnniversaryNotificationType follows the Laravel notification class
// naming so the desktop client and the old bell payload keep working.
const tenureAnniversaryNotificationType = `App\Notifications\LeaveTenureAnniversaryNotification`

var anniversaryNotifierOnce sync.Once

// startAnniversaryNotifier runs the due-anniversary scan once per day. The
// desktop app shows these rows as Windows notifications, so they must exist
// even when HR never opens the Generate page.
func startAnniversaryNotifier(d *core.Deps) {
	if os.Getenv("HRIS_DISABLE_BACKGROUND_JOBS") != "" {
		return
	}
	anniversaryNotifierOnce.Do(func() {
		go func() {
			h := newHandler(d)
			runDailyLeaveJobs(h)

			for {
				now := time.Now()
				next := time.Date(now.Year(), now.Month(), now.Day(), 8, 15, 0, 0, now.Location())
				if !next.After(now) {
					next = next.AddDate(0, 0, 1)
				}
				time.Sleep(time.Until(next))
				runDailyLeaveJobs(h)
			}
		}()
	})
}

// runDailyLeaveJobs runs the once-a-day leave housekeeping: anniversary
// notifications and carry-forward expiry.
func runDailyLeaveJobs(h *handler) {
	h.notifyAnniversaries()
	_, _ = h.periods().ExpireStaleCarryForward(0)
}

// notifyAnniversaries scans every active period and quota policy. Called by the
// daily scheduler and after a manual generate.
func (h *handler) notifyAnniversaries() int {
	var periods []LeavePeriod
	if err := h.db().Table("leave_periods").
		Where("status = ? AND deleted_at IS NULL", "active").
		Find(&periods).Error; err != nil {
		return 0
	}

	total := 0
	for i := range periods {
		var policies []LeavePolicy
		if err := h.db().Table("leave_policies").
			Where("is_active = 1 AND deleted_at IS NULL AND min_service_months > 0 AND entitlement_days > 0").
			Find(&policies).Error; err != nil {
			continue
		}
		for j := range policies {
			total += h.accrual().NotifyAnniversaries(&periods[i], &policies[j], nil)
		}
	}
	return total
}

// NotifyAnniversaries writes one bell notification per recipient for the
// employees whose anniversary is due and who still have no quota entry. The
// deterministic notification id makes repeated scans safe across restarts and
// multiple instances.
func (a *AccrualService) NotifyAnniversaries(period *LeavePeriod, policy *LeavePolicy, workBaseID *int64) int {
	anniversaries := a.Anniversaries(period, policy, workBaseID)
	due := make([]Anniversary, 0, len(anniversaries))
	for _, an := range anniversaries {
		if an.Due {
			due = append(due, an)
		}
	}
	if len(due) == 0 {
		return 0
	}

	recipients := a.anniversaryRecipients()
	if len(recipients) == 0 {
		return 0
	}

	signature := anniversarySignature(period.ID, policy.ID, workBaseID, due)
	payload, err := json.Marshal(anniversaryPayload(period, policy, workBaseID, due, signature))
	if err != nil {
		return 0
	}

	created := 0
	for _, userID := range recipients {
		id := notificationID(signature, userID)
		res := a.db.Exec(`INSERT IGNORE INTO notifications
			(id, type, notifiable_type, notifiable_id, data, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, NOW(), NOW())`,
			id, tenureAnniversaryNotificationType, auth.UserModelType, userID, string(payload))
		if res.Error == nil && res.RowsAffected > 0 {
			created++
		}
	}
	return created
}

func (a *AccrualService) anniversaryRecipients() []int64 {
	var ids []int64
	a.db.Raw(`SELECT DISTINCT u.id FROM users u
		WHERE u.deleted_at IS NULL AND u.is_active = 1 AND (
			EXISTS (SELECT 1 FROM model_has_permissions mp
				JOIN permissions p ON p.id = mp.permission_id
				WHERE mp.model_type = ? AND mp.model_id = u.id AND p.name = ?)
			OR EXISTS (SELECT 1 FROM roles r
				JOIN model_has_roles mr ON mr.role_id = r.id
				JOIN role_has_permissions rp ON rp.role_id = r.id
				JOIN permissions p ON p.id = rp.permission_id
				WHERE mr.model_type = ? AND mr.model_id = u.id AND p.name = ?)
		)`, auth.UserModelType, "generate leave quota", auth.UserModelType, "generate leave quota").Scan(&ids)
	return ids
}

func anniversaryPayload(period *LeavePeriod, policy *LeavePolicy, workBaseID *int64, due []Anniversary, signature string) map[string]any {
	names := make([]string, 0, len(due))
	ids := make([]int64, 0, len(due))
	earliest := due[0].EligibleDate
	for _, an := range due {
		names = append(names, an.Name)
		ids = append(ids, an.EmployeeID)
		if an.EligibleDate < earliest {
			earliest = an.EligibleDate
		}
	}

	shown := names
	if len(shown) > 5 {
		shown = append(append([]string{}, shown[:5]...), fmt.Sprintf("dan %d lainnya", len(names)-5))
	}
	message := fmt.Sprintf("%d karyawan genap memenuhi masa kerja pada periode \"%s\" dan belum mendapat kuota: %s. Buka Generate Cuti Tahunan untuk menyemai kuota mereka.",
		len(due), period.Name, strings.Join(shown, ", "))

	return map[string]any{
		"title":             "Kuota Cuti Tahunan Menunggu Generate",
		"message":           message,
		"body":              message,
		"url":               "/admin/leave/generate",
		"leave_period_id":   period.ID,
		"leave_period_name": period.Name,
		"leave_policy_id":   policy.ID,
		"leave_policy_name": policy.Name,
		"work_base_id":      workBaseID,
		"employee_count":    len(due),
		"employee_ids":      ids,
		"employee_names":    names,
		"eligible_from":     earliest,
		"signature":         signature,
	}
}

func anniversarySignature(periodID, policyID int64, workBaseID *int64, due []Anniversary) string {
	keys := make([]string, 0, len(due))
	for _, an := range due {
		keys = append(keys, fmt.Sprintf("%d:%s", an.EmployeeID, an.EligibleDate))
	}
	sort.Strings(keys)

	wb := "all"
	if workBaseID != nil {
		wb = itoa(int(*workBaseID))
	}
	raw := fmt.Sprintf("%d|%d|%s|%s", periodID, policyID, wb, strings.Join(keys, ","))
	sum := sha1.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// notificationID derives a stable UUID from the notification signature and the
// recipient, so INSERT IGNORE is itself the idempotency guard.
func notificationID(signature string, userID int64) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%d", signature, userID)))
	h := hex.EncodeToString(sum[:16])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}
