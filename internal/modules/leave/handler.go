package leave

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/core"
	"hris/internal/httpx"
)

type handler struct {
	deps *core.Deps
}

func newHandler(d *core.Deps) *handler { return &handler{deps: d} }

func (h *handler) db() *gorm.DB { return h.deps.DB }

func (h *handler) settings() *LeaveSettings { return NewLeaveSettings(h.db()) }

func (h *handler) ledger() *Ledger { return NewLedger(h.db()) }

func (h *handler) periods() *PeriodService {
	return NewPeriodService(h.db(), h.settings(), h.ledger())
}

func (h *handler) resolver() *DayResolver { return NewDayResolver(h.db(), h.settings()) }

func (h *handler) rules() *RuleService {
	return NewRuleService(h.db(), h.settings(), h.ledger())
}

func (h *handler) service() *Service {
	settings := h.settings()
	ledger := NewLedger(h.db())
	resolver := NewDayResolver(h.db(), settings)
	rules := NewRuleService(h.db(), settings, ledger)
	periods := NewPeriodService(h.db(), settings, ledger)
	return NewService(h.db(), settings, ledger, resolver, rules, periods)
}

func (h *handler) accrual() *AccrualService {
	return NewAccrualService(h.db(), h.settings(), h.ledger(), h.rules())
}

// ── Request / validation helpers ─────────────────────────────────────────

func decodeBody(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	var body map[string]any
	if r.Body == nil {
		return map[string]any{}, true
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&body); err != nil {
		// Empty body is valid for actions such as approve.
		if err.Error() == "EOF" {
			return map[string]any{}, true
		}
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return nil, false
	}
	if body == nil {
		body = map[string]any{}
	}
	return body, true
}

func fieldError(w http.ResponseWriter, field, message string) {
	httpx.Validation(w, map[string][]string{field: {message}})
}

func asString(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func asInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case float64:
		return int64(t), true
	case json.Number:
		n, err := t.Int64()
		return n, err == nil
	case int:
		return int64(t), true
	case int64:
		return t, true
	case string:
		n, err := strconv.ParseInt(t, 10, 64)
		return n, err == nil
	}
	return 0, false
}

func bodyInt64(body map[string]any, key string) (*int64, bool) {
	v, ok := body[key]
	if !ok || v == nil {
		return nil, false
	}
	n, ok := asInt64(v)
	if !ok {
		return nil, false
	}
	return &n, true
}

func bodyString(body map[string]any, key string) (string, bool) {
	v, ok := body[key]
	if !ok || v == nil {
		return "", false
	}
	s, ok := asString(v)
	return s, ok
}

func bodyBool(body map[string]any, key string) (bool, bool) {
	v, ok := body[key]
	if !ok || v == nil {
		return false, false
	}
	return boolOf(v), true
}

func parsePathID(r *http.Request, key string) (int64, bool) {
	n, err := strconv.ParseInt(chi.URLParam(r, key), 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func queryID(r *http.Request, key string) (*int64, bool, bool) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil, false, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return nil, true, false
	}
	return &n, true, true
}

func recordExists(db *gorm.DB, table string, id int64) bool {
	var found int64
	q := db.Table(table).Where("id = ?", id)
	if hasDeletedAt(table) {
		q = q.Where("deleted_at IS NULL")
	}
	return q.Select("id").Take(&found).Error == nil
}

func hasDeletedAt(table string) bool {
	switch table {
	case "work_bases", "pay_periods", "employees", "leave_types", "leave_policies", "leave_periods", "leave_requests":
		return true
	}
	return false
}

func userFrom(r *http.Request) *auth.User { return auth.UserFrom(r.Context()) }

// isHrViewer menentukan apakah pemakai boleh membaca data cuti seluruh karyawan.
// Penentunya permission, bukan setting modul: tidak ada pengajuan mandiri
// karyawan, sehingga pemegang izin cuti (termasuk yang hanya boleh melihat)
// adalah pengguna back-office. Fallback `self_service_enabled` sudah dihapus.
func (h *handler) isHrViewer(r *http.Request) bool {
	u := userFrom(r)
	if u == nil {
		return false
	}
	return u.Can("view leave") || u.Can("approve leave") || u.Can("manage leave")
}

func (h *handler) viewerEmployeeID(r *http.Request) *int64 {
	u := userFrom(r)
	if u == nil {
		return nil
	}
	var id int64
	if err := h.db().Table("employees").Select("id").
		Where("user_id = ? AND deleted_at IS NULL", u.ID).Take(&id).Error; err != nil {
		return nil
	}
	return &id
}

func (h *handler) userID(r *http.Request) int64 {
	if u := userFrom(r); u != nil {
		return u.ID
	}
	return 0
}

// ── Overlap / violations responses ───────────────────────────────────────

func writeRuleViolations(w http.ResponseWriter, violations []Violation) {
	message := "Pengajuan cuti tidak memenuhi aturan."
	if len(violations) > 0 {
		message = violations[0].Message
	}
	httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": message, "violations": violations})
}

func writeConflicts(w http.ResponseWriter, conflicts []Conflict) {
	if len(conflicts) == 0 {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message":   "Tanggal itu baru saja dipakai pengajuan lain. Muat ulang halaman lalu coba lagi.",
			"conflicts": []Conflict{},
		})
		return
	}
	httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
		"message":   overlapMessage(conflicts),
		"conflicts": conflicts,
	})
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

func toAnyList(ids []int64) any {
	out := make([]any, 0, len(ids))
	for _, id := range ids {
		out = append(out, id)
	}
	return out
}
