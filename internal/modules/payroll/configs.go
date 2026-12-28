package payroll

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

func configDefault(configType string) any {
	switch configType {
	case "gaji_karyawan":
		return defaultPayrollConfig()
	case "payslip_template":
		return map[string]any{"template": "krj"}
	}
	return []any{}
}

// configTypeSupported membatasi tipe konfigurasi payroll yang boleh dibaca/ditulis
// lewat /api/v1/payroll/configs/{type}.
func configTypeSupported(configType string) bool {
	return configType == "gaji_karyawan" || configType == "payslip_template"
}

// validPayslipTemplate memastikan template slip hanya salah satu yang dikenal.
// "maja" sudah diterima di penyimpanan meski tampilannya menyusul.
func validPayslipTemplate(raw any) bool {
	cfg, ok := raw.(map[string]any)
	if !ok {
		return false
	}
	template, ok := cfg["template"].(string)
	return ok && (template == "krj" || template == "maja")
}

func validPayrollSections(raw any) bool {
	// Sections may be created empty while HR prepares names, but at least one
	// group must be placed overall so payroll can never become silently empty.
	switch sections := raw.(type) {
	case map[string]any:
		if len(sections) == 0 {
			return false
		}
		total := 0
		for _, codes := range sections {
			list, ok := codes.([]any)
			if !ok {
				return false
			}
			total += len(list)
		}
		return total > 0
	case []any:
		if len(sections) == 0 {
			return false
		}
		total := 0
		for _, item := range sections {
			m, ok := item.(map[string]any)
			if !ok {
				return false
			}
			codes, ok := m["codes"].([]any)
			if !ok {
				return false
			}
			total += len(codes)
		}
		return total > 0
	}
	return false
}

func (h *handler) configShow(w http.ResponseWriter, r *http.Request) {
	configType := chi.URLParam(r, "type")
	if !configTypeSupported(configType) {
		httpx.Validation(w, map[string][]string{"type": {"Tipe konfigurasi payroll tidak dikenal."}})
		return
	}
	var row struct {
		ID        int64          `gorm:"column:id"`
		Config    sql.NullString `gorm:"column:config"`
		UpdatedBy sql.NullInt64  `gorm:"column:updated_by"`
		UpdatedAt string         `gorm:"column:updated_at"`
	}
	err := h.deps.DB.Table("payroll_configs").
		Select(`id, config, updated_by,
			COALESCE(DATE_FORMAT(updated_at,'%Y-%m-%d %H:%i:%s'),'') AS updated_at`).
		Where("config_type = ?", configType).Limit(1).Take(&row).Error

	var config any
	var updatedByName any
	var updatedAt any
	if err != nil {
		config = configDefault(configType)
	} else {
		if row.Config.Valid && row.Config.String != "" {
			if json.Unmarshal([]byte(row.Config.String), &config) != nil || config == nil {
				config = configDefault(configType)
			}
		} else {
			config = configDefault(configType)
		}
		if row.UpdatedBy.Valid {
			var name string
			_ = h.deps.DB.Table("users").Select("name").Where("id = ?", row.UpdatedBy.Int64).Scan(&name).Error
			if name != "" {
				updatedByName = name
			}
		}
		if row.UpdatedAt != "" {
			updatedAt = row.UpdatedAt
		}
	}

	payload := httpx.H{
		"config_type": configType,
		"config":      config,
		"updated_by":  updatedByName,
		"updated_at":  updatedAt,
	}
	if configType == "gaji_karyawan" {
		label := "base_group_karyawan"
		if resolved, err := payrollread.NewReadService(h.deps.DB).PayrollGroupLabel(); err == nil {
			label = resolved
		}
		var groups []struct {
			Code string `gorm:"column:code"`
			Name string `gorm:"column:name"`
		}
		h.deps.DB.Table("employee_group_masters").
			Select("code, name").
			Where("group_label = ? AND is_active = 1 AND deleted_at IS NULL", label).
			Order("code").Scan(&groups)
		options := make([]map[string]any, 0, len(groups))
		for _, g := range groups {
			options = append(options, map[string]any{"code": g.Code, "name": g.Name})
		}
		payload["group_options"] = options
		payload["group_label"] = label
	}
	httpx.JSON(w, http.StatusOK, payload)
}

func (h *handler) configUpdate(w http.ResponseWriter, r *http.Request) {
	configType := chi.URLParam(r, "type")
	if !configTypeSupported(configType) {
		httpx.Validation(w, map[string][]string{"type": {"Tipe konfigurasi payroll tidak dikenal."}})
		return
	}
	body := decodeBody(r)
	value, present := body["config"]
	if !present {
		invalid(w, "config", "Konfigurasi wajib diisi.")
		return
	}
	if configType == "payslip_template" {
		if !validPayslipTemplate(value) {
			invalid(w, "config", "Template slip gaji harus 'krj' atau 'maja'.")
			return
		}
	} else {
		switch typed := value.(type) {
		case map[string]any:
			if !validPayrollSections(typed["sections"]) {
				invalid(w, "config", "Konfigurasi payroll wajib memiliki sections dengan minimal satu kode grup.")
				return
			}
		case []any:
			if !validPayrollSections(typed) {
				invalid(w, "config", "Konfigurasi payroll wajib memiliki sections dengan minimal satu kode grup.")
				return
			}
		default:
			invalid(w, "config", "Konfigurasi harus berupa objek atau daftar.")
			return
		}
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		invalid(w, "config", "Konfigurasi tidak valid.")
		return
	}

	var uid *int64
	if u := auth.UserFrom(r.Context()); u != nil {
		uid = &u.ID
	}

	var existing struct {
		ID int64 `gorm:"column:id"`
	}
	findErr := h.deps.DB.Table("payroll_configs").Select("id").
		Where("config_type = ?", configType).Limit(1).Take(&existing).Error
	if findErr != nil {
		row := map[string]any{
			"uuid": uuid(), "config_type": configType, "config": string(encoded),
			"version": 1, "scope_type": "instance",
			"created_at": time.Now(), "updated_at": time.Now(),
		}
		if uid != nil {
			row["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("payroll_configs").Create(row).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan konfigurasi.")
			return
		}
	} else {
		updates := map[string]any{"config": string(encoded), "updated_at": time.Now()}
		if uid != nil {
			updates["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("payroll_configs").Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan konfigurasi.")
			return
		}
	}

	var updatedByName any
	var updatedAt any
	var saved struct {
		Config    sql.NullString `gorm:"column:config"`
		UpdatedBy sql.NullInt64  `gorm:"column:updated_by"`
		UpdatedAt string         `gorm:"column:updated_at"`
	}
	h.deps.DB.Table("payroll_configs").
		Select(`config, updated_by, COALESCE(DATE_FORMAT(updated_at,'%Y-%m-%d %H:%i:%s'),'') AS updated_at`).
		Where("config_type = ?", configType).Limit(1).Take(&saved)
	if saved.UpdatedBy.Valid {
		var name string
		_ = h.deps.DB.Table("users").Select("name").Where("id = ?", saved.UpdatedBy.Int64).Scan(&name).Error
		if name != "" {
			updatedByName = name
		}
	}
	if saved.UpdatedAt != "" {
		updatedAt = saved.UpdatedAt
	}
	var cfg any
	if saved.Config.Valid {
		_ = json.Unmarshal([]byte(saved.Config.String), &cfg)
	}
	if cfg == nil {
		cfg = configDefault(configType)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":     "Konfigurasi berhasil disimpan.",
		"config_type": configType,
		"config":      cfg,
		"updated_by":  updatedByName,
		"updated_at":  updatedAt,
	})
}
