package dbpolicy

import (
	"errors"
	"testing"
)

func TestDefaultRegistryReportConfigs(t *testing.T) {
	r := DefaultRegistry()
	rule, ok := r.Rule("report_configs")
	if !ok {
		t.Fatal("report_configs belum terdaftar")
	}
	if rule.Owner != OwnerReport {
		t.Fatalf("report_configs owner = %s, want %s", rule.Owner, OwnerReport)
	}
	if err := r.CheckWrite(OwnerReport, "report_configs", nil); err != nil {
		t.Fatalf("report harus bisa menulis report_configs: %v", err)
	}
	if err := r.CheckWrite(OwnerPayroll, "report_configs", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("payroll tidak boleh menulis report_configs, err = %v", err)
	}
}
