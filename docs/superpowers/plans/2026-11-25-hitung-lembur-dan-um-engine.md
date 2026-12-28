# Hitung Lembur dan UM — Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Mengganti engine waktu lembur dan template uang makan dengan aturan final §15 spec, menjalankan keduanya sebagai background job dengan progress bar dan penulisan atomik.

**Architecture:** Perhitungan waktu dan uang dipisah menjadi fungsi murni per hari (mudah diuji tanpa DB). Job (`attendance_jobs`) menghitung semua hasil di memori, lalu menulis hasil dalam satu transaksi: gagal → rollback, ulangi dari awal. UI memantau job lewat endpoint status.

**Tech Stack:** Go `chi`, GORM raw SQL, MySQL, Vue 3 + Vite.

**Spec:** `docs/superpowers/specs/2026-11-24-hitung-lembur-dan-um-design.md` (§15 = aturan final).

## Global Constraints

- Jangan commit/push kecuali diminta user.
- Aturan waktu final: `rule_1`, `rule_2`, `rule_shift`, `rule_logshift` (spec §15.1). Rumus keterlambatan: `late = max(0, check_in − schedule_in − toleransi)`; datang lebih awal = 0.
- `rule_shift` Minggu = hari kerja (`overtime`); `rule_logshift` Minggu/libur = fixed 480 menit (`lm`), tidak terpengaruh keterlambatan/kurang jam.
- `maks_lembur` memotong hasil rule per jenis hari kalender, sebelum multiplier.
- Multiplier `overtime` dari `overtime_rules`; `lm` = `max(0, (lm − 60) × 2)` menit.
- Uang memakai jam: `menit / 60`. Nominal uang lembur harian tidak dibulatkan ke rupiah penuh (disimpan dengan desimal); pembulatan hanya saat tampil.
- `um_code`: `DUA`, `Half`, `FULL`; report memakai kode baru (bukan dipetakan).
- Template UM-OV: `umakan_general`, `ulembur_general`, `umakan_teknisi`, `ulembur_spesifik`, `tidak_dihitung`.
- Rate teknisi terpisah: `work_day`, `sabtu`, `minggu`.
- `toleransi_jam_kerja` tidak dipakai di halaman/engine ini.
- Job: tabel `attendance_jobs`, background, progress, tolak job sama < 30 detik, `interrupted` saat restart, atomic replace + rollback.
- Satu record config per tab; jangan gabung.
- Halaman lama tetap ada sampai verifikasi engine baru.

## Review Focus

1. **Batas keterlambatan** — datang lebih awal tidak boleh dihitung terlambat; toleransi General menimpa toleransi shift. Test: `TestComputeDayTimeLateAndEarly`.
2. **Minggu rule_shift vs rule_logshift** — shift: Minggu masuk `overtime`; logshift: Minggu/libur fixed 480 di `lm`. Test: `TestComputeDayTimeSunday`.
3. **Batas uang makan** — tepat 2/4/8 jam harus masuk ambang yang benar (`≥`), bukan celah. Test: `TestUmakanGeneralThresholds`.
4. **Satuan uang** — `overtime_count`/`lm_count` menit harus dibagi 60; teknisi `(menit/60/7)×rate`. Test: `TestUlemburTemplatesUseHours`, `TestUmakanTeknisi`.
5. **Atomic replace** — job gagal tidak boleh meninggalkan data setengah jadi; ulangi dari awal. Test DB-gated: `TestHitungJobRollback`.
6. **Job ganda** — dua POST untuk scope sama < 30 detik ditolak 409; job `running` saat restart menjadi `interrupted`. Test: `TestJobDuplicateGuard`, `TestJobRecoverInterrupted`.
7. **Config lama** — `entitlement` lama dan rule `rule_3`/`rule_special` tidak boleh membuat tab crash. Test node: `prepareForSave` migrasi.

---

## File Structure

```
internal/modules/attendance/
  overtime_rule_time.go          fungsi murni rule waktu + test
  overtime_rule_time_test.go
  overtime_rule_money.go         fungsi murni template uang + test
  overtime_rule_money_test.go
  overtime_rule_config.go        baca config UM-OV/Kalkulasi OV + pemilihan rule
  overtime_rule_config_test.go
  jobs.go                        tabel + CRUD job + recovery
  jobs_test.go
  overtime_engine_job.go         orkestrasi job hitung lembur & uang
  overtime_engine_job_test.go    (DB-gated)

web/src/Pages/Admin/Attendance/HitungLemburDanUm/
  Index.vue                      progress bar + polling job
  Components/UmOvTab.vue         dropdown template
  Components/KalkulasiOvTab.vue  empat rule
  Components/RateUmTab.vue       tabel teknisi terpisah
  composables/settingsDefaults.js

internal/modules/attendance/util.go   default technician_rates
internal/modules/attendance/module.go route job
internal/modules/reports/*            kode um_code DUA/Half/FULL
```

---

### Task 1: Config shapes — template, rule, rate teknisi

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/composables/settingsDefaults.js`
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/UmOvTab.vue`
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/KalkulasiOvTab.vue`
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/RateUmTab.vue`
- Modify: `internal/modules/attendance/util.go` (`defaultsFor("hitung-lembur-rate-um")`)

**Interfaces:**
- Produces:
  - `UM_OV_TEMPLATES = ['umakan_general','ulembur_general','umakan_teknisi','ulembur_spesifik','tidak_dihitung']`
  - `UM_OV_TEMPLATE_LABELS`
  - `RULE_OPTIONS = ['rule_1','rule_2','rule_shift','rule_logshift']`
  - `SETTINGS_DEFAULTS['hitung-lembur-rate-um'].technician_rates = { work_day: 0, sabtu: 100000, minggu: 200000 }`
  - UM-OV record: `{ code, template, days }`; baris tanpa template = `tidak_dihitung`.

- [ ] **Step 1: Tulis cek gagal (node)**

```bash
cd web && node --input-type=module -e "import('./src/Pages/Admin/Attendance/HitungLemburDanUm/composables/settingsDefaults.js').then(m => { const ov = m.prepareForSave(m.SETTINGS_PAGES.umOv, { source_group_label:'PERHITUNGAN', by_label:{ PERHITUNGAN:[{ code:'UM', entitlement:'khusus', days:{} },{ code:'OV', template:'ulembur_spesifik', days:{} },{ code:'X', template:'nope', days:{} }] } }); const r = ov.by_label.PERHITUNGAN; if (r[0].template !== 'ulembur_spesifik') throw new Error('legacy khusus: '+r[0].template); if (r[1].template !== 'ulembur_spesifik') throw new Error('template kept'); if (r[2].template !== 'tidak_dihitung') throw new Error('fallback: '+r[2].template); const k = m.prepareForSave(m.SETTINGS_PAGES.kalkulasiOv, { rules:{ OS:{ P:'rule_3', S:'rule_special' } } }, { patterns:[{ code:'OS' }] }); if (k.rules.OS.P !== 'rule_shift' || k.rules.OS.S !== 'rule_logshift') throw new Error('rule migrate'); const rate = m.prepareForSave(m.SETTINGS_PAGES.rateUm, { rates:{}, technician_rates:{ work_day:'-1', sabtu:'150000.4', minggu:'' }, bucket_members:{} }); if (rate.technician_rates.work_day !== 0 || rate.technician_rates.sabtu !== 150000) throw new Error('tech rate'); console.log('ok') })"
```

Expected: FAIL — `legacy khusus: ...` atau `template kept`.

- [ ] **Step 2: Implement `settingsDefaults.js`**

Ganti `UM_OV_ENTITLEMENTS`/labels dengan template:

```js
export const UM_OV_TEMPLATES = ['umakan_general', 'ulembur_general', 'umakan_teknisi', 'ulembur_spesifik', 'tidak_dihitung']
export const UM_OV_TEMPLATE_LABELS = {
  umakan_general: 'Uang Makan General',
  ulembur_general: 'Uang Lembur General',
  umakan_teknisi: 'Uang Makan Teknisi',
  ulembur_spesifik: 'Uang Lembur Spesifik',
  tidak_dihitung: 'Tidak dihitung',
}
export const RULE_OPTIONS = ['rule_1', 'rule_2', 'rule_shift', 'rule_logshift']
```

`normalizeSettings` untuk UM-OV: migrasi `entitlement` lama →
`um → umakan_general`, `ov → ulembur_general`, `um_khusus → umakan_teknisi`,
`ov_khusus/khusus → ulembur_spesifik`; nilai tak dikenal → `tidak_dihitung`.
Kalkulasi OV: `rule_3 → rule_shift`, `rule_special → rule_logshift`.

`prepareForSave` UM-OV: tulis `template` (bukan `entitlement`), validasi terhadap
`UM_OV_TEMPLATES`, fallback `tidak_dihitung`. Rate UM: clamp `technician_rates`
(`work_day`, `sabtu`, `minggu`) dengan `money()`.

Default `SETTINGS_DEFAULTS['hitung-lembur-rate-um']` tambah:
`technician_rates: { work_day: 0, sabtu: 100000, minggu: 200000 }`.

- [ ] **Step 3: Jalankan cek (harus lulus)**

Run perintah Step 1. Expected: `ok`.

- [ ] **Step 4: UI**

- `UmOvTab.vue`: dropdown opsi `UM_OV_TEMPLATES` + label; tanpa opsi kosong;
  `rowFor` fallback `template: 'tidak_dihitung'`; help text template.
- `KalkulasiOvTab.vue`: opsi `RULE_OPTIONS`.
- `RateUmTab.vue`: tambah tabel terpisah **Rate Teknisi** dengan tiga input:
  `work_day`, `sabtu`, `minggu/libur`.
- `util.go`: `defaultsFor("hitung-lembur-rate-um")` tambah `technician_rates`.
  Perbarui `util_test.go` untuk memeriksa key baru.

- [ ] **Step 5: Verifikasi**

Run: `cd web && node ...` (Step 1) → `ok`; `npm --prefix web run build` → sukses;
`go test ./internal/modules/attendance -run TestDefaultsFor -v` → PASS.

---

### Task 2: Fungsi murni rule waktu

**Files:**
- Create: `internal/modules/attendance/overtime_rule_time.go`
- Create: `internal/modules/attendance/overtime_rule_time_test.go`

**Interfaces:**
- Produces:
  - `type timeDayKind int` (`dayWorkday`, `daySaturday`, `daySunday`, `dayHoliday`)
  - `type timeRule string` dengan nilai sama seperti config: `rule1 = "rule_1"`, `rule2 = "rule_2"`, `ruleShift = "rule_shift"`, `ruleLogshift = "rule_logshift"`
  - `type timeInput struct { CheckIn, CheckOut, ScheduleIn *time.Time; WorkDayMinutes, HalfDayMinutes, LateTolerance, MaxMinutes int; Rule timeRule; Day timeDayKind }`
  - `type timeResult struct { LateMinutes, Overtime, LM int }`
  - `func computeDayTime(in timeInput) timeResult`

- [ ] **Step 1: Tulis test gagal**

Test tabel dengan minimal kasus:

```go
func TestComputeDayTimeLateAndEarly(t *testing.T)     // rule_1 vs rule_2
func TestComputeDayTimeSunday(t *testing.T)           // shift vs logshift
func TestComputeDayTimeNegativeIsZero(t *testing.T)
func TestComputeDayTimeMaxCap(t *testing.T)
func TestComputeDayTimeOvernight(t *testing.T)
```

Nilai uji:
- schedule 08:00, work_day_hours 9 (540), half_day 6 (360).
- workday check_in 08:00 check_out 18:00 → rule_1/2 = 60.
- check_in 07:45 check_out 18:00 → rule_1 = 60, rule_2 = 75.
- check_in 08:15 check_out 18:00 → keduanya 45, late 15.
- Sabtu check_in 08:00 check_out 14:00 → 0; check_out 16:00 → 120.
- Minggu check_in 08:00 check_out 16:00 → rule_1/2 `LM=480`; rule_shift `Overtime=0` (8j < 9j); rule_logshift `LM=480` meski check_out 20:00.
- Max 180 pada hasil 300 → 180.
- Overnight schedule 20:00, check_in 20:00, check_out 08:00 → 720 total (12 jam).

- [ ] **Step 2: Jalankan test (gagal)**

Run: `go test ./internal/modules/attendance -run TestComputeDayTime -v`
Expected: FAIL — undefined.

- [ ] **Step 3: Implementasi**

- `computeDayTime` mengikuti spec §15.1:
- `late = max(0, minutes(checkIn - scheduleIn) - LateTolerance)` hanya untuk `rule_1`, `rule_shift`, `rule_logshift`; `rule_2` selalu `LateMinutes = 0` dan tidak mengurangi total.
- rule_1/rule_shift/ruleLogshift: `total = minutes(scheduleIn → checkOut) - late`.
- rule_2: `total = minutes(checkIn → checkOut)`.
- workday: `max(0, total - WorkDayMinutes)`.
- Sabtu: `max(0, total - HalfDayMinutes)`.
- Minggu/libur:
  - rule_1/2: `minutes(checkIn → checkOut)`.
  - rule_shift: Minggu = workday; libur = `minutes(checkIn → checkOut)`.
  - rule_logshift: 480 menit.
- `maks` per jenis hari kalender (`MaxMinutes > 0`).
- Kolom: workday/Sabtu/rule_shift-Minggu → `Overtime`; selain itu → `LM`.
- Semua negatif → 0; `checkIn`/`checkOut` nil → hasil nol.

- [ ] **Step 4: Jalankan test (lulus)**

Run perintah Step 2. Expected: PASS.

---

### Task 3: Multiplier

**Files:**
- Modify: `internal/modules/attendance/overtime.go` (tambahkan helper murni)
- Create: `internal/modules/attendance/overtime_multiplier_test.go`

**Interfaces:**
- Produces:
  - `func sundayMultiplier(lmMinutes int) int` → `max(0, (lmMinutes-60)*2)`
  - `func (e *overtimeEngine) workdayMultiplier(minutes int, wpID *int64, isSaturday bool) int`
    → `multiplyFromRule(minutes, false, 0, wpID, isSaturday)`, fallback 1.5/2.

- [ ] **Step 1: Test gagal**

```go
func TestSundayMultiplier(t *testing.T) // 480→840, 0→0, 30→0
```

- [ ] **Step 2: Implementasi + jalankan**

Run: `go test ./internal/modules/attendance -run TestSundayMultiplier -v` → PASS.

---

### Task 4: Pemilihan rule + gating UM-OV

**Files:**
- Create: `internal/modules/attendance/overtime_rule_config.go`
- Create: `internal/modules/attendance/overtime_rule_config_test.go`

**Interfaces:**
- Produces:
  - `type umOvRow struct { Template string; Days map[string]bool }`
  - `type ruleConfig struct { Rules map[string]map[string]timeRule; UmOvLabel string; UmOv map[string]umOvRow }`
  - `func (h *handler) loadRuleConfig() ruleConfig`
  - `func pickRule(rules map[string]map[string]timeRule, patternCode, family string) timeRule`
  - `func dayAllowed(row umOvRow, exists bool, day timeDayKind) bool`
    → baris tidak ada = semua hari dihitung.

- [ ] **Step 1: Test gagal**

- `pickRule` tanpa entri → `rule2`.
- `pickRule` dengan `P` → nilai.
- `dayAllowed` baris tidak ada → true; baris ada dengan `workday=false` → false.
- `loadRuleConfig` membaca `attendance_configs` (DB-gated, `HRIS_ATT_IT=1`) dan
  memetakan `template`/`days`.

- [ ] **Step 2: Implementasi + jalankan**

Run: `go test ./internal/modules/attendance -run 'TestPickRule|TestDayAllowed' -v` → PASS.

---

### Task 5: Infrastruktur job

**Files:**
- Create: `internal/modules/attendance/jobs.go`
- Create: `internal/modules/attendance/jobs_test.go`
- Modify: `internal/modules/attendance/module.go` (route + recovery saat Mount)

**Interfaces:**
- Produces:
  - `const jobTypeHitungLembur = "hitung_lembur"`, `jobTypeHitungUang = "hitung_uang_lembur"`
  - `func (h *handler) startJob(jobType string, wb, periodID int64, start, end string, total int) (string, error)`
  - `func (h *handler) updateJob(id string, processed, total int, message string)`
  - `func (h *handler) finishJob(id string, status, message string)`
  - `func (h *handler) jobStatus(w,r)` / `jobHistory(w,r)`
  - `func (h *handler) recoverInterruptedJobs()`
  - Tabel `attendance_jobs` (DDL `CREATE TABLE IF NOT EXISTS`).

- [ ] **Step 1: Test murni gagal**

```go
func TestJobScopeKeyStable(t *testing.T) {
    a := jobScopeKey("hitung_lembur", 1, "2026-11-01", "2026-11-30")
    b := jobScopeKey("hitung_lembur", 1, "2026-11-01", "2026-11-30")
    c := jobScopeKey("hitung_lembur", 2, "2026-11-01", "2026-11-30")
    if a != b || a == c || a == "" { t.Fatalf("scope key not stable: %q %q %q", a, b, c) }
}
```

`isDuplicateJob` (DB-gated): job `running`/`queued` atau `created_at > NOW()-30s`.

- [ ] **Step 2: Implementasi**

DDL:

```sql
CREATE TABLE IF NOT EXISTS attendance_jobs (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  uuid CHAR(36) NOT NULL UNIQUE,
  type VARCHAR(50) NOT NULL,
  work_base_id BIGINT UNSIGNED NOT NULL,
  period_id BIGINT UNSIGNED NULL,
  start_date DATE NOT NULL,
  end_date DATE NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'queued',
  processed INT NOT NULL DEFAULT 0,
  total INT NOT NULL DEFAULT 0,
  message TEXT NULL,
  created_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  finished_at TIMESTAMP NULL,
  INDEX idx_jobs_scope (type, work_base_id, start_date, end_date, status)
)
```

`Mount` memanggil `h.recoverInterruptedJobs()` (update `queued/running` →
`interrupted`, pesan "Server restart").

Endpoint (permission `view attendances`):
`GET /api/v1/attendance/prepare/jobs/{id}` dan `GET /api/v1/attendance/prepare/jobs`.
POST hitung (Task 6/8) memakai `calculate overtime`.

- [ ] **Step 3: Jalankan test**

Run: `go test ./internal/modules/attendance -run TestJob -v` → PASS
(DB-gated dengan `HRIS_ATT_IT=1`).

---

### Task 6: Job Hitung Lembur

**Files:**
- Modify: `internal/modules/attendance/overtime.go:643-741`
- Create: `internal/modules/attendance/overtime_engine_job_test.go`

**Interfaces:**
- `prepareHitungLembur` → validasi, `startJob`, `go h.runHitungLemburJob(...)`,
  return 202 `{job_id}`.
- `runHitungLemburJob` → hitung semua `timeResult` di memori; update progress;
  tulis dalam satu transaksi.

- [ ] **Step 1: Implementasi orkestrasi**

- Ambil prepares + roster + holiday + config (Task 4).
- Per karyawan/hari: tentukan `dayKind`, `rule`, gating UM-OV, `computeDayTime`,
  multiplier, `maks_lembur` sudah di `computeDayTime`.
- Kumpulkan `[]prepareUpdate{ID, LateMinutes, LM, LMCount, Overtime, OvertimeCount}`.
- `tx := DB.Begin()`; update tiap baris; `tx.Commit()`; gagal → `tx.Rollback()`,
  `finishJob(id, "failed", err)`.
- Progress tiap 25 baris: `updateJob`.

- [ ] **Step 2: Test DB-gated**

`TestHitungLemburJobAtomic`: dengan `HRIS_ATT_IT=1`, jalankan scope kecil;
pastikan status `done`, jumlah `processed = total`, dan nilai satu baris sesuai
rule. Test rollback: paksa error (mis. ID invalid) → status `failed`, data lama
tidak berubah.

- [ ] **Step 3: Verifikasi**

Run: `go build ./... && go test ./internal/modules/attendance -run TestHitungLemburJob -v`.

---

### Task 7: Fungsi murni template uang

**Files:**
- Create: `internal/modules/attendance/overtime_rule_money.go`
- Create: `internal/modules/attendance/overtime_rule_money_test.go`

**Interfaces:**
- Produces:
  - `type moneyInput struct { Template string; OvertimeMinutes, LMMinutes, OvertimeCount, LMCount int; GajiPokok, Tunjangan, TJMasakerja float64; Rates map[string]float64; TechnicianRates map[string]float64; Day timeDayKind }`
  - `type moneyResult struct { UMCode string; Nominal float64; LemburHours float64 }`
  - `func computeDayMoney(in moneyInput) moneyResult`

- [ ] **Step 1: Test gagal**

- `ulembur_general`: gaji 3.460.000 + tunjangan 100.000 + tj 50.000; count 120 menit → `(3610000/173)*2 = 41734,10…` → 41.734.
- `ulembur_spesifik`: gaji 3.460.000; count 120 → 40.000.
- `umakan_general` thresholds: workday 119→0, 120→DUA/weekday; Sabtu 119→0, 120→Half/sabtu_dua, 239→Half, 240→FULL/sabtu_full; Minggu 239→0, 240→Half/minggu_half, 479→Half, 480→FULL/minggu_full.
- `umakan_teknisi`: workday 120→DUA/work_day; Sabtu 420 menit→100.000; Sabtu 210→50.000; Minggu 840→400.000; Minggu 0→0.
- `tidak_dihitung` → nol.

- [ ] **Step 2: Jalankan test (gagal)**

Run: `go test ./internal/modules/attendance -run TestComputeDayMoney -v` → FAIL.

- [ ] **Step 3: Implementasi**

Ikuti spec §15.2. `hours = minutes/60`; `round` ke rupiah.
`umakan_general` memakai `OvertimeMinutes` untuk workday/Sabtu dan `LMMinutes`
untuk Minggu/libur; rate dari `Rates`.
`umakan_teknisi` memakai `TechnicianRates`.

- [ ] **Step 4: Jalankan test (lulus)**

Run perintah Step 2 → PASS.

---

### Task 8: Job Hitung Uang Makan & Lembur + insentif

**Files:**
- Modify: `internal/modules/attendance/overtime.go:943+` (`prepareHitungUangLembur`)
- Create/modify: `internal/modules/attendance/overtime_engine_job_test.go`

**Interfaces:**
- `prepareHitungUangLembur` → validasi, `startJob`, goroutine, 202 `{job_id}`.
- `runHitungUangJob` → hitung `employee_overtime` rows di memori; atomic replace.
- Insentif: group non-manual → `employee_salaries.insentif` efektif akhir periode;
  satu baris tanggal akhir periode (24) dengan `insentif`; group manual dikecualikan.

- [ ] **Step 1: Implementasi orkestrasi**

- Ambil anggota periode, prepares, config UM-OV, rate, salary parts.
- Per karyawan/hari: template dari group; `computeDayMoney`; kumpulkan row
  `{employee_id, date, lembur, lembur_hitung, um_code, nominal, insentif, komponen}`.
- Insentif: setelah baris harian, pastikan baris tanggal akhir periode ada;
  tambahkan `insentif` dari salary untuk group non-manual.
- `tx`: `DELETE FROM employee_overtime WHERE pay_periode_id = ? AND employee_id IN ?`;
  insert semua row; commit/rollback.
- Progress per karyawan.

- [ ] **Step 2: Test DB-gated**

`TestHitungUangJobAtomic`: scope kecil; status `done`; jumlah row; satu baris
`ulembur_general` nominal sesuai; satu baris `umakan_general` `um_code`.
`TestHitungUangJobRollback`: paksa error → row lama utuh.

- [ ] **Step 3: Verifikasi**

Run: `go build ./... && go test ./internal/modules/attendance -run TestHitungUangJob -v`.

---

### Task 9: Report memakai DUA/Half/FULL

**Files:**
- Modify: `internal/modules/reports/service.go` (switch `UMCode`)
- Modify: `internal/modules/reports/handlers_uang_makan.go`
- Modify: `internal/modules/reports/exports.go`, `prints.go` (label kolom bila perlu)

**Interfaces:**
- Report membaca `um_code` `DUA`, `Half`, `FULL` (bukan `"2"`/`"HALF"`).
- Label kolom “2” menjadi “DUA” bila tampil di UI.

- [ ] **Step 1: Ganti kode**

Cari `case "2":` / `case "HALF":` / `"FULL"` di modul reports; ganti ke
`DUA`/`Half`/`FULL`. Jangan menambahkan pemetaan dari kode lama — engine baru
hanya menulis kode baru.

- [ ] **Step 2: Verifikasi**

Run: `go build ./... && go test ./...` → sukses.

---

### Task 10: UI progress bar + polling

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Index.vue`

**Interfaces:**
- `startJob(type)` → POST, simpan `jobId`, mulai `setInterval` poll 1 detik.
- `pollJob()` → GET status; update `progress {processed,total,status,message}`.
- `stopPolling()` saat `done`/`failed`/`interrupted`.
- Progress bar di bawah toolbar; tombol Hitung nonaktif saat `running`.

- [ ] **Step 1: Implementasi**

- Ganti `handleCalculate` dan `handleCalculateUangLembur` agar POST mengembalikan
  `{job_id}` (202) dan tidak menunggu hasil.
- Tampilkan bar: `width = total ? processed/total*100 : 0`; teks
  `processed/total`; pesan status.
- Saat `done` → `fetchData(...)`; saat `failed`/`interrupted` → tombol aktif lagi
  + pesan.
- Hentikan interval saat komponen unmount.

- [ ] **Step 2: Verifikasi**

Run: `npm --prefix web run build` → sukses. Manual: klik Hitung → progress
bergerak → selesai → tabel refresh; klik dua kali → kedua tombol nonaktif.

---

### Task 11: Verifikasi akhir

**Files:** tidak ada perubahan kode.

- [ ] **Step 1: Backend**

Run: `go build ./...`
Run: `go test ./...`
Run (DB): `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run 'TestJob|TestHitung' -v`
Expected: semua PASS.

- [ ] **Step 2: Frontend**

Run: `npm --prefix web run build` → sukses.

- [ ] **Step 3: End-to-end**

Dengan server + DB:
1. Hitung Lembur pada satu periode → job `done`, `att_prepares.overtime/lm/count`
   terisi sesuai rule contoh.
2. Hitung Uang Makan & Lembur → `employee_overtime` terisi; `um_code` DUA/Half/FULL;
   insentif muncul di tanggal 24.
3. Matikan server saat job berjalan → nyalakan lagi → job `interrupted`, data lama
   utuh, Hitung bisa diulang.
4. Klik Hitung dua kali < 30 detik → permintaan kedua 409.
5. Report uang makan membaca kode baru tanpa error.

- [ ] **Step 4: Laporkan**

Sebutkan perintah + hasil, dan butir yang belum dijalankan (mis. butuh DB/akun).
