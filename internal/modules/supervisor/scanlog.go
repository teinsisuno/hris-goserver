package supervisor

import (
	"errors"
	"strings"
)

type scanPunch struct {
	Pin  string
	Date string
	Time string
}

func upperTrim(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

func detectScanColumns(header []string) (pinCol, dateCol int, scanCols []int, err error) {
	pinCol, dateCol = -1, -1
	for i, h := range header {
		v := upperTrim(h)
		if pinCol < 0 && (v == "PIN" || v == "NIP" || strings.Contains(v, "PIN")) {
			pinCol = i
		}
		if dateCol < 0 && strings.Contains(v, "TANGGAL") {
			dateCol = i
		}
		if strings.Contains(v, "SCAN") {
			scanCols = append(scanCols, i)
		}
	}
	if pinCol < 0 || dateCol < 0 {
		return 0, 0, nil, errors.New("kolom PIN/NIP atau Tanggal tidak ditemukan")
	}
	return pinCol, dateCol, scanCols, nil
}

func normalizeDate(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		return s[:10]
	}
	for _, layout := range []string{"02-01-2006", "02/01/2006", "2-1-2006"} {
		if t, err := parseDateLayout(layout, s); err == nil {
			return t
		}
	}
	return ""
}

func parseDateLayout(layout, s string) (string, error) {
	if len(s) > 10 {
		s = s[:10]
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '/' })
	if len(parts) != 3 {
		return "", errors.New("format tanggal tidak dikenal")
	}
	if len(parts[0]) == 4 {
		return parts[0] + "-" + pad2(parts[1]) + "-" + pad2(parts[2]), nil
	}
	return parts[2] + "-" + pad2(parts[1]) + "-" + pad2(parts[0]), nil
}

func pad2(s string) string {
	if len(s) == 1 {
		return "0" + s
	}
	return s
}

func normalizeTime(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, ".", ":")
	parts := strings.Split(s, ":")
	if len(parts) >= 2 {
		return pad2(parts[0]) + ":" + pad2(parts[1])
	}
	return s
}

func normalizeScanFormat(rows [][]string) []scanPunch {
	out := []scanPunch{}
	headerIdx := -1
	var pinCol, dateCol int
	var scanCols []int
	for i, row := range rows {
		p, d, s, err := detectScanColumns(row)
		if err == nil {
			headerIdx, pinCol, dateCol, scanCols = i, p, d, s
			break
		}
	}
	if headerIdx < 0 {
		return out
	}
	for _, row := range rows[headerIdx+1:] {
		if pinCol >= len(row) || dateCol >= len(row) {
			continue
		}
		pin := strings.TrimSpace(row[pinCol])
		date := normalizeDate(row[dateCol])
		if pin == "" || date == "" {
			continue
		}
		for _, col := range scanCols {
			if col >= len(row) {
				continue
			}
			tm := normalizeTime(row[col])
			if tm == "" {
				continue
			}
			out = append(out, scanPunch{Pin: pin, Date: date, Time: tm})
		}
	}
	return out
}
