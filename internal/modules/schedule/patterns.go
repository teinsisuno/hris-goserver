package schedule

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/httpx"
)

func isValidDayType(s string) bool {
	switch s {
	case "work_day", "half_day", "day_off", "is_sun":
		return true
	default:
		return false
	}
}

func (h *handler) loadWorkPatterns(where string, args ...any) []workPattern {
	var rows []workPattern
	q := h.deps.DB.Table("sch_work_patterns").Select(workPatternCols).Where("deleted_at IS NULL")
	if where != "" {
		q = q.Where(where, args...)
	}
	q.Order("id").Find(&rows)
	if rows == nil {
		rows = []workPattern{}
	}
	h.appendPatternDetails(rows)
	h.appendPatternTypes(rows)
	return rows
}

func (h *handler) appendPatternDetails(rows []workPattern) {
	if len(rows) == 0 {
		return
	}
	ids := make([]int64, 0, len(rows))
	for i := range rows {
		rows[i].Details = []workPatternDetail{}
		ids = append(ids, rows[i].ID)
	}
	var details []workPatternDetail
	h.deps.DB.Table("sch_work_pattern_details").Select(workPatternDetailCols).
		Where("work_pattern_id IN ?", ids).Order("id").Scan(&details)
	for i := range details {
		details[i].DayName = details[i].DateLabel
	}
	byPattern := map[int64][]workPatternDetail{}
	for _, d := range details {
		byPattern[d.WorkPatternID] = append(byPattern[d.WorkPatternID], d)
	}
	for i := range rows {
		if list, ok := byPattern[rows[i].ID]; ok {
			rows[i].Details = list
		}
	}
}

func (h *handler) appendPatternTypes(rows []workPattern) {
	if len(rows) == 0 {
		return
	}
	codes := []string{}
	seen := map[string]bool{}
	for _, p := range rows {
		if p.EmployeeType != nil && *p.EmployeeType != "" && !seen[*p.EmployeeType] {
			seen[*p.EmployeeType] = true
			codes = append(codes, *p.EmployeeType)
		}
	}
	if len(codes) == 0 {
		return
	}
	var types []workPatternType
	h.deps.DB.Table("sch_work_pattern_types").
		Select(`id, uuid, code, name, label, keterangan, created_by, updated_by,
			DATE_FORMAT(synced_at,'%Y-%m-%d %H:%i:%s') AS synced_at,
			DATE_FORMAT(created_at,`+isoFmt+`) AS created_at,
			DATE_FORMAT(updated_at,`+isoFmt+`) AS updated_at,
			DATE_FORMAT(deleted_at,`+isoFmt+`) AS deleted_at`).
		Where("code IN ? AND deleted_at IS NULL", codes).Scan(&types)
	byCode := map[string]*workPatternType{}
	for i := range types {
		byCode[types[i].Code] = &types[i]
	}
	for i := range rows {
		if rows[i].EmployeeType != nil {
			rows[i].WorkPatternType = byCode[*rows[i].EmployeeType]
		}
	}
}

func (h *handler) getWorkPatterns(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.loadWorkPatterns("")})
}

// validatePattern returns the values to write plus validation errors. When
// creating, missing booleans fall back to DB defaults; when updating, only
// supplied keys are written.
func validatePattern(h *handler, m map[string]any, ignoreID int64) (map[string]any, vErrors) {
	verr := vErrors{}
	vals := map[string]any{}

	code, ok := asString(m["code"])
	if !present(m, "code") {
		verr.add("code", "The code field is required.")
	} else if !ok || strings.TrimSpace(code) == "" {
		verr.add("code", "The code field must be a string.")
	} else {
		code = strings.TrimSpace(code)
		vals["code"] = code
		var n int64
		q := h.deps.DB.Table("sch_work_patterns").Where("code = ? AND deleted_at IS NULL", code)
		if ignoreID > 0 {
			q = q.Where("id <> ?", ignoreID)
		}
		q.Count(&n)
		if n > 0 {
			verr.add("code", "The code has already been taken.")
		}
	}

	name, ok := asString(m["name"])
	if !present(m, "name") {
		verr.add("name", "The name field is required.")
	} else if !ok || strings.TrimSpace(name) == "" {
		verr.add("name", "The name field must be a string.")
	} else {
		vals["name"] = name
	}

	empType, ok := asString(m["employee_type"])
	if !present(m, "employee_type") {
		verr.add("employee_type", "The employee type field is required.")
	} else if !ok || strings.TrimSpace(empType) == "" {
		verr.add("employee_type", "The employee type field must be a string.")
	} else {
		empType = strings.TrimSpace(empType)
		var typeCount, typeMatch int64
		h.deps.DB.Table("sch_work_pattern_types").Where("deleted_at IS NULL").Count(&typeCount)
		if typeCount > 0 {
			h.deps.DB.Table("sch_work_pattern_types").
				Where("code = ? AND deleted_at IS NULL", empType).Count(&typeMatch)
			if typeMatch == 0 {
				verr.add("employee_type", "The selected employee type is invalid.")
			}
		}
		vals["employee_type"] = empType
	}

	if !present(m, "work_day") {
		verr.add("work_day", "The work day field is required.")
	} else if v, ok := asInt(m["work_day"]); !ok || v < 1 || v > 7 {
		verr.add("work_day", "The work day must be between 1 and 7.")
	} else {
		vals["work_day"] = v
	}

	if !present(m, "sat_type") {
		verr.add("sat_type", "The sat type field is required.")
	} else if v, ok := asString(m["sat_type"]); !ok || (v != "off" && v != "half" && v != "full") {
		verr.add("sat_type", "The selected sat type is invalid.")
	} else {
		vals["sat_type"] = v
	}

	if !present(m, "cut_off_date") {
		verr.add("cut_off_date", "The cut off date field is required.")
	} else if v, ok := asInt(m["cut_off_date"]); !ok || v < 1 || v > 31 {
		verr.add("cut_off_date", "The cut off date must be between 1 and 31.")
	} else {
		vals["cut_off_date"] = v
	}

	if present(m, "description") {
		if s, ok := asString(m["description"]); ok {
			vals["description"] = s
		} else {
			vals["description"] = nil
		}
	}

	for _, key := range []string{"is_active", "sun_overtime", "is_half_day_all"} {
		if present(m, key) {
			if b, ok := asBool(m[key]); ok {
				vals[key] = b
			}
		}
	}

	type intRange struct {
		key      string
		min, max int64
	}
	for _, spec := range []intRange{
		{"work_day_hours", 1, 24},
		{"half_day_hours", 0, 24},
		{"wd_rest_hours", 0, 12},
		{"hd_rest_hours", 0, 12},
	} {
		if !present(m, spec.key) {
			continue
		}
		v, ok := asInt(m[spec.key])
		if !ok || v < spec.min || v > spec.max {
			verr.add(spec.key, "The "+strings.ReplaceAll(spec.key, "_", " ")+" must be between "+
				strconv.FormatInt(spec.min, 10)+" and "+strconv.FormatInt(spec.max, 10)+".")
			continue
		}
		vals[spec.key] = v
	}

	return vals, verr
}

func (h *handler) patternResponse(w http.ResponseWriter, message string, id int64) {
	rows := h.loadWorkPatterns("id = ?", id)
	if len(rows) == 0 {
		notFound(w)
		return
	}
	success(w, message, rows[0])
}

func (h *handler) storeWorkPattern(w http.ResponseWriter, r *http.Request) {
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"code": {"Payload tidak valid."}})
		return
	}
	vals, verr := validatePattern(h, m, 0)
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

	if err := h.deps.DB.Table("sch_work_patterns").Create(vals).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan pola kerja.")
		return
	}
	id, _ := h.firstID("SELECT id FROM sch_work_patterns WHERE uuid = ?", uid)
	h.patternResponse(w, "Pola kerja berhasil ditambahkan", id)
}

func (h *handler) updateWorkPattern(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_work_patterns", id) {
		notFound(w)
		return
	}
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"code": {"Payload tidak valid."}})
		return
	}
	vals, verr := validatePattern(h, m, id)
	if verr.respond(w) {
		return
	}
	if actorID(r) > 0 {
		vals["updated_by"] = actorID(r)
	}
	vals["updated_at"] = gorm.Expr("NOW()")
	if err := h.deps.DB.Table("sch_work_patterns").Where("id = ?", id).Updates(vals).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui pola kerja.")
		return
	}
	h.patternResponse(w, "Pola kerja berhasil diperbarui", id)
}

func (h *handler) destroyWorkPattern(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_work_patterns", id) {
		notFound(w)
		return
	}
	var shiftCount, rosterCount int64
	h.deps.DB.Table("sch_shifts").
		Where("work_pattern_id = ? AND deleted_at IS NULL", id).Count(&shiftCount)
	h.deps.DB.Table("sch_employee_shift_rosters").
		Where("work_pattern_id = ? AND deleted_at IS NULL", id).Count(&rosterCount)
	if shiftCount > 0 || rosterCount > 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, fmt.Sprintf(
			"Pola kerja tidak bisa dihapus karena dipakai %d shift dan %d baris roster. Nonaktifkan pola ini sebagai gantinya.",
			shiftCount, rosterCount))
		return
	}
	updates := map[string]any{"deleted_at": gorm.Expr("NOW()"), "updated_at": gorm.Expr("NOW()")}
	if actorID(r) > 0 {
		updates["updated_by"] = actorID(r)
	}
	h.deps.DB.Table("sch_work_patterns").Where("id = ?", id).Updates(updates)
	successNoData(w, "Pola kerja berhasil dihapus")
}

func (h *handler) storeWorkPatternDetails(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_work_patterns", id) {
		notFound(w)
		return
	}
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"name": {"Payload tidak valid."}})
		return
	}
	verr := vErrors{}
	name, _ := asString(m["name"])
	if !present(m, "name") {
		verr.add("name", "The name field is required.")
	} else if strings.TrimSpace(name) == "" {
		verr.add("name", "The name field is required.")
	}
	rawDetails, ok := m["details"].([]any)
	if !present(m, "details") || !ok || len(rawDetails) == 0 {
		verr.add("details", "The details field is required.")
	}
	type detailInput struct {
		dayNumber int64
		dayName   *string
		dayType   string
		shiftID   *int64
	}
	inputs := []detailInput{}
	seenDays := map[int64]bool{}
	if ok {
		for i, item := range rawDetails {
			d, ok := item.(map[string]any)
			if !ok {
				verr.add("details."+strconv.Itoa(i), "The details."+strconv.Itoa(i)+" must be an array.")
				continue
			}
			in := detailInput{}
			if v, ok := asInt(d["day_number"]); !present(d, "day_number") || !ok {
				verr.add("details."+strconv.Itoa(i)+".day_number", "The day number field is required.")
			} else if seenDays[v] {
				verr.add("details."+strconv.Itoa(i)+".day_number", "The day number has already been taken.")
			} else {
				seenDays[v] = true
				in.dayNumber = v
			}
			if present(d, "day_name") {
				in.dayName = strPtr(d["day_name"])
			}
			dt, ok := asString(d["day_type"])
			if !present(d, "day_type") || !ok {
				verr.add("details."+strconv.Itoa(i)+".day_type", "The day type field is required.")
			} else if !isValidDayType(dt) {
				verr.add("details."+strconv.Itoa(i)+".day_type", "The selected day type is invalid.")
			} else {
				in.dayType = dt
			}
			if present(d, "shift_id") {
				shiftID, ok := asInt(d["shift_id"])
				if !ok || !h.recordExists("sch_shifts", shiftID) {
					verr.add("details."+strconv.Itoa(i)+".shift_id", "The selected shift id is invalid.")
				} else {
					in.shiftID = &shiftID
				}
			}
			if (in.dayType == "work_day" || in.dayType == "half_day") && in.shiftID == nil {
				verr.add("details."+strconv.Itoa(i)+".shift_id", "The shift id field is required for a working day.")
			}
			inputs = append(inputs, in)
		}
	}
	if verr.respond(w) {
		return
	}

	cycleCount := len(inputs)
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM sch_work_pattern_details WHERE work_pattern_id = ? AND name = ?", id, name).Error; err != nil {
			return err
		}
		for _, in := range inputs {
			if err := tx.Table("sch_work_pattern_details").Create(map[string]any{
				"uuid":            uuidV4(),
				"work_pattern_id": id,
				"name":            name,
				"cycle_day":       cycleCount,
				"day_number":      in.dayNumber,
				"day_type":        in.dayType,
				"shift_id":        in.shiftID,
				"is_workday":      in.dayType == "work_day",
				"is_half_day":     in.dayType == "half_day",
				"date_label":      in.dayName,
				"created_at":      gorm.Expr("NOW()"),
				"updated_at":      gorm.Expr("NOW()"),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan siklus pola kerja.")
		return
	}

	h.patternResponse(w, "Siklus pola kerja berhasil disimpan", id)
}

func (h *handler) destroyWorkPatternDetailsGroup(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_work_patterns", id) {
		notFound(w)
		return
	}
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"name": {"Payload tidak valid."}})
		return
	}
	name, _ := asString(m["name"])
	if !present(m, "name") || strings.TrimSpace(name) == "" {
		httpx.Validation(w, map[string][]string{"name": {"The name field is required."}})
		return
	}

	var count int64
	h.deps.DB.Table("sch_work_pattern_details").
		Where("work_pattern_id = ? AND name = ?", id, name).Count(&count)
	if count == 0 {
		httpx.Err(w, http.StatusNotFound, "Grup siklus tidak ditemukan pada pola kerja ini.")
		return
	}
	if err := h.deps.DB.Exec("DELETE FROM sch_work_pattern_details WHERE work_pattern_id = ? AND name = ?", id, name).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus grup siklus.")
		return
	}

	h.patternResponse(w, "Grup siklus '"+name+"' berhasil dihapus", id)
}
