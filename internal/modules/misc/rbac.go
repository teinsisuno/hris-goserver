package misc

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"hris/internal/auth"
	"hris/internal/httpx"
)

func (h *handler) rbacResources(w http.ResponseWriter, _ *http.Request) {
	data := make([]httpx.H, 0, len(auth.Resources()))
	for _, resource := range auth.Resources() {
		data = append(data, httpx.H{
			"key":          resource.Key,
			"label":        resource.Label,
			"module":       resource.Module,
			"allow_create": resource.AllowCreate,
			"allow_update": resource.AllowUpdate,
			"allow_delete": resource.AllowDelete,
			"scope_mask":   int(resource.ScopeMask()),
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) roleScopesShow(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	role, ok := h.findRole(id)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	scopes, err := h.roleEffectiveScopes(role)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat hak akses role.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"role":   httpx.H{"id": role.ID, "name": role.Name},
		"scopes": scopeJSON(scopes),
	}})
}

func (h *handler) roleScopesUpdate(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	role, ok := h.findRole(id)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if role.Name == "superadmin" {
		httpx.Err(w, http.StatusForbidden, "Superadmin selalu memiliki akses penuh.")
		return
	}
	var req struct {
		Scopes map[string]int `json:"scopes"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	if req.Scopes == nil {
		httpx.Validation(w, map[string][]string{"scopes": {"Field scopes wajib diisi."}})
		return
	}
	scopes, fields := parseScopeMap(req.Scopes, role.Name == "management")
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	old, _ := h.deps.Auth.RoleScopes(id)
	if err := h.deps.Auth.SetRoleScopes(id, scopes); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan hak akses role.")
		return
	}
	h.writeRBACAudit(r, "role.scopes.update", "roles", id, old, scopes)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Hak akses role berhasil disimpan.",
		"data": httpx.H{
			"role":   httpx.H{"id": role.ID, "name": role.Name},
			"scopes": scopeJSON(scopes),
		},
	})
}

func (h *handler) userScopesShow(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	if _, ok := h.findUser(id); !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	roles := h.roleNamesForUser(id)
	defaults, overrides, effective, err := h.deps.Auth.UserScopeDetail(id, roles)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat hak akses user.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"user":      httpx.H{"id": id, "roles": roles},
		"defaults":  scopeJSON(defaults),
		"overrides": scopeJSON(overrides),
		"effective": scopeJSON(effective),
	}})
}

func (h *handler) userScopesUpdate(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	if _, ok := h.findUser(id); !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	roles := h.roleNamesForUser(id)
	for _, role := range roles {
		if role == "superadmin" {
			httpx.Err(w, http.StatusForbidden, "Superadmin selalu memiliki akses penuh.")
			return
		}
	}
	management := false
	for _, role := range roles {
		if role == "management" {
			management = true
		}
	}
	var req struct {
		Scopes map[string]int `json:"scopes"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	if req.Scopes == nil {
		httpx.Validation(w, map[string][]string{"scopes": {"Field scopes wajib diisi."}})
		return
	}
	scopes, fields := parseScopeMap(req.Scopes, management)
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	_, old, _, err := h.deps.Auth.UserScopeDetail(id, roles)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat hak akses user.")
		return
	}
	if err := h.deps.Auth.SetUserScopes(id, scopes); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan hak akses user.")
		return
	}
	h.writeRBACAudit(r, "user.scopes.update", "users", id, old, scopes)
	_, overrides, effective, _ := h.deps.Auth.UserScopeDetail(id, roles)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Hak akses user berhasil disimpan.",
		"data": httpx.H{
			"user":      httpx.H{"id": id, "roles": roles},
			"overrides": scopeJSON(overrides),
			"effective": scopeJSON(effective),
		},
	})
}

func (h *handler) roleEffectiveScopes(role *roleRow) (map[string]auth.Scope, error) {
	if role.Name == "superadmin" {
		return auth.CatalogAllScopes(), nil
	}
	scopes, err := h.deps.Auth.RoleScopes(role.ID)
	if err != nil {
		return nil, err
	}
	if role.Name == "management" {
		for resource, scope := range scopes {
			scopes[resource] = scope & auth.ScopeView
		}
	}
	return scopes, nil
}

func (h *handler) roleNamesForUser(userID int64) []string {
	roles := []string{}
	_ = h.deps.DB.Raw(`SELECT r.name FROM roles r
		JOIN model_has_roles mr ON mr.role_id = r.id
		WHERE mr.model_type = ? AND mr.model_id = ? ORDER BY r.id`,
		auth.UserModelType, userID).Scan(&roles).Error
	return roles
}

// parseScopeMap validates every resource/bit against the catalog and enforces
// the V rule. management may only receive View.
func parseScopeMap(input map[string]int, management bool) (map[string]auth.Scope, map[string][]string) {
	out := map[string]auth.Scope{}
	fields := map[string][]string{}
	for resource, raw := range input {
		entry, ok := auth.LookupResource(resource)
		if !ok {
			fields[resource] = []string{"Resource tidak dikenal."}
			continue
		}
		if raw < 0 || raw > int(auth.ScopeAll) {
			fields[resource] = []string{"Nilai scope tidak valid."}
			continue
		}
		scope := auth.Scope(raw)
		if scope&^entry.ScopeMask() != 0 {
			fields[resource] = []string{"Aksi tidak didukung resource ini."}
			continue
		}
		if scope != 0 && !scope.Has(auth.ScopeView) {
			fields[resource] = []string{"View wajib aktif sebelum Create/Update/Delete."}
			continue
		}
		if management && scope&^auth.ScopeView != 0 {
			fields[resource] = []string{"Management hanya boleh View."}
			continue
		}
		out[resource] = scope
	}
	return out, fields
}

func scopeJSON(scopes map[string]auth.Scope) map[string]int {
	out := make(map[string]int, len(scopes))
	for resource, scope := range scopes {
		out[resource] = int(scope)
	}
	return out
}

func (h *handler) writeRBACAudit(r *http.Request, action, modelType string, modelID int64, old, new map[string]auth.Scope) {
	h.writeAuditLog(r, "rbac", action, "org", modelType, modelID, scopeJSON(old), scopeJSON(new))
}

func (h *handler) writeAuditLog(r *http.Request, contextName, action, module, modelType string, modelID int64, oldValue, newValue any) {
	oldJSON, _ := json.Marshal(oldValue)
	newJSON, _ := json.Marshal(newValue)
	var userID any
	if user := auth.UserFrom(r.Context()); user != nil {
		userID = user.ID
	}
	err := h.deps.DB.Exec(`INSERT INTO audit_logs
		(uuid, `+"`context`"+`, user_id, action, module, model_type, model_id, old_values, new_values, ip_address, user_agent, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuidV4(), contextName, userID, action, module, modelType, modelID,
		string(oldJSON), string(newJSON), auth.ClientIP(r), strings.TrimSpace(r.UserAgent())).Error
	if err != nil {
		log.Printf("%s audit: %v", contextName, err)
	}
}
