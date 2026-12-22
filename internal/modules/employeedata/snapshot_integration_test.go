package employeedata

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// Jalankan terhadap database pengembangan:
//
//	HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestRefreshSnapshotsForRows -v
func TestRefreshSnapshotsForRows(t *testing.T) {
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
	wbCode := "ZWB" + tag

	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, ?, 'branch', 1, ?, ?)`,
		uuid4(), wbCode, "ZZ Snapshot WB", now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ Snapshot %d-%d", year, month), year, month,
		fmt.Sprintf("%04d-%02d-01", year, month), fmt.Sprintf("%04d-%02d-28", year, month),
		now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)

	empCode := "ZS" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, ?, ?)`,
		uuid4(), empCode, fmt.Sprintf("98%d", suffix%10000000),
		"ZZ Snapshot Karyawan", now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)

	masterID := func(suffixCode, label string) int64 {
		code := "ZG" + suffixCode + tag
		if err := gdb.Exec(`INSERT INTO employee_group_masters
			(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 1, ?, ?)`,
			uuid4(), wbID, label, code, code, now, now).Error; err != nil {
			t.Fatalf("insert group %s: %v", code, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ? AND work_base_id = ?`, code, wbID).Scan(&id)
		return id
	}
	g1 := masterID("1", "POLA KERJA")
	// id sengaja lebih kecil = master pertama; dedupe label memilih id terkecil.
	g2 := masterID("2", "POLA KERJA")
	g3 := masterID("3", "KELOMPOK PENGGAJIAN")
	if g2 < g1 {
		g1, g2 = g2, g1
	}
	for _, mid := range []int64{g1, g2, g3} {
		if err := gdb.Exec(`INSERT INTO employee_group_members
			(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, mid, wbID, now, now).Error; err != nil {
			t.Fatalf("insert group member %d: %v", mid, err)
		}
	}

	compCode := fmt.Sprintf("ZZ_SNAP_COMP_%d", suffix)
	if err := gdb.Exec(`INSERT INTO salary_components
		(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
		VALUES (?, ?, 'Gaji Pokok Snapshot', 'allowance', 1, 1, 0, 'konektor', '{"kolom":"gaji_pokok"}', 1, ?, ?)`,
		uuid4(), compCode, now, now).Error; err != nil {
		t.Fatalf("insert salary component: %v", err)
	}
	var compID int64
	gdb.Raw(`SELECT id FROM salary_components WHERE code = ?`, compCode).Scan(&compID)
	effective := fmt.Sprintf("%04d-%02d-01", year, month)
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, effective_date, created_at, updated_at)
		VALUES (?, ?, 5000000, ?, ?, ?)`,
		uuid4(), empID, effective, now, now).Error; err != nil {
		t.Fatalf("insert salary: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_salary_components
		(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		uuid4(), empID, compID, periodID, now, now).Error; err != nil {
		t.Fatalf("insert entitlement: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		uuid4(), empID, periodID, wbID, now, now).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}
	var memberID int64
	gdb.Raw(`SELECT id FROM employee_period_members WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&memberID)

	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM salary_components WHERE id = ?`, compID)
		gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_group_masters WHERE id IN ?`, []int64{g1, g2, g3})
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})

	p := &payPeriod{
		ID: periodID, PeriodYear: year, PeriodMonth: month,
		StartDate: fmt.Sprintf("%04d-%02d-01", year, month),
		EndDate:   fmt.Sprintf("%04d-%02d-28", year, month),
	}
	updated, err := h.refreshSnapshotsForRows(gdb, p, []periodMemberRef{{ID: memberID, EmployeeID: empID}})
	if err != nil {
		t.Fatalf("refreshSnapshotsForRows: %v", err)
	}
	if updated != 1 {
		t.Fatalf("updated = %d, want 1", updated)
	}

	var stored struct {
		Groups []byte `gorm:"column:groups"`
		Salary []byte `gorm:"column:salary_snapshot"`
	}
	if err := gdb.Raw(`SELECT `+"`groups`"+`, salary_snapshot FROM employee_period_members WHERE id = ?`, memberID).Scan(&stored).Error; err != nil {
		t.Fatalf("read back: %v", err)
	}
	var groups []periodGroupSnapshot
	if err := json.Unmarshal(stored.Groups, &groups); err != nil {
		t.Fatalf("decode groups %q: %v", string(stored.Groups), err)
	}
	if len(groups) != 2 {
		t.Fatalf("groups len = %d, want 2 (dedupe per label): %+v", len(groups), groups)
	}
	byLabel := map[string]periodGroupSnapshot{}
	for _, g := range groups {
		byLabel[g.Label] = g
	}
	if g := byLabel["POLA KERJA"]; g.MasterID != g1 || g.Code == "" || g.Name == "" {
		t.Errorf("POLA KERJA snapshot = %+v, want master_id %d (terkecil)", g, g1)
	}
	if g := byLabel["KELOMPOK PENGGAJIAN"]; g.MasterID != g3 {
		t.Errorf("KELOMPOK PENGGAJIAN snapshot = %+v, want master_id %d", g, g3)
	}

	var sal salarySnapshot
	if err := json.Unmarshal(stored.Salary, &sal); err != nil {
		t.Fatalf("decode salary snapshot %q: %v", string(stored.Salary), err)
	}
	if len(sal.Components) != 1 {
		t.Fatalf("salary components len = %d, want 1: %+v", len(sal.Components), sal.Components)
	}
	c := sal.Components[0]
	if c.Code != compCode || c.Name != "Gaji Pokok Snapshot" || c.Nominal != 5000000 {
		t.Errorf("salary component = %+v, want code %s nominal 5000000", c, compCode)
	}
	if sal.Total != 5000000 {
		t.Errorf("salary total = %v, want 5000000", sal.Total)
	}
}
