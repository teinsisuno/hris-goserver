package settings

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"hris/internal/core"
)

func TestParseSidebarHiddenRoutesFiltersUnknownAndDuplicates(t *testing.T) {
	raw := `["/admin/attendance/import","/bukan/route","/admin/attendance/import","/admin/employees/grouping"]`
	got := parseSidebarHiddenRoutes(raw)
	want := []string{"/admin/employees/grouping", "/admin/attendance/import"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if got := parseSidebarHiddenRoutes("bukan json"); len(got) != 0 || got == nil {
		t.Fatalf("korup harus [] non-nil, got %#v", got)
	}
	if got := parseSidebarHiddenRoutes(nil); len(got) != 0 || got == nil {
		t.Fatalf("nil harus [] non-nil, got %#v", got)
	}
}

func TestValidateSidebarHiddenRoutes(t *testing.T) {
	if routes, msg := validateSidebarHiddenRoutes(nil); msg != "" || len(routes) != 0 {
		t.Fatalf("nil: routes=%v msg=%q", routes, msg)
	}
	routes, msg := validateSidebarHiddenRoutes([]any{"/admin/employees/grouping", "/admin/attendance/import"})
	if msg != "" || len(routes) != 2 {
		t.Fatalf("valid: routes=%v msg=%q", routes, msg)
	}
	if _, msg := validateSidebarHiddenRoutes("x"); msg != "The sidebar hidden menus field must be an array." {
		t.Fatalf("bukan array msg=%q", msg)
	}
	if _, msg := validateSidebarHiddenRoutes([]any{1}); msg != "The sidebar hidden menus field must be an array of strings." {
		t.Fatalf("non-string msg=%q", msg)
	}
	if _, msg := validateSidebarHiddenRoutes([]any{"/bukan/route"}); msg != "The sidebar hidden menus field contains an unknown route." {
		t.Fatalf("route asing msg=%q", msg)
	}
}

func TestSidebarHiddenMenusRouteMounted(t *testing.T) {
	routes := settingsRoutes(t)
	if !routes["GET /api/v1/settings/sidebar-hidden-menus"] {
		t.Error("route GET sidebar-hidden-menus harus terdaftar")
	}
}

func TestGetSidebarHiddenMenusDefaultsToEmptyArray(t *testing.T) {
	sqlDB, err := sql.Open("mysql", "root@tcp(127.0.0.1:1)/tidak_ada")
	if err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}),
		&gorm.Config{DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()
	h := &handler{deps: &core.Deps{DB: gdb}}
	rec := httptest.NewRecorder()
	h.getSidebarHiddenMenus(rec, httptest.NewRequest(http.MethodGet, "/api/v1/settings/sidebar-hidden-menus", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			HiddenRoutes []string `json:"hidden_routes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.HiddenRoutes == nil || len(body.Data.HiddenRoutes) != 0 {
		t.Fatalf("hidden_routes harus [] bukan null: %s", rec.Body.String())
	}
}
