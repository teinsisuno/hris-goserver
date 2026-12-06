package auth

import "testing"

func TestM7ResourceCatalog(t *testing.T) {
	cases := []struct {
		key   string
		want  Scope
		label string
	}{
		{"attendances", ScopeView | ScopeCreate | ScopeUpdate, "Kehadiran"},
		{"attendance_logs", ScopeView | ScopeCreate | ScopeDelete, "Log & Import Kehadiran"},
		{"attendance_export", ScopeView, "Ekspor Kehadiran"},
		{"overtime", ScopeView | ScopeCreate | ScopeUpdate, "Lembur & Uang Makan"},
		{"consecutive_days", ScopeAll, "Consecutive Day"},
		{"attendance_configs", ScopeView | ScopeCreate | ScopeUpdate, "Pengaturan Kehadiran"},
	}
	for _, c := range cases {
		entry, ok := LookupResource(c.key)
		if !ok {
			t.Fatalf("%s tidak ada di katalog", c.key)
		}
		if got := entry.ScopeMask(); got != c.want {
			t.Errorf("%s ScopeMask = %d, want %d", c.key, got, c.want)
		}
		if entry.Module != "attendance" {
			t.Errorf("%s module = %q, want attendance", c.key, entry.Module)
		}
		if entry.Label != c.label {
			t.Errorf("%s label = %q, want %q", c.key, entry.Label, c.label)
		}
	}
}

func TestPermissionScopesM7(t *testing.T) {
	cases := []struct {
		permission string
		resource   string
		want       Scope
	}{
		{"view attendances", "attendances", ScopeView},
		{"sync attendances", "attendances", ScopeCreate},
		{"edit attendances", "attendances", ScopeUpdate},
		{"lock attendances", "attendances", ScopeUpdate},
		{"view attendance logs", "attendance_logs", ScopeView},
		{"import attendances", "attendance_logs", ScopeCreate},
		{"delete attendance logs", "attendance_logs", ScopeDelete},
		{"export attendances", "attendance_export", ScopeView},
		{"calculate overtime", "overtime", ScopeCreate},
		{"manage consecutive days", "consecutive_days", ScopeAll},
		{"manage attendance configs", "attendance_configs", ScopeAll},
	}
	for _, c := range cases {
		got := PermissionScopes(c.permission)
		if len(got) != 1 {
			t.Fatalf("%q -> %#v, want one resource", c.permission, got)
		}
		if got[0].Resource != c.resource || got[0].Scope != c.want {
			t.Fatalf("%q -> %#v, want %s=%d", c.permission, got, c.resource, c.want)
		}
	}
}

func TestRetiredAttendancePermissionsM7(t *testing.T) {
	for _, permission := range []string{"manage overtime", "approve overtime", "unlock attendances"} {
		if !IsRetiredPermission(permission) {
			t.Errorf("%q should be retired", permission)
		}
		if got := PermissionScopes(permission); len(got) != 0 {
			t.Errorf("%q -> %#v, want no scopes", permission, got)
		}
	}
}

func TestSanitizeScopeM7(t *testing.T) {
	got, err := SanitizeScope("attendance_configs", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView|ScopeCreate|ScopeUpdate {
		t.Fatalf("attendance_configs sanitized = %d, want V+C+U", got)
	}

	got, err = SanitizeScope("attendances", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView|ScopeCreate|ScopeUpdate {
		t.Fatalf("attendances sanitized = %d, want V+C+U", got)
	}

	got, err = SanitizeScope("attendance_export", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView {
		t.Fatalf("attendance_export sanitized = %d, want V", got)
	}
}
