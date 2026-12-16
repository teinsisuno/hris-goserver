# Perbaikan Roster (Dedup + Unique Index), Export Excel Jadwal, dan Resolver Import Sabtu — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Memperbaiki override shift manual roster yang tidak tersimpan, mengekspor jadwal ke Excel format matriks yang bisa di-import ulang, dan menghapus fallback resolusi shift Sabtu yang salah.

**Architecture:** Enam bagian berurutan: (1) skrip SQL dedup + unique index, (2) hardening `upsertRosterRow` + preflight startup, (3) perbaikan `resolveImportShift`, (4) endpoint + builder Excel export, (5) guard importer untuk baris cuti/izin, (6) tombol Export Excel di halaman roster.

**Tech Stack:** Go 1.27, chi, gorm, `github.com/xuri/excelize/v2` (sudah ada), MySQL 8, Vue 3 + Vite.

**Spec:** `docs/superpowers/specs/2026-12-15-roster-dedupe-export-resolver-design.md`

## Global Constraints

- Tidak ada dependency baru; `excelize/v2` sudah di `go.mod`.
- Jangan `git commit`/`git push` kecuali diminta pengguna.
- Unique index bernama `sch_employee_shift_rosters_unique (employee_id, date)`.
- Skrip SQL harus aman dijalankan ulang; backup duplikat dibuat sebelum DELETE; dedup memakai hard delete (baris soft-deleted tetap bentrok dengan unique index).
- Dedup mempertahankan baris aktif terbaru: urut `(deleted_at IS NULL) DESC, id DESC`, ambil baris pertama per `(employee_id, date)`.
- Export xlsx mengikuti `data-sample/Jadwal September 2026.xlsx`: baris 1 judul (`strings.ToUpper(period.Name)`), baris 2 header `NIP | NAMA LENGKAP | WP | <nomor tanggal periode berurutan>`, data mulai baris 3.
- Sel export: shift normal = `external_code` apa adanya (`M` tetap `M`, `L` tetap `L`); cuti/izin (`is_leave`/`is_permit`) = `external_code` hari terdekat sebelum/sesudahnya yang barisnya bukan cuti/izin, tidak kosong, dan bukan `M`/`L`; jarak sama → hari sebelum; tidak ada kandidat → sel kosong; tidak ada baris roster → sel kosong.
- Importer: sel yang baris lamanya `is_leave`/`is_permit` dilewati; sel kosong tetap dilewati.
- Resolver: urutan cocok Sabtu: weekend+WP+kode → WP+kode → global (`work_pattern_id IS NULL`)+kode → `code=kode` → `nil`; tidak ada fallback "weekend shift pertama".
- Semua query shift memfilter `deleted_at IS NULL`; multi-kandidat tetap `ORDER BY id LIMIT 1`.
- Test integrasi memakai env `HRIS_REPORT_IT=1` (konvensi `internal/modules/schedule/read_service_integration_test.go`); test murni tidak butuh DB.
- `web/node_modules` sudah ada; verifikasi frontend dengan `cd web && npm run build`.

## Review Focus

1. **Sabtu + shift cocok belum `is_weekend=1` + ada weekend shift lain** → resolver harus memilih shift yang cocok (fallback lama memilih yang lain). Test di Task 3.
2. **Sel cuti/izin yang tetangganya `M`, `L`, cuti/izin, atau berjarak sama** → aturan tetangga export harus benar. Test di Task 4.
3. **Import file yang menyentuh baris cuti/izin** → baris cuti/izin (termasuk `leave_id` dan kode cuti) tidak boleh berubah. Test di Task 5.
4. **Upsert dua kali untuk `(employee_id, date)` yang sama** → harus tetap satu baris, id sama, nilai terbaru. Test di Task 2.
5. **Karyawan tanpa `nip`** → kolom `NIP` export memakai `employee_code`. Test di Task 4.

---

### Task 1: Skrip SQL dedup + unique index dan penerapannya

**Files:**
- Create: `scripts/2026-12-15-roster-dedupe-unique.sql`

**Interfaces:**
- Consumes: tabel `sch_employee_shift_rosters`.
- Produces: tabel backup `sch_employee_shift_rosters_dup_backup_20261215`; unique index `sch_employee_shift_rosters_unique (employee_id, date)`; 0 duplikat per `(employee_id, date)`.

- [ ] **Step 1: Tulis skrip SQL**

Isi `scripts/2026-12-15-roster-dedupe-unique.sql`:

```sql
-- 2026-12-15: dedup roster per (employee_id, date) + unique index.
-- Idempoten; backup baris duplikat sebelum DELETE.

CREATE TABLE IF NOT EXISTS sch_employee_shift_rosters_dup_backup_20261215
  LIKE sch_employee_shift_rosters;

INSERT IGNORE INTO sch_employee_shift_rosters_dup_backup_20261215
SELECT r.*
FROM sch_employee_shift_rosters r
JOIN (
  SELECT employee_id, `date`
  FROM sch_employee_shift_rosters
  GROUP BY employee_id, `date`
  HAVING COUNT(*) > 1
) d ON d.employee_id = r.employee_id AND d.`date` = r.`date`;

DELETE r
FROM sch_employee_shift_rosters r
JOIN (
  SELECT id FROM (
    SELECT id,
           ROW_NUMBER() OVER (
             PARTITION BY employee_id, `date`
             ORDER BY (deleted_at IS NULL) DESC, id DESC
           ) AS rn
    FROM sch_employee_shift_rosters
  ) ranked
  WHERE ranked.rn > 1
) drop_rows ON drop_rows.id = r.id;

SET @exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'sch_employee_shift_rosters'
    AND index_name = 'sch_employee_shift_rosters_unique'
);
SET @sql := IF(@exists = 0,
  'ALTER TABLE sch_employee_shift_rosters ADD UNIQUE KEY sch_employee_shift_rosters_unique (employee_id, `date`)',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- Verifikasi
SELECT COUNT(*) AS remaining_duplicate_keys FROM (
  SELECT employee_id, `date`
  FROM sch_employee_shift_rosters
  GROUP BY employee_id, `date`
  HAVING COUNT(*) > 1
) t;
SHOW INDEX FROM sch_employee_shift_rosters
  WHERE Key_name = 'sch_employee_shift_rosters_unique';
```

- [ ] **Step 2: Terapkan skrip ke database dev**

Jalankan seluruh statement di atas lewat klien MySQL, atau (bila tidak ada klien) lewat program Go sementara yang membuka `config.Load().DSN` dan mengeksekusi setiap statement berurutan (termasuk `PREPARE`/`EXECUTE`).

- [ ] **Step 3: Verifikasi**

Jalankan:

```sql
SELECT COUNT(*) FROM (
  SELECT employee_id, `date`
  FROM sch_employee_shift_rosters
  GROUP BY employee_id, `date`
  HAVING COUNT(*) > 1
) t;
SHOW INDEX FROM sch_employee_shift_rosters WHERE Key_name='sch_employee_shift_rosters_unique';
SELECT id, employee_id, DATE_FORMAT(`date`,'%Y-%m-%d') d, shift_id, external_code, source
FROM sch_employee_shift_rosters
WHERE employee_id IN (10, 80) AND `date` IN ('2026-11-27','2026-11-28','2026-12-12')
ORDER BY employee_id, `date`, id;
```

Expected: query pertama 0; index ada dengan `Non_unique = 0`; baris 3016 · 28 Nov yang tersisa adalah baris terbaru (`id` terbesar / manual terakhir), bukan baris import.

---

### Task 2: Hardening upsert + preflight + test integrasi

**Files:**
- Modify: `internal/modules/schedule/service.go:524-546` (`upsertRosterRow`)
- Create: `internal/db/roster_index.go`
- Modify: `cmd/hris/main.go` (setelah `SeedKonstanta`)
- Create: `internal/modules/schedule/upsert_integration_test.go`

**Interfaces:**
- Consumes: unique index `sch_employee_shift_rosters_unique` dari Task 1.
- Produces: `db.RosterUniqueIndexPresent(gdb *gorm.DB) (bool, error)`; `upsertRosterRow` dengan target konflik eksplisit.

- [ ] **Step 1: Tambah preflight index di `internal/db/roster_index.go`**

```go
package db

import "gorm.io/gorm"

// RosterUniqueIndexPresent melaporkan apakah unique index
// sch_employee_shift_rosters_unique (employee_id, date) sudah terpasang.
func RosterUniqueIndexPresent(gdb *gorm.DB) (bool, error) {
	var n int64
	err := gdb.Raw(`SELECT COUNT(*) FROM information_schema.statistics
		WHERE table_schema = DATABASE()
		  AND table_name = 'sch_employee_shift_rosters'
		  AND index_name = 'sch_employee_shift_rosters_unique'`).Scan(&n).Error
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
```

- [ ] **Step 2: Panggil preflight di `cmd/hris/main.go`**

Setelah blok `SeedKonstanta`:

```go
if ok, err := db.RosterUniqueIndexPresent(gdb); err != nil {
    log.Printf("peringatan: gagal memeriksa unique index roster: %v", err)
} else if !ok {
    log.Printf("PERINGATAN: unique index sch_employee_shift_rosters_unique (employee_id, date) belum ada; " +
        "update roster akan membuat baris duplikat. Jalankan scripts/2026-12-15-roster-dedupe-unique.sql.")
}
```

- [ ] **Step 3: Tulis test integrasi yang gagal dulu**

`internal/modules/schedule/upsert_integration_test.go` — gated `HRIS_REPORT_IT=1`, seed employee sementara (pola `seedManualSyncEmployee`: `INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)`), cleanup `DELETE FROM sch_employee_shift_rosters WHERE employee_id = ?` lalu `DELETE FROM employees WHERE id = ?`. Test:

```go
func TestUpsertRosterRowUniqueKeepsOneRow(t *testing.T) {
    // skip bila HRIS_REPORT_IT != "1"; buka DB lewat config.Load() + db.Open
    // empID := seed temp employee
    // upsert 1: map[string]any{"shift_id": shiftA, "external_code": "P", "work_pattern_type": "FIXED", "status": "scheduled"}
    // upsert 2: map[string]any{"shift_id": shiftB, "external_code": "S", "work_pattern_type": "FIXED", "status": "scheduled"}
    // assert COUNT(*) = 1, id baris sama, shift_id = shiftB, external_code = "S"
}

func TestRosterUniqueIndexPresent(t *testing.T) {
    // gated; assert db.RosterUniqueIndexPresent(gdb) == true
}
```

Nilai `shiftA`/`shiftB`: ambil dua shift aktif dari DB (`SELECT id FROM sch_shifts WHERE deleted_at IS NULL ORDER BY id LIMIT 2`); bila kurang dari 2, `t.Skip`.

- [ ] **Step 4: Jalankan test untuk memastikan gagal**

Run: `HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run 'TestUpsertRosterRowUnique|TestRosterUniqueIndexPresent' -v -count=1`
Expected sebelum perbaikan: `TestUpsertRosterRowUniqueKeepsOneRow` gagal karena 2 baris (dan `RosterUniqueIndexPresent` baru).

- [ ] **Step 5: Ubah `upsertRosterRow` di `internal/modules/schedule/service.go`**

Pada `clause.OnConflict{...}` tambahkan `Columns`:

```go
return db.Table("sch_employee_shift_rosters").Clauses(clause.OnConflict{
    Columns:   []clause.Column{{Name: "employee_id"}, {Name: "date"}},
    DoUpdates: clause.AssignmentColumns(cols),
}).Create(data).Error
```

- [ ] **Step 6: Jalankan test; harus lulus**

Run: `HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run 'TestUpsertRosterRowUnique|TestRosterUniqueIndexPresent' -v -count=1`
Expected: PASS.

---

### Task 3: Perbaikan `resolveImportShift` + test integrasi

**Files:**
- Modify: `internal/modules/schedule/import.go:387-431`
- Create: `internal/modules/schedule/import_resolve_integration_test.go`

**Interfaces:**
- Consumes: `handler{deps}` dengan DB; `patternLite{ID, Code, EmployeeType, SatType}`.
- Produces: `resolveImportShift(h *handler, externalCode string, pattern *patternLite, dow int) *shiftLite` (signature tetap).

- [ ] **Step 1: Tulis test integrasi yang gagal dulu**

`internal/modules/schedule/import_resolve_integration_test.go` — gated `HRIS_REPORT_IT=1`; seed work pattern sementara (`sat_type='half'`, `employee_type='FLEX-SHIFT'`, kode unik `IT-RSV-P-<nano>`) dan shift:

- A: `external_code='P1'`, `is_weekend=0`, `work_pattern_id=pattern`
- B: `external_code='ML4'`, `is_weekend=1`, `work_pattern_id=pattern`
- C: `external_code='P1'`, `is_weekend=1`, `work_pattern_id=pattern`

Cleanup: hapus shift (A/B/C) lalu pattern. Kasus:

1. `resolveImportShift(h, "P1", pat, 6)` saat A ada dan C belum di-insert → `A.ID` (bukan B).
2. Setelah C di-insert → `resolveImportShift(h, "P1", pat, 6)` → `C.ID` (weekend diprioritaskan).
3. `resolveImportShift(h, "NOPE", pat, 6)` → `nil`.
4. `resolveImportShift(h, "P1", pat, 5)` (Jumat) → `A.ID`.
5. `resolveImportShift(h, "ML4", pat, 6)` → `B.ID`.

- [ ] **Step 2: Jalankan test untuk memastikan gagal**

Run: `HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run TestResolveImportShiftSaturday -v -count=1`
Expected: kasus 1 gagal (mengembalikan B).

- [ ] **Step 3: Ganti isi `resolveImportShift`**

Urutan baru (query tetap `SELECT id, code, name, external_code, is_dayoff, work_pattern_id FROM sch_shifts WHERE deleted_at IS NULL ... ORDER BY id LIMIT 1`):

1. Bila `dow == 6 && pattern != nil && pattern.SatType != "full"`: `is_weekend = 1 AND work_pattern_id = ? AND external_code = ?`.
2. Bila `pattern != nil`: `work_pattern_id = ? AND external_code = ?`.
3. Global: `work_pattern_id IS NULL AND external_code = ?`.
4. `code = ?`.
5. Return `nil`.

Hapus kedua fallback `is_weekend = 1 ... ORDER BY id LIMIT 1` tanpa cocokkan kode (`import.go:405-407` dan `414-416`).

- [ ] **Step 4: Jalankan test; harus lulus**

Run: `HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run TestResolveImportShiftSaturday -v -count=1`
Expected: PASS.

---

### Task 4: Endpoint export Excel + helper murni + test

**Files:**
- Modify: `internal/modules/schedule/roster.go:10-16, 59-72` (`employeeLite` + `rosterEmployees`)
- Modify: `internal/modules/schedule/module.go:47-53`
- Modify: `internal/modules/schedule/module_route_test.go:49-60` (tambah route baru ke daftar `want`)
- Create: `internal/modules/schedule/export.go`
- Create: `internal/modules/schedule/export_test.go`

**Interfaces:**
- Consumes: `employeeLite` (ditambah `Nip *string`), `rosterRow`, `loadRosterRows`, `groupRosterPicks`, `periodFor`, `bindWorkBase`, `periodEmployeeIDs`, `dateStrings`, `excelize`.
- Produces:
  - `employeeLite.Nip *string` (`gorm:"column:nip"`), `rosterEmployees` memilih `id, name, employee_code, nik, nip, no_urut`.
  - `func (h *handler) exportRoster(w http.ResponseWriter, r *http.Request)`
  - `func rosterExportNeighborCode(picks map[string]*rosterRow, dates []string, idx int) string`
  - `func rosterExportMatrix(periodName string, dates []string, employees []employeeLite, picksByEmp map[int64]map[string]*rosterRow, patternCodes map[int64]string) [][]string`
  - `func writeRosterExportXLSX(w http.ResponseWriter, filename string, matrix [][]string)`
  - Route `GET /api/schedule/roster/export` dengan `RequireView("rosters")`.

- [ ] **Step 1: Tulis test murni yang gagal dulu**

`internal/modules/schedule/export_test.go`:

- `TestRosterExportNeighborCode`: tabel kasus dengan `dates` 7 hari dan map `picks`:
  - cuti diapit normal sebelum/sesudah pada jarak sama → kode hari sebelum.
  - cuti dengan sebelum `M`, sesudah `P1` → `P1`.
  - cuti dengan sebelum `L`, sesudah `ML` → `ML` (`L` dilewati).
  - cuti berturut-turut dengan hari normal di ujung → kode hari normal terdekat.
  - cuti tanpa kandidat (semua tetangga `M`/`L`/cuti/kosong) → `""`.
  - sel normal bernilai `M` → `"M"`; sel normal bernilai `L` → `"L"` (diuji lewat matrix).
- `TestRosterExportMatrix`:
  - title = `"DESEMBER 2026"`;
  - header = `NIP, NAMA LENGKAP, WP, 25, 26, ...` sesuai `dates`;
  - employee dengan `Nip=nil` memakai `EmployeeCode`;
  - sel normal = `external_code`; cuti/izin = neighbor code; tanggal tanpa baris = `""`;
  - WP = kode pola terbaru non-null dari picks (bila ada), `""` bila tidak ada.
- `TestWriteRosterExportXLSXRoundTrip`:
  - panggil `writeRosterExportXLSX(rec, "Jadwal Desember 2026.xlsx", matrix)` dengan `httptest.NewRecorder`;
  - header `Content-Type` = xlsx, `Content-Disposition` memuat nama file;
  - `parseXLSX(rec.Body.Bytes())` sama dengan matrix (bandingkan per sel; baris pendek dianggap string kosong).

- [ ] **Step 2: Jalankan test untuk memastikan gagal**

Run: `go test ./internal/modules/schedule -run 'TestRosterExport|TestWriteRosterExport' -v -count=1`
Expected: compile error / FAIL karena fungsi belum ada.

- [ ] **Step 3: Implementasi helper di `internal/modules/schedule/export.go`**

Aturan:

- `rosterExportNeighborCode`: loop `dist := 1; dist < len(dates); dist++`; cek `idx-dist` lalu `idx+dist` (seri → sebelum); kandidat valid bila `row != nil`, `!row.IsLeave && !row.IsPermit`, `row.ExternalCode != nil`, `strings.TrimSpace(*row.ExternalCode) != ""`, dan `strings.ToUpper(trim)` bukan `"M"`/`"L"`; kembalikan `*row.ExternalCode` apa adanya.
- `rosterExportMatrix`:
  - baris 0: `[]string{strings.ToUpper(strings.TrimSpace(periodName))}`.
  - baris 1: `NIP`, `NAMA LENGKAP`, `WP`, lalu nomor hari (`time.Parse("2006-01-02", date)` → `strconv.Itoa(t.Day())`).
  - baris data: NIP = `*Nip` bila non-nil/non-empty, else `EmployeeCode`; nama; kode WP; sel per tanggal:
    - row nil → `""`;
    - `row.IsLeave || row.IsPermit` → `rosterExportNeighborCode(picks, dates, i)`;
    - lainnya → `deref(row.ExternalCode)` (kosong bila nil).
  - WP: `work_pattern_id` terbaru non-null dari picks (bandingkan `Date` lalu `ID`), dipetakan lewat `patternCodes`; kosong bila tidak ada.
- `writeRosterExportXLSX`: `excelize.NewFile()`, `f.SetSheetName("Sheet1", "Jadwal")`, tulis matrix (string), merge `A1:<lastCol>1`, style judul tebal, style header tebal, lebar kolom `NIP=14`, `NAMA LENGKAP=30`, `WP=8`, kolom tanggal `5`; set header `Content-Disposition` (`strings.ReplaceAll(filename, `"`, "")`), `Content-Type`, `Cache-Control: no-store`; `f.Write(w)`; error → `httpx.Err(w, 500, ...)`.

- [ ] **Step 4: Implementasi handler `exportRoster` di `internal/modules/schedule/export.go`**

- `year`/`month` dari query (default `time.Now()`), `bindWorkBase`, `periodFor`, `ids := periodEmployeeIDs(p, workBaseID)`, `employees := rosterEmployees(ids)`, `allRows := loadRosterRows(p.Start, p.End, ids)`.
- Kelompokkan rows per employee lalu `groupRosterPicks` per employee → `picksByEmp[empID]`.
- Ambil `patternCodes` dari `sch_work_patterns WHERE deleted_at IS NULL` (`id → code`).
- `dates := dateStrings(start, end)` dari `p.Start`/`p.End`.
- `matrix := rosterExportMatrix(p.Name, dates, employees, picksByEmp, patternCodes)`.
- `filename := "Jadwal " + strings.TrimSpace(p.Name) + ".xlsx"`.
- Panggil `writeRosterExportXLSX`.

- [ ] **Step 5: Tambah `Nip` ke `employeeLite` dan query `rosterEmployees`**

`internal/modules/schedule/roster.go`:
- struct: tambah `Nip *string `gorm:"column:nip"``
- `Select("id, name, employee_code, nik, nip, no_urut")`.

- [ ] **Step 6: Daftarkan route**

Di `internal/modules/schedule/module.go`, bagian Roster:
```go
sr.With(auth.RequireView("rosters")).Get("/roster/export", h.exportRoster)
```

Tambahkan `"GET /api/schedule/roster/export"` ke daftar `want` di `internal/modules/schedule/module_route_test.go`.

- [ ] **Step 7: Jalankan test; harus lulus**

Run: `go test ./internal/modules/schedule -run 'TestRosterExport|TestWriteRosterExport' -v -count=1`
Expected: PASS.

---

### Task 5: Guard importer untuk baris cuti/izin + test integrasi

**Files:**
- Modify: `internal/modules/schedule/import.go:278-285` (loop `importRosterRows`)
- Create: `internal/modules/schedule/import_leave_guard_integration_test.go`

**Interfaces:**
- Consumes: `rosterRow.IsLeave`, `rosterRow.IsPermit`, `importRosterRows`, unique index (Task 1), resolver baru (Task 3).
- Produces: import melewati sel bila baris lama cuti/izin.

- [ ] **Step 1: Tulis test integrasi yang gagal dulu**

`internal/modules/schedule/import_leave_guard_integration_test.go` — gated `HRIS_REPORT_IT=1`. Seed:

- work base aktif: `SELECT id FROM work_bases WHERE deleted_at IS NULL AND is_active = 1 ORDER BY id LIMIT 1`; bila tidak ada → `t.Skip`.
- pay period 2099-05 (`2099-05-01`..`2099-05-31`), work pattern sementara + shift sementara (`external_code='P'`, `is_weekend=0`, `work_pattern_id=pattern`), employee sementara dengan `nip` unik (mis. `IT-LV-<nano>`) dan `employee_code` unik, membership `employee_period_members`.
- roster row untuk employee tanggal `2099-05-02`: `is_leave=1`, `external_code='CT'`, `leave_id=nil`, `shift_id=shiftID`, `work_pattern_id=patID`, `work_pattern_type='FIXED'`, `status='scheduled'`, `source='leave'`.

Rows matriks import: baris 0 `["JUDUL"]`, baris 1 `["NIP","NAMA LENGKAP","WP","1","2","3"]`, baris 2 `[nip, "IT Leave", wpCode, "P", "ML", "P"]` (NIP = `nip` employee sementara). Panggil `h.importRosterRows(httptest.NewRecorder(), p, &wbID, rows, 0)`.

Assert:
- baris `2099-05-02` tetap `external_code='CT'`, `is_leave=1`, `leave_id` tidak berubah;
- baris `2099-05-01` dan `2099-05-03` tersimpan dengan shift hasil resolve kode `P`;
- tidak ada error pada sel `2099-05-02` (daftar `errs` tidak menyebut kode `ML`).

Cleanup: hapus roster employee, membership, employee, shift, pattern, period.

- [ ] **Step 2: Jalankan test untuk memastikan gagal**

Run: `HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run TestImportRosterSkipsLeavePermit -v -count=1`
Expected: FAIL (baris cuti tertimpa `ML`).

- [ ] **Step 3: Implementasi guard**

Di `importRosterRows`, setelah `existing := empPicks[date]`:

```go
// Baris cuti/izin yang sudah ada tidak ditimpa oleh import jadwal.
if existing != nil && (existing.IsLeave || existing.IsPermit) {
    continue
}
```

- [ ] **Step 4: Jalankan test; harus lulus**

Run: `HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run TestImportRosterSkipsLeavePermit -v -count=1`
Expected: PASS.

---

### Task 6: Tombol Export Excel di halaman roster

**Files:**
- Modify: `web/src/Pages/Admin/Schedule/Roster/Index.vue` (action bar sekitar baris 58-80; state/function dekat `updateRosterCuti` sekitar baris 700-760)

**Interfaces:**
- Consumes: endpoint `GET /api/schedule/roster/export` dari Task 4; `selectedYear`, `selectedMonth`, `activeWorkBaseId`, `monthLabels`.
- Produces: tombol **Export Excel** dan fungsi `exportRoster()`.

- [ ] **Step 1: Tambah tombol di action bar**

Setelah tombol `Import Excel`, tambah tombol (tanpa syarat `canCreateRoster`, karena export hanya butuh view):

```html
<button
  @click="exportRoster"
  :disabled="exporting"
  class="h-10 px-4 font-semibold rounded-md flex items-center text-xs transition-colors bg-sky-50 text-sky-600 hover:bg-sky-100 disabled:opacity-50 dark:bg-sky-500/10 dark:text-sky-400"
>
  <span v-if="exporting" class="inline-block w-4 h-4 border-2 border-sky-600 border-t-transparent rounded-full animate-spin mr-2"></span>
  {{ exporting ? 'Mengekspor...' : 'Export Excel' }}
</button>
```

- [ ] **Step 2: Tambah `exporting` dan `exportRoster()`**

Di `<script setup>`:

```js
const exporting = ref(false)

async function exportRoster() {
  if (exporting.value) return
  exporting.value = true
  try {
    const params = new URLSearchParams({
      year: selectedYear.value,
      month: selectedMonth.value,
    })
    if (activeWorkBaseId.value) params.set('work_base_id', activeWorkBaseId.value)
    const token = localStorage.getItem('token')
    const base = import.meta.env.VITE_API_URL || ''
    const res = await fetch(`${base}/api/schedule/roster/export?${params.toString()}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
    if (!res.ok) {
      let msg = 'Gagal mengekspor jadwal.'
      try {
        const data = await res.json()
        if (data.message) msg = data.message
      } catch {}
      throw new Error(msg)
    }
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    const disposition = res.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^"]+)"?/)
    link.download = match?.[1] || `Jadwal ${monthLabels[selectedMonth.value - 1]} ${selectedYear.value}.xlsx`
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    alert(error.message || 'Gagal mengekspor jadwal.')
  } finally {
    exporting.value = false
  }
}
```

- [ ] **Step 3: Build frontend**

Run: `cd web && npm run build`
Expected: build selesai tanpa error.

---

### Task 7: Verifikasi akhir

- [ ] **Step 1: Build & vet Go**

Run: `go build ./... && go vet ./...`
Expected: sukses tanpa error.

- [ ] **Step 2: Unit test schedule**

Run: `go test ./internal/modules/schedule/ -count=1`
Expected: PASS (test murni termasuk export & resolver yang tidak gated).

- [ ] **Step 3: Test integrasi schedule (gated)**

Run: `HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run 'TestUpsertRosterRowUnique|TestRosterUniqueIndexPresent|TestResolveImportShiftSaturday|TestImportRosterSkipsLeavePermit' -v -count=1`
Expected: semua PASS.

- [ ] **Step 4: Verifikasi DB**

Query duplikat roster = 0; `SHOW INDEX` memuat `sch_employee_shift_rosters_unique`; backup table `sch_employee_shift_rosters_dup_backup_20261215` berisi baris duplikat yang dihapus.

- [ ] **Step 5: Verifikasi fungsional manual**

- Buka `/admin/schedule/roster`, klik **Export Excel** → file `Jadwal <Bulan> <Tahun>.xlsx` terunduh; header `NIP | NAMA LENGKAP | WP | tanggal`; sel shift dari `roster.external_code`; sel cuti/izin berisi kode tetangga non-`M`/non-`L`.
- Klik sel tanggal, pilih shift pengganti, reload → sel berubah dan `SELECT COUNT(*)` baris per `(employee_id, date)` tetap 1.
- Import file hasil export lewat modal Import Excel → baris cuti/izin tidak berubah; tidak ada duplikat.
- Fetch ulang manual-sync → shift/penanda mengikuti roster.
