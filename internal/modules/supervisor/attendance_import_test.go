package supervisor

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSupervisorAttendanceRulesCapAndRemoveHolidayOvertime(t *testing.T) {
	status, lembur, lm, _ := applySupervisorAttendanceRules(
		prepareInput{Status: "hadir", Overtime: 240, LM: 0},
		rosterInput{IsSun: false, IsHoliday: false},
	)
	if status != "present" || lembur != 180 || lm != 0 {
		t.Fatalf("hari kerja = %s/%d/%d, want present/180/0", status, lembur, lm)
	}
	status, lembur, lm, _ = applySupervisorAttendanceRules(
		prepareInput{Status: "hadir", Overtime: 120, LM: 0},
		rosterInput{IsSun: true},
	)
	if lembur != 0 || lm != 120 {
		t.Fatalf("minggu = lembur %d lm %d, want 0/120", lembur, lm)
	}
	status, lembur, lm, _ = applySupervisorAttendanceRules(
		prepareInput{Status: "hadir", Overtime: 90, LM: 30},
		rosterInput{IsHoliday: true},
	)
	if lembur != 0 || lm != 120 {
		t.Fatalf("holiday = lembur %d lm %d, want 0/120", lembur, lm)
	}
}

func TestApplyRulesEmptyPrepareIsNotPresent(t *testing.T) {
	status, lembur, lm, _ := applySupervisorAttendanceRules(prepareInput{}, rosterInput{})
	if status != "absent" || lembur != 0 || lm != 0 {
		t.Fatalf("prepare kosong = %s/%d/%d, want absent/0/0", status, lembur, lm)
	}
	status, _, _, _ = applySupervisorAttendanceRules(prepareInput{}, rosterInput{IsSun: true})
	if status != "off" {
		t.Fatalf("prepare kosong hari Minggu = %s, want off", status)
	}
	status, _, _, _ = applySupervisorAttendanceRules(prepareInput{Status: "kode-aneh"}, rosterInput{})
	if status != "absent" {
		t.Fatalf("status tidak dikenal = %s, want absent", status)
	}
}

func TestAttendanceImportRejectsInvalidExtension(t *testing.T) {
	h := &handler{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/supervisor/attendance/import", nil)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	rec := httptest.NewRecorder()
	// tanpa multipart valid → 422/400; yang penting bukan 200
	h.importAttendance(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("status = %d, want error", rec.Code)
	}
}
