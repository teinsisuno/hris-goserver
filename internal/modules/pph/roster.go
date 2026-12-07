package pph

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
	bpjsmodule "hris/internal/modules/bpjs"
	"hris/internal/modules/payroll"
)

// ─── GET /pph/periods ─────────────────────────────────────────────────────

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
	data := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		data = append(data, map[string]any{
			"id": r.ID, "name": r.Name, "period_year": r.Year, "period_month": r.Month,
			"start_date": nullIfEmpty(r.StartDate), "end_date": nullIfEmpty(r.EndDate),
			"is_split": r.IsSplit != 0,
		})
	}
	httpx.Data(w, data)
}

// ─── Roster ───────────────────────────────────────────────────────────────

func (h *handler) rosterRecords(periodID, workBaseID int64, employeeIDs []int64) (map[int64]*pphRecord, error) {
	out := map[int64]*pphRecord{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []pphRecord
	err := h.deps.DB.Table("employee_pph ep").
		Select(`ep.id, ep.employee_id, ep.pay_period_id, ep.pph_config_id, ep.work_base_id,
			COALESCE(ep.npwp,'') AS npwp, COALESCE(ep.nik,'') AS nik, ep.has_npwp,
			COALESCE(ep.ptkp_status,'') AS ptkp_status, ep.gaji_pokok, ep.premi, ep.tunjangan,
			ep.lembur_bonus_thr, ep.bpjs_jkk_perusahaan, ep.bpjs_jkm_perusahaan, ep.bpjs_kes_perusahaan,
			ep.gross_income, ep.biaya_jabatan, ep.bpjs_jht_karyawan, ep.bpjs_jp_karyawan,
			ep.bpjs_kes_karyawan, ep.total_pengurang, ep.netto_income, ep.annualized_income,
			ep.pkp, ep.pph_rate, ep.pph_amount, ep.pph_deducted, ep.pph_paid_until_nov,
			ep.is_dtp, ep.is_december_calc`).
		Where("ep.pay_period_id = ? AND ep.work_base_id = ? AND ep.employee_id IN ?", periodID, workBaseID, employeeIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		out[rows[i].EmployeeID] = &rows[i]
	}
	return out, nil
}

func rosterRow(emp pphEmployee, rec *pphRecord) map[string]any {
	hasRecord := rec != nil
	npwp := emp.Npwp
	if npwp == "" {
		npwp = emp.Nik
	}
	ptkp := emp.Ptkp
	if ptkp == "" {
		ptkp = "TK/0"
	}
	hasNpwp := true
	if emp.HasProfile == 1 {
		hasNpwp = emp.HasNpwp != 0
	}
	if rec != nil {
		if rec.Npwp != "" {
			npwp = rec.Npwp
		}
		if rec.PtkpStatus != "" {
			ptkp = rec.PtkpStatus
		}
		hasNpwp = rec.HasNpwp != 0
	}
	num := func(v float64) float64 { return v }
	var id any
	var workBaseID any
	var configID any
	values := map[string]float64{}
	isDtp := false
	if rec != nil {
		id = rec.ID
		if rec.WorkBaseID.Valid {
			workBaseID = rec.WorkBaseID.Int64
		}
		if rec.PphConfigID.Valid {
			configID = rec.PphConfigID.Int64
		}
		values = map[string]float64{
			"gaji_pokok": rec.GajiPokok, "premi": rec.Premi, "tunjangan": rec.Tunjangan,
			"lembur_bonus_thr": rec.LemburBonusThr, "bpjs_jkk_perusahaan": rec.Jkk,
			"bpjs_jkm_perusahaan": rec.Jkm, "bpjs_kes_perusahaan": rec.KesPerusahaan,
			"gross_income": rec.GrossIncome, "biaya_jabatan": rec.BiayaJabatan,
			"bpjs_jht_karyawan": rec.Jht, "bpjs_jp_karyawan": rec.Jp,
			"bpjs_kes_karyawan": rec.KesKaryawan, "total_pengurang": rec.TotalPengurang,
			"netto_income": rec.NettoIncome, "pph_rate": rec.PphRate, "pph_amount": rec.PphAmount,
			"pph_deducted": rec.PphDeducted,
		}
		isDtp = rec.IsDtp != 0
	}
	get := func(key string) float64 { return num(values[key]) }
	return map[string]any{
		"employee_id":         emp.ID,
		"employee_name":       emp.Name,
		"employee_code":       emp.Code,
		"nik":                 emp.Nik,
		"has_record":          hasRecord,
		"id":                  id,
		"work_base_id":        workBaseID,
		"pph_config_id":       configID,
		"npwp":                npwp,
		"ptkp_status":         ptkp,
		"has_npwp":            hasNpwp,
		"gaji_pokok":          get("gaji_pokok"),
		"premi":               get("premi"),
		"tunjangan":           get("tunjangan"),
		"lembur_bonus_thr":    get("lembur_bonus_thr"),
		"bpjs_jkk_perusahaan": get("bpjs_jkk_perusahaan"),
		"bpjs_jkm_perusahaan": get("bpjs_jkm_perusahaan"),
		"bpjs_kes_perusahaan": get("bpjs_kes_perusahaan"),
		"gross_income":        get("gross_income"),
		"biaya_jabatan":       get("biaya_jabatan"),
		"bpjs_jht_karyawan":   get("bpjs_jht_karyawan"),
		"bpjs_jp_karyawan":    get("bpjs_jp_karyawan"),
		"bpjs_kes_karyawan":   get("bpjs_kes_karyawan"),
		"total_pengurang":     get("total_pengurang"),
		"netto_income":        get("netto_income"),
		"pph_rate":            get("pph_rate"),
		"pph_amount":          get("pph_amount"),
		"pph_deducted":        get("pph_deducted"),
		"is_dtp":              isDtp,
	}
}

func (h *handler) rosterIndex(w http.ResponseWriter, r *http.Request) {
	periodID := int(queryInt64(r, "period_id"))
	workBaseID := int(queryInt64(r, "work_base_id"))
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	errors := map[string][]string{}
	if periodID <= 0 {
		errors["period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID <= 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	period, ok := payroll.LoadPeriod(h.deps.DB, int64(periodID))
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok, err := loadActiveWorkBase(h.deps.DB, int64(workBaseID))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat work base.")
		return
	}
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}

	employees := h.pphCandidates(period.ID, wb.ID, search)
	ids := make([]int64, 0, len(employees))
	for _, e := range employees {
		ids = append(ids, e.ID)
	}
	records, err := h.rosterRecords(period.ID, wb.ID, ids)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat baris PPh.")
		return
	}
	rows := make([]map[string]any, 0, len(employees))
	for _, e := range employees {
		rows = append(rows, rosterRow(e, records[e.ID]))
	}

	computed := 0
	totalPph, totalDeducted := 0.0, 0.0
	dtp, nonNpwp := 0, 0
	for _, e := range employees {
		rec := records[e.ID]
		if rec == nil {
			continue
		}
		computed++
		totalPph += rec.PphAmount
		totalDeducted += rec.PphDeducted
		if rec.IsDtp != 0 {
			dtp++
		}
		if rec.HasNpwp == 0 {
			nonNpwp++
		}
	}
	stats := map[string]any{
		"total_karyawan":       len(rows),
		"total_dihitung":       computed,
		"total_belum_dihitung": len(rows) - computed,
		"total_pph":            round2(totalPph),
		"total_dipotong":       round2(totalDeducted),
		"total_dtp":            dtp,
		"total_non_npwp":       nonNpwp,
	}

	config, err := configForDate(h.deps.DB, period.EndDate)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return
	}
	var configPayloadValue any
	if config != nil {
		configPayloadValue = configPayload(config)
	}
	warnings := h.duplicateWarnings(period.ID, employees)

	httpx.JSON(w, http.StatusOK, httpx.H{
		"period": map[string]any{
			"id": period.ID, "name": period.Name,
			"start_date": nullIfEmpty(period.StartDate), "end_date": nullIfEmpty(period.EndDate),
		},
		"work_base": httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name},
		"data":      rows,
		"config":    configPayloadValue,
		"stats":     stats,
		"warnings":  warnings,
	})
}

// ─── Generate ─────────────────────────────────────────────────────────────

func (h *handler) rosterGenerate(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	periodID, _ := asInt(body["period_id"])
	workBaseID, _ := asInt(body["work_base_id"])
	force, _ := asBool(body["force"])
	validationErrors := map[string][]string{}
	if periodID <= 0 {
		validationErrors["period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID <= 0 {
		validationErrors["work_base_id"] = []string{"Work base wajib dipilih."}
	}
	if len(validationErrors) > 0 {
		httpx.Validation(w, validationErrors)
		return
	}
	period, ok := payroll.LoadPeriod(h.deps.DB, int64(periodID))
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok, err := loadActiveWorkBase(h.deps.DB, int64(workBaseID))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat work base.")
		return
	}
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}
	config, err := configForDate(h.deps.DB, period.EndDate)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return
	}
	if config == nil {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Konfigurasi PPh belum ada. Buka menu PPh 21 → Konfigurasi Pajak Karyawan dan terbitkan versi pertama.")
		return
	}
	if config.PphMethod == "gross_up" {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Metode PPh gross_up belum didukung. Gunakan gross atau net pada konfigurasi.")
		return
	}
	employees := h.pphCandidates(period.ID, wb.ID, "")
	warnings := h.duplicateWarnings(period.ID, employees)
	ids := make([]int64, 0, len(employees))
	names := map[int64]string{}
	for _, e := range employees {
		ids = append(ids, e.ID)
		names[e.ID] = e.Code + " — " + e.Name
	}

	multi, err := h.multiWorkBaseEmployees(period.ID, ids)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa work base karyawan.")
		return
	}
	if len(multi) > 0 {
		labels := make([]string, 0, len(multi))
		for _, id := range multi {
			if name, ok := names[id]; ok {
				labels = append(labels, name)
			}
		}
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Karyawan berikut terdaftar di lebih dari satu work base pada periode ini: "+
				strings.Join(labels, ", ")+". PPh hanya menyimpan satu baris per karyawan × periode.")
		return
	}

	locked, err := h.payrollLocked(period.ID, ids)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa status payroll.")
		return
	}
	if locked > 0 {
		httpx.Err(w, http.StatusForbidden, "Payroll periode ini sudah dikunci untuk sebagian karyawan.")
		return
	}

	existingRecords, err := h.rosterRecords(period.ID, wb.ID, ids)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat baris PPh.")
		return
	}

	uid := h.userID(r)
	generated, skipped, replaced := 0, 0, 0
	errorsList := []string{}

	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, emp := range employees {
			existing := existingRecords[emp.ID]
			if existing != nil && !force {
				skipped++
				continue
			}
			if existing != nil {
				if err := tx.Exec("DELETE FROM employee_pph WHERE id = ?", existing.ID).Error; err != nil {
					return fmt.Errorf("%s: %w", emp.Name, err)
				}
				replaced++
			}
			if err := h.storePphRecord(tx, period, wb, config, emp, uid); err != nil {
				return fmt.Errorf("%s: %w", emp.Name, err)
			}
			generated++
		}
		return nil
	})
	if err != nil {
		errorsList = append(errorsList, err.Error())
		switch {
		case errors.Is(err, ErrTerRatesMissing):
			httpx.Err(w, http.StatusUnprocessableEntity, "Generate PPh dibatalkan: "+err.Error())
		case errors.Is(err, ErrProgressiveRatesMissing):
			httpx.Err(w, http.StatusUnprocessableEntity, "Generate PPh dibatalkan: "+err.Error())
		case errors.Is(err, ErrPtkpMissing):
			httpx.Err(w, http.StatusUnprocessableEntity, "Generate PPh dibatalkan: "+err.Error())
		case errors.Is(err, ErrGrossUpUnsupported):
			httpx.Err(w, http.StatusUnprocessableEntity, "Generate PPh dibatalkan: metode gross_up belum didukung.")
		default:
			httpx.Err(w, http.StatusInternalServerError, "Generate PPh dibatalkan.")
		}
		return
	}

	generatedPayroll, err := h.payrollGenerated(period.ID, ids)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa status payroll.")
		return
	}

	message := "PPh berhasil dihitung untuk " + fmt.Sprint(generated) + " karyawan."
	if replaced > 0 {
		message = "PPh dihitung ulang untuk " + fmt.Sprint(generated) + " karyawan (" + fmt.Sprint(replaced) + " baris lama diganti)."
	}
	if skipped > 0 {
		message += " " + fmt.Sprint(skipped) + " dilewati karena sudah pernah dihitung."
	}
	if generatedPayroll > 0 {
		message += " Payroll sudah digenerate untuk " + fmt.Sprint(generatedPayroll) + " karyawan; generate ulang payroll agar memakai PPh terbaru."
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"generated":         generated,
		"skipped":           skipped,
		"replaced":          replaced,
		"errors":            errorsList,
		"warnings":          warnings,
		"payroll_generated": generatedPayroll,
		"message":           message,
	})
}

func (h *handler) storePphRecord(db *gorm.DB, period *payroll.PeriodData, wb *payroll.WorkBaseData, config *configData, emp pphEmployee, uid *int64) error {
	profileNpwp := emp.Npwp
	if profileNpwp == "" && config.NikAsNpwp != 0 {
		profileNpwp = emp.Nik
	}
	hasNpwp := false
	if config.NikAsNpwp != 0 {
		hasNpwp = true
	} else {
		hasNpwp = emp.HasNpwp != 0
	}
	ptkpStatus := emp.Ptkp
	if ptkpStatus == "" {
		ptkpStatus = "TK/0"
	}

	salary := h.salaryForPeriod(emp.ID, period.ID)
	overtime := h.overtimeSums(period.ID, []int64{emp.ID})[emp.ID]
	lemburBonusThr := round2(overtime.Nominal + overtime.Insentif)
	bpjsRows, err := bpjsmodule.NewReadService(db).ForPeriodWithFallback(period.ID, []int64{emp.ID})
	if err != nil {
		return err
	}
	bpjs := bpjsRows[emp.ID]

	gross := round2(salary.GajiPokok + salary.Premi + salary.Tunjangan + lemburBonusThr +
		bpjs.EmployerJKK + bpjs.EmployerJKM + bpjs.EmployerKesehatan)
	biaya := biayaJabatan(gross)
	pengurang := round2(biaya + bpjs.EmployeeJHT + bpjs.EmployeeJP + bpjs.EmployeeKesehatan)
	netto := round2(mathMax(0, gross-pengurang))
	tax, err := monthlyTaxFor(db, config, gross, netto, ptkpStatus, hasNpwp)
	if err != nil {
		return err
	}

	row := map[string]any{
		"uuid":                uuid(),
		"employee_id":         emp.ID,
		"pay_period_id":       period.ID,
		"work_base_id":        wb.ID,
		"pph_config_id":       config.ID,
		"pay_record_id":       nil,
		"source_salary_id":    nullableID(salary.SourceID),
		"source_bpjs_id":      nullableID(bpjs.ID),
		"npwp":                nullIfEmpty(profileNpwp),
		"nik":                 nullIfEmpty(emp.Nik),
		"has_npwp":            hasNpwp,
		"ptkp_status":         ptkpStatus,
		"gaji_pokok":          salary.GajiPokok,
		"premi":               salary.Premi,
		"tunjangan":           salary.Tunjangan,
		"lembur_bonus_thr":    lemburBonusThr,
		"bpjs_jkk_perusahaan": bpjs.EmployerJKK,
		"bpjs_jkm_perusahaan": bpjs.EmployerJKM,
		"bpjs_kes_perusahaan": bpjs.EmployerKesehatan,
		"gross_income":        gross,
		"biaya_jabatan":       biaya,
		"bpjs_jht_karyawan":   bpjs.EmployeeJHT,
		"bpjs_jp_karyawan":    bpjs.EmployeeJP,
		"bpjs_kes_karyawan":   bpjs.EmployeeKesehatan,
		"total_pengurang":     pengurang,
		"calculation_method":  config.CalculationMethod,
		"pph_method":          config.PphMethod,
		"netto_income":        netto,
		"annualized_income":   round2(netto * 12),
		"pkp":                 0,
		"pph_rate":            tax.PphRate,
		"pph_amount":          tax.PphAmount,
		"pph_deducted":        tax.PphDeducted,
		"is_dtp":              tax.IsDtp,
		"is_december_calc":    false,
		"pph_paid_until_nov":  0,
		"created_at":          time.Now(),
		"updated_at":          time.Now(),
	}
	if uid != nil {
		row["created_by"] = *uid
		row["updated_by"] = *uid
	}
	if err := db.Table("employee_pph").Create(row).Error; err != nil {
		return err
	}

	if period.Month == 12 {
		if err := h.fillDecemberSummary(db, emp.ID, period, config, ptkpStatus, hasNpwp, uid); err != nil {
			return err
		}
	}
	return nil
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func mathMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func (h *handler) fillDecemberSummary(db *gorm.DB, employeeID int64, period *payroll.PeriodData, config *configData, ptkp string, hasNpwp bool, uid *int64) error {
	records := []pphRecord{}
	if err := db.Table("employee_pph ep").
		Select(pphRecordSelect()).
		Joins("JOIN pay_periods p ON p.id = ep.pay_period_id AND p.deleted_at IS NULL").
		Joins("JOIN employees e ON e.id = ep.employee_id AND e.deleted_at IS NULL").
		Where("ep.employee_id = ? AND p.period_year = ?", employeeID, period.Year).
		Scan(&records).Error; err != nil {
		return err
	}
	annual, err := annualCalc(db, config, records, ptkp, hasNpwp)
	if err != nil {
		return err
	}
	rate := 0.0
	if annual.Pkp > 0 {
		rate = round4(annual.PphSetahun / annual.Pkp * 100)
	}
	deducted := annual.PphDesember
	if config.IsDtp != 0 || config.PphMethod == "net" {
		deducted = 0
	}
	updates := map[string]any{
		"is_december_calc":   true,
		"annualized_income":  annual.NettoSetahun,
		"pkp":                annual.Pkp,
		"pph_paid_until_nov": annual.PphJanNov,
		"pph_rate":           rate,
		"pph_amount":         annual.PphDesember,
		"pph_deducted":       deducted,
		"updated_at":         time.Now(),
	}
	if uid != nil {
		updates["updated_by"] = *uid
	}
	return db.Table("employee_pph").
		Where("employee_id = ? AND pay_period_id = ?", employeeID, period.ID).Updates(updates).Error
}

// ─── Update / delete ──────────────────────────────────────────────────────

func (h *handler) rosterUpdate(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var rec pphRecord
	err := h.deps.DB.Table("employee_pph").
		Select(`id, employee_id, pay_period_id, pph_config_id, work_base_id,
			COALESCE(npwp,'') AS npwp, COALESCE(nik,'') AS nik, has_npwp,
			COALESCE(ptkp_status,'') AS ptkp_status, gaji_pokok, premi, tunjangan,
			lembur_bonus_thr, bpjs_jkk_perusahaan, bpjs_jkm_perusahaan, bpjs_kes_perusahaan,
			gross_income, biaya_jabatan, bpjs_jht_karyawan, bpjs_jp_karyawan,
			bpjs_kes_karyawan, total_pengurang, netto_income, annualized_income,
			pkp, pph_rate, pph_amount, pph_deducted, pph_paid_until_nov, is_dtp, is_december_calc`).
		Where("id = ?", id).Take(&rec).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	period, ok := payroll.LoadPeriod(h.deps.DB, rec.PayPeriodID)
	if !ok {
		httpx.Err(w, http.StatusUnprocessableEntity, "Periode payroll baris PPh tidak ditemukan.")
		return
	}
	cfg, err := configForDate(h.deps.DB, period.EndDate)
	if rec.PphConfigID.Valid {
		cfg, err = configByID(h.deps.DB, rec.PphConfigID.Int64)
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh.")
		return
	}
	locked, err := h.payrollLocked(rec.PayPeriodID, []int64{rec.EmployeeID})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa status payroll.")
		return
	}
	if locked > 0 {
		httpx.Err(w, http.StatusForbidden, "Payroll periode ini sudah dikunci.")
		return
	}
	body := decodeBody(r)
	fields := map[string]*float64{
		"gaji_pokok": &rec.GajiPokok, "premi": &rec.Premi, "tunjangan": &rec.Tunjangan,
		"lembur_bonus_thr": &rec.LemburBonusThr, "bpjs_jkk_perusahaan": &rec.Jkk,
		"bpjs_jkm_perusahaan": &rec.Jkm, "bpjs_kes_perusahaan": &rec.KesPerusahaan,
		"biaya_jabatan": &rec.BiayaJabatan, "bpjs_jht_karyawan": &rec.Jht,
		"bpjs_jp_karyawan": &rec.Jp, "bpjs_kes_karyawan": &rec.KesKaryawan,
	}
	for key, target := range fields {
		if v, present := body[key]; present {
			f, ok := asFloat(v)
			if !ok || f < 0 {
				invalid(w, key, "Nilai tidak boleh negatif.")
				return
			}
			*target = f
		}
	}
	if v, present := body["ptkp_status"]; present {
		s, _ := asString(v)
		if len(s) > 10 {
			invalid(w, "ptkp_status", "Status PTKP maksimal 10 karakter.")
			return
		}
		if s == "" {
			s = "TK/0"
		}
		rec.PtkpStatus = s
	}
	if rec.PtkpStatus == "" {
		rec.PtkpStatus = "TK/0"
	}
	if cfg != nil {
		if _, err := ptkpValue(h.deps.DB, cfg, rec.PtkpStatus); err != nil {
			invalid(w, "ptkp_status", "Status PTKP tidak ada pada konfigurasi periode ini.")
			return
		}
	}
	if v, present := body["has_npwp"]; present {
		b, _ := asBool(v)
		if b {
			rec.HasNpwp = 1
		} else {
			rec.HasNpwp = 0
		}
	}
	if v, present := body["is_dtp"]; present {
		b, _ := asBool(v)
		if b {
			rec.IsDtp = 1
		} else {
			rec.IsDtp = 0
		}
	}
	gross := rec.GajiPokok + rec.Premi + rec.Tunjangan + rec.LemburBonusThr +
		rec.Jkk + rec.Jkm + rec.KesPerusahaan
	pengurang := rec.BiayaJabatan + rec.Jht + rec.Jp + rec.KesKaryawan
	rec.GrossIncome = round2(gross)
	rec.TotalPengurang = round2(pengurang)
	rec.NettoIncome = round2(mathMax(0, gross-pengurang))

	_, amountProvided := body["pph_amount"]
	_, rateProvided := body["pph_rate"]
	if v, present := body["pph_rate"]; present {
		f, ok := asFloat(v)
		if !ok || f < 0 || f > 100 {
			invalid(w, "pph_rate", "Tarif pajak harus antara 0 dan 100.")
			return
		}
		rec.PphRate = f
	}
	if v, present := body["pph_amount"]; present {
		f, ok := asFloat(v)
		if !ok || f < 0 {
			invalid(w, "pph_amount", "PPh tidak boleh negatif.")
			return
		}
		rec.PphAmount = f
	}
	if !amountProvided {
		if cfg == nil {
			httpx.Err(w, http.StatusUnprocessableEntity, "Konfigurasi PPh tidak ditemukan untuk periode ini.")
			return
		}
		if rateProvided {
			rec.PphAmount = round2(rec.GrossIncome * (rec.PphRate / 100))
		} else {
			tax, err := monthlyTaxFor(h.deps.DB, cfg, rec.GrossIncome, rec.NettoIncome, rec.PtkpStatus, rec.HasNpwp != 0)
			if err != nil {
				invalid(w, "pph_amount", "PPh tidak dapat dihitung: "+err.Error())
				return
			}
			rec.PphRate = tax.PphRate
			rec.PphAmount = tax.PphAmount
		}
	}
	switch {
	case rec.IsDtp != 0:
		rec.PphDeducted = 0
	case cfg != nil && (cfg.IsDtp != 0 || cfg.PphMethod == "net"):
		rec.PphDeducted = 0
	default:
		rec.PphDeducted = rec.PphAmount
	}
	updates := map[string]any{
		"gaji_pokok": rec.GajiPokok, "premi": rec.Premi, "tunjangan": rec.Tunjangan,
		"lembur_bonus_thr": rec.LemburBonusThr, "bpjs_jkk_perusahaan": rec.Jkk,
		"bpjs_jkm_perusahaan": rec.Jkm, "bpjs_kes_perusahaan": rec.KesPerusahaan,
		"gross_income": rec.GrossIncome, "biaya_jabatan": rec.BiayaJabatan,
		"bpjs_jht_karyawan": rec.Jht, "bpjs_jp_karyawan": rec.Jp,
		"bpjs_kes_karyawan": rec.KesKaryawan, "total_pengurang": rec.TotalPengurang,
		"netto_income": rec.NettoIncome, "ptkp_status": rec.PtkpStatus,
		"has_npwp": rec.HasNpwp != 0, "pph_rate": rec.PphRate, "pph_amount": rec.PphAmount,
		"pph_deducted": rec.PphDeducted, "is_dtp": rec.IsDtp != 0, "updated_at": time.Now(),
	}
	if rec.IsDecemberCalc == 0 {
		updates["annualized_income"] = round2(rec.NettoIncome * 12)
	}
	if uid := h.userID(r); uid != nil {
		updates["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("employee_pph").Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan koreksi PPh.")
		return
	}
	if rec.IsDecemberCalc != 0 && cfg != nil && !amountProvided {
		if err := h.fillDecemberSummary(h.deps.DB, rec.EmployeeID, period, cfg, rec.PtkpStatus, rec.HasNpwp != 0, h.userID(r)); err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung ulang ringkasan Desember.")
			return
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Data PPh diperbarui.",
		"data": map[string]any{
			"id": rec.ID, "gaji_pokok": rec.GajiPokok, "premi": rec.Premi,
			"tunjangan": rec.Tunjangan, "lembur_bonus_thr": rec.LemburBonusThr,
			"bpjs_jkk_perusahaan": rec.Jkk, "bpjs_jkm_perusahaan": rec.Jkm,
			"bpjs_kes_perusahaan": rec.KesPerusahaan, "gross_income": rec.GrossIncome,
			"biaya_jabatan": rec.BiayaJabatan, "bpjs_jht_karyawan": rec.Jht,
			"bpjs_jp_karyawan": rec.Jp, "bpjs_kes_karyawan": rec.KesKaryawan,
			"total_pengurang": rec.TotalPengurang, "netto_income": rec.NettoIncome,
			"ptkp_status": rec.PtkpStatus, "has_npwp": rec.HasNpwp != 0,
			"pph_rate": rec.PphRate, "pph_amount": rec.PphAmount,
			"pph_deducted": rec.PphDeducted, "is_dtp": rec.IsDtp != 0,
		},
	})
}

func (h *handler) rosterDestroy(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var rec struct {
		EmployeeID  int64   `gorm:"column:employee_id"`
		PayPeriodID int64   `gorm:"column:pay_period_id"`
		WorkBaseID  *int64  `gorm:"column:work_base_id"`
		PphAmount   float64 `gorm:"column:pph_amount"`
	}
	err := h.deps.DB.Table("employee_pph").
		Select("employee_id, pay_period_id, work_base_id, pph_amount").Where("id = ?", id).Take(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat baris PPh.")
		return
	}
	locked, err := h.payrollLocked(rec.PayPeriodID, []int64{rec.EmployeeID})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa status payroll.")
		return
	}
	if locked > 0 {
		httpx.Err(w, http.StatusForbidden, "Payroll periode ini sudah dikunci.")
		return
	}
	if err := h.deps.DB.Exec("DELETE FROM employee_pph WHERE id = ?", id).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus baris PPh.")
		return
	}
	h.writePPhAudit(r, "pph.roster.delete", id, map[string]any{
		"employee_id": rec.EmployeeID, "pay_period_id": rec.PayPeriodID,
		"work_base_id": rec.WorkBaseID, "pph_amount": rec.PphAmount,
	}, nil)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Baris PPh dihapus."})
}

// writePPhAudit records a PPh roster mutation in the platform audit log.
func (h *handler) writePPhAudit(r *http.Request, action string, modelID int64, oldValue, newValue any) {
	oldJSON, _ := json.Marshal(oldValue)
	newJSON, _ := json.Marshal(newValue)
	var userID any
	if user := auth.UserFrom(r.Context()); user != nil {
		userID = user.ID
	}
	_ = h.deps.DB.Exec(`INSERT INTO audit_logs
		(uuid, `+"`context`"+`, user_id, action, module, model_type, model_id, old_values, new_values, ip_address, user_agent, created_at, updated_at)
		VALUES (?, 'main', ?, ?, 'pph', 'employee_pph', ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuid(), userID, action, modelID, string(oldJSON), string(newJSON),
		auth.ClientIP(r), strings.TrimSpace(r.UserAgent())).Error
}

func pathID(r *http.Request) int64 {
	n, err := parseInt64(chi.URLParam(r, "id"))
	if err != nil {
		return 0
	}
	return n
}

func parseInt64(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	var n int64
	_, err := fmt.Sscanf(s, "%d", &n)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid")
	}
	return n, nil
}

func queryInt64(r *http.Request, key string) int64 {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return 0
	}
	n, err := parseInt64(v)
	if err != nil {
		return 0
	}
	return n
}
