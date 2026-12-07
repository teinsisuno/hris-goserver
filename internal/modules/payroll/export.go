package payroll

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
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

	header := []any{"NIP", "Nama", "Group", "Gaji Pokok", "Premi", "Tj Masa Kerja", "Tunjangan",
		"Hari Kerja", "Gaji", "Upah Lembur", "Premi Hadir", "Revisi", "Gaji Kotor",
		"BPJS TK", "BPJS KS", "BPJS Pen", "PPh", "Kasbon", "Potongan Lain", "PBLT", "Gaji Bersih", "Status"}
	rows := [][]any{header}

	records, err := payrollread.NewReadService(h.deps.DB).Records(p.ID, workBaseID, memberIDs)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data payroll.")
		return
	}
	if len(records) > 0 {
		status := "generated"
		for _, rec := range records {
			if rec.Status == "locked" {
				status = "locked"
				break
			}
			if rec.Status == "draft" {
				status = "draft"
			}
		}
		for _, empID := range memberIDs {
			rec, ok := records[empID]
			if !ok {
				continue
			}
			info := infos[empID]
			if p.IsSplit && segment != nil && rec.Segment != *segment {
				continue
			}
			rows = append(rows, []any{
				employeeCodeOf(info), infoName(info), groups[rec.EmployeeID],
				rec.GajiPokok, rec.Premi, rec.TJMasaKerja, rec.Tunjangan, rec.HariKerja,
				rec.Gaji, rec.UpahLembur, rec.PremiHadir, rec.Revisi, rec.GajiKotor,
				rec.BpjsTK, rec.BpjsKs, rec.BpjsPen, rec.PPh, rec.Cashbon, rec.PotonganLain,
				rec.Pblt, rec.GajiBersih, status,
			})
		}
	} else {
		computed, err := h.computeOnTheFly(p, segment, workBaseID)
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung payroll: "+err.Error())
			return
		}
		for _, row := range computed {
			info := infos[row.EmpID]
			rows = append(rows, []any{
				employeeCodeOf(info), infoName(info), groups[row.EmpID],
				row.GajiPokok, row.Premi, row.TJMasaKerja, row.Tunjangan, row.HariKerja,
				row.Gaji, row.UpahLembur, row.PremiHadir, row.Revisi, row.GajiKotor,
				row.BpjsTk, row.BpjsKs, row.BpjsPen, row.Pph, row.Cashbon, row.PotonganLain,
				row.Pblt, row.GajiBersih, "estimasi",
			})
		}
	}

	filename := fmt.Sprintf("Payroll_%s_%s.xlsx", strings.ReplaceAll(p.Name, " ", "_"), strconv.FormatInt(workBaseID, 10))
	writeXLSX(w, filename, "Payroll", rows)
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
