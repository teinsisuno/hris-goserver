package settings

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

// ---------- Overtime rules ----------

func (h *handler) loadOvertimeRule(id int64) (*overtimeRule, bool) {
	var row overtimeRule
	err := h.deps.DB.Table("overtime_rules").Where("id = ?", id).Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) overtimeDetails(ruleIDs []int64) map[int64][]any {
	out := map[int64][]any{}
	if len(ruleIDs) == 0 {
		return out
	}
	rows := []overtimeDetail{}
	_ = h.deps.DB.Table("overtime_rule_details").
		Where("overtime_rule_id IN ?", ruleIDs).
		Order("overtime_rule_id").Order("hour").
		Find(&rows).Error
	for i := range rows {
		out[rows[i].OvertimeRuleID] = append(out[rows[i].OvertimeRuleID], rows[i].toMap())
	}
	return out
}

func (h *handler) getOvertime(w http.ResponseWriter, _ *http.Request) {
	rules := []overtimeRule{}
	err := h.deps.DB.Table("overtime_rules").Order("id").Find(&rules).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}
	ids := make([]int64, 0, len(rules))
	for i := range rules {
		ids = append(ids, rules[i].ID)
	}
	details := h.overtimeDetails(ids)
	wpCache := map[int64]any{}

	out := make([]any, 0, len(rules))
	for i := range rules {
		item := rules[i].toMap()
		d := details[rules[i].ID]
		if d == nil {
			d = []any{}
		}
		item["details"] = d
		var wp any
		if rules[i].WorkPatternID != nil {
			id := *rules[i].WorkPatternID
			if cached, ok := wpCache[id]; ok {
				wp = cached
			} else {
				wp = h.workPatternMap(id)
				wpCache[id] = wp
			}
		}
		item["work_pattern"] = wp
		out = append(out, item)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

type overtimeDetailInput struct {
	Hour       int64
	Multiplier float64
}

func parseOvertimeDetails(v *verrs, body map[string]any) ([]overtimeDetailInput, bool) {
	arr, ok := requiredArray(v, body, "details")
	if !ok {
		return nil, false
	}
	out := make([]overtimeDetailInput, 0, len(arr))
	okAll := true
	for i, item := range arr {
		obj, isMap := item.(map[string]any)
		if !isMap {
			v.add(fmt.Sprintf("details.%d", i), fmt.Sprintf("The details.%d field must be an array.", i))
			okAll = false
			continue
		}
		var d overtimeDetailInput
		hourField := fmt.Sprintf("details.%d.hour", i)
		if raw, exists := obj["hour"]; !exists || raw == nil {
			v.add(hourField, fmt.Sprintf("The %s field is required.", hourField))
			okAll = false
		} else if hour, okInt := asInt(raw); !okInt {
			v.add(hourField, fmt.Sprintf("The %s field must be an integer.", hourField))
			okAll = false
		} else if hour < 1 {
			v.add(hourField, fmt.Sprintf("The %s field must be at least 1.", hourField))
			okAll = false
		} else {
			d.Hour = hour
		}

		multField := fmt.Sprintf("details.%d.multiplier", i)
		if raw, exists := obj["multiplier"]; !exists || raw == nil {
			v.add(multField, fmt.Sprintf("The %s field is required.", multField))
			okAll = false
		} else if mult, okNum := asFloat(raw); !okNum {
			v.add(multField, fmt.Sprintf("The %s field must be a number.", multField))
			okAll = false
		} else if mult < 0 {
			v.add(multField, fmt.Sprintf("The %s field must be at least 0.", multField))
			okAll = false
		} else {
			d.Multiplier = mult
		}
		out = append(out, d)
	}
	return out, okAll
}

func (h *handler) overtimeInput(v *verrs, body map[string]any, ignoreID *int64) (map[string]any, []overtimeDetailInput, bool) {
	fields := map[string]any{}

	code, okCode := requiredString(v, body, "code")
	if okCode {
		if ignoreID != nil {
			if h.countRows("SELECT COUNT(*) FROM overtime_rules WHERE code = ? AND id <> ?", code, *ignoreID) > 0 {
				v.add("code", "The code has already been taken.")
			}
		} else if h.countRows("SELECT COUNT(*) FROM overtime_rules WHERE code = ?", code) > 0 {
			v.add("code", "The code has already been taken.")
		}
		fields["code"] = code
	}
	name, okName := requiredString(v, body, "name")
	if okName {
		fields["name"] = name
	}

	if raw, exists := body["work_pattern_id"]; !exists || raw == nil {
		fields["work_pattern_id"] = nil
	} else if id, okID := asInt(raw); !okID {
		v.add("work_pattern_id", "The work pattern id field must be an integer.")
	} else if h.countRows("SELECT COUNT(*) FROM sch_work_patterns WHERE id = ?", id) == 0 {
		v.add("work_pattern_id", "The selected work pattern id is invalid.")
	} else {
		fields["work_pattern_id"] = id
	}

	if raw, exists := body["is_holiday"]; exists && raw != nil {
		b, okBool := asBool(raw)
		if !okBool {
			v.add("is_holiday", "The is holiday field must be true or false.")
		} else {
			fields["is_holiday"] = b
		}
	} else {
		fields["is_holiday"] = false
	}

	if raw, exists := body["description"]; exists && raw != nil {
		s, okStr := asString(raw)
		if !okStr {
			v.add("description", "The description field must be a string.")
		} else {
			fields["description"] = s
		}
	} else {
		fields["description"] = nil
	}

	details, okDetails := parseOvertimeDetails(v, body)
	return fields, details, okDetails && v.ok()
}

func (h *handler) storeOvertime(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	fields, details, ok := h.overtimeInput(v, body, nil)
	if !ok {
		v.send(w)
		return
	}

	uuid := newUUID()
	now := dbNow()
	if err := h.deps.DB.Exec(`INSERT INTO overtime_rules
		(uuid, code, name, is_active, is_holiday, work_pattern_id, description, created_at, updated_at)
		VALUES (?, ?, ?, 1, ?, ?, ?, ?, ?)`,
		uuid, fields["code"], fields["name"], fields["is_holiday"], fields["work_pattern_id"], fields["description"], now, now).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	var ruleID int64
	_ = h.deps.DB.Raw("SELECT id FROM overtime_rules WHERE uuid = ?", uuid).Scan(&ruleID).Error
	for _, d := range details {
		_ = h.deps.DB.Exec(`INSERT INTO overtime_rule_details
			(uuid, overtime_rule_id, hour, multiplier, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, newUUID(), ruleID, d.Hour, d.Multiplier, now, now).Error
	}

	rule, _ := h.loadOvertimeRule(ruleID)
	item := rule.toMap()
	item["details"] = h.overtimeDetails([]int64{ruleID})[ruleID]
	if item["details"] == nil {
		item["details"] = []any{}
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Overtime rule created", "data": item})
}

func (h *handler) updateOvertime(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	rule, found := h.loadOvertimeRule(id)
	if !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	fields, details, ok := h.overtimeInput(v, body, &id)
	if !ok {
		v.send(w)
		return
	}

	now := dbNow()
	_ = h.deps.DB.Exec(`UPDATE overtime_rules SET code = ?, name = ?, work_pattern_id = ?, is_holiday = ?, description = ?, updated_at = ? WHERE id = ?`,
		fields["code"], fields["name"], fields["work_pattern_id"], fields["is_holiday"], fields["description"], now, id).Error

	_ = h.deps.DB.Exec("DELETE FROM overtime_rule_details WHERE overtime_rule_id = ?", id).Error
	for _, d := range details {
		_ = h.deps.DB.Exec(`INSERT INTO overtime_rule_details
			(uuid, overtime_rule_id, hour, multiplier, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, newUUID(), id, d.Hour, d.Multiplier, now, now).Error
	}

	_ = rule
	updated, _ := h.loadOvertimeRule(id)
	item := updated.toMap()
	item["details"] = h.overtimeDetails([]int64{id})[id]
	if item["details"] == nil {
		item["details"] = []any{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Overtime rule updated", "data": item})
}

func (h *handler) destroyOvertime(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	if _, found := h.loadOvertimeRule(id); !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	_ = h.deps.DB.Exec("DELETE FROM overtime_rule_details WHERE overtime_rule_id = ?", id).Error
	_ = h.deps.DB.Exec("DELETE FROM overtime_rules WHERE id = ?", id).Error
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Overtime rule deleted"})
}

// ---------- Overtime calculator configs ----------

func (h *handler) loadCalculator(id int64) (*overtimeCalculator, bool) {
	var row overtimeCalculator
	err := h.deps.DB.Table("attendance_calculator_configs").Where("id = ?", id).Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) loadCalculatorByUUID(uuid string) (*overtimeCalculator, bool) {
	var row overtimeCalculator
	err := h.deps.DB.Table("attendance_calculator_configs").Where("uuid = ?", uuid).Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) calculatorItem(row *overtimeCalculator) map[string]any {
	item := row.toMap()
	var wp any
	if row.WorkPatternID != nil {
		wp = h.workPatternMap(*row.WorkPatternID)
	}
	item["work_pattern"] = wp
	return item
}

func (h *handler) getCalculator(w http.ResponseWriter, _ *http.Request) {
	rows := []overtimeCalculator{}
	err := h.deps.DB.Table("attendance_calculator_configs").Order("id").Find(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]any, 0, len(rows))
	for i := range rows {
		out = append(out, h.calculatorItem(&rows[i]))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

type calculatorInput struct {
	Values map[string]any
}

func (h *handler) parseCalculatorInput(v *verrs, body map[string]any) *calculatorInput {
	in := &calculatorInput{Values: map[string]any{}}

	if raw, exists := body["name"]; !exists || raw == nil {
		v.add("name", "The name field is required.")
	} else if s, ok := asString(raw); !ok {
		v.add("name", "The name field must be a string.")
	} else if maxString(v, "name", s, 100) {
		in.Values["name"] = s
	}

	if raw, exists := body["work_pattern_id"]; exists {
		if raw == nil {
			in.Values["work_pattern_id"] = nil
		} else if id, okID := asInt(raw); !okID {
			v.add("work_pattern_id", "The work pattern id field must be an integer.")
		} else if h.countRows("SELECT COUNT(*) FROM sch_work_patterns WHERE id = ?", id) == 0 {
			v.add("work_pattern_id", "The selected work pattern id is invalid.")
		} else {
			in.Values["work_pattern_id"] = id
		}
	}

	intFields := []struct {
		Name string
		Min  int64
	}{
		{"normal_work_minutes", 0},
		{"saturday_work_minutes", 0},
		{"holiday_max_minutes", 0},
		{"shift_saturday_flat", 0},
		{"late_tolerance", 0},
		{"lm_rest_deduction", 0},
		{"rounding_interval", 1},
		{"rounding_threshold", 0},
		{"hourly_divisor", 1},
	}
	for _, f := range intFields {
		raw, exists := body[f.Name]
		if !exists {
			continue
		}
		n, okInt := asInt(raw)
		if !okInt {
			v.add(f.Name, fmt.Sprintf("The %s field must be an integer.", display(f.Name)))
			continue
		}
		if n < f.Min {
			v.add(f.Name, fmt.Sprintf("The %s field must be at least %d.", display(f.Name), f.Min))
			continue
		}
		in.Values[f.Name] = n
	}

	if raw, exists := body["late_deducts_overtime"]; exists {
		b, okBool := asBool(raw)
		if !okBool {
			v.add("late_deducts_overtime", "The late deducts overtime field must be true or false.")
		} else {
			in.Values["late_deducts_overtime"] = b
		}
	}

	if raw, exists := body["description"]; exists {
		if raw == nil {
			in.Values["description"] = nil
		} else if s, okStr := asString(raw); !okStr {
			v.add("description", "The description field must be a string.")
		} else {
			in.Values["description"] = s
		}
	}

	return in
}

func (h *handler) storeCalculator(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	in := h.parseCalculatorInput(v, body)
	if !v.ok() {
		v.send(w)
		return
	}

	uuid := newUUID()
	now := dbNow()
	vals := map[string]any{
		"normal_work_minutes":   int64(480),
		"saturday_work_minutes": int64(360),
		"holiday_max_minutes":   int64(480),
		"shift_saturday_flat":   int64(120),
		"late_deducts_overtime": false,
		"late_tolerance":        int64(0),
		"lm_rest_deduction":     int64(60),
		"rounding_interval":     int64(30),
		"rounding_threshold":    int64(5),
		"hourly_divisor":        int64(173),
		"work_pattern_id":       nil,
		"description":           nil,
	}
	for k, val := range in.Values {
		vals[k] = val
	}

	err = h.deps.DB.Exec(`INSERT INTO attendance_calculator_configs
		(uuid, scope_type, version, name, work_pattern_id, normal_work_minutes, saturday_work_minutes,
		 holiday_max_minutes, shift_saturday_flat, late_deducts_overtime, late_tolerance, lm_rest_deduction,
		 rounding_interval, rounding_threshold, hourly_divisor, is_active, description, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`,
		uuid, vals["name"], vals["work_pattern_id"], vals["normal_work_minutes"], vals["saturday_work_minutes"],
		vals["holiday_max_minutes"], vals["shift_saturday_flat"], vals["late_deducts_overtime"], vals["late_tolerance"],
		vals["lm_rest_deduction"], vals["rounding_interval"], vals["rounding_threshold"], vals["hourly_divisor"],
		vals["description"], now, now).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	row, _ := h.loadCalculatorByUUID(uuid)
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Konfigurasi kalkulasi dibuat", "data": h.calculatorItem(row)})
}

func (h *handler) updateCalculator(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	if _, found := h.loadCalculator(id); !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	in := h.parseCalculatorInput(v, body)
	if !v.ok() {
		v.send(w)
		return
	}

	in.Values["updated_at"] = dbNow()
	columns := make([]string, 0, len(in.Values))
	args := make([]any, 0, len(in.Values)+1)
	for field, val := range in.Values {
		columns = append(columns, field+" = ?")
		args = append(args, val)
	}
	args = append(args, id)
	_ = h.deps.DB.Exec("UPDATE attendance_calculator_configs SET "+joinComma(columns)+" WHERE id = ?", args...).Error

	row, _ := h.loadCalculator(id)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Konfigurasi kalkulasi diupdate", "data": h.calculatorItem(row)})
}

func (h *handler) destroyCalculator(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	if _, found := h.loadCalculator(id); !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	_ = h.deps.DB.Exec("DELETE FROM attendance_calculator_configs WHERE id = ?", id).Error
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Konfigurasi kalkulasi dihapus"})
}

// ---------- THR configs ----------

func (h *handler) loadThr(id int64) (*thrConfig, bool) {
	var row thrConfig
	err := h.deps.DB.Table("thr_configs").Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) loadThrByUUID(uuid string) (*thrConfig, bool) {
	var row thrConfig
	err := h.deps.DB.Table("thr_configs").Where("uuid = ?", uuid).Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) getThr(w http.ResponseWriter, _ *http.Request) {
	rows := []thrConfig{}
	err := h.deps.DB.Table("thr_configs").Where("deleted_at IS NULL").Order("min_months").Find(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]any, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toMap())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

type thrInput struct {
	MinMonths  int64
	MaxMonths  *int64
	IsProrated *bool
	Percentage float64
	IsActive   *bool
}

func parseThrInput(v *verrs, body map[string]any) *thrInput {
	in := &thrInput{}
	min, okMin := requiredInt(v, body, "min_months")
	if okMin {
		if min < 0 {
			v.add("min_months", "The min months field must be at least 0.")
		} else {
			in.MinMonths = min
		}
	}

	if raw, exists := body["max_months"]; exists && raw != nil {
		max, okMax := asInt(raw)
		if !okMax {
			v.add("max_months", "The max months field must be an integer.")
		} else if okMin && max <= min {
			v.add("max_months", "The max months field must be greater than min months.")
		} else {
			in.MaxMonths = &max
		}
	}

	if raw, exists := body["is_prorated"]; exists {
		b, okBool := asBool(raw)
		if !okBool {
			v.add("is_prorated", "The is prorated field must be true or false.")
		} else {
			in.IsProrated = &b
		}
	}
	if raw, exists := body["is_active"]; exists {
		b, okBool := asBool(raw)
		if !okBool {
			v.add("is_active", "The is active field must be true or false.")
		} else {
			in.IsActive = &b
		}
	}

	pct, okPct := requiredNumeric(v, body, "percentage")
	if okPct {
		if pct < 0 {
			v.add("percentage", "The percentage field must be at least 0.")
		} else {
			in.Percentage = pct
		}
	}
	return in
}

func (h *handler) storeThr(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	in := parseThrInput(v, body)
	if !v.ok() {
		v.send(w)
		return
	}

	uuid := newUUID()
	now := dbNow()
	var maxMonths any
	if in.MaxMonths != nil {
		maxMonths = *in.MaxMonths
	}
	isProrated := boolOr(in.IsProrated, false)
	isActive := boolOr(in.IsActive, true)
	err = h.deps.DB.Exec(`INSERT INTO thr_configs
		(uuid, scope_type, version, min_months, max_months, is_prorated, percentage, is_active, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, ?, ?, ?, ?, ?)`,
		uuid, in.MinMonths, maxMonths, isProrated, in.Percentage, isActive, now, now).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	row, _ := h.loadThrByUUID(uuid)
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "THR config created", "data": row.toMap()})
}

func (h *handler) updateThr(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	if _, found := h.loadThr(id); !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	in := parseThrInput(v, body)
	if !v.ok() {
		v.send(w)
		return
	}

	var maxMonths any
	if in.MaxMonths != nil {
		maxMonths = *in.MaxMonths
	}
	sets := []string{"min_months = ?", "percentage = ?", "updated_at = ?"}
	args := []any{in.MinMonths, in.Percentage, dbNow()}
	if _, exists := body["max_months"]; exists {
		sets = append(sets, "max_months = ?")
		args = append(args, maxMonths)
	}
	if in.IsProrated != nil {
		sets = append(sets, "is_prorated = ?")
		args = append(args, *in.IsProrated)
	}
	if in.IsActive != nil {
		sets = append(sets, "is_active = ?")
		args = append(args, *in.IsActive)
	}
	args = append(args, id)
	_ = h.deps.DB.Exec("UPDATE thr_configs SET "+joinComma(sets)+" WHERE id = ?", args...).Error

	row, _ := h.loadThr(id)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "THR config updated", "data": row.toMap()})
}

func (h *handler) destroyThr(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	if _, found := h.loadThr(id); !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	now := dbNow()
	_ = h.deps.DB.Exec("UPDATE thr_configs SET deleted_at = ?, updated_at = ? WHERE id = ?", now, now, id).Error
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "THR config deleted"})
}

func joinComma(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}
