package pph

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

var (
	errRateNotFound     = errors.New("tarif tidak ditemukan pada versi aktif")
	errBackdatedVersion = errors.New("tanggal efektif harus setelah versi aktif")
)

func (h *handler) configPayloadFull() (map[string]any, error) {
	config, err := loadActiveConfig(h.deps.DB)
	if err != nil {
		return nil, err
	}
	versionList, err := versions(h.deps.DB)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return map[string]any{
			"config": nil, "ptkp": []any{}, "ter": []any{}, "progressive": []any{},
			"versions": versionList,
		}, nil
	}
	ptkp, err := loadPtkpRates(h.deps.DB, config.ID)
	if err != nil {
		return nil, err
	}
	ter, err := loadTerRates(h.deps.DB, config.ID)
	if err != nil {
		return nil, err
	}
	progressive, err := loadProgressiveRates(h.deps.DB, config.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"config":      configPayload(config),
		"ptkp":        ptkpPayload(ptkp),
		"ter":         terPayload(ter),
		"progressive": progressivePayload(progressive),
		"versions":    versionList,
	}, nil
}

func (h *handler) configShow(w http.ResponseWriter, _ *http.Request) {
	payload, err := h.configPayloadFull()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return
	}
	httpx.JSON(w, http.StatusOK, payload)
}

func (h *handler) activeConfigOrFail(w http.ResponseWriter) *configData {
	config, err := loadActiveConfig(h.deps.DB)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return nil
	}
	if config == nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Belum ada konfigurasi PPh. Terbitkan versi pertama terlebih dahulu.")
		return nil
	}
	return config
}

func configUsed(db *gorm.DB, configID int64) (bool, error) {
	var count int64
	err := db.Table("employee_pph").Where("pph_config_id = ?", configID).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func rejectUsedConfig(w http.ResponseWriter, db *gorm.DB, configID int64) bool {
	used, err := configUsed(db, configID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa pemakaian konfigurasi.")
		return true
	}
	if used {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Versi konfigurasi ini sudah dipakai perhitungan PPh. Terbitkan versi baru sebelum mengubah tarif.")
		return true
	}
	return false
}

func (h *handler) configSaveGeneral(w http.ResponseWriter, r *http.Request) {
	config := h.activeConfigOrFail(w)
	if config == nil {
		return
	}
	if rejectUsedConfig(w, h.deps.DB, config.ID) {
		return
	}
	body := decodeBody(r)
	errors := map[string][]string{}

	calculationMethod, _ := asString(body["calculation_method"])
	if calculationMethod != "ter" && calculationMethod != "progressive" {
		errors["calculation_method"] = []string{"Metode perhitungan harus ter atau progressive."}
	}
	pphMethod, _ := asString(body["pph_method"])
	if pphMethod != "gross" && pphMethod != "gross_up" && pphMethod != "net" {
		errors["pph_method"] = []string{"Metode PPh harus gross, gross_up, atau net."}
	}
	nonNpwpPenalty, okPenalty := asBool(body["non_npwp_penalty"])
	if !okPenalty {
		errors["non_npwp_penalty"] = []string{"Saklar penalti Non-NPWP wajib diisi."}
	}
	multiplier, okMultiplier := asFloat(body["non_npwp_multiplier"])
	if !okMultiplier || multiplier < 1 {
		errors["non_npwp_multiplier"] = []string{"Pengali Non-NPWP minimal 1."}
	}
	nikAsNpwp, okNik := asBool(body["nik_as_npwp"])
	if !okNik {
		errors["nik_as_npwp"] = []string{"Saklar NIK sebagai NPWP wajib diisi."}
	}
	isDtp, okDtp := asBool(body["is_dtp"])
	if !okDtp {
		errors["is_dtp"] = []string{"Saklar DTP wajib diisi."}
	}
	description, _ := asString(body["description"])
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}

	updates := map[string]any{
		"calculation_method":  calculationMethod,
		"pph_method":          pphMethod,
		"non_npwp_penalty":    nonNpwpPenalty,
		"non_npwp_multiplier": multiplier,
		"nik_as_npwp":         nikAsNpwp,
		"is_dtp":              isDtp,
		"description":         nullIfEmpty(description),
		"updated_at":          time.Now(),
	}
	if uid := h.userID(r); uid != nil {
		updates["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("pph_configs").Where("id = ?", config.ID).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan konfigurasi.")
		return
	}
	updated, err := configByID(h.deps.DB, config.ID)
	if err != nil || updated == nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi yang disimpan.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Konfigurasi umum disimpan.",
		"config":  configPayload(updated),
	})
}

type rateInput struct {
	ID        int64
	MinIncome float64
	MaxIncome sql.NullFloat64
	Rate      float64
	Value     float64
}

func parseRates(body map[string]any, withIncome bool) ([]rateInput, bool) {
	raw, ok := body["rates"].([]any)
	if !ok || len(raw) == 0 {
		return nil, false
	}
	out := make([]rateInput, 0, len(raw))
	for _, item := range raw {
		m := asMap(item)
		id, okID := asInt(m["id"])
		if !okID || id <= 0 {
			return nil, false
		}
		ri := rateInput{ID: int64(id)}
		if withIncome {
			minIncome, ok := asFloat(m["min_income"])
			if !ok || minIncome < 0 {
				return nil, false
			}
			ri.MinIncome = minIncome
			if v, present := m["max_income"]; present && v != nil {
				if text, isText := v.(string); isText && strings.TrimSpace(text) == "" {
					// empty input = no upper bound
				} else {
					maxIncome, ok := asFloat(v)
					if !ok || maxIncome < 0 {
						return nil, false
					}
					ri.MaxIncome = sql.NullFloat64{Float64: maxIncome, Valid: true}
				}
			}
			rate, ok := asFloat(m["rate"])
			if !ok || rate < 0 || rate > 100 {
				return nil, false
			}
			ri.Rate = rate
		} else {
			value, ok := asFloat(m["value"])
			if !ok || value < 0 {
				return nil, false
			}
			ri.Value = value
		}
		out = append(out, ri)
	}
	return out, true
}

func (h *handler) configSavePtkp(w http.ResponseWriter, r *http.Request) {
	config := h.activeConfigOrFail(w)
	if config == nil {
		return
	}
	if rejectUsedConfig(w, h.deps.DB, config.ID) {
		return
	}
	rates, ok := parseRates(decodeBody(r), false)
	if !ok {
		invalid(w, "rates", "Daftar tarif PTKP wajib diisi.")
		return
	}
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, rate := range rates {
			var count int64
			if err := tx.Table("ptkp_rates").Where("id = ? AND pph_config_id = ?", rate.ID, config.ID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return errRateNotFound
			}
			if err := tx.Table("ptkp_rates").Where("id = ?", rate.ID).
				Updates(map[string]any{"value": rate.Value, "updated_at": time.Now()}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errRateNotFound) {
		invalid(w, "rates", "Tarif PTKP tidak ditemukan pada versi aktif.")
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan tarif PTKP.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Tarif PTKP disimpan."})
}

func (h *handler) configSaveTer(w http.ResponseWriter, r *http.Request) {
	config := h.activeConfigOrFail(w)
	if config == nil {
		return
	}
	if rejectUsedConfig(w, h.deps.DB, config.ID) {
		return
	}
	rates, ok := parseRates(decodeBody(r), true)
	if !ok {
		invalid(w, "rates", "Daftar tarif TER wajib diisi.")
		return
	}
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, rate := range rates {
			var count int64
			if err := tx.Table("ter_rates").Where("id = ? AND pph_config_id = ?", rate.ID, config.ID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return errRateNotFound
			}
			if err := tx.Table("ter_rates").Where("id = ?", rate.ID).Updates(map[string]any{
				"min_income": rate.MinIncome, "max_income": nullFloat(rate.MaxIncome),
				"rate": rate.Rate, "updated_at": time.Now(),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errRateNotFound) {
		invalid(w, "rates", "Tarif TER tidak ditemukan pada versi aktif.")
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan tarif TER.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Tarif TER disimpan."})
}

func (h *handler) configSaveProgressive(w http.ResponseWriter, r *http.Request) {
	config := h.activeConfigOrFail(w)
	if config == nil {
		return
	}
	if rejectUsedConfig(w, h.deps.DB, config.ID) {
		return
	}
	rates, ok := parseRates(decodeBody(r), true)
	if !ok {
		invalid(w, "rates", "Daftar tarif progresif wajib diisi.")
		return
	}
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, rate := range rates {
			var count int64
			if err := tx.Table("progressive_rates").Where("id = ? AND pph_config_id = ?", rate.ID, config.ID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return errRateNotFound
			}
			if err := tx.Table("progressive_rates").Where("id = ?", rate.ID).Updates(map[string]any{
				"min_income": rate.MinIncome, "max_income": nullFloat(rate.MaxIncome),
				"rate": rate.Rate, "updated_at": time.Now(),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errRateNotFound) {
		invalid(w, "rates", "Tarif progresif tidak ditemukan pada versi aktif.")
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan tarif progresif.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Tarif progresif disimpan."})
}

func nullFloat(v sql.NullFloat64) any {
	if !v.Valid {
		return nil
	}
	return v.Float64
}

// ─── Publish ──────────────────────────────────────────────────────────────

type generalFields struct {
	CalculationMethod *string
	PphMethod         *string
	NonNpwpPenalty    *bool
	NonNpwpMultiplier *float64
	NikAsNpwp         *bool
	IsDtp             *bool
	Description       *string
}

func parseGeneral(body map[string]any) (generalFields, bool) {
	var g generalFields
	if v, present := body["calculation_method"]; present {
		s, _ := asString(v)
		if s != "ter" && s != "progressive" {
			return g, false
		}
		g.CalculationMethod = &s
	}
	if v, present := body["pph_method"]; present {
		s, _ := asString(v)
		if s != "gross" && s != "gross_up" && s != "net" {
			return g, false
		}
		g.PphMethod = &s
	}
	if v, present := body["non_npwp_penalty"]; present {
		b, _ := asBool(v)
		g.NonNpwpPenalty = &b
	}
	if v, present := body["non_npwp_multiplier"]; present {
		f, ok := asFloat(v)
		if !ok || f < 1 {
			return g, false
		}
		g.NonNpwpMultiplier = &f
	}
	if v, present := body["nik_as_npwp"]; present {
		b, _ := asBool(v)
		g.NikAsNpwp = &b
	}
	if v, present := body["is_dtp"]; present {
		b, _ := asBool(v)
		g.IsDtp = &b
	}
	if v, present := body["description"]; present {
		s, _ := asString(v)
		g.Description = &s
	}
	return g, true
}

func (g generalFields) apply(m map[string]any) {
	if g.CalculationMethod != nil {
		m["calculation_method"] = *g.CalculationMethod
	}
	if g.PphMethod != nil {
		m["pph_method"] = *g.PphMethod
	}
	if g.NonNpwpPenalty != nil {
		m["non_npwp_penalty"] = *g.NonNpwpPenalty
	}
	if g.NonNpwpMultiplier != nil {
		m["non_npwp_multiplier"] = *g.NonNpwpMultiplier
	}
	if g.NikAsNpwp != nil {
		m["nik_as_npwp"] = *g.NikAsNpwp
	}
	if g.IsDtp != nil {
		m["is_dtp"] = *g.IsDtp
	}
	if g.Description != nil {
		m["description"] = nullIfEmpty(*g.Description)
	}
}

func (h *handler) configPublish(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	effectiveDate, _ := asString(body["effective_date"])
	parsed, okDate := parseDate(effectiveDate)
	if !okDate {
		invalid(w, "effective_date", "Tanggal efektif wajib berupa tanggal yang valid.")
		return
	}
	general, ok := parseGeneral(body)
	if !ok {
		invalid(w, "config", "Nilai konfigurasi tidak valid.")
		return
	}
	uid := h.userID(r)

	var sameDate configData
	sameErr := h.deps.DB.Table("pph_configs").
		Select(`id, version, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date, is_active,
			calculation_method, pph_method, non_npwp_penalty, non_npwp_multiplier,
			nik_as_npwp, is_dtp, description`).
		Where("deleted_at IS NULL AND DATE(effective_date) = ?", effectiveDate).
		Limit(1).Take(&sameDate).Error
	if sameErr != nil && !errors.Is(sameErr, gorm.ErrRecordNotFound) {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa versi pada tanggal efektif.")
		return
	}
	if sameErr == nil {
		used, err := configUsed(h.deps.DB, sameDate.ID)
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa pemakaian konfigurasi.")
			return
		}
		if used {
			httpx.Err(w, http.StatusUnprocessableEntity,
				"Versi pada tanggal ini sudah dipakai perhitungan PPh. Pilih tanggal efektif baru untuk menerbitkan versi.")
			return
		}
	}

	endDate := formatDate(parsed.AddDate(0, 0, -1))
	var resultID int64

	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		if sameErr == nil {
			updates := map[string]any{"is_active": true, "updated_at": time.Now()}
			general.apply(updates)
			if uid != nil {
				updates["updated_by"] = *uid
			}
			if err := tx.Table("pph_configs").Where("id = ?", sameDate.ID).Updates(updates).Error; err != nil {
				return err
			}
			closeUpdates := map[string]any{"is_active": false, "end_date": endDate, "updated_at": time.Now()}
			if uid != nil {
				closeUpdates["updated_by"] = *uid
			}
			if err := tx.Table("pph_configs").Where("id <> ? AND is_active = 1", sameDate.ID).
				Updates(closeUpdates).Error; err != nil {
				return err
			}
			resultID = sameDate.ID
			return nil
		}

		current, err := loadActiveConfig(tx)
		if err != nil {
			return err
		}
		if current != nil && effectiveDate <= current.EffectiveDate {
			return errBackdatedVersion
		}
		if current != nil {
			closeUpdates := map[string]any{"is_active": false, "end_date": endDate, "updated_at": time.Now()}
			if uid != nil {
				closeUpdates["updated_by"] = *uid
			}
			if err := tx.Table("pph_configs").Where("id = ?", current.ID).Updates(closeUpdates).Error; err != nil {
				return err
			}
		}

		var maxVersion int
		if err := tx.Table("pph_configs").Select("COALESCE(MAX(version),0)").Scan(&maxVersion).Error; err != nil {
			return err
		}
		row := map[string]any{
			"uuid": uuid(), "version": maxVersion + 1, "effective_date": effectiveDate,
			"is_active": true, "scope_type": "instance", "scope_id": nil,
			"calculation_method": "ter", "pph_method": "gross",
			"non_npwp_penalty": true, "non_npwp_multiplier": 1.20,
			"nik_as_npwp": true, "is_dtp": false,
			"created_at": time.Now(), "updated_at": time.Now(),
		}
		if current != nil {
			// A new version inherits the current general settings; only the
			// fields explicitly sent by the publisher override them.
			row["calculation_method"] = current.CalculationMethod
			row["pph_method"] = current.PphMethod
			row["non_npwp_penalty"] = current.NonNpwpPenalty != 0
			row["non_npwp_multiplier"] = current.NonNpwpMultiplier
			row["nik_as_npwp"] = current.NikAsNpwp != 0
			row["is_dtp"] = current.IsDtp != 0
			row["description"] = nullableStr(current.Description)
		}
		general.apply(row)
		if uid != nil {
			row["created_by"] = *uid
			row["updated_by"] = *uid
		}
		if err := tx.Table("pph_configs").Create(row).Error; err != nil {
			return err
		}
		var newID int64
		if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&newID).Error; err != nil {
			return err
		}
		resultID = newID
		if current != nil {
			if err := h.cloneRates(tx, current.ID, newID, uid); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errBackdatedVersion) {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Tanggal efektif versi baru harus setelah tanggal efektif versi aktif.")
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menerbitkan versi konfigurasi.")
		return
	}

	result, err := configByID(h.deps.DB, resultID)
	if err != nil || result == nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat versi konfigurasi yang diterbitkan.")
		return
	}
	payload, err := h.configPayloadFull()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi setelah publish.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Versi " + itoa(result.Version) + " berlaku mulai " + result.EffectiveDate + ".",
		"config":  configPayload(result),
		"payload": payload,
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

func (h *handler) cloneRates(tx *gorm.DB, fromID, toID int64, uid *int64) error {
	ptkp, err := loadPtkpRates(tx, fromID)
	if err != nil {
		return err
	}
	for _, r := range ptkp {
		row := map[string]any{
			"pph_config_id": toID, "status_code": r.StatusCode, "status_name": r.StatusName,
			"value": r.Value, "sort_order": r.SortOrder, "is_active": true,
			"created_at": time.Now(), "updated_at": time.Now(),
		}
		if uid != nil {
			row["created_by"] = *uid
		}
		if err := tx.Table("ptkp_rates").Create(row).Error; err != nil {
			return err
		}
	}
	ter, err := loadTerRates(tx, fromID)
	if err != nil {
		return err
	}
	for _, r := range ter {
		row := map[string]any{
			"pph_config_id": toID, "category": r.Category, "min_income": r.MinIncome,
			"max_income": nullFloat(r.MaxIncome), "rate": r.Rate, "sort_order": r.SortOrder,
			"created_at": time.Now(), "updated_at": time.Now(),
		}
		if uid != nil {
			row["created_by"] = *uid
		}
		if err := tx.Table("ter_rates").Create(row).Error; err != nil {
			return err
		}
	}
	progressive, err := loadProgressiveRates(tx, fromID)
	if err != nil {
		return err
	}
	for _, r := range progressive {
		row := map[string]any{
			"pph_config_id": toID, "min_income": r.MinIncome, "max_income": nullFloat(r.MaxIncome),
			"rate": r.Rate, "description": nullableStr(r.Description), "sort_order": r.SortOrder,
			"created_at": time.Now(), "updated_at": time.Now(),
		}
		if uid != nil {
			row["created_by"] = *uid
		}
		if err := tx.Table("progressive_rates").Create(row).Error; err != nil {
			return err
		}
	}
	return nil
}
