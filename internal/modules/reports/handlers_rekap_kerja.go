package reports

import (
	"net/http"
	"sort"

	"hris/internal/httpx"
)

func (h *handler) rekapKerja(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap kerja")
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, h.buildRekapKerja(f))
}

type kerjaBucket struct {
	Bagian string
	Jml    int
	Gaji   float64
	Lembur float64
	Total  float64
	BpjsTk float64
	BpjsKs float64
	Bpjs   float64
}

func (h *handler) buildRekapKerja(f *filters) httpx.H {
	employees := h.loadEmployees(f.Period, f.WorkBaseID)
	ids := employeeIDs(employees)
	payRecords := h.svc.loadPayRecords(f.PeriodID, ids)
	bpjs := h.loadBpjs(f.PeriodID, ids)
	masters := h.groupMasters()

	byGroup := map[string]map[string]*kerjaBucket{}
	catalog := map[string]*groupBucket{}
	grand := kerjaBucket{}

	for i := range employees {
		emp := &employees[i]
		code := groupItemCode(emp)
		if !selectedFilter(f.GroupCodes, code) {
			continue
		}
		bagian := emp.Position
		if bagian == "" {
			bagian = "TANPA BAGIAN"
		}

		pr, hasPay := payRecords[emp.ID]
		gajiKotor, lembur := 0.0, 0.0
		if hasPay {
			gajiKotor = pr.GajiKotor
			lembur = pr.UpahLembur
		}
		gaji := gajiKotor - lembur

		bp := bpjs[emp.ID]
		bpjsTk, bpjsKs := 0.0, 0.0
		if bp.Found {
			bpjsTk = bp.EmployerJKK + bp.EmployerJKM
			bpjsKs = bp.EmployerKesehatan
		}

		if byGroup[code] == nil {
			byGroup[code] = map[string]*kerjaBucket{}
		}
		bucket := byGroup[code][bagian]
		if bucket == nil {
			bucket = &kerjaBucket{Bagian: bagian}
			byGroup[code][bagian] = bucket
		}
		bucket.Jml++
		bucket.Gaji += gaji
		bucket.Lembur += lembur
		bucket.Total += gajiKotor
		bucket.BpjsTk += bpjsTk
		bucket.BpjsKs += bpjsKs
		bucket.Bpjs += bpjsTk + bpjsKs

		grand.Jml++
		grand.Gaji += gaji
		grand.Lembur += lembur
		grand.Total += gajiKotor
		grand.BpjsTk += bpjsTk
		grand.BpjsKs += bpjsKs
		grand.Bpjs += bpjsTk + bpjsKs

		ensureCatalog(catalog, masters, code)
		catalog[code].Count++
	}

	buckets := orderedCatalog(catalog)
	plans := buildSectionPlans(h.reportSections("rekap-kerja"), buckets)
	sections := make([]httpx.H, 0, len(plans))
	groups := make([]httpx.H, 0, len(buckets))
	for _, g := range buckets {
		groups = append(groups, httpx.H{"code": g.Code, "name": g.Name, "label": g.Label, "count": g.Count})
	}
	for _, plan := range plans {
		bucketsForGroup := aggregateKerjaBuckets(plan.Buckets, byGroup)
		if len(bucketsForGroup) == 0 {
			continue
		}
		rows := make([]httpx.H, 0, len(bucketsForGroup))
		for _, b := range bucketsForGroup {
			rows = append(rows, httpx.H{
				"bagian":  b.Bagian,
				"jml":     b.Jml,
				"gaji":    round2(b.Gaji),
				"lembur":  round2(b.Lembur),
				"total":   round2(b.Total),
				"bpjs_tk": round2(b.BpjsTk),
				"bpjs_ks": round2(b.BpjsKs),
				"bpjs":    round2(b.Bpjs),
			})
		}
		sort.SliceStable(rows, func(a, b int) bool {
			return rows[a]["bagian"].(string) < rows[b]["bagian"].(string)
		})
		sections = append(sections, httpx.H{
			"key":    plan.Key,
			"label":  plan.Label,
			"data":   rows,
			"totals": sumRows(rows, []string{"jml", "gaji", "lembur", "total", "bpjs_tk", "bpjs_ks", "bpjs"}),
		})
	}

	// Uang makan table uses the same source as Rekap Uang Makan.
	rekap := h.svc.rekap(f.Period, f.WorkBaseID, f.GroupCodes)
	rekapSections, _ := rekap["sections"].([]httpx.H)
	umSections := make([]httpx.H, 0, len(rekapSections))
	for _, section := range rekapSections {
		employees, _ := section["data"].([]httpx.H)
		byPosition := map[string]*umBucket{}
		for _, emp := range employees {
			bagian, _ := emp["jabatan"].(string)
			if bagian == "" {
				bagian = "TANPA BAGIAN"
			}
			b := byPosition[bagian]
			if b == nil {
				b = &umBucket{Bagian: bagian}
				byPosition[bagian] = b
			}
			b.Jml++
			nom, _ := emp["nominals"].(map[string]float64)
			b.UangMakan += nom["uang_makan"]
			b.LemburSabtu += nom["lembur_sabtu"]
			b.LemburMinggu += nom["lembur_minggu"]
			b.Insentif += nom["insentif"]
			b.Total += num(emp["total"])
		}
		if len(byPosition) == 0 {
			continue
		}
		rows := make([]httpx.H, 0, len(byPosition))
		for _, b := range byPosition {
			rows = append(rows, httpx.H{
				"bagian":        b.Bagian,
				"jml":           b.Jml,
				"uang_makan":    round2(b.UangMakan),
				"lembur_sabtu":  round2(b.LemburSabtu),
				"lembur_minggu": round2(b.LemburMinggu),
				"insentif":      round2(b.Insentif),
				"total":         round2(b.Total),
			})
		}
		sort.SliceStable(rows, func(a, b int) bool {
			return rows[a]["bagian"].(string) < rows[b]["bagian"].(string)
		})
		umSections = append(umSections, httpx.H{
			"key":    section["key"],
			"label":  section["label"],
			"rule":   section["rule"],
			"data":   rows,
			"totals": sumRows(rows, []string{"jml", "uang_makan", "lembur_sabtu", "lembur_minggu", "insentif", "total"}),
		})
	}

	return httpx.H{
		"period":              h.periodPayload(f.Period),
		"work_base":           h.workBasePayload(f.WorkBase),
		"groups":              groups,
		"sections":            sections,
		"uang_makan_sections": umSections,
		"totals": httpx.H{
			"jml":     grand.Jml,
			"gaji":    round2(grand.Gaji),
			"lembur":  round2(grand.Lembur),
			"total":   round2(grand.Total),
			"bpjs_tk": round2(grand.BpjsTk),
			"bpjs_ks": round2(grand.BpjsKs),
			"bpjs":    round2(grand.Bpjs),
		},
		"uang_makan_totals": sumUangMakan(umSections),
	}
}

// aggregateKerjaBuckets merges the group buckets that belong to one configured
// section. Rows with the same "bagian" are added, never overwritten, so merging
// groups in a section cannot silently drop a group's totals.
func aggregateKerjaBuckets(buckets []groupBucket, byGroup map[string]map[string]*kerjaBucket) map[string]*kerjaBucket {
	out := map[string]*kerjaBucket{}
	for _, bucket := range buckets {
		for bagian, row := range byGroup[bucket.Code] {
			if row == nil {
				continue
			}
			target := out[bagian]
			if target == nil {
				copied := *row
				out[bagian] = &copied
				continue
			}
			target.Jml += row.Jml
			target.Gaji += row.Gaji
			target.Lembur += row.Lembur
			target.Total += row.Total
			target.BpjsTk += row.BpjsTk
			target.BpjsKs += row.BpjsKs
			target.Bpjs += row.Bpjs
		}
	}
	return out
}

type umBucket struct {
	Bagian       string
	Jml          int
	UangMakan    float64
	LemburSabtu  float64
	LemburMinggu float64
	Insentif     float64
	Total        float64
}

func sumRows(rows []httpx.H, keys []string) httpx.H {
	totals := map[string]float64{}
	for _, key := range keys {
		totals[key] = 0
	}
	for _, row := range rows {
		for _, key := range keys {
			totals[key] += num(row[key])
		}
	}
	out := httpx.H{}
	for key, v := range totals {
		if key == "jml" {
			out[key] = int(v)
		} else {
			out[key] = round2(v)
		}
	}
	return out
}

func sumUangMakan(sections []httpx.H) httpx.H {
	keys := []string{"jml", "uang_makan", "lembur_sabtu", "lembur_minggu", "insentif", "total"}
	totals := map[string]float64{}
	for _, key := range keys {
		totals[key] = 0
	}
	for _, section := range sections {
		sectionTotals, _ := section["totals"].(httpx.H)
		for _, key := range keys {
			totals[key] += num(sectionTotals[key])
		}
	}
	out := httpx.H{}
	for key, v := range totals {
		if key == "jml" {
			out[key] = int(v)
		} else {
			out[key] = round2(v)
		}
	}
	return out
}

func (h *handler) rekapKerjaGroups(w http.ResponseWriter, r *http.Request) {
	out := []httpx.H{}
	for _, m := range h.activeGroupMasters() {
		out = append(out, httpx.H{"code": m.Code, "name": m.Name})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) exportRekapKerja(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap kerja")
	if !ok {
		return
	}
	out := h.buildRekapKerja(f)
	sections, _ := out["sections"].([]httpx.H)
	if len(sections) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data rekap kerja untuk diekspor pada periode & buku ini.")
		return
	}
	umSections, _ := out["uang_makan_sections"].([]httpx.H)
	filename := "Rekap_Kerja_" + f.WorkBase.Code + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeRekapKerjaWorkbook(w, sections, umSections, f.Period.Name, f.Period.StartDate, f.Period.EndDate, filename)
}
