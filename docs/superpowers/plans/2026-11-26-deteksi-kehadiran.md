# Deteksi Kehadiran Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Membangun modul deteksi IN/OUT independen yang membaca hanya scan fingerprint mentah, menyimpan hasilnya di tabel `att_detect_*`, dan menampilkannya di halaman auditor baru.

**Architecture:** Modul Go baru `internal/modules/detect` dengan engine murni (`engine/`) yang tidak menyentuh DB. Engine menjalankan parser → clustering → profil → kandidat → DP global → confidence/anomali → sesi. Orkestrasi run, penyimpanan, dan API ada di modul; halaman Vue baru membaca API tersebut.

**Tech Stack:** Go + chi + GORM/MySQL, Vue 3 + Vite, komponen UI yang sudah ada (`BaseCard`, `PageTabs`, `SelectInput`, `Pagination`).

**Spec:** `docs/superpowers/specs/2026-11-26-deteksi-kehadiran-design.md`

## Global Constraints

- Engine hanya membaca `att_raw_logs`; dilarang membaca `att_prepares`, `rosters`, `shifts`, atau `work_patterns`.
- Modul tidak menulis ke tabel HR mana pun; hanya ke `att_detect_*`.
- Semua tabel baru berprefix `att_detect_` dan dibuat dengan `CREATE TABLE IF NOT EXISTS`.
- `att_raw_logs.scan_type` diabaikan di v1 (seluruhnya NULL).
- Hasil harus deterministik: input dan konfigurasi sama → output sama.
- Permission: lihat = `view attendance logs`, jalankan = `edit attendances`, pembanding HR = `view attendances`.
- Cakupan karyawan = S15 (`scopedEmployeeIDs`): work base → keanggotaan periode → filter eksplisit.
- Engine test tidak butuh DB. Test yang butuh DB digerbangi `HRIS_ATT_IT=1` dan memakai `config.Load()` + `db.Open(cfg.DSN)`.
- Jangan mengklaim akurasi sebelum benchmark terhadap Rekap Hadir.

## Review Focus

- Tap berdekatan di sekitar `DuplicateWindow`/`ClusterWindow` tidak boleh menggandakan atau memecah sesi secara salah.
- Sesi yang melewati batas periode (IN di hari terakhir, OUT di hari pertama berikutnya) harus tetap berpasangan dan tersimpan dengan `work_date` tanggal IN.
- Tap tunggal di antara mode IN dan OUT harus `SINGLE_UNKNOWN`, bukan ditebak.
- Dua sesi deteksi pada satu tanggal vs satu pasangan HR harus memilih pasangan terbaik dan menandai sisanya `EXTRA_SESSION`.
- Periode tanpa profil (September) tidak boleh crash, tidak boleh membagi nol pada statistik melingkar, dan tidak boleh auto-accept di atas 0.84.

---

## File Structure

**Create**
- `internal/modules/detect/module.go` — Mount, handler, route, pemulihan run.
- `internal/modules/detect/store.go` — DDL, query run/sesi/profil/anomali, scope karyawan.
- `internal/modules/detect/runs.go` — mulai run, orkestrasi background, status.
- `internal/modules/detect/sessions.go` — API baca matriks dan detail.
- `internal/modules/detect/compare.go` — pembanding `att_prepares` dan fungsi murni `BuildComparison`.
- `internal/modules/detect/engine/types.go` — Tap, Cluster, Mode, Profile, Session, Evidence, Result.
- `internal/modules/detect/engine/config.go` — Config, Weights, DefaultConfig.
- `internal/modules/detect/engine/parser.go` — urut, duplikat.
- `internal/modules/detect/engine/cluster.go` — clustering.
- `internal/modules/detect/engine/profile.go` — circular mean/KDE, match, weight, build profile.
- `internal/modules/detect/engine/candidate.go` — kandidat pasangan + skor.
- `internal/modules/detect/engine/dp.go` — minimum-cost path + margin.
- `internal/modules/detect/engine/classify.go` — work date, tipe, single.
- `internal/modules/detect/engine/confidence.go` — confidence + alasan audit.
- `internal/modules/detect/engine/anomaly.go` — kode anomali.
- `internal/modules/detect/engine/detector.go` — orkestrasi per karyawan + bootstrap.
- `web/src/Pages/Admin/Attendance/Deteksi/Index.vue` — halaman.
- `web/src/Pages/Admin/Attendance/Deteksi/SessionMatrix.vue` — matriks karyawan × tanggal.
- `web/src/Pages/Admin/Attendance/Deteksi/SessionDetail.vue` — panel bukti.
- `web/src/Pages/Admin/Attendance/Deteksi/CompareTable.vue` — tab selisih HR.

**Modify**
- `internal/router/router.go` — `detect.Mount(r, d)`.
- `web/src/Layouts/Admin/Sidebar.vue` — menu Deteksi Kehadiran.
- `web/src/router/index.js` — route `attendance.deteksi` + permission map.
- `scripts/pages.json` — daftar halaman.

---

### Task 1: Skema tabel dan modul kosong

**Files:**
- Create: `internal/modules/detect/store.go`
- Create: `internal/modules/detect/module.go`
- Modify: `internal/router/router.go`
- Test: `internal/modules/detect/store_test.go`

**Interfaces:**
- Consumes: `core.Deps`, `auth.RequireAuth`.
- Produces: `NewStore(*gorm.DB) *Store`, `(*Store).EnsureSchema() error`, `(*Store).RecoverStaleRuns() error`, `detect.Mount(chi.Router, *core.Deps)`, `handler{deps, store, cfg}`.

- [ ] **Step 1: Write the failing schema test**

```go
func TestEnsureSchemaCreatesDetectTables(t *testing.T) {
    if os.Getenv("HRIS_ATT_IT") != "1" { t.Skip("set HRIS_ATT_IT=1") }
    cfg := config.Load()
    gdb, err := db.Open(cfg.DSN)
    if err != nil { t.Fatalf("db: %v", err) }
    if err := NewStore(gdb).EnsureSchema(); err != nil { t.Fatalf("ensure: %v", err) }
    for _, table := range []string{"att_detect_runs", "att_detect_sessions", "att_detect_profiles", "att_detect_anomalies"} {
        var n int64
        gdb.Raw(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?`, table).Scan(&n)
        if n != 1 { t.Fatalf("table %s missing", table) }
    }
}

func TestRecoverStaleRunsMarksFailed(t *testing.T) {
    if os.Getenv("HRIS_ATT_IT") != "1" { t.Skip("set HRIS_ATT_IT=1") }
    cfg := config.Load(); gdb, err := db.Open(cfg.DSN)
    if err != nil { t.Fatalf("db: %v", err) }
    s := NewStore(gdb); _ = s.EnsureSchema()
    uuid := "it-stale-" + randomUUID()
    gdb.Exec(`INSERT INTO att_detect_runs (uuid, work_base_id, pay_period_id, start_date, end_date, status)
        VALUES (?, 0, 0, '2026-01-01', '2026-01-31', 'running')`, uuid)
    t.Cleanup(func() { gdb.Exec(`DELETE FROM att_detect_runs WHERE uuid = ?`, uuid) })
    if err := s.RecoverStaleRuns(); err != nil { t.Fatalf("recover: %v", err) }
    var status string
    gdb.Raw(`SELECT status FROM att_detect_runs WHERE uuid = ?`, uuid).Scan(&status)
    if status != "failed" { t.Fatalf("status = %s, want failed", status) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && HRIS_ATT_IT=1 go test ./internal/modules/detect -run 'TestEnsureSchema|TestRecoverStaleRuns' -v`
Expected: FAIL — `undefined: NewStore`.

- [ ] **Step 3: Implement store and module skeleton**

Create the four tables exactly:

```sql
CREATE TABLE IF NOT EXISTS att_detect_runs (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  uuid CHAR(36) NOT NULL UNIQUE,
  work_base_id BIGINT UNSIGNED NOT NULL,
  pay_period_id BIGINT UNSIGNED NOT NULL,
  start_date DATE NOT NULL,
  end_date DATE NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'queued',
  phase VARCHAR(30) NOT NULL DEFAULT '',
  processed INT NOT NULL DEFAULT 0,
  total INT NOT NULL DEFAULT 0,
  message TEXT NULL,
  config_snapshot JSON NULL,
  input_watermark JSON NULL,
  data_warnings JSON NULL,
  summary JSON NULL,
  created_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  finished_at TIMESTAMP NULL,
  INDEX idx_detect_runs_scope (work_base_id, pay_period_id, status),
  INDEX idx_detect_runs_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS att_detect_sessions (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  uuid CHAR(36) NOT NULL UNIQUE,
  run_id BIGINT UNSIGNED NOT NULL,
  employee_id BIGINT UNSIGNED NOT NULL,
  employee_code VARCHAR(50) NOT NULL DEFAULT '',
  work_date DATE NOT NULL,
  seq INT NOT NULL DEFAULT 1,
  in_time DATETIME NULL,
  out_time DATETIME NULL,
  duration_seconds INT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL,
  type VARCHAR(20) NOT NULL,
  confidence DECIMAL(5,4) NOT NULL DEFAULT 0,
  needs_audit TINYINT(1) NOT NULL DEFAULT 0,
  audit_codes JSON NULL,
  evidence JSON NULL,
  in_log_ids JSON NULL,
  out_log_ids JSON NULL,
  tap_count INT NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_detect_session (run_id, employee_id, work_date, seq),
  INDEX idx_detect_sessions_date (run_id, work_date),
  INDEX idx_detect_sessions_emp (run_id, employee_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS att_detect_profiles (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  run_id BIGINT UNSIGNED NOT NULL,
  employee_id BIGINT UNSIGNED NOT NULL,
  computed_before DATE NOT NULL,
  in_modes JSON NULL,
  out_modes JSON NULL,
  duration_pattern JSON NULL,
  samples INT NOT NULL DEFAULT 0,
  from_population TINYINT(1) NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_detect_profile (run_id, employee_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS att_detect_anomalies (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  run_id BIGINT UNSIGNED NOT NULL,
  session_id BIGINT UNSIGNED NOT NULL,
  employee_id BIGINT UNSIGNED NOT NULL,
  work_date DATE NOT NULL,
  code VARCHAR(40) NOT NULL,
  severity VARCHAR(10) NOT NULL DEFAULT 'warning',
  message VARCHAR(255) NOT NULL DEFAULT '',
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_detect_anom_run (run_id, code),
  INDEX idx_detect_anom_session (session_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

`RecoverStaleRuns` runs `UPDATE att_detect_runs SET status='failed', message='proses terputus', finished_at=NOW() WHERE status IN ('queued','running')`.

Add a module-local `randomUUID()` helper in `store.go` (the attendance copy is package-private).

`module.go` defines the handler and Mount; Mount ensures schema, recovers stale runs, then opens an authenticated group with no routes yet. Add `detect.Mount(r, d)` to `internal/router/router.go` after `attendance.Mount(r, d)`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && HRIS_ATT_IT=1 go test ./internal/modules/detect -run 'TestEnsureSchema|TestRecoverStaleRuns' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/store.go internal/modules/detect/module.go internal/modules/detect/store_test.go internal/router/router.go
git commit -m "feat: skema dan kerangka modul deteksi kehadiran"
```

---

### Task 2: Tipe engine dan konfigurasi

**Files:**
- Create: `internal/modules/detect/engine/types.go`
- Create: `internal/modules/detect/engine/config.go`
- Test: `internal/modules/detect/engine/config_test.go`

**Interfaces:**
- Produces: all public types below; `DefaultConfig() Config`.

- [ ] **Step 1: Write the failing config test**

```go
func TestDefaultConfig(t *testing.T) {
    c := DefaultConfig()
    if c.DuplicateWindow != 2*time.Minute { t.Fatalf("duplicate %v", c.DuplicateWindow) }
    if c.ClusterWindow != 10*time.Minute { t.Fatalf("cluster %v", c.ClusterWindow) }
    if c.MinSessionDuration != 2*time.Hour || c.MaxSessionDuration != 18*time.Hour { t.Fatal("duration bounds") }
    if c.BufferDays != 1 || c.HistoryWindowDays != 90 { t.Fatal("windows") }
    if c.MaxProfileWeight != 0.80 || c.PopulationPriorWeight != 0.25 { t.Fatal("profile weights") }
    if c.AutoAcceptThreshold != 0.85 || c.AuditThreshold != 0.65 || c.NoProfileConfidenceCap != 0.84 { t.Fatal("thresholds") }
    if c.UnmatchedPenalty != 1.5 { t.Fatalf("unmatched %v", c.UnmatchedPenalty) }
    if c.CompareToleranceMinutes != 5 { t.Fatalf("compare %d", c.CompareToleranceMinutes) }
    sum := c.Weights.In + c.Weights.Out + c.Weights.Duration + c.Weights.Behavior + c.Weights.Sequence + c.Weights.Quality
    if math.Abs(sum-1.0) > 1e-9 { t.Fatalf("weights sum %v", sum) }
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run TestDefaultConfig -v`
Expected: FAIL — `undefined: DefaultConfig`.

- [ ] **Step 3: Implement types and config**

Define exactly:

```go
type RawTap struct { LogID, EmpID int64; EmpCode string; ScanAt time.Time }
type Tap struct { LogID, EmpID int64; ScanAt time.Time; Duplicates int }
type Cluster struct { FirstTS, LastTS time.Time; Count int; LogIDs []int64 }
type Mode struct { CenterMinutes, SpreadMinutes float64; Samples int }

type Profile struct {
    EmpID int64
    InModes, OutModes []Mode
    DurationMedian, DurationStdDev float64
    DurationSamples, Samples int
    FromPopulation bool
    ComputedBefore time.Time
}

type SessionStatus string
const (
    StatusNormalPair SessionStatus = "NORMAL_PAIR"
    StatusSingleIn SessionStatus = "SINGLE_IN"
    StatusSingleOut SessionStatus = "SINGLE_OUT"
    StatusSingleUnknown SessionStatus = "SINGLE_UNKNOWN"
)

type SessionType string
const (
    TypeMorning SessionType = "MORNING"
    TypeOvernight SessionType = "OVERNIGHT"
    TypeIrregular SessionType = "IRREGULAR"
    TypeUnknown SessionType = "UNKNOWN"
)

type Evidence struct {
    InMatch, OutMatch, Duration, Behavior, Sequence, DataQuality float64
    Coverage, Margin, Geometry float64
}

type Session struct {
    EmpID int64; EmpCode string
    WorkDate time.Time
    Seq int
    InTime, OutTime *time.Time
    Duration time.Duration
    Status SessionStatus
    Type SessionType
    Confidence float64
    NeedsAudit bool
    AuditCodes []string
    Evidence Evidence
    InLogIDs, OutLogIDs []int64
    TapCount int
}

type EmployeeTaps struct { EmpID int64; EmpCode string; Taps []RawTap }
type Result struct { EmpID int64; EmpCode string; Sessions []Session; Clusters, BufferDropped int; NoProfile bool }
type PeriodInput struct { PeriodStart, PeriodEnd time.Time; Employees []EmployeeTaps; Profiles map[int64]Profile }
```

`Config` fields exactly as tested plus `Weights{In:0.20, Out:0.20, Duration:0.20, Behavior:0.15, Sequence:0.15, Quality:0.10}`, `ProfileHalfLifeDays:90`, `BootstrapMinGeometryScore:0.85`, `BootstrapMinMargin:0.25`, `SingleModeMaxDistanceMinutes:90`, `SingleAmbiguityGapMinutes:30`, `ProfileMatchToleranceMinutes:120`.

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run TestDefaultConfig -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/types.go internal/modules/detect/engine/config.go internal/modules/detect/engine/config_test.go
git commit -m "feat: tipe dan konfigurasi engine deteksi"
```

---

### Task 3: Parser dan duplikat

**Files:**
- Create: `internal/modules/detect/engine/parser.go`
- Test: `internal/modules/detect/engine/parser_test.go`

**Interfaces:**
- Consumes: `RawTap`, `Tap`.
- Produces: `Parse(raw []RawTap, window time.Duration) (taps []Tap, duplicates int)`.

- [ ] **Step 1: Write the failing tests**

```go
func TestParseSortsAndFoldsDuplicates(t *testing.T) {
    base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    raw := []RawTap{
        {LogID: 3, EmpID: 1, ScanAt: base.Add(5 * time.Minute)},
        {LogID: 1, EmpID: 1, ScanAt: base},
        {LogID: 2, EmpID: 1, ScanAt: base.Add(90 * time.Second)},
    }
    taps, dups := Parse(raw, 2*time.Minute)
    if len(taps) != 2 { t.Fatalf("taps = %d, want 2", len(taps)) }
    if taps[0].LogID != 1 || taps[0].Duplicates != 1 { t.Fatalf("first = %+v", taps[0]) }
    if dups != 1 { t.Fatalf("dups = %d", dups) }
}

func TestParseKeepsDifferentEmployeesAndGaps(t *testing.T) {
    base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    raw := []RawTap{
        {LogID: 1, EmpID: 1, ScanAt: base},
        {LogID: 2, EmpID: 2, ScanAt: base},
        {LogID: 3, EmpID: 1, ScanAt: base.Add(5 * time.Minute)},
    }
    taps, _ := Parse(raw, 2*time.Minute)
    if len(taps) != 3 { t.Fatalf("taps = %d, want 3", len(taps)) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run TestParse -v`
Expected: FAIL — `undefined: Parse`.

- [ ] **Step 3: Implement `Parse`**

Sort by `ScanAt` then `LogID`. For each employee, fold a tap into the previous one when `ScanAt.Sub(prev.ScanAt) < window`; keep the earliest `LogID` and increment `Duplicates`. `duplicates` is the total folded.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run TestParse -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/parser.go internal/modules/detect/engine/parser_test.go
git commit -m "feat: parser tap dan penggabungan duplikat"
```

---

### Task 4: Clustering

**Files:**
- Create: `internal/modules/detect/engine/cluster.go`
- Test: `internal/modules/detect/engine/cluster_test.go`

**Interfaces:**
- Consumes: `Tap`, `Cluster`.
- Produces: `ClusterTaps(taps []Tap, window time.Duration) []Cluster`.

- [ ] **Step 1: Write the failing tests**

```go
func TestClusterTapsMergesWithinWindow(t *testing.T) {
    base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    taps := []Tap{
        {LogID: 1, EmpID: 1, ScanAt: base},
        {LogID: 2, EmpID: 1, ScanAt: base.Add(4 * time.Minute)},
        {LogID: 3, EmpID: 1, ScanAt: base.Add(9 * time.Minute)},
    }
    cs := ClusterTaps(taps, 10*time.Minute)
    if len(cs) != 1 { t.Fatalf("clusters = %d", len(cs)) }
    if cs[0].Count != 3 || len(cs[0].LogIDs) != 3 { t.Fatalf("cluster = %+v", cs[0]) }
    if !cs[0].FirstTS.Equal(base) || !cs[0].LastTS.Equal(base.Add(9*time.Minute)) { t.Fatalf("range = %+v", cs[0]) }
}

func TestClusterTapsSplitsAfterGap(t *testing.T) {
    base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    taps := []Tap{{LogID: 1, EmpID: 1, ScanAt: base}, {LogID: 2, EmpID: 1, ScanAt: base.Add(11 * time.Minute)}}
    if got := len(ClusterTaps(taps, 10*time.Minute)); got != 2 { t.Fatalf("clusters = %d, want 2", got) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run TestClusterTaps -v`
Expected: FAIL — `undefined: ClusterTaps`.

- [ ] **Step 3: Implement `ClusterTaps`**

Group consecutive taps of the same employee where `tap.ScanAt.Sub(current.LastTS) < window`. `Count` includes duplicates (`1 + t.Duplicates`). Split when employee changes or the gap is ≥ window.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run TestClusterTaps -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/cluster.go internal/modules/detect/engine/cluster_test.go
git commit -m "feat: clustering tap menjadi aktivitas"
```

---

### Task 5: Profil perilaku (circular KDE, match, bobot)

**Files:**
- Create: `internal/modules/detect/engine/profile.go`
- Test: `internal/modules/detect/engine/profile_test.go`

**Interfaces:**
- Consumes: `Session`, `Mode`, `Profile`, `Config`.
- Produces: `WeightedMinute{Minutes, Weight float64}`, `CircularMean([]WeightedMinute) (float64, float64)`, `CircularDistance(a, b float64) float64`, `CircularKDE([]WeightedMinute, bandwidthMinutes, mergeMinutes float64) []Mode`, `MatchScore([]Mode, minutes, toleranceMinutes float64) float64`, `ProfileWeight(Profile, Config) float64`, `BuildProfile(empID int64, samples []Session, before time.Time, cfg Config) Profile`, `BuildPopulationProfile(samples []Session, before time.Time, cfg Config) Profile`.

- [ ] **Step 1: Write the failing tests**

```go
func TestCircularDistanceWrapsMidnight(t *testing.T) {
    if got := CircularDistance(23*60+50, 10); math.Abs(got-20) > 1e-9 { t.Fatalf("distance = %v, want 20", got) }
}

func TestCircularKDEBuildsTwoModes(t *testing.T) {
    var samples []WeightedMinute
    for i := 0; i < 10; i++ { samples = append(samples, WeightedMinute{Minutes: 480, Weight: 1}) }
    for i := 0; i < 10; i++ { samples = append(samples, WeightedMinute{Minutes: 1320, Weight: 1}) }
    modes := CircularKDE(samples, 60, 120)
    if len(modes) != 2 { t.Fatalf("modes = %d, want 2: %+v", len(modes), modes) }
}

func TestProfileWeight(t *testing.T) {
    cfg := DefaultConfig()
    if got := ProfileWeight(Profile{}, cfg); got != 0 { t.Fatalf("n=0 -> %v", got) }
    if got := ProfileWeight(Profile{Samples: 10}, cfg); math.Abs(got-10.0/18.0) > 1e-9 { t.Fatalf("n=10 -> %v", got) }
    if got := ProfileWeight(Profile{Samples: 1000}, cfg); got != 0.80 { t.Fatalf("cap -> %v", got) }
    if got := ProfileWeight(Profile{Samples: 50, FromPopulation: true}, cfg); got != 0.25 { t.Fatalf("population -> %v", got) }
}

func TestBuildProfileFromSessions(t *testing.T) {
    cfg := DefaultConfig()
    in := time.Date(2026, 9, 1, 8, 0, 0, 0, time.Local)
    out := time.Date(2026, 9, 1, 17, 0, 0, 0, time.Local)
    var sessions []Session
    for d := 0; d < 10; d++ {
        sessions = append(sessions, Session{WorkDate: in.AddDate(0, 0, d), InTime: ptr(in.AddDate(0, 0, d)), OutTime: ptr(out.AddDate(0, 0, d)), Status: StatusNormalPair})
    }
    p := BuildProfile(7, sessions, time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local), cfg)
    if p.Samples != 10 || len(p.InModes) != 1 { t.Fatalf("profile = %+v", p) }
    if math.Abs(p.InModes[0].CenterMinutes-480) > 1 { t.Fatalf("in center = %v", p.InModes[0].CenterMinutes) }
    if math.Abs(p.DurationMedian-540) > 1 { t.Fatalf("duration = %v", p.DurationMedian) }
}

func TestBuildPopulationProfileUsesAllEmployees(t *testing.T) {
    cfg := DefaultConfig()
    before := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
    in := time.Date(2026, 9, 10, 8, 0, 0, 0, time.Local)
    out := time.Date(2026, 9, 10, 17, 0, 0, 0, time.Local)
    var samples []Session
    for emp := int64(1); emp <= 3; emp++ {
        samples = append(samples, Session{EmpID: emp, WorkDate: time.Date(2026, 9, 10, 0, 0, 0, 0, time.Local), InTime: &in, OutTime: &out, Status: StatusNormalPair})
    }
    p := BuildPopulationProfile(samples, before, cfg)
    if !p.FromPopulation || p.Samples != 3 { t.Fatalf("population = %+v", p) }
}

func TestBuildProfileExcludesSamplesAtOrAfterCutoff(t *testing.T) {
    cfg := DefaultConfig()
    before := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
    inPrev := time.Date(2026, 9, 30, 22, 0, 0, 0, time.Local)
    outAfter := time.Date(2026, 10, 1, 6, 0, 0, 0, time.Local)
    inNow := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    outNow := time.Date(2026, 10, 1, 17, 0, 0, 0, time.Local)
    samples := []Session{
        {WorkDate: time.Date(2026, 9, 30, 0, 0, 0, 0, time.Local), InTime: &inPrev, OutTime: &outAfter, Status: StatusNormalPair},
        {WorkDate: time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local), InTime: &inNow, OutTime: &outNow, Status: StatusNormalPair},
    }
    if p := BuildProfile(7, samples, before, cfg); p.Samples != 0 { t.Fatalf("samples = %d, want 0", p.Samples) }
}

func ptr(t time.Time) *time.Time { return &t }
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestCircular|TestProfileWeight|TestBuild' -v`
Expected: FAIL — undefined symbols.

- [ ] **Step 3: Implement profile functions**

- `CircularDistance`: `d := math.Abs(a-b); if d > 720 { d = 1440-d }`.
- `CircularMean`: convert minutes to radians, sum weighted sin/cos, `mean = atan2`, normalize to `[0,1440)`; `resultant = hypot(sumSin, sumCos)/sumWeight`; no samples → `(0,0)`.
- `CircularKDE`: evaluate a Gaussian kernel (bandwidth in minutes) on the circle at 10-minute grid points, sum weights, then pick local maxima; merge modes closer than `mergeMinutes` keeping the higher density; set `SpreadMinutes` from the weighted circular variance around the center and `Samples` from the contributing weight count. Deterministic: iterate grid ascending.
- `MatchScore`: 1 at distance 0, linear down to 0 at `toleranceMinutes`, 0 if no mode is within tolerance.
- `ProfileWeight`: 0 for `Samples==0`; 0.25 for `FromPopulation`; else `min(n/(n+8), MaxProfileWeight)`.
- `BuildProfile`: take `NORMAL_PAIR` sessions with both times and `OutTime.Before(before)` (a session that ends after the cutoff is excluded even if it started before); weight each by `math.Pow(0.5, days/halfLife)`; IN minutes from `InTime`, OUT from `OutTime`; build modes with bandwidth 60 and merge 120; duration median and stddev in minutes.
- `BuildPopulationProfile`: same but `FromPopulation=true`, `EmpID=0`, and do not filter by employee.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestCircular|TestProfileWeight|TestBuild' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/profile.go internal/modules/detect/engine/profile_test.go
git commit -m "feat: profil perilaku circular dan bobot sampel"
```

---

### Task 6: Kandidat pasangan dan skor

**Files:**
- Create: `internal/modules/detect/engine/candidate.go`
- Test: `internal/modules/detect/engine/candidate_test.go`

**Interfaces:**
- Consumes: `Cluster`, `Profile`, `Config`, `Evidence`.
- Produces: `PairCandidate{Start, End int; Cost, Score float64; Evidence Evidence}`, `GenerateCandidates(clusters []Cluster, profile Profile, cfg Config) map[int][]PairCandidate`, `GeometryScore(Evidence) float64`.

- [ ] **Step 1: Write the failing tests**

```go
func TestGenerateCandidatesOnlyConsecutiveAndWithinBounds(t *testing.T) {
    cfg := DefaultConfig()
    base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    clusters := []Cluster{
        {FirstTS: base, LastTS: base},
        {FirstTS: base.Add(9 * time.Hour), LastTS: base.Add(9 * time.Hour)},
        {FirstTS: base.Add(29 * time.Hour), LastTS: base.Add(29 * time.Hour)},
    }
    got := GenerateCandidates(clusters, Profile{}, cfg)
    if len(got[0]) != 1 || got[0][0].End != 1 { t.Fatalf("candidate 0-1 = %+v", got[0]) }
    if len(got[1]) != 0 { t.Fatalf("29h pair must be omitted: %+v", got[1]) }
}

func TestProfileMatchLowersCost(t *testing.T) {
    cfg := DefaultConfig()
    base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    clusters := []Cluster{{FirstTS: base, LastTS: base}, {FirstTS: base.Add(9 * time.Hour), LastTS: base.Add(9 * time.Hour)}}
    empty := GenerateCandidates(clusters, Profile{}, cfg)[0][0]
    prof := Profile{Samples: 30, InModes: []Mode{{CenterMinutes: 480}}, OutModes: []Mode{{CenterMinutes: 1020}}, DurationMedian: 540}
    matched := GenerateCandidates(clusters, prof, cfg)[0][0]
    if matched.Cost >= empty.Cost { t.Fatalf("matched %v >= empty %v", matched.Cost, empty.Cost) }
    if math.Abs(empty.Evidence.Coverage-0.45) > 1e-9 { t.Fatalf("empty coverage = %v", empty.Evidence.Coverage) }
}

func TestCandidateGeometryScore(t *testing.T) {
    cfg := DefaultConfig()
    base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    clusters := []Cluster{{FirstTS: base, LastTS: base}, {FirstTS: base.Add(8 * time.Hour), LastTS: base.Add(8 * time.Hour)}}
    c := GenerateCandidates(clusters, Profile{}, cfg)[0][0]
    if c.Evidence.Geometry < 0.85 { t.Fatalf("geometry = %v", c.Evidence.Geometry) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestGenerateCandidates|TestProfileMatch|TestCandidateGeometry' -v`
Expected: FAIL — undefined `GenerateCandidates`.

- [ ] **Step 3: Implement candidate scoring**

For each consecutive pair `(i, i+1)`:
- duration = `End.LastTS.Sub(Start.FirstTS)`; skip if outside `[MinSessionDuration, MaxSessionDuration]`.
- `w := ProfileWeight(profile, cfg)`.
- Component scores: `InMatch` = `MatchScore(profile.InModes, minuteOfDay(Start.FirstTS), cfg.ProfileMatchToleranceMinutes)`; `OutMatch` likewise on `End.LastTS`; `Behavior` = average of the two; `Duration` = 1 when duration equals the profile median (or 8h when no profile), falling linearly to 0 at 4h difference; `Sequence` = 1 for consecutive clusters; `DataQuality = clamp(1 − 0.25×max(0, Count−1), 0, 1)` where `Count` includes folded duplicates (so 0 or 1 taps scores 1).
- Weight scaling: profile components (`InMatch`, `OutMatch`, `Behavior`) × `w`; geometry components (`Duration`, `Sequence`, `DataQuality`) × `(1−w)`; renormalize to 1. `Coverage = 0.55*w + 0.45`.
- `Cost = Σ normalizedWeight × (1−score)`; `Score = 1−Cost`.
- `Geometry` = weighted score using only `Duration`, `Sequence`, `DataQuality` at full weight.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestGenerateCandidates|TestProfileMatch|TestCandidateGeometry' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/candidate.go internal/modules/detect/engine/candidate_test.go
git commit -m "feat: kandidat pasangan dan skor komponen"
```

---

### Task 7: DP global dan margin

**Files:**
- Create: `internal/modules/detect/engine/dp.go`
- Test: `internal/modules/detect/engine/dp_test.go`

**Interfaces:**
- Consumes: `Cluster`, `PairCandidate`, `Config`.
- Produces: `StepKind` (`StepNone`, `StepSingle`, `StepPair`), `Step{Kind, Cluster int; Pair PairCandidate}`, `Plan{Steps []Step; Cost, SecondCost, Margin float64}`, `Optimize(clusters []Cluster, candidates map[int][]PairCandidate, cfg Config) Plan`.

- [ ] **Step 1: Write the failing tests**

```go
func TestOptimizeDoubleShiftBecomesTwoPairs(t *testing.T) {
    cfg := DefaultConfig()
    base := time.Date(2026, 10, 1, 7, 0, 0, 0, time.Local)
    clusters := []Cluster{
        {FirstTS: base, LastTS: base},
        {FirstTS: base.Add(8 * time.Hour), LastTS: base.Add(8 * time.Hour)},
        {FirstTS: base.Add(16 * time.Hour), LastTS: base.Add(16 * time.Hour)},
        {FirstTS: base.Add(24 * time.Hour), LastTS: base.Add(24 * time.Hour)},
    }
    cands := GenerateCandidates(clusters, Profile{}, cfg)
    plan := Optimize(clusters, cands, cfg)
    if len(plan.Steps) != 2 { t.Fatalf("steps = %d, want 2: %+v", len(plan.Steps), plan.Steps) }
    for _, s := range plan.Steps { if s.Kind != StepPair { t.Fatalf("step = %+v", s) } }
}

func TestOptimizeLeavesOddClusterSingle(t *testing.T) {
    cfg := DefaultConfig()
    base := time.Date(2026, 10, 1, 23, 0, 0, 0, time.Local)
    clusters := []Cluster{
        {FirstTS: base, LastTS: base},
        {FirstTS: base.Add(8 * time.Hour), LastTS: base.Add(8 * time.Hour)},
        {FirstTS: base.Add(16 * time.Hour), LastTS: base.Add(16 * time.Hour)},
    }
    plan := Optimize(clusters, GenerateCandidates(clusters, Profile{}, cfg), cfg)
    pairs, singles := 0, 0
    for _, s := range plan.Steps { if s.Kind == StepPair { pairs++ } else if s.Kind == StepSingle { singles++ } }
    if pairs != 1 || singles != 1 { t.Fatalf("pairs=%d singles=%d steps=%+v", pairs, singles, plan.Steps) }
}

func TestOptimizeReportsMargin(t *testing.T) {
    cfg := DefaultConfig()
    base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    clusters := []Cluster{{FirstTS: base, LastTS: base}, {FirstTS: base.Add(8 * time.Hour), LastTS: base.Add(8 * time.Hour)}}
    plan := Optimize(clusters, GenerateCandidates(clusters, Profile{}, cfg), cfg)
    if plan.Margin <= 0 { t.Fatalf("margin = %v", plan.Margin) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run TestOptimize -v`
Expected: FAIL — `undefined: Optimize`.

- [ ] **Step 3: Implement `Optimize`**

`dp[i]` = minimum cost covering the first `i` clusters. Transitions: single `dp[i]+cfg.UnmatchedPenalty` → `i+1`; pair `dp[i]+candidate.Cost` → `i+2` for each candidate whose `End == i+1`. Store the chosen decision per index. Backtrack from `n`.

Second-best: for each index and each of the two last-step kinds, keep the two smallest distinct-predecessor costs; `SecondCost` is the best completed path that differs from the chosen backtrack at any decision. `Margin = (SecondCost − Cost) / max(Cost, 0.1)`, clamped to [0,1]; when no alternative exists set `Margin = 1`.

Tie-breaking is fixed: iterate `i` ascending and update a cell only when the new cost is **strictly** lower, so equal-cost paths keep the earlier decision. This is what makes the "overnight plus single" scenario deterministic.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run TestOptimize -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/dp.go internal/modules/detect/engine/dp_test.go
git commit -m "feat: optimasi DP dan margin jalur alternatif"
```

---

### Task 8: Klasifikasi work date, tipe, dan tap tunggal

**Files:**
- Create: `internal/modules/detect/engine/classify.go`
- Test: `internal/modules/detect/engine/classify_test.go`

**Interfaces:**
- Consumes: `SessionStatus`, `SessionType`, `Profile`, `Config`.
- Produces: `WorkDate(status SessionStatus, in, out *time.Time) time.Time`, `SessionTypeOf(in, out *time.Time, workDate time.Time) SessionType`, `ClassifySingle(at time.Time, profile Profile, cfg Config) (SessionStatus, []string)`.

- [ ] **Step 1: Write the failing tests**

```go
func TestWorkDateRules(t *testing.T) {
    d1 := time.Date(2026, 10, 1, 22, 0, 0, 0, time.Local)
    d2 := time.Date(2026, 10, 2, 6, 0, 0, 0, time.Local)
    if got := WorkDate(StatusNormalPair, &d1, &d2); !got.Equal(dateOnly(d1)) { t.Fatalf("pair = %v", got) }
    if got := WorkDate(StatusSingleOut, nil, &d2); !got.Equal(dateOnly(d2)) { t.Fatalf("single out = %v", got) }
}

func TestSessionTypeOf(t *testing.T) {
    d1 := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    d2 := time.Date(2026, 10, 1, 17, 0, 0, 0, time.Local)
    if got := SessionTypeOf(&d1, &d2, dateOnly(d1)); got != TypeMorning { t.Fatalf("morning = %s", got) }
    n1 := time.Date(2026, 10, 1, 22, 0, 0, 0, time.Local)
    n2 := time.Date(2026, 10, 2, 6, 0, 0, 0, time.Local)
    if got := SessionTypeOf(&n1, &n2, dateOnly(n1)); got != TypeOvernight { t.Fatalf("overnight = %s", got) }
}

func TestClassifySingle(t *testing.T) {
    cfg := DefaultConfig()
    p := Profile{Samples: 20, InModes: []Mode{{CenterMinutes: 480}}, OutModes: []Mode{{CenterMinutes: 1020}}}
    at := func(h, m int) time.Time { return time.Date(2026, 10, 1, h, m, 0, 0, time.Local) }
    if s, _ := ClassifySingle(at(8, 10), p, cfg); s != StatusSingleIn { t.Fatalf("08:10 = %s", s) }
    if s, _ := ClassifySingle(at(17, 5), p, cfg); s != StatusSingleOut { t.Fatalf("17:05 = %s", s) }
    s, codes := ClassifySingle(at(12, 30), p, cfg)
    if s != StatusSingleUnknown || !contains(codes, "AMBIGUOUS_ROLE") { t.Fatalf("12:30 = %s %v", s, codes) }
    s, codes = ClassifySingle(at(8, 10), Profile{}, cfg)
    if s != StatusSingleUnknown || !contains(codes, "LOW_HISTORY") { t.Fatalf("no profile = %s %v", s, codes) }
}
```

Add shared test helpers `dateOnly(t time.Time) time.Time` and `contains(list []string, want string) bool` in `classify_test.go`; later test files reuse them because they are in the same package.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestWorkDate|TestSessionType|TestClassifySingle' -v`
Expected: FAIL — undefined symbols.

- [ ] **Step 3: Implement classification**

- `WorkDate`: pair → IN date; single IN → IN date; single OUT → OUT date; unknown → whichever non-nil (IN first).
- `SessionTypeOf`: overnight when `out` date > `workDate` or `out` clock < `in` clock; morning when IN hour < 12; irregular otherwise; unknown when either time missing.
- `ClassifySingle`: no profile/population samples → `SINGLE_UNKNOWN, ["LOW_HISTORY"]`. Compute distance to nearest IN and OUT mode. Pick IN/OUT when distance ≤ `max(SingleModeMaxDistanceMinutes, 2×spread)` and the other distance exceeds it by ≥ `SingleAmbiguityGapMinutes`; otherwise `SINGLE_UNKNOWN, ["AMBIGUOUS_ROLE"]`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestWorkDate|TestSessionType|TestClassifySingle' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/classify.go internal/modules/detect/engine/classify_test.go
git commit -m "feat: klasifikasi work date, tipe sesi, dan tap tunggal"
```

---

### Task 9: Confidence dan anomali

**Files:**
- Create: `internal/modules/detect/engine/confidence.go`
- Create: `internal/modules/detect/engine/anomaly.go`
- Test: `internal/modules/detect/engine/confidence_test.go`
- Test: `internal/modules/detect/engine/anomaly_test.go`

**Interfaces:**
- Consumes: `Evidence`, `Session`, `Profile`, `Config`.
- Produces: `Confidence(ev Evidence, hasProfile bool, cfg Config) (float64, []string)`, `Anomalies(s Session, profile Profile, cfg Config) []string`.

- [ ] **Step 1: Write the failing tests**

```go
func TestConfidenceCapsWithoutProfile(t *testing.T) {
    cfg := DefaultConfig()
    ev := Evidence{InMatch: 1, OutMatch: 1, Duration: 1, Sequence: 1, DataQuality: 1, Coverage: 1, Margin: 1}
    conf, _ := Confidence(ev, false, cfg)
    if conf != 0.84 { t.Fatalf("no-profile conf = %v, want cap 0.84", conf) }
}

func TestConfidenceDropsWhenMarginLow(t *testing.T) {
    cfg := DefaultConfig()
    high := Evidence{InMatch: 1, OutMatch: 1, Duration: 1, Behavior: 1, Sequence: 1, DataQuality: 1, Coverage: 0.89, Margin: 0.9}
    low := high; low.Margin = 0.02
    a, _ := Confidence(high, true, cfg)
    b, _ := Confidence(low, true, cfg)
    if b >= a { t.Fatalf("low margin %v >= high %v", b, a) }
}

func TestAnomaliesMissingAndDuration(t *testing.T) {
    cfg := DefaultConfig()
    in := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
    s := Session{InTime: &in, Duration: 20 * time.Hour}
    codes := Anomalies(s, Profile{Samples: 10}, cfg)
    if !contains(codes, "MISSING_OUT") || !contains(codes, "UNUSUAL_DURATION") { t.Fatalf("codes = %v", codes) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestConfidence|TestAnomalies' -v`
Expected: FAIL — undefined symbols.

- [ ] **Step 3: Implement confidence and anomalies**

- `Confidence`: base = weighted sum of available component scores; `coverageFactor = 0.6 + 0.4*ev.Coverage`; `marginFactor = 0.5 + 0.5*min(ev.Margin,1)`; `conf = base*coverageFactor*marginFactor`. If `!hasProfile`, cap at `NoProfileConfidenceCap`. Codes: `AMBIGUOUS_SEQUENCE` when `ev.Margin < 0.15`; `NO_PROFILE` when `!hasProfile`; `LOW_HISTORY` when `ev.Coverage < 0.46`. `NeedsAudit` is decided by the caller using `AuditThreshold`.
- `Anomalies`: add `MISSING_IN`/`MISSING_OUT`; `UNUSUAL_DURATION` when duration outside bounds or > 3σ from profile median; `UNUSUAL_IN_TIME`/`UNUSUAL_OUT_TIME` when profile exists and `MatchScore` is 0; `LOW_HISTORY` when `profile.Samples == 0`; `NO_PROFILE` when `profile.Samples == 0 && !profile.FromPopulation`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestConfidence|TestAnomalies' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/confidence.go internal/modules/detect/engine/anomaly.go internal/modules/detect/engine/*_test.go
git commit -m "feat: confidence dan kode anomali"
```

---

### Task 10: Detector per karyawan dan bootstrap

**Files:**
- Create: `internal/modules/detect/engine/detector.go`
- Test: `internal/modules/detect/engine/detector_test.go`

**Interfaces:**
- Consumes: `Parse`, `ClusterTaps`, `GenerateCandidates`, `Optimize`, `WorkDate`, `SessionTypeOf`, `ClassifySingle`, `Confidence`, `Anomalies`, `BuildProfile`, `BuildPopulationProfile`.
- Produces: `New(Config) *Detector`, `(*Detector).BootstrapSamples(EmployeeTaps, before time.Time) []Session`, `(*Detector).BootstrapProfile(EmployeeTaps, before time.Time) (Profile, bool)`, `(*Detector).DetectEmployee(EmployeeTaps, Profile, periodStart, periodEnd time.Time) Result`, `(*Detector).Detect(PeriodInput) []Result`.

- [ ] **Step 1: Write the failing tests**

```go
func TestDetectEmployeeScenarios(t *testing.T) {
    d := New(DefaultConfig())
    day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
    at := func(h, m int, addDays int) time.Time { return day.AddDate(0, 0, addDays).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute) }
    cases := []struct {
        name string; taps []RawTap; wantStatus []SessionStatus
    }{
        {"normal", taps(at(8, 0, 0), at(17, 0, 0)), []SessionStatus{StatusNormalPair}},
        {"overnight", taps(at(22, 0, 0), at(6, 0, 1)), []SessionStatus{StatusNormalPair}},
        {"double", taps(at(7, 0, 0), at(15, 0, 0), at(23, 0, 0), at(7, 0, 1)), []SessionStatus{StatusNormalPair, StatusNormalPair}},
        {"early", taps(at(6, 0, 0), at(14, 0, 0)), []SessionStatus{StatusNormalPair}},
        {"late", taps(at(9, 0, 0), at(18, 0, 0)), []SessionStatus{StatusNormalPair}},
        {"overnight plus single", taps(at(23, 0, 0), at(7, 0, 1), at(15, 0, 2)), []SessionStatus{StatusNormalPair, StatusSingleUnknown}},
        {"single in", taps(at(8, 0, 0)), []SessionStatus{StatusSingleUnknown}},
        {"single out", taps(at(17, 0, 0)), []SessionStatus{StatusSingleUnknown}},
    }
    for _, c := range cases {
        t.Run(c.name, func(t *testing.T) {
            got := d.DetectEmployee(EmployeeTaps{EmpID: 1, EmpCode: "E1", Taps: c.taps}, Profile{}, day, day.AddDate(0, 0, 2))
            if len(got.Sessions) != len(c.wantStatus) { t.Fatalf("sessions = %+v", got.Sessions) }
            for i := range c.wantStatus { if got.Sessions[i].Status != c.wantStatus[i] { t.Fatalf("session %d = %s", i, got.Sessions[i].Status) } }
        })
    }
}

func TestDetectEmployeeIsDeterministic(t *testing.T) {
    d := New(DefaultConfig()); day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
    emp := EmployeeTaps{EmpID: 1, EmpCode: "E1", Taps: taps(day.Add(8*time.Hour), day.Add(17*time.Hour))}
    a := d.DetectEmployee(emp, Profile{}, day, day.AddDate(0, 0, 1))
    b := d.DetectEmployee(emp, Profile{}, day, day.AddDate(0, 0, 1))
    if !reflect.DeepEqual(a, b) { t.Fatalf("not deterministic") }
}

func TestDetectEmployeeDropsBufferSessions(t *testing.T) {
    d := New(DefaultConfig())
    day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
    emp := EmployeeTaps{EmpID: 1, EmpCode: "E1", Taps: taps(day.AddDate(0, 0, 1).Add(8*time.Hour), day.AddDate(0, 0, 1).Add(17*time.Hour))}
    got := d.DetectEmployee(emp, Profile{}, day, day)
    if len(got.Sessions) != 0 || got.BufferDropped != 1 { t.Fatalf("sessions=%d buffer=%d", len(got.Sessions), got.BufferDropped) }
}

func TestBootstrapProfileFromHistory(t *testing.T) {
    d := New(DefaultConfig())
    start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local)
    var raw []RawTap
    for i := 0; i < 10; i++ {
        day := start.AddDate(0, 0, i)
        raw = append(raw, RawTap{LogID: int64(i*2 + 1), EmpID: 1, ScanAt: day.Add(8 * time.Hour)}, RawTap{LogID: int64(i*2 + 2), EmpID: 1, ScanAt: day.Add(17 * time.Hour)})
    }
    p, ok := d.BootstrapProfile(EmployeeTaps{EmpID: 1, EmpCode: "E1", Taps: raw}, time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local))
    if !ok || p.Samples != 10 { t.Fatalf("ok=%v profile=%+v", ok, p) }
}
```

Add a `taps(times ...time.Time) []RawTap` helper in `detector_test.go` that assigns incrementing `LogID` values and `EmpID: 1`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestDetectEmployee|TestBootstrap' -v`
Expected: FAIL — `undefined: New`.

- [ ] **Step 3: Implement the detector**

`DetectEmployee`: `Parse` → `ClusterTaps` → `GenerateCandidates` → `Optimize` → build sessions. `periodStart` and `periodEnd` are compared **date-only and inclusively** (`workDate >= start && workDate <= end`), so passing `day` and `day+1` covers two calendar dates. For each `StepPair`, create `NORMAL_PAIR` with IN = cluster start `FirstTS`, OUT = cluster end `LastTS`, duration, evidence from the candidate, confidence via `Confidence(ev, profileHasHistory)`, anomalies, status/type via classification helpers. For each `StepSingle`, call `ClassifySingle` using the cluster's `FirstTS`; set the corresponding time; confidence from an evidence with `Coverage=0.45`, `Margin=plan.Margin`; anomalies applied. Sort sessions by WorkDate then IN time. Drop sessions whose `WorkDate` is outside `[periodStart, periodEnd]`, counting `BufferDropped`. `NoProfile` is `ProfileWeight(profile,cfg)==0`.

`BootstrapSamples`: run `DetectEmployee` with an empty profile over the history window (use `before` as periodEnd and the earliest tap date as periodStart); keep `NORMAL_PAIR` sessions where `Evidence.Geometry ≥ BootstrapMinGeometryScore` and `Evidence.Margin ≥ BootstrapMinMargin`.

`BootstrapProfile`: call `BootstrapSamples`; if none return `(Profile{}, false)`; else `BuildProfile` and return `(p, true)`.

`Detect`: iterate `input.Employees` sorted by `EmpID`; profile = `input.Profiles[emp.EmpID]`; call `DetectEmployee`; append.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/engine -run 'TestDetectEmployee|TestBootstrap' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/engine/detector.go internal/modules/detect/engine/detector_test.go
git commit -m "feat: detector per karyawan dan bootstrap profil"
```

---

### Task 11: Penyimpanan hasil run

**Files:**
- Modify: `internal/modules/detect/store.go`
- Test: `internal/modules/detect/store_results_test.go`

**Interfaces:**
- Consumes: `engine.Result`, `engine.Session`, `engine.Profile`.
- Produces: `Run{ID int64; UUID string; WorkBaseID, PayPeriodID int64; StartDate, EndDate string; Status, Phase string; Processed, Total int; Message string; Summary, ConfigSnapshot, InputWatermark, DataWarnings []byte; CreatedBy *int64; CreatedAt, UpdatedAt time.Time; FinishedAt *time.Time}`, `(*Store).InsertResults(runUUID string, results []engine.Result, profiles map[int64]engine.Profile) error`, `(*Store).LoadStoredSessions(runUUID string) ([]StoredSession, error)` with `StoredSession{ID int64; UUID string; Session engine.Session}`, `(*Store).GetRun(uuid string) (*Run, error)`.

- [ ] **Step 1: Write the failing test**

```go
func TestInsertResultsRoundTrip(t *testing.T) {
    if os.Getenv("HRIS_ATT_IT") != "1" { t.Skip("set HRIS_ATT_IT=1") }
    cfg := config.Load(); gdb, _ := db.Open(cfg.DSN); s := NewStore(gdb); _ = s.EnsureSchema()
    run := "it-res-" + randomUUID()
    gdb.Exec(`INSERT INTO att_detect_runs (uuid, work_base_id, pay_period_id, start_date, end_date, status)
        VALUES (?, 1, 1, '2026-10-01', '2026-10-31', 'running')`, run)
    t.Cleanup(func() { gdb.Exec(`DELETE FROM att_detect_sessions WHERE run_id = (SELECT id FROM att_detect_runs WHERE uuid = ?)`, run); gdb.Exec(`DELETE FROM att_detect_runs WHERE uuid = ?`, run) })
    in := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local); out := time.Date(2026, 10, 1, 17, 0, 0, 0, time.Local)
    results := []engine.Result{{EmpID: 7, EmpCode: "E7", Sessions: []engine.Session{{
        EmpID: 7, EmpCode: "E7", WorkDate: time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local), Seq: 1,
        InTime: &in, OutTime: &out, Duration: 9 * time.Hour, Status: engine.StatusNormalPair,
        Type: engine.TypeMorning, Confidence: 0.91, InLogIDs: []int64{1}, OutLogIDs: []int64{2}, TapCount: 2,
    }}}}
    if err := s.InsertResults(run, results, nil); err != nil { t.Fatalf("insert: %v", err) }
    got, err := s.LoadStoredSessions(run)
    if err != nil || len(got) != 1 { t.Fatalf("load: %v %d", err, len(got)) }
    if got[0].Session.Status != engine.StatusNormalPair || got[0].Session.Confidence != 0.91 { t.Fatalf("session = %+v", got[0].Session) }
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /d/hris-goserver && HRIS_ATT_IT=1 go test ./internal/modules/detect -run TestInsertResultsRoundTrip -v`
Expected: FAIL — `undefined: InsertResults`.

- [ ] **Step 3: Implement persistence**

`InsertResults` runs in one transaction: resolve `run_id` from uuid; insert sessions with JSON columns via `encoding/json`; insert one anomaly row per audit code with severity `warning`; insert profile snapshots from `profiles` (marshal modes/duration). Use `randomUUID()` for session UUIDs.

`LoadStoredSessions` selects the columns and unmarshals JSON into `engine.Session`, preserving DB `id`/`uuid`.

`GetRun` scans one run row, including nullable timestamps and JSON columns.

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /d/hris-goserver && HRIS_ATT_IT=1 go test ./internal/modules/detect -run TestInsertResultsRoundTrip -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/store.go internal/modules/detect/store_results_test.go
git commit -m "feat: simpan sesi, anomali, dan snapshot profil"
```

---

### Task 12: Orkestrasi run di background

**Files:**
- Create: `internal/modules/detect/runs.go`
- Modify: `internal/modules/detect/module.go`
- Test: `internal/modules/detect/runs_test.go`

**Interfaces:**
- Consumes: store methods, engine detector.
- Produces: `POST /api/v1/attendance/detect/runs`, `GET /api/v1/attendance/detect/runs`, `GET /api/v1/attendance/detect/runs/{uuid}`, `(*handler).executeRun(uuid string)`, `errDuplicateRun`.

- [ ] **Step 1: Write the failing test**

```go
func TestExecuteRunWritesSessions(t *testing.T) {
    if os.Getenv("HRIS_ATT_IT") != "1" { t.Skip("set HRIS_ATT_IT=1") }
    cfg := config.Load(); gdb, _ := db.Open(cfg.DSN)
    h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}, store: NewStore(gdb), cfg: engine.DefaultConfig()}
    _ = h.store.EnsureSchema()
    // seed: one employee + period membership + two raw taps for 2026-10-01
    uuid := seedDetectRun(t, gdb, "2026-10-01", "08:00:00", "17:00:00")
    h.executeRun(uuid)
    run, err := h.store.GetRun(uuid)
    if err != nil || run.Status != "done" { t.Fatalf("run = %+v err=%v", run, err) }
    sessions, _ := h.store.LoadStoredSessions(uuid)
    if len(sessions) != 1 { t.Fatalf("sessions = %d", len(sessions)) }
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /d/hris-goserver && HRIS_ATT_IT=1 go test ./internal/modules/detect -run TestExecuteRunWritesSessions -v`
Expected: FAIL — `undefined: executeRun`.

Write `seedDetectRun` in `runs_test.go`: create a scratch work base/period/employee/membership and two raw logs for the given date, registering `t.Cleanup` in reverse order; return the run UUID after calling `POST /runs` through the handler or inserting a queued run directly.

- [ ] **Step 3: Implement run orchestration**

- Routes: `POST /runs` and `GET /runs`/`GET /runs/{uuid}` wrapped in `auth.RequirePermission("view attendance logs")`, except `POST` which uses `edit attendances` (the run writes only detect tables, but it is an operator action). Apply routes in `module.go`.
- `POST /runs` body `{work_base_id, pay_period_id}`; validate both; load period bounds from `pay_periods`; reject duplicate active run with 409 (`errDuplicateRun`); insert queued run with `config_snapshot` and `created_by`; launch `go h.executeRun(uuid)`; return `{data:{uuid}}`.
- `FindEmployeeIDs` SQL (S15): membership by period + work base, `EXISTS` work-history overlap with the period.
- `LoadRawTaps` maps logs by `employees.employee_code` **or** `employees.nip` (dedupe by `att_raw_logs.id`), restricted to the scoped employee ids, ordered by `scan_datetime, id`.
- `executeRun`: set running; load employees; load raw taps for horizon `[start−1d, end+1d]`; load history taps `[start−HistoryWindowDays, start)`; per employee call `BootstrapSamples`, build the employee profile with `BuildProfile` when there are samples, and collect all samples for `BuildPopulationProfile`; assign each employee their own profile when it has samples, else the population profile, else empty; `engine.New(h.cfg).Detect`; compute `DATA_INCOMPLETE` when the max scan time in scope is before period end; store `input_watermark` (tap count, max scan time, max updated_at); when the previous active run's watermark differs, add `DATA_CHANGED_SINCE_RUN` to the new run's warnings and mark that previous run `stale`; insert results; mark done with `summary` (employees, sessions, needs_audit, unmapped_taps, buffer_dropped). `unmapped_taps` = raw logs in the horizon whose `employee_code`/`pin` matches no scoped employee. Wrap the body in `defer recover()`; on error mark failed with the message.
- When a run finishes successfully, mark older `done` runs for the same `(work_base_id, pay_period_id)` as `superseded` in the same transaction. `active` = newest `done` for the scope.
- `GET /runs` lists latest 50 for the scope; `GET /runs/{uuid}` returns one run plus `active` flag.

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /d/hris-goserver && HRIS_ATT_IT=1 go test ./internal/modules/detect -run TestExecuteRunWritesSessions -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/runs.go internal/modules/detect/module.go internal/modules/detect/runs_test.go
git commit -m "feat: jalankan deteksi per periode di background"
```

---

### Task 13: API baca sesi

**Files:**
- Create: `internal/modules/detect/sessions.go`
- Modify: `internal/modules/detect/module.go`
- Test: `internal/modules/detect/sessions_test.go`

**Interfaces:**
- Produces: `GET /api/v1/attendance/detect/sessions`, `GET /api/v1/attendance/detect/sessions/{id}`.

- [ ] **Step 1: Write the failing tests**

```go
func TestSessionsMatrixShape(t *testing.T) {
    if os.Getenv("HRIS_ATT_IT") != "1" { t.Skip("set HRIS_ATT_IT=1") }
    cfg := config.Load(); gdb, _ := db.Open(cfg.DSN)
    h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}, store: NewStore(gdb), cfg: engine.DefaultConfig()}
    _ = h.store.EnsureSchema(); uuid := seedDetectRun(t, gdb, "2026-10-01", "08:00:00", "17:00:00"); h.executeRun(uuid)
    req := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/detect/sessions?run_id="+uuid, nil)
    rr := httptest.NewRecorder()
    h.detectSessions(rr, req)
    if rr.Code != 200 { t.Fatalf("code = %d body=%s", rr.Code, rr.Body.String()) }
    var body map[string]any
    json.Unmarshal(rr.Body.Bytes(), &body)
    if _, ok := body["dates"]; !ok { t.Fatalf("no dates: %v", body) }
    if _, ok := body["data"]; !ok { t.Fatalf("no data: %v", body) }
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /d/hris-goserver && HRIS_ATT_IT=1 go test ./internal/modules/detect -run TestSessionsMatrixShape -v`
Expected: FAIL — `undefined: detectSessions`.

- [ ] **Step 3: Implement the read API**

- Wrap both routes in `auth.RequirePermission("view attendance logs")` in `module.go`.
- `GET /sessions?run_id&page&per_page&search&status&needs_audit`: verify run; paginate employees in the run's scope (join `employees`); for each employee build `sessions_by_date` keyed by `YYYY-MM-DD`; response `{dates, data:[{employee_id, employee_code, name, nip, sessions_by_date}], meta, run}`. `dates` = every date in the run range. Always include every scoped employee (empty `sessions_by_date` is allowed); `search` filters employees by name/NIP/code; `status` and `needs_audit` filter sessions only.
- `GET /sessions/{id}`: one session plus raw log rows for `in_log_ids`/`out_log_ids` (id, scan_datetime, machine_name, verify_type).

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /d/hris-goserver && HRIS_ATT_IT=1 go test ./internal/modules/detect -run TestSessionsMatrixShape -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/sessions.go internal/modules/detect/module.go internal/modules/detect/sessions_test.go
git commit -m "feat: API matriks dan detail sesi deteksi"
```

---

### Task 14: Pembanding HR

**Files:**
- Create: `internal/modules/detect/compare.go`
- Modify: `internal/modules/detect/module.go`
- Test: `internal/modules/detect/compare_test.go`

**Interfaces:**
- Consumes: `engine.Session`.
- Produces: `PrepareTimes{EmployeeID int64; Date string; CheckIn, CheckOut sql.NullTime}`, `Difference{EmployeeID int64; Date, Kind string; Detected *engine.Session; HRIn, HROut *time.Time; HRLookback bool}`, `BuildComparison(sessions []engine.Session, prepares map[string]PrepareTimes, toleranceMinutes int) []Difference`, `GET /api/v1/attendance/detect/compare`.

- [ ] **Step 1: Write the failing tests**

```go
func TestBuildComparisonBestMatchAndExtra(t *testing.T) {
    day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
    at := func(h int) *time.Time { t := day.Add(time.Duration(h) * time.Hour); return &t }
    sessions := []engine.Session{
        {EmpID: 7, WorkDate: day, Seq: 1, InTime: at(8), OutTime: at(17)},
        {EmpID: 7, WorkDate: day, Seq: 2, InTime: at(20), OutTime: at(23)},
    }
    prepares := map[string]PrepareTimes{"7|2026-10-01": {EmployeeID: 7, Date: "2026-10-01", CheckIn: sql.NullTime{Time: *at(8), Valid: true}, CheckOut: sql.NullTime{Time: *at(17), Valid: true}}}
    got := BuildComparison(sessions, prepares, 5)
    if len(got) != 2 { t.Fatalf("diffs = %+v", got) }
    if got[0].Kind != "MATCH" || got[1].Kind != "EXTRA_SESSION" { t.Fatalf("kinds = %s, %s", got[0].Kind, got[1].Kind) }
}

func TestBuildComparisonOvernightLookback(t *testing.T) {
    day := time.Date(2026, 10, 2, 0, 0, 0, 0, time.Local)
    out := day.Add(6 * time.Hour)
    sessions := []engine.Session{{EmpID: 7, WorkDate: day, Seq: 1, Status: engine.StatusSingleOut, OutTime: &out}}
    prev := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
    prepares := map[string]PrepareTimes{"7|2026-10-01": {EmployeeID: 7, Date: "2026-10-01", CheckIn: sql.NullTime{Time: prev.Add(22 * time.Hour), Valid: true}}}
    got := BuildComparison(sessions, prepares, 5)
    if len(got) != 1 || !got[0].HRLookback { t.Fatalf("diff = %+v", got) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect -run TestBuildComparison -v`
Expected: FAIL — `undefined: BuildComparison`.

- [ ] **Step 3: Implement comparison**

Group sessions by `employee|work_date`. For each group, fetch the HR row for the same key; for a lone `SINGLE_OUT` also try `D−1` and set `HRLookback`. Score each detected session by `abs(in−hrIn) + abs(out−hrOut)` with a nil side contributing 0; the smallest score is the matched session. Emit **one Difference per detected session**: `MATCH` when both sides are within tolerance, `TIME_DIFF` when outside, `EXTRA_SESSION` for every detected session other than the matched one, `MISSING_IN_HR` when the HR row has no times, `HR_HAS_NO_TIME` when the HR row exists with both times nil. Emit one extra `MISSING_IN_DETECTION` per HR row whose times are set but which matched no detected session. Sort by employee, date, then detected `Seq` (the extra `MISSING_IN_DETECTION` row last). Handler queries `att_prepares` for employees/dates in the run, wraps the route in `auth.RequirePermission("view attendances")`, and returns `{data, meta, summary}` with counts per kind. JSON keys per row: `employee_id`, `employee_code`, `name`, `date`, `kind`, `hr_in`, `hr_out`, `hr_lookback`, `detected` (`in_time`, `out_time`, `status`, `type`, `confidence`, `seq`).

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect -run TestBuildComparison -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/detect/compare.go internal/modules/detect/module.go internal/modules/detect/compare_test.go
git commit -m "feat: pembanding hasil deteksi dengan input HR"
```

---

### Task 15: Halaman deteksi — shell, run, matriks, detail

**Files:**
- Create: `web/src/Pages/Admin/Attendance/Deteksi/Index.vue`
- Create: `web/src/Pages/Admin/Attendance/Deteksi/SessionMatrix.vue`
- Create: `web/src/Pages/Admin/Attendance/Deteksi/SessionDetail.vue`
- Test: build only.

**Interfaces:**
- Consumes: `useApi().get/post`, `useWorkBaseStore`, `PageTabs`, `BaseCard`, `SelectInput`, `Pagination`; endpoints from Tasks 12–13.

- [ ] **Step 1: Build the page shell**

`Index.vue`: work base tabs via `?tab=CODE`, period select from `GET /api/v1/attendance/logs/raw-finger/periods`, **Jalankan Deteksi** button (`POST /runs`), poll `GET /runs/{uuid}` every 2s while queued/running, show progress and `data_warnings`. After done, load `GET /sessions?run_id=...` and render `SessionMatrix`. Match the layout patterns of `RawFinger/Index.vue` (page head, BaseCard, toolbar, empty states, spinner).

- [ ] **Step 2: Build the matrix**

`SessionMatrix.vue` props `dates`, `rows`, emits `open-session`. Sticky employee column, one column per date, each cell stacks chips `IN 08:00 · OUT 17:00`; color class: green when `confidence >= 0.85`, amber when `>= 0.65`, red when `needs_audit`; tooltip shows status/type/confidence. Multiple sessions stack vertically.

- [ ] **Step 3: Build the detail panel**

`SessionDetail.vue` props `sessionId`; on open calls `GET /sessions/{id}` and shows header (employee, date, status, type, confidence), evidence bars for the six components, audit codes, profile used, and raw tap list with machine/verify type. Use `BaseModal` or an offcanvas consistent with the project.

- [ ] **Step 4: Verify the frontend builds**

Run: `cd /d/hris-goserver/web && npm run build`
Expected: build succeeds with no Vue compile errors.

- [ ] **Step 5: Commit**

```bash
git add web/src/Pages/Admin/Attendance/Deteksi
git commit -m "feat: halaman deteksi kehadiran dan matriks sesi"
```

---

### Task 16: Tab pembanding dan riwayat run

**Files:**
- Create: `web/src/Pages/Admin/Attendance/Deteksi/CompareTable.vue`
- Modify: `web/src/Pages/Admin/Attendance/Deteksi/Index.vue`
- Test: build only.

**Interfaces:**
- Consumes: `GET /compare?run_id=...`, `GET /runs?...`.

- [ ] **Step 1: Build the compare tab**

`CompareTable.vue`: fetch `GET /compare?run_id`; table columns employee, date, detected IN/OUT, HR IN/OUT, kind; badge colors per kind; lookback indicator when `hr_lookback`; summary chips at top. Show the tab only when `usePermissionStore().can('view attendances')`.

- [ ] **Step 2: Add run history**

In `Index.vue`, a collapsible "Riwayat Run" list from `GET /runs?work_base_id&pay_period_id`: created_at, status, processed/total, session/audit counts, action "Lihat" that loads that run's sessions. Mark the active run.

- [ ] **Step 3: Wire tabs**

Main page tabs: **Hasil Deteksi** and **Selisih dengan HR**. Keep the selected tab in the URL (`?view=hasil|selisih`) following the project pattern.

- [ ] **Step 4: Verify the frontend builds**

Run: `cd /d/hris-goserver/web && npm run build`
Expected: build succeeds.

- [ ] **Step 5: Commit**

```bash
git add web/src/Pages/Admin/Attendance/Deteksi
git commit -m "feat: tab selisih HR dan riwayat run deteksi"
```

---

### Task 17: Registrasi menu, route, dan smoke test

**Files:**
- Modify: `web/src/Layouts/Admin/Sidebar.vue`
- Modify: `web/src/router/index.js`
- Modify: `scripts/pages.json`
- Test: build + grep.

- [ ] **Step 1: Register the menu and route**

Add to the Kehadiran group after Raw Finger:

```js
{ title: 'Deteksi Kehadiran', icon: 'bx bx-scan', route: '/admin/attendance/deteksi', permission: 'view attendance logs' },
```

Add router entry after `attendance.raw-finger`:

```js
{ path: 'attendance/deteksi', name: 'attendance.deteksi', component: () => import('../Pages/Admin/Attendance/Deteksi/Index.vue'), meta: { title: 'Deteksi Kehadiran' } },
```

Add `'attendance.deteksi': { permission: 'view attendance logs' }` to the permission map, and `"/admin/attendance/deteksi"` to `scripts/pages.json`.

- [ ] **Step 2: Verify registration**

Run: `cd /d/hris-goserver && grep -n "attendance.deteksi\|Deteksi Kehadiran" web/src/router/index.js web/src/Layouts/Admin/Sidebar.vue scripts/pages.json`
Expected: at least one match per file (Sidebar has the label, router has the name + permission entry, pages.json has the path).

- [ ] **Step 3: Run the full Go test suite for the module**

Run: `cd /d/hris-goserver && go test ./internal/modules/detect/... -v`
Expected: PASS for all engine tests and DB tests that are not skipped.

- [ ] **Step 4: Run the DB-backed suite and build**

Run: `cd /d/hris-goserver && HRIS_ATT_IT=1 go test ./internal/modules/detect/... -v`
Expected: PASS (scratch rows cleaned up).

Run: `cd /d/hris-goserver/web && npm run build`
Expected: build succeeds.

- [ ] **Step 5: Manual smoke checklist and commit**

With the dev server running, open `/admin/attendance/deteksi`, run detection for the September period (expect `NO_PROFILE`), then October (expect profile from September), open a cell, open the compare tab. Record the result in the commit message body.

```bash
git add web/src/Layouts/Admin/Sidebar.vue web/src/router/index.js scripts/pages.json
git commit -m "feat: menu dan route deteksi kehadiran"
```

---

## Self-Review Notes

- Spec sections 1–17 are covered: schema (Task 1), engine (2–10), persistence/run (11–12), API (12–14), UI (15–16), registration/tests (17).
- Determinism is pinned by `TestDetectEmployeeIsDeterministic` and by fixed iteration order in `Detect`.
- Cold start is pinned by the no-profile cap test and the September/October smoke check.
- Boundary sessions are pinned by the `BufferDropped` rule and the detector scenario test.
- Compare matching is pinned by `TestBuildComparisonBestMatchAndExtra` and the overnight lookback test.
- Out of scope for v1: Excel export and a settings UI for weights.
