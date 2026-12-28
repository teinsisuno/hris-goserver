package reports

import (
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestCompGroupsFromQuery(t *testing.T) {
	cases := []struct {
		name string
		url  string
		want []string
	}{
		{name: "absent", url: "/x", want: nil},
		{name: "array", url: "/x?comp_groups[]=Batch+A&comp_groups[]=Batch+B", want: []string{"Batch A", "Batch B"}},
		{name: "comma", url: "/x?comp_groups=Batch+A,Batch+B", want: []string{"Batch A", "Batch B"}},
		{name: "ungrouped", url: "/x?comp_groups[]=", want: []string{""}},
		{name: "mixed ungrouped", url: "/x?comp_groups[]=Batch+A&comp_groups[]=", want: []string{"Batch A", ""}},
		{name: "dedupe", url: "/x?comp_groups[]=A&comp_groups[]=A", want: []string{"A"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", tc.url, nil)
			if got := compGroupsFromQuery(r); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestCompGroupSelected(t *testing.T) {
	if !compGroupSelected([]string{"A", ""}, "A") {
		t.Fatal("A should match")
	}
	if !compGroupSelected([]string{"A", ""}, "") {
		t.Fatal("empty group should match ungrouped")
	}
	if compGroupSelected([]string{"A"}, "B") {
		t.Fatal("B should not match")
	}
}
