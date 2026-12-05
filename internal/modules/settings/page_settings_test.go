package settings

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/platform/pagesettings"
)

type fakePageSettings struct {
	record        pagesettings.Record
	found         bool
	getErr        error
	saveErr       error
	resetErr      error
	savedKey      string
	savedSettings []byte
	savedUser     int64
	savedName     string
	resetKey      string
}

func (f *fakePageSettings) Get(string) (pagesettings.Record, bool, error) {
	return f.record, f.found, f.getErr
}

func (f *fakePageSettings) Save(pageKey string, settings []byte, userID int64, userName string) (pagesettings.Record, error) {
	f.savedKey = pageKey
	f.savedSettings = settings
	f.savedUser = userID
	f.savedName = userName
	if f.saveErr != nil {
		return pagesettings.Record{}, f.saveErr
	}
	return pagesettings.Record{
		PageKey:   pageKey,
		Settings:  settings,
		UpdatedAt: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC),
	}, nil
}

func (f *fakePageSettings) Reset(pageKey string) error {
	f.resetKey = pageKey
	return f.resetErr
}

func settingRequest(method, target, body string, user *auth.User, handler http.HandlerFunc) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	switch method {
	case http.MethodGet:
		r.Get("/api/v1/settings/page-settings/{pageKey}", handler)
	case http.MethodPut:
		r.Put("/api/v1/settings/page-settings/{pageKey}", handler)
	case http.MethodDelete:
		r.Delete("/api/v1/settings/page-settings/{pageKey}", handler)
	}
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if user != nil {
		req = req.WithContext(auth.WithUser(req.Context(), user))
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestPageSettingShowUsesService(t *testing.T) {
	fake := &fakePageSettings{
		found: true,
		record: pagesettings.Record{
			PageKey:       "admin.employees.import",
			Settings:      []byte(`{"header_row":1}`),
			UpdatedByName: "HR",
			UpdatedAt:     time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC),
		},
	}
	h := &handler{pageSettings: fake}
	rec := settingRequest(http.MethodGet, "/api/v1/settings/page-settings/admin.employees.import", "", &auth.User{
		ID: 1, Name: "Admin", Permissions: []string{"manage page settings"},
	}, h.pageSettingShow)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data      map[string]any `json:"data"`
		Exists    bool           `json:"exists"`
		CanManage bool           `json:"can_manage"`
		UpdatedBy string         `json:"updated_by"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Exists || !body.CanManage {
		t.Fatalf("exists=%v can_manage=%v", body.Exists, body.CanManage)
	}
	if body.Data["header_row"] != float64(1) {
		t.Fatalf("data = %#v", body.Data)
	}
	if body.UpdatedBy != "HR" {
		t.Fatalf("updated_by = %q", body.UpdatedBy)
	}
}

func TestPageSettingShowMissingReturnsEmptyObject(t *testing.T) {
	h := &handler{pageSettings: &fakePageSettings{found: false}}
	rec := settingRequest(http.MethodGet, "/api/v1/settings/page-settings/admin.employees.import", "", nil, h.pageSettingShow)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Data   map[string]any `json:"data"`
		Exists bool           `json:"exists"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Exists || len(body.Data) != 0 {
		t.Fatalf("exists=%v data=%#v", body.Exists, body.Data)
	}
}

func TestPageSettingUpdateUsesService(t *testing.T) {
	fake := &fakePageSettings{}
	h := &handler{pageSettings: fake}
	rec := settingRequest(http.MethodPut, "/api/v1/settings/page-settings/admin.employees.import",
		`{"settings":{"header_row":2}}`, &auth.User{ID: 7, Name: "HR"}, h.pageSettingUpdate)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if fake.savedKey != "admin.employees.import" {
		t.Fatalf("saved key = %s", fake.savedKey)
	}
	if string(fake.savedSettings) != `{"header_row":2}` {
		t.Fatalf("saved settings = %s", fake.savedSettings)
	}
	if fake.savedUser != 7 || fake.savedName != "HR" {
		t.Fatalf("saved user = %d/%s", fake.savedUser, fake.savedName)
	}
}

func TestPageSettingUpdateMapsUnregisteredKeyTo422(t *testing.T) {
	fake := &fakePageSettings{saveErr: pagesettings.ErrUnregisteredPageKey}
	h := &handler{pageSettings: fake}
	rec := settingRequest(http.MethodPut, "/api/v1/settings/page-settings/admin.unknown",
		`{"settings":{"a":1}}`, &auth.User{ID: 7, Name: "HR"}, h.pageSettingUpdate)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestPageSettingDestroyUsesService(t *testing.T) {
	fake := &fakePageSettings{}
	h := &handler{pageSettings: fake}
	rec := settingRequest(http.MethodDelete, "/api/v1/settings/page-settings/admin.employees.import", "", nil, h.pageSettingDestroy)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if fake.resetKey != "admin.employees.import" {
		t.Fatalf("reset key = %s", fake.resetKey)
	}
}
