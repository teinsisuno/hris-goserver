package misc

import (
	"testing"

	"hris/internal/auth"
)

func TestParseScopeMapRejectsOutOfRange(t *testing.T) {
	_, fields := parseScopeMap(map[string]int{"departments": 256}, false)
	if len(fields) == 0 {
		t.Fatal("scope 256 harus ditolak")
	}
	_, fields = parseScopeMap(map[string]int{"departments": -1}, false)
	if len(fields) == 0 {
		t.Fatal("scope -1 harus ditolak")
	}
}

func TestParseScopeMapRejectsWriteWithoutView(t *testing.T) {
	_, fields := parseScopeMap(map[string]int{"departments": int(auth.ScopeUpdate)}, false)
	if len(fields) == 0 {
		t.Fatal("U tanpa V harus ditolak")
	}
}

func TestParseScopeMapRejectsManagementWrite(t *testing.T) {
	_, fields := parseScopeMap(map[string]int{"departments": int(auth.ScopeView | auth.ScopeUpdate)}, true)
	if len(fields) == 0 {
		t.Fatal("management dengan U harus ditolak")
	}
}

func TestParseScopeMapAcceptsValid(t *testing.T) {
	got, fields := parseScopeMap(map[string]int{"departments": int(auth.ScopeView | auth.ScopeCreate)}, false)
	if len(fields) != 0 {
		t.Fatalf("valid scope ditolak: %#v", fields)
	}
	if got["departments"] != auth.ScopeView|auth.ScopeCreate {
		t.Fatalf("departments = %d", got["departments"])
	}
}
