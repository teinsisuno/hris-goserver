# Rate UM Employee Picker Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ganti `<select multiple>` pemilih karyawan KABAG/KASHIFT di tab Rate UM dengan komponen search + multi-select berbentuk chip.

**Architecture:** Satu komponen reusable baru `SearchableMultiSelect.vue` (search client-side, chip, keyboard nav) dipasang di `RateUmTab.vue`. `RateUmTab` memetakan daftar karyawan ke opsi dan menjalankan handler yang memindahkan ID antar bucket agar tidak dobel. Tidak ada perubahan backend, endpoint, atau skema config.

**Tech Stack:** Vue 3 `<script setup>`, Tailwind 4 (token `--border-soft`, `--bg-card`, `--primary`, dll.), Vite. Tanpa library baru.

**Spec:** `docs/superpowers/specs/2026-12-01-rate-um-employee-picker-design.md`

## Global Constraints

- Jangan commit/push kecuali diminta user. Setiap task berhenti di verifikasi.
- Tanpa library select/test baru. `web/` tidak punya test runner; verifikasi tiap task = `cd web && npm run build` + cek manual yang disebutkan.
- Ikuti gaya dan pola `web/src/Components/SearchableSelect.vue`; jangan mengubah gaya global.
- `modelValue` dan emit selalu array ID numerik, tanpa duplikat.
- Jangan ubah `settingsDefaults.js`, endpoint config, atau skema `bucket_members`.
- Data karyawan sudah dimuat penuh di client; jangan menambah panggilan API.
- ID yang tidak ada di daftar `employees` harus dipertahankan (chip `#<id>`), jangan dihapus diam-diam.
- Engine memberi prioritas KABAG bila ID ada di dua bucket; UI tidak boleh membiarkan ID ada di KABAG **dan** KASHIFT.

## Review Focus

1. **Dobel antar bucket** — memilih karyawan di KABAG harus mengeluarkannya dari KASHIFT, dan sebaliknya. Dicek di Task 2 Step 5.
2. **ID yang tidak termuat hilang** — ID lama tanpa padanan di `employees` tetap tampil sebagai `#id` setelah menambah/menghapus karyawan lain. Dicek di Task 1 Step 1 dan Task 2 Step 5.
3. **Klik opsi tertelan blur** — memilih lewat klik harus tetap masuk; dropdown tidak boleh menutup sebelum klik diproses. Dicek di Task 1 Step 1.
4. **Backspace saat mengetik** — Backspace hanya menghapus chip terakhir saat query kosong, tidak saat user sedang mengetik. Dicek di Task 1 Step 1.
5. **Disabled bocor** — tanpa izin edit, input tidak membuka dropdown, chip tidak bisa dihapus, dan opsi tidak bisa ditambah. Dicek di Task 2 Step 5.

---

## File Structure

```
web/src/Components/
  SearchableMultiSelect.vue          komponen search + chip multi-select (baru)
web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/
  RateUmTab.vue                      ganti select multiple + handler exclusivity (modifikasi)
```

---

### Task 1: Komponen `SearchableMultiSelect.vue`

**Files:**
- Create: `web/src/Components/SearchableMultiSelect.vue`

**Interfaces:**
- Consumes: Vue `ref`, `computed`, `nextTick`, `onMounted`, `onBeforeUnmount`.
- Produces:
  - Props: `modelValue: number[]` (default `[]`), `options: { value: number, label: string }[]` (required), `label?: string`, `placeholder?: string` (default `'Cari...'`), `disabled?: boolean`, `error?: string`, `helper?: string`, `emptyText?: string` (default `'Tidak ada hasil'`).
  - Emits: `update:modelValue` dengan `number[]`.
  - Pemakaian: `<SearchableMultiSelect :model-value="ids" :options="options" @update:model-value="onChange" />`.

- [ ] **Step 1: Tulis komponen dengan kontrak dan perilaku berikut**

Root `div` memakai `ref="wrapperRef"`. Semua elemen mengikuti token gaya `SearchableSelect.vue`.

State:
- `open = ref(false)`, `query = ref('')`, `highlightedIndex = ref(-1)`
- `wrapperRef`, `inputRef`, `optionRefs` (`ref([])`)

Computed:
- `selectedOptions`: untuk tiap ID di `modelValue`, cari di `options`; jika tidak ada, hasilkan `{ value: id, label: '#' + id }`. Pertahankan urutan `modelValue`.
- `availableOptions`: `options` yang ID-nya belum ada di `modelValue`, difilter `label.toLowerCase().includes(query.trim().toLowerCase())`.

Method (nama dan perilaku persis):
- `addOption(option)`: jika `disabled` atau sudah dipilih, return. Emit `[...modelValue, option.value]`; reset `query = ''`, `highlightedIndex = -1`; biarkan `open = true`; `nextTick` fokus ke `inputRef`.
- `removeValue(value)`: jika `disabled`, return. Emit `modelValue.filter((v) => v !== value)`.
- `onInput(event)`: `query = event.target.value`; `open = true`; `highlightedIndex = availableOptions.length ? 0 : -1`.
- `onFocus()`: jika `disabled` return; `open = true`.
- `onBlur()`: `setTimeout(150)` lalu tutup hanya jika `wrapperRef` tidak memuat `document.activeElement`.
- `close()`: `open = false`, `query = ''`, `highlightedIndex = -1`.
- `onKeydown(event)`:
  - `ArrowDown`: `open = true`; `highlightedIndex = Math.min(highlightedIndex + 1, availableOptions.length - 1)`; `preventDefault`; `scrollToHighlighted()`.
  - `ArrowUp`: `highlightedIndex = Math.max(highlightedIndex - 1, 0)`; `preventDefault`; `scrollToHighlighted()`.
  - `Enter`: jika `open` dan highlight valid, `addOption(availableOptions[highlightedIndex])`; `preventDefault`.
  - `Escape`: `close()`; `preventDefault`.
  - `Backspace`: **hanya** jika `query === ''` dan `modelValue.length > 0`, `removeValue(modelValue[modelValue.length - 1])`; `preventDefault`.
- `scrollToHighlighted()`: `nextTick`, `optionRefs.value[highlightedIndex]?.scrollIntoView({ block: 'nearest' })`.
- `onClickOutside(event)`: jika `wrapperRef` tidak memuat `event.target`, `close()`.
- `onMounted`/`onBeforeUnmount`: pasang/lepas `document` listener `click` → `onClickOutside`.

Template:
- `label` opsional di atas (kelas `block text-sm font-medium text-(--text-main) mb-1`), hanya dirender jika ada.
- Kotak input: `div` `flex flex-wrap items-center gap-1 rounded-md border border-(--border-soft) bg-(--bg-card) px-1.5 py-1 focus-within:border-(--primary) focus-within:ring-4 focus-within:ring-(--primary-glow)`, redup saat `disabled`.
- Chip per `selectedOptions`: `inline-flex items-center gap-1 rounded bg-(--bg-elevated) px-2 py-0.5 text-xs text-(--text-main)`, label chip, lalu `<button type="button" class="text-(--text-muted) hover:text-(--danger)" :disabled="disabled" :aria-label="'Hapus ' + option.label" @click.stop="removeValue(option.value)">×</button>`.
- `<input ref="inputRef" type="text" :value="query" :disabled="disabled" :placeholder="placeholder || 'Cari...'" autocomplete="off" class="min-w-32 flex-1 bg-transparent px-1 py-0.5 text-xs text-(--text-main) outline-none placeholder:text-(--text-muted)" @input="onInput" @focus="onFocus" @blur="onBlur" @keydown="onKeydown" />`.
- Dropdown `<ul v-if="open && availableOptions.length > 0" class="absolute z-50 mt-1 w-full max-h-60 overflow-y-auto rounded-md border border-(--border-soft) bg-(--bg-card) shadow-lg py-1">`; tiap `<li>` memakai `@mousedown.prevent="addOption(option)"`, `@mouseenter="highlightedIndex = idx"`, dengan kelas highlight `bg-(--primary)/10 text-(--primary)` atau `text-(--text-main) hover:bg-(--bg-elevated)` seperti `SearchableSelect.vue`.
- Kosong: `<div v-if="open && query && availableOptions.length === 0">` berisi `{{ emptyText }} untuk "{{ query }}"`. Jika query kosong dan tidak ada opsi, dropdown tidak dirender.
- `error`/`helper` seperti `SearchableSelect.vue`.
- Sertakan blok `<style scoped>` transisi `combobox-dropdown` yang sama dengan `SearchableSelect.vue`.

Catatan untuk builder: `SearchableSelect.vue` adalah acuan visual dan keyboard; bedanya di sini dropdown **tetap terbuka** setelah memilih, opsi terpilih **disembunyikan**, dan ada chip.

- [ ] **Step 2: Verifikasi build**

Run: `cd web && npm run build`
Expected: build selesai tanpa error, tidak ada peringatan Vue tentang prop/emit.

- [ ] **Step 3: Cek Review Focus 2 dan 3 secara statis**

Periksa file:
- `selectedOptions` memberi fallback `#<id>` untuk ID yang tidak ada di `options`.
- Opsi memakai `@mousedown.prevent`, dan `onBlur` menunda 150 ms sebelum menutup.
- `removeValue` mengemit array tanpa ID tersebut (ID lain, termasuk yang tidak dikenal, tetap).

---

### Task 2: Pasang di `RateUmTab.vue`

**Files:**
- Modify: `web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/RateUmTab.vue:106-129`

**Interfaces:**
- Consumes: `SearchableMultiSelect` dari Task 1 dengan props `model-value`, `options`, `placeholder`, `disabled` dan emit `update:model-value`.
- Produces: tidak ada; komponen ini leaf.

- [ ] **Step 1: Tambah import dan computed opsi**

Di `<script setup>`, tambahkan:
```js
import SearchableMultiSelect from '@/Components/SearchableMultiSelect.vue'
```
dan computed:
```js
const employeeOptions = computed(() =>
  props.employees.map((employee) => ({
    value: employee.id,
    label: `${employee.employee_code} · ${employee.name}`,
  })),
)
```
Tambahkan `computed` ke import dari `vue` (file saat ini belum mengimpornya).

- [ ] **Step 2: Tambah handler exclusivity**

```js
function setMembers(bucket, ids) {
  const clean = [...new Set((ids || []).map(Number).filter((id) => Number.isFinite(id) && id > 0))]
  props.draft.bucket_members[bucket] = clean
  for (const other of BUCKETS) {
    if (other === bucket) continue
    props.draft.bucket_members[other] = (props.draft.bucket_members[other] || []).filter((id) => !clean.includes(id))
  }
}
```
`BUCKETS` sudah didefinisikan di file.

- [ ] **Step 3: Ganti `<select multiple>` di template**

Ganti blok `<select ... multiple size="5">…</select>` (baris 117-127) dengan:
```vue
<SearchableMultiSelect
  :model-value="draft.bucket_members[bucket] || []"
  :options="employeeOptions"
  placeholder="Cari nama atau kode…"
  :disabled="disabled"
  @update:model-value="setMembers(bucket, $event)"
/>
```
Pertahankan `<label>` dan jumlah karyawan di atasnya. Jangan ubah tabel rate, rate teknisi, atau teks ALLIN.

- [ ] **Step 4: Verifikasi build**

Run: `cd web && npm run build`
Expected: build selesai tanpa error.

- [ ] **Step 5: Verifikasi manual di browser**

Run: `cd web && npm run dev` (backend berjalan di `127.0.0.1:8090`), buka `/admin/attendance/hitung-lembur-dan-um`, buka Pengaturan → tab Rate UM. Periksa:
1. Ketik kode atau nama → opsi tersaring (case-insensitive); Enter menambah; klik menambah; dropdown tetap terbuka setelah menambah.
2. Chip tampil `kode · nama`; × menghapus; Backspace saat query kosong menghapus chip terakhir; Backspace saat mengetik tidak menghapus chip.
3. Pilih karyawan yang sama di bucket lain → chip hilang dari bucket pertama dan hanya ada di bucket kedua (Review Focus 1).
4. Tambah karyawan, simpan, tutup, buka ulang offcanvas → chip dan jumlah tetap sesuai (unknown ID dipertahankan sebagai `#id` bila ada) (Review Focus 2).
5. Dengan akun tanpa `manage attendance configs`, input dan tombol × tidak berfungsi dan dropdown tidak terbuka (Review Focus 5).
6. Tab lain (General, Group, UM-OV, Kalkulasi OV) tidak berubah.

- [ ] **Step 6: Tinjau diff**

Run: `git diff -- web/src/Components/SearchableMultiSelect.vue web/src/Pages/Admin/Attendance/HitungLemburDanUm/Components/RateUmTab.vue`
Expected: hanya dua file yang berubah; tidak ada perubahan pada `settingsDefaults.js` atau komponen lain.
