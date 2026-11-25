package attendance

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestOvertimeGroupFilterEmptyInput(t *testing.T) {
	for _, tc := range []struct {
		label string
		codes []string
	}{
		{"", []string{"A"}},
		{"MANAJEMEN GAJI", nil},
		{"  ", []string{"A", ""}},
	} {
		clause, args := overtimeGroupFilter("e.id", tc.label, tc.codes)
		if clause != "" || len(args) != 0 {
			t.Fatalf("expected no filter for %+v, got %q %v", tc, clause, args)
		}
	}
}

func TestOvertimeGroupFilterScopesByLabelAndCodes(t *testing.T) {
	clause, args := overtimeGroupFilter("e.id", " MANAJEMEN GAJI ", []string{"JAKARTA", "JAKARTA", "PRODUKSI"})
	if !strings.Contains(clause, "g.group_label = ?") || !strings.Contains(clause, "g.code IN (?,?)") {
		t.Fatalf("clause not label-scoped: %s", clause)
	}
	if !strings.Contains(clause, "gm.employee_id = e.id") {
		t.Fatalf("clause does not use employee column: %s", clause)
	}
	want := []any{"MANAJEMEN GAJI", "JAKARTA", "PRODUKSI"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
}

func TestOvertimeGroupParamsReadsRepeatedCodes(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x?group_label=PERHITUNGAN&group_codes[]=UM&group_codes[]=OV", nil)
	label, codes := overtimeGroupParams(r)
	if label != "PERHITUNGAN" || !reflect.DeepEqual(codes, []string{"UM", "OV"}) {
		t.Fatalf("got %q %v", label, codes)
	}
}
