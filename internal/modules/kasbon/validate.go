package kasbon

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// maxKasbonAmount stays below the practical precision of float64 and the
// decimal(15,2) column used by employee_kasbon.
const maxKasbonAmount = 999999999999.99

// normalizeAmount validates and rounds one kasbon amount. It rejects
// negative, non-finite, non-numeric, and out-of-range values.
func normalizeAmount(v any) (float64, error) {
	if v == nil {
		return 0, nil
	}
	raw, ok := numericValue(v)
	if !ok {
		return 0, fmt.Errorf("nominal kasbon tidak valid")
	}
	amount := round2(raw)
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, fmt.Errorf("nominal kasbon tidak valid")
	}
	if amount < 0 {
		return 0, fmt.Errorf("nominal kasbon tidak boleh negatif")
	}
	if amount > maxKasbonAmount {
		return 0, fmt.Errorf("nominal kasbon terlalu besar")
	}
	return amount, nil
}

// normalizeNotes trims and validates the optional note. Blank notes become
// nil so the database stores NULL.
func normalizeNotes(v any) (*string, error) {
	if v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("keterangan kasbon tidak valid")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if len(s) > 500 {
		return nil, fmt.Errorf("keterangan kasbon maksimal 500 karakter")
	}
	return &s, nil
}

func numericValue(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int32:
		return float64(t), true
	case int64:
		return float64(t), true
	case uint:
		return float64(t), true
	case uint64:
		return float64(t), true
	case jsonNumber:
		f, err := t.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

// jsonNumber keeps encoding/json.Number out of the public helper signature
// without importing encoding/json into every caller.
type jsonNumber interface {
	Float64() (float64, error)
}
