# Dokumen Perubahan — Sistem Update Otomatis & Installer

Tanggal: 2026-12-18
Workspace: `D:\hris-goserver`
Terkait: `docs/sistem-update.md`, `CLAUDE.md`, server update di `D:\update-server` (tidak diubah).

## Ringkasan Perubahan

Menambahkan tiga kemampuan pada HRIS Go:

1. **Tombol Update di aplikasi** (ala VS Code / DeepSeek Harness): server mengecek update ke
   update-server, mengunduh paket di latar belakang, memverifikasi SHA-256, mengekstrak ke staging;
   superadmin melihat tombol **Update ke vX.Y.Z** di topbar, klik → pasang + restart + reload.
2. **Paket rilis & skrip build**: `scripts/build-release.ps1 -Version X.Y.Z` menghasilkan
   `hris.exe` berversi, zip update `hris-windows-X.Y.Z.zip`, dan installer.
3. **Installer Windows (Inno Setup 6)**: `installer/hris.iss` — wizard port + update + MySQL,
   menulis `.env`, menjalankan `hris.exe provision` (database baru), shortcut, autostart opsional.
   Subcommand `hris.exe provision` ditambahkan ke binary utama.

## File Baru

| File | Isi |
|------|-----|
| `internal/buildinfo/buildinfo.go` | Variabel `Version` yang diisi `-ldflags "-X hris/internal/buildinfo.Version=x.y.z"`; default `0.0.0` |
| `internal/updater/updater.go` | `Service`: `Status`, `Start`, `CheckNow`, `ApplyAndRestart`; unduh + SHA-256 + ekstraksi zip aman zip-slip; skrip PowerShell apply |
| `internal/updater/launch_windows.go` | Menjalankan skrip PowerShell terdetach (`DETACHED_PROCESS`) |
| `internal/updater/launch_other.go` | Error stub non-Windows |
| `internal/updater/updater_test.go` | Test: disabled, cek+unduh ready, tanpa update, checksum salah, zip-slip, isi bundle kurang, apply+restart (fake launch), quote skrip, cek gagal mempertahankan ready |
| `internal/modules/system/module.go` | Endpoint `GET /api/system/update`, `POST /api/system/update/check`, `POST /api/system/update/apply` (Bearer + role `superadmin`) |
| `internal/modules/system/module_test.go` | Test handler: status disabled/nil, apply 400/409, check mengembalikan status |
| `internal/config/update_test.go` | Test default/env/disable konfigurasi update |
| `web/src/Stores/update.js` | Pinia store: polling status (1 detik saat downloading, 60 detik normal), `checkNow`, `applyUpdate`, menunggu `/api/health` lalu reload |
| `web/src/Components/UpdateButton.vue` | Tombol topbar + modal: versi, progres, catatan rilis, peringatan file SQL, tombol Update/Periksa Lagi |
| `scripts/build-release.ps1` | Build frontend, `hris.exe` berversi, bundle installer, zip update (forward-slash), kompilasi Inno Setup |
| `installer/hris.iss` | Installer Inno Setup 6: wizard 2 halaman (aplikasi + DB), `.env`, `hris.exe provision`, shortcut, autostart |
| `docs/sistem-update.md` | Panduan teknis sistem update & installer |
| `docs/perubahan-sistem-update.md` | Dokumen perubahan ini |
| `CLAUDE.md`, `AGENTS.md` | Petunjuk teknis untuk agent di workspace hris-goserver |
| `dist/.gitignore`, `update-staging/.gitignore` | Mengabaikan artefak build/runtime |
| `internal/provision/*`, `cmd/provision/*` | (Sudah ada di working tree sebelumnya) provisioning database; kini dipakai `hris.exe provision` dan installer |

## File Diubah

| File | Perubahan |
|------|-----------|
| `internal/config/config.go` | Field `UpdateEnabled`, `UpdateServerURL`, `UpdateAppSlug`, `UpdateAPIKey`, `UpdatePlatform`, `UpdateCheckIntervalHours`, `UpdateStagingDir` + parsing `.env` |
| `internal/core/deps.go` | Tambah `Updater *updater.Service` |
| `internal/router/router.go` | Mount `system.Mount(r, d)`; `/api/health` menyertakan `version` |
| `cmd/hris/main.go` | Subcommand `provision`; konstruksi `updater.Service` + `Start`; restart channel menggantikan sinyal tunggal; shutdown tetap graceful |
| `web/src/Layouts/Admin/Topbar.vue` | Import + render `<UpdateButton />` sebelum NotificationBell |
| `web/src/Layouts/Supervisor/Topbar.vue` | Sama seperti Admin Topbar |
| `start.bat` | `if not exist "go.mod" set HRIS_SKIP_BUILD=1` agar instalasi tanpa source tidak mencoba `go build` |
| `update.bat` | Menolak jalan bila tidak ada `.git` (instalasi hasil installer harus pakai tombol Update) |

Tidak diubah: `D:\update-server` (sudah mendukung platform `windows` + file `.zip`, API `latest`/`download`).

## Alur Baru

```
app start ──► updater.Start(ctx)  (cek setelah 3 dtk, lalu tiap UPDATE_CHECK_INTERVAL_HOURS)
                │
                ├─ GET {UPDATE_SERVER_URL}/api/v1/apps/hris/windows/latest?current=<versi>
                │
                ├─ has_update=false ─► phase=idle
                └─ has_update=true  ─► phase=downloading
                       ├─ unduh zip ke update-staging/package.zip.tmp (progres bytes)
                       ├─ verifikasi size + sha256
                       ├─ ekstrak ke update-staging/staged (tolak zip-slip)
                       ├─ validasi staged/hris.exe + staged/web/dist/index.html
                       └─ phase=ready / error
topbar (superadmin) ──► UpdateButton polling GET /api/system/update
klik "Update Sekarang" ──► POST /api/system/update/apply
   ├─ tulis skrip PowerShell sementara + jalankan terdetach
   ├─ server shutdown ±700ms (graceful)
   ├─ skrip: tunggu PID keluar → timpa hris.exe → ganti web/dist → hapus staging → start hris.exe
   └─ frontend poll GET /api/health sampai version == target → window.location.reload()
```

## Keputusan Desain

- **Paket zip berisi `hris.exe` + `web/dist`** (bukan embed frontend) agar sesuai arsitektur
  sekarang (`WEB_DIR=./web/dist` dari disk) dan tidak mengubah cara serve frontend.
- **Update otomatis hanya superadmin** (`RequireRole("superadmin")`) — sesuai pola RBAC repo.
- **Auto-download setelah cek** (mirip VS Code/DeepSeek Harness), tombol berubah menjadi siap
  dipasang; jika gagal, modal menyediakan "Periksa Lagi".
- **Staging terpisah** (`update-staging/`) dan swap hanya saat apply; file live tidak disentuh
  sampai superadmin menekan Update.
- **Helper PowerShell** untuk swap + restart (bukan batch) agar quoting path/argumen lebih aman;
  script menunggu PID, menimpa exe, ganti `web/dist`, start ulang, dan menghapus dirinya.
- **Deteksi file SQL dari catatan rilis** dengan regex `*.sql`; UI menampilkan peringatan migrasi
  manual (tidak ada eksekusi SQL otomatis).
- **Versi default `0.0.0`** (valid semver) bila build tanpa ldflags; rilis wajib memakai script
  yang menyisipkan versi sebenarnya.
- **Installer mempertahankan `.env`/database** bila `.env` sudah ada (reinstall/repair) dan
  melewati provisioning; instalasi baru menulis `.env` + menjalankan `hris.exe provision`.
- **Folder `{app}` diberi izin modify untuk Users** agar tombol Update bisa menimpa `hris.exe`
  dan `web/dist` tanpa elevation.
- **Zip update ditulis dengan entry bergaris miring `/`** manual via `ZipArchive` agar lolos
  validasi zip-slip updater.

## Verifikasi yang Sudah Dijalankan

- `go build ./...` — lulus.
- `go test ./internal/updater/ ./internal/modules/system/ ./internal/config/ ./internal/provision/` — lulus.
- `cd web && npm run build` — lulus.
- `powershell -ExecutionPolicy Bypass -File scripts\build-release.ps1 -Version 1.0.0` — lulus:
  - `dist\release-bundle\hris.exe` (ldflags `-X hris/internal/buildinfo.Version=1.0.0` terverifikasi via `go version -m`)
  - `dist\hris-windows-1.0.0.zip` (~19 MB, entry `hris.exe` + `web/dist/...` bergaris miring `/`)
  - `dist\HRIS-Setup-1.0.0.exe` (~18 MB, ISCC compile sukses)
- Belum diuji end-to-end terhadap MySQL/instalasi Windows nyata (perlu PC target + MySQL).
  Unit test updater memakai fake update-server HTTP + zip sungguhan.

## Keterbatasan & Tindak Lanjut

- Zip dan installer belum ditandatangani (code signing) — SmartScreen bisa menampilkan peringatan.
- Upload zip ke update-server masih manual lewat panel admin; belum ada perintah upload otomatis.
- Password superadmin default dari seed (`superadmin@uranop.com` / `PassTersulit2026`) belum
  diubah lewat wizard installer; ganti setelah login pertama (bisa ditambah di iterasi berikutnya).
- Migrasi SQL tetap manual; tidak ada eksekusi/validasi migrasi otomatis.
- Tidak ada update diferensial (selalu unduh zip penuh).
- Update hanya didukung di Windows (target `hris.exe`).
- Proses `hris.exe` baru hasil restart dibuka lewat `Start-Process` (jendela console baru, mirip
  `start.bat`); tidak ada manajemen service Windows.
- `apply` mematikan seluruh instance di folder yang sama; instance di folder berbeda tidak terdampak.
