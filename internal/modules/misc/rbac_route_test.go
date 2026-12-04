package misc

import "testing"

func TestRBACRoutesRegistered(t *testing.T) {
	routes := miscRoutes(t)
	for _, route := range []string{
		"GET /api/rbac/resources",
		"GET /api/roles/{id}/scopes",
		"PUT /api/roles/{id}/scopes",
		"GET /api/users/{id}/scopes",
		"PUT /api/users/{id}/scopes",
	} {
		if !routes[route] {
			t.Errorf("route RBAC tidak terdaftar: %s", route)
		}
	}
}

func TestAdminDeadRoutesRemoved(t *testing.T) {
	routes := miscRoutes(t)
	for _, route := range []string{
		"GET /api/admins/{id}",
		"PATCH /api/admins/{id}",
	} {
		if routes[route] {
			t.Errorf("route mati masih terdaftar: %s", route)
		}
	}
}

func TestPermissionCatalogIsReadOnly(t *testing.T) {
	routes := miscRoutes(t)
	if !routes["GET /api/permissions"] {
		t.Error("GET /api/permissions harus tetap ada")
	}
	for _, route := range []string{
		"POST /api/permissions",
		"PUT /api/permissions/{id}",
		"DELETE /api/permissions/{id}",
	} {
		if routes[route] {
			t.Errorf("route mutasi permission masih terdaftar: %s", route)
		}
	}
}
