package leave

import "testing"

func TestDocumentPrefix(t *testing.T) {
	cases := []struct {
		name string
		typ  *LeaveType
		want string
	}{
		{"cuti tahunan", &LeaveType{Code: "CT", Category: "leave"}, "SPC"},
		{"cuti khusus", &LeaveType{Code: "CTN", Category: "leave"}, "SPC"},
		{"cuti bersama", &LeaveType{Code: "CB", Category: "leave"}, "SPC"},
		{"izin tidak masuk", &LeaveType{Code: "ITM", Category: "permit"}, "SPI"},
		{"izin masuk terlambat", &LeaveType{Code: "IMT", Category: "permit"}, "SPI"},
		{"izin pulang awal", &LeaveType{Code: "IPA", Category: "permit"}, "SPI"},
		{"sakit", &LeaveType{Code: "SKT", Category: "leave"}, "SPIS"},
		{"sakit legacy", &LeaveType{Code: "SKT", Category: "sick"}, "SPIS"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := documentPrefix(c.typ); got != c.want {
				t.Fatalf("documentPrefix(%s) = %q, want %q", c.typ.Code, got, c.want)
			}
		})
	}
}

func TestNormalizeDocumentFormatReplacesLegacyLiteralPrefix(t *testing.T) {
	got := normalizeDocumentFormat("{n} / SPCI/ KSM / {roman} / {year}")
	want := "{n} / {prefix}/ KSM / {roman} / {year}"
	if got != want {
		t.Fatalf("normalize = %q, want %q", got, want)
	}
}

func TestNormalizeDocumentFormatKeepsPrefixToken(t *testing.T) {
	format := "{n} / {prefix} / KSM / {roman} / {year}"
	if got := normalizeDocumentFormat(format); got != format {
		t.Fatalf("normalize = %q, want unchanged %q", got, format)
	}
}

func TestNormalizeDocumentFormatKeepsExplicitCodePlaceholder(t *testing.T) {
	format := "{n} / {code} / KSM / {roman} / {year}"
	if got := normalizeDocumentFormat(format); got != format {
		t.Fatalf("normalize = %q, want unchanged %q", got, format)
	}
}
