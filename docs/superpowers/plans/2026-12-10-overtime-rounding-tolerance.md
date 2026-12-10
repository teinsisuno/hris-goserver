# Overtime Rounding Tolerance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a rounding-tolerance setting to the Hitung Lembur page and use it to round overtime results to 30-minute multiples with the approved formula.

**Architecture:** A page setting `rounding_tolerance_minutes` in `hitung-lembur-general` is converted to the threshold consumed by the existing `roundUpInterval` (`threshold = T - 1`, interval fixed 30). When the tolerance is 0/empty, the engine keeps its old fallback (page `hitung-lembur-engine`, then Calculator Configs).

**Tech Stack:** Go (net/http, GORM), Vue 3 + Vite.

**Spec:** `docs/superpowers/specs/2026-12-10-overtime-rounding-tolerance-design.md`

## Global Constraints

- Formula: `rounded = floor((m + (T - 1)) / 30) * 30`.
- Interval is fixed at 30 minutes when `T > 0`.
- Default tolerance is 6 (equals the existing threshold 5, so current results do not change).
- `T = 0` or missing means fallback to `rounding_interval`/`rounding_threshold` from `hitung-lembur-engine`, then Calculator Configs.
- Rounding applies to OV and LM, before the max-overtime cap (existing behavior).
- Do not change the overtime rule formulas or the Calculator Configs UI.

## Review Focus

- Tolerance 0 or blank must fall back, not round every value up — test in Task 1.
- Exact multiples (30, 60) and boundaries (24/25, 54/55, 84/85, 114/115) must map exactly — test in Task 1.
- Page tolerance must beat Calculator Configs when both set — test in Task 1.
- LM (Sunday/holiday) follows the same rounding as OV — covered by existing `TestComputeDayTimeRounding`; keep it passing.
- Rounding happens before the max cap — covered by existing `TestComputeDayTimeRoundingBeforeCap`; keep it passing.

---

### Task 1: Backend rounding resolver and default

**Files:**
- Modify: `internal/modules/attendance/overtime.go` (add `overtimeRounding` next to `roundingValue`)
- Modify: `internal/modules/attendance/util.go` (`defaultsFor("hitung-lembur-general")`)
- Modify: `internal/modules/attendance/util_test.go` (required-key list)
- Create: `internal/modules/attendance/overtime_rounding_test.go`

**Interfaces:**
- Produces: `func overtimeRounding(general, setting map[string]any, cfg calculatorConfig) (interval, threshold int)`
  - `toInt(general["rounding_tolerance_minutes"]) > 0` → `30, tol-1`
  - otherwise → `roundingValue(setting, cfg, "rounding_interval", 30)` and `roundingValue(setting, cfg, "rounding_threshold", 5)`

- [ ] **Step 1: Write the failing test**

`internal/modules/attendance/overtime_rounding_test.go`:

```go
package attendance

import "testing"

func TestOvertimeRoundingFromPageTolerance(t *testing.T) {
	general := map[string]any{"rounding_tolerance_minutes": 6}
	interval, threshold := overtimeRounding(general, nil, calculatorConfig{})
	if interval != 30 || threshold != 5 {
		t.Fatalf("interval/threshold = %d/%d, want 30/5", interval, threshold)
	}

	cases := []struct{ minutes, want int }{
		{0, 0}, {24, 0}, {25, 30}, {30, 30},
		{54, 30}, {55, 60}, {84, 60}, {85, 90},
		{114, 90}, {115, 120},
	}
	for _, tc := range cases {
		if got := roundUpInterval(tc.minutes, interval, threshold); got != tc.want {
			t.Errorf("round(%d) = %d, want %d", tc.minutes, got, tc.want)
		}
	}
}

func TestOvertimeRoundingToleranceOne(t *testing.T) {
	interval, threshold := overtimeRounding(
		map[string]any{"rounding_tolerance_minutes": 1}, nil, calculatorConfig{})
	if got := roundUpInterval(29, interval, threshold); got != 0 {
		t.Errorf("round(29) = %d, want 0", got)
	}
	if got := roundUpInterval(30, interval, threshold); got != 30 {
		t.Errorf("round(30) = %d, want 30", got)
	}
}

func TestOvertimeRoundingFallsBackWhenToleranceZero(t *testing.T) {
	setting := map[string]any{"rounding_interval": 15, "rounding_threshold": 7}
	interval, threshold := overtimeRounding(
		map[string]any{"rounding_tolerance_minutes": 0}, setting, calculatorConfig{})
	if interval != 15 || threshold != 7 {
		t.Fatalf("interval/threshold = %d/%d, want 15/7", interval, threshold)
	}
}

func TestOvertimeRoundingFallsBackToCalculator(t *testing.T) {
	interval, threshold := overtimeRounding(nil, nil, calculatorConfig{RoundingInterval: 30, RoundingThreshold: 5})
	if interval != 30 || threshold != 5 {
		t.Fatalf("interval/threshold = %d/%d, want 30/5", interval, threshold)
	}
}
```

Also add `"rounding_tolerance_minutes"` to the `hitung-lembur-general` list in `internal/modules/attendance/util_test.go`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/attendance/ -run 'TestOvertimeRounding|TestDefaultsForHitungLemburPages' -count=1`
Expected: FAIL — `undefined: overtimeRounding` and missing `rounding_tolerance_minutes`.

- [ ] **Step 3: Implement the resolver**

In `internal/modules/attendance/overtime.go`, after `roundingValue`:

```go
// overtimeRounding resolves rounding for the Hitung Lembur job. A page
// tolerance T wins over Calculator Configs: roundUpInterval rounds up when
// the remainder is within threshold minutes of the next interval, so T maps
// to threshold T-1. Zero tolerance keeps the legacy fallback.
func overtimeRounding(general, setting map[string]any, cfg calculatorConfig) (interval, threshold int) {
	if tol := toInt(general["rounding_tolerance_minutes"]); tol > 0 {
		return 30, tol - 1
	}
	return roundingValue(setting, cfg, "rounding_interval", 30),
		roundingValue(setting, cfg, "rounding_threshold", 5)
}
```

In `internal/modules/attendance/util.go`, add to `defaultsFor("hitung-lembur-general")`:

```go
"rounding_tolerance_minutes": 6,
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/modules/attendance/ -run 'TestOvertimeRounding|TestDefaultsForHitungLemburPages' -count=1`
Expected: PASS.

- [ ] **Step 5: Build**

Run: `go build ./...`
Expected: exit 0.

---

### Task 2: Wire the resolver into the Hitung Lembur job

**Files:**
- Modify: `internal/modules/attendance/overtime_engine_job.go:233-234`

**Interfaces:**
- Consumes: `overtimeRounding(general, setting map[string]any, cfg calculatorConfig) (interval, threshold int)` from Task 1.

- [ ] **Step 1: Replace the two rounding lookups**

In `overtime_engine_job.go`, replace:

```go
roundingInterval := roundingValue(engine.setting, cfg, "rounding_interval", 30)
roundingThreshold := roundingValue(engine.setting, cfg, "rounding_threshold", 5)
```

with:

```go
roundingInterval, roundingThreshold := overtimeRounding(general, engine.setting, cfg)
```

- [ ] **Step 2: Run the job and time-rule tests**

Run: `go test ./internal/modules/attendance/ -run 'TestComputeDayTime|TestHitungLemburJobRuleSelection' -count=1`
Expected: PASS. `TestHitungLemburJobRuleSelection` uses the dev DB; it backs up and restores configs.

- [ ] **Step 3: Build**

Run: `go build ./...`
Expected: exit 0.

---

### Task 3: Frontend setting

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/composables/settingsDefaults.js`
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/GeneralTab.vue`

**Interfaces:**
- Config key: `rounding_tolerance_minutes` (integer, 0–29), default 6.

- [ ] **Step 1: Add default and save handling**

In `SETTINGS_DEFAULTS['hitung-lembur-general']`, add:

```js
rounding_tolerance_minutes: 6,
```

In `prepareForSave` for `SETTINGS_PAGES.general`, add to the returned object:

```js
rounding_tolerance_minutes: minutes(d.rounding_tolerance_minutes),
```

- [ ] **Step 2: Add the General tab field**

In `GeneralTab.vue`, after the "Toleransi terlambat" field, add:

```html
<div class="ui-field">
  <label class="ui-label" for="hl-general-rounding">Toleransi pembulatan (menit)</label>
  <input
    id="hl-general-rounding"
    v-model.number="draft.rounding_tolerance_minutes"
    type="number"
    min="0"
    max="29"
    step="1"
    inputmode="numeric"
    class="ui-input"
    :disabled="disabled"
  />
  <p class="ui-help">
    Hasil lembur dibulatkan ke kelipatan 30 menit. Sisa T menit sebelum
    kelipatan berikutnya dibulatkan ke atas. Isi 0 untuk memakai threshold
    Calculator.
  </p>
</div>
```

- [ ] **Step 3: Build the frontend**

Run: `cd web && npm run build`
Expected: build selesai tanpa error.

---

### Task 4: Final verification

- [ ] **Step 1: Run focused unit tests**

Run: `go test ./internal/modules/attendance/ -run 'TestOvertimeRounding|TestComputeDayTime|TestDefaultsForHitungLemburPages|TestWorktimeRules|TestComputeWorktime' -count=1`
Expected: PASS.

- [ ] **Step 2: Build backend and frontend**

Run: `go build ./... && cd web && npm run build`
Expected: exit 0.

- [ ] **Step 3: Report**

Summarize the formula, default, precedence, files changed, and test output. Do not commit unless the user asks.
