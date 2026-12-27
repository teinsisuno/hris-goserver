package attendance

import (
	"database/sql"
	"os"
	"testing"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestPickRule(t *testing.T) {
	rules := map[string]map[string]timeRule{
		"OS":    {"P": rule1, "S": ruleShift, "ML": ruleLogshift},
		"EMPTY": {},
		"BLANK": {"P": ""},
	}

	cases := []struct {
		name        string
		rules       map[string]map[string]timeRule
		patternCode string
		family      string
		want        timeRule
	}{
		{"nil rules", nil, "OS", "P", rule2},
		{"missing pattern", rules, "NOPE", "P", rule2},
		{"missing family", rules, "OS", "X", rule2},
		{"empty pattern map", rules, "EMPTY", "P", rule2},
		{"empty cell", rules, "BLANK", "P", rule2},
		{"stored P", rules, "OS", "P", rule1},
		{"stored S", rules, "OS", "S", ruleShift},
		{"stored ML", rules, "OS", "ML", ruleLogshift},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pickRule(tc.rules, tc.patternCode, tc.family); got != tc.want {
				t.Fatalf("pickRule(%q, %q) = %q, want %q", tc.patternCode, tc.family, got, tc.want)
			}
		})
	}
}

func TestDayAllowed(t *testing.T) {
	// A row that exists gates each day by its own checkbox.
	row := umOvRow{Days: map[string]bool{
		"workday":        false,
		"saturday":       true,
		"sunday_holiday": false,
	}}
	cases := []struct {
		name string
		row  umOvRow
		day  timeDayKind
		want bool
	}{
		{"existing workday off", row, dayWorkday, false},
		{"existing saturday on", row, daySaturday, true},
		{"existing sunday off", row, daySunday, false},
		{"existing holiday off", row, dayHoliday, false},
		{"missing day key", umOvRow{Days: map[string]bool{}}, dayWorkday, false},
		{"nil days map", umOvRow{}, daySunday, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := dayAllowed(tc.row, true, tc.day); got != tc.want {
				t.Fatalf("dayAllowed(exists=true, day=%v) = %v, want %v", tc.day, got, tc.want)
			}
		})
	}

	// A group without a row keeps counting time on every day until HR saves one.
	for _, day := range []timeDayKind{dayWorkday, daySaturday, daySunday, dayHoliday} {
		if !dayAllowed(umOvRow{}, false, day) {
			t.Fatalf("dayAllowed(exists=false, day=%v) = false, want true", day)
		}
	}
}

// attendanceConfigRow is the full attendance_configs row used to back up and
// restore real development data around the DB-gated assertions.
type attendanceConfigRow struct {
	ID            int64         `gorm:"column:id"`
	UUID          string        `gorm:"column:uuid"`
	ScopeType     string        `gorm:"column:scope_type"`
	ScopeID       sql.NullInt64 `gorm:"column:scope_id"`
	EffectiveDate sql.NullTime  `gorm:"column:effective_date"`
	EndDate       sql.NullTime  `gorm:"column:end_date"`
	Version       int64         `gorm:"column:version"`
	Page          string        `gorm:"column:page"`
	Config        []byte        `gorm:"column:config"`
	UpdatedBy     sql.NullInt64 `gorm:"column:updated_by"`
	CreatedAt     sql.NullTime  `gorm:"column:created_at"`
	UpdatedAt     sql.NullTime  `gorm:"column:updated_at"`
}

func backupAttendanceConfigs(t *testing.T, gdb *gorm.DB, pages ...string) []attendanceConfigRow {
	t.Helper()
	if len(pages) == 0 {
		return nil
	}
	var rows []attendanceConfigRow
	err := gdb.Raw(`SELECT id, uuid, scope_type, scope_id, effective_date, end_date, version,
			page, config, updated_by, created_at, updated_at
		FROM attendance_configs WHERE page IN ? ORDER BY id`, pages).Scan(&rows).Error
	if err != nil {
		t.Fatalf("backup attendance_configs: %v", err)
	}
	return rows
}

func restoreAttendanceConfigs(t *testing.T, gdb *gorm.DB, pages []string, rows []attendanceConfigRow) {
	t.Helper()
	if len(pages) == 0 {
		return
	}
	// Never abandon the backup: if removing the scratch rows fails, still
	// re-insert the originals below. Scratch rows use auto-increment ids, so
	// the original ids are free even when this DELETE fails.
	if err := gdb.Exec(`DELETE FROM attendance_configs WHERE page IN ?`, pages).Error; err != nil {
		t.Errorf("cleanup scratch attendance_configs (continuing with restore): %v", err)
	}
	for _, row := range rows {
		err := gdb.Exec(`INSERT INTO attendance_configs
			(id, uuid, scope_type, scope_id, effective_date, end_date, version,
			 page, config, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			row.ID, row.UUID, row.ScopeType, row.ScopeID, row.EffectiveDate, row.EndDate,
			row.Version, row.Page, row.Config, row.UpdatedBy, row.CreatedAt, row.UpdatedAt).Error
		if err != nil {
			t.Errorf("restore attendance_configs row id=%d page=%s: %v", row.ID, row.Page, err)
		}
	}
	t.Logf("restored %d pre-existing attendance_configs row(s) for %v", len(rows), pages)
}

// TestLoadRuleConfig exercises the real config read path. The development
// database holds real data, so the pre-existing rows are backed up and put
// back afterwards.
// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestLoadRuleConfig -v
func TestLoadRuleConfig(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1 to run against the development database")
	}

	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	const (
		pageKalkulasi = "hitung-lembur-kalkulasi-ov"
		pageUmOv      = "hitung-lembur-um-ov"
	)

	backup := backupAttendanceConfigs(t, gdb, pageKalkulasi, pageUmOv)
	t.Cleanup(func() {
		restoreAttendanceConfigs(t, gdb, []string{pageKalkulasi, pageUmOv}, backup)
	})

	if err := gdb.Exec(`DELETE FROM attendance_configs WHERE page IN (?, ?)`, pageKalkulasi, pageUmOv).Error; err != nil {
		t.Fatalf("delete existing configs: %v", err)
	}

	kalkulasiJSON := `{
		"rules": {
			"OS":  {"P": "rule_1", "S": "rule_3", "ML": "rule_special"},
			"PK":  {"P": "rule_2", "S": "", "ML": "nonsense"},
			"SFT": {"P": "rule_shift", "S": "rule_logshift"}
		}
	}`
	umOvJSON := `{
		"source_group_label": "PERHITUNGAN",
		"excluded_employee_ids": [4, "7", 0, "x"],
		"excluded_weekend_meal_employee_ids": [9, "10", 0],
		"by_label": {
			"PERHITUNGAN": [
				{"code": "UM",  "template": "umakan_general", "days": {"workday": true, "saturday": false, "sunday_holiday": true}},
				{"code": "OV",  "template": "ulembur_general", "days": {}},
				{"code": "LEG", "entitlement": "khusus", "days": {"workday": true}},
				{"code": "BAD", "template": "nope", "entitlement": "um_khusus", "days": {"saturday": true}},
				{"code": "WIN", "template": "ulembur_spesifik", "entitlement": "um", "days": {"workday": true}},
				{"code": "NONE", "days": {"workday": true}}
			],
			"LAIN": [
				{"code": "OTHER", "template": "ulembur_spesifik", "days": {"workday": true}}
			]
		}
	}`
	for page, payload := range map[string]string{pageKalkulasi: kalkulasiJSON, pageUmOv: umOvJSON} {
		if err := gdb.Exec(`INSERT INTO attendance_configs
			(uuid, scope_type, version, page, config, created_at, updated_at)
			VALUES (?, 'instance', 1, ?, ?, NOW(), NOW())`,
			randomUUID(), page, payload).Error; err != nil {
			t.Fatalf("insert scratch config %s: %v", page, err)
		}
	}

	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	got := h.loadRuleConfig()

	ruleCases := []struct {
		pattern, family string
		want            timeRule
	}{
		{"OS", "P", rule1},
		{"OS", "S", ruleShift},     // legacy rule_3 normalized
		{"OS", "ML", ruleLogshift}, // legacy rule_special normalized
		{"PK", "P", rule2},
		{"PK", "S", rule2},  // empty cell
		{"PK", "ML", rule2}, // unknown rule string
		{"SFT", "P", ruleShift},
		{"SFT", "S", ruleLogshift},
		{"MISSING", "P", rule2}, // pattern absent from config
		{"OS", "X", rule2},      // family absent
	}
	for _, tc := range ruleCases {
		if rule := pickRule(got.Rules, tc.pattern, tc.family); rule != tc.want {
			t.Errorf("pickRule(%q, %q) = %q, want %q", tc.pattern, tc.family, rule, tc.want)
		}
	}

	if got.UmOvLabel != "PERHITUNGAN" {
		t.Errorf("UmOvLabel = %q, want PERHITUNGAN", got.UmOvLabel)
	}
	if len(got.UmOv) != 6 {
		t.Errorf("len(UmOv) = %d, want 6 (only the selected label's rows)", len(got.UmOv))
	}
	if !got.ExcludedEmployees[4] || !got.ExcludedEmployees[7] ||
		len(got.ExcludedEmployees) != 2 {
		t.Errorf("ExcludedEmployees = %v, want {4, 7}", got.ExcludedEmployees)
	}
	if !got.WeekendMealExcludedEmployees[9] || !got.WeekendMealExcludedEmployees[10] ||
		len(got.WeekendMealExcludedEmployees) != 2 {
		t.Errorf("WeekendMealExcludedEmployees = %v, want {9, 10}", got.WeekendMealExcludedEmployees)
	}

	umCases := []struct {
		code     string
		template string
		workday  bool
		saturday bool
		sunday   bool
	}{
		{"UM", "umakan_general", true, false, true},
		{"OV", "ulembur_general", false, false, false},
		{"LEG", "ulembur_spesifik", true, false, false}, // legacy entitlement khusus
		{"BAD", "umakan_teknisi", false, true, false},   // invalid template falls back to entitlement
		{"WIN", "ulembur_spesifik", true, false, false}, // valid template wins over entitlement
		{"NONE", "tidak_dihitung", true, false, false},  // no template and no entitlement
	}
	for _, tc := range umCases {
		row, ok := got.UmOv[tc.code]
		if !ok {
			t.Errorf("UmOv[%q] missing", tc.code)
			continue
		}
		if row.Template != tc.template {
			t.Errorf("UmOv[%q].Template = %q, want %q", tc.code, row.Template, tc.template)
		}
		checks := []struct {
			day  timeDayKind
			want bool
		}{
			{dayWorkday, tc.workday},
			{daySaturday, tc.saturday},
			{daySunday, tc.sunday},
			{dayHoliday, tc.sunday},
		}
		for _, check := range checks {
			if allowed := dayAllowed(row, true, check.day); allowed != check.want {
				t.Errorf("UmOv[%q] day=%v allowed = %v, want %v", tc.code, check.day, allowed, check.want)
			}
		}
	}

	// A group without a row keeps all days countable.
	if !dayAllowed(got.UmOv["ABSENT"], false, dayWorkday) {
		t.Error("absent UM-OV row should allow workday")
	}

	// Wrong types and nil maps must not panic; they read as empty.
	malformed := `{"rules": {"OS": null, "PK": {"P": 123}}, "source_group_label": null, "by_label": {"PERHITUNGAN": "not-a-list"}}`
	if err := gdb.Exec(`UPDATE attendance_configs SET config = ? WHERE page = ?`, malformed, pageKalkulasi).Error; err != nil {
		t.Fatalf("update malformed kalkulasi config: %v", err)
	}
	if err := gdb.Exec(`UPDATE attendance_configs SET config = ? WHERE page = ?`, `{"source_group_label": null, "by_label": null}`, pageUmOv).Error; err != nil {
		t.Fatalf("update malformed um-ov config: %v", err)
	}
	bad := h.loadRuleConfig()
	if rule := pickRule(bad.Rules, "OS", "P"); rule != rule2 {
		t.Errorf("malformed OS/P = %q, want %q", rule, rule2)
	}
	if rule := pickRule(bad.Rules, "PK", "P"); rule != rule2 {
		t.Errorf("malformed PK/P = %q, want %q", rule, rule2)
	}
	if len(bad.UmOv) != 0 {
		t.Errorf("malformed UmOv = %v, want empty", bad.UmOv)
	}
	if bad.UmOvLabel != "" {
		t.Errorf("malformed UmOvLabel = %q, want empty", bad.UmOvLabel)
	}
	if len(bad.ExcludedEmployees) != 0 {
		t.Errorf("malformed ExcludedEmployees = %v, want empty", bad.ExcludedEmployees)
	}
	if len(bad.WeekendMealExcludedEmployees) != 0 {
		t.Errorf("malformed WeekendMealExcludedEmployees = %v, want empty", bad.WeekendMealExcludedEmployees)
	}
}
