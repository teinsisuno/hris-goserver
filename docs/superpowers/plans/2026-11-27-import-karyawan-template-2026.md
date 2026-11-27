# Import Karyawan — Mode Template "Karyawan 2026" Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambah mode template "Karyawan 2026" pada impor karyawan yang membaca Departemen (J) dan Jabatan (K) langsung dari Excel, membuat organisasinya otomatis, dan menutup riwayat untuk baris resign — tanpa mengubah mode lama.

**Architecture:** Satu endpoint impor dengan parameter `mode` (`legacy` | `karyawan-2026`) yang disimpan di token pratinjau. Mode 2026 punya katalog kolom tetap (A–AD), fungsi analisis baris sendiri, pembuatan departemen/jabatan berdasarkan nama dari berkas, dan penulisan karyawan + tepat satu baris `employee_work_histories` per baris valid. Mode lama tetap memakai `analyseImport`/`commitImport` yang sekarang.

**Tech Stack:** Go 1.27, GORM (query mentah), chi, excelize; Vue 3 + Tailwind; MySQL 8.

**Spec:** `docs/superpowers/specs/2026-11-27-import-karyawan-template-2026-design.md`

## Global Constraints

- Nilai mode persis: `legacy` dan `karyawan-2026`; parameter kosong = `legacy`; nilai lain → HTTP 422 `{message}`.
- Mode lama (`legacy`) tidak boleh berubah perilaku, bentuk respons, maupun UI-nya.
- Mode 2026: peta kolom tetap A–AD, `header_row = 1`, tidak membaca/menulis `page_settings`.
- Setiap karyawan hasil impor 2026 menulis **tepat satu** baris `employee_work_histories`.
- Tanggal Bergabung kosong/tidak valid di mode 2026 → baris `gagal` (tidak ada karyawan tanpa riwayat).
- NIK yang sudah ada di DB → `dilewati`; data karyawan lama tidak disentuh.
- Departemen/jabatan 2026 **dibuat dari nama di berkas**; tidak memakai `positionDepartments2`.
- `departments.code` dan `positions.code` `varchar(50)` unik global.
- Status terminal (`resign`, `fired`, `contract_end`, `retirement`, `death`) → `employees.is_active = 0`; tidak membuat `employee_terminations`.
- Respons: snake_case, array kosong `[]`, tanggal `YYYY-MM-DD`.
- Build wajib lulus: `go build ./...` dan `cd web && npm run build`.

## Review Focus

1. **L/M terisi tetapi O bukan Resign** (2 baris nyata: `CONTRACT` + tanggal resign) → harus menjadi `resign`, `is_active=0`, riwayat tertutup — bukan karyawan aktif. Test: Task 2.
2. **O=Resign tanpa L/M** (2 baris nyata) → tetap `resign`, `is_active=0`, riwayat terbuka, peringatan; tidak boleh crash. Test: Task 2.
3. **Impor ulang berkas yang sama** → semua baris `dilewati`, tidak ada karyawan/riwayat/departemen/jabatan ganda. Test: Task 4 (gated).
4. **C1 kosong** → jenis kelamin kolom C tetap terbaca. Test: Task 2.
5. **Nama jabatan sama di dua departemen** → dua `positions` berbeda dengan kode unik. Test: Task 3 (`uniqueOrgCode`) + Task 4 (gated).
6. **Nama departemen > 50 karakter** → kode tetap ≤ 50 dan unik. Test: Task 3.

---

## File Structure

- `internal/modules/employees/import.go` — mode, katalog per mode, dispatch pratinjau/simpan, tambahan `end_date` pada baris.
- `internal/modules/employees/import_2026.go` (baru) — peta kolom 2026, analisis baris/grid, organisasi, penyimpanan.
- `internal/modules/employees/token.go` — `Mode` pada `importToken`.
- `internal/modules/employees/import_2026_test.go` (baru) — unit test fungsi murni 2026.
- `internal/modules/employees/import_2026_integration_test.go` (baru) — test gated DB untuk commit.
- `web/src/Pages/Admin/Employees/Import.vue` — pemilih mode dan penyesuaian UI.
- `web/public/templates/template_import_karyawan_2026.xlsx` (baru) — template kosong.

---

### Task 1: Mode template, token, dan katalog per mode

**Files:**
- Modify: `internal/modules/employees/token.go:26-33`
- Modify: `internal/modules/employees/import.go:70-115` (grup/katalog), `:168-209` (katalog + handler), `:383-392` (analysis)
- Create: `internal/modules/employees/import_2026.go`
- Test: `internal/modules/employees/import_2026_test.go`

**Interfaces:**
- Consumes: `importField`, `importColumns`, `httpx.H`, `excelize`, `handler`.
- Produces:
  - `type importMode string`
  - `const importModeLegacy importMode = "legacy"`, `const importMode2026 importMode = "karyawan-2026"`
  - `func parseImportMode(raw string) (importMode, bool)`
  - `func importModeLabel(m importMode) string` → `"Template Lama"` / `"Karyawan 2026"`
  - `func importCatalog(mode importMode) httpx.H`
  - `func defaultColumns2026() importColumns`
  - `type importGroup struct { Key, Label string; Fields []string }`
  - `var importFields2026 map[string]importField`, `var importFieldOrder2026 []string`, `var importGroups2026 []importGroup`, `var importRequired2026 map[string]bool`
  - `importToken.Mode importMode`; `importAnalysis.Mode importMode`

- [ ] **Step 1: Write the failing tests**

`internal/modules/employees/import_2026_test.go`:

```go
package employees

import "testing"

func TestParseImportMode(t *testing.T) {
	cases := []struct {
		raw  string
		want importMode
		ok   bool
	}{
		{"", importModeLegacy, true},
		{"legacy", importModeLegacy, true},
		{" karyawan-2026 ", importMode2026, true},
		{"KARYAWAN-2026", importMode2026, true},
		{"2026", "", false},
		{"v2", "", false},
	}
	for _, c := range cases {
		got, ok := parseImportMode(c.raw)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseImportMode(%q) = (%q,%v), want (%q,%v)", c.raw, got, ok, c.want, c.ok)
		}
	}
}

func TestImportCatalog2026(t *testing.T) {
	cat := importCatalog(importMode2026)
	if cat["mode"] != "karyawan-2026" {
		t.Fatalf("mode = %v", cat["mode"])
	}
	if cat["fixed_mapping"] != true {
		t.Errorf("fixed_mapping = %v", cat["fixed_mapping"])
	}
	cols, _ := cat["template_columns"].([]httpx.H)
	if len(cols) != 30 || cols[0]["letter"] != "A" || cols[29]["letter"] != "AD" {
		t.Errorf("template_columns = %d kolom", len(cols))
	}
	groups, _ := cat["groups"].([]httpx.H)
	var letters []string
	for _, g := range groups {
		fields := g["fields"].([]httpx.H)
		for _, f := range fields {
			letters = append(letters, f["key"].(string)+"="+f["column"].(string))
		}
	}
	want := []string{"department=J", "position=K", "end_date=L", "resign_date=M", "npwp=AA"}
	for _, w := range want {
		found := false
		for _, l := range letters {
			if l == w { found = true }
		}
		if !found {
			t.Errorf("katalog 2026 tidak memuat %s", w)
		}
	}
}

func TestDefaultColumns2026(t *testing.T) {
	cols := defaultColumns2026()
	if cols.HeaderRow != 1 {
		t.Errorf("HeaderRow = %d", cols.HeaderRow)
	}
	for field, want := range map[string]int{
		"gender": 2, "department": 9, "position": 10, "end_date": 11,
		"resign_date": 12, "join_date": 13, "npwp": 26,
	} {
		if got := cols.index(field); got != want {
			t.Errorf("index(%s) = %d, want %d", field, got, want)
		}
	}
}
```

Tambahkan import `hris/internal/httpx` di test.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/employees -run 'TestParseImportMode|TestImportCatalog2026|TestDefaultColumns2026' -v`
Expected: FAIL — `undefined: parseImportMode` (dan seterusnya).

- [ ] **Step 3: Add mode type and token/analysis fields**

Di `import.go`, dekat `importPageKey`:

```go
type importMode string

const (
	importModeLegacy importMode = "legacy"
	importMode2026   importMode = "karyawan-2026"
)

func parseImportMode(raw string) (importMode, bool) {
	switch importMode(strings.ToLower(strings.TrimSpace(raw))) {
	case "", importModeLegacy:
		return importModeLegacy, true
	case importMode2026:
		return importMode2026, true
	}
	return "", false
}

func importModeLabel(m importMode) string {
	if m == importMode2026 {
		return "Karyawan 2026"
	}
	return "Template Lama"
}
```

Di `token.go`, tambahkan `Mode importMode` ke `importToken`.
Di `import.go`, tambahkan `Mode importMode` ke `importAnalysis`.

- [ ] **Step 4: Define the 2026 field catalog**

Di `import_2026.go`, definisikan `importFields2026` (A–AD sesuai spec §7.2), termasuk:

- `department` → label `Departemen`, kolom `J`, alias `departemen`, `department`
- `position` → `Jabatan`, `K`, alias `jabatan`, `position`, `posisi`
- `end_date` → `Tanggal Berakhir`, `L`, alias `tanggalberakhir`, `enddate`
- `resign_date` → `Tanggal Resign`, `M`, alias `tanggalresign`, `resigndate`
- `join_date` → `Tanggal Bergabung`, `N`, alias `tanggalbergabung`, `tanggalmasuk`, `joindate`
- `npwp` → `NPWP`, `AA`, alias `npwp`
- field lain memakai alias style yang sudah ada (huruf A–AD).

`importFieldOrder2026` urut A→AD (30 field). `importGroups2026` lima grup (Identitas, Biodata, Penempatan, Bank & Pajak, Kontak Darurat) sesuai spec §7.2. `importRequired2026 = map[string]bool{"name": true, "nik": true}`.

`defaultColumns2026()`:

```go
func defaultColumns2026() importColumns {
	m := map[string]string{}
	for field, def := range importFields2026 {
		m[field] = def.Column
	}
	return importColumns{HeaderRow: 1, Map: m}
}
```

- [ ] **Step 5: Make the catalog mode-aware**

Ubah `import.go`:
- Ganti deklarasi `importGroups` menjadi `[]importGroup` (tambahkan tipe `importGroup`).
- `func importCatalog(mode importMode) httpx.H`: pilih `fields/order/groups/required` sesuai mode; `template_columns` legacy tetap `templateHeaders`, untuk 2026 bangun 30 entri A–AD dengan `header` = `Label` field pada huruf itu dan string kosong untuk U/V; `unused_columns` kosong untuk 2026; `letters` legacy 1–52, 2026 A–AD; tambahkan `"mode": string(mode)`, `"label": importModeLabel(mode)`, `"fixed_mapping": mode == importMode2026`, `"header_row": 1`.
- `importColumns(w, r)`: baca `r.URL.Query().Get("mode")`; mode tak dikenal → `httpx.Err(w, http.StatusUnprocessableEntity, "Mode template tidak dikenal.")`; kirim `importCatalog(mode)`.

- [ ] **Step 6: Run tests to verify they pass**

Run: `go test ./internal/modules/employees -run 'TestParseImportMode|TestImportCatalog2026|TestDefaultColumns2026' -v`
Expected: PASS.

- [ ] **Step 7: Build**

Run: `go build ./...`
Expected: exit 0.

- [ ] **Step 8: Commit**

```bash
git add internal/modules/employees/token.go internal/modules/employees/import.go internal/modules/employees/import_2026.go internal/modules/employees/import_2026_test.go
git commit -m "feat(employees): mode template dan katalog impor karyawan 2026"
```

---

### Task 2: Analisis baris dan grid mode 2026

**Files:**
- Modify: `internal/modules/employees/import.go:364-405` (`importRow`, `PreviewRows`)
- Modify: `internal/modules/employees/import_2026.go`
- Test: `internal/modules/employees/import_2026_test.go`

**Interfaces:**
- Consumes: `importColumns`, `existingLookup`, `konstantaSet`, `importText`, `importParseDate`, `importGender`, `importReligion`, `importEmploymentStatus`, `importPayrollCycle`, `importFamily`, `fieldValue`, `isDigits`, `today`, `positionCanonical` **tidak dipakai**.
- Produces:
  - `type importRequirements2026 struct { Departments []string; Positions []importPositionReq2026 }`
  - `type importPositionReq2026 struct { Department, Name string }`
  - `type importedEmployee2026 struct { Nip, Nik, Name string; Profile map[string]any; Department, Position, EmploymentStatus, PayrollCycle, StartDate string; EndDate, ActualEnd *string; Family map[string]any; IsActive bool }`
  - `func analyseImport2026Grid(grid [][]string, active, terminal konstantaSet, existing existingLookup) *importAnalysis`
  - `func analyseImportRow2026(sheetRow int, data []string, cols importColumns, seenNik, seenNip map[string]int, existing existingLookup, active, terminal konstantaSet) importRow`
  - `func normalizeCell(v any) *string`
  - `func importBpjsCell(v any) *string`
  - `func importBloodType(v any) *string`
  - `func orgKey(name string) string`
  - `importRow.EndDate any` (json `end_date`), `importRow.Employee2026 *importedEmployee2026` (json `-`)
  - `importAnalysis.Requirements2026 *importRequirements2026`

- [ ] **Step 1: Write the failing tests**

Tambahkan ke `import_2026_test.go`:

```go
func statusSets2026() (active, terminal konstantaSet) {
	active = konstantaSet{label: map[string]string{
		"permanent": "Tetap", "contract": "Kontrak",
		"utusan": "Utusan", "magang": "Magang",
	}}
	terminal = konstantaSet{label: map[string]string{
		"resign": "Resign", "fired": "PHK",
		"contract_end": "Habis Kontrak", "retirement": "Pensiun", "death": "Meninggal",
	}}
	return
}

func line2026(values map[string]string) []string {
	cols := defaultColumns2026()
	line := make([]string, 30)
	for field, value := range values {
		line[cols.index(field)] = value
	}
	return line
}

func grid2026(rows ...map[string]string) [][]string {
	header := make([]string, 30)
	for _, field := range importFieldOrder2026 {
		def := importFields2026[field]
		if n, err := excelize.ColumnNameToNumber(def.Column); err == nil {
			header[n-1] = def.Label
		}
	}
	out := [][]string{header}
	for _, row := range rows {
		out = append(out, line2026(row))
	}
	return out
}

func TestRow2026ContractWithResignDateBecomesResign(t *testing.T) {
	active, terminal := statusSets2026()
	cols := defaultColumns2026()
	line := line2026(map[string]string{
		"nip": "1001", "name": "BUDI", "nik": "3322152304040001", "join_date": "2026-01-05",
		"end_date": "2026-06-24", "resign_date": "2026-06-24",
		"employment_status": "CONTRACT", "department": "Production", "position": "AUTOPRINT",
	})
	row := analyseImportRow2026(2, line, cols, map[string]int{}, map[string]int{},
		existingLookup{Nik: map[string]string{}, Nip: map[string]string{}}, active, terminal)
	emp := row.Employee2026
	if emp == nil || emp.EmploymentStatus != "resign" || emp.IsActive {
		t.Fatalf("emp = %+v", emp)
	}
	if emp.EndDate == nil || *emp.EndDate != "2026-06-24" || emp.ActualEnd == nil || *emp.ActualEnd != "2026-06-24" {
		t.Errorf("tanggal akhir = %v / %v", emp.EndDate, emp.ActualEnd)
	}
	if row.Status != "peringatan" {
		t.Errorf("status baris = %s, want peringatan", row.Status)
	}
}

func TestRow2026ResignWithoutDatesStaysInactiveOpen(t *testing.T) {
	active, terminal := statusSets2026()
	cols := defaultColumns2026()
	line := line2026(map[string]string{
		"nip": "1002", "name": "SHERINE", "nik": "3322152304040002", "join_date": "2025-01-05",
		"employment_status": "Resign",
	})
	row := analyseImportRow2026(2, line, cols, map[string]int{}, map[string]int{},
		existingLookup{Nik: map[string]string{}, Nip: map[string]string{}}, active, terminal)
	emp := row.Employee2026
	if emp == nil || emp.EmploymentStatus != "resign" || emp.IsActive {
		t.Fatalf("emp = %+v", emp)
	}
	if emp.EndDate != nil || emp.ActualEnd != nil {
		t.Errorf("riwayat harus terbuka: %v / %v", emp.EndDate, emp.ActualEnd)
	}
	if row.Status != "peringatan" {
		t.Errorf("status baris = %s", row.Status)
	}
}

func TestRow2026RequiresJoinDate(t *testing.T) {
	active, terminal := statusSets2026()
	cols := defaultColumns2026()
	line := line2026(map[string]string{"nip": "1003", "name": "TANPA TANGGAL", "nik": "3322152304040003"})
	row := analyseImportRow2026(2, line, cols, map[string]int{}, map[string]int{},
		existingLookup{Nik: map[string]string{}, Nip: map[string]string{}}, active, terminal)
	if row.Status != "gagal" {
		t.Fatalf("status = %s, want gagal", row.Status)
	}
}

func TestRow2026NormalizesEmptyAndBlood(t *testing.T) {
	if normalizeCell("-") != nil || normalizeCell("  ") != nil {
		t.Error("dash/spasi harus kosong")
	}
	if importBpjsCell("0") != nil {
		t.Error("bpjs 0 harus kosong")
	}
	if got := importBloodType("ab+ "); got == nil || *got != "AB" {
		t.Errorf("blood = %v", got)
	}
}

func TestGrid2026OrgRequirementsAndSkip(t *testing.T) {
	active, terminal := statusSets2026()
	existing := existingLookup{Nik: map[string]string{"3322152304040009": "LAMA"}, Nip: map[string]string{}}
	analysis := analyseImport2026Grid(grid2026(
		map[string]string{"nip": "2001", "name": "A", "nik": "3322152304040001", "gender": "L", "join_date": "2026-01-01", "department": "Production", "position": "AUTOPRINT", "employment_status": "CONTRACT"},
		map[string]string{"nip": "2002", "name": "B", "nik": "3322152304040002", "gender": "P", "join_date": "2026-01-01", "department": "production", "position": "AUTOPRINT", "employment_status": "PERMANENT"},
		map[string]string{"nip": "2003", "name": "C", "nik": "3322152304040009", "gender": "L", "join_date": "2026-01-01", "department": "X", "position": "Y", "employment_status": "CONTRACT"},
	), active, terminal, existing)
	if analysis.Summary["total"] != 3 || analysis.Summary["ok"] != 2 || analysis.Summary["dilewati"] != 1 {
		t.Fatalf("summary = %+v", analysis.Summary)
	}
	req := analysis.Requirements2026
	if len(req.Departments) != 1 || req.Departments[0] != "Production" {
		t.Errorf("departments = %v", req.Departments)
	}
	if len(req.Positions) != 1 || req.Positions[0].Name != "AUTOPRINT" {
		t.Errorf("positions = %v", req.Positions)
	}
}

func TestGrid2026EmptyGenderHeaderStillReadsC(t *testing.T) {
	active, terminal := statusSets2026()
	g := grid2026(map[string]string{
		"nip": "3001", "name": "A", "nik": "3322152304040001", "gender": "P",
		"join_date": "2026-01-01", "employment_status": "CONTRACT",
	})
	g[0][2] = "" // C1 kosong seperti berkas nyata
	analysis := analyseImport2026Grid(g, active, terminal, existingLookup{Nik: map[string]string{}, Nip: map[string]string{}})
	if got := analysis.Rows[0].Employee2026.Profile["gender"]; got != "P" {
		t.Errorf("gender = %v", got)
	}
}
```

Test file memakai import `testing`, `strings`, `github.com/xuri/excelize/v2`, dan `hris/internal/httpx` (dari Task 1).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/employees -run 'TestRow2026|TestGrid2026' -v`
Expected: FAIL — `undefined: analyseImportRow2026`.

- [ ] **Step 3: Add row/grid analysis**

Di `import_2026.go`:

- `normalizeCell`: `importText` → `strings.Join(strings.Fields(*s), " ")`; hasil `"-"` → nil.
- `importBpjsCell`: `normalizeCell`; `"0"` → nil.
- `importBloodType`: `normalizeCell` → `strings.ToUpper`, `strings.TrimRight(s, "+-")`, kosong → nil.
- `orgKey`: `strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(name)), " "))`.
- `analyseImport2026Grid`: header row 0; `HeaderError` bila grid kosong; bangun `analysis.Headers`; kandidat via `isBlankImportRow`; panggil `analyseImportRow2026`; isi summary; kumpulkan `Requirements2026` hanya dari baris `ok`/`peringatan` (departemen unik via `orgKey`, jabatan unik per `orgKey(department)+"\x00"+orgKey(name)`, nama asli pertama yang dipakai); set `analysis.Mode = importMode2026`.
- `analyseImportRow2026`: aturan spec §7.3. Status:
  - `rawStatus` → `importEmploymentStatus`; sah jika `active.has` atau `terminal.has`; jika tidak → `warn` + kosong.
  - Bila `endDate != "" || resignDate != ""`: bila status bukan `resign`, `warn("Status sel bukan Resign; status dijadikan Resign.")`; status = `resign`; `EndDate = end || resign`, `ActualEnd = resign || end`.
  - `terminalStatus := inList(status, []string{"resign","fired","contract_end","retirement","death"})`; `isActive := !terminalStatus && endDate == "" && resignDate == ""`; status terminal tanpa tanggal → `warn("Tanggal resign/berakhir kosong; riwayat dibiarkan terbuka.")`.
  - `joinDate := importParseDate(N)`; kosong → `fail("Tanggal Bergabung kosong atau tidak sah.")`.
  - Departemen/jabatan: `dept := normalizeCell(J)`, `pos := normalizeCell(K)`; dept nil + pos != nil → `warn` dan pos diabaikan; pos nil → `warn("Jabatan kosong.")`.
  - Profil: pakai daftar field mode lama; `npwp = normalizeCell(AA)` fallback ke NIK; `religion = importReligion`; `blood_type = importBloodType`; `bpjs_* = importBpjsCell`; `ptkp` uppercase tanpa spasi.
  - Keluarga: `importFamily(data, cols, warn, status)`.
  - Peringatan seperti mode lama: NIP kosong, tanggal lahir/masuk di masa depan.
  - Isi `row.Employee2026` dengan field sesuai struct; `row.DepartmentCode` tidak dipakai, `row.DepartmentName = dept`, `row.PositionName = pos`, `row.JoinDate = strOrNil(joinDate)`, `row.EndDate = strOrNil(endDate or resignDate)`.
- Di `importRow`, tambahkan `EndDate any \`json:"end_date"\`` dan `Employee2026 *importedEmployee2026 \`json:"-"\``; di `PreviewRows`, tambahkan `"end_date": row.EndDate`.
- Di `importAnalysis`, tambahkan `Requirements2026 *importRequirements2026`.

Catatan: `importFamily` mengembalikan `nil` untuk status `gagal`/`dilewati`; aman dipakai.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/modules/employees -run 'TestRow2026|TestGrid2026' -v`
Expected: PASS.

- [ ] **Step 5: Run the earlier tests too**

Run: `go test ./internal/modules/employees -run 'TestParseImportMode|TestImportCatalog2026|TestDefaultColumns2026|TestRow2026|TestGrid2026' -v`
Expected: PASS semua.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/employees/import.go internal/modules/employees/import_2026.go internal/modules/employees/import_2026_test.go
git commit -m "feat(employees): analisis baris impor karyawan 2026"
```

---

### Task 3: Kode otomatis dan pembuatan organisasi dari berkas

**Files:**
- Modify: `internal/modules/employees/import_2026.go`
- Test: `internal/modules/employees/import_2026_test.go`

**Interfaces:**
- Consumes: `importRequirements2026`, `importPositionReq2026`, `orgKey`, `uuid4`, `gorm`, `sql.NullTime`, `sql.NullInt64`, `sha1`, `hex`.
- Produces:
  - `func uniqueOrgCode(base, seed string, taken func(string) bool) string`
  - `func importDepartmentCode(name string) string` (uppercase, non-alnum → `-`, maksimal 50)
  - `func (h *handler) departmentCode(name string) string`
  - `func (h *handler) positionCode(name, department string) string`
  - `func (h *handler) ensureOrganization2026(req *importRequirements2026) (deptIDs map[string]int64, posIDs map[string]int64, created map[string]int, err error)`
  - Kunci `deptIDs`: `orgKey(name)`; kunci `posIDs`: `orgKey(dept)+"\x00"+orgKey(pos)`.

- [ ] **Step 1: Write the failing tests**

```go
func TestUniqueOrgCodeSuffixOnCollision(t *testing.T) {
	taken := map[string]bool{}
	isTaken := func(s string) bool { return taken[s] }
	if got := uniqueOrgCode("POS-ADM", "ADM#Production", isTaken); got != "POS-ADM" {
		t.Fatalf("got %q", got)
	}
	taken["POS-ADM"] = true
	first := uniqueOrgCode("POS-ADM", "ADM#Production", isTaken)
	second := uniqueOrgCode("POS-ADM", "ADM#Finance", isTaken)
	if !strings.HasPrefix(first, "POS-ADM-") || !strings.HasPrefix(second, "POS-ADM-") {
		t.Errorf("kode bersufiks: %q %q", first, second)
	}
	if first == second {
		t.Error("seed berbeda harus menghasilkan kode berbeda")
	}
	if len(first) > 50 {
		t.Errorf("kode terlalu panjang: %d", len(first))
	}
}

func TestImportDepartmentCode(t *testing.T) {
	if got := importDepartmentCode("Finance & Accounting"); got != "FINANCE-ACCOUNTING" {
		t.Errorf("got %q", got)
	}
	if got := importDepartmentCode("  "); got != "DEPT" {
		t.Errorf("kosong = %q", got)
	}
	long := strings.Repeat("A", 80)
	if got := importDepartmentCode(long); len(got) > 50 {
		t.Errorf("panjang %d", len(got))
	}
}
```

Tambahkan import `strings`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/employees -run 'TestUniqueOrgCode|TestImportDepartmentCode' -v`
Expected: FAIL — `undefined: uniqueOrgCode`.

- [ ] **Step 3: Implement the code helpers and organization creation**

- `importDepartmentCode`: uppercase; setiap karakter non `[A-Z0-9]` menjadi `-`; rapatkan `-`; trim `-`; kosong → `DEPT`; potong 50.
- `uniqueOrgCode(base, seed, taken)`: `base` dipotong 43; bila `!taken(base)` → `base`; loop `i := 0; i < 20; i++` dengan `sha1.Sum([]byte(fmt.Sprintf("%s#%d", seed, i)))`, kandidat `base+"-"+hex[:6]`, kembalikan yang pertama bebas; fallback `base+"-"+hex(sha1(seed+"#x"))[:8]`.
- `departmentCode`: `uniqueOrgCode(importDepartmentCode(name), orgKey(name), func(c string) bool { var n int64; h.deps.DB.Raw("SELECT COUNT(*) FROM departments WHERE code = ?", c).Scan(&n); return n > 0 })`.
- `positionCode(name, department)`: basis `importPositionCode(name)` dipotong 43; seed `orgKey(name)+"#"+orgKey(department)`; cek `positions.code`.
- `ensureOrganization2026` mengikuti spec §7.4: ambil parent BOD; untuk tiap departemen cari `LOWER(TRIM(name)) = ?` (id terkecil), pulihkan soft-delete + `is_active=1`, atau INSERT (`uuid`, code, name, parent_id, level 2, is_active 1); untuk tiap jabatan cari per `department_id` + nama, pulihkan/INSERT (`uuid`, department_id, code, name, is_active 1); isi map dan `created["departments"]`/`created["positions"]`. Semua di `h.deps.DB` (bukan transaksi per karyawan).

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/modules/employees -run 'TestUniqueOrgCode|TestImportDepartmentCode' -v`
Expected: PASS.

- [ ] **Step 5: Build**

Run: `go build ./...`
Expected: exit 0.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/employees/import_2026.go internal/modules/employees/import_2026_test.go
git commit -m "feat(employees): buat departemen dan jabatan dari impor 2026"
```

---

### Task 4: Simpan karyawan 2026, dispatch pratinjau/simpan, dan test DB gated

**Files:**
- Modify: `internal/modules/employees/import.go:217-358` (preview/store), `:924-949` (commit switch), `:1046-1123` (pola insert lama sebagai acuan)
- Modify: `internal/modules/employees/import_2026.go`
- Create: `internal/modules/employees/import_2026_integration_test.go`

**Interfaces:**
- Consumes: Task 1–3.
- Produces:
  - `func (h *handler) analyseImport2026(path string) (*importAnalysis, error)` — `readSpreadsheet`, `loadKonstanta(employment_status)`, `loadKonstanta(termination_type)`, `importExistingLookup`, lalu `analyseImport2026Grid`.
  - `func (h *handler) writeImportedEmployee2026(emp *importedEmployee2026, deptIDs, posIDs map[string]int64, sourceName string) error`
  - `func (h *handler) commitImport2026(a *importAnalysis, sourceName string) (map[string]any, error)`
  - `func (h *handler) analyseForMode(path string, mode importMode, cols importColumns) (*importAnalysis, error)`
  - `commitImport` memilih 2026 bila `a.Mode == importMode2026`, selain itu jalur lama.

- [ ] **Step 1: Write the failing gated integration test**

`import_2026_integration_test.go` (pola sama dengan `integration_test.go`; skip bila `HRIS_EMP_IT != "1"`):

```go
func TestImport2026Commit(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil { t.Fatalf("db: %v", err) }
	deps := &core.Deps{DB: gdb, Cfg: cfg}
	h := &handler{deps: deps}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	deptName := "ZZ Import Dept " + suffix
	nikA := fmt.Sprintf("97%014d", time.Now().UnixNano()%100000000000000)
	nikB := fmt.Sprintf("96%014d", (time.Now().UnixNano()+1)%100000000000000)
	path := writeXLSX2026(t, []map[string]string{
		{"name": "ZZ 2026 Aktif", "nik": nikA, "join_date": "2026-01-05",
			"employment_status": "CONTRACT", "department": deptName, "position": "ZZ POS"},
		{"name": "ZZ 2026 Resign", "nik": nikB, "join_date": "2025-01-05",
			"employment_status": "Resign", "department": deptName, "position": "ZZ POS",
			"end_date": "2026-02-01", "resign_date": "2026-02-01"},
	})
	defer os.Remove(path)
	defer func() {
		var ids []int64
		gdb.Raw("SELECT id FROM employees WHERE nik IN ?", []string{nikA, nikB}).Scan(&ids)
		if len(ids) > 0 {
			gdb.Exec("DELETE FROM employee_families WHERE employee_id IN ?", ids)
			gdb.Exec("DELETE FROM employee_profiles WHERE employee_id IN ?", ids)
			gdb.Exec("DELETE FROM employee_work_histories WHERE employee_id IN ?", ids)
			gdb.Exec("DELETE FROM employees WHERE id IN ?", ids)
		}
		gdb.Exec("DELETE p FROM positions p JOIN departments d ON d.id = p.department_id WHERE d.name = ?", deptName)
		gdb.Exec("DELETE FROM departments WHERE name = ?", deptName)
	}()

	analysis, err := h.analyseImport2026(path)
	if err != nil { t.Fatalf("analyse: %v", err) }
	if analysis.Summary["total"] != 2 || analysis.Summary["ok"]+analysis.Summary["peringatan"] != 2 {
		t.Fatalf("summary = %+v", analysis.Summary)
	}
	res, err := h.commitImport2026(analysis, "test-2026.xlsx")
	if err != nil { t.Fatalf("commit: %v", err) }
	if res["saved"] != 2 { t.Fatalf("saved = %v", res["saved"]) }

	type hist struct {
		Status   sql.NullString `gorm:"column:employment_status"`
		EndDate  sql.NullString `gorm:"column:end_date"`
		Actual   sql.NullString `gorm:"column:actual_end"`
		Tenure   sql.NullString `gorm:"column:tenure_start_date"`
		DeptName sql.NullString `gorm:"column:department_name"`
	}
	var rows []hist
	gdb.Raw(`SELECT wh.employment_status,
		DATE_FORMAT(wh.end_date,'%Y-%m-%d') AS end_date,
		DATE_FORMAT(wh.actual_end,'%Y-%m-%d') AS actual_end,
		DATE_FORMAT(wh.tenure_start_date,'%Y-%m-%d') AS tenure_start_date,
		d.name AS department_name
		FROM employee_work_histories wh
		JOIN employees e ON e.id = wh.employee_id
		LEFT JOIN departments d ON d.id = wh.department_id
		WHERE e.nik IN ? ORDER BY e.nik`, []string{nikA, nikB}).Scan(&rows)
	if len(rows) != 2 { t.Fatalf("riwayat = %d", len(rows)) }

	// Re-import berkas yang sama: semua dilewati, tidak ada duplikat.
	again, err := h.analyseImport2026(path)
	if err != nil { t.Fatalf("analyse ulang: %v", err) }
	if again.Summary["dilewati"] != 2 {
		t.Errorf("impor ulang: %+v", again.Summary)
	}
	var count int64
	gdb.Raw("SELECT COUNT(*) FROM employee_work_histories wh JOIN employees e ON e.id = wh.employee_id WHERE e.nik IN ?", []string{nikA, nikB}).Scan(&count)
	if count != 2 { t.Errorf("riwayat bertambah: %d", count) }
}
```

`writeXLSX2026(t *testing.T, rows []map[string]string) string` membuat workbook sementara dengan header dari `importFields2026` (label) dan baris sesuai peta kolom; taruh di file test yang sama. Test file memakai import `database/sql`, `fmt`, `os`, `testing`, `time`, `excelize`, `hris/internal/config`, `hris/internal/core`, `hris/internal/db`.

- [ ] **Step 2: Run test to verify it fails**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestImport2026Commit -v`
Expected: FAIL — `undefined: analyseImport2026` / `undefined: writeXLSX2026` (helper bisa ditulis lebih dulu agar kegagalan datang dari fungsi yang hilang).

- [ ] **Step 3: Implement analysis wrapper, writer, commit, dispatch**

- `analyseImport2026`: baca grid; bila gagal → error; `active := loadKonstanta(DB, grupEmploymentStatus)`, `terminal := loadKonstanta(DB, grupTerminationType)`; `existing := h.importExistingLookup(candidates, defaultColumns2026())` — kandidat diambil dari grid seperti `analyseImport`; panggil `analyseImport2026Grid`; set `analysis.Mode`.
- `writeImportedEmployee2026`: transaksi tunggal; `nextEmployeeCode`; INSERT `employees` (`is_active = 1/0` dari `emp.IsActive`); INSERT `employee_profiles` dengan daftar kolom mode lama; INSERT `employee_work_histories` **selalu** (`work_base_id NULL`, `department_id = deptIDs[orgKey(emp.Department)]`, `position_id = posIDs[orgKey(emp.Department)+"\x00"+orgKey(emp.Position)]`, status/cycle `nilIfEmpty`, `start_date`, `end_date`, `actual_end`, `tenure_start_date = start_date`, `change_reason='initial'`, `notes='Impor Excel: '+sourceName`); INSERT `employee_families` bila ada.
- `commitImport2026`: `ensureOrganization2026(a.Requirements2026)`; loop baris `ok`/`peringatan`; kumpulkan `failed` seperti mode lama; kembalikan `saved/failed/departments/positions`.
- `analyseForMode`: pilih `h.analyseImport2026(path)` atau `h.analyseImport(path, cols)`; set `analysis.Mode`.
- `importPreview`: `mode, ok := parseImportMode(r.FormValue("mode"))`; tidak sah → 422; `cols := importColumnsFromSettings(h.importSettings())` untuk legacy atau `defaultColumns2026()`; analisis lewat `analyseForMode`; `importToken{..., Mode: mode, Columns: cols}`; respons menambah `"mode": string(mode)`.
- `importStore`: analisis ulang lewat `analyseForMode(record.Path, record.Mode, record.Columns)`.
- `commitImport`: `if a.Mode == importMode2026 { return h.commitImport2026(a, sourceName) }`; jalur lama tidak diubah.

- [ ] **Step 4: Run the gated test to verify it passes**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestImport2026Commit -v`
Expected: PASS; baris bersih (defer menghapus data uji).

- [ ] **Step 5: Run all unit tests and build**

Run: `go test ./internal/modules/employees -run 'TestParseImportMode|TestImportCatalog2026|TestDefaultColumns2026|TestRow2026|TestGrid2026|TestUniqueOrgCode|TestImportDepartmentCode' -v`
Expected: PASS.

Run: `go build ./...`
Expected: exit 0.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/employees/import.go internal/modules/employees/import_2026.go internal/modules/employees/import_2026_integration_test.go
git commit -m "feat(employees): simpan hasil impor karyawan 2026"
```

---

### Task 5: Pemilih mode dan penyesuaian UI Import

**Files:**
- Modify: `web/src/Pages/Admin/Employees/Import.vue`

**Interfaces:**
- Consumes: `GET /api/v1/employees/import/columns?mode=`, `POST /api/v1/employees/import/preview` (field `mode`), respons `mode`, `fixed_mapping`, `rows[].end_date`.
- Produces: state `mode`, `fixedMapping`; `TEMPLATE_URL` per mode.

- [ ] **Step 1: Add mode state, catalog reload, and preview payload**

Di `<script setup>`:

Ubah import Vue menjadi `import { computed, onMounted, ref, watch } from 'vue'`.

```js
const mode = ref('legacy')
const MODE_OPTIONS = [
  { value: 'legacy', label: 'Template Lama' },
  { value: 'karyawan-2026', label: 'Karyawan 2026' },
]
const fixedMapping = computed(() => catalog.value?.fixed_mapping === true)
const templateUrl = computed(() =>
  mode.value === 'karyawan-2026'
    ? '/templates/template_import_karyawan_2026.xlsx'
    : '/templates/template_import_karyawan.xlsx',
)
```

- Ganti konstanta `TEMPLATE_URL` dengan `templateUrl` di `downloadTemplate()`.
- `loadCatalog()` memanggil `/api/v1/employees/import/columns?mode=${mode.value}`.
- `watch(mode, () => { result.value = null; statusFilter.value = ''; loadCatalog() })`.
- `preview()` menambahkan `data.append('mode', mode.value)` sebelum `post`.
- `previewStale` mengembalikan `false` bila `fixedMapping.value` (mode 2026 tidak memakai pengaturan kolom).
- `onMounted` tetap memuat katalog.

- [ ] **Step 2: Add the mode selector to step 1**

Di kartu "1. Pilih Berkas", sebelum dropzone:

```html
<div class="mb-4">
  <label class="ui-label" for="import-mode">Mode Template</label>
  <select id="import-mode" v-model="mode" class="ui-select w-64">
    <option v-for="opt in MODE_OPTIONS" :key="opt.value" :value="opt.value">
      {{ opt.label }}
    </option>
  </select>
  <p class="ui-help">
    Template Lama memakai peta kolom di Pengaturan Kolom. Karyawan 2026 membaca
    kolom tetap A–AD (Departemen di J, Jabatan di K) dan membuat departemen/jabatan
    otomatis.
  </p>
</div>
```

- Tombol **Pengaturan Kolom** dan **Unduh Template** memakai `v-if="mode === 'legacy'"` untuk tombol pengaturan; tombol unduh tetap tampil dan memakai `templateUrl`.

- [ ] **Step 3: Adjust preview table and summary for 2026**

- Tambah header `{ key: 'end_date', label: 'Tgl Akhir', width: '110px' }` setelah `join_date`, dan template `#item.end_date`.
- Blok "Kolom disesuaikan dari template"/"Memakai susunan kolom template" hanya ditampilkan bila `!fixedMapping`.
- Tambahkan teks untuk 2026: "Mode Karyawan 2026: kolom dibaca tetap (A–AD); departemen & jabatan dibuat otomatis bila belum ada."
- Peringatan `previewStale` hanya dirender bila `!fixedMapping`.
- Teks ringkasan organisasi tetap memakai `result.organization`; tidak perlu perubahan bentuk.

- [ ] **Step 4: Verify the frontend builds**

Run: `cd web && npm run build`
Expected: exit 0, "built in …".

- [ ] **Step 5: Commit**

```bash
git add web/src/Pages/Admin/Employees/Import.vue
git commit -m "feat(employees): pilih mode template pada halaman impor"
```

---

### Task 6: Template 2026, verifikasi akhir, dan uji berkas nyata

**Files:**
- Create: `web/public/templates/template_import_karyawan_2026.xlsx`
- Verify: seluruh perubahan

- [ ] **Step 1: Create the blank 2026 template**

Jalankan dari direktori sementara (bukan dari folder berkas), dengan Python yang memiliki `openpyxl`:

```python
from openpyxl import Workbook
headers = {
 "A":"NIP","B":"Nama Lengkap","C":"L/P","D":"NIK","E":"Tempat Lahir",
 "F":"Tanggal Lahir","G":"Agama","H":"Gol. Darah","I":"Alamat","J":"Departemen",
 "K":"Jabatan","L":"Tanggal Berakhir","M":"Tanggal Resign","N":"Tanggal Bergabung",
 "O":"Status Kepegawaian","P":"Tipe Gaji","Q":"Nama Bank","R":"No. Rekening",
 "S":"Nama Rekening","T":"Cabang Bank",
 "W":"Hubungan Keluarga","X":"Nama Kontak Darurat","Y":"L/P","Z":"No. Telp",
 "AA":"NPWP","AB":"BPJS Ketenagakerjaan","AC":"BPJS Kesehatan","AD":"PTKP",
}
wb = Workbook(); ws = wb.active; ws.title = "Worksheet"
for letter, label in headers.items(): ws[f"{letter}1"] = label
wb.save(r"D:\hris-goserver\web\public\templates\template_import_karyawan_2026.xlsx")
```

Kolom **U dan V sengaja kosong**, agar W–AD sejajar dengan berkas sumber.

Verifikasi: `python -c "from openpyxl import load_workbook as l; ws=l(r'D:\hris-goserver\web\public\templates\template_import_karyawan_2026.xlsx').active; print([(c.coordinate,c.value) for c in ws[1]])"`
Expected: 28 header; J=`Departemen`, K=`Jabatan`, L=`Tanggal Berakhir`, N=`Tanggal Bergabung`, W=`Hubungan Keluarga`, AA=`NPWP`, AD=`PTKP`; U1/V1 kosong.

- [ ] **Step 2: Build and run all relevant tests**

```bash
go build ./...
go test ./internal/modules/employees -run 'TestParseImportMode|TestImportCatalog2026|TestDefaultColumns2026|TestRow2026|TestGrid2026|TestUniqueOrgCode|TestImportDepartmentCode' -v
cd web && npm run build
```
Expected: semua PASS / exit 0.

- [ ] **Step 3: Preview the real file against the dev DB**

Jalankan server uji (jangan simpan hasil impor pada langkah ini):

```bash
go build -o hris.exe ./cmd/hris
APP_PORT=8199 ./hris.exe
```

Di shell lain:

```bash
TOKEN=$(curl -s -X POST localhost:8199/api/login -H "Content-Type: application/json" \
  -d '{"email":"superadmin@uranop.com","password":"PassTersulit2026"}' | python -c "import sys,json;print(json.load(sys.stdin)['token'])")
curl -s -X POST localhost:8199/api/v1/employees/import/preview \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@D:/Data & Template/new-krj/Data_Karyawan_2026-11-27.xlsx" \
  -F "mode=karyawan-2026" > /tmp/preview2026.json
python -c "import json;d=json.load(open('/tmp/preview2026.json'))['data'];print(d['mode'],d['summary'],d['organization']);print([r for r in d['rows'] if r['status']!='ok'][:5])"
```

Expected pada DB pengembangan saat ini (241 karyawan, tidak ada NIK yang beririsan): `karyawan-2026`, `total 282`, `gagal 0`, `dilewati 0`, `organization {'departments': 13, 'positions': 39}`; baris tidak-ok hanya 4 peringatan (2 `CONTRACT` bertanggal resign + 2 `Resign` tanpa tanggal).

Hentikan server. **Jangan** memanggil endpoint simpan dengan berkas ini pada DB pengembangan.

- [ ] **Step 4: Verify no legacy behavior changed**

Buka `/admin/employees/import`, mode `Template Lama`, unggah berkas template lama; tombol Pengaturan Kolom, panel, peringatan pemetaan, dan kolom Tgl Akhir kosong berfungsi seperti sebelumnya. Jalankan pratinjau dan pastikan jumlah baris/peringatan sama seperti sebelum perubahan.

- [ ] **Step 5: Commit template and plan updates**

```bash
git add web/public/templates/template_import_karyawan_2026.xlsx
git commit -m "feat(employees): template impor karyawan 2026"
```

---

## Self-Review Notes

- Cakupan spec: §7.1 (Task 1, 4), §7.2 (Task 1), §7.3 (Task 2), §7.4 (Task 3), §7.5 (Task 4), §7.6 (Task 5), §7.7 (Task 6), §7.8 (semua task).
- Nama fungsi konsisten: `analyseImport2026Grid` (Task 2) dipakai `analyseImport2026` (Task 4); `ensureOrganization2026` (Task 3) dipakai `commitImport2026` (Task 4); `uniqueOrgCode` (Task 3) dipakai `departmentCode`/`positionCode` (Task 3).
- Test Review Focus: 1–2 (Task 2), 3 (Task 4 gated), 4 (Task 2), 5 (Task 3 + Task 4), 6 (Task 3).
