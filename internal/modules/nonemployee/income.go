package nonemployee

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

var errDuplicateIncome = errors.New("penghasilan masa ini sudah dicatat")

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
	WorkBaseID    int64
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

		workBaseID, _ := asInt(body["work_base_id"])
		if workBaseID <= 0 {
			v.add("work_base_id", "Work base wajib dipilih.")
		}
		in.WorkBaseID = int64(workBaseID)
	} else {
		in.NonEmployeeID = current.NonEmployeeID
		in.PeriodID = current.PayPeriodID
		if !current.WorkBaseID.Valid || current.WorkBaseID.Int64 <= 0 {
			v.add("work_base_id", "Penghasilan historis belum punya work base; lengkapi lewat migrasi data.")
		} else {
			in.WorkBaseID = current.WorkBaseID.Int64
		}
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
func (h *handler) computeIncome(in incomeInput, emp *masterRow, period *payrollread.PeriodData) (map[string]any, fieldErrors, error) {
	v := newFieldErrors()

	if in.WorkBaseID <= 0 {
		v.add("work_base_id", "Work base wajib dipilih.")
		return nil, v, nil
	}
	if !emp.WorkBaseID.Valid || emp.WorkBaseID.Int64 != in.WorkBaseID {
		v.add("work_base_id", "Non karyawan tidak terdaftar pada work base ini.")
		return nil, v, nil
	}

	method := in.CalcMethod
	if method == "" {
		method = emp.CalcMethod
	}
	if method == "" {
		method = defaultCalcMethod(emp.Category)
	}
	if !methodAllowed(emp.Category, method) {
		v.add("calc_method", "Metode "+method+" tidak berlaku untuk kategori "+emp.Category+".")
		return nil, v, nil
	}
	cfg, err := loadTaxConfigForDate(h.deps.DB, period.EndDate)
	if err != nil {
		return nil, nil, err
	}
	if method == methodTerBulanan && cfg == nil {
		v.add("calc_method", "Konfigurasi PPh belum ada. Terbitkan dulu di menu PPh 21 → Konfigurasi Pajak Karyawan.")
		return nil, v, nil
	}
	if method == methodTerHarian && in.HariKerja <= 0 {
		v.add("hari_kerja", "Hari kerja wajib diisi untuk penghasilan harian.")
		return nil, v, nil
	}

	ter, err := dbTerLookup(h.deps.DB, cfg)
	if err != nil {
		return nil, nil, err
	}
	if method == methodTerBulanan && ter == nil {
		v.add("calc_method", "Tabel TER belum tersedia untuk konfigurasi PPh aktif.")
		return nil, v, nil
	}
	progressive, err := dbProgressiveLookup(h.deps.DB, cfg)
	if err != nil {
		return nil, nil, err
	}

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
		"work_base_id":    in.WorkBaseID,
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
	return row, v, nil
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
	var period *payrollread.PeriodData
	if in.PeriodID > 0 {
		if p, found := payrollread.LoadPeriod(h.deps.DB, in.PeriodID); found {
			period = p
		} else {
			v.add("period_id", "Periode payroll tidak ditemukan.")
		}
	}
	if !v.empty() {
		v.respond(w)
		return
	}
	active, err := workBaseActive(h.deps.DB, in.WorkBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa work base.")
		return
	}
	if !active {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}
	row, computeErr, err := h.computeIncome(in, emp, period)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return
	}
	if !computeErr.empty() {
		computeErr.respond(w)
		return
	}
	cfg, err := loadTaxConfig(h.deps.DB)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return
	}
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
			"work_base_id":      row["work_base_id"],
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
	period, ok := payrollread.LoadPeriod(h.deps.DB, in.PeriodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	active, err := workBaseActive(h.deps.DB, in.WorkBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa work base.")
		return
	}
	if !active {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}

	row, computeErr, err := h.computeIncome(in, emp, period)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return
	}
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
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		var lockedID int64
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Table("non_employees").Select("id").
			Where("id = ? AND deleted_at IS NULL", in.NonEmployeeID).
			Take(&lockedID).Error; err != nil {
			return err
		}
		var existing int64
		if err := tx.Table("non_employee_incomes").
			Where("non_employee_id = ? AND pay_period_id = ? AND deleted_at IS NULL",
				in.NonEmployeeID, in.PeriodID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return errDuplicateIncome
		}
		return tx.Table("non_employee_incomes").Create(row).Error
	})
	if errors.Is(err, errDuplicateIncome) {
		httpx.Validation(w, map[string][]string{
			"non_employee_id": {"Penghasilan masa ini sudah dicatat; ubah baris yang ada."}})
		return
	}
	if err != nil {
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
	period, ok := payrollread.LoadPeriod(h.deps.DB, current.PayPeriodID)
	if !ok {
		httpx.Err(w, http.StatusUnprocessableEntity, "Periode payroll tidak ditemukan.")
		return
	}
	active, err := workBaseActive(h.deps.DB, in.WorkBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa work base.")
		return
	}
	if !active {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}
	row, computeErr, err := h.computeIncome(in, emp, period)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return
	}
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
	fields := map[string][]string{}
	if periodID <= 0 {
		fields["period_id"] = []string{"Masa payroll wajib dipilih."}
	}
	if workBaseID <= 0 {
		fields["work_base_id"] = []string{"Work base wajib dipilih."}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	period, ok := payrollread.LoadPeriod(h.deps.DB, int64(periodID))
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	active, err := workBaseActive(h.deps.DB, int64(workBaseID))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa work base.")
		return
	}
	if !active {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}

	var rows []incomeRow
	err = h.deps.DB.Table("non_employee_incomes i").
		Select(incomeSelect).
		Where("i.pay_period_id = ? AND i.work_base_id = ? AND i.deleted_at IS NULL",
			period.ID, workBaseID).
		Order("i.id").Scan(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat penghasilan.")
		return
	}

	type pendingUpdate struct {
		id      int64
		payload map[string]any
	}
	pending := make([]pendingUpdate, 0, len(rows))
	errorsList := []string{}
	for _, row := range rows {
		emp, found := h.loadMaster(row.NonEmployeeID)
		if !found {
			errorsList = append(errorsList, fmt.Sprintf("baris #%d: non karyawan tidak ditemukan", row.ID))
			continue
		}
		if !row.WorkBaseID.Valid || row.WorkBaseID.Int64 <= 0 {
			errorsList = append(errorsList, fmt.Sprintf("%s: work base belum diisi", emp.Name))
			continue
		}
		in := incomeInput{
			NonEmployeeID: row.NonEmployeeID,
			PeriodID:      row.PayPeriodID,
			WorkBaseID:    row.WorkBaseID.Int64,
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
		payload, computeErr, err := h.computeIncome(in, emp, period)
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
			return
		}
		if !computeErr.empty() {
			errorsList = append(errorsList, fmt.Sprintf("%s: %s", emp.Name, firstError(computeErr)))
			continue
		}
		payload["updated_at"] = time.Now()
		if uid := currentUserID(r); uid != nil {
			payload["updated_by"] = *uid
		}
		pending = append(pending, pendingUpdate{id: row.ID, payload: payload})
	}

	updated := 0
	if len(pending) > 0 {
		err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
			for _, item := range pending {
				if err := tx.Table("non_employee_incomes").
					Where("id = ?", item.id).Updates(item.payload).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan hasil hitung ulang.")
			return
		}
		updated = len(pending)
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
