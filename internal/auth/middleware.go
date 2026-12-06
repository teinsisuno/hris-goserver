package auth

import (
	"context"
	"net/http"
	"strings"

	"hris/internal/httpx"
)

type ctxKey struct{}

func WithUser(ctx context.Context, u *User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

func UserFrom(ctx context.Context) *User {
	u, _ := ctx.Value(ctxKey{}).(*User)
	return u
}

func Bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h == "" {
		return ""
	}
	if after, ok := strings.CutPrefix(h, "Bearer "); ok {
		return strings.TrimSpace(after)
	}
	return ""
}

func (m *Manager) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := Bearer(r)
		if raw == "" {
			httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
			return
		}
		user, err := m.Authenticate(raw)
		if err != nil {
			httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
			return
		}
		if !user.IsActive {
			httpx.Err(w, http.StatusUnauthorized, "Akun Anda dinonaktifkan.")
			return
		}
		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), user)))
	})
}

func RequirePermission(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := UserFrom(r.Context())
			if user == nil || !user.Can(permission) {
				httpx.Err(w, http.StatusForbidden, "This action is unauthorized.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func RequireAnyPermission(permissions ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := UserFrom(r.Context())
			if user != nil {
				for _, p := range permissions {
					if user.Can(p) {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			httpx.Err(w, http.StatusForbidden, "This action is unauthorized.")
		})
	}
}

// RequireScope enforces one V/C/U/D bit on a resource.
func RequireScope(resource string, scope Scope) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := UserFrom(r.Context())
			if user == nil || !user.CanScope(resource, scope) {
				httpx.Err(w, http.StatusForbidden, "This action is unauthorized.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func RequireView(resource string) func(http.Handler) http.Handler {
	return RequireScope(resource, ScopeView)
}

func RequireCreate(resource string) func(http.Handler) http.Handler {
	return RequireScope(resource, ScopeCreate)
}

func RequireUpdate(resource string) func(http.Handler) http.Handler {
	return RequireScope(resource, ScopeUpdate)
}

func RequireDelete(resource string) func(http.Handler) http.Handler {
	return RequireScope(resource, ScopeDelete)
}

// RequireRole allows only users that have the named role.
func RequireRole(name string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := UserFrom(r.Context())
			if user == nil || !user.HasRole(name) {
				httpx.Err(w, http.StatusForbidden, "This action is unauthorized.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireManagementReadOnly rejects mutations for users holding the
// management role. It is the second layer after the V-only scope mask.
func RequireManagementReadOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := UserFrom(r.Context())
		if user != nil && !user.IsSuperadmin && user.HasRole("management") {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				httpx.Err(w, http.StatusForbidden, "Management hanya memiliki akses baca.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ResourceScope pairs one resource with the scope required on it.
type ResourceScope struct {
	Resource string
	Scope    Scope
}

// RequireAnyResourceScope allows access when the user holds at least one of
// the listed resource/scope pairs. It is used for shared reference endpoints
// that several resources need to read (for example leave types).
func RequireAnyResourceScope(required ...ResourceScope) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := UserFrom(r.Context())
			if user != nil {
				for _, pair := range required {
					if user.CanScope(pair.Resource, pair.Scope) {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			httpx.Err(w, http.StatusForbidden, "This action is unauthorized.")
		})
	}
}

// RequireAnyScope allows a process/generate action when the user has at least
// one of the requested write scopes on the resource.
func RequireAnyScope(resource string, scopes ...Scope) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := UserFrom(r.Context())
			if user == nil || !user.CanAnyScope(resource, scopes...) {
				httpx.Err(w, http.StatusForbidden, "This action is unauthorized.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
