# Kompensasi: Rentang Kontrak ±7 Hari & Gaji Pokok Desember — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Halaman Kompensasi menampilkan kontrak PKWT yang berakhir 7 hari sebelum/sesudah periode, dan periode Desember memakai gaji pokok tahun berikutnya dari pengaturan halaman.

**Architecture:** Perluas query `compScopeWhere`; simpan pengaturan `tahun → nominal` di `system_settings` JSON dan sajikan lewat offcanvas halaman; resolusi gaji pokok dipusatkan di `compNominal` dengan konteks periode/work base (override Desember → snapshot `GAJI_POKOK` → `salaryNominalAt`).

**Tech Stack:** Go (chi, GORM, MySQL), Vue 3 (Vite), `system_settings` JSON.

**Spec:** `docs/superpowers/specs/2026-12-28-kompensasi-desember-pengaturan-design.md`

## Global Constraints

- Jangan menambah tabel/migrasi SQL; pengaturan disimpan di `system_settings` (`group = 'employees'`, `key = 'compensation_salary_settings'`).
- Respons sukses data memakai `httpx.Data` / `{"data": ...}`; error validasi `httpx.Validation` (422).
- Izin endpoint: GET `view compensations` (`auth.RequireView("employee_compensations")`), PUT update `employee_compensations` (`auth.RequireUpdate("employee_compensations")`).
- Tunjangan masa kerja tidak diubah; tetap `salaryNominalAt(..., "TUNJANGAN_MASA_KERJA")`.
- Statistik `employees` di `compIndex` tidak diubah.
- Setelah mengubah `web/src`, jalankan `cd web && npm run build` agar `web/dist` terbaru.
- Jangan commit/push sebelum user meminta.

## Review Focus

1. Kontrak dengan `end_date` tepat di `start_date − 7 hari` atau `end_date + 7 hari` harus ikut; satu hari di luarnya tidak.
2. Periode Desember tanpa nominal tahun +1 di pengaturan → pakai snapshot `GAJI_POKOK` periode/work base; snapshot NULL/tanpa komponen → pakai gaji pokok live.
3. Snapshot ada tetapi tidak memuat komponen `GAJI_POKOK` → fallback ke live, bukan 0.
4. Nominal pengaturan negatif ditolak 422; nominal 0 adalah nilai sah yang menggantikan; PUT tidak valid tidak menimpa pengaturan tersimpan.
5. Periode bukan Desember tetap memakai snapshot `GAJI_POKOK` bila ada; tahun berikutnya di pengaturan tidak berpengaruh.

---

### Task 1: Rentang kontrak ±7 hari

**Files:**
- Modify: `internal/modules/employeedata/compensation.go`
- Test: `internal/modules/employeedata/compensation_test.go` (baru)

**Interfaces:**
- Produces: `func compContractEndRange(p *payPeriod) (string, string)` — batas `end_date` kontrak inklusif: `start_date − 7 hari`, `end_date + 7 hari`.
- Produces: `compScopeWhere` memakai `compContractEndRange(p)`.

- [ ] **Step 1: Tulis tes gagal**

Buat `internal/modules/employeedata/compensation_test.go`:

```go
package employeedata

import "testing"

func TestCompContractEndRangeExpandsSevenDays(t *testing.T) {
	p := &payPeriod{StartDate: "2026-12-01", EndDate: "2026-12-31"}
	from, to := compContractEndRange(p)
	if from != "2026-11-24" || to != "2027-01-07" {
		t.Fatalf("compContractEndRange = (%s, %s), want (2026-11-24, 2027-01-07)", from, to)
	}

	p = &payPeriod{StartDate: "2026-03-01", EndDate: "2026-03-31"}
	from, to = compContractEndRange(p)
	if from != "2026-02-22" || to != "2026-04-07" {
		t.Fatalf("compContractEndRange = (%s, %s), want (2026-02-22, 2026-04-07)", from, to)
	}
}

func TestCompScopeWhereUsesExpandedEndRange(t *testing.T) {
	h := &handler{}
	p := &payPeriod{StartDate: "2026-12-01", EndDate: "2026-12-31"}
	_, args := h.compScopeWhere(42, p)
	if len(args) != 6 {
		t.Fatalf("args len = %d, want 6", len(args))
	}
	if args[0] != "2026-11-24" || args[1] != "2027-01-07" {
		t.Fatalf("end_date bounds = (%v, %v), want (2026-11-24, 2027-01-07)", args[0], args[1])
	}
	if args[2] != int64(42) || args[3] != "2026-12-01" {
		t.Fatalf("placement args = %v, want work_base 42 and start 2026-12-01", args[2:])
	}
}
```

- [ ] **Step 2: Jalankan tes, pastikan gagal**

Run: `go test ./internal/modules/employeedata -run 'TestCompContractEndRange|TestCompScopeWhereUsesExpanded' -v`
Expected: FAIL — `undefined: compContractEndRange`.

- [ ] **Step 3: Implementasi**

Di `compensation.go` tambah import `time`, fungsi:

```go
func compContractEndRange(p *payPeriod) (string, string) {
	start, errStart := time.Parse("2006-01-02", p.StartDate)
	end, errEnd := time.Parse("2006-01-02", p.EndDate)
	if errStart != nil || errEnd != nil {
		return p.StartDate, p.EndDate
	}
	return start.AddDate(0, 0, -7).Format("2006-01-02"),
		end.AddDate(0, 0, 7).Format("2006-01-02")
}
```

Ubah `compScopeWhere` agar argumen pertama/kedua memakai hasil `compContractEndRange(p)`; argumen penempatan (`p.StartDate`) tidak berubah.

- [ ] **Step 4: Jalankan tes, pastikan lulus**

Run: `go test ./internal/modules/employeedata -run 'TestCompContractEndRange|TestCompScopeWhereUsesExpanded' -v`
Expected: PASS.

---

### Task 2: Pengaturan gaji pokok per tahun (model, validasi, endpoint)

**Files:**
- Create: `internal/modules/employeedata/compensation_settings.go`
- Modify: `internal/modules/employeedata/module.go`
- Test: `internal/modules/employeedata/compensation_settings_test.go` (baru)
- Test: `internal/modules/employeedata/compensation_settings_integration_test.go` (baru)

**Interfaces:**
- Produces: `type compSalaryByYear struct { Year int; Nominal float64 }`
- Produces: `type compSalarySettings struct { SalaryByYear []compSalaryByYear }`
- Produces: `func (s compSalarySettings) nominalFor(year int) (float64, bool)`
- Produces: `func validateCompSalarySettings(entries []compSalaryByYear) ([]compSalaryByYear, string)`
- Produces: `func (h *handler) loadCompSalarySettings() compSalarySettings`
- Produces: `func (h *handler) compSettingsGet(w http.ResponseWriter, r *http.Request)`
- Produces: `func (h *handler) compSettingsPut(w http.ResponseWriter, r *http.Request)`
- Produces routes: `GET /api/v1/employees/compensation/settings`, `PUT /api/v1/employees/compensation/settings`.

- [ ] **Step 1: Tulis tes unit gagal**

Buat `compensation_settings_test.go`:

```go
package employeedata

import "testing"

func TestValidateCompSalarySettings(t *testing.T) {
	got, msg := validateCompSalarySettings([]compSalaryByYear{
		{Year: 2030, Nominal: 5000000},
		{Year: 2027, Nominal: 3000000},
	})
	if msg != "" {
		t.Fatalf("msg = %q, want empty", msg)
	}
	if len(got) != 2 || got[0].Year != 2027 || got[1].Year != 2030 {
		t.Fatalf("sorted entries = %+v, want 2027 then 2030", got)
	}

	if _, msg := validateCompSalarySettings([]compSalaryByYear{{Year: 2027, Nominal: 1}, {Year: 2027, Nominal: 2}}); msg == "" {
		t.Fatal("duplicate year must be rejected")
	}
	if _, msg := validateCompSalarySettings([]compSalaryByYear{{Year: 1999, Nominal: 1}}); msg == "" {
		t.Fatal("year < 2000 must be rejected")
	}
	if _, msg := validateCompSalarySettings([]compSalaryByYear{{Year: 2101, Nominal: 1}}); msg == "" {
		t.Fatal("year > 2100 must be rejected")
	}
	if _, msg := validateCompSalarySettings([]compSalaryByYear{{Year: 2027, Nominal: -1}}); msg == "" {
		t.Fatal("negative nominal must be rejected")
	}
	if got, msg := validateCompSalarySettings(nil); msg != "" || len(got) != 0 {
		t.Fatalf("empty entries = (%+v, %q), want empty and no error", got, msg)
	}
}

func TestCompSalarySettingsNominalFor(t *testing.T) {
	s := compSalarySettings{SalaryByYear: []compSalaryByYear{{Year: 2027, Nominal: 3500000}}}
	if v, ok := s.nominalFor(2027); !ok || v != 3500000 {
		t.Fatalf("nominalFor(2027) = (%v, %v), want (3500000, true)", v, ok)
	}
	if _, ok := s.nominalFor(2028); ok {
		t.Fatal("nominalFor(2028) must be absent")
	}
}
```

- [ ] **Step 2: Jalankan tes, pastikan gagal**

Run: `go test ./internal/modules/employeedata -run 'TestValidateCompSalarySettings|TestCompSalarySettingsNominalFor' -v`
Expected: FAIL — types/functions undefined.

- [ ] **Step 3: Implementasi `compensation_settings.go`**

Konstanta `compSettingsGroup = "employees"`, `compSettingsKey = "compensation_salary_settings"`. Implementasi mengikuti pola `period_board_settings.go`:

- `validateCompSalarySettings`: salin slice, urutkan ascending `Year`; tolak `Year < 2000 || Year > 2100` (pesan `"Tahun harus di antara 2000 dan 2100."`), `Nominal < 0` atau NaN/Inf (pesan `"Nominal gaji pokok tidak boleh negatif."`), tahun duplikat (pesan `"Tahun <n> muncul lebih dari sekali."`). Input `nil` → slice kosong.
- `loadCompSalarySettings`: baca `system_settings.value` untuk key tersebut (`deleted_at IS NULL`), unmarshal, kembalikan `SalaryByYear` tidak nil (minimal `[]`).
- `compSettingsPayload` → `httpx.H{"salary_by_year": cfg.SalaryByYear}`.
- `compSettingsGet` → `httpx.Data(w, h.compSettingsPayload(h.loadCompSalarySettings()))`.
- `compSettingsPut`: body `{SalaryByYear json.RawMessage}` via `decodeJSON`; tolak kosong/null/non-array; unmarshal `[]compSalaryByYear`; validasi; marshal `compSalarySettings`; upsert `system_settings` dengan `type = 'json'` (pola ID lookup existing → `UPDATE` / `INSERT`, sama seperti `periodBoardSettingsPut`). Pesan sukses `"Pengaturan kompensasi disimpan."`, response `{"message": ..., "data": {"salary_by_year": [...]}}`. Pesan validasi field `salary_by_year`: `"Data tidak terbaca."`, `"Daftar tahun wajib berupa array."`, `"Daftar tahun tidak valid."`, atau pesan dari `validateCompSalarySettings`.

- [ ] **Step 4: Daftarkan route di `module.go`**

Di grup `RequireView("employee_compensations")` tambah `r.Get("/api/v1/employees/compensation/settings", h.compSettingsGet)`.
Di grup `RequireUpdate("employee_compensations")` tambah `r.Put("/api/v1/employees/compensation/settings", h.compSettingsPut)`.

- [ ] **Step 5: Jalankan tes unit**

Run: `go test ./internal/modules/employeedata -run 'TestValidateCompSalarySettings|TestCompSalarySettingsNominalFor' -v`
Expected: PASS.

- [ ] **Step 6: Tulis tes integrasi handler**

Buat `compensation_settings_integration_test.go` (pola `period_board_settings_integration_test.go`, skip bila `HRIS_EMP_IT != "1"`), `TestCompensationSalarySettings`:

- Bersihkan `system_settings` key `compensation_salary_settings` sebelum/sesudah (cleanup).
- GET → 200, `data.salary_by_year` array kosong.
- PUT `{"salary_by_year":[{"year":2030,"nominal":5000000},{"year":2027,"nominal":3000000}]}` → 200.
- GET → `salary_by_year` berurutan 2027 lalu 2030.
- PUT duplikat tahun → 422; GET sesudahnya tetap berisi data sebelumnya (tidak tertimpa).
- PUT `{"salary_by_year":"bukan-array"}` → 422.

Run (opsional, butuh DB dev): `HRIS_EMP_IT=1 go test ./internal/modules/employeedata -run TestCompensationSalarySettings -v` (PowerShell: `$env:HRIS_EMP_IT='1'; go test ...; Remove-Item Env:HRIS_EMP_IT`).
Expected: PASS.

---

### Task 3: Resolusi gaji pokok (override Desember → snapshot → live)

**Files:**
- Modify: `internal/modules/employeedata/snapshot.go`
- Modify: `internal/modules/employeedata/compensation.go`
- Test: `internal/modules/employeedata/compensation_test.go`

**Interfaces:**
- Produces: `func (s salarySnapshot) componentValue(code string) (float64, bool)` — cocokkan `Code` case-insensitive dengan `code`.
- Produces: `func resolveCompGajiPokok(p *payPeriod, settings compSalarySettings, snap *salarySnapshot, live float64) float64`.
- Produces: `type compSalaryContext struct { period *payPeriod; settings compSalarySettings; snapshots map[int64]salarySnapshot }`
- Produces: `func (h *handler) compPeriodSnapshots(p *payPeriod, wbID int64, employeeIDs []int64) map[int64]salarySnapshot`
- Produces: `func (h *handler) compSalaryContext(p *payPeriod, wbID int64, employeeIDs []int64) *compSalaryContext`

- [ ] **Step 1: Tambahkan tes gagal ke `compensation_test.go`**

```go
func TestSalarySnapshotComponentValue(t *testing.T) {
	snap := salarySnapshot{Components: []salarySnapshotComponent{
		{Code: "TUNJANGAN_MASA_KERJA", Nominal: 100},
		{Code: "GAJI_POKOK", Nominal: 3000000},
	}}
	if v, ok := snap.componentValue("GAJI_POKOK"); !ok || v != 3000000 {
		t.Fatalf("componentValue = (%v, %v), want (3000000, true)", v, ok)
	}
	if v, ok := snap.componentValue("gaji_pokok"); !ok || v != 3000000 {
		t.Fatalf("lowercase lookup = (%v, %v), want (3000000, true)", v, ok)
	}
	if _, ok := snap.componentValue("INSENTIF"); ok {
		t.Fatal("missing component must report absent")
	}
}

func TestResolveCompGajiPokok(t *testing.T) {
	dec := &payPeriod{PeriodYear: 2026, PeriodMonth: 12}
	nov := &payPeriod{PeriodYear: 2026, PeriodMonth: 11}
	settings := compSalarySettings{SalaryByYear: []compSalaryByYear{{Year: 2027, Nominal: 4000000}}}
	snap := &salarySnapshot{Components: []salarySnapshotComponent{{Code: "GAJI_POKOK", Nominal: 3000000}}}

	if got := resolveCompGajiPokok(dec, settings, snap, 2000000); got != 4000000 {
		t.Fatalf("December with 2027 setting = %v, want 4000000", got)
	}
	empty := compSalarySettings{}
	if got := resolveCompGajiPokok(dec, empty, snap, 2000000); got != 3000000 {
		t.Fatalf("December without setting snapshot fallback = %v, want 3000000", got)
	}
	if got := resolveCompGajiPokok(dec, empty, nil, 2000000); got != 2000000 {
		t.Fatalf("December without setting/snapshot live fallback = %v, want 2000000", got)
	}
	noGaji := &salarySnapshot{Components: []salarySnapshotComponent{{Code: "INSENTIF", Nominal: 50}}}
	if got := resolveCompGajiPokok(dec, empty, noGaji, 2000000); got != 2000000 {
		t.Fatalf("snapshot without GAJI_POKOK = %v, want live 2000000", got)
	}
	if got := resolveCompGajiPokok(nov, settings, nil, 2000000); got != 2000000 {
		t.Fatalf("November ignores next-year setting = %v, want live 2000000", got)
	}
	if got := resolveCompGajiPokok(nov, empty, snap, 2000000); got != 3000000 {
		t.Fatalf("November uses snapshot when present = %v, want 3000000", got)
	}
	if got := resolveCompGajiPokok(dec, compSalarySettings{SalaryByYear: []compSalaryByYear{{Year: 2027, Nominal: 0}}}, snap, 2000000); got != 0 {
		t.Fatalf("configured zero nominal = %v, want 0", got)
	}
}
```

- [ ] **Step 2: Jalankan tes, pastikan gagal**

Run: `go test ./internal/modules/employeedata -run 'TestSalarySnapshotComponentValue|TestResolveCompGajiPokok' -v`
Expected: FAIL — methods/functions undefined.

- [ ] **Step 3: Implementasi di `snapshot.go`**

```go
func (s salarySnapshot) componentValue(code string) (float64, bool) {
	for _, c := range s.Components {
		if strings.EqualFold(c.Code, code) {
			return c.Nominal, true
		}
	}
	return 0, false
}
```

(Tambah import `strings`.)

- [ ] **Step 4: Implementasi di `compensation.go`**

```go
type compSalaryContext struct {
	period    *payPeriod
	settings  compSalarySettings
	snapshots map[int64]salarySnapshot
}

func resolveCompGajiPokok(p *payPeriod, settings compSalarySettings, snap *salarySnapshot, live float64) float64 {
	if p != nil && p.PeriodMonth == 12 {
		if v, ok := settings.nominalFor(p.PeriodYear + 1); ok {
			return v
		}
	}
	if snap != nil {
		if v, ok := snap.componentValue("GAJI_POKOK"); ok {
			return v
		}
	}
	return live
}
```

`compPeriodSnapshots`: query `SELECT employee_id, salary_snapshot FROM employee_period_members WHERE pay_period_id = ? AND work_base_id = ? AND employee_id IN ?`; unmarshal `salary_snapshot` yang tidak kosong; abaikan baris yang gagal decode; kembalikan map (minimal map kosong).

`compSalaryContext`: bila `p == nil && wbID <= 0` kembalikan `nil`; muat settings; bila `p != nil && wbID > 0` muat snapshots untuk `employeeIDs`; kembalikan pointer.

- [ ] **Step 5: Jalankan tes, pastikan lulus**

Run: `go test ./internal/modules/employeedata -run 'TestSalarySnapshotComponentValue|TestResolveCompGajiPokok' -v`
Expected: PASS.

---

### Task 4: Pakai konteks di `compNominal` dan semua pemanggil

**Files:**
- Modify: `internal/modules/employeedata/compensation.go`

**Interfaces:**
- Consumes: `compSalaryContext`, `resolveCompGajiPokok`, `compContractEndRange` dari Task 1–3.
- Perubahan signature:
  - `func (h *handler) compNominal(c contractRow, ctx *compSalaryContext) httpx.H`
  - `func (h *handler) compRow(c contractRow, comp *compensationRow, hist *historyRow, emp *employeeLite, bank any, cs *constantSet, ctx *compSalaryContext) httpx.H`
  - `func (h *handler) compGroups(contracts []contractRow, comps map[int64]compensationRow, ctx *compSalaryContext) []httpx.H`
- Produces: `func (h *handler) compContextForContract(c contractRow) *compSalaryContext` — periode dari `periodForDate(c.EndDate.String)`, work base dari `historiesFor(...).effective(p.StartDate).WorkBaseID`; `nil` bila end kosong/periode tidak ada.

- [ ] **Step 1: Implementasi plus update call site**

- `compNominal`: `live := h.salaryNominalAt(c.EmployeeID, end, "GAJI_POKOK")`; ambil `period`, `settings`, `snapPtr` dari `ctx` (snapshot employee ada di `ctx.snapshots[c.EmployeeID]`); `gaji := resolveCompGajiPokok(period, settings, snapPtr, live)`; `tj := h.salaryNominalAt(c.EmployeeID, end, "TUNJANGAN_MASA_KERJA")`; sisanya tetap (duration, monthly, total, rounding).
- `compRow`: `nominal := h.compNominal(c, ctx)`.
- `compGroups`: nominal fallback memakai `h.compNominal(c, ctx)`.
- `compIndex`: setelah `contracts` didapat, `ctx := h.compSalaryContext(p, wbID, contractEmployeeIDs(contracts))`; kirim ke `compRow` dan `compGroups`.
- `compForEmployee`: tiap kontrak `ctx := h.compContextForContract(c)`; kirim ke `compRow`.
- `compMarkPaid` & `compMarkUnpaid`: `ctx := h.compContextForContract(*c)`; `compNominal(*c, ctx)`; kirim ke `compRow`.
- `compGroupsStore`: setelah `contracts := h.compContracts(...)`, `ctx := h.compSalaryContext(p, wbID, contractEmployeeIDs(contracts))`; `compNominal(c, ctx)`.
- `compGroupsUpdate`: setelah `contracts := h.compContracts(...)`, `ctx := h.compSalaryContext(p, wbID, contractEmployeeIDs(contracts))`; `compNominal(c, ctx)`.
- `compExport`: setelah daftar kontrak final (setelah filter kelompok), `ctx := h.compSalaryContext(p, wbID, contractEmployeeIDs(contracts))`; `compNominal(c, ctx)`.
- `compPrint`: sama seperti export.

- [ ] **Step 2: Build & tes paket**

Run: `go build ./...`
Expected: sukses tanpa error.

Run: `go test ./internal/modules/employeedata`
Expected: PASS (tes integrasi ber-`HRIS_EMP_IT` di-skip bila env tidak diset).

---

### Task 5: Frontend — tombol & offcanvas Pengaturan Kompensasi

**Files:**
- Create: `web/src/Pages/Admin/Employees/Kompensasi/Components/KompensasiSettingsOffcanvas.vue`
- Modify: `web/src/Pages/Admin/Employees/Kompensasi/Index.vue`

**Interfaces:**
- Consumes: `GET/PUT /api/v1/employees/compensation/settings` dengan payload `{salary_by_year: [{year, nominal}]}`.
- Produces: komponen `KompensasiSettingsOffcanvas` (props `show`, emit `close` dan `saved`).

- [ ] **Step 1: Buat `KompensasiSettingsOffcanvas.vue`**

Ikuti pola `PeriodBoardSettingsOffcanvas.vue`:
- `ENDPOINT = '/api/v1/employees/compensation/settings'`; `useApi()` (`get`, `put`), `usePermissionStore()`, `useNotificationStore()`.
- `canEdit = computed(() => permission.canUpdate('employee_compensations'))`.
- State `isLoading`, `isSaving`, `loadError`, `entries = ref([])` (objek `{year, nominal}`), `newYear`, `newNominal`, `formError`.
- `watch(() => props.show, isOpen => { if (isOpen) fetchSettings() })`; fetch memetakan `res.data?.salary_by_year || []`.
- `addEntry()`: parse `Number(newYear)`, `Number(newNominal)`; tolak kosong/bukan bilangan bulat tahun 2000–2100, duplikat tahun, nominal negatif/NaN; push entry dan reset input.
- `removeEntry(index)`.
- `saveSettings()`: PUT `{ salary_by_year: entries.map(e => ({ year: Number(e.year), nominal: Number(e.nominal) })) }`; sukses → `notification.addNotification(res.message || 'Pengaturan kompensasi disimpan.', 'success')`, `emit('saved', res.data ?? {})`, `emit('close')`; gagal → `formError`.
- Template `<Offcanvas :show="show" title="Pengaturan Kompensasi" subtitle="Gaji pokok tahun berikutnya untuk periode Desember" size="md" @close="emit('close')">`:
  - teks penjelasan: periode Desember memakai nominal tahun `periode + 1` untuk semua kontrak; bila belum diatur dipakai snapshot gaji pokok periode atau gaji pokok tahun berjalan.
  - daftar baris entry: input number tahun (min 2000 max 2100) + input number nominal (min 0, step 1000) + tombol hapus (`bx-trash`).
  - baris tambah: input tahun, input nominal, `BaseButton` "Tambah".
  - `formError` / `loadError` ditampilkan.
  - footer: `BaseButton` Batal (`emit('close')`) dan Simpan (`:loading="isSaving" :disabled="!canEdit || isLoading"`).

- [ ] **Step 2: Pasang di `Index.vue`**

- Import `KompensasiSettingsOffcanvas` dan tambah `const showSettings = ref(false)`.
- Toolbar `ui-toolbar`: tambah `BaseButton` variant secondary dengan `v-if="permission.canUpdate('employee_compensations')"` (ikon `bx bx-cog`, teks "Pengaturan") → `showSettings = true`.
- Di bawah `GroupModal`, render `<KompensasiSettingsOffcanvas :show="showSettings" @close="showSettings = false" @saved="reload" />`.

- [ ] **Step 3: Build frontend**

Run: `cd web; npm run build`
Expected: build selesai tanpa error; `web/dist` terbarui.

---

### Task 6: Verifikasi akhir

- [ ] **Step 1: Jalankan seluruh pemeriksaan**

Run: `go build ./...`
Run: `go test ./internal/modules/employeedata`
Run: `cd web; npm run build`
Expected: semua PASS / sukses.

- [ ] **Step 2: Cek ringkas dengan pencarian**

Pastikan tidak ada pemanggilan `compNominal(c)` / `compRow(` lama tanpa argumen `ctx`:
Run: `rg "compNominal\\(|compRow\\(" internal/modules/employeedata`
Expected: setiap pemanggilan memuat `ctx`.
