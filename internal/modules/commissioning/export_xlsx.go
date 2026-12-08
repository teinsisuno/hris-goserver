package commissioning

import (
	"fmt"
	"net/http"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

func statusLabel(status string) string {
	switch status {
	case ItemPass:
		return "Lulus"
	case ItemFail:
		return "Gagal"
	case ItemNA:
		return "N/A"
	default:
		return "Belum"
	}
}

func fmtTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.Format("2006-01-02 15:04")
}

func fmtDate(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.Format("2006-01-02")
}

func BuildSessionXLSX(detail SessionDetail) (*excelize.File, error) {
	f := excelize.NewFile()
	defer func() {
		// File default bernama "Sheet1" dan diganti menjadi Ringkasan.
	}()
	if err := f.SetSheetName("Sheet1", "Ringkasan"); err != nil {
		return nil, err
	}
	for _, sheet := range []string{"Checklist", "Temuan", "Tanda Tangan"} {
		if _, err := f.NewSheet(sheet); err != nil {
			return nil, err
		}
	}

	header, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"DCE6F1"}},
		Border:    xlsxBorders(),
	})
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 13}})
	cellStyle, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}, Border: xlsxBorders()})

	documentStatus := "DRAFT"
	if detail.Session.Status == StatusCompleted {
		documentStatus = "FINAL"
	}
	summary := [][2]string{
		{"Dokumen", documentStatus},
		{"Judul", detail.Session.Title},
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
		{"Temuan aktif", fmt.Sprint(detail.Progress.FindingsActive)},
		{"P0 / P1 / P2 aktif", fmt.Sprintf("%d / %d / %d", detail.Progress.P0Active, detail.Progress.P1Active, detail.Progress.P2Active)},
		{"Dibuat", fmtTime(&detail.Session.CreatedAt)},
	}
	_ = f.SetCellValue("Ringkasan", "A1", "Commissioning / Serah Terima")
	_ = f.SetCellStyle("Ringkasan", "A1", "B1", titleStyle)
	_ = f.SetColWidth("Ringkasan", "A", "A", 24)
	_ = f.SetColWidth("Ringkasan", "B", "B", 70)
	row := 3
	for _, pair := range summary {
		_ = f.SetCellValue("Ringkasan", fmt.Sprintf("A%d", row), pair[0])
		_ = f.SetCellValue("Ringkasan", fmt.Sprintf("B%d", row), pair[1])
		row++
	}
	row++
	_ = f.SetCellValue("Ringkasan", fmt.Sprintf("A%d", row), "Tanda Tangan")
	_ = f.SetCellStyle("Ringkasan", fmt.Sprintf("A%d", row), fmt.Sprintf("B%d", row), header)
	row++
	for _, sig := range detail.Signatures {
		_ = f.SetCellValue("Ringkasan", fmt.Sprintf("A%d", row), sig.Party)
		_ = f.SetCellValue("Ringkasan", fmt.Sprintf("B%d", row), fmt.Sprintf("%s · %s · %s · %s", sig.SignerName, sig.Method, sig.SignedAt.Format("2006-01-02 15:04"), sig.SnapshotHash))
		row++
	}

	headers := []string{"No. halaman", "Halaman", "Bagian", "Proses", "Backfill", "Dev", "Catatan Dev", "Dev oleh", "Dev pada", "HR", "Catatan HR", "HR oleh", "HR pada", "Temuan", "Prioritas"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue("Checklist", cell, h)
	}
	_ = f.SetCellStyle("Checklist", "A1", fmt.Sprintf("%s1", colLetter(len(headers))), header)
	checkRow := 2
	for _, section := range detail.Sections {
		for _, page := range section.Pages {
			for _, item := range page.Items {
				findings := 0
				for _, finding := range detail.Findings {
					if finding.SessionItemID == item.ID && finding.Status != "verified" && finding.Status != "cancelled" {
						findings++
					}
				}
				values := []any{
					item.PageNo, item.PageTitle, section.Title, item.ProcessText, boolLabel(item.IsBackfill),
					statusLabel(item.DevStatus), item.DevNote, userLabel(item.DevCheckedBy), fmtTime(item.DevCheckedAt),
					statusLabel(item.HRStatus), item.HRNote, userLabel(item.HRCheckedBy), fmtTime(item.HRCheckedAt),
					findings, item.Priority,
				}
				for i, value := range values {
					cell, _ := excelize.CoordinatesToCellName(i+1, checkRow)
					_ = f.SetCellValue("Checklist", cell, value)
				}
				checkRow++
			}
		}
	}
	_ = f.SetCellStyle("Checklist", "A2", fmt.Sprintf("%s%d", colLetter(len(headers)), checkRow-1), cellStyle)
	_ = f.SetColWidth("Checklist", "A", "A", 10)
	_ = f.SetColWidth("Checklist", "B", "B", 24)
	_ = f.SetColWidth("Checklist", "C", "C", 20)
	_ = f.SetColWidth("Checklist", "D", "D", 60)
	_ = f.SetColWidth("Checklist", "F", "N", 16)

	findingHeaders := []string{"Kode", "No halaman", "Prioritas", "Gejala", "Harapan", "PIC", "Target", "Status", "Dibuat", "Diperbaiki", "Diverifikasi"}
	for i, h := range findingHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue("Temuan", cell, h)
	}
	_ = f.SetCellStyle("Temuan", "A1", fmt.Sprintf("%s1", colLetter(len(findingHeaders))), header)
	findingRow := 2
	pageByItem := map[int64]SessionItem{}
	for _, section := range detail.Sections {
		for _, page := range section.Pages {
			for _, item := range page.Items {
				pageByItem[item.ID] = item
			}
		}
	}
	for _, finding := range detail.Findings {
		item := pageByItem[finding.SessionItemID]
		values := []any{
			finding.Code, item.PageNo, finding.Priority, finding.Symptom, finding.Expectation,
			finding.Pic, fmtDate(finding.TargetDate), finding.Status,
			fmtTime(&finding.CreatedAt), fmtTime(finding.FixedAt), fmtTime(finding.VerifiedAt),
		}
		for i, value := range values {
			cell, _ := excelize.CoordinatesToCellName(i+1, findingRow)
			_ = f.SetCellValue("Temuan", cell, value)
		}
		findingRow++
	}
	_ = f.SetCellStyle("Temuan", "A2", fmt.Sprintf("%s%d", colLetter(len(findingHeaders)), findingRow-1), cellStyle)

	signHeaders := []string{"Pihak", "Nama", "Metode", "Waktu", "Snapshot hash", "Gambar"}
	for i, h := range signHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue("Tanda Tangan", cell, h)
	}
	_ = f.SetCellStyle("Tanda Tangan", "A1", fmt.Sprintf("%s1", colLetter(len(signHeaders))), header)
	signRow := 2
	for _, sig := range detail.Signatures {
		values := []any{sig.Party, sig.SignerName, sig.Method, sig.SignedAt.Format("2006-01-02 15:04"), sig.SnapshotHash}
		for i, value := range values {
			cell, _ := excelize.CoordinatesToCellName(i+1, signRow)
			_ = f.SetCellValue("Tanda Tangan", cell, value)
		}
		if len(sig.Image) > 0 {
			_ = f.AddPictureFromBytes("Tanda Tangan", fmt.Sprintf("F%d", signRow), &excelize.Picture{
				Extension: ".png",
				File:      sig.Image,
				Format:    &excelize.GraphicOptions{ScaleX: 0.25, ScaleY: 0.25, Positioning: "oneCell"},
			})
		}
		signRow++
	}
	_ = f.SetColWidth("Tanda Tangan", "A", "F", 18)
	_ = f.SetRowHeight("Tanda Tangan", 2, 80)
	return f, nil
}

func xlsxBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "D1D5DB", Style: 1},
		{Type: "right", Color: "D1D5DB", Style: 1},
		{Type: "top", Color: "D1D5DB", Style: 1},
		{Type: "bottom", Color: "D1D5DB", Style: 1},
	}
}

func colLetter(n int) string {
	name, _ := excelize.ColumnNumberToName(n)
	return name
}

func boolLabel(value bool) string {
	if value {
		return "Ya"
	}
	return ""
}

func userLabel(id *int64) string {
	if id == nil {
		return ""
	}
	return fmt.Sprint(*id)
}

func (h *handler) exportXLSX(w http.ResponseWriter, r *http.Request) {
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
	workbook, err := BuildSessionXLSX(detail)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat workbook commissioning.")
		return
	}
	h.writeAudit(r, "session.export", "commissioning_session", id, nil, map[string]any{"format": "xlsx"})
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="commissioning-%s-v%d-%s.xlsx"`,
		detail.Session.TemplateCode, detail.Session.TemplateVersion, time.Now().Format("20060102")))
	_ = workbook.Write(w)
}

func (h *handler) loadSignatureImages(detail *SessionDetail) {
	var rows []struct {
		Party string `gorm:"column:party"`
		Image []byte `gorm:"column:image_blob"`
	}
	_ = h.deps.DB.Table("commissioning_signatures").
		Select("party, image_blob").
		Where("session_id = ? AND revoked_at IS NULL", detail.Session.ID).
		Scan(&rows).Error
	images := map[string][]byte{}
	for _, row := range rows {
		images[row.Party] = row.Image
	}
	for i := range detail.Signatures {
		detail.Signatures[i].Image = images[detail.Signatures[i].Party]
	}
}
