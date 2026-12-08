package commissioning

import "testing"

func TestGateRequiresBothParties(t *testing.T) {
	items := []SessionItem{
		{DevStatus: ItemPass, HRStatus: ItemPending},
	}
	if got := EvaluateGate(items, nil); got.Ready {
		t.Fatalf("gate siap padahal HR belum: %+v", got)
	}
	items[0].HRStatus = ItemPass
	if got := EvaluateGate(items, nil); !got.Ready {
		t.Fatalf("gate belum siap padahal lengkap: %+v", got)
	}
}

func TestGateBlocksUnverifiedP0(t *testing.T) {
	items := []SessionItem{{DevStatus: ItemPass, HRStatus: ItemPass}}
	findings := []Finding{{Priority: "P0", Status: "fixed"}}
	if got := EvaluateGate(items, findings); got.Ready {
		t.Fatalf("P0 fixed belum verified tidak boleh lolos: %+v", got)
	}
	findings[0].Status = "verified"
	if got := EvaluateGate(items, findings); !got.Ready {
		t.Fatalf("P0 verified harus lolos: %+v", got)
	}
}

func TestGateAllowsOpenP2(t *testing.T) {
	items := []SessionItem{{DevStatus: ItemPass, HRStatus: ItemPass}}
	findings := []Finding{{Priority: "P2", Status: "open"}}
	if got := EvaluateGate(items, findings); !got.Ready {
		t.Fatalf("P2 open boleh: %+v", got)
	}
}

func TestGateRequiresFindingForFail(t *testing.T) {
	items := []SessionItem{{DevStatus: ItemFail, HRStatus: ItemPass}}
	if got := EvaluateGate(items, nil); got.Ready {
		t.Fatalf("fail tanpa temuan tidak boleh siap: %+v", got)
	}
}

func TestGateBlocksFailWithActiveP2(t *testing.T) {
	items := []SessionItem{{ID: 1, DevStatus: ItemFail, HRStatus: ItemPass}}
	findings := []Finding{{SessionItemID: 1, Priority: "P2", Status: "open"}}
	if got := EvaluateGate(items, findings); got.Ready {
		t.Fatalf("fail dengan P2 aktif tetap tidak boleh siap: %+v", got)
	}
}

func TestValidateItemStatusNARequiresNote(t *testing.T) {
	if err := ValidateItemStatus(ItemNA, ""); err == nil {
		t.Fatal("na tanpa catatan harus ditolak")
	}
	if err := ValidateItemStatus(ItemNA, "tidak berlaku untuk cabang ini"); err != nil {
		t.Fatalf("na dengan catatan: %v", err)
	}
}
