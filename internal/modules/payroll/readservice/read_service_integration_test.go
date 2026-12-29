package readservice

import (
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll/readservice -run TestPayrollGroupLabelIntegration -v
func TestPayrollGroupLabelIntegration(t *testing.T) {
	if os.Getenv("HRIS_PAYROLL_IT") != "1" {
		t.Skip("set HRIS_PAYROLL_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	rs := NewReadService(gdb)
	label, err := rs.PayrollGroupLabel()
	if err != nil {
		t.Fatalf("label: %v", err)
	}
	if label != "base_group_karyawan" {
		t.Fatalf("label = %q, want base_group_karyawan", label)
	}

	var memberIDs []int64
	if err := gdb.Table("employee_period_members").
		Where("pay_period_id = ? AND work_base_id = ?", 11, 1).
		Pluck("employee_id", &memberIDs).Error; err != nil {
		t.Fatalf("members: %v", err)
	}
	codes, err := rs.GroupCodes(memberIDs)
	if err != nil {
		t.Fatalf("codes: %v", err)
	}
	included := map[string]bool{"ALL IN": true, "DRIVER": true, "AUTO SPV": true, "SECURITY": true, "PRODUKSI": true}
	count := 0
	for _, code := range codes {
		if included[code] {
			count++
		}
	}
	if count != 149 {
		t.Fatalf("included = %d, want 149 (members=%d)", count, len(memberIDs))
	}
}

func TestSalaryValuesManualInsentif(t *testing.T) {
	if os.Getenv("HRIS_PAYROLL_IT") != "1" {
		t.Skip("set HRIS_PAYROLL_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	rs := NewReadService(gdb)
	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	year := 2000 + int(suffix%4000)
	month := int(suffix%12) + 1
	now := time.Now().Format("2006-01-02 15:04:05")
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		rsTestUUID(), fmt.Sprintf("ZZ MI %d-%d", year, month), year, month,
		fmt.Sprintf("%04d-%02d-01", year, month), fmt.Sprintf("%04d-%02d-28", year, month), now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)
	compCode := "ZZMI" + tag
	if err := gdb.Exec(`INSERT INTO salary_components
		(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
		VALUES (?, ?, 'Insentif Manual Test', 'allowance', 1, 1, 0, 'konektor', '{"kolom":"insentif"}', 1, ?, ?)`,
		rsTestUUID(), compCode, now, now).Error; err != nil {
		t.Fatalf("insert component: %v", err)
	}
	var compID int64
	gdb.Raw(`SELECT id FROM salary_components WHERE code = ?`, compCode).Scan(&compID)

	empIDs := []int64{}
	for i, manual := range []float64{250000, -1, 0} {
		code := fmt.Sprintf("ZMI%d%s", i, tag)
		if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
			VALUES (?, ?, 'ZZ MI Karyawan', 1, ?, ?)`, rsTestUUID(), code, now, now).Error; err != nil {
			t.Fatalf("insert employee: %v", err)
		}
		var empID int64
		gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&empID)
		empIDs = append(empIDs, empID)
		if err := gdb.Exec(`INSERT INTO employee_salaries
			(uuid, employee_id, gaji_pokok, insentif, effective_date, created_at, updated_at)
			VALUES (?, ?, 4000000, 100000, ?, ?, ?)`,
			rsTestUUID(), empID, fmt.Sprintf("%04d-%02d-01", year, month), now, now).Error; err != nil {
			t.Fatalf("insert salary: %v", err)
		}
		if err := gdb.Exec(`INSERT INTO employee_salary_components
			(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, rsTestUUID(), empID, compID, periodID, now, now).Error; err != nil {
			t.Fatalf("insert entitlement: %v", err)
		}
		if manual >= 0 {
			if err := gdb.Exec(`INSERT INTO employee_period_members
				(uuid, employee_id, pay_period_id, work_base_id, manual_insentif, created_at, updated_at)
				VALUES (?, ?, ?, NULL, ?, ?, ?)`, rsTestUUID(), empID, periodID, manual, now, now).Error; err != nil {
				t.Fatalf("insert member: %v", err)
			}
		}
	}
	t.Cleanup(func() {
		for _, empID := range empIDs {
			gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
			gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
			gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
			gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		}
		gdb.Exec(`DELETE FROM salary_components WHERE id = ?`, compID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
	})

	values, err := rs.SalaryValuesBatch(empIDs, periodID)
	if err != nil {
		t.Fatalf("SalaryValuesBatch: %v", err)
	}
	code := strings.ToUpper(compCode)
	if got := values[empIDs[0]][code]; got != 250000 {
		t.Errorf("with member manual_insentif: value = %v, want 250000", got)
	}
	if got := values[empIDs[1]][code]; got != 100000 {
		t.Errorf("without member row: value = %v, want 100000 (salary)", got)
	}
	if got := values[empIDs[2]][code]; got != 100000 {
		t.Errorf("member manual_insentif = 0: value = %v, want 100000 (fallback hak komponen)", got)
	}
}

func rsTestUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func TestSalaryValuesEffectiveAtPeriodEnd(t *testing.T) {
	if os.Getenv("HRIS_PAYROLL_IT") != "1" {
		t.Skip("set HRIS_PAYROLL_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	rs := NewReadService(gdb)
	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	year := 5000 + int(suffix%4000)
	now := time.Now().Format("2006-01-02 15:04:05")
	start := fmt.Sprintf("%04d-12-25", year-1)
	end := fmt.Sprintf("%04d-01-24", year)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (?, ?, ?, 1, 'active', ?, ?, 1, ?, ?)`,
		rsTestUUID(), fmt.Sprintf("ZZ END %d", year), year, start, end, now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = 1`, year).Scan(&periodID)

	gajiCode := "ZZENDG" + tag
	insCode := "ZZENDI" + tag
	compIDs := map[string]int64{}
	for _, c := range []struct{ code, kolom string }{{gajiCode, "gaji_pokok"}, {insCode, "insentif"}} {
		if err := gdb.Exec(`INSERT INTO salary_components
			(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
			VALUES (?, ?, 'ZZ End Test', 'allowance', 1, 1, 0, 'konektor', ?, 1, ?, ?)`,
			rsTestUUID(), c.code, `{"kolom":"`+c.kolom+`"}`, now, now).Error; err != nil {
			t.Fatalf("insert component: %v", err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM salary_components WHERE code = ?`, c.code).Scan(&id)
		compIDs[c.code] = id
	}
	empCode := "ZZE" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ End Karyawan', 1, ?, ?)`, rsTestUUID(), empCode, now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 2595368, 0, ?, ?, ?)`,
		rsTestUUID(), empID, fmt.Sprintf("%04d-01-01", year-1), now, now).Error; err != nil {
		t.Fatalf("insert old salary: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 3254225, 381058, ?, ?, ?)`,
		rsTestUUID(), empID, fmt.Sprintf("%04d-01-01", year), now, now).Error; err != nil {
		t.Fatalf("insert new salary: %v", err)
	}
	var newSalaryID int64
	gdb.Raw(`SELECT id FROM employee_salaries WHERE employee_id = ? AND effective_date = ?`,
		empID, fmt.Sprintf("%04d-01-01", year)).Scan(&newSalaryID)
	for _, id := range compIDs {
		if err := gdb.Exec(`INSERT INTO employee_salary_components
			(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, rsTestUUID(), empID, id, periodID, now, now).Error; err != nil {
			t.Fatalf("insert entitlement: %v", err)
		}
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, manual_insentif, created_at, updated_at)
		VALUES (?, ?, ?, NULL, 0, ?, ?)`, rsTestUUID(), empID, periodID, now, now).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM salary_components WHERE id IN ?`, []int64{compIDs[gajiCode], compIDs[insCode]})
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
	})

	values, err := rs.SalaryValuesBatch([]int64{empID}, periodID)
	if err != nil {
		t.Fatalf("SalaryValuesBatch: %v", err)
	}
	if got := values[empID][insCode]; got != 381058 {
		t.Errorf("insentif = %v, want 381058 (record 1 Jan dipilih pada akhir periode)", got)
	}
	if got := values[empID][gajiCode]; got != 3254225 {
		t.Errorf("gaji pokok = %v, want 3254225", got)
	}
	sourceID, err := rs.SalaryRecordID(empID, periodID)
	if err != nil {
		t.Fatalf("SalaryRecordID: %v", err)
	}
	if sourceID != newSalaryID {
		t.Errorf("salary record id = %d, want %d", sourceID, newSalaryID)
	}
}

func TestManualInsentifQueryError(t *testing.T) {
	if os.Getenv("HRIS_PAYROLL_IT") != "1" {
		t.Skip("set HRIS_PAYROLL_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	_ = sqlDB.Close()
	if _, err := manualInsentifByPeriod(gdb, 1, []int64{1}); err == nil {
		t.Fatal("manualInsentifByPeriod harus mengembalikan error saat query gagal")
	}
}
