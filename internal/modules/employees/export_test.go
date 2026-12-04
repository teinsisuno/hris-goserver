package employees

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func exportTestHandler(t *testing.T) (*gorm.DB, *handler) {
	t.Helper()
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	return gdb, &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
}

func seedExportEmployee(t *testing.T, gdb *gorm.DB, code, nip, name string) int64 {
	t.Helper()
	var nipVal any
	if nip != "" {
		nipVal = nip
	}
	if err := gdb.Exec(`INSERT INTO employees
		(uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, NOW(), NOW())`, uuid4(), code, nipVal, name).Error; err != nil {
		t.Fatalf("employee: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&id)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employees WHERE id = ?`, id) })
	return id
}

func exportSheet(t *testing.T, h *handler, query string) (*excelize.File, []byte, []string, [][]string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/employees/export?"+query, nil)
	h.export(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export -> %d %s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.Bytes()
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	sheets := f.GetSheetList()
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	return f, raw, sheets, rows
}

func rowByName(rows [][]string, name string) []string {
	for _, row := range rows[1:] {
		if len(row) > 1 && row[1] == name {
			return row
		}
	}
	return nil
}

func TestExportUsesEmployeeNip(t *testing.T) {
	gdb, h := exportTestHandler(t)
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	nip := "00" + suffix // leading zeros: must stay text
	nameWith := "ZZ Export NIP " + suffix
	nameNull := "ZZ Export No NIP " + suffix
	seedExportEmployee(t, gdb, "ITX-A-"+suffix, nip, nameWith)
	seedExportEmployee(t, gdb, "ITX-B-"+suffix, "", nameNull)

	_, _, sheets, rows := exportSheet(t, h, "all_work_bases=1")

	if len(sheets) != 1 {
		t.Fatalf("sheets = %v, want exactly 1", sheets)
	}
	if len(rows) == 0 || len(rows[0]) != len(exportHeaders) {
		t.Fatalf("header row = %v, want %d columns", rows[0], len(exportHeaders))
	}
	for i, want := range exportHeaders {
		if rows[0][i] != want {
			t.Fatalf("header %d = %q, want %q", i, rows[0][i], want)
		}
	}

	withRow := rowByName(rows, nameWith)
	if withRow == nil {
		t.Fatalf("row %q not found", nameWith)
	}
	if withRow[0] != nip {
		t.Errorf("NIP = %q, want %q (employees.nip, not employee_code)", withRow[0], nip)
	}

	nullRow := rowByName(rows, nameNull)
	if nullRow == nil {
		t.Fatalf("row %q not found", nameNull)
	}
	if strings.TrimSpace(nullRow[0]) != "" {
		t.Errorf("NIP NULL = %q, want blank", nullRow[0])
	}
}

func TestExportReportLayout(t *testing.T) {
	gdb, h := exportTestHandler(t)
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	seedExportEmployee(t, gdb, "ITX-L-"+suffix, "9000"+suffix, "ZZ Export Layout "+suffix)

	f, raw, sheets, rows := exportSheet(t, h, "all_work_bases=1")
	sheet := sheets[0]
	lastRow := len(rows)

	panes, err := f.GetPanes(sheet)
	if err != nil {
		t.Fatalf("panes: %v", err)
	}
	if !panes.Freeze || panes.TopLeftCell != "A2" {
		t.Errorf("freeze = %v topLeft = %q, want frozen at A2", panes.Freeze, panes.TopLeftCell)
	}

	layout, err := f.GetPageLayout(sheet)
	if err != nil {
		t.Fatalf("page layout: %v", err)
	}
	if layout.Orientation == nil || *layout.Orientation != "landscape" {
		t.Errorf("orientation = %v, want landscape", layout.Orientation)
	}
	if layout.FitToWidth == nil || *layout.FitToWidth != 1 {
		t.Errorf("fitToWidth = %v, want 1", layout.FitToWidth)
	}
	props, err := f.GetSheetProps(sheet)
	if err != nil {
		t.Fatalf("sheet props: %v", err)
	}
	if props.FitToPage == nil || !*props.FitToPage {
		t.Errorf("fitToPage = %v, want true so fitToWidth is honored", props.FitToPage)
	}

	hf, err := f.GetHeaderFooter(sheet)
	if err != nil {
		t.Fatalf("header/footer: %v", err)
	}
	if hf == nil || !strings.Contains(hf.OddFooter, "&P") || !strings.Contains(hf.OddFooter, "&N") {
		t.Errorf("footer = %+v, want page numbers (&P/&N)", hf)
	}

	printTitles, printArea := false, false
	for _, dn := range f.GetDefinedName() {
		if dn.Scope != sheet {
			continue
		}
		if dn.Name == "_xlnm.Print_Titles" && strings.Contains(dn.RefersTo, "$1:$1") {
			printTitles = true
		}
		if dn.Name == "_xlnm.Print_Area" && strings.Contains(dn.RefersTo, "$A$1:$AD$") {
			printArea = true
		}
	}
	if !printTitles {
		t.Errorf("_xlnm.Print_Titles $1:$1 not defined")
	}
	if !printArea {
		t.Errorf("_xlnm.Print_Area $A$1:$AD$ not defined")
	}

	headerStyleID, _ := f.GetCellStyle(sheet, "A1")
	headerStyle, _ := f.GetStyle(headerStyleID)
	if headerStyle.Font == nil || !headerStyle.Font.Bold {
		t.Errorf("header font not bold: %+v", headerStyle.Font)
	}
	if len(headerStyle.Fill.Color) == 0 || headerStyle.Fill.Color[0] != "1F4E79" {
		t.Errorf("header fill = %v, want 1F4E79", headerStyle.Fill.Color)
	}

	moneyStyleID, _ := f.GetCellStyle(sheet, fmt.Sprintf("K%d", lastRow))
	moneyStyle, _ := f.GetStyle(moneyStyleID)
	if moneyStyle.CustomNumFmt == nil || *moneyStyle.CustomNumFmt != "#,##0" {
		t.Errorf("money format = %v, want #,##0", moneyStyle.CustomNumFmt)
	}

	if !zipContains(t, raw, "xl/worksheets/sheet1.xml", "<autoFilter") {
		t.Errorf("worksheet XML has no <autoFilter>")
	}
}

func TestExportEmptyResultStillValid(t *testing.T) {
	_, h := exportTestHandler(t)
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)

	f, _, sheets, rows := exportSheet(t, h, "all_work_bases=1&search=ZZ-NO-MATCH-"+suffix)
	sheet := sheets[0]
	if len(rows) != 1 || len(rows[0]) != len(exportHeaders) {
		t.Fatalf("empty export rows = %d, want header only", len(rows))
	}

	panes, _ := f.GetPanes(sheet)
	if !panes.Freeze {
		t.Errorf("empty export: header not frozen")
	}
	layout, _ := f.GetPageLayout(sheet)
	if layout.Orientation == nil || *layout.Orientation != "landscape" {
		t.Errorf("empty export: orientation = %v, want landscape", layout.Orientation)
	}
}

func zipContains(t *testing.T, raw []byte, name, needle string) bool {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	for _, zf := range zr.File {
		if zf.Name != name {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return strings.Contains(string(data), needle)
	}
	return false
}
