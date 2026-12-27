package attendance

import "strings"

// umOvRow is one group's UM-OV entitlement row from hitung-lembur-um-ov.
// Days keeps the raw day keys used by the stored config (workday, saturday,
// sunday_holiday); dayAllowed maps timeDayKind onto them.
type umOvRow struct {
	Template string
	Days     map[string]bool
}

// ruleConfig is the rule selection and UM-OV gating read from attendance_configs.
type ruleConfig struct {
	Rules                        map[string]map[string]timeRule
	UmOvLabel                    string
	UmOv                         map[string]umOvRow
	ExcludedEmployees            map[int64]bool
	WeekendMealExcludedEmployees map[int64]bool
}

// loadRuleConfig reads the Kalkulasi OV and UM-OV tabs. Legacy values saved
// before the engine rollout are normalized on read so they stay usable. It is a
// thin wrapper over loadRuleConfigStrict that ignores read errors, preserving
// the long-standing lenient behavior for read-only callers.
func (h *handler) loadRuleConfig() ruleConfig {
	cfg, _ := h.loadRuleConfigStrict()
	return cfg
}

// loadRuleConfigStrict reads both tabs and reports any read failure so the
// destructive jobs can abort before touching data.
func (h *handler) loadRuleConfigStrict() (ruleConfig, error) {
	cfg := ruleConfig{
		Rules:                        map[string]map[string]timeRule{},
		UmOv:                         map[string]umOvRow{},
		ExcludedEmployees:            map[int64]bool{},
		WeekendMealExcludedEmployees: map[int64]bool{},
	}

	kalkulasi, err := h.pageConfigStrict("hitung-lembur-kalkulasi-ov")
	if err != nil {
		return cfg, err
	}
	for patternCode, rawCell := range configMap(kalkulasi["rules"]) {
		families := map[string]timeRule{}
		for family, rawRule := range configMap(rawCell) {
			families[family] = normalizeTimeRule(toString(rawRule))
		}
		cfg.Rules[patternCode] = families
	}

	umOv, err := h.pageConfigStrict("hitung-lembur-um-ov")
	if err != nil {
		return cfg, err
	}
	cfg.UmOvLabel = toString(umOv["source_group_label"])
	for _, id := range toIntSlice(umOv["excluded_employee_ids"]) {
		if id > 0 {
			cfg.ExcludedEmployees[id] = true
		}
	}
	for _, id := range toIntSlice(umOv["excluded_weekend_meal_employee_ids"]) {
		if id > 0 {
			cfg.WeekendMealExcludedEmployees[id] = true
		}
	}
	rows, _ := configMap(umOv["by_label"])[cfg.UmOvLabel].([]any)
	for _, rawRow := range rows {
		row := configMap(rawRow)
		code := strings.TrimSpace(toString(row["code"]))
		if code == "" {
			continue
		}
		days := configMap(row["days"])
		cfg.UmOv[code] = umOvRow{
			Template: normalizeUmTemplate(toString(row["template"]), toString(row["entitlement"])),
			Days: map[string]bool{
				"workday":        toBool(days["workday"]),
				"saturday":       toBool(days["saturday"]),
				"sunday_holiday": toBool(days["sunday_holiday"]),
			},
		}
	}

	return cfg, nil
}

// pickRule selects the time rule for a work pattern and shift family. A
// missing pattern, family, or empty cell falls back to rule_2.
func pickRule(rules map[string]map[string]timeRule, patternCode, family string) timeRule {
	families, ok := rules[patternCode]
	if !ok {
		return rule2
	}
	rule, ok := families[family]
	if !ok || rule == "" {
		return rule2
	}
	return rule
}

// dayAllowed reports whether overtime/lm on the given day kind is counted for
// a group. A group without a UM-OV row keeps counting every day; an existing
// row counts only the days it explicitly enables.
func dayAllowed(row umOvRow, exists bool, day timeDayKind) bool {
	if !exists {
		return true
	}
	switch day {
	case dayWorkday:
		return row.Days["workday"]
	case daySaturday:
		return row.Days["saturday"]
	default: // daySunday, dayHoliday
		return row.Days["sunday_holiday"]
	}
}

// configMap returns v as a string-keyed map, or an empty map for nil and
// wrong types.
func configMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok && m != nil {
		return m
	}
	return map[string]any{}
}

// normalizeTimeRule maps stored rule strings onto the final four rules.
// rule_3/rule_special are the pre-engine names; empty or unknown values
// default to rule_2.
func normalizeTimeRule(raw string) timeRule {
	switch strings.TrimSpace(raw) {
	case string(rule1):
		return rule1
	case string(rule2):
		return rule2
	case string(ruleShift), "rule_3":
		return ruleShift
	case string(ruleLogshift), "rule_special":
		return ruleLogshift
	}
	return rule2
}

// normalizeUmTemplate maps a stored UM-OV row onto one of the final templates.
// The legacy entitlement map is used when template is missing or unknown.
func normalizeUmTemplate(template, entitlement string) string {
	switch strings.TrimSpace(template) {
	case "umakan_general":
		return "umakan_general"
	case "ulembur_general":
		return "ulembur_general"
	case "umakan_teknisi":
		return "umakan_teknisi"
	case "ulembur_spesifik":
		return "ulembur_spesifik"
	case "tidak_dihitung":
		return "tidak_dihitung"
	}
	switch strings.TrimSpace(entitlement) {
	case "um":
		return "umakan_general"
	case "ov":
		return "ulembur_general"
	case "um_khusus":
		return "umakan_teknisi"
	case "ov_khusus", "khusus":
		return "ulembur_spesifik"
	}
	return "tidak_dihitung"
}
