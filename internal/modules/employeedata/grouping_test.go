package employeedata

import (
	"database/sql"
	"testing"
)

func employmentStatusConsts() *constantSet {
	return &constantSet{
		labels: map[string]map[string]string{
			"employment_status": {"resign": "Resign", "contract": "PKWT"},
		},
		warna: map[string]map[string]string{
			"employment_status": {"resign": "danger", "contract": "info"},
		},
	}
}

// The board now keeps resigned employees, and the card shows PIN plus the
// employment_status of their last work history — not a generic active flag.
func TestGroupingCardKeepsPINAndLastEmploymentStatus(t *testing.T) {
	emp := employeeLite{
		ID: 7, EmployeeCode: "E7", Name: "Budi",
		Nip:      sql.NullString{String: "9001", Valid: true},
		IsActive: false,
	}
	rows := historyRows{{
		EmploymentStatus: sql.NullString{String: "resign", Valid: true},
	}}

	card := groupingCard(emp, rows, employmentStatusConsts(), map[string]any{})

	if card["nip"] != "9001" {
		t.Fatalf("nip = %v, want 9001", card["nip"])
	}
	if card["employment_status_label"] != "Resign" {
		t.Fatalf("employment_status_label = %v, want Resign", card["employment_status_label"])
	}
	if card["employment_status_warna"] != "danger" {
		t.Fatalf("employment_status_warna = %v, want danger", card["employment_status_warna"])
	}
	if card["is_inactive"] != true {
		t.Fatalf("is_inactive = %v, want true", card["is_inactive"])
	}
}

// An open placement uses its own status and must stay visible when the
// "show resigned" checkbox is off.
func TestGroupingCardWithOpenPlacementIsActive(t *testing.T) {
	emp := employeeLite{
		ID: 8, Name: "Sari",
		Nip:      sql.NullString{String: "9002", Valid: true},
		IsActive: true,
	}
	rows := historyRows{{
		EmploymentStatus: sql.NullString{String: "contract", Valid: true},
	}}

	card := groupingCard(emp, rows, employmentStatusConsts(), map[string]any{})

	if card["is_inactive"] != false {
		t.Fatalf("is_inactive = %v, want false", card["is_inactive"])
	}
	if card["employment_status_label"] != "PKWT" {
		t.Fatalf("employment_status_label = %v, want PKWT", card["employment_status_label"])
	}
}

// A leftover account without any work history is inactive, and the card still
// renders without inventing a status.
func TestGroupingCardWithoutHistoryIsInactive(t *testing.T) {
	emp := employeeLite{ID: 9, Name: "Tanpa Riwayat", IsActive: true}

	card := groupingCard(emp, nil, employmentStatusConsts(), map[string]any{})

	if card["is_inactive"] != true {
		t.Fatalf("is_inactive = %v, want true", card["is_inactive"])
	}
	if card["employment_status_label"] != nil {
		t.Fatalf("employment_status_label = %v, want nil", card["employment_status_label"])
	}
}
