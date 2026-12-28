package reports

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"hris/internal/httpx"
	employeesmodule "hris/internal/modules/employees"
	"hris/internal/modules/pph/readservice"
)

func (h *handler) rekapPphKompensasi(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap PPh & kompensasi")
	if !ok {
		return
	}
	out, err := h.buildRekapPph(f)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data PPh.")
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *handler) buildRekapPph(f *filters) (httpx.H, error) {
	p := f.Period
	startDate := p.StartDate
	endDate := p.EndDate

	employees := h.loadEmployees(p, f.WorkBaseID)
	ids := employeeIDs(employees)
	payRecords := h.svc.loadPayRecords(f.PeriodID, ids)
	bpjs := h.loadBpjs(f.PeriodID, ids)
	overtimeSums := h.loadOvertimeSums(f.PeriodID, ids)
	pphByEmployee, err := h.loadPph(f.PeriodID, f.WorkBaseID, ids)
	if err != nil {
		return httpx.H{}, err
	}
	rules := h.groupRules()
	masters := h.groupMasters()

	byGroup := map[string][]httpx.H{}
	groupOfEmployee := map[int64]string{}
	catalog := map[string]*groupBucket{}
	pphData := []httpx.H{}
	totals := httpx.H{"count": 0, "total_gaji": 0.0, "um": 0.0, "bpjs_tk": 0.0, "bpjs_ks": 0.0, "pph": 0.0}

	for i := range employees {
		emp := &employees[i]
		code := groupItemCode(emp)
		if !selectedFilter(f.GroupCodes, code) {
			continue
		}
		rule := ruleForCode(code, rules)
		pr, hasPay := payRecords[emp.ID]
		totalGaji := 0.0
		if hasPay {
			totalGaji = pr.GajiKotor
		}

		bp := bpjs[emp.ID]
		bpjsTk, bpjsKs := 0.0, 0.0
		if bp.Found {
			bpjsTk = bp.EmployerJKK + bp.EmployerJKM
			bpjsKs = bp.EmployerKesehatan
		}

		ov := overtimeSums[emp.ID]
		um := 0.0
		switch {
		case rule == ruleJKT || rule == ruleALLIN || rule == ruleTKN:
			um = ov.Nominal
		case rule == ruleSPR:
			um = ov.Insentif
		}

		nik := emp.NIK
		if nik == "" {
			nik = "-"
		}
		nikTku := "-"
		if nik != "-" {
			nikTku = nik + "000000"
		}
		gender := "-"
		if emp.Gender == "L" || emp.Gender == "P" {
			gender = emp.Gender
		}
		status := emp.PTKP
		if status == "" {
			status = "-"
		}
		var groupCode any
		if emp.GroupCode != "" {
			groupCode = emp.GroupCode
		}

		row := httpx.H{
			"id":           emp.ID,
			"name":         emp.Name,
			"nik":          nik,
			"nik_tku":      nikTku,
			"gender":       gender,
			"status_label": status,
			"group_code":   groupCode,
			"total_gaji":   round2(totalGaji),
			"um":           round2(um),
			"bpjs_tk":      round2(bpjsTk),
			"bpjs_ks":      round2(bpjsKs),
			"pph":          round2(pphByEmployee[emp.ID]),
		}

		pphData = append(pphData, row)
		byGroup[code] = append(byGroup[code], row)
		groupOfEmployee[emp.ID] = code

		totals["count"] = totals["count"].(int) + 1
		for _, key := range []string{"total_gaji", "um", "bpjs_tk", "bpjs_ks", "pph"} {
			totals[key] = totals[key].(float64) + num(row[key])
		}

		ensureCatalog(catalog, masters, code)
		catalog[code].Count++
	}

	buckets := orderedCatalog(catalog)
	plans := buildSectionPlans(h.reportSections("rekap-pph-kompensasi"), buckets)
	sections := make([]httpx.H, 0, len(plans))
	groups := make([]httpx.H, 0, len(buckets))
	for _, g := range buckets {
		groups = append(groups, httpx.H{"code": g.Code, "name": g.Name, "label": g.Label, "count": g.Count})
	}
	for _, plan := range plans {
		rows := make([]httpx.H, 0)
		for _, bucket := range plan.Buckets {
			rows = append(rows, byGroup[bucket.Code]...)
		}
		if len(rows) == 0 {
			continue
		}
		sort.SliceStable(rows, func(a, b int) bool { return rows[a]["name"].(string) < rows[b]["name"].(string) })
		sectionTotals := httpx.H{"count": len(rows), "total_gaji": 0.0, "um": 0.0, "bpjs_tk": 0.0, "bpjs_ks": 0.0, "pph": 0.0}
		for _, row := range rows {
			for _, key := range []string{"total_gaji", "um", "bpjs_tk", "bpjs_ks", "pph"} {
				sectionTotals[key] = sectionTotals[key].(float64) + num(row[key])
			}
		}
		sections = append(sections, httpx.H{
			"key":    plan.Key,
			"label":  plan.Label,
			"data":   rows,
			"totals": sectionTotals,
		})
	}

	for _, key := range []string{"total_gaji", "um", "bpjs_tk", "bpjs_ks", "pph"} {
		totals[key] = round2(totals[key].(float64))
	}

	sort.SliceStable(pphData, func(a, b int) bool { return pphData[a]["name"].(string) < pphData[b]["name"].(string) })

	kompensasi, kompensasiGroups := h.loadKompensasi(p, startDate, groupOfEmployee, employees)
	if len(f.CompGroups) > 0 {
		filtered := make([]httpx.H, 0, len(kompensasi))
		for _, row := range kompensasi {
			group, _ := row["comp_group"].(string)
			if compGroupSelected(f.CompGroups, group) {
				filtered = append(filtered, row)
			}
		}
		kompensasi = filtered
	}
	return httpx.H{
		"period":             h.periodPayload(p),
		"work_base":          h.workBasePayload(f.WorkBase),
		"groups":             groups,
		"sections":           sections,
		"pph":                pphData,
		"kompensasi":         kompensasi,
		"kompensasi_groups":  kompensasiGroups,
		"totals":             totals,
		"period_name":        p.Name,
		"date_start":         startDate,
		"date_end":           endDate,
	}, nil
}

func (h *handler) loadPph(periodID, workBaseID int64, employeeIDs []int64) (map[int64]float64, error) {
	out := map[int64]float64{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	rows, err := readservice.NewReadService(h.d.DB).
		ForPeriod(periodID, workBaseID, employeeIDs)
	if err != nil {
		return nil, err
	}
	for id, row := range rows {
		out[id] = row.PPhAmount
	}
	return out, nil
}

func (h *handler) loadKompensasi(p *period, startDate string, groupOf map[int64]string, employees []employeeInfo) ([]httpx.H, []httpx.H) {
	end, err := time.Parse("2006-01-02", p.EndDate)
	if err != nil {
		return []httpx.H{}, []httpx.H{}
	}
	windowEnd := time.Date(end.Year(), end.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")

	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}
	rows, err := employeesmodule.NewReadService(h.d.DB).Compensations(ids, startDate, windowEnd)
	if err != nil {
		return []httpx.H{}, []httpx.H{}
	}

	infoByID := map[int64]*employeeInfo{}
	for i := range employees {
		infoByID[employees[i].ID] = &employees[i]
	}

	out := []httpx.H{}
	for _, r := range rows {
		code, member := groupOf[r.EmployeeID]
		if !member {
			continue // employee is not in the selected Karyawan Periode / groups
		}
		emp := infoByID[r.EmployeeID]
		if emp == nil {
			continue
		}
		nik := emp.NIK
		if nik == "" {
			nik = "-"
		}
		nikTku := "-"
		if nik != "-" {
			nikTku = nik + "000000"
		}
		gender := "-"
		if emp.Gender == "L" || emp.Gender == "P" {
			gender = emp.Gender
		}
		status := emp.PTKP
		if status == "" {
			status = "-"
		}
		var groupCode any
		if code != "" && code != ungrouped {
			groupCode = code
		}
		out = append(out, httpx.H{
			"id":               int64String(emp.ID) + "-" + r.PaidAt + "-" + r.CompGroup,
			"employee_id":      emp.ID,
			"name":             emp.Name,
			"nik":              nik,
			"nik_tku":          nikTku,
			"gender":           gender,
			"status_label":     status,
			"group_code":       groupCode,
			"comp_group":       r.CompGroup,
			"paid_at":          r.PaidAt,
			"total_kompensasi": round2(r.Total),
		})
	}

	sort.SliceStable(out, func(a, b int) bool {
		da, _ := out[a]["paid_at"].(string)
		db, _ := out[b]["paid_at"].(string)
		if da != db {
			return da < db
		}
		ga, _ := out[a]["comp_group"].(string)
		gb, _ := out[b]["comp_group"].(string)
		if ga != gb {
			return ga < gb
		}
		return out[a]["name"].(string) < out[b]["name"].(string)
	})

	// Payment groups (comp_group) available across the whole window, so the
	// page keeps every option even while a subset is displayed.
	type groupAgg struct {
		count int
		total float64
	}
	byGroup := map[string]*groupAgg{}
	for _, row := range out {
		name, _ := row["comp_group"].(string)
		agg := byGroup[name]
		if agg == nil {
			agg = &groupAgg{}
			byGroup[name] = agg
		}
		agg.count++
		agg.total += num(row["total_kompensasi"])
	}
	names := make([]string, 0, len(byGroup))
	for name := range byGroup {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i] == "" {
			return false
		}
		if names[j] == "" {
			return true
		}
		return names[i] < names[j]
	})
	groups := make([]httpx.H, 0, len(names))
	for _, name := range names {
		agg := byGroup[name]
		label := name
		if label == "" {
			label = "Tanpa Kelompok"
		}
		groups = append(groups, httpx.H{
			"name":  name,
			"label": label,
			"count": agg.count,
			"total": round2(agg.total),
		})
	}
	return out, groups
}

func int64String(v int64) string {
	return strconvFormatInt(v)
}

func (h *handler) rekapPphKompensasiGroups(w http.ResponseWriter, r *http.Request) {
	h.rekapGajiGroups(w, r)
}

func (h *handler) exportRekapPph(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap PPh & kompensasi")
	if !ok {
		return
	}
	out, err := h.buildRekapPph(f)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data PPh.")
		return
	}
	rows, _ := out["pph"].([]httpx.H)
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data PPh untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Rekap_PPH_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeRekapPphWorkbook(w, rows, f.Period.Name, f.Period.StartDate, f.Period.EndDate, filename)
}

func (h *handler) exportRekapKompensasi(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap PPh & kompensasi")
	if !ok {
		return
	}
	out, err := h.buildRekapPph(f)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data PPh.")
		return
	}
	rows, _ := out["kompensasi"].([]httpx.H)

	paidDates := r.URL.Query().Get("paid_dates")
	if paidDates != "" {
		allowed := map[string]bool{}
		for _, part := range strings.Split(paidDates, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				allowed[part] = true
			}
		}
		if len(allowed) > 0 {
			filtered := make([]httpx.H, 0, len(rows))
			for _, row := range rows {
				if date, _ := row["paid_at"].(string); allowed[date] {
					filtered = append(filtered, row)
				}
			}
			rows = filtered
		}
	}

	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data kompensasi untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Rekap_Kompensasi_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeRekapKompensasiWorkbook(w, rows, f.Period.Name, f.Period.StartDate, f.Period.EndDate, filename)
}
