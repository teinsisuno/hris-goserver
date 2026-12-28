package employeedata

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"

	"hris/internal/auth"
	"hris/internal/httpx"
)

const (
	compSettingsGroup = "employees"
	compSettingsKey   = "compensation_salary_settings"
)

type compSalaryByYear struct {
	Year    int     `json:"year"`
	Nominal float64 `json:"nominal"`
}

type compSalarySettings struct {
	SalaryByYear []compSalaryByYear `json:"salary_by_year"`
}

func (s compSalarySettings) nominalFor(year int) (float64, bool) {
	for _, entry := range s.SalaryByYear {
		if entry.Year == year {
			return entry.Nominal, true
		}
	}
	return 0, false
}

func validateCompSalarySettings(entries []compSalaryByYear) ([]compSalaryByYear, string) {
	out := make([]compSalaryByYear, 0, len(entries))
	for _, entry := range entries {
		if entry.Year < 2000 || entry.Year > 2100 {
			return nil, "Tahun harus di antara 2000 dan 2100."
		}
		if math.IsNaN(entry.Nominal) || math.IsInf(entry.Nominal, 0) || entry.Nominal < 0 {
			return nil, "Nominal gaji pokok tidak boleh negatif."
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Year < out[j].Year })
	for i := 1; i < len(out); i++ {
		if out[i].Year == out[i-1].Year {
			return nil, fmt.Sprintf("Tahun %d muncul lebih dari sekali.", out[i].Year)
		}
	}
	return out, ""
}

func (h *handler) loadCompSalarySettings() compSalarySettings {
	cfg := compSalarySettings{SalaryByYear: []compSalaryByYear{}}
	var raw string
	h.db().Table("system_settings").Select("value").
		Where("`key` = ? AND deleted_at IS NULL", compSettingsKey).Limit(1).Scan(&raw)
	if strings.TrimSpace(raw) == "" {
		return cfg
	}
	var stored compSalarySettings
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return cfg
	}
	if stored.SalaryByYear != nil {
		cfg.SalaryByYear = stored.SalaryByYear
	}
	return cfg
}

func (h *handler) compSettingsPayload(cfg compSalarySettings) httpx.H {
	entries := cfg.SalaryByYear
	if entries == nil {
		entries = []compSalaryByYear{}
	}
	return httpx.H{"salary_by_year": entries}
}

func (h *handler) compSettingsGet(w http.ResponseWriter, _ *http.Request) {
	httpx.Data(w, h.compSettingsPayload(h.loadCompSalarySettings()))
}

func (h *handler) compSettingsPut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SalaryByYear json.RawMessage `json:"salary_by_year"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "salary_by_year", "Data tidak terbaca.")
		return
	}
	raw := strings.TrimSpace(string(body.SalaryByYear))
	if raw == "" || raw == "null" {
		validationErr(w, "salary_by_year", "Daftar tahun wajib berupa array.")
		return
	}
	if !strings.HasPrefix(raw, "[") {
		validationErr(w, "salary_by_year", "Daftar tahun tidak valid.")
		return
	}
	var entries []compSalaryByYear
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		validationErr(w, "salary_by_year", "Daftar tahun tidak valid.")
		return
	}
	entries, msg := validateCompSalarySettings(entries)
	if msg != "" {
		validationErr(w, "salary_by_year", msg)
		return
	}
	cfg := compSalarySettings{SalaryByYear: entries}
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
		Where("`key` = ?", compSettingsKey).Take(&existing).Error
	var saveErr error
	if existing.ID > 0 {
		saveErr = h.db().Exec(`UPDATE system_settings
			SET `+"`group`"+` = ?, value = ?, type = 'json', deleted_at = NULL,
			    updated_by = ?, updated_at = ? WHERE id = ?`,
			compSettingsGroup, string(value), actorID, nowTS(), existing.ID).Error
	} else {
		saveErr = h.db().Exec(`INSERT INTO system_settings
			(uuid, scope_type, version, `+"`group`"+`, `+"`key`"+`, value, type,
			 created_by, updated_by, created_at, updated_at)
			VALUES (?, 'instance', 1, ?, ?, ?, 'json', ?, ?, ?, ?)`,
			uuid4(), compSettingsGroup, compSettingsKey, string(value),
			actorID, actorID, nowTS(), nowTS()).Error
	}
	if saveErr != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Pengaturan kompensasi disimpan.",
		"data":    h.compSettingsPayload(cfg),
	})
}
