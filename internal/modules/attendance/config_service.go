package attendance

import (
	"sort"
	"strings"

	"gorm.io/gorm"
)

// ConfigService owns the attendance calculation configuration tables:
// overtime_rules, overtime_rule_details, and attendance_calculator_configs.
// Settings may call it for CRUD, but it must not write these tables directly.
type ConfigService struct {
	db *gorm.DB
}

func NewConfigService(db *gorm.DB) *ConfigService { return &ConfigService{db: db} }

type OvertimeDetailInput struct {
	Hour       int64
	Multiplier float64
}

func (s *ConfigService) CreateOvertimeRule(fields map[string]any, details []OvertimeDetailInput) (int64, error) {
	uuid := randomUUID()
	now := nowString()
	var ruleID int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO overtime_rules
			(uuid, code, name, is_active, is_holiday, work_pattern_id, description, created_at, updated_at)
			VALUES (?, ?, ?, 1, ?, ?, ?, ?, ?)`,
			uuid, fields["code"], fields["name"], fields["is_holiday"], fields["work_pattern_id"], fields["description"], now, now).Error; err != nil {
			return err
		}
		if err := tx.Raw("SELECT id FROM overtime_rules WHERE uuid = ?", uuid).Scan(&ruleID).Error; err != nil {
			return err
		}
		for _, d := range details {
			if err := tx.Exec(`INSERT INTO overtime_rule_details
				(uuid, overtime_rule_id, hour, multiplier, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`, randomUUID(), ruleID, d.Hour, d.Multiplier, now, now).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return ruleID, err
}

func (s *ConfigService) UpdateOvertimeRule(id int64, fields map[string]any, details []OvertimeDetailInput) error {
	now := nowString()
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE overtime_rules SET code = ?, name = ?, work_pattern_id = ?, is_holiday = ?, description = ?, updated_at = ? WHERE id = ?`,
			fields["code"], fields["name"], fields["work_pattern_id"], fields["is_holiday"], fields["description"], now, id).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM overtime_rule_details WHERE overtime_rule_id = ?", id).Error; err != nil {
			return err
		}
		for _, d := range details {
			if err := tx.Exec(`INSERT INTO overtime_rule_details
				(uuid, overtime_rule_id, hour, multiplier, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`, randomUUID(), id, d.Hour, d.Multiplier, now, now).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *ConfigService) DeleteOvertimeRule(id int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM overtime_rule_details WHERE overtime_rule_id = ?", id).Error; err != nil {
			return err
		}
		return tx.Exec("DELETE FROM overtime_rules WHERE id = ?", id).Error
	})
}

// CreateCalculatorConfig inserts one calculator config. Missing fields receive
// the same defaults the legacy Settings handler used.
func (s *ConfigService) CreateCalculatorConfig(vals map[string]any) (string, error) {
	defaults := map[string]any{
		"normal_work_minutes":   int64(480),
		"saturday_work_minutes": int64(360),
		"holiday_max_minutes":   int64(480),
		"shift_saturday_flat":   int64(120),
		"late_deducts_overtime": false,
		"late_tolerance":        int64(0),
		"lm_rest_deduction":     int64(60),
		"rounding_interval":     int64(30),
		"rounding_threshold":    int64(5),
		"hourly_divisor":        int64(173),
		"work_pattern_id":       nil,
		"description":           nil,
	}
	for k, v := range vals {
		defaults[k] = v
	}
	uuid := randomUUID()
	now := nowString()
	err := s.db.Exec(`INSERT INTO attendance_calculator_configs
		(uuid, scope_type, version, name, work_pattern_id, normal_work_minutes, saturday_work_minutes,
		 holiday_max_minutes, shift_saturday_flat, late_deducts_overtime, late_tolerance, lm_rest_deduction,
		 rounding_interval, rounding_threshold, hourly_divisor, is_active, description, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`,
		uuid, defaults["name"], defaults["work_pattern_id"], defaults["normal_work_minutes"], defaults["saturday_work_minutes"],
		defaults["holiday_max_minutes"], defaults["shift_saturday_flat"], defaults["late_deducts_overtime"], defaults["late_tolerance"],
		defaults["lm_rest_deduction"], defaults["rounding_interval"], defaults["rounding_threshold"], defaults["hourly_divisor"],
		defaults["description"], now, now).Error
	return uuid, err
}

func (s *ConfigService) UpdateCalculatorConfig(id int64, vals map[string]any) error {
	if len(vals) == 0 {
		return nil
	}
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	clauses := make([]string, 0, len(keys)+1)
	args := make([]any, 0, len(keys)+1)
	for _, k := range keys {
		clauses = append(clauses, k+" = ?")
		args = append(args, vals[k])
	}
	clauses = append(clauses, "updated_at = ?")
	args = append(args, nowString())
	args = append(args, id)
	return s.db.Exec("UPDATE attendance_calculator_configs SET "+strings.Join(clauses, ", ")+" WHERE id = ?", args...).Error
}

func (s *ConfigService) DeleteCalculatorConfig(id int64) error {
	return s.db.Exec("DELETE FROM attendance_calculator_configs WHERE id = ?", id).Error
}
