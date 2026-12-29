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

func TestExtraPphRows(t *testing.T) {
	rows := extraPphRows([]extraEmployee{{
		ID: 7, Nama: "SITI TITIPAN", Nik: "3202", Gender: "P", StatusPtkp: "TK/0",
		KomponenGaji: `{"total_gaji": 4500000, "ttl_pph": 75000}`,
	}})
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	row := rows[0]
	if row.ID != -(90000000+7) || row.Name != "SITI TITIPAN" {
		t.Errorf("identity = %+v", row)
	}
	if row.NIK != "3202" || row.NIKTku != "3202000000" || row.Gender != "P" || row.StatusLabel != "TK/0" {
		t.Errorf("identitas = %+v", row)
	}
	if row.TotalGaji != 4500000 || row.Pph != 75000 || row.UM != 0 || row.BpjsTk != 0 || row.BpjsKs != 0 {
		t.Errorf("nominal = %+v", row)
	}

	empty := extraPphRows([]extraEmployee{{ID: 8, Nama: "TANPA NIK"}})
	if empty[0].NIK != "-" || empty[0].NIKTku != "-" || empty[0].Gender != "-" || empty[0].StatusLabel != "-" {
		t.Errorf("fallback = %+v", empty[0])
	}
}

func TestNonEmployeePphRows(t *testing.T) {
	rows := nonEmployeePphRows([]nonEmployeeIncomeRow{{
		ID: 3, Name: "RUSTONO", Nik: "3210160711710062", Gender: "L",
		IncomePtkp: "", NePtkp: "TK/0", Gross: 1600000,
	}, {
		ID: 4, Name: "TANPA NIK",
	}})
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	first := rows[0]
	if first.ID != -(91000000+3) || first.Name != "RUSTONO" || first.Gender != "L" {
		t.Errorf("identitas = %+v", first)
	}
	if first.NIK != "3210160711710062" || first.NIKTku != "3210160711710062000000" {
		t.Errorf("nik = %+v", first)
	}
	if first.StatusLabel != "TK/0" {
		t.Errorf("status fallback = %+v", first)
	}
	if first.TotalGaji != 1600000 || first.Pph != 0 || first.UM != 0 || first.BpjsTk != 0 || first.BpjsKs != 0 {
		t.Errorf("nominal = %+v", first)
	}
	second := rows[1]
	if second.NIK != "-" || second.NIKTku != "-" || second.Gender != "-" || second.StatusLabel != "-" {
		t.Errorf("fallback = %+v", second)
	}
}

func TestAppendPphRowsToLastSection(t *testing.T) {
	sections := []pphSection{
		{Key: "A", Label: "A. ALL IN", Data: []pphRow{{ID: 1, Name: "ANDI", TotalGaji: 100, Pph: 10}}, Totals: pphTotals{Count: 1, TotalGaji: 100, Pph: 10}},
		{Key: "B", Label: "B. BULANAN", Data: []pphRow{{ID: 2, Name: "BUDI", TotalGaji: 200, Pph: 20}}, Totals: pphTotals{Count: 1, TotalGaji: 200, Pph: 20}},
	}
	got := appendPphRowsToLastSection(sections, []pphRow{{ID: -90000007, Name: "SITI", TotalGaji: 300, Pph: 30}})
	if len(got) != 2 || len(got[0].Data) != 1 {
		t.Fatalf("sections = %+v", got)
	}
	last := got[1]
	if len(last.Data) != 2 || last.Data[1].Name != "SITI" {
		t.Errorf("data terakhir = %+v", last.Data)
	}
	if last.Totals.Count != 2 || last.Totals.TotalGaji != 500 || last.Totals.Pph != 50 {
		t.Errorf("totals terakhir = %+v", last.Totals)
	}

	only := appendPphRowsToLastSection(nil, []pphRow{{ID: -90000007, Name: "SITI", TotalGaji: 300, Pph: 30}})
	if len(only) != 1 || only[0].Key != "extra" || only[0].Totals.Pph != 30 {
		t.Errorf("section baru = %+v", only)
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
