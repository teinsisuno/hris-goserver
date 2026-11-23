package misc

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"hris/internal/httpx"
)

type xlsxSheetRef struct {
	Name string `xml:"name,attr"`
	RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
}

type xlsxWorkbook struct {
	Sheets []xlsxSheetRef `xml:"sheets>sheet"`
}

type xlsxRelationships struct {
	Items []xlsxRelationship `xml:"Relationship"`
}

type xlsxRelationship struct {
	ID     string `xml:"Id,attr"`
	Target string `xml:"Target,attr"`
	Type   string `xml:"Type,attr"`
}

type xlsxSST struct {
	Items []xlsxSI `xml:"si"`
}

type xlsxSI struct {
	T    []string `xml:"t"`
	Runs []struct {
		T []string `xml:"t"`
	} `xml:"r"`
}

type xlsxSheetXML struct {
	Dimension struct {
		Ref string `xml:"ref,attr"`
	} `xml:"dimension"`
	Rows []xlsxRow `xml:"sheetData>row"`
}

type xlsxRow struct {
	R     int        `xml:"r,attr"`
	Cells []xlsxCell `xml:"c"`
}

type xlsxCell struct {
	R  string `xml:"r,attr"`
	T  string `xml:"t,attr"`
	V  string `xml:"v"`
	IS *struct {
		T    []string `xml:"t"`
		Runs []struct {
			T []string `xml:"t"`
		} `xml:"r"`
	} `xml:"is"`
}

// fmReadExcel reads a limited preview of an xlsx/xlsm workbook using only the
// standard library (the file is a zip of XML parts).
func fmReadExcel(abs, onlySheet string) (httpx.H, *httpError) {
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return nil, fail(http.StatusUnprocessableEntity, "Isi berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak.")
	}
	defer zr.Close()

	parts := map[string]*zip.File{}
	for _, f := range zr.File {
		parts[strings.TrimPrefix(f.Name, "/")] = f
	}
	readPart := func(name string, dst any, limit int64) bool {
		f, ok := parts[strings.TrimPrefix(name, "/")]
		if !ok {
			return false
		}
		if limit > 0 && f.UncompressedSize64 > uint64(limit) {
			return false
		}
		rc, err := f.Open()
		if err != nil {
			return false
		}
		defer rc.Close()
		reader := io.Reader(rc)
		if limit > 0 {
			reader = io.LimitReader(rc, limit)
		}
		return xml.NewDecoder(reader).Decode(dst) == nil
	}

	var wb xlsxWorkbook
	if !readPart("xl/workbook.xml", &wb, 8<<20) || len(wb.Sheets) == 0 {
		return nil, fail(http.StatusUnprocessableEntity, "Isi berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak.")
	}
	var rels xlsxRelationships
	_ = readPart("xl/_rels/workbook.xml.rels", &rels, 8<<20)
	relTarget := map[string]string{}
	for _, rel := range rels.Items {
		relTarget[rel.ID] = rel.Target
	}
	var sst xlsxSST
	_ = readPart("xl/sharedStrings.xml", &sst, 64<<20)
	shared := make([]string, len(sst.Items))
	for i, si := range sst.Items {
		var b strings.Builder
		for _, t := range si.T {
			b.WriteString(t)
		}
		for _, run := range si.Runs {
			for _, t := range run.T {
				b.WriteString(t)
			}
		}
		shared[i] = b.String()
	}

	names := make([]string, 0, len(wb.Sheets))
	for _, s := range wb.Sheets {
		names = append(names, s.Name)
	}
	selected := names
	if len(selected) > fmExcelMaxSheets {
		selected = selected[:fmExcelMaxSheets]
	}
	if onlySheet != "" {
		found := false
		for _, n := range names {
			if n == onlySheet {
				found = true
				break
			}
		}
		if !found {
			return nil, fail(http.StatusUnprocessableEntity, "Sheet tersebut tidak ditemukan di dalam berkas.")
		}
		selected = []string{onlySheet}
	}

	sheetIndex := map[string]int{}
	for i, s := range wb.Sheets {
		sheetIndex[s.Name] = i
	}

	sheets := make([]httpx.H, 0, len(selected))
	for _, name := range selected {
		idx := sheetIndex[name]
		ref := wb.Sheets[idx]
		target := relTarget[ref.RID]
		var part string
		switch {
		case target == "":
			part = "xl/worksheets/sheet" + strconv.Itoa(idx+1) + ".xml"
		case strings.HasPrefix(target, "/"):
			part = strings.TrimPrefix(target, "/")
		default:
			part = path.Clean("xl/" + target)
		}
		var sheet xlsxSheetXML
		if !readPart(part, &sheet, 96<<20) {
			// Some producers omit the dimension; fall back to skipping the sheet.
			sheets = append(sheets, httpx.H{
				"name": name, "rows": []any{}, "total_rows": nil, "truncated": false,
			})
			continue
		}
		totalRows := dimensionRows(sheet.Dimension.Ref)
		rows, seenMax := convertSheetRows(sheet.Rows, shared)
		if totalRows == 0 {
			totalRows = seenMax
		}
		truncated := totalRows > fmExcelMaxRows
		sheets = append(sheets, httpx.H{
			"name":       name,
			"rows":       rows,
			"total_rows": totalRows,
			"truncated":  truncated,
		})
	}

	return httpx.H{
		"sheets":        sheets,
		"sheet_names":   names,
		"loaded_sheets": len(sheets),
		"total_sheets":  len(names),
		"max_rows":      fmExcelMaxRows,
		"max_columns":   fmExcelMaxCols,
	}, nil
}

func dimensionRows(ref string) int {
	if ref == "" {
		return 0
	}
	end := ref
	if i := strings.LastIndexByte(ref, ':'); i >= 0 {
		end = ref[i+1:]
	}
	row := 0
	for _, r := range end {
		if r >= '0' && r <= '9' {
			row = row*10 + int(r-'0')
		}
	}
	return row
}

func columnIndex(ref string) int {
	col := 0
	for _, r := range ref {
		if r >= 'A' && r <= 'Z' {
			col = col*26 + int(r-'A'+1)
		} else if r >= 'a' && r <= 'z' {
			col = col*26 + int(r-'a'+1)
		} else {
			break
		}
	}
	return col - 1
}

func convertSheetRows(rows []xlsxRow, shared []string) ([]any, int) {
	// Determine the used width (max 30) and the highest row to render.
	maxCol := 0
	maxRow := 0
	for i, row := range rows {
		rowNum := row.R
		if rowNum == 0 {
			rowNum = i + 1
		}
		if rowNum > maxRow {
			maxRow = rowNum
		}
		for _, cell := range row.Cells {
			if c := columnIndex(cell.R); c+1 > maxCol {
				maxCol = c + 1
			}
		}
	}
	if maxCol > fmExcelMaxCols {
		maxCol = fmExcelMaxCols
	}
	if maxCol < 1 {
		maxCol = 1
	}
	renderRows := maxRow
	if renderRows > fmExcelMaxRows {
		renderRows = fmExcelMaxRows
	}
	table := make([][]string, renderRows)
	for i := range table {
		table[i] = make([]string, maxCol)
	}
	for i, row := range rows {
		rowNum := row.R
		if rowNum == 0 {
			rowNum = i + 1
		}
		if rowNum < 1 || rowNum > renderRows {
			continue
		}
		for _, cell := range row.Cells {
			col := columnIndex(cell.R)
			if col < 0 || col >= maxCol {
				continue
			}
			table[rowNum-1][col] = stringifyCell(cell, shared)
		}
	}
	out := make([]any, len(table))
	for i, r := range table {
		out[i] = r
	}
	return out, maxRow
}

func stringifyCell(cell xlsxCell, shared []string) string {
	switch cell.T {
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(cell.V))
		if err == nil && idx >= 0 && idx < len(shared) {
			return shared[idx]
		}
		return ""
	case "inlineStr":
		if cell.IS == nil {
			return ""
		}
		var b strings.Builder
		for _, t := range cell.IS.T {
			b.WriteString(t)
		}
		for _, run := range cell.IS.Runs {
			for _, t := range run.T {
				b.WriteString(t)
			}
		}
		return b.String()
	case "b":
		if strings.TrimSpace(cell.V) == "1" {
			return "1"
		}
		return "0"
	default:
		return cell.V
	}
}
