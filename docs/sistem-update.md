# Sistem Update Otomatis & Installer HRIS Go

Dokumen ini menjelaskan cara kerja tombol **Update** di aplikasi, cara merilis versi baru,
dan cara membangun installer untuk instalasi baru. Wajib dibaca sebelum mengubah kode yang
berkaitan dengan rilis/instalasi.

## Ringkasan

- Server HRIS (`hris.exe`) memeriksa versi terbaru ke **update-server** (proyek `D:\update-server`,
  default `http://127.0.0.1:5454`, bisa lewat Cloudflare Tunnel).
- Jika ada versi baru, paket update (`hris-windows-<versi>.zip`) diunduh otomatis di latar
  belakang, diverifikasi SHA-256 + ukurannya, lalu diekstrak ke folder staging.
- Superadmin melihat tombol **Update ke vX.Y.Z** di topbar. Klik → server memasang paket
  (menimpa `hris.exe` dan `web/dist`), restart, lalu browser memuat ulang otomatis.
- Instalasi baru memakai **installer Windows** (`dist\HRIS-Setup-<versi>.exe`, Inno Setup 6)
  yang menanyakan port + koneksi MySQL, menulis `.env`, dan menjalankan provisioning database.
- Database **tidak punya migrasi otomatis**. File `.sql` yang menyertai rilis tetap diterapkan
  manual; UI mendeteksi nama file `.sql` di catatan rilis dan menampilkan peringatan.

## Peta File

| File | Peran |
|------|-------|
| `internal/buildinfo/buildinfo.go` | `Version` (diisi saat build lewat `-ldflags`); default `0.0.0` |
| `internal/config/config.go` | Field & default konfigurasi `UPDATE_*` dari `.env` |
| `internal/updater/updater.go` | Cek versi, unduh, verifikasi SHA-256, ekstrak zip, buat skrip apply |
| `internal/updater/launch_windows.go` | Menjalankan skrip PowerShell terdetach (default Windows) |
| `internal/updater/launch_other.go` | Stub non-Windows (update otomatis hanya Windows) |
| `internal/updater/updater_test.go` | Unit test cek/unduh/zip-slip/apply |
| `internal/modules/system/module.go` | Endpoint `/api/system/update*` (khusus role `superadmin`) |
| `internal/modules/system/module_test.go` | Test handler status/check/apply |
| `internal/core/deps.go` | `Deps.Updater *updater.Service` |
| `internal/router/router.go` | Mount `system.Mount`; `/api/health` menyertakan `version` |
| `cmd/hris/main.go` | Subcommand `provision`; wiring updater; restart saat update |
| `web/src/Stores/update.js` | Pinia store polling status update |
| `web/src/Components/UpdateButton.vue` | Tombol update + modal progres/catatan rilis/peringatan SQL |
| `web/src/Layouts/Admin/Topbar.vue`, `Supervisor/Topbar.vue` | Tempat tombol update |
| `scripts/build-release.ps1` | Build frontend + `hris.exe` berversi + zip update + installer |
| `installer/hris.iss` | Skrip Inno Setup 6 (wizard port/update/DB + provisioning) |
| `internal/provision/`, `cmd/provision/` | Provisioning database instalasi baru |
| `start.bat` | Skip `go build` bila tidak ada `go.mod` (instalasi hasil installer) |
| `update.bat` | Hanya untuk clone git pengembangan; menolak jalan tanpa `.git` |

## Konfigurasi `.env`

| Key | Default | Keterangan |
|-----|---------|------------|
| `UPDATE_ENABLED` | aktif bila `UPDATE_SERVER_URL` terisi | `0`/`false` mematikan fitur walau URL diisi |
| `UPDATE_SERVER_URL` | kosong | Basis URL update-server, mis. `http://127.0.0.1:5454` atau `https://update.domainmu.com` |
| `UPDATE_APP_SLUG` | `hris` | Slug aplikasi di update-server |
| `UPDATE_API_KEY` | kosong | API key aplikasi (header `X-API-Key`); kosongkan bila aplikasi publik |
| `UPDATE_PLATFORM` | `windows` | Platform yang diminta ke update-server |
| `UPDATE_CHECK_INTERVAL_HOURS` | `6` | Interval cek berkala di latar belakang (cek pertama ±3 detik setelah start) |
| `UPDATE_STAGING_DIR` | `./update-staging` | Folder unduhan + ekstraksi sementara |

Bila `UPDATE_SERVER_URL` kosong (default clone dev), fitur nonaktif dan tombol tidak muncul.

## Alur di Server

1. `updater.Start(ctx)` menjalankan cek pertama setelah 3 detik lalu tiap interval.
2. `GET /api/v1/apps/{slug}/{platform}/latest?current=<versi-terpasang>` ke update-server.
3. Jika `has_update`:
   - status: `phase=downloading`, `latest_version`, `release_notes`, `sql_files`, `total_bytes`.
   - unduh file ke `update-staging/package.zip.tmp`, hitung SHA-256 + ukuran; gagal → `phase=error`.
   - verifikasi `sha256` dan `size` harus cocok; ekstrak ke `update-staging/staged/`
     dengan proteksi zip-slip (tolak `..`, path absolut, backslash, drive letter).
   - paket wajib berisi `hris.exe` di root dan `web/dist/index.html`. Gagal → `phase=error`.
   - sukses → `phase=ready`, `ready_version=<versi>`.
4. Saat superadmin menekan **Update Sekarang** → `POST /api/system/update/apply`:
   - server menulis skrip PowerShell sementara, menjalankannya terdetach, lalu mematikan diri
     (±700 ms kemudian) lewat graceful shutdown.
   - Skrip menunggu PID lama keluar (maks 60 detik), menimpa `hris.exe`, mengganti `web/dist`,
     menghapus `update-staging`, menjalankan `hris.exe` lagi dari folder aplikasi, lalu menghapus
     dirinya sendiri.
   - Frontend polling `GET /api/health` sampai `version` sama dengan versi target, lalu reload.

Selama `phase=ready`, cek ulang dilewati sampai update dipasang atau server restart.
Jika cek gagal saat sudah `ready`, status `ready` dipertahankan.

### Status JSON (`GET /api/system/update`, dibungkus `{ "data": ... }`)

```json
{
  "enabled": true,
  "current_version": "1.0.0",
  "latest_version": "1.2.0",
  "has_update": true,
  "release_notes": "Perbaikan absensi.\nMigrasi: scripts/2026-12-18-foo.sql",
  "published_at": "2026-12-18T07:00:00Z",
  "phase": "ready",
  "progress_bytes": 19900000,
  "total_bytes": 19900000,
  "ready_version": "1.2.0",
  "error": "",
  "sql_files": ["scripts/2026-12-18-foo.sql"],
  "checked_at": "2026-12-18T08:00:00Z"
}
```

`phase`: `idle` | `checking` | `downloading` | `ready` | `applying` | `error`.

### Endpoint

| Method | Path | Akses | Keterangan |
|--------|------|-------|------------|
| GET | `/api/system/update` | Bearer + role `superadmin` | Status updater |
| POST | `/api/system/update/check` | sama | Cek sekarang (memicu unduhan bila ada update) |
| POST | `/api/system/update/apply` | sama | Pasang paket `ready` + restart; `409` bila belum siap, `400` bila fitur nonaktif |
| GET | `/api/health` | publik | `{status, time, version}` — dipakai frontend menunggu restart |

## Format Paket Update

`hris-windows-<versi>.zip` dibuat oleh `scripts/build-release.ps1`:

```
hris.exe
web/dist/index.html
web/dist/assets/...
```

Hanya dua bagian itu yang dibutuhkan updater. Jangan membuat zip secara manual dengan
`Compress-Archive` PowerShell 5.1 (entry bisa memakai backslash dan ditolak proteksi zip-slip).
Versi di zip (dalam `hris.exe` via ldflags) harus sama dengan versi rilis di update-server.

## Prosedur Rilis (wajib untuk perubahan yang sampai ke pengguna)

1. **Jika ada perubahan skema/data**: tambahkan file migrasi di `scripts/YYYY-MM-DD-<nama>.sql`,
   dan perbarui `internal/provision/sql/schema.sql` / seed agar instalasi baru langsung memakai
   skema terbaru. Jangan mengandalkan migrasi otomatis.
2. **Build artefak** dengan versi semver baru:
   ```powershell
   powershell -ExecutionPolicy Bypass -File scripts\build-release.ps1 -Version 1.2.3
   ```
   Menghasilkan:
   - `dist\release-bundle\` — isi installer
   - `dist\hris-windows-1.2.3.zip` — paket update
   - `dist\HRIS-Setup-1.2.3.exe` — installer (jika Inno Setup 6 terpasang)
   Opsi: `-SkipFrontend`, `-SkipInstaller`.
3. **Unggah ke update-server** lewat panel admin (`http://127.0.0.1:5454/admin` atau domain tunnel):
   - aplikasi: buat sekali dengan slug `hris` (platform `windows`), salin API key ke `.env` server HRIS;
   - unggah `dist\hris-windows-1.2.3.zip` sebagai platform `windows`, versi `1.2.3`;
   - isi catatan rilis; sebutkan nama file `.sql` persis (mis. `scripts/2026-12-18-foo.sql`)
     agar UI menampilkan peringatan migrasi.
4. **Installer** `dist\HRIS-Setup-1.2.3.exe` untuk instalasi baru (boleh diunggah terpisah,
   mis. sebagai aplikasi `hris-installer` di update-server).
5. Terapkan file `.sql` (bila ada) ke database setiap instalasi yang di-update.

## Installer (Inno Setup 6)

`installer/hris.iss`, dikompilasi oleh `scripts/build-release.ps1` (ISCC di
`C:\Program Files (x86)\Inno Setup 6\ISCC.exe`).

- Wizard meminta: folder instalasi, port aplikasi (default 8090), URL server update opsional,
  API key update opsional, lalu host/port/nama database/user/password MySQL.
- Setelah file disalin (`ssPostInstall`):
  - jika `{app}\.env` sudah ada (reinstall/repair): `.env` dan database dipertahankan, provisioning
    dilewati — pembaruan versi seharusnya lewat tombol Update;
  - jika belum ada: tulis `.env`, jalankan `hris.exe provision` (membuat database, skema, auth,
    pengaturan dasar, konstanta). Gagal → installer menampilkan error dan berhenti.
- Akun awal hasil seed: `superadmin@uranop.com` / `PassTersulit2026` — **ganti segera setelah login**.
- Opsi tugas: shortcut Desktop, autostart saat login (`{commonstartup}` → `scripts\start-boot.bat`).
- Install ke `{autopf}\HRIS Go`; installer memberi izin modify folder aplikasi ke Users agar
  aplikasi bisa menulis `.env`/`storage`/`update-staging` dan tombol Update bisa menimpa file.
- Uninstaller menghapus file program; `.env`, `storage`, dan database tetap tersisa.
- Installer tidak memuat MySQL; MySQL harus terpasang dan berjalan.

`hris.exe provision` juga bisa dijalankan manual dari folder instalasi/clone:

```powershell
.\hris.exe provision           # database target harus kosong
.\hris.exe provision -reset    # DROP lalu buat ulang (destruktif)
```

## Catatan Pengembangan

- `update.bat` (git pull + npm build + go build) hanya untuk clone git pengembangan.
  Instalasi hasil installer tidak punya `.git`; `update.bat` akan menolak.
- Jalankan server dari source: `go build ./...`; frontend: `cd web && npm run build`.
- Test terkait: `go test ./internal/updater/ ./internal/modules/system/ ./internal/config/ ./internal/provision/`.
- Jangan commit `.env`, `dist\`, `update-staging\`.

## Troubleshooting

- **Tombol update tidak muncul**: pastikan role `superadmin`, `UPDATE_SERVER_URL` terisi, dan
  `GET /api/system/update` mengembalikan `enabled:true`. Cek `GET /api/health` untuk versi terpasang.
- **`401`/`404` dari update-server**: periksa API key (`UPDATE_API_KEY`), slug `hris`, platform
  `windows`, dan aplikasi aktif di panel admin update-server.
- **`phase=error` checksum/ukuran**: paket di update-server rusak atau versi zip tidak cocok;
  unggah ulang zip hasil `build-release.ps1`. Klik "Periksa Lagi" atau restart server.
- **Error zip**: pastikan zip berisi `hris.exe` + `web/dist/index.html` dan dibuat oleh script.
- **Server tidak kembali setelah update**: cek jendela/log `hris.exe`, folder `update-staging`
  (jika masih ada berarti skrip gagal), dan jalankan `start.bat`.
- **Installer gagal provisioning**: periksa kredensial MySQL; database dengan nama yang sama
  yang sudah berisi tabel akan ditolak (pilih nama database lain atau kosongkan dulu).
- **Multi-instance**: tiap folder instalasi punya `.env` dan `update-staging` sendiri. Update
  mengganti file di folder itu; instance lain di folder berbeda tidak terpengaruh.

## Checklist Agent Sebelum Mengubah Kode

- [ ] Baca dokumen ini dan `CLAUDE.md`.
- [ ] Jika mengubah skema: perbarui `scripts/*.sql` + `internal/provision/sql/*`, catat file SQL.
- [ ] `go build ./...` lulus; test updater/system/config/provision lulus.
- [ ] Jika mengubah frontend: `cd web && npm run build` lulus.
- [ ] Jika mengubah perilaku update/installer: perbarui dokumen ini + `docs/perubahan-sistem-update.md`.
- [ ] Rilis memakai `scripts/build-release.ps1` dengan versi semver baru; unggah zip ke update-server.

## Migrasi Engine Supervisor

Rilis yang memuat engine Supervisor memerlukan migrasi SQL manual
`scripts/2027-01-01-engine-supervisor.sql` (membuat tabel `spv_*` dan menghapus
`supervisor_att_snapshot`). Jalankan sebelum menjalankan `hris.exe` versi baru; sebutkan
nama file ini di catatan rilis update-server agar UI menampilkan peringatan migrasi manual.
