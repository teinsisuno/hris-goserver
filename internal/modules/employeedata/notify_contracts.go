package employeedata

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

const (
	contractExpiringNotificationType = `App\Notifications\EmployeeContractExpiringNotification`
	contractExpiredNotificationType  = `App\Notifications\EmployeeContractExpiredNotification`
)

var contractNotifierOnce sync.Once

// startContractNotifier runs the contract-expiry scan once per day. Recipients
// are every active user, regardless of role (product decision 5 Dec 2026).
func startContractNotifier(d *core.Deps) {
	if os.Getenv("HRIS_DISABLE_BACKGROUND_JOBS") != "" {
		return
	}
	contractNotifierOnce.Do(func() {
		go func() {
			h := &handler{deps: d}
			h.notifyContracts()

			for {
				now := time.Now()
				next := time.Date(now.Year(), now.Month(), now.Day(), 8, 20, 0, 0, now.Location())
				if !next.After(now) {
					next = next.AddDate(0, 0, 1)
				}
				time.Sleep(time.Until(next))
				h.notifyContracts()
			}
		}()
	})
}

// contractAlertKind classifies a contract end date relative to today:
//   - 0..15 days ahead: "expiring"
//   - 0..6 days overdue: "expired"
//   - anything else: no alert
func contractAlertKind(endDate, today string) (string, int) {
	end, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return "", 0
	}
	now, err := time.Parse("2006-01-02", today)
	if err != nil {
		return "", 0
	}
	days := int(end.Sub(now).Hours() / 24)
	switch {
	case days >= 0 && days <= 15:
		return "expiring", days
	case days < 0 && days >= -6:
		return "expired", days
	default:
		return "", days
	}
}

type contractAlertRow struct {
	ID               int64  `gorm:"column:id"`
	EmployeeID       int64  `gorm:"column:employee_id"`
	ContractNumber   string `gorm:"column:contract_number"`
	EndDate          string `gorm:"column:end_date"`
	Name             string `gorm:"column:name"`
	EmployeeCode     string `gorm:"column:employee_code"`
	EmploymentStatus string `gorm:"column:employment_status"`
}

func (h *handler) notifyContracts() int {
	today := today()
	var rows []contractAlertRow
	if err := h.db().Raw(`SELECT c.id, c.employee_id, c.contract_number,
		DATE_FORMAT(c.end_date,'%Y-%m-%d') AS end_date, e.name, e.employee_code,
		wh.employment_status
		FROM employee_contracts c
		JOIN employees e ON e.id = c.employee_id AND e.deleted_at IS NULL
		JOIN employee_work_histories wh ON wh.employee_id = c.employee_id
			AND wh.deleted_at IS NULL AND wh.end_date IS NULL
		WHERE c.deleted_at IS NULL AND c.is_latest = 1 AND c.end_date IS NOT NULL
		  AND c.end_date BETWEEN ? AND ?
		ORDER BY c.end_date, c.id`, addDays(today, -6), addDays(today, 15)).Scan(&rows).Error; err != nil {
		return 0
	}
	if len(rows) == 0 {
		return 0
	}

	expiring := []contractAlertRow{}
	expired := []contractAlertRow{}
	for _, row := range rows {
		kind, _ := contractAlertKind(row.EndDate, today)
		switch kind {
		case "expiring":
			// Kontrak yang belum berakhir hanya relevan untuk karyawan kontrak.
			if row.EmploymentStatus == "contract" {
				expiring = append(expiring, row)
			}
		case "expired":
			// Kontrak yang sudah lewat tetap diperingatkan meskipun status
			// kepegawaiannya sudah berubah, selama riwayat kerjanya terbuka.
			expired = append(expired, row)
		}
	}
	if len(expiring) == 0 && len(expired) == 0 {
		return 0
	}

	var recipients []int64
	if err := h.db().Raw(`SELECT id FROM users WHERE deleted_at IS NULL AND is_active = 1`).
		Scan(&recipients).Error; err != nil || len(recipients) == 0 {
		return 0
	}

	created := 0
	created += h.writeContractAlert(recipients, today, "expiring", contractExpiringNotificationType, expiring)
	created += h.writeContractAlert(recipients, today, "expired", contractExpiredNotificationType, expired)
	return created
}

func (h *handler) writeContractAlert(recipients []int64, today, kind, notifType string, rows []contractAlertRow) int {
	if len(rows) == 0 {
		return 0
	}
	names := make([]string, 0, len(rows))
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		label := row.Name
		if row.EmployeeCode != "" {
			label += " (" + row.EmployeeCode + ")"
		}
		names = append(names, label)
		ids = append(ids, row.ID)
	}
	sort.Strings(names)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	title := "Kontrak Kerja Akan Berakhir"
	message := fmt.Sprintf("%d kontrak akan berakhir dalam 15 hari: %s.", len(rows), strings.Join(firstNames(names, 5), ", "))
	if kind == "expired" {
		title = "Kontrak Kerja Telah Berakhir"
		message = fmt.Sprintf("%d kontrak sudah berakhir (kurang dari 7 hari) dan riwayat kerjanya masih terbuka: %s.", len(rows), strings.Join(firstNames(names, 5), ", "))
	}
	payload, err := json.Marshal(map[string]any{
		"title":          title,
		"message":        message,
		"body":           message,
		"url":            "/admin/employees/contracts",
		"kind":           kind,
		"date":           today,
		"contract_ids":   ids,
		"employee_names": names,
	})
	if err != nil {
		return 0
	}
	signature := fmt.Sprintf("%s|%s|%v", kind, today, ids)
	created := 0
	for _, userID := range recipients {
		id := contractNotificationID(signature, userID)
		res := h.db().Exec(`INSERT IGNORE INTO notifications
			(id, type, notifiable_type, notifiable_id, data, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, NOW(), NOW())`,
			id, notifType, auth.UserModelType, userID, string(payload))
		if res.Error == nil && res.RowsAffected > 0 {
			created++
		}
	}
	return created
}

func firstNames(names []string, limit int) []string {
	if len(names) <= limit {
		return names
	}
	out := append([]string{}, names[:limit]...)
	return append(out, fmt.Sprintf("dan %d lainnya", len(names)-limit))
}

func contractNotificationID(signature string, userID int64) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%d", signature, userID)))
	h := hex.EncodeToString(sum[:16])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}
