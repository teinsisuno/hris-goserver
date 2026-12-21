# Pengaturan Submenu Sidebar Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Admin dapat memilih submenu mana dari grup menu Data Karyawan dan Kehadiran yang tampil di sidebar admin lewat tab Umum di `/admin/settings`.

**Architecture:** Daftar route yang disembunyikan disimpan sebagai JSON array di `system_settings` (group `general`, key `sidebar_hidden_menus`). Endpoint `GET /api/v1/settings/sidebar-hidden-menus` (cukup terautentikasi) dibaca sidebar; penyimpanan lewat `POST /api/v1/settings/general` yang sudah ada. Frontend memakai store Pinia agar sidebar langsung bereaksi setelah simpan.

**Tech Stack:** Go (chi + GORM), Vue 3 + Pinia + Tailwind.

**Spec:** `docs/superpowers/specs/2026-12-22-sidebar-menu-visibility-design.md`

## Global Constraints

- Error API: `{"message": "..."}` (422 untuk validasi).
- Respons sukses data dibungkus `{"data": ...}`.
- Pengaturan global (instance-wide), bukan per-user. Hanya sidebar admin (`web/src/Layouts/Admin/Sidebar.vue`) yang difilter; route tetap dapat diakses.
- Default semua submenu tampil (`[]` = perilaku sekarang). Tidak ada perubahan skema database.
- Route yang boleh disembunyikan (persis):
  - Data Karyawan: `/admin/employees/daftar-karyawan`, `/admin/employees/uji-periode`, `/admin/employees/pengelolaan-karyawan`, `/admin/employees/grouping`, `/admin/employees/kelompok-kerja`, `/admin/employees/contracts`, `/admin/employees/kompensasi`, `/admin/employees/salaries`, `/admin/employees/gaji-karyawan`, `/admin/employees/karyawan-titipan`, `/admin/employees/karyawan-extra`
  - Kehadiran: `/admin/attendance/import`, `/admin/attendance/manual-sync`, `/admin/attendance/auto-sync`, `/admin/attendance/hitung-lebur-dan-um`, `/admin/attendance/recap`, `/admin/attendance/consecutive`, `/admin/attendance/raw-finger`, `/admin/attendance/deteksi`, `/admin/attendance/configs`
- Setelah mengubah `web/src`, jalankan `cd web && npm run build`.
- Jangan commit `.env`, `dist/`, `update-staging/`, atau file untracked lain di luar daftar task.

## Review Focus

- Nilai `system_settings.value` yang korup/bukan JSON array atau berisi route asing tidak boleh membuat sidebar error — harus dianggap `[]`/difilter.
- Field `sidebar_hidden_menus` tidak dikirim dalam POST lama (klien lain) → nilai tersimpan tidak boleh hilang.
- Halaman Settings menyimpan field umum tanpa `sidebar_hidden_menus`? Frontend selalu mengirim; backend mempertahankan nilai lama bila field absen.
- Daftar submenu di UI harus identik dengan yang di sidebar (judul & route sama).

---

### Task 1: Backend — simpan, validasi, dan endpoint baca

**Files:**
- Modify: `internal/modules/settings/system_settings.go`
- Modify: `internal/modules/settings/module.go`
- Test: `internal/modules/settings/sidebar_menu_test.go` (create)

**Interfaces:**
- Produces:
  - `const sidebarHiddenMenusKey = "sidebar_hidden_menus"`
  - `var sidebarHideableRoutes = []string{...}` (20 route di atas, urut)
  - `func parseSidebarHiddenRoutes(raw any) []string` — menerima string JSON tersimpan atau `[]any`; mengembalikan slice non-nil, unik, urut sesuai `sidebarHideableRoutes`, hanya route yang diizinkan.
  - `func validateSidebarHiddenRoutes(raw any) ([]string, string)` — mengembalikan pesan error validasi (string kosong = valid). Menerima `[]any` (JSON array); `nil` → `[]string{}, ""`. Non-array → `"The sidebar hidden menus field must be an array."`. Elemen non-string → `"The sidebar hidden menus field must be an array of strings."`. Route tak dikenal → `"The sidebar hidden menus field contains an unknown route."`. Hasil unik & urut sesuai `sidebarHideableRoutes`.
  - Handler `func (h *handler) getSidebarHiddenMenus(w http.ResponseWriter, _ *http.Request)` → `200 {"data": {"hidden_routes": [...]}}`.
  - Route `GET /api/v1/settings/sidebar-hidden-menus` — hanya `RequireAuth` (di dalam group yang sudah `d.Auth.RequireAuth`), tanpa permission tambahan.

- [ ] **Step 1: Write the failing tests** in `internal/modules/settings/sidebar_menu_test.go`

```go
package settings

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"hris/internal/core"
)

func TestParseSidebarHiddenRoutesFiltersUnknownAndDuplicates(t *testing.T) {
	raw := `["/admin/attendance/import","/bukan/route","/admin/attendance/import","/admin/employees/grouping"]`
	got := parseSidebarHiddenRoutes(raw)
	want := []string{"/admin/employees/grouping", "/admin/attendance/import"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if got := parseSidebarHiddenRoutes("bukan json"); len(got) != 0 || got == nil {
		t.Fatalf("korup harus [] non-nil, got %#v", got)
	}
	if got := parseSidebarHiddenRoutes(nil); len(got) != 0 || got == nil {
		t.Fatalf("nil harus [] non-nil, got %#v", got)
	}
}

func TestValidateSidebarHiddenRoutes(t *testing.T) {
	if routes, msg := validateSidebarHiddenRoutes(nil); msg != "" || len(routes) != 0 {
		t.Fatalf("nil: routes=%v msg=%q", routes, msg)
	}
	routes, msg := validateSidebarHiddenRoutes([]any{"/admin/employees/grouping", "/admin/attendance/import"})
	if msg != "" || len(routes) != 2 {
		t.Fatalf("valid: routes=%v msg=%q", routes, msg)
	}
	if _, msg := validateSidebarHiddenRoutes("x"); msg != "The sidebar hidden menus field must be an array." {
		t.Fatalf("bukan array msg=%q", msg)
	}
	if _, msg := validateSidebarHiddenRoutes([]any{1}); msg != "The sidebar hidden menus field must be an array of strings." {
		t.Fatalf("non-string msg=%q", msg)
	}
	if _, msg := validateSidebarHiddenRoutes([]any{"/bukan/route"}); msg != "The sidebar hidden menus field contains an unknown route." {
		t.Fatalf("route asing msg=%q", msg)
	}
}

func TestSidebarHiddenMenusRouteMounted(t *testing.T) {
	routes := settingsRoutes(t)
	if !routes["GET /api/v1/settings/sidebar-hidden-menus"] {
		t.Error("route GET sidebar-hidden-menus harus terdaftar")
	}
}

func TestGetSidebarHiddenMenusDefaultsToEmptyArray(t *testing.T) {
	sqlDB, err := sql.Open("mysql", "root@tcp(127.0.0.1:1)/tidak_ada")
	if err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}),
		&gorm.Config{DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()
	h := &handler{deps: &core.Deps{DB: gdb}}
	rec := httptest.NewRecorder()
	h.getSidebarHiddenMenus(rec, httptest.NewRequest(http.MethodGet, "/api/v1/settings/sidebar-hidden-menus", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			HiddenRoutes []string `json:"hidden_routes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.HiddenRoutes == nil || len(body.Data.HiddenRoutes) != 0 {
		t.Fatalf("hidden_routes harus [] bukan null: %s", rec.Body.String())
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/modules/settings/ -run 'SidebarHidden'`
Expected: FAIL (parseSidebarHiddenRoutes / validateSidebarHiddenRoutes undefined, route belum ada)

- [ ] **Step 3: Implement in `system_settings.go`**

Tambahkan di atas file (setelah import; tambahkan `"encoding/json"` dan `"sort"` bila perlu):
- `sidebarHiddenMenusKey`, `sidebarHideableRoutes` (20 route di Global Constraints).
- `parseSidebarHiddenRoutes`: jika `raw` string → `json.Unmarshal` ke `[]string` (gagal → kosong); jika `[]any` → ambil yang string; buat `set` dari `sidebarHideableRoutes`, saring & dedupe, lalu urutkan sesuai urutan `sidebarHideableRoutes` (map route→indeks). Selalu return slice non-nil.
- `validateSidebarHiddenRoutes`: sesuai kontrak di Interfaces.
- `getSidebarHiddenMenus`: `values := h.groupValues("general")`; `routes := parseSidebarHiddenRoutes(values[sidebarHiddenMenusKey])`; balas `httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{"hidden_routes": routes}})`.

Ubah `getGeneral`: setelah `values := h.groupValues("general")`, `delete(values, sidebarHiddenMenusKey)` agar nilai mentah JSON tidak ikut respons umum.

Ubah `updateGeneral`:
- Sebelum `if !v.ok()`, cek `if raw, exists := body[sidebarHiddenMenusKey]; exists { routes, errMsg = validateSidebarHiddenRoutes(raw); if errMsg != "" { v.add(sidebarHiddenMenusKey, errMsg) } else { sidebarRoutes = routes; hasSidebar = true } }` (deklarasikan variabelnya).
- Setelah `if !v.ok() { v.send(w); return }`, di samping loop upsert 4 field: `if hasSidebar { b, _ := json.Marshal(sidebarRoutes); h.upsertSystemSetting("general", sidebarHiddenMenusKey, string(b), "string", user.ID, now) }`.
- Catatan: bila field absen, nilai tersimpan tidak disentuh.

Daftarkan route di `module.go` di dalam `r.Group` yang sudah memakai `d.Auth.RequireAuth`:
```go
r.Get("/api/v1/settings/sidebar-hidden-menus", h.getSidebarHiddenMenus)
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/modules/settings/ ./internal/config/ ./internal/updater/ ./internal/provision/`
Expected: PASS semua.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/settings/system_settings.go internal/modules/settings/module.go internal/modules/settings/sidebar_menu_test.go
git commit -m "feat(settings): simpan dan sajikan konfigurasi submenu sidebar"
```

---

### Task 2: Frontend — store, opsi menu, dan filter Sidebar

**Files:**
- Create: `web/src/utils/sidebarMenuOptions.js`
- Create: `web/src/Stores/sidebarMenu.js`
- Modify: `web/src/Layouts/Admin/Sidebar.vue`

**Interfaces:**
- Produces:
  - `web/src/utils/sidebarMenuOptions.js`:
    ```js
    export const SIDEBAR_MENU_GROUPS = [
      {
        key: 'employees',
        title: 'Data Karyawan',
        items: [
          { title: 'Daftar Karyawan', route: '/admin/employees/daftar-karyawan' },
          { title: 'Uji Query Periode', route: '/admin/employees/uji-periode' },
          { title: 'Pengelolaan Karyawan', route: '/admin/employees/pengelolaan-karyawan' },
          { title: 'Group Karyawan', route: '/admin/employees/grouping' },
          { title: 'Kelompok Kerja', route: '/admin/employees/kelompok-kerja' },
          { title: 'Kontrak Kerja', route: '/admin/employees/contracts' },
          { title: 'Kompensasi', route: '/admin/employees/kompensasi' },
          { title: 'Pengelolaan Gaji', route: '/admin/employees/salaries' },
          { title: 'Gaji Karyawan', route: '/admin/employees/gaji-karyawan' },
          { title: 'Karyawan Titipan', route: '/admin/employees/karyawan-titipan' },
          { title: 'Karyawan Extra', route: '/admin/employees/karyawan-extra' },
        ],
      },
      {
        key: 'attendance',
        title: 'Kehadiran',
        items: [
          { title: 'Import Kehadiran', route: '/admin/attendance/import' },
          { title: 'Manual Sync', route: '/admin/attendance/manual-sync' },
          { title: 'Auto Sync Kehadiran', route: '/admin/attendance/auto-sync' },
          { title: 'Hitung Lembur dan UM', route: '/admin/attendance/hitung-lebur-dan-um' },
          { title: 'Resume Kehadiran', route: '/admin/attendance/recap' },
          { title: 'Consecutive Day', route: '/admin/attendance/consecutive' },
          { title: 'Raw Finger', route: '/admin/attendance/raw-finger' },
          { title: 'Deteksi Kehadiran', route: '/admin/attendance/deteksi' },
          { title: 'Konfigurasi Kehadiran', route: '/admin/attendance/configs' },
        ],
      },
    ]
    ```
  - `web/src/Stores/sidebarMenu.js` — `useSidebarMenuStore()` dengan `{ hiddenRoutes, loaded, load, setHiddenRoutes }`. `load(force = false)` memanggil `api('/api/v1/settings/sidebar-hidden-menus')` (dari `../composables/useApi`), mengisi `hiddenRoutes` dari `res?.data?.hidden_routes` (array, default `[]`), `loaded = true`; saat error → `hiddenRoutes = []` (sidebar tetap normal). Hindari request ganda bersamaan (simpan promise in-flight). `setHiddenRoutes(routes)` menyalin array.

- [ ] **Step 1: Create the two files above.**

- [ ] **Step 2: Modify `web/src/Layouts/Admin/Sidebar.vue`**

- Import `useSidebarMenuStore` dan `onMounted` dari `vue`.
- `const sidebarMenu = useSidebarMenuStore()`; `onMounted(() => { sidebarMenu.load() })`.
- Di `menuItems` computed, di dalam filter children, tambahkan `if (sidebarMenu.hiddenRoutes.includes(child.route)) return false` sebelum cek `canOpen(child)`.

- [ ] **Step 3: Build check**

Run: `cd web && npm run build`
Expected: build sukses.

- [ ] **Step 4: Commit**

```bash
git add web/src/utils/sidebarMenuOptions.js web/src/Stores/sidebarMenu.js web/src/Layouts/Admin/Sidebar.vue
git commit -m "feat(sidebar): saring submenu sesuai konfigurasi"
```

---

### Task 3: Frontend — UI pengaturan di tab Umum

**Files:**
- Modify: `web/src/Pages/Admin/Settings/Partials/GeneralSettings.vue`

**Interfaces:**
- Consumes: `SIDEBAR_MENU_GROUPS` dari `../../../../utils/sidebarMenuOptions`, `useSidebarMenuStore` dari `../../../../Stores/sidebarMenu`.

- [ ] **Step 1: Update `GeneralSettings.vue`**

- Import `SIDEBAR_MENU_GROUPS` dan `useSidebarMenuStore`; `const sidebarMenu = useSidebarMenuStore()`.
- `onMounted`: panggil `fetchSettings()` dan `sidebarMenu.load()`.
- Tambahkan `sidebar_hidden_menus: []` di `form`.
- `toggleEdit`: saat mulai edit, `form.sidebar_hidden_menus = [...sidebarMenu.hiddenRoutes]` (selain `Object.assign(form, generalSettings)`).
- `save`: kirim `{ ...form }` (sudah mencakup `sidebar_hidden_menus`); setelah sukses `sidebarMenu.setHiddenRoutes(form.sidebar_hidden_menus)` agar sidebar langsung menyesuaikan.
- Template: tambahkan `BaseCard` kedua di bawah kartu pengaturan umum (di dalam `<div class="space-y-6">`), judul "Menu Sidebar", deskripsi singkat bahwa pilihan berlaku untuk sidebar admin (submenu tersembunyi tetap bisa diakses lewat URL).
  - Mode lihat (`!isEditing`): untuk tiap grup di `SIDEBAR_MENU_GROUPS`, tampilkan daftar item dengan penanda "Tampil" / "Disembunyikan" (cek `sidebarMenu.hiddenRoutes.includes(item.route)`), atau ringkasan jumlah (mis. "11 dari 11 tampil").
  - Mode edit: checkbox per item, `v-model="form.sidebar_hidden_menus"` dengan `:value="item.route"`; centang = tampil. Agar lebih jelas, gunakan `:checked="!form.sidebar_hidden_menus.includes(item.route)"` + `@change` toggle route, sehingga model tetap berisi daftar yang **disembunyikan**. Label memakai gaya checkbox yang ada (`class="mt-0.5 rounded border-(--border-soft) text-(--primary) focus:ring-(--primary)"`).
  - Tombol Simpan Perubahan yang ada tetap di kartu pertama; tombol `save` juga dapat ditambahkan di kartu kedua agar perubahan menu bisa disimpan langsung (keduanya memanggil `save()`).

- [ ] **Step 2: Build check**

Run: `cd web && npm run build`
Expected: build sukses.

- [ ] **Step 3: Commit**

```bash
git add web/src/Pages/Admin/Settings/Partials/GeneralSettings.vue
git commit -m "feat(settings): tambah pengaturan submenu sidebar di tab Umum"
```
