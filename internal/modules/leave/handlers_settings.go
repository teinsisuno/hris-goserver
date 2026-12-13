package leave

import (
	"net/http"
	"strings"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

// ── Pengaturan modul ─────────────────────────────────────────────────────

func (h *handler) getModuleSettings(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.settings().ForForm()})
}

func (h *handler) updateModuleSettings(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	raw, _ := body["settings"].(map[string]any)
	if raw == nil {
		raw = map[string]any{}
	}
	changed := h.settings().Put(raw, h.userID(r))
	message := "Tidak ada pengaturan yang berubah."
	if len(changed) > 0 {
		message = itoa(len(changed)) + " pengaturan disimpan."
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"changed": changed,
		"data":    h.settings().ForForm(),
	})
}

// ── Jenis cuti ───────────────────────────────────────────────────────────

func (h *handler) getTypes(w http.ResponseWriter, r *http.Request) {
	category := strings.TrimSpace(httpx.Query(r, "category"))
	if category != "" && !IsConformanceCategory(category) {
		fieldError(w, "category", "Kategori harus \"leave\" atau \"permit\".")
		return
	}
	var types []LeaveType
	q := h.db().Table("leave_types").Where("deleted_at IS NULL")
	if httpx.Query(r, "include_inactive") != "1" {
		q = q.Where("is_active = 1")
	}
	if category != "" {
		q = q.Where("category = ?", category)
	}
	q.Order("sort_order, name").Scan(&types)
	if types == nil {
		types = []LeaveType{}
	}
	for i := range types {
		types[i].Policy = h.service().policyFor(types[i].ID)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": types})
}

func (h *handler) storeType(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	values, errs := h.validateType(body, 0)
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}
	values["uuid"] = uuid()
	values["created_by"] = h.userID(r)
	values["updated_by"] = h.userID(r)

	if err := insertMap(h.db(), "leave_types", values); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var created LeaveType
	h.db().Table("leave_types").Order("id DESC").Limit(1).Take(&created)
	created.Policy = h.service().policyFor(created.ID)
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Jenis cuti dibuat.", "data": created})
}

func (h *handler) updateType(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "type")
	if !ok || !recordExists(h.db(), "leave_types", id) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	values, errs := h.validateType(body, id)
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}
	values["updated_by"] = h.userID(r)
	values["updated_at"] = sqlNow()
	h.db().Table("leave_types").Where("id = ?", id).Updates(values)

	var fresh LeaveType
	h.db().Table("leave_types").Where("id = ?", id).Take(&fresh)
	fresh.Policy = h.service().policyFor(fresh.ID)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Jenis cuti diperbarui.", "data": fresh})
}

func (h *handler) destroyType(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "type")
	if !ok || !recordExists(h.db(), "leave_types", id) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var used int64
	h.db().Table("leave_requests").Where("leave_type_id = ? AND deleted_at IS NULL", id).Count(&used)
	if used > 0 {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Jenis cuti ini sudah dipakai pengajuan. Nonaktifkan saja, jangan dihapus.",
		})
		return
	}
	h.db().Table("leave_types").Where("id = ?", id).Update("deleted_at", sqlNow())
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Jenis cuti dihapus."})
}

func (h *handler) validateType(body map[string]any, ignoreID int64) (map[string]any, map[string][]string) {
	errs := map[string][]string{}
	values := map[string]any{}

	code, _ := bodyString(body, "code")
	code = strings.TrimSpace(code)
	if code == "" {
		errs["code"] = []string{"Kode jenis cuti wajib diisi."}
	} else if len(code) > 20 {
		errs["code"] = []string{"Kode jenis cuti maksimal 20 karakter."}
	} else {
		q := h.db().Table("leave_types").Where("code = ? AND deleted_at IS NULL", code)
		if ignoreID > 0 {
			q = q.Where("id <> ?", ignoreID)
		}
		var exists int64
		q.Count(&exists)
		if exists > 0 {
			errs["code"] = []string{"Kode jenis cuti sudah dipakai."}
		}
		values["code"] = code
	}

	name, _ := bodyString(body, "name")
	if strings.TrimSpace(name) == "" {
		errs["name"] = []string{"Nama jenis cuti wajib diisi."}
	} else {
		values["name"] = name
	}

	category, _ := bodyString(body, "category")
	if !IsConformanceCategory(category) {
		errs["category"] = []string{"Kategori jenis cuti harus \"leave\" atau \"permit\"."}
	} else {
		values["category"] = category
	}

	balanceType, _ := bodyString(body, "balance_type")
	if !inSet(balanceType, "decrement", "increment", "none") {
		errs["balance_type"] = []string{"Tipe saldo tidak valid."}
	} else {
		values["balance_type"] = balanceType
	}

	basis, _ := bodyString(body, "day_count_basis")
	if !inSet(basis, "working", "calendar") {
		errs["day_count_basis"] = []string{"Dasar hitung hari tidak valid."}
	} else {
		values["day_count_basis"] = basis
	}

	gender, _ := bodyString(body, "applicable_gender")
	if !inSet(gender, "all", "male", "female") {
		errs["applicable_gender"] = []string{"Kelayakan gender tidak valid."}
	} else {
		values["applicable_gender"] = gender
	}

	setBoolIfPresent(body, values, "is_paid")
	setBoolIfPresent(body, values, "affects_daily_worker")
	setBoolIfPresent(body, values, "affects_monthly_worker")
	setBoolIfPresent(body, values, "requires_attachment")
	setBoolIfPresent(body, values, "allow_half_day")
	setBoolIfPresent(body, values, "is_active")

	if v, present := body["attachment_hint"]; present {
		if v == nil {
			values["attachment_hint"] = nil
		} else if s, ok := asString(v); ok {
			values["attachment_hint"] = s
		}
	}
	if v, present := body["color_hex"]; present {
		if v == nil {
			values["color_hex"] = nil
		} else if s, ok := asString(v); ok {
			values["color_hex"] = s
		}
	}
	if v, present := body["max_days"]; present {
		if v == nil {
			values["max_days"] = nil
		} else {
			values["max_days"] = round2(floatOf(v))
		}
	}
	if v, present := body["max_consecutive_days"]; present {
		if v == nil {
			values["max_consecutive_days"] = nil
		} else {
			values["max_consecutive_days"] = round2(floatOf(v))
		}
	}
	if v, present := body["min_notice_days"]; present {
		values["min_notice_days"] = int(floatOf(v))
	}
	if v, present := body["min_service_months"]; present {
		values["min_service_months"] = int(floatOf(v))
	}
	if v, present := body["sort_order"]; present {
		values["sort_order"] = int(floatOf(v))
	}

	return values, errs
}

// ── Kebijakan ────────────────────────────────────────────────────────────

func (h *handler) getPolicies(w http.ResponseWriter, r *http.Request) {
	var policies []LeavePolicy
	h.db().Table("leave_policies").Where("deleted_at IS NULL").Order("sort_order").Scan(&policies)
	if policies == nil {
		policies = []LeavePolicy{}
	}
	for i := range policies {
		policies[i].LeaveType = h.service().typeByIDLite(policies[i].LeaveTypeID)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": policies})
}

func (h *handler) storePolicy(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	values, errs := h.validatePolicy(body)
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}
	values["uuid"] = uuid()
	values["scope_type"] = "instance"
	values["version"] = 1
	values["created_by"] = h.userID(r)
	values["updated_by"] = h.userID(r)
	if err := insertMap(h.db(), "leave_policies", values); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var created LeavePolicy
	h.db().Table("leave_policies").Order("id DESC").Limit(1).Take(&created)
	created.LeaveType = h.service().typeByIDLite(created.LeaveTypeID)
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Kebijakan dibuat.", "data": created})
}

func (h *handler) updatePolicy(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "policy")
	if !ok || !recordExists(h.db(), "leave_policies", id) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	values, errs := h.validatePolicy(body)
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}
	values["updated_by"] = h.userID(r)
	values["updated_at"] = sqlNow()
	h.db().Table("leave_policies").Where("id = ?", id).Updates(values)

	var fresh LeavePolicy
	h.db().Table("leave_policies").Where("id = ?", id).Take(&fresh)
	fresh.LeaveType = h.service().typeByIDLite(fresh.LeaveTypeID)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Kebijakan diperbarui.", "data": fresh})
}

func (h *handler) destroyPolicy(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "policy")
	if !ok || !recordExists(h.db(), "leave_policies", id) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	h.db().Table("leave_policies").Where("id = ?", id).Update("deleted_at", sqlNow())
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Kebijakan dihapus."})
}

func (h *handler) validatePolicy(body map[string]any) (map[string]any, map[string][]string) {
	errs := map[string][]string{}
	values := map[string]any{}

	typeID, ok := bodyInt64(body, "leave_type_id")
	if !ok || !recordExists(h.db(), "leave_types", *typeID) {
		errs["leave_type_id"] = []string{"Jenis cuti wajib dipilih."}
	} else {
		values["leave_type_id"] = *typeID
	}

	name, _ := bodyString(body, "name")
	if strings.TrimSpace(name) == "" {
		errs["name"] = []string{"Nama kebijakan wajib diisi."}
	} else {
		values["name"] = name
	}

	entitlement, present := body["entitlement_days"]
	if !present || entitlement == nil {
		errs["entitlement_days"] = []string{"Kuota hari wajib diisi."}
	} else {
		values["entitlement_days"] = round2(floatOf(entitlement))
	}

	method, _ := bodyString(body, "accrual_method")
	if !inSet(method, "annual_full", "prorata", "monthly") {
		errs["accrual_method"] = []string{"Cara akumulasi tidak valid."}
	} else {
		values["accrual_method"] = method
	}

	mode, _ := bodyString(body, "carry_forward_mode")
	if !inSet(mode, "none", "all", "limited") {
		errs["carry_forward_mode"] = []string{"Mode carry forward tidak valid."}
	} else {
		values["carry_forward_mode"] = mode
	}

	if v, present := body["description"]; present {
		if v == nil {
			values["description"] = nil
		} else if s, ok := asString(v); ok {
			values["description"] = s
		}
	}
	if v, present := body["accrual_days_per_month"]; present {
		if v == nil {
			values["accrual_days_per_month"] = nil
		} else {
			values["accrual_days_per_month"] = round2(floatOf(v))
		}
	}
	if v, present := body["max_carry_forward_days"]; present {
		if v == nil {
			values["max_carry_forward_days"] = nil
		} else {
			values["max_carry_forward_days"] = int(floatOf(v))
		}
	}
	if v, present := body["carry_forward_expiry_months"]; present {
		if v == nil {
			values["carry_forward_expiry_months"] = nil
		} else {
			values["carry_forward_expiry_months"] = int(floatOf(v))
		}
	}
	if v, present := body["encashment_max_days"]; present {
		if v == nil {
			values["encashment_max_days"] = nil
		} else {
			values["encashment_max_days"] = int(floatOf(v))
		}
	}
	if v, present := body["min_service_months"]; present {
		values["min_service_months"] = int(floatOf(v))
	}
	if v, present := body["sort_order"]; present {
		values["sort_order"] = int(floatOf(v))
	}
	setBoolIfPresent(body, values, "encashment_enabled")
	setBoolIfPresent(body, values, "allow_negative_balance")
	setBoolIfPresent(body, values, "is_active")

	return values, errs
}

// ── Periode ──────────────────────────────────────────────────────────────

func (h *handler) getPeriods(w http.ResponseWriter, r *http.Request) {
	var periods []LeavePeriod
	h.db().Table("leave_periods").Where("deleted_at IS NULL").Order("start_date DESC").Scan(&periods)
	if periods == nil {
		periods = []LeavePeriod{}
	}
	active := h.periods().Active()
	var activeID any
	if active != nil {
		activeID = active.ID
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": periods, "active_id": activeID})
}

func (h *handler) storePeriod(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	values, errs := validatePeriodBody(body)
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}
	if values["status"] == "closed" {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Periode baru tidak boleh langsung berstatus closed. Buat aktif lalu tutup lewat Rekap Cuti.",
		})
		return
	}
	if values["status"] == "active" {
		if active := h.periods().Active(); active != nil {
			httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
				"message": "Masih ada periode aktif. Tutup periode itu lewat Rekap Cuti sebelum membuat periode aktif baru.",
			})
			return
		}
	}
	start, _ := values["start_date"].(string)
	end, _ := values["end_date"].(string)
	if overlap, err := h.periodOverlaps(0, start, end); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa periode: "+err.Error())
		return
	} else if overlap {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Rentang periode tumpang tindih dengan periode lain.",
		})
		return
	}
	values["uuid"] = uuid()
	values["created_by"] = h.userID(r)
	values["updated_by"] = h.userID(r)
	if err := insertMap(h.db(), "leave_periods", values); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var created LeavePeriod
	h.db().Table("leave_periods").Order("id DESC").Limit(1).Take(&created)
	if created.Status == "active" {
		if err := h.periods().Activate(&created, h.userID(r)); err != nil {
			httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": err.Error()})
			return
		}
		h.db().Table("leave_periods").Where("id = ?", created.ID).Take(&created)
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Periode dibuat.", "data": created})
}

func (h *handler) updatePeriod(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "period")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	period := h.periods().Find(id)
	if period == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if period.isClosed() {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Periode yang sudah ditutup bersifat tetap dan tidak bisa diubah.",
		})
		return
	}
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	values, errs := validatePeriodBody(body)
	if len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}
	start, _ := values["start_date"].(string)
	end, _ := values["end_date"].(string)
	if overlap, err := h.periodOverlaps(id, start, end); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa periode: "+err.Error())
		return
	} else if overlap {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Rentang periode tumpang tindih dengan periode lain.",
		})
		return
	}
	if values["status"] == "closed" {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Periode hanya bisa ditutup lewat tombol Tutup Periode di Rekap Cuti agar carry forward dan expiry berjalan.",
		})
		return
	}
	if period.isClosed() && values["status"] == "active" {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Periode yang sudah ditutup tidak bisa diaktifkan kembali. Buat periode baru.",
		})
		return
	}
	if values["status"] == "active" && period.Status != "active" {
		if active := h.periods().Active(); active != nil {
			httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
				"message": "Masih ada periode aktif lain. Tutup periode itu lewat Rekap Cuti sebelum mengaktifkan periode ini.",
			})
			return
		}
	}
	values["updated_by"] = h.userID(r)
	values["updated_at"] = sqlNow()
	h.db().Table("leave_periods").Where("id = ?", id).Updates(values)

	if period2 := h.periods().Find(id); period2 != nil && period2.Status == "active" {
		if err := h.periods().Activate(period2, h.userID(r)); err != nil {
			httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": err.Error()})
			return
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Periode diperbarui.", "data": h.periods().Find(id)})
}

func (h *handler) destroyPeriod(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "period")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	period := h.periods().Find(id)
	if period == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var requests, ledger int64
	h.db().Table("leave_requests").Where("leave_period_id = ? AND deleted_at IS NULL", id).Count(&requests)
	h.db().Table("employee_leaves").Where("leave_period_id = ? AND deleted_at IS NULL", id).Count(&ledger)
	if requests > 0 || ledger > 0 {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Periode ini sudah punya pengajuan atau saldo cuti, jadi tidak bisa dihapus. Tutup saja periodenya.",
		})
		return
	}
	h.db().Table("leave_periods").Where("id = ?", id).Update("deleted_at", sqlNow())
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Periode dihapus."})
}

func (h *handler) periodOverlaps(id int64, start, end string) (bool, error) {
	var count int64
	q := h.db().Table("leave_periods").
		Where("deleted_at IS NULL AND start_date <= ? AND end_date >= ?", end, start)
	if id > 0 {
		q = q.Where("id <> ?", id)
	}
	err := q.Count(&count).Error
	return count > 0, err
}

func validatePeriodBody(body map[string]any) (map[string]any, map[string][]string) {
	errs := map[string][]string{}
	values := map[string]any{}

	name, _ := bodyString(body, "name")
	if strings.TrimSpace(name) == "" {
		errs["name"] = []string{"Nama periode wajib diisi."}
	} else {
		values["name"] = name
	}

	start, _ := bodyString(body, "start_date")
	startTime, okStart := parseDate(start)
	if !okStart {
		errs["start_date"] = []string{"Tanggal mulai wajib diisi dengan tanggal yang valid."}
	} else {
		values["start_date"] = startTime.Format("2006-01-02")
	}

	end, _ := bodyString(body, "end_date")
	endTime, okEnd := parseDate(end)
	if !okEnd {
		errs["end_date"] = []string{"Tanggal selesai wajib diisi dengan tanggal yang valid."}
	} else if okStart && !endTime.After(startTime) {
		errs["end_date"] = []string{"Tanggal selesai harus setelah tanggal mulai."}
	} else {
		values["end_date"] = endTime.Format("2006-01-02")
	}

	status, _ := bodyString(body, "status")
	if !inSet(status, "active", "recap", "closed") {
		errs["status"] = []string{"Status periode tidak valid."}
	} else {
		values["status"] = status
	}
	if v, present := body["is_carry_forward"]; present {
		values["is_carry_forward"] = boolOf(v)
	}
	return values, errs
}

// ── Shared helpers ───────────────────────────────────────────────────────

func inSet(value string, allowed ...string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
	}
	return false
}

func setBoolIfPresent(body map[string]any, values map[string]any, key string) {
	if v, present := body[key]; present {
		values[key] = boolOf(v)
	}
}

// insertMap inserts a map of column→value and lets the DB apply defaults.
func insertMap(db *gorm.DB, table string, values map[string]any) error {
	values["created_at"] = sqlNow()
	values["updated_at"] = sqlNow()
	cols := make([]string, 0, len(values))
	placeholders := make([]string, 0, len(values))
	args := make([]any, 0, len(values))
	for col, val := range values {
		cols = append(cols, "`"+col+"`")
		placeholders = append(placeholders, "?")
		args = append(args, val)
	}
	sql := "INSERT INTO " + table + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(placeholders, ", ") + ")"
	return db.Exec(sql, args...).Error
}
