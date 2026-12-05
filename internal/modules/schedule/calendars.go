package schedule

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/httpx"
)

func (h *handler) loadCalendars(where string, args ...any) []workingCalendar {
	var rows []workingCalendar
	q := h.deps.DB.Table("sch_working_calendars").Select(calendarCols).Where("deleted_at IS NULL")
	if where != "" {
		q = q.Where(where, args...)
	}
	q.Order("year DESC").Find(&rows)
	if rows == nil {
		rows = []workingCalendar{}
	}
	for i := range rows {
		rows[i].Holidays = []holiday{}
	}
	if len(rows) > 0 {
		ids := make([]int64, 0, len(rows))
		for i := range rows {
			ids = append(ids, rows[i].ID)
		}
		var holidays []holiday
		h.deps.DB.Table("sch_holidays").Select(holidayCols).
			Where("deleted_at IS NULL AND working_calendar_id IN ?", ids).
			Order("date").Order("id").Scan(&holidays)
		byCal := map[int64][]holiday{}
		for _, hol := range holidays {
			if hol.WorkingCalendarID != nil {
				byCal[*hol.WorkingCalendarID] = append(byCal[*hol.WorkingCalendarID], hol)
			}
		}
		for i := range rows {
			if list, ok := byCal[rows[i].ID]; ok {
				rows[i].Holidays = list
			}
		}
	}
	return rows
}

func (h *handler) getCalendars(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.loadCalendars("")})
}

func validateCalendar(h *handler, m map[string]any, ignoreID int64) (map[string]any, vErrors) {
	verr := vErrors{}
	vals := map[string]any{}

	name, ok := asString(m["name"])
	if !present(m, "name") {
		verr.add("name", "The name field is required.")
	} else if !ok || strings.TrimSpace(name) == "" {
		verr.add("name", "The name field must be a string.")
	} else if len(name) > 255 {
		verr.add("name", "The name may not be greater than 255 characters.")
	} else {
		vals["name"] = name
	}

	if !present(m, "year") {
		verr.add("year", "The year field is required.")
	} else if year, ok := asInt(m["year"]); !ok || year < 2000 || year > 2100 {
		verr.add("year", "The year must be between 2000 and 2100.")
	} else {
		vals["year"] = year
		var n int64
		q := h.deps.DB.Table("sch_working_calendars").Where("year = ? AND deleted_at IS NULL", year)
		if ignoreID > 0 {
			q = q.Where("id <> ?", ignoreID)
		}
		q.Count(&n)
		if n > 0 {
			verr.add("year", "The year has already been taken.")
		}
	}

	if present(m, "description") {
		if s, ok := asString(m["description"]); ok {
			vals["description"] = s
		} else {
			vals["description"] = nil
		}
	}

	if present(m, "is_active") {
		if b, ok := asBool(m["is_active"]); ok {
			vals["is_active"] = b
		}
	}

	if present(m, "weekend_days") {
		arr, ok := m["weekend_days"].([]any)
		if !ok {
			verr.add("weekend_days", "The weekend days must be an array.")
		} else {
			out := make([]int64, 0, len(arr))
			valid := true
			for _, v := range arr {
				n, ok := asInt(v)
				if !ok || n < 0 || n > 6 {
					verr.add("weekend_days", "The weekend days must be between 0 and 6.")
					valid = false
					break
				}
				out = append(out, n)
			}
			if valid {
				if raw, err := jsonColumn(out); err == nil {
					vals["weekend_days"] = raw
				}
			}
		}
	}

	return vals, verr
}

func (h *handler) calendarResponse(w http.ResponseWriter, message string, id int64) {
	rows := h.loadCalendars("id = ?", id)
	if len(rows) == 0 {
		notFound(w)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"data":    rows[0],
		"message": message,
	})
}

func (h *handler) storeCalendar(w http.ResponseWriter, r *http.Request) {
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"name": {"Payload tidak valid."}})
		return
	}
	vals, verr := validateCalendar(h, m, 0)
	if verr.respond(w) {
		return
	}
	uid := uuidV4()
	vals["uuid"] = uid
	if id := actorID(r); id > 0 {
		vals["created_by"] = id
		vals["updated_by"] = id
	}
	vals["created_at"] = gorm.Expr("NOW()")
	vals["updated_at"] = gorm.Expr("NOW()")
	if err := h.deps.DB.Table("sch_working_calendars").Create(vals).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan kalender kerja.")
		return
	}
	id, _ := h.firstID("SELECT id FROM sch_working_calendars WHERE uuid = ?", uid)
	h.calendarResponse(w, "Kalender kerja berhasil ditambahkan.", id)
}

func (h *handler) updateCalendar(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_working_calendars", id) {
		notFound(w)
		return
	}
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"name": {"Payload tidak valid."}})
		return
	}
	vals, verr := validateCalendar(h, m, id)
	if verr.respond(w) {
		return
	}
	if actorID(r) > 0 {
		vals["updated_by"] = actorID(r)
	}
	vals["updated_at"] = gorm.Expr("NOW()")
	if err := h.deps.DB.Table("sch_working_calendars").Where("id = ?", id).Updates(vals).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui kalender kerja.")
		return
	}
	h.calendarResponse(w, "Kalender kerja berhasil diubah.", id)
}

func (h *handler) destroyCalendar(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_working_calendars", id) {
		notFound(w)
		return
	}
	var holidayCount int64
	h.deps.DB.Table("sch_holidays").Where("working_calendar_id = ? AND deleted_at IS NULL", id).Count(&holidayCount)
	updates := map[string]any{"deleted_at": gorm.Expr("NOW()"), "updated_at": gorm.Expr("NOW()")}
	if actorID(r) > 0 {
		updates["updated_by"] = actorID(r)
	}
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("sch_working_calendars").Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		return tx.Table("sch_holidays").
			Where("working_calendar_id = ? AND deleted_at IS NULL", id).
			Updates(map[string]any{"deleted_at": gorm.Expr("NOW()"), "updated_at": gorm.Expr("NOW()")}).Error
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus kalender kerja.")
		return
	}

	message := "Kalender kerja berhasil dihapus."
	if holidayCount > 0 {
		message = "Kalender kerja dihapus. " + strconv.FormatInt(holidayCount, 10) +
			" hari libur di dalamnya ikut dihapus."
	}
	successNoData(w, message)
}

// ---------- holidays ----------

func (h *handler) calendarYear(calID int64) int64 {
	var year int64
	h.deps.DB.Table("sch_working_calendars").Select("year").
		Where("id = ? AND deleted_at IS NULL", calID).Scan(&year)
	return year
}

func isValidHolidayType(typ string) bool {
	switch typ {
	case "Nasional", "Perusahaan", "Cuti Bersama":
		return true
	default:
		return false
	}
}

func (h *handler) validateHoliday(m map[string]any, calID, calYear, ignoreID int64) (map[string]any, vErrors) {
	verr := vErrors{}
	vals := map[string]any{}

	raw, ok := asString(m["date"])
	if !present(m, "date") {
		verr.add("date", "The date field is required.")
	} else if !ok {
		verr.add("date", "The date is not a valid date.")
	} else if d, ok := parseDate(raw); ok {
		date := d.Format("2006-01-02")
		vals["date"] = date
		if calYear > 0 && int64(d.Year()) != calYear {
			verr.add("date", "The date must be within the calendar year.")
		}
		var duplicate int64
		q := h.deps.DB.Table("sch_holidays").
			Where("working_calendar_id = ? AND date = ? AND deleted_at IS NULL", calID, date)
		if ignoreID > 0 {
			q = q.Where("id <> ?", ignoreID)
		}
		q.Count(&duplicate)
		if duplicate > 0 {
			verr.add("date", "The date has already been taken.")
		}
	} else {
		verr.add("date", "The date is not a valid date.")
	}

	name, ok := asString(m["name"])
	if !present(m, "name") {
		verr.add("name", "The name field is required.")
	} else if !ok || strings.TrimSpace(name) == "" {
		verr.add("name", "The name field must be a string.")
	} else if len(name) > 255 {
		verr.add("name", "The name may not be greater than 255 characters.")
	} else {
		vals["name"] = name
	}

	typ, ok := asString(m["type"])
	if !present(m, "type") {
		verr.add("type", "The type field is required.")
	} else if !ok || !isValidHolidayType(typ) {
		verr.add("type", "The selected type is invalid.")
	} else {
		vals["type"] = typ
		vals["is_national_holiday"] = typ == "Nasional"
		vals["is_company_holiday"] = typ == "Perusahaan" || typ == "Cuti Bersama"
	}

	if present(m, "description") {
		if s, ok := asString(m["description"]); ok {
			vals["description"] = s
		} else {
			vals["description"] = nil
		}
	}

	return vals, verr
}

func (h *handler) loadHoliday(id int64) (*holiday, bool) {
	var rows []holiday
	h.deps.DB.Table("sch_holidays").Select(holidayCols).Where("id = ? AND deleted_at IS NULL", id).Limit(1).Scan(&rows)
	if len(rows) == 0 {
		return nil, false
	}
	return &rows[0], true
}

func (h *handler) storeHoliday(w http.ResponseWriter, r *http.Request) {
	calID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_working_calendars", calID) {
		notFound(w)
		return
	}
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"date": {"Payload tidak valid."}})
		return
	}
	vals, verr := h.validateHoliday(m, calID, h.calendarYear(calID), 0)
	if verr.respond(w) {
		return
	}
	// The unique (calendar, date) index also covers soft-deleted rows, so a
	// re-added date restores the old row instead of inserting a duplicate.
	var existing struct {
		ID int64 `gorm:"column:id"`
	}
	if date, ok := vals["date"].(string); ok {
		h.deps.DB.Raw(`SELECT id FROM sch_holidays
			WHERE working_calendar_id = ? AND date = ? LIMIT 1`, calID, date).Scan(&existing)
	}
	if existing.ID != 0 {
		if id := actorID(r); id > 0 {
			vals["updated_by"] = id
		}
		vals["deleted_at"] = nil
		vals["updated_at"] = gorm.Expr("NOW()")
		delete(vals, "created_by")
		delete(vals, "created_at")
		h.deps.DB.Table("sch_holidays").Where("id = ?", existing.ID).Updates(vals)
		hol, _ := h.loadHoliday(existing.ID)
		httpx.JSON(w, http.StatusOK, httpx.H{
			"success": true,
			"data":    hol,
			"message": "Hari libur berhasil ditambahkan.",
		})
		return
	}
	uid := uuidV4()
	vals["uuid"] = uid
	vals["working_calendar_id"] = calID
	if id := actorID(r); id > 0 {
		vals["created_by"] = id
		vals["updated_by"] = id
	}
	vals["created_at"] = gorm.Expr("NOW()")
	vals["updated_at"] = gorm.Expr("NOW()")
	if err := h.deps.DB.Table("sch_holidays").Create(vals).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan hari libur.")
		return
	}
	id, _ := h.firstID("SELECT id FROM sch_holidays WHERE uuid = ?", uid)
	hol, _ := h.loadHoliday(id)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"data":    hol,
		"message": "Hari libur berhasil ditambahkan.",
	})
}

func (h *handler) updateHoliday(w http.ResponseWriter, r *http.Request) {
	calID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_working_calendars", calID) {
		notFound(w)
		return
	}
	holidayID, _ := strconv.ParseInt(chi.URLParam(r, "holiday_id"), 10, 64)
	var n int64
	h.deps.DB.Table("sch_holidays").
		Where("id = ? AND working_calendar_id = ? AND deleted_at IS NULL", holidayID, calID).Count(&n)
	if n == 0 {
		notFound(w)
		return
	}
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"date": {"Payload tidak valid."}})
		return
	}
	vals, verr := h.validateHoliday(m, calID, h.calendarYear(calID), holidayID)
	if verr.respond(w) {
		return
	}
	// A unique (calendar, date) key also covers soft-deleted rows. Refuse a
	// move onto a date held by another (possibly deleted) row instead of
	// letting the UPDATE fail silently against the index.
	if date, ok := vals["date"].(string); ok {
		var conflict int64
		h.deps.DB.Table("sch_holidays").
			Where("working_calendar_id = ? AND date = ? AND id <> ?", calID, date, holidayID).
			Count(&conflict)
		if conflict > 0 {
			httpx.Err(w, http.StatusUnprocessableEntity,
				"Tanggal tersebut sudah dipakai hari libur lain (termasuk yang sudah dihapus).")
			return
		}
	}
	if actorID(r) > 0 {
		vals["updated_by"] = actorID(r)
	}
	vals["updated_at"] = gorm.Expr("NOW()")
	if err := h.deps.DB.Table("sch_holidays").Where("id = ?", holidayID).Updates(vals).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui hari libur.")
		return
	}
	hol, _ := h.loadHoliday(holidayID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"data":    hol,
		"message": "Hari libur berhasil diubah.",
	})
}

func (h *handler) destroyHoliday(w http.ResponseWriter, r *http.Request) {
	calID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_working_calendars", calID) {
		notFound(w)
		return
	}
	holidayID, _ := strconv.ParseInt(chi.URLParam(r, "holiday_id"), 10, 64)
	var n int64
	h.deps.DB.Table("sch_holidays").
		Where("id = ? AND working_calendar_id = ? AND deleted_at IS NULL", holidayID, calID).Count(&n)
	if n == 0 {
		notFound(w)
		return
	}
	updates := map[string]any{"deleted_at": gorm.Expr("NOW()"), "updated_at": gorm.Expr("NOW()")}
	if actorID(r) > 0 {
		updates["updated_by"] = actorID(r)
	}
	h.deps.DB.Table("sch_holidays").Where("id = ?", holidayID).Updates(updates)
	successNoData(w, "Hari libur berhasil dihapus.")
}
