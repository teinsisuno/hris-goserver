package reports

import (
	"net/http"
	"sort"

	"hris/internal/httpx"
)

// ───────────────────────── Rekap Uang Makan (canonical) ─────────────────────────

func (h *handler) uangMakanRekap(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap uang makan")
	if !ok {
		return
	}
	out := h.svc.rekap(f.Period, f.WorkBaseID, f.GroupCodes)
	out["work_base"] = h.workBasePayload(f.WorkBase)
	httpx.JSON(w, http.StatusOK, out)
}

func (h *handler) uangMakanRekapResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap uang makan")
	if !ok {
		return
	}
	rekap := h.svc.rekap(f.Period, f.WorkBaseID, f.GroupCodes)
	sectionsIn, _ := rekap["sections"].([]httpx.H)
	sections := make([]httpx.H, 0, len(sectionsIn))
	for _, section := range sectionsIn {
		rows, _ := section["data"].([]httpx.H)
		grouped := resumeRowsByPosition(rows)
		sections = append(sections, httpx.H{
			"key":    section["key"],
			"label":  section["label"],
			"data":   grouped,
			"totals": resumeTotals(grouped),
		})
	}
	flatRows, _ := rekap["data"].([]httpx.H)
	flat := resumeRowsByPosition(flatRows)

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":        flat,
		"sections":    sections,
		"groups":      rekap["groups"],
		"month_label": rekap["month_label"],
		"totals":      resumeTotals(flat),
		"work_base":   h.workBasePayload(f.WorkBase),
	})
}

func resumeRowsByPosition(rows []httpx.H) []httpx.H {
	grouped := map[string]httpx.H{}
	order := []string{}
	for _, row := range rows {
		bagian, _ := row["jabatan"].(string)
		if bagian == "" {
			bagian = "-"
		}
		target, ok := grouped[bagian]
		if !ok {
			target = httpx.H{
				"bagian":        bagian,
				"uang_makan":    0.0,
				"lembur_sabtu":  0.0,
				"lembur_minggu": 0.0,
				"insentif":      0.0,
				"pblt":          0.0,
				"revisi":        0.0,
				"total":         0.0,
			}
			grouped[bagian] = target
			order = append(order, bagian)
		}
		nom, _ := row["nominals"].(map[string]float64)
		target["uang_makan"] = target["uang_makan"].(float64) + nom["uang_makan"]
		target["lembur_sabtu"] = target["lembur_sabtu"].(float64) + nom["lembur_sabtu"]
		target["lembur_minggu"] = target["lembur_minggu"].(float64) + nom["lembur_minggu"]
		target["insentif"] = target["insentif"].(float64) + nom["insentif"]
		target["pblt"] = target["pblt"].(float64) + nom["pblt"]
		target["revisi"] = target["revisi"].(float64) + nom["revisi"]
		target["total"] = target["total"].(float64) + num(row["total"])
	}
	sort.Strings(order)
	out := make([]httpx.H, 0, len(order))
	for _, bagian := range order {
		row := grouped[bagian]
		for _, key := range []string{"uang_makan", "lembur_sabtu", "lembur_minggu", "insentif", "pblt", "revisi", "total"} {
			row[key] = round2(row[key].(float64))
		}
		out = append(out, row)
	}
	return out
}

func resumeTotals(rows []httpx.H) httpx.H {
	keys := []string{"uang_makan", "lembur_sabtu", "lembur_minggu", "insentif", "pblt", "revisi", "total"}
	out := httpx.H{}
	for _, key := range keys {
		sum := 0.0
		for _, row := range rows {
			sum += num(row[key])
		}
		out[key] = round2(sum)
	}
	return out
}
