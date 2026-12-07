package nonemployee

import (
	"crypto/rand"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

// ─── Kategori & metode ────────────────────────────────────────────────────

const (
	categoryFreelance = "freelance"
	categoryIntern    = "intern"
	categoryKomisaris = "komisaris"

	methodBukanPegawai = "bukan_pegawai"
	methodTerBulanan   = "ter_bulanan"
	methodTerHarian    = "ter_harian"
	methodBebas        = "bebas"
)

var categoryLabels = map[string]string{
	categoryFreelance: "Freelance / Tenaga Ahli",
	categoryIntern:    "Intern / Magang",
	categoryKomisaris: "Komisaris",
}

var calcMethodLabels = map[string]string{
	methodBukanPegawai: "Bukan Pegawai (50% × Pasal 17)",
	methodTerBulanan:   "TER Bulanan",
	methodTerHarian:    "TER Harian",
	methodBebas:        "Bebas Pajak",
}

func categoryLabel(category string) string {
	if v, ok := categoryLabels[category]; ok {
		return v
	}
	return category
}

func calcMethodLabel(method string) string {
	if v, ok := calcMethodLabels[method]; ok {
		return v
	}
	return method
}

func defaultCalcMethod(category string) string {
	switch category {
	case categoryIntern, categoryKomisaris:
		return methodTerBulanan
	default:
		return methodBukanPegawai
	}
}

func validCalcMethods(category string) []string {
	switch category {
	case categoryFreelance:
		return []string{methodBukanPegawai}
	case categoryIntern:
		return []string{methodTerBulanan, methodTerHarian, methodBebas}
	case categoryKomisaris:
		return []string{methodTerBulanan}
	}
	return nil
}

func methodAllowed(category, method string) bool {
	for _, m := range validCalcMethods(category) {
		if m == method {
			return true
		}
	}
	return false
}

var ptkpStatuses = []string{"TK/0", "TK/1", "TK/2", "TK/3", "K/0", "K/1", "K/2", "K/3"}

func validPtkp(status string) bool {
	for _, s := range ptkpStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// ─── JSON & body helpers ──────────────────────────────────────────────────

func decodeBody(r *http.Request) (map[string]any, error) {
	m := map[string]any{}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func asString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	}
	return "", false
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		if err == nil {
			return f, true
		}
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err == nil {
			return f, true
		}
	}
	return 0, false
}

func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return int(n), true
		}
		if f, err := x.Float64(); err == nil {
			return int(f), true
		}
	case float64:
		return int(x), true
	case int:
		return x, true
	case int64:
		return int(x), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		if err == nil {
			return n, true
		}
	}
	return 0, false
}

func asBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case json.Number:
		n, err := x.Int64()
		if err == nil {
			return n != 0, true
		}
	case float64:
		return x != 0, true
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true", "on", "yes":
			return true, true
		case "0", "false", "off", "no", "":
			return false, true
		}
	}
	return false, false
}

// ─── Validation ───────────────────────────────────────────────────────────

type fieldErrors map[string][]string

func newFieldErrors() fieldErrors { return fieldErrors{} }

func (e fieldErrors) add(field, msg string) {
	e[field] = append(e[field], msg)
}

func (e fieldErrors) empty() bool { return len(e) == 0 }

func (e fieldErrors) respond(w http.ResponseWriter) {
	httpx.Validation(w, map[string][]string(e))
}

// ─── Numbers, dates, misc ─────────────────────────────────────────────────

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func mathMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func formatDate(s string) string {
	t, ok := parseDate(s)
	if !ok {
		return ""
	}
	return t.Format("2006-01-02")
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func nullableStr(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func nullableID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func uuid() string {
	const hexDigits = "0123456789abcdef"
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	out := make([]byte, 36)
	pos := 0
	for i, v := range b {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out[pos] = '-'
			pos++
		}
		out[pos] = hexDigits[v>>4]
		out[pos+1] = hexDigits[v&0x0f]
		pos += 2
	}
	return string(out)
}

// tempCode is a short unique placeholder used while the real NE-xxxx code is
// derived from the auto-increment id inside the same transaction.
func tempCode() string {
	return "T" + strings.ReplaceAll(uuid(), "-", "")[:20]
}

func pathID(r *http.Request) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(chi.URLParam(r, "id")), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func queryInt64(r *http.Request, key string) int64 {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func currentUserID(r *http.Request) *int64 {
	if u := auth.UserFrom(r.Context()); u != nil {
		return &u.ID
	}
	return nil
}
