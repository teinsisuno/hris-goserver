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

// kasbonInput is one validated employee amount from a save request.
type kasbonInput struct {
	Amount float64
	Notes  *string
}

// parseKasbonItems validates the save payload without touching the database.
// It returns the accepted values, the number of valid employees outside the
// selected work base (ignored), and the first validation error.
func parseKasbonItems(items []any, memberLookup map[int64]bool, employeeExists func(int64) bool) (map[int64]kasbonInput, int, error) {
	accepted := map[int64]kasbonInput{}
	ignored := 0
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		empID, ok := asInt64(m["employee_id"])
		if !ok || empID == 0 {
			continue
		}
		if !employeeExists(empID) {
			return nil, 0, fmt.Errorf("Salah satu karyawan pada baris kasbon tidak ditemukan.")
		}
		if !memberLookup[empID] {
			ignored++
			continue
		}
		rawAmount, present := m["amount"]
		if !present || rawAmount == nil {
			return nil, 0, fmt.Errorf("Nominal kasbon wajib diisi.")
		}
		amount, err := normalizeAmount(rawAmount)
		if err != nil {
			return nil, 0, err
		}
		notes, err := normalizeNotes(m["notes"])
		if err != nil {
			return nil, 0, err
		}
		accepted[empID] = kasbonInput{Amount: amount, Notes: notes}
	}
	return accepted, ignored, nil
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
