package commissioning

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

type SessionListItem struct {
	Session
	Progress Gate `json:"progress"`
}

type createSessionBody struct {
	TemplateID int64  `json:"template_id"`
	Title      string `json:"title"`
	AppVersion string `json:"app_version"`
	Notes      string `json:"notes"`
}

type updateSessionBody struct {
	Title       *string `json:"title"`
	AppVersion  *string `json:"app_version"`
	Notes       *string `json:"notes"`
	LockVersion int     `json:"lock_version"`
}

func (h *handler) listTemplates(w http.ResponseWriter, _ *http.Request) {
	var rows []struct {
		ID        int64  `gorm:"column:id" json:"id"`
		Code      string `gorm:"column:code" json:"code"`
		Version   int    `gorm:"column:version" json:"version"`
		Title     string `gorm:"column:title" json:"title"`
		SourceDoc string `gorm:"column:source_doc" json:"source_doc"`
	}
	if err := h.deps.DB.Table("commissioning_templates").
		Select("id, code, version, title, source_doc").
		Where("is_active = 1").Order("code, version DESC").Scan(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat template commissioning.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": rows})
}

func (h *handler) listSessions(w http.ResponseWriter, r *http.Request) {
	page, perPage := httpx.PageParams(r, 15)
	offset := (page - 1) * perPage

	where := []string{"1=1"}
	args := []any{}
	if status := strings.TrimSpace(r.URL.Query().Get("status")); status != "" {
		where = append(where, "status = ?")
		args = append(args, status)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		where = append(where, "title LIKE ?")
		args = append(args, "%"+q+"%")
	}
	clause := strings.Join(where, " AND ")

	var total int64
	if err := h.deps.DB.Table("commissioning_sessions").Where(clause, args...).Count(&total).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi commissioning.")
		return
	}
	var sessions []Session
	if err := h.deps.DB.Table("commissioning_sessions").Where(clause, args...).
		Order("created_at DESC").Offset(offset).Limit(perPage).Find(&sessions).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi commissioning.")
		return
	}

	ids := make([]int64, 0, len(sessions))
	for _, session := range sessions {
		ids = append(ids, session.ID)
	}
	progressBySession := h.loadSessionProgress(ids)
	items := make([]SessionListItem, 0, len(sessions))
	for _, session := range sessions {
		items = append(items, SessionListItem{Session: session, Progress: progressBySession[session.ID]})
	}

	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}
	base := "/api/v1/commissioning/sessions"
	link := func(p int) string {
		return base + "?page=" + strconv.Itoa(p) + "&per_page=" + strconv.Itoa(perPage)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": items,
		"links": httpx.H{
			"first": link(1),
			"last":  link(lastPage),
			"prev":  nil,
			"next":  nil,
		},
		"meta": httpx.H{
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
		},
	})
}

func (h *handler) loadSessionProgress(ids []int64) map[int64]Gate {
	out := map[int64]Gate{}
	if len(ids) == 0 {
		return out
	}
	var rows []struct {
		SessionID int64 `gorm:"column:session_id"`
		Total     int   `gorm:"column:total"`
		DevDone   int   `gorm:"column:dev_done"`
		HRDone    int   `gorm:"column:hr_done"`
		FailCount int   `gorm:"column:fail_count"`
	}
	_ = h.deps.DB.Raw(`SELECT session_id, COUNT(*) AS total,
		SUM(dev_status IN ('pass','na')) AS dev_done,
		SUM(hr_status IN ('pass','na')) AS hr_done,
		SUM(dev_status = 'fail' OR hr_status = 'fail') AS fail_count
		FROM commissioning_session_items
		WHERE session_id IN ?
		GROUP BY session_id`, ids).Scan(&rows).Error
	failBySession := map[int64]int{}
	for _, row := range rows {
		failBySession[row.SessionID] = row.FailCount
		out[row.SessionID] = Gate{
			DevTotal: row.Total,
			DevDone:  row.DevDone,
			HRTotal:  row.Total,
			HRDone:   row.HRDone,
			Problems: []string{},
		}
	}

	var findingRows []struct {
		SessionID int64  `gorm:"column:session_id"`
		Priority  string `gorm:"column:priority"`
		Status    string `gorm:"column:status"`
		Count     int    `gorm:"column:count"`
	}
	_ = h.deps.DB.Raw(`SELECT session_id, priority, status, COUNT(*) AS count
		FROM commissioning_findings
		WHERE session_id IN ?
		GROUP BY session_id, priority, status`, ids).Scan(&findingRows).Error
	for _, row := range findingRows {
		if row.Status == "verified" || row.Status == "cancelled" {
			continue
		}
		gate := out[row.SessionID]
		gate.FindingsActive += row.Count
		switch row.Priority {
		case "P0":
			gate.P0Active += row.Count
		case "P1":
			gate.P1Active += row.Count
		case "P2":
			gate.P2Active += row.Count
		}
		out[row.SessionID] = gate
	}
	for id, gate := range out {
		gate.Ready = gate.DevDone == gate.DevTotal && gate.HRDone == gate.HRTotal &&
			gate.P0Active == 0 && gate.P1Active == 0 && failBySession[id] == 0
		out[id] = gate
	}
	return out
}

func (h *handler) createSession(w http.ResponseWriter, r *http.Request) {
	var body createSessionBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Validation(w, map[string][]string{"body": {"Body tidak valid."}})
		return
	}
	if body.TemplateID <= 0 {
		httpx.Validation(w, map[string][]string{"template_id": {"Template wajib dipilih."}})
		return
	}
	userID := currentUserID(r)
	session, err := h.createSessionRecord(body.TemplateID, Template{}, body.Title, body.AppVersion, body.Notes, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Validation(w, map[string][]string{"template_id": {"Template tidak ditemukan atau tidak aktif."}})
			return
		}
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat sesi commissioning.")
		return
	}
	h.writeAudit(r, "session.create", "commissioning_session", session.ID, nil, session)
	detail, err := h.loadSessionDetail(session.ID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Sesi dibuat tetapi gagal dimuat.")
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"data": detail})
}

func (h *handler) showSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	detail, err := h.loadSessionDetail(id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Err(w, http.StatusNotFound, "Sesi commissioning tidak ditemukan.")
			return
		}
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi commissioning.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": detail})
}

func (h *handler) updateSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body updateSessionBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Validation(w, map[string][]string{"body": {"Body tidak valid."}})
		return
	}
	current, err := h.loadSession(id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Err(w, http.StatusNotFound, "Sesi commissioning tidak ditemukan.")
			return
		}
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi commissioning.")
		return
	}
	title := current.Title
	if body.Title != nil {
		title = strings.TrimSpace(*body.Title)
	}
	appVersion := current.AppVersion
	if body.AppVersion != nil {
		appVersion = strings.TrimSpace(*body.AppVersion)
	}
	notes := current.Notes
	if body.Notes != nil {
		notes = *body.Notes
	}
	if title == "" {
		httpx.Validation(w, map[string][]string{"title": {"Judul wajib diisi."}})
		return
	}
	updated, err := h.updateSessionRecord(id, title, appVersion, notes, body.LockVersion)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.Err(w, http.StatusNotFound, "Sesi commissioning tidak ditemukan.")
		case errors.Is(err, ErrConflict):
			httpx.Err(w, http.StatusConflict, "Sesi sudah berubah. Muat ulang lalu coba lagi.")
		case errors.Is(err, ErrLocked):
			httpx.Err(w, http.StatusConflict, "Sesi sudah dikunci.")
		default:
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan sesi commissioning.")
		}
		return
	}
	h.writeAudit(r, "session.update", "commissioning_session", id, current, updated)
	detail, err := h.loadSessionDetail(id)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Sesi tersimpan tetapi gagal dimuat.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": detail})
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return 0, false
	}
	return id, true
}
