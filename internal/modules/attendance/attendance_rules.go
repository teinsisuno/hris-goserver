package attendance

import (
	"database/sql"
	"strings"
	"time"
)

// Shared attendance-rule helpers used by Auto Sync, Manual Sync, and Audit.
// The old Sync Kehadiran engine lived in sync.go; only the helpers below
// remain after the legacy page and its endpoints were removed.

type rawLog struct {
	ID           int64          `gorm:"column:id"`
	Pin          sql.NullString `gorm:"column:pin"`
	EmployeeCode sql.NullString `gorm:"column:employee_code"`
	ScanDatetime time.Time      `gorm:"column:scan_datetime"`
	MachineName  sql.NullString `gorm:"column:machine_name"`
}

func (h *handler) rawLogsBetween(start, end string) []rawLog {
	var rows []rawLog
	h.deps.DB.Raw(`SELECT id, pin, employee_code, scan_datetime, machine_name
		FROM att_raw_logs WHERE scan_datetime BETWEEN ? AND ? ORDER BY scan_datetime`, start, end).Scan(&rows)
	return rows
}

// ─── AttendanceDayRules ──────────────────────────────────────────────

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (h *handler) statusFor(pattern string, hasTimes, isHoliday, isSunday bool, external string) string {
	if hasTimes {
		return "hadir"
	}
	if pattern == "SHIFT" || pattern == "LONGSHIFT" {
		if external == "L" || external == "M" {
			return "off"
		}
		return "absent"
	}
	if isHoliday {
		return "libur"
	}
	if isSunday {
		return "off"
	}
	if external == "L" || external == "M" {
		return "off"
	}
	return "absent"
}

func (h *handler) syncReview(current *prepareRow, status string, checkIn, checkOut *time.Time, logCount int, isLeave, valuesChanged bool) string {
	if current != nil {
		switch current.ReviewStatus {
		case "perhatian", "tidak_lengkap", "under_hour", "over_hour":
			return current.ReviewStatus
		}
	}
	if logCount > 0 && checkIn == nil && checkOut == nil {
		return "perhatian"
	}
	if isLeave || status == "libur" || status == "off" {
		return "lengkap"
	}
	if status == "hadir" {
		if checkIn != nil && checkOut != nil {
			if valuesChanged {
				return "cek"
			}
			return "lengkap"
		}
	}
	return "cek"
}

func (h *handler) notesFor(halfDay bool, checkIn, checkOut *time.Time, current *prepareRow) string {
	if !halfDay || (checkIn == nil && checkOut == nil) {
		if current != nil {
			return current.Notes.String
		}
		return ""
	}
	existing := ""
	if current != nil {
		existing = current.Notes.String
	}
	if strings.Contains(existing, "Cuti setengah hari") {
		return existing
	}
	if existing != "" {
		return existing + "\nCuti setengah hari"
	}
	return "Cuti setengah hari"
}

// ─── Small helpers ──────────────────────────────────────────────────

func uniqueInt64(in []int64) []int64 {
	seen := map[int64]bool{}
	out := []int64{}
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func nullableTimeValue(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02 15:04:05")
}

func nullableTimePtr(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func timeStrValue(s *string) string {
	if s == nil {
		return ""
	}
	n := normalizeHour(*s)
	if n == nil {
		return ""
	}
	return *n
}

func timePtrString(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	n := normalizeHour(v.String)
	if n == nil {
		return ""
	}
	return *n
}

func sameTime(current sql.NullTime, incoming *time.Time) bool {
	if !current.Valid {
		return incoming == nil
	}
	if incoming == nil {
		return false
	}
	return current.Time.Unix() == incoming.Unix()
}

func sqlNullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func strOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
