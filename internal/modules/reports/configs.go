package reports

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

// supportedReportConfigs are the report types whose section layout HR can
// manage from the report page. Laporan Payroll is configured in payroll_configs
// because its sections also decide payroll participation.
var supportedReportConfigs = map[string]bool{
	"lembur_uang_makan":    true,
	"kehadiran":            true,
	"rekap-kerja":          true,
	"rekap-gaji":           true,
	"bpjs":                 true,
	"rekap-pph-kompensasi": true,
}

type reportConfigRow struct {
	ID             int64
	ReportType     string
	EmployeeGroups []string
	Config         map[string]any
	Sections       []ReportSection
	UpdatedBy      any
	UpdatedAt      any
}

func (h *handler) loadReportConfig(reportType string) (*reportConfigRow, error) {
	var row struct {
		ID             int64
		ReportType     string
		EmployeeGroups sql.NullString
		Config         sql.NullString
		UpdatedByName  sql.NullString
		UpdatedAt      sql.NullString
	}
	err := h.d.DB.Raw(`SELECT rc.id, rc.report_type, rc.employee_groups, rc.config,
			u.name AS updated_by_name,
			DATE_FORMAT(rc.updated_at,'%Y-%m-%d %H:%i:%s') AS updated_at
		FROM report_configs rc
		LEFT JOIN users u ON u.id = rc.updated_by
		WHERE rc.report_type = ? AND rc.deleted_at IS NULL
		LIMIT 1`, reportType).Scan(&row).Error
	if err != nil {
		return nil, err
	}

	out := &reportConfigRow{ReportType: reportType, EmployeeGroups: []string{}, Config: map[string]any{}}
	if row.ID == 0 {
		return out, nil
	}
	out.ID = row.ID
	out.ReportType = row.ReportType
	if row.EmployeeGroups.Valid {
		_ = json.Unmarshal([]byte(row.EmployeeGroups.String), &out.EmployeeGroups)
	}
	if row.Config.Valid && row.Config.String != "" {
		_ = json.Unmarshal([]byte(row.Config.String), &out.Config)
	}
	if out.EmployeeGroups == nil {
		out.EmployeeGroups = []string{}
	}
	if out.Config == nil {
		out.Config = map[string]any{}
	}
	out.Sections = sectionsFromConfig(out.Config)
	if row.UpdatedByName.Valid {
		out.UpdatedBy = row.UpdatedByName.String
	}
	if row.UpdatedAt.Valid {
		out.UpdatedAt = row.UpdatedAt.String
	}
	return out, nil
}

func sectionsFromConfig(config map[string]any) []ReportSection {
	if config == nil {
		return nil
	}
	labels, _ := config["section_labels"].(map[string]any)
	labelMap := map[string]string{}
	for key, value := range labels {
		if text, ok := value.(string); ok {
			labelMap[key] = text
		}
	}
	return normalizeReportSections(config["sections"], labelMap)
}

func (h *handler) saveReportConfig(reportType string, groups []string, config map[string]any, userID *int64) error {
	if config == nil {
		config = map[string]any{}
	}
	// Persist the normalized section array and keep the legacy labels map in
	// sync so older readers still see a name for each key.
	sections := sectionsFromConfig(config)
	if len(sections) > 0 {
		labels := map[string]string{}
		for _, section := range sections {
			labels[section.Key] = section.Label
		}
		config["sections"] = sections
		config["section_labels"] = labels
	}
	groupsJSON, _ := json.Marshal(groups)
	configJSON, _ := json.Marshal(config)

	var existing struct {
		ID int64
	}
	err := h.d.DB.Raw(`SELECT id FROM report_configs
		WHERE report_type = ? LIMIT 1`, reportType).Scan(&existing.ID).Error
	if err != nil {
		return err
	}
	now := time.Now()
	if existing.ID > 0 {
		updates := map[string]any{
			"employee_groups": string(groupsJSON),
			"config":          string(configJSON),
			"updated_at":      now,
			// Revive a soft-deleted row instead of hitting UNIQUE(report_type).
			"deleted_at": nil,
		}
		if userID != nil {
			updates["updated_by"] = *userID
		}
		return h.d.DB.Table("report_configs").Where("id = ?", existing.ID).Updates(updates).Error
	}
	row := map[string]any{
		"uuid":            newReportUUID(),
		"report_type":     reportType,
		"employee_groups": string(groupsJSON),
		"config":          string(configJSON),
		"created_at":      now,
		"updated_at":      now,
	}
	if userID != nil {
		row["updated_by"] = *userID
	}
	return h.d.DB.Table("report_configs").Create(row).Error
}

func (h *handler) reportConfigShow(w http.ResponseWriter, r *http.Request) {
	reportType := strings.TrimSpace(chi.URLParam(r, "report_type"))
	if !supportedReportConfigs[reportType] {
		httpx.Validation(w, map[string][]string{"report_type": {"Tipe laporan tidak dikenal."}})
		return
	}
	cfg, err := h.loadReportConfig(reportType)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat pengaturan laporan.")
		return
	}
	if cfg.EmployeeGroups == nil {
		cfg.EmployeeGroups = []string{}
	}
	if cfg.Sections == nil {
		cfg.Sections = []ReportSection{}
	}
	if cfg.Config == nil {
		cfg.Config = map[string]any{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"report_type":     reportType,
		"employee_groups": cfg.EmployeeGroups,
		"config":          cfg.Config,
		"sections":        cfg.Sections,
		"group_options":   h.groupOptions(),
		"updated_by":      cfg.UpdatedBy,
		"updated_at":      cfg.UpdatedAt,
	})
}

func (h *handler) reportConfigUpdate(w http.ResponseWriter, r *http.Request) {
	reportType := strings.TrimSpace(chi.URLParam(r, "report_type"))
	if !supportedReportConfigs[reportType] {
		httpx.Validation(w, map[string][]string{"report_type": {"Tipe laporan tidak dikenal."}})
		return
	}

	var body map[string]any
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}

	existing, err := h.loadReportConfig(reportType)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat pengaturan laporan.")
		return
	}

	// Only replace employee_groups when the request explicitly carries them;
	// the section editor saves sections alone and must not wipe the filter.
	groups := existing.EmployeeGroups
	if raw, ok := body["employee_groups"]; ok && raw != nil {
		list, valid := raw.([]any)
		if !valid {
			httpx.Validation(w, map[string][]string{"employee_groups": {"Daftar kelompok harus berupa array."}})
			return
		}
		groups = []string{}
		for _, item := range list {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				groups = append(groups, strings.TrimSpace(text))
			}
		}
	}

	config := existing.Config
	if config == nil {
		config = map[string]any{}
	}

	if raw, ok := body["sections"]; ok && raw != nil {
		sections := normalizeReportSections(raw, nil)
		if err := validateReportSections(sections); err != nil {
			httpx.Validation(w, map[string][]string{"sections": {err.Error()}})
			return
		}
		config["sections"] = sections
	} else if raw, ok := body["config"]; ok && raw != nil {
		incoming, valid := raw.(map[string]any)
		if !valid {
			httpx.Validation(w, map[string][]string{"config": {"Konfigurasi harus berupa objek."}})
			return
		}
		if sectionRaw, has := incoming["sections"]; has {
			sections := normalizeReportSections(sectionRaw, nil)
			if err := validateReportSections(sections); err != nil {
				httpx.Validation(w, map[string][]string{"sections": {err.Error()}})
				return
			}
			incoming["sections"] = sections
		}
		for key, value := range incoming {
			config[key] = value
		}
	}

	var userID *int64
	if user := auth.UserFrom(r.Context()); user != nil {
		userID = &user.ID
	}
	if err := h.saveReportConfig(reportType, groups, config, userID); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan laporan.")
		return
	}

	saved, _ := h.loadReportConfig(reportType)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":     "Pengaturan laporan disimpan.",
		"report_type": reportType,
		"sections":    saved.Sections,
		"updated_by":  saved.UpdatedBy,
		"updated_at":  saved.UpdatedAt,
	})
}

// reportSections loads the configured section layout for a report. A missing
// row returns nil, which makes buildSectionPlans fall back to one section per
// group.
func (h *handler) reportSections(reportType string) []ReportSection {
	cfg, err := h.loadReportConfig(reportType)
	if err != nil || cfg == nil {
		return nil
	}
	return cfg.Sections
}

func (h *handler) groupOptions() []httpx.H {
	masters := h.groupMasters()
	out := make([]httpx.H, 0, len(masters))
	for _, master := range masters {
		out = append(out, httpx.H{"code": master.Code, "name": master.Name, "order": master.Order})
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, _ := out[i]["order"].(int64)
		right, _ := out[j]["order"].(int64)
		if left == right {
			return out[i]["code"].(string) < out[j]["code"].(string)
		}
		return left < right
	})
	return out
}

func newReportUUID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return time.Now().Format("20060102150405")
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return hex.EncodeToString(buf[0:4]) + "-" + hex.EncodeToString(buf[4:6]) + "-" +
		hex.EncodeToString(buf[6:8]) + "-" + hex.EncodeToString(buf[8:10]) + "-" +
		hex.EncodeToString(buf[10:16])
}
