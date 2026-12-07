package bpjs

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/domain"
	"hris/internal/httpx"
)

type bpjsExportRow struct {
	ID                int64   `gorm:"column:id"`
	EmployeeID        int64   `gorm:"column:employee_id"`
	BaseSalary        float64 `gorm:"column:bpjs_base_salary"`
	TJMasaKerja       float64 `gorm:"column:tj_masa_kerja"`
	Tunjangan         float64 `gorm:"column:tunjangan"`
	EmployerJHT       float64 `gorm:"column:employer_jht"`
	EmployerJKK       float64 `gorm:"column:employer_jkk"`
	EmployerJKM       float64 `gorm:"column:employer_jkm"`
	EmployerKesehatan float64 `gorm:"column:employer_kesehatan"`
	EmployerJP        float64 `gorm:"column:employer_jp"`
	EmployeeJHT       float64 `gorm:"column:employee_jht"`
	EmployeeKesehatan float64 `gorm:"column:employee_kesehatan"`
	EmployeeJP        float64 `gorm:"column:employee_jp"`
	Name              string  `gorm:"column:name"`
	Code              string  `gorm:"column:employee_code"`
}

func (h *handler) payrollLocked(periodID int64, employeeIDs []int64) (int64, error) {
	if len(employeeIDs) == 0 {
		return 0, nil
	}
	var count int64
	err := h.deps.DB.Table("pay_records").
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ? AND status = ?",
			periodID, employeeIDs, "locked").
		Count(&count).Error
	return count, err
}

func (h *handler) payrollGenerated(periodID int64, employeeIDs []int64) (int64, error) {
	if len(employeeIDs) == 0 {
		return 0, nil
	}
	var count int64
	err := h.deps.DB.Table("pay_records").
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ? AND status = ?",
			periodID, employeeIDs, "generated").
		Count(&count).Error
	return count, err
}

func (h *handler) configPayload(c *Config) any {
	if c == nil {
		return nil
	}
	return map[string]any{
		"id": c.ID, "effective_date": nullIfEmpty(c.EffectiveDate),
		"jht_employer": c.JHTEmployer, "jht_employee": c.JHTEmployee,
		"jkk": c.JKK, "jkm": c.JKM,
		"jp_employer": c.JPEmployer, "jp_employee": c.JPEmployee,
		"kesehatan_employer": c.KesehatanEmployer, "kesehatan_employee": c.KesehatanEmployee,
		"max_wage_cap": c.MaxWageCap, "description": nullIfEmpty(c.Description),
	}
}

func iuranRow(emp memberEmployee, rec *bpjsRecordRow) map[string]any {
	base, tj, tunjangan := 0.0, 0.0, 0.0
	employer := map[string]float64{"jht": 0, "jkk": 0, "jkm": 0, "kesehatan": 0, "jp": 0}
	employeePart := map[string]float64{"jht": 0, "kesehatan": 0, "jp": 0}
	hasTk, hasKs, hasPen := true, true, true
	dependents := 0
	computed := false
	generated := false
	nonPeserta := false
	var last any
	if rec != nil {
		base = rec.BaseSalary
		tj = rec.TJMasaKerja
		tunjangan = rec.Tunjangan
		employer = map[string]float64{
			"jht": rec.EmployerJHT, "jkk": rec.EmployerJKK, "jkm": rec.EmployerJKM,
			"kesehatan": rec.EmployerKes, "jp": rec.EmployerJP,
		}
		employeePart = map[string]float64{
			"jht": rec.EmployeeJHT, "kesehatan": rec.EmployeeKes, "jp": rec.EmployeeJP,
		}
		hasTk, hasKs, hasPen = rec.HasTk != 0, rec.HasKs != 0, rec.HasPen != 0
		dependents = rec.Dependents
		generated = rec.LastGeneratedAt != nil
		nonPeserta = !hasTk && !hasKs && !hasPen
		if nonPeserta {
			base, tj, tunjangan = 0, 0, 0
			employer = map[string]float64{"jht": 0, "jkk": 0, "jkm": 0, "kesehatan": 0, "jp": 0}
			employeePart = map[string]float64{"jht": 0, "kesehatan": 0, "jp": 0}
		}
		computed = generated && !nonPeserta
		if rec.LastGeneratedAt != nil {
			last = rec.LastGeneratedAt.Format(time.RFC3339)
		}
	}
	gajiPokok := base - tj - tunjangan
	if gajiPokok < 0 {
		gajiPokok = 0
	}
	employerTotal := employer["jht"] + employer["jkk"] + employer["jkm"] + employer["kesehatan"] + employer["jp"]
	employeeTotal := employeePart["jht"] + employeePart["kesehatan"] + employeePart["jp"]
	return map[string]any{
		"id":                   nullableInt64(recID(rec)),
		"employee_id":          emp.ID,
		"name":                 emp.Name,
		"employee_code":        emp.Code,
		"nip":                  nullIfEmpty(emp.Nip),
		"has_bpjs_tk":          hasTk,
		"has_bpjs_ks":          hasKs,
		"has_bpjs_pen":         hasPen,
		"kesehatan_dependents": dependents,
		"gaji_pokok":           round2(gajiPokok),
		"tj_masa_kerja":        tj,
		"tunjangan":            tunjangan,
		"bpjs_base_salary":     base,
		"employer_jht":         employer["jht"],
		"employer_jkk":         employer["jkk"],
		"employer_jkm":         employer["jkm"],
		"employer_kesehatan":   employer["kesehatan"],
		"employer_jp":          employer["jp"],
		"employee_jht":         employeePart["jht"],
		"employee_kesehatan":   employeePart["kesehatan"],
		"employee_jp":          employeePart["jp"],
		"employer_total":       round2(employerTotal),
		"employee_total":       round2(employeeTotal),
		"grand_total":          round2(employerTotal + employeeTotal),
		"computed":             computed,
		"generated":            generated,
		"non_peserta":          nonPeserta,
		"last_generated_at":    last,
	}
}

func recID(rec *bpjsRecordRow) int64 {
	if rec == nil {
		return 0
	}
	return rec.ID
}

func nullableInt64(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func iuranSummary(members int, records map[int64]*bpjsRecordRow) map[string]any {
	computed, nonPeserta := 0, 0
	employerTotal, employeeTotal := 0.0, 0.0
	for _, rec := range records {
		if rec.HasTk == 0 && rec.HasKs == 0 && rec.HasPen == 0 {
			nonPeserta++
			continue
		}
		if rec.LastGeneratedAt == nil {
			continue
		}
		computed++
		employerTotal += rec.EmployerJHT + rec.EmployerJKK + rec.EmployerJKM + rec.EmployerKes + rec.EmployerJP
		employeeTotal += rec.EmployeeJHT + rec.EmployeeKes + rec.EmployeeJP
	}
	return map[string]any{
		"members":        members,
		"computed":       computed,
		"not_computed":   maxInt(0, members-computed-nonPeserta),
		"non_peserta":    nonPeserta,
		"employer_total": round2(employerTotal),
		"employee_total": round2(employeeTotal),
		"grand_total":    round2(employerTotal + employeeTotal),
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (h *handler) iuranIndex(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "pay_period_id")
	workBaseID := queryInt64(r, "work_base_id")
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	validation := map[string][]string{}
	if periodID == 0 {
		validation["pay_period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID == 0 {
		validation["work_base_id"] = []string{"Work base wajib dipilih — iuran selalu dihitung per buku."}
	}
	if len(validation) > 0 {
		httpx.Validation(w, validation)
		return
	}
	p, err := domain.GetPeriod(h.deps.DB, periodID)
	if err != nil {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok, err := loadWorkBase(h.deps.DB, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat work base.")
		return
	}
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}

	all, err := h.memberEmployees(p.ID, wb.ID, "")
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat karyawan periode.")
		return
	}
	allIDs := make([]int64, 0, len(all))
	for _, e := range all {
		allIDs = append(allIDs, e.ID)
	}
	allRecords, err := h.bpjsRecords(p.ID, allIDs)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat iuran BPJS.")
		return
	}
	summary := iuranSummary(len(all), allRecords)

	filtered := all
	if search != "" {
		filtered, err = h.memberEmployees(p.ID, wb.ID, search)
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memuat karyawan periode.")
			return
		}
	}
	page, perPage := 1, 25
	if n := int(queryInt64(r, "page")); n > 0 {
		page = n
	}
	if n := int(queryInt64(r, "per_page")); n > 0 {
		perPage = n
	}
	if perPage > 200 {
		perPage = 200
	}
	total := len(filtered)
	lastPage := 0
	if total > 0 {
		lastPage = (total + perPage - 1) / perPage
	}
	start := (page - 1) * perPage
	if start > total {
		start = total
	}
	end := start + perPage
	if end > total {
		end = total
	}
	rows := make([]map[string]any, 0, end-start)
	for _, e := range filtered[start:end] {
		rows = append(rows, iuranRow(e, allRecords[e.ID]))
	}

	config, err := h.read.ConfigForDate(p.EndDate)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi BPJS.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": rows,
		"meta": httpx.H{
			"current_page": page, "last_page": lastPage, "per_page": perPage, "total": total,
		},
		"summary": summary,
		"period": map[string]any{
			"id": p.ID, "name": p.Name, "period_year": p.PeriodYear, "period_month": p.PeriodMonth,
			"start_date": nullIfEmpty(p.StartDate), "end_date": nullIfEmpty(p.EndDate),
		},
		"work_base": httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name},
		"config":    h.configPayload(config),
	})
}

func (h *handler) generateIuran(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
		return
	}
	periodID, _ := intVal(body, "pay_period_id")
	workBaseID, _ := intVal(body, "work_base_id")
	validation := map[string][]string{}
	if periodID <= 0 {
		validation["pay_period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID <= 0 {
		validation["work_base_id"] = []string{"Work base wajib dipilih — iuran selalu dihitung per buku."}
	}
	if len(validation) > 0 {
		httpx.Validation(w, validation)
		return
	}
	p, err := domain.GetPeriod(h.deps.DB, int64(periodID))
	if err != nil {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok, err := loadWorkBase(h.deps.DB, int64(workBaseID))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat work base.")
		return
	}
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}
	config, err := h.read.ConfigForDate(p.EndDate)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi BPJS.")
		return
	}
	if config == nil {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Belum ada konfigurasi BPJS aktif yang berlaku pada periode ini. Atur dulu di Konfigurasi BPJS.")
		return
	}

	employees, err := h.memberEmployees(p.ID, wb.ID, "")
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat karyawan periode.")
		return
	}
	if len(employees) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Belum ada karyawan di daftar Karyawan Periode "+p.Name+" untuk buku ini. Tandai dulu di Pengelolaan Gaji → tab Karyawan Periode.")
		return
	}
	empIDs := make([]int64, 0, len(employees))
	for _, e := range employees {
		empIDs = append(empIDs, e.ID)
	}
	locked, err := h.payrollLocked(p.ID, empIDs)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa status payroll.")
		return
	}
	if locked > 0 {
		httpx.Err(w, http.StatusForbidden,
			"Payroll periode ini sudah dikunci. Buka kunci dulu di halaman Gaji Karyawan sebelum menghitung ulang iuran.")
		return
	}
	payrollGenerated, err := h.payrollGenerated(p.ID, empIDs)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa status payroll.")
		return
	}

	existing := map[int64]*bpjsRecordRow{}
	var existingRows []bpjsRecordRow
	err = h.deps.DB.Table("employee_bpjs").
		Select(`id, employee_id, has_bpjs_tk, has_bpjs_ks, has_bpjs_pen, kesehatan_dependents`).
		Where("pay_period_id = ? AND employee_id IN ?", p.ID, empIDs).Scan(&existingRows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat keanggotaan BPJS.")
		return
	}
	for i := range existingRows {
		existing[existingRows[i].EmployeeID] = &existingRows[i]
	}

	uid := actorID(r)
	now := time.Now()
	generated, nonPeserta, zeroBase := 0, 0, 0
	zeroBaseNames := []string{}
	employerTotal, employeeTotal := 0.0, 0.0
	rates := config.Rates()

	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, emp := range employees {
			rec := existing[emp.ID]
			flags := Flags{TK: true, KS: true, Pen: true}
			if rec != nil {
				flags.TK = rec.HasTk != 0
				flags.KS = rec.HasKs != 0
				flags.Pen = rec.HasPen != 0
				flags.Dependents = rec.Dependents
			}
			if !flags.TK && !flags.KS && !flags.Pen {
				nonPeserta++
			}
			values := h.salary(tx, emp.ID, p.ID)
			result := Calculate(rates, Base{
				GajiPokok:   values["GAJI_POKOK"],
				TJMasaKerja: values["TUNJANGAN_MASA_KERJA"],
				Tunjangan:   values["TUNJANGAN"],
			}, flags)
			if result.BaseSalary <= 0 {
				zeroBase++
				if len(zeroBaseNames) < 20 {
					zeroBaseNames = append(zeroBaseNames, emp.Name)
				}
			}
			fields := map[string]any{
				"has_bpjs_tk": flags.TK, "has_bpjs_ks": flags.KS, "has_bpjs_pen": flags.Pen,
				"kesehatan_dependents": flags.Dependents,
				"bpjs_base_type":       "gaji_pokok",
				"bpjs_base_salary":     result.BaseSalary,
				"tj_masa_kerja":        result.TJMasaKerja,
				"tunjangan":            result.Tunjangan,
				"employer_jht":         result.EmployerJHT,
				"employer_jkk":         result.EmployerJKK,
				"employer_jkm":         result.EmployerJKM,
				"employer_kesehatan":   result.EmployerKesehatan,
				"employer_jp":          result.EmployerJP,
				"employee_jht":         result.EmployeeJHT,
				"employee_kesehatan":   result.EmployeeKesehatan,
				"employee_jp":          result.EmployeeJP,
				"last_generated_at":    now,
				"updated_at":           now,
				"deleted_at":           nil,
			}
			if uid != nil {
				fields["updated_by"] = *uid
			}
			if rec != nil {
				if err := tx.Table("employee_bpjs").Where("id = ?", rec.ID).Updates(fields).Error; err != nil {
					return err
				}
			} else {
				fields["uuid"] = uuid()
				fields["employee_id"] = emp.ID
				fields["pay_period_id"] = p.ID
				fields["created_at"] = now
				fields["created_by"] = int64(0)
				if uid != nil {
					fields["created_by"] = *uid
				}
				if err := tx.Table("employee_bpjs").Create(fields).Error; err != nil {
					return err
				}
			}
			employerTotal += result.EmployerJHT + result.EmployerJKK + result.EmployerJKM + result.EmployerKesehatan + result.EmployerJP
			employeeTotal += result.EmployeeJHT + result.EmployeeKesehatan + result.EmployeeJP
			generated++
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung iuran BPJS.")
		return
	}

	message := "Iuran dihitung untuk " + strconv.Itoa(generated) + " karyawan"
	if nonPeserta > 0 {
		message += "; " + strconv.Itoa(nonPeserta) + " bukan peserta BPJS"
	}
	if zeroBase > 0 {
		message += "; " + strconv.Itoa(zeroBase) + " memiliki dasar upah 0"
	}
	if payrollGenerated > 0 {
		message += "; " + strconv.Itoa(int(payrollGenerated)) +
			" baris payroll sudah final dan perlu di-generate ulang agar memakai angka BPJS terbaru"
	}
	message += "."
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":           message,
		"generated":         generated,
		"non_peserta":       nonPeserta,
		"zero_base":         zeroBase,
		"zero_base_names":   zeroBaseNames,
		"payroll_generated": payrollGenerated,
		"employer_total":    round2(employerTotal),
		"employee_total":    round2(employeeTotal),
		"grand_total":       round2(employerTotal + employeeTotal),
		"config":            h.configPayload(config),
	})
}

func (h *handler) iuranExport(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "pay_period_id")
	workBaseID := queryInt64(r, "work_base_id")
	validation := map[string][]string{}
	if periodID == 0 {
		validation["pay_period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID == 0 {
		validation["work_base_id"] = []string{"Work base wajib dipilih — iuran selalu dihitung per buku."}
	}
	if len(validation) > 0 {
		httpx.Validation(w, validation)
		return
	}
	p, err := domain.GetPeriod(h.deps.DB, periodID)
	if err != nil {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok, err := loadWorkBase(h.deps.DB, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat work base.")
		return
	}
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}
	memberIDs := domain.PeriodMembers(h.deps.DB, p.ID, wb.ID)
	var rows []bpjsExportRow
	if len(memberIDs) > 0 {
		err = h.deps.DB.Table("employee_bpjs eb").
			Select(`eb.id, eb.employee_id, eb.bpjs_base_salary, eb.tj_masa_kerja, eb.tunjangan,
				eb.employer_jht, eb.employer_jkk, eb.employer_jkm, eb.employer_kesehatan, eb.employer_jp,
				eb.employee_jht, eb.employee_kesehatan, eb.employee_jp,
				e.name, e.employee_code`).
			Joins("JOIN employees e ON e.id = eb.employee_id").
			Where(`eb.pay_period_id = ? AND eb.deleted_at IS NULL AND eb.bpjs_base_salary > 0
				AND NOT (eb.has_bpjs_tk = 0 AND eb.has_bpjs_ks = 0 AND eb.has_bpjs_pen = 0)
				AND eb.employee_id IN ?`, p.ID, memberIDs).
			Scan(&rows).Error
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memuat iuran BPJS.")
			return
		}
	}
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Belum ada iuran yang dihitung untuk "+p.Name+" di "+wb.Code+". Klik Generate Iuran dulu.")
		return
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })

	sheet := [][]any{
		{"LAPORAN IURAN BPJS | PERIODE: " + strings.ToUpper(p.Name)},
		{"No", "NAMA KARYAWAN", "KODE", "GAJI POKOK", "TJ. MK", "TUNJANGAN",
			"DASAR BPJS", "JHT (Prsh)", "JKK (Prsh)", "JKM (Prsh)", "KES (Prsh)",
			"JP (Prsh)", "JHT (Kary)", "KES (Kary)", "JP (Kary)"},
	}
	totals := make([]float64, 11)
	for i, row := range rows {
		gajiPokok := row.BaseSalary - row.TJMasaKerja - row.Tunjangan
		if gajiPokok < 0 {
			gajiPokok = 0
		}
		vals := []float64{
			row.TJMasaKerja, row.Tunjangan, row.BaseSalary, row.EmployerJHT, row.EmployerJKK,
			row.EmployerJKM, row.EmployerKesehatan, row.EmployerJP, row.EmployeeJHT,
			row.EmployeeKesehatan, row.EmployeeJP,
		}
		for k, v := range vals {
			totals[k] += v
		}
		line := []any{i + 1, row.Name, row.Code, round2(gajiPokok)}
		for _, v := range vals {
			line = append(line, round2(v))
		}
		sheet = append(sheet, line)
	}
	footer := []any{"", "", "", "", "", "", "TOTAL BEBAN PERUSAHAAN"}
	for _, v := range totals[3:] {
		footer = append(footer, round2(v))
	}
	sheet = append(sheet, footer)

	filename := "Iuran_BPJS_" + sanitizeFilename(p.Name) + ".xlsx"
	writeSheet(w, filename, "Iuran BPJS", sheet)
}
