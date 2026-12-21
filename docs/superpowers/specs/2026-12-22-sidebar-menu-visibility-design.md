# Desain: Pengaturan Submenu Sidebar (Data Karyawan & Kehadiran)

Tanggal: 2026-12-22

## Maksud & Alasan

Di `/admin/settings` tab **Umum**, admin dapat memilih submenu mana saja dari menu
**Data Karyawan** dan **Kehadiran** (sidebar admin) yang ditampilkan. Tujuannya agar
sidebar lebih ringkas sesuai modul yang dipakai.

## Tujuan / Non-tujuan

- Tujuan: sakelar tampil/sembunyi per submenu untuk dua grup menu tersebut di sidebar admin.
- Non-tujuan: mengubah akses RBAC (submenu yang disembunyikan tetap dapat dibuka via URL),
  bukan preferensi per-user, dan tidak memengaruhi sidebar supervisor.

## Keputusan (disetujui pengguna)

- **Global / instance-wide**, disimpan di tabel `system_settings` group `general`
  bersama pengaturan umum lain (Zona Waktu, Format Tanggal, Bahasa, Mata Uang).
- Berlaku untuk **sidebar admin** (`web/src/Layouts/Admin/Sidebar.vue`) saja.
- Submenu yang disembunyikan **hanya hilang dari sidebar**; route dan permission tetap.
- **Default semua tampil** (tidak ada data = perilaku sekarang).
- Identitas submenu memakai **route path** (stabil bila judul berubah).

## Pendekatan

Satu-satunya cara yang masuk akal: simpan daftar route yang disembunyikan sebagai satu
nilai JSON string di `system_settings` (group `general`, key `sidebar_hidden_menus`),
dibaca lewat endpoint ringan yang bisa diakses semua user terautentikasi (karena sidebar
dimuat untuk semua admin, termasuk yang tidak punya izin `view settings`).

Endpoint baru: `GET /api/v1/settings/sidebar-hidden-menus` (auth saja) →
`{"data": {"hidden_routes": [...]}}`.

`POST /api/v1/settings/general` tetap dipakai untuk menyimpan, menerima field opsional
`sidebar_hidden_menus` (array string; divalidasi hanya route yang dikenal dari dua grup
tersebut).

## Bagian yang Akan Diubah

- Backend `internal/modules/settings/system_settings.go` + `module.go`: konstanta daftar
  route yang boleh disembunyikan, parsing/penyimpanan JSON, endpoint baru, validasi di
  `updateGeneral`, default `[]` di `getGeneral`.
- Frontend:
  - `web/src/Stores/sidebarMenu.js` (Pinia) — menyimpan `hiddenRoutes`, memuat sekali dari
    endpoint baru, dan dipakai Sidebar + GeneralSettings.
  - `web/src/Layouts/Admin/Sidebar.vue` — filter children dengan `hiddenRoutes`.
  - `web/src/Pages/Admin/Settings/Partials/GeneralSettings.vue` — bagian "Menu Sidebar"
    berisi checkbox per submenu (dikelompokkan Data Karyawan & Kehadiran) pada mode edit,
    ringkasan pada mode lihat, simpan lewat `/api/v1/settings/general`.
- Test Go untuk parsing/validasi dan route baru.

## Yang Diserahkan ke Builder

- Tata letak UI bagian baru di tab Umum mengikuti gaya kartu yang ada.
- Detail validasi (route tak dikenal ditolak 422 dengan pesan `{"message": ...}`).
