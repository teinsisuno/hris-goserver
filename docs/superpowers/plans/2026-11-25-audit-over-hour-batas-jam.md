# Audit Over Hour Berdasarkan Batas Total Waktu Kerja — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ganti penilaian Over Hour pada Audit Kehadiran dari jam kerja work pattern menjadi batas total waktu kerja (jam) yang diatur HR, dengan pengecualian grup yang sudah ada.

**Architecture:** Hanya `auditReviewForDuration` yang berubah; `auditEvaluate` tetap. Setelan baru `audit_max_work_hours` dibaca dari config halaman `sync-kehadiran` lewat `loadAuditFacts` dan dikirim ke context sebagai `max_work_minutes`. Under Hour tetap memakai `work_minutes` + `audit_tolerance_minutes`. Jalur audit massal, audit satu baris, dan review saat simpan otomatis ikut karena semuanya memakai `buildAuditContext` + fungsi yang sama.

**Tech Stack:** Go (chi, gorm, raw SQL), Vue 3 + Vite, config JSON di tabel `attendance_configs`.

**Spec:** `docs/superpowers/specs/2026-11-25-audit-over-hour-batas-jam-design.md`

## Global Constraints

- Nilai setelan `audit_max_work_hours` adalah **jam** (boleh desimal); 0 / kosong / negatif = pemeriksaan Over Hour dimatikan.
- Konversi ke menit dibulatkan ke menit terdekat: `int(hours*60 + 0.5)`, hanya untuk nilai > 0.
- Perbandingan ketat: Over Hour hanya bila `duration_minutes > max_work_minutes`.
- Pengecualian grup memakai `audit_group_label` (default `PERHITUNGAN`) + `audit_excluded_group_codes` yang sudah ada; jangan ubah mekanismenya.
- Under Hour tidak berubah: `duration_minutes < work_minutes - tolerance_minutes`.
- Key config lama `audit_max_overtime_minutes` tidak lagi dibaca audit, tetapi harus tetap tersimpan (jangan dihapus dari config).
- Tidak ada perubahan skema database.
- Commit per task hanya dilakukan setelah user menyetujui commit saat eksekusi.

## Review Focus

1. Config lama tanpa `audit_max_work_hours` (atau bernilai 0/negatif) harus mematikan Over Hour, bukan menandai semua baris.
2. Jam desimal (mis. 7.5) harus menjadi 450 menit, bukan 7 menit atau 750 menit.
3. Shift malam dengan `check_out < check_in` tetap dihitung +24 jam sebelum dibandingkan batas.
4. Karyawan yang dikecualikan grupnya tidak boleh menjadi `over_hour` di audit massal maupun saat simpan manual.
5. Pola SHIFT di atas batas menjadi `over_hour`, tetapi SHIFT di bawah batas tidak boleh berubah menjadi `under_hour`.

---

### Task 1: Aturan Over Hour di `auditReviewForDuration`

**Files:**
- Modify: `internal/modules/attendance/audit.go:96-118`
- Create: `internal/modules/attendance/audit_test.go`

**Interfaces:**
- Consumes: `ctx["duration_minutes"]` (`*int`), `ctx["max_work_minutes"]` (`int`, 0 = nonaktif), `ctx["excluded_from_over_hour"]` (`bool`), `ctx["pattern"]` (`string`), `ctx["work_minutes"]` (`*int`), `ctx["tolerance_minutes"]` (`int`).
- Produces: `func auditReviewForDuration(ctx map[string]any) string` — hasil `"over_hour"`, `"under_hour"`, atau `"lengkap"`.

- [ ] **Step 1: Write the failing tests**

Create `internal/modules/attendance/audit_test.go`:

```go
package attendance

import (
	"testing"
	"time"
)

func intPtr(v int) *int { return &v }

func TestAuditReviewForDurationUsesMaxWorkMinutes(t *testing.T) {
	cases := []struct {
		name string
		ctx  map[string]any
		want string
	}{
		{
			name: "duration above limit is over hour",
			ctx:  map[string]any{"duration_minutes": intPtr(481), "max_work_minutes": 480},
			want: "over_hour",
		},
		{
			name: "duration equal to limit is complete",
			ctx:  map[string]any{"duration_minutes": intPtr(480), "max_work_minutes": 480},
			want: "lengkap",
		},
		{
			name: "duration below limit is complete even above work minutes",
			ctx: map[string]any{
				"duration_minutes": intPtr(540),
				"max_work_minutes": 600,
				"work_minutes":     intPtr(480),
				"pattern":          "FIXED",
			},
			want: "lengkap",
		},
		{
			name: "unset limit disables over hour",
			ctx:  map[string]any{"duration_minutes": intPtr(600), "max_work_minutes": 0},
			want: "lengkap",
		},
		{
			name: "excluded employee is complete",
			ctx: map[string]any{
				"duration_minutes":        intPtr(600),
				"max_work_minutes":        480,
				"excluded_from_over_hour": true,
			},
			want: "lengkap",
		},
		{
			name: "shift above limit is over hour",
			ctx: map[string]any{
				"duration_minutes": intPtr(600),
				"max_work_minutes": 480,
				"pattern":          "SHIFT",
			},
			want: "over_hour",
		},
		{
			name: "shift below limit never under hour",
			ctx: map[string]any{
				"duration_minutes": intPtr(300),
				"max_work_minutes": 480,
				"work_minutes":     intPtr(480),
				"pattern":          "LONGSHIFT",
			},
			want: "lengkap",
		},
		{
			name: "non-shift below work minutes minus tolerance is under hour",
			ctx: map[string]any{
				"duration_minutes":  intPtr(400),
				"work_minutes":      intPtr(480),
				"tolerance_minutes": 0,
				"pattern":           "FIXED",
			},
			want: "under_hour",
		},
		{
			name: "non-shift shortfall within tolerance is complete",
			ctx: map[string]any{
				"duration_minutes":  intPtr(460),
				"work_minutes":      intPtr(480),
				"tolerance_minutes": 30,
				"pattern":           "FIXED",
			},
			want: "lengkap",
		},
		{
			name: "missing duration is complete",
			ctx:  map[string]any{"max_work_minutes": 480},
			want: "lengkap",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := auditReviewForDuration(tc.ctx); got != tc.want {
				t.Fatalf("auditReviewForDuration() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAuditEvaluateUsesMaxWorkMinutesForBothClocks(t *testing.T) {
	ctx := map[string]any{
		"pattern":           "FIXED",
		"has_in":            true,
		"has_out":           true,
		"duration_minutes":  intPtr(540),
		"work_minutes":      intPtr(480),
		"max_work_minutes":  480,
		"tolerance_minutes": 0,
	}

	status, review := auditEvaluate(ctx)
	if status != "hadir" || review != "over_hour" {
		t.Fatalf("auditEvaluate() = (%q, %q), want (hadir, over_hour)", status, review)
	}

	ctx["max_work_minutes"] = 600
	status, review = auditEvaluate(ctx)
	if status != "hadir" || review != "lengkap" {
		t.Fatalf("auditEvaluate() = (%q, %q), want (hadir, lengkap)", status, review)
	}
}

func TestAuditReviewForManualSaveUsesMaxWorkMinutes(t *testing.T) {
	ctx := map[string]any{
		"status":           "hadir",
		"has_in":           true,
		"has_out":          true,
		"duration_minutes": intPtr(540),
		"work_minutes":     intPtr(480),
		"max_work_minutes": 480,
	}

	if got := auditReviewForManualSave(ctx); got != "over_hour" {
		t.Fatalf("above limit: got %q, want over_hour", got)
	}

	ctx["max_work_minutes"] = 600
	if got := auditReviewForManualSave(ctx); got != "lengkap" {
		t.Fatalf("below limit: got %q, want lengkap", got)
	}

	ctx["max_work_minutes"] = 480
	ctx["excluded_from_over_hour"] = true
	if got := auditReviewForManualSave(ctx); got != "lengkap" {
		t.Fatalf("excluded: got %q, want lengkap", got)
	}
}

func TestAuditDurationMinutesOvernight(t *testing.T) {
	in := time.Date(2026, 11, 24, 23, 0, 0, 0, time.UTC)
	out := time.Date(2026, 11, 25, 7, 0, 0, 0, time.UTC)

	got := auditDurationMinutes(&in, &out)
	if got == nil || *got != 480 {
		t.Fatalf("auditDurationMinutes() = %v, want 480", got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/attendance/ -run 'TestAuditReviewForDurationUsesMaxWorkMinutes|TestAuditEvaluateUsesMaxWorkMinutesForBothClocks|TestAuditReviewForManualSaveUsesMaxWorkMinutes|TestAuditDurationMinutesOvernight' -v`

Expected: FAIL. `TestAuditDurationMinutesOvernight` passes (existing behavior); the other three fail at least one assertion because `max_work_minutes` is ignored today.

- [ ] **Step 3: Implement the new rule in `auditReviewForDuration`**

Replace the body of `auditReviewForDuration` in `internal/modules/attendance/audit.go` with:

```go
func auditReviewForDuration(ctx map[string]any) string {
	dur, ok := ctx["duration_minutes"].(*int)
	if !ok || dur == nil {
		return "lengkap"
	}
	if maxWork := toInt(ctx["max_work_minutes"]); maxWork > 0 &&
		*dur > maxWork && !toBool(ctx["excluded_from_over_hour"]) {
		return "over_hour"
	}
	if auditIsShift(toString(ctx["pattern"])) {
		return "lengkap"
	}
	wm, ok := ctx["work_minutes"].(*int)
	if !ok || wm == nil || *wm <= 0 {
		return "lengkap"
	}
	tolerance := toInt(ctx["tolerance_minutes"])
	if *dur < *wm-tolerance {
		return "under_hour"
	}
	return "lengkap"
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/modules/attendance/ -run 'TestAudit' -v`

Expected: PASS for all four tests.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/audit.go internal/modules/attendance/audit_test.go
git commit -m "$(cat <<'EOF'
feat: nilai Over Hour audit dari batas total waktu kerja

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

### Task 2: Setelan `audit_max_work_hours` dan wiring context

**Files:**
- Modify: `internal/modules/attendance/util.go:378-388` (`defaultsFor`)
- Modify: `internal/modules/attendance/audit.go` (`auditFacts`, `loadAuditFacts`, `buildAuditContext`, helper baru)
- Modify: `internal/modules/attendance/audit_test.go` (tambah tes helper)
- Modify: `internal/modules/attendance/util_test.go` (tambah tes default)

**Interfaces:**
- Consumes: `defaultsFor("sync-kehadiran")`, `h.pageConfig("sync-kehadiran")`.
- Produces:
  - `func auditMaxWorkMinutes(cfg map[string]any) int`
  - field `auditFacts.maxWorkMinutes int`
  - context key `"max_work_minutes"` (`int`) dari `buildAuditContext`.

- [ ] **Step 1: Write the failing tests**

Append to `internal/modules/attendance/audit_test.go`:

```go
func TestAuditMaxWorkMinutes(t *testing.T) {
	cases := []struct {
		value any
		want  int
	}{
		{nil, 0},
		{0, 0},
		{-2, 0},
		{8, 480},
		{7.5, 450},
		{0.5, 30},
		{"8", 480},
	}

	for _, tc := range cases {
		cfg := map[string]any{"audit_max_work_hours": tc.value}
		if got := auditMaxWorkMinutes(cfg); got != tc.want {
			t.Errorf("auditMaxWorkMinutes(%v) = %d, want %d", tc.value, got, tc.want)
		}
	}
}

func TestBuildAuditContextPassesMaxWorkMinutes(t *testing.T) {
	h := &handler{}
	facts := &auditFacts{maxWorkMinutes: 450}
	ctx := h.buildAuditContext(prepareRow{EmployeeID: 1, Date: "2026-11-25"}, facts)

	if got := toInt(ctx["max_work_minutes"]); got != 450 {
		t.Fatalf("max_work_minutes = %d, want 450", got)
	}
	if _, exists := ctx["max_overtime_minutes"]; exists {
		t.Fatal("max_overtime_minutes must no longer be part of the audit context")
	}
}
```

Append to `internal/modules/attendance/util_test.go`:

```go
func TestDefaultsForSyncKehadiranAuditMaxWorkHours(t *testing.T) {
	cfg := defaultsFor("sync-kehadiran")

	value, ok := cfg["audit_max_work_hours"]
	if !ok {
		t.Fatal("sync-kehadiran defaults: missing audit_max_work_hours")
	}
	if got := toInt(value); got != 0 {
		t.Fatalf("audit_max_work_hours default = %d, want 0", got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/attendance/ -run 'TestAuditMaxWorkMinutes|TestBuildAuditContextPassesMaxWorkMinutes|TestDefaultsForSyncKehadiranAuditMaxWorkHours' -v`

Expected: FAIL to build — `auditMaxWorkMinutes`, `auditFacts.maxWorkMinutes`, and the default key do not exist yet.

- [ ] **Step 3: Add the helper, the default, and wire the context**

In `internal/modules/attendance/util.go`, add one key inside `defaultsFor("sync-kehadiran")` (keep `audit_max_overtime_minutes` untouched):

```go
"audit_max_work_hours": 0,
```

In `internal/modules/attendance/audit.go`:

1. Add this helper next to `auditReviewForDuration`:

```go
// auditMaxWorkMinutes converts the configured maximum total work hours to
// minutes. Zero, negative, or missing disables the Over Hour check.
func auditMaxWorkMinutes(cfg map[string]any) int {
	hours := toFloat(cfg["audit_max_work_hours"])
	if hours <= 0 {
		return 0
	}
	return int(hours*60 + 0.5)
}
```

2. In `auditFacts`, rename `maxOvertime int` to `maxWorkMinutes int`.

3. In `loadAuditFacts`, replace:

```go
facts.maxOvertime = toInt(cfg["audit_max_overtime_minutes"])
```

with:

```go
facts.maxWorkMinutes = auditMaxWorkMinutes(cfg)
```

4. In `buildAuditContext`, replace:

```go
"max_overtime_minutes":    facts.maxOvertime,
```

with:

```go
"max_work_minutes":        facts.maxWorkMinutes,
```

- [ ] **Step 4: Run the full unit test package**

Run: `go test ./internal/modules/attendance/ -run 'TestAudit|TestDefaultsForSyncKehadiran' -v`

Expected: PASS for all audit and default tests. Integration tests skip without `HRIS_ATT_IT=1`.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/attendance/audit.go internal/modules/attendance/audit_test.go internal/modules/attendance/util.go internal/modules/attendance/util_test.go
git commit -m "$(cat <<'EOF'
feat: setelan batas total waktu kerja untuk audit kehadiran

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

### Task 3: Field setelan di tab Audit Kehadiran

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/Components/SyncKehadiranSettingsOffcanvas.vue`

**Interfaces:**
- Consumes: `GET/PUT /api/v1/attendance/configs/sync-kehadiran` dengan key `audit_max_work_hours` (number, jam).
- Produces: payload PUT yang mengirim `audit_max_work_hours` dan tetap mempertahankan key lama lewat `passthrough`.

- [ ] **Step 1: Ganti key yang dikelola dan state**

Di `MANAGED_KEYS`, ganti `'audit_max_overtime_minutes'` menjadi `'audit_max_work_hours'`.

Ganti ref:

```js
const auditMaxOvertime = ref(0)
```

menjadi:

```js
const auditMaxWorkHours = ref(0)
```

Ganti fungsi normalisasi menit untuk field baru dengan:

```js
// Jam boleh desimal (mis. 7.5); nilai tidak valid/negatif menjadi 0.
function toHours(value, fallback = 0) {
  const n = Number(value)
  return Number.isFinite(n) && n >= 0 ? Math.round(n * 100) / 100 : fallback
}
```

- [ ] **Step 2: Ubah load dan save**

Di `fetchConfig`, ganti:

```js
auditMaxOvertime.value = toMinutes(cfg.audit_max_overtime_minutes, 0)
```

menjadi:

```js
auditMaxWorkHours.value = toHours(cfg.audit_max_work_hours, 0)
```

Di `saveConfig`, ganti:

```js
audit_max_overtime_minutes: toMinutes(auditMaxOvertime.value, 0),
```

menjadi:

```js
audit_max_work_hours: toHours(auditMaxWorkHours.value, 0),
```

- [ ] **Step 3: Ganti field di template dan teks pengantar**

Ganti blok `ui-field` "Maksimal lembur (menit)" dengan:

```html
<div class="ui-field">
  <label class="ui-label" for="sk-audit-max-work-hours">Batas total waktu kerja (jam)</label>
  <input id="sk-audit-max-work-hours" v-model.number="auditMaxWorkHours" type="number"
    min="0" step="0.5" inputmode="decimal" class="ui-input" :disabled="!canEdit" />
  <p class="ui-help">
    Over Hour jika selisih check-in dan check-out melebihi batas ini.
    Isi 0 berarti pemeriksaan Over Hour dimatikan. Pengecualian grup di bawah tetap berlaku.
  </p>
</div>
```

Sesuaikan teks pengantar tab agar Over Hour dijelaskan sebagai "durasi melebihi batas total waktu kerja", bukan "melebihi jam kerja pola".

- [ ] **Step 4: Verifikasi build frontend**

Run: `cd web && npm run build`

Expected: build selesai tanpa error.

- [ ] **Step 5: Commit**

```bash
git add web/src/Pages/Admin/Attendance/Components/SyncKehadiranSettingsOffcanvas.vue
git commit -m "$(cat <<'EOF'
feat: setelan batas total waktu kerja di tab audit kehadiran

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

### Task 4: Verifikasi menyeluruh

**Files:**
- Tidak ada perubahan kode.

- [ ] **Step 1: Jalankan seluruh unit test paket attendance**

Run: `go test ./internal/modules/attendance/`

Expected: PASS; tes integrasi ter-skip tanpa `HRIS_ATT_IT=1`.

- [ ] **Step 2: Build seluruh backend**

Run: `go build ./...`

Expected: selesai tanpa error.

- [ ] **Step 3: Build frontend**

Run: `cd web && npm run build`

Expected: selesai tanpa error.

- [ ] **Step 4: Uji manual**

Di aplikasi:
1. Buka Sync Kehadiran → Pengaturan → tab Audit Kehadiran; isi "Batas total waktu kerja (jam)" = 8, simpan, buka ulang, pastikan nilainya tetap 8.
2. Jalankan Audit Kehadiran untuk periode dengan baris berdurasi > 8 jam; pastikan baris itu `Over Hour` di halaman hasil.
3. Pastikan baris dengan durasi ≤ 8 jam tidak menjadi `Over Hour`.
4. Centang satu grup di "Kecualikan dari Over Hour", jalankan audit lagi, pastikan karyawan grup itu tidak menjadi `Over Hour`.
5. Isi batas 0, jalankan audit, pastikan tidak ada `Over Hour` baru.

Expected: kelima pemeriksaan sesuai.
