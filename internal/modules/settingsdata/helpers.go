package settingsdata

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

func currentUserID(r *http.Request) *int64 {
	if u := auth.UserFrom(r.Context()); u != nil {
		id := u.ID
		return &id
	}
	return nil
}

func chiParam(r *http.Request, key string) string { return chi.URLParam(r, key) }

func idParam(r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(chi.URLParam(r, key)), 10, 64)
	return id, err == nil && id > 0
}

func parseID(v string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return id, err == nil && id > 0
}

func decodeBody(r *http.Request) (map[string]any, error) {
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	var body map[string]any
	if err := dec.Decode(&body); err != nil {
		return nil, err
	}
	if body == nil {
		body = map[string]any{}
	}
	return body, nil
}

func strVal(m map[string]any, key string) (string, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return "", false
	}
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(x), true
	default:
		return fmt.Sprintf("%v", x), true
	}
}

func boolVal(m map[string]any, key string) (bool, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return false, false
	}
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		return x == "1" || strings.EqualFold(x, "true") || strings.EqualFold(x, "on"), true
	case json.Number:
		f, _ := x.Float64()
		return f != 0, true
	case float64:
		return x != 0, true
	default:
		return false, true
	}
}

func floatVal(m map[string]any, key string) (float64, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func intVal(m map[string]any, key string) (int64, bool) {
	f, ok := floatVal(m, key)
	if !ok {
		return 0, false
	}
	return int64(f), true
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func ns(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func ni(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}

func nf(v sql.NullFloat64) any {
	if v.Valid {
		return v.Float64
	}
	return nil
}

func nts(v sql.NullTime) any {
	if v.Valid {
		return v.Time.Format("2006-01-02T15:04:05.000000Z")
	}
	return nil
}

func ndate(v sql.NullTime) any {
	if v.Valid {
		return v.Time.Format("2006-01-02")
	}
	return nil
}

func ndatetime(v sql.NullTime) any {
	if v.Valid {
		return v.Time.Format("2006-01-02T00:00:00.000000Z")
	}
	return nil
}

func tsString(v sql.NullTime) any {
	if v.Valid {
		return v.Time.Format("2006-01-02 15:04:05")
	}
	return nil
}

const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func randString(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(out)
}

func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

type validation struct{ errs map[string][]string }

func newValidation() *validation { return &validation{errs: map[string][]string{}} }

func (v *validation) add(field, message string) { v.errs[field] = append(v.errs[field], message) }
func (v *validation) empty() bool               { return len(v.errs) == 0 }
func (v *validation) respond(w http.ResponseWriter) {
	httpx.Validation(w, v.errs)
}

// ── Laravel paginator (top-level shape used by BpjsConfigController) ───────

func scheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
		return p
	}
	return "http"
}

func pageURL(r *http.Request, page int) string {
	q := url.Values{}
	for k, vs := range r.URL.Query() {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	q.Set("page", strconv.Itoa(page))
	return scheme(r) + "://" + r.Host + r.URL.Path + "?" + q.Encode()
}

func laravelPaginator(r *http.Request, data []any, total int64, page, perPage int) httpx.H {
	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	var prev, next any
	if page > 1 {
		prev = pageURL(r, page-1)
	}
	if page < lastPage {
		next = pageURL(r, page+1)
	}
	from := (page-1)*perPage + 1
	to := from + len(data) - 1
	if len(data) == 0 {
		from = 0
		to = 0
	}
	links := make([]httpx.H, 0, lastPage+2)
	links = append(links, httpx.H{"url": prev, "label": "&laquo; Previous", "page": nil, "active": false})
	for p := 1; p <= lastPage; p++ {
		links = append(links, httpx.H{
			"url":    pageURL(r, p),
			"label":  strconv.Itoa(p),
			"page":   p,
			"active": p == page,
		})
	}
	links = append(links, httpx.H{"url": next, "label": "Next &raquo;", "page": nil, "active": false})

	path := scheme(r) + "://" + r.Host + r.URL.Path
	return httpx.H{
		"current_page":   page,
		"data":           data,
		"first_page_url": pageURL(r, 1),
		"from":           from,
		"last_page":      lastPage,
		"last_page_url":  pageURL(r, lastPage),
		"links":          links,
		"next_page_url":  next,
		"path":           path,
		"per_page":       perPage,
		"prev_page_url":  prev,
		"to":             to,
		"total":          total,
	}
}

func now() time.Time { return time.Now() }

// decodeJSON returns a JSON column as decoded Go values, or nil when empty.
func decodeJSON(v sql.NullString) any {
	if !v.Valid || v.String == "" {
		return nil
	}
	var out any
	if err := json.Unmarshal([]byte(v.String), &out); err != nil {
		return nil
	}
	return out
}
