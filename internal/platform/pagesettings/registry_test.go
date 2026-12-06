package pagesettings

import (
	"testing"

	"hris/internal/platform/dbpolicy"
)

func TestDefaultRegistryOwnerOf(t *testing.T) {
	r := DefaultRegistry()
	cases := map[string]dbpolicy.Owner{
		"admin.employees.import":                dbpolicy.OwnerEmployee,
		"admin.departments":                     dbpolicy.OwnerOrg,
		"admin.organization.work-bases":         dbpolicy.OwnerOrg,
		"admin.attendance.overtime-calculation": dbpolicy.OwnerAttendance,
		"admin.payroll.periods":                 dbpolicy.OwnerPayroll,
		"admin.leave.requests":                  dbpolicy.OwnerLeave,
		"admin.master.konstanta":                dbpolicy.OwnerMasterData,
		"admin.settings":                        dbpolicy.OwnerMasterData,
		"admin.schedule.roster":                 dbpolicy.OwnerSchedule,
		"admin.kasbon.index":                    dbpolicy.Owner("kasbon"),
		"supervisor.attendance":                 dbpolicy.OwnerSupervisor,
		"app.dashboard":                         dbpolicy.OwnerPlatform,
	}
	for key, want := range cases {
		got, ok := r.OwnerOf(key)
		if !ok {
			t.Errorf("%s tidak punya owner", key)
			continue
		}
		if got != want {
			t.Errorf("%s owner = %s, want %s", key, got, want)
		}
	}
}

func TestOwnerOfLongestPrefix(t *testing.T) {
	r := NewRegistry()
	if err := r.Register("admin", dbpolicy.OwnerPlatform); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("admin.employees", dbpolicy.OwnerEmployee); err != nil {
		t.Fatal(err)
	}
	got, ok := r.OwnerOf("admin.employees.import")
	if !ok || got != dbpolicy.OwnerEmployee {
		t.Fatalf("owner = %s, ok = %v; want employee", got, ok)
	}
}

func TestOwnerOfUnknownKey(t *testing.T) {
	if _, ok := DefaultRegistry().OwnerOf("tidak.terdaftar"); ok {
		t.Fatal("key tak terdaftar seharusnya tidak punya owner")
	}
}

func TestRegisterRejectsDuplicatePrefix(t *testing.T) {
	r := NewRegistry()
	if err := r.Register("admin.employees", dbpolicy.OwnerEmployee); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("admin.employees", dbpolicy.OwnerPayroll); err == nil {
		t.Fatal("prefix duplikat harus ditolak")
	}
}

func TestOwnerOfExactKey(t *testing.T) {
	r := DefaultRegistry()
	got, ok := r.OwnerOf("admin.departments")
	if !ok || got != dbpolicy.OwnerOrg {
		t.Fatalf("owner = %s, ok = %v; want org", got, ok)
	}
	if _, ok := r.OwnerOf("admin.departments-extra"); ok {
		t.Fatal("prefix harus match per segmen, bukan substring")
	}
}
