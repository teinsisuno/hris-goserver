# Hitung Lembur dan UM Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Membangun halaman `/admin/attendance/hitung-lembur-dan-um` dengan tab work base, tab group di atas tabel, dan satu offcanvas Pengaturan lima tab, lalu menyambungkannya ke lima record `attendance_configs` dan filter group di server.

**Architecture:** Halaman baru berdampingan dengan halaman lama (`OvertimeCalculation` ditandai DEPRECATED, tidak dihapus). Fase UI memakai composable mock dengan kontrak `load(page)`/`save(page, config)`; fase backend mengganti isi composable ke API config generik dan menambahkan filter `group_label` + `group_codes[]` ke ringkasan serta dua export. Engine kalkulasi tidak disentuh.

**Tech Stack:** Vue 3 + Vite, komponen internal (`Offcanvas`, `PageTabs`, `BaseButton`, `BaseCard`, `DataTable`, `Badge`), Go `chi`, GORM raw SQL, MySQL, `excelize`.

**Spec:** `docs/superpowers/specs/2026-11-24-hitung-lembur-dan-um-design.md`

## Scope

Rencana ini mengerjakan **Fase UI (mock)** dan **Fase backend** dari spec §12. **Fase engine tidak dikerjakan**: rumus `rule_1`–`rule_special`, template uang, dan migrasi config lama masih terbuka (spec §14). Tidak ada perubahan pada engine, tidak ada penghapusan halaman lama.

## Global Constraints

- **Jangan commit/push** kecuali diminta user. Setiap task berhenti di verifikasi, bukan commit.
- Lima page key config: `hitung-lembur-general`, `hitung-lembur-group`, `hitung-lembur-um-ov`, `hitung-lembur-kalkulasi-ov`, `hitung-lembur-rate-um`. Satu tab = satu record; jangan gabung.
- Permission tidak diubah: route & tombol hitung `calculate overtime`; baca config & group `view attendances`; tulis config `manage attendance configs`; pola kerja `view work patterns`; karyawan `view employees`.
- Filter group di server memakai **label + kode**. `group_codes[]` kosong atau `group_label` kosong berarti **tanpa filter** (perilaku lama).
- Filter group diterapkan sebelum `COUNT(*)` dan sebelum paginasi, dan memakai query yang sama di ringkasan + Export Excel + Export Roster.
- Tab group hanya menyaring tampilan; tombol Hitung Lembur dan Hitung Uang Makan & Lembur tetap memproses seluruh work base.
- `0` pada toleransi/maks lembur berarti "tanpa batas"/"pakai toleransi shift" — jangan diubah menjadi null.
- Jangan hardcode label group di komponen; label selalu dari dropdown, nilai awal hanya `MANAJEMEN GAJI` / `PERHITUNGAN`.
- Config disimpan per label (`by_label`); mengganti label tidak boleh menghapus config label lain.
- Offcanvas: perpindahan tab tidak menyimpan otomatis; perubahan belum tersimpan dipertahankan selama offcanvas terbuka dan diberi penanda.
- Halaman lama tetap terdaftar di router selama fase ini dan tetap bisa dibuka.
- UI mengikuti kelas `ui-*` dan komponen yang sudah ada (`Offcanvas.vue`, `PageTabs.vue`, `BaseButton.vue`). File `uistyle.md` tidak ada di repo; acuannya komentar komponen + halaman Sync Kehadiran.
- Import lintas folder memakai alias `@/` (mis. `@/Components/Offcanvas.vue`, `@/composables/useApi`, `@/Stores/notification`), seperti `OvertimeCalculation/Index.vue`.

## Review Focus

1. **Filter bocor antar-label** — kode group yang sama pada label berbeda tidak boleh ikut. Filter wajib `g.group_label = ? AND g.code IN (...)`. Test: `TestOvertimeGroupFilterScopesByLabelAndCodes`.
2. **Parameter group kosong mengubah perilaku lama** — tanpa `group_label`/`group_codes[]`, ringkasan harus identik dengan sebelumnya. Test: `TestOvertimeGroupFilterEmptyInput`.
3. **Total & jumlah halaman salah saat filter aktif** — filter harus masuk ke query `COUNT(*)`, bukan hanya query daftar. Verifikasi manual di Task 11 (butuh DB).
4. **Satu tab menghapus record tab lain** — `prepareForSave` harus mempertahankan label lain di `by_label`, dan menyimpan satu page tidak boleh menyentuh page lain. Test: cek node di Task 2 Step 1 (`by_label.A` tetap utuh saat label aktif `B`).
5. **Angka negatif/NaN masuk config** — semua input menit/rupiah di-clamp `>= 0` dan dibulatkan sebelum disimpan. Test: cek `clamp` di Task 2 Step 1.
6. **Permission kurang membuat halaman crash** — tanpa `view work patterns`/`view employees`, tab menampilkan pesan dan mode baca; tanpa `view attendances`, offcanvas menampilkan pesan izin. Verifikasi manual di Task 7 dan Task 15.

---

## File Structure

```
web/src/Pages/Admin/Attendance/HitungLemburDanUm/
  Index.vue                          halaman utama (work base, group tabs, tabel, hitung, export)
  Detail.vue                         salinan Detail lama dengan URL baru
  Components/
    SettingsOffcanvas.vue            shell 5 tab, draft, dirty, simpan per tab
    GeneralTab.vue                   toleransi, maks lembur, insentif per label
    GroupTab.vue                     tab group per label (pola SyncKehadiranSettingsOffcanvas)
    UmOvTab.vue                      baris group × UM/OV/UM Khusus/OV Khusus × hari
    KalkulasiOvTab.vue               pola kerja × P/S/ML → rule
    RateUmTab.vue                    KABAG/KASHIFT/ALLIN × 5 kolom + pemilih karyawan
  composables/
    settingsDefaults.js              SETTINGS_PAGES, defaults, normalize, prepareForSave
    useMockSettings.js               fase UI: localStorage (diganti di Task 13)
    useSettingsConfig.js             fase backend: API config (dibuat di Task 13)

internal/modules/attendance/
  util.go                            + 5 case di defaultsFor
  util_test.go                       test defaults
  overtime_group_filter.go           helper filter label+kode (baru)
  overtime_group_filter_test.go      test helper (baru)
  overtime.go                        filter di prepareOvertimeSummary
  exports.go                         filter di 2 export

web/src/router/index.js              route + ROUTE_PERMISSIONS
web/src/Layouts/Admin/Sidebar.vue    menu Kehadiran
scripts/pages.json                   daftar halaman
web/src/Pages/Admin/Attendance/OvertimeCalculation/{Index,Detail}.vue   header DEPRECATED
```

---

## Phase 1 — UI (mock)

### Task 1: Route baru, halaman shell, dan penanda halaman lama

**Files:**
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Index.vue`
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Detail.vue`
- Modify: `web/src/router/index.js:38-39` (imports), `:203-204` (routes), `:393-394` (ROUTE_PERMISSIONS)
- Modify: `web/src/Layouts/Admin/Sidebar.vue:99`
- Modify: `scripts/pages.json`
- Modify: `web/src/Pages/Admin/Attendance/OvertimeCalculation/Index.vue` (header), `Detail.vue` (header)

**Interfaces:**
- Produces: route names `attendance.hitung-lembur-dan-um` dan `attendance.hitung-lembur-dan-um.detail`; folder halaman baru yang dipakai semua task berikutnya.

- [ ] **Step 1: Salin halaman lama ke folder baru**

Salin `OvertimeCalculation/Index.vue` → `HitungLemburDanUm/Index.vue` dan `OvertimeCalculation/Detail.vue` → `HitungLemburDanUm/Detail.vue`. Pada salinan:

- Judul halaman menjadi `Hitung Lembur dan UM`.
- Hapus tombol **Kebijakan** dan **Setting Kalkulasi**, modal `BaseModal`, blok `Teleport`, `usePageSetting`, `POLICY_DEFAULTS`, dan seluruh state policy (`employeeGroups`, `policyGroups`, `policyEmployees`, `HELPER_OPTIONS`, `RULE_*`, `POSITION_*`, `TECHNICIAN_DAYS`, `DAY_LABELS`, `fetchPolicyGroups`, `fetchPolicyEmployees`). Ganti dengan satu tombol **Pengaturan** (belum fungsional; `@click="settingsOpen = true"` dengan `const settingsOpen = ref(false)`).
- Semua URL internal (`Detail` link, tombol kembali di Detail, `getNavigationUrl`) memakai `/admin/attendance/hitung-lembur-dan-um`.
- Di `Detail.vue`, tombol kembali mengarah ke `/admin/attendance/hitung-lembur-dan-um?...`.

- [ ] **Step 2: Daftarkan route**

Di `web/src/router/index.js`, tambah import:

```js
const HitungLemburDanUmIndex = () => import('../Pages/Admin/Attendance/HitungLemburDanUm/Index.vue')
const HitungLemburDanUmDetail = () => import('../Pages/Admin/Attendance/HitungLemburDanUm/Detail.vue')
```

Tambah dua route tepat setelah route `overtime-calculation` (halaman lama tetap):

```js
{ path: 'attendance/hitung-lembur-dan-um', name: 'attendance.hitung-lembur-dan-um', component: HitungLemburDanUmIndex, meta: { title: 'Hitung Lembur dan UM' } },
{ path: 'attendance/hitung-lembur-dan-um/:id', name: 'attendance.hitung-lembur-dan-um.detail', component: HitungLemburDanUmDetail, meta: { title: 'Detail Hitung Lembur dan UM' } },
```

Tambah di `ROUTE_PERMISSIONS`:

```js
'attendance.hitung-lembur-dan-um': { permission: 'calculate overtime' },
'attendance.hitung-lembur-dan-um.detail': { permission: 'calculate overtime' },
```

- [ ] **Step 3: Sidebar dan pages.json**

`Sidebar.vue` baris menu Kehadiran: ganti `title: 'Hitung Lembur'` → `title: 'Hitung Lembur dan UM'` dan `route` → `/admin/attendance/hitung-lembur-dan-um` (permission tetap `calculate overtime`).

`scripts/pages.json`: tambah `"/admin/attendance/hitung-lembur-dan-um"` setelah `"/admin/attendance/consecutive"` (daftar tetap alfabetis; entri lama tetap).

- [ ] **Step 4: Tandai halaman lama DEPRECATED**

Sisipkan di baris pertama kedua file lama:

```html
<!-- DEPRECATED — digantikan HitungLemburDanUm. Dipertahankan sampai fase engine;
     jangan tambah fitur di sini. -->
```

- [ ] **Step 5: Verifikasi**

Run: `cd web && npm run build`
Expected: build sukses, tidak ada error import.

Run: `grep -n "overtime-calculation" web/src/router/index.js`
Expected: route lama masih ada (2 baris) dan route baru ada (2 baris).

Manual: buka `/admin/attendance/hitung-lembur-dan-um` — tab work base, filter periode, tabel rekap, dan 4 tombol (Pengaturan, Hitung Lembur, Hitung Uang Makan & Lembur, Export Excel, Export Roster) tampil. Buka `/admin/attendance/overtime-calculation` — halaman lama masih berfungsi.

---

### Task 2: Defaults, normalisasi, dan mock composable

**Files:**
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/composables/settingsDefaults.js`
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/composables/useMockSettings.js`

**Interfaces:**
- Produces:
  - `SETTINGS_PAGES = { general, group, umOv, kalkulasiOv, rateUm }` (nilai = string page key)
  - `SETTINGS_DEFAULTS[pageKey]`
  - `normalizeSettings(pageKey, cfg) -> object` (deep-fill defaults)
  - `prepareForSave(pageKey, draft, ctx = {}) -> object` (`ctx.patterns` untuk kalkulasi OV)
  - `useMockSettings() -> { load(pageKey): Promise<object>, save(pageKey, config): Promise<{success, message}> }`

- [ ] **Step 1: Tulis cek gagal (node)**

Run:

```bash
cd web && node --input-type=module -e "import('./src/Pages/Admin/Attendance/HitungLemburDanUm/composables/settingsDefaults.js').then(m => { const d = m.normalizeSettings(m.SETTINGS_PAGES.general, {}); if (d.max_overtime_minutes.saturday !== 0) throw new Error('default'); const g = m.prepareForSave(m.SETTINGS_PAGES.general, { late_tolerance_minutes: -5, max_overtime_minutes: { workday: '12.9', saturday: '', sunday_holiday: -1 }, incentive_group_label: 'X', incentive_by_label: { X: ['A', 'A', ''] } }); if (g.late_tolerance_minutes !== 0 || g.max_overtime_minutes.workday !== 12 || g.incentive_by_label.X.join(',') !== 'A') throw new Error('clamp'); const grp = m.prepareForSave(m.SETTINGS_PAGES.group, { source_group_label: 'B', by_label: { A: [{ id: '1', name: 'x', codes: ['X'] }], B: [{ id: '2', name: 'y', codes: ['Y', 'Y'] }] } }); if (grp.by_label.A.length !== 1 || grp.by_label.B[0].codes.length !== 1) throw new Error('labels'); const r = m.prepareForSave(m.SETTINGS_PAGES.kalkulasiOv, { rules: { OS: { P: 'rule_1' } } }, { patterns: [{ code: 'OS' }, { code: 'NS' }] }); if (r.rules.OS.S !== 'rule_2' || r.rules.NS.P !== 'rule_2') throw new Error('rules'); console.log('ok') })"
```

Expected: FAIL — `Cannot find module ... settingsDefaults.js`.

- [ ] **Step 2: Implement `settingsDefaults.js`**

Ekspor konstanta:

```js
export const SETTINGS_PAGES = {
  general: 'hitung-lembur-general',
  group: 'hitung-lembur-group',
  umOv: 'hitung-lembur-um-ov',
  kalkulasiOv: 'hitung-lembur-kalkulasi-ov',
  rateUm: 'hitung-lembur-rate-um',
}
export const RULE_OPTIONS = ['rule_1', 'rule_2', 'rule_3', 'rule_special']
export const SHIFT_FAMILIES = ['P', 'S', 'ML']
export const UM_OV_ENTITLEMENTS = ['um', 'ov', 'um_khusus', 'ov_khusus']
export const UM_OV_DAYS = ['workday', 'saturday', 'sunday_holiday']
export const RATE_ROWS = ['KABAG', 'KASHIFT', 'ALLIN']
export const RATE_DAYS = ['weekday', 'sabtu_dua', 'sabtu_full', 'minggu_half', 'minggu_full']
```

`SETTINGS_DEFAULTS` — nilainya harus sama dengan `defaultsFor` di Task 9:

```js
{
  'hitung-lembur-general': {
    late_tolerance_minutes: 0,
    max_overtime_minutes: { workday: 0, saturday: 0, sunday_holiday: 0 },
    incentive_group_label: 'MANAJEMEN GAJI',
    incentive_by_label: {},
  },
  'hitung-lembur-group': { source_group_label: 'MANAJEMEN GAJI', by_label: {} },
  'hitung-lembur-um-ov': { source_group_label: 'PERHITUNGAN', by_label: {} },
  'hitung-lembur-kalkulasi-ov': { rules: {} },
  'hitung-lembur-rate-um': {
    rates: {
      KABAG:   { weekday: 15000, sabtu_dua: 55000, sabtu_full: 110000, minggu_half: 110000, minggu_full: 220000 },
      KASHIFT: { weekday: 15000, sabtu_dua: 52522, sabtu_full: 105000, minggu_half: 105000, minggu_full: 210000 },
      ALLIN:   { weekday: 15000, sabtu_dua: 50000, sabtu_full: 100000, minggu_half: 100000, minggu_full: 200000 },
    },
    bucket_members: { KABAG: [], KASHIFT: [] },
  },
}
```

`normalizeSettings`: clone default (JSON), lalu deep-merge `cfg` — objek biasa di-merge rekursif, array dan skalar menggantikan. Abaikan `cfg` yang bukan objek.

`prepareForSave`:
- `minutes(v)` = `Math.max(0, Math.floor(Number(v) || 0))`; `money(v)` = `Math.max(0, Number(v) || 0)`.
- `general`: clamp tiga kolom maks lembur + toleransi; `incentive_group_label` string; `incentive_by_label` hanya array string unik non-kosong.
- `group`: `source_group_label` string; `by_label` → tiap tab `{ id: String, name: trim + slice(0,100), codes: unik non-kosong }`; label lain dipertahankan.
- `umOv`: `by_label` → `{ code, entitlement ∈ ['', 'um','ov','um_khusus','ov_khusus'], days: { workday,saturday,sunday_holiday: Boolean } }`; nilai lama `khusus` dipetakan ke `um_khusus`; label lain dipertahankan.
- `kalkulasiOv`: mulai dari `draft.rules` yang ada; untuk setiap `code` di `ctx.patterns`, tulis `{ P,S,ML }` dengan nilai valid atau `rule_2`. Pola yang tidak tampil dipertahankan.
- `rateUm`: tiga baris × lima kolom `money`; `bucket_members` = array angka unik untuk `KABAG`/`KASHIFT`.

- [ ] **Step 3: Jalankan cek (harus lulus)**

Run perintah Step 1.
Expected: `ok`.

- [ ] **Step 4: Implement `useMockSettings.js`**

Stateless, tanpa import Vue:

```js
const KEY = (page) => `hitung-lembur-dan-um:${page}`

export function useMockSettings() {
  async function load(page) {
    let stored = {}
    try { stored = JSON.parse(localStorage.getItem(KEY(page)) || '{}') } catch {}
    return normalizeSettings(page, stored)
  }
  async function save(page, config) {
    try { localStorage.setItem(KEY(page), JSON.stringify(config)) } catch {}
    return { success: true, message: 'Pengaturan tersimpan (mode mock).' }
  }
  return { load, save }
}
```

- [ ] **Step 5: Verifikasi**

Run: `cd web && npm run build`
Expected: sukses.

---

### Task 3: Offcanvas shell + Tab General

**Files:**
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/SettingsOffcanvas.vue`
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/GeneralTab.vue`
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Index.vue`

**Interfaces:**
- Consumes: `SETTINGS_PAGES`, `SETTINGS_DEFAULTS`, `normalizeSettings`, `prepareForSave` dari Task 2.
- Produces:
  - `SettingsOffcanvas.vue` props `{ show: Boolean }`, emits `close` dan `saved` (`{ page, config }`).
  - `GeneralTab.vue` props `{ draft: Object, groupLabels: Array, groupMasters: Array, disabled: Boolean }`; memutasi `draft` (nested), tanpa emit.

- [ ] **Step 1: Bangun `SettingsOffcanvas.vue`**

Struktur:

- `Offcanvas :show="show" title="Pengaturan Hitung Lembur dan UM" subtitle="General · Group · UM-OV · Kalkulasi OV · Rate UM" size="lg" @close="close"`.
- State: `activeTab = 'general'`, `drafts` (reactive, satu objek per tab), `snapshots` (JSON string per tab), `isLoading`, `loadError`, `isSaving`, `saveMsg`.
- `TABS` = lima entri `{ key, page, label }` memakai `SETTINGS_PAGES`.
- `dirty(key)` = `JSON.stringify(drafts[key]) !== snapshots[key]`.
- `loadAll()` dipanggil saat `show` berubah `true`: jika `!canView` (`view attendances`) set `loadError` pesan izin dan berhenti; selain itu `Promise.all(TABS.map(t => settings.load(t.page)))`, isi `drafts[t.key]`, set `snapshots[t.key]`.
- `saveActive()`: jika `!canEdit` (`manage attendance configs`) atau tidak dirty → return; `const payload = prepareForSave(active.page, drafts[active.key], { patterns: patterns.value })`; `await settings.save(active.page, payload)`; `drafts[active.key] = payload`; `snapshots[active.key] = JSON.stringify(payload)`; `notification.success(res.message)`; `emit('saved', { page: active.page, config: payload })`.
- Tab bar: lima tombol `ui-btn ui-btn-sm` dalam `grid grid-cols-5 gap-1 p-1 rounded-md bg-(--bg-elevated)`; tab aktif `ui-btn-primary`, lainnya `ui-btn-ghost`; tambahkan titik penanda `<span v-if="dirty(t.key)">•</span>`.
- Body: `GeneralTab` untuk `general`; placeholder `div.ui-empty` "Tab … segera" untuk empat tab lain sampai task berikutnya.
- Footer: `BaseButton ghost` "Tutup" + `BaseButton primary` "Simpan" `:disabled="!canEdit || !dirty(activeTab)"` `:loading="isSaving"`.
- Pesan `!canEdit`: "Butuh izin manage attendance configs untuk mengubah pengaturan."

- [ ] **Step 2: Bangun `GeneralTab.vue`**

- Input menit: `late_tolerance_minutes`, `max_overtime_minutes.workday`, `.saturday`, `.sunday_holiday` — `type="number" min="0" step="1" inputmode="numeric"`, `v-model.number`.
- Dropdown `incentive_group_label` berisi `groupLabels`; jika nilai tersimpan tidak ada di daftar, tambahkan sebagai opsi pertama agar config tidak diam-diam berubah.
- Daftar checkbox = `groupMasters.filter(m => m.group_label === draft.incentive_group_label)`; `v-model` ke computed `incentiveCodes` dengan getter `draft.incentive_by_label[label] || []` dan setter `draft.incentive_by_label[label] = value`. Checkbox tercentang = manual (tidak ambil dari `employee_salary`).
- Teks bantuan: "Perubahan tersimpan, tetapi baru memengaruhi hasil hitung setelah engine diperbarui."
- Semua kontrol `:disabled="disabled"`.

- [ ] **Step 3: Sambungkan ke Index**

Di `Index.vue`: import `SettingsOffcanvas`, render `<SettingsOffcanvas :show="settingsOpen" @close="settingsOpen = false" @saved="onSettingsSaved" />`. Untuk sementara `onSettingsSaved` hanya menutup pesan (akan dipakai Task 8).

- [ ] **Step 4: Verifikasi**

Run: `cd web && npm run build`
Expected: sukses.

Manual: buka halaman → Pengaturan → isi toleransi 15, centang satu group, klik tab Group lalu kembali ke General → nilai 15 dan centang masih ada; tombol Simpan aktif hanya saat ada perubahan; tutup tanpa simpan lalu buka lagi → kembali ke nilai tersimpan.

---

### Task 4: Tab Group

**Files:**
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/GroupTab.vue`
- Modify: `SettingsOffcanvas.vue` (render tab, fetch group labels/masters)

**Interfaces:**
- Consumes: `GroupTab` props `{ draft: Object, groupLabels: Array, groupMasters: Array, disabled: Boolean }`.
- Produces: record `hitung-lembur-group` berbentuk `{ source_group_label, by_label: { [label]: [{ id, name, codes }] } }`.

- [ ] **Step 1: Implement `GroupTab.vue`**

Pola sama dengan tab **Group** di `SyncKehadiranSettingsOffcanvas.vue`:

- Dropdown `source_group_label` (opsi `groupLabels`, nilai tersimpan tetap ditampilkan walau tidak ada di daftar).
- `tabs = computed({ get: () => draft.by_label[label] || [], set: (v) => { draft.by_label[label] = v } })`.
- Daftar kode label: `groupMasters.filter(m => m.group_label === label)`; klik kode → tempel ke tab aktif (cegah duplikat).
- Input nama tab baru (maks 100) + tombol Tambah; `id = 'view-' + Date.now().toString(36)`.
- Tiap tab: input nama (maks 100), tombol hapus, jumlah kode; klik tab → aktif.
- Panel isi tab aktif: chip kode + tombol lepas.
- Ganti label tidak menghapus tab label lain (semua ada di `draft.by_label`).

- [ ] **Step 2: Fetch group options di offcanvas**

Saat `show` menjadi true dan `canView`, jalankan `get('/api/v1/attendance/manual-sync/groups')`; simpan `labels` dan `masters`. Gagal → `groupsError = 'Daftar group tidak dapat dimuat.'` (tab tetap tampil, dropdown kosong).

- [ ] **Step 3: Verifikasi**

Run: `cd web && npm run build`

Manual: Pengaturan → Group → buat tab "Jakarta" pada label MANAJEMEN GAJI, tempel kode JAKARTA; ganti label ke PERHITUNGAN lalu kembali → tab "Jakarta" masih ada. Simpan, tutup, buka lagi → tab tetap ada.

---

### Task 5: Tab UM-OV

**Files:**
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/UmOvTab.vue`
- Modify: `SettingsOffcanvas.vue`

**Interfaces:**
- Consumes: props `{ draft, groupLabels, groupMasters, disabled }`.
- Produces: record `{ source_group_label, by_label: { [label]: [{ code, entitlement, days }] } }` dengan `entitlement ∈ ['', 'um','ov','um_khusus','ov_khusus']`; `''` berarti belum diberi hak; nilai lama `khusus` menjadi `um_khusus`.

- [ ] **Step 1: Implement `UmOvTab.vue`**

- Dropdown label sumber (default `PERHITUNGAN`).
- Baris = `groupMasters.filter(m => m.group_label === label)`, urut kode.
- Kolom: `Group Name` | `Jenis hak` | `WORKDAY` | `SABTU` | `MINGGU/LIBUR`.
- Select per baris: opsi `''` (— belum diatur —), `um`, `ov`, `um_khusus` (UM Khusus), `ov_khusus` (OV Khusus).
- Checkbox hari per baris.
- **Jangan** membuat baris untuk semua group saat tab dibuka (akan menandai dirty palsu). Baca nilai dari `row = (draft.by_label[label] || []).find(r => r.code === m.code)`; fallback tampilan `{ entitlement: '', days: { workday: true, saturday: true, sunday_holiday: true } }`.
- Saat select/checkbox berubah, `upsertRow(code, patch)` membuat/mengubah baris di `draft.by_label[label]`.
- Teks bantuan: "Group tanpa pilihan dianggap belum diberi hak. `UM Khusus` / `OV Khusus` untuk teknisi (perkalian)."

- [ ] **Step 2: Verifikasi**

Run: `cd web && npm run build`

Manual: Pengaturan → UM-OV → pilih satu group `OV` dan matikan SABTU; ganti label lalu kembali → pilihan tetap. Group yang tidak disentuh tetap "— belum diatur —" dan tidak menandai tab dirty saat dibuka.

---

### Task 6: Tab Kalkulasi OV

**Files:**
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/KalkulasiOvTab.vue`
- Modify: `SettingsOffcanvas.vue` (fetch pola kerja + kirim `patterns` ke `prepareForSave`)

**Interfaces:**
- Consumes: props `{ draft, patterns: Array, loading: Boolean, error: String, disabled: Boolean }`; `patterns` = `[{ id, code, name, employee_type, work_pattern_type, is_active }]`.
- Produces: record `{ rules: { [patternCode]: { P, S, ML } } }`.

- [ ] **Step 1: Fetch pola kerja**

Di offcanvas: jika `auth.can('view work patterns')`, `get('/api/schedule/work-patterns')`, simpan `res.data` yang `is_active !== false`, urut `code`. Gagal/izin kurang → `patternsError` berisi pesan; tab mode baca.

- [ ] **Step 2: Implement `KalkulasiOvTab.vue`**

- Tabel: baris pola (kode + nama + tipe; tipe = `work_pattern_type?.label || work_pattern_type?.name || employee_type`), kolom `P`, `S`, `ML`.
- Sel: `<select>` berisi `RULE_OPTIONS`; nilai `draft.rules[code]?.[family] || 'rule_2'`.
- `@change` menulis `draft.rules[code] = { ...(draft.rules[code] || {}), [family]: value }` (tidak mengisi semua sel saat dibuka → tidak dirty palsu).
- Tidak ada hardcode pemetaan; `rule_2` hanya default tampilan.
- Catatan: "Mekanisme menit tetap SHIFT/LONGSHIFT tidak ditampilkan di halaman baru."

- [ ] **Step 3: Verifikasi**

Run: `cd web && npm run build`

Manual: Pengaturan → Kalkulasi OV → baris pola kerja aktif muncul; ubah satu sel ke `rule_3`; simpan; buka lagi → `rule_3` bertahan dan sel lain tetap default `rule_2`. Dengan user tanpa `view work patterns`, tab menampilkan pesan dan select nonaktif.

---

### Task 7: Tab Rate UM

**Files:**
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/RateUmTab.vue`
- Modify: `SettingsOffcanvas.vue` (fetch karyawan)

**Interfaces:**
- Consumes: props `{ draft, employees: Array, loading: Boolean, error: String, disabled: Boolean }`; `employees` = `[{ id, employee_code, name }]`.
- Produces: record `{ rates: { KABAG, KASHIFT, ALLIN }, bucket_members: { KABAG: number[], KASHIFT: number[] } }`.

- [ ] **Step 1: Fetch karyawan**

Di offcanvas: jika `auth.can('view employees')`, ambil `/api/v1/employees?all_work_bases=1&per_page=100&page=N` sampai `meta.last_page`, maksimal 10 halaman (salin loop dari `OvertimeCalculation/Index.vue:1132-1155`). Gagal/izin kurang → `employeesError`; tab mode baca.

- [ ] **Step 2: Implement `RateUmTab.vue`**

- Tabel nominal: baris `RATE_ROWS`, kolom `RATE_DAYS`; input `type="number" min="0" step="1"` `v-model.number`.
- Label kolom: weekday, Sabtu 2, Sabtu penuh, Minggu ½, Minggu penuh.
- Dua `<select multiple size="5">` untuk `KABAG` dan `KASHIFT`, opsi `employees`, `v-model="draft.bucket_members[bucket]"` (nilai id angka).
- Catatan: "Karyawan di luar KABAG/KASHIFT otomatis ALLIN."
- Dengan `employeesError`, pemilih diganti pesan dan tabel tetap dapat diedit.

- [ ] **Step 3: Verifikasi**

Run: `cd web && npm run build`

Manual: Pengaturan → Rate UM → ubah nominal KASHIFT weekday, pilih 2 karyawan KABAG, simpan, buka lagi → nilai dan pilihan bertahan. Tanpa `view employees`, muncul pesan izin tetapi nominal masih bisa diubah.

---

### Task 8: Tab group di atas tabel + filter sisi klien sementara

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Index.vue`

**Interfaces:**
- Consumes: `SETTINGS_PAGES.group`, `normalizeSettings`, `useMockSettings`.
- Produces: `activeGroupTab` (default `'all'`), `groupTabItems`, `activeGroupCodes`, `groupSettings`; event `saved` dari offcanvas memperbarui tab.

- [ ] **Step 1: Muat config group dan render tab**

- `const settings = useMockSettings()`, `groupSettings = ref(normalizeSettings(SETTINGS_PAGES.group, {}))`, `activeGroupTab = ref('all')`.
- `fetchGroupSettings()` pada `onMounted`, catch → defaults.
- `groupTabItems = computed(() => [{ key: 'all', label: 'Semua' }, ...((groupSettings.value.by_label?.[groupSettings.value.source_group_label]) || []).map(t => ({ key: t.id, label: t.name }))])`.
- Render tepat di bawah toolbar: `<PageTabs v-model="activeGroupTab" :tabs="groupTabItems" />` (tanpa `query`; `?tab=` sudah dipakai work base). **Selalu** tampil, karena tab **Semua** harus selalu ada.
- `onSettingsSaved({ page, config })`: jika `page === SETTINGS_PAGES.group`, set `groupSettings.value = config`; jika tab aktif hilang → `activeGroupTab = 'all'`.
- `watch(activeGroupTab, () => fetchData(1))`.

- [ ] **Step 2: Filter sisi klien sementara**

- `employeeGroupCodes = ref({})`; `fetchEmployeeGroupCodes()` memanggil `/api/v1/attendance/prepare/employee-groups` (hanya jika `auth.can('view attendances')`), simpan `res.masters`.
- `activeGroupCodes` = kode tab aktif; `'all'` → `[]`.
- `displayEmployees = computed(...)` menyaring `employees` berdasarkan `employeeGroupCodes[emp.id]` yang beririsan dengan `activeGroupCodes`; tanpa kode → semua.
- `DataTable :items="displayEmployees"`.
- Jika `activeGroupTab !== 'all'`, tampilkan `p class="ui-help"`: "Filter tab group sementara diterapkan per halaman; filter server menyusul di fase backend."
- Jangan ubah `fetchData`, export, atau tombol Hitung.

- [ ] **Step 3: Verifikasi**

Run: `cd web && npm run build`

Manual: buat tab "Jakarta" (Task 4), kembali ke halaman → tab "Semua | Jakarta" tampil; klik Jakarta → hanya baris dengan kode JAKARTA pada halaman itu tampil dan catatan sementara muncul; klik Semua → semua baris kembali. Tombol Hitung Lembur tetap memproses seluruh work base (banner hasil tidak berubah karena tab).

---

## Phase 2 — Backend dan penyambungan

### Task 9: Lima default config + test Go

**Files:**
- Modify: `internal/modules/attendance/util.go:350-401` (`defaultsFor`)
- Create: `internal/modules/attendance/util_test.go`

**Interfaces:**
- Produces: `defaultsFor(page)` mengembalikan bentuk record untuk lima page key; dipakai `pageConfig` dan `GET /api/v1/attendance/configs/{page}`.

- [ ] **Step 1: Tulis test gagal**

`util_test.go`:

```go
func TestDefaultsForHitungLemburPages(t *testing.T) {
    cases := map[string][]string{
        "hitung-lembur-general":      {"late_tolerance_minutes", "max_overtime_minutes", "incentive_group_label", "incentive_by_label"},
        "hitung-lembur-group":        {"source_group_label", "by_label"},
        "hitung-lembur-um-ov":        {"source_group_label", "by_label"},
        "hitung-lembur-kalkulasi-ov": {"rules"},
        "hitung-lembur-rate-um":      {"rates", "bucket_members"},
    }
    for page, keys := range cases {
        cfg := defaultsFor(page)
        for _, k := range keys {
            if _, ok := cfg[k]; !ok {
                t.Errorf("%s: missing key %q", page, k)
            }
        }
    }
}
```

Tambahan `TestDefaultsForRateUmLegacyRates` (cek `rates.ALLIN.weekday == 15000`, `minggu_full == 200000`, `bucket_members.KASHIFT` ada) dan `TestDefaultsForUnknownPage` (`len(defaultsFor("nope")) == 0`).

- [ ] **Step 2: Jalankan test (gagal)**

Run: `go test ./internal/modules/attendance -run TestDefaultsFor -v`
Expected: FAIL — key tidak ditemukan.

- [ ] **Step 3: Implement lima case**

Tambahkan ke `switch page`:

```go
case "hitung-lembur-general":
    return map[string]any{
        "late_tolerance_minutes": 0,
        "max_overtime_minutes":   map[string]any{"workday": 0, "saturday": 0, "sunday_holiday": 0},
        "incentive_group_label":  "MANAJEMEN GAJI",
        "incentive_by_label":     map[string]any{},
    }
case "hitung-lembur-group":
    return map[string]any{"source_group_label": "MANAJEMEN GAJI", "by_label": map[string]any{}}
case "hitung-lembur-um-ov":
    return map[string]any{"source_group_label": "PERHITUNGAN", "by_label": map[string]any{}}
case "hitung-lembur-kalkulasi-ov":
    return map[string]any{"rules": map[string]any{}}
case "hitung-lembur-rate-um":
    return map[string]any{
        "rates": map[string]any{
            "KABAG":   map[string]any{"weekday": 15000, "sabtu_dua": 55000, "sabtu_full": 110000, "minggu_half": 110000, "minggu_full": 220000},
            "KASHIFT": map[string]any{"weekday": 15000, "sabtu_dua": 52522, "sabtu_full": 105000, "minggu_half": 105000, "minggu_full": 210000},
            "ALLIN":   map[string]any{"weekday": 15000, "sabtu_dua": 50000, "sabtu_full": 100000, "minggu_half": 100000, "minggu_full": 200000},
        },
        "bucket_members": map[string]any{"KABAG": []any{}, "KASHIFT": []any{}},
    }
```

- [ ] **Step 4: Jalankan test (lulus)**

Run: `go test ./internal/modules/attendance -run TestDefaultsFor -v`
Expected: PASS.

---

### Task 10: Helper filter group (label + kode) + test

**Files:**
- Create: `internal/modules/attendance/overtime_group_filter.go`
- Create: `internal/modules/attendance/overtime_group_filter_test.go`

**Interfaces:**
- Produces:
  - `overtimeGroupParams(r *http.Request) (label string, codes []string)`
  - `overtimeGroupFilter(employeeColumn, label string, codes []string) (clause string, args []any)` — `clause` kosong berarti tanpa filter; `args` = `[label, code1, code2, ...]`.

- [ ] **Step 1: Tulis test gagal**

```go
func TestOvertimeGroupFilterEmptyInput(t *testing.T) {
    for _, tc := range []struct{ label string; codes []string }{
        {"", []string{"A"}}, {"MANAJEMEN GAJI", nil}, {"  ", []string{"A", ""}},
    } {
        clause, args := overtimeGroupFilter("e.id", tc.label, tc.codes)
        if clause != "" || len(args) != 0 {
            t.Fatalf("expected no filter for %+v, got %q %v", tc, clause, args)
        }
    }
}

func TestOvertimeGroupFilterScopesByLabelAndCodes(t *testing.T) {
    clause, args := overtimeGroupFilter("e.id", " MANAJEMEN GAJI ", []string{"JAKARTA", "JAKARTA", "PRODUKSI"})
    if !strings.Contains(clause, "g.group_label = ?") || !strings.Contains(clause, "g.code IN (?,?)") {
        t.Fatalf("clause not label-scoped: %s", clause)
    }
    if !strings.Contains(clause, "gm.employee_id = e.id") {
        t.Fatalf("clause does not use employee column: %s", clause)
    }
    want := []any{"MANAJEMEN GAJI", "JAKARTA", "PRODUKSI"}
    if !reflect.DeepEqual(args, want) {
        t.Fatalf("args = %v, want %v", args, want)
    }
}

func TestOvertimeGroupParamsReadsRepeatedCodes(t *testing.T) {
    r := httptest.NewRequest(http.MethodGet, "/x?group_label=PERHITUNGAN&group_codes[]=UM&group_codes[]=OV", nil)
    label, codes := overtimeGroupParams(r)
    if label != "PERHITUNGAN" || !reflect.DeepEqual(codes, []string{"UM", "OV"}) {
        t.Fatalf("got %q %v", label, codes)
    }
}
```

- [ ] **Step 2: Jalankan test (gagal)**

Run: `go test ./internal/modules/attendance -run TestOvertimeGroup -v`
Expected: FAIL — fungsi belum ada.

- [ ] **Step 3: Implement helper**

`overtimeGroupParams`: `q := r.URL.Query()`; kembalikan `strings.TrimSpace(q.Get("group_label"))` dan `q["group_codes[]"]`.

`overtimeGroupFilter`: trim label; bersihkan kode (trim, buang kosong, dedupe pertahankan urutan). Jika label kosong atau tidak ada kode → `("", nil)`. Selain itu:

```go
placeholders := strings.TrimSuffix(strings.Repeat("?,", len(codes)), ",")
clause := fmt.Sprintf(`EXISTS (SELECT 1 FROM employee_group_members gm
    JOIN employee_group_masters g ON g.id = gm.employee_group_master_id
    WHERE gm.employee_id = %s AND gm.deleted_at IS NULL AND g.deleted_at IS NULL
      AND g.is_active = 1 AND g.group_label = ? AND g.code IN (%s))`, employeeColumn, placeholders)
args := append([]any{label}, codesToAny(codes)...)
```

- [ ] **Step 4: Jalankan test (lulus)**

Run: `go test ./internal/modules/attendance -run TestOvertimeGroup -v`
Expected: PASS.

---

### Task 11: Filter di ringkasan (`overtime-summary`)

**Files:**
- Modify: `internal/modules/attendance/overtime.go:1271-1292` (`prepareOvertimeSummary`)

**Interfaces:**
- Consumes: `overtimeGroupParams`, `overtimeGroupFilter` dari Task 10.
- Produces: `GET /api/v1/attendance/prepare/overtime-summary` menerima `group_label` dan `group_codes[]`; filter masuk ke `where` sebelum `COUNT(*)` dan `LIMIT/OFFSET`.

- [ ] **Step 1: Tambahkan filter sebelum `base`**

Setelah blok `search` (sekitar baris 1283), sebelum `base := ...`:

```go
label, groupCodes := overtimeGroupParams(r)
if clause, groupArgs := overtimeGroupFilter("e.id", label, groupCodes); clause != "" {
    where = append(where, clause)
    args = append(args, groupArgs...)
}
```

- [ ] **Step 2: Build dan test**

Run: `go build ./... && go test ./internal/modules/attendance -run 'TestDefaultsFor|TestOvertimeGroup' -v`
Expected: build sukses, semua PASS.

- [ ] **Step 3: Verifikasi manual (bila server + DB tersedia)**

Jalankan server di port unik (mis. `APP_PORT=8117 ./hris.exe`), login, lalu:

```bash
curl -s "localhost:8117/api/v1/attendance/prepare/overtime-summary?work_base_id=1&start_date=2026-11-01&end_date=2026-11-30&group_label=MANAJEMEN%20GAJI&group_codes%5B%5D=JAKARTA" -H "Authorization: Bearer $TOKEN"
```

Expected: `meta.total` ≤ total tanpa filter; semua `data[].id` milik group JAKARTA; `meta.last_page` konsisten dengan `total`. Tanpa parameter group, respons identik dengan sebelum perubahan.

---

### Task 12: Filter di Export Excel dan Export Roster

**Files:**
- Modify: `internal/modules/attendance/exports.go:139-156` (`prepareOvertimeSummaryExport`)
- Modify: `internal/modules/attendance/exports.go:331-348` (`prepareRosterExport`)

**Interfaces:**
- Consumes: helper Task 10.
- Produces: kedua endpoint menerima `group_label` + `group_codes[]` dengan query filter yang sama seperti ringkasan.

- [ ] **Step 1: Tambahkan filter di Export Excel**

Setelah blok `search` (sekitar baris 153), sebelum query `SELECT e.id ...`:

```go
label, groupCodes := overtimeGroupParams(r)
if clause, groupArgs := overtimeGroupFilter("e.id", label, groupCodes); clause != "" {
    where = append(where, clause)
    args = append(args, groupArgs...)
}
```

- [ ] **Step 2: Tambahkan filter yang sama di Export Roster**

Setelah blok `search` (sekitar baris 345), sebelum query `SELECT e.id ...`.

- [ ] **Step 3: Build dan test**

Run: `go build ./... && go test ./internal/modules/attendance -run 'TestDefaultsFor|TestOvertimeGroup' -v`
Expected: sukses.

- [ ] **Step 4: Verifikasi manual (bila tersedia)**

Unduh kedua export dengan parameter group yang sama seperti Task 11; jumlah baris harus sama dengan `meta.total` ringkasan dan hanya berisi anggota group tersebut.

---

### Task 13: Ganti mock ke API config

**Files:**
- Create: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/composables/useSettingsConfig.js`
- Delete: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/composables/useMockSettings.js`
- Modify: `SettingsOffcanvas.vue` (import), `Index.vue` (import)

**Interfaces:**
- Produces: `useSettingsConfig()` dengan kontrak sama: `load(page) -> Promise<object>`, `save(page, config) -> Promise<{success, message}>`.

- [ ] **Step 1: Implement `useSettingsConfig.js`**

```js
import { useApi } from '@/composables/useApi'
import { normalizeSettings } from './settingsDefaults'

export function useSettingsConfig() {
  const { get, put } = useApi()
  async function load(page) {
    const res = await get(`/api/v1/attendance/configs/${page}`)
    const cfg = res.data?.config || res.config || {}
    return normalizeSettings(page, cfg)
  }
  async function save(page, config) {
    const res = await put(`/api/v1/attendance/configs/${page}`, { config })
    return { success: true, message: res.message || 'Pengaturan tersimpan.' }
  }
  return { load, save }
}
```

Gunakan path import relatif yang sama dengan komponen lain di folder ini. `useApi` di halaman Attendance diimpor sebagai `@/composables/useApi`; `settingsDefaults` diimpor relatif `./settingsDefaults`.

- [ ] **Step 2: Ganti pemakaian**

`SettingsOffcanvas.vue` memakai `import { useSettingsConfig } from '../composables/useSettingsConfig'`; `Index.vue` memakai `import { useSettingsConfig } from './composables/useSettingsConfig'`. Hapus file mock.

- [ ] **Step 3: Tangani kegagalan izin**

Di `SettingsOffcanvas.vue`, `loadAll()` sudah menangkap error; pastikan pesannya: bila status 403 → "Butuh izin view attendances untuk membaca pengaturan."; selain itu pesan error server. `saveActive()` menampilkan `notification.error` dan tidak mengubah snapshot bila gagal.

- [ ] **Step 4: Verifikasi**

Run: `cd web && npm run build`
Expected: sukses, tidak ada referensi `useMockSettings`.

Run: `grep -rn "useMockSettings" web/src`
Expected: tidak ada hasil.

Manual (dengan server): ubah satu nilai General → Simpan → muat ulang halaman → nilai bertahan; cek `attendance_configs` berisi page `hitung-lembur-general` dan record lain tidak berubah.

---

### Task 14: Index memakai filter server + export berparameter group

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Index.vue`

**Interfaces:**
- Consumes: `activeGroupTab`, `activeGroupCodes`, `groupSettings` dari Task 8; endpoint Task 11-12.
- Produces: `appendGroupParams(params)` yang dipakai `fetchData`, `handleExport`, `handleExportRoster`.

- [ ] **Step 1: Hapus filter sisi klien**

Hapus `employeeGroupCodes`, `fetchEmployeeGroupCodes`, `displayEmployees`, dan catatan "sementara". `DataTable :items="employees"`.

- [ ] **Step 2: Tambahkan parameter group**

```js
function appendGroupParams(params) {
  if (activeGroupTab.value === 'all') return params
  const label = groupSettings.value.source_group_label || ''
  const codes = activeGroupCodes.value
  if (!label || codes.length === 0) return params
  params.set('group_label', label)
  for (const code of codes) params.append('group_codes[]', code)
  return params
}
```

- `fetchData`: setelah `params` dibuat dan `period_id` diset, panggil `appendGroupParams(params)` sebelum `get`.
- `handleExport` dan `handleExportRoster`: setelah `search` diset, panggil `appendGroupParams(params)`.

- [ ] **Step 3: Pastikan ganti tab memuat halaman pertama**

`watch(activeGroupTab, () => fetchData(1))` sudah ada dari Task 8. Pastikan `activeGroupTab` kembali ke `'all'` bila tab yang aktif dihapus lewat Pengaturan (sudah di `onSettingsSaved`).

- [ ] **Step 4: Verifikasi**

Run: `cd web && npm run build`

Manual (dengan server): pilih tab Jakarta → tabel hanya berisi anggota Jakarta, `meta.total` berubah, pindah ke halaman 2 tetap terfilter; Export Excel dan Export Roster hanya berisi anggota Jakarta; pilih Semua → isi dan total kembali penuh. Tombol Hitung Lembur/Hitung Uang Makan & Lembur tidak berubah perilakunya.

---

### Task 15: Verifikasi akhir

**Files:** tidak ada perubahan kode.

- [ ] **Step 1: Build dan test backend**

Run: `go build ./...`
Expected: sukses.

Run: `go test ./internal/modules/attendance -run 'TestDefaultsFor|TestOvertimeGroup' -v`
Expected: semua PASS.

- [ ] **Step 2: Build frontend**

Run: `cd web && npm run build`
Expected: sukses.

- [ ] **Step 3: Checklist manual**

Dengan user yang punya semua permission:

1. Halaman baru terbuka dari sidebar; halaman lama masih bisa dibuka lewat URL langsung.
2. Lima tab Pengaturan tampil; tiap tab punya penanda dirty sendiri; Simpan hanya menulis page tab itu.
3. Ganti label di General/Group/UM-OV tidak menghapus config label lain.
4. Tab group menyaring tabel + kedua export; tombol Hitung tetap memproses semua karyawan.
5. `maks_lembur`/toleransi `0` tersimpan sebagai `0`, bukan null.
6. Rate UM menolak nilai negatif (tersimpan `0`).

Dengan user terbatas:

7. Tanpa `view work patterns` → tab Kalkulasi OV menampilkan pesan, tidak crash.
8. Tanpa `view employees` → tab Rate UM menampilkan pesan, nominal tetap terbaca.
9. Tanpa `manage attendance configs` → tombol Simpan nonaktif + pesan izin.
10. Tanpa `view attendances` → offcanvas menampilkan pesan izin dan tidak menyimpan.

- [ ] **Step 4: Laporkan hasil**

Tulis ringkas: task selesai, perintah yang dijalankan + hasil, dan butir manual yang belum bisa dijalankan (mis. butuh DB/server). Jangan klaim lulus untuk yang tidak dijalankan.
