package employeedata

import (
	"encoding/json"
	"net/http"
	"strings"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

const (
	periodBoardSettingsGroup   = "employees"
	periodBoardSettingsKey     = "period_member_board"
	periodBoardDefaultLabel    = "MANAJEMEN GAJI"
	periodBoardDefaultBankName = "UOB"
)

type periodBoardTab struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Codes []string `json:"codes"`
}

type periodBoardConfig struct {
	DisplayGroupLabel string           `json:"display_group_label"`
	DisplayTabs       []periodBoardTab `json:"display_tabs"`
	DefaultBankName   string           `json:"default_bank_name"`
}

func (h *handler) loadPeriodBoardConfig() periodBoardConfig {
	return loadPeriodBoardConfigDB(h.db())
}

func loadPeriodBoardConfigDB(db *gorm.DB) periodBoardConfig {
	cfg := periodBoardConfig{
		DisplayGroupLabel: periodBoardDefaultLabel,
		DisplayTabs:       []periodBoardTab{},
		DefaultBankName:   periodBoardDefaultBankName,
	}
	var raw string
	db.Table("system_settings").Select("value").
		Where("`key` = ? AND deleted_at IS NULL", periodBoardSettingsKey).Limit(1).Scan(&raw)
	if strings.TrimSpace(raw) == "" {
		return cfg
	}
	var stored periodBoardConfig
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return cfg
	}
	if strings.TrimSpace(stored.DisplayGroupLabel) != "" {
		cfg.DisplayGroupLabel = stored.DisplayGroupLabel
	}
	if stored.DisplayTabs != nil {
		cfg.DisplayTabs = stored.DisplayTabs
	}
	if strings.TrimSpace(stored.DefaultBankName) != "" {
		cfg.DefaultBankName = strings.TrimSpace(stored.DefaultBankName)
	}
	for i := range cfg.DisplayTabs {
		if cfg.DisplayTabs[i].Codes == nil {
			cfg.DisplayTabs[i].Codes = []string{}
		}
	}
	return cfg
}

func (h *handler) periodBoardPayload(cfg periodBoardConfig) httpx.H {
	var masters []struct {
		ID         int64  `gorm:"column:id"`
		GroupLabel string `gorm:"column:group_label"`
		Code       string `gorm:"column:code"`
		Name       string `gorm:"column:name"`
	}
	h.db().Raw(`SELECT id, group_label, code, name FROM employee_group_masters
		WHERE is_active = 1 AND deleted_at IS NULL ORDER BY group_label, name`).Scan(&masters)
	labels := []string{}
	seen := map[string]bool{}
	masterList := make([]httpx.H, 0, len(masters))
	for _, m := range masters {
		if m.GroupLabel != "" && !seen[m.GroupLabel] {
			seen[m.GroupLabel] = true
			labels = append(labels, m.GroupLabel)
		}
		masterList = append(masterList, httpx.H{
			"id": m.ID, "group_label": m.GroupLabel, "code": m.Code, "name": m.Name,
		})
	}
	return httpx.H{
		"display_group_label": cfg.DisplayGroupLabel,
		"display_tabs":        cfg.DisplayTabs,
		"default_bank_name":   cfg.DefaultBankName,
		"labels":              labels,
		"masters":             masterList,
	}
}

func (h *handler) periodBoardSettingsGet(w http.ResponseWriter, _ *http.Request) {
	cfg := h.loadPeriodBoardConfig()
	httpx.Data(w, h.periodBoardPayload(cfg))
}

func (h *handler) periodBoardSettingsPut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DisplayGroupLabel string          `json:"display_group_label"`
		DisplayTabs       json.RawMessage `json:"display_tabs"`
		DefaultBankName   string          `json:"default_bank_name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "display_tabs", "Data tidak terbaca.")
		return
	}
	tabs := []periodBoardTab{}
	raw := strings.TrimSpace(string(body.DisplayTabs))
	if raw != "" && raw != "null" {
		if !strings.HasPrefix(raw, "[") {
			validationErr(w, "display_tabs", "Daftar tab harus berupa array.")
			return
		}
		if err := json.Unmarshal([]byte(raw), &tabs); err != nil {
			validationErr(w, "display_tabs", "Daftar tab tidak valid.")
			return
		}
	}
	for i := range tabs {
		if tabs[i].Codes == nil {
			tabs[i].Codes = []string{}
		}
	}
	cfg := periodBoardConfig{
		DisplayGroupLabel: strings.TrimSpace(body.DisplayGroupLabel),
		DisplayTabs:       tabs,
		DefaultBankName:   strings.TrimSpace(body.DefaultBankName),
	}
	if cfg.DisplayGroupLabel == "" {
		cfg.DisplayGroupLabel = periodBoardDefaultLabel
	}
	if cfg.DefaultBankName == "" {
		cfg.DefaultBankName = periodBoardDefaultBankName
	}
	value, err := json.Marshal(cfg)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan.")
		return
	}
	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	var existing struct {
		ID int64 `gorm:"column:id"`
	}
	_ = h.db().Table("system_settings").Select("id").
		Where("`key` = ?", periodBoardSettingsKey).Take(&existing).Error
	var saveErr error
	if existing.ID > 0 {
		saveErr = h.db().Exec(`UPDATE system_settings
			SET `+"`group`"+` = ?, value = ?, type = 'json', deleted_at = NULL,
			    updated_by = ?, updated_at = ? WHERE id = ?`,
			periodBoardSettingsGroup, string(value), actorID, nowTS(), existing.ID).Error
	} else {
		saveErr = h.db().Exec(`INSERT INTO system_settings
			(uuid, scope_type, version, `+"`group`"+`, `+"`key`"+`, value, type,
			 created_by, updated_by, created_at, updated_at)
			VALUES (?, 'instance', 1, ?, ?, ?, 'json', ?, ?, ?, ?)`,
			uuid4(), periodBoardSettingsGroup, periodBoardSettingsKey, string(value),
			actorID, actorID, nowTS(), nowTS()).Error
	}
	if saveErr != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Pengaturan disimpan.",
		"data":    h.periodBoardPayload(cfg),
	})
}
