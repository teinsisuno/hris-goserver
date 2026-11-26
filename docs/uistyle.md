# UI STYLE GUIDE — "CLEAN ELEGANT ENTERPRISE APPLICATION"

Dokumen ini adalah **satu-satunya patokan** pembuatan & perapian UI.
Kalau ada perintah seperti _"poles halaman X mengikuti uistyle.md"_, artinya:
**rapikan halaman itu supaya patuh dokumen ini, tanpa mengubah konsep/struktur halamannya.**

---

## 0. ATURAN WAJIB (BACA DULU)

1. **JANGAN pakai axios.** Semua request lewat `composables/useApi.js`.
2. **WAJIB pakai CSS variable** dari `app.css`. Contoh:
   `<aside class="bg-(--bg-sidebar) border-r border-(--border-soft)">`
3. **DILARANG hardcode warna Tailwind** (`gray-800`, `bg-red-500`, `bg-[#2563eb]`, `bg-gray-900/60`, dll).
   Semua warna harus lewat token. Pengecualian: **palet data chart** (lihat §7).
4. **Layout sudah default di `app.js`** — jangan bikin wrapper `min-h-screen` / sidebar / topbar lagi di halaman.
5. **Light & dark mode didukung** lewat `localStorage`. Setiap warna wajib terbaca di dua mode.
6. Sudut **`rounded-md`** — jangan terlalu curvy, jangan terlalu tajam.
7. Target layar: **laptop HR 1366 × 768** — anggaran ruang, ukuran shell, dan
   aturan main yang mengikat ada di **§10**. Viewport efektif untuk konten
   (setelah topbar + footer + padding) hanya **~688px tinggi × 1146px lebar**.

---

## 1. SATU SUMBER KEBENARAN: TOKEN DENSITY

Semua ukuran kontrol & spacing diambil dari token di `resources/css/app.css`.
**Mengubah token = mengubah seluruh aplikasi.** Jangan pernah menulis ukuran ini manual di halaman.

| Token | Nilai | Padanan Tailwind | Dipakai untuk |
|---|---|---|---|
| `--control-h-sm` | `2rem` (32px) | `h-8` | kontrol kecil (`sm`) |
| `--control-h` | `2.25rem` (36px) | `h-9` | **default** semua kontrol |
| `--control-h-hero` | `3rem` (48px) | `h-12` | **landing/marketing saja** |
| `--control-px-sm` | `0.5rem` (8px) | `px-2` | padding kontrol `sm` |
| `--control-px` | `0.75rem` (12px) | `px-3` | padding kontrol default |
| `--page-pad` | `1rem` (16px) | `p-4` | padding `<main>` di layout |
| `--card-pad` | `1rem` (16px) | `p-4` | padding card/panel |
| `--section-gap` | `1rem` (16px) | `space-y-4` / `gap-4` | jarak antar blok halaman |
| `--field-gap` | `1rem` (16px) | `gap-4` | jarak antar field form |
| `--toolbar-gap` | `0.75rem` (12px) | `gap-3` | jarak antar tombol toolbar |
| `--row-py` / `--row-px` | `0.5rem` / `0.75rem` | `py-2` `px-3` | padding sel tabel |
| `--radius-control` | `0.375rem` | `rounded-md` | sudut kontrol |
| `--radius-card` | `= --radius-control` | `rounded-md` | sudut card/panel |

---

## 2. UKURAN ELEMEN (WAJIB — SEMUA ELEMEN IKUT)

Berlaku untuk **tombol, input, select, textarea, combobox, dan elemen interaktif lain**.
Tinggi harus konsisten — jangan campur `h-10` dan `h-9` dalam satu baris toolbar.

| Kelas | Tinggi | Padding | Font | Catatan |
|---|---|---|---|---|
| `sm` | `h-8` | `px-2` | `text-xs` | toolbar padat, aksi dalam tabel |
| `md` | `h-9` | `px-3` | `text-sm` | **default** — pakai ini kalau ragu |
| `lg` | **sama dengan `md`** | `px-3` | `text-sm` | bukan lebih besar |
| `xl` | **sama dengan `md`** | `px-3` | `text-sm` | bukan lebih besar |
| `hero` | `h-12` | `px-6` | `text-base` | ⚠️ **hanya landing page** |

---

## 3. CARA PAKAI — COMPONENT ATAU CLASS?

Ada dua jalur, dan keduanya menghasilkan class yang **sama persis**, jadi tidak mungkin melenceng.

| Situasi | Yang dipakai |
|---|---|
| Sudah ada component-nya | **WAJIB pakai component** — jangan tulis ulang |
| HTML mentah tanpa component (mis. `<textarea>`, `<button>` ikon dalam tabel, elemen inline) | Pakai class `.ui-*` langsung |
| Butuh variasi yang belum ada | **Tambah varian di `app.css`**, jangan tulis class panjang di halaman |

Component yang tersedia:
`BaseButton`, `TextInput`, `SelectInput`, `SearchableSelect`, `BaseCard`, `BaseModal`,
`ConfirmDialog`, `Badge`, `Dropdown`, `PageTabs`, `Table/DataTable`, `Table/Pagination`,
`ReportPage/ReportPageLayout`, `Offcanvas`, `PageSettingOffcanvas`.

Kalau di halaman ada `<button>` / `<input>` mentah yang **fungsinya sama dengan component di atas**,
saat memoles: **ganti ke component-nya.**

---

## 4. RESEP PER ELEMEN

### 4.1 Tombol

```html
<!-- Component (utamakan ini) -->
<BaseButton variant="primary" size="md">Simpan</BaseButton>
<BaseButton variant="secondary" size="sm">Batal</BaseButton>

<!-- HTML mentah -->
<button class="ui-btn ui-btn-md ui-btn-primary">Simpan</button>
<button class="ui-btn ui-btn-sm ui-btn-secondary">Batal</button>
```

Varian: `primary` · `secondary` · `ghost` · `danger` · `success` · `warning`
Ukuran: `sm` · `md` (default) · `hero` (landing saja)

**Tombol ikon** (aksi dalam baris tabel, tombol tutup):

```html
<button class="ui-row-action ui-row-action-primary"><i class="bx bx-pencil"></i></button>
<button class="ui-row-action ui-row-action-danger"><i class="bx bx-trash"></i></button>
```

### 4.2 Input, Select, Textarea, Checkbox

```html
<!-- Component -->
<TextInput v-model="form.nama" label="Nama" :error="errors.nama" />
<SelectInput v-model="form.bagian" label="Bagian" :options="options" />
<SearchableSelect v-model="form.karyawan" label="Karyawan" :options="employees" />

<!-- HTML mentah -->
<input class="ui-input" />
<input class="ui-input ui-input-icon" />     <!-- ada ikon di kiri -->
<input class="ui-input ui-input-error" />    <!-- state error -->
<select class="ui-select">…</select>          <!-- chevron otomatis, JANGAN tambah overlay chevron -->
<textarea class="ui-textarea"></textarea>
<input type="checkbox" class="ui-checkbox" />
```

> `.ui-select` sudah menggambar chevron lewat `background-image`.
> Kalau menambahkan `<div>` chevron overlay lagi, hasilnya **chevron dobel**.

### 4.3 Field (label + kontrol + pesan)

```html
<div class="ui-field">
  <label class="ui-label">Nama Karyawan</label>
  <input class="ui-input" />
  <p class="ui-error">Nama wajib diisi</p>   <!-- atau <p class="ui-help">…</p> -->
</div>
```

Label wajib: `<label class="ui-label ui-label-required">`.

### 4.4 Card / Panel

```html
<!-- Component -->
<BaseCard>
  <template #title>Judul</template>
  <template #actions><BaseButton size="sm">Aksi</BaseButton></template>
  Isi…
</BaseCard>

<!-- HTML mentah -->
<div class="ui-card">…</div>
<div class="ui-card ui-card-flush">…</div>          <!-- tanpa padding, untuk tabel -->
<div class="ui-card-header">Judul + Aksi</div>
```

Default padding card = `p-4`. **Jangan** menulis `p-6` lagi.

### 4.5 Tabel

**Patokan tampilan tabel aplikasi ini ada di `Pages/Admin/Leave/Settings.vue`** (tiga tabel di
halaman itu). Semua daftar data mengikuti bentuk tersebut.

#### 4.5.1 Daftar data → WAJIB `<DataTable>`

Jangan menulis `<table>` mentah untuk daftar data. `<DataTable>` sudah menyediakan header
sticky, skeleton saat memuat, empty state, sorting, dan pagination.

```html
<BaseCard>
  <template #title>Judul Tabel</template>
  <template #actions>
    <BaseButton variant="primary" size="sm">Tambah</BaseButton>
  </template>

  <DataTable
    :headers="headers"
    :items="items"
    :loading="loading"
    empty-text="Belum ada data"
  >
    <template #item.status="{ value }">
      <Badge :variant="value ? 'success' : 'neutral'">{{ value ? 'Aktif' : 'Nonaktif' }}</Badge>
    </template>

    <template #item.actions="{ item }">
      <div class="flex items-center justify-end gap-1">
        <button class="ui-row-action ui-row-action-primary" title="Edit" @click="edit(item)">
          <i class="bx bx-edit-alt text-lg"></i>
        </button>
        <button class="ui-row-action ui-row-action-danger" title="Hapus" @click="remove(item)">
          <i class="bx bx-trash text-lg"></i>
        </button>
      </div>
    </template>
  </DataTable>
</BaseCard>
```

Definisi header:

```js
const headers = [
  { key: 'code',   label: 'Kode',   width: '100px' },
  { key: 'name',   label: 'Nama' },
  { key: 'status', label: 'Status', width: '100px' },
  { key: 'actions', label: 'Aksi', sortable: false, align: 'right', width: '100px' },
]
```

**Kartu tabel tidak boleh dibiarkan tanpa pembuka.** Hanya dua bentuk yang sah:

| Bentuk | Isi | Contoh |
|---|---|---|
| Kartu berjudul | `<BaseCard>` (padding default `p-4`) + `#title` + `#actions` — tabel masuk ke dalam kartu | `Leave/Settings.vue`, `Payroll/Configs/Tabs/*`, `Payroll/Periods/Crud.vue` |
| Kartu berpita toolbar | `<BaseCard padding="p-0">` + pita `p-3 border-b` berisi pencarian / Refresh, lalu tabel | `Organization/Departments`, `Organization/Positions` |

❌ Jangan `<BaseCard padding="p-0">` yang isinya **hanya** `<DataTable>` tanpa judul maupun pita
toolbar. Tabel jadi menempel rata ke tepi kartu, tanpa bingkai apa pun, dan terlihat berbeda
sendiri dibanding tabel lain.

#### 4.5.2 Resep kolom (wajib diikuti)

| Kolom | Aturan |
|---|---|
| Status / enum / boolean | Render `<Badge>` — **jangan** teks polos. Varian valid hanya: `primary`, `success`, `warning`, `danger`, `info`, `neutral`. Varian di luar itu jatuh ke fallback `primary` (mis. `ghost`, `secondary` **tidak ada**) |
| Nilai bertingkat (`leave_type.name`) | **Wajib** slot `#item.<key>`. `DataTable` melakukan lookup datar `item[header.key]`, jadi kunci bertitik selalu `undefined` → kolom kosong |
| Perlu format khusus (kode, tanggal, angka) | Slot `#item.<key>` |
| Angka / nominal | `align: 'right'` pada header; pada tabel mentah pakai `.ui-table-num` |
| Aksi | `sortable: false`, `align: 'right'`, `width: '100px'`, isi `.ui-row-action` + `.ui-row-action-primary` / `-danger`, dibungkus `<div class="flex items-center justify-end gap-1">` |
| Nilai kosong | Tampilkan teks netral, mis. `<span class="text-(--text-soft) italic text-sm">Belum ditentukan</span>` |

Nilai `align` yang dikenal: `left` (default), `center`, `right`. Dipetakan ke class statis di
`DataTable.vue` — jangan diganti menjadi class dinamis (`text-${...}`), karena Tailwind tidak
mendeteksi class dinamis saat memindai sumber dan alignment akan hilang tanpa error.

#### 4.5.3 Loading & kosong ditangani DataTable

Pakai prop `:loading` (menampilkan skeleton baris) dan `:empty-text` (pesan kosong yang
spesifik). **Jangan** membuat blok `.ui-empty` + `.ui-spinner` sendiri di sekitar tabel, dan
jangan `v-if` tabelnya.

#### 4.5.4 Pagination

- Data sudah dimuat penuh (client-side) → cukup `showSearch` bawaan DataTable bila perlu filter.
- Server-side (list ter-paginasi dari API) → pakai komponen `Table/Pagination`. **Keempat prop
  wajib diisi**: `current-page`, `total-pages`, `total`, `per-page`. Kalau `total` terlewat,
  komponennya `v-if="total > 0"` sehingga **pagination tidak akan pernah muncul**.
- Alternatif tanpa blok terpisah: prop `pagination` bawaan DataTable — objek `meta` dari
  Laravel (`current_page`, `last_page`, `total`) bisa langsung dioper.
- ⚠️ `showSearch` bawaan DataTable hanya memfilter data yang **sudah dimuat**. Jangan
  dipakai bersama pagination server-side — hasilnya menyesatkan. Untuk pencarian server-side,
  sediakan input di toolbar lalu kirim sebagai query `search`.

#### 4.5.5 Tabel mentah `.ui-table`

Hanya untuk tabel yang **bukan daftar data utama halaman**:

- baris yang selnya berisi `<input>`/`<select>` — mis. grid detail jam lembur di
  `Payroll/Configs/Tabs/OvertimeRulesTab.vue`
- tabel detail/ringkasan yang menempel pada satu baris atau satu kartu — mis. daftar
  jam → pengali di dalam kartu aturan lembur
- tabel ringkasan kecil di dalam form atau modal

Daftar data utama halaman (yang butuh sorting, skeleton, empty state) **tetap** `<DataTable>`.

```html
<div class="overflow-x-auto">
  <table class="ui-table">
    <thead><tr><th>Jam Ke</th><th class="ui-table-num">Pengali</th></tr></thead>
    <tbody><tr><td>1</td><td class="ui-table-num">1.5</td></tr></tbody>
  </table>
</div>
```

Sel: `px-3 py-2`. Angka rata kanan pakai `.ui-table-num`.

> Catatan: `<DataTable>` **tidak** memakai class `.ui-table` di dalamnya (resepnya ditulis
> sendiri di komponen). Jadi mengubah `.ui-table` di `app.css` **tidak** mengubah tampilan
> `DataTable` — keduanya harus dijaga sinkron.

### 4.6 Badge

```html
<Badge variant="success">Aktif</Badge>
<span class="ui-badge ui-badge-danger">Ditolak</span>
```

### 4.7 Modal

Pakai `<BaseModal>` (atau `<ConfirmDialog>` untuk konfirmasi).
Isi modal dibungkus `space-y-4`. Overlay memakai token `--bg-scrim`.

### 4.8 Header halaman & toolbar

```html
<div class="ui-page">
  <div class="ui-page-head">
    <div>
      <h1 class="ui-page-title">Judul Halaman</h1>
      <p class="ui-page-sub">Keterangan singkat</p>
    </div>
    <div class="ui-toolbar">
      <BaseButton variant="secondary" size="md">Export</BaseButton>
      <BaseButton variant="primary" size="md">Tambah</BaseButton>
    </div>
  </div>

  <!-- konten -->
</div>
```

### 4.9 Loading & empty state

```html
<div class="ui-empty"><div class="ui-spinner"></div><p>Memuat data…</p></div>
<div class="ui-empty"><i class="bx bx-inbox"></i><p>Tidak ada data</p></div>
```

Dipakai untuk pemuatan **non-tabel** (kartu, panel, detail). Untuk tabel, loading dan
kondisi kosong sudah ditangani `<DataTable>` lewat `:loading` dan `:empty-text` — lihat §4.5.3.

### 4.10 Tab halaman

Letak tab ditentukan **fungsinya**, bukan posisi tetap. Dua bentuk:

| Fungsi tab | Letak | Contoh |
|---|---|---|
| **Tab adalah halaman** — tiap tab punya isi & datanya sendiri; berpindah tab = berpindah halaman | **Di atas judul** — anak pertama `ui-page`, sebelum `ui-page-head` | `daftar-karyawan` (tab per work base), Gaji & LTHR |
| **Tab bagian dari halaman** — halaman sudah punya subjek sendiri, tab hanya memecah isinya | **Di bawah blok subjeknya**, sebelum bagian pertama | Detail Karyawan (profil dulu, baru tab) |

Patokan memilih: kalau **judul halaman ikut berubah** saat tab berpindah, tab itu halaman → bentuk A.
Kalau judulnya tetap dan hanya isi yang berganti, tab itu bagian → bentuk B.

Yang tetap berlaku untuk keduanya: jangan menaruh tab **di dalam kartu**, dan jangan
menulis tab manual dengan `border-b-2`.

**Bentuk A — tab sebagai halaman:**

```html
<div class="ui-page">
  <PageTabs v-model="activeTab" :tabs="tabs" />

  <div class="ui-page-head">
    <h1 class="ui-page-title">Gaji &amp; LTHR</h1>
  </div>

  <SalaryComponentsTab v-if="activeTab === 'components'" />
</div>
```

**Bentuk B — tab sebagai bagian dari halaman:**

```html
<div class="ui-page">
  <div class="ui-page-head">
    <h1 class="ui-page-title">Nama Karyawan</h1>
    <p class="ui-page-sub">Jabatan · Work base · Masa kerja</p>
  </div>

  <BaseCard>Informasi profil</BaseCard>

  <PageTabs :tabs="tabs" :query="'tab'" />

  <TabKontrak v-if="activeTab === 'kontrak'" />
</div>
```

```js
import PageTabs from '../../../../Components/PageTabs.vue'

const activeTab = ref('components')
const tabs = [
  { key: 'components', label: 'Komponen Gaji', icon: 'bx bx-list-ul' },
  { key: 'overtime', label: 'Aturan Lembur', count: 4 },
  { key: 'thr', label: 'Tunjangan Hari Raya', disabled: true },
]
```

**Bentuk A2 — pita penuh (varian `strip`):**

Dipakai bila tabnya banyak dan tiap tab adalah halaman sendiri — `daftar-karyawan`
(tab per work base). Pitanya menembus padding halaman sehingga **rata tepi** dan
menempel di bawah topbar, dan ikut **menempel saat halaman digulir** supaya tab
tidak perlu dicari ke atas. Isi pita tetap sejajar dengan judul di bawahnya
(padding halaman dikembalikan di dalam pita).

```html
<div class="ui-page">
  <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

  <div class="ui-page-head">
    <h1 class="ui-page-title">Daftar Karyawan</h1>
  </div>
</div>
```

Varian ini **opt-in**: halaman lain tetap memakai bentuk A/B apa adanya. Pita
hanya boleh dipasang sebagai anak pertama `ui-page` — kalau ditaruh di bawah blok
lain, `margin` negatifnya akan menariknya menimpa blok itu.

| Hal | Aturan |
|---|---|
| Ukuran | Dari token `app.css` — **jangan** tulis `h-10`/`h-12` di halaman: pita `--tab-h` **40px (`h-10`)**, tombol `--tab-btn-h` **48px (`h-12`)**, border/indikator `--tab-border` **2px**. Varian `strip` memakai `--tab-strip-h` **40px** untuk pita **dan** tombolnya |
| Varian | Prop `variant`: `default` (pita dalam alur halaman) atau `strip` (pita penuh di bawah topbar, ikut menempel saat digulir). Hanya untuk tab yang jumlahnya banyak |
| Tab aktif di URL | Prop `query`, mis. `:query="'tab'"` → `?tab=komponen`. Dipakai bila tab harus ikut tautan yang dibagikan / selamat dari muat ulang (pola tab work_base, dokumen 02 §4.6) |
| Tabs dari API | Boleh — komponen menunggu daftar tab terisi, lalu menormalkan URL ke tab pertama |
| Aksi kanan | Slot `#actions` (mis. tombol Refresh) — sejajar dasar pita |
| Papan tuts | ←/→/Home/End sudah ditangani komponen |

Bila tab perlu memuat data per tab, ambil data di dalam komponen tab masing-masing
(`onMounted`/`watch` pada tab aktif) — bukan di halaman induk.

---

## 5. SKELETON HALAMAN (URUTAN BAKU)

```
ui-page
├── (opsional) tab    → <PageTabs>: di ATAS judul bila tab = halaman;
│                        di BAWAH blok subjek bila tab = bagian dari halaman (§4.10)
├── ui-page-head      → judul + subjudul + toolbar aksi
├── (opsional) filter → BaseCard padding="p-3" berisi input/select
├── (opsional) stat   → grid grid-cols-2 md:grid-cols-4 gap-4
└── konten            → BaseCard / DataTable
```

Halaman report pakai `<ReportPageLayout>` — **jangan tambah padding lagi**, layout itu
sudah menyediakan `ui-page`.

---

## 6. SPACING — ATURAN ANTI PADDING GANDA

- Padding horizontal & vertikal halaman **sudah disediakan `<main>` di AdminLayout/SupervisorLayout (`p-4`)**.
  Halaman **TIDAK BOLEH** menambah `p-4` / `p-6` / `px-6` di root-nya lagi.
- Skala spacing yang boleh: **1, 2, 3, 4, 5, 6** (maksimal `6` = 24px). Di luar itu jangan.
- **Jangan padding bersarang.** Kalau parent sudah `p-4`, child jangan `p-4` lagi.
  Kalau child berupa card dan memang harus punya padding sendiri, parent pakai `space-y-*` / `gap-*` saja.
- Jarak antar blok halaman: `gap-4` / `space-y-4` — **bukan** `space-y-6` / `gap-6`.

---

## 7. DILARANG

| ❌ Jangan | ✅ Ganti dengan |
|---|---|
| `<button class="px-4 py-2 …">` | `<BaseButton>` atau `.ui-btn .ui-btn-md` |
| `h-12` di tombol aplikasi | `h-9` (`.ui-btn-md`) |
| `h-10`, `h-11` di kontrol | `h-9` |
| Card dengan `p-6` | `p-4` |
| `space-y-6` / `gap-6` | `space-y-4` / `gap-4` |
| `px-4 py-3` di sel tabel | `px-3 py-2` |
| `bg-gray-900/60`, `bg-[#2563eb]`, `text-red-500` | token: `bg-(--bg-scrim)`, `bg-(--primary)`, `text-(--danger)` |
| `placeholder-(--text-soft)` (salah tulis) | `.ui-input` sudah mengatur `::placeholder` |
| Overlay chevron di samping `.ui-select` | hapus — chevron sudah otomatis |
| `rounded-3xl` / `rounded-2xl` | `rounded-md` |
| Root halaman dengan `p-6` | biarkan, `<main>` sudah `p-4` |

**Satu-satunya pengecualian hardcode warna:** palet kategori chart
(mis. `PIE_COLORS` di `Pages/Supervisor/Dashboard.vue`). Palet data harus punya
hue yang berbeda-beda, jadi tidak bisa dipetakan ke token semantik.

---

## 8. CHECKLIST "POLES HALAMAN X"

Kerjakan berurutan. **Jangan mengubah struktur/konsep halaman** — hanya kerapian.

1. **Root** — pastikan root memakai `ui-page` (atau `space-y-4`), dan **tidak** ada `p-4`/`p-6`/`py-2` tambahan.
2. **Header** — judul jadi `ui-page-title`, subjudul `ui-page-sub`, dibungkus `ui-page-head` + `ui-toolbar`.
3. **Tombol** — semua `<button>` fungsional diganti `<BaseButton>` / `.ui-btn`.
   Cek tidak ada `h-12`, `px-4`/`px-6` di tombol. Tombol ikon → `.ui-row-action`.
4. **Form** — `<input>`/`<select>` jadi `<TextInput>`/`<SelectInput>`, atau `.ui-input`/`.ui-select`.
   Field dibungkus `ui-field`; error pakai `ui-error`; helper pakai `ui-help`.
   Hapus overlay chevron di sebelah select.
5. **Card** — `p-6` → `p-4`; `rounded-xl`/`rounded-lg` → `rounded-md`; header pakai `ui-card-header`.
6. **Tabel** — daftar data wajib `<DataTable>` (bukan `<table>` mentah). Kolom status/enum →
   `<Badge>` dengan varian yang benar-benar ada; kolom bertingkat → slot `#item.<key>`; kolom
   aksi → `sortable: false`, `align: 'right'`, isi `.ui-row-action`. Loading & kosong lewat
   `:loading` / `:empty-text`, bukan blok spinner sendiri. Sel `px-4 py-3` → `px-3 py-2`;
   angka rata kanan. Rujukan bentuk: `Pages/Admin/Leave/Settings.vue` (lihat §4.5).
7. **Warna** — ganti semua warna hardcode ke token. Cek juga `bg-gray-*`, `text-red-*`, `border-red-*`, `bg-[#…]`.
8. **Spacing** — `space-y-6`→`space-y-4`, `gap-6`→`gap-4`, `mb-6`→`mb-3`/`mb-4`.
   Pastikan tidak ada padding bersarang.
9. **State** — loading pakai `.ui-spinner`, kosong pakai `.ui-empty`.
10. **Verifikasi** — `npm run build` harus sukses, lalu cek di **1366×768** pada **light & dark mode**.

---

## 9. CSS VARIABLE REFERENCE

### Warna (komposisi proyek ini dipertahankan)

```css
:root {
    --bg-main: #f8fafc;
    --bg-main-rgb: 248, 250, 252;
    --bg-sidebar: #ffffff;
    --bg-card: #ffffff;
    --bg-elevated: #f1f5f9;
    --bg-muted: #eef2f7;
    --bg-scrim: rgba(15, 23, 42, 0.6);
    --bg-hover: var(--bg-elevated);
    --bg-input: var(--bg-card);
    --bg-soft: var(--bg-elevated);
    --bg-sub: var(--bg-elevated);
    --bg-subtle: var(--bg-elevated);
    --text-main: #0f172a;
    --text-muted: #64748b;
    --text-soft: #94a3b8;
    --text-faint: #cbd5e1;
    --text-secondary: var(--text-muted);
    --text-warning: var(--warning);
    --primary: #0f766e;
    --primary-hover: #0d5e59;
    --primary-soft: #ccfbf1;
    --primary-glow: rgba(15, 118, 110, 0.18);
    --accent: #b7791f;
    --accent-hover: #92400e;
    --accent-soft: #fef3c7;
    --border-soft: #e2e8f0;
    --border-strong: #cbd5e1;
    --success: #059669;
    --warning: #d97706;
    --danger: #dc2626;
    --info: #0891b2;
}

.dark {
    --bg-main: #020617;
    --bg-main-rgb: 2, 6, 23;
    --bg-sidebar: #0f172a;
    --bg-card: #121f33;
    --bg-elevated: #16233d;
    --bg-muted: #1a2d4a;
    --bg-scrim: rgba(2, 6, 23, 0.7);
    --text-main: #f1f5f9;
    --text-muted: #94a3b8;
    --text-soft: #64748b;
    --text-faint: #334155;
    --primary: #14b8a6;
    --primary-hover: #2dd4bf;
    --primary-soft: rgba(20, 184, 166, 0.12);
    --primary-glow: rgba(20, 184, 166, 0.28);
    --accent: #f59e0b;
    --accent-hover: #fbbf24;
    --accent-soft: rgba(245, 158, 11, 0.12);
    --border-soft: #1e2e4a;
    --border-strong: #243451;
    --success: #10b981;
    --warning: #f59e0b;
    --danger: #ef4444;
    --info: #06b6d4;
}
```

Token warna di atas sengaja tidak diubah; seluruh aturan layout, density, dan
shell diatur lewat token terpisah (§10), jadi mengganti warna tidak pernah
mengubah ukuran apa pun.

---

## 10. ORIENTASI LAYOUT — TARGET LAPTOP HR 1366 × 768

Patokan utama aplikasi ini. Setiap halaman harus **terbaca utuh dan nyaman**
saat dibuka di resolusi itu (browser + bookmark bar membuat tinggi efektif
sekitar 650–700px, jadi setiap 8px berarti).

### 10.1 Anggaran ruang shell

```
┌──────────────┬───────────────────────────────────────────────────────┐
│ brand 48px   │ topbar 48px   ☰  judul halaman …  [switch][🔔][🌙][👤] │
├──────────────┼───────────────────────────────────────────────────────┤
│ nav          │ main — padding 12–16px                                │
│ (scroll)     │  ui-page-head → filter → kartu → tabel                 │
│ 220px / 72px │  area scroll tabel: 512px @768 (≈12–13 baris)          │
└──────────────┴───────────────────────────────────────────────────────┘
   footer 33px (satu baris)
```

| Bagian | Nilai | Token / kelas |
|---|---|---|
| Topbar | 48px | `--shell-topbar-h`, `.app-*` |
| Sidebar | 220px (≥1536px: 240px) | `--sidebar-w` |
| Sidebar ciut | 72px | `--sidebar-w-collapsed` |
| Kepala sidebar (logo) | 48px — sejajar topbar | `--shell-sidebar-head-h` |
| Nav sidebar | `100dvh − kepala sidebar`, scroll sendiri | `.app-nav` |
| Padding halaman | 16px; **12px di ≤1440px** | `--page-pad` → `.app-main` |
| Footer | ±33px, satu baris | `Layouts/*/Footer.vue` |
| Main @1366×768 | **1146 × 688** (sidebar ciut: 1288 × 688) | `.app-main` |
| Area scroll tabel | `100dvh − 16rem` → **512px @768** | `--table-max-h` |

### 10.2 Aturan mengikat

1. **Ukuran shell hanya lewat token.** Jangan tulis `w-55`, `ml-55`, `w-20`,
   atau `ml-20` lagi (kelas itu sudah dihapus). Pakai `.app-sidebar` /
   `.app-sidebar-collapsed` dan `.app-content` / `.app-content-collapsed`.
2. **Padding halaman hanya di `.app-main`** (`--page-pad`). Halaman tidak
   menambah `p-4`/`p-6` — sama seperti §6.
3. **Sidebar padat.** Baris menu = `h-9` (36px), anak menu = `py-1.5` (28px),
   padding nav `px-3 pt-1.5`. Inilah yang membuat 10 grup + submenu terbuka
   masih muat di 768px tanpa scroll. Jangan menggemukkan kembali ke `h-10`/`py-2`.
4. **Sidebar ciut = pengungkit utama** saat HR butuh lebar (payroll, laporan
   berkolom banyak): 220px → 72px menambah **148px** area main. Keadaan ciut
   disimpan di `localStorage` (`hris:sidebar:collapsed`) dan tombolnya ada di
   topbar (ikon ☰), bukan lagi tombol bulat yang menempel di tepi sidebar.
5. **Tooltip sidebar ciut wajib `position: fixed`.** `.app-nav` memakai
   `overflow-y: auto` (agar menu panjang bisa di-scroll di layar pendek), dan
   itu memotong elemen `absolute` yang keluar ke samping.
6. **Tabel: jangan atur tinggi sendiri.** `<DataTable>` mengambil tinggi area
   scroll dari `--table-max-h` dan padding sel dari `--row-py` / `--row-px`.
   Jangan tulis `max-h-[60vh]`, `px-4 py-3`, atau `h-[calc(100vh-…)]` di halaman.
7. **Chrome di atas tabel pertama maksimal ±20rem** (page head + satu baris
   filter + satu baris kartu statistik). Kalau lebih, tabel pertama hilang dari
   layar 768px dan HR harus scroll sebelum melihat data.
8. **Halaman panjang:** yang scroll adalah dokumen; topbar `sticky` dan sidebar
   `fixed` tetap di tempatnya. Jangan membuat scroller baru di dalam halaman.
9. **Verifikasi tiap perubahan layout di 1366 × 768** (light & dark) — bukan di
   layar monitor pengembang yang lebih besar.
