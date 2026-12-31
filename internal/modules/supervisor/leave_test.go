package supervisor

import "testing"

func f64(v float64) *float64 { return &v }

func TestSummarizeLeaveBalances(t *testing.T) {
	rows := []leaveRecapInput{
		{EmployeeID: 1, LeaveTypeCode: "CT", Status: "approved", Days: 2, SisaCuti: f64(10)},
		{EmployeeID: 1, LeaveTypeCode: "CT", Status: "approved", Days: 1, SisaCuti: f64(8), HRAdded: true},
		{EmployeeID: 1, LeaveTypeCode: "CT", Status: "pending", Days: 2, SisaCuti: f64(7)},
		{EmployeeID: 2, LeaveTypeCode: "CT", Status: "approved", Days: 1, SisaCuti: f64(12)},
	}
	out := summarizeLeaveBalances(rows)
	if len(out) != 2 {
		t.Fatalf("recap = %v", out)
	}
	var e1 *leaveRecapRow
	for i := range out {
		if out[i].EmployeeID == 1 {
			e1 = &out[i]
		}
	}
	if e1 == nil {
		t.Fatal("employee 1 tidak ada")
	}
	if e1.SaldoAwal != 10 || e1.Terpakai != 3 || e1.SaldoRekap != 7 {
		t.Fatalf("e1 = %+v, want awal 10, terpakai 3, rekap 7", *e1)
	}
}

func TestParseLeaveFilter(t *testing.T) {
	f := parseLeaveFilter(map[string][]string{
		"work_base_id":    {"3"},
		"leave_period_id": {"5"},
		"status":          {"approved"},
		"search":          {"budi"},
		"page":            {"2"},
		"per_page":        {"10"},
	})
	if f.WorkBaseID != 3 || f.LeavePeriodID != 5 || f.Status != "approved" || f.Search != "budi" || f.Page != 2 || f.PerPage != 10 {
		t.Fatalf("filter = %+v", f)
	}
}
