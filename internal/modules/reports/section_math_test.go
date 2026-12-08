package reports

import (
	"testing"

	"hris/internal/httpx"
)

func TestAggregateKerjaBucketsMergesSameBagian(t *testing.T) {
	byGroup := map[string]map[string]*kerjaBucket{
		"ALL IN": {
			"STAFF": {Bagian: "STAFF", Jml: 2, Gaji: 100, Lembur: 10, Total: 110, BpjsTk: 5, BpjsKs: 3, Bpjs: 8},
		},
		"JAKARTA": {
			"STAFF": {Bagian: "STAFF", Jml: 3, Gaji: 200, Lembur: 20, Total: 220, BpjsTk: 7, BpjsKs: 4, Bpjs: 11},
		},
	}
	buckets := []groupBucket{{Code: "ALL IN"}, {Code: "JAKARTA"}}
	got := aggregateKerjaBuckets(buckets, byGroup)
	row := got["STAFF"]
	if row == nil {
		t.Fatal("STAFF hilang")
	}
	if row.Jml != 5 || row.Gaji != 300 || row.Lembur != 30 || row.Total != 330 {
		t.Fatalf("row = %+v, want Jml=5 Gaji=300 Lembur=30 Total=330", row)
	}
	if row.BpjsTk != 12 || row.BpjsKs != 7 || row.Bpjs != 19 {
		t.Fatalf("bpjs = %+v, want 12/7/19", row)
	}
}

func TestEmployeeRuleUsesItemOverride(t *testing.T) {
	item := httpx.H{"_rule": ruleJKT}
	if got := employeeRule(item, ruleALLIN); got != ruleJKT {
		t.Fatalf("rule = %s, want %s", got, ruleJKT)
	}
	empty := httpx.H{}
	if got := employeeRule(empty, ruleALLIN); got != ruleALLIN {
		t.Fatalf("fallback = %s, want %s", got, ruleALLIN)
	}
}
