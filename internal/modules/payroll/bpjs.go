package payroll

import (
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/httpx"
)

// ─── BPJS periods ─────────────────────────────────────────────────────────

func (h *handler) bpjsPeriods(w http.ResponseWriter, _ *http.Request) {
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
		Where("deleted_at IS NULL").
		Order("period_year DESC, period_month DESC").Scan(&rows)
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

// ─── Employee listing helper ──────────────────────────────────────────────

type memberEmployee struct {
	ID        int64  `gorm:"column:id"`
	Code      string `gorm:"column:employee_code"`
	Nip       string `gorm:"column:nip"`
	Name      string `gorm:"column:name"`
	BpjsTKNo  string `gorm:"column:bpjs_ketenagakerjaan"`
	BpjsKesNo string `gorm:"column:bpjs_kesehatan"`
}

func (h *handler) memberEmployees(periodID, workBaseID int64, search string) []memberEmployee {
	rows := []memberEmployee{}
	q := h.deps.DB.Table("employees e").
		Select(`e.id, e.employee_code, COALESCE(e.nip,'') AS nip, e.name,
			COALESCE(p.bpjs_ketenagakerjaan,'') AS bpjs_ketenagakerjaan,
			COALESCE(p.bpjs_kesehatan,'') AS bpjs_kesehatan`).
		Joins("JOIN employee_period_members m ON m.employee_id = e.id AND m.pay_period_id = ? AND m.work_base_id = ?", periodID, workBaseID).
		Joins("LEFT JOIN employee_profiles p ON p.employee_id = e.id AND p.deleted_at IS NULL").
		Where("e.deleted_at IS NULL")
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("(e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ? OR e.nik LIKE ?)", like, like, like, like)
	}
	q.Order("e.name").Scan(&rows)
	return rows
}

type bpjsRecordRow struct {
	ID                int64          `gorm:"column:id"`
	EmployeeID        int64          `gorm:"column:employee_id"`
	HasTk             int            `gorm:"column:has_bpjs_tk"`
	HasKs             int            `gorm:"column:has_bpjs_ks"`
	HasPen            int            `gorm:"column:has_bpjs_pen"`
	BaseSalary        float64        `gorm:"column:bpjs_base_salary"`
	TJMasaKerja       float64        `gorm:"column:tj_masa_kerja"`
	Tunjangan         float64        `gorm:"column:tunjangan"`
	EmployerJHT       float64        `gorm:"column:employer_jht"`
	EmployerJKK       float64        `gorm:"column:employer_jkk"`
	EmployerJKM       float64        `gorm:"column:employer_jkm"`
	EmployerKesehatan float64        `gorm:"column:employer_kesehatan"`
	EmployerJP        float64        `gorm:"column:employer_jp"`
	EmployeeJHT       float64        `gorm:"column:employee_jht"`
	EmployeeKesehatan float64        `gorm:"column:employee_kesehatan"`
	EmployeeJP        float64        `gorm:"column:employee_jp"`
	KesehatanDeps     int            `gorm:"column:kesehatan_dependents"`
	LastGeneratedAt   sql.NullString `gorm:"column:last_generated_at"`
}

func (h *handler) bpjsRecords(periodID int64, employeeIDs []int64) map[int64]*bpjsRecordRow {
	out := map[int64]*bpjsRecordRow{}
	if len(employeeIDs) == 0 {
		return out
	}
	var rows []bpjsRecordRow
	h.deps.DB.Table("employee_bpjs").
		Select(`id, employee_id, has_bpjs_tk, has_bpjs_ks, has_bpjs_pen, bpjs_base_salary,
			tj_masa_kerja, tunjangan, employer_jht, employer_jkk, employer_jkm,
			employer_kesehatan, employer_jp, employee_jht, employee_kesehatan, employee_jp,
			kesehatan_dependents, DATE_FORMAT(last_generated_at,'%Y-%m-%d %H:%i:%s') AS last_generated_at`).
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", periodID, employeeIDs).
		Scan(&rows)
	for i := range rows {
		out[rows[i].EmployeeID] = &rows[i]
	}
	return out
}

func bpjsLastGenerated(v sql.NullString) any {
	if !v.Valid || v.String == "" {
		return nil
	}
	if t, err := time.Parse("2006-01-02 15:04:05", v.String); err == nil {
		return t.Format(time.RFC3339)
	}
	return v.String
}

func membershipRow(emp memberEmployee, rec *bpjsRecordRow) map[string]any {
	hasTk, hasKs, hasPen := true, true, true
	configured := rec != nil
	var last any
	if rec != nil {
		hasTk, hasKs, hasPen = rec.HasTk != 0, rec.HasKs != 0, rec.HasPen != 0
		last = bpjsLastGenerated(rec.LastGeneratedAt)
	}
	return map[string]any{
		"id": emp.ID, "name": emp.Name, "employee_code": emp.Code,
		"nip":                     nullIfEmpty(emp.Nip),
		"bpjs_ketenagakerjaan_no": nullIfEmpty(emp.BpjsTKNo),
		"bpjs_kesehatan_no":       nullIfEmpty(emp.BpjsKesNo),
		"has_bpjs_tk":             hasTk, "has_bpjs_ks": hasKs, "has_bpjs_pen": hasPen,
		"configured": configured, "last_generated_at": last,
	}
}

func (h *handler) bpjsMembershipIndex(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "pay_period_id")
	workBaseID := queryInt64(r, "work_base_id")
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	errors := map[string][]string{}
	if periodID == 0 {
		errors["pay_period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID == 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — daftar karyawan selalu diambil per buku."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	p, ok := LoadPeriod(h.deps.DB, periodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok := LoadWorkBase(h.deps.DB, workBaseID)
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}

	all := h.memberEmployees(p.ID, wb.ID, "")
	allIDs := make([]int64, 0, len(all))
	for _, e := range all {
		allIDs = append(allIDs, e.ID)
	}
	allRecords := h.bpjsRecords(p.ID, allIDs)
	summary := map[string]any{"total": len(all), "configured": len(allRecords), "tk": 0, "ks": 0, "pen": 0}
	tk, ks, pen := len(all), len(all), len(all)
	for _, rec := range allRecords {
		if rec.HasTk == 0 {
			tk--
		}
		if rec.HasKs == 0 {
			ks--
		}
		if rec.HasPen == 0 {
			pen--
		}
	}
	summary["tk"], summary["ks"], summary["pen"] = tk, ks, pen

	filtered := all
	if search != "" {
		filtered = h.memberEmployees(p.ID, wb.ID, search)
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
	pageIDs := make([]int64, 0, end-start)
	for _, e := range filtered[start:end] {
		pageIDs = append(pageIDs, e.ID)
	}
	pageRecords := h.bpjsRecords(p.ID, pageIDs)
	rows := make([]map[string]any, 0, len(pageIDs))
	for _, e := range filtered[start:end] {
		rows = append(rows, membershipRow(e, pageRecords[e.ID]))
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": rows,
		"meta": httpx.H{
			"current_page": page, "last_page": lastPage, "per_page": perPage, "total": total,
		},
		"period": map[string]any{
			"id": p.ID, "name": p.Name, "period_year": p.Year, "period_month": p.Month,
			"start_date": nullIfEmpty(p.StartDate), "end_date": nullIfEmpty(p.EndDate), "is_split": p.IsSplit,
		},
		"work_base": httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name},
		"summary":   summary,
	})
}

func (h *handler) bpjsMembershipUpdate(w http.ResponseWriter, r *http.Request) {
	empID, err := parseInt64(chi.URLParam(r, "employee"))
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	body := decodeBody(r)
	periodID, _ := asInt(body["pay_period_id"])
	workBaseID, _ := asInt(body["work_base_id"])
	errors := map[string][]string{}
	if periodID <= 0 {
		errors["pay_period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID <= 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — daftar karyawan selalu diambil per buku."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	p, ok := LoadPeriod(h.deps.DB, int64(periodID))
	if !ok {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok := LoadWorkBase(h.deps.DB, int64(workBaseID))
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	changes := map[string]bool{}
	for _, field := range []string{"has_bpjs_tk", "has_bpjs_ks", "has_bpjs_pen"} {
		if v, present := body[field]; present {
			b, _ := asBool(v)
			changes[field] = b
		}
	}
	if len(changes) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Tidak ada keanggotaan yang dikirim. Pilih minimal satu: BPJS TK, BPJS KES, BPJS PENSIUN.")
		return
	}

	var emp memberEmployee
	err = h.deps.DB.Table("employees e").
		Select(`e.id, e.employee_code, COALESCE(e.nip,'') AS nip, e.name,
			COALESCE(p.bpjs_ketenagakerjaan,'') AS bpjs_ketenagakerjaan,
			COALESCE(p.bpjs_kesehatan,'') AS bpjs_kesehatan`).
		Joins("LEFT JOIN employee_profiles p ON p.employee_id = e.id AND p.deleted_at IS NULL").
		Where("e.id = ? AND e.deleted_at IS NULL", empID).Take(&emp).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var memberCount int64
	h.deps.DB.Table("employee_period_members").
		Where("employee_id = ? AND pay_period_id = ? AND work_base_id = ?", empID, p.ID, wb.ID).
		Count(&memberCount)
	if memberCount == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, fmt.Sprintf(
			"%s tidak ada di daftar Karyawan Periode %s untuk %s. Tandai dulu di tab Karyawan Periode halaman Pengelolaan Gaji.",
			emp.Name, p.Name, wb.Code))
		return
	}

	var existing struct {
		ID      int64          `gorm:"column:id"`
		Deleted sql.NullString `gorm:"column:deleted_at"`
		HasTk   int            `gorm:"column:has_bpjs_tk"`
		HasKs   int            `gorm:"column:has_bpjs_ks"`
		HasPen  int            `gorm:"column:has_bpjs_pen"`
	}
	findErr := h.deps.DB.Table("employee_bpjs").
		Select("id, deleted_at, has_bpjs_tk, has_bpjs_ks, has_bpjs_pen").
		Where("employee_id = ? AND pay_period_id = ?", empID, p.ID).Limit(1).Take(&existing).Error

	uid := h.userID(r)
	values := map[string]any{
		"has_bpjs_tk": existing.HasTk != 0, "has_bpjs_ks": existing.HasKs != 0, "has_bpjs_pen": existing.HasPen != 0,
		"updated_at": time.Now(), "deleted_at": nil,
	}
	if findErr != nil {
		values["has_bpjs_tk"], values["has_bpjs_ks"], values["has_bpjs_pen"] = true, true, true
	}
	for field, b := range changes {
		values[field] = b
	}
	if findErr != nil {
		values["uuid"] = uuid()
		values["employee_id"] = empID
		values["pay_period_id"] = p.ID
		values["created_at"] = time.Now()
		values["created_by"] = int64(0)
		if uid != nil {
			values["created_by"] = *uid
			values["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("employee_bpjs").Create(values).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan keanggotaan BPJS.")
			return
		}
	} else {
		if uid != nil {
			values["updated_by"] = *uid
		}
		if err := h.deps.DB.Table("employee_bpjs").Where("id = ?", existing.ID).Updates(values).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan keanggotaan BPJS.")
			return
		}
	}

	records := h.bpjsRecords(p.ID, []int64{empID})
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Keanggotaan " + emp.Name + " tersimpan.",
		"data":    membershipRow(emp, records[empID]),
	})
}

// ─── Iuran ────────────────────────────────────────────────────────────────

type bpjsConfigData struct {
	ID                int64   `gorm:"column:id"`
	EffectiveDate     string  `gorm:"column:effective_date"`
	JHTEmployer       float64 `gorm:"column:jht_employer"`
	JHTEmployee       float64 `gorm:"column:jht_employee"`
	JKK               float64 `gorm:"column:jkk"`
	JKM               float64 `gorm:"column:jkm"`
	JPEmployer        float64 `gorm:"column:jp_employer"`
	JPEmployee        float64 `gorm:"column:jp_employee"`
	KesehatanEmployer float64 `gorm:"column:kesehatan_employer"`
	KesehatanEmployee float64 `gorm:"column:kesehatan_employee"`
	MaxWageCap        float64 `gorm:"column:max_wage_cap"`
	Description       string  `gorm:"column:description"`
}

func (h *handler) activeBpjsConfig(p *PeriodData) *bpjsConfigData {
	if p.EndDate == "" {
		return nil
	}
	var row bpjsConfigData
	err := h.deps.DB.Table("bpjs_configs").
		Select(`id, COALESCE(DATE_FORMAT(effective_date,'%Y-%m-%d'),'') AS effective_date,
			jht_employer, jht_employee, jkk, jkm, jp_employer, jp_employee,
			kesehatan_employer, kesehatan_employee, max_wage_cap, COALESCE(description,'') AS description`).
		Where("is_active = 1 AND deleted_at IS NULL AND DATE(effective_date) <= ?", p.EndDate).
		Order("effective_date DESC, id DESC").Limit(1).Take(&row).Error
	if err != nil {
		return nil
	}
	return &row
}

func bpjsConfigPayload(c *bpjsConfigData) map[string]any {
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
	base := 0.0
	tj := 0.0
	tunjangan := 0.0
	employer := map[string]float64{"jht": 0, "jkk": 0, "jkm": 0, "kesehatan": 0, "jp": 0}
	employeePart := map[string]float64{"jht": 0, "kesehatan": 0, "jp": 0}
	hasTk, hasKs, hasPen := true, true, true
	computed := false
	var last any
	if rec != nil {
		base = rec.BaseSalary
		tj = rec.TJMasaKerja
		tunjangan = rec.Tunjangan
		employer = map[string]float64{"jht": rec.EmployerJHT, "jkk": rec.EmployerJKK, "jkm": rec.EmployerJKM, "kesehatan": rec.EmployerKesehatan, "jp": rec.EmployerJP}
		employeePart = map[string]float64{"jht": rec.EmployeeJHT, "kesehatan": rec.EmployeeKesehatan, "jp": rec.EmployeeJP}
		hasTk, hasKs, hasPen = rec.HasTk != 0, rec.HasKs != 0, rec.HasPen != 0
		computed = base > 0
		last = bpjsLastGenerated(rec.LastGeneratedAt)
	}
	gajiPokok := base - tj - tunjangan
	if gajiPokok < 0 {
		gajiPokok = 0
	}
	employerTotal := employer["jht"] + employer["jkk"] + employer["jkm"] + employer["kesehatan"] + employer["jp"]
	employeeTotal := employeePart["jht"] + employeePart["kesehatan"] + employeePart["jp"]
	return map[string]any{
		"id":                 nullableInt64(recID(rec)),
		"employee_id":        emp.ID,
		"name":               emp.Name,
		"employee_code":      emp.Code,
		"nip":                nullIfEmpty(emp.Nip),
		"has_bpjs_tk":        hasTk,
		"has_bpjs_ks":        hasKs,
		"has_bpjs_pen":       hasPen,
		"gaji_pokok":         round2(gajiPokok),
		"tj_masa_kerja":      tj,
		"tunjangan":          tunjangan,
		"bpjs_base_salary":   base,
		"employer_jht":       employer["jht"],
		"employer_jkk":       employer["jkk"],
		"employer_jkm":       employer["jkm"],
		"employer_kesehatan": employer["kesehatan"],
		"employer_jp":        employer["jp"],
		"employee_jht":       employeePart["jht"],
		"employee_kesehatan": employeePart["kesehatan"],
		"employee_jp":        employeePart["jp"],
		"employer_total":     round2(employerTotal),
		"employee_total":     round2(employeeTotal),
		"grand_total":        round2(employerTotal + employeeTotal),
		"computed":           computed,
		"last_generated_at":  last,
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

func (h *handler) bpjsIuranIndex(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "pay_period_id")
	workBaseID := queryInt64(r, "work_base_id")
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	errors := map[string][]string{}
	if periodID == 0 {
		errors["pay_period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID == 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — iuran selalu dihitung per buku."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	p, ok := LoadPeriod(h.deps.DB, periodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok := LoadWorkBase(h.deps.DB, workBaseID)
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}

	all := h.memberEmployees(p.ID, wb.ID, "")
	allIDs := make([]int64, 0, len(all))
	for _, e := range all {
		allIDs = append(allIDs, e.ID)
	}
	allRecords := h.bpjsRecords(p.ID, allIDs)
	summary := iuranSummary(len(all), allRecords)

	filtered := all
	if search != "" {
		filtered = h.memberEmployees(p.ID, wb.ID, search)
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

	config := h.activeBpjsConfig(p)
	var configPayload any
	if config != nil {
		configPayload = bpjsConfigPayload(config)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": rows,
		"meta": httpx.H{
			"current_page": page, "last_page": lastPage, "per_page": perPage, "total": total,
		},
		"summary": summary,
		"period": map[string]any{
			"id": p.ID, "name": p.Name, "period_year": p.Year, "period_month": p.Month,
			"start_date": nullIfEmpty(p.StartDate), "end_date": nullIfEmpty(p.EndDate), "is_split": p.IsSplit,
		},
		"work_base": httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name},
		"config":    configPayload,
	})
}

func iuranSummary(members int, records map[int64]*bpjsRecordRow) map[string]any {
	computed := 0
	employerTotal, employeeTotal := 0.0, 0.0
	for _, rec := range records {
		if rec.BaseSalary > 0 {
			computed++
			employerTotal += rec.EmployerJHT + rec.EmployerJKK + rec.EmployerJKM + rec.EmployerKesehatan + rec.EmployerJP
			employeeTotal += rec.EmployeeJHT + rec.EmployeeKesehatan + rec.EmployeeJP
		}
	}
	return map[string]any{
		"members":        members,
		"computed":       computed,
		"not_computed":   maxInt(0, members-computed),
		"employer_total": round2(employerTotal),
		"employee_total": round2(employeeTotal),
		"grand_total":    round2(employerTotal + employeeTotal),
	}
}

func (h *handler) bpjsGenerateIuran(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	periodID, _ := asInt(body["pay_period_id"])
	workBaseID, _ := asInt(body["work_base_id"])
	errors := map[string][]string{}
	if periodID <= 0 {
		errors["pay_period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID <= 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — iuran selalu dihitung per buku."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	p, ok := LoadPeriod(h.deps.DB, int64(periodID))
	if !ok {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok := LoadWorkBase(h.deps.DB, int64(workBaseID))
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	config := h.activeBpjsConfig(p)
	if config == nil {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Belum ada konfigurasi BPJS aktif yang berlaku pada periode ini. Atur dulu di Konfigurasi BPJS.")
		return
	}
	employees := h.memberEmployees(p.ID, wb.ID, "")
	if len(employees) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Belum ada karyawan di daftar Karyawan Periode "+p.Name+" untuk buku ini. Tandai dulu di Pengelolaan Gaji → tab Karyawan Periode.")
		return
	}
	empIDs := make([]int64, 0, len(employees))
	for _, e := range employees {
		empIDs = append(empIDs, e.ID)
	}
	var locked int64
	h.deps.DB.Table("pay_records").
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ? AND status = ?", p.ID, empIDs, "locked").
		Count(&locked)
	if locked > 0 {
		httpx.Err(w, http.StatusForbidden,
			"Payroll periode ini sudah dikunci. Buka kunci dulu di halaman Gaji Karyawan sebelum menghitung ulang iuran.")
		return
	}

	// Existing rows including soft-deleted ones (unique employee × period).
	existing := map[int64]*bpjsRecordRow{}
	var existingRows []bpjsRecordRow
	h.deps.DB.Table("employee_bpjs").
		Select(`id, employee_id, has_bpjs_tk, has_bpjs_ks, has_bpjs_pen, bpjs_base_salary,
			tj_masa_kerja, tunjangan, employer_jht, employer_jkk, employer_jkm,
			employer_kesehatan, employer_jp, employee_jht, employee_kesehatan, employee_jp,
			kesehatan_dependents, DATE_FORMAT(last_generated_at,'%Y-%m-%d %H:%i:%s') AS last_generated_at`).
		Where("pay_period_id = ? AND employee_id IN ?", p.ID, empIDs).Scan(&existingRows)
	for i := range existingRows {
		existing[existingRows[i].EmployeeID] = &existingRows[i]
	}

	uid := h.userID(r)
	generated, nonPeserta := 0, 0
	zeroBase := []string{}
	employerTotal, employeeTotal := 0.0, 0.0
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, emp := range employees {
			rec := existing[emp.ID]
			hasTk, hasKs, hasPen := true, true, true
			if rec != nil {
				hasTk, hasKs, hasPen = rec.HasTk != 0, rec.HasKs != 0, rec.HasPen != 0
			}
			if !hasTk && !hasKs && !hasPen {
				nonPeserta++
				if rec != nil {
					if err := tx.Table("employee_bpjs").Where("id = ?", rec.ID).Updates(map[string]any{
						"has_bpjs_tk": false, "has_bpjs_ks": false, "has_bpjs_pen": false,
						"bpjs_base_salary": 0, "tj_masa_kerja": 0, "tunjangan": 0,
						"employer_jht": 0, "employer_jkk": 0, "employer_jkm": 0,
						"employer_kesehatan": 0, "employer_jp": 0,
						"employee_jht": 0, "employee_kesehatan": 0, "employee_jp": 0,
						"last_generated_at": time.Now(), "updated_at": time.Now(), "updated_by": uid,
					}).Error; err != nil {
						return err
					}
				}
				continue
			}

			values := SalaryValues(tx, emp.ID, p.ID)
			gajiPokok := values["GAJI_POKOK"]
			tjMasaKerja := values["TUNJANGAN_MASA_KERJA"]
			tunjangan := values["TUNJANGAN"]
			base := round2(gajiPokok + tjMasaKerja + tunjangan)
			if base <= 0 {
				zeroBase = append(zeroBase, emp.Name)
				continue
			}

			capped := base
			if config.MaxWageCap > 0 && capped > config.MaxWageCap {
				capped = config.MaxWageCap
			}
			eJHT, emJHT := 0.0, 0.0
			eJKK, eJKM := 0.0, 0.0
			eKes, emKes := 0.0, 0.0
			eJP, emJP := 0.0, 0.0
			if hasTk {
				eJHT = round2(capped * config.JHTEmployer / 100)
				emJHT = round2(capped * config.JHTEmployee / 100)
				eJKK = round2(base * config.JKK / 100)
				eJKM = round2(base * config.JKM / 100)
			}
			if hasKs {
				deps := 0
				if rec != nil {
					deps = rec.KesehatanDeps
				}
				eKes = round2(capped * config.KesehatanEmployer / 100)
				emKes = round2(capped * (config.KesehatanEmployee + float64(deps)) / 100)
			}
			if hasPen {
				eJP = round2(capped * config.JPEmployer / 100)
				emJP = round2(capped * config.JPEmployee / 100)
			}

			fields := map[string]any{
				"has_bpjs_tk": hasTk, "has_bpjs_ks": hasKs, "has_bpjs_pen": hasPen,
				"bpjs_base_type": "gaji_pokok", "bpjs_base_salary": base,
				"tj_masa_kerja": tjMasaKerja, "tunjangan": tunjangan,
				"employer_jht": eJHT, "employer_jkk": eJKK, "employer_jkm": eJKM,
				"employer_kesehatan": eKes, "employer_jp": eJP,
				"employee_jht": emJHT, "employee_kesehatan": emKes, "employee_jp": emJP,
				"last_generated_at": time.Now(), "updated_at": time.Now(), "deleted_at": nil,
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
				fields["created_at"] = time.Now()
				fields["created_by"] = int64(0)
				if uid != nil {
					fields["created_by"] = *uid
				}
				if err := tx.Table("employee_bpjs").Create(fields).Error; err != nil {
					return err
				}
			}
			employerTotal += eJHT + eJKK + eJKM + eKes + eJP
			employeeTotal += emJHT + emKes + emJP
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
		message += "; " + strconv.Itoa(nonPeserta) + " bukan peserta BPJS (dilewati)"
	}
	if len(zeroBase) > 0 {
		message += "; " + strconv.Itoa(len(zeroBase)) + " dilewati karena dasar upah 0 (belum punya hak komponen gaji)"
	}
	message += "."
	names := zeroBase
	if len(names) > 20 {
		names = names[:20]
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":         message,
		"generated":       generated,
		"non_peserta":     nonPeserta,
		"zero_base":       len(zeroBase),
		"zero_base_names": names,
		"employer_total":  round2(employerTotal),
		"employee_total":  round2(employeeTotal),
		"grand_total":     round2(employerTotal + employeeTotal),
		"config":          bpjsConfigPayload(config),
	})
}

// ─── Export ───────────────────────────────────────────────────────────────

func (h *handler) bpjsIuranExport(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "pay_period_id")
	workBaseID := queryInt64(r, "work_base_id")
	errors := map[string][]string{}
	if periodID == 0 {
		errors["pay_period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID == 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — iuran selalu dihitung per buku."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	p, ok := LoadPeriod(h.deps.DB, periodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"pay_period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok := LoadWorkBase(h.deps.DB, workBaseID)
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	memberIDs := periodMemberIDs(h.deps.DB, p.ID, wb.ID)
	var rows []bpjsExportRow
	if len(memberIDs) > 0 {
		h.deps.DB.Table("employee_bpjs eb").
			Select(`eb.id, eb.employee_id, eb.bpjs_base_salary, eb.tj_masa_kerja, eb.tunjangan,
				eb.employer_jht, eb.employer_jkk, eb.employer_jkm, eb.employer_kesehatan, eb.employer_jp,
				eb.employee_jht, eb.employee_kesehatan, eb.employee_jp,
				e.name, e.employee_code`).
			Joins("JOIN employees e ON e.id = eb.employee_id").
			Where("eb.pay_period_id = ? AND eb.deleted_at IS NULL AND eb.bpjs_base_salary > 0 AND eb.employee_id IN ?", p.ID, memberIDs).
			Scan(&rows)
	}
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Belum ada iuran yang dihitung untuk "+p.Name+" di "+wb.Code+". Klik Generate Iuran dulu.")
		return
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })

	sheetRows := [][]xlsxCell{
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
		vals := []float64{row.TJMasaKerja, row.Tunjangan, row.BaseSalary, row.EmployerJHT, row.EmployerJKK,
			row.EmployerJKM, row.EmployerKesehatan, row.EmployerJP, row.EmployeeJHT, row.EmployeeKesehatan, row.EmployeeJP}
		for k, v := range vals {
			totals[k] += v
		}
		line := []xlsxCell{float64(i + 1), row.Name, row.Code, round2(gajiPokok)}
		for _, v := range vals {
			line = append(line, round2(v))
		}
		sheetRows = append(sheetRows, line)
	}
	// Footer mirrors the old export: label in G, totals for H–O (employer 5,
	// employee 3). The first three data columns are not summed.
	footer := []xlsxCell{"", "", "", "", "", "", "TOTAL BEBAN PERUSAHAAN"}
	for _, v := range totals[3:] {
		footer = append(footer, round2(v))
	}
	sheetRows = append(sheetRows, footer)

	filename := "Iuran_BPJS_" + sanitizeFilename(p.Name) + ".xlsx"
	writeXLSX(w, filename, "Iuran BPJS", sheetRows)
}

func sanitizeFilename(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			out = append(out, r)
		} else {
			out = append(out, '_')
		}
	}
	return strings.Trim(string(out), "_")
}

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
