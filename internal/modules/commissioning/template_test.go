package commissioning

import "testing"

func TestEmbeddedTemplateShape(t *testing.T) {
	tpl, err := LoadEmbeddedTemplate()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if tpl.Code != "core" || tpl.Version != 1 {
		t.Fatalf("template = %s v%d", tpl.Code, tpl.Version)
	}
	if len(tpl.Sections) != 16 {
		t.Fatalf("sections = %d, want 16", len(tpl.Sections))
	}
	if len(tpl.Items) != 338 {
		t.Fatalf("items = %d, want 338", len(tpl.Items))
	}
	if tpl.Items[0].PageNo == "" || tpl.Items[0].PageTitle == "" {
		t.Fatalf("item pertama tanpa halaman: %+v", tpl.Items[0])
	}
}

func TestTemplateChecksumStable(t *testing.T) {
	tpl, err := LoadEmbeddedTemplate()
	if err != nil {
		t.Fatal(err)
	}
	a, err := tpl.ComputeChecksum()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := tpl.ComputeChecksum()
	if a != b || len(a) != 64 {
		t.Fatalf("checksum tidak stabil: %q vs %q", a, b)
	}
}
