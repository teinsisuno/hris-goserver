# HRIS Go — Rewrite

Backend Go pengganti Laravel untuk HRIS kusmajalengka. Frontend Vue dipertahankan.

## Menjalankan

Cara tercepat di Windows — **klik dua kali**:

- `start.bat` — menyalakan server (build otomatis jika perlu) dan membuka browser.
- `stop.bat` — mematikan server yang berjalan di port dari `APP_PORT` di `.env` (default 8090).
- `update.bat` — tarik update dari repo, build ulang, lalu nyalakan server lagi.
- `start-tunnel.bat` — menyalakan connector Cloudflare Tunnel untuk `hrismajalengka.megakomsel.com` (lihat `docs/tunnel.md`).
- `stop-tunnel.bat` — menghentikan connector tunnel tersebut.

Server juga dijalankan otomatis saat Windows dinyalakan/restart oleh Scheduled Task
`HRIS Go Server` (action: `scripts/start-boot.bat`, trigger: At startup). Wrapper itu
menunggu MySQL di port 3306 siap lalu memanggil `start.bat` tanpa membuka browser dan
tanpa `go build`. Log boot: `%WINDIR%\Temp\hris-boot-<port>.log`.

Setiap clone membaca `.env`-nya sendiri (port dan database); lihat
`docs/multi-instance.md` untuk menjalankan beberapa instance di satu PC.

### Perusahaan / instance baru

Setelah clone dan mengisi `.env` (`DB_NAME` atau `DATABASE_DSN`), jalankan dari
root repo:

```powershell
go run ./cmd/provision
```

Perintah ini membuat database target lalu mengisi skema lengkap, full auth
(roles, permissions, role-permission, permission scopes, user standar),
pengaturan dasar (Umum, Karyawan, tipe pola kerja), dan konstanta. Perintah
menolak database yang sudah berisi tabel; pakai `-reset` untuk menghapus dan
membuat ulang dari nol. Profil perusahaan/cabang dan data operasional diisi
lewat UI.

Database diatur lewat `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, dan `DB_PASSWORD` di
`.env`; server perlu di-restart setelah mengubahnya. `DATABASE_DSN` (DSN penuh) tetap
didukung dan menimpa field-field itu.

## Update dari repo

Klik dua kali `update.bat`. Urutannya: hentikan server → `git pull --rebase --autostash` →
`npm install && npm run build` bila `web/` berubah → `go build -o hris.exe ./cmd/hris`
→ jalankan server lagi. File `.env` tidak disentuh.

Jika update bentrok dengan perubahan lokal, selesaikan konfliknya lalu
`git rebase --continue` (atau `git rebase --abort` untuk membatalkan). Jika update
membawa file `.sql`, terapkan manual ke database aplikasi ini (lihat
`DB_*`/`DATABASE_DSN` di `.env`) karena aplikasi tidak punya migrasi otomatis.

Atau lewat PowerShell:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\run.ps1
```

Atau manual:

```bash
# 1. database (sekali; Majalengka — salinan produksi ada di database hris_go)
#    reset: bash scripts/reset-db.sh   atau   powershell -File scripts\reset-db.ps1

# 2. build frontend (sekali / setelah ubah web/src)
cd web && npm install && npm run build && cd ..

# 3. build & jalankan server
go build -o hris.exe ./cmd/hris
./hris.exe            # http://127.0.0.1:<APP_PORT> (default 8090)
```

Login: `superadmin@uranop.com` / `PassTersulit2026`.

## Struktur

- `cmd/hris` — entrypoint.
- `internal/auth` — token Sanctum-compatible, password bcrypt, permission spatie.
- `internal/httpx` — helper respons.
- `internal/domain` — periode, Karyawan Periode, penempatan.
- `internal/modules/<domain>` — handler per modul; `Mount(r, deps)` mendaftarkan route.
- `web/` — sumber Vue (salinan dari aplikasi lama) + build Vite.
- `scripts/` — ekstraksi path, sweep kontrak, smoke test.

## Verifikasi

```bash
node scripts/extract-paths.mjs   # 404 path API frontend
node scripts/sweep.mjs           # status semua GET non-Supervisor
node scripts/smoke.mjs           # alur demo
```

## Dokumen

- `docs/superpowers/specs/2026-11-23-hris-go-rewrite-design.md` — desain.
- `docs/superpowers/plans/2026-11-23-core-web-sprint.md` — rencana sprint.
- `docs/agent-brief.md` — aturan kerja agen modul.
- `docs/status-board.md` — status per modul.
