package reports

import (
	"net/http"
	"strings"
	"time"

	"hris/internal/httpx"
)

func (h *handler) bpjsReport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan BPJS")
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, h.buildBpjs(f))
}

func (h *handler) buildBpjs(f *filters) httpx.H {
	p := f.Period
	employees := h.loadEmployees(p, f.WorkBaseID)
	ids := employeeIDs(employees)
	bpjs := h.loadBpjs(f.PeriodID, ids)
	masters := h.groupMasters()

	byGroup := map[string][]httpx.H{}
	catalog := map[string]*groupBucket{}
	summary := httpx.H{
		"members":        0,
		"computed":       0,
		"not_computed":   0,
		"employer_total": 0.0,
		"employee_total": 0.0,
		"grand_total":    0.0,
	}

	for i := range employees {
		emp := &employees[i]
		code := groupItemCode(emp)
		if !selectedFilter(f.GroupCodes, code) {
			continue
		}
		bp := bpjs[emp.ID]

		gajiPokok := bp.BaseSalary - bp.TJMK - bp.Tunjangan
		if gajiPokok < 0 {
			gajiPokok = 0
		}

		joinDate := emp.TenureStart
		if joinDate == "" {
			joinDate = emp.WHStart
		}
		joinYear := "-"
		masaKerja := 0
		if joinDate != "" {
			if t, err := time.Parse("2006-01-02", joinDate); err == nil {
				joinYear = t.Format("2006")
				if end, err := time.Parse("2006-01-02", p.EndDate); err == nil {
					masaKerja = diffMonths(t, end)
				}
			}
		}

		employerJht := bp.EmployerJHT
		employerJkk := bp.EmployerJKK
		employerJkm := bp.EmployerJKM
		employerKes := bp.EmployerKesehatan
		employerJp := bp.EmployerJP
		employeeJht := bp.EmployeeJHT
		employeeKes := bp.EmployeeKesehatan
		employeeJp := bp.EmployeeJP

		totalTk := employerJht + employerJkk + employerJkm + employerJp + employeeJht + employeeJp
		totalKes := employerKes + employeeKes

		kpjTk := emp.KPJtk
		if kpjTk == "" {
			kpjTk = "-"
		}
		kpjKs := emp.KPJks
		if kpjKs == "" {
			kpjKs = "-"
		}
		nip := emp.NIP
		var groupCode any
		if emp.GroupCode != "" {
			groupCode = emp.GroupCode
		}

		row := httpx.H{
			"employee_id":        emp.ID,
			"name":               emp.Name,
			"nip":                nip,
			"employee_code":      emp.EmployeeCode,
			"group_code":         groupCode,
			"join_year":          joinYear,
			"masa_kerja":         masaKerja,
			"gaji_pokok":         round2(gajiPokok),
			"tj_masa_kerja":      round2(bp.TJMK),
			"tunjangan":          round2(bp.Tunjangan),
			"bpjs_base_salary":   round2(bp.BaseSalary),
			"kpj_tk":             kpjTk,
			"kpj_ks":             kpjKs,
			"employer_jht":       round2(employerJht),
			"employer_jkk":       round2(employerJkk),
			"employer_jkm":       round2(employerJkm),
			"employer_jp":        round2(employerJp),
			"employer_kesehatan": round2(employerKes),
			"employee_jht":       round2(employeeJht),
			"employee_jp":        round2(employeeJp),
			"employee_kesehatan": round2(employeeKes),
			"total_bpjs_tk":      round2(totalTk),
			"total_bpjs_kes":     round2(totalKes),
			"grand_total":        round2(totalTk + totalKes),
			"computed":           bp.Found && bp.BaseSalary > 0,
		}
		byGroup[code] = append(byGroup[code], row)
		ensureCatalog(catalog, masters, code)
		catalog[code].Count++

		summary["members"] = summary["members"].(int) + 1
		if bp.Found && bp.BaseSalary > 0 {
			summary["computed"] = summary["computed"].(int) + 1
		} else {
			summary["not_computed"] = summary["not_computed"].(int) + 1
		}
		summary["employer_total"] = summary["employer_total"].(float64) + employerJht + employerJkk + employerJkm + employerJp + employerKes
		summary["employee_total"] = summary["employee_total"].(float64) + employeeJht + employeeJp + employeeKes
		summary["grand_total"] = summary["grand_total"].(float64) + totalTk + totalKes
	}

	for _, key := range []string{"employer_total", "employee_total", "grand_total"} {
		summary[key] = round2(summary[key].(float64))
	}

	buckets := orderedCatalog(catalog)
	sections := make([]httpx.H, 0, len(buckets))
	groups := make([]httpx.H, 0, len(buckets))
	for i, g := range buckets {
		groups = append(groups, httpx.H{"code": g.Code, "name": g.Name, "label": g.Label, "count": g.Count})
		rows := byGroup[g.Code]
		if len(rows) == 0 {
			continue
		}
		sections = append(sections, httpx.H{
			"key":    g.Code,
			"label":  sectionLetter(i) + ". " + strings.ToUpper(g.Label),
			"data":   rows,
			"totals": bpjsTotals(rows),
		})
	}

	return httpx.H{
		"period":    h.periodPayload(p),
		"work_base": h.workBasePayload(f.WorkBase),
		"groups":    groups,
		"sections":  sections,
		"summary":   summary,
		"config":    h.bpjsConfigPayload(p.EndDate),
	}
}

func (h *handler) bpjsConfigPayload(periodEnd string) any {
	type row struct {
		ID                int64   `gorm:"column:id"`
		EffectiveDate     *string `gorm:"column:effective_date"`
		JhtEmployer       float64 `gorm:"column:jht_employer"`
		JhtEmployee       float64 `gorm:"column:jht_employee"`
		Jkk               float64 `gorm:"column:jkk"`
		Jkm               float64 `gorm:"column:jkm"`
		JpEmployer        float64 `gorm:"column:jp_employer"`
		JpEmployee        float64 `gorm:"column:jp_employee"`
		KesehatanEmployer float64 `gorm:"column:kesehatan_employer"`
		KesehatanEmployee float64 `gorm:"column:kesehatan_employee"`
		MaxWageCap        float64 `gorm:"column:max_wage_cap"`
		Description       *string `gorm:"column:description"`
	}
	var cfg row
	err := h.d.DB.Raw(`SELECT id, DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective_date,
			jht_employer, jht_employee, jkk, jkm, jp_employer, jp_employee,
			kesehatan_employer, kesehatan_employee, max_wage_cap, description
		FROM bpjs_configs
		WHERE deleted_at IS NULL AND is_active = 1 AND effective_date <= ?
		ORDER BY effective_date DESC, id DESC LIMIT 1`, periodEnd).Take(&cfg).Error
	if err != nil {
		return nil
	}
	return httpx.H{
		"id":                 cfg.ID,
		"effective_date":     cfg.EffectiveDate,
		"jht_employer":       cfg.JhtEmployer,
		"jht_employee":       cfg.JhtEmployee,
		"jkk":                cfg.Jkk,
		"jkm":                cfg.Jkm,
		"jp_employer":        cfg.JpEmployer,
		"jp_employee":        cfg.JpEmployee,
		"kesehatan_employer": cfg.KesehatanEmployer,
		"kesehatan_employee": cfg.KesehatanEmployee,
		"max_wage_cap":       cfg.MaxWageCap,
		"description":        cfg.Description,
	}
}

func bpjsTotals(rows []httpx.H) httpx.H {
	keys := []string{
		"employer_jht", "employer_jkk", "employer_jkm", "employer_jp", "employer_kesehatan",
		"employee_jht", "employee_jp", "employee_kesehatan",
		"total_bpjs_tk", "total_bpjs_kes", "grand_total", "bpjs_base_salary",
	}
	totals := httpx.H{"count": len(rows)}
	for _, key := range keys {
		sum := 0.0
		for _, row := range rows {
			sum += num(row[key])
		}
		totals[key] = round2(sum)
	}
	return totals
}

func (h *handler) exportBpjsReport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan BPJS")
	if !ok {
		return
	}
	out := h.buildBpjs(f)
	sections, _ := out["sections"].([]httpx.H)
	if len(sections) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Belum ada iuran BPJS untuk diekspor pada periode & buku ini.")
		return
	}

	// Flatten AFTER the group filter so the export honours `group_codes[]`
	// (the previous implementation exported every group).
	rows := []httpx.H{}
	for _, section := range sections {
		groupLabel, _ := section["label"].(string)
		data, _ := section["data"].([]httpx.H)
		for _, row := range data {
			copied := httpx.H{"section": groupLabel}
			for k, v := range row {
				copied[k] = v
			}
			rows = append(rows, copied)
		}
	}
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Iuran BPJS periode ini belum dihitung. Klik Generate Iuran di halaman Iuran BPJS.")
		return
	}

	filename := "Laporan_BPJS_" + f.WorkBase.Code + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeBpjsWorkbook(w, rows, f.Period.Name, filename)
}
