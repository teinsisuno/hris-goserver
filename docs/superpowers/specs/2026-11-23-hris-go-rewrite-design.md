# HRIS Go Rewrite — Design

**Tanggal:** 23 November 2026
**Status:** disetujui secara arah oleh pemilik produk; target sprint: 24 Nov 2026 14.00 (demo/test web Core).

## Tujuan

Mengganti backend Laravel HRIS (`C:\laragon\www\kusmajalengka2.megakomsel.com`) dengan backend Go, tanpa mengubah frontend Vue (227 halaman, 151 route, ~85 ribu baris). Sekaligus memperbaiki bug backend dan menyiapkan engine Supervisor. Desktop offline menyusul.

## Keputusan yang sudah dikunci

- **Big-bang**: aplikasi baru menggantikan yang lama setelah selesai. Tidak ada dua aplikasi menulis DB yang sama di produksi.
- **Data**: salinan MySQL produksi (`kusmajalengka`) dipakai sebagai DB pengembangan (`hris_go`). Cutover produksi = dump/import pada jendela beku.
- **Desktop**: satu desktop per cabang, full operasional offline maksimal 3 hari; replika penuh DB. Menyusul setelah Core web.
- **Supervisor (B4)**: engine dengan data sendiri, dua mode import — `.bin` mengambil dari `att_prepares`, Excel mengambil raw fingerprint. Dikerjakan setelah Core.
- **Frontend dipertahankan**: 80% konsep UI sama; halaman yang backend-nya tidak ada dilengkapi atau diputuskan kemudian, bukan dihapus diam-diam.

## Arsitektur

```
Vue SPA (tidak berubah)
   │  /api/*  (Bearer token, snake_case, bentuk respons persis Laravel)
   ▼
Go HTTP server (chi) ── middleware auth + permission + throttle
   │
   ├── internal/modules/<domain>   handler + service per modul
   ├── internal/auth               token Sanctum-compatible, spatie-compatible permission
   ├── internal/httpx              response/pagination helpers
   └── GORM + raw SQL ── MySQL (skema sama dengan produksi)
   │
   └── static: /assets (Vite build), /storage (file publik), SPA fallback
```

- **Router**: `github.com/go-chi/chi/v5`. Urutan route statis sebelum wildcard (`/employees/options` sebelum `/employees/{id}`).
- **DB**: GORM (`gorm.io/gorm`) untuk CRUD + `db.Raw` untuk laporan/agregasi. Skema TIDAK diubah. AutoMigrate dimatikan.
- **Auth**: token opaque Sanctum (`id|plaintext`, SHA-256 di `personal_access_tokens`), TTL 12 jam / 168 jam `remember`. Password bcrypt `$2y$` (prefix dinormalkan ke `$2a$` sebelum verifikasi).
- **Permission**: baca tabel spatie (`model_has_permissions`, `model_has_roles`, `role_has_permissions`, `permissions`). Middleware `RequirePermission("nama persis")`. Login menolak user tanpa permission.
- **Frontend serving**: `web/` berisi sumber Vue + Vite standar; hasil build `web/dist` disajikan Go. HTML shell meniru `welcome.blade.php` (div#app, skrip tema, Boxicons).
- **Jobs**: goroutine + tabel `jobs`/status di memori; endpoint polling import/audit tetap sama.
- **Ekspor**: `excelize` untuk seluruh xlsx; PDF cuti via HTML-to-PDF (pustaka dipilih saat implementasi); print HTML dari template yang dikonversi.

## Aturan kompatibilitas kontrak (mengikat)

1. Bentuk respons mengikuti endpoint lama; ada 4 variasi: ResourceCollection `{data,links,meta}`, wrapper `{paginated,stats}`, `{data:[...]}`, dan objek telanjang `{token,user}`. Jangan menyeragamkan.
2. Key snake_case. ID numerik (frontend memakai `===`). Boolean asli (bukan 0/1 string).
3. Error: 401 (token dihapus frontend), 403 `{message}`, 422 `{message, errors:{field:[...]}}`.
4. Tanpa CSRF; hanya Bearer.
5. Download: `Content-Disposition: attachment; filename=...`; print mengembalikan HTML mentah (`res.text()`).
6. Jangan mengubah string permission (termasuk `view salary_grades`).
7. Route statis didaftarkan sebelum `{id}`.

## Cakupan sprint 24 Nov 14.00

Prioritas alur: login/user/company → dashboard → master & organisasi → karyawan → jadwal → kehadiran → cuti → payroll/BPJS/PPh → laporan & ekspor → pengaturan lain.

Di luar sprint ini: sync desktop, engine Supervisor B4, mobile di luar 3 endpoint, file manager tingkat lanjut, webpush produksi.

## Verifikasi

- Server berjalan dengan DB salinan; login beberapa akun nyata.
- Skrip contract sweep memanggil setiap GET path yang dipakai frontend dan mencatat status + bentuk.
- Alur utama diuji end-to-end terhadap data asli (bukan fixture).
- Laravel lama tetap tersedia sebagai oracle pembanding respons saat pengembangan.
