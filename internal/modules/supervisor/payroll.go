package supervisor

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"hris/internal/httpx"
)

func recalcAfterRevisi(row payrollRow, revisi float64) (kotor, pblt, bersih float64) {
	kotor = round2Payroll(row.Gaji + row.Tunjangan + row.UpahLembur + row.PremiHadir + revisi + row.TjMasaKerja)
	totalPotongan := row.BpjsTk + row.BpjsKs + row.BpjsPen + row.PPh + row.Cashbon
	before := kotor - totalPotongan
	rounded := math.Ceil(before/100) * 100
	pblt = round2Payroll(rounded - before)
	return kotor, pblt, rounded
}

type payrollApiRow struct {
	ID             int64   `gorm:"column:id" json:"id"`
	UUID           string  `gorm:"column:uuid" json:"uuid"`
	WorkBaseID     int64   `gorm:"column:work_base_id" json:"work_base_id"`
	PayPeriodID    int64   `gorm:"column:pay_period_id" json:"pay_period_id"`
	EmployeeID     int64   `gorm:"column:employee_id" json:"employee_id"`
	Segment        string  `gorm:"column:segment" json:"segment"`
	Section        *string `gorm:"column:section" json:"section"`
	EmployeeCode   *string `gorm:"column:employee_code" json:"employee_code"`
	EmployeeName   *string `gorm:"column:employee_name" json:"employee_name"`
	DepartmentName *string `gorm:"column:department_name" json:"department_name"`
	PositionName   *string `gorm:"column:position_name" json:"position_name"`
	GajiPokok      float64 `gorm:"column:gaji_pokok" json:"gaji_pokok"`
	Premi          float64 `gorm:"column:premi" json:"premi"`
	TjMasaKerja    float64 `gorm:"column:tj_masa_kerja" json:"tj_masa_kerja"`
	Tunjangan      float64 `gorm:"column:tunjangan" json:"tunjangan"`
	HariKerja      float64 `gorm:"column:hari_kerja" json:"hari_kerja"`
	DeductDay      float64 `gorm:"column:deduct_day" json:"deduct_day"`
	LM             float64 `gorm:"column:lm" json:"lm"`
	LMCount        float64 `gorm:"column:lm_count" json:"lm_count"`
	LemburCount    float64 `gorm:"column:lembur_count" json:"lembur_count"`
	Gaji           float64 `gorm:"column:gaji" json:"gaji"`
	UpahLembur     float64 `gorm:"column:upah_lembur" json:"upah_lembur"`
	PremiHadir     float64 `gorm:"column:premi_hadir" json:"premi_hadir"`
	Revisi         float64 `gorm:"column:revisi" json:"revisi"`
	GajiKotor      float64 `gorm:"column:gaji_kotor" json:"gaji_kotor"`
	BpjsTk         float64 `gorm:"column:bpjs_tk" json:"bpjs_tk"`
	BpjsKs         float64 `gorm:"column:bpjs_ks" json:"bpjs_ks"`
	BpjsPen        float64 `gorm:"column:bpjs_pen" json:"bpjs_pen"`
	Pph            float64 `gorm:"column:pph" json:"pph"`
	Cashbon        float64 `gorm:"column:cashbon" json:"cashbon"`
	PotKehadiran   float64 `gorm:"column:pot_kehadiran" json:"pot_kehadiran"`
	Pblt           float64 `gorm:"column:pblt" json:"pblt"`
	GajiBersih     float64 `gorm:"column:gaji_bersih" json:"gaji_bersih"`
	Status         string  `gorm:"column:status" json:"status"`
	IsHRModified   bool    `gorm:"column:is_hr_modified" json:"is_hr_modified"`
}

func (h *handler) payrollScopeFromRequest(w http.ResponseWriter, r *http.Request) (workBase, payPeriod, bool) {
	periodRaw := r.URL.Query().Get("period_id")
	if periodRaw == "" {
		periodRaw = r.URL.Query().Get("pay_period_id")
	}
	wb, ok := h.resolveWorkBase(w, r.URL.Query().Get("work_base_id"))
	if !ok {
		return workBase{}, payPeriod{}, false
	}
	period, ok := h.resolvePeriod(w, periodRaw)
	if !ok {
		return workBase{}, payPeriod{}, false
	}
	return wb, period, true
}

func (h *handler) listPayrollBreakdown(w http.ResponseWriter, r *http.Request) {
	wb, period, ok := h.payrollScopeFromRequest(w, r)
	if !ok {
		return
	}
	var rows []payrollApiRow
	q := h.deps.DB.Table("spv_payroll_snapshoot").
		Where("work_base_id = ? AND pay_period_id = ? AND deleted_at IS NULL", wb.ID, period.ID)
	if segment := r.URL.Query().Get("segment"); segment != "" {
		q = q.Where("segment = ?", segment)
	}
	if err := q.Order("employee_name").Scan(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat payroll: "+err.Error())
		return
	}
	if rows == nil {
		rows = []payrollApiRow{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": rows, "period": periodPayload(period)})
}

func periodPayload(p payPeriod) map[string]any {
	return map[string]any{
		"id": p.ID, "name": p.Name, "period_year": p.PeriodYear, "period_month": p.PeriodMonth,
		"start_date": p.Start(), "end_date": p.End(), "is_split": p.IsSplit,
	}
}

func (h *handler) payrollCalculate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID  int64 `json:"work_base_id"`
		PayPeriodID int64 `json:"pay_period_id"`
		PeriodID    int64 `json:"period_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	if body.PayPeriodID == 0 {
		body.PayPeriodID = body.PeriodID
	}
	wb, ok := h.resolveWorkBase(w, fmt.Sprintf("%d", body.WorkBaseID))
	if !ok {
		return
	}
	period, ok := h.resolvePeriod(w, fmt.Sprintf("%d", body.PayPeriodID))
	if !ok {
		return
	}
	var res payrollResult
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		res, err = h.calculatePayrollScope(tx, wb.ID, period.ID, actorFrom(r))
		return err
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Hitung payroll gagal: "+err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": res})
}

func (h *handler) payrollImport(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseMultipartForm(32 << 20)
	wb, ok := h.resolveWorkBase(w, r.FormValue("work_base_id"))
	if !ok {
		return
	}
	period, ok := h.resolvePeriod(w, r.FormValue("pay_period_id"))
	if !ok {
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpx.Validation(w, map[string][]string{"file": {"File wajib diunggah."}})
		return
	}
	defer file.Close()
	f, err := excelize.OpenReader(file)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "File Excel tidak valid.")
		return
	}
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "File Excel kosong.")
		return
	}
	rows, _ := f.GetRows(sheets[0])
	updated := 0
	for i, row := range rows {
		if i < 4 || len(row) < 25 {
			continue
		}
		nip := strings.TrimSpace(row[1])
		if nip == "" || strings.Contains(strings.ToUpper(row[1]), "TOTAL") {
			continue
		}
		var target struct {
			ID int64
		}
		err := h.deps.DB.Raw(`SELECT id FROM spv_payroll_snapshoot
			WHERE work_base_id = ? AND pay_period_id = ? AND (employee_code = ?) AND deleted_at IS NULL LIMIT 1`,
			wb.ID, period.ID, nip).Scan(&target).Error
		if err != nil || target.ID == 0 {
			continue
		}
		col := func(idx int) float64 {
			if idx >= len(row) {
				return 0
			}
			var v float64
			_, _ = fmt.Sscanf(strings.ReplaceAll(strings.TrimSpace(row[idx]), ",", ""), "%f", &v)
			return v
		}
		if err := h.deps.DB.Exec(`UPDATE spv_payroll_snapshoot SET
			gaji_pokok=?, premi=?, tj_masa_kerja=?, hari_kerja=?, lembur_count=?, upah_lembur=?, gaji=?,
			tunjangan=?, premi_hadir=?, bpjs_tk=?, bpjs_ks=?, bpjs_pen=?, pph=?, cashbon=?, pblt=?,
			gaji_bersih=?, gaji_kotor=?, is_hr_modified=1, hr_modified_at=NOW(), updated_at=NOW()
			WHERE id = ?`,
			col(8), col(9), col(10), col(11), col(13), col(14), col(15),
			col(16), col(17), col(18), col(19), col(20), col(21), col(22), col(23),
			col(24), col(15)+col(16)+col(17), target.ID).Error; err == nil {
			updated++
		}
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: wb.ID, PayPeriodID: &period.ID, Actor: actorFrom(r), Action: "IMPORT",
		Table: "spv_payroll_snapshoot", Source: "excel", NewValues: map[string]any{"updated": updated},
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"updated": updated}})
}

func (h *handler) payrollUpdateRevisi(w http.ResponseWriter, r *http.Request) {
	var row payrollApiRow
	if err := h.deps.DB.Table("spv_payroll_snapshoot").
		Where("id = ? AND deleted_at IS NULL", chi.URLParam(r, "id")).Take(&row).Error; err != nil {
		httpx.Err(w, http.StatusNotFound, "Data payroll tidak ditemukan.")
		return
	}
	var body struct {
		Revisi     float64 `json:"revisi"`
		WorkBaseID int64   `json:"work_base_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	if !scopeAllows(r, map[string]any{"work_base_id": body.WorkBaseID}, row.WorkBaseID) {
		httpx.Err(w, http.StatusNotFound, "Data payroll tidak ditemukan.")
		return
	}
	pr := payrollRow{
		Gaji: row.Gaji, Tunjangan: row.Tunjangan, UpahLembur: row.UpahLembur,
		PremiHadir: row.PremiHadir, TjMasaKerja: row.TjMasaKerja,
		BpjsTk: row.BpjsTk, BpjsKs: row.BpjsKs, BpjsPen: row.BpjsPen, PPh: row.Pph, Cashbon: row.Cashbon,
	}
	kotor, pblt, bersih := recalcAfterRevisi(pr, body.Revisi)
	if err := h.deps.DB.Exec(`UPDATE spv_payroll_snapshoot SET revisi=?, gaji_kotor=?, pblt=?, gaji_bersih=?,
		is_hr_modified=1, hr_modified_at=NOW(), updated_at=NOW() WHERE id = ?`,
		body.Revisi, kotor, pblt, bersih, row.ID).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui revisi: "+err.Error())
		return
	}
	_ = h.writeAudit(nil, auditEntry{Request: r,
		WorkBaseID: row.WorkBaseID, PayPeriodID: &row.PayPeriodID, Actor: actorFrom(r), Action: "UPDATE",
		Table: "spv_payroll_snapshoot", RecordID: row.ID, RecordUUID: row.UUID, Source: "manual",
		OldValues: map[string]any{"revisi": row.Revisi, "gaji_bersih": row.GajiBersih},
		NewValues: map[string]any{"revisi": body.Revisi, "gaji_bersih": bersih},
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"revisi": body.Revisi, "gaji_kotor": kotor, "pblt": pblt, "gaji_bersih": bersih}})
}

func (h *handler) payrollExport(w http.ResponseWriter, r *http.Request) {
	wb, period, ok := h.payrollScopeFromRequest(w, r)
	if !ok {
		return
	}
	var rows []payrollApiRow
	h.deps.DB.Table("spv_payroll_snapshoot").
		Where("work_base_id = ? AND pay_period_id = ? AND deleted_at IS NULL", wb.ID, period.ID).
		Order("employee_name").Scan(&rows)
	f := excelize.NewFile()
	_ = f.SetSheetRow("Sheet1", "A1", &[]any{"NIP", "Nama", "Gaji Pokok", "Tunjangan", "Upah Lembur", "Premi Hadir", "Revisi", "Gaji Kotor", "BPJS", "PPh", "Gaji Bersih"})
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		_ = f.SetSheetRow("Sheet1", cell, &[]any{
			derefStr(row.EmployeeCode), derefStr(row.EmployeeName), row.GajiPokok, row.Tunjangan,
			row.UpahLembur, row.PremiHadir, row.Revisi, row.GajiKotor,
			row.BpjsTk + row.BpjsKs + row.BpjsPen, row.Pph, row.GajiBersih,
		})
	}
	writeXLSXResponse(w, f, "Payroll_Supervisor.xlsx")
}

func (h *handler) payrollPrint(w http.ResponseWriter, r *http.Request) {
	wb, period, ok := h.payrollScopeFromRequest(w, r)
	if !ok {
		return
	}
	var rows []payrollApiRow
	h.deps.DB.Table("spv_payroll_snapshoot").
		Where("work_base_id = ? AND pay_period_id = ? AND deleted_at IS NULL", wb.ID, period.ID).
		Order("employee_name").Scan(&rows)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, "<table border=1 cellspacing=0 cellpadding=4><tr><th>NIP</th><th>Nama</th><th>Gaji Kotor</th><th>Gaji Bersih</th></tr>")
	for _, row := range rows {
		fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td><td>%.0f</td><td>%.0f</td></tr>",
			html.EscapeString(derefStr(row.EmployeeCode)), html.EscapeString(derefStr(row.EmployeeName)), row.GajiKotor, row.GajiBersih)
	}
	fmt.Fprint(w, "</table>")
}

func (h *handler) payrollPayslips(w http.ResponseWriter, r *http.Request) {
	h.listPayrollBreakdown(w, r)
}

func (h *handler) payrollThrReadOnly(w http.ResponseWriter, r *http.Request) {
	year := strings.TrimSpace(r.URL.Query().Get("thr_year"))
	if year == "" {
		year = strings.TrimSpace(r.URL.Query().Get("year"))
	}
	q := h.deps.DB.Table("employee_thr").
		Select("id, employee_id, thr_year, total_thr, total_terima, status").Where("deleted_at IS NULL")
	if year != "" {
		q = q.Where("thr_year = ?", year)
	}
	var rows []map[string]any
	_ = q.Order("employee_id").Scan(&rows).Error
	if rows == nil {
		rows = []map[string]any{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": rows})
}
