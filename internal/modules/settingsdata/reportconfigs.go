package settingsdata

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type reportConfigRow struct {
	ID             int64          `gorm:"column:id"`
	ReportType     string         `gorm:"column:report_type"`
	EmployeeGroups sql.NullString `gorm:"column:employee_groups"`
	Config         sql.NullString `gorm:"column:config"`
	UpdatedBy      sql.NullInt64  `gorm:"column:updated_by"`
	UpdatedByName  sql.NullString `gorm:"column:updated_by_name"`
	UpdatedAt      sql.NullTime   `gorm:"column:updated_at"`
}

func (h *handler) reportConfigsIndex(w http.ResponseWriter, _ *http.Request) {
	var rows []reportConfigRow
	h.deps.DB.Table("report_configs").
		Select("report_configs.id, report_configs.report_type, report_configs.employee_groups, report_configs.config, report_configs.updated_by, users.name AS updated_by_name, report_configs.updated_at").
		Joins("LEFT JOIN users ON users.id = report_configs.updated_by").
		Where("report_configs.deleted_at IS NULL").
		Order("report_configs.id").
		Find(&rows)

	data := make([]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, httpx.H{
			"report_type":     row.ReportType,
			"employee_groups": decodeJSON(row.EmployeeGroups),
			"config":          decodeJSON(row.Config),
			"updated_by":      ns(row.UpdatedByName),
			"updated_at":      tsString(row.UpdatedAt),
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) reportConfigShow(w http.ResponseWriter, r *http.Request) {
	reportType := chiParam(r, "report_type")
	var row reportConfigRow
	err := h.deps.DB.Table("report_configs").
		Select("report_configs.id, report_configs.report_type, report_configs.employee_groups, report_configs.config, report_configs.updated_by, users.name AS updated_by_name, report_configs.updated_at").
		Joins("LEFT JOIN users ON users.id = report_configs.updated_by").
		Where("report_configs.report_type = ? AND report_configs.deleted_at IS NULL", reportType).
		Take(&row).Error

	if err != nil {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"report_type":     reportType,
			"employee_groups": []any{},
			"config":          defaultReportConfig(reportType),
			"updated_by":      nil,
			"updated_at":      nil,
		})
		return
	}

	groups := decodeJSON(row.EmployeeGroups)
	if groups == nil {
		groups = []any{}
	}
	config := decodeJSON(row.Config)
	if config == nil {
		config = defaultReportConfig(reportType)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"report_type":     row.ReportType,
		"employee_groups": groups,
		"config":          config,
		"updated_by":      ns(row.UpdatedByName),
		"updated_at":      tsString(row.UpdatedAt),
	})
}

func (h *handler) reportConfigUpdate(w http.ResponseWriter, r *http.Request) {
	reportType := chiParam(r, "report_type")
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v := newValidation()

	var groups any = []any{}
	if val, has := body["employee_groups"]; has && val != nil {
		arr, ok := val.([]any)
		if !ok {
			v.add("employee_groups", "Daftar group harus berupa array.")
		} else {
			for i, item := range arr {
				if _, ok := item.(string); !ok {
					v.add("employee_groups."+itoa(i), "Setiap group harus berupa teks.")
				}
			}
			groups = arr
		}
	}
	var config any = map[string]any{}
	if val, has := body["config"]; has && val != nil {
		if m, ok := val.(map[string]any); ok {
			config = m
		} else {
			v.add("config", "Konfigurasi harus berupa objek.")
		}
	}
	if !v.empty() {
		v.respond(w)
		return
	}

	groupsJSON, _ := json.Marshal(groups)
	configJSON, _ := json.Marshal(config)

	var existing reportConfigRow
	err = h.deps.DB.Table("report_configs").
		Where("report_type = ? AND deleted_at IS NULL", reportType).
		Take(&existing).Error
	c := now()
	var uid any
	if u := auth.UserFrom(r.Context()); u != nil {
		uid = u.ID
	}
	if err == nil {
		h.deps.DB.Table("report_configs").Where("id = ?", existing.ID).Updates(map[string]any{
			"employee_groups": string(groupsJSON),
			"config":          string(configJSON),
			"updated_by":      uid,
			"updated_at":      c,
		})
	} else {
		h.deps.DB.Table("report_configs").Create(map[string]any{
			"uuid":            newUUID(),
			"report_type":     reportType,
			"employee_groups": string(groupsJSON),
			"config":          string(configJSON),
			"updated_by":      uid,
			"created_at":      c,
			"updated_at":      c,
		})
	}

	var name any
	if u := auth.UserFrom(r.Context()); u != nil {
		name = u.Name
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":    "Pengaturan laporan disimpan.",
		"updated_by": name,
		"updated_at": c.Format("2006-01-02 15:04:05"),
	})
}

func decodeJSON(v sql.NullString) any {
	if !v.Valid || v.String == "" {
		return nil
	}
	var out any
	if err := json.Unmarshal([]byte(v.String), &out); err != nil {
		return nil
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func defaultReportConfig(reportType string) any {
	switch reportType {
	case "lembur_uang_makan":
		return map[string]any{
			"KABAG": map[string]any{
				"weekday": 15000, "sabtu_dua": 55000, "sabtu_full": 110000,
				"minggu_half": 110000, "minggu_full": 220000,
			},
			"KASHIFT": map[string]any{
				"weekday": 15000, "sabtu_dua": 52522, "sabtu_full": 105000,
				"minggu_half": 105000, "minggu_full": 210000,
			},
			"ALL IN": map[string]any{
				"weekday": 15000, "sabtu_dua": 50000, "sabtu_full": 100000,
				"minggu_half": 100000, "minggu_full": 200000,
			},
			"spc_start_period_id":         nil,
			"spc_base_salary":             nil,
			"jkt_no_overtime_employees":   []any{},
			"allin_no_overtime_employees": []any{},
			"allin_driver_overtime":       []any{},
		}
	case "rekap-kerja":
		return map[string]any{
			"print_groups":       []any{},
			"extra_employee_ids": []any{},
			"uang_makan_groups":  []any{},
		}
	case "attendance_overtime_setting":
		return map[string]any{
			"formulas": map[string]any{
				"FIXED": "rumus_1", "FLEX_S": "rumus_1", "FLEX_P": "rumus_1",
			},
			"special_employees": map[string]any{
				"ids": []any{}, "formula": "rumus_1",
			},
			"technician_rule": map[string]any{
				"employee_ids": []any{31, 115, 174}, "start_date": "2026-06-01",
				"max_holiday_minutes": 1200,
			},
			"zero_late_shift_codes": []any{"S", "P"},
			"work_hours": map[string]any{
				"FIXED":      map[string]any{"weekday": 540, "saturday": 360},
				"FLEX-SHIFT": map[string]any{"weekday": 480, "saturday": 360},
				"SHIFT":      map[string]any{"weekday": 480, "saturday": 360},
			},
		}
	default:
		// Laravel's getDefaultConfig() returns [] for unknown report types.
		return []any{}
	}
}
