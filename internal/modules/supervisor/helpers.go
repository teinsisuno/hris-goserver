package supervisor

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type workBase struct {
	ID   int64  `gorm:"column:id" json:"id"`
	Code string `gorm:"column:code" json:"code"`
	Name string `gorm:"column:name" json:"name"`
}

type payPeriod struct {
	ID          int64          `gorm:"column:id" json:"id"`
	Name        string         `gorm:"column:name" json:"name"`
	PeriodYear  int            `gorm:"column:period_year" json:"period_year"`
	PeriodMonth int            `gorm:"column:period_month" json:"period_month"`
	StartDate   sql.NullString `gorm:"column:start_date" json:"-"`
	EndDate     sql.NullString `gorm:"column:end_date" json:"-"`
	IsSplit     bool           `gorm:"column:is_split" json:"is_split"`
}

func (p payPeriod) Start() string {
	if p.StartDate.Valid {
		return p.StartDate.String
	}
	return ""
}

func (p payPeriod) End() string {
	if p.EndDate.Valid {
		return p.EndDate.String
	}
	return ""
}

// scopeAllows memastikan permintaan menyebut work_base_id yang sama dengan
// baris yang akan diakses/diubah. work_base_id dibaca dari body JSON (bila ada)
// atau query string.
func scopeAllows(r *http.Request, body map[string]any, rowWorkBaseID int64) bool {
	id := int64(0)
	if body != nil {
		id = bodyInt64(body, "work_base_id")
	}
	if id <= 0 && r != nil {
		if parsed, ok := parseID(r.URL.Query().Get("work_base_id")); ok {
			id = parsed
		}
	}
	return id > 0 && id == rowWorkBaseID
}

func (h *handler) withDB(tx *gorm.DB) *handler {
	cp := *h
	deps := *h.deps
	deps.DB = tx
	cp.deps = &deps
	return &cp
}

func actorFrom(r *http.Request) *auth.User {
	return auth.UserFrom(r.Context())
}

func parseID(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// resolveWorkBase memvalidasi work_base_id dan memastikan work base ada & aktif.
func (h *handler) resolveWorkBase(w http.ResponseWriter, rawID string) (workBase, bool) {
	id, ok := parseID(rawID)
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base wajib dipilih."}})
		return workBase{}, false
	}
	var wb workBase
	err := h.deps.DB.Table("work_bases").
		Select("id, code, name").
		Where("id = ? AND deleted_at IS NULL AND is_active = 1", id).
		Take(&wb).Error
	if err != nil {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return workBase{}, false
	}
	return wb, true
}

// resolvePeriod memvalidasi pay_period_id dan membaca periode payroll.
func (h *handler) resolvePeriod(w http.ResponseWriter, rawID string) (payPeriod, bool) {
	id, ok := parseID(rawID)
	if !ok {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll wajib dipilih."}})
		return payPeriod{}, false
	}
	var p payPeriod
	err := h.deps.DB.Table("pay_periods").
		Select("id, name, period_year, period_month, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date, is_split").
		Where("id = ? AND deleted_at IS NULL", id).
		Take(&p).Error
	if err != nil {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak ditemukan."}})
		return payPeriod{}, false
	}
	return p, true
}
