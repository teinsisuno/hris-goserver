package laporan

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPphGroupCatalogOrderAndCounts(t *testing.T) {
	employees := []employeeInfo{
		{ID: 1, GroupCode: "JAKARTA"},
		{ID: 2, GroupCode: "ALL IN"},
		{ID: 3, GroupCode: ""},
		{ID: 4, GroupCode: "JAKARTA"},
	}
	masters := map[string]groupMaster{
		"ALL IN":  {Code: "ALL IN", Name: "ALL IN", Order: 2},
		"JAKARTA": {Code: "JAKARTA", Name: "Jakarta", Order: 1},
	}
	groups := pphGroupCatalog(employees, masters)
	if len(groups) != 3 {
		t.Fatalf("groups = %d, want 3", len(groups))
	}
	if groups[0].Code != "JAKARTA" || groups[0].Count != 2 || groups[0].Label != "Jakarta" {
		t.Errorf("group[0] = %+v", groups[0])
	}
	if groups[1].Code != "ALL IN" || groups[1].Count != 1 {
		t.Errorf("group[1] = %+v", groups[1])
	}
	if groups[2].Code != rincianBpjsUngrouped || groups[2].Count != 1 {
		t.Errorf("group[2] = %+v", groups[2])
	}
}

func TestCompGroupsFromRequest(t *testing.T) {
	r := httptest.NewRequest("GET", "/x?comp_groups[]=&comp_groups=A,B&comp_groups[]=A", nil)
	got := compGroupsFromRequest(r)
	if len(got) != 3 || got[0] != "" || got[1] != "A" || got[2] != "B" {
		t.Errorf("comp groups = %q, want [\"\" A B]", got)
	}
	if compGroupsFromRequest(httptest.NewRequest("GET", "/x", nil)) != nil {
		t.Error("tanpa parameter seharusnya nil")
	}
}

func TestWriteRekapPphWorkbook(t *testing.T) {
	h := &handler{}
	rows := []pphRow{{
		ID: 1, Name: "BUDI", NIK: "3201", NIKTku: "3201000000", Gender: "L",
		StatusLabel: "TK/0", TotalGaji: 5000000, UM: 300000, BpjsTk: 12000, BpjsKs: 200000, Pph: 50000,
	}}
	rec := httptest.NewRecorder()
	h.writeRekapPphWorkbook(rec, rows, "Januari 2027", "2026-12-26", "2027-01-25", "Rekap_PPH_Januari_2027.xlsx")
	if rec.Code != 200 || rec.Body.Len() == 0 {
		t.Fatalf("status=%d len=%d", rec.Code, rec.Body.Len())
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "Rekap_PPH_Januari_2027.xlsx") {
		t.Errorf("Content-Disposition = %q", rec.Header().Get("Content-Disposition"))
	}
}

func TestWriteRekapKompensasiWorkbook(t *testing.T) {
	h := &handler{}
	rows := []pphKompensasiItem{{
		ID: "1-2027-01-10-GROUP", EmployeeID: 1, Name: "BUDI", NIK: "3201",
		NIKTku: "3201000000", Gender: "L", StatusLabel: "TK/0",
		CompGroup: "GROUP", PaidAt: "2027-01-10", TotalKompensasi: 1000000,
	}}
	rec := httptest.NewRecorder()
	h.writeRekapKompensasiWorkbook(rec, rows, "Januari 2027", "2026-12-26", "2027-01-25", "Rekap_Kompensasi_Januari_2027.xlsx")
	if rec.Code != 200 || rec.Body.Len() == 0 {
		t.Fatalf("status=%d len=%d", rec.Code, rec.Body.Len())
	}
}
