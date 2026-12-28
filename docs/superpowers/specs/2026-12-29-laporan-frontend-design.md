# Desain Frontend Modul Laporan Baru

**Tanggal:** 2026-12-29
**Status:** disetujui (pendekatan A — shell bersama + registry)
**Catatan kerja:** `docs/laporan_baru.md`

## Tujuan

Membuat kerangka tampilan bersama untuk seluruh halaman laporan baru di
`web/src/Pages/Admin/Laporan`, agar tiap halaman (satu laporan = satu sheet
seperti file `docs/OKTOBER/10. ABSEN MAJALENGKA OKTOBER  2026 (1).xlsx`)
tampil konsisten: pemilih work base, rail kelompok halaman, aksi pengaturan
dan export, judul + periode + export halaman, lalu isi tabel.

## Istilah

- **Kelompok halaman** — isi submenu Laporan (mis. Laporan Absensi, Laporan
  Rekapitulasi). Tampil sebagai rail vertikal berisi ikon tiap halaman.
- **Halaman laporan** — satu laporan (setara satu sheet di file contoh):
  judul, periode, dan tabel yang bisa terbagi menjadi section (mis.
  `GAJI OKT'26`: `A. KARYAWAN ALL IN`, `B. KARYAWAN (TETAP)`,
  `C. KARYAWAN (KONTRAK)`).
- **Laporan tunggal** — halaman laporan di luar kelompok; tanpa rail.
- **Work base** — konteks laporan; bisa diganti bebas oleh user, tersimpan di
  URL `?work_base=KODE`, dan ditampilkan sebagai penanda di judul.

## Non-goal (tahap ini)

- Data asli / endpoint backend per laporan (diinstruksikan per halaman nanti).
- Menu sidebar Laporan baru (ditambahkan setelah laporan selesai; lihat
  `docs/laporan_baru.md`).
- Menghapus laporan lama (`internal/modules/reports`, `Pages/Admin/Reports`).

## Pendekatan

- **A (dipilih): shell bersama + registry.** Komponen layout reusable
  (work base, rail, aksi grup, kepala halaman) + file registry yang
  mendefinisikan kelompok → halaman. Halaman baru cukup mendaftar dan mengisi
  slot konten.
- **B (ditolak): tiap halaman menyalin template** seperti laporan lama —
  duplikasi besar, perubahan shell harus diulang di semua halaman.

## Struktur Tampilan

```
┌──────────────────────────────────────────────────────────────────────────┐
│ WORK BASE [KJ — Kantor Pusat ▾]                  [⚙ Pengaturan] [Export Grup] │
├──────┬───────────────────────────────────────────────────────────────────┤
│  🗂  │  Judul halaman  [badge KJ — Kantor Pusat]   [Periode ▾] [Export] │
│  📅  │  ────────────────────────────────────────────────────────────────  │
│  📊  │  Isi halaman (slot: filter tambahan, ringkasan, tabel/section)    │
└──────┴───────────────────────────────────────────────────────────────────┘
```

- Bar atas dan rail berada dalam satu panel `ui-card` berbingkai, mengikuti
  token `uistyle.md` (warna token, kontrol `h-9`, `rounded-md`, target
  1366×768, light & dark).
- **A (bar atas kiri):** dropdown work base berlabel `WORK BASE`; nilai
  tampil `KODE — Nama`. Jika hanya satu work base, tampil teks statis.
- **B (bar atas kanan):** untuk halaman dalam kelompok → tombol `Pengaturan`
  (section lintas halaman kelompok) + `Export Grup` (satu file xlsx, satu
  sheet per halaman); untuk laporan tunggal → tombol `Pengaturan` milik
  halaman itu sendiri, tanpa Export Grup.
- **Rail kiri:** ikon tiap halaman kelompok (tooltip nama halaman); ikon aktif
  disorot `--primary-soft` + garis aksen `--primary`; klik berpindah halaman
  dengan mempertahankan `?work_base`.
- **Kepala halaman (dalam konten):** judul + badge work base di kiri; dropdown
  Periode + tombol Export halaman di kanan (slot/actions dari halaman).
- **Isi:** slot default untuk filter tambahan, ringkasan, dan tabel/section.

## Komponen & Kontrak

| File | Tanggung jawab |
|---|---|
| `web/src/Pages/Admin/Laporan/registry.js` | Daftar kelompok (`key`, `label`, `icon`, `pages`) dan halaman (`key`, `label`, `icon`, `title`, `component`), plus lookup. |
| `web/src/Pages/Admin/Laporan/composables/useLaporanContext.js` | State work base bersama: baca/tulis query `?work_base=`, fallback `localStorage` (`hris:laporan:work_base`), daftar opsi work base (prop dari luar). |
| `web/src/Pages/Admin/Laporan/Layouts/LaporanShell.vue` | Bar atas (work base + aksi kelompok/tunggal), rail vertikal, slot konten. Props: `group` (objek kelompok atau null), `activePage`, `workBases`, `modelValue` (work base terpilih), `canManage`. Emit: `update:modelValue`, `open-settings`, `export-group`. |
| `web/src/Pages/Admin/Laporan/Layouts/LaporanPage.vue` | Kepala halaman: `title`, `workBaseLabel` (badge), `periods`, `periodId`, emit `update:periodId`, `export`; tombol export dengan prop `exportDisabled`/`exporting`; slot `filters`, default. |
| `web/src/Pages/Admin/Laporan/Layouts/LaporanSettingsModal.vue` | Modal pengaturan section: menerima `title`, `pages` (`[{key,label,sections:[{key,label,enabled}]}]`), toggle tampil/sembunyi per section, emit `save`/`close`. |
| `web/src/Pages/Admin/Laporan/Demo/Index.vue` | Halaman pratinjau sementara (route `/admin/laporan/contoh`) berisi data contoh untuk menilai desain; dihapus setelah halaman nyata tersedia. |

## Perilaku

- **Work base** disimpan di query `?work_base=KODE`. Ganti dropdown → update
  query (tanpa reload) dan `localStorage`; semua halaman dalam kelompok
  membaca nilai yang sama. Badge di judul adalah penanda non-interaktif.
- **Periode** tetap milik tiap halaman (bisa berbeda per laporan).
- **Pengaturan** membuka `LaporanSettingsModal`; isi section per halaman
  disuplai backend nanti; untuk tahap shell, modal menerima data lewat props.
- **Export Grup / Export halaman** untuk tahap shell memanggil handler induk
  (emit); implementasi file menyusul per halaman.

## Yang diserahkan ke implementasi

- Nama persis class/utility mengikuti `app.css` dan `uistyle.md`.
- Ikon memakai Boxicons (`bx bx-*`).
- Route pratinjau memakai izin `reports`/`view` sementara.
