package pph

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type xlsxCell = any

type xlsxSheet struct {
	Name string
	Rows [][]xlsxCell
}

// writeXLSX menulis satu sheet. Bentuk berkas dan gaya sel tidak berubah dari
// versi sebelumnya supaya ekspor karyawan tetap sama.
func writeXLSX(w http.ResponseWriter, filename, sheetName string, rows [][]xlsxCell) {
	writeXLSXMulti(w, filename, []xlsxSheet{{Name: sheetName, Rows: rows}})
}

// writeXLSXMulti menulis beberapa sheet dalam satu berkas. Dipakai ekspor
// Laporan Tahunan supaya sheet non karyawan ikut tanpa mengubah sheet karyawan.
func writeXLSXMulti(w http.ResponseWriter, filename string, sheets []xlsxSheet) {
	if len(sheets) == 0 {
		sheets = []xlsxSheet{{Name: "Sheet1"}}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	add := func(name, content string) {
		f, err := zw.Create(name)
		if err != nil {
			return
		}
		_, _ = f.Write([]byte(content))
	}

	contentTypes := &strings.Builder{}
	contentTypes.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
`)
	for i := range sheets {
		contentTypes.WriteString(fmt.Sprintf(
			`<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`+"\n", i+1))
	}
	contentTypes.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
</Types>`)
	add("[Content_Types].xml", contentTypes.String())

	add("_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`)

	workbook := &strings.Builder{}
	workbook.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets>`)
	workbookRels := &strings.Builder{}
	workbookRels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, sheet := range sheets {
		name := sheet.Name
		if strings.TrimSpace(name) == "" {
			name = fmt.Sprintf("Sheet%d", i+1)
		}
		workbook.WriteString(fmt.Sprintf(`<sheet name="%s" sheetId="%d" r:id="rId%d"/>`,
			xmlEscape(safeSheetName(name)), i+1, i+1))
		workbookRels.WriteString(fmt.Sprintf(
			`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`,
			i+1, i+1))
	}
	workbook.WriteString(`</sheets></workbook>`)
	add("xl/workbook.xml", workbook.String())

	workbookRels.WriteString(fmt.Sprintf(
		`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`,
		len(sheets)+1))
	workbookRels.WriteString(`</Relationships>`)
	add("xl/_rels/workbook.xml.rels", workbookRels.String())

	add("xl/styles.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>
<fills count="1"><fill><patternFill patternType="none"/></fill></fills>
<borders count="1"><border/></borders>
<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
<cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs>
</styleSheet>`)

	for i, sheet := range sheets {
		var sb strings.Builder
		sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
		sb.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
		for r, row := range sheet.Rows {
			rowNum := r + 1
			sb.WriteString(`<row r="` + strconv.Itoa(rowNum) + `">`)
			for c, cell := range row {
				ref := columnName(c+1) + strconv.Itoa(rowNum)
				switch v := cell.(type) {
				case string:
					sb.WriteString(`<c r="` + ref + `" t="inlineStr"><is><t xml:space="preserve">` + xmlEscape(v) + `</t></is></c>`)
				case float64:
					sb.WriteString(`<c r="` + ref + `"><v>` + strconv.FormatFloat(v, 'f', -1, 64) + `</v></c>`)
				case int:
					sb.WriteString(`<c r="` + ref + `"><v>` + strconv.Itoa(v) + `</v></c>`)
				case int64:
					sb.WriteString(`<c r="` + ref + `"><v>` + strconv.FormatInt(v, 10) + `</v></c>`)
				default:
					if cell != nil {
						sb.WriteString(`<c r="` + ref + `" t="inlineStr"><is><t>` + xmlEscape(fmt.Sprint(cell)) + `</t></is></c>`)
					}
				}
			}
			sb.WriteString(`</row>`)
		}
		sb.WriteString(`</sheetData></worksheet>`)
		add(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), sb.String())
	}

	_ = zw.Close()

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func columnName(n int) string {
	name := ""
	for n > 0 {
		n--
		name = string(rune('A'+n%26)) + name
		n /= 26
	}
	return name
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return r.Replace(s)
}

func safeSheetName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "Sheet1"
	}
	if len(s) > 31 {
		s = s[:31]
	}
	return strings.NewReplacer(":", "_", "\\", "_", "/", "_", "?", "_", "*", "_", "[", "_", "]", "_").Replace(s)
}
