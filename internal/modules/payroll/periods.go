package payroll

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type payPeriodInsert struct {
	ID                int64   `gorm:"column:id;primaryKey"`
	UUID              string  `gorm:"column:uuid"`
	Name              string  `gorm:"column:name"`
	PeriodYear        int     `gorm:"column:period_year"`
	PeriodMonth       int     `gorm:"column:period_month"`
	Status            string  `gorm:"column:status"`
	StartDate         string  `gorm:"column:start_date"`
	EndDate           string  `gorm:"column:end_date"`
	TanggalPenggajian *string `gorm:"column:tanggal_penggajian"`
	IsSplit           bool    `gorm:"column:is_split"`
	CreatedBy         *int64  `gorm:"column:created_by"`
	UpdatedBy         *int64  `gorm:"column:updated_by"`
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func periodCode(p *PeriodData) string {
	return fmt.Sprintf("PAY-%d-%02d", p.Year, p.Month)
}

func periodDateRange(p *PeriodData) string {
	if p.StartDate == "" || p.EndDate == "" {
		return "-"
	}
	start, ok1 := parseDate(p.StartDate)
	end, ok2 := parseDate(p.EndDate)
	if !ok1 || !ok2 {
		return "-"
	}
	return start.Format("02 Jan") + " - " + end.Format("02 Jan 2006")
}

func periodModel(p *PeriodData) map[string]any {
	return map[string]any{
		"id":                 p.ID,
		"uuid":               p.UUID,
		"name":               p.Name,
		"period_year":        p.Year,
		"period_month":       p.Month,
		"start_date":         nullIfEmpty(p.StartDate),
		"end_date":           nullIfEmpty(p.EndDate),
		"tanggal_penggajian": nullIfEmpty(p.TanggalGaji),
		"is_split":           p.IsSplit,
		"status":             p.Status,
		"created_by":         nullableInt(p.CreatedBy),
		"updated_by":         nullableInt(p.UpdatedBy),
		"created_at":         nullIfEmpty(p.CreatedAt),
		"updated_at":         nullIfEmpty(p.UpdatedAt),
	}
}

func nullableInt(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func (h *handler) periodsIndex(w http.ResponseWriter, _ *http.Request) {
	var rows []struct {
		ID          int64  `gorm:"column:id"`
		Name        string `gorm:"column:name"`
		Year        int    `gorm:"column:period_year"`
		Month       int    `gorm:"column:period_month"`
		StartDate   string `gorm:"column:start_date"`
		EndDate     string `gorm:"column:end_date"`
		TanggalGaji string `gorm:"column:tanggal_penggajian"`
		Status      string `gorm:"column:status"`
		IsSplit     int    `gorm:"column:is_split"`
	}
	h.deps.DB.Table("pay_periods").
		Select(`id, name, period_year, period_month,
			COALESCE(DATE_FORMAT(start_date,'%Y-%m-%d'),'') AS start_date,
			COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date,
			COALESCE(DATE_FORMAT(tanggal_penggajian,'%Y-%m-%d'),'') AS tanggal_penggajian,
			status, is_split`).
		Where("deleted_at IS NULL").
		Order("start_date DESC").Scan(&rows)

	type totalRow struct {
		PayPeriodID int64   `gorm:"column:pay_period_id"`
		N           int     `gorm:"column:n"`
		Amount      float64 `gorm:"column:amount"`
	}
	totals := map[int64]totalRow{}
	var trows []totalRow
	h.deps.DB.Table("pay_records").
		Select("pay_period_id, COUNT(DISTINCT employee_id) AS n, COALESCE(SUM(gaji_bersih),0) AS amount").
		Where("deleted_at IS NULL").Group("pay_period_id").Scan(&trows)
	for _, t := range trows {
		totals[t.PayPeriodID] = t
	}
	data := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		p := &PeriodData{StartDate: r.StartDate, EndDate: r.EndDate}
		total := totals[r.ID]
		data = append(data, map[string]any{
			"id":                 r.ID,
			"period_code":        fmt.Sprintf("PAY-%d-%02d", r.Year, r.Month),
			"name":               r.Name,
			"start_date":         nullIfEmpty(r.StartDate),
			"end_date":           nullIfEmpty(r.EndDate),
			"tanggal_penggajian": nullIfEmpty(r.TanggalGaji),
			"status":             r.Status,
			"is_split":           r.IsSplit != 0,
			"total_employees":    total.N,
			"total_amount":       total.Amount,
			"date_range":         periodDateRange(p),
		})
	}
	httpx.Data(w, data)
}

func (h *handler) periodShow(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	p, ok := LoadPeriod(h.deps.DB, id)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	httpx.Data(w, map[string]any{
		"id":                 p.ID,
		"uuid":               p.UUID,
		"period_code":        periodCode(p),
		"name":               p.Name,
		"period_year":        p.Year,
		"period_month":       p.Month,
		"start_date":         nullIfEmpty(p.StartDate),
		"end_date":           nullIfEmpty(p.EndDate),
		"tanggal_penggajian": nullIfEmpty(p.TanggalGaji),
		"is_split":           p.IsSplit,
		"status":             p.Status,
		"date_range":         periodDateRange(p),
		"created_by":         nullableInt(p.CreatedBy),
		"updated_by":         nullableInt(p.UpdatedBy),
		"created_at":         nullIfEmpty(p.CreatedAt),
		"updated_at":         nullIfEmpty(p.UpdatedAt),
	})
}

func (h *handler) periodStore(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)

	name, _ := asString(body["name"])
	name = trimSpace(name)
	if name == "" {
		invalid(w, "name", "Nama periode wajib diisi.")
		return
	}
	if len(name) > 255 {
		invalid(w, "name", "Nama periode maksimal 255 karakter.")
		return
	}
	startDate, _ := asString(body["start_date"])
	endDate, _ := asString(body["end_date"])
	if _, ok := parseDate(startDate); !ok {
		invalid(w, "start_date", "Tanggal mulai wajib berupa tanggal yang valid.")
		return
	}
	endParsed, ok := parseDate(endDate)
	if !ok {
		invalid(w, "end_date", "Tanggal selesai wajib berupa tanggal yang valid.")
		return
	}
	if endDate < startDate {
		invalid(w, "end_date", "Tanggal selesai harus sama atau setelah tanggal mulai.")
		return
	}

	tanggal := ""
	if v, present := body["tanggal_penggajian"]; present && v != nil {
		tanggal, _ = asString(v)
		if tanggal != "" {
			if _, ok := parseDate(tanggal); !ok {
				invalid(w, "tanggal_penggajian", "Tanggal penggajian harus berupa tanggal yang valid.")
				return
			}
		}
	}
	isSplit := false
	if v, ok := asBool(body["is_split"]); ok {
		isSplit = v
	}
	status := "active"
	if v, present := body["status"]; present {
		s, _ := asString(v)
		if s != "active" && s != "inactive" {
			invalid(w, "status", "Status hanya boleh active atau inactive.")
			return
		}
		status = s
	}

	var conflict struct {
		ID        int64        `gorm:"column:id"`
		DeletedAt sql.NullTime `gorm:"column:deleted_at"`
	}
	err := h.deps.DB.Table("pay_periods").Select("id, deleted_at").
		Where("period_year = ? AND period_month = ?", endParsed.Year(), int(endParsed.Month())).
		Limit(1).Take(&conflict).Error
	if err == nil && conflict.ID > 0 {
		if conflict.DeletedAt.Valid {
			invalid(w, "period_year", "Periode untuk tahun/bulan ini pernah dihapus. Pulihkan atau gunakan periode lain.")
		} else {
			invalid(w, "period_year", "Periode untuk tahun/bulan ini sudah ada.")
		}
		return
	}

	var userID *int64
	if u := auth.UserFrom(r.Context()); u != nil {
		userID = &u.ID
	}
	row := payPeriodInsert{
		UUID: uuid(), Name: name, PeriodYear: endParsed.Year(), PeriodMonth: int(endParsed.Month()),
		Status: status, StartDate: startDate, EndDate: endDate,
		IsSplit: isSplit, CreatedBy: userID, UpdatedBy: userID,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if tanggal != "" {
		row.TanggalPenggajian = &tanggal
	}
	if err := h.deps.DB.Table("pay_periods").Create(&row).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan periode.")
		return
	}
	p, _ := LoadPeriod(h.deps.DB, row.ID)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Pay period created successfully", "data": periodModel(p)})
}

func (h *handler) periodUpdate(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if _, ok := LoadPeriod(h.deps.DB, id); !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	body := decodeBody(r)
	updates := map[string]any{}
	startDate := ""
	endDate := ""

	if v, present := body["name"]; present {
		name, _ := asString(v)
		name = trimSpace(name)
		if name == "" {
			invalid(w, "name", "Nama periode wajib diisi.")
			return
		}
		if len(name) > 255 {
			invalid(w, "name", "Nama periode maksimal 255 karakter.")
			return
		}
		updates["name"] = name
	}
	if v, present := body["start_date"]; present {
		startDate, _ = asString(v)
		if _, ok := parseDate(startDate); !ok {
			invalid(w, "start_date", "Tanggal mulai wajib berupa tanggal yang valid.")
			return
		}
		updates["start_date"] = startDate
	}
	if v, present := body["end_date"]; present {
		endDate, _ = asString(v)
		if _, ok := parseDate(endDate); !ok {
			invalid(w, "end_date", "Tanggal selesai wajib berupa tanggal yang valid.")
			return
		}
		updates["end_date"] = endDate
	}
	if startDate != "" && endDate != "" && endDate < startDate {
		invalid(w, "end_date", "Tanggal selesai harus sama atau setelah tanggal mulai.")
		return
	}
	if v, present := body["tanggal_penggajian"]; present {
		if v == nil {
			updates["tanggal_penggajian"] = nil
		} else {
			s, _ := asString(v)
			if s == "" {
				updates["tanggal_penggajian"] = nil
			} else {
				if _, ok := parseDate(s); !ok {
					invalid(w, "tanggal_penggajian", "Tanggal penggajian harus berupa tanggal yang valid.")
					return
				}
				updates["tanggal_penggajian"] = s
			}
		}
	}
	if v, present := body["is_split"]; present {
		b, _ := asBool(v)
		updates["is_split"] = b
	}
	if v, present := body["status"]; present {
		s, _ := asString(v)
		if s != "active" && s != "inactive" {
			invalid(w, "status", "Status hanya boleh active atau inactive.")
			return
		}
		updates["status"] = s
	}
	if endDate != "" {
		if t, ok := parseDate(endDate); ok {
			updates["period_year"] = t.Year()
			updates["period_month"] = int(t.Month())
		}
	} else if startDate != "" {
		if t, ok := parseDate(startDate); ok {
			updates["period_year"] = t.Year()
			updates["period_month"] = int(t.Month())
		}
	}
	if _, hasStart := updates["start_date"]; hasStart || updates["end_date"] != nil || updates["is_split"] != nil {
		var n int64
		h.deps.DB.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL", id).Count(&n)
		if n > 0 {
			httpx.Err(w, http.StatusConflict, "Periode sudah memiliki data payroll; tanggal dan split tidak boleh diubah.")
			return
		}
	}
	if year, ok := updates["period_year"]; ok {
		if month, ok2 := updates["period_month"]; ok2 {
			var duplicate int64
			h.deps.DB.Table("pay_periods").Where("period_year = ? AND period_month = ? AND id <> ?", year, month, id).
				Count(&duplicate)
			if duplicate > 0 {
				httpx.Err(w, http.StatusConflict, "Periode untuk tahun/bulan ini sudah ada.")
				return
			}
		}
	}
	updates["updated_at"] = time.Now()
	if u := auth.UserFrom(r.Context()); u != nil {
		updates["updated_by"] = u.ID
	}
	if err := h.deps.DB.Table("pay_periods").Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan periode.")
		return
	}
	p, _ := LoadPeriod(h.deps.DB, id)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Pay period updated successfully", "data": periodModel(p)})
}

func (h *handler) periodDestroy(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if _, ok := LoadPeriod(h.deps.DB, id); !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var payrollRows int64
	h.deps.DB.Table("pay_records").
		Where("pay_period_id = ? AND deleted_at IS NULL", id).Count(&payrollRows)
	if payrollRows > 0 {
		httpx.Err(w, http.StatusForbidden, "Tidak dapat menghapus periode yang sudah memiliki data payroll.")
		return
	}
	if err := h.deps.DB.Table("pay_periods").Where("id = ?", id).
		Updates(map[string]any{"deleted_at": time.Now()}).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus periode.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Pay period deleted successfully"})
}

// ─── small path helpers ───────────────────────────────────────────────────

func pathID(r *http.Request) int64 {
	n, err := parseInt64(chi.URLParam(r, "id"))
	if err != nil {
		return 0
	}
	return n
}

func parseInt64(s string) (int64, error) {
	var n int64
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	_, err := fmt.Sscanf(s, "%d", &n)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid")
	}
	return n, nil
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}
