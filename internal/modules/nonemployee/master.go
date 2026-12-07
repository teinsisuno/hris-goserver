package nonemployee

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
)

func workBaseActive(db *gorm.DB, id int64) (bool, error) {
	if id <= 0 {
		return false, nil
	}
	var count int64
	err := db.Table("work_bases").
		Where("id = ? AND deleted_at IS NULL AND is_active = 1", id).
		Count(&count).Error
	return count > 0, err
}

const masterSelect = `ne.id, ne.uuid, ne.code, ne.name, ne.category, ne.calc_method,
	COALESCE(ne.nik,'') AS nik, COALESCE(ne.npwp,'') AS npwp, ne.has_npwp,
	COALESCE(ne.ptkp_status,'') AS ptkp_status, COALESCE(ne.gender,'') AS gender,
	ne.work_base_id, COALESCE(wb.name,'') AS work_base_name,
	COALESCE(ne.position_title,'') AS position_title,
	COALESCE(DATE_FORMAT(ne.contract_start,'%Y-%m-%d'),'') AS contract_start,
	COALESCE(DATE_FORMAT(ne.contract_end,'%Y-%m-%d'),'') AS contract_end,
	COALESCE(ne.bank_name,'') AS bank_name,
	COALESCE(ne.bank_account_number,'') AS bank_account_number,
	COALESCE(ne.bank_account_name,'') AS bank_account_name,
	COALESCE(ne.email,'') AS email, COALESCE(ne.phone,'') AS phone,
	COALESCE(ne.address,'') AS address, ne.is_active, COALESCE(ne.notes,'') AS notes,
	COALESCE(DATE_FORMAT(ne.created_at,'%Y-%m-%d %H:%i:%s'),'') AS created_at,
	COALESCE(DATE_FORMAT(ne.updated_at,'%Y-%m-%d %H:%i:%s'),'') AS updated_at,
	EXISTS(SELECT 1 FROM non_employee_incomes i
		WHERE i.non_employee_id = ne.id AND i.deleted_at IS NULL) AS has_incomes`

type masterRow struct {
	ID                int64         `gorm:"column:id"`
	UUID              string        `gorm:"column:uuid"`
	Code              string        `gorm:"column:code"`
	Name              string        `gorm:"column:name"`
	Category          string        `gorm:"column:category"`
	CalcMethod        string        `gorm:"column:calc_method"`
	Nik               string        `gorm:"column:nik"`
	Npwp              string        `gorm:"column:npwp"`
	HasNpwp           int           `gorm:"column:has_npwp"`
	PtkpStatus        string        `gorm:"column:ptkp_status"`
	Gender            string        `gorm:"column:gender"`
	WorkBaseID        sql.NullInt64 `gorm:"column:work_base_id"`
	WorkBaseName      string        `gorm:"column:work_base_name"`
	PositionTitle     string        `gorm:"column:position_title"`
	ContractStart     string        `gorm:"column:contract_start"`
	ContractEnd       string        `gorm:"column:contract_end"`
	BankName          string        `gorm:"column:bank_name"`
	BankAccountNumber string        `gorm:"column:bank_account_number"`
	BankAccountName   string        `gorm:"column:bank_account_name"`
	Email             string        `gorm:"column:email"`
	Phone             string        `gorm:"column:phone"`
	Address           string        `gorm:"column:address"`
	IsActive          int           `gorm:"column:is_active"`
	Notes             string        `gorm:"column:notes"`
	CreatedAt         string        `gorm:"column:created_at"`
	UpdatedAt         string        `gorm:"column:updated_at"`
	HasIncomes        int           `gorm:"column:has_incomes"`
}

func (r masterRow) mapValue() httpx.H {
	var workBaseID any
	if r.WorkBaseID.Valid {
		workBaseID = r.WorkBaseID.Int64
	}
	return httpx.H{
		"id":                  r.ID,
		"uuid":                r.UUID,
		"code":                r.Code,
		"name":                r.Name,
		"category":            r.Category,
		"category_label":      categoryLabel(r.Category),
		"calc_method":         r.CalcMethod,
		"calc_method_label":   calcMethodLabel(r.CalcMethod),
		"nik":                 nullIfEmpty(r.Nik),
		"npwp":                nullIfEmpty(r.Npwp),
		"has_npwp":            r.HasNpwp != 0,
		"ptkp_status":         nullIfEmpty(r.PtkpStatus),
		"gender":              nullIfEmpty(r.Gender),
		"work_base_id":        workBaseID,
		"work_base_name":      nullIfEmpty(r.WorkBaseName),
		"position_title":      nullIfEmpty(r.PositionTitle),
		"contract_start":      nullIfEmpty(r.ContractStart),
		"contract_end":        nullIfEmpty(r.ContractEnd),
		"bank_name":           nullIfEmpty(r.BankName),
		"bank_account_number": nullIfEmpty(r.BankAccountNumber),
		"bank_account_name":   nullIfEmpty(r.BankAccountName),
		"email":               nullIfEmpty(r.Email),
		"phone":               nullIfEmpty(r.Phone),
		"address":             nullIfEmpty(r.Address),
		"is_active":           r.IsActive != 0,
		"notes":               nullIfEmpty(r.Notes),
		"has_incomes":         r.HasIncomes != 0,
		"created_at":          nullIfEmpty(r.CreatedAt),
		"updated_at":          nullIfEmpty(r.UpdatedAt),
	}
}

// ─── List / detail ────────────────────────────────────────────────────────

func (h *handler) index(w http.ResponseWriter, r *http.Request) {
	q := h.deps.DB.Table("non_employees ne").
		Select(masterSelect).
		Joins("LEFT JOIN work_bases wb ON wb.id = ne.work_base_id AND wb.deleted_at IS NULL").
		Where("ne.deleted_at IS NULL")

	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		like := "%" + search + "%"
		q = q.Where("(ne.name LIKE ? OR ne.code LIKE ? OR ne.nik LIKE ? OR ne.npwp LIKE ?)",
			like, like, like, like)
	}
	if category := strings.TrimSpace(r.URL.Query().Get("category")); category != "" {
		q = q.Where("ne.category = ?", category)
	}
	switch r.URL.Query().Get("is_active") {
	case "1":
		q = q.Where("ne.is_active = 1")
	case "0":
		q = q.Where("ne.is_active = 0")
	}
	if _, present := r.URL.Query()["work_base_id"]; present {
		wbID := queryInt64(r, "work_base_id")
		if wbID > 0 {
			q = q.Where("ne.work_base_id = ?", wbID)
		} else {
			q = q.Where("ne.work_base_id IS NULL")
		}
	}

	var rows []masterRow
	q.Order("ne.name").Scan(&rows)
	data := make([]httpx.H, 0, len(rows))
	aktif, nonaktif := 0, 0
	for _, row := range rows {
		if row.IsActive != 0 {
			aktif++
		} else {
			nonaktif++
		}
		data = append(data, row.mapValue())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": data,
		"stats": httpx.H{
			"total":    len(data),
			"aktif":    aktif,
			"nonaktif": nonaktif,
		},
		"filters": httpx.H{
			"search":       strings.TrimSpace(r.URL.Query().Get("search")),
			"category":     strings.TrimSpace(r.URL.Query().Get("category")),
			"is_active":    strings.TrimSpace(r.URL.Query().Get("is_active")),
			"work_base_id": queryInt64(r, "work_base_id"),
		},
	})
}

func (h *handler) loadMaster(id int64) (*masterRow, bool) {
	var row masterRow
	err := h.deps.DB.Table("non_employees ne").
		Select(masterSelect).
		Joins("LEFT JOIN work_bases wb ON wb.id = ne.work_base_id AND wb.deleted_at IS NULL").
		Where("ne.id = ? AND ne.deleted_at IS NULL", id).
		Take(&row).Error
	if err != nil {
		return nil, false
	}
	return &row, true
}

func (h *handler) show(w http.ResponseWriter, r *http.Request) {
	row, ok := h.loadMaster(pathID(r))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Non karyawan tidak ditemukan.")
		return
	}
	var incomes []struct {
		ID          int64   `gorm:"column:id"`
		PeriodYear  int     `gorm:"column:period_year"`
		PeriodMonth int     `gorm:"column:period_month"`
		PeriodName  string  `gorm:"column:period_name"`
		CalcMethod  string  `gorm:"column:calc_method"`
		GrossIncome float64 `gorm:"column:gross_income"`
		PphAmount   float64 `gorm:"column:pph_amount"`
		PphDeducted float64 `gorm:"column:pph_deducted"`
	}
	h.deps.DB.Table("non_employee_incomes i").
		Select(`i.id, i.period_year, i.period_month, COALESCE(p.name,'') AS period_name,
			i.calc_method, i.gross_income, i.pph_amount, i.pph_deducted`).
		Joins("LEFT JOIN pay_periods p ON p.id = i.pay_period_id").
		Where("i.non_employee_id = ? AND i.deleted_at IS NULL", row.ID).
		Order("i.period_year DESC, i.period_month DESC").
		Limit(24).Scan(&incomes)

	history := make([]httpx.H, 0, len(incomes))
	for _, i := range incomes {
		history = append(history, httpx.H{
			"id": i.ID, "period_year": i.PeriodYear, "period_month": i.PeriodMonth,
			"period_name": nullIfEmpty(i.PeriodName), "calc_method": i.CalcMethod,
			"calc_method_label": calcMethodLabel(i.CalcMethod),
			"gross_income":      round2(i.GrossIncome), "pph_amount": round2(i.PphAmount),
			"pph_deducted": round2(i.PphDeducted),
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": row.mapValue(), "incomes": history})
}

// ─── Create / update / delete ─────────────────────────────────────────────

func (h *handler) store(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := h.validateMaster(body, nil)
	if !v.empty() {
		v.respond(w)
		return
	}
	if wbID, ok := data["work_base_id"].(int64); !ok || wbID <= 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base wajib dipilih."}})
		return
	}
	if uid := currentUserID(r); uid != nil {
		data["created_by"] = *uid
		data["updated_by"] = *uid
	}
	data["uuid"] = uuid()
	data["created_at"] = time.Now()
	data["updated_at"] = time.Now()

	var createdID int64
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		data["code"] = tempCode()
		if err := tx.Table("non_employees").Create(data).Error; err != nil {
			return err
		}
		if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&createdID).Error; err != nil {
			return err
		}
		return tx.Table("non_employees").Where("id = ?", createdID).
			Update("code", fmt.Sprintf("NE-%04d", createdID)).Error
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan non karyawan.")
		return
	}
	created, ok := h.loadMaster(createdID)
	if !ok {
		httpx.Err(w, http.StatusInternalServerError, "Non karyawan tersimpan, tetapi gagal dimuat ulang.")
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message":  "Non karyawan berhasil ditambahkan.",
		"data":     created.mapValue(),
		"warnings": h.employeeMatchWarnings(created.Nik, created.Npwp),
	})
}

func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	current, ok := h.loadMaster(id)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Non karyawan tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, data := h.validateMaster(body, current)
	if !v.empty() {
		v.respond(w)
		return
	}

	// Work base wajib dan konsisten. Perubahan buku hanya boleh bila belum ada
	// riwayat penghasilan; riwayat tetap di buku asal.
	resultWB := current.WorkBaseID
	if hasKey(body, "work_base_id") {
		if wbID, ok := data["work_base_id"].(int64); ok {
			resultWB = sql.NullInt64{Int64: wbID, Valid: true}
		} else {
			resultWB = sql.NullInt64{}
		}
	}
	if !resultWB.Valid || resultWB.Int64 <= 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base wajib dipilih."}})
		return
	}
	active, err := workBaseActive(h.deps.DB, resultWB.Int64)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa work base.")
		return
	}
	if !active {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}
	if current.WorkBaseID.Valid && current.WorkBaseID.Int64 != resultWB.Int64 {
		var incomes int64
		if err := h.deps.DB.Table("non_employee_incomes").
			Where("non_employee_id = ? AND deleted_at IS NULL", id).
			Count(&incomes).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa riwayat penghasilan.")
			return
		}
		if incomes > 0 {
			httpx.Err(w, http.StatusUnprocessableEntity,
				"Work base tidak dapat diubah karena non karyawan sudah punya riwayat penghasilan.")
			return
		}
	}
	if len(data) > 0 {
		data["updated_at"] = time.Now()
		if uid := currentUserID(r); uid != nil {
			data["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("non_employees").Where("id = ?", id).Updates(data).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan non karyawan.")
			return
		}
	}
	row, _ := h.loadMaster(id)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":  "Non karyawan berhasil diperbarui.",
		"data":     row.mapValue(),
		"warnings": h.employeeMatchWarnings(row.Nik, row.Npwp),
	})
}

func (h *handler) destroy(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	row, ok := h.loadMaster(id)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Non karyawan tidak ditemukan.")
		return
	}
	var n int64
	h.deps.DB.Table("non_employee_incomes").
		Where("non_employee_id = ? AND deleted_at IS NULL", id).Count(&n)
	if n > 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Non karyawan "+row.Code+" sudah punya riwayat penghasilan; nonaktifkan saja.")
		return
	}
	if err := h.deps.DB.Exec(
		"UPDATE non_employees SET deleted_at = NOW(), updated_at = NOW() WHERE id = ?", id).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus non karyawan.")
		return
	}
	httpx.OK(w, "Non karyawan berhasil dihapus.")
}

// ─── Options & periods ────────────────────────────────────────────────────

func (h *handler) options(w http.ResponseWriter, r *http.Request) {
	onlyActive := r.URL.Query().Get("active") == "1" ||
		r.URL.Query().Get("active") == "true"
	var rows []masterRow
	q := h.deps.DB.Table("non_employees ne").
		Select(`ne.id, ne.code, ne.name, ne.category, ne.calc_method,
			COALESCE(ne.ptkp_status,'') AS ptkp_status, ne.has_npwp, ne.is_active`).
		Where("ne.deleted_at IS NULL")
	if onlyActive {
		q = q.Where("ne.is_active = 1")
	}
	if _, present := r.URL.Query()["work_base_id"]; present {
		wbID := queryInt64(r, "work_base_id")
		if wbID > 0 {
			q = q.Where("ne.work_base_id = ?", wbID)
		} else {
			q = q.Where("ne.work_base_id IS NULL")
		}
	}
	q.Order("ne.name").Scan(&rows)
	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		data = append(data, httpx.H{
			"id": row.ID, "code": row.Code, "name": row.Name,
			"category": row.Category, "category_label": categoryLabel(row.Category),
			"calc_method": row.CalcMethod, "ptkp_status": nullIfEmpty(row.PtkpStatus),
			"has_npwp": row.HasNpwp != 0, "is_active": row.IsActive != 0,
		})
	}
	httpx.Data(w, data)
}

func (h *handler) periods(w http.ResponseWriter, _ *http.Request) {
	var rows []struct {
		ID        int64  `gorm:"column:id"`
		Name      string `gorm:"column:name"`
		Year      int    `gorm:"column:period_year"`
		Month     int    `gorm:"column:period_month"`
		StartDate string `gorm:"column:start_date"`
		EndDate   string `gorm:"column:end_date"`
		IsSplit   int    `gorm:"column:is_split"`
	}
	h.deps.DB.Table("pay_periods").
		Select(`id, name, period_year, period_month,
			COALESCE(DATE_FORMAT(start_date,'%Y-%m-%d'),'') AS start_date,
			COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date, is_split`).
		Where("deleted_at IS NULL").Order("start_date DESC").Scan(&rows)
	data := make([]httpx.H, 0, len(rows))
	for _, r := range rows {
		data = append(data, httpx.H{
			"id": r.ID, "name": r.Name, "period_year": r.Year, "period_month": r.Month,
			"start_date": nullIfEmpty(r.StartDate), "end_date": nullIfEmpty(r.EndDate),
			"is_split": r.IsSplit != 0,
		})
	}
	httpx.Data(w, data)
}

// ─── Validation ───────────────────────────────────────────────────────────

func (h *handler) validateMaster(body map[string]any, current *masterRow) (fieldErrors, map[string]any) {
	v := newFieldErrors()
	data := map[string]any{}

	// name
	if hasKey(body, "name") || current == nil {
		name, _ := asString(body["name"])
		name = strings.TrimSpace(name)
		switch {
		case name == "":
			v.add("name", "Nama wajib diisi.")
		case len(name) > 200:
			v.add("name", "Nama maksimal 200 karakter.")
		default:
			data["name"] = name
		}
	}

	// category + calc_method
	category := ""
	if current != nil {
		category = current.Category
	}
	if hasKey(body, "category") || current == nil {
		raw, _ := asString(body["category"])
		raw = strings.TrimSpace(raw)
		if _, ok := categoryLabels[raw]; !ok {
			v.add("category", "Kategori harus freelance, intern, atau komisaris.")
		} else {
			category = raw
			data["category"] = raw
		}
	}
	if category != "" {
		if hasKey(body, "calc_method") {
			method, _ := asString(body["calc_method"])
			method = strings.TrimSpace(method)
			if method == "" {
				method = defaultCalcMethod(category)
			}
			if !methodAllowed(category, method) {
				v.add("calc_method", "Metode "+method+" tidak berlaku untuk kategori "+category+".")
			} else {
				data["calc_method"] = method
			}
		} else if current == nil {
			data["calc_method"] = defaultCalcMethod(category)
		} else if !methodAllowed(category, current.CalcMethod) {
			// Kategori berubah tanpa calc_method: turunkan ke default kategori baru.
			data["calc_method"] = defaultCalcMethod(category)
		}
	}

	// NIK
	if hasKey(body, "nik") {
		nik, _ := asString(body["nik"])
		nik = strings.TrimSpace(nik)
		if nik == "" {
			data["nik"] = nil
		} else if len(nik) != 16 {
			v.add("nik", "NIK harus 16 digit.")
		} else {
			data["nik"] = nik
		}
	}

	// NPWP + has_npwp
	npwpValue := ""
	npwpSet := false
	if current != nil {
		npwpValue = current.Npwp
	}
	if hasKey(body, "npwp") {
		npwp, _ := asString(body["npwp"])
		npwp = strings.TrimSpace(npwp)
		npwpValue = npwp
		npwpSet = true
		data["npwp"] = nullIfEmpty(npwp)
	}
	hasNpwp := false
	if current != nil {
		hasNpwp = current.HasNpwp != 0
	}
	if hasKey(body, "has_npwp") {
		b, ok := asBool(body["has_npwp"])
		if !ok {
			v.add("has_npwp", "Nilai NPWP tidak valid.")
		} else {
			hasNpwp = b
		}
	} else if npwpSet && npwpValue != "" {
		hasNpwp = true
	}
	if hasKey(body, "has_npwp") || npwpSet || current == nil {
		if hasNpwp && npwpValue == "" {
			v.add("npwp", "NPWP wajib diisi bila ditandai punya NPWP.")
		}
		data["has_npwp"] = hasNpwp
	}

	// PTKP
	if hasKey(body, "ptkp_status") {
		status, _ := asString(body["ptkp_status"])
		status = strings.TrimSpace(status)
		if status == "" {
			data["ptkp_status"] = nil
		} else if !validPtkp(status) {
			v.add("ptkp_status", "Status PTKP harus salah satu dari TK/0…K/3.")
		} else {
			data["ptkp_status"] = status
		}
	}

	// gender
	if hasKey(body, "gender") {
		gender, _ := asString(body["gender"])
		gender = strings.ToUpper(strings.TrimSpace(gender))
		if gender != "" && gender != "L" && gender != "P" {
			v.add("gender", "Jenis kelamin harus L atau P.")
		} else {
			data["gender"] = nullIfEmpty(gender)
		}
	}

	// work base
	if hasKey(body, "work_base_id") {
		wbID, _ := asInt(body["work_base_id"])
		if wbID <= 0 {
			data["work_base_id"] = nil
		} else if active, err := workBaseActive(h.deps.DB, int64(wbID)); err != nil {
			v.add("work_base_id", "Gagal memeriksa work base.")
		} else if !active {
			v.add("work_base_id", "Work base tidak ditemukan atau tidak aktif.")
		} else {
			data["work_base_id"] = int64(wbID)
		}
	}

	// contract dates
	start, end := "", ""
	if current != nil {
		start, end = current.ContractStart, current.ContractEnd
	}
	if hasKey(body, "contract_start") {
		s, _ := asString(body["contract_start"])
		s = strings.TrimSpace(s)
		if s == "" {
			data["contract_start"] = nil
			start = ""
		} else if _, ok := parseDate(s); !ok {
			v.add("contract_start", "Tanggal mulai harus format YYYY-MM-DD.")
		} else {
			data["contract_start"] = s
			start = s
		}
	}
	if hasKey(body, "contract_end") {
		s, _ := asString(body["contract_end"])
		s = strings.TrimSpace(s)
		if s == "" {
			data["contract_end"] = nil
			end = ""
		} else if _, ok := parseDate(s); !ok {
			v.add("contract_end", "Tanggal selesai harus format YYYY-MM-DD.")
		} else {
			data["contract_end"] = s
			end = s
		}
	}
	if start != "" && end != "" && end < start {
		v.add("contract_end", "Tanggal selesai tidak boleh sebelum tanggal mulai.")
	}

	// email
	if hasKey(body, "email") {
		email, _ := asString(body["email"])
		email = strings.TrimSpace(email)
		if email != "" && !strings.Contains(email, "@") {
			v.add("email", "Format email tidak valid.")
		} else {
			data["email"] = nullIfEmpty(email)
		}
	}

	// teks bebas
	for _, field := range []string{
		"position_title", "bank_name", "bank_account_number", "bank_account_name",
		"phone", "address", "notes",
	} {
		if hasKey(body, field) {
			value, ok := asString(body[field])
			if !ok {
				v.add(field, "Nilai tidak valid.")
				continue
			}
			data[field] = nullIfEmpty(strings.TrimSpace(value))
		}
	}

	// is_active
	if hasKey(body, "is_active") {
		b, ok := asBool(body["is_active"])
		if !ok {
			v.add("is_active", "Nilai status tidak valid.")
		} else if b {
			data["is_active"] = 1
		} else {
			data["is_active"] = 0
		}
	} else if current == nil {
		data["is_active"] = 1
	}

	return v, data
}

// employeeMatchWarnings memberi tahu (tanpa memblokir) bila NIK/NPWP sudah
// terdaftar sebagai karyawan — penghasilan teratur komisaris tetap milik
// modul karyawan.
func (h *handler) employeeMatchWarnings(nik, npwp string) []string {
	warnings := []string{}
	if strings.TrimSpace(nik) != "" {
		var n int64
		h.deps.DB.Table("employees").
			Where("nik = ? AND deleted_at IS NULL", strings.TrimSpace(nik)).Count(&n)
		if n > 0 {
			warnings = append(warnings,
				"NIK ini sudah terdaftar sebagai karyawan. Bila penghasilannya teratur (mis. komisaris merangkap pegawai), catat di modul karyawan.")
		}
	}
	if strings.TrimSpace(npwp) != "" {
		var n int64
		h.deps.DB.Table("employee_profiles p").
			Joins("JOIN employees e ON e.id = p.employee_id AND e.deleted_at IS NULL").
			Where("p.npwp = ? AND p.deleted_at IS NULL", strings.TrimSpace(npwp)).Count(&n)
		if n > 0 {
			warnings = append(warnings,
				"NPWP ini juga dipakai seorang karyawan. Pastikan tidak ada pencatatan PPh ganda.")
		}
	}
	return warnings
}
