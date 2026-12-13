package leave

import (
	"fmt"
	"strings"
)

// SickTypeCode is the one type that may carry an attachment. Attachment rules
// are keyed by code, not by category, because SKT is now category "leave".
const SickTypeCode = "SKT"

// LeaveTypeSpec is the target master-data row required by modul_cuti.md.
type LeaveTypeSpec struct {
	Code               string
	Name               string
	Category           string
	BalanceType        string
	IsPaid             bool
	ApplicableGender   string
	DayCountBasis      string
	MaxDays            *float64
	SortOrder          int
	RequiresAttachment bool
	AttachmentHint     *string
}

// TargetLeaveTypeSpecs is the normative master data from modul_cuti.md §1.
func TargetLeaveTypeSpecs() []LeaveTypeSpec {
	hint := "surat izin (.jpg/.png)"
	return []LeaveTypeSpec{
		{Code: "CHJ", Name: "Cuti Hajatan", Category: "leave", BalanceType: "none", IsPaid: true, ApplicableGender: "all", DayCountBasis: "calendar", MaxDays: float64Ptr(2), SortOrder: 1},
		{Code: "CTH", Name: "Cuti Hamil", Category: "leave", BalanceType: "none", IsPaid: true, ApplicableGender: "female", DayCountBasis: "calendar", MaxDays: nil, SortOrder: 2},
		{Code: "CTI", Name: "Cuti Ibadah", Category: "leave", BalanceType: "none", IsPaid: true, ApplicableGender: "all", DayCountBasis: "calendar", MaxDays: nil, SortOrder: 3},
		{Code: "CTK", Name: "Cuti Keguguran", Category: "leave", BalanceType: "none", IsPaid: true, ApplicableGender: "female", DayCountBasis: "calendar", MaxDays: float64Ptr(45), SortOrder: 4},
		{Code: "CMD", Name: "Cuti Keluarga Meninggal", Category: "leave", BalanceType: "none", IsPaid: true, ApplicableGender: "all", DayCountBasis: "calendar", MaxDays: float64Ptr(2), SortOrder: 5},
		{Code: "CTM", Name: "Cuti Melahirkan", Category: "leave", BalanceType: "none", IsPaid: true, ApplicableGender: "female", DayCountBasis: "calendar", MaxDays: float64Ptr(180), SortOrder: 6},
		{Code: "CTN", Name: "Cuti Menikah", Category: "leave", BalanceType: "none", IsPaid: true, ApplicableGender: "all", DayCountBasis: "calendar", MaxDays: float64Ptr(3), SortOrder: 7},
		{Code: "CT", Name: "Cuti Tahunan", Category: "leave", BalanceType: "decrement", IsPaid: true, ApplicableGender: "all", DayCountBasis: "working", MaxDays: float64Ptr(12), SortOrder: 8},
		{Code: "SKT", Name: "Cuti Sakit", Category: "leave", BalanceType: "increment", IsPaid: true, ApplicableGender: "all", DayCountBasis: "calendar", MaxDays: nil, SortOrder: 9, AttachmentHint: &hint},
		{Code: "IMT", Name: "Izin Masuk Terlambat", Category: "permit", BalanceType: "none", IsPaid: true, ApplicableGender: "all", DayCountBasis: "working", MaxDays: nil, SortOrder: 10},
		{Code: "IPA", Name: "Izin Pulang Awal", Category: "permit", BalanceType: "none", IsPaid: true, ApplicableGender: "all", DayCountBasis: "working", MaxDays: nil, SortOrder: 11},
		{Code: "ITM", Name: "Izin Tidak Masuk", Category: "permit", BalanceType: "none", IsPaid: false, ApplicableGender: "all", DayCountBasis: "working", MaxDays: nil, SortOrder: 12},
	}
}

func float64Ptr(v float64) *float64 { return &v }

// isAttachmentType reports whether a leave type may carry an attachment.
// modul_cuti.md §3 allows it only for Cuti Sakit (SKT).
func isAttachmentType(code string) bool {
	return strings.EqualFold(code, SickTypeCode)
}

// IsConformanceCategory reports whether category is one of the two categories
// allowed by the specification.
func IsConformanceCategory(category string) bool {
	return category == "leave" || category == "permit"
}

// EffectiveCategory maps legacy sick/special rows to the post-consolidation
// leave category. The mapping keeps the module usable before the data
// migration is applied and lets reports read historical rows.
func EffectiveCategory(category string) string {
	switch category {
	case "leave", "sick", "special":
		return "leave"
	case "permit":
		return "permit"
	default:
		return category
	}
}

func categoryMatches(filter, actual string) bool {
	if filter == "" {
		return true
	}
	return EffectiveCategory(actual) == filter
}

// validateGeneratePolicy enforces modul_cuti.md §2: only Cuti Tahunan may be
// generated, with 12 days and a one-year service requirement.
func validateGeneratePolicy(typ *LeaveType, policy *LeavePolicy) error {
	if typ == nil || typ.Code != "CT" {
		return fmt.Errorf("Generate kuota hanya berlaku untuk Cuti Tahunan (CT).")
	}
	if policy == nil {
		return fmt.Errorf("Kebijakan cuti tidak ditemukan.")
	}
	if policy.AccrualMethod != "annual_full" {
		return fmt.Errorf("Kebijakan Cuti Tahunan harus memakai accrual \"annual_full\" agar kuota 12 hari diberikan penuh.")
	}
	if policy.EntitlementDays != 12 {
		return fmt.Errorf("Kebijakan Cuti Tahunan harus memberi 12 hari; sekarang %s hari.", formatDays(policy.EntitlementDays))
	}
	if policy.MinServiceMonths < 12 {
		return fmt.Errorf("Kebijakan Cuti Tahunan harus mensyaratkan masa kerja minimal 12 bulan.")
	}
	return nil
}
