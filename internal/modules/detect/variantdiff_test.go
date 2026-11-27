package detect

import (
	"testing"
	"time"

	"hris/internal/modules/detect/engine"
)

func TestBuildVariantDiff(t *testing.T) {
	in := func(h, m int) *time.Time {
		v := time.Date(2026, 9, 29, h, m, 0, 0, time.Local)
		return &v
	}
	day := time.Date(2026, 9, 29, 0, 0, 0, 0, time.Local)
	pattern := []StoredSession{
		{Session: engine.Session{EmpID: 1, WorkDate: day, Seq: 1, InTime: in(8, 9), OutTime: in(20, 56)}},
		{Session: engine.Session{EmpID: 2, WorkDate: day, Seq: 1, InTime: in(8, 0), OutTime: in(17, 0)}},
		{Session: engine.Session{EmpID: 3, WorkDate: day, Seq: 1, InTime: in(8, 0), OutTime: in(20, 0)}},
	}
	roster := []StoredSession{
		{Session: engine.Session{EmpID: 1, WorkDate: day, Seq: 1, InTime: in(8, 9), OutTime: in(20, 40)}},
		{Session: engine.Session{EmpID: 2, WorkDate: day, Seq: 1, InTime: in(8, 0), OutTime: in(17, 0)}},
	}
	rows := buildVariantDiff(pattern, roster)
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want 2", rows)
	}
	if rows[0].EmployeeID != 1 || rows[1].EmployeeID != 3 {
		t.Fatalf("urutan/karyawan = %+v", rows)
	}
	if rows[0].Pattern[0].Out == rows[0].Roster[0].Out {
		t.Fatalf("selisih OUT tidak terdeteksi")
	}
	if len(rows[1].Roster) != 0 {
		t.Fatalf("sisi roster harus kosong")
	}
}
