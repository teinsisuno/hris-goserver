package misc

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

// httpError is a small helper for handlers that need Laravel-shaped failures.
type httpError struct {
	status  int
	message string
	fields  map[string][]string
}

func (e *httpError) Error() string { return e.message }

func (e *httpError) write(w http.ResponseWriter) {
	if len(e.fields) > 0 {
		httpx.Validation(w, e.fields)
		return
	}
	httpx.Err(w, e.status, e.message)
}

func fail(status int, message string) *httpError {
	return &httpError{status: status, message: message}
}

func fieldFail(field, message string) *httpError {
	return &httpError{status: http.StatusUnprocessableEntity, message: message,
		fields: map[string][]string{field: {message}}}
}

func writeErr(w http.ResponseWriter, err error) {
	if he, ok := err.(*httpError); ok {
		he.write(w)
		return
	}
	httpx.Err(w, http.StatusInternalServerError, "Terjadi kesalahan pada server.")
}

func decodeJSON(r *http.Request, dst any) *httpError {
	dec := json.NewDecoder(io_LimitBody(r))
	if err := dec.Decode(dst); err != nil {
		return fail(http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
	}
	return nil
}

func io_LimitBody(r *http.Request) *limitedReader {
	return &limitedReader{r: r.Body, n: 4 << 20}
}

type limitedReader struct {
	r interface{ Read([]byte) (int, error) }
	n int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.n <= 0 {
		return 0, fmt.Errorf("request body too large")
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.r.Read(p)
	l.n -= int64(n)
	return n, err
}

func idParam(r *http.Request, name string) (int64, *httpError) {
	raw := chi.URLParam(r, name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fail(http.StatusNotFound, "Data tidak ditemukan.")
	}
	return id, nil
}

func nullStr(ns sql.NullString) any {
	if ns.Valid {
		return ns.String
	}
	return nil
}

func nullInt(ni sql.NullInt64) any {
	if ni.Valid {
		return ni.Int64
	}
	return nil
}

func nullTime(t sql.NullTime) any {
	if t.Valid {
		return t.Time.Format(time.RFC3339)
	}
	return nil
}

func dateStr(t sql.NullTime) any {
	if t.Valid {
		return t.Time.Format("2006-01-02")
	}
	return nil
}

func strPtr(s string) *string { return &s }

func intPtr(i int64) *int64 { return &i }

func boolVal(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}

// paginator mirrors Laravel's LengthAwarePaginator JSON for endpoints that
// return `response()->json($query->paginate(...))` directly (top-level keys).
func paginator(r *http.Request, rows any, total int64, page, perPage int) httpx.H {
	if perPage < 1 {
		perPage = 15
	}
	if page < 1 {
		page = 1
	}
	lastPage := 0
	if total > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	from := any(nil)
	to := any(nil)
	if total > 0 {
		f := (page-1)*perPage + 1
		t := f + perPage - 1
		if int64(t) > total {
			t = int(total)
		}
		if f <= int(total) {
			from = f
			to = t
		}
	}
	base := r.URL.Path
	pageURL := func(p int) any {
		if p < 1 || (lastPage > 0 && p > lastPage) {
			return nil
		}
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(p))
		return base + "?" + q.Encode()
	}
	first := pageURL(1)
	last := pageURL(lastPage)
	if lastPage == 0 {
		last = nil
	}
	links := []any{
		httpx.H{"url": pageURL(page - 1), "label": "&laquo; Previous", "active": false},
	}
	for p := 1; p <= lastPage && p <= 7; p++ {
		label := strconv.Itoa(p)
		links = append(links, httpx.H{"url": pageURL(p), "label": label, "active": p == page})
	}
	links = append(links, httpx.H{"url": pageURL(page + 1), "label": "Next &raquo;", "active": false})

	return httpx.H{
		"current_page":   page,
		"data":           rows,
		"first_page_url": first,
		"from":           from,
		"last_page":      lastPage,
		"last_page_url":  last,
		"links":          links,
		"next_page_url":  pageURL(page + 1),
		"path":           base,
		"per_page":       perPage,
		"prev_page_url":  pageURL(page - 1),
		"to":             to,
		"total":          total,
	}
}

// uuidV4 returns a random RFC-4122 v4 UUID.
func uuidV4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

const randomAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func randomUpper(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = randomAlphabet[int(b)%len(randomAlphabet)]
	}
	return string(out)
}

func slugify(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func likeContains(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(s) + "%"
}

func normalizeBool(v *bool) bool { return v != nil && *v }

func nowTime() time.Time { return time.Now() }
