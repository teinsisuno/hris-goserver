package kasbon

import (
	"math"
	"strings"
	"testing"
)

func TestNormalizeAmount(t *testing.T) {
	cases := []struct {
		name    string
		in      any
		want    float64
		wantErr bool
	}{
		{"nil", nil, 0, false},
		{"bulat", 1500, 1500, false},
		{"desimal", 1500.555, 1500.56, false},
		{"string", "1200", 1200, false},
		{"bukan angka", "abc", 0, true},
		{"negatif", -1, 0, true},
		{"terlalu besar", 1000000000000.0, 0, true},
		{"NaN", math.NaN(), 0, true},
		{"Inf", math.Inf(1), 0, true},
	}
	for _, c := range cases {
		got, err := normalizeAmount(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("%s: want error, got %v", c.name, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestNormalizeNotes(t *testing.T) {
	got, err := normalizeNotes(nil)
	if err != nil || got != nil {
		t.Fatalf("nil: got %v, err %v", got, err)
	}

	got, err = normalizeNotes("  ")
	if err != nil || got != nil {
		t.Fatalf("blank: got %v, err %v", got, err)
	}

	got, err = normalizeNotes("  uang muka  ")
	if err != nil || got == nil || *got != "uang muka" {
		t.Fatalf("trim: got %v, err %v", got, err)
	}

	if _, err := normalizeNotes(123); err == nil {
		t.Fatal("non-string harus error")
	}
	if _, err := normalizeNotes(strings.Repeat("a", 501)); err == nil {
		t.Fatal("catatan > 500 harus error")
	}
}
