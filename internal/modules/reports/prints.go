package reports

import (
	"fmt"
	"html"
	"net/http"
	"strings"

	"hris/internal/httpx"
)

func printDocument(title string, body string) string {
	return `<!DOCTYPE html>
<html lang="id"><head><meta charset="UTF-8"><title>` + html.EscapeString(title) + `</title>
<style>
@page{size:A3 landscape;margin:6mm}
body{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;font-size:8px;color:#1f2937}
h1{font-size:14px;text-align:center;margin-bottom:6px}
table{width:100%;border-collapse:collapse}
th{background:#e8eaed;font-weight:600;padding:3px 4px;border:1px solid #d1d5db;font-size:7px;text-align:center}
td{padding:2px 4px;border:1px solid #e5e7eb}
tr:nth-child(even){background:#f9fafb}
.text-right{text-align:right}.text-center{text-align:center}
.print-btn{text-align:center;margin-top:8px}
.print-btn button{padding:6px 16px;font-size:12px;cursor:pointer;background:#4f46e5;color:white;border:none;border-radius:6px}
@media print{.print-btn{display:none}body{-webkit-print-color-adjust:exact;print-color-adjust:exact}}
</style></head><body>
<h1>` + html.EscapeString(title) + `</h1>
<div style="overflow-x:auto">` + body + `</div>
<div class="print-btn"><button onclick="window.print()">Print</button></div>
</body></html>`
}

func htmlTable(headers []string, rows [][]string) string {
	var b strings.Builder
	b.WriteString("<table><thead><tr>")
	for _, h := range headers {
		b.WriteString("<th>" + html.EscapeString(h) + "</th>")
	}
	b.WriteString("</tr></thead><tbody>")
	for _, row := range rows {
		b.WriteString("<tr>")
		for _, cell := range row {
			b.WriteString("<td>" + html.EscapeString(cell) + "</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
	return b.String()
}

func (h *handler) sendHTML(w http.ResponseWriter, document string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(document))
}

func legacyDailyHTML(result httpx.H, title string) string {
	dates, _ := result["dates"].([]string)
	data, _ := result["data"].([]httpx.H)

	headers := []string{"No", "Nama", "Jabatan", "L/P", "Tj. MK", "Tunjangan", "Upah Lbr/Jam"}
	for _, d := range dates {
		t := parseDate(d)
		headers = append(headers, dayNameID(t)+" "+t.Format("02/01"),
			"Kode", "H/A", "Upah/Hari", "L/M", "Lbr", "Nominal")
	}
	// collapse the date header so the table stays readable
	compact := []string{"No", "Nama", "Jabatan", "L/P", "Tj. MK", "Tunjangan", "Upah Lbr/Jam"}
	for _, d := range dates {
		t := parseDate(d)
		compact = append(compact, dayNameID(t)+" "+t.Format("02/01"),
			"Kode", "H/A", "Upah/Hari", "L/M", "Lbr", "Nominal")
	}
	_ = headers

	rows := make([][]string, 0, len(data))
	for i, emp := range data {
		row := []string{
			fmt.Sprint(i + 1), str(emp["name"]), str(emp["jabatan"]), str(emp["gender"]),
			formatNumberCell(emp["tj_mk"]), formatNumberCell(emp["tunjangan"]), formatNumberCell(emp["upah_lembur_per_jam"]),
		}
		days, _ := emp["days"].(map[string]httpx.H)
		for _, d := range dates {
			day, ok := days[d]
			if !ok {
				row = append(row, "", "-", "-", "-", "-", "-", "-")
				continue
			}
			row = append(row, str(day["kode"]), str(day["ha"]),
				formatNumberCell(day["upah_per_hari"]), str(day["lm"]), str(day["lembur"]),
				formatNumberCell(day["nominal"]))
		}
		rows = append(rows, row)
	}
	return printDocument(title, htmlTable(compact, rows))
}

func legacyResumeHTML(result httpx.H, title string) string {
	dates, _ := result["dates"].([]string)
	data, _ := result["data"].([]httpx.H)

	headers := []string{"No", "Bagian", "L", "P"}
	for _, d := range dates {
		t := parseDate(d)
		headers = append(headers, dayNameID(t)+" "+t.Format("02/01"), "Hari Kerja", "Overtime")
	}
	headers = append(headers, "Total Hari Kerja", "Total Overtime", "Total Terima")

	rows := make([][]string, 0, len(data))
	for i, item := range data {
		row := []string{fmt.Sprint(i + 1), str(item["bagian"]), str(item["l"]), str(item["p"])}
		days, _ := item["days"].(map[string]httpx.H)
		for _, d := range dates {
			day := days[d]
			row = append(row, "", formatNumberCell(day["hari_kerja"]), formatNumberCell(day["overtime"]))
		}
		row = append(row, formatNumberCell(item["total_hari_kerja"]),
			formatNumberCell(item["total_overtime"]), formatNumberCell(item["total_terima"]))
		rows = append(rows, row)
	}
	return printDocument(title, htmlTable(headers, rows))
}

func str(v any) string {
	if v == nil {
		return ""
	}
	switch value := v.(type) {
	case string:
		return value
	case float64:
		return formatNumberCell(value)
	case int:
		return fmt.Sprint(value)
	case int64:
		return fmt.Sprint(value)
	default:
		return fmt.Sprint(value)
	}
}

func formatNumberCell(v any) string {
	switch value := v.(type) {
	case float64:
		if value == 0 {
			return ""
		}
		return formatThousands(value)
	case int:
		if value == 0 {
			return ""
		}
		return fmt.Sprint(value)
	default:
		return str(v)
	}
}

func formatThousands(v float64) string {
	negative := v < 0
	if negative {
		v = -v
	}
	whole := int64(v)
	frac := int64((v-float64(whole))*100 + 0.5)
	s := fmt.Sprintf("%d", whole)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ".")
	if frac > 0 {
		out += fmt.Sprintf(",%02d", frac)
	}
	if negative {
		out = "-" + out
	}
	return out
}

// ───────────────────────── handlers ─────────────────────────

func (h *handler) printLegacyLemburHarian(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, false)
	result := h.buildLegacyLemburDaily(in, true)
	h.sendHTML(w, legacyDailyHTML(result, "LAPORAN LEMBUR HARIAN — "+strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))))
}

func (h *handler) printLegacyLemburBulanan(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	result := h.buildLegacyLemburDaily(in, false)
	h.sendHTML(w, legacyDailyHTML(result, "LAPORAN LEMBUR BULANAN — "+strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))))
}

func (h *handler) printLegacyLemburResume(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	result := h.buildLegacyResume(in)
	h.sendHTML(w, legacyResumeHTML(result, "RESUME OVERTIME — "+strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))))
}

func (h *handler) printLegacyUangMakanHarian(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, false)
	result := h.buildLegacyUangMakan(in, true)
	h.sendHTML(w, legacyDailyHTML(result, "LAPORAN UANG MAKAN HARIAN — "+strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))))
}

func (h *handler) printLegacyUangMakanBulanan(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	result := h.buildLegacyUangMakan(in, false)
	h.sendHTML(w, legacyDailyHTML(result, "LAPORAN UANG MAKAN BULANAN — "+strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))))
}

func (h *handler) printLegacyUangMakanResume(w http.ResponseWriter, r *http.Request) {
	in := h.parseLegacyInput(r, true)
	if in.Period != nil {
		in.StartDate, in.EndDate = in.Period.StartDate, in.Period.EndDate
		if in.EndDate > h.today() {
			in.EndDate = h.today()
		}
	}
	result := h.buildLegacyUangMakanResume(in)
	h.sendHTML(w, legacyResumeHTML(result, "RESUME UANG MAKAN — "+strings.ToUpper(legacyDateLabel(in.StartDate, in.EndDate))))
}

func (h *handler) printUangMakanRekap(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap uang makan")
	if !ok {
		return
	}
	out := h.svc.rekap(f.Period, f.WorkBaseID, f.GroupCodes)
	data, _ := out["data"].([]httpx.H)

	headers := []string{"No", "Nama", "Group", "Jabatan", "UM", "2", "FULL", "HALF", "FULL_D",
		"Uang Makan", "Lembur Sabtu", "Lembur Minggu", "Insentif", "PBLT", "Revisi", "Total"}
	rows := make([][]string, 0, len(data)+1)
	for i, item := range data {
		counts, _ := item["counts"].(map[string]int)
		nom, _ := item["nominals"].(map[string]float64)
		rows = append(rows, []string{
			fmt.Sprint(i + 1), str(item["name"]), str(item["group_name"]), str(item["jabatan"]),
			fmt.Sprint(counts["UM"]), fmt.Sprint(counts["2"]), fmt.Sprint(counts["FULL"]),
			fmt.Sprint(counts["HALF"]), fmt.Sprint(counts["FULL_D"]),
			formatNumberCell(nom["uang_makan"]), formatNumberCell(nom["lembur_sabtu"]),
			formatNumberCell(nom["lembur_minggu"]), formatNumberCell(nom["insentif"]),
			formatNumberCell(nom["pblt"]), formatNumberCell(nom["revisi"]), formatNumberCell(item["total"]),
		})
	}
	totals, _ := out["totals"].(httpx.H)
	if totals != nil {
		counts, _ := totals["counts"].(map[string]int)
		nom, _ := totals["nominals"].(map[string]float64)
		rows = append(rows, []string{
			"", "TOTAL", "", "",
			fmt.Sprint(counts["UM"]), fmt.Sprint(counts["2"]), fmt.Sprint(counts["FULL"]),
			fmt.Sprint(counts["HALF"]), fmt.Sprint(counts["FULL_D"]),
			formatNumberCell(nom["uang_makan"]), formatNumberCell(nom["lembur_sabtu"]),
			formatNumberCell(nom["lembur_minggu"]), formatNumberCell(nom["insentif"]),
			formatNumberCell(nom["pblt"]), formatNumberCell(nom["revisi"]), formatNumberCell(totals["total"]),
		})
	}
	h.sendHTML(w, printDocument("REKAP UANG MAKAN — "+strings.ToUpper(f.Period.Name), htmlTable(headers, rows)))
}

func (h *handler) printUangMakanRekapResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "rekap uang makan")
	if !ok {
		return
	}
	rekap := h.svc.rekap(f.Period, f.WorkBaseID, f.GroupCodes)
	flatRows, _ := rekap["data"].([]httpx.H)
	data := resumeRowsByPosition(flatRows)

	headers := []string{"No", "Bagian", "Uang Makan", "Lembur Sabtu", "Lembur Minggu", "Insentif", "PBLT", "Revisi", "Total"}
	rows := make([][]string, 0, len(data)+1)
	for i, item := range data {
		rows = append(rows, []string{
			fmt.Sprint(i + 1), str(item["bagian"]),
			formatNumberCell(item["uang_makan"]), formatNumberCell(item["lembur_sabtu"]),
			formatNumberCell(item["lembur_minggu"]), formatNumberCell(item["insentif"]),
			formatNumberCell(item["pblt"]), formatNumberCell(item["revisi"]), formatNumberCell(item["total"]),
		})
	}
	totals := resumeTotals(data)
	rows = append(rows, []string{
		"", "TOTAL",
		formatNumberCell(totals["uang_makan"]), formatNumberCell(totals["lembur_sabtu"]),
		formatNumberCell(totals["lembur_minggu"]), formatNumberCell(totals["insentif"]),
		formatNumberCell(totals["pblt"]), formatNumberCell(totals["revisi"]), formatNumberCell(totals["total"]),
	})
	h.sendHTML(w, printDocument("RESUME UANG MAKAN & LEMBUR — "+strings.ToUpper(f.Period.Name), htmlTable(headers, rows)))
}
