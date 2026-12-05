package misc

import "testing"

func TestWouldRemoveLastSuperadmin(t *testing.T) {
	cases := []struct {
		name          string
		hasSuperadmin bool
		remove        bool
		count         int64
		want          bool
	}{
		{"last superadmin removed", true, true, 1, true},
		{"one of two removed", true, true, 2, false},
		{"role kept", true, false, 1, false},
		{"not a superadmin", false, true, 1, false},
	}
	for _, c := range cases {
		if got := wouldRemoveLastSuperadmin(c.hasSuperadmin, c.remove, c.count); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCanManageSuperadminTarget(t *testing.T) {
	cases := []struct {
		name           string
		actorSuper     bool
		targetSuper    bool
		addsSuperadmin bool
		want           bool
	}{
		{"superadmin actor", true, true, true, true},
		{"non-super resets superadmin", false, true, false, false},
		{"non-super grants superadmin", false, false, true, false},
		{"non-super edits normal user", false, false, false, true},
	}
	for _, c := range cases {
		if got := canManageSuperadminTarget(c.actorSuper, c.targetSuper, c.addsSuperadmin); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestWouldDeactivateLastSuperadmin(t *testing.T) {
	if !wouldDeactivateSuperadmin(true, false, true) {
		t.Fatal("menonaktifkan superadmin harus ditolak")
	}
	if wouldDeactivateSuperadmin(true, true, false) {
		t.Fatal("superadmin yang sudah nonaktif tidak perlu ditolak lagi")
	}
	if wouldDeactivateSuperadmin(false, false, false) {
		t.Fatal("user biasa boleh dinonaktifkan")
	}
}
