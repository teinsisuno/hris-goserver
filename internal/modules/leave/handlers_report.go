package leave

import (
	"fmt"
	"net/http"
	"strings"

	"hris/internal/httpx"
)

func (h *handler) buildRecapFromRequest(r *http.Request) (*RecapReport, error) {
	periodID, hasPeriod, valid := queryID(r, "leave_period_id")
	if !valid {
		return nil, fmt.Errorf("Periode cuti tidak valid.")
	}
	var period *LeavePeriod
	if hasPeriod {
		period = h.periods().Find(*periodID)
	} else {
		period = h.periods().Active()
	}
	if period == nil {
		return nil, fmt.Errorf("Tidak ada periode cuti aktif.")
	}

	filter := RecapFilter{
		PeriodID:  period.ID,
		Search:    strings.TrimSpace(httpx.Query(r, "search")),
		Category:  strings.TrimSpace(httpx.Query(r, "category")),
		StartDate: strings.TrimSpace(httpx.Query(r, "start_date")),
		EndDate:   strings.TrimSpace(httpx.Query(r, "end_date")),
	}
	workBaseID, hasWB, validWB := queryID(r, "work_base_id")
	if !validWB {
		return nil, fmt.Errorf("Work base tidak valid.")
	}
	if !hasWB {
		return nil, fmt.Errorf("Work base wajib dipilih untuk laporan cuti.")
	}
	if !recordExists(h.db(), "work_bases", *workBaseID) {
		return nil, fmt.Errorf("Work base tidak ditemukan.")
	}
	filter.WorkBaseID = workBaseID
	if deptID, has, valid := queryID(r, "department_id"); !valid {
		return nil, fmt.Errorf("Departemen tidak valid.")
	} else if has {
		if !recordExists(h.db(), "departments", *deptID) {
			return nil, fmt.Errorf("Departemen tidak ditemukan.")
		}
		filter.DepartmentID = deptID
	}
	return BuildRecapReport(h.db(), period, filter)
}

func (h *handler) recapReport(w http.ResponseWriter, r *http.Request) {
	report, err := h.buildRecapFromRequest(r)
	if err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": err.Error()})
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": report})
}

func (h *handler) recapReportExport(w http.ResponseWriter, r *http.Request) {
	report, err := h.buildRecapFromRequest(r)
	if err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": err.Error()})
		return
	}
	format := strings.ToLower(strings.TrimSpace(httpx.Query(r, "format")))
	if format == "" {
		format = "xlsx"
	}
	filename := "Rekap_Cuti_" + strings.ReplaceAll(report.Period.Name, " ", "_")
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`.csv"`)
		_ = writeRecapCSV(w, report)
		return
	}
	if format != "xlsx" {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{"message": "Format harus xlsx atau csv."})
		return
	}

	companyName := ""
	var company struct {
		Name *string `gorm:"column:name"`
	}
	if err := h.db().Table("companies").Select("name").Where("deleted_at IS NULL").Take(&company).Error; err == nil && company.Name != nil {
		companyName = *company.Name
	}
	workBaseName := ""
	if report.WorkBaseID != nil {
		var wb struct {
			Name string `gorm:"column:name"`
		}
		if err := h.db().Table("work_bases").Select("name").Where("id = ?", *report.WorkBaseID).Take(&wb).Error; err == nil {
			workBaseName = wb.Name
		}
	}
	transactions := h.recapTransactions(report)
	payload, err := buildRecapWorkbook(report, companyName, workBaseName, transactions)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat Excel: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}
