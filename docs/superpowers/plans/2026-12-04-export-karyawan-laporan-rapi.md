# Export Daftar Karyawan Rapi + NIP dari employees.nip — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Export `/api/v1/employees/export` memakai `employees.nip` untuk kolom NIP dan menghasilkan satu sheet Excel yang rapi untuk dibaca/dicetak tanpa merusak kompatibilitas impor.

**Architecture:** Tetap satu sheet dan layout template impor (header baris 1, 30 kolom A–AD). Perubahan hanya pada sumber nilai kolom A dan penambahan styling/page setup yang tidak mengubah nilai sel. Test integrasi membuka xlsx hasil handler dan memeriksa isi serta properti sheet.

**Tech Stack:** Go, GORM, excelize v2 (`github.com/xuri/excelize/v2`), MySQL, `httptest`.

**Spec:** `docs/superpowers/specs/2026-12-04-export-karyawan-laporan-rapi-design.md`

## Global Constraints

- Tetap **satu sheet**; nama sheet `Data Karyawan`.
- Header tetap di **baris 1**, 30 kolom A–AD, nama dan urutan sama dengan `exportHeaders`.
- Kolom A (NIP) = `employees.nip`; bila NULL/kosong biarkan kosong — **jangan** fallback ke `employee_code`.
- Tidak ada baris judul, baris ringkasan, atau sheet tambahan.
- Tidak mengubah logika impor, nama/urutan kolom, dan isi tanggal (`YYYY-MM-DD`).
- Styling tidak boleh mengubah nilai sel; teks NIP/NIK/rekening/BPJS harus tetap string.
- Jangan commit atau push kecuali pengguna memintanya.

## Review Focus

- NIP berawalan nol (`00123`) tetap tersimpan sebagai teks dan tidak berubah saat diimpor ulang — Task 1.
- NIP yang terlihat angka (`9000123`) tidak menjadi sel numerik — Task 1.
- Karyawan tanpa NIP (`NULL`) menghasilkan sel kosong, bukan `employee_code` — Task 1.
- Hasil tanpa karyawan (filter tidak cocok) tetap file xlsx valid: header ada, styling/cetak terpasang, tidak panic — Task 2.
- Header dan jumlah sheet tidak berubah sehingga importer tetap membaca template — Task 1.

---

### Task 1: NIP dari employees.nip + format teks

**Files:**
- Modify: `internal/modules/employees/export.go` (nilai `values[0]`, `textColumns`)
- Test: `internal/modules/employees/export_test.go` (create)

**Interfaces:**
- Consumes: `handler.export`, `exportHeaders`, `employeeRow.Nip` (`sql.NullString`), helper `uuid4()`.
- Produces: test helpers `exportTestHandler`, `seedExportEmployee`, `exportSheet`, `rowByName` yang dipakai lagi di Task 2.

- [ ] **Step 1: Write the failing test**

Create `internal/modules/employees/export_test.go`:

```go
package employees

import (
	"bytes"
	"fmt"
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestExportUsesEmployeeNip -v`
Expected: FAIL — `NIP = "ITX-A-..."` (employee_code), want the `nip` value.

- [ ] **Step 3: Implement NIP source and text format**

In `internal/modules/employees/export.go`:

```go
values := make([]any, 30)
if row.Nip.Valid {
	values[0] = row.Nip.String
}
values[1] = row.Name
```

And add column A to the text columns:

```go
textColumns := map[int]bool{0: true, 3: true, 17: true, 27: true, 28: true} // A, D, R, AB, AC
```

- [ ] **Step 4: Run test to verify it passes**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestExportUsesEmployeeNip -v`
Expected: PASS.

- [ ] **Step 5: Build**

Run: `go build ./internal/modules/employees`
Expected: exit 0, no output.

---

### Task 2: Styling laporan + pengaturan cetak

**Files:**
- Modify: `internal/modules/employees/export.go` (setelah baris data ditulis, sebelum `Write`)
- Test: `internal/modules/employees/export_test.go` (extend; helpers dari Task 1)

**Interfaces:**
- Consumes: `exportSheet`, `seedExportEmployee`, `exportTestHandler` (Task 1); `exportHeaders`.
- Produces: `applyExportLayout(file *excelize.File, sheet string, lastRow int)` (unexported, file `export.go`).

- [ ] **Step 1: Write the failing layout tests**

Append ke `internal/modules/employees/export_test.go`:

```go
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

	hf, err := f.GetHeaderFooter(sheet)
	if err != nil {
		t.Fatalf("header/footer: %v", err)
	}
	if hf == nil || !strings.Contains(hf.OddFooter, "&P") || !strings.Contains(hf.OddFooter, "&N") {
		t.Errorf("footer = %+v, want page numbers (&P/&N)", hf)
	}

	printTitles := false
	for _, dn := range f.GetDefinedName() {
		if dn.Name == "Print_Titles" && strings.Contains(dn.RefersTo, "$1:$1") {
			printTitles = true
		}
	}
	if !printTitles {
		t.Errorf("Print_Titles $1:$1 not defined")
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
```

Tambahkan import `archive/zip` dan `io` ke file test.

- [ ] **Step 2: Run tests to verify they fail**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run 'TestExportReportLayout|TestExportEmptyResultStillValid' -v`
Expected: FAIL — freeze false, tidak ada autofilter, footer kosong, `Print_Titles` tidak ada.

- [ ] **Step 3: Implement `applyExportLayout`**

Di `internal/modules/employees/export.go`, setelah loop data dan sebelum header response:

```go
h.applyExportLayout(file, sheet, len(rows)+1)
```

Tambahkan ke file yang sama:

```go
var exportColumnWidths = map[string]float64{
	"A": 14, "B": 28, "C": 5, "D": 20, "E": 16, "F": 14, "G": 12, "H": 8,
	"I": 40, "J": 24, "K": 14, "L": 14, "M": 14, "N": 16, "O": 18, "P": 16,
	"Q": 18, "R": 20, "S": 24, "T": 18, "U": 16, "V": 10, "W": 18, "X": 24,
	"Y": 10, "Z": 16, "AA": 14, "AB": 18, "AC": 18, "AD": 10,
}

var exportMoneyColumns = []string{"K", "L", "M"}

func (h *handler) applyExportLayout(file *excelize.File, sheet string, lastRow int) {
	thin := []excelize.Border{
		{Type: "left", Color: "D9D9D9", Style: 1},
		{Type: "right", Color: "D9D9D9", Style: 1},
		{Type: "top", Color: "D9D9D9", Style: 1},
		{Type: "bottom", Color: "D9D9D9", Style: 1},
	}

	headerStyle, _ := file.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F4E79"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border:    thin,
	})
	bodyStyle, _ := file.NewStyle(&excelize.Style{
		Border:    thin,
		Alignment: &excelize.Alignment{Vertical: "top"},
	})
	numFmt := "#,##0"
	moneyStyle, _ := file.NewStyle(&excelize.Style{
		Border:       thin,
		Alignment:    &excelize.Alignment{Vertical: "top", Horizontal: "right"},
		CustomNumFmt: &numFmt,
	})

	_ = file.SetCellStyle(sheet, "A1", "AD1", headerStyle)
	_ = file.SetRowHeight(sheet, 1, 32)
	if lastRow >= 2 {
		_ = file.SetCellStyle(sheet, "A2", fmt.Sprintf("AD%d", lastRow), bodyStyle)
		for _, col := range exportMoneyColumns {
			_ = file.SetCellStyle(sheet, fmt.Sprintf("%s2", col), fmt.Sprintf("%s%d", col, lastRow), moneyStyle)
		}
	}

	for col, width := range exportColumnWidths {
		_ = file.SetColWidth(sheet, col, col, width)
	}

	_ = file.SetPanes(sheet, &excelize.Panes{
		Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
		Selection: []excelize.Selection{{Pane: "bottomLeft", ActiveCell: "A2", SQRef: "A2"}},
	})
	_ = file.AutoFilter(sheet, fmt.Sprintf("A1:AD%d", lastRow), nil)

	landscape := "landscape"
	fitWidth, fitHeight, a4 := 1, 0, 9
	_ = file.SetPageLayout(sheet, &excelize.PageLayoutOptions{
		Size: &a4, Orientation: &landscape, FitToWidth: &fitWidth, FitToHeight: &fitHeight,
	})
	left, right, top, bottom := 0.4, 0.4, 0.6, 0.6
	_ = file.SetPageMargins(sheet, &excelize.PageLayoutMarginsOptions{
		Left: &left, Right: &right, Top: &top, Bottom: &bottom,
	})
	_ = file.SetHeaderFooter(sheet, &excelize.HeaderFooterOptions{
		OddFooter: "&L&D&R Halaman &P dari &N",
	})
	_ = file.SetDefinedName(&excelize.DefinedName{
		Name: "Print_Titles", RefersTo: fmt.Sprintf("'%s'!$1:$1", sheet),
	})
	_ = file.SetDefinedName(&excelize.DefinedName{
		Name: "Print_Area", RefersTo: fmt.Sprintf("'%s'!$A$1:$AD$%d", sheet, lastRow),
	})
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run 'TestExport' -v`
Expected: PASS untuk ketiga test export.

- [ ] **Step 5: Run package and full build**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees`
Expected: PASS.

Run: `go build ./...`
Expected: exit 0, no output.
