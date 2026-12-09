# Analisis Kehadiran Manual Sync — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambah analisis otomatis di `att_manual_detect` — hari kerja, waktu kerja, overtime, status kehadiran, review status — lewat proses **Hitung Waktu Kerja** terpisah, lalu memakainya di Push Prepare.

**Architecture:** Kolom hasil analisis disimpan di `att_manual_detect`. Aturan hitung ditulis sebagai fungsi murni di file baru (`manualsync_worktime.go`) dan diuji tabel, lalu dipakai handler `POST /manual-sync/worktime`. Fetch/Save mengosongkan hasil basi; Push Prepare menyalin status/review dan memetakan overtime ke `att_prepares.lm`/`overtime`.

**Tech Stack:** Go (GORM/MySQL, chi), Vue 3 (`<script setup>`), Tailwind utility classes.

**Spec:** `docs/superpowers/specs/2026-12-09-analisis-kehadiran-design.md`

## Global Constraints

- Paket Go: `internal/modules/attendance`; UI: `web/src/Pages/Admin/Attendance/`.
- Tidak ada migration runner otomatis — skema diubah lewat script SQL manual.
- Semua hitungan waktu dalam **menit**; `work_patterns.work_day_hours` dalam **jam**, dikali 60.
- Hanya `employee_type == "SHIFT"` (persis) yang dianggap SHIFT; `LONGSHIFT` mengikuti aturan non-SHIFT.
- Nilai `status` lama (`lengkap`/`perhatian`/`draft`) pindah ke `review_status`; `status` baru = status kehadiran (`hadir`, `off`, `lembur`, `absent`, `izin`, `sakit`, `cuti`).
- Overtime tidak pernah negatif.
- Config `manual-sync` yang tidak dikelola form harus dikembalikan utuh saat PUT.
- Permission `create attendances` untuk proses Hitung Waktu Kerja; tolak bila payroll periode terkunci.
- Semua nilai analisis **ditimpa** setiap kali Hitung Waktu Kerja dijalankan, termasuk `hari_kerja` hasil edit HR.

## Keputusan §17 yang diasumsikan

Plan ini memakai keputusan yang sudah tertulis di desain §17:

1. Hari kerja tanpa scan = `absent`/`perhatian`; hari off = `off`/`lengkap`.
2. `LONGSHIFT` non-SHIFT (lembur saat holiday/Minggu).
3. `rule_shift` Minggu non-holiday → overtime 0.
4. Fetch tanpa Timpa mempertahankan hasil analisis lama.
5. Edit `hari_kerja` HR ditimpa saat Hitung dijalankan ulang.
6. Overtime negatif → 0.
7. `review_status` baris leave = `lengkap`.

Satu fallback kecil yang tidak ditulis eksplisit di desain: bila `work_patterns.work_day_hours` kosong, `work_hour` memakai **480 menit** agar baris tidak dianggap otomatis lengkap. Bila tidak setuju, ganti `defaultWorkHourMinutes` di Task 2.

## Review Focus

- **Baris tanpa roster/shift/work pattern**: analisis tidak boleh panic; fallback `FIXED`, `rule_2`, 480 menit, `schedule_in` dari `sch_shifts` atau `check_in`.
- **Shift lewat tengah malam**: `check_out` berada di tanggal berikutnya; `raw`/`late` tidak boleh negatif.
- **Kode leave tersimpan huruf kecil** (`itm`, `skt`) sedangkan aturan memakai huruf besar; perbandingan harus case-insensitive.
- **Template kosong/asing/keluarga tak dikenal**: selalu jatuh ke `rule_2`, tidak error.
- **Push saat `status` masih NULL**: tetap jalan dengan derivasi lama dan status `att_prepares` tidak boleh NULL.
- **Fetch tanpa Timpa**: kolom analisis lama harus utuh; Save/Hitung harus mengosongkan/menimpa.

---

## File Structure

**Baru:**
- `scripts/2026-12-09-att-manual-detect-analisis.sql` — migration.
- `internal/modules/attendance/manualsync_worktime.go` — aturan murni + config struct.
- `internal/modules/attendance/manualsync_worktime_test.go` — unit test tabel.
- `internal/modules/attendance/manualsync_worktime_handler.go` — endpoint + loop update.
- `internal/modules/attendance/manualsync_worktime_integration_test.go` — integration test.
- `web/src/Pages/Admin/Attendance/Components/WorktimeModal.vue` — modal pilih karyawan.

**Dimodifikasi:**
- `internal/modules/attendance/manualsync.go` — struct, query, Fetch, Save, Push, response data.
- `internal/modules/attendance/manualsync_fetch_times.go` + test — rename review + `lengkap`.
- `internal/modules/attendance/manualsync_lengkapi.go` + tests — rename review.
- `internal/modules/attendance/module.go` + `module_route_test.go` — route baru.
- `internal/modules/attendance/util.go` — default config `manual-sync`.
- `internal/modules/attendance/manualsync_*_test.go` — kolom baru.
- `web/src/Pages/Admin/Attendance/ManualSync.vue` — kolom, dropdown, tombol, modal.
- `web/src/Pages/Admin/Attendance/Components/ManualSyncSettingsOffcanvas.vue` — pengaturan analisis.

---

### Task 1: Skema baru + rename `status` → `review_status`

**Files:**
- Create: `scripts/2026-12-09-att-manual-detect-analisis.sql`
- Modify: `internal/modules/attendance/manualsync.go`
- Modify: `internal/modules/attendance/manualsync_fetch_times.go`
- Modify: `internal/modules/attendance/manualsync_lengkapi.go`
- Modify: `internal/modules/attendance/manualsync_fetch_times_test.go`
- Modify: `internal/modules/attendance/manualsync_lengkapi_test.go`
- Modify: `internal/modules/attendance/manualsync_integration_test.go`
- Modify: `internal/modules/attendance/manualsync_lengkapi_integration_test.go`
- Modify: `internal/modules/attendance/manualsync_push_prepare_integration_test.go`
- Modify: `internal/modules/attendance/util.go` (helper `nullableFloat`)

**Interfaces:**
- Consumes: tabel `att_manual_detect` yang sudah ada.
- Produces: struct `manualDetectRow` dengan field `ReviewStatus string`, `Status sql.NullString`, `HariKerja sql.NullFloat64`, `WaktuKerja sql.NullInt64`, `Overtime sql.NullInt64`. Semua task lain membaca field ini.

- [ ] **Step 1: Tulis script migration**

Isi persis:

```sql
ALTER TABLE att_manual_detect
  CHANGE COLUMN status review_status VARCHAR(20) NOT NULL DEFAULT 'perhatian';

UPDATE att_manual_detect
SET review_status = 'perhatian'
WHERE review_status = 'draft';

ALTER TABLE att_manual_detect
  ADD COLUMN status VARCHAR(20) NULL AFTER review_status,
  ADD COLUMN hari_kerja DECIMAL(3,1) NULL AFTER status,
  ADD COLUMN waktu_kerja INT NULL AFTER hari_kerja,
  ADD COLUMN overtime INT NULL AFTER waktu_kerja;
```

- [ ] **Step 2: Jalankan script di database dev**

Run (PowerShell):

```powershell
$mysql = "C:\laragon\bin\mysql\mysql-8.4.9-winx64\bin\mysql.exe"
& $mysql -u root hris_go < scripts/2026-12-09-att-manual-detect-analisis.sql
& $mysql -u root -N -e "SHOW COLUMNS FROM hris_go.att_manual_detect LIKE 'status'; SHOW COLUMNS FROM hris_go.att_manual_detect LIKE 'review_status';"
```

Expected: `status` bertipe `varchar(20)` nullable, `review_status` ada dengan default `perhatian`.

- [ ] **Step 3: Ubah struct dan semua SELECT**

Di `manualsync.go`, ganti `Status string` pada `manualDetectRow` menjadi:

```go
Status       sql.NullString  `gorm:"column:status"`
ReviewStatus string          `gorm:"column:review_status"`
HariKerja    sql.NullFloat64 `gorm:"column:hari_kerja"`
WaktuKerja   sql.NullInt64   `gorm:"column:waktu_kerja"`
Overtime     sql.NullInt64   `gorm:"column:overtime"`
```

Semua SELECT `... time_scan_result, status, created_by, updated_by` di `loadManualDetect`, `manualDetectsInRange`, `returnManualRecords`, `manualSyncPushPrepare`, dan `lengkapiManualSync` diganti menjadi:

```sql
time_scan_result, status, review_status, hari_kerja, waktu_kerja, overtime,
created_by, updated_by
```

Di `util.go` tambahkan:

```go
func nullableFloat(v sql.NullFloat64) any {
	if v.Valid {
		return v.Float64
	}
	return nil
}
```

- [ ] **Step 4: Ubah Fetch (`resolveFetchedTimes`)**

Di `manualsync_fetch_times.go`:

```go
type fetchedTimes struct {
	CheckIn, CheckOut *time.Time
	ReviewStatus      string
}

func resolveFetchedTimes(hasOld, overwrite bool, oldReviewStatus string, oldIn, oldOut sql.NullTime, detectIn, detectOut *time.Time) fetchedTimes
```

`fetchRowStatus` diganti nama `fetchRowReviewStatus` dan mengembalikan `"lengkap"` (bukan `"draft"`) bila IN+OUT ada, `"perhatian"` bila tidak.

Di `fetchManualSync`:
- panggil `resolveFetchedTimes(hasOld, overwrite, old.ReviewStatus, ...)`;
- variabel `status` diganti `reviewStatus`;
- update path menulis `"review_status": reviewStatus`; bila `overwrite` tambahkan `"status": nil, "hari_kerja": nil, "waktu_kerja": nil, "overtime": nil`;
- tanpa overwrite **tidak** menyertakan kolom analisis (nilai lama tetap);
- INSERT mengganti kolom `status` menjadi `review_status` (kolom analisis tidak diisi → NULL);
- sinkronkan cache `old.ReviewStatus = reviewStatus`.

- [ ] **Step 5: Ubah Save**

Di `manualSyncSave`:
- `status := "perhatian"/"lengkap"` → `reviewStatus`;
- update set memakai `"review_status": reviewStatus`, ditambah `"waktu_kerja": nil, "overtime": nil, "status": nil`;
- bila `item` memiliki key `hari_kerja`: nilai `nil`/string kosong → `nil`, selain itu `toFloat(v)`;
- komentar dan nama variabel disesuaikan.

- [ ] **Step 6: Ubah Lengkapi**

Di `manualsync_lengkapi.go`:
- `manualLengkapiPlan.Status` → `ReviewStatus` (ubah semua pemakaian);
- query `AND status <> 'lengkap'` → `AND review_status <> 'lengkap'`;
- `sets["status"]` → `sets["review_status"]`;
- `plan.Status` → `plan.ReviewStatus`.

- [ ] **Step 7: Ubah Push Prepare (rename saja, mapping penuh di Task 5)**

Ganti `switch rec.Status` menjadi `switch rec.ReviewStatus`, dan `review := "cek"` tetap. `rec.Status` (status kehadiran) belum dipakai; biarkan derivasi lama berjalan.

- [ ] **Step 8: Ubah response GET data**

Di `returnManualRecords`, baris response:
- `"status": rec.Status` → `"status": nullableString(rec.Status)`,
- tambah `"review_status": rec.ReviewStatus`,
- tambah `"hari_kerja": nullableFloat(rec.HariKerja)`,
- tambah `"waktu_kerja": nullableInt(rec.WaktuKerja)`,
- tambah `"overtime": nullableInt(rec.Overtime)`.

- [ ] **Step 9: Perbarui test lama**

- `manualsync_fetch_times_test.go`: field `wantStat` → `wantReview`, nilai `"draft"` → `"lengkap"`, akses `got.Status` → `got.ReviewStatus`.
- `manualsync_lengkapi_test.go`: `got.Status` → `got.ReviewStatus`.
- `manualsync_integration_test.go`: semua `status = 'perhatian'`/`'draft'` → `review_status = ...`; struct scan `Status` → `ReviewStatus`; harapan `"draft"` → `"lengkap"`; `seedManualDetect` INSERT `status` → `review_status`.
- `manualsync_lengkapi_integration_test.go`: kolom `status` → `review_status`; set awal `'perhatian'`; harapan `"lengkap"`/`"perhatian"` tetap.
- `manualsync_push_prepare_integration_test.go`: fixture INSERT `status` → `review_status`.

Tambahkan integration test baru di `manualsync_integration_test.go`:

```go
func TestManualSyncSaveHariKerjaAndClearsAnalysis(t *testing.T)
```

Seed `att_manual_detect` dengan `hari_kerja=1`, `waktu_kerja=500`, `overtime=20`, `status='hadir'`, `review_status='lengkap'`, lalu POST save dengan `check_in_log_id`/`check_out_log_id` manual dan `hari_kerja: 0.5`. Assert DB: `hari_kerja=0.5`, `waktu_kerja`/`overtime`/`status` NULL, `review_status='lengkap'`.

- [ ] **Step 10: Jalankan test**

Run: `go build ./... && go test ./internal/modules/attendance/ -run 'TestResolveFetchedTimes|TestEvaluateManualLengkapi' -v`

Expected: PASS.

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestManualSyncSave|TestFetchManualSync|TestLengkapiManualSync' -v`

Expected: PASS (butuh DB dev sudah dimigrasi).

- [ ] **Step 11: Commit**

```bash
git add scripts/2026-12-09-att-manual-detect-analisis.sql internal/modules/attendance/
git commit -m "feat(attendance): skema analisis manual detect dan rename review status"
```

---

### Task 2: Aturan murni waktu kerja + unit test

**Files:**
- Create: `internal/modules/attendance/manualsync_worktime.go`
- Test: `internal/modules/attendance/manualsync_worktime_test.go`

**Interfaces:**
- Consumes: `time.Time` dan nilai primitif saja (tanpa akses DB); pemanggil yang menentukan `EmployeeType`, `Family`, `IsDayoff`, `IsSunday`, `IsHoliday`.
- Produces:

```go
const defaultWorkHourMinutes = 480

type worktimeConfig struct {
	HalfDay           bool
	WorktimeTolerance int
	LateTolerance     int
	Templates         map[string]map[string]string
}

type worktimeInput struct {
	Date              string
	CheckIn, CheckOut *time.Time
	ScheduleIn        *time.Time
	WorkHourMinutes   int
	EmployeeType      string
	Family            string
	LeaveCode         string
	IsDayoff          bool
	IsSunday          bool
	IsHoliday         bool
}

type worktimeResult struct {
	Status       string
	HariKerja    float64
	WaktuKerja   int
	Overtime     int
	ReviewStatus string
}

func computeWorktime(in worktimeInput, cfg worktimeConfig) worktimeResult
func selectWorktimeRule(cfg worktimeConfig, employeeType, family string) string
```

- [ ] **Step 1: Tulis test gagal lebih dulu**

Buat `manualsync_worktime_test.go` dengan helper `wtTime(t, "2099-04-05 08:00:00")` dan tabel minimal berikut:

```go
func TestSelectWorktimeRule(t *testing.T) {
	cfg := worktimeConfig{Templates: map[string]map[string]string{
		"FIXED": {"P": "rule_1", "S": "rule_longshift", "M": "rule_x"},
	}}
	cases := []struct{ empType, family, want string }{
		{"FIXED", "P", "rule_1"},           // sel terisi
		{"FIXED", "S", "rule_longshift"},   // sel terisi
		{"FIXED", "M", "rule_2"},           // nilai tak dikenal
		{"FIXED", "L", "rule_2"},           // sel kosong
		{"FIXED", "", "rule_2"},            // keluarga kosong
		{"SHIFT", "P", "rule_2"},           // tipe tak ada
	}
	for _, tc := range cases {
		if got := selectWorktimeRule(cfg, tc.empType, tc.family); got != tc.want {
			t.Fatalf("selectWorktimeRule(%q,%q) = %q, want %q", tc.empType, tc.family, got, tc.want)
		}
	}
}
```

Tabel `TestComputeWorktime` harus mencakup:

| Kasus | Input kunci | Harapan |
|---|---|---|
| leave ITM | `LeaveCode:"itm"` | `izin`, -1, review `lengkap`, waktu 0, overtime 0 |
| leave IMT | `LeaveCode:"IMT"` | `izin`, 0 |
| leave IPA | `LeaveCode:"ipa"` | `izin`, 0 |
| leave SKT | `LeaveCode:"skt"` | `sakit`, 1 |
| leave CT | `LeaveCode:"ct"` | `cuti`, 1 |
| non-SHIFT Minggu lengkap | `EmployeeType:"FIXED"`, `IsSunday:true`, IN+OUT | `lembur`, hari 0 |
| SHIFT Minggu non-holiday | `EmployeeType:"SHIFT"`, `IsSunday:true` | `hadir` |
| SHIFT holiday | `EmployeeType:"SHIFT"`, `IsHoliday:true` | `lembur` |
| hanya IN | IN saja | `off`, review `perhatian` |
| kosong hari kerja | tanpa jam, bukan dayoff | `absent`, -1, `perhatian` |
| kosong hari off | `IsDayoff:true` | `off`, 0, `lengkap` |
| non-SHIFT Minggu kosong | `IsSunday:true`, bukan SHIFT | `off`, 0, `lengkap` |
| half day batas 240 | halfDay, raw=240, work=480 | hari `0.5` |
| half day 239 | halfDay, raw=239 | hari `-1` |
| half day 480 | halfDay, raw=480 | hari `1` |
| non half day 479 | raw=479 | hari `-1` |
| over hour | raw=901 | review `over_hour` |
| under hour | raw=470, work=480, toleransi 0 | review `under_hour` |
| toleransi under | raw=470, toleransi 15 | review `lengkap` |

`TestWorktimeRules` mencakup:
- `lateMinutes`: in 08:10, schedule 08:00, tol 0 → 10; in 07:55 → 0; schedule nil → 0.
- `rawWorkMinutes` tiap rule: `rule_1` schedule 08:00, in 08:10, out 17:00, late 10 → 530; `rule_2` → 530; schedule nil pada `rule_1` memakai check_in (late 0) → 540; salah satu jam nil → 0; out sebelum in → 0.
- `overtimeMinutes` tiap rule:
  - `rule_1`/`rule_2` raw 530, work 480 → 50 (weekday/Sabtu/Minggu/holiday sama).
  - `rule_longshift` late 0 → 180 weekday, 300 Sabtu, 480 Minggu, 480 holiday; late 20 → 160/280/460.
  - `rule_longshift_nolate` → 180/300/480.
  - `rule_shift` weekday → 0; Sabtu late 0 → 120; Minggu non-holiday → 0; holiday → 480; holiday late 20 → 460.
  - `rule_shift_nolate` → 0/120/480 (Minggu non-holiday 0).

- [ ] **Step 2: Jalankan test, pastikan gagal**

Run: `go test ./internal/modules/attendance/ -run 'TestSelectWorktimeRule|TestWorktimeRules|TestComputeWorktime' -v`

Expected: FAIL — fungsi belum ada.

- [ ] **Step 3: Implementasi `manualsync_worktime.go`**

Implementasikan:
- `selectWorktimeRule`: `strings.ToUpper(strings.TrimSpace(employeeType))`; lookup `Templates[type][family]`; nilai harus salah satu `rule_1`, `rule_2`, `rule_longshift`, `rule_longshift_nolate`, `rule_shift`, `rule_shift_nolate`; selain itu `rule_2`.
- `lateMinutes`: `max(0, int(checkIn.Sub(scheduleIn.Add(-time.Duration(tol)*time.Minute)).Minutes()))`; nil → 0.
- `rawWorkMinutes`: sesuai §9.2; `rule_1`/`rule_longshift`/`rule_shift` memakai `schedule_in` (fallback `check_in`), lalu `max(0, menit(check_out − start) − late)`; `rule_2`/`*_nolate` memakai `max(0, menit(check_out − check_in))`; jam tidak lengkap → 0.
- `overtimeMinutes`: bucket hari `holiday > sunday > saturday > weekday`; tabel §9.3; clamp 0.
- `hariKerjaForHadir`: §8.3.
- `reviewStatusForComplete(raw, workHour, tolerance)`: §8.4.
- `computeWorktime`: urutan leave → tanpa leave; hitung `late`, `raw`, `overtime` hanya bila IN+OUT; semua nilai default 0. Aturan status:
  - leave: `ITM` → izin/-1; `IMT`/`IPA` → izin/0; `SKT` → sakit/1; kode lain → cuti/1; review `lengkap`.
  - `shift := strings.EqualFold(EmployeeType, "SHIFT")`.
  - IN+OUT: `lembur` bila `(shift && IsHoliday) || (!shift && (IsHoliday || IsSunday))`, selain itu `hadir`; hari kerja `0` untuk lembur, §8.3 untuk hadir.
  - hanya salah satu jam → `off`/0/`perhatian`.
  - tanpa jam: `off`/0/`lengkap` bila `IsDayoff || (!shift && (IsSunday || IsHoliday))`, selain itu `absent`/-1/`perhatian`.

Catatan implementasi: `work_hour <= 0` diganti `defaultWorkHourMinutes` agar hasil tidak otomatis lengkap.

- [ ] **Step 4: Jalankan test, pastikan lulus**

Run: `go test ./internal/modules/attendance/ -run 'TestSelectWorktimeRule|TestWorktimeRules|TestComputeWorktime' -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/manualsync_worktime.go internal/modules/attendance/manualsync_worktime_test.go
git commit -m "feat(attendance): aturan hitung waktu kerja manual sync"
```

---

### Task 3: Proses Hitung Waktu Kerja (endpoint + loop)

**Files:**
- Create: `internal/modules/attendance/manualsync_worktime_handler.go`
- Create: `internal/modules/attendance/manualsync_worktime_integration_test.go`
- Modify: `internal/modules/attendance/module.go`
- Modify: `internal/modules/attendance/module_route_test.go`

**Interfaces:**
- Consumes: `computeWorktime`, `selectWorktimeRule`, `worktimeConfig`, `worktimeInput` dari Task 2; field baru `manualDetectRow` dari Task 1.
- Produces: `POST /api/v1/attendance/manual-sync/worktime`, response `{"success": bool, "message": string, "stats": {"processed": n, "updated": n, "failed": n}}`.

- [ ] **Step 1: Daftarkan route**

Di `module.go`, di grup MANUAL SYNC:

```go
r.With(auth.RequireCreate("attendances")).Post("/api/v1/attendance/manual-sync/worktime", h.manualSyncWorktime)
```

Di `module_route_test.go`, tambahkan `"POST /api/v1/attendance/manual-sync/worktime"` ke daftar `want`.

- [ ] **Step 2: Tulis integration test gagal**

Buat fixture sendiri (mengikuti `seedPushPrepareFixture`): work base + periode 2099-04, karyawan member, work pattern `work_day_hours=8`, shift `08:00:00`–`17:00:00` (external `P`), roster, dan baris `att_manual_detect` dengan `check_in='2099-04-10 08:00:00'`, `check_out='2099-04-10 17:30:00'`.

Test:

```go
func TestManualSyncWorktimeComputesColumns(t *testing.T)
func TestManualSyncWorktimeOverwritesEditedHariKerja(t *testing.T)
func TestManualSyncWorktimeLeaveRow(t *testing.T)
func TestManualSyncWorktimeScopeValidation(t *testing.T)
```

Harapan:
- Test 1 (employee_type `FIXED`, template kosong → `rule_2`): `status='hadir'`, `review_status='lengkap'`, `hari_kerja=1`, `waktu_kerja=570`, `overtime=90`.
- Test 2: set `hari_kerja=0.5` lebih dulu, jalankan, kembali `1`.
- Test 3: leave type `ITM` + `leave_id` pada baris → `status='izin'`, `hari_kerja=-1`, `waktu_kerja=0`, `overtime=0`, `review_status='lengkap'`.
- Test 4: `employee_ids` non-member → 422; `employee_ids` kosong + `group_codes` kosong → 422; group tanpa member → 422; rentang di luar periode → 422.

- [ ] **Step 3: Jalankan test, pastikan gagal**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestManualSyncWorktime' -v`

Expected: FAIL — handler/route belum ada.

- [ ] **Step 4: Implementasi handler**

`manualSyncWorktime(w, r)`:

1. decode body: `period_id`, `work_base_id`, `start_date`, `end_date`, `employee_ids`, `group_codes`.
2. Validasi persis seperti `manualSyncPushPrepare`: period wajib & valid; work base wajib; tanggal default ke batas periode; rentang harus di dalam periode; wajib ada `employee_ids` atau `group_codes`.
3. `manualSyncMissingMembers` untuk `employee_ids`.
4. `rejectPayrollLocked`.
5. `syncLeaveIDs(start, end, workBaseID)`.
6. `scope := employeeIDsInPeriodMembership(periodID, workBaseID)`; intersect dengan employee_ids dan/atau `employeeIDsInGroupCodes`; kosong → 422 "Tidak ada karyawan anggota periode yang cocok dengan pilihan."
7. `stats := h.applyWorktime(start, end, scope, currentUserID(r))`.
8. Response pesan: `"%d baris diproses, %d diperbarui."` + `" %d gagal."` bila ada.

`applyWorktime(start, end string, scope []int64, uid int64) map[string]int`:

- `processed`, `updated`, `failed`.
- Load rosters `collapseRostersByEmployeeDate(h.rostersInRange(scope,start,end))` → map `employee|date`.
- Load records dengan kolom lengkap (Task 1).
- Load `sch_shifts` (id → `work_hour_start`, `external_code`, `is_dayoff`) untuk semua `rec.ShiftID`.
- Load `sch_work_patterns` (id → `work_day_hours`, `employee_type`) untuk roster/rec `WorkPatternID`.
- Load leave code map (query yang sama dengan `returnManualRecords`: `LOWER(lt.code)`).
- `holidays := h.holidaySet(start, end)`.
- `cfg := worktimeConfigFromPage(h.pageConfig("manual-sync"))` (fungsi di file ini).
- Per baris:
  - `roster := rosterByKey[...]`.
  - `employeeType`: `roster.pattern()` bila roster ada; jika tidak `rec.WorkPatternType` → work pattern `employee_type` → `FIXED`; uppercase.
  - `external`: `rosterShiftExternal(*roster)` bila roster ada; jika tidak, external shift dari map.
  - `family := h.shiftFamily(external)`.
  - `isDayoff := roster != nil && (roster.IsDayoff || roster.pattern() == "OFF" || roster.pattern() == "LIBUR")`; false bila roster tidak ada.
  - `scheduleIn`: `roster.workStart()` atau shift `work_hour_start`, di-parse pada `rec.Date`; nil bila kosong.
  - `workHour := int(work_pattern.WorkDayHours.Int64) * 60` bila valid, selain itu `defaultWorkHourMinutes`.
  - `isSunday := isSundayStr(rec.Date) || (roster != nil && roster.IsSun)`.
  - `isHoliday := holidays[rec.Date] || (roster != nil && roster.IsHoliday)`.
  - `leaveCode := leaveCodeByID[rec.LeaveID]`.
  - masukkan `IsDayoff`, `IsSunday`, `IsHoliday` ke `worktimeInput`.
  - `res := computeWorktime(input, cfg)`.
  - `UPDATE att_manual_detect SET hari_kerja=?, waktu_kerja=?, overtime=?, status=?, review_status=?, updated_by=? WHERE id=?`; gagal → `failed++`, selain itu `updated++`.
- `processed = len(records)`.

`worktimeConfigFromPage(cfg map[string]any) worktimeConfig` membaca key Task 4; key yang belum ada menghasilkan zero value.

- [ ] **Step 5: Jalankan test**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestManualSyncWorktime|TestAttendanceRouteMatrix' -v`

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/attendance/manualsync_worktime_handler.go internal/modules/attendance/manualsync_worktime_integration_test.go internal/modules/attendance/module.go internal/modules/attendance/module_route_test.go
git commit -m "feat(attendance): proses hitung waktu kerja manual sync"
```

---

### Task 4: Pengaturan analisis (config + UI)

**Files:**
- Modify: `internal/modules/attendance/util.go` (`defaultsFor("manual-sync")`)
- Modify: `web/src/Pages/Admin/Attendance/Components/ManualSyncSettingsOffcanvas.vue`

**Interfaces:**
- Consumes: endpoint config `PUT /api/v1/attendance/configs/manual-sync` yang sudah ada.
- Produces: key `worktime_half_day`, `worktime_tolerance_minutes`, `late_tolerance_minutes`, `worktime_templates` yang dibaca `worktimeConfigFromPage` (Task 3).

- [ ] **Step 1: Tambah default backend**

Di `defaultsFor`, case `"manual-sync"`, tambahkan:

```go
"worktime_half_day":           false,
"worktime_tolerance_minutes":  0,
"late_tolerance_minutes":      0,
"worktime_templates":          map[string]any{},
```

- [ ] **Step 2: Tambah state dan load di offcanvas**

Di `ManualSyncSettingsOffcanvas.vue`:
- tambah ke `MANAGED_KEYS`: `worktime_half_day`, `worktime_tolerance_minutes`, `late_tolerance_minutes`, `worktime_templates`.
- state:
  ```js
  const worktime = ref({ halfDay: false, tolerance: 0, lateTolerance: 0 })
  const worktimeMatrix = ref({})
  const WORKTIME_RULES = [
    { value: '', label: 'Bawaan (rule_2)' },
    { value: 'rule_1', label: 'rule_1' },
    { value: 'rule_2', label: 'rule_2' },
    { value: 'rule_longshift', label: 'rule_longshift' },
    { value: 'rule_longshift_nolate', label: 'rule_longshift_nolate' },
    { value: 'rule_shift', label: 'rule_shift' },
    { value: 'rule_shift_nolate', label: 'rule_shift_nolate' },
  ]
  function ensureWorktimeRow(type) {
    if (!worktimeMatrix.value[type]) worktimeMatrix.value[type] = {}
    for (const fam of FAMILIES) {
      if (worktimeMatrix.value[type][fam.key] == null) worktimeMatrix.value[type][fam.key] = ''
    }
  }
  ```
- di `fetchConfig`, setelah matriks deteksi:
  ```js
  worktime.value = {
    halfDay: !!cfg.worktime_half_day,
    tolerance: Number(cfg.worktime_tolerance_minutes) || 0,
    lateTolerance: Number(cfg.late_tolerance_minutes) || 0,
  }
  worktimeMatrix.value = {}
  for (const [type, fams] of Object.entries(cfg.worktime_templates || {})) {
    worktimeMatrix.value[type] = {}
    for (const fam of FAMILIES) {
      worktimeMatrix.value[type][fam.key] = String(fams?.[fam.key] || '')
    }
  }
  ```
  Gabungkan tipe dari `cfg.worktime_templates` ke `employeeTypes` (setelah `detection_windows`), lalu panggil `ensureWorktimeRow` untuk tiap tipe. Panggil juga `ensureWorktimeRow(type)` di dalam `ensureTypeRow` yang sudah ada agar kedua matriks selalu sinkron.

- [ ] **Step 3: Simpan payload**

Di `saveConfig`, bangun `templates` hanya untuk nilai non-kosong:

```js
const worktimeTemplates = {}
for (const [type, fams] of Object.entries(worktimeMatrix.value)) {
  for (const fam of FAMILIES) {
    const rule = String(fams?.[fam.key] || '').trim()
    if (!rule) continue
    worktimeTemplates[type] ??= {}
    worktimeTemplates[type][fam.key] = rule
  }
}
```

Tambahkan ke `payload`:

```js
worktime_half_day: !!worktime.value.halfDay,
worktime_tolerance_minutes: Math.max(0, parseInt(worktime.value.tolerance) || 0),
late_tolerance_minutes: Math.max(0, parseInt(worktime.value.lateTolerance) || 0),
worktime_templates: worktimeTemplates,
```

- [ ] **Step 4: Tambah UI di sub-tab Deteksi**

Setelah blok "Karyawan per halaman" (sebelum pesan izin), tambahkan bagian:

- judul `Analisis Waktu Kerja`;
- checkbox `worktime.halfDay` — "Aktifkan perhitungan setengah hari";
- input number `worktime.tolerance` — "Toleransi kurang jam (menit)";
- input number `worktime.lateTolerance` — "Toleransi keterlambatan (menit)";
- matriks `v-for="type in employeeTypes"` dengan `v-for="fam in FAMILIES"`, `select v-model="worktimeMatrix[type][fam.key]"` berisi `WORKTIME_RULES`; label `type · fam.key`. Semua `:disabled="!canEdit"`.
- teks bantu: sel kosong memakai `rule_2`; matriks global untuk halaman ini.

- [ ] **Step 5: Verifikasi frontend**

Run: `npm --prefix web run build`

Expected: build sukses tanpa error.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/attendance/util.go web/src/Pages/Admin/Attendance/Components/ManualSyncSettingsOffcanvas.vue
git commit -m "feat(attendance): pengaturan analisis waktu kerja manual sync"
```

---

### Task 5: Mapping Push Prepare

**Files:**
- Modify: `internal/modules/attendance/manualsync.go`
- Modify: `internal/modules/attendance/manualsync_push_prepare_integration_test.go`

**Interfaces:**
- Consumes: `manualDetectRow.Status/ReviewStatus/Overtime` (Task 1).
- Produces: `att_prepares.status`, `att_prepares.review_status`, `att_prepares.lm`, `lm_count`, `overtime`, `overtime_count` terisi sesuai §13.

- [ ] **Step 1: Tulis test gagal**

Tambahkan ke `manualsync_push_prepare_integration_test.go`:

```go
func TestManualSyncPushPrepareMapsAnalysis(t *testing.T)
func TestManualSyncPushPrepareWarnsWhenNotComputed(t *testing.T)
```

- Test 1: fixture `f.date` adalah hari kerja (bukan Minggu/holiday). Set `status='lembur'`, `review_status='over_hour'`, `overtime=90`. Push satu karyawan. Assert `att_prepares.status='lembur'`, `review_status='over_hour'`, `overtime=90`, `lm=0`, `overtime_count=0`.
- Test 1b: baris kedua pada tanggal Minggu `2099-04-05` (di dalam periode), set `overtime=120`, `status='lembur'`. Push. Assert `lm=120`, `lm_count=0`, `overtime=0`.
- Test 2: biarkan `status` NULL; push; assert `success=true`, `status` hasil derivasi lama (`hadir`), dan `message` mengandung `"belum dihitung"`.

- [ ] **Step 2: Jalankan test, pastikan gagal**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestManualSyncPushPrepareMapsAnalysis|TestManualSyncPushPrepareWarns' -v`

Expected: FAIL.

- [ ] **Step 3: Implementasi**

Di `manualSyncPushPrepare`:
- tambah `holidays := h.holidaySet(startDate, endDate)` sebelum loop.
- ganti blok penentuan status:

```go
attStatus := ""
if rec.Status.Valid && strings.TrimSpace(rec.Status.String) != "" {
	attStatus = rec.Status.String
} else {
	// derivasi lama sebagai fallback
	attStatus = "absent"
	if rec.CheckIn.Valid || rec.CheckOut.Valid {
		attStatus = "hadir"
	}
	if leaveCode != "" {
		attStatus = leaveCode
	} else if offDay {
		attStatus = "off"
	}
	missingAnalysis++
}
review := rec.ReviewStatus
if review == "" {
	review = "perhatian"
}
```

Pertahankan perilaku lama: bila `leaveCode != ""`, `ci`/`co` dikosongkan. `offDay` tetap dihitung seperti sekarang.

- hapus blok lama `review := "cek"` + `switch rec.Status` (sudah digantikan `review := rec.ReviewStatus`).
- deklarasikan `missingAnalysis := 0` sebelum loop.
- hitung bucket:

```go
ov := 0
if rec.Overtime.Valid {
	ov = int(rec.Overtime.Int64)
}
isSunday := isSundayStr(rec.Date)
isHoliday := holidays[rec.Date]
lm, lmCount, overtime, overtimeCount := 0, 0, 0, 0
if isSunday || isHoliday {
	lm = ov
} else {
	overtime = ov
}
```

- `updatePreparedRow` memakai `"lm": lm, "lm_count": lmCount, "overtime": overtime, "overtime_count": overtimeCount`.
- INSERT menambah kolom `lm, lm_count, overtime, overtime_count` beserta nilainya.
- setelah pesan sukses, bila `missingAnalysis > 0`: `msg += sprintf(" %d baris belum dihitung.", missingAnalysis)`.

- [ ] **Step 4: Jalankan test**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/ -run 'TestManualSyncPushPrepare' -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/manualsync.go internal/modules/attendance/manualsync_push_prepare_integration_test.go
git commit -m "feat(attendance): push prepare memakai hasil analisis waktu kerja"
```

---

### Task 6: Tabel Manual Sync + modal Hitung Waktu Kerja

**Files:**
- Create: `web/src/Pages/Admin/Attendance/Components/WorktimeModal.vue`
- Modify: `web/src/Pages/Admin/Attendance/ManualSync.vue`

**Interfaces:**
- Consumes: `POST /api/v1/attendance/manual-sync/worktime` (Task 3); field response `hari_kerja`, `waktu_kerja`, `overtime`, `status`, `review_status` (Task 1).
- Produces: UI kolom analisis, dropdown `hari_kerja`, tombol & modal Hitung Waktu Kerja.

- [ ] **Step 1: Buat `WorktimeModal.vue`**

Salin struktur `LengkapiModal.vue`, dengan perubahan:
- judul `"Hitung Waktu Kerja — Pilih Karyawan"`;
- teks bantu: proses menghitung ulang hari kerja, waktu kerja, overtime, status, review; nilai lama ditimpa;
- tidak ada checkbox `lengkapiAbsen`;
- `process()` POST `/api/v1/attendance/manual-sync/worktime` dengan `period_id`, `work_base_id`, `start_date`, `end_date`, `employee_ids: ids`, dan `group_codes` bila `props.groupCodes` tidak kosong;
- emit `processed` dengan `{ message: res.message, stats: res.stats }`.

- [ ] **Step 2: Tambah state & import di ManualSync.vue**

- import `WorktimeModal`.
- `const isWorktimeOpen = ref(false)`.
- `openWorktimeModal()` — validasi periode/rentang/work base + `confirmDiscardUnsaved('Hitung Waktu Kerja')`; set `isWorktimeOpen = true`.
- `onWorktimeProcessed(payload)` — tutup modal, muat ulang `loadDataInternal(currentPage.value)` bila `hasLoaded`, lalu `showBanner({ success: true, message: payload.message })`.
- pasang `<WorktimeModal ... :group-codes="lengkapiGroupCodes" @processed="onWorktimeProcessed" @close="isWorktimeOpen = false" />`.

- [ ] **Step 3: Tambah tombol toolbar**

Di antara tombol Lengkapi dan pencarian:

```html
<BaseButton variant="secondary" :disabled="!selectedPeriod || !activeWorkBaseId || !canSync" @click="openWorktimeModal">
  <template #icon-left><i class="bx bx-time-five text-base"></i></template>
  Hitung Waktu Kerja
</BaseButton>
```

- [ ] **Step 4: Tambah `hariKerja` ke selection state**

- `getSel` menambah `hariKerja: ''`.
- `snapSel` menambah `hariKerja: sel.hariKerja`.
- `isRowDirty` menambah perbandingan `sel.hariKerja !== init.hariKerja`.
- `initRowSelection`: `sel.hariKerja = row.hari_kerja == null ? '' : String(row.hari_kerja)`.
- `buildHariKerja(sel)`: `sel.hariKerja === '' ? null : Number(sel.hariKerja)`.

- [ ] **Step 5: Kirim `hari_kerja` saat save**

Di `saveRow` dan `saveAll`, setiap item menambah `hari_kerja: buildHariKerja(sel)`.

Setelah sukses:
- `row.status = null; row.waktu_kerja = null; row.overtime = null;`
- `row.hari_kerja = buildHariKerja(sel)`.
- `row.review_status = (hasIn && hasOut) ? 'lengkap' : 'perhatian'`.
- `sel._initial = snapSel(sel)`.

- [ ] **Step 6: Tambah kolom tabel**

Di `<thead>` setelah "Auto Detect" dan sebelum "Action":

```html
<th>Hari Kerja</th>
<th>Waktu Kerja</th>
<th>Overtime</th>
<th>Status</th>
<th>Review</th>
```

Di `<tbody>` setelah sel Auto Detect:

```html
<td>
  <select :value="getSel(row.id).hariKerja"
    class="ui-select w-20 text-xs py-1"
    @change="getSel(row.id).hariKerja = $event.target.value">
    <option value="">—</option>
    <option value="-1">-1</option>
    <option value="0">0</option>
    <option value="0.5">0.5</option>
    <option value="1">1</option>
  </select>
</td>
<td class="text-xs whitespace-nowrap">{{ row.waktu_kerja == null ? '—' : row.waktu_kerja + ' mnt' }}</td>
<td class="text-xs whitespace-nowrap">{{ row.overtime == null ? '—' : row.overtime + ' mnt' }}</td>
<td>
  <span class="ui-badge" :class="statusBadgeClass(row.status)">{{ statusLabel(row.status) }}</span>
</td>
<td>
  <span class="ui-badge" :class="reviewBadgeClass(row.review_status)">{{ reviewLabel(row.review_status) }}</span>
</td>
```

- [ ] **Step 7: Perbarui helper badge & warna baris**

- `rowStatusBg`: `row.review_status === 'lengkap'` → success, `'perhatian'` → warning; `over_hour`/`under_hour` → warning; `is_sunday`/`is_holiday` tetap danger.
- `statusBadgeClass(status)`: `hadir` success, `lembur` info, `off` neutral, `absent` danger, `izin`/`sakit`/`cuti` info, default neutral.
- `statusLabel`: map `hadir`→Hadir, `off`→Off, `lembur`→Lembur, `absent`→Absen, `izin`→Izin, `sakit`→Sakit, `cuti`→Cuti, null→`—`.
- `reviewBadgeClass(review)`: `lengkap` success, `perhatian` warning, `over_hour`/`under_hour` info, default neutral.
- `reviewLabel(review)`: `lengkap`→Lengkap, `perhatian`→Perhatian, `over_hour`→Over hour, `under_hour`→Under hour, null→`—`.
- Hapus pemakaian `row.status` lama untuk badge review.

- [ ] **Step 8: Verifikasi frontend**

Run: `npm --prefix web run build`

Expected: build sukses.

- [ ] **Step 9: Commit**

```bash
git add web/src/Pages/Admin/Attendance/ManualSync.vue web/src/Pages/Admin/Attendance/Components/WorktimeModal.vue
git commit -m "feat(attendance): tampilan analisis dan modal hitung waktu kerja"
```

---

### Task 7: Verifikasi menyeluruh

**Files:** tidak ada perubahan kode.

- [ ] **Step 1: Build & vet Go**

Run: `go build ./... && go vet ./...`

Expected: tanpa error.

- [ ] **Step 2: Unit test**

Run: `go test ./...`

Expected: PASS.

- [ ] **Step 3: Integration test attendance**

Run: `HRIS_ATT_IT=1 go test ./internal/modules/attendance/... -v`

Expected: PASS. Bila DB dev belum dimigrasi, ulangi Task 1 Step 2.

- [ ] **Step 4: Build frontend**

Run: `npm --prefix web run build`

Expected: sukses.

- [ ] **Step 5: Commit sisa (bila ada)**

```bash
git add -A
git commit -m "chore(attendance): verifikasi analisis kehadiran"
```

---

## Catatan eksekusi

- Urutan wajib: Task 1 → 2 → 3 → 4 → 5 → 6. Task 4 dan 5 boleh dikerjakan paralel setelah Task 3, tetapi UI Task 6 membutuhkan Task 3 & 4.
- Script migration dijalankan **sekali** pada database dev; jangan jalankan ulang setelah kolom berubah.
- Setelah Task 1, `status` di `att_manual_detect` bukan lagi review status. Jangan ada query lama yang masih memakainya untuk badge review.
