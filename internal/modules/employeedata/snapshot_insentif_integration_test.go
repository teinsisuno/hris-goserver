package employeedata

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestRefreshSnapshotsInsentif -v
// HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestRefreshSnapshotsSalaryAtPeriodEnd -v
func TestRefreshSnapshotsSalaryAtPeriodEnd(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	now := time.Now().Format("2006-01-02 15:04:05")
	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	year := 5000 + int(suffix%4000)

	wbCode := "ZEW" + tag
	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ End WB', 'branch', 1, ?, ?)`, uuid4(), wbCode, now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	start := fmt.Sprintf("%04d-12-25", year-1)
	end := fmt.Sprintf("%04d-01-24", year)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (?, ?, ?, 1, 'active', ?, ?, 1, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ End %d", year), year, start, end, now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = 1`, year).Scan(&periodID)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (?, ?, ?, 12, 'inactive', ?, ?, 0, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ Des %d", year-1), year-1,
		fmt.Sprintf("%04d-11-25", year-1), fmt.Sprintf("%04d-12-24", year-1), now, now).Error; err != nil {
		t.Fatalf("insert dec period: %v", err)
	}
	var decPeriodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = 12`, year-1).Scan(&decPeriodID)

	empCode := "ZEE" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ End Karyawan', 1, ?, ?)`, uuid4(), empCode, now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)

	gajiCode := fmt.Sprintf("ZZEG_%d", suffix)
	insCode := fmt.Sprintf("ZZEI_%d", suffix)
	var compIDs []int64
	for _, c := range []struct{ code, kolom string }{{gajiCode, "gaji_pokok"}, {insCode, "insentif"}} {
		if err := gdb.Exec(`INSERT INTO salary_components
			(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
			VALUES (?, ?, 'ZZ End Comp', 'allowance', 1, 1, 0, 'konektor', ?, 1, ?, ?)`,
			uuid4(), c.code, `{"kolom":"`+c.kolom+`"}`, now, now).Error; err != nil {
			t.Fatalf("insert component: %v", err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM salary_components WHERE code = ?`, c.code).Scan(&id)
		compIDs = append(compIDs, id)
	}
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 2595368, 0, ?, ?, ?)`,
		uuid4(), empID, fmt.Sprintf("%04d-01-01", year-1), now, now).Error; err != nil {
		t.Fatalf("insert old salary: %v", err)
	}
	var oldSalaryID int64
	gdb.Raw(`SELECT id FROM employee_salaries WHERE employee_id = ? AND effective_date = ?`,
		empID, fmt.Sprintf("%04d-01-01", year-1)).Scan(&oldSalaryID)
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 3254225, 381058, ?, ?, ?)`,
		uuid4(), empID, fmt.Sprintf("%04d-01-01", year), now, now).Error; err != nil {
		t.Fatalf("insert new salary: %v", err)
	}
	var newSalaryID int64
	gdb.Raw(`SELECT id FROM employee_salaries WHERE employee_id = ? AND effective_date = ?`,
		empID, fmt.Sprintf("%04d-01-01", year)).Scan(&newSalaryID)
	for _, pid := range []int64{decPeriodID, periodID} {
		for _, compID := range compIDs {
			if err := gdb.Exec(`INSERT INTO employee_salary_components
				(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, compID, pid, now, now).Error; err != nil {
				t.Fatalf("insert entitlement: %v", err)
			}
		}
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, manual_insentif, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, ?, ?)`, uuid4(), empID, periodID, wbID, now, now).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}
	var memberID int64
	gdb.Raw(`SELECT id FROM employee_period_members WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&memberID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM salary_components WHERE id IN ?`, compIDs)
		gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id IN ?`, []int64{decPeriodID, periodID})
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})

	p := &payPeriod{ID: periodID, StartDate: start, EndDate: end, IsSplit: true}
	if _, err := h.refreshSnapshotsForRows(gdb, p, []periodMemberRef{{ID: memberID, EmployeeID: empID}}); err != nil {
		t.Fatalf("refreshSnapshotsForRows: %v", err)
	}
	var raw string
	gdb.Raw(`SELECT salary_snapshot FROM employee_period_members WHERE id = ?`, memberID).Scan(&raw)
	var sal salarySnapshot
	if err := json.Unmarshal([]byte(raw), &sal); err != nil {
		t.Fatalf("decode snapshot %q: %v", raw, err)
	}
	if sal.SalaryRecordID != newSalaryID {
		t.Errorf("salary_record_id = %d, want %d", sal.SalaryRecordID, newSalaryID)
	}
	if got, ok := sal.componentValue(gajiCode); !ok || got != 3254225 {
		t.Errorf("gaji pokok snapshot = %v (ok=%v), want 3254225", got, ok)
	}
	if got, ok := sal.componentValue(insCode); !ok || got != 381058 {
		t.Errorf("insentif snapshot = %v (ok=%v), want 381058", got, ok)
	}
	if len(sal.Segments) != 2 {
		t.Fatalf("segments = %d, want 2", len(sal.Segments))
	}
	segA, segB := sal.Segments[0], sal.Segments[1]
	if segA.Key != "A" || segA.StartDate != start || segA.EndDate != fmt.Sprintf("%04d-12-31", year-1) {
		t.Errorf("segment A metadata = %+v", segA)
	}
	if segA.SalaryRecordID != oldSalaryID {
		t.Errorf("segment A salary_record_id = %d, want %d", segA.SalaryRecordID, oldSalaryID)
	}
	if got, _ := segA.componentValue(gajiCode); got != 2595368 {
		t.Errorf("segment A gaji pokok = %v, want 2595368", got)
	}
	if got, _ := segA.componentValue(insCode); got != 0 {
		t.Errorf("segment A insentif = %v, want 0", got)
	}
	if segB.Key != "B" || segB.StartDate != fmt.Sprintf("%04d-01-01", year) || segB.EndDate != end {
		t.Errorf("segment B metadata = %+v", segB)
	}
	if segB.SalaryRecordID != newSalaryID {
		t.Errorf("segment B salary_record_id = %d, want %d", segB.SalaryRecordID, newSalaryID)
	}
	if got, _ := segB.componentValue(gajiCode); got != 3254225 {
		t.Errorf("segment B gaji pokok = %v, want 3254225", got)
	}
	if got, _ := segB.componentValue(insCode); got != 381058 {
		t.Errorf("segment B insentif = %v, want 381058", got)
	}
	// salaryNominalAt memakai tanggal yang diminta: 28 Des masih record 2026, 5 Jan record 2027.
	if got := h.salaryNominalAt(empID, fmt.Sprintf("%04d-12-28", year-1), gajiCode); got != 2595368 {
		t.Errorf("salaryNominalAt 28 Des = %v, want 2595368", got)
	}
	if got := h.salaryNominalAt(empID, fmt.Sprintf("%04d-01-05", year), gajiCode); got != 3254225 {
		t.Errorf("salaryNominalAt 5 Jan = %v, want 3254225", got)
	}
}

func TestRefreshSnapshotsInsentif(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	now := time.Now().Format("2006-01-02 15:04:05")
	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	year := 2000 + int(suffix%4000)
	month := int(suffix%12) + 1

	wbCode := "ZIW" + tag
	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Insentif WB', 'branch', 1, ?, ?)`, uuid4(), wbCode, now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ Insentif %d-%d", year, month), year, month,
		fmt.Sprintf("%04d-%02d-01", year, month), fmt.Sprintf("%04d-%02d-28", year, month), now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)

	empCode := "ZIE" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, 'ZZ Insentif Karyawan', 1, ?, ?)`,
		uuid4(), empCode, fmt.Sprintf("95%d", suffix%10000000), now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)

	gajiCode := fmt.Sprintf("ZZ_INS_GAJI_%d", suffix)
	insentifCode := fmt.Sprintf("ZZ_INS_INSENTIF_%d", suffix)
	for _, c := range []struct {
		code, name, kolom string
		urutan            int
	}{
		{gajiCode, "Gaji Insentif", "gaji_pokok", 1},
		{insentifCode, "Insentif", "insentif", 2},
	} {
		if err := gdb.Exec(`INSERT INTO salary_components
			(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
			VALUES (?, ?, ?, 'allowance', 1, 1, 0, 'konektor', ?, ?, ?, ?)`,
			uuid4(), c.code, c.name, `{"kolom":"`+c.kolom+`"}`, c.urutan, now, now).Error; err != nil {
			t.Fatalf("insert component %s: %v", c.code, err)
		}
	}
	var compIDs []int64
	gdb.Raw(`SELECT id FROM salary_components WHERE code IN ? ORDER BY urutan`, []string{gajiCode, insentifCode}).Scan(&compIDs)
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 4000000, 100000, ?, ?, ?)`,
		uuid4(), empID, fmt.Sprintf("%04d-%02d-01", year, month), now, now).Error; err != nil {
		t.Fatalf("insert salary: %v", err)
	}
	for _, compID := range compIDs {
		if err := gdb.Exec(`INSERT INTO employee_salary_components
			(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, compID, periodID, now, now).Error; err != nil {
			t.Fatalf("insert entitlement: %v", err)
		}
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, manual_insentif, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, ?, ?)`, uuid4(), empID, periodID, wbID, now, now).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}
	var memberID int64
	gdb.Raw(`SELECT id FROM employee_period_members WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&memberID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM salary_components WHERE id IN ?`, compIDs)
		gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})

	p := &payPeriod{ID: periodID, StartDate: fmt.Sprintf("%04d-%02d-01", year, month), EndDate: fmt.Sprintf("%04d-%02d-28", year, month)}
	snapshotInsentif := func() float64 {
		if _, err := h.refreshSnapshotsForRows(gdb, p, []periodMemberRef{{ID: memberID, EmployeeID: empID}}); err != nil {
			t.Fatalf("refreshSnapshotsForRows: %v", err)
		}
		var raw string
		gdb.Raw(`SELECT salary_snapshot FROM employee_period_members WHERE id = ?`, memberID).Scan(&raw)
		var sal salarySnapshot
		if err := json.Unmarshal([]byte(raw), &sal); err != nil {
			t.Fatalf("decode salary snapshot %q: %v", raw, err)
		}
		for _, c := range sal.Components {
			if strings.EqualFold(c.Code, insentifCode) {
				return c.Nominal
			}
		}
		t.Fatalf("snapshot has no insentif component: %s", raw)
		return 0
	}

	if got := snapshotInsentif(); got != 100000 {
		t.Fatalf("manual 0 should fall back to hak komponen 100000, got %v", got)
	}
	if err := gdb.Exec(`UPDATE employee_period_members SET manual_insentif = 250000 WHERE id = ?`, memberID).Error; err != nil {
		t.Fatalf("set manual_insentif: %v", err)
	}
	if got := snapshotInsentif(); got != 250000 {
		t.Fatalf("manual 250000 should override hak komponen, got %v", got)
	}
}
