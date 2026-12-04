package misc

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type userRow struct {
	ID              int64          `gorm:"column:id"`
	UUID            sql.NullString `gorm:"column:uuid"`
	Name            string         `gorm:"column:name"`
	Email           string         `gorm:"column:email"`
	EmailVerifiedAt sql.NullTime   `gorm:"column:email_verified_at"`
	EmployeeNumber  sql.NullString `gorm:"column:employee_number"`
	Phone           sql.NullString `gorm:"column:phone"`
	IsActive        bool           `gorm:"column:is_active"`
	LastLoginAt     sql.NullTime   `gorm:"column:last_login_at"`
	LastLoginIP     sql.NullString `gorm:"column:last_login_ip"`
	CreatedAt       sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt       sql.NullTime   `gorm:"column:updated_at"`
}

const userColumns = "id, uuid, name, email, email_verified_at, employee_number, phone, is_active, last_login_at, last_login_ip, created_at, updated_at"

func (row userRow) mapValue(withRelations bool, roles, permissions []httpx.H) httpx.H {
	out := httpx.H{
		"id":                row.ID,
		"uuid":              nullStr(row.UUID),
		"name":              row.Name,
		"email":             row.Email,
		"email_verified_at": nullTime(row.EmailVerifiedAt),
		"employee_number":   nullStr(row.EmployeeNumber),
		"phone":             nullStr(row.Phone),
		"is_active":         row.IsActive,
		"last_login_at":     nullTime(row.LastLoginAt),
		"last_login_ip":     nullStr(row.LastLoginIP),
		"created_at":        nullTime(row.CreatedAt),
		"updated_at":        nullTime(row.UpdatedAt),
	}
	if withRelations {
		out["roles"] = roles
		out["permissions"] = permissions
	}
	return out
}

func (h *handler) loadUserRoles(userID int64) []httpx.H {
	rows := []struct {
		ID        int64        `gorm:"column:id"`
		Name      string       `gorm:"column:name"`
		GuardName string       `gorm:"column:guard_name"`
		CreatedAt sql.NullTime `gorm:"column:created_at"`
		UpdatedAt sql.NullTime `gorm:"column:updated_at"`
	}{}
	_ = h.deps.DB.Table("roles r").
		Select("r.id, r.name, r.guard_name, r.created_at, r.updated_at").
		Joins("JOIN model_has_roles mr ON mr.role_id = r.id").
		Where("mr.model_type = ? AND mr.model_id = ?", auth.UserModelType, userID).
		Order("r.id ASC").Find(&rows).Error
	out := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		out = append(out, httpx.H{
			"id": row.ID, "name": row.Name, "guard_name": row.GuardName,
			"created_at": nullTime(row.CreatedAt), "updated_at": nullTime(row.UpdatedAt),
		})
	}
	return out
}

func (h *handler) loadUserPermissions(userID int64) []httpx.H {
	rows := []permissionRow{}
	_ = h.deps.DB.Table("permissions p").
		Select(permissionColumns).
		Joins("JOIN model_has_permissions mp ON mp.permission_id = p.id").
		Where("mp.model_type = ? AND mp.model_id = ?", auth.UserModelType, userID).
		Order("p.id ASC").Find(&rows).Error
	out := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.mapValue())
	}
	return out
}

func (h *handler) findUser(id int64) (*userRow, bool) {
	var row userRow
	err := h.deps.DB.Table("users").Select(userColumns).Where("id = ?", id).Take(&row).Error
	return &row, err == nil
}

func (h *handler) userHasRole(userID int64, roleName string) bool {
	var count int64
	_ = h.deps.DB.Raw(`SELECT COUNT(*) FROM roles r
		JOIN model_has_roles mr ON mr.role_id = r.id
		WHERE mr.model_type = ? AND mr.model_id = ? AND r.name = ?`,
		auth.UserModelType, userID, roleName).Scan(&count).Error
	return count > 0
}

func (h *handler) superadminCount() int64 {
	var count int64
	_ = h.deps.DB.Raw(`SELECT COUNT(*) FROM roles r
		JOIN model_has_roles mr ON mr.role_id = r.id
		WHERE mr.model_type = ? AND r.name = ?`,
		auth.UserModelType, "superadmin").Scan(&count).Error
	return count
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func actorIsSuperadmin(r *http.Request) bool {
	user := auth.UserFrom(r.Context())
	return user != nil && user.IsSuperadmin
}

// canManageSuperadminTarget prevents a delegated `admins` user from taking
// over a superadmin account or granting the superadmin role.
func canManageSuperadminTarget(actorSuper, targetSuper, addsSuperadmin bool) bool {
	return actorSuper || (!targetSuper && !addsSuperadmin)
}

func wouldRemoveLastSuperadmin(hasSuperadmin, removeSuperadmin bool, superadminCount int64) bool {
	return hasSuperadmin && removeSuperadmin && superadminCount <= 1
}

func wouldDeactivateSuperadmin(hasSuperadmin, requestedActive, currentlyActive bool) bool {
	return hasSuperadmin && !requestedActive && currentlyActive
}

func (h *handler) userHasPermission(userID int64, permission string) bool {
	var count int64
	_ = h.deps.DB.Raw(`SELECT COUNT(*) FROM (
		SELECT p.id FROM permissions p
		JOIN model_has_permissions mp ON mp.permission_id = p.id
		WHERE mp.model_type = ? AND mp.model_id = ? AND p.name = ?
		UNION
		SELECT p.id FROM permissions p
		JOIN role_has_permissions rp ON rp.permission_id = p.id
		JOIN model_has_roles mr ON mr.role_id = rp.role_id
		WHERE mr.model_type = ? AND mr.model_id = ? AND p.name = ?
	) x`, auth.UserModelType, userID, permission, auth.UserModelType, userID, permission).Scan(&count).Error
	return count > 0
}

func (h *handler) adminsIndex(w http.ResponseWriter, r *http.Request) {
	page, perPage := httpx.PageParams(r, 15)
	offset := (page - 1) * perPage
	q := h.deps.DB.Table("users")
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		like := likeContains(search)
		q = q.Where("(name LIKE ? OR email LIKE ?)", like, like)
	}
	var total int64
	q.Count(&total)
	rows := []userRow{}
	_ = q.Select(userColumns).Order("id ASC").Offset(offset).Limit(perPage).Find(&rows).Error

	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue(true, h.loadUserRoles(row.ID), h.loadUserPermissions(row.ID)))
	}
	if data == nil {
		data = []httpx.H{}
	}
	httpx.JSON(w, http.StatusOK, paginator(r, data, total, page, perPage))
}

func (h *handler) adminsStore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		IsActive *bool  `json:"is_active"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	fields := map[string][]string{}
	if strings.TrimSpace(req.Name) == "" {
		fields["name"] = []string{"The name field is required."}
	} else if len([]rune(req.Name)) > 255 {
		fields["name"] = []string{"The name may not be greater than 255 characters."}
	}
	if strings.TrimSpace(req.Email) == "" {
		fields["email"] = []string{"The email field is required."}
	} else if !strings.Contains(req.Email, "@") || len(req.Email) > 255 {
		fields["email"] = []string{"The email must be a valid email address."}
	} else {
		var count int64
		_ = h.deps.DB.Table("users").Where("email = ?", req.Email).Count(&count).Error
		if count > 0 {
			fields["email"] = []string{"The email has already been taken."}
		}
	}
	if len(req.Password) < 8 {
		fields["password"] = []string{"The password must be at least 8 characters."}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	err := h.deps.DB.Exec(`INSERT INTO users (uuid, name, email, password, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, NOW(), NOW())`, uuidV4(), req.Name, req.Email, string(hash), active).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Admin gagal disimpan.")
		return
	}
	var id int64
	_ = h.deps.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
	row, _ := h.findUser(id)
	h.writeAuditLog(r, "admin", "admin.create", "org", "users", id, nil, map[string]any{
		"name": req.Name, "email": req.Email, "is_active": active,
	})
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Admin created successfully",
		"data":    row.mapValue(false, nil, nil),
	})
}

func (h *handler) adminsUpdate(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	current, ok := h.findUser(id)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if !canManageSuperadminTarget(actorIsSuperadmin(r), h.userHasRole(id, "superadmin"), false) {
		httpx.Err(w, http.StatusForbidden, "Hanya superadmin yang dapat mengubah akun superadmin.")
		return
	}
	var raw map[string]json.RawMessage
	if herr := decodeJSON(r, &raw); herr != nil {
		herr.write(w)
		return
	}
	fields := map[string][]string{}
	updates := map[string]any{"updated_at": nowTime()}
	if v, ok := raw["name"]; ok {
		var name string
		_ = json.Unmarshal(v, &name)
		if strings.TrimSpace(name) == "" {
			fields["name"] = []string{"The name field is required."}
		} else if len([]rune(name)) > 255 {
			fields["name"] = []string{"The name may not be greater than 255 characters."}
		} else {
			updates["name"] = name
		}
	}
	if v, ok := raw["email"]; ok {
		var email string
		_ = json.Unmarshal(v, &email)
		if strings.TrimSpace(email) == "" || !strings.Contains(email, "@") || len(email) > 255 {
			fields["email"] = []string{"The email must be a valid email address."}
		} else {
			var count int64
			_ = h.deps.DB.Table("users").Where("email = ? AND id <> ?", email, id).Count(&count).Error
			if count > 0 {
				fields["email"] = []string{"The email has already been taken."}
			} else {
				updates["email"] = email
			}
		}
	}
	if v, ok := raw["password"]; ok {
		var password *string
		_ = json.Unmarshal(v, &password)
		if password != nil && *password != "" {
			if len(*password) < 8 {
				fields["password"] = []string{"The password must be at least 8 characters."}
			} else {
				hash, _ := bcrypt.GenerateFromPassword([]byte(*password), 12)
				updates["password"] = string(hash)
			}
		}
	}
	if v, ok := raw["is_active"]; ok {
		var active *bool
		_ = json.Unmarshal(v, &active)
		if active != nil {
			if wouldDeactivateSuperadmin(h.userHasRole(id, "superadmin"), *active, current.IsActive) {
				httpx.Err(w, http.StatusForbidden, "Superadmin tidak dapat dinonaktifkan.")
				return
			}
			updates["is_active"] = *active
		}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	if err := h.deps.DB.Table("users").Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Admin gagal disimpan.")
		return
	}
	auditNew := map[string]any{}
	for key, value := range updates {
		if key != "password" {
			auditNew[key] = value
		}
	}
	h.writeAuditLog(r, "admin", "admin.update", "org", "users", id, current.mapValue(false, nil, nil), auditNew)
	row, _ := h.findUser(id)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Admin updated successfully",
		"data":    row.mapValue(false, nil, nil),
	})
}

func (h *handler) adminsDestroy(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	current, ok := h.findUser(id)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if h.userHasPermission(id, "manage admins") || h.userHasRole(id, "superadmin") {
		httpx.Err(w, http.StatusForbidden, "Akun administrator sistem tidak dapat dihapus.")
		return
	}
	_ = h.deps.DB.Exec("DELETE FROM permission_scopes WHERE subject_type = ? AND subject_id = ?", "user", id).Error
	_ = h.deps.DB.Exec("DELETE FROM personal_access_tokens WHERE tokenable_type = ? AND tokenable_id = ?", auth.UserModelType, id).Error
	_ = h.deps.DB.Exec("DELETE FROM model_has_roles WHERE model_type = ? AND model_id = ?", auth.UserModelType, id).Error
	_ = h.deps.DB.Exec("DELETE FROM model_has_permissions WHERE model_type = ? AND model_id = ?", auth.UserModelType, id).Error
	_ = h.deps.DB.Exec("DELETE FROM push_subscriptions WHERE subscribable_type = ? AND subscribable_id = ?", auth.UserModelType, id).Error
	if err := h.deps.DB.Exec("DELETE FROM users WHERE id = ?", id).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Admin gagal dihapus.")
		return
	}
	h.writeAuditLog(r, "admin", "admin.delete", "org", "users", id, current.mapValue(false, nil, nil), nil)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Admin deleted successfully"})
}

func (h *handler) adminsSyncRoles(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	if _, ok := h.findUser(id); !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var raw map[string]json.RawMessage
	if herr := decodeJSON(r, &raw); herr != nil {
		herr.write(w)
		return
	}
	fields := map[string][]string{}
	oldRoles := h.loadUserRoles(id)
	oldPermissions := h.loadUserPermissions(id)

	if v, ok := raw["roles"]; ok {
		var names []string
		_ = json.Unmarshal(v, &names)
		if !canManageSuperadminTarget(actorIsSuperadmin(r), h.userHasRole(id, "superadmin"), containsString(names, "superadmin")) {
			httpx.Err(w, http.StatusForbidden, "Hanya superadmin yang dapat mengubah role superadmin.")
			return
		}
		ids := make([]int64, 0, len(names))
		for _, name := range names {
			var roleID int64
			err := h.deps.DB.Table("roles").Select("id").Where("name = ?", name).Scan(&roleID).Error
			if err != nil || roleID == 0 {
				fields["roles"] = []string{"The selected roles is invalid."}
				break
			}
			ids = append(ids, roleID)
		}
		if len(fields) == 0 && wouldRemoveLastSuperadmin(
			h.userHasRole(id, "superadmin"),
			!containsString(names, "superadmin"),
			h.superadminCount(),
		) {
			fields["roles"] = []string{"Superadmin terakhir tidak boleh dicabut."}
		}
		if len(fields) == 0 {
			_ = h.deps.DB.Exec("DELETE FROM model_has_roles WHERE model_type = ? AND model_id = ?", auth.UserModelType, id).Error
			for _, roleID := range ids {
				_ = h.deps.DB.Exec("INSERT INTO model_has_roles (role_id, model_type, model_id) VALUES (?, ?, ?)",
					roleID, auth.UserModelType, id).Error
			}
			h.writeAuditLog(r, "admin", "admin.sync_roles", "org", "users", id,
				map[string]any{"roles": oldRoles}, map[string]any{"roles": names})
		}
	}
	if v, ok := raw["permissions"]; ok && len(fields) == 0 {
		var names []string
		_ = json.Unmarshal(v, &names)
		ids := make([]int64, 0, len(names))
		for _, name := range names {
			var permID int64
			err := h.deps.DB.Table("permissions").Select("id").Where("name = ?", name).Scan(&permID).Error
			if err != nil || permID == 0 {
				fields["permissions"] = []string{"The selected permissions is invalid."}
				break
			}
			ids = append(ids, permID)
		}
		if len(fields) == 0 {
			_ = h.deps.DB.Exec("DELETE FROM model_has_permissions WHERE model_type = ? AND model_id = ?", auth.UserModelType, id).Error
			for _, permID := range ids {
				_ = h.deps.DB.Exec("INSERT INTO model_has_permissions (permission_id, model_type, model_id) VALUES (?, ?, ?)",
					permID, auth.UserModelType, id).Error
			}
			h.writeAuditLog(r, "admin", "admin.sync_permissions", "org", "users", id,
				map[string]any{"permissions": oldPermissions}, map[string]any{"permissions": names})
		}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	row, _ := h.findUser(id)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Roles and permissions synced successfully",
		"data":    row.mapValue(true, h.loadUserRoles(id), h.loadUserPermissions(id)),
	})
}

// --- roles ----------------------------------------------------------------

type roleRow struct {
	ID               int64        `gorm:"column:id"`
	Name             string       `gorm:"column:name"`
	GuardName        string       `gorm:"column:guard_name"`
	PermissionsCount int64        `gorm:"column:permissions_count"`
	ScopesCount      int64        `gorm:"column:scopes_count"`
	UsersCount       int64        `gorm:"column:users_count"`
	CreatedAt        sql.NullTime `gorm:"column:created_at"`
	UpdatedAt        sql.NullTime `gorm:"column:updated_at"`
}

const roleColumns = "r.id, r.name, r.guard_name, " +
	"(SELECT COUNT(*) FROM role_has_permissions rp WHERE rp.role_id = r.id) AS permissions_count, " +
	"(SELECT COUNT(*) FROM permission_scopes ps WHERE ps.subject_type = 'role' AND ps.subject_id = r.id AND ps.scope > 0) AS scopes_count, " +
	"(SELECT COUNT(*) FROM model_has_roles mr WHERE mr.role_id = r.id) AS users_count, " +
	"r.created_at, r.updated_at"

func (row roleRow) mapValue() httpx.H {
	scopesCount := row.ScopesCount
	if row.Name == "superadmin" {
		// Superadmin has no scope rows; report the catalog size instead of 0.
		scopesCount = int64(len(auth.Resources()))
	}
	return httpx.H{
		"id": row.ID, "name": row.Name, "guard_name": row.GuardName,
		"permissions_count": row.PermissionsCount,
		"scopes_count":      scopesCount,
		"users_count":       row.UsersCount,
		"created_at":        nullTime(row.CreatedAt), "updated_at": nullTime(row.UpdatedAt),
	}
}

func (h *handler) rolesIndex(w http.ResponseWriter, r *http.Request) {
	all := isTruthy(r.URL.Query().Get("all"))
	page, perPage := httpx.PageParams(r, 20)
	offset := (page - 1) * perPage
	q := h.deps.DB.Table("roles r")
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		q = q.Where("r.name LIKE ?", likeContains(search))
	}
	var total int64
	q.Count(&total)
	rows := []roleRow{}
	query := q.Select(roleColumns).Order("r.id ASC")
	if !all {
		query = query.Offset(offset).Limit(perPage)
	}
	_ = query.Find(&rows).Error
	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	if all {
		httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
		return
	}
	httpx.JSON(w, http.StatusOK, paginator(r, data, total, page, perPage))
}

func (h *handler) rolesStore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string  `json:"name"`
		GuardName *string `json:"guard_name"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	fields := map[string][]string{}
	if strings.TrimSpace(req.Name) == "" {
		fields["name"] = []string{"The name field is required."}
	} else if len([]rune(req.Name)) > 255 {
		fields["name"] = []string{"The name may not be greater than 255 characters."}
	} else {
		var count int64
		_ = h.deps.DB.Table("roles").Where("name = ?", req.Name).Count(&count).Error
		if count > 0 {
			fields["name"] = []string{"The name has already been taken."}
		}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	guard := "web"
	if req.GuardName != nil && *req.GuardName != "" {
		guard = *req.GuardName
	}
	err := h.deps.DB.Exec("INSERT INTO roles (name, guard_name, created_at, updated_at) VALUES (?, ?, NOW(), NOW())",
		req.Name, guard).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Role gagal disimpan.")
		return
	}
	var id int64
	_ = h.deps.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
	h.writeAuditLog(r, "admin", "role.create", "org", "roles", id, nil, map[string]any{
		"name": req.Name, "guard_name": guard,
	})
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Role created successfully",
		"data":    httpx.H{"id": id, "name": req.Name, "guard_name": guard, "permissions_count": 0},
	})
}

func (h *handler) findRole(id int64) (*roleRow, bool) {
	var row roleRow
	err := h.deps.DB.Table("roles r").Select(roleColumns).Where("r.id = ?", id).Take(&row).Error
	return &row, err == nil
}

func (h *handler) rolesUpdate(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	existing, ok := h.findRole(id)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var req struct {
		Name      string  `json:"name"`
		GuardName *string `json:"guard_name"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	fields := map[string][]string{}
	if strings.TrimSpace(req.Name) == "" {
		fields["name"] = []string{"The name field is required."}
	} else {
		var count int64
		_ = h.deps.DB.Table("roles").Where("name = ? AND id <> ?", req.Name, id).Count(&count).Error
		if count > 0 {
			fields["name"] = []string{"The name has already been taken."}
		}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	if existing.Name == "superadmin" && req.Name != "superadmin" {
		httpx.Err(w, http.StatusForbidden, "Cannot change superadmin role name")
		return
	}
	if existing.Name == "management" && req.Name != "management" {
		httpx.Err(w, http.StatusForbidden, "Cannot change management role name")
		return
	}
	updates := map[string]any{"name": req.Name, "updated_at": nowTime()}
	if req.GuardName != nil && *req.GuardName != "" {
		updates["guard_name"] = *req.GuardName
	}
	if err := h.deps.DB.Table("roles").Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Role gagal disimpan.")
		return
	}
	h.writeAuditLog(r, "admin", "role.update", "org", "roles", id, existing.mapValue(), updates)
	row, _ := h.findRole(id)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Role updated successfully",
		"data":    row.mapValue(),
	})
}

func (h *handler) rolesDestroy(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	existing, ok := h.findRole(id)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if existing.Name == "superadmin" {
		httpx.Err(w, http.StatusForbidden, "Cannot delete superadmin role")
		return
	}
	var used int64
	_ = h.deps.DB.Table("model_has_roles").Where("role_id = ?", id).Count(&used).Error
	if used > 0 {
		httpx.Validation(w, map[string][]string{
			"role": {"Role masih dipakai user. Pindahkan user ke role lain terlebih dulu."},
		})
		return
	}
	_ = h.deps.DB.Exec("DELETE FROM permission_scopes WHERE subject_type = ? AND subject_id = ?", "role", id).Error
	_ = h.deps.DB.Exec("DELETE FROM model_has_roles WHERE role_id = ?", id).Error
	_ = h.deps.DB.Exec("DELETE FROM role_has_permissions WHERE role_id = ?", id).Error
	if err := h.deps.DB.Exec("DELETE FROM roles WHERE id = ?", id).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Role gagal dihapus.")
		return
	}
	h.writeAuditLog(r, "admin", "role.delete", "org", "roles", id, existing.mapValue(), nil)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Role deleted successfully"})
}

// --- permissions ----------------------------------------------------------

type permissionRow struct {
	ID        int64          `gorm:"column:id"`
	Name      string         `gorm:"column:name"`
	GuardName string         `gorm:"column:guard_name"`
	Group     sql.NullString `gorm:"column:group"`
	Label     sql.NullString `gorm:"column:label"`
	Resource  sql.NullString `gorm:"column:resource"`
	Action    sql.NullString `gorm:"column:action"`
	Source    string         `gorm:"column:source"`
	IsCustom  bool           `gorm:"column:is_custom"`
	CreatedAt sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt sql.NullTime   `gorm:"column:updated_at"`
}

const permissionColumns = "p.id, p.name, p.guard_name, p.`group`, p.label, p.resource, p.action, p.source, p.is_custom, p.created_at, p.updated_at"

func (row permissionRow) mapValue() httpx.H {
	return httpx.H{
		"id": row.ID, "name": row.Name, "guard_name": row.GuardName,
		"group": nullStr(row.Group), "label": nullStr(row.Label),
		"resource": nullStr(row.Resource), "action": nullStr(row.Action),
		"source": row.Source, "is_custom": row.IsCustom,
		"created_at": nullTime(row.CreatedAt), "updated_at": nullTime(row.UpdatedAt),
	}
}

func (h *handler) permissionsIndex(w http.ResponseWriter, r *http.Request) {
	all := isTruthy(r.URL.Query().Get("all"))
	page, perPage := httpx.PageParams(r, 50)
	offset := (page - 1) * perPage
	q := h.deps.DB.Table("permissions p")
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		q = q.Where("p.name LIKE ?", likeContains(search))
	}
	var total int64
	q.Count(&total)
	rows := []permissionRow{}
	query := q.Select(permissionColumns).Order("p.id ASC")
	if !all {
		query = query.Offset(offset).Limit(perPage)
	}
	_ = query.Find(&rows).Error
	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		data = append(data, row.mapValue())
	}
	if all {
		httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
		return
	}
	httpx.JSON(w, http.StatusOK, paginator(r, data, total, page, perPage))
}

func isTruthy(v string) bool {
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}
