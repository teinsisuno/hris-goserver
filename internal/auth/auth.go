package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const UserModelType = `App\Core\Modules\Auth\Models\User`

type User struct {
	ID             int64            `json:"id"`
	UUID           string           `json:"uuid"`
	Name           string           `json:"name"`
	Email          string           `json:"email"`
	EmployeeNumber *string          `json:"employee_number"`
	Phone          *string          `json:"phone"`
	IsActive       bool             `json:"is_active"`
	IsSuperadmin   bool             `json:"is_superadmin"`
	Roles          []string         `json:"roles"`
	Permissions    []string         `json:"permissions"`
	Scopes         map[string]Scope `json:"scopes"`
}

func (u *User) Can(permission string) bool {
	if u == nil {
		return false
	}
	// Superadmin is full-system for legacy guards too, not only scope guards.
	if u.IsSuperadmin {
		return true
	}
	for _, p := range u.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}

func (u *User) HasRole(name string) bool {
	if u == nil {
		return false
	}
	return hasRole(u.Roles, name)
}

func (u *User) CanScope(resource string, scope Scope) bool {
	if u == nil {
		return false
	}
	// Superadmin is full-system: no permission rows or checkboxes required.
	if u.IsSuperadmin {
		return true
	}
	return u.Scopes[resource].Has(scope)
}

func (u *User) CanAnyScope(resource string, scopes ...Scope) bool {
	for _, scope := range scopes {
		if u.CanScope(resource, scope) {
			return true
		}
	}
	return false
}

type Manager struct {
	DB *gorm.DB
}

func NewManager(db *gorm.DB) *Manager { return &Manager{DB: db} }

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// Authenticate resolves a Sanctum-style bearer token: "<id>|<plaintext>".
func (m *Manager) Authenticate(raw string) (*User, error) {
	if raw == "" {
		return nil, fmt.Errorf("missing token")
	}
	idPart, plain, ok := strings.Cut(raw, "|")
	if !ok {
		return nil, fmt.Errorf("invalid token format")
	}
	var tokenID int64
	if _, err := fmt.Sscanf(idPart, "%d", &tokenID); err != nil {
		return nil, fmt.Errorf("invalid token id")
	}

	var row struct {
		TokenableID int64        `gorm:"column:tokenable_id"`
		Token       string       `gorm:"column:token"`
		Tokenable   string       `gorm:"column:tokenable_type"`
		ExpiresAt   sql.NullTime `gorm:"column:expires_at"`
	}
	err := m.DB.Table("personal_access_tokens").
		Select("tokenable_id, token, tokenable_type, expires_at").
		Where("id = ?", tokenID).
		Take(&row).Error
	if err != nil {
		return nil, fmt.Errorf("token not found")
	}
	if row.Tokenable != UserModelType {
		return nil, fmt.Errorf("invalid token owner")
	}
	if row.Token != hashToken(plain) {
		return nil, fmt.Errorf("invalid token")
	}
	if row.ExpiresAt.Valid && row.ExpiresAt.Time.Before(time.Now()) {
		return nil, fmt.Errorf("token expired")
	}

	_ = m.DB.Table("personal_access_tokens").Where("id = ?", tokenID).
		Update("last_used_at", time.Now()).Error

	return m.LoadUser(row.TokenableID)
}

func (m *Manager) LoadUser(id int64) (*User, error) {
	var row struct {
		ID             int64          `gorm:"column:id"`
		UUID           sql.NullString `gorm:"column:uuid"`
		Name           string         `gorm:"column:name"`
		Email          string         `gorm:"column:email"`
		EmployeeNumber sql.NullString `gorm:"column:employee_number"`
		Phone          sql.NullString `gorm:"column:phone"`
		IsActive       bool           `gorm:"column:is_active"`
	}
	err := m.DB.Table("users").
		Select("id, uuid, name, email, employee_number, phone, is_active").
		Where("id = ? AND deleted_at IS NULL", id).
		Take(&row).Error
	if err != nil {
		return nil, err
	}

	u := &User{ID: row.ID, Name: row.Name, Email: row.Email, IsActive: row.IsActive}
	if row.UUID.Valid {
		u.UUID = row.UUID.String
	}
	if row.EmployeeNumber.Valid {
		u.EmployeeNumber = &row.EmployeeNumber.String
	}
	if row.Phone.Valid {
		u.Phone = &row.Phone.String
	}
	u.Roles = m.rolesFor(id)
	u.Permissions = m.permissionsFor(id)
	u.IsSuperadmin = hasRole(u.Roles, "superadmin")
	u.Scopes, _ = m.loadEffectiveScopes(id, u.Roles)
	return u, nil
}

func (m *Manager) rolesFor(userID int64) []string {
	var names []string
	m.DB.Raw(`SELECT r.name FROM roles r
		JOIN model_has_roles mr ON mr.role_id = r.id
		WHERE mr.model_type = ? AND mr.model_id = ?`, UserModelType, userID).Scan(&names)
	if names == nil {
		names = []string{}
	}
	return names
}

func (m *Manager) permissionsFor(userID int64) []string {
	var names []string
	m.DB.Raw(`SELECT DISTINCT p.name FROM permissions p
		JOIN model_has_permissions mp ON mp.permission_id = p.id
		WHERE mp.model_type = ? AND mp.model_id = ?
		UNION
		SELECT DISTINCT p.name FROM permissions p
		JOIN role_has_permissions rp ON rp.permission_id = p.id
		JOIN model_has_roles mr ON mr.role_id = rp.role_id
		WHERE mr.model_type = ? AND mr.model_id = ?`,
		UserModelType, userID, UserModelType, userID).Scan(&names)
	if names == nil {
		names = []string{}
	}
	return names
}

func (m *Manager) HasAnyPermission(userID int64) bool {
	if len(m.permissionsFor(userID)) > 0 {
		return true
	}
	roles := m.rolesFor(userID)
	if hasRole(roles, "superadmin") {
		return true
	}
	scopes, _ := m.loadEffectiveScopes(userID, roles)
	return len(scopes) > 0
}

// CheckPassword verifies a Laravel bcrypt hash. Laravel uses the $2y$ variant,
// which Go's bcrypt rejects, so the prefix is normalized first.
func CheckPassword(hash, password string) bool {
	if strings.HasPrefix(hash, "$2y$") {
		hash = "$2a$" + hash[4:]
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

const tokenAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func randomString(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = tokenAlphabet[int(b)%len(tokenAlphabet)]
	}
	return string(out)
}

// CreateToken inserts a personal access token and returns "<id>|<plaintext>".
func (m *Manager) CreateToken(userID int64, name string, ttl time.Duration) (string, error) {
	plain := randomString(40)
	expires := time.Now().Add(ttl)
	res := m.DB.Exec(`INSERT INTO personal_access_tokens
		(tokenable_type, tokenable_id, name, token, abilities, expires_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		UserModelType, userID, name, hashToken(plain), `["*"]`, expires)
	if res.Error != nil {
		return "", res.Error
	}
	var tokenID int64
	if err := m.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&tokenID).Error; err != nil {
		return "", err
	}
	return fmt.Sprintf("%d|%s", tokenID, plain), nil
}

func (m *Manager) DeleteToken(raw string) {
	idPart, _, ok := strings.Cut(raw, "|")
	if !ok {
		return
	}
	var tokenID int64
	if _, err := fmt.Sscanf(idPart, "%d", &tokenID); err == nil {
		m.DB.Exec("DELETE FROM personal_access_tokens WHERE id = ?", tokenID)
	}
}

func (m *Manager) DeleteAllTokens(userID int64) {
	m.DB.Exec("DELETE FROM personal_access_tokens WHERE tokenable_type = ? AND tokenable_id = ?", UserModelType, userID)
}

func (m *Manager) TouchLogin(userID int64, ip string) {
	m.DB.Exec("UPDATE users SET last_login_at = NOW(), last_login_ip = ? WHERE id = ?", ip, userID)
}
