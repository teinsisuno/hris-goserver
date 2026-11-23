package kasbon

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/core"
	"hris/internal/httpx"
)

type handler struct {
	deps *core.Deps
}

type payPeriod struct {
	ID          int64   `gorm:"column:id" json:"id"`
	Name        string  `gorm:"column:name" json:"name"`
	PeriodYear  int     `gorm:"column:period_year" json:"period_year"`
	PeriodMonth int     `gorm:"column:period_month" json:"period_month"`
	StartDate   *string `gorm:"column:start_date" json:"start_date"`
	EndDate     *string `gorm:"column:end_date" json:"end_date"`
	IsSplit     bool    `gorm:"column:is_split" json:"is_split"`
}

type workBase struct {
	ID   int64  `gorm:"column:id" json:"id"`
	Code string `gorm:"column:code" json:"code"`
	Name string `gorm:"column:name" json:"name"`
}

type employeeRow struct {
	ID           int64   `gorm:"column:id" json:"id"`
	EmployeeCode string  `gorm:"column:employee_code" json:"employee_code"`
	Nip          *string `gorm:"column:nip" json:"nip"`
	Name         string  `gorm:"column:name" json:"name"`
}

type kasbonRow struct {
	ID         int64   `gorm:"column:id"`
	EmployeeID int64   `gorm:"column:employee_id"`
	Amount     float64 `gorm:"column:amount"`
	Notes      *string `gorm:"column:notes"`
	UpdatedAt  *string `gorm:"column:updated_at"`
	DeletedAt  *string `gorm:"column:deleted_at"`
}

func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		r.With(auth.RequirePermission("view kasbon")).Get("/api/v1/kasbon/periods", h.periods)
		r.With(auth.RequirePermission("edit kasbon")).Post("/api/v1/kasbon/save", h.save)
		r.With(auth.RequirePermission("view kasbon")).Get("/api/v1/kasbon", h.index)
		r.With(auth.RequirePermission("view kasbon")).Get("/api/v1/kasbon/", h.index)
	})
}

func (h *handler) periods(w http.ResponseWriter, r *http.Request) {
	var rows []struct {
		ID        int64   `gorm:"column:id"`
		Name      string  `gorm:"column:name"`
		StartDate *string `gorm:"column:start_date"`
		EndDate   *string `gorm:"column:end_date"`
	}
	h.deps.DB.Table("pay_periods").Select("id, name, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date").
		Where("deleted_at IS NULL").Order("start_date DESC").Scan(&rows)
	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, map[string]any{
			"id":         row.ID,
			"name":       row.Name,
			"start_date": row.StartDate,
			"end_date":   row.EndDate,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) index(w http.ResponseWriter, r *http.Request) {
	periodID, ok := h.requiredID(w, r, "pay_period_id", "Periode payroll wajib dipilih.", "Periode payroll tidak ditemukan.", "pay_periods")
	if !ok {
		return
	}
	workBaseID, ok := h.requiredID(w, r, "work_base_id", "Work base wajib dipilih — kasbon selalu dicatat per buku.", "Work base tidak ditemukan.", "work_bases")
	if !ok {
		return
	}

	var period payPeriod
	if err := h.deps.DB.Table("pay_periods").Select("id, name, period_year, period_month, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date, is_split").
		Where("id = ? AND deleted_at IS NULL", periodID).Take(&period).Error; err != nil {
		fieldError(w, "pay_period_id", "Periode payroll tidak ditemukan.")
		return
	}
	var wb workBase
	if err := h.deps.DB.Table("work_bases").Select("id, code, name").
		Where("id = ? AND deleted_at IS NULL", workBaseID).Take(&wb).Error; err != nil {
		fieldError(w, "work_base_id", "Work base tidak ditemukan.")
		return
	}

	memberIDs := h.memberIDs(periodID, workBaseID)
	search := strings.TrimSpace(httpx.Query(r, "search"))
	if len(search) > 100 {
		search = search[:100]
	}
	perPage := httpx.QueryInt(r, "per_page", 25)
	if perPage < 1 || perPage > 200 {
		perPage = 25
	}
	page := httpx.QueryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}

	q := h.deps.DB.Table("employees").
		Select("id, employee_code, nip, name").
		Where("employees.deleted_at IS NULL").
		Where(`EXISTS (SELECT 1 FROM employee_period_members m WHERE m.employee_id = employees.id AND m.pay_period_id = ? AND m.work_base_id = ?)`,
			periodID, workBaseID)
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("(employees.name LIKE ? OR employees.employee_code LIKE ? OR employees.nip LIKE ? OR employees.nik LIKE ?)",
			like, like, like, like)
	}
	var total int64
	q.Count(&total)
	var employees []employeeRow
	q.Order("employees.name").Limit(perPage).Offset((page - 1) * perPage).Scan(&employees)
	if employees == nil {
		employees = []employeeRow{}
	}

	records := h.recordsFor(periodID, memberIDs, false)
	rows := make([]map[string]any, 0, len(employees))
	for _, emp := range employees {
		rec := records[emp.ID]
		amount := 0.0
		var id any
		var notes any
		var updated any
		if rec != nil {
			amount = round2(rec.Amount)
			id = rec.ID
			notes = rec.Notes
			if rec.UpdatedAt != nil {
				updated = *rec.UpdatedAt
			}
		}
		rows = append(rows, map[string]any{
			"id":            id,
			"employee_id":   emp.ID,
			"name":          emp.Name,
			"employee_code": emp.EmployeeCode,
			"nip":           emp.Nip,
			"amount":        amount,
			"notes":         notes,
			"has_kasbon":    amount > 0,
			"updated_at":    updated,
		})
	}

	summary := h.summary(memberIDs, records)
	lastPage := 0
	if perPage > 0 {
		lastPage = int((total + int64(perPage) - 1) / int64(perPage))
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data": rows,
		"meta": map[string]any{
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
		},
		"summary":   summary,
		"period":    periodPayload(period),
		"work_base": map[string]any{"id": wb.ID, "code": wb.Code, "name": wb.Name},
	})
}

func (h *handler) save(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody(w, r)
	if !ok {
		return
	}
	periodID, ok := h.bodyRequiredID(w, body, "pay_period_id", "Periode payroll wajib dipilih.", "Periode payroll tidak ditemukan.", "pay_periods")
	if !ok {
		return
	}
	workBaseID, ok := h.bodyRequiredID(w, body, "work_base_id", "Work base wajib dipilih — kasbon selalu dicatat per buku.", "Work base tidak ditemukan.", "work_bases")
	if !ok {
		return
	}
	items, _ := body["items"].([]any)
	if len(items) == 0 {
		fieldError(w, "items", "Tidak ada baris kasbon yang dikirim.")
		return
	}

	var period payPeriod
	if err := h.deps.DB.Table("pay_periods").Select("id, name, period_year, period_month, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date, is_split").
		Where("id = ? AND deleted_at IS NULL", periodID).Take(&period).Error; err != nil {
		fieldError(w, "pay_period_id", "Periode payroll tidak ditemukan.")
		return
	}

	memberIDs := h.memberIDs(periodID, workBaseID)
	if len(memberIDs) == 0 {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": fmt.Sprintf("Belum ada karyawan di daftar Karyawan Periode %s untuk buku ini. Tandai dulu di Pengelolaan Gaji → tab Karyawan Periode.", period.Name),
		})
		return
	}

	var locked int64
	h.deps.DB.Table("pay_records").
		Where("pay_period_id = ? AND employee_id IN ? AND status = 'locked' AND deleted_at IS NULL", periodID, memberIDs).
		Count(&locked)
	if locked > 0 {
		httpx.Err(w, http.StatusForbidden, "Payroll periode ini sudah dikunci. Buka kunci dulu di halaman Gaji Karyawan sebelum mengubah kasbon.")
		return
	}

	memberLookup := map[int64]bool{}
	for _, id := range memberIDs {
		memberLookup[id] = true
	}

	type acceptedValue struct {
		amount float64
		notes  *string
	}
	accepted := map[int64]acceptedValue{}
	ignored := 0
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		empID, ok := asInt64(m["employee_id"])
		if !ok || empID == 0 {
			continue
		}
		if !h.exists("employees", empID) {
			fieldError(w, "items", "Salah satu karyawan pada baris kasbon tidak ditemukan.")
			return
		}
		if !memberLookup[empID] {
			ignored++
			continue
		}
		amount := 0.0
		if v, present := m["amount"]; present && v != nil {
			amount = round2(floatOf(v))
			if amount < 0 {
				fieldError(w, "items", "Nominal kasbon tidak boleh negatif.")
				return
			}
		}
		var notes *string
		if v, present := m["notes"]; present && v != nil {
			s, ok := v.(string)
			if !ok || len(s) > 500 {
				fieldError(w, "items", "Keterangan kasbon tidak valid (maksimal 500 karakter).")
				return
			}
			s = strings.TrimSpace(s)
			if s != "" {
				notes = &s
			}
		}
		accepted[empID] = acceptedValue{amount: amount, notes: notes}
	}

	userID := int64(0)
	if u := auth.UserFrom(r.Context()); u != nil {
		userID = u.ID
	}
	records := h.recordsFor(periodID, keysOf(accepted), true)

	saved, cleared := 0, 0
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for empID, values := range accepted {
			rec := records[empID]
			isEmpty := values.amount <= 0 && values.notes == nil
			if isEmpty {
				if rec != nil && (rec.DeletedAt == nil || *rec.DeletedAt == "") {
					if err := tx.Exec("UPDATE employee_kasbon SET deleted_at = NOW(), updated_by = ?, updated_at = NOW() WHERE id = ?", nullableUser(userID), rec.ID).Error; err != nil {
						return err
					}
					cleared++
				}
				continue
			}
			if rec != nil {
				if err := tx.Exec(`UPDATE employee_kasbon SET amount = ?, notes = ?, deleted_at = NULL,
					updated_by = ?, updated_at = NOW() WHERE id = ?`, values.amount, values.notes, nullableUser(userID), rec.ID).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Exec(`INSERT INTO employee_kasbon
					(uuid, employee_id, pay_period_id, amount, notes, created_by, updated_by, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
					uuid(), empID, periodID, values.amount, values.notes, nullableUser(userID), nullableUser(userID)).Error; err != nil {
					return err
				}
			}
			saved++
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan kasbon: "+err.Error())
		return
	}

	var totalRow struct {
		Total *float64 `gorm:"column:total"`
	}
	h.deps.DB.Table("employee_kasbon").Select("SUM(amount) AS total").
		Where("pay_period_id = ? AND employee_id IN ? AND deleted_at IS NULL", periodID, memberIDs).Take(&totalRow)
	total := 0.0
	if totalRow.Total != nil {
		total = round2(*totalRow.Total)
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": saveMessage(saved, cleared, ignored, total),
		"saved":   saved,
		"cleared": cleared,
		"ignored": ignored,
		"total":   total,
	})
}

// ── Bantu ────────────────────────────────────────────────────────────────

func (h *handler) memberIDs(periodID, workBaseID int64) []int64 {
	var ids []int64
	h.deps.DB.Raw(`SELECT DISTINCT e.id FROM employees e
		JOIN employee_period_members m ON m.employee_id = e.id
		WHERE e.deleted_at IS NULL AND m.pay_period_id = ? AND m.work_base_id = ?`, periodID, workBaseID).Scan(&ids)
	if ids == nil {
		ids = []int64{}
	}
	return ids
}

func (h *handler) recordsFor(periodID int64, employeeIDs []int64, withTrashed bool) map[int64]*kasbonRow {
	out := map[int64]*kasbonRow{}
	if len(employeeIDs) == 0 {
		return out
	}
	q := h.deps.DB.Table("employee_kasbon").
		Select("id, employee_id, amount, notes, updated_at, deleted_at").
		Where("pay_period_id = ? AND employee_id IN ?", periodID, employeeIDs)
	if !withTrashed {
		q = q.Where("deleted_at IS NULL")
	}
	var rows []kasbonRow
	q.Scan(&rows)
	for i := range rows {
		out[rows[i].EmployeeID] = &rows[i]
	}
	return out
}

func (h *handler) summary(memberIDs []int64, records map[int64]*kasbonRow) map[string]any {
	withKasbon := 0
	total := 0.0
	for _, rec := range records {
		if rec.Amount > 0 {
			withKasbon++
			total += rec.Amount
		}
	}
	average := 0.0
	if withKasbon > 0 {
		average = round2(total / float64(withKasbon))
	}
	without := len(memberIDs) - withKasbon
	if without < 0 {
		without = 0
	}
	return map[string]any{
		"members":        len(memberIDs),
		"with_kasbon":    withKasbon,
		"without_kasbon": without,
		"total":          round2(total),
		"average":        average,
	}
}

func periodPayload(p payPeriod) map[string]any {
	return map[string]any{
		"id":           p.ID,
		"name":         p.Name,
		"period_year":  p.PeriodYear,
		"period_month": p.PeriodMonth,
		"start_date":   p.StartDate,
		"end_date":     p.EndDate,
		"is_split":     p.IsSplit,
	}
}

func saveMessage(saved, cleared, ignored int, total float64) string {
	parts := []string{}
	if saved > 0 {
		parts = append(parts, fmt.Sprintf("Kasbon disimpan untuk %d karyawan (total Rp %s)", saved, formatRupiah(total)))
	}
	if cleared > 0 {
		parts = append(parts, fmt.Sprintf("%d karyawan dikeluarkan dari daftar karena nominalnya 0", cleared))
	}
	if ignored > 0 {
		parts = append(parts, fmt.Sprintf("%d baris dilewati karena bukan anggota Karyawan Periode buku ini", ignored))
	}
	if len(parts) == 0 {
		return "Tidak ada perubahan kasbon."
	}
	return strings.Join(parts, "; ") + "."
}

func formatRupiah(value float64) string {
	// PHP number_format($v, 0, ',', '.')
	n := int64(value + 0.5)
	negative := n < 0
	if negative {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ".")
	if negative {
		out = "-" + out
	}
	return out
}

// ── Validation helpers ───────────────────────────────────────────────────

func decodeBody(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	var body map[string]any
	if r.Body == nil {
		return map[string]any{}, true
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&body); err != nil {
		if err.Error() == "EOF" {
			return map[string]any{}, true
		}
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return nil, false
	}
	if body == nil {
		body = map[string]any{}
	}
	return body, true
}

func fieldError(w http.ResponseWriter, field, message string) {
	httpx.Validation(w, map[string][]string{field: {message}})
}

func (h *handler) requiredID(w http.ResponseWriter, r *http.Request, key, requiredMsg, notFoundMsg, table string) (int64, bool) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		fieldError(w, key, requiredMsg)
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		fieldError(w, key, notFoundMsg)
		return 0, false
	}
	if !h.exists(table, id) {
		fieldError(w, key, notFoundMsg)
		return 0, false
	}
	return id, true
}

func (h *handler) bodyRequiredID(w http.ResponseWriter, body map[string]any, key, requiredMsg, notFoundMsg, table string) (int64, bool) {
	v, present := body[key]
	if !present || v == nil {
		fieldError(w, key, requiredMsg)
		return 0, false
	}
	id, ok := asInt64(v)
	if !ok || id <= 0 || !h.exists(table, id) {
		fieldError(w, key, notFoundMsg)
		return 0, false
	}
	return id, true
}

func (h *handler) exists(table string, id int64) bool {
	var found int64
	return h.deps.DB.Table(table).Select("id").Where("id = ? AND deleted_at IS NULL", id).Take(&found).Error == nil
}

func asInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case float64:
		return int64(t), true
	case int:
		return int64(t), true
	case int64:
		return t, true
	case json.Number:
		n, err := t.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(t, 10, 64)
		return n, err == nil
	}
	return 0, false
}

func floatOf(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	}
	return 0
}

func nullableUser(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func round2(f float64) float64 {
	return math.Round(f*100) / 100
}

func keysOf[V any](m map[int64]V) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
