package pagesettings

import (
	"errors"
	"testing"
	"time"

	"hris/internal/platform/dbpolicy"
)

type fakeStore struct {
	records  map[string]Record
	upserted Record
	deleted  string
}

func (f *fakeStore) Get(pageKey string) (Record, bool, error) {
	record, ok := f.records[pageKey]
	return record, ok, nil
}

func (f *fakeStore) Upsert(record Record) error {
	f.upserted = record
	if f.records == nil {
		f.records = map[string]Record{}
	}
	f.records[record.PageKey] = record
	return nil
}

func (f *fakeStore) SoftDelete(pageKey string, _ time.Time) error {
	f.deleted = pageKey
	delete(f.records, pageKey)
	return nil
}

func newTestService() (*Service, *fakeStore) {
	registry := NewRegistry()
	_ = registry.Register("admin.employees", dbpolicy.OwnerEmployee)
	store := &fakeStore{records: map[string]Record{}}
	svc := New(store, registry)
	svc.now = func() time.Time { return time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC) }
	svc.newUUID = func() string { return "test-uuid" }
	return svc, store
}

func TestSaveRejectsEmptyPageKey(t *testing.T) {
	svc, _ := newTestService()
	if _, err := svc.Save("  ", []byte(`{"a":1}`), 1, "Admin"); !errors.Is(err, ErrPageKeyRequired) {
		t.Fatalf("err = %v, want ErrPageKeyRequired", err)
	}
}

func TestSaveRejectsUnregisteredPageKey(t *testing.T) {
	svc, _ := newTestService()
	if _, err := svc.Save("admin.unknown", []byte(`{"a":1}`), 1, "Admin"); !errors.Is(err, ErrUnregisteredPageKey) {
		t.Fatalf("err = %v, want ErrUnregisteredPageKey", err)
	}
}

func TestSaveAcceptsRegisteredPageKey(t *testing.T) {
	svc, store := newTestService()
	record, err := svc.Save("admin.employees.import", []byte(`{"header_row":1}`), 7, "HR")
	if err != nil {
		t.Fatal(err)
	}
	if record.PageKey != "admin.employees.import" {
		t.Errorf("page key = %s", record.PageKey)
	}
	if record.UUID != "test-uuid" {
		t.Errorf("uuid = %s", record.UUID)
	}
	if record.UpdatedBy != 7 || record.UpdatedByName != "HR" {
		t.Errorf("updated by = %d/%s", record.UpdatedBy, record.UpdatedByName)
	}
	if !record.UpdatedAt.Equal(time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("updated at = %s", record.UpdatedAt)
	}
	if store.upserted.PageKey != record.PageKey {
		t.Errorf("store upserted %s", store.upserted.PageKey)
	}
}

func TestResetRejectsUnregisteredPageKey(t *testing.T) {
	svc, _ := newTestService()
	if err := svc.Reset("admin.unknown"); !errors.Is(err, ErrUnregisteredPageKey) {
		t.Fatalf("err = %v, want ErrUnregisteredPageKey", err)
	}
}

func TestResetCallsStore(t *testing.T) {
	svc, store := newTestService()
	if err := svc.Reset("admin.employees.import"); err != nil {
		t.Fatal(err)
	}
	if store.deleted != "admin.employees.import" {
		t.Fatalf("deleted = %s", store.deleted)
	}
}

func TestGetPassesThrough(t *testing.T) {
	svc, store := newTestService()
	store.records["admin.employees.import"] = Record{PageKey: "admin.employees.import", Settings: []byte(`{"a":1}`)}
	record, found, err := svc.Get("admin.employees.import")
	if err != nil || !found {
		t.Fatalf("found = %v, err = %v", found, err)
	}
	if string(record.Settings) != `{"a":1}` {
		t.Fatalf("settings = %s", record.Settings)
	}
}
