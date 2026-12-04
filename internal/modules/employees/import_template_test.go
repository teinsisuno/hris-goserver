package employees

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestShippedImportTemplatesHaveContractTypeColumn(t *testing.T) {
	for _, name := range []string{
		"template_import_karyawan.xlsx",
		"template_import_karyawan_2026.xlsx",
	} {
		path := filepath.Join("..", "..", "..", "web", "public", "templates", name)
		f, err := excelize.OpenFile(path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			t.Fatalf("%s: tidak ada sheet", name)
		}
		header, err := f.GetCellValue(sheets[0], "AE1")
		if err != nil {
			t.Fatalf("%s AE1: %v", name, err)
		}
		if strings.TrimSpace(header) == "" {
			t.Fatalf("%s: kolom AE belum punya header Tipe Kontrak", name)
		}
		f.Close()
	}
}
