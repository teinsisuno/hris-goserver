package reports

import (
	"net/http"

	"hris/internal/httpx"
	leavemodule "hris/internal/modules/leave"
	orgmodule "hris/internal/modules/org"
	payrollread "hris/internal/modules/payroll/readservice"
)

// reportOptions returns the dropdown data report pages need. It is guarded by
// report scopes, so a report-only user no longer needs Payroll/Leave/Org view
// permissions just to open a period or work base filter.
func (h *handler) reportOptions(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")

	out := httpx.H{}

	// Work bases are always needed: every payroll-based report is per book.
	if workBases, err := orgmodule.NewReadService(h.d.DB).ActiveWorkBases(); err == nil {
		list := make([]httpx.H, 0, len(workBases))
		for _, wb := range workBases {
			list = append(list, httpx.H{"id": wb.ID, "code": wb.Code, "name": wb.Name})
		}
		out["work_bases"] = list
	} else {
		out["work_bases"] = []httpx.H{}
	}

	if scope == "" || scope == "payroll" {
		periods, err := payrollread.NewReadService(h.d.DB).Periods()
		if err == nil {
			list := make([]httpx.H, 0, len(periods))
			for _, period := range periods {
				list = append(list, httpx.H{
					"id":         period.ID,
					"name":       period.Name,
					"start_date": period.StartDate,
					"end_date":   period.EndDate,
					"is_split":   period.IsSplit,
					"status":     period.Status,
				})
			}
			out["payroll_periods"] = list
		} else {
			out["payroll_periods"] = []httpx.H{}
		}
	}

	if scope == "" || scope == "leave" {
		periods, err := leavemodule.NewReadService(h.d.DB).Periods()
		if err == nil {
			list := make([]httpx.H, 0, len(periods))
			for _, period := range periods {
				list = append(list, httpx.H{
					"id":         period.ID,
					"name":       period.Name,
					"start_date": period.StartDate.Str(),
					"end_date":   period.EndDate.Str(),
					"status":     period.Status,
				})
			}
			out["leave_periods"] = list
		} else {
			out["leave_periods"] = []httpx.H{}
		}
	}

	out["groups"] = h.groupOptions()
	httpx.JSON(w, http.StatusOK, out)
}
