package payroll

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type generatedPeriod struct {
	Name       string
	Year       int
	Month      int
	StartDate  string
	EndDate    string
	IsSplit    bool
	PeriodCode string
}

var indonesianMonthNames = [...]string{
	"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

func indonesianMonthName(month int) string {
	if month < 1 || month > 12 {
		return ""
	}
	return indonesianMonthNames[month]
}

// addMonthsClamped menambah n bulan pada tanggal t dengan menjepit hari ke
// akhir bulan tujuan (mis. 31 Jan + 1 bulan = 28 Feb, bukan 3 Mar).
func addMonthsClamped(t time.Time, months int) time.Time {
	firstOfTarget := time.Date(t.Year(), t.Month()+time.Month(months), 1, 0, 0, 0, 0, t.Location())
	lastDay := time.Date(firstOfTarget.Year(), firstOfTarget.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
	day := t.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day, 0, 0, 0, 0, t.Location())
}

// buildGeneratedPeriods menyusun periode bulanan mulai dari startDate sampai
// endDate (siklus satu bulan per periode). Tahun/bulan periode diambil dari
// akhir siklus penuh (bukan akhir yang terpotong endDate) agar tidak bentrok
// dengan bulan periode sebelumnya. Mengembalikan field + pesan validasi bila
// input tidak valid.
func buildGeneratedPeriods(year int, startDate, endDate string, isSplit bool) ([]generatedPeriod, string, string) {
	if year < 1900 || year > 2999 {
		return nil, "period_year", "Tahun periode tidak valid."
	}
	start, ok := parseDate(startDate)
	if !ok {
		return nil, "start_date", "Tanggal start periode wajib berupa tanggal yang valid."
	}
	end, ok := parseDate(endDate)
	if !ok {
		return nil, "end_date", "Tanggal akhir periode wajib berupa tanggal yang valid."
	}
	if end.Before(start) {
		return nil, "end_date", "Tanggal akhir periode harus sama atau setelah tanggal start periode."
	}

	out := make([]generatedPeriod, 0, 12)
	for i := 0; i < 12; i++ {
		segStart := addMonthsClamped(start, i)
		if segStart.After(end) {
			break
		}
		nextStart := addMonthsClamped(start, i+1)
		fullEnd := nextStart.AddDate(0, 0, -1)
		py, pm := fullEnd.Year(), int(fullEnd.Month())
		if py != year {
			return nil, "period_year", fmt.Sprintf(
				"Tahun periode %d tidak sesuai dengan periode %s %d. Periksa kembali tahun dan rentang tanggal.",
				year, indonesianMonthName(pm), py)
		}
		segEnd := fullEnd
		if end.Before(segEnd) {
			segEnd = end
		}
		out = append(out, generatedPeriod{
			Name:       fmt.Sprintf("%s %d", indonesianMonthName(pm), py),
			Year:       py,
			Month:      pm,
			StartDate:  formatDate(segStart),
			EndDate:    formatDate(segEnd),
			IsSplit:    isSplit,
			PeriodCode: fmt.Sprintf("PAY-%d-%02d", py, pm),
		})
	}
	if len(out) == 0 {
		return nil, "start_date", "Tidak ada periode yang dapat dibuat dari rentang tanggal ini."
	}
	return out, "", ""
}

func generatedPeriodModel(p generatedPeriod) map[string]any {
	return map[string]any{
		"period_code":  p.PeriodCode,
		"name":         p.Name,
		"period_year":  p.Year,
		"period_month": p.Month,
		"start_date":   p.StartDate,
		"end_date":     p.EndDate,
		"is_split":     p.IsSplit,
	}
}

// periodGenerate membuat periode bulanan untuk satu tahun periode sesuai
// rentang tanggal yang diberikan. Periode yang sudah ada dilewati; periode
// yang pernah dihapus ditolak agar konsisten dengan aturan simpan periode.
func (h *handler) periodGenerate(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	year, ok := asInt(body["period_year"])
	if !ok {
		invalid(w, "period_year", "Tahun periode wajib diisi.")
		return
	}
	startDate, _ := asString(body["start_date"])
	endDate, _ := asString(body["end_date"])
	isSplit := false
	if v, ok := asBool(body["is_split"]); ok {
		isSplit = v
	}

	items, field, msg := buildGeneratedPeriods(year, startDate, endDate, isSplit)
	if field != "" {
		invalid(w, field, msg)
		return
	}

	type existingRow struct {
		Year      int          `gorm:"column:period_year"`
		Month     int          `gorm:"column:period_month"`
		DeletedAt sql.NullTime `gorm:"column:deleted_at"`
	}
	var existing []existingRow
	if err := h.deps.DB.Table("pay_periods").
		Select("period_year, period_month, deleted_at").
		Where("period_year = ?", year).Scan(&existing).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa periode yang sudah ada.")
		return
	}
	type yearMonth struct{ year, month int }
	activeExisting := map[yearMonth]bool{}
	deletedExisting := map[yearMonth]bool{}
	for _, row := range existing {
		key := yearMonth{row.Year, row.Month}
		if row.DeletedAt.Valid {
			deletedExisting[key] = true
		} else {
			activeExisting[key] = true
		}
	}

	toCreate := make([]generatedPeriod, 0, len(items))
	skipped := make([]generatedPeriod, 0)
	for _, item := range items {
		key := yearMonth{item.Year, item.Month}
		if deletedExisting[key] {
			invalid(w, "period_year", fmt.Sprintf(
				"Periode %s %d pernah dihapus. Pulihkan atau gunakan periode lain.",
				indonesianMonthName(item.Month), item.Year))
			return
		}
		if activeExisting[key] {
			skipped = append(skipped, item)
			continue
		}
		toCreate = append(toCreate, item)
	}

	if len(toCreate) > 0 {
		var userID *int64
		if u := auth.UserFrom(r.Context()); u != nil {
			userID = &u.ID
		}
		now := time.Now()
		rows := make([]payPeriodInsert, 0, len(toCreate))
		for _, item := range toCreate {
			rows = append(rows, payPeriodInsert{
				UUID: uuid(), Name: item.Name,
				PeriodYear: item.Year, PeriodMonth: item.Month,
				Status: "active", StartDate: item.StartDate, EndDate: item.EndDate,
				IsSplit: item.IsSplit, CreatedBy: userID, UpdatedBy: userID,
				CreatedAt: now, UpdatedAt: now,
			})
		}
		if err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
			return tx.Table("pay_periods").Create(&rows).Error
		}); err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal membuat periode.")
			return
		}
	}

	created := make([]map[string]any, 0, len(toCreate))
	for _, item := range toCreate {
		created = append(created, generatedPeriodModel(item))
	}
	skippedModels := make([]map[string]any, 0, len(skipped))
	for _, item := range skipped {
		skippedModels = append(skippedModels, generatedPeriodModel(item))
	}

	message := ""
	switch {
	case len(toCreate) > 0 && len(skipped) > 0:
		message = fmt.Sprintf("%d periode dibuat, %d periode sudah ada dilewati.", len(toCreate), len(skipped))
	case len(toCreate) > 0:
		message = fmt.Sprintf("%d periode berhasil dibuat.", len(toCreate))
	default:
		message = "Semua periode sudah ada, tidak ada periode baru yang dibuat."
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data": map[string]any{
			"created":       created,
			"skipped":       skippedModels,
			"created_count": len(toCreate),
			"skipped_count": len(skipped),
		},
	})
}
