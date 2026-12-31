# Engine Supervisor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Membangun engine Supervisor dengan tabel `spv_*` sendiri di database yang sama, tarik data dari Core (manual + otomatis tengah/akhir periode) dengan penyesuaian HR yang dipertahankan, aturan hitungan Supervisor, audit log khusus Supervisor, dan route `/api/v1/supervisor/...` yang dipakai halaman Supervisor.

**Architecture:** Satu paket Go baru `internal/modules/supervisor` (file per tanggung jawab) dengan repository GORM langsung ke tabel `spv_*`; Core hanya dibaca. Sync service membaca Core lalu upsert ke snapshot `spv_*` dengan aturan merge (baris `is_hr_modified=1` dipertahankan). Setiap penulisan memanggil audit writer (`spv_audit_logs`). Modul di-mount di `internal/router/router.go` dengan guard permission string legacy Supervisor yang sudah ada di seed.

**Tech Stack:** Go (chi, GORM/MySQL), Vue 3 (Vite, `web/`), SQL migrasi manual di `scripts/`.

**Spec:** `docs/superpowers/specs/2026-12-31-engine-supervisor-design.md`

## Global Constraints

- Database tetap satu; semua tabel Supervisor berawalan `spv_` dan punya `work_base_id`; **tidak ada FK ke tabel Core**; Core tidak boleh ditulis dari engine Supervisor.
- Migrasi SQL manual: file `scripts/2027-01-01-engine-supervisor.sql`, dan `internal/provision/sql/schema.sql` diperbarui; tidak ada AutoMigrate. `supervisor_att_snapshot` dihapus; 4 tabel warisan `supervisor_*` lain dibiarkan (keputusan database user).
- Respons error API `{"message": "..."}`; data sukses `{"data": ...}` untuk endpoint sistem; auth Bearer; route Supervisor wajib `d.Auth.RequireAuth` + `auth.RequireManagementReadOnly` + guard permission per area.
- Audit log wajib untuk semua create/update/delete/pull/import/calculate pada `spv_*`: simpan `actor_user_id` asli; tampilan UI `superadmin` → `hrbranch`; lihat/ekspor/print tidak dicatat.
- Tarik ulang (manual "Update Data" atau otomatis) tidak boleh menimpa baris `is_hr_modified=1`; baris baru dari Core di-insert; baris Core yang sudah dihapus tidak menghapus baris HR.
- Aturan Supervisor: remap shift keluarga S (`S/MK/S1/S2/S3/MS/MSS`) → Senin–Jumat 14:50–22:50, Sabtu 12:50–18:50; lembur hari kerja maks 180 menit; lembur Minggu/holiday dihapus (masuk `lm` bila relevan); hitungan payroll sama dengan Core dan BPJS/PPh disimpan di `spv_payroll_snapshoot`.
- Attendance: `spv_att_snapshoot` satu-satunya sumber (pengganti `attendance_autologs`); mode `.bin` = perhitungan asli dari data Core; mode `.excel` = scanlog mentah hanya untuk demo per `work_base + pay_period`.
- THR, master data, BPJS/PPh karyawan, kompensasi: read-only dari Core. Tidak ada modul Laporan di Supervisor.
- Setelah perubahan frontend: `cd web && npm run build` sukses. Jangan commit `.env`, `dist/`, `update-staging/`.

## Review Focus

- Re-pull tidak menimpa penyesuaian HR (`is_hr_modified=1`) pada employee, contract, roster, leave, attendance; baris non-HR ikut berubah.
- Import Excel per `work_base + periode` tidak bocor ke work_base/periode lain; `.bin` menghitung ulang scope itu dari Core dan mengganti data Excel.
- Batas hitungan: lembur kerja > 180 menit dipotong, lembur Minggu/holiday hilang, jam shift S-family dipakai konsisten di attendance dan payroll.
- Audit log: semua write tercatat dengan user asli; respons/UI menampilkan `hrbranch` untuk superadmin; user non-superadmin tidak tersamar.
- Read-only: route shared hanya GET; manajemen (management) ditolak 403 pada semua mutasi; Supervisor tidak bisa menulis tabel Core.
- Kegagalan di tengah Update Data / import tidak meninggalkan data setengah jadi (transaksi per scope).

---

### Task 1: Migrasi tabel `spv_*`, schema provisioning, dbpolicy

**Files:**
- Create: `scripts/2027-01-01-engine-supervisor.sql`
- Modify: `internal/provision/sql/schema.sql`
- Modify: `internal/provision/provision_test.go` (jumlah tabel 118 → 125)
- Modify: `internal/platform/dbpolicy/policy.go`
- Test: `internal/platform/dbpolicy/policy_test.go` (atau tambah di file test yang ada)

**Interfaces:**
- Tabel: `spv_employee`, `spv_employee_contract`, `spv_wp_shift`, `spv_schedule_roster`, `spv_leave_request`, `spv_att_snapshoot`, `spv_payroll_snapshoot`, `spv_audit_logs`.
- Kolom audit umum di 7 tabel data (bukan `spv_audit_logs`): `id`, `uuid`, `work_base_id`, `is_hr_modified TINYINT(1) DEFAULT 0`, `hr_modified_by`, `hr_modified_at`, `created_by`, `updated_by`, `created_at`, `updated_at`, `deleted_at`.
- Kunci unik: `spv_employee (work_base_id,pay_period_id,employee_id)`, `spv_employee_contract (work_base_id,source_contract_id)` + index `(work_base_id,employee_id,start_date)`, `spv_wp_shift (work_base_id,record_type,code)`, `spv_schedule_roster (work_base_id,employee_id,date)`, `spv_att_snapshoot (work_base_id,employee_id,date)`, `spv_payroll_snapshoot (work_base_id,pay_period_id,employee_id,segment)` dengan `segment NOT NULL DEFAULT ''`, `spv_leave_request` index `(work_base_id,employee_id,start_date)`.

- [ ] **Step 1:** Buat migrasi SQL yang `DROP TABLE IF EXISTS supervisor_att_snapshot` lalu membuat 8 tabel. Kolom minimal:
  - `spv_employee`: `pay_period_id`, `employee_id`, `employee_code`, `nip`, `name`, `gender`, `department_id`, `department_name`, `position_id`, `position_name`, `join_date`, `employment_status`, `contract_status`, `bank_name`, `bank_account_number`, `bank_account_name`, `npwp`, `ptkp`, `group_code`, `group_name`, `group_component LONGTEXT` (JSON), `gaji_pokok`, `premi`, `tj_masa_kerja`, `tunjangan` (DECIMAL 15,2).
  - `spv_employee_contract`: `pay_period_id NULL`, `employee_id`, `employee_code`, `name`, `source_contract_id`, `contract_number`, `contract_type`, `contract_status`, `start_date`, `end_date`, `is_latest TINYINT(1)`, `notes`.
  - `spv_wp_shift`: `record_type VARCHAR(20)` (`work_pattern`|`shift`), `source_id`, `code`, `name`, `work_pattern_type`, `external_code`, `work_hour_start TIME`, `work_hour_end TIME`, `break_start TIME`, `break_end TIME`, `details LONGTEXT` (JSON detail pola), `is_active TINYINT(1)`.
  - `spv_schedule_roster`: `pay_period_id`, `employee_id`, `employee_code`, `name`, `date`, `work_pattern_id`, `work_pattern_code`, `shift_id`, `shift_code`, `external_code`, `original_shift_code`, `original_work_hour_start`, `original_work_hour_end`, `work_hour_start`, `work_hour_end`, `is_remapped`, `is_sun`, `is_sat`, `is_holiday`, `is_half_day`, `source VARCHAR(20) DEFAULT 'core'`, `notes`.
  - `spv_leave_request`: `leave_period_id`, `employee_id`, `employee_code`, `name`, `leave_type_id`, `leave_type_code`, `leave_type_name`, `start_date`, `end_date`, `days_requested DEC(8,2)`, `sisa_cuti DEC(8,2) NULL`, `saldo_rekap DEC(8,2) NULL`, `reason TEXT`, `note LONGTEXT`, `status VARCHAR(30)`, `approved_by`, `approved_at`, `rejection_reason TEXT`, `source_id`.
  - `spv_att_snapshoot`: `pay_period_id`, `employee_id`, `employee_code`, `name`, `date`, `roster_id`, `check_in DATETIME NULL`, `check_out DATETIME NULL`, `actual_in DATETIME NULL`, `actual_out DATETIME NULL`, `status VARCHAR(30)`, `late_duration INT`, `early_leave_duration INT`, `lembur INT`, `lembur_calc DEC(8,2)`, `lm INT`, `lm_calc DEC(8,2)`, `holiday_overtime INT`, `deduct_attendance INT`, `deduct_day DEC(8,2) NULL`, `izin_duration INT`, `sakit_duration INT`, `is_leave`, `leave_id`, `is_half_day`, `is_sat`, `is_sun`, `is_holiday`, `scan_count INT`, `notes TEXT`, `metadata LONGTEXT`, `data_source VARCHAR(20) NOT NULL DEFAULT 'core'` (`core`|`excel`).
  - `spv_payroll_snapshoot`: `pay_period_id`, `employee_id`, `segment VARCHAR(10) NOT NULL DEFAULT ''`, `section`, `group_codes LONGTEXT`, `employee_code`, `employee_name`, `gender`, `department_name`, `position_name`, `join_date`, `bank_name`, `bank_account_number`, `bank_account_name`, `gaji_pokok`, `premi`, `tj_masa_kerja`, `tunjangan`, `hari_kerja`, `deduct_day`, `lm`, `lm_count`, `lembur_count`, `gaji`, `upah_lembur`, `premi_hadir`, `revisi`, `gaji_kotor`, `bpjs_tk`, `bpjs_ks`, `bpjs_pen`, `pph`, `cashbon`, `pot_kehadiran`, `pblt`, `gaji_bersih`, `status VARCHAR(20) DEFAULT 'draft'`, `notes`.
  - `spv_audit_logs`: `uuid`, `work_base_id`, `pay_period_id NULL`, `batch_id CHAR(36) NULL`, `actor_user_id`, `actor_name`, `actor_display`, `actor_is_superadmin`, `action VARCHAR(30)`, `table_name`, `record_id`, `record_uuid`, `source VARCHAR(30)`, `old_values LONGTEXT`, `new_values LONGTEXT`, `notes TEXT`, `ip_address`, `user_agent`, `created_at`; index `(work_base_id, created_at)` dan `(table_name, record_id)`.
- [ ] **Step 2:** Salin definisi yang sama ke `internal/provision/sql/schema.sql` (hapus blok `supervisor_att_snapshot`, tambahkan 8 tabel) dan ubah `Tables: 118` → `125` di `provision_test.go`.
- [ ] **Step 3:** Daftarkan 8 tabel di `dbpolicy.DefaultRegistry()` sebagai `OwnerSupervisor` (ReadAll false untuk `spv_*`, tanpa RowKey). Tambah test: `CheckWrite(OwnerSupervisor, "employees", nil)` → `ErrForbidden`; `CheckWrite(OwnerCore, "spv_employee", nil)` → `ErrForbidden`; `CheckRead(OwnerSupervisor, "departments", nil)` → nil.
- [ ] **Step 4:** Verifikasi `go test ./internal/platform/dbpolicy ./internal/provision` dan `go build ./...`.
- [ ] **Step 5:** Commit.

### Task 2: Scaffold modul, guard permission, helper konteks

**Files:**
- Create: `internal/modules/supervisor/module.go`
- Create: `internal/modules/supervisor/helpers.go`
- Create: `internal/modules/supervisor/module_route_test.go`
- Modify: `internal/router/router.go` (panggil `supervisor.Mount(r, d)`)

**Interfaces:**
- `type handler struct { deps *core.Deps }`, `func Mount(r chi.Router, d *core.Deps)`.
- Helper: `resolveWorkBase(w, h, rawID) (workBase, bool)` (validasi `work_bases` aktif & `deleted_at IS NULL`), `resolvePeriod(w, h, rawID) (payPeriod, bool)`, `actorFrom(r) *auth.User`, `auditEntry` dipakai Task 3.
- Permission helper route: `view(perm string)`, `write(perm string)` membungkus `auth.RequirePermission(perm)`; semua di bawah `r.Group` dengan `d.Auth.RequireAuth` dan `auth.RequireManagementReadOnly`.

- [ ] **Step 1:** Tulis `module_route_test.go`: `Mount` tanpa DB mendaftarkan group `/api/v1/supervisor/...`; route awal Task ini hanya `GET /api/v1/supervisor/health` (butuh permission `view supervisor dashboard`). Test: route persis terdaftar; tanpa token → 401; user V-only (`view supervisor dashboard`) GET health → 200; POST update-data (nanti) 403 untuk management.
- [ ] **Step 2:** Implement `Mount`, helper response (`json`, `err`, `validation` via `httpx`), dan `resolveWorkBase`/`resolvePeriod` (query tabel Core read-only). Mount di `router.New`.
- [ ] **Step 3:** Jalankan `go test ./internal/modules/supervisor ./internal/router`.
- [ ] **Step 4:** Commit.

### Task 3: Audit log Supervisor dan penyamaran `hrbranch`

**Files:**
- Create: `internal/modules/supervisor/audit.go`
- Test: `internal/modules/supervisor/audit_test.go`

**Interfaces:**
- `type auditEntry struct { WorkBaseID int64; PayPeriodID *int64; Actor *auth.User; Action, Table string; RecordID int64; RecordUUID, BatchID, Source string; OldValues, NewValues map[string]any; IP, UserAgent string }`
- `func (h *handler) writeAudit(tx *gorm.DB, e auditEntry) error` — menulis ke `spv_audit_logs`; `actor_display` = `maskActor(e.Actor)`; `actor_user_id` dan `actor_name` tetap asli; `old_values`/`new_values` JSON; `actor_is_superadmin` disimpan.
- `func maskActor(u *auth.User) string` — jika `u.IsSuperadmin` → `"hrbranch"`, selain itu nama user.
- `func diffMap(oldRow, newRow map[string]any) (old, new map[string]any)` — hanya kolom berubah.

- [ ] **Step 1:** Unit test `TestMaskActorSuperadminHRBranch` (superadmin → `hrbranch`; user biasa → namanya) dan `TestAuditEntryBuildsRealActorAndDisplay` (entry menyimpan user id asli, display `hrbranch`, old/new JSON benar).
- [ ] **Step 2:** Implement `writeAudit` + `diffMap`; pastikan JSON menyimpan angka/string dengan benar (gunakan `encoding/json`).
- [ ] **Step 3:** Jalankan test; commit.

### Task 4: Tarik data Core → snapshot dengan merge HR

**Files:**
- Create: `internal/modules/supervisor/sync.go`
- Create: `internal/modules/supervisor/sync_test.go`
- Modify: `internal/modules/supervisor/module.go` (route `POST /api/v1/supervisor/update-data`, permission `manage supervisor data`)

**Interfaces:**
- `type pullScope struct { WorkBaseID int64; PayPeriodID int64 }`
- `type pullResult struct { BatchID string; Inserted, Updated, Skipped int }`
- `func (h *handler) pullScope(ctx context.Context, tx *gorm.DB, scope pullScope, source string, actor *auth.User) (pullResult, error)`
- `mergeDecision(existingIsHRModified bool, exists bool) string` → `"insert" | "update" | "skip"` (pure).

- [ ] **Step 1:** Unit test merge: `mergeDecision(true, true) == "skip"`, `mergeDecision(false, true) == "update"`, `mergeDecision(false, false) == "insert"`.
- [ ] **Step 2:** Implement `pullScope` (satu transaksi; batch UUID; baca Core read-only):
  - `spv_employee`: dari `employees` yang aktif di periode/work_base (pakai `domain.ActiveEmployeesInPeriod` / `employee_period_members`) + group/gaji; upsert kecuali `is_hr_modified=1`.
  - `spv_employee_contract`: dari `employee_contracts` karyawan scope; isi `source_contract_id`, status kontrak Core.
  - `spv_wp_shift`: dari `sch_shifts` + `sch_work_patterns` (+ detail) per branch (work pattern/shift tidak per work_base; simpan untuk setiap work_base yang diproses), upsert yang belum `is_hr_modified=1`.
  - `spv_schedule_roster`: dari `sch_employee_shift_rosters` periode+work_base; terapkan remap S-family (lihat Task 8) saat menulis `work_hour_start/end`, isi `original_*`, `is_remapped`.
  - `spv_leave_request`: dari `leave_requests` approved/pending relevan periode/work_base; salin field + `sisa_cuti`/`saldo_rekap` dari saldo Core bila tersedia; skip HR-modified.
  - Catat ringkasan batch di `spv_audit_logs` (action `PULL`, source `manual`/`auto`/`core_sync`, batch_id).
  - Bila error: rollback seluruh transaksi; tidak ada perubahan parsial.
- [ ] **Step 3:** Tambah route `POST /api/v1/supervisor/update-data` (body `work_base_id`, `pay_period_id`) memanggil `pullScope(... "manual" ...)`; respons `{"data": {"batch_id", "inserted", "updated", "skipped"}}`; test handler: management POST → 403; V-only POST → 403; user dengan `manage supervisor data` → 200.
- [ ] **Step 4:** Integration test (gated `HRIS_SUPERVISOR_IT=1`) atau test dengan DB dev: seed karyawan Core dengan `spv_employee` baris `is_hr_modified=1` → pull tidak menimpa; baris biasa berubah; karyawan Core tanpa baris → insert; scope work_base lain tidak tersentuh. Tambah test rollback: paksa error di tengah `pullScope` (mis. lewat hook/baris invalid) → tidak ada baris baru/berubah tersisa dan tidak ada audit batch sukses.
- [ ] **Step 5:** `go test ./internal/modules/supervisor`, commit.

### Task 5: Tarik data otomatis tengah dan akhir periode

**Files:**
- Create: `internal/modules/supervisor/scheduler.go`
- Test: `internal/modules/supervisor/scheduler_test.go`
- Modify: `cmd/hris/main.go` (start/stop scheduler goroutine)

**Interfaces:**
- `type syncTrigger struct { PeriodID int64; WorkBaseID int64; Kind string; Key string }` (`Kind` = `mid`|`end`, `Key` = `"<periodID>:<workBaseID>:<kind>:<YYYY-MM-DD>"`).
- `func dueTriggers(now time.Time, periods []payPeriod, workBaseIDs []int64) []syncTrigger` — pure; `mid` = `start_date + (end_date-start_date)/2` (tanggal), `end` = `end_date`; hanya periode dengan `deleted_at IS NULL`.
- `func (h *handler) StartAutoSync(ctx context.Context)` — ticker harian (cek tiap jam; due bila `now` tanggal cocok dan belum ada `spv_audit_logs` untuk `Key`); panggil `pullScope(..., "auto", nil)` untuk tiap work_base aktif; error dicatat ke log, tidak crash.

- [ ] **Step 1:** Unit test `dueTriggers`: definisi `mid = start_date + floor((end_date-start_date)/2)` hari. Periode `2026-12-25..2027-01-24` (selisih 30 hari) → `mid = 2027-01-09`, `end = 2027-01-24`; `now` di tanggal lain → kosong; tanggal `mid` dan `end` menghasilkan key berbeda.
- [ ] **Step 2:** Test dedupe: bila `spv_audit_logs` sudah punya baris `batch_id` key yang sama (atau metadata source auto + key), trigger dilewati.
- [ ] **Step 3:** Implement scheduler; panggil `go sup.StartAutoSync(ctx)` di `main` setelah router siap, batalkan saat shutdown. `Mount` menyimpan handler? Tambah `func NewScheduler(d *core.Deps) *Scheduler` agar `main` bisa start tanpa handler HTTP.
- [ ] **Step 4:** `go test ./internal/modules/supervisor ./cmd/hris`, commit.

### Task 6: API Employee dan Contract (snapshot `spv_employee`, `spv_employee_contract`)

**Files:**
- Create: `internal/modules/supervisor/employee.go`, `internal/modules/supervisor/contract.go`
- Modify: `internal/modules/supervisor/module.go`
- Test: `internal/modules/supervisor/employee_test.go`, `contract_test.go`

**Interfaces:** (permission: read `view supervisor employees`/`view supervisor contracts`; write `create/edit/delete supervisor employees`, `manage supervisor contracts`, `import supervisor contracts`, `pay supervisor contracts`)
- `GET /api/v1/supervisor/employee-data/karyawan?work_base_id=&pay_period_id=&search=&page=&per_page=` → `{data, meta, stats}` dari `spv_employee`.
- `GET /api/v1/supervisor/employee-data/karyawan/stats`, `GET/PUT/DELETE /karyawan/{id}`, `POST /karyawan` (tambah manual HR; set `is_hr_modified=1`), `PATCH /karyawan/{id}/deactivate` (set status, HR-modified), `GET /karyawan/export`, `GET /karyawan/{id}/salary-components` (dari `spv_employee`), `GET /karyawan/{id}/families` (read-only dari tabel Core bersama; tidak ada tulis keluarga di Supervisor).
- `GET/POST /karyawan/{id}/contracts`, `GET/PUT/DELETE /karyawan/{id}/contracts/{cid}`, `PATCH .../mark-paid` & `mark-unpaid` (update `spv_employee_contract`, HR-modified + audit), `GET /karyawan/contracts/stats`, `POST /karyawan/contracts/import` (import Excel kontrak ke `spv_employee_contract`, HR-modified; format mengikuti aplikasi lama `SupervisorContractController`).
- Semua endpoint list wajib `work_base_id` (validasi lewat `resolveWorkBase`); `pay_period_id` opsional/filter; semua tulis memanggil `writeAudit`.

- [ ] **Step 1:** Unit test helper `parseEmployeeFilter` (work_base wajib, default paging) dan `applyEmployeeUpdate` (hanya field yang diizinkan; set `is_hr_modified`).
- [ ] **Step 2:** Implement handler employee + contract (list/stat/show/update/create/delete/deactivate + contract CRUD/mark/import); kontrak menyalin perilaku lama `app/Modules/Supervisor/Controllers/Api/V1/SupervisorContractController.php` sebatas field snapshot.
- [ ] **Step 3:** Test route matrix + guard: tanpa work_base → 422; beda work_base tidak saling terlihat; management PUT/POST/DELETE → 403; user `view supervisor employees` GET → 200.
- [ ] **Step 4:** Test audit: update employee menghasilkan baris `spv_audit_logs` action `UPDATE`, old/new berisi field berubah, `actor_display = "hrbranch"` untuk superadmin.
- [ ] **Step 5:** `go test ./internal/modules/supervisor`, commit.

### Task 7: API Karyawan Group (group ada di `spv_employee`)

**Files:**
- Create: `internal/modules/supervisor/group.go`
- Modify: `internal/modules/supervisor/module.go`
- Test: `internal/modules/supervisor/group_test.go`

**Interfaces:** permission `manage supervisor employee grouping` (GET boleh `view supervisor employees` atau grouping; ikuti `ROUTE_PERMISSIONS`):
- `GET /api/v1/supervisor/employee-data/karyawan-group?work_base_id=&pay_period_id=&year=&month=` → daftar karyawan + `group_code`/`group_name`/`group_component`.
- `POST /karyawan-group` (tambah/edit group pada `spv_employee`, HR-modified), `POST /karyawan-group/bulk-update`, `POST /preview-import`, `POST /import`, `GET /template`, `GET /options`, `DELETE /karyawan-group/{employee_id}` (hapus group di snapshot).

- [ ] **Step 1:** Test parsing `group_component` JSON dan aturan: group code harus ada di `employee_group_masters` Core (read-only); bulk update mempertahankan baris lain.
- [ ] **Step 2:** Implement endpoints; semua tulis set `is_hr_modified=1` + audit.
- [ ] **Step 3:** Test guard + audit + build; commit.

### Task 8: API Schedule, `spv_wp_shift`, `spv_schedule_roster`, dan remap shift

**Files:**
- Create: `internal/modules/supervisor/schedule.go`, `internal/modules/supervisor/remap.go`
- Modify: `internal/modules/supervisor/module.go`, `internal/modules/supervisor/sync.go` (pakai remap saat pull roster)
- Test: `internal/modules/supervisor/remap_test.go`, `schedule_test.go`

**Interfaces:**
- `func remapShift(externalCode string, date time.Time, start, end string) (newStart, newEnd string, remapped bool)` — keluarga S (`S, MK, S1, S2, S3, MS, MSS`, case-insensitive) → Sabtu `12:50`–`18:50`, hari lain `14:50`–`22:50`; selain itu nilai asli.
- Routes permission `manage supervisor work schedules`, `manage supervisor shifts`, `manage roster autolog`, read `view` setara:
  - `GET/POST/PUT/DELETE /api/v1/supervisor/schedule/work-patterns` (+ `/{id}`) → `spv_wp_shift record_type='work_pattern'`; `GET /schedule/work-pattern-types` read-only Core.
  - `GET/POST/PUT/DELETE /api/v1/supervisor/schedule/shifts` → `record_type='shift'`.
  - `GET /api/v1/supervisor/schedule/roster?work_base_id=&pay_period_id=&start_date=&end_date=`, `POST /schedule/roster/update` (edit baris roster HR-modified), `POST /schedule/roster/generate`, `POST /schedule/roster/import`.
  - `GET /api/v1/supervisor/attendance/roster` dipakai halaman Roster Autolog → baca `spv_schedule_roster`; `POST /attendance/roster/adjustment`, `/holiday`, `/update-schedule`, `/update` menulis `spv_schedule_roster` (HR-modified + audit).

- [ ] **Step 1:** Unit test remap: `S` weekday → `14:50`/`22:50`; `MK` Sabtu → `12:50`/`18:50`; `P` tetap; `S` Minggu mengikuti aturan "hari lain" atau tetap sesuai aplikasi lama (ikuti `AttendanceImportService`: selain Sabtu → 14:50–22:50).
- [ ] **Step 2:** Implement remap + endpoints work pattern/shift (CRUD pada `spv_wp_shift`; perubahan HR tidak ditimpa pull).
- [ ] **Step 3:** Implement roster endpoints; generate/import memakai `spv_wp_shift` + karyawan `spv_employee`; semua tulis HR-modified + audit.
- [ ] **Step 4:** Test: roster hasil pull dari Core dengan shift `S` tersimpan `is_remapped=1` jam 14:50–22:50; HR edit roster dipertahankan setelah pull ulang; work_base terisolasi.
- [ ] **Step 5:** `go test ./internal/modules/supervisor`, commit.

### Task 9: API snapshot Cuti (`spv_leave_request`)

**Files:**
- Create: `internal/modules/supervisor/leave.go`
- Modify: `internal/modules/supervisor/module.go`
- Test: `internal/modules/supervisor/leave_test.go`

**Interfaces:** permission read `view leave`; write `manage supervisor data` (atau `cancel leave` untuk batalkan; pilih `manage supervisor data`):
- `GET /api/v1/supervisor/leave/requests?work_base_id=&leave_period_id=&status=&search=&page=` → `{data, meta}` dari `spv_leave_request`.
- `POST /leave/requests` (tambah snapshot HR), `PUT /leave/requests/{id}`, `DELETE /leave/requests/{id}`; `GET /leave/requests/recap?work_base_id=&leave_period_id=` (agregat saldo: `saldo_awal`, `terpakai`, `saldo_rekap` dari `spv_leave_request`), `GET /leave/export/requests`.
- `GET /leave/periods`, `/leave/types`, `/leave/policies` → baca Core read-only (dipakai dropdown); tidak ada endpoint approve/bulk-approve/bulk-reject/generate-quota di Supervisor.

- [ ] **Step 1:** Unit test recap saldo: beberapa baris cuti approved mengurangi `sisa_cuti`; HR-added row ikut terhitung; filter work_base.
- [ ] **Step 2:** Implement handler + audit; tolak `approve`/`generate` path (tidak di-mount).
- [ ] **Step 3:** Test route matrix, work_base isolation, management 403.
- [ ] **Step 4:** `go test ./internal/modules/supervisor`, commit.

### Task 10: Attendance read + adjustment (`spv_att_snapshoot`)

**Files:**
- Create: `internal/modules/supervisor/attendance.go`, `internal/modules/supervisor/attendance_query.go`
- Modify: `internal/modules/supervisor/module.go`
- Test: `internal/modules/supervisor/attendance_test.go`

**Interfaces:** permission read `view supervisor attendance`, `view supervisor attendance recap`, `view supervisor snapshot`, `view supervisor overtime`; write `adjust supervisor attendance`, `calculate?` (sync pakai `sync supervisor attendance`):
- `GET /api/v1/supervisor/attendance/absensi?work_base_id=&pay_period_id=&start_date=&end_date=&search=&department_id=&work_pattern_id=&page=` → ringkasan per karyawan dari `spv_att_snapshoot` (hadir, lembur, cuti, izin, sakit, absen, libur, off, locked?).
- `GET /attendance/absensi/{employee_id}?work_base_id=&start_date=&end_date=` → detail harian; `GET /attendance/absensi/employees`, `GET /attendance/rekap-absensi`, `GET /attendance/snapshoot`, `POST /attendance/snapshoot`, `POST /attendance/snapshoot/bulk`, `GET /attendance/lembur-staf`, `GET /attendance/lembur-staf/{employee_id}`; export/print endpoint memakai data yang sama (ikuti format lama `AttendanceSummaryExport`, `RekapAbsensiExport`, dll. — minimal CSV/XLSX valid).
- `POST /attendance/absensi/adjustment` (body work_base_id, pay_period_id, employee_id, date, check_in, check_out, lembur, lm, status, notes): update baris `spv_att_snapshoot`, set `is_hr_modified=1`, `hr_modified_by`, `hr_modified_at`, `metadata.adjusted=true`, audit `UPDATE`.
- Rekap/snapshot dihitung dari baris harian; **tidak** menulis `supervisor_att_snapshot`/`attendance_autologs`.

- [ ] **Step 1:** Unit test `summarizeAttendance(rows)` → hitung hadir/izin/sakit/cuti/absen/libur/off/lembur/late; test `adjustAttendance` menolak baris beda work_base dan menyetel flag HR.
- [ ] **Step 2:** Implement query/list/detail/rekap/snapshot + adjustment (transaksi + audit).
- [ ] **Step 3:** Test: list hanya work_base terpilih; management adjustment → 403; adjustment tercatat audit; setelah pull ulang baris HR-modified tidak tertimpa.
- [ ] **Step 4:** Implement export/print minimal (reuse pola handler export modul attendance Core; header/nama file mengikuti UI Supervisor).
- [ ] **Step 5:** `go test ./internal/modules/supervisor`, commit.

### Task 11: Import attendance mode `.bin` dan `.excel`

**Files:**
- Create: `internal/modules/supervisor/attendance_import.go`, `internal/modules/supervisor/scanlog.go`
- Modify: `internal/modules/supervisor/module.go` (`GET/POST /api/v1/supervisor/attendance/import`)
- Test: `internal/modules/supervisor/attendance_import_test.go`, `scanlog_test.go`

**Interfaces:**
- `GET /attendance/import` → daftar `pay_periods` Core read-only + info mode.
- `POST /attendance/import` multipart fields `work_base_id`, `payroll_period_id`/`pay_period_id`, `file`:
  - ekstensi `.bin`/`.dat` → mode `.bin`: ignores file content (seperti aplikasi lama), hitung ulang `spv_att_snapshoot` untuk `work_base+period` dari data Core (roster `spv_schedule_roster` + attendance/prepare Core read-only), pakai aturan Supervisor (remap, cap lembur 180, Minggu/holiday lm), `data_source='core'`; menimpa semua baris non-HR untuk scope (termasuk baris hasil `.excel`).
  - ekstensi `.xls`/`.xlsx` → mode `.excel`: parse scanlog fingerprint mentah (PIN/NIP + tanggal/waktu scan, format seperti `AttendanceScanImportService` lama; hanya PIN yang cocok karyawan scope), agregasi per karyawan×tanggal → tulis `spv_att_snapshoot` `data_source='excel'` untuk scope `work_base+period`; baris di luar file di scope dibiarkan? **Aturan**: baris scope yang tidak ada di file dihapus/di-set absent agar scope konsisten; jangan menyentuh scope lain. Baris `is_hr_modified=1` tidak ditimpa.
  - Permission `import supervisor attendance`; management ditolak.
- Helper pure `normalizeScanFormat(rows)` / `detectScanColumns(header)` diuji tanpa file nyata; fixture kecil di `testdata/`.

- [ ] **Step 1:** Test: file `.bin` memanggil generator Core dan menghasilkan cap lembur 180 menit; Minggu/holiday lembur 0; jam shift S-family terpakai.
- [ ] **Step 2:** Test: `.excel` untuk work_base A periode 1 hanya menulis A/periode 1 (`data_source='excel'`), work_base B/periode 2 tidak berubah; baris HR-modified tidak tertimpa.
- [ ] **Step 3:** Implement import + audit batch (action `IMPORT`, source `bin`/`excel`); test guard + invalid file → 422.
- [ ] **Step 4:** `go test ./internal/modules/supervisor`, commit.

### Task 12: Perhitungan payroll Supervisor (`spv_payroll_snapshoot`)

**Files:**
- Create: `internal/modules/supervisor/payroll_calc.go`
- Test: `internal/modules/supervisor/payroll_calc_test.go`

**Interfaces:**
- Port rumus dari aplikasi lama `SupervisorBreakdownController::calculate()` (gaji, premi hadir, upah lembur, tunjangan, tj masa kerja, revisi, pot kehadiran, BPJS, PPh, pblt, gaji kotor/bersih; segment split A/B; pembulatan 100) dengan sumber:
  - karyawan/group/gaji: `spv_employee` (bukan `employees` Core);
  - kehadiran/lembur: `spv_att_snapshoot` (bukan `attendance_autologs`/`pay_records`);
  - kontrak/join date: `spv_employee_contract` / `spv_employee.join_date`;
  - config gaji/BPJS/PPh/payroll: baca Core read-only (config shared).
- `type payrollInput struct {...}`; `func calculatePayroll(in payrollInput) payrollRow` — pure, semua angka desimal; BPJS/PPh dihitung/diisi di `spv_payroll_snapshoot` (tidak ada tabel BPJS/PPh Supervisor).
- `func (h *handler) calculatePayrollScope(tx *gorm.DB, workBaseID, payPeriodID int64, actor *auth.User) (payrollResult, error)` — upsert per segment, HR-modified row dipertahankan, audit `CALCULATE` batch.

- [ ] **Step 1:** Unit/golden test `TestCalculatePayrollMatchesCoreSample`: siapkan input sampel (gaji pokok 4.000.000, premi, tunjangan, tj masa kerja, hari kerja 25/25, lembur 0, BPJS X, PPh Y) → hasil sama dengan rumus Core (port nilai test dari kasus Core/old Laravel); uji pembulatan 100 (`pblt`), pot kehadiran, segment A/B.
- [ ] **Step 2:** Test `calculatePayroll` memakai lembur dari `spv_att_snapshoot` (tanpa lembur Minggu/holiday) dan `spv_employee` (bukan Core employees).
- [ ] **Step 3:** Implement calc + scope upsert; test HR-modified payroll row skip; audit batch.
- [ ] **Step 4:** `go test ./internal/modules/supervisor`, commit.

### Task 13: API Payroll, Dashboard, THR read-only

**Files:**
- Create: `internal/modules/supervisor/payroll.go`, `dashboard.go`
- Modify: `internal/modules/supervisor/module.go`
- Test: `internal/modules/supervisor/payroll_route_test.go`, `dashboard_test.go`

**Interfaces:**
- `GET /api/v1/supervisor/payroll/breakdown?work_base_id=&period_id=&segment=` → `spv_payroll_snapshoot`; `POST /payroll/breakdown/calculate` (permission `calculate supervisor payroll breakdown`), `POST /payroll/breakdown/import` (Excel LAPORAN SALARY BREAKDOWN → `spv_payroll_snapshoot`, permission `import supervisor payroll breakdown`), `PUT /payroll/breakdown/{id}/revisi` (superadmin; hitung ulang gaji_kotor/pblt/gaji_bersih + audit), `GET /payroll/breakdown/export`, `GET /payroll/breakdown/print`, `GET /payroll/payslips`, `GET /payroll/thr` (read-only Core `employee_thr`/`thr_configs`, permission `view supervisor thr`).
- `GET /api/v1/supervisor/dashboard?work_base_id=` → stats dari `spv_employee`, `spv_att_snapshoot`, `spv_leave_request`, `spv_payroll_snapshoot` (+ kontrak dari `spv_employee_contract`); audit log terbaru dari `spv_audit_logs` dengan `actor_display` (superadmin=`hrbranch`). `GET /dashboard/statistik?work_base_id=&kehadiran_month=&payroll_month=` → agregat dari spv tables.

- [ ] **Step 1:** Test: breakdown hanya periode/work_base terpilih; calculate membuat baris `spv_payroll_snapshoot` + audit `CALCULATE`; management POST calculate → 403; THR GET tidak menulis apa pun.
- [ ] **Step 2:** Test dashboard: angka berasal dari `spv_att_snapshoot`/`spv_payroll_snapshoot`; recent audit menampilkan `hrbranch` untuk aksi superadmin.
- [ ] **Step 3:** Implement handler + export/print minimal (ikuti format lama `SupervisorPayrollExport`/payslip).
- [ ] **Step 4:** `go test ./internal/modules/supervisor`, commit.

### Task 14: Endpoint shared read-only (master, config, BPJS/PPh karyawan, kompensasi, THR)

**Files:**
- Create: `internal/modules/supervisor/readonly.go`
- Modify: `internal/modules/supervisor/module.go`
- Test: `internal/modules/supervisor/readonly_test.go`

**Interfaces:** hanya GET (dan permission read setara `view supervisor ...`), query ke tabel Core read-only:
- `GET /master/departments`, `/master/departments/options`, `/master/positions`, `/master/positions/options`, `/master/bpjs-configs`, `/master/pph-configs`, `/master/thr-configs`, `/master/scan-detection`, `/master/leave-settings/{types,policies,periods}`, `/employee-data/bpjs-karyawan/keanggotaan` (list/show), `/employee-data/pph/employees`, `/employee-data/kompensasi`, `/payroll/thr`.
- Tidak ada route POST/PUT/PATCH/DELETE untuk path shared; permintaan tulis ke path shared → 404/405 (tidak terdaftar) — management `RequireManagementReadOnly` juga menolak semua non-GET.

- [ ] **Step 1:** Test route matrix: semua path shared hanya GET pada `chi.Walk`; POST ke salah satu path → 404/405; GET tanpa permission → 403.
- [ ] **Step 2:** Implement query read-only (reuse pola select modul pemilik; jangan import modul yang menulis); sertakan `work_base` filter hanya bila tabel punya kolomnya.
- [ ] **Step 3:** Test bahwa handler tidak menyentuh tabel `spv_*` (tidak ada audit untuk GET); `go test`, commit.

### Task 15: Frontend Supervisor — work base, Update Data, rewire API

**Files:**
- Modify: `web/src/Layouts/Supervisor/Topbar.vue` atau `SupervisorLayout.vue` (pilih work base aktif, simpan di store/`localStorage`; ikuti pola `useWorkBaseStore` di halaman Admin)
- Modify: `web/src/Pages/Supervisor/**/*.vue`, `web/src/router/index.js` (hapus route `supervisor.reports`, ganti panggilan Core ke `/api/v1/supervisor/...`, tambah tombol Update Data + modal import attendance `.bin`/`.excel`), `web/src/Layouts/Supervisor/Sidebar.vue`, `web/src/Stores/*` bila perlu
- Test: `cd web && npm run build`; cek halaman via `scripts/page-sweep.mjs` bila tersedia

**Interfaces:**
- Work base aktif tersedia di semua halaman Supervisor (`work_base_id` dikirim di semua request; default work base pertama aktif; ganti work base reload data).
- Halaman Laporan dihapus dari menu dan router; halaman shared (master, BPJS/PPh karyawan, kompensasi, THR) menampilkan data read-only tanpa tombol tambah/ubah/hapus; halaman Schedule memakai endpoint `/schedule/...` baru; halaman cuti memakai `/leave/requests` snapshot dan tanpa tombol approve/generate.
- Tombol **Update Data** memanggil `POST /api/v1/supervisor/update-data` (memilih work_base + periode, tampil hasil inserted/updated/skipped).
- Import attendance: pilihan file `.bin`/`.excel` mengirim multipart ke `/attendance/import`.

- [ ] **Step 1:** Tambah pemilih work base Supervisor (komponen/Store) dan pastikan semua halaman mengirim `work_base_id`; build.
- [ ] **Step 2:** Hapus menu/route Laporan (`supervisor.reports`, `Sidebar.vue`) dan hapus panggilan Core di halaman Supervisor yang sudah punya endpoint Supervisor (attendance, payroll, employee, schedule, leave); build.
- [ ] **Step 3:** Ubah halaman shared menjadi read-only: sembunyikan/disable tombol tulis, hapus aksi approve/generate cuti di halaman Supervisor (sesuai design), build.
- [ ] **Step 4:** Tambah tombol Update Data + modal import attendance dua mode; build.
- [ ] **Step 5:** Commit.

### Task 16: Verifikasi akhir, cleanup, dokumentasi rilis

**Files:**
- Modify: `docs/sistem-update.md` atau catatan rilis internal bila perlu (sebut migrasi `scripts/2027-01-01-engine-supervisor.sql`)
- Test: seluruh test relevan + build frontend

- [ ] **Step 1:** Jalankan `go build ./...`, `go vet ./...`, `go test ./internal/modules/supervisor/ ./internal/platform/dbpolicy ./internal/provision ./internal/router ./internal/auth`.
- [ ] **Step 2:** Jalankan `cd web && npm run build`.
- [ ] **Step 3:** Pastikan tidak ada route Supervisor yang memanggil/menulis Core selain read-only; cek `rg "supervisor" internal/router internal/modules/supervisor`; pastikan tabel warisan `supervisor_att_snapshot` sudah dihapus dari `schema.sql` dan migrasi; filter grep `supervisor_att_snapshot` tidak ada sisa di kode aktif.
- [ ] **Step 4:** Catat nama file `.sql` migrasi di dokumentasi/rilis; jangan commit `.env`, `dist/`, `update-staging/`.
- [ ] **Step 5:** Commit akhir.
