package payroll

import (
	"encoding/json"
	"strings"

	"gorm.io/gorm"
)

// ─── Salary snapshot (employee_period_members.salary_snapshot) ─────────────

type snapshotSalaryComponent struct {
	Code    string  `json:"code"`
	Name    string  `json:"name"`
	Nominal float64 `json:"nominal"`
}

type snapshotSalarySegment struct {
	Key        string                    `json:"key"`
	Components []snapshotSalaryComponent `json:"components"`
}

type memberSalarySnapshot struct {
	Components []snapshotSalaryComponent `json:"components"`
	Segments   []snapshotSalarySegment   `json:"segments"`
}

// snapshotValues parses the member's salary snapshot into the component values
// map used by PayrollAmounts. For split periods the segment matching segmentKey
// is used; for normal periods the top-level components are used. manualInsentif
// (when > 0) overrides the snapshot's INSENTIF value, mirroring the snapshot
// builder rule that a manual insentif wins over hak komponen.
// ok=false means the snapshot is missing/empty/unusable and callers should
// fall back to live salary resolution.
func snapshotValues(raw, segmentKey string, manualInsentif float64) (map[string]float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil, false
	}
	var snap memberSalarySnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return nil, false
	}
	comps := snap.Components
	if segmentKey != "" {
		found := false
		for _, seg := range snap.Segments {
			if strings.EqualFold(strings.TrimSpace(seg.Key), segmentKey) {
				comps = seg.Components
				found = true
				break
			}
		}
		if !found {
			return nil, false
		}
	}
	if len(comps) == 0 {
		return nil, false
	}
	values := make(map[string]float64, len(comps)+1)
	for _, c := range comps {
		code := strings.ToUpper(strings.TrimSpace(c.Code))
		if code == "" {
			continue
		}
		values[code] += c.Nominal
	}
	if manualInsentif > 0 {
		values["INSENTIF"] = manualInsentif
	}
	return values, true
}

// ─── LM / LM Count / Lembur Count group visibility ────────────────────────

// lmDisplayRule controls which employee groups keep lm, lm_count, and
// lembur_count in pay_records. When the config keys are absent (legacy config),
// the historical hardcoded rules apply: ALL IN zeroes all three and DRIVER
// zeroes lembur_count.
type lmDisplayRule struct {
	configured  bool
	lm          map[string]bool
	lmCount     map[string]bool
	lemburCount map[string]bool
}

func payrollConfigStringSet(raw any) map[string]bool {
	out := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" {
			out[s] = true
		}
	}
	switch list := raw.(type) {
	case []any:
		for _, item := range list {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, s := range list {
			add(s)
		}
	}
	return out
}

func loadLmDisplayRule(db *gorm.DB) lmDisplayRule {
	cfg := payrollConfig(db)
	rawLM, hasLM := cfg["lm_groups"]
	rawLMC, hasLMC := cfg["lm_count_groups"]
	rawLembur, hasLembur := cfg["lembur_count_groups"]
	if !hasLM && !hasLMC && !hasLembur {
		return lmDisplayRule{}
	}
	return lmDisplayRule{
		configured:  true,
		lm:          payrollConfigStringSet(rawLM),
		lmCount:     payrollConfigStringSet(rawLMC),
		lemburCount: payrollConfigStringSet(rawLembur),
	}
}

func (r lmDisplayRule) apply(groupCodes []string, lm, lmCount, lemburCount int) (int, int, int) {
	if !r.configured {
		if containsString(groupCodes, "ALL IN") {
			return 0, 0, 0
		}
		if containsString(groupCodes, "DRIVER") {
			lemburCount = 0
		}
		return lm, lmCount, lemburCount
	}
	visible := func(set map[string]bool) bool {
		for _, code := range groupCodes {
			if set[code] {
				return true
			}
		}
		return false
	}
	if !visible(r.lm) {
		lm = 0
	}
	if !visible(r.lmCount) {
		lmCount = 0
	}
	if !visible(r.lemburCount) {
		lemburCount = 0
	}
	return lm, lmCount, lemburCount
}
