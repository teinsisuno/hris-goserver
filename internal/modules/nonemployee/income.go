package nonemployee

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hris/internal/httpx"
	"hris/internal/modules/payroll"
)

const incomeSelect = `i.id, i.uuid, i.non_employee_id, i.pay_period_id, i.work_base_id,
	i.period_year, i.period_month, i.category, i.calc_method, i.pph_config_id,
	COALESCE(i.npwp,'') AS npwp, i.has_npwp, COALESCE(i.ptkp_status,'') AS ptkp_status,
	i.honorarium, i.tunjangan, i.lain_lain, i.gross_income, i.hari_kerja,
	i.dpp_percent, i.dpp, COALESCE(i.ter_category,'') AS ter_category, i.tax_rate,
	i.pph_amount, i.is_dtp, i.pph_deducted, i.net_income,
	COALESCE(DATE_FORMAT(i.payment_date,'%Y-%m-%d'),'') AS payment_date,
	COALESCE(i.reference_no,'') AS reference_no, COALESCE(i.notes,'') AS notes,
	COALESCE(DATE_FORMAT(i.updated_at,'%Y-%m-%d %H:%i:%s'),'') AS updated_at`

type incomeRow struct {
	ID            int64         `gorm:"column:id"`
	UUID          string        `gorm:"column:uuid"`
	NonEmployeeID int64         `gorm:"column:non_employee_id"`
	PayPeriodID   int64         `gorm:"column:pay_period_id"`
	WorkBaseID    sql.NullInt64 `gorm:"column:work_base_id"`
	PeriodYear    int           `gorm:"column:period_year"`
	PeriodMonth   int           `gorm:"column:period_month"`
	Category      string        `gorm:"column:category"`
	CalcMethod    string        `gorm:"column:calc_method"`
	PphConfigID   sql.NullInt64 `gorm:"column:pph_config_id"`
	Npwp          string        `gorm:"column:npwp"`
	HasNpwp       int           `gorm:"column:has_npwp"`
	PtkpStatus    string        `gorm:"column:ptkp_status"`
	Honorarium    float64       `gorm:"column:honorarium"`
	Tunjangan     float64       `gorm:"column:tunjangan"`
	LainLain      float64       `gorm:"column:lain_lain"`
	GrossIncome   float64       `gorm:"column:gross_income"`
	HariKerja     int           `gorm:"column:hari_kerja"`
	DPPercent     float64       `gorm:"column:dpp_percent"`
	DPP           float64       `gorm:"column:dpp"`
	TERCategory   string        `gorm:"column:ter_category"`
	TaxRate       float64       `gorm:"column:tax_rate"`
	PPhAmount     float64       `gorm:"column:pph_amount"`
	IsDTP         int           `gorm:"column:is_dtp"`
	PPhDeducted   float64       `gorm:"column:pph_deducted"`
	NetIncome     float64       `gorm:"column:net_income"`
	PaymentDate   string        `gorm:"column:payment_date"`
	ReferenceNo   string        `gorm:"column:reference_no"`
	Notes         string        `gorm:"column:notes"`
	UpdatedAt     string        `gorm:"column:updated_at"`
}

func (r incomeRow) mapValue() httpx.H {
	var workBaseID any
	if r.WorkBaseID.Valid {
		workBaseID = r.WorkBaseID.Int64
	}
	var configID any
	if r.PphConfigID.Valid {
		configID = r.PphConfigID.Int64
	}
	var terCategory any
	if r.TERCategory != "" {
		terCategory = r.TERCategory
	}
	return httpx.H{
		"id":              r.ID,
		"non_employee_id": r.NonEmployeeID,
		"pay_period_id":   r.PayPeriodID,
		"work_base_id":    workBaseID,
		"period_year":     r.PeriodYear,
		"period_month":    r.PeriodMonth,
		"category":        r.Category,
		"calc_method":     r.CalcMethod,
		"pph_config_id":   configID,
		"npwp":            nullIfEmpty(r.Npwp),
		"has_npwp":        r.HasNpwp != 0,
		"ptkp_status":     nullIfEmpty(r.PtkpStatus),
		"honorarium":      round2(r.Honorarium),
		"tunjangan":       round2(r.Tunjangan),
		"lain_lain":       round2(r.LainLain),
		"gross_income":    round2(r.GrossIncome),
		"hari_kerja":      r.HariKerja,
		"dpp_percent":     r.DPPercent,
		"dpp":             round2(r.DPP),
		"ter_category":    terCategory,
		"tax_rate":        r.TaxRate,
		"pph_amount":      round2(r.PPhAmount),
		"is_dtp":          r.IsDTP != 0,
		"pph_deducted":    round2(r.PPhDeducted),
		"net_income":      round2(r.NetIncome),
		"payment_date":    nullIfEmpty(r.PaymentDate),
		"reference_no":    nullIfEmpty(r.ReferenceNo),
		"notes":           nullIfEmpty(r.Notes),
		"updated_at":      nullIfEmpty(r.UpdatedAt),
	}
}

type incomeInput struct {
	NonEmployeeID int64
	PeriodID      int64
	Honorarium    float64
	Tunjangan     float64
	LainLain      float64
	HariKerja     int
	IsDTP         bool
	CalcMethod    string
	PaymentDate   string
	ReferenceNo   string
	Notes         string
}

func (i incomeInput) gross() float64 {
	return round2(i.Honorarium + i.Tunjangan + i.LainLain)
}

func (h *handler) loadIncome(id int64) (*incomeRow, bool) {
	var row incomeRow
	err := h.deps.DB.Table("non_employee_incomes i").
		Select(incomeSelect).Where("i.id = ? AND i.deleted_at IS NULL", id).Take(&row).Error
	if err != nil {
		return nil, false
	}
	return &row, true
}

// ─── Validation ───────────────────────────────────────────────────────────

func (h *handler) validateIncome(body map[string]any, current *incomeRow) (fieldErrors, incomeInput) {
	v := newFieldErrors()
	in := incomeInput{}

	if current == nil {
		nonEmployeeID, _ := asInt(body["non_employee_id"])
		if nonEmployeeID <= 0 {
			v.add("non_employee_id", "Non karyawan wajib dipilih.")
		}
		in.NonEmployeeID = int64(nonEmployeeID)

		periodID, _ := asInt(body["period_id"])
		if periodID <= 0 {
			v.add("period_id", "Masa payroll wajib dipilih.")
		}
		in.PeriodID = int64(periodID)
	} else {
		in.NonEmployeeID = current.NonEmployeeID
		in.PeriodID = current.PayPeriodID
	}

	for _, item := range []struct {
		key    string
		target *float64
	}{
		{"honorarium", &in.Honorarium},
		{"tunjangan", &in.Tunjangan},
		{"lain_lain", &in.LainLain},
	} {
		if !hasKey(body, item.key) {
			if current == nil {
				*item.target = 0
			} else {
				switch item.key {
				case "honorarium":
					*item.target = current.Honorarium
				case "tunjangan":
					*item.target = current.Tunjangan
				case "lain_lain":
					*item.target = current.LainLain
				}
			}
			continue
		}
		value, ok := asFloat(body[item.key])
		if !ok || value < 0 {
			v.add(item.key, "Nilai tidak boleh negatif.")
			continue
		}
		*item.target = round2(value)
	}

	if in.gross() <= 0 {
		v.add("gross_income", "Penghasilan bruto harus lebih dari 0.")
	}

	if hasKey(body, "hari_kerja") {
		n, ok := asInt(body["hari_kerja"])
		if !ok || n < 0 {
			v.add("hari_kerja", "Hari kerja tidak valid.")
		} else {
			in.HariKerja = n
		}
	} else if current != nil {
		in.HariKerja = current.HariKerja
	}

	if hasKey(body, "is_dtp") {
		b, ok := asBool(body["is_dtp"])
		if !ok {
			v.add("is_dtp", "Nilai DTP tidak valid.")
		}
		in.IsDTP = b
	} else if current != nil {
		in.IsDTP = current.IsDTP != 0
	}

	if hasKey(body, "calc_method") {
		method, _ := asString(body["calc_method"])
		in.CalcMethod = strings.TrimSpace(method)
	} else if current != nil {
		in.CalcMethod = current.CalcMethod
	}

	if hasKey(body, "payment_date") {
		s, _ := asString(body["payment_date"])
		s = strings.TrimSpace(s)
		if s != "" {
			if _, ok := parseDate(s); !ok {
				v.add("payment_date", "Tanggal bayar harus format YYYY-MM-DD.")
			} else {
				in.PaymentDate = s
			}
		}
	} else if current != nil {
		in.PaymentDate = current.PaymentDate
	}

	if hasKey(body, "reference_no") {
		s, _ := asString(body["reference_no"])
		s = strings.TrimSpace(s)
		if len(s) > 100 {
			v.add("reference_no", "Nomor referensi maksimal 100 karakter.")
		} else {
			in.ReferenceNo = s
		}
	} else if current != nil {
		in.ReferenceNo = current.ReferenceNo
	}

	if hasKey(body, "notes") {
		s, _ := asString(body["notes"])
		in.Notes = strings.TrimSpace(s)
	} else if current != nil {
		in.Notes = current.Notes
	}

	return v, in
}

// ─── Perhitungan + payload simpan ─────────────────────────────────────────

// computeIncome menjalankan validasi silang (kategori/metode/konfigurasi) lalu
// mengembalikan payload siap simpan. Nilai pajak tidak pernah datang dari klien.
func (h *handler) computeIncome(in incomeInput, emp *masterRow, period *payroll.PeriodData) (map[string]any, fieldErrors) {
	v := newFieldErrors()

	method := in.CalcMethod
	if method == "" {
		method = emp.CalcMethod
	}
	if method == "" {
		method = defaultCalcMethod(emp.Category)
	}
	if !methodAllowed(emp.Category, method) {
		v.add("calc_method", "Metode "+method+" tidak berlaku untuk kategori "+emp.Category+".")
		return nil, v
	}
	cfg := loadTaxConfig(h.deps.DB)
	if method == methodTerBulanan && cfg == nil {
		v.add("calc_method", "Konfigurasi PPh belum ada. Terbitkan dulu di menu PPh 21 → Konfigurasi Pajak Karyawan.")
		return nil, v
	}
	if method == methodTerHarian && in.HariKerja <= 0 {
		v.add("hari_kerja", "Hari kerja wajib diisi untuk penghasilan harian.")
		return nil, v
	}

	ter := dbTerLookup(h.deps.DB, cfg)
	progressive := dbProgressiveLookup(h.deps.DB, cfg)

	hasNpwp := emp.HasNpwp != 0
	if cfg != nil && cfg.NikAsNpwp {
		hasNpwp = true
	}
	ptkp := emp.PtkpStatus
	if ptkp == "" {
		ptkp = "TK/0"
	}

	res := computeTax(cfg, taxInput{
		Gross:     in.gross(),
		Method:    method,
		Ptkp:      ptkp,
		HasNpwp:   hasNpwp,
		HariKerja: in.HariKerja,
		IsDTP:     in.IsDTP,
	}, ter, progressive)

	gross := in.gross()
	row := map[string]any{
		"non_employee_id": in.NonEmployeeID,
		"pay_period_id":   in.PeriodID,
		"work_base_id":    nullableID(emp.WorkBaseID.Int64),
		"period_year":     period.Year,
		"period_month":    period.Month,
		"category":        emp.Category,
		"calc_method":     res.Method,
		"npwp":            nullIfEmpty(emp.Npwp),
		"has_npwp":        hasNpwp,
		"ptkp_status":     ptkp,
		"honorarium":      in.Honorarium,
		"tunjangan":       in.Tunjangan,
		"lain_lain":       in.LainLain,
		"gross_income":    gross,
		"hari_kerja":      in.HariKerja,
		"dpp_percent":     res.DPPercent,
		"dpp":             res.DPP,
		"ter_category":    nullIfEmpty(res.TERCategory),
		"tax_rate":        res.TaxRate,
		"pph_amount":      res.PPh,
		"is_dtp":          res.IsDTP,
		"pph_deducted":    res.Deducted,
		"net_income":      round2(mathMax(0, gross-res.Deducted)),
		"payment_date":    nullIfEmpty(in.PaymentDate),
		"reference_no":    nullIfEmpty(in.ReferenceNo),
		"notes":           nullIfEmpty(in.Notes),
	}
	if cfg != nil {
		row["pph_config_id"] = cfg.ID
	}
	return row, v
}

// ─── Preview ──────────────────────────────────────────────────────────────

func (h *handler) pphPreview(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, in := h.validateIncome(body, nil)
	emp, ok := h.loadMaster(in.NonEmployeeID)
	if !ok {
		v.add("non_employee_id", "Non karyawan tidak ditemukan.")
	}
	var period *payroll.PeriodData
	if in.PeriodID > 0 {
		if p, found := payroll.LoadPeriod(h.deps.DB, in.PeriodID); found {
			period = p
		} else {
			v.add("period_id", "Periode payroll tidak ditemukan.")
		}
	}
	if !v.empty() {
		v.respond(w)
		return
	}
	row, computeErr := h.computeIncome(in, emp, period)
	if !computeErr.empty() {
		computeErr.respond(w)
		return
	}
	cfg := loadTaxConfig(h.deps.DB)
	var configPayload any
	if cfg != nil {
		configPayload = httpx.H{
			"id": cfg.ID, "calculation_method": cfg.CalculationMethod,
			"pph_method": cfg.PphMethod, "non_npwp_penalty": cfg.NonNpwpPenalty,
			"non_npwp_multiplier": cfg.NonNpwpMultiplier, "nik_as_npwp": cfg.NikAsNpwp,
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": httpx.H{
			"non_employee_id":   row["non_employee_id"],
			"non_employee_code": emp.Code,
			"non_employee_name": emp.Name,
			"category":          row["category"],
			"category_label":    categoryLabel(emp.Category),
			"calc_method":       row["calc_method"],
			"calc_method_label": calcMethodLabel(row["calc_method"].(string)),
			"ptkp_status":       row["ptkp_status"],
			"has_npwp":          row["has_npwp"],
			"gross_income":      row["gross_income"],
			"dpp_percent":       row["dpp_percent"],
			"dpp":               row["dpp"],
			"ter_category":      row["ter_category"],
			"tax_rate":          row["tax_rate"],
			"pph_amount":        row["pph_amount"],
			"is_dtp":            row["is_dtp"],
			"pph_deducted":      row["pph_deducted"],
			"net_income":        row["net_income"],
			"hari_kerja":        row["hari_kerja"],
		},
		"config": configPayload,
	})
}

// ─── Simpan / ubah / hapus ────────────────────────────────────────────────

func (h *handler) incomeStore(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, in := h.validateIncome(body, nil)
	if !v.empty() {
		v.respond(w)
		return
	}
	emp, ok := h.loadMaster(in.NonEmployeeID)
	if !ok {
		httpx.Validation(w, map[string][]string{"non_employee_id": {"Non karyawan tidak ditemukan."}})
		return
	}
	if emp.IsActive == 0 {
		httpx.Validation(w, map[string][]string{
			"non_employee_id": {"Non karyawan sedang nonaktif; aktifkan dulu untuk mencatat penghasilan."}})
		return
	}
	period, ok := payroll.LoadPeriod(h.deps.DB, in.PeriodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	var existing int64
	h.deps.DB.Table("non_employee_incomes").
		Where("non_employee_id = ? AND pay_period_id = ? AND deleted_at IS NULL",
			in.NonEmployeeID, in.PeriodID).Count(&existing)
	if existing > 0 {
		httpx.Validation(w, map[string][]string{
			"non_employee_id": {"Penghasilan masa ini sudah dicatat; ubah baris yang ada."}})
		return
	}

	row, computeErr := h.computeIncome(in, emp, period)
	if !computeErr.empty() {
		computeErr.respond(w)
		return
	}
	row["uuid"] = uuid()
	row["created_at"] = time.Now()
	row["updated_at"] = time.Now()
	if uid := currentUserID(r); uid != nil {
		row["created_by"] = *uid
		row["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("non_employee_incomes").Create(row).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan penghasilan.")
		return
	}
	var created incomeRow
	h.deps.DB.Table("non_employee_incomes i").
		Select(incomeSelect).Where("i.uuid = ?", row["uuid"]).Take(&created)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Penghasilan berhasil dicatat.",
		"data":    created.mapValue(),
	})
}

func (h *handler) incomeUpdate(w http.ResponseWriter, r *http.Request) {
	current, ok := h.loadIncome(pathID(r))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Baris penghasilan tidak ditemukan.")
		return
	}
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	v, in := h.validateIncome(body, current)
	if !v.empty() {
		v.respond(w)
		return
	}
	emp, ok := h.loadMaster(current.NonEmployeeID)
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Non karyawan tidak ditemukan.")
		return
	}
	period, ok := payroll.LoadPeriod(h.deps.DB, current.PayPeriodID)
	if !ok {
		httpx.Err(w, http.StatusUnprocessableEntity, "Periode payroll tidak ditemukan.")
		return
	}
	row, computeErr := h.computeIncome(in, emp, period)
	if !computeErr.empty() {
		computeErr.respond(w)
		return
	}
	row["updated_at"] = time.Now()
	if uid := currentUserID(r); uid != nil {
		row["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("non_employee_incomes").
		Where("id = ?", current.ID).Updates(row).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan penghasilan.")
		return
	}
	updated, _ := h.loadIncome(current.ID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Penghasilan diperbarui.",
		"data":    updated.mapValue(),
	})
}

func (h *handler) incomeDestroy(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if _, ok := h.loadIncome(id); !ok {
		httpx.Err(w, http.StatusNotFound, "Baris penghasilan tidak ditemukan.")
		return
	}
	if err := h.deps.DB.Exec(
		"UPDATE non_employee_incomes SET deleted_at = NOW(), updated_at = NOW() WHERE id = ?", id).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus penghasilan.")
		return
	}
	httpx.OK(w, "Penghasilan dihapus.")
}

// ─── Hitung ulang satu masa ───────────────────────────────────────────────

func (h *handler) pphRecalculate(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	periodID, _ := asInt(body["period_id"])
	workBaseID, _ := asInt(body["work_base_id"])
	if periodID <= 0 {
		httpx.Validation(w, map[string][]string{"period_id": {"Masa payroll wajib dipilih."}})
		return
	}
	period, ok := payroll.LoadPeriod(h.deps.DB, int64(periodID))
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}

	var rows []incomeRow
	q := h.deps.DB.Table("non_employee_incomes i").
		Select(incomeSelect).
		Where("i.pay_period_id = ? AND i.deleted_at IS NULL", period.ID)
	if workBaseID > 0 {
		q = q.Where("i.work_base_id = ?", workBaseID)
	}
	q.Order("i.id").Scan(&rows)

	updated := 0
	errorsList := []string{}
	for _, row := range rows {
		emp, found := h.loadMaster(row.NonEmployeeID)
		if !found {
			errorsList = append(errorsList, fmt.Sprintf("baris #%d: non karyawan tidak ditemukan", row.ID))
			continue
		}
		in := incomeInput{
			NonEmployeeID: row.NonEmployeeID,
			PeriodID:      row.PayPeriodID,
			Honorarium:    row.Honorarium,
			Tunjangan:     row.Tunjangan,
			LainLain:      row.LainLain,
			HariKerja:     row.HariKerja,
			IsDTP:         row.IsDTP != 0,
			CalcMethod:    row.CalcMethod,
			PaymentDate:   row.PaymentDate,
			ReferenceNo:   row.ReferenceNo,
			Notes:         row.Notes,
		}
		payload, computeErr := h.computeIncome(in, emp, period)
		if !computeErr.empty() {
			errorsList = append(errorsList, fmt.Sprintf("%s: %s", emp.Name, firstError(computeErr)))
			continue
		}
		payload["updated_at"] = time.Now()
		if uid := currentUserID(r); uid != nil {
			payload["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("non_employee_incomes").
			Where("id = ?", row.ID).Updates(payload).Error; err != nil {
			errorsList = append(errorsList, fmt.Sprintf("%s: %v", emp.Name, err))
			continue
		}
		updated++
	}

	message := fmt.Sprintf("PPh dihitung ulang untuk %d baris.", updated)
	if len(errorsList) > 0 {
		message += fmt.Sprintf(" %d baris dilewati.", len(errorsList))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"updated": updated, "errors": errorsList, "message": message,
	})
}

func firstError(v fieldErrors) string {
	for _, list := range v {
		if len(list) > 0 {
			return list[0]
		}
	}
	return "tidak valid"
}
