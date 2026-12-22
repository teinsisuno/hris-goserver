# Employee Period Members Snapshot Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambahkan snapshot group + nominal gaji dan kolom manual (`manual_insentif`, `pot_bank`, `revisi`) ke `employee_period_members`, lalu memperbarui tab Karyawan Periode dan pembaca payroll.

**Architecture:** Kolom JSON snapshot diisi helper `employeedata` saat anggota ditambahkan dan lewat endpoint Update Data; group master tetap memakai `employee_group_members`. Payroll membaca kolom manual member periode untuk mengganti insentif dan revisi segmen A.

**Tech Stack:** Go (chi + GORM/MySQL), Vue 3 (Vite), tes integrasi Go bergerbang env (`HRIS_EMP_IT=1`, `HRIS_PAYROLL_IT=1`).

**Spec:** `docs/superpowers/specs/2026-12-22-employee-period-members-design.md`

## Global Constraints

- Skrip SQL baru: `scripts/2026-12-22-employee-period-members-snapshot.sql`; nama file persis ini disebut di catatan rilis saat rilis.
- `schema.sql` (`internal/provision/sql/schema.sql`) ikut diperbarui agar instalasi baru memakai skema terbaru.
- Setelah mengubah `web/src`, jalankan `cd web && npm run build`.
- Jangan commit `.env`, `dist/`, atau `update-staging/`.
- Group tidak diubah mekanismenya: `employee_group_members`, `employee_group_masters`, `employee_groups` dibiarkan ada.
- Endpoint baru berada di bawah permission `employee_salaries` (`RequireView`/`RequireUpdate`).
- Respons error API `{"message": "..."}`; data sukses dibungkus `{"data": ...}`.
- Setiap commit diakhiri `Co-Authored-By: Claude Code <noreply@anthropic.com>`.

## Review Focus

- Baris member lama dengan `groups`/`salary_snapshot` NULL harus tetap tampil (fallback hitung live) — bandingkan di GET period board.
- Dua keanggotaan aktif di label group yang sama harus diratakan jadi satu entri snapshot (id/master terkecil menang).
- Nilai negatif ditolak untuk `manual_insentif` dan `pot_bank`, tetapi diterima untuk `revisi`.
- Edit/Update Data pada periode yang payroll-nya terkunci harus ditolak 422 (bukan diam-diam tersimpan).
- Inline edit parsial tidak boleh menimpa kolom manual lain yang tidak dikirim.

---

### Task 1: Skema kolom snapshot & manual

**Files:**
- Create: `scripts/2026-12-22-employee-period-members-snapshot.sql`
- Modify: `internal/provision/sql/schema.sql` (DDL `employee_period_members` sekitar baris 1293)

**Interfaces:**
- Consumes: tabel `employee_period_members` yang ada.
- Produces: kolom `groups json NULL`, `salary_snapshot json NULL`, `manual_insentif decimal(15,2) NOT NULL DEFAULT 0`, `pot_bank decimal(15,2) NOT NULL DEFAULT 0`, `revisi decimal(15,2) NOT NULL DEFAULT 0`.

- [ ] **Step 1: Tulis skrip migrasi**

```sql
ALTER TABLE `employee_period_members`
  ADD COLUMN `groups` json DEFAULT NULL AFTER `work_base_id`,
  ADD COLUMN `salary_snapshot` json DEFAULT NULL AFTER `groups`,
  ADD COLUMN `manual_insentif` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `salary_snapshot`,
  ADD COLUMN `pot_bank` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `manual_insentif`,
  ADD COLUMN `revisi` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `pot_bank`;
```

- [ ] **Step 2: Tambahkan kolom yang sama ke `schema.sql`** di dalam `CREATE TABLE employee_period_members` setelah `work_base_id`.

- [ ] **Step 3: Verifikasi**

Run: `go test ./internal/provision/`
Expected: PASS (atau tidak ada tes — tanpa error build).

- [ ] **Step 4: Commit**

```bash
git add scripts/2026-12-22-employee-period-members-snapshot.sql internal/provision/sql/schema.sql
git commit -m "feat(employee): tambah kolom snapshot dan manual di employee_period_members"
```

---

### Task 2: Helper snapshot group & salary (employeedata)

**Files:**
- Create: `internal/modules/employeedata/snapshot.go`
- Modify: `internal/modules/employeedata/helpers.go` (tambahkan varian `*DB` untuk `entitlementsFor`, `salaryRecordsForBefore`, `historiesFor`)
- Create: `internal/modules/employeedata/snapshot_integration_test.go`

**Interfaces:**
- Consumes: `componentDef`, `componentNominal`, `entitlementValues`, `tenureYearsFor`, `historyRows`, `payPeriod`.
- Produces (package `employeedata`):

```go
type periodGroupSnapshot struct {
    Label         string `json:"label"`
    MasterID      int64  `json:"master_id"`
    Code          string `json:"code"`
    Name          string `json:"name"`
    WorkPatternID *int64 `json:"work_pattern_id,omitempty"`
}

type salarySnapshotComponent struct {
    Code    string  `json:"code"`
    Name    string  `json:"name,omitempty"`
    Nominal float64 `json:"nominal"`
}

type salarySnapshot struct {
    EffectiveDate  string                   `json:"effective_date,omitempty"`
    SalaryRecordID int64                    `json:"salary_record_id,omitempty"`
    Components     []salarySnapshotComponent `json:"components"`
    Total          float64                  `json:"total"`
}

type periodMemberRef struct {
    ID         int64
    EmployeeID int64
}

func (h *handler) buildGroupsSnapshots(db *gorm.DB, employeeIDs []int64) (map[int64][]byte, error)
func (h *handler) buildSalarySnapshots(db *gorm.DB, p *payPeriod, employeeIDs []int64) (map[int64][]byte, error)
func (h *handler) refreshSnapshotsForRows(db *gorm.DB, p *payPeriod, rows []periodMemberRef) (int, error)
```

- [ ] **Step 1: Tulis tes integrasi yang gagal** (`HRIS_EMP_IT=1`, pola `salary_import_test.go`):

`TestRefreshSnapshotsForRows` menyisipkan employee, `pay_periods`, `employee_period_members`, 2 `employee_group_masters` + `employee_group_members` (termasuk duplikat label yang sama), `employee_salaries` (gaji_pokok 5000000) + `salary_components` (kode `GAJI_POKOK`, template `konektor`, `konfigurasi {"kolom":"gaji_pokok"}`) + `employee_salary_components`; panggil `refreshSnapshotsForRows(gdb, p, []periodMemberRef{{ID: memberID, EmployeeID: empID}})`; baca ulang kolom `groups` dan `salary_snapshot`: `groups` harus array dengan satu entri per label (duplikat label diratakan, `master_id` terkecil), `salary_snapshot.components[0].code == "GAJI_POKOK"` dan `nominal == 5000000`, `total == 5000000`. Bersihkan data di `t.Cleanup`.

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestRefreshSnapshotsForRows -v`
Expected: FAIL (fungsi belum ada / kolom belum ada jika skrip Task 1 belum dijalankan di DB dev).

- [ ] **Step 3: Implementasi**

- `helpers.go`: tambah `entitlementsForDB(db *gorm.DB, periodID int64, ids []int64) map[int64][]componentDef`, `salaryRecordsForBeforeDB(db, ids, date)`, `historiesForDB(db, ids)` dengan isi query yang sama seperti versi sekarang tetapi memakai `db`; versi method lama memanggilnya dengan `h.db()`.
- `snapshot.go`:
  - `buildGroupsSnapshots`: query `gm.employee_id, g.group_label, g.id, g.code, g.name, g.work_pattern_id` join `employee_group_masters g ON g.id = gm.employee_group_master_id AND g.deleted_at IS NULL` where `gm.deleted_at IS NULL AND gm.employee_id IN ?` order `g.id`; ambil entri pertama per `(employee_id, label)`; marshal array (tanpa entri → `[]`).
  - `buildSalarySnapshots`: pakai varian `*DB` untuk komponen, record (`p.StartDate`), dan histories; untuk tiap employee pakai `hist := histories[empID].current()`, `tenure := tenureYearsFor(hist, p.EndDate)`, `rec := records[empID]` (pointer untuk `entitlementValues`), nilai via `entitlementValues(comps[empID], recPtr, p, tenure)`; susun komponen berurutan `comps[empID]` dengan `Code = comp.upperCode()`, `Name = comp.Name`, `Nominal = values[comp.upperCode()]`; `Total` = jumlah nominal; `EffectiveDate` dari `rec.EffectiveDate`, `SalaryRecordID` dari `rec.ID`.
  - `refreshSnapshotsForRows`: kumpulkan employeeID unik, bangun kedua map, lalu per row `UPDATE employee_period_members SET groups = ?, salary_snapshot = ? WHERE id = ?`; kembali jumlah row terupdate.

- [ ] **Step 4: Jalankan, pastikan lulus**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestRefreshSnapshotsForRows -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/employeedata/snapshot.go internal/modules/employeedata/helpers.go internal/modules/employeedata/snapshot_integration_test.go
git commit -m "feat(employee): helper snapshot group dan nominal gaji karyawan periode"
```

---

### Task 3: Isi snapshot saat anggota ditambahkan (dan carry-forward)

**Files:**
- Modify: `internal/modules/employeedata/period.go` (`applyMembership`, `groupingPeriodCarryForward` tidak perlu diubah selain lewat `applyMembership`)
- Modify: `internal/modules/employeedata/snapshot_integration_test.go`

**Interfaces:**
- Consumes: `refreshSnapshotsForRows` (Task 2).
- Produces: `applyMembership` menghasilkan baris member dengan `groups` + `salary_snapshot` terisi.

- [ ] **Step 1: Tulis tes gagal** `TestApplyMembershipWritesSnapshots`: seed employee dengan work history di work base, group aktif, salary+komponen; panggil `h.applyMembership(p, empID, true, wbID, nil)`; assert `employee_period_members.groups` memuat group dan `salary_snapshot` tidak NULL. Lanjutkan: ubah group employee ke master lain, panggil `applyMembership` untuk periode berikutnya, assert snapshot periode baru memakai group baru (diambil ulang, bukan disalin).

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestApplyMembershipWritesSnapshots -v`
Expected: FAIL (`groups` NULL).

- [ ] **Step 3: Implementasi**

Di `applyMembership` (period.go), setelah `tx.Exec("INSERT INTO employee_period_members ...")`, ambil id baris baru (`SELECT id FROM employee_period_members WHERE uuid = ?`) lalu panggil `h.refreshSnapshotsForRows(tx, p, []periodMemberRef{{ID: id, EmployeeID: employeeID}})` sebelum `prepareForEmployeeTx`; galat mengembalikan error transaksi.

- [ ] **Step 4: Jalankan, pastikan lulus**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestApplyMembershipWritesSnapshots -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/employeedata/period.go internal/modules/employeedata/snapshot_integration_test.go
git commit -m "feat(employee): isi snapshot group dan gaji saat anggota periode ditambahkan"
```

---

### Task 4: Endpoint Update Data periode

**Files:**
- Create: `internal/modules/employeedata/period_snapshot.go`
- Modify: `internal/modules/employeedata/module.go` (route di grup `RequireUpdate("employee_salaries")`)
- Modify: `internal/modules/employeedata/snapshot_integration_test.go`

**Interfaces:**
- Consumes: `refreshSnapshotsForRows`, `periodLockedTx`, `periodByCode`, `inputInt64`, `decodeJSON`, `auth.UserFrom`.
- Produces: `func (h *handler) periodUpdateData(w http.ResponseWriter, r *http.Request)`; route `POST /api/v1/employees/grouping/period/update-data`.

- [ ] **Step 1: Tulis tes gagal** `TestPeriodUpdateDataRefreshesSnapshots`: seed periode + member dengan `groups = NULL`/stale dan group aktif; panggil handler via `httptest` body `{"work_base_id":wbID,"period":code}`; assert 200, `data.updated == 1`, dan `groups`/`salary_snapshot` terisi. Tes kedua: sisipkan `pay_records` dengan `locked_at` untuk periode itu → assert 422 dan snapshot tidak berubah.

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestPeriodUpdateData -v`
Expected: FAIL (route/handler belum ada).

- [ ] **Step 3: Implementasi**

Handler `periodUpdateData`: decode body `{work_base_id, period}`; validasi work base (`h.workBaseExists`) dan periode (`h.periodByCode`) sama seperti `groupingPeriodCarryForward`; dalam `h.db().Transaction`:
- jika `h.periodLockedTx(tx, p.ID)` → respons 422 `"Payroll periode ini sudah dikunci — snapshot tidak dapat diperbarui."`
- ambil rows `SELECT id, employee_id FROM employee_period_members WHERE pay_period_id = ? AND work_base_id = ?`
- panggil `h.refreshSnapshotsForRows(tx, p, rows)`; respons `{"message":"Snapshot karyawan periode diperbarui.","data":{"updated":n,"total":len(rows)}}`.
Daftarkan route di `module.go` dalam grup `RequireUpdate("employee_salaries")`.

- [ ] **Step 4: Jalankan, pastikan lulus**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestPeriodUpdateData -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/employeedata/period_snapshot.go internal/modules/employeedata/module.go internal/modules/employeedata/snapshot_integration_test.go
git commit -m "feat(employee): endpoint update data snapshot karyawan periode"
```

---

### Task 5: Endpoint inline edit kolom manual

**Files:**
- Modify: `internal/modules/employeedata/period_snapshot.go`
- Modify: `internal/modules/employeedata/module.go`
- Modify: `internal/modules/employeedata/snapshot_integration_test.go`

**Interfaces:**
- Consumes: `periodByCode`, `payrollLockedTx`, `httpx`.
- Produces: `func (h *handler) periodMemberFieldsUpdate(w http.ResponseWriter, r *http.Request)`; route `PATCH /api/v1/employees/grouping/period/member-fields`.

Request body:
```json
{"work_base_id": 1, "period": "2026-12", "employee_id": 7,
 "manual_insentif": 500000, "pot_bank": 100000, "revisi": -50000}
```
Field bertipe `*float64`; hanya field yang dikirim (non-nil) yang diubah. Response `data` berisi `employee_id`, `manual_insentif`, `pot_bank`, `revisi` terbaru.

- [ ] **Step 1: Tulis tes gagal** `TestPeriodMemberFieldsUpdate`: (a) kirim hanya `manual_insentif` → tersimpan, `revisi`/`pot_bank` tetap nilai lama; (b) `revisi: -50000` diterima 200; (c) `manual_insentif: -1` dan `pot_bank: -1` → 422; (d) employee bukan member periode → 422; (e) `pay_records` terkunci untuk employee+periode → 422 dan nilai tidak berubah; (f) body tanpa satu pun field → 422.

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestPeriodMemberFieldsUpdate -v`
Expected: FAIL.

- [ ] **Step 3: Implementasi**

Decode body; validasi work base, periode, employee_id; minimal satu pointer non-nil; `manual_insentif < 0 || pot_bank < 0` → 422. Dalam transaksi: cari baris `employee_period_members` `WHERE employee_id = ? AND pay_period_id = ? AND work_base_id = ?` (tidak ada → 422 `"Karyawan bukan anggota periode ini."`); cek `h.payrollLockedTx(tx, employeeID, p.ID)` → 422 `"Payroll periode ini sudah dikunci."`; bangun `map[string]any` hanya field non-nil + `updated_by`/`updated_at`; `UPDATE employee_period_members WHERE id = ?`; baca ulang ketiga kolom; respons JSON `{"message":"Data karyawan periode diperbarui.","data":{...}}`.

- [ ] **Step 4: Jalankan, pastikan lulus**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestPeriodMemberFieldsUpdate -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/employeedata/period_snapshot.go internal/modules/employeedata/module.go internal/modules/employeedata/snapshot_integration_test.go
git commit -m "feat(employee): inline edit kolom manual karyawan periode"
```

---

### Task 6: Endpoint pengaturan tab filter group halaman periode

**Files:**
- Create: `internal/modules/employeedata/period_board_settings.go`
- Modify: `internal/modules/employeedata/module.go`
- Create: `internal/modules/employeedata/period_board_settings_integration_test.go`

**Interfaces:**
- Consumes: tabel `system_settings`, `employee_group_masters`, `auth.UserFrom`.
- Produces:
  - GET `/api/v1/employees/grouping/period/settings` → `{"data":{"display_group_label":"MANAJEMEN GAJI","display_tabs":[],"labels":[...],"masters":[{"id","group_label","code","name"}]}}`
  - PUT `/api/v1/employees/grouping/period/settings` body `{"display_group_label":"...","display_tabs":[{"id","name","codes":[]}]}`
  - Tersimpan di `system_settings` group `'employees'`, key `'period_member_board'`, value JSON `{display_group_label, display_tabs}`; `masters` = `employee_group_masters` `is_active = 1 AND deleted_at IS NULL`.

- [ ] **Step 1: Tulis tes integrasi gagal** `TestPeriodBoardSettings`: GET tanpa baris → default label `"MANAJEMEN GAJI"`, `display_tabs: []`; PUT satu tab `{id:"v1",name:"Harian",codes:["A"]}` → 200; GET mengembalikan tab tersebut; PUT `display_tabs` bukan array → 422. Cleanup baris `system_settings` key itu.

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestPeriodBoardSettings -v`
Expected: FAIL.

- [ ] **Step 3: Implementasi**

`period_board_settings.go`: baca `value` dari `system_settings` (`key = 'period_member_board' AND deleted_at IS NULL`); decode; default bila kosong. GET menyertakan `labels` unik dan `masters` aktif. PUT memvalidasi `display_tabs` berupa array (selain itu 422), marshal JSON, upsert mengikuti pola `upsertSystemSetting` payroll (`UPDATE ... WHERE id` / `INSERT ...`), pakai `uuid4()`, `nowTS()`. Daftarkan GET di grup `RequireView("employee_salaries")`, PUT di `RequireUpdate("employee_salaries")`.

- [ ] **Step 4: Jalankan, pastikan lulus**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestPeriodBoardSettings -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/employeedata/period_board_settings.go internal/modules/employeedata/period_board_settings_integration_test.go internal/modules/employeedata/module.go
git commit -m "feat(employee): pengaturan tab filter group tab karyawan periode"
```

---

### Task 7: GET period board mengembalikan snapshot & kolom manual

**Files:**
- Modify: `internal/modules/employeedata/period.go` (`groupingPeriod`)
- Modify: `internal/modules/employeedata/snapshot_integration_test.go`

**Interfaces:**
- Consumes: kolom baru `employee_period_members`.
- Produces: setiap row `employees[]` di respons GET `/api/v1/employees/grouping/period` memiliki field: `groups` (array, `[]` bila NULL), `manual_insentif`, `pot_bank`, `revisi` (number), `locked` (bool), dan `salary_components` diambil dari `salary_snapshot.components` bila snapshot ada (fallback hitung live seperti sekarang bila NULL).

- [ ] **Step 1: Tulis tes gagal** `TestGroupingPeriodExposesSnapshotFields`: seed member dengan snapshot manual (groups, salary_snapshot, manual fields) dan snapshot NULL; panggil `groupingPeriod` via httptest (`work_base_id`, `period`); assert row snapshot memuat `groups[].code`, kolom manual, `locked=false`, dan `salary_components` sesuai snapshot (bukan live); row tanpa snapshot fallback ke live tanpa error.

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestGroupingPeriodExposesSnapshotFields -v`
Expected: FAIL.

- [ ] **Step 3: Implementasi**

Di `groupingPeriod`: ganti `memberSet(h.periodMemberIDs(p.ID, &wbID))` dengan query ke `employee_period_members` (`employee_id, groups, salary_snapshot, manual_insentif, pot_bank, revisi`) untuk `pay_period_id` + `work_base_id`; simpan map employeeID→memberRow. Ambil set employee yang payroll-nya terkunci (`SELECT DISTINCT employee_id FROM pay_records WHERE pay_period_id = ? AND locked_at IS NOT NULL AND deleted_at IS NULL`). Saat membangun `row`: `groups` di-unmarshal dari JSON (NULL→`[]`), isi tiga kolom manual, `locked`. Untuk `salary_components`: bila `salary_snapshot` ada, pakai komponennya; bila tidak, jalankan perhitungan live yang sudah ada.

- [ ] **Step 4: Jalankan, pastikan lulus**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestGroupingPeriodExposesSnapshotFields -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/employeedata/period.go internal/modules/employeedata/snapshot_integration_test.go
git commit -m "feat(employee): payload papan periode memuat snapshot group, gaji, dan kolom manual"
```

---

### Task 8: Payroll — `manual_insentif` menggantikan `employee_salaries.insentif`

**Files:**
- Modify: `internal/modules/payroll/readservice/read_service.go` (`salaryRecords` / `SalaryValuesBatch`)
- Modify: `internal/modules/payroll/readservice/read_service_integration_test.go`
- Modify: `internal/modules/attendance/overtime_engine_job.go` (`loadHitungUangSalaries`)
- Modify: `internal/modules/attendance/overtime_money_job_test.go`

**Interfaces:**
- Consumes: `employee_period_members.manual_insentif`.
- Produces:
  - `func manualInsentifByPeriod(db *gorm.DB, periodID int64, employeeIDs []int64) map[int64]float64` di `payroll/readservice` (nilai untuk karyawan yang punya baris member di periode itu; bila tidak ada baris, pakai nilai salary seperti sekarang).
  - `func (h *handler) loadHitungUangSalaries(employeeIDs []int64, periodID int64, periodEnd string) (map[int64]hitungUangSalary, error)`.

- [ ] **Step 1: Tulis tes gagal** di `read_service_integration_test.go` (`HRIS_PAYROLL_IT=1`): seed karyawan dengan `employee_salaries.insentif = 100000`, komponen `INSENTIF` template `konektor` kolom `insentif` (+ entitlement di period), dan baris `employee_period_members.manual_insentif = 250000`; assert `SalaryValuesBatch(db, []int64{empID}, periodID)[empID]["INSENTIF"] == 250000`. Tambah kasus tanpa baris member → tetap 100000.

Di `attendance/overtime_money_job_test.go`: tambah kasus manual insentif overriding salary insentif pada baris insentif (`total_insentif` / row insentif = manual).

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll/readservice -run TestSalaryValuesManualInsentif -v`
Expected: FAIL.

- [ ] **Step 3: Implementasi**

- readservice: setelah `records, err := salaryRecords(s.db, employeeIDs, period.StartDate)`, panggil `manual := manualInsentifByPeriod(s.db, periodID, employeeIDs)`; untuk tiap empID yang ada di map, set `records[empID]["insentif"] = manual[empID]` sebelum `resolveComponentValues`.
- attendance: ubah `loadHitungUangSalaries` menerima `periodID`; setelah query salary, query `SELECT employee_id, manual_insentif FROM employee_period_members WHERE pay_period_id = ? AND employee_id IN ?`, timpa `out[id].Insentif` untuk id yang ada; sesuaikan pemanggil di `runHitungUangJob` dan tes/helper pemanggil lain.

- [ ] **Step 4: Jalankan, pastikan lulus**

Run: `HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll/readservice -run TestSalaryValuesManualInsentif -v`
Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestHitungUang -v` (env name sesuai tes attendance yang ada)
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/payroll/readservice/read_service.go internal/modules/payroll/readservice/read_service_integration_test.go internal/modules/attendance/overtime_engine_job.go internal/modules/attendance/overtime_money_job_test.go
git commit -m "feat(payroll): manual_insentif karyawan periode menggantikan insentif salary"
```

---

### Task 9: Payroll — `revisi` menggantikan nilai otomatis segmen A

**Files:**
- Modify: `internal/modules/payroll/gaji.go` (dua tempat: generate sekitar baris 303 dan regenerate sekitar baris 1245)
- Modify/Add tes: `internal/modules/payroll/payroll_integration_test.go` (atau file tes payroll lain yang relevan, gated `HRIS_PAYROLL_IT=1`)

**Interfaces:**
- Consumes: `employee_period_members.revisi` untuk periode target segmen.
- Produces: helper `func memberRevisiByPeriod(db *gorm.DB, periodID int64, employeeIDs []int64) map[int64]float64` di package `payroll`.

- [ ] **Step 1: Tulis tes gagal**: seed member periode dengan `revisi = 150000` dan karyawan dengan `tunjangan_masa_kerja > 0`; generate payroll dengan split segmen A; assert `pay_records.revisi` segmen A = `150000` (bukan `-tunjangan_masa_kerja`); tanpa isian (default 0) -> revisi segmen A = 0; segmen non-A tetap sesuai perilaku lama.

- [ ] **Step 2: Jalankan, pastikan gagal**

Run: `HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll -run TestPayrollRevisiSegmentA -v`
Expected: FAIL.

- [ ] **Step 3: Implementasi**

Tambah `memberRevisiByPeriod(db, target.ID, employeeIDs)` (query `employee_period_members` untuk `pay_period_id` + `employee_id IN ?`; karyawan tanpa baris → 0). Di kedua jalur perhitungan, ganti:
```go
revisi := 0.0
if isPart1 {
    revisi = -tjMasaKerja
}
```
menjadi `revisi := 0.0; if isPart1 { revisi = revisiByPeriod[empID] }` (cache per target period seperti `salaryCache`).

- [ ] **Step 4: Jalankan, pastikan lulus**

Run: `HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll -run TestPayrollRevisiSegmentA -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/payroll/gaji.go internal/modules/payroll/payroll_integration_test.go
git commit -m "feat(payroll): revisi manual karyawan periode menggantikan revisi segmen A"
```

---

### Task 10: Frontend — Offcanvas dukung sisi kiri

**Files:**
- Modify: `web/src/Components/Offcanvas.vue`

**Interfaces:**
- Consumes: props `show`, `title`, `subtitle`, `size`, `closeable`.
- Produces: prop baru `side: { type: String, default: 'right' }` (`'right' | 'left'`); `left` memakai `left-0 border-r` dan animasi slide dari kiri.

- [ ] **Step 1: Implementasi** — tambah prop `side`; hitung kelas panel (`right-0 border-l` vs `left-0 border-r`) dan kelas transisi (`translate-x-full` vs `-translate-x-full`) lewat computed; binding `:enter-from-class` / `:leave-to-class`. Default tetap `right` sehingga pemakai lama tidak berubah.

- [ ] **Step 2: Verifikasi build**

Run: `cd web && npm run build`
Expected: build sukses.

- [ ] **Step 3: Commit**

```bash
git add web/src/Components/Offcanvas.vue
git commit -m "feat(ui): offcanvas mendukung sisi kiri"
```

---

### Task 11: Frontend — drawer "Belum Masuk Periode" & kolom tabel baru

**Files:**
- Modify: `web/src/Pages/Admin/Employees/Salaries/Components/PeriodBoard.vue`

**Interfaces:**
- Consumes: respons GET `grouping/period` (Task 7): tiap employee punya `groups`, `manual_insentif`, `pot_bank`, `revisi`, `locked`, `salary_components`.
- Produces: tabel full width + drawer kiri.

- [ ] **Step 1: Implementasi**
  - Ganti layout grid 2 kolom dengan satu `BaseCard` full width untuk tabel karyawan periode. Pindahkan tabel "Belum Masuk Periode" ke `<Offcanvas side="left" :show="showNotInPeriod" title="Belum Masuk Periode">`; tombol header `Belum Masuk Periode ({{ notInPeriod.length }})` membukanya; di dalam drawer tetap ada `DataTable` selectable + pencarian + tombol `Masukkan {{ leftSelection.length }}`. Setelah berhasil memasukkan, muat ulang papan dan clear selection.
  - `headers.right` = `Nama`, `Komponen Gaji` (`salary`), `Group` (`groups`), `Manual Insentif` (`manual_insentif`), `Pot. Bank` (`pot_bank`), `Revisi` (`revisi`), `actions` (ikom `bx-x`, title "Keluarkan dari periode"). Hapus kolom & template Status Kontrak / Status Kepegawaian.
  - Sel `group`: badge per entri `item.groups` (tampilkan `entry.name || entry.code`, `title` label). Bila kosong: `—`.
  - Sel angka: `rupiah(...)` (atau `—` bila 0? tampilkan `Rp0` apa adanya; revisi negatif tampil `-Rp...`).
  - `Komponen Gaji`: tetap render chips dari `item.salary_components` (snapshot atau fallback live).

- [ ] **Step 2: Verifikasi build**

Run: `cd web && npm run build`
Expected: build sukses.

- [ ] **Step 3: Commit**

```bash
git add web/src/Pages/Admin/Employees/Salaries/Components/PeriodBoard.vue
git commit -m "feat(employee-ui): drawer karyawan belum masuk periode dan kolom baru papan periode"
```

---

### Task 12: Frontend — inline edit & tombol Update Data

**Files:**
- Modify: `web/src/Pages/Admin/Employees/Salaries/Components/PeriodBoard.vue`

**Interfaces:**
- Consumes: `PATCH /api/v1/employees/grouping/period/member-fields` (Task 5), `POST /api/v1/employees/grouping/period/update-data` (Task 4).
- Produces: edit sel angka + tombol Update Data.

- [ ] **Step 1: Implementasi**
  - State `editing = ref(null)` (`{ employeeId, field, value }`) dan `savingCell = ref(false)`.
  - Sel `manual_insentif`/`pot_bank`/`revisi`: bila `editing` cocok, render `<input type="number" step="any">`; Enter/blur memanggil `saveField(item, field, value)`; Escape batal. `saveField` kirim `patch('/api/v1/employees/grouping/period/member-fields', { work_base_id, period, employee_id, [field]: Number(value) })`, update baris dari `response.data`, notifikasi error dan kembalikan nilai lama bila gagal. Sel nonaktif (tidak bisa diklik) bila `!canManage || item.locked`.
  - Tombol `Update Data` di header kanan (dekat tombol Salin/Update dari file): konfirmasi, `isSaving`, `post('/api/v1/employees/grouping/period/update-data', {work_base_id, period})`, notifikasi `Snapshot diperbarui: {{data.updated}} karyawan`, `await fetchBoard()`.

- [ ] **Step 2: Verifikasi build**

Run: `cd web && npm run build`
Expected: build sukses.

- [ ] **Step 3: Commit**

```bash
git add web/src/Pages/Admin/Employees/Salaries/Components/PeriodBoard.vue
git commit -m "feat(employee-ui): inline edit kolom manual dan tombol update data periode"
```

---

### Task 13: Frontend — filter tab group & panel pengaturannya

**Files:**
- Create: `web/src/Pages/Admin/Employees/Salaries/Components/PeriodBoardSettingsOffcanvas.vue`
- Modify: `web/src/Pages/Admin/Employees/Salaries/Components/PeriodBoard.vue`

**Interfaces:**
- Consumes: GET/PUT `/api/v1/employees/grouping/period/settings` (Task 6); `item.groups` (array `{label, master_id, code, name}`).
- Produces: pita tab filter + offcanvas pengaturan sendiri.

- [ ] **Step 1: Implementasi**
  - `PeriodBoard.vue`: state `displayGroupLabel`, `displayTabs`, `activeViewTab` (default `'all'`), `showSettings`. Muat GET settings saat mount/fetchBoard bersama `workBaseId`. Hitung `viewTabItems = [{key:'all', label:'Semua'}, ...displayTabs.map(t => ({key:t.id, label:t.name}))]`; render `PageTabs variant="strip"` di atas tabel. Filter `inPeriod`: bila tab aktif punya `codes`, tampilkan karyawan yang punya minimal satu `item.groups[].code` di `codes`; tab `all` tanpa filter. Drawer "Belum Masuk Periode" tidak ikut difilter.
  - Tombol ikon pengaturan membuka `PeriodBoardSettingsOffcanvas`: fetch GET settings, pilih `display_group_label` (dari `labels`), CRUD tab `{id, name, codes[]}` (buat, hapus, ubah nama, tempel/lepas kode dari `masters` yang `group_label === display_group_label`, pola mengikuti `ManualSyncSettingsOffcanvas.vue`), simpan lewat PUT, emit `saved` → PeriodBoard memuat ulang settings.

- [ ] **Step 2: Verifikasi build**

Run: `cd web && npm run build`
Expected: build sukses.

- [ ] **Step 3: Commit**

```bash
git add web/src/Pages/Admin/Employees/Salaries/Components/PeriodBoard.vue web/src/Pages/Admin/Employees/Salaries/Components/PeriodBoardSettingsOffcanvas.vue
git commit -m "feat(employee-ui): filter tab group papan periode dengan pengaturan sendiri"
```

---

### Task 14: Verifikasi menyeluruh & dokumentasi rilis

**Files:**
- Modify: `docs/superpowers/specs/2026-12-22-employee-period-members-design.md` (centang status selesai bila perlu)

**Interfaces:**
- Consumes: seluruh task sebelumnya.

- [ ] **Step 1: Build & tes**

Run:
```
go build ./...
go test ./internal/domain/ ./internal/provision/ ./internal/modules/employeedata/ ./internal/modules/payroll/... ./internal/modules/attendance/ ./internal/modules/employees/
cd web && npm run build
```
Expected: semua lulus/build sukses.

- [ ] **Step 2: Tes integrasi (DB dev tersedia)**

Run:
```
HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run "Snapshot|PeriodUpdateData|PeriodMemberFieldsUpdate|PeriodBoardSettings|GroupingPeriodExposesSnapshotFields|ApplyMembershipWritesSnapshots" -v
HRIS_PAYROLL_IT=1 go test ./internal/modules/payroll/... -run "ManualInsentif|RevisiSegmentA" -v
```
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add docs/superpowers/specs/2026-12-22-employee-period-members-design.md
git commit -m "docs(employee): catat penyelesaian rencana snapshot karyawan periode"
```
