package payroll

import (
	"database/sql"
	stderrors "errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

type thrRow struct {
	ID            int64   `gorm:"column:id"`
	EmployeeID    int64   `gorm:"column:employee_id"`
	ThrYear       int     `gorm:"column:thr_year"`
	ThrMonth      string  `gorm:"column:thr_month"`
	GajiPokok     float64 `gorm:"column:gaji_pokok"`
	Premi         float64 `gorm:"column:premi"`
	TJMasaKerja   float64 `gorm:"column:tunjangan_masa_kerja"`
	JoinDate      string  `gorm:"column:join_date"`
	ReferenceDate string  `gorm:"column:reference_date"`
	TotalBulan    int     `gorm:"column:total_bulan"`
	SisaHari      int     `gorm:"column:sisa_hari"`
	LamaBekerja   string  `gorm:"column:lama_bekerja"`
	ThrAmount     float64 `gorm:"column:thr_amount"`
	Pembulatan    float64 `gorm:"column:pembulatan"`
	TotalThr      float64 `gorm:"column:total_thr"`
	TotalTerima   float64 `gorm:"column:total_terima"`
	NoAccount     string  `gorm:"column:no_account"`
	Status        string  `gorm:"column:status"`
	Catatan       string  `gorm:"column:catatan"`
	EmployeeCode  string  `gorm:"column:employee_code"`
	EmployeeNip   string  `gorm:"column:employee_nip"`
	EmployeeName  string  `gorm:"column:employee_name"`
}

func thrRowPayload(row thrRow) map[string]any {
	return map[string]any{
		"id":                   row.ID,
		"employee_id":          row.EmployeeID,
		"thr_year":             row.ThrYear,
		"thr_month":            nullIfEmpty(row.ThrMonth),
		"gaji_pokok":           row.GajiPokok,
		"premi":                row.Premi,
		"tunjangan_masa_kerja": row.TJMasaKerja,
		"join_date":            nullIfEmpty(row.JoinDate),
		"reference_date":       nullIfEmpty(row.ReferenceDate),
		"total_bulan":          row.TotalBulan,
		"sisa_hari":            row.SisaHari,
		"lama_bekerja":         nullIfEmpty(row.LamaBekerja),
		"thr_amount":           row.ThrAmount,
		"pembulatan":           row.Pembulatan,
		"total_thr":            row.TotalThr,
		"total_terima":         row.TotalTerima,
		"no_account":           nullIfEmpty(row.NoAccount),
		"status":               row.Status,
		"catatan":              nullIfEmpty(row.Catatan),
		"employee": map[string]any{
			"id":            row.EmployeeID,
			"employee_code": row.EmployeeCode,
			"nip":           nullIfEmpty(row.EmployeeNip),
			"name":          row.EmployeeName,
		},
	}
}

func (h *handler) thrIndex(w http.ResponseWriter, r *http.Request) {
	workBaseID := queryInt64(r, "work_base_id")
	errors := map[string][]string{}
	if workBaseID == 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — data THR selalu dibaca per buku kerja."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	wb, ok := LoadWorkBase(h.deps.DB, workBaseID)
	if !ok || !wb.IsActive {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}
	year := int(queryInt64(r, "thr_year"))
	if year == 0 {
		year = time.Now().Year()
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))

	q := h.deps.DB.Table("employee_thr t").
		Select(`t.id, t.employee_id, t.thr_year, COALESCE(t.thr_month,'') AS thr_month,
			t.gaji_pokok, t.premi, t.tunjangan_masa_kerja,
			COALESCE(DATE_FORMAT(t.join_date,'%Y-%m-%d'),'') AS join_date,
			COALESCE(DATE_FORMAT(t.reference_date,'%Y-%m-%d'),'') AS reference_date,
			t.total_bulan, t.sisa_hari, COALESCE(t.lama_bekerja,'') AS lama_bekerja,
			t.thr_amount, t.pembulatan, t.total_thr, t.total_terima,
			COALESCE(t.no_account,'') AS no_account, t.status, COALESCE(t.catatan,'') AS catatan,
			e.employee_code, COALESCE(e.nip,'') AS employee_nip, e.name AS employee_name`).
		Joins("JOIN employees e ON e.id = t.employee_id AND e.deleted_at IS NULL").
		Where("t.thr_year = ? AND t.deleted_at IS NULL", year).
		Where(`EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = t.employee_id AND wh.deleted_at IS NULL AND wh.work_base_id = ?
			  AND DATE(wh.start_date) <= COALESCE(t.reference_date, t.created_at)
			  AND (wh.end_date IS NULL OR DATE(wh.end_date) >= COALESCE(t.reference_date, t.created_at)))`, wb.ID)
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("(e.name LIKE ? OR e.nip LIKE ? OR e.employee_code LIKE ?)", like, like, like)
	}
	rows := []thrRow{}
	q.Order("t.id").Scan(&rows)

	stats := map[string]any{
		"total_karyawan": len(rows),
		"total_thr":      round2(sumThr(rows)),
		"sudah_approved": countThrStatus(rows, "approved"),
		"sudah_paid":     countThrStatus(rows, "paid"),
	}

	payload := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		payload = append(payload, thrRowPayload(row))
	}

	var data any
	if r.URL.Query().Has("all") {
		data = payload
	} else {
		page := int(queryInt64(r, "page"))
		if page < 1 {
			page = 1
		}
		perPage := 20
		total := len(payload)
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
		data = httpx.H{
			"data":         payload[start:end],
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
			"from":         nilIfZero(start + 1),
			"to":           nilIfZero(end),
		}
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"success":   true,
		"data":      data,
		"stats":     stats,
		"company":   h.firstCompany(),
		"branch":    h.firstBranch(),
		"work_base": httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name},
	})
}

func nilIfZero(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func sumThr(rows []thrRow) float64 {
	total := 0.0
	for _, r := range rows {
		total += r.TotalThr
	}
	return total
}

func countThrStatus(rows []thrRow, status string) int {
	n := 0
	for _, r := range rows {
		if r.Status == status {
			n++
		}
	}
	return n
}

func (h *handler) firstCompany() any {
	var row struct {
		ID       int64          `gorm:"column:id"`
		Name     string         `gorm:"column:name"`
		LogoPath sql.NullString `gorm:"column:logo_path"`
		NPWP     sql.NullString `gorm:"column:npwp"`
		Address  sql.NullString `gorm:"column:address"`
		Phone    sql.NullString `gorm:"column:phone"`
		Email    sql.NullString `gorm:"column:email"`
		Website  sql.NullString `gorm:"column:website"`
	}
	if err := h.deps.DB.Table("companies").Where("deleted_at IS NULL").Order("id").Limit(1).Take(&row).Error; err != nil {
		return nil
	}
	return map[string]any{
		"id": row.ID, "name": row.Name, "logo_path": nullableStr(row.LogoPath),
		"npwp": nullableStr(row.NPWP), "address": nullableStr(row.Address),
		"phone": nullableStr(row.Phone), "email": nullableStr(row.Email), "website": nullableStr(row.Website),
	}
}

func (h *handler) firstBranch() any {
	var row struct {
		ID      int64          `gorm:"column:id"`
		Name    string         `gorm:"column:name"`
		Code    sql.NullString `gorm:"column:code"`
		Address sql.NullString `gorm:"column:address"`
		Phone   sql.NullString `gorm:"column:phone"`
		Email   sql.NullString `gorm:"column:email"`
		HRName  sql.NullString `gorm:"column:hr_name"`
	}
	if err := h.deps.DB.Table("branches").Where("deleted_at IS NULL").Order("id").Limit(1).Take(&row).Error; err != nil {
		return nil
	}
	return map[string]any{
		"id": row.ID, "name": row.Name, "code": nullableStr(row.Code),
		"address": nullableStr(row.Address), "phone": nullableStr(row.Phone),
		"email": nullableStr(row.Email), "hr_name": nullableStr(row.HRName),
	}
}

// ─── Generate ─────────────────────────────────────────────────────────────

type placementRow struct {
	ID              int64  `gorm:"column:id"`
	EmployeeID      int64  `gorm:"column:employee_id"`
	StartDate       string `gorm:"column:start_date"`
	EndDate         string `gorm:"column:end_date"`
	TenureStartDate string `gorm:"column:tenure_start_date"`
}

var errThrConfigMissing = stderrors.New("konfigurasi THR untuk masa kerja ini belum diatur")

// selectThrConfig chooses the active bracket that contains months. Ties are
// broken by the narrowest max_months, then the smallest id.
func selectThrConfig(db *gorm.DB, months int) (*thrConfig, error) {
	rows := []thrConfig{}
	if err := db.Table("thr_configs").
		Where("deleted_at IS NULL AND is_active = 1").Order("min_months DESC, max_months IS NULL, max_months, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		cfg := &rows[i]
		if int(cfg.MinMonths) > months {
			continue
		}
		if cfg.MaxMonths != nil && int(*cfg.MaxMonths) < months {
			continue
		}
		return cfg, nil
	}
	return nil, errThrConfigMissing
}

func thrPercentage(cfg *thrConfig) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(cfg.Percentage), 64)
	if err != nil {
		return 100
	}
	return v
}

func (h *handler) thrGenerate(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	thrYear, _ := asInt(body["thr_year"])
	referenceDate, _ := asString(body["reference_date"])
	workBaseID, _ := asInt(body["work_base_id"])
	errors := map[string][]string{}
	if thrYear == 0 {
		errors["thr_year"] = []string{"Tahun THR wajib diisi."}
	}
	if _, ok := parseDate(referenceDate); !ok {
		errors["reference_date"] = []string{"Tanggal referensi wajib berupa tanggal yang valid."}
	}
	if workBaseID <= 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — data THR selalu dibaca per buku kerja."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	wb, ok := LoadWorkBase(h.deps.DB, int64(workBaseID))
	if !ok || !wb.IsActive {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}

	var configCount int64
	h.deps.DB.Table("thr_configs").Where("is_active = 1 AND deleted_at IS NULL").Count(&configCount)
	if configCount == 0 {
		httpx.JSON(w, http.StatusBadRequest, httpx.H{"success": false, "message": "Konfigurasi THR belum diatur di menu Pengaturan."})
		return
	}

	refTime, _ := parseDate(referenceDate)
	windowStart := formatDate(refTime.AddDate(0, -1, 0))

	var employeeIDs []int64
	h.deps.DB.Table("employee_work_histories").
		Select("DISTINCT employee_id").
		Where(`deleted_at IS NULL AND work_base_id = ? AND DATE(start_date) <= ?
			AND (end_date IS NULL OR DATE(end_date) >= ?)`, wb.ID, referenceDate, windowStart).
		Pluck("employee_id", &employeeIDs)

	var multiBook []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Name       string `gorm:"column:name"`
	}
	if len(employeeIDs) > 0 {
		h.deps.DB.Table("employee_work_histories wh").
			Select("wh.employee_id, e.name").
			Joins("JOIN employees e ON e.id = wh.employee_id AND e.deleted_at IS NULL").
			Where(`wh.deleted_at IS NULL AND wh.employee_id IN ? AND DATE(wh.start_date) <= ?
				AND (wh.end_date IS NULL OR DATE(wh.end_date) >= ?)`, employeeIDs, referenceDate, windowStart).
			Group("wh.employee_id, e.name").
			Having("COUNT(DISTINCT wh.work_base_id) > 1").Scan(&multiBook)
	}
	if len(multiBook) > 0 {
		names := make([]string, 0, len(multiBook))
		for _, row := range multiBook {
			names = append(names, row.Name)
		}
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"success": false,
			"message": "Karyawan berikut berada di lebih dari satu work base pada periode THR: " + strings.Join(names, ", ")})
		return
	}

	uid := h.userID(r)
	generated := 0
	skippedFinal := 0
	skippedConfig := 0
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, empID := range employeeIDs {
			placements := []placementRow{}
			tx.Table("employee_work_histories").
				Select(`id, employee_id, COALESCE(DATE_FORMAT(start_date,'%Y-%m-%d'),'') AS start_date,
					COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date,
					COALESCE(DATE_FORMAT(tenure_start_date,'%Y-%m-%d'),'') AS tenure_start_date`).
				Where(`employee_id = ? AND deleted_at IS NULL AND work_base_id = ?
					AND DATE(start_date) <= ? AND (end_date IS NULL OR DATE(end_date) >= ?)`,
					empID, wb.ID, referenceDate, windowStart).
				Order("start_date DESC").Scan(&placements)
			if len(placements) == 0 {
				continue
			}
			placement := placements[0]
			for _, pl := range placements {
				if pl.StartDate <= referenceDate && (pl.EndDate == "" || pl.EndDate >= referenceDate) {
					placement = pl
					break
				}
			}
			joinDate := placement.TenureStartDate
			if joinDate == "" {
				joinDate = placement.StartDate
			}
			joinTime, okJoin := parseDate(joinDate)
			if !okJoin || joinDate >= referenceDate {
				continue
			}
			daysTotal := daysBetween(joinDate, referenceDate)
			if daysTotal < 30 {
				continue
			}
			months := fullMonths(joinDate, referenceDate)
			cfg, err := selectThrConfig(tx, months)
			if err != nil {
				if stderrors.Is(err, errThrConfigMissing) {
					skippedConfig++
					continue
				}
				return err
			}
			sisaHari := daysBetween(formatDate(joinTime.AddDate(0, months, 0)), referenceDate)
			lama := ""
			if months >= 12 {
				lama = "> 1 Tahun"
			} else {
				lama = strconv.Itoa(months) + " bulan " + strconv.Itoa(sisaHari) + " hari"
			}

			target := PeriodByDate(h.deps.DB, referenceDate)
			var gajiPokok, tunjangan, tjMasaKerja float64
			if target != nil {
				values, err := SalaryValues(tx, empID, target.ID)
				if err != nil {
					return err
				}
				meta, err := payrollread.NewReadService(tx).ComponentMeta([]int64{empID}, target.ID)
				if err != nil {
					return err
				}
				amounts := payrollread.PayrollAmounts(values, meta[empID])
				gajiPokok = amounts.GajiPokok
				tunjangan = amounts.Tunjangan
				tjMasaKerja = amounts.TJMasaKerja
			}
			basis := gajiPokok + tunjangan + tjMasaKerja
			percentage := thrPercentage(cfg)
			raw := 0.0
			if cfg.IsProrated {
				days := daysTotal
				if days > 360 {
					days = 360
				}
				raw = basis * percentage / 100 * (float64(days) / 360)
			} else if int(cfg.MinMonths) <= months {
				raw = basis * percentage / 100
			}
			if raw <= 0 {
				continue
			}
			rounded := ceil100(raw)
			pembulatan := rounded - raw

			var noAccount sql.NullString
			_ = tx.Table("employee_profiles").Select("bank_account_number").
				Where("employee_id = ? AND deleted_at IS NULL", empID).Limit(1).Scan(&noAccount)

			var existing struct {
				ID        int64        `gorm:"column:id"`
				Status    string       `gorm:"column:status"`
				DeletedAt sql.NullTime `gorm:"column:deleted_at"`
			}
			_ = tx.Table("employee_thr").Select("id, status, deleted_at").
				Where("employee_id = ? AND thr_year = ?", empID, thrYear).
				Limit(1).Scan(&existing).Error
			existingID := existing.ID
			if existingID > 0 && !existing.DeletedAt.Valid && existing.Status != "draft" {
				skippedFinal++
				continue
			}

			// The `premi` column is the editable THR "Tunjangan" line in the UI
			// and print template; write the salary tunjangan there (old bug wrote
			// the employee premi component instead).
			values := map[string]any{
				"thr_month": refTime.Format("January"), "gaji_pokok": gajiPokok, "premi": tunjangan,
				"tunjangan_masa_kerja": tjMasaKerja, "join_date": joinDate,
				"reference_date": referenceDate, "total_bulan": months, "sisa_hari": sisaHari,
				"lama_bekerja": lama, "thr_amount": round2(raw), "pembulatan": round2(pembulatan),
				"total_thr": rounded, "total_terima": rounded,
				"no_account": nullableStr(noAccount), "status": "draft", "updated_at": time.Now(),
			}
			if uid != nil {
				values["updated_by"] = *uid
			}
			if existingID > 0 {
				values["deleted_at"] = nil
				if err := tx.Table("employee_thr").Where("id = ?", existingID).Updates(values).Error; err != nil {
					return err
				}
			} else {
				values["uuid"] = uuid()
				values["employee_id"] = empID
				values["thr_year"] = thrYear
				values["created_at"] = time.Now()
				if uid != nil {
					values["created_by"] = *uid
				}
				if err := tx.Table("employee_thr").Create(values).Error; err != nil {
					return err
				}
			}
			generated++
		}
		return nil
	})
	if err != nil {
		if stderrors.Is(err, errThrConfigMissing) {
			httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"success": false, "message": "Konfigurasi THR untuk masa kerja karyawan belum diatur."})
			return
		}
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{"success": false, "message": "Gagal generate THR: " + err.Error()})
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": "Berhasil generate THR untuk " + strconv.Itoa(generated) + " karyawan di " + wb.Code + " — " + wb.Name + ".",
	})
}

func fullMonths(from, to string) int {
	a, ok1 := parseDate(from)
	b, ok2 := parseDate(to)
	if !ok1 || !ok2 || a.After(b) {
		return 0
	}
	months := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	if b.Day() < a.Day() {
		months--
	}
	if months < 0 {
		months = 0
	}
	return months
}

// ─── Update / delete ──────────────────────────────────────────────────────

func (h *handler) thrUpdate(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var row struct {
		ID                 int64          `gorm:"column:id"`
		GajiPokok          float64        `gorm:"column:gaji_pokok"`
		Tunjangan          float64        `gorm:"column:premi"`
		TunjanganMasaKerja float64        `gorm:"column:tunjangan_masa_kerja"`
		TotalBulan         int            `gorm:"column:total_bulan"`
		SisaHari           int            `gorm:"column:sisa_hari"`
		Status             string         `gorm:"column:status"`
		Catatan            sql.NullString `gorm:"column:catatan"`
	}
	err := h.deps.DB.Table("employee_thr").
		Select("id, gaji_pokok, premi, tunjangan_masa_kerja, total_bulan, sisa_hari, status, catatan").
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if row.Status != "draft" {
		httpx.Err(w, http.StatusForbidden, "THR yang sudah disetujui/dibayar tidak boleh diubah.")
		return
	}
	body := decodeBody(r)
	tunjangan := row.Tunjangan
	if v, present := body["tunjangan"]; present {
		f, ok := asFloat(v)
		if !ok || f < 0 {
			invalid(w, "tunjangan", "Tunjangan tidak boleh negatif.")
			return
		}
		tunjangan = f
	}
	tjMasaKerja := row.TunjanganMasaKerja
	if v, present := body["tunjangan_masa_kerja"]; present {
		f, ok := asFloat(v)
		if !ok || f < 0 {
			invalid(w, "tunjangan_masa_kerja", "Tunjangan masa kerja tidak boleh negatif.")
			return
		}
		tjMasaKerja = f
	}

	basis := row.GajiPokok + tunjangan + tjMasaKerja
	cfg, err := selectThrConfig(h.deps.DB, row.TotalBulan)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Konfigurasi THR untuk masa kerja ini belum diatur.")
		return
	}
	percentage := thrPercentage(cfg)
	raw := 0.0
	if cfg.IsProrated {
		days := row.TotalBulan*30 + row.SisaHari
		if days > 360 {
			days = 360
		}
		raw = basis * percentage / 100 * (float64(days) / 360)
	} else {
		raw = basis * percentage / 100
	}
	rounded := ceil100(raw)
	pembulatan := rounded - raw

	catatan := row.Catatan
	if v, present := body["catatan"]; present {
		s, _ := asString(v)
		catatan = sql.NullString{String: s, Valid: s != ""}
	}
	updates := map[string]any{
		"premi": tunjangan, "tunjangan_masa_kerja": tjMasaKerja,
		"thr_amount": round2(raw), "pembulatan": round2(pembulatan),
		"total_thr": rounded, "total_terima": rounded, "updated_at": time.Now(),
	}
	if catatan.Valid {
		updates["catatan"] = catatan.String
	} else {
		updates["catatan"] = nil
	}
	if uid := h.userID(r); uid != nil {
		updates["updated_by"] = *uid
	}
	if err := h.deps.DB.Table("employee_thr").Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan data THR.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"success": true, "message": "Komponen THR berhasil diupdate."})
}

func (h *handler) thrDestroy(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var row struct {
		ID     int64  `gorm:"column:id"`
		Status string `gorm:"column:status"`
	}
	if err := h.deps.DB.Table("employee_thr").Select("id, status").
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if row.Status != "draft" {
		httpx.Err(w, http.StatusForbidden, "THR yang sudah disetujui/dibayar tidak boleh dihapus.")
		return
	}
	if err := h.deps.DB.Table("employee_thr").Where("id = ?", id).
		Updates(map[string]any{"deleted_at": time.Now()}).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus data THR.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"success": true, "message": "Data THR berhasil dihapus."})
}

// thrStatus moves one THR row through draft -> approved -> paid. Backward
// transitions are not part of the normal flow.
func (h *handler) thrStatus(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var row struct {
		ID     int64  `gorm:"column:id"`
		Status string `gorm:"column:status"`
	}
	if err := h.deps.DB.Table("employee_thr").Select("id, status").
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	body := decodeBody(r)
	target, _ := asString(body["target"])
	if target != "approved" && target != "paid" {
		httpx.Validation(w, map[string][]string{"target": {"Target status harus approved atau paid."}})
		return
	}
	if (row.Status == "draft" && target == "approved") || (row.Status == "approved" && target == "paid") {
		updates := map[string]any{"status": target, "updated_at": time.Now()}
		if uid := h.userID(r); uid != nil {
			updates["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("employee_thr").Where("id = ?", id).Updates(updates).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan status THR.")
			return
		}
		httpx.JSON(w, http.StatusOK, httpx.H{"success": true, "message": "Status THR berhasil diubah.", "status": target})
		return
	}
	httpx.Err(w, http.StatusUnprocessableEntity, "Transisi status THR tidak valid.")
}
