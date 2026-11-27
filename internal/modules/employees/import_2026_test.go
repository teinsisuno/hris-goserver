package employees

import (
	"testing"

	"hris/internal/httpx"
)

func TestParseImportMode(t *testing.T) {
	cases := []struct {
		raw  string
		want importMode
		ok   bool
	}{
		{"", importModeLegacy, true},
		{"legacy", importModeLegacy, true},
		{" karyawan-2026 ", importMode2026, true},
		{"KARYAWAN-2026", importMode2026, true},
		{"2026", "", false},
		{"v2", "", false},
	}
	for _, c := range cases {
		got, ok := parseImportMode(c.raw)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseImportMode(%q) = (%q,%v), want (%q,%v)", c.raw, got, ok, c.want, c.ok)
		}
	}
}

func TestImportCatalog2026(t *testing.T) {
	cat := importCatalog(importMode2026)
	if cat["mode"] != "karyawan-2026" {
		t.Fatalf("mode = %v", cat["mode"])
	}
	if cat["fixed_mapping"] != true {
		t.Errorf("fixed_mapping = %v", cat["fixed_mapping"])
	}
	cols, _ := cat["template_columns"].([]httpx.H)
	if len(cols) != 30 || cols[0]["letter"] != "A" || cols[29]["letter"] != "AD" {
		t.Errorf("template_columns = %d kolom", len(cols))
	}
	groups, _ := cat["groups"].([]httpx.H)
	var letters []string
	for _, g := range groups {
		fields := g["fields"].([]httpx.H)
		for _, f := range fields {
			letters = append(letters, f["key"].(string)+"="+f["column"].(string))
		}
	}
	want := []string{"department=J", "position=K", "end_date=L", "resign_date=M", "npwp=AA"}
	for _, w := range want {
		found := false
		for _, l := range letters {
			if l == w {
				found = true
			}
		}
		if !found {
			t.Errorf("katalog 2026 tidak memuat %s", w)
		}
	}
}

func TestDefaultColumns2026(t *testing.T) {
	cols := defaultColumns2026()
	if cols.HeaderRow != 1 {
		t.Errorf("HeaderRow = %d", cols.HeaderRow)
	}
	for field, want := range map[string]int{
		"gender": 2, "department": 9, "position": 10, "end_date": 11,
		"resign_date": 12, "join_date": 13, "npwp": 26,
	} {
		if got := cols.index(field); got != want {
			t.Errorf("index(%s) = %d, want %d", field, got, want)
		}
	}
}
