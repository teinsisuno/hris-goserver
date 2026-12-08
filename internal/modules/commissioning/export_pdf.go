package commissioning

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"hris/internal/httpx"
)

func pdfSafe(value string) string {
	replacer := strings.NewReplacer(
		"—", "-", "–", "-", "·", "-", "•", "-",
		"→", "->", "←", "<-", "“", `"`, "”", `"`, "‘", "'", "’", "'",
	)
	value = replacer.Replace(value)
	var b strings.Builder
	for _, r := range value {
		if r < 128 {
			b.WriteRune(r)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

func truncatePDF(value string, max int) string {
	value = pdfSafe(value)
	if len(value) <= max {
		return value
	}
	return value[:max-3] + "..."
}

func BuildSessionPDF(detail SessionDetail) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	pdf.SetMargins(12, 12, 12)
	pdf.SetAutoPageBreak(true, 16)
	pdf.AliasNbPages("{nb}")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont("Helvetica", "", 7)
		pdf.SetTextColor(110, 110, 110)
		pdf.CellFormat(0, 5, pdfSafe(fmt.Sprintf("Commissioning %s · hash %s · halaman %d/{nb}",
			detail.Session.UUID, detail.Session.SnapshotHash, pdf.PageNo())), "", 0, "C", false, 0, "")
	})

	pdf.AddPage()
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont("Helvetica", "B", 16)
	pdf.CellFormat(0, 9, "Commissioning / Serah Terima", "", 1, "C", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(0, 6, pdfSafe(detail.Session.Title), "", 1, "C", false, 0, "")
	pdf.Ln(2)
	if detail.Session.Status != StatusCompleted {
		pdf.SetTextColor(190, 30, 30)
		pdf.SetFont("Helvetica", "B", 22)
		pdf.CellFormat(0, 14, "DRAFT", "", 1, "C", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
	}
	pdf.SetFont("Helvetica", "", 9)
	summary := [][2]string{
		{"Template", fmt.Sprintf("%s v%d", detail.Session.TemplateCode, detail.Session.TemplateVersion)},
		{"App version", detail.Session.AppVersion},
		{"Perusahaan", detail.Session.CompanyName},
		{"Cabang", detail.Session.BranchName},
		{"Status", detail.Session.Status},
		{"Snapshot hash", detail.Session.SnapshotHash},
		{"Mulai", fmtTime(&detail.Session.StartedAt)},
		{"Selesai", fmtTime(detail.Session.CompletedAt)},
		{"Progress Dev", fmt.Sprintf("%d/%d", detail.Progress.DevDone, detail.Progress.DevTotal)},
		{"Progress HR", fmt.Sprintf("%d/%d", detail.Progress.HRDone, detail.Progress.HRTotal)},
		{"Temuan aktif", fmt.Sprintf("%d (P0 %d / P1 %d / P2 %d)", detail.Progress.FindingsActive, detail.Progress.P0Active, detail.Progress.P1Active, detail.Progress.P2Active)},
	}
	for _, pair := range summary {
		pdf.SetFont("Helvetica", "B", 8)
		pdf.CellFormat(38, 5, pdfSafe(pair[0]), "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 8)
		pdf.MultiCell(0, 5, pdfSafe(pair[1]), "", "L", false)
	}

	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 11)
	pdf.CellFormat(0, 7, "Checklist", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 7)
	pdf.CellFormat(12, 5, "No", "1", 0, "C", false, 0, "")
	pdf.CellFormat(26, 5, "Halaman", "1", 0, "L", false, 0, "")
	pdf.CellFormat(86, 5, "Proses", "1", 0, "L", false, 0, "")
	pdf.CellFormat(18, 5, "Dev", "1", 0, "C", false, 0, "")
	pdf.CellFormat(18, 5, "HR", "1", 0, "C", false, 0, "")
	pdf.CellFormat(18, 5, "Temuan", "1", 1, "C", false, 0, "")
	pdf.SetFont("Helvetica", "", 7)
	findingCount := func(itemID int64) int {
		count := 0
		for _, finding := range detail.Findings {
			if finding.SessionItemID == itemID && finding.Status != "verified" && finding.Status != "cancelled" {
				count++
			}
		}
		return count
	}
	newChecklistPage := func() {
		pdf.AddPage()
		pdf.SetFont("Helvetica", "B", 7)
		pdf.CellFormat(12, 5, "No", "1", 0, "C", false, 0, "")
		pdf.CellFormat(26, 5, "Halaman", "1", 0, "L", false, 0, "")
		pdf.CellFormat(86, 5, "Proses", "1", 0, "L", false, 0, "")
		pdf.CellFormat(18, 5, "Dev", "1", 0, "C", false, 0, "")
		pdf.CellFormat(18, 5, "HR", "1", 0, "C", false, 0, "")
		pdf.CellFormat(18, 5, "Temuan", "1", 1, "C", false, 0, "")
		pdf.SetFont("Helvetica", "", 7)
	}
	for _, section := range detail.Sections {
		if pdf.GetY() > 262 {
			newChecklistPage()
		}
		pdf.SetFont("Helvetica", "B", 7)
		pdf.CellFormat(0, 5, pdfSafe(fmt.Sprintf("%d. %s", section.No, section.Title)), "1", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 7)
		for _, page := range section.Pages {
			if pdf.GetY() > 262 {
				newChecklistPage()
			}
			pdf.SetFont("Helvetica", "B", 7)
			pdf.CellFormat(12, 5, pdfSafe(page.No), "1", 0, "L", false, 0, "")
			pdf.CellFormat(26, 5, truncatePDF(page.Title, 22), "1", 0, "L", false, 0, "")
			pdf.CellFormat(86, 5, "", "1", 0, "L", false, 0, "")
			pdf.CellFormat(18, 5, "", "1", 0, "C", false, 0, "")
			pdf.CellFormat(18, 5, "", "1", 0, "C", false, 0, "")
			pdf.CellFormat(18, 5, "", "1", 1, "C", false, 0, "")
			pdf.SetFont("Helvetica", "", 7)
			for _, item := range page.Items {
				if pdf.GetY() > 270 {
					newChecklistPage()
				}
				pdf.CellFormat(12, 5, "", "1", 0, "L", false, 0, "")
				pdf.CellFormat(26, 5, "", "1", 0, "L", false, 0, "")
				pdf.CellFormat(86, 5, truncatePDF(item.ProcessText, 78), "1", 0, "L", false, 0, "")
				pdf.CellFormat(18, 5, statusLabel(item.DevStatus), "1", 0, "C", false, 0, "")
				pdf.CellFormat(18, 5, statusLabel(item.HRStatus), "1", 0, "C", false, 0, "")
				pdf.CellFormat(18, 5, fmt.Sprint(findingCount(item.ID)), "1", 1, "C", false, 0, "")
				if item.DevNote != "" || item.HRNote != "" {
					if pdf.GetY() > 270 {
						newChecklistPage()
					}
					pdf.SetFont("Helvetica", "I", 6)
					note := ""
					if item.DevNote != "" {
						note += "Dev: " + truncatePDF(item.DevNote, 70) + "  "
					}
					if item.HRNote != "" {
						note += "HR: " + truncatePDF(item.HRNote, 70)
					}
					pdf.CellFormat(160, 4, note, "1", 1, "L", false, 0, "")
					pdf.SetFont("Helvetica", "", 7)
				}
			}
		}
	}

	if len(detail.Findings) > 0 {
		pdf.AddPage()
		pdf.SetFont("Helvetica", "B", 11)
		pdf.CellFormat(0, 7, "Temuan", "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "B", 7)
		pdf.CellFormat(16, 5, "Kode", "1", 0, "L", false, 0, "")
		pdf.CellFormat(14, 5, "Prioritas", "1", 0, "C", false, 0, "")
		pdf.CellFormat(88, 5, "Gejala", "1", 0, "L", false, 0, "")
		pdf.CellFormat(30, 5, "Status", "1", 0, "L", false, 0, "")
		pdf.CellFormat(38, 5, "PIC / target", "1", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 7)
		for _, finding := range detail.Findings {
			if pdf.GetY() > 270 {
				pdf.AddPage()
			}
			pdf.CellFormat(16, 5, pdfSafe(finding.Code), "1", 0, "L", false, 0, "")
			pdf.CellFormat(14, 5, pdfSafe(finding.Priority), "1", 0, "C", false, 0, "")
			pdf.CellFormat(88, 5, truncatePDF(finding.Symptom, 80), "1", 0, "L", false, 0, "")
			pdf.CellFormat(30, 5, truncatePDF(finding.Status, 26), "1", 0, "L", false, 0, "")
			pdf.CellFormat(38, 5, truncatePDF(fmt.Sprintf("%s %s", finding.Pic, fmtDate(finding.TargetDate)), 34), "1", 1, "L", false, 0, "")
		}
	}

	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 11)
	pdf.CellFormat(0, 7, "Tanda Tangan", "", 1, "L", false, 0, "")
	for _, sig := range detail.Signatures {
		if pdf.GetY() > 225 {
			pdf.AddPage()
		}
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(0, 6, pdfSafe(strings.ToUpper(sig.Party)), "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 8)
		pdf.CellFormat(0, 5, pdfSafe(fmt.Sprintf("%s · %s · %s", sig.SignerName, sig.Method, sig.SignedAt.Format("2006-01-02 15:04"))), "", 1, "L", false, 0, "")
		pdf.CellFormat(0, 5, pdfSafe("hash: "+sig.SnapshotHash), "", 1, "L", false, 0, "")
		if len(sig.Image) > 0 {
			options := fpdf.ImageOptions{ImageType: "PNG"}
			name := "signature-" + sig.Party
			if info := pdf.RegisterImageOptionsReader(name, options, bytes.NewReader(sig.Image)); info != nil {
				y := pdf.GetY() + 2
				pdf.ImageOptions(name, 14, y, 55, 22, false, options, 0, "")
				pdf.SetY(y + 24)
			}
		}
		pdf.Ln(4)
	}

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (h *handler) exportPDF(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	detail, err := h.loadSessionDetail(id)
	if err != nil {
		if err == ErrNotFound {
			httpx.Err(w, http.StatusNotFound, "Sesi commissioning tidak ditemukan.")
			return
		}
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat sesi commissioning.")
		return
	}
	h.loadSignatureImages(&detail)
	data, err := BuildSessionPDF(detail)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat PDF commissioning.")
		return
	}
	h.writeAudit(r, "session.export", "commissioning_session", id, nil, map[string]any{"format": "pdf"})
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="commissioning-%s-v%d-%s.pdf"`,
		detail.Session.TemplateCode, detail.Session.TemplateVersion, time.Now().Format("20060102")))
	_, _ = w.Write(data)
}
