# Panduan Agent — hris-goserver

Backend Go (chi + GORM/MySQL) + frontend Vue 3 (Vite, `web/`, hasil build di `web/dist` yang
disajikan dari disk lewat `WEB_DIR`). Baca dokumen ini sebelum mengubah kode.

## Sistem Update & Rilis — WAJIB dibaca sebelum perubahan

HRIS Go punya **tombol Update di aplikasi** dan **installer Inno Setup**. Detail lengkap:
`docs/sistem-update.md`. Riwayat perubahan: `docs/perubahan-sistem-update.md`.

Aturan yang harus dipatuhi setiap agent saat melakukan perubahan:

1. **Versi build** ada di `internal/buildinfo/buildinfo.go` (`Version`, default `0.0.0`) dan
   diisi saat build lewat ldflags oleh `scripts/build-release.ps1 -Version X.Y.Z`. Jangan
   hardcode versi di tempat lain.
2. **Rilis ke pengguna hanya lewat script**:
   ```powershell
   powershell -ExecutionPolicy Bypass -File scripts\build-release.ps1 -Version 1.2.3
   ```
   Script membangun `web/dist`, `hris.exe` berversi, `dist\hris-windows-1.2.3.zip` (paket update),
   `dist\release-bundle\`, dan `dist\HRIS-Setup-1.2.3.exe`. Jangan membuat zip update manual
   (entry backslash akan ditolak zip-slip updater).
3. **Format paket update tetap**: zip berisi `hris.exe` di root + `web/dist/**` dengan entry
   ber-`/`. Updater (`internal/updater`) memvalidasi `hris.exe` dan `web/dist/index.html`.
   Jika mengubah struktur ini, ubah juga `internal/updater` + test + `scripts/build-release.ps1`.
4. **Unggah rilis ke update-server** (panel admin `http://127.0.0.1:5454/admin` atau domain
   tunnel): aplikasi slug `hris`, platform `windows`, versi `X.Y.Z`, file `hris-windows-X.Y.Z.zip`.
   Versi di release note/panel harus sama dengan ldflags build.
5. **Perubahan database**: tidak ada migrasi otomatis. Tambahkan file SQL di
   `scripts/YYYY-MM-DD-<nama>.sql`, perbarui juga `internal/provision/sql/schema.sql` / seed agar
   instalasi baru (`hris.exe provision` / installer) memakai skema terbaru, dan sebutkan nama file
   `.sql` persis di catatan rilis update-server — UI mendeteksi `*.sql` di catatan rilis dan
   menampilkan peringatan migrasi manual.
6. **Jika mengubah perilaku update/installer** (config `UPDATE_*`, endpoint `/api/system/update*`,
   `UpdateButton.vue`, `installer/hris.iss`, `build-release.ps1`): perbarui `docs/sistem-update.md`,
   tambahkan catatan di `docs/perubahan-sistem-update.md`, dan jalankan test terkait.
7. **Endpoint update hanya untuk role `superadmin`** (`auth.RequireRole("superadmin")`). Jangan
   membuka `/api/system/update*` untuk user biasa.
8. **Installer**: edit `installer/hris.iss`; uji kompilasi dengan ISCC
   (`C:\Program Files (x86)\Inno Setup 6\ISCC.exe`). Instalasi baru menulis `.env` lalu menjalankan
   `hris.exe provision`; jika `.env` sudah ada, installer mempertahankan konfigurasi & database.
   Jangan menaruh kredensial/rahasia di installer.
9. **Frontend**: setelah mengubah `web/src`, jalankan `cd web && npm run build` (atau
   `build-release.ps1`) agar `web/dist` terbaru ikut paket/update. `web/dist` tidak di-commit.
10. **Jangan commit** `.env`, `dist/`, atau `update-staging/`.

## Perintah Penting

```powershell
# build backend
go build ./...

# test terkait update/instalasi
go test ./internal/updater/ ./internal/modules/system/ ./internal/config/ ./internal/provision/

# build frontend
cd web; npm run build; cd ..

# release lengkap (zip update + installer)
powershell -ExecutionPolicy Bypass -File scripts\build-release.ps1 -Version 1.2.3

# provisioning manual (instalasi baru)
.\hris.exe provision           # database target harus kosong
.\hris.exe provision -reset    # DROP lalu buat ulang (destruktif)
```

## Struktur Singkat

- `cmd/hris/main.go` — entrypoint server + subcommand `provision`; wiring `updater.Service`.
- `internal/router/router.go` — mount semua modul; `/api/health` memuat `version`.
- `internal/modules/<modul>/` — handler per modul (pola `Mount(r, d)`).
- `internal/updater/` — cek/unduh/verifikasi/apply update.
- `internal/config/` — konfigurasi `.env` (termasuk `UPDATE_*`).
- `internal/provision/` — skema + seed database instalasi baru (SQL di-embed).
- `web/src/` — Vue; store di `Stores/`, komponen di `Components/`, layout di `Layouts/`.
- `docs/` — dokumentasi teknis & rencana; `docs/agent-brief.md` berisi aturan modul lama.

## Konvensi Lama yang Tetap Berlaku

- Respons error API: `{"message": "..."}` (401/403/404/422/409/400); sukses data dibungkus
  `{"data": ...}` untuk endpoint sistem.
- Auth hanya Bearer token (tanpa CSRF).
- Jangan mengubah database produksi tanpa izin; test unit memakai fake/httptest.
