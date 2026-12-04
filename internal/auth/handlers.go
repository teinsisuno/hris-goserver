package auth

import (
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"time"

	"hris/internal/httpx"
)

type LoginLimiter struct {
	mu      sync.Mutex
	entries map[string][]time.Time
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{entries: map[string][]time.Time{}}
}

func (l *LoginLimiter) Allow(key string, limit int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-window)
	list := l.entries[key]
	kept := list[:0]
	for _, t := range list {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		l.entries[key] = kept
		return false
	}
	l.entries[key] = append(kept, now)
	return true
}

func ClientIP(r *http.Request) string {
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (m *Manager) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.Validation(w, map[string][]string{"email": {"Email atau password tidak valid."}})
		return
	}
	if req.Email == "" {
		httpx.Validation(w, map[string][]string{"email": {"The email field is required."}})
		return
	}
	if req.Password == "" {
		httpx.Validation(w, map[string][]string{"password": {"The password field is required."}})
		return
	}

	var row struct {
		ID       int64  `gorm:"column:id"`
		Password string `gorm:"column:password"`
		IsActive bool   `gorm:"column:is_active"`
	}
	err := m.DB.Table("users").
		Select("id, password, is_active").
		Where("email = ? AND deleted_at IS NULL", req.Email).
		Take(&row).Error
	if err != nil || !CheckPassword(row.Password, req.Password) {
		httpx.Validation(w, map[string][]string{"email": {"Email atau password tidak valid."}})
		return
	}
	if !row.IsActive {
		httpx.Validation(w, map[string][]string{"email": {"Akun Anda dinonaktifkan. Hubungi administrator."}})
		return
	}
	if !m.HasAnyPermission(row.ID) {
		httpx.Validation(w, map[string][]string{"email": {"Akses ditolak. Gunakan aplikasi mobile untuk login."}})
		return
	}

	ttl := 12 * time.Hour
	if req.Remember {
		ttl = 168 * time.Hour
	}
	token, err := m.CreateToken(row.ID, "api-token", ttl)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat token.")
		return
	}
	m.TouchLogin(row.ID, ClientIP(r))

	user, err := m.LoadUser(row.ID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat user.")
		return
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"token": token,
		"user":  AuthResource(user),
	})
}

func (m *Manager) HandleUser(w http.ResponseWriter, r *http.Request) {
	user := UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": AuthResource(user)})
}

func (m *Manager) HandleLogout(w http.ResponseWriter, r *http.Request) {
	m.DeleteToken(Bearer(r))
	httpx.OK(w, "Berhasil logout.")
}

func (m *Manager) HandleLogoutAll(w http.ResponseWriter, r *http.Request) {
	user := UserFrom(r.Context())
	if user != nil {
		m.DeleteAllTokens(user.ID)
	}
	httpx.OK(w, "Berhasil logout dari semua perangkat.")
}

func AuthResource(u *User) httpx.H {
	home := any(nil)
	if u.IsSuperadmin || u.CanScope("admin.dashboard", ScopeView) {
		home = "admin"
	} else if u.CanScope("supervisor.dashboard", ScopeView) {
		home = "supervisor"
	}
	perms := u.Permissions
	if perms == nil {
		perms = []string{}
	}
	roles := u.Roles
	if roles == nil {
		roles = []string{}
	}
	return httpx.H{
		"id":              u.ID,
		"name":            u.Name,
		"email":           u.Email,
		"employee_number": u.EmployeeNumber,
		"phone":           u.Phone,
		"roles":           roles,
		"permissions":     perms,
		"scopes":          scopeMapJSON(u.Scopes),
		"home_dashboard":  home,
		"is_superadmin":   u.IsSuperadmin,
		"can": httpx.H{
			"switch_application": u.CanScope("dashboard.switch", ScopeView),
		},
		"is_active": u.IsActive,
	}
}
