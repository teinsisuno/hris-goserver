package attendance

import (
	"database/sql"
	"strconv"
	"strings"
	"time"
)

const (
	auditBulkTidakLengkap = "tidak_lengkap"
	auditBulkPerhatian    = "perhatian"
	auditBulkOverHour     = "over_hour"
	auditBulkUnderHour    = "under_hour"

	auditBulkOverHourCeilingMinutes = 15 * 60
	auditBulkUnderHourFloorMinutes  = 6 * 60
)

var auditBulkActions = []string{
	auditBulkTidakLengkap, auditBulkPerhatian, auditBulkOverHour, auditBulkUnderHour,
}

type auditBulkChange struct {
	ID   int64
	Sets map[string]any
}

func auditBulkValidAction(action string) bool {
	for _, candidate := range auditBulkActions {
		if action == candidate {
			return true
		}
	}
	return false
}

func auditBulkLabel(action string) string {
	switch action {
	case auditBulkTidakLengkap:
		return "Tidak Lengkap"
	case auditBulkPerhatian:
		return "Perhatian"
	case auditBulkOverHour:
		return "Over Hour"
	case auditBulkUnderHour:
		return "Under Hour"
	}
	return ""
}

func auditBulkDescription(action string) string {
	switch action {
	case auditBulkTidakLengkap:
		return "Isi jam yang kosong dari jadwal (check-in/check-out), lalu review dihitung ulang."
	case auditBulkPerhatian:
		return "Absen di hari kerja (bukan Minggu, libur, izin, atau cuti) dijadikan lengkap."
	case auditBulkOverHour:
		return "Review Over Hour dengan durasi di bawah 15 jam dijadikan lengkap."
	case auditBulkUnderHour:
		return "Review Under Hour dengan durasi di atas 6 jam dijadikan lengkap."
	}
	return ""
}

func auditBulkDuration(p prepareRow) *int {
	return auditDurationMinutes(timeOrNil(p.CheckIn), timeOrNil(p.CheckOut))
}

// auditBulkFillTimes returns the datetime strings that fill whichever single
// side of check_in/check_out is missing, taken from the schedule. Rows with
// both sides present or both missing are not completed.
func auditBulkFillTimes(p prepareRow) (checkIn, checkOut *string) {
	if p.CheckIn.Valid == p.CheckOut.Valid {
		return nil, nil
	}
	if !p.CheckIn.Valid && p.ScheduleIn.Valid && strings.TrimSpace(p.ScheduleIn.String) != "" {
		checkIn = combineDateTime(p.Date, p.ScheduleIn.String)
	}
	if !p.CheckOut.Valid && p.ScheduleOut.Valid && strings.TrimSpace(p.ScheduleOut.String) != "" {
		checkOut = combineDateTime(p.Date, p.ScheduleOut.String)
	}
	return checkIn, checkOut
}

func auditBulkMatches(action string, p prepareRow, facts *auditFacts) bool {
	switch action {
	case auditBulkTidakLengkap:
		checkIn, checkOut := auditBulkFillTimes(p)
		return checkIn != nil || checkOut != nil
	case auditBulkPerhatian:
		if strings.ToLower(strings.TrimSpace(p.Status)) != "absent" {
			return false
		}
		if p.ReviewStatus != "perhatian" || facts == nil {
			return false
		}
		if isSundayStr(p.Date) || facts.holidayDates[p.Date] {
			return false
		}
		empDate := strconv.FormatInt(p.EmployeeID, 10) + "_" + p.Date
		if roster := facts.rosterMap[empDate]; roster != nil && roster.IsSun {
			return false
		}
		empKey := strconv.FormatInt(p.EmployeeID, 10) + "|" + p.Date
		if _, onLeave := facts.leaveDayMap[empKey]; onLeave {
			return false
		}
		return true
	case auditBulkOverHour:
		if p.ReviewStatus != "over_hour" {
			return false
		}
		duration := auditBulkDuration(p)
		return duration != nil && *duration < auditBulkOverHourCeilingMinutes
	case auditBulkUnderHour:
		if p.ReviewStatus != "under_hour" {
			return false
		}
		duration := auditBulkDuration(p)
		return duration != nil && *duration > auditBulkUnderHourFloorMinutes
	}
	return false
}

func auditBulkPlan(h *handler, action string, rows []prepareRow, facts *auditFacts) []auditBulkChange {
	changes := make([]auditBulkChange, 0)
	for _, p := range rows {
		if p.IsLocked || !auditBulkMatches(action, p, facts) {
			continue
		}

		var sets map[string]any
		switch action {
		case auditBulkTidakLengkap:
			checkIn, checkOut := auditBulkFillTimes(p)
			sets = map[string]any{}
			if checkIn != nil {
				p.CheckIn = bulkNullTime(*checkIn)
				sets["check_in"] = *checkIn
			}
			if checkOut != nil {
				p.CheckOut = bulkNullTime(*checkOut)
				sets["check_out"] = *checkOut
			}
			status, review := auditEvaluate(h.buildAuditContext(p, facts))
			sets["status"] = status
			sets["review_status"] = review
		default:
			sets = map[string]any{"review_status": "lengkap"}
		}

		changes = append(changes, auditBulkChange{ID: p.ID, Sets: sets})
	}
	return changes
}

func bulkNullTime(value string) sql.NullTime {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local)
	if err != nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t, Valid: true}
}
