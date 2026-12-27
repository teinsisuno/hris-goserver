# Filter Group Manual Sync & Auto Sync dari Snapshot Karyawan Periode — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Filter group Manual Sync dan Auto Sync membaca `employee_period_members.groups` dengan
snapshot murni.

**Architecture:** Helper Go di paket attendance memuat snapshot group per periode × work base,
mem-parse JSON menjadi `map[employee_id][]code`, lalu menyaring daftar ID scope yang sudah ada.

**Tech Stack:** Go, GORM/MySQL, Vue (tanpa perubahan).

**Spec:** `docs/superpowers/specs/2026-12-27-manual-sync-group-period-snapshot-design.md`

## Global Constraints

- Snapshot NULL/kosong/invalid = tanpa group; tanpa fallback ke `employee_group_members`.
- Daftar master group untuk UI tetap dari `employee_group_masters`.

## Review Focus

- Baris `employee_period_members` dengan `groups` NULL/tidak valid tidak boleh error dan tidak cocok.
- Duplikat kode/snapshot invalid tidak menggandakan karyawan.
- Filter work base: baris periode di work base lain tidak boleh ikut cocok.
- `work_base_id = 0` (jika dipanggil) menggabungkan snapshot semua baris periode karyawan.

---

### Task 1: Helper snapshot + unit test

**Files:**
- Create: `internal/modules/attendance/period_group.go`
- Test: `internal/modules/attendance/period_group_test.go`

- [ ] Tulis unit test `parsePeriodGroupCodes` (valid, null, invalid, kosong/duplikat) dan
      `filterEmployeeIDsByGroupCodes` (match/trim/tanpa kode).
- [ ] Implementasikan `parsePeriodGroupCodes`, `periodGroupCodesByEmployee`,
      `filterEmployeeIDsByGroupCodes`.
- [ ] Jalankan `go test ./internal/modules/attendance/ -run 'TestParsePeriodGroupCodes|TestFilterEmployeeIDsByGroupCodes'`.

### Task 2: Manual Sync memakai snapshot

**Files:**
- Modify: `internal/modules/attendance/manualsync.go`
- Modify: `internal/modules/attendance/manualsync_worktime_handler.go`
- Modify: `internal/modules/attendance/util.go` (hapus `employeeIDsInGroupCodes` bila tak terpakai)

- [ ] `returnManualRecords`: filter `group_codes[]` dan `employee.group_codes` dari snapshot.
- [ ] `manualSyncEmployees`: filter `group_codes[]` dari snapshot.
- [ ] `manualSyncPushPrepare` dan `manualSyncWorktime`: intersect scope dengan snapshot.

### Task 3: Auto Sync memakai snapshot

**Files:**
- Modify: `internal/modules/attendance/autosync.go`

- [ ] `autoSyncEmployeeIDs`, `autoSyncData` (`group_codes` per karyawan),
      `autoSyncScopeFromBody`, `autoSyncLock` memakai snapshot.

### Task 4: Perbarui tes integrasi

**Files:**
- Modify: `internal/modules/attendance/manualsync_integration_test.go`
- Modify: `internal/modules/attendance/manualsync_lengkapi_integration_test.go`
- Modify: `internal/modules/attendance/manualsync_push_prepare_integration_test.go`
- Modify: `internal/modules/attendance/manualsync_worktime_integration_test.go`
- Modify: `internal/modules/attendance/autosync_write_integration_test.go`
- Modify: `internal/modules/attendance/autosync_integration_test.go`

- [ ] Fixture menaruh `groups` snapshot pada member group (tetap menyimpan `employee_group_members`
      untuk jalur lama overtime/prepare).
- [ ] Tes Manual Sync: snapshot dipakai; live-only tidak cocok; NULL snapshot tidak cocok.
- [ ] Tes Auto Sync: filter/data/stats/lock memakai snapshot walau keanggotaan live dihapus.
- [ ] Jalankan `go build ./...` dan tes terkait.
