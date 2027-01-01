package supervisor

import (
	"testing"

	"hris/internal/auth"
)

func TestDashboardAuditDisplayMask(t *testing.T) {
	u := &auth.User{ID: 1, Name: "Boss", IsSuperadmin: true}
	row, err := buildAuditRow(auditEntry{
		WorkBaseID: 1, Action: "UPDATE", Table: "spv_employee", Actor: u,
	})
	if err != nil {
		t.Fatal(err)
	}
	if row.ActorDisplay != "hrbranch" || row.ActorName != "Boss" {
		t.Fatalf("display/name = %q/%q", row.ActorDisplay, row.ActorName)
	}
}
