package payroll

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"hris/internal/httpx"
	reporting "hris/internal/modules/reports"
)

func (h *handler) gajiExport(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "period_id")
	workBaseID := queryInt64(r, "work_base_id")
	segmentParam := strings.TrimSpace(r.URL.Query().Get("segment"))
	if periodID <= 0 || workBaseID <= 0 {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode dan work base wajib dipilih."}})
		return
	}
	p, ok := LoadPeriod(h.deps.DB, periodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	if !workBaseExists(h.deps.DB, workBaseID) {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	segment := resolveSegment(p, segmentParam)
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)
	infos := loadEmployees(h.deps.DB, memberIDs)
	groups := groupCodesFor(h.deps.DB, memberIDs)

	data := []map[string]any{}
	status, _ := h.recordStatus(p, segment, workBaseID).(string)
	if status == "draft" || status == "generated" || status == "locked" {
		records := []payRecordRow{}
		if len(memberIDs) > 0 {
			q := h.deps.DB.Table("pay_records pr").
				Select(`pr.id, pr.employee_id, COALESCE(pr.segment,'') AS segment,
					pr.gaji_pokok, pr.premi, pr.insentif, pr.tj_masa_kerja, pr.tunjangan, pr.hari_kerja,
					pr.lm, pr.lm_count, pr.lembur_count, pr.gaji, pr.upah_lembur, pr.premi_hadir,
					pr.revisi, pr.gaji_kotor, pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen, pr.pph,
					pr.cashbon, pr.pot_kehadiran, pr.potongan_lain, pr.pblt, pr.gaji_bersih,
					COALESCE(pr.notes,'') AS notes, pr.status`).
				Joins("JOIN employees e ON e.id = pr.employee_id").
				Where("pr.pay_period_id = ? AND pr.deleted_at IS NULL AND pr.employee_id IN ?", p.ID, memberIDs)
			if p.IsSplit && segment != nil {
				q = q.Where("pr.segment = ?", *segment)
			}
			if err := q.Order("(e.no_urut IS NULL), e.no_urut ASC, e.nip ASC, pr.id ASC").
				Scan(&records).Error; err != nil {
				httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data payroll: "+err.Error())
				return
			}
		}
		for _, rec := range records {
			data = append(data, h.mapOnRecordRow(rec, infos[rec.EmployeeID], groups[rec.EmployeeID]))
		}
	} else {
		computed, err := h.computeOnTheFly(p, segment, workBaseID)
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung payroll: "+err.Error())
			return
		}
		for _, row := range computed {
			data = append(data, h.mapOnTheFlyRow(row, infos[row.EmpID], groups[row.EmpID]))
		}
	}
	data = h.appendExtraEmployees(data, p.ID, segment, workBaseID)
	if len(data) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data payroll untuk diekspor pada periode & buku ini.")
		return
	}

	rows := make([]httpx.H, 0, len(data))
	for _, m := range data {
		row := httpx.H{}
		for k, v := range m {
			row[k] = v
		}
		empID := int64(0)
		if v, ok := m["employee_id"].(int64); ok {
			empID = v
		}
		info := infos[empID]
		isExtra, _ := m["is_extra"].(bool)
		masaKerja := 0
		statusPtkp := "-"
		if info != nil && !isExtra {
			masaKerja = payrollReportMasaKerja(info.JoinDate, p.EndDate)
			if v := strings.TrimSpace(info.Ptkp); v != "" {
				statusPtkp = v
			}
		} else if v, _ := m["status_ptkp"].(string); strings.TrimSpace(v) != "" {
			statusPtkp = strings.TrimSpace(v)
		}
		row["masa_kerja"] = masaKerja
		row["status_ptkp"] = statusPtkp
		row["is_extra"] = isExtra
		rows = append(rows, row)
	}

	secs := gajiSections(h.deps.DB)
	outSections := make([]reporting.PayrollExportSection, 0, len(secs))
	for _, sec := range secs {
		outSections = append(outSections, reporting.PayrollExportSection{
			Key: sec.Key, Label: sec.Label, Codes: sec.Codes,
		})
	}
	filename := "Laporan_Gaji_Karyawan_" + strings.ReplaceAll(p.Name, " ", "_") + ".xlsx"
	reporting.WritePayrollDetailWorkbookReport(w, rows, outSections, filename)
}

func payrollReportMasaKerja(joinDate, endDate string) int {
	from, err := time.Parse("2006-01-02", joinDate)
	if err != nil {
		return 0
	}
	to, err := time.Parse("2006-01-02", endDate)
	if err != nil || from.After(to) {
		return 0
	}
	months := (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month())
	if to.Day() < from.Day() {
		months--
	}
	if months < 0 {
		return 0
	}
	return months
}

func (h *handler) thrExport(w http.ResponseWriter, r *http.Request) {
	workBaseID := queryInt64(r, "work_base_id")
	if workBaseID <= 0 {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base wajib dipilih."}})
		return
	}
	wb, ok := LoadWorkBase(h.deps.DB, workBaseID)
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	year := int(queryInt64(r, "thr_year"))
	if year == 0 {
		year = timeNowYear()
	}
	rows := [][]any{{"NIP", "Nama", "Tahun", "Bulan", "Gaji Pokok", "Tunjangan", "Tj Masa Kerja",
		"Masa Kerja", "THR", "Pembulatan", "Total THR", "No Rekening", "Status", "Catatan"}}
	var data []thrRow
	if err := h.deps.DB.Table("employee_thr t").
		Select(`t.id, t.employee_id, t.thr_year, COALESCE(t.thr_month,'') AS thr_month,
			t.gaji_pokok, t.premi, t.tunjangan_masa_kerja, t.total_bulan, t.sisa_hari,
			COALESCE(t.lama_bekerja,'') AS lama_bekerja, t.thr_amount, t.pembulatan,
			t.total_thr, t.total_terima, COALESCE(t.no_account,'') AS no_account, t.status,
			COALESCE(t.catatan,'') AS catatan, e.employee_code,
			COALESCE(e.nip,'') AS employee_nip, e.name AS employee_name`).
		Joins("JOIN employees e ON e.id = t.employee_id AND e.deleted_at IS NULL").
		Where("t.thr_year = ? AND t.deleted_at IS NULL", year).
		Where(`EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = t.employee_id AND wh.deleted_at IS NULL AND wh.work_base_id = ?
			  AND DATE(wh.start_date) <= COALESCE(t.reference_date, t.created_at)
			  AND (wh.end_date IS NULL OR DATE(wh.end_date) >= COALESCE(t.reference_date, t.created_at)))`, wb.ID).
		Order("t.id").Scan(&data).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data THR.")
		return
	}
	for _, row := range data {
		rows = append(rows, []any{
			row.EmployeeNip, row.EmployeeName, row.ThrYear, row.ThrMonth, row.GajiPokok,
			row.Premi, row.TJMasaKerja, row.LamaBekerja, row.ThrAmount, row.Pembulatan,
			row.TotalThr, row.NoAccount, row.Status, row.Catatan,
		})
	}
	writeXLSX(w, fmt.Sprintf("THR_%d_%s.xlsx", year, strings.ReplaceAll(wb.Code, " ", "_")), "THR", rows)
}

func timeNowYear() int { return time.Now().Year() }
