package reports

import (
	"net/http"
	"strings"

	"hris/internal/httpx"
)

type bpjsRow struct {
	EmployerJKK       float64
	EmployerJKM       float64
	EmployerKesehatan float64
	BaseSalary        float64
	TJMK              float64
	Tunjangan         float64
	EmployerJHT       float64
	EmployerJP        float64
	EmployeeJHT       float64
	EmployeeJP        float64
	EmployeeKesehatan float64
	Found             bool
}

func (h *handler) loadBpjs(periodID int64, employeeIDs []int64) map[int64]bpjsRow {
	out := map[int64]bpjsRow{}
	if len(employeeIDs) == 0 {
		return out
	}
	type row struct {
		EmployeeID        int64   `gorm:"column:employee_id"`
		EmployerJHT       float64 `gorm:"column:employer_jht"`
		EmployerJKK       float64 `gorm:"column:employer_jkk"`
		EmployerJKM       float64 `gorm:"column:employer_jkm"`
		EmployerKesehatan float64 `gorm:"column:employer_kesehatan"`
		EmployerJP        float64 `gorm:"column:employer_jp"`
		EmployeeJHT       float64 `gorm:"column:employee_jht"`
		EmployeeJP        float64 `gorm:"column:employee_jp"`
		EmployeeKesehatan float64 `gorm:"column:employee_kesehatan"`
		BaseSalary        float64 `gorm:"column:bpjs_base_salary"`
		TJMK              float64 `gorm:"column:tj_masa_kerja"`
		Tunjangan         float64 `gorm:"column:tunjangan"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT employee_id, employer_jht, employer_jkk, employer_jkm,
			employer_kesehatan, employer_jp, employee_jht, employee_jp,
			employee_kesehatan, bpjs_base_salary, tj_masa_kerja, tunjangan
		FROM employee_bpjs
		WHERE deleted_at IS NULL AND pay_period_id = ? AND employee_id IN ?`,
		periodID, employeeIDs).Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = bpjsRow{
			EmployerJHT: r.EmployerJHT, EmployerJKK: r.EmployerJKK, EmployerJKM: r.EmployerJKM,
			EmployerKesehatan: r.EmployerKesehatan, EmployerJP: r.EmployerJP,
			EmployeeJHT: r.EmployeeJHT, EmployeeJP: r.EmployeeJP,
			EmployeeKesehatan: r.EmployeeKesehatan, BaseSalary: r.BaseSalary,
			TJMK: r.TJMK, Tunjangan: r.Tunjangan, Found: true,
		}
	}
	return out
}

func (h *handler) rekapGaji(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap gaji")
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, h.buildRekapGaji(f))
}

func (h *handler) buildRekapGaji(f *filters) httpx.H {
	employees := h.loadEmployees(f.Period, f.WorkBaseID)
	ids := employeeIDs(employees)
	bpjs := h.loadBpjs(f.PeriodID, ids)
	payRecords := h.svc.loadPayRecords(f.PeriodID, ids)
	overtimeSums := h.loadOvertimeSums(f.PeriodID, ids)
	rules := h.groupRules()
	masters := h.groupMasters()

	byGroup := map[string][]httpx.H{}
	catalog := map[string]*groupBucket{}
	flat := []httpx.H{}
	withoutPay := 0

	for i := range employees {
		emp := &employees[i]
		code := groupItemCode(emp)
		if !selectedFilter(f.GroupCodes, code) {
			continue
		}
		rule := ruleForCode(code, rules)
		_, hasPay := payRecords[emp.ID]
		gaji := 0.0
		if hasPay {
			gaji = h.payRecordGajiKotor(f.PeriodID, emp.ID)
		} else {
			withoutPay++
		}

		bp := bpjs[emp.ID]
		bpjsTk, bpjsKs := 0.0, 0.0
		if bp.Found {
			bpjsTk = bp.EmployerJKK + bp.EmployerJKM
			bpjsKs = bp.EmployerKesehatan
		}

		ov := overtimeSums[emp.ID]
		uangMakan := 0.0
		switch {
		case rule == ruleJKT || rule == ruleALLIN || rule == ruleTKN:
			uangMakan = ov.Nominal
		case rule == ruleSPR:
			uangMakan = ov.Insentif
		}

		gender := "-"
		if emp.Gender == "L" || emp.Gender == "P" {
			gender = emp.Gender
		}
		statusLabel := emp.PTKP
		if statusLabel == "" {
			statusLabel = "-"
		}
		accountNo := emp.BankAccount
		if accountNo == "" {
			accountNo = "-"
		}
		department := emp.Department
		if department == "" {
			department = "-"
		}
		position := emp.Position
		if position == "" {
			position = "-"
		}
		groups := []string{}
		var groupCode any
		if emp.GroupCode != "" {
			groups = []string{emp.GroupCode}
			groupCode = emp.GroupCode
		}

		row := httpx.H{
			"id":             emp.ID,
			"name":           emp.Name,
			"account_no":     accountNo,
			"status_label":   statusLabel,
			"gender":         gender,
			"gaji":           round2(gaji),
			"total_gaji":     round2(gaji + uangMakan),
			"bpjs_tk":        round2(bpjsTk),
			"bpjs_ks":        round2(bpjsKs),
			"uang_makan":     round2(uangMakan),
			"groups":         groups,
			"group_code":     groupCode,
			"department":     department,
			"position":       position,
			"has_pay_record": hasPay,
		}
		byGroup[code] = append(byGroup[code], row)
		flat = append(flat, row)
		ensureCatalog(catalog, masters, code)
		catalog[code].Count++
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
			"totals": rekapGajiTotals(rows),
		})
	}

	return httpx.H{
		"period":    h.periodPayload(f.Period),
		"work_base": h.workBasePayload(f.WorkBase),
		"groups":    groups,
		"sections":  sections,
		"data":      flat,
		"totals":    rekapGajiTotals(flat),
		"summary": httpx.H{
			"members":            len(flat),
			"without_pay_record": withoutPay,
		},
	}
}

func (h *handler) payRecordGajiKotor(periodID, employeeID int64) float64 {
	var v float64
	h.d.DB.Raw(`SELECT COALESCE(gaji_kotor,0) FROM pay_records
		WHERE deleted_at IS NULL AND pay_period_id = ? AND employee_id = ? LIMIT 1`,
		periodID, employeeID).Scan(&v)
	return v
}

type overtimeSum struct {
	Nominal  float64
	Insentif float64
}

func (h *handler) loadOvertimeSums(periodID int64, employeeIDs []int64) map[int64]overtimeSum {
	out := map[int64]overtimeSum{}
	if len(employeeIDs) == 0 {
		return out
	}
	type row struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Nominal    float64 `gorm:"column:total_nominal"`
		Insentif   float64 `gorm:"column:total_insentif"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT employee_id,
			COALESCE(SUM(nominal),0) AS total_nominal,
			COALESCE(SUM(insentif),0) AS total_insentif
		FROM employee_overtime
		WHERE deleted_at IS NULL AND pay_periode_id = ? AND employee_id IN ?
		GROUP BY employee_id`, periodID, employeeIDs).Scan(&rows)
	for _, r := range rows {
		out[r.EmployeeID] = overtimeSum{Nominal: r.Nominal, Insentif: r.Insentif}
	}
	return out
}

func rekapGajiTotals(rows []httpx.H) httpx.H {
	gaji, totalGaji, bpjsTk, bpjsKs, uang := 0.0, 0.0, 0.0, 0.0, 0.0
	for _, row := range rows {
		gaji += num(row["gaji"])
		totalGaji += num(row["total_gaji"])
		bpjsTk += num(row["bpjs_tk"])
		bpjsKs += num(row["bpjs_ks"])
		uang += num(row["uang_makan"])
	}
	return httpx.H{
		"count":      len(rows),
		"gaji":       round2(gaji),
		"total_gaji": round2(totalGaji),
		"bpjs_tk":    round2(bpjsTk),
		"bpjs_ks":    round2(bpjsKs),
		"uang_makan": round2(uang),
	}
}

func (h *handler) rekapGajiGroups(w http.ResponseWriter, r *http.Request) {
	out := []httpx.H{}
	for _, m := range h.activeGroupMasters() {
		out = append(out, httpx.H{"code": m.Code, "name": m.Name})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) activeGroupMasters() []groupMaster {
	type row struct {
		ID   int64  `gorm:"column:id"`
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	var rows []row
	h.d.DB.Raw(`SELECT id, code, name FROM employee_group_masters
		WHERE group_label = 'MANAJEMEN GAJI' AND is_active = 1 ORDER BY id ASC`).Scan(&rows)
	out := make([]groupMaster, 0, len(rows))
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.Code] {
			continue
		}
		seen[r.Code] = true
		out = append(out, groupMaster{Code: r.Code, Name: r.Name, Order: r.ID})
	}
	return out
}

func (h *handler) exportRekapGaji(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap gaji")
	if !ok {
		return
	}
	out := h.buildRekapGaji(f)
	rows, _ := out["data"].([]httpx.H)
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data rekap gaji untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Rekap_Gaji_" + f.WorkBase.Code + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeRekapGajiWorkbook(w, rows, f.Period.Name, f.Period.StartDate, filename)
}

// ───────────────────────── shared catalog helpers ─────────────────────────

func employeeIDs(employees []employeeInfo) []int64 {
	out := make([]int64, 0, len(employees))
	for i := range employees {
		out = append(out, employees[i].ID)
	}
	return out
}

func ensureCatalog(catalog map[string]*groupBucket, masters map[string]groupMaster, code string) {
	if _, ok := catalog[code]; ok {
		return
	}
	b := &groupBucket{Code: code, Name: code, Label: code, Order: 1<<62 - 2}
	if code == ungrouped {
		b.Name = "TANPA GROUP KARYAWAN"
		b.Label = "Tanpa Group Karyawan"
		b.Order = 1<<62 - 1
	} else if m, ok := masters[code]; ok {
		b.Label = m.Name
		b.Order = m.Order
	}
	catalog[code] = b
}

func orderedCatalog(catalog map[string]*groupBucket) []groupBucket {
	out := make([]groupBucket, 0, len(catalog))
	for _, b := range catalog {
		out = append(out, *b)
	}
	// insertion order is not stable; sort by master order
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Order < out[i].Order {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
