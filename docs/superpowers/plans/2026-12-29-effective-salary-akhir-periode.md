# Record Gaji pada Akhir Periode — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pemilihan record `employee_salaries` untuk satu periode memakai batas `period.end_date`, sehingga periode split Januari 2027 memakai gaji 2026 di segmen A (25–31 Des) dan gaji 2027 di segmen B (1–24 Jan), termasuk insentif.

**Architecture:** Tambah helper cutoff tanggal (`salaryCutoff` di readservice, `salaryCutoffDate` di employeedata) yang mengembalikan `EndDate` dengan fallback `StartDate`. Semua query yang memilih record gaji per periode memakai helper itu; `salaryNominalAt` memakai tanggal yang diminta. Tidak ada perubahan skema atau formula payroll.

**Tech Stack:** Go, GORM/MySQL, `go test` (unit + integration ber-env).

**Spec:** `docs/superpowers/specs/2026-12-29-salary-period-end-design.md`

## Global Constraints

- Jangan ubah database produksi; integration test menyisipkan data uji dengan periode random tahun 5000–8999 dan membersihkan lewat `t.Cleanup`.
- Jangan commit kecuali diminta user.
- Jalankan `go build ./...` di akhir.
- Nilai uji EMP260012: gaji 2026 = `2595368`, insentif 2026 = `0`, gaji 2027 = `3254225`, insentif 2027 = `381058`.
- Periode uji split: `start = (year-1)-12-25`, `end = year-01-24`, `is_split = 1`.

## Review Focus

- Periode non-split dengan `end_date` tepat di hari effective (mis. effective 2026-12-24, end 2026-12-24) harus memilih record baru — pastikan perbandingan `<=`.
- `end_date` kosong pada periode lama tidak boleh membuat cutoff kosong dan memilih record sembarang — fallback ke `start_date`.
- Segmen A split harus tetap memakai record 2026 (target periode Desember, end 2026-12-24), bukan record 2027.
- Perubahan manual (`manual_insentif` > 0) tetap menang atas nilai record di segmen mana pun.
- `salaryNominalAt` untuk tanggal di bagian Desember dari periode split (28 Des) harus memakai record 2026, bukan record 2027 (end-of-period).

---

### Task 1: Cutoff akhir periode di payroll readservice

**Files:**
- Modify: `internal/modules/payroll/readservice/read_service.go`
- Test: `internal/modules/payroll/readservice/read_service_test.go`
- Test: `internal/modules/payroll/readservice/read_service_integration_test.go`

**Interfaces:**
- Produces: `func salaryCutoff(period *Period) string` (unexported, package `readservice`).
- `SalaryValuesBatch(employeeIDs []int64, periodID int64)` dan `SalaryRecordID(employeeID, periodID int64)` memakai cutoff tersebut.

- [ ] **Step 1: Tulis unit test gagal di `read_service_test.go`**

```go
func TestSalaryCutoffUsesPeriodEnd(t *testing.T) {
	cases := []struct {
		name string
		p    *Period
		want string
	}{
		{"periode normal", &Period{StartDate: "2026-11-25", EndDate: "2026-12-24"}, "2026-12-24"},
		{"periode split januari", &Period{StartDate: "2026-12-25", EndDate: "2027-01-24"}, "2027-01-24"},
		{"end kosong fallback start", &Period{StartDate: "2026-12-25"}, "2026-12-25"},
		{"nil", nil, ""},
	}
	for _, tc := range cases {
		if got := salaryCutoff(tc.p); got != tc.want {
			t.Errorf("%s: salaryCutoff = %q, want %q", tc.name, got, tc.want)
		}
	}
}
```

- [ ] **Step 2: Jalankan test, pastikan gagal**

Run: `go test ./internal/modules/payroll/readservice/ -run TestSalaryCutoffUsesPeriodEnd -v`
Expected: FAIL — `undefined: salaryCutoff`.

- [ ] **Step 3: Implementasi `salaryCutoff` dan pakai di `read_service.go`**

Tambah fungsi di dekat `salaryRecords`:

```go
// salaryCutoff returns the date used to pick the employee_salaries record for a
// pay period: the period end date, falling back to start date when end is empty.
func salaryCutoff(period *Period) string {
	if period == nil {
		return ""
	}
	if period.EndDate != "" {
		return period.EndDate
	}
	return period.StartDate
}
```

Ubah:
- `SalaryValuesBatch`: `salaryRecords(s.db, employeeIDs, period.StartDate)` → `salaryRecords(s.db, employeeIDs, salaryCutoff(period))`.
- `SalaryRecordID`:
```go
cutoff := salaryCutoff(period)
if err != nil || cutoff == "" {
    return 0, err
}
var id int64
err = s.db.Table("employee_salaries").Select("id").
    Where("employee_id = ? AND deleted_at IS NULL AND DATE(effective_date) <= ?", employeeID, cutoff).
    Order("effective_date DESC, id DESC").Limit(1).Scan(&id).Error
```

- [ ] **Step 4: Jalankan unit test, pastikan lulus**

Run: `go test ./internal/modules/payroll/readservice/ -run TestSalaryCutoffUsesPeriodEnd -v`
Expected: PASS.

- [ ] **Step 5: Tulis integration test gagal di `read_service_integration_test.go`**

```go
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
```

- [ ] **Step 6: Jalankan integration test (sebelum implementasi sudah dilakukan di Step 3; verifikasi)**

Run: `HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll/readservice/ -run TestSalaryValuesEffectiveAtPeriodEnd -v`
Expected: PASS. (Bila dijalankan sebelum Step 3, gagal dengan `insentif = 0`.)

- [ ] **Step 7: Jalankan semua test paket**

Run: `go test ./internal/modules/payroll/readservice/`
Expected: PASS (integration di-skip bila env tidak diset).

---

### Task 2: Cutoff akhir periode & tanggal eksplisit di employeedata

**Files:**
- Modify: `internal/modules/employeedata/helpers.go`
- Modify: `internal/modules/employeedata/snapshot.go`
- Modify: `internal/modules/employeedata/period.go`
- Modify: `internal/modules/employeedata/salary.go`
- Modify: `internal/modules/employeedata/contracts.go`
- Test: `internal/modules/employeedata/snapshot_insentif_test.go`
- Test: `internal/modules/employeedata/snapshot_insentif_integration_test.go`

**Interfaces:**
- Produces: `func salaryCutoffDate(p *payPeriod) string` (unexported, package `employeedata`).
- `salaryNominalAt(empID int64, date, code string) float64` memakai `date` bila tidak kosong.

- [ ] **Step 1: Tulis unit test gagal di `snapshot_insentif_test.go`**

```go
func TestSalaryCutoffDateUsesPeriodEnd(t *testing.T) {
	cases := []struct {
		name string
		p    *payPeriod
		want string
	}{
		{"normal", &payPeriod{StartDate: "2026-11-25", EndDate: "2026-12-24"}, "2026-12-24"},
		{"split januari", &payPeriod{StartDate: "2026-12-25", EndDate: "2027-01-24"}, "2027-01-24"},
		{"end kosong", &payPeriod{StartDate: "2026-12-25"}, "2026-12-25"},
		{"nil", nil, ""},
	}
	for _, tc := range cases {
		if got := salaryCutoffDate(tc.p); got != tc.want {
			t.Errorf("%s: salaryCutoffDate = %q, want %q", tc.name, got, tc.want)
		}
	}
}
```

- [ ] **Step 2: Jalankan test, pastikan gagal**

Run: `go test ./internal/modules/employeedata/ -run TestSalaryCutoffDateUsesPeriodEnd -v`
Expected: FAIL — `undefined: salaryCutoffDate`.

- [ ] **Step 3: Implementasi `salaryCutoffDate` di `helpers.go` dan pakai di pemanggil**

Tambah dekat `salaryRecordsForBefore`:

```go
// salaryCutoffDate returns the date used to pick the employee_salaries record
// for a pay period: period end date, falling back to start date when end is empty.
func salaryCutoffDate(p *payPeriod) string {
	if p == nil {
		return ""
	}
	if p.EndDate != "" {
		return p.EndDate
	}
	return p.StartDate
}
```

Ubah pemanggil:
- `snapshot.go` (`buildSalarySnapshots`): `h.salaryRecordsForBeforeDB(db, employeeIDs, p.StartDate)` → `h.salaryRecordsForBeforeDB(db, employeeIDs, salaryCutoffDate(p))`.
- `period.go` (`groupingPeriod`): `h.salaryRecordsForBefore(ids, p.StartDate)` → `h.salaryRecordsForBefore(ids, salaryCutoffDate(p))`.
- `salary.go` (`salaryGridExport`): `h.salaryRecordsForBefore(ids, p.StartDate)` → `h.salaryRecordsForBefore(ids, salaryCutoffDate(p))`.
- `contracts.go` (`salaryNominalAt`):
```go
cutoff := strings.TrimSpace(date)
if cutoff == "" {
    cutoff = salaryCutoffDate(p)
}
recs := h.salaryRecordsForBefore([]int64{empID}, cutoff)
```

- [ ] **Step 4: Jalankan unit test, pastikan lulus**

Run: `go test ./internal/modules/employeedata/ -run TestSalaryCutoffDateUsesPeriodEnd -v`
Expected: PASS.

- [ ] **Step 5: Tulis integration test di `snapshot_insentif_integration_test.go`**

```go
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
	if err := gdb.Exec(`INSERT INTO employee_salaries
		(uuid, employee_id, gaji_pokok, insentif, effective_date, created_at, updated_at)
		VALUES (?, ?, 3254225, 381058, ?, ?, ?)`,
		uuid4(), empID, fmt.Sprintf("%04d-01-01", year), now, now).Error; err != nil {
		t.Fatalf("insert new salary: %v", err)
	}
	var newSalaryID int64
	gdb.Raw(`SELECT id FROM employee_salaries WHERE employee_id = ? AND effective_date = ?`,
		empID, fmt.Sprintf("%04d-01-01", year)).Scan(&newSalaryID)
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

	p := &payPeriod{ID: periodID, StartDate: start, EndDate: end}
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
	// salaryNominalAt memakai tanggal yang diminta: 28 Des masih record 2026, 5 Jan record 2027.
	if got := h.salaryNominalAt(empID, fmt.Sprintf("%04d-12-28", year-1), gajiCode); got != 2595368 {
		t.Errorf("salaryNominalAt 28 Des = %v, want 2595368", got)
	}
	if got := h.salaryNominalAt(empID, fmt.Sprintf("%04d-01-05", year), gajiCode); got != 3254225 {
		t.Errorf("salaryNominalAt 5 Jan = %v, want 3254225", got)
	}
}
```

- [ ] **Step 6: Jalankan integration test**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata/ -run TestRefreshSnapshotsSalaryAtPeriodEnd -v`
Expected: PASS.

- [ ] **Step 7: Jalankan semua test paket**

Run: `go test ./internal/modules/employeedata/`
Expected: PASS.

---

### Task 3: Integration test split payroll memakai gaji per segmen

**Files:**
- Modify: `internal/modules/payroll/payroll_integration_test.go`

**Interfaces:**
- Consumes: `handler.computeOnTheFly(p *PeriodData, segment *string, workBaseID int64) ([]payRow, error)`.
- Memverifikasi `payRow.GajiPokok` dan `payRow.Insentif` untuk segmen A dan B.

- [ ] **Step 1: Tulis integration test `TestSplitPeriodSalaryPerSegment`** (gated `HRIS_PAYROLL_IT=1`)

Fixture mengikuti pola `TestPayrollRevisiSegmentA` (transaksi rollback):
- `year := 5000 + int(suffix%4000)`.
- Insert `work_bases` uji, `pay_periods` Pdec (year-1, bulan 12, `start=(year-1)-11-25`, `end=(year-1)-12-24`, `is_split=0`) dan Pjan (year, bulan 1, `start=(year-1)-12-25`, `end=year-01-24`, `is_split=1`).
- Insert `payroll_configs` `gaji_karyawan` berisi satu section dengan kode group uji, dan `employee_group_settings` + `employee_group_masters` + `employee_group_members` agar `payrollMemberIDs` memuat karyawan uji.
- Employee uji; `employee_period_members` untuk Pjan (`work_base_id` = wb uji, `manual_insentif = 0`).
- Ambil id komponen `GAJI_POKOK` dan `INSENTIF` (buat bila tidak ada); insert `employee_salary_components` untuk kedua komponen di Pdec **dan** Pjan.
- Insert dua `employee_salaries`: eff `(year-1)-01-01` gaji_pokok `2595368`, insentif `0`; eff `year-01-01` gaji_pokok `3254225`, insentif `381058`.
- `p := PeriodByMonth(tx, year, 1)`; `rows, err := h.computeOnTheFly(p, nil, wbID)`.
- Cari row `Segment != nil && *Segment == "A"`: `GajiPokok == 2595368` dan `Insentif == 0`.
- Cari row `Segment != nil && *Segment == "B"`: `GajiPokok == 3254225` dan `Insentif == 381058`.

- [ ] **Step 2: Jalankan test**

Run: `HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll/ -run TestSplitPeriodSalaryPerSegment -v`
Expected: PASS.

- [ ] **Step 3: Jalankan semua test paket payroll terkait**

Run: `go test ./internal/modules/payroll/ ./internal/modules/payroll/readservice/`
Expected: PASS.

---

### Task 4: Build & verifikasi menyeluruh

- [ ] **Step 1: Build seluruh backend**

Run: `go build ./...`
Expected: exit 0.

- [ ] **Step 2: Jalankan test unit paket terdampak**

Run: `go test ./internal/modules/payroll/... ./internal/modules/employeedata/ ./internal/updater/ ./internal/modules/system/ ./internal/config/ ./internal/provision/`
Expected: PASS.

- [ ] **Step 3: Jalankan integration test terdampak**

Run:
```bash
HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll/readservice/ -run TestSalaryValuesEffectiveAtPeriodEnd -v
HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll/ -run TestSplitPeriodSalaryPerSegment -v
HRIS_EMP_IT=1 go test ./internal/modules/employeedata/ -run TestRefreshSnapshotsSalaryAtPeriodEnd -v
```
Expected: semua PASS.

- [ ] **Step 4: Catat tindak lanjut operasional (bukan bagian kode)**

Setelah `hris.exe` dibangun ulang dan dijalankan: klik **Update Data** untuk Januari 2027 di Karyawan Periode (BASE-01), lalu jalankan ulang **Hitung Uang Makan & Lembur** Januari 2027. Verifikasi EMP260012: segmen A gaji pokok Rp2.595.368 / insentif Rp0, segmen B gaji pokok Rp3.254.225 / insentif Rp381.058, snapshot Karyawan Periode Januari 2027 menunjukkan record 2027.
