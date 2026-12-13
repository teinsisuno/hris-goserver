package employees

import (
	"fmt"
	"net/http"

	"hris/internal/domain"
	"hris/internal/httpx"
)

// periodCheckOptions returns the dropdown choices for the read-only period
// check page: active work bases and every pay period, newest first.
func (h *handler) periodCheckOptions(w http.ResponseWriter, r *http.Request) {
	var workBases []struct {
		ID   int64  `gorm:"column:id"`
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	h.deps.DB.Raw(`SELECT id, code, name FROM work_bases
		WHERE deleted_at IS NULL AND is_active = 1
		ORDER BY id`).Scan(&workBases)

	var periods []struct {
		ID    int64  `gorm:"column:id"`
		Name  string `gorm:"column:name"`
		Year  int    `gorm:"column:period_year"`
		Month int    `gorm:"column:period_month"`
		Start string `gorm:"column:start_date"`
		End   string `gorm:"column:end_date"`
	}
	h.deps.DB.Raw(`SELECT id, name, period_year, period_month,
		COALESCE(DATE_FORMAT(start_date,'%Y-%m-%d'),'') AS start_date,
		COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date
		FROM pay_periods
		WHERE deleted_at IS NULL
		ORDER BY start_date DESC, id DESC`).Scan(&periods)

	wbData := make([]httpx.H, 0, len(workBases))
	for _, wb := range workBases {
		wbData = append(wbData, httpx.H{
			"id":   wb.ID,
			"code": wb.Code,
			"name": wb.Name,
		})
	}

	pData := make([]httpx.H, 0, len(periods))
	for _, p := range periods {
		pData = append(pData, httpx.H{
			"id":          p.ID,
			"name":        p.Name,
			"period_code": fmt.Sprintf("PAY-%d-%02d", p.Year, p.Month),
			"start_date":  p.Start,
			"end_date":    p.End,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"work_bases": wbData,
		"periods":    pData,
	}})
}

// periodCheck is the read-only comparison endpoint behind the period-check
// page: canonical active employees from employee_work_histories plus the
// "Karyawan Periode" membership rows for the same period and work base.
func (h *handler) periodCheck(w http.ResponseWriter, r *http.Request) {
	workBaseID := parseInt(r.URL.Query().Get("work_base_id"))
	payPeriodID := parseInt(r.URL.Query().Get("pay_period_id"))

	errs := fieldErrors{}
	if workBaseID <= 0 {
		errs.add("work_base_id", "The work base id field is required.")
	} else if !h.exists("work_bases", workBaseID) {
		errs.add("work_base_id", "The selected work base id is invalid.")
	}
	var start, end string
	if payPeriodID <= 0 {
		errs.add("pay_period_id", "The pay period id field is required.")
	} else {
		var ok bool
		start, end, ok = h.payPeriodRange(payPeriodID)
		if !ok {
			errs.add("pay_period_id", "The selected pay period id is invalid.")
		}
	}
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	var wb workBaseRow
	h.deps.DB.Table("work_bases").Select("id, code, name, is_primary").
		Where("id = ? AND deleted_at IS NULL", workBaseID).Scan(&wb)

	var p struct {
		ID    int64  `gorm:"column:id"`
		Name  string `gorm:"column:name"`
		Year  int    `gorm:"column:period_year"`
		Month int    `gorm:"column:period_month"`
	}
	h.deps.DB.Raw(`SELECT id, name, period_year, period_month FROM pay_periods
		WHERE id = ? AND deleted_at IS NULL`, payPeriodID).Scan(&p)

	active, err := domain.ActiveEmployeesInPeriod(h.deps.DB, start, end, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat karyawan aktif periode.")
		return
	}
	members, err := domain.PeriodMembersForWorkBase(h.deps.DB, payPeriodID, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat Karyawan Periode.")
		return
	}

	k := loadAllKonstanta(h.deps.DB)
	activeData := make([]httpx.H, 0, len(active))
	for _, row := range active {
		activeData = append(activeData, httpx.H{
			"employee_id":         row.EmployeeID,
			"employee_code":       row.EmployeeCode,
			"nip":                 nullString(row.NIP),
			"name":                row.Name,
			"contract_type":       nullString(row.ContractType),
			"contract_type_label": k.contract.labelFor(row.ContractType.String),
			"start_date":          nullString(row.StartDate),
			"end_date":            nullString(row.EndDate),
			"tenure_start_date":   nullString(row.TenureStartDate),
			"work_base_id":        nullInt(row.WorkBaseID),
		})
	}
	memberData := make([]httpx.H, 0, len(members))
	for _, row := range members {
		memberData = append(memberData, httpx.H{
			"employee_id":   row.EmployeeID,
			"employee_code": row.EmployeeCode,
			"nip":           nullString(row.NIP),
			"name":          row.Name,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"period": httpx.H{
			"id":          p.ID,
			"name":        p.Name,
			"period_code": fmt.Sprintf("PAY-%d-%02d", p.Year, p.Month),
			"start_date":  start,
			"end_date":    end,
		},
		"work_base": httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name},
		"active":    activeData,
		"members":   memberData,
	}})
}
