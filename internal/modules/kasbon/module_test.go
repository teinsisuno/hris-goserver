package kasbon

import "testing"

func TestParseKasbonItemsAcceptsMemberAndIgnoresNonMember(t *testing.T) {
	member := map[int64]bool{1: true}
	exists := func(id int64) bool { return id == 1 || id == 2 }

	accepted, ignored, err := parseKasbonItems([]any{
		map[string]any{"employee_id": float64(1), "amount": 1500.555, "notes": "  x  "},
		map[string]any{"employee_id": float64(2), "amount": 100},
	}, member, exists)
	if err != nil {
		t.Fatal(err)
	}
	if ignored != 1 {
		t.Fatalf("ignored = %d, want 1", ignored)
	}
	if len(accepted) != 1 {
		t.Fatalf("accepted = %d, want 1", len(accepted))
	}
	got := accepted[1]
	if got.Amount != 1500.56 {
		t.Fatalf("amount = %v, want 1500.56", got.Amount)
	}
	if got.Notes == nil || *got.Notes != "x" {
		t.Fatalf("notes = %v, want x", got.Notes)
	}
}

func TestParseKasbonItemsRejectsMissingAmount(t *testing.T) {
	member := map[int64]bool{1: true}
	exists := func(id int64) bool { return id == 1 }
	if _, _, err := parseKasbonItems([]any{
		map[string]any{"employee_id": float64(1), "notes": "hanya catatan"},
	}, member, exists); err == nil {
		t.Fatal("amount yang tidak dikirim harus ditolak")
	}
}

func TestParseKasbonItemsRejectsUnknownEmployee(t *testing.T) {
	member := map[int64]bool{1: true}
	exists := func(id int64) bool { return id == 1 }
	if _, _, err := parseKasbonItems([]any{
		map[string]any{"employee_id": float64(3), "amount": 10},
	}, member, exists); err == nil {
		t.Fatal("karyawan yang tidak ada harus ditolak")
	}
}

func TestParseKasbonItemsRejectsInvalidAmount(t *testing.T) {
	member := map[int64]bool{1: true}
	exists := func(id int64) bool { return id == 1 }
	if _, _, err := parseKasbonItems([]any{
		map[string]any{"employee_id": float64(1), "amount": -1},
	}, member, exists); err == nil {
		t.Fatal("nominal negatif harus ditolak")
	}
}

func TestSaveMessage(t *testing.T) {
	if got := saveMessage(0, 0, 0, 0); got != "Tidak ada perubahan kasbon." {
		t.Fatalf("empty = %q", got)
	}
	got := saveMessage(2, 1, 3, 2500)
	if got == "" {
		t.Fatal("message kosong")
	}
}

func TestRound2(t *testing.T) {
	if got := round2(1500.555); got != 1500.56 {
		t.Fatalf("round2 = %v, want 1500.56", got)
	}
	if got := round2(-1.234); got != -1.23 {
		t.Fatalf("round2 negatif = %v, want -1.23", got)
	}
}
