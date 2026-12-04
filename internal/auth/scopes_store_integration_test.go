package auth

import (
	"os"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/db"
)

// Run with HRIS_M2_IT=1 and a reachable database that already has the
// permission_scopes table (scripts/2026-12-04-rbac-m2-scopes.sql).
func TestPermissionScopesRoundTrip(t *testing.T) {
	if os.Getenv("HRIS_M2_IT") != "1" {
		t.Skip("set HRIS_M2_IT=1 to run the MySQL integration test")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	manager := NewManager(gdb)
	roleID := int64(900000000 + time.Now().UnixNano()%1000000)
	t.Cleanup(func() {
		gdb.Exec("DELETE FROM permission_scopes WHERE subject_type = 'role' AND subject_id = ?", roleID)
	})

	if err := manager.UpsertRoleScopes(roleID, map[string]Scope{"departments": ScopeView | ScopeCreate}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := manager.RoleScopes(roleID)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got["departments"] != ScopeView|ScopeCreate {
		t.Fatalf("departments = %d, want V+C", got["departments"])
	}

	if err := manager.SetRoleScopes(roleID, map[string]Scope{"departments": ScopeView}); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err = manager.RoleScopes(roleID)
	if err != nil {
		t.Fatalf("read after set: %v", err)
	}
	if got["departments"] != ScopeView {
		t.Fatalf("departments = %d, want V", got["departments"])
	}
}

// TestInsertMissingRoleScopesPreservesExisting proves that rerunning the
// migration after M3 adds resources does not overwrite manual edits.
func TestInsertMissingRoleScopesPreservesExisting(t *testing.T) {
	if os.Getenv("HRIS_M2_IT") != "1" {
		t.Skip("set HRIS_M2_IT=1 to run the MySQL integration test")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	manager := NewManager(gdb)
	roleID := int64(900000000 + time.Now().UnixNano()%1000000)
	t.Cleanup(func() {
		gdb.Exec("DELETE FROM permission_scopes WHERE subject_type = 'role' AND subject_id = ?", roleID)
	})

	if err := manager.UpsertRoleScopes(roleID, map[string]Scope{"departments": ScopeView | ScopeUpdate}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := manager.InsertMissingRoleScopes(roleID, map[string]Scope{
		"departments":        ScopeView,
		"employee_movements": ScopeView | ScopeCreate,
	}); err != nil {
		t.Fatalf("insert missing: %v", err)
	}
	got, err := manager.RoleScopes(roleID)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got["departments"] != ScopeView|ScopeUpdate {
		t.Fatalf("departments = %d, want existing V+U preserved", got["departments"])
	}
	if got["employee_movements"] != ScopeView|ScopeCreate {
		t.Fatalf("employee_movements = %d, want V+C inserted", got["employee_movements"])
	}
}
