# Laporan Kehadiran — Update Revisi Section Jakarta Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tombol **Update Revisi** di `/admin/reports/kehadiran` menambahkan `employee_period_members.revisi` ke Total Uang Makan khusus section A. GROUP JAKARTA.

**Architecture:** Query `with_revisi=1` membawa flag ke `buildKehadiran`; backend membaca `revisi` per karyawan periode/work base lalu helper murni menambahkannya ke baris section Jakarta (export memakai jalur yang sama). Frontend menyimpan state `revisiApplied` yang dikirim ke GET laporan dan export.

**Tech Stack:** Go (chi, GORM, MySQL), Vue 3 (Vite).

**Spec:** `docs/superpowers/specs/2026-12-28-kehadiran-revisi-jakarta-design.md`

## Global Constraints

- Tidak mengubah database/tabel.
- Revisi diambil dari kolom `employee_period_members.revisi` untuk `pay_period_id` + `work_base_id` terpilih; bukan dari isi JSON `salary_snapshot`.
- Hanya section Jakarta yang mendapat tambahan; section lain tidak berubah.
- Total Uang Makan per karyawan dan total section = uang makan harian + revisi (tidak ada kolom baru, angka per hari tetap).
- Export Excel memakai parameter `with_revisi=1` yang sama saat revisi diterapkan di halaman.
- Status `revisiApplied` direset saat periode atau work base berubah; ganti filter Group Karyawan tidak mereset.
- Jangan commit/push sebelum user meminta.
- Setelah mengubah `web/src`, jalankan `cd web && npm run build`.

## Review Focus

1. Revisi hanya ditambahkan pada section yang dikenali Jakarta (label mengandung JAKARTA atau semua bucket JAKARTA); section lain tidak berubah.
2. Revisi negatif mengurangi Total Uang Makan; nilai 0 / karyawan tanpa revisi tidak mengubah angka.
3. Section Jakarta tanpa pengaturan/custom label tetapi bucket JAKARTA tetap mendapat revisi.
4. Export Excel hanya memuat revisi bila `with_revisi=1` dikirim (sama dengan tampilan saat tombol sudah diklik).
5. Ganti periode/work base mereset penerapan revisi; ganti filter Group Karyawan tidak.

---

### Task 1: Backend — flag `with_revisi`, loader revisi, dan tambah ke section Jakarta

**Files:**
- Modify: `internal/modules/reports/shared.go`
- Modify: `internal/modules/reports/handlers_kehadiran.go`
- Test: `internal/modules/reports/sections_test.go`
- Test: `internal/modules/reports/handlers_kehadiran_test.go` (baru)

**Interfaces:**
- Produces: `filters.WithRevisi bool` (dibaca dari query `with_revisi` di `parseFilters`).
- Produces: `func sectionIsJakarta(plan sectionPlan) bool`; `sectionHidesJam(plan)` memanggilnya.
- Produces: `func applyKehadiranRevisi(plan sectionPlan, rows []httpx.H, revisi map[int64]float64)`.
- Produces: `func (h *handler) loadPeriodMemberRevisi(periodID, workBaseID int64) map[int64]float64`.

- [ ] **Step 1: Tulis tes gagal**

Tambahkan ke `internal/modules/reports/sections_test.go`:

```go
func TestSectionIsJakarta(t *testing.T) {
	cases := []struct {
		name string
		plan sectionPlan
		want bool
	}{
		{"label jakarta", sectionPlan{Label: "A. GROUP JAKARTA"}, true},
		{"bucket jakarta", sectionPlan{Label: "A", Buckets: []groupBucket{{Code: "JAKARTA"}}}, true},
		{"section campuran", sectionPlan{Label: "A. SEMUA", Buckets: []groupBucket{{Code: "JAKARTA"}, {Code: "ALL IN"}}}, false},
		{"bukan jakarta", sectionPlan{Label: "B. PRODUKSI", Buckets: []groupBucket{{Code: "PRODUKSI"}}}, false},
	}
	for _, tc := range cases {
		if got := sectionIsJakarta(tc.plan); got != tc.want {
			t.Errorf("%s: sectionIsJakarta = %v, want %v", tc.name, got, tc.want)
		}
	}
}
```

Buat `internal/modules/reports/handlers_kehadiran_test.go`:

```go
package reports

import (
	"testing"

	"hris/internal/httpx"
)

func TestApplyKehadiranRevisiOnlyJakarta(t *testing.T) {
	jakarta := sectionPlan{Label: "A. GROUP JAKARTA"}
	other := sectionPlan{Label: "B. PRODUKSI"}
	rows := []httpx.H{
		{"id": int64(1), "total_uang_makan": 150000.0},
		{"id": int64(2), "total_uang_makan": 50000.0},
		{"id": int64(3), "total_uang_makan": 1000.0},
	}
	revisi := map[int64]float64{1: -25000, 2: 0, 3: 333.333}

	applyKehadiranRevisi(other, rows, revisi)
	if num(rows[0]["total_uang_makan"]) != 150000 || num(rows[2]["total_uang_makan"]) != 1000 {
		t.Fatalf("non-Jakarta section berubah: %+v", rows)
	}

	applyKehadiranRevisi(jakarta, rows, revisi)
	if num(rows[0]["total_uang_makan"]) != 125000 {
		t.Fatalf("negatif revisi = %v, want 125000", rows[0]["total_uang_makan"])
	}
	if num(rows[1]["total_uang_makan"]) != 50000 {
		t.Fatalf("revisi nol = %v, want 50000", rows[1]["total_uang_makan"])
	}
	if num(rows[2]["total_uang_makan"]) != 1333.33 {
		t.Fatalf("revisi desimal = %v, want 1333.33", rows[2]["total_uang_makan"])
	}
}

func TestApplyKehadiranRevisiBucketJakarta(t *testing.T) {
	plan := sectionPlan{Label: "A", Buckets: []groupBucket{{Code: "JAKARTA"}}}
	rows := []httpx.H{{"id": int64(7), "total_uang_makan": 20000.0}}
	applyKehadiranRevisi(plan, rows, map[int64]float64{7: 15000, 99: 999})
	if num(rows[0]["total_uang_makan"]) != 35000 {
		t.Fatalf("bucket Jakarta = %v, want 35000", rows[0]["total_uang_makan"])
	}
}
```

- [ ] **Step 2: Jalankan tes, pastikan gagal**

Run: `go test ./internal/modules/reports -run 'TestSectionIsJakarta|TestApplyKehadiranRevisi' -v`
Expected: FAIL — `undefined: sectionIsJakarta` / `undefined: applyKehadiranRevisi`.

- [ ] **Step 3: Implementasi backend**

Di `shared.go`:
- Tambah field `WithRevisi bool` pada `filters`.
- Di `parseFilters`, baca `withRevisi := httpx.BoolParam(r, "with_revisi")` dan isi field.

Di `handlers_kehadiran.go`:
- Ekstrak `sectionIsJakarta(plan sectionPlan) bool` dari logika `sectionHidesJam` (label uppercase mengandung `JAKARTA`, atau semua bucket `Code` uppercase mengandung `JAKARTA`; buckets kosong → false). `sectionHidesJam` mengembalikan `sectionIsJakarta(plan)`.
- Implementasi `applyKehadiranRevisi(plan, rows, revisi)`: no-op bila `!sectionIsJakarta(plan)`; untuk tiap row ambil `empID := int64(num(row["id"]))`; bila `revisi[empID]` ada dan ≠ 0, set `row["total_uang_makan"] = round2(num(row["total_uang_makan"]) + nilai)`.
- Implementasi `loadPeriodMemberRevisi(periodID, workBaseID int64) map[int64]float64`: query `SELECT employee_id, revisi FROM employee_period_members WHERE pay_period_id = ? AND work_base_id = ?`; kembalikan map (minimal map kosong; early return bila `periodID <= 0 || workBaseID <= 0`).
- Di `buildKehadiran`: setelah `p := f.Period`, siapkan `revisi := map[int64]float64{}` dan bila `f.WithRevisi` isi dengan `h.loadPeriodMemberRevisi(p.ID, f.WorkBaseID)`. Di loop `for _, plan := range plans` setelah `rows` dirakit panggil `applyKehadiranRevisi(plan, rows, revisi)` sebelum menghitung total section.

- [ ] **Step 4: Jalankan tes, pastikan lulus**

Run: `go test ./internal/modules/reports -run 'TestSectionIsJakarta|TestApplyKehadiranRevisi|TestSectionHidesJam' -v`
Expected: PASS.

Run: `go test -count=1 ./internal/modules/reports`
Expected: PASS.

---

### Task 2: Frontend — tombol Update Revisi dan parameter `with_revisi`

**Files:**
- Modify: `web/src/Pages/Admin/Reports/Kehadiran/Index.vue`

**Interfaces:**
- Consumes: GET `/api/v1/laporan/kehadiran?...&with_revisi=1` dan export dengan parameter yang sama.
- Produces: tombol **Update Revisi** di toolbar.

- [ ] **Step 1: Tambah state & parameter**

Di script:
- `const revisiApplied = ref(false)`.
- Di `params()`: setelah `period_id`, `if (revisiApplied.value) search.set('with_revisi', '1')`.
- Fungsi:

```js
async function updateRevisi() {
  revisiApplied.value = true
  await loadData()
  if (hasData.value) {
    notification.success('Revisi Karyawan Periode ditambahkan ke uang makan section A. GROUP JAKARTA.')
  }
}
```

- Di `watch([periodId], ...)` dan `watch(() => activeWorkBase.value?.id, ...)`: set `revisiApplied.value = false` sebelum `loadData()`.

- [ ] **Step 2: Tambah tombol di toolbar**

Di `.ui-toolbar`, setelah `SectionSettingsButton`, tambah:

```html
<BaseButton
  variant="secondary"
  :loading="loading"
  title="Tambahkan revisi Karyawan Periode ke uang makan section A. GROUP JAKARTA"
  @click="updateRevisi"
>
  <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
  Update Revisi
</BaseButton>
```

- [ ] **Step 3: Build frontend**

Run: `cd web; npm run build`
Expected: build selesai tanpa error; `web/dist` terbarui.

---

### Task 3: Verifikasi akhir

- [ ] **Step 1: Jalankan seluruh pemeriksaan**

Run: `go build ./...`
Run: `go test -count=1 ./internal/modules/reports`
Run: `cd web; npm run build`
Expected: semua PASS / sukses.
