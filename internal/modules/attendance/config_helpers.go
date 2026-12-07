package attendance

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
)

// ---------- uuid ----------

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// ---------- time formatting (Laravel-compatible) ----------

const laravelTimeLayout = "2006-01-02T15:04:05.000000Z"

// dbNow returns the current UTC wall clock in MySQL DATETIME format. Eloquent
// writes its timestamps in UTC (the app timezone), so this keeps Go-written
// rows consistent with the existing data.
func dbNow() string { return time.Now().UTC().Format("2006-01-02 15:04:05") }

func fmtTime(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.Format(laravelTimeLayout)
}

// fmtDate formats a DATE column the way Laravel serializes a `date` cast:
// midnight UTC of that calendar date.
func fmtDate(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.Format("2006-01-02") + "T00:00:00.000000Z"
}

func dateOnly(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

func nilStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func nilInt(i *int64) any {
	if i == nil {
		return nil
	}
	return *i
}

// rawJSON returns the stored JSON verbatim (object/array preserves shape).
func rawJSON(b []byte) any {
	if b == nil {
		return nil
	}
	return json.RawMessage(b)
}

// ---------- request decoding ----------

func decodeBody(r *http.Request) (map[string]any, error) {
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	dec.UseNumber()
	var body map[string]any
	if err := dec.Decode(&body); err != nil {
		return nil, err
	}
	if body == nil {
		body = map[string]any{}
	}
	// Laravel's ConvertEmptyStringsToNull middleware runs before validation.
	normalized, _ := normalizeEmptyStrings(body).(map[string]any)
	return normalized, nil
}

func normalizeEmptyStrings(v any) any {
	switch x := v.(type) {
	case string:
		if x == "" {
			return nil
		}
		return x
	case map[string]any:
		for k, val := range x {
			x[k] = normalizeEmptyStrings(val)
		}
		return x
	case []any:
		for i := range x {
			x[i] = normalizeEmptyStrings(x[i])
		}
		return x
	}
	return v
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case nil:
		return 0, false
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func asInt(v any) (int64, bool) {
	if x, ok := v.(json.Number); ok {
		if i, err := x.Int64(); err == nil {
			return i, true
		}
	}
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i, true
		}
	}
	f, ok := asFloat(v)
	if !ok {
		return 0, false
	}
	if math.Trunc(f) != f {
		return 0, false
	}
	return int64(f), true
}

func asString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func asBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case json.Number:
		if i, err := x.Int64(); err == nil && (i == 0 || i == 1) {
			return i == 1, true
		}
	case float64:
		if x == 0 || x == 1 {
			return x == 1, true
		}
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true":
			return true, true
		case "0", "false":
			return false, true
		}
	}
	return false, false
}

// ---------- validation ----------

type verrs struct {
	fields map[string][]string
	order  []string
	count  int
}

func newV() *verrs { return &verrs{fields: map[string][]string{}} }

func (v *verrs) add(field, msg string) {
	if _, ok := v.fields[field]; !ok {
		v.order = append(v.order, field)
	}
	v.fields[field] = append(v.fields[field], msg)
	v.count++
}

func (v *verrs) ok() bool { return v.count == 0 }

func (v *verrs) send(w http.ResponseWriter) {
	msg := "The given data was invalid."
	if v.count > 0 && len(v.order) > 0 {
		first := v.fields[v.order[0]][0]
		msg = first
		if rest := v.count - 1; rest > 0 {
			plural := "errors"
			if rest == 1 {
				plural = "error"
			}
			msg = fmt.Sprintf("%s (and %d more %s)", first, rest, plural)
		}
	}
	httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": msg, "errors": v.fields})
}

// display renders a field name the way Laravel does in messages:
// underscores become spaces, dots stay (e.g. details.0.hour).
func display(field string) string { return strings.ReplaceAll(field, "_", " ") }

// ---------- common validation helpers ----------

func required(v *verrs, body map[string]any, field string) (any, bool) {
	val, exists := body[field]
	if !exists || val == nil {
		v.add(field, fmt.Sprintf("The %s field is required.", display(field)))
		return nil, false
	}
	return val, true
}

func requiredString(v *verrs, body map[string]any, field string) (string, bool) {
	val, ok := required(v, body, field)
	if !ok {
		return "", false
	}
	s, ok := asString(val)
	if !ok {
		v.add(field, fmt.Sprintf("The %s field must be a string.", display(field)))
		return "", false
	}
	return s, true
}

func maxString(v *verrs, field, s string, max int) bool {
	if len([]rune(s)) > max {
		v.add(field, fmt.Sprintf("The %s field may not be greater than %d characters.", display(field), max))
		return false
	}
	return true
}

func requiredInt(v *verrs, body map[string]any, field string) (int64, bool) {
	val, ok := required(v, body, field)
	if !ok {
		return 0, false
	}
	n, ok := asInt(val)
	if !ok {
		v.add(field, fmt.Sprintf("The %s field must be an integer.", display(field)))
		return 0, false
	}
	return n, true
}

func nullableCfgInt(v *verrs, body map[string]any, field string) (*int64, bool) {
	val, exists := body[field]
	if !exists || val == nil {
		return nil, true
	}
	n, ok := asInt(val)
	if !ok {
		v.add(field, fmt.Sprintf("The %s field must be an integer.", display(field)))
		return nil, false
	}
	return &n, true
}

func requiredNumeric(v *verrs, body map[string]any, field string) (float64, bool) {
	val, ok := required(v, body, field)
	if !ok {
		return 0, false
	}
	f, ok := asFloat(val)
	if !ok {
		v.add(field, fmt.Sprintf("The %s field must be a number.", display(field)))
		return 0, false
	}
	return f, true
}

func nullableBool(v *verrs, body map[string]any, field string) (*bool, bool) {
	val, exists := body[field]
	if !exists || val == nil {
		return nil, true
	}
	b, ok := asBool(val)
	if !ok {
		v.add(field, fmt.Sprintf("The %s field must be true or false.", display(field)))
		return nil, false
	}
	return &b, true
}

func requiredArray(v *verrs, body map[string]any, field string) ([]any, bool) {
	val, ok := required(v, body, field)
	if !ok {
		return nil, false
	}
	arr, ok := val.([]any)
	if !ok {
		v.add(field, fmt.Sprintf("The %s field must be an array.", display(field)))
		return nil, false
	}
	if len(arr) == 0 {
		v.add(field, fmt.Sprintf("The %s field is required.", display(field)))
		return nil, false
	}
	return arr, true
}

// checkMinMaxNumeric validates a numeric range, adding an error when out of range.
func checkMinMax(v *verrs, field string, n int64, min, max *int64) bool {
	if min != nil && n < *min {
		v.add(field, fmt.Sprintf("The %s field must be at least %d.", display(field), *min))
		return false
	}
	if max != nil && n > *max {
		v.add(field, fmt.Sprintf("The %s field must not be greater than %d.", display(field), *max))
		return false
	}
	return true
}

func parseID(s string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n, err == nil
}

func boolOr(b *bool, fallback bool) bool {
	if b == nil {
		return fallback
	}
	return *b
}

func intOr(i *int64, fallback int64) int64 {
	if i == nil {
		return fallback
	}
	return *i
}

func joinComma(parts []string) string { return strings.Join(parts, ", ") }

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func (h *handler) countRows(query string, args ...any) int64 {
	var n int64
	_ = h.deps.DB.Raw(query, args...).Scan(&n).Error
	return n
}
