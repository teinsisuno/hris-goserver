package employeedata

import (
	"database/sql"
	"testing"
)

func TestSalaryReferenceMapPrefersNIP(t *testing.T) {
	list := []employeeLite{
		{ID: 1, Nip: sql.NullString{String: "100", Valid: true}, EmployeeCode: "A"},
		{ID: 2, Nip: sql.NullString{String: "200", Valid: true}, EmployeeCode: "100"},
	}
	got := salaryReferenceMap(list)
	if got["100"].ID != 1 {
		t.Fatalf(`ref "100" = employee %d, want NIP winner 1`, got["100"].ID)
	}
	if got["200"].ID != 2 {
		t.Fatalf(`ref "200" = employee %d, want 2`, got["200"].ID)
	}
	if got["A"].ID != 1 {
		t.Fatalf(`ref "A" = employee %d, want 1`, got["A"].ID)
	}
}
