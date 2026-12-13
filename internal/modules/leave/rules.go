package leave

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

type Violation struct {
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type RuleService struct {
	db       *gorm.DB
	settings *LeaveSettings
	ledger   *Ledger
}

func NewRuleService(db *gorm.DB, settings *LeaveSettings, ledger *Ledger) *RuleService {
	return &RuleService{db: db, settings: settings, ledger: ledger}
}

var genderMap = map[string]string{"L": "male", "P": "female"}

func (r *RuleService) GenderOf(employeeID int64) *string {
	var row struct {
		Gender *string `gorm:"column:gender"`
	}
	err := r.db.Table("employee_profiles").Select("gender").
		Where("employee_id = ? AND deleted_at IS NULL", employeeID).Take(&row).Error
	if err != nil || row.Gender == nil {
		return nil
	}
	if g, ok := genderMap[*row.Gender]; ok {
		return &g
	}
	return nil
}

// requiredServiceMonths is the stricter of the type and policy requirements.
func requiredServiceMonths(typ *LeaveType, policy *LeavePolicy) int {
	required := 0
	if typ != nil {
		required = typ.MinServiceMonths
	}
	if policy != nil && policy.MinServiceMonths > required {
		required = policy.MinServiceMonths
	}
	return required
}

// EligibleForType applies the type's active/gender/minimum-service rules for
// one employee on a given date. The balance page uses it to avoid showing
// employees who are not entitled to annual leave yet.
func (r *RuleService) EligibleForType(typ *LeaveType, policy *LeavePolicy, employeeID int64, on time.Time) bool {
	if typ == nil || !typ.IsActive {
		return false
	}
	if typ.ApplicableGender != "all" {
		gender := r.GenderOf(employeeID)
		if gender != nil && typ.ApplicableGender != *gender {
			return false
		}
	}
	required := requiredServiceMonths(typ, policy)
	if required <= 0 {
		return true
	}
	return r.ServiceMonths(employeeID, &on) >= required
}

// ServiceMonths returns full months of tenure from the latest work history.
func (r *RuleService) ServiceMonths(employeeID int64, on *time.Time) int {
	var row struct {
		StartDate       Date  `gorm:"column:start_date"`
		TenureStartDate NDate `gorm:"column:tenure_start_date"`
	}
	err := r.db.Table("employee_work_histories").
		Select("start_date, tenure_start_date").
		Where("employee_id = ? AND deleted_at IS NULL AND periode_aktif = 1", employeeID).
		Order("start_date DESC").Limit(1).Take(&row).Error
	if err != nil {
		return 0
	}
	start := row.StartDate.Time
	if row.TenureStartDate.Valid {
		start = row.TenureStartDate.Time
	}
	until := time.Now()
	if on != nil {
		until = *on
	}
	start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local)
	until = time.Date(until.Year(), until.Month(), until.Day(), 0, 0, 0, 0, time.Local)
	if start.After(until) {
		return 0
	}
	years := until.Year() - start.Year()
	months := int(until.Month()) - int(start.Month())
	if until.Day() < start.Day() {
		months--
	}
	if months < 0 {
		years--
		months += 12
	}
	total := years*12 + months
	if total < 0 {
		return 0
	}
	return total
}

// periodCoversRange requires both endpoints to sit inside the period. A range
// that only overlaps the period would charge days owned by another period.
func periodCoversRange(period *LeavePeriod, start, end Date) bool {
	return period.covers(start.Str()) && period.covers(end.Str())
}

func (r *RuleService) AssertAllowed(typ *LeaveType, employeeID int64, period *LeavePeriod, startDate, endDate string, daysCharged float64, hasAttachment bool, ignoreRequestID *int64, enforceTiming, enforceAttachment bool) []Violation {
	var violations []Violation
	start, okStart := parseDate(startDate)
	end, okEnd := parseDate(endDate)
	if !okStart || !okEnd {
		return []Violation{{"invalid_date", "Tanggal pengajuan tidak valid."}}
	}

	if daysCharged <= 0 {
		return []Violation{{"no_working_days", "Rentang tanggal tidak memuat hari kerja (Sabtu, Minggu, atau hari libur). Tidak ada cuti yang perlu dicatat."}}
	}

	policy := typ.Policy
	if policy == nil {
		policy = r.policyFor(typ.ID)
	}

	if !typ.IsActive {
		violations = append(violations, Violation{"type_inactive", fmt.Sprintf("Jenis cuti \"%s\" sedang tidak aktif.", typ.Name)})
	}

	if !periodCoversRange(period, Date{Time: start}, Date{Time: end}) {
		violations = append(violations, Violation{"out_of_period", fmt.Sprintf(
			"Rentang %s s/d %s berada di luar periode \"%s\" (%s s/d %s).",
			start.Format("02/01/2006"), end.Format("02/01/2006"), period.Name,
			period.StartDate.Time.Format("02/01/2006"), period.EndDate.Time.Format("02/01/2006"))})
	}

	if typ.ApplicableGender != "all" {
		gender := r.GenderOf(employeeID)
		if gender != nil && typ.ApplicableGender != *gender {
			who := "karyawan laki-laki"
			if typ.ApplicableGender == "female" {
				who = "karyawan perempuan"
			}
			violations = append(violations, Violation{"gender", fmt.Sprintf("Jenis cuti \"%s\" hanya berlaku untuk %s.", typ.Name, who)})
		}
	}

	requiredMonths := requiredServiceMonths(typ, policy)
	if requiredMonths > 0 {
		served := r.ServiceMonths(employeeID, nil)
		if served < requiredMonths {
			violations = append(violations, Violation{"min_service", fmt.Sprintf(
				"Masa kerja minimal untuk \"%s\" adalah %d bulan; masa kerja karyawan baru %d bulan.",
				typ.Name, requiredMonths, served)})
		}
	}

	if enforceTiming {
		now := time.Now()
		todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
		startDay := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local)

		if startDay.Before(todayStart) && !r.settings.Bool("allow_backdated") {
			violations = append(violations, Violation{"backdated", "Tanggal mulai sudah lewat. Pengajuan tanggal lampau tidak diizinkan."})
		}

		noticeDays := typ.MinNoticeDays
		if noticeDays == 0 {
			noticeDays = r.settings.Int("default_min_notice_days")
		}
		if noticeDays > 0 {
			earliest := todayStart.AddDate(0, 0, noticeDays)
			if startDay.Before(earliest) && !startDay.Before(todayStart) {
				violations = append(violations, Violation{"min_notice", fmt.Sprintf(
					"Pengajuan \"%s\" minimal %d hari sebelum tanggal mulai.", typ.Name, noticeDays)})
			}
		}
	}

	if typ.MaxConsecutiveDays != nil && *typ.MaxConsecutiveDays > 0 && daysCharged > *typ.MaxConsecutiveDays {
		violations = append(violations, Violation{"max_consecutive", fmt.Sprintf(
			"Satu pengajuan \"%s\" paling lama %s hari.", typ.Name, formatDays(*typ.MaxConsecutiveDays))})
	}

	if typ.MaxDays != nil && *typ.MaxDays > 0 {
		already := r.daysAlreadyRequested(employeeID, typ.ID, period.ID, ignoreRequestID)
		if already+daysCharged > *typ.MaxDays {
			violations = append(violations, Violation{"max_days", fmt.Sprintf(
				"Plafon \"%s\" per periode adalah %s hari; sudah terpakai/diajukan %s hari.",
				typ.Name, formatDays(*typ.MaxDays), formatDays(already))})
		}
	}

	// Setting global "Lampiran wajib secara bawaan" hanya berlaku untuk Cuti
	// Sakit (SKT). Jenis cuti lain hanya diwajibkan lampiran bila tipenya
	// sendiri menyalakan RequiresAttachment.
	needsAttachment := enforceAttachment && (typ.RequiresAttachment ||
		(typ.isSickType() && r.settings.Bool("attachment_required_by_default")))
	if needsAttachment && !hasAttachment {
		hint := "dokumen pendukung"
		if typ.AttachmentHint != nil && *typ.AttachmentHint != "" {
			hint = *typ.AttachmentHint
		}
		violations = append(violations, Violation{"attachment", fmt.Sprintf("Jenis cuti \"%s\" wajib melampirkan %s.", typ.Name, hint)})
	}

	if typ.consumesBalance() {
		allowNegative := r.settings.Bool("allow_negative_balance")
		if policy != nil {
			allowNegative = policy.AllowNegativeBalance
		}
		if !allowNegative {
			available := r.ledger.Available(employeeID, typ.ID, period.ID, ignoreRequestID)
			if daysCharged > available {
				suffix := ""
				if r.ledger.PendingDays(employeeID, typ.ID, period.ID, ignoreRequestID) > 0 {
					suffix = " (sebagian masih tertahan pengajuan yang belum diputus)"
				}
				violations = append(violations, Violation{"balance", fmt.Sprintf(
					"Saldo \"%s\" tidak mencukupi: tersedia %s hari, diminta %s hari%s.",
					typ.Name, formatDays(available), formatDays(daysCharged), suffix)})
			}
		}
	}

	return violations
}

func (r *RuleService) policyFor(typeID int64) *LeavePolicy {
	var policy LeavePolicy
	if err := r.db.Table("leave_policies").
		Where("leave_type_id = ? AND deleted_at IS NULL", typeID).
		Order("id").Limit(1).Take(&policy).Error; err != nil {
		return nil
	}
	return &policy
}

func (r *RuleService) daysAlreadyRequested(employeeID, typeID, periodID int64, ignore *int64) float64 {
	q := r.db.Table("leave_requests").
		Where("employee_id = ? AND leave_type_id = ? AND leave_period_id = ? AND status IN ? AND deleted_at IS NULL",
			employeeID, typeID, periodID, []string{"pending", "approved"})
	if ignore != nil {
		q = q.Where("id <> ?", *ignore)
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

// formatDays mirrors PHP rtrim(rtrim(number_format($x,2,',','.'),'0'),',').
func formatDays(f float64) string {
	s := fmt.Sprintf("%.2f", f)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	s = strings.ReplaceAll(s, ".", ".")
	// thousands separators are irrelevant for the day amounts in these messages
	return s
}
