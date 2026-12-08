package commissioning

import "testing"

func TestSnapshotHashStableAndPageAware(t *testing.T) {
	s := Session{UUID: "s-1", Title: "Core", TemplateCode: "core", TemplateVersion: 1}
	sections := []SessionSection{{No: 1, Title: "Dashboard", SortOrder: 1}}
	items := []SessionItem{{
		PageNo: "1.1", PageTitle: "Login", ProcessText: "Login", SortOrder: 1,
		DevStatus: ItemPass, HRStatus: ItemPass,
	}}
	a, err := SnapshotHash(s, sections, items, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := SnapshotHash(s, sections, items, nil)
	if a != b || len(a) != 64 {
		t.Fatalf("hash tidak stabil: %q vs %q", a, b)
	}
	items[0].PageTitle = "Login berubah"
	c, _ := SnapshotHash(s, sections, items, nil)
	if c == a {
		t.Fatal("perubahan page_title harus mengubah hash")
	}
}
