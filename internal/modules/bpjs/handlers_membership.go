package bpjs

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/domain"
	"hris/internal/httpx"
)

type memberEmployee struct {
	ID        int64  `gorm:"column:id"`
	Code      string `gorm:"column:employee_code"`
	Nip       string `gorm:"column:nip"`
	Name      string `gorm:"column:name"`
	BpjsTKNo  string `gorm:"column:bpjs_ketenagakerjaan"`
	BpjsKesNo string `gorm:"column:bpjs_kesehatan"`
}

type workBaseRef struct {
	ID   int64  `gorm:"column:id"`
	Code string `gorm:"column:code"`
	Name string `gorm:"column:name"`
}

type bpjsRecordRow struct {
	ID              int64      `gorm:"column:id"`
	EmployeeID      int64      `gorm:"column:employee_id"`
	HasTk           int        `gorm:"column:has_bpjs_tk"`
	HasKs           int        `gorm:"column:has_bpjs_ks"`
	HasPen          int        `gorm:"column:has_bpjs_pen"`
	Dependents      int        `gorm:"column:kesehatan_dependents"`
	BaseSalary      float64    `gorm:"column:bpjs_base_salary"`
	TJMasaKerja     float64    `gorm:"column:tj_masa_kerja"`
	Tunjangan       float64    `gorm:"column:tunjangan"`
	EmployerJHT     float64    `gorm:"column:employer_jht"`
	EmployerJKK     float64    `gorm:"column:employer_jkk"`
	EmployerJKM     float64    `gorm:"column:employer_jkm"`
	EmployerKes     float64    `gorm:"column:employer_kesehatan"`
	EmployerJP      float64    `gorm:"column:employer_jp"`
	EmployeeJHT     float64    `gorm:"column:employee_jht"`
	EmployeeKes     float64    `gorm:"column:employee_kesehatan"`
	EmployeeJP      float64    `gorm:"column:employee_jp"`
	LastGeneratedAt *time.Time `gorm:"column:last_generated_at"`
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
	err := h.deps.DB.Table("pay_periods").
		Select(`id, name, period_year, period_month,
			COALESCE(DATE_FORMAT(start_date,'%Y-%m-%d'),'') AS start_date,
			COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date, is_split`).
		Where("deleted_at IS NULL").
		Order("period_year DESC, period_month DESC").Scan(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat periode payroll.")
		return
	}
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

func loadWorkBase(db *gorm.DB, id int64) (*workBaseRef, bool, error) {
	var row workBaseRef
	err := db.Table("work_bases").
		Select("id, code, name").
		Where("id = ? AND deleted_at IS NULL AND is_active = 1", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &row, true, nil
}

func loadMemberEmployee(db *gorm.DB, id int64) (*memberEmployee, bool, error) {
	var row memberEmployee
	err := db.Table("employees e").
		Select(`e.id, e.employee_code, COALESCE(e.nip,'') AS nip, e.name,
			COALESCE(p.bpjs_ketenagakerjaan,'') AS bpjs_ketenagakerjaan,
			COALESCE(p.bpjs_kesehatan,'') AS bpjs_kesehatan`).
		Joins("LEFT JOIN employee_profiles p ON p.employee_id = e.id AND p.deleted_at IS NULL").
		Where("e.id = ? AND e.deleted_at IS NULL", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &row, true, nil
}

func (h *handler) memberEmployees(periodID, workBaseID int64, search string) ([]memberEmployee, error) {
	rows := []memberEmployee{}
	q := h.deps.DB.Table("employees e").
		Select(`DISTINCT e.id, e.employee_code, COALESCE(e.nip,'') AS nip, e.name,
			COALESCE(p.bpjs_ketenagakerjaan,'') AS bpjs_ketenagakerjaan,
			COALESCE(p.bpjs_kesehatan,'') AS bpjs_kesehatan`).
		Joins("JOIN employee_period_members m ON m.employee_id = e.id AND m.pay_period_id = ? AND m.work_base_id = ?", periodID, workBaseID).
		Joins("LEFT JOIN employee_profiles p ON p.employee_id = e.id AND p.deleted_at IS NULL").
		Where("e.deleted_at IS NULL")
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("(e.name LIKE ? OR e.employee_code LIKE ? OR e.nip LIKE ? OR e.nik LIKE ?)", like, like, like, like)
	}
	err := q.Order("e.name").Scan(&rows).Error
	return rows, err
}

func (h *handler) bpjsRecords(periodID int64, employeeIDs []int64) (map[int64]*bpjsRecordRow, error) {
	out := map[int64]*bpjsRecordRow{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []bpjsRecordRow
	err := h.deps.DB.Table("employee_bpjs").
		Select(`id, employee_id, has_bpjs_tk, has_bpjs_ks, has_bpjs_pen,
			kesehatan_dependents, bpjs_base_salary, tj_masa_kerja, tunjangan,
			employer_jht, employer_jkk, employer_jkm, employer_kesehatan, employer_jp,
			employee_jht, employee_kesehatan, employee_jp, last_generated_at`).
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", periodID, employeeIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		out[rows[i].EmployeeID] = &rows[i]
	}
	return out, nil
}

func membershipRow(emp memberEmployee, rec *bpjsRecordRow) map[string]any {
	hasTk, hasKs, hasPen := true, true, true
	dependents := 0
	configured := rec != nil
	var last any
	generated := false
	if rec != nil {
		hasTk, hasKs, hasPen = rec.HasTk != 0, rec.HasKs != 0, rec.HasPen != 0
		dependents = rec.Dependents
		generated = rec.LastGeneratedAt != nil
		if rec.LastGeneratedAt != nil {
			last = rec.LastGeneratedAt.Format(time.RFC3339)
		}
	}
	return map[string]any{
		"id": emp.ID, "employee_id": emp.ID, "name": emp.Name, "employee_code": emp.Code,
		"nip":                     nullIfEmpty(emp.Nip),
		"bpjs_ketenagakerjaan_no": nullIfEmpty(emp.BpjsTKNo),
		"bpjs_kesehatan_no":       nullIfEmpty(emp.BpjsKesNo),
		"has_bpjs_tk":             hasTk,
		"has_bpjs_ks":             hasKs,
		"has_bpjs_pen":            hasPen,
		"kesehatan_dependents":    dependents,
		"configured":              configured,
		"generated":               generated,
		"not_peserta":             configured && !hasTk && !hasKs && !hasPen,
		"last_generated_at":       last,
	}
}

func (h *handler) membershipIndex(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "pay_period_id")
	workBaseID := queryInt64(r, "work_base_id")
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	validation := map[string][]string{}
	if periodID == 0 {
		validation["pay_period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID == 0 {
		validation["work_base_id"] = []string{"Work base wajib dipilih — daftar karyawan selalu diambil per buku."}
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
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat keanggotaan BPJS.")
		return
	}

	summary := map[string]any{
		"total": len(all), "configured": len(allRecords), "not_configured": len(all) - len(allRecords),
		"generated": 0, "non_peserta": 0, "tk": 0, "ks": 0, "pen": 0,
	}
	for _, e := range all {
		rec := allRecords[e.ID]
		if rec == nil {
			summary["tk"] = summary["tk"].(int) + 1
			summary["ks"] = summary["ks"].(int) + 1
			summary["pen"] = summary["pen"].(int) + 1
			continue
		}
		if rec.HasTk != 0 {
			summary["tk"] = summary["tk"].(int) + 1
		}
		if rec.HasKs != 0 {
			summary["ks"] = summary["ks"].(int) + 1
		}
		if rec.HasPen != 0 {
			summary["pen"] = summary["pen"].(int) + 1
		}
		if rec.HasTk == 0 && rec.HasKs == 0 && rec.HasPen == 0 {
			summary["non_peserta"] = summary["non_peserta"].(int) + 1
		}
		if rec.LastGeneratedAt != nil {
			summary["generated"] = summary["generated"].(int) + 1
		}
	}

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
		rows = append(rows, membershipRow(e, allRecords[e.ID]))
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": rows,
		"meta": httpx.H{
			"current_page": page, "last_page": lastPage, "per_page": perPage, "total": total,
		},
		"period": map[string]any{
			"id": p.ID, "name": p.Name, "period_year": p.PeriodYear, "period_month": p.PeriodMonth,
			"start_date": nullIfEmpty(p.StartDate), "end_date": nullIfEmpty(p.EndDate),
		},
		"work_base": httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name},
		"summary":   summary,
	})
}

func (h *handler) membershipUpdate(w http.ResponseWriter, r *http.Request) {
	empID, err := parseInt64Param(chi.URLParam(r, "employee"))
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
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
		validation["work_base_id"] = []string{"Work base wajib dipilih — daftar karyawan selalu diambil per buku."}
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

	changes := map[string]bool{}
	for _, field := range []string{"has_bpjs_tk", "has_bpjs_ks", "has_bpjs_pen"} {
		if v, present := boolVal(body, field); present {
			changes[field] = v
		}
	}
	dependents := 0
	dependentsSet := false
	if v, present := intVal(body, "kesehatan_dependents"); present {
		if v < 0 || v > 5 {
			httpx.Validation(w, map[string][]string{"kesehatan_dependents": {"Tanggungan KES harus antara 0 dan 5."}})
			return
		}
		dependents = v
		dependentsSet = true
	}
	if len(changes) == 0 && !dependentsSet {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Tidak ada keanggotaan yang dikirim. Pilih minimal satu program atau isi tanggungan KES.")
		return
	}

	emp, ok, err := loadMemberEmployee(h.deps.DB, empID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat karyawan.")
		return
	}
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	var memberCount int64
	if err := h.deps.DB.Table("employee_period_members").
		Where("employee_id = ? AND pay_period_id = ? AND work_base_id = ?", empID, p.ID, wb.ID).
		Count(&memberCount).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa Karyawan Periode.")
		return
	}
	if memberCount == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, emp.Name+
			" tidak ada di daftar Karyawan Periode "+p.Name+" untuk "+wb.Code+
			". Tandai dulu di tab Karyawan Periode halaman Pengelolaan Gaji.")
		return
	}
	locked, err := h.payrollLocked(p.ID, []int64{empID})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa status payroll.")
		return
	}
	if locked > 0 {
		httpx.Err(w, http.StatusForbidden,
			"Payroll periode ini sudah dikunci. Buka kunci dulu sebelum mengubah keanggotaan BPJS.")
		return
	}

	var existing bpjsRecordRow
	findErr := h.deps.DB.Table("employee_bpjs").
		Select("id, has_bpjs_tk, has_bpjs_ks, has_bpjs_pen, kesehatan_dependents").
		Where("employee_id = ? AND pay_period_id = ?", empID, p.ID).
		Limit(1).Take(&existing).Error
	if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat keanggotaan BPJS.")
		return
	}

	hasTk, hasKs, hasPen := true, true, true
	prevDeps := 0
	if findErr == nil {
		hasTk, hasKs, hasPen = existing.HasTk != 0, existing.HasKs != 0, existing.HasPen != 0
		prevDeps = existing.Dependents
	}
	nextTk, nextKs, nextPen := hasTk, hasKs, hasPen
	if v, ok := changes["has_bpjs_tk"]; ok {
		nextTk = v
	}
	if v, ok := changes["has_bpjs_ks"]; ok {
		nextKs = v
	}
	if v, ok := changes["has_bpjs_pen"]; ok {
		nextPen = v
	}
	nextDeps := prevDeps
	if dependentsSet {
		nextDeps = dependents
	}
	changed := nextTk != hasTk || nextKs != hasKs || nextPen != hasPen || nextDeps != prevDeps

	uid := actorID(r)
	now := time.Now()
	values := map[string]any{
		"has_bpjs_tk": nextTk, "has_bpjs_ks": nextKs, "has_bpjs_pen": nextPen,
		"kesehatan_dependents": nextDeps,
		"updated_at":           now, "deleted_at": nil,
	}
	if changed {
		values["bpjs_base_salary"] = 0
		values["tj_masa_kerja"] = 0
		values["tunjangan"] = 0
		values["employer_jht"] = 0
		values["employer_jkk"] = 0
		values["employer_jkm"] = 0
		values["employer_kesehatan"] = 0
		values["employer_jp"] = 0
		values["employee_jht"] = 0
		values["employee_kesehatan"] = 0
		values["employee_jp"] = 0
		values["last_generated_at"] = nil
	}
	if findErr != nil {
		values["uuid"] = uuid()
		values["employee_id"] = empID
		values["pay_period_id"] = p.ID
		values["created_at"] = now
		values["created_by"] = int64(0)
	}
	if uid != nil {
		values["updated_by"] = *uid
		if findErr != nil {
			values["created_by"] = *uid
		}
	}
	if findErr != nil {
		if err := h.deps.DB.Table("employee_bpjs").Create(values).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan keanggotaan BPJS.")
			return
		}
	} else {
		if err := h.deps.DB.Table("employee_bpjs").Where("id = ?", existing.ID).Updates(values).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan keanggotaan BPJS.")
			return
		}
	}

	records, err := h.bpjsRecords(p.ID, []int64{empID})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Keanggotaan tersimpan, tetapi gagal dimuat ulang.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Keanggotaan " + emp.Name + " tersimpan.",
		"data":    membershipRow(*emp, records[empID]),
	})
}
