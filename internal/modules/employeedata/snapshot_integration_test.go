package employeedata

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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
	g2 := masterID("2", "POLA KERJA")
	g3 := masterID("3", "KELOMPOK PENGGAJIAN")
	g4 := masterID("4", "KELOMPOK PENGGAJIAN")
	g5 := masterID("5", "SHIFT")
	g6 := masterID("6", "SHIFT")
	g7 := masterID("7", "SHIFT")
	g8 := masterID("8", "LEGACY")
	g9 := masterID("9", "TIDAK ADA TAB")
	settingLabels := []string{"POLA KERJA", "KELOMPOK PENGGAJIAN", "SHIFT", "LEGACY"}
	settingIDs := []int64{}
	for i, label := range settingLabels {
		tabID := fmt.Sprintf("ZZTAB%d%s", i, tag)
		if err := gdb.Exec(`INSERT INTO employee_group_settings
			(uuid, tab_id, tab_name, group_label, filters, is_active, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, '[]', 1, ?, ?, ?)`,
			uuid4(), tabID, label, label, i, now, now).Error; err != nil {
			t.Fatalf("insert setting %s: %v", label, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM employee_group_settings WHERE tab_id = ?`, tabID).Scan(&id)
		settingIDs = append(settingIDs, id)
	}
	periodStart := fmt.Sprintf("%04d-%02d-01", year, month)
	prevStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC).
		AddDate(0, -1, 0).Format("2006-01-02")
	nextStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC).
		AddDate(0, 1, 0).Format("2006-01-02")
	mkMember := func(mid int64, startDate any) {
		if err := gdb.Exec(`INSERT INTO employee_group_members
			(uuid, employee_id, employee_group_master_id, work_base_id, start_date, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, uuid4(), empID, mid, wbID, startDate, now, now).Error; err != nil {
			t.Fatalf("insert group member %d: %v", mid, err)
		}
	}
	// Snapshot mengambil seluruh baris aktif employee_group_members; per label
	// start_date terbesar (tie-break id terbesar) menang.
	mkMember(g1, prevStart)   // POLA KERJA: lebih tua, kalah dari g2 walau id lebih kecil
	mkMember(g2, periodStart) // POLA KERJA: terdekat periode
	mkMember(g3, periodStart) // KELOMPOK PENGGAJIAN: kalah dari tanggal lebih baru
	mkMember(g4, nextStart)   // KELOMPOK PENGGAJIAN: start_date terbesar menang
	mkMember(g5, periodStart) // SHIFT: tie-break id terbesar → g6
	mkMember(g6, periodStart)
	mkMember(g7, nil) // SHIFT: start_date NULL kalah dari tanggal terbaru → g6
	mkMember(g8, nil) // LEGACY: satu-satunya baris ber-start_date NULL → tetap masuk
	mkMember(g9, nil) // TIDAK ADA TAB: label tanpa setting tab → tidak masuk snapshot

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
		gdb.Exec(`DELETE FROM employee_group_masters WHERE id IN ?`, []int64{g1, g2, g3, g4, g5, g6, g7, g8, g9})
		gdb.Exec(`DELETE FROM employee_group_settings WHERE id IN ?`, settingIDs)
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
	if len(groups) != 4 {
		t.Fatalf("groups len = %d, want 4 (dedupe per label + baris NULL): %+v", len(groups), groups)
	}
	byLabel := map[string]periodGroupSnapshot{}
	for _, g := range groups {
		byLabel[g.Label] = g
	}
	if g := byLabel["POLA KERJA"]; g.MasterID != g2 || g.Code == "" || g.Name == "" {
		t.Errorf("POLA KERJA snapshot = %+v, want master_id %d (start_date terdekat)", g, g2)
	}
	if g := byLabel["KELOMPOK PENGGAJIAN"]; g.MasterID != g4 {
		t.Errorf("KELOMPOK PENGGAJIAN snapshot = %+v, want master_id %d (start_date terbesar menang)", g, g4)
	}
	if g := byLabel["SHIFT"]; g.MasterID != g6 {
		t.Errorf("SHIFT snapshot = %+v, want master_id %d (tie-break id terbesar, baris NULL kalah oleh tanggal)", g, g6)
	}
	if g := byLabel["LEGACY"]; g.MasterID != g8 {
		t.Errorf("LEGACY snapshot = %+v, want master_id %d (baris start_date NULL tetap masuk)", g, g8)
	}
	if _, ok := byLabel["TIDAK ADA TAB"]; ok {
		t.Errorf("label tanpa setting tab tidak boleh masuk snapshot: %+v", groups)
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

func TestApplyMembershipWritesSnapshots(t *testing.T) {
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
	nextYear, nextMonth := year, month+1
	if nextMonth > 12 {
		nextMonth = 1
		nextYear++
	}
	wbCode := "ZCW" + tag
	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Carry WB', 'branch', 1, ?, ?)`, uuid4(), wbCode, now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)

	mkPeriod := func(y, m int) int64 {
		if err := gdb.Exec(`INSERT INTO pay_periods
			(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
			uuid4(), fmt.Sprintf("ZZ Carry %d-%d", y, m), y, m,
			fmt.Sprintf("%04d-%02d-01", y, m), fmt.Sprintf("%04d-%02d-28", y, m), now, now).Error; err != nil {
			t.Fatalf("insert period: %v", err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, y, m).Scan(&id)
		return id
	}
	period1 := mkPeriod(year, month)
	period2 := mkPeriod(nextYear, nextMonth)

	empCode := "ZC" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, 'ZZ Carry Karyawan', 1, ?, ?)`,
		uuid4(), empCode, fmt.Sprintf("97%d", suffix%10000000), now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, work_base_id, employment_status, contract_type, start_date, created_at, updated_at)
		VALUES (?, ?, ?, 'contract', 'pkwt', ?, ?, ?)`,
		uuid4(), empID, wbID, fmt.Sprintf("%04d-%02d-01", year, month), now, now).Error; err != nil {
		t.Fatalf("insert work history: %v", err)
	}
	mkMaster := func(sfx, label string) int64 {
		code := "ZCG" + sfx + tag
		if err := gdb.Exec(`INSERT INTO employee_group_masters
			(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 1, ?, ?)`, uuid4(), wbID, label, code, code, now, now).Error; err != nil {
			t.Fatalf("insert master: %v", err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, code).Scan(&id)
		return id
	}
	oldMaster := mkMaster("1", "BASE_GROUP")
	newMaster := mkMaster("2", "BASE_GROUP")
	mkMembership := func(masterID int64, startDate string) int64 {
		if err := gdb.Exec(`INSERT INTO employee_group_members
			(uuid, employee_id, employee_group_master_id, work_base_id, start_date, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, uuid4(), empID, masterID, wbID, startDate, now, now).Error; err != nil {
			t.Fatalf("insert membership: %v", err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM employee_group_members WHERE employee_id = ? AND employee_group_master_id = ?`, empID, masterID).Scan(&id)
		return id
	}
	oldMembership := mkMembership(oldMaster, fmt.Sprintf("%04d-%02d-01", year, month))

	compCode := fmt.Sprintf("ZZ_CARRY_COMP_%d", suffix)
	if err := gdb.Exec(`INSERT INTO salary_components
		(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
		VALUES (?, ?, 'Gaji Carry', 'allowance', 1, 1, 0, 'konektor', '{"kolom":"gaji_pokok"}', 1, ?, ?)`,
		uuid4(), compCode, now, now).Error; err != nil {
		t.Fatalf("insert component: %v", err)
	}
	var compID int64
	gdb.Raw(`SELECT id FROM salary_components WHERE code = ?`, compCode).Scan(&compID)
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, effective_date, created_at, updated_at)
		VALUES (?, ?, 4000000, ?, ?, ?)`, uuid4(), empID, fmt.Sprintf("%04d-%02d-01", year, month), now, now).Error; err != nil {
		t.Fatalf("insert salary: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_salary_components
		(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, compID, period1, now, now).Error; err != nil {
		t.Fatalf("insert entitlement: %v", err)
	}
	var newMembershipID int64
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM salary_components WHERE id = ?`, compID)
		gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_group_masters WHERE id IN ?`, []int64{oldMaster, newMaster})
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id IN ?`, []int64{period1, period2})
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})
	_ = newMembershipID

	p1 := &payPeriod{ID: period1, PeriodYear: year, PeriodMonth: month,
		StartDate: fmt.Sprintf("%04d-%02d-01", year, month), EndDate: fmt.Sprintf("%04d-%02d-28", year, month)}
	res := h.applyMembership(p1, empID, true, wbID, nil)
	if res["status"] != "updated" {
		t.Fatalf("applyMembership period1 status = %v (%v)", res["status"], res)
	}
	var stored struct {
		Groups []byte `gorm:"column:groups"`
		Salary []byte `gorm:"column:salary_snapshot"`
	}
	gdb.Raw(`SELECT `+"`groups`"+`, salary_snapshot FROM employee_period_members
		WHERE employee_id = ? AND pay_period_id = ?`, empID, period1).Scan(&stored)
	var groups1 []periodGroupSnapshot
	if err := json.Unmarshal(stored.Groups, &groups1); err != nil || len(groups1) != 1 || groups1[0].MasterID != oldMaster {
		t.Fatalf("groups period1 = %s (err %v), want master %d", string(stored.Groups), err, oldMaster)
	}
	if len(stored.Salary) == 0 || string(stored.Salary) == "null" {
		t.Fatalf("salary_snapshot period1 kosong: %s", string(stored.Salary))
	}

	// Pindah group: tutup keanggotaan lama, buka yang baru, lalu tambah ke periode 2.
	gdb.Exec(`UPDATE employee_group_members SET deleted_at = ? WHERE id = ?`, now, oldMembership)
	newMembershipID = mkMembership(newMaster, fmt.Sprintf("%04d-%02d-01", nextYear, nextMonth))
	p2 := &payPeriod{ID: period2, PeriodYear: nextYear, PeriodMonth: nextMonth,
		StartDate: fmt.Sprintf("%04d-%02d-01", nextYear, nextMonth), EndDate: fmt.Sprintf("%04d-%02d-28", nextYear, nextMonth)}
	res = h.applyMembership(p2, empID, true, wbID, nil)
	if res["status"] != "updated" {
		t.Fatalf("applyMembership period2 status = %v (%v)", res["status"], res)
	}
	gdb.Raw(`SELECT `+"`groups`"+`, salary_snapshot FROM employee_period_members
		WHERE employee_id = ? AND pay_period_id = ?`, empID, period2).Scan(&stored)
	var groups2 []periodGroupSnapshot
	if err := json.Unmarshal(stored.Groups, &groups2); err != nil || len(groups2) != 1 || groups2[0].MasterID != newMaster {
		t.Fatalf("groups period2 = %s (err %v), want master %d (diambil ulang)", string(stored.Groups), err, newMaster)
	}
	var sal2 salarySnapshot
	if err := json.Unmarshal(stored.Salary, &sal2); err != nil || len(sal2.Components) == 0 || sal2.Total <= 0 {
		t.Fatalf("salary_snapshot period2 = %s (err %v), want komponen bergaji > 0", string(stored.Salary), err)
	}
}

func TestPeriodUpdateDataRefreshesSnapshots(t *testing.T) {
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
	periodCode := fmt.Sprintf("%04d-%02d", year, month)
	wbCode := "ZU" + tag
	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Update WB', 'branch', 1, ?, ?)`, uuid4(), wbCode, now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ Update %d-%d", year, month), year, month,
		fmt.Sprintf("%04d-%02d-01", year, month), fmt.Sprintf("%04d-%02d-28", year, month), now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)
	empCode := "ZUP" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, 'ZZ Update Karyawan', 1, ?, ?)`,
		uuid4(), empCode, fmt.Sprintf("96%d", suffix%10000000), now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
	if err := gdb.Exec(`INSERT INTO employee_profiles
		(uuid, employee_id, bank_name, created_at, updated_at)
		VALUES (?, ?, 'BCA', ?, ?)`, uuid4(), empID, now, now).Error; err != nil {
		t.Fatalf("insert profile: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, periodID, wbID, now, now).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}
	groupCode := "ZUG" + tag
	if err := gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (?, ?, 'BASE_GROUP', ?, ?, 1, ?, ?)`,
		uuid4(), wbID, groupCode, groupCode, now, now).Error; err != nil {
		t.Fatalf("insert master: %v", err)
	}
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, groupCode).Scan(&masterID)
	if err := gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, start_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, uuid4(), empID, masterID, wbID,
		fmt.Sprintf("%04d-%02d-01", year, month), now, now).Error; err != nil {
		t.Fatalf("insert group member: %v", err)
	}
	compCode := fmt.Sprintf("ZZ_UPDATE_COMP_%d", suffix)
	if err := gdb.Exec(`INSERT INTO salary_components
		(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
		VALUES (?, ?, 'Gaji Update', 'allowance', 1, 1, 0, 'konektor', '{"kolom":"gaji_pokok"}', 1, ?, ?)`,
		uuid4(), compCode, now, now).Error; err != nil {
		t.Fatalf("insert component: %v", err)
	}
	var compID int64
	gdb.Raw(`SELECT id FROM salary_components WHERE code = ?`, compCode).Scan(&compID)
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, effective_date, created_at, updated_at)
		VALUES (?, ?, 3000000, ?, ?, ?)`, uuid4(), empID, fmt.Sprintf("%04d-%02d-01", year, month), now, now).Error; err != nil {
		t.Fatalf("insert salary: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_salary_components
		(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, compID, periodID, now, now).Error; err != nil {
		t.Fatalf("insert entitlement: %v", err)
	}
	var payRecordID int64
	t.Cleanup(func() {
		if payRecordID > 0 {
			gdb.Exec(`DELETE FROM pay_records WHERE id = ?`, payRecordID)
		}
		gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM salary_components WHERE id = ?`, compID)
		gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_group_masters WHERE id = ?`, masterID)
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employee_profiles WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})

	callUpdate := func() *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"work_base_id":%d,"period":"%s"}`, wbID, periodCode)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/employees/grouping/period/update-data",
			strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.periodUpdateData(rec, req)
		return rec
	}

	gdb.Exec(`UPDATE employee_period_members SET manual_insentif = 111, pot_bank = 222, revisi = -333
		WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID)
	rec := callUpdate()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			Updated int `json:"updated"`
			Total   int `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Data.Updated != 1 || resp.Data.Total != 1 {
		t.Fatalf("response data = %+v, want updated 1 total 1", resp.Data)
	}
	var stored struct {
		Groups []byte `gorm:"column:groups"`
		Salary []byte `gorm:"column:salary_snapshot"`
	}
	gdb.Raw(`SELECT `+"`groups`"+`, salary_snapshot FROM employee_period_members
		WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&stored)
	if len(stored.Groups) == 0 || len(stored.Salary) == 0 {
		t.Fatalf("snapshot kosong setelah update data: groups=%q salary=%q", stored.Groups, stored.Salary)
	}
	var snapGroups []periodGroupSnapshot
	if err := json.Unmarshal(stored.Groups, &snapGroups); err != nil || len(snapGroups) != 1 || snapGroups[0].MasterID != masterID {
		t.Fatalf("groups snapshot = %s, want master %d", string(stored.Groups), masterID)
	}
	var manual struct {
		ManualInsentif float64 `gorm:"column:manual_insentif"`
		PotBank        float64 `gorm:"column:pot_bank"`
		Revisi         float64 `gorm:"column:revisi"`
	}
	gdb.Raw(`SELECT manual_insentif, pot_bank, revisi FROM employee_period_members
		WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&manual)
	if manual.ManualInsentif != 111 || manual.PotBank != 2000 || manual.Revisi != -333 {
		t.Fatalf("pot_bank/manual setelah update data = %+v, want manual 111/2000/-333", manual)
	}

	// Bank sama dengan bank default (case-insensitive) → pot_bank 0.
	gdb.Exec(`UPDATE employee_profiles SET bank_name = 'uob' WHERE employee_id = ?`, empID)
	rec = callUpdate()
	if rec.Code != http.StatusOK {
		t.Fatalf("status update bank UOB = %d, body %s", rec.Code, rec.Body.String())
	}
	gdb.Raw(`SELECT manual_insentif, pot_bank, revisi FROM employee_period_members
		WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&manual)
	if manual.PotBank != 0 || manual.ManualInsentif != 111 || manual.Revisi != -333 {
		t.Fatalf("pot_bank bank default = %+v, want 0 dengan manual tetap", manual)
	}

	// Periode terkunci: update data ditolak dan snapshot tidak berubah.
	gdb.Exec(`UPDATE employee_period_members SET `+"`groups`"+` = NULL, salary_snapshot = NULL
		WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID)
	if err := gdb.Exec(`INSERT INTO pay_records (uuid, pay_period_id, employee_id, status, locked_at, created_at, updated_at)
		VALUES (?, ?, ?, 'locked', ?, ?, ?)`, uuid4(), periodID, empID, now, now, now).Error; err != nil {
		t.Fatalf("insert pay record: %v", err)
	}
	gdb.Raw(`SELECT id FROM pay_records WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&payRecordID)
	rec = callUpdate()
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("locked period status = %d, want 422, body %s", rec.Code, rec.Body.String())
	}
	gdb.Raw(`SELECT `+"`groups`"+`, salary_snapshot FROM employee_period_members
		WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&stored)
	if len(stored.Groups) != 0 || len(stored.Salary) != 0 {
		t.Fatalf("snapshot berubah pada periode terkunci: groups=%q salary=%q", stored.Groups, stored.Salary)
	}
}

func TestPeriodMemberFieldsUpdate(t *testing.T) {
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
	periodCode := fmt.Sprintf("%04d-%02d", year, month)
	wbCode := "ZF" + tag
	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Fields WB', 'branch', 1, ?, ?)`, uuid4(), wbCode, now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ Fields %d-%d", year, month), year, month,
		fmt.Sprintf("%04d-%02d-01", year, month), fmt.Sprintf("%04d-%02d-28", year, month), now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)
	empCode := "ZFE" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, 'ZZ Fields Karyawan', 1, ?, ?)`,
		uuid4(), empCode, fmt.Sprintf("95%d", suffix%10000000), now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, manual_insentif, pot_bank, revisi, created_at, updated_at)
		VALUES (?, ?, ?, ?, 11, 22, 33, ?, ?)`, uuid4(), empID, periodID, wbID, now, now).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}
	var payRecordID int64
	t.Cleanup(func() {
		if payRecordID > 0 {
			gdb.Exec(`DELETE FROM pay_records WHERE id = ?`, payRecordID)
		}
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})

	call := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/employees/grouping/period/member-fields",
			strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.periodMemberFieldsUpdate(rec, req)
		return rec
	}
	read := func() (ins, pot, rev float64) {
		var row struct {
			Insentif float64 `gorm:"column:manual_insentif"`
			PotBank  float64 `gorm:"column:pot_bank"`
			Revisi   float64 `gorm:"column:revisi"`
		}
		gdb.Raw(`SELECT manual_insentif, pot_bank, revisi FROM employee_period_members
			WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&row)
		return row.Insentif, row.PotBank, row.Revisi
	}

	// (a) parsial: hanya manual_insentif, kolom lain tetap.
	rec := call(fmt.Sprintf(`{"work_base_id":%d,"period":"%s","employee_id":%d,"manual_insentif":500000}`,
		wbID, periodCode, empID))
	if rec.Code != http.StatusOK {
		t.Fatalf("(a) status = %d body %s", rec.Code, rec.Body.String())
	}
	if ins, pot, rev := read(); ins != 500000 || pot != 22 || rev != 33 {
		t.Fatalf("(a) stored = %v/%v/%v, want 500000/22/33", ins, pot, rev)
	}
	var resp struct {
		Data struct {
			EmployeeID     int64   `json:"employee_id"`
			ManualInsentif float64 `json:"manual_insentif"`
			PotBank        float64 `json:"pot_bank"`
			Revisi         float64 `json:"revisi"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("(a) decode: %v", err)
	}
	if resp.Data.EmployeeID != empID || resp.Data.ManualInsentif != 500000 || resp.Data.PotBank != 22 || resp.Data.Revisi != 33 {
		t.Fatalf("(a) response = %+v", resp.Data)
	}

	// (b) revisi negatif diterima.
	rec = call(fmt.Sprintf(`{"work_base_id":%d,"period":"%s","employee_id":%d,"revisi":-50000}`,
		wbID, periodCode, empID))
	if rec.Code != http.StatusOK {
		t.Fatalf("(b) status = %d body %s", rec.Code, rec.Body.String())
	}
	if ins, _, rev := read(); ins != 500000 || rev != -50000 {
		t.Fatalf("(b) stored = %v/%v, want 500000/-50000", ins, rev)
	}

	// (c) negatif untuk manual_insentif/pot_bank ditolak.
	for _, field := range []string{"manual_insentif", "pot_bank"} {
		rec = call(fmt.Sprintf(`{"work_base_id":%d,"period":"%s","employee_id":%d,"%s":-1}`,
			wbID, periodCode, empID, field))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("(c) %s negative status = %d, want 422", field, rec.Code)
		}
	}

	// (d) bukan member periode.
	rec = call(fmt.Sprintf(`{"work_base_id":%d,"period":"%s","employee_id":999999999,"revisi":1}`,
		wbID, periodCode))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("(d) non-member status = %d, want 422 body %s", rec.Code, rec.Body.String())
	}

	// (e) terkunci: ditolak dan nilai tidak berubah.
	if err := gdb.Exec(`INSERT INTO pay_records (uuid, pay_period_id, employee_id, status, locked_at, created_at, updated_at)
		VALUES (?, ?, ?, 'locked', ?, ?, ?)`, uuid4(), periodID, empID, now, now, now).Error; err != nil {
		t.Fatalf("insert pay record: %v", err)
	}
	gdb.Raw(`SELECT id FROM pay_records WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&payRecordID)
	rec = call(fmt.Sprintf(`{"work_base_id":%d,"period":"%s","employee_id":%d,"manual_insentif":777}`,
		wbID, periodCode, empID))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("(e) locked status = %d, want 422 body %s", rec.Code, rec.Body.String())
	}
	if ins, _, _ := read(); ins != 500000 {
		t.Fatalf("(e) manual_insentif berubah saat terkunci: %v", ins)
	}

	// (f) tanpa field apa pun.
	rec = call(fmt.Sprintf(`{"work_base_id":%d,"period":"%s","employee_id":%d}`, wbID, periodCode, empID))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("(f) empty fields status = %d, want 422", rec.Code)
	}
}

func TestGroupingPeriodExposesSnapshotFields(t *testing.T) {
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
	periodCode := fmt.Sprintf("%04d-%02d", year, month)
	wbCode := "ZB" + tag
	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Board WB', 'branch', 1, ?, ?)`, uuid4(), wbCode, now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ Board %d-%d", year, month), year, month,
		fmt.Sprintf("%04d-%02d-01", year, month), fmt.Sprintf("%04d-%02d-28", year, month), now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)
	empIDs := []int64{}
	for i, name := range []string{"ZZ Board Snapshot", "ZZ Board Fallback"} {
		code := "ZBE" + tag
		if name == "ZZ Board Fallback" {
			code = "ZBF" + tag
		}
		nip := fmt.Sprintf("94%d%d", suffix%1000000, i)
		if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, ?)`, uuid4(), code, nip, name, now, now).Error; err != nil {
			t.Fatalf("insert employee: %v", err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&id)
		empIDs = append(empIDs, id)
	}
	snapEmp, fallbackEmp := empIDs[0], empIDs[1]
	snapGroups := `[{"label":"POLA KERJA","master_id":77,"code":"G1","name":"Grup Satu"}]`
	snapSalary := `{"effective_date":"2030-01-01","salary_record_id":1,"components":[{"code":"GAJI_POKOK","name":"Gaji Pokok","nominal":123}],"total":123}`
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, `+"`groups`"+`, salary_snapshot,
		 manual_insentif, pot_bank, revisi, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 100, 200, -50, ?, ?)`,
		uuid4(), snapEmp, periodID, wbID, snapGroups, snapSalary, now, now).Error; err != nil {
		t.Fatalf("insert snapshot member: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), fallbackEmp, periodID, wbID, now, now).Error; err != nil {
		t.Fatalf("insert fallback member: %v", err)
	}
	compCode := fmt.Sprintf("ZZ_BOARD_COMP_%d", suffix)
	if err := gdb.Exec(`INSERT INTO salary_components
		(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
		VALUES (?, ?, 'Gaji Board Live', 'allowance', 1, 1, 0, 'konektor', '{"kolom":"gaji_pokok"}', 1, ?, ?)`,
		uuid4(), compCode, now, now).Error; err != nil {
		t.Fatalf("insert component: %v", err)
	}
	var compID int64
	gdb.Raw(`SELECT id FROM salary_components WHERE code = ?`, compCode).Scan(&compID)
	for _, empID := range []int64{snapEmp, fallbackEmp} {
		gaji := 999999.0
		if empID == fallbackEmp {
			gaji = 888888
		}
		if err := gdb.Exec(`INSERT INTO employee_salaries
			(uuid, employee_id, gaji_pokok, effective_date, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, gaji, fmt.Sprintf("%04d-%02d-01", year, month), now, now).Error; err != nil {
			t.Fatalf("insert salary: %v", err)
		}
		if err := gdb.Exec(`INSERT INTO employee_salary_components
			(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, compID, periodID, now, now).Error; err != nil {
			t.Fatalf("insert entitlement: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, empID := range empIDs {
			gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
			gdb.Exec(`DELETE FROM employee_salaries WHERE employee_id = ?`, empID)
			gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
			gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		}
		gdb.Exec(`DELETE FROM salary_components WHERE id = ?`, compID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})

	req := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/api/v1/employees/grouping/period?work_base_id=%d&period=%s", wbID, periodCode), nil)
	rec := httptest.NewRecorder()
	h.groupingPeriod(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			Employees []struct {
				ID              int64            `json:"id"`
				Groups          []map[string]any `json:"groups"`
				ManualInsentif  float64          `json:"manual_insentif"`
				PotBank         float64          `json:"pot_bank"`
				Revisi          float64          `json:"revisi"`
				Locked          bool             `json:"locked"`
				SalaryTotal     float64          `json:"salary_total"`
				SalaryComponent []map[string]any `json:"salary_components"`
			} `json:"employees"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v body %s", err, rec.Body.String())
	}
	byID := map[int64]int{}
	for i, e := range resp.Data.Employees {
		byID[e.ID] = i
	}
	snapIdx, ok := byID[snapEmp]
	if !ok {
		t.Fatalf("snapshot employee tidak muncul di respons: %s", rec.Body.String())
	}
	row := resp.Data.Employees[snapIdx]
	if len(row.Groups) != 1 || row.Groups[0]["code"] != "G1" || row.Groups[0]["label"] != "POLA KERJA" {
		t.Errorf("groups = %+v, want snapshot G1/POLA KERJA", row.Groups)
	}
	if row.ManualInsentif != 100 || row.PotBank != 200 || row.Revisi != -50 {
		t.Errorf("manual fields = %v/%v/%v, want 100/200/-50", row.ManualInsentif, row.PotBank, row.Revisi)
	}
	if row.Locked {
		t.Errorf("locked = true, want false")
	}
	if row.SalaryTotal != 123 || len(row.SalaryComponent) != 1 || row.SalaryComponent[0]["nominal"] != float64(123) {
		t.Errorf("salary snapshot = total %v components %+v, want 123 dari snapshot", row.SalaryTotal, row.SalaryComponent)
	}

	fbIdx, ok := byID[fallbackEmp]
	if !ok {
		t.Fatalf("fallback employee tidak muncul di respons")
	}
	fb := resp.Data.Employees[fbIdx]
	if fb.Groups == nil || len(fb.Groups) != 0 {
		t.Errorf("groups fallback = %+v, want array kosong", fb.Groups)
	}
	if fb.SalaryTotal != 888888 || len(fb.SalaryComponent) != 1 || fb.SalaryComponent[0]["nominal"] != float64(888888) {
		t.Errorf("salary fallback = total %v components %+v, want 888888 live", fb.SalaryTotal, fb.SalaryComponent)
	}
}

func TestRefreshSnapshotsWithoutSalaryRecord(t *testing.T) {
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
	wbCode := "ZNW" + tag
	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ NoSalary WB', 'branch', 1, ?, ?)`, uuid4(), wbCode, now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ NoSalary %d-%d", year, month), year, month,
		fmt.Sprintf("%04d-%02d-01", year, month), fmt.Sprintf("%04d-%02d-28", year, month), now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)
	empCode := "ZNE" + tag
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, 'ZZ NoSalary Karyawan', 1, ?, ?)`,
		uuid4(), empCode, fmt.Sprintf("93%d", suffix%10000000), now, now).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
	compCode := fmt.Sprintf("ZZ_NOSAL_COMP_%d", suffix)
	if err := gdb.Exec(`INSERT INTO salary_components
		(uuid, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, created_at, updated_at)
		VALUES (?, ?, 'Nominal Tanpa Salary', 'allowance', 1, 1, 0, 'nominal', '{"nominal":750000}', 1, ?, ?)`,
		uuid4(), compCode, now, now).Error; err != nil {
		t.Fatalf("insert component: %v", err)
	}
	var compID int64
	gdb.Raw(`SELECT id FROM salary_components WHERE code = ?`, compCode).Scan(&compID)
	if err := gdb.Exec(`INSERT INTO employee_salary_components
		(uuid, employee_id, salary_component_id, pay_period_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, compID, periodID, now, now).Error; err != nil {
		t.Fatalf("insert entitlement: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, uuid4(), empID, periodID, wbID, now, now).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}
	var memberID int64
	gdb.Raw(`SELECT id FROM employee_period_members WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID).Scan(&memberID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_salary_components WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM salary_components WHERE id = ?`, compID)
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})
	p := &payPeriod{ID: periodID, StartDate: fmt.Sprintf("%04d-%02d-01", year, month), EndDate: fmt.Sprintf("%04d-%02d-28", year, month)}
	if _, err := h.refreshSnapshotsForRows(gdb, p, []periodMemberRef{{ID: memberID, EmployeeID: empID}}); err != nil {
		t.Fatalf("refreshSnapshotsForRows: %v", err)
	}
	var raw string
	gdb.Raw(`SELECT salary_snapshot FROM employee_period_members WHERE id = ?`, memberID).Scan(&raw)
	var sal salarySnapshot
	if err := json.Unmarshal([]byte(raw), &sal); err != nil {
		t.Fatalf("decode salary snapshot %q: %v", raw, err)
	}
	if len(sal.Components) != 1 || sal.Components[0].Nominal != 750000 || sal.Total != 750000 {
		t.Fatalf("salary snapshot = %+v, want komponen nominal 750000 walau tanpa employee_salaries", sal)
	}
}
