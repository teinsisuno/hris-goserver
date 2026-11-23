package leave

import (
	"fmt"
	"strconv"
	"strings"
)

// Minimal single-font PDF writer: enough for a landscape A4 leave-request recap.
// Kept dependency-free because no PDF library is vendored in this workspace.

type pdfLine struct {
	X, Y float64
	Size float64
	Text string
}

func buildRequestsPDF(requests []LeaveRequest, periodName, companyName string) []byte {
	const (
		pageW = 842.0
		pageH = 595.0
	)
	lineHeight := 14.0
	rowsPerPage := 32

	statusLabel := func(s string) string {
		m := map[string]string{"pending": "Pending", "approved": "Disetujui", "rejected": "Ditolak", "cancelled": "Dibatalkan"}
		if v, ok := m[s]; ok {
			return v
		}
		return s
	}

	buildPage := func(items []LeaveRequest, first bool, pageNo, pageCount int) string {
		var lines []pdfLine
		y := pageH - 35
		if first {
			lines = append(lines, pdfLine{40, y, 14, "REKAP PENGAJUAN CUTI"})
			y -= 18
			if periodName != "" {
				lines = append(lines, pdfLine{40, y, 10, "Periode: " + periodName})
				y -= 14
			}
			if companyName != "" {
				lines = append(lines, pdfLine{40, y, 9, companyName})
				y -= 12
			}
			lines = append(lines, pdfLine{40, y, 8, fmt.Sprintf("Total: %d pengajuan", len(requests))})
			y -= 18
		} else {
			lines = append(lines, pdfLine{40, y, 10, fmt.Sprintf("REKAP PENGAJUAN CUTI (lanjutan) — halaman %d/%d", pageNo, pageCount)})
			y -= 22
		}

		// Header
		headers := []struct {
			x float64
			t string
		}{
			{40, "No"}, {62, "NIP"}, {120, "Nama Karyawan"}, {260, "Departemen"}, {380, "Tipe Cuti"},
			{470, "Tgl Mulai"}, {530, "Tgl Selesai"}, {595, "Durasi"}, {640, "Status"}, {700, "Alasan"},
		}
		for _, h := range headers {
			lines = append(lines, pdfLine{h.x, y, 8, h.t})
		}
		y -= 14

		startIndex := len(requests) - len(items)
		for i, req := range items {
			no := strconv.Itoa(startIndex + i + 1)
			nip := "-"
			name := "-"
			dept := "-"
			if req.Employee != nil {
				if req.Employee.Nip != nil && *req.Employee.Nip != "" {
					nip = *req.Employee.Nip
				}
				name = req.Employee.Name
				if req.Employee.Department != nil && req.Employee.Department.Name != "" {
					dept = req.Employee.Department.Name
				}
			}
			typeName := "-"
			if req.LeaveType != nil {
				typeName = req.LeaveType.Name
			}
			reason := "-"
			if req.Reason != nil && *req.Reason != "" {
				reason = *req.Reason
			}
			lines = append(lines, pdfLine{40, y, 8, no})
			lines = append(lines, pdfLine{62, y, 8, truncate(nip, 12)})
			lines = append(lines, pdfLine{120, y, 8, truncate(name, 32)})
			lines = append(lines, pdfLine{260, y, 8, truncate(dept, 24)})
			lines = append(lines, pdfLine{380, y, 8, truncate(typeName, 18)})
			lines = append(lines, pdfLine{470, y, 8, req.StartDate.Str()})
			lines = append(lines, pdfLine{530, y, 8, req.EndDate.Str()})
			lines = append(lines, pdfLine{595, y, 8, formatNumber(req.DaysRequested)})
			lines = append(lines, pdfLine{640, y, 8, statusLabel(req.Status)})
			lines = append(lines, pdfLine{700, y, 8, truncate(reason, 40)})
			y -= lineHeight
		}

		var sb strings.Builder
		for _, l := range lines {
			sb.WriteString("BT /F1 ")
			sb.WriteString(fmt.Sprintf("%.1f", l.Size))
			sb.WriteString(" Tf ")
			sb.WriteString(fmt.Sprintf("%.1f %.1f Td (", l.X, l.Y))
			sb.WriteString(pdfEscape(l.Text))
			sb.WriteString(") Tj ET\n")
		}
		return sb.String()
	}

	var pages []string
	total := len(requests)
	if total == 0 {
		pages = append(pages, buildPage(nil, true, 1, 1))
	} else {
		pageCount := (total + rowsPerPage - 1) / rowsPerPage
		for p := 0; p < pageCount; p++ {
			start := p * rowsPerPage
			end := start + rowsPerPage
			if end > total {
				end = total
			}
			pages = append(pages, buildPage(requests[start:end], p == 0, p+1, pageCount))
		}
	}

	fontObj := 3 + 2*len(pages)
	var out strings.Builder
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, fontObj+1)
	writeObj := func(num int, body string) {
		offsets = append(offsets, out.Len())
		out.WriteString(strconv.Itoa(num))
		out.WriteString(" 0 obj\n")
		out.WriteString(body)
		out.WriteString("\nendobj\n")
	}

	kids := make([]string, 0, len(pages))
	for i := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", 3+2*i))
	}
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)))
	for i, content := range pages {
		pageNum := 3 + 2*i
		contentNum := pageNum + 1
		writeObj(pageNum, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>",
			pageW, pageH, fontObj, contentNum))
		writeObj(contentNum, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	}
	writeObj(fontObj, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")

	xrefStart := out.Len()
	out.WriteString("xref\n0 ")
	out.WriteString(strconv.Itoa(len(offsets) + 1))
	out.WriteString("\n0000000000 65535 f \n")
	for _, off := range offsets {
		out.WriteString(fmt.Sprintf("%010d 00000 n \n", off))
	}
	out.WriteString("trailer\n<< /Size ")
	out.WriteString(strconv.Itoa(len(offsets) + 1))
	out.WriteString(" /Root 1 0 R >>\nstartxref\n")
	out.WriteString(strconv.Itoa(xrefStart))
	out.WriteString("\n%%EOF\n")
	return []byte(out.String())
}

func pdfEscape(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if r > 255 {
			r = '?'
		}
		switch r {
		case '\\':
			sb.WriteString(`\\`)
		case '(':
			sb.WriteString(`\(`)
		case ')':
			sb.WriteString(`\)`)
		case '\n', '\r':
			sb.WriteString(" ")
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
