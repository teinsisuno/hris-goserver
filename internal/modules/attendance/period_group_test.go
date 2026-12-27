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
