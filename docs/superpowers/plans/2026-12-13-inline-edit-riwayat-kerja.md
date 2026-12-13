# Inline Edit Riwayat Kerja (Superadmin) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Superadmin dapat memperbaiki 8 kolom `employee_work_histories` langsung di baris tabel Riwayat Pekerjaan lewat satu endpoint khusus.

**Architecture:** Satu endpoint `PATCH .../work-histories/{history}/repair` (superadmin-only) menangani kedelapan field dalam satu transaksi, melewati guard transaksi tetapi tetap menjaga validasi struktural dan menulis `audit_logs`. Frontend memakai mode edit per baris dengan satu tombol Simpan; komponen tabel tetap memakai `DataTable` yang ada.

**Tech Stack:** Go 1.27, chi, GORM, MySQL; Vue 3, Vite, Tailwind.

**Spec:** `docs/superpowers/specs/2026-12-13-inline-edit-riwayat-kerja-design.md`

## Global Constraints

- Working tree utama berisi perubahan rehire yang **belum di-commit**. Jalankan rencana ini di worktree terpisah (lihat Execution Setup) agar `module.go` yang sudah berubah tidak ikut ter-commit.
- Endpoint baru **hanya** boleh menerima delapan field: `employment_status`, `contract_type`, `payroll_cycle`, `start_date`, `end_date`, `actual_end`, `tenure_start_date`, `periode_aktif`.
- Endpoint baru **tidak boleh** menulis `work_base_id`, `department_id`, `position_id`, `salary_grade_id`, `change_reason`, `notes`, `company_id`, `employee_id`, `id`, `uuid`, kolom audit, atau `deleted_at`.
- `correctionBlockers` dilewati; validasi tanggal, overlap, dan satu-periode-aktif **tetap** berlaku.
- Setiap penyimpanan menulis satu baris `audit_logs` dengan `context = 'main'`, `action = 'employee.work_history.repair'`, `model_type = 'employee_work_histories'`, `model_id = <history id>`.
- Tidak ada perhitungan ulang payroll, absensi, cuti, roster, kontrak, atau `employees.is_active`.
- Perubahan UI hanya di `TabRiwayatKerja.vue`; modal koreksi yang ada tetap dipertahankan untuk field lain.
- Frontend tidak punya test runner. Verifikasi frontend = `npm run build` berhasil + smoke test manual.

## Review Focus

1. **Periode yang sudah dirujuk pengakhiran/payroll** — superadmin harus bisa memperbaikinya (normal correction menolak). Test: `TestRepairPeriodBypassesTerminationBlocker`.
2. **Menyalakan periode aktif kedua** — harus ditolak, bukan menghasilkan dua periode aktif. Test: `TestRepairPeriodRejectsSecondActive`.
3. **`actual_end` tidak konsisten** — setelah `end_date`, atau diisi saat periode masih berjalan, harus ditolak dengan field error. Test: `TestRepairPeriodValidatesDates`.
4. **Perubahan tanggal menimbulkan overlap** — harus ditolak dan tidak ada partial update. Test: `TestRepairPeriodRejectsOverlap`.
5. **Field di luar delapan field** — `work_base_id`, `notes`, `company_id` tidak boleh ikut tersimpan. Test: `TestRepairPeriodDataKeepsOnlyAllowedFields` dan `TestRepairPeriodIgnoresUnsupportedFields`.

## Execution Setup

Di root repo (working tree utama), buat worktree baru dari HEAD saat ini lalu salin dokumen spec/plan (keduanya belum di-commit):

```bash
git worktree add .claude/worktrees/feat-inline-edit-riwayat -b feat/inline-edit-riwayat-kerja
cp docs/superpowers/specs/2026-12-13-inline-edit-riwayat-kerja-design.md \
   .claude/worktrees/feat-inline-edit-riwayat/docs/superpowers/specs/
cp docs/superpowers/plans/2026-12-13-inline-edit-riwayat-kerja.md \
   .claude/worktrees/feat-inline-edit-riwayat/docs/superpowers/plans/
cd .claude/worktrees/feat-inline-edit-riwayat
```

Semua perintah dan path di bawah dijalankan dari root worktree tersebut.

---

### Task 1: Model baca riwayat kerja

**Files:**
- Modify: `internal/modules/employees/workhistory_handlers.go`
- Modify: `internal/modules/employees/konstanta.go`
- Test: `internal/modules/employees/workhistory_repair_test.go` (baru)

**Interfaces:**
- Consumes: `historyResource(row workRow, k allKonstanta, departments, positions map[int64]string, bases map[int64]workBaseRow) httpx.H`; `konstantaSet.labelFor`, `konstantaSet.warnaFor`.
- Produces: key response `actual_end`, `payroll_cycle_label`; method `func (k allKonstanta) statusLabelFor(code string) any` dan `func (k allKonstanta) statusWarnaFor(code string) any` untuk fallback ke grup `termination_type`.

- [ ] **Step 1: Tulis tes yang gagal**

Buat `internal/modules/employees/workhistory_repair_test.go`:

```go
package employees

import "testing"

func TestHistoryResourceIncludesRepairFields(t *testing.T) {
	row := workRow{ID: 7, ActualEnd: "2026-12-20", PayrollCycle: "monthly", EmploymentStatus: "contract"}
	k := allKonstanta{
		employment: konstantaSet{label: map[string]string{"contract": "Kontrak"}, warna: map[string]string{"contract": "warning"}},
		payroll:    konstantaSet{label: map[string]string{"monthly": "Bulanan"}},
	}
	res := historyResource(row, k, map[int64]string{}, map[int64]string{}, map[int64]workBaseRow{})

	if res["actual_end"] != "2026-12-20" {
		t.Fatalf("actual_end = %v, want 2026-12-20", res["actual_end"])
	}
	if res["payroll_cycle_label"] != "Bulanan" {
		t.Fatalf("payroll_cycle_label = %v, want Bulanan", res["payroll_cycle_label"])
	}
}

func TestHistoryResourceLabelsTerminationStatus(t *testing.T) {
	row := workRow{ID: 8, EmploymentStatus: "resign"}
	k := allKonstanta{
		employment:  konstantaSet{label: map[string]string{}, warna: map[string]string{}},
		termination: konstantaSet{label: map[string]string{"resign": "Resign"}, warna: map[string]string{"resign": "neutral"}},
	}
	res := historyResource(row, k, map[int64]string{}, map[int64]string{}, map[int64]workBaseRow{})

	if res["employment_status_label"] != "Resign" {
		t.Fatalf("employment_status_label = %v, want Resign", res["employment_status_label"])
	}
	if res["employment_status_warna"] != "neutral" {
		t.Fatalf("employment_status_warna = %v, want neutral", res["employment_status_warna"])
	}
}
```

- [ ] **Step 2: Jalankan tes, pastikan gagal**

Run: `go test ./internal/modules/employees -run 'TestHistoryResource' -v`
Expected: FAIL — `actual_end`/`payroll_cycle_label` nil, label status `resign` masih `resign` (fallback kode) bukan `Resign`.

- [ ] **Step 3: Implementasi**

Di `internal/modules/employees/konstanta.go`, tambahkan dua method pada `allKonstanta`:

```go
func (k allKonstanta) statusLabelFor(code string) any {
	if code == "" {
		return nil
	}
	if label, ok := k.employment.label[code]; ok {
		return label
	}
	if label, ok := k.termination.label[code]; ok {
		return label
	}
	return code
}

func (k allKonstanta) statusWarnaFor(code string) any {
	if warna, ok := k.employment.warna[code]; ok {
		return warna
	}
	if warna, ok := k.termination.warna[code]; ok {
		return warna
	}
	return nil
}
```

Di `internal/modules/employees/workhistory_handlers.go`, ubah `historyResource`:

```go
"employment_status":       strOrNil(row.EmploymentStatus),
"employment_status_label": k.statusLabelFor(row.EmploymentStatus),
"employment_status_warna": k.statusWarnaFor(row.EmploymentStatus),
"contract_type":           strOrNil(row.ContractType),
"contract_type_label":     k.contract.labelFor(row.ContractType),
"contract_type_warna":     k.contract.warnaFor(row.ContractType),
"change_reason":           strOrNil(row.ChangeReason),
"change_reason_label":     k.change.labelFor(row.ChangeReason),
"start_date":              strOrNil(row.StartDate),
"end_date":                strOrNil(row.EndDate),
"actual_end":              strOrNil(row.ActualEnd),
"tenure_start_date":       strOrNil(row.TenureStartDate),
"payroll_cycle":           strOrNil(row.PayrollCycle),
"payroll_cycle_label":     k.payroll.labelFor(row.PayrollCycle),
```

- [ ] **Step 4: Jalankan tes, pastikan lulus**

Run: `go test ./internal/modules/employees -run 'TestHistoryResource' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/employees/workhistory_handlers.go internal/modules/employees/konstanta.go internal/modules/employees/workhistory_repair_test.go
git commit -m "feat(employees): lengkapi data riwayat kerja untuk edit inline" \
  -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 2: Endpoint perbaikan superadmin

**Files:**
- Create: `internal/modules/employees/workhistory_repair.go`
- Modify: `internal/modules/employees/workhistory_service.go` (tambah case `actual_end` dan `periode_aktif` di `valueOf`)
- Modify: `internal/modules/employees/module.go` (daftarkan route)
- Test: `internal/modules/employees/workhistory_repair_integration_test.go` (baru)

**Interfaces:**
- Consumes: `employeeOr404`, `readPayload`, `parseInt`, `respondErrors`, `respondWorkError`, `currentUserID`, `lockEmployee`, `periodByID`, `assertNoOverlap`, `valueOf`, `boolValue`, `stringValue`, `nilIfEmpty`, `uuid4`.
- Produces:
  - `func (h *handler) workHistoryRepair(w http.ResponseWriter, r *http.Request)`
  - `func (h *handler) repairPeriod(employeeID, periodID int64, data map[string]any, actor int64) (workRow, error)`
  - `func repairPeriodData(p *payload) map[string]any`
  - `var repairPeriodFields []string`
  - `func writeRepairAudit(tx *gorm.DB, period workRow, changes map[string]any, actor int64) error`

- [ ] **Step 1: Tulis tes yang gagal**

Buat `internal/modules/employees/workhistory_repair_integration_test.go`. Tes integrasi memakai fixture yang sudah ada dan hanya berjalan dengan `HRIS_EMP_IT=1`.

```go
package employees

import (
	"os"
	"testing"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func newRepairFixture(t *testing.T) (*handler, *gorm.DB, historicalFixture) {
	t.Helper()
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	if _, err := db.SeedKonstanta(gdb); err != nil {
		t.Fatalf("seed konstanta: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	fx := newHistoricalFixture(t, gdb)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM audit_logs WHERE model_type = 'employee_work_histories'
			AND model_id IN (SELECT id FROM employee_work_histories WHERE employee_id = ?)`, fx.id)
		gdb.Exec(`DELETE FROM employee_terminations WHERE employee_id = ?`, fx.id)
		fx.cleanup()
	})
	return h, gdb, fx
}

func TestRepairPeriodDataKeepsOnlyAllowedFields(t *testing.T) {
	p := &payload{values: map[string]any{
		"employment_status": "permanent",
		"actual_end":        "2026-12-20",
		"periode_aktif":     true,
		"work_base_id":      float64(99),
		"notes":             "diabaikan",
	}}
	data := repairPeriodData(p)

	if _, ok := data["work_base_id"]; ok {
		t.Fatal("work_base_id tidak boleh lolos ke endpoint repair")
	}
	if _, ok := data["notes"]; ok {
		t.Fatal("notes tidak boleh lolos ke endpoint repair")
	}
	if data["employment_status"] != "permanent" || data["actual_end"] != "2026-12-20" || data["periode_aktif"] != true {
		t.Fatalf("field yang diizinkan hilang/berubah: %#v", data)
	}
}

func TestRepairPeriodUpdatesAllFieldsAndAudits(t *testing.T) {
	h, gdb, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}

	updated, err := h.repairPeriod(fx.id, id, map[string]any{
		"employment_status": "permanent",
		"contract_type":     "pkwtt",
		"payroll_cycle":     "monthly",
		"start_date":        "2026-06-01",
		"end_date":          "2026-12-31",
		"actual_end":        "2026-12-20",
		"tenure_start_date": "2025-06-01",
		"periode_aktif":     false,
	}, 1)
	if err != nil {
		t.Fatalf("repair period: %v", err)
	}

	checks := []struct{ name, got, want string }{
		{"employment_status", updated.EmploymentStatus, "permanent"},
		{"contract_type", updated.ContractType, "pkwtt"},
		{"payroll_cycle", updated.PayrollCycle, "monthly"},
		{"start_date", updated.StartDate, "2026-06-01"},
		{"end_date", updated.EndDate, "2026-12-31"},
		{"actual_end", updated.ActualEnd, "2026-12-20"},
		{"tenure_start_date", updated.TenureStartDate, "2025-06-01"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
	if updated.PeriodeAktif != 0 {
		t.Errorf("periode_aktif = %d, want 0", updated.PeriodeAktif)
	}

	var auditCount int64
	gdb.Raw(`SELECT COUNT(*) FROM audit_logs WHERE model_type = 'employee_work_histories'
		AND model_id = ? AND action = 'employee.work_history.repair'`, id).Scan(&auditCount)
	if auditCount != 1 {
		t.Fatalf("audit rows = %d, want 1", auditCount)
	}
}

func TestRepairPeriodBypassesTerminationBlocker(t *testing.T) {
	h, gdb, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_terminations
		(uuid, employee_id, work_history_id, termination_type, termination_date, effective_date,
		 is_eligible_for_rehire, clearance_asset, clearance_finance, clearance_it, approval_status,
		 created_at, updated_at)
		VALUES (UUID(), ?, ?, 'contract_end', '2026-09-13', '2026-09-13', 0, 0, 0, 0, 'approved', NOW(), NOW())`,
		fx.id, id).Error; err != nil {
		t.Fatalf("insert termination: %v", err)
	}

	if _, err := h.correctPeriod(fx.id, id, map[string]any{"end_date": "2026-12-31"}, 1); err == nil {
		t.Fatal("correctPeriod seharusnya menolak periode yang sudah diakhiri")
	}

	updated, err := h.repairPeriod(fx.id, id, map[string]any{
		"end_date": "2026-12-31", "actual_end": "2026-12-20", "employment_status": "contract_end",
	}, 1)
	if err != nil {
		t.Fatalf("repair harus melewati blocker pengakhiran: %v", err)
	}
	if updated.EndDate != "2026-12-31" || updated.ActualEnd != "2026-12-20" || updated.EmploymentStatus != "contract_end" {
		t.Fatalf("periode tidak diperbarui: %#v", updated)
	}
}

func TestRepairPeriodRejectsSecondActive(t *testing.T) {
	h, gdb, fx := newRepairFixture(t)
	firstID, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, start_date, end_date, employment_status, contract_type, change_reason,
		 tenure_start_date, periode_aktif, created_at, updated_at)
		VALUES (UUID(), ?, '2027-01-01', '2027-06-30', 'contract', 'pkwt', 'historical', '2026-06-01', 0, NOW(), NOW())`,
		fx.id).Error; err != nil {
		t.Fatalf("insert second period: %v", err)
	}
	var secondID int64
	gdb.Raw(`SELECT id FROM employee_work_histories WHERE employee_id = ? AND start_date = '2027-01-01'`, fx.id).Scan(&secondID)

	if _, err := h.repairPeriod(fx.id, secondID, map[string]any{"periode_aktif": true}, 1); err == nil {
		t.Fatal("periode aktif kedua harus ditolak")
	}

	if _, err := h.repairPeriod(fx.id, firstID, map[string]any{"periode_aktif": false}, 1); err != nil {
		t.Fatalf("nonaktifkan periode pertama: %v", err)
	}
	updated, err := h.repairPeriod(fx.id, secondID, map[string]any{"periode_aktif": true}, 1)
	if err != nil {
		t.Fatalf("aktifkan periode kedua setelah yang pertama nonaktif: %v", err)
	}
	if updated.PeriodeAktif != 1 {
		t.Fatalf("periode_aktif = %d, want 1", updated.PeriodeAktif)
	}
}

func TestRepairPeriodValidatesDates(t *testing.T) {
	h, _, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}

	cases := []struct {
		name string
		data map[string]any
	}{
		{"end sebelum start", map[string]any{"end_date": "2026-05-01"}},
		{"actual setelah end", map[string]any{"end_date": "2026-12-31", "actual_end": "2027-01-01"}},
		{"actual tanpa end", map[string]any{"actual_end": "2026-06-15"}},
		{"tenure setelah start", map[string]any{"tenure_start_date": "2026-06-02"}},
		{"start kosong", map[string]any{"start_date": nil}},
	}
	for _, tc := range cases {
		if _, err := h.repairPeriod(fx.id, id, tc.data, 1); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
}

func TestRepairPeriodRejectsOverlap(t *testing.T) {
	h, _, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}
	if _, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2026-01-01", "end_date": "2026-03-31", "employment_status": "contract",
	}, 1); err != nil {
		t.Fatalf("historical period: %v", err)
	}

	if _, err := h.repairPeriod(fx.id, id, map[string]any{"start_date": "2026-03-01"}, 1); err == nil {
		t.Fatal("overlap harus ditolak")
	}
	if got := h.loadPeriod(id).StartDate; got != "2026-06-01" {
		t.Fatalf("start_date berubah menjadi %q setelah penolakan", got)
	}
}

func TestRepairPeriodIgnoresUnsupportedFields(t *testing.T) {
	h, _, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}

	updated, err := h.repairPeriod(fx.id, id, map[string]any{
		"employment_status": "contract",
		"work_base_id":      int64(999),
		"company_id":        int64(999),
		"notes":             "tidak boleh tersimpan",
	}, 1)
	if err != nil {
		t.Fatalf("repair period: %v", err)
	}
	if updated.WorkBaseID.Valid {
		t.Error("work_base_id tidak boleh berubah")
	}
	if updated.CompanyID.Valid {
		t.Error("company_id tidak boleh berubah")
	}
	if updated.Notes != "" {
		t.Errorf("notes = %q, want kosong", updated.Notes)
	}
}
```

- [ ] **Step 2: Jalankan tes, pastikan gagal**

Run (bash): `HRIS_EMP_IT=1 go test ./internal/modules/employees -run 'TestRepairPeriod' -v`
Run (PowerShell): `$env:HRIS_EMP_IT='1'; go test ./internal/modules/employees -run 'TestRepairPeriod' -v`
Expected: FAIL — build error karena `repairPeriodData`, `repairPeriod`, dan `writeRepairAudit` belum ada.

- [ ] **Step 3: Implementasi `workhistory_repair.go`**

Buat `internal/modules/employees/workhistory_repair.go`:

```go
package employees

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/httpx"
)

var repairPeriodFields = []string{
	"employment_status", "contract_type", "payroll_cycle",
	"start_date", "end_date", "actual_end", "tenure_start_date", "periode_aktif",
}

// repairPeriodData hanya mengambil delapan field yang boleh diperbaiki.
func repairPeriodData(p *payload) map[string]any {
	data := map[string]any{}
	for _, field := range []string{"employment_status", "contract_type", "payroll_cycle"} {
		if p.has(field) {
			data[field] = nilIfEmpty(p.str(field))
		}
	}
	for _, field := range []string{"start_date", "end_date", "actual_end", "tenure_start_date"} {
		if !p.has(field) {
			continue
		}
		value := p.str(field)
		if value == "" {
			data[field] = nil
			continue
		}
		if normalised, ok := parseDate(value); ok {
			data[field] = normalised
		} else {
			data[field] = value
		}
	}
	if p.has("periode_aktif") {
		data["periode_aktif"] = p.boolean("periode_aktif")
	}
	return data
}

func (h *handler) workHistoryRepair(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	historyID := parseInt(chi.URLParam(r, "history"))
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	data := repairPeriodData(p)
	if len(data) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada perubahan yang dicatat.")
		return
	}

	errs := fieldErrors{}
	if v, ok := data["employment_status"].(string); ok && v != "" {
		statuses := loadKonstanta(h.deps.DB, grupEmploymentStatus)
		terminations := loadKonstanta(h.deps.DB, grupTerminationType)
		if !statuses.has(v) && !terminations.has(v) {
			errs.add("employment_status", "Status kepegawaian tidak sah.")
		}
	}
	for _, item := range []struct{ field, grup string }{
		{"contract_type", grupContractType},
		{"payroll_cycle", grupPayrollCycle},
	} {
		if v, ok := data[item.field].(string); ok && v != "" && !h.hasKonstanta(item.grup, v) {
			errs.add(item.field, "Nilai tidak sah.")
		}
	}
	if v, ok := data["start_date"]; ok && stringValue(v) == "" {
		errs.add("start_date", "Tanggal mulai wajib diisi.")
	}
	for _, field := range []string{"start_date", "end_date", "actual_end", "tenure_start_date"} {
		if v, ok := data[field].(string); ok && v != "" && !validDate(v) {
			errs.add(field, "Tanggal tidak sah.")
		}
	}
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	updated, err := h.repairPeriod(employee.ID, historyID, data, h.currentUserID(r))
	if err != nil {
		h.respondWorkError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    h.historyOne(updated),
		"message": "Periode kerja berhasil diperbaiki.",
	})
}

func (h *handler) repairPeriod(employeeID, periodID int64, data map[string]any, actor int64) (workRow, error) {
	var result workRow
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		employee, err := lockEmployee(tx, employeeID)
		if err != nil {
			return err
		}
		period, err := periodByID(tx, periodID)
		if err != nil || period.ID == 0 || period.EmployeeID != employeeID {
			return reject("period", "Periode kerja tidak ditemukan.")
		}

		start := period.StartDate
		if v, ok := data["start_date"]; ok {
			start = stringValue(v)
		}
		end := period.EndDate
		if v, ok := data["end_date"]; ok {
			end = stringValue(v)
		}
		tenure := period.TenureStartDate
		if v, ok := data["tenure_start_date"]; ok {
			tenure = stringValue(v)
		}
		actual := period.ActualEnd
		if v, ok := data["actual_end"]; ok {
			actual = stringValue(v)
		}

		if start == "" {
			return reject("start_date", "Tanggal mulai periode wajib diisi.")
		}
		if end != "" && end < start {
			return reject("end_date", "Tanggal berakhir tidak boleh lebih awal dari tanggal mulai.")
		}
		if tenure != "" && tenure > start {
			return reject("tenure_start_date", "Acuan masa kerja tidak boleh setelah tanggal mulai.")
		}
		if actual != "" && end == "" {
			return reject("actual_end", "Tanggal aktual berakhir memerlukan tanggal berakhir periode.")
		}
		if actual != "" && actual > end {
			return reject("actual_end", "Tanggal aktual berakhir tidak boleh setelah tanggal berakhir periode.")
		}
		if end == "" && !employee.IsActive {
			return reject("end_date", "Karyawan sudah nonaktif; periode terakhirnya tidak boleh dibuka kembali menjadi periode berjalan.")
		}
		if err := assertNoOverlap(tx, employee.ID, start, end, period.ID, "start_date"); err != nil {
			return err
		}

		changes := map[string]any{}
		for _, field := range repairPeriodFields {
			if value, ok := data[field]; ok {
				changes[field] = value
			}
		}
		if len(changes) == 0 {
			return reject("period", "Tidak ada perubahan yang dicatat.")
		}

		if raw, ok := changes["periode_aktif"]; ok {
			if boolValue(raw) {
				var others int64
				tx.Raw(`SELECT COUNT(*) FROM employee_work_histories
					WHERE employee_id = ? AND deleted_at IS NULL AND periode_aktif = 1 AND id <> ?`,
					employee.ID, period.ID).Scan(&others)
				if others > 0 {
					return reject("periode_aktif", "Masih ada periode aktif. Nonaktifkan periode itu dulu.")
				}
				changes["periode_aktif"] = 1
			} else {
				changes["periode_aktif"] = 0
			}
		}

		sets := make([]string, 0, len(changes)+2)
		args := make([]any, 0, len(changes)+3)
		for field, value := range changes {
			sets = append(sets, field+" = ?")
			args = append(args, value)
		}
		sets = append(sets, "updated_by = ?", "updated_at = NOW()")
		args = append(args, actor, period.ID)
		if err := tx.Exec("UPDATE employee_work_histories SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
			return err
		}
		if err := writeRepairAudit(tx, period, changes, actor); err != nil {
			return err
		}

		return tx.Raw(fmt.Sprintf(`SELECT %s FROM employee_work_histories wh WHERE wh.id = ?`, workColumns), period.ID).Scan(&result).Error
	})
	return result, err
}

func writeRepairAudit(tx *gorm.DB, period workRow, changes map[string]any, actor int64) error {
	oldValues := map[string]any{}
	newValues := map[string]any{}
	for _, field := range repairPeriodFields {
		oldValues[field] = valueOf(period, field)
		if value, ok := changes[field]; ok {
			newValues[field] = value
		}
	}
	oldJSON, _ := json.Marshal(oldValues)
	newJSON, _ := json.Marshal(newValues)
	return tx.Exec("INSERT INTO audit_logs "+
		"(uuid, `context`, user_id, action, module, model_type, model_id, old_values, new_values, created_at, updated_at) "+
		"VALUES (?, 'main', ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())",
		uuid4(), actor, "employee.work_history.repair", "employees",
		"employee_work_histories", period.ID, string(oldJSON), string(newJSON)).Error
}
```

Tambahkan case di `valueOf` (`workhistory_service.go`):

```go
case "actual_end":
	return strOrNil(row.ActualEnd)
case "periode_aktif":
	return row.PeriodeAktif
```

- [ ] **Step 4: Daftarkan route**

Di `internal/modules/employees/module.go`, di dalam group `r.With(auth.RequireRole("superadmin"))`, setelah route `PUT/PATCH .../work-histories/{history}`:

```go
r.Patch("/api/v1/employees/{employee}/work-histories/{history}/repair", h.workHistoryRepair)
```

- [ ] **Step 5: Jalankan tes, pastikan lulus**

Run (bash): `HRIS_EMP_IT=1 go test ./internal/modules/employees -run 'TestRepairPeriod|TestHistoryResource' -v`
Run (PowerShell): `$env:HRIS_EMP_IT='1'; go test ./internal/modules/employees -run 'TestRepairPeriod|TestHistoryResource' -v`
Expected: PASS untuk semua tes repair dan history resource.

Lalu jalankan seluruh paket tanpa tes integrasi:
Run: `go test ./internal/modules/employees`
Expected: PASS (tes integrasi ter-skip).

- [ ] **Step 6: Commit**

```bash
git add internal/modules/employees/workhistory_repair.go internal/modules/employees/workhistory_repair_integration_test.go internal/modules/employees/workhistory_service.go internal/modules/employees/module.go
git commit -m "feat(employees): endpoint repair riwayat kerja untuk superadmin" \
  -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 3: Inline editor di tab Riwayat Pekerjaan

**Files:**
- Create: `web/src/Pages/Admin/Employees/Karyawan/Components/usePeriodInlineEdit.js`
- Modify: `web/src/Pages/Admin/Employees/Karyawan/Components/TabRiwayatKerja.vue`

**Interfaces:**
- Consumes: `PATCH /api/v1/employees/{employee}/work-histories/{history}/repair`; `GET /api/v1/employees/options`; `GET /api/v1/konstanta/options`.
- Produces:
  - `emptyPeriodEditForm(item = {})` → object delapan field.
  - `periodEditPayload(item, form)` → object hanya field yang berubah.
  - `usePeriodInlineEdit({ employeeId, reload })` → `{ editingId, form, errors, saving, start, cancel, save }`.

- [ ] **Step 1: Buat composable**

Buat `web/src/Pages/Admin/Employees/Karyawan/Components/usePeriodInlineEdit.js`:

```js
import { ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'

const FIELDS = [
  'employment_status', 'contract_type', 'payroll_cycle',
  'start_date', 'end_date', 'actual_end', 'tenure_start_date',
]

export function emptyPeriodEditForm(item = {}) {
  return {
    employment_status: item.employment_status ?? '',
    contract_type: item.contract_type ?? '',
    payroll_cycle: item.payroll_cycle ?? '',
    start_date: item.start_date ?? '',
    end_date: item.end_date ?? '',
    actual_end: item.actual_end ?? '',
    tenure_start_date: item.tenure_start_date ?? '',
    periode_aktif: !!item.periode_aktif,
  }
}

export function periodEditPayload(item, form) {
  const payload = {}
  for (const field of FIELDS) {
    const next = form[field] ?? ''
    const current = item[field] ?? ''
    if (next !== current) {
      payload[field] = next === '' ? null : next
    }
  }
  if (!!form.periode_aktif !== !!item.periode_aktif) {
    payload.periode_aktif = form.periode_aktif
  }
  return payload
}

export function usePeriodInlineEdit({ employeeId, reload }) {
  const { patch } = useApi()
  const notification = useNotificationStore()
  const editingId = ref(null)
  const form = ref(emptyPeriodEditForm())
  const errors = ref({})
  const saving = ref(false)

  function start(item) {
    editingId.value = item.id
    errors.value = {}
    form.value = emptyPeriodEditForm(item)
  }

  function cancel() {
    editingId.value = null
    errors.value = {}
    form.value = emptyPeriodEditForm()
  }

  async function save(item) {
    const payload = periodEditPayload(item, form.value)
    if (Object.keys(payload).length === 0) {
      cancel()
      return
    }

    saving.value = true
    errors.value = {}
    try {
      const res = await patch(
        `/api/v1/employees/${employeeId}/work-histories/${item.id}/repair`,
        payload,
      )
      notification.success(res.message || 'Periode kerja diperbarui.')
      editingId.value = null
      await reload()
    } catch (e) {
      if (e.response?.status === 422) {
        errors.value = e.response.data?.errors || {}
        notification.error('Periksa kembali isian yang ditandai.')
      } else {
        notification.error(e.message || 'Gagal memperbarui periode kerja.')
      }
    } finally {
      saving.value = false
    }
  }

  return { editingId, form, errors, saving, start, cancel, save }
}
```

- [ ] **Step 2: Ubah `TabRiwayatKerja.vue`**

Tambahkan import:

```js
import SelectInput from '../../../../../Components/SelectInput.vue'
import TextInput from '../../../../../Components/TextInput.vue'
import { usePeriodInlineEdit } from './usePeriodInlineEdit'
```

Ganti destructuring API dan hapus state switch lama:

```js
const { get, destroy } = useApi()
```

Hapus `togglingId`, `activeRow`, `switchDisabled`, `switchTitle`, dan `toggleActive` (semuanya digantikan editor inline).

Tambahkan setelah `const items = ref([])`:

```js
const editor = usePeriodInlineEdit({ employeeId: props.employeeId, reload: fetchItems })
const { editingId, form: editForm, errors: editErrors, saving: savingEdit } = editor
const isEditing = (item) => editingId.value === item.id
const startEdit = editor.start
const cancelEdit = editor.cancel
const saveEdit = editor.save

const editOptions = ref({ statuses: [], contractTypes: [], payrollCycles: [] })

function uniqueOptions(options) {
  const seen = new Set()
  return options.filter((option) => {
    if (seen.has(option.value)) return false
    seen.add(option.value)
    return true
  })
}

async function loadEditOptions() {
  try {
    const [employees, konstanta] = await Promise.all([
      get('/api/v1/employees/options'),
      get('/api/v1/konstanta/options'),
    ])
    const data = employees.data || {}
    editOptions.value = {
      statuses: uniqueOptions([
        ...(data.employment_statuses || []),
        ...(konstanta.data?.termination_type || []),
      ]),
      contractTypes: data.contract_types || [],
      payrollCycles: data.payroll_cycles || [],
    }
  } catch {
    editOptions.value = { statuses: [], contractTypes: [], payrollCycles: [] }
  }
}
```

Ubah `onMounted`:

```js
onMounted(() => Promise.all([fetchItems(), fetchTerminations(), loadEditOptions()]))
```

Ganti `headers` menjadi:

```js
const headers = [
  { key: 'work_base', label: 'Base Kerja' },
  { key: 'position', label: 'Jabatan' },
  { key: 'department', label: 'Bagian' },
  { key: 'employment_status_label', label: 'Status' },
  { key: 'contract_type_label', label: 'Tipe Kontrak' },
  { key: 'payroll_cycle_label', label: 'Siklus Payroll' },
  { key: 'start_date', label: 'Mulai' },
  { key: 'end_date', label: 'Berakhir' },
  { key: 'actual_end', label: 'Actual End' },
  { key: 'tenure_start_date', label: 'Acuan Masa Kerja' },
  { key: 'change_reason_label', label: 'Alasan' },
  { key: 'periode_aktif', label: 'Periode Aktif', sortable: false, width: '130px' },
  { key: 'aksi', label: '', align: 'right', sortable: false, width: '140px' },
]
```

Di template, tambahkan peringatan tepat di atas `<DataTable`:

```vue
<p v-if="editingId" class="px-3 py-2 text-xs border-b border-(--border-soft) bg-(--warning)/10 text-(--text-main)">
  <i class="bx bx-info-circle mr-1 text-(--warning)"></i>
  Mode perbaikan superadmin: data absensi, payroll, dan kontrak yang sudah ada tidak dihitung ulang.
</p>
```

Ganti slot-slot berikut:

```vue
<template #item.employment_status_label="{ item }">
  <SelectInput
    v-if="isEditing(item)"
    v-model="editForm.employment_status"
    :options="editOptions.statuses"
    :disabled="savingEdit"
    :error="editErrors.employment_status?.[0]"
    placeholder="Pilih status"
  />
  <StatusBadge
    v-else
    :label="item.employment_status_label"
    :warna="item.employment_status_warna"
    :kode="item.employment_status"
  />
</template>

<template #item.contract_type_label="{ item }">
  <SelectInput
    v-if="isEditing(item)"
    v-model="editForm.contract_type"
    :options="editOptions.contractTypes"
    :disabled="savingEdit"
    :error="editErrors.contract_type?.[0]"
    placeholder="Pilih tipe kontrak"
  />
  <Badge v-else-if="item.contract_type_label" :variant="item.contract_type_warna || 'neutral'">
    {{ item.contract_type_label }}
  </Badge>
  <span v-else class="text-(--text-soft)">—</span>
</template>

<template #item.payroll_cycle_label="{ item }">
  <SelectInput
    v-if="isEditing(item)"
    v-model="editForm.payroll_cycle"
    :options="editOptions.payrollCycles"
    :disabled="savingEdit"
    :error="editErrors.payroll_cycle?.[0]"
    placeholder="Pilih siklus"
  />
  <span v-else>{{ item.payroll_cycle_label || item.payroll_cycle || '—' }}</span>
</template>

<template #item.start_date="{ item }">
  <TextInput
    v-if="isEditing(item)"
    v-model="editForm.start_date"
    type="date"
    :disabled="savingEdit"
    :error="editErrors.start_date?.[0]"
    required
  />
  <span v-else>{{ formatDate(item.start_date) }}</span>
</template>

<template #item.end_date="{ item }">
  <TextInput
    v-if="isEditing(item)"
    v-model="editForm.end_date"
    type="date"
    :disabled="savingEdit"
    :error="editErrors.end_date?.[0]"
  />
  <span v-else-if="item.end_date">{{ formatDate(item.end_date) }}</span>
  <span v-else class="text-(--text-soft)">Berjalan</span>
</template>

<template #item.actual_end="{ item }">
  <TextInput
    v-if="isEditing(item)"
    v-model="editForm.actual_end"
    type="date"
    :disabled="savingEdit"
    :error="editErrors.actual_end?.[0]"
  />
  <span v-else-if="item.actual_end">{{ formatDate(item.actual_end) }}</span>
  <span v-else class="text-(--text-soft)">—</span>
</template>

<template #item.tenure_start_date="{ item }">
  <TextInput
    v-if="isEditing(item)"
    v-model="editForm.tenure_start_date"
    type="date"
    :disabled="savingEdit"
    :error="editErrors.tenure_start_date?.[0]"
  />
  <span v-else>{{ item.tenure_start_date ? formatDate(item.tenure_start_date) : '-' }}</span>
</template>

<template #item.periode_aktif="{ item }">
  <label v-if="isEditing(item)" class="inline-flex items-center gap-2">
    <input
      v-model="editForm.periode_aktif"
      type="checkbox"
      :disabled="savingEdit"
      class="rounded border border-(--border-soft) text-(--primary) focus:ring-(--primary)"
    />
    <span class="text-xs">{{ editForm.periode_aktif ? 'Aktif' : 'Nonaktif' }}</span>
  </label>
  <span
    v-else
    class="text-xs"
    :class="item.periode_aktif ? 'font-medium text-(--text-main)' : 'text-(--text-muted)'"
  >
    {{ item.periode_aktif ? 'Aktif' : 'Nonaktif' }}
  </span>
</template>

<template #item.aksi="{ item }">
  <div v-if="canManual" class="flex items-center justify-end gap-1">
    <template v-if="isEditing(item)">
      <BaseButton variant="primary" size="sm" :loading="savingEdit" @click.stop="saveEdit(item)">
        Simpan
      </BaseButton>
      <BaseButton variant="secondary" size="sm" :disabled="savingEdit" @click.stop="cancelEdit">
        Batal
      </BaseButton>
    </template>
    <template v-else>
      <button
        class="ui-row-action ui-row-action-primary"
        title="Edit cepat"
        @click.stop="startEdit(item)"
      >
        <i class="bx bx-edit-alt text-lg"></i>
      </button>
      <button
        class="ui-row-action"
        title="Koreksi lengkap (penempatan, alasan, catatan)"
        @click.stop="openCorrection(item)"
      >
        <i class="bx bx-list-check text-lg"></i>
      </button>
      <button
        class="ui-row-action ui-row-action-danger"
        title="Hapus periode"
        @click.stop="deleteTarget = item"
      >
        <i class="bx bx-trash text-lg"></i>
      </button>
    </template>
  </div>
</template>
```

- [ ] **Step 3: Verifikasi build frontend**

Run: `cd web && npm run build`
Expected: build Vite selesai tanpa error.

- [ ] **Step 4: Smoke test manual (bila aplikasi berjalan)**

Buka `/admin/employees/{id}` sebagai superadmin, tab **Riwayat Pekerjaan**:

1. Klik pensil pada satu baris → baris berubah menjadi input.
2. Ubah satu field → Simpan → notifikasi sukses dan tabel memuat ulang.
3. Klik pensil lalu Batal → nilai kembali seperti semula.
4. Coba dua periode aktif → server menolak dengan pesan “Masih ada periode aktif…”.
5. Buka ikon koreksi lengkap → modal lama masih berfungsi.

- [ ] **Step 5: Commit**

```bash
git add web/src/Pages/Admin/Employees/Karyawan/Components/usePeriodInlineEdit.js web/src/Pages/Admin/Employees/Karyawan/Components/TabRiwayatKerja.vue
git commit -m "feat(web): inline edit riwayat kerja untuk superadmin" \
  -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

## Self-Review Checklist

- [x] Delapan field ada di `repairPeriodFields`, parser, dan UI.
- [x] Field lain tidak ikut tersimpan (tes parser + service).
- [x] Bypass `correctionBlockers` diuji lewat termination blocker.
- [x] Overlap, tanggal, dan satu-periode-aktif tetap divalidasi dan diuji.
- [x] `audit_logs` ditulis dan diuji.
- [x] Modal koreksi lama tetap ada untuk field lain.
- [x] Route berada di group superadmin.
- [x] Frontend hanya berubah di tab Riwayat Pekerjaan.
