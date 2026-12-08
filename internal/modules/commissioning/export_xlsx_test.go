package commissioning

import "testing"

func TestBuildSessionXLSXSheets(t *testing.T) {
	detail := SessionDetail{
		Session: Session{
			UUID: "s-1", Title: "Core", TemplateCode: "core", TemplateVersion: 1, Status: StatusInProgress,
		},
		Sections: []SectionView{{
			No: 1, Title: "Dashboard",
			Pages: []PageView{{
				No: "1.1", Title: "Login",
				Items: []SessionItem{{
					PageNo: "1.1", PageTitle: "Login", ProcessText: "Login",
					DevStatus: ItemPass, HRStatus: ItemPending,
				}},
			}},
		}},
	}
	f, err := BuildSessionXLSX(detail)
	if err != nil {
		t.Fatal(err)
	}
	for _, sheet := range []string{"Ringkasan", "Checklist", "Temuan", "Tanda Tangan"} {
		if idx, _ := f.GetSheetIndex(sheet); idx < 0 {
			t.Errorf("sheet %s tidak ada", sheet)
		}
	}
	if value, _ := f.GetCellValue("Ringkasan", "B3"); value != "DRAFT" {
		t.Fatalf("status dokumen = %q, want DRAFT", value)
	}
}
