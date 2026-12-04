package pagesettings

import (
	"os"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/db"
)

// Run with HRIS_M1_IT=1 and a reachable database.
func TestGormStoreRoundTrip(t *testing.T) {
	if os.Getenv("HRIS_M1_IT") != "1" {
		t.Skip("set HRIS_M1_IT=1 to run the MySQL integration test")
	}

	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	store := NewGormStore(gdb)
	key := "admin.employees.__m1_it_" + time.Now().Format("20060102150405")
	t.Cleanup(func() { gdb.Exec("DELETE FROM page_settings WHERE page_key = ?", key) })

	if _, found, err := store.Get(key); err != nil || found {
		t.Fatalf("before insert: found=%v err=%v", found, err)
	}

	record := Record{
		UUID:          "m1-it-uuid",
		PageKey:       key,
		Settings:      []byte(`{"header_row":1}`),
		UpdatedBy:     1,
		UpdatedByName: "M1 IT",
		UpdatedAt:     time.Now(),
	}
	if err := store.Upsert(record); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, found, err := store.Get(key)
	if err != nil || !found {
		t.Fatalf("after insert: found=%v err=%v", found, err)
	}
	if string(got.Settings) != `{"header_row":1}` {
		t.Fatalf("settings = %s", got.Settings)
	}

	record.Settings = []byte(`{"header_row":2}`)
	if err := store.Upsert(record); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, found, err = store.Get(key)
	if err != nil || !found {
		t.Fatalf("after update: found=%v err=%v", found, err)
	}
	if string(got.Settings) != `{"header_row":2}` {
		t.Fatalf("updated settings = %s", got.Settings)
	}

	if err := store.SoftDelete(key, time.Now()); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, found, err := store.Get(key); err != nil || found {
		t.Fatalf("after delete: found=%v err=%v", found, err)
	}
}
