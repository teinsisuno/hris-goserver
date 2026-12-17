# Pola Kerja & Shift Export/Import Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambahkan export `.xlsx` bergaya laporan dan import pratinjau→simpan (upsert by code) untuk Pola Kerja (termasuk seluruh Detail Siklus) dan Shift di modul Schedule, dengan round-trip tanpa kehilangan detail.

**Architecture:** Tiga lapis per fitur: helper bersama `io_util.go` (baca/tulis workbook laporan, normalisasi sel, token upload), builder/loader export murni yang bisa diuji tanpa DB, dan analyzer import murni yang menerima `ioSheet` + interface lookup (implementasi DB memakai query `WHERE code = ?`), lalu handler tipis untuk HTTP + transaksi. Frontend menambah tombol Export/Import dan modal pratinjau mengikuti pola `GroupingImportModal.vue`.

**Tech Stack:** Go (chi, GORM/MySQL, `github.com/xuri/excelize/v2`), Vue 3 + Pinia, Tailwind kelas `ui-*`, komponen `BaseModal`/`BaseButton`/`DataTable`.

**Spec:** `docs/superpowers/specs/2026-12-17-pola-kerja-shift-export-import-design.md` — executor wajib membaca spec ini bersama plan.

## Global Constraints

- Berkas import/export **hanya `.xlsx`**; template dan export memakai format laporan yang sama (judul baris 1, subjudul baris 2, header baris 4, data mulai baris 5; header dicari di 20 baris pertama).
- Semua kolom pada tabel format **wajib ada di header** (kolom tambahan diabaikan); sheet `Pola Kerja`, `Detail Siklus`, `Shift` dicocokkan nama ternormalisasi (huruf kecil, hanya alfanumerik).
- Kolom nullable kosong → `NULL`; kolom NOT NULL ber-default kosong → default DB (pola: `work_day=5`, `sat_type=off`, `sun_overtime=false`, `is_half_day_all=false`, `work_day_hours=8`, `half_day_hours=4`, `wd_rest_hours=1`, `hd_rest_hours=0`, `is_active=true`; detail: `day_type=work_day`; shift: `tolerance_minutes=0`, flag `false` kecuali `is_active=true`, `name` wajib).
- `employee_type` pola boleh NULL; nilai non-kosong disimpan apa adanya, catatan non-blocking "Tipe karyawan X belum terdaftar" bila belum terdaftar; tidak menolak.
- Pencocokan kode ke DB selalu lewat query `WHERE code = ? AND deleted_at IS NULL ... LIMIT 1`; duplikat di dalam berkas memakai kunci `strings.ToLower(strings.TrimSpace(code))`; update **tidak mengubah kolom `code`** tersimpan.
- Metadata shift: key terkelola = `color`, `work_hour_start`, `work_hour_end`, `is_special`, `special_hour_start`, `special_hour_end`. Saat update, mulai dari map lama, hapus semua key terkelola, isi ulang sesuai spec §4.3, pertahankan key lain. Hasil kosong → `metadata = NULL`.
- Preview: upload `multipart/form-data` field `file`, maks 10 MB, disimpan di `os.TempDir()/hris-schedule-imports`; token acak hex 24 byte, terikat `user.ID`, kedaluwarsa 60 menit, diverifikasi SHA1; token dihapus setelah simpan sukses.
- Simpan: seluruh baris siap dalam satu transaksi; baris gagal tidak ditulis dan dikembalikan di `failed`; baris gagal tidak menggagalkan baris siap lain.
- Permission route: export/template = `RequireView("<resource>")`, preview/simpan = `RequireCreate("<resource>")`; `RequireManagementReadOnly` tetap aktif.
- Jangan menyentuh perubahan `.gitignore` yang sudah ada di working tree; stage hanya file yang disebut plan.
- Setiap commit memakai trailer `Co-Authored-By: Claude Code <noreply@anthropic.com>`.

## Review Focus

1. **Sel jam/tanggal berubah jadi serial Excel setelah diedit user** → parser waktu harus menerima `HH:MM`, `HH:MM:SS`, `H:MM`, dan pecahan serial 0–1 tanpa menggagalkan baris (test di Task 1 + Task 5).
2. **Baris DB lama ber-NULL** (`employee_type`, `cut_off_date`, `work_hour_start/end`, detail `name`/`date_label`) → export→import harus tetap berhasil dan mempertahankan NULL, bukan ditolak (test round-trip di Task 3 + Task 5).
3. **Kode duplikat/variasi huruf besar-kecil dalam berkas dan referensi berbeda kasus** → duplikat file (trim+case-insensitive) semua gagal; referensi DB ditemukan lewat query kolasi; update tidak mengubah `code` (test di Task 3 + Task 5).
4. **Metadata shift legacy** (`is_special=true` dengan `has_modifier=false`, key asing di metadata) → nilai spesial tetap tersimpan; key asing tidak hilang; key terkelola dibersihkan/dibangun ulang (test di Task 5).
5. **Sheet tanpa header / sheet Detail Siklus hanya header** → yang tanpa header atau sheet hilang menghasilkan 422; Detail Siklus header-only = 0 baris detail dan detail lama tidak disentuh; baris kosong di bawah data diabaikan (test di Task 3 + Task 5).

---

## File Structure

- Create `internal/modules/schedule/io_util.go` — `ioSheet`, `readXLSXSheets`, `findHeaderRow`, `normHeading`, parser bool/int/time/enum, label export, `formatReportTimestamp`, `buildReportFile`/`writeReportXLSX`, token upload sementara.
- Create `internal/modules/schedule/workpattern_export.go` — struct baris export, `loadWorkPatternExportData`, `buildWorkPatternReportSheets`, handler `exportWorkPatterns`, `workPatternImportTemplate`.
- Create `internal/modules/schedule/workpattern_import.go` — tipe input/plan/analisis, `wpLookup`/`dbWPLookup`, `analyseWorkPatternImport`, `applyWorkPatternPlans`, handler preview/store.
- Create `internal/modules/schedule/shift_export.go` — struct baris export, `loadShiftExportData`, `shiftExportMetadata`, `buildShiftReportSheets`, handler `exportShifts`, `shiftImportTemplate`.
- Create `internal/modules/schedule/shift_import.go` — tipe input/plan/analisis, `shiftLookup`/`dbShiftLookup`, `buildShiftMetadata`, `analyseShiftImport`, `applyShiftPlans`, handler preview/store.
- Modify `internal/modules/schedule/module.go`, `module_route_test.go`.
- Create tests: `io_util_test.go`, `workpattern_export_test.go`, `workpattern_import_test.go`, `shift_export_test.go`, `shift_import_test.go`, `io_integration_test.go`.
- Create `web/src/Pages/Admin/Schedule/WorkPatterns/Components/WorkPatternImportModal.vue`, `web/src/Pages/Admin/Schedule/Shifts/Components/ShiftImportModal.vue`.
- Modify `web/src/Pages/Admin/Schedule/WorkPatterns/Index.vue`, `web/src/Pages/Admin/Schedule/Shifts/Index.vue`.

---

### Task 1: Helper bersama export/import (`io_util.go`)

**Files:**
- Create: `internal/modules/schedule/io_util.go`
- Test: `internal/modules/schedule/io_util_test.go`

**Interfaces:**
- Produces (dipakai Task 2–7):
  - `type ioSheet struct { Name string; Rows [][]string }`
  - `func readXLSXSheets(data []byte) ([]ioSheet, error)`
  - `func findSheet(sheets []ioSheet, name string) *ioSheet`
  - `func normHeading(s string) string` (lower, hanya `a-z0-9`)
  - `func findHeaderRow(rows [][]string, required []string) (rowIdx int, cols map[string]int, missing []string)` — `cols` berkunci `normHeading(header)`; pindai 20 baris pertama; `rowIdx == -1` bila tidak ketemu.
  - `func cellAt(row []string, idx int) string` — trim; `idx < 0` → `""`.
  - `func isBlankRow(row []string) bool`
  - `func parseImportBool(s string, def bool) (bool, bool)` — `""` → `(def,true)`; true: `ya,y,aktif,true,1,yes,on`; false: `tidak,t,nonaktif,false,0,no,off` (lowercase).
  - `func parseImportInt(s string) (*int64, bool)` — `""` → `(nil,true)`; terima bilangan bulat (termasuk bentuk `"15.0"` dari Excel); selain itu `(nil,false)`.
  - `func parseImportTime(s string) (*string, bool)` — `""` → `(nil,true)`; terima `HH:MM`, `HH:MM:SS`, `H:MM(:SS)`, atau angka 0 ≤ x < 1 (serial hari Excel, dibulatkan ke detik terdekat); hasil `"HH:MM:SS"`; jam 0–23/menit 0–59/detik 0–59; invalid → `(nil,false)`.
  - `func parseImportSatType(s string) (string, bool)` — `""` → `("",true)`; `off|libur` → off, `half|setengah hari` → half, `full|kerja penuh` → full (lowercase, rapikan spasi).
  - `func parseImportDayType(s string) (string, bool)` — `""` → `("",true)`; `work_day|kerja` → work_day, `half_day|½ hari|1/2 hari` → half_day, `day_off|libur` → day_off, `is_sun|minggu` → is_sun.
  - `func boolYaTidak(v bool) string` (`Ya`/`Tidak`), `func statusLabel(v bool) string` (`Aktif`/`Nonaktif`), `func satTypeLabel(s string) string` (`Libur`/`Setengah Hari`/`Kerja Penuh`/selain itu `s`), `func dayTypeLabel(s string) string` (`Kerja`/`½ Hari`/`Libur`/`Minggu`/selain itu `s`), `func formatReportTimestamp(t time.Time) string` (`"17 Desember 2026 18:30"`, nama bulan Indonesia).
  - `func formatDBTime(v sql.NullString) string` — kosong/null → `""`; potong/rapikan ke `HH:MM:SS` 8 karakter bila memungkinkan.
  - `type reportSheet struct { Name, Title, Subtitle string; Columns []string; Rows [][]any }`
  - `func buildReportFile(sheets []reportSheet) (*excelize.File, error)` — tulis style laporan; `const reportHeaderRow = 4`; data mulai baris 5; lebar kolom = `min(40, max(12, maxLen+2))` (hitung rune terpanjang header+data); merge judul A1–last1 & subjudul A2–last2; header fill `#1F4E78` font putih bold border tipis; data border tipis; freeze `YSplit: 4`, `TopLeftCell: "A5"`; autofilter `A4:<last><lastRow>` dengan `lastRow = max(4, 4+len(Rows))`.
  - `func writeReportXLSX(w http.ResponseWriter, filename string, sheets []reportSheet) error` — set header content type xlsx + disposition attachment, `Cache-Control: no-store`, tulis file.
  - `type importTokenRecord struct { UserID int64; Path, Name, SHA1 string; Expires time.Time }`
  - `func savePreviewFile(userID int64, prefix, filename string, data []byte) (token, path string, err error)` — mkdir `filepath.Join(os.TempDir(), "hris-schedule-imports")`, nama `<prefix>-user-<userID>-<token>.xlsx`, tulis 0600, simpan record ke map mutex global (expiry +60 menit).
  - `func loadPreviewRecord(token string, userID int64) (importTokenRecord, bool)` — cek ada, `UserID` sama, belum kedaluwarsa.
  - `func readPreviewFile(rec importTokenRecord) ([]byte, bool)` — baca path, `sha1Hex(data) == rec.SHA1`.
  - `func dropPreviewRecord(token string)` — hapus file + map.
  - `func readUploadedXLSX(r *http.Request) (data []byte, filename, errMsg string)` — `ParseMultipartForm(12<<20)`, field `file`, ekstensi `.xlsx` (case-insensitive), size ≤ 10 MB; pesan: `"Berkas wajib dipilih."`, `"Format berkas harus .xlsx."`, `"Berkas terlalu besar (maksimal 10 MB)."`, `"Berkas tidak bisa dibaca."`.

- [ ] **Step 1: Commit dokumen desain** (hanya path spec, jangan stage file lain)

```bash
git add -- docs/superpowers/specs/2026-12-17-pola-kerja-shift-export-import-design.md
git commit -m "docs(schedule): tambah desain export/import pola kerja dan shift" -- docs/superpowers/specs/2026-12-17-pola-kerja-shift-export-import-design.md
```

- [ ] **Step 2: Tulis test gagal `internal/modules/schedule/io_util_test.go`**
  Test yang wajib ada (nama + assertion utama):
  - `TestParseImportBool`: tabel `Ya/ya/Tidak/nonaktif/1/0/""`; empty memakai `def`.
  - `TestParseImportTime`: `"08:00"→"08:00:00"`, `"8:05:09"→"08:05:09"`, `"08:00:00"→"08:00:00"`, serial `0.3333333333`→`"08:00:00"` (toleran ±1 detik atau putuskan presisi), `""→(nil,true)`, `"25:00"→(nil,false)`, `"abc"→(nil,false)`.
  - `TestParseImportLabels`: `parseImportSatType` (`"Libur"`, `"setengah hari"`, `"full"`, `""`, `"x"`); `parseImportDayType` (`"½ Hari"`, `"1/2 hari"`, `"Minggu"`, `""`, `"x"`).
  - `TestFindHeaderRowScansPastTitleRows`: rows judul+subjudul+kosong+header; `rowIdx == 3`, `cols[normHeading("KODE POLA")]`, missing kosong; header duplikat kolom → index pertama; header kurang → `rowIdx == -1` + `missing` berisi heading.
  - `TestBuildReportFileLayout`: 1 sheet 2 kolom 1 baris data; buka file dengan `excelize.OpenFile` (tulis ke temp lalu buka) dan cek: A1 judul, merge `A1:B1` & `A2:B2`, A4 header, A5 data, freeze pane, autofilter `"A4:B5"`, style header tidak nil.
  - `TestPreviewFileTokenAndSHA1`: `savePreviewFile` menghasilkan file ada, `loadPreviewRecord` untuk user lain false, `readPreviewFile` true, ubah isi file → false, `dropPreviewRecord` menghapus file & record.
  - `TestFormatReportTimestamp`: `time.Date(2026,12,17,18,30,...)` → `"17 Desember 2026 18:30"`.

- [ ] **Step 3: Jalankan test untuk memastikan gagal**

Run: `go test ./internal/modules/schedule -run 'TestParseImport|TestFindHeaderRow|TestBuildReportFileLayout|TestPreviewFileToken|TestFormatReportTimestamp' -v`
Expected: FAIL karena fungsi belum ada.

- [ ] **Step 4: Implementasi `io_util.go`** sesuai Interfaces di atas. Untuk `readXLSXSheets` gunakan `excelize.OpenReader(bytes.NewReader(data), excelize.Options{RawCellValue: false})`, `GetSheetList()`, `GetRows` per sheet; kembalikan error bila tidak ada sheet. `findSheet` cocokkan `normHeading` nama sheet. `findHeaderRow` panggil `normHeading` tiap sel baris kandidat. `buildReportFile` pakai `excelize.NewFile`, buat sheet pertama dengan `SetSheetName("Sheet1", ...)` lalu `NewSheet` untuk berikutnya, `SetSheetRow` untuk judul (1 sel lalu merge), subjudul, header, data; auto width hitung rune via `utf8.RuneCountInString`.

- [ ] **Step 5: Jalankan test sampai lulus**

Run: `go test ./internal/modules/schedule -run 'TestParseImport|TestFindHeaderRow|TestBuildReportFileLayout|TestPreviewFileToken|TestFormatReportTimestamp' -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/schedule/io_util.go internal/modules/schedule/io_util_test.go
git commit -m "feat(schedule): tambah helper export/import xlsx"
```

---

### Task 2: Export & template Pola Kerja (`workpattern_export.go`)

**Files:**
- Create: `internal/modules/schedule/workpattern_export.go`
- Test: `internal/modules/schedule/workpattern_export_test.go`

**Interfaces:**
- Consumes: `io_util.go` (Task 1).
- Produces:
  - `var wpMasterHeaders = []string{"KODE POLA","NAMA POLA","TIPE KARYAWAN","HARI KERJA/MINGGU","TIPE SABTU","TANGGAL CUT-OFF","JAM KERJA/HARI","JAM 1/2 HARI","ISTIRAHAT KERJA","ISTIRAHAT 1/2 HARI","LEMBUR MINGGU","SETENGAH HARI SEMUA","STATUS","DESKRIPSI"}`
  - `var wpDetailHeaders = []string{"KODE POLA","NAMA POLA","NAMA SIKLUS","HARI KE","NAMA HARI","TIPE HARI","KODE SHIFT","NAMA SHIFT"}`
  - `type workPatternExportRow struct { ID int64; Code, Name string; Description, EmployeeType *string; CutOffDate *int64; SunOvertime bool; WorkDay int64; SatType string; IsHalfDayAll bool; WorkDayHours, HalfDayHours, WdRestHours, HdRestHours int64; IsActive bool }`
  - `type workPatternDetailExportRow struct { PatternID int64; PatternCode, PatternName string; CycleName *string; DayNumber int64; DayType string; DateLabel, ShiftCode, ShiftName *string }`
  - `func loadWorkPatternExportData(db *gorm.DB) ([]workPatternExportRow, []workPatternDetailExportRow, error)`
  - `func buildWorkPatternReportSheets(patterns []workPatternExportRow, details []workPatternDetailExportRow, template bool) []reportSheet`
  - Handlers: `(h *handler) exportWorkPatterns(w,r)`, `(h *handler) workPatternImportTemplate(w,r)`.

Aturan builder:
- Subtitle export: `"Diekspor: " + formatReportTimestamp(time.Now()) + fmt.Sprintf(" · %d pola · %d hari siklus", len(patterns), len(details))`; template: `"Isi data mulai baris 5. Jangan ubah baris header. Simpan sebagai .xlsx."`.
- Judul export `"LAPORAN POLA KERJA"` / `"LAPORAN DETAIL SIKLUS POLA KERJA"`; template `"TEMPLATE IMPORT POLA KERJA"` / `"TEMPLATE IMPORT DETAIL SIKLUS"`.
- Nilai sel sesuai spec §4.2: `TIPE KARYAWAN` = `stringOrEmpty(EmployeeType)`; `TIPE SABTU` = `satTypeLabel(SatType)`; `TANGGAL CUT-OFF` = nilai atau `""`; boolean = `boolYaTidak`; STATUS = `statusLabel`; `DESKRIPSI` = kosong bila nil; detail `NAMA SIKLUS` kosong bila nil; `TIPE HARI` = `dayTypeLabel`; `KODE SHIFT`/`NAMA SHIFT` kosong bila nil.
- Urutan detail: query `ORDER BY d.work_pattern_id, d.id`, lalu di Go kelompokkan per pola mengikuti kemunculan pertama `(patternID, cycleName)` dan urutkan hari `day_number` naik (tie `id`). Pattern urut `id`.
- Query master: `SELECT id, code, name, description, employee_type, cut_off_date, sun_overtime, work_day, sat_type, is_half_day_all, work_day_hours, half_day_hours, wd_rest_hours, hd_rest_hours, is_active FROM sch_work_patterns WHERE deleted_at IS NULL ORDER BY id`. Query detail join `sch_work_patterns p ON p.id=d.work_pattern_id AND p.deleted_at IS NULL LEFT JOIN sch_shifts s ON s.id=d.shift_id`.
- Handler export: `writeReportXLSX(w, "pola-kerja-"+time.Now().Format("20060102-150405")+".xlsx", sheets)`; error → 500 `"Gagal menyusun ekspor."`. Template filename `template-import-pola-kerja.xlsx`; error → 500 `"Gagal menyusun template."`.

- [ ] **Step 1: Tulis test gagal `workpattern_export_test.go`**
  - `TestWorkPatternReportSheetsContent`: 2 pola (satu nullable `EmployeeType=nil`, `CutOffDate=nil`, `Description=nil`; sat_type `half`; active false) + detail 2 grup (grup B muncul pertama dengan 2 hari, grup A 1 hari; `CycleName=nil`, shift code terisi; `DateLabel=nil`). Assert: nama sheet, header = `wpMasterHeaders`/`wpDetailHeaders`, baris pertama data tepat (`""` untuk null, `"Setengah Hari"`, `"Tidak"`, `"Nonaktif"`, `"½ Hari"`), urutan detail grup B sebelum A dan hari urut `day_number`.
  - `TestWorkPatternReportSheetsTemplate`: patterns nil, template true → title prefix `"TEMPLATE IMPORT"`, header ada, `len(Rows)==0`.

- [ ] **Step 2: Jalankan test → FAIL**

Run: `go test ./internal/modules/schedule -run 'TestWorkPatternReportSheets' -v`

- [ ] **Step 3: Implementasi `workpattern_export.go`** (loader queries, builder, kedua handler).

- [ ] **Step 4: Jalankan test → PASS** (`go test ./internal/modules/schedule -run 'TestWorkPatternReportSheets' -v`), lalu `go build ./internal/modules/schedule`.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/schedule/workpattern_export.go internal/modules/schedule/workpattern_export_test.go
git commit -m "feat(schedule): tambah export dan template pola kerja"
```

---

### Task 3: Import Pola Kerja (`workpattern_import.go`)

**Files:**
- Create: `internal/modules/schedule/workpattern_import.go`
- Test: `internal/modules/schedule/workpattern_import_test.go`

**Interfaces:**
- Consumes: `io_util.go` (Task 1), `wpMasterHeaders`/`wpDetailHeaders`/`buildWorkPatternReportSheets` (Task 2).
- Produces:
  - `type wpMasterInput struct { Code, Name string; Description, EmployeeType *string; CutOffDate *int64; SunOvertime bool; WorkDay int64; SatType string; IsHalfDayAll bool; WorkDayHours, HalfDayHours, WdRestHours, HdRestHours int64; IsActive bool }`
  - `type wpDetailInput struct { Name *string; CycleDay, DayNumber int64; DayType string; ShiftID *int64; DateLabel *string }`
  - `type wpPatternPlan struct { Input wpMasterInput; ExistingID int64; ReplaceDetails bool; Details []wpDetailInput }`
  - `type workPatternImportRow struct { Row int `json:"row"`; Kode, Nama, Tipe string `json:"kode","nama","tipe"`; WorkDay int64 `json:"work_day"`; SatType string `json:"sat_type"`; CutOffDate *int64 `json:"cut_off_date"`; Status, Action string `json:"status","action"`; Messages []string `json:"messages"` }`
  - `type workPatternImportDetailRow struct { Row int `json:"row"`; KodePola, NamaSiklus string `json:"kode_pola","nama_siklus"`; HariKe int64 `json:"hari_ke"`; NamaHari, TipeHari, KodeShift string `json:"nama_hari","tipe_hari","kode_shift"`; Status string `json:"status"`; Messages []string `json:"messages"` }`
  - `type wpLookup interface { PatternIDByCode(code string) (int64, bool); ShiftIDByCode(code string) (int64, bool); WorkPatternTypeKnown(code string) bool }`
  - `func newDBWPLookup(db *gorm.DB) *dbWPLookup` (implementasi query DB; `WorkPatternTypeKnown` true bila `COUNT(*)` tipe non-deleted == 0 atau kode ada; cache per kode di map).
  - `type workPatternImportAnalysis struct { HeaderError string; Rows []workPatternImportRow; DetailRows []workPatternImportDetailRow; Plans []wpPatternPlan; Summary httpx.H }`
  - `func analyseWorkPatternImport(sheets []ioSheet, lookups wpLookup) *workPatternImportAnalysis`
  - `func applyWorkPatternPlans(db *gorm.DB, plans []wpPatternPlan, actorID int64) (createdPatterns, updatedPatterns, detailRows int, err error)`
  - Handlers: `workPatternImportPreview`, `workPatternImportStore`.

Detail aturan analisis (spec §5.1–§5.3):
- Sheet wajib: `findSheet(sheets, "Pola Kerja")` dan `findSheet(sheets, "Detail Siklus")`; hilang atau `findHeaderRow` gagal → `HeaderError` berisi `"Sheet <nama> tidak ditemukan."` / `"Sheet <nama> tidak memiliki baris header lengkap. Kolom wajib: <daftar>."`.
- Master: baca semua baris non-blank mulai `headerIdx+1`; pass pertama hitung kemunculan `toLower(trim(code))`; duplikat → semua baris kode tsb `gagal` pesan `"KODE POLA <code> duplikat di dalam berkas."`.
- Default/parse master: kosong → default §Global Constraints; non-kosong divalidasi rentang (`work_day` 1–7, `cut_off_date` 1–31, jam 1–24/0–24/0–12/0–12); `sat_type` via `parseImportSatType` dan bila kosong `off`; bool via `parseImportBool` dengan default; `employee_type` trim kosong → nil, non-kosong → pointer; bila `!lookups.WorkPatternTypeKnown(*EmployeeType)` append `"Tipe karyawan " + v + " belum terdaftar."` ke `Messages` tanpa gagal. `Action`: lookup `PatternIDByCode(code)` → `perbarui` / `buat`; `ExistingID` disimpan untuk plan.
- Detail: map baris master berdasarkan `toLower(trim(code))`; `KODE POLA` kosong atau tidak ada di map → gagal (`"Kode pola X tidak ada di sheet Pola Kerja."`); `NAMA SIKLUS` kosong → `Name=nil`, grup kunci pakai `""`, non-kosong → trim pointer + kunci string; `HARI KE` wajib int > 0, duplikat per `(patternKey, groupKey)` gagal; `TIPE HARI` kosong → `work_day`, selain valid via `parseImportDayType`; `KODE SHIFT` kosong → nil, tetapi `work_day`/`half_day` wajib shift (`"Kode shift wajib diisi untuk tipe hari kerja."`); non-kosong → `ShiftIDByCode`, tidak ketemu → `"Kode shift X tidak ditemukan. Import data shift terlebih dahulu."`; `NAMA HARI` kosong → nil.
- Propagasi per pola: bila baris master pola `gagal`, semua detail pola itu `gagal` dengan tambahan `"Pola kerja induk gagal sehingga detail tidak disimpan."`. Bila ada detail gagal untuk pola yang masternya valid: semua detail pola itu (yang belum gagal) dijadikan `gagal` + pesan yang sama, dan baris master diubah `gagal` + `fmt.Sprintf("%d detail siklus gagal sehingga pola tidak disimpan.", nFailed)`. Pola siap → `wpPatternPlan{Input, ExistingID, ReplaceDetails: len(detailRowsForPattern)>0, Details}`; detail diplan urut kemunculan grup, hari urut `day_number`; `CycleDay` tiap detail = jumlah hari grup.
- `Summary`: `total` (baris master), `siap`, `gagal` master, `baru` (action buat & siap), `diperbarui` (action perbarui & siap), `detail_total`, `detail_siap`, `detail_gagal` — dihitung setelah semua status final.
- `applyWorkPatternPlans`: untuk tiap plan: `ExistingID==0` → INSERT map (`uuid4()`, `created_by`/`updated_by` actor bila >0, `created_at`/`updated_at` `gorm.Expr("NOW()")`, semua field `Input`) lalu ambil id via uuid; `ExistingID>0` → UPDATE semua field `Input` + `updated_at=NOW()` (+ `updated_by` bila actor>0) `WHERE id = ExistingID` (jangan sentuh `code`, `uuid`, `created_by`, `synced_at`). Bila `ReplaceDetails`: `DELETE FROM sch_work_pattern_details WHERE work_pattern_id = ?`, lalu INSERT tiap `Details`: `uuid`, `work_pattern_id`, `name` (`*string`/nil), `cycle_day`, `day_number`, `day_type`, `shift_id`, `is_workday = dayType=="work_day"`, `is_half_day = dayType=="half_day"`, `date_label`, `created_at`/`updated_at` NOW(); hitung `detailRows`.
- Handler preview: `readUploadedXLSX`; error → `httpx.Validation(w, {"file": {errMsg}})`. `readXLSXSheets`; error → 422 `"Berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak."`. `analyseWorkPatternImport(sheets, newDBWPLookup(h.deps.DB))`; `HeaderError != ""` → `httpx.Err(w, 422, HeaderError)`. Simpan file via `savePreviewFile(user.ID, "wp", filename, data)` (user dari `auth.UserFrom`; bila nil 401 `"Unauthenticated."`); respons `httpx.Data(w, httpx.H{"token": token, "file": httpx.H{"name": filename, "size": len(data)}, "summary": a.Summary, "rows": a.Rows, "detail_rows": a.DetailRows})`.
- Handler store: `readJSON(r)`, token string wajib; `loadPreviewRecord` gagal → `httpx.Err(w, http.StatusGone, "Pratinjau sudah kedaluwarsa atau bukan milik Anda. Unggah ulang berkasnya.")`; `readPreviewFile` gagal → 410 sama; `readXLSXSheets`/`analyse` ulang; transaksi `applyWorkPatternPlans`; error → 500 `"Gagal menyimpan import pola kerja."`; `dropPreviewRecord`; `failed` dari `Rows` berstatus `gagal` (`{row, kode, errors}`); `message = fmt.Sprintf("%d pola diimpor.", siap)` + `" %d pola baru dibuat."` + `" %d detail siklus ditulis."` + `" %d baris gagal."` (opsional bagian sesuai angka >0); respons `httpx.JSON(200, H{"message": message, "data": H{"saved": siap, "created_patterns": ..., "updated_patterns": ..., "updated_details": ..., "failed": failed}})`.

- [ ] **Step 1: Tulis test gagal `workpattern_import_test.go`** (fake lookup map; buat helper `wpSheets(patterns, details [][]string) []ioSheet` dengan judul+header baris 4)
  - `TestAnalyseWorkPatternImportRoundTripFromExport`: susun 2 pola + detail lengkap (termasuk pola dengan `EmployeeType=nil`, `CutOffDate=nil`, detail `CycleName=nil`/`DateLabel=nil`, shift `day_off` yang punya shift) → `buildWorkPatternReportSheets` → konversi `reportSheet.Rows` `[]any` ke `[][]string` → `ioSheet` → analyse dengan fake lookup (pattern existing satu, shift ada) → assert semua siap, plan field sama persis dengan input (NULL tetap nil), `CycleDay`, action `buat`/`perbarui`, summary.
  - `TestAnalyseWorkPatternImportDuplicateCodes`: dua baris kode sama beda huruf/spasi → keduanya gagal; tidak ada plan.
  - `TestAnalyseWorkPatternImportMissingShiftAndParentPropagation`: detail work_day dengan KODE SHIFT tak ada → detail gagal, master ikut gagal + pesan jumlah detail, `len(Plans)==0`, semua detail pola gagal.
  - `TestAnalyseWorkPatternImportDefaultsAndNullable`: sel kosong pada kolom NOT NULL → default DB di plan; `employee_type` kosong → nil tanpa catatan; tipe tak terdaftar → siap + catatan di `Messages`.
  - `TestAnalyseWorkPatternImportHeaderRules`: tanpa sheet Detail Siklus → `HeaderError`; header kurang → `HeaderError`; Detail Siklus header-only → plan `ReplaceDetails=false`; baris kosong di bawah data diabaikan; detail dengan pola tidak ada di sheet master → gagal.
  - `TestAnalyseWorkPatternImportRequiresShiftForWorkdayAndBlankDayTypeDefault`: `TIPE HARI` kosong → `work_day`; work_day tanpa KODE SHIFT gagal.

- [ ] **Step 2: Jalankan test → FAIL**

Run: `go test ./internal/modules/schedule -run 'TestAnalyseWorkPatternImport' -v`

- [ ] **Step 3: Implementasi `workpattern_import.go`** sesuai aturan di atas. (Import `auth`, `gorm`, `httpx`, `encoding/json`? JSON body via `readJSON`.)

- [ ] **Step 4: Jalankan test → PASS** (`go test ./internal/modules/schedule -run 'TestAnalyseWorkPatternImport' -v`), lalu `go build ./internal/modules/schedule`.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/schedule/workpattern_import.go internal/modules/schedule/workpattern_import_test.go
git commit -m "feat(schedule): tambah import pola kerja dengan pratinjau"
```

---

### Task 4: Export & template Shift (`shift_export.go`)

**Files:**
- Create: `internal/modules/schedule/shift_export.go`
- Test: `internal/modules/schedule/shift_export_test.go`

**Interfaces:**
- Consumes: `io_util.go` (Task 1).
- Produces:
  - `var shiftHeaders = []string{"KODE SHIFT","NAMA SHIFT","KODE POLA","KODE EKSTERNAL","JAM MULAI","JAM SELESAI","OPSI CHECK-IN","CHECK-IN MULAI","CHECK-IN SELESAI","CHECK-OUT MULAI","CHECK-OUT SELESAI","LEWAT TENGAH MALAM","CHECK-OUT OVERNIGHT MULAI","CHECK-OUT OVERNIGHT SELESAI","TOLERANSI (MENIT)","MIN JAM KERJA","BISA LEMBUR","PUNYA MODIFIER","SHIFT SABTU","SHIFT LIBUR","STATUS","WARNA","SLOT SPESIAL","JAM SPESIAL MULAI","JAM SPESIAL SELESAI"}`
  - `type shiftExportRow struct { ID int64; Code, Name string; PatternCode sql.NullString; ExternalCode, WorkHourStart, WorkHourEnd, ShiftCheckinOptions sql.NullString; CheckInStart, CheckInEnd, CheckOutStart, CheckOutEnd sql.NullString; IsOvernight bool; CheckOutOvernightStart, CheckOutOvernightEnd sql.NullString; ToleranceMinutes int64; MinWorkHours sql.NullInt64; HasOvertime, HasModifier, IsWeekend, IsDayoff, IsActive bool; Metadata sql.NullString }`
  - `type shiftExportMeta struct { Color string; IsSpecial bool; SpecialStart, SpecialEnd string }`
  - `func parseShiftExportMeta(raw sql.NullString) shiftExportMeta` — unmarshal JSON object `map[string]any`; abaikan error → meta kosong; `color` string; `is_special` via bool/string/angka; `special_hour_start/end` string.
  - `func loadShiftExportData(db *gorm.DB) ([]shiftExportRow, error)` — query `SELECT s.*, p.code AS pattern_code FROM sch_shifts s LEFT JOIN sch_work_patterns p ON p.id = s.work_pattern_id AND p.deleted_at IS NULL WHERE s.deleted_at IS NULL ORDER BY s.id` (tulis kolom eksplisit).
  - `func buildShiftReportSheets(rows []shiftExportRow, template bool) []reportSheet`
  - Handlers: `exportShifts`, `shiftImportTemplate`.

Aturan builder: judul `"LAPORAN SHIFT KERJA"` / `"TEMPLATE IMPORT SHIFT KERJA"`; subtitle export `"Diekspor: <formatReportTimestamp> · N shift"` / template teks petunjuk sama Task 2; nilai waktu via `formatDBTime`; `MIN JAM KERJA` kosong bila null; `STATUS` `statusLabel`; `WARNA`/`SLOT SPESIAL`/`JAM SPESIAL MULAI`/`JAM SPESIAL SELESAI` dari `parseShiftExportMeta`; boolean lain `boolYaTidak`. Filename export `shift-<ts>.xlsx`, template `template-import-shift.xlsx`; pesan error 500 `"Gagal menyusun ekspor."` / `"Gagal menyusun template."`.

- [ ] **Step 1: Tulis test gagal `shift_export_test.go`**
  - `TestParseShiftExportMeta`: JSON berisi color, is_special true, special hours, key asing → field benar; null/`""`/JSON rusak → zero value.
  - `TestShiftReportSheetsContent`: 2 baris (satu lengkap dengan pattern code, metadata color + special; satu semua nullable null, min_work_hours null, metadata null, is_active false); assert header = `shiftHeaders`, nilai kolom (`"08:00:00"`, `"Ya"`, `"Tidak"`, `"Nonaktif"`, `""` untuk null, `"#3b82f6"`, jam spesial); template → rows kosong, judul `"TEMPLATE IMPORT SHIFT KERJA"`.

- [ ] **Step 2: Jalankan test → FAIL** (`go test ./internal/modules/schedule -run 'TestParseShiftExportMeta|TestShiftReportSheets' -v`)

- [ ] **Step 3: Implementasi `shift_export.go`.**

- [ ] **Step 4: Jalankan test → PASS** + `go build ./internal/modules/schedule`.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/schedule/shift_export.go internal/modules/schedule/shift_export_test.go
git commit -m "feat(schedule): tambah export dan template shift"
```

---

### Task 5: Import Shift (`shift_import.go`)

**Files:**
- Create: `internal/modules/schedule/shift_import.go`
- Test: `internal/modules/schedule/shift_import_test.go`

**Interfaces:**
- Consumes: `io_util.go` (Task 1), `shiftHeaders`/`buildShiftReportSheets`/`shiftExportRow` (Task 4).
- Produces:
  - `type shiftInput struct { Code, Name string; PatternID *int64; ExternalCode, WorkHourStart, WorkHourEnd, ShiftCheckinOptions *string; CheckInStart, CheckInEnd, CheckOutStart, CheckOutEnd *string; IsOvernight bool; CheckOutOvernightStart, CheckOutOvernightEnd *string; ToleranceMinutes int64; MinWorkHours *int64; HasOvertime, HasModifier, IsWeekend, IsDayoff, IsActive bool; Metadata *string }`
  - `type shiftPlan struct { Input shiftInput; ExistingID int64 }`
  - `type shiftImportRow struct { Row int `json:"row"`; Kode, Nama, KodePola, ExternalCode, JamMulai, JamSelesai, Status, Action string `json:"kode","nama","kode_pola","external_code","jam_mulai","jam_selesai","status","action"`; Messages []string `json:"messages"` }`
  - `type shiftLookup interface { ShiftByCode(code string) (id int64, metadata map[string]any, ok bool); PatternIDByCode(code string) (int64, bool) }`
  - `func newDBShiftLookup(db *gorm.DB) *dbShiftLookup` — `ShiftByCode` query `SELECT id, metadata FROM sch_shifts WHERE code = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`; decode metadata object via `map[string]any` (null/kosong → nil); `PatternIDByCode` query sch_work_patterns.
  - `func buildShiftMetadata(existing map[string]any, in shiftInput, isSpecial bool, specialStart, specialEnd string) *string` — aturan metadata global + spec §4.3; hasil map kosong → nil; marshal JSON compact; jangan hapus/ubah map `existing` milik pemanggil.
  - `type shiftImportAnalysis struct { HeaderError string; Rows []shiftImportRow; Plans []shiftPlan; Summary httpx.H }`
  - `func analyseShiftImport(sheets []ioSheet, lookups shiftLookup) *shiftImportAnalysis`
  - `func applyShiftPlans(db *gorm.DB, plans []shiftPlan, actorID int64) (created, updated int, err error)`
  - Handlers: `shiftImportPreview`, `shiftImportStore`.

Aturan analisis (spec §5.1a, §5.2, §5.4):
- Sheet `Shift` dicari `findSheet`; hilang/header kurang → `HeaderError` format sama Task 3 memakai `shiftHeaders`.
- Baca semua baris non-blank; duplikat kunci `toLower(trim(code))` → semua baris kode tsb gagal.
- Validasi: KODE SHIFT & NAMA SHIFT wajib. KODE POLA kosong → `PatternID=nil`; terisi → `lookups.PatternIDByCode`, gagal `"Kode pola X tidak ditemukan. Import pola kerja terlebih dahulu."`. Semua kolom jam (JAM MULAI/SELESAI/CHECK-IN/CHECK-OUT/OVERNIGHT/SPESIAL) di-parse `parseImportTime`; non-kosong invalid → pesan gagal per kolom (`"Format JAM MULAI tidak valid."` dst); kosong → nil. `TOLERANSI (MENIT)` kosong → 0; non-kosong int ≥ 0. `MIN JAM KERJA` kosong → nil; non-kosong int ≥ 0. Semua boolean via `parseImportBool` default false kecuali STATUS default true. String opsional kosong → nil pointer, non-kosong → pointer trim. `WARNA` kosong → `""`; `SLOT SPESIAL` bool default false. Aksi: `ShiftByCode` → `perbarui`/`ExistingID=id`, metadata lama dipakai untuk `buildShiftMetadata`; tidak ada → `buat`, existing nil. Bangun `shiftInput.Metadata` hanya untuk baris tanpa error (atau selalu, tidak dipakai saat gagal). `JamMulai`/`JamSelesai` di row JSON = hasil normalisasi atau `""`; `KodePola` = kode pola input; `ExternalCode` input.
- Plans hanya baris `siap`. Summary keys `total/siap/gagal/baru/diperbarui`.
- `applyShiftPlans`: INSERT semua kolom shift (spec §3/§5.4) + `uuid4()`, `created_at/updated_at NOW()`, `created_by/updated_by` actor bila >0; UPDATE semua kolom field + `metadata` + `updated_at`, `updated_by` bila actor>0, `WHERE id=ExistingID` — jangan ubah `code`, `uuid`, `created_by`, `synced_at`.
- Handler preview/store sama persis pola Task 3 dengan pesan: upload error via `httpx.Validation`; baca gagal 422 `"Berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak."`; `HeaderError` → 422; user nil → 401 `"Unauthenticated."`; token file prefix `"sh"`; prefix error arsip `"Gagal menyimpan import shift."`; 410 pakai pesan kedaluwarsa sama; simpan sukses → `dropPreviewRecord`; `failed` dari rows gagal `{row, kode, errors}`; message `fmt.Sprintf("%d shift diimpor.", siap)` + `" %d shift baru dibuat."` + `" %d baris gagal."` (bagian >0); data `{saved, created, updated, failed}`.

- [ ] **Step 1: Tulis test gagal `shift_import_test.go`** (fake lookup map; helper `shSheets(data [][]string) []ioSheet` dengan judul+header kode kolom sesuai `shiftHeaders`; baris dibangun map header→nilai agar tidak salah posisi)
  - `TestAnalyseShiftImportRoundTripFromExport`: 2 shift lengkap (`shiftExportRow` → `buildShiftReportSheets` → konversi ke `[][]string` → `ioSheet`), satu nullable semua kosong + metadata special legacy `is_special=true` dengan `has_modifier=false` dan key asing `{"legacy":"x"}`; fake lookup shift existing memuat metadata lama itu, pola ada; assert siap, action, plan fields, metadata hasil memuat `legacy`, `is_special`, jam spesial, menghapus key terkelola lama yang diganti, nil untuk kolom kosong.
  - `TestBuildShiftMetadataRules`: (a) create tanpa metadata → nil; (b) color only → `{"color":...}`; (c) has_modifier true → 6 key + color; (d) update existing `{"color":"#old","work_hour_start":"x","legacy":1,"is_special":true}` dengan modifier false & slot false → `legacy` tetap, color dihapus, work_hour_start/is_special/special dihapus; (e) modifier false + slot true → is_special & jam spesial disimpan.
  - `TestAnalyseShiftImportDuplicateAndMissingPattern`: kode duplikat case/space → gagal semua; KODE POLA tak ada → gagal pesan contains `"Import pola kerja terlebih dahulu."`; jam invalid (`"25:99"`) → gagal; tidak membuat plan.
  - `TestAnalyseShiftImportDefaultsAndNullable`: sel kosong → tolerance 0, min_work_hours nil, boolean false, is_active true, nullable nil; header kurang → HeaderError; sheet `Shift` hilang → HeaderError; baris kosong diabaikan.
  - `TestAnalyseShiftImportTimeSerial`: sel JAM MULAI berisi `"0.3333333333"` → plan WorkHourStart `"08:00:00"`, row JamMulai `"08:00:00"`.

- [ ] **Step 2: Jalankan test → FAIL** (`go test ./internal/modules/schedule -run 'TestAnalyseShiftImport|TestBuildShiftMetadataRules' -v`)

- [ ] **Step 3: Implementasi `shift_import.go`.**

- [ ] **Step 4: Jalankan test → PASS** + `go build ./internal/modules/schedule`.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/schedule/shift_import.go internal/modules/schedule/shift_import_test.go
git commit -m "feat(schedule): tambah import shift dengan pratinjau"
```

---

### Task 6: Route backend + UI tombol & modal

**Files:**
- Modify: `internal/modules/schedule/module.go`, `internal/modules/schedule/module_route_test.go`
- Create: `web/src/Pages/Admin/Schedule/WorkPatterns/Components/WorkPatternImportModal.vue`
- Create: `web/src/Pages/Admin/Schedule/Shifts/Components/ShiftImportModal.vue`
- Modify: `web/src/Pages/Admin/Schedule/WorkPatterns/Index.vue`
- Modify: `web/src/Pages/Admin/Schedule/Shifts/Index.vue`

**Interfaces:**
- Consumes: handler names Task 2–5.
- Produces: UI route tombol & modal yang memanggil endpoint di spec §3.

Langkah backend:
1. `module.go` di grup Pola Kerja (sebelum route `{id}`): daftarkan
   - `sr.With(auth.RequireView("work_patterns")).Get("/work-patterns/export", h.exportWorkPatterns)`
   - `sr.With(auth.RequireView("work_patterns")).Get("/work-patterns/import/template", h.workPatternImportTemplate)`
   - `sr.With(auth.RequireCreate("work_patterns")).Post("/work-patterns/import/preview", h.workPatternImportPreview)`
   - `sr.With(auth.RequireCreate("work_patterns")).Post("/work-patterns/import", h.workPatternImportStore)`
   Di grup Shift:
   - `GET /shifts/export` (RequireView shifts), `GET /shifts/import/template` (RequireView shifts), `POST /shifts/import/preview` (RequireCreate shifts), `POST /shifts/import` (RequireCreate shifts).
2. `module_route_test.go` tambahkan 8 string route baru ke `want` sesuai path di atas.

Langkah frontend (ikuti pola `GroupingImportModal.vue` & `Grouping/Index.vue`):
1. `WorkPatterns/Index.vue`:
   - State: `isImportOpen = ref(false)`, `isExporting = ref(false)`; import modal component.
   - Toolbar `div.ui-toolbar`: tombol **Import** `v-if="canCreatePattern"` variant secondary ikon `bx bx-upload`, disabled saat `isExporting`? cukup buka modal; tombol **Export** variant secondary `:loading="isExporting"` ikon `bx bx-download`; posisi sebelum "Tambah Pola".
   - `exportWorkPatterns()`: `fetch('/api/schedule/work-patterns/export', { headers: { Authorization: 'Bearer ' + localStorage.getItem('token') } })`; cek `res.ok`, blob → link download nama dari `Content-Disposition` fallback `pola-kerja.xlsx`, revoke URL; error → `notificationStore.addNotification('Gagal export pola kerja', 'error')`; finally false.
   - `<WorkPatternImportModal :show="isImportOpen" @close="isImportOpen = false" @imported="fetchWorkPatterns" />`.
2. `WorkPatternImportModal.vue` (script setup; props `show`; emits `close`, `imported`; `useApi().post`, `useNotificationStore`, `BaseModal size="lg"`, `BaseButton`):
   - Penjelasan: `Format 2 sheet: Pola Kerja & Detail Siklus. Kode pola & kode shift dicocokkan dengan data yang ada.`; tombol **Unduh Template** fetch `/api/schedule/work-patterns/import/template` blob download fallback `template-import-pola-kerja.xlsx`.
   - Dropzone `.xlsx` maks 10 MB (input hidden accept `.xlsx`), file terpilih tampil nama+ukuran.
   - **Pratinjau**: FormData `file` → `post('/api/schedule/work-patterns/import/preview', formData)`; simpan `result = res.data`; notifikasi `${result.summary.total} baris pola dianalisa.`; error notification.
   - Ringkasan teks: Total, Siap, Gagal, Baru, Diperbarui, Detail siap, Detail gagal.
   - Dua tabel scroll (`max-h-60 overflow-auto border rounded`) kelas `ui-table text-xs`: tabel Pola Kerja kolom `Baris, Kode, Nama, Tipe, Hari/Minggu, Sabtu, Cut-off, Status/Aksi, Keterangan` (status badge danger bila `gagal`; label `Siap · Baru`/`Siap · Perbarui`/`Gagal`; keterangan `row.messages.join(' ')`); tabel Detail Siklus kolom `Baris, Kode Pola, Siklus, Hari Ke, Nama Hari, Tipe Hari, Kode Shift, Status, Keterangan`.
   - **Import**: aktif bila `result?.token && result.summary.siap > 0`; `post('/api/schedule/work-patterns/import', { token: result.token })`; notifikasi `res.message`; bila `res.data.failed?.length` warning `${n} baris gagal disimpan.`; emit `imported`, emit `close`.
3. `Shifts/Index.vue`:
   - Toolbar header kanan dibungkus `<div class="ui-toolbar">` berisi tombol **Import** (`v-if="canCreateShift"`, ikon `bx bx-upload`, buka `isImportOpen`), **Export** (`:loading="isExporting"`, ikon `bx bx-download`, `exportShifts`), dan tombol **Tambah Shift** yang ada.
   - `exportShifts()` fetch `/api/schedule/shifts/export` → blob fallback `shift.xlsx`, error `notificationStore.addNotification('Gagal export shift', 'error')`; tambahkan import `useNotificationStore`, `const notificationStore = useNotificationStore()` di `<script setup>`, dan `const isExporting = ref(false)`.
   - `<ShiftImportModal :show="isImportOpen" @close="isImportOpen = false" @imported="store.fetchShifts()" />`.
4. `ShiftImportModal.vue`: pola sama dengan WP modal: teks `Format 1 sheet: Shift. Kode pola dicocokkan dengan data pola kerja yang ada.`; template `/api/schedule/shifts/import/template` fallback `template-import-shift.xlsx`; endpoint `/api/schedule/shifts/import/preview` & `/api/schedule/shifts/import`; ringkasan Total/Siap/Gagal/Baru/Diperbarui; tabel kolom `Baris, Kode, Nama, Kode Pola, External, Jam Kerja, Status/Aksi, Keterangan` (Jam Kerja = `jam_mulai + ' - ' + jam_selesai` atau `—`); tombol & alur sama.

- [ ] **Step 1: Perbarui route + test**
  - Edit `module.go` & `module_route_test.go`; jalankan `go test ./internal/modules/schedule -run TestScheduleRouteMatrix -v` → PASS.
- [ ] **Step 2: Implementasi 4 file frontend** sesuai aturan di atas.
- [ ] **Step 3: Verifikasi build**
  - Run: `cd web && npm run build` → Expected: build sukses tanpa error.
  - Run: `go test ./internal/modules/schedule/...` → PASS.
- [ ] **Step 4: Commit**

```bash
git add internal/modules/schedule/module.go internal/modules/schedule/module_route_test.go web/src/Pages/Admin/Schedule/WorkPatterns/Index.vue web/src/Pages/Admin/Schedule/WorkPatterns/Components/WorkPatternImportModal.vue web/src/Pages/Admin/Schedule/Shifts/Index.vue web/src/Pages/Admin/Schedule/Shifts/Components/ShiftImportModal.vue
git commit -m "feat(schedule): pasang route dan UI export/import pola kerja dan shift"
```

---

### Task 7: Integration test DB + verifikasi akhir

**Files:**
- Create: `internal/modules/schedule/io_integration_test.go`

**Interfaces:**
- Consumes: semua interface Task 1–5 (`loadWorkPatternExportData`, `buildWorkPatternReportSheets`, `buildReportFile`, `readXLSXSheets`, `analyseWorkPatternImport`, `applyWorkPatternPlans`, `newDBWPLookup`, `loadShiftExportData`, `buildShiftReportSheets`, `analyseShiftImport`, `applyShiftPlans`, `newDBShiftLookup`).

Test gated `if os.Getenv("HRIS_REPORT_IT") != "1" { t.Skip(...) }` (pola `import_resolve_integration_test.go`; config.Load + db.Open):
- `TestWorkPatternExportImportRoundTripDB`: buat temp pattern + 2 grup detail + shift via SQL (`INSERT ...`, kode unik `IT-EXP-WP-<nano>`, `IT-EXP-SH-<nano>`; cleanup `DELETE` detail/pola/shift). Load export data → builder (export) → `buildReportFile` → tulis ke `bytes.Buffer` (`f.Write(&buf)`) → `readXLSXSheets(buf.Bytes())` → `analyseWorkPatternImport(..., newDBWPLookup(gdb))` → assert siap & action `perbarui`, `len(Plans)==1`, `ReplaceDetails` true, jumlah details sama → tx `applyWorkPatternPlans(gdb, Plans, 0)` → query ulang kolom master + detail (name, cycle_day, day_number, day_type, shift_id, date_label) → assert sama dengan sebelum (termasuk `uuid` pola tidak berubah, `uuid` detail boleh baru).
- `TestShiftExportImportRoundTripDB`: buat temp shift dengan metadata `{"color":"#123456","legacy":"keep","is_special":true,"special_hour_start":"09:00:00","special_hour_end":"12:00:00"}` dan `has_modifier=0`, plus pola temp atau `work_pattern_id NULL`; cleanup. Load → builder → workbook → sheets → `analyseShiftImport(..., newDBShiftLookup(gdb))` → siap action `perbarui`, plan metadata memuat `legacy` & `is_special`, warna `#123456` → tx apply → query ulang semua field + metadata → assert sama nilai semula (metadata key terkelola konsisten), `uuid`/`code` tetap.

- [ ] **Step 1: Tulis `io_integration_test.go`** sesuai skenario di atas.
- [ ] **Step 2: Jalankan test unit & build tanpa DB**
  - `go test ./internal/modules/schedule/...` → PASS (integrasi skip tanpa env).
  - `go build ./...` → sukses.
  - `cd web && npm run build` → sukses.
- [ ] **Step 3: Jalankan integration test terhadap DB dev**
  - `HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run 'TestWorkPatternExportImportRoundTripDB|TestShiftExportImportRoundTripDB' -v` (di Windows PowerShell set `$env:HRIS_REPORT_IT='1'; go test ...`) → PASS; pastikan data temp ter-cleanup.
- [ ] **Step 4: Jalankan seluruh test paket terkait**
  - `go test ./internal/modules/schedule/... ./internal/modules/attendance/... ./internal/modules/settings/...` → tidak ada regresi.
- [ ] **Step 5: Commit**

```bash
git add internal/modules/schedule/io_integration_test.go
git commit -m "test(schedule): tambah uji round-trip import export pola kerja dan shift"
```

---

## Catatan Eksekusi

- Sebelum mulai, baca spec `docs/superpowers/specs/2026-12-17-pola-kerja-shift-export-import-design.md`; bila ada detail sel yang tidak disebut plan, ikuti spec.
- Gunakan tool Edit/Write untuk file; `git add` hanya path yang disebut tiap task (ada perubahan `.gitignore` user yang harus dibiarkan unstaged).
- Verifikasi akhir: hasil `go test`, `go build`, dan `npm run build` harus dilaporkan apa adanya; jangan klaim selesai tanpa output lulus.
