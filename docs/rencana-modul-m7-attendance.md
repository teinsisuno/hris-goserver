# Rencana Teknis M7 — Attendance (Kehadiran)

**Tanggal:** 6 Desember 2026
**Prasyarat:** M3 Employee, M4 Schedule, dan M6 Leave selesai; M6 sudah di-merge dan di-push (`b29a977`). Operasional DB M3–M6 sudah dijalankan pada `hris_go`.
**Dasar:** `docs/inventaris-m7-attendance.md`, `docs/rencana_pengerjaan_upgrade_v2.md` §10A, `docs/catatanku.md`, `docs/rencana-modul-m6-leave.md` §5–§6 dan §16–§17, `docs/rencana-modul-m4-schedule.md` §5–§6 dan §16, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/rencana-modul-m2-org.md`.
**Sifat:** M7 adalah modul terberat. Rencana ini memecah pekerjaan menjadi fondasi, import/sync, prepare/audit, overtime/consecutive, detect/recap, lalu frontend dan gate.
**Larangan:** jangan menyentuh engine/tabel/route Supervisor; jangan mengubah definisi karyawan aktif (SCH-01); jangan menambah DSN/pool kedua; jangan menambah query langsung baru ke tabel Schedule/Leave.

---

## 0. Ringkasan Keputusan (usulan)

| # | Keputusan | Usulan |
|---|-----------|--------|
| K-1 | Resource RBAC M7 | **6 resource**: `attendances`, `attendance_logs`, `attendance_export`, `overtime`, `consecutive_days`, `attendance_configs` |
| K-2 | Permission tanpa route | **Retire** `manage overtime`, `approve overtime`, `unlock attendances` |
| K-3 | Halaman mock/deprecated | **Hapus** halaman Lembur mock, halaman Perhitungan Lembur deprecated, dan tab Pengaturan Absensi mock |
| K-4 | Ekspor | Resource `attendance_export` (V) untuk mempertahankan paritas akses lama; bukan menempel ke `attendances` V |
| K-5 | Penulis config overtime | Settings berhenti menulis langsung; pindah ke service Attendance; route/UI Payroll Configs tetap |
| K-6 | Config engine lembur | `attendance_configs` tetap milik Attendance; `page_settings` dibaca lewat `pagesettings.Service`; `payroll_configs.attendance_overtime_setting` dihentikan/dimigrasi |
| K-7 | Job import/audit | Status import dan audit disimpan di `attendance_jobs`, bukan in-memory |
| K-8 | Lock payroll | Mutasi kehadiran ditolak bila `pay_records` periode terkunci; Payroll menyediakan service baca |
| K-9 | Data historis | Tidak ada rewrite otomatis; hanya laporan integritas |
| K-10 | `attendance_autologs` | Deferred Supervisor; tidak didaftarkan/diubah di M7 |

Keputusan yang masih perlu persetujuan ada di §14.

---

## 1. Tujuan M7

1. Menjadikan modul kehadiran **pemilik tunggal** tabel `att_*`, `attendance_*`, `overtime_*`, dan `employee_overtime`.
2. Menerapkan **RBAC V/C/U/D** dan **management view-only** pada seluruh 61 route kehadiran.
3. Menegakkan **work_base, periode, Karyawan Periode, lock, dan status** secara konsisten di semua endpoint.
4. Menyediakan **service contract** agar Payroll, Reports, Dashboard, Employees, dan Settings tidak menulis/membaca tabel kehadiran secara liar.
5. Memindahkan pembacaan Schedule/Leave/konstanta/page settings ke service pemilik.
6. Menutup kebocoran data dan bug integritas: GET yang menulis, job in-memory, error ditelan, status bebas, konfigurasi lintas pemilik.
7. Membersihkan route, halaman, permission, dan helper yang mati.
8. Menyiapkan kehadiran sebagai **input utama Payroll (M11)** dengan angka yang dapat dilacak.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Cakupan |
|------|---------|
| Log & import | `att_raw_logs`, import XLSX/CSV/`.bin`, template, batch, raw finger, cek log, stats |
| Prepare & sync | `att_prepares`, sync engine, prepare list/stats, lengkapi, lengkapi JKT, lock/unlock, manual overtime |
| Audit | Audit engine, job, results, bulk preview/apply, row audit |
| Manual sync | `att_manual_detect`, fetch, save, push prepare, lengkapi, leave ID sync |
| Overtime | `overtime_rules`, `overtime_rule_details`, `attendance_calculator_configs`, `employee_overtime`, hitung lembur, hitung uang lembur, export |
| Consecutive | `att_consecutive_days`, CRUD, import, export, sinkron prepare |
| Detect | `att_detect_*`, runs, sessions, compare, variant diff |
| Recap | `att_records`, recap list/save/export, fixed working day |
| Config | `attendance_configs`, page config, overtime policy |
| RBAC/ownership | Katalog, mapping permission, `dbpolicy`, route guard, UI guard |
| Frontend | Route/menu/tombol Admin Attendance; halaman mock/deprecated dibersihkan |
| Dokumentasi | Inventaris, rencana, hasil, skrip integritas |

### 2.2 Out of scope

| Area | Alasan |
|------|--------|
| Backend Supervisor `/api/v1/supervisor/attendance/*` | Fase Supervisor setelah G-CORE |
| Payroll, BPJS, PPh, Report | Modul M8–M12; M7 hanya menyediakan service baca |
| SCH-01 definisi karyawan aktif | Perbaikan terjadwal terpisah |
| Engine Supervisor | Dilarang sampai G-CORE |
| Normalisasi otomatis status/data historis | Perlu keputusan bisnis; M7 hanya melaporkan |
| Desktop offline/outbox | Fase berikut |
| Perubahan skema besar | Hanya index/kolom pendukung yang disetujui |

---

## 3. Inventaris dan Koreksi

Angka baseline lengkap ada di `docs/inventaris-m7-attendance.md`. Ringkasan koreksi:

| Temuan baseline | Koreksi M7 |
|-----------------|------------|
| 61 route masih `RequirePermission` | Ganti ke `RequireView/Create/Update/Delete` atau `RequireAnyResourceScope`; pasang `RequireManagementReadOnly` |
| 14 permission lama, 3 tanpa route | Petakan 11 permission; retire 3 |
| 0 baris `permission_scopes` kehadiran | Katalog 28 → 34 resource; `permission_scopes` 27 → 33 resource; migrasi scope |
| 15 tabel aktif belum terdaftar `dbpolicy` | Daftarkan `OwnerAttendance` + `ReadAll` |
| Settings menulis `overtime_rules`/`calculator` | Pindah ke service Attendance |
| Attendance membaca `sch_*`/`leave_*`/`konstanta`/`page_settings` langsung | Pindah ke service pemilik |
| `employee_groups` legacy masih dibaca | Hapus |
| `GET /manual-sync/data` menulis | Pindah tulis ke POST/aksi |
| Job import/audit in-memory | Simpan di `attendance_jobs` |
| `prepareLengkapi`/`recapSave`/`consecutive` minim validasi | Validasi scope, status, transaksi |
| `is_processed` selalu 0 | Hapus state atau set saat konsumsi |
| 3 halaman mock/deprecated | Hapus |
| 5 route tanpa klien UI | Verifikasi, lalu expose atau hapus |

---

## 4. Prinsip Data dan Aturan Bisnis

### 4.1 Periode, work base, dan Karyawan Periode

**Aturan wajib:**

1. Setiap request yang memuat `work_base_id` harus memvalidasi:
   - `work_base_id > 0`;
   - baris `work_bases` ada, `deleted_at IS NULL`, `is_active = 1`;
   - bila `period_id` ada, work base konsisten dengan `employee_period_members.work_base_id`.
2. Setiap request yang memuat `period_id` harus memvalidasi:
   - baris `pay_periods` ada dan tidak deleted;
   - `start_date`/`end_date` valid;
   - rentang tanggal berada di dalam periode untuk sync/audit/recap/manual sync.
3. Cakupan karyawan = **Karyawan Periode × work base** (`employee_period_members`). Penempatan `employee_work_histories` dipakai hanya bila endpoint memang memakai lensa penempatan (mis. daftar kerja manual), dan harus didokumentasikan.
4. `employee_ids` eksplisit harus **subset** dari cakupan; untuk job destruktif, ID di luar cakupan ditolak 422, bukan dibuang diam-diam. Untuk endpoint baca, ID di luar cakupan boleh dilaporkan sebagai `out_of_scope`.
5. Endpoint tanpa `work_base_id` (mis. daftar karyawan per periode) tetap harus memakai cakupan periode; tidak boleh membaca seluruh karyawan.
6. Scope per user → work base **belum ada** (Fase 1). M7 hanya memvalidasi work base ada/aktif dan konsisten dengan periode; jangan mengklaim pembatasan per user yang belum tersedia.
7. Satu instance = satu cabang; tidak ada `BRANCH_ID`/`branch_id`.

**Helper:**

- Buat `internal/modules/attendance/scope.go`:

```go
type ScopeInput struct {
    WorkBaseID int64
    PeriodID   int64
    StartDate  string
    EndDate    string
    EmployeeIDs []int64
}

type Scope struct {
    WorkBaseID int64
    PeriodID   int64
    StartDate  string
    EndDate    string
    Employees  []int64
}

func (h *handler) resolveScope(w http.ResponseWriter, in ScopeInput, mode ScopeMode) (*Scope, bool)
```

`ScopeMode` minimal: `ScopeRead`, `ScopeWrite`, `ScopeJob`. Perbedaan:
- `ScopeRead`: work base/periode divalidasi; employee di luar cakupan → `out_of_scope`.
- `ScopeWrite`: employee di luar cakupan → 422; lock payroll dicek.
- `ScopeJob`: seperti Write, tetapi mengembalikan daftar `skipped_out_of_scope` untuk ringkasan job.

### 4.2 Status, review status, dan lock

**Status `att_prepares.status`:**

- Status tetap: `hadir`, `lembur`, `absent`, `off`, `libur`.
- Status cuti/izin/sakit: kode jenis cuti **huruf kecil** dari `leave_types.code` (dinamis).
- Status legacy yang ada di data: `skt`, `ct`, `izn`, `cmd`, `ctn`, `ctm`, `cuti`, `izin`, `sakit`.
- Validasi tulis: status harus salah satu dari (status tetap ∪ kode jenis cuti aktif ∪ daftar legacy yang disetujui). Status di luar itu ditolak 422.
- **Jangan menebak arti** `skt`, `cmd`, `ctn`, `ctm`. Daftar arti harus dikonfirmasi pemilik bisnis; sampai itu, status legacy diterima apa adanya dan tidak dinormalisasi otomatis.

**Review status `att_prepares.review_status`:**

- `lengkap`, `perhatian`, `tidak_lengkap`, `under_hour`, `over_hour`, `cek`.
- Validasi tulis; nilai lain ditolak 422.

**Lock:**

1. `att_prepares.is_locked = 1` memblokir:
   - sync update;
   - `lengkapi`/`lengkapi-jkt`;
   - `manual-overtime`;
   - audit bulk/row yang menulis;
   - `manual-sync/save`, `push-prepare`, `lengkapi` yang menulis prepare.
2. `unlock attendances` tidak dipakai; `prepare/lock` dengan `lock=false` tetap memakai `attendances` U. Jejak unlock disimpan di `attendance_jobs`/audit log? Minimal `notes`/log aplikasi; tabel tidak punya `updated_by`.
3. **Lock payroll**: bila `pay_records` untuk periode/work base/karyawan berstatus `locked`, semua mutasi kehadiran ditolak 409/422 dengan pesan jelas. Pengecualian: superadmin dapat membuka payroll lewat modul Payroll, bukan lewat kehadiran.

### 4.3 Import log

1. Format: `.xlsx`, `.xls`, `.csv`, `.bin` (legacy). Ukuran maksimum 20 MB; batas baris ditambahkan (usul 100.000 baris per file).
2. Batch disimpan di `attendance_jobs` dengan `type='import'`, `status`, `processed`, `total`, `message`, dan hasil ringkas (JSON) di kolom `result`.
3. Dedupe: kunci `(employee_code, scan_datetime)` dalam file dan terhadap DB; mode `replace` menghapus log karyawan+tanggal yang ada di file sebelum insert. Insert tetap per batch 500 baris.
4. File upload dihapus setelah diproses (`defer os.Remove`), baik sukses maupun gagal.
5. Status batch:
   - `queued`/`processing`/`done`/`failed`;
   - `GET /logs/import/status/{batch}` mengembalikan status dari DB;
   - batch tidak dikenal → 404, bukan “processing” selamanya.
6. `is_processed`: putuskan salah satu:
   - **hapus dari alur** dan jangan tampilkan di UI; atau
   - set `is_processed=1`, `processed_at`, `processed_by` saat log dikonsumsi sync/detect.
   Usulan: set saat konsumsi; kolom dipertahankan untuk audit.
7. `import-bin` legacy: tetap dipertahankan sampai desktop/offline client dikonfirmasi; tambahkan catatan sunset di dokumentasi.

### 4.4 Sync prepare

1. Rentang sync harus berada dalam **satu** `pay_periods`; `start_date <= end_date`; batas atas `min(end_date, period.end_date, today)`.
2. Karyawan = Karyawan Periode × work base. Karyawan tanpa NIP/kode dilaporkan; tidak diproses.
3. Roster per karyawan/tanggal dipilih deterministik: baris dengan shift lebih dulu, lalu `id` terkecil.
4. Cuti disetujui menang atas log; half-day cuti mengisi `notes`.
5. Baris terkunci dilewati; masa depan dilewati.
6. Penulisan:
   - **transaksi per batch tanggal** (atau per karyawan) agar kegagalan tidak meninggalkan setengah hari;
   - ringkasan `inserted/updated/unchanged/failed` dikembalikan;
   - error pertama tidak menghentikan seluruh job; dikumpulkan sampai batas sampel.
7. Jika tidak ada baris diproses, pesan menjelaskan kemungkinan penyebab (membership, roster, rentang).
8. `prepare/list` default bulan berjalan; filter periode/work base/status/review/lock/group valid.

### 4.5 Prepare edit, lock, dan manual overtime

1. `prepareLengkapi` wajib:
   - memvalidasi `employee_id` ada dan anggota periode/work base;
   - memvalidasi `date` berada dalam periode yang memuatnya; bila tidak ada periode, tolak (jangan fallback bulan);
   - memvalidasi status/review;
   - menolak baris terkunci;
   - menolak bila payroll terkunci;
   - mencatat perubahan (minimal `notes`/audit log).
2. `lengkapi-jkt` memakai aturan yang sama; konfigurasi group harus ada dan cocok.
3. `prepareLock`:
   - memvalidasi ID ada dan berada dalam scope user (bila scope per user tersedia nanti);
   - `lock=true` hanya untuk baris yang belum terkunci; `lock=false` hanya untuk baris terkunci;
   - tidak boleh lock baris di luar periode aktif? Usul: boleh, tetapi dicatat.
4. `prepareManualOvertime`:
   - validasi prepare ada, tidak terkunci, karyawan anggota periode × work base;
   - validasi `lm`/`overtime` >= 0 dan <= batas kewajaran (mis. 24 jam/hari);
   - hitung ulang lewat engine yang sama dengan job;
   - tolak bila payroll terkunci.

### 4.6 Audit

1. `POST /audit` memvalidasi work base, periode, rentang di dalam periode, dan employee subset.
2. Audit job disimpan di `attendance_jobs` dengan `type='audit'`, `status`, `processed`, `total`, `message`, dan `result` (JSON: scope, stats).
3. `GET /audit/{id}` membaca job dari DB, sehingga tahan restart.
4. Job audit kedaluwarsa dibersihkan setelah 7 hari (scheduled cleanup atau saat start).
5. Bulk preview dan bulk apply memakai scope yang sama; bulk apply menolak baris terkunci dan payroll terkunci.
6. `auditRow` memvalidasi employee/date/status; menulis satu baris + review.
7. `auditEvaluate`/`auditReviewForDuration` dipertahankan; tambah tes untuk status legacy dan cuti.

### 4.7 Manual sync

1. `GET /manual-sync/data` **tidak boleh menulis**. `syncLeaveIDs` dipindah ke:
   - `POST /manual-sync/fetch` (sebelum fetch), atau
   - dihitung saat membaca tanpa update (join leave per hari).
   Usulan: pindahkan ke `fetch`/`save`, dan GET hanya membaca.
2. `manualSyncData` memvalidasi periode, work base, dan rentang.
3. `fetch` menulis `att_manual_detect`; `save` mengubah baris; `push-prepare` menulis `att_prepares`; semuanya:
   - transaksi per batch;
   - validasi karyawan anggota periode/work base;
   - hormati lock prepare dan lock payroll;
   - laporkan `skipped`.
4. `manual-sync/lengkapi` memakai aturan yang sama dengan `prepareLengkapi`.
5. Leave ID memakai `leave.ReadService` (perlu `LeaveRequestID` di `ApprovedDay`).

### 4.8 Overtime dan uang makan/lembur

1. Pemilik data:
   - `overtime_rules`, `overtime_rule_details`, `attendance_calculator_configs`, `employee_overtime` → **Attendance**.
   - Settings hanya memanggil service Attendance; tidak menulis langsung.
2. Konfigurasi:
   - `attendance_configs` pages: `hitung-lembur-general`, `-group`, `-kalkulasi-ov`, `-rate-um`, `-um-ov`.
   - `page_settings` page key `admin.attendance.overtime-calculation` dibaca lewat `pagesettings.Service`.
   - `payroll_configs.attendance_overtime_setting` dihentikan; bila ada baris di produksi, migrasikan ke `attendance_configs` page baru/default sebelum menghapus read.
   - `system_settings.fixed_working_day` dibaca lewat service Payroll/domain.
3. Hitung lembur:
   - stage 1 (`hitung-lembur`) menghitung `late_minutes`, `lm`, `lm_count`, `overtime`, `overtime_count` pada `att_prepares`;
   - stage 2 (`hitung-uang-lembur`) menulis `employee_overtime`;
   - keduanya transaksi; error rollback; job status di `attendance_jobs`;
   - stage 1 hanya baris tidak terkunci, punya check-in/check-out, dan berada di periode.
4. Idempotensi:
   - `employee_overtime` unique `(employee_id,pay_periode_id,date)`;
   - hitung ulang mengganti baris, bukan menambah duplikat.
5. `manual-overtime` memakai engine yang sama; tidak ada rumus ganda.
6. Export memakai `attendance_export` V.
7. Bila `manage overtime`/`approve overtime` tetap dipertahankan (keputusan D-2), sediakan route approval yang jelas; jika tidak, retire permission dan halaman mock.

### 4.9 Consecutive

1. `consecutiveStore/Update` memvalidasi:
   - karyawan ada dan tidak deleted;
   - `start_date <= end_date`;
   - `type` ∈ `worked|absent`;
   - `total_days` dihitung server, bukan dari body;
   - tidak ada overlap untuk karyawan/type yang sama (kecuali update baris sendiri);
   - opsional: karyawan anggota periode/work base.
2. `consecutiveDestroy` soft delete + revert prepare entries.
3. `consecutiveImport` memakai validasi yang sama; error per baris dilaporkan, bukan ditelan.
4. `consecutiveList` memvalidasi filter tanggal; bila work base dikirim, validasi work base.
5. `consecutiveExport` memakai `attendance_export` V.

### 4.10 Detect

1. `POST /detect/runs` memvalidasi work base aktif, periode ada, dan mode `pattern|roster`.
2. Scope karyawan = membership periode × work base; `FindEmployeeIDs` dipertahankan tetapi lewat scope helper.
3. Detect hanya menulis `att_detect_*` dan membaca `att_raw_logs`; tidak menulis `att_prepares`.
4. `att_detect_*` didaftarkan milik Attendance; DDL dipindah ke skrip migrasi/bootstrap.
5. Run status: `queued|running|done|failed|superseded`; stale run dipulihkan saat start.
6. `compare` dan `variant-diff` memvalidasi run/scope.

### 4.11 Recap dan snapshot

1. `recapList` dan `recapExport` memvalidasi periode + work base (sudah ada); tambahkan validasi `period.status`/lock payroll untuk export? Ekspor tetap boleh saat payroll locked; tulis tidak.
2. `recapSave`:
   - transaksi;
   - cek lock payroll;
   - upsert idempotent (`employee_id`, `pay_period_id`, segment);
   - propagasi error;
   - `config_snapshot` diisi (saat ini tidak).
3. `fixed_working_day` dibaca lewat service; fallback 25 dipertahankan.
4. `att_records` unique `(employee_id,pay_period_id,segment)` tidak efektif untuk `NULL`; pilih:
   - ubah `segment` menjadi `NOT NULL DEFAULT ''` + update 206 baris; atau
   - tambah functional/generated unique index.
   Usulan: `NOT NULL DEFAULT ''` + unique; data lama di-update dalam migrasi terkontrol.
5. `att_records` tidak diekspos ke UI; tetap menjadi snapshot untuk Payroll/Reports.

### 4.12 Data historis dan status legacy

1. Tidak ada rewrite otomatis untuk:
   - 690 baris `periode_start/end` mismatch;
   - 39.932 raw log `is_processed=0`;
   - status legacy;
   - `att_records.segment NULL`.
2. Skrip integritas hanya melaporkan; perubahan data harus keputusan terpisah dengan backup.
3. Status legacy diterima validasi, tetapi UI menampilkan label yang jelas (kode + nama jika tersedia).
4. Normalisasi status saat cutover dicatat sebagai pekerjaan terpisah, bukan bagian M7.

---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Hak M7 | Hak modul lain |
|-------|---------|--------|----------------|
| `att_prepares` | Attendance | CRUD | Read-only lewat service |
| `att_raw_logs` | Attendance | CRUD | Read-only lewat service (Settings Cek Jadwal) |
| `att_records` | Attendance | CRUD | Read-only lewat service |
| `att_manual_detect` | Attendance | CRUD | Read-only lewat service |
| `att_consecutive_days` | Attendance | CRUD | Read-only |
| `att_detect_runs` | Attendance (detect) | CRUD | Read-only |
| `att_detect_sessions` | Attendance (detect) | CRUD | Read-only |
| `att_detect_profiles` | Attendance (detect) | CRUD | Read-only |
| `att_detect_anomalies` | Attendance (detect) | CRUD | Read-only |
| `attendance_jobs` | Attendance | CRUD | Read-only |
| `attendance_configs` | Attendance | CRUD | Read-only lewat service |
| `overtime_rules` | Attendance | CRUD | Read-only lewat service |
| `overtime_rule_details` | Attendance | CRUD | Read-only lewat service |
| `attendance_calculator_configs` | Attendance | CRUD | Read-only lewat service |
| `employee_overtime` | Attendance | CRUD | Read-only lewat service (Payroll/Reports) |
| `attendance_autologs` | Supervisor (deferred) | Tidak dipakai | Belum ada pembaca/penulis |

**Aturan `dbpolicy`:**

- Tambah 15 rule `OwnerAttendance` + `ReadAll: true`.
- Tes memastikan:
  - Attendance boleh menulis semua tabel di atas.
  - Settings tidak boleh menulis `overtime_rules`, `overtime_rule_details`, `attendance_calculator_configs` (wajib lewat service).
  - Payroll/Employee/Schedule/Leave/Reports tidak boleh menulis tabel kehadiran.
  - Modul lain boleh membaca tabel kehadiran (`ReadAll`).
- `attendance_autologs` **tidak** didaftarkan di M7; dicatat sebagai deferred Supervisor.

### 5.2 Penulis lintas modul yang ditutup

| Lokasi | Tabel | Tindakan M7 |
|--------|-------|-------------|
| `settings/payroll_configs2.go:199-280` | `overtime_rules`, `overtime_rule_details` | Pindah ke `attendance.ConfigService`; Settings handler memanggil service |
| `settings/payroll_configs2.go:441-506` | `attendance_calculator_configs` | Pindah ke `attendance.ConfigService` |
| `prepare.go:886-896` | `employee_groups` (legacy) | Hapus pembacaan; pakai grouping M3 |
| Selain itu | — | Tidak ada penulis baru |

### 5.3 Service kontrak Attendance

File baru `internal/modules/attendance/read_service.go`:

```go
type PrepareRef struct {
    EmployeeID   int64
    Date         string
    Status       string
    LM           int
    LMCount      int
    Overtime     int
    OvertimeCount int
}

type AttendanceReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *AttendanceReadService
func (s *AttendanceReadService) PreparesBetween(employeeID int64, start, end string) ([]PrepareRef, error)
func (s *AttendanceReadService) HasRecords(employeeID int64, start, end string) (bool, error)
func (s *AttendanceReadService) RecapForPeriod(periodID int64, workBaseID int64) ([]RecapRef, error) // untuk M12
```

**Pemakaian:**

- `payroll/gaji.go:120-131` → `PreparesBetween`.
- `employees/workhistory_service.go:925-928` → `HasRecords` untuk guard.
- Reports/Dashboard tetap membaca langsung sampai M12; dicatat sebagai utang service.

### 5.4 Service kontrak Schedule

Tambahan pada `schedule.Service` (pemilik tetap M4):

| Method | Dipakai oleh | Tujuan |
|--------|--------------|--------|
| `RosterDetails(employeeIDs, start, end) map[int64]map[string]RosterDetail` | Attendance | Roster + shift windows + tolerance + overnight + metadata |
| `WorkPatterns(ids []int64) map[int64]WorkPattern` | Attendance | `work_day_hours`, `half_day_hours`, `employee_type`, `code`, `sat_type` |
| `WeekendDays(year)` / `HolidaysInRange(start,end)` | sudah ada | Kalender |

`RosterDetail` minimal memuat field yang sekarang dibaca `rosterRow`: `ShiftID`, `WorkPatternID`, `Date`, `ShiftCode`, `WorkPatternType`, `ExternalCode`, `IsHoliday`, `IsSat`, `IsSun`, `ShiftExternal`, `ShiftWorkStart`, `ShiftWorkEnd`, `CheckInStart/End`, `CheckOutStart/End`, `CheckOutOvStart/End`, `IsOvernight`, `Tolerance`, `HasModifier`, `ShiftMetadata`, `IsDayoff`, `WPEmployeeType`, `WPCode`.

**Aturan:** Attendance tidak lagi query `sch_*` langsung setelah method ini tersedia. Bila ada field yang belum tercakup, tambahkan ke service, bukan query baru.

### 5.5 Service kontrak Leave

Gunakan `leave.ReadService` yang sudah ada (`internal/modules/leave/read_service.go`):

| Method | Dipakai Attendance | Catatan |
|--------|---------------------|---------|
| `ApprovedDaysInRange` | sync, audit, manual sync | Tambah field `LeaveRequestID int64` (aditif) untuk `syncLeaveIDs` |
| `ApprovedPermit` | cek izin | |
| `Types` / `TypeByCode` | validasi status, nama cuti | |
| `PeriodForRange` | export | |

**Perubahan additive di Leave:** `ApprovedDay` mendapat `LeaveRequestID`; query menambahkan `d.leave_request_id`. Tidak mengubah perilaku konsumen lama.

### 5.6 Service konstanta, page settings, dan Payroll

| Service | Method | Dipakai Attendance |
|---------|--------|---------------------|
| `platform/konstanta` | `Rows(db, "shift_external_code", true)` | `shiftFamily` |
| `platform/pagesettings` | `Service.Get("admin.attendance.overtime-calculation")` | Policy lembur |
| `payroll` | `ReadService.PeriodLocked(periodID, workBaseID, employeeIDs)` | Guard lock payroll |
| `payroll` | `ReadService.FixedWorkingDay()` atau config read | `recap.fixedWorkingDay` |
| `payroll` | `ReadService.AttendanceOvertimeSetting()` (opsional) | Migrasi config legacy |

**Catatan:** Payroll belum punya service. M7 menambahkan `internal/modules/payroll/read_service.go` dengan method baca di atas. Payroll tidak mengimpor Attendance, jadi tidak ada siklus.

### 5.7 Page settings dan config

- `admin.attendance` sudah terdaftar di `pagesettings/registry.go` → `dbpolicy.OwnerAttendance`; sub-page `admin.attendance.overtime-calculation` otomatis cocok lewat prefix.
- `attendance_configs` tetap tabel Attendance untuk config hitungan; bukan `page_settings`.
- `overtime_rules`/`calculator` adalah data config Attendance; Settings hanya UI.
- Tidak ada page key baru yang perlu didaftarkan; tes registry memastikan prefix tetap milik Attendance.

---

## 6. RBAC M7

### 6.1 Katalog resource

Tambahan pada `internal/auth/catalog.go` (28 → **34** resource):

| Resource | Label UI | Modul | V | C | U | D |
|----------|----------|-------|---|---|---|---|
| `attendances` | Kehadiran | attendance | ✓ | ✓ | ✓ | — |
| `attendance_logs` | Log & Import Kehadiran | attendance | ✓ | ✓ | — | ✓ |
| `attendance_export` | Ekspor Kehadiran | attendance | ✓ | — | — | — |
| `overtime` | Lembur & Uang Makan | attendance | ✓ | ✓ | ✓ | — |
| `consecutive_days` | Consecutive Day | attendance | ✓ | ✓ | ✓ | ✓ |
| `attendance_configs` | Pengaturan Kehadiran | attendance | ✓ | ✓ | ✓ | — |

**Alasan:**

- `attendances` tanpa D: tidak ada route hapus prepare; koreksi lewat U.
- `attendance_logs` tanpa U: import = C, delete = D; detect run memakai `attendances` U.
- `attendance_export` V-only: mempertahankan paritas lama; role dengan `view attendances` tetapi tanpa `export attendances` tetap tidak bisa ekspor.
- `overtime` tanpa D: tidak ada route hapus `employee_overtime`; hitung ulang = C/U.
- `consecutive_days` All: ada CRUD penuh.
- `attendance_configs` tanpa D: hanya GET/PUT; `manage attendance configs` All dimask ke V+C+U oleh `SanitizeScope`.

**Tes katalog:** `TestResourceCatalogCount` berubah 28 → **34**; tambah `TestM7ResourceCatalog` yang mengunci 6 resource dan mask-nya.

### 6.2 Pemetaan permission lama

Tambahan `explicitScopes`/`multiScopes` di `internal/auth/scope.go`:

| Permission lama | Resource + scope |
|-----------------|------------------|
| `view attendances` | `attendances` V |
| `sync attendances` | `attendances` C |
| `edit attendances` | `attendances` U |
| `lock attendances` | `attendances` U |
| `view attendance logs` | `attendance_logs` V |
| `import attendances` | `attendance_logs` C |
| `delete attendance logs` | `attendance_logs` D |
| `export attendances` | `attendance_export` V |
| `calculate overtime` | `overtime` C (+V dari `LegacyScopes`) |
| **`manage overtime`** | **retired** |
| **`approve overtime`** | **retired** |
| **`unlock attendances`** | **retired** |
| `manage consecutive days` | `consecutive_days` All |
| `manage attendance configs` | `attendance_configs` All |

**Retired permission:** tambahkan tiga permission di atas ke `retiredPermissions`; migrasi melaporkannya terpisah, bukan `unknown`. Jejak role grant boleh dibiarkan sampai pembersihan permission, tetapi tidak menghasilkan scope.

**Dampak role setelah migrasi:**

| Role | Efektif |
|------|---------|
| `superadmin` | semua 6 resource |
| `hrmanager` | `attendances` V+C+U; `attendance_logs` V+C+D; `attendance_export` V; `overtime` V+C; `consecutive_days` All; `attendance_configs` V+C+U |
| `hr_ast` | `attendances` V; `attendance_logs` V; `attendance_export` V; `overtime` V+C |
| `hrbranch` | `attendances` V |
| `hrb_ast` | `attendances` V |
| `manajemen` | `attendances` V; `attendance_logs` V |
| `management` | — (grant manual bila perlu) |
| `adm_manager` | — |

**Catatan perilaku:** `manajemen`/`management` tidak mendapat `attendance_export`, sehingga ekspor tetap tertutup seperti sebelumnya. `hr_ast` tetap bisa ekspor dan hitung lembur, tetapi tidak bisa sync/edit/import.

### 6.3 Guard per route

Pasang `d.Auth.RequireAuth` + `auth.RequireManagementReadOnly` pada group utama. Tidak ada lagi `RequirePermission` di modul kehadiran/detect.

| Route/kelompok | Guard |
|----------------|-------|
| `GET /logs/cek`, `/logs/raw-finger/periods`, `/logs/raw-finger`, `/logs/stats`, `/logs` | `RequireView("attendance_logs")` |
| `GET /logs/import/template`, `/logs/import/status/{batch}` | `RequireCreate("attendance_logs")` |
| `POST /logs/import`, `/logs/import-bin` | `RequireCreate("attendance_logs")` |
| `DELETE /logs/batch/{batch}` | `RequireDelete("attendance_logs")` |
| `POST /prepare/sync` | `RequireCreate("attendances")` |
| `GET /prepare/list`, `/prepare/stats`, `/prepare/employee-groups`, `/prepare/jobs`, `/prepare/jobs/{id}` | `RequireAnyResourceScope("attendances", View, "overtime", View)` |
| `GET /prepare/overtime-summary`, `/prepare/overtime-navigation` | `RequireAnyResourceScope("attendances", View, "overtime", View)` |
| `GET /prepare/overtime-summary/export`, `/prepare/overtime-detail/export`, `/prepare/overtime-roster/export` | `RequireView("attendance_export")` |
| `POST /prepare/lengkapi`, `/prepare/lengkapi-jkt` | `RequireUpdate("attendances")` |
| `POST /prepare/hitung-lembur`, `/prepare/hitung-uang-lembur`, `/prepare/manual-overtime` | `RequireCreate("overtime")` |
| `POST /prepare/lock` | `RequireUpdate("attendances")` |
| `POST /audit` | `RequireUpdate("attendances")` |
| `GET /audit/employees`, `/audit/{id}`, `/audit/{id}/results`, `/audit/{id}/bulk/preview` | `RequireView("attendances")` |
| `POST /audit/{id}/bulk`, `/audit/row` | `RequireUpdate("attendances")` |
| `GET /consecutive` | `RequireView("consecutive_days")` |
| `GET /consecutive/export` | `RequireView("attendance_export")` |
| `GET /consecutive/import/status/{batch}`, `POST /consecutive/import` | `RequireCreate("consecutive_days")` |
| `POST /consecutive` | `RequireCreate("consecutive_days")` |
| `PUT /consecutive/{id}` | `RequireUpdate("consecutive_days")` |
| `DELETE /consecutive/{id}` | `RequireDelete("consecutive_days")` |
| `GET /recap` | `RequireView("attendances")` |
| `GET /recap/export` | `RequireView("attendance_export")` |
| `POST /recap/save` | `RequireUpdate("attendances")` |
| `GET /configs`, `/configs/{page}` | `RequireAnyResourceScope("attendance_configs", View, "attendances", View)` |
| `PUT /configs/{page}` | `RequireUpdate("attendance_configs")` |
| `GET /manual-sync/data`, `/manual-sync/employees`, `/manual-sync/groups` | `RequireView("attendances")` |
| `POST /manual-sync/fetch`, `/manual-sync/save`, `/manual-sync/push-prepare`, `/manual-sync/lengkapi` | `RequireCreate("attendances")` |
| `GET /detect/runs`, `/detect/runs/{uuid}`, `/detect/sessions`, `/detect/sessions/{id}`, `/detect/variant-diff` | `RequireView("attendance_logs")` |
| `POST /detect/runs` | `RequireUpdate("attendances")` |
| `GET /detect/compare` | `RequireView("attendances")` |

**Jumlah route:** baseline 61. Bila `GET /logs`, `GET /logs/stats`, dan `DELETE /logs/batch/{batch}` dihapus, final **58**; `import-bin` dan `prepare/jobs` dipertahankan. Route test mengunci angka final setelah keputusan D-4.

### 6.4 Migrasi scope

1. Tambah 6 resource ke `catalog.go`; update tes 28 → 34.
2. Tambah mapping eksplisit + retired permission.
3. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
   - `unknown=0`;
   - tiga permission retired muncul di laporan retired;
   - resource baru muncul sebagai baris baru.
4. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
5. Periksa `permission_scopes`:
   - `hrmanager`: attendances V+C+U, logs V+C+D, export V, overtime V+C, consecutive All, configs V+C+U.
   - `hr_ast`: attendances V, logs V, export V, overtime V+C.
   - `hrbranch`/`hrb_ast`/`manajemen`: attendances V (manajemen + logs V).
   - `management`: tidak ada baris.
6. Uji login superadmin, HR, `hr_ast`, `hrbranch`, `manajemen`, `management`, V-only, no-V.

**Catatan:** migrasi M3–M7 bersifat kumulatif. Di DB lokal saat ini 108 baris/27 resource; satu kali `migrate-scopes` akan menambahkan M7. Tidak ada perubahan skema pada langkah ini.

### 6.5 Perilaku UI

| Kondisi | Perilaku |
|---------|----------|
| `V = false` | Menu dan route Kehadiran tidak tampil; akses langsung diarahkan ke home |
| `V = true`, `C/U/D = false` | Halaman tampil; tombol Tambah/Edit/Hapus/Sync/Import/Generate/Hitung/Lock **disabled** dengan tooltip |
| Management | GET 200; semua mutasi 403; tombol disabled |
| Superadmin | Semua resource sesuai katalog |
| `attendance_export` V-only | Tombol ekspor aktif; tombol mutasi tetap mengikuti resource masing-masing |
| `overtime` V-only | Halaman Hitung Lembur tampil; tombol Hitung/manual disabled |
| `attendance_configs` V-only | Panel pengaturan tampil; tombol Simpan disabled |

---

## 7. Frontend dan Gap

### 7.1 Route dan resource

Ubah `web/src/router/index.js:194-208` agar setiap route memakai `meta.resource`/`meta.scope`:

| Route | `meta.resource` | `meta.scope` |
|-------|-----------------|--------------|
| `attendance.recap` | `attendances` | `view` |
| `attendance.import` | `attendance_logs` | `view` |
| `attendance.cek-log` | `attendance_logs` | `view` |
| `attendance.raw-finger` | `attendance_logs` | `view` |
| `attendance.deteksi` | `attendance_logs` | `view` |
| `attendance.sync` | `attendances` | `view` |
| `attendance.audit` | `attendances` | `view` |
| `attendance.manual-sync` | `attendances` | `view` |
| `attendance.consecutive` | `consecutive_days` | `view` |
| `attendance.hitung-lembur-dan-um` | `overtime` | `view` |
| `attendance.hitung-lembur-dan-um.detail` | `overtime` | `view` |
| `attendance.roster` | `rosters` | `view` (redirect M4) |
| `attendance.overtime` | **dihapus** | — |
| `attendance.overtime-calculation` | **dihapus** | — |
| `attendance.overtime-calculation.detail` | **dihapus** | — |

Hapus entri `ROUTE_PERMISSIONS` untuk route yang sudah memakai `meta.resource`; pertahankan hanya selama transisi bila diperlukan.

### 7.2 Menu

`web/src/Layouts/Admin/Sidebar.vue:94-107`:

- Ganti `permission` → `resource` + `scope` untuk 8 item.
- Tambahkan **Audit Kehadiran**? Audit dibuka dari Sync; tidak perlu menu baru.
- Tambahkan **Cek Log** di bawah Import/Raw Finger? Bisa dipertahankan sebagai tautan dari Import.
- Hapus tautan ke `/admin/attendance/overtime` dari mana pun.
- `AttendanceSettings.vue` diganti menjadi panel tautan nyata:
  - Pengaturan Hitung Lembur & UM → `/admin/attendance/hitung-lembur-dan-um` (panel Pengaturan)
  - Aturan Lembur & Kalkulator → `/admin/payroll/configs` (tab Overtime/Calculator) atau pindah ke Attendance Settings.
  - Atau hapus tab “Absensi & Lembur” dari Settings jika tidak ada konfigurasi nyata.

### 7.3 Perbaikan halaman

| Halaman | Perbaikan |
|---------|-----------|
| `LogImport.vue` | Upload/template disabled tanpa `attendance_logs` C; status batch dari DB; tampilkan riwayat batch + tombol hapus bila `attendance_logs` D |
| `CekLog.vue` | Tidak ada mutasi; route V |
| `RawFinger.vue` | Filter/export mengikuti V; tidak ada mutasi |
| `SyncKehadiran.vue` | Sync/lengkapi/lock/audit disabled tanpa `attendances` C/U; audit start U; job polling tetap |
| `Audit/Index.vue` | Bulk apply/row disabled tanpa `attendances` U; V-only bisa melihat hasil |
| `ManualSync.vue` | Fetch/save/push/lengkapi disabled tanpa `attendances` C; GET tidak menulis; filter work base valid |
| `Recap/Index.vue` | Simpan disabled tanpa `attendances` U; ekspor butuh `attendance_export` V; filter periode/work base valid |
| `Consecutive/Index.vue` | Tombol create/edit/delete/import memakai `canCreate/canUpdate/canDelete`; V-only disabled (bukan hilang) |
| `Deteksi/Index.vue` | Start run disabled tanpa `attendances` U; hasil V-only |
| `HitungLemburDanUm/Index.vue` | Hitung/manual disabled tanpa `overtime` C; pengaturan disabled tanpa `attendance_configs` U; ekspor `attendance_export` V |
| `HitungLemburDanUm/Detail.vue` | Manual overtime disabled tanpa `overtime` C; data V |
| `Settings/Partials/AttendanceSettings.vue` | Hapus mock; ganti tautan/konfigurasi nyata |
| `Overtime/Index.vue` | Hapus |
| `OvertimeCalculation/Index.vue`, `Detail.vue` | Hapus |

### 7.4 Pola tombol

- V-only: tombol tetap dirender, `disabled`, dengan tooltip “Butuh izin …”.
- Tanpa V: halaman tidak dirender; route guard mengarahkan ke home/403.
- Management: semua tombol mutasi disabled; backend 403.
- Aksi proses (`sync`, `hitung`, `import`, `lock`, `audit`, `save`) dipetakan ke C/U sesuai §6.3.

### 7.5 Halaman Supervisor

Tidak diubah di M7. Catat di dokumentasi bahwa 8 halaman Supervisor masih memanggil endpoint `/api/v1/supervisor/attendance/*` yang belum ada; implementasinya menunggu fase Supervisor setelah G-CORE.

---

## 8. Dead Code / Dead Route M7

| ID | Item | Tindakan |
|----|------|----------|
| M7-D1 | `GET /logs` | Tidak dipakai UI; verifikasi klien lalu hapus atau expose di halaman log |
| M7-D2 | `GET /logs/stats` | Sama; statistik sudah ada di halaman raw finger? |
| M7-D3 | `DELETE /logs/batch/{batch}` | Tidak ada UI; expose tombol hapus batch atau hapus route |
| M7-D4 | `GET /prepare/jobs` | Hanya `jobs/{id}` dipakai; expose riwayat job di Sync atau hapus |
| M7-D5 | `POST /logs/import-bin` | Legacy `.bin`; pertahankan sampai desktop client dikonfirmasi |
| M7-D6 | `Pages/Admin/Attendance/Overtime/Index.vue` | Hapus route + file |
| M7-D7 | `Pages/Admin/Attendance/OvertimeCalculation/Index.vue`, `Detail.vue` | Hapus route + file |
| M7-D8 | `Pages/Admin/Settings/Partials/AttendanceSettings.vue` mock | Hapus tab atau ganti panel tautan nyata |
| M7-D9 | Helper `dateOf`, `approvedPermit`, `periodExists`, `scopedEmployeeIDs`, `idsToAny`, `nullStr`, `nullableDBTime`, `groupCodesForLabel` | Hapus setelah grep |
| M7-D10 | `attendance_autologs` | Deferred Supervisor; jangan dipakai/didaftarkan |
| M7-D11 | `is_processed` state | Set saat konsumsi atau hapus dari UI |
| M7-D12 | `payroll_configs.attendance_overtime_setting` | Migrasi/hentikan setelah verifikasi produksi |

**Aturan:** setiap penghapusan route/handler/komponen harus disertai grep seluruh repo, cek `scripts/api-paths.json`/`scripts/pages.json`, dan route test yang memastikan route mati tidak terdaftar. Bila ada klien eksternal yang belum teridentifikasi, route dipertahankan dengan catatan sunset.

---

## 9. Paket Kerja M7

### 9.1 Urutan dan dependency

```
M7-01 Inventaris baseline (selesai)
   ↓
M7-02 RBAC + table ownership
   ↓
M7-03 Scope validator + route guard + management RO
   ↓
M7-04 Service contract + cross-module cleanup
   ↓
M7-05 Import log + raw logs
   ↓
M7-06 Sync + prepare
   ↓
M7-07 Prepare edit + lock + manual sync
   ↓
M7-08 Audit
   ↓
M7-09 Overtime + money
   ↓
M7-10 Consecutive
   ↓
M7-11 Detect + recap
   ↓
M7-12 Frontend
   ↓
M7-13 Cleanup + integrity script + docs
   ↓
M7-14 Verification + G-M7 checklist (digabung G-CORE)
```

### M7-01 — Inventaris baseline

- `docs/inventaris-m7-attendance.md` (selesai).
- Tidak ada perubahan kode.

**Tes:** tidak ada; baseline build/test dicatat.

### M7-02 — RBAC dan table ownership

- `internal/auth/catalog.go`: 6 resource.
- `internal/auth/scope.go`: mapping eksplisit + 3 retired.
- `internal/auth/rbac_v2_test.go`, `m7_scopes_test.go`, `m7_middleware_test.go`.
- `internal/platform/dbpolicy/policy.go`: 15 rule Attendance.
- `internal/platform/dbpolicy/policy_test.go`.
- `cmd/migrate-scopes` dry-run/apply (setelah review).

**Gate:** katalog 34; `unknown=0`; retired terpisah; 15 rule lolos tes tulis/baca.

### M7-03 — Scope validator dan route guard

- `internal/modules/attendance/scope.go`: `resolveScope`, validasi work base/periode/employee/lock.
- `internal/modules/attendance/status.go`: validasi status/review.
- `internal/modules/attendance/module.go`: seluruh 61 route pindah ke guard V/C/U/D + `RequireManagementReadOnly`.
- `internal/modules/detect/module.go`: 7 route pindah guard.
- `module_route_test.go` untuk attendance dan detect.
- Tambah guard lock payroll (setelah service Payroll dari M7-04; bisa bertahap).

**Gate:** user V-only GET 200, mutasi 403; user tanpa V 403; management mutasi 403; route test 61 (atau 58).

### M7-04 — Service contract dan cross-module cleanup

- `schedule.Service`: `RosterDetails`, `WorkPatterns`.
- `leave.ReadService`: `ApprovedDay.LeaveRequestID`.
- `payroll/read_service.go`: `PeriodLocked`, `FixedWorkingDay`, `AttendanceOvertimeSetting` (opsional).
- `attendance/read_service.go`: `PreparesBetween`, `HasRecords`.
- `attendance/config_service.go`: overtime rules + calculator configs.
- `settings/payroll_configs2.go`: delegasi ke `attendance.ConfigService`.
- `attendance/util.go`: ganti query `sch_*`, `leave_*`, `konstanta`, `page_settings` dengan service.
- `attendance/prepare.go`: hapus `employee_groups` legacy.
- `payroll/gaji.go`: `PreparesBetween`.
- `employees/workhistory_service.go`: `HasRecords`.
- `settings/cekJadwal.go`: `att_raw_logs` lewat service atau catat exception.

**Gate:** `grep` tidak menemukan query langsung baru/tersisa ke Schedule/Leave di attendance; `dbpolicy` tes menolak Settings menulis tabel Attendance; payroll/employees memakai service.

### M7-05 — Import log dan raw logs

- `imports.go`: persist batch ke `attendance_jobs`, status dari DB, cleanup file, batas baris, dedupe.
- `rawlogs.go`: `is_processed` diperbaiki/dihapus dari UI; stats konsisten.
- `configs.go`: allowlist page.
- Route dead: expose/hapus sesuai D-4.
- Tes: parser (raw/pivoted/finger daily/bin), dedupe, status batch, file cleanup.

**Gate:** import 20 MB/100k baris; status tahan restart; tidak ada file temp tersisa; duplikat 0.

### M7-06 — Sync dan prepare

- `sync.go`: scope validator, transaksi per batch, cap today, membership, roster via service.
- `prepare.go`: list/stats/employee-groups, validasi work base.
- `prepareManualOvertime`: validasi scope/lock.
- Tes: sync satu periode, locked skip, future skip, non-member skip, no roster, failure rollback.

**Gate:** sync 1 periode sukses; ringkasan akurat; tidak ada baris setengah jadi saat error.

### M7-07 — Prepare edit, lock, dan manual sync

- `prepareLengkapi`/`lengkapi-jkt`: validasi employee/period/status/review/lock.
- `prepareLock`: validasi ID/scope/lock state.
- `manualsync.go`: GET tanpa tulis; fetch/save/push/lengkapi transaksi + scope.
- `syncLeaveIDs` pindah ke POST; leave ID via `leave.ReadService`.
- Tes: lengkapi create/update, lock, manual sync, leave ID sync, out-of-scope 422.

**Gate:** GET manual sync tidak mengubah DB; semua mutasi hormati lock/scope.

### M7-08 — Audit

- `audit.go`: persist job di `attendance_jobs` (+ `result` JSON), cleanup 7 hari, scope validator.
- `audit_bulk.go`: scope, lock, payroll lock; bulk apply transaksi.
- `auditRow`: validasi status/review.
- Tes: audit start/status/results, bulk preview/apply, restart persistence, locked skip.

**Gate:** audit tahan restart; bulk apply atomik; V-only bisa melihat hasil.

### M7-09 — Overtime dan money

- `overtime.go`: `pagesettings.Service`, `attendance_configs`, hapus `payroll_configs` read.
- `overtime_rule_config.go`: tetap config Attendance.
- `overtime_engine_job.go`: scope, lock payroll, transaction, idempotensi.
- `config_service.go`: CRUD rules/calculator; Settings delegasi.
- Export: `attendance_export` guard + validasi periode/work base.
- Tes: rule selection, duration, money, job atomic/rollback, period end incentive, manual overtime, config parity.

**Gate:** angka lembur/uang sama dengan baseline untuk data uji; tidak ada duplikat `employee_overtime`; Settings tidak menulis langsung.

### M7-10 — Consecutive

- `consecutive.go`: validasi employee/period/overlap/type/status.
- `consecutive_import.go`: validasi per baris, error dilaporkan.
- `consecutiveExport`: guard export.
- Tes: CRUD, overlap, import, sync prepare, revert.

**Gate:** tidak ada baris orphan/overlap; import idempoten.

### M7-11 — Detect dan recap

- `detect/runs.go`: validasi work base/periode; scope helper.
- `detect/store.go`: DDL pindah ke script; ownership.
- `recap.go`: `recapSave` transaksi + lock + snapshot; `fixedWorkingDay` via service.
- `att_records` segment normalization (D-5).
- Tes: detect run mode pattern/roster, stale run, recap save idempotent, payroll lock.

**Gate:** detect run sukses dengan data sintetis; recap save atomik; tidak ada duplikat `att_records`.

### M7-12 — Frontend

- Route `meta.resource`/`scope`; hapus mock/deprecated.
- Sidebar resource/scope.
- Tombol disabled V-only di semua halaman.
- `RolePermissionsTab.vue` grup Kehadiran 6 resource.
- `AttendanceSettings.vue` diganti panel tautan/konfigurasi nyata.
- `npm run build`, `permissionScopes.test.js`.

**Gate:** 15 route Admin → 12 route (setelah 3 route mock/deprecated dihapus; 1 redirect dan 2 detail tetap); tidak ada route mock; V-only melihat tombol disabled; management read-only.

### M7-13 — Cleanup, integrity script, dokumen

- `scripts/2026-12-06-m7-attendance-integrity.sql`: laporan read-only (duplikat, periode mismatch, status legacy, `is_processed`, `segment NULL`, orphan) + index pendukung.
- Hapus helper mati/route mati yang disetujui.
- `docs/api-paths.json`/`pages.json` bila ada.
- Update `docs/rencana-modul-m7-attendance.md` §16 hasil implementasi.

**Gate:** skrip berjalan di `hris_go` tanpa error; temuan historis tercatat; tidak ada dead code dalam lingkup.

### M7-14 — Verifikasi dan gate

Jalankan:

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
HRIS_ATT_IT=1 go test ./internal/modules/attendance ./internal/modules/detect -v
go run ./cmd/routedump
```

Verifikasi G-M7 (digabung ke G-CORE):

- Route matrix 100% (resource, V/C/U/D, dashboard).
- User V-only GET 200; semua mutasi 403.
- User tanpa V: semua endpoint 403.
- Management: GET 200; mutasi 403.
- Work base/periode/employee scope lulus.
- Lock payroll lulus.
- Tidak ada penurunan kontrak API yang dipakai frontend lama.
- Tidak ada dead route/handler/komponen/permission dalam lingkup.
- Smoke: import → sync → prepare → audit → hitung lembur → recap.
- Paritas Payroll/Reports/Dashboard sebelum vs sesudah (angka).

---

## 10. Migrasi dan Skrip

### 10.1 Skema dan integritas

File baru `scripts/2026-12-06-m7-attendance-integrity.sql` (read-only report + index opsional):

1. Laporan:
   - duplikat `att_prepares`, `att_manual_detect`, `employee_overtime`, `att_raw_logs`;
   - `att_prepares` di luar periode / `periode_start/end` mismatch;
   - distribusi status/review;
   - `att_raw_logs.is_processed`;
   - `att_records.segment NULL`;
   - orphan employee/period;
   - `attendance_autologs`;
   - `permission_scopes` resource kehadiran.
2. Index pendukung (setelah backup):
   - `att_raw_logs (employee_code, scan_datetime)`;
   - `att_consecutive_days (employee_id, start_date, end_date)`;
   - index report/filter yang belum ada bila query lambat.
3. `att_records.segment`:
   - usulan `ALTER TABLE att_records MODIFY segment VARCHAR(10) NOT NULL DEFAULT ''` + `UPDATE ... SET segment='' WHERE segment IS NULL` + unique tetap;
   - jalankan hanya setelah backup dan persetujuan.
4. `attendance_jobs`:
   - tambah `result LONGTEXT NULL` untuk import/audit;
   - DDL bootstrap tetap di `jobs.go` untuk dev, tetapi produksi memakai skrip.
5. `att_detect_*`:
   - DDL bootstrap tetap; skrip migrasi disediakan untuk produksi.

### 10.2 Konfigurasi

- `attendance_configs`: pastikan 10 page key ada (default bisa dibuat saat pertama dibaca; tidak wajib insert).
- `page_settings` `admin.attendance.overtime-calculation`: tidak ada baris; default kode dipakai. Bila produksi punya baris, tidak diubah.
- `payroll_configs.attendance_overtime_setting`: bila ada baris, salin ke `attendance_configs` page `hitung-lembur-engine` (baru) atau pertahankan read sebagai fallback satu rilis; setelah verifikasi, hapus read.
- `system_settings.fixed_working_day`: tidak ada baris; fallback 25.

### 10.3 Migrasi scope

1. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`; pastikan `unknown=0`, retired terpisah.
2. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
3. Verifikasi role di §6.4.
4. Tidak ada perubahan skema pada langkah ini.

### 10.4 Urutan operasional

1. Backup DB (`mysqldump`).
2. Jalankan skrip integritas M3–M6 yang tertunda bila belum.
3. Jalankan `scripts/2026-12-06-m7-attendance-integrity.sql` (laporan).
4. Terapkan index/perubahan skema yang disetujui.
5. `go build ./...`, `go test ./...`, `go vet ./...`, `gofmt`.
6. `migrate-scopes -dry-run -report -preserve-existing`; `-apply`.
7. Build frontend + backend; restart server.
8. Smoke role: superadmin, hrmanager, hr_ast, hrbranch, manajemen, management, V-only, no-V.
9. Smoke alur: import → sync → prepare → audit → hitung lembur → recap → export.
10. Verifikasi Payroll/Reports/Dashboard paritas.

### 10.5 Rollback

- Kode: revert commit M7; route lama `RequirePermission` masih tersedia di git history.
- Scope: `permission_scopes` M7 dapat dihapus per resource (backup dulu); role grant lama tidak diubah.
- Skema: index tambahan dapat di-drop; perubahan `segment` harus punya backup.
- Config: `attendance_configs`/`page_settings` tidak dihapus; perubahan hanya additive.
- Data: tidak ada rewrite otomatis, sehingga rollback data minimal.

---

## 11. Rencana Tes

### 11.1 Unit

- Scope: work base/periode/employee subset/lock/status.
- `prepareLengkapi` validation, status/review enum.
- Import parser (raw, pivoted, finger daily, bin), dedupe, batch status.
- Sync status/review/notes, roster pick, leave half-day.
- Audit evaluate/review/duration/max work.
- Manual sync detection window, overnight, leave ID.
- Overtime rule selection, duration, multiplier, money, rounding, period end.
- Consecutive overlap/type/days.
- Recap fixed day, unpaid leave, snapshot.
- Detect run mode/hints/stale.

### 11.2 Matriks route × role

- `module_route_test.go` attendance: 61/58 route, guard per route.
- `module_route_test.go` detect: 7 route.
- Auth tests: `AssertAllowed` untuk superadmin, hrmanager, hr_ast, hrbranch, manajemen, management, V-only, no-V.
- Pastikan route retired tidak terdaftar.

### 11.3 Integrasi (gate `HRIS_ATT_IT=1`)

- Import → sync → prepare → audit → recap end-to-end dengan data sintetis.
- Lock prepare dan lock payroll.
- Sync rollback saat error.
- Audit job persist/restart.
- Manual sync GET tidak menulis.
- Overtime job atomic/rollback/period end.
- Consecutive CRUD/import/overlap.
- Detect run pattern/roster.
- Recap save idempotent.
- Service parity: `schedule.RosterDetails`, `leave.ApprovedDaysInRange`, `attendance.PreparesBetween`.

### 11.4 Frontend

- `npm run build`.
- `node --test src/utils/permissionScopes.test.js`.
- Route guard: V-only, no-V, management.
- Tombol disabled/aktif per halaman.
- Hapus mock/deprecated: route 404/redirect.

### 11.5 Regresi

- `go test ./...`.
- Payroll: `gaji.go` angka LM/lembur sama sebelum/sesudah.
- Reports/Dashboard: angka kehadiran sama.
- Employees: guard pergerakan/pengakhiran tetap.
- Settings: Cek Jadwal dan Payroll Configs tetap berfungsi.

---

## 12. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
|--------|--------|----------|
| M7 menyentuh tabel terbesar (24k prepare, 40k log, 30k manual) | Regresi data | Backup, transaksi, uji di salinan DB, integritas read-only |
| Perubahan guard memutus akses role | Operasional berhenti | Matriks role, dry-run scope, uji login semua role |
| Validasi scope baru menolak request UI lama | Halaman error | Default periode/work base, pesan 422 jelas, uji frontend |
| Settings masih menulis tabel Attendance | Kepemilikan bocor | Service + dbpolicy test + grep |
| Config migration mengubah angka lembur | Payroll salah | Paritas angka sebelum/sesudah, snapshot config |
| Audit job persistence mengubah polling UI | UI macet | Pertahankan bentuk respons; uji restart |
| Status legacy tidak dikenal | Data lama tidak bisa diedit | Daftar legacy disetujui; jangan normalisasi otomatis |
| `att_records.segment` diubah | Data historis | Backup, migration terkontrol, rollback |
| Hapus route dipakai klien eksternal | Integrasi putus | Grep + konfirmasi + sunset |
| Deteksi/Consecutive 0 baris | Bug tidak terlihat | Uji sintetis |
| Payroll lock guard terlalu ketat | HR tidak bisa koreksi | Pesan jelas; unlock lewat Payroll/superadmin |
| Supervisor pages tetap nonfungsional | Ekspektasi user | Dokumentasikan out of scope |

---

## 13. Definition of Done M7 (G-M7)

- `go build ./...`, `go vet ./...`, `go test ./...`, `gofmt` bersih.
- Katalog 34 resource; mapping 11 permission + 3 retired; tes lulus.
- 61 route baseline (58 setelah pembersihan sesuai D-4) punya guard V/C/U/D; `RequirePermission` dihapus dari attendance/detect.
- `RequireManagementReadOnly` aktif; management GET 200, mutasi 403.
- Semua endpoint kehadiran memvalidasi work base/periode/employee/lock sesuai §4.
- 15 tabel terdaftar `OwnerAttendance`; Settings tidak menulis langsung.
- `schedule.Service`/`leave.ReadService`/`pagesettings`/`konstanta` dipakai; tidak ada query langsung baru.
- Import/audit status tahan restart.
- GET tidak menulis.
- `recapSave` transaksi + error propagation.
- Tidak ada halaman mock/deprecated.
- Tidak ada dead route/handler/komponen/permission dalam lingkup; pengecualian punya tanggal sunset.
- Smoke alur dan role lulus.
- Paritas Payroll/Reports/Dashboard lulus.
- Dokumentasi §16 diperbarui.

**Gate M7 penuh digabung ke G-CORE** sesuai catatan `docs/rencana_pengerjaan_upgrade_v2.md` §10A.7.

---

## 14. Keputusan yang Diminta

| # | Pertanyaan | Usulan |
|---|------------|--------|
| D-1 | Apakah resource RBAC dipecah 6 (`attendances`, `attendance_logs`, `attendance_export`, `overtime`, `consecutive_days`, `attendance_configs`) atau satu `attendance`? | **6 resource**; lebih jelas untuk User Management dan sesuai pola M4/M6 |
| D-2 | Apakah `manage overtime`, `approve overtime`, `unlock attendances` di-retire? | **Ya**; tidak ada route. Bila approval lembur ingin dibangun, pertahankan `approve overtime` dan tambahkan route |
| D-3 | Apakah halaman Lembur mock, Perhitungan Lembur deprecated, dan tab Pengaturan Absensi mock dihapus? | **Ya** |
| D-4 | Apakah `GET /logs`, `GET /logs/stats`, `DELETE /logs/batch/{batch}`, `GET /prepare/jobs` dihapus atau diekspos di UI? | **Verifikasi klien**; usul hapus `/logs`, `/logs/stats`, expose delete batch di riwayat import, pertahankan `prepare/jobs` untuk riwayat job |
| D-5 | Apakah `export attendances` dipetakan ke `attendance_export` V (paritas lama) atau `attendances` V (precedent M6)? | **`attendance_export` V** agar `manajemen` tidak otomatis bisa ekspor |
| D-6 | Apakah `attendance_configs` tetap tabel Attendance atau dipindah ke `page_settings`? | **Tetap `attendance_configs`**; `page_settings` hanya untuk page policy |
| D-7 | Apakah `att_records.segment` dinormalisasi menjadi `NOT NULL DEFAULT ''` + unique? | **Ya**, dengan backup dan migration terkontrol |
| D-8 | Apakah job import/audit dipindah ke `attendance_jobs` (tambah kolom `result`)? | **Ya** |
| D-9 | Apakah status legacy `skt`, `cmd`, `ctn`, `ctm`, `ct`, `izn` dipertahankan sebagai status valid sampai ada pemetaan bisnis? | **Ya**, terima apa adanya; normalisasi terpisah |
| D-10 | Apakah `attendance_autologs` dibiarkan deferred Supervisor? | **Ya**, jangan didaftarkan/diubah |

---

## 15. Keputusan Final

Disetujui 6 Desember 2026 dengan catatan data:

- **`att_raw_logs` wajib dipertahankan.** Tidak ada penghapusan/penulisan destruktif pada tabel ini.
- Tabel kehadiran lain boleh dibersihkan/dikoreksi bila diperlukan.
- Eksekusi langsung setelah persetujuan, tanpa konfirmasi tambahan.

Keputusan D-1 sampai D-10 dijalankan sesuai usulan, dengan pengurangan scope sebagai berikut:

| # | Keputusan final |
|---|-----------------|
| D-1 | 6 resource: `attendances`, `attendance_logs`, `attendance_export`, `overtime`, `consecutive_days`, `attendance_configs` |
| D-2 | `manage overtime`, `approve overtime`, `unlock attendances` di-retire |
| D-3 | Halaman Lembur mock, Perhitungan Lembur deprecated, dan form Pengaturan Absensi mock dihapus/diganti |
| D-4 | Route log yang tidak dipakai UI **belum dihapus**; dipertahankan dengan catatan sunset sampai klien eksternal dikonfirmasi |
| D-5 | `export attendances` → `attendance_export` V (paritas role lama) |
| D-6 | `attendance_configs` tetap tabel Attendance; `page_settings` dibaca lewat service |
| D-7 | Normalisasi `att_records.segment` disiapkan di skrip, **belum dijalankan** (butuh backup) |
| D-8 | Job import/audit dipindah ke `attendance_jobs`; detail hasil masih di memori untuk proses yang sama |
| D-9 | Status legacy diterima apa adanya; tidak dinormalisasi otomatis |
| D-10 | `attendance_autologs` tetap deferred Supervisor |

---

## 16. Hasil Implementasi M7

**Branch:** `m7-attendance` (dibuat dari `master` `b29a977`, 6 Desember 2026).
**Status:** paket inti M7-01–M7-13 dieksekusi. Gate penuh tetap digabung ke G-CORE.

### 16.1 RBAC dan route

- `internal/auth/catalog.go` — 6 resource baru: `attendances` (V+C+U), `attendance_logs` (V+C+D), `attendance_export` (V), `overtime` (V+C+U), `consecutive_days` (All), `attendance_configs` (V+C+U). Katalog 28 → **34**.
- `internal/auth/scope.go` — mapping `import attendances` → `attendance_logs` C, `export attendances` → `attendance_export` V; retire `manage overtime`, `approve overtime`, `unlock attendances`.
- `internal/auth/m7_scopes_test.go` — katalog, mapping, retired, sanitize.
- `internal/auth/rbac_v2_test.go` — jumlah katalog 34.
- `internal/modules/attendance/module.go` — 54 route memakai `RequireView/Create/Update/Delete` atau `RequireAnyResourceScope`; `RequireManagementReadOnly`; `RequirePermission` dihapus.
- `internal/modules/detect/module.go` — 7 route memakai guard V/C/U/D; management read-only.
- `internal/modules/attendance/module_route_test.go` — mengunci 54 route.
- `internal/modules/detect/module_route_test.go` — mengunci 7 route.
- `cmd/routedump` — **61 route** kehadiran (54 attendance + 7 detect).

### 16.2 Kepemilikan tabel

- `internal/platform/dbpolicy/policy.go` — 15 tabel kehadiran terdaftar `OwnerAttendance` + `ReadAll: true`.
- `internal/platform/dbpolicy/policy_test.go` — tes tulis/baca tabel kehadiran dan larangan tulis ke Employee/Schedule/Leave/Payroll/Org.
- `attendance_autologs` tidak didaftarkan (deferred Supervisor).

### 16.3 Service contract dan pembersihan lintas modul

- `internal/modules/schedule/service.go` — `RosterDetail`, `RosterDetails`, `WorkPatternRef`, `WorkPatterns`.
- `internal/modules/leave/read_service.go` — `ApprovedDay.LeaveRequestID`, `ApprovedDaysInRangeAll`, `PeriodByID`.
- `internal/modules/attendance/read_service.go` — `PreparesBetween`, `HasRecords`.
- `internal/modules/attendance/config_service.go` — CRUD `overtime_rules`, `overtime_rule_details`, `attendance_calculator_configs`; Settings memanggil service ini.
- `internal/modules/attendance/module.go` — handler memegang `schedule.Service`, `leave.ReadService`, `pagesettings.Service`, `ConfigService`, `ReadService`.
- `internal/modules/attendance/util.go` — roster, hari libur, cuti, kode cuti, nama cuti, `konstanta` dibaca lewat service.
- `internal/modules/attendance/overtime.go` — policy `page_settings` lewat `pagesettings.Service`; `payroll_configs` tidak lagi dibaca; config engine pindah ke `attendance_configs` page `hitung-lembur-engine`.
- `internal/modules/attendance/prepare.go` — pembacaan `employee_groups` legacy dihapus.
- `internal/modules/settings/payroll_configs2.go` — penulisan tabel Attendance didelegasikan ke `attendance.ConfigService`.
- `internal/domain/payroll.go` — `PeriodLocked`, `FixedWorkingDay` (dipakai Attendance tanpa impor Payroll).
- `internal/domain/attendance.go` — `HasAttendanceRecords` (dipakai Employee tanpa impor Attendance/cycle).
- `internal/modules/payroll/gaji.go` — LM/lembur dari `attendance.ReadService.PreparesBetween`.
- `internal/modules/employees/workhistory_service.go` — guard kehadiran lewat `domain.HasAttendanceRecords`.

### 16.4 Scope, lock, status, dan validasi

- `internal/modules/attendance/scope.go` — validasi work base aktif, periode per tanggal, anggota Karyawan Periode, lock payroll.
- `internal/modules/attendance/status.go` — status tetap + kode cuti + legacy; validasi review status.
- `prepareSync` — work base aktif dan lock payroll.
- `prepareLengkapi` — pre-validasi seluruh baris: karyawan, periode, membership, status, review, row lock, payroll lock.
- `prepareManualOvertime` — membership periode × work base, row lock, payroll lock, batas 0–1440 menit.
- `recapSave` — transaksi, propagasi error, payroll lock.
- `manualSyncData` — GET tidak lagi menulis; `syncLeaveIDs` dipindah ke fetch/push.
- `consecutiveStore/Update` — karyawan ada, overlap check, total hari dihitung server.
- `detect/startRun` — work base aktif.
- `configShow/configUpdate` — allowlist page.

### 16.5 Import dan audit persistence

- `attendance_jobs` menjadi penyimpanan status import: `startImportJob`, `importJobStatus`; status batch tahan restart.
- `processImportFile` meng-update job `done`/`failed`, progress, dan summary.
- `importStatus` membaca DB; batch tidak dikenal → 404.
- Audit memakai `attendance_jobs` (`type='audit'`); progress dan status tersimpan; `auditPayload` dapat merekonstruksi scope setelah restart.
- Detail hasil import/audit tetap di memori untuk proses yang sama; setelah restart, status dan ringkasan tetap terbaca.

### 16.6 Frontend

- `web/src/router/index.js` — route kehadiran memakai `meta.resource`/`meta.scope`; route `attendance/overtime` dan `attendance/overtime-calculation` dihapus; import komponen mock/deprecated dihapus.
- `web/src/Layouts/Admin/Sidebar.vue` — 8 item kehadiran memakai `resource`/`scope`.
- `web/src/Pages/Admin/Attendance/Overtime` dan `OvertimeCalculation` — dihapus.
- `web/src/Pages/Admin/Settings/Partials/AttendanceSettings.vue` — mock diganti panel tautan nyata (Hitung Lembur, Payroll Configs, Pola Kerja).
- `RolePermissionsTab.vue` — grup **Kehadiran** berisi 6 resource.
- `SyncKehadiran.vue`, `LogImport.vue`, `Recap/Index.vue`, `ManualSync.vue`, `Deteksi/Index.vue`, `Consecutive/Index.vue`, `HitungLemburDanUm/*` — tombol memakai `canCreate/canUpdate/canDelete/canView('attendance_export')`.
- `SettingsOffcanvas` (3 komponen) — `canEdit` memakai `auth.canUpdate('attendance_configs')`.

### 16.7 Verifikasi yang sudah dijalankan

- `go build ./...` — lulus.
- `go test ./...` — lulus (seluruh paket).
- `go vet ./...` — lulus.
- `gofmt` pada file yang diubah — bersih.
- `npx vite build` — lulus (`✓ built in 4.04s`).
- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- `go run ./cmd/routedump` — 61 route kehadiran (54 attendance + 7 detect).
- `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` — `unknown=0`, `new_scope_rows=14`, `existing_rows=108`.
- `go run ./cmd/migrate-scopes -apply -preserve-existing` — selesai; `permission_scopes` 108 → **122 baris**, 33 resource.
- `scripts/2026-12-06-m7-attendance-integrity.sql` — laporan berjalan; duplikat 0, orphan 0, 690 periode mismatch, 39.932 raw log `is_processed=0`, 206 `att_records.segment NULL`.

### 16.8 Sisa pekerjaan / utang

- Route log yang tidak dipakai UI (`GET /logs`, `GET /logs/stats`, `DELETE /logs/batch`, `GET /prepare/jobs`, `POST /logs/import-bin`) belum dihapus; menunggu konfirmasi klien eksternal.
- Normalisasi `att_records.segment` (`NULL` → `''` + NOT NULL) **sudah dijalankan** setelah backup; `recapSave` diperbarui memakai `segment=''`.
- Perbaikan 690 `att_prepares.periode_start/end` **sudah dijalankan**; mismatch menjadi 0.
- `att_raw_logs` tidak diubah (tetap 39.932 baris).
- `attendance_autologs` tetap deferred.
- Halaman Supervisor Attendance tetap memanggil endpoint yang belum ada (out of scope).
- Tes DB integrasi penuh M7 (`HRIS_ATT_IT=1`) belum dijalankan pada sesi ini; tes unit/paket lulus.
- Gate G-M7 penuh digabung ke G-CORE.

---

## 17. Operasional yang Dijalankan

| Langkah | Hasil |
|---------|-------|
| Branch | `m7-attendance` dari `master` `b29a977` |
| `migrate-scopes -dry-run -report -preserve-existing` | `unknown=0`, `new_scope_rows=14`, `existing_rows=108` |
| `migrate-scopes -apply -preserve-existing` | selesai; `permission_scopes` 122 baris / 33 resource |
| Verifikasi role | `hrmanager` attendances V+C+U, logs V+C+D, export V, overtime V+C, consecutive All, configs V+C+U; `hr_ast` attendances V, logs V, export V, overtime V+C; `manajemen` attendances V, logs V |
| Skrip integritas M7 | berjalan read-only; temuan historis tercatat |
| Build frontend | `npx vite build` lulus |
| Backup DB | `C:/Users/TENGKU/AppData/Local/Temp/hris_go-m7-backup-20261207-023233.sql` (277 MB) |
| Build & restart server | `hris.exe` M7 dibangun; server lama (PID 20412) dihentikan; server baru PID **17256**; `/api/health` **200** |
| Smoke demo | `node scripts/smoke.mjs` — **15/15 lulus** |
| Smoke GET M7 | prepare list/stats/overtime-summary, manual-sync data/employees/groups, configs, consecutive, recap, raw-finger periods, logs/stats, detect runs, prepare jobs — **semua 200** (setelah parameter periode/dates benar) |
| Smoke guard role | `hrmanager`: sync/lock/hitung 422 (guard lolos, validasi body); `hr_ast`: prepare/list 200, logs 200, export 200, sync/lock 403, hitung 422; `manajemen`: prepare/list 200, logs 200, export **403**, sync/lock/hitung 403; `hrbranch`: prepare/list 200, logs/export/sync/lock/hitung 403 |
| Export parity | `manajemen` tanpa `attendance_export` → export recap **403**, sesuai paritas lama |
| Lock payroll | tidak diuji karena tidak ada `pay_records` berstatus `locked` di DB lokal |
| Cleanup `att_records.segment` | `UPDATE segment=''` 206 baris; kolom menjadi `NOT NULL DEFAULT ''`; duplikat 0 |
| Cleanup `att_prepares` periode | 690 baris diperbaiki; mismatch menjadi 0 |
| `att_raw_logs` | **tidak disentuh**; tetap 39.932 baris |
| Recap save pasca-cleanup | `POST /attendance/recap/save` (periode 11, work base 1) — **200**, 205 karyawan; 206 baris `att_records`, 0 NULL, 0 duplikat |
| Smoke ulang | `node scripts/smoke.mjs` — **15/15 lulus**; server PID baru **13604**, health 200 |
