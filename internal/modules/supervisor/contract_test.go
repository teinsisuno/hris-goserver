package supervisor

import (
	"testing"
)

func TestNormalizeContractStatus(t *testing.T) {
	if got := normalizeContractStatus("paid"); got != "paid" {
		t.Fatalf("paid = %q", got)
	}
	if got := normalizeContractStatus("unpaid"); got != "unpaid" {
		t.Fatalf("unpaid = %q", got)
	}
}

func TestParseContractImportRows(t *testing.T) {
	rows := [][]string{
		{"NIP", "NO_KONTRAK", "TIPE", "STATUS", "MULAI", "SELESAI"},
		{"1001", "K-01", "PKWT", "active", "2027-01-01", "2027-12-31"},
		{"", "", "", "", "", ""},
	}
	got := parseContractImportRows(rows)
	if len(got) != 1 {
		t.Fatalf("rows = %d, want 1", len(got))
	}
	if got[0].NIP != "1001" || got[0].ContractNumber != "K-01" || got[0].StartDate != "2027-01-01" {
		t.Fatalf("row = %+v", got[0])
	}
}
