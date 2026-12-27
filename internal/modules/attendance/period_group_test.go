package attendance

import (
	"reflect"
	"testing"
)

func TestParsePeriodGroupCodes(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{"valid", `[{"label":"IT","code":"A"},{"label":"IT","code":"B"}]`, []string{"A", "B"}},
		{"trims and dedupes", `[{"code":" A "},{"code":"A"},{"code":""}]`, []string{"A"}},
		{"empty", ``, nil},
		{"json null", `null`, nil},
		{"not an array", `{"code":"A"}`, nil},
		{"invalid json", `[`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parsePeriodGroupCodes([]byte(tc.raw))
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parsePeriodGroupCodes(%s) = %#v, want %#v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestParsePeriodGroupEntries(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []periodGroupSnapshotEntry
	}{
		{
			"valid",
			`[{"label":"IT","code":" A "},{"label":" IT ","code":"A"},{"label":"GAJI","code":"B"}]`,
			[]periodGroupSnapshotEntry{{Label: "IT", Code: "A"}, {Label: "GAJI", Code: "B"}},
		},
		{"missing label", `[{"code":"A"}]`, nil},
		{"missing code", `[{"label":"IT","code":" "}]`, nil},
		{"empty", ``, nil},
		{"invalid json", `[`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parsePeriodGroupEntries([]byte(tc.raw))
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parsePeriodGroupEntries(%s) = %#v, want %#v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestFilterEmployeeIDsByGroupSnapshot(t *testing.T) {
	ids := []int64{1, 2, 3, 4}
	byEmp := map[int64][]periodGroupSnapshotEntry{
		1: {{Label: "IT", Code: "A"}},
		2: {{Label: "GAJI", Code: "A"}, {Label: "IT", Code: "B"}},
		3: nil,
	}

	if got := filterEmployeeIDsByGroupSnapshot(ids, byEmp, "", []string{"A"}); !reflect.DeepEqual(got, ids) {
		t.Fatalf("empty label = %v, want %v", got, ids)
	}
	if got := filterEmployeeIDsByGroupSnapshot(ids, byEmp, "IT", []string{" "}); !reflect.DeepEqual(got, ids) {
		t.Fatalf("blank codes = %v, want %v", got, ids)
	}
	if got := filterEmployeeIDsByGroupSnapshot(ids, byEmp, " IT ", []string{" A "}); !reflect.DeepEqual(got, []int64{1}) {
		t.Fatalf("IT/A = %v, want [1]", got)
	}
	if got := filterEmployeeIDsByGroupSnapshot(ids, byEmp, "GAJI", []string{"A"}); !reflect.DeepEqual(got, []int64{2}) {
		t.Fatalf("GAJI/A = %v, want [2]", got)
	}
	if got := filterEmployeeIDsByGroupSnapshot(ids, byEmp, "IT", []string{"A", "B"}); !reflect.DeepEqual(got, []int64{1, 2}) {
		t.Fatalf("IT/A,B = %v, want [1 2]", got)
	}
	if got := filterEmployeeIDsByGroupSnapshot(ids, byEmp, "GAJI", []string{"B"}); len(got) != 0 {
		t.Fatalf("label mismatch = %v, want empty", got)
	}
	if got := filterEmployeeIDsByGroupSnapshot(ids, byEmp, "IT", []string{"NO"}); len(got) != 0 {
		t.Fatalf("unknown code = %v, want empty", got)
	}
}

func TestFilterEmployeeIDsByGroupCodes(t *testing.T) {
	ids := []int64{1, 2, 3}
	byEmp := map[int64][]string{1: {"A"}, 2: {"B", "C"}, 3: nil}

	if got := filterEmployeeIDsByGroupCodes(ids, byEmp, nil); !reflect.DeepEqual(got, ids) {
		t.Fatalf("no codes = %v, want %v", got, ids)
	}
	if got := filterEmployeeIDsByGroupCodes(ids, byEmp, []string{" A "}); !reflect.DeepEqual(got, []int64{1}) {
		t.Fatalf("code A = %v, want [1]", got)
	}
	if got := filterEmployeeIDsByGroupCodes(ids, byEmp, []string{"A", "C"}); !reflect.DeepEqual(got, []int64{1, 2}) {
		t.Fatalf("code A,C = %v, want [1 2]", got)
	}
	if got := filterEmployeeIDsByGroupCodes(ids, byEmp, []string{"NO"}); len(got) != 0 {
		t.Fatalf("unknown code = %v, want empty", got)
	}
	if got := filterEmployeeIDsByGroupCodes(ids, byEmp, []string{"  "}); len(got) != 0 {
		t.Fatalf("blank code = %v, want empty", got)
	}
}
