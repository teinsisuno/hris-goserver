package leave

import (
	"encoding/json"
	"testing"
)

func TestValidateCancelReason(t *testing.T) {
	if err := validateCancelReason(""); err == nil {
		t.Fatal("empty reason harus ditolak")
	}
	if err := validateCancelReason("  "); err == nil {
		t.Fatal("whitespace reason harus ditolak")
	}
	if err := validateCancelReason("ab"); err == nil {
		t.Fatal("reason < 3 karakter harus ditolak")
	}
	if err := validateCancelReason("sakit"); err != nil {
		t.Fatalf("reason valid ditolak: %v", err)
	}
}

func TestCancelNoteMergesExistingJSON(t *testing.T) {
	existing := []byte(`{"tanggal_masuk":"2026-01-01","import":true}`)
	got, err := cancelNote(existing, "  perubahan rencana  ", "2026-12-12 10:00:00")
	if err != nil {
		t.Fatalf("cancelNote: %v", err)
	}
	var note map[string]any
	if err := json.Unmarshal(got, &note); err != nil {
		t.Fatalf("note bukan JSON: %v", err)
	}
	if note["cancel_reason"] != "perubahan rencana" {
		t.Fatalf("cancel_reason = %v", note["cancel_reason"])
	}
	if note["tanggal_masuk"] != "2026-01-01" || note["import"] != true {
		t.Fatalf("note lama hilang: %#v", note)
	}
}
