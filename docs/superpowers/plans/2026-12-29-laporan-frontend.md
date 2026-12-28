# Modul Laporan Baru — Shell Frontend Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Membuat shell frontend bersama (work base, rail kelompok, aksi pengaturan/export, kepala halaman) untuk semua halaman Laporan baru, plus halaman pratinjau desain.

**Architecture:** Komponen layout reusable di `web/src/Pages/Admin/Laporan/Layouts/` dengan slot konten, konfigurasi kelompok/halaman di `registry.js`, dan state work base di composable `useLaporanContext`. Halaman pratinjau sementara `/admin/laporan/contoh` memakai data dummy untuk verifikasi visual.

**Tech Stack:** Vue 3 `<script setup>`, Vue Router, Tailwind + token `app.css`, Boxicons.

**Spec:** `docs/superpowers/specs/2026-12-29-laporan-frontend-design.md`

## Global Constraints

- Ikuti `docs/uistyle.md`: warna hanya lewat token CSS (`text-(--text-main)`, dst.), kontrol `h-9`, `rounded-md`, target 1366×768, light & dark.
- Jangan pakai axios; request lewat `composables/useApi.js`.
- Tidak mengubah/menghapus laporan lama di tahap ini.
- Setelah ubah frontend, `cd web && npm run build` harus sukses.

## Review Focus

- Work base di URL `?work_base=KODE` bertahan saat pindah halaman lewat rail.
- Laporan tunggal (tanpa kelompok) menyembunyikan rail dan Export Grup.
- Dropdown work base dengan satu pilihan tampil statis.
- Modal pengaturan menampilkan section per halaman dan toggle-nya bisa dibalik.
- Tampilan tidak meluber di lebar 1366px (rail + tabel scroll horizontal).

---

### Task 1: Registry & composable work base

**Files:**
- Create: `web/src/Pages/Admin/Laporan/registry.js`
- Create: `web/src/Pages/Admin/Laporan/composables/useLaporanContext.js`

**Interfaces:**
- Produces: `laporanGroups` (array), `findLaporanGroup(key)`, `findLaporanPage(groupKey, pageKey)`.
- Produces: `useLaporanContext()` → `{ workBase, setWorkBase, syncFromQuery, workBaseOptions }` with `localStorage` key `hris:laporan:work_base` and query param `work_base`.

- [ ] **Step 1:** Buat registry dengan kelompok `absensi` (label "Laporan Absensi", icon `bx bx-file`) dan `rekapitulasi` (label "Laporan Rekapitulasi", icon `bx bx-bar-chart-alt-2`); masing-masing berisi satu halaman `contoh` sementara yang menunjuk komponen pratinjau.
- [ ] **Step 2:** Buat composable `useLaporanContext` berbasis `ref`, `useRoute`, `useRouter`: `syncFromQuery()` membaca `route.query.work_base` lalu `localStorage`; `setWorkBase(code)` menulis ref, `localStorage`, dan `router.replace({ query: { ...route.query, work_base: code } })`.
- [ ] **Step 3:** Verifikasi `cd web && npm run build` sukses (setelah Task 4 ada komponen yang diimpor; untuk task ini cukup pastikan file valid).

### Task 2: LaporanShell & LaporanPage

**Files:**
- Create: `web/src/Pages/Admin/Laporan/Layouts/LaporanShell.vue`
- Create: `web/src/Pages/Admin/Laporan/Layouts/LaporanPage.vue`

**Interfaces:**
- `LaporanShell` props: `group: Object|null`, `activePage: String`, `workBases: Array`, `modelValue: String`, `canManage: Boolean`; emits `update:modelValue`, `open-settings`, `export-group`, `navigate(pageKey)`.
- `LaporanPage` props: `title: String`, `workBaseLabel: String`, `periods: Array`, `periodId: [Number,String,null]`, `exportDisabled: Boolean`, `exporting: Boolean`; emits `update:periodId`, `export`; slots `actions`, `filters`, default.

- [ ] **Step 1:** Implementasi `LaporanShell.vue`: panel `ui-card` berbingkai; bar atas `h-12` berisi dropdown work base berlabel `WORK BASE` (atau teks statis bila 1 opsi) dan tombol kanan (Pengaturan; Export Grup hanya bila `group` ada). Di bawahnya `flex`: rail kiri `w-14` berisi tombol ikon tiap halaman `group.pages` (hanya bila `group` ada) dengan tooltip `title` dan state aktif `--primary-soft`/`--primary`; konten `min-w-0 flex-1` slot default. Kelas `print-hide` pada bar & rail.
- [ ] **Step 2:** Implementasi `LaporanPage.vue`: baris atas judul (`ui-page-title`) + badge work base (`ui-badge ui-badge-neutral`) di kiri; kanan dropdown Periode (`ui-select w-48`) dan tombol `Export` (`BaseButton variant="primary"`). Slot `filters` dan default di bawahnya dalam `space-y-4`.
- [ ] **Step 3:** Verifikasi build nanti di Task 4.

### Task 3: Modal pengaturan section

**Files:**
- Create: `web/src/Pages/Admin/Laporan/Layouts/LaporanSettingsModal.vue`

**Interfaces:**
- Props: `show: Boolean`, `title: String`, `pages: Array<{ key, label, sections: Array<{ key, label, enabled }> }>`; emits `close`, `save(pages)`.

- [ ] **Step 1:** Implementasi modal memakai `BaseModal` (`size="lg"`): pesan bantuan singkat; untuk tiap halaman, kartu berjudul nama halaman + daftar checkbox section (`ui-checkbox`) dengan label `A. KARYAWAN ALL IN`. Footer: `Batal` + `Simpan`.
- [ ] **Step 2:** Toggle mengubah salinan lokal (deep clone props saat `show` berubah) lalu `save` mengemit salinan itu; `close` mengemit `close`.

### Task 4: Halaman pratinjau & route

**Files:**
- Create: `web/src/Pages/Admin/Laporan/Demo/Index.vue`
- Modify: `web/src/router/index.js` (tambah route `/admin/laporan/contoh`)

**Interfaces:**
- Route name `laporan.contoh`, meta `{ title: 'Laporan (Pratinjau Desain)', resource: 'reports', scope: 'view' }`.

- [ ] **Step 1:** Halaman pratinjau memakai `LaporanShell` + `LaporanPage`: work base dummy (`KJ — Kantor Pusat`, `MJ — Majalengka`), periode dummy (`Oktober 2026`, `September 2026`), tombol pengaturan membuka `LaporanSettingsModal` dengan contoh `GAJI OKT'26` section A/B/C; tabel dummy sederhana memakai `.ui-table` dengan beberapa baris dan footer total; tombol Export halaman/grup menampilkan toast/alert placeholder `export belum terhubung`.
- [ ] **Step 2:** Daftarkan route anak di bawah `/admin` di `router/index.js` (dekat route `reports/*`).
- [ ] **Step 3:** Jalankan `cd web && npm run build`; pastikan sukses tanpa error.
- [ ] **Step 4:** Cek dev server manual oleh user di `/admin/laporan/contoh` (1366×768, light & dark).
