package employees

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

func (h *handler) columnExists(table, column string) bool {
	var count int64
	h.deps.DB.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
		table, column).Scan(&count)
	return count > 0
}

// ---------------------------------------------------------------------------
// Two-phase import tokens (mirrors the Laravel Cache-based token in
// EmployeeImportApiController).
// ---------------------------------------------------------------------------

type importToken struct {
	UserID  int64
	Path    string
	Name    string
	SHA1    string
	Mode    importMode
	Columns importColumns
	Expires time.Time
}

type tokenStore struct {
	mu  sync.Mutex
	ttl time.Duration
	m   map[string]importToken
}

func newTokenStore(ttl time.Duration) *tokenStore {
	return &tokenStore{ttl: ttl, m: map[string]importToken{}}
}

func (s *tokenStore) put(token string, value importToken) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	value.Expires = time.Now().Add(s.ttl)
	s.m[token] = value
}

func (s *tokenStore) get(token string) (importToken, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	value, ok := s.m[token]
	if !ok || time.Now().After(value.Expires) {
		delete(s.m, token)
		return importToken{}, false
	}
	return value, true
}

func (s *tokenStore) delete(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, token)
}

func (s *tokenStore) pruneLocked() {
	now := time.Now()
	for k, v := range s.m {
		if now.After(v.Expires) {
			delete(s.m, k)
		}
	}
}

func fileSHA1(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha1.Sum(data)
	return hex.EncodeToString(sum[:]), nil
}

func importTempDir() string {
	dir := strings.TrimSpace(os.Getenv("EMPLOYEE_IMPORT_TMP"))
	if dir == "" {
		dir = fmt.Sprintf("%s/hris-employee-imports", os.TempDir())
	}
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func importTokenValue() string {
	// 48 chars, like Str::random(48).
	raw := strings.ReplaceAll(uuid4(), "-", "")
	return (raw + raw)[:48]
}
