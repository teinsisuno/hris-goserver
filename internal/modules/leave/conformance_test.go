package leave

import "testing"

func TestCategoryHelpersOnlyAcceptTwoConformanceCategories(t *testing.T) {
	cases := []struct {
		category string
		leave    bool
		permit   bool
	}{
		{"leave", true, false},
		{"permit", false, true},
		{"sick", false, false},
		{"special", false, false},
	}
	for _, c := range cases {
		typ := LeaveType{Category: c.category}
		if got := typ.isLeaveCategory(); got != c.leave {
			t.Fatalf("%s isLeaveCategory = %v, want %v", c.category, got, c.leave)
		}
		if got := typ.isPermitCategory(); got != c.permit {
			t.Fatalf("%s isPermitCategory = %v, want %v", c.category, got, c.permit)
		}
	}
}

func TestEffectiveCategoryKeepsLegacyRowsReachable(t *testing.T) {
	cases := map[string]string{
		"leave": "leave", "sick": "leave", "special": "leave",
		"permit": "permit", "": "",
	}
	for in, want := range cases {
		if got := EffectiveCategory(in); got != want {
			t.Fatalf("EffectiveCategory(%q) = %q, want %q", in, got, want)
		}
	}
	if !categoryMatches("leave", "sick") || !categoryMatches("leave", "special") {
		t.Fatal("legacy sick/special harus cocok dengan kategori leave")
	}
	if categoryMatches("permit", "sick") {
		t.Fatal("sick tidak boleh cocok dengan permit")
	}
}

func TestAttachmentOnlyForSKT(t *testing.T) {
	if !isAttachmentType("SKT") {
		t.Fatal("SKT harus boleh lampiran")
	}
	for _, code := range []string{"CT", "CTM", "ITM", ""} {
		if isAttachmentType(code) {
			t.Fatalf("%s tidak boleh lampiran", code)
		}
	}
}

func TestIsConformanceCategory(t *testing.T) {
	for _, ok := range []string{"leave", "permit"} {
		if !IsConformanceCategory(ok) {
			t.Fatalf("IsConformanceCategory(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"sick", "special", "", "LEAVE"} {
		if IsConformanceCategory(bad) {
			t.Fatalf("IsConformanceCategory(%q) = true, want false", bad)
		}
	}
}

func TestTargetLeaveTypeSpecs(t *testing.T) {
	specs := TargetLeaveTypeSpecs()
	if len(specs) != 12 {
		t.Fatalf("specs = %d, want 12", len(specs))
	}
	byCode := map[string]LeaveTypeSpec{}
	for _, spec := range specs {
		byCode[spec.Code] = spec
	}

	checks := []struct {
		code     string
		name     string
		category string
		balance  string
		paid     bool
		gender   string
		max      *float64
	}{
		{"CHJ", "Cuti Hajatan", "leave", "none", true, "all", ptrFloat(2)},
		{"CTH", "Cuti Hamil", "leave", "none", true, "female", nil},
		{"CTI", "Cuti Ibadah", "leave", "none", true, "all", nil},
		{"CTK", "Cuti Keguguran", "leave", "none", true, "female", ptrFloat(45)},
		{"CMD", "Cuti Keluarga Meninggal", "leave", "none", true, "all", ptrFloat(2)},
		{"CTM", "Cuti Melahirkan", "leave", "none", true, "female", ptrFloat(180)},
		{"CTN", "Cuti Menikah", "leave", "none", true, "all", ptrFloat(3)},
		{"CT", "Cuti Tahunan", "leave", "decrement", true, "all", ptrFloat(12)},
		{"SKT", "Cuti Sakit", "leave", "increment", true, "all", nil},
		{"IMT", "Izin Masuk Terlambat", "permit", "none", true, "all", nil},
		{"IPA", "Izin Pulang Awal", "permit", "none", true, "all", nil},
		{"ITM", "Izin Tidak Masuk", "permit", "none", false, "all", nil},
	}
	for _, c := range checks {
		spec, ok := byCode[c.code]
		if !ok {
			t.Fatalf("missing type %s", c.code)
		}
		if spec.Name != c.name || spec.Category != c.category || spec.BalanceType != c.balance ||
			spec.IsPaid != c.paid || spec.ApplicableGender != c.gender {
			t.Fatalf("%s = %+v, want name=%q category=%q balance=%q paid=%v gender=%q",
				c.code, spec, c.name, c.category, c.balance, c.paid, c.gender)
		}
		if c.max == nil {
			if spec.MaxDays != nil {
				t.Fatalf("%s max = %v, want nil", c.code, *spec.MaxDays)
			}
		} else if spec.MaxDays == nil || *spec.MaxDays != *c.max {
			t.Fatalf("%s max = %v, want %v", c.code, spec.MaxDays, *c.max)
		}
		if spec.RequiresAttachment {
			t.Fatalf("%s requires_attachment = true, want false", c.code)
		}
	}
}
