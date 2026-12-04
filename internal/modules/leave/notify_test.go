package leave

import (
	"regexp"
	"testing"
)

func TestAnniversarySignatureIsOrderIndependent(t *testing.T) {
	periodID, policyID := int64(4), int64(1)
	wb := int64(2)

	a := []Anniversary{
		{EmployeeID: 10, EligibleDate: "2026-11-10"},
		{EmployeeID: 7, EligibleDate: "2026-11-01"},
	}
	b := []Anniversary{a[1], a[0]}

	if got, want := anniversarySignature(periodID, policyID, &wb, a), anniversarySignature(periodID, policyID, &wb, b); got != want {
		t.Fatalf("signature depends on order: %q != %q", got, want)
	}
}

func TestAnniversarySignatureChangesWithEligibleDate(t *testing.T) {
	periodID, policyID := int64(4), int64(1)
	first := []Anniversary{{EmployeeID: 10, EligibleDate: "2026-11-10"}}
	second := []Anniversary{{EmployeeID: 10, EligibleDate: "2026-11-11"}}

	if anniversarySignature(periodID, policyID, nil, first) == anniversarySignature(periodID, policyID, nil, second) {
		t.Fatal("signature should change when the eligible date changes")
	}
}

func TestNotificationIDIsStableUUID(t *testing.T) {
	uuidPattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

	first := notificationID("signature", 1)
	if !uuidPattern.MatchString(first) {
		t.Fatalf("notification id %q is not a UUID", first)
	}
	if again := notificationID("signature", 1); again != first {
		t.Fatalf("notification id is not stable: %q != %q", first, again)
	}
	if other := notificationID("signature", 2); other == first {
		t.Fatalf("different recipients share id %q", first)
	}
}

func TestAnniversaryStatus(t *testing.T) {
	if got := (Anniversary{Due: true}).Status(); got != "due" {
		t.Fatalf("due status = %q", got)
	}
	if got := (Anniversary{}).Status(); got != "upcoming" {
		t.Fatalf("upcoming status = %q", got)
	}
}
