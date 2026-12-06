package detect

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
	"hris/internal/modules/detect/engine"
)

const dateLayout = "2006-01-02"

type startRunBody struct {
	WorkBaseID  int64  `json:"work_base_id"`
	PayPeriodID int64  `json:"pay_period_id"`
	Mode        string `json:"mode"`
}

// normalizeRunMode maps the request value to a known variant.
func normalizeRunMode(raw string) (string, bool) {
	switch raw {
	case "", "pattern":
		return "pattern", true
	case "roster":
		return "roster", true
	}
	return "", false
}

// periodHintsFor resolves the hint set for the audited period. Persoalan
// roster diteruskan sebagai error: run roster tidak boleh diam-diam menjadi
// run pola.
func periodHintsFor(mode string, pattern map[int64]engine.ShiftHint, loadRoster func() (map[int64]engine.ShiftHint, error)) (map[int64]engine.ShiftHint, error) {
	if mode != "roster" {
		return pattern, nil
	}
	roster, err := loadRoster()
	if err != nil {
		return nil, err
	}
	return mergeRosterHints(pattern, roster), nil
}

// mergeRosterHints keeps the pattern direction as fallback and overlays the
// roster's per-date hints. The input maps are not modified.
func mergeRosterHints(pattern, roster map[int64]engine.ShiftHint) map[int64]engine.ShiftHint {
	out := make(map[int64]engine.ShiftHint, len(pattern)+len(roster))
	for empID, base := range pattern {
		merged := base
		if rh, ok := roster[empID]; ok {
			merged.ByDate = rh.ByDate
		}
		out[empID] = merged
	}
	for empID, rh := range roster {
		if _, ok := out[empID]; !ok {
			out[empID] = rh
		}
	}
	return out
}

func currentUserID(r *http.Request) int64 {
	if u := auth.UserFrom(r.Context()); u != nil {
		return u.ID
	}
	return 0
}

func (h *handler) startRun(w http.ResponseWriter, r *http.Request) {
	var body startRunBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Validation(w, map[string][]string{"body": {"Body tidak valid."}})
		return
	}
	mode, ok := normalizeRunMode(body.Mode)
	if !ok {
		httpx.Validation(w, map[string][]string{"mode": {"The mode field is invalid."}})
		return
	}
	errors := map[string][]string{}
	if body.WorkBaseID == 0 {
		errors["work_base_id"] = []string{"The work base id field is required."}
	}
	if body.PayPeriodID == 0 {
		errors["pay_period_id"] = []string{"The pay period id field is required."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}

	var workBase struct {
		ID       int64 `gorm:"column:id"`
		IsActive bool  `gorm:"column:is_active"`
	}
	h.deps.DB.Raw(`SELECT id, is_active FROM work_bases
		WHERE id = ? AND deleted_at IS NULL`, body.WorkBaseID).Scan(&workBase)
	if workBase.ID == 0 || !workBase.IsActive {
		errors["work_base_id"] = []string{"Work base tidak ditemukan atau tidak aktif."}
		httpx.Validation(w, errors)
		return
	}

	var period struct {
		StartDate sql.NullString `gorm:"column:start_date"`
		EndDate   sql.NullString `gorm:"column:end_date"`
	}
	h.deps.DB.Raw(`SELECT DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date
		FROM pay_periods WHERE id = ? AND deleted_at IS NULL`, body.PayPeriodID).Scan(&period)
	if !period.StartDate.Valid || !period.EndDate.Valid {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak valid."}})
		return
	}

	if active, err := h.store.ActiveRun(body.WorkBaseID, body.PayPeriodID, mode); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa run aktif.")
		return
	} else if active != nil {
		httpx.Err(w, http.StatusConflict, "Deteksi untuk periode ini sedang berjalan.")
		return
	}

	config, _ := json.Marshal(h.cfg)
	var createdBy *int64
	if uid := currentUserID(r); uid > 0 {
		createdBy = &uid
	}
	uuid, err := h.store.InsertQueuedRun(RunParams{
		WorkBaseID:     body.WorkBaseID,
		PayPeriodID:    body.PayPeriodID,
		StartDate:      period.StartDate.String,
		EndDate:        period.EndDate.String,
		Mode:           mode,
		CreatedBy:      createdBy,
		ConfigSnapshot: config,
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat run deteksi.")
		return
	}
	go h.executeRun(uuid)
	httpx.JSON(w, http.StatusAccepted, httpx.H{"data": httpx.H{"uuid": uuid}})
}

func (h *handler) listRuns(w http.ResponseWriter, r *http.Request) {
	workBaseID := intQuery(r, "work_base_id", 0)
	periodID := intQuery(r, "pay_period_id", 0)
	if workBaseID == 0 || periodID == 0 {
		httpx.Validation(w, map[string][]string{"scope": {"work_base_id dan pay_period_id wajib."}})
		return
	}
	runs, err := h.store.ListRuns(workBaseID, periodID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat riwayat run.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": runs})
}

func (h *handler) runStatus(w http.ResponseWriter, r *http.Request) {
	uuid := chi.URLParam(r, "uuid")
	run, err := h.store.GetRun(uuid)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat run.")
		return
	}
	if run == nil {
		httpx.Err(w, http.StatusNotFound, "Run tidak ditemukan.")
		return
	}
	active, _ := h.store.IsActive(run)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": run, "active": active})
}

// executeRun is the background job. It never reads att_prepares, rosters,
// shifts, or work patterns.
func (h *handler) executeRun(uuid string) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("detect: run %s panic: %v", uuid, rec)
			_ = h.store.FinishRun(uuid, "failed", fmt.Sprintf("panic: %v", rec), nil)
		}
	}()

	run, err := h.store.GetRun(uuid)
	if err != nil || run == nil {
		log.Printf("detect: run %s not found: %v", uuid, err)
		return
	}
	start, errStart := time.ParseInLocation(dateLayout, run.StartDate, time.Local)
	end, errEnd := time.ParseInLocation(dateLayout, run.EndDate, time.Local)
	if errStart != nil || errEnd != nil {
		_ = h.store.FinishRun(uuid, "failed", "tanggal periode tidak valid", nil)
		return
	}

	_ = h.store.UpdateRunProgress(uuid, "loading", 0, 0, "")
	empIDs, err := h.store.FindEmployeeIDs(run.WorkBaseID, run.PayPeriodID, start, end)
	if err != nil {
		_ = h.store.FinishRun(uuid, "failed", "gagal memuat karyawan: "+err.Error(), nil)
		return
	}
	_, empCodes, _ := h.store.EmployeeCodeMap(empIDs)
	// Arah shift dari pola kerja; dipakai hanya untuk memutus ambiguitas
	// siang/malam, bukan sebagai bukti kehadiran. Profil histori selalu
	// memakai hint pola agar kedua varian belajar pola yang sama.
	patternHints, _ := h.store.EmployeeShiftHints(empIDs, start, end)
	periodHints, hintErr := periodHintsFor(run.Mode, patternHints, func() (map[int64]engine.ShiftHint, error) {
		return h.store.EmployeeRosterShiftHints(empIDs, start, end)
	})
	if hintErr != nil {
		_ = h.store.FinishRun(uuid, "failed", "gagal memuat shift roster: "+hintErr.Error(), nil)
		return
	}

	horizonStart := start.AddDate(0, 0, -h.cfg.BufferDays)
	horizonEnd := end.AddDate(0, 0, h.cfg.BufferDays)
	historyStart := start.AddDate(0, 0, -h.cfg.HistoryWindowDays)

	raw, err := h.store.LoadRawTaps(empIDs, horizonStart, horizonEnd)
	if err != nil {
		_ = h.store.FinishRun(uuid, "failed", "gagal memuat scan: "+err.Error(), nil)
		return
	}
	history, err := h.store.LoadRawTaps(empIDs, historyStart, start)
	if err != nil {
		_ = h.store.FinishRun(uuid, "failed", "gagal memuat histori: "+err.Error(), nil)
		return
	}

	detector := engine.New(h.cfg)
	profiles := make(map[int64]engine.Profile)
	var allSamples []engine.Session
	for i, empID := range empIDs {
		emp := engine.EmployeeTaps{EmpID: empID, EmpCode: empCodes[empID], Taps: history[empID], ShiftHint: patternHints[empID]}
		samples := detector.BootstrapSamples(emp, start)
		if len(samples) > 0 {
			profiles[empID] = engine.BuildProfile(empID, samples, start, h.cfg)
			allSamples = append(allSamples, samples...)
		}
		if i%20 == 0 {
			_ = h.store.UpdateRunProgress(uuid, "profiling", i, len(empIDs), "")
		}
	}
	population := engine.BuildPopulationProfile(allSamples, start, h.cfg)
	for _, empID := range empIDs {
		if _, ok := profiles[empID]; !ok && population.Samples > 0 {
			profiles[empID] = population
		}
	}

	employees := make([]engine.EmployeeTaps, 0, len(empIDs))
	for _, empID := range empIDs {
		employees = append(employees, engine.EmployeeTaps{EmpID: empID, EmpCode: empCodes[empID], Taps: raw[empID], ShiftHint: periodHints[empID]})
	}
	_ = h.store.UpdateRunProgress(uuid, "detecting", 0, len(employees), "")
	results := detector.Detect(engine.PeriodInput{
		PeriodStart: start,
		PeriodEnd:   end,
		Employees:   employees,
		Profiles:    profiles,
	})

	if err := h.store.InsertResults(uuid, results, profiles); err != nil {
		_ = h.store.FinishRun(uuid, "failed", "gagal menyimpan hasil: "+err.Error(), nil)
		return
	}

	// Watermark and completeness.
	maxScan, hasScan, _ := h.store.MaxScanTime(empIDs, start, end)
	var maxUpdated sql.NullTime
	h.deps.DB.Raw(`SELECT MAX(updated_at) FROM att_raw_logs WHERE scan_datetime BETWEEN ? AND ?`,
		horizonStart, horizonEnd).Scan(&maxUpdated)
	wm := watermark{
		Taps:       countTaps(raw),
		MaxScan:    formatTime(maxScan),
		MaxUpdated: formatNullTime(maxUpdated),
	}
	watermarkJSON, _ := json.Marshal(wm)

	warnings := []string{}
	if !hasScan || maxScan.Before(end) {
		warnings = append(warnings, "DATA_INCOMPLETE")
	}
	if prev, _ := h.store.LatestDoneOther(run.WorkBaseID, run.PayPeriodID, uuid, run.Mode); prev != nil {
		if len(prev.InputWatermark) > 0 && string(prev.InputWatermark) != string(watermarkJSON) {
			warnings = append(warnings, "DATA_CHANGED_SINCE_RUN")
			_ = h.store.MarkStale(prev.UUID)
		}
	}
	warningsJSON, _ := json.Marshal(warnings)

	unmapped, _ := h.store.CountUnmappedTaps(empIDs, horizonStart, horizonEnd)
	summary := runSummary{
		Employees:     len(employees),
		Sessions:      countSessions(results),
		NeedsAudit:    countAudit(results),
		NoProfile:     countNoProfile(results),
		UnmappedTaps:  unmapped,
		BufferDropped: countBufferDropped(results),
	}
	summaryJSON, _ := json.Marshal(summary)

	_ = h.store.UpdateRunInputs(uuid, watermarkJSON, warningsJSON)
	_ = h.store.FinishRun(uuid, "done", "", summaryJSON)
	_ = h.store.MarkSuperseded(run.WorkBaseID, run.PayPeriodID, uuid, run.Mode)
}

type watermark struct {
	Taps       int    `json:"taps"`
	MaxScan    string `json:"max_scan"`
	MaxUpdated string `json:"max_updated"`
}

type runSummary struct {
	Employees     int   `json:"employees"`
	Sessions      int   `json:"sessions"`
	NeedsAudit    int   `json:"needs_audit"`
	NoProfile     int   `json:"no_profile"`
	UnmappedTaps  int64 `json:"unmapped_taps"`
	BufferDropped int   `json:"buffer_dropped"`
}

func countTaps(raw map[int64][]engine.RawTap) int {
	n := 0
	for _, taps := range raw {
		n += len(taps)
	}
	return n
}

func countSessions(results []engine.Result) int {
	n := 0
	for _, r := range results {
		n += len(r.Sessions)
	}
	return n
}

func countAudit(results []engine.Result) int {
	n := 0
	for _, r := range results {
		for _, s := range r.Sessions {
			if s.NeedsAudit {
				n++
			}
		}
	}
	return n
}

func countNoProfile(results []engine.Result) int {
	n := 0
	for _, r := range results {
		if r.NoProfile {
			n++
		}
	}
	return n
}

func countBufferDropped(results []engine.Result) int {
	n := 0
	for _, r := range results {
		n += r.BufferDropped
	}
	return n
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func formatNullTime(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return t.Time.Format("2006-01-02 15:04:05")
}

func intQuery(r *http.Request, key string, fallback int64) int64 {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	var v int64
	if _, err := fmt.Sscanf(raw, "%d", &v); err != nil {
		return fallback
	}
	return v
}
