package supervisor

import (
	"encoding/json"
	"testing"

	"hris/internal/auth"
)

func TestMaskActorSuperadminHRBranch(t *testing.T) {
	if got := maskActor(&auth.User{Name: "Admin", IsSuperadmin: true}); got != "hrbranch" {
		t.Fatalf("superadmin = %q, want hrbranch", got)
	}
	if got := maskActor(&auth.User{Name: "Rina", IsSuperadmin: false}); got != "Rina" {
		t.Fatalf("user biasa = %q, want Rina", got)
	}
	if got := maskActor(nil); got != "System" {
		t.Fatalf("nil = %q, want System", got)
	}
}

func TestAuditEntryBuildsRealActorAndDisplay(t *testing.T) {
	period := int64(7)
	row, err := buildAuditRow(auditEntry{
		WorkBaseID:  3,
		PayPeriodID: &period,
		Actor:       &auth.User{ID: 99, Name: "Boss", IsSuperadmin: true},
		Action:      "UPDATE",
		Table:       "spv_employee",
		RecordID:    12,
		RecordUUID:  "abc",
		BatchID:     "batch-1",
		Source:      "manual",
		OldValues:   map[string]any{"name": "Lama", "gaji_pokok": 100},
		NewValues:   map[string]any{"name": "Baru", "gaji_pokok": 200},
		IP:          "127.0.0.1",
		UserAgent:   "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if row.ActorUserID == nil || *row.ActorUserID != 99 {
		t.Fatalf("actor_user_id = %v, want 99", row.ActorUserID)
	}
	if row.ActorName != "Boss" {
		t.Fatalf("actor_name = %q", row.ActorName)
	}
	if row.ActorDisplay != "hrbranch" {
		t.Fatalf("actor_display = %q, want hrbranch", row.ActorDisplay)
	}
	if !row.ActorIsSuperadmin {
		t.Fatal("actor_is_superadmin harus true")
	}
	if row.PayPeriodID == nil || *row.PayPeriodID != 7 {
		t.Fatalf("pay_period_id = %v", row.PayPeriodID)
	}
	var oldV, newV map[string]any
	if err := json.Unmarshal([]byte(row.OldValues), &oldV); err != nil {
		t.Fatalf("old_values json: %v", err)
	}
	if err := json.Unmarshal([]byte(row.NewValues), &newV); err != nil {
		t.Fatalf("new_values json: %v", err)
	}
	if oldV["name"] != "Lama" || newV["name"] != "Baru" {
		t.Fatalf("old/new = %v / %v", oldV, newV)
	}
}

func TestDiffMapOnlyChangedColumns(t *testing.T) {
	oldV, newV := diffMap(
		map[string]any{"name": "A", "gaji": 100.0, "same": true},
		map[string]any{"name": "B", "gaji": 100.0, "same": true, "baru": "x"},
	)
	if len(oldV) != 2 || oldV["name"] != "A" || oldV["baru"] != nil {
		t.Fatalf("old = %v", oldV)
	}
	if _, ok := oldV["gaji"]; ok {
		t.Fatalf("gaji tidak berubah tapi masuk old: %v", oldV)
	}
	if newV["name"] != "B" || newV["baru"] != "x" {
		t.Fatalf("new = %v", newV)
	}
}
