// Command migrate-scopes memigrasikan permission string lama ke tabel
// permission_scopes (V/C/U/D). Perintah ini adalah satu-satunya jembatan dari
// model lama; runtime tidak melakukan fallback ke permission string.
package main

import (
	"flag"
	"fmt"
	"log"
	"sort"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/db"
)

type roleRow struct {
	ID   int64  `gorm:"column:id"`
	Name string `gorm:"column:name"`
}

type rolePermissionRow struct {
	RoleID int64  `gorm:"column:role_id"`
	Name   string `gorm:"column:name"`
}

type userRoleRow struct {
	UserID int64 `gorm:"column:user_id"`
	RoleID int64 `gorm:"column:role_id"`
}

type userPermissionRow struct {
	UserID int64  `gorm:"column:user_id"`
	Name   string `gorm:"column:name"`
}

func main() {
	dryRun := flag.Bool("dry-run", false, "hanya tampilkan laporan, tidak menulis")
	apply := flag.Bool("apply", false, "tulis hasil migrasi")
	report := flag.Bool("report", false, "tampilkan daftar permission yang tidak dikenal/ditunda")
	allowUnknown := flag.Bool("allow-unknown", false, "tetap apply walau ada permission tak dikenal")
	preserveExisting := flag.Bool("preserve-existing", true, "hanya tambah baris yang belum ada; jangan menimpa pengaturan manual")
	overwrite := flag.Bool("overwrite", false, "timpa baris yang sudah ada (perilaku lama)")
	flag.Parse()
	if *overwrite {
		*preserveExisting = false
	}

	if *apply && *dryRun {
		log.Fatal("pilih salah satu: -dry-run atau -apply")
	}
	if !*apply {
		*dryRun = true
	}

	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	manager := auth.NewManager(gdb)

	var roles []roleRow
	if err := gdb.Table("roles").Select("id, name").Order("id").Find(&roles).Error; err != nil {
		log.Fatalf("roles: %v", err)
	}
	roleNames := map[int64]string{}
	for _, role := range roles {
		roleNames[role.ID] = role.Name
	}

	var rolePermissions []rolePermissionRow
	if err := gdb.Table("permissions p").
		Select("rp.role_id, p.name").
		Joins("JOIN role_has_permissions rp ON rp.permission_id = p.id").
		Order("rp.role_id, p.id").Scan(&rolePermissions).Error; err != nil {
		log.Fatalf("role permissions: %v", err)
	}

	var userRoles []userRoleRow
	if err := gdb.Table("model_has_roles").
		Select("model_id AS user_id, role_id").
		Where("model_type = ?", auth.UserModelType).
		Order("model_id, role_id").Scan(&userRoles).Error; err != nil {
		log.Fatalf("user roles: %v", err)
	}

	var userPermissions []userPermissionRow
	if err := gdb.Table("permissions p").
		Select("mp.model_id AS user_id, p.name").
		Joins("JOIN model_has_permissions mp ON mp.permission_id = p.id").
		Where("mp.model_type = ?", auth.UserModelType).
		Order("mp.model_id, p.id").Scan(&userPermissions).Error; err != nil {
		log.Fatalf("user permissions: %v", err)
	}

	rolePermNames := map[int64][]string{}
	unknown := map[string]int{}
	deferred := map[string]int{}
	retired := map[string]int{}
	for _, row := range rolePermissions {
		rolePermNames[row.RoleID] = append(rolePermNames[row.RoleID], row.Name)
		classify(row.Name, unknown, deferred, retired)
	}

	roleScopes := map[int64]map[string]auth.Scope{}
	roleRowsToWrite := 0
	for _, role := range roles {
		if role.Name == "superadmin" {
			continue
		}
		scopes := auth.CatalogOnlyScopes(auth.LegacyScopes(rolePermNames[role.ID]))
		if role.Name == "management" {
			scopes = viewOnly(scopes)
		}
		roleScopes[role.ID] = scopes
		roleRowsToWrite += len(scopes)
	}

	userDefaults := map[int64]map[string]auth.Scope{}
	for _, row := range userRoles {
		if userDefaults[row.UserID] == nil {
			userDefaults[row.UserID] = map[string]auth.Scope{}
		}
		for resource, scope := range roleScopes[row.RoleID] {
			userDefaults[row.UserID][resource] |= scope
		}
	}

	directPermNames := map[int64][]string{}
	for _, row := range userPermissions {
		directPermNames[row.UserID] = append(directPermNames[row.UserID], row.Name)
		classify(row.Name, unknown, deferred, retired)
	}

	userOverrides := map[int64]map[string]auth.Scope{}
	userRowsToWrite := 0
	for userID, names := range directPermNames {
		defaults := userDefaults[userID]
		if defaults == nil {
			defaults = map[string]auth.Scope{}
		}
		overrides := auth.UserMigrationOverrides(defaults, auth.CatalogOnlyScopes(auth.LegacyScopes(names)))
		if hasRole(userRoles, userID, "management", roleNames) {
			overrides = viewOnly(overrides)
		}
		if len(overrides) > 0 {
			userOverrides[userID] = overrides
			userRowsToWrite += len(overrides)
		}
	}

	type scopeKey struct {
		subjectType string
		subjectID   int64
		resource    string
	}
	var existingRows []struct {
		SubjectType string `gorm:"column:subject_type"`
		SubjectID   int64  `gorm:"column:subject_id"`
		Resource    string `gorm:"column:resource"`
	}
	if err := gdb.Table("permission_scopes").
		Select("subject_type, subject_id, resource").Scan(&existingRows).Error; err != nil {
		log.Fatalf("permission_scopes: %v", err)
	}
	existing := map[scopeKey]bool{}
	for _, row := range existingRows {
		existing[scopeKey{row.SubjectType, row.SubjectID, row.Resource}] = true
	}
	newRows, skippedRows := 0, 0
	count := func(subjectType string, subjectID int64, scopes map[string]auth.Scope) {
		for resource := range scopes {
			if existing[scopeKey{subjectType, subjectID, resource}] {
				skippedRows++
			} else {
				newRows++
			}
		}
	}
	for roleID, scopes := range roleScopes {
		count("role", roleID, scopes)
	}
	for userID, scopes := range userOverrides {
		count("user", userID, scopes)
	}

	fmt.Printf("roles=%d role_scope_rows=%d users_with_overrides=%d user_scope_rows=%d\n",
		len(roles), roleRowsToWrite, len(userOverrides), userRowsToWrite)
	mode := "preserve_existing"
	if !*preserveExisting {
		mode = "overwrite"
	}
	fmt.Printf("mode=%s new_scope_rows=%d existing_rows=%d\n", mode, newRows, skippedRows)
	fmt.Printf("unknown_permissions=%d deferred_permissions=%d retired_permissions=%d\n",
		len(unknown), len(deferred), len(retired))
	if *report {
		printMap("unknown", unknown)
		printMap("deferred (modul belum dimigrasikan)", deferred)
		printMap("retired (route/fitur dihapus)", retired)
		resourceRows := map[string]int{}
		for _, scopes := range roleScopes {
			for resource := range scopes {
				resourceRows["role:"+resource]++
			}
		}
		for _, scopes := range userOverrides {
			for resource := range scopes {
				resourceRows["user:"+resource]++
			}
		}
		printMap("baris per resource", resourceRows)
	}

	if len(unknown) > 0 && *apply && !*allowUnknown {
		log.Fatalf("ada %d permission tak dikenal; gunakan -allow-unknown hanya untuk investigasi", len(unknown))
	}

	if *dryRun {
		fmt.Println("dry-run: tidak ada baris yang ditulis")
		return
	}

	for roleID, scopes := range roleScopes {
		var err error
		if *preserveExisting {
			err = manager.InsertMissingRoleScopes(roleID, scopes)
		} else {
			err = manager.UpsertRoleScopes(roleID, scopes)
		}
		if err != nil {
			log.Fatalf("role %d: %v", roleID, err)
		}
	}
	for userID, scopes := range userOverrides {
		var err error
		if *preserveExisting {
			err = manager.InsertMissingUserScopes(userID, scopes)
		} else {
			err = manager.UpsertUserScopes(userID, scopes)
		}
		if err != nil {
			log.Fatalf("user %d: %v", userID, err)
		}
	}
	fmt.Println("apply: selesai")
}

func classify(permission string, unknown, deferred, retired map[string]int) {
	if auth.IsRetiredPermission(permission) {
		retired[permission]++
		return
	}
	entries := auth.PermissionScopes(permission)
	if len(entries) == 0 {
		unknown[permission]++
		return
	}
	for _, entry := range entries {
		if _, ok := auth.LookupResource(entry.Resource); !ok {
			deferred[permission]++
			return
		}
	}
}

func viewOnly(scopes map[string]auth.Scope) map[string]auth.Scope {
	out := make(map[string]auth.Scope, len(scopes))
	for resource, scope := range scopes {
		out[resource] = scope & auth.ScopeView
	}
	return out
}

func hasRole(rows []userRoleRow, userID int64, roleName string, names map[int64]string) bool {
	for _, row := range rows {
		if row.UserID == userID && names[row.RoleID] == roleName {
			return true
		}
	}
	return false
}

func printMap(label string, values map[string]int) {
	if len(values) == 0 {
		return
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fmt.Printf("%s:\n", label)
	for _, key := range keys {
		fmt.Printf("  %s (%d)\n", key, values[key])
	}
}
