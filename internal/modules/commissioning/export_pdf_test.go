package commissioning

import (
	"bytes"
	"testing"
)

func TestBuildSessionPDF(t *testing.T) {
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
					DevStatus: ItemPass, HRStatus: ItemPending, DevNote: "catatan dev",
				}},
			}},
		}},
	}
	data, err := BuildSessionPDF(detail)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatal("bukan PDF")
	}
	if !bytes.Contains(data, []byte("DRAFT")) {
		t.Fatal("sesi belum selesai harus menampilkan DRAFT")
	}
	if !bytes.Contains(data, []byte("catatan dev")) {
		t.Fatal("catatan item harus tampil di PDF")
	}
}
