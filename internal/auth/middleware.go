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
