package leave

import "testing"

func TestValidateGeneratePolicy(t *testing.T) {
	ct := &LeaveType{Code: "CT", Name: "Cuti Tahunan"}
	chj := &LeaveType{Code: "CHJ", Name: "Cuti Hajatan"}

	cases := []struct {
		name   string
		typ    *LeaveType
		policy *LeavePolicy
		ok     bool
	}{
		{"valid", ct, &LeavePolicy{EntitlementDays: 12, MinServiceMonths: 12, AccrualMethod: "annual_full"}, true},
		{"wrong type", chj, &LeavePolicy{EntitlementDays: 12, MinServiceMonths: 12, AccrualMethod: "annual_full"}, false},
		{"wrong entitlement", ct, &LeavePolicy{EntitlementDays: 10, MinServiceMonths: 12, AccrualMethod: "annual_full"}, false},
		{"wrong service", ct, &LeavePolicy{EntitlementDays: 12, MinServiceMonths: 6, AccrualMethod: "annual_full"}, false},
		{"prorata", ct, &LeavePolicy{EntitlementDays: 12, MinServiceMonths: 12, AccrualMethod: "prorata"}, false},
		{"monthly", ct, &LeavePolicy{EntitlementDays: 12, MinServiceMonths: 12, AccrualMethod: "monthly"}, false},
		{"nil type", nil, &LeavePolicy{EntitlementDays: 12, MinServiceMonths: 12, AccrualMethod: "annual_full"}, false},
		{"nil policy", ct, nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateGeneratePolicy(c.typ, c.policy)
			if (err == nil) != c.ok {
				t.Fatalf("validateGeneratePolicy(%v, %v) = %v, want ok=%v", c.typ, c.policy, err, c.ok)
			}
		})
	}
}
