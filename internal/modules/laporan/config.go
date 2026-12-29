package laporan

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
	"hris/internal/modules/org"
	payrollread "hris/internal/modules/payroll/readservice"
)

// section adalah satu blok tabel pada sebuah halaman laporan. Groups berisi
// kode Group Karyawan yang masuk ke section tersebut (satu grup hanya boleh
// berada di satu section).
type section struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Groups []string `json:"groups"`
}

// Laporan pages yang sudah punya pengaturan section tersimpan. Halaman lain
// ditambahkan satu per satu saat halamannya dikerjakan.
var configPageTypes = map[string]string{
	"gaji":           "laporan_gaji",
	"uang-makan":     "laporan_uang_makan",
	"resume-gaji":    "laporan_resume_gaji",
	"rekap-gaji":     "laporan_rekap_gaji",
	"rincian-bpjs":   "laporan_rincian_bpjs",
	"pph-kompensasi": "laporan_pph_kompensasi",
	"absensi-staff":  "laporan_absensi_staff",
}

func defaultSections() []section {
	return []section{
		{Key: "A", Label: "A. KARYAWAN ALL IN", Groups: []string{"ALL IN", "AUTO SPV"}},
		{Key: "B", Label: "B. KARYAWAN BULANAN PRINT", Groups: []string{"JAKARTA", "PRODUKSI", "SECURITY", "DRIVER"}},
	}
}

func normalizeSections(input []section) []section {
	out := make([]section, 0, len(input))
	seenKey := map[string]bool{}
	usedKeys := map[string]bool{}
	for _, item := range input {
		key := strings.TrimSpace(item.Key)
		if key == "" {
			for i := 0; i < 26; i++ {
				candidate := string(rune('A' + i))
				if !usedKeys[candidate] {
					key = candidate
					break
				}
			}
		}
		if seenKey[key] {
			continue
		}
		seenKey[key] = true
		usedKeys[key] = true

		label := strings.TrimSpace(item.Label)
		if label == "" {
			label = key
		}
		groups := make([]string, 0, len(item.Groups))
		seenGroups := map[string]bool{}
		for _, raw := range item.Groups {
			group := strings.TrimSpace(raw)
			if group == "" || seenGroups[group] {
				continue
			}
			seenGroups[group] = true
			groups = append(groups, group)
		}
		out = append(out, section{Key: key, Label: label, Groups: groups})
	}
	return out
}

func validateSections(sections []section) error {
	if len(sections) == 0 {
		return fmt.Errorf("minimal satu section harus ada")
	}
	seenKey := map[string]bool{}
	seenGroup := map[string]string{}
	for _, item := range sections {
		key := strings.TrimSpace(item.Key)
		if key == "" {
			return fmt.Errorf("kode section wajib diisi")
		}
		if seenKey[key] {
			return fmt.Errorf("kode section %s duplikat", key)
		}
		seenKey[key] = true
		if len([]rune(strings.TrimSpace(item.Label))) > 60 {
			return fmt.Errorf("nama section %s maksimal 60 karakter", key)
		}
		for _, raw := range item.Groups {
			group := strings.TrimSpace(raw)
			if group == "" {
				continue
			}
			if previous, ok := seenGroup[group]; ok {
				return fmt.Errorf("grup %s sudah ditempatkan di section %s", group, previous)
			}
			seenGroup[group] = key
		}
	}
	return nil
}

type savedConfig struct {
	Sections      []section
	UMGroups      []string
	Groups        []string
	ExtraSection  string
	ExtraPosition string
	UpdatedBy     string
	UpdatedAt     string
	Exists        bool
}

// loadStoredConfig reads report_configs row for this page's report_type.
func (h *handler) loadStoredConfig(reportType string) savedConfig {
	var row struct {
		Config        *string
		UpdatedByName *string
		UpdatedAt     *string
	}
	err := h.d.DB.Raw(`SELECT rc.config,
			u.name AS updated_by_name,
			DATE_FORMAT(rc.updated_at,'%Y-%m-%d %H:%i:%s') AS updated_at
		FROM report_configs rc
		LEFT JOIN users u ON u.id = rc.updated_by
		WHERE rc.report_type = ? AND rc.deleted_at IS NULL
		LIMIT 1`, reportType).Scan(&row).Error
	if err != nil || row.Config == nil || strings.TrimSpace(*row.Config) == "" {
		return savedConfig{}
	}
	var parsed struct {
		Sections      []section `json:"sections"`
		UMGroups      []string  `json:"um_groups"`
		Groups        []string  `json:"groups"`
		ExtraSection  string    `json:"extra_section"`
		ExtraPosition string    `json:"extra_position"`
	}
	if err := json.Unmarshal([]byte(*row.Config), &parsed); err != nil {
		return savedConfig{}
	}
	extraSection := strings.TrimSpace(parsed.ExtraSection)
	extraPosition := strings.TrimSpace(parsed.ExtraPosition)
	if len(parsed.Sections) == 0 && len(parsed.UMGroups) == 0 && parsed.Groups == nil &&
		extraSection == "" && extraPosition == "" {
		return savedConfig{}
	}
	out := savedConfig{
		Sections: normalizeSections(parsed.Sections), UMGroups: parsed.UMGroups,
		Groups: parsed.Groups, ExtraSection: extraSection, ExtraPosition: extraPosition,
		Exists: true,
	}
	if row.UpdatedByName != nil {
		out.UpdatedBy = *row.UpdatedByName
	}
	if row.UpdatedAt != nil {
		out.UpdatedAt = *row.UpdatedAt
	}
	return out
}

// payrollSectionsFromConfig falls back to the legacy payroll_configs
// gaji_karyawan section layout so existing HR grouping carries over.
func (h *handler) payrollSectionsFromConfig() []section {
	cfg, err := payrollread.NewReadService(h.d.DB).Config("gaji_karyawan")
	if err != nil || cfg == nil || len(cfg.Raw) == 0 {
		return nil
	}
	var parsed map[string]any
	if err := json.Unmarshal(cfg.Raw, &parsed); err != nil {
		return nil
	}
	labels := map[string]string{}
	if rawLabels, ok := parsed["section_labels"].(map[string]any); ok {
		for k, v := range rawLabels {
			if s, ok := v.(string); ok {
				labels[k] = s
			}
		}
	}

	out := []section{}
	switch sections := parsed["sections"].(type) {
	case map[string]any:
		keys := make([]string, 0, len(sections))
		for k := range sections {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			label := strings.TrimSpace(labels[key])
			if label == "" {
				label = legacySectionLabel(key)
			}
			out = append(out, section{Key: key, Label: label, Groups: toStringSlice(sections[key])})
		}
	case []any:
		for i, item := range sections {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			key, _ := m["key"].(string)
			if key == "" {
				key = string(rune('A' + i))
			}
			label, _ := m["label"].(string)
			if label == "" {
				label = labels[key]
			}
			if label == "" {
				label = legacySectionLabel(key)
			}
			groups := toStringSlice(m["groups"])
			if len(groups) == 0 {
				groups = toStringSlice(m["codes"])
			}
			out = append(out, section{Key: key, Label: label, Groups: groups})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return normalizeSections(out)
}

func legacySectionLabel(key string) string {
	switch key {
	case "A":
		return "A. KARYAWAN ALL IN"
	case "B":
		return "B. KARYAWAN BULANAN PRINT"
	default:
		return key
	}
}

func toStringSlice(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	return out
}

// effectiveSections returns saved sections, falling back to a page-specific
// default (Gaji: payroll sections; Uang Makan: one section with all groups).
func (h *handler) effectiveSections(page, reportType string) ([]section, savedConfig) {
	stored := h.loadStoredConfig(reportType)
	if stored.Exists && len(stored.Sections) > 0 {
		return stored.Sections, stored
	}
	if page == "uang-makan" {
		return h.umDefaultSections(), stored
	}
	if page == "rincian-bpjs" {
		// Laporan BPJS lama menyimpan section di report_configs report_type
		// "bpjs"; pakai itu bila HR sudah pernah mengaturnya.
		if legacy := h.legacyReportSections("bpjs"); len(legacy) > 0 {
			return legacy, stored
		}
		return h.groupDefaultSections(), stored
	}
	if page == "pph-kompensasi" {
		if legacy := h.legacyReportSections("rekap-pph-kompensasi"); len(legacy) > 0 {
			return legacy, stored
		}
		return h.groupDefaultSections(), stored
	}
	if fallback := h.payrollSectionsFromConfig(); len(fallback) > 0 {
		return fallback, stored
	}
	return defaultSections(), stored
}

func (h *handler) legacyReportSections(reportType string) []section {
	var raw string
	h.d.DB.Raw(`SELECT COALESCE(config,'') FROM report_configs
		WHERE report_type = ? AND deleted_at IS NULL
		ORDER BY id DESC LIMIT 1`, reportType).Scan(&raw)
	return parseLegacyReportSections(raw)
}

// groupDefaultSections membuat satu section per Group Karyawan — fallback
// laporan BPJS lama saat belum ada pengaturan section tersimpan.
func (h *handler) groupDefaultSections() []section {
	masters := h.groupMasters()
	codes := make([]string, 0, len(masters))
	for code := range masters {
		codes = append(codes, code)
	}
	sort.SliceStable(codes, func(i, j int) bool {
		left, right := masters[codes[i]], masters[codes[j]]
		if left.Order != right.Order {
			return left.Order < right.Order
		}
		return codes[i] < codes[j]
	})
	out := make([]section, 0, len(codes))
	for i, code := range codes {
		key := sectionKeyLetter(i)
		label := masters[code].Name
		if label == "" {
			label = code
		}
		out = append(out, section{
			Key:    key,
			Label:  key + ". " + strings.ToUpper(label),
			Groups: []string{code},
		})
	}
	if len(out) == 0 {
		return defaultSections()
	}
	return out
}

func (h *handler) umDefaultSections() []section {
	masters := h.groupMasters()
	codes := make([]string, 0, len(masters))
	for code := range masters {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return []section{{Key: "A", Label: "A. SEMUA KARYAWAN", Groups: codes}}
}

func newUUID() string {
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

func (h *handler) saveSections(reportType string, sections []section, userID *int64) error {
	return h.savePageConfig(reportType, map[string]any{"sections": sections}, userID)
}

func (h *handler) savePageConfig(reportType string, payload map[string]any, userID *int64) error {
	configJSON, _ := json.Marshal(payload)
	now := time.Now()

	var existing struct {
		ID int64
	}
	if err := h.d.DB.Raw(`SELECT id FROM report_configs WHERE report_type = ? LIMIT 1`, reportType).
		Scan(&existing.ID).Error; err != nil {
		return err
	}
	if existing.ID > 0 {
		updates := map[string]any{
			"config":     string(configJSON),
			"updated_at": now,
			"deleted_at": nil,
		}
		if userID != nil {
			updates["updated_by"] = *userID
		}
		return h.d.DB.Table("report_configs").Where("id = ?", existing.ID).Updates(updates).Error
	}
	row := map[string]any{
		"uuid":            newUUID(),
		"report_type":     reportType,
		"employee_groups": "[]",
		"config":          string(configJSON),
		"created_at":      now,
		"updated_at":      now,
	}
	if userID != nil {
		row["updated_by"] = *userID
	}
	return h.d.DB.Table("report_configs").Create(row).Error
}

// ───────────────────────── endpoints ─────────────────────────

func (h *handler) reportTypeForPage(page string) (string, bool) {
	reportType, ok := configPageTypes[strings.TrimSpace(page)]
	return reportType, ok
}

func sectionByKey(sections []section, key string) *section {
	for i := range sections {
		if sections[i].Key == key {
			return &sections[i]
		}
	}
	return nil
}

// effectiveExtraSection returns the section used for extra employees on the
// Gaji page: the HR-configured section when it still exists, otherwise the
// section holding the ALL IN group (legacy behavior).
func effectiveExtraSection(sections []section, stored savedConfig) string {
	if key := strings.TrimSpace(stored.ExtraSection); key != "" && sectionByKey(sections, key) != nil {
		return key
	}
	for _, sec := range sections {
		if containsString(sec.Groups, "ALL IN") {
			return sec.Key
		}
	}
	return ""
}

// effectiveExtraPosition returns the resume row label for extra employees.
func effectiveExtraPosition(stored savedConfig) string {
	if label := strings.TrimSpace(stored.ExtraPosition); label != "" {
		return label
	}
	return extraEmployeeResumeLabel
}

func (h *handler) positionOptions() []string {
	var rows []struct {
		Name string `gorm:"column:name"`
	}
	if err := h.d.DB.Raw(`SELECT DISTINCT name FROM positions
		WHERE deleted_at IS NULL AND name <> ''
		ORDER BY name`).Scan(&rows).Error; err != nil {
		return []string{}
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Name)
	}
	return out
}

type staffGroupOption struct {
	Code  string `json:"code" gorm:"column:code"`
	Name  string `json:"name" gorm:"column:name"`
	Label string `json:"label" gorm:"column:label"`
}

func (h *handler) staffGroupOptions() []staffGroupOption {
	out := []staffGroupOption{}
	if err := h.d.DB.Raw(`SELECT code, name, group_label AS label
		FROM employee_group_masters
		WHERE is_active = 1 AND deleted_at IS NULL
		ORDER BY group_label ASC, name ASC`).Scan(&out).Error; err != nil {
		return []staffGroupOption{}
	}
	return out
}

func normalizeStaffGroupCodes(input []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range input {
		code := strings.TrimSpace(raw)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}

func (h *handler) configShow(w http.ResponseWriter, r *http.Request) {
	page := strings.TrimSpace(chi.URLParam(r, "page"))
	reportType, ok := h.reportTypeForPage(page)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Pengaturan halaman laporan tidak ditemukan.")
		return
	}
	if page == "absensi-staff" {
		stored := h.loadStoredConfig(reportType)
		groups := append([]string{}, defaultAbsensiStaffGroupCodes...)
		hasSavedGroups := false
		if stored.Exists && stored.Groups != nil {
			groups = stored.Groups
			hasSavedGroups = true
		}
		httpx.JSON(w, http.StatusOK, httpx.H{
			"page":                page,
			"report_type":         reportType,
			"groups":              groups,
			"has_saved_groups":    hasSavedGroups,
			"staff_group_options": h.staffGroupOptions(),
			"group_options":       h.groupOptions(),
			"sections":            []section{},
			"updated_by":          stored.UpdatedBy,
			"updated_at":          stored.UpdatedAt,
			"is_saved":            stored.Exists,
		})
		return
	}
	sections, stored := h.effectiveSections(page, reportType)
	out := httpx.H{
		"page":          page,
		"report_type":   reportType,
		"sections":      sections,
		"group_options": h.groupOptions(),
		"updated_by":    stored.UpdatedBy,
		"updated_at":    stored.UpdatedAt,
		"is_saved":      stored.Exists,
	}
	if page == "gaji" {
		out["extra_section"] = effectiveExtraSection(sections, stored)
	}
	if page == "resume-gaji" {
		out["um_groups"] = stored.UMGroups
		if stored.UMGroups == nil {
			out["um_groups"] = []string{}
		}
		out["extra_position"] = effectiveExtraPosition(stored)
		out["position_options"] = h.positionOptions()
	}
	if page == "rekap-gaji" {
		groups := stored.Groups
		if groups == nil {
			groups = []string{}
		}
		out["groups"] = groups
		out["has_saved_groups"] = stored.Exists && stored.Groups != nil
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *handler) configUpdate(w http.ResponseWriter, r *http.Request) {
	page := strings.TrimSpace(chi.URLParam(r, "page"))
	reportType, ok := h.reportTypeForPage(page)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Pengaturan halaman laporan tidak ditemukan.")
		return
	}

	var body struct {
		Sections      []section `json:"sections"`
		UMGroups      []string  `json:"um_groups"`
		Groups        []string  `json:"groups"`
		ExtraSection  string    `json:"extra_section"`
		ExtraPosition string    `json:"extra_position"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	if page == "absensi-staff" {
		groups := normalizeStaffGroupCodes(body.Groups)
		var userID *int64
		if user := auth.UserFrom(r.Context()); user != nil {
			userID = &user.ID
		}
		if err := h.savePageConfig(reportType, map[string]any{
			"sections": []section{},
			"groups":   groups,
		}, userID); err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan laporan.")
			return
		}
		stored := h.loadStoredConfig(reportType)
		savedGroups := stored.Groups
		if savedGroups == nil {
			savedGroups = []string{}
		}
		httpx.JSON(w, http.StatusOK, httpx.H{
			"message":             "Pengaturan laporan disimpan.",
			"page":                page,
			"report_type":         reportType,
			"groups":              savedGroups,
			"has_saved_groups":    true,
			"staff_group_options": h.staffGroupOptions(),
			"group_options":       h.groupOptions(),
			"sections":            []section{},
			"updated_by":          stored.UpdatedBy,
			"updated_at":          stored.UpdatedAt,
			"is_saved":            true,
		})
		return
	}
	sections := normalizeSections(body.Sections)
	if len(sections) > 0 {
		if err := validateSections(sections); err != nil {
			httpx.Validation(w, map[string][]string{"sections": {err.Error()}})
			return
		}
	} else if page == "gaji" || page == "uang-makan" || page == "rincian-bpjs" || page == "pph-kompensasi" {
		httpx.Validation(w, map[string][]string{"sections": {"minimal satu section harus ada"}})
		return
	}

	var userID *int64
	if user := auth.UserFrom(r.Context()); user != nil {
		userID = &user.ID
	}
	payload := map[string]any{"sections": sections}
	if page == "gaji" {
		extraSection := strings.TrimSpace(body.ExtraSection)
		if extraSection != "" && sectionByKey(sections, extraSection) == nil {
			httpx.Validation(w, map[string][]string{"extra_section": {"Section karyawan extra tidak ditemukan."}})
			return
		}
		payload["extra_section"] = extraSection
	}
	if page == "resume-gaji" {
		// Simpan um_groups (pilihan grup untuk blok D. UANG MAKAN) bersama sections.
		payload["um_groups"] = body.UMGroups
		payload["sections"] = sections
		payload["extra_position"] = strings.TrimSpace(body.ExtraPosition)
	}
	if page == "rekap-gaji" {
		groups := body.Groups
		if groups == nil {
			groups = []string{}
		}
		payload["sections"] = []section{}
		payload["groups"] = groups
	}
	if err := h.savePageConfig(reportType, payload, userID); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan laporan.")
		return
	}

	stored := h.loadStoredConfig(reportType)
	out := httpx.H{
		"message":       "Pengaturan laporan disimpan.",
		"page":          page,
		"report_type":   reportType,
		"sections":      stored.Sections,
		"group_options": h.groupOptions(),
		"updated_by":    stored.UpdatedBy,
		"updated_at":    stored.UpdatedAt,
		"is_saved":      true,
	}
	if page == "gaji" {
		out["extra_section"] = effectiveExtraSection(stored.Sections, stored)
	}
	if page == "resume-gaji" {
		umGroups := stored.UMGroups
		if umGroups == nil {
			umGroups = []string{}
		}
		out["um_groups"] = umGroups
		out["extra_position"] = effectiveExtraPosition(stored)
		out["position_options"] = h.positionOptions()
	}
	if page == "rekap-gaji" {
		groups := stored.Groups
		if groups == nil {
			groups = []string{}
		}
		out["groups"] = groups
		out["has_saved_groups"] = true
	}
	httpx.JSON(w, http.StatusOK, out)
}

// options returns dropdown data for the new Laporan pages (work base,
// payroll periods, group karyawan).
func (h *handler) options(w http.ResponseWriter, _ *http.Request) {
	out := httpx.H{}

	if workBases, err := org.NewReadService(h.d.DB).ActiveWorkBases(); err == nil {
		list := make([]httpx.H, 0, len(workBases))
		for _, wb := range workBases {
			list = append(list, httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name})
		}
		out["work_bases"] = list
	} else {
		out["work_bases"] = []httpx.H{}
	}

	if periods, err := payrollread.NewReadService(h.d.DB).Periods(); err == nil {
		list := make([]httpx.H, 0, len(periods))
		for _, period := range periods {
			list = append(list, httpx.H{
				"id":         period.ID,
				"name":       period.Name,
				"start_date": period.StartDate,
				"end_date":   period.EndDate,
				"is_split":   period.IsSplit,
				"status":     period.Status,
			})
		}
		out["payroll_periods"] = list
	} else {
		out["payroll_periods"] = []httpx.H{}
	}

	out["groups"] = h.groupOptions()
	httpx.JSON(w, http.StatusOK, out)
}
